// Unit checks for the wire-dialect normalization in libsucuri_core.
#include "dialect.hpp"

#include <QJsonArray>
#include <QJsonObject>
#include <cstdio>

namespace {

int failures = 0;

void check(bool cond, const char* label) {
    if (!cond) {
        std::printf("FAIL %s\n", label);
        ++failures;
    }
}

} // namespace

int main() {
    using namespace sucuri::dialect;

    // normalize_ms: seconds upscale, ms pass through, zero stays zero.
    check(normalize_ms(1797517285LL) == 1797517285000LL, "seconds -> ms");
    check(normalize_ms(1797517285570LL) == 1797517285570LL, "ms unchanged");
    check(normalize_ms(0) == 0, "zero unchanged");

    // mode strings from POSIX bits.
    check(mode_string_from_bits(33188) == QStringLiteral("-rw-r--r--"), "regular 0644");
    check(mode_string_from_bits(16877) == QStringLiteral("drwxr-xr-x"), "dir 0755");
    check(mode_string_from_bits(41471) == QStringLiteral("lrwxrwxrwx"), "symlink 0777");
    check(mode_string_from_bits(35309) == QStringLiteral("-rwsr-xr-x"), "setuid 4755");

    // mode from JSON: string passes through, integer converts.
    check(mode_string_from_json_value(QJsonValue(QStringLiteral("-rw-------"))) == QStringLiteral("-rw-------"), "string mode");
    check(mode_string_from_json_value(QJsonValue(16877)) == QStringLiteral("drwxr-xr-x"), "int mode");

    // entries: legacy seconds timestamps without mode/owner on nonexistent paths
    // plus a canonical entry.
    QJsonArray arr;
    {
        QJsonObject e;
        e.insert(QStringLiteral("name"), QStringLiteral("Rosé.txt"));
        e.insert(QStringLiteral("path"), QStringLiteral("/nonexistent-xyz/Rosé.txt"));
        e.insert(QStringLiteral("extension"), QStringLiteral("txt"));
        e.insert(QStringLiteral("isDir"), false);
        e.insert(QStringLiteral("isHidden"), false);
        e.insert(QStringLiteral("size"), 42);
        e.insert(QStringLiteral("modified"), 1797517285); // seconds
        arr.append(e);
    }
    {
        QJsonObject e;
        e.insert(QStringLiteral("name"), QStringLiteral("dir"));
        e.insert(QStringLiteral("path"), QStringLiteral("/nonexistent-xyz/dir"));
        e.insert(QStringLiteral("isDir"), true);
        e.insert(QStringLiteral("isHidden"), true);
        e.insert(QStringLiteral("mode"), QStringLiteral("drwxr-xr-x"));
        e.insert(QStringLiteral("owner"), QStringLiteral("emiliano"));
        e.insert(QStringLiteral("starred"), true);
        e.insert(QStringLiteral("modified"), 1797517285570LL); // ms
        e.insert(QStringLiteral("emblems"), QJsonArray{QStringLiteral("emblem-favorite")});
        arr.append(e);
    }
    std::vector<SucuriEntry> entries;
    std::vector<QByteArray> strs;
    std::vector<std::vector<const char*>> embs;
    entries_from_json(arr, entries, strs, embs);
    check(entries.size() == 2, "entries count");
    if (entries.size() == 2) {
        check(entries[0].modified_ms == 1797517285000LL, "entry seconds -> ms");
        check(entries[0].size == 42, "entry size");
        check(!(entries[0].flags & SUCURI_ENTRY_IS_DIR), "file not dir");
        check((entries[1].flags & SUCURI_ENTRY_IS_DIR) != 0, "dir flag");
        check((entries[1].flags & SUCURI_ENTRY_IS_HIDDEN) != 0, "hidden flag");
        check((entries[1].flags & SUCURI_ENTRY_STARRED) != 0, "starred flag");
        check(entries[1].emblem_count == 1 && entries[1].emblems && entries[1].emblems[0] &&
                  QString::fromUtf8(entries[1].emblems[0]) == QStringLiteral("emblem-favorite"),
              "emblems");
        check(entries[0].name && QString::fromUtf8(entries[0].name) == QStringLiteral("Rosé.txt"), "utf8 name");
    }

    // listing meta
    {
        QJsonObject res;
        res.insert(QStringLiteral("fileCount"), 3);
        res.insert(QStringLiteral("dirCount"), 1);
        res.insert(QStringLiteral("directBytes"), 99);
        const QJsonObject meta = listing_meta(res);
        check(meta.value(QStringLiteral("fileCount")).toInt() == 3, "meta fileCount");
        check(meta.value(QStringLiteral("directBytes")).toInt() == 99, "meta directBytes");
    }

    // transfer alias normalization
    {
        QJsonObject p;
        p.insert(QStringLiteral("jobId"), 7);
        p.insert(QStringLiteral("destName"), QStringLiteral("f.txt"));
        p.insert(QStringLiteral("bytes"), 12);
        const QJsonObject n = normalize_transfer_params(p, QStringLiteral("7"));
        check(n.value(QStringLiteral("job_id")).toInt() == 7, "transfer job_id");
        check(n.value(QStringLiteral("dest_name")).toString() == QStringLiteral("f.txt"), "transfer dest_name");
        check(n.value(QStringLiteral("bytes_done")).toInt() == 12, "transfer bytes_done");
    }

    // sizer alias normalization
    {
        QJsonObject item;
        item.insert(QStringLiteral("totalBytes"), 100);
        item.insert(QStringLiteral("fileCount"), 2);
        QJsonObject p;
        p.insert(QStringLiteral("items"), QJsonArray{item});
        const QJsonObject n = normalize_sizer_batch(p);
        const QJsonObject it = n.value(QStringLiteral("items")).toArray().first().toObject();
        check(it.value(QStringLiteral("total_bytes")).toInt() == 100, "sizer total_bytes");
        check(it.value(QStringLiteral("file_count")).toInt() == 2, "sizer file_count");
    }

    std::printf(failures == 0 ? "core_dialect OK\n" : "core_dialect %d failures\n", failures);
    return failures ? 1 : 0;
}
