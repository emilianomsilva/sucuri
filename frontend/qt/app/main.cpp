#include "sucuri_core.h"
#include "sucuri_ui.h"

#include <QFileInfo>
#include <QString>
#include <QStringList>
#include <QUrl>

namespace {

// Resolve the backend worker binary named "sucuri-worker" (with .exe on
// Windows): $SUCURI_WORKER, then next to the executable (installed
// layout), then development-tree candidates, then CWD-relative.
QString resolve_worker_path(const char* argv0, const QString& explicit_arg) {
    if (!explicit_arg.isEmpty()) return explicit_arg;
    const QString env = qEnvironmentVariable("SUCURI_WORKER");
    if (!env.isEmpty()) return env;
#ifdef Q_OS_WIN
    const QString exe_name = QStringLiteral("sucuri-worker.exe");
#else
    const QString exe_name = QStringLiteral("sucuri-worker");
#endif
    const QString exe_dir = QFileInfo(QString::fromUtf8(argv0 ? argv0 : "")).absolutePath();
    const QStringList candidates = {
        exe_dir + QLatin1Char('/') + exe_name,
        exe_dir + QStringLiteral("/backend/go/") + exe_name,
        exe_dir + QStringLiteral("/../backend/go/") + exe_name,
        QStringLiteral("./build/backend/go/") + exe_name,
        QStringLiteral("./backend/go/") + exe_name,
        QStringLiteral("../backend/go/") + exe_name,
    };
    for (const QString& c : candidates) {
        if (QFileInfo::exists(c)) return c;
    }
    return QStringLiteral("./backend/go/") + exe_name;
}

SucuriCoreHandle core_of(void* ud) { return *static_cast<SucuriCoreHandle*>(ud); }

} // namespace

int main(int argc, char** argv) {
    QString explicit_worker;
    QString initial_path;
    bool parse_paths = true;
    auto decode_path = [](const QString& raw) {
        if (raw.startsWith(QStringLiteral("file://"))) {
            const QUrl url(raw);
            if (url.isLocalFile()) return url.toLocalFile();
        }
        return raw;
    };
    for (int i = 1; i < argc; ++i) {
        const QString arg = QString::fromUtf8(argv[i]);
        if (parse_paths && arg == QStringLiteral("--")) {
            parse_paths = false;
            continue;
        }
        if (parse_paths && (arg == QStringLiteral("-s") || arg == QStringLiteral("--select"))) {
            if (i + 1 < argc) initial_path = decode_path(QString::fromUtf8(argv[++i]));
            continue;
        }
        if (parse_paths && (arg == QStringLiteral("-w") || arg == QStringLiteral("--new-window") ||
                            arg == QStringLiteral("-q") || arg == QStringLiteral("--quit") ||
                            arg == QStringLiteral("-h") || arg == QStringLiteral("--help") ||
                            arg == QStringLiteral("--version"))) {
            continue;
        }
        if (i == 1 && !arg.startsWith(QLatin1Char('-')) && arg.contains(QStringLiteral("sucuri-worker"))) {
            explicit_worker = arg;
        } else if (parse_paths && !arg.startsWith(QLatin1Char('-'))) {
            if (initial_path.isEmpty()) initial_path = decode_path(arg);
        }
    }
    const QString worker_path = resolve_worker_path(argv[0], explicit_worker);

    SucuriCoreHandle core_ptr = nullptr;
    SucuriCallbacks cb{};
    cb.abi_version = SUCURI_UI_ABI_VERSION;
    cb.struct_size = sizeof(SucuriCallbacks);
    cb.user_data = &core_ptr;

    cb.on_navigate = [](void* ud, const char* pid, const char* tid, const char* path, const char* opts) {
        sucuri_core_navigate(core_of(ud), pid, tid, path, opts);
    };
    cb.on_open_paths = [](void* ud, const char* json) { sucuri_core_open_paths(core_of(ud), json); };
    cb.on_request_thumbnail = [](void* ud, const char* path, int32_t sz) { sucuri_core_request_thumbnail(core_of(ud), path, sz); };
    cb.on_request_preview = [](void* ud, const char* path) { sucuri_core_request_preview(core_of(ud), path); };
    cb.on_request_pdf_page = [](void* ud, const char* path, int32_t page, double zoom) { sucuri_core_request_pdf_page(core_of(ud), path, page, zoom); };
    cb.on_sizer_request = [](void* ud, const char* pid, const char* paths) { sucuri_core_sizer_request(core_of(ud), pid, paths); };
    cb.on_search_start = [](void* ud, const char* jid, const char* opts) { sucuri_core_search_start(core_of(ud), jid, opts); };
    cb.on_search_stop = [](void* ud, const char* jid) { sucuri_core_search_stop(core_of(ud), jid); };
    cb.on_global_find = [](void* ud, const char* q) { sucuri_core_global_find(core_of(ud), q); };
    cb.on_transfer_control = [](void* ud, const char* jid, const char* op) { sucuri_core_transfer_control(core_of(ud), jid, op); };
    cb.on_transfer_resolve = [](void* ud, const char* jid, const char* cid, const char* ch, int32_t all) {
        sucuri_core_transfer_resolve(core_of(ud), jid, cid, ch, all);
    };
    cb.on_pty_open = [](void* ud, const char* sid, int32_t c, int32_t r, const char* cwd) { sucuri_core_pty_open(core_of(ud), sid, c, r, cwd); };
    cb.on_pty_input = [](void* ud, const char* sid, const char* data, size_t len) { sucuri_core_pty_input(core_of(ud), sid, data, len); };
    cb.on_pty_resize = [](void* ud, const char* sid, int32_t c, int32_t r) { sucuri_core_pty_resize(core_of(ud), sid, c, r); };
    cb.on_pty_close = [](void* ud, const char* sid) { sucuri_core_pty_close(core_of(ud), sid); };
    cb.on_settings_changed = [](void* ud, const char* json) { sucuri_core_settings_changed(core_of(ud), json); };
    cb.on_layout_changed = [](void* ud, const char* json) { sucuri_core_layout_changed(core_of(ud), json); };
    cb.on_bookmarks_changed = [](void* ud, const char* json) { sucuri_core_bookmarks_changed(core_of(ud), json); };
    cb.on_action = [](void* ud, const char* id, const char* payload) { sucuri_core_action(core_of(ud), id, payload); };
    cb.on_close = [](void* ud, const char* ws, const char* sl) { sucuri_core_close(core_of(ud), ws, sl); };

    SucuriAppHandle app = sucuri_ui_create(argc, argv, &cb);
    if (!app) return 1;
    SucuriCoreHandle core = sucuri_core_create(worker_path.toUtf8().constData());
    core_ptr = core;
    sucuri_core_set_ui_app(core, app);
    sucuri_core_bootstrap(core, initial_path.toUtf8().constData());

    const int rc = sucuri_ui_run(app);
    core_ptr = nullptr;
    sucuri_core_destroy(core);
    sucuri_ui_destroy(app);
    return rc;
}
