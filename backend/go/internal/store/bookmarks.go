package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// GtkBookmarksPath returns $XDG_CONFIG_HOME/gtk-3.0/bookmarks.
func GtkBookmarksPath() string {
	return filepath.Join(ConfigRoot(), "gtk-3.0", "bookmarks")
}

func (s *Store) loadBookmarksJSONLocked() {
	data, err := ReadFileRaw(filepath.Join(s.configDir, "bookmarks.json"))
	if err != nil || len(data) == 0 {
		return
	}
	var arr []struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Path  string `json:"path"`
	}
	if err := json.Unmarshal(data, &arr); err != nil {
		return
	}
	for _, it := range arr {
		if it.Path == "" {
			continue
		}
		label := it.Label
		if label == "" {
			label = it.Name
		}
		s.bookmarkNames = append(s.bookmarkNames, label)
		s.bookmarkPaths = append(s.bookmarkPaths, it.Path)
	}
}

func (s *Store) loadGTKBookmarksLocked() {
	data, err := ReadFileRaw(GtkBookmarksPath())
	if err != nil || len(data) == 0 {
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for _, line := range lines {
		path, label, ok := ParseGTKBookmarkLine(line)
		if !ok || s.bookmarkPathIndexLocked(path) >= 0 {
			continue
		}
		s.bookmarkNames = append(s.bookmarkNames, label)
		s.bookmarkPaths = append(s.bookmarkPaths, path)
	}
}

func (s *Store) bookmarkPathIndexLocked(path string) int {
	for i, p := range s.bookmarkPaths {
		if p == path {
			return i
		}
	}
	return -1
}

// PercentEncodePath encodes UTF-8 bytes keeping '/' and unreserved chars.
func PercentEncodePath(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		safe := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '-' || c == '.' || c == '_' || c == '~'
		if safe {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

func hexVal(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	}
	return -1
}

// PercentDecode decodes %XX sequences.
func PercentDecode(s string) string {
	if !strings.ContainsRune(s, '%') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, lo := hexVal(s[i+1]), hexVal(s[i+2])
			if hi >= 0 && lo >= 0 {
				out = append(out, byte(hi<<4|lo))
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

// ParseGTKBookmarkLine parses one GTK bookmarks line into (path, label, ok).
func ParseGTKBookmarkLine(line string) (string, string, bool) {
	t := strings.TrimSpace(strings.TrimRight(line, "\r\n"))
	if t == "" || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	uri := t
	label := ""
	if sp := strings.IndexByte(t, ' '); sp >= 0 {
		uri = t[:sp]
		label = strings.TrimSpace(t[sp+1:])
	}
	if uri == "" || (!strings.Contains(uri, "://") && !strings.HasPrefix(uri, "/")) {
		return "", "", false
	}
	path := uri
	if strings.HasPrefix(uri, "file://") {
		decoded := PercentDecode(strings.TrimPrefix(uri, "file://"))
		if len(decoded) >= 3 && decoded[0] == '/' && ((decoded[1] >= 'A' && decoded[1] <= 'Z') || (decoded[1] >= 'a' && decoded[1] <= 'z')) && decoded[2] == ':' {
			decoded = strings.ReplaceAll(decoded[1:], "/", `\`)
		}
		path = decoded
	}
	return path, label, true
}

// Bookmarks returns a copy of the bookmark list.
func (s *Store) Bookmarks() []Bookmark {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	out := make([]Bookmark, 0, len(s.bookmarkPaths))
	for i, p := range s.bookmarkPaths {
		label := ""
		if i < len(s.bookmarkNames) {
			label = s.bookmarkNames[i]
		}
		out = append(out, Bookmark{Path: p, Label: label})
	}
	return out
}

// SetBookmarks replaces the bookmark list, persists bookmarks.json and syncs
// the GTK bookmarks file while preserving foreign lines.
func (s *Store) SetBookmarks(bookmarks []Bookmark) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	s.bookmarkNames = s.bookmarkNames[:0]
	s.bookmarkPaths = s.bookmarkPaths[:0]
	for _, b := range bookmarks {
		if b.Path == "" {
			continue
		}
		label := strings.ReplaceAll(strings.ReplaceAll(b.Label, "\r", " "), "\n", " ")
		s.bookmarkNames = append(s.bookmarkNames, label)
		s.bookmarkPaths = append(s.bookmarkPaths, b.Path)
	}
	if err := s.saveBookmarksLocked(); err != nil {
		return err
	}
	return s.syncBookmarksToGTKLocked()
}

func (s *Store) saveBookmarksLocked() error {
	type item struct {
		Name  string `json:"name"`
		Label string `json:"label,omitempty"`
		Path  string `json:"path"`
	}
	items := make([]item, 0, len(s.bookmarkPaths))
	for i, p := range s.bookmarkPaths {
		label := ""
		if i < len(s.bookmarkNames) {
			label = s.bookmarkNames[i]
		}
		items = append(items, item{Name: label, Label: label, Path: p})
	}
	return WriteJSONFile(filepath.Join(s.configDir, "bookmarks.json"), items)
}

func (s *Store) syncedPathsLocked() []string {
	data, err := ReadFileRaw(filepath.Join(s.configDir, "bookmarks-synced.txt"))
	if err != nil || len(data) == 0 {
		return nil
	}
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func bookmarkURI(path string) string {
	if strings.HasPrefix(path, "file://") {
		return path
	}
	if strings.Contains(path, "://") {
		return path
	}
	if len(path) >= 2 && ((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) && path[1] == ':' {
		return "file:///" + PercentEncodePath(strings.ReplaceAll(path, `\`, "/"))
	}
	return "file://" + PercentEncodePath(path)
}

func (s *Store) syncBookmarksToGTKLocked() error {
	if runtime.GOOS == "windows" {
		return nil
	}
	drop := make(map[string]bool)
	for _, p := range s.syncedPathsLocked() {
		drop[p] = true
	}
	for _, p := range s.bookmarkPaths {
		drop[p] = true
	}

	gtkPath := GtkBookmarksPath()
	oldContent, _ := ReadFileRaw(gtkPath)
	var body strings.Builder
	if len(oldContent) > 0 {
		var keptLines []string
		for _, line := range strings.Split(strings.ReplaceAll(string(oldContent), "\r\n", "\n"), "\n") {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			if path, _, ok := ParseGTKBookmarkLine(line); ok && drop[path] {
				continue
			}
			keptLines = append(keptLines, line)
		}
		for _, line := range keptLines {
			body.WriteString(line)
			body.WriteByte('\n')
		}
	}
	for i, p := range s.bookmarkPaths {
		body.WriteString(bookmarkURI(p))
		if i < len(s.bookmarkNames) {
			label := strings.TrimSpace(s.bookmarkNames[i])
			if label != "" {
				body.WriteByte(' ')
				body.WriteString(label)
			}
		}
		body.WriteByte('\n')
	}
	newState := strings.Join(s.bookmarkPaths, "\n")
	if len(s.bookmarkPaths) > 0 {
		newState += "\n"
	}

	oldStateBytes, _ := ReadFileRaw(filepath.Join(s.configDir, "bookmarks-synced.txt"))
	if body.String() == string(oldContent) && newState == string(oldStateBytes) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(gtkPath), 0o700); err != nil {
		return err
	}
	if err := AtomicWrite(gtkPath, []byte(body.String()), 0o600); err != nil {
		return err
	}
	if newState != string(oldStateBytes) {
		if err := AtomicWrite(filepath.Join(s.configDir, "bookmarks-synced.txt"), []byte(newState), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// MarshalJSON is a helper for tests.
func (b Bookmark) MarshalJSON() ([]byte, error) {
	type alias Bookmark
	return json.Marshal(alias(b))
}
