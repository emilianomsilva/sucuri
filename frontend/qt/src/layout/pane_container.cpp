#include "layout/pane_container.hpp"
#include "core/icon_registry.hpp"

#include <QComboBox>
#include <QEvent>
#include <QFileInfo>
#include <QFrame>
#include <QGridLayout>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QLabel>
#include <QMouseEvent>
#include <QPushButton>
#include <QSlider>
#include <QSplitter>
#include <QTabBar>
#include <QTabWidget>
#include <QVBoxLayout>
#include <QWidgetAction>
#include <QMenu>
#include <algorithm>

namespace sucuri {

namespace {

QString pending_path_from_tab_state(const QJsonObject& st) {
    QString p = st.value(QStringLiteral("path")).toString();
    if (!p.isEmpty()) return p;
    const QJsonArray hist = st.value(QStringLiteral("history")).toArray();
    if (hist.isEmpty()) return {};
    int hi = st.value(QStringLiteral("history_index")).toInt(hist.size() - 1);
    if (hi < 0 || hi >= hist.size()) hi = hist.size() - 1;
    p = hist.at(hi).toString();
    if (p.isEmpty()) p = hist.last().toString();
    return p;
}

QString fallback_path_in_leaf(const sucuri::PaneLeaf* leaf) {
    if (!leaf) return {};
    for (auto* ep : leaf->all_explorers()) {
        if (!ep->current_path().isEmpty()) return ep->current_path();
    }
    return {};
}

} // namespace

// ================= PaneLeaf =================

PaneLeaf::PaneLeaf(const QString& pane_id, Translator* translator, QWidget* parent)
    : QWidget(parent), pane_id_(pane_id), tr_(translator) {
    QString safe = pane_id;
    safe.replace(QLatin1Char('-'), QLatin1Char('_'));
    setObjectName(QStringLiteral("paneLeaf_%1").arg(safe));
    setAttribute(Qt::WA_StyledBackground, true);

    auto* lay = new QVBoxLayout(this);
    lay->setContentsMargins(0, 0, 0, 0);
    lay->setSpacing(0);

    tabs_ = new QTabWidget(this);
    tabs_->setObjectName(QStringLiteral("paneTabs"));
    tabs_->setDocumentMode(true);
    tabs_->setMovable(true);
    tabs_->setTabsClosable(false); // custom 15x15 close button matching PySide6
    tabs_->tabBar()->setDrawBase(false);
    tabs_->tabBar()->setExpanding(false);
    tabs_->tabBar()->installEventFilter(this);

    auto* corner = new QWidget(tabs_);
    corner->setObjectName(QStringLiteral("paneTabCorner"));
    corner->setFixedHeight(30);
    auto* clay = new QHBoxLayout(corner);
    clay->setContentsMargins(2, 4, 6, 4);
    clay->setSpacing(2);

    new_tab_btn_ = new QPushButton(corner);
    new_tab_btn_->setFixedSize(22, 22);
    new_tab_btn_->setCursor(Qt::PointingHandCursor);
    new_tab_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("plus"), 13));
    new_tab_btn_->setIconSize(QSize(13, 13));
    new_tab_btn_->setToolTip(QStringLiteral("New tab (Ctrl+T)"));

    color_btn_ = new QPushButton(corner);
    color_btn_->setObjectName(QStringLiteral("paneColorButton"));
    color_btn_->setFixedSize(22, 22);
    color_btn_->setCursor(Qt::PointingHandCursor);
    color_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("palette"), 13));
    color_btn_->setIconSize(QSize(13, 13));
    color_btn_->setToolTip(QStringLiteral("Pane theme"));

    clay->addWidget(new_tab_btn_);
    clay->addWidget(color_btn_);
    tabs_->setCornerWidget(corner, Qt::TopRightCorner);

    connect(new_tab_btn_, &QPushButton::clicked, this, [this]() {
        emit new_tab_requested(pane_id_);
    });
    connect(tabs_, &QTabWidget::currentChanged, this, [this](int) {
        emit focus_requested(pane_id_);
    });

    lay->addWidget(tabs_);
    installEventFilter(this);
}

QString PaneLeaf::label_for_path(const QString& path) const {
    if (path.startsWith(QStringLiteral("trash://"))) return tr_ ? tr_->t("sidebar.trash", QStringLiteral("Trash")) : QStringLiteral("Trash");
    if (path.startsWith(QStringLiteral("starred://"))) return tr_ ? tr_->t("sidebar.starred", QStringLiteral("Starred")) : QStringLiteral("Starred");
    if (path.startsWith(QStringLiteral("recent://"))) return tr_ ? tr_->t("sidebar.recent", QStringLiteral("Recent")) : QStringLiteral("Recent");
    if (path.startsWith(QStringLiteral("bookmarks://"))) return QStringLiteral("Bookmarks");
    if (path == QStringLiteral("/") || path.isEmpty()) return QStringLiteral("/");
    const QString name = QFileInfo(path).fileName();
    return name.isEmpty() ? path : name;
}

void PaneLeaf::install_tab_close_button(int idx, const QString& tab_id) {
    auto* host = new QWidget(tabs_->tabBar());
    host->setObjectName(QStringLiteral("tabCloseHost"));
    host->setFixedSize(24, 18);
    auto* hl = new QHBoxLayout(host);
    hl->setContentsMargins(4, 1, 5, 1);
    hl->setSpacing(0);
    auto* btn = new QPushButton(host);
    btn->setObjectName(QStringLiteral("tabCloseButton"));
    btn->setFixedSize(15, 15);
    btn->setCursor(Qt::PointingHandCursor);
    btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 10));
    btn->setIconSize(QSize(10, 10));
    btn->setProperty("tab_id", tab_id);
    connect(btn, &QPushButton::clicked, this, [this, tab_id]() {
        for (int i = 0; i < tabs_->count(); ++i) {
            if (auto* ep = qobject_cast<ExplorerPane*>(tabs_->widget(i)); ep && ep->tab_id() == tab_id) {
                close_tab_at(i);
                return;
            }
        }
    });
    hl->addWidget(btn);
    tabs_->tabBar()->setTabButton(idx, QTabBar::RightSide, host);
}

ExplorerPane* PaneLeaf::add_tab(ExplorerPane* pane, const QString& label) {
    const int idx = tabs_->addTab(pane, label.isEmpty() ? label_for_path(pane->current_path()) : label);
    install_tab_close_button(idx, pane->tab_id());
    tabs_->setCurrentIndex(idx);
    connect(pane, &ExplorerPane::current_path_changed, this, [this](const QString&, const QString& tid, const QString& p) {
        set_tab_label_for_path(tid, p);
    });
    // Track focus from pane children
    for (QObject* ch : pane->findChildren<QWidget*>()) ch->installEventFilter(this);
    pane->installEventFilter(this);
    return pane;
}

ExplorerPane* PaneLeaf::current_explorer() const {
    return qobject_cast<ExplorerPane*>(tabs_->currentWidget());
}

std::vector<ExplorerPane*> PaneLeaf::all_explorers() const {
    std::vector<ExplorerPane*> out;
    for (int i = 0; i < tabs_->count(); ++i) {
        if (auto* ep = qobject_cast<ExplorerPane*>(tabs_->widget(i))) out.push_back(ep);
    }
    return out;
}

void PaneLeaf::set_tab_label_for_path(const QString& tab_id, const QString& path) {
    for (int i = 0; i < tabs_->count(); ++i) {
        if (auto* ep = qobject_cast<ExplorerPane*>(tabs_->widget(i)); ep && ep->tab_id() == tab_id) {
            tabs_->setTabText(i, label_for_path(path));
            tabs_->setTabToolTip(i, path);
            break;
        }
    }
}

void PaneLeaf::close_tab_at(int index) {
    if (index < 0 || index >= tabs_->count()) return;
    if (auto* ep = qobject_cast<ExplorerPane*>(tabs_->widget(index))) {
        if (!ep->current_path().isEmpty()) {
            closed_tab_paths_.append(ep->current_path());
            if (closed_tab_paths_.size() > 20) closed_tab_paths_.removeFirst();
        }
        if (tabs_->count() == 1) {
            emit last_tab_closed(pane_id_);
            return;
        }
        tabs_->removeTab(index);
        ep->deleteLater();
    }
}

bool PaneLeaf::restore_last_closed_tab(const std::function<ExplorerPane*(const QString&, const QString&)>& factory) {
    if (closed_tab_paths_.isEmpty()) return false;
    const QString path = closed_tab_paths_.takeLast();
    if (auto* ep = factory(pane_id_, QString())) {
        add_tab(ep, label_for_path(path));
        ep->navigate_to(path, true);
        return true;
    }
    return false;
}

void PaneLeaf::select_tab_index(int index) {
    if (index >= 0 && index < tabs_->count()) tabs_->setCurrentIndex(index);
}

void PaneLeaf::next_tab() {
    if (tabs_->count() > 1) tabs_->setCurrentIndex((tabs_->currentIndex() + 1) % tabs_->count());
}

void PaneLeaf::prev_tab() {
    if (tabs_->count() > 1) tabs_->setCurrentIndex((tabs_->currentIndex() - 1 + tabs_->count()) % tabs_->count());
}

void PaneLeaf::set_appearance(const PaneAppearance& ap, const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool) {
    appearance_ = ap;
    if (ap.mode == QStringLiteral("inherit")) {
        setStyleSheet(QString());
        setPalette(QPalette());
        color_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("palette"), 13));
        return;
    }
    QPalette pal;
    const QString qss = pane_appearance_stylesheet(objectName(), ap, base_tokens, pool, &pal);
    if (ap.mode == QStringLiteral("theme")) setPalette(pal);
    else setPalette(QPalette());
    setStyleSheet(qss);
    if (ap.mode == QStringLiteral("accent")) {
        color_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("palette"), 13, QColor(ap.accent)));
    } else {
        color_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("palette"), 13));
    }
}

void PaneLeaf::open_color_popover(const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool) {
    QMenu menu(this);
    auto* box = new QWidget(&menu);
    auto* lay = new QVBoxLayout(box);
    lay->setContentsMargins(10, 8, 10, 10);
    lay->setSpacing(8);

    auto* hdr = new QLabel(QStringLiteral("Pane Theme & Accent"), box);
    hdr->setObjectName(QStringLiteral("settingsSectionCaption"));
    lay->addWidget(hdr);

    auto* inherit_btn = new QPushButton(QStringLiteral("Inherit global theme"), box);
    connect(inherit_btn, &QPushButton::clicked, this, [this, &menu, base_tokens, pool]() {
        PaneAppearance ap;
        ap.mode = QStringLiteral("inherit");
        set_appearance(ap, base_tokens, pool);
        emit appearance_changed(pane_id_);
        menu.close();
    });
    lay->addWidget(inherit_btn);

    auto* grid = new QGridLayout();
    grid->setSpacing(6);
    const auto& swatches = pane_accent_swatches();
    for (size_t i = 0; i < swatches.size(); ++i) {
        auto* sw = new QPushButton(box);
        sw->setFixedSize(20, 20);
        sw->setCursor(Qt::PointingHandCursor);
        sw->setToolTip(swatches[i].name);
        const QString hex = swatches[i].hex;
        const bool active = appearance_.mode == QStringLiteral("accent") && appearance_.accent == hex;
        sw->setStyleSheet(active
            ? QStringLiteral("background-color: %1; border-radius: 10px; border: 2px solid %2; min-width: 20px; max-width: 20px; min-height: 20px; max-height: 20px; padding: 0px;").arg(hex, base_tokens.text_primary)
            : QStringLiteral("background-color: %1; border-radius: 10px; border: 1px solid %2; min-width: 20px; max-width: 20px; min-height: 20px; max-height: 20px; padding: 0px;").arg(hex, base_tokens.border_subtle));
        connect(sw, &QPushButton::clicked, this, [this, hex, base_tokens, pool]() {
            PaneAppearance ap = appearance_;
            ap.mode = QStringLiteral("accent");
            ap.accent = hex;
            set_appearance(ap, base_tokens, pool);
            emit appearance_changed(pane_id_);
        });
        grid->addWidget(sw, static_cast<int>(i / 7), static_cast<int>(i % 7));
    }
    lay->addLayout(grid);

    auto* tint_row = new QHBoxLayout();
    tint_row->addWidget(new QLabel(QStringLiteral("Tint:"), box));
    auto* slider = new QSlider(Qt::Horizontal, box);
    slider->setRange(0, 20);
    slider->setValue(appearance_.surface_tint);
    auto* val_lbl = new QLabel(QStringLiteral("%1%").arg(appearance_.surface_tint), box);
    val_lbl->setObjectName(QStringLiteral("settingsReadout"));
    connect(slider, &QSlider::valueChanged, this, [this, val_lbl, base_tokens, pool](int v) {
        val_lbl->setText(QStringLiteral("%1%").arg(v));
        PaneAppearance ap = appearance_;
        ap.mode = QStringLiteral("accent");
        ap.surface_tint = v;
        set_appearance(ap, base_tokens, pool);
        emit appearance_changed(pane_id_);
    });
    tint_row->addWidget(slider, 1);
    tint_row->addWidget(val_lbl);
    lay->addLayout(tint_row);

    auto* theme_combo = new QComboBox(box);
    theme_combo->addItem(QStringLiteral("Override theme…"), QString());
    const auto& themes = pool.empty() ? builtin_themes() : pool;
    for (const auto& t : themes) {
        theme_combo->addItem(t.name, t.id);
    }
    if (appearance_.mode == QStringLiteral("theme")) {
        const int idx = theme_combo->findData(appearance_.theme_id);
        if (idx >= 0) theme_combo->setCurrentIndex(idx);
    }
    connect(theme_combo, &QComboBox::activated, this, [this, theme_combo, base_tokens, pool](int idx) {
        const QString tid = theme_combo->itemData(idx).toString();
        if (tid.isEmpty()) return;
        PaneAppearance ap = appearance_;
        ap.mode = QStringLiteral("theme");
        ap.theme_id = tid;
        set_appearance(ap, base_tokens, pool);
        emit appearance_changed(pane_id_);
    });
    lay->addWidget(theme_combo);

    auto* wa = new QWidgetAction(&menu);
    wa->setDefaultWidget(box);
    menu.addAction(wa);
    menu.exec(color_btn_->mapToGlobal(QPoint(0, color_btn_->height())));
}

void PaneLeaf::refresh_icons() {
    new_tab_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("plus"), 13));
    color_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("palette"), 13,
        appearance_.mode == QStringLiteral("accent") ? QColor(appearance_.accent) : QColor()));
    for (int i = 0; i < tabs_->count(); ++i) {
        if (auto* host = tabs_->tabBar()->tabButton(i, QTabBar::RightSide)) {
            if (auto* btn = host->findChild<QPushButton*>(QStringLiteral("tabCloseButton"))) {
                btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 10));
            }
        }
    }
    for (auto* ep : all_explorers()) ep->refresh_icons();
}

bool PaneLeaf::eventFilter(QObject* obj, QEvent* event) {
    if (obj == tabs_->tabBar()) {
        if (event->type() == QEvent::MouseButtonPress) {
            auto* me = static_cast<QMouseEvent*>(event);
            if (me->button() == Qt::MiddleButton) {
                const int idx = tabs_->tabBar()->tabAt(me->position().toPoint());
                if (idx >= 0) {
                    close_tab_at(idx);
                    return true;
                }
            }
        } else if (event->type() == QEvent::MouseButtonDblClick) {
            auto* me = static_cast<QMouseEvent*>(event);
            if (tabs_->tabBar()->tabAt(me->position().toPoint()) < 0) {
                emit new_tab_requested(pane_id_);
                return true;
            }
        }
    }
    if (event->type() == QEvent::MouseButtonPress || event->type() == QEvent::FocusIn) {
        emit focus_requested(pane_id_);
    }
    return QWidget::eventFilter(obj, event);
}

QJsonObject PaneLeaf::serialize() const {
    QJsonObject o;
    o.insert(QStringLiteral("type"), QStringLiteral("pane"));
    o.insert(QStringLiteral("id"), pane_id_);
    QJsonArray arr;
    QString active_tab;
    if (auto* cur = current_explorer()) active_tab = cur->tab_id();
    for (auto* ep : all_explorers()) arr.append(ep->serialize_tab_state());
    o.insert(QStringLiteral("tabs"), arr);
    o.insert(QStringLiteral("active_tab_id"), active_tab);
    o.insert(QStringLiteral("appearance"), appearance_.to_json());
    return o;
}

// ================= PaneContainer =================

PaneContainer::PaneContainer(Translator* translator, PaneFactory factory, QWidget* parent)
    : QWidget(parent), tr_(translator), factory_(std::move(factory)) {
    root_layout_ = new QVBoxLayout(this);
    root_layout_->setContentsMargins(0, 0, 0, 0);
    root_layout_->setSpacing(0);
}

QString PaneContainer::next_pane_id() {
    return QStringLiteral("pane-%1").arg(pane_seq_++);
}

QString PaneContainer::next_tab_id() {
    return QStringLiteral("tab-%1").arg(tab_seq_++);
}

PaneLeaf* PaneContainer::make_leaf(const QString& pane_id) {
    auto* leaf = new PaneLeaf(pane_id, tr_, this);
    connect(leaf, &PaneLeaf::focus_requested, this, [this](const QString& id) {
        if (active_pane_id_ != id) {
            active_pane_id_ = id;
            emit active_pane_changed(id);
        }
    });
    connect(leaf, &PaneLeaf::new_tab_requested, this, [this](const QString& id) {
        QString p;
        if (auto* cur = find_explorer(id)) p = cur->current_path();
        open_new_tab(id, p);
    });
    connect(leaf, &PaneLeaf::last_tab_closed, this, &PaneContainer::close_pane);
    connect(leaf, &PaneLeaf::appearance_changed, this, [this](const QString&) { notify_layout_changed(); });
    connect(leaf->tab_widget(), &QTabWidget::currentChanged, this, [this](int) { notify_layout_changed(); });

    if (auto* btn = leaf->findChild<QPushButton*>(QStringLiteral("paneColorButton"))) {
        connect(btn, &QPushButton::clicked, this, [this, leaf]() {
            leaf->open_color_popover(base_tokens_, theme_pool_);
        });
    }
    return leaf;
}

PaneLeaf* PaneContainer::create_initial_pane(const QString& initial_path) {
    const QString pid = next_pane_id();
    auto* leaf = make_leaf(pid);
    auto* ep = factory_(pid, next_tab_id());
    leaf->add_tab(ep, QString());
    root_widget_ = leaf;
    root_layout_->addWidget(root_widget_, 1);
    active_pane_id_ = pid;
    if (!initial_path.isEmpty()) ep->navigate_to(initial_path, true);
    emit active_pane_changed(pid);
    return leaf;
}

std::vector<PaneLeaf*> PaneContainer::all_leaves() const {
    std::vector<PaneLeaf*> out;
    for (auto* w : findChildren<PaneLeaf*>()) {
        if (w->pane_id() != QStringLiteral("terminal-pane")) out.push_back(w);
    }
    return out;
}

std::vector<ExplorerPane*> PaneContainer::all_explorers() const {
    std::vector<ExplorerPane*> out;
    for (auto* leaf : all_leaves()) {
        for (auto* ep : leaf->all_explorers()) out.push_back(ep);
    }
    return out;
}

PaneLeaf* PaneContainer::active_leaf() const {
    for (auto* leaf : all_leaves()) {
        if (leaf->pane_id() == active_pane_id_) return leaf;
    }
    auto leaves = all_leaves();
    return leaves.empty() ? nullptr : leaves.front();
}

ExplorerPane* PaneContainer::active_explorer() const {
    auto* leaf = active_leaf();
    return leaf ? leaf->current_explorer() : nullptr;
}

ExplorerPane* PaneContainer::find_explorer(const QString& pane_id, const QString& tab_id) const {
    for (auto* leaf : all_leaves()) {
        if (leaf->pane_id() != pane_id) continue;
        if (tab_id.isEmpty()) return leaf->current_explorer();
        for (auto* ep : leaf->all_explorers()) {
            if (ep->tab_id() == tab_id) return ep;
        }
        return leaf->current_explorer();
    }
    return nullptr;
}

void PaneContainer::replace_widget_in_parent(QWidget* old_w, QWidget* new_w) {
    if (old_w == root_widget_) {
        root_layout_->removeWidget(old_w);
        root_widget_ = new_w;
        root_layout_->addWidget(new_w, 1);
        return;
    }
    if (auto* sp = qobject_cast<QSplitter*>(old_w->parentWidget())) {
        const int idx = sp->indexOf(old_w);
        const QList<int> sizes = sp->sizes();
        old_w->setParent(nullptr);
        sp->insertWidget(idx, new_w);
        sp->setSizes(sizes);
    }
}

PaneLeaf* PaneContainer::split_active(Qt::Orientation orientation, const QString& path) {
    PaneLeaf* cur = active_leaf();
    if (!cur) return create_initial_pane(path);

    QString target_path = path;
    if (target_path.isEmpty() && cur->current_explorer()) {
        target_path = pending_path_from_tab_state(cur->current_explorer()->serialize_tab_state());
    }
    if (target_path.isEmpty()) target_path = fallback_path_in_leaf(cur);

    const QString new_pid = next_pane_id();
    PaneLeaf* new_leaf = make_leaf(new_pid);
    auto* ep = factory_(new_pid, next_tab_id());
    new_leaf->add_tab(ep, QString());
    if (inherit_color_on_split_) {
        new_leaf->set_appearance(cur->appearance(), base_tokens_, theme_pool_);
    }

    auto* sp = new QSplitter(orientation, this);
    sp->setChildrenCollapsible(false);
    connect(sp, &QSplitter::splitterMoved, this, [this](int, int) { notify_layout_changed(); });

    replace_widget_in_parent(cur, sp);
    sp->addWidget(cur);
    sp->addWidget(new_leaf);
    sp->setSizes({1000, 1000});

    active_pane_id_ = new_pid;
    if (!target_path.isEmpty()) ep->navigate_to(target_path, true);
    emit active_pane_changed(new_pid);
    notify_layout_changed();
    return new_leaf;
}

void PaneContainer::collapse_single_child_splitters(QSplitter* sp) {
    if (!sp) return;
    if (sp->count() == 1) {
        QWidget* sole = sp->widget(0);
        replace_widget_in_parent(sp, sole);
        sp->deleteLater();
    } else if (sp->count() == 0) {
        sp->deleteLater();
    }
}

void PaneContainer::close_pane(const QString& pane_id) {
    auto leaves = all_leaves();
    if (leaves.size() <= 1) return; // never close last explorer pane

    PaneLeaf* target = nullptr;
    for (auto* l : leaves) {
        if (l->pane_id() == pane_id) { target = l; break; }
    }
    if (!target) return;

    auto* parent_sp = qobject_cast<QSplitter*>(target->parentWidget());
    target->setParent(nullptr);
    target->deleteLater();
    collapse_single_child_splitters(parent_sp);

    auto remaining = all_leaves();
    if (!remaining.empty()) {
        active_pane_id_ = remaining.front()->pane_id();
        emit active_pane_changed(active_pane_id_);
    }
    notify_layout_changed();
}

void PaneContainer::focus_next_pane(int delta) {
    auto leaves = all_leaves();
    if (leaves.size() <= 1) return;
    int idx = 0;
    for (size_t i = 0; i < leaves.size(); ++i) {
        if (leaves[i]->pane_id() == active_pane_id_) { idx = static_cast<int>(i); break; }
    }
    const int n = static_cast<int>(leaves.size());
    const int next = ((idx + delta) % n + n) % n;
    active_pane_id_ = leaves[static_cast<size_t>(next)]->pane_id();
    leaves[static_cast<size_t>(next)]->setFocus();
    emit active_pane_changed(active_pane_id_);
}

void PaneContainer::swap_active_pane() {
    focus_next_pane(1);
}

ExplorerPane* PaneContainer::open_new_tab(const QString& pane_id, const QString& path) {
    PaneLeaf* leaf = nullptr;
    for (auto* l : all_leaves()) {
        if (l->pane_id() == pane_id) { leaf = l; break; }
    }
    if (!leaf) leaf = active_leaf();
    if (!leaf) return nullptr;

    ExplorerPane* cur = leaf->current_explorer();
    QJsonObject st;
    if (cur) st = cur->serialize_tab_state();
    QString target_path = path;
    if (target_path.isEmpty() && cur) target_path = pending_path_from_tab_state(st);
    if (target_path.isEmpty()) target_path = fallback_path_in_leaf(leaf);

    const QString tid = next_tab_id();
    auto* ep = factory_(leaf->pane_id(), tid);
    // New tab (double-click on empty tab bar, +, Ctrl+T, Open in new tab)
    // inherits the previous tab's location and view state: view mode,
    // sort field/order and zoom, not just the path. If the previous tab is
    // still waiting for its first listing, use its pending history path too.
    if (cur) {
        const QString vm = st.value(QStringLiteral("view_mode")).toString();
        if (!vm.isEmpty()) ep->set_view_mode(vm);
        const QString sb = st.value(QStringLiteral("sort_by")).toString();
        const QString so = st.value(QStringLiteral("sort_order")).toString();
        if (!sb.isEmpty()) ep->set_sort(sb, so);
        ep->set_zoom_scale(st.value(QStringLiteral("zoom_scale")).toDouble(1.0));
    }
    leaf->add_tab(ep, QString());
    if (!target_path.isEmpty()) ep->navigate_to(target_path, true);
    notify_layout_changed();
    return ep;
}

void PaneContainer::close_active_tab() {
    if (auto* leaf = active_leaf()) {
        leaf->close_tab_at(leaf->tab_widget()->currentIndex());
        notify_layout_changed();
    }
}

void PaneContainer::restore_closed_tab() {
    if (auto* leaf = active_leaf()) {
        leaf->restore_last_closed_tab([this](const QString& pid, const QString&) {
            return factory_(pid, next_tab_id());
        });
        notify_layout_changed();
    }
}

void PaneContainer::attach_terminal_pane(QWidget* terminal_widget) {
    if (!terminal_widget) return;
    if (terminal_leaf_) {
        terminal_leaf_->show();
        terminal_widget->setFocus();
        return;
    }
    PaneLeaf* parent_leaf = active_leaf();
    if (!parent_leaf) return;

    terminal_hosted_widget_ = terminal_widget;

    // Wrap terminal in PaneLeaf#terminalPane split vertically directly below active explorer pane
    auto* tleaf = new QWidget(this);
    tleaf->setObjectName(QStringLiteral("terminalPane"));
    tleaf->setAttribute(Qt::WA_StyledBackground, true);
    tleaf->setMinimumHeight(80);
    auto* tlay = new QVBoxLayout(tleaf);
    tlay->setContentsMargins(0, 0, 0, 0);
    tlay->setSpacing(0);

    auto* hdr = new QFrame(tleaf);
    hdr->setObjectName(QStringLiteral("terminalHeader"));
    hdr->setFixedHeight(28);
    auto* hlay = new QHBoxLayout(hdr);
    hlay->setContentsMargins(8, 2, 6, 2);
    auto* icon_lbl = new QLabel(hdr);
    icon_lbl->setPixmap(IconRegistry::svg_pixmap(QStringLiteral("terminal"), 13));
    auto* title_lbl = new QLabel(tr_ ? tr_->t("commands.toggleTerminal", QStringLiteral("Terminal")) : QStringLiteral("Terminal"), hdr);
    auto* close_btn = new QPushButton(hdr);
    close_btn->setObjectName(QStringLiteral("tabCloseButton"));
    close_btn->setFixedSize(18, 18);
    close_btn->setCursor(Qt::PointingHandCursor);
    close_btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 11));
    connect(close_btn, &QPushButton::clicked, this, &PaneContainer::terminal_close_requested);
    hlay->addWidget(icon_lbl);
    hlay->addWidget(title_lbl);
    hlay->addStretch(1);
    hlay->addWidget(close_btn);

    tlay->addWidget(hdr);
    terminal_widget->setParent(tleaf);
    terminal_widget->show();
    tlay->addWidget(terminal_widget, 1);

    auto* sp = new QSplitter(Qt::Vertical, this);
    sp->setChildrenCollapsible(false);
    replace_widget_in_parent(parent_leaf, sp);
    sp->addWidget(parent_leaf);
    sp->addWidget(tleaf);
    const int total_h = std::max(400, parent_leaf->height());
    sp->setSizes({std::max(180, total_h - 220), 220});

    terminal_leaf_ = tleaf;
    terminal_widget->setFocus();
}

void PaneContainer::detach_terminal_pane() {
    if (!terminal_leaf_) return;
    // Rescue terminal widget so shell stays alive
    if (terminal_hosted_widget_) {
        terminal_hosted_widget_->hide();
        terminal_hosted_widget_->setParent(nullptr);
    }
    auto* parent_sp = qobject_cast<QSplitter*>(terminal_leaf_->parentWidget());
    terminal_leaf_->setParent(nullptr);
    terminal_leaf_->deleteLater();
    terminal_leaf_ = nullptr;
    collapse_single_child_splitters(parent_sp);
}

void PaneContainer::reapply_themes(const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool) {
    base_tokens_ = base_tokens;
    theme_pool_ = pool;
    for (auto* leaf : all_leaves()) {
        leaf->set_appearance(leaf->appearance(), base_tokens_, theme_pool_);
    }
}

void PaneContainer::refresh_icons() {
    for (auto* leaf : all_leaves()) leaf->refresh_icons();
}

QJsonObject PaneContainer::serialize_widget(QWidget* w) const {
    if (!w || w == terminal_leaf_) return {};
    if (auto* leaf = qobject_cast<PaneLeaf*>(w)) {
        return leaf->serialize();
    }
    if (auto* sp = qobject_cast<QSplitter*>(w)) {
        // Strip terminal_leaf_ if it's one of the children
        std::vector<QWidget*> real_children;
        for (int i = 0; i < sp->count(); ++i) {
            if (sp->widget(i) != terminal_leaf_) real_children.push_back(sp->widget(i));
        }
        if (real_children.size() == 1) return serialize_widget(real_children[0]);
        if (real_children.size() >= 2) {
            QJsonObject o;
            o.insert(QStringLiteral("type"), QStringLiteral("split"));
            const bool horiz = (sp->orientation() == Qt::Horizontal);
            o.insert(QStringLiteral("orientation"), horiz ? QStringLiteral("horizontal") : QStringLiteral("vertical"));
            o.insert(QStringLiteral("direction"), horiz ? QStringLiteral("vertical") : QStringLiteral("horizontal"));
            const QList<int> sizes = sp->sizes();
            const int tot = (sizes.size() >= 2) ? (sizes[0] + sizes[1]) : 0;
            const double ratio = (tot > 0) ? std::clamp(static_cast<double>(sizes[0]) / tot, 0.15, 0.85) : 0.5;
            o.insert(QStringLiteral("ratio"), ratio);
            o.insert(QStringLiteral("first"), serialize_widget(real_children[0]));
            o.insert(QStringLiteral("second"), serialize_widget(real_children[1]));
            return o;
        }
    }
    return {};
}

void PaneContainer::notify_layout_changed() {
    if (!restoring_layout_) emit layout_changed();
}

QJsonObject PaneContainer::serialize_layout() const {
    QJsonObject o;
    o.insert(QStringLiteral("version"), 1);
    o.insert(QStringLiteral("active_pane_id"), active_pane_id_);
    o.insert(QStringLiteral("root"), serialize_widget(root_widget_));
    return o;
}

QWidget* PaneContainer::restore_node(const QJsonObject& node, const QString& fallback_path) {
    const QString type = node.value(QStringLiteral("type")).toString();
    if (type == QStringLiteral("split")) {
        const QString ori = node.value(QStringLiteral("orientation")).toString(QStringLiteral("horizontal"));
        auto* sp = new QSplitter(ori == QStringLiteral("vertical") ? Qt::Vertical : Qt::Horizontal, this);
        sp->setChildrenCollapsible(false);
        connect(sp, &QSplitter::splitterMoved, this, [this](int, int) { notify_layout_changed(); });
        QWidget* a = restore_node(node.value(QStringLiteral("first")).toObject(), fallback_path);
        QWidget* b = restore_node(node.value(QStringLiteral("second")).toObject(), fallback_path);
        sp->addWidget(a);
        sp->addWidget(b);
        const double ratio = std::clamp(node.value(QStringLiteral("ratio")).toDouble(0.5), 0.15, 0.85);
        sp->setSizes({static_cast<int>(ratio * 1000), static_cast<int>((1.0 - ratio) * 1000)});
        return sp;
    }

    QString pid = node.value(QStringLiteral("id")).toString();
    if (pid.isEmpty() || pid == QStringLiteral("terminal-pane")) pid = next_pane_id();
    auto* leaf = make_leaf(pid);

    const QJsonArray tabs = node.value(QStringLiteral("tabs")).toArray();
    const QString active_tid = node.value(QStringLiteral("active_tab_id")).toString();
    int active_idx = 0;

    if (tabs.isEmpty()) {
        auto* ep = factory_(pid, next_tab_id());
        leaf->add_tab(ep, QString());
        if (!fallback_path.isEmpty()) ep->navigate_to(fallback_path, true);
    } else {
        for (int i = 0; i < tabs.size(); ++i) {
            const QJsonObject tobj = tabs[i].toObject();
            QString tid = tobj.value(QStringLiteral("id")).toString();
            if (tid.isEmpty()) tid = next_tab_id();
            auto* ep = factory_(pid, tid);
            leaf->add_tab(ep, QString());
            ep->restore_tab_state(tobj);
            if (tid == active_tid) active_idx = i;
        }
        leaf->select_tab_index(active_idx);
    }

    if (node.value(QStringLiteral("appearance")).isObject()) {
        leaf->set_appearance(PaneAppearance::from_json(node.value(QStringLiteral("appearance")).toObject()), base_tokens_, theme_pool_);
    }
    return leaf;
}

void PaneContainer::restore_layout(const QJsonObject& layout_obj, const QString& fallback_path) {
    restoring_layout_ = true;
    detach_terminal_pane();
    if (root_widget_) {
        root_layout_->removeWidget(root_widget_);
        root_widget_->deleteLater();
        root_widget_ = nullptr;
    }

    const QJsonObject root_node = layout_obj.contains(QStringLiteral("root"))
        ? layout_obj.value(QStringLiteral("root")).toObject()
        : layout_obj;

    if (root_node.isEmpty()) {
        create_initial_pane(fallback_path);
        restoring_layout_ = false;
        return;
    }

    root_widget_ = restore_node(root_node, fallback_path);
    root_layout_->addWidget(root_widget_, 1);

    const QString wanted = layout_obj.value(QStringLiteral("active_pane_id")).toString();
    auto leaves = all_leaves();
    active_pane_id_ = leaves.empty() ? QString() : leaves.front()->pane_id();
    for (auto* l : leaves) {
        if (l->pane_id() == wanted) { active_pane_id_ = wanted; break; }
    }
    restoring_layout_ = false;
    emit active_pane_changed(active_pane_id_);
}

} // namespace sucuri
