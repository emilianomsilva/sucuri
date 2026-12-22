package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func jsonFirstLabelText(node map[string]any) string {
	children, _ := node["children"].([]any)
	for _, raw := range children {
		child, ok := raw.(map[string]any)
		if !ok || child["kind"] != "label" {
			continue
		}
		props, _ := child["properties"].(map[string]any)
		if txt, ok := props["text"].(string); ok {
			return txt
		}
	}
	return ""
}

func jsonAccessibleLabel(node map[string]any) string {
	input, _ := node["input"].(map[string]any)
	label, _ := input["accessible_label"].(string)
	return strings.TrimSpace(label)
}

func hasWordChar(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return true
		}
	}
	return false
}

func TestShortcutCatalogMatchesSettingsListAndButtonMetadata(t *testing.T) {
	root, _ := filepath.Abs("../../..")
	uiFiles := []string{
		"frontend/lvgl/ui/screens/settings.json",
		"frontend/lvgl/ui/screens/explorer.json",
		"frontend/lvgl/ui/templates/dynamic.json",
		"frontend/lvgl/ui/overlays/dialogs.json",
		"frontend/lvgl/ui/overlays/pane_appearance.json",
		"frontend/lvgl/ui/overlays/tooltip.json",
		"frontend/lvgl/ui/components/chrome.json",
	}
	settingsButtons := map[string]map[string]any{}
	nodesByID := map[string]map[string]any{}
	var allButtons []map[string]any
	var walk func(any)
	walk = func(node any) {
		switch n := node.(type) {
		case map[string]any:
			if id, ok := n["id"].(string); ok && id != "" {
				nodesByID[id] = n
			}
			if n["kind"] == "button" {
				allButtons = append(allButtons, n)
				if id, ok := n["id"].(string); ok && strings.HasPrefix(id, "sc_") && strings.HasSuffix(id, "_btn") {
					settingsButtons[id] = n
				}
			}
			for _, v := range n {
				walk(v)
			}
		case []any:
			for _, v := range n {
				walk(v)
			}
		}
	}
	for _, rel := range uiFiles {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		walk(doc)
	}

	// Every catalog shortcut (including secondary/alternate bindings and the
	// filter shortcut) must have a Settings row and a record handler mapping.
	if len(settingsButtons) != len(shortcutCatalog) {
		t.Fatalf("settings shortcut buttons = %d, catalog = %d", len(settingsButtons), len(shortcutCatalog))
	}
	if len(settingsShortcutButtons) != len(shortcutCatalog) {
		t.Fatalf("settingsShortcutButtons = %d, catalog = %d", len(settingsShortcutButtons), len(shortcutCatalog))
	}
	listed := map[string]bool{}
	for _, id := range settingsShortcutButtons {
		listed[id] = true
	}
	for _, def := range shortcutCatalog {
		btnID := shortcutButtonID(def.ID)
		if !listed[btnID] {
			t.Errorf("shortcut %s button %s missing from settingsShortcutButtons", def.ID, btnID)
		}
		if shortcutActionByButton[btnID] != def.ID {
			t.Errorf("button mapping %s -> %q, want %s", btnID, shortcutActionByButton[btnID], def.ID)
		}
		btn, ok := settingsButtons[btnID]
		if !ok {
			t.Errorf("shortcut %s button %s missing from settings JSON", def.ID, btnID)
			continue
		}
		acc := jsonAccessibleLabel(btn)
		if !strings.HasPrefix(acc, "Record shortcut: ") {
			t.Errorf("shortcut %s button accessible label = %q", def.ID, acc)
		}
		if got := jsonFirstLabelText(btn); got != def.Seq {
			t.Errorf("shortcut %s default label = %q, want %q", def.ID, got, def.Seq)
		}
		clearID := strings.TrimSuffix(btnID, "_btn") + "_clear"
		clearNode, ok := nodesByID[clearID]
		if !ok {
			t.Errorf("shortcut %s clear button %s missing", def.ID, clearID)
		} else if !strings.HasPrefix(jsonAccessibleLabel(clearNode), "Reset shortcut: ") {
			t.Errorf("shortcut %s clear accessible label = %q", def.ID, jsonAccessibleLabel(clearNode))
		}
		conflictID := strings.TrimSuffix(btnID, "_btn") + "_conflict"
		if _, ok := nodesByID[conflictID]; !ok {
			t.Errorf("shortcut %s conflict label %s missing", def.ID, conflictID)
		}
	}

	// Every button across all UI JSON files must expose hover text either via
	// input.accessible_label or its visible label. Icon-only buttons must set
	// an explicit accessible label.
	for _, btn := range allButtons {
		acc := jsonAccessibleLabel(btn)
		label := strings.TrimSpace(jsonFirstLabelText(btn))
		if acc == "" && label == "" {
			t.Errorf("button %v has neither accessible_label nor label text", btn["id"])
		}
		if acc == "" && label != "" && !hasWordChar(label) {
			t.Errorf("icon-only button %v label %q lacks accessible_label", btn["id"], label)
		}
	}
}

func TestSettingsShortcutRecordClearProfileAndConflicts(t *testing.T) {
	app, _, _ := setupTestApp(t)
	defer app.shutdown()
	app.openSettings()

	if app.settingsView == nil {
		t.Fatal("settings view missing")
	}
	// Every settings shortcut button must map back to its catalog action.
	for _, def := range shortcutCatalog {
		btn := app.settingsView.Obj(shortcutButtonID(def.ID))
		if btn == nil {
			t.Fatalf("missing settings button for %s", def.ID)
		}
		app.recordingShortcut = ""
		if !app.handleSettingsTemplateEvent("on_shortcut_record", btn) {
			t.Fatalf("record handler rejected %s", def.ID)
		}
		if app.recordingShortcut != def.ID {
			t.Fatalf("record button %s set action %q, want %s", shortcutButtonID(def.ID), app.recordingShortcut, def.ID)
		}
	}
	app.recordingShortcut = ""

	// Recording a custom chord updates the binding, visible label, clear button,
	// and actual key handling; clearing restores the default.
	btn := app.settingsView.Obj("sc_file_rename_btn")
	clear := app.settingsView.Obj("sc_file_rename_clear")
	if btn == nil || clear == nil {
		t.Fatal("rename shortcut widgets missing")
	}
	if got := ChildLabelText(btn); got != "F2" {
		t.Fatalf("default rename label = %q", got)
	}
	if !IsHidden(clear) {
		t.Fatal("clear button should start hidden")
	}
	app.handleSettingsTemplateEvent("on_shortcut_record", btn)
	if app.recordingShortcut != "file.rename" {
		t.Fatalf("rename recording action = %q", app.recordingShortcut)
	}
	sendKey(app, keyF4, 0)
	if got, _ := mapLookupString(app.customShortcutBindings(), "file.rename"); got != "F4" {
		t.Fatalf("recorded binding = %q, want F4", got)
	}
	if got := ChildLabelText(btn); got != "F4" {
		t.Fatalf("recorded label = %q", got)
	}
	if IsHidden(clear) {
		t.Fatal("clear button stayed hidden after recording")
	}
	if id, ok := app.matchShortcut(sdlEvent{Kind: sdlKindKey, Sym: keyF4, Down: 1}); !ok || id != "file.rename" {
		t.Fatalf("F4 matched %q,%v, want file.rename", id, ok)
	}
	if id, ok := app.matchShortcut(sdlEvent{Kind: sdlKindKey, Sym: keyF2, Down: 1}); ok && id == "file.rename" {
		t.Fatal("old F2 binding still matches after recording F4")
	}
	app.handleSettingsTemplateEvent("on_shortcut_clear", clear)
	if _, ok := mapLookupString(app.customShortcutBindings(), "file.rename"); ok {
		t.Fatal("clear handler left custom file.rename binding")
	}
	if got := ChildLabelText(btn); got != "F2" {
		t.Fatalf("label after clear = %q, want F2", got)
	}
	if !IsHidden(clear) {
		t.Fatal("clear button should be hidden after clearing")
	}
	if id, ok := app.matchShortcut(sdlEvent{Kind: sdlKindKey, Sym: keyF2, Down: 1}); !ok || id != "file.rename" {
		t.Fatalf("F2 after clear matched %q,%v", id, ok)
	}

	// Profile presets appear in the list and custom bindings override them.
	app.setSettingsChoice("shortcuts", "profile", "finder")
	app.updateShortcutLabels()
	trashBtn := app.settingsView.Obj("sc_file_trash_btn")
	if trashBtn == nil {
		t.Fatal("trash shortcut button missing")
	}
	if got := ChildLabelText(trashBtn); got != "Ctrl+Backspace" {
		t.Fatalf("finder profile trash label = %q", got)
	}
	app.handleSettingsTemplateEvent("on_shortcut_record", trashBtn)
	sendKey(app, keyF8, 0)
	if got := app.shortcutBinding("file.trash"); got != "F8" {
		t.Fatalf("custom binding should override profile: %q", got)
	}
	if got := ChildLabelText(trashBtn); got != "F8" {
		t.Fatalf("custom trash label = %q", got)
	}
	app.handleSettingsTemplateEvent("on_shortcut_clear", app.settingsView.Obj("sc_file_trash_clear"))
	if got := app.shortcutBinding("file.trash"); got != "Ctrl+Backspace" {
		t.Fatalf("cleared trash should fall back to profile: %q", got)
	}
	if got := ChildLabelText(trashBtn); got != "Ctrl+Backspace" {
		t.Fatalf("cleared trash label = %q", got)
	}

	// Duplicate chords flag both rows via the existing conflict labels.
	upBtn := app.settingsView.Obj("sc_nav_up_btn")
	upClear := app.settingsView.Obj("sc_nav_up_clear")
	upConflict := app.settingsView.Obj("sc_nav_up_conflict")
	backConflict := app.settingsView.Obj("sc_nav_back_conflict")
	app.handleSettingsTemplateEvent("on_shortcut_record", upBtn)
	sendKey(app, keyLeft, modAlt)
	if upConflict == nil || backConflict == nil {
		t.Fatal("conflict labels missing")
	}
	if IsHidden(upConflict) || IsHidden(backConflict) {
		t.Fatal("duplicate chord did not show conflict markers")
	}
	app.handleSettingsTemplateEvent("on_shortcut_clear", upClear)
	if !IsHidden(upConflict) || !IsHidden(backConflict) {
		t.Fatal("conflict markers stayed visible after clearing duplicate")
	}
}

func TestCatalogShortcutsAllHandledIncludingAliasesAndFilterSuppression(t *testing.T) {
	app, _, _ := setupTestApp(t)
	defer app.shutdown()

	cases := []struct {
		name string
		ev   sdlEvent
		want string
	}{
		{"F5", sdlEvent{Kind: sdlKindKey, Sym: keyF5, Down: 1}, "refresh"},
		{"Ctrl+R", sdlEvent{Kind: sdlKindKey, Sym: 'r', Mod: modCtrl, Down: 1}, "refresh.alt"},
		{"Ctrl+Shift+Z", sdlEvent{Kind: sdlKindKey, Sym: 'z', Mod: modCtrl | modShift, Down: 1}, "file.redo"},
		{"Ctrl+Y", sdlEvent{Kind: sdlKindKey, Sym: 'y', Mod: modCtrl, Down: 1}, "file.redoAlt"},
		{"/", sdlEvent{Kind: sdlKindKey, Sym: keySlash, Down: 1}, "nav.filter"},
	}
	for _, tc := range cases {
		id, ok := app.matchShortcut(tc.ev)
		if !ok || id != tc.want {
			t.Errorf("%s matched %q,%v, want %s", tc.name, id, ok, tc.want)
		}
	}

	// "/" is a plain-text key: the keydown must open the filter while the
	// accompanying SDL_TEXTINPUT must not insert a slash into the field.
	sendKey(app, keySlash, 0)
	if app.addressMode != 2 || app.keyFocus != app.w("filter_edit") {
		t.Fatalf("slash did not open filter: mode=%d focus=%v", app.addressMode, app.keyFocus)
	}
	filter := app.w("filter_edit")
	typeText(app, "/")
	if got := GetTextareaText(filter); got != "" {
		t.Fatalf("suppressed slash inserted into filter: %q", got)
	}
	typeText(app, "alpha")
	if got := GetTextareaText(filter); got != "alpha" {
		t.Fatalf("typing after filter shortcut = %q", got)
	}
	sendKey(app, keyEscape, 0)
	if app.addressMode != 0 {
		t.Fatalf("Escape did not clear filter mode: %d", app.addressMode)
	}

	// Rebinding the filter shortcut to F9 disables the literal-slash path in
	// favor of typeahead and F9 still works.
	if app.settings == nil {
		app.settings = map[string]any{}
	}
	app.setSettingsChoice("shortcuts", "customBindings", map[string]any{"nav.filter": "F9"})
	typeText(app, "/")
	if app.addressMode != 0 {
		t.Fatalf("rebound slash still opened filter (mode=%d)", app.addressMode)
	}
	sendKey(app, keyF9, 0)
	if app.addressMode != 2 {
		t.Fatalf("F9 did not open rebound filter (mode=%d)", app.addressMode)
	}
}

func runtimePumpAndLayout(root Obj) {
	RuntimePump()
	if root != nil {
		UpdateLayout(root)
	}
}

func TestHoverTooltipsForButtonsAndShortcutRows(t *testing.T) {
	app, _, _ := setupTestApp(t)
	defer app.shutdown()
	SetLanguage("en_US")
	app.syncInputFocus()
	RuntimePump()
	UpdateLayout(app.ex.Root())

	hover := func(obj Obj) {
		t.Helper()
		if obj == nil {
			t.Fatal("hover target missing")
		}
		x, y, w, h := ObjCoords(obj)
		if w <= 0 || h <= 0 {
			t.Fatalf("bad hover target coords: %dx%d", w, h)
		}
		app.handleMouseMove(x+w/2, y+h/2)
	}

	// Explorer toolbar button with an explicit accessible label.
	btn := app.w("btn_settings")
	if btn == nil {
		t.Fatal("btn_settings missing")
	}
	hover(btn)
	if app.tooltipOverlay == nil || !app.tooltipShown {
		t.Fatalf("tooltip not shown on hover (overlay=%v shown=%v)", app.tooltipOverlay, app.tooltipShown)
	}
	panel := app.tooltipOverlay.Obj("tooltip_panel")
	label := app.tooltipOverlay.Obj("tooltip_label")
	if IsHidden(panel) {
		t.Fatal("tooltip panel hidden while shown")
	}
	if got := GetLabelText(label); got != "Settings (Ctrl+,)" {
		t.Fatalf("settings button tooltip = %q", got)
	}

	// Leaving/unhovering hides it again.
	app.handleSDLEvent(sdlEvent{Kind: sdlKindLeave})
	if app.tooltipShown || !IsHidden(panel) {
		t.Fatal("tooltip did not hide on pointer leave")
	}

	// Settings screen: translation tags on accessible labels resolve at hover
	// time, and every shortcut record/clear button exposes a short tooltip.
	app.openSettings()
	runtimePumpAndLayout(app.settingsView.Obj("root"))
	hover(app.settingsView.Obj("set_nav_appearance"))
	if !app.tooltipShown {
		t.Fatal("settings nav tooltip not shown")
	}
	if got := GetLabelText(label); got != "Appearance" {
		t.Fatalf("settings nav tooltip = %q, want Appearance", got)
	}
	SetSubjectInt("settings_page", 4)
	RuntimePump()
	UpdateLayout(app.settingsView.Obj("root"))
	for _, def := range shortcutCatalog {
		btnID := shortcutButtonID(def.ID)
		b := app.settingsView.Obj(btnID)
		if b == nil {
			t.Fatalf("missing shortcut button %s", btnID)
		}
		want := "Record shortcut: " + def.Label
		if got := ObjName(b); got != want {
			t.Errorf("shortcut button %s name = %q, want %q", btnID, got, want)
		}
		if got := app.tooltipTextFor(b); got != want {
			t.Errorf("shortcut button %s tooltip = %q, want %q", btnID, got, want)
		}
		clear := app.settingsView.Obj(strings.TrimSuffix(btnID, "_btn") + "_clear")
		if clear == nil {
			t.Fatalf("missing shortcut clear button %s", btnID)
		}
		wantClear := "Reset shortcut: " + def.Label
		if got := ObjName(clear); got != wantClear {
			t.Errorf("shortcut clear %s name = %q, want %q", btnID, got, wantClear)
		}
		if got := app.tooltipTextFor(clear); got != wantClear {
			t.Errorf("shortcut clear %s tooltip = %q, want %q", btnID, got, wantClear)
		}
	}
	hover(app.settingsView.Obj("sc_nav_up_btn"))
	if !app.tooltipShown {
		t.Fatal("settings shortcut row tooltip not shown on hover")
	}
	if got := GetLabelText(label); got != "Record shortcut: Go Up" {
		t.Fatalf("settings shortcut tooltip = %q", got)
	}

	// Overlay buttons get tooltips too.
	app.openMessage("Sucuri", "tooltip test")
	RuntimePump()
	UpdateLayout(app.overlay.Obj("root"))
	hover(app.overlay.Obj("mb_ok"))
	if !app.tooltipShown {
		t.Fatal("overlay button tooltip not shown")
	}
	if got := strings.TrimSpace(GetLabelText(label)); got == "" {
		t.Fatal("overlay button tooltip text empty")
	}
	app.closeOverlay()
	if app.tooltipShown {
		t.Fatal("closing overlay did not hide tooltip")
	}
}
