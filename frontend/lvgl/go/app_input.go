package main

import (
	"strings"
	"time"
)

// SDL2 keycodes: control keys, arrows and function keys.
const (
	keyKPEnter   = 1073741912
	keyF1        = 1073741882
	keyF2        = 1073741883
	keyF3        = 1073741884
	keyF4        = 1073741885
	keyF6        = 1073741887
	keyF7        = 1073741888
	keyF8        = 1073741889
	keyF9        = 1073741890
	keyF10       = 1073741891
	keyF11       = 1073741892
	keyF12       = 1073741893
	modAlt       = 0x0300
	modMeta      = 0x0C00
	keySpace     = 32
	keyInsert    = 1073741897
	keyComma     = 44
	keyMinus     = 45
	keyPeriod    = 46
	keySlash     = 47
	keyBackslash = 92
	keyBacktick  = 96
)

type keyChord struct {
	Sym              int
	Ctrl, Shift, Alt bool
	Meta             bool
}

type shortcutDef struct {
	ID    string
	Label string
	Seq   string
	Text  bool // allowed while an editable field has focus
}

var shortcutCatalog = []shortcutDef{
	// Navigation
	{"nav.up", "Go Up", "Alt+ArrowUp", true},
	{"nav.back", "Back", "Alt+ArrowLeft", true},
	{"nav.forward", "Forward", "Alt+ArrowRight", true},
	{"nav.home", "Go Home", "Alt+Home", true},
	{"nav.address", "Focus Address Bar", "Ctrl+L", true},
	{"nav.filter", "Filter Files", "/", false},
	{"nav.bookmarkCurrent", "Bookmark Current Folder", "Ctrl+D", true},
	// Tabs
	{"tab.new", "New Tab", "Ctrl+T", true},
	{"tab.close", "Close Tab", "Ctrl+W", true},
	{"tab.restoreClosed", "Restore Closed Tab", "Ctrl+Shift+T", true},
	{"tab.next", "Next Tab", "Ctrl+PageDown", true},
	{"tab.prev", "Previous Tab", "Ctrl+PageUp", true},
	// Views
	{"view.hidden", "Toggle Hidden Files", "Ctrl+H", true},
	{"view.list", "List View", "Alt+1", true},
	{"view.grid", "Grid View", "Alt+2", true},
	{"view.columns", "Columns View", "Alt+3", false},
	{"view.details", "Details View", "Alt+4", true},
	{"view.tree", "Tree View", "Alt+5", false},
	// File operations
	{"file.newFolder", "New Folder", "Ctrl+Shift+N", true},
	{"file.newFile", "New File", "Ctrl+Shift+F", true},
	{"file.newWindow", "New Window", "Ctrl+N", true},
	{"file.selectAll", "Select All", "Ctrl+A", false},
	{"file.invertSelection", "Invert Selection", "Ctrl+Shift+I", true},
	{"file.rename", "Rename", "F2", true},
	{"file.batchRename", "Batch Rename", "Alt+R", false},
	{"file.trash", "Move to Trash", "Delete", true},
	{"file.delete", "Delete Permanently", "Shift+Delete", true},
	{"file.copy", "Copy", "Ctrl+C", false},
	{"file.cut", "Cut", "Ctrl+X", false},
	{"file.paste", "Paste", "Ctrl+V", false},
	{"file.copyPath", "Copy Path", "Ctrl+Shift+C", true},
	{"file.undo", "Undo", "Ctrl+Z", false},
	{"file.redo", "Redo", "Ctrl+Shift+Z", false},
	{"file.redoAlt", "Redo (alternate)", "Ctrl+Y", false},
	{"file.properties", "Properties", "Alt+Enter", true},
	// Splits & panes
	{"split.vertical", "Split Right", "Ctrl+Backslash", true},
	{"split.horizontal", "Split Down", "Ctrl+Shift+Backslash", true},
	{"pane.close", "Close Pane", "Ctrl+Shift+W", false},
	{"pane.next", "Next Pane", "F6", true},
	{"pane.prev", "Previous Pane", "Shift+F6", true},
	{"pane.focusLeft", "Focus Left Pane", "Ctrl+Alt+ArrowLeft", false},
	{"pane.focusRight", "Focus Right Pane", "Ctrl+Alt+ArrowRight", false},
	{"pane.focusUp", "Focus Upper Pane", "Ctrl+Alt+ArrowUp", false},
	{"pane.focusDown", "Focus Lower Pane", "Ctrl+Alt+ArrowDown", false},
	{"pane.swap", "Swap Panes", "Ctrl+Shift+S", false},
	// Tools & app
	{"tools.search", "Search", "Ctrl+F", true},
	{"tools.palette", "Command Palette", "Ctrl+K", true},
	{"tools.globalFinder", "Global Finder", "Ctrl+P", true},
	{"tools.ribbon", "Toggle Toolbar Mode", "Ctrl+F1", true},
	{"tools.sidebar", "Toggle Sidebar", "Ctrl+B", true},
	{"tools.settings", "Settings", "Ctrl+Comma", true},
	{"tools.theme", "Cycle Theme", "Alt+T", false},
	{"tools.quicklook", "Quick Look / Preview", "Space", true},
	{"tools.terminal", "Toggle Terminal", "Ctrl+Backtick", true},
	{"app.fullscreen", "Fullscreen", "F11", true},
	{"refresh", "Refresh", "F5", true},
	{"refresh.alt", "Refresh (alternate)", "Ctrl+R", true},
	{"toggle_transfers", "Transfers", "Ctrl+J", true},
}

var shortcutDefaultSeq = func() map[string]string {
	out := make(map[string]string, len(shortcutCatalog))
	for _, d := range shortcutCatalog {
		out[d.ID] = d.Seq
	}
	return out
}()

var shortcutAllowedInText = func() map[string]bool {
	out := map[string]bool{}
	for _, d := range shortcutCatalog {
		if d.Text {
			out[d.ID] = true
		}
	}
	return out
}()

var shortcutButtonByAction = map[string]string{}
var shortcutActionByButton = map[string]string{}

func shortcutButtonID(actionID string) string {
	if btn, ok := shortcutButtonByAction[actionID]; ok {
		return btn
	}
	return "sc_" + strings.ReplaceAll(actionID, ".", "_") + "_btn"
}

func init() {
	for _, def := range shortcutCatalog {
		btn := "sc_" + strings.ReplaceAll(def.ID, ".", "_") + "_btn"
		shortcutButtonByAction[def.ID] = btn
		shortcutActionByButton[btn] = def.ID
	}
}

var shortcutProfileOverrides = map[string]map[string]string{
	"finder": {
		"file.trash":      "Ctrl+Backspace",
		"file.properties": "Ctrl+I",
		"nav.up":          "Ctrl+ArrowUp",
	},
	"vim": {
		"pane.focusLeft":  "Ctrl+Alt+H",
		"pane.focusDown":  "Ctrl+Alt+J",
		"pane.focusUp":    "Ctrl+Alt+K",
		"pane.focusRight": "Ctrl+Alt+L",
	},
}

func functionKeySym(n int) int {
	return keyF1 + (n - 1)
}

func canonicalKeySym(sym int) int {
	if sym >= 'A' && sym <= 'Z' {
		return sym + ('a' - 'A')
	}
	switch sym {
	case '|':
		return keyBackslash
	case '+':
		return '='
	case '_':
		return keyMinus
	case ':':
		return ';'
	case '"':
		return '\''
	case '<':
		return keyComma
	case '>':
		return keyPeriod
	case '?':
		return keySlash
	case '~':
		return keyBacktick
	}
	return sym
}

func parseBinding(raw string) (keyChord, bool) {
	var out keyChord
	s := strings.TrimSpace(raw)
	if s == "" {
		return out, false
	}
	s = strings.ReplaceAll(s, "++", "+Plus")
	parts := strings.Split(s, "+")
	key := ""
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if i < len(parts)-1 {
			switch strings.ToLower(p) {
			case "ctrl", "control", "mod":
				out.Ctrl = true
			case "shift":
				out.Shift = true
			case "alt", "option":
				out.Alt = true
			case "meta", "cmd", "super":
				out.Meta = true
			default:
				return out, false
			}
			continue
		}
		low := strings.ToLower(p)
		switch low {
		case "left", "arrowleft":
			out.Sym = keyLeft
		case "right", "arrowright":
			out.Sym = keyRight
		case "up", "arrowup":
			out.Sym = keyUp
		case "down", "arrowdown":
			out.Sym = keyDown
		case "escape", "esc":
			out.Sym = keyEscape
		case "return", "enter":
			out.Sym = keyReturn
		case "space", "spacebar":
			out.Sym = keySpace
		case "delete", "del":
			out.Sym = keyDelete
		case "backspace":
			out.Sym = keyBackspace
		case "tab":
			out.Sym = keyTab
		case "home":
			out.Sym = keyHome
		case "end":
			out.Sym = keyEnd
		case "pageup", "pgup":
			out.Sym = keyPageUp
		case "pagedown", "pgdown", "pgdn":
			out.Sym = keyPageDown
		case "plus":
			out.Sym = '+'
		case "comma":
			out.Sym = keyComma
		case "grave", "backtick":
			out.Sym = keyBacktick
		case "backslash":
			out.Sym = keyBackslash
		default:
			if strings.HasPrefix(low, "f") && len(low) >= 2 && len(low) <= 3 {
				n := 0
				ok := true
				for _, r := range low[1:] {
					if r < '0' || r > '9' {
						ok = false
						break
					}
					n = n*10 + int(r-'0')
				}
				if ok && n >= 1 && n <= 12 {
					out.Sym = functionKeySym(n)
					break
				}
			}
			if len(p) == 1 {
				out.Sym = canonicalKeySym(int(p[0]))
			} else {
				return out, false
			}
		}
	}
	if key != "" || out.Sym == 0 {
		return out, false
	}
	return out, true
}

func eventChord(ev sdlEvent) keyChord {
	return keyChord{
		Sym:   canonicalKeySym(ev.Sym),
		Ctrl:  ev.Mod&modCtrl != 0,
		Shift: ev.Mod&modShift != 0,
		Alt:   ev.Mod&modAlt != 0,
		Meta:  ev.Mod&modMeta != 0,
	}
}

func (a *App) shortcutBinding(id string) string {
	if a.settings != nil {
		if custom := a.customShortcutBindings(); custom != nil {
			if raw, ok := custom[id]; ok {
				if s, ok := raw.(string); ok {
					return strings.TrimSpace(s)
				}
			}
		}
		profile := settingString(a.settings, "shortcuts", "profile", "default")
		if ov, ok := shortcutProfileOverrides[profile]; ok {
			if seq, ok := ov[id]; ok {
				return seq
			}
		}
	}
	return shortcutDefaultSeq[id]
}

func (a *App) customShortcutBindings() map[string]any {
	if a.settings == nil {
		return nil
	}
	sc := asMap(a.settings["shortcuts"])
	if sc == nil {
		return nil
	}
	if m := asMap(sc["customBindings"]); m != nil {
		return m
	}
	if m, ok := sc["customBindings"].(map[string]string); ok {
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	return nil
}

func (a *App) matchShortcut(ev sdlEvent) (string, bool) {
	ch := eventChord(ev)
	for _, def := range shortcutCatalog {
		raw := a.shortcutBinding(def.ID)
		if raw == "" {
			continue
		}
		bound, ok := parseBinding(raw)
		if !ok {
			continue
		}
		if bound == ch {
			return def.ID, true
		}
	}
	return "", false
}

func shortcutProducesText(ev sdlEvent) bool {
	ch := eventChord(ev)
	if ch.Ctrl || ch.Alt || ch.Meta {
		return false
	}
	return ev.Sym >= 32 && ev.Sym < 127
}

func (a *App) runMatchedShortcut(ev sdlEvent, allowText bool) bool {
	id, ok := a.matchShortcut(ev)
	if !ok {
		return false
	}
	if allowText && !shortcutAllowedInText[id] {
		return false
	}
	if shortcutProducesText(ev) {
		a.suppressNextText = true
	}
	a.runCommand(id)
	return true
}

// ---------- focus management ----------

func (a *App) activeFocusRoot() Obj {
	if a.overlay != nil {
		return a.overlay.Obj("root")
	}
	switch a.activeScreen {
	case "settings":
		if a.settingsView != nil {
			return a.settingsView.Obj("root")
		}
	case "explorer":
		if a.ex != nil {
			return a.ex.Root()
		}
	}
	return nil
}

func (a *App) clearKeyFocus() {
	if a.keyFocus != nil {
		SetObjFocused(a.keyFocus, false)
	}
	a.keyFocus = nil
	a.editHasSel = false
	a.editSelStart = 0
	a.editSelEnd = 0
	a.editAnchor = 0
}

func (a *App) setKeyFocus(obj Obj) {
	if obj == a.keyFocus {
		if obj != nil {
			SetObjFocused(obj, true)
		}
		return
	}
	if a.keyFocus != nil {
		SetObjFocused(a.keyFocus, false)
	}
	a.keyFocus = obj
	a.editHasSel = false
	a.editSelStart = 0
	a.editSelEnd = 0
	a.editAnchor = 0
	if obj != nil {
		SetObjFocused(obj, true)
	}
}

func (a *App) focusEditable(obj Obj, selectAll bool) {
	if obj == nil || !IsEditable(obj) {
		return
	}
	if a.keyFocus != obj {
		a.setKeyFocus(obj)
	}
	text := []rune(GetTextareaText(obj))
	clear := func() {
		a.editHasSel = false
		a.editSelStart = 0
		a.editSelEnd = 0
		a.editAnchor = 0
		SetTextareaVisualSelection(obj, -1, -1)
	}
	if selectAll && len(text) > 0 {
		a.editHasSel = true
		a.editSelStart = 0
		a.editSelEnd = len(text)
		a.editAnchor = 0
		SetTextareaCursorPos(obj, len(text))
		SetTextareaVisualSelection(obj, 0, len(text))
		return
	}
	clear()
	SetTextareaCursorPos(obj, len(text))
}

func (a *App) focusEditableAtClick(obj Obj) {
	if obj == nil || !IsEditable(obj) {
		return
	}
	if a.keyFocus != obj {
		a.setKeyFocus(obj)
	}
	a.editHasSel = false
	a.editSelStart = 0
	a.editSelEnd = 0
	a.editAnchor = 0
	SetTextareaVisualSelection(obj, -1, -1)
}

func (a *App) focusedEditable() Obj {
	if a.keyFocus != nil && IsEditable(a.keyFocus) {
		return a.keyFocus
	}
	return nil
}

func (a *App) syncInputFocus() {
	root := a.activeFocusRoot()
	if root == a.keyFocusRoot {
		return
	}
	a.clearKeyFocus()
	a.keyFocusRoot = root
	if root == nil {
		return
	}
	if a.overlay != nil {
		switch a.overlayID {
		case "context_menu":
			return
		case "command_palette":
			if ed := FindFirstEditable(root); ed != nil {
				a.focusEditable(ed, false)
			}
			return
		case "pane_appearance":
			if f := FindFocusable(root, nil, false); f != nil {
				if IsEditable(f) {
					a.focusEditable(f, true)
				} else {
					a.setKeyFocus(f)
				}
			}
			return
		}
		if ed := FindFirstEditable(root); ed != nil {
			a.focusEditable(ed, true)
			return
		}
		if f := FindFocusable(root, nil, true); f != nil {
			a.setKeyFocus(f)
		}
		return
	}
	if a.activeScreen == "explorer" {
		switch a.addressMode {
		case 1:
			a.focusEditable(a.w("address_edit"), true)
		case 2:
			a.focusEditable(a.w("filter_edit"), false)
		}
		return
	}
	if a.activeScreen == "settings" {
		if f := FindFocusable(root, nil, false); f != nil {
			if IsEditable(f) {
				a.focusEditable(f, true)
			} else {
				a.setKeyFocus(f)
			}
		}
	}
}

func (a *App) cycleFocus(root Obj, backwards bool) {
	if root == nil {
		return
	}
	next := FindFocusable(root, a.keyFocus, backwards)
	if next == nil {
		return
	}
	if IsEditable(next) {
		a.focusEditable(next, true)
	} else {
		a.setKeyFocus(next)
	}
}

func (a *App) focusableAncestor(target Obj) Obj {
	for t := target; t != nil; t = ParentObj(t) {
		if IsFocusable(t) {
			return t
		}
	}
	return nil
}

func (a *App) activateFocused() {
	if a.keyFocus == nil {
		return
	}
	ActivateObj(a.keyFocus)
}

// ---------- text editing (Go drives input; LVGL renders the textarea) ----------

func (a *App) selectionRange(obj Obj, n int) (int, int, bool) {
	if !a.editHasSel || a.keyFocus != obj {
		return 0, 0, false
	}
	s, e := a.editSelStart, a.editSelEnd
	if s > e {
		s, e = e, s
	}
	s = clampInt(s, 0, n)
	e = clampInt(e, 0, n)
	if s == e {
		return 0, 0, false
	}
	return s, e, true
}

func (a *App) clearTextSelection(obj Obj) {
	a.editHasSel = false
	a.editSelStart = 0
	a.editSelEnd = 0
	a.editAnchor = 0
	SetTextareaVisualSelection(obj, -1, -1)
}

func (a *App) replaceTextRange(obj Obj, start, end int, insert string) {
	if obj == nil || !IsEditable(obj) {
		return
	}
	runes := []rune(GetTextareaText(obj))
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	insert = strings.ReplaceAll(insert, "\r\n", " ")
	insert = strings.ReplaceAll(insert, "\n", " ")
	insert = strings.ReplaceAll(insert, "\r", " ")
	ins := []rune(insert)
	out := make([]rune, 0, len(runes)-(end-start)+len(ins))
	out = append(out, runes[:start]...)
	out = append(out, ins...)
	out = append(out, runes[end:]...)
	SetTextareaText(obj, string(out))
	cur := start + len(ins)
	SetTextareaCursorPos(obj, cur)
	a.clearTextSelection(obj)
}

func (a *App) insertTextAtCursor(obj Obj, text string) {
	if obj == nil || !IsEditable(obj) || text == "" {
		return
	}
	runes := []rune(GetTextareaText(obj))
	cur := clampInt(TextareaCursorPos(obj), 0, len(runes))
	start, end, hasSel := a.selectionRange(obj, len(runes))
	if hasSel {
		a.replaceTextRange(obj, start, end, text)
		return
	}
	a.replaceTextRange(obj, cur, cur, text)
}

func (a *App) deleteTextRange(obj Obj, start, end int) {
	if obj == nil || !IsEditable(obj) || end <= start {
		return
	}
	a.replaceTextRange(obj, start, end, "")
}

func (a *App) deleteTextBackward(obj Obj) {
	runes := []rune(GetTextareaText(obj))
	if s, e, ok := a.selectionRange(obj, len(runes)); ok {
		a.deleteTextRange(obj, s, e)
		return
	}
	cur := clampInt(TextareaCursorPos(obj), 0, len(runes))
	if cur > 0 {
		a.deleteTextRange(obj, cur-1, cur)
	}
}

func (a *App) deleteTextForward(obj Obj) {
	runes := []rune(GetTextareaText(obj))
	if s, e, ok := a.selectionRange(obj, len(runes)); ok {
		a.deleteTextRange(obj, s, e)
		return
	}
	cur := clampInt(TextareaCursorPos(obj), 0, len(runes))
	if cur < len(runes) {
		a.deleteTextRange(obj, cur, cur+1)
	}
}

func (a *App) deleteWordBackward(obj Obj) {
	runes := []rune(GetTextareaText(obj))
	if s, e, ok := a.selectionRange(obj, len(runes)); ok {
		a.deleteTextRange(obj, s, e)
		return
	}
	cur := clampInt(TextareaCursorPos(obj), 0, len(runes))
	start := cur
	for start > 0 && runes[start-1] == ' ' {
		start--
	}
	for start > 0 && runes[start-1] != ' ' {
		start--
	}
	if start < cur {
		a.deleteTextRange(obj, start, cur)
	}
}

func (a *App) deleteWordForward(obj Obj) {
	runes := []rune(GetTextareaText(obj))
	if s, e, ok := a.selectionRange(obj, len(runes)); ok {
		a.deleteTextRange(obj, s, e)
		return
	}
	cur := clampInt(TextareaCursorPos(obj), 0, len(runes))
	end := cur
	for end < len(runes) && runes[end] == ' ' {
		end++
	}
	for end < len(runes) && runes[end] != ' ' {
		end++
	}
	if end > cur {
		a.deleteTextRange(obj, cur, end)
	}
}

func (a *App) moveTextCursor(obj Obj, delta int, extend bool) {
	runes := []rune(GetTextareaText(obj))
	n := len(runes)
	cur := clampInt(TextareaCursorPos(obj), 0, n)
	if !extend {
		if s, e, ok := a.selectionRange(obj, n); ok {
			if delta < 0 {
				cur = s
			} else {
				cur = e
			}
		}
		cur = clampInt(cur+delta, 0, n)
		a.clearTextSelection(obj)
		SetTextareaCursorPos(obj, cur)
		return
	}
	anchor := cur
	if a.editHasSel {
		anchor = a.editAnchor
	} else {
		a.editAnchor = cur
	}
	cur = clampInt(cur+delta, 0, n)
	a.editHasSel = true
	a.editSelStart = minInt(anchor, cur)
	a.editSelEnd = maxInt(anchor, cur)
	SetTextareaCursorPos(obj, cur)
	SetTextareaVisualSelection(obj, a.editSelStart, a.editSelEnd)
}

func (a *App) moveTextCursorWord(obj Obj, dir int) {
	runes := []rune(GetTextareaText(obj))
	n := len(runes)
	cur := clampInt(TextareaCursorPos(obj), 0, n)
	if dir < 0 {
		for cur > 0 && runes[cur-1] == ' ' {
			cur--
		}
		for cur > 0 && runes[cur-1] != ' ' {
			cur--
		}
	} else {
		for cur < n && runes[cur] == ' ' {
			cur++
		}
		for cur < n && runes[cur] != ' ' {
			cur++
		}
	}
	a.clearTextSelection(obj)
	SetTextareaCursorPos(obj, cur)
}

func (a *App) moveTextCursorTo(obj Obj, pos int, extend bool) {
	runes := []rune(GetTextareaText(obj))
	n := len(runes)
	cur := clampInt(TextareaCursorPos(obj), 0, n)
	pos = clampInt(pos, 0, n)
	if !extend {
		a.clearTextSelection(obj)
		SetTextareaCursorPos(obj, pos)
		return
	}
	anchor := cur
	if a.editHasSel {
		anchor = a.editAnchor
	} else {
		a.editAnchor = cur
	}
	a.editHasSel = true
	a.editSelStart = minInt(anchor, pos)
	a.editSelEnd = maxInt(anchor, pos)
	SetTextareaCursorPos(obj, pos)
	SetTextareaVisualSelection(obj, a.editSelStart, a.editSelEnd)
}

func (a *App) selectAllText(obj Obj) {
	runes := []rune(GetTextareaText(obj))
	n := len(runes)
	if n == 0 {
		a.clearTextSelection(obj)
		return
	}
	a.editHasSel = true
	a.editSelStart = 0
	a.editSelEnd = n
	a.editAnchor = 0
	SetTextareaCursorPos(obj, n)
	SetTextareaVisualSelection(obj, 0, n)
}

func (a *App) selectedText(obj Obj) string {
	runes := []rune(GetTextareaText(obj))
	if s, e, ok := a.selectionRange(obj, len(runes)); ok {
		return string(runes[s:e])
	}
	return string(runes)
}

func (a *App) copyText(obj Obj, cut bool) {
	if obj == nil || !IsEditable(obj) {
		return
	}
	runes := []rune(GetTextareaText(obj))
	s, e, ok := a.selectionRange(obj, len(runes))
	if !ok && len(runes) > 0 {
		s, e = 0, len(runes)
		ok = true
	}
	if !ok {
		return
	}
	text := string(runes[s:e])
	if text == "" {
		return
	}
	if !a.setClipboardText(text) {
		a.toast("Clipboard unavailable")
		return
	}
	if cut {
		a.deleteTextRange(obj, s, e)
		a.toast("Cut")
	} else {
		a.toast("Copied")
	}
}

func (a *App) pasteText(obj Obj) {
	if obj == nil || !IsEditable(obj) {
		return
	}
	if text := a.readClipboardText(); text != "" {
		a.insertTextAtCursor(obj, a.normalizePastedTextForField(obj, text))
		return
	}
	if a.bridge == nil {
		a.toast("Clipboard unavailable")
		return
	}
	target := obj
	go func(b *BridgeClient) {
		res, err := b.Call("ui.clipboard_read", map[string]any{}, 1500*time.Millisecond)
		if err != nil || res == nil {
			return
		}
		text := asString(res["text"], "")
		if text == "" {
			return
		}
		select {
		case a.clipboardResults <- clipboardResult{obj: target, text: text}:
		default:
		}
	}(a.bridge)
}

func (a *App) handleTextEditKey(ev sdlEvent) bool {
	obj := a.keyFocus
	if obj == nil || !IsEditable(obj) {
		return false
	}
	ctrl := ev.Mod&modCtrl != 0
	shift := ev.Mod&modShift != 0
	alt := ev.Mod&modAlt != 0
	sym := canonicalKeySym(ev.Sym)
	if !alt && sym == keyInsert {
		if ctrl && !shift {
			a.copyText(obj, false)
			return true
		}
		if shift && !ctrl {
			a.pasteText(obj)
			return true
		}
	}
	if ctrl && !alt {
		switch sym {
		case 'a':
			a.selectAllText(obj)
		case 'c':
			a.copyText(obj, false)
		case 'x':
			a.copyText(obj, true)
		case 'v':
			a.pasteText(obj)
		case 'z', 'y':
			// No per-field undo stack; keep the key from triggering file commands.
		case keyBackspace:
			a.deleteWordBackward(obj)
		case keyDelete, 1073741900:
			a.deleteWordForward(obj)
		case keyLeft:
			a.moveTextCursorWord(obj, -1)
		case keyRight:
			a.moveTextCursorWord(obj, 1)
		case keyHome:
			a.moveTextCursorTo(obj, 0, shift)
		case keyEnd:
			a.moveTextCursorTo(obj, len([]rune(GetTextareaText(obj))), shift)
		}
		return true
	}
	if alt {
		return true
	}
	switch sym {
	case keyBackspace:
		a.deleteTextBackward(obj)
	case keyDelete, 1073741900:
		a.deleteTextForward(obj)
	case keyLeft:
		a.moveTextCursor(obj, -1, shift)
	case keyRight:
		a.moveTextCursor(obj, 1, shift)
	case keyHome:
		a.moveTextCursorTo(obj, 0, shift)
	case keyEnd:
		a.moveTextCursorTo(obj, len([]rune(GetTextareaText(obj))), shift)
	case keyUp, keyDown:
		// All embedded fields are single-line; consume instead of navigating away.
	case keyReturn, keyKPEnter:
		a.handleEditableSubmit(obj)
	case keyEscape:
		a.handleEditableEscape(obj)
	case keyTab:
		return false
	default:
		// Printable characters arrive via SDL_TEXTINPUT.
	}
	return true
}

func (a *App) handleEditableSubmit(obj Obj) {
	if a.overlay != nil {
		if a.overlayID == "command_palette" {
			a.activatePaletteRow()
			return
		}
		a.submitOverlayPrimary()
		return
	}
	switch obj {
	case a.w("address_edit"):
		path := normalizePathInputText(strings.TrimSpace(GetTextareaText(obj)))
		a.addressMode = 0
		SetSubjectInt("address_mode", 0)
		a.clearKeyFocus()
		if path != "" {
			a.navigateTo(path, true)
		}
	case a.w("filter_edit"):
		// Live filter already applies; keep the field open on Enter.
	case a.w("search_query"):
		a.startSearch()
	case a.w("finder_input"):
		a.finderPending = strings.TrimSpace(GetTextareaText(obj))
		a.finderTimer = time.Now()
	}
}

func (a *App) handleEditableEscape(obj Obj) {
	if a.overlay != nil {
		a.closeOverlay()
		return
	}
	switch obj {
	case a.w("address_edit"):
		a.addressMode = 0
		SetSubjectInt("address_mode", 0)
		a.clearKeyFocus()
	case a.w("filter_edit"):
		if t := a.activeTab(); t != nil {
			t.Filter = ""
			SetTextareaText(a.w("filter_edit"), "")
			a.renderRows()
		}
		a.addressMode = 0
		SetSubjectInt("address_mode", 0)
		a.clearKeyFocus()
	case a.w("search_query"):
		a.showSearch = false
		SetSubjectBool("show_search", false)
		a.clearKeyFocus()
	case a.w("finder_input"):
		a.showFinder = false
		SetSubjectBool("show_finder", false)
		a.clearKeyFocus()
	default:
		a.clearKeyFocus()
	}
}

func (a *App) handleTextInput(text string) {
	if text == "" {
		return
	}
	if a.suppressNextText {
		a.suppressNextText = false
		return
	}
	if a.termFocused && a.showTerminal && a.activeScreen == "explorer" && a.overlay == nil {
		a.sendPTY(text)
		return
	}
	if a.overlay != nil {
		if a.overlayID == "context_menu" {
			a.menuTypeAhead(text)
			return
		}
		if ed := a.focusedEditable(); ed != nil {
			a.insertTextAtCursor(ed, text)
			if a.overlayID == "command_palette" {
				a.refreshPalette(GetTextareaText(ed))
			}
		}
		return
	}
	if ed := a.focusedEditable(); ed != nil {
		a.insertTextAtCursor(ed, text)
		return
	}
	if a.activeScreen == "explorer" {
		a.fileTypeAhead(text)
		return
	}
	if a.activeScreen == "settings" {
		if ed := a.focusedEditable(); ed != nil {
			a.insertTextAtCursor(ed, text)
		}
	}
}

// ---------- overlay / menu keyboard navigation ----------

func (a *App) setMenuHighlight(rows []Obj, index *int, idx int) {
	n := len(rows)
	if n == 0 {
		*index = 0
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	*index = idx
	for i, row := range rows {
		if row == nil {
			continue
		}
		SetChecked(row, i == idx)
	}
	if rows[idx] != nil {
		ScrollToView(rows[idx])
	}
}

func (a *App) moveMenu(delta int, wrap bool) {
	n := len(a.menuRows)
	if n == 0 {
		return
	}
	idx := a.menuIndex + delta
	if wrap {
		idx = ((idx % n) + n) % n
	}
	a.setMenuHighlight(a.menuRows, &a.menuIndex, idx)
}

func (a *App) activateMenuRow() {
	if a.menuIndex < 0 || a.menuIndex >= len(a.menuActions) {
		return
	}
	act := a.menuActions[a.menuIndex]
	if act != nil {
		act()
	}
}

func (a *App) movePalette(delta int) {
	n := len(a.paletteRows)
	if n == 0 {
		return
	}
	idx := ((a.paletteIndex+delta)%n + n) % n
	a.setMenuHighlight(a.paletteRows, &a.paletteIndex, idx)
}

func (a *App) activatePaletteRow() {
	if a.paletteIndex < 0 || a.paletteIndex >= len(a.paletteActions) {
		return
	}
	act := a.paletteActions[a.paletteIndex]
	if act != nil {
		act()
	}
}

func (a *App) menuTypeAhead(text string) {
	if len(a.menuRows) == 0 || len(a.menuItems) == 0 {
		return
	}
	needle := strings.ToLower(text)
	n := len(a.menuItems)
	for i := 1; i <= n; i++ {
		idx := (a.menuIndex + i) % n
		if strings.HasPrefix(strings.ToLower(a.menuItems[idx].Label), needle) {
			a.setMenuHighlight(a.menuRows, &a.menuIndex, idx)
			return
		}
	}
}

func (a *App) handleMenuKey(ev sdlEvent) bool {
	shift := ev.Mod&modShift != 0
	switch canonicalKeySym(ev.Sym) {
	case keyEscape:
		a.closeOverlay()
	case keyLeft:
		a.closeOverlay()
	case keyUp:
		a.moveMenu(-1, true)
	case keyDown:
		a.moveMenu(1, true)
	case keyHome:
		a.setMenuHighlight(a.menuRows, &a.menuIndex, 0)
	case keyEnd:
		a.setMenuHighlight(a.menuRows, &a.menuIndex, len(a.menuRows)-1)
	case keyPageUp:
		a.moveMenu(-5, true)
	case keyPageDown:
		a.moveMenu(5, true)
	case keyReturn, keyKPEnter, keySpace:
		a.activateMenuRow()
	case keyTab:
		a.moveMenu(-1, true)
		_ = shift
	default:
	}
	return true
}

func (a *App) handlePaletteKey(ev sdlEvent) bool {
	switch canonicalKeySym(ev.Sym) {
	case keyEscape:
		a.closeOverlay()
	case keyUp:
		a.movePalette(-1)
	case keyDown:
		a.movePalette(1)
	case keyHome:
		a.setMenuHighlight(a.paletteRows, &a.paletteIndex, 0)
	case keyEnd:
		a.setMenuHighlight(a.paletteRows, &a.paletteIndex, len(a.paletteRows)-1)
	case keyPageUp:
		a.movePalette(-8)
	case keyPageDown:
		a.movePalette(8)
	case keyReturn, keyKPEnter:
		if a.focusedEditable() != nil {
			a.activatePaletteRow()
		} else {
			a.activateFocused()
		}
	case keyTab:
		a.cycleFocus(a.overlay.Obj("root"), ev.Mod&modShift != 0)
	case keyBackspace, keyDelete:
		if ed := a.focusedEditable(); ed == nil {
			return true
		}
		if ed := a.focusedEditable(); ed != nil {
			if canonicalKeySym(ev.Sym) == keyBackspace {
				a.deleteTextBackward(ed)
			} else {
				a.deleteTextForward(ed)
			}
			a.refreshPalette(GetTextareaText(ed))
		}
	case keyLeft, keyRight, keyHomeCtrl:
		if ed := a.focusedEditable(); ed != nil {
			if canonicalKeySym(ev.Sym) == keyLeft {
				a.moveTextCursor(ed, -1, false)
			} else if canonicalKeySym(ev.Sym) == keyRight {
				a.moveTextCursor(ed, 1, false)
			}
		}
	}
	return true
}

const keyHomeCtrl = -1 // sentinel never produced by keyboard

func (a *App) submitOverlayPrimary() {
	if a.overlay == nil {
		return
	}
	if a.overlayID == "text_prompt" {
		if ok := a.overlay.Obj("tp_ok"); ok != nil {
			SendClicked(ok)
			return
		}
	}
	root := a.overlay.Obj("root")
	if root == nil {
		return
	}
	btn := FindFocusable(root, nil, true)
	if btn != nil && !IsEditable(btn) {
		SendClicked(btn)
	}
}

func (a *App) handleOverlayKey(ev sdlEvent) bool {
	if a.overlay == nil {
		return false
	}
	switch a.overlayID {
	case "context_menu":
		return a.handleMenuKey(ev)
	case "command_palette":
		return a.handlePaletteKey(ev)
	}
	sym := canonicalKeySym(ev.Sym)
	if sym == keyEscape {
		a.closeOverlay()
		return true
	}
	if ed := a.focusedEditable(); ed != nil {
		if a.handleTextEditKey(ev) {
			return true
		}
	}
	root := a.overlay.Obj("root")
	switch sym {
	case keyTab:
		a.cycleFocus(root, ev.Mod&modShift != 0)
	case keyReturn, keyKPEnter:
		if a.focusedEditable() != nil {
			a.submitOverlayPrimary()
		} else if a.keyFocus != nil {
			a.activateFocused()
		}
	case keySpace:
		if a.keyFocus != nil && !IsEditable(a.keyFocus) {
			a.activateFocused()
		}
	case keyUp:
		if a.focusedEditable() == nil {
			if a.keyFocus == nil || !AdjustObj(a.keyFocus, -1) {
				a.cycleFocus(root, true)
			}
		}
	case keyDown:
		if a.focusedEditable() == nil {
			if a.keyFocus == nil || !AdjustObj(a.keyFocus, 1) {
				a.cycleFocus(root, false)
			}
		}
	case keyLeft:
		if a.focusedEditable() == nil && a.keyFocus != nil {
			if !AdjustObj(a.keyFocus, -1) {
				a.cycleFocus(root, true)
			}
		}
	case keyRight:
		if a.focusedEditable() == nil && a.keyFocus != nil {
			if !AdjustObj(a.keyFocus, 1) {
				a.cycleFocus(root, false)
			}
		}
	}
	return true
}

// ---------- explorer keyboard navigation ----------

func (a *App) selectionIndex(t *Tab, vis []Entry) int {
	sel := a.selectedPrimary()
	if sel == "" {
		return -1
	}
	for i, e := range vis {
		if e.Path == sel {
			return i
		}
	}
	return -1
}

func (a *App) selectIndex(idx int, extend bool) {
	t := a.activeTab()
	if t == nil {
		return
	}
	vis := a.visibleEntries(t)
	if len(vis) == 0 {
		return
	}
	idx = clampInt(idx, 0, len(vis)-1)
	if extend {
		anchor := a.selAnchorPath
		anchorIdx := -1
		for i, e := range vis {
			if e.Path == anchor {
				anchorIdx = i
				break
			}
		}
		if anchorIdx < 0 {
			anchorIdx = idx
			a.selAnchorPath = vis[idx].Path
		}
		t.Selected = map[string]bool{}
		lo, hi := anchorIdx, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi && i < len(vis); i++ {
			t.Selected[vis[i].Path] = true
		}
		a.updateRowSelection()
		a.updateStatus()
		a.updatePreviewSelection()
		a.scrollEntryIntoView(t, vis[idx].Path)
		return
	}
	path := vis[idx].Path
	t.Selected = map[string]bool{path: true}
	a.selAnchorPath = path
	a.updateRowSelection()
	a.updateStatus()
	a.updatePreviewSelection()
	a.scrollEntryIntoView(t, path)
}

func (a *App) moveSelection(delta int, extend bool) {
	t := a.activeTab()
	if t == nil {
		return
	}
	vis := a.visibleEntries(t)
	if len(vis) == 0 {
		return
	}
	cur := a.selectionIndex(t, vis)
	if cur < 0 {
		if delta < 0 {
			a.selectIndex(len(vis)-1, false)
		} else {
			a.selectIndex(0, false)
		}
		if extend {
			a.selectIndex(a.selectionIndex(t, vis), true)
		}
		return
	}
	if !extend && a.selAnchorPath == "" {
		a.selAnchorPath = vis[cur].Path
	}
	next := cur + delta
	if next < 0 {
		next = 0
	}
	if next >= len(vis) {
		next = len(vis) - 1
	}
	a.selectIndex(next, extend)
}

func (a *App) scrollEntryIntoView(t *Tab, path string) {
	ps := a.activePaneState()
	if ps == nil || t == nil {
		return
	}
	vis := a.visibleEntries(t)
	idx := -1
	for i, e := range vis {
		if e.Path == path {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	var row Obj
	switch t.ViewMode {
	case "grid":
		if ps.grid != nil && idx < ps.grid.Len() {
			row = ps.grid.Root(idx)
		}
	case "tree":
		if ps.fileTree != nil && idx < ps.fileTree.Len() {
			row = ps.fileTree.Root(idx)
		}
	default:
		if ps.files != nil && idx < ps.files.Len() {
			row = ps.files.Root(idx)
		}
	}
	if row != nil {
		ScrollToView(row)
	}
}

func (a *App) pageRows() int {
	if ps := a.activePaneState(); ps != nil && ps.leaf != nil {
		_, _, _, h := ObjCoords(ps.leaf.Obj("file_list_scroll"))
		if h > 0 {
			scale := 1.0
			base := 28
			if t := a.activeTab(); t != nil {
				scale = a.tabIconScale(t)
				if t.ViewMode == "tree" {
					base = 24
				}
			}
			rowHeight := scaledRowHeight(base, scale)
			n := h / rowHeight
			if n < 1 {
				n = 1
			}
			return n
		}
	}
	return 10
}

func (a *App) gridColumnCount() int {
	if ps := a.activePaneState(); ps != nil && ps.leaf != nil {
		_, _, w, _ := ObjCoords(ps.leaf.Obj("file_grid_scroll"))
		if w > 0 {
			scale := 1.0
			if t := a.activeTab(); t != nil {
				scale = a.tabIconScale(t)
			}
			n := w / scaledGridCardWidth(scale)
			if n < 1 {
				n = 1
			}
			return n
		}
	}
	return 4
}

func (a *App) fileTypeAhead(text string) {
	now := time.Now()
	if now.Sub(a.typeAheadAt) > 900*time.Millisecond {
		a.typeAhead = ""
	}
	a.typeAhead += strings.ToLower(text)
	a.typeAheadAt = now
	t := a.activeTab()
	if t == nil {
		return
	}
	vis := a.visibleEntries(t)
	if len(vis) == 0 {
		return
	}
	start := a.selectionIndex(t, vis)
	for i := 1; i <= len(vis); i++ {
		idx := (start + i) % len(vis)
		if strings.HasPrefix(strings.ToLower(vis[idx].Name), a.typeAhead) {
			a.selectIndex(idx, false)
			return
		}
	}
}

func (a *App) handleExplorerKey(ev sdlEvent) {
	sym := canonicalKeySym(ev.Sym)
	shift := ev.Mod&modShift != 0
	switch sym {
	case keyEscape:
		if a.dnd.Mode != "" {
			a.cancelDnD(true)
			return
		}
		if a.addressMode != 0 {
			a.addressMode = 0
			SetSubjectInt("address_mode", 0)
			if sym == keyEscape && a.keyFocus != nil && IsEditable(a.keyFocus) {
				a.clearKeyFocus()
			}
			return
		}
		if a.keyFocus != nil {
			a.clearKeyFocus()
			return
		}
		if a.showSearch || a.showFinder || a.showTransfers {
			if a.showSearch {
				a.showSearch = false
				SetSubjectBool("show_search", false)
			}
			if a.showFinder {
				a.showFinder = false
				SetSubjectBool("show_finder", false)
			}
			if a.showTransfers {
				a.showTransfers = false
				SetSubjectBool("show_transfers", false)
			}
			return
		}
		if a.clipboardCut {
			a.clipboardCut = false
			a.clipboard = nil
			a.renderRows()
		}
		t := a.activeTab()
		if t != nil && len(t.Selected) > 0 {
			t.Selected = map[string]bool{}
			a.selAnchorPath = ""
			a.updateRowSelection()
			a.updateStatus()
			a.updatePreviewSelection()
		}
	case keyReturn, keyKPEnter:
		if a.keyFocus != nil {
			a.activateFocused()
		} else {
			a.openSelected()
		}
	case keyTab:
		a.cycleFocus(a.ex.Root(), shift)
	case keyUp:
		if a.activeTab() != nil && a.activeTab().ViewMode == "grid" {
			a.moveSelection(-a.gridColumnCount(), shift)
		} else {
			a.moveSelection(-1, shift)
		}
	case keyDown:
		if a.activeTab() != nil && a.activeTab().ViewMode == "grid" {
			a.moveSelection(a.gridColumnCount(), shift)
		} else {
			a.moveSelection(1, shift)
		}
	case keyLeft:
		if a.activeTab() != nil {
			switch a.activeTab().ViewMode {
			case "grid":
				a.moveSelection(-1, shift)
			case "tree":
				a.collapseSelectedOrGoUp()
			}
		}
	case keyRight:
		if a.activeTab() != nil {
			switch a.activeTab().ViewMode {
			case "grid":
				a.moveSelection(1, shift)
			case "tree":
				a.expandSelectedOrOpen()
			}
		}
	case keyHome:
		a.selectIndex(0, shift)
	case keyEnd:
		t := a.activeTab()
		if t != nil {
			a.selectIndex(len(a.visibleEntries(t))-1, shift)
		}
	case keyPageUp:
		a.moveSelection(-a.pageRows(), shift)
	case keyPageDown:
		a.moveSelection(a.pageRows(), shift)
	case keyBackspace:
		a.goUp()
	case keySpace:
		if a.keyFocus != nil {
			a.activateFocused()
		} else {
			a.togglePreview()
		}
	}
}

func (a *App) collapseSelectedOrGoUp() {
	t := a.activeTab()
	if t == nil {
		return
	}
	p := a.selectedPrimary()
	if p != "" {
		if a.fileTreeExpand[p] {
			delete(a.fileTreeExpand, p)
			a.renderRows()
			return
		}
	}
	a.goUp()
}

func (a *App) expandSelectedOrOpen() {
	t := a.activeTab()
	if t == nil {
		return
	}
	p := a.selectedPrimary()
	if p == "" {
		return
	}
	for _, e := range t.Entries {
		if e.Path == p && e.IsDir {
			if !a.fileTreeExpand[p] {
				a.fileTreeExpand[p] = true
				a.requestTree(p)
				a.renderRows()
				return
			}
			a.navigateTo(p, true)
			return
		}
	}
	a.openSelected()
}

func (a *App) handleKeyDown(ev sdlEvent) {
	if a.activeScreen == "settings" && a.recordingShortcut != "" {
		if a.captureShortcut(ev) {
			if shortcutProducesText(ev) {
				a.suppressNextText = true
			}
			return
		}
	}
	a.syncInputFocus()
	if a.overlay != nil {
		a.handleOverlayKey(ev)
		return
	}
	if a.activeScreen == "settings" {
		if a.handleSettingsKey(ev) {
			return
		}
	}
	if a.activeScreen == "explorer" {
		if ed := a.focusedEditable(); ed != nil {
			if a.runMatchedShortcut(ev, true) {
				return
			}
			if a.handleTextEditKey(ev) {
				return
			}
			if canonicalKeySym(ev.Sym) == keyTab {
				a.cycleFocus(a.ex.Root(), ev.Mod&modShift != 0)
				return
			}
			return
		}
		if a.keyFocus != nil && !IsEditable(a.keyFocus) {
			switch canonicalKeySym(ev.Sym) {
			case keyTab:
				a.cycleFocus(a.ex.Root(), ev.Mod&modShift != 0)
				return
			case keyReturn, keyKPEnter, keySpace:
				if canonicalKeySym(ev.Sym) == keySpace {
					a.suppressNextText = true
				}
				a.activateFocused()
				return
			case keyEscape:
				a.clearKeyFocus()
				return
			}
		}
		if a.runMatchedShortcut(ev, false) {
			return
		}
		a.handleExplorerKey(ev)
		return
	}
	if a.activeScreen == "settings" {
		if ed := a.focusedEditable(); ed != nil {
			if a.runMatchedShortcut(ev, true) {
				return
			}
			if a.handleTextEditKey(ev) {
				return
			}
			if canonicalKeySym(ev.Sym) == keyTab {
				a.cycleFocus(a.settingsView.Obj("root"), ev.Mod&modShift != 0)
				return
			}
			return
		}
		if a.runMatchedShortcut(ev, false) {
			return
		}
	}
}

func (a *App) handleSettingsKey(ev sdlEvent) bool {
	sym := canonicalKeySym(ev.Sym)
	if a.recordingShortcut != "" {
		return false
	}
	if sym == keyEscape {
		a.closeSettings()
		return true
	}
	if ed := a.focusedEditable(); ed != nil {
		return false
	}
	switch sym {
	case keyTab:
		a.cycleFocus(a.settingsView.Obj("root"), ev.Mod&modShift != 0)
		return true
	case keyReturn, keyKPEnter, keySpace:
		if a.keyFocus != nil {
			a.activateFocused()
			return true
		}
	case keyUp, keyLeft:
		if a.keyFocus != nil && AdjustObj(a.keyFocus, -1) {
			return true
		}
		a.cycleFocus(a.settingsView.Obj("root"), true)
		return true
	case keyDown, keyRight:
		if a.keyFocus != nil && AdjustObj(a.keyFocus, 1) {
			return true
		}
		a.cycleFocus(a.settingsView.Obj("root"), false)
		return true
	}
	return false
}

// ---------- touch / wheel ----------

func (a *App) handleTouchEvent(ev sdlEvent) {
	phase := ev.Down // 1 down, 2 motion, 0 up
	a.pointerX, a.pointerY = ev.X, ev.Y
	switch phase {
	case 1:
		a.hideTooltip()
		a.touchDown = true
		a.handleMouseButton(1, 1, ev.X, ev.Y)
	case 2:
		if a.touchDown {
			a.handleMouseMove(ev.X, ev.Y)
		}
	case 0:
		if a.touchDown {
			a.touchDown = false
			a.handleMouseButton(1, 0, ev.X, ev.Y)
		}
	}
}

func (a *App) handleWheelEvent(ev sdlEvent) {
	a.hideTooltip()
	a.pointerX, a.pointerY = ev.X, ev.Y
	ctrl := ev.Mod&modCtrl != 0
	if ctrl && a.activeScreen == "explorer" && a.overlay == nil {
		dir := 0
		if ev.WheelY > 0 {
			dir = 1
		} else if ev.WheelY < 0 {
			dir = -1
		}
		if a.showPreview {
			if panel := a.w("preview_panel"); panel != nil && pointInObj(panel, ev.X, ev.Y) {
				if dir != 0 {
					a.adjustPreviewZoom(dir)
					return
				}
			}
		}
		if a.settingsBool("layout", "ctrlWheelZoom", true) {
			if ps := a.paneAtPoint(ev.X, ev.Y); ps != nil && ps.leaf != nil {
				if dir != 0 {
					a.adjustPaneIconZoom(ps, dir)
					return
				}
			}
		}
	}
	root := a.activeFocusRoot()
	if root == nil {
		return
	}
	dx := -ev.WheelX * 48
	dy := ev.WheelY * 48
	ScrollAt(root, ev.X, ev.Y, dx, dy)
}

// clipboardResult is delivered from the clipboard-read goroutine back onto
// the main UI thread in pump().
type clipboardResult struct {
	obj      Obj
	text     string
	terminal bool
}

func (a *App) applyClipboardResults() {
	if a.clipboardResults == nil {
		return
	}
	for {
		select {
		case res := <-a.clipboardResults:
			if res.terminal {
				if a.termFocused && a.showTerminal {
					a.sendPTY(res.text)
				}
				continue
			}
			if res.obj != nil && a.keyFocus == res.obj && IsEditable(res.obj) {
				a.insertTextAtCursor(res.obj, a.normalizePastedTextForField(res.obj, res.text))
			}
		default:
			return
		}
	}
}

func (a *App) pasteTerminalText() {
	if text := a.readClipboardText(); text != "" {
		a.sendPTY(text)
		return
	}
	if a.bridge == nil {
		a.toast("Clipboard unavailable")
		return
	}
	go func(b *BridgeClient) {
		res, err := b.Call("ui.clipboard_read", map[string]any{}, 1500*time.Millisecond)
		if err != nil || res == nil {
			return
		}
		text := asString(res["text"], "")
		if text == "" {
			return
		}
		select {
		case a.clipboardResults <- clipboardResult{text: text, terminal: true}:
		default:
		}
	}(a.bridge)
}

func (a *App) openAddressBar() {
	a.addressMode = 1
	SetSubjectInt("address_mode", 1)
	if e := a.w("address_edit"); e != nil {
		SetTextareaText(e, a.currentDir())
		a.focusEditable(e, true)
	}
}

func (a *App) restoreClosedTab() {
	if len(a.closedTabPaths) == 0 {
		a.toast("No closed tab")
		return
	}
	path := a.closedTabPaths[len(a.closedTabPaths)-1]
	a.closedTabPaths = a.closedTabPaths[:len(a.closedTabPaths)-1]
	a.openNewTab(path)
}

func (a *App) stepTab(delta int) {
	p := a.activePane()
	if p == nil || len(p.Tabs) == 0 {
		return
	}
	n := len(p.Tabs)
	idx := ((p.Active+delta)%n + n) % n
	a.selectTabIndex(idx)
}

func (a *App) cycleTheme() {
	if len(themeOrder) == 0 {
		return
	}
	cur := themeKey(a.themeID)
	idx := 0
	for i, id := range themeOrder {
		if id == cur {
			idx = (i + 1) % len(themeOrder)
			break
		}
	}
	a.applyThemeID(themeOrder[idx])
	a.toast("Theme: " + themeOrder[idx])
}

func (a *App) focusPaneDirection(dir string) {
	active := a.activePaneState()
	if active == nil || active.leaf == nil {
		return
	}
	ax, ay, aw, ah := ObjCoords(active.leaf.Root())
	acx, acy := ax+aw/2, ay+ah/2
	bestID := ""
	bestDist := 1 << 30
	for id, ps := range a.paneUI {
		if id == a.activePaneID || ps == nil || ps.leaf == nil {
			continue
		}
		x, y, w, h := ObjCoords(ps.leaf.Root())
		cx, cy := x+w/2, y+h/2
		dx, dy := cx-acx, cy-acy
		switch dir {
		case "left":
			if dx >= 0 {
				continue
			}
		case "right":
			if dx <= 0 {
				continue
			}
		case "up":
			if dy >= 0 {
				continue
			}
		case "down":
			if dy <= 0 {
				continue
			}
		default:
			continue
		}
		dist := dx*dx + dy*dy
		if dist < bestDist {
			bestDist = dist
			bestID = id
		}
	}
	if bestID != "" {
		a.focusPane(bestID)
	}
}
