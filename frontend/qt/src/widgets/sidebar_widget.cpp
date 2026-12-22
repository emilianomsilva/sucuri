#include "widgets/sidebar_widget.hpp"
#include "core/icon_registry.hpp"

#include <QDir>
#include <QEvent>
#include <QHBoxLayout>
#include <QListWidget>
#include <QMenu>
#include <QMouseEvent>
#include <QPushButton>
#include <QScrollArea>
#include <QStandardPaths>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

class SidebarResizeHandle : public QWidget {
public:
    explicit SidebarResizeHandle(QWidget* parent = nullptr) : QWidget(parent) {
        setObjectName(QStringLiteral("sidebarResizeHandle"));
        setAttribute(Qt::WA_StyledBackground, true);
        setFixedWidth(5);
        setSizePolicy(QSizePolicy::Fixed, QSizePolicy::Expanding);
        setCursor(Qt::SplitHCursor);
        setToolTip(QStringLiteral("Drag to resize sidebar"));
    }

    std::function<void(int)> on_drag_delta;
    std::function<void()> on_drag_finished;

protected:
    void mousePressEvent(QMouseEvent* e) override {
        if (e->button() == Qt::LeftButton) {
            dragging_ = true;
            last_x_ = e->globalPosition().toPoint().x();
            e->accept();
        }
    }
    void mouseMoveEvent(QMouseEvent* e) override {
        if (dragging_) {
            const int x = e->globalPosition().toPoint().x();
            const int dx = x - last_x_;
            last_x_ = x;
            if (on_drag_delta && dx != 0) on_drag_delta(dx);
            e->accept();
        }
    }
    void mouseReleaseEvent(QMouseEvent* e) override {
        if (dragging_) {
            dragging_ = false;
            if (on_drag_finished) on_drag_finished();
            e->accept();
        }
    }

private:
    bool dragging_ = false;
    int last_x_ = 0;
};

namespace {
constexpr int kPathRole = Qt::UserRole;
constexpr int kIconKeyRole = Qt::UserRole + 1;
constexpr int kMountableRole = Qt::UserRole + 2;
constexpr int kListRowHeight = 26;
constexpr int kListRowPad = 6;
constexpr int kMinListHeight = 36;

QString place_icon_name(const QString& key, const QString& path) {
    if (key == QStringLiteral("home")) return QStringLiteral("home");
    if (key == QStringLiteral("desktop")) return QStringLiteral("monitor");
    if (key == QStringLiteral("documents")) return QStringLiteral("fileText");
    if (key == QStringLiteral("downloads")) return QStringLiteral("download");
    if (key == QStringLiteral("pictures")) return QStringLiteral("image");
    if (key == QStringLiteral("videos")) return QStringLiteral("fileVideo");
    if (key == QStringLiteral("music")) return QStringLiteral("fileAudio");
    if (key == QStringLiteral("trash") || path.startsWith(QStringLiteral("trash://"))) return QStringLiteral("trash");
    if (key == QStringLiteral("recent") || path.startsWith(QStringLiteral("recent://"))) return QStringLiteral("clock");
    if (key == QStringLiteral("starred") || path.startsWith(QStringLiteral("starred://"))) return QStringLiteral("star");
    if (key == QStringLiteral("bookmarks") || path.startsWith(QStringLiteral("bookmarks://"))) return QStringLiteral("folder");
    if (key == QStringLiteral("computer") || key == QStringLiteral("root") || path == QStringLiteral("/")) return QStringLiteral("hardDrive");
    return QStringLiteral("folder");
}
} // namespace

SidebarWidget::SidebarWidget(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setObjectName(QStringLiteral("sidebar"));
    setAttribute(Qt::WA_StyledBackground, true);
    setFixedWidth(208);

    outer_layout_ = new QHBoxLayout(this);
    outer_layout_->setContentsMargins(0, 0, 0, 0);
    outer_layout_->setSpacing(0);

    scroll_ = new QScrollArea(this);
    scroll_->setObjectName(QStringLiteral("sidebarScroll"));
    scroll_->setFrameShape(QFrame::NoFrame);
    scroll_->setWidgetResizable(true);
    scroll_->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    scroll_->viewport()->installEventFilter(this);

    content_ = new QWidget(scroll_);
    content_->setObjectName(QStringLiteral("sidebarContent"));
    auto* vlay = new QVBoxLayout(content_);
    vlay->setContentsMargins(6, 6, 6, 6);
    vlay->setSpacing(8);

    places_sec_ = create_section(QStringLiteral("places"), QStringLiteral("sidebar.places"), QStringLiteral("Places"), vlay);
    bookmarks_sec_ = create_section(QStringLiteral("bookmarks"), QStringLiteral("sidebar.bookmarks"), QStringLiteral("Bookmarks"), vlay);
    drives_sec_ = create_section(QStringLiteral("drives"), QStringLiteral("sidebar.drives"), QStringLiteral("Drives"), vlay);
    drives_sec_.list->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(drives_sec_.list, &QListWidget::customContextMenuRequested, this, &SidebarWidget::show_drive_context_menu);

    // Bookmarks drag-and-drop reordering & context menu
    bookmarks_sec_.list->setDragEnabled(true);
    bookmarks_sec_.list->setAcceptDrops(true);
    bookmarks_sec_.list->setDragDropMode(QAbstractItemView::InternalMove);
    bookmarks_sec_.list->setDefaultDropAction(Qt::MoveAction);
    bookmarks_sec_.list->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(bookmarks_sec_.list, &QListWidget::customContextMenuRequested, this, &SidebarWidget::show_bookmark_context_menu);
    connect(bookmarks_sec_.list->model(), &QAbstractItemModel::rowsMoved, this, [this]() {
        QStringList order;
        for (int i = 0; i < bookmarks_sec_.list->count(); ++i) {
            order.append(bookmarks_sec_.list->item(i)->data(kPathRole).toString());
        }
        emit bookmarks_reordered(order);
    });
    connect(bookmarks_sec_.list, &QListWidget::itemChanged, this, [this](QListWidgetItem* item) {
        if (!editing_bookmark_ || !item) return;
        editing_bookmark_ = false;
        item->setFlags(item->flags() & ~Qt::ItemIsEditable);
        const QString path = item->data(kPathRole).toString();
        const QString lbl = item->text().trimmed();
        if (!path.isEmpty() && !lbl.isEmpty()) {
            emit bookmark_renamed(path, lbl);
        }
    });

    connect_btn_ = new QPushButton(this);
    connect_btn_->setProperty("flat", true);
    connect_btn_->setCursor(Qt::PointingHandCursor);
    connect_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("globe"), 14));
    connect(connect_btn_, &QPushButton::clicked, this, &SidebarWidget::connect_server_requested);
    vlay->addWidget(connect_btn_);
    vlay->addStretch(1);

    scroll_->setWidget(content_);

    resize_handle_ = new SidebarResizeHandle(this);
    resize_handle_->on_drag_delta = [this](int dx) {
        const int signed_dx = (sidebar_pos_ == QStringLiteral("right")) ? -dx : dx;
        set_sidebar_width(width() + signed_dx);
    };
    resize_handle_->on_drag_finished = [this]() {
        emit width_changed(width());
    };

    outer_layout_->addWidget(scroll_, 1);
    outer_layout_->addWidget(resize_handle_);

    // Default places fallback until backend pushes system.places
    set_places({
        {QStringLiteral("home"), QStringLiteral("Home"), QDir::homePath()},
        {QStringLiteral("desktop"), QStringLiteral("Desktop"), QStandardPaths::writableLocation(QStandardPaths::DesktopLocation)},
        {QStringLiteral("documents"), QStringLiteral("Documents"), QStandardPaths::writableLocation(QStandardPaths::DocumentsLocation)},
        {QStringLiteral("downloads"), QStringLiteral("Downloads"), QStandardPaths::writableLocation(QStandardPaths::DownloadLocation)},
        {QStringLiteral("starred"), QStringLiteral("Starred"), QStringLiteral("starred://")},
        {QStringLiteral("recent"), QStringLiteral("Recent"), QStringLiteral("recent://")},
        {QStringLiteral("trash"), QStringLiteral("Trash"), QStringLiteral("trash://")},
    });
    retranslate();
}

SidebarWidget::Section SidebarWidget::create_section(
    const QString& id, const QString& title_key, const QString& fb, QVBoxLayout* parent_layout
) {
    Section sec;
    sec.id = id;
    sec.title_key = title_key;
    sec.fallback_title = fb;

    auto* box = new QVBoxLayout();
    box->setContentsMargins(0, 0, 0, 0);
    box->setSpacing(4);

    sec.header = new QPushButton(content_);
    sec.header->setObjectName(QStringLiteral("sidebarSectionHeader"));
    sec.header->setFlat(true);
    sec.header->setCheckable(true);
    sec.header->setChecked(true);
    sec.header->setCursor(Qt::PointingHandCursor);

    sec.list = new QListWidget(content_);
    sec.list->setFrameShape(QFrame::NoFrame);
    sec.list->setIconSize(QSize(14, 14));
    sec.list->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    sec.list->setUniformItemSizes(true);

    box->addWidget(sec.header);
    box->addWidget(sec.list);
    parent_layout->addLayout(box);

    connect(sec.header, &QPushButton::toggled, this, [this, id](bool checked) {
        auto update_sec = [&](Section& s) {
            if (s.id != id) return;
            s.expanded = checked;
            s.list->setVisible(checked);
            update_header_text(s);
        };
        update_sec(places_sec_);
        update_sec(bookmarks_sec_);
        update_sec(drives_sec_);
        layout_sections();

        QStringList collapsed;
        if (!places_sec_.expanded) collapsed.append(places_sec_.id);
        if (!bookmarks_sec_.expanded) collapsed.append(bookmarks_sec_.id);
        if (!drives_sec_.expanded) collapsed.append(drives_sec_.id);
        emit collapsed_sections_changed(collapsed);
    });

    connect(sec.list, &QListWidget::itemClicked, this, [this, id](QListWidgetItem* item) {
        if (!item) return;
        const QString p = item->data(kPathRole).toString();
        if (p.isEmpty()) return;
        if (id == QStringLiteral("drives") && item->data(kMountableRole).toBool()) {
            emit mount_requested(p);
            return;
        }
        emit location_selected(p);
    });

    update_header_text(sec);
    return sec;
}

void SidebarWidget::update_header_text(Section& s) {
    const QString label = tr_ ? tr_->t(s.title_key.toUtf8().constData(), s.fallback_title) : s.fallback_title;
    s.header->setText(QStringLiteral("%1 %2").arg(s.expanded ? QStringLiteral("▾") : QStringLiteral("▸"), label));
}

void SidebarWidget::set_places(const std::vector<PlaceItem>& places) {
    places_sec_.list->clear();
    for (const auto& p : places) {
        if (p.path.isEmpty()) continue;
        const QString icon_name = place_icon_name(p.key, p.path);
        const QString lbl = p.label.isEmpty() ? p.key : p.label;
        auto* item = new QListWidgetItem(IconRegistry::svg_icon(icon_name, 14), lbl, places_sec_.list);
        item->setSizeHint(QSize(0, kListRowHeight));
        item->setData(kPathRole, p.path);
        item->setData(kIconKeyRole, icon_name);
        item->setToolTip(p.path);
    }
    layout_sections();
}

void SidebarWidget::set_bookmarks(const std::vector<BookmarkItem>& bookmarks) {
    bookmarks_sec_.list->clear();
    for (const auto& b : bookmarks) {
        if (b.path.isEmpty()) continue;
        const QString lbl = b.label.isEmpty() ? QFileInfo(b.path).fileName() : b.label;
        auto* item = new QListWidgetItem(IconRegistry::svg_icon(QStringLiteral("folder"), 14), lbl.isEmpty() ? b.path : lbl, bookmarks_sec_.list);
        item->setSizeHint(QSize(0, kListRowHeight));
        item->setData(kPathRole, b.path);
        item->setData(kIconKeyRole, QStringLiteral("folder"));
        item->setToolTip(b.path);
    }
    layout_sections();
}

void SidebarWidget::set_drives(const std::vector<DriveItem>& drives) {
    drives_ = drives;
    rebuild_drives_list();
}

void SidebarWidget::set_mountable(const std::vector<DriveItem>& devices) {
    mountable_ = devices;
    rebuild_drives_list();
}

void SidebarWidget::rebuild_drives_list() {
    drives_sec_.list->clear();
    auto addItem = [this](const DriveItem& d, bool mountable) {
        if (d.path.isEmpty()) return;
        const QString label = d.name.isEmpty() ? d.path : d.name;
        const QString icon = mountable ? QStringLiteral("hardDrive") : QStringLiteral("hardDrive");
        auto* item = new QListWidgetItem(IconRegistry::svg_icon(icon, 14), label, drives_sec_.list);
        item->setSizeHint(QSize(0, kListRowHeight));
        item->setData(kPathRole, d.path);
        item->setData(kIconKeyRole, icon);
        item->setData(kMountableRole, mountable);
        if (mountable) {
            item->setToolTip(QStringLiteral("%1\nClick to mount").arg(d.path));
        } else if (d.total_bytes > 0) {
            const double free_gb = static_cast<double>(d.free_bytes) / 1e9;
            const double tot_gb = static_cast<double>(d.total_bytes) / 1e9;
            item->setToolTip(QStringLiteral("%1\n%2\n%3 / %4 GB free")
                .arg(d.name, d.path)
                .arg(free_gb, 0, 'f', 1)
                .arg(tot_gb, 0, 'f', 1));
        } else {
            item->setToolTip(d.path);
        }
    };
    for (const auto& d : drives_) addItem(d, false);
    for (const auto& d : mountable_) addItem(d, true);
    layout_sections();
}

void SidebarWidget::show_drive_context_menu(const QPoint& pos) {
    QListWidgetItem* item = drives_sec_.list->itemAt(pos);
    if (!item) return;
    const QString path = item->data(kPathRole).toString();
    const bool mountable = item->data(kMountableRole).toBool();
    if (path.isEmpty()) return;
    QMenu menu(this);
    if (mountable) {
        menu.addAction(QStringLiteral("Mount"), this, [this, path]() { emit mount_requested(path); });
    } else {
        menu.addAction(QStringLiteral("Unmount"), this, [this, path]() { emit unmount_requested(path); });
        menu.addAction(QStringLiteral("Eject"), this, [this, path]() { emit eject_requested(path); });
    }
    menu.exec(drives_sec_.list->mapToGlobal(pos));
}

void SidebarWidget::set_collapsed_sections(const QStringList& ids) {
    auto apply = [&](Section& s) {
        const bool exp = !ids.contains(s.id);
        s.expanded = exp;
        s.header->blockSignals(true);
        s.header->setChecked(exp);
        s.header->blockSignals(false);
        s.list->setVisible(exp);
        update_header_text(s);
    };
    apply(places_sec_);
    apply(bookmarks_sec_);
    apply(drives_sec_);
    layout_sections();
}

void SidebarWidget::set_handle_edge(const QString& side) {
    sidebar_pos_ = (side == QStringLiteral("right")) ? QStringLiteral("right") : QStringLiteral("left");
    outer_layout_->removeWidget(resize_handle_);
    if (sidebar_pos_ == QStringLiteral("right")) {
        outer_layout_->insertWidget(0, resize_handle_);
    } else {
        outer_layout_->addWidget(resize_handle_);
    }
}

void SidebarWidget::set_sidebar_width(int width_px) {
    setFixedWidth(std::clamp(width_px, 144, 480));
}

void SidebarWidget::refresh_icons() {
    auto refresh_list = [](QListWidget* lw) {
        for (int i = 0; i < lw->count(); ++i) {
            auto* it = lw->item(i);
            const QString icon = it->data(kIconKeyRole).toString();
            if (!icon.isEmpty()) it->setIcon(IconRegistry::svg_icon(icon, 14));
        }
    };
    refresh_list(places_sec_.list);
    refresh_list(bookmarks_sec_.list);
    refresh_list(drives_sec_.list);
    connect_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("globe"), 14));
}

void SidebarWidget::retranslate() {
    update_header_text(places_sec_);
    update_header_text(bookmarks_sec_);
    update_header_text(drives_sec_);
    connect_btn_->setText(tr_ ? tr_->t("sidebar.connectServer", QStringLiteral("Connect to Server…")) : QStringLiteral("Connect to Server…"));
}

void SidebarWidget::show_bookmark_context_menu(const QPoint& pos) {
    QListWidgetItem* item = bookmarks_sec_.list->itemAt(pos);
    if (!item) return;
    QMenu menu(this);
    menu.addAction(tr_ ? tr_->t("menu.favoriteRename", QStringLiteral("Rename bookmark")) : QStringLiteral("Rename bookmark"),
                   this, [this, item]() {
        editing_bookmark_ = true;
        item->setFlags(item->flags() | Qt::ItemIsEditable);
        bookmarks_sec_.list->editItem(item);
    });
    menu.addAction(tr_ ? tr_->t("menu.bookmarkRemove", QStringLiteral("Remove bookmark")) : QStringLiteral("Remove bookmark"),
                   this, [this, item]() {
        const QString p = item->data(kPathRole).toString();
        delete bookmarks_sec_.list->takeItem(bookmarks_sec_.list->row(item));
        layout_sections();
        emit bookmark_removed(p);
    });
    menu.exec(bookmarks_sec_.list->mapToGlobal(pos));
}

void SidebarWidget::layout_sections() {
    if (relayouting_) return;
    relayouting_ = true;

    Section* secs[] = {&places_sec_, &bookmarks_sec_, &drives_sec_};
    std::vector<Section*> expanded;
    std::vector<int> naturals;
    int natural_sum = 0;
    for (auto* s : secs) {
        if (!s->expanded) continue;
        expanded.push_back(s);
        const int n = std::max(kMinListHeight, s->list->count() * kListRowHeight + kListRowPad);
        naturals.push_back(n);
        natural_sum += n;
    }

    const int vp_h = scroll_->viewport()->height();
    const int overhead = 3 * 30 + 36 + 44; // 3 headers + connect btn + margins/spacings
    const int budget = vp_h - overhead;

    if (expanded.empty()) {
        relayouting_ = false;
        return;
    }
    if (vp_h <= 0 || budget >= natural_sum) {
        for (size_t i = 0; i < expanded.size(); ++i) {
            expanded[i]->list->setFixedHeight(naturals[i]);
        }
    } else if (budget <= static_cast<int>(expanded.size()) * kMinListHeight) {
        for (auto* s : expanded) s->list->setFixedHeight(kMinListHeight);
    } else {
        // Water-filling proportional allocation matching sidebar_layout.py
        std::vector<int> alloc(expanded.size(), 0);
        std::vector<bool> pinned(expanded.size(), false);
        int rem_budget = budget;
        bool changed = true;
        while (changed) {
            changed = false;
            int rem_nat = 0;
            for (size_t i = 0; i < expanded.size(); ++i) {
                if (!pinned[i]) rem_nat += naturals[i];
            }
            if (rem_nat <= 0) break;
            for (size_t i = 0; i < expanded.size(); ++i) {
                if (pinned[i]) continue;
                const int share = static_cast<int>(static_cast<double>(rem_budget) * naturals[i] / rem_nat);
                if (share < kMinListHeight) {
                    alloc[i] = kMinListHeight;
                    pinned[i] = true;
                    rem_budget -= kMinListHeight;
                    changed = true;
                } else {
                    alloc[i] = share;
                }
            }
        }
        for (size_t i = 0; i < expanded.size(); ++i) {
            expanded[i]->list->setFixedHeight(std::max(kMinListHeight, alloc[i]));
        }
    }
    relayouting_ = false;
}

bool SidebarWidget::eventFilter(QObject* obj, QEvent* event) {
    if (obj == scroll_->viewport() && event->type() == QEvent::Resize) {
        layout_sections();
    }
    return QWidget::eventFilter(obj, event);
}

void SidebarWidget::resizeEvent(QResizeEvent* event) {
    QWidget::resizeEvent(event);
    layout_sections();
}

} // namespace sucuri
