package main

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"time"
)

var previewZoomSteps = []float64{0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 1.75, 2.0, 2.5, 3.0, 4.0}

func normalizePreviewZoom(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1.0
	}
	if v < previewZoomSteps[0] {
		return previewZoomSteps[0]
	}
	if v > previewZoomSteps[len(previewZoomSteps)-1] {
		return previewZoomSteps[len(previewZoomSteps)-1]
	}
	return v
}

func nearestPreviewZoomIndex(v float64) int {
	v = normalizePreviewZoom(v)
	idx := 0
	best := math.MaxFloat64
	for i, step := range previewZoomSteps {
		d := math.Abs(step - v)
		if d < best-1e-9 {
			best = d
			idx = i
		}
	}
	return idx
}

func stepPreviewZoom(v float64, dir int) (float64, bool) {
	if dir == 0 {
		return normalizePreviewZoom(v), false
	}
	idx := nearestPreviewZoomIndex(v)
	next := clampInt(idx+dir, 0, len(previewZoomSteps)-1)
	if next == idx {
		return previewZoomSteps[idx], false
	}
	return previewZoomSteps[next], true
}

func (a *App) updatePreviewZoomUI() {
	if lbl := a.w("pv_zoom_label"); lbl != nil {
		pct := int(math.Round(normalizePreviewZoom(a.previewZoom) * 100))
		SetLabelText(lbl, fmt.Sprintf("%d%%", pct))
	}
}

func (a *App) persistPreviewState() {
	a.syncWorkspaceSettings()
	a.scheduleLayoutNotify()
}

func (a *App) adjustPreviewZoom(dir int) bool {
	next, changed := stepPreviewZoom(a.previewZoom, dir)
	if !changed {
		a.updatePreviewZoomUI()
		return false
	}
	a.previewZoom = next
	a.applyPreviewZoom()
	if GetSubjectInt("preview_mode") == 2 && a.previewPath != "" {
		a.previewPDFAt = time.Now().Add(180 * time.Millisecond)
	}
	a.persistPreviewState()
	return true
}

func (a *App) resetPreviewZoom() {
	a.previewZoom = 1.0
	a.applyPreviewZoom()
	if GetSubjectInt("preview_mode") == 2 && a.previewPath != "" {
		a.previewPDFAt = time.Now().Add(120 * time.Millisecond)
	}
	a.persistPreviewState()
}

func (a *App) applyPreviewZoom() {
	mode := GetSubjectInt("preview_mode")
	switch mode {
	case 1:
		a.layoutPreviewImage()
	case 2:
		a.layoutPreviewPDF()
		a.applyPreviewTextZoom()
	case 3, 4:
		a.applyPreviewTextZoom()
	case 5:
		a.applyPreviewMetaZoom()
	}
	a.updatePreviewZoomUI()
}

// monoFontSizes mirrors the generated mono font ladder in app.json.
var monoFontSizes = []int{10, 11, 12, 13, 14, 16, 18, 20, 24, 28, 32}

func monoPreviewFontPx(zoom float64) int {
	if zoom <= 0 {
		zoom = 1
	}
	px := int(math.Round(12.0 * zoom))
	if px <= monoFontSizes[0] {
		return monoFontSizes[0]
	}
	if px >= monoFontSizes[len(monoFontSizes)-1] {
		return monoFontSizes[len(monoFontSizes)-1]
	}
	best := monoFontSizes[0]
	bestDist := 1 << 30
	for _, size := range monoFontSizes {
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

func (a *App) applyPreviewTextZoom() {
	size := monoPreviewFontPx(a.previewZoom)
	// Clamp to the generated mono ladder (10..32 px).
	if size > 32 {
		size = 32
	}
	if size < 10 {
		size = 10
	}
	for _, id := range []string{"pv_text_label", "pv_md_label", "pv_pdf_text_label"} {
		if lbl := a.w(id); lbl != nil {
			SetMonoFont(lbl, size)
		}
	}
}

func (a *App) applyPreviewMetaZoom() {
	zoom := normalizePreviewZoom(a.previewZoom)
	if poster := a.w("pv_meta_poster"); poster != nil {
		h := int(math.Round(140 * zoom))
		if h < 32 {
			h = 32
		}
		SetObjHeight(poster, h)
	}
	if img := a.w("pv_meta_poster_img"); img != nil {
		h := int(math.Round(130 * zoom))
		if h < 24 {
			h = 24
		}
		SetObjHeight(img, h)
	}
}

func (a *App) previewViewport(view Obj) (int, int) {
	if view == nil {
		return 240, 200
	}
	if root := a.ex.Root(); root != nil {
		UpdateLayout(root)
	}
	_, _, w, h := ObjCoords(view)
	if w > 4 && h > 4 {
		return w, h
	}
	if panel := a.w("preview_panel"); panel != nil {
		_, _, pw, ph := ObjCoords(panel)
		if pw > 0 && ph > 0 {
			w = pw - 16
			h = ph - 90
			if w < 40 {
				w = 40
			}
			if h < 80 {
				h = 80
			}
			return w, h
		}
	}
	return 240, 200
}

func fitPreviewImageSize(srcW, srcH, viewW, viewH int, zoom float64) (int, int) {
	if srcW <= 0 || srcH <= 0 || viewW <= 0 || viewH <= 0 {
		return 1, 1
	}
	fit := math.Min(float64(viewW)/float64(srcW), float64(viewH)/float64(srcH))
	if fit <= 0 || math.IsNaN(fit) || math.IsInf(fit, 0) {
		fit = 1
	}
	zoom = normalizePreviewZoom(zoom)
	w := int(math.Round(float64(srcW) * fit * zoom))
	h := int(math.Round(float64(srcH) * fit * zoom))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func (a *App) layoutPreviewContent(view, img Obj, srcW, srcH int) {
	if view == nil || img == nil || srcW <= 0 || srcH <= 0 {
		return
	}
	vw, vh := a.previewViewport(view)
	dw, dh := fitPreviewImageSize(srcW, srcH, vw, vh, a.previewZoom)
	SetObjSize(img, dw, dh)
	padL := 0
	if dw < vw {
		padL = (vw - dw) / 2
	}
	padT := 0
	if dh < vh {
		padT = (vh - dh) / 2
	}
	SetPadLeft(view, padL)
	SetPadTop(view, padT)
	if root := a.ex.Root(); root != nil {
		UpdateLayout(root)
	}
	sx := 0
	if dw > vw {
		sx = (dw - vw) / 2
	}
	sy := 0
	if dh > vh {
		sy = (dh - vh) / 2
	}
	ObjScrollTo(view, sx, sy)
}

func (a *App) layoutPreviewImage() {
	view := a.w("pv_image_view")
	img := a.w("pv_image")
	a.layoutPreviewContent(view, img, a.previewImageW, a.previewImageH)
}

func (a *App) layoutPreviewPDF() {
	view := a.w("pv_pdf_image_view")
	img := a.w("pv_pdf_image")
	a.layoutPreviewContent(view, img, a.previewPDFW, a.previewPDFH)
}

func pngDimensions(data []byte) (int, int) {
	if len(data) == 0 {
		return 0, 0
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// pdfRenderZoom returns the backend render zoom so the rasterized PDF page is
// sharp at the current preview-pane width and zoom level.
func (a *App) pdfRenderZoom() float64 {
	zoom := normalizePreviewZoom(a.previewZoom)
	vw, _ := a.previewViewport(a.w("pv_pdf_image_view"))
	factor := float64(vw) / 595.0
	if factor < 1 {
		factor = 1
	}
	out := zoom * factor
	if out < 0.25 {
		out = 0.25
	}
	if out > 5.0 {
		out = 5.0
	}
	return out
}

func (a *App) refreshPreviewPDF() {
	if a.bridge == nil || a.previewPath == "" || GetSubjectInt("preview_mode") != 2 {
		return
	}
	a.bridge.Request("ui.request_pdf_page", map[string]any{
		"path": a.previewPath, "page": a.previewPage, "zoom": a.pdfRenderZoom(),
	})
}
