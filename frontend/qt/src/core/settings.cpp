#include "core/settings.hpp"

#include <QJsonArray>
#include <QSet>
#include <algorithm>
#include <cmath>

namespace sucuri {

namespace {

const QStringList kValidColumns = {
    QStringLiteral("size"),
    QStringLiteral("modified"),
    QStringLiteral("type"),
    QStringLiteral("created"),
    QStringLiteral("accessed"),
    QStringLiteral("owner"),
    QStringLiteral("group"),
    QStringLiteral("permissions")
};

QStringList to_string_list(const QJsonValue& v) {
    QStringList out;
    if (!v.isArray()) return out;
    for (const auto& item : v.toArray()) {
        if (item.isString()) out.append(item.toString());
    }
    return out;
}

QJsonArray from_string_list(const QStringList& list) {
    QJsonArray arr;
    for (const auto& s : list) arr.append(s);
    return arr;
}

QMap<QString, QString> to_string_map(const QJsonValue& v) {
    QMap<QString, QString> out;
    if (!v.isObject()) return out;
    const QJsonObject obj = v.toObject();
    for (auto it = obj.begin(); it != obj.end(); ++it) {
        if (it.value().isString()) {
            out.insert(it.key(), it.value().toString());
        }
    }
    return out;
}

QJsonObject from_string_map(const QMap<QString, QString>& map) {
    QJsonObject obj;
    for (auto it = map.begin(); it != map.end(); ++it) {
        obj.insert(it.key(), it.value());
    }
    return obj;
}

QString one_of(const QString& val, const QStringList& allowed, const QString& fallback) {
    return allowed.contains(val) ? val : fallback;
}

} // namespace

QString normalize_date_format(const QString& raw) {
    const QString s = raw.trimmed().toLower();
    if (s == QStringLiteral("relative") || s == QStringLiteral("iso") || s == QStringLiteral("locale") ||
        s == QStringLiteral("dmy") || s == QStringLiteral("dmy_short") ||
        s == QStringLiteral("mdy") || s == QStringLiteral("mdy_short")) {
        return s;
    }
    if (s == QStringLiteral("dd/mm/yyyy") || s == QStringLiteral("dd/mm/aaaa")) return QStringLiteral("dmy");
    if (s == QStringLiteral("dd/mm/yy") || s == QStringLiteral("dd/mm/aa")) return QStringLiteral("dmy_short");
    if (s == QStringLiteral("mm/dd/yyyy") || s == QStringLiteral("mm/dd/aaaa")) return QStringLiteral("mdy");
    if (s == QStringLiteral("mm/dd/yy") || s == QStringLiteral("mm/dd/aa")) return QStringLiteral("mdy_short");
    return QStringLiteral("relative");
}

QStringList sanitize_columns(const QStringList& cols) {
    QStringList out;
    for (const auto& c : cols) {
        if (kValidColumns.contains(c) && !out.contains(c)) {
            out.append(c);
        }
    }
    return out;
}

Settings Settings::defaults() {
    Settings s;
    s.normalize();
    return s;
}

Settings Settings::from_json(const QJsonObject& obj) {
    Settings s = Settings::defaults();
    if (obj.contains(QStringLiteral("version"))) s.version = obj.value(QStringLiteral("version")).toInt(1);
    if (obj.contains(QStringLiteral("language"))) s.language = obj.value(QStringLiteral("language")).toString(s.language);

    if (obj.value(QStringLiteral("appearance")).isObject()) {
        const QJsonObject a = obj.value(QStringLiteral("appearance")).toObject();
        s.appearance.color_scheme = a.value(QStringLiteral("colorScheme")).toString(s.appearance.color_scheme);
        QString tid = a.value(QStringLiteral("themeId")).toString();
        if (tid.trimmed().isEmpty()) {
            // Legacy migration: lightThemeId / darkThemeId
            const QString light = a.value(QStringLiteral("lightThemeId")).toString();
            const QString dark = a.value(QStringLiteral("darkThemeId")).toString();
            if (s.appearance.color_scheme == QStringLiteral("light") && !light.isEmpty()) tid = light;
            else if (!dark.isEmpty()) tid = dark;
            else if (!light.isEmpty()) tid = light;
        }
        if (!tid.trimmed().isEmpty()) s.appearance.theme_id = tid;
        s.appearance.accent_override = a.value(QStringLiteral("accentOverride")).toString(s.appearance.accent_override);
        s.appearance.density = a.value(QStringLiteral("density")).toString(s.appearance.density);
        s.appearance.font_family = a.value(QStringLiteral("fontFamily")).toString(s.appearance.font_family);
        s.appearance.mono_font_family = a.value(QStringLiteral("monoFontFamily")).toString(s.appearance.mono_font_family);
        s.appearance.font_size = a.value(QStringLiteral("fontSize")).toInt(s.appearance.font_size);
        s.appearance.window_opacity = a.value(QStringLiteral("windowOpacity")).toDouble(s.appearance.window_opacity);
        s.appearance.icon_pack = a.value(QStringLiteral("iconPack")).toString(s.appearance.icon_pack);
        if (a.contains(QStringLiteral("iconColors"))) s.appearance.icon_colors = to_string_map(a.value(QStringLiteral("iconColors")));
        s.appearance.typical_file_icons = a.value(QStringLiteral("typicalFileIcons")).toBool(s.appearance.typical_file_icons);
        s.appearance.row_scale = a.value(QStringLiteral("rowScale")).toDouble(s.appearance.row_scale);
        s.appearance.terminal_theme = a.value(QStringLiteral("terminalTheme")).toString(s.appearance.terminal_theme);
        s.appearance.show_thumbnails = a.value(QStringLiteral("showThumbnails")).toBool(s.appearance.show_thumbnails);
        s.appearance.reduce_motion = a.value(QStringLiteral("reduceMotion")).toBool(s.appearance.reduce_motion);
        s.appearance.app_icon = a.value(QStringLiteral("appIcon")).toString(s.appearance.app_icon);
        if (a.contains(QStringLiteral("iconOverrides"))) s.appearance.icon_overrides = to_string_map(a.value(QStringLiteral("iconOverrides")));
    }

    if (obj.value(QStringLiteral("layout")).isObject()) {
        const QJsonObject l = obj.value(QStringLiteral("layout")).toObject();
        s.layout.restore_session = l.value(QStringLiteral("restoreSession")).toBool(s.layout.restore_session);
        s.layout.show_sidebar = l.value(QStringLiteral("showSidebar")).toBool(s.layout.show_sidebar);
        s.layout.sidebar_position = l.value(QStringLiteral("sidebarPosition")).toString(s.layout.sidebar_position);
        s.layout.sidebar_width = l.value(QStringLiteral("sidebarWidth")).toInt(s.layout.sidebar_width);
        s.layout.show_status_bar = l.value(QStringLiteral("showStatusBar")).toBool(s.layout.show_status_bar);
        s.layout.desktop_shortcut = l.value(QStringLiteral("desktopShortcut")).toBool(s.layout.desktop_shortcut);
        s.layout.single_click_open = l.value(QStringLiteral("singleClickOpen")).toBool(s.layout.single_click_open);
        s.layout.default_view_mode = l.value(QStringLiteral("defaultViewMode")).toString(s.layout.default_view_mode);
        s.layout.show_folder_counts = l.value(QStringLiteral("showFolderCounts")).toBool(s.layout.show_folder_counts);
        s.layout.show_folder_sizes = l.value(QStringLiteral("showFolderSizes")).toBool(s.layout.show_folder_sizes);

        const QString raw_tm = l.value(QStringLiteral("toolbarMode")).toString(s.layout.toolbar_mode);
        if (raw_tm == QStringLiteral("ribbon-collapsed")) {
            s.layout.toolbar_mode = QStringLiteral("ribbon");
            s.layout.ribbon_collapsed = true;
        } else if (raw_tm == QStringLiteral("ribbon-pinned")) {
            s.layout.toolbar_mode = QStringLiteral("ribbon");
            s.layout.ribbon_collapsed = false;
        } else {
            s.layout.toolbar_mode = raw_tm;
            if (l.contains(QStringLiteral("ribbonCollapsed"))) {
                s.layout.ribbon_collapsed = l.value(QStringLiteral("ribbonCollapsed")).toBool(s.layout.ribbon_collapsed);
            }
        }
        s.layout.ribbon_density = l.value(QStringLiteral("ribbonDensity")).toString(s.layout.ribbon_density);
        s.layout.ctrl_wheel_zoom = l.value(QStringLiteral("ctrlWheelZoom")).toBool(s.layout.ctrl_wheel_zoom);
        s.layout.inherit_pane_color_on_split = l.value(QStringLiteral("inheritPaneColorOnSplit")).toBool(s.layout.inherit_pane_color_on_split);
        if (l.contains(QStringLiteral("collapsedSections"))) s.layout.collapsed_sections = to_string_list(l.value(QStringLiteral("collapsedSections")));
        if (l.contains(QStringLiteral("favorites"))) s.layout.favorites = to_string_list(l.value(QStringLiteral("favorites")));
        if (l.contains(QStringLiteral("favoriteLabels"))) s.layout.favorite_labels = to_string_map(l.value(QStringLiteral("favoriteLabels")));
        if (l.contains(QStringLiteral("bookmarkOrder"))) s.layout.bookmark_order = to_string_list(l.value(QStringLiteral("bookmarkOrder")));
        if (l.contains(QStringLiteral("listColumns"))) s.layout.list_columns = to_string_list(l.value(QStringLiteral("listColumns")));
        if (l.contains(QStringLiteral("gridCaptions"))) s.layout.grid_captions = to_string_list(l.value(QStringLiteral("gridCaptions")));
    }

    if (obj.value(QStringLiteral("performance")).isObject()) {
        const QJsonObject p = obj.value(QStringLiteral("performance")).toObject();
        s.performance.folder_size_mode = p.value(QStringLiteral("folderSizeMode")).toString(s.performance.folder_size_mode);
        s.performance.sizer_workers = p.value(QStringLiteral("sizerWorkers")).toInt(s.performance.sizer_workers);
        s.performance.sizer_depth = p.value(QStringLiteral("sizerDepth")).toInt(s.performance.sizer_depth);
        s.performance.thumbnail_cache_mb = p.value(QStringLiteral("thumbnailCacheMb")).toInt(s.performance.thumbnail_cache_mb);
        s.performance.transfer_limit_kbps = p.value(QStringLiteral("transferLimitKbps")).toInt(s.performance.transfer_limit_kbps);
        s.performance.search_index_enabled = p.value(QStringLiteral("searchIndexEnabled")).toBool(s.performance.search_index_enabled);
        if (p.contains(QStringLiteral("searchIndexRoots"))) s.performance.search_index_roots = to_string_list(p.value(QStringLiteral("searchIndexRoots")));
        if (p.contains(QStringLiteral("ignoreDirs"))) s.performance.ignore_dirs = to_string_list(p.value(QStringLiteral("ignoreDirs")));
    }

    if (obj.value(QStringLiteral("files")).isObject()) {
        const QJsonObject f = obj.value(QStringLiteral("files")).toObject();
        s.files.use_trash = f.value(QStringLiteral("useTrash")).toBool(s.files.use_trash);
        s.files.confirm_permanent_delete = f.value(QStringLiteral("confirmPermanentDelete")).toBool(s.files.confirm_permanent_delete);
        s.files.conflict_policy = f.value(QStringLiteral("conflictPolicy")).toString(s.files.conflict_policy);
        s.files.show_hidden = f.value(QStringLiteral("showHidden")).toBool(s.files.show_hidden);
        s.files.show_system_files = f.value(QStringLiteral("showSystemFiles")).toBool(s.files.show_system_files);
        s.files.size_unit = f.value(QStringLiteral("sizeUnit")).toString(s.files.size_unit);
        s.files.date_format = f.value(QStringLiteral("dateFormat")).toString(s.files.date_format);
        s.files.sort_folders_first = f.value(QStringLiteral("sortFoldersFirst")).toBool(s.files.sort_folders_first);
        s.files.default_compression_format = f.value(QStringLiteral("defaultCompressionFormat")).toString(s.files.default_compression_format);
        s.files.open_folder_on_dnd_hover = f.value(QStringLiteral("openFolderOnDndHover")).toBool(s.files.open_folder_on_dnd_hover);
        s.files.mouse_use_extra_buttons = f.value(QStringLiteral("mouseUseExtraButtons")).toBool(s.files.mouse_use_extra_buttons);
        s.files.mouse_back_button = f.value(QStringLiteral("mouseBackButton")).toInt(s.files.mouse_back_button);
        s.files.mouse_forward_button = f.value(QStringLiteral("mouseForwardButton")).toInt(s.files.mouse_forward_button);
    }

    if (obj.value(QStringLiteral("shortcuts")).isObject()) {
        const QJsonObject sc = obj.value(QStringLiteral("shortcuts")).toObject();
        s.shortcuts.profile = sc.value(QStringLiteral("profile")).toString(s.shortcuts.profile);
        if (sc.contains(QStringLiteral("customBindings"))) s.shortcuts.custom_bindings = to_string_map(sc.value(QStringLiteral("customBindings")));
        s.shortcuts.external_terminal = sc.value(QStringLiteral("externalTerminal")).toString(s.shortcuts.external_terminal);
        s.shortcuts.external_editor = sc.value(QStringLiteral("externalEditor")).toString(s.shortcuts.external_editor);
    }

    s.normalize();
    return s;
}

void Settings::normalize() {
    if (version < 1) version = 1;
    if (language.trimmed().isEmpty()) language = QStringLiteral("en-US");

    // Appearance
    if (appearance.theme_id.trimmed().isEmpty()) appearance.theme_id = QStringLiteral("catppuccin-mocha");
    appearance.color_scheme = one_of(appearance.color_scheme, {QStringLiteral("system"), QStringLiteral("light"), QStringLiteral("dark")}, QStringLiteral("system"));
    appearance.density = one_of(appearance.density, {QStringLiteral("compact"), QStringLiteral("comfortable"), QStringLiteral("spacious")}, QStringLiteral("comfortable"));
    if (appearance.font_family.trimmed().isEmpty()) appearance.font_family = QStringLiteral("Inter, system-ui, sans-serif");
    if (appearance.mono_font_family.trimmed().isEmpty()) appearance.mono_font_family = QStringLiteral("\"JetBrains Mono\", ui-monospace, monospace");
    appearance.font_size = std::clamp(appearance.font_size, 11, 22);
    if (!std::isfinite(appearance.window_opacity)) appearance.window_opacity = 1.0;
    appearance.window_opacity = std::clamp(appearance.window_opacity, 0.6, 1.0);
    if (appearance.icon_pack.trimmed().isEmpty()) appearance.icon_pack = QStringLiteral("auto");
    if (!std::isfinite(appearance.row_scale) || appearance.row_scale <= 0.0) appearance.row_scale = 1.0;
    appearance.row_scale = std::clamp(appearance.row_scale, 0.6, 2.5);
    if (appearance.terminal_theme == QStringLiteral("catppuccin")) appearance.terminal_theme = QStringLiteral("catppuccin-mocha");
    else if (appearance.terminal_theme == QStringLiteral("solarized")) appearance.terminal_theme = QStringLiteral("solarized-light");
    else if (appearance.terminal_theme.trimmed().isEmpty()) appearance.terminal_theme = QStringLiteral("auto");
    appearance.app_icon = one_of(appearance.app_icon, {QStringLiteral("auto"), QStringLiteral("light"), QStringLiteral("dark")}, QStringLiteral("auto"));

    // Layout
    layout.sidebar_position = one_of(layout.sidebar_position, {QStringLiteral("left"), QStringLiteral("right")}, QStringLiteral("left"));
    layout.sidebar_width = std::clamp(layout.sidebar_width, 144, 480);
    layout.default_view_mode = one_of(layout.default_view_mode,
        {QStringLiteral("list"), QStringLiteral("grid"), QStringLiteral("columns"), QStringLiteral("details"), QStringLiteral("tree")},
        QStringLiteral("list"));
    layout.toolbar_mode = one_of(layout.toolbar_mode, {QStringLiteral("minimal"), QStringLiteral("ribbon")}, QStringLiteral("ribbon"));
    layout.ribbon_density = one_of(layout.ribbon_density, {QStringLiteral("simplified"), QStringLiteral("classic")}, QStringLiteral("simplified"));
    layout.list_columns = sanitize_columns(layout.list_columns);
    if (layout.list_columns.isEmpty()) {
        layout.list_columns = {QStringLiteral("size"), QStringLiteral("modified"), QStringLiteral("type")};
    }
    layout.grid_captions = sanitize_columns(layout.grid_captions);
    while (layout.grid_captions.size() > 2) layout.grid_captions.removeLast();

    // Performance
    performance.folder_size_mode = one_of(performance.folder_size_mode,
        {QStringLiteral("always"), QStringLiteral("local_only"), QStringLiteral("on_demand")},
        QStringLiteral("local_only"));
    performance.sizer_workers = std::clamp(performance.sizer_workers, 1, 16);
    performance.sizer_depth = std::clamp(performance.sizer_depth, 0, 3);
    performance.thumbnail_cache_mb = std::clamp(performance.thumbnail_cache_mb, 64, 8192);
    performance.transfer_limit_kbps = std::clamp(performance.transfer_limit_kbps, 0, 10000000);
    QStringList clean_roots;
    for (const auto& r : performance.search_index_roots) {
        const QString t = r.trimmed();
        if (t.startsWith(QLatin1Char('/')) && !clean_roots.contains(t)) clean_roots.append(t);
    }
    performance.search_index_roots = clean_roots;

    // Files
    files.conflict_policy = one_of(files.conflict_policy,
        {QStringLiteral("ask"), QStringLiteral("overwrite"), QStringLiteral("skip"), QStringLiteral("keep_both")},
        QStringLiteral("ask"));
    files.size_unit = one_of(files.size_unit, {QStringLiteral("iec"), QStringLiteral("si")}, QStringLiteral("iec"));
    files.date_format = normalize_date_format(files.date_format);
    files.default_compression_format = one_of(files.default_compression_format,
        {QStringLiteral("zip"), QStringLiteral("tar.gz"), QStringLiteral("tar.xz"), QStringLiteral("7z"), QStringLiteral("encryptedZip")},
        QStringLiteral("zip"));
    if (files.mouse_back_button < 0 || files.mouse_back_button > 16) files.mouse_back_button = 3;
    if (files.mouse_forward_button < 0 || files.mouse_forward_button > 16) files.mouse_forward_button = 4;

    // Shortcuts
    if (shortcuts.profile.trimmed().isEmpty()) shortcuts.profile = QStringLiteral("default");
}

QJsonObject Settings::to_json() const {
    QJsonObject a;
    a.insert(QStringLiteral("themeId"), appearance.theme_id);
    a.insert(QStringLiteral("colorScheme"), appearance.color_scheme);
    a.insert(QStringLiteral("accentOverride"), appearance.accent_override);
    a.insert(QStringLiteral("density"), appearance.density);
    a.insert(QStringLiteral("fontFamily"), appearance.font_family);
    a.insert(QStringLiteral("monoFontFamily"), appearance.mono_font_family);
    a.insert(QStringLiteral("fontSize"), appearance.font_size);
    a.insert(QStringLiteral("windowOpacity"), appearance.window_opacity);
    a.insert(QStringLiteral("iconPack"), appearance.icon_pack);
    a.insert(QStringLiteral("iconColors"), from_string_map(appearance.icon_colors));
    a.insert(QStringLiteral("typicalFileIcons"), appearance.typical_file_icons);
    a.insert(QStringLiteral("rowScale"), appearance.row_scale);
    a.insert(QStringLiteral("terminalTheme"), appearance.terminal_theme);
    a.insert(QStringLiteral("showThumbnails"), appearance.show_thumbnails);
    a.insert(QStringLiteral("reduceMotion"), appearance.reduce_motion);
    a.insert(QStringLiteral("appIcon"), appearance.app_icon);
    a.insert(QStringLiteral("iconOverrides"), from_string_map(appearance.icon_overrides));

    QJsonObject l;
    l.insert(QStringLiteral("restoreSession"), layout.restore_session);
    l.insert(QStringLiteral("showSidebar"), layout.show_sidebar);
    l.insert(QStringLiteral("sidebarPosition"), layout.sidebar_position);
    l.insert(QStringLiteral("sidebarWidth"), layout.sidebar_width);
    l.insert(QStringLiteral("showStatusBar"), layout.show_status_bar);
    l.insert(QStringLiteral("desktopShortcut"), layout.desktop_shortcut);
    l.insert(QStringLiteral("singleClickOpen"), layout.single_click_open);
    l.insert(QStringLiteral("defaultViewMode"), layout.default_view_mode);
    l.insert(QStringLiteral("showFolderCounts"), layout.show_folder_counts);
    l.insert(QStringLiteral("showFolderSizes"), layout.show_folder_sizes);
    l.insert(QStringLiteral("toolbarMode"), layout.toolbar_mode);
    l.insert(QStringLiteral("ribbonCollapsed"), layout.ribbon_collapsed);
    l.insert(QStringLiteral("ribbonDensity"), layout.ribbon_density);
    l.insert(QStringLiteral("ctrlWheelZoom"), layout.ctrl_wheel_zoom);
    l.insert(QStringLiteral("inheritPaneColorOnSplit"), layout.inherit_pane_color_on_split);
    l.insert(QStringLiteral("collapsedSections"), from_string_list(layout.collapsed_sections));
    l.insert(QStringLiteral("favorites"), from_string_list(layout.favorites));
    l.insert(QStringLiteral("favoriteLabels"), from_string_map(layout.favorite_labels));
    l.insert(QStringLiteral("bookmarkOrder"), from_string_list(layout.bookmark_order));
    l.insert(QStringLiteral("listColumns"), from_string_list(layout.list_columns));
    l.insert(QStringLiteral("gridCaptions"), from_string_list(layout.grid_captions));

    QJsonObject p;
    p.insert(QStringLiteral("folderSizeMode"), performance.folder_size_mode);
    p.insert(QStringLiteral("sizerWorkers"), performance.sizer_workers);
    p.insert(QStringLiteral("sizerDepth"), performance.sizer_depth);
    p.insert(QStringLiteral("thumbnailCacheMb"), performance.thumbnail_cache_mb);
    p.insert(QStringLiteral("transferLimitKbps"), performance.transfer_limit_kbps);
    p.insert(QStringLiteral("searchIndexEnabled"), performance.search_index_enabled);
    p.insert(QStringLiteral("searchIndexRoots"), from_string_list(performance.search_index_roots));
    p.insert(QStringLiteral("ignoreDirs"), from_string_list(performance.ignore_dirs));

    QJsonObject f;
    f.insert(QStringLiteral("useTrash"), files.use_trash);
    f.insert(QStringLiteral("confirmPermanentDelete"), files.confirm_permanent_delete);
    f.insert(QStringLiteral("conflictPolicy"), files.conflict_policy);
    f.insert(QStringLiteral("showHidden"), files.show_hidden);
    f.insert(QStringLiteral("showSystemFiles"), files.show_system_files);
    f.insert(QStringLiteral("sizeUnit"), files.size_unit);
    f.insert(QStringLiteral("dateFormat"), files.date_format);
    f.insert(QStringLiteral("sortFoldersFirst"), files.sort_folders_first);
    f.insert(QStringLiteral("defaultCompressionFormat"), files.default_compression_format);
    f.insert(QStringLiteral("openFolderOnDndHover"), files.open_folder_on_dnd_hover);
    f.insert(QStringLiteral("mouseUseExtraButtons"), files.mouse_use_extra_buttons);
    f.insert(QStringLiteral("mouseBackButton"), files.mouse_back_button);
    f.insert(QStringLiteral("mouseForwardButton"), files.mouse_forward_button);

    QJsonObject sc;
    sc.insert(QStringLiteral("profile"), shortcuts.profile);
    sc.insert(QStringLiteral("customBindings"), from_string_map(shortcuts.custom_bindings));
    sc.insert(QStringLiteral("externalTerminal"), shortcuts.external_terminal);
    sc.insert(QStringLiteral("externalEditor"), shortcuts.external_editor);

    QJsonObject root;
    root.insert(QStringLiteral("version"), version);
    root.insert(QStringLiteral("language"), language);
    root.insert(QStringLiteral("appearance"), a);
    root.insert(QStringLiteral("layout"), l);
    root.insert(QStringLiteral("performance"), p);
    root.insert(QStringLiteral("files"), f);
    root.insert(QStringLiteral("shortcuts"), sc);
    return root;
}

bool Settings::is_bookmark_only_diff(const Settings& other) const {
    QJsonObject a = to_json();
    QJsonObject b = other.to_json();
    QJsonObject la = a.value(QStringLiteral("layout")).toObject();
    QJsonObject lb = b.value(QStringLiteral("layout")).toObject();
    for (const QString& k : {QStringLiteral("favorites"), QStringLiteral("favoriteLabels"), QStringLiteral("bookmarkOrder")}) {
        la.remove(k);
        lb.remove(k);
    }
    a.insert(QStringLiteral("layout"), la);
    b.insert(QStringLiteral("layout"), lb);
    return a == b;
}

} // namespace sucuri
