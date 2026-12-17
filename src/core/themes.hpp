#pragma once

#include "core/settings.hpp"

#include <QColor>
#include <QJsonObject>
#include <QPalette>
#include <QString>
#include <vector>

class QApplication;
class QWidget;

namespace sucuri {

struct ThemeTokens {
    QString bg_base = QStringLiteral("#11111b");
    QString bg_surface = QStringLiteral("#1e1e2e");
    QString bg_elevated = QStringLiteral("#313244");
    QString bg_hover = QStringLiteral("#2a2b3d");
    QString bg_selected = QStringLiteral("#45475a");
    QString border_subtle = QStringLiteral("#313244");
    QString border_strong = QStringLiteral("#6c7086");
    QString text_primary = QStringLiteral("#cdd6f4");
    QString text_secondary = QStringLiteral("#a6adc8");
    QString text_muted = QStringLiteral("#98a0c4");
    QString accent = QStringLiteral("#89b4fa");
    QString accent_fg = QStringLiteral("#11111b");
    QString success = QStringLiteral("#a6e3a1");
    QString warning = QStringLiteral("#f9e2af");
    QString danger = QStringLiteral("#f38ba8");
    QString radius_sm = QStringLiteral("4px");
    QString radius_md = QStringLiteral("8px");
    QString radius_lg = QStringLiteral("12px");

    static ThemeTokens from_json(const QJsonObject& obj);
    QJsonObject to_json() const;
};

struct ThemeDefinition {
    QString id;
    QString name;
    QString author = QStringLiteral("Built-in");
    QString scheme = QStringLiteral("dark"); // dark | light
    bool built_in = true;
    ThemeTokens tokens;

    static ThemeDefinition from_json(const QJsonObject& obj);
    QJsonObject to_json() const;
};

struct ThemeChoice {
    ThemeTokens tokens;
    QString scheme = QStringLiteral("dark");
    QString accent;
    QString theme_id;
    ThemeDefinition definition;
};

struct PaneAppearance {
    QString mode = QStringLiteral("inherit"); // inherit | accent | theme
    QString accent = QStringLiteral("#3b82f6");
    int surface_tint = 8; // 0..20
    QString theme_id;

    static PaneAppearance from_json(const QJsonObject& obj);
    QJsonObject to_json() const;
};

struct AccentSwatch {
    QString name;
    QString hex;
};

const std::vector<ThemeDefinition>& builtin_themes();
const std::vector<AccentSwatch>& pane_accent_swatches();

bool is_safe_color(const QString& val);
QString safe_color(const QString& val, const QString& fallback);
QString safe_font_family(const QString& family);
QString with_alpha(const QString& hex_or_color, double opacity);
QString blend_hex(const QString& base_hex, const QString& tint_hex, double ratio);
int radius_px(const QString& val, int fallback);

ThemeChoice resolve_theme(
    const Settings& settings,
    const std::vector<ThemeDefinition>& pool,
    bool system_prefers_dark = true
);

QPalette tokens_to_qpalette(const ThemeTokens& tokens);
QString combo_arrow_qss(const QString& color_hex);
QString tokens_to_stylesheet(
    const ThemeTokens& tokens,
    const QString& font_family,
    int font_size,
    double opacity,
    const QString& mono_font_family
);

QString pane_appearance_stylesheet(
    const QString& leaf_object_name,
    const PaneAppearance& appearance,
    const ThemeTokens& base_tokens,
    const std::vector<ThemeDefinition>& pool,
    QPalette* out_palette = nullptr
);

void ensure_bundled_fonts();
ThemeChoice apply_theme_to_app(
    QApplication* app,
    QWidget* main_window,
    const Settings& settings,
    const std::vector<ThemeDefinition>& extra_themes
);

} // namespace sucuri
