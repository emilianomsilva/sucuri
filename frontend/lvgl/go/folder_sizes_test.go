package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testSizeForName(entries []Entry, name string) (Entry, bool) {
	for _, e := range entries {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

func findRowDetail(rows interface {
	Len() int
	Field(int, string) Obj
}, nameField string, names []string, detailField string) (string, bool) {
	for i := 0; i < rows.Len(); i++ {
		nameLbl := rows.Field(i, nameField)
		if nameLbl == nil {
			continue
		}
		name := GetLabelText(nameLbl)
		for _, want := range names {
			if name == want {
				return GetLabelText(rows.Field(i, detailField)), true
			}
		}
	}
	return "", false
}

func TestSizesShownInEveryView(t *testing.T) {
	td := t.TempDir()
	home := filepath.Join(td, "home")
	folder := filepath.Join(home, "folder")
	sub := filepath.Join(folder, "subdir")
	empty := filepath.Join(folder, "empty")
	for _, d := range []string{home, folder, sub, empty} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(folder, "file.txt"), "abc")
	write(filepath.Join(sub, "inner.txt"), "hello world")

	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(td, "config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(td, "data"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(td, "cache"))
	os.Unsetenv("SUCURI_BRIDGE")
	app := NewApp(folder, true)
	defer app.shutdown()

	waitFor(t, app, 8*time.Second, "folder sizes", func() bool {
		tb := app.activeTab()
		if tb == nil || len(tb.Entries) == 0 {
			return false
		}
		subEntry, ok1 := testSizeForName(tb.Entries, "subdir")
		emptyEntry, ok2 := testSizeForName(tb.Entries, "empty")
		return ok1 && ok2 && subEntry.SizeKnown && subEntry.Size == 11 && emptyEntry.SizeKnown && emptyEntry.Size == 0
	})

	// List view: size column includes files, empty folders and populated folders.
	app.setViewMode("list")
	if app.fileRows == nil || app.fileRows.Len() == 0 {
		t.Fatal("list rows not rendered")
	}
	checkFileRow := func(name, want string) {
		t.Helper()
		for i := 0; i < app.fileRows.Len(); i++ {
			if GetLabelText(app.fileRows.Field(i, "file_row_name")) == name {
				if got := GetLabelText(app.fileRows.Field(i, "file_row_size")); got != want {
					t.Errorf("list %s size = %q, want %q", name, got, want)
				}
				return
			}
		}
		t.Errorf("list row %s not found", name)
	}
	checkFileRow("subdir", "11 B")
	checkFileRow("empty", "0 B")
	checkFileRow("file.txt", "3 B")

	// Details view keeps the same size values.
	app.setViewMode("details")
	checkFileRow("subdir", "11 B")
	checkFileRow("empty", "0 B")
	checkFileRow("file.txt", "3 B")

	// Grid view: detail line under each item includes file and folder sizes.
	app.setViewMode("grid")
	if app.gridRows == nil || app.gridRows.Len() == 0 {
		t.Fatal("grid rows not rendered")
	}
	findRowDetail(app.gridRows, "grid_item_name", []string{"subdir", "empty", "file.txt"}, "grid_item_detail")
	for _, tc := range []struct{ name, want string }{{"subdir", "11 B"}, {"empty", "0 B"}, {"file.txt", "3 B"}} {
		got, ok := findRowDetail(app.gridRows, "grid_item_name", []string{tc.name}, "grid_item_detail")
		if !ok {
			t.Fatalf("grid row %s not found", tc.name)
		}
		if got != tc.want {
			t.Errorf("grid %s detail = %q, want %q", tc.name, got, tc.want)
		}
	}

	// Tree view: root rows show sizes, and expanding a folder shows child file sizes.
	app.setViewMode("tree")
	if app.fileTreeRows == nil || app.fileTreeRows.Len() < 3 {
		t.Fatalf("tree rows = %v", app.fileTreeRows)
	}
	for _, tc := range []struct{ name, want string }{{"subdir", "11 B"}, {"empty", "0 B"}, {"file.txt", "3 B"}} {
		got, ok := findRowDetail(app.fileTreeRows, "tree_row_name", []string{tc.name}, "tree_row_detail")
		if !ok {
			t.Fatalf("tree row %s not found", tc.name)
		}
		if got != tc.want {
			t.Errorf("tree %s detail = %q, want %q", tc.name, got, tc.want)
		}
	}
	app.fileTreeExpand[sub] = true
	app.requestTree(sub)
	waitFor(t, app, 8*time.Second, "expanded child tree row", func() bool {
		if app.fileTreeRows == nil {
			return false
		}
		for i := 0; i < app.fileTreeRows.Len(); i++ {
			if GetLabelText(app.fileTreeRows.Field(i, "tree_row_name")) == "inner.txt" {
				return true
			}
		}
		return false
	})
	if got, ok := findRowDetail(app.fileTreeRows, "tree_row_name", []string{"inner.txt"}, "tree_row_detail"); !ok || got != "11 B" {
		t.Errorf("tree inner.txt detail = %q ok=%v, want 11 B", got, ok)
	}

	// Columns view: each column entry shows its size.
	app.setViewMode("columns")
	if len(app.columnEntries) == 0 {
		t.Fatal("columns entries not rendered")
	}
	cols := app.columnEntries[len(app.columnEntries)-1]
	for _, tc := range []struct{ name, want string }{{"subdir", "11 B"}, {"empty", "0 B"}, {"file.txt", "3 B"}} {
		got, ok := findRowDetail(cols, "column_entry_label", []string{tc.name}, "column_entry_detail")
		if !ok {
			t.Fatalf("column row %s not found", tc.name)
		}
		if got != tc.want {
			t.Errorf("columns %s detail = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFolderSizeDisplayModes(t *testing.T) {
	app := &App{
		settings: map[string]any{
			"layout":      map[string]any{"showFolderSizes": true},
			"performance": map[string]any{"folderSizeMode": "on_demand"},
		},
		sizeUnit: "iec",
	}
	dir := Entry{Name: "dir", Path: "/tmp/dir", IsDir: true}
	if got := app.entryDetail(dir); got != "—" {
		t.Fatalf("on-demand unknown folder detail = %q, want —", got)
	}
	app.folderSizeCache = map[string]uint64{"/tmp/dir": 0}
	app.folderSizeKnown = map[string]bool{"/tmp/dir": true}
	if got := app.entryDetail(dir); got != "0 B" {
		t.Fatalf("known zero folder detail = %q, want 0 B", got)
	}
	app.settings = map[string]any{
		"layout":      map[string]any{"showFolderSizes": true},
		"performance": map[string]any{"folderSizeMode": "always"},
	}
	unknown := Entry{Name: "other", Path: "smb://server/share/dir", IsDir: true}
	if got := app.entryDetail(unknown); got != "…" {
		t.Fatalf("pending auto folder detail = %q, want …", got)
	}
	app.settings = map[string]any{"layout": map[string]any{"showFolderSizes": false}}
	if got := app.entryDetail(dir); got != "" {
		t.Fatalf("disabled folder sizes detail = %q, want empty", got)
	}
	if got := app.entryDetail(Entry{Name: "file", Size: 3}); got != "3 B" {
		t.Fatalf("file detail with folder sizes disabled = %q, want 3 B", got)
	}
}
