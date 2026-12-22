#include "core/format.hpp"

#include <QDateTime>
#include <QLocale>
#include <QMimeData>
#include <QRegularExpression>
#include <QUrl>
#include <cmath>

namespace sucuri {

QString format_size(uint64_t bytes, const QString& unit) {
    const bool si = (unit.compare(QStringLiteral("si"), Qt::CaseInsensitive) == 0);
    const double base = si ? 1000.0 : 1024.0;
    static const char* kIec[] = {"B", "KiB", "MiB", "GiB", "TiB", "PiB"};
    static const char* kSi[] = {"B", "kB", "MB", "GB", "TB", "PB"};
    const char** names = si ? kSi : kIec;

    if (bytes < static_cast<uint64_t>(base)) {
        return QStringLiteral("%1 B").arg(bytes);
    }
    double v = static_cast<double>(bytes);
    int idx = 0;
    while (v >= base && idx < 5) {
        v /= base;
        ++idx;
    }
    return QStringLiteral("%1 %2").arg(QString::number(v, 'f', v >= 100.0 ? 0 : 1), QLatin1String(names[idx]));
}

QString format_date(int64_t timestamp_raw, const QString& mode) {
    if (timestamp_raw <= 0) return QStringLiteral("—");
    // Normalize seconds (legacy backends) vs milliseconds (Go/Rust/Python)
    const int64_t ms = (timestamp_raw < 1000000000000LL) ? (timestamp_raw * 1000LL) : timestamp_raw;
    const QDateTime dt = QDateTime::fromMSecsSinceEpoch(ms);
    if (!dt.isValid()) return QStringLiteral("—");

    if (mode == QStringLiteral("iso")) {
        return dt.toString(QStringLiteral("yyyy-MM-dd HH:mm"));
    }
    if (mode == QStringLiteral("dmy")) {
        return dt.toString(QStringLiteral("dd/MM/yyyy HH:mm"));
    }
    if (mode == QStringLiteral("dmy_short")) {
        return dt.toString(QStringLiteral("dd/MM/yy HH:mm"));
    }
    if (mode == QStringLiteral("mdy")) {
        return dt.toString(QStringLiteral("MM/dd/yyyy HH:mm"));
    }
    if (mode == QStringLiteral("mdy_short")) {
        return dt.toString(QStringLiteral("MM/dd/yy HH:mm"));
    }
    if (mode == QStringLiteral("locale")) {
        return QLocale().toString(dt, QLocale::ShortFormat);
    }

    // relative
    const qint64 secs = dt.secsTo(QDateTime::currentDateTime());
    if (secs < 0) return dt.toString(QStringLiteral("yyyy-MM-dd"));
    if (secs < 60) return QStringLiteral("just now");
    if (secs < 3600) return QStringLiteral("%1m ago").arg(secs / 60);
    if (secs < 86400) return QStringLiteral("%1h ago").arg(secs / 3600);
    if (secs < 86400 * 7) return QStringLiteral("%1d ago").arg(secs / 86400);
    return dt.toString(QStringLiteral("yyyy-MM-dd"));
}

QString format_type_label(bool is_dir, const QString& extension) {
    if (is_dir) return QStringLiteral("Folder");
    const QString e = extension.trimmed().toLower().remove(QLatin1Char('.'));
    if (e.isEmpty()) return QStringLiteral("File");
    static const QStringList kImg = {QStringLiteral("png"), QStringLiteral("jpg"), QStringLiteral("jpeg"), QStringLiteral("gif"), QStringLiteral("webp"), QStringLiteral("svg"), QStringLiteral("bmp"), QStringLiteral("ico"), QStringLiteral("avif")};
    static const QStringList kVid = {QStringLiteral("mp4"), QStringLiteral("mkv"), QStringLiteral("avi"), QStringLiteral("mov"), QStringLiteral("webm"), QStringLiteral("m4v")};
    static const QStringList kAud = {QStringLiteral("mp3"), QStringLiteral("wav"), QStringLiteral("ogg"), QStringLiteral("flac"), QStringLiteral("m4a"), QStringLiteral("opus")};
    static const QStringList kArc = {QStringLiteral("zip"), QStringLiteral("tar"), QStringLiteral("gz"), QStringLiteral("7z"), QStringLiteral("rar"), QStringLiteral("bz2"), QStringLiteral("xz")};
    static const QStringList kCode = {QStringLiteral("py"), QStringLiteral("rs"), QStringLiteral("c"), QStringLiteral("h"), QStringLiteral("cpp"), QStringLiteral("hpp"), QStringLiteral("ts"), QStringLiteral("tsx"), QStringLiteral("js"), QStringLiteral("jsx"), QStringLiteral("go"), QStringLiteral("json"), QStringLiteral("toml"), QStringLiteral("yaml"), QStringLiteral("yml"), QStringLiteral("sh"), QStringLiteral("sql"), QStringLiteral("css"), QStringLiteral("html"), QStringLiteral("goose")};
    static const QStringList kDoc = {QStringLiteral("doc"), QStringLiteral("docx"), QStringLiteral("odt"), QStringLiteral("rtf")};
    static const QStringList kSheet = {QStringLiteral("xls"), QStringLiteral("xlsx"), QStringLiteral("csv"), QStringLiteral("ods")};
    static const QStringList kPres = {QStringLiteral("ppt"), QStringLiteral("pptx"), QStringLiteral("odp")};
    if (kImg.contains(e)) return QStringLiteral("Image");
    if (kVid.contains(e)) return QStringLiteral("Video");
    if (kAud.contains(e)) return QStringLiteral("Audio");
    if (e == QStringLiteral("pdf")) return QStringLiteral("PDF document");
    if (e == QStringLiteral("txt") || e == QStringLiteral("log") || e == QStringLiteral("md")) return QStringLiteral("Text");
    if (kArc.contains(e)) return QStringLiteral("Archive");
    if (kCode.contains(e)) return QStringLiteral("Code");
    if (kDoc.contains(e)) return QStringLiteral("Document");
    if (kSheet.contains(e)) return QStringLiteral("Spreadsheet");
    if (kPres.contains(e)) return QStringLiteral("Presentation");
    return QStringLiteral("%1 file").arg(e.toUpper());
}

bool fuzzy_match(const QString& haystack, const QString& query) {
    const QString q = query.trimmed().toLower();
    if (q.isEmpty()) return true;
    const QString h = haystack.toLower();
    if (h.contains(q)) return true;
    int qi = 0;
    for (int hi = 0; hi < h.size() && qi < q.size(); ++hi) {
        if (h.at(hi) == q.at(qi)) ++qi;
    }
    return qi == q.size();
}

int fuzzy_score(const QString& haystack, const QString& query) {
    const QString q = query.trimmed().toLower();
    if (q.isEmpty()) return 1;
    const QString h = haystack.toLower();
    int score = 0;
    int qi = 0;
    int last_match = -2;
    for (int hi = 0; hi < h.size() && qi < q.size(); ++hi) {
        if (h.at(hi) == q.at(qi)) {
            score += 10;
            if (hi == last_match + 1) score += 15;
            if (hi == 0 || !haystack.at(hi - 1).isLetterOrNumber() ||
                (haystack.at(hi).isUpper() && haystack.at(hi - 1).isLower())) {
                score += 20;
            }
            if (last_match >= 0 && hi > last_match + 1) {
                score -= (hi - last_match - 1);
            }
            last_match = hi;
            ++qi;
        }
    }
    return (qi == q.size()) ? std::max(1, score) : 0;
}

QString first_grapheme_cluster(const QString& text) {
    const QString trimmed = text.trimmed();
    if (trimmed.isEmpty()) return {};
    const auto ucs4 = trimmed.toUcs4();
    if (ucs4.isEmpty()) return {};

    int end = 1;
    auto is_ri = [](char32_t c) { return c >= 0x1F1E6 && c <= 0x1F1FF; };
    auto is_mod = [](char32_t c) {
        return (c >= 0x1F3FB && c <= 0x1F3FF) || (c >= 0xFE00 && c <= 0xFE0F) ||
               c == 0x20E3 || (c >= 0xE0020 && c <= 0xE007F) ||
               (c >= 0x0300 && c <= 0x036F);
    };

    if (is_ri(ucs4[0]) && ucs4.size() > 1 && is_ri(ucs4[1])) {
        end = 2;
    }
    while (end < ucs4.size()) {
        if (is_mod(ucs4[end])) {
            ++end;
        } else if (ucs4[end] == 0x200D && end + 1 < ucs4.size()) {
            end += 2;
        } else {
            break;
        }
    }
    return QString::fromUcs4(ucs4.constData(), end);
}

QStringList extract_local_drop_paths(const QMimeData* mime) {
    QStringList out;
    if (!mime) return out;

    auto accept_path = [&out](const QString& p) {
        if (!p.startsWith(QLatin1Char('/')) || p.startsWith(QStringLiteral("//"))) return;
        for (const QChar c : p) {
            if (c.unicode() < 0x20) return;
        }
        if (!out.contains(p)) out.append(p);
    };

    if (mime->hasFormat(QStringLiteral("application/x-sucuri-paths"))) {
        const QString raw = QString::fromUtf8(mime->data(QStringLiteral("application/x-sucuri-paths")));
        for (const QString& line : raw.split(QLatin1Char('\n'), Qt::SkipEmptyParts)) {
            accept_path(line.trimmed());
        }
        if (!out.isEmpty()) return out;
    }
    if (mime->hasUrls()) {
        for (const QUrl& u : mime->urls()) {
            if (u.isLocalFile()) accept_path(u.toLocalFile());
        }
        if (!out.isEmpty()) return out;
    }
    if (mime->hasText()) {
        for (const QString& line : mime->text().split(QLatin1Char('\n'), Qt::SkipEmptyParts)) {
            const QString t = line.trimmed();
            if (t.startsWith(QStringLiteral("file://")) || t.startsWith(QStringLiteral("file:/"))) {
                const QUrl u(t);
                if (u.isLocalFile()) accept_path(u.toLocalFile());
            } else if (t.startsWith(QLatin1Char('/'))) {
                accept_path(t);
            }
        }
    }
    return out;
}

QMimeData* build_paths_mime_data(const QStringList& paths, bool cut) {
    auto* mime = new QMimeData();
    QList<QUrl> urls;
    QStringList uri_lines;
    QStringList gnome_lines;
    gnome_lines.append(cut ? QStringLiteral("cut") : QStringLiteral("copy"));
    for (const QString& p : paths) {
        const QUrl u = QUrl::fromLocalFile(p);
        urls.append(u);
        const QString encoded = QString::fromUtf8(u.toEncoded());
        uri_lines.append(encoded);
        gnome_lines.append(encoded);
    }
    mime->setUrls(urls);
    mime->setData(QStringLiteral("text/uri-list"), (uri_lines.join(QStringLiteral("\r\n")) + QStringLiteral("\r\n")).toUtf8());
    mime->setData(QStringLiteral("application/x-sucuri-paths"), paths.join(QLatin1Char('\n')).toUtf8());
    mime->setData(QStringLiteral("x-special/gnome-copied-files"), gnome_lines.join(QLatin1Char('\n')).toUtf8());
    mime->setText(paths.join(QLatin1Char('\n')));
    return mime;
}

QString build_server_uri(
    const QString& scheme,
    const QString& host,
    const QString& user,
    int port,
    const QString& path,
    QString* err_out
) {
    static const QRegularExpression kSchemeRe(QStringLiteral("^[a-zA-Z][a-zA-Z0-9+.-]*$"));
    const QString sc = scheme.trimmed().toLower();
    if (!kSchemeRe.match(sc).hasMatch()) {
        if (err_out) *err_out = QStringLiteral("Invalid protocol scheme.");
        return {};
    }
    const QString h = host.trimmed();
    if (h.isEmpty()) {
        if (err_out) *err_out = QStringLiteral("Host is required.");
        return {};
    }
    for (const QChar c : h) {
        if (c.unicode() <= 0x20 || c == QLatin1Char('/') || c == QLatin1Char('\\') ||
            c == QLatin1Char('@') || c == QLatin1Char('?') || c == QLatin1Char('#')) {
            if (err_out) *err_out = QStringLiteral("Invalid character in host.");
            return {};
        }
    }
    if (port < 0 || port > 65535) {
        if (err_out) *err_out = QStringLiteral("Port must be between 0 and 65535.");
        return {};
    }
    QString uri = sc + QStringLiteral("://");
    if (!user.trimmed().isEmpty()) {
        uri += QString::fromUtf8(QUrl::toPercentEncoding(user.trimmed()));
        uri += QLatin1Char('@');
    }
    uri += h;
    const bool is_default_port =
        (port == 0) ||
        ((sc == QStringLiteral("sftp") || sc == QStringLiteral("ssh")) && port == 22) ||
        (sc == QStringLiteral("ftp") && port == 21) ||
        (sc == QStringLiteral("ftps") && port == 990);
    if (!is_default_port) {
        uri += QStringLiteral(":%1").arg(port);
    }
    QString p = path.trimmed();
    if (p.isEmpty()) p = QStringLiteral("/");
    if (!p.startsWith(QLatin1Char('/'))) p.prepend(QLatin1Char('/'));
    uri += QString::fromUtf8(QUrl::toPercentEncoding(p, "/"));
    return uri;
}

} // namespace sucuri
