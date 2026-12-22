package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitFor(t *testing.T, app *App, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		app.pump()
		RuntimePump()
		if cond() {
			return
		}
		RuntimeDelay(5)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestMain(m *testing.M) {
	if !RuntimeInitHeadless(1024, 768) {
		os.Exit(1)
	}
	code := m.Run()
	RuntimeShutdown()
	os.Exit(code)
}

func TestGeneratedSidecarWiring(t *testing.T) {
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
	write(filepath.Join(folder, ".hidden.txt"), "hidden\n")
	write(filepath.Join(sub, "inner.txt"), "inner\n")

	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(td, "config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(td, "data"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(td, "cache"))
	os.Setenv("SUCURI_BRIDGE", bridge)

	app := NewApp(folder, true)
	defer app.shutdown()

	tab := app.activeTab()
	if tab == nil {
		t.Fatal("no active tab")
	}
	waitFor(t, app, 8*time.Second, "initial listing", func() bool {
		t := app.activeTab()
		for _, e := range t.Entries {
			if e.Name == "visible.txt" {
				return true
			}
		}
		return false
	})

	if app.fileRows == nil || app.fileRows.Len() < 2 {
		t.Fatalf("expected rendered file rows, got %v", app.fileRows)
	}
	foundRendered := false
	for i := 0; i < app.fileRows.Len(); i++ {
		if app.fileRows.NameText(i) == "visible.txt" {
			foundRendered = true
		}
	}
	if !foundRendered {
		t.Fatal("template file_row did not render visible.txt label")
	}
	if len(app.sidebarHits) == 0 {
		t.Fatal("sidebar templates did not render any clickable rows")
	}

	// Select the rendered row through the same handler used by generated callbacks.
	vis := app.visibleEntries(app.activeTab())
	idx := -1
	for i := range vis {
		if vis[i].Name == "visible.txt" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("visible.txt missing from visible entries")
	}
	app.handleRowClick(idx, false)
	if !app.activeTab().Selected[filepath.Join(folder, "visible.txt")] {
		t.Fatal("row click did not select visible.txt")
	}

	// Reactive subject toggle must re-list with hidden files and re-render rows.
	app.handleUIEvent(uiEvent{Name: "on_toggle_hidden"})
	waitFor(t, app, 8*time.Second, "hidden listing", func() bool {
		for _, e := range app.activeTab().Entries {
			if e.Name == ".hidden.txt" {
				return true
			}
		}
		return false
	})
	hiddenRendered := false
	for i := 0; i < app.fileRows.Len(); i++ {
		if app.fileRows.NameText(i) == ".hidden.txt" {
			hiddenRendered = true
		}
	}
	if !hiddenRendered {
		t.Fatal("hidden row template did not render after toggle")
	}

	// Tabs are generated template rows.
	app.handleUIEvent(uiEvent{Name: "on_tab_new"})
	if len(app.activePane().Tabs) != 2 {
		t.Fatalf("expected 2 tabs, got %d", len(app.activePane().Tabs))
	}
	if app.tabRows == nil || app.tabRows.Len() != 2 {
		t.Fatal("tab templates were not rendered")
	}
	app.handleUIEvent(uiEvent{Name: "on_tab_close"})
	if len(app.activePane().Tabs) != 1 {
		t.Fatalf("expected 1 tab after close, got %d", len(app.activePane().Tabs))
	}

	// Breadcrumb template navigation.
	app.navigateTo(sub, true)
	waitFor(t, app, 8*time.Second, "subdir listing", func() bool {
		for _, e := range app.activeTab().Entries {
			if e.Name == "inner.txt" {
				return true
			}
		}
		return false
	})
	if app.crumbRows == nil || app.crumbRows.Len() < 2 {
		t.Fatal("breadcrumb templates were not rendered")
	}

	// Command palette overlay is generated from JSON with handle lookup.
	app.handleUIEvent(uiEvent{Name: "on_open_palette"})
	if app.overlay == nil || app.overlayID != "command_palette" {
		t.Fatal("command palette overlay did not open")
	}
	if app.overlay.Obj("cp_input") == nil || app.overlay.Obj("cp_list") == nil {
		t.Fatal("overlay handle lookup failed")
	}
	app.closeOverlay()

	// Context menu overlay uses generated action_row templates.
	app.rowContextMenu(app.visibleEntries(app.activeTab())[0])
	if app.overlay == nil || app.overlayID != "context_menu" {
		t.Fatal("context menu overlay did not open")
	}
	if app.overlay.Obj("context_menu_panel") == nil || len(app.dynOwners["context"]) == 0 {
		t.Fatal("context menu template rows were not rendered")
	}
	app.closeOverlay()

	// Settings screen handles are also generated and looked up by JSON id.
	app.openSettings()
	if app.activeScreen != "settings" || app.settingsView == nil || app.settingsView.Obj("set_header") == nil {
		t.Fatal("settings screen did not open with generated handles")
	}
	app.closeSettings()
	if app.activeScreen != "explorer" {
		t.Fatal("closing settings did not return to explorer")
	}

	// Prompt overlay + fs.mutate round trip creates a directory.
	app.navigateTo(folder, true)
	waitFor(t, app, 8*time.Second, "folder listing", func() bool {
		return len(app.activeTab().Entries) > 0 && app.activeTab().Path == folder
	})
	app.promptMkdir()
	if app.overlay == nil || app.overlayID != "text_prompt" {
		t.Fatal("text prompt overlay did not open")
	}
	SetTextareaText(app.overlay.Obj("tp_input"), "created_by_go_test")
	app.handleUIEvent(uiEvent{Name: "on_text_prompt_ok"})
	created := filepath.Join(folder, "created_by_go_test")
	waitFor(t, app, 8*time.Second, "mkdir mutation", func() bool {
		st, err := os.Stat(created)
		return err == nil && st.IsDir()
	})

	if !strings.Contains(app.currentDir(), "folder") {
		t.Fatalf("unexpected current dir %q", app.currentDir())
	}
}
