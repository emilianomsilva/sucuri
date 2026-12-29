package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func logClipboard(format string, args ...any) {
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "sucuri-clipboard.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	ts := time.Now().Format("2006-01-02 15:04:05.000")
	_, _ = fmt.Fprintf(f, "[%s] %s\n", ts, fmt.Sprintf(format, args...))
}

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
		logClipboard("clipboardReadFiles: no bridge")
		return nil, false
	}
	start := time.Now()
	res, err := a.bridge.Call("ui.clipboard_read_files", map[string]any{}, 350*time.Millisecond)
	elapsed := time.Since(start)
	if err != nil || res == nil {
		logClipboard("clipboardReadFiles: err=%v elapsed=%s", err, elapsed)
		return nil, false
	}
	paths := asStringSlice(res["paths"])
	cut := asBool(res["cut"], false)
	logClipboard("clipboardReadFiles: ok count=%d cut=%v elapsed=%s paths=%q", len(paths), cut, elapsed, paths)
	return paths, cut
}

func pathToFileURI(p, goos string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if goos == "windows" {
		norm := filepath.ToSlash(p)
		if strings.HasPrefix(norm, "//") {
			u := url.URL{Scheme: "file", Path: norm}
			return u.String()
		}
		if len(norm) >= 2 && norm[1] == ':' {
			u := url.URL{Scheme: "file", Path: "/" + norm}
			return u.String()
		}
	}
	if !strings.HasPrefix(p, "/") {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(p)}
	return u.String()
}

func pathsToFileURIList(paths []string, goos string) string {
	var b strings.Builder
	for _, p := range paths {
		uri := pathToFileURI(p, goos)
		if uri == "" {
			continue
		}
		b.WriteString(uri)
		b.WriteByte('\n')
	}
	return b.String()
}

func isSameOrSubpath(src, dest string) bool {
	absSrc, err1 := filepath.Abs(filepath.Clean(src))
	absDest, err2 := filepath.Abs(filepath.Clean(dest))
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absSrc, absDest)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// pasteInto resolves files using the SDL URI snapshot written by copySelected
// (fast, zero subprocess dependency, preserves cut across split panes), then
// checks the external OS file clipboard, then parses SDL text/URI-list, and
// only falls back to an un-snapshotted internal clipboard when SDL text is empty.
func (a *App) pasteInto(dest string) {
	if dest == "" {
		dest = a.currentDir()
	}
	rawText := a.readClipboardText()
	source := "none"
	var paths []string
	var cut bool

	if len(a.clipboard) > 0 && a.clipboardTextSnapshot != "" && rawText == a.clipboardTextSnapshot {
		source = "internal_snapshot"
		paths = append([]string(nil), a.clipboard...)
		cut = a.clipboardCut
		logClipboard("pasteInto: matched snapshot count=%d cut=%v paths=%q", len(paths), cut, paths)
	} else if len(a.clipboard) > 0 && !a.clipboardAt.IsZero() && time.Since(a.clipboardAt) < 5*time.Second && rawText == "" {
		source = "internal_fresh"
		paths = append([]string(nil), a.clipboard...)
		cut = a.clipboardCut
		logClipboard("pasteInto: fresh internal age=%s count=%d cut=%v paths=%q", time.Since(a.clipboardAt), len(paths), cut, paths)
	} else {
		extPaths, extCut := clipboardReadFiles(a)
		if len(extPaths) > 0 {
			source = "external"
			paths = extPaths
			cut = extCut
			// External clipboard now owns the copy/cut state; drop stale internal state.
			a.clipboard = nil
			a.clipboardCut = false
			a.clipboardAt = time.Time{}
			a.clipboardTextSnapshot = ""
		} else if rawText != "" {
			if a.clipboardTextSnapshot != "" && rawText != a.clipboardTextSnapshot {
				logClipboard("pasteInto: SDL text changed since copySelected; clearing stale internal clipboard")
				a.clipboard = nil
				a.clipboardCut = false
				a.clipboardAt = time.Time{}
				a.clipboardTextSnapshot = ""
			}
			parsed := parseClipboardPaths(rawText, runtime.GOOS)
			logClipboard("pasteInto: sdl_text len=%d parsed=%d paths=%q", len(rawText), len(parsed), parsed)
			if len(parsed) > 0 {
				source = "sdl_text"
				paths = parsed
				cut = false
			}
		} else if len(a.clipboard) > 0 && a.clipboardTextSnapshot == "" {
			source = "internal_fallback"
			paths = append([]string(nil), a.clipboard...)
			cut = a.clipboardCut
			logClipboard("pasteInto: internal fallback count=%d cut=%v paths=%q", len(paths), cut, paths)
		}
	}
	// Keep paths that currently exist so stale clipboard entries do not toast
	// "Paste started" only to fail silently in the transfer worker.
	// Also refuse pasting a directory into itself or any of its descendants.
	valid := make([]string, 0, len(paths))
	blockedRecursive := false
	for _, p := range paths {
		if p == "" {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if fi.IsDir() && isSameOrSubpath(p, dest) {
			logClipboard("pasteInto: BLOCKED recursive paste src=%q dest=%q source=%s", p, dest, source)
			blockedRecursive = true
			continue
		}
		valid = append(valid, p)
	}
	if len(valid) == 0 {
		if blockedRecursive {
			a.toast("Cannot paste folder into itself")
			return
		}
		logClipboard("pasteInto: dest=%q source=%s valid=0 (aborted)", dest, source)
		a.toast("Clipboard has no files")
		return
	}
	logClipboard("pasteInto: dest=%q source=%s cut=%v valid=%d paths=%q", dest, source, cut, len(valid), valid)
	srcs := make([]any, 0, len(valid))
	for _, p := range valid {
		srcs = append(srcs, p)
	}
	kind := "copy"
	verb := "Copying"
	if cut {
		kind = "move"
		verb = "Moving"
	}
	a.sendAction("file.paste", map[string]any{"dest_dir": dest, "srcs": srcs, "kind": kind})
	if cut {
		a.recordMoveUndo(valid, dest)
		a.clipboardCut = false
		a.clipboard = nil
		a.clipboardAt = time.Time{}
		a.clipboardTextSnapshot = ""
		a.renderRows()
	} else {
		a.recordCopyUndo(valid, dest)
	}
	if len(valid) == 1 {
		a.toast(fmt.Sprintf("%s %s...", verb, filepath.Base(valid[0])))
	} else {
		a.toast(fmt.Sprintf("%s %d items...", verb, len(valid)))
	}
}
