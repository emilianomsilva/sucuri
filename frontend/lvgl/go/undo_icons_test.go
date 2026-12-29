package main

import "testing"

func TestCustomIconPackKeepsFullColorForUnsetKinds(t *testing.T) {
	app := &App{
		themeID: "catppuccin_mocha",
		settings: map[string]any{
			"appearance": map[string]any{
				"iconPack":         "custom",
				"iconColors":       map[string]any{"image": "#123456"},
				"typicalFileIcons": true,
			},
		},
	}
	// Kind with explicit override uses mono base + custom tint.
	_, _, imgAsset, typical := app.entryIconFields(Entry{Name: "photo.png"}, 40)
	if !typical || imgAsset != "ft_mono_image_40" {
		t.Fatalf("overridden image asset = %q (typical=%v), want ft_mono_image_40", imgAsset, typical)
	}
	if tint, opa := app.entryIconTint(Entry{Name: "photo.png"}); tint != "#123456" || opa <= 0 {
		t.Fatalf("overridden image tint = %q/%d, want #123456/>0", tint, opa)
	}
	// Kinds without explicit override keep crisp full-color 3D assets and no tint.
	_, _, pdfAsset, typical := app.entryIconFields(Entry{Name: "doc.pdf"}, 40)
	if !typical || pdfAsset != "ft_pdf_40" {
		t.Fatalf("unset pdf asset = %q (typical=%v), want ft_pdf_40", pdfAsset, typical)
	}
	if tint, opa := app.entryIconTint(Entry{Name: "doc.pdf"}); tint != "" || opa != 0 {
		t.Fatalf("unset pdf tint = %q/%d, want none", tint, opa)
	}
	_, _, txtAsset, _ := app.entryIconFields(Entry{Name: "notes.txt"}, 40)
	if txtAsset != "ft_text_40" {
		t.Fatalf("unset txt asset = %q, want ft_text_40", txtAsset)
	}
}

func TestUndoRedoStackAndCutState(t *testing.T) {
	app := &App{objs: map[string]Obj{}}
	var log []string
	app.pushUndo("first",
		func(*App) { log = append(log, "undo-1") },
		func(*App) { log = append(log, "redo-1") },
	)
	app.pushUndo("second",
		func(*App) { log = append(log, "undo-2") },
		func(*App) { log = append(log, "redo-2") },
	)
	app.performUndo()
	app.performRedo()
	app.performUndo()
	// New action clears redo branch.
	app.pushUndo("third",
		func(*App) { log = append(log, "undo-3") },
		func(*App) { log = append(log, "redo-3") },
	)
	if len(app.redoStack) != 0 {
		t.Fatalf("redoStack len = %d, want 0 after new push", len(app.redoStack))
	}
	app.performRedo()
	want := []string{"undo-2", "redo-2", "undo-2"}
	if len(log) != len(want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("log[%d] = %q, want %q", i, log[i], want[i])
		}
	}

	app.clipboard = []string{"/tmp/a.txt"}
	app.clipboardCut = true
	if !app.isCutPath("/tmp/a.txt") {
		t.Fatal("expected /tmp/a.txt to be marked cut")
	}
	if app.isCutPath("/tmp/b.txt") {
		t.Fatal("did not expect /tmp/b.txt to be marked cut")
	}
	app.clipboardCut = false
	if app.isCutPath("/tmp/a.txt") {
		t.Fatal("did not expect /tmp/a.txt to be cut after clearing clipboardCut")
	}
}
