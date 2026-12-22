#include "chrome/app_bar.hpp"
#include "core/icon_registry.hpp"

#include <QAction>
#include <QFrame>
#include <QHBoxLayout>
#include <QLabel>
#include <QMenu>
#include <QPushButton>
#include <QStyle>

namespace sucuri {

namespace {
void repolish(QWidget* w) {
    if (!w) return;
    w->style()->unpolish(w);
    w->style()->polish(w);
    w->update();
}
} // namespace

AppBar::AppBar(Translator* translator, QWidget* parent) : QWidget(parent), tr_(translator) {
    setObjectName(QStringLiteral("appBar"));
    setAttribute(Qt::WA_StyledBackground, true);
    setFixedHeight(34);

    auto* layout = new QHBoxLayout(this);
    layout->setContentsMargins(12, 2, 10, 2);
    layout->setSpacing(6);

    icon_label_ = new QLabel(this);
    icon_label_->setObjectName(QStringLiteral("appBarIcon"));
    icon_label_->setFixedSize(16, 16);
    icon_label_->setAlignment(Qt::AlignCenter);
    icon_label_->setAttribute(Qt::WA_TranslucentBackground, true);
    layout->addWidget(icon_label_);

    title_label_ = new QLabel(QStringLiteral("Sucuri"), this);
    title_label_->setObjectName(QStringLiteral("appBarTitle"));
    layout->addWidget(title_label_);

    layout->addSpacing(2);
    auto* div = new QFrame(this);
    div->setObjectName(QStringLiteral("chromeDivider"));
    div->setFixedSize(1, 16);
    layout->addWidget(div);
    layout->addSpacing(2);

    ribbon_tabs_widget_ = new QWidget(this);
    ribbon_tabs_widget_->setObjectName(QStringLiteral("inlineRibbonTabs"));
    ribbon_tabs_layout_ = new QHBoxLayout(ribbon_tabs_widget_);
    ribbon_tabs_layout_->setContentsMargins(0, 0, 0, 0);
    ribbon_tabs_layout_->setSpacing(2);
    layout->addWidget(ribbon_tabs_widget_);

    inline_slot_ = new QHBoxLayout();
    inline_slot_->setContentsMargins(0, 0, 0, 0);
    inline_slot_->setSpacing(2);
    layout->addLayout(inline_slot_);

    layout->addStretch(1);

    auto make_icon_btn = [this](const QString& icon_name, int w, int h) {
        auto* b = new QPushButton(this);
        b->setProperty("flat", true);
        b->setProperty("iconOnly", true);
        b->setFixedSize(w, h);
        b->setCursor(Qt::PointingHandCursor);
        b->setIconSize(QSize(14, 14));
        b->setIcon(IconRegistry::svg_icon(icon_name, 14));
        return b;
    };

    palette_btn_ = make_icon_btn(QStringLiteral("command"), 28, 28);
    settings_btn_ = make_icon_btn(QStringLiteral("sliders"), 28, 28);
    mode_btn_ = make_icon_btn(QStringLiteral("panelTop"), 30, 28);

    connect(palette_btn_, &QPushButton::clicked, this, &AppBar::palette_requested);
    connect(settings_btn_, &QPushButton::clicked, this, &AppBar::settings_requested);
    connect(mode_btn_, &QPushButton::clicked, this, [this]() {
        QMenu menu(this);
        QAction* act_min = menu.addAction(tr_ ? tr_->t("settings.toolbarMinimal", QStringLiteral("Minimal")) : QStringLiteral("Minimal"));
        act_min->setCheckable(true);
        act_min->setChecked(toolbar_mode_ == QStringLiteral("minimal"));
        QAction* act_rib = menu.addAction(tr_ ? tr_->t("settings.toolbarRibbon", QStringLiteral("Ribbon")) : QStringLiteral("Ribbon"));
        act_rib->setCheckable(true);
        act_rib->setChecked(toolbar_mode_ == QStringLiteral("ribbon"));
        connect(act_min, &QAction::triggered, this, [this]() {
            set_toolbar_mode(QStringLiteral("minimal"));
            emit toolbar_mode_changed(QStringLiteral("minimal"));
        });
        connect(act_rib, &QAction::triggered, this, [this]() {
            set_toolbar_mode(QStringLiteral("ribbon"));
            emit toolbar_mode_changed(QStringLiteral("ribbon"));
        });
        menu.exec(mode_btn_->mapToGlobal(QPoint(0, mode_btn_->height())));
    });

    layout->addWidget(palette_btn_);
    layout->addWidget(settings_btn_);
    layout->addWidget(mode_btn_);

    retranslate();
}

void AppBar::set_inline_toolbar(QWidget* toolbar) {
    if (!toolbar) return;
    inline_toolbar_ = toolbar;
    inline_toolbar_->setObjectName(QStringLiteral("inlineToolbar"));
    inline_slot_->addWidget(inline_toolbar_);
    inline_toolbar_->setVisible(toolbar_mode_ == QStringLiteral("minimal"));
}

void AppBar::set_toolbar_mode(const QString& mode) {
    toolbar_mode_ = (mode == QStringLiteral("minimal")) ? QStringLiteral("minimal") : QStringLiteral("ribbon");
    ribbon_tabs_widget_->setVisible(toolbar_mode_ == QStringLiteral("ribbon"));
    if (inline_toolbar_) {
        inline_toolbar_->setVisible(toolbar_mode_ == QStringLiteral("minimal"));
    }
}

void AppBar::set_ribbon_tabs(const QStringList& labels, int active_index, bool expanded) {
    for (auto* b : tab_buttons_) {
        ribbon_tabs_layout_->removeWidget(b);
        b->deleteLater();
    }
    tab_buttons_.clear();

    for (int i = 0; i < labels.size(); ++i) {
        auto* btn = new QPushButton(labels[i], ribbon_tabs_widget_);
        btn->setObjectName(QStringLiteral("appBarRibbonTab"));
        btn->setFlat(true);
        btn->setFixedHeight(24);
        btn->setCursor(Qt::PointingHandCursor);
        btn->setProperty("active", expanded && (i == active_index));
        repolish(btn);
        connect(btn, &QPushButton::clicked, this, [this, i]() {
            emit ribbon_tab_clicked(i);
        });
        ribbon_tabs_layout_->addWidget(btn);
        tab_buttons_.push_back(btn);
    }
}

void AppBar::set_app_icon(const QIcon& icon) {
    if (icon.isNull()) {
        icon_label_->hide();
    } else {
        icon_label_->setPixmap(icon.pixmap(14, 14));
        icon_label_->show();
    }
}

void AppBar::refresh_icons() {
    palette_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("command"), 14));
    settings_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("sliders"), 14));
    mode_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("panelTop"), 14));
}

void AppBar::retranslate() {
    palette_btn_->setToolTip(tr_ ? tr_->t("commands.commandPalette", QStringLiteral("Command palette")) + QStringLiteral(" (Ctrl+K)") : QStringLiteral("Command palette (Ctrl+K)"));
    settings_btn_->setToolTip(tr_ ? tr_->t("commands.settings", QStringLiteral("Settings")) + QStringLiteral(" (Ctrl+,)") : QStringLiteral("Settings (Ctrl+,)"));
    mode_btn_->setToolTip(tr_ ? tr_->t("commands.toggleRibbon", QStringLiteral("Toolbar mode")) + QStringLiteral(" (Ctrl+F1)") : QStringLiteral("Toolbar mode (Ctrl+F1)"));
}

} // namespace sucuri
