#pragma once

#include "sucuri_ui.h"

#include <QDateTime>
#include <QHash>
#include <QJsonArray>
#include <QJsonObject>
#include <QObject>
#include <QString>
#include <QTimer>

namespace sucuri {

class BackendGateway;

// Orchestrates the backend modules for the UI: bootstrap (settings,
// session, places, bookmarks, drives, themes), navigation/listings
// with a short-lived cache and in-flight dedupe, previews,
// thumbnails, sizer/search/transfer/watch event routing, PTY and
// the generic action channel. Lives on the GUI thread; all worker
// I/O happens on BackendGateway threads. Results are pushed into
// the UI through the thread-safe sucuri_ui_* functions.
class AppHost : public QObject {
    Q_OBJECT

public:
    explicit AppHost(QString worker_binary, QObject* parent = nullptr);
    ~AppHost() override;

    void setUiApp(SucuriAppHandle app) { app_ = app; }
    void bootstrap(const QString& initial_path = QString());

    void handle_navigate(const QString& pane_id, const QString& tab_id, const QString& path, const QJsonObject& opts);
    void handle_open_paths(const QJsonArray& paths);
    void handle_request_thumbnail(const QString& path, int size_px);
    void handle_request_preview(const QString& path);
    void handle_request_pdf_page(const QString& path, int page, double zoom);
    void handle_sizer_request(const QString& pane_id, const QJsonArray& paths);
    void handle_search_start(const QString& job_id, const QJsonObject& opts);
    void handle_search_stop(const QString& job_id);
    void handle_global_find(const QString& query);
    void handle_transfer_control(const QString& job_id, const QString& op);
    void handle_transfer_resolve(const QString& job_id, const QString& conflict_id, const QString& choice, bool apply_all);
    void handle_pty_open(const QString& session_id, int cols, int rows, const QString& cwd);
    void handle_pty_input(const QString& session_id, const QByteArray& data);
    void handle_pty_resize(const QString& session_id, int cols, int rows);
    void handle_pty_close(const QString& session_id);
    void handle_settings_changed(const QJsonObject& settings);
    void handle_layout_changed(const QJsonObject& layout);
    void handle_bookmarks_changed(const QJsonArray& bookmarks);
    void handle_action(const QString& action_id, const QJsonObject& payload);
    void handle_close(const QJsonObject& window_state, const QJsonObject& session_layout);

private:
    using ResponseCb = std::function<void(const QJsonObject& result, const QJsonObject& error)>;

    bool rpc(const QString& module, const QString& method, const QJsonObject& params, ResponseCb cb = nullptr);
    void log_bug(const QString& category, const QString& message);
    void on_module_event(const QString& module, const QString& ev, const QString& jid, const QJsonObject& params);
    void refresh_active_pane(const QString& pane_id = QString());
    void refresh_panes_for_destination(const QString& dest);
    void schedule_watch_refresh(const QString& pane_id);
    void load_window_state();
    void save_window_state(const QJsonObject& st);
    void ensure_watch(const QString& pane_id, const QString& path);
    void apply_performance_settings(const QJsonObject& settings);
    void deliver_listing(const QString& pane_id, const QString& tab_id, const QString& path, const QJsonObject& res);
    void request_pdf_page(const QString& path, int page, double zoom, int token);
    void open_initial_path(const QString& path);

    QString worker_bin_;
    SucuriAppHandle app_ = nullptr;
    QString config_dir_;
    QString data_dir_;
    QString cache_dir_;
    QString metadata_path_;

    BackendGateway* gateway_ = nullptr;
    QHash<QString, QString> pane_paths_;
    QHash<QString, QString> pane_tabs_;
    QHash<QString, QJsonObject> pane_opts_;
    QHash<QString, QString> watch_subs_;
    QHash<QString, QString> sizer_job_panes_;
    QHash<QString, QString> pane_sizer_job_;
    QStringList ignore_dirs_;
    int sizer_depth_ = 0;
    QHash<QString, QTimer*> watch_timers_;
    QHash<QString, QString> transfer_dest_dirs_;
    QString active_finder_job_;
    QStringList finder_accum_;
    QString pending_select_path_;
    int sizer_seq_ = 1;
    int preview_seq_ = 0; // bumped per preview request; stale replies dropped

    struct ListWaiter {
        QString pane_id;
        QString tab_id;
        QString path;
    };
    struct ListCacheEntry {
        QJsonObject result;
        qint64 expires_ms = 0;
    };
    QHash<QString, ListCacheEntry> list_cache_;
    QHash<QString, QList<ListWaiter>> list_inflight_;
};

} // namespace sucuri
