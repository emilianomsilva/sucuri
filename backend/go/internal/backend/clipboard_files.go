package backend

import (
	"net/url"
	"runtime"
	"strings"

	"sucuri/worker/internal/store"
)

// pathToFileURI encodes one local path as a text/uri-list entry. The produced
// path is percent-encoded while preserving separator slashes.
func pathToFileURI(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		norm := strings.ReplaceAll(p, `\`, "/")
		if strings.HasPrefix(norm, "//") {
			// UNC path \\server\share\file -> file://server/share/file
			return "file:" + store.PercentEncodePath(norm)
		}
		if len(norm) >= 2 && norm[1] == ':' {
			return "file:///" + store.PercentEncodePath(norm)
		}
		return "file://" + store.PercentEncodePath(norm)
	}
	if strings.HasPrefix(p, "/") {
		return "file://" + store.PercentEncodePath(p)
	}
	return "file:///" + store.PercentEncodePath(p)
}

func filePathsToList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		uri := pathToFileURI(p)
		if uri == "" {
			continue
		}
		b.WriteString(uri)
		b.WriteByte('\n')
	}
	return b.String()
}

// parseClipboardURIs accepts text/uri-list, GNOME x-special/gnome-copied-files
// (copy/cut header followed by URIs) and plain absolute path lists.
func parseClipboardURIs(text string) []string {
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
		low := strings.ToLower(line)
		if low == "copy" || low == "cut" {
			continue
		}
		if len(line) >= 5 && strings.EqualFold(line[:5], "file:") {
			if p, ok := clipboardFileURIToPath(line); ok {
				add(p)
			}
			continue
		}
		line = strings.Trim(line, `"'`)
		if isClipboardPath(line) {
			add(line)
		}
	}
	return out
}

func isClipboardPath(line string) bool {
	if runtime.GOOS == "windows" {
		if len(line) >= 3 && ((line[0] >= 'A' && line[0] <= 'Z') || (line[0] >= 'a' && line[0] <= 'z')) &&
			line[1] == ':' && (line[2] == '\\' || line[2] == '/') {
			return true
		}
		return strings.HasPrefix(line, `\\`) || strings.HasPrefix(line, "//")
	}
	return strings.HasPrefix(line, "/")
}

func clipboardFileURIToPath(raw string) (string, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if len(s) < 5 || !strings.EqualFold(s[:5], "file:") {
		return "", false
	}
	rest := s[5:]
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
	} else if strings.HasPrefix(rest, "/") {
		rest = rest[1:]
	} else {
		return "", false
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	host := ""
	path := "/"
	if strings.HasPrefix(rest, "/") {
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
	if runtime.GOOS == "windows" && len(host) == 2 && host[1] == ':' {
		path = "/" + host + path
		host = ""
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return "", false
	}
	if runtime.GOOS == "windows" {
		if host != "" {
			return `\\` + host + strings.ReplaceAll(decoded, "/", `\`), true
		}
		if len(decoded) >= 3 && decoded[0] == '/' && decoded[2] == ':' {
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

func clipboardGNOMECut(text string) (bool, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "cut":
			return true, true
		case "copy":
			return false, true
		}
		return false, false
	}
	return false, false
}
