#pragma once

#include <QColor>
#include <QIcon>
#include <QMap>
#include <QPixmap>
#include <QString>
#include <QStringList>

namespace sucuri {

class IconRegistry {
public:
    static QPixmap svg_pixmap(const QString& name, int size = 16, const QColor& color = QColor());
    static QIcon svg_icon(const QString& name, int size = 16, const QColor& color = QColor());

    static QString kind_for_name(const QString& name, bool is_dir);
    static QString icon_name_for_kind(const QString& kind);
    static QString file_type_for_name(const QString& name);
    static QPixmap type_icon_pixmap(const QString& type, int size = 16);
    static QColor color_for_entry(
        const QString& name,
        bool is_dir,
        const QString& pack = QStringLiteral("auto"),
        const QMap<QString, QString>& custom_colors = {}
    );
    static QPixmap entry_pixmap(
        const QString& name,
        bool is_dir,
        int size,
        const QString& pack = QStringLiteral("auto"),
        const QMap<QString, QString>& custom_colors = {},
        const QString& icon_override = QString(),
        bool use_typical_icons = true
    );

    static QString command_icon_name(const QString& command_id, const QString& explicit_icon = QString());
    static QIcon build_app_icon(const QString& app_icon_pref, const QString& theme_scheme);
    static QStringList icon_pack_ids();
    static QStringList file_kinds();

    static void clear_cache();
};

} // namespace sucuri
