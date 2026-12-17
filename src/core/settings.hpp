#pragma once

#include <QJsonObject>
#include <QMap>
#include <QString>
#include <QStringList>
#include <cstdint>

namespace sucuri {

struct AppearanceSettings {
    QString theme_id = QStringLiteral("catppuccin-mocha");
    QString color_scheme = QStringLiteral("system"); // system | light | dark
    QString accent_override;
    QString density = QStringLiteral("comfortable"); // compact | comfortable | spacious
    QString font_family = QStringLiteral("Inter, system-ui, sans-serif");
    QString mono_font_family = QStringLiteral("\"JetBrains Mono\", ui-monospace, monospace");
    int font_size = 13;
    double window_opacity = 1.0;
    QString icon_pack = QStringLiteral("auto");
    QMap<QString, QString> icon_colors;
    bool typical_file_icons = true;
    double row_scale = 1.0;
    QString terminal_theme = QStringLiteral("auto");
    bool show_thumbnails = true;
    bool reduce_motion = false;
    QString app_icon = QStringLiteral("auto"); // auto | light | dark
    QMap<QString, QString> icon_overrides;
};

struct LayoutSettings {
    bool restore_session = true;
    bool show_sidebar = true;
    QString sidebar_position = QStringLiteral("left"); // left | right
    int sidebar_width = 208;
    bool show_status_bar = true; // legacy round-trip only
    bool desktop_shortcut = false;
    bool single_click_open = false;
    QString default_view_mode = QStringLiteral("list"); // list | grid | columns | details | tree
    bool show_folder_counts = true;
    bool show_folder_sizes = true;
    QString toolbar_mode = QStringLiteral("ribbon"); // minimal | ribbon
    bool ribbon_collapsed = true;
    QString ribbon_density = QStringLiteral("simplified"); // simplified | classic
    bool ctrl_wheel_zoom = true;
    bool inherit_pane_color_on_split = false;
    QStringList collapsed_sections;
    QStringList favorites;
    QMap<QString, QString> favorite_labels;
    QStringList bookmark_order;
    QStringList list_columns = {QStringLiteral("size"), QStringLiteral("modified"), QStringLiteral("type")};
    QStringList grid_captions;
};

struct PerformanceSettings {
    QString folder_size_mode = QStringLiteral("local_only"); // always | local_only | on_demand
    int sizer_workers = 4;
    int sizer_depth = 0; // 0..3
    int thumbnail_cache_mb = 512;
    int transfer_limit_kbps = 0;
    bool search_index_enabled = true;
    QStringList search_index_roots;
    QStringList ignore_dirs = {QStringLiteral(".git"), QStringLiteral("node_modules"), QStringLiteral("$RECYCLE.BIN")};
};

struct FileSettings {
    bool use_trash = true;
    bool confirm_permanent_delete = true;
    QString conflict_policy = QStringLiteral("ask"); // ask | overwrite | skip | keep_both
    bool show_hidden = false;
    bool show_system_files = false;
    QString size_unit = QStringLiteral("iec"); // iec | si
    QString date_format = QStringLiteral("relative");
    bool sort_folders_first = true;
    QString default_compression_format = QStringLiteral("zip");
    bool open_folder_on_dnd_hover = true;
    bool mouse_use_extra_buttons = true;
    int mouse_back_button = 3;
    int mouse_forward_button = 4;
};

struct ShortcutSettings {
    QString profile = QStringLiteral("default"); // default | finder | vim
    QMap<QString, QString> custom_bindings;
    QString external_terminal;
    QString external_editor;
};

struct Settings {
    int version = 1;
    QString language = QStringLiteral("en-US");
    AppearanceSettings appearance;
    LayoutSettings layout;
    PerformanceSettings performance;
    FileSettings files;
    ShortcutSettings shortcuts;

    static Settings defaults();
    static Settings from_json(const QJsonObject& obj);
    QJsonObject to_json() const;
    void normalize();
    bool is_bookmark_only_diff(const Settings& other) const;
};

QString normalize_date_format(const QString& raw);
QStringList sanitize_columns(const QStringList& cols);

} // namespace sucuri
