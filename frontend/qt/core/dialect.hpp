#pragma once

#include "sucuri_ui.h"

#include <QJsonArray>
#include <QJsonObject>
#include <QJsonValue>
#include <QString>
#include <vector>

namespace sucuri::dialect {

// Backend timestamp units diverge: some emit epoch seconds, others epoch
// milliseconds. Normalize everything < 1e11 (year 5138 in seconds, 1973
// in ms) up to milliseconds.
qint64 normalize_ms(qint64 v);

// POSIX-shaped mode bits (as emitted by stat-like backend calls) to the
// canonical "-rwxr-xr-x" string. Pure bit mapping, OS-independent.
QString mode_string_from_bits(qint64 mode_bits);
QString mode_string_from_json_value(const QJsonValue& v);

// Fill FileEntry fields a backend may omit (mode/owner/group/linkTarget/
// accessed/created) from the local filesystem, portably
// (std::filesystem + QFileInfo — works on Linux, macOS and Windows).
// Backend values always win; only empty fields are filled.
void fill_local_fallbacks(const QString& path, QString* mode, QString* owner, QString* group,
                          QString* link_target, qint64* accessed_ms, qint64* created_ms,
                          bool* is_symlink);

// Convert one fs.list result object into C ABI entries. The keepalive
// containers must outlive the sucuri_ui_set_entries() call.
void entries_from_json(const QJsonArray& arr, std::vector<SucuriEntry>& out,
                       std::vector<QByteArray>& keepalive_strings,
                       std::vector<std::vector<const char*>>& keepalive_emblems);

QJsonObject listing_meta(const QJsonObject& res);

// Normalize one fs.stat result for the Properties dialog (ms timestamps,
// string mode, local fallbacks for omitted fields).
QJsonObject normalize_stat_entry(QJsonObject entry, const QString& path);

// Event/params normalizers (canonical snake_case outward):
QJsonObject normalize_sizer_batch(const QJsonObject& params);
QJsonObject normalize_search_batch(const QJsonObject& params);
QJsonObject normalize_transfer_params(const QJsonObject& params, const QString& fallback_job_id);

} // namespace sucuri::dialect
