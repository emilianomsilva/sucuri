package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func paletteColorFor(themeID, field string) string {
	raw, err := os.ReadFile(filepath.Join("..", "ui", "themes", "builtins.json"))
	if err != nil {
		return ""
	}
	var doc struct {
		Themes map[string]map[string]any `json:"themes"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return asString(doc.Themes[themeID][field], "")
}

func TestTabThemingIndependentAndPersistent(t *testing.T) {
	app, _, folder := setupTestApp(t)
	stopped := false
	defer func() {
		if !stopped {
			app.shutdown()
		}
	}()

	pane := app.activePane()
	// Add a second tab in the same pane.
	app.handleUIEvent(uiEvent{Name: "on_tab_new"})
	if len(pane.Tabs) != 2 {
		t.Fatalf("tabs after new = %d, want 2", len(pane.Tabs))
	}
	tab0, tab1 := pane.Tabs[0], pane.Tabs[1]
	tab1ID := tab1.ID

	// Right-click menu is the discoverable entry point for tab theming.
	anchor := app.tabRootObj(pane.ID, pane.Active)
	app.openTabContextMenu(pane.ID, pane.Active, anchor)
	if app.overlayID != "context_menu" || app.overlay == nil {
		t.Fatal("tab context menu did not open")
	}
	if len(app.menuItems) == 0 || !strings.Contains(app.menuItems[0].Label, "Tab theme") {
		t.Fatalf("tab context menu items = %#v", app.menuItems)
	}
	app.closeOverlay()

	// Open the picker for the active tab.
	app.handleUIEvent(uiEvent{Name: "on_open_tab_theme"})
	if app.overlayID != "pane_appearance" || app.overlay == nil {
		t.Fatal("tab appearance overlay did not open")
	}
	if app.appearanceTarget != "tab" {
		t.Fatalf("appearance target = %q, want tab", app.appearanceTarget)
	}
	if title := GetLabelText(app.overlay.Obj("pa_title")); title != "Tab Theme & Accent" {
		t.Fatalf("tab overlay title = %q", title)
	}
	if btn := app.overlay.Obj("pa_inherit_btn"); btn == nil || ChildLabelText(btn) != "Use pane theme" {
		t.Fatalf("tab inherit label = %q", ChildLabelText(btn))
	}
	if !IsChecked(app.overlay.Obj("pa_target_tab_btn")) || IsChecked(app.overlay.Obj("pa_target_pane_btn")) {
		t.Fatal("tab target button not checked")
	}
	// Switch target to pane and back.
	app.handleUIEvent(uiEvent{Name: "on_pane_theme_target_pane", Target: app.overlay.Obj("pa_target_pane_btn")})
	if app.appearanceTarget != "pane" {
		t.Fatalf("target after pane switch = %q", app.appearanceTarget)
	}
	if title := GetLabelText(app.overlay.Obj("pa_title")); title != "Pane Theme & Accent" {
		t.Fatalf("pane overlay title = %q", title)
	}
	app.handleUIEvent(uiEvent{Name: "on_pane_theme_target_tab", Target: app.overlay.Obj("pa_target_tab_btn")})
	if app.appearanceTarget != "tab" {
		t.Fatalf("target after tab switch = %q", app.appearanceTarget)
	}

	// Give the active tab its own named theme.
	themeIdx := 0
	for i, tid := range themeOrder {
		if tid == "one_dark" {
			themeIdx = i + 1
			break
		}
	}
	if themeIdx == 0 {
		t.Fatal("one_dark missing from themeOrder")
	}
	combo := app.overlay.Obj("pa_theme_combo")
	SetDropdownSelected(combo, themeIdx)
	app.handleUIEvent(uiEvent{Name: "on_pane_theme_changed", Target: combo})
	if tab1.Appearance.Mode != "theme" || tab1.Appearance.ThemeID != "one_dark" {
		t.Fatalf("tab1 appearance = %#v", tab1.Appearance)
	}
	if pane.Appearance.Mode != "" && pane.Appearance.Mode != "inherit" {
		t.Fatalf("tab theme leaked into pane appearance: %#v", pane.Appearance)
	}
	base, surface, border, accent, bw := app.paneAppearanceColors()
	if base != paletteColorFor("one_dark", "bg_base") || surface != paletteColorFor("one_dark", "bg_surface") ||
		border != paletteColorFor("one_dark", "border_subtle") || accent != paletteColorFor("one_dark", "accent") || bw != 2 {
		t.Fatalf("active tab colors = %q/%q/%q/%q w%d", base, surface, border, accent, bw)
	}
	if app.paneMode != "theme" || app.paneThemeID != "one_dark" {
		t.Fatalf("synced pane fields mode=%q theme=%q", app.paneMode, app.paneThemeID)
	}
	app.closeOverlay()

	// Switching to the inherited tab restores the global theme colors.
	app.selectTabIndex(0)
	gb, gs, gbr, ga, gbw := app.paneAppearanceColors()
	if gb != "#11111b" || gs != "#1e1e2e" || gbr != "#313244" || ga != "#89b4fa" || gbw != 0 {
		t.Fatalf("inherited tab colors = %q/%q/%q/%q w%d", gb, gs, gbr, ga, gbw)
	}

	// Give tab 0 its own accent override using the shared swatch grid.
	app.handleUIEvent(uiEvent{Name: "on_open_tab_theme"})
	sw := app.overlay.Obj("pa_swatch_0")
	app.handleUIEvent(uiEvent{Name: "on_pane_swatch_click", Target: sw})
	if tab0.Appearance.Mode != "accent" || tab0.Appearance.Accent != "#3b82f6" || tab0.Appearance.Tint != 8 {
		t.Fatalf("tab0 appearance = %#v", tab0.Appearance)
	}
	if app.overlay != nil {
		t.Fatal("tab swatch click did not close overlay")
	}

	b0, s0, _, a0, w0 := app.tabAppearanceColorsFor(pane, tab0)
	b1, s1, _, a1, w1 := app.tabAppearanceColorsFor(pane, tab1)
	if b0 == b1 || s0 == s1 || a0 == a1 || w0 != 2 || w1 != 2 {
		t.Fatalf("tab colors not independent: tab0=%q/%q/%q/%q w%d tab1=%q/%q/%q/%q w%d",
			b0, s0, a0, "", w0, b1, s1, a1, "", w1)
	}

	// Per-tab appearance serializes in the layout tree.
	layout := app.layoutJSON()
	root := asMap(layout["root"])
	rawTabs := asSlice(root["tabs"])
	if len(rawTabs) != 2 {
		t.Fatalf("layout tabs = %d", len(rawTabs))
	}
	for _, rv := range rawTabs {
		tm := asMap(rv)
		ap := asMap(tm["appearance"])
		if ap == nil {
			t.Fatalf("tab layout missing appearance: %#v", tm)
		}
		switch asString(tm["id"], "") {
		case tab0.ID:
			if asString(ap["mode"], "") != "accent" || asString(ap["accent"], "") != "#3b82f6" {
				t.Fatalf("tab0 layout appearance = %#v", ap)
			}
		case tab1.ID:
			if asString(ap["mode"], "") != "theme" || asString(ap["theme_id"], "") != "one_dark" {
				t.Fatalf("tab1 layout appearance = %#v", ap)
			}
		}
	}

	// Restart and verify tab-level appearance survives session restore.
	app.shutdown()
	stopped = true
	app2 := NewApp("", false)
	stopped2 := false
	defer func() {
		if !stopped2 {
			app2.shutdown()
		}
	}()
	waitFor(t, app2, 8*time.Second, "restored tabs", func() bool {
		for _, p := range app2.allPanes() {
			if len(p.Tabs) == 2 {
				for _, tb := range p.Tabs {
					if tb.Path == folder && len(tb.Entries) > 0 {
						return true
					}
				}
			}
		}
		return false
	})

	var rp *Pane
	for _, p := range app2.allPanes() {
		if len(p.Tabs) == 2 {
			rp = p
			break
		}
	}
	if rp == nil {
		t.Fatal("restored pane with two tabs missing")
	}
	var rt0, rt1 *Tab
	for _, tb := range rp.Tabs {
		if tb.ID == tab0.ID {
			rt0 = tb
		}
		if tb.ID == tab1ID {
			rt1 = tb
		}
	}
	if rt0 == nil || rt1 == nil {
		t.Fatalf("restored tab IDs missing: %#v", rp.Tabs)
	}
	if rt0.Appearance.Mode != "accent" || rt0.Appearance.Accent != "#3b82f6" || rt0.Appearance.Tint != 8 {
		t.Fatalf("restored tab0 appearance = %#v", rt0.Appearance)
	}
	if rt1.Appearance.Mode != "theme" || rt1.Appearance.ThemeID != "one_dark" {
		t.Fatalf("restored tab1 appearance = %#v", rt1.Appearance)
	}
	if b, s, _, a, w := app2.tabAppearanceColorsFor(rp, rt1); b != paletteColorFor("one_dark", "bg_base") ||
		s != paletteColorFor("one_dark", "bg_surface") || a != paletteColorFor("one_dark", "accent") || w != 2 {
		t.Fatalf("restored tab1 colors = %q/%q/%q w%d", b, s, a, w)
	}
	app2.shutdown()
	stopped2 = true
}

func TestAppearanceOverlayJSONSwatchSpacingAndTargets(t *testing.T) {
	path := filepath.Join("..", "ui", "overlays", "pane_appearance.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc struct {
		Overlays []any `json:"overlays"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var nodes map[string]map[string]any
	nodes = map[string]map[string]any{}
	var walk func(any)
	walk = func(v any) {
		switch n := v.(type) {
		case map[string]any:
			if id, ok := n["id"].(string); ok && id != "" {
				nodes[id] = n
			}
			for _, cv := range n {
				walk(cv)
			}
		case []any:
			for _, cv := range n {
				walk(cv)
			}
		}
	}
	walk(doc.Overlays)
	for _, id := range []string{"pa_target_pane_btn", "pa_target_tab_btn", "pa_swatch_grid"} {
		if nodes[id] == nil {
			t.Fatalf("pane_appearance.json missing node %q", id)
		}
	}
	grid := nodes["pa_swatch_grid"]
	main, _ := grid["styles"].(map[string]any)["main"].(map[string]any)
	def, _ := main["default"].(map[string]any)
	if asFloat(def["pad_row"]) <= 0 {
		t.Fatalf("swatch grid pad_row = %v, want > 0", def["pad_row"])
	}
	combo := nodes["pa_theme_combo"]
	props, _ := combo["properties"].(map[string]any)
	options := asString(props["options"], "")
	for _, want := range []string{"One Dark", "Kanagawa", "GitHub Light", "Gruvbox Light"} {
		if !strings.Contains(options, want) {
			t.Errorf("pane theme options missing %q", want)
		}
	}
}
