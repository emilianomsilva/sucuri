#include "app_host.hpp"

#include "backend_gateway.hpp"
#include "contracts/actions.hpp"
#include "dialect.hpp"

#include <QDateTime>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QStandardPaths>
#include <algorithm>
#include <memory>

namespace sucuri {

namespace {

QString format_duration_ms(qint64 ms) {
    if (ms <= 0) return {};
    const qint64 total_s = ms / 1000;
    const qint64 h = total_s / 3600;
    const qint64 m = (total_s % 3600) / 60;
    const qint64 s = total_s % 60;
    if (h > 0) {
        return QStringLiteral("%1:%2:%3").arg(h)
            .arg(m, 2, 10, QLatin1Char('0')).arg(s, 2, 10, QLatin1Char('0'));
    }
    return QStringLiteral("%1:%2").arg(m).arg(s, 2, 10, QLatin1Char('0'));
}

QString format_bitrate(qint64 bps) {
    if (bps <= 0) return {};
    if (bps >= 1000000) return QString::number(bps / 1000000.0, 'f', 2) + QStringLiteral(" Mbps");
    return QString::number((bps + 500) / 1000) + QStringLiteral(" kbps");
}

QString media_meta_text(const QJsonObject& media, const QFileInfo& fi) {
    QStringList lines;
    QString kind = media.value(QStringLiteral("kind")).toString();
    if (kind.isEmpty() || kind == QStringLiteral("other")) kind = QStringLiteral("media");
    lines << QStringLiteral("Type: %1").arg(kind);
    const int w = media.value(QStringLiteral("width")).toInt();
    const int h = media.value(QStringLiteral("height")).toInt();
    if (w > 0 && h > 0) lines << QStringLiteral("Dimensions: %1 × %2").arg(w).arg(h);
    const qint64 duration = media.value(QStringLiteral("duration_ms")).toInteger();
    if (duration > 0) lines << QStringLiteral("Duration: %1").arg(format_duration_ms(duration));
    const qint64 bitrate = media.value(QStringLiteral("bitrate")).toInteger();
    if (bitrate > 0) lines << QStringLiteral("Bitrate: %1").arg(format_bitrate(bitrate));
    const QString codec = media.value(QStringLiteral("codec")).toString();
    if (!codec.isEmpty()) lines << QStringLiteral("Codec: %1").arg(codec);
    const QString media_title = media.value(QStringLiteral("title")).toString();
    if (!media_title.isEmpty()) lines << QStringLiteral("Title: %1").arg(media_title);
    const QString artist = media.value(QStringLiteral("artist")).toString();
    if (!artist.isEmpty()) lines << QStringLiteral("Artist: %1").arg(artist);
    const QString album = media.value(QStringLiteral("album")).toString();
    if (!album.isEmpty()) lines << QStringLiteral("Album: %1").arg(album);
    lines << QStringLiteral("Size: %1 bytes").arg(fi.size());
    if (fi.lastModified().isValid())
        lines << QStringLiteral("Modified: %1").arg(fi.lastModified().toString(Qt::ISODate));
    lines << QStringLiteral("Path: %1").arg(fi.absoluteFilePath());
    return lines.join(QLatin1Char('\n'));
}

struct MediaPreviewState {
    QJsonObject media;
    QByteArray poster;
    bool media_done = false;
    bool poster_done = false;
    bool media_ok = false;
};

} // namespace

AppHost::AppHost(QString worker_binary, QObject* parent)
    : QObject(parent), worker_bin_(std::move(worker_binary)) {
    const QString cfg_root = qEnvironmentVariable("XDG_CONFIG_HOME", QDir::homePath() + QStringLiteral("/.config"));
    const QString data_root = qEnvironmentVariable("XDG_DATA_HOME", QDir::homePath() + QStringLiteral("/.local/share"));
    const QString cache_root = qEnvironmentVariable("XDG_CACHE_HOME", QDir::homePath() + QStringLiteral("/.cache"));
    config_dir_ = cfg_root + QStringLiteral("/sucuri");
    data_dir_ = data_root + QStringLiteral("/sucuri");
    cache_dir_ = cache_root + QStringLiteral("/sucuri/thumbnails");
    metadata_path_ = data_dir_ + QStringLiteral("/metadata.db");
    QDir().mkpath(config_dir_);
    QDir().mkpath(config_dir_ + QStringLiteral("/themes"));
    QDir().mkpath(data_dir_);
    QDir().mkpath(cache_dir_);

    gateway_ = new BackendGateway(worker_bin_, this);
    gateway_->setEventHandler([this](const QString& module, const QString& ev, const QString& jid, const QJsonObject& params) {
        on_module_event(module, ev, jid, params);
    });
}

AppHost::~AppHost() = default;

void AppHost::log_bug(const QString& category, const QString& message) {
    if (data_dir_.isEmpty()) return;
    QDir().mkpath(data_dir_);
    const QString cat = category.isEmpty() ? QStringLiteral("bug") : category;
    const QString line = QStringLiteral("[%1] %2: %3\n")
        .arg(QDateTime::currentDateTime().toString(QStringLiteral("yyyy-MM-dd HH:mm:ss")), cat, message);
    QFile f(data_dir_ + QStringLiteral("/error.log"));
    if (!f.open(QIODevice::WriteOnly | QIODevice::Append)) return;
    f.write(line.toUtf8());
}

bool AppHost::rpc(const QString& module, const QString& method, const QJsonObject& params, ResponseCb cb) {
    // Bug-only diagnostics: normal user-facing failures (not_found,
    // permission_denied, conflict, cancelled, invalid_request...) are not
    // logged. Unexpected protocol/worker failures are appended to
    // <data_dir>/error.log so they can be inspected after a bug report.
    auto wrapped = [this, module, method, cb = std::move(cb)](const QJsonObject& result, const QJsonObject& error) {
        if (!error.isEmpty()) {
            const QString code = error.value(QStringLiteral("code")).toString();
            const bool is_bug = (code == QStringLiteral("internal_error") ||
                                 code == QStringLiteral("closed") ||
                                 code == QStringLiteral("overloaded") ||
                                 code == QStringLiteral("timeout") ||
                                 code == QStringLiteral("unsupported_method") ||
                                 code == QStringLiteral("unsupported_version"));
            if (is_bug) {
                log_bug(QStringLiteral("backend"),
                        QStringLiteral("%1.%2 [%3]: %4")
                            .arg(module, method, code, error.value(QStringLiteral("message")).toString()));
            }
        }
        if (cb) cb(result, error);
    };
    return gateway_->call(module, method, params, wrapped);
}

void AppHost::load_window_state() {
    QFile f(config_dir_ + QStringLiteral("/window.json"));
    if (!f.open(QIODevice::ReadOnly)) return;
    const QByteArray raw = f.read(256 * 1024);
    if (!raw.isEmpty()) sucuri_ui_apply_window_state_json(app_, raw.constData());
}

void AppHost::save_window_state(const QJsonObject& st) {
    QFile f(config_dir_ + QStringLiteral("/window.json"));
    if (f.open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        f.write(QJsonDocument(st).toJson(QJsonDocument::Indented));
    }
}

void AppHost::open_initial_path(const QString& path) {
    const QFileInfo fi(path);
    if (fi.exists() && !fi.isDir()) {
        pending_select_path_ = fi.absoluteFilePath();
        handle_navigate(QStringLiteral("pane-1"), QStringLiteral("tab-1"), fi.absolutePath(), {});
        return;
    }
    pending_select_path_.clear();
    handle_navigate(QStringLiteral("pane-1"), QStringLiteral("tab-1"), path, {});
}

void AppHost::bootstrap(const QString& initial_path) {
    load_window_state();
    const bool explicit_path = !initial_path.isEmpty();
    const QString start_path = explicit_path ? initial_path : QDir::homePath();

    QJsonObject p;
    p.insert(QStringLiteral("config_dir"), config_dir_);
    const bool have_config = rpc(QStringLiteral("config"), QStringLiteral("config.get_settings"), p,
        [this, start_path, explicit_path](const QJsonObject& res, const QJsonObject&) {
            const QJsonObject settings = res.value(QStringLiteral("settings")).toObject();
            apply_performance_settings(settings);
            const QByteArray sjson = QJsonDocument(settings).toJson(QJsonDocument::Compact);
            sucuri_ui_set_settings_json(app_, sjson.constData());

            const bool restore = settings.value(QStringLiteral("layout")).toObject().value(QStringLiteral("restoreSession")).toBool(true);
            bool session_started = false;
            if (restore && !explicit_path) {
                QJsonObject sp;
                sp.insert(QStringLiteral("session_dir"), config_dir_);
                session_started = rpc(QStringLiteral("session"), QStringLiteral("session.load"), sp,
                    [this, start_path](const QJsonObject& sres, const QJsonObject&) {
                        const QJsonValue sess = sres.value(QStringLiteral("session"));
                        if (sess.isObject() && !sess.toObject().isEmpty()) {
                            const QJsonObject so = sess.toObject();
                            const QJsonObject layout = so.contains(QStringLiteral("layout")) ? so.value(QStringLiteral("layout")).toObject() : so;
                            if (!layout.isEmpty()) {
                                const QByteArray lj = QJsonDocument(layout).toJson(QJsonDocument::Compact);
                                sucuri_ui_set_layout_json(app_, lj.constData());
                                return;
                            }
                        }
                        handle_navigate(QStringLiteral("pane-1"), QStringLiteral("tab-1"), start_path, {});
                    });
            }
            if (!session_started) {
                if (explicit_path) open_initial_path(start_path);
                else handle_navigate(QStringLiteral("pane-1"), QStringLiteral("tab-1"), start_path, {});
            }
        });
    if (!have_config) {
        if (explicit_path) open_initial_path(start_path);
        else handle_navigate(QStringLiteral("pane-1"), QStringLiteral("tab-1"), start_path, {});
    }
    rpc(QStringLiteral("config"), QStringLiteral("config.list_themes"), p, [this](const QJsonObject& res, const QJsonObject&) {
        const QByteArray tj = QJsonDocument(res.value(QStringLiteral("themes")).toArray()).toJson(QJsonDocument::Compact);
        sucuri_ui_set_available_themes_json(app_, tj.constData());
    });

    rpc(QStringLiteral("system"), QStringLiteral("system.places"), {}, [this](const QJsonObject& res, const QJsonObject&) {
        const QByteArray j = QJsonDocument(res.value(QStringLiteral("places")).toArray()).toJson(QJsonDocument::Compact);
        sucuri_ui_set_places_json(app_, j.constData());
    });
    rpc(QStringLiteral("system"), QStringLiteral("system.get_bookmarks"), {}, [this](const QJsonObject& res, const QJsonObject&) {
        const QByteArray j = QJsonDocument(res.value(QStringLiteral("bookmarks")).toArray()).toJson(QJsonDocument::Compact);
        sucuri_ui_set_bookmarks_json(app_, j.constData());
    });
    rpc(QStringLiteral("system"), QStringLiteral("system.drives"), {}, [this](const QJsonObject& res, const QJsonObject&) {
        const QByteArray j = QJsonDocument(res.value(QStringLiteral("drives")).toArray()).toJson(QJsonDocument::Compact);
        sucuri_ui_set_drives_json(app_, j.constData());
    });
    rpc(QStringLiteral("system"), QStringLiteral("system.mountable"), {}, [this](const QJsonObject& res, const QJsonObject&) {
        const QByteArray j = QJsonDocument(res.value(QStringLiteral("devices")).toArray()).toJson(QJsonDocument::Compact);
        sucuri_ui_set_mountable_json(app_, j.constData());
    });
    rpc(QStringLiteral("system"), QStringLiteral("system.list_actions"), {}, [this](const QJsonObject& res, const QJsonObject&) {
        QJsonArray actions = res.value(QStringLiteral("actions")).toArray();
        if (actions.isEmpty()) actions = res.value(QStringLiteral("value")).toArray();
        const QByteArray j = QJsonDocument(actions).toJson(QJsonDocument::Compact);
        sucuri_ui_set_user_actions_json(app_, j.constData());
    });
}

void AppHost::on_module_event(const QString& module, const QString& ev, const QString& jid, const QJsonObject& params) {
    if (module == QStringLiteral("sizer")) {
        auto jp = sizer_job_panes_.find(jid);
        if (jp != sizer_job_panes_.end()) {
            const QString pane = jp.value();
            // Ignore results from superseded jobs for the same pane.
            if (pane_sizer_job_.value(pane) == jid) {
                if (ev == QStringLiteral("sizer.batch") || ev == QStringLiteral("sizer.done") ||
                    ev == QStringLiteral("sizer.cancelled")) {
                    const QByteArray normalized = QJsonDocument(dialect::normalize_sizer_batch(params)).toJson(QJsonDocument::Compact);
                    const QByteArray p = pane.toUtf8();
                    sucuri_ui_update_folder_sizes_json(app_, p.constData(), normalized.constData());
                }
                if (ev == QStringLiteral("sizer.done") || ev == QStringLiteral("sizer.cancelled")) {
                    pane_sizer_job_.remove(pane);
                    sizer_job_panes_.remove(jid);
                }
            }
        }
    } else if (module == QStringLiteral("watch")) {
        if (ev == QStringLiteral("watch.event")) {
            for (auto it = watch_subs_.begin(); it != watch_subs_.end(); ++it) {
                if (it.value() == jid) schedule_watch_refresh(it.key());
            }
        }
    } else if (module == QStringLiteral("search")) {
        if (jid == active_finder_job_) {
            for (const auto& v : params.value(QStringLiteral("hits")).toArray()) {
                const QString p = v.toObject().value(QStringLiteral("path")).toString();
                if (!p.isEmpty() && finder_accum_.size() < 60) finder_accum_.append(p);
            }
            QJsonArray arr;
            for (const QString& s : finder_accum_) arr.append(s);
            const QByteArray j = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            sucuri_ui_set_global_finder_results_json(app_, j.constData());
            return;
        }
        if (ev == QStringLiteral("search.batch") || ev == QStringLiteral("search.done") || ev == QStringLiteral("search.cancelled")) {
            QJsonObject p = dialect::normalize_search_batch(params);
            if (ev != QStringLiteral("search.batch")) p.insert(QStringLiteral("done"), true);
            const QByteArray j = jid.toUtf8();
            const QByteArray b = QJsonDocument(p).toJson(QJsonDocument::Compact);
            sucuri_ui_append_search_batch_json(app_, j.constData(), b.constData());
        }
    } else if (module == QStringLiteral("transfer")) {
        const QJsonObject normalized = dialect::normalize_transfer_params(params, jid);
        const QByteArray b = QJsonDocument(normalized).toJson(QJsonDocument::Compact);
        const QString job_key = normalized.value(QStringLiteral("job_id")).toVariant().toString();
        if (!job_key.isEmpty() && normalized.contains(QStringLiteral("dest_dir"))) {
            const QString dd = normalized.value(QStringLiteral("dest_dir")).toString();
            if (!dd.isEmpty()) transfer_dest_dirs_.insert(job_key, dd);
        }
        if (ev == QStringLiteral("transfer.conflict")) {
            sucuri_ui_show_transfer_conflict_json(app_, b.constData());
        } else if (ev == QStringLiteral("transfer.progress") || ev == QStringLiteral("transfer.done") || ev == QStringLiteral("transfer.cancelled")) {
            QJsonObject p = normalized;
            if (ev == QStringLiteral("transfer.done") || ev == QStringLiteral("transfer.cancelled")) {
                p.insert(QStringLiteral("state"), ev == QStringLiteral("transfer.done") ? QStringLiteral("done") : QStringLiteral("cancelled"));
                if (ev == QStringLiteral("transfer.done")) p.insert(QStringLiteral("frac"), 1.0);
                const QString dest = transfer_dest_dirs_.take(job_key);
                // Refresh all panes showing the destination (and active pane),
                // immediately and once more after a short settle delay for
                // FUSE/NTFS mounts.
                refresh_panes_for_destination(dest);
                refresh_active_pane();
                if (!dest.isEmpty()) {
                    QTimer::singleShot(250, this, [this, dest]() { refresh_panes_for_destination(dest); });
                }
            }
            const QByteArray out = QJsonDocument(p).toJson(QJsonDocument::Compact);
            sucuri_ui_update_transfer_json(app_, out.constData());
        }
    } else if (module == QStringLiteral("pty")) {
        const QByteArray s = jid.toUtf8();
        if (ev == QStringLiteral("pty.data")) {
            QString chunk = params.value(QStringLiteral("chunk")).toString();
            if (chunk.isEmpty()) chunk = params.value(QStringLiteral("data")).toString();
            const QByteArray bytes = chunk.toUtf8();
            sucuri_ui_pty_output(app_, s.constData(), bytes.constData(), static_cast<size_t>(bytes.size()));
        } else if (ev == QStringLiteral("pty.exit")) {
            sucuri_ui_pty_exited(app_, s.constData(), params.value(QStringLiteral("exit_code")).toInt(0));
        }
    } else if (module == QStringLiteral("system")) {
        if (ev == QStringLiteral("system.drives_changed")) {
            if (params.contains(QStringLiteral("drives"))) {
                const QByteArray j = QJsonDocument(params.value(QStringLiteral("drives")).toArray()).toJson(QJsonDocument::Compact);
                sucuri_ui_set_drives_json(app_, j.constData());
            }
            if (params.contains(QStringLiteral("mountable"))) {
                const QByteArray j = QJsonDocument(params.value(QStringLiteral("mountable")).toArray()).toJson(QJsonDocument::Compact);
                sucuri_ui_set_mountable_json(app_, j.constData());
            }
        }
    }
}

void AppHost::schedule_watch_refresh(const QString& pane_id) {
    QTimer*& timer = watch_timers_[pane_id];
    if (!timer) {
        timer = new QTimer(this);
        timer->setSingleShot(true);
        connect(timer, &QTimer::timeout, this, [this, pane_id]() { refresh_active_pane(pane_id); });
    }
    timer->start(50);
}

void AppHost::ensure_watch(const QString& pane_id, const QString& path) {
    if (path.contains(QStringLiteral("://"))) return;
    if (watch_subs_.contains(pane_id)) {
        QJsonObject stop_p;
        stop_p.insert(QStringLiteral("sub"), watch_subs_.value(pane_id));
        rpc(QStringLiteral("watch"), QStringLiteral("watch.stop"), stop_p);
    }
    const QString sub = QStringLiteral("watch-%1").arg(pane_id);
    watch_subs_.insert(pane_id, sub);
    QJsonObject sp;
    sp.insert(QStringLiteral("sub"), sub);
    sp.insert(QStringLiteral("path"), path);
    rpc(QStringLiteral("watch"), QStringLiteral("watch.start"), sp);
}

void AppHost::deliver_listing(const QString& pane_id, const QString& tab_id, const QString& path, const QJsonObject& res) {
    std::vector<SucuriEntry> entries;
    std::vector<QByteArray> strs;
    std::vector<std::vector<const char*>> emb_ptrs;
    dialect::entries_from_json(res.value(QStringLiteral("entries")).toArray(), entries, strs, emb_ptrs);
    const QByteArray meta_json = QJsonDocument(dialect::listing_meta(res)).toJson(QJsonDocument::Compact);
    const QByteArray pid = pane_id.toUtf8();
    const QByteArray tid = tab_id.toUtf8();
    const QByteArray p = path.toUtf8();
    sucuri_ui_set_entries(app_, pid.constData(), tid.constData(), p.constData(), entries.data(), entries.size(), meta_json.constData());
    if (!pending_select_path_.isEmpty()) {
        const QFileInfo target(pending_select_path_);
        const QFileInfo listed(path);
        if (target.absolutePath() == listed.absoluteFilePath()) {
            QJsonArray arr;
            arr.append(target.absoluteFilePath());
            const QByteArray sj = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            sucuri_ui_select_paths(app_, pid.constData(), sj.constData());
            pending_select_path_.clear();
        }
    }
}

void AppHost::handle_navigate(const QString& pane_id, const QString& tab_id, const QString& path, const QJsonObject& opts) {
    pane_paths_.insert(pane_id, path);
    pane_tabs_.insert(pane_id, tab_id);
    if (!opts.isEmpty()) pane_opts_.insert(pane_id, opts);
    ensure_watch(pane_id, path);
    if (!path.isEmpty() && !path.contains(QStringLiteral("://")) && path.startsWith(QLatin1Char('/'))) {
        QJsonObject rp;
        rp.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.record_recent"), rp);
    }

    const QString key = path + QLatin1Char('\n') + QString::fromUtf8(QJsonDocument(opts).toJson(QJsonDocument::Compact));
    const qint64 now = QDateTime::currentMSecsSinceEpoch();
    auto cached = list_cache_.find(key);
    if (cached != list_cache_.end() && cached->expires_ms > now) {
        deliver_listing(pane_id, tab_id, path, cached->result);
        return;
    }
    auto inflight = list_inflight_.find(key);
    if (inflight != list_inflight_.end()) {
        inflight->append(ListWaiter{pane_id, tab_id, path});
        return;
    }
    list_inflight_.insert(key, {ListWaiter{pane_id, tab_id, path}});

    QJsonObject params;
    params.insert(QStringLiteral("path"), path);
    params.insert(QStringLiteral("metadata_path"), metadata_path_);
    if (!opts.isEmpty()) params.insert(QStringLiteral("opts"), opts);

    rpc(QStringLiteral("fs"), QStringLiteral("fs.list"), params,
        [this, key](const QJsonObject& res, const QJsonObject& err) {
            const QList<ListWaiter> waiters = list_inflight_.take(key);
            if (!err.isEmpty()) {
                const QString msg = err.value(QStringLiteral("message")).toString(QStringLiteral("Failed to list directory"));
                for (const ListWaiter& w : waiters) {
                    const QByteArray m = msg.toUtf8();
                    const QByteArray pid = w.pane_id.toUtf8();
                    sucuri_ui_show_toast(app_, pid.constData(), m.constData(), 4000);
                }
                return;
            }
            list_cache_.insert(key, ListCacheEntry{res, QDateTime::currentMSecsSinceEpoch() + 1500});
            for (const ListWaiter& w : waiters) deliver_listing(w.pane_id, w.tab_id, w.path, res);
        });
}

void AppHost::refresh_panes_for_destination(const QString& dest) {
    if (dest.isEmpty()) return;
    for (auto it = pane_paths_.begin(); it != pane_paths_.end(); ++it) {
        const QString pane_path = it.value();
        if (pane_path == dest || pane_path.startsWith(dest + QLatin1Char('/')) || pane_path.isEmpty()) {
            refresh_active_pane(it.key());
        }
    }
}

void AppHost::refresh_active_pane(const QString& pane_id) {
    auto refresh_one = [this](const QString& pid) {
        // Force freshness: drop cached listings for this pane's path.
        const QString path = pane_paths_.value(pid);
        QList<QString> stale;
        for (auto it = list_cache_.begin(); it != list_cache_.end(); ++it) {
            if (it.key().startsWith(path + QLatin1Char('\n'))) stale.append(it.key());
        }
        for (const QString& k : stale) list_cache_.remove(k);
        handle_navigate(pid, pane_tabs_.value(pid), path, pane_opts_.value(pid));
    };
    if (!pane_id.isEmpty() && pane_paths_.contains(pane_id)) {
        refresh_one(pane_id);
        return;
    }
    for (auto it = pane_paths_.begin(); it != pane_paths_.end(); ++it) refresh_one(it.key());
}

void AppHost::handle_open_paths(const QJsonArray& paths) {
    if (paths.isEmpty()) return;
    QJsonObject p;
    p.insert(QStringLiteral("paths"), paths);
    rpc(QStringLiteral("system"), QStringLiteral("system.open_files"), p);
    for (const auto& v : paths) {
        const QString path = v.toString();
        if (!path.isEmpty() && !path.contains(QStringLiteral("://")) && path.startsWith(QLatin1Char('/'))) {
            QJsonObject rp;
            rp.insert(QStringLiteral("path"), path);
            rpc(QStringLiteral("fs"), QStringLiteral("fs.record_recent"), rp);
        }
    }
}

void AppHost::handle_request_thumbnail(const QString& path, int size_px) {
    QJsonObject p;
    p.insert(QStringLiteral("path"), path);
    p.insert(QStringLiteral("size"), size_px);
    rpc(QStringLiteral("thumb"), QStringLiteral("thumb.generate"), p,
        [this, path, size_px](const QJsonObject& res, const QJsonObject&) {
            const QString b64 = res.value(QStringLiteral("data")).toString();
            if (b64.isEmpty()) return;
            const QByteArray png = QByteArray::fromBase64(b64.toLatin1());
            if (png.isEmpty()) return;
            const QByteArray pu = path.toUtf8();
            sucuri_ui_set_thumbnail(app_, pu.constData(), size_px, reinterpret_cast<const uint8_t*>(png.constData()), static_cast<size_t>(png.size()));
        });
}

void AppHost::handle_request_preview(const QString& path) {
    const int token = ++preview_seq_;
    auto stale = [this, token]() { return token != preview_seq_; };

    const QFileInfo fi(path);
    const QString ext = fi.suffix().toLower();
    const QString title = fi.fileName();

    auto show_meta = [this, path, title, stale](const QString& text) {
        if (stale()) return;
        const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), mu = text.toUtf8();
        sucuri_ui_set_preview_meta(app_, pu.constData(), tu.constData(), mu.constData(), nullptr, 0);
    };
    auto generic_meta = [this, &fi, path, show_meta](const QString& note) {
        QString text = note;
        if (fi.isDir()) {
            text += QStringLiteral("\nDirectory: ") + path;
        } else {
            text += QStringLiteral("\nPath: ") + path;
            text += QStringLiteral("\nSize: %1 bytes").arg(fi.size());
            if (fi.lastModified().isValid())
                text += QStringLiteral("\nModified: ") + fi.lastModified().toString(Qt::ISODate);
        }
        show_meta(text);
    };
    auto looks_binary = [](const QString& text) {
        for (const QChar& c : text) {
            if (c == QLatin1Char('\0')) return true;
            if (c < QLatin1Char(' ') && c != QLatin1Char('\n') && c != QLatin1Char('\r') && c != QLatin1Char('\t'))
                return true;
        }
        return false;
    };

    static const QStringList kImgExts = {QStringLiteral("png"), QStringLiteral("jpg"), QStringLiteral("jpeg"), QStringLiteral("jfif"), QStringLiteral("gif"), QStringLiteral("webp"), QStringLiteral("bmp"), QStringLiteral("ico"), QStringLiteral("svg"), QStringLiteral("avif"), QStringLiteral("tif"), QStringLiteral("tiff"), QStringLiteral("heic"), QStringLiteral("heif"), QStringLiteral("jxl"), QStringLiteral("ppm"), QStringLiteral("pgm"), QStringLiteral("pbm"), QStringLiteral("tga"), QStringLiteral("jp2"), QStringLiteral("dds"), QStringLiteral("exr")};
    static const QStringList kFastImgExts = {QStringLiteral("png"), QStringLiteral("jpg"), QStringLiteral("jpeg"), QStringLiteral("jfif"), QStringLiteral("gif"), QStringLiteral("webp"), QStringLiteral("bmp")};
    static const QStringList kMdExts = {QStringLiteral("md"), QStringLiteral("markdown")};
    static const QStringList kOfficeExts = {QStringLiteral("docx"), QStringLiteral("docm"), QStringLiteral("odt"), QStringLiteral("odg"), QStringLiteral("pptx"), QStringLiteral("pptm"), QStringLiteral("odp"), QStringLiteral("ods"), QStringLiteral("xlsx"), QStringLiteral("xlsm")};
    static const QStringList kArchiveExts = {QStringLiteral("zip"), QStringLiteral("tar"), QStringLiteral("tgz"), QStringLiteral("gz"), QStringLiteral("xz"), QStringLiteral("bz2"), QStringLiteral("tbz2"), QStringLiteral("txz"), QStringLiteral("7z"), QStringLiteral("rar"), QStringLiteral("jar"), QStringLiteral("war"), QStringLiteral("apk"), QStringLiteral("epub"), QStringLiteral("cbz"), QStringLiteral("zst")};
    static const QStringList kVideoExts = {QStringLiteral("mp4"), QStringLiteral("mkv"), QStringLiteral("avi"), QStringLiteral("mov"), QStringLiteral("webm"), QStringLiteral("m4v"), QStringLiteral("wmv"), QStringLiteral("mpg"), QStringLiteral("mpeg"), QStringLiteral("3gp"), QStringLiteral("ts"), QStringLiteral("m2ts"), QStringLiteral("ogv"), QStringLiteral("flv")};
    static const QStringList kAudioExts = {QStringLiteral("mp3"), QStringLiteral("wav"), QStringLiteral("flac"), QStringLiteral("ogg"), QStringLiteral("oga"), QStringLiteral("m4a"), QStringLiteral("aac"), QStringLiteral("opus"), QStringLiteral("aif"), QStringLiteral("aiff"), QStringLiteral("wma"), QStringLiteral("ape")};
    static const QStringList kBinaryExts = {QStringLiteral("exe"), QStringLiteral("dll"), QStringLiteral("so"), QStringLiteral("dylib"), QStringLiteral("bin"), QStringLiteral("deb"), QStringLiteral("rpm"), QStringLiteral("iso"), QStringLiteral("img"), QStringLiteral("dmg"), QStringLiteral("class"), QStringLiteral("o"), QStringLiteral("a"), QStringLiteral("obj"), QStringLiteral("lib"), QStringLiteral("pyc"), QStringLiteral("woff"), QStringLiteral("woff2"), QStringLiteral("ttf"), QStringLiteral("otf")};

    if (kImgExts.contains(ext)) {
        const bool via_backend = !kFastImgExts.contains(ext);
        if (via_backend) {
            // Qt here has no SVG plugin and may lack TIFF/AVIF/HEIC decoders;
            // the backend rasterizes/converts to a bounded PNG.
            QJsonObject tp;
            tp.insert(QStringLiteral("path"), path);
            tp.insert(QStringLiteral("size"), 1024);
            rpc(QStringLiteral("thumb"), QStringLiteral("thumb.generate"), tp,
                [this, path, title, stale](const QJsonObject& res, const QJsonObject& err) {
                    if (stale()) return;
                    const QByteArray bytes = QByteArray::fromBase64(res.value(QStringLiteral("data")).toString().toLatin1());
                    const QByteArray pu = path.toUtf8(), tu = title.toUtf8();
                    if (!err.isEmpty() || bytes.isEmpty()) {
                        const QString msg = QStringLiteral("Image preview unavailable for this file.\nPath: ") + path;
                        const QByteArray mu = msg.toUtf8();
                        sucuri_ui_set_preview_meta(app_, pu.constData(), tu.constData(), mu.constData(), nullptr, 0);
                        return;
                    }
                    sucuri_ui_set_preview_image(app_, pu.constData(), tu.constData(),
                        reinterpret_cast<const uint8_t*>(bytes.constData()), static_cast<size_t>(bytes.size()));
                });
            return;
        }
        if (fi.size() <= 16 * 1024 * 1024) {
            QFile f(path);
            if (f.open(QIODevice::ReadOnly)) {
                const QByteArray bytes = f.readAll();
                const QByteArray pu = path.toUtf8(), tu = title.toUtf8();
                sucuri_ui_set_preview_image(app_, pu.constData(), tu.constData(),
                    reinterpret_cast<const uint8_t*>(bytes.constData()), static_cast<size_t>(bytes.size()));
                return;
            }
        }
        generic_meta(QStringLiteral("Image is too large for an inline preview."));
        return;
    }

    if (fi.isDir()) {
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.stat"), p,
            [this, path, title, stale](const QJsonObject& res, const QJsonObject&) {
                if (stale()) return;
                const QString meta = QStringLiteral("Directory: %1\nMode: %2").arg(path, res.value(QStringLiteral("mode")).toString());
                const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), mu = meta.toUtf8();
                sucuri_ui_set_preview_meta(app_, pu.constData(), tu.constData(), mu.constData(), nullptr, 0);
            });
        return;
    }

    if (ext == QStringLiteral("pdf")) {
        request_pdf_page(path, 0, 1.0, token);
        return;
    }

    if (kVideoExts.contains(ext) || kAudioExts.contains(ext)) {
        const bool want_poster = kVideoExts.contains(ext);
        auto state = std::make_shared<MediaPreviewState>();
        auto finish = [this, path, title, fi, stale, state]() {
            if (stale()) return;
            if (!state->media_done || !state->poster_done) return;
            QString text;
            if (state->media_ok) {
                text = media_meta_text(state->media, fi);
            } else {
                text = QStringLiteral("Media preview unavailable for this file.\nSize: %1 bytes\nPath: %2")
                    .arg(fi.size()).arg(fi.absoluteFilePath());
            }
            const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), mu = text.toUtf8();
            sucuri_ui_set_preview_meta(app_, pu.constData(), tu.constData(), mu.constData(),
                state->poster.isEmpty() ? nullptr : reinterpret_cast<const uint8_t*>(state->poster.constData()),
                state->poster.size());
        };
        QJsonObject media_params;
        media_params.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.probe_media"), media_params,
            [this, state, stale, finish](const QJsonObject& res, const QJsonObject& err) {
                if (stale()) return;
                state->media = res;
                state->media_ok = err.isEmpty();
                state->media_done = true;
                finish();
            });
        if (want_poster) {
            QJsonObject poster_params;
            poster_params.insert(QStringLiteral("path"), path);
            poster_params.insert(QStringLiteral("size"), 640);
            rpc(QStringLiteral("thumb"), QStringLiteral("thumb.generate"), poster_params,
                [this, state, stale, finish](const QJsonObject& res, const QJsonObject& err) {
                    if (stale()) return;
                    state->poster_done = true;
                    if (err.isEmpty() && res.value(QStringLiteral("supported")).toBool()) {
                        const QByteArray bytes = QByteArray::fromBase64(res.value(QStringLiteral("data")).toString().toLatin1());
                        if (!bytes.isEmpty()) state->poster = bytes;
                    }
                    finish();
                });
        } else {
            state->poster_done = true;
        }
        return;
    }

    if (kArchiveExts.contains(ext) || path.endsWith(QStringLiteral(".tar.gz"), Qt::CaseInsensitive) ||
        path.endsWith(QStringLiteral(".tar.xz"), Qt::CaseInsensitive) ||
        path.endsWith(QStringLiteral(".tar.bz2"), Qt::CaseInsensitive)) {
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("archive"), QStringLiteral("archive.list"), p,
            [this, path, show_meta, generic_meta](const QJsonObject& res, const QJsonObject& err) {
                if (!err.isEmpty()) {
                    generic_meta(QStringLiteral("Archive preview unavailable."));
                    return;
                }
                QString text = QStringLiteral("Archive contents:\n");
                int shown = 0;
                for (const auto& v : res.value(QStringLiteral("entries")).toArray()) {
                    if (shown >= 100) { text += QStringLiteral("…\n"); break; }
                    const QJsonObject e = v.toObject();
                    text += e.value(QStringLiteral("name")).toString();
                    const qint64 sz = e.value(QStringLiteral("size")).toInteger();
                    if (sz > 0) text += QStringLiteral(" (%1 bytes)").arg(sz);
                    text += QLatin1Char('\n');
                    ++shown;
                }
                if (shown == 0) text += QStringLiteral("(empty archive)\n");
                text += QStringLiteral("\nPath: ") + path;
                show_meta(text);
            });
        return;
    }

    if (kBinaryExts.contains(ext)) {
        generic_meta(QStringLiteral("Binary file — no preview available."));
        return;
    }

    if (kOfficeExts.contains(ext)) {
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        p.insert(QStringLiteral("maxBytes"), 262144);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.extract_text"), p,
            [this, path, title, stale, generic_meta](const QJsonObject& res, const QJsonObject& err) {
                if (stale()) return;
                const QString text = res.value(QStringLiteral("text")).toString();
                // Office formats are ZIP containers; a raw-bytes reply
                // (starts with PK) is not readable text.
                if (!err.isEmpty() || text.trimmed().isEmpty() || text.startsWith(QStringLiteral("PK\x03\x04"))) {
                    generic_meta(QStringLiteral("Document preview unavailable for this file."));
                    return;
                }
                const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), tx = text.toUtf8();
                sucuri_ui_set_preview_text(app_, pu.constData(), tu.constData(), tx.constData(), res.value(QStringLiteral("truncated")).toBool() ? 1 : 0);
            });
        return;
    }

    QJsonObject p;
    p.insert(QStringLiteral("path"), path);
    p.insert(QStringLiteral("maxBytes"), 262144);
    rpc(QStringLiteral("fs"), QStringLiteral("fs.read_text"), p,
        [this, path, title, is_md = kMdExts.contains(ext), stale, generic_meta, looks_binary](const QJsonObject& res, const QJsonObject& err) {
            if (stale()) return;
            if (!err.isEmpty()) {
                generic_meta(QStringLiteral("Preview unavailable for this file."));
                return;
            }
            const QString text = res.value(QStringLiteral("text")).toString();
            if (looks_binary(text)) {
                generic_meta(QStringLiteral("Binary file — no preview available."));
                return;
            }
            const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), tx = text.toUtf8();
            if (is_md) {
                sucuri_ui_set_preview_markdown(app_, pu.constData(), tu.constData(), tx.constData());
            } else {
                sucuri_ui_set_preview_text(app_, pu.constData(), tu.constData(), tx.constData(), res.value(QStringLiteral("truncated")).toBool() ? 1 : 0);
            }
        });
}

void AppHost::handle_request_pdf_page(const QString& path, int page, double zoom) {
    const int token = ++preview_seq_;
    request_pdf_page(path, page, zoom, token);
}

void AppHost::request_pdf_page(const QString& path, int page, double zoom, int token) {
    auto stale = [this, token]() { return token != preview_seq_; };
    const QString title = QFileInfo(path).fileName();
    auto fail = [this, path, title, stale](const QString& note) {
        if (stale()) return;
        QString text = note;
        text += QStringLiteral("\nPath: ") + path;
        const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), mu = text.toUtf8();
        sucuri_ui_set_preview_meta(app_, pu.constData(), tu.constData(), mu.constData(), nullptr, 0);
    };

    const double safe_zoom = std::clamp(zoom, 0.25, 4.0);
    QJsonObject info_params;
    info_params.insert(QStringLiteral("path"), path);
    rpc(QStringLiteral("pdf"), QStringLiteral("pdf.info"), info_params,
        [this, path, title, page, safe_zoom, token, stale, fail](const QJsonObject& info, const QJsonObject& info_err) {
            if (stale()) return;
            if (!info_err.isEmpty()) {
                const QString msg = info_err.value(QStringLiteral("message")).toString();
                fail(msg.isEmpty() ? QStringLiteral("PDF preview unavailable for this file.") : msg);
                return;
            }
            int pages = info.value(QStringLiteral("pages")).toInt(0);
            if (pages <= 0) pages = info.value(QStringLiteral("page_count")).toInt(0);
            if (pages <= 0) {
                fail(QStringLiteral("PDF preview unavailable for this file."));
                return;
            }
            const int safe_page = std::clamp(page, 0, pages - 1);
            QJsonObject render_params;
            render_params.insert(QStringLiteral("path"), path);
            render_params.insert(QStringLiteral("page"), safe_page);
            render_params.insert(QStringLiteral("zoom"), safe_zoom);
            render_params.insert(QStringLiteral("format"), QStringLiteral("png"));
            rpc(QStringLiteral("pdf"), QStringLiteral("pdf.render_page"), render_params,
                [this, path, title, safe_page, safe_zoom, pages, token, stale, fail](const QJsonObject& rendered, const QJsonObject& render_err) {
                    if (stale()) return;
                    if (!render_err.isEmpty()) {
                        const QString msg = render_err.value(QStringLiteral("message")).toString();
                        fail(msg.isEmpty() ? QStringLiteral("PDF page unavailable for this file.") : msg);
                        return;
                    }
                    QString b64 = rendered.value(QStringLiteral("data")).toString();
                    if (b64.isEmpty()) b64 = rendered.value(QStringLiteral("bytes")).toString();
                    QByteArray png = QByteArray::fromBase64(b64.toLatin1());
                    if (png.isEmpty()) {
                        fail(QStringLiteral("PDF page unavailable for this file."));
                        return;
                    }
                    QJsonObject text_params;
                    text_params.insert(QStringLiteral("path"), path);
                    text_params.insert(QStringLiteral("max_pages"), safe_page + 1);
                    text_params.insert(QStringLiteral("max_chars"), 65536);
                    rpc(QStringLiteral("pdf"), QStringLiteral("pdf.extract_text"), text_params,
                        [this, path, title, safe_page, pages, png, stale](const QJsonObject& text_res, const QJsonObject&) {
                            if (stale()) return;
                            const QString text = text_res.value(QStringLiteral("text")).toString();
                            const QByteArray pu = path.toUtf8(), tu = title.toUtf8(), tx = text.toUtf8();
                            sucuri_ui_set_preview_pdf(app_, pu.constData(), tu.constData(), safe_page, pages,
                                reinterpret_cast<const uint8_t*>(png.constData()), static_cast<size_t>(png.size()),
                                tx.constData());
                        });
                });
        });
}

void AppHost::apply_performance_settings(const QJsonObject& settings) {
    const QJsonObject perf = settings.value(QStringLiteral("performance")).toObject();
    if (perf.contains(QStringLiteral("ignoreDirs"))) {
        ignore_dirs_.clear();
        for (const auto& v : perf.value(QStringLiteral("ignoreDirs")).toArray())
            if (v.isString()) ignore_dirs_.append(v.toString());
    } else if (ignore_dirs_.isEmpty()) {
        ignore_dirs_ = {QStringLiteral(".git"), QStringLiteral("node_modules"), QStringLiteral("$RECYCLE.BIN")};
    }
    if (perf.contains(QStringLiteral("sizerDepth")))
        sizer_depth_ = std::clamp(perf.value(QStringLiteral("sizerDepth")).toInt(0), 0, 64);
}

void AppHost::handle_sizer_request(const QString& pane_id, const QJsonArray& paths) {
    if (paths.isEmpty()) return;
    const QString jid = QStringLiteral("sizer-%1").arg(sizer_seq_++);
    // Replace any previous job for this pane; only the latest matters.
    if (pane_sizer_job_.contains(pane_id)) {
        sizer_job_panes_.remove(pane_sizer_job_.value(pane_id));
    }
    pane_sizer_job_.insert(pane_id, jid);
    sizer_job_panes_.insert(jid, pane_id);

    gateway_->cancel_module(QStringLiteral("sizer"));
    QJsonObject stop_p;
    stop_p.insert(QStringLiteral("job_id"), jid);
    rpc(QStringLiteral("sizer"), QStringLiteral("sizer.stop"), stop_p);

    QJsonObject p;
    p.insert(QStringLiteral("job_id"), jid);
    p.insert(QStringLiteral("paths"), paths);
    QJsonArray ignore;
    for (const QString& d : ignore_dirs_) ignore.append(d);
    p.insert(QStringLiteral("ignore_dirs"), ignore);
    p.insert(QStringLiteral("max_depth"), sizer_depth_);
    p.insert(QStringLiteral("max_entries"), 200000);
    p.insert(QStringLiteral("max_ms"), 2000);
    rpc(QStringLiteral("sizer"), QStringLiteral("sizer.start"), p);
}

void AppHost::handle_search_start(const QString& job_id, const QJsonObject& opts) {
    QJsonObject p = opts;
    p.insert(QStringLiteral("job_id"), job_id);
    rpc(QStringLiteral("search"), QStringLiteral("search.start"), p);
}

void AppHost::handle_search_stop(const QString& job_id) {
    QJsonObject p;
    p.insert(QStringLiteral("job_id"), job_id);
    rpc(QStringLiteral("search"), QStringLiteral("search.cancel"), p);
}

void AppHost::handle_global_find(const QString& query) {
    if (query.isEmpty()) {
        sucuri_ui_set_global_finder_results_json(app_, "[]");
        return;
    }
    if (!active_finder_job_.isEmpty()) handle_search_stop(active_finder_job_);
    active_finder_job_ = QStringLiteral("finder-%1").arg(sizer_seq_++);
    finder_accum_.clear();
    QJsonObject p;
    p.insert(QStringLiteral("job_id"), active_finder_job_);
    p.insert(QStringLiteral("root"), QDir::homePath());
    p.insert(QStringLiteral("query"), query);
    p.insert(QStringLiteral("mode"), QStringLiteral("names"));
    p.insert(QStringLiteral("recursive"), true);
    rpc(QStringLiteral("search"), QStringLiteral("search.start"), p);
}

void AppHost::handle_transfer_control(const QString& job_id, const QString& op) {
    QJsonObject p;
    p.insert(QStringLiteral("job_id"), job_id.toLongLong());
    rpc(QStringLiteral("transfer"), QStringLiteral("transfer.") + op, p);
}

void AppHost::handle_transfer_resolve(const QString& job_id, const QString& conflict_id, const QString& choice, bool apply_all) {
    QJsonObject p;
    p.insert(QStringLiteral("job_id"), job_id.toLongLong());
    p.insert(QStringLiteral("conflict_id"), conflict_id);
    p.insert(QStringLiteral("choice"), choice);
    p.insert(QStringLiteral("apply_all"), apply_all);
    rpc(QStringLiteral("transfer"), QStringLiteral("transfer.resolve"), p);
}

void AppHost::handle_pty_open(const QString& session_id, int cols, int rows, const QString& cwd) {
    QJsonObject p;
    p.insert(QStringLiteral("id"), session_id);
    p.insert(QStringLiteral("session_id"), session_id);
    p.insert(QStringLiteral("cols"), cols);
    p.insert(QStringLiteral("rows"), rows);
    p.insert(QStringLiteral("cwd"), cwd);
    rpc(QStringLiteral("pty"), QStringLiteral("pty.open"), p);
}

void AppHost::handle_pty_input(const QString& session_id, const QByteArray& data) {
    QJsonObject p;
    p.insert(QStringLiteral("id"), session_id);
    p.insert(QStringLiteral("data"), QString::fromUtf8(data));
    rpc(QStringLiteral("pty"), QStringLiteral("pty.write"), p);
}

void AppHost::handle_pty_resize(const QString& session_id, int cols, int rows) {
    QJsonObject p;
    p.insert(QStringLiteral("id"), session_id);
    p.insert(QStringLiteral("cols"), cols);
    p.insert(QStringLiteral("rows"), rows);
    rpc(QStringLiteral("pty"), QStringLiteral("pty.resize"), p);
}

void AppHost::handle_pty_close(const QString& session_id) {
    QJsonObject p;
    p.insert(QStringLiteral("id"), session_id);
    rpc(QStringLiteral("pty"), QStringLiteral("pty.close"), p);
}

void AppHost::handle_settings_changed(const QJsonObject& settings) {
    apply_performance_settings(settings);
    QJsonObject p;
    p.insert(QStringLiteral("config_dir"), config_dir_);
    p.insert(QStringLiteral("settings"), settings);
    rpc(QStringLiteral("config"), QStringLiteral("config.save_settings"), p);
}

void AppHost::handle_layout_changed(const QJsonObject& layout) {
    QJsonObject p;
    p.insert(QStringLiteral("session_dir"), config_dir_);
    p.insert(QStringLiteral("session"), layout);
    rpc(QStringLiteral("session"), QStringLiteral("session.save"), p);
}

void AppHost::handle_bookmarks_changed(const QJsonArray& bookmarks) {
    QJsonObject p;
    p.insert(QStringLiteral("bookmarks"), bookmarks);
    rpc(QStringLiteral("system"), QStringLiteral("system.set_bookmarks"), p);
}

void AppHost::handle_action(const QString& action_id, const QJsonObject& payload) {
    auto toast = [this](const QString& msg) {
        const QByteArray m = msg.toUtf8();
        sucuri_ui_show_toast(app_, "", m.constData(), 4000);
    };
    // Keep the Latin-1 bytes alive for the whole dispatch: QLatin1String
    // only borrows the buffer (a temporary here dangled and made every
    // action comparison unreliable — Open With / Zip / mutate all broke).
    const QByteArray act_bytes = action_id.toLatin1();
    const QLatin1String id(act_bytes);

    auto mutation_done = [this, toast](const QJsonObject& res, const QJsonObject& err) {
        if (!err.isEmpty()) {
            const QString msg = err.value(QStringLiteral("message")).toString();
            toast(msg.isEmpty() ? QStringLiteral("Operation failed") : msg);
            return;
        }
        if (res.contains(QStringLiteral("ok")) && res.value(QStringLiteral("ok")).isBool() &&
            !res.value(QStringLiteral("ok")).toBool()) {
            toast(QStringLiteral("Operation failed"));
            return;
        }
        refresh_active_pane();
    };

    if (id == QLatin1String("system.mount") || id == QLatin1String("system.unmount") ||
        id == QLatin1String("system.eject") || id == QLatin1String("gvfs.mount_remote")) {
        const QString method = id == QLatin1String("gvfs.mount_remote") ? QStringLiteral("system.mount_remote") : action_id;
        rpc(QStringLiteral("system"), method, payload, [toast](const QJsonObject&, const QJsonObject& err) {
            if (!err.isEmpty()) {
                const QString msg = err.value(QStringLiteral("message")).toString();
                toast(msg.isEmpty() ? QStringLiteral("Device operation failed") : msg);
            }
        });
        return;
    }

    if (id == QLatin1String("fs.restore") || id == QLatin1String("fs.restore_all") || id == QLatin1String("fs.empty_trash")) {
        if (id == QLatin1String("fs.restore")) {
            QJsonArray arr = payload.value(QStringLiteral("paths")).toArray();
            if (arr.isEmpty() && !payload.value(QStringLiteral("path")).toString().isEmpty()) arr.append(payload.value(QStringLiteral("path")).toString());
            for (const auto& v : arr) {
                QJsonObject p;
                p.insert(QStringLiteral("kind"), QStringLiteral("restore"));
                p.insert(QStringLiteral("path"), v.toString());
                rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
            }
        } else {
            QJsonObject p;
            p.insert(QStringLiteral("kind"), id == QLatin1String("fs.restore_all") ? QStringLiteral("restore_all") : QStringLiteral("empty_trash"));
            rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
        }
        return;
    }

    if (id == QLatin1String("fs.remove_recent")) {
        QJsonArray arr = payload.value(QStringLiteral("paths")).toArray();
        if (arr.isEmpty() && !payload.value(QStringLiteral("path")).toString().isEmpty()) arr.append(payload.value(QStringLiteral("path")).toString());
        for (const auto& v : arr) {
            QJsonObject p;
            p.insert(QStringLiteral("path"), v.toString());
            rpc(QStringLiteral("fs"), QStringLiteral("fs.remove_recent"), p, mutation_done);
        }
        return;
    }

    if (id == QLatin1String("file.openLocation")) {
        QString target = payload.value(QStringLiteral("path")).toString();
        if (target.isEmpty()) {
            const QJsonArray arr = payload.value(QStringLiteral("paths")).toArray();
            if (!arr.isEmpty()) target = arr.at(0).toString();
        }
        if (target.isEmpty()) return;
        const QFileInfo fi(target);
        const QString dir = fi.absolutePath();
        const QString pane = payload.value(QStringLiteral("pane_id")).toString();
        if (!pane.isEmpty()) handle_navigate(pane, pane_tabs_.value(pane), dir, pane_opts_.value(pane));
        return;
    }

    if (id == QLatin1String(actions::kFsMutate) || id == QLatin1String(actions::kFsRename)) {
        QJsonObject p = payload;
        if (id == QLatin1String(actions::kFsRename)) p.insert(QStringLiteral("kind"), QStringLiteral("rename"));
        rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
        return;
    }

    if (id == QLatin1String(actions::kFsTrash) || id == QLatin1String(actions::kFsDelete)) {
        const QString kind = (id == QLatin1String(actions::kFsTrash)) ? QStringLiteral("trash") : QStringLiteral("delete");
        for (const auto& v : payload.value(QStringLiteral("paths")).toArray()) {
            QJsonObject p;
            p.insert(QStringLiteral("kind"), kind);
            p.insert(QStringLiteral("path"), v.toString());
            p.insert(QStringLiteral("recursive"), true);
            rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
        }
        return;
    }

    if (id == QLatin1String(actions::kFileBatchRename)) {
        const QString dir = payload.value(QStringLiteral("dir")).toString();
        for (const auto& v : payload.value(QStringLiteral("steps")).toArray()) {
            const QJsonObject st = v.toObject();
            const QString old_n = st.value(QStringLiteral("old")).toString();
            const QString new_n = st.value(QStringLiteral("new")).toString();
            if (old_n.isEmpty() || new_n.isEmpty() || old_n == new_n) continue;
            QJsonObject p;
            p.insert(QStringLiteral("kind"), QStringLiteral("rename"));
            p.insert(QStringLiteral("path"), dir + QLatin1Char('/') + old_n);
            p.insert(QStringLiteral("target"), new_n);
            rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
        }
        return;
    }

    if (id == QLatin1String(actions::kTransferStart) || id == QLatin1String(actions::kFilePaste)) {
        QJsonArray items;
        for (const auto& v : payload.value(QStringLiteral("srcs")).toArray()) {
            QJsonObject it;
            it.insert(QStringLiteral("src"), v.toString());
            items.append(it);
        }
        if (items.isEmpty()) return;
        QJsonObject p;
        p.insert(QStringLiteral("kind"), payload.value(QStringLiteral("kind")).toString(payload.value(QStringLiteral("mode")).toString(QStringLiteral("copy"))));
        p.insert(QStringLiteral("dest_dir"), payload.value(QStringLiteral("dest_dir")).toString());
        p.insert(QStringLiteral("items"), items);
        if (payload.contains(QStringLiteral("conflict_policy"))) p.insert(QStringLiteral("conflict_policy"), payload.value(QStringLiteral("conflict_policy")));
        rpc(QStringLiteral("transfer"), QStringLiteral("transfer.start"), p);
        return;
    }

    if (id == QLatin1String(actions::kFileProperties)) {
        const QString path = payload.value(QStringLiteral("path")).toString();
        if (path.isEmpty()) return;
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        p.insert(QStringLiteral("metadata_path"), metadata_path_);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.stat"), p, [this, path](const QJsonObject& entry_res, const QJsonObject&) {
            const QJsonObject normalized = dialect::normalize_stat_entry(entry_res, path);
            QJsonObject mp;
            mp.insert(QStringLiteral("path"), path);
            rpc(QStringLiteral("fs"), QStringLiteral("fs.probe_media"), mp,
                [this, normalized](const QJsonObject& media_res, const QJsonObject&) {
                    const QByteArray ej = QJsonDocument(normalized).toJson(QJsonDocument::Compact);
                    const QByteArray mj = QJsonDocument(media_res).toJson(QJsonDocument::Compact);
                    sucuri_ui_set_properties_json(app_, ej.constData(), mj.constData());
                });
        });
        return;
    }

    if (id == QLatin1String(actions::kEmojiSearch)) {
        const QString req = payload.value(QStringLiteral("request_id")).toString();
        QJsonObject p;
        p.insert(QStringLiteral("query"), payload.value(QStringLiteral("query")).toString());
        p.insert(QStringLiteral("category"), payload.value(QStringLiteral("category")).toString());
        p.insert(QStringLiteral("limit"), payload.value(QStringLiteral("limit")).toInt(240));
        rpc(QStringLiteral("system"), QStringLiteral("system.search_emojis"), p,
            [this, req](const QJsonObject& res, const QJsonObject& err) {
                QJsonObject out;
                out.insert(QStringLiteral("request_id"), req);
                if (!err.isEmpty()) {
                    out.insert(QStringLiteral("emojis"), QJsonArray());
                    out.insert(QStringLiteral("error"), err.value(QStringLiteral("message")).toString());
                } else {
                    out.insert(QStringLiteral("emojis"), res.value(QStringLiteral("emojis")).toArray());
                }
                const QByteArray j = QJsonDocument(out).toJson(QJsonDocument::Compact);
                sucuri_ui_set_emoji_results_json(app_, j.constData());
            });
        return;
    }

    if (id == QLatin1String(actions::kFsSetEmoji)) {
        QJsonObject p = payload;
        p.insert(QStringLiteral("metadata_path"), metadata_path_);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.set_emoji"), p, [this](const QJsonObject&, const QJsonObject&) { refresh_active_pane(); });
        return;
    }

    if (id == QLatin1String(actions::kFsApplyProperties)) {
        const QString path = payload.value(QStringLiteral("path")).toString();
        const QString octal = payload.value(QStringLiteral("octal")).toString();
        if (!octal.isEmpty()) {
            QJsonObject p;
            p.insert(QStringLiteral("kind"), QStringLiteral("chmod"));
            p.insert(QStringLiteral("path"), path);
            p.insert(QStringLiteral("target"), octal);
            rpc(QStringLiteral("fs"), QStringLiteral("fs.mutate"), p, mutation_done);
        }
        if (payload.contains(QStringLiteral("emoji"))) {
            QJsonObject p;
            p.insert(QStringLiteral("path"), path);
            p.insert(QStringLiteral("emoji"), payload.value(QStringLiteral("emoji")).toString());
            rpc(QStringLiteral("fs"), QStringLiteral("fs.set_emoji"), p,
                [this](const QJsonObject&, const QJsonObject&) { refresh_active_pane(); });
        }
        return;
    }

    if (id == QLatin1String(actions::kFileToggleStar)) {
        const QString path = payload.value(QStringLiteral("path")).toString();
        if (path.isEmpty()) return;
        QJsonObject gp;
        gp.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("fs"), QStringLiteral("fs.get_metadata"), gp, [this, path](const QJsonObject& meta, const QJsonObject& err) {
            if (!err.isEmpty()) return;
            QJsonObject p;
            p.insert(QStringLiteral("metadata_path"), metadata_path_);
            p.insert(QStringLiteral("path"), path);
            p.insert(QStringLiteral("starred"), !meta.value(QStringLiteral("starred")).toBool(false));
            rpc(QStringLiteral("fs"), QStringLiteral("fs.set_starred"), p, [this](const QJsonObject&, const QJsonObject&) { refresh_active_pane(); });
        });
        return;
    }

    if (id == QLatin1String(actions::kToolsHash)) {
        const QString path = payload.value(QStringLiteral("path")).toString();
        if (path.isEmpty()) return;
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        p.insert(QStringLiteral("algorithm"), QStringLiteral("sha256"));
        rpc(QStringLiteral("hash"), QStringLiteral("hash.file"), p, [this, path](const QJsonObject& res, const QJsonObject&) {
            const QString digest = res.value(QStringLiteral("digest")).toString();
            const QByteArray t = QStringLiteral("SHA-256 — %1").arg(QFileInfo(path).fileName()).toUtf8();
            const QByteArray tx = digest.toUtf8();
            sucuri_ui_show_text_result(app_, t.constData(), tx.constData());
        });
        return;
    }

    if (id == QLatin1String(actions::kArchiveCreate) || id == QLatin1String(actions::kArchiveExtract) || id == QLatin1String(actions::kArchiveExtractHere)) {
        QJsonObject p = payload;
        QString method = action_id;
        if (id == QLatin1String(actions::kArchiveExtractHere)) {
            method = QStringLiteral("archive.extract");
            p.insert(QStringLiteral("archive"), payload.value(QStringLiteral("path")).toString());
            p.insert(QStringLiteral("dest_dir"), payload.value(QStringLiteral("dir")).toString());
        }
        rpc(QStringLiteral("archive"), method, p, [this, toast](const QJsonObject& res, const QJsonObject& err) {
            if (!err.isEmpty()) toast(err.value(QStringLiteral("message")).toString(QStringLiteral("Archive operation failed")));
            else if (res.value(QStringLiteral("ok")).isBool() && !res.value(QStringLiteral("ok")).toBool())
                toast(QStringLiteral("Archive operation failed"));
            else {
                const QString done_path = res.value(QStringLiteral("path")).toString();
                toast(done_path.isEmpty() ? QStringLiteral("Archive ready") : QStringLiteral("Archive ready: ") + done_path);
                refresh_active_pane();
            }
        });
        return;
    }

    if (id == QLatin1String(actions::kFileOpenWith)) {
        const QString path = payload.value(QStringLiteral("path")).toString();
        if (path.isEmpty()) return;
        QJsonObject p;
        p.insert(QStringLiteral("path"), path);
        rpc(QStringLiteral("system"), QStringLiteral("system.open_with"), p, [this, path](const QJsonObject& res, const QJsonObject&) {
            const QByteArray pu = path.toUtf8();
            const QByteArray aj = QJsonDocument(res).toJson(QJsonDocument::Compact);
            sucuri_ui_set_open_with_apps_json(app_, pu.constData(), aj.constData());
        });
        return;
    }

    if (id == QLatin1String(actions::kSystemOpenWithApp)) {
        rpc(QStringLiteral("system"), QStringLiteral("system.open_with_app"), payload);
        if (payload.value(QStringLiteral("set_default")).toBool()) {
            rpc(QStringLiteral("system"), QStringLiteral("system.set_default_app"), payload);
        }
        return;
    }

    if (id == QLatin1String(actions::kFileOpenEditor)) {
        rpc(QStringLiteral("system"), QStringLiteral("system.open_editor"), payload);
        return;
    }

    if (id == QLatin1String(actions::kToolsOpenTerminalHere)) {
        QJsonObject p;
        const QString target = payload.value(QStringLiteral("path")).toString();
        p.insert(QStringLiteral("dir"), QFileInfo(target).isDir() ? target : payload.value(QStringLiteral("dir")).toString());
        rpc(QStringLiteral("system"), QStringLiteral("system.open_terminal"), p);
        return;
    }

    if (id == QLatin1String(actions::kSystemSetWallpaper)) {
        rpc(QStringLiteral("system"), QStringLiteral("system.set_wallpaper"), payload);
        return;
    }

    if (id == QLatin1String(actions::kClipboardWriteFiles)) {
        rpc(QStringLiteral("system"), QStringLiteral("system.clipboard_write_files"), payload);
        return;
    }

    if (id == QLatin1String(actions::kConfigImportTheme)) {
        QJsonObject p;
        p.insert(QStringLiteral("config_dir"), config_dir_);
        p.insert(QStringLiteral("theme"), payload);
        rpc(QStringLiteral("config"), QStringLiteral("config.import_theme"), p);
        return;
    }

    if (action_id.startsWith(QLatin1String(actions::kSystemRunActionPrefix))) {
        QJsonObject p;
        p.insert(QStringLiteral("action_id"), action_id.mid(18));
        p.insert(QStringLiteral("paths"), payload.value(QStringLiteral("paths")));
        rpc(QStringLiteral("system"), QStringLiteral("system.run_action"), p);
        return;
    }
}

void AppHost::handle_close(const QJsonObject& window_state, const QJsonObject& session_layout) {
    save_window_state(window_state);
    handle_layout_changed(session_layout);
}

} // namespace sucuri
