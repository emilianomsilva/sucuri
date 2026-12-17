#include "widgets/global_finder.hpp"
#include "core/icon_registry.hpp"

#include <QEvent>
#include <QFileInfo>
#include <QHBoxLayout>
#include <QKeyEvent>
#include <QLineEdit>
#include <QListWidget>
#include <QPushButton>
#include <QVBoxLayout>

namespace sucuri {

GlobalFinder::GlobalFinder(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setMaximumHeight(240);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(8, 6, 8, 6);
    root->setSpacing(6);

    auto* top = new QHBoxLayout();
    input_ = new QLineEdit(this);
    input_->setObjectName(QStringLiteral("finderInput"));
    input_->setPlaceholderText(QStringLiteral("Quick locate file (Ctrl+P)…"));
    input_->installEventFilter(this);

    auto* close_btn = new QPushButton(this);
    close_btn->setProperty("flat", true);
    close_btn->setProperty("iconOnly", true);
    close_btn->setFixedSize(24, 24);
    close_btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 14));
    connect(close_btn, &QPushButton::clicked, this, &GlobalFinder::closed);

    top->addWidget(input_, 1);
    top->addWidget(close_btn);
    root->addLayout(top);

    list_ = new QListWidget(this);
    list_->setObjectName(QStringLiteral("finderResults"));
    root->addWidget(list_, 1);

    debounce_.setSingleShot(true);
    debounce_.setInterval(150);
    connect(&debounce_, &QTimer::timeout, this, [this]() {
        emit query_changed(input_->text().trimmed());
    });
    connect(input_, &QLineEdit::textChanged, this, [this]() { debounce_.start(); });
    connect(list_, &QListWidget::itemActivated, this, [this](QListWidgetItem* item) {
        if (item) emit activated(item->data(Qt::UserRole).toString());
    });
}

void GlobalFinder::set_results(const QStringList& paths) {
    list_->clear();
    for (const QString& p : paths) {
        const QFileInfo fi(p);
        auto* item = new QListWidgetItem(QStringLiteral("%1  (%2)").arg(fi.fileName(), fi.path()), list_);
        item->setData(Qt::UserRole, p);
        item->setToolTip(p);
    }
    if (list_->count() > 0) list_->setCurrentRow(0);
}

void GlobalFinder::focus_input() {
    input_->setFocus();
    input_->selectAll();
}

bool GlobalFinder::eventFilter(QObject* obj, QEvent* event) {
    if (obj == input_ && event->type() == QEvent::KeyPress) {
        auto* ke = static_cast<QKeyEvent*>(event);
        if (ke->key() == Qt::Key_Escape) {
            emit closed();
            return true;
        }
        if (ke->key() == Qt::Key_Down || ke->key() == Qt::Key_Up) {
            list_->setFocus();
            return true;
        }
        if (ke->key() == Qt::Key_Return || ke->key() == Qt::Key_Enter) {
            if (auto* it = list_->currentItem()) emit activated(it->data(Qt::UserRole).toString());
            return true;
        }
    }
    return QWidget::eventFilter(obj, event);
}

void GlobalFinder::keyPressEvent(QKeyEvent* event) {
    if (event->key() == Qt::Key_Escape) {
        emit closed();
        event->accept();
        return;
    }
    if (event->key() == Qt::Key_Return || event->key() == Qt::Key_Enter) {
        if (auto* it = list_->currentItem()) emit activated(it->data(Qt::UserRole).toString());
        event->accept();
        return;
    }
    QWidget::keyPressEvent(event);
}

} // namespace sucuri
