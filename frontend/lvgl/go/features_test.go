package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupTestApp(t *testing.T) (*App, string, string) {
	t.Helper()
	root, _ := filepath.Abs("../../..")
	bridge := filepath.Join(root, "build", "backend", "go", "sucuri-bridge")
	if _, err := os.Stat(bridge); err != nil {
		t.Skipf("sucuri-bridge not built: %v", err)
	}
	td := t.TempDir()
	home := filepath.Join(td, "home")
	folder := filepath.Join(home, "folder")
	for _, d := range []string{home, folder, filepath.Join(folder, "subdir")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"alpha.jpg", "beta.jpg", "gamma.txt", "delta.jpg"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(td, "config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(td, "data"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(td, "cache"))
	os.Setenv("SUCURI_BRIDGE", bridge)
	app := NewApp(folder, true)
	waitFor(t, app, 8*time.Second, "initial listing", func() bool {
		vis := app.visibleEntries(app.activeTab())
		return len(vis) >= 4
	})
	return app, td, folder
}

func TestSplitPanesMenusAndDialogs(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	// View menu is anchored below the pressed button, not at a fixed corner.
	btn := app.w("view_mode_btn")
	if btn == nil {
		t.Fatal("view_mode_btn missing from pane template")
	}
	app.handleUIEvent(uiEvent{Name: "on_open_view_menu", Target: btn})
	if app.overlayID != "context_menu" || app.overlay == nil {
		t.Fatal("view menu did not open")
	}
	bx, by, bw, bh := ObjCoords(btn)
	px, py, pw, ph := ObjCoords(app.overlay.Obj("context_menu_panel"))
	if py < by+bh {
		t.Fatalf("view menu y=%d not below button bottom=%d (btn=%d,%d %dx%d panel=%d,%d %dx%d)",
			py, by+bh, bx, by, bw, bh, px, py, pw, ph)
	}
	if px+pw <= 0 || px > 1400 {
		t.Fatalf("view menu x=%d out of screen", px)
	}
	app.closeOverlay()

	// Pane appearance choice panel also opens below its button.
	colorBtn := app.w("pane_color_btn")
	app.handleUIEvent(uiEvent{Name: "on_open_pane_theme", Target: colorBtn})
	if app.overlayID != "pane_appearance" || app.overlay == nil {
		t.Fatal("pane appearance did not open")
	}
	cx, cy, cw, ch := ObjCoords(colorBtn)
	_, apy, _, _ := ObjCoords(app.overlay.Obj("pane_appearance_card"))
	if apy < cy+ch {
		t.Fatalf("pane appearance y=%d not below button bottom=%d", apy, cy+ch)
	}
	if cx+cw < 0 {
		t.Fatal("bad button coords")
	}
	app.closeOverlay()

	// Split vertically (side-by-side), verify two panes and independent navigation.
	app.handleUIEvent(uiEvent{Name: "on_split_vertical"})
	if len(app.allPanes()) != 2 {
		t.Fatalf("panes after split = %d, want 2", len(app.allPanes()))
	}
	if len(app.paneUI) != 2 {
		t.Fatalf("rendered pane states = %d, want 2", len(app.paneUI))
	}
	layout := app.layoutJSON()
	rootLayout, _ := layout["root"].(map[string]any)
	if asString(rootLayout["type"], "") != "split" || asString(rootLayout["orientation"], "") != "horizontal" {
		t.Fatalf("layout root = %#v", rootLayout)
	}
	panes := app.allPanes()
	if panes[0].ID == panes[1].ID {
		t.Fatal("split panes share id")
	}
	waitFor(t, app, 8*time.Second, "second pane listing", func() bool {
		return len(app.activeTab().Entries) >= 4
	})
	// First pane retains its state while second pane is active.
	if panes[0].activeTab().Path != folder {
		t.Fatalf("first pane path = %q", panes[0].activeTab().Path)
	}
	// Navigate the active (second) pane independently.
	sub := filepath.Join(folder, "subdir")
	app.navigateTo(sub, true)
	waitFor(t, app, 8*time.Second, "second pane navigation", func() bool {
		return app.activeTab().Path == sub && panes[0].activeTab().Path == folder
	})
	// Add a tab only to the active pane.
	app.handleUIEvent(uiEvent{Name: "on_tab_new"})
	if len(app.allPanes()[1].Tabs) != 2 {
		t.Fatalf("active pane tabs = %d, want 2", len(app.allPanes()[1].Tabs))
	}
	if len(app.allPanes()[0].Tabs) != 1 {
		t.Fatalf("other pane tabs = %d, want 1", len(app.allPanes()[0].Tabs))
	}
	// Close active pane -> collapses back to one pane.
	app.handleUIEvent(uiEvent{Name: "on_close_pane"})
	if len(app.allPanes()) != 1 || len(app.paneUI) != 1 {
		t.Fatalf("after close pane: panes=%d states=%d", len(app.allPanes()), len(app.paneUI))
	}

	// Split horizontally (stacked) and close via layout restore round-trip.
	app.handleUIEvent(uiEvent{Name: "on_split_horizontal"})
	if len(app.allPanes()) != 2 {
		t.Fatalf("panes after horizontal split = %d", len(app.allPanes()))
	}
	saved := app.layoutJSON()
	// Build a fresh layout event from the saved tree and ensure parsing restores it.
	app.restoreLayout(saved)
	if len(app.allPanes()) != 2 || len(app.paneUI) != 2 {
		t.Fatalf("restored panes=%d states=%d", len(app.allPanes()), len(app.paneUI))
	}
	waitFor(t, app, 8*time.Second, "restored listings", func() bool {
		for _, p := range app.allPanes() {
			if len(p.activeTab().Entries) == 0 {
				return false
			}
		}
		return true
	})

	// Settings spinbox updates the sidebar width in the UI and stored settings.
	app.openSettings()
	if app.settingsView == nil {
		t.Fatal("settings view missing")
	}
	sb := app.settingsView.Obj("set_sidebar_width")
	if sb == nil {
		t.Fatal("sidebar width spinbox missing")
	}
	SetSpinboxValue(sb, 240)
	app.handleUIEvent(uiEvent{Name: "on_settings_sidebar_width", Target: sb})
	if app.sidebarWidth != 240 {
		t.Fatalf("sidebarWidth = %d, want 240", app.sidebarWidth)
	}
	app.closeSettings()

	// Global finder debounce triggers ui.global_find through pump timers.
	if app.w("finder_input") == nil {
		t.Fatal("finder input missing")
	}
	SetTextareaText(app.w("finder_input"), "alpha.jpg")
	app.handleUIEvent(uiEvent{Name: "on_finder_query_changed", Target: app.w("finder_input")})
	waitFor(t, app, 8*time.Second, "global finder results", func() bool {
		for _, p := range app.finderHits {
			if strings.HasSuffix(p, "alpha.jpg") {
				return true
			}
		}
		return false
	})

	// Select matching dialog: live count and apply selection.
	app.focusPane(app.allPanes()[0].ID)
	app.openSelectMatching()
	if app.overlayID != "select_matching" || app.overlay == nil {
		t.Fatal("select matching dialog did not open")
	}
	SetTextareaText(app.overlay.Obj("sm_pattern"), "*.jpg")
	app.updateSelectMatchingCount()
	if lbl := GetLabelText(app.overlay.Obj("sm_count")); !strings.Contains(lbl, "3") {
		t.Fatalf("select matching count = %q", lbl)
	}
	app.applySelectMatching()
	if app.overlay != nil {
		t.Fatal("select matching did not close")
	}
	if got := len(app.activeTab().Selected); got != 3 {
		t.Fatalf("selected matches = %d, want 3", got)
	}

	// Batch rename preview computes steps without touching disk until apply.
	app.openBatchRename()
	if app.overlayID != "batch_rename" || app.overlay == nil {
		t.Fatal("batch rename dialog did not open")
	}
	SetTextareaText(app.overlay.Obj("br_pattern"), "{name}_x.{ext}")
	app.updateBatchRenamePreview()
	if len(app.batchRenameSteps) != 3 {
		t.Fatalf("batch rename steps = %d, want 3", len(app.batchRenameSteps))
	}
	app.closeOverlay()

	// Move/copy dialog populates places and dispatches transfer with chosen mode.
	app.openMoveCopy("move", app.selectedPaths())
	if app.overlayID != "move_copy" || app.overlay == nil {
		t.Fatal("move copy dialog did not open")
	}
	if len(app.dynOwners["movecopy"]) == 0 {
		t.Fatal("move copy places were not rendered")
	}
	app.closeOverlay()

	// Column chooser toggles + applies settings.
	app.openColumnChooser()
	if app.overlayID != "column_chooser" || app.overlay == nil {
		t.Fatal("column chooser did not open")
	}
	chk := app.overlay.Obj("cc_col_size")
	SetChecked(chk, false)
	app.handleUIEvent(uiEvent{Name: "on_cc_col_changed", Target: chk})
	app.applyColumnChooser()
	cols := asStringSlice(settingValueForTest(app, "layout", "listColumns"))
	if len(cols) != 2 || containsString(cols, "size") {
		t.Fatalf("listColumns after chooser = %v", cols)
	}
}

func settingValueForTest(a *App, section, key string) any {
	if a.settings == nil {
		return nil
	}
	return nestedVal(a.settings, section, key)
}

func TestTerminalPTYWiring(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()
	app.handleUIEvent(uiEvent{Name: "on_toggle_terminal"})
	if !app.showTerminal || !GetSubjectBool("show_terminal") {
		t.Fatal("terminal toggle did not show terminal subject")
	}
	if !app.termFocused {
		t.Fatal("terminal should grab keyboard focus when shown")
	}
	// Wait for the PTY shell prompt and send a command through SDL text/key events.
	app.ensurePTY()
	waitFor(t, app, 8*time.Second, "pty shell start", func() bool {
		return len(app.terminalRaw) > 0
	})
	marker := "sucuri_pty_ok_42"
	app.handleSDLEvent(sdlEvent{Kind: sdlKindText, Text: "echo " + marker + "\n"})
	waitFor(t, app, 8*time.Second, "pty command output", func() bool {
		return strings.Contains(app.terminalRaw, marker)
	})
	if _, err := os.Stat(filepath.Join(folder, "alpha.jpg")); err != nil {
		t.Fatal(err)
	}
	// Terminal resize request accepts computed rows/cols.
	app.syncPTYSize(true)
	if app.termCols <= 0 || app.termRows <= 0 {
		t.Fatalf("pty size = %dx%d", app.termCols, app.termRows)
	}
}
