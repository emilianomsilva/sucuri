#include "explorer/explorer_pane.hpp"
#include "core/format.hpp"
#include "core/icon_registry.hpp"
#include "widgets/breadcrumbs_bar.hpp"

#include <QApplication>
#include <QClipboard>
#include <QCompleter>
#include <QDir>
#include <QDragEnterEvent>
#include <QDragLeaveEvent>
#include <QDragMoveEvent>
#include <QDropEvent>
#include <QFileInfo>
#include <QFontMetrics>
#include <QFrame>
#include <QHBoxLayout>
#include <QHeaderView>
#include <QJsonArray>
#include <QKeyEvent>
#include <QLabel>
#include <QLineEdit>
#include <QListView>
#include <QMenu>
#include <QMimeData>
#include <QMouseEvent>
#include <QPushButton>
#include <QRegularExpression>
#include <QRubberBand>
#include <QScrollBar>
#include <QSplitter>
#include <QStackedWidget>
#include <QStandardItemModel>
#include <QStringListModel>
#include <QTimer>
#include <QTreeView>
#include <QVBoxLayout>
#include <QWheelEvent>
#include <algorithm>
#include <cmath>

namespace sucuri {

namespace {
bool is_archive_path(const QString& path) {
    const QString l = path.toLower();
    return l.endsWith(QStringLiteral(".zip")) || l.endsWith(QStringLiteral(".tar")) ||
           l.endsWith(QStringLiteral(".tar.gz")) || l.endsWith(QStringLiteral(".tgz")) ||
           l.endsWith(QStringLiteral(".tar.xz")) || l.endsWith(QStringLiteral(".txz")) ||
           l.endsWith(QStringLiteral(".tar.bz2")) || l.endsWith(QStringLiteral(".7z"));
}

bool is_image_path(const QString& path) {
    return IconRegistry::kind_for_name(QFileInfo(path).fileName(), false) == QStringLiteral("image");
}

int column_default_width(const QString& id) {
    if (id == QStringLiteral("name")) return 280;
    if (id == QStringLiteral("size")) return 90;
    if (id == QStringLiteral("modified") || id == QStringLiteral("created") || id == QStringLiteral("accessed")) return 145;
    if (id == QStringLiteral("type")) return 120;
    if (id == QStringLiteral("owner") || id == QStringLiteral("group") || id == QStringLiteral("permissions")) return 110;
    return 150;
}
} // namespace

ExplorerPane::ExplorerPane(const QString& pane_id, const QString& tab_id, Translator* translator, QWidget* parent)
    : QWidget(parent), pane_id_(pane_id), tab_id_(tab_id), tr_(translator) {
    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(0, 0, 0, 0);
    root->setSpacing(0);

    model_ = new ExplorerModel(this);
    connect(model_, &ExplorerModel::rename_committed, this, &ExplorerPane::rename_committed);
    connect(model_, &ExplorerModel::load_finished, this, [this]() {
        filter_count_lbl_->setText(QStringLiteral("%1/%2").arg(model_->visible_entry_count()).arg(model_->total_entry_count()));
        if (view_mode_ == QStringLiteral("columns")) populate_columns_view();
        else if (view_mode_ == QStringLiteral("tree")) populate_tree_view();
    });

    setup_address_bar();
    setup_views();
    setup_status_bar();

    toast_timer_.setSingleShot(true);
    connect(&toast_timer_, &QTimer::timeout, this, [this]() {
        active_toast_.clear();
        update_status_bar();
    });

    marquee_scroll_timer_.setInterval(50);
    connect(&marquee_scroll_timer_, &QTimer::timeout, this, &ExplorerPane::marquee_autoscroll_tick);

    hover_open_timer_.setSingleShot(true);
    hover_open_timer_.setInterval(1000);
    connect(&hover_open_timer_, &QTimer::timeout, this, [this]() {
        if (!hover_open_path_.isEmpty()) {
            const QString p = hover_open_path_;
            hover_open_path_.clear();
            navigate_to(p, true);
        }
    });

    apply_settings(Settings::defaults());
}

void ExplorerPane::setup_address_bar() {
    auto* bar = new QFrame(this);
    bar->setObjectName(QStringLiteral("paneAddressBar"));
    bar->setFixedHeight(36);

    auto* row = new QHBoxLayout(bar);
    row->setContentsMargins(8, 2, 8, 2);
    row->setSpacing(2);

    auto mk_btn = [bar](const QString& icon, const QString& tip, int w = 24, int h = 24) {
        auto* b = new QPushButton(bar);
        b->setProperty("flat", true);
        b->setProperty("iconOnly", true);
        b->setFixedSize(w, h);
        b->setCursor(Qt::PointingHandCursor);
        b->setIconSize(QSize(14, 14));
        b->setIcon(IconRegistry::svg_icon(icon, 14));
        b->setToolTip(tip);
        return b;
    };

    back_btn_ = mk_btn(QStringLiteral("chevronLeft"), QStringLiteral("Back (Alt+Left)"));
    fwd_btn_ = mk_btn(QStringLiteral("chevronRight"), QStringLiteral("Forward (Alt+Right)"));
    up_btn_ = mk_btn(QStringLiteral("arrowUp"), QStringLiteral("Up (Alt+Up)"));
    fav_btn_ = mk_btn(QStringLiteral("star"), QStringLiteral("Bookmark current folder (Ctrl+D)"));
    copy_path_btn_ = mk_btn(QStringLiteral("link"), QStringLiteral("Copy path"));

    connect(back_btn_, &QPushButton::clicked, this, &ExplorerPane::go_back);
    connect(fwd_btn_, &QPushButton::clicked, this, &ExplorerPane::go_forward);
    connect(up_btn_, &QPushButton::clicked, this, &ExplorerPane::go_up);
    connect(fav_btn_, &QPushButton::clicked, this, [this]() {
        if (current_path_.isEmpty()) return;
        emit favorite_toggled(current_path_, !favorited_);
    });
    connect(copy_path_btn_, &QPushButton::clicked, this, [this]() {
        if (!current_path_.isEmpty()) {
            QApplication::clipboard()->setText(current_path_);
            show_toast(tr_ ? tr_->t("toast.pathCopied", QStringLiteral("Path copied")) : QStringLiteral("Path copied"));
        }
    });

    address_stack_ = new QStackedWidget(bar);

    // Page 0: Breadcrumbs
    breadcrumbs_ = new BreadcrumbsBar(address_stack_);
    connect(breadcrumbs_, &BreadcrumbsBar::path_selected, this, [this](const QString& p) { navigate_to(p, true); });
    connect(breadcrumbs_, &BreadcrumbsBar::edit_requested, this, &ExplorerPane::focus_address_bar);

    // Page 1: Path edit
    address_edit_ = new QLineEdit(address_stack_);
    address_edit_->setObjectName(QStringLiteral("addressEdit"));
    address_edit_->setPlaceholderText(QStringLiteral("Path"));
    completer_model_ = new QStringListModel(this);
    completer_ = new QCompleter(completer_model_, this);
    completer_->setCaseSensitivity(Qt::CaseInsensitive);
    address_edit_->setCompleter(completer_);
    address_edit_->installEventFilter(this);
    connect(address_edit_, &QLineEdit::returnPressed, this, [this]() {
        const QString p = address_edit_->text().trimmed();
        address_stack_->setCurrentIndex(0);
        if (!p.isEmpty()) navigate_to(p, true);
    });
    connect(address_edit_, &QLineEdit::textEdited, this, [this](const QString& txt) {
        QDir d(QFileInfo(txt).path());
        if (d.exists()) {
            QStringList paths;
            for (const QString& sub : d.entryList(QDir::Dirs | QDir::NoDotAndDotDot)) {
                paths.append(d.filePath(sub));
            }
            completer_model_->setStringList(paths);
        }
    });

    // Page 2: Inline filter bar
    auto* filter_wrap = new QWidget(address_stack_);
    auto* flay = new QHBoxLayout(filter_wrap);
    flay->setContentsMargins(0, 0, 0, 0);
    flay->setSpacing(4);
    auto* ficon = new QLabel(filter_wrap);
    ficon->setPixmap(IconRegistry::svg_pixmap(QStringLiteral("search"), 13));
    filter_edit_ = new QLineEdit(filter_wrap);
    filter_edit_->setPlaceholderText(QStringLiteral("Filter…"));
    filter_edit_->installEventFilter(this);
    filter_count_lbl_ = new QLabel(QStringLiteral("0/0"), filter_wrap);
    filter_count_lbl_->setObjectName(QStringLiteral("ribbonGroupLabel"));
    auto* fclose_btn = mk_btn(QStringLiteral("x"), QStringLiteral("Close filter (Esc)"));
    connect(fclose_btn, &QPushButton::clicked, this, &ExplorerPane::close_filter_bar);
    connect(filter_edit_, &QLineEdit::textChanged, this, [this](const QString& q) {
        model_->set_filter(q);
        filter_count_lbl_->setText(QStringLiteral("%1/%2").arg(model_->visible_entry_count()).arg(model_->total_entry_count()));
    });
    flay->addWidget(ficon);
    flay->addWidget(filter_edit_, 1);
    flay->addWidget(filter_count_lbl_);
    flay->addWidget(fclose_btn);

    address_stack_->addWidget(breadcrumbs_);
    address_stack_->addWidget(address_edit_);
    address_stack_->addWidget(filter_wrap);

    filter_toggle_btn_ = mk_btn(QStringLiteral("search"), QStringLiteral("Filter (/)"));
    connect(filter_toggle_btn_, &QPushButton::clicked, this, &ExplorerPane::open_filter_bar);

    view_mode_btn_ = mk_btn(QStringLiteral("list"), QStringLiteral("View mode"), 28, 24);
    connect(view_mode_btn_, &QPushButton::clicked, this, [this]() {
        QMenu menu(this);
        const std::vector<std::pair<QString, QString>> modes = {
            {QStringLiteral("list"), QStringLiteral("List")},
            {QStringLiteral("details"), QStringLiteral("Details")},
            {QStringLiteral("grid"), QStringLiteral("Grid")},
            {QStringLiteral("columns"), QStringLiteral("Columns")},
            {QStringLiteral("tree"), QStringLiteral("Tree")},
        };
        for (const auto& [id, label] : modes) {
            QAction* a = menu.addAction(label);
            a->setCheckable(true);
            a->setChecked(view_mode_ == id);
            connect(a, &QAction::triggered, this, [this, id]() { set_view_mode(id); });
        }
        menu.exec(view_mode_btn_->mapToGlobal(QPoint(0, view_mode_btn_->height())));
    });

    close_pane_btn_ = mk_btn(QStringLiteral("x"), QStringLiteral("Close pane"));
    close_pane_btn_->setObjectName(QStringLiteral("paneCloseButton"));
    connect(close_pane_btn_, &QPushButton::clicked, this, [this]() {
        emit close_pane_requested(pane_id_);
    });

    row->addWidget(back_btn_);
    row->addWidget(fwd_btn_);
    row->addWidget(up_btn_);
    row->addWidget(fav_btn_);
    row->addWidget(copy_path_btn_);
    row->addWidget(address_stack_, 1);
    row->addWidget(filter_toggle_btn_);
    row->addWidget(view_mode_btn_);
    row->addWidget(close_pane_btn_);

    qobject_cast<QVBoxLayout*>(layout())->addWidget(bar);
}

void ExplorerPane::setup_views() {
    list_delegate_ = new IconDelegate(false, 20, this);
    grid_delegate_ = new IconDelegate(true, 40, this);

    auto req_thumb = [this](const QString& path, int sz) { emit request_thumbnail(path, sz); };
    list_delegate_->on_request_thumbnail = req_thumb;
    grid_delegate_->on_request_thumbnail = req_thumb;

    view_stack_ = new QStackedWidget(this);

    // 0: List / Details QTreeView
    list_tree_view_ = new QTreeView(view_stack_);
    list_tree_view_->setModel(model_);
    list_tree_view_->setItemDelegate(list_delegate_);
    list_tree_view_->setRootIsDecorated(false);
    list_tree_view_->setItemsExpandable(false);
    list_tree_view_->setUniformRowHeights(true);
    list_tree_view_->setSelectionMode(QAbstractItemView::ExtendedSelection);
    list_tree_view_->setSelectionBehavior(QAbstractItemView::SelectRows);
    list_tree_view_->setEditTriggers(QAbstractItemView::NoEditTriggers);
    list_tree_view_->setDragEnabled(true);
    list_tree_view_->setAcceptDrops(true);
    list_tree_view_->setDropIndicatorShown(true);
    list_tree_view_->setDragDropMode(QAbstractItemView::DragDrop);
    list_tree_view_->setContextMenuPolicy(Qt::CustomContextMenu);
    list_tree_view_->setMouseTracking(true);
    list_tree_view_->viewport()->setMouseTracking(true);
    list_tree_view_->header()->setStretchLastSection(true);
    list_tree_view_->header()->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(list_tree_view_->header(), &QHeaderView::customContextMenuRequested, this, [this](const QPoint& pos) {
        QMenu m(this);
        m.addAction(tr_ ? tr_->t("columnsDialog.title", QStringLiteral("Choose Columns…")) : QStringLiteral("Choose Columns…"),
                    this, &ExplorerPane::column_chooser_requested);
        m.exec(list_tree_view_->header()->mapToGlobal(pos));
    });

    // 1: Grid QListView
    grid_view_ = new QListView(view_stack_);
    grid_view_->setModel(model_);
    grid_view_->setItemDelegate(grid_delegate_);
    grid_view_->setViewMode(QListView::IconMode);
    grid_view_->setFlow(QListView::LeftToRight);
    grid_view_->setWrapping(true);
    grid_view_->setResizeMode(QListView::Adjust);
    grid_view_->setUniformItemSizes(true);
    grid_view_->setMovement(QListView::Static);
    grid_view_->setGridSize(QSize(116, 128));
    grid_view_->setSelectionMode(QAbstractItemView::ExtendedSelection);
    grid_view_->setEditTriggers(QAbstractItemView::NoEditTriggers);
    grid_view_->setDragEnabled(true);
    grid_view_->setAcceptDrops(true);
    grid_view_->setDropIndicatorShown(true);
    grid_view_->setDragDropMode(QAbstractItemView::DragDrop);
    grid_view_->setContextMenuPolicy(Qt::CustomContextMenu);
    grid_view_->setMouseTracking(true);
    grid_view_->viewport()->setMouseTracking(true);

    // 2: Miller Columns
    columns_splitter_ = new QSplitter(Qt::Horizontal, view_stack_);
    columns_splitter_->setChildrenCollapsible(false);

    // 3: Expandable Tree
    tree_view_ = new QTreeView(view_stack_);
    tree_model_ = new QStandardItemModel(tree_view_);
    tree_view_->setModel(tree_model_);
    tree_view_->setHeaderHidden(true);
    tree_view_->setSelectionMode(QAbstractItemView::ExtendedSelection);
    tree_view_->setEditTriggers(QAbstractItemView::NoEditTriggers);
    tree_view_->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(tree_view_, &QTreeView::expanded, this, [this](const QModelIndex& idx) {
        auto* item = tree_model_->itemFromIndex(idx);
        if (!item) return;
        if (item->rowCount() == 1 && item->child(0)->data(kPathRole).toString().isEmpty()) {
            item->removeRows(0, 1);
            const QString dir_path = item->data(kPathRole).toString();
            QDir d(dir_path);
            QDir::Filters flt = QDir::AllEntries | QDir::NoDotAndDotDot;
            if (settings_.files.show_hidden) flt |= QDir::Hidden;
            for (const QFileInfo& fi : d.entryInfoList(flt, QDir::DirsFirst | QDir::Name)) {
                auto* ch = new QStandardItem(QIcon(IconRegistry::entry_pixmap(
                    fi.fileName(), fi.isDir(), 18, settings_.appearance.icon_pack,
                    settings_.appearance.icon_colors, QString(), settings_.appearance.typical_file_icons)),
                    fi.fileName());
                ch->setData(fi.absoluteFilePath(), kPathRole);
                ch->setData(fi.isDir(), kIsDirRole);
                if (fi.isDir()) ch->appendRow(new QStandardItem(QString()));
                item->appendRow(ch);
            }
        }
    });
    connect(tree_view_, &QTreeView::doubleClicked, this, [this](const QModelIndex& idx) {
        const QString p = idx.data(kPathRole).toString();
        const bool is_dir = idx.data(kIsDirRole).toBool();
        if (p.isEmpty()) return;
        if (is_dir) navigate_to(p, true);
        else emit open_paths_requested({p}, QApplication::keyboardModifiers() & Qt::ShiftModifier);
    });
    connect(tree_view_, &QTreeView::customContextMenuRequested, this, [this](const QPoint& pos) {
        const QModelIndex idx = tree_view_->indexAt(pos);
        show_context_menu(tree_view_->viewport()->mapToGlobal(pos), idx.isValid() ? idx.data(kPathRole).toString() : QString());
    });

    view_stack_->addWidget(list_tree_view_);
    view_stack_->addWidget(grid_view_);
    view_stack_->addWidget(columns_splitter_);
    view_stack_->addWidget(tree_view_);

    auto wire_view = [this](QAbstractItemView* v) {
        v->installEventFilter(this);
        v->viewport()->installEventFilter(this);
        connect(v, &QAbstractItemView::doubleClicked, this, [this](const QModelIndex& idx) {
            const FileEntry* e = model_->entry_at(idx.row());
            if (!e) return;
            const bool shift = (QApplication::keyboardModifiers() & Qt::ShiftModifier) != 0;
            if (e->is_dir) navigate_to(e->path, true);
            else emit open_paths_requested({e->path}, shift);
        });
        connect(v, &QAbstractItemView::clicked, this, [this](const QModelIndex& idx) {
            if (!settings_.layout.single_click_open) return;
            if (QApplication::keyboardModifiers() & (Qt::ControlModifier | Qt::ShiftModifier | Qt::MetaModifier)) return;
            const FileEntry* e = model_->entry_at(idx.row());
            if (!e) return;
            if (e->is_dir) navigate_to(e->path, true);
            else emit open_paths_requested({e->path}, false);
        });
        connect(v->selectionModel(), &QItemSelectionModel::selectionChanged, this, [this]() {
            update_status_bar();
            emit selection_changed(pane_id_, selected_paths());
        });
        connect(v, &QAbstractItemView::customContextMenuRequested, this, [this, v](const QPoint& pos) {
            const QModelIndex idx = v->indexAt(pos);
            const FileEntry* e = idx.isValid() ? model_->entry_at(idx.row()) : nullptr;
            show_context_menu(v->viewport()->mapToGlobal(pos), e ? e->path : QString());
        });
    };
    wire_view(list_tree_view_);
    wire_view(grid_view_);

    qobject_cast<QVBoxLayout*>(layout())->addWidget(view_stack_, 1);
}

void ExplorerPane::setup_status_bar() {
    auto* bar = new QWidget(this);
    bar->setObjectName(QStringLiteral("paneStatusBar"));
    bar->setAttribute(Qt::WA_StyledBackground, true);
    bar->setFixedHeight(24);

    auto* row = new QHBoxLayout(bar);
    row->setContentsMargins(8, 0, 8, 0);
    row->setSpacing(6);

    status_path_lbl_ = new QLabel(QStringLiteral("—"), bar);
    status_path_lbl_->setObjectName(QStringLiteral("paneStatusPath"));
    status_path_lbl_->setMinimumWidth(0);

    status_info_lbl_ = new QLabel(bar);
    status_info_lbl_->setObjectName(QStringLiteral("paneStatusLabel"));

    status_calc_lbl_ = new QLabel(QStringLiteral("· calculating…"), bar);
    status_calc_lbl_->setObjectName(QStringLiteral("paneStatusCalcLabel"));
    status_calc_lbl_->hide();

    status_calc_btn_ = new QPushButton(QStringLiteral("Calculate sizes"), bar);
    status_calc_btn_->setObjectName(QStringLiteral("paneStatusCalcBtn"));
    status_calc_btn_->setFlat(true);
    status_calc_btn_->setCursor(Qt::PointingHandCursor);
    status_calc_btn_->hide();
    connect(status_calc_btn_, &QPushButton::clicked, this, [this]() {
        if (!current_dir_paths_.isEmpty()) {
            sizer_calculating_ = true;
            const int seq = ++sizer_request_seq_;
            update_status_bar();
            emit request_folder_sizes(pane_id_, current_dir_paths_);
            // Safety watchdog: never spin "calculating…" forever if a backend
            // scan is lost/truncated on a slow mount.
            QTimer::singleShot(8000, this, [this, seq]() {
                if (sizer_calculating_ && seq == sizer_request_seq_) {
                    sizer_calculating_ = false;
                    update_status_bar();
                }
            });
        }
    });

    status_sel_lbl_ = new QLabel(bar);
    status_sel_lbl_->setObjectName(QStringLiteral("paneStatusSelectionLabel"));
    status_sel_lbl_->hide();

    row->addWidget(status_path_lbl_, 1);
    row->addWidget(status_info_lbl_);
    row->addWidget(status_calc_lbl_);
    row->addWidget(status_calc_btn_);
    row->addWidget(status_sel_lbl_);

    qobject_cast<QVBoxLayout*>(layout())->addWidget(bar);
}

QAbstractItemView* ExplorerPane::active_item_view() const {
    if (view_mode_ == QStringLiteral("grid")) return grid_view_;
    return list_tree_view_;
}

void ExplorerPane::set_entries(
    const QString& path,
    const std::vector<FileEntry>& entries,
    int file_count,
    int dir_count,
    uint64_t direct_bytes
) {
    current_path_ = path;
    file_count_ = file_count;
    dir_count_ = dir_count;
    direct_bytes_ = direct_bytes;
    completed_folder_bytes_ = 0;
    sizer_calculating_ = false;
    current_dir_paths_.clear();
    for (const auto& e : entries) {
        if (e.is_dir) current_dir_paths_.append(e.path);
    }

    breadcrumbs_->set_path(path);
    address_edit_->setText(path);
    model_->set_entries(entries);
    filter_count_lbl_->setText(QStringLiteral("%1/%2").arg(model_->visible_entry_count()).arg(model_->total_entry_count()));
    update_nav_buttons();
    update_status_bar();

    emit current_path_changed(pane_id_, tab_id_, path);

    // Trigger sizer automatically according to folder_size_mode
    if (settings_.layout.show_folder_sizes && !current_dir_paths_.isEmpty()) {
        const bool is_remote = path.contains(QStringLiteral("://")) && !path.startsWith(QStringLiteral("file://"));
        const QString mode = settings_.performance.folder_size_mode;
        if (mode == QStringLiteral("always") || (mode == QStringLiteral("local_only") && !is_remote)) {
            sizer_calculating_ = true;
            const int seq = ++sizer_request_seq_;
            update_status_bar();
            emit request_folder_sizes(pane_id_, current_dir_paths_);
            QTimer::singleShot(8000, this, [this, seq]() {
                if (sizer_calculating_ && seq == sizer_request_seq_) {
                    sizer_calculating_ = false;
                    update_status_bar();
                }
            });
        }
    }
}

void ExplorerPane::update_folder_sizes(const QHash<QString, std::pair<int64_t, QString>>& sizes) {
    model_->update_folder_sizes(sizes);
    bool any_calc = false;
    int64_t sum = 0;
    for (int i = 0; i < model_->rowCount(); ++i) {
        const FileEntry* e = model_->entry_at(i);
        if (!e || !e->is_dir) continue;
        if (e->folder_size_state == QStringLiteral("calculating")) any_calc = true;
        else if (e->folder_size_bytes > 0) sum += e->folder_size_bytes;
    }
    sizer_calculating_ = any_calc;
    completed_folder_bytes_ = sum;
    update_status_bar();
}

void ExplorerPane::set_thumbnail(const QString& path, const QPixmap& pix) {
    list_delegate_->set_thumbnail_pixmap(path, pix);
    grid_delegate_->set_thumbnail_pixmap(path, pix);
    list_tree_view_->viewport()->update();
    grid_view_->viewport()->update();
}

void ExplorerPane::select_paths(const QStringList& paths) {
    model_->finish_loading();
    auto* v = active_item_view();
    if (!v || !v->selectionModel()) return;
    v->selectionModel()->clearSelection();
    QModelIndex first;
    for (const QString& p : paths) {
        const int r = model_->row_for_path(p);
        if (r >= 0) {
            const QModelIndex idx = model_->index(r, 0);
            if (!first.isValid()) first = idx;
            v->selectionModel()->select(idx, QItemSelectionModel::Select | QItemSelectionModel::Rows);
        }
    }
    if (first.isValid()) {
        v->setCurrentIndex(first);
        v->scrollTo(first);
    }
}

void ExplorerPane::select_all() {
    model_->finish_loading();
    if (auto* v = active_item_view()) v->selectAll();
}

void ExplorerPane::invert_selection() {
    model_->finish_loading();
    auto* v = active_item_view();
    if (!v || !v->selectionModel()) return;
    const QSet<int> cur = [&]() {
        QSet<int> s;
        for (const auto& idx : v->selectionModel()->selectedRows()) s.insert(idx.row());
        return s;
    }();
    v->selectionModel()->clearSelection();
    for (int r = 0; r < model_->rowCount(); ++r) {
        if (!cur.contains(r)) {
            v->selectionModel()->select(model_->index(r, 0), QItemSelectionModel::Select | QItemSelectionModel::Rows);
        }
    }
}

void ExplorerPane::select_matching(const QString& pattern) {
    model_->finish_loading();
    const QRegularExpression re(QRegularExpression::wildcardToRegularExpression(pattern), QRegularExpression::CaseInsensitiveOption);
    QStringList matched;
    for (int r = 0; r < model_->rowCount(); ++r) {
        const FileEntry* e = model_->entry_at(r);
        if (e && (re.match(e->name).hasMatch() || fuzzy_match(e->name, pattern))) {
            matched.append(e->path);
        }
    }
    select_paths(matched);
}

void ExplorerPane::begin_inline_rename() {
    auto* v = active_item_view();
    if (!v) return;
    QModelIndex idx = v->currentIndex();
    if (!idx.isValid() && v->selectionModel() && !v->selectionModel()->selectedRows().isEmpty()) {
        idx = v->selectionModel()->selectedRows().first();
    }
    if (idx.isValid()) {
        v->edit(model_->index(idx.row(), 0));
    }
}

void ExplorerPane::show_toast(const QString& message, int timeout_ms) {
    active_toast_ = message;
    update_status_bar();
    if (timeout_ms > 0) toast_timer_.start(timeout_ms);
}

QStringList ExplorerPane::selected_paths() const {
    QStringList out;
    if (view_mode_ == QStringLiteral("tree")) {
        for (const auto& idx : tree_view_->selectionModel()->selectedIndexes()) {
            const QString p = idx.data(kPathRole).toString();
            if (!p.isEmpty() && !out.contains(p)) out.append(p);
        }
        return out;
    }
    auto* v = active_item_view();
    if (!v || !v->selectionModel()) return out;
    for (const QModelIndex& idx : v->selectionModel()->selectedIndexes()) {
        if (idx.column() != 0) continue;
        if (const FileEntry* e = model_->entry_at(idx.row())) {
            if (!out.contains(e->path)) out.append(e->path);
        }
    }
    return out;
}

QString ExplorerPane::current_cursor_path() const {
    auto* v = active_item_view();
    if (!v || !v->currentIndex().isValid()) return {};
    const FileEntry* e = model_->entry_at(v->currentIndex().row());
    return e ? e->path : QString();
}

QJsonObject ExplorerPane::list_options_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("showHidden"), settings_.files.show_hidden);
    o.insert(QStringLiteral("showSystemFiles"), settings_.files.show_system_files);
    o.insert(QStringLiteral("sortBy"), sort_by_);
    o.insert(QStringLiteral("sortOrder"), sort_order_);
    o.insert(QStringLiteral("sortFoldersFirst"), settings_.files.sort_folders_first);
    return o;
}

void ExplorerPane::set_view_mode(const QString& mode) {
    const QString m = (mode == QStringLiteral("details") || mode == QStringLiteral("grid") ||
                       mode == QStringLiteral("columns") || mode == QStringLiteral("tree"))
        ? mode : QStringLiteral("list");
    const bool changed = (view_mode_ != m);
    view_mode_ = m;

    if (m == QStringLiteral("list")) {
        list_tree_view_->setHeaderHidden(true);
        for (int c = 1; c < model_->columnCount(); ++c) list_tree_view_->setColumnHidden(c, true);
        list_delegate_->set_show_inline_size(true);
        view_stack_->setCurrentWidget(list_tree_view_);
    } else if (m == QStringLiteral("details")) {
        list_tree_view_->setHeaderHidden(false);
        for (int c = 1; c < model_->columnCount(); ++c) list_tree_view_->setColumnHidden(c, false);
        list_delegate_->set_show_inline_size(false);
        apply_column_widths();
        view_stack_->setCurrentWidget(list_tree_view_);
    } else if (m == QStringLiteral("grid")) {
        view_stack_->setCurrentWidget(grid_view_);
    } else if (m == QStringLiteral("columns")) {
        populate_columns_view();
        view_stack_->setCurrentWidget(columns_splitter_);
    } else if (m == QStringLiteral("tree")) {
        populate_tree_view();
        view_stack_->setCurrentWidget(tree_view_);
    }
    update_view_mode_icon();
    if (changed) emit view_mode_changed(m);
}

void ExplorerPane::apply_column_widths() {
    const QStringList cols = model_->column_ids();
    for (int i = 0; i < cols.size(); ++i) {
        list_tree_view_->setColumnWidth(i, column_default_width(cols[i]));
    }
}

void ExplorerPane::populate_columns_view() {
    while (columns_splitter_->count() > 0) {
        QWidget* w = columns_splitter_->widget(0);
        w->setParent(nullptr);
        w->deleteLater();
    }
    if (current_path_.isEmpty()) return;

    // Show parent column (if available) + current directory column
    QDir cur(current_path_);
    QStringList chain;
    if (!current_path_.contains(QStringLiteral("://")) && cur.cdUp() && cur.absolutePath() != current_path_) {
        chain.append(cur.absolutePath());
    }
    chain.append(current_path_);

    for (const QString& dir_path : chain) {
        auto* lv = new QListView(columns_splitter_);
        auto* sm = new QStandardItemModel(lv);
        lv->setModel(sm);
        lv->setMinimumWidth(150);
        lv->setEditTriggers(QAbstractItemView::NoEditTriggers);

        if (dir_path == current_path_) {
            for (int r = 0; r < model_->rowCount(); ++r) {
                const FileEntry* e = model_->entry_at(r);
                if (!e) continue;
                auto* it = new QStandardItem(QIcon(IconRegistry::entry_pixmap(e->name, e->is_dir, 18, settings_.appearance.icon_pack, settings_.appearance.icon_colors, QString(), settings_.appearance.typical_file_icons)), e->name);
                it->setData(e->path, kPathRole);
                it->setData(e->is_dir, kIsDirRole);
                sm->appendRow(it);
            }
        } else {
            QDir d(dir_path);
            QDir::Filters flt = QDir::AllEntries | QDir::NoDotAndDotDot;
            if (settings_.files.show_hidden) flt |= QDir::Hidden;
            for (const QFileInfo& fi : d.entryInfoList(flt, QDir::DirsFirst | QDir::Name)) {
                auto* it = new QStandardItem(QIcon(IconRegistry::entry_pixmap(fi.fileName(), fi.isDir(), 18, settings_.appearance.icon_pack, settings_.appearance.icon_colors, QString(), settings_.appearance.typical_file_icons)), fi.fileName());
                it->setData(fi.absoluteFilePath(), kPathRole);
                it->setData(fi.isDir(), kIsDirRole);
                sm->appendRow(it);
                if (fi.absoluteFilePath() == current_path_) {
                    lv->setCurrentIndex(sm->indexFromItem(it));
                }
            }
        }
        connect(lv, &QListView::clicked, this, [this](const QModelIndex& idx) {
            const QString p = idx.data(kPathRole).toString();
            const bool is_dir = idx.data(kIsDirRole).toBool();
            if (p.isEmpty()) return;
            if (is_dir) navigate_to(p, true);
            else emit selection_changed(pane_id_, {p});
        });
        connect(lv, &QListView::doubleClicked, this, [this](const QModelIndex& idx) {
            const QString p = idx.data(kPathRole).toString();
            if (!p.isEmpty() && !idx.data(kIsDirRole).toBool()) emit open_paths_requested({p}, false);
        });
        columns_splitter_->addWidget(lv);
    }
}

void ExplorerPane::populate_tree_view() {
    tree_model_->clear();
    for (int r = 0; r < model_->rowCount(); ++r) {
        const FileEntry* e = model_->entry_at(r);
        if (!e) continue;
        auto* it = new QStandardItem(QIcon(IconRegistry::entry_pixmap(e->name, e->is_dir, 18, settings_.appearance.icon_pack, settings_.appearance.icon_colors, QString(), settings_.appearance.typical_file_icons)), e->name);
        it->setData(e->path, kPathRole);
        it->setData(e->is_dir, kIsDirRole);
        if (e->is_dir && !e->path.contains(QStringLiteral("://"))) {
            it->appendRow(new QStandardItem(QString()));
        }
        tree_model_->appendRow(it);
    }
}

void ExplorerPane::set_sort(const QString& field, const QString& order) {
    sort_by_ = field;
    if (!order.isEmpty()) sort_order_ = order;
    if (!current_path_.isEmpty()) {
        emit navigate_requested(pane_id_, tab_id_, current_path_, list_options_json());
    }
}

void ExplorerPane::toggle_sort_order() {
    sort_order_ = (sort_order_ == QStringLiteral("asc")) ? QStringLiteral("desc") : QStringLiteral("asc");
    if (!current_path_.isEmpty()) {
        emit navigate_requested(pane_id_, tab_id_, current_path_, list_options_json());
    }
}

QSize ExplorerPane::grid_cell_size() const {
    // Grid cell comes from the delegate's sizeHint so density (compact /
    // comfortable / spacious) and Ctrl+wheel zoom actually resize cells;
    // a fixed setGridSize(116x128) would override the hint entirely.
    QStyleOptionViewItem opt;
    opt.font = grid_view_->font();
    return grid_delegate_->sizeHint(opt, QModelIndex());
}

void ExplorerPane::apply_settings(const Settings& settings) {
    settings_ = settings;
    model_->set_columns(settings.layout.list_columns);
    model_->set_formatting(settings.files.size_unit, settings.files.date_format);
    list_delegate_->set_appearance(settings);
    grid_delegate_->set_appearance(settings);
    grid_view_->setGridSize(grid_cell_size());
    set_view_mode(view_mode_);
    set_favorited(settings.layout.favorites.contains(current_path_));
    update_status_bar();
    // Cached row heights/grid cells do not observe delegate changes on
    // their own — force a relayout so density changes take effect live.
    list_tree_view_->doItemsLayout();
    grid_view_->doItemsLayout();
    list_tree_view_->viewport()->update();
    grid_view_->viewport()->update();
}

void ExplorerPane::set_favorited(bool favorited) {
    favorited_ = favorited;
    const QColor col = favorited_ ? palette().color(QPalette::Link) : QColor();
    fav_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("star"), 14, col));
}

void ExplorerPane::set_user_actions(const std::vector<UserActionItem>& actions) {
    user_actions_ = actions;
}

void ExplorerPane::navigate_to(const QString& path, bool record_history) {
    const QString target = path.trimmed();
    if (target.isEmpty()) return;
    if (record_history) {
        if (history_index_ + 1 < history_.size()) {
            history_ = history_.mid(0, history_index_ + 1);
        }
        if (history_.isEmpty() || history_.last() != target) {
            history_.append(target);
            history_index_ = history_.size() - 1;
        }
    }
    update_nav_buttons();
    emit navigate_requested(pane_id_, tab_id_, target, list_options_json());
}

void ExplorerPane::go_back() {
    if (history_index_ > 0) {
        --history_index_;
        navigate_to(history_[history_index_], false);
    }
}

void ExplorerPane::go_forward() {
    if (history_index_ + 1 < history_.size()) {
        ++history_index_;
        navigate_to(history_[history_index_], false);
    }
}

void ExplorerPane::go_up() {
    if (current_path_.isEmpty() || current_path_.contains(QStringLiteral("://"))) return;
    QDir d(current_path_);
    if (d.cdUp()) navigate_to(d.absolutePath(), true);
}

void ExplorerPane::focus_address_bar() {
    address_edit_->setText(current_path_);
    address_stack_->setCurrentIndex(1);
    address_edit_->setFocus();
    address_edit_->selectAll();
}

void ExplorerPane::open_filter_bar() {
    address_stack_->setCurrentIndex(2);
    filter_toggle_btn_->hide();
    filter_edit_->setFocus();
    filter_edit_->selectAll();
}

void ExplorerPane::close_filter_bar() {
    filter_edit_->clear();
    model_->set_filter(QString());
    address_stack_->setCurrentIndex(0);
    filter_toggle_btn_->show();
    if (auto* v = active_item_view()) v->setFocus();
}

void ExplorerPane::update_nav_buttons() {
    back_btn_->setEnabled(history_index_ > 0);
    fwd_btn_->setEnabled(history_index_ + 1 < history_.size());
    up_btn_->setEnabled(!current_path_.isEmpty() && current_path_ != QStringLiteral("/") && !current_path_.contains(QStringLiteral("://")));
}

void ExplorerPane::update_view_mode_icon() {
    QString icon = QStringLiteral("list");
    if (view_mode_ == QStringLiteral("details")) icon = QStringLiteral("table");
    else if (view_mode_ == QStringLiteral("grid")) icon = QStringLiteral("grid");
    else if (view_mode_ == QStringLiteral("columns")) icon = QStringLiteral("columns");
    else if (view_mode_ == QStringLiteral("tree")) icon = QStringLiteral("tree");
    view_mode_btn_->setIcon(IconRegistry::svg_icon(icon, 14));
}

void ExplorerPane::update_status_bar() {
    const QString raw_left = !active_toast_.isEmpty() ? active_toast_ : (current_path_.isEmpty() ? QStringLiteral("—") : current_path_);
    const int avail = std::max(24, status_path_lbl_->width());
    status_path_lbl_->setText(QFontMetrics(status_path_lbl_->font()).elidedText(raw_left, Qt::ElideMiddle, avail));
    status_path_lbl_->setToolTip(raw_left);

    const uint64_t total_b = direct_bytes_ + static_cast<uint64_t>(std::max<int64_t>(0, completed_folder_bytes_));
    if (settings_.layout.show_folder_counts) {
        status_info_lbl_->setText(QStringLiteral("%1 folders · %2 files · %3")
            .arg(dir_count_).arg(file_count_).arg(format_size(total_b, settings_.files.size_unit)));
        status_info_lbl_->show();
    } else {
        status_info_lbl_->hide();
    }

    status_calc_lbl_->setVisible(sizer_calculating_);
    const bool show_calc_btn = settings_.layout.show_folder_sizes &&
        settings_.performance.folder_size_mode == QStringLiteral("on_demand") &&
        !sizer_calculating_ && !current_dir_paths_.isEmpty();
    status_calc_btn_->setVisible(show_calc_btn);

    const int sel_count = static_cast<int>(selected_paths().size());
    if (sel_count > 0) {
        status_sel_lbl_->setText(QStringLiteral("%1 selected").arg(sel_count));
        status_sel_lbl_->show();
    } else {
        status_sel_lbl_->hide();
    }
}

void ExplorerPane::refresh_icons() {
    back_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("chevronLeft"), 14));
    fwd_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("chevronRight"), 14));
    up_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("arrowUp"), 14));
    set_favorited(favorited_);
    copy_path_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("link"), 14));
    filter_toggle_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("search"), 14));
    update_view_mode_icon();
    close_pane_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 14));
    breadcrumbs_->refresh_icons();
    list_tree_view_->viewport()->update();
    grid_view_->viewport()->update();
}

void ExplorerPane::retranslate() {
    update_status_bar();
}

void ExplorerPane::set_zoom_scale(double scale) {
    const double next = std::clamp(scale, 0.6, 2.5);
    if (std::abs(next - zoom_scale_) < 1e-9) return;
    zoom_scale_ = next;
    list_delegate_->set_scale(zoom_scale_);
    grid_delegate_->set_scale(zoom_scale_);
    grid_view_->setGridSize(grid_cell_size());
    list_tree_view_->doItemsLayout();
    grid_view_->doItemsLayout();
    emit zoom_changed(zoom_scale_);
}

void ExplorerPane::handle_wheel_zoom(int steps) {
    if (!settings_.layout.ctrl_wheel_zoom || steps == 0) return;
    set_zoom_scale(zoom_scale_ * std::pow(1.1, steps));
}

void ExplorerPane::handle_marquee_press(QAbstractItemView* view, QMouseEvent* e) {
    marquee_armed_ = true;
    marquee_active_ = false;
    marquee_view_ = view;
    marquee_origin_vp_ = e->position().toPoint();
    marquee_last_vp_ = marquee_origin_vp_;
    marquee_additive_ = (e->modifiers() & (Qt::ControlModifier | Qt::MetaModifier | Qt::ShiftModifier)) != 0;
    marquee_base_rows_.clear();
    if (marquee_additive_ && view->selectionModel()) {
        for (const auto& idx : view->selectionModel()->selectedRows()) marquee_base_rows_.insert(idx.row());
    }
}

void ExplorerPane::handle_marquee_move(QAbstractItemView* view, QMouseEvent* e) {
    if (!marquee_armed_ || view != marquee_view_) return;
    marquee_last_vp_ = e->position().toPoint();
    const QPoint diff = marquee_last_vp_ - marquee_origin_vp_;
    if (!marquee_active_) {
        if (std::hypot(diff.x(), diff.y()) < 5.0) return;
        marquee_active_ = true;
        if (!rubber_band_) rubber_band_ = new QRubberBand(QRubberBand::Rectangle, view->viewport());
        rubber_band_->setParent(view->viewport());
        rubber_band_->show();
        marquee_scroll_timer_.start();
    }
    const QRect box = QRect(marquee_origin_vp_, marquee_last_vp_).normalized();
    rubber_band_->setGeometry(box);
    update_marquee_selection(marquee_last_vp_, e->modifiers());
}

void ExplorerPane::handle_marquee_release(QAbstractItemView* view, QMouseEvent* e) {
    if (!marquee_armed_ || view != marquee_view_) return;
    const bool was_active = marquee_active_;
    marquee_armed_ = false;
    marquee_active_ = false;
    marquee_scroll_timer_.stop();
    if (rubber_band_) rubber_band_->hide();
    if (!was_active && !marquee_additive_ && view->selectionModel()) {
        view->selectionModel()->clearSelection();
    }
    Q_UNUSED(e);
}

void ExplorerPane::cancel_marquee() {
    if (!marquee_armed_ && !marquee_active_) return;
    marquee_scroll_timer_.stop();
    if (rubber_band_) rubber_band_->hide();
    if (marquee_view_ && marquee_view_->selectionModel()) {
        marquee_view_->selectionModel()->clearSelection();
        for (int r : marquee_base_rows_) {
            marquee_view_->selectionModel()->select(model_->index(r, 0), QItemSelectionModel::Select | QItemSelectionModel::Rows);
        }
    }
    marquee_armed_ = false;
    marquee_active_ = false;
}

void ExplorerPane::marquee_autoscroll_tick() {
    if (!marquee_active_ || !marquee_view_) return;
    const QRect vp = marquee_view_->viewport()->rect();
    constexpr int kEdge = 20;
    int dy = 0;
    if (marquee_last_vp_.y() < kEdge) dy = -std::clamp((kEdge - marquee_last_vp_.y()) * 2, 4, 48);
    else if (marquee_last_vp_.y() > vp.height() - kEdge) dy = std::clamp((marquee_last_vp_.y() - (vp.height() - kEdge)) * 2, 4, 48);
    if (dy != 0) {
        if (auto* sb = marquee_view_->verticalScrollBar()) {
            const int step = (marquee_view_ == list_tree_view_) ? (dy > 0 ? 1 : -1) : dy;
            sb->setValue(sb->value() + step);
            update_marquee_selection(marquee_last_vp_, QApplication::keyboardModifiers());
        }
    }
}

void ExplorerPane::update_marquee_selection(const QPoint&, Qt::KeyboardModifiers mods) {
    if (!marquee_view_ || !marquee_view_->selectionModel() || !rubber_band_) return;
    const QRect box = rubber_band_->geometry();
    const bool additive = marquee_additive_ || ((mods & (Qt::ControlModifier | Qt::MetaModifier | Qt::ShiftModifier)) != 0);

    QSet<int> hit_rows;
    if (additive) hit_rows = marquee_base_rows_;
    for (int r = 0; r < model_->rowCount(); ++r) {
        const QRect vr = marquee_view_->visualRect(model_->index(r, 0));
        if (vr.isValid() && box.intersects(vr)) hit_rows.insert(r);
    }

    QItemSelection sel;
    for (int r : hit_rows) {
        sel.select(model_->index(r, 0), model_->index(r, model_->columnCount() - 1));
    }
    marquee_view_->selectionModel()->select(sel, QItemSelectionModel::ClearAndSelect);
}

void ExplorerPane::show_context_menu(const QPoint& global_pos, const QString& clicked_path) {
    QMenu menu(this);
    const bool is_trash = current_path_.startsWith(QStringLiteral("trash://"));
    const bool is_recent = current_path_.startsWith(QStringLiteral("recent://"));
    const bool is_starred = current_path_.startsWith(QStringLiteral("starred://"));

    QStringList targets;
    if (!clicked_path.isEmpty()) {
        const QStringList sel = selected_paths();
        targets = sel.contains(clicked_path) ? sel : QStringList{clicked_path};
    }
    const FileEntry* primary = nullptr;
    if (!clicked_path.isEmpty()) {
        const int r = model_->row_for_path(clicked_path);
        if (r >= 0) primary = model_->entry_at(r);
    }

    auto act = [&](const QString& label, const QString& id, bool enabled = true) {
        QAction* a = menu.addAction(label, this, [this, id, targets]() {
            emit context_action_requested(pane_id_, id, targets, current_path_);
        });
        a->setEnabled(enabled);
        return a;
    };

    auto add_scripts = [&]() {
        if (user_actions_.empty()) return;
        QMenu* sub = menu.addMenu(QStringLiteral("Scripts"));
        for (const auto& ua : user_actions_) {
            sub->addAction(ua.name, this, [this, aid = ua.id, targets]() {
                emit context_action_requested(pane_id_, QStringLiteral("system.run_action:") + aid, targets, current_path_);
            });
        }
    };

    if (clicked_path.isEmpty()) {
        if (is_trash) {
            act(QStringLiteral("Restore all"), QStringLiteral("fs.restore_all"), model_->rowCount() > 0);
            act(QStringLiteral("Empty trash"), QStringLiteral("fs.empty_trash"), model_->rowCount() > 0);
            menu.addSeparator();
            menu.addAction(QStringLiteral("Select all"), this, &ExplorerPane::select_all);
        } else if (is_recent || is_starred) {
            menu.addAction(QStringLiteral("Select all"), this, &ExplorerPane::select_all);
            menu.addAction(QStringLiteral("Invert selection"), this, &ExplorerPane::invert_selection);
            act(QStringLiteral("Select items matching…"), QStringLiteral("file.selectMatching"));
        } else {
            act(QStringLiteral("New folder…"), QStringLiteral("file.newFolder"));
            act(QStringLiteral("New file…"), QStringLiteral("file.newFile"));
            act(QStringLiteral("New document…"), QStringLiteral("file.newDocument"));
            menu.addSeparator();
            act(QStringLiteral("Paste"), QStringLiteral("file.paste"));
            act(QStringLiteral("Open terminal here"), QStringLiteral("tools.openTerminalHere"));
            act(QStringLiteral("Add to bookmarks"), QStringLiteral("nav.bookmarkCurrent"));
            menu.addAction(QStringLiteral("Select all"), this, &ExplorerPane::select_all);
            add_scripts();
            menu.addAction(QStringLiteral("Invert selection"), this, &ExplorerPane::invert_selection);
            act(QStringLiteral("Select items matching…"), QStringLiteral("file.selectMatching"));
        }
    } else if (is_trash) {
        act(QStringLiteral("Restore"), QStringLiteral("fs.restore"));
        act(QStringLiteral("Delete permanently"), QStringLiteral("file.delete"));
        menu.addSeparator();
        act(QStringLiteral("Quick Look"), QStringLiteral("tools.quicklook"));
        act(QStringLiteral("Copy path"), QStringLiteral("file.copyPath"));
        act(QStringLiteral("Properties"), QStringLiteral("file.properties"));
    } else if (is_recent) {
        act(QStringLiteral("Open"), QStringLiteral("file.open"));
        act(QStringLiteral("Open in new tab"), QStringLiteral("file.openInNewTab"));
        act(QStringLiteral("Open in new window"), QStringLiteral("file.newWindow"));
        act(QStringLiteral("Open with…"), QStringLiteral("file.openWith"));
        if (primary && !primary->is_dir) act(QStringLiteral("Open in editor"), QStringLiteral("file.openEditor"));
        act(QStringLiteral("Quick Look"), QStringLiteral("tools.quicklook"));
        menu.addSeparator();
        act(QStringLiteral("Copy"), QStringLiteral("file.copy"));
        act(QStringLiteral("Cut"), QStringLiteral("file.cut"));
        act(QStringLiteral("Copy path"), QStringLiteral("file.copyPath"));
        menu.addSeparator();
        act(QStringLiteral("Open item location"), QStringLiteral("file.openLocation"));
        act(QStringLiteral("Remove from recent files"), QStringLiteral("fs.remove_recent"));
        menu.addSeparator();
        act(QStringLiteral("Properties"), QStringLiteral("file.properties"));
    } else {
        const bool is_dir = primary && primary->is_dir;
        act(QStringLiteral("Open"), QStringLiteral("file.open"));
        act(QStringLiteral("Open in new tab"), QStringLiteral("file.openInNewTab"));
        act(QStringLiteral("Open in new window"), QStringLiteral("file.newWindow"));
        act(QStringLiteral("Open with…"), QStringLiteral("file.openWith"));
        if (!is_dir && is_image_path(clicked_path)) act(QStringLiteral("Set as wallpaper"), QStringLiteral("system.setWallpaper"));
        if (primary && !is_dir && primary->executable) act(QStringLiteral("Run as program…"), QStringLiteral("file.runProgram"));
        if (!is_dir) act(QStringLiteral("Open in editor"), QStringLiteral("file.openEditor"));
        if (is_dir) act(QStringLiteral("Open terminal here"), QStringLiteral("tools.openTerminalHere"));
        if (!is_dir && is_archive_path(clicked_path)) {
            act(QStringLiteral("Extract here"), QStringLiteral("archive.extractHere"));
            act(QStringLiteral("Extract to…"), QStringLiteral("archive.extractTo"));
        }
        act(QStringLiteral("Compress…"), QStringLiteral("tools.compress"));
        if (is_dir) act(QStringLiteral("Paste into folder"), QStringLiteral("file.pasteInto"));
        act(QStringLiteral("Quick Look"), QStringLiteral("tools.quicklook"));
        menu.addSeparator();
        act(QStringLiteral("Copy"), QStringLiteral("file.copy"));
        act(QStringLiteral("Cut"), QStringLiteral("file.cut"));
        act(QStringLiteral("Paste"), QStringLiteral("file.paste"));
        act(QStringLiteral("Copy path"), QStringLiteral("file.copyPath"));
        act(QStringLiteral("Duplicate"), QStringLiteral("file.duplicate"));
        act(QStringLiteral("Move to…"), QStringLiteral("file.moveTo"));
        act(QStringLiteral("Copy to…"), QStringLiteral("file.copyTo"));
        act(QStringLiteral("Create link"), QStringLiteral("file.symlink"));
        act(QStringLiteral("Create hard link"), QStringLiteral("file.hardlink"), !is_dir);
        menu.addSeparator();
        act(QStringLiteral("Rename"), QStringLiteral("file.rename"));
        act(QStringLiteral("Move to trash"), QStringLiteral("file.trash"));
        act(QStringLiteral("Delete permanently"), QStringLiteral("file.delete"));
        act(QStringLiteral("Batch rename…"), QStringLiteral("file.batchRename"));
        act(primary && primary->starred ? QStringLiteral("Unstar") : QStringLiteral("Star"), QStringLiteral("file.toggleStar"));
        if (is_dir) act(QStringLiteral("Add to bookmarks"), QStringLiteral("nav.bookmarkTarget"));
        add_scripts();
        menu.addSeparator();
        act(QStringLiteral("Properties"), QStringLiteral("file.properties"));
    }

    menu.exec(global_pos);
}

bool ExplorerPane::eventFilter(QObject* obj, QEvent* event) {
    if (obj == address_edit_) {
        if (event->type() == QEvent::FocusOut) {
            address_stack_->setCurrentIndex(0);
        } else if (event->type() == QEvent::KeyPress) {
            if (static_cast<QKeyEvent*>(event)->key() == Qt::Key_Escape) {
                address_stack_->setCurrentIndex(0);
                return true;
            }
        }
        return false;
    }
    if (obj == filter_edit_ && event->type() == QEvent::KeyPress) {
        if (static_cast<QKeyEvent*>(event)->key() == Qt::Key_Escape) {
            close_filter_bar();
            return true;
        }
        return false;
    }

    QAbstractItemView* view = nullptr;
    if (list_tree_view_ && (obj == list_tree_view_ || obj == list_tree_view_->viewport())) {
        view = list_tree_view_;
    } else if (grid_view_ && (obj == grid_view_ || obj == grid_view_->viewport())) {
        view = grid_view_;
    }
    if (!view) return QWidget::eventFilter(obj, event);

    if (obj == view->viewport()) {
        if (event->type() == QEvent::MouseButtonPress) {
            auto* me = static_cast<QMouseEvent*>(event);
            if (me->button() == Qt::LeftButton && !view->indexAt(me->position().toPoint()).isValid()) {
                handle_marquee_press(view, me);
                return true;
            }
        } else if (event->type() == QEvent::MouseMove && marquee_armed_) {
            handle_marquee_move(view, static_cast<QMouseEvent*>(event));
            return true;
        } else if (event->type() == QEvent::MouseButtonRelease && marquee_armed_) {
            handle_marquee_release(view, static_cast<QMouseEvent*>(event));
            return true;
        } else if (event->type() == QEvent::Wheel) {
            auto* we = static_cast<QWheelEvent*>(event);
            if (we->modifiers() & Qt::ControlModifier) {
                const int steps = we->angleDelta().y() / 120;
                handle_wheel_zoom(steps != 0 ? steps : (we->angleDelta().y() > 0 ? 1 : -1));
                we->accept();
                return true;
            }
        } else if (event->type() == QEvent::DragEnter) {
            auto* de = static_cast<QDragEnterEvent*>(event);
            if (!extract_local_drop_paths(de->mimeData()).isEmpty()) {
                de->acceptProposedAction();
                return true;
            }
        } else if (event->type() == QEvent::DragMove) {
            auto* de = static_cast<QDragMoveEvent*>(event);
            if (!extract_local_drop_paths(de->mimeData()).isEmpty()) {
                de->acceptProposedAction();
                if (settings_.files.open_folder_on_dnd_hover) {
                    const QModelIndex idx = view->indexAt(de->position().toPoint());
                    const FileEntry* e = idx.isValid() ? model_->entry_at(idx.row()) : nullptr;
                    if (e && e->is_dir) {
                        if (hover_open_path_ != e->path) {
                            hover_open_path_ = e->path;
                            hover_open_timer_.start();
                        }
                    } else {
                        hover_open_timer_.stop();
                        hover_open_path_.clear();
                    }
                }
                return true;
            }
        } else if (event->type() == QEvent::DragLeave) {
            hover_open_timer_.stop();
            hover_open_path_.clear();
        } else if (event->type() == QEvent::Drop) {
            hover_open_timer_.stop();
            hover_open_path_.clear();
            auto* de = static_cast<QDropEvent*>(event);
            const QStringList srcs = extract_local_drop_paths(de->mimeData());
            if (!srcs.isEmpty()) {
                const QModelIndex idx = view->indexAt(de->position().toPoint());
                const FileEntry* e = idx.isValid() ? model_->entry_at(idx.row()) : nullptr;
                const QString dest = (e && e->is_dir) ? e->path : current_path_;
                const bool copy = (de->modifiers() & Qt::ControlModifier) != 0;
                emit drop_paths_requested(srcs, dest, copy);
                de->acceptProposedAction();
                return true;
            }
        }
    }

    if (obj == view && event->type() == QEvent::KeyPress) {
        auto* ke = static_cast<QKeyEvent*>(event);
        if (ke->key() == Qt::Key_Escape && (marquee_armed_ || marquee_active_)) {
            cancel_marquee();
            return true;
        }
        // QAbstractItemView::state() is protected; while inline editing the
        // focus widget is the editor (QLineEdit) inside the view.
        if (QWidget* fw = QApplication::focusWidget()) {
            if (view->isAncestorOf(fw) && qobject_cast<QLineEdit*>(fw)) return false;
        }
        if (ke->key() == Qt::Key_Slash && ke->modifiers() == Qt::NoModifier) {
            open_filter_bar();
            return true;
        }
        if (ke->key() == Qt::Key_Return || ke->key() == Qt::Key_Enter) {
            const QModelIndex idx = view->currentIndex();
            if (const FileEntry* e = idx.isValid() ? model_->entry_at(idx.row()) : nullptr) {
                if (e->is_dir) navigate_to(e->path, true);
                else emit open_paths_requested(selected_paths().isEmpty() ? QStringList{e->path} : selected_paths(), (ke->modifiers() & Qt::ShiftModifier) != 0);
                return true;
            }
        }
        if (ke->key() == Qt::Key_Backspace && ke->modifiers() == Qt::NoModifier) {
            go_up();
            return true;
        }
    }

    return QWidget::eventFilter(obj, event);
}

void ExplorerPane::mousePressEvent(QMouseEvent* event) {
    if (settings_.files.mouse_use_extra_buttons) {
        if (event->button() == Qt::BackButton) { go_back(); event->accept(); return; }
        if (event->button() == Qt::ForwardButton) { go_forward(); event->accept(); return; }
    }
    QWidget::mousePressEvent(event);
}

void ExplorerPane::resizeEvent(QResizeEvent* event) {
    QWidget::resizeEvent(event);
    update_status_bar();
}

QJsonObject ExplorerPane::serialize_tab_state() const {
    QJsonObject o;
    o.insert(QStringLiteral("id"), tab_id_);
    o.insert(QStringLiteral("path"), current_path_);
    o.insert(QStringLiteral("view_mode"), view_mode_);
    o.insert(QStringLiteral("sort_by"), sort_by_);
    o.insert(QStringLiteral("sort_order"), sort_order_);
    o.insert(QStringLiteral("zoom_scale"), zoom_scale_);
    o.insert(QStringLiteral("history_index"), history_index_);
    QJsonArray hist;
    for (const QString& h : history_) hist.append(h);
    o.insert(QStringLiteral("history"), hist);
    QJsonArray sel;
    for (const QString& s : selected_paths()) sel.append(s);
    o.insert(QStringLiteral("selected"), sel);
    o.insert(QStringLiteral("cursor"), current_cursor_path());
    return o;
}

void ExplorerPane::restore_tab_state(const QJsonObject& obj) {
    const QString vm = obj.value(QStringLiteral("view_mode")).toString(settings_.layout.default_view_mode);
    sort_by_ = obj.value(QStringLiteral("sort_by")).toString(QStringLiteral("name"));
    sort_order_ = obj.value(QStringLiteral("sort_order")).toString(QStringLiteral("asc"));
    set_zoom_scale(obj.value(QStringLiteral("zoom_scale")).toDouble(1.0));
    set_view_mode(vm);

    history_.clear();
    for (const auto& v : obj.value(QStringLiteral("history")).toArray()) {
        if (v.isString()) history_.append(v.toString());
    }
    history_index_ = obj.value(QStringLiteral("history_index")).toInt(history_.size() - 1);
    QString p = obj.value(QStringLiteral("path")).toString();
    if (p.isEmpty() && !history_.isEmpty()) {
        const int hi = std::clamp(history_index_, 0, static_cast<int>(history_.size()) - 1);
        p = history_.at(hi);
    }
    if (!p.isEmpty()) navigate_to(p, history_.isEmpty());
}

} // namespace sucuri
