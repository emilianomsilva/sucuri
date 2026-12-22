package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAFgwJ/lK3Q6wAAAABJRU5ErkJggg=="

func TestVisualFeatures(t *testing.T) {
	root, _ := filepath.Abs("../../..")
	bridge := filepath.Join(root, "build", "backend", "go", "sucuri-bridge")
	if _, err := os.Stat(bridge); err != nil {
		t.Skipf("sucuri-bridge not built: %v", err)
	}
	td := t.TempDir()
	home := filepath.Join(td, "home")
	folder := filepath.Join(home, "folder")
	sub := filepath.Join(folder, "subdir")
	for _, d := range []string{home, folder, sub} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(folder, "visible.txt"), "visible\n")
	write(filepath.Join(folder, "readme.md"), "# Readme\n\n**bold**\n")
	write(filepath.Join(folder, "subdir", "inner.txt"), "inner\n")
	pngBytes, _ := base64.StdEncoding.DecodeString(tinyPNG)
	if err := os.WriteFile(filepath.Join(folder, "pixel.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(td, "config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(td, "data"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(td, "cache"))
	os.Setenv("SUCURI_BRIDGE", bridge)

	app := NewApp(folder, true)
	defer app.shutdown()

	waitFor(t, app, 8*time.Second, "initial listing", func() bool {
		for _, e := range app.activeTab().Entries {
			if e.Name == "visible.txt" {
				return true
			}
		}
		return false
	})
	findIdx := func(name string) int {
		for i, e := range app.visibleEntries(app.activeTab()) {
			if e.Name == name {
				return i
			}
		}
		return -1
	}

	// View modes: grid, tree and columns render through JSON templates.
	app.handleUIEvent(uiEvent{Name: "on_view_grid"})
	if !GetSubjectBool("grid_mode") || app.gridRows == nil || app.gridRows.Len() < 3 {
		t.Fatalf("grid mode did not render: subject=%v rows=%v", GetSubjectBool("grid_mode"), app.gridRows)
	}
	if btn := app.w("view_mode_btn"); btn == nil || ChildLabelText(btn) != iconGlyph("grid") {
		t.Fatalf("view mode icon = %q, want grid glyph", ChildLabelText(btn))
	}
	if idx := findIdx("visible.txt"); idx >= 0 {
		app.handleUIEvent(uiEvent{Name: "on_grid_item_click", Target: app.gridRows.Root(idx)})
		if !app.activeTab().Selected[filepath.Join(folder, "visible.txt")] {
			t.Fatal("grid item click did not select item")
		}
	}

	app.handleUIEvent(uiEvent{Name: "on_view_tree"})
	if !GetSubjectBool("tree_mode") || app.fileTreeRows == nil || app.fileTreeRows.Len() < 2 {
		t.Fatal("tree mode did not render rows")
	}
	var subToggle Obj
	for i := 0; i < app.fileTreeRows.Len(); i++ {
		ref, ok := app.treeRowData[objKey(app.fileTreeRows.Root(i))]
		if ok && ref.Entry.IsDir && ref.Entry.Name == "subdir" {
			if tgl := app.fileTreeRows.Toggle(i); tgl != nil {
				subToggle = tgl
			}
		}
	}
	if subToggle != nil {
		app.handleUIEvent(uiEvent{Name: "on_tree_toggle_click", Target: subToggle})
		waitFor(t, app, 8*time.Second, "tree expansion", func() bool {
			for i := 0; i < app.fileTreeRows.Len(); i++ {
				if ref, ok := app.treeRowData[objKey(app.fileTreeRows.Root(i))]; ok && ref.Entry.Name == "inner.txt" {
					return true
				}
			}
			return false
		})
	}

	app.handleUIEvent(uiEvent{Name: "on_view_columns"})
	if !GetSubjectBool("columns_mode") || app.columnPanels == nil || app.columnPanels.Len() < 1 {
		t.Fatal("columns mode did not render panels")
	}
	waitFor(t, app, 8*time.Second, "columns parent listing", func() bool {
		return app.columnPanels != nil && app.columnPanels.Len() >= 2 && app.columnEntries != nil && len(app.columnEntries) >= 2
	})
	if len(app.columnHits) == 0 {
		t.Fatal("columns entries did not register click hits")
	}
	app.handleUIEvent(uiEvent{Name: "on_view_list"})
	if !GetSubjectBool("list_mode") || GetSubjectBool("grid_mode") {
		t.Fatal("list mode subject mismatch")
	}

	// Preview panel: text and markdown round-trip through the Go bridge.
	app.handleUIEvent(uiEvent{Name: "on_toggle_preview"})
	if !GetSubjectBool("show_preview") {
		t.Fatal("preview toggle did not update subject")
	}
	for i := 0; i < 4; i++ {
		app.pump()
		RuntimePump()
		RuntimeDelay(5)
	}
	// Resize handles hit-test and forward SDL mouse motion to width updates.
	if h := app.w("sidebar_resize_handle"); h != nil {
		x, y, w, hh := ObjCoords(h)
		cx, cy := x+w/2, y+hh/2
		app.handleMouseButton(1, 1, cx, cy)
		if app.resizeDrag != "sidebar" {
			t.Fatalf("sidebar resize drag did not start (drag=%q)", app.resizeDrag)
		}
		app.handleMouseMove(cx+32, cy)
		app.handleMouseButton(1, 0, cx+32, cy)
		if app.sidebarWidth != 240 || app.resizeDrag != "" {
			t.Fatalf("sidebar resize width=%d drag=%q", app.sidebarWidth, app.resizeDrag)
		}
	}
	if h := app.w("preview_handle"); h != nil {
		x, y, w, hh := ObjCoords(h)
		cx, cy := x+w/2, y+hh/2
		app.handleMouseButton(1, 1, cx, cy)
		if app.resizeDrag != "preview" {
			t.Fatalf("preview resize drag did not start (target=%v)", app.resizeDrag)
		}
		app.handleMouseMove(cx-24, cy)
		app.handleMouseButton(1, 0, cx-24, cy)
		if app.previewWidth != 304 || app.resizeDrag != "" {
			t.Fatalf("preview resize width=%d drag=%q", app.previewWidth, app.resizeDrag)
		}
	}
	if idx := findIdx("readme.md"); idx >= 0 {
		app.handleRowClick(idx, false)
		waitFor(t, app, 8*time.Second, "markdown preview", func() bool {
			lbl := app.w("pv_md_label")
			return lbl != nil && strings.Contains(GetLabelText(lbl), "Readme")
		})
	}
	if idx := findIdx("visible.txt"); idx >= 0 {
		app.handleRowClick(idx, false)
		waitFor(t, app, 8*time.Second, "text preview", func() bool {
			lbl := app.w("pv_text_label")
			return lbl != nil && strings.Contains(GetLabelText(lbl), "visible")
		})
	}

	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_image", Params: map[string]any{
		"path": filepath.Join(folder, "pixel.png"), "title": "pixel.png", "data": tinyPNG,
	}})
	if GetSubjectInt("preview_mode") != 1 {
		t.Fatalf("preview image mode = %d", GetSubjectInt("preview_mode"))
	}
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_pdf", Params: map[string]any{
		"path": filepath.Join(folder, "doc.pdf"), "title": "doc.pdf", "page": 0, "page_count": 2,
		"png_base64": tinyPNG, "text": "Page text",
	}})
	if GetSubjectInt("preview_mode") != 2 {
		t.Fatalf("preview pdf mode = %d", GetSubjectInt("preview_mode"))
	}
	if lbl := app.w("pv_pdf_page"); lbl == nil || GetLabelText(lbl) != "Page 1 / 2" {
		t.Fatalf("pdf page label = %q", GetLabelText(lbl))
	}
	if chk := app.w("pv_pdf_text_check"); chk != nil {
		SetChecked(chk, true)
		app.handleUIEvent(uiEvent{Name: "on_pdf_text_toggle", Target: chk})
		if !GetSubjectBool("pdf_show_text") {
			t.Fatal("pdf text toggle subject not set")
		}
		SetChecked(chk, false)
		app.handleUIEvent(uiEvent{Name: "on_pdf_text_toggle", Target: chk})
	}
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.preview_meta", Params: map[string]any{
		"path": filepath.Join(folder, "video.mp4"), "title": "video.mp4", "text": "Video metadata",
		"poster_b64": tinyPNG,
	}})
	if GetSubjectInt("preview_mode") != 5 || !GetSubjectBool("meta_has_poster") {
		t.Fatalf("meta preview subject mismatch: mode=%d poster=%v", GetSubjectInt("preview_mode"), GetSubjectBool("meta_has_poster"))
	}
	if lbl := app.w("pv_meta_label"); lbl == nil || GetLabelText(lbl) != "Video metadata" {
		t.Fatalf("meta label = %q", GetLabelText(lbl))
	}

	// Thumbnail event decodes PNG and re-renders the list with the image.
	thumbPath := filepath.Join(folder, "pixel.png")
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.thumbnail", Params: map[string]any{
		"path": thumbPath, "size": 64, "data": tinyPNG,
	}})
	if app.thumbnails[thumbPath] == nil {
		t.Fatal("thumbnail was not stored")
	}

	// Terminal ANSI output is translated into LVGL recolor markup.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.pty_data", Params: map[string]any{
		"chunk": "\x1b[31mred\x1b[0m plain\n",
	}})
	if !strings.Contains(app.terminalMarkup, "#cc0000 red#") || !strings.Contains(app.terminalMarkup, "plain") {
		t.Fatalf("ANSI markup = %q", app.terminalMarkup)
	}
	if term := app.w("term_text"); term == nil || !strings.Contains(GetLabelText(term), "red") {
		t.Fatal("terminal label not updated")
	}

	// Settings controls update state and persist choices.
	app.openSettings()
	if app.settingsView == nil {
		t.Fatal("settings view missing")
	}
	thumbs := app.settingsView.Obj("set_show_thumbs")
	if thumbs == nil {
		t.Fatal("settings switch handle missing")
	}
	SetChecked(thumbs, false)
	app.handleUIEvent(uiEvent{Name: "on_settings_toggle", Target: thumbs})
	if a := app.settingValue("appearance", "showThumbnails"); a != false {
		t.Fatalf("showThumbnails setting = %v", a)
	}
	themeDD := app.settingsView.Obj("set_theme")
	if themeDD == nil {
		t.Fatal("theme dropdown handle missing")
	}
	SetDropdownSelected(themeDD, 3)
	app.handleUIEvent(uiEvent{Name: "on_settings_theme", Target: themeDD})
	if app.themeID != "dracula" {
		t.Fatalf("theme id after dropdown = %q", app.themeID)
	}
	app.handleUIEvent(uiEvent{Name: "on_settings_scheme_dark", Target: app.settingsView.Obj("set_scheme_dark")})
	if app.activeScreen != "settings" {
		t.Fatal("scheme change closed settings unexpectedly")
	}
	if v := app.settingValue("appearance", "colorScheme"); v != "dark" {
		t.Fatalf("colorScheme = %v", v)
	}
	app.handleUIEvent(uiEvent{Name: "on_settings_language", Target: app.settingsView.Obj("set_language")})
	app.handleUIEvent(uiEvent{Name: "on_settings_close", Target: app.settingsView.Obj("set_close_btn")})
	if app.activeScreen != "explorer" {
		t.Fatal("close button did not close settings")
	}

	// Pane appearance overlay: swatches, tint slider and theme dropdown.
	app.handleUIEvent(uiEvent{Name: "on_open_pane_theme"})
	if app.overlayID != "pane_appearance" || app.overlay == nil {
		t.Fatal("pane appearance overlay did not open")
	}
	app.handleUIEvent(uiEvent{Name: "on_close_overlay", Target: app.overlay.Obj("pa_close_btn")})
	if app.overlay != nil || app.overlayID != "" {
		t.Fatal("on_close_overlay did not clear overlay state")
	}
	app.handleUIEvent(uiEvent{Name: "on_open_pane_theme"})
	if app.overlay == nil {
		t.Fatal("pane appearance overlay did not reopen")
	}
	if len(app.swatchHits) != 21 {
		t.Fatalf("swatch hits = %d, want 21", len(app.swatchHits))
	}
	slider := app.overlay.Obj("pa_tint_slider")
	SetSliderValue(slider, 12)
	app.handleUIEvent(uiEvent{Name: "on_pane_tint_changed", Target: slider})
	if app.paneTint != 12 {
		t.Fatalf("pane tint = %d", app.paneTint)
	}
	if lbl := app.overlay.Obj("pa_tint_value"); lbl == nil || GetLabelText(lbl) != "12%" {
		t.Fatalf("pane tint label = %q", GetLabelText(lbl))
	}
	sw0 := app.overlay.Obj("pa_swatch_0")
	app.handleUIEvent(uiEvent{Name: "on_pane_swatch_click", Target: sw0})
	if app.overlay != nil || app.paneAccent != "#3b82f6" {
		t.Fatalf("swatch click overlay=%v accent=%q", app.overlay, app.paneAccent)
	}
	if app.paneMode != "accent" || app.paneTint != 12 {
		t.Fatalf("pane mode=%q tint=%d", app.paneMode, app.paneTint)
	}
	base, surface, border, accent, _ := app.paneAppearanceColors()
	if GetSubjectColor("pane_base_color") != base || GetSubjectColor("pane_surface_color") != surface ||
		GetSubjectColor("pane_border_color") != border || GetSubjectColor("pane_accent") != accent {
		t.Fatalf("pane subjects mismatch: %s %s %s %s want %s %s %s %s",
			GetSubjectColor("pane_base_color"), GetSubjectColor("pane_surface_color"),
			GetSubjectColor("pane_border_color"), GetSubjectColor("pane_accent"),
			base, surface, border, accent)
	}

	// Properties overlay: emoji preview, permission grid, suggestions and picker.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.properties", Params: map[string]any{
		"entry": map[string]any{
			"name": "visible.txt", "path": filepath.Join(folder, "visible.txt"), "isDir": false,
			"size": 8, "modified": 0, "mode": "-rw-r--r--", "owner": "emiliano", "group": "users", "emoji": "😀",
		},
	}})
	if app.overlayID != "properties" || app.overlay == nil {
		t.Fatal("properties overlay did not open")
	}
	if lbl := app.overlay.Obj("pr_emoji_preview"); lbl == nil || GetLabelText(lbl) != "😀" {
		t.Fatalf("emoji preview = %q", GetLabelText(lbl))
	}
	if lbl := app.overlay.Obj("pr_octal"); lbl == nil || !strings.Contains(GetLabelText(lbl), "644") {
		t.Fatalf("octal label = %q", GetLabelText(lbl))
	}
	if !IsChecked(app.overlay.Obj("pr_perm_0_0")) || !IsChecked(app.overlay.Obj("pr_perm_0_1")) || IsChecked(app.overlay.Obj("pr_perm_0_2")) {
		t.Fatal("owner permission checkboxes do not match -rw-r--r--")
	}
	if !IsChecked(app.overlay.Obj("pr_perm_1_0")) || IsChecked(app.overlay.Obj("pr_perm_1_1")) {
		t.Fatal("group permission checkboxes do not match -rw-r--r--")
	}
	sug0 := app.overlay.Obj("pr_sug_0")
	if emoji, ok := app.propSugHits[objKey(sug0)]; !ok || emoji == "" {
		t.Fatal("suggested emoji hit not registered")
	}
	app.handleUIEvent(uiEvent{Name: "on_properties_emoji_suggest", Target: sug0})
	if txt := GetTextareaText(app.overlay.Obj("pr_emoji")); txt == "" {
		t.Fatal("suggested emoji did not populate textarea")
	}
	app.handleUIEvent(uiEvent{Name: "on_properties_all_emojis", Target: app.overlay.Obj("pr_all_emojis")})
	if app.overlayID != "emoji_picker" || app.overlay == nil {
		t.Fatal("emoji picker did not open from properties")
	}
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.emoji_results", Params: map[string]any{
		"emojis": []any{
			map[string]any{"glyph": "😀", "name": "grinning"},
			map[string]any{"glyph": "🔥", "name": "fire"},
		},
	}})
	if len(app.dynOwners["emoji"]) != 2 {
		t.Fatalf("emoji cells registered = %d", len(app.dynOwners["emoji"]))
	}
	if app.emojiRows == nil || app.emojiRows.Len() != 2 {
		t.Fatal("emoji row handles missing")
	}
	app.handleUIEvent(uiEvent{Name: "on_dynamic_row_click", Target: app.emojiRows.Root(0)})
	if app.overlay != nil {
		t.Fatal("selecting an emoji did not close the picker")
	}

	// Transfer conflict merge button honors directory flag.
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.transfer_conflict", Params: map[string]any{
		"job_id": "job-1", "dest_name": "file.txt", "is_dir": false,
	}})
	if !GetSubjectBool("merge_disabled") {
		t.Fatal("merge should be disabled for file conflicts")
	}
	app.handleBridgeEvent(BridgeEvent{Event: "bridge.transfer_conflict", Params: map[string]any{
		"job_id": "job-2", "dest_name": "folder", "is_dir": true,
	}})
	if GetSubjectBool("merge_disabled") {
		t.Fatal("merge should be enabled for directory conflicts")
	}

	// Create archive dialog: format controls password visibility and validation.
	if idx := findIdx("visible.txt"); idx >= 0 {
		app.handleRowClick(idx, false)
	}
	app.openCreateArchive()
	if app.overlayID != "create_archive" || app.overlay == nil {
		t.Fatal("create archive dialog did not open")
	}
	fmtDD := app.overlay.Obj("ca_fmt")
	if fmtDD == nil {
		t.Fatal("archive format dropdown missing")
	}
	SetDropdownSelected(fmtDD, 4) // encryptedZip
	app.handleUIEvent(uiEvent{Name: "on_archive_fmt", Target: fmtDD})
	if !GetSubjectBool("archive_show_pass") {
		t.Fatal("encrypted archive did not show password fields")
	}
	SetTextareaText(app.overlay.Obj("ca_name"), "secret")
	SetTextareaText(app.overlay.Obj("ca_pass"), "one")
	SetTextareaText(app.overlay.Obj("ca_confirm"), "two")
	app.handleUIEvent(uiEvent{Name: "on_create_archive", Target: app.overlay.Obj("ca_ok")})
	if app.overlay == nil || app.overlayID != "create_archive" {
		t.Fatal("password mismatch should keep dialog open")
	}
	if lbl := app.overlay.Obj("ca_error"); lbl == nil || GetLabelText(lbl) == "" {
		t.Fatal("password mismatch error was not displayed")
	}
	app.closeOverlay()

	// End-to-end preview request still resolves after the synthetic events.
	if idx := findIdx("readme.md"); idx >= 0 {
		app.handleRowClick(idx, false)
		waitFor(t, app, 8*time.Second, "preview after events", func() bool {
			return app.previewPath == filepath.Join(folder, "readme.md")
		})
	}
}
