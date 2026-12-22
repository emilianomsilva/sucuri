package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStatePersistsAcrossRestart(t *testing.T) {
	app, _, folder := setupTestApp(t)
	stopped := false
	defer func() {
		if !stopped {
			app.shutdown()
		}
	}()

	sub := filepath.Join(folder, "subdir")
	pane1 := app.activePane()

	// Pane 1: grid view + accent color override.
	app.setViewMode("grid")
	app.handleUIEvent(uiEvent{Name: "on_open_pane_theme"})
	if app.overlayID != "pane_appearance" {
		t.Fatal("pane appearance overlay did not open")
	}
	slider := app.overlay.Obj("pa_tint_slider")
	SetSliderValue(slider, 12)
	app.handleUIEvent(uiEvent{Name: "on_pane_tint_changed", Target: slider})
	sw1 := app.overlay.Obj("pa_swatch_1")
	app.handleUIEvent(uiEvent{Name: "on_pane_swatch_click", Target: sw1})
	if app.overlay != nil {
		t.Fatal("swatch click did not close overlay")
	}

	// Split and make pane 2 independently themed (tokyo night) and in details view.
	app.handleUIEvent(uiEvent{Name: "on_split_vertical"})
	if len(app.allPanes()) != 2 {
		t.Fatalf("panes after split = %d", len(app.allPanes()))
	}
	pane2 := app.activePane()
	if pane2.ID == pane1.ID {
		t.Fatal("split pane reused ID")
	}
	app.navigateTo(sub, true)
	waitFor(t, app, 8*time.Second, "pane2 path", func() bool {
		return app.currentDir() == sub
	})
	app.setViewMode("details")
	app.handleUIEvent(uiEvent{Name: "on_open_pane_theme"})
	combo := app.overlay.Obj("pa_theme_combo")
	tokyoIdx := 0
	for i, tid := range themeOrder {
		if tid == "tokyo_night" {
			tokyoIdx = i + 1
			break
		}
	}
	SetDropdownSelected(combo, tokyoIdx)
	app.handleUIEvent(uiEvent{Name: "on_pane_theme_changed", Target: combo})
	app.closeOverlay()

	// Workspace state: ribbon mode + active ribbon tab, panels, hidden files,
	// widths, global theme.
	app.handleUIEvent(uiEvent{Name: "on_ribbon_tab_2"})
	app.handleUIEvent(uiEvent{Name: "on_toggle_preview"})
	app.handleUIEvent(uiEvent{Name: "on_toggle_sidebar"})
	app.handleUIEvent(uiEvent{Name: "on_toggle_search"})
	app.handleUIEvent(uiEvent{Name: "on_toggle_hidden"})
	app.sidebarWidth = 264
	app.previewWidth = 336
	if side := app.w("sidebar"); side != nil {
		SetObjWidth(side, app.sidebarWidth)
	}
	if pv := app.w("preview_panel"); pv != nil {
		SetObjWidth(pv, app.previewWidth)
	}
	app.setSettingsChoice("layout", "sidebarWidth", app.sidebarWidth)
	app.saveSettings()
	app.applyThemeID("dracula")
	app.focusPane(pane2.ID)
	app.notifyLayout()

	// Remember expected state before closing.
	if pane1.activeTab().ViewMode != "grid" || pane2.activeTab().ViewMode != "details" {
		t.Fatalf("view modes = %q/%q", pane1.activeTab().ViewMode, pane2.activeTab().ViewMode)
	}
	if pane1.activeTab().Path != folder || pane2.activeTab().Path != sub {
		t.Fatalf("paths = %q/%q", pane1.activeTab().Path, pane2.activeTab().Path)
	}
	if pane1.Appearance.Mode != "accent" || pane1.Appearance.Accent != "#6366f1" || pane1.Appearance.Tint != 12 {
		t.Fatalf("pane1 appearance = %#v", pane1.Appearance)
	}
	if pane2.Appearance.Mode != "theme" || pane2.Appearance.ThemeID != "tokyo_night" {
		t.Fatalf("pane2 appearance = %#v", pane2.Appearance)
	}

	// Close the app: this must flush session + settings to disk.
	app.shutdown()
	stopped = true

	app2 := NewApp("", false)
	stopped2 := false
	defer func() {
		if !stopped2 {
			app2.shutdown()
		}
	}()
	waitFor(t, app2, 8*time.Second, "restored panes and listing", func() bool {
		if len(app2.allPanes()) != 2 {
			return false
		}
		for _, p := range app2.allPanes() {
			t := p.activeTab()
			if t != nil && t.Path == folder && len(t.Entries) > 0 {
				return true
			}
		}
		return false
	})

	// Panes, split, paths, views and per-pane appearance.
	panes := app2.allPanes()
	if len(panes) != 2 {
		t.Fatalf("restored panes = %d, want 2", len(panes))
	}
	var rp1, rp2 *Pane
	for _, p := range panes {
		if p.ID == pane1.ID {
			rp1 = p
		}
		if p.ID == pane2.ID {
			rp2 = p
		}
	}
	if rp1 == nil || rp2 == nil {
		t.Fatalf("restored pane IDs missing: %#v", []string{panes[0].ID, panes[1].ID})
	}
	if rp1.activeTab().Path != folder || rp2.activeTab().Path != sub {
		t.Fatalf("restored paths = %q/%q", rp1.activeTab().Path, rp2.activeTab().Path)
	}
	if rp1.activeTab().ViewMode != "grid" || rp2.activeTab().ViewMode != "details" {
		t.Fatalf("restored views = %q/%q", rp1.activeTab().ViewMode, rp2.activeTab().ViewMode)
	}
	if rp1.Appearance.Mode != "accent" || rp1.Appearance.Accent != "#6366f1" || rp1.Appearance.Tint != 12 {
		t.Fatalf("restored pane1 appearance = %#v", rp1.Appearance)
	}
	if rp2.Appearance.Mode != "theme" || rp2.Appearance.ThemeID != "tokyo_night" {
		t.Fatalf("restored pane2 appearance = %#v", rp2.Appearance)
	}
	b1, s1, br1, a1, w1 := app2.paneAppearanceColorsFor(rp1)
	b2, s2, br2, a2, w2 := app2.paneAppearanceColorsFor(rp2)
	if b1 == b2 || s1 == s2 || a1 == a2 || w1 != 2 || w2 != 2 {
		t.Fatalf("restored pane colors not independent: pane1=%q/%q/%q/%q w%d pane2=%q/%q/%q/%q w%d",
			b1, s1, br1, a1, w1, b2, s2, br2, a2, w2)
	}
	if app2.activePaneID != pane2.ID {
		t.Fatalf("active pane = %q, want %q", app2.activePaneID, pane2.ID)
	}
	// Layout must serialize the split orientation and ratio.
	layout := app2.layoutJSON()
	root := asMap(layout["root"])
	if asString(root["type"], "") != "split" || asString(root["orientation"], "") != "horizontal" {
		t.Fatalf("restored layout root = %#v", root)
	}

	// Workspace state: ribbon, panels, widths, theme, hidden files.
	if app2.toolbarMinimal || !app2.ribbonVisible || app2.ribbonTab != 2 {
		t.Fatalf("restored toolbar minimal=%v visible=%v tab=%d", app2.toolbarMinimal, app2.ribbonVisible, app2.ribbonTab)
	}
	if !app2.showPreview || app2.showSidebar || !app2.showSearch {
		t.Fatalf("restored panels preview=%v sidebar=%v search=%v", app2.showPreview, app2.showSidebar, app2.showSearch)
	}
	if app2.sidebarWidth != 264 || app2.previewWidth != 336 {
		t.Fatalf("restored widths = %d/%d", app2.sidebarWidth, app2.previewWidth)
	}
	if app2.themeID != "dracula" {
		t.Fatalf("restored theme = %q, want dracula", app2.themeID)
	}
	if !app2.showHidden {
		t.Fatal("restored showHidden = false, want true")
	}
	if GetSubjectBool("toolbar_minimal") || !GetSubjectBool("ribbon_visible") || GetSubjectInt("ribbon_tab") != 2 {
		t.Fatalf("restored ribbon subjects minimal=%v visible=%v tab=%d",
			GetSubjectBool("toolbar_minimal"), GetSubjectBool("ribbon_visible"), GetSubjectInt("ribbon_tab"))
	}
	if GetSubjectBool("show_sidebar") || GetSubjectBool("show_preview") != true || GetSubjectBool("show_search") != true {
		t.Fatalf("restored panel subjects sidebar=%v preview=%v search=%v",
			GetSubjectBool("show_sidebar"), GetSubjectBool("show_preview"), GetSubjectBool("show_search"))
	}
	if v := app2.settingValue("layout", "toolbarMode"); v != "ribbon" {
		t.Fatalf("persisted toolbarMode = %v, want ribbon", v)
	}
	if v := app2.settingValue("files", "showHidden"); v != true {
		t.Fatalf("persisted showHidden = %v, want true", v)
	}
	if b, _, _, _, _ := app2.paneAppearanceColorsFor(rp1); b1 == "" || b == "" {
		t.Fatal("pane colors unavailable after restore")
	}
	app2.shutdown()
	stopped2 = true
}
