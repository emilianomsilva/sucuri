#ifndef SUCURI_UI_H
#define SUCURI_UI_H

#include <stddef.h>
#include <stdint.h>

#ifdef _WIN32
  #ifdef SUCURI_UI_BUILDING
    #define SUCURI_UI_EXPORT __declspec(dllexport)
  #else
    #define SUCURI_UI_EXPORT __declspec(dllimport)
  #endif
#else
  #define SUCURI_UI_EXPORT __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
extern "C" {
#endif

#define SUCURI_UI_ABI_VERSION 1u

typedef struct SucuriApp* SucuriAppHandle;

/* Bitmask for SucuriEntry.flags */
enum SucuriEntryFlags {
    SUCURI_ENTRY_IS_DIR           = 1u << 0,
    SUCURI_ENTRY_IS_HIDDEN        = 1u << 1,
    SUCURI_ENTRY_IS_SYMLINK       = 1u << 2,
    SUCURI_ENTRY_STARRED          = 1u << 3,
    SUCURI_ENTRY_SIZE_CALCULATING = 1u << 4,
    SUCURI_ENTRY_READONLY         = 1u << 5,
    SUCURI_ENTRY_EXECUTABLE       = 1u << 6
};

typedef struct SucuriEntry {
    uint32_t struct_size;
    uint32_t flags;
    const char* name;
    const char* path;
    const char* extension;
    const char* mode;
    const char* owner;
    const char* group;
    const char* link_target;
    const char* emoji;
    const char* git_status;
    uint64_t size;
    int64_t modified_ms;
    int64_t accessed_ms;
    int64_t created_ms;
    const char* const* emblems;
    size_t emblem_count;
} SucuriEntry;

/* All callbacks fire on the Qt main GUI thread. Backends MUST NOT block inside them. */
typedef struct SucuriCallbacks {
    uint32_t abi_version;
    uint32_t struct_size;
    void* user_data;

    /* Navigation & Selection */
    void (*on_navigate)(void* user_data, const char* pane_id, const char* tab_id, const char* path, const char* list_opts_json);
    void (*on_open_paths)(void* user_data, const char* paths_json);
    void (*on_select_entries)(void* user_data, const char* pane_id, const char* paths_json);

    /* Media, Icons & Preview */
    void (*on_request_thumbnail)(void* user_data, const char* path, int32_t size_px);
    void (*on_request_icon)(void* user_data, const char* path, int32_t is_dir, int32_t size_px);
    void (*on_request_preview)(void* user_data, const char* path);
    void (*on_request_pdf_page)(void* user_data, const char* path, int32_t page, double zoom);

    /* Async Jobs: Sizer, Search, Finder, Transfers */
    void (*on_sizer_request)(void* user_data, const char* pane_id, const char* paths_json);
    void (*on_search_start)(void* user_data, const char* job_id, const char* opts_json);
    void (*on_search_stop)(void* user_data, const char* job_id);
    void (*on_global_find)(void* user_data, const char* query);
    void (*on_transfer_control)(void* user_data, const char* job_id, const char* op);
    void (*on_transfer_resolve)(void* user_data, const char* job_id, const char* conflict_id, const char* choice, int32_t apply_all);

    /* Terminal PTY */
    void (*on_pty_open)(void* user_data, const char* session_id, int32_t cols, int32_t rows, const char* cwd);
    void (*on_pty_input)(void* user_data, const char* session_id, const char* data, size_t len);
    void (*on_pty_resize)(void* user_data, const char* session_id, int32_t cols, int32_t rows);
    void (*on_pty_close)(void* user_data, const char* session_id);

    /* Persistence, Settings, Bookmarks & Generic Actions */
    void (*on_settings_changed)(void* user_data, const char* settings_json);
    void (*on_layout_changed)(void* user_data, const char* layout_json);
    void (*on_bookmarks_changed)(void* user_data, const char* bookmarks_json);
    void (*on_action)(void* user_data, const char* action_id, const char* payload_json);
    void (*on_close)(void* user_data, const char* window_state_json, const char* session_layout_json);
} SucuriCallbacks;

/* ================= Lifecycle (Thread-safe except create/run/destroy) ================= */
SUCURI_UI_EXPORT SucuriAppHandle sucuri_ui_create(int argc, char** argv, const SucuriCallbacks* callbacks);
SUCURI_UI_EXPORT int sucuri_ui_run(SucuriAppHandle app);
SUCURI_UI_EXPORT void sucuri_ui_quit(SucuriAppHandle app);
SUCURI_UI_EXPORT void sucuri_ui_destroy(SucuriAppHandle app);
SUCURI_UI_EXPORT void sucuri_ui_focus_window(SucuriAppHandle app);
SUCURI_UI_EXPORT void sucuri_ui_apply_window_state_json(SucuriAppHandle app, const char* window_state_json);

/* ================= Settings, Themes, Keymap & i18n ================= */
SUCURI_UI_EXPORT void sucuri_ui_set_settings_json(SucuriAppHandle app, const char* settings_json);
SUCURI_UI_EXPORT void sucuri_ui_set_available_themes_json(SucuriAppHandle app, const char* themes_json);
SUCURI_UI_EXPORT void sucuri_ui_set_theme_tokens_json(SucuriAppHandle app, const char* theme_choice_json, const char* appearance_json);
SUCURI_UI_EXPORT void sucuri_ui_set_theme_qss_override(SucuriAppHandle app, const char* qss);
SUCURI_UI_EXPORT void sucuri_ui_set_keymap_json(SucuriAppHandle app, const char* bindings_json);
SUCURI_UI_EXPORT void sucuri_ui_set_locale(SucuriAppHandle app, const char* locale);

/* ================= Layout & Sidebar ================= */
SUCURI_UI_EXPORT void sucuri_ui_set_layout_json(SucuriAppHandle app, const char* session_layout_json);
SUCURI_UI_EXPORT void sucuri_ui_set_places_json(SucuriAppHandle app, const char* places_json);
SUCURI_UI_EXPORT void sucuri_ui_set_bookmarks_json(SucuriAppHandle app, const char* bookmarks_json);
SUCURI_UI_EXPORT void sucuri_ui_set_drives_json(SucuriAppHandle app, const char* drives_json);
SUCURI_UI_EXPORT void sucuri_ui_set_mountable_json(SucuriAppHandle app, const char* devices_json);
SUCURI_UI_EXPORT void sucuri_ui_set_user_actions_json(SucuriAppHandle app, const char* actions_json);

/* ================= Explorer & Media Push ================= */
SUCURI_UI_EXPORT void sucuri_ui_set_entries(
    SucuriAppHandle app,
    const char* pane_id,
    const char* tab_id,
    const char* current_path,
    const SucuriEntry* entries,
    size_t count,
    const char* listing_meta_json
);
SUCURI_UI_EXPORT void sucuri_ui_update_folder_sizes_json(SucuriAppHandle app, const char* pane_id, const char* batch_json);
SUCURI_UI_EXPORT void sucuri_ui_set_thumbnail(SucuriAppHandle app, const char* path, int32_t size_px, const uint8_t* png_bytes, size_t len);
SUCURI_UI_EXPORT void sucuri_ui_select_paths(SucuriAppHandle app, const char* pane_id, const char* paths_json);

/* ================= Preview Panel ================= */
SUCURI_UI_EXPORT void sucuri_ui_set_preview_text(SucuriAppHandle app, const char* path, const char* title, const char* text, int32_t truncated);
SUCURI_UI_EXPORT void sucuri_ui_set_preview_markdown(SucuriAppHandle app, const char* path, const char* title, const char* markdown);
SUCURI_UI_EXPORT void sucuri_ui_set_preview_image(SucuriAppHandle app, const char* path, const char* title, const uint8_t* bytes, size_t len);
SUCURI_UI_EXPORT void sucuri_ui_set_preview_pdf(SucuriAppHandle app, const char* path, const char* title, int32_t page, int32_t page_count, const uint8_t* png_bytes, size_t len, const char* extracted_text);
SUCURI_UI_EXPORT void sucuri_ui_set_preview_meta(SucuriAppHandle app, const char* path, const char* title, const char* meta_text, const uint8_t* poster_bytes, size_t poster_len);
SUCURI_UI_EXPORT void sucuri_ui_set_emoji_results_json(SucuriAppHandle app, const char* results_json);

/* ================= Search, Global Finder, Transfers & PTY ================= */
SUCURI_UI_EXPORT void sucuri_ui_clear_search_results(SucuriAppHandle app, const char* job_id);
SUCURI_UI_EXPORT void sucuri_ui_append_search_batch_json(SucuriAppHandle app, const char* job_id, const char* batch_json);
SUCURI_UI_EXPORT void sucuri_ui_set_global_finder_results_json(SucuriAppHandle app, const char* paths_json);
SUCURI_UI_EXPORT void sucuri_ui_update_transfer_json(SucuriAppHandle app, const char* progress_json);
SUCURI_UI_EXPORT void sucuri_ui_show_transfer_conflict_json(SucuriAppHandle app, const char* conflict_json);
SUCURI_UI_EXPORT void sucuri_ui_pty_output(SucuriAppHandle app, const char* session_id, const char* data, size_t len);
SUCURI_UI_EXPORT void sucuri_ui_pty_exited(SucuriAppHandle app, const char* session_id, int32_t exit_code);

/* ================= Dialog Data & Notifications ================= */
SUCURI_UI_EXPORT void sucuri_ui_set_open_with_apps_json(SucuriAppHandle app, const char* path, const char* apps_json);
SUCURI_UI_EXPORT void sucuri_ui_set_properties_json(SucuriAppHandle app, const char* entry_json, const char* media_json);
SUCURI_UI_EXPORT void sucuri_ui_show_text_result(SucuriAppHandle app, const char* title, const char* text);
SUCURI_UI_EXPORT void sucuri_ui_show_toast(SucuriAppHandle app, const char* pane_id, const char* message, int32_t timeout_ms);
SUCURI_UI_EXPORT void sucuri_ui_show_message(SucuriAppHandle app, const char* title, const char* message, int32_t is_error);

#ifdef __cplusplus
}
#endif

#endif /* SUCURI_UI_H */
