#include "chrome/toolbar.hpp"
#include "core/icon_registry.hpp"

#include <QFrame>
#include <QHBoxLayout>
#include <QPushButton>

namespace sucuri {

MinimalToolbar::MinimalToolbar(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setObjectName(QStringLiteral("inlineToolbar"));
    setFixedHeight(34);
    auto* layout = new QHBoxLayout(this);
    layout->setContentsMargins(4, 2, 4, 2);
    layout->setSpacing(2);
    rebuild({});
}

void MinimalToolbar::rebuild(const QMap<QString, QString>& shortcuts) {
    auto* layout = qobject_cast<QHBoxLayout*>(this->layout());
    while (QLayoutItem* item = layout->takeAt(0)) {
        if (item->widget()) item->widget()->deleteLater();
        delete item;
    }
    buttons_.clear();

    struct Item { const char* id; const char* key; const char* fb; };
    const std::vector<std::vector<Item>> groups = {
        {{"nav.back", "commands.navBack", "Back"},
         {"nav.forward", "commands.navForward", "Forward"},
         {"nav.up", "commands.navUp", "Up"},
         {"tab.new", "commands.tabNew", "New Tab"}},
        {{"file.newFolder", "commands.newFolder", "New Folder"},
         {"file.newFile", "commands.newFile", "New File"},
         {"file.copy", "commands.copy", "Copy"},
         {"file.cut", "commands.cut", "Cut"},
         {"file.paste", "commands.paste", "Paste"},
         {"file.rename", "commands.rename", "Rename"},
         {"file.trash", "commands.trash", "Trash"},
         {"file.properties", "commands.properties", "Properties"}},
        {{"view.hidden", "commands.toggleHidden", "Hidden Files"},
         {"refresh", "commands.refresh", "Refresh"},
         {"tools.search", "commands.search", "Search"},
         {"tools.quicklook", "commands.quicklook", "Quick Look"}},
        {{"split.vertical", "commands.splitRight", "Split Right"},
         {"split.horizontal", "commands.splitDown", "Split Down"},
         {"tools.sidebar", "commands.toggleSidebar", "Sidebar"},
         {"tools.terminal", "commands.toggleTerminal", "Terminal"},
         {"toggle_transfers", "commands.transfers", "Transfers"}},
    };

    for (size_t gi = 0; gi < groups.size(); ++gi) {
        if (gi > 0) {
            layout->addSpacing(3);
            auto* div = new QFrame(this);
            div->setObjectName(QStringLiteral("chromeDivider"));
            div->setFixedSize(1, 14);
            layout->addWidget(div);
            layout->addSpacing(3);
        }
        for (const auto& it : groups[gi]) {
            const QString id = QString::fromLatin1(it.id);
            const QString title = tr_ ? tr_->t(it.key, QString::fromLatin1(it.fb)) : QString::fromLatin1(it.fb);
            const QString sc = shortcuts.value(id);
            auto* btn = new QPushButton(this);
            btn->setObjectName(QStringLiteral("toolbar-%1").arg(id));
            btn->setProperty("flat", true);
            btn->setProperty("iconOnly", true);
            btn->setFixedSize(26, 26);
            btn->setCursor(Qt::PointingHandCursor);
            btn->setIconSize(QSize(14, 14));
            btn->setIcon(IconRegistry::svg_icon(IconRegistry::command_icon_name(id), 14));
            btn->setToolTip(sc.isEmpty() ? title : QStringLiteral("%1 (%2)").arg(title, sc));
            connect(btn, &QPushButton::clicked, this, [this, id]() {
                emit command_clicked(id);
            });
            layout->addWidget(btn);
            buttons_.emplace_back(id, btn);
        }
    }
    layout->addStretch(1);
}

void MinimalToolbar::refresh_icons() {
    for (const auto& [id, btn] : buttons_) {
        btn->setIcon(IconRegistry::svg_icon(IconRegistry::command_icon_name(id), 14));
    }
}

} // namespace sucuri
