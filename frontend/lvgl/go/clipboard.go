package main

import "strings"

// Clipboard text hooks are variables so unit tests can verify copy behavior
// without requiring an interactive SDL clipboard.
var clipboardSetText = SetClipboardText
var clipboardGetText = GetClipboardText

func (a *App) setClipboardText(text string) bool {
	if text == "" {
		return false
	}
	if clipboardSetText != nil && clipboardSetText(text) {
		return true
	}
	// Fallback for environments where SDL's clipboard is unavailable (for
	// example when an optional Protocol v1 bridge supplies its own backend).
	if a.bridge != nil {
		a.sendAction("clipboard.write_text", map[string]any{"text": text})
		return true
	}
	return false
}

func (a *App) copyPathsToClipboard(paths []string) {
	if len(paths) == 0 {
		return
	}
	if a.setClipboardText(strings.Join(paths, "\n")) {
		a.toast("Path copied")
	} else {
		a.toast("Copy path failed")
	}
}

func (a *App) copyPathToClipboard() {
	sel := a.selectedPaths()
	if len(sel) == 0 {
		sel = []string{a.currentDir()}
	}
	a.copyPathsToClipboard(sel)
}

func (a *App) readClipboardText() string {
	if clipboardGetText == nil {
		return ""
	}
	return clipboardGetText()
}
