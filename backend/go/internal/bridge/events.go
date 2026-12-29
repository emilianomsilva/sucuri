package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sucuri/worker/internal/store"
)

func (s *Server) onBackendEvent(module, event string, jobID, streamID any, params any) {
	p, _ := params.(map[string]any)
	if p == nil {
		if converted, ok := jsonClone(params).(map[string]any); ok {
			p = converted
		} else {
			p = map[string]any{}
		}
	}
	switch module {
	case "system":
		if event == "system.drives_changed" {
			if d, ok := p["drives"]; ok {
				s.emit(EventDrives, map[string]any{"drives": d})
			}
			if m, ok := p["mountable"]; ok {
				s.emit(EventMountable, map[string]any{"devices": m})
			}
		}
	case "watch":
		sub := fmt.Sprint(jobID)
		if sub == "<nil>" || sub == "" {
			sub = strValue(p, "sub")
		}
		s.mu.Lock()
		tgt, ok := s.watchTargets[sub]
		s.mu.Unlock()
		if ok {
			s.scheduleWatchRefresh(tgt.pane, tgt.tab)
		}
	case "sizer":
		jid := fmt.Sprint(jobID)
		if jid == "<nil>" || jid == "" {
			jid = strValue(p, "job_id")
		}
		s.mu.Lock()
		pane := s.sizerJobPanes[jid]
		s.mu.Unlock()
		if pane == "" {
			return
		}
		if event == "sizer.batch" || event == "sizer.done" || event == "sizer.cancelled" {
			s.emit(EventFolderSizes, map[string]any{
				"pane_id": pane,
				"items":   p["items"],
			})
		}
		if event == "sizer.done" || event == "sizer.cancelled" {
			s.mu.Lock()
			delete(s.sizerJobPanes, jid)
			if s.paneSizerJob[pane] == jid {
				delete(s.paneSizerJob, pane)
			}
			s.mu.Unlock()
		}
	case "search":
		jid := fmt.Sprint(jobID)
		if jid == "<nil>" || jid == "" {
			jid = strValue(p, "job_id")
		}
		hits := asSlice(p["hits"])
		s.mu.Lock()
		isFinder := jid != "" && jid == s.activeFinderJob
		if isFinder {
			for _, h := range hits {
				if hm, ok := h.(map[string]any); ok {
					path := strValue(hm, "path")
					if path != "" && len(s.finderAccum) < 60 {
						s.finderAccum = append(s.finderAccum, path)
					}
				}
			}
			paths := append([]string(nil), s.finderAccum...)
			s.mu.Unlock()
			s.emit(EventGlobalFinder, map[string]any{"paths": paths})
			return
		}
		s.mu.Unlock()
		done := event != "search.batch"
		if v, ok := p["done"].(bool); ok && v {
			done = true
		}
		s.emit(EventSearchBatch, map[string]any{
			"job_id": jid,
			"hits":   hits,
			"done":   done,
		})
	case "transfer":
		jobKey := strValue(p, "job_id")
		if jobKey == "" {
			jobKey = fmt.Sprint(jobID)
		}
		if dd := strValue(p, "dest_dir", "destDir"); dd != "" {
			s.mu.Lock()
			s.transferDestDir[jobKey] = dd
			s.mu.Unlock()
		}
		switch event {
		case "transfer.progress":
			s.emit(EventTransferProgress, p)
		case "transfer.conflict":
			s.emit(EventTransferConflict, p)
		case "transfer.done", "transfer.cancelled":
			out := cloneMap(p)
			if event == "transfer.done" {
				out["state"] = "done"
				out["frac"] = 1.0
				s.emit(EventTransferDone, out)
			} else {
				out["state"] = "cancelled"
				s.emit(EventTransferCancelled, out)
			}
			s.mu.Lock()
			dest := s.transferDestDir[jobKey]
			delete(s.transferDestDir, jobKey)
			s.mu.Unlock()
			if dest == "" {
				dest = strValue(p, "dest_dir", "destDir")
			}
			paths := []string{}
			if dest != "" {
				paths = append(paths, dest)
			}
			for _, src := range stringList(p["sources"]) {
				if dir := filepath.Dir(src); dir != "" && dir != "." {
					paths = append(paths, dir)
				}
			}
			if len(paths) > 0 {
				s.refreshPanesForPaths(paths)
			} else {
				s.refreshAllTabs()
			}
		}
	case "pty":
		id := fmt.Sprint(jobID)
		if id == "<nil>" || id == "" {
			id = strValue(p, "id", "session_id")
		}
		switch event {
		case "pty.data":
			chunk := strValue(p, "chunk", "data")
			s.emit(EventPTYData, map[string]any{"session_id": id, "chunk": chunk})
		case "pty.exit":
			s.emit(EventPTYExit, map[string]any{
				"session_id": id,
				"exit_code":  intValue(p, 0, "exit_code"),
			})
		}
	}
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// ---------- preview / thumbnail / PDF commands ----------

func (s *Server) handleThumbnailCommand(params map[string]any) (map[string]any, error) {
	path := strValue(params, "path")
	size := intValue(params, 192, "size")
	res, err := s.call("thumb", "thumb.generate", map[string]any{"path": path, "size": size})
	if err != nil {
		s.toastError(err, "Thumbnail unavailable")
		return nil, err
	}
	if data := strValue(res, "data"); data != "" && boolValue(res, false, "supported") {
		s.emit(EventThumbnail, map[string]any{"path": path, "size": size, "data": data})
	}
	return map[string]any{}, nil
}

func (s *Server) handlePreviewCommand(params map[string]any) (map[string]any, error) {
	path := strValue(params, "path")
	zoom := 1.0
	if v, ok := params["zoom"]; ok {
		zoom = asFloat(v)
	}
	if path != "" {
		s.requestPreview(path, zoom)
	}
	return map[string]any{}, nil
}

func (s *Server) handleTreeListCommand(params map[string]any) (map[string]any, error) {
	path := strValue(params, "path")
	if path == "" {
		return nil, invalidf("ui.tree_list requires path")
	}
	opts, _ := params["opts"].(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	}
	res, err := s.call("fs", "fs.list", map[string]any{"path": path, "opts": opts})
	if err != nil {
		s.emit(EventTreeEntries, map[string]any{
			"path": path, "entries": []any{}, "error": err.Error(),
		})
		return map[string]any{}, nil
	}
	s.emit(EventTreeEntries, map[string]any{
		"path": path, "entries": res["entries"],
	})
	return map[string]any{}, nil
}

func (s *Server) handleTemplatesListCommand(params map[string]any) (map[string]any, error) {
	dir := ""
	if res, err := s.call("system", "system.templates_dir", map[string]any{"config_dir": s.configDir}); err == nil {
		dir = strValue(res, "path")
	}
	if dir == "" {
		dir = filepath.Join(store.HomeDir(), "Templates")
	}
	templates := []string{}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			if strings.HasSuffix(strings.ToLower(e.Name()), ".trashinfo") || strings.HasPrefix(e.Name(), "lost+found") {
				continue
			}
			templates = append(templates, full)
		}
	}
	return map[string]any{"templates_dir": dir, "templates": templates}, nil
}

func (s *Server) handlePDFPageCommand(params map[string]any) (map[string]any, error) {
	path := strValue(params, "path")
	page := intValue(params, 0, "page")
	zoom := 1.5
	if v, ok := params["zoom"]; ok {
		zoom = asFloat(v)
	}
	if path != "" {
		token := s.nextPreviewToken()
		s.requestPDFPage(path, int(page), zoom, token)
	}
	return map[string]any{}, nil
}

// ---------- sizer / search / global find ----------

func (s *Server) handleSizerCommand(params map[string]any) (map[string]any, error) {
	pane := strValue(params, "pane_id")
	if pane == "" {
		pane = "pane-1"
	}
	paths := asSlice(params["paths"])
	if len(paths) == 0 {
		return map[string]any{}, nil
	}
	s.mu.Lock()
	s.sizerSeq++
	jid := fmt.Sprintf("sizer-%d", s.sizerSeq)
	if old := s.paneSizerJob[pane]; old != "" {
		delete(s.sizerJobPanes, old)
	}
	s.paneSizerJob[pane] = jid
	s.sizerJobPanes[jid] = pane
	ignore := append([]string(nil), s.ignoreDirs...)
	depth := s.sizerDepth
	s.mu.Unlock()

	_, _ = s.call("sizer", "sizer.stop", map[string]any{"job_id": jid})
	ignoreVals := make([]any, 0, len(ignore))
	for _, d := range ignore {
		ignoreVals = append(ignoreVals, d)
	}
	_, err := s.call("sizer", "sizer.start", map[string]any{
		"job_id": jid, "paths": paths, "ignore_dirs": ignoreVals,
		"max_depth": depth, "max_entries": 200000, "max_ms": 2000,
	})
	if err != nil {
		s.mu.Lock()
		delete(s.sizerJobPanes, jid)
		delete(s.paneSizerJob, pane)
		s.mu.Unlock()
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleSearchStartCommand(params map[string]any) (map[string]any, error) {
	p := cloneMap(params)
	jobID := strValue(p, "job_id")
	if jobID == "" {
		s.mu.Lock()
		s.sizerSeq++
		jobID = fmt.Sprintf("search-%d", s.sizerSeq)
		s.mu.Unlock()
		p["job_id"] = jobID
	}
	_, err := s.call("search", "search.start", p)
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleSearchStopCommand(params map[string]any) (map[string]any, error) {
	jobID := strValue(params, "job_id")
	if jobID == "" {
		return map[string]any{}, nil
	}
	_, err := s.call("search", "search.cancel", map[string]any{"job_id": jobID})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleGlobalFindCommand(params map[string]any) (map[string]any, error) {
	query := strValue(params, "query")
	if query == "" {
		s.emit(EventGlobalFinder, map[string]any{"paths": []string{}})
		return map[string]any{}, nil
	}
	s.mu.Lock()
	old := s.activeFinderJob
	s.sizerSeq++
	jobID := fmt.Sprintf("finder-%d", s.sizerSeq)
	s.activeFinderJob = jobID
	s.finderAccum = nil
	s.mu.Unlock()
	if old != "" {
		_, _ = s.call("search", "search.cancel", map[string]any{"job_id": old})
	}
	_, err := s.call("search", "search.start", map[string]any{
		"job_id": jobID, "root": store.HomeDir(), "query": query,
		"mode": "names", "recursive": true,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

// ---------- transfers / PTY ----------

func (s *Server) handleTransferControlCommand(params map[string]any) (map[string]any, error) {
	jobID := intValue(params, 0, "job_id", "jobId")
	op := strValue(params, "op")
	if op == "" {
		op = strValue(params, "operation")
	}
	if op == "" || jobID == 0 {
		return map[string]any{}, nil
	}
	_, err := s.call("transfer", "transfer."+op, map[string]any{"job_id": jobID})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleTransferResolveCommand(params map[string]any) (map[string]any, error) {
	jobID := intValue(params, 0, "job_id", "jobId")
	conflictID := strValue(params, "conflict_id", "conflictId")
	choice := strValue(params, "choice", "action")
	applyAll := boolValue(params, false, "apply_all", "applyAll")
	_, err := s.call("transfer", "transfer.resolve", map[string]any{
		"job_id": jobID, "conflict_id": conflictID, "choice": choice, "apply_all": applyAll,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handlePTYOpenCommand(params map[string]any) (map[string]any, error) {
	id := strValue(params, "session_id", "id")
	if id == "" {
		id = "main"
	}
	cols := intValue(params, 80, "cols")
	rows := intValue(params, 24, "rows")
	cwd := strValue(params, "cwd")
	p := map[string]any{"id": id, "session_id": id, "cols": cols, "rows": rows, "cwd": cwd}
	if shell := strValue(params, "shell"); shell != "" {
		p["shell"] = shell
	}
	_, err := s.call("pty", "pty.open", p)
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handlePTYInputCommand(params map[string]any) (map[string]any, error) {
	id := strValue(params, "session_id", "id")
	if id == "" {
		id = "main"
	}
	data := strValue(params, "data")
	_, err := s.call("pty", "pty.write", map[string]any{"id": id, "data": data})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handlePTYResizeCommand(params map[string]any) (map[string]any, error) {
	id := strValue(params, "session_id", "id")
	if id == "" {
		id = "main"
	}
	_, err := s.call("pty", "pty.resize", map[string]any{
		"id": id, "cols": intValue(params, 80, "cols"), "rows": intValue(params, 24, "rows"),
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handlePTYCloseCommand(params map[string]any) (map[string]any, error) {
	id := strValue(params, "session_id", "id")
	if id == "" {
		id = "main"
	}
	_, err := s.call("pty", "pty.close", map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (s *Server) handleClipboardReadCommand(params map[string]any) (map[string]any, error) {
	res, err := s.call("system", "system.clipboard_read_text", map[string]any{})
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": strValue(res, "text")}, nil
}

func (s *Server) handleClipboardReadFilesCommand(params map[string]any) (map[string]any, error) {
	res, err := s.call("system", "system.clipboard_read_files", map[string]any{})
	if err != nil {
		return nil, err
	}
	paths := stringList(res["paths"])
	if paths == nil {
		paths = []string{}
	}
	return map[string]any{
		"paths": paths,
		"cut":   boolValue(res, false, "cut"),
	}, nil
}

// absPath is a small helper used by preview/actions.
func absPath(path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

var _ = strings.Contains
