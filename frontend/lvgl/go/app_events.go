package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type menuCommand struct {
	ID     string
	Label  string
	Detail string
	Icon   string
	Run    func()
}

var keyEscape = 27
var keyReturn = 13
var keyBackspace = 8
var keyTab = 9
var keyDelete = 127
var keyF5 = 1073741886
var keyH = 104
var keyP = 112
var keyF = 102
var keyL = 108
var keyR = 114
var modCtrl = 0x00C0
var modShift = 0x0003

const (
	keyUp       = 1073741906
	keyDown     = 1073741905
	keyLeft     = 1073741904
	keyRight    = 1073741903
	keyHome     = 1073741898
	keyEnd      = 1073741901
	keyPageUp   = 1073741899
	keyPageDown = 1073741902
)

func (a *App) closeOverlay() {
	a.hideTooltip()
	a.clearKeyFocus()
	a.keyFocusRoot = nil
	a.menuRows = nil
	a.menuActions = nil
	a.menuItems = nil
	a.menuIndex = 0
	a.paletteRows = nil
	a.paletteActions = nil
	a.paletteIndex = 0
	if a.overlay != nil {
		a.overlay.Close()
		a.overlay = nil
	}
	a.overlayID = ""
	a.promptCB = nil
	a.confirmCB = nil
}

func (a *App) openOverlay(id string) *Overlay {
	a.hideTooltip()
	if a.overlay != nil {
		a.closeOverlay()
	}
	a.clearKeyFocus()
	a.keyFocusRoot = nil
	a.menuRows = nil
	a.menuActions = nil
	a.menuItems = nil
	a.menuIndex = 0
	a.paletteRows = nil
	a.paletteActions = nil
	a.paletteIndex = 0
	a.termFocused = false
	a.overlay = OpenOverlay(id)
	a.overlayID = id
	a.overlayOpenedAt = time.Now()
	return a.overlay
}

func (a *App) openTextPrompt(prompt, initial string, cb func(string)) {
	o := a.openOverlay("text_prompt")
	a.promptCB = cb
	if o != nil {
		SetLabelText(o.Obj("tp_prompt"), prompt)
		SetTextareaText(o.Obj("tp_input"), initial)
		a.syncInputFocus()
	}
}

func (a *App) openConfirm(title, message string, cb func()) {
	o := a.openOverlay("confirm_delete")
	a.confirmCB = cb
	if o != nil {
		SetLabelText(o.Obj("cd_msg"), message)
		a.syncInputFocus()
	}
	_ = title
}

func (a *App) openMessage(title, message string) {
	o := a.openOverlay("message_box")
	if o != nil {
		SetLabelText(o.Obj("mb_message"), message)
		a.syncInputFocus()
	}
	_ = title
}

func (a *App) openPalette() {
	o := a.openOverlay("command_palette")
	a.paletteAll = a.buildCommands()
	if o != nil {
		SetTextareaText(o.Obj("cp_input"), "")
		a.refreshPalette("")
		a.syncInputFocus()
	}
}

func (a *App) buildCommands() []menuCommand {
	spec := []struct {
		id, label, detail, icon string
	}{
		{"tab.new", "New tab", "Ctrl+T", "plus"},
		{"tab.close", "Close tab", "Ctrl+W", "close"},
		{"nav.back", "Back", "Alt+Left", "arrow_left"},
		{"nav.forward", "Forward", "Alt+Right", "arrow_right"},
		{"nav.up", "Up one level", "Alt+Up", "chevron_up"},
		{"nav.home", "Home", "", "home"},
		{"nav.bookmarkCurrent", "Bookmark current folder", "Ctrl+D", "plus"},
		{"refresh", "Refresh", "F5", "refresh"},
		{"view.hidden", "Toggle hidden files", "Ctrl+H", "eye_close"},
		{"view.list", "List view", "", "list"},
		{"view.details", "Details view", "", "sliders"},
		{"view.grid", "Grid view", "", "folder"},
		{"view.columns", "Columns view", "", "folder_open"},
		{"view.tree", "Tree view", "", "folder_open"},
		{"sort.name", "Sort by name", "", "list"},
		{"sort.size", "Sort by size", "", "sliders"},
		{"sort.modified", "Sort by modified", "", "refresh"},
		{"sort.order", "Toggle sort order", "", "arrow_down"},
		{"file.copy", "Copy", "Ctrl+C", "copy"},
		{"file.cut", "Cut", "Ctrl+X", "cut"},
		{"file.paste", "Paste", "Ctrl+V", "paste"},
		{"file.copyPath", "Copy path", "", "copy"},
		{"file.newFolder", "New folder", "Ctrl+Shift+N", "plus"},
		{"file.newFile", "New file", "", "file"},
		{"file.rename", "Rename", "F2", "edit"},
		{"file.trash", "Move to trash", "Delete", "trash"},
		{"file.delete", "Delete permanently", "Shift+Delete", "warning"},
		{"file.properties", "Properties", "Alt+Enter", "sliders"},
		{"file.selectAll", "Select all", "Ctrl+A", "check"},
		{"file.invertSelection", "Invert selection", "", "shuffle"},
		{"tools.search", "Search", "Ctrl+F", "search"},
		{"tools.globalFinder", "Global finder", "", "search"},
		{"tools.sidebar", "Toggle sidebar", "F9", "bars"},
		{"tools.quicklook", "Toggle preview", "", "eye_open"},
		{"tools.terminal", "Toggle terminal", "Ctrl+`", "command"},
		{"toggle_transfers", "Transfers", "", "upload"},
		{"tools.settings", "Settings", "Ctrl+,", "settings"},
		{"tools.compress", "Create archive", "", "save"},
		{"tools.hash", "Calculate SHA-256", "", "check"},
	}
	out := make([]menuCommand, 0, len(spec))
	for _, s := range spec {
		id := s.id
		out = append(out, menuCommand{ID: id, Label: s.label, Detail: s.detail, Icon: commandIconName(id, ""), Run: func() { a.runCommand(id) }})
	}
	return out
}

func (a *App) refreshPalette(query string) {
	if a.overlay == nil || a.overlayID != "command_palette" {
		return
	}
	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]ActionRowItem, 0, len(a.paletteAll))
	actions := make([]func(), 0, len(a.paletteAll))
	for _, c := range a.paletteAll {
		if q != "" && !strings.Contains(strings.ToLower(c.Label+" "+c.Detail+" "+c.ID), q) {
			continue
		}
		items = append(items, ActionRowItem{Label: c.Label, Detail: c.Detail, Icon: c.Icon})
		cmd := c
		actions = append(actions, func() {
			a.closeOverlay()
			cmd.Run()
		})
	}
	rows := a.renderActionRows("palette", a.overlay.Obj("cp_list"), items, actions)
	a.paletteActions = actions
	a.paletteRows = a.paletteRows[:0]
	if rows != nil {
		for i := 0; i < rows.Len(); i++ {
			a.paletteRows = append(a.paletteRows, rows.Root(i))
		}
	}
	a.paletteIndex = 0
	a.setMenuHighlight(a.paletteRows, &a.paletteIndex, 0)
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) screenSize() (int, int) {
	if root := a.ex.Root(); root != nil {
		_, _, w, h := ObjCoords(root)
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return 1280, 800
}

func (a *App) positionMenuPanel(panel Obj, anchor Obj, px, py int) {
	if panel == nil {
		return
	}
	UpdateLayout(panel)
	sw, sh := a.screenSize()
	_, _, pw, ph := ObjCoords(panel)
	if pw <= 0 {
		pw = 220
	}
	if ph <= 0 {
		ph = 200
	}
	x, y := px, py
	if anchor != nil {
		ax, ay, _, ah := ObjCoords(anchor)
		x = ax
		y = ay + ah + 2
	}
	x = clampInt(x, 4, sw-pw-4)
	y = clampInt(y, 4, sh-ph-4)
	MoveObj(panel, x, y)
	UpdateLayout(panel)
}

func (a *App) openMenuPlacement(items []ActionRowItem, actions []func(), anchor Obj, x, y int) {
	o := a.openOverlay("context_menu")
	if o == nil {
		return
	}
	wrapped := make([]func(), len(actions))
	for i, act := range actions {
		fn := act
		wrapped[i] = func() {
			if a.overlayID == "context_menu" {
				a.closeOverlay()
			}
			if fn != nil {
				fn()
			}
		}
	}
	rows := a.renderActionRows("context", o.Obj("context_menu_list"), items, wrapped)
	a.menuItems = append(a.menuItems[:0], items...)
	a.menuActions = wrapped
	a.menuRows = a.menuRows[:0]
	if rows != nil {
		for i := 0; i < rows.Len(); i++ {
			a.menuRows = append(a.menuRows, rows.Root(i))
		}
	}
	a.menuIndex = 0
	a.setMenuHighlight(a.menuRows, &a.menuIndex, 0)
	if panel := o.Obj("context_menu_panel"); panel != nil {
		a.positionMenuPanel(panel, anchor, x, y)
	}
}

func (a *App) openMenuAt(items []ActionRowItem, actions []func(), x, y int) {
	a.openMenuPlacement(items, actions, nil, x, y)
}

func (a *App) openMenuBelow(anchor Obj, items []ActionRowItem, actions []func()) {
	if anchor == nil {
		x, y := a.pointerX, a.pointerY
		if x == 0 && y == 0 {
			x, y = 180, 120
		}
		a.openMenuAt(items, actions, x, y)
		return
	}
	a.openMenuPlacement(items, actions, anchor, 0, 0)
}

func (a *App) openViewMenu(anchor Obj) {
	mode := "list"
	if t := a.activeTab(); t != nil && t.ViewMode != "" {
		mode = t.ViewMode
	}
	modes := []string{"list", "details", "grid", "columns", "tree"}
	labels := []string{"List", "Details", "Grid", "Columns", "Tree"}
	items := make([]ActionRowItem, len(modes))
	actions := make([]func(), len(modes))
	for i, m := range modes {
		detail := ""
		if m == mode {
			detail = "✓"
		}
		items[i] = ActionRowItem{Label: labels[i], Detail: detail}
		modeVal := m
		actions[i] = func() { a.setViewMode(modeVal) }
	}
	items = append(items, ActionRowItem{Label: "Choose columns…"})
	actions = append(actions, func() { a.openColumnChooser() })
	a.openMenuBelow(anchor, items, actions)
}

func (a *App) contextTargets(e Entry) []string {
	t := a.activeTab()
	if t != nil && t.Selected[e.Path] && len(t.Selected) > 1 {
		return a.selectedPaths()
	}
	return []string{e.Path}
}

func (a *App) selectPaths(paths []string) {
	t := a.activeTab()
	if t == nil {
		return
	}
	t.Selected = make(map[string]bool, len(paths))
	for _, p := range paths {
		t.Selected[p] = true
	}
	a.updateRowSelection()
	a.updateStatus()
	a.updatePreviewSelection()
}

func (a *App) appendScripts(items *[]ActionRowItem, actions *[]func(), targets []string, dir string) {
	if len(a.userActions) == 0 {
		return
	}
	paths := make([]any, 0, len(targets))
	for _, p := range targets {
		paths = append(paths, p)
	}
	for _, ua := range a.userActions {
		ua := ua
		label := "Run script: " + ua.Name
		if ua.Scope == "directory" {
			label = "Run folder script: " + ua.Name
		}
		*items = append(*items, ActionRowItem{Label: label})
		scopePaths := append([]any(nil), paths...)
		firstPath := ""
		scriptDir := dir
		if len(targets) > 0 {
			firstPath = targets[0]
		}
		if ua.Scope == "directory" {
			if scriptDir == "" && firstPath != "" {
				scriptDir = filepath.Dir(firstPath)
			}
			if len(scopePaths) == 0 && scriptDir != "" {
				scopePaths = []any{scriptDir}
			}
			if firstPath == "" {
				firstPath = scriptDir
			}
		}
		*actions = append(*actions, func() {
			payload := map[string]any{"paths": scopePaths, "dir": scriptDir}
			if firstPath != "" {
				payload["path"] = firstPath
			}
			a.sendAction("system.run_action:"+ua.ID, payload)
		})
	}
}

func isArchiveName(name string) bool {
	low := strings.ToLower(name)
	for _, ext := range []string{".zip", ".tar", ".tar.gz", ".tgz", ".tar.xz", ".txz", ".tar.bz2", ".tbz2", ".7z", ".rar", ".gz", ".xz", ".bz2", ".zst"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func isImageName(name string) bool {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "svg", "avif", "heic", "tif", "tiff":
		return true
	}
	return false
}

func (a *App) rowContextMenu(e Entry) {
	a.rowContextMenuAt(e, 200, 180)
}

func (a *App) rowContextMenuAt(e Entry, x, y int) {
	targets := a.contextTargets(e)
	dir := filepath.Dir(e.Path)
	if len(targets) == 0 {
		targets = []string{e.Path}
	}
	if strings.HasPrefix(a.currentDir(), "trash://") {
		var tItems []ActionRowItem
		var tActions []func()
		tAdd := func(label string, action func()) {
			tItems = append(tItems, ActionRowItem{Label: label})
			tActions = append(tActions, action)
		}
		tAdd("Restore", func() {
			for _, p := range targets {
				a.sendAction("fs.restore", map[string]any{"path": p})
			}
			a.toast("Restoring from trash...")
		})
		tAdd("Restore all", func() {
			a.sendAction("fs.restore_all", map[string]any{})
			a.toast("Restoring all items...")
		})
		tAdd("Empty trash", func() {
			a.sendAction("fs.empty_trash", map[string]any{})
			a.toast("Emptying trash...")
		})
		tAdd("Delete permanently", func() {
			a.selectPaths(targets)
			a.deleteSelected()
		})
		tAdd("Properties", func() { a.propertiesFor(e.Path) })
		a.openMenuAt(tItems, tActions, x, y)
		return
	}
	var items []ActionRowItem
	var actions []func()
	add := func(label string, action func()) {
		items = append(items, ActionRowItem{Label: label})
		actions = append(actions, action)
	}
	add("Open", func() {
		a.selectPaths(targets)
		if len(targets) == 1 {
			a.openEntry(e)
		} else {
			a.openSelected()
		}
	})
	add("Open in new tab", func() {
		if len(targets) > 0 {
			a.openNewTab(entryOpenPath(e))
		}
	})
	add("Open in new window", func() {
		a.selectPaths(targets)
		a.newWindow()
	})
	add("Open with…", func() {
		if len(targets) > 0 {
			a.sendAction("file.openWith", map[string]any{"path": targets[0]})
		}
	})
	if !e.IsDir && isImageName(e.Name) {
		add("Set as wallpaper", func() { a.sendAction("system.setWallpaper", map[string]any{"path": e.Path}) })
	}
	if !e.IsDir {
		add("Open in editor", func() { a.sendAction("file.openEditor", map[string]any{"path": e.Path}) })
	}
	if e.IsDir {
		add("Open terminal here", func() {
			a.sendAction("tools.openTerminalHere", map[string]any{"path": e.Path, "dir": e.Path})
		})
		add("Paste into folder", func() {
			a.selectPaths(targets)
			a.pasteInto(e.Path)
		})
		add("Add to bookmarks", func() { a.addBookmarkPath(e.Path) })
	}
	if !e.IsDir && len(e.Mode) > 3 && e.Mode[3] == 'x' {
		add("Run as program…", func() { a.openRunProgram(e.Path) })
	}
	if !e.IsDir && isArchiveName(e.Name) {
		add("Extract here", func() {
			a.sendAction("archive.extractHere", map[string]any{"path": e.Path, "dir": dir})
		})
		add("Extract to…", func() { a.openExtractArchive(e.Path) })
	}
	add("Batch rename…", func() {
		a.selectPaths(targets)
		a.openBatchRename()
	})
	add("Compress…", func() {
		a.selectPaths(targets)
		a.openCreateArchive()
	})
	add("Quick Look", func() {
		a.selectPaths(targets)
		if !a.showPreview {
			a.togglePreview()
		} else {
			a.updatePreviewSelection()
		}
	})
	items = append(items, ActionRowItem{Label: "Copy"}, ActionRowItem{Label: "Cut"}, ActionRowItem{Label: "Copy path"},
		ActionRowItem{Label: "Duplicate"}, ActionRowItem{Label: "Move to…"}, ActionRowItem{Label: "Copy to…"},
		ActionRowItem{Label: "Create link"}, ActionRowItem{Label: "Create hard link"},
		ActionRowItem{Label: "Rename"}, ActionRowItem{Label: "Move to trash"}, ActionRowItem{Label: "Delete permanently"},
		ActionRowItem{Label: "Properties"})
	actions = append(actions,
		func() { a.selectPaths(targets); a.copySelected(false) },
		func() { a.selectPaths(targets); a.copySelected(true) },
		func() { a.copyPathsToClipboard(targets) },
		func() {
			a.sendAction("transfer.start", map[string]any{"srcs": toAnyStrings(targets), "dest_dir": dir, "kind": "copy", "conflict_policy": "keep_both"})
		},
		func() { a.openMoveCopy("move", targets) },
		func() { a.openMoveCopy("copy", targets) },
		func() { a.promptCreateLink("symlink", targets) },
		func() { a.promptCreateLink("hardlink", targets) },
		func() { a.selectPaths(targets); a.promptRename() },
		func() { a.selectPaths(targets); a.trashSelected() },
		func() { a.selectPaths(targets); a.deleteSelected() },
		func() { a.propertiesFor(e.Path) },
	)
	if e.Starred {
		add("Unstar", func() {
			for _, p := range targets {
				a.sendAction("file.toggleStar", map[string]any{"path": p})
			}
		})
	} else {
		add("Star", func() {
			for _, p := range targets {
				a.sendAction("file.toggleStar", map[string]any{"path": p})
			}
		})
	}
	a.appendScripts(&items, &actions, targets, dir)
	a.openMenuAt(items, actions, x, y)
}

func (a *App) rootContextMenu(x, y int) {
	var items []ActionRowItem
	var actions []func()
	add := func(label string, action func()) {
		items = append(items, ActionRowItem{Label: label})
		actions = append(actions, action)
	}
	cur := a.currentDir()
	if strings.HasPrefix(cur, "trash://") {
		add("Restore all", func() { a.sendAction("fs.restore_all", map[string]any{}) })
		add("Empty trash", func() { a.sendAction("fs.empty_trash", map[string]any{}) })
	} else {
		add("New folder…", func() { a.promptMkdir() })
		add("New file…", func() { a.promptMkfile() })
		add("Paste", func() { a.pasteInto("") })
	}
	add("Open terminal here", func() {
		dir := a.currentDir()
		a.sendAction("tools.openTerminalHere", map[string]any{"dir": dir, "path": dir})
	})
	add("Add to bookmarks", func() { a.bookmarkCurrent() })
	add("Select all", func() { a.selectAll() })
	add("Invert selection", func() { a.invertSelection() })
	add("Select items matching…", func() { a.openSelectMatching() })
	a.appendScripts(&items, &actions, nil, a.currentDir())
	a.openMenuAt(items, actions, x, y)
}

func toAnyStrings(in []string) []any {
	out := make([]any, 0, len(in))
	for _, v := range in {
		out = append(out, v)
	}
	return out
}

func entryOpenPath(e Entry) string {
	if e.IsDir {
		return e.Path
	}
	return filepath.Dir(e.Path)
}

func (a *App) addBookmarkPath(path string) {
	if path == "" {
		return
	}
	for _, b := range a.bookmarks {
		if b.Path == path {
			a.toast("Already bookmarked")
			return
		}
	}
	label := pathTitle(path)
	if label == "" || label == "." {
		label = path
	}
	a.bookmarks = append(a.bookmarks, Place{Key: path, Label: label, Path: path, Icon: "folder"})
	a.renderSidebar()
	a.sendBookmarks()
	a.toast("Added to bookmarks")
}

func (a *App) selectSingle(path string) {
	t := a.activeTab()
	if t == nil {
		return
	}
	t.Selected = map[string]bool{path: true}
	a.updateRowSelection()
	a.updateStatus()
	a.updatePreviewSelection()
}

func (a *App) toggleSelection(path string) {
	t := a.activeTab()
	if t == nil || path == "" {
		return
	}
	if t.Selected == nil {
		t.Selected = map[string]bool{}
	}
	if t.Selected[path] {
		delete(t.Selected, path)
	} else {
		t.Selected[path] = true
	}
	a.selAnchorPath = path
	a.updateRowSelection()
	a.updateStatus()
	a.updatePreviewSelection()
}

func (a *App) openEntry(e Entry) {
	if e.IsDir {
		a.navigateTo(e.Path, true)
		return
	}
	if a.bridge != nil {
		a.bridge.Request("ui.open_paths", map[string]any{"paths": []any{e.Path}})
	}
}

func (a *App) handleRowClick(idx int, long bool) {
	a.handleRowClickAt(idx, long, nil)
}

func (a *App) handleRowClickAt(idx int, long bool, anchor Obj) {
	a.handleRowClickAtMods(idx, long, anchor, 0)
}

func (a *App) handleRowClickAtMods(idx int, long bool, anchor Obj, mods int) {
	t := a.activeTab()
	if t == nil {
		return
	}
	vis := a.visibleEntries(t)
	if idx < 0 || idx >= len(vis) {
		return
	}
	e := vis[idx]
	if long {
		a.selectSingle(e.Path)
		if anchor != nil {
			a.rowContextMenuBelow(e, anchor)
		} else {
			a.rowContextMenu(e)
		}
		return
	}
	if mods&modCtrl != 0 {
		a.lastClickPath = ""
		a.toggleSelection(e.Path)
		return
	}
	now := time.Now()
	if a.lastClickPath == e.Path && now.Sub(a.lastClickTime) < 400*time.Millisecond {
		a.lastClickPath = ""
		a.selectSingle(e.Path)
		a.openEntry(e)
		return
	}
	a.lastClickPath = e.Path
	a.lastClickTime = now
	a.selectSingle(e.Path)
	if a.settingsBool("layout", "singleClickOpen", false) || a.settingsBool("files", "singleClickOpen", false) {
		a.openEntry(e)
	}
}

func (a *App) rowContextMenuBelow(e Entry, anchor Obj) {
	if anchor == nil {
		a.rowContextMenu(e)
		return
	}
	ax, ay, _, ah := ObjCoords(anchor)
	a.rowContextMenuAt(e, ax, ay+ah+2)
}

func (a *App) handleUIEvent(ev uiEvent) {
	if strings.HasPrefix(ev.Name, "on_settings_") || strings.HasPrefix(ev.Name, "on_pick_") ||
		strings.HasPrefix(ev.Name, "on_clear_") || strings.HasPrefix(ev.Name, "on_import_") ||
		strings.HasPrefix(ev.Name, "on_shortcut_") {
		if a.handleSettingsTemplateEvent(ev.Name, ev.Target) {
			return
		}
	}
	if ps := a.paneStateForTarget(ev.Target); ps != nil && ps.pane.ID != a.activePaneID {
		a.focusPane(ps.pane.ID)
	}
	targetKey := objKey(ev.Target)
	switch ev.Name {
	case "on_file_row_click":
		if a.suppressNextRowClick {
			a.suppressNextRowClick = false
			return
		}
		if hit, ok := a.rowHits[targetKey]; ok {
			a.focusPane(hit.PaneID)
			a.handleRowClickAtMods(hit.Index, false, nil, ev.Mod)
		}
		return
	case "on_file_row_long":
		if hit, ok := a.rowLongHits[targetKey]; ok {
			a.focusPane(hit.PaneID)
			a.handleRowClickAt(hit.Index, true, ev.Target)
		}
		return
	case "on_tab_click":
		if hit, ok := a.tabHits[targetKey]; ok {
			a.focusPane(hit.PaneID)
			a.selectTabIndex(hit.Index)
		}
		return
	case "on_tab_close_click":
		if hit, ok := a.tabCloseHits[targetKey]; ok {
			a.closeTabAtPane(hit.PaneID, hit.Index)
		}
		return
	case "on_tab_long":
		if hit, ok := a.tabHits[targetKey]; ok {
			a.focusPane(hit.PaneID)
			a.selectTabIndex(hit.Index)
			a.openTabContextMenu(hit.PaneID, hit.Index, a.tabRootObj(hit.PaneID, hit.Index))
		}
		return
	case "on_breadcrumb_click":
		if hit, ok := a.crumbHits[targetKey]; ok {
			a.focusPane(hit.PaneID)
			a.navigateTo(hit.Target, true)
		}
		return
	case "on_sidebar_item_click":
		if fn, ok := a.sidebarHits[targetKey]; ok {
			fn()
		}
		return
	case "on_sidebar_tree_click":
		if fn, ok := a.treeHits[targetKey]; ok {
			fn()
		}
		return
	case "on_dynamic_row_click":
		for _, hits := range a.dynOwners {
			if fn, ok := hits[targetKey]; ok {
				fn()
				return
			}
		}
		return
	case "on_grid_item_click", "on_grid_item_double_click", "on_grid_item_long":
		hit, ok := a.gridHits[targetKey]
		if !ok {
			hit, ok = a.gridLongHits[targetKey]
		}
		if !ok {
			return
		}
		a.focusPane(hit.PaneID)
		t := a.activeTab()
		if t == nil {
			return
		}
		vis := a.visibleEntries(t)
		if hit.Index < 0 || hit.Index >= len(vis) {
			return
		}
		e := vis[hit.Index]
		if ev.Name == "on_grid_item_click" && a.suppressNextRowClick {
			a.suppressNextRowClick = false
			return
		}
		if ev.Name == "on_grid_item_long" {
			a.selectSingle(e.Path)
			a.rowContextMenuBelow(e, ev.Target)
			return
		}
		if ev.Mod&modCtrl != 0 {
			if ev.Name == "on_grid_item_click" {
				a.lastClickPath = ""
				a.toggleSelection(e.Path)
			}
			return
		}
		a.selectSingle(e.Path)
		if ev.Name == "on_grid_item_double_click" {
			a.openEntry(e)
		} else if a.settingsBool("layout", "singleClickOpen", false) || a.settingsBool("files", "singleClickOpen", false) {
			a.openEntry(e)
		}
		return
	case "on_tree_row_click", "on_tree_row_open", "on_tree_row_long":
		ref, ok := a.treeRowData[targetKey]
		if !ok {
			return
		}
		a.focusPane(ref.PaneID)
		e := ref.Entry
		if ev.Name == "on_tree_row_click" && a.suppressNextRowClick {
			a.suppressNextRowClick = false
			return
		}
		if ev.Name == "on_tree_row_long" {
			a.selectSingle(e.Path)
			a.rowContextMenuBelow(e, ev.Target)
			return
		}
		if ev.Mod&modCtrl != 0 {
			if ev.Name == "on_tree_row_click" {
				a.lastClickPath = ""
				a.toggleSelection(e.Path)
			}
			return
		}
		a.selectSingle(e.Path)
		if ev.Name == "on_tree_row_open" && e.IsDir {
			a.navigateTo(e.Path, true)
		}
		return
	case "on_tree_toggle_click":
		if ref, ok := a.treeToggleHits[targetKey]; ok {
			a.focusPane(ref.PaneID)
			if a.fileTreeExpand[ref.Path] {
				delete(a.fileTreeExpand, ref.Path)
			} else {
				a.fileTreeExpand[ref.Path] = true
				a.requestTree(ref.Path)
			}
			a.renderRows()
		}
		return
	case "on_column_entry_click", "on_column_entry_open":
		hit, ok := a.columnHits[targetKey]
		if !ok {
			return
		}
		if ev.Name == "on_column_entry_click" && a.suppressNextRowClick {
			a.suppressNextRowClick = false
			return
		}
		a.focusPane(hit.PaneID)
		if ev.Mod&modCtrl != 0 {
			if ev.Name == "on_column_entry_click" {
				a.lastClickPath = ""
				a.toggleSelection(hit.Path)
			}
			return
		}
		if hit.IsDir {
			a.navigateTo(hit.Path, true)
		} else {
			a.selectSingle(hit.Path)
			if ev.Name == "on_column_entry_open" {
				a.openSelected()
			}
		}
		return
	case "on_sidebar_item_long":
		if hit, ok := a.sidebarLongHits[targetKey]; ok {
			if hit.Kind == "bookmark" {
				a.openBookmarkContextMenu(hit.Path, hit.Label, ev.Target)
			} else if hit.Action != nil {
				hit.Action(ev.Target)
			}
		}
		return
	case "on_sidebar_tree_long":
		return
	}

	switch ev.Name {
	case "on_close_overlay", "on_overlay_scrim_click":
		if a.overlayID == "properties" || a.overlayID == "emoji_picker" {
			a.propsPath = ""
		}
		a.closeOverlay()
	case "on_ribbon_tab_0", "on_ribbon_tab_1", "on_ribbon_tab_2", "on_ribbon_tab_3":
		idx := int(ev.Name[len(ev.Name)-1] - '0')
		a.ribbonTab = idx
		a.ribbonVisible = true
		a.toolbarMinimal = false
		SetSubjectInt("ribbon_tab", idx)
		SetSubjectBool("ribbon_visible", true)
		SetSubjectBool("toolbar_minimal", false)
		a.setSettingsChoice("layout", "toolbarMode", "ribbon")
		a.setSettingsChoice("layout", "ribbonCollapsed", false)
		a.setSettingsChoice("layout", "ribbonTab", idx)
		a.saveSettings()
		a.updateRibbonTabs()
		a.notifyLayout()
	case "on_nav_back":
		a.goBack()
	case "on_nav_forward":
		a.goForward()
	case "on_nav_up":
		a.goUp()
	case "on_go_home":
		a.navigateHome()
	case "on_refresh":
		a.refreshCurrent()
	case "on_toggle_hidden":
		a.toggleHidden()
	case "on_toggle_sidebar":
		a.toggleSidebar()
	case "on_toggle_preview":
		a.togglePreview()
	case "on_toggle_search":
		a.togglePanel("show_search")
	case "on_toggle_finder":
		a.togglePanel("show_finder")
	case "on_toggle_transfers":
		a.togglePanel("show_transfers")
	case "on_toggle_terminal":
		a.toggleTerminal()
	case "on_toggle_toolbar_mode":
		a.openToolbarModeMenu(ev.Target)
	case "on_tab_strip_double_clicked":
		a.openNewTab("")
	case "on_toggle_places", "on_toggle_bookmarks", "on_toggle_drives", "on_toggle_folders":
		sec := ev.Name[len("on_toggle_"):]
		a.sections[sec] = !a.sections[sec]
		SetSubjectBool(sec+"_expanded", a.sections[sec])
		a.renderSidebar()
	case "on_open_palette":
		a.openPalette()
	case "on_open_settings":
		a.openSettings()
	case "on_settings_close":
		a.closeSettings()
	case "on_open_connect_server":
		a.openConnectServer()
	case "on_fullscreen":
		a.toggleFullscreen()
	case "on_bookmark_current":
		a.bookmarkCurrent()
	case "on_tab_new":
		a.openNewTab("")
	case "on_tab_close":
		if p := a.activePane(); p != nil {
			a.closeTabAt(p.Active)
		}
	case "on_close_pane":
		if p := a.activePane(); p != nil {
			a.closePane(p.ID)
		}
	case "on_next_pane", "on_swap_panes":
		a.focusNextPane(1)
	case "on_prev_pane":
		a.focusNextPane(-1)
	case "on_split_vertical":
		a.splitActive(true)
	case "on_split_horizontal":
		a.splitActive(false)
	case "on_open_view_menu":
		a.openViewMenu(ev.Target)
	case "on_open_pane_theme":
		a.openPaneAppearance(ev.Target)
	case "on_open_tab_theme":
		a.openTabAppearance(ev.Target)
	case "on_pane_theme_target_pane":
		if a.overlayID == "pane_appearance" && a.overlay != nil {
			a.appearanceTarget = "pane"
			a.refreshAppearanceOverlay()
		}
	case "on_pane_theme_target_tab":
		if a.overlayID == "pane_appearance" && a.overlay != nil {
			a.appearanceTarget = "tab"
			a.refreshAppearanceOverlay()
		}
	case "on_pane_swatch_click":
		if hex, ok := a.swatchHits[targetKey]; ok {
			ap := a.effectiveTargetAppearance()
			ap.Mode = "accent"
			ap.Accent = strings.ToLower(hex)
			if ap.Tint <= 0 {
				ap.Tint = 8
			}
			ap.ThemeID = ""
			a.setTargetAppearance(ap)
			a.syncActivePaneAppearanceFields()
			a.applyPaneAppearance()
			a.notifyLayout()
			a.closeOverlay()
		}
	case "on_pane_tint_changed":
		if a.overlayID == "pane_appearance" && a.overlay != nil {
			v := GetSliderValue(a.overlay.Obj("pa_tint_slider"))
			ap := a.effectiveTargetAppearance()
			ap.Mode = "accent"
			if !isHexColor(ap.Accent) {
				if isHexColor(a.paneAccent) {
					ap.Accent = a.paneAccent
				} else {
					ap.Accent = "#3b82f6"
				}
			}
			ap.Tint = v
			ap.ThemeID = ""
			a.setTargetAppearance(ap)
			a.syncActivePaneAppearanceFields()
			SetLabelText(a.overlay.Obj("pa_tint_value"), fmt.Sprintf("%d%%", v))
			a.applyPaneAppearance()
			a.notifyLayout()
		}
	case "on_pane_theme_inherit":
		a.setTargetAppearance(PaneAppearance{Mode: "inherit"})
		a.syncActivePaneAppearanceFields()
		a.applyPaneAppearance()
		a.notifyLayout()
		a.closeOverlay()
	case "on_pane_theme_changed":
		if a.overlayID == "pane_appearance" && a.overlay != nil {
			idx := GetDropdownSelected(a.overlay.Obj("pa_theme_combo"))
			switch {
			case idx <= 0:
				a.setTargetAppearance(PaneAppearance{Mode: "inherit"})
			case idx-1 < len(themeOrder):
				a.setTargetAppearance(PaneAppearance{Mode: "theme", ThemeID: themeOrder[idx-1]})
			default:
				return
			}
			a.syncActivePaneAppearanceFields()
			a.applyPaneAppearance()
			a.notifyLayout()
		}
	case "on_view_list":
		a.setViewMode("list")
	case "on_view_details":
		a.setViewMode("details")
	case "on_view_grid":
		a.setViewMode("grid")
	case "on_view_columns":
		a.setViewMode("columns")
	case "on_view_tree":
		a.setViewMode("tree")
	case "on_sort_name":
		a.setSort("name")
	case "on_sort_size":
		a.setSort("size")
	case "on_sort_modified":
		a.setSort("modified")
	case "on_sort_order":
		a.toggleSortOrder()
	case "on_select_all":
		a.selectAll()
	case "on_invert_selection":
		a.invertSelection()
	case "on_file_copy":
		a.copySelected(false)
	case "on_file_cut":
		a.copySelected(true)
	case "on_file_paste":
		a.pasteInto("")
	case "on_file_copy_path", "on_copy_path":
		a.copyPathToClipboard()
	case "on_file_rename":
		a.promptRename()
	case "on_file_trash":
		a.trashSelected()
	case "on_file_delete":
		a.deleteSelected()
	case "on_file_properties":
		a.propertiesFor(a.selectedPrimary())
	case "on_file_open_editor":
		a.runCommand("file.openEditor")
	case "on_file_open":
		a.openSelected()
	case "on_new_folder":
		a.promptMkdir()
	case "on_new_file":
		a.promptMkfile()
	case "on_new_window":
		a.newWindow()
	case "on_undo":
		a.performUndo()
	case "on_redo":
		a.performRedo()
	case "on_compress":
		a.openCreateArchive()
	case "on_hash":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("tools.hash", map[string]any{"path": p})
		}
	case "on_calc_sizes":
		selected := map[string]bool{}
		for _, p := range a.selectedPaths() {
			selected[p] = true
		}
		var paths []string
		if t := a.activeTab(); t != nil {
			for _, e := range t.Entries {
				if !e.IsDir {
					continue
				}
				if len(selected) == 0 || selected[e.Path] {
					paths = append(paths, e.Path)
				}
			}
		}
		if len(paths) == 0 && len(selected) > 0 {
			// Selection contained only files; fall back to all visible folders.
			if t := a.activeTab(); t != nil {
				for _, e := range t.Entries {
					if e.IsDir {
						paths = append(paths, e.Path)
					}
				}
			}
		}
		if len(paths) > 0 {
			paneID := ""
			if p := a.activePane(); p != nil {
				paneID = p.ID
			}
			a.sendFolderSizeRequest(paneID, paths, true)
		}
	case "on_open_filter":
		a.addressMode = 2
		SetSubjectInt("address_mode", 2)
		a.focusEditable(a.w("filter_edit"), false)
	case "on_close_filter":
		a.addressMode = 0
		SetSubjectInt("address_mode", 0)
		if a.focusedEditable() == a.w("filter_edit") {
			a.clearKeyFocus()
		}
		if t := a.activeTab(); t != nil {
			t.Filter = ""
			SetTextareaText(a.w("filter_edit"), "")
			a.renderRows()
		}
	case "on_filter_changed":
		if t := a.activeTab(); t != nil {
			t.Filter = GetTextareaText(a.w("filter_edit"))
			a.renderRows()
		}
	case "on_address_changed":
		// handled on Enter from the SDL key hook; value_changed is noisy.
	case "on_text_prompt_ok":
		if a.overlayID == "text_prompt" && a.overlay != nil && a.promptCB != nil {
			text := GetTextareaText(a.overlay.Obj("tp_input"))
			cb := a.promptCB
			a.closeOverlay()
			cb(strings.TrimSpace(text))
		}
	case "on_confirm_delete":
		if a.overlayID == "confirm_delete" && a.confirmCB != nil {
			cb := a.confirmCB
			a.closeOverlay()
			cb()
		}
	case "on_cp_query_changed":
		if a.overlayID == "command_palette" && a.overlay != nil {
			a.refreshPalette(GetTextareaText(a.overlay.Obj("cp_input")))
		}
	case "on_properties_close":
		if a.overlayID == "properties" {
			a.propsPath = ""
			a.closeOverlay()
		}
	case "on_properties_save":
		if a.overlayID == "properties" && a.overlay != nil {
			mode := modeFromPermissionChecks(a.overlay)
			payload := map[string]any{
				"path":  a.propsPath,
				"octal": "0" + octalForMode(mode)[1:],
				"owner": strings.TrimSpace(GetTextareaText(a.overlay.Obj("pr_owner"))),
				"group": strings.TrimSpace(GetTextareaText(a.overlay.Obj("pr_group"))),
			}
			if emoji := strings.TrimSpace(GetTextareaText(a.overlay.Obj("pr_emoji"))); emoji != a.propsEmoji {
				payload["emoji"] = emoji
			}
			if a.propsPath != "" {
				a.sendAction("fs.apply_properties", payload)
			}
			a.propsPath = ""
			a.toast("Properties applied")
			a.closeOverlay()
		}
	case "on_properties_emoji_apply":
		if a.overlayID == "properties" && a.overlay != nil {
			emoji := glyphOrDot(GetTextareaText(a.overlay.Obj("pr_emoji")))
			a.propsEmoji = emoji
			SetLabelText(a.overlay.Obj("pr_emoji_preview"), emoji)
			if a.propsPath != "" {
				a.sendAction("fs.set_emoji", map[string]any{"path": a.propsPath, "emoji": emoji})
			}
		}
	case "on_properties_emoji_clear":
		if a.overlayID == "properties" && a.overlay != nil {
			a.propsEmoji = ""
			SetTextareaText(a.overlay.Obj("pr_emoji"), "")
			SetLabelText(a.overlay.Obj("pr_emoji_preview"), "·")
			if a.propsPath != "" {
				a.sendAction("fs.set_emoji", map[string]any{"path": a.propsPath, "emoji": ""})
			}
		}
	case "on_properties_emoji_suggest":
		if a.overlayID == "properties" && a.overlay != nil {
			if emoji, ok := a.propSugHits[targetKey]; ok {
				a.propsEmoji = emoji
				SetTextareaText(a.overlay.Obj("pr_emoji"), emoji)
				SetLabelText(a.overlay.Obj("pr_emoji_preview"), emoji)
				if a.propsPath != "" {
					a.sendAction("fs.set_emoji", map[string]any{"path": a.propsPath, "emoji": emoji})
				}
			}
		}
	case "on_properties_all_emojis":
		if a.overlayID == "properties" && a.overlay != nil {
			a.selectedEmoji = ""
			SetSubjectBool("settings_error", false)
			o := a.openOverlay("emoji_picker")
			if o != nil {
				if dd := o.Obj("ep_cat"); dd != nil {
					SetDropdownSelected(dd, 0)
				}
				a.sendAction("emoji.search", map[string]any{"request_id": "picker", "query": "", "category": "smileys", "limit": 240})
			}
		}
	case "on_search_query_changed", "on_search_mode_names", "on_search_mode_content":
		// handled on start
	case "on_search_start":
		a.startSearch()
	case "on_search_stop":
		a.stopSearch()
	case "on_search_copy_path":
		if len(a.searchHits) > 0 {
			a.copyPathsToClipboard([]string{a.searchHits[0].Path})
		}
	case "on_finder_query_changed":
		a.finderPending = strings.TrimSpace(GetTextareaText(a.w("finder_input")))
		a.finderTimer = time.Now().Add(180 * time.Millisecond)
	case "on_transfer_pause", "on_transfer_resume", "on_transfer_cancel":
		if a.selectedXfer == "" || a.bridge == nil {
			return
		}
		op := "cancel"
		if ev.Name == "on_transfer_pause" {
			op = "pause"
		} else if ev.Name == "on_transfer_resume" {
			op = "resume"
		}
		a.bridge.Request("ui.transfer_control", map[string]any{"job_id": a.selectedXfer, "op": op})
	case "on_transfer_clear":
		a.failures = nil
		a.transfers = make(map[string]map[string]any)
		a.transferOrder = nil
		a.renderTransfers()
	case "on_conflict_skip":
		a.resolveConflict("skip")
	case "on_conflict_overwrite":
		a.resolveConflict("overwrite")
	case "on_conflict_merge":
		a.resolveConflict("merge")
	case "on_conflict_keep_both":
		a.resolveConflict("keep_both")
	case "on_conflict_cancel":
		a.resolveConflict("cancel")
	case "on_preview_open_external":
		p := a.previewPath
		if p == "" {
			p = a.selectedPrimary()
		}
		if p != "" && a.bridge != nil {
			a.bridge.Request("ui.open_paths", map[string]any{"paths": []any{p}})
		}
	case "on_pdf_prev":
		if a.previewPath != "" && a.previewPage > 0 && a.bridge != nil {
			a.bridge.Request("ui.request_pdf_page", map[string]any{"path": a.previewPath, "page": a.previewPage - 1, "zoom": a.pdfRenderZoom()})
		}
	case "on_pdf_next":
		if a.previewPath != "" && a.previewPage+1 < a.previewCount && a.bridge != nil {
			a.bridge.Request("ui.request_pdf_page", map[string]any{"path": a.previewPath, "page": a.previewPage + 1, "zoom": a.pdfRenderZoom()})
		}
	case "on_pdf_text_toggle":
		SetSubjectBool("pdf_show_text", IsChecked(a.w("pv_pdf_text_check")))
		a.applyPreviewZoom()
	case "on_preview_zoom_in":
		a.adjustPreviewZoom(1)
	case "on_preview_zoom_out":
		a.adjustPreviewZoom(-1)
	case "on_preview_zoom_fit":
		a.resetPreviewZoom()
	case "on_archive_fmt":
		SetSubjectBool("archive_show_pass", GetDropdownSelected(ev.Target) >= 3)
	case "on_emoji_cat_changed", "on_emoji_search_changed":
		if a.overlayID == "emoji_picker" && a.overlay != nil && a.bridge != nil {
			query := ""
			if ed := a.overlay.Obj("ep_search"); ed != nil {
				query = strings.TrimSpace(GetTextareaText(ed))
			}
			cats := []string{"smileys", "people", "animals", "food", "travel", "activities", "objects", "symbols", "flags"}
			cat := ""
			if dd := a.overlay.Obj("ep_cat"); dd != nil {
				i := GetDropdownSelected(dd)
				if i >= 0 && i < len(cats) {
					cat = cats[i]
				}
			}
			a.sendAction("emoji.search", map[string]any{"request_id": "picker", "query": query, "category": cat, "limit": 240})
		}
	case "on_create_archive":
		a.submitCreateArchive()
	case "on_extract_archive":
		a.submitExtractArchive()
	case "on_batch_rename":
		a.openBatchRename()
	case "on_batch_rename_apply":
		a.applyBatchRename()
	case "on_batch_rename_changed":
		a.updateBatchRenamePreview()
	case "on_columns_apply":
		a.applyColumnChooser()
	case "on_cc_move_up":
		a.moveColumnChooser(-1)
	case "on_cc_move_down":
		a.moveColumnChooser(1)
	case "on_cc_reset":
		a.resetColumnChooser()
	case "on_cc_col_changed":
		a.onColumnChoiceChanged(ev.Target)
	case "on_connect_server":
		a.submitConnectServer()
	case "on_emoji_insert":
		if a.overlayID == "emoji_picker" && a.overlay != nil {
			if strings.TrimSpace(a.selectedEmoji) == "" {
				setSettingsError(a.overlay.Obj("ep_error"), "No emoji selected.")
			} else {
				emoji := a.selectedEmoji
				a.selectedEmoji = ""
				if a.propsPath != "" {
					a.applyPropertyEmoji(emoji)
				} else {
					a.closeOverlay()
				}
			}
		}
	case "on_open_with_apply":
		a.submitOpenWith()
	case "on_move_copy_apply":
		a.submitMoveCopy()
	case "on_move_copy_browse":
		if a.overlayID == "move_copy" && a.overlay != nil {
			SetTextareaText(a.overlay.Obj("mc_dest"), a.currentDir())
		}
	case "on_select_matching_changed":
		a.updateSelectMatchingCount()
	case "on_select_matching_apply":
		a.applySelectMatching()
	case "on_run_program_run":
		a.submitRunProgram("run")
	case "on_run_program_terminal":
		a.submitRunProgram("terminal")
	case "on_run_program_display":
		a.submitRunProgram("display")
	case "on_settings_sidebar_width":
		a.handleSettingsSpinbox(ev.Target)
	case "on_text_prompt_close":
		a.closeOverlay()
	case "on_settings_nav_0", "on_settings_nav_1", "on_settings_nav_2",
		"on_settings_nav_3", "on_settings_nav_4", "on_settings_nav_5":
		idx := int(ev.Name[len(ev.Name)-1] - '0')
		a.setSettingsNav(idx)
		SetSubjectInt("settings_page", idx)
	case "on_settings_scheme_system":
		a.setSettingsChoice("appearance", "colorScheme", "system")
		a.setSchemeChecked("set_scheme_system")
		a.saveSettings()
	case "on_settings_scheme_light":
		a.setSettingsChoice("appearance", "colorScheme", "light")
		a.setSchemeChecked("set_scheme_light")
		a.applyThemeID("catppuccin_latte")
		a.saveSettings()
	case "on_settings_scheme_dark":
		a.setSettingsChoice("appearance", "colorScheme", "dark")
		a.setSchemeChecked("set_scheme_dark")
		a.applyThemeID("catppuccin_mocha")
		a.saveSettings()
	}
}

func (a *App) resolveConflict(choice string) {
	if a.selectedXfer == "" || a.bridge == nil {
		return
	}
	a.bridge.Request("ui.transfer_resolve", map[string]any{
		"job_id": a.selectedXfer, "conflict_id": a.conflictID, "choice": choice, "apply_all": false,
	})
	SetSubjectBool("transfer_conflict", false)
}

func (a *App) startSearch() {
	if a.bridge == nil {
		return
	}
	query := strings.TrimSpace(GetTextareaText(a.w("search_query")))
	if query == "" {
		return
	}
	if a.searchJob != "" {
		a.bridge.Request("ui.search_stop", map[string]any{"job_id": a.searchJob})
	}
	a.searchJob = fmt.Sprintf("search-%d", time.Now().UnixNano())
	a.searchHits = nil
	root := a.currentDir()
	if root == "" || strings.Contains(root, "://") {
		root = a.home
	}
	mode := "names"
	if contentBox := a.w("search_content"); contentBox != nil && IsChecked(contentBox) {
		mode = "content"
	} else if namesBox := a.w("search_names"); namesBox != nil && IsChecked(namesBox) {
		mode = "names"
	}
	recursive := true
	if rec := a.w("search_recursive"); rec != nil {
		recursive = IsChecked(rec)
	}
	a.bridge.Request("ui.search_start", map[string]any{
		"job_id": a.searchJob, "root": root, "query": query, "mode": mode, "recursive": recursive,
	})
	SetSubjectBool("search_running", true)
	a.renderSearchResults()
	if s := a.w("search_status"); s != nil {
		SetLabelText(s, "Searching…")
	}
}

func (a *App) stopSearch() {
	if a.bridge != nil && a.searchJob != "" {
		a.bridge.Request("ui.search_stop", map[string]any{"job_id": a.searchJob})
	}
	a.searchJob = ""
	SetSubjectBool("search_running", false)
}

func (a *App) submitCreateArchive() {
	if a.overlayID != "create_archive" || a.overlay == nil {
		return
	}
	name := strings.TrimSpace(GetTextareaText(a.overlay.Obj("ca_name")))
	errLbl := a.overlay.Obj("ca_error")
	if name == "" {
		setSettingsError(errLbl, "Archive name is required.")
		return
	}
	formats := []string{"zip", "tar.gz", "tar.xz", "7z", "encryptedZip"}
	idx := GetDropdownSelected(a.overlay.Obj("ca_fmt"))
	if idx < 0 || idx >= len(formats) {
		idx = 0
	}
	fmtName := formats[idx]
	pass := GetTextareaText(a.overlay.Obj("ca_pass"))
	confirm := GetTextareaText(a.overlay.Obj("ca_confirm"))
	if fmtName == "encryptedZip" && (pass == "" || pass != confirm) {
		setSettingsError(errLbl, "Passwords must be non-empty and match.")
		return
	}
	if fmtName == "7z" && pass != confirm {
		setSettingsError(errLbl, "Passwords do not match.")
		return
	}
	SetSubjectBool("settings_error", false)
	sel := a.selectedPaths()
	srcs := make([]any, 0, len(sel))
	for _, s := range sel {
		srcs = append(srcs, s)
	}
	sendFmt := fmtName
	if sendFmt == "encryptedZip" {
		sendFmt = "7z"
	}
	a.sendAction("archive.create", map[string]any{
		"srcs": srcs, "dest_dir": a.currentDir(), "name": name, "format": sendFmt,
		"passphrase": pass,
	})
	a.closeOverlay()
}

func (a *App) submitExtractArchive() {
	if a.overlayID != "extract_archive" || a.overlay == nil {
		return
	}
	dest := normalizePathInputText(strings.TrimSpace(GetTextareaText(a.overlay.Obj("ea_dest"))))
	archive := a.extractPath
	if archive == "" {
		archive = a.selectedPrimary()
	}
	if archive == "" {
		setSettingsError(a.overlay.Obj("ea_error"), "Select an archive first.")
		return
	}
	if dest == "" {
		dest = a.currentDir()
	}
	a.sendAction("archive.extract", map[string]any{
		"archive": archive, "dest_dir": dest, "password": GetTextareaText(a.overlay.Obj("ea_pass")),
	})
	a.extractPath = ""
	a.closeOverlay()
}

func (a *App) submitConnectServer() {
	if a.overlayID != "connect_server" || a.overlay == nil {
		return
	}
	host := strings.TrimSpace(GetTextareaText(a.overlay.Obj("cs_host")))
	errLbl := a.overlay.Obj("cs_error")
	if host == "" {
		setSettingsError(errLbl, "Host is required.")
		return
	}
	schemes := []string{"sftp", "ssh", "smb", "davs", "dav", "ftp", "ftps", "nfs", "afp"}
	scheme := "sftp"
	if dd := a.overlay.Obj("cs_scheme"); dd != nil {
		idx := GetDropdownSelected(dd)
		if idx >= 0 && idx < len(schemes) {
			scheme = schemes[idx]
		}
	}
	user := strings.TrimSpace(GetTextareaText(a.overlay.Obj("cs_user")))
	port := 0
	if sb := a.overlay.Obj("cs_port"); sb != nil {
		port = GetSpinboxValue(sb)
	}
	path := strings.TrimSpace(GetTextareaText(a.overlay.Obj("cs_path")))
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := scheme + "://"
	if user != "" {
		uri += user + "@"
	}
	uri += host
	if port > 0 {
		uri += fmt.Sprintf(":%d", port)
	}
	uri += path
	SetSubjectBool("settings_error", false)
	a.sendAction("gvfs.mount_remote", map[string]any{"uri": uri, "scheme": scheme, "host": host, "user": user, "path": path})
	a.closeOverlay()
}

func (a *App) submitOpenWith() {
	if a.overlayID == "open_with" && a.overlay != nil && a.openWithPath != "" && a.openWithApp != "" {
		setDefault := false
		if chk := a.overlay.Obj("ow_always"); chk != nil {
			setDefault = IsChecked(chk)
		}
		a.sendAction("system.open_with_app", map[string]any{
			"path": a.openWithPath, "app": a.openWithApp, "mime": a.openWithMime, "set_default": setDefault,
		})
	}
	a.openWithPath = ""
	a.openWithMime = ""
	a.openWithApp = ""
	a.closeOverlay()
}

func (a *App) submitMoveCopy() {
	if a.overlayID != "move_copy" || a.overlay == nil {
		return
	}
	dest := normalizePathInputText(strings.TrimSpace(GetTextareaText(a.overlay.Obj("mc_dest"))))
	errLbl := a.overlay.Obj("mc_error")
	if dest == "" {
		setSettingsError(errLbl, "Destination is required.")
		return
	}
	if len(a.moveCopySrcs) == 0 {
		setSettingsError(errLbl, "No source items selected.")
		return
	}
	conflicts := []string{"ask", "overwrite", "skip", "keep_both"}
	policy := "ask"
	if dd := a.overlay.Obj("mc_conflict"); dd != nil {
		idx := GetDropdownSelected(dd)
		if idx >= 0 && idx < len(conflicts) {
			policy = conflicts[idx]
		}
	}
	mode := a.moveCopyMode
	if mode == "" {
		mode = "copy"
	}
	SetSubjectBool("settings_error", false)
	a.sendAction("transfer.start", map[string]any{
		"srcs": toAnyStrings(a.moveCopySrcs), "dest_dir": dest, "kind": mode, "conflict_policy": policy,
	})
	a.moveCopySrcs = nil
	a.closeOverlay()
}

func (a *App) sendPTY(data string) {
	if data == "" || a.bridge == nil {
		return
	}
	a.ensurePTY()
	if a.ptyStarted {
		a.bridge.Request("ui.pty_input", map[string]any{"session_id": a.ptySession, "data": data})
	}
}

func (a *App) handleTerminalKey(ev sdlEvent) bool {
	ctrl := ev.Mod&modCtrl != 0
	shift := ev.Mod&modShift != 0
	if ctrl && shift {
		switch canonicalKeySym(ev.Sym) {
		case 'v':
			a.pasteTerminalText()
			return true
		case 'c':
			return true
		}
	}
	if ctrl {
		sym := ev.Sym
		if sym >= 'A' && sym <= 'Z' {
			sym += 'a' - 'A'
		}
		if sym >= 'a' && sym <= 'z' {
			a.sendPTY(string([]byte{byte(sym - 'a' + 1)}))
			return true
		}
		if sym == 91 || sym == 92 || sym == 93 || sym == 94 || sym == 95 {
			a.sendPTY(string([]byte{byte(sym & 0x1f)}))
			return true
		}
	}
	switch ev.Sym {
	case keyReturn:
		a.sendPTY("\r")
	case keyBackspace:
		a.sendPTY("\x7f")
	case keyTab:
		a.sendPTY("\t")
	case keyEscape:
		a.sendPTY("\x1b")
	case keyDelete, 1073741900:
		a.sendPTY("\x1b[3~")
	case keyUp:
		a.sendPTY("\x1b[A")
	case keyDown:
		a.sendPTY("\x1b[B")
	case keyRight:
		a.sendPTY("\x1b[C")
	case keyLeft:
		a.sendPTY("\x1b[D")
	case keyHome:
		a.sendPTY("\x1b[H")
	case keyEnd:
		a.sendPTY("\x1b[F")
	case keyPageUp:
		a.sendPTY("\x1b[5~")
	case keyPageDown:
		a.sendPTY("\x1b[6~")
	default:
		if ev.Sym >= 32 && ev.Sym <= 126 && !ctrl {
			// printable characters arrive through SDL_TEXTINPUT
			return true
		}
		return false
	}
	return true
}

func (a *App) handleSDLEvent(ev sdlEvent) {
	switch ev.Kind {
	case sdlKindText:
		a.handleTextInput(ev.Text)
	case sdlKindKey:
		if ev.Down == 0 {
			return
		}
		a.suppressNextText = false
		if a.termFocused && a.showTerminal && a.activeScreen == "explorer" && a.overlay == nil {
			if a.handleTerminalKey(ev) {
				return
			}
		}
		a.handleKeyDown(ev)
	case sdlKindMouse:
		a.suppressNextText = false
		a.handleMouseButtonMods(ev.Button, ev.Down, ev.X, ev.Y, ev.Mod)
	case sdlKindMouseMove:
		a.suppressNextText = false
		a.handleMouseMove(ev.X, ev.Y)
	case sdlKindTouch:
		a.suppressNextText = false
		a.handleTouchEvent(ev)
	case sdlKindWheel:
		a.suppressNextText = false
		a.handleWheelEvent(ev)
	case sdlKindLeave:
		a.suppressNextText = false
		a.hideTooltip()
	case sdlKindDrop:
		a.suppressNextText = false
		a.handleExternalDrop(ev.Path, a.pointerX, a.pointerY, ev.Mod)
	}
}

func (a *App) isTerminalTarget(target Obj) bool {
	view := a.w("terminal_view")
	panel := a.w("terminal_panel")
	if view == nil && panel == nil {
		return false
	}
	for t := target; t != nil; t = ParentObj(t) {
		if t == view || t == panel {
			return true
		}
	}
	return false
}

func (a *App) handleMouseButton(button, down, x, y int) {
	a.handleMouseButtonMods(button, down, x, y, 0)
}

func (a *App) handleMouseButtonMods(button, down, x, y, mods int) {
	root := a.activeFocusRoot()
	if root == nil {
		root = a.ex.Root()
	}
	if root == nil {
		return
	}
	if down == 0 {
		if a.resizeDrag != "" {
			drag := a.resizeDrag
			a.resizeDrag = ""
			switch drag {
			case "sidebar":
				a.setSettingsChoice("layout", "sidebarWidth", a.sidebarWidth)
				a.saveSettings()
			case "preview":
				a.syncWorkspaceSettings()
				a.saveSettings()
				if GetSubjectInt("preview_mode") == 2 && a.previewPath != "" {
					a.previewPDFAt = time.Now().Add(150 * time.Millisecond)
				}
			}
			a.notifyLayout()
		}
		if a.tabDragIdx >= 0 {
			src := a.tabDragIdx
			a.tabDragIdx = -1
			exRoot := a.ex.Root()
			if exRoot != nil {
				target := a.tabIndexAt(exRoot, x, y)
				moved := x - a.tabDragStartX
				if target >= 0 && target != src && (moved > 12 || moved < -12) {
					a.moveTab(src, target)
				}
			}
		}
		if a.handleDnDMouseUp(x, y, mods) {
			return
		}
		return
	}
	a.suppressNextRowClick = false
	a.pointerX, a.pointerY = x, y
	if down != 0 {
		a.hideTooltip()
	}
	if a.overlay != nil {
		if button == 3 {
			a.closeOverlay()
			return
		}
		if button != 1 {
			return
		}
		if a.overlayID == "context_menu" || a.overlayID == "pane_appearance" {
			var panel Obj
			if a.overlayID == "context_menu" {
				panel = a.overlay.Obj("context_menu_panel")
			} else {
				panel = a.overlay.Obj("pane_appearance_card")
			}
			if panel != nil {
				px, py, pw, ph := ObjCoords(panel)
				if x >= px && x < px+pw && y >= py && y < py+ph {
					hit := HitTest(panel, x, y)
					if f := a.focusableAncestor(hit); f != nil {
						if IsEditable(f) {
							a.focusEditableAtClick(f)
						} else {
							a.setKeyFocus(f)
						}
					}
					return
				}
			}
			if a.overlayID == "pane_appearance" && a.overlay != nil {
				if combo := a.overlay.Obj("pa_theme_combo"); combo != nil && IsDropdownOpen(combo) {
					if list := DropdownList(combo); list != nil {
						lx, ly, lw, lh := ObjCoords(list)
						if x >= lx && x < lx+lw && y >= ly && y < ly+lh {
							return
						}
					}
				}
			}
			if time.Since(a.overlayOpenedAt) < 250*time.Millisecond {
				return
			}
			if a.overlay != nil {
				a.closeOverlay()
			}
			return
		}
		overlayRoot := a.overlay.Obj("root")
		if overlayRoot != nil {
			hit := HitTest(overlayRoot, x, y)
			if hit == nil || hit == overlayRoot {
				if time.Since(a.overlayOpenedAt) >= 250*time.Millisecond {
					a.closeOverlay()
				}
				return
			}
			if f := a.focusableAncestor(hit); f != nil {
				if IsEditable(f) {
					a.focusEditableAtClick(f)
				} else {
					a.setKeyFocus(f)
				}
			}
		}
		return
	}
	if button == 3 {
		if a.activeScreen == "explorer" {
			a.handleRightClick(x, y)
		}
		return
	}
	if a.activeScreen != "explorer" {
		if button == 1 {
			if hit := HitTest(root, x, y); hit != nil {
				if f := a.focusableAncestor(hit); f != nil {
					if IsEditable(f) {
						a.focusEditableAtClick(f)
					} else {
						a.setKeyFocus(f)
					}
				} else {
					a.clearKeyFocus()
				}
			}
		}
		return
	}
	if button == 4 || button == 5 {
		if a.settingsBool("files", "mouseUseExtraButtons", true) {
			if button == 4 {
				a.goBack()
			} else {
				a.goForward()
			}
			return
		}
	}
	target := HitTest(root, x, y)
	if ps := a.paneStateForTarget(target); ps != nil {
		a.focusPane(ps.pane.ID)
	}
	if button == 1 {
		a.termFocused = a.isTerminalTarget(target)
		if a.termFocused {
			a.ensurePTY()
			a.clearKeyFocus()
		} else if f := a.focusableAncestor(target); f != nil && IsEditable(f) {
			a.focusEditableAtClick(f)
		} else {
			a.clearKeyFocus()
		}
	}
	if button == 2 {
		for t := target; t != nil; t = ParentObj(t) {
			key := objKey(t)
			if hit, ok := a.tabCloseHits[key]; ok {
				a.closeTabAtPane(hit.PaneID, hit.Index)
				return
			}
			if hit, ok := a.tabHits[key]; ok {
				a.closeTabAtPane(hit.PaneID, hit.Index)
				return
			}
		}
		return
	}
	if button != 1 {
		return
	}
	// Resize handles and tab drag start.
	if a.tryStartSplitResize(x, y) {
		return
	}
	for t := target; t != nil; t = ParentObj(t) {
		if t == a.w("sidebar_resize_handle") && a.showSidebar {
			a.resizeDrag = "sidebar"
			a.resizeStartX = x
			a.resizeStartW = a.sidebarWidth
			return
		}
		if t == a.w("preview_handle") && a.showPreview {
			a.resizeDrag = "preview"
			a.resizeStartX = x
			a.resizeStartW = a.previewWidth
			return
		}
	}
	for t := target; t != nil; t = ParentObj(t) {
		key := objKey(t)
		if _, ok := a.tabCloseHits[key]; ok {
			return
		}
		if hit, ok := a.tabHits[key]; ok {
			a.tabDragIdx = hit.Index
			a.tabDragStartX = x
			return
		}
	}
	a.tryArmContentDrag(target, x, y, mods)
}

func (a *App) moveTab(src, dst int) {
	pane := a.activePane()
	if pane == nil || src < 0 || dst < 0 || src >= len(pane.Tabs) || dst >= len(pane.Tabs) || src == dst {
		return
	}
	t := pane.Tabs[src]
	pane.Tabs = append(pane.Tabs[:src], pane.Tabs[src+1:]...)
	if dst > len(pane.Tabs) {
		dst = len(pane.Tabs)
	}
	pane.Tabs = append(pane.Tabs, nil)
	copy(pane.Tabs[dst+1:], pane.Tabs[dst:])
	pane.Tabs[dst] = t
	if pane.Active == src {
		pane.Active = dst
	} else if src < pane.Active && dst >= pane.Active {
		pane.Active--
	} else if src > pane.Active && dst <= pane.Active {
		pane.Active++
	}
	a.renderTabs()
	a.notifyLayout()
}

func (a *App) tabIndexAt(root Obj, x, y int) int {
	target := HitTest(root, x, y)
	for t := target; t != nil; t = ParentObj(t) {
		if hit, ok := a.tabHits[objKey(t)]; ok {
			return hit.Index
		}
		if hit, ok := a.tabCloseHits[objKey(t)]; ok {
			return hit.Index
		}
	}
	return -1
}

func (a *App) handleMouseMove(x, y int) {
	a.pointerX, a.pointerY = x, y
	switch a.resizeDrag {
	case "sidebar":
		a.hideTooltip()
		w := a.resizeStartW + (x - a.resizeStartX)
		if w < 144 {
			w = 144
		}
		if w > 480 {
			w = 480
		}
		a.sidebarWidth = w
		SetObjWidth(a.w("sidebar"), w)
	case "preview":
		a.hideTooltip()
		w := a.resizeStartW - (x - a.resizeStartX)
		if w < 120 {
			w = 120
		}
		if w > 720 {
			w = 720
		}
		a.previewWidth = w
		SetObjWidth(a.w("preview_panel"), w)
		a.applyPreviewZoom()
	default:
		if a.handleDnDMouseMove(x, y, CurrentMods()) {
			return
		}
		a.updateHoverTooltip(x, y)
	}
}

func (a *App) updatePreviewSelection() {
	sel := a.selectedPrimary()
	if !a.showPreview {
		return
	}
	if sel == "" {
		a.clearPreview()
		return
	}
	a.requestPreview(sel)
}

func (a *App) rowContextMenuFromTarget(target Obj, x, y int) bool {
	for t := target; t != nil; t = ParentObj(t) {
		key := objKey(t)
		if hit, ok := a.rowHits[key]; ok {
			a.focusPane(hit.PaneID)
			if tab := a.activeTab(); tab != nil {
				vis := a.visibleEntries(tab)
				if hit.Index >= 0 && hit.Index < len(vis) {
					if !tab.Selected[vis[hit.Index].Path] {
						a.selectSingle(vis[hit.Index].Path)
					}
					a.rowContextMenuAt(vis[hit.Index], x, y)
					return true
				}
			}
		}
		if hit, ok := a.gridHits[key]; ok {
			a.focusPane(hit.PaneID)
			if tab := a.activeTab(); tab != nil {
				vis := a.visibleEntries(tab)
				if hit.Index >= 0 && hit.Index < len(vis) {
					if !tab.Selected[vis[hit.Index].Path] {
						a.selectSingle(vis[hit.Index].Path)
					}
					a.rowContextMenuAt(vis[hit.Index], x, y)
					return true
				}
			}
		}
		if ref, ok := a.treeRowData[key]; ok {
			a.focusPane(ref.PaneID)
			if tab := a.activeTab(); tab != nil {
				if !tab.Selected[ref.Entry.Path] {
					a.selectSingle(ref.Entry.Path)
				}
			}
			a.rowContextMenuAt(ref.Entry, x, y)
			return true
		}
		if hit, ok := a.columnHits[key]; ok {
			a.focusPane(hit.PaneID)
			if tab := a.activeTab(); tab != nil {
				for _, e := range a.visibleEntries(tab) {
					if e.Path == hit.Path {
						if !tab.Selected[e.Path] {
							a.selectSingle(e.Path)
						}
						a.rowContextMenuAt(e, x, y)
						return true
					}
				}
			}
		}
	}
	return false
}

func (a *App) targetInPaneContent(target Obj) bool {
	ps := a.activePaneState()
	if ps == nil || ps.leaf == nil {
		return false
	}
	root := ps.leaf.Root()
	lists := []Obj{ps.leaf.Obj("file_list_scroll"), ps.leaf.Obj("file_grid_scroll"), ps.leaf.Obj("columns_host")}
	for t := target; t != nil; t = ParentObj(t) {
		for _, l := range lists {
			if l != nil && t == l {
				return true
			}
		}
		if t == root {
			return true
		}
	}
	return false
}

func (a *App) handleRightClick(x, y int) {
	if a.activeScreen != "explorer" {
		return
	}
	root := a.ex.Root()
	if root == nil {
		return
	}
	if a.overlay != nil {
		a.closeOverlay()
		return
	}
	target := HitTest(root, x, y)
	if ps := a.paneStateForTarget(target); ps != nil {
		a.focusPane(ps.pane.ID)
	}
	if a.rowContextMenuFromTarget(target, x, y) {
		return
	}
	if a.targetInPaneContent(target) {
		a.rootContextMenu(x, y)
		return
	}
	for t := target; t != nil; t = ParentObj(t) {
		key := objKey(t)
		if hit, ok := a.tabHits[key]; ok {
			a.focusPane(hit.PaneID)
			a.selectTabIndex(hit.Index)
			a.openTabContextMenu(hit.PaneID, hit.Index, a.tabRootObj(hit.PaneID, hit.Index))
			return
		}
		if hit, ok := a.crumbHits[key]; ok {
			a.focusPane(hit.PaneID)
			a.navigateTo(hit.Target, true)
			return
		}
		for _, hits := range a.dynOwners {
			if fn, ok := hits[key]; ok {
				fn()
				return
			}
		}
		if hit, ok := a.sidebarLongHits[key]; ok {
			a.pointerX, a.pointerY = x, y
			if hit.Kind == "bookmark" {
				a.openBookmarkContextMenu(hit.Path, hit.Label, nil)
			} else if hit.Action != nil {
				hit.Action(nil)
			}
			return
		}
		if fn, ok := a.sidebarHits[key]; ok {
			fn()
			return
		}
		if fn, ok := a.treeHits[key]; ok {
			fn()
			return
		}
	}
}

func (a *App) openBookmarkContextMenu(path, label string, anchor Obj) {
	if label == "" {
		label = filepath.Base(path)
	}
	items := []ActionRowItem{
		{Label: "Rename bookmark"},
		{Label: "Remove bookmark"},
	}
	actions := []func(){
		func() {
			a.openTextPrompt("Bookmark label:", label, func(v string) {
				v = strings.TrimSpace(v)
				if v == "" {
					return
				}
				for i := range a.bookmarks {
					if a.bookmarks[i].Path == path {
						a.bookmarks[i].Label = v
						break
					}
				}
				a.renderSidebar()
				a.sendBookmarks()
				a.toast("Bookmark renamed")
			})
		},
		func() {
			out := a.bookmarks[:0]
			for _, b := range a.bookmarks {
				if b.Path != path {
					out = append(out, b)
				}
			}
			a.bookmarks = out
			a.renderSidebar()
			a.sendBookmarks()
			a.toast("Removed from bookmarks")
		},
	}
	a.openMenuBelow(anchor, items, actions)
}

var paneSwatchColors = []string{
	"#3b82f6", "#6366f1", "#8b5cf6", "#a855f7", "#d946ef", "#ec4899", "#f43f5e",
	"#ef4444", "#f97316", "#f59e0b", "#eab308", "#84cc16", "#22c55e", "#10b981",
	"#14b8a6", "#06b6d4", "#0ea5e9", "#b45309", "#65a30d", "#1e40af", "#be123c",
}

var themeOrder = []string{
	"catppuccin_mocha", "catppuccin_latte", "nord", "dracula",
	"tokyo_night", "gruvbox", "solarized_light", "rose_pine",
	"one_dark", "kanagawa", "github_light", "gruvbox_light",
	"solarized_dark", "everforest_dark",
}

func parseHexRGB(hex string) (int, int, int, bool) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	r, e1 := parseHex2(h[0:2])
	g, e2 := parseHex2(h[2:4])
	b, e3 := parseHex2(h[4:6])
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, 0, 0, false
	}
	return r, g, b, true
}

func parseHex2(s string) (int, error) {
	var v int
	_, err := fmt.Sscanf(s, "%02x", &v)
	return v, err
}

func blendHex(base, tint string, ratio float64) string {
	br, bg, bb, ok1 := parseHexRGB(base)
	tr, tg, tb, ok2 := parseHexRGB(tint)
	if !ok1 || !ok2 {
		return tint
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	mix := func(a, b int) int { return int(float64(a)*(1-ratio) + float64(b)*ratio + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", mix(br, tr), mix(bg, tg), mix(bb, tb))
}

func (a *App) appearanceColorsFor(eff PaneAppearance) (base, surface, border, accent string, borderWidth int) {
	pal := a.globalPalette()
	base = pal.BgBase
	surface = pal.BgSurface
	border = pal.BorderSubtle
	accent = pal.Accent
	switch eff.Mode {
	case "accent":
		acc := eff.Accent
		if !isHexColor(acc) {
			acc = "#3b82f6"
		}
		tint := eff.Tint
		if tint < 0 {
			tint = 0
		} else if tint > 20 {
			tint = 20
		}
		ratio := float64(tint) / 100.0
		base = blendHex(pal.BgBase, acc, ratio)
		surface = blendHex(pal.BgSurface, acc, ratio*1.15)
		border = blendHex(pal.BorderSubtle, acc, ratio*1.6)
		accent = acc
		borderWidth = 2
	case "theme":
		if pp, ok := themePalettes[eff.ThemeID]; ok {
			base = pp.BgBase
			surface = pp.BgSurface
			border = pp.BorderSubtle
			accent = pp.Accent
			borderWidth = 2
		}
	}
	return
}

func (a *App) paneAppearanceColorsFor(pane *Pane) (base, surface, border, accent string, borderWidth int) {
	return a.appearanceColorsFor(a.effectiveActiveAppearance(pane))
}

func (a *App) tabAppearanceColorsFor(pane *Pane, tab *Tab) (base, surface, border, accent string, borderWidth int) {
	return a.appearanceColorsFor(a.effectiveTabAppearance(pane, tab))
}

func (a *App) paneAppearanceColors() (base, surface, border, accent string, borderWidth int) {
	return a.paneAppearanceColorsFor(a.activePane())
}

func (a *App) applyPaneAppearance() {
	a.applyUIThemeForActiveAppearance()
	base, surface, border, accent, borderWidth := a.paneAppearanceColors()
	// Keep inherited/global subjects in sync with the active pane for tests and
	// for any template widget created later; every existing pane then gets its
	// own local overrides below so split panes can use different colors/themes.
	SetSubjectColor("pane_base_color", base)
	SetSubjectColor("pane_surface_color", surface)
	SetSubjectColor("pane_border_color", border)
	SetSubjectColor("pane_accent", accent)
	for _, ps := range a.paneUI {
		if ps == nil || ps.leaf == nil {
			continue
		}
		pbase, psurface, pborder, paccent, pbw := a.paneAppearanceColorsFor(ps.pane)
		root := ps.leaf.Root()
		SetBgColor(root, pbase)
		SetBorderColor(root, paccent)
		SetBorderWidth(root, pbw)
		if tabs := ps.leaf.Obj("pane_tabs"); tabs != nil {
			SetBgColor(tabs, psurface)
			SetBorderColor(tabs, pborder)
		}
		if corner := ps.leaf.Obj("pane_tab_corner"); corner != nil {
			SetBgColor(corner, psurface)
			SetBorderColor(corner, pborder)
		}
		if bar := ps.leaf.Obj("address_bar"); bar != nil {
			SetBgColor(bar, psurface)
			SetBorderColor(bar, pborder)
		}
		if status := ps.leaf.Obj("pane_status_bar"); status != nil {
			SetBgColor(status, psurface)
			SetBorderColor(status, pborder)
		}
		if cb := ps.leaf.Obj("pane_color_btn"); cb != nil {
			eff := a.effectiveActiveAppearance(ps.pane)
			if eff.Mode == "accent" {
				SetIconColor(cb, paccent)
			} else {
				SetIconColor(cb, a.globalPalette().TextPrimary)
			}
		}
		_ = borderWidth
	}
	if a.settingsView != nil {
		if sw := a.settingsView.Obj("set_accent_swatch"); sw != nil {
			SetBgColor(sw, a.paneAccent)
		}
	}
}

func (a *App) openPaneAppearance(anchor Obj) {
	a.openAppearanceOverlay(anchor, "pane")
}

func (a *App) openTabAppearance(anchor Obj) {
	a.openAppearanceOverlay(anchor, "tab")
}

func (a *App) openAppearanceOverlay(anchor Obj, target string) {
	if target != "tab" {
		target = "pane"
	}
	a.appearanceTarget = target
	a.syncActivePaneAppearanceFields()
	o := a.openOverlay("pane_appearance")
	if o == nil {
		return
	}
	a.swatchHits = make(map[uintptr]string)
	for i, hexv := range paneSwatchColors {
		if obj := o.Obj(fmt.Sprintf("pa_swatch_%d", i)); obj != nil {
			a.swatchHits[objKey(obj)] = hexv
		}
	}
	a.refreshAppearanceOverlay()
	if card := o.Obj("pane_appearance_card"); card != nil {
		if anchor == nil {
			if target == "tab" {
				anchor = a.w("pane_color_btn")
			} else {
				anchor = a.w("pane_color_btn")
			}
		}
		a.positionMenuPanel(card, anchor, 180, 120)
	}
	a.syncInputFocus()
}

func (a *App) refreshAppearanceOverlay() {
	if a.overlayID != "pane_appearance" || a.overlay == nil {
		return
	}
	o := a.overlay
	tabTarget := a.appearanceTargetIsTab()
	if lbl := o.Obj("pa_title"); lbl != nil {
		if tabTarget {
			SetLabelText(lbl, "Tab Theme & Accent")
		} else {
			SetLabelText(lbl, "Pane Theme & Accent")
		}
	}
	if btn := o.Obj("pa_inherit_btn"); btn != nil {
		if tabTarget {
			SetChildLabelText(btn, "Use pane theme")
		} else {
			SetChildLabelText(btn, "Inherit global theme")
		}
	}
	SetChecked(o.Obj("pa_target_pane_btn"), !tabTarget)
	SetChecked(o.Obj("pa_target_tab_btn"), tabTarget)
	eff := a.effectiveTargetAppearance()
	tint := eff.Tint
	if tint <= 0 {
		tint = 8
	}
	if tint > 20 {
		tint = 20
	}
	SetSliderValue(o.Obj("pa_tint_slider"), tint)
	SetLabelText(o.Obj("pa_tint_value"), fmt.Sprintf("%d%%", tint))
	if combo := o.Obj("pa_theme_combo"); combo != nil {
		options := make([]string, 0, len(themeOrder)+1)
		if tabTarget {
			options = append(options, "Use pane theme")
		} else {
			options = append(options, "Inherit global theme")
		}
		for _, tid := range themeOrder {
			name := tid
			if pal, ok := themePalettes[tid]; ok && pal.Name != "" {
				name = pal.Name
			}
			options = append(options, name)
		}
		SetDropdownOptions(combo, options)
		stored := a.targetStoredAppearance()
		idx := 0
		if strings.EqualFold(strings.TrimSpace(stored.Mode), "theme") {
			for i, tid := range themeOrder {
				if tid == stored.ThemeID {
					idx = i + 1
					break
				}
			}
		} else if !tabTarget && strings.EqualFold(strings.TrimSpace(eff.Mode), "theme") {
			for i, tid := range themeOrder {
				if tid == eff.ThemeID {
					idx = i + 1
					break
				}
			}
		}
		SetDropdownSelected(combo, idx)
	}
}

func (a *App) tabRootObj(paneID string, idx int) Obj {
	ps := a.paneUI[paneID]
	if ps == nil || ps.tabs == nil || idx < 0 || idx >= ps.tabs.Len() {
		return nil
	}
	return ps.tabs.Root(idx)
}

func (a *App) openTabContextMenu(paneID string, idx int, anchor Obj) {
	pane := a.findPane(paneID)
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) || pane.Tabs[idx] == nil {
		return
	}
	tab := pane.Tabs[idx]
	items := []ActionRowItem{{Label: "Tab theme & accent…", Icon: "palette"}}
	actions := []func(){
		func() {
			a.activePaneID = paneID
			a.selectTabIndex(idx)
			a.openTabAppearance(a.tabRootObj(paneID, idx))
		},
	}
	if _, explicit := a.explicitAppearance(tab.Appearance); explicit {
		items = append(items, ActionRowItem{Label: "Use pane theme", Icon: "layers"})
		actions = append(actions, func() {
			tab.Appearance = PaneAppearance{Mode: "inherit"}
			a.activePaneID = paneID
			a.selectTabIndex(idx)
			a.syncActivePaneAppearanceFields()
			a.applyPaneAppearance()
			a.notifyLayout()
		})
	}
	items = append(items, ActionRowItem{Label: "Duplicate tab", Icon: "copy"})
	actions = append(actions, func() { a.duplicateTab(paneID, idx) })
	a.openMenuBelow(anchor, items, actions)
}

func (a *App) openToolbarModeMenu(anchor Obj) {
	mode := "minimal"
	if !a.toolbarMinimal {
		mode = "ribbon"
	}
	items := []ActionRowItem{
		{Label: "Minimal", Detail: ""},
		{Label: "Ribbon", Detail: ""},
	}
	if mode == "minimal" {
		items[0].Detail = "✓"
	} else {
		items[1].Detail = "✓"
	}
	actions := []func(){
		func() { a.setToolbarMode("minimal") },
		func() { a.setToolbarMode("ribbon") },
	}
	a.openMenuBelow(anchor, items, actions)
}

func (a *App) setToolbarMode(mode string) {
	if mode == "ribbon" {
		a.toolbarMinimal = false
		a.ribbonVisible = true
	} else {
		a.toolbarMinimal = true
		a.ribbonVisible = false
	}
	SetSubjectBool("toolbar_minimal", a.toolbarMinimal)
	SetSubjectBool("ribbon_visible", a.ribbonVisible)
	SetSubjectInt("ribbon_tab", a.ribbonTab)
	a.setSettingsChoice("layout", "toolbarMode", mode)
	a.setSettingsChoice("layout", "ribbonCollapsed", !a.ribbonVisible)
	a.setSettingsChoice("layout", "ribbonTab", a.ribbonTab)
	a.saveSettings()
	a.updateRibbonTabs()
	a.notifyLayout()
}

func (a *App) setSettingsNav(idx int) {
	if a.settingsView == nil {
		return
	}
	ids := []string{"set_nav_appearance", "set_nav_layout", "set_nav_files",
		"set_nav_performance", "set_nav_shortcuts", "set_nav_about"}
	for i, id := range ids {
		if obj := a.settingsView.Obj(id); obj != nil {
			SetChecked(obj, i == idx)
		}
	}
}

func (a *App) applyThemeID(id string) {
	a.themeID = themeKey(id)
	a.setSettingsChoice("appearance", "themeId", themeQtID(a.themeID))
	if pal, ok := themePalettes[a.themeID]; ok {
		a.setSettingsChoice("appearance", "colorScheme", pal.Scheme)
	}
	a.syncActivePaneAppearanceFields()
	a.applyPaneAppearance()
	a.applyTerminalTheme()
	a.updateAppIcon()
	a.renderAll()
	a.saveSettings()
	a.notifyLayout()
	if a.settingsView != nil {
		// Keep the theme dropdown aligned when the scheme shortcut changed it.
		for i, val := range settingsDropdownDefs["set_theme"].Values {
			if val == themeQtID(a.themeID) {
				if dd := a.settingsView.Obj("set_theme"); dd != nil {
					SetDropdownSelected(dd, i)
				}
				break
			}
		}
	}
}

func (a *App) setSchemeChecked(active string) {
	if a.settingsView == nil {
		return
	}
	for _, id := range []string{"set_scheme_system", "set_scheme_light", "set_scheme_dark"} {
		if obj := a.settingsView.Obj(id); obj != nil {
			SetChecked(obj, id == active)
		}
	}
}
