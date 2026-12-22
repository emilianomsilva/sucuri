#include "core/themes.hpp"
#include "core/icon_registry.hpp"
#include "generated/themes_data.hpp"

#include <QApplication>
#include <QCoreApplication>
#include <QDir>
#include <QFont>
#include <QFile>
#include <QFontDatabase>
#include <QJsonArray>
#include <QJsonDocument>
#include <QRegularExpression>
#include <QStyleHints>
#include <QWidget>
#include <algorithm>
#include <cmath>

namespace sucuri {

namespace {

ThemeDefinition make_builtin(
    const char* id, const char* name, const char* scheme,
    const char* base, const char* surface, const char* elevated,
    const char* hover, const char* selected,
    const char* subtle, const char* strong,
    const char* tp, const char* ts, const char* tm,
    const char* acc, const char* acc_fg,
    const char* ok, const char* warn, const char* err
) {
    ThemeDefinition d;
    d.id = QString::fromLatin1(id);
    d.name = QString::fromLatin1(name);
    d.author = QStringLiteral("Built-in");
    d.scheme = QString::fromLatin1(scheme);
    d.built_in = true;
    d.tokens.bg_base = QString::fromLatin1(base);
    d.tokens.bg_surface = QString::fromLatin1(surface);
    d.tokens.bg_elevated = QString::fromLatin1(elevated);
    d.tokens.bg_hover = QString::fromLatin1(hover);
    d.tokens.bg_selected = QString::fromLatin1(selected);
    d.tokens.border_subtle = QString::fromLatin1(subtle);
    d.tokens.border_strong = QString::fromLatin1(strong);
    d.tokens.text_primary = QString::fromLatin1(tp);
    d.tokens.text_secondary = QString::fromLatin1(ts);
    d.tokens.text_muted = QString::fromLatin1(tm);
    d.tokens.accent = QString::fromLatin1(acc);
    d.tokens.accent_fg = QString::fromLatin1(acc_fg);
    d.tokens.success = QString::fromLatin1(ok);
    d.tokens.warning = QString::fromLatin1(warn);
    d.tokens.danger = QString::fromLatin1(err);
    return d;
}

} // namespace

const std::vector<ThemeDefinition>& builtin_themes() {
    // Canonical source: tools/data/builtin_themes.json,
    // embedded at generation time by tools/gen_assets.py into
    // generated/themes_data.hpp. Never hardcode palettes here again.
    static const std::vector<ThemeDefinition> kThemes = [] {
        std::vector<ThemeDefinition> themes;
        const QJsonDocument doc = QJsonDocument::fromJson(QByteArray::fromRawData(
            gen::kBuiltinThemesJson, static_cast<qsizetype>(sizeof(gen::kBuiltinThemesJson) - 1)));
        for (const QJsonValue& v : doc.array()) {
            if (v.isObject()) themes.push_back(ThemeDefinition::from_json(v.toObject()));
        }
        if (themes.empty()) {
            themes.push_back(make_builtin("catppuccin-mocha", "Catppuccin Mocha", "dark",
                "#11111b", "#1e1e2e", "#313244", "#2a2b3d", "#45475a",
                "#313244", "#6c7086", "#cdd6f4", "#a6adc8", "#98a0c4",
                "#89b4fa", "#11111b", "#a6e3a1", "#f9e2af", "#f38ba8"));
        }
        return themes;
    }();
    return kThemes;
}

const std::vector<AccentSwatch>& pane_accent_swatches() {
    static const std::vector<AccentSwatch> kSwatches = {
        {QStringLiteral("Blue"), QStringLiteral("#3b82f6")},
        {QStringLiteral("Indigo"), QStringLiteral("#6366f1")},
        {QStringLiteral("Violet"), QStringLiteral("#8b5cf6")},
        {QStringLiteral("Purple"), QStringLiteral("#a855f7")},
        {QStringLiteral("Fuchsia"), QStringLiteral("#d946ef")},
        {QStringLiteral("Pink"), QStringLiteral("#ec4899")},
        {QStringLiteral("Rose"), QStringLiteral("#f43f5e")},
        {QStringLiteral("Red"), QStringLiteral("#ef4444")},
        {QStringLiteral("Orange"), QStringLiteral("#f97316")},
        {QStringLiteral("Amber"), QStringLiteral("#f59e0b")},
        {QStringLiteral("Yellow"), QStringLiteral("#eab308")},
        {QStringLiteral("Lime"), QStringLiteral("#84cc16")},
        {QStringLiteral("Green"), QStringLiteral("#22c55e")},
        {QStringLiteral("Emerald"), QStringLiteral("#10b981")},
        {QStringLiteral("Teal"), QStringLiteral("#14b8a6")},
        {QStringLiteral("Cyan"), QStringLiteral("#06b6d4")},
        {QStringLiteral("Sky"), QStringLiteral("#0ea5e9")},
        {QStringLiteral("Chocolate"), QStringLiteral("#b45309")},
        {QStringLiteral("Olive"), QStringLiteral("#65a30d")},
        {QStringLiteral("Navy"), QStringLiteral("#1e40af")},
        {QStringLiteral("Burgundy"), QStringLiteral("#be123c")},
    };
    return kSwatches;
}

ThemeTokens ThemeTokens::from_json(const QJsonObject& obj) {
    ThemeTokens t;
    auto g = [&](const char* k, QString& dst) {
        const QString v = obj.value(QLatin1String(k)).toString();
        if (!v.trimmed().isEmpty()) dst = v.trimmed();
    };
    g("bgBase", t.bg_base);
    g("bgSurface", t.bg_surface);
    g("bgElevated", t.bg_elevated);
    g("bgHover", t.bg_hover);
    g("bgSelected", t.bg_selected);
    g("borderSubtle", t.border_subtle);
    g("borderStrong", t.border_strong);
    g("textPrimary", t.text_primary);
    g("textSecondary", t.text_secondary);
    g("textMuted", t.text_muted);
    g("accent", t.accent);
    g("accentFg", t.accent_fg);
    g("success", t.success);
    g("warning", t.warning);
    g("danger", t.danger);
    g("radiusSm", t.radius_sm);
    g("radiusMd", t.radius_md);
    g("radiusLg", t.radius_lg);
    return t;
}

QJsonObject ThemeTokens::to_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("bgBase"), bg_base);
    o.insert(QStringLiteral("bgSurface"), bg_surface);
    o.insert(QStringLiteral("bgElevated"), bg_elevated);
    o.insert(QStringLiteral("bgHover"), bg_hover);
    o.insert(QStringLiteral("bgSelected"), bg_selected);
    o.insert(QStringLiteral("borderSubtle"), border_subtle);
    o.insert(QStringLiteral("borderStrong"), border_strong);
    o.insert(QStringLiteral("textPrimary"), text_primary);
    o.insert(QStringLiteral("textSecondary"), text_secondary);
    o.insert(QStringLiteral("textMuted"), text_muted);
    o.insert(QStringLiteral("accent"), accent);
    o.insert(QStringLiteral("accentFg"), accent_fg);
    o.insert(QStringLiteral("success"), success);
    o.insert(QStringLiteral("warning"), warning);
    o.insert(QStringLiteral("danger"), danger);
    o.insert(QStringLiteral("radiusSm"), radius_sm);
    o.insert(QStringLiteral("radiusMd"), radius_md);
    o.insert(QStringLiteral("radiusLg"), radius_lg);
    return o;
}

ThemeDefinition ThemeDefinition::from_json(const QJsonObject& obj) {
    ThemeDefinition d;
    d.id = obj.value(QStringLiteral("id")).toString();
    d.name = obj.value(QStringLiteral("name")).toString(d.id);
    d.author = obj.value(QStringLiteral("author")).toString(QStringLiteral("Custom"));
    d.scheme = obj.value(QStringLiteral("scheme")).toString(QStringLiteral("dark"));
    d.built_in = obj.value(QStringLiteral("builtIn")).toBool(false);
    if (obj.value(QStringLiteral("tokens")).isObject()) {
        d.tokens = ThemeTokens::from_json(obj.value(QStringLiteral("tokens")).toObject());
    }
    return d;
}

QJsonObject ThemeDefinition::to_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("id"), id);
    o.insert(QStringLiteral("name"), name);
    o.insert(QStringLiteral("author"), author);
    o.insert(QStringLiteral("scheme"), scheme);
    o.insert(QStringLiteral("builtIn"), built_in);
    o.insert(QStringLiteral("tokens"), tokens.to_json());
    return o;
}

PaneAppearance PaneAppearance::from_json(const QJsonObject& obj) {
    PaneAppearance p;
    p.mode = obj.value(QStringLiteral("mode")).toString(QStringLiteral("inherit"));
    p.accent = obj.value(QStringLiteral("accent")).toString(QStringLiteral("#3b82f6"));
    p.surface_tint = std::clamp(obj.value(QStringLiteral("surface_tint")).toInt(
        obj.value(QStringLiteral("surfaceTint")).toInt(8)), 0, 20);
    p.theme_id = obj.value(QStringLiteral("theme_id")).toString(
        obj.value(QStringLiteral("themeId")).toString());
    return p;
}

QJsonObject PaneAppearance::to_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("mode"), mode);
    o.insert(QStringLiteral("accent"), accent);
    o.insert(QStringLiteral("surfaceTint"), surface_tint);
    o.insert(QStringLiteral("themeId"), theme_id);
    return o;
}

bool is_safe_color(const QString& val) {
    const QString s = val.trimmed();
    if (s.isEmpty()) return false;
    static const QRegularExpression kHex(QStringLiteral("^#[0-9a-fA-F]{3,8}$"));
    static const QRegularExpression kRgba(QStringLiteral("^rgba?\\(\\s*[0-9.%]+\\s*,\\s*[0-9.%]+\\s*,\\s*[0-9.%]+(\\s*,\\s*[0-9.%]+)?\\s*\\)$"));
    if (kHex.match(s).hasMatch() || kRgba.match(s).hasMatch()) return true;
    if (s.compare(QStringLiteral("transparent"), Qt::CaseInsensitive) == 0) return true;
    return QColor::isValidColorName(s);
}

QString safe_color(const QString& val, const QString& fallback) {
    return is_safe_color(val) ? val.trimmed() : fallback;
}

QString safe_font_family(const QString& family) {
    const QStringList parts = family.split(QLatin1Char(','));
    QString first = parts.isEmpty() ? QString() : parts.first().trimmed();
    if ((first.startsWith(QLatin1Char('"')) && first.endsWith(QLatin1Char('"'))) ||
        (first.startsWith(QLatin1Char('\'')) && first.endsWith(QLatin1Char('\'')))) {
        first = first.mid(1, first.size() - 2).trimmed();
    }
    static const QRegularExpression kSafe(QStringLiteral("^[A-Za-z0-9][A-Za-z0-9 _.\\-]*$"));
    return kSafe.match(first).hasMatch() ? first : QStringLiteral("sans-serif");
}

QString with_alpha(const QString& hex_or_color, double opacity) {
    const double clamped = std::clamp(opacity, 0.0, 1.0);
    if (clamped >= 0.999) return hex_or_color;
    QColor c(hex_or_color);
    if (!c.isValid()) return hex_or_color;
    return QStringLiteral("rgba(%1, %2, %3, %4)")
        .arg(c.red()).arg(c.green()).arg(c.blue()).arg(QString::number(clamped, 'f', 3));
}

QString blend_hex(const QString& base_hex, const QString& tint_hex, double ratio) {
    QColor a(base_hex);
    QColor b(tint_hex);
    if (!a.isValid()) return tint_hex;
    if (!b.isValid()) return base_hex;
    const double r = std::clamp(ratio, 0.0, 1.0);
    const int red = static_cast<int>(std::round(a.red() * (1.0 - r) + b.red() * r));
    const int grn = static_cast<int>(std::round(a.green() * (1.0 - r) + b.green() * r));
    const int blu = static_cast<int>(std::round(a.blue() * (1.0 - r) + b.blue() * r));
    return QColor(red, grn, blu).name(QColor::HexRgb);
}

int radius_px(const QString& val, int fallback) {
    static const QRegularExpression kNum(QStringLiteral("^\\s*([0-9]+(\\.[0-9]+)?)"));
    const auto m = kNum.match(val);
    if (!m.hasMatch()) return fallback;
    return std::max(0, static_cast<int>(std::round(m.captured(1).toDouble())));
}

ThemeChoice resolve_theme(
    const Settings& settings,
    const std::vector<ThemeDefinition>& pool,
    bool system_prefers_dark
) {
    const auto& themes = pool.empty() ? builtin_themes() : pool;
    const ThemeDefinition* chosen = nullptr;

    // Single-theme precedence: explicit themeId always wins
    for (const auto& t : themes) {
        if (t.id == settings.appearance.theme_id) {
            chosen = &t;
            break;
        }
    }
    if (!chosen) {
        const QString eff_scheme = (settings.appearance.color_scheme == QStringLiteral("system"))
            ? (system_prefers_dark ? QStringLiteral("dark") : QStringLiteral("light"))
            : settings.appearance.color_scheme;
        for (const auto& t : themes) {
            if (t.scheme == eff_scheme) {
                chosen = &t;
                break;
            }
        }
    }
    if (!chosen) chosen = &themes.front();

    ThemeChoice ch;
    ch.definition = *chosen;
    ch.tokens = chosen->tokens;
    ch.scheme = chosen->scheme;
    ch.theme_id = chosen->id;
    if (!settings.appearance.accent_override.trimmed().isEmpty() &&
        is_safe_color(settings.appearance.accent_override)) {
        ch.tokens.accent = settings.appearance.accent_override.trimmed();
    }
    ch.accent = ch.tokens.accent;
    return ch;
}

QPalette tokens_to_qpalette(const ThemeTokens& t) {
    QPalette p;
    auto set_both = [&](QPalette::ColorRole role, const QString& col) {
        const QColor c(col);
        p.setColor(QPalette::Active, role, c);
        p.setColor(QPalette::Inactive, role, c);
    };
    set_both(QPalette::Window, t.bg_base);
    set_both(QPalette::WindowText, t.text_primary);
    set_both(QPalette::Base, t.bg_surface);
    set_both(QPalette::AlternateBase, t.bg_elevated);
    set_both(QPalette::Text, t.text_primary);
    set_both(QPalette::Button, t.bg_elevated);
    set_both(QPalette::ButtonText, t.text_primary);
    set_both(QPalette::Highlight, t.bg_selected);
    set_both(QPalette::HighlightedText, t.text_primary);
    set_both(QPalette::Link, t.accent);
    set_both(QPalette::LinkVisited, t.accent);
    set_both(QPalette::PlaceholderText, t.text_muted);
    set_both(QPalette::ToolTipBase, t.bg_elevated);
    set_both(QPalette::ToolTipText, t.text_primary);
    set_both(QPalette::BrightText, t.warning);

    const QColor muted(t.text_muted);
    p.setColor(QPalette::Disabled, QPalette::Text, muted);
    p.setColor(QPalette::Disabled, QPalette::WindowText, muted);
    p.setColor(QPalette::Disabled, QPalette::ButtonText, muted);
    return p;
}

QString combo_arrow_qss(const QString& color_hex) {
    // Fusion's built-in combo arrow is invisible under our QSS (clipped by
    // the padded drop-down area); draw the Lucide chevron-down instead and
    // reference a cached PNG tinted with the theme's muted text color.
    const QString key = color_hex.startsWith(QLatin1Char('#')) ? color_hex.mid(1) : color_hex;
    const QString path = QDir::tempPath() + QStringLiteral("/sucuri-chevron-down-%1.png").arg(key);
    if (!QFile::exists(path)) {
        const QPixmap pix = IconRegistry::svg_pixmap(QStringLiteral("chevronDown"), 12, QColor(color_hex));
        if (pix.isNull() || !pix.save(path, "PNG")) return {};
    }
    return QStringLiteral("QComboBox::down-arrow { image: url(%1); width: 12px; height: 12px; }\n").arg(path);
}

QString tokens_to_stylesheet(
    const ThemeTokens& raw,
    const QString& font_family,
    int font_size,
    double opacity,
    const QString& mono_font_family
) {
    const ThemeTokens& fb = builtin_themes().front().tokens;
    const double clamped = std::clamp(opacity, 0.0, 1.0);
    const QString base = with_alpha(safe_color(raw.bg_base, fb.bg_base), clamped);
    const QString surface = with_alpha(safe_color(raw.bg_surface, fb.bg_surface), clamped);
    const QString elevated = with_alpha(safe_color(raw.bg_elevated, fb.bg_elevated), clamped);
    const QString hover = with_alpha(safe_color(raw.bg_hover, fb.bg_hover), clamped);
    const QString selected = with_alpha(safe_color(raw.bg_selected, fb.bg_selected), clamped);
    const QString subtle = with_alpha(safe_color(raw.border_subtle, fb.border_subtle), clamped);
    const QString strong = with_alpha(safe_color(raw.border_strong, fb.border_strong), clamped);
    const QString text_primary = safe_color(raw.text_primary, fb.text_primary);
    const QString text_secondary = safe_color(raw.text_secondary, fb.text_secondary);
    const QString text_muted = safe_color(raw.text_muted, fb.text_muted);
    const QString accent = safe_color(raw.accent, fb.accent);
    const QString accent_fg = safe_color(raw.accent_fg, fb.accent_fg);
    const QString success = safe_color(raw.success, fb.success);
    const QString warning = safe_color(raw.warning, fb.warning);
    const QString danger = safe_color(raw.danger, fb.danger);
    const int r_sm = radius_px(raw.radius_sm, 4);
    const int r_md = radius_px(raw.radius_md, 8);
    const int r_lg = radius_px(raw.radius_lg, 12);
    const QString fam = safe_font_family(font_family);
    const QString mono = safe_font_family(mono_font_family);
    const int sz = std::clamp(font_size, 10, 22);

    // Verbatim port of PySide6 theme_stylesheet_{core,controls,misc}.py
    QString qss;
    qss.reserve(12000);
    qss += QStringLiteral(R"(
QWidget {
  color: %1;
  font-family: "%2";
  font-size: %3px;
}
QMainWindow, QDialog {
  background-color: %4;
}
QToolBar, QFrame#ribbonBar, QFrame#toolbar, QFrame#appBar,
QWidget#appBar, QWidget#toolbar, QWidget#ribbonBar, QFrame#paneAddressBar {
  background-color: %5;
  color: %1;
  border: none;
  border-bottom: 1px solid %6;
}
QWidget#inlineToolbar, QWidget#inlineRibbonTabs {
  background-color: transparent;
  border: none;
}
QPushButton#appBarRibbonTab {
  background-color: transparent;
  color: %7;
  border: none;
  border-radius: %8px;
  padding: 2px 10px;
  min-height: 20px;
  font-size: 12px;
}
QPushButton#appBarRibbonTab:hover {
  background-color: %9;
  color: %1;
}
QPushButton#appBarRibbonTab[active="true"] {
  background-color: %10;
  color: %1;
  font-weight: 500;
}
QFrame#chromeDivider, QFrame#settingsNavDivider {
  background-color: %11;
  border: none;
}
QFrame#ribbonItemDivider, QFrame#settingsDivider {
  background-color: %6;
  border: none;
}
QWidget#ribbonBar { border-bottom: none; }
QFrame#ribbonBottomLine, QFrame#settingsRowDivider {
  background-color: %6;
  border: none;
  min-height: 1px;
  max-height: 1px;
}
QLabel#appBarTitle {
  font-weight: 600;
  font-size: %3px;
  color: %1;
}
QLabel#ribbonGroupLabel {
  color: %7;
  font-size: 10px;
}
QPushButton#ribbonItem {
  background-color: transparent;
  border: 1px solid transparent;
  border-radius: %12px;
  padding: 0px;
  min-width: 82px; min-height: 60px;
  max-width: 82px; max-height: 60px;
  font-size: 1px;
  color: transparent;
}
QPushButton#ribbonItem[density="classic"] {
  min-width: 86px; min-height: 74px;
  max-width: 86px; max-height: 74px;
}
QPushButton#ribbonItem:hover {
  background-color: %9;
  border-color: %6;
}
QPushButton#ribbonItem:pressed {
  background-color: %10;
}
QLabel#ribbonItemLabel {
  color: %1;
  font-size: 11px;
}
QTabWidget#ribbonTabs::pane {
  background-color: %5;
  border: none;
  border-bottom: 1px solid %6;
}
QTabWidget#ribbonTabs > QTabBar { background-color: %5; }
)").arg(text_primary, fam).arg(sz).arg(base, surface, subtle, text_muted).arg(r_sm)
   .arg(hover, selected, strong).arg(r_md);

    qss += QStringLiteral(R"(
QWidget#paneStatusBar, QFrame#terminalHeader {
  background-color: %1;
  color: %2;
  border-top: 1px solid %3;
}
QFrame#terminalHeader {
  border-bottom: 1px solid %3;
  color: %4;
}
QLabel#paneStatusPath, QLabel#paneStatusLabel, QLabel#paneStatusCalcLabel, QLabel#paneStatusSelectionLabel {
  font-family: "%5";
  font-size: 10px;
  color: %2;
}
QPushButton#paneStatusCalcBtn {
  background-color: transparent;
  border: none;
  border-radius: %6px;
  color: %7;
  font-family: "%5";
  font-size: 10px;
  padding: 1px 4px;
  min-height: 16px;
}
QPushButton#paneStatusCalcBtn:hover { background-color: %8; }
QLineEdit#addressEdit, QPlainTextEdit#previewText, QPlainTextEdit#customBindingsEdit,
QLineEdit#settingsMonoFont, QPlainTextEdit#settingsCustomBindings,
QLabel#shortcutBadge, QLabel#monoValue, QLabel#settingsReadout {
  font-family: "%5";
}
QFrame#modalHeader { background-color: %1; }
QLabel#modalTitle { font-weight: 600; font-size: 13px; color: %4; }
QLabel#settingsHintLabel { color: %2; font-size: 11px; }
QLabel#dialogError { color: %9; font-size: 12px; }
QPushButton#settingsShortcutKeyBtn {
  background-color: %10;
  color: %4;
  border: 1px solid %3;
  border-radius: %6px;
  font-family: "%5";
  font-size: 11px;
  padding: 2px 10px;
  min-width: 84px;
  min-height: 22px;
}
QPushButton#settingsShortcutKeyBtn[recording="true"] { border-color: %7; color: %7; }
QPushButton#settingsShortcutKeyBtn[custom="true"] { border-color: %7; }
QLabel#settingsShortcutConflict { color: %11; font-weight: 700; font-size: 11px; }
QLabel#shortcutBadge {
  background-color: %10;
  color: %2;
  border: 1px solid %3;
  border-radius: %6px;
  font-size: 10px;
  padding: 2px 6px;
}
)").arg(surface, text_muted, subtle, text_primary, mono).arg(r_sm)
   .arg(accent, hover, danger, elevated, warning);

    qss += QStringLiteral(R"(
QSplitter::handle { background-color: %1; }
QSplitter::handle:horizontal { width: 1px; }
QSplitter::handle:vertical { height: 1px; }
QSplitter::handle:hover { background-color: %2; }
QTabWidget::pane { border: none; background-color: %3; }
QTabWidget#paneTabs { background-color: %4; border: none; }
QTabWidget#paneTabs > QTabBar {
  background-color: %4;
  border: none;
  border-bottom: 1px solid %1;
  min-height: 30px; max-height: 30px;
}
QWidget#paneTabCorner {
  background-color: %4;
  border: none;
  border-bottom: 1px solid %1;
  min-height: 30px; max-height: 30px;
}
QTabBar::tab {
  background-color: transparent;
  color: %5;
  border: 1px solid transparent;
  border-radius: %6px;
  padding: 3px 4px 3px 10px;
  margin: 3px 2px;
  min-height: 18px;
  font-size: 12px;
}
QTabBar::tab:hover { background-color: %7; color: %8; }
QTabBar::tab:selected { background-color: %9; color: %8; border-color: %1; }
QPushButton#tabCloseButton, QWidget#paneTabCorner QPushButton {
  background-color: transparent;
  border: 1px solid transparent;
  color: transparent;
  padding: 0px;
  border-radius: %6px;
}
QPushButton#tabCloseButton {
  min-width: 15px; max-width: 15px;
  min-height: 15px; max-height: 15px;
  border-radius: 3px;
}
QPushButton#tabCloseButton:hover, QWidget#paneTabCorner QPushButton:hover {
  background-color: %7;
}
QAbstractItemView { background-color: transparent; border: none; outline: 0; }
QListView::item, QTreeView::item, QTableView::item {
  color: %8;
  border-radius: %6px;
  padding: 2px 4px;
}
QListView::item:hover, QTreeView::item:hover, QTableView::item:hover { background-color: %7; }
QListView::item:selected, QTreeView::item:selected, QTableView::item:selected {
  background-color: %9;
  color: %8;
}
)").arg(subtle, accent, base, surface, text_secondary).arg(r_sm)
   .arg(hover, text_primary, selected);

    qss += QStringLiteral(R"(
QPushButton {
  background-color: %1;
  color: %2;
  border: 1px solid %3;
  border-radius: %4px;
  padding: 5px 12px;
  min-height: 22px;
}
QPushButton:hover { background-color: %5; border-color: %6; }
QPushButton:pressed { background-color: %7; }
QPushButton:disabled { color: %8; background-color: %9; }
QPushButton[variant="primary"] {
  background-color: %10;
  color: %11;
  border-color: %10;
  font-weight: 600;
}
QPushButton[variant="danger"], QToolButton[variant="danger"] { color: %12; }
QPushButton[variant="danger"]:hover, QToolButton[variant="danger"]:hover {
  background-color: %5;
  border-color: %12;
}
QPushButton[flat="true"] { background-color: transparent; border-color: transparent; }
QPushButton[flat="true"]:hover { background-color: %5; }
QPushButton[iconOnly="true"] {
  font-size: 1px;
  color: transparent;
  padding: 2px;
  min-width: 24px;
  min-height: 24px;
}
QPushButton#settingsNavButton {
  background-color: transparent;
  border: none;
  border-radius: %13px;
  padding: 6px 10px;
  text-align: left;
  color: %8;
  font-size: 12px;
}
QPushButton#settingsNavButton:hover { background-color: %5; color: %2; }
QPushButton#settingsNavButton[active="true"] { background-color: %7; color: %2; font-weight: 600; }
QPushButton#settingsSegmentButton {
  background-color: %9;
  color: %8;
  border: 1px solid %3;
  border-radius: %13px;
  padding: 4px 12px;
  font-size: 12px;
}
QPushButton#settingsSegmentButton:hover { background-color: %5; color: %2; }
QPushButton#settingsSegmentButton[active="true"] {
  background-color: %7; color: %2; border-color: %6; font-weight: 600;
}
QPushButton#settingsLinkButton {
  background-color: transparent; border: none; color: %10; padding: 2px 6px; font-size: 11px;
}
QLabel#settingsRowLabel { color: %14; font-size: 12px; }
QLabel#settingsReadout { color: %8; font-size: 11px; }
QLabel#settingsSectionCaption { color: %8; font-size: 11px; font-weight: 600; }
QFrame#settingsShortcutCard {
  background-color: %9; border: 1px solid %3; border-radius: %4px;
}
QLabel#settingsAboutTitle { font-size: 16px; font-weight: 600; color: %2; }
)").arg(elevated, text_primary, subtle).arg(r_md)
   .arg(hover, strong, selected, text_muted, surface, accent, accent_fg, danger).arg(r_sm)
   .arg(text_secondary);

    qss += QStringLiteral(R"(
QSlider::groove:horizontal { height: 4px; background: %1; border-radius: 2px; }
QSlider::sub-page:horizontal { background: %2; border-radius: 2px; }
QSlider::handle:horizontal {
  background: %2; width: 14px; height: 14px; margin: -5px 0; border-radius: 7px;
}
QToolButton {
  background-color: transparent; color: %3; border: 1px solid transparent;
  border-radius: %4px; padding: 4px 6px; min-height: 20px;
}
QToolButton:hover { background-color: %5; color: %6; }
QToolButton:pressed, QToolButton:checked { background-color: %7; color: %6; }
QToolButton:disabled { color: %8; }
QPushButton#crumbButton {
  background-color: transparent; border: none; border-radius: %4px;
  padding: 3px 7px; min-height: 18px; color: %3;
}
QPushButton#crumbButton:hover { background-color: %5; color: %6; }
QPushButton#crumbButton[current="true"] { color: %6; font-weight: 600; }
QWidget#sidebar { background-color: %9; border: none; }
QScrollArea#sidebarScroll, QWidget#sidebarContent { background-color: transparent; border: none; }
QPushButton#sidebarSectionHeader {
  background-color: %1; border: 1px solid %10; border-radius: %4px;
  text-align: left; padding: 4px 8px; min-height: 18px;
  color: %3; font-size: 11px; font-weight: 600;
}
QPushButton#sidebarSectionHeader:hover { background-color: %5; border-color: %11; color: %6; }
QWidget#sidebarResizeHandle, QWidget#sidebarSectionResizeHandle, QWidget#previewResizeHandle {
  background-color: transparent; border: none;
}
QWidget#sidebarResizeHandle:hover, QWidget#previewResizeHandle:hover {
  background-color: %5; border: 1px solid %10;
}
QWidget#sidebarSectionResizeHandle:hover { background-color: %5; }
QLineEdit, QComboBox, QSpinBox, QDoubleSpinBox, QPlainTextEdit, QTextBrowser {
  background-color: %9; color: %6; border: 1px solid %10;
  border-radius: %4px; padding: 2px 8px; min-height: 20px; font-size: 12px;
}
QLineEdit:focus, QComboBox:focus, QSpinBox:focus, QDoubleSpinBox:focus { border: 1px solid %2; }
QComboBox {
  border-radius: 8px; padding: 3px 30px 3px 10px; min-height: 24px;
}
QComboBox:hover { border: 1px solid %11; }
QComboBox::drop-down {
  border: none; width: 24px;
  border-top-right-radius: 8px; border-bottom-right-radius: 8px;
}
QComboBox QAbstractItemView {
  background-color: %9; color: %6; border: 1px solid %10; border-radius: 8px;
  padding: 4px; outline: none; selection-background-color: %7; selection-color: %6;
}
QComboBox QAbstractItemView::item { padding: 4px 8px; border-radius: 4px; min-height: 20px; }
QSpinBox, QDoubleSpinBox { border-radius: 8px; padding: 3px 22px 3px 10px; min-height: 24px; }
QSpinBox::up-button, QDoubleSpinBox::up-button { border: none; width: 18px; }
QSpinBox::down-button, QDoubleSpinBox::down-button { border: none; width: 18px; }
QMenu {
  background-color: %1; color: %6; border: 1px solid %10;
  border-radius: %12px; padding: 4px;
}
QMenu::item { padding: 5px 14px; border-radius: %4px; }
QMenu::item:selected { background-color: %7; color: %6; }
QHeaderView::section {
  background-color: %9; color: %3; border: none;
  border-bottom: 1px solid %10; padding: 5px 8px; font-weight: 600;
}
QScrollBar:vertical { background: transparent; width: 9px; margin: 0px; }
QScrollBar:horizontal { background: transparent; height: 9px; margin: 0px; }
QScrollBar::handle {
  background-color: %11; border-radius: %4px; min-height: 24px; min-width: 24px;
}
QScrollBar::handle:hover { background-color: %8; }
QScrollBar::add-line, QScrollBar::sub-line, QScrollBar::add-page, QScrollBar::sub-page {
  background: transparent; border: none; width: 0px; height: 0px;
}
QProgressBar { background-color: %9; border: none; border-radius: %13px; text-align: center; }
QProgressBar::chunk { background-color: %2; border-radius: %13px; }
QToolTip {
  background-color: %1; color: %6; border: 1px solid %10;
  border-radius: %4px; padding: 4px 8px;
}
/* muted: %8; success: %14; warning: %15; danger: %16; opacity: %17 */
)").arg(elevated, accent, text_secondary).arg(r_sm)
   .arg(hover, text_primary, selected, text_muted, surface, subtle, strong).arg(r_md).arg(r_lg)
   .arg(success, warning, danger).arg(QString::number(clamped, 'f', 2));

    return qss;
}

QString pane_appearance_stylesheet(
    const QString& leaf_object_name,
    const PaneAppearance& ap,
    const ThemeTokens& base_tokens,
    const std::vector<ThemeDefinition>& pool,
    QPalette* out_palette
) {
    if (ap.mode == QStringLiteral("inherit") || leaf_object_name.isEmpty()) {
        return {};
    }
    if (ap.mode == QStringLiteral("accent")) {
        const QString acc = safe_color(ap.accent, QStringLiteral("#3b82f6"));
        const double ratio = std::clamp(ap.surface_tint, 0, 20) / 100.0;
        const QString base_tint = blend_hex(base_tokens.bg_base, acc, ratio);
        const QString surf_tint = blend_hex(base_tokens.bg_surface, acc, ratio * 1.15);
        const QString bord_tint = blend_hex(base_tokens.border_subtle, acc, ratio * 1.6);
        return QStringLiteral(R"(
QWidget#%1 { background-color: %2; border-top: 2px solid %5; }
QWidget#%1 QTabWidget#paneTabs, QWidget#%1 QTabWidget#paneTabs > QTabBar,
QWidget#%1 QWidget#paneTabCorner, QWidget#%1 QFrame#paneAddressBar,
QWidget#%1 QWidget#paneStatusBar { background-color: %3; border-color: %4; }
QWidget#%1 QTabWidget::pane { background-color: %2; }
)").arg(leaf_object_name, base_tint, surf_tint, bord_tint, acc);
    }
    if (ap.mode == QStringLiteral("theme")) {
        const auto& themes = pool.empty() ? builtin_themes() : pool;
        const ThemeDefinition* found = nullptr;
        for (const auto& t : themes) {
            if (t.id == ap.theme_id) { found = &t; break; }
        }
        if (!found) return {};
        const ThemeTokens& tk = found->tokens;
        if (out_palette) *out_palette = tokens_to_qpalette(tk);
        return QStringLiteral(R"(
QWidget#%1 { background-color: %2; color: %5; border-top: 2px solid %6; }
QWidget#%1 QTabWidget#paneTabs, QWidget#%1 QTabWidget#paneTabs > QTabBar,
QWidget#%1 QWidget#paneTabCorner, QWidget#%1 QFrame#paneAddressBar,
QWidget#%1 QWidget#paneStatusBar { background-color: %3; color: %5; border-color: %4; }
QWidget#%1 QTabWidget::pane { background-color: %2; }
QWidget#%1 QAbstractItemView { color: %5; }
)").arg(leaf_object_name, tk.bg_base, tk.bg_surface, tk.border_subtle, tk.text_primary, tk.accent);
    }
    return {};
}

void ensure_bundled_fonts() {
    static bool loaded = false;
    if (loaded) return;
    loaded = true;

    QStringList candidates;
    const QString env_assets = qEnvironmentVariable("SUCURI_ASSETS_DIR");
    if (!env_assets.isEmpty()) candidates.append(env_assets + QStringLiteral("/fonts"));
    candidates += {
        QDir::currentPath() + QStringLiteral("/assets/fonts"),
        QCoreApplication::applicationDirPath() + QStringLiteral("/../../assets/fonts"),
        QCoreApplication::applicationDirPath() + QStringLiteral("/../assets/fonts"),
    };
    for (const QString& dir_path : candidates) {
        QDir dir(dir_path);
        if (!dir.exists()) continue;
        const QStringList files = dir.entryList({QStringLiteral("*.woff"), QStringLiteral("*.woff2"), QStringLiteral("*.ttf"), QStringLiteral("*.otf")}, QDir::Files);
        for (const QString& f : files) {
            QFontDatabase::addApplicationFont(dir.filePath(f));
        }
        if (!files.isEmpty()) break;
    }
}

ThemeChoice apply_theme_to_app(
    QApplication* app,
    QWidget* main_window,
    const Settings& settings,
    const std::vector<ThemeDefinition>& extra_themes
) {
    ensure_bundled_fonts();

    std::vector<ThemeDefinition> pool = builtin_themes();
    for (const auto& t : extra_themes) {
        bool replaced = false;
        for (auto& existing : pool) {
            if (existing.id == t.id) { existing = t; replaced = true; break; }
        }
        if (!replaced) pool.push_back(t);
    }

    bool prefers_dark = true;
    if (app && app->styleHints()) {
        prefers_dark = (app->styleHints()->colorScheme() != Qt::ColorScheme::Light);
    }

    const ThemeChoice choice = resolve_theme(settings, pool, prefers_dark);
    if (app) {
        QFont f(safe_font_family(settings.appearance.font_family));
        // Bundled Inter lacks → ★ ▾ ▸ ✓ ● ⚠ ⌂; append symbol/emoji fallbacks
        // so those glyphs render instead of tofu (primary font still wins
        // wherever it has the glyph).
        f.setFamilies({f.family(), QStringLiteral("Noto Sans Symbols 2"), QStringLiteral("Noto Sans Symbols"),
                       QStringLiteral("DejaVu Sans"), QStringLiteral("Noto Color Emoji")});
        f.setPixelSize(std::max(10, settings.appearance.font_size));
        app->setFont(f);
        app->setPalette(tokens_to_qpalette(choice.tokens));
        app->setStyleSheet(tokens_to_stylesheet(
            choice.tokens,
            settings.appearance.font_family,
            settings.appearance.font_size,
            settings.appearance.window_opacity,
            settings.appearance.mono_font_family
        ) + combo_arrow_qss(choice.tokens.text_muted));
    }
    if (main_window) {
        main_window->setWindowOpacity(std::clamp(settings.appearance.window_opacity, 0.35, 1.0));
    }
    return choice;
}

} // namespace sucuri
