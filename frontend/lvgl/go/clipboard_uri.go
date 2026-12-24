package main

import (
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

// parseClipboardPaths extracts local file paths from text/uri-list or a plain
// list of absolute paths copied by another file manager or editor.
func parseClipboardPaths(text, goos string) []string {
	if text == "" {
		return nil
	}
	lines := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	out := make([]string, 0, len(lines))
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if isFileURI(line) {
			if p, ok := fileURIToPath(line, goos); ok {
				add(p)
			}
			continue
		}
		line = strings.Trim(line, `"'`)
		if isLocalPathLine(line, goos) {
			add(line)
		}
	}
	return out
}

func isFileURI(s string) bool {
	return len(s) >= 5 && strings.EqualFold(s[:5], "file:")
}

func isDrivePath(s string) bool {
	return len(s) >= 3 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) &&
		s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func isLocalPathLine(line, goos string) bool {
	if goos == "windows" {
		return isDrivePath(line) || strings.HasPrefix(line, `\\`) || strings.HasPrefix(line, "//")
	}
	return strings.HasPrefix(line, "/")
}

// fileURIToPath converts a file:// URI to a native path for goos, including
// percent-decoding, file://localhost, Windows drive letters and UNC hosts.
func fileURIToPath(raw, goos string) (string, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if !isFileURI(s) {
		return "", false
	}
	rest := s[5:]
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
	} else if strings.HasPrefix(rest, "/") {
		// file:/absolute/path form: leave the leading slash as the path.
		rest = rest[1:]
	} else {
		return "", false
	}
	// Drop URI query/fragment delimiters; literal filenames use percent escapes.
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	host := ""
	path := "/"
	if strings.HasPrefix(rest, "/") {
		// file:///absolute/path
		path = rest
	} else if rest != "" {
		slash := strings.Index(rest, "/")
		if slash < 0 {
			host = rest
			path = "/"
		} else {
			host = rest[:slash]
			path = rest[slash:]
		}
	}
	if strings.EqualFold(host, "localhost") {
		host = ""
	}
	// file://C:/Users/file (uncommon but emitted by some shells).
	if goos == "windows" && len(host) == 2 && host[1] == ':' &&
		((host[0] >= 'A' && host[0] <= 'Z') || (host[0] >= 'a' && host[0] <= 'z')) {
		path = "/" + host + path
		host = ""
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return "", false
	}
	if goos == "windows" {
		if host != "" {
			p := `\\` + host + strings.ReplaceAll(decoded, "/", `\`)
			return p, true
		}
		if len(decoded) >= 3 && decoded[0] == '/' &&
			((decoded[1] >= 'A' && decoded[1] <= 'Z') || (decoded[1] >= 'a' && decoded[1] <= 'z')) &&
			decoded[2] == ':' {
			decoded = decoded[1:]
		}
		decoded = strings.ReplaceAll(decoded, "/", `\`)
		return decoded, true
	}
	if host != "" {
		return "//" + host + decoded, true
	}
	return decoded, true
}

func normalizePathInputText(text string) string {
	s := strings.TrimSpace(text)
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return text
	}
	if p, ok := fileURIToPath(s, runtime.GOOS); ok {
		return p
	}
	return text
}

func (a *App) isPathInputField(obj Obj) bool {
	if obj == nil {
		return false
	}
	if obj == a.w("address_edit") {
		return true
	}
	if a.overlay != nil {
		for _, id := range []string{"mc_dest", "ea_dest"} {
			if obj == a.overlay.Obj(id) {
				return true
			}
		}
	}
	return false
}

func (a *App) normalizePastedTextForField(obj Obj, text string) string {
	if a.isPathInputField(obj) {
		return normalizePathInputText(text)
	}
	return text
}

var clipboardReadFiles = func(a *App) ([]string, bool) {
	if a == nil || a.bridge == nil {
		return nil, false
	}
	res, err := a.bridge.Call("ui.clipboard_read_files", map[string]any{}, 1500*time.Millisecond)
	if err != nil || res == nil {
		return nil, false
	}
	return asStringSlice(res["paths"]), asBool(res["cut"], false)
}

// pasteInto resolves files from the external clipboard first, then parses SDL
// clipboard text/URI-list fallback, and only then uses Sucuri's internal
// file clipboard.
func (a *App) pasteInto(dest string) {
	if dest == "" {
		dest = a.currentDir()
	}
	paths, cut := clipboardReadFiles(a)
	if len(paths) == 0 {
		paths = parseClipboardPaths(a.readClipboardText(), runtime.GOOS)
		cut = false
	}
	if len(paths) == 0 && len(a.clipboard) > 0 {
		paths = append([]string(nil), a.clipboard...)
		cut = a.clipboardCut
	}
	// Keep paths that currently exist so stale clipboard entries do not toast
	// "Paste started" only to fail silently in the transfer worker.
	valid := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		a.toast("Clipboard has no files")
		return
	}
	srcs := make([]any, 0, len(valid))
	for _, p := range valid {
		srcs = append(srcs, p)
	}
	kind := "copy"
	if cut {
		kind = "move"
	}
	a.sendAction("file.paste", map[string]any{"dest_dir": dest, "srcs": srcs, "kind": kind})
	if cut {
		a.recordMoveUndo(valid, dest)
		a.clipboardCut = false
		a.clipboard = nil
		a.renderRows()
	}
	a.toast("Paste started")
}
