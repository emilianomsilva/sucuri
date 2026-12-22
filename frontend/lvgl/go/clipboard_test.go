package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyPathWritesCurrentAndSelectedPaths(t *testing.T) {
	origSet := clipboardSetText
	origGet := clipboardGetText
	defer func() {
		clipboardSetText = origSet
		clipboardGetText = origGet
	}()
	var copied []string
	clipboardSetText = func(text string) bool {
		copied = append(copied, text)
		return true
	}

	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	// No selection: copy the current directory.
	app.copyPathToClipboard()
	if len(copied) != 1 || copied[0] != folder {
		t.Fatalf("copy path (no selection) = %q, want %q", copied, folder)
	}

	// Selected file: copy its full path, including through the toolbar event.
	vis := app.visibleEntries(app.activeTab())
	idx := -1
	for i, e := range vis {
		if e.Name == "alpha.jpg" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("alpha.jpg missing from listing")
	}
	app.handleRowClick(idx, false)
	app.handleUIEvent(uiEvent{Name: "on_copy_path"})
	want := filepath.Join(folder, "alpha.jpg")
	if len(copied) != 2 || copied[1] != want {
		t.Fatalf("copy path event = %q, want %q", copied, want)
	}

	// Multiple selected paths are newline separated.
	app.selectPaths([]string{
		filepath.Join(folder, "alpha.jpg"),
		filepath.Join(folder, "gamma.txt"),
	})
	app.handleUIEvent(uiEvent{Name: "on_file_copy_path"})
	if len(copied) != 3 {
		t.Fatalf("copy path calls = %d, want 3", len(copied))
	}
	if got := copied[2]; !strings.Contains(got, "alpha.jpg") || !strings.Contains(got, "gamma.txt") ||
		!strings.Contains(got, "\n") {
		t.Fatalf("multi-path clipboard = %q", got)
	}
}

func TestCopyPathReportsFailure(t *testing.T) {
	origSet := clipboardSetText
	defer func() { clipboardSetText = origSet }()
	clipboardSetText = func(string) bool { return false }

	app, _, _ := setupTestApp(t)
	defer app.shutdown()
	app.bridge = nil
	app.copyPathToClipboard()
	if app.toastMsg != "Copy path failed" {
		t.Fatalf("toast = %q, want Copy path failed", app.toastMsg)
	}
}
