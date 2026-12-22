#include "dialect.hpp"

#include <QFileInfo>
#include <filesystem>
#include <system_error>

namespace sucuri::dialect {

qint64 normalize_ms(qint64 v) { return (v > 0 && v < 100000000000LL) ? v * 1000 : v; }

namespace {
// POSIX mode_t bit constants (kept numeric so this stays OS-independent).
constexpr qint64 kIfmt = 61440;    // 0170000
constexpr qint64 kIfdir = 16384;   // 0040000
constexpr qint64 kIfblk = 24576;   // 0060000
constexpr qint64 kIfchr = 8192;    // 0020000
constexpr qint64 kIfifo = 4096;    // 0010000
constexpr qint64 kIfsifr = 49152;  // 0140000 (socket)
constexpr qint64 kIflnk = 40960;   // 0120000
constexpr qint64 kIsuid = 2048;    // 0004000
constexpr qint64 kIsgid = 1024;    // 0002000
constexpr qint64 kIsvtx = 512;     // 0001000
} // namespace

QString mode_string_from_bits(qint64 m) {
    QString s;
    s.reserve(10);
    switch (m & kIfmt) {
    case kIfdir: s.append(QLatin1Char('d')); break;
    case kIflnk: s.append(QLatin1Char('l')); break;
    case kIfblk: s.append(QLatin1Char('b')); break;
    case kIfchr: s.append(QLatin1Char('c')); break;
    case kIfifo: s.append(QLatin1Char('p')); break;
    case kIfsifr: s.append(QLatin1Char('s')); break;
    default: s.append(QLatin1Char('-')); break;
    }
    const char* perms = "rwxrwxrwx";
    for (int i = 0; i < 9; ++i) s.append((m & (1u << (8 - i))) ? QLatin1Char(perms[i]) : QLatin1Char('-'));
    if (m & kIsuid) s[3] = (s[3] == QLatin1Char('x')) ? QLatin1Char('s') : QLatin1Char('S');
    if (m & kIsgid) s[6] = (s[6] == QLatin1Char('x')) ? QLatin1Char('s') : QLatin1Char('S');
    if (m & kIsvtx) s[9] = (s[9] == QLatin1Char('x')) ? QLatin1Char('t') : QLatin1Char('T');
    return s;
}

QString mode_string_from_json_value(const QJsonValue& v) {
    if (v.isString()) return v.toString();
    if (v.isDouble()) return mode_string_from_bits(v.toInteger());
    return {};
}

void fill_local_fallbacks(const QString& path, QString* mode, QString* owner, QString* group,
                          QString* link_target, qint64* accessed_ms, qint64* created_ms,
                          bool* is_symlink) {
    namespace fs = std::filesystem;
    std::error_code ec;
    const fs::file_status st = fs::symlink_status(fs::path(path.toStdString()), ec);
    if (!ec && st.type() != fs::file_type::not_found && st.type() != fs::file_type::none) {
        if (is_symlink && st.type() == fs::file_type::symlink) *is_symlink = true;
        if (mode && mode->isEmpty()) {
            QString s;
            switch (st.type()) {
            case fs::file_type::directory: s.append(QLatin1Char('d')); break;
            case fs::file_type::symlink: s.append(QLatin1Char('l')); break;
            case fs::file_type::character: s.append(QLatin1Char('c')); break;
            case fs::file_type::block: s.append(QLatin1Char('b')); break;
            case fs::file_type::fifo: s.append(QLatin1Char('p')); break;
            case fs::file_type::socket: s.append(QLatin1Char('s')); break;
            default: s.append(QLatin1Char('-')); break;
            }
            const fs::perms p = st.permissions();
            const fs::perms bits[9] = {fs::perms::owner_read, fs::perms::owner_write, fs::perms::owner_exec,
                                       fs::perms::group_read, fs::perms::group_write, fs::perms::group_exec,
                                       fs::perms::others_read, fs::perms::others_write, fs::perms::others_exec};
            const char* letters = "rwxrwxrwx";
            for (int i = 0; i < 9; ++i) s.append((p & bits[i]) != fs::perms::none ? QLatin1Char(letters[i]) : QLatin1Char('-'));
            if ((p & fs::perms::set_uid) != fs::perms::none) s[3] = (s[3] == QLatin1Char('x')) ? QLatin1Char('s') : QLatin1Char('S');
            if ((p & fs::perms::set_gid) != fs::perms::none) s[6] = (s[6] == QLatin1Char('x')) ? QLatin1Char('s') : QLatin1Char('S');
            if ((p & fs::perms::sticky_bit) != fs::perms::none) s[9] = (s[9] == QLatin1Char('x')) ? QLatin1Char('t') : QLatin1Char('T');
            *mode = s;
        }
    }
    const QFileInfo fi(path);
    if (fi.exists()) {
        if (accessed_ms && *accessed_ms == 0) *accessed_ms = fi.lastRead().toMSecsSinceEpoch();
        if (created_ms && *created_ms == 0) {
            const QDateTime bt = fi.birthTime();
            *created_ms = (bt.isValid() ? bt : fi.lastModified()).toMSecsSinceEpoch();
        }
    }
    if (owner && owner->isEmpty()) *owner = fi.owner();
    if (group && group->isEmpty()) *group = fi.group();
    if (link_target && link_target->isEmpty() && fi.isSymLink()) *link_target = fi.symLinkTarget();
}

void entries_from_json(const QJsonArray& arr, std::vector<SucuriEntry>& out,
                       std::vector<QByteArray>& keepalive_strings,
                       std::vector<std::vector<const char*>>& keepalive_emblems) {
    keepalive_strings.reserve(static_cast<size_t>(arr.size()) * 8);
    keepalive_emblems.reserve(static_cast<size_t>(arr.size()));
    out.reserve(static_cast<size_t>(arr.size()));

    auto keep = [&](const QString& s) -> const char* {
        keepalive_strings.push_back(s.toUtf8());
        return keepalive_strings.back().constData();
    };

    for (const auto& v : arr) {
        const QJsonObject e = v.toObject();
        SucuriEntry se{};
        se.struct_size = sizeof(SucuriEntry);
        se.name = keep(e.value(QStringLiteral("name")).toString());
        const QString path_s = e.value(QStringLiteral("path")).toString();
        se.path = keep(path_s);
        se.extension = keep(e.value(QStringLiteral("extension")).toString());
        QString mode_s = mode_string_from_json_value(e.value(QStringLiteral("mode")));
        QString owner_s = e.value(QStringLiteral("owner")).toString();
        QString group_s = e.value(QStringLiteral("group")).toString();
        QString link_s = e.value(QStringLiteral("linkTarget")).toString();
        qint64 accessed = normalize_ms(e.value(QStringLiteral("accessed")).toInteger());
        qint64 created = normalize_ms(e.value(QStringLiteral("created")).toInteger());
        bool is_symlink = !link_s.isEmpty() || mode_s.startsWith(QLatin1Char('l'));
        // Fast path: when the backend already sent complete metadata do NOT
        // touch the local filesystem on the GUI thread (mounted FUSE/NTFS
        // filesystems make per-entry stat expensive).
        const bool need_fallback = mode_s.isEmpty() || owner_s.isEmpty() || group_s.isEmpty() ||
                                   accessed == 0 || created == 0 ||
                                   (is_symlink && link_s.isEmpty());
        if (need_fallback) {
            fill_local_fallbacks(path_s, &mode_s, &owner_s, &group_s, &link_s, &accessed, &created, &is_symlink);
        }
        se.mode = keep(mode_s);
        se.owner = keep(owner_s);
        se.group = keep(group_s);
        se.link_target = keep(link_s);
        se.emoji = keep(e.value(QStringLiteral("emoji")).toString());
        se.git_status = keep(QString());

        se.size = static_cast<uint64_t>(std::max<qint64>(0, e.value(QStringLiteral("size")).toInteger()));
        se.modified_ms = static_cast<int64_t>(normalize_ms(e.value(QStringLiteral("modified")).toInteger()));
        se.accessed_ms = static_cast<int64_t>(accessed);
        se.created_ms = static_cast<int64_t>(created);

        uint32_t flags = 0;
        if (e.value(QStringLiteral("isDir")).toBool()) flags |= SUCURI_ENTRY_IS_DIR;
        if (e.value(QStringLiteral("isHidden")).toBool()) flags |= SUCURI_ENTRY_IS_HIDDEN;
        if (is_symlink) flags |= SUCURI_ENTRY_IS_SYMLINK;
        if (e.value(QStringLiteral("starred")).toBool()) flags |= SUCURI_ENTRY_STARRED;
        if (mode_s.size() >= 10 && (mode_s.at(3) == QLatin1Char('x') || mode_s.at(6) == QLatin1Char('x') || mode_s.at(9) == QLatin1Char('x'))) {
            flags |= SUCURI_ENTRY_EXECUTABLE;
        }
        se.flags = flags;

        std::vector<const char*> embs;
        for (const auto& ev : e.value(QStringLiteral("emblems")).toArray()) {
            if (ev.isString()) embs.push_back(keep(ev.toString()));
        }
        keepalive_emblems.push_back(std::move(embs));
        se.emblems = keepalive_emblems.back().empty() ? nullptr : keepalive_emblems.back().data();
        se.emblem_count = keepalive_emblems.back().size();
        out.push_back(se);
    }
}

QJsonObject listing_meta(const QJsonObject& res) {
    QJsonObject meta;
    meta.insert(QStringLiteral("fileCount"), res.value(QStringLiteral("fileCount")).toInt());
    meta.insert(QStringLiteral("dirCount"), res.value(QStringLiteral("dirCount")).toInt());
    meta.insert(QStringLiteral("directBytes"), res.value(QStringLiteral("directBytes")));
    return meta;
}

QJsonObject normalize_stat_entry(QJsonObject entry, const QString& path) {
    for (const char* k : {"modified", "accessed", "created"}) {
        if (entry.contains(QLatin1String(k)))
            entry.insert(QLatin1String(k), normalize_ms(entry.value(QLatin1String(k)).toInteger()));
    }
    entry.insert(QStringLiteral("mode"), mode_string_from_json_value(entry.value(QStringLiteral("mode"))));
    QString mode_s = entry.value(QStringLiteral("mode")).toString();
    QString owner_s = entry.value(QStringLiteral("owner")).toString();
    QString group_s = entry.value(QStringLiteral("group")).toString();
    QString link_s = entry.value(QStringLiteral("linkTarget")).toString();
    qint64 accessed = entry.value(QStringLiteral("accessed")).toInteger();
    qint64 created = entry.value(QStringLiteral("created")).toInteger();
    const bool need_fallback = mode_s.isEmpty() || owner_s.isEmpty() || group_s.isEmpty() ||
                               accessed == 0 || created == 0 ||
                               (mode_s.startsWith(QLatin1Char('l')) && link_s.isEmpty());
    if (need_fallback) {
        fill_local_fallbacks(path, &mode_s, &owner_s, &group_s, &link_s, &accessed, &created, nullptr);
    }
    entry.insert(QStringLiteral("mode"), mode_s);
    entry.insert(QStringLiteral("owner"), owner_s);
    entry.insert(QStringLiteral("group"), group_s);
    if (!link_s.isEmpty()) entry.insert(QStringLiteral("linkTarget"), link_s);
    if (accessed != 0) entry.insert(QStringLiteral("accessed"), accessed);
    if (created != 0) entry.insert(QStringLiteral("created"), created);
    return entry;
}

QJsonObject normalize_sizer_batch(const QJsonObject& params) {
    QJsonObject normalized = params;
    QJsonArray items;
    for (const auto& v : params.value(QStringLiteral("items")).toArray()) {
        QJsonObject it = v.toObject();
        if (!it.contains(QStringLiteral("total_bytes")) && it.contains(QStringLiteral("totalBytes")))
            it.insert(QStringLiteral("total_bytes"), it.value(QStringLiteral("totalBytes")));
        if (!it.contains(QStringLiteral("file_count")) && it.contains(QStringLiteral("fileCount")))
            it.insert(QStringLiteral("file_count"), it.value(QStringLiteral("fileCount")));
        if (!it.contains(QStringLiteral("dir_count")) && it.contains(QStringLiteral("dirCount")))
            it.insert(QStringLiteral("dir_count"), it.value(QStringLiteral("dirCount")));
        items.append(it);
    }
    normalized.insert(QStringLiteral("items"), items);
    return normalized;
}

QJsonObject normalize_search_batch(const QJsonObject& params) {
    QJsonObject p = params;
    QJsonArray hits;
    for (const auto& v : params.value(QStringLiteral("hits")).toArray()) {
        QJsonObject h = v.toObject();
        if (h.contains(QStringLiteral("modified")))
            h.insert(QStringLiteral("modified"), normalize_ms(h.value(QStringLiteral("modified")).toInteger()));
        hits.append(h);
    }
    if (!hits.isEmpty() || params.contains(QStringLiteral("hits"))) p.insert(QStringLiteral("hits"), hits);
    return p;
}

QJsonObject normalize_transfer_params(const QJsonObject& params, const QString& fallback_job_id) {
    QJsonObject normalized = params;
    if (!normalized.contains(QStringLiteral("job_id"))) {
        if (normalized.contains(QStringLiteral("jobId"))) normalized.insert(QStringLiteral("job_id"), normalized.value(QStringLiteral("jobId")));
        else if (!fallback_job_id.isEmpty()) normalized.insert(QStringLiteral("job_id"), fallback_job_id);
    }
    if (!normalized.contains(QStringLiteral("dest_name")) && normalized.contains(QStringLiteral("destName")))
        normalized.insert(QStringLiteral("dest_name"), normalized.value(QStringLiteral("destName")));
    if (!normalized.contains(QStringLiteral("dest_dir")) && normalized.contains(QStringLiteral("destDir")))
        normalized.insert(QStringLiteral("dest_dir"), normalized.value(QStringLiteral("destDir")));
    if (!normalized.contains(QStringLiteral("bytes_done")) && normalized.contains(QStringLiteral("bytes")))
        normalized.insert(QStringLiteral("bytes_done"), normalized.value(QStringLiteral("bytes")));
    return normalized;
}

} // namespace sucuri::dialect
