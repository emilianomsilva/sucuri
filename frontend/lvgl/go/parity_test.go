package main

import "testing"

func TestQtParityIconMappings(t *testing.T) {
	commands := map[string]string{
		"nav.back":        "chevron_left",
		"nav.up":          "arrow_up",
		"file.rename":     "file_text",
		"file.cut":        "scissors",
		"file.delete":     "alert",
		"file.properties": "info",
		"tools.quicklook": "eye",
		"view.grid":       "grid",
		"view.columns":    "columns",
		"split.vertical":  "split_v",
		"view.tree":       "tree",
		"gvfs.connect":    "command",
	}
	for id, want := range commands {
		if got := commandIconName(id, ""); got != want {
			t.Errorf("commandIconName(%q) = %q, want %q", id, got, want)
		}
	}

	cases := []struct {
		name     string
		isDir    bool
		kind     string
		icon     string
		fileType string
		label    string
		asset    string
	}{
		{"photo.PNG", false, "image", "file_image", "image", "Image", "ft_image_20"},
		{"song.flac", false, "audio", "file_audio", "audio", "Audio", "ft_audio_20"},
		{"app.go", false, "code", "file_code", "code", "Code", "ft_code_20"},
		{"README.md", false, "code", "file_code", "markdown", "Text", "ft_markdown_20"},
		{"doc.pdf", false, "pdf", "file_text", "pdf", "PDF document", "ft_pdf_20"},
		{"sheet.xlsx", false, "sheet", "table", "excel", "Spreadsheet", "ft_excel_20"},
		{"archive.tar.gz", false, "archive", "file_archive", "archive", "Archive", "ft_archive_20"},
		{"run.AppImage", false, "exec", "terminal", "exec", "APPIMAGE file", "ft_exec_20"},
		{"notes.txt", false, "text", "file_text", "text", "Text", "ft_text_20"},
		{"font.ttf", false, "file", "file", "font", "TTF file", "ft_font_20"},
		{"unknown.bin", false, "exec", "terminal", "exec", "BIN file", "ft_exec_20"},
		{"whatever.zzz", false, "file", "file", "generic", "ZZZ file", "ft_generic_20"},
		{"subdir", true, "folder", "folder", "generic", "Folder", "ft_folder_20"},
	}
	for _, tc := range cases {
		e := Entry{Name: tc.name, IsDir: tc.isDir}
		if got := kindForEntry(e); got != tc.kind {
			t.Errorf("%s kind = %q, want %q", tc.name, got, tc.kind)
		}
		if got := iconForEntry(e); got != tc.icon {
			t.Errorf("%s icon = %q, want %q", tc.name, got, tc.icon)
		}
		if got := fileTypeForName(tc.name); got != tc.fileType {
			t.Errorf("%s fileType = %q, want %q", tc.name, got, tc.fileType)
		}
		if got := formatTypeLabel(e); got != tc.label {
			t.Errorf("%s label = %q, want %q", tc.name, got, tc.label)
		}
		if got := typeAssetForEntry(e, 20); got != tc.asset {
			t.Errorf("%s asset = %q, want %q", tc.name, got, tc.asset)
		}
	}

	pal := themePalettes["catppuccin_mocha"]
	app := &App{themeID: "catppuccin_mocha"}
	if got := app.iconColorForEntry(Entry{Name: "photo.png"}); got != "#34d399" {
		t.Errorf("auto hue color = %q, want #34d399", got)
	}
	if got := app.iconColorForEntry(Entry{Name: "subdir", IsDir: true}); got != "#38bdf8" {
		t.Errorf("folder color = %q, want #38bdf8", got)
	}
	app.settings = map[string]any{"appearance": map[string]any{"iconPack": "mono"}}
	if got := app.iconColorForEntry(Entry{Name: "photo.png"}); got != pal.TextMuted {
		t.Errorf("mono color = %q, want %q", got, pal.TextMuted)
	}
	app.settings = map[string]any{"appearance": map[string]any{
		"iconPack": "custom", "iconColors": map[string]any{"image": "#123456"},
	}}
	if got := app.iconColorForEntry(Entry{Name: "photo.png"}); got != "#123456" {
		t.Errorf("custom color = %q, want #123456", got)
	}
}

func TestQtParityPaneAppearance(t *testing.T) {
	app := &App{themeID: "catppuccin_mocha", paneMode: "inherit"}
	base, surface, border, accent, bw := app.paneAppearanceColors()
	if base != "#11111b" || surface != "#1e1e2e" || border != "#313244" || accent != "#89b4fa" || bw != 0 {
		t.Fatalf("inherit colors = %q %q %q %q width=%d", base, surface, border, accent, bw)
	}

	app.paneMode = "accent"
	app.paneAccent = "#3b82f6"
	app.paneTint = 8
	base, surface, border, accent, bw = app.paneAppearanceColors()
	if base != "#141a2d" || surface != "#212740" || border != "#323c5b" || accent != "#3b82f6" || bw != 2 {
		t.Fatalf("accent colors = %q %q %q %q width=%d", base, surface, border, accent, bw)
	}

	app.paneMode = "theme"
	app.paneThemeID = "tokyo_night"
	base, surface, border, accent, bw = app.paneAppearanceColors()
	if base != "#1a1b26" || surface != "#24283b" || border != "#292e42" || accent != "#7aa2f7" || bw != 2 {
		t.Fatalf("theme colors = %q %q %q %q width=%d", base, surface, border, accent, bw)
	}

	wantOrder := []string{
		"catppuccin_mocha", "catppuccin_latte", "nord", "dracula",
		"tokyo_night", "gruvbox", "solarized_light", "rose_pine",
	}
	if len(themeOrder) != len(wantOrder) {
		t.Fatalf("themeOrder len = %d, want %d", len(themeOrder), len(wantOrder))
	}
	for i := range wantOrder {
		if themeOrder[i] != wantOrder[i] {
			t.Errorf("themeOrder[%d] = %q, want %q", i, themeOrder[i], wantOrder[i])
		}
	}
	wantSettingsTheme := []string{
		"catppuccin-mocha", "catppuccin-latte", "nord", "dracula",
		"tokyo-night", "gruvbox", "solarized-light", "rose-pine",
	}
	gotSettingsTheme := settingsDropdownDefs["set_theme"].Values
	for i := range wantSettingsTheme {
		if gotSettingsTheme[i] != wantSettingsTheme[i] {
			t.Errorf("settings theme[%d] = %q, want %q", i, gotSettingsTheme[i], wantSettingsTheme[i])
		}
	}
}
