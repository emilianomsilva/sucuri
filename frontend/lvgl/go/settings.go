package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type settingToggleDef struct {
	Section string
	Key     string
	Default bool
}

var settingsToggleDefs = map[string]settingToggleDef{
	"set_typical_icons":      {"appearance", "typicalFileIcons", true},
	"set_show_thumbs":        {"appearance", "showThumbnails", true},
	"set_reduce_motion":      {"appearance", "reduceMotion", false},
	"set_restore_session":    {"layout", "restoreSession", true},
	"set_show_sidebar":       {"layout", "showSidebar", true},
	"set_desktop_shortcut":   {"layout", "desktopShortcut", false},
	"set_single_click":       {"layout", "singleClickOpen", false},
	"set_folder_counts":      {"layout", "showFolderCounts", true},
	"set_folder_sizes":       {"layout", "showFolderSizes", true},
	"set_ribbon_collapsed":   {"layout", "ribbonCollapsed", true},
	"set_ctrl_wheel":         {"layout", "ctrlWheelZoom", true},
	"set_inherit_color":      {"layout", "inheritPaneColorOnSplit", false},
	"set_show_hidden":        {"files", "showHidden", false},
	"set_show_system":        {"files", "showSystemFiles", false},
	"set_use_trash":          {"files", "useTrash", true},
	"set_confirm_delete":     {"files", "confirmPermanentDelete", true},
	"set_sort_folders_first": {"files", "sortFoldersFirst", true},
	"set_dnd_hover":          {"files", "openFolderOnDndHover", true},
	"set_mouse_extra":        {"files", "mouseUseExtraButtons", true},
	"set_search_index":       {"performance", "searchIndexEnabled", true},
}

var settingsDropdownDefs = map[string]struct {
	Section string
	Key     string
	Values  []string
}{
	"set_language":         {"", "language", []string{"en-US", "pt-BR"}},
	"set_theme":            {"appearance", "themeId", []string{"catppuccin-mocha", "catppuccin-latte", "nord", "dracula", "tokyo-night", "gruvbox", "solarized-light", "rose-pine", "one-dark", "kanagawa", "github-light", "gruvbox-light", "solarized-dark", "everforest-dark"}},
	"set_density":          {"appearance", "density", []string{"compact", "comfortable", "spacious"}},
	"set_app_icon":         {"appearance", "appIcon", []string{"auto", "light", "dark"}},
	"set_icon_pack":        {"appearance", "iconPack", []string{"auto", "material", "mono", "neon", "candy", "ocean", "forest", "ember", "grape", "crimson", "dusk", "custom"}},
	"set_terminal_theme":   {"appearance", "terminalTheme", []string{"auto", "catppuccin-mocha", "catppuccin-latte", "nord", "dracula", "tokyo-night", "gruvbox", "solarized-light", "rose-pine", "one-dark", "kanagawa", "github-light", "gruvbox-light", "solarized-dark", "everforest-dark"}},
	"set_sidebar_pos":      {"layout", "sidebarPosition", []string{"left", "right"}},
	"set_default_view":     {"layout", "defaultViewMode", []string{"list", "details", "grid", "columns", "tree"}},
	"set_toolbar_mode":     {"layout", "toolbarMode", []string{"ribbon", "minimal"}},
	"set_ribbon_density":   {"layout", "ribbonDensity", []string{"simplified", "classic"}},
	"set_conflict":         {"files", "conflictPolicy", []string{"ask", "overwrite", "skip", "keep_both"}},
	"set_size_unit":        {"files", "sizeUnit", []string{"iec", "si"}},
	"set_date_format":      {"files", "dateFormat", []string{"relative", "iso", "dmy", "dmy_short", "mdy", "mdy_short", "locale"}},
	"set_compression":      {"files", "defaultCompressionFormat", []string{"zip", "tar.gz", "tar.xz", "7z", "encryptedZip"}},
	"set_size_mode":        {"performance", "folderSizeMode", []string{"always", "local_only", "on_demand"}},
	"set_sizer_depth":      {"performance", "sizerDepth", []string{"0", "1", "2", "3"}},
	"set_shortcut_profile": {"shortcuts", "profile", []string{"default", "finder", "vim"}},
}

var settingsTextDefs = map[string]struct {
	Section string
	Key     string
}{
	"set_font_family":     {"appearance", "fontFamily"},
	"set_mono_font":       {"appearance", "monoFontFamily"},
	"set_search_roots":    {"performance", "searchIndexRoots"},
	"set_ignore_dirs":     {"performance", "ignoreDirs"},
	"set_ext_terminal":    {"shortcuts", "externalTerminal"},
	"set_ext_editor":      {"shortcuts", "externalEditor"},
	"set_custom_bindings": {"shortcuts", "customBindings"},
}

var settingsSliderDefs = map[string]struct {
	Section string
	Key     string
	Default int
	Readout string
	Unit    string
}{
	"set_font_size":      {"appearance", "fontSize", 13, "set_font_size_readout", "px"},
	"set_opacity":        {"appearance", "windowOpacity", 100, "set_opacity_readout", "%"},
	"set_sizer_workers":  {"performance", "sizerWorkers", 4, "set_sizer_workers_readout", ""},
	"set_transfer_limit": {"performance", "transferLimitKbps", 0, "set_transfer_limit_readout", " KB/s"},
	"set_thumb_cache":    {"performance", "thumbnailCacheMb", 512, "set_thumb_cache_readout", " MB"},
}

var settingsShortcutButtons = func() []string {
	out := make([]string, 0, len(shortcutCatalog))
	for _, def := range shortcutCatalog {
		out = append(out, shortcutButtonID(def.ID))
	}
	sort.Strings(out)
	return out
}()

func (a *App) initSettingsHits() {
	a.settingsHits = make(map[uintptr]string)
	if a.settingsView == nil {
		return
	}
	add := func(ids ...string) {
		for _, id := range ids {
			if obj := a.settingsView.Obj(id); obj != nil {
				a.settingsHits[objKey(obj)] = id
			}
		}
	}
	for id := range settingsToggleDefs {
		add(id)
	}
	for id := range settingsDropdownDefs {
		add(id)
	}
	for id := range settingsTextDefs {
		add(id)
	}
	for id := range settingsSliderDefs {
		add(id)
	}
	add("set_sidebar_width", "set_default_manager", "set_scheme_system", "set_scheme_light",
		"set_scheme_dark", "set_accent_default", "set_theme_import", "set_reset_defaults",
		"set_accent_swatch", "set_kind_color_folder", "set_kind_color_image", "set_kind_color_video",
		"set_kind_color_audio", "set_kind_color_code", "set_kind_color_text", "set_kind_color_archive",
		"set_kind_color_pdf", "set_kind_color_doc", "set_kind_color_sheet", "set_kind_color_exec",
		"set_kind_color_file", "clear_custom_bindings")
	if a.shortcutDefaults == nil {
		a.shortcutDefaults = make(map[string]string)
	}
	for _, btnID := range settingsShortcutButtons {
		if obj := a.settingsView.Obj(btnID); obj != nil {
			a.settingsHits[objKey(obj)] = btnID
			if _, ok := a.shortcutDefaults[btnID]; !ok {
				a.shortcutDefaults[btnID] = ChildLabelText(obj)
			}
		}
		clearID := strings.TrimSuffix(btnID, "_btn") + "_clear"
		if obj := a.settingsView.Obj(clearID); obj != nil {
			a.settingsHits[objKey(obj)] = clearID
		}
	}
}

func (a *App) settingsControlID(target uintptr) string {
	if id, ok := a.settingsHits[target]; ok {
		return id
	}
	return ""
}

func (a *App) updateShortcutLabels() {
	if a.settingsView == nil {
		return
	}
	if len(a.settingsHits) == 0 {
		a.initSettingsHits()
	}
	custom := a.customShortcutBindings()
	profile := "default"
	if a.settings != nil {
		profile = settingString(a.settings, "shortcuts", "profile", "default")
	}
	profileOv := shortcutProfileOverrides[profile]
	bindingUse := make(map[keyChord][]string)
	for _, def := range shortcutCatalog {
		raw := a.shortcutBinding(def.ID)
		if raw == "" {
			continue
		}
		if ch, ok := parseBinding(raw); ok {
			bindingUse[ch] = append(bindingUse[ch], def.ID)
		}
	}
	for _, btnID := range settingsShortcutButtons {
		action := shortcutActionByButton[btnID]
		if action == "" {
			continue
		}
		_, hasCustom := mapLookupString(custom, action)
		display := a.shortcutBinding(action)
		_, hasProfile := profileOv[action]
		if !hasCustom && !hasProfile {
			if def := a.shortcutDefaults[btnID]; def != "" {
				display = def
			}
		}
		if strings.TrimSpace(display) == "" {
			display = "—"
		}
		if btn := a.settingsView.Obj(btnID); btn != nil {
			SetChildLabelText(btn, display)
		}
		clearID := strings.TrimSuffix(btnID, "_btn") + "_clear"
		if clr := a.settingsView.Obj(clearID); clr != nil {
			SetHidden(clr, !hasCustom)
		}
		conflict := false
		if raw := a.shortcutBinding(action); raw != "" {
			if ch, ok := parseBinding(raw); ok {
				conflict = len(bindingUse[ch]) > 1
			}
		}
		conflictID := strings.TrimSuffix(btnID, "_btn") + "_conflict"
		if lbl := a.settingsView.Obj(conflictID); lbl != nil {
			SetHidden(lbl, !conflict)
		}
	}
}

func mapLookupString(m map[string]any, key string) (string, bool) {
	if m == nil {
		return "", false
	}
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	s, ok := raw.(string)
	if !ok {
		return "", false
	}
	s = strings.TrimSpace(s)
	return s, s != ""
}

func settingString(m map[string]any, section, key, def string) string {
	if m == nil {
		return def
	}
	var v any
	if section == "" {
		v = m[key]
	} else {
		v = nestedVal(m, section, key)
	}
	if v == nil {
		return def
	}
	return asString(v, def)
}

func settingBoolDefault(m map[string]any, section, key string, def bool) bool {
	if m == nil {
		return def
	}
	v := nestedVal(m, section, key)
	if v == nil {
		return def
	}
	return asBool(v, def)
}

func (a *App) setSettingsChoice(section, key string, value any) {
	if a.settings == nil {
		a.settings = map[string]any{}
	}
	if section == "" {
		a.settings[key] = value
		return
	}
	setNested(a.settings, section, key, value)
}

func (a *App) handleSettingsToggle(target Obj, targetKey uintptr) {
	id := a.settingsControlID(targetKey)
	if id == "" {
		return
	}
	if id == "set_default_manager" {
		state := IsChecked(target)
		SetSubjectBool("settings_error", false)
		_ = state
		return
	}
	def, ok := settingsToggleDefs[id]
	if !ok {
		return
	}
	checked := IsChecked(target)
	a.setSettingsChoice(def.Section, def.Key, checked)
	a.saveSettings()
	switch id {
	case "set_show_sidebar":
		a.showSidebar = checked
		SetSubjectBool("show_sidebar", checked)
		a.notifyLayout()
	case "set_show_hidden":
		a.showHidden = checked
		SetSubjectBool("show_hidden", checked)
		for _, pane := range a.panes {
			for _, t := range pane.Tabs {
				if t.Path != "" {
					a.sendNavigate(t)
				}
			}
		}
	case "set_show_system":
		a.showSystem = checked
		SetSubjectBool("show_system", checked)
		for _, pane := range a.panes {
			for _, t := range pane.Tabs {
				if t.Path != "" {
					a.sendNavigate(t)
				}
			}
		}
	case "set_sort_folders_first":
		a.sortFoldersFirst = checked
		for _, pane := range a.panes {
			for _, t := range pane.Tabs {
				if t.Path != "" {
					a.sendNavigate(t)
				}
			}
		}
	case "set_ribbon_collapsed":
		a.ribbonVisible = !checked
		SetSubjectBool("ribbon_visible", a.ribbonVisible)
	case "set_folder_sizes":
		SetSubjectBool("folder_sizes", checked)
		a.ensureFolderSizeMaps()
		if !checked {
			a.folderSizePending = map[string]bool{}
			a.updateSizerChrome()
			a.refreshPaneRowsAndSizes()
		} else {
			a.recomputeFolderSizes(false)
		}
	case "set_typical_icons", "set_show_thumbs":
		a.renderRows()
	}
}

func (a *App) handleSettingsDropdown(name string, target Obj) {
	id := a.settingsControlID(objKey(target))
	if id == "" {
		return
	}
	def, ok := settingsDropdownDefs[id]
	if !ok {
		return
	}
	idx := GetDropdownSelected(target)
	if idx < 0 || idx >= len(def.Values) {
		idx = 0
	}
	val := def.Values[idx]
	if id == "set_sizer_depth" {
		n := asInt64(val, 0)
		a.setSettingsChoice(def.Section, def.Key, n)
		a.saveSettings()
		a.recomputeFolderSizes(true)
		return
	}
	a.setSettingsChoice(def.Section, def.Key, val)
	a.saveSettings()
	switch id {
	case "set_language":
		if val == "pt-BR" {
			SetLanguage("pt_BR")
		} else {
			SetLanguage("en_US")
		}
	case "set_theme":
		a.applyThemeID(val)
		a.applyTerminalTheme()
		if pal, ok := themePalettes[a.themeID]; ok {
			a.setSchemeChecked(map[bool]string{true: "set_scheme_light", false: "set_scheme_dark"}[pal.Scheme == "light"])
		}
		a.saveSettings()
	case "set_app_icon":
		a.updateAppIcon()
	case "set_icon_pack":
		// Icon packs keep the cohesive 3D icon set; the separate typical-icons
		// switch can still turn file icons into monochrome Lucide glyphs.
		a.setSettingsChoice("appearance", "typicalFileIcons", true)
		if cb := a.settingsView.Obj("set_typical_icons"); cb != nil {
			SetChecked(cb, true)
		}
		a.renderRows()
	case "set_toolbar_mode":
		a.setToolbarMode(val)
	case "set_size_unit":
		a.sizeUnit = val
		a.renderRows()
	case "set_size_mode":
		a.recomputeFolderSizes(true)
	case "set_date_format":
		a.dateFormat = val
		a.renderRows()
	case "set_terminal_theme":
		a.applyTerminalTheme()
	case "set_compression":
		// Read at archive creation time from settings.
	case "set_sidebar_pos":
		if idx := 0; val == "right" {
			MoveObjToIndex(a.w("sidebar"), -1)
		} else {
			MoveObjToIndex(a.w("sidebar"), idx)
		}
	case "set_default_view":
		if val != "" {
			if t := a.activeTab(); t != nil && t.ViewMode != val {
				a.setViewMode(val)
			}
		}
	case "set_shortcut_profile":
		a.updateShortcutLabels()
	}
	_ = name
}

func (a *App) handleSettingsSlider(target Obj) {
	id := a.settingsControlID(objKey(target))
	if id == "" {
		return
	}
	def, ok := settingsSliderDefs[id]
	if !ok {
		return
	}
	v := GetSliderValue(target)
	if def.Readout != "" {
		if lbl := a.settingsView.Obj(def.Readout); lbl != nil {
			SetLabelText(lbl, fmt.Sprintf("%d%s", v, def.Unit))
		}
	}
	if id == "set_opacity" {
		a.setSettingsChoice(def.Section, def.Key, float64(v)/100.0)
		SetWindowOpacity(float64(v) / 100.0)
	} else {
		a.setSettingsChoice(def.Section, def.Key, v)
	}
	a.saveSettings()
}

func splitCommaList(s string) []any {
	parts := strings.Split(s, ",")
	out := make([]any, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) handleSettingsText(target Obj) {
	id := a.settingsControlID(objKey(target))
	if id == "" {
		return
	}
	def, ok := settingsTextDefs[id]
	if !ok {
		return
	}
	text := strings.TrimSpace(GetTextareaText(target))
	switch id {
	case "set_search_roots", "set_ignore_dirs":
		a.setSettingsChoice(def.Section, def.Key, splitCommaList(text))
	case "set_custom_bindings":
		// Stored as a raw JSON map when parseable; otherwise keep the text value.
		var parsed map[string]any
		if strings.HasPrefix(text, "{") && json.Unmarshal([]byte(text), &parsed) == nil && parsed != nil {
			a.setSettingsChoice(def.Section, def.Key, parsed)
		} else {
			a.setSettingsChoice(def.Section, def.Key, text)
		}
	default:
		a.setSettingsChoice(def.Section, def.Key, text)
	}
	a.saveSettings()
	if id == "set_ignore_dirs" {
		a.recomputeFolderSizes(true)
	}
}

func (a *App) updateSettingsControls() {
	if a.settingsView == nil {
		return
	}
	if len(a.settingsHits) == 0 {
		a.initSettingsHits()
	}
	m := a.settings
	for id, def := range settingsToggleDefs {
		if obj := a.settingsView.Obj(id); obj != nil {
			checked := settingBoolDefault(m, def.Section, def.Key, def.Default)
			SetChecked(obj, checked)
			if id == "set_folder_sizes" {
				SetSubjectBool("folder_sizes", checked)
			}
		}
	}
	for id, def := range settingsDropdownDefs {
		obj := a.settingsView.Obj(id)
		if obj == nil {
			continue
		}
		cur := settingString(m, def.Section, def.Key, "")
		// Accept aliases from older storage formats.
		switch id {
		case "set_theme":
			cur = themeQtID(cur)
		case "set_terminal_theme":
			cur = strings.ReplaceAll(cur, "_", "-")
		}
		for i, val := range def.Values {
			if val == cur {
				SetDropdownSelected(obj, i)
				break
			}
		}
	}
	for id, def := range settingsSliderDefs {
		obj := a.settingsView.Obj(id)
		if obj == nil {
			continue
		}
		v := def.Default
		if raw := a.settingValue(def.Section, def.Key); raw != nil {
			switch def.Key {
			case "windowOpacity":
				v = int(asFloat(raw)*100 + 0.5)
			default:
				v = int(asInt64(raw, int64(def.Default)))
			}
		}
		if id == "set_opacity" && v <= 0 {
			v = 100
		}
		SetSliderValue(obj, v)
		if def.Readout != "" {
			if lbl := a.settingsView.Obj(def.Readout); lbl != nil {
				SetLabelText(lbl, fmt.Sprintf("%d%s", v, def.Unit))
			}
		}
	}
	for id, def := range settingsTextDefs {
		obj := a.settingsView.Obj(id)
		if obj == nil {
			continue
		}
		if raw := a.settingValue(def.Section, def.Key); raw != nil {
			switch v := raw.(type) {
			case string:
				SetTextareaText(obj, v)
			case []any:
				parts := make([]string, 0, len(v))
				for _, it := range v {
					if s, ok := it.(string); ok {
						parts = append(parts, s)
					}
				}
				SetTextareaText(obj, strings.Join(parts, ", "))
			}
		}
	}
	if sb := a.settingsView.Obj("set_sidebar_width"); sb != nil {
		w := a.sidebarWidth
		if raw := nestedVal(m, "layout", "sidebarWidth"); raw != nil {
			w = int(asInt64(raw, int64(w)))
		}
		if w < 144 || w > 480 {
			w = 208
		}
		SetSpinboxValue(sb, w)
		if side := a.w("sidebar"); side != nil {
			SetObjWidth(side, w)
		}
	}
	if sw := a.settingsView.Obj("set_accent_swatch"); sw != nil {
		SetBgColor(sw, a.paneAccent)
	}
	if lbl := a.settingsView.Obj("about_version_value"); lbl != nil {
		SetLabelText(lbl, versionText())
	}
	if lbl := a.settingsView.Obj("about_build_date_value"); lbl != nil {
		SetLabelText(lbl, buildDateText())
	}
	a.updateShortcutLabels()
	scheme := settingString(m, "appearance", "colorScheme", "system")
	switch scheme {
	case "light":
		a.setSchemeChecked("set_scheme_light")
	case "dark":
		a.setSchemeChecked("set_scheme_dark")
	default:
		a.setSchemeChecked("set_scheme_system")
	}
	// Mirror fields used by the shell in case settings arrived late.
	a.showHidden = settingBoolDefault(m, "files", "showHidden", a.showHidden)
	a.showSystem = settingBoolDefault(m, "files", "showSystemFiles", a.showSystem)
	a.showSidebar = settingBoolDefault(m, "layout", "showSidebar", a.showSidebar)
	SetSubjectBool("show_hidden", a.showHidden)
	SetSubjectBool("show_system", a.showSystem)
	SetSubjectBool("show_sidebar", a.showSidebar)
}

func (a *App) resetSettingsDefaults() {
	a.settings = map[string]any{}
	a.applySavedSettings(map[string]any{})
	// Restore defaults explicitly for the controls the shell mirrors.
	a.showHidden = false
	a.showSystem = false
	a.showSidebar = true
	a.sortFoldersFirst = true
	a.toolbarMinimal = false
	a.ribbonVisible = true
	a.ribbonTab = 0
	a.sizeUnit = "iec"
	a.dateFormat = "relative"
	a.themeID = "catppuccin_mocha"
	a.sidebarWidth = 208
	if side := a.w("sidebar"); side != nil {
		SetObjWidth(side, 208)
		MoveObjToIndex(side, 0)
	}
	SetWindowOpacity(1.0)
	for _, p := range a.panes {
		if p != nil {
			p.Appearance = PaneAppearance{Mode: "inherit"}
			for _, t := range p.Tabs {
				if t != nil {
					t.Appearance = PaneAppearance{Mode: "inherit"}
				}
			}
		}
	}
	a.defaultPaneAppearance = PaneAppearance{Mode: "inherit", Accent: "#3b82f6", Tint: 8}
	a.paneAccent = "#3b82f6"
	a.paneTint = 8
	a.paneMode = "inherit"
	a.paneThemeID = ""
	a.uiThemeKey = "catppuccin_mocha"
	SetTheme("catppuccin_mocha")
	SetSubjectBool("show_hidden", false)
	SetSubjectBool("show_system", false)
	SetSubjectBool("show_sidebar", true)
	SetSubjectBool("toolbar_minimal", false)
	SetSubjectBool("ribbon_visible", true)
	SetSubjectInt("ribbon_tab", 0)
	a.updateRibbonTabs()
	a.updateAppIcon()
	a.syncActivePaneAppearanceFields()
	a.applyPaneAppearance()
	a.renderAll()
	a.notifyLayout()
	// Persist a defaults-shaped settings map by sending an empty reset marker.
	if a.bridge != nil {
		a.bridge.Request("ui.settings_changed", map[string]any{"settings": map[string]any{}})
	}
	if a.settingsView != nil {
		a.updateSettingsControls()
	}
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return f
		}
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

func (a *App) handleSettingsSpinbox(target Obj) {
	id := a.settingsControlID(objKey(target))
	if id == "" {
		id = "set_sidebar_width"
	}
	if id != "set_sidebar_width" {
		return
	}
	v := GetSpinboxValue(target)
	if v < 144 {
		v = 144
	}
	if v > 480 {
		v = 480
	}
	a.sidebarWidth = v
	a.setSettingsChoice("layout", "sidebarWidth", v)
	if sb := a.w("sidebar"); sb != nil {
		SetObjWidth(sb, v)
	}
	a.saveSettings()
	a.notifyLayout()
}

func multiplierName(ev sdlEvent) string {
	parts := []string{}
	if ev.Mod&modCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if ev.Mod&modShift != 0 {
		parts = append(parts, "Shift")
	}
	if ev.Mod&0x0300 != 0 {
		parts = append(parts, "Alt")
	}
	if ev.Mod&modMeta != 0 {
		parts = append(parts, "Meta")
	}
	name := ""
	switch {
	case ev.Sym >= 'a' && ev.Sym <= 'z':
		name = strings.ToUpper(string(rune(ev.Sym)))
	case ev.Sym >= 'A' && ev.Sym <= 'Z':
		name = string(rune(ev.Sym))
	case ev.Sym >= '0' && ev.Sym <= '9':
		name = string(rune(ev.Sym))
	case ev.Sym == keySpace:
		name = "Space"
	case ev.Sym == keyEscape:
		name = "Esc"
	case ev.Sym == keyReturn || ev.Sym == keyKPEnter:
		name = "Return"
	case ev.Sym == keyTab:
		name = "Tab"
	case ev.Sym == keyBackspace:
		name = "Backspace"
	case ev.Sym == keyDelete || ev.Sym == 1073741900:
		name = "Delete"
	case ev.Sym == keyUp:
		name = "Up"
	case ev.Sym == keyDown:
		name = "Down"
	case ev.Sym == keyLeft:
		name = "Left"
	case ev.Sym == keyRight:
		name = "Right"
	case ev.Sym == keyHome:
		name = "Home"
	case ev.Sym == keyEnd:
		name = "End"
	case ev.Sym == keyPageUp:
		name = "PageUp"
	case ev.Sym == keyPageDown:
		name = "PageDown"
	case ev.Sym >= keyF1 && ev.Sym <= keyF12:
		name = fmt.Sprintf("F%d", ev.Sym-1073741881)
	case ev.Sym >= 32 && ev.Sym < 127:
		if ev.Sym == '+' {
			name = "Plus"
		} else if ev.Sym == keyBackslash {
			name = "Backslash"
		} else if ev.Sym == keyBacktick {
			name = "Backtick"
		} else if ev.Sym == keyComma {
			name = "Comma"
		} else {
			name = string(rune(ev.Sym))
		}
	}
	if name == "" || name == "Ctrl" || name == "Shift" || name == "Alt" {
		return ""
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

func (a *App) captureShortcut(ev sdlEvent) bool {
	if a.recordingShortcut == "" {
		return false
	}
	seq := multiplierName(ev)
	if seq == "" {
		return true
	}
	base := a.recordingShortcut
	a.recordingShortcut = ""
	if a.settings == nil {
		a.settings = map[string]any{}
	}
	sc := asMap(a.settings["shortcuts"])
	if sc == nil {
		sc = map[string]any{}
		a.settings["shortcuts"] = sc
	}
	bindings := asMap(sc["customBindings"])
	if bindings == nil {
		bindings = map[string]any{}
		sc["customBindings"] = bindings
	}
	bindings[base] = seq
	if a.settingsView != nil {
		btnID := shortcutButtonID(base)
		if btn := a.settingsView.Obj(btnID); btn != nil {
			SetChildLabelText(btn, seq)
		}
		if clr := a.settingsView.Obj(strings.TrimSuffix(btnID, "_btn") + "_clear"); clr != nil {
			SetHidden(clr, false)
		}
		a.updateShortcutLabels()
	}
	a.saveSettings()
	return true
}

func (a *App) handleSettingsTemplateEvent(name string, target Obj) bool {
	switch name {
	case "on_settings_reset":
		a.resetSettingsDefaults()
	case "on_settings_toggle":
		a.handleSettingsToggle(target, objKey(target))
	case "on_settings_default_manager":
		a.handleSettingsToggle(target, objKey(target))
	case "on_settings_language", "on_settings_theme", "on_settings_density", "on_settings_app_icon",
		"on_settings_icon_pack", "on_settings_terminal_theme", "on_settings_sidebar_pos",
		"on_settings_default_view", "on_settings_toolbar_mode", "on_settings_ribbon_density",
		"on_settings_conflict", "on_settings_size_unit", "on_settings_date_format",
		"on_settings_compression", "on_settings_size_mode", "on_settings_sizer_depth",
		"on_settings_shortcut_profile":
		a.handleSettingsDropdown(name, target)
	case "on_settings_font_size", "on_settings_opacity", "on_settings_sizer_workers",
		"on_settings_transfer_limit", "on_settings_thumb_cache":
		a.handleSettingsSlider(target)
	case "on_settings_font_family", "on_settings_mono_font", "on_settings_search_roots",
		"on_settings_ignore_dirs", "on_settings_ext_terminal", "on_settings_ext_editor",
		"on_settings_custom_bindings":
		a.handleSettingsText(target)
	case "on_clear_accent":
		a.setSettingsChoice("appearance", "accentOverride", "")
		a.defaultPaneAppearance = a.normalizePaneAppearance(PaneAppearance{Mode: "inherit"})
		a.paneAccent = a.globalPalette().Accent
		if a.paneMode == "accent" {
			a.paneMode = "inherit"
		}
		a.syncActivePaneAppearanceFields()
		a.applyPaneAppearance()
		a.saveSettings()
		a.notifyLayout()
	case "on_pick_accent":
		if id := a.settingsControlID(objKey(target)); strings.HasPrefix(id, "set_kind_color_") {
			kind := strings.TrimPrefix(id, "set_kind_color_")
			if a.settings == nil {
				a.settings = map[string]any{}
			}
			ico := asMap(a.settings["appearance"])
			if ico == nil {
				ico = map[string]any{}
				a.settings["appearance"] = ico
			}
			colors := asMap(ico["iconColors"])
			if colors == nil {
				colors = map[string]any{}
				ico["iconColors"] = colors
			}
			cur := asString(colors[kind], "")
			next := paneSwatchColors[0]
			for i, hexv := range paneSwatchColors {
				if hexv == cur && i+1 < len(paneSwatchColors) {
					next = paneSwatchColors[i+1]
					break
				}
			}
			colors[kind] = next
			a.saveSettings()
			a.renderRows()
		} else {
			cur := a.paneAccent
			next := paneSwatchColors[0]
			for i, hexv := range paneSwatchColors {
				if hexv == cur && i+1 < len(paneSwatchColors) {
					next = paneSwatchColors[i+1]
					break
				}
			}
			a.paneAccent = next
			a.paneMode = "accent"
			tint := a.defaultPaneAppearance.Tint
			if tint <= 0 {
				tint = 8
			}
			a.defaultPaneAppearance = a.normalizePaneAppearance(PaneAppearance{
				Mode: "accent", Accent: next, Tint: tint,
			})
			a.setSettingsChoice("appearance", "accentOverride", next)
			a.syncActivePaneAppearanceFields()
			a.applyPaneAppearance()
			a.saveSettings()
			a.notifyLayout()
		}
	case "on_import_theme":
		a.openTextPrompt("Theme JSON file path:", "", func(path string) {
			path = strings.TrimSpace(path)
			if path == "" {
				return
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				a.toast("Could not read theme file")
				return
			}
			var theme map[string]any
			if err := json.Unmarshal(raw, &theme); err != nil {
				a.toast("Invalid theme JSON")
				return
			}
			a.sendAction("config.import_theme", theme)
			a.toast("Theme imported")
		})
	case "on_clear_custom_bindings":
		a.setSettingsChoice("shortcuts", "customBindings", map[string]any{})
		a.updateShortcutLabels()
		a.saveSettings()
	case "on_shortcut_record":
		id := a.settingsControlID(objKey(target))
		if strings.HasSuffix(id, "_btn") {
			if action := shortcutActionByButton[id]; action != "" {
				a.recordingShortcut = action
				a.toast("Press the shortcut keys…")
			}
		}
		return true
	case "on_shortcut_clear":
		id := a.settingsControlID(objKey(target))
		if strings.HasSuffix(id, "_clear") {
			btnID := strings.TrimSuffix(id, "_clear") + "_btn"
			action := shortcutActionByButton[btnID]
			if a.settings != nil {
				if sc := asMap(a.settings["shortcuts"]); sc != nil {
					if bindings := asMap(sc["customBindings"]); bindings != nil {
						if action != "" {
							delete(bindings, action)
						} else {
							delete(bindings, strings.TrimSuffix(btnID, "_btn"))
						}
					}
				}
			}
			a.updateShortcutLabels()
			if clr := a.settingsView.Obj(id); clr != nil {
				SetHidden(clr, true)
			}
			a.saveSettings()
			a.toast("Shortcut reset")
		}
		return true
	default:
		return false
	}
	return true
}
