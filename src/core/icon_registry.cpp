#include "core/icon_registry.hpp"
#include "core/svg_renderer.hpp"
#include "generated/icons_data.hpp"

#include <QCoreApplication>
#include <QDir>
#include <QFile>
#include <QGuiApplication>
#include <QHash>
#include <QPalette>
#include <QRegularExpression>
#include <algorithm>
#include <list>

namespace sucuri {

namespace {

constexpr size_t kCacheCap = 512;

struct LruCache {
    std::list<QString> order;
    QHash<QString, std::pair<QPixmap, std::list<QString>::iterator>> map;

    bool find(const QString& key, QPixmap* out) {
        auto it = map.find(key);
        if (it == map.end()) return false;
        order.splice(order.begin(), order, it.value().second);
        *out = it.value().first;
        return true;
    }
    void insert(const QString& key, const QPixmap& pix) {
        auto it = map.find(key);
        if (it != map.end()) {
            it.value().first = pix;
            order.splice(order.begin(), order, it.value().second);
            return;
        }
        if (order.size() >= kCacheCap) {
            const QString oldest = order.back();
            order.pop_back();
            map.remove(oldest);
        }
        order.push_front(key);
        map.insert(key, {pix, order.begin()});
    }
    void clear() {
        order.clear();
        map.clear();
    }
};

LruCache& icon_cache() {
    static LruCache cache;
    return cache;
}

template <size_t N>
std::string_view find_svg(const std::array<gen::SvgEntry, N>& arr, std::string_view key) {
    auto it = std::lower_bound(arr.begin(), arr.end(), key,
        [](const gen::SvgEntry& e, std::string_view k) { return e.name < k; });
    return (it != arr.end() && it->name == key) ? it->body : std::string_view{};
}

template <size_t N>
std::string_view find_pair(const std::array<gen::PairEntry, N>& arr, std::string_view key) {
    auto it = std::lower_bound(arr.begin(), arr.end(), key,
        [](const gen::PairEntry& e, std::string_view k) { return e.key < k; });
    return (it != arr.end() && it->key == key) ? it->value : std::string_view{};
}

QColor default_text_color() {
    if (qApp) {
        const QColor c = QGuiApplication::palette().color(QPalette::WindowText);
        if (c.isValid()) return c;
    }
    return QColor(QStringLiteral("#cdd6f4"));
}

QColor default_muted_color() {
    if (qApp) {
        const QColor c = QGuiApplication::palette().color(QPalette::PlaceholderText);
        if (c.isValid()) return c;
    }
    return QColor(QStringLiteral("#98a0c4"));
}

QColor resolve_tw_token(std::string_view tok) {
    if (tok == "fg-muted") return default_muted_color();
    if (tok == "fg-secondary") return default_text_color();
    const std::string_view hx = find_pair(gen::kTwHex, tok);
    if (!hx.empty()) return QColor(QString::fromLatin1(hx.data(), static_cast<int>(hx.size())));
    return default_muted_color();
}

QString extension_from_name(const QString& name) {
    const int dot = name.lastIndexOf(QLatin1Char('.'));
    if (dot <= 0 || dot >= name.size() - 1) return {};
    return name.mid(dot + 1).toLower();
}

QColor extension_hue_color(const QString& name) {
    const QString ext = extension_from_name(name);
    if (ext.isEmpty()) return {};
    const QByteArray ext_b = ext.toUtf8();
    const std::string_view tok = find_pair(gen::kExtHues, std::string_view(ext_b.constData(), static_cast<size_t>(ext_b.size())));
    if (tok.empty() || tok == "fg-muted" || tok == "fg-secondary") return {};
    return resolve_tw_token(tok);
}

} // namespace

QPixmap IconRegistry::svg_pixmap(const QString& name, int size, const QColor& color) {
    const QColor resolved = color.isValid() ? color : default_text_color();
    const QString key = QStringLiteral("%1|%2|%3").arg(name).arg(size).arg(resolved.name(QColor::HexArgb));
    QPixmap cached;
    if (icon_cache().find(key, &cached)) return cached;

    const QByteArray utf8 = name.toUtf8();
    const std::string_view sv(utf8.constData(), static_cast<size_t>(utf8.size()));

    QPixmap pix;
    const std::string_view g256 = find_svg(gen::kGlyph256Paths, sv);
    if (!g256.empty()) {
        pix = render_svg_fragment(g256, 256.0, resolved, size, 0.0, true);
    } else {
        std::string_view body = find_svg(gen::kIconPaths, sv);
        if (body.empty()) body = find_svg(gen::kIconPaths, "file");
        pix = render_svg_fragment(body, 24.0, resolved, size, 2.0, false);
    }
    icon_cache().insert(key, pix);
    return pix;
}

QIcon IconRegistry::svg_icon(const QString& name, int size, const QColor& color) {
    return QIcon(svg_pixmap(name, size, color));
}

QString IconRegistry::kind_for_name(const QString& name, bool is_dir) {
    if (is_dir) return QStringLiteral("folder");
    const int dot = name.lastIndexOf(QLatin1Char('.'));
    if (dot <= 0 || dot == name.size() - 1) return QStringLiteral("file");
    const QString ext = name.mid(dot + 1).toLower();

    static const QStringList kImg = {QStringLiteral("png"), QStringLiteral("jpg"), QStringLiteral("jpeg"), QStringLiteral("gif"), QStringLiteral("webp"), QStringLiteral("svg"), QStringLiteral("bmp"), QStringLiteral("ico"), QStringLiteral("avif"), QStringLiteral("tif"), QStringLiteral("tiff"), QStringLiteral("heic"), QStringLiteral("heif"), QStringLiteral("jxl"), QStringLiteral("psd")};
    static const QStringList kVid = {QStringLiteral("mp4"), QStringLiteral("mkv"), QStringLiteral("avi"), QStringLiteral("mov"), QStringLiteral("webm"), QStringLiteral("m4v"), QStringLiteral("flv"), QStringLiteral("wmv"), QStringLiteral("mpg"), QStringLiteral("mpeg"), QStringLiteral("ogv"), QStringLiteral("3gp")};
    static const QStringList kAud = {QStringLiteral("mp3"), QStringLiteral("wav"), QStringLiteral("ogg"), QStringLiteral("flac"), QStringLiteral("m4a"), QStringLiteral("aac"), QStringLiteral("opus"), QStringLiteral("wma"), QStringLiteral("aiff"), QStringLiteral("midi")};
    static const QStringList kCode = {QStringLiteral("ts"), QStringLiteral("tsx"), QStringLiteral("js"), QStringLiteral("jsx"), QStringLiteral("go"), QStringLiteral("rs"), QStringLiteral("py"), QStringLiteral("json"), QStringLiteral("css"), QStringLiteral("html"), QStringLiteral("htm"), QStringLiteral("md"), QStringLiteral("markdown"), QStringLiteral("toml"), QStringLiteral("yaml"), QStringLiteral("yml"), QStringLiteral("sh"), QStringLiteral("sql"), QStringLiteral("c"), QStringLiteral("h"), QStringLiteral("cpp"), QStringLiteral("hpp"), QStringLiteral("java"), QStringLiteral("kt"), QStringLiteral("cs"), QStringLiteral("php"), QStringLiteral("rb"), QStringLiteral("swift"), QStringLiteral("lua"), QStringLiteral("vue"), QStringLiteral("svelte"), QStringLiteral("dart"), QStringLiteral("xml"), QStringLiteral("ini"), QStringLiteral("cfg"), QStringLiteral("conf"), QStringLiteral("env"), QStringLiteral("goose")};
    static const QStringList kArc = {QStringLiteral("zip"), QStringLiteral("tar"), QStringLiteral("gz"), QStringLiteral("7z"), QStringLiteral("rar"), QStringLiteral("bz2"), QStringLiteral("xz"), QStringLiteral("zst"), QStringLiteral("tgz"), QStringLiteral("txz"), QStringLiteral("tbz2"), QStringLiteral("jar")};
    static const QStringList kDoc = {QStringLiteral("doc"), QStringLiteral("docx"), QStringLiteral("docm"), QStringLiteral("dotx"), QStringLiteral("odt"), QStringLiteral("rtf")};
    static const QStringList kSheet = {QStringLiteral("xls"), QStringLiteral("xlsx"), QStringLiteral("xlsm"), QStringLiteral("csv"), QStringLiteral("tsv"), QStringLiteral("ods")};
    static const QStringList kExec = {QStringLiteral("exe"), QStringLiteral("bin"), QStringLiteral("app"), QStringLiteral("appimage"), QStringLiteral("msi"), QStringLiteral("deb"), QStringLiteral("rpm"), QStringLiteral("apk"), QStringLiteral("dmg"), QStringLiteral("run")};
    static const QStringList kText = {QStringLiteral("txt"), QStringLiteral("log"), QStringLiteral("text"), QStringLiteral("nfo"), QStringLiteral("asc")};

    if (kImg.contains(ext)) return QStringLiteral("image");
    if (kVid.contains(ext)) return QStringLiteral("video");
    if (kAud.contains(ext)) return QStringLiteral("audio");
    if (kCode.contains(ext)) return QStringLiteral("code");
    if (kArc.contains(ext)) return QStringLiteral("archive");
    if (ext == QStringLiteral("pdf")) return QStringLiteral("pdf");
    if (kDoc.contains(ext)) return QStringLiteral("doc");
    if (kSheet.contains(ext)) return QStringLiteral("sheet");
    if (kExec.contains(ext)) return QStringLiteral("exec");
    if (kText.contains(ext)) return QStringLiteral("text");
    return QStringLiteral("file");
}

QString IconRegistry::icon_name_for_kind(const QString& kind) {
    const QByteArray k = kind.toUtf8();
    const std::string_view sv(k.constData(), static_cast<size_t>(k.size()));
    for (const auto& kd : gen::kKindDefaults) {
        if (kd.kind == sv) return QString::fromLatin1(kd.icon.data(), static_cast<int>(kd.icon.size()));
    }
    return QStringLiteral("file");
}

QString IconRegistry::file_type_for_name(const QString& name) {
    const QString ext = extension_from_name(name);
    if (ext.isEmpty()) return QStringLiteral("generic");
    static const QHash<QString, QString> kTypes = []() {
        QHash<QString, QString> m;
        const auto add = [&m](const char* key, const char* exts) {
            const QString type = QString::fromLatin1(key);
            const QStringList list = QString::fromLatin1(exts).split(QLatin1Char(' '), Qt::SkipEmptyParts);
            for (const QString& e : list) m.insert(e, type);
        };
        add("pdf", "pdf");
        add("word", "doc docx docm dot dotx odt rtf pages");
        add("excel", "xls xlsx xlsm xlt xltx csv tsv ods numbers");
        add("powerpoint", "ppt pptx pptm pps ppsx pot potx odp key");
        add("archive", "zip rar 7z tar gz bz2 xz zst tgz txz tbz2 lz lzma cab jar encryptedzip");
        add("image", "png jpg jpeg gif webp svg bmp ico avif tif tiff heic heif jxl psd raw cr2 nef dng eps xcf");
        add("video", "mp4 mkv avi mov webm m4v flv wmv mpg mpeg 3gp ogv m2ts vob");
        add("audio", "mp3 wav ogg flac m4a aac opus wma aiff aif mid midi oga mka");
        add("code", "ts tsx js jsx mjs cjs go rs py json css scss less html htm h c hpp cc cxx hh java kt kts cs php rb swift m mm sh bash zsh fish ps1 bat cmd lua r dart scala ex exs erl hs ml clj vue svelte astro sql xml yaml yml toml ini cfg conf env mk cmake gradle proto graphql gql goose pl pm");
        add("markdown", "md markdown mdx rst");
        add("text", "txt log text nfo asc readme license");
        add("exec", "exe msi bin app appimage deb rpm apk dmg run out elf com");
        add("font", "ttf otf woff woff2 eot fon fnt");
        add("disc", "iso img vhd vmdk qcow2 toast");
        add("database", "db sqlite sqlite3 sqlitedb mdb accdb parquet");
        return m;
    }();
    return kTypes.value(ext, QStringLiteral("generic"));
}

QPixmap IconRegistry::type_icon_pixmap(const QString& type, int size) {
    const QString key = QStringLiteral("ftype|%1|%2").arg(type).arg(size);
    QPixmap cached;
    if (icon_cache().find(key, &cached)) return cached;

    const QByteArray utf8 = type.toUtf8();
    const std::string_view sv(utf8.constData(), static_cast<size_t>(utf8.size()));
    std::string_view body = find_svg(gen::kFileTypeIcons, sv);
    if (body.empty()) body = find_svg(gen::kFileTypeIcons, "generic");
    QPixmap pix = render_multicolor_svg_fragment(body, 24.0, size);
    icon_cache().insert(key, pix);
    return pix;
}

QColor IconRegistry::color_for_entry(
    const QString& name,
    bool is_dir,
    const QString& pack,
    const QMap<QString, QString>& custom_colors
) {
    const QString kind = kind_for_name(name, is_dir);
    if (pack == QStringLiteral("mono")) {
        return default_muted_color();
    }
    if (pack == QStringLiteral("custom")) {
        const QString hex = custom_colors.value(kind);
        static const QRegularExpression kHex6(QStringLiteral("^#[0-9a-fA-F]{6}$"));
        if (kHex6.match(hex).hasMatch()) return QColor(hex);
    }
    if ((pack == QStringLiteral("auto") || pack == QStringLiteral("material")) && !is_dir) {
        const QColor ext_col = extension_hue_color(name);
        if (ext_col.isValid()) return ext_col;
    }
    if (pack != QStringLiteral("auto") && pack != QStringLiteral("material") && pack != QStringLiteral("custom")) {
        const QByteArray pb = pack.toUtf8();
        const QByteArray kb = kind.toUtf8();
        const std::string_view psv(pb.constData(), static_cast<size_t>(pb.size()));
        const std::string_view ksv(kb.constData(), static_cast<size_t>(kb.size()));
        for (const auto& pe : gen::kPackKinds) {
            if (pe.pack == psv && pe.kind == ksv) {
                return resolve_tw_token(pe.token);
            }
        }
    }
    const QByteArray kb = kind.toUtf8();
    const std::string_view ksv(kb.constData(), static_cast<size_t>(kb.size()));
    for (const auto& kd : gen::kKindDefaults) {
        if (kd.kind == ksv) return QColor(QString::fromLatin1(kd.hex.data(), static_cast<int>(kd.hex.size())));
    }
    return default_muted_color();
}

QPixmap IconRegistry::entry_pixmap(
    const QString& name,
    bool is_dir,
    int size,
    const QString& pack,
    const QMap<QString, QString>& custom_colors,
    const QString& icon_override,
    bool use_typical_icons
) {
    const QColor col = color_for_entry(name, is_dir, pack, custom_colors);
    if (!icon_override.isEmpty()) {
        return svg_pixmap(icon_override, size, col);
    }
    if (!is_dir && use_typical_icons) {
        return type_icon_pixmap(file_type_for_name(name), size);
    }
    return svg_pixmap(icon_name_for_kind(kind_for_name(name, is_dir)), size, col);
}

QString IconRegistry::command_icon_name(const QString& command_id, const QString& explicit_icon) {
    if (!explicit_icon.isEmpty()) {
        const QByteArray b = explicit_icon.toUtf8();
        if (!find_svg(gen::kIconPaths, std::string_view(b.constData(), static_cast<size_t>(b.size()))).empty()) {
            return explicit_icon;
        }
    }
    const QByteArray idb = command_id.toUtf8();
    const std::string_view mapped = find_pair(gen::kCommandIcons, std::string_view(idb.constData(), static_cast<size_t>(idb.size())));
    if (!mapped.empty()) return QString::fromLatin1(mapped.data(), static_cast<int>(mapped.size()));

    const QString lower = command_id.toLower();
    for (const auto& fb : gen::kCommandFallbacks) {
        if (lower.contains(QString::fromLatin1(fb.key.data(), static_cast<int>(fb.key.size())))) {
            return QString::fromLatin1(fb.value.data(), static_cast<int>(fb.value.size()));
        }
    }
    return QStringLiteral("command");
}

QIcon IconRegistry::build_app_icon(const QString& app_icon_pref, const QString& theme_scheme) {
    const QString variant = (app_icon_pref == QStringLiteral("light") || app_icon_pref == QStringLiteral("dark"))
        ? app_icon_pref
        : (theme_scheme == QStringLiteral("light") ? QStringLiteral("light") : QStringLiteral("dark"));

    const QString fname = QStringLiteral("sucuri_%1.svg").arg(variant);
    QStringList dirs;
    const QString env_assets = qEnvironmentVariable("SUCURI_ASSETS_DIR");
    if (!env_assets.isEmpty()) dirs.append(env_assets);
    dirs += {
        QDir::currentPath() + QStringLiteral("/assets"),
        QCoreApplication::applicationDirPath() + QStringLiteral("/../../assets"),
        QCoreApplication::applicationDirPath() + QStringLiteral("/../assets"),
    };
    for (const QString& d : dirs) {
        const QString full = d + QLatin1Char('/') + fname;
        if (QFile::exists(full)) {
            QIcon icon(full);
            if (!icon.isNull()) return icon;
        }
    }
    // High-contrast fallback vector folder emblem across 7 sizes
    QIcon icon;
    QColor col = (variant == QStringLiteral("light")) ? QColor(QStringLiteral("#1e66f5")) : QColor(QStringLiteral("#89b4fa"));
    if (qApp) {
        const QColor link = QGuiApplication::palette().color(QPalette::Link);
        if (link.isValid()) col = link;
    }
    for (int sz : {16, 24, 32, 48, 64, 128, 256}) {
        icon.addPixmap(svg_pixmap(QStringLiteral("folder"), sz, col));
    }
    return icon;
}

QStringList IconRegistry::icon_pack_ids() {
    return {
        QStringLiteral("auto"), QStringLiteral("material"), QStringLiteral("mono"),
        QStringLiteral("neon"), QStringLiteral("candy"), QStringLiteral("ocean"),
        QStringLiteral("forest"), QStringLiteral("ember"), QStringLiteral("grape"),
        QStringLiteral("crimson"), QStringLiteral("dusk"), QStringLiteral("custom")
    };
}

QStringList IconRegistry::file_kinds() {
    return {
        QStringLiteral("folder"), QStringLiteral("image"), QStringLiteral("video"),
        QStringLiteral("audio"), QStringLiteral("code"), QStringLiteral("text"),
        QStringLiteral("archive"), QStringLiteral("pdf"), QStringLiteral("doc"),
        QStringLiteral("sheet"), QStringLiteral("exec"), QStringLiteral("file")
    };
}

void IconRegistry::clear_cache() {
    icon_cache().clear();
}

} // namespace sucuri
