// Package bridge implements the Sucuri agnostic bridge: it owns the Go
// backend modules in-process and exposes a UI-neUtral Protocol v1 stream to
// any frontend (LVGL, future toolkits, test clients).
package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sucuri/worker/internal/backend"
	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

type bridgeError struct {
	Code      string
	Message   string
	Retryable bool
}

func (e *bridgeError) Error() string { return e.Message }

func berrf(code, format string, args ...any) error {
	return &bridgeError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalidf(format string, args ...any) error {
	return berrf(protocol.ErrInvalidRequest, format, args...)
}

func errorInfo(err error) (code, message string, retryable bool) {
	if err == nil {
		return "", "", false
	}
	var be *bridgeError
	if errors.As(err, &be) {
		return be.Code, be.Message, be.Retryable
	}
	return backend.ErrorInfo(err)
}

type listCacheEntry struct {
	result    map[string]any
	expiresAt time.Time
}

type listInflight struct {
	done chan struct{}
	res  map[string]any
	err  error
}

type tabKey struct {
	pane string
	tab  string
}

type tabState struct {
	pane string
	tab  string
	path string
	opts map[string]any
	seq  uint64
}

type watchTarget struct {
	pane string
	tab  string
	path string
}

// Server is one agnostic bridge process serving a single UI connection.
type Server struct {
	ctx    context.Context
	cancel context.CancelFunc
	conn   *protocol.Conn
	store  *store.Store

	modules map[string]*backend.Module

	eventSink func(event string, params map[string]any)

	configDir string
	dataDir   string
	started   bool

	seq       atomic.Uint64
	reqSeq    atomic.Uint64
	helloDone bool
	runMu     sync.Mutex
	wg        sync.WaitGroup

	mu sync.Mutex

	tabs            map[tabKey]*tabState
	activeTabs      map[string]string
	tabWatches      map[tabKey]string
	watchTargets    map[string]watchTarget
	watchTimers     map[tabKey]*time.Timer
	listCache       map[string]listCacheEntry
	listInflight    map[string]*listInflight
	cacheEpoch      uint64
	ignoreDirs      []string
	sizerDepth      int64
	paneSizerJob    map[string]string
	sizerJobPanes   map[string]string
	transferDestDir map[string]string
	activeFinderJob string
	finderAccum     []string
	pendingSelect   string
	sizerSeq        int64
	previewSeq      int64
	initialized     bool
}

// NewServer creates a bridge with all Go backend modules sharing one store.
func NewServer(parent context.Context, conn *protocol.Conn, st *store.Store) *Server {
	return newServer(parent, conn, st, nil)
}

// NewInProcServer creates a bridge that does not use stdio framing. Events are
// delivered directly to eventSink and requests are dispatched through Dispatch.
func NewInProcServer(parent context.Context, st *store.Store, eventSink func(event string, params map[string]any)) *Server {
	s := newServer(parent, nil, st, eventSink)
	s.helloDone = true
	return s
}

func newServer(parent context.Context, conn *protocol.Conn, st *store.Store, eventSink func(event string, params map[string]any)) *Server {
	if st == nil {
		st = store.New()
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Server{
		ctx:             ctx,
		cancel:          cancel,
		conn:            conn,
		store:           st,
		modules:         make(map[string]*backend.Module),
		eventSink:       eventSink,
		configDir:       st.ConfigDir(),
		dataDir:         st.DataDir(),
		tabs:            make(map[tabKey]*tabState),
		activeTabs:      make(map[string]string),
		tabWatches:      make(map[tabKey]string),
		watchTargets:    make(map[string]watchTarget),
		watchTimers:     make(map[tabKey]*time.Timer),
		listCache:       make(map[string]listCacheEntry),
		listInflight:    make(map[string]*listInflight),
		ignoreDirs:      []string{".git", "node_modules", "$RECYCLE.BIN"},
		paneSizerJob:    make(map[string]string),
		sizerJobPanes:   make(map[string]string),
		transferDestDir: make(map[string]string),
	}
	mods := []string{"fs", "config", "session", "system", "transfer", "pty", "search", "sizer", "watch", "archive", "hash", "thumb", "pdf"}
	for _, mod := range mods {
		m := mod
		s.modules[m] = backend.NewModule(m, st, ctx, func(event string, jobID, streamID any, params any) {
			s.onBackendEvent(m, event, jobID, streamID, params)
		})
	}
	return s
}

// Close stops all modules and timers.
func (s *Server) Close() {
	s.cancel()
	s.mu.Lock()
	for _, t := range s.watchTimers {
		if t != nil {
			t.Stop()
		}
	}
	s.mu.Unlock()
	for _, m := range s.modules {
		m.Close()
	}
}

func (s *Server) nextReqID() string {
	return fmt.Sprintf("b%08d", s.reqSeq.Add(1))
}

func (s *Server) call(module, method string, params map[string]any) (map[string]any, error) {
	m, ok := s.modules[module]
	if !ok {
		return nil, berrf(protocol.ErrUnsupportedMethod, "unknown module %s", module)
	}
	if params == nil {
		params = map[string]any{}
	}
	return m.Call(s.nextReqID(), method, params)
}

// emit pushes one UI event to the stdio stream or the in-process sink.
func (s *Server) emit(event string, params map[string]any) {
	if params == nil {
		params = map[string]any{}
	}
	if s.eventSink != nil {
		if s.ctx.Err() != nil {
			return
		}
		s.eventSink(event, params)
		return
	}
	if s.conn == nil {
		return
	}
	seq := s.seq.Add(1) - 1
	_ = s.conn.WriteFrame(protocol.Event{
		Type:   "event",
		Event:  event,
		Seq:    seq,
		Params: params,
	})
}

func (s *Server) respond(id string, result map[string]any) {
	if s.conn == nil {
		return
	}
	if result == nil {
		result = map[string]any{}
	}
	_ = s.conn.WriteFrame(protocol.Response{Type: "response", ID: id, Result: result})
}

func (s *Server) respondError(id string, err error) {
	code, msg, retry := errorInfo(err)
	if code == "" {
		code = protocol.ErrInternalError
	}
	if msg == "" {
		msg = "internal bridge error"
	}
	s.logError("bridge.protocol", code+": "+msg)
	if s.conn == nil {
		return
	}
	_ = s.conn.WriteFrame(protocol.ErrorResponse{
		Type: "error", ID: id,
		Error: protocol.Error{Code: code, Message: msg, Retryable: retry},
	})
}

func (s *Server) toast(message string) {
	s.emit(EventToast, map[string]any{
		"pane_id": "", "message": message, "timeout_ms": 4000,
	})
}

// logError routes bridge diagnostics to the backend bug log
// ($XDG_DATA_HOME/sucuri/error.log) instead of leaving them only in toasts.
func (s *Server) logError(category, message string) {
	if message == "" {
		category, message = "bridge", "unknown bridge error"
	}
	_, _ = s.call("system", "system.log_error", map[string]any{
		"category": category,
		"message":  message,
	})
}

func (s *Server) toastError(err error, fallback string) {
	_, msg, _ := errorInfo(err)
	if msg == "" {
		msg = fallback
	}
	s.logError("bridge", msg)
	s.toast(msg)
}

// Dispatch executes one bridge request directly for in-process callers.
func (s *Server) Dispatch(method string, params map[string]any) (result map[string]any, err error) {
	if params == nil {
		params = map[string]any{}
	}
	defer func() {
		if r := recover(); r != nil {
			result = nil
			err = berrf(protocol.ErrInternalError, "bridge panic: %v", r)
		}
		if err != nil {
			code, msg, _ := errorInfo(err)
			if code == "" {
				code = protocol.ErrInternalError
			}
			if msg == "" {
				msg = "internal bridge error"
			}
			s.logError("bridge.protocol", code+": "+msg)
		}
	}()
	switch method {
	case MethodHello:
		return map[string]any{
			"protocol_version": ProtocolVersion,
			"bridge":           "in-process",
			"bridge_version":   "0.1.2",
			"capabilities": map[string]any{
				"methods": bridgeMethods(),
				"events":  bridgeEvents(),
			},
			"limits": map[string]any{"max_frame_bytes": MaxFrameBytes},
		}, nil
	case MethodShutdown:
		s.Close()
		return map[string]any{}, nil
	}
	return s.handleRequest(method, params)
}

// Run reads UI commands until shutdown or EOF.
func (s *Server) Run() error {
	for {
		raw, err := s.conn.ReadFrame()
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.waitPending(2 * time.Second)
				return nil
			}
			return err
		}
		var req protocol.Request
		if err := json.Unmarshal(raw, &req); err != nil {
			s.respondError("", invalidf("invalid JSON request"))
			continue
		}
		if req.Type != "request" || req.ID == "" || req.Method == "" {
			s.respondError(req.ID, invalidf("invalid request envelope"))
			continue
		}
		if req.Method == MethodHello {
			s.handleHello(req)
			continue
		}
		if !s.helloDone {
			s.respondError(req.ID, invalidf("protocol.hello must complete first"))
			continue
		}
		if req.Method == MethodShutdown {
			s.respond(req.ID, map[string]any{})
			// Let pending commands (notably ui.close) finish persisting state
			// before tearing the server down.
			s.waitPending(2 * time.Second)
			s.cancel()
			s.Close()
			return nil
		}
		params, err := decodeObject(req.Params)
		if err != nil {
			s.respondError(req.ID, invalidf("%v", err))
			continue
		}
		s.wg.Add(1)
		go func(req protocol.Request, params map[string]any) {
			defer s.wg.Done()
			defer func() {
				if r := recover(); r != nil {
					s.respondError(req.ID, berrf(protocol.ErrInternalError, "bridge panic: %v", r))
				}
			}()
			res, err := s.handleRequest(req.Method, params)
			if err != nil {
				s.respondError(req.ID, err)
				return
			}
			s.respond(req.ID, res)
		}(req, params)
	}
}

// waitPending waits up to d for in-flight request handlers to complete.
// Run has stopped reading new requests at this point, so wg.Add cannot race
// with Wait (shutdown/EOF are handled inline by Run).
func (s *Server) waitPending(d time.Duration) {
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

func (s *Server) handleHello(req protocol.Request) {
	params, err := decodeObject(req.Params)
	if err != nil {
		s.respondError(req.ID, err)
		return
	}
	ver, ok := params["protocol_version"]
	if !ok || asInt64(ver) != ProtocolVersion {
		s.respondError(req.ID, berrf(protocol.ErrUnsupportedVer, "protocol version is not supported (expected 1)"))
		return
	}
	s.helloDone = true
	s.respond(req.ID, map[string]any{
		"protocol_version": ProtocolVersion,
		"bridge":           "sucuri-bridge",
		"bridge_version":   "0.1.2",
		"capabilities": map[string]any{
			"methods": bridgeMethods(),
			"events":  bridgeEvents(),
		},
		"limits": map[string]any{"max_frame_bytes": MaxFrameBytes},
	})
}

func (s *Server) handleRequest(method string, params map[string]any) (map[string]any, error) {
	switch method {
	case MethodInit:
		return s.handleInit(params)
	case MethodNavigate:
		return s.handleNavigateCommand(params)
	case MethodOpenPaths:
		return s.handleOpenPathsCommand(params)
	case MethodAction:
		return s.handleActionCommand(params)
	case MethodSettings:
		return s.handleSettingsCommand(params)
	case MethodLayout:
		return s.handleLayoutCommand(params)
	case MethodBookmarks:
		return s.handleBookmarksCommand(params)
	case MethodThumbnail:
		return s.handleThumbnailCommand(params)
	case MethodPreview:
		return s.handlePreviewCommand(params)
	case MethodPDFPage:
		return s.handlePDFPageCommand(params)
	case MethodTreeList:
		return s.handleTreeListCommand(params)
	case MethodTemplatesList:
		return s.handleTemplatesListCommand(params)
	case MethodSizerRequest:
		return s.handleSizerCommand(params)
	case MethodSearchStart:
		return s.handleSearchStartCommand(params)
	case MethodSearchStop:
		return s.handleSearchStopCommand(params)
	case MethodGlobalFind:
		return s.handleGlobalFindCommand(params)
	case MethodTransferCtl:
		return s.handleTransferControlCommand(params)
	case MethodTransferResolve:
		return s.handleTransferResolveCommand(params)
	case MethodPTYOpen:
		return s.handlePTYOpenCommand(params)
	case MethodPTYInput:
		return s.handlePTYInputCommand(params)
	case MethodPTYResize:
		return s.handlePTYResizeCommand(params)
	case MethodPTYClose:
		return s.handlePTYCloseCommand(params)
	case MethodClipboardRead:
		return s.handleClipboardReadCommand(params)
	case MethodClipboardReadFiles:
		return s.handleClipboardReadFilesCommand(params)
	case MethodClose:
		return s.handleCloseCommand(params)
	default:
		return nil, berrf(protocol.ErrUnsupportedMethod, "method %s is not supported", method)
	}
}

func bridgeMethods() []string {
	return []string{
		MethodHello, MethodShutdown, MethodInit, MethodNavigate, MethodOpenPaths,
		MethodAction, MethodSettings, MethodLayout, MethodBookmarks, MethodThumbnail,
		MethodPreview, MethodPDFPage, MethodTreeList, MethodTemplatesList, MethodSizerRequest, MethodSearchStart,
		MethodSearchStop, MethodGlobalFind, MethodTransferCtl, MethodTransferResolve,
		MethodPTYOpen, MethodPTYInput, MethodPTYResize, MethodPTYClose, MethodClipboardRead, MethodClipboardReadFiles, MethodClose,
	}
}

func bridgeEvents() []string {
	return []string{
		EventReady, EventSettings, EventThemes, EventWindowState, EventLayout,
		EventPlaces, EventBookmarks, EventDrives, EventMountable, EventActions,
		EventEntries, EventTreeEntries, EventFolderSizes, EventSelectPaths, EventThumbnail,
		EventPreviewText, EventPreviewMarkdown, EventPreviewImage, EventPreviewPDF,
		EventPreviewMeta, EventEmojiResults, EventSearchBatch, EventGlobalFinder,
		EventTransferProgress, EventTransferConflict, EventTransferDone,
		EventTransferCancelled, EventPTYData, EventPTYExit, EventOpenWithApps,
		EventProperties, EventTextResult, EventToast, EventMessage,
	}
}

// ---------- bootstrap / settings ----------

func (s *Server) loadWindowState() map[string]any {
	data, err := os.ReadFile(filepath.Join(s.configDir, "window.json"))
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var obj map[string]any
	if json.Unmarshal(data, &obj) != nil {
		return nil
	}
	return obj
}

func (s *Server) saveWindowState(st map[string]any) {
	if st == nil {
		return
	}
	_ = os.MkdirAll(s.configDir, 0o700)
	raw, _ := json.MarshalIndent(st, "", "  ")
	_ = store.AtomicWrite(filepath.Join(s.configDir, "window.json"), raw, 0o600)
}

func (s *Server) handleInit(params map[string]any) (map[string]any, error) {
	s.mu.Lock()
	if s.initialized {
		s.mu.Unlock()
		return map[string]any{"already_initialized": true}, nil
	}
	s.initialized = true
	s.mu.Unlock()

	if ws := s.loadWindowState(); ws != nil {
		s.emit(EventWindowState, map[string]any{"state": ws})
	}
	if configDir := strValue(params, "config_dir"); configDir != "" {
		s.mu.Lock()
		s.configDir = configDir
		s.mu.Unlock()
	}
	initialPath := strValue(params, "initial_path", "path")
	explicitPath := initialPath != ""

	settingsRes, err := s.call("config", "config.get_settings", map[string]any{"config_dir": s.configDir})
	if err != nil {
		s.toastError(err, "Failed to load settings")
		settingsRes = map[string]any{"settings": map[string]any{}}
	}
	settings, _ := settingsRes["settings"].(map[string]any)
	if settings == nil {
		settings = map[string]any{}
	}
	s.applyPerformanceSettings(settings)
	s.emit(EventSettings, map[string]any{"settings": settings})

	layout, _ := settings["layout"].(map[string]any)
	restore := true
	if layout != nil {
		if v, ok := layout["restoreSession"].(bool); ok {
			restore = v
		}
	}
	startPath := initialPath
	if startPath == "" {
		startPath = store.HomeDir()
	}
	sessionStarted := false
	if restore && !explicitPath {
		sres, serr := s.call("session", "session.load", map[string]any{"session_dir": s.configDir})
		if serr == nil {
			if sessObj, ok := sres["session"].(map[string]any); ok && len(sessObj) > 0 {
				layoutObj := sessObj
				if l, ok := sessObj["layout"].(map[string]any); ok {
					layoutObj = l
				}
				if len(layoutObj) > 0 {
					s.emit(EventLayout, map[string]any{"layout": layoutObj})
					sessionStarted = true
				}
			}
		}
	}
	if !sessionStarted {
		if explicitPath {
			s.openInitialPath(startPath)
		} else {
			s.mu.Lock()
			s.activeTabs["pane-1"] = "tab-1"
			s.mu.Unlock()
			s.handleNavigate("pane-1", "tab-1", startPath, map[string]any{})
		}
	}

	// Push supporting metadata asynchronously so init returns promptly.
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if res, err := s.call("config", "config.list_themes", map[string]any{"config_dir": s.configDir}); err == nil {
			s.emit(EventThemes, map[string]any{"themes": res["themes"]})
		}
		if res, err := s.call("system", "system.places", nil); err == nil {
			s.emit(EventPlaces, map[string]any{"places": res["places"]})
		}
		if res, err := s.call("system", "system.get_bookmarks", nil); err == nil {
			s.emit(EventBookmarks, map[string]any{"bookmarks": res["bookmarks"]})
		}
		if res, err := s.call("system", "system.drives", nil); err == nil {
			s.emit(EventDrives, map[string]any{"drives": res["drives"]})
		}
		if res, err := s.call("system", "system.mountable", nil); err == nil {
			s.emit(EventMountable, map[string]any{"devices": res["devices"]})
		}
		if res, err := s.call("system", "system.list_actions", map[string]any{"config_dir": s.configDir}); err == nil {
			s.emit(EventActions, map[string]any{"actions": res["actions"]})
		}
		s.emit(EventReady, map[string]any{"initialized": true})
	}()
	return map[string]any{"accepted": true}, nil
}

func (s *Server) applyPerformanceSettings(settings map[string]any) {
	perf, _ := settings["performance"].(map[string]any)
	if perf == nil {
		return
	}
	if v, ok := perf["ignoreDirs"].([]any); ok {
		var dirs []string
		for _, x := range v {
			if str, ok := x.(string); ok {
				dirs = append(dirs, str)
			}
		}
		s.mu.Lock()
		s.ignoreDirs = dirs
		s.mu.Unlock()
	}
	if v, ok := perf["sizerDepth"]; ok {
		s.mu.Lock()
		s.sizerDepth = asInt64(v)
		if s.sizerDepth < 0 {
			s.sizerDepth = 0
		}
		if s.sizerDepth > 64 {
			s.sizerDepth = 64
		}
		s.mu.Unlock()
	}
}

func (s *Server) handleSettingsCommand(params map[string]any) (map[string]any, error) {
	settings, _ := params["settings"].(map[string]any)
	if settings == nil {
		settings = map[string]any{}
	}
	s.applyPerformanceSettings(settings)
	_, err := s.call("config", "config.save_settings", map[string]any{
		"config_dir": s.configDir, "settings": settings,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleLayoutCommand(params map[string]any) (map[string]any, error) {
	layout, _ := params["layout"].(map[string]any)
	if layout == nil {
		layout = params
	}
	_, err := s.call("session", "session.save", map[string]any{
		"session_dir": s.configDir, "session": layout,
	})
	if err != nil {
		return nil, err
	}
	s.reconcileLayout(layout)
	return map[string]any{}, nil
}

func (s *Server) handleBookmarksCommand(params map[string]any) (map[string]any, error) {
	_, err := s.call("system", "system.set_bookmarks", map[string]any{
		"bookmarks": params["bookmarks"],
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleCloseCommand(params map[string]any) (map[string]any, error) {
	if ws, ok := params["window_state"].(map[string]any); ok {
		s.saveWindowState(ws)
	}
	if layout, ok := params["session_layout"].(map[string]any); ok {
		_, _ = s.call("session", "session.save", map[string]any{
			"session_dir": s.configDir, "session": layout,
		})
	}
	if settings, ok := params["settings"].(map[string]any); ok {
		s.applyPerformanceSettings(settings)
		_, _ = s.call("config", "config.save_settings", map[string]any{
			"config_dir": s.configDir, "settings": settings,
		})
	}
	return map[string]any{}, nil
}

// ---------- navigation ----------

func (s *Server) openInitialPath(path string) {
	if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
		abs, _ := filepath.Abs(path)
		s.mu.Lock()
		s.activeTabs["pane-1"] = "tab-1"
		s.mu.Unlock()
		s.handleNavigate("pane-1", "tab-1", filepath.Dir(abs), map[string]any{})
		return
	}
	s.mu.Lock()
	s.pendingSelect = ""
	s.activeTabs["pane-1"] = "tab-1"
	s.mu.Unlock()
	s.handleNavigate("pane-1", "tab-1", path, map[string]any{})
}

func optsCopy(opts map[string]any) map[string]any {
	if opts == nil {
		return map[string]any{}
	}
	return cloneMap(opts)
}

func cacheKeyPath(key string) string {
	if i := strings.IndexByte(key, '\n'); i >= 0 {
		return key[:i]
	}
	return key
}

func isLocalAbsPath(path string) bool {
	if path == "" || strings.Contains(path, "://") {
		return false
	}
	return filepath.IsAbs(path)
}

func pathIsUnder(path, root string) bool {
	if root == "" || path == "" {
		return false
	}
	p := filepath.Clean(path)
	r := filepath.Clean(root)
	if p == r {
		return true
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func watchSubKey(pane, tab string) string {
	return "watch/" + pane + "/" + tab
}

func (s *Server) handleNavigateCommand(params map[string]any) (map[string]any, error) {
	pane := strValue(params, "pane_id", "pane")
	if pane == "" {
		pane = "pane-1"
	}
	tab := strValue(params, "tab_id", "tab")
	if tab == "" {
		tab = "tab-1"
	}
	path := strValue(params, "path")
	opts, _ := params["opts"].(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	}
	s.mu.Lock()
	s.activeTabs[pane] = tab
	s.mu.Unlock()
	s.handleNavigate(pane, tab, path, opts)
	return map[string]any{}, nil
}

func (s *Server) handleNavigate(pane, tab, path string, opts map[string]any) {
	s.handleNavigateInternal(pane, tab, path, opts, true)
}

func (s *Server) handleNavigateInternal(pane, tab, path string, opts map[string]any, allowCreate bool) {
	if path == "" {
		return
	}
	opts = optsCopy(opts)
	k := tabKey{pane: pane, tab: tab}
	s.mu.Lock()
	ts := s.tabs[k]
	if ts == nil {
		if !allowCreate {
			s.mu.Unlock()
			return
		}
		ts = &tabState{pane: pane, tab: tab}
		s.tabs[k] = ts
	}
	ts.path = path
	ts.opts = opts
	ts.seq++
	seq := ts.seq
	s.mu.Unlock()

	if isLocalAbsPath(path) {
		_, _ = s.call("fs", "fs.record_recent", map[string]any{"path": path})
	}
	s.ensureWatch(pane, tab, path)

	optJSON, _ := json.Marshal(opts)
	key := path + "\n" + string(optJSON)
	s.mu.Lock()
	if ce, ok := s.listCache[key]; ok && time.Now().Before(ce.expiresAt) {
		res := ce.result
		s.mu.Unlock()
		s.deliverListingIfCurrent(pane, tab, path, seq, res)
		return
	}
	if inf, ok := s.listInflight[key]; ok {
		s.mu.Unlock()
		go func() {
			<-inf.done
			if inf.err != nil {
				s.toastError(inf.err, "Failed to list directory")
				return
			}
			s.deliverListingIfCurrent(pane, tab, path, seq, inf.res)
		}()
		return
	}
	inf := &listInflight{done: make(chan struct{})}
	s.listInflight[key] = inf
	epoch := s.cacheEpoch
	s.mu.Unlock()

	res, err := s.call("fs", "fs.list", map[string]any{
		"path": path, "opts": opts,
	})
	inf.res, inf.err = res, err
	close(inf.done)
	s.mu.Lock()
	if err == nil && s.cacheEpoch == epoch {
		s.listCache[key] = listCacheEntry{result: res, expiresAt: time.Now().Add(1500 * time.Millisecond)}
	}
	delete(s.listInflight, key)
	s.mu.Unlock()
	if err != nil {
		s.toastError(err, "Failed to list directory")
		return
	}
	s.deliverListingIfCurrent(pane, tab, path, seq, res)
}

func (s *Server) deliverListingIfCurrent(pane, tab, path string, seq uint64, res map[string]any) {
	s.mu.Lock()
	ts := s.tabs[tabKey{pane: pane, tab: tab}]
	current := ts != nil && ts.seq == seq && ts.path == path
	s.mu.Unlock()
	if !current {
		return
	}
	s.deliverListing(pane, tab, path, res)
}

func (s *Server) deliverListing(pane, tab, path string, res map[string]any) {
	s.emit(EventEntries, map[string]any{
		"pane_id":     pane,
		"tab_id":      tab,
		"path":        path,
		"entries":     res["entries"],
		"fileCount":   res["fileCount"],
		"dirCount":    res["dirCount"],
		"directBytes": res["directBytes"],
	})
	s.mu.Lock()
	pend := s.pendingSelect
	if pend != "" && filepath.Dir(pend) == filepath.Clean(path) {
		s.pendingSelect = ""
		s.mu.Unlock()
		s.emit(EventSelectPaths, map[string]any{"pane_id": pane, "paths": []string{pend}})
		return
	}
	s.mu.Unlock()
}

func (s *Server) handleOpenPathsCommand(params map[string]any) (map[string]any, error) {
	paths := asSlice(params["paths"])
	if len(paths) == 0 {
		return map[string]any{}, nil
	}
	_, _ = s.call("system", "system.open_files", map[string]any{"paths": paths})
	for _, v := range paths {
		if p := asString(v); isLocalAbsPath(p) {
			_, _ = s.call("fs", "fs.record_recent", map[string]any{"path": p})
		}
	}
	return map[string]any{}, nil
}

func (s *Server) stopWatchSub(sub string) {
	if sub == "" {
		return
	}
	_, _ = s.call("watch", "watch.stop", map[string]any{"sub": sub})
}

func (s *Server) ensureWatch(pane, tab, path string) {
	k := tabKey{pane: pane, tab: tab}
	sub := watchSubKey(pane, tab)
	virtual := !isLocalAbsPath(path)
	s.mu.Lock()
	oldSub := s.tabWatches[k]
	if oldSub == sub && !virtual {
		if tgt, ok := s.watchTargets[sub]; ok && tgt.path == path {
			s.watchTargets[sub] = watchTarget{pane: pane, tab: tab, path: path}
			s.mu.Unlock()
			return
		}
	}
	if oldSub != "" {
		delete(s.tabWatches, k)
		delete(s.watchTargets, oldSub)
	}
	if virtual {
		s.mu.Unlock()
		s.stopWatchSub(oldSub)
		return
	}
	s.tabWatches[k] = sub
	s.watchTargets[sub] = watchTarget{pane: pane, tab: tab, path: path}
	s.mu.Unlock()
	s.stopWatchSub(oldSub)
	_, _ = s.call("watch", "watch.start", map[string]any{"sub": sub, "path": path})
}

func (s *Server) scheduleWatchRefresh(pane, tab string) {
	k := tabKey{pane: pane, tab: tab}
	s.mu.Lock()
	t := s.watchTimers[k]
	if t == nil {
		t = time.AfterFunc(50*time.Millisecond, func() { s.refreshTab(k) })
		s.watchTimers[k] = t
	} else {
		t.Reset(50 * time.Millisecond)
	}
	s.mu.Unlock()
}

func (s *Server) invalidateCachePathsLocked(roots []string) {
	if len(roots) == 0 {
		return
	}
	s.cacheEpoch++
	for key := range s.listCache {
		p := cacheKeyPath(key)
		for _, root := range roots {
			if pathIsUnder(p, root) {
				delete(s.listCache, key)
				break
			}
		}
	}
}

func (s *Server) invalidateAllListingsLocked() {
	s.cacheEpoch++
	for key := range s.listCache {
		delete(s.listCache, key)
	}
}

func (s *Server) refreshTab(k tabKey) {
	s.mu.Lock()
	ts := s.tabs[k]
	if ts == nil {
		s.mu.Unlock()
		return
	}
	path := ts.path
	opts := optsCopy(ts.opts)
	if path != "" {
		s.invalidateCachePathsLocked([]string{path})
	}
	s.mu.Unlock()
	if path != "" {
		s.handleNavigateInternal(k.pane, k.tab, path, opts, false)
	}
}

func (s *Server) refreshTabs(keys []tabKey) {
	for _, k := range keys {
		s.refreshTab(k)
	}
}

func (s *Server) allTabKeysLocked() []tabKey {
	keys := make([]tabKey, 0, len(s.tabs))
	for k := range s.tabs {
		keys = append(keys, k)
	}
	return keys
}

func (s *Server) refreshAllTabs() {
	s.mu.Lock()
	s.invalidateAllListingsLocked()
	keys := s.allTabKeysLocked()
	s.mu.Unlock()
	s.refreshTabs(keys)
}

func (s *Server) refreshActivePane(pane string) {
	s.mu.Lock()
	var keys []tabKey
	for k := range s.tabs {
		if pane == "" || k.pane == pane {
			keys = append(keys, k)
		}
	}
	s.mu.Unlock()
	if len(keys) == 0 && pane != "" && pane != "pane-1" {
		// The caller may still be using a pane id with no tab state yet.
		s.mu.Lock()
		keys = s.allTabKeysLocked()
		s.mu.Unlock()
	}
	s.refreshTabs(keys)
}

func (s *Server) refreshPanesForPaths(paths []string) {
	uniq := make([]string, 0, len(paths))
	seen := make(map[string]bool)
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		uniq = append(uniq, p)
	}
	if len(uniq) == 0 {
		return
	}
	s.mu.Lock()
	s.invalidateCachePathsLocked(uniq)
	var keys []tabKey
	for k, ts := range s.tabs {
		for _, root := range uniq {
			if pathIsUnder(ts.path, root) {
				keys = append(keys, k)
				break
			}
		}
	}
	s.mu.Unlock()
	s.refreshTabs(keys)
}

func (s *Server) refreshPanesForDestination(dest string) {
	s.refreshPanesForPaths([]string{dest})
}

func (s *Server) activeTabForPane(pane string) (string, map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tab := s.activeTabs[pane]; tab != "" {
		if ts := s.tabs[tabKey{pane: pane, tab: tab}]; ts != nil {
			return tab, optsCopy(ts.opts)
		}
	}
	for k, ts := range s.tabs {
		if k.pane == pane {
			return k.tab, optsCopy(ts.opts)
		}
	}
	return "tab-1", map[string]any{}
}

func (s *Server) reconcileLayout(layout map[string]any) {
	if layout == nil {
		return
	}
	root := any(layout)
	if r, ok := layout["root"]; ok && r != nil {
		root = r
	}
	valid := make(map[tabKey]bool)
	active := make(map[string]string)
	var walk func(any)
	walk = func(v any) {
		n, ok := v.(map[string]any)
		if !ok {
			return
		}
		if strValue(n, "type") == "split" || n["first"] != nil || n["second"] != nil {
			walk(n["first"])
			walk(n["second"])
			return
		}
		pane := strValue(n, "id")
		if pane == "" {
			return
		}
		if at := strValue(n, "active_tab_id"); at != "" {
			active[pane] = at
		}
		for _, tv := range asSlice(n["tabs"]) {
			tm, ok := tv.(map[string]any)
			if !ok {
				continue
			}
			if id := strValue(tm, "id"); id != "" {
				valid[tabKey{pane: pane, tab: id}] = true
			}
		}
	}
	walk(root)
	if len(valid) == 0 {
		return
	}
	var stops []string
	s.mu.Lock()
	for k := range s.tabs {
		if !valid[k] {
			delete(s.tabs, k)
			if sub := s.tabWatches[k]; sub != "" {
				delete(s.tabWatches, k)
				delete(s.watchTargets, sub)
				stops = append(stops, sub)
			}
			if t := s.watchTimers[k]; t != nil {
				t.Stop()
				delete(s.watchTimers, k)
			}
		}
	}
	for pane, tab := range active {
		s.activeTabs[pane] = tab
	}
	s.mu.Unlock()
	for _, sub := range stops {
		s.stopWatchSub(sub)
	}
}
