#ifndef SUCURI_CORE_H
#define SUCURI_CORE_H

/* Sucuri core ABI — language- and OS-agnostic C interface.
 *
 * The core owns the backend workers: it spawns them, speaks the
 * Sucuri Protocol v1 JSON framing (see contracts/), normalizes the
 * wire dialect, caches/coalesces requests and events, and forwards
 * results into a UI through the sucuri_ui.h push functions.
 *
 * Any front (Qt, Python ctypes, GTK, Rust, C#, ...) creates a core,
 * attaches a UI app created with sucuri_ui_create(), forwards the
 * UI callbacks from sucuri_ui.h into the sucuri_core_* entry points
 * below, and calls sucuri_core_bootstrap().
 *
 * Threading: the handle_* entry points are called from UI callback
 * context (the GUI thread); results are delivered through the
 * thread-safe sucuri_ui_* push functions. Worker I/O happens on
 * dedicated threads inside the core.
 */

#include <stddef.h>
#include <stdint.h>

#include "sucuri_ui.h"

#ifdef _WIN32
  #ifdef SUCURI_CORE_BUILDING
    #define SUCURI_CORE_EXPORT __declspec(dllexport)
  #else
    #define SUCURI_CORE_EXPORT __declspec(dllimport)
  #endif
#else
  #define SUCURI_CORE_EXPORT __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
extern "C" {
#endif

#define SUCURI_CORE_ABI_VERSION 1u

typedef struct SucuriCore* SucuriCoreHandle;

/* Create a core bound to a backend worker binary ("sucuri-worker"
 * or "sucuri-worker.exe"); the module name is passed as argv[1].
 * worker_path may be NULL/empty to use $SUCURI_WORKER, then a binary
 * next to the running executable, then relative candidates. */
SUCURI_CORE_EXPORT SucuriCoreHandle sucuri_core_create(const char* worker_path);
SUCURI_CORE_EXPORT void sucuri_core_destroy(SucuriCoreHandle core);

/* Attach the UI created by sucuri_ui_create(). Must be called
 * before sucuri_core_bootstrap(). The core borrows the handle; the
 * caller owns both lifetimes (destroy core first, then the UI). */
SUCURI_CORE_EXPORT void sucuri_core_set_ui_app(SucuriCoreHandle core, SucuriAppHandle app);

/* Load persisted window state/settings/themes/places and navigate
 * the first pane (session restore when enabled). */
SUCURI_CORE_EXPORT void sucuri_core_bootstrap(SucuriCoreHandle core, const char* initial_path);

/* UI -> core entry points (forward from sucuri_ui.h callbacks). */
SUCURI_CORE_EXPORT void sucuri_core_navigate(SucuriCoreHandle core, const char* pane_id, const char* tab_id, const char* path, const char* opts_json);
SUCURI_CORE_EXPORT void sucuri_core_open_paths(SucuriCoreHandle core, const char* paths_json);
SUCURI_CORE_EXPORT void sucuri_core_request_thumbnail(SucuriCoreHandle core, const char* path, int32_t size_px);
SUCURI_CORE_EXPORT void sucuri_core_request_preview(SucuriCoreHandle core, const char* path);
SUCURI_CORE_EXPORT void sucuri_core_request_pdf_page(SucuriCoreHandle core, const char* path, int32_t page, double zoom);
SUCURI_CORE_EXPORT void sucuri_core_sizer_request(SucuriCoreHandle core, const char* pane_id, const char* paths_json);
SUCURI_CORE_EXPORT void sucuri_core_search_start(SucuriCoreHandle core, const char* job_id, const char* opts_json);
SUCURI_CORE_EXPORT void sucuri_core_search_stop(SucuriCoreHandle core, const char* job_id);
SUCURI_CORE_EXPORT void sucuri_core_global_find(SucuriCoreHandle core, const char* query);
SUCURI_CORE_EXPORT void sucuri_core_transfer_control(SucuriCoreHandle core, const char* job_id, const char* op);
SUCURI_CORE_EXPORT void sucuri_core_transfer_resolve(SucuriCoreHandle core, const char* job_id, const char* conflict_id, const char* choice, int32_t apply_all);
SUCURI_CORE_EXPORT void sucuri_core_pty_open(SucuriCoreHandle core, const char* session_id, int32_t cols, int32_t rows, const char* cwd);
SUCURI_CORE_EXPORT void sucuri_core_pty_input(SucuriCoreHandle core, const char* session_id, const char* data, size_t len);
SUCURI_CORE_EXPORT void sucuri_core_pty_resize(SucuriCoreHandle core, const char* session_id, int32_t cols, int32_t rows);
SUCURI_CORE_EXPORT void sucuri_core_pty_close(SucuriCoreHandle core, const char* session_id);
SUCURI_CORE_EXPORT void sucuri_core_settings_changed(SucuriCoreHandle core, const char* settings_json);
SUCURI_CORE_EXPORT void sucuri_core_layout_changed(SucuriCoreHandle core, const char* layout_json);
SUCURI_CORE_EXPORT void sucuri_core_bookmarks_changed(SucuriCoreHandle core, const char* bookmarks_json);
SUCURI_CORE_EXPORT void sucuri_core_action(SucuriCoreHandle core, const char* action_id, const char* payload_json);
SUCURI_CORE_EXPORT void sucuri_core_close(SucuriCoreHandle core, const char* window_state_json, const char* session_layout_json);

#ifdef __cplusplus
}
#endif

#endif /* SUCURI_CORE_H */
