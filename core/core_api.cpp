#include "sucuri_core.h"

#include "app_host.hpp"

#include <QByteArray>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QString>

namespace {

struct CoreImpl {
    sucuri::AppHost* host = nullptr;
};

QJsonObject parse_obj(const char* s) {
    return (s && *s) ? QJsonDocument::fromJson(QByteArray(s)).object() : QJsonObject{};
}

QJsonArray parse_arr(const char* s) {
    return (s && *s) ? QJsonDocument::fromJson(QByteArray(s)).array() : QJsonArray{};
}

QString str(const char* s) { return QString::fromUtf8(s ? s : ""); }

} // namespace

extern "C" {

SucuriCoreHandle sucuri_core_create(const char* worker_path) {
    auto* impl = new CoreImpl();
    impl->host = new sucuri::AppHost(str(worker_path));
    return reinterpret_cast<SucuriCoreHandle>(impl);
}

void sucuri_core_destroy(SucuriCoreHandle core) {
    if (!core) return;
    auto* impl = reinterpret_cast<CoreImpl*>(core);
    delete impl->host;
    delete impl;
}

void sucuri_core_set_ui_app(SucuriCoreHandle core, SucuriAppHandle app) {
    if (!core || !app) return;
    reinterpret_cast<CoreImpl*>(core)->host->setUiApp(app);
}

void sucuri_core_bootstrap(SucuriCoreHandle core, const char* initial_path) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->bootstrap(str(initial_path));
}

void sucuri_core_navigate(SucuriCoreHandle core, const char* pane_id, const char* tab_id, const char* path, const char* opts_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_navigate(str(pane_id), str(tab_id), str(path), parse_obj(opts_json));
}

void sucuri_core_open_paths(SucuriCoreHandle core, const char* paths_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_open_paths(parse_arr(paths_json));
}

void sucuri_core_request_thumbnail(SucuriCoreHandle core, const char* path, int32_t size_px) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_request_thumbnail(str(path), size_px);
}

void sucuri_core_request_preview(SucuriCoreHandle core, const char* path) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_request_preview(str(path));
}

void sucuri_core_request_pdf_page(SucuriCoreHandle core, const char* path, int32_t page, double zoom) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_request_pdf_page(str(path), page, zoom);
}

void sucuri_core_sizer_request(SucuriCoreHandle core, const char* pane_id, const char* paths_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_sizer_request(str(pane_id), parse_arr(paths_json));
}

void sucuri_core_search_start(SucuriCoreHandle core, const char* job_id, const char* opts_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_search_start(str(job_id), parse_obj(opts_json));
}

void sucuri_core_search_stop(SucuriCoreHandle core, const char* job_id) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_search_stop(str(job_id));
}

void sucuri_core_global_find(SucuriCoreHandle core, const char* query) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_global_find(str(query));
}

void sucuri_core_transfer_control(SucuriCoreHandle core, const char* job_id, const char* op) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_transfer_control(str(job_id), str(op));
}

void sucuri_core_transfer_resolve(SucuriCoreHandle core, const char* job_id, const char* conflict_id, const char* choice, int32_t apply_all) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_transfer_resolve(str(job_id), str(conflict_id), str(choice), apply_all != 0);
}

void sucuri_core_pty_open(SucuriCoreHandle core, const char* session_id, int32_t cols, int32_t rows, const char* cwd) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_pty_open(str(session_id).isEmpty() ? QStringLiteral("main") : str(session_id), cols, rows, str(cwd));
}

void sucuri_core_pty_input(SucuriCoreHandle core, const char* session_id, const char* data, size_t len) {
    if (!core || !data) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_pty_input(str(session_id).isEmpty() ? QStringLiteral("main") : str(session_id),
                                                             QByteArray(data, static_cast<int>(len)));
}

void sucuri_core_pty_resize(SucuriCoreHandle core, const char* session_id, int32_t cols, int32_t rows) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_pty_resize(str(session_id).isEmpty() ? QStringLiteral("main") : str(session_id), cols, rows);
}

void sucuri_core_pty_close(SucuriCoreHandle core, const char* session_id) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_pty_close(str(session_id).isEmpty() ? QStringLiteral("main") : str(session_id));
}

void sucuri_core_settings_changed(SucuriCoreHandle core, const char* settings_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_settings_changed(parse_obj(settings_json));
}

void sucuri_core_layout_changed(SucuriCoreHandle core, const char* layout_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_layout_changed(parse_obj(layout_json));
}

void sucuri_core_bookmarks_changed(SucuriCoreHandle core, const char* bookmarks_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_bookmarks_changed(parse_arr(bookmarks_json));
}

void sucuri_core_action(SucuriCoreHandle core, const char* action_id, const char* payload_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_action(str(action_id), parse_obj(payload_json));
}

void sucuri_core_close(SucuriCoreHandle core, const char* window_state_json, const char* session_layout_json) {
    if (!core) return;
    reinterpret_cast<CoreImpl*>(core)->host->handle_close(parse_obj(window_state_json), parse_obj(session_layout_json));
}

} // extern "C"
