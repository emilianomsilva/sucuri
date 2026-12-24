// Package store owns Sucuri's persistent JSON state and the GTK bookmarks
// interop file. All writes are atomic and guarded by a mutex.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Bookmark is one sidebar bookmark entry.
type Bookmark struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

// Store is the process-local owner of Sucuri's config/data state.
type Store struct {
	mu        sync.Mutex
	configDir string
	dataDir   string
	cacheDir  string
	loaded    bool

	kv            map[string]json.RawMessage
	starred       []string
	recent        []string
	folderViews   map[string]string
	bookmarkNames []string
	bookmarkPaths []string
}

// HomeDir resolves HOME (or USERPROFILE/UserHomeDir on Windows).
func HomeDir() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	if h := os.Getenv("USERPROFILE"); h != "" {
		return h
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return os.TempDir()
}

func xdgBase(env string, unixFallback func() string, winFallback func() string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		return winFallback()
	}
	return unixFallback()
}

func windowsConfigBase() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	if d := os.Getenv("APPDATA"); d != "" {
		return d
	}
	return filepath.Join(HomeDir(), "AppData", "Roaming")
}

func windowsLocalBase() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	return filepath.Join(HomeDir(), "AppData", "Local")
}

func windowsCacheBase() string {
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		return d
	}
	return windowsLocalBase()
}

// ConfigRoot is $XDG_CONFIG_HOME (default ~/.config, or AppData on Windows).
func ConfigRoot() string {
	return xdgBase("XDG_CONFIG_HOME",
		func() string { return filepath.Join(HomeDir(), ".config") },
		windowsConfigBase)
}

// ConfigDir is $XDG_CONFIG_HOME/sucuri (or %APPDATA%\Sucuri on Windows).
func ConfigDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
			return filepath.Join(d, "sucuri")
		}
		return filepath.Join(windowsConfigBase(), "Sucuri")
	}
	return filepath.Join(ConfigRoot(), "sucuri")
}

// DataDir is $XDG_DATA_HOME/sucuri (or %LOCALAPPDATA%\Sucuri\data on Windows).
func DataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, "sucuri")
		}
		return filepath.Join(windowsLocalBase(), "Sucuri", "data")
	}
	return filepath.Join(xdgBase("XDG_DATA_HOME",
		func() string { return filepath.Join(HomeDir(), ".local", "share") },
		func() string { return filepath.Join(windowsLocalBase(), "Sucuri") }), "sucuri")
}

// CacheDir is $XDG_CACHE_HOME/sucuri (or %LOCALAPPDATA%\Sucuri\cache on Windows).
func CacheDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
			return filepath.Join(d, "sucuri")
		}
		return filepath.Join(windowsCacheBase(), "Sucuri", "cache")
	}
	return filepath.Join(xdgBase("XDG_CACHE_HOME",
		func() string { return filepath.Join(HomeDir(), ".cache") },
		func() string { return filepath.Join(windowsCacheBase(), "Sucuri") }), "sucuri")
}

// New creates a Store rooted at the current environment's XDG dirs.
func New() *Store {
	s := &Store{
		configDir:   ConfigDir(),
		dataDir:     DataDir(),
		cacheDir:    CacheDir(),
		kv:          make(map[string]json.RawMessage),
		folderViews: make(map[string]string),
	}
	_ = os.MkdirAll(s.configDir, 0o700)
	_ = os.MkdirAll(s.dataDir, 0o700)
	_ = os.MkdirAll(filepath.Join(s.cacheDir, "thumbnails"), 0o700)
	_ = os.MkdirAll(filepath.Join(s.cacheDir, "preview"), 0o700)
	return s
}

// WithDirs builds a Store with explicit roots (used by tests and future hosts).
func WithDirs(configDir, dataDir, cacheDir string) *Store {
	if configDir == "" {
		configDir = ConfigDir()
	}
	if dataDir == "" {
		dataDir = DataDir()
	}
	if cacheDir == "" {
		cacheDir = CacheDir()
	}
	return &Store{
		configDir:   configDir,
		dataDir:     dataDir,
		cacheDir:    cacheDir,
		kv:          make(map[string]json.RawMessage),
		folderViews: make(map[string]string),
	}
}

// ConfigDir returns the config root used by this store.
func (s *Store) ConfigDir() string { return s.configDir }

// DataDir returns the data root used by this store.
func (s *Store) DataDir() string { return s.dataDir }

// CacheDir returns the cache root used by this store.
func (s *Store) CacheDir() string { return s.cacheDir }

// ThumbnailCacheDir is the persistent thumbnail cache directory.
func (s *Store) ThumbnailCacheDir() string { return filepath.Join(s.cacheDir, "thumbnails") }

// PreviewCacheDir is the PDF/preview cache root.
func (s *Store) PreviewCacheDir() string { return filepath.Join(s.cacheDir, "preview") }

// AtomicWrite writes data to a temp file beside path and renames it into place.
func AtomicWrite(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ReadFileRaw returns file bytes or nil when the file does not exist.
func ReadFileRaw(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// WriteJSONFile writes v compactly + indented for human-maintained files.
func WriteJSONFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return AtomicWrite(path, data, 0o600)
}

func (s *Store) ensureLoadedLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	s.loadKVLocked()
	s.loadStringArrayLocked(filepath.Join(s.configDir, "starred.json"), &s.starred)
	s.loadStringArrayLocked(filepath.Join(s.configDir, "recent.json"), &s.recent)
	s.loadFolderViewsLocked()
	s.loadBookmarksJSONLocked()
	s.loadGTKBookmarksLocked()
}

func (s *Store) loadStringArrayLocked(path string, out *[]string) {
	data, err := ReadFileRaw(path)
	if err != nil || len(data) == 0 {
		return
	}
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*out = arr
	}
}

func (s *Store) saveStringArrayLocked(path string, arr []string) error {
	if arr == nil {
		arr = []string{}
	}
	return WriteJSONFile(path, arr)
}

func (s *Store) loadKVLocked() {
	data, err := ReadFileRaw(filepath.Join(s.configDir, "metadata-kv.json"))
	if err != nil || len(data) == 0 {
		return
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err == nil {
		s.kv = m
	}
}

func (s *Store) saveKVLocked() error {
	if s.kv == nil {
		s.kv = make(map[string]json.RawMessage)
	}
	return WriteJSONFile(filepath.Join(s.configDir, "metadata-kv.json"), s.kv)
}

func (s *Store) loadFolderViewsLocked() {
	s.folderViews = make(map[string]string)
	data, err := ReadFileRaw(filepath.Join(s.configDir, "folderViews.json"))
	if err != nil || len(data) == 0 {
		return
	}
	// Accept the Goose array shape [{path,value}] and a plain object map.
	var arr []struct {
		Path  string `json:"path"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(data, &arr); err == nil {
		for _, it := range arr {
			if it.Path != "" {
				s.folderViews[it.Path] = it.Value
			}
		}
		return
	}
	var obj map[string]string
	if err := json.Unmarshal(data, &obj); err == nil {
		for k, v := range obj {
			s.folderViews[k] = v
		}
	}
}

func (s *Store) saveFolderViewsLocked() error {
	type item struct {
		Path  string `json:"path"`
		Value string `json:"value"`
	}
	items := make([]item, 0, len(s.folderViews))
	for k, v := range s.folderViews {
		items = append(items, item{Path: k, Value: v})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	return WriteJSONFile(filepath.Join(s.configDir, "folderViews.json"), items)
}

// ---------- starred / recent / folder views / metadata-kv ----------

// Starred returns a copy of starred paths.
func (s *Store) Starred() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return append([]string(nil), s.starred...)
}

// IsStarred reports whether path is starred.
func (s *Store) IsStarred(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	for _, p := range s.starred {
		if p == path {
			return true
		}
	}
	return false
}

// SetStarred adds or removes path from starred.json.
func (s *Store) SetStarred(path string, value bool) error {
	if path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	out := make([]string, 0, len(s.starred)+1)
	for _, p := range s.starred {
		if p != path {
			out = append(out, p)
		}
	}
	if value {
		out = append(out, path)
	}
	s.starred = out
	return s.saveStringArrayLocked(filepath.Join(s.configDir, "starred.json"), s.starred)
}

// Recent returns recent paths oldest-to-newest (matching the Goose cap logic).
func (s *Store) Recent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return append([]string(nil), s.recent...)
}

// AddRecent appends path, deduping and retaining the newest 50 entries.
func (s *Store) AddRecent(path string) error {
	if path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	out := make([]string, 0, len(s.recent)+1)
	for _, p := range s.recent {
		if p != path {
			out = append(out, p)
		}
	}
	out = append(out, path)
	if len(out) > 50 {
		out = out[len(out)-50:]
	}
	s.recent = out
	return s.saveStringArrayLocked(filepath.Join(s.configDir, "recent.json"), s.recent)
}

// RemoveRecent drops path from recent.json.
func (s *Store) RemoveRecent(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	out := make([]string, 0, len(s.recent))
	for _, p := range s.recent {
		if p != path {
			out = append(out, p)
		}
	}
	s.recent = out
	return s.saveStringArrayLocked(filepath.Join(s.configDir, "recent.json"), s.recent)
}

// GetFolderView returns the stored folder view for path.
func (s *Store) GetFolderView(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return s.folderViews[path]
}

// SetFolderView stores a folder view mode for path.
func (s *Store) SetFolderView(path, value string) error {
	if path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if value == "" {
		delete(s.folderViews, path)
	} else {
		s.folderViews[path] = value
	}
	return s.saveFolderViewsLocked()
}

// KVGetRaw returns the raw JSON value for key.
func (s *Store) KVGetRaw(key string) (json.RawMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	v, ok := s.kv[key]
	if !ok {
		return nil, false
	}
	return append(json.RawMessage(nil), v...), true
}

// KVSetRaw stores raw JSON under key, deleting when remove is true.
func (s *Store) KVSetRaw(key string, raw json.RawMessage, remove bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if remove {
		delete(s.kv, key)
	} else {
		if !json.Valid(raw) {
			return fmt.Errorf("invalid JSON value for %s", key)
		}
		s.kv[key] = append(json.RawMessage(nil), raw...)
	}
	return s.saveKVLocked()
}

// Emoji returns the stored emoji string for path.
func (s *Store) Emoji(path string) string {
	raw, ok := s.KVGetRaw("emoji:" + path)
	if !ok {
		return ""
	}
	var out string
	_ = json.Unmarshal(raw, &out)
	return out
}

// SetEmoji stores an emoji string for path (empty removes it).
func (s *Store) SetEmoji(path, emoji string) error {
	if emoji == "" {
		return s.KVSetRaw("emoji:"+path, nil, true)
	}
	raw, _ := json.Marshal(emoji)
	return s.KVSetRaw("emoji:"+path, raw, false)
}

// Emblems returns stored emblems for path (always a valid JSON array).
func (s *Store) Emblems(path string) []string {
	raw, ok := s.KVGetRaw("emblems:" + path)
	if !ok {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// SetEmblems stores emblems for path.
func (s *Store) SetEmblems(path string, emblems []string) error {
	if emblems == nil {
		emblems = []string{}
	}
	raw, _ := json.Marshal(emblems)
	return s.KVSetRaw("emblems:"+path, raw, false)
}

// ---------- config / session / themes ----------

func resolveConfigDir(dir string) string {
	if dir != "" {
		return dir
	}
	return ConfigDir()
}

// LoadSettingsRaw reads settings.json or returns "{}".
func (s *Store) LoadSettingsRaw(configDir string) (json.RawMessage, error) {
	dir := resolveConfigDir(configDir)
	data, err := ReadFileRaw(filepath.Join(dir, "settings.json"))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(data) {
		return json.RawMessage(`{}`), nil
	}
	return json.RawMessage(data), nil
}

// SaveSettingsRaw atomically writes settings.json.
func (s *Store) SaveSettingsRaw(configDir string, raw json.RawMessage) error {
	dir := resolveConfigDir(configDir)
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	return AtomicWrite(filepath.Join(dir, "settings.json"), raw, 0o600)
}

// ResetSettings writes an empty settings object.
func (s *Store) ResetSettings(configDir string) error {
	return s.SaveSettingsRaw(configDir, json.RawMessage(`{}`))
}

// ListThemes returns raw theme JSON objects from <configDir>/themes/*.json.
func (s *Store) ListThemes(configDir string) ([]json.RawMessage, error) {
	dir := resolveConfigDir(configDir)
	themesDir := filepath.Join(dir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []json.RawMessage
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(themesDir, name))
		if err != nil || len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		if json.Valid(data) {
			out = append(out, json.RawMessage(data))
		}
	}
	return out, nil
}

// ValidateThemeID enforces a simple file-safe token (mirrors Goose/Rust).
func ValidateThemeID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// ImportTheme writes a validated theme object to themes/<id>.json.
func (s *Store) ImportTheme(configDir string, theme json.RawMessage) (json.RawMessage, error) {
	var obj struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(theme, &obj); err != nil {
		return nil, fmt.Errorf("theme is not a valid JSON object")
	}
	if !ValidateThemeID(obj.ID) {
		return nil, fmt.Errorf("theme id is not a valid file name")
	}
	dir := resolveConfigDir(configDir)
	themesDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themesDir, 0o700); err != nil {
		return nil, err
	}
	if err := AtomicWrite(filepath.Join(themesDir, obj.ID+".json"), theme, 0o600); err != nil {
		return nil, err
	}
	return theme, nil
}

// LoadSessionRaw reads session.json or nil when missing.
func (s *Store) LoadSessionRaw(sessionDir string) (json.RawMessage, error) {
	dir := resolveConfigDir(sessionDir)
	data, err := ReadFileRaw(filepath.Join(dir, "session.json"))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 || !json.Valid(data) {
		return nil, nil
	}
	return json.RawMessage(data), nil
}

// SaveSessionRaw atomically writes session.json.
func (s *Store) SaveSessionRaw(sessionDir string, raw json.RawMessage) error {
	dir := resolveConfigDir(sessionDir)
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	return AtomicWrite(filepath.Join(dir, "session.json"), raw, 0o600)
}
