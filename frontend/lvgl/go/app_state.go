package main

import "strings"

func (a *App) normalizePaneAppearance(ap PaneAppearance) PaneAppearance {
	mode := strings.ToLower(strings.TrimSpace(ap.Mode))
	switch mode {
	case "accent":
		ap.Mode = "accent"
		ap.Accent = strings.ToLower(strings.TrimSpace(ap.Accent))
		if !isHexColor(ap.Accent) {
			ap.Accent = "#3b82f6"
		}
		if ap.Tint < 0 {
			ap.Tint = 0
		}
		if ap.Tint > 20 {
			ap.Tint = 20
		}
		ap.ThemeID = ""
	case "theme":
		key := themeKey(ap.ThemeID)
		if _, ok := themePalettes[key]; ok {
			ap.Mode = "theme"
			ap.ThemeID = key
		} else {
			ap = PaneAppearance{Mode: "inherit"}
		}
	default:
		ap.Mode = "inherit"
		ap.ThemeID = ""
		if !isHexColor(ap.Accent) {
			ap.Accent = a.globalPalette().Accent
		} else {
			ap.Accent = strings.ToLower(ap.Accent)
		}
		if ap.Tint <= 0 {
			ap.Tint = 8
		}
		if ap.Tint > 20 {
			ap.Tint = 20
		}
	}
	return ap
}

func (a *App) explicitAppearance(ap PaneAppearance) (PaneAppearance, bool) {
	switch strings.ToLower(strings.TrimSpace(ap.Mode)) {
	case "accent", "theme":
		return a.normalizePaneAppearance(ap), true
	}
	return PaneAppearance{}, false
}

func (a *App) effectivePaneAppearance(p *Pane) PaneAppearance {
	if p != nil {
		if ap, ok := a.explicitAppearance(p.Appearance); ok {
			return ap
		}
		base := a.defaultPaneAppearance
		if base.Mode == "" {
			base = PaneAppearance{Mode: a.paneMode, Accent: a.paneAccent, Tint: a.paneTint, ThemeID: a.paneThemeID}
		}
		return a.normalizePaneAppearance(base)
	}
	return a.normalizePaneAppearance(PaneAppearance{
		Mode: a.paneMode, Accent: a.paneAccent, Tint: a.paneTint, ThemeID: a.paneThemeID,
	})
}

// effectiveTabAppearance resolves a tab's own accent/theme override first and
// otherwise inherits the effective appearance of its parent pane.
func (a *App) effectiveTabAppearance(p *Pane, t *Tab) PaneAppearance {
	if t != nil {
		if ap, ok := a.explicitAppearance(t.Appearance); ok {
			return ap
		}
	}
	return a.effectivePaneAppearance(p)
}

func (a *App) effectiveActiveAppearance(p *Pane) PaneAppearance {
	if p == nil {
		return a.effectivePaneAppearance(nil)
	}
	return a.effectiveTabAppearance(p, p.activeTab())
}

func (a *App) syncActivePaneAppearanceFields() {
	ap := a.effectiveActiveAppearance(a.activePane())
	a.paneMode = ap.Mode
	a.paneAccent = ap.Accent
	a.paneTint = ap.Tint
	a.paneThemeID = ap.ThemeID
}

func (a *App) activeNamedThemeKey() string {
	eff := a.effectiveActiveAppearance(a.activePane())
	if eff.Mode == "theme" {
		if _, ok := themePalettes[eff.ThemeID]; ok {
			return eff.ThemeID
		}
	}
	return a.themeID
}

// applyUIThemeForActiveAppearance keeps the generated style table aligned with
// the active tab's named theme override (or the global app theme when the tab
// inherits), so light/dark overrides remain readable across the whole pane.
func (a *App) applyUIThemeForActiveAppearance() {
	key := a.activeNamedThemeKey()
	if key == "" {
		key = "catppuccin_mocha"
	}
	if a.uiThemeKey == key {
		return
	}
	a.uiThemeKey = key
	SetTheme(key)
}

func (a *App) appearanceTargetIsTab() bool {
	return a.appearanceTarget == "tab"
}

func (a *App) effectiveTargetAppearance() PaneAppearance {
	pane := a.activePane()
	if a.appearanceTargetIsTab() {
		if pane != nil {
			return a.effectiveTabAppearance(pane, pane.activeTab())
		}
		return a.effectivePaneAppearance(nil)
	}
	return a.effectivePaneAppearance(pane)
}

func (a *App) targetStoredAppearance() PaneAppearance {
	pane := a.activePane()
	if pane == nil {
		return PaneAppearance{Mode: "inherit"}
	}
	if a.appearanceTargetIsTab() {
		if t := pane.activeTab(); t != nil {
			return t.Appearance
		}
	}
	return pane.Appearance
}

func (a *App) setTargetAppearance(ap PaneAppearance) {
	pane := a.activePane()
	if pane == nil {
		return
	}
	if a.appearanceTargetIsTab() {
		if t := pane.activeTab(); t != nil {
			t.Appearance = a.normalizePaneAppearance(ap)
		}
		return
	}
	pane.Appearance = a.normalizePaneAppearance(ap)
}

func (a *App) applyActiveTabModeSubjects() {
	mode := "list"
	if t := a.activeTab(); t != nil && t.ViewMode != "" {
		mode = t.ViewMode
	}
	switch mode {
	case "details", "grid", "columns", "tree":
	default:
		mode = "list"
	}
	a.detailsMode = mode == "details"
	SetSubjectBool("details_mode", a.detailsMode)
	SetSubjectBool("list_mode", mode == "list" || mode == "details" || mode == "tree")
	SetSubjectBool("grid_mode", mode == "grid")
	SetSubjectBool("tree_mode", mode == "tree")
	SetSubjectBool("columns_mode", mode == "columns")
}

// applyWorkspaceState restores the session-level workspace state stored in
// layoutJSON()["ui"] (toolbar mode, panels, widths, sidebar sections, theme
// and global pane fallback appearance).
func (a *App) applyWorkspaceState(ui map[string]any) {
	if ui == nil {
		return
	}
	applyBool := func(key string, dst *bool) {
		if v, ok := ui[key]; ok {
			*dst = asBool(v, *dst)
		}
	}
	applyBool("toolbar_minimal", &a.toolbarMinimal)
	applyBool("ribbon_visible", &a.ribbonVisible)
	applyBool("show_sidebar", &a.showSidebar)
	applyBool("show_preview", &a.showPreview)
	applyBool("show_search", &a.showSearch)
	applyBool("show_finder", &a.showFinder)
	applyBool("show_transfers", &a.showTransfers)
	applyBool("show_terminal", &a.showTerminal)
	if v, ok := ui["ribbon_tab"]; ok {
		a.ribbonTab = clampInt(int(asInt64(v, int64(a.ribbonTab))), 0, 3)
	}
	if v, ok := ui["sidebar_width"]; ok {
		a.sidebarWidth = clampInt(int(asInt64(v, int64(a.sidebarWidth))), 144, 480)
	}
	if v, ok := ui["preview_width"]; ok {
		a.previewWidth = clampInt(int(asInt64(v, int64(a.previewWidth))), 120, 720)
	}
	if v, ok := ui["preview_zoom"]; ok {
		a.previewZoom = normalizePreviewZoom(asFloat(v))
	}
	if sections := asMap(ui["sections"]); sections != nil {
		if a.sections == nil {
			a.sections = map[string]bool{}
		}
		for k, v := range sections {
			a.sections[k] = asBool(v, a.sections[k])
		}
	}
	if tid := asString(ui["theme_id"], ""); tid != "" {
		key := themeKey(tid)
		if key != a.themeID {
			a.themeID = key
			SetTheme(key)
		}
	}
	if ap := asMap(ui["default_pane_appearance"]); ap != nil {
		a.defaultPaneAppearance = a.normalizePaneAppearance(parsePaneAppearance(ap))
	}
	if side := a.w("sidebar"); side != nil {
		SetObjWidth(side, a.sidebarWidth)
	}
	if preview := a.w("preview_panel"); preview != nil {
		SetObjWidth(preview, a.previewWidth)
	}
	a.updatePreviewZoomUI()
	SetSubjectBool("toolbar_minimal", a.toolbarMinimal)
	SetSubjectBool("ribbon_visible", a.ribbonVisible)
	SetSubjectInt("ribbon_tab", a.ribbonTab)
	SetSubjectBool("show_sidebar", a.showSidebar)
	SetSubjectBool("show_preview", a.showPreview)
	SetSubjectBool("show_search", a.showSearch)
	SetSubjectBool("show_finder", a.showFinder)
	SetSubjectBool("show_transfers", a.showTransfers)
	SetSubjectBool("show_terminal", a.showTerminal)
	for k, v := range a.sections {
		SetSubjectBool(k+"_expanded", v)
	}
	a.updateRibbonTabs()
	// Keep the persisted settings map aligned with the restored workspace so a
	// later close writes the same state through both settings and session.
	if a.settings == nil {
		a.settings = map[string]any{}
	}
	toolbarMode := "ribbon"
	if a.toolbarMinimal {
		toolbarMode = "minimal"
	}
	setNested(a.settings, "layout", "toolbarMode", toolbarMode)
	setNested(a.settings, "layout", "ribbonCollapsed", !a.ribbonVisible)
	setNested(a.settings, "layout", "ribbonTab", a.ribbonTab)
	setNested(a.settings, "layout", "showSidebar", a.showSidebar)
	setNested(a.settings, "layout", "sidebarWidth", a.sidebarWidth)
	setNested(a.settings, "layout", "previewWidth", a.previewWidth)
	setNested(a.settings, "layout", "previewZoom", normalizePreviewZoom(a.previewZoom))
	setNested(a.settings, "appearance", "themeId", themeQtID(a.themeID))
}
