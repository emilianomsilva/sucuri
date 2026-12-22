package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

// Server is one protocol worker process serving a single module.
type Server struct {
	module string
	conn   *protocol.Conn
	store  *store.Store

	ctx    context.Context
	cancel context.CancelFunc
	seq    atomic.Uint64

	wg    sync.WaitGroup
	jobsM sync.Mutex
	jobs  map[string]context.CancelFunc

	helloDone bool
	helloMu   sync.Mutex

	// eventSink is non-nil for in-process bridge modules; when set, events
	// are delivered directly instead of being written to a stdio conn.
	eventSink func(event string, jobID any, streamID any, params any)

	fsState    *FSState
	sysState   *SystemState
	transferSt *TransferState
	ptyState   *PTYState
	watchSt    *WatchState
	searchSt   *JobState
	sizerSt    *JobState
}

// NewServer constructs a worker server for module.
func NewServer(module string, conn *protocol.Conn, st *store.Store, ctx context.Context) *Server {
	if st == nil {
		st = store.New()
	}
	cctx, cancel := context.WithCancel(ctx)
	s := &Server{
		module:   module,
		conn:     conn,
		store:    st,
		ctx:      cctx,
		cancel:   cancel,
		jobs:     make(map[string]context.CancelFunc),
		searchSt: newJobState(),
		sizerSt:  newJobState(),
	}
	s.fsState = newFSState(s)
	s.sysState = newSystemState(s)
	s.transferSt = newTransferState(s)
	s.ptyState = newPTYState(s)
	s.watchSt = newWatchState(s)
	return s
}

// Close cancels all jobs and background work.
func (s *Server) Close() {
	s.cancel()
	if s.sysState != nil {
		s.sysState.close()
	}
	if s.ptyState != nil {
		s.ptyState.close()
	}
	if s.watchSt != nil {
		s.watchSt.close()
	}
	if s.transferSt != nil {
		s.transferSt.close()
	}
	s.jobsM.Lock()
	for _, c := range s.jobs {
		c()
	}
	s.jobs = make(map[string]context.CancelFunc)
	s.jobsM.Unlock()
	s.wg.Wait()
}

// Run reads and dispatches frames until EOF or protocol.shutdown.
func (s *Server) Run() error {
	for {
		payload, err := s.conn.ReadFrame()
		if err != nil {
			return err
		}
		var req protocol.Request
		if err := json.Unmarshal(payload, &req); err != nil {
			_ = s.writeError("", protocol.ErrInvalidRequest, "invalid JSON frame", false)
			continue
		}
		if req.Type != "request" {
			continue
		}
		if req.ID == "" {
			_ = s.writeError("", protocol.ErrInvalidRequest, "request id is required", false)
			continue
		}
		method := normalizeMethod(req.Method)
		if method == "protocol.hello" {
			if err := s.handleHello(req); err != nil {
				we := toWireError(err)
				_ = s.writeError(req.ID, we.Code, we.Message, we.Retryable)
			}
			continue
		}
		s.helloMu.Lock()
		hello := s.helloDone
		s.helloMu.Unlock()
		if !hello {
			_ = s.writeError(req.ID, protocol.ErrInvalidRequest, "protocol.hello must complete first", false)
			continue
		}
		if method == "protocol.shutdown" {
			_ = s.writeResult(req.ID, map[string]any{})
			return nil
		}
		if method == "protocol.cancel" {
			params, _ := decodeParams(req.Params)
			target := params.FirstStr("target")
			ok := s.cancelJob(target)
			_ = s.writeResult(req.ID, map[string]any{"accepted": ok})
			continue
		}
		if method == "protocol.flow" {
			_ = s.writeResult(req.ID, map[string]any{})
			continue
		}
		params, err := decodeParams(req.Params)
		if err != nil {
			we := toWireError(err)
			_ = s.writeError(req.ID, we.Code, we.Message, we.Retryable)
			continue
		}
		if !strings.HasPrefix(method, s.module+".") {
			_ = s.writeError(req.ID, protocol.ErrUnsupportedMethod,
				fmt.Sprintf("method %s is not served by module %s", req.Method, s.module), false)
			continue
		}
		s.wg.Add(1)
		go s.serveRequest(req.ID, method, params)
	}
}

func (s *Server) handleHello(req protocol.Request) error {
	params, err := decodeParams(req.Params)
	if err != nil {
		return err
	}
	rawVer, ok := params["protocol_version"]
	if !ok {
		return fmt.Errorf("protocol.hello requires protocol_version")
	}
	ver, ok := asInt64(rawVer)
	if !ok {
		return fmt.Errorf("protocol_version must be an integer")
	}
	if ver != protocol.ProtocolVersion {
		return &wireError{Code: protocol.ErrUnsupportedVer, Message: "protocol version is not supported (expected 1)"}
	}
	s.helloMu.Lock()
	if s.helloDone {
		s.helloMu.Unlock()
		return fmt.Errorf("protocol.hello already completed")
	}
	s.helloDone = true
	s.helloMu.Unlock()
	result := map[string]any{
		"protocol_version": protocol.ProtocolVersion,
		"module":           s.module,
		"module_version":   "0.1.0",
		"backend":          "go",
		"capabilities": map[string]any{
			"methods":          moduleMethods(s.module),
			"streaming_events": true,
			"cancellation":     true,
		},
		"limits": map[string]any{
			"max_frame_bytes":       protocol.MaxFrameBytes,
			"max_inflight_requests": 32,
		},
		"errors": protocol.ErrorCodes,
	}
	// A wire error with a non-invalid code must retain its code.
	if err := s.writeResult(req.ID, result); err != nil {
		return err
	}
	return nil
}

func (s *Server) serveRequest(id, method string, params Params) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "sucuri-worker[%s]: panic in %s: %v\n", s.module, method, r)
			_ = s.writeError(id, protocol.ErrInternalError, fmt.Sprintf("internal worker error: %v", r), false)
		}
	}()
	res, err := s.dispatch(method, id, params)
	if err != nil {
		we := toWireError(err)
		_ = s.writeError(id, we.Code, we.Message, we.Retryable)
		return
	}
	if res == nil {
		res = map[string]any{}
	}
	_ = s.writeResult(id, res)
}

func (s *Server) writeResult(id string, result any) error {
	return s.conn.WriteFrame(protocol.Response{Type: "response", ID: id, Result: result})
}

func (s *Server) writeError(id, code, message string, retryable bool) error {
	return s.conn.WriteFrame(protocol.ErrorResponse{
		Type: "error",
		ID:   id,
		Error: protocol.Error{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	})
}

// emit sends an event frame with a monotonically increasing seq.
func (s *Server) emit(event string, jobID any, streamID any, params any) {
	if params == nil {
		params = map[string]any{}
	}
	if s.eventSink != nil {
		s.eventSink(event, jobID, streamID, params)
		return
	}
	seq := s.seq.Add(1) - 1
	_ = s.conn.WriteFrame(protocol.Event{
		Type:     "event",
		Event:    event,
		Seq:      seq,
		JobID:    jobID,
		StreamID: streamID,
		Params:   params,
	})
}

func (s *Server) registerJob(id string, cancel context.CancelFunc) {
	if id == "" {
		return
	}
	s.jobsM.Lock()
	if old, ok := s.jobs[id]; ok {
		old()
	}
	s.jobs[id] = cancel
	s.jobsM.Unlock()
}

func (s *Server) unregisterJob(id string) {
	s.jobsM.Lock()
	delete(s.jobs, id)
	s.jobsM.Unlock()
}

func (s *Server) cancelJob(id string) bool {
	s.jobsM.Lock()
	cancel, ok := s.jobs[id]
	s.jobsM.Unlock()
	if ok {
		cancel()
	}
	return ok
}

func (s *Server) dispatch(method, id string, p Params) (any, error) {
	switch s.module {
	case "fs":
		return s.dispatchFS(method, p)
	case "config":
		return s.dispatchConfig(method, p)
	case "session":
		return s.dispatchSession(method, p)
	case "system":
		return s.dispatchSystem(method, p)
	case "transfer":
		return s.dispatchTransfer(method, p)
	case "pty":
		return s.dispatchPTY(method, p)
	case "search":
		return s.dispatchSearch(method, id, p)
	case "sizer":
		return s.dispatchSizer(method, id, p)
	case "watch":
		return s.dispatchWatch(method, p)
	case "archive":
		return s.dispatchArchive(method, p)
	case "hash":
		return s.dispatchHash(method, p)
	case "thumb":
		return s.dispatchThumb(method, p)
	case "pdf":
		return s.dispatchPDF(method, p)
	default:
		return nil, errf(protocol.ErrInvalidRequest, "unknown module %q", s.module)
	}
}

func moduleMethods(module string) []string {
	switch module {
	case "fs":
		return []string{
			"fs.list", "fs.stat", "fs.read_text", "fs.mutate", "fs.set_starred",
			"fs.starred_paths", "fs.set_emblems", "fs.set_emoji", "fs.get_folder_view",
			"fs.set_folder_view", "fs.remove_recent", "fs.record_recent", "fs.list_recent",
			"fs.get_metadata", "fs.set_metadata", "fs.extract_text", "fs.git_status",
			"fs.probe_media", "fs.admin", "fs.list_trash", "fs.xbel_entries", "fs.import_xbel",
		}
	case "config":
		return []string{"config.get_settings", "config.save_settings", "config.reset_settings", "config.list_themes", "config.import_theme"}
	case "session":
		return []string{"session.save", "session.load"}
	case "system":
		return []string{
			"system.home", "system.search_emojis", "system.places", "system.templates_dir",
			"system.bookmarks_dir", "system.get_bookmarks", "system.set_bookmarks",
			"system.drives", "system.mountable", "system.mount", "system.unmount",
			"system.eject", "system.mount_remote",
			"system.list_actions", "system.run_action", "system.open_path", "system.open_files",
			"system.open_terminal", "system.open_editor", "system.run_program",
			"system.run_program_in_terminal", "system.open_with", "system.open_with_app",
			"system.set_default_app", "system.set_wallpaper", "system.is_default_manager",
			"system.set_default_manager", "system.log_error", "system.read_log",
			"system.clipboard_write", "system.clipboard_write_files", "system.clipboard_read_files",
			"system.clipboard_read_text", "system.clipboard_save_image", "system.set_undo_status",
		}
	case "transfer":
		return []string{"transfer.start", "transfer.pause", "transfer.resume", "transfer.cancel", "transfer.resolve"}
	case "pty":
		return []string{"pty.open", "pty.write", "pty.resize", "pty.close"}
	case "search":
		return []string{"search.start", "search.cancel"}
	case "sizer":
		return []string{"sizer.start", "sizer.stop", "sizer.join"}
	case "watch":
		return []string{"watch.start", "watch.stop"}
	case "archive":
		return []string{"archive.list", "archive.create", "archive.extract"}
	case "hash":
		return []string{"hash.file"}
	case "thumb":
		return []string{"thumb.generate", "thumb.kind", "thumb.cache_key", "thumb.cache_get", "thumb.cache_put", "thumb.cache_total", "thumb.cache_evict", "thumb.freedesktop_name"}
	case "pdf":
		return []string{"pdf.info", "pdf.pages", "pdf.render_page", "pdf.render_thumb", "pdf.extract_text"}
	}
	return []string{}
}
