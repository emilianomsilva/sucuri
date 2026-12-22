package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sendKey(a *App, sym, mod int) {
	a.handleSDLEvent(sdlEvent{Kind: sdlKindKey, Sym: sym, Mod: mod, Down: 1})
}

func typeText(a *App, text string) {
	a.handleSDLEvent(sdlEvent{Kind: sdlKindText, Text: text})
}

func TestKeyboardRenameTextPromptAndMenuNavigation(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	// Select alpha.jpg and press F2 to open the rename prompt.
	vis := app.visibleEntries(app.activeTab())
	alphaIdx := -1
	for i, e := range vis {
		if e.Name == "alpha.jpg" {
			alphaIdx = i
			break
		}
	}
	if alphaIdx < 0 {
		t.Fatal("alpha.jpg missing from listing")
	}
	app.selectIndex(alphaIdx, false)
	sendKey(app, keyF2, 0)
	if app.overlayID != "text_prompt" || app.overlay == nil {
		t.Fatalf("F2 did not open rename prompt (overlay=%q)", app.overlayID)
	}
	input := app.overlay.Obj("tp_input")
	if app.keyFocus != input {
		t.Fatal("rename prompt input was not focused")
	}
	if got := GetTextareaText(input); got != "alpha.jpg" {
		t.Fatalf("prompt initial text = %q", got)
	}
	if !app.editHasSel {
		t.Fatal("prompt initial text should be selected")
	}

	// Typing replaces the selected filename; Enter submits the prompt.
	typeText(app, "renamed.txt")
	if got := GetTextareaText(input); got != "renamed.txt" {
		t.Fatalf("after typing, field = %q", got)
	}
	sendKey(app, keyReturn, 0)
	app.pump()
	renamed := filepath.Join(folder, "renamed.txt")
	waitFor(t, app, 8*time.Second, "rename mutation", func() bool {
		_, err := os.Stat(renamed)
		return err == nil
	})
	if app.overlay != nil {
		t.Fatal("prompt stayed open after submit")
	}

	// Re-list and select renamed.txt; right-click opens a keyboard-navigable menu.
	waitFor(t, app, 8*time.Second, "renamed entry listed", func() bool {
		for _, e := range app.visibleEntries(app.activeTab()) {
			if e.Name == "renamed.txt" {
				return true
			}
		}
		return false
	})
	var target Entry
	for _, e := range app.visibleEntries(app.activeTab()) {
		if e.Name == "renamed.txt" {
			target = e
		}
	}
	app.rowContextMenu(target)
	if app.overlayID != "context_menu" || len(app.menuRows) < 2 {
		t.Fatalf("context menu did not open with rows (overlay=%q rows=%d)", app.overlayID, len(app.menuRows))
	}
	if app.menuIndex != 0 || !IsChecked(app.menuRows[0]) {
		t.Fatal("context menu first row is not highlighted")
	}
	sendKey(app, keyDown, 0)
	if app.menuIndex != 1 || !IsChecked(app.menuRows[1]) || IsChecked(app.menuRows[0]) {
		t.Fatalf("ArrowDown did not move menu highlight: index=%d", app.menuIndex)
	}
	sendKey(app, keyUp, 0)
	if app.menuIndex != 0 {
		t.Fatalf("ArrowUp did not move menu highlight back: index=%d", app.menuIndex)
	}
	sendKey(app, keyEscape, 0)
	if app.overlay != nil {
		t.Fatal("Escape did not close context menu")
	}

	// Arrow to "Open in new tab" (index 1) and activate it.
	app.rowContextMenu(target)
	sendKey(app, keyDown, 0)
	beforeTabs := len(app.activePane().Tabs)
	sendKey(app, keyReturn, 0)
	if app.overlay != nil {
		t.Fatal("menu did not close after Enter")
	}
	if got := len(app.activePane().Tabs); got != beforeTabs+1 {
		t.Fatalf("tabs after Open in new tab = %d, want %d", got, beforeTabs+1)
	}

	// View menu is also keyboard operable.
	btn := app.w("view_mode_btn")
	app.handleUIEvent(uiEvent{Name: "on_open_view_menu", Target: btn})
	if app.overlayID != "context_menu" {
		t.Fatal("view menu did not open")
	}
	sendKey(app, keyDown, 0) // List -> Details
	sendKey(app, keyReturn, 0)
	if app.overlay != nil {
		t.Fatal("view menu stayed open after Enter")
	}
	if mode := app.activeTab().ViewMode; mode != "details" {
		t.Fatalf("view mode after keyboard menu = %q, want details", mode)
	}

	// Command palette: Ctrl+K focuses its input; typing filters; arrows select; Enter runs.
	sendKey(app, 'k', modCtrl)
	if app.overlayID != "command_palette" || app.overlay == nil {
		t.Fatal("Ctrl+K did not open command palette")
	}
	if app.keyFocus != app.overlay.Obj("cp_input") {
		t.Fatal("palette input was not focused")
	}
	typeText(app, "new tab")
	app.refreshPalette("new tab")
	if len(app.paletteRows) == 0 {
		t.Fatal("palette filter returned no rows")
	}
	if !IsChecked(app.paletteRows[0]) {
		t.Fatal("palette first row is not highlighted")
	}
	beforeTabs = len(app.activePane().Tabs)
	sendKey(app, keyReturn, 0)
	if got := len(app.activePane().Tabs); got != beforeTabs+1 {
		t.Fatalf("palette Enter did not run New Tab: tabs=%d want %d", got, beforeTabs+1)
	}
	if app.overlay != nil {
		t.Fatal("palette stayed open after run")
	}
}

func TestFileKeyboardNavigationAndCustomBindings(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	vis := app.visibleEntries(app.activeTab())
	if len(vis) < 4 {
		t.Fatalf("expected at least 4 entries, got %d", len(vis))
	}
	sendKey(app, keyDown, 0)
	if got := app.selectedPrimary(); got != vis[0].Path {
		t.Fatalf("Down selected %q, want %q", got, vis[0].Path)
	}
	sendKey(app, keyDown, 0)
	if got := app.selectedPrimary(); got != vis[1].Path {
		t.Fatalf("second Down selected %q, want %q", got, vis[1].Path)
	}
	sendKey(app, keyDown, modShift)
	if got := len(app.selectedPaths()); got != 2 {
		t.Fatalf("Shift+Down selection count = %d, want 2", got)
	}
	sendKey(app, keyHome, 0)
	if got := app.selectedPrimary(); got != vis[0].Path {
		t.Fatalf("Home selected %q, want %q", got, vis[0].Path)
	}
	sendKey(app, keyEnd, 0)
	if got := app.selectedPrimary(); got != vis[len(vis)-1].Path {
		t.Fatalf("End selected %q, want %q", got, vis[len(vis)-1].Path)
	}

	// Typeahead selects by prefix.
	typeText(app, "beta")
	if got := app.selectedPrimary(); !strings.HasSuffix(got, "beta.jpg") {
		t.Fatalf("typeahead selected %q, want beta.jpg", got)
	}

	// Enter on a folder navigates into it; Alt+Up goes back.
	subIdx := -1
	for i, e := range vis {
		if e.Name == "subdir" {
			subIdx = i
			break
		}
	}
	if subIdx < 0 {
		t.Fatal("subdir missing")
	}
	app.selectIndex(subIdx, false)
	sendKey(app, keyReturn, 0)
	sub := filepath.Join(folder, "subdir")
	waitFor(t, app, 8*time.Second, "enter folder", func() bool {
		return app.currentDir() == sub
	})
	sendKey(app, keyUp, modAlt)
	waitFor(t, app, 8*time.Second, "alt-up back to folder", func() bool {
		return app.currentDir() == folder
	})

	// Custom shortcut bindings override the defaults.
	if app.settings == nil {
		app.settings = map[string]any{}
	}
	app.settings["shortcuts"] = map[string]any{
		"customBindings": map[string]any{"file.rename": "F4"},
	}
	waitFor(t, app, 8*time.Second, "folder listing after alt-up", func() bool {
		for _, e := range app.visibleEntries(app.activeTab()) {
			if e.Name == "alpha.jpg" {
				return true
			}
		}
		return false
	})
	vis = app.visibleEntries(app.activeTab())
	for i, e := range vis {
		if e.Name == "alpha.jpg" {
			app.selectIndex(i, false)
			break
		}
	}
	sendKey(app, keyF2, 0)
	if app.overlay != nil {
		t.Fatal("overridden F2 should no longer open rename")
	}
	sendKey(app, keyF4, 0)
	if app.overlayID != "text_prompt" {
		t.Fatalf("custom F4 did not open rename (overlay=%q)", app.overlayID)
	}
	sendKey(app, keyEscape, 0)
	if app.overlay != nil {
		t.Fatal("Escape did not close prompt")
	}

	// Ctrl+L focuses the address bar; typing + Enter navigates.
	sendKey(app, 'l', modCtrl)
	if app.addressMode != 1 || app.keyFocus != app.w("address_edit") {
		t.Fatal("Ctrl+L did not focus address bar")
	}
	typeText(app, sub)
	sendKey(app, keyReturn, 0)
	waitFor(t, app, 8*time.Second, "address bar navigation", func() bool {
		return app.currentDir() == sub
	})
	if app.addressMode != 0 {
		t.Fatal("address mode did not close after Enter")
	}
}

func TestTouchScrimFocusAndWheel(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	// Add enough files to make the list scrollable, then refresh.
	for i := 0; i < 48; i++ {
		name := filepath.Join(folder, "zz_extra_"+strings.Repeat("x", 2)+string(rune('A'+i%26))+string(rune('0'+i%10))+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app.refreshCurrent()
	waitFor(t, app, 8*time.Second, "extra files listed", func() bool {
		return len(app.visibleEntries(app.activeTab())) >= 50
	})
	app.setViewMode("list")
	app.pump()
	RuntimePump()
	UpdateLayout(app.ex.Root())
	ps := app.activePaneState()
	if ps == nil || ps.leaf == nil {
		t.Fatal("no active pane")
	}
	list := ps.leaf.Obj("file_list_scroll")
	if list == nil {
		t.Fatal("file_list_scroll missing")
	}
	x, y, w, h := ObjCoords(list)
	if w <= 0 || h <= 0 {
		t.Fatalf("bad list coords %dx%d", w, h)
	}
	before := ObjScrollY(list)
	app.handleSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelX: 0, WheelY: -3, X: x + w/2, Y: y + h/2})
	after := ObjScrollY(list)
	if after <= before {
		t.Fatalf("wheel did not scroll list: before=%d after=%d", before, after)
	}

	// Touch tap on a modal scrim dismisses it (after the open-click guard).
	app.openMessage("Sucuri", "touch scrim test")
	if app.overlayID != "message_box" {
		t.Fatal("message box did not open")
	}
	app.overlayOpenedAt = time.Now().Add(-time.Second)
	app.handleSDLEvent(sdlEvent{Kind: sdlKindTouch, Down: 1, X: 4, Y: 4})
	app.handleSDLEvent(sdlEvent{Kind: sdlKindTouch, Down: 0, X: 4, Y: 4})
	if app.overlay != nil {
		t.Fatal("touch on scrim did not close overlay")
	}

	// Focus traversal in dialogs: input -> Cancel -> OK, Enter activates OK.
	app.promptMkdir()
	if app.overlayID != "text_prompt" {
		t.Fatal("mkdir prompt did not open")
	}
	input := app.overlay.Obj("tp_input")
	if app.keyFocus != input {
		t.Fatal("prompt input not focused")
	}
	// Select-all + Backspace clears the field.
	typeText(app, "draft")
	if GetTextareaText(input) != "draft" {
		t.Fatalf("typed text = %q", GetTextareaText(input))
	}
	sendKey(app, 'a', modCtrl)
	sendKey(app, keyBackspace, 0)
	if got := GetTextareaText(input); got != "" {
		t.Fatalf("Ctrl+A Backspace did not clear: %q", got)
	}
	typeText(app, "focus_dir")
	sendKey(app, keyTab, 0)
	if app.keyFocus != app.overlay.Obj("tp_cancel") {
		t.Fatal("Tab did not focus Cancel")
	}
	sendKey(app, keyTab, 0)
	if app.keyFocus != app.overlay.Obj("tp_ok") {
		t.Fatal("Tab did not focus OK")
	}
	sendKey(app, keyReturn, 0)
	app.pump()
	waitFor(t, app, 8*time.Second, "mkdir via keyboard-focused OK", func() bool {
		st, err := os.Stat(filepath.Join(folder, "focus_dir"))
		return err == nil && st.IsDir()
	})

	// Settings screen receives focus and Escape closes it.
	app.openSettings()
	app.syncInputFocus()
	if app.keyFocus == nil {
		t.Fatal("settings did not get initial keyboard focus")
	}
	first := app.keyFocus
	sendKey(app, keyTab, 0)
	if app.keyFocus == first {
		t.Fatal("Tab did not move focus in settings")
	}
	sendKey(app, keyEscape, 0)
	if app.activeScreen != "explorer" {
		t.Fatalf("Escape did not close settings (screen=%q)", app.activeScreen)
	}
}
