#include "chrome/ribbon.hpp"
#include "core/icon_registry.hpp"

#include <QFrame>
#include <QHBoxLayout>
#include <QLabel>
#include <QPushButton>
#include <QResizeEvent>
#include <QScrollArea>
#include <QStyle>
#include <QTabBar>
#include <QTabWidget>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

Ribbon::Ribbon(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setObjectName(QStringLiteral("ribbonBar"));
    setAttribute(Qt::WA_StyledBackground, true);
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);

    auto* outer = new QVBoxLayout(this);
    outer->setContentsMargins(0, 0, 0, 0);
    outer->setSpacing(0);

    tabs_ = new QTabWidget(this);
    tabs_->setObjectName(QStringLiteral("ribbonTabs"));
    tabs_->setDocumentMode(true);
    tabs_->tabBar()->hide();
    outer->addWidget(tabs_);

    auto* bottom = new QFrame(this);
    bottom->setObjectName(QStringLiteral("ribbonBottomLine"));
    bottom->setFixedHeight(1);
    outer->addWidget(bottom);

    rebuild();
}

void Ribbon::set_density(const QString& density) {
    const QString d = (density == QStringLiteral("classic")) ? QStringLiteral("classic") : QStringLiteral("simplified");
    if (d == density_) return;
    density_ = d;
    rebuild();
}

void Ribbon::set_shortcuts(const QMap<QString, QString>& shortcuts) {
    shortcuts_ = shortcuts;
    rebuild();
}

void Ribbon::set_current_tab(int index) {
    if (index >= 0 && index < tabs_->count()) {
        tabs_->setCurrentIndex(index);
    }
}

int Ribbon::current_tab() const {
    return tabs_->currentIndex();
}

QStringList Ribbon::tab_labels() const {
    QStringList out;
    for (int i = 0; i < tabs_->count(); ++i) {
        out.append(tabs_->tabText(i));
    }
    return out;
}

QScrollArea* Ribbon::build_tab_page(const std::vector<RibbonSubgroup>& subgroups) {
    const bool classic = (density_ == QStringLiteral("classic"));
    auto* scroll = new QScrollArea(tabs_);
    scroll->setObjectName(QStringLiteral("ribbonScroll"));
    scroll->setFrameShape(QFrame::NoFrame);
    scroll->setWidgetResizable(true);
    scroll->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    scroll->setHorizontalScrollBarPolicy(Qt::ScrollBarAsNeeded);

    auto* page = new QWidget(scroll);
    auto* row = new QHBoxLayout(page);
    row->setContentsMargins(10, 4, 10, 4);
    row->setSpacing(8);

    for (size_t si = 0; si < subgroups.size(); ++si) {
        if (si > 0) {
            auto* div = new QFrame(page);
            div->setObjectName(QStringLiteral("chromeDivider"));
            div->setFixedSize(1, classic ? 72 : 60);
            row->addWidget(div);
        }
        const auto& sg = subgroups[si];
        auto* sg_box = new QVBoxLayout();
        sg_box->setContentsMargins(0, 0, 0, 0);
        sg_box->setSpacing(2);

        auto* btn_row = new QHBoxLayout();
        btn_row->setContentsMargins(0, 0, 0, 0);
        btn_row->setSpacing(classic ? 3 : 2);

        for (size_t ci = 0; ci < sg.cmds.size(); ++ci) {
            if (ci > 0) {
                auto* idiv = new QFrame(page);
                idiv->setObjectName(QStringLiteral("ribbonItemDivider"));
                idiv->setFixedSize(1, classic ? 42 : 34);
                btn_row->addWidget(idiv);
            }
            const auto& c = sg.cmds[ci];
            const QString id = QString::fromLatin1(c.id);
            const QString title = tr_ ? tr_->t(c.key, QString::fromLatin1(c.fallback)) : QString::fromLatin1(c.fallback);
            const QString sc = shortcuts_.value(id);

            auto* btn = new QPushButton(title, page);
            btn->setObjectName(QStringLiteral("ribbonItem"));
            btn->setProperty("density", density_);
            btn->setCursor(Qt::PointingHandCursor);
            btn->setToolTip(sc.isEmpty() ? title : QStringLiteral("%1 (%2)").arg(title, sc));

            auto* inner = new QVBoxLayout(btn);
            inner->setContentsMargins(4, 4, 4, 4);
            inner->setSpacing(3);

            auto* icon_lbl = new QLabel(btn);
            icon_lbl->setAttribute(Qt::WA_TransparentForMouseEvents, true);
            icon_lbl->setAlignment(Qt::AlignCenter);
            const int icon_px = classic ? 20 : 16;
            icon_lbl->setFixedHeight(classic ? 20 : 18);
            icon_lbl->setPixmap(IconRegistry::svg_pixmap(IconRegistry::command_icon_name(id), icon_px));
            inner->addWidget(icon_lbl);

            auto* title_lbl = new QLabel(title, btn);
            title_lbl->setObjectName(QStringLiteral("ribbonItemLabel"));
            title_lbl->setAttribute(Qt::WA_TransparentForMouseEvents, true);
            title_lbl->setAlignment(Qt::AlignCenter);
            title_lbl->setWordWrap(true);
            inner->addWidget(title_lbl);

            if (classic && !sc.isEmpty()) {
                auto* sc_lbl = new QLabel(sc, btn);
                sc_lbl->setObjectName(QStringLiteral("ribbonGroupLabel"));
                sc_lbl->setAttribute(Qt::WA_TransparentForMouseEvents, true);
                sc_lbl->setAlignment(Qt::AlignCenter);
                inner->addWidget(sc_lbl);
            }

            connect(btn, &QPushButton::clicked, this, [this, id]() {
                emit command_clicked(id);
            });
            btn_row->addWidget(btn);
        }

        sg_box->addLayout(btn_row);
        auto* cap = new QLabel(tr_ ? tr_->t(sg.key, QString::fromLatin1(sg.fallback)) : QString::fromLatin1(sg.fallback), page);
        cap->setObjectName(QStringLiteral("ribbonGroupLabel"));
        cap->setAlignment(Qt::AlignCenter);
        sg_box->addWidget(cap);
        row->addLayout(sg_box);
    }

    row->addStretch(1);
    scroll->setWidget(page);
    pages_.push_back(page);
    scroll_areas_.push_back(scroll);
    return scroll;
}

void Ribbon::rebuild() {
    const int prev_tab = std::max(0, tabs_->currentIndex());
    while (tabs_->count() > 0) {
        QWidget* w = tabs_->widget(0);
        tabs_->removeTab(0);
        w->deleteLater();
    }
    scroll_areas_.clear();
    pages_.clear();

    auto tr_tab = [this](const char* key, const char* fb) {
        return tr_ ? tr_->t(key, QString::fromLatin1(fb)) : QString::fromLatin1(fb);
    };

    // Exact 4 canonical tabs & 13 subgroups from ribbon_placement.py
    tabs_->addTab(build_tab_page({
        {"ribbon.groupClipboard", "Clipboard", {
            {"file.copy", "commands.copy", "Copy"},
            {"file.cut", "commands.cut", "Cut"},
            {"file.paste", "commands.paste", "Paste"},
            {"file.copyPath", "commands.copyPath", "Copy Path"},
        }},
        {"ribbon.groupOrganize", "Organize", {
            {"file.rename", "commands.rename", "Rename"},
            {"file.trash", "commands.trash", "Trash"},
            {"file.delete", "commands.deletePermanent", "Delete"},
            {"file.properties", "commands.properties", "Properties"},
            {"file.selectAll", "commands.selectAll", "Select All"},
            {"file.invertSelection", "commands.invertSelection", "Invert"},
            {"nav.bookmarkCurrent", "commands.bookmarkCurrent", "Bookmark"},
        }},
        {"ribbon.groupNew", "New", {
            {"file.newFolder", "commands.newFolder", "New Folder"},
            {"file.newFile", "commands.newFile", "New File"},
            {"file.newWindow", "commands.newWindow", "New Window"},
        }},
    }), tr_tab("ribbon.home", "Home"));

    tabs_->addTab(build_tab_page({
        {"ribbon.groupLayout", "Layout", {
            {"view.list", "commands.viewList", "List"},
            {"view.grid", "commands.viewGrid", "Grid"},
            {"view.columns", "commands.viewColumns", "Columns"},
            {"view.details", "commands.viewDetails", "Details"},
            {"view.tree", "commands.viewTree", "Tree"},
        }},
        {"ribbon.groupShow", "Show", {
            {"view.hidden", "commands.toggleHidden", "Hidden"},
            {"refresh", "commands.refresh", "Refresh"},
            {"tools.sidebar", "commands.toggleSidebar", "Sidebar"},
            {"app.fullscreen", "commands.fullscreen", "Fullscreen"},
        }},
        {"ribbon.groupSort", "Sort", {
            {"sort.name", "col.name", "Name"},
            {"sort.size", "col.size", "Size"},
            {"sort.modified", "col.modified", "Modified"},
            {"sort.order", "ribbon.sortOrder", "Order"},
        }},
    }), tr_tab("ribbon.view", "View"));

    tabs_->addTab(build_tab_page({
        {"ribbon.groupSplit", "Split", {
            {"split.vertical", "commands.splitRight", "Split Right"},
            {"split.horizontal", "commands.splitDown", "Split Down"},
            {"pane.close", "commands.closePane", "Close Pane"},
        }},
        {"ribbon.groupManage", "Manage", {
            {"tab.new", "commands.newTab", "New Tab"},
            {"tab.close", "commands.closeTab", "Close Tab"},
            {"pane.next", "commands.nextPane", "Next Pane"},
            {"pane.swap", "commands.swapPanes", "Swap"},
        }},
        {"ribbon.groupNavigate", "Navigate", {
            {"nav.up", "commands.goUp", "Up"},
            {"nav.back", "commands.back", "Back"},
            {"nav.forward", "commands.forward", "Forward"},
            {"nav.home", "commands.goHome", "Home"},
        }},
    }), tr_tab("ribbon.panes", "Panes"));

    tabs_->addTab(build_tab_page({
        {"ribbon.groupSearch", "Search", {
            {"tools.search", "commands.search", "Search"},
            {"tools.globalFinder", "commands.globalFinder", "Find"},
        }},
        {"ribbon.groupBatch", "Batch", {
            {"file.batchRename", "commands.batchRename", "Batch Rename"},
            {"file.undo", "commands.undo", "Undo"},
            {"file.redo", "commands.redo", "Redo"},
        }},
        {"ribbon.groupInfo", "Info", {
            {"file.properties", "commands.properties", "Properties"},
            {"tools.quicklook", "commands.quicklook", "Preview"},
        }},
        {"ribbon.groupExternal", "External", {
            {"tools.terminal", "commands.toggleTerminal", "Terminal"},
            {"toggle_transfers", "commands.transfers", "Transfers"},
            {"file.openEditor", "commands.openEditor", "Editor"},
            {"tools.hash", "commands.hash", "SHA-256"},
            {"tools.compress", "commands.compress", "Compress"},
            {"gvfs.connect", "commands.connectServer", "Server"},
        }},
    }), tr_tab("ribbon.tools", "Tools"));

    if (prev_tab < tabs_->count()) tabs_->setCurrentIndex(prev_tab);
    update_metrics();
    emit tabs_changed();
}

void Ribbon::update_metrics() {
    if (updating_metrics_) return;
    updating_metrics_ = true;

    const bool classic = (density_ == QStringLiteral("classic"));
    const int min_body = classic ? 98 : 82;
    const int max_body = classic ? 126 : 110;
    const int sb_ext = style()->pixelMetric(QStyle::PM_ScrollBarExtent, nullptr, this);

    int h = min_body;
    const int avail_w = std::max(1, width());
    for (size_t i = 0; i < pages_.size(); ++i) {
        const QSize hint = pages_[i]->sizeHint();
        int needed = hint.height();
        if (hint.width() > avail_w) needed += sb_ext;
        h = std::max(h, needed);
    }
    h = std::clamp(h, min_body, max_body);
    for (auto* sa : scroll_areas_) sa->setFixedHeight(h);
    tabs_->setFixedHeight(h);
    setFixedHeight(h + 1);
    updating_metrics_ = false;
}

void Ribbon::resizeEvent(QResizeEvent* event) {
    QWidget::resizeEvent(event);
    update_metrics();
}

} // namespace sucuri
