package main

import "strings"

func (a *App) ensureFolderSizeMaps() {
	if a.folderSizeCache == nil {
		a.folderSizeCache = map[string]uint64{}
	}
	if a.folderSizeKnown == nil {
		a.folderSizeKnown = map[string]bool{}
	}
	if a.folderSizePending == nil {
		a.folderSizePending = map[string]bool{}
	}
}

func (a *App) folderSizesEnabled() bool {
	return a.settingsBool("layout", "showFolderSizes", true)
}

func (a *App) folderSizeMode() string {
	v := strings.ToLower(strings.TrimSpace(settingString(a.settings, "performance", "folderSizeMode", "local_only")))
	switch v {
	case "always", "local_only", "on_demand":
		return v
	default:
		return "local_only"
	}
}

func (a *App) folderSizeAutoAllowed(path string) bool {
	if !a.folderSizesEnabled() {
		return false
	}
	switch a.folderSizeMode() {
	case "always":
		return true
	case "local_only":
		return !isURLPath(path)
	default:
		return false
	}
}

func (a *App) applyKnownFolderSize(e *Entry) {
	if e == nil || !e.IsDir || e.Path == "" {
		return
	}
	a.ensureFolderSizeMaps()
	if a.folderSizeKnown[e.Path] {
		e.Size = a.folderSizeCache[e.Path]
		e.SizeKnown = true
	}
}

func (a *App) applyCachedFolderSizes() {
	a.ensureFolderSizeMaps()
	for _, pane := range a.allPanes() {
		for _, t := range pane.Tabs {
			for i := range t.Entries {
				a.applyKnownFolderSize(&t.Entries[i])
			}
		}
	}
	for dir, entries := range a.treeCache {
		for i := range entries {
			a.applyKnownFolderSize(&entries[i])
		}
		a.treeCache[dir] = entries
	}
}

func (a *App) sendFolderSizeRequest(paneID string, paths []string, force bool) {
	if a.bridge == nil || len(paths) == 0 {
		a.updateSizerChrome()
		return
	}
	a.ensureFolderSizeMaps()
	if paneID == "" {
		if p := a.activePane(); p != nil {
			paneID = p.ID
		}
	}
	if paneID == "" {
		paneID = "pane-1"
	}
	reqAny := make([]any, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		if force {
			delete(a.folderSizeKnown, path)
			delete(a.folderSizeCache, path)
			delete(a.folderSizePending, path)
		} else if a.folderSizeKnown[path] || a.folderSizePending[path] {
			continue
		}
		a.folderSizePending[path] = true
		reqAny = append(reqAny, path)
	}
	if len(reqAny) == 0 {
		a.updateSizerChrome()
		return
	}
	SetSubjectBool("sizer_calculating", true)
	a.bridge.Request("ui.sizer_request", map[string]any{"pane_id": paneID, "paths": reqAny})
	a.updateSizerChrome()
}

func (a *App) requestMissingFolderSizes(paneID string, t *Tab, mode string) {
	if t == nil {
		a.updateSizerChrome()
		return
	}
	if a.bridge == nil || !a.folderSizesEnabled() {
		a.updateSizerChrome()
		return
	}
	a.ensureFolderSizeMaps()
	var paths []string
	addEntries := func(entries []Entry) {
		for _, e := range entries {
			if !e.IsDir || e.Path == "" {
				continue
			}
			if !a.folderSizeAutoAllowed(e.Path) {
				continue
			}
			if a.folderSizeKnown[e.Path] || a.folderSizePending[e.Path] {
				continue
			}
			paths = append(paths, e.Path)
		}
	}
	addEntries(t.Entries)
	if mode == "tree" || mode == "columns" {
		for _, entries := range a.treeCache {
			addEntries(entries)
		}
	}
	if len(paths) > 0 {
		a.sendFolderSizeRequest(paneID, paths, false)
		return
	}
	a.updateSizerChrome()
}

func (a *App) hasUnknownVisibleFolders() bool {
	a.ensureFolderSizeMaps()
	hasUnknown := func(entries []Entry) bool {
		for _, e := range entries {
			if e.IsDir && e.Path != "" && !a.folderSizeKnown[e.Path] {
				return true
			}
		}
		return false
	}
	for _, ps := range a.paneUI {
		if ps == nil || ps.pane == nil {
			continue
		}
		t := ps.pane.activeTab()
		if t == nil {
			continue
		}
		mode := t.ViewMode
		if mode == "" {
			mode = "list"
		}
		if hasUnknown(t.Entries) {
			return true
		}
		if mode == "tree" || mode == "columns" {
			for _, entries := range a.treeCache {
				if hasUnknown(entries) {
					return true
				}
			}
		}
	}
	return false
}

func (a *App) updateSizerChrome() {
	a.ensureFolderSizeMaps()
	pending := len(a.folderSizePending) > 0
	SetSubjectBool("sizer_calculating", pending)
	showCalc := false
	if a.folderSizesEnabled() && !pending && a.hasUnknownVisibleFolders() {
		showCalc = true
	}
	SetSubjectBool("show_calc_btn", showCalc)
}

func (a *App) refreshPaneRowsAndSizes() {
	for _, ps := range a.paneUI {
		if ps != nil {
			a.renderPaneRows(ps)
		}
	}
	a.syncActiveWidgets()
	a.updateStatus()
}

func (a *App) recomputeFolderSizes(clearCache bool) {
	if clearCache {
		a.folderSizeCache = map[string]uint64{}
		a.folderSizeKnown = map[string]bool{}
		a.folderSizePending = map[string]bool{}
	}
	a.ensureFolderSizeMaps()
	for _, ps := range a.paneUI {
		if ps == nil || ps.pane == nil {
			continue
		}
		t := ps.pane.activeTab()
		if t == nil {
			continue
		}
		mode := t.ViewMode
		if mode == "" {
			mode = "list"
		}
		a.requestMissingFolderSizes(ps.pane.ID, t, mode)
	}
	a.applyCachedFolderSizes()
	a.refreshPaneRowsAndSizes()
	a.updateSizerChrome()
}

func (a *App) handleFolderSizesEvent(p map[string]any) {
	a.ensureFolderSizeMaps()
	updated := false
	for _, v := range asSlice(p["items"]) {
		m := asMap(v)
		if m == nil {
			continue
		}
		path := asString(m["path"], "")
		if path == "" {
			continue
		}
		state := strings.ToLower(asString(m["state"], "done"))
		delete(a.folderSizePending, path)
		if state == "cancelled" {
			continue
		}
		total := asUint64(m["total_bytes"], asUint64(m["totalBytes"], 0))
		a.folderSizeCache[path] = total
		a.folderSizeKnown[path] = true
		updated = true
	}
	if updated {
		a.applyCachedFolderSizes()
	}
	for _, ps := range a.paneUI {
		if ps != nil {
			a.renderPaneRows(ps)
		}
	}
	a.syncActiveWidgets()
	a.updateSizerChrome()
	a.updateStatus()
}
