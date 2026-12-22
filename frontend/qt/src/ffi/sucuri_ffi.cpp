#include "sucuri_ui.h"
#include "app/main_window.hpp"
#include "core/settings.hpp"
#include "core/themes.hpp"

#include <QApplication>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QMetaObject>
#include <QPixmapCache>
#include <QStyleFactory>
#include <QThread>
#include <memory>
#include <vector>

struct SucuriApp {
    int argc;
    char** argv;
    std::unique_ptr<QApplication> qapp;
    std::unique_ptr<sucuri::MainWindow> window;
    SucuriCallbacks callbacks;
};

namespace {

template <typename Fn>
void on_ui_thread(SucuriApp* app, Fn&& fn) {
    if (!app || !app->window) return;
    if (QThread::currentThread() == app->qapp->thread()) {
        fn();
    } else {
        QMetaObject::invokeMethod(app->window.get(), std::forward<Fn>(fn), Qt::QueuedConnection);
    }
}

QJsonObject parse_obj(const char* utf8) {
    if (!utf8 || !*utf8) return {};
    return QJsonDocument::fromJson(QByteArray(utf8)).object();
}

QJsonArray parse_arr(const char* utf8) {
    if (!utf8 || !*utf8) return {};
    return QJsonDocument::fromJson(QByteArray(utf8)).array();
}

} // namespace

extern "C" {

SucuriAppHandle sucuri_ui_create(int argc, char** argv, const SucuriCallbacks* callbacks) {
    auto* app = new SucuriApp();
    app->argc = argc;
    app->argv = argv;
    app->callbacks = callbacks ? *callbacks : SucuriCallbacks{};

    app->qapp = std::make_unique<QApplication>(app->argc, app->argv);
    app->qapp->setOrganizationName(QStringLiteral("sucuri"));
    app->qapp->setApplicationName(QStringLiteral("Sucuri"));
    app->qapp->setDesktopFileName(QStringLiteral("sucuri"));
    if (QStyleFactory::keys().contains(QStringLiteral("Fusion"), Qt::CaseInsensitive)) {
        app->qapp->setStyle(QStringLiteral("Fusion"));
    }
    QPixmapCache::setCacheLimit(64 * 1024);

    app->window = std::make_unique<sucuri::MainWindow>(app->callbacks);
    return app;
}

int sucuri_ui_run(SucuriAppHandle app) {
    if (!app || !app->qapp || !app->window) return 1;
    app->window->show();
    return app->qapp->exec();
}

void sucuri_ui_quit(SucuriAppHandle app) {
    if (!app || !app->qapp) return;
    on_ui_thread(app, [app]() { app->qapp->quit(); });
}

void sucuri_ui_destroy(SucuriAppHandle app) {
    delete app;
}

void sucuri_ui_focus_window(SucuriAppHandle app) {
    on_ui_thread(app, [app]() {
        app->window->raise();
        app->window->activateWindow();
    });
}

void sucuri_ui_apply_window_state_json(SucuriAppHandle app, const char* json) {
    QJsonObject st = parse_obj(json);
    on_ui_thread(app, [app, st]() { app->window->apply_window_state(st); });
}

void sucuri_ui_set_settings_json(SucuriAppHandle app, const char* settings_json) {
    sucuri::Settings s = sucuri::Settings::from_json(parse_obj(settings_json));
    on_ui_thread(app, [app, s]() { app->window->set_settings(s, false); });
}

void sucuri_ui_set_available_themes_json(SucuriAppHandle app, const char* themes_json) {
    QJsonArray arr = parse_arr(themes_json);
    std::vector<sucuri::ThemeDefinition> list;
    for (const auto& v : arr) list.push_back(sucuri::ThemeDefinition::from_json(v.toObject()));
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_available_themes(list); });
}

void sucuri_ui_set_theme_tokens_json(SucuriAppHandle app, const char* theme_choice_json, const char* appearance_json) {
    const QJsonObject tc = parse_obj(theme_choice_json);
    const QJsonObject ap_obj = parse_obj(appearance_json);
    const sucuri::ThemeTokens tk = sucuri::ThemeTokens::from_json(
        tc.contains(QStringLiteral("tokens")) ? tc.value(QStringLiteral("tokens")).toObject() : tc);
    sucuri::Settings tmp;
    if (!ap_obj.isEmpty()) {
        QJsonObject wrap; wrap.insert(QStringLiteral("appearance"), ap_obj);
        tmp = sucuri::Settings::from_json(wrap);
    }
    on_ui_thread(app, [app, tk, ap = tmp.appearance]() { app->window->apply_theme_tokens(tk, ap); });
}

void sucuri_ui_set_theme_qss_override(SucuriAppHandle app, const char* qss) {
    QString q = qss ? QString::fromUtf8(qss) : QString();
    on_ui_thread(app, [app, q]() { app->window->apply_qss_override(q); });
}

void sucuri_ui_set_keymap_json(SucuriAppHandle app, const char* bindings_json) {
    QJsonObject o = parse_obj(bindings_json);
    QMap<QString, QString> map;
    for (auto it = o.begin(); it != o.end(); ++it) {
        if (it.value().isString()) map.insert(it.key(), it.value().toString());
    }
    on_ui_thread(app, [app, map]() { app->window->set_keymap_overrides(map); });
}

void sucuri_ui_set_locale(SucuriAppHandle app, const char* locale) {
    QString l = locale ? QString::fromUtf8(locale) : QStringLiteral("en-US");
    on_ui_thread(app, [app, l]() { app->window->set_locale(l); });
}

void sucuri_ui_set_layout_json(SucuriAppHandle app, const char* session_layout_json) {
    QJsonObject o = parse_obj(session_layout_json);
    on_ui_thread(app, [app, o]() { app->window->set_layout(o); });
}

void sucuri_ui_set_places_json(SucuriAppHandle app, const char* places_json) {
    QJsonArray arr = parse_arr(places_json);
    std::vector<sucuri::PlaceItem> list;
    for (const auto& v : arr) {
        const QJsonObject o = v.toObject();
        QString key = o.value(QStringLiteral("key")).toString();
        QString lbl = o.value(QStringLiteral("label")).toString();
        if (lbl.isEmpty() && !key.isEmpty()) { lbl = key; lbl[0] = lbl[0].toUpper(); }
        list.push_back({key, lbl, o.value(QStringLiteral("path")).toString()});
    }
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_places(list); });
}

void sucuri_ui_set_bookmarks_json(SucuriAppHandle app, const char* bookmarks_json) {
    QJsonArray arr = parse_arr(bookmarks_json);
    std::vector<sucuri::BookmarkItem> list;
    for (const auto& v : arr) {
        const QJsonObject o = v.toObject();
        list.push_back({o.value(QStringLiteral("path")).toString(), o.value(QStringLiteral("label")).toString()});
    }
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_bookmarks(list); });
}

void sucuri_ui_set_drives_json(SucuriAppHandle app, const char* drives_json) {
    QJsonArray arr = parse_arr(drives_json);
    std::vector<sucuri::DriveItem> list;
    for (const auto& v : arr) {
        const QJsonObject o = v.toObject();
        list.push_back({
            o.value(QStringLiteral("name")).toString(),
            o.value(QStringLiteral("path")).toString(),
            static_cast<uint64_t>(std::max<qint64>(0, o.value(QStringLiteral("free")).toInteger())),
            static_cast<uint64_t>(std::max<qint64>(0, o.value(QStringLiteral("total")).toInteger())),
        });
    }
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_drives(list); });
}

void sucuri_ui_set_mountable_json(SucuriAppHandle app, const char* devices_json) {
    QJsonArray arr = parse_arr(devices_json);
    std::vector<sucuri::DriveItem> list;
    for (const auto& v : arr) {
        const QJsonObject o = v.toObject();
        QString name = o.value(QStringLiteral("label")).toString();
        if (name.isEmpty()) name = o.value(QStringLiteral("name")).toString();
        QString path = o.value(QStringLiteral("device")).toString();
        if (path.isEmpty()) path = o.value(QStringLiteral("path")).toString();
        list.push_back({
            name,
            path,
            0,
            static_cast<uint64_t>(std::max<qint64>(0, o.value(QStringLiteral("size")).toInteger())),
        });
    }
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_mountable(list); });
}

void sucuri_ui_set_user_actions_json(SucuriAppHandle app, const char* actions_json) {
    QJsonArray arr = parse_arr(actions_json);
    std::vector<sucuri::UserActionItem> list;
    for (const auto& v : arr) {
        const QJsonObject o = v.toObject();
        list.push_back({o.value(QStringLiteral("id")).toString(), o.value(QStringLiteral("name")).toString()});
    }
    on_ui_thread(app, [app, list = std::move(list)]() { app->window->set_user_actions(list); });
}

void sucuri_ui_set_entries(
    SucuriAppHandle app,
    const char* pane_id,
    const char* tab_id,
    const char* current_path,
    const SucuriEntry* entries,
    size_t count,
    const char* listing_meta_json
) {
    if (!app || !app->window) return;
    QString pid = pane_id ? QString::fromUtf8(pane_id) : QString();
    QString tid = tab_id ? QString::fromUtf8(tab_id) : QString();
    QString path = current_path ? QString::fromUtf8(current_path) : QString();
    QJsonObject meta = parse_obj(listing_meta_json);

    std::vector<sucuri::FileEntry> list;
    list.reserve(count);
    int fcnt = 0, dcnt = 0;
    uint64_t dbytes = 0;
    for (size_t i = 0; i < count; ++i) {
        const SucuriEntry& s = entries[i];
        sucuri::FileEntry e;
        e.name = s.name ? QString::fromUtf8(s.name) : QString();
        e.path = s.path ? QString::fromUtf8(s.path) : QString();
        e.extension = s.extension ? QString::fromUtf8(s.extension) : QString();
        e.mode = s.mode ? QString::fromUtf8(s.mode) : QString();
        e.owner = s.owner ? QString::fromUtf8(s.owner) : QString();
        e.group = s.group ? QString::fromUtf8(s.group) : QString();
        e.link_target = s.link_target ? QString::fromUtf8(s.link_target) : QString();
        e.emoji = s.emoji ? QString::fromUtf8(s.emoji) : QString();
        e.git_status = s.git_status ? QString::fromUtf8(s.git_status) : QString();
        e.size = s.size;
        e.modified_ms = s.modified_ms;
        e.accessed_ms = s.accessed_ms;
        e.created_ms = s.created_ms;
        e.is_dir = (s.flags & SUCURI_ENTRY_IS_DIR) != 0;
        e.is_hidden = (s.flags & SUCURI_ENTRY_IS_HIDDEN) != 0;
        e.is_symlink = (s.flags & SUCURI_ENTRY_IS_SYMLINK) != 0;
        e.starred = (s.flags & SUCURI_ENTRY_STARRED) != 0;
        e.readonly = (s.flags & SUCURI_ENTRY_READONLY) != 0;
        e.executable = (s.flags & SUCURI_ENTRY_EXECUTABLE) != 0;
        for (size_t j = 0; j < s.emblem_count; ++j) {
            if (s.emblems && s.emblems[j]) e.emblems.append(QString::fromUtf8(s.emblems[j]));
        }
        if (e.is_dir) ++dcnt;
        else { ++fcnt; dbytes += e.size; }
        list.push_back(std::move(e));
    }

    const int file_count = meta.contains(QStringLiteral("fileCount")) ? meta.value(QStringLiteral("fileCount")).toInt(fcnt) : fcnt;
    const int dir_count = meta.contains(QStringLiteral("dirCount")) ? meta.value(QStringLiteral("dirCount")).toInt(dcnt) : dcnt;
    const uint64_t direct_bytes = meta.contains(QStringLiteral("directBytes"))
        ? static_cast<uint64_t>(std::max<qint64>(0, meta.value(QStringLiteral("directBytes")).toInteger()))
        : dbytes;

    on_ui_thread(app, [app, pid, tid, path, list = std::move(list), file_count, dir_count, direct_bytes]() {
        app->window->set_entries(pid, tid, path, list, file_count, dir_count, direct_bytes);
    });
}

void sucuri_ui_update_folder_sizes_json(SucuriAppHandle app, const char* pane_id, const char* batch_json) {
    QString pid = pane_id ? QString::fromUtf8(pane_id) : QString();
    QJsonObject b = parse_obj(batch_json);
    on_ui_thread(app, [app, pid, b]() { app->window->update_folder_sizes(pid, b); });
}

void sucuri_ui_set_thumbnail(SucuriAppHandle app, const char* path, int32_t, const uint8_t* png_bytes, size_t len) {
    if (!path || !png_bytes || len == 0) return;
    QString p = QString::fromUtf8(path);
    QByteArray bytes(reinterpret_cast<const char*>(png_bytes), static_cast<int>(len));
    on_ui_thread(app, [app, p, bytes]() { app->window->set_thumbnail(p, bytes); });
}

void sucuri_ui_select_paths(SucuriAppHandle app, const char* pane_id, const char* paths_json) {
    QString pid = pane_id ? QString::fromUtf8(pane_id) : QString();
    QStringList list;
    for (const auto& v : parse_arr(paths_json)) if (v.isString()) list.append(v.toString());
    on_ui_thread(app, [app, pid, list]() { app->window->select_paths(pid, list); });
}

void sucuri_ui_set_preview_text(SucuriAppHandle app, const char* path, const char* title, const char* text, int32_t truncated) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QString t = title ? QString::fromUtf8(title) : QString();
    QString tx = text ? QString::fromUtf8(text) : QString();
    on_ui_thread(app, [app, p, t, tx, truncated]() { app->window->set_preview_text(p, t, tx, truncated != 0); });
}

void sucuri_ui_set_preview_markdown(SucuriAppHandle app, const char* path, const char* title, const char* md) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QString t = title ? QString::fromUtf8(title) : QString();
    QString m = md ? QString::fromUtf8(md) : QString();
    on_ui_thread(app, [app, p, t, m]() { app->window->set_preview_markdown(p, t, m); });
}

void sucuri_ui_set_preview_image(SucuriAppHandle app, const char* path, const char* title, const uint8_t* bytes, size_t len) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QString t = title ? QString::fromUtf8(title) : QString();
    QByteArray b = (bytes && len > 0) ? QByteArray(reinterpret_cast<const char*>(bytes), static_cast<int>(len)) : QByteArray();
    on_ui_thread(app, [app, p, t, b]() { app->window->set_preview_image(p, t, b); });
}

void sucuri_ui_set_preview_pdf(
    SucuriAppHandle app, const char* path, const char* title, int32_t page, int32_t page_count,
    const uint8_t* png_bytes, size_t len, const char* extracted_text
) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QString t = title ? QString::fromUtf8(title) : QString();
    QString tx = extracted_text ? QString::fromUtf8(extracted_text) : QString();
    QByteArray b = (png_bytes && len > 0) ? QByteArray(reinterpret_cast<const char*>(png_bytes), static_cast<int>(len)) : QByteArray();
    on_ui_thread(app, [app, p, t, page, page_count, b, tx]() { app->window->set_preview_pdf(p, t, page, page_count, b, tx); });
}

void sucuri_ui_set_preview_meta(
    SucuriAppHandle app, const char* path, const char* title, const char* meta_text,
    const uint8_t* poster_bytes, size_t poster_len
) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QString t = title ? QString::fromUtf8(title) : QString();
    QString m = meta_text ? QString::fromUtf8(meta_text) : QString();
    QByteArray b = (poster_bytes && poster_len > 0) ? QByteArray(reinterpret_cast<const char*>(poster_bytes), static_cast<int>(poster_len)) : QByteArray();
    on_ui_thread(app, [app, p, t, m, b]() { app->window->set_preview_meta(p, t, m, b); });
}

void sucuri_ui_set_emoji_results_json(SucuriAppHandle app, const char* results_json) {
    if (!app || !app->window) return;
    QJsonObject obj = parse_obj(results_json);
    on_ui_thread(app, [app, obj]() { app->window->deliver_emoji_results(obj); });
}

void sucuri_ui_clear_search_results(SucuriAppHandle app, const char* job_id) {
    QString jid = job_id ? QString::fromUtf8(job_id) : QString();
    on_ui_thread(app, [app, jid]() { app->window->clear_search_results(jid); });
}

void sucuri_ui_append_search_batch_json(SucuriAppHandle app, const char* job_id, const char* batch_json) {
    QString jid = job_id ? QString::fromUtf8(job_id) : QString();
    QJsonObject b = parse_obj(batch_json);
    on_ui_thread(app, [app, jid, b]() { app->window->append_search_batch(jid, b); });
}

void sucuri_ui_set_global_finder_results_json(SucuriAppHandle app, const char* paths_json) {
    QStringList list;
    for (const auto& v : parse_arr(paths_json)) if (v.isString()) list.append(v.toString());
    on_ui_thread(app, [app, list]() { app->window->set_global_finder_results(list); });
}

void sucuri_ui_update_transfer_json(SucuriAppHandle app, const char* progress_json) {
    QJsonObject o = parse_obj(progress_json);
    on_ui_thread(app, [app, o]() { app->window->update_transfer(o); });
}

void sucuri_ui_show_transfer_conflict_json(SucuriAppHandle app, const char* conflict_json) {
    QJsonObject o = parse_obj(conflict_json);
    on_ui_thread(app, [app, o]() { app->window->show_transfer_conflict(o); });
}

void sucuri_ui_pty_output(SucuriAppHandle app, const char* session_id, const char* data, size_t len) {
    if (!data || len == 0) return;
    QString sid = session_id ? QString::fromUtf8(session_id) : QStringLiteral("main");
    QByteArray b(data, static_cast<int>(len));
    on_ui_thread(app, [app, sid, b]() { app->window->append_pty_output(sid, b); });
}

void sucuri_ui_pty_exited(SucuriAppHandle app, const char* session_id, int32_t exit_code) {
    QString sid = session_id ? QString::fromUtf8(session_id) : QStringLiteral("main");
    on_ui_thread(app, [app, sid, exit_code]() { app->window->mark_pty_exited(sid, exit_code); });
}

void sucuri_ui_set_open_with_apps_json(SucuriAppHandle app, const char* path, const char* apps_json) {
    QString p = path ? QString::fromUtf8(path) : QString();
    QJsonObject o = parse_obj(apps_json);
    QString mime = o.value(QStringLiteral("mime")).toString();
    QJsonArray apps = o.value(QStringLiteral("apps")).toArray();
    on_ui_thread(app, [app, p, mime, apps]() { app->window->open_with_apps_ready(p, mime, apps); });
}

void sucuri_ui_set_properties_json(SucuriAppHandle app, const char* entry_json, const char* media_json) {
    QJsonObject e = parse_obj(entry_json);
    QJsonObject m = parse_obj(media_json);
    on_ui_thread(app, [app, e, m]() { app->window->properties_ready(e, m); });
}

void sucuri_ui_show_text_result(SucuriAppHandle app, const char* title, const char* text) {
    QString t = title ? QString::fromUtf8(title) : QString();
    QString tx = text ? QString::fromUtf8(text) : QString();
    on_ui_thread(app, [app, t, tx]() { app->window->show_text_result(t, tx); });
}

void sucuri_ui_show_toast(SucuriAppHandle app, const char* pane_id, const char* message, int32_t timeout_ms) {
    QString pid = pane_id ? QString::fromUtf8(pane_id) : QString();
    QString msg = message ? QString::fromUtf8(message) : QString();
    on_ui_thread(app, [app, pid, msg, timeout_ms]() { app->window->show_toast(pid, msg, timeout_ms); });
}

void sucuri_ui_show_message(SucuriAppHandle app, const char* title, const char* message, int32_t is_error) {
    QString t = title ? QString::fromUtf8(title) : QString();
    QString m = message ? QString::fromUtf8(message) : QString();
    on_ui_thread(app, [app, t, m, is_error]() { app->window->show_message(t, m, is_error != 0); });
}

} // extern "C"
