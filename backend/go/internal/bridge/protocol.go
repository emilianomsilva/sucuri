package bridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// UI Protocol v1 command and event names. The wire framing and envelope
// shapes reuse Sucuri Protocol v1 frames.
const (
	ProtocolVersion = 1
	MaxFrameBytes   = 16 * 1024 * 1024
)

const (
	MethodHello              = "protocol.hello"
	MethodShutdown           = "protocol.shutdown"
	MethodInit               = "bridge.init"
	MethodNavigate           = "ui.navigate"
	MethodOpenPaths          = "ui.open_paths"
	MethodAction             = "ui.action"
	MethodSettings           = "ui.settings_changed"
	MethodLayout             = "ui.layout_changed"
	MethodBookmarks          = "ui.bookmarks_changed"
	MethodThumbnail          = "ui.request_thumbnail"
	MethodPreview            = "ui.request_preview"
	MethodPDFPage            = "ui.request_pdf_page"
	MethodTreeList           = "ui.tree_list"
	MethodTemplatesList      = "ui.templates_list"
	MethodSizerRequest       = "ui.sizer_request"
	MethodSearchStart        = "ui.search_start"
	MethodSearchStop         = "ui.search_stop"
	MethodGlobalFind         = "ui.global_find"
	MethodTransferCtl        = "ui.transfer_control"
	MethodTransferResolve    = "ui.transfer_resolve"
	MethodPTYOpen            = "ui.pty_open"
	MethodPTYInput           = "ui.pty_input"
	MethodPTYResize          = "ui.pty_resize"
	MethodPTYClose           = "ui.pty_close"
	MethodClipboardRead      = "ui.clipboard_read"
	MethodClipboardReadFiles = "ui.clipboard_read_files"
	MethodClose              = "ui.close"
)

const (
	EventReady             = "bridge.ready"
	EventSettings          = "bridge.settings"
	EventThemes            = "bridge.themes"
	EventWindowState       = "bridge.window_state"
	EventLayout            = "bridge.layout"
	EventPlaces            = "bridge.places"
	EventBookmarks         = "bridge.bookmarks"
	EventDrives            = "bridge.drives"
	EventMountable         = "bridge.mountable"
	EventActions           = "bridge.actions"
	EventEntries           = "bridge.entries"
	EventTreeEntries       = "bridge.tree_entries"
	EventFolderSizes       = "bridge.folder_sizes"
	EventSelectPaths       = "bridge.select_paths"
	EventThumbnail         = "bridge.thumbnail"
	EventPreviewText       = "bridge.preview_text"
	EventPreviewMarkdown   = "bridge.preview_markdown"
	EventPreviewImage      = "bridge.preview_image"
	EventPreviewPDF        = "bridge.preview_pdf"
	EventPreviewMeta       = "bridge.preview_meta"
	EventEmojiResults      = "bridge.emoji_results"
	EventSearchBatch       = "bridge.search_batch"
	EventGlobalFinder      = "bridge.global_finder_results"
	EventTransferProgress  = "bridge.transfer_progress"
	EventTransferConflict  = "bridge.transfer_conflict"
	EventTransferDone      = "bridge.transfer_done"
	EventTransferCancelled = "bridge.transfer_cancelled"
	EventPTYData           = "bridge.pty_data"
	EventPTYExit           = "bridge.pty_exit"
	EventOpenWithApps      = "bridge.open_with_apps"
	EventProperties        = "bridge.properties"
	EventTextResult        = "bridge.text_result"
	EventToast             = "bridge.toast"
	EventMessage           = "bridge.message"
)

func decodeObject(raw json.RawMessage) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return map[string]any{}, nil
	}
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case json.Number:
		f, _ := n.Float64()
		return f
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
		f, _ := n.Float64()
		return int64(f)
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case string:
		var i int64
		fmt.Sscanf(n, "%d", &i)
		return i
	}
	return 0
}

func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func strValue(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func intValue(m map[string]any, def int64, keys ...string) int64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return asInt64(v)
		}
	}
	return def
}

func boolValue(m map[string]any, def bool, keys ...string) bool {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if b, ok := v.(bool); ok {
				return b
			}
		}
	}
	return def
}

func jsonClone(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil
	}
	return out
}

func methodModule(name string) string {
	if dot := strings.IndexByte(name, '.'); dot > 0 {
		return name[:dot]
	}
	return name
}
