#include "dialogs/settings_dialog.hpp"
#include "core/icon_registry.hpp"
#include "core/keymap.hpp"

#include <QColorDialog>
#include <QComboBox>
#include <QFile>
#include <QFileDialog>
#include <QFrame>
#include <QGridLayout>
#include <QHBoxLayout>
#include <QJsonDocument>
#include <QJsonObject>
#include <QKeyEvent>
#include <QLabel>
#include <QLineEdit>
#include <QPainter>
#include <QPlainTextEdit>
#include <QPushButton>
#include <QScrollArea>
#include <QSlider>
#include <QSpinBox>
#include <QStackedWidget>
#include <QStyle>
#include <QTabBar>
#include <QTabWidget>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

namespace {

void repolish(QWidget* w) {
    if (!w) return;
    w->style()->unpolish(w);
    w->style()->polish(w);
    w->update();
}

QWidget* make_scroll_page(QWidget* parent, QVBoxLayout** out_lay) {
    auto* scroll = new QScrollArea(parent);
    scroll->setFrameShape(QFrame::NoFrame);
    scroll->setWidgetResizable(true);
    auto* body = new QWidget(scroll);
    body->setObjectName(QStringLiteral("settingsPageBody"));
    auto* lay = new QVBoxLayout(body);
    lay->setContentsMargins(12, 10, 14, 16);
    lay->setSpacing(0);
    scroll->setWidget(body);
    *out_lay = lay;
    return scroll;
}

QWidget* add_setting_row(QVBoxLayout* lay, const QString& label_text, QWidget* control, bool with_divider = true) {
    auto* row_w = new QWidget();
    row_w->setObjectName(QStringLiteral("settingsRow"));
    auto* h = new QHBoxLayout(row_w);
    h->setContentsMargins(0, 8, 0, 8);
    h->setSpacing(12);
    auto* lbl = new QLabel(label_text, row_w);
    lbl->setObjectName(QStringLiteral("settingsRowLabel"));
    lbl->setFixedWidth(168);
    lbl->setWordWrap(true);
    h->addWidget(lbl);
    // Fixed-size controls (ToggleSwitch) must not stretch: with stretch=1 the
    // box layout distributes the surplus around the fixed items and the whole
    // group drifts right instead of hugging the label column.
    const bool fixed_control = control->minimumWidth() > 0 && control->minimumWidth() == control->maximumWidth();
    h->addWidget(control, fixed_control ? 0 : 1);
    if (fixed_control) h->addStretch(1);
    lay->addWidget(row_w);
    if (with_divider) {
        auto* div = new QFrame();
        div->setObjectName(QStringLiteral("settingsRowDivider"));
        div->setFixedHeight(1);
        lay->addWidget(div);
    }
    return row_w;
}

QString key_event_to_binding(const QKeyEvent* ke) {
    const int k = ke->key();
    if (k == Qt::Key_Control || k == Qt::Key_Shift || k == Qt::Key_Alt ||
        k == Qt::Key_AltGr || k == Qt::Key_Meta || k == Qt::Key_Super_L || k == Qt::Key_Super_R) {
        return {};
    }
    QStringList parts;
    const auto m = ke->modifiers();
    if (m & Qt::ControlModifier) parts.append(QStringLiteral("Ctrl"));
    if (m & Qt::MetaModifier) parts.append(QStringLiteral("Meta"));
    if (m & Qt::AltModifier) parts.append(QStringLiteral("Alt"));
    if (m & Qt::ShiftModifier) parts.append(QStringLiteral("Shift"));

    QString kname;
    switch (k) {
        case Qt::Key_Up: kname = QStringLiteral("ArrowUp"); break;
        case Qt::Key_Down: kname = QStringLiteral("ArrowDown"); break;
        case Qt::Key_Left: kname = QStringLiteral("ArrowLeft"); break;
        case Qt::Key_Right: kname = QStringLiteral("ArrowRight"); break;
        case Qt::Key_Delete: kname = QStringLiteral("Delete"); break;
        case Qt::Key_Backspace: kname = QStringLiteral("Backspace"); break;
        case Qt::Key_Return: case Qt::Key_Enter: kname = QStringLiteral("Enter"); break;
        case Qt::Key_Space: kname = QStringLiteral("Space"); break;
        case Qt::Key_Home: kname = QStringLiteral("Home"); break;
        case Qt::Key_End: kname = QStringLiteral("End"); break;
        case Qt::Key_PageUp: kname = QStringLiteral("PageUp"); break;
        case Qt::Key_PageDown: kname = QStringLiteral("PageDown"); break;
        case Qt::Key_Tab: kname = QStringLiteral("Tab"); break;
        default:
            if (k >= Qt::Key_F1 && k <= Qt::Key_F12) {
                kname = QStringLiteral("F%1").arg(k - Qt::Key_F1 + 1);
            } else {
                kname = QKeySequence(k).toString(QKeySequence::PortableText);
            }
            break;
    }
    if (kname.isEmpty()) return {};
    parts.append(kname);
    return Keymap::normalize_binding(parts.join(QLatin1Char('+')));
}

} // namespace

// ================= ToggleSwitch (38x22) =================

ToggleSwitch::ToggleSwitch(QWidget* parent) : QCheckBox(parent) {
    setFixedSize(38, 22);
    setCursor(Qt::PointingHandCursor);
}

void ToggleSwitch::paintEvent(QPaintEvent*) {
    QPainter p(this);
    p.setRenderHint(QPainter::Antialiasing, true);
    const bool on = isChecked();
    const QRectF track(1.0, 1.0, 36.0, 20.0);
    if (on) {
        p.setBrush(palette().color(QPalette::Link));
        p.setPen(Qt::NoPen);
    } else {
        p.setBrush(palette().color(QPalette::Button));
        QColor b = palette().color(QPalette::PlaceholderText);
        b.setAlpha(120);
        p.setPen(QPen(b, 1.0));
    }
    p.drawRoundedRect(track, 10.0, 10.0);

    const double tx = on ? 19.0 : 3.0;
    p.setBrush(on ? palette().color(QPalette::Window) : palette().color(QPalette::WindowText));
    p.setPen(Qt::NoPen);
    p.drawEllipse(QRectF(tx, 3.0, 16.0, 16.0));
}

// ================= SettingsDialog =================

SettingsDialog::SettingsDialog(
    const Settings& initial,
    const std::vector<ThemeDefinition>& available_themes,
    Translator* translator,
    QWidget* parent
)
    : QDialog(parent), tr_(translator), current_(initial), themes_(available_themes) {
    if (themes_.empty()) themes_ = builtin_themes();
    setObjectName(QStringLiteral("settingsModal"));
    setWindowTitle(tr_ ? tr_->t("settings.title", QStringLiteral("Settings")) : QStringLiteral("Settings"));
    setMinimumSize(760, 560);
    resize(840, 620);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(0, 0, 0, 0);
    root->setSpacing(0);

    // 1. Header (42px)
    auto* header = new QFrame(this);
    header->setObjectName(QStringLiteral("modalHeader"));
    header->setFixedHeight(42);
    auto* hlay = new QHBoxLayout(header);
    hlay->setContentsMargins(16, 0, 10, 0);
    auto* title = new QLabel(tr_ ? tr_->t("settings.title", QStringLiteral("Settings")) : QStringLiteral("Settings"), header);
    title->setObjectName(QStringLiteral("modalTitle"));
    auto* xbtn = new QPushButton(header);
    xbtn->setProperty("flat", true);
    xbtn->setProperty("iconOnly", true);
    xbtn->setFixedSize(26, 26);
    xbtn->setCursor(Qt::PointingHandCursor);
    xbtn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 14));
    connect(xbtn, &QPushButton::clicked, this, &QDialog::reject);
    hlay->addWidget(title);
    hlay->addStretch(1);
    hlay->addWidget(xbtn);
    root->addWidget(header);

    auto* top_div = new QFrame(this);
    top_div->setObjectName(QStringLiteral("settingsDivider"));
    top_div->setFixedHeight(1);
    root->addWidget(top_div);

    // 2. Body: 172px sidebar nav + right stack
    auto* body = new QHBoxLayout();
    body->setContentsMargins(0, 0, 0, 0);
    body->setSpacing(0);

    auto* nav = new QWidget(this);
    nav->setObjectName(QStringLiteral("settingsNav"));
    nav->setFixedWidth(172);
    auto* nlay = new QVBoxLayout(nav);
    nlay->setContentsMargins(8, 10, 8, 10);
    nlay->setSpacing(4);

    struct NavSpec { const char* icon; const char* key; const char* fb; };
    const std::vector<NavSpec> navs = {
        {"palette", "settings.appearance", "Appearance"},
        {"panelTop", "settings.layout", "Layout"},
        {"folder", "settings.files", "Files"},
        {"sliders", "settings.performance", "Performance"},
        {"command", "settings.shortcuts", "Shortcuts"},
        {"info", "settings.about", "About"},
    };
    for (int i = 0; i < static_cast<int>(navs.size()); ++i) {
        auto* btn = new QPushButton(tr_ ? tr_->t(navs[i].key, QString::fromLatin1(navs[i].fb)) : QString::fromLatin1(navs[i].fb), nav);
        btn->setObjectName(QStringLiteral("settingsNavButton"));
        btn->setIcon(IconRegistry::svg_icon(QString::fromLatin1(navs[i].icon), 14));
        btn->setIconSize(QSize(14, 14));
        btn->setCursor(Qt::PointingHandCursor);
        btn->setProperty("active", i == 0);
        repolish(btn);
        connect(btn, &QPushButton::clicked, this, [this, i]() {
            for (int j = 0; j < static_cast<int>(nav_buttons_.size()); ++j) {
                nav_buttons_[j]->setProperty("active", j == i);
                repolish(nav_buttons_[j]);
            }
            if (i < 5) {
                right_stack_->setCurrentIndex(0);
                tabs_->setCurrentIndex(i);
            } else {
                right_stack_->setCurrentIndex(1);
            }
        });
        nlay->addWidget(btn);
        nav_buttons_.push_back(btn);
    }

    nlay->addStretch(1);
    auto* ndiv = new QFrame(nav);
    ndiv->setObjectName(QStringLiteral("settingsDivider"));
    ndiv->setFixedHeight(1);
    nlay->addWidget(ndiv);

    auto* reset_btn = new QPushButton(tr_ ? tr_->t("settings.resetDefaults", QStringLiteral("Reset Defaults")) : QStringLiteral("Reset Defaults"), nav);
    reset_btn->setObjectName(QStringLiteral("settingsReset"));
    reset_btn->setProperty("variant", QStringLiteral("danger"));
    reset_btn->setIcon(IconRegistry::svg_icon(QStringLiteral("undo"), 14));
    connect(reset_btn, &QPushButton::clicked, this, [this]() {
        current_ = Settings::defaults();
        load_into_widgets(current_);
        emit settings_changed(current_);
    });
    nlay->addWidget(reset_btn);

    body->addWidget(nav);

    auto* vdiv = new QFrame(this);
    vdiv->setObjectName(QStringLiteral("settingsNavDivider"));
    vdiv->setFixedWidth(1);
    body->addWidget(vdiv);

    right_stack_ = new QStackedWidget(this);
    tabs_ = new QTabWidget(right_stack_);
    tabs_->setObjectName(QStringLiteral("settingsTabs"));
    tabs_->setDocumentMode(true);
    tabs_->tabBar()->hide();

    tabs_->addTab(build_appearance_page(), QStringLiteral("Appearance"));
    tabs_->addTab(build_layout_page(), QStringLiteral("Layout"));
    tabs_->addTab(build_files_page(), QStringLiteral("Files"));
    tabs_->addTab(build_performance_page(), QStringLiteral("Performance"));
    tabs_->addTab(build_shortcuts_page(), QStringLiteral("Shortcuts"));

    right_stack_->addWidget(tabs_);
    right_stack_->addWidget(build_about_page());
    body->addWidget(right_stack_, 1);
    root->addLayout(body, 1);

    // Error label
    error_label_ = new QLabel(this);
    error_label_->setObjectName(QStringLiteral("dialogError"));
    error_label_->setContentsMargins(16, 4, 16, 4);
    error_label_->hide();
    root->addWidget(error_label_);

    // 3. Footer (Live auto-save hint + Close primary button)
    auto* bot_div = new QFrame(this);
    bot_div->setObjectName(QStringLiteral("settingsDivider"));
    bot_div->setFixedHeight(1);
    root->addWidget(bot_div);

    auto* footer = new QWidget(this);
    auto* flay = new QHBoxLayout(footer);
    flay->setContentsMargins(16, 8, 16, 10);
    auto* hint = new QLabel(tr_ ? tr_->t("settings.autoSaveHint", QStringLiteral("Changes are applied and saved automatically."))
                                : QStringLiteral("Changes are applied and saved automatically."), footer);
    hint->setObjectName(QStringLiteral("settingsHintLabel"));
    auto* close_btn = new QPushButton(tr_ ? tr_->t("confirm.close", QStringLiteral("Close")) : QStringLiteral("Close"), footer);
    close_btn->setObjectName(QStringLiteral("settingsClose"));
    close_btn->setProperty("variant", QStringLiteral("primary"));
    close_btn->setDefault(true);
    connect(close_btn, &QPushButton::clicked, this, &QDialog::accept);
    flay->addWidget(hint);
    flay->addStretch(1);
    flay->addWidget(close_btn);
    root->addWidget(footer);

    load_into_widgets(current_);
    installEventFilter(this);
}

QWidget* SettingsDialog::build_appearance_page() {
    QVBoxLayout* lay = nullptr;
    QWidget* page = make_scroll_page(tabs_, &lay);

    // Language
    language_combo_ = new QComboBox();
    language_combo_->addItem(QStringLiteral("English (en-US)"), QStringLiteral("en-US"));
    language_combo_->addItem(QStringLiteral("Português (pt-BR)"), QStringLiteral("pt-BR"));
    connect(language_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Language"), language_combo_);

    // Theme + Import JSON
    auto* theme_row = new QWidget();
    auto* thl = new QHBoxLayout(theme_row);
    thl->setContentsMargins(0, 0, 0, 0);
    thl->setSpacing(6);
    theme_combo_ = new QComboBox(theme_row);
    for (const auto& t : themes_) theme_combo_->addItem(t.name, t.id);
    auto* import_btn = new QPushButton(QStringLiteral("Import JSON…"), theme_row);
    connect(theme_combo_, &QComboBox::currentIndexChanged, this, [this](int) {
        if (loading_) return;
        const QString tid = theme_combo_->currentData().toString();
        for (const auto& t : themes_) {
            if (t.id == tid) {
                current_.appearance.color_scheme = t.scheme;
                update_scheme_buttons(t.scheme);
                break;
            }
        }
        commit_live();
    });
    connect(import_btn, &QPushButton::clicked, this, [this]() {
        const QString p = QFileDialog::getOpenFileName(this, QStringLiteral("Import Theme JSON"), QString(), QStringLiteral("Theme JSON (*.json)"));
        if (p.isEmpty()) return;
        QFile f(p);
        if (!f.open(QIODevice::ReadOnly)) return;
        const QJsonDocument doc = QJsonDocument::fromJson(f.readAll());
        if (!doc.isObject()) { error_label_->setText(QStringLiteral("Invalid theme JSON.")); error_label_->show(); return; }
        ThemeDefinition def = ThemeDefinition::from_json(doc.object());
        if (def.id.isEmpty()) { error_label_->setText(QStringLiteral("Theme JSON missing id.")); error_label_->show(); return; }
        def.built_in = false;
        error_label_->hide();
        themes_.push_back(def);
        theme_combo_->addItem(def.name, def.id);
        terminal_theme_combo_->addItem(def.name, def.id);
        theme_combo_->setCurrentIndex(theme_combo_->count() - 1);
        emit theme_imported(def);
        commit_live();
    });
    thl->addWidget(theme_combo_, 1);
    thl->addWidget(import_btn);
    add_setting_row(lay, QStringLiteral("Theme"), theme_row);

    // Color scheme segmented pills
    auto* seg_w = new QWidget();
    auto* segl = new QHBoxLayout(seg_w);
    segl->setContentsMargins(0, 0, 0, 0);
    segl->setSpacing(4);
    for (const auto& [id, lbl] : std::vector<std::pair<QString, QString>>{
            {QStringLiteral("system"), QStringLiteral("System")},
            {QStringLiteral("light"), QStringLiteral("Light")},
            {QStringLiteral("dark"), QStringLiteral("Dark")}}) {
        auto* b = new QPushButton(lbl, seg_w);
        b->setObjectName(QStringLiteral("settingsSegmentButton"));
        b->setCursor(Qt::PointingHandCursor);
        connect(b, &QPushButton::clicked, this, [this, id]() {
            current_.appearance.color_scheme = id;
            update_scheme_buttons(id);
            if (id == QStringLiteral("light") || id == QStringLiteral("dark")) {
                for (int i = 0; i < static_cast<int>(themes_.size()); ++i) {
                    if (themes_[i].scheme == id) {
                        loading_ = true;
                        theme_combo_->setCurrentIndex(i);
                        loading_ = false;
                        break;
                    }
                }
            }
            commit_live();
        });
        segl->addWidget(b);
        scheme_buttons_.emplace_back(id, b);
    }
    segl->addStretch(1);
    add_setting_row(lay, QStringLiteral("Color scheme"), seg_w);

    // Accent override
    auto* acc_w = new QWidget();
    auto* accl = new QHBoxLayout(acc_w);
    accl->setContentsMargins(0, 0, 0, 0);
    accl->setSpacing(8);
    accent_swatch_ = new QPushButton(acc_w);
    accent_swatch_->setObjectName(QStringLiteral("settingsColorSwatch"));
    accent_swatch_->setFixedSize(44, 26);
    accent_swatch_->setCursor(Qt::PointingHandCursor);
    auto* acc_clear = new QPushButton(QStringLiteral("Use theme default"), acc_w);
    acc_clear->setObjectName(QStringLiteral("settingsLinkButton"));
    connect(accent_swatch_, &QPushButton::clicked, this, [this]() {
        const QColor init = is_safe_color(current_.appearance.accent_override) ? QColor(current_.appearance.accent_override) : QColor(current_tokens().accent);
        const QColor chosen = QColorDialog::getColor(init, this, QStringLiteral("Choose Accent Color"));
        if (chosen.isValid()) {
            current_.appearance.accent_override = chosen.name(QColor::HexRgb);
            update_accent_swatch();
            commit_live();
        }
    });
    connect(acc_clear, &QPushButton::clicked, this, [this]() {
        current_.appearance.accent_override.clear();
        update_accent_swatch();
        commit_live();
    });
    accl->addWidget(accent_swatch_);
    accl->addWidget(acc_clear);
    accl->addStretch(1);
    add_setting_row(lay, QStringLiteral("Accent color"), acc_w);

    // Density
    density_combo_ = new QComboBox();
    density_combo_->addItem(QStringLiteral("Compact"), QStringLiteral("compact"));
    density_combo_->addItem(QStringLiteral("Comfortable"), QStringLiteral("comfortable"));
    density_combo_->addItem(QStringLiteral("Spacious"), QStringLiteral("spacious"));
    connect(density_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Density"), density_combo_);

    // App icon
    app_icon_combo_ = new QComboBox();
    app_icon_combo_->addItem(QStringLiteral("Auto"), QStringLiteral("auto"));
    app_icon_combo_->addItem(QStringLiteral("Light"), QStringLiteral("light"));
    app_icon_combo_->addItem(QStringLiteral("Dark"), QStringLiteral("dark"));
    connect(app_icon_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("App icon"), app_icon_combo_);

    // Icon pack
    icon_pack_combo_ = new QComboBox();
    for (const QString& pk : IconRegistry::icon_pack_ids()) {
        QString lbl = pk;
        lbl[0] = lbl[0].toUpper();
        icon_pack_combo_->addItem(lbl, pk);
    }
    connect(icon_pack_combo_, &QComboBox::activated, this, [this](int) {
        const QString pk = icon_pack_combo_->currentData().toString();
        if (pk == QStringLiteral("auto")) {
            if (!system_icons_check_->isChecked()) system_icons_check_->setChecked(true);
        } else if (pk != QStringLiteral("material") && system_icons_check_->isChecked()) {
            system_icons_check_->setChecked(false);
        }
        custom_colors_row_->setVisible(pk == QStringLiteral("custom"));
        commit_live();
    });
    add_setting_row(lay, QStringLiteral("Icon colors"), icon_pack_combo_);

    // Custom 12-kind color chips (visible iff icon_pack == "custom")
    auto* chips_w = new QWidget();
    auto* cgrid = new QGridLayout(chips_w);
    cgrid->setContentsMargins(0, 0, 0, 0);
    cgrid->setSpacing(4);
    const QStringList kinds = IconRegistry::file_kinds();
    for (int i = 0; i < kinds.size(); ++i) {
        const QString k = kinds[i];
        auto* btn = new QPushButton(k, chips_w);
        btn->setObjectName(QStringLiteral("settingsColorChip"));
        connect(btn, &QPushButton::clicked, this, [this, k]() {
            const QColor init(current_.appearance.icon_colors.value(k, current_tokens().accent));
            const QColor c = QColorDialog::getColor(init, this, QStringLiteral("Icon color: ") + k);
            if (c.isValid()) {
                current_.appearance.icon_colors.insert(k, c.name(QColor::HexRgb));
                update_custom_color_buttons();
                commit_live();
            }
        });
        cgrid->addWidget(btn, i / 4, i % 4);
        kind_color_btns_.insert(k, btn);
    }
    custom_colors_row_ = add_setting_row(lay, QStringLiteral("Category colors"), chips_w);

    // System icons
    system_icons_check_ = new ToggleSwitch();
    connect(system_icons_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Typical file icons"), system_icons_check_);

    // Terminal theme
    terminal_theme_combo_ = new QComboBox();
    terminal_theme_combo_->addItem(QStringLiteral("Follow app theme"), QStringLiteral("auto"));
    for (const auto& t : themes_) terminal_theme_combo_->addItem(t.name, t.id);
    connect(terminal_theme_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Terminal theme"), terminal_theme_combo_);

    // Fonts
    font_edit_ = new QLineEdit();
    connect(font_edit_, &QLineEdit::editingFinished, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Font"), font_edit_);

    mono_font_edit_ = new QLineEdit();
    mono_font_edit_->setObjectName(QStringLiteral("settingsMonoFont"));
    connect(mono_font_edit_, &QLineEdit::editingFinished, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Monospace font"), mono_font_edit_);

    // Font size paired slider (11..22)
    auto* fsw = new QWidget();
    auto* fsl = new QHBoxLayout(fsw);
    fsl->setContentsMargins(0, 0, 0, 0);
    font_size_slider_ = new QSlider(Qt::Horizontal, fsw);
    font_size_slider_->setRange(11, 22);
    font_size_readout_ = new QLabel(fsw);
    font_size_readout_->setObjectName(QStringLiteral("settingsReadout"));
    font_size_readout_->setFixedWidth(56);
    connect(font_size_slider_, &QSlider::valueChanged, this, [this](int v) {
        font_size_readout_->setText(QStringLiteral("%1 px").arg(v));
        commit_live();
    });
    fsl->addWidget(font_size_slider_, 1);
    fsl->addWidget(font_size_readout_);
    add_setting_row(lay, QStringLiteral("Font size"), fsw);

    // Window opacity slider (60..100 step 5)
    auto* opw = new QWidget();
    auto* opl = new QHBoxLayout(opw);
    opl->setContentsMargins(0, 0, 0, 0);
    opacity_slider_ = new QSlider(Qt::Horizontal, opw);
    opacity_slider_->setRange(60, 100);
    opacity_slider_->setSingleStep(5);
    opacity_readout_ = new QLabel(opw);
    opacity_readout_->setObjectName(QStringLiteral("settingsReadout"));
    opacity_readout_->setFixedWidth(56);
    connect(opacity_slider_, &QSlider::valueChanged, this, [this](int v) {
        opacity_readout_->setText(QStringLiteral("%1%").arg(v));
        commit_live();
    });
    opl->addWidget(opacity_slider_, 1);
    opl->addWidget(opacity_readout_);
    add_setting_row(lay, QStringLiteral("Window opacity"), opw);

    show_thumbs_check_ = new ToggleSwitch();
    connect(show_thumbs_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Show thumbnails"), show_thumbs_check_);

    reduce_motion_check_ = new ToggleSwitch();
    connect(reduce_motion_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Reduce motion"), reduce_motion_check_, false);

    lay->addStretch(1);
    return page;
}

QWidget* SettingsDialog::build_layout_page() {
    QVBoxLayout* lay = nullptr;
    QWidget* page = make_scroll_page(tabs_, &lay);

    restore_session_check_ = new ToggleSwitch();
    connect(restore_session_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Restore last session"), restore_session_check_);

    auto* sb_w = new QWidget();
    auto* sbl = new QHBoxLayout(sb_w);
    sbl->setContentsMargins(0, 0, 0, 0);
    show_sidebar_check_ = new ToggleSwitch(sb_w);
    sidebar_pos_combo_ = new QComboBox(sb_w);
    sidebar_pos_combo_->addItem(QStringLiteral("Left"), QStringLiteral("left"));
    sidebar_pos_combo_->addItem(QStringLiteral("Right"), QStringLiteral("right"));
    connect(show_sidebar_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    connect(sidebar_pos_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    sbl->addWidget(show_sidebar_check_);
    sbl->addWidget(sidebar_pos_combo_);
    sbl->addStretch(1);
    add_setting_row(lay, QStringLiteral("Show sidebar"), sb_w);

    sidebar_width_spin_ = new QSpinBox();
    sidebar_width_spin_->setRange(144, 480);
    sidebar_width_spin_->setSuffix(QStringLiteral(" px"));
    connect(sidebar_width_spin_, &QSpinBox::valueChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Sidebar width"), sidebar_width_spin_);

    desktop_shortcut_check_ = new ToggleSwitch();
    connect(desktop_shortcut_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Desktop shortcut"), desktop_shortcut_check_);

    single_click_check_ = new ToggleSwitch();
    connect(single_click_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Single click to open"), single_click_check_);

    view_mode_combo_ = new QComboBox();
    view_mode_combo_->addItem(QStringLiteral("List"), QStringLiteral("list"));
    view_mode_combo_->addItem(QStringLiteral("Details"), QStringLiteral("details"));
    view_mode_combo_->addItem(QStringLiteral("Grid"), QStringLiteral("grid"));
    view_mode_combo_->addItem(QStringLiteral("Columns"), QStringLiteral("columns"));
    view_mode_combo_->addItem(QStringLiteral("Tree"), QStringLiteral("tree"));
    connect(view_mode_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Default view"), view_mode_combo_);

    folder_counts_check_ = new ToggleSwitch();
    connect(folder_counts_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Show folder counts"), folder_counts_check_);

    folder_sizes_check_ = new ToggleSwitch();
    connect(folder_sizes_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Show folder sizes"), folder_sizes_check_);

    toolbar_mode_combo_ = new QComboBox();
    toolbar_mode_combo_->addItem(QStringLiteral("Ribbon"), QStringLiteral("ribbon"));
    toolbar_mode_combo_->addItem(QStringLiteral("Minimal"), QStringLiteral("minimal"));
    connect(toolbar_mode_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Toolbar mode"), toolbar_mode_combo_);

    ribbon_collapsed_check_ = new ToggleSwitch();
    connect(ribbon_collapsed_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Collapse ribbon body"), ribbon_collapsed_check_);

    ribbon_density_combo_ = new QComboBox();
    ribbon_density_combo_->addItem(QStringLiteral("Simplified"), QStringLiteral("simplified"));
    ribbon_density_combo_->addItem(QStringLiteral("Classic"), QStringLiteral("classic"));
    connect(ribbon_density_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Ribbon density"), ribbon_density_combo_);

    ctrl_wheel_check_ = new ToggleSwitch();
    connect(ctrl_wheel_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Ctrl + wheel zoom"), ctrl_wheel_check_);

    inherit_color_check_ = new ToggleSwitch();
    connect(inherit_color_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("New split inherits pane tint"), inherit_color_check_, false);

    lay->addStretch(1);
    return page;
}

QWidget* SettingsDialog::build_files_page() {
    QVBoxLayout* lay = nullptr;
    QWidget* page = make_scroll_page(tabs_, &lay);

    auto add_sw = [&](const QString& lbl, ToggleSwitch*& ptr) {
        ptr = new ToggleSwitch();
        connect(ptr, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
        add_setting_row(lay, lbl, ptr);
    };
    add_sw(QStringLiteral("Show hidden files"), show_hidden_check_);
    add_sw(QStringLiteral("Show system files"), show_system_check_);
    add_sw(QStringLiteral("Use trash"), use_trash_check_);
    add_sw(QStringLiteral("Confirm permanent delete"), confirm_delete_check_);
    add_sw(QStringLiteral("Sort folders before files"), sort_folders_first_check_);
    add_sw(QStringLiteral("Open folder on drag hover"), dnd_hover_check_);
    add_sw(QStringLiteral("Mouse Back / Forward buttons"), mouse_extra_check_);

    auto* def_mgr = new ToggleSwitch();
    connect(def_mgr, &QCheckBox::toggled, this, &SettingsDialog::default_manager_toggled);
    add_setting_row(lay, QStringLiteral("Default file manager"), def_mgr);

    conflict_combo_ = new QComboBox();
    conflict_combo_->addItem(QStringLiteral("Ask"), QStringLiteral("ask"));
    conflict_combo_->addItem(QStringLiteral("Overwrite"), QStringLiteral("overwrite"));
    conflict_combo_->addItem(QStringLiteral("Skip"), QStringLiteral("skip"));
    conflict_combo_->addItem(QStringLiteral("Keep both"), QStringLiteral("keep_both"));
    connect(conflict_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("File conflicts"), conflict_combo_);

    size_unit_combo_ = new QComboBox();
    size_unit_combo_->addItem(QStringLiteral("KiB / MiB (1024)"), QStringLiteral("iec"));
    size_unit_combo_->addItem(QStringLiteral("KB / MB (1000)"), QStringLiteral("si"));
    connect(size_unit_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Size unit"), size_unit_combo_);

    date_format_combo_ = new QComboBox();
    date_format_combo_->addItem(QStringLiteral("Relative"), QStringLiteral("relative"));
    date_format_combo_->addItem(QStringLiteral("ISO (YYYY-MM-DD)"), QStringLiteral("iso"));
    date_format_combo_->addItem(QStringLiteral("DD/MM/YYYY"), QStringLiteral("dmy"));
    date_format_combo_->addItem(QStringLiteral("DD/MM/YY"), QStringLiteral("dmy_short"));
    date_format_combo_->addItem(QStringLiteral("MM/DD/YYYY"), QStringLiteral("mdy"));
    date_format_combo_->addItem(QStringLiteral("MM/DD/YY"), QStringLiteral("mdy_short"));
    date_format_combo_->addItem(QStringLiteral("System locale"), QStringLiteral("locale"));
    connect(date_format_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Date format"), date_format_combo_);

    compression_combo_ = new QComboBox();
    compression_combo_->addItems({QStringLiteral("zip"), QStringLiteral("tar.gz"), QStringLiteral("tar.xz"), QStringLiteral("7z"), QStringLiteral("encryptedZip")});
    connect(compression_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Compression format"), compression_combo_, false);

    lay->addStretch(1);
    return page;
}

QWidget* SettingsDialog::build_performance_page() {
    QVBoxLayout* lay = nullptr;
    QWidget* page = make_scroll_page(tabs_, &lay);

    folder_size_mode_combo_ = new QComboBox();
    folder_size_mode_combo_->addItem(QStringLiteral("Always"), QStringLiteral("always"));
    folder_size_mode_combo_->addItem(QStringLiteral("Local only"), QStringLiteral("local_only"));
    folder_size_mode_combo_->addItem(QStringLiteral("On demand"), QStringLiteral("on_demand"));
    connect(folder_size_mode_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Folder size mode"), folder_size_mode_combo_);

    sizer_depth_combo_ = new QComboBox();
    sizer_depth_combo_->addItem(QStringLiteral("All layers (recursive)"), 0);
    sizer_depth_combo_->addItem(QStringLiteral("1 layer"), 1);
    sizer_depth_combo_->addItem(QStringLiteral("2 layers"), 2);
    sizer_depth_combo_->addItem(QStringLiteral("3 layers"), 3);
    connect(sizer_depth_combo_, &QComboBox::currentIndexChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Folder size depth"), sizer_depth_combo_);

    auto mk_slider = [&](int lo, int hi, int step, QSlider*& sl, QLabel*& rd, auto fmt) {
        auto* w = new QWidget();
        auto* h = new QHBoxLayout(w);
        h->setContentsMargins(0, 0, 0, 0);
        sl = new QSlider(Qt::Horizontal, w);
        sl->setRange(lo, hi);
        sl->setSingleStep(step);
        rd = new QLabel(w);
        rd->setObjectName(QStringLiteral("settingsReadout"));
        rd->setFixedWidth(74);
        connect(sl, &QSlider::valueChanged, this, [this, rd, fmt](int v) {
            rd->setText(fmt(v));
            commit_live();
        });
        h->addWidget(sl, 1);
        h->addWidget(rd);
        return w;
    };

    add_setting_row(lay, QStringLiteral("Folder sizer workers"),
        mk_slider(1, 16, 1, sizer_workers_slider_, sizer_workers_readout_, [](int v) { return QString::number(v); }));
    add_setting_row(lay, QStringLiteral("Bandwidth limit"),
        mk_slider(0, 102400, 1024, transfer_limit_slider_, transfer_limit_readout_, [](int v) {
            return v == 0 ? QStringLiteral("Unlimited") : QStringLiteral("%1 KiB/s").arg(v);
        }));
    add_setting_row(lay, QStringLiteral("Thumbnail cache"),
        mk_slider(64, 2048, 64, thumb_cache_slider_, thumb_cache_readout_, [](int v) { return QStringLiteral("%1 MB").arg(v); }));

    search_index_check_ = new ToggleSwitch();
    connect(search_index_check_, &QCheckBox::toggled, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Global search index"), search_index_check_);

    search_roots_edit_ = new QLineEdit();
    search_roots_edit_->setPlaceholderText(QStringLiteral("/home/user, /data (comma-separated)"));
    connect(search_roots_edit_, &QLineEdit::editingFinished, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Indexed folders"), search_roots_edit_);

    ignore_dirs_edit_ = new QPlainTextEdit();
    ignore_dirs_edit_->setFixedHeight(86);
    connect(ignore_dirs_edit_, &QPlainTextEdit::textChanged, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("Ignored folders"), ignore_dirs_edit_, false);

    lay->addStretch(1);
    return page;
}

QWidget* SettingsDialog::build_shortcuts_page() {
    QVBoxLayout* lay = nullptr;
    QWidget* page = make_scroll_page(tabs_, &lay);

    profile_combo_ = new QComboBox();
    profile_combo_->addItem(QStringLiteral("Default"), QStringLiteral("default"));
    profile_combo_->addItem(QStringLiteral("Finder"), QStringLiteral("finder"));
    profile_combo_->addItem(QStringLiteral("Vim"), QStringLiteral("vim"));
    connect(profile_combo_, &QComboBox::currentIndexChanged, this, [this]() {
        commit_live();
        refresh_shortcut_cards();
    });
    add_setting_row(lay, QStringLiteral("Shortcut profile"), profile_combo_);

    ext_terminal_edit_ = new QLineEdit();
    ext_terminal_edit_->setPlaceholderText(QStringLiteral("/usr/bin/gnome-terminal"));
    connect(ext_terminal_edit_, &QLineEdit::editingFinished, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("External terminal"), ext_terminal_edit_);

    ext_editor_edit_ = new QLineEdit();
    ext_editor_edit_->setPlaceholderText(QStringLiteral("code"));
    connect(ext_editor_edit_, &QLineEdit::editingFinished, this, &SettingsDialog::commit_live);
    add_setting_row(lay, QStringLiteral("External editor"), ext_editor_edit_);

    auto* clr_btn = new QPushButton(QStringLiteral("Clear all custom bindings"));
    clr_btn->setObjectName(QStringLiteral("settingsLinkButton"));
    connect(clr_btn, &QPushButton::clicked, this, [this]() {
        current_.shortcuts.custom_bindings.clear();
        custom_bindings_edit_->blockSignals(true);
        custom_bindings_edit_->setPlainText(QStringLiteral("{}"));
        custom_bindings_edit_->blockSignals(false);
        refresh_shortcut_cards();
        emit settings_changed(current_);
    });
    add_setting_row(lay, QStringLiteral("Custom bindings"), clr_btn);

    auto build_card = [&](const QString& caption, bool nautilus_common) {
        auto* cap = new QLabel(caption);
        cap->setObjectName(QStringLiteral("settingsSectionCaption"));
        cap->setContentsMargins(0, 10, 0, 4);
        lay->addWidget(cap);

        auto* card = new QFrame();
        card->setObjectName(QStringLiteral("settingsShortcutCard"));
        auto* cl = new QVBoxLayout(card);
        cl->setContentsMargins(10, 6, 10, 6);
        cl->setSpacing(4);

        for (const auto& entry : Keymap::catalog()) {
            if (entry.nautilus_common != nautilus_common) continue;
            auto* r = new QHBoxLayout();
            r->setSpacing(8);
            auto* ic = new QLabel(card);
            ic->setPixmap(IconRegistry::svg_pixmap(IconRegistry::command_icon_name(entry.id), 14));
            auto* name = new QLabel(tr_ ? tr_->t(entry.label_key.toUtf8().constData(), entry.fallback_label) : entry.fallback_label, card);
            auto* conf = new QLabel(QStringLiteral("!"), card);
            conf->setObjectName(QStringLiteral("settingsShortcutConflict"));
            conf->setToolTip(QStringLiteral("Shortcut conflicts with another command"));
            conf->hide();
            auto* key_btn = new QPushButton(entry.default_binding, card);
            key_btn->setObjectName(QStringLiteral("settingsShortcutKeyBtn"));
            key_btn->setCursor(Qt::PointingHandCursor);
            auto* x_btn = new QPushButton(QStringLiteral("×"), card);
            x_btn->setProperty("flat", true);
            x_btn->setFixedSize(22, 22);
            x_btn->hide();

            const QString id = entry.id;
            connect(key_btn, &QPushButton::clicked, this, [this, id]() { begin_recording(id); });
            connect(x_btn, &QPushButton::clicked, this, [this, id]() {
                current_.shortcuts.custom_bindings.remove(id);
                refresh_shortcut_cards();
                QJsonObject o;
                for (auto it = current_.shortcuts.custom_bindings.begin(); it != current_.shortcuts.custom_bindings.end(); ++it) o.insert(it.key(), it.value());
                custom_bindings_edit_->blockSignals(true);
                custom_bindings_edit_->setPlainText(QString::fromUtf8(QJsonDocument(o).toJson(QJsonDocument::Indented)));
                custom_bindings_edit_->blockSignals(false);
                emit settings_changed(current_);
            });

            r->addWidget(ic);
            r->addWidget(name, 1);
            r->addWidget(conf);
            r->addWidget(key_btn);
            r->addWidget(x_btn);
            cl->addLayout(r);
            shortcut_rows_.insert(id, {key_btn, x_btn, conf});
        }
        lay->addWidget(card);
    };

    build_card(QStringLiteral("Common Nautilus shortcuts"), true);
    build_card(QStringLiteral("Sucuri shortcuts"), false);

    custom_bindings_edit_ = new QPlainTextEdit();
    custom_bindings_edit_->setObjectName(QStringLiteral("settingsCustomBindings"));
    custom_bindings_edit_->setFixedHeight(78);
    connect(custom_bindings_edit_, &QPlainTextEdit::textChanged, this, [this]() {
        if (loading_) return;
        const QJsonDocument doc = QJsonDocument::fromJson(custom_bindings_edit_->toPlainText().toUtf8());
        if (!doc.isObject()) {
            error_label_->setText(QStringLiteral("Custom bindings must be valid JSON object."));
            error_label_->show();
            return;
        }
        error_label_->hide();
        current_.shortcuts.custom_bindings.clear();
        const QJsonObject o = doc.object();
        for (auto it = o.begin(); it != o.end(); ++it) {
            if (it.value().isString()) current_.shortcuts.custom_bindings.insert(it.key(), it.value().toString());
        }
        refresh_shortcut_cards();
        emit settings_changed(current_);
    });
    add_setting_row(lay, QStringLiteral("Custom bindings (JSON)"), custom_bindings_edit_, false);

    lay->addStretch(1);
    return page;
}

QWidget* SettingsDialog::build_about_page() {
    auto* w = new QWidget(right_stack_);
    auto* lay = new QVBoxLayout(w);
    lay->setContentsMargins(20, 20, 20, 20);
    lay->setSpacing(10);

    auto* title = new QLabel(QStringLiteral("Sucuri"), w);
    title->setObjectName(QStringLiteral("settingsAboutTitle"));
    const QString fallback_desc = QStringLiteral("Fast, elegant file navigator licensed under the GNU Affero General Public License (AGPL).");
    auto* desc = new QLabel(tr_ ? tr_->t("settings.aboutDescription", fallback_desc) : fallback_desc, w);
    desc->setWordWrap(true);
    lay->addWidget(title);
    lay->addWidget(desc);
    const QString author_label = tr_ ? tr_->t("settings.aboutAuthorLabel", QStringLiteral("Developer")) : QStringLiteral("Developer");
    const QString author_value = tr_ ? tr_->t("settings.aboutAuthorValue", QStringLiteral("Emiliano M. Silva 🇧🇷")) : QStringLiteral("Emiliano M. Silva 🇧🇷");
    const QString license_label = tr_ ? tr_->t("settings.aboutLicenseLabel", QStringLiteral("License")) : QStringLiteral("License");
    const QString license_value = tr_ ? tr_->t("settings.aboutLicenseValue", QStringLiteral("GNU AGPL-3.0 (AGPL)")) : QStringLiteral("GNU AGPL-3.0 (AGPL)");
    add_setting_row(lay, author_label, new QLabel(author_value, w));
    add_setting_row(lay, license_label, new QLabel(license_value, w), false);
    lay->addStretch(1);
    return w;
}

void SettingsDialog::load_into_widgets(const Settings& s) {
    loading_ = true;
    auto sel_data = [](QComboBox* c, const QVariant& v) {
        const int idx = c->findData(v);
        if (idx >= 0) c->setCurrentIndex(idx);
    };

    sel_data(language_combo_, s.language);
    sel_data(theme_combo_, s.appearance.theme_id);
    update_scheme_buttons(s.appearance.color_scheme);
    update_accent_swatch();
    sel_data(density_combo_, s.appearance.density);
    sel_data(app_icon_combo_, s.appearance.app_icon);
    sel_data(icon_pack_combo_, s.appearance.icon_pack);
    custom_colors_row_->setVisible(s.appearance.icon_pack == QStringLiteral("custom"));
    update_custom_color_buttons();
    system_icons_check_->setChecked(s.appearance.typical_file_icons);
    sel_data(terminal_theme_combo_, s.appearance.terminal_theme);
    font_edit_->setText(s.appearance.font_family);
    mono_font_edit_->setText(s.appearance.mono_font_family);
    font_size_slider_->setValue(s.appearance.font_size);
    font_size_readout_->setText(QStringLiteral("%1 px").arg(s.appearance.font_size));
    const int op_pct = static_cast<int>(std::round(s.appearance.window_opacity * 100.0));
    opacity_slider_->setValue(op_pct);
    opacity_readout_->setText(QStringLiteral("%1%").arg(op_pct));
    show_thumbs_check_->setChecked(s.appearance.show_thumbnails);
    reduce_motion_check_->setChecked(s.appearance.reduce_motion);

    restore_session_check_->setChecked(s.layout.restore_session);
    show_sidebar_check_->setChecked(s.layout.show_sidebar);
    sel_data(sidebar_pos_combo_, s.layout.sidebar_position);
    sidebar_width_spin_->setValue(s.layout.sidebar_width);
    desktop_shortcut_check_->setChecked(s.layout.desktop_shortcut);
    single_click_check_->setChecked(s.layout.single_click_open);
    sel_data(view_mode_combo_, s.layout.default_view_mode);
    folder_counts_check_->setChecked(s.layout.show_folder_counts);
    folder_sizes_check_->setChecked(s.layout.show_folder_sizes);
    sel_data(toolbar_mode_combo_, s.layout.toolbar_mode);
    ribbon_collapsed_check_->setChecked(s.layout.ribbon_collapsed);
    sel_data(ribbon_density_combo_, s.layout.ribbon_density);
    ctrl_wheel_check_->setChecked(s.layout.ctrl_wheel_zoom);
    inherit_color_check_->setChecked(s.layout.inherit_pane_color_on_split);

    show_hidden_check_->setChecked(s.files.show_hidden);
    show_system_check_->setChecked(s.files.show_system_files);
    use_trash_check_->setChecked(s.files.use_trash);
    confirm_delete_check_->setChecked(s.files.confirm_permanent_delete);
    sort_folders_first_check_->setChecked(s.files.sort_folders_first);
    dnd_hover_check_->setChecked(s.files.open_folder_on_dnd_hover);
    mouse_extra_check_->setChecked(s.files.mouse_use_extra_buttons);
    sel_data(conflict_combo_, s.files.conflict_policy);
    sel_data(size_unit_combo_, s.files.size_unit);
    sel_data(date_format_combo_, s.files.date_format);
    compression_combo_->setCurrentText(s.files.default_compression_format);

    sel_data(folder_size_mode_combo_, s.performance.folder_size_mode);
    sel_data(sizer_depth_combo_, s.performance.sizer_depth);
    sizer_workers_slider_->setValue(s.performance.sizer_workers);
    sizer_workers_readout_->setText(QString::number(s.performance.sizer_workers));
    transfer_limit_slider_->setValue(std::min(102400, s.performance.transfer_limit_kbps));
    transfer_limit_readout_->setText(s.performance.transfer_limit_kbps == 0 ? QStringLiteral("Unlimited") : QStringLiteral("%1 KiB/s").arg(s.performance.transfer_limit_kbps));
    thumb_cache_slider_->setValue(std::clamp(s.performance.thumbnail_cache_mb, 64, 2048));
    thumb_cache_readout_->setText(QStringLiteral("%1 MB").arg(s.performance.thumbnail_cache_mb));
    search_index_check_->setChecked(s.performance.search_index_enabled);
    search_roots_edit_->setText(s.performance.search_index_roots.join(QStringLiteral(", ")));
    ignore_dirs_edit_->setPlainText(s.performance.ignore_dirs.join(QLatin1Char('\n')));

    sel_data(profile_combo_, s.shortcuts.profile);
    ext_terminal_edit_->setText(s.shortcuts.external_terminal);
    ext_editor_edit_->setText(s.shortcuts.external_editor);
    QJsonObject cbo;
    for (auto it = s.shortcuts.custom_bindings.begin(); it != s.shortcuts.custom_bindings.end(); ++it) cbo.insert(it.key(), it.value());
    custom_bindings_edit_->setPlainText(QString::fromUtf8(QJsonDocument(cbo).toJson(QJsonDocument::Indented)));
    refresh_shortcut_cards();

    loading_ = false;
}

void SettingsDialog::commit_live() {
    if (loading_) return;
    current_.language = language_combo_->currentData().toString();
    current_.appearance.theme_id = theme_combo_->currentData().toString();
    current_.appearance.density = density_combo_->currentData().toString();
    current_.appearance.app_icon = app_icon_combo_->currentData().toString();
    current_.appearance.icon_pack = icon_pack_combo_->currentData().toString();
    current_.appearance.typical_file_icons = system_icons_check_->isChecked();
    current_.appearance.terminal_theme = terminal_theme_combo_->currentData().toString();
    current_.appearance.font_family = font_edit_->text().trimmed();
    current_.appearance.mono_font_family = mono_font_edit_->text().trimmed();
    current_.appearance.font_size = font_size_slider_->value();
    current_.appearance.window_opacity = opacity_slider_->value() / 100.0;
    current_.appearance.show_thumbnails = show_thumbs_check_->isChecked();
    current_.appearance.reduce_motion = reduce_motion_check_->isChecked();

    current_.layout.restore_session = restore_session_check_->isChecked();
    current_.layout.show_sidebar = show_sidebar_check_->isChecked();
    current_.layout.sidebar_position = sidebar_pos_combo_->currentData().toString();
    current_.layout.sidebar_width = sidebar_width_spin_->value();
    current_.layout.desktop_shortcut = desktop_shortcut_check_->isChecked();
    current_.layout.single_click_open = single_click_check_->isChecked();
    current_.layout.default_view_mode = view_mode_combo_->currentData().toString();
    current_.layout.show_folder_counts = folder_counts_check_->isChecked();
    current_.layout.show_folder_sizes = folder_sizes_check_->isChecked();
    current_.layout.toolbar_mode = toolbar_mode_combo_->currentData().toString();
    current_.layout.ribbon_collapsed = ribbon_collapsed_check_->isChecked();
    current_.layout.ribbon_density = ribbon_density_combo_->currentData().toString();
    current_.layout.ctrl_wheel_zoom = ctrl_wheel_check_->isChecked();
    current_.layout.inherit_pane_color_on_split = inherit_color_check_->isChecked();

    current_.files.show_hidden = show_hidden_check_->isChecked();
    current_.files.show_system_files = show_system_check_->isChecked();
    current_.files.use_trash = use_trash_check_->isChecked();
    current_.files.confirm_permanent_delete = confirm_delete_check_->isChecked();
    current_.files.sort_folders_first = sort_folders_first_check_->isChecked();
    current_.files.open_folder_on_dnd_hover = dnd_hover_check_->isChecked();
    current_.files.mouse_use_extra_buttons = mouse_extra_check_->isChecked();
    current_.files.conflict_policy = conflict_combo_->currentData().toString();
    current_.files.size_unit = size_unit_combo_->currentData().toString();
    current_.files.date_format = date_format_combo_->currentData().toString();
    current_.files.default_compression_format = compression_combo_->currentText();

    current_.performance.folder_size_mode = folder_size_mode_combo_->currentData().toString();
    current_.performance.sizer_depth = sizer_depth_combo_->currentData().toInt();
    current_.performance.sizer_workers = sizer_workers_slider_->value();
    current_.performance.transfer_limit_kbps = transfer_limit_slider_->value();
    current_.performance.thumbnail_cache_mb = thumb_cache_slider_->value();
    current_.performance.search_index_enabled = search_index_check_->isChecked();
    QStringList roots;
    for (const QString& r : search_roots_edit_->text().split(QLatin1Char(','), Qt::SkipEmptyParts)) roots.append(r.trimmed());
    current_.performance.search_index_roots = roots;
    QStringList ign;
    for (const QString& l : ignore_dirs_edit_->toPlainText().split(QLatin1Char('\n'), Qt::SkipEmptyParts)) ign.append(l.trimmed());
    current_.performance.ignore_dirs = ign;

    current_.shortcuts.profile = profile_combo_->currentData().toString();
    current_.shortcuts.external_terminal = ext_terminal_edit_->text().trimmed();
    current_.shortcuts.external_editor = ext_editor_edit_->text().trimmed();

    current_.normalize();
    emit settings_changed(current_);
}

void SettingsDialog::update_scheme_buttons(const QString& scheme) {
    for (auto& [id, btn] : scheme_buttons_) {
        btn->setProperty("active", id == scheme);
        repolish(btn);
    }
}

ThemeTokens SettingsDialog::current_tokens() const {
    for (const auto& t : themes_) {
        if (t.id == current_.appearance.theme_id) return t.tokens;
    }
    for (const auto& t : builtin_themes()) {
        if (t.id == current_.appearance.theme_id) return t.tokens;
    }
    return builtin_themes().front().tokens;
}

void SettingsDialog::update_accent_swatch() {
    const ThemeTokens tk = current_tokens();
    const QString hex = is_safe_color(current_.appearance.accent_override)
        ? current_.appearance.accent_override
        : tk.accent;
    accent_swatch_->setStyleSheet(QStringLiteral("background-color: %1; border-radius: 4px; border: 1px solid %2;").arg(hex, tk.border_strong));
}

void SettingsDialog::update_custom_color_buttons() {
    const QString fallback = current_tokens().accent;
    for (auto it = kind_color_btns_.begin(); it != kind_color_btns_.end(); ++it) {
        const QString hex = current_.appearance.icon_colors.value(it.key(), fallback);
        it.value()->setStyleSheet(QStringLiteral("border-left: 6px solid %1; text-align: left; padding-left: 8px;").arg(hex));
    }
}

void SettingsDialog::refresh_shortcut_cards() {
    const ResolvedKeymap rk = Keymap::resolve(current_.shortcuts.profile, current_.shortcuts.custom_bindings);
    for (auto it = shortcut_rows_.begin(); it != shortcut_rows_.end(); ++it) {
        const QString id = it.key();
        const QString seq = rk.bindings.value(id);
        const bool is_rec = (recording_cmd_id_ == id);
        const bool is_custom = current_.shortcuts.custom_bindings.contains(id);
        const bool has_conflict = !seq.isEmpty() && rk.conflicts.contains(seq.toLower());

        it.value().key_btn->setText(is_rec ? QStringLiteral("…") : (seq.isEmpty() ? QStringLiteral("Unbound") : seq));
        it.value().key_btn->setProperty("recording", is_rec);
        it.value().key_btn->setProperty("custom", is_custom && !is_rec);
        repolish(it.value().key_btn);
        it.value().clear_btn->setVisible(is_custom && !is_rec);
        it.value().conflict_lbl->setVisible(has_conflict);
    }
}

void SettingsDialog::begin_recording(const QString& cmd_id) {
    recording_cmd_id_ = (recording_cmd_id_ == cmd_id) ? QString() : cmd_id;
    refresh_shortcut_cards();
}

void SettingsDialog::finish_recording(const QString& binding) {
    if (recording_cmd_id_.isEmpty()) return;
    current_.shortcuts.custom_bindings.insert(recording_cmd_id_, binding);
    recording_cmd_id_.clear();
    QJsonObject o;
    for (auto it = current_.shortcuts.custom_bindings.begin(); it != current_.shortcuts.custom_bindings.end(); ++it) o.insert(it.key(), it.value());
    custom_bindings_edit_->blockSignals(true);
    custom_bindings_edit_->setPlainText(QString::fromUtf8(QJsonDocument(o).toJson(QJsonDocument::Indented)));
    custom_bindings_edit_->blockSignals(false);
    refresh_shortcut_cards();
    emit settings_changed(current_);
}

bool SettingsDialog::eventFilter(QObject* obj, QEvent* event) {
    if (!recording_cmd_id_.isEmpty() && event->type() == QEvent::KeyPress) {
        auto* ke = static_cast<QKeyEvent*>(event);
        if (ke->key() == Qt::Key_Escape && ke->modifiers() == Qt::NoModifier) {
            recording_cmd_id_.clear();
            refresh_shortcut_cards();
            return true;
        }
        const QString b = key_event_to_binding(ke);
        if (!b.isEmpty()) finish_recording(b);
        return true;
    }
    return QDialog::eventFilter(obj, event);
}

} // namespace sucuri
