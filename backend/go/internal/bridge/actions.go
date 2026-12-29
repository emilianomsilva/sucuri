package bridge

import (
	"os"
	"path/filepath"
	"strings"
)

func stringList(v any) []string {
	var out []string
	for _, x := range asSlice(v) {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (s *Server) handleActionCommand(params map[string]any) (map[string]any, error) {
	actionID := strValue(params, "action_id", "action", "id")
	if actionID == "" {
		return nil, invalidf("ui.action requires action_id")
	}
	payload, _ := params["payload"].(map[string]any)
	if payload == nil {
		payload, _ = params["data"].(map[string]any)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	s.handleAction(actionID, payload)
	return map[string]any{}, nil
}

func (s *Server) mutationDone(res map[string]any, err error) {
	if err != nil {
		s.toastError(err, "Operation failed")
		return
	}
	if v, ok := res["ok"].(bool); ok && !v {
		s.toast("Operation failed")
		return
	}
	s.refreshAllTabs()
}

func (s *Server) mutate(params map[string]any) {
	res, err := s.call("fs", "fs.mutate", params)
	s.mutationDone(res, err)
}

func (s *Server) handleAction(actionID string, payload map[string]any) {
	paneID := strValue(payload, "pane_id")
	switch actionID {
	case "system.mount", "system.unmount", "system.eject":
		if _, err := s.call("system", actionID, payload); err != nil {
			s.toastError(err, "Device operation failed")
		}
		return
	case "gvfs.mount_remote":
		if _, err := s.call("system", "system.mount_remote", payload); err != nil {
			s.toastError(err, "Device operation failed")
		}
		return
	case "fs.restore":
		paths := stringList(payload["paths"])
		if len(paths) == 0 {
			if p := strValue(payload, "path"); p != "" {
				paths = []string{p}
			}
		}
		for _, p := range paths {
			s.mutate(map[string]any{"kind": "restore", "path": p})
		}
		return
	case "fs.restore_all", "fs.empty_trash":
		kind := "restore_all"
		if actionID == "fs.empty_trash" {
			kind = "empty_trash"
		}
		s.mutate(map[string]any{"kind": kind})
		return
	case "fs.remove_recent":
		paths := stringList(payload["paths"])
		if len(paths) == 0 {
			if p := strValue(payload, "path"); p != "" {
				paths = []string{p}
			}
		}
		for _, p := range paths {
			if _, err := s.call("fs", "fs.remove_recent", map[string]any{"path": p}); err != nil {
				s.toastError(err, "Operation failed")
			} else {
				s.refreshActivePane("")
			}
		}
		return
	case "file.openLocation":
		target := strValue(payload, "path")
		if target == "" {
			paths := stringList(payload["paths"])
			if len(paths) > 0 {
				target = paths[0]
			}
		}
		if target == "" {
			return
		}
		dir := filepath.Dir(absPath(target))
		if paneID == "" {
			paneID = "pane-1"
		}
		tab, opts := s.activeTabForPane(paneID)
		if opts == nil {
			opts = map[string]any{}
		}
		s.handleNavigate(paneID, tab, dir, opts)
		return
	case "fs.mutate", "fs.rename":
		p := cloneMap(payload)
		if actionID == "fs.rename" {
			p["kind"] = "rename"
		}
		s.mutate(p)
		return
	case "fs.trash", "fs.delete":
		kind := "trash"
		if actionID == "fs.delete" {
			kind = "delete"
		}
		for _, p := range stringList(payload["paths"]) {
			s.mutate(map[string]any{"kind": kind, "path": p, "recursive": true})
		}
		return
	case "file.batchRename":
		dir := strValue(payload, "dir")
		for _, v := range asSlice(payload["steps"]) {
			st, _ := v.(map[string]any)
			if st == nil {
				continue
			}
			oldN := strValue(st, "old")
			newN := strValue(st, "new")
			if oldN == "" || newN == "" || oldN == newN {
				continue
			}
			s.mutate(map[string]any{
				"kind": "rename", "path": filepath.Join(dir, oldN), "target": newN,
			})
		}
		return
	case "transfer.start", "file.paste":
		var items []any
		for _, src := range stringList(payload["srcs"]) {
			it := map[string]any{"src": src}
			if dn := strValue(payload, "dest_name", "destName"); dn != "" {
				it["destName"] = dn
			}
			items = append(items, it)
		}
		kind := strValue(payload, "kind")
		if kind == "" {
			kind = strValue(payload, "mode")
		}
		if len(items) == 0 && actionID == "file.paste" {
			if res, err := s.call("system", "system.clipboard_read_files", map[string]any{}); err == nil {
				for _, src := range stringList(res["paths"]) {
					if src != "" {
						items = append(items, map[string]any{"src": src})
					}
				}
				if len(items) > 0 && kind == "" && boolValue(res, false, "cut") {
					kind = "move"
				}
			}
		}
		if len(items) == 0 {
			return
		}
		if kind == "" {
			kind = "copy"
		}
		p := map[string]any{
			"kind": kind, "dest_dir": strValue(payload, "dest_dir"), "items": items,
		}
		if v, ok := payload["conflict_policy"]; ok {
			p["conflict_policy"] = v
		}
		if res, err := s.call("transfer", "transfer.start", p); err != nil {
			s.toastError(err, "Transfer failed")
		} else if id, ok := res["job_id"]; ok {
			s.mu.Lock()
			s.transferDestDir[fmtAny(id)] = strValue(payload, "dest_dir")
			s.mu.Unlock()
		}
		return
	case "file.properties":
		path := strValue(payload, "path")
		if path == "" {
			return
		}
		entry, err := s.call("fs", "fs.stat", map[string]any{"path": path})
		if err != nil {
			s.toastError(err, "Properties unavailable")
			return
		}
		media, _ := s.call("fs", "fs.probe_media", map[string]any{"path": path})
		s.emit(EventProperties, map[string]any{"entry": entry, "media": media})
		return
	case "emoji.search":
		req := strValue(payload, "request_id")
		res, err := s.call("system", "system.search_emojis", map[string]any{
			"query": strValue(payload, "query"), "category": strValue(payload, "category"),
			"limit": intValue(payload, 240, "limit"),
		})
		out := map[string]any{"request_id": req, "emojis": []any{}}
		if err != nil {
			out["error"] = err.Error()
		} else {
			out["emojis"] = res["emojis"]
		}
		s.emit(EventEmojiResults, out)
		return
	case "fs.set_emoji":
		p := cloneMap(payload)
		if _, err := s.call("fs", "fs.set_emoji", p); err != nil {
			s.toastError(err, "Operation failed")
			return
		}
		s.refreshActivePane("")
		return
	case "fs.apply_properties":
		path := strValue(payload, "path")
		if path == "" {
			return
		}
		if octal := strValue(payload, "octal"); octal != "" {
			res, err := s.call("fs", "fs.mutate", map[string]any{"kind": "chmod", "path": path, "target": octal})
			if err != nil {
				s.toastError(err, "Failed to change permissions")
			} else if ok, has := res["ok"].(bool); has && !ok {
				s.toast("Failed to change permissions")
			}
		}
		owner := strValue(payload, "owner")
		group := strValue(payload, "group")
		if owner != "" || group != "" {
			res, err := s.call("fs", "fs.mutate", map[string]any{
				"kind": "chown", "path": path, "owner": owner, "group": group,
			})
			if err != nil {
				s.toastError(err, "Failed to change ownership")
			} else if ok, has := res["ok"].(bool); has && !ok {
				s.toast("Failed to change ownership")
			}
		}
		if _, ok := payload["emoji"]; ok {
			if _, err := s.call("fs", "fs.set_emoji", map[string]any{
				"path": path, "emoji": strValue(payload, "emoji"),
			}); err != nil {
				s.toastError(err, "Operation failed")
			}
		}
		s.refreshActivePane("")
		return
	case "file.toggleStar":
		path := strValue(payload, "path")
		if path == "" {
			return
		}
		meta, err := s.call("fs", "fs.get_metadata", map[string]any{"path": path})
		if err != nil {
			s.toastError(err, "Operation failed")
			return
		}
		starred := boolValue(meta, false, "starred")
		if _, err := s.call("fs", "fs.set_starred", map[string]any{
			"path": path, "starred": !starred,
		}); err != nil {
			s.toastError(err, "Operation failed")
			return
		}
		s.refreshActivePane("")
		return
	case "tools.hash":
		path := strValue(payload, "path")
		if path == "" {
			return
		}
		res, err := s.call("hash", "hash.file", map[string]any{"path": path, "algorithm": "sha256"})
		if err != nil {
			s.toastError(err, "Hash failed")
			return
		}
		title := "SHA-256 — " + filepath.Base(path)
		s.emit(EventTextResult, map[string]any{"title": title, "text": strValue(res, "digest")})
		return
	case "archive.create", "archive.extract", "archive.extractHere":
		p := cloneMap(payload)
		method := actionID
		if actionID == "archive.extractHere" {
			method = "archive.extract"
			p["archive"] = strValue(payload, "path")
			p["dest_dir"] = strValue(payload, "dir")
		}
		res, err := s.call("archive", method, p)
		if err != nil {
			s.toast(err.Error())
			return
		}
		if ok, has := res["ok"].(bool); has && !ok {
			s.toast("Archive operation failed")
			return
		}
		donePath := strValue(res, "path")
		if donePath == "" {
			s.toast("Archive ready")
		} else {
			s.toast("Archive ready: " + donePath)
		}
		s.refreshActivePane("")
		return
	case "file.openWith":
		path := strValue(payload, "path")
		if path == "" {
			return
		}
		res, err := s.call("system", "system.open_with", map[string]any{"path": path})
		if err != nil {
			s.toastError(err, "Open with failed")
			return
		}
		s.emit(EventOpenWithApps, map[string]any{
			"path": path, "mime": res["mime"], "apps": res["apps"],
		})
		return
	case "system.open_with_app":
		if _, err := s.call("system", "system.open_with_app", payload); err != nil {
			s.toastError(err, "Open failed")
		}
		if boolValue(payload, false, "set_default") {
			_, _ = s.call("system", "system.set_default_app", payload)
		}
		return
	case "file.openEditor":
		if _, err := s.call("system", "system.open_editor", payload); err != nil {
			s.toastError(err, "Open failed")
		}
		return
	case "tools.openTerminalHere":
		target := strValue(payload, "path")
		dir := strValue(payload, "dir")
		if fi, err := statPath(target); err == nil && fi.IsDir() {
			dir = target
		}
		req := map[string]any{"dir": dir}
		if app := strValue(payload, "app"); app != "" {
			req["app"] = app
		}
		_, _ = s.call("system", "system.open_terminal", req)
		return
	case "system.setWallpaper":
		_, _ = s.call("system", "system.set_wallpaper", payload)
		return
	case "system.log_error":
		if _, err := s.call("system", "system.log_error", payload); err != nil {
			s.toastError(err, "Could not write diagnostic log")
		}
		return
	case "clipboard.write_files":
		_, _ = s.call("system", "system.clipboard_write_files", payload)
		return
	case "clipboard.write_text":
		_, _ = s.call("system", "system.clipboard_write", map[string]any{
			"text": strValue(payload, "text"),
		})
		return
	case "system.run_program":
		if _, err := s.call("system", "system.run_program", payload); err != nil {
			s.toastError(err, "Run failed")
		}
		return
	case "system.run_program_in_terminal":
		if _, err := s.call("system", "system.run_program_in_terminal", payload); err != nil {
			s.toastError(err, "Run failed")
		}
		return
	case "system.set_default_manager":
		if _, err := s.call("system", "system.set_default_manager", payload); err != nil {
			s.toastError(err, "Could not change file association")
		}
		return
	case "config.import_theme":
		p := map[string]any{"config_dir": s.configDir, "theme": payload}
		if _, err := s.call("config", "config.import_theme", p); err != nil {
			s.toastError(err, "Theme import failed")
		}
		return
	}
	if strings.HasPrefix(actionID, "system.run_action:") {
		_, _ = s.call("system", "system.run_action", map[string]any{
			"action_id": actionID[len("system.run_action:"):], "paths": payload["paths"],
			"config_dir": s.configDir,
		})
		return
	}
	switch actionID {
	case "file.symlink", "file.hardlink":
		kind := "symlink"
		if actionID == "file.hardlink" {
			kind = "hardlink"
		}
		p := cloneMap(payload)
		p["kind"] = kind
		if _, ok := p["target_name"]; !ok && p["targetName"] == nil {
			if v := strValue(p, "target"); v == "" {
				// payload.target holds link name in some dialogs; caller supplies targetName/target.
			}
		}
		s.mutate(p)
		return
	case "file.newFolder", "file.newFile":
		kind := "mkdir"
		if actionID == "file.newFile" {
			kind = "mkfile"
		}
		s.mutate(map[string]any{
			"kind": kind, "path": strValue(payload, "path", "dir"),
			"target": strValue(payload, "target", "name"),
		})
		return
	default:
		// UI-level commands and unknown actions are no-ops at the bridge.
		return
	}
}

func fmtAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return formatInt(asInt64(v))
}

func statPath(path string) (os.FileInfo, error) {
	return os.Stat(path)
}
