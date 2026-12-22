#include "app/command_palette.hpp"
#include "core/format.hpp"
#include "core/icon_registry.hpp"

#include <QEvent>
#include <QKeyEvent>
#include <QLineEdit>
#include <QListWidget>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

CommandPalette::CommandPalette(Translator* translator, QWidget* parent)
    : QDialog(parent), tr_(translator) {
    setWindowTitle(QStringLiteral("Command Palette"));
    setModal(true);
    setSizeGripEnabled(true);
    resize(560, 420);

    auto* layout = new QVBoxLayout(this);
    layout->setContentsMargins(10, 10, 10, 10);
    layout->setSpacing(8);

    input_ = new QLineEdit(this);
    input_->setPlaceholderText(QStringLiteral("Type a command…"));
    input_->installEventFilter(this);

    list_ = new QListWidget(this);
    list_->setIconSize(QSize(14, 14));
    list_->installEventFilter(this);

    layout->addWidget(input_);
    layout->addWidget(list_, 1);

    connect(input_, &QLineEdit::textChanged, this, &CommandPalette::filter_commands);
    connect(input_, &QLineEdit::returnPressed, this, &CommandPalette::activate_current);
    connect(list_, &QListWidget::itemActivated, this, [this](QListWidgetItem* item) {
        if (!item) return;
        const QString id = item->data(Qt::UserRole).toString();
        if (id.isEmpty()) return;
        emit command_triggered(id);
        accept();
    });
}

void CommandPalette::set_commands(const std::vector<CommandInfo>& commands) {
    commands_ = commands;
    filter_commands(input_->text());
}

void CommandPalette::open_palette() {
    input_->clear();
    filter_commands(QString());
    input_->setFocus();
    exec();
}

void CommandPalette::filter_commands(const QString& query) {
    list_->clear();
    const QString q = query.trimmed();

    struct Scored { const CommandInfo* cmd; int score; };
    std::vector<Scored> matched;
    for (const auto& c : commands_) {
        if (!c.enabled) continue;
        const QString hay = c.title + QLatin1Char(' ') + c.id + QLatin1Char(' ') + c.shortcut;
        const int sc = q.isEmpty() ? 1 : fuzzy_score(hay, q);
        if (sc > 0) matched.push_back({&c, sc});
    }
    if (!q.isEmpty()) {
        std::stable_sort(matched.begin(), matched.end(), [](const Scored& a, const Scored& b) {
            return a.score > b.score;
        });
    }

    QString last_group;
    for (const auto& s : matched) {
        const CommandInfo& c = *s.cmd;
        if (q.isEmpty() && !c.group.isEmpty() && c.group != last_group) {
            last_group = c.group;
            auto* hdr = new QListWidgetItem(c.group.toUpper(), list_);
            hdr->setFlags(Qt::NoItemFlags);
            QFont f = hdr->font();
            f.setBold(true);
            f.setPixelSize(10);
            hdr->setFont(f);
        }
        const QString label = c.shortcut.isEmpty()
            ? c.title
            : QStringLiteral("%1    [%2]").arg(c.title, c.shortcut);
        auto* item = new QListWidgetItem(
            IconRegistry::svg_icon(IconRegistry::command_icon_name(c.id, c.icon), 14),
            label, list_);
        item->setData(Qt::UserRole, c.id);
    }

    // Select first selectable row
    for (int i = 0; i < list_->count(); ++i) {
        if (!list_->item(i)->data(Qt::UserRole).toString().isEmpty()) {
            list_->setCurrentRow(i);
            break;
        }
    }
}

void CommandPalette::move_selection(int delta) {
    const int n = list_->count();
    if (n == 0) return;
    int row = list_->currentRow();
    // Properly skip group headers in BOTH directions (fixes PySide6 Up-arrow trap!)
    for (int step = 0; step < n; ++step) {
        row = (row + delta + n) % n;
        if (!list_->item(row)->data(Qt::UserRole).toString().isEmpty()) {
            list_->setCurrentRow(row);
            break;
        }
    }
}

void CommandPalette::activate_current() {
    if (auto* item = list_->currentItem()) {
        const QString id = item->data(Qt::UserRole).toString();
        if (!id.isEmpty()) {
            emit command_triggered(id);
            accept();
        }
    }
}

bool CommandPalette::eventFilter(QObject* obj, QEvent* event) {
    if ((obj == input_ || obj == list_) && event->type() == QEvent::KeyPress) {
        auto* ke = static_cast<QKeyEvent*>(event);
        if (ke->key() == Qt::Key_Down) { move_selection(1); return true; }
        if (ke->key() == Qt::Key_Up) { move_selection(-1); return true; }
        if (ke->key() == Qt::Key_Escape) { reject(); return true; }
        if (ke->key() == Qt::Key_Return || ke->key() == Qt::Key_Enter) { activate_current(); return true; }
    }
    return QDialog::eventFilter(obj, event);
}

} // namespace sucuri
