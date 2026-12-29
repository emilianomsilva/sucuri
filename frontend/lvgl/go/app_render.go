package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type treeRowRef struct {
	PaneID string
	Entry  Entry
	Depth  int
}

type rowHit struct {
	PaneID string
	Index  int
}

type tabHit struct {
	PaneID string
	Index  int
}

type crumbHit struct {
	PaneID string
	Target string
}

type treeToggleRef struct {
	PaneID string
	Path   string
}

type columnHit struct {
	PaneID string
	Path   string
	IsDir  bool
	Dir    string
}

type sidebarLongHit struct {
	Kind   string
	Path   string
	Label  string
	Action func(anchor Obj)
}

func (a *App) initHitMaps() {
	a.rowHits = make(map[uintptr]rowHit)
	a.rowLongHits = make(map[uintptr]rowHit)
	a.gridHits = make(map[uintptr]rowHit)
	a.gridLongHits = make(map[uintptr]rowHit)
	a.treeRowHits = make(map[uintptr]rowHit)
	a.treeRowData = make(map[uintptr]treeRowRef)
	a.treeToggleHits = make(map[uintptr]treeToggleRef)
	a.columnHits = make(map[uintptr]columnHit)
	a.tabHits = make(map[uintptr]tabHit)
	a.tabCloseHits = make(map[uintptr]tabHit)
	a.crumbHits = make(map[uintptr]crumbHit)
}

func (a *App) clearPaneHits(paneID string) {
	for k, v := range a.rowHits {
		if v.PaneID == paneID {
			delete(a.rowHits, k)
		}
	}
	for k, v := range a.rowLongHits {
		if v.PaneID == paneID {
			delete(a.rowLongHits, k)
		}
	}
	for k, v := range a.gridHits {
		if v.PaneID == paneID {
			delete(a.gridHits, k)
		}
	}
	for k, v := range a.gridLongHits {
		if v.PaneID == paneID {
			delete(a.gridLongHits, k)
		}
	}
	for k, v := range a.treeRowHits {
		if v.PaneID == paneID {
			delete(a.treeRowHits, k)
		}
	}
	for k, v := range a.treeRowData {
		if v.PaneID == paneID {
			delete(a.treeRowData, k)
		}
	}
	for k, v := range a.treeToggleHits {
		if v.PaneID == paneID {
			delete(a.treeToggleHits, k)
		}
	}
	for k, v := range a.columnHits {
		if v.PaneID == paneID {
			delete(a.columnHits, k)
		}
	}
	/* tabHits/tabCloseHits/crumbHits are owned by renderPaneTabs and
	 * renderPaneBreadcrumbs: clearing them here (from renderPaneRows) used to
	 * wipe the hit maps right after the tabs/breadcrumbs were rendered, making
	 * tab switch/close and breadcrumb clicks dead. */
}

func (a *App) syncActiveWidgets() {
	ps := a.activePaneState()
	if ps == nil {
		a.tabRows = nil
		a.fileRows = nil
		a.gridRows = nil
		a.fileTreeRows = nil
		a.columnPanels = nil
		a.columnEntries = nil
		a.crumbRows = nil
		return
	}
	a.tabRows = ps.tabs
	a.fileRows = ps.files
	a.gridRows = ps.grid
	a.fileTreeRows = ps.fileTree
	a.columnPanels = ps.columns
	a.columnEntries = ps.columnEntries
	a.crumbRows = ps.crumbs
}

var paneLeafWidgetIDs = []string{
	"root", "pane_tabs", "pane_tab_strip", "pane_tab_corner", "pane_new_tab_btn",
	"pane_color_btn", "address_bar", "ab_back", "ab_forward", "ab_up", "ab_fav",
	"ab_copy_path", "address_stack", "breadcrumbs_row", "address_edit", "filter_bar",
	"filter_icon", "filter_edit", "filter_count", "filter_close", "filter_toggle_btn",
	"view_mode_btn", "pane_close_btn", "list_header", "hdr_name", "hdr_size", "hdr_mod",
	"hdr_type", "file_list_scroll", "file_grid_scroll", "columns_host", "pane_status_bar",
	"st_path", "st_info", "st_calc", "st_calc_btn", "node_0", "st_sel",
}

func (a *App) registerPaneTargets(paneID string, leaf *PaneLeafHandle) {
	if a.paneByTarget == nil || leaf == nil {
		return
	}
	for _, id := range paneLeafWidgetIDs {
		if o := leaf.Obj(id); o != nil {
			a.paneByTarget[objKey(o)] = paneID
		}
	}
}

func (a *App) paneStateForTarget(target Obj) *paneState {
	if target == nil || a.paneByTarget == nil {
		return nil
	}
	paneID, ok := a.paneByTarget[objKey(target)]
	if !ok {
		return nil
	}
	return a.paneUI[paneID]
}

func (a *App) renderPaneTree() {
	host := a.ex.Obj("pane_host")
	if host == nil {
		return
	}
	ClearChildren(host)
	a.clearDropHighlight()
	a.splitHandles = nil
	a.objs = make(map[string]Obj)
	a.paneUI = make(map[string]*paneState)
	a.paneByTarget = make(map[uintptr]string)
	a.initHitMaps()
	if a.layout == nil || len(a.allPanes()) == 0 {
		pane := a.activePane()
		if pane == nil && len(a.panes) > 0 {
			pane = a.panes[0]
		}
		if pane == nil {
			pane = &Pane{ID: "pane-1"}
			a.panes = []*Pane{pane}
		}
		a.layout = &PaneLayout{Pane: pane, Ratio: 0.5}
		if a.activePaneID == "" {
			a.activePaneID = pane.ID
		}
	}
	a.renderLayoutNode(host, a.layout)
	UpdateLayout(host)
	a.rebuildPaneOrder()
	for _, ps := range a.paneUI {
		a.renderPaneTabs(ps)
		a.renderPaneBreadcrumbs(ps)
		a.renderPaneRows(ps)
	}
	a.syncActiveWidgets()
	a.renderSidebar()
	a.applyActiveTabModeSubjects()
	a.syncActivePaneAppearanceFields()
	a.updateStatus()
	a.applyPaneAppearance()
}

func (a *App) renderLayoutNode(parent Obj, n *PaneLayout) Obj {
	if n == nil {
		return nil
	}
	if n.Pane != nil {
		leaf := CreatePaneLeaf(parent)
		if leaf == nil {
			return nil
		}
		a.paneUI[n.Pane.ID] = &paneState{pane: n.Pane, leaf: leaf}
		a.registerPaneTargets(n.Pane.ID, leaf)
		return leaf.Root()
	}
	ori := n.Orientation
	if ori == "" {
		ori = "horizontal"
	}
	host := CreateSplitHost(parent, ori)
	if host == nil {
		return nil
	}
	first := a.renderLayoutNode(host, n.First)
	if handle := CreateSplitHandle(host, ori); handle != nil {
		a.splitHandles = append(a.splitHandles, splitHandleRef{Obj: handle, Node: n})
	}
	second := a.renderLayoutNode(host, n.Second)
	ratio := n.Ratio
	if ratio < 0.15 || ratio > 0.85 {
		ratio = 0.5
	}
	g1 := int(ratio*100 + 0.5)
	if g1 < 1 {
		g1 = 1
	}
	g2 := 100 - g1
	if g2 < 1 {
		g2 = 1
	}
	SetFlexGrow(first, g1)
	SetFlexGrow(second, g2)
	return host
}

func (a *App) splitActive(sideBySide bool) {
	pane := a.activePane()
	if pane == nil {
		return
	}
	curTab := pane.activeTab()
	path := ""
	if curTab != nil {
		path = curTab.Path
	}
	if path == "" {
		path = a.home
	}
	newPane := &Pane{ID: a.nextPaneID()}
	if a.settingsBool("layout", "inheritPaneColorOnSplit", false) {
		newPane.Appearance = a.normalizePaneAppearance(a.effectivePaneAppearance(pane))
	}
	var viewMode, sortBy, sortOrder string
	viewMode, sortBy, sortOrder = "list", "name", "asc"
	if curTab != nil {
		if curTab.ViewMode != "" {
			viewMode = curTab.ViewMode
		}
		if curTab.SortBy != "" {
			sortBy = curTab.SortBy
		}
		if curTab.SortOrder != "" {
			sortOrder = curTab.SortOrder
		}
	}
	tab := &Tab{ID: a.nextTabID(), Path: path, ViewMode: viewMode, SortBy: sortBy, SortOrder: sortOrder,
		Selected: map[string]bool{}, History: []string{path}, HistIdx: 0}
	newPane.Tabs = []*Tab{tab}
	newPane.Active = 0
	leaf := a.findPaneNode(a.layout, pane.ID)
	if leaf == nil {
		return
	}
	ori := "vertical"
	if sideBySide {
		ori = "horizontal"
	}
	split := &PaneLayout{Orientation: ori, Ratio: 0.5, First: &PaneLayout{Pane: pane}, Second: &PaneLayout{Pane: newPane}}
	a.layout = a.replacePaneNode(a.layout, leaf, split)
	a.panes = append(a.panes, newPane)
	a.activePaneID = newPane.ID
	a.renderPaneTree()
	a.sendNavigateInPane(newPane, tab)
	a.notifyLayout()
}

func (a *App) replacePaneNode(root, old, replacement *PaneLayout) *PaneLayout {
	if root == nil {
		return replacement
	}
	if root == old {
		return replacement
	}
	root.First = a.replacePaneNode(root.First, old, replacement)
	root.Second = a.replacePaneNode(root.Second, old, replacement)
	return root
}

func (a *App) removePaneNode(root *PaneLayout, target *PaneLayout) *PaneLayout {
	if root == nil {
		return nil
	}
	if root == target {
		return nil
	}
	if root.Pane != nil {
		return root
	}
	first := a.removePaneNode(root.First, target)
	second := a.removePaneNode(root.Second, target)
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	root.First = first
	root.Second = second
	return root
}

func (a *App) closePane(paneID string) {
	if len(a.allPanes()) <= 1 {
		return
	}
	leaf := a.findPaneNode(a.layout, paneID)
	if leaf == nil {
		return
	}
	if leaf.Pane != nil {
		if a.closedTabIDs == nil {
			a.closedTabIDs = make(map[string]bool)
		}
		for _, t := range leaf.Pane.Tabs {
			if t != nil && t.ID != "" {
				a.closedTabIDs[t.ID] = true
			}
		}
	}
	a.layout = a.removePaneNode(a.layout, leaf)
	a.rebuildPaneOrder()
	if a.activePaneID == paneID {
		if panes := a.allPanes(); len(panes) > 0 {
			a.activePaneID = panes[0].ID
		}
	}
	a.renderPaneTree()
	a.notifyLayout()
}

func (a *App) focusPane(paneID string) {
	if paneID == "" || a.findPane(paneID) == nil || a.activePaneID == paneID {
		return
	}
	a.activePaneID = paneID
	a.syncActiveWidgets()
	a.syncActivePaneAppearanceFields()
	a.applyActiveTabModeSubjects()
	a.applyPaneAppearance()
	a.updateStatus()
	a.notifyLayout()
}

func (a *App) focusNextPane(delta int) {
	panes := a.allPanes()
	if len(panes) <= 1 {
		return
	}
	idx := 0
	for i, p := range panes {
		if p.ID == a.activePaneID {
			idx = i
			break
		}
	}
	n := len(panes)
	next := ((idx+delta)%n + n) % n
	a.focusPane(panes[next].ID)
}

func viewModeIconName(mode string) string {
	icon := "list"
	switch mode {
	case "details":
		icon = "table"
	case "grid":
		icon = "grid"
	case "columns":
		icon = "columns"
	case "tree":
		icon = "tree"
	}
	return icon
}

func (a *App) renderTabs() {
	ps := a.activePaneState()
	if ps == nil {
		return
	}
	a.renderPaneTabs(ps)
	a.syncActiveWidgets()
}

func (a *App) renderPaneTabs(ps *paneState) {
	if ps == nil || ps.pane == nil || ps.leaf == nil {
		return
	}
	parent := ps.leaf.Obj("pane_tab_strip")
	if parent == nil {
		return
	}
	for k, v := range a.tabHits {
		if v.PaneID == ps.pane.ID {
			delete(a.tabHits, k)
		}
	}
	for k, v := range a.tabCloseHits {
		if v.PaneID == ps.pane.ID {
			delete(a.tabCloseHits, k)
		}
	}
	items := make([]TabItem, 0, len(ps.pane.Tabs))
	for i, t := range ps.pane.Tabs {
		items = append(items, TabItem{Title: t.Title(), Active: i == ps.pane.Active})
	}
	ps.tabs = RenderTabs(parent, items)
	for i := 0; i < ps.tabs.Len(); i++ {
		a.tabHits[objKey(ps.tabs.Root(i))] = tabHit{PaneID: ps.pane.ID, Index: i}
		if closeBtn := ps.tabs.Close(i); closeBtn != nil {
			a.tabCloseHits[objKey(closeBtn)] = tabHit{PaneID: ps.pane.ID, Index: i}
		}
	}
}

func (a *App) renderBreadcrumbs() {
	ps := a.activePaneState()
	if ps == nil {
		return
	}
	a.renderPaneBreadcrumbs(ps)
	a.syncActiveWidgets()
}

func (a *App) renderPaneBreadcrumbs(ps *paneState) {
	if ps == nil || ps.pane == nil || ps.leaf == nil {
		return
	}
	parent := ps.leaf.Obj("breadcrumbs_row")
	if parent == nil {
		return
	}
	for k, v := range a.crumbHits {
		if v.PaneID == ps.pane.ID {
			delete(a.crumbHits, k)
		}
	}
	t := ps.pane.activeTab()
	if t == nil || t.Path == "" {
		ps.crumbs = RenderBreadcrumbs(parent, nil)
		return
	}
	path := t.Path
	var items []BreadcrumbItem
	var targets []string
	if strings.Contains(path, "://") {
		idx := strings.Index(path, "://")
		root := path[:idx+3]
		rootLabel := path[:idx]
		if rootLabel == "" {
			rootLabel = root
		}
		rest := strings.Trim(path[idx+3:], "/")
		items = append(items, BreadcrumbItem{Label: rootLabel, Current: rest == ""})
		targets = append(targets, root)
		acc := root
		if rest != "" {
			parts := strings.Split(rest, "/")
			for i, part := range parts {
				if !strings.HasSuffix(acc, "/") {
					acc += "/"
				}
				acc += part
				items = append(items, BreadcrumbItem{Label: part, Current: i == len(parts)-1})
				targets = append(targets, acc)
			}
		}
	} else {
		clean := filepath.Clean(path)
		root := string(filepath.Separator)
		rootLabel := ""
		rootIcon := "home"
		if vol := filepath.VolumeName(clean); vol != "" {
			root = vol + string(filepath.Separator)
			rootLabel = vol + string(filepath.Separator)
			rootIcon = ""
		}
		items = append(items, BreadcrumbItem{Label: rootLabel, Icon: rootIcon, Current: clean == root})
		targets = append(targets, root)
		if clean != root {
			if rel, err := filepath.Rel(root, clean); err == nil && rel != "." && rel != ".." &&
				!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				parts := strings.Split(rel, string(filepath.Separator))
				acc := root
				for i, part := range parts {
					if part == "" || part == "." {
						continue
					}
					acc = filepath.Join(acc, part)
					items = append(items, BreadcrumbItem{Label: part, Current: i == len(parts)-1})
					targets = append(targets, acc)
				}
			}
		}
	}
	ps.crumbs = RenderBreadcrumbs(parent, items)
	for i := 0; i < ps.crumbs.Len() && i < len(targets); i++ {
		a.crumbHits[objKey(ps.crumbs.Root(i))] = crumbHit{PaneID: ps.pane.ID, Target: targets[i]}
	}
	UpdateLayout(parent)
	ScrollToRight(parent)
}

func entryKind(e Entry) string {
	return formatTypeLabel(e)
}

func (a *App) entryDetail(e Entry) string {
	if !e.IsDir {
		return formatSizeUnit(e.Size, a.sizeUnit)
	}
	if !a.folderSizesEnabled() {
		return ""
	}
	a.ensureFolderSizeMaps()
	if a.folderSizeKnown[e.Path] {
		return formatSizeUnit(a.folderSizeCache[e.Path], a.sizeUnit)
	}
	if e.SizeKnown || e.Size > 0 {
		return formatSizeUnit(e.Size, a.sizeUnit)
	}
	if a.folderSizePending[e.Path] || a.folderSizeAutoAllowed(e.Path) {
		return "…"
	}
	return "—"
}

func (a *App) formatEntryDate(ts int64) string {
	return formatDateMode(ts, a.dateFormat)
}

func entryBadges(e Entry) []string {
	var out []string
	for _, em := range e.Emblems {
		if len(em) > 0 {
			out = append(out, strings.ToUpper(em[:1]))
		}
	}
	if e.IsSymlink {
		out = append([]string{"S"}, out...)
	}
	if e.Readonly {
		out = append(out, "R")
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func thumbEligible(e Entry) bool {
	if e.IsDir {
		return false
	}
	ext := strings.ToLower(strings.TrimPrefix(e.Extension, "."))
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(e.Name), "."))
	}
	switch ext {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "svg", "avif", "heic", "ico",
		"mp4", "mkv", "avi", "mov", "webm", "m4v",
		"pdf", "doc", "docx", "odt", "xls", "xlsx", "ods":
		return true
	}
	return false
}

func (a *App) requestThumbnailFor(e Entry, displayPx int) {
	if a.bridge == nil || !thumbEligible(e) || !a.settingsBool("appearance", "showThumbnails", true) {
		return
	}
	want := int(float64(displayPx)*2 + 0.5)
	if want < 64 {
		want = 64
	}
	if want > 512 {
		want = 512
	}
	if prev, ok := a.thumbRequested[e.Path]; ok {
		if prev >= want {
			return
		}
		// Request a larger thumbnail when zooming in; keep the existing one
		// displayed until the refreshed event arrives.
	} else if len(a.thumbRequested) >= 200 {
		return
	}
	a.thumbRequested[e.Path] = want
	a.bridge.Request("ui.request_thumbnail", map[string]any{"path": e.Path, "size": want})
}

func (a *App) fileRowFor(e Entry, selected bool, scale float64) FileRowItem {
	iconPx := scaledIconPx(20, scale)
	assetPx := snappedAssetPx(iconPx)
	a.requestThumbnailFor(e, iconPx)
	icon, color, asset, typical := a.entryIconFields(e, assetPx)
	tint, tintOpa := a.entryIconTint(e)
	var thumb ImageDsc
	if a.settingsBool("appearance", "showThumbnails", true) {
		thumb = a.thumbnails[e.Path]
	}
	item := FileRowItem{
		Name:        e.Name,
		Icon:        icon,
		IconColor:   color,
		TypeAsset:   asset,
		Typical:     typical,
		IconTint:    tint,
		IconTintOpa: tintOpa,
		Details:     a.detailsMode,
		Kind:        entryKind(e),
		Size:        a.entryDetail(e),
		Modified:    a.formatEntryDate(e.Modified),
		Selected:    selected,
		Starred:     e.Starred,
		Emoji:       e.Emoji,
		Badges:      entryBadges(e),
		Thumb:       thumb,
	}
	return item
}

func (a *App) renderRows() {
	ps := a.activePaneState()
	if ps == nil {
		a.fileTreeRows = nil
		a.fileRows = nil
		a.gridRows = nil
		return
	}
	a.renderPaneRows(ps)
	a.syncActiveWidgets()
	a.updateStatus()
}

func (a *App) renderPaneRows(ps *paneState) {
	if ps == nil || ps.pane == nil || ps.leaf == nil {
		return
	}
	t := ps.pane.activeTab()
	if t == nil {
		return
	}
	mode := t.ViewMode
	if mode == "" {
		mode = "list"
	}
	SetHidden(ps.leaf.Obj("list_header"), mode != "details")
	SetHidden(ps.leaf.Obj("file_list_scroll"), !(mode == "list" || mode == "details" || mode == "tree"))
	SetHidden(ps.leaf.Obj("file_grid_scroll"), mode != "grid")
	SetHidden(ps.leaf.Obj("columns_host"), mode != "columns")
	if btn := ps.leaf.Obj("view_mode_btn"); btn != nil {
		SetIconText(btn, iconGlyph(viewModeIconName(mode)))
	}
	a.clearPaneHits(ps.pane.ID)
	ps.files, ps.grid, ps.fileTree, ps.columns, ps.columnEntries = nil, nil, nil, nil, nil
	switch mode {
	case "grid":
		a.renderPaneGridRows(ps, t)
	case "columns":
		a.renderPaneColumns(ps, t)
	case "tree":
		a.renderPaneFileTree(ps, t)
	default:
		a.renderPaneListRows(ps, t)
	}
	a.requestMissingFolderSizes(ps.pane.ID, t, mode)
}

func (a *App) renderPaneListRows(ps *paneState, t *Tab) {
	parent := ps.leaf.Obj("file_list_scroll")
	if parent == nil {
		return
	}
	vis := a.visibleEntries(t)
	scale := a.tabIconScale(t)
	iconPx := scaledIconPx(20, scale)
	rowHeight := scaledRowHeight(28, scale)
	items := make([]FileRowItem, 0, len(vis))
	for _, e := range vis {
		items = append(items, a.fileRowFor(e, t.Selected[e.Path], scale))
	}
	ps.files = RenderFileRows(parent, items)
	cols := settingStringSlice(a.settings, "layout", "listColumns")
	if len(cols) == 0 {
		cols = []string{"size", "modified", "type"}
	}
	showSize := containsString(cols, "size")
	showMod := containsString(cols, "modified") && a.detailsMode
	showType := containsString(cols, "type") && a.detailsMode
	for i := 0; i < ps.files.Len(); i++ {
		root := ps.files.Root(i)
		key := objKey(root)
		a.rowHits[key] = rowHit{PaneID: ps.pane.ID, Index: i}
		a.rowLongHits[key] = rowHit{PaneID: ps.pane.ID, Index: i}
		SetObjHeight(root, rowHeight)
		if i < len(vis) && a.isCutPath(vis[i].Path) {
			SetObjOpa(root, 140)
		} else {
			SetObjOpa(root, 255)
		}
		for _, id := range []string{"file_row_type_img", "file_row_thumb"} {
			if img := ps.files.Field(i, id); img != nil {
				SetObjSize(img, iconPx, iconPx)
			}
		}
		if ic := ps.files.Field(i, "root_icon"); ic != nil {
			SetIconFont(ic, iconFontSize(iconPx))
		}
		if lbl := ps.files.Field(i, "file_row_size"); lbl != nil {
			SetHidden(lbl, !showSize)
		}
		if lbl := ps.files.Field(i, "file_row_mod"); lbl != nil {
			SetHidden(lbl, !showMod)
		}
		if lbl := ps.files.Field(i, "file_row_type"); lbl != nil {
			SetHidden(lbl, !showType)
		}
	}
}

func (a *App) renderPaneGridRows(ps *paneState, t *Tab) {
	parent := ps.leaf.Obj("file_grid_scroll")
	if parent == nil {
		return
	}
	vis := a.visibleEntries(t)
	scale := a.tabIconScale(t)
	iconPx := scaledIconPx(40, scale)
	assetPx := snappedAssetPx(iconPx)
	cardW := scaledGridCardWidth(scale)
	cardH := scaledGridCardHeight(scale)
	items := make([]GridItem, 0, len(vis))
	for _, e := range vis {
		a.requestThumbnailFor(e, iconPx)
		detail := a.entryDetail(e)
		icon, color, asset, typical := a.entryIconFields(e, assetPx)
		tint, tintOpa := a.entryIconTint(e)
		var thumb ImageDsc
		if a.settingsBool("appearance", "showThumbnails", true) {
			thumb = a.thumbnails[e.Path]
		}
		items = append(items, GridItem{
			Name:        e.Name,
			Icon:        icon,
			IconColor:   color,
			TypeAsset:   asset,
			Typical:     typical,
			IconTint:    tint,
			IconTintOpa: tintOpa,
			Detail:      detail,
			Selected:    t.Selected[e.Path],
			Starred:     e.Starred,
			Emoji:       e.Emoji,
			Thumb:       thumb,
		})
	}
	ps.grid = RenderGridItems(parent, items)
	for i := 0; i < ps.grid.Len(); i++ {
		root := ps.grid.Root(i)
		key := objKey(root)
		a.gridHits[key] = rowHit{PaneID: ps.pane.ID, Index: i}
		a.gridLongHits[key] = rowHit{PaneID: ps.pane.ID, Index: i}
		SetObjSize(root, cardW, cardH)
		if i < len(vis) && a.isCutPath(vis[i].Path) {
			SetObjOpa(root, 140)
		} else {
			SetObjOpa(root, 255)
		}
		for _, id := range []string{"grid_item_type_img", "grid_item_thumb"} {
			if img := ps.grid.Field(i, id); img != nil {
				SetObjSize(img, iconPx, iconPx)
			}
		}
		if ic := ps.grid.Field(i, "root_icon"); ic != nil {
			SetIconFont(ic, iconFontSize(iconPx))
		}
	}
}

func (a *App) renderPaneFileTree(ps *paneState, t *Tab) {
	parent := ps.leaf.Obj("file_list_scroll")
	if parent == nil {
		return
	}
	var flat []treeRowRef
	var add func(e Entry, depth int)
	add = func(e Entry, depth int) {
		if depth > 24 {
			return
		}
		flat = append(flat, treeRowRef{PaneID: ps.pane.ID, Entry: e, Depth: depth})
		if e.IsDir && a.fileTreeExpand[e.Path] {
			children, ok := a.treeCache[e.Path]
			if !ok {
				a.requestTree(e.Path)
				return
			}
			for _, ch := range children {
				if ch.IsHidden && !a.showHidden {
					continue
				}
				add(ch, depth+1)
			}
		}
	}
	for _, e := range a.visibleEntries(t) {
		add(e, 0)
	}
	items := make([]TreeRowItem, 0, len(flat))
	scale := a.tabIconScale(t)
	iconPx := scaledIconPx(18, scale)
	assetPx := snappedAssetPx(iconPx)
	rowHeight := scaledRowHeight(24, scale)
	for _, ref := range flat {
		e := ref.Entry
		arrow := ""
		icon, color, asset, typical := a.entryIconFields(e, assetPx)
		tint, tintOpa := a.entryIconTint(e)
		if e.IsDir {
			if a.fileTreeExpand[e.Path] {
				arrow = "▾"
			} else {
				arrow = "▸"
			}
		}
		items = append(items, TreeRowItem{
			Label:       e.Name,
			Icon:        icon,
			IconColor:   color,
			TypeAsset:   asset,
			Typical:     typical,
			IconTint:    tint,
			IconTintOpa: tintOpa,
			Arrow:       arrow,
			Detail:      a.entryDetail(e),
			Selected:    t.Selected[e.Path],
		})
	}
	ps.fileTree = RenderFileTreeRows(parent, items)
	for i := 0; i < ps.fileTree.Len() && i < len(flat); i++ {
		root := ps.fileTree.Root(i)
		key := objKey(root)
		a.treeRowHits[key] = rowHit{PaneID: ps.pane.ID, Index: i}
		a.treeRowData[key] = flat[i]
		if flat[i].Entry.IsDir {
			if tgl := ps.fileTree.Toggle(i); tgl != nil {
				a.treeToggleHits[objKey(tgl)] = treeToggleRef{PaneID: ps.pane.ID, Path: flat[i].Entry.Path}
			}
		}
		SetObjHeight(root, rowHeight)
		if a.isCutPath(flat[i].Entry.Path) {
			SetObjOpa(root, 140)
		} else {
			SetObjOpa(root, 255)
		}
		if img := ps.fileTree.Field(i, "tree_row_type_img"); img != nil {
			SetObjSize(img, iconPx, iconPx)
		}
		if ic := ps.fileTree.Field(i, "root_icon"); ic != nil {
			SetIconFont(ic, iconFontSize(iconPx))
		}
		SetPadLeft(root, 4+flat[i].Depth*16)
	}
}

func (a *App) renderPaneColumns(ps *paneState, t *Tab) {
	parent := ps.leaf.Obj("columns_host")
	if parent == nil {
		return
	}
	if t.Path == "" {
		ps.columns = RenderColumnPanels(parent, nil)
		ps.columnEntries = nil
		return
	}
	var chain []string
	if !isURLPath(t.Path) {
		clean := filepath.Clean(t.Path)
		if !isFilesystemRoot(clean) {
			parentDir := filepath.Dir(clean)
			if parentDir != "" && parentDir != clean {
				chain = append(chain, parentDir)
			}
		}
	}
	chain = append(chain, t.Path)
	panels := make([]ColumnPanelItem, 0, len(chain))
	for _, dir := range chain {
		i := strings.Index(dir, "://")
		var title string
		if i >= 0 {
			root := dir[:i]
			rest := strings.Trim(dir[i+3:], "/")
			if rest == "" {
				title = root
			} else {
				title = pathTitle(dir)
			}
		} else {
			title = localPathTitle(dir)
		}
		if title == "" || title == "." {
			title = dir
		}
		panels = append(panels, ColumnPanelItem{Title: title})
	}
	ps.columns = RenderColumnPanels(parent, panels)
	ps.columnEntries = make([]*ColumnEntries, 0, len(chain))
	scale := a.tabIconScale(t)
	iconPx := scaledIconPx(18, scale)
	assetPx := snappedAssetPx(iconPx)
	rowHeight := scaledRowHeight(24, scale)
	for j, dir := range chain {
		var entries []Entry
		if dir == t.Path {
			entries = a.visibleEntries(t)
		} else {
			cached, ok := a.treeCache[dir]
			if !ok {
				a.requestTree(dir)
			}
			entries = cached
		}
		items := make([]ColumnEntryItem, 0, len(entries))
		for _, e := range entries {
			sel := false
			if dir == t.Path {
				sel = t.Selected[e.Path]
			} else if e.Path == chain[minInt(j+1, len(chain)-1)] {
				sel = true
			}
			icon, color, asset, typical := a.entryIconFields(e, assetPx)
			tint, tintOpa := a.entryIconTint(e)
			items = append(items, ColumnEntryItem{Label: e.Name, Icon: icon, IconColor: color, TypeAsset: asset, Typical: typical, IconTint: tint, IconTintOpa: tintOpa, Detail: a.entryDetail(e), Selected: sel})
		}
		listParent := ps.columns.List(j)
		rowSet := RenderColumnEntries(listParent, items)
		ps.columnEntries = append(ps.columnEntries, rowSet)
		for i := 0; i < rowSet.Len() && i < len(entries); i++ {
			e := entries[i]
			root := rowSet.Root(i)
			a.columnHits[objKey(root)] = columnHit{PaneID: ps.pane.ID, Path: e.Path, IsDir: e.IsDir, Dir: dir}
			SetObjHeight(root, rowHeight)
			if a.isCutPath(e.Path) {
				SetObjOpa(root, 140)
			} else {
				SetObjOpa(root, 255)
			}
			if img := rowSet.Field(i, "column_entry_type_img"); img != nil {
				SetObjSize(img, iconPx, iconPx)
			}
			if ic := rowSet.Field(i, "root_icon"); ic != nil {
				SetIconFont(ic, iconFontSize(iconPx))
			}
		}
	}
}

func (a *App) renderPaneStatus(ps *paneState, toast bool) {
	if ps == nil || ps.pane == nil || ps.leaf == nil {
		return
	}
	t := ps.pane.activeTab()
	if t == nil {
		return
	}
	set := func(id, text string) {
		if o := ps.leaf.Obj(id); o != nil {
			SetLabelText(o, text)
		}
	}
	set("st_path", t.Path)
	vis := len(a.visibleEntries(t))
	total := len(t.Entries)
	info := fmt.Sprintf("%d %s, %d %s", t.DirCount, plural(t.DirCount, "folder", "folders"), t.FileCount, plural(t.FileCount, "file", "files"))
	if a.showHidden && a.showSystem {
		info += " · system"
	}
	if toast && a.toastMsg != "" && time.Now().Before(a.toastUntil) {
		info = a.toastMsg
	}
	set("st_info", info)
	selected := 0
	for _, e := range t.Entries {
		if t.Selected[e.Path] {
			selected++
		}
	}
	set("st_sel", fmt.Sprintf("%d selected", selected))
	if fc := ps.leaf.Obj("filter_count"); fc != nil {
		SetLabelText(fc, fmt.Sprintf("%d/%d", vis, total))
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (a *App) renderSidebar() {
	a.sidebarHits = make(map[uintptr]func())
	a.sidebarLongHits = make(map[uintptr]sidebarLongHit)
	a.treeHits = make(map[uintptr]func())
	a.sidebarDropTargets = make(map[uintptr]dropTarget)
	a.treeDropTargets = make(map[uintptr]dropTarget)
	current := a.currentDir()

	// Section chevrons.
	for lbl, subj := range map[string]string{
		"sb_places_arrow": "places_expanded", "sb_bookmarks_arrow": "bookmarks_expanded",
		"sb_folders_arrow": "folders_expanded", "sb_drives_arrow": "drives_expanded",
	} {
		if a.sections[strings.TrimSuffix(subj, "_expanded")] {
			a.setText(lbl, "▾")
		} else {
			a.setText(lbl, "▸")
		}
	}

	// Places
	places := a.places
	if len(places) == 0 {
		places = []Place{
			{Key: "home", Label: "Home", Path: a.home, Icon: "home"},
			{Key: "desktop", Label: "Desktop", Path: filepath.Join(a.home, "Desktop"), Icon: "monitor"},
			{Key: "documents", Label: "Documents", Path: filepath.Join(a.home, "Documents"), Icon: "file_text"},
			{Key: "downloads", Label: "Downloads", Path: filepath.Join(a.home, "Downloads"), Icon: "download"},
			{Key: "starred", Label: "Starred", Path: "starred://", Icon: "star"},
			{Key: "recent", Label: "Recent", Path: "recent://", Icon: "clock"},
			{Key: "trash", Label: "Trash", Path: "trash://", Icon: "trash"},
		}
	}
	placeItems := make([]SidebarItem, 0, len(places))
	for _, p := range places {
		icon := p.Icon
		if p.Key != "" {
			icon = iconForPlace(p.Key)
		} else if icon == "" {
			icon = "folder"
		}
		label := p.Label
		if label == "" {
			label = p.Key
		}
		placeItems = append(placeItems, SidebarItem{Label: label, Icon: icon, Active: p.Path != "" && p.Path == current})
	}
	if parent := a.w("sb_places_list"); parent != nil {
		rows := RenderSidebarItems(parent, placeItems)
		for i := 0; i < rows.Len() && i < len(places); i++ {
			path := places[i].Path
			key := objKey(rows.Root(i))
			a.sidebarHits[key] = func() { a.navigateTo(path, true) }
			if strings.HasPrefix(path, "trash://") {
				a.sidebarDropTargets[key] = dropTarget{Kind: dropTrash, Path: path}
			} else if path != "" && !isURLPath(path) {
				a.sidebarDropTargets[key] = dropTarget{Kind: dropPlace, Path: path}
			}
		}
	}

	// Bookmarks
	if parent := a.w("sb_bookmarks_list"); parent != nil {
		items := make([]SidebarItem, 0, len(a.bookmarks))
		for _, b := range a.bookmarks {
			items = append(items, SidebarItem{Label: b.Label, Icon: "folder", Active: b.Path == current})
		}
		rows := RenderSidebarItems(parent, items)
		for i := 0; i < rows.Len() && i < len(a.bookmarks); i++ {
			b := a.bookmarks[i]
			path := b.Path
			key := objKey(rows.Root(i))
			a.sidebarHits[key] = func() { a.navigateTo(path, true) }
			a.sidebarLongHits[key] = sidebarLongHit{Kind: "bookmark", Path: path, Label: b.Label}
			if path != "" && !isURLPath(path) {
				a.sidebarDropTargets[key] = dropTarget{Kind: dropBookmark, Path: path}
			}
		}
	}

	// Folder tree
	if parent := a.w("sb_folders_list"); parent != nil {
		var items []SidebarItem
		var actions []func()
		addTree := func(e Entry, depth int) {
			icon := "folder"
			if depth > 0 {
				icon = "folder_open"
			}
			label := e.Name
			if depth == 0 && e.Path == a.home {
				label = "Home"
				icon = "home"
			}
			items = append(items, SidebarItem{Label: label, Icon: icon, Active: e.Path == current})
			p := e.Path
			actions = append(actions, func() {
				a.requestTree(p)
				a.navigateTo(p, true)
			})
		}
		addTree(Entry{Name: "Home", Path: a.home, IsDir: true}, 0)
		if a.treeExpand[a.home] {
			for _, e := range a.treeCache[a.home] {
				if !e.IsDir {
					continue
				}
				if e.IsHidden && !a.showHidden {
					continue
				}
				addTree(e, 1)
			}
		}
		rows := RenderTreeItems(parent, items)
		for i := 0; i < rows.Len() && i < len(actions); i++ {
			key := objKey(rows.Root(i))
			a.treeHits[key] = actions[i]
		}
		if len(items) > 0 && rows.Len() > 0 && a.home != "" {
			a.treeDropTargets[objKey(rows.Root(0))] = dropTarget{Kind: dropPlace, Path: a.home}
		}
		if a.treeExpand[a.home] {
			idx := 1
			for _, e := range a.treeCache[a.home] {
				if !e.IsDir || (e.IsHidden && !a.showHidden) {
					continue
				}
				if idx < rows.Len() {
					a.treeDropTargets[objKey(rows.Root(idx))] = dropTarget{Kind: dropFolder, Path: e.Path}
				}
				idx++
			}
		}
	}

	// Drives (mounted + mountable)
	if parent := a.w("sb_drives_list"); parent != nil {
		var items []SidebarItem
		var actions []func()
		var longs []func(Obj)
		for _, d := range a.drives {
			label := d.Name
			if label == "" {
				label = d.Path
			}
			items = append(items, SidebarItem{Label: label, Icon: "hard_drive", Active: d.Path == current})
			path := d.Path
			actions = append(actions, func() { a.navigateTo(path, true) })
			drive := d
			longs = append(longs, func(anchor Obj) {
				dir := drive.Path
				a.openMenuBelow(anchor,
					[]ActionRowItem{{Label: "Unmount"}, {Label: "Eject"}},
					[]func(){
						func() { a.sendAction("system.unmount", map[string]any{"path": dir}) },
						func() { a.sendAction("system.eject", map[string]any{"path": dir}) },
					})
			})
		}
		for _, d := range a.mountable {
			label := d.Name
			if label == "" {
				label = d.Path
			}
			items = append(items, SidebarItem{Label: label, Icon: "hard_drive"})
			path := d.Path
			actions = append(actions, func() {
				a.sendAction("system.mount", map[string]any{"device": path, "path": path})
			})
			longs = append(longs, func(anchor Obj) {
				dev := path
				a.openMenuBelow(anchor,
					[]ActionRowItem{{Label: "Mount"}},
					[]func(){func() { a.sendAction("system.mount", map[string]any{"device": dev, "path": dev}) }})
			})
		}
		rows := RenderSidebarItems(parent, items)
		for i := 0; i < rows.Len() && i < len(actions); i++ {
			key := objKey(rows.Root(i))
			a.sidebarHits[key] = actions[i]
			if i < len(longs) {
				a.sidebarLongHits[key] = sidebarLongHit{Kind: "drive-menu", Action: longs[i]}
			}
			if i < len(a.drives) && a.drives[i].Path != "" && !isURLPath(a.drives[i].Path) {
				a.sidebarDropTargets[key] = dropTarget{Kind: dropDrive, Path: a.drives[i].Path}
			}
		}
	}
}

func (a *App) requestTree(path string) {
	if a.bridge == nil || path == "" || strings.Contains(path, "://") {
		return
	}
	a.bridge.Request("ui.tree_list", map[string]any{"path": path, "opts": map[string]any{"showHidden": a.showHidden}})
}

func (a *App) renderActionRows(owner string, parent Obj, items []ActionRowItem, actions []func()) *ActionRows {
	if parent == nil {
		return nil
	}
	hits := make(map[uintptr]func())
	rows := RenderActionRows(parent, items)
	for i := 0; i < rows.Len() && i < len(actions); i++ {
		hits[objKey(rows.Root(i))] = actions[i]
	}
	a.dynOwners[owner] = hits
	return rows
}

func (a *App) renderSearchResults() {
	parent := a.w("search_results")
	if parent == nil {
		return
	}
	items := make([]ActionRowItem, 0, len(a.searchHits))
	actions := make([]func(), 0, len(a.searchHits))
	for _, e := range a.searchHits {
		label := e.Name
		detail := filepath.Dir(e.Path)
		if e.Emoji != "" {
			label = e.Emoji + " " + label
		}
		items = append(items, ActionRowItem{Label: label, Detail: detail})
		hit := e
		actions = append(actions, func() {
			if hit.IsDir {
				a.navigateTo(hit.Path, true)
			} else {
				a.pendingSelect = hit.Path
				a.navigateTo(filepath.Dir(hit.Path), true)
			}
		})
	}
	a.renderActionRows("search", parent, items, actions)
}

func (a *App) renderFinderResults() {
	parent := a.w("finder_results")
	if parent == nil {
		return
	}
	items := make([]ActionRowItem, 0, len(a.finderHits))
	actions := make([]func(), 0, len(a.finderHits))
	for _, p := range a.finderHits {
		items = append(items, ActionRowItem{Label: filepath.Base(p), Detail: filepath.Dir(p)})
		path := p
		actions = append(actions, func() {
			a.pendingSelect = path
			a.navigateTo(filepath.Dir(path), true)
		})
	}
	a.renderActionRows("finder", parent, items, actions)
}

func (a *App) renderTransfers() {
	if parent := a.w("tr_jobs_list"); parent != nil {
		items := make([]ActionRowItem, 0, len(a.transferOrder))
		actions := make([]func(), 0, len(a.transferOrder))
		for _, id := range a.transferOrder {
			job := a.transfers[id]
			if job == nil {
				continue
			}
			label := fmt.Sprintf("#%s %s", id, asString(job["state"], "running"))
			detail := asString(job["name"], "")
			items = append(items, ActionRowItem{Label: label, Detail: detail})
			jobID := id
			actions = append(actions, func() { a.selectedXfer = jobID })
		}
		a.renderActionRows("transfers", parent, items, actions)
	}
	if parent := a.w("tr_failures_list"); parent != nil {
		items := make([]ActionRowItem, 0, len(a.failures))
		actions := make([]func(), 0, len(a.failures))
		for _, line := range a.failures {
			items = append(items, ActionRowItem{Label: line})
			actions = append(actions, func() {})
		}
		a.renderActionRows("failures", parent, items, actions)
	}
	SetSubjectBool("has_failures", len(a.failures) > 0)
}

func (a *App) renderTerminal() {
	if o := a.w("term_text"); o != nil {
		SetLabelText(o, a.terminalMarkup)
		if v := a.w("terminal_view"); v != nil {
			ScrollToBottom(v)
		}
	}
}
