package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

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
		"one_dark", "kanagawa", "github_light", "gruvbox_light",
		"solarized_dark", "everforest_dark",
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
		"one-dark", "kanagawa", "github-light", "gruvbox-light",
		"solarized-dark", "everforest-dark",
	}
	gotSettingsTheme := settingsDropdownDefs["set_theme"].Values
	for i := range wantSettingsTheme {
		if gotSettingsTheme[i] != wantSettingsTheme[i] {
			t.Errorf("settings theme[%d] = %q, want %q", i, gotSettingsTheme[i], wantSettingsTheme[i])
		}
	}
}

func TestThemePalettesMatchBuiltinJSON(t *testing.T) {
	path := filepath.Join("..", "ui", "themes", "builtins.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc struct {
		Themes map[string]map[string]any `json:"themes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if len(doc.Themes) != len(themePalettes) {
		t.Fatalf("builtins themes = %d, Go themePalettes = %d", len(doc.Themes), len(themePalettes))
	}
	for id, rawTheme := range doc.Themes {
		pal, ok := themePalettes[id]
		if !ok {
			t.Fatalf("Go themePalettes missing %q", id)
		}
		want := themePalette{
			asString(rawTheme["bg_base"], ""), asString(rawTheme["bg_surface"], ""),
			asString(rawTheme["bg_elevated"], ""), asString(rawTheme["bg_hover"], ""),
			asString(rawTheme["bg_selected"], ""), asString(rawTheme["border_subtle"], ""),
			asString(rawTheme["border_strong"], ""), asString(rawTheme["text_primary"], ""),
			asString(rawTheme["text_secondary"], ""), asString(rawTheme["text_muted"], ""),
			asString(rawTheme["accent"], ""), asString(rawTheme["accent_fg"], ""),
			asString(rawTheme["success"], ""), asString(rawTheme["warning"], ""),
			asString(rawTheme["danger"], ""), asString(rawTheme["scheme"], ""),
			asString(rawTheme["name"], ""),
		}
		if pal != want {
			t.Errorf("theme %s palette mismatch:\n got %#v\nwant %#v", id, pal, want)
		}
	}
	if len(themeOrder) != len(doc.Themes) {
		t.Fatalf("themeOrder = %d, builtins = %d", len(themeOrder), len(doc.Themes))
	}
	for _, id := range themeOrder {
		if _, ok := doc.Themes[id]; !ok {
			t.Errorf("themeOrder contains unknown theme %q", id)
		}
	}
	for _, id := range themeOrder {
		if _, ok := themePalettes[id]; !ok {
			t.Errorf("themeOrder theme %q missing from themePalettes", id)
		}
	}
}

func TestIconPacksUse3DAssets(t *testing.T) {
	cases := []struct {
		pack string
		name string
		dir  bool
		want string
	}{
		{"auto", "photo.png", false, "ft_image_20"},
		{"material", "photo.png", false, "ft_image_20"},
		{"neon", "photo.png", false, "ft_neon_image_20"},
		{"candy", "notes.txt", false, "ft_candy_text_20"},
		{"ocean", "subdir", true, "ft_ocean_folder_20"},
		{"mono", "photo.png", false, "ft_mono_image_20"},
		{"custom", "photo.png", false, "ft_mono_image_20"},
	}
	for _, tc := range cases {
		e := Entry{Name: tc.name, IsDir: tc.dir}
		if got := typeAssetForEntryPack(e, 20, tc.pack); got != tc.want {
			t.Errorf("typeAssetForEntryPack(%q, %q) = %q, want %q", tc.name, tc.pack, got, tc.want)
		}
	}
	app := &App{themeID: "catppuccin_mocha"}
	app.settings = map[string]any{"appearance": map[string]any{"iconPack": "neon"}}
	icon, _, asset, typical := app.entryIconFields(Entry{Name: "photo.png"}, 20)
	if !typical || asset != "ft_neon_image_20" || icon != "file_image" {
		t.Fatalf("neon icon fields = icon %q asset %q typical %v", icon, asset, typical)
	}
	if tint, opa := app.entryIconTint(Entry{Name: "photo.png"}); tint != "" || opa != 0 {
		t.Fatalf("neon tint = %q/%d, want none", tint, opa)
	}
	app.settings = map[string]any{"appearance": map[string]any{
		"iconPack": "custom", "iconColors": map[string]any{"image": "#123456"},
		"typicalFileIcons": true,
	}}
	_, _, asset, typical = app.entryIconFields(Entry{Name: "photo.png"}, 20)
	if !typical || asset != "ft_mono_image_20" {
		t.Fatalf("custom icon fields asset=%q typical=%v", asset, typical)
	}
	if tint, opa := app.entryIconTint(Entry{Name: "photo.png"}); tint != "#123456" || opa <= 0 {
		t.Fatalf("custom tint = %q/%d, want #123456", tint, opa)
	}
}
