package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testPNGB64(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 180, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestAboutMetadata(t *testing.T) {
	app, _, _ := setupTestApp(t)
	defer app.shutdown()
	app.openSettings()
	if lbl := app.settingsView.Obj("about_version_value"); lbl == nil || GetLabelText(lbl) != versionText() {
		t.Fatalf("about version = %q, want %q", GetLabelText(lbl), versionText())
	}
	if lbl := app.settingsView.Obj("about_build_date_value"); lbl == nil || GetLabelText(lbl) != buildDateText() {
		t.Fatalf("about build date = %q, want %q", GetLabelText(lbl), buildDateText())
	}
}

func TestIconZoomWheelPersistenceAndClamps(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()
	app.pump()
	RuntimePump()
	UpdateLayout(app.ex.Root())
	ps := app.activePaneState()
	if ps == nil || ps.leaf == nil {
		t.Fatal("missing pane state")
	}
	list := ps.leaf.Obj("file_list_scroll")
	x, y, w, h := ObjCoords(list)
	cx, cy := x+w/2, y+h/2
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: cx, Y: cy, Mod: modCtrl})
	if got := app.activeTab().IconScale; got != 1.25 {
		t.Fatalf("icon scale after ctrl+wheel up = %v, want 1.25", got)
	}
	UpdateLayout(app.ex.Root())
	_, _, _, rowH := ObjCoords(app.fileRows.Root(0))
	if rowH != 35 {
		t.Fatalf("scaled row height = %d, want 35", rowH)
	}
	// Plain wheel must scroll, not zoom.
	before := app.activeTab().IconScale
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: cx, Y: cy})
	if app.activeTab().IconScale != before {
		t.Fatal("plain wheel changed icon scale")
	}
	// Clamp at min.
	for i := 0; i < 20; i++ {
		app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: -1, X: cx, Y: cy, Mod: modCtrl})
	}
	if got := app.activeTab().IconScale; got != 0.75 {
		t.Fatalf("min icon scale = %v, want 0.75", got)
	}
	// Clamp at max.
	for i := 0; i < 40; i++ {
		app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: cx, Y: cy, Mod: modCtrl})
	}
	if got := app.activeTab().IconScale; got != 3.0 {
		t.Fatalf("max icon scale = %v, want 3.0", got)
	}
	// Grid view resizes cards and type icons.
	app.setViewMode("grid")
	app.activeTab().IconScale = 1.0
	app.renderRows()
	UpdateLayout(app.ex.Root())
	if gw := app.gridRows.Root(0); gw == nil {
		t.Fatal("grid rows missing")
	} else if _, _, cw, ch := ObjCoords(gw); cw != 116 || ch != 128 {
		t.Fatalf("base grid card = %dx%d, want 116x128", cw, ch)
	}
	grid := ps.leaf.Obj("file_grid_scroll")
	gx, gy, gwid, gh := ObjCoords(grid)
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: gx + gwid/2, Y: gy + gh/2, Mod: modCtrl})
	if got := app.activeTab().IconScale; got != 1.25 {
		t.Fatalf("grid icon scale = %v, want 1.25", got)
	}
	UpdateLayout(app.ex.Root())
	if _, _, cw, ch := ObjCoords(app.gridRows.Root(0)); cw != 145 || ch != 160 {
		t.Fatalf("scaled grid card = %dx%d, want 145x160", cw, ch)
	}
	if img := app.gridRows.Field(0, "grid_item_type_img"); img != nil {
		if _, _, iw, ih := ObjCoords(img); iw != 50 || ih != 50 {
			t.Fatalf("scaled grid icon = %dx%d, want 50x50", iw, ih)
		}
	}
	// Persisted in layout JSON and restored.
	layout := app.layoutJSON()
	rootMap := asMap(layout["root"])
	foundScale := 0.0
	for _, tv := range asSlice(rootMap["tabs"]) {
		tm := asMap(tv)
		if asString(tm["view_mode"], "") == "grid" {
			foundScale = asFloat(tm["icon_scale"])
		}
	}
	if foundScale != 1.25 {
		t.Fatalf("serialized icon_scale = %v, want 1.25", foundScale)
	}
	if restored := app.parseLayoutNode(layout["root"]); restored == nil || restored.Pane == nil || len(restored.Pane.Tabs) == 0 {
		t.Fatal("could not parse persisted layout")
	} else if got := restored.Pane.Tabs[0].IconScale; got != 1.25 {
		t.Fatalf("parsed icon scale = %v, want 1.25", got)
	}
	app.setViewMode("list")
	app.activeTab().IconScale = 1.0
	app.settings["layout"] = map[string]any{"ctrlWheelZoom": false}
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: cx, Y: cy, Mod: modCtrl})
	if got := app.activeTab().IconScale; got != 1.0 {
		t.Fatalf("disabled ctrlWheelZoom changed scale to %v", got)
	}
	_ = folder
}

func TestPreviewZoomToolbarWheelResizeAndPersistence(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()
	app.handleUIEvent(uiEvent{Name: "on_toggle_preview"})
	app.pump()
	RuntimePump()
	UpdateLayout(app.ex.Root())
	if !app.showPreview {
		t.Fatal("preview did not open")
	}
	// Resize handle starts a persisted width drag.
	h := app.w("preview_handle")
	if h == nil {
		t.Fatal("preview handle missing")
	}
	hx, hy, hw, hh := ObjCoords(h)
	app.handleMouseButton(1, 1, hx+hw/2, hy+hh/2)
	if app.resizeDrag != "preview" {
		t.Fatalf("preview drag = %q", app.resizeDrag)
	}
	app.handleMouseMove(hx+hw/2-24, hy+hh/2)
	app.handleMouseButton(1, 0, hx+hw/2-24, hy+hh/2)
	if app.previewWidth != 304 {
		t.Fatalf("preview width = %d, want 304", app.previewWidth)
	}
	if got := nestedVal(app.settings, "layout", "previewWidth"); got != 304 {
		t.Fatalf("persisted previewWidth = %v, want 304", got)
	}
	// Show a 200x100 image.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_image", Params: map[string]any{
		"path": filepath.Join(folder, "alpha.jpg"), "title": "alpha.jpg", "data": testPNGB64(t, 200, 100),
	}})
	app.pump()
	RuntimePump()
	UpdateLayout(app.ex.Root())
	if GetSubjectInt("preview_mode") != 1 {
		t.Fatalf("preview mode = %d", GetSubjectInt("preview_mode"))
	}
	if lbl := app.w("pv_zoom_label"); lbl == nil || GetLabelText(lbl) != "100%" {
		t.Fatalf("zoom label = %q", GetLabelText(lbl))
	}
	img := app.w("pv_image")
	_, _, baseW, baseH := ObjCoords(img)
	if baseW <= 0 || baseH <= 0 || baseW == baseH {
		t.Fatalf("base preview image size = %dx%d", baseW, baseH)
	}
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	if app.previewZoom != 1.5 {
		t.Fatalf("preview zoom = %v, want 1.5", app.previewZoom)
	}
	if lbl := app.w("pv_zoom_label"); lbl == nil || GetLabelText(lbl) != "150%" {
		t.Fatalf("zoom label = %q", GetLabelText(lbl))
	}
	UpdateLayout(app.ex.Root())
	_, _, zoomW, zoomH := ObjCoords(img)
	if zoomW <= baseW || zoomH <= baseH {
		t.Fatalf("zoomed image %dx%d did not grow from %dx%d", zoomW, zoomH, baseW, baseH)
	}
	// Zoom persists in workspace layout.
	ui := asMap(app.layoutJSON()["ui"])
	if asFloat(ui["preview_zoom"]) != 1.5 || asInt64Default(ui["preview_width"]) != 304 {
		t.Fatalf("workspace preview state = %#v", ui)
	}
	// Ctrl+wheel over preview zooms preview, not the tab's icon scale.
	tabScale := app.activeTab().IconScale
	px, py, pw, ph := ObjCoords(app.w("preview_panel"))
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: 1, X: px + pw/2, Y: py + ph/2, Mod: modCtrl})
	if app.previewZoom != 1.75 {
		t.Fatalf("ctrl+wheel preview zoom = %v, want 1.75", app.previewZoom)
	}
	if app.activeTab().IconScale != tabScale {
		t.Fatalf("ctrl+wheel over preview changed icon scale to %v", app.activeTab().IconScale)
	}
	// Fit resets to 100%.
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_fit"})
	if app.previewZoom != 1.0 {
		t.Fatalf("fit zoom = %v, want 1", app.previewZoom)
	}
	UpdateLayout(app.ex.Root())
	if _, _, fitW, fitH := ObjCoords(img); fitW != baseW || fitH != baseH {
		t.Fatalf("fit image %dx%d != base %dx%d", fitW, fitH, baseW, baseH)
	}
	// Zoomed previews scroll/pan inside their viewport.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_image", Params: map[string]any{
		"path": filepath.Join(folder, "tall.png"), "title": "tall.png", "data": testPNGB64(t, 100, 400),
	}})
	UpdateLayout(app.ex.Root())
	for i := 0; i < 12; i++ {
		app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	}
	UpdateLayout(app.ex.Root())
	view := app.w("pv_image_view")
	if ObjScrollX(view) <= 0 || ObjScrollY(view) <= 0 {
		t.Fatalf("zoomed preview not centered/scrollable: x=%d y=%d zoom=%v size=%dx%d",
			ObjScrollX(view), ObjScrollY(view), app.previewZoom, func() int { _, _, w, _ := ObjCoords(img); return w }(),
			func() int { _, _, _, h := ObjCoords(img); return h }())
	}
	beforeY := ObjScrollY(view)
	vx, vy, vw, vh := ObjCoords(view)
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelY: -1, X: vx + vw/2, Y: vy + vh/2})
	if ObjScrollY(view) <= beforeY {
		t.Fatalf("plain wheel over zoomed preview did not pan: before=%d after=%d", beforeY, ObjScrollY(view))
	}
	// Reset zoom for the remaining preview checks.
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_fit"})
	// Text preview zoom applies generated mono font sizes without changing mode.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_text", Params: map[string]any{
		"path": filepath.Join(folder, "gamma.txt"), "title": "gamma.txt", "text": "hello\nworld",
	}})
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_in"})
	if GetSubjectInt("preview_mode") != 3 || app.previewZoom != 1.75 {
		t.Fatalf("text preview mode/zoom = %d/%v", GetSubjectInt("preview_mode"), app.previewZoom)
	}
	// Meta poster scales with preview zoom.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_meta", Params: map[string]any{
		"path": filepath.Join(folder, "alpha.jpg"), "title": "alpha.jpg", "text": "meta",
		"poster_b64": tinyPNG,
	}})
	UpdateLayout(app.ex.Root())
	_, _, _, posterH := ObjCoords(app.w("pv_meta_poster"))
	if posterH <= 140 {
		t.Fatalf("meta poster height at zoom=%v = %d, want >140", app.previewZoom, posterH)
	}
	// PDF zoom schedules a sharp re-render and keeps page metadata.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_pdf", Params: map[string]any{
		"path": filepath.Join(folder, "doc.pdf"), "title": "doc.pdf", "page": 0, "page_count": 2,
		"png_base64": testPNGB64(t, 200, 300), "text": "Page text",
	}})
	app.handleUIEvent(uiEvent{Name: "on_preview_zoom_out"})
	if app.previewPDFAt.IsZero() {
		t.Fatal("pdf zoom out did not schedule a refresh")
	}
}

// helper for numeric defaults in generic maps
func asInt64Default(v any) int64 { return int64(asFloat(v)) }

func TestClipboardURLParsingAndPastePaths(t *testing.T) {
	cases := []struct {
		text string
		goos string
		want []string
	}{
		{"# comment\r\nfile:///tmp/My%20File.txt\r\nfile:///tmp/other.png\n", "linux", []string{"/tmp/My File.txt", "/tmp/other.png"}},
		{"file://localhost/home/u/a%20b\n", "linux", []string{"/home/u/a b"}},
		{"file://server/share/My%20Doc.txt\n", "linux", []string{"//server/share/My Doc.txt"}},
		{"file:///C:/Users/A%20B/test.txt\r\n", "windows", []string{`C:\Users\A B\test.txt`}},
		{"file://server/share/a.txt\n", "windows", []string{`\\server\share\a.txt`}},
		{"copy\nfile:///tmp/a%20b\n", "linux", []string{"/tmp/a b"}},
		{"/tmp/plain path.txt\n/tmp/second\n", "linux", []string{"/tmp/plain path.txt", "/tmp/second"}},
	}
	for _, tc := range cases {
		got := parseClipboardPaths(tc.text, tc.goos)
		if len(got) != len(tc.want) {
			t.Errorf("parseClipboardPaths(%q,%q) = %q, want %q", tc.text, tc.goos, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parseClipboardPaths(%q,%q)[%d] = %q, want %q", tc.text, tc.goos, i, got[i], tc.want[i])
			}
		}
	}
	if got := normalizePathInputText("file:///tmp/My%20File.txt"); got != "/tmp/My File.txt" {
		t.Fatalf("normalizePathInputText = %q", got)
	}
}

func TestClipboardTextShiftInsertAndFilePastePriority(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()
	origGet := clipboardGetText
	origRead := clipboardReadFiles
	defer func() {
		clipboardGetText = origGet
		clipboardReadFiles = origRead
	}()
	// Shift+Insert in the address bar.
	clipboardGetText = func() string { return "renamed-from-clipboard" }
	app.openAddressBar()
	ed := app.w("address_edit")
	SetTextareaText(ed, "")
	app.focusEditable(ed, false)
	sendKey(app, keyInsert, modShift)
	if got := GetTextareaText(ed); got != "renamed-from-clipboard" {
		t.Fatalf("Shift+Insert address text = %q", got)
	}
	app.clearKeyFocus()
	// File URI paste into address bar normalizes to a local path.
	sub := filepath.Join(folder, "subdir")
	clipboardGetText = func() string { return "file://" + filepath.ToSlash(sub) }
	app.openAddressBar()
	SetTextareaText(ed, "")
	sendKey(app, 'v', modCtrl)
	if got := GetTextareaText(ed); got != sub {
		t.Fatalf("address paste file URI = %q, want %q", got, sub)
	}
	sendKey(app, keyEscape, 0)

	// External clipboard files take priority over Sucuri's internal clipboard.
	extSrc := filepath.Join(folder, "alpha.jpg")
	internalSrc := filepath.Join(folder, "beta.jpg")
	app.clipboard = []string{internalSrc}
	app.clipboardCut = false
	clipboardReadFiles = func(a *App) ([]string, bool) { return []string{extSrc}, false }
	clipboardGetText = func() string { return internalSrc }
	dest := filepath.Join(folder, "dest-priority")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	app.pasteInto(dest)
	waitFor(t, app, 8*time.Second, "external clipboard paste", func() bool {
		_, err := os.Stat(filepath.Join(dest, "alpha.jpg"))
		return err == nil
	})
	if _, err := os.Stat(filepath.Join(dest, "beta.jpg")); err == nil {
		t.Fatal("paste preferred stale internal clipboard over external files")
	}
	// No files anywhere reports a clear error instead of "Paste started".
	clipboardReadFiles = func(a *App) ([]string, bool) { return nil, false }
	clipboardGetText = func() string { return "" }
	app.clipboard = nil
	app.pasteInto(dest)
	if app.toastMsg != "Clipboard has no files" {
		t.Fatalf("empty clipboard toast = %q, want Clipboard has no files", app.toastMsg)
	}
	// SDL text/URI-list fallback is parsed when the backend returns no files.
	uriSrc := filepath.Join(folder, "gamma.txt")
	clipboardGetText = func() string { return "file://" + filepath.ToSlash(uriSrc) }
	app.pasteInto(dest)
	waitFor(t, app, 8*time.Second, "URI list clipboard paste", func() bool {
		_, err := os.Stat(filepath.Join(dest, "gamma.txt"))
		return err == nil
	})
}
