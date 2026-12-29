package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type dropTargetKind int

const (
	dropNone dropTargetKind = iota
	dropFolder
	dropPaneBg
	dropPlace
	dropBookmark
	dropDrive
	dropBreadcrumb
	dropTab
	dropTrash
)

type dropTarget struct {
	Kind     dropTargetKind
	Obj      Obj
	PaneID   string
	TabIndex int
	Path     string
}

type splitHandleRef struct {
	Obj  Obj
	Node *PaneLayout
}

type dndState struct {
	Mode          string // "" | "armed_row" | "armed_marquee" | "item_drag" | "marquee" | "split_resize"
	StartX        int
	StartY        int
	CurX          int
	CurY          int
	SrcPaneID     string
	SrcPath       string
	SrcViewMode   string
	DragPaths     []string
	Additive      bool
	BaseSelection map[string]bool
	HighlightObj  Obj
	HoverFolder   string
	HoverPaneID   string
	HoverTabIdx   int
	HoverSince    time.Time
	HoverOpened   bool
	LastScrollAt  time.Time
	SplitNode     *PaneLayout
	SplitStartPos int
	SplitStartRat float64
	SplitSpanPx   int
}

func (d *dndState) isActive() bool {
	return d.Mode == "item_drag" || d.Mode == "marquee" || d.Mode == "split_resize"
}

const (
	dndThresholdPx   = 6.0
	dndHoverOpenWait = 700 * time.Millisecond
	dndHoverTabWait  = 600 * time.Millisecond
)

func pathsEqual(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func isDescendantOrSelf(dest, src string) bool {
	if dest == "" || src == "" || isURLPath(dest) || isURLPath(src) {
		return false
	}
	d := filepath.Clean(dest)
	s := filepath.Clean(src)
	if pathsEqual(d, s) || s == string(filepath.Separator) {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(s, sep) {
		s += sep
	}
	if runtime.GOOS == "windows" {
		return strings.HasPrefix(strings.ToLower(d), strings.ToLower(s))
	}
	return strings.HasPrefix(d, s)
}

func dragOpKind(mods int, target *dropTarget, external bool) string {
	if target != nil && target.Kind == dropTrash {
		return "trash"
	}
	if mods&modCtrl != 0 {
		return "copy"
	}
	if mods&modShift != 0 {
		return "symlink"
	}
	if external {
		return "copy"
	}
	return "move"
}

func dragBadgeText(kind string) string {
	switch kind {
	case "trash":
		return "Trash"
	case "copy":
		return "Copy"
	case "symlink":
		return "Link"
	default:
		return "Move"
	}
}

func (a *App) ensureDragGhostOverlay() *Overlay {
	if a.dragGhostOverlay != nil {
		return a.dragGhostOverlay
	}
	o := OpenOverlay("drag_ghost")
	if o == nil {
		return nil
	}
	for _, id := range []string{"root", "drag_ghost_panel", "drag_ghost_badge", "drag_ghost_label"} {
		if obj := o.Obj(id); obj != nil {
			SetClickable(obj, false)
			SetScrollable(obj, false)
		}
	}
	if panel := o.Obj("drag_ghost_panel"); panel != nil {
		SetHidden(panel, true)
	}
	a.dragGhostOverlay = o
	return o
}

func (a *App) ensureMarqueeOverlay() *Overlay {
	if a.marqueeOverlay != nil {
		return a.marqueeOverlay
	}
	o := OpenOverlay("marquee_box")
	if o == nil {
		return nil
	}
	for _, id := range []string{"root", "marquee_rect"} {
		if obj := o.Obj(id); obj != nil {
			SetClickable(obj, false)
			SetScrollable(obj, false)
		}
	}
	if rect := o.Obj("marquee_rect"); rect != nil {
		SetHidden(rect, true)
	}
	a.marqueeOverlay = o
	return o
}

func (a *App) clearDropHighlight() {
	if a.dnd.HighlightObj != nil {
		RemoveStyleClass(a.dnd.HighlightObj, "drop_target")
		a.dnd.HighlightObj = nil
	}
}

func (a *App) setDropHighlight(obj Obj) {
	if obj == a.dnd.HighlightObj {
		return
	}
	a.clearDropHighlight()
	if obj != nil {
		ApplyStyleClass(obj, "drop_target")
		a.dnd.HighlightObj = obj
	}
}

func (a *App) hideDragVisuals() {
	a.clearDropHighlight()
	if a.dragGhostOverlay != nil {
		if panel := a.dragGhostOverlay.Obj("drag_ghost_panel"); panel != nil {
			SetHidden(panel, true)
		}
	}
	if a.marqueeOverlay != nil {
		if rect := a.marqueeOverlay.Obj("marquee_rect"); rect != nil {
			SetHidden(rect, true)
		}
	}
}

func (a *App) updateDragGhost(mods int, target *dropTarget) {
	o := a.ensureDragGhostOverlay()
	if o == nil {
		return
	}
	panel := o.Obj("drag_ghost_panel")
	badge := o.Obj("drag_ghost_badge")
	label := o.Obj("drag_ghost_label")
	if panel == nil {
		return
	}
	kind := dragOpKind(mods, target, false)
	if badge != nil {
		SetLabelText(badge, dragBadgeText(kind))
	}
	if label != nil {
		text := ""
		if len(a.dnd.DragPaths) == 1 {
			text = filepath.Base(a.dnd.DragPaths[0])
		} else {
			text = fmt.Sprintf("%d items", len(a.dnd.DragPaths))
		}
		if target != nil && target.Kind != dropPaneBg && target.Path != "" {
			dst := filepath.Base(target.Path)
			if target.Kind == dropTrash {
				dst = "Trash"
			}
			if dst != "" {
				text += "  →  " + dst
			}
		}
		SetLabelText(label, text)
	}
	SetHidden(panel, false)
	UpdateLayout(panel)
	if root := o.Obj("root"); root != nil {
		MoveObjToIndex(root, -1)
	}
	sw, sh := a.screenSize()
	_, _, pw, ph := ObjCoords(panel)
	if pw <= 0 {
		pw = 120
	}
	if ph <= 0 {
		ph = 26
	}
	gx := clampInt(a.dnd.CurX+14, 4, maxInt(4, sw-pw-4))
	gy := clampInt(a.dnd.CurY+14, 4, maxInt(4, sh-ph-4))
	MoveObj(panel, gx, gy)
}

func (a *App) updateMarqueeVisual() {
	o := a.ensureMarqueeOverlay()
	if o == nil {
		return
	}
	rect := o.Obj("marquee_rect")
	if rect == nil {
		return
	}
	x1 := minInt(a.dnd.StartX, a.dnd.CurX)
	y1 := minInt(a.dnd.StartY, a.dnd.CurY)
	x2 := maxInt(a.dnd.StartX, a.dnd.CurX)
	y2 := maxInt(a.dnd.StartY, a.dnd.CurY)
	SetHidden(rect, false)
	if root := o.Obj("root"); root != nil {
		MoveObjToIndex(root, -1)
	}
	MoveObj(rect, x1, y1)
	SetObjSize(rect, maxInt(1, x2-x1), maxInt(1, y2-y1))
}

func (a *App) cancelDnD(restoreSelection bool) {
	wasMarquee := a.dnd.Mode == "marquee"
	wasActive := a.dnd.isActive()
	paneID := a.dnd.SrcPaneID
	baseSel := a.dnd.BaseSelection
	a.hideDragVisuals()
	a.dnd = dndState{}
	if wasActive {
		SetPointerCapture(false)
	}
	if wasMarquee && restoreSelection && paneID != "" {
		if ps := a.paneUI[paneID]; ps != nil && ps.pane != nil {
			if t := ps.pane.activeTab(); t != nil {
				t.Selected = copyBoolMap(baseSel)
				a.updateRowSelection()
				a.updateStatus()
				a.updatePreviewSelection()
			}
		}
	}
}

func copyBoolMap(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		if v {
			out[k] = true
		}
	}
	return out
}

func (a *App) rowRefFromTarget(target Obj) (paneID, path, viewMode string, isDir bool, ok bool) {
	for t := target; t != nil; t = ParentObj(t) {
		key := objKey(t)
		if hit, found := a.rowHits[key]; found {
			if ps := a.paneUI[hit.PaneID]; ps != nil && ps.pane != nil {
				if tab := ps.pane.activeTab(); tab != nil {
					vis := a.visibleEntries(tab)
					if hit.Index >= 0 && hit.Index < len(vis) {
						e := vis[hit.Index]
						return hit.PaneID, e.Path, tab.ViewMode, e.IsDir, true
					}
				}
			}
		}
		if hit, found := a.gridHits[key]; found {
			if ps := a.paneUI[hit.PaneID]; ps != nil && ps.pane != nil {
				if tab := ps.pane.activeTab(); tab != nil {
					vis := a.visibleEntries(tab)
					if hit.Index >= 0 && hit.Index < len(vis) {
						e := vis[hit.Index]
						return hit.PaneID, e.Path, "grid", e.IsDir, true
					}
				}
			}
		}
		if ref, found := a.treeRowData[key]; found {
			return ref.PaneID, ref.Entry.Path, "tree", ref.Entry.IsDir, true
		}
		if hit, found := a.columnHits[key]; found {
			return hit.PaneID, hit.Path, "columns", hit.IsDir, true
		}
	}
	return "", "", "", false, false
}

func (a *App) paneScrollViewAt(target Obj) (paneID, viewMode string, scroll Obj, ok bool) {
	for t := target; t != nil; t = ParentObj(t) {
		for id, ps := range a.paneUI {
			if ps == nil || ps.leaf == nil {
				continue
			}
			if list := ps.leaf.Obj("file_list_scroll"); list != nil && t == list {
				mode := "list"
				if tab := ps.pane.activeTab(); tab != nil {
					mode = tab.ViewMode
				}
				return id, mode, list, true
			}
			if grid := ps.leaf.Obj("file_grid_scroll"); grid != nil && t == grid {
				return id, "grid", grid, true
			}
			if cols := ps.leaf.Obj("columns_host"); cols != nil && t == cols {
				return id, "columns", cols, true
			}
		}
	}
	return "", "", nil, false
}

func (a *App) splitHandleAt(x, y int) (splitHandleRef, bool) {
	for _, h := range a.splitHandles {
		if h.Obj == nil || h.Node == nil || IsHidden(h.Obj) {
			continue
		}
		hx, hy, hw, hh := ObjCoords(h.Obj)
		if hw <= 0 || hh <= 0 {
			continue
		}
		verticalBar := hh >= hw
		pad := 3
		x1, x2 := hx, hx+hw
		y1, y2 := hy, hy+hh
		if verticalBar {
			x1 -= pad
			x2 += pad
		} else {
			y1 -= pad
			y2 += pad
		}
		if x >= x1 && x <= x2 && y >= y1 && y <= y2 {
			return h, true
		}
	}
	return splitHandleRef{}, false
}

func (a *App) dndDropTargetAt(x, y int) *dropTarget {
	root := a.ex.Root()
	if root == nil {
		return nil
	}
	target := HitTest(root, x, y)
	if target == nil {
		return nil
	}
	for t := target; t != nil; t = ParentObj(t) {
		key := objKey(t)
		if dt, ok := a.sidebarDropTargets[key]; ok {
			cp := dt
			cp.Obj = t
			return &cp
		}
		if dt, ok := a.treeDropTargets[key]; ok {
			cp := dt
			cp.Obj = t
			return &cp
		}
		if hit, ok := a.crumbHits[key]; ok && !isURLPath(hit.Target) {
			return &dropTarget{Kind: dropBreadcrumb, Obj: t, PaneID: hit.PaneID, Path: hit.Target}
		}
		if hit, ok := a.tabHits[key]; ok {
			if ps := a.paneUI[hit.PaneID]; ps != nil && ps.pane != nil && hit.Index >= 0 && hit.Index < len(ps.pane.Tabs) {
				p := ps.pane.Tabs[hit.Index].Path
				if !isURLPath(p) {
					return &dropTarget{Kind: dropTab, Obj: t, PaneID: hit.PaneID, TabIndex: hit.Index, Path: p}
				}
			}
		}
		if hit, ok := a.rowHits[key]; ok {
			if ps := a.paneUI[hit.PaneID]; ps != nil && ps.pane != nil {
				if tab := ps.pane.activeTab(); tab != nil {
					vis := a.visibleEntries(tab)
					if hit.Index >= 0 && hit.Index < len(vis) && vis[hit.Index].IsDir {
						return &dropTarget{Kind: dropFolder, Obj: t, PaneID: hit.PaneID, Path: vis[hit.Index].Path}
					}
				}
			}
		}
		if hit, ok := a.gridHits[key]; ok {
			if ps := a.paneUI[hit.PaneID]; ps != nil && ps.pane != nil {
				if tab := ps.pane.activeTab(); tab != nil {
					vis := a.visibleEntries(tab)
					if hit.Index >= 0 && hit.Index < len(vis) && vis[hit.Index].IsDir {
						return &dropTarget{Kind: dropFolder, Obj: t, PaneID: hit.PaneID, Path: vis[hit.Index].Path}
					}
				}
			}
		}
		if ref, ok := a.treeRowData[key]; ok && ref.Entry.IsDir {
			return &dropTarget{Kind: dropFolder, Obj: t, PaneID: ref.PaneID, Path: ref.Entry.Path}
		}
		if hit, ok := a.columnHits[key]; ok && hit.IsDir {
			return &dropTarget{Kind: dropFolder, Obj: t, PaneID: hit.PaneID, Path: hit.Path}
		}
	}
	if pid, _, scroll, ok := a.paneScrollViewAt(target); ok {
		if ps := a.paneUI[pid]; ps != nil && ps.pane != nil {
			if tab := ps.pane.activeTab(); tab != nil && !isURLPath(tab.Path) {
				return &dropTarget{Kind: dropPaneBg, Obj: scroll, PaneID: pid, Path: tab.Path}
			}
		}
	}
	return nil
}

func (a *App) performDrop(srcs []string, target dropTarget, mods int, external bool) {
	if len(srcs) == 0 {
		return
	}
	if target.Kind == dropTrash {
		a.sendAction("fs.trash", map[string]any{"paths": toAnyStrings(srcs)})
		a.toast(fmt.Sprintf("Moved %d item(s) to Trash", len(srcs)))
		return
	}
	dest := target.Path
	if dest == "" || isURLPath(dest) {
		return
	}
	kind := dragOpKind(mods, &target, external)
	var valid []string
	for _, s := range srcs {
		if s == "" || isURLPath(s) {
			continue
		}
		if isDescendantOrSelf(dest, s) {
			continue
		}
		if kind == "move" && pathsEqual(filepath.Dir(s), dest) {
			continue
		}
		valid = append(valid, s)
	}
	if len(valid) == 0 {
		return
	}
	if kind == "symlink" {
		for _, s := range valid {
			name := filepath.Base(s)
			if pathsEqual(filepath.Dir(s), dest) {
				name += " (link)"
			}
			a.sendAction("fs.mutate", map[string]any{
				"kind":   "symlink",
				"path":   filepath.Join(dest, name),
				"target": s,
			})
		}
		a.toast(fmt.Sprintf("Created %d link(s)", len(valid)))
		return
	}
	policy := "ask"
	if a.settings != nil {
		policy = settingString(a.settings, "files", "conflictPolicy", "ask")
	}
	if kind == "copy" && pathsEqual(filepath.Dir(valid[0]), dest) {
		policy = "keep_both"
	}
	a.sendAction("transfer.start", map[string]any{
		"srcs":            toAnyStrings(valid),
		"dest_dir":        dest,
		"kind":            kind,
		"conflict_policy": policy,
	})
	if kind == "move" {
		a.recordMoveUndo(valid, dest)
	}
	verb := "Moving"
	if kind == "copy" {
		verb = "Copying"
	}
	a.toast(fmt.Sprintf("%s %d item(s) to %s", verb, len(valid), filepath.Base(dest)))
}

func (a *App) updateMarqueeSelection(mods int) {
	ps := a.paneUI[a.dnd.SrcPaneID]
	if ps == nil || ps.pane == nil || ps.leaf == nil {
		return
	}
	t := ps.pane.activeTab()
	if t == nil {
		return
	}
	var scroll Obj
	switch a.dnd.SrcViewMode {
	case "grid":
		scroll = ps.leaf.Obj("file_grid_scroll")
	default:
		scroll = ps.leaf.Obj("file_list_scroll")
	}
	if scroll == nil {
		return
	}
	vx, vy, vw, vh := ObjCoords(scroll)
	bx1 := minInt(a.dnd.StartX, a.dnd.CurX)
	by1 := minInt(a.dnd.StartY, a.dnd.CurY)
	bx2 := maxInt(a.dnd.StartX, a.dnd.CurX)
	by2 := maxInt(a.dnd.StartY, a.dnd.CurY)
	additive := a.dnd.Additive || mods&(modCtrl|modShift) != 0
	next := map[string]bool{}
	if additive {
		next = copyBoolMap(a.dnd.BaseSelection)
	}
	checkBox := func(row Obj, path string) {
		if row == nil || path == "" || IsHidden(row) {
			return
		}
		rx, ry, rw, rh := ObjCoords(row)
		rx1 := maxInt(rx, vx)
		ry1 := maxInt(ry, vy)
		rx2 := minInt(rx+rw, vx+vw)
		ry2 := minInt(ry+rh, vy+vh)
		if rx2 < rx1 || ry2 < ry1 {
			return
		}
		if !(rx2 < bx1 || rx1 > bx2 || ry2 < by1 || ry1 > by2) {
			next[path] = true
		}
	}
	switch a.dnd.SrcViewMode {
	case "grid":
		vis := a.visibleEntries(t)
		if ps.grid != nil {
			for i := 0; i < ps.grid.Len() && i < len(vis); i++ {
				checkBox(ps.grid.Root(i), vis[i].Path)
			}
		}
	case "tree":
		if ps.fileTree != nil {
			for i := 0; i < ps.fileTree.Len(); i++ {
				row := ps.fileTree.Root(i)
				if ref, ok := a.treeRowData[objKey(row)]; ok {
					checkBox(row, ref.Entry.Path)
				}
			}
		}
	default:
		vis := a.visibleEntries(t)
		if ps.files != nil {
			for i := 0; i < ps.files.Len() && i < len(vis); i++ {
				checkBox(ps.files.Root(i), vis[i].Path)
			}
		}
	}
	if !boolMapsEqual(t.Selected, next) {
		t.Selected = next
		a.updateRowSelection()
		a.updateStatus()
		a.updatePreviewSelection()
	}
}

func boolMapsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (a *App) tickDnDTimer() {
	now := time.Now()
	switch a.dnd.Mode {
	case "item_drag":
		if a.settingsBool("files", "openFolderOnDndHover", true) && a.dnd.HoverFolder != "" && !a.dnd.HoverOpened {
			if now.Sub(a.dnd.HoverSince) >= dndHoverOpenWait {
				a.dnd.HoverOpened = true
				target := a.dndDropTargetAt(a.dnd.CurX, a.dnd.CurY)
				if target != nil && target.Kind == dropFolder && target.Path == a.dnd.HoverFolder {
					a.focusPane(target.PaneID)
					a.navigateTo(target.Path, true)
				}
			}
		}
		if a.dnd.HoverPaneID != "" && a.dnd.HoverTabIdx >= 0 {
			if now.Sub(a.dnd.HoverSince) >= dndHoverTabWait {
				pid := a.dnd.HoverPaneID
				idx := a.dnd.HoverTabIdx
				a.dnd.HoverPaneID = ""
				a.dnd.HoverTabIdx = -1
				a.focusPane(pid)
				a.selectTabIndex(idx)
			}
		}
	case "marquee":
		if now.Sub(a.dnd.LastScrollAt) < 40*time.Millisecond {
			return
		}
		ps := a.paneUI[a.dnd.SrcPaneID]
		if ps == nil || ps.leaf == nil {
			return
		}
		scroll := ps.leaf.Obj("file_list_scroll")
		if a.dnd.SrcViewMode == "grid" {
			scroll = ps.leaf.Obj("file_grid_scroll")
		}
		if scroll == nil {
			return
		}
		_, sy, _, sh := ObjCoords(scroll)
		const edge = 24
		dy := 0
		if a.dnd.CurY < sy+edge {
			dy = clampInt((sy+edge-a.dnd.CurY)*2, 6, 36)
		} else if a.dnd.CurY > sy+sh-edge {
			dy = -clampInt((a.dnd.CurY-(sy+sh-edge))*2, 6, 36)
		}
		if dy != 0 {
			ScrollBy(scroll, 0, dy)
			a.dnd.LastScrollAt = now
			a.updateMarqueeSelection(CurrentMods())
		}
	}
}

func (a *App) tryStartSplitResize(x, y int) bool {
	h, ok := a.splitHandleAt(x, y)
	if !ok {
		return false
	}
	parent := ParentObj(h.Obj)
	_, _, pw, ph := ObjCoords(parent)
	span := pw
	startPos := x
	if h.Node.Orientation == "vertical" {
		span = ph
		startPos = y
	}
	if span < 100 {
		span = 100
	}
	ratio := h.Node.Ratio
	if ratio < 0.15 || ratio > 0.85 {
		ratio = 0.5
	}
	a.hideTooltip()
	a.dnd = dndState{
		Mode:          "split_resize",
		StartX:        x,
		StartY:        y,
		CurX:          x,
		CurY:          y,
		SplitNode:     h.Node,
		SplitStartPos: startPos,
		SplitStartRat: ratio,
		SplitSpanPx:   span,
	}
	ResetPointerIndev()
	SetPointerCapture(true)
	return true
}

func (a *App) tryArmContentDrag(target Obj, x, y, mods int) {
	if pid, path, mode, _, ok := a.rowRefFromTarget(target); ok {
		a.dnd = dndState{
			Mode:        "armed_row",
			StartX:      x,
			StartY:      y,
			CurX:        x,
			CurY:        y,
			SrcPaneID:   pid,
			SrcPath:     path,
			SrcViewMode: mode,
		}
		return
	}
	if pid, mode, scroll, ok := a.paneScrollViewAt(target); ok && mode != "columns" {
		sx, _, sw, _ := ObjCoords(scroll)
		// Leave the rightmost 12px for scrollbar dragging.
		if sw > 24 && x > sx+sw-12 {
			return
		}
		var base map[string]bool
		if ps := a.paneUI[pid]; ps != nil && ps.pane != nil {
			if t := ps.pane.activeTab(); t != nil {
				base = copyBoolMap(t.Selected)
			}
		}
		a.dnd = dndState{
			Mode:          "armed_marquee",
			StartX:        x,
			StartY:        y,
			CurX:          x,
			CurY:          y,
			SrcPaneID:     pid,
			SrcViewMode:   mode,
			Additive:      mods&(modCtrl|modShift) != 0,
			BaseSelection: base,
		}
	}
}

func (a *App) handleDnDMouseMove(x, y, mods int) bool {
	if a.dnd.Mode == "" {
		return false
	}
	a.dnd.CurX = x
	a.dnd.CurY = y
	switch a.dnd.Mode {
	case "split_resize":
		if a.dnd.SplitNode == nil {
			a.cancelDnD(false)
			return false
		}
		curPos := x
		if a.dnd.SplitNode.Orientation == "vertical" {
			curPos = y
		}
		delta := float64(curPos-a.dnd.SplitStartPos) / float64(a.dnd.SplitSpanPx)
		next := a.dnd.SplitStartRat + delta
		if next < 0.15 {
			next = 0.15
		}
		if next > 0.85 {
			next = 0.85
		}
		if math.Abs(next-a.dnd.SplitNode.Ratio) >= 0.005 {
			a.dnd.SplitNode.Ratio = next
			a.renderPaneTree()
		}
		return true
	case "armed_row":
		if math.Hypot(float64(x-a.dnd.StartX), float64(y-a.dnd.StartY)) < dndThresholdPx {
			return false
		}
		ps := a.paneUI[a.dnd.SrcPaneID]
		if ps == nil || ps.pane == nil {
			a.cancelDnD(false)
			return false
		}
		t := ps.pane.activeTab()
		if t == nil {
			a.cancelDnD(false)
			return false
		}
		if !t.Selected[a.dnd.SrcPath] {
			a.focusPane(a.dnd.SrcPaneID)
			a.selectSingle(a.dnd.SrcPath)
		}
		paths := make([]string, 0, len(t.Selected))
		for _, e := range t.Entries {
			if t.Selected[e.Path] {
				paths = append(paths, e.Path)
			}
		}
		if len(paths) == 0 {
			paths = []string{a.dnd.SrcPath}
		}
		a.dnd.DragPaths = paths
		a.dnd.Mode = "item_drag"
		a.hideTooltip()
		ResetPointerIndev()
		SetPointerCapture(true)
		fallthrough
	case "item_drag":
		target := a.dndDropTargetAt(x, y)
		var hi Obj
		nextFolder := ""
		nextTabPane := ""
		nextTabIdx := -1
		if target != nil {
			isSelf := false
			if target.Kind != dropTrash {
				for _, s := range a.dnd.DragPaths {
					if isDescendantOrSelf(target.Path, s) {
						isSelf = true
						break
					}
				}
			}
			if !isSelf {
				hi = target.Obj
				if target.Kind == dropFolder {
					nextFolder = target.Path
				} else if target.Kind == dropTab {
					nextTabPane = target.PaneID
					nextTabIdx = target.TabIndex
				}
			}
		}
		a.setDropHighlight(hi)
		if nextFolder != a.dnd.HoverFolder {
			a.dnd.HoverFolder = nextFolder
			a.dnd.HoverSince = time.Now()
			a.dnd.HoverOpened = false
		}
		if nextTabPane != a.dnd.HoverPaneID || nextTabIdx != a.dnd.HoverTabIdx {
			a.dnd.HoverPaneID = nextTabPane
			a.dnd.HoverTabIdx = nextTabIdx
			a.dnd.HoverSince = time.Now()
		}
		a.updateDragGhost(mods, target)
		return true
	case "armed_marquee":
		if math.Hypot(float64(x-a.dnd.StartX), float64(y-a.dnd.StartY)) < dndThresholdPx {
			return false
		}
		a.dnd.Mode = "marquee"
		a.dnd.LastScrollAt = time.Now()
		a.hideTooltip()
		ResetPointerIndev()
		SetPointerCapture(true)
		fallthrough
	case "marquee":
		a.updateMarqueeVisual()
		a.updateMarqueeSelection(mods)
		return true
	}
	return false
}

func (a *App) handleDnDMouseUp(x, y, mods int) bool {
	if a.dnd.Mode == "" {
		return false
	}
	switch a.dnd.Mode {
	case "split_resize":
		a.cancelDnD(false)
		a.notifyLayout()
		return true
	case "item_drag":
		srcs := append([]string(nil), a.dnd.DragPaths...)
		target := a.dndDropTargetAt(x, y)
		a.cancelDnD(false)
		a.suppressNextRowClick = true
		if target != nil {
			a.performDrop(srcs, *target, mods, false)
		}
		return true
	case "marquee":
		a.cancelDnD(false)
		a.suppressNextRowClick = true
		return true
	case "armed_marquee":
		paneID := a.dnd.SrcPaneID
		additive := a.dnd.Additive
		a.cancelDnD(false)
		if !additive && paneID != "" {
			if ps := a.paneUI[paneID]; ps != nil && ps.pane != nil {
				if t := ps.pane.activeTab(); t != nil && len(t.Selected) > 0 {
					a.focusPane(paneID)
					t.Selected = map[string]bool{}
					a.selAnchorPath = ""
					a.updateRowSelection()
					a.updateStatus()
					a.updatePreviewSelection()
				}
			}
		}
		return false
	default:
		// armed_row released before threshold: let normal click fire.
		a.cancelDnD(false)
		return false
	}
}

func (a *App) handleExternalDrop(path string, x, y, mods int) {
	if path == "" {
		return
	}
	if target := a.dndDropTargetAt(x, y); target != nil {
		a.performDrop([]string{path}, *target, mods, true)
		return
	}
	dir := a.currentDir()
	if dir != "" && !isURLPath(dir) {
		a.performDrop([]string{path}, dropTarget{Kind: dropPaneBg, PaneID: a.activePaneID, Path: dir}, mods, true)
		return
	}
	a.pendingSelect = path
	a.navigateTo(filepath.Dir(path), true)
}
