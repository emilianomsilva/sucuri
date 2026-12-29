package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"sucuri/worker/internal/protocol"
)

// wireError is an error that maps directly to a Protocol v1 error object.
type wireError struct {
	Code      string
	Message   string
	Retryable bool
	Details   map[string]any
}

func (e *wireError) Error() string { return e.Message }

func errf(code, format string, args ...any) *wireError {
	return &wireError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalidf(format string, args ...any) *wireError {
	return errf(protocol.ErrInvalidRequest, format, args...)
}

func unsupported(method string) *wireError {
	return errf(protocol.ErrUnsupportedMethod, "method %s is not served by this worker", method)
}

func toWireError(err error) *wireError {
	if err == nil {
		return nil
	}
	var we *wireError
	if errors.As(err, &we) {
		return we
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		return errf(protocol.ErrNotFound, "%v", err)
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, fs.ErrPermission) {
		return errf(protocol.ErrPermissionDenied, "%v", err)
	}
	if errors.Is(err, os.ErrExist) || errors.Is(err, fs.ErrExist) {
		return errf(protocol.ErrAlreadyExists, "%v", err)
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.ENOENT:
			return errf(protocol.ErrNotFound, "%v", err)
		case syscall.EACCES, syscall.EPERM:
			return errf(protocol.ErrPermissionDenied, "%v", err)
		case syscall.EEXIST:
			return errf(protocol.ErrAlreadyExists, "%v", err)
		}
	}
	return errf(protocol.ErrIOError, "%v", err)
}

// Params wraps decoded JSON request parameters.
type Params map[string]any

func decodeParams(raw json.RawMessage) (Params, error) {
	if len(strings.TrimSpace(string(raw))) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return Params{}, nil
	}
	var out map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, errf(protocol.ErrInvalidRequest, "invalid params: %v", err)
	}
	if out == nil {
		out = map[string]any{}
	}
	return Params(out), nil
}

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asBool(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return f, true
		}
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func asSlice(v any) ([]any, bool) {
	a, ok := v.([]any)
	return a, ok
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func (p Params) Str(key string) string {
	if v, ok := asString(p[key]); ok {
		return v
	}
	return ""
}

func (p Params) FirstStr(keys ...string) string {
	for _, k := range keys {
		if v, ok := asString(p[k]); ok && v != "" {
			return v
		}
	}
	return ""
}

func (p Params) Int(key string, def int64) int64 {
	if v, ok := asInt64(p[key]); ok {
		return v
	}
	return def
}

func (p Params) FirstInt(def int64, keys ...string) int64 {
	for _, k := range keys {
		if v, ok := asInt64(p[k]); ok {
			return v
		}
	}
	return def
}

func (p Params) Float(key string, def float64) float64 {
	if v, ok := asFloat64(p[key]); ok {
		return v
	}
	return def
}

func (p Params) Bool(key string, def bool) bool {
	if v, ok := asBool(p[key]); ok {
		return v
	}
	return def
}

func (p Params) FirstBool(def bool, keys ...string) bool {
	for _, k := range keys {
		if v, ok := asBool(p[k]); ok {
			return v
		}
	}
	return def
}

func (p Params) Array(key string) []any {
	a, _ := asSlice(p[key])
	return a
}

func (p Params) Object(key string) Params {
	m, ok := asMap(p[key])
	if !ok {
		return nil
	}
	return Params(m)
}

func (p Params) Strings(key string) []string {
	var out []string
	for _, v := range p.Array(key) {
		if s, ok := asString(v); ok {
			out = append(out, s)
		}
	}
	return out
}

// EffectiveOpts returns opts if present, otherwise p itself.
func (p Params) EffectiveOpts() Params {
	if o := p.Object("opts"); o != nil {
		return o
	}
	return p
}

func asStrings(v any) []string {
	var out []string
	a, _ := asSlice(v)
	for _, x := range a {
		if s, ok := asString(x); ok {
			out = append(out, s)
		}
	}
	return out
}

func stringSliceFromAny(v any) []string { return asStrings(v) }

// normalizeMethod maps legacy camelCase names to canonical protocol names.
func normalizeMethod(method string) string {
	if v, ok := legacyMethodAliases[method]; ok {
		return v
	}
	return method
}

var legacyMethodAliases = map[string]string{
	"fs.readText":                "fs.read_text",
	"fs.extractText":             "fs.extract_text",
	"fs.hashFile":                "fs.hash_file",
	"fs.probeMedia":              "fs.probe_media",
	"fs.gitStatus":               "fs.git_status",
	"fs.setStarred":              "fs.set_starred",
	"fs.starredPaths":            "fs.starred_paths",
	"fs.setEmblems":              "fs.set_emblems",
	"fs.setEmoji":                "fs.set_emoji",
	"fs.getFolderView":           "fs.get_folder_view",
	"fs.setFolderView":           "fs.set_folder_view",
	"fs.removeRecent":            "fs.remove_recent",
	"fs.recordRecent":            "fs.record_recent",
	"fs.listRecent":              "fs.list_recent",
	"fs.getMetadata":             "fs.get_metadata",
	"fs.setMetadata":             "fs.set_metadata",
	"fs.listTrash":               "fs.list_trash",
	"fs.xbelEntries":             "fs.xbel_entries",
	"fs.importXbel":              "fs.import_xbel",
	"fs.admin":                   "fs.admin",
	"fs.archiveCreate":           "fs.archive_create",
	"fs.archiveExtract":          "fs.archive_extract",
	"fs.archiveStatus":           "fs.archive_status",
	"fs.archiveCancel":           "fs.archive_cancel",
	"fs.extractZip":              "fs.extract_zip",
	"fs.zipPaths":                "fs.zip_paths",
	"fs.folderSize":              "fs.folder_size",
	"fs.indexSearch":             "fs.index_search",
	"fs.indexStatus":             "fs.index_status",
	"fs.indexRebuild":            "fs.index_rebuild",
	"config.getSettings":         "config.get_settings",
	"config.saveSettings":        "config.save_settings",
	"config.resetSettings":       "config.reset_settings",
	"config.listThemes":          "config.list_themes",
	"config.importTheme":         "config.import_theme",
	"session.save":               "session.save",
	"session.load":               "session.load",
	"system.templatesDir":        "system.templates_dir",
	"system.bookmarksDir":        "system.bookmarks_dir",
	"system.getBookmarks":        "system.get_bookmarks",
	"system.setBookmarks":        "system.set_bookmarks",
	"system.drives":              "system.drives",
	"system.mountable":           "system.mountable",
	"system.mount":               "system.mount",
	"system.unmount":             "system.unmount",
	"system.eject":               "system.eject",
	"system.listActions":         "system.list_actions",
	"system.runAction":           "system.run_action",
	"system.openPath":            "system.open_path",
	"system.openFiles":           "system.open_files",
	"system.openTerminal":        "system.open_terminal",
	"system.openEditor":          "system.open_editor",
	"system.runProgram":          "system.run_program",
	"system.runProgramInTerm":    "system.run_program_in_terminal",
	"system.openWith":            "system.open_with",
	"system.openWithApp":         "system.open_with_app",
	"system.setDefaultApp":       "system.set_default_app",
	"system.setWallpaper":        "system.set_wallpaper",
	"system.isDefaultManager":    "system.is_default_manager",
	"system.setDefaultManager":   "system.set_default_manager",
	"system.logError":            "system.log_error",
	"system.readLog":             "system.read_log",
	"system.clipboardWrite":      "system.clipboard_write",
	"system.clipboardWriteFiles": "system.clipboard_write_files",
	"system.clipboardReadFiles":  "system.clipboard_read_files",
	"system.clipboardReadText":   "system.clipboard_read_text",
	"system.setUndoStatus":       "system.set_undo_status",
	"system.searchEmojis":        "system.search_emojis",
	"thumb.cacheKey":             "thumb.cache_key",
	"thumb.cacheGet":             "thumb.cache_get",
	"thumb.cachePut":             "thumb.cache_put",
	"thumb.cacheTotal":           "thumb.cache_total",
	"thumb.cacheEvict":           "thumb.cache_evict",
	"thumb.freedesktopName":      "thumb.freedesktop_name",
	"thumb.generate":             "thumb.generate",
	"thumb.kind":                 "thumb.kind",
	"pdf.info":                   "pdf.info",
	"pdf.pages":                  "pdf.pages",
	"pdf.renderPage":             "pdf.render_page",
	"pdf.renderThumb":            "pdf.render_thumb",
	"pdf.extractText":            "pdf.extract_text",
	"sizer.start":                "sizer.start",
	"sizer.stop":                 "sizer.stop",
	"sizer.join":                 "sizer.join",
	"search.start":               "search.start",
	"search.cancel":              "search.cancel",
	"watch.start":                "watch.start",
	"watch.stop":                 "watch.stop",
	"transfer.start":             "transfer.start",
	"transfer.pause":             "transfer.pause",
	"transfer.resume":            "transfer.resume",
	"transfer.cancel":            "transfer.cancel",
	"transfer.resolve":           "transfer.resolve",
	"pty.open":                   "pty.open",
	"pty.write":                  "pty.write",
	"pty.resize":                 "pty.resize",
	"pty.close":                  "pty.close",
	"archive.list":               "archive.list",
	"archive.create":             "archive.create",
	"archive.extract":            "archive.extract",
	"hash.file":                  "hash.file",
}
