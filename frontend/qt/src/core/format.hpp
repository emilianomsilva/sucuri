#pragma once

#include <QString>
#include <QStringList>
#include <cstdint>

class QMimeData;

namespace sucuri {

QString format_size(uint64_t bytes, const QString& unit = QStringLiteral("iec"));
QString format_date(int64_t timestamp_raw, const QString& mode = QStringLiteral("relative"));
QString format_type_label(bool is_dir, const QString& extension);

bool fuzzy_match(const QString& haystack, const QString& query);
int fuzzy_score(const QString& haystack, const QString& query);

QString first_grapheme_cluster(const QString& text);

// SEC-17 hardened local drop extraction
QStringList extract_local_drop_paths(const QMimeData* mime);
QMimeData* build_paths_mime_data(const QStringList& paths, bool cut = false);

// SEC-14 remote URI builder (returns empty string and populates err on failure)
QString build_server_uri(
    const QString& scheme,
    const QString& host,
    const QString& user,
    int port,
    const QString& path,
    QString* err_out = nullptr
);

} // namespace sucuri
