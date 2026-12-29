package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

func (a *App) toggleFullscreen() {
	on := !IsFullscreen()
	SetFullscreen(on)
	if on {
		a.toast("Fullscreen")
	} else {
		a.toast("Windowed")
	}
}

func (a *App) toggleTerminal() {
	if a.showTerminal {
		a.showTerminal = false
		a.termFocused = false
		SetSubjectBool("show_terminal", false)
		a.notifyLayout()
		return
	}
	a.showTerminal = true
	SetSubjectBool("show_terminal", true)
	a.termFocused = true
	a.clearKeyFocus()
	a.ensurePTY()
	a.notifyLayout()
}

func (a *App) syncPTYSize(force bool) {
	if !a.showTerminal || !a.ptyStarted || a.bridge == nil {
		return
	}
	view := a.w("terminal_view")
	if view == nil {
		return
	}
	_, _, w, h := ObjCoords(view)
	cols := w / 7
	rows := h / 15
	if cols < 20 {
		cols = 20
	}
	if rows < 3 {
		rows = 3
	}
	if !force && cols == a.termCols && rows == a.termRows {
		return
	}
	a.termCols = cols
	a.termRows = rows
	a.bridge.Request("ui.pty_resize", map[string]any{"session_id": a.ptySession, "cols": cols, "rows": rows})
}

func (a *App) openExtractArchive(path string) {
	a.extractPath = path
	o := a.openOverlay("extract_archive")
	if o == nil {
		return
	}
	dest := a.currentDir()
	if dest == "" {
		dest = a.home
	}
	SetTextareaText(o.Obj("ea_dest"), dest)
	SetTextareaText(o.Obj("ea_pass"), "")
	setSettingsError(o.Obj("ea_error"), "")
}

func (a *App) openMoveCopy(mode string, srcs []string) {
	if len(srcs) == 0 {
		srcs = a.selectedPaths()
	}
	if len(srcs) == 0 {
		a.toast("Select items first")
		return
	}
	a.moveCopyMode = mode
	a.moveCopySrcs = append([]string(nil), srcs...)
	o := a.openOverlay("move_copy")
	if o == nil {
		return
	}
	dest := a.currentDir()
	if dest == "" {
		dest = a.home
	}
	SetTextareaText(o.Obj("mc_dest"), dest)
	if dd := o.Obj("mc_conflict"); dd != nil {
		policy := settingString(a.settings, "files", "conflictPolicy", "ask")
		idx := 0
		switch policy {
		case "overwrite":
			idx = 1
		case "skip":
			idx = 2
		case "keep_both":
			idx = 3
		}
		SetDropdownSelected(dd, idx)
	}
	if list := o.Obj("mc_places"); list != nil {
		var items []ActionRowItem
		var actions []func()
		seen := map[string]bool{}
		add := func(label, path string) {
			if path == "" || seen[path] {
				return
			}
			seen[path] = true
			items = append(items, ActionRowItem{Label: label, Detail: path})
			p := path
			actions = append(actions, func() {
				if a.overlay != nil && a.overlayID == "move_copy" {
					SetTextareaText(a.overlay.Obj("mc_dest"), p)
				}
			})
		}
		for _, pl := range a.places {
			add(pl.Label, pl.Path)
		}
		add("Home", a.home)
		for _, bm := range a.bookmarks {
			add(bm.Label, bm.Path)
		}
		add("Current folder", a.currentDir())
		a.renderActionRows("movecopy", list, items, actions)
	}
}

func (a *App) promptCreateLink(kind string, targets []string) {
	if len(targets) == 0 {
		return
	}
	target := targets[0]
	title := "Link name:"
	if kind == "hardlink" {
		title = "Hard link name:"
	}
	a.openTextPrompt(title, filepath.Base(target)+".link", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		linkPath := filepath.Join(filepath.Dir(target), name)
		a.sendAction("file."+kind, map[string]any{
			"path": linkPath, "target": target, "target_name": target, "targetName": target,
		})
	})
}

func (a *App) openBatchRename() {
	sel := a.selectedPaths()
	primary := a.selectedPrimary()
	if primary == "" {
		a.toast("Select files to rename")
		return
	}
	if len(sel) == 0 {
		sel = append(sel, primary)
	}
	a.batchRenamePath = append([]string(nil), sel...)
	o := a.openOverlay("batch_rename")
	if o == nil {
		return
	}
	SetTextareaText(o.Obj("br_pattern"), "{name}_{n:3}.{ext}")
	SetTextareaText(o.Obj("br_find"), "")
	SetTextareaText(o.Obj("br_replace"), "")
	if chk := o.Obj("br_regex"); chk != nil {
		SetChecked(chk, false)
	}
	setSettingsError(o.Obj("br_error"), "")
	a.updateBatchRenamePreview()
}

func (a *App) batchRenameInputs() (pattern, find, replace string, useRegex bool, err error) {
	if a.overlay == nil || a.overlayID != "batch_rename" {
		err = fmt.Errorf("dialog closed")
		return
	}
	pattern = GetTextareaText(a.overlay.Obj("br_pattern"))
	find = GetTextareaText(a.overlay.Obj("br_find"))
	replace = GetTextareaText(a.overlay.Obj("br_replace"))
	if chk := a.overlay.Obj("br_regex"); chk != nil {
		useRegex = IsChecked(chk)
	}
	return
}

var numTokenRE = regexp.MustCompile(`(?i)\{n(?::([0-9]+))?\}`)

func (a *App) computeBatchRename() ([]any, string, error) {
	pattern, find, replace, useRegex, err := a.batchRenameInputs()
	if err != nil {
		return nil, "", err
	}
	var re *regexp.Regexp
	if useRegex && find != "" {
		re, err = regexp.Compile(find)
		if err != nil {
			return nil, "Invalid regex: " + err.Error(), err
		}
	}
	taken := map[string]bool{}
	steps := make([]any, 0, len(a.batchRenamePath))
	for i, p := range a.batchRenamePath {
		orig := filepath.Base(p)
		work := orig
		if find != "" {
			if useRegex {
				work = re.ReplaceAllString(work, replace)
			} else {
				work = strings.ReplaceAll(work, find, replace)
			}
		}
		dot := strings.LastIndex(work, ".")
		stem, ext := work, ""
		if dot > 0 {
			stem, ext = work[:dot], work[dot+1:]
		}
		out := pattern
		if out == "" {
			out = work
		}
		replaceCI := func(s, token, val string) string {
			reTok := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(token))
			return reTok.ReplaceAllString(s, val)
		}
		out = replaceCI(out, "{name}", stem)
		out = replaceCI(out, "{ext}", ext)
		out = numTokenRE.ReplaceAllStringFunc(out, func(m string) string {
			sub := numTokenRE.FindStringSubmatch(m)
			width := 1
			if len(sub) > 1 && sub[1] != "" {
				fmt.Sscanf(sub[1], "%d", &width)
				if width < 1 {
					width = 1
				}
				if width > 10 {
					width = 10
				}
			}
			return fmt.Sprintf("%0*d", width, i+1)
		})
		if strings.HasSuffix(out, ".") && ext == "" {
			out = strings.TrimSuffix(out, ".")
		}
		finalName := out
		suffix := 2
		for taken[finalName] {
			d2 := strings.LastIndex(finalName, ".")
			if d2 > 0 {
				base := strings.TrimSuffix(finalName, finalName[d2:])
				finalName = fmt.Sprintf("%s (%d)%s", base, suffix, finalName[d2:])
			} else {
				finalName = fmt.Sprintf("%s (%d)", out, suffix)
			}
			suffix++
		}
		taken[finalName] = true
		steps = append(steps, map[string]any{"old": orig, "new": finalName})
	}
	return steps, "", nil
}

func (a *App) updateBatchRenamePreview() {
	if a.overlayID != "batch_rename" {
		return
	}
	steps, errMsg, err := a.computeBatchRename()
	if err != nil || errMsg != "" {
		a.batchRenameSteps = nil
		if a.overlay != nil {
			setSettingsError(a.overlay.Obj("br_error"), errMsg)
		}
		return
	}
	setSettingsError(a.overlay.Obj("br_error"), "")
	a.batchRenameSteps = steps
	if a.overlay != nil && len(steps) > 0 {
		var b strings.Builder
		for i, st := range steps {
			if i >= 8 {
				b.WriteString("…")
				break
			}
			if m, ok := st.(map[string]any); ok {
				if i > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(asString(m["old"], "") + " → " + asString(m["new"], ""))
			}
		}
		SetLabelText(a.overlay.Obj("br_preview"), b.String())
	}
}

func (a *App) applyBatchRename() {
	if a.overlayID != "batch_rename" || a.overlay == nil {
		return
	}
	steps, errMsg, err := a.computeBatchRename()
	if err != nil || errMsg != "" {
		setSettingsError(a.overlay.Obj("br_error"), errMsg)
		return
	}
	changed := make([]any, 0, len(steps))
	for _, st := range steps {
		if m, ok := st.(map[string]any); ok && asString(m["old"], "") != asString(m["new"], "") {
			changed = append(changed, st)
		}
	}
	if len(changed) == 0 {
		a.toast("No files to rename")
		return
	}
	dir := a.currentDir()
	a.sendAction("file.batchRename", map[string]any{"dir": dir, "steps": changed})
	a.batchRenamePath = nil
	a.batchRenameSteps = nil
	a.closeOverlay()
	a.toast("Renaming files…")
}

func (a *App) openSelectMatching() {
	o := a.openOverlay("select_matching")
	if o == nil {
		return
	}
	SetTextareaText(o.Obj("sm_pattern"), "")
	a.selectMatchPrev = 0
	SetLabelText(o.Obj("sm_count"), "0 matching")
}

func (a *App) matchingEntries(pattern string) []Entry {
	pattern = strings.TrimSpace(pattern)
	t := a.activeTab()
	if t == nil || pattern == "" {
		return nil
	}
	entries := a.visibleEntries(t)
	out := make([]Entry, 0)
	wild := strings.ContainsAny(pattern, "*?[]")
	for _, e := range entries {
		if wild {
			if ok, _ := filepath.Match(strings.ToLower(pattern), strings.ToLower(e.Name)); ok {
				out = append(out, e)
			}
		} else if strings.Contains(strings.ToLower(e.Name), strings.ToLower(pattern)) {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) updateSelectMatchingCount() {
	if a.overlayID != "select_matching" || a.overlay == nil {
		return
	}
	pattern := GetTextareaText(a.overlay.Obj("sm_pattern"))
	matches := a.matchingEntries(pattern)
	a.selectMatchPrev = len(matches)
	SetLabelText(a.overlay.Obj("sm_count"), fmt.Sprintf("%d matching", len(matches)))
}

func (a *App) applySelectMatching() {
	if a.overlayID != "select_matching" || a.overlay == nil {
		return
	}
	pattern := strings.TrimSpace(GetTextareaText(a.overlay.Obj("sm_pattern")))
	if pattern == "" {
		setSettingsError(a.overlay.Obj("sm_error"), "Pattern is empty.")
		return
	}
	matches := a.matchingEntries(pattern)
	t := a.activeTab()
	if t != nil {
		t.Selected = make(map[string]bool, len(matches))
		for _, e := range matches {
			t.Selected[e.Path] = true
		}
		a.updateRowSelection()
		a.updateStatus()
	}
	a.closeOverlay()
}

func (a *App) openRunProgram(path string) {
	a.runProgramPath = path
	o := a.openOverlay("run_program")
	if o == nil {
		return
	}
	SetLabelText(o.Obj("rp_path"), path)
	SetLabelText(o.Obj("rp_desc"), "Do you want to run this file, or display its contents?")
}

func (a *App) submitRunProgram(choice string) {
	path := a.runProgramPath
	if path == "" {
		if p := a.selectedPrimary(); p != "" {
			path = p
		}
	}
	a.runProgramPath = ""
	a.closeOverlay()
	if path == "" {
		return
	}
	switch choice {
	case "run":
		a.sendAction("system.run_program", map[string]any{"path": path})
	case "terminal":
		a.sendAction("system.run_program_in_terminal", map[string]any{"path": path})
	default:
		if !a.showPreview {
			a.togglePreview()
		}
		a.requestPreview(path)
	}
}

var chooserColumns = []string{"size", "modified", "type", "created", "accessed", "owner", "group", "permissions"}

func (a *App) openColumnChooser() {
	o := a.openOverlay("column_chooser")
	if o == nil {
		return
	}
	cols := settingStringSlice(a.settings, "layout", "listColumns")
	if len(cols) == 0 {
		cols = []string{"size", "modified", "type"}
	}
	ordered := make([]string, 0, len(chooserColumns))
	for _, c := range cols {
		if containsString(chooserColumns, c) && !containsString(ordered, c) {
			ordered = append(ordered, c)
		}
	}
	for _, c := range chooserColumns {
		if !containsString(ordered, c) {
			ordered = append(ordered, c)
		}
	}
	a.columnCols = ordered
	a.columnActive = ""
	for _, c := range chooserColumns {
		chk := o.Obj("cc_col_" + c)
		if chk != nil {
			SetChecked(chk, containsString(cols, c))
		}
	}
	caps := settingStringSlice(a.settings, "layout", "gridCaptions")
	for i, id := range []string{"cc_cap1", "cc_cap2"} {
		dd := o.Obj(id)
		if dd == nil {
			continue
		}
		idx := 0
		if i < len(caps) {
			for j, c := range chooserColumns {
				if c == caps[i] {
					idx = j + 1
					break
				}
			}
		}
		SetDropdownSelected(dd, idx)
	}
}

func (a *App) checkedChooserColumns() []string {
	if a.overlay == nil || a.overlayID != "column_chooser" {
		return nil
	}
	order := a.columnCols
	if len(order) == 0 {
		order = chooserColumns
	}
	var out []string
	for _, c := range order {
		if chk := a.overlay.Obj("cc_col_" + c); chk != nil && IsChecked(chk) {
			out = append(out, c)
		}
	}
	return out
}

func (a *App) applyColumnChooser() {
	if a.overlayID != "column_chooser" || a.overlay == nil {
		return
	}
	cols := a.checkedChooserColumns()
	if len(cols) == 0 {
		cols = []string{"size", "modified", "type"}
	}
	a.setSettingsChoice("layout", "listColumns", toAnyStrings(cols))
	caps := []string{}
	for _, id := range []string{"cc_cap1", "cc_cap2"} {
		if dd := a.overlay.Obj(id); dd != nil {
			idx := GetDropdownSelected(dd)
			if idx > 0 && idx-1 < len(chooserColumns) {
				caps = append(caps, chooserColumns[idx-1])
			}
		}
	}
	a.setSettingsChoice("layout", "gridCaptions", toAnyStrings(caps))
	a.saveSettings()
	a.closeOverlay()
	a.renderAll()
}

func (a *App) moveColumnChooser(delta int) {
	if a.overlayID != "column_chooser" || a.overlay == nil {
		return
	}
	cols := a.checkedChooserColumns()
	if len(cols) == 0 {
		return
	}
	active := a.columnActive
	if active == "" || !containsString(cols, active) {
		active = cols[0]
	}
	// Rebuild full order around the active column.
	full := append([]string(nil), a.columnCols...)
	if len(full) == 0 {
		full = append([]string(nil), chooserColumns...)
	}
	idx := -1
	for i, c := range full {
		if c == active {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	nidx := idx + delta
	if nidx < 0 || nidx >= len(full) {
		return
	}
	full[idx], full[nidx] = full[nidx], full[idx]
	a.columnCols = full
	// Reflect order in checkboxes by flipping relevance is not visual; retain states.
	a.renderColumnChooserList()
}

func (a *App) renderColumnChooserList() {
	if a.overlayID != "column_chooser" || a.overlay == nil {
		return
	}
	list := a.overlay.Obj("cc_list")
	if list == nil {
		return
	}
	// Reordering children in the generated list keeps the dialog order visible.
	_ = list
	for i, c := range a.columnCols {
		if chk := a.overlay.Obj("cc_col_" + c); chk != nil {
			MoveObjToIndex(chk, i)
		}
	}
}

func (a *App) resetColumnChooser() {
	if a.overlayID != "column_chooser" || a.overlay == nil {
		return
	}
	a.columnCols = append([]string(nil), chooserColumns...)
	for _, c := range chooserColumns {
		if chk := a.overlay.Obj("cc_col_" + c); chk != nil {
			SetChecked(chk, c == "size" || c == "modified" || c == "type")
		}
	}
	if dd := a.overlay.Obj("cc_cap1"); dd != nil {
		SetDropdownSelected(dd, 0)
	}
	if dd := a.overlay.Obj("cc_cap2"); dd != nil {
		SetDropdownSelected(dd, 0)
	}
	a.renderColumnChooserList()
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func settingStringSlice(m map[string]any, section, key string) []string {
	if m == nil {
		return nil
	}
	v := nestedVal(m, section, key)
	return asStringSlice(v)
}

func (a *App) onColumnChoiceChanged(target Obj) {
	if a.overlay == nil || a.overlayID != "column_chooser" {
		return
	}
	for _, c := range chooserColumns {
		if chk := a.overlay.Obj("cc_col_" + c); chk != nil && chk == target {
			a.columnActive = c
			return
		}
	}
}
