package main

import "math"

// Discrete icon zoom levels shared by Ctrl+wheel and the tab state persisted
// in the session layout.
var iconZoomSteps = []float64{0.75, 1.0, 1.25, 1.5, 1.75, 2.0, 2.5, 3.0}

func normalizeIconScale(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1.0
	}
	if v < iconZoomSteps[0] {
		return iconZoomSteps[0]
	}
	if v > iconZoomSteps[len(iconZoomSteps)-1] {
		return iconZoomSteps[len(iconZoomSteps)-1]
	}
	return v
}

func nearestIconZoomIndex(v float64) int {
	v = normalizeIconScale(v)
	idx := 0
	best := math.MaxFloat64
	for i, step := range iconZoomSteps {
		d := math.Abs(step - v)
		if d < best-1e-9 {
			best = d
			idx = i
		}
	}
	return idx
}

func stepIconScale(v float64, dir int) (float64, bool) {
	if dir == 0 {
		return normalizeIconScale(v), false
	}
	idx := nearestIconZoomIndex(v)
	next := clampInt(idx+dir, 0, len(iconZoomSteps)-1)
	if next == idx {
		return iconZoomSteps[idx], false
	}
	return iconZoomSteps[next], true
}

func (a *App) tabIconScale(t *Tab) float64 {
	if t == nil {
		return 1.0
	}
	return normalizeIconScale(t.IconScale)
}

func scaledIconPx(base int, scale float64) int {
	scale = normalizeIconScale(scale)
	px := int(math.Round(float64(base) * scale))
	if px < 10 {
		px = 10
	}
	return px
}

// snappedAssetPx picks the smallest packed master that can be downscaled to
// the requested pixel size, keeping all packs crisp without inventing new
// asset sizes at runtime.
func snappedAssetPx(px int) int {
	for _, size := range []int{18, 20, 40, 64} {
		if px <= size {
			return size
		}
	}
	return 64
}

var iconFontSizes = []int{
	10, 11, 12, 13, 14, 16, 18, 20, 24, 28, 32, 36,
	40, 48, 56, 64, 80, 100, 120,
}

func iconFontSize(px int) int {
	if px <= iconFontSizes[0] {
		return iconFontSizes[0]
	}
	if px >= iconFontSizes[len(iconFontSizes)-1] {
		return iconFontSizes[len(iconFontSizes)-1]
	}
	best := iconFontSizes[0]
	bestDist := 1 << 30
	for _, size := range iconFontSizes {
		d := size - px
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			best = size
		}
	}
	return best
}

func scaledRowHeight(base int, scale float64) int {
	h := int(math.Round(float64(base) * normalizeIconScale(scale)))
	if h < 20 {
		h = 20
	}
	return h
}

func scaledGridCardWidth(scale float64) int {
	w := int(math.Round(116 * normalizeIconScale(scale)))
	if w < 88 {
		w = 88
	}
	return w
}

func scaledGridCardHeight(scale float64) int {
	h := int(math.Round(128 * normalizeIconScale(scale)))
	if h < 96 {
		h = 96
	}
	return h
}

func (a *App) paneAtPoint(x, y int) *paneState {
	for _, ps := range a.paneUI {
		if ps == nil || ps.leaf == nil {
			continue
		}
		ox, oy, ow, oh := ObjCoords(ps.leaf.Root())
		if ow > 0 && oh > 0 && x >= ox && x < ox+ow && y >= oy && y < oy+oh {
			return ps
		}
	}
	return nil
}

func pointInObj(o Obj, x, y int) bool {
	if o == nil {
		return false
	}
	ox, oy, ow, oh := ObjCoords(o)
	return ow > 0 && oh > 0 && x >= ox && x < ox+ow && y >= oy && y < oy+oh
}

// adjustPaneIconZoom changes the active tab's persisted icon scale and
// re-renders only the affected pane.
func (a *App) adjustPaneIconZoom(ps *paneState, dir int) bool {
	if ps == nil || ps.pane == nil {
		return false
	}
	t := ps.pane.activeTab()
	if t == nil {
		return false
	}
	next, changed := stepIconScale(a.tabIconScale(t), dir)
	if !changed {
		return false
	}
	t.IconScale = next
	if a.activePaneID != ps.pane.ID {
		a.focusPane(ps.pane.ID)
	}
	a.renderPaneRows(ps)
	a.syncActiveWidgets()
	a.updateStatus()
	a.syncWorkspaceSettings()
	a.scheduleLayoutNotify()
	return true
}
