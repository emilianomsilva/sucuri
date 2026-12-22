#include "widgets/breadcrumbs_bar.hpp"
#include "core/icon_registry.hpp"

#include <QDir>
#include <QFontMetrics>
#include <QHBoxLayout>
#include <QLabel>
#include <QMouseEvent>
#include <QPushButton>
#include <QStyle>

namespace sucuri {

BreadcrumbsBar::BreadcrumbsBar(QWidget* parent) : QWidget(parent) {
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
    setMinimumWidth(0);

    layout_ = new QHBoxLayout(this);
    layout_->setContentsMargins(0, 0, 0, 0);
    layout_->setSpacing(2);
}

void BreadcrumbsBar::set_path(const QString& path) {
    current_path_ = path.contains(QStringLiteral("://")) ? path : QDir::cleanPath(path);
    rebuild();
}

void BreadcrumbsBar::rebuild() {
    while (QLayoutItem* item = layout_->takeAt(0)) {
        if (item->widget()) item->widget()->deleteLater();
        delete item;
    }
    seg_buttons_.clear();
    separators_.clear();
    seg_labels_.clear();
    ellipsis_label_ = nullptr;

    struct Seg { QString label; QString full_path; };
    std::vector<Seg> segs;

    if (current_path_.contains(QStringLiteral("://"))) {
        const int idx = current_path_.indexOf(QStringLiteral("://"));
        const QString root = current_path_.left(idx + 3);
        const QString rest = current_path_.mid(idx + 3);
        segs.push_back({root, root});
        QString accum = root;
        for (const QString& part : rest.split(QLatin1Char('/'), Qt::SkipEmptyParts)) {
            if (!accum.endsWith(QLatin1Char('/'))) accum += QLatin1Char('/');
            accum += part;
            segs.push_back({part, accum});
        }
    } else {
        // Root crumb is icon-only (home glyph); the "/" text next to the icon
        // read as a stray character. Tooltip still carries the full path.
        segs.push_back({QString(), QStringLiteral("/")});
        QString accum;
        for (const QString& part : current_path_.split(QLatin1Char('/'), Qt::SkipEmptyParts)) {
            accum += QLatin1Char('/') + part;
            segs.push_back({part, accum});
        }
    }

    for (size_t i = 0; i < segs.size(); ++i) {
        if (i == 1 && segs.size() > 2) {
            ellipsis_label_ = new QLabel(QStringLiteral("…"), this);
            ellipsis_label_->setObjectName(QStringLiteral("crumbEllipsis"));
            ellipsis_label_->setFixedWidth(14);
            ellipsis_label_->setAlignment(Qt::AlignCenter);
            ellipsis_label_->hide();
            layout_->addWidget(ellipsis_label_);
        }
        if (i > 0) {
            auto* sep = new QLabel(this);
            sep->setFixedWidth(14);
            sep->setAlignment(Qt::AlignCenter);
            sep->setPixmap(IconRegistry::svg_pixmap(QStringLiteral("chevronRight"), 12));
            layout_->addWidget(sep);
            separators_.push_back(sep);
        }
        auto* btn = new QPushButton(segs[i].label, this);
        btn->setObjectName(QStringLiteral("crumbButton"));
        btn->setFlat(true);
        btn->setMinimumWidth(0);
        btn->setCursor(Qt::PointingHandCursor);
        btn->setToolTip(segs[i].full_path);
        btn->setProperty("current", i + 1 == segs.size());
        if (i == 0) {
            btn->setIcon(IconRegistry::svg_icon(QStringLiteral("home"), 13));
            btn->setIconSize(QSize(13, 13));
        }
        btn->style()->unpolish(btn);
        btn->style()->polish(btn);
        const QString target = segs[i].full_path;
        connect(btn, &QPushButton::clicked, this, [this, target]() {
            emit path_selected(target);
        });
        layout_->addWidget(btn);
        seg_buttons_.push_back(btn);
        seg_labels_.append(segs[i].label);
    }
    layout_->addStretch(1);
    apply_elision();
}

void BreadcrumbsBar::apply_elision() {
    if (seg_buttons_.empty()) return;
    const int avail = width() - 4;
    if (avail <= 0) return;

    int total = 0;
    for (size_t i = 0; i < seg_buttons_.size(); ++i) {
        seg_buttons_[i]->setText(seg_labels_[static_cast<int>(i)]);
        seg_buttons_[i]->show();
        total += seg_buttons_[i]->sizeHint().width() + 2;
    }
    for (auto* s : separators_) { s->show(); total += 16; }
    if (ellipsis_label_) ellipsis_label_->hide();

    if (total <= avail) return;

    // Hide middle segments 1..last-1 and show ellipsis
    const size_t last = seg_buttons_.size() - 1;
    if (last > 1) {
        for (size_t i = 1; i < last; ++i) {
            seg_buttons_[i]->hide();
            if (i - 1 < separators_.size()) separators_[i - 1]->hide();
        }
        if (ellipsis_label_) ellipsis_label_->show();
    }

    const int root_w = seg_buttons_[0]->sizeHint().width() + 34;
    const int budget_last = std::max(36, avail - root_w);
    auto* last_btn = seg_buttons_[last];
    const QFontMetrics fm(last_btn->font());
    last_btn->setText(fm.elidedText(seg_labels_[static_cast<int>(last)], Qt::ElideMiddle, budget_last));
}

void BreadcrumbsBar::refresh_icons() {
    if (!seg_buttons_.empty()) {
        seg_buttons_[0]->setIcon(IconRegistry::svg_icon(QStringLiteral("home"), 13));
    }
    for (auto* sep : separators_) {
        sep->setPixmap(IconRegistry::svg_pixmap(QStringLiteral("chevronRight"), 12));
    }
}

void BreadcrumbsBar::mousePressEvent(QMouseEvent* event) {
    if (event->button() == Qt::LeftButton && childAt(event->pos()) == nullptr) {
        emit edit_requested();
        event->accept();
        return;
    }
    QWidget::mousePressEvent(event);
}

void BreadcrumbsBar::mouseDoubleClickEvent(QMouseEvent* event) {
    emit edit_requested();
    event->accept();
}

void BreadcrumbsBar::resizeEvent(QResizeEvent* event) {
    QWidget::resizeEvent(event);
    apply_elision();
}

} // namespace sucuri
