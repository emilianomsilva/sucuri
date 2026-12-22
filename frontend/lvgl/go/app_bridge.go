package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (a *App) handleBridgeEvent(ev BridgeEvent) {
	p := ev.Params
	if p == nil {
		p = map[string]any{}
	}
	switch ev.Event {
	case "bridge.settings":
		sm := asMap(p["settings"])
		if sm != nil {
			if v := nestedVal(sm, "appearance", "themeId"); v != nil {
				a.themeID = themeKey(asString(v, "catppuccin_mocha"))
			}
		}
		a.applySavedSettings(sm)
		a.renderAll()
		a.updateSettingsControls()
	case "bridge.layout":
		layout := asMap(p["layout"])
		if layout == nil {
			layout = asMap(p["session"])
		}
		a.restoreLayout(layout)
	case "bridge.places":
		places := make([]Place, 0)
		for _, v := range asSlice(p["places"]) {
			m := asMap(v)
			if m == nil {
				continue
			}
			path := asString(m["path"], "")
			if path == "" {
				continue
			}
			key := asString(m["key"], "")
			label := asString(m["label"], key)
			icon := asString(m["icon"], "")
			if key != "" {
				icon = iconForPlace(key)
			}
			places = append(places, Place{Key: key, Label: label, Path: path, Icon: icon})
		}
		a.places = places
		a.renderSidebar()
	case "bridge.actions":
		a.userActions = nil
		for _, v := range asSlice(p["actions"]) {
			m := asMap(v)
			if m == nil {
				continue
			}
			id := asString(m["id"], "")
			if id == "" {
				continue
			}
			a.userActions = append(a.userActions, UserAction{
				ID: id, Name: asString(m["name"], id), Scope: asString(m["scope"], ""),
			})
		}
	case "bridge.window_state":
		if st := asMap(p["state"]); st != nil {
			x := int(asInt64(st["x"], 0))
			y := int(asInt64(st["y"], 0))
			w := int(asInt64(st["width"], 0))
			h := int(asInt64(st["height"], 0))
			if w > 0 && h > 0 {
				ApplyWindowState(x, y, w, h, asBool(st["maximized"], false), asBool(st["fullscreen"], false))
			}
		}
	case "bridge.bookmarks":
		bookmarks := make([]Place, 0)
		for _, v := range asSlice(p["bookmarks"]) {
			m := asMap(v)
			if m == nil {
				continue
			}
			path := asString(m["path"], "")
			if path == "" {
				continue
			}
			label := asString(m["label"], asString(m["name"], filepath.Base(path)))
			bookmarks = append(bookmarks, Place{Key: path, Label: label, Path: path, Icon: "folder"})
		}
		a.bookmarks = bookmarks
		a.renderSidebar()
	case "bridge.drives":
		a.drives = parseDrives(p["drives"], false)
		a.renderSidebar()
	case "bridge.mountable":
		a.mountable = parseDrives(p["devices"], true)
		a.renderSidebar()
	case "bridge.entries":
		a.handleEntriesEvent(p)
	case "bridge.tree_entries":
		path := asString(p["path"], "")
		if path != "" {
			entries := make([]Entry, 0)
			for _, v := range asSlice(p["entries"]) {
				e := entryFromJSON(v)
				if !e.IsZero {
					entries = append(entries, e)
				}
			}
			a.treeCache[path] = entries
			a.renderSidebar()
			for _, ps := range a.paneUI {
				if ps != nil && ps.pane != nil {
					if t := ps.pane.activeTab(); t != nil && (t.ViewMode == "tree" || t.ViewMode == "columns") {
						a.renderPaneRows(ps)
					}
				}
			}
			a.syncActiveWidgets()
		}
	case "bridge.folder_sizes":
		sizes := map[string]uint64{}
		for _, v := range asSlice(p["items"]) {
			m := asMap(v)
			if m == nil {
				continue
			}
			path := asString(m["path"], "")
			if path == "" {
				continue
			}
			total := asUint64(m["total_bytes"], asUint64(m["totalBytes"], 0))
			sizes[path] = total
		}
		if len(sizes) > 0 {
			for _, pane := range a.allPanes() {
				for _, t := range pane.Tabs {
					for i := range t.Entries {
						if t.Entries[i].IsDir {
							if sz, ok := sizes[t.Entries[i].Path]; ok {
								t.Entries[i].Size = sz
							}
						}
					}
				}
			}
			for _, ps := range a.paneUI {
				a.renderPaneRows(ps)
			}
			a.syncActiveWidgets()
		}
		SetSubjectBool("sizer_calculating", false)
		a.updateStatus()
	case "bridge.select_paths":
		paneID := asString(p["pane_id"], "")
		tabID := asString(p["tab_id"], "")
		var target *Tab
		if paneID != "" {
			pane := a.findPane(paneID)
			if pane != nil {
				if tabID != "" {
					for _, t := range pane.Tabs {
						if t.ID == tabID {
							target = t
							break
						}
					}
				}
				if target == nil {
					target = pane.activeTab()
				}
				a.activePaneID = paneID
			}
		}
		if target == nil {
			target = a.activeTab()
		}
		if target != nil {
			target.Selected = map[string]bool{}
			for _, s := range asStringSlice(p["paths"]) {
				target.Selected[s] = true
			}
			if ps := a.activePaneState(); ps != nil {
				a.renderPaneRows(ps)
				a.syncActiveWidgets()
			}
			a.updateRowSelection()
			a.updateStatus()
		}
	case "bridge.search_batch":
		a.handleSearchBatch(p)
	case "bridge.global_finder_results":
		a.finderHits = asStringSlice(p["paths"])
		a.renderFinderResults()
	case "bridge.transfer_progress", "bridge.transfer_done", "bridge.transfer_cancelled":
		a.handleTransferEvent(ev.Event, p)
	case "bridge.transfer_conflict":
		a.handleTransferConflict(p)
	case "bridge.pty_data":
		chunk := asString(p["chunk"], asString(p["data"], ""))
		a.ptyOut += chunk
		if len(a.ptyOut) > 40000 {
			a.ptyOut = a.ptyOut[len(a.ptyOut)-40000:]
		}
		a.appendPTY(chunk)
	case "bridge.pty_exit":
		a.ptyStarted = false
		a.ptyExitCode = int(asInt64(p["exit_code"], -1))
		a.appendPTY(fmt.Sprintf("\n[process exited with code %d]\n", a.ptyExitCode))
	case "bridge.thumbnail":
		path := asString(p["path"], "")
		if path != "" {
			if png := decodeB64(asString(p["data"], "")); len(png) > 0 {
				a.thumbnails[path] = NewImagePng(png)
				if t := a.activeTab(); t != nil {
					for _, e := range t.Entries {
						if e.Path == path {
							a.renderRows()
							break
						}
					}
				}
			}
		}
	case "bridge.preview_image":
		a.showPreviewImage(asString(p["path"], ""), asString(p["title"], ""), asString(p["data"], ""))
	case "bridge.preview_text":
		a.showPreviewText(asString(p["path"], ""), asString(p["title"], ""), asString(p["text"], ""), asBool(p["truncated"], false))
	case "bridge.preview_markdown":
		a.showPreviewMarkdown(asString(p["path"], ""), asString(p["title"], ""), asString(p["text"], ""))
	case "bridge.preview_pdf":
		a.showPreviewPDF(asString(p["path"], ""), asString(p["title"], ""),
			int(asInt64(p["page"], 0)), int(asInt64(p["page_count"], 0)),
			asString(p["png_base64"], ""), asString(p["text"], ""))
	case "bridge.preview_meta":
		a.showPreviewMeta(asString(p["path"], ""), asString(p["title"], ""), asString(p["text"], ""))
		if poster := asString(p["poster_b64"], asString(p["poster_base64"], asString(p["poster"], ""))); poster != "" {
			a.showPreviewPoster(poster)
		}
	case "bridge.properties":
		a.openPropertiesOverlay(asMap(p["entry"]), asMap(p["media"]))
	case "bridge.open_with_apps":
		a.openOpenWithOverlay(asMap(p))
	case "bridge.text_result":
		o := a.openOverlay("text_result")
		if o != nil {
			SetLabelText(o.Obj("tr_result_text"), asString(p["text"], ""))
		}
	case "bridge.message":
		a.openMessage(asString(p["title"], "Sucuri"), asString(p["message"], ""))
	case "bridge.toast":
		if msg := asString(p["message"], ""); msg != "" {
			a.toast(msg)
		}
	case "bridge.emoji_results":
		a.handleEmojiResults(p)
	case "bridge.ready":
		if t := a.activeTab(); t != nil && t.Path == "" {
			a.navigateHome()
		}
	default:
		// Ignore metadata-only events not consumed by this shell.
	}
}

func parseDrives(v any, mountable bool) []Drive {
	out := make([]Drive, 0)
	for _, item := range asSlice(v) {
		m := asMap(item)
		if m == nil {
			continue
		}
		path := asString(m["path"], asString(m["mount_point"], asString(m["device"], "")))
		if path == "" {
			continue
		}
		name := asString(m["name"], path)
		out = append(out, Drive{
			Name:       name,
			Path:       path,
			FreeBytes:  asUint64(m["free_bytes"], asUint64(m["freeBytes"], 0)),
			TotalBytes: asUint64(m["total_bytes"], asUint64(m["totalBytes"], 0)),
			Mountable:  mountable,
		})
	}
	return out
}

func (a *App) handleEntriesEvent(p map[string]any) {
	paneID := asString(p["pane_id"], asString(p["paneId"], ""))
	if paneID == "" {
		paneID = a.activePaneID
	}
	pane := a.findPane(paneID)
	if pane == nil {
		return
	}
	tabID := asString(p["tab_id"], asString(p["tabId"], "tab-1"))
	path := asString(p["path"], "")
	t := a.ensureTab(paneID, tabID, path)
	if t == nil {
		return
	}
	if path != "" {
		t.Path = path
	}
	t.Entries = t.Entries[:0]
	for _, v := range asSlice(p["entries"]) {
		e := entryFromJSON(v)
		if !e.IsZero {
			t.Entries = append(t.Entries, e)
		}
	}
	t.FileCount = int(asInt64(p["fileCount"], asInt64(p["file_count"], 0)))
	t.DirCount = int(asInt64(p["dirCount"], asInt64(p["dir_count"], 0)))
	if t.FileCount == 0 && t.DirCount == 0 {
		for _, e := range t.Entries {
			if e.IsDir {
				t.DirCount++
			} else {
				t.FileCount++
			}
		}
	}
	t.Bytes = asInt64(p["directBytes"], asInt64(p["direct_bytes"], 0))
	if len(t.History) == 0 {
		t.History = []string{t.Path}
		t.HistIdx = 0
	}
	if a.pendingSelect != "" && filepath.Dir(a.pendingSelect) == t.Path {
		t.Selected = map[string]bool{a.pendingSelect: true}
		a.pendingSelect = ""
	}
	if ps := a.paneUI[paneID]; ps != nil {
		a.renderPaneTabs(ps)
		a.renderPaneBreadcrumbs(ps)
		a.renderPaneRows(ps)
	}
	if paneID == a.activePaneID {
		a.syncActiveWidgets()
	}
	a.updateStatus()
	if paneID == a.activePaneID && a.showPreview {
		a.updatePreviewSelection()
	}
}

func (a *App) restoreLayout(layout map[string]any) {
	if layout == nil {
		return
	}
	root := layout["root"]
	if root == nil {
		root = layout
	}
	a.panes = nil
	a.paneUI = nil
	tree := a.parseLayoutNode(root)
	if tree == nil {
		return
	}
	a.layout = tree
	a.rebuildPaneOrder()
	activeID := asString(layout["active_pane_id"], "")
	if activeID == "" || a.findPane(activeID) == nil {
		if panes := a.allPanes(); len(panes) > 0 {
			activeID = panes[0].ID
		}
	}
	a.activePaneID = activeID
	if ui := asMap(layout["ui"]); ui != nil {
		a.applyWorkspaceState(ui)
	}
	a.syncActivePaneAppearanceFields()
	a.renderPaneTree()
	a.applyActiveTabModeSubjects()
	for _, pane := range a.allPanes() {
		for _, t := range pane.Tabs {
			if t.Path == "" {
				continue
			}
			opts := map[string]any{
				"showHidden": a.showHidden, "showSystemFiles": a.showSystem,
				"sortBy": t.SortBy, "sortOrder": t.SortOrder, "sortFoldersFirst": a.sortFoldersFirst,
			}
			if a.bridge != nil {
				a.bridge.Request("ui.navigate", map[string]any{
					"pane_id": pane.ID, "tab_id": t.ID, "path": t.Path, "opts": opts,
				})
			}
		}
	}
	if a.showTerminal {
		a.termFocused = true
		a.ensurePTY()
	}
	if a.showPreview {
		a.updatePreviewSelection()
	}
}

func (a *App) parseLayoutNode(v any) *PaneLayout {
	m := asMap(v)
	if m == nil {
		return nil
	}
	if asString(m["type"], "") == "split" || m["first"] != nil || m["second"] != nil {
		ori := asString(m["orientation"], asString(m["direction"], "horizontal"))
		if ori == "horizontal" || ori == "vertical" {
			// already an orientation
		} else {
			ori = "horizontal"
		}
		ratio := 0.5
		if f, ok := m["ratio"].(float64); ok && f >= 0.15 && f <= 0.85 {
			ratio = f
		} else if i, ok := m["ratio"].(int); ok && i >= 15 && i <= 85 {
			ratio = float64(i) / 100.0
		}
		first := a.parseLayoutNode(m["first"])
		second := a.parseLayoutNode(m["second"])
		if first == nil {
			return second
		}
		if second == nil {
			return first
		}
		return &PaneLayout{Orientation: ori, Ratio: ratio, First: first, Second: second}
	}
	paneID := asString(m["id"], "")
	if paneID == "" {
		paneID = a.nextPaneID()
	}
	if existing := a.findPane(paneID); existing != nil {
		// Reuse ID only when rebuilding; avoid duplicate objects.
		paneID = a.nextPaneID()
	}
	pane := &Pane{ID: paneID, Appearance: parsePaneAppearance(m["appearance"])}
	activeID := asString(m["active_tab_id"], "")
	for i, tv := range asSlice(m["tabs"]) {
		tm := asMap(tv)
		if tm == nil {
			continue
		}
		id := asString(tm["id"], "")
		if id == "" {
			id = a.nextTabID()
		}
		tab := &Tab{
			ID:         id,
			Path:       asString(tm["path"], ""),
			ViewMode:   asString(tm["view_mode"], "list"),
			SortBy:     asString(tm["sort_by"], "name"),
			SortOrder:  asString(tm["sort_order"], "asc"),
			Selected:   map[string]bool{},
			Filter:     asString(tm["filter"], ""),
			Appearance: parsePaneAppearance(tm["appearance"]),
		}
		if tab.ViewMode == "" {
			tab.ViewMode = "list"
		}
		for _, sp := range asStringSlice(tm["selected"]) {
			tab.Selected[sp] = true
		}
		hist := asStringSlice(tm["history"])
		if len(hist) > 0 {
			tab.History = hist
			tab.HistIdx = clampInt(int(asInt64(tm["hist_index"], int64(len(hist)-1))), 0, len(hist)-1)
		} else if tab.Path != "" {
			tab.History = []string{tab.Path}
			tab.HistIdx = 0
		}
		pane.Tabs = append(pane.Tabs, tab)
		if id == activeID {
			pane.Active = i
		}
	}
	if len(pane.Tabs) == 0 {
		path := asString(m["path"], "")
		t := &Tab{ID: a.nextTabID(), Path: path, ViewMode: "list", SortBy: "name", SortOrder: "asc", Selected: map[string]bool{}}
		if path != "" {
			t.History = []string{path}
			t.HistIdx = 0
		}
		pane.Tabs = []*Tab{t}
	}
	return &PaneLayout{Pane: pane}
}

func firstPaneLeaf(v any) map[string]any {
	m := asMap(v)
	if m == nil {
		return nil
	}
	if asString(m["type"], "") == "split" || m["first"] != nil || m["second"] != nil {
		if l := firstPaneLeaf(m["first"]); l != nil {
			return l
		}
		return firstPaneLeaf(m["second"])
	}
	if len(asSlice(m["tabs"])) > 0 || asString(m["id"], "") != "" {
		return m
	}
	return nil
}

func (a *App) handleSearchBatch(p map[string]any) {
	jobID := asString(p["job_id"], asString(p["jobId"], ""))
	if a.searchJob != "" && jobID != "" && jobID != a.searchJob {
		return
	}
	for _, hv := range asSlice(p["hits"]) {
		hm := asMap(hv)
		if hm == nil {
			continue
		}
		path := asString(hm["path"], "")
		if path == "" {
			continue
		}
		name := asString(hm["name"], filepath.Base(path))
		a.searchHits = append(a.searchHits, Entry{
			Name: name, Path: path, IsDir: asBool(hm["isDir"], false),
			Extension: strings.TrimPrefix(filepath.Ext(name), "."),
		})
	}
	a.renderSearchResults()
	if st := a.w("search_status"); st != nil {
		SetLabelText(st, fmt.Sprintf("%d results", len(a.searchHits)))
	}
	if asBool(p["done"], false) {
		SetSubjectBool("search_running", false)
		a.searchJob = ""
	}
}

func (a *App) handleTransferEvent(ev string, p map[string]any) {
	jobID := fmt.Sprint(p["job_id"])
	if jobID == "<nil>" || jobID == "" {
		jobID = asString(p["jobId"], "")
	}
	if jobID == "" {
		return
	}
	job := a.transfers[jobID]
	if job == nil {
		job = map[string]any{"job_id": jobID}
		a.transfers[jobID] = job
		a.transferOrder = append(a.transferOrder, jobID)
	}
	state := "running"
	if ev == "bridge.transfer_done" {
		state = "done"
		SetSubjectBool("transfer_conflict", false)
	} else if ev == "bridge.transfer_cancelled" {
		state = "cancelled"
	}
	if s := asString(p["state"], ""); s != "" {
		state = s
	}
	job["state"] = state
	job["name"] = asString(p["name"], asString(p["label"], jobID))
	if frac, ok := p["frac"].(float64); ok {
		SetBarValue(a.w("tr_progress_bar"), int(frac*100))
	}
	if a.selectedXfer == "" {
		a.selectedXfer = jobID
	}
	a.renderTransfers()
	if errorsList := asStringSlice(p["errors"]); len(errorsList) > 0 {
		a.failures = append(a.failures, errorsList...)
	}
}

func (a *App) handleTransferConflict(p map[string]any) {
	jobID := fmt.Sprint(p["job_id"])
	if jobID == "<nil>" || jobID == "" {
		jobID = asString(p["jobId"], "")
	}
	a.selectedXfer = jobID
	a.conflictID = asString(p["conflict_id"], asString(p["conflictId"], ""))
	if !a.showTransfers {
		a.showTransfers = true
		SetSubjectBool("show_transfers", true)
	}
	SetSubjectBool("transfer_conflict", true)
	SetSubjectBool("merge_disabled", !asBool(p["is_dir"], false))
	if o := a.w("tr_conflict_lbl"); o != nil {
		msg := asString(p["message"], "")
		if msg == "" && asString(p["dest_name"], "") != "" {
			msg = "“" + asString(p["dest_name"], "") + "” already exists."
		} else if msg == "" {
			msg = "A file name conflict occurred"
		}
		SetLabelText(o, msg)
	}
}

func (a *App) openPropertiesOverlay(entry, media map[string]any) {
	o := a.openOverlay("properties")
	if o == nil {
		return
	}
	a.propSugHits = make(map[uintptr]string)
	a.propsPath = asString(entry["path"], "")
	a.propsEmoji = asString(entry["emoji"], "")
	var lines []string
	if entry != nil {
		lines = append(lines,
			"Name: "+asString(entry["name"], ""),
			"Path: "+asString(entry["path"], ""),
			"Type: "+map[bool]string{true: "Folder", false: "File"}[asBool(entry["isDir"], false)],
			"Size: "+formatSize(asUint64(entry["size"], 0)),
			"Modified: "+formatModified(asInt64(entry["modified"], 0)),
			"Mode: "+asString(entry["mode"], ""),
		)
		if media != nil {
			if v := asString(media["summary"], asString(media["mime"], "")); v != "" {
				lines = append(lines, "Media: "+v)
			}
		}
		SetTextareaText(o.Obj("pr_owner"), asString(entry["owner"], ""))
		SetTextareaText(o.Obj("pr_group"), asString(entry["group"], ""))
		if mode := asString(entry["mode"], ""); mode != "" {
			SetLabelText(o.Obj("pr_octal"), "Octal: "+octalForMode(mode))
			populatePermissionChecks(o, mode)
		}
	}
	SetTextareaText(o.Obj("pr_emoji"), a.propsEmoji)
	SetLabelText(o.Obj("pr_emoji_preview"), glyphOrDot(a.propsEmoji))
	for i := 0; i < 64; i++ {
		btn := o.Obj(fmt.Sprintf("pr_sug_%d", i))
		if btn == nil {
			break
		}
		if emoji := strings.TrimSpace(ChildLabelText(btn)); emoji != "" {
			a.propSugHits[objKey(btn)] = emoji
		}
	}
	SetLabelText(o.Obj("pr_info"), strings.Join(lines, "\n"))
}

func populatePermissionChecks(o *Overlay, mode string) {
	m := mode
	if len(m) == 10 {
		m = m[1:]
	}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			idx := r*3 + c
			checked := idx < len(m) && m[idx] != '-'
			SetChecked(o.Obj(fmt.Sprintf("pr_perm_%d_%d", r, c)), checked)
		}
	}
}

func octalForMode(mode string) string {
	m := mode
	if len(m) == 10 {
		m = m[1:]
	}
	if len(m) < 9 {
		return "0000"
	}
	var b strings.Builder
	b.WriteByte('0')
	for r := 0; r < 3; r++ {
		v := 0
		for c := 0; c < 3; c++ {
			ch := m[r*3+c]
			if ch != '-' && ch != 'S' && ch != 'T' && ch != 's' && ch != 't' {
				v |= 1 << (2 - c)
			}
			if (ch == 's' || ch == 't') && c == 2 {
				// setuid/setgid/sticky flags ignored in the 3-digit subset.
			}
		}
		b.WriteByte(byte('0' + v))
	}
	return b.String()
}

func modeFromPermissionChecks(o *Overlay) string {
	var b strings.Builder
	b.WriteByte('-')
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			if IsChecked(o.Obj(fmt.Sprintf("pr_perm_%d_%d", r, c))) {
				switch c {
				case 0:
					b.WriteByte('r')
				case 1:
					b.WriteByte('w')
				case 2:
					b.WriteByte('x')
				}
			} else {
				b.WriteByte('-')
			}
		}
	}
	return b.String()
}

func (a *App) openOpenWithOverlay(p map[string]any) {
	o := a.openOverlay("open_with")
	if o == nil {
		return
	}
	a.openWithPath = asString(p["path"], "")
	a.openWithMime = asString(p["mime"], "")
	a.openWithApp = ""
	SetLabelText(o.Obj("ow_desc"), "Open file with:")
	var items []ActionRowItem
	var actions []func()
	for _, v := range asSlice(p["apps"]) {
		m := asMap(v)
		if m == nil {
			continue
		}
		name := asString(m["name"], asString(m["id"], "Application"))
		id := asString(m["id"], name)
		items = append(items, ActionRowItem{Label: name, Detail: asString(m["generic_name"], ""), Icon: "settings"})
		appID := id
		appName := name
		actions = append(actions, func() {
			a.openWithApp = appID
			if a.overlay != nil {
				SetLabelText(a.overlay.Obj("ow_desc"), "Open with: "+appName)
			}
		})
	}
	a.renderActionRows("openwith", o.Obj("ow_list"), items, actions)
}

func (a *App) handleEmojiResults(p map[string]any) {
	o := a.overlay
	if o == nil || o.id != "emoji_picker" {
		return
	}
	var emojis []string
	for _, v := range asSlice(p["emojis"]) {
		if m := asMap(v); m != nil {
			e := asString(m["glyph"], asString(m["emoji"], asString(m["e"], "")))
			if e != "" {
				emojis = append(emojis, e)
			}
		} else if str, ok := v.(string); ok && str != "" {
			emojis = append(emojis, str)
		}
	}
	hits := make(map[uintptr]func())
	if len(emojis) > 0 {
		rows := RenderEmojiCells(o.Obj("ep_grid"), emojis)
		a.emojiRows = rows
		for i := 0; i < rows.Len() && i < len(emojis); i++ {
			emoji := emojis[i]
			hits[objKey(rows.Root(i))] = func() {
				a.selectedEmoji = emoji
				SetSubjectBool("settings_error", false)
				if a.propsPath != "" {
					a.applyPropertyEmoji(emoji)
				} else {
					a.closeOverlay()
				}
			}
		}
	} else {
		a.emojiRows = RenderEmojiCells(o.Obj("ep_grid"), nil)
	}
	a.dynOwners["emoji"] = hits
	if errMsg := asString(p["error"], ""); errMsg != "" {
		setSettingsError(o.Obj("ep_error"), errMsg)
	}
}

func setSettingsError(lbl Obj, msg string) {
	if msg != "" {
		SetLabelText(lbl, msg)
		SetSubjectBool("settings_error", true)
	} else {
		SetSubjectBool("settings_error", false)
	}
}

func (a *App) applyPropertyEmoji(emoji string) {
	a.propsEmoji = emoji
	if a.overlayID == "properties" && a.overlay != nil {
		SetTextareaText(a.overlay.Obj("pr_emoji"), emoji)
		SetLabelText(a.overlay.Obj("pr_emoji_preview"), glyphOrDot(emoji))
		return
	}
	if a.propsPath != "" {
		a.sendAction("fs.set_emoji", map[string]any{"path": a.propsPath, "emoji": emoji})
		a.selectedEmoji = ""
		a.propsPath = ""
		a.closeOverlay()
	}
}

func glyphOrDot(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "·"
	}
	for _, r := range s {
		return string(r)
	}
	return "·"
}
