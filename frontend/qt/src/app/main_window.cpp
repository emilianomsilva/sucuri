#include "app/main_window.hpp"
#include "app/command_palette.hpp"
#include "chrome/app_bar.hpp"
#include "chrome/ribbon.hpp"
#include "chrome/toolbar.hpp"
#include "core/format.hpp"
#include "core/icon_registry.hpp"
#include "core/keymap.hpp"
#include "dialogs/all_dialogs.hpp"
#include "dialogs/settings_dialog.hpp"
#include "explorer/explorer_pane.hpp"
#include "layout/pane_container.hpp"
#include "widgets/global_finder.hpp"
#include "widgets/preview_panel.hpp"
#include "widgets/search_panel.hpp"
#include "widgets/sidebar_widget.hpp"
#include "widgets/terminal_panel.hpp"
#include "widgets/transfers_panel.hpp"

#include <QAction>
#include <QApplication>
#include <QClipboard>
#include <QCloseEvent>
#include <QDir>
#include <QFileInfo>
#include <QHBoxLayout>
#include <QJsonDocument>
#include <QLineEdit>
#include <QMessageBox>
#include <QMimeData>
#include <QPixmap>
#include <QPixmapCache>
#include <QPlainTextEdit>
#include <QTextEdit>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

MainWindow::MainWindow(const SucuriCallbacks& callbacks, QWidget* parent)
    : QMainWindow(parent), callbacks_(callbacks), settings_(Settings::defaults()) {
    setWindowTitle(QStringLiteral("Sucuri"));
    resize(1200, 800);

    active_theme_ = apply_theme_to_app(qobject_cast<QApplication*>(QApplication::instance()), this, settings_, extra_themes_);
    setup_ui();
    wire_shortcuts();

    connect(qApp, &QApplication::focusChanged, this, [this](QWidget*, QWidget* now) {
        update_focus_guard(now);
    });

    // Apply app icon
    const QIcon icon = IconRegistry::build_app_icon(settings_.appearance.app_icon, active_theme_.scheme);
    setWindowIcon(icon);
    if (qApp) qApp->setWindowIcon(icon);
    app_bar_->set_app_icon(icon);
}

void MainWindow::setup_ui() {
    auto* central = new QWidget(this);
    auto* root_layout = new QVBoxLayout(central);
    root_layout->setContentsMargins(0, 0, 0, 0);
    root_layout->setSpacing(0);

    // Top Chrome: AppBar (34px) + Inline Minimal Toolbar + Collapsible Ribbon
    app_bar_ = new AppBar(&translator_, central);
    minimal_toolbar_ = new MinimalToolbar(&translator_, app_bar_);
    app_bar_->set_inline_toolbar(minimal_toolbar_);
    ribbon_ = new Ribbon(&translator_, central);

    root_layout->addWidget(app_bar_);
    root_layout->addWidget(ribbon_);

    // Main body: Sidebar + PaneContainer + PreviewResizeHandle + PreviewPanel
    body_layout_ = new QHBoxLayout();
    body_layout_->setContentsMargins(0, 0, 0, 0);
    body_layout_->setSpacing(0);

    sidebar_ = new SidebarWidget(&translator_, central);
    pane_container_ = new PaneContainer(&translator_, [this](const QString& pid, const QString& tid) {
        return create_explorer_pane(pid, tid);
    }, central);

    preview_handle_ = new PreviewResizeHandle(central);
    preview_panel_ = new PreviewPanel(&translator_, central);
    preview_panel_->set_theme_tokens(active_theme_.tokens);
    preview_handle_->hide();
    preview_panel_->hide();

    preview_handle_->on_drag_delta = [this](int dx) {
        const int next_w = std::clamp(preview_panel_->width() - dx, 120, std::max(240, width() / 2));
        preview_panel_->setFixedWidth(next_w);
    };

    body_layout_->addWidget(sidebar_);
    body_layout_->addWidget(pane_container_, 1);
    body_layout_->addWidget(preview_handle_);
    body_layout_->addWidget(preview_panel_);
    root_layout->addLayout(body_layout_, 1);

    // Bottom auxiliary panels (lazy-shown): Search, GlobalFinder, Transfers
    bottom_layout_ = new QVBoxLayout();
    bottom_layout_->setContentsMargins(0, 0, 0, 0);
    bottom_layout_->setSpacing(0);

    search_panel_ = new SearchPanel(&translator_, central);
    search_panel_->hide();
    global_finder_ = new GlobalFinder(&translator_, central);
    global_finder_->hide();
    transfers_panel_ = new TransfersPanel(&translator_, central);
    transfers_panel_->hide();

    bottom_layout_->addWidget(search_panel_);
    bottom_layout_->addWidget(global_finder_);
    bottom_layout_->addWidget(transfers_panel_);
    root_layout->addLayout(bottom_layout_);

    setCentralWidget(central);

    // Terminal widget (detached until toggled, then split directly below active explorer pane!)
    terminal_panel_ = new TerminalPanel();
    terminal_panel_->hide();
    apply_terminal_theme();

    // Wire chrome
    connect(app_bar_, &AppBar::ribbon_tab_clicked, this, [this](int idx) {
        if (!ribbon_collapsed_ && ribbon_->current_tab() == idx) {
            ribbon_collapsed_ = true;
        } else {
            ribbon_collapsed_ = false;
            ribbon_->set_current_tab(idx);
        }
        settings_.layout.ribbon_collapsed = ribbon_collapsed_;
        sync_chrome_state();
        emit_settings_changed();
    });
    connect(app_bar_, &AppBar::toolbar_mode_changed, this, [this](const QString& mode) {
        settings_.layout.toolbar_mode = mode;
        sync_chrome_state();
        emit_settings_changed();
    });
    connect(app_bar_, &AppBar::palette_requested, this, &MainWindow::open_command_palette);
    connect(app_bar_, &AppBar::settings_requested, this, &MainWindow::open_settings_dialog);
    connect(minimal_toolbar_, &MinimalToolbar::command_clicked, this, &MainWindow::dispatch_command);
    connect(ribbon_, &Ribbon::command_clicked, this, &MainWindow::dispatch_command);

    // Wire sidebar
    connect(sidebar_, &SidebarWidget::location_selected, this, [this](const QString& path) {
        if (auto* ep = pane_container_->active_explorer()) ep->navigate_to(path, true);
    });
    connect(sidebar_, &SidebarWidget::connect_server_requested, this, &MainWindow::open_connect_server_dialog);
    connect(sidebar_, &SidebarWidget::mount_requested, this, [this](const QString& device) {
        QJsonObject o;
        o.insert(QStringLiteral("device"), device);
        emit_action(QStringLiteral("system.mount"), o);
    });
    connect(sidebar_, &SidebarWidget::unmount_requested, this, [this](const QString& path) {
        QJsonObject o;
        o.insert(QStringLiteral("path"), path);
        emit_action(QStringLiteral("system.unmount"), o);
    });
    connect(sidebar_, &SidebarWidget::eject_requested, this, [this](const QString& path) {
        QJsonObject o;
        o.insert(QStringLiteral("path"), path);
        emit_action(QStringLiteral("system.eject"), o);
    });
    connect(sidebar_, &SidebarWidget::width_changed, this, [this](int w) {
        settings_.layout.sidebar_width = w;
        emit_settings_changed();
    });
    connect(sidebar_, &SidebarWidget::collapsed_sections_changed, this, [this](const QStringList& ids) {
        settings_.layout.collapsed_sections = ids;
        emit_settings_changed();
    });
    connect(sidebar_, &SidebarWidget::bookmarks_reordered, this, [this](const QStringList& order) {
        settings_.layout.bookmark_order = order;
        // Reorder the FULL bookmark list (GTK-imported + favorites);
        // entries the sidebar order does not mention keep their place at
        // the end instead of being dropped.
        std::vector<BookmarkItem> reordered;
        for (const QString& p : order)
            for (const auto& b : bookmarks_)
                if (b.path == p) reordered.push_back(b);
        for (const auto& b : bookmarks_)
            if (!order.contains(b.path)) reordered.push_back(b);
        bookmarks_ = reordered;
        emit_bookmarks_changed();
    });
    connect(sidebar_, &SidebarWidget::bookmark_renamed, this, [this](const QString& path, const QString& lbl) {
        settings_.layout.favorite_labels.insert(path, lbl);
        bool found = false;
        for (auto& b : bookmarks_) {
            if (b.path == path) { b.label = lbl; found = true; break; }
        }
        if (!found) bookmarks_.push_back({path, lbl});
        emit_bookmarks_changed();
    });
    connect(sidebar_, &SidebarWidget::bookmark_removed, this, [this](const QString& path) {
        settings_.layout.favorites.removeAll(path);
        settings_.layout.bookmark_order.removeAll(path);
        settings_.layout.favorite_labels.remove(path);
        bookmarks_.erase(std::remove_if(bookmarks_.begin(), bookmarks_.end(),
                                        [&path](const BookmarkItem& b) { return b.path == path; }),
                         bookmarks_.end());
        emit_bookmarks_changed();
    });

    // Wire PaneContainer
    connect(pane_container_, &PaneContainer::layout_changed, this, [this]() {
        if (callbacks_.on_layout_changed) {
            const QByteArray json = QJsonDocument(collect_session_layout()).toJson(QJsonDocument::Compact);
            callbacks_.on_layout_changed(callbacks_.user_data, json.constData());
        }
    });
    connect(pane_container_, &PaneContainer::terminal_close_requested, this, &MainWindow::toggle_terminal);

    // Wire Preview
    connect(preview_panel_, &PreviewPanel::open_external_requested, this, [this](const QString& path) {
        if (callbacks_.on_open_paths) {
            QJsonArray arr; arr.append(path);
            const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            callbacks_.on_open_paths(callbacks_.user_data, json.constData());
        }
    });
    connect(preview_panel_, &PreviewPanel::pdf_page_requested, this, [this](const QString& path, int page, double zoom) {
        if (callbacks_.on_request_pdf_page) {
            const QByteArray p = path.toUtf8();
            callbacks_.on_request_pdf_page(callbacks_.user_data, p.constData(), page, zoom);
        }
    });

    // Wire Search
    connect(search_panel_, &SearchPanel::search_started, this, [this](const QString& job_id, QJsonObject opts) {
        if (callbacks_.on_search_start) {
            const QString root = pane_container_->active_explorer() ? pane_container_->active_explorer()->current_path() : QDir::homePath();
            opts.insert(QStringLiteral("root"), root);
            const QByteArray jid = job_id.toUtf8();
            const QByteArray ojson = QJsonDocument(opts).toJson(QJsonDocument::Compact);
            callbacks_.on_search_start(callbacks_.user_data, jid.constData(), ojson.constData());
        }
    });
    connect(search_panel_, &SearchPanel::search_stopped, this, [this](const QString& job_id) {
        if (callbacks_.on_search_stop) {
            const QByteArray jid = job_id.toUtf8();
            callbacks_.on_search_stop(callbacks_.user_data, jid.constData());
        }
    });
    connect(search_panel_, &SearchPanel::hit_activated, this, [this](const QString& path) {
        if (auto* ep = pane_container_->active_explorer()) {
            const QFileInfo fi(path);
            if (fi.isDir()) ep->navigate_to(path, true);
            else {
                ep->navigate_to(fi.absolutePath(), true);
                ep->select_paths({path});
            }
        }
    });
    connect(search_panel_, &SearchPanel::closed, this, [this]() { search_panel_->hide(); });

    // Wire GlobalFinder (Escape closes cleanly!)
    connect(global_finder_, &GlobalFinder::query_changed, this, [this](const QString& q) {
        if (callbacks_.on_global_find) {
            const QByteArray utf8 = q.toUtf8();
            callbacks_.on_global_find(callbacks_.user_data, utf8.constData());
        }
    });
    connect(global_finder_, &GlobalFinder::activated, this, [this](const QString& path) {
        global_finder_->hide();
        if (auto* ep = pane_container_->active_explorer()) {
            const QFileInfo fi(path);
            if (fi.isDir()) ep->navigate_to(path, true);
            else {
                ep->navigate_to(fi.absolutePath(), true);
                ep->select_paths({path});
            }
        }
    });
    connect(global_finder_, &GlobalFinder::closed, this, [this]() { global_finder_->hide(); });

    // Wire Transfers
    connect(transfers_panel_, &TransfersPanel::control_requested, this, [this](const QString& jid, const QString& op) {
        if (callbacks_.on_transfer_control) {
            const QByteArray j = jid.toUtf8(), o = op.toUtf8();
            callbacks_.on_transfer_control(callbacks_.user_data, j.constData(), o.constData());
        }
    });
    connect(transfers_panel_, &TransfersPanel::conflict_resolved, this,
            [this](const QString& jid, const QString& cid, const QString& choice, bool all) {
        if (callbacks_.on_transfer_resolve) {
            const QByteArray j = jid.toUtf8(), c = cid.toUtf8(), ch = choice.toUtf8();
            callbacks_.on_transfer_resolve(callbacks_.user_data, j.constData(), c.constData(), ch.constData(), all ? 1 : 0);
        }
    });
    connect(transfers_panel_, &TransfersPanel::closed, this, [this]() { transfers_panel_->hide(); });

    // Wire Terminal PTY
    connect(terminal_panel_, &TerminalPanel::input_submitted, this, [this](const QByteArray& bytes) {
        if (callbacks_.on_pty_input) {
            callbacks_.on_pty_input(callbacks_.user_data, "main", bytes.constData(), static_cast<size_t>(bytes.size()));
        }
    });
    connect(terminal_panel_, &TerminalPanel::size_changed, this, [this](int cols, int rows) {
        if (pty_started_ && callbacks_.on_pty_resize) {
            callbacks_.on_pty_resize(callbacks_.user_data, "main", cols, rows);
        }
    });

    // Initial pane (default home)
    pane_container_->create_initial_pane(QString());
    sync_chrome_state();
}

ExplorerPane* MainWindow::create_explorer_pane(const QString& pane_id, const QString& tab_id) {
    auto* ep = new ExplorerPane(pane_id, tab_id, &translator_, this);
    ep->apply_settings(settings_);
    ep->set_view_mode(settings_.layout.default_view_mode);
    ep->set_user_actions(user_actions_);
    // Persist per-tab view mode and navigation live (session.json).
    connect(ep, &ExplorerPane::view_mode_changed, pane_container_, [this](const QString&) {
        pane_container_->notify_layout_changed();
    });
    connect(ep, &ExplorerPane::zoom_changed, pane_container_, [this](double) {
        pane_container_->notify_layout_changed();
    });
    connect(ep, &ExplorerPane::current_path_changed, pane_container_, [this](const QString&, const QString&, const QString&) {
        pane_container_->notify_layout_changed();
    });

    connect(ep, &ExplorerPane::navigate_requested, this,
            [this](const QString& pid, const QString& tid, const QString& path, const QJsonObject& opts) {
        if (callbacks_.on_navigate) {
            const QByteArray p = pid.toUtf8(), t = tid.toUtf8(), pa = path.toUtf8();
            const QByteArray oj = QJsonDocument(opts).toJson(QJsonDocument::Compact);
            callbacks_.on_navigate(callbacks_.user_data, p.constData(), t.constData(), pa.constData(), oj.constData());
        }
    });
    connect(ep, &ExplorerPane::open_paths_requested, this, [this](const QStringList& paths, bool shift) {
        if (paths.isEmpty()) return;
        if (shift && paths.size() == 1) {
            RunProgramChoiceDialog dlg(paths.first(), this);
            if (dlg.exec() == QDialog::Accepted && !dlg.choice().isEmpty()) {
                QJsonObject o;
                o.insert(QStringLiteral("path"), paths.first());
                o.insert(QStringLiteral("choice"), dlg.choice());
                emit_action(QStringLiteral("file.runProgramChoice"), o);
                return;
            }
        }
        if (callbacks_.on_open_paths) {
            QJsonArray arr;
            for (const QString& p : paths) arr.append(p);
            const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            callbacks_.on_open_paths(callbacks_.user_data, json.constData());
        }
    });
    connect(ep, &ExplorerPane::selection_changed, this, [this](const QString& pid, const QStringList& paths) {
        if (callbacks_.on_select_entries) {
            QJsonArray arr;
            for (const QString& p : paths) arr.append(p);
            const QByteArray pj = pid.toUtf8();
            const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            callbacks_.on_select_entries(callbacks_.user_data, pj.constData(), json.constData());
        }
        if (preview_panel_->isVisible()) {
            if (paths.isEmpty()) {
                preview_panel_->clear_preview();
            } else if (callbacks_.on_request_preview) {
                preview_panel_->set_loading(paths.first());
                const QByteArray p = paths.first().toUtf8();
                callbacks_.on_request_preview(callbacks_.user_data, p.constData());
            }
        }
    });
    connect(ep, &ExplorerPane::rename_committed, this, [this](const QString& old_path, const QString& new_name) {
        QJsonObject o;
        o.insert(QStringLiteral("path"), old_path);
        o.insert(QStringLiteral("target"), new_name);
        emit_action(QStringLiteral("fs.rename"), o);
    });
    connect(ep, &ExplorerPane::favorite_toggled, this, [this](const QString& path, bool fav) {
        if (fav) {
            if (!settings_.layout.favorites.contains(path)) settings_.layout.favorites.append(path);
            if (!settings_.layout.bookmark_order.contains(path)) settings_.layout.bookmark_order.append(path);
            const bool present = std::any_of(bookmarks_.begin(), bookmarks_.end(),
                                             [&path](const BookmarkItem& b) { return b.path == path; });
            if (!present) bookmarks_.push_back({path, settings_.layout.favorite_labels.value(path)});
        } else {
            settings_.layout.favorites.removeAll(path);
            settings_.layout.bookmark_order.removeAll(path);
            bookmarks_.erase(std::remove_if(bookmarks_.begin(), bookmarks_.end(),
                                            [&path](const BookmarkItem& b) { return b.path == path; }),
                             bookmarks_.end());
        }
        emit_bookmarks_changed();
    });
    connect(ep, &ExplorerPane::context_action_requested, this, &MainWindow::handle_pane_context_action);
    connect(ep, &ExplorerPane::drop_paths_requested, this, [this](const QStringList& srcs, const QString& dest, bool copy) {
        QJsonObject o;
        QJsonArray arr;
        for (const QString& s : srcs) arr.append(s);
        o.insert(QStringLiteral("srcs"), arr);
        o.insert(QStringLiteral("dest_dir"), dest);
        o.insert(QStringLiteral("kind"), copy ? QStringLiteral("copy") : QStringLiteral("move"));
        emit_action(QStringLiteral("transfer.start"), o);
    });
    connect(ep, &ExplorerPane::request_thumbnail, this, [this](const QString& path, int sz) {
        if (callbacks_.on_request_thumbnail) {
            const QByteArray p = path.toUtf8();
            callbacks_.on_request_thumbnail(callbacks_.user_data, p.constData(), sz);
        }
    });
    connect(ep, &ExplorerPane::request_folder_sizes, this, [this](const QString& pid, const QStringList& dirs) {
        if (callbacks_.on_sizer_request) {
            QJsonArray arr;
            for (const QString& d : dirs) arr.append(d);
            const QByteArray p = pid.toUtf8();
            const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            callbacks_.on_sizer_request(callbacks_.user_data, p.constData(), json.constData());
        }
    });
    connect(ep, &ExplorerPane::close_pane_requested, pane_container_, &PaneContainer::close_pane);
    connect(ep, &ExplorerPane::column_chooser_requested, this, &MainWindow::open_column_chooser);

    return ep;
}

void MainWindow::wire_shortcuts() {
    for (auto* a : shortcut_actions_) {
        removeAction(a);
        a->deleteLater();
    }
    shortcut_actions_.clear();
    saved_guarded_seqs_.clear();

    const ResolvedKeymap rk = Keymap::resolve(settings_.shortcuts.profile, settings_.shortcuts.custom_bindings);
    QSet<QString> claimed;

    for (auto it = rk.bindings.begin(); it != rk.bindings.end(); ++it) {
        const QString id = it.key();
        const QString seq_str = it.value();
        auto* act = new QAction(id, this);
        act->setShortcutContext(Qt::WindowShortcut);
        if (!seq_str.isEmpty() && !claimed.contains(seq_str.toLower())) {
            const QKeySequence ks = Keymap::to_qkeysequence(seq_str);
            if (!ks.isEmpty()) {
                QList<QKeySequence> seqs{ks};
                if (id == QStringLiteral("refresh")) seqs.append(QKeySequence(Qt::CTRL | Qt::Key_R));
                else if (id == QStringLiteral("file.redo")) seqs.append(QKeySequence(Qt::CTRL | Qt::Key_Y));
                act->setShortcuts(seqs);
                claimed.insert(seq_str.toLower());
                if (!Keymap::allowed_in_text_input(id)) saved_guarded_seqs_.insert(id, ks);
            }
        }
        connect(act, &QAction::triggered, this, [this, id]() { dispatch_command(id); });
        addAction(act);
        shortcut_actions_.insert(id, act);
    }

    // Ctrl+1..9 tab selection
    for (int d = 1; d <= 9; ++d) {
        auto* act = new QAction(QStringLiteral("tab.digit.%1").arg(d), this);
        act->setShortcut(QKeySequence(Qt::CTRL | (Qt::Key_0 + d)));
        connect(act, &QAction::triggered, this, [this, d]() {
            if (auto* leaf = pane_container_->active_leaf()) leaf->select_tab_index(d - 1);
        });
        addAction(act);
        shortcut_actions_.insert(act->text(), act);
    }

    minimal_toolbar_->rebuild(rk.bindings);
    ribbon_->set_shortcuts(rk.bindings);
}

void MainWindow::update_focus_guard(QWidget* now) {
    const bool in_input = now && (qobject_cast<QLineEdit*>(now) || qobject_cast<QTextEdit*>(now) ||
                                  qobject_cast<QPlainTextEdit*>(now) || now == terminal_panel_);
    if (in_input == input_shortcuts_suppressed_) return;
    input_shortcuts_suppressed_ = in_input;

    for (auto it = saved_guarded_seqs_.begin(); it != saved_guarded_seqs_.end(); ++it) {
        if (auto* act = shortcut_actions_.value(it.key(), nullptr)) {
            act->setShortcut(in_input ? QKeySequence() : it.value());
        }
    }
}

void MainWindow::sync_chrome_state() {
    const bool is_ribbon = (settings_.layout.toolbar_mode == QStringLiteral("ribbon"));
    app_bar_->set_toolbar_mode(settings_.layout.toolbar_mode);
    app_bar_->set_ribbon_tabs(ribbon_->tab_labels(), ribbon_->current_tab(), is_ribbon && !ribbon_collapsed_);
    ribbon_->set_density(settings_.layout.ribbon_density);
    ribbon_->setVisible(is_ribbon && !ribbon_collapsed_);
}

void MainWindow::apply_sidebar_position() {
    sidebar_->setVisible(settings_.layout.show_sidebar);
    sidebar_->set_sidebar_width(settings_.layout.sidebar_width);
    sidebar_->set_handle_edge(settings_.layout.sidebar_position);
    sidebar_->set_collapsed_sections(settings_.layout.collapsed_sections);

    body_layout_->removeWidget(sidebar_);
    if (settings_.layout.sidebar_position == QStringLiteral("right")) {
        body_layout_->addWidget(sidebar_);
    } else {
        body_layout_->insertWidget(0, sidebar_);
    }
}

void MainWindow::apply_terminal_theme() {
    ThemeTokens tt = active_theme_.tokens;
    if (settings_.appearance.terminal_theme != QStringLiteral("auto")) {
        auto pool = builtin_themes();
        for (const auto& t : extra_themes_) pool.push_back(t);
        for (const auto& t : pool) {
            if (t.id == settings_.appearance.terminal_theme) { tt = t.tokens; break; }
        }
    }
    terminal_panel_->apply_appearance(settings_.appearance.mono_font_family, settings_.appearance.font_size, tt);
}

void MainWindow::toggle_terminal() {
    if (pane_container_->is_terminal_attached()) {
        pane_container_->detach_terminal_pane();
    } else {
        pane_container_->attach_terminal_pane(terminal_panel_);
        if (!pty_started_ && callbacks_.on_pty_open) {
            pty_started_ = true;
            const QString cwd = pane_container_->active_explorer() ? pane_container_->active_explorer()->current_path() : QDir::homePath();
            const QByteArray c = cwd.toUtf8();
            callbacks_.on_pty_open(callbacks_.user_data, "main", terminal_panel_->cols(), terminal_panel_->rows(), c.constData());
        }
    }
}

void MainWindow::toggle_preview() {
    const bool show = !preview_panel_->isVisible();
    preview_handle_->setVisible(show);
    preview_panel_->setVisible(show);
    if (show) {
        if (auto* ep = pane_container_->active_explorer()) {
            const QStringList sel = ep->selected_paths();
            if (!sel.isEmpty() && callbacks_.on_request_preview) {
                preview_panel_->set_loading(sel.first());
                const QByteArray p = sel.first().toUtf8();
                callbacks_.on_request_preview(callbacks_.user_data, p.constData());
            }
        }
    }
}

void MainWindow::toggle_search() {
    const bool show = !search_panel_->isVisible();
    search_panel_->setVisible(show);
    if (show) search_panel_->focus_input();
}

void MainWindow::toggle_global_finder() {
    const bool show = !global_finder_->isVisible();
    global_finder_->setVisible(show);
    if (show) global_finder_->focus_input();
}

void MainWindow::toggle_transfers() {
    transfers_panel_->setVisible(!transfers_panel_->isVisible());
}

std::vector<CommandInfo> MainWindow::build_command_list() const {
    const ResolvedKeymap rk = Keymap::resolve(settings_.shortcuts.profile, settings_.shortcuts.custom_bindings);
    std::vector<CommandInfo> cmds;
    for (const auto& entry : Keymap::catalog()) {
        CommandInfo c;
        c.id = entry.id;
        c.title = translator_.t(entry.label_key.toUtf8().constData(), entry.fallback_label);
        c.shortcut = rk.bindings.value(entry.id);
        const int dot = entry.id.indexOf(QLatin1Char('.'));
        c.group = (dot > 0) ? entry.id.left(dot) : QStringLiteral("general");
        cmds.push_back(std::move(c));
    }
    // Extra chrome commands
    const std::vector<std::tuple<const char*, const char*, const char*>> extras = {
        {"sort.name", "Sort by Name", "sort"},
        {"sort.size", "Sort by Size", "sort"},
        {"sort.modified", "Sort by Modified", "sort"},
        {"sort.order", "Toggle Sort Order", "sort"},
        {"file.openEditor", "Open in Editor", "file"},
        {"tools.hash", "Compute SHA-256 Hash", "tools"},
        {"tools.compress", "Compress Selection…", "tools"},
        {"gvfs.connect", "Connect to Server…", "tools"},
        {"view.columnsChooser", "Choose Columns…", "view"},
    };
    for (const auto& [id, title, grp] : extras) {
        cmds.push_back({QString::fromLatin1(id), QString::fromLatin1(title), {}, {}, QString::fromLatin1(grp), {}, true});
    }
    return cmds;
}

void MainWindow::open_command_palette() {
    CommandPalette dlg(&translator_, this);
    dlg.set_commands(build_command_list());
    connect(&dlg, &CommandPalette::command_triggered, this, &MainWindow::dispatch_command);
    dlg.open_palette();
}

void MainWindow::open_settings_dialog() {
    std::vector<ThemeDefinition> all = builtin_themes();
    for (const auto& t : extra_themes_) all.push_back(t);
    SettingsDialog dlg(settings_, all, &translator_, this);
    connect(&dlg, &SettingsDialog::settings_changed, this, [this](const Settings& s) {
        set_settings(s, true);
    });
    connect(&dlg, &SettingsDialog::theme_imported, this, [this](const ThemeDefinition& def) {
        bool replaced = false;
        for (auto& existing : extra_themes_) {
            if (existing.id == def.id) { existing = def; replaced = true; break; }
        }
        if (!replaced) extra_themes_.push_back(def);
        emit_action(QStringLiteral("config.import_theme"), def.to_json());
    });
    connect(&dlg, &SettingsDialog::default_manager_toggled, this, [this](bool en) {
        QJsonObject o; o.insert(QStringLiteral("enable"), en);
        emit_action(QStringLiteral("system.set_default_manager"), o);
    });
    dlg.exec();
}

void MainWindow::open_column_chooser() {
    ColumnChooserDialog dlg(settings_.layout.list_columns, settings_.layout.grid_captions, this);
    if (dlg.exec() == QDialog::Accepted) {
        settings_.layout.list_columns = dlg.selected_columns();
        settings_.layout.grid_captions = dlg.selected_captions();
        settings_.normalize();
        for (auto* ep : pane_container_->all_explorers()) ep->apply_settings(settings_);
        emit_settings_changed();
    }
}

void MainWindow::open_connect_server_dialog() {
    ConnectServerDialog dlg(this);
    if (dlg.exec() == QDialog::Accepted) {
        emit_action(QStringLiteral("gvfs.mount_remote"), dlg.result_json());
    }
}

void MainWindow::cycle_theme() {
    const auto& builtins = builtin_themes();
    int cur = 0;
    for (size_t i = 0; i < builtins.size(); ++i) {
        if (builtins[i].id == settings_.appearance.theme_id) { cur = static_cast<int>(i); break; }
    }
    const auto& next = builtins[(cur + 1) % builtins.size()];
    Settings updated = settings_;
    updated.appearance.theme_id = next.id;
    updated.appearance.color_scheme = next.scheme;
    set_settings(updated, true);
}

void MainWindow::dispatch_command(const QString& id) {
    ExplorerPane* ep = pane_container_->active_explorer();
    const QString cwd = ep ? ep->current_path() : QDir::homePath();
    const QStringList sel = ep ? ep->selected_paths() : QStringList{};

    if (id == QStringLiteral("nav.up") && ep) ep->go_up();
    else if (id == QStringLiteral("nav.back") && ep) ep->go_back();
    else if (id == QStringLiteral("nav.forward") && ep) ep->go_forward();
    else if (id == QStringLiteral("nav.home") && ep) ep->navigate_to(QDir::homePath(), true);
    else if (id == QStringLiteral("nav.address") && ep) ep->focus_address_bar();
    else if (id == QStringLiteral("nav.bookmarkCurrent") && ep) {
        bool changed = false;
        if (!settings_.layout.favorites.contains(cwd)) {
            settings_.layout.favorites.append(cwd);
            settings_.layout.bookmark_order.append(cwd);
            changed = true;
        }
        const bool present = std::any_of(bookmarks_.begin(), bookmarks_.end(),
                                         [&cwd](const BookmarkItem& b) { return b.path == cwd; });
        if (!present) {
            bookmarks_.push_back({cwd, settings_.layout.favorite_labels.value(cwd)});
            changed = true;
        }
        if (changed) {
            emit_bookmarks_changed();
            ep->show_toast(QStringLiteral("Added to bookmarks"));
        }
    }
    else if (id == QStringLiteral("tab.new")) pane_container_->open_new_tab(pane_container_->active_pane_id(), cwd);
    else if (id == QStringLiteral("tab.close")) pane_container_->close_active_tab();
    else if (id == QStringLiteral("tab.restoreClosed")) pane_container_->restore_closed_tab();
    else if (id == QStringLiteral("tab.next")) { if (auto* l = pane_container_->active_leaf()) l->next_tab(); }
    else if (id == QStringLiteral("tab.prev")) { if (auto* l = pane_container_->active_leaf()) l->prev_tab(); }
    else if (id == QStringLiteral("split.vertical")) pane_container_->split_active(Qt::Horizontal, cwd);
    else if (id == QStringLiteral("split.horizontal")) pane_container_->split_active(Qt::Vertical, cwd);
    else if (id == QStringLiteral("pane.close")) pane_container_->close_pane(pane_container_->active_pane_id());
    else if (id == QStringLiteral("pane.next") || id == QStringLiteral("pane.focusRight") || id == QStringLiteral("pane.focusDown")) pane_container_->focus_next_pane(1);
    else if (id == QStringLiteral("pane.prev") || id == QStringLiteral("pane.focusLeft") || id == QStringLiteral("pane.focusUp")) pane_container_->focus_next_pane(-1);
    else if (id == QStringLiteral("pane.swap")) pane_container_->swap_active_pane();
    else if (id == QStringLiteral("view.list") && ep) ep->set_view_mode(QStringLiteral("list"));
    else if (id == QStringLiteral("view.grid") && ep) ep->set_view_mode(QStringLiteral("grid"));
    else if (id == QStringLiteral("view.columns") && ep) ep->set_view_mode(QStringLiteral("columns"));
    else if (id == QStringLiteral("view.details") && ep) ep->set_view_mode(QStringLiteral("details"));
    else if (id == QStringLiteral("view.tree") && ep) ep->set_view_mode(QStringLiteral("tree"));
    else if (id == QStringLiteral("view.columnsChooser")) open_column_chooser();
    else if (id == QStringLiteral("view.hidden")) {
        Settings next = settings_;
        next.files.show_hidden = !next.files.show_hidden;
        set_settings(next, true);
    }
    else if (id == QStringLiteral("sort.name") && ep) ep->set_sort(QStringLiteral("name"));
    else if (id == QStringLiteral("sort.size") && ep) ep->set_sort(QStringLiteral("size"));
    else if (id == QStringLiteral("sort.modified") && ep) ep->set_sort(QStringLiteral("modified"));
    else if (id == QStringLiteral("sort.order") && ep) ep->toggle_sort_order();
    else if (id == QStringLiteral("refresh") && ep) ep->navigate_to(cwd, false);
    else if (id == QStringLiteral("tools.search")) toggle_search();
    else if (id == QStringLiteral("tools.palette")) open_command_palette();
    else if (id == QStringLiteral("tools.globalFinder")) toggle_global_finder();
    else if (id == QStringLiteral("tools.quicklook")) toggle_preview();
    else if (id == QStringLiteral("tools.terminal")) toggle_terminal();
    else if (id == QStringLiteral("toggle_transfers")) toggle_transfers();
    else if (id == QStringLiteral("tools.settings")) open_settings_dialog();
    else if (id == QStringLiteral("tools.theme")) cycle_theme();
    else if (id == QStringLiteral("tools.sidebar")) {
        settings_.layout.show_sidebar = !settings_.layout.show_sidebar;
        apply_sidebar_position();
        emit_settings_changed();
    }
    else if (id == QStringLiteral("tools.ribbon")) {
        settings_.layout.toolbar_mode = (settings_.layout.toolbar_mode == QStringLiteral("ribbon"))
            ? QStringLiteral("minimal") : QStringLiteral("ribbon");
        sync_chrome_state();
        emit_settings_changed();
    }
    else if (id == QStringLiteral("app.fullscreen")) {
        if (isFullScreen()) showNormal(); else showFullScreen();
    }
    else if (id == QStringLiteral("gvfs.connect")) open_connect_server_dialog();
    else if (id == QStringLiteral("file.selectAll") && ep) ep->select_all();
    else if (id == QStringLiteral("file.invertSelection") && ep) ep->invert_selection();
    else {
        handle_pane_context_action(pane_container_->active_pane_id(), id, sel, cwd);
    }
}

void MainWindow::handle_pane_context_action(
    const QString& pane_id, const QString& action_id, const QStringList& targets, const QString& current_dir
) {
    ExplorerPane* ep = pane_container_->find_explorer(pane_id);
    const QString first = targets.isEmpty() ? QString() : targets.first();

    if (action_id == QStringLiteral("file.open") && !targets.isEmpty()) {
        if (targets.size() == 1 && QFileInfo(first).isDir() && ep) ep->navigate_to(first, true);
        else if (callbacks_.on_open_paths) {
            QJsonArray arr; for (const QString& t : targets) arr.append(t);
            const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
            callbacks_.on_open_paths(callbacks_.user_data, json.constData());
        }
        return;
    }
    if (action_id == QStringLiteral("file.openInNewTab") && !first.isEmpty()) {
        if (QFileInfo(first).isDir()) pane_container_->open_new_tab(pane_id, first);
        else if (!preview_panel_->isVisible()) toggle_preview();
        return;
    }
    if (action_id == QStringLiteral("tools.quicklook")) {
        // Context-menu Quick Look (dispatch_command's Space shortcut lands
        // here too via the fallthrough): show the panel and preview the
        // clicked/targeted file, not just the current selection.
        const QString target = !first.isEmpty() ? first : (targets.isEmpty() ? QString() : targets.first());
        if (!preview_panel_->isVisible()) {
            preview_handle_->setVisible(true);
            preview_panel_->setVisible(true);
        }
        const QString show_path = !target.isEmpty() ? target
            : (ep && !ep->selected_paths().isEmpty() ? ep->selected_paths().first() : QString());
        if (!show_path.isEmpty() && callbacks_.on_request_preview) {
            preview_panel_->set_loading(show_path);
            const QByteArray p = show_path.toUtf8();
            callbacks_.on_request_preview(callbacks_.user_data, p.constData());
        }
        return;
    }
    if (action_id == QStringLiteral("file.copyPath") && !targets.isEmpty()) {
        QApplication::clipboard()->setText(targets.join(QLatin1Char('\n')));
        if (ep) ep->show_toast(QStringLiteral("Path copied"));
        return;
    }
    if (action_id == QStringLiteral("file.copy") || action_id == QStringLiteral("file.cut")) {
        if (targets.isEmpty()) return;
        const bool cut = (action_id == QStringLiteral("file.cut"));
        QApplication::clipboard()->setMimeData(build_paths_mime_data(targets, cut));
        QJsonObject o;
        QJsonArray arr; for (const QString& t : targets) arr.append(t);
        o.insert(QStringLiteral("paths"), arr);
        o.insert(QStringLiteral("cut"), cut);
        emit_action(QStringLiteral("clipboard.write_files"), o);
        if (ep) ep->show_toast(cut ? QStringLiteral("Cut to clipboard") : QStringLiteral("Copied to clipboard"));
        return;
    }
    if (action_id == QStringLiteral("file.paste") || action_id == QStringLiteral("file.pasteInto")) {
        const QString dest = (action_id == QStringLiteral("file.pasteInto") && !first.isEmpty()) ? first : current_dir;
        const QMimeData* md = QApplication::clipboard()->mimeData();
        const QStringList srcs = extract_local_drop_paths(md);
        bool cut = false;
        if (md && md->hasFormat(QStringLiteral("x-special/gnome-copied-files"))) {
            cut = QString::fromUtf8(md->data(QStringLiteral("x-special/gnome-copied-files"))).startsWith(QStringLiteral("cut\n"));
        }
        QJsonObject o;
        QJsonArray arr; for (const QString& s : srcs) arr.append(s);
        o.insert(QStringLiteral("srcs"), arr);
        o.insert(QStringLiteral("dest_dir"), dest);
        o.insert(QStringLiteral("kind"), cut ? QStringLiteral("move") : QStringLiteral("copy"));
        emit_action(QStringLiteral("file.paste"), o);
        return;
    }
    if (action_id == QStringLiteral("file.newFolder") || action_id == QStringLiteral("file.newFile")) {
        const bool is_dir = (action_id == QStringLiteral("file.newFolder"));
        TextPromptDialog dlg(is_dir ? QStringLiteral("New Folder") : QStringLiteral("New File"),
                             is_dir ? QStringLiteral("Folder name:") : QStringLiteral("File name:"), QString(), this);
        if (dlg.exec() == QDialog::Accepted) {
            QJsonObject o;
            o.insert(QStringLiteral("kind"), is_dir ? QStringLiteral("mkdir") : QStringLiteral("mkfile"));
            o.insert(QStringLiteral("path"), current_dir);
            o.insert(QStringLiteral("target"), dlg.value());
            emit_action(QStringLiteral("fs.mutate"), o);
        }
        return;
    }
    if (action_id == QStringLiteral("file.rename")) {
        if (targets.size() >= 2) {
            handle_pane_context_action(pane_id, QStringLiteral("file.batchRename"), targets, current_dir);
        } else if (ep) {
            ep->begin_inline_rename();
        }
        return;
    }
    if (action_id == QStringLiteral("file.batchRename") && !targets.isEmpty()) {
        QStringList names;
        for (const QString& t : targets) names.append(QFileInfo(t).fileName());
        BatchRenameDialog dlg(names, this);
        if (dlg.exec() == QDialog::Accepted) {
            QJsonObject o = dlg.result_json();
            QJsonArray arr; for (const QString& t : targets) arr.append(t);
            o.insert(QStringLiteral("paths"), arr);
            o.insert(QStringLiteral("dir"), current_dir);
            emit_action(QStringLiteral("file.batchRename"), o);
        }
        return;
    }
    if (action_id == QStringLiteral("file.trash") && !targets.isEmpty()) {
        if (!settings_.files.use_trash || current_dir.startsWith(QStringLiteral("trash://"))) {
            handle_pane_context_action(pane_id, QStringLiteral("file.delete"), targets, current_dir);
            return;
        }
        QJsonObject o;
        QJsonArray arr; for (const QString& t : targets) arr.append(t);
        o.insert(QStringLiteral("paths"), arr);
        emit_action(QStringLiteral("fs.trash"), o);
        return;
    }
    if (action_id == QStringLiteral("file.delete") && !targets.isEmpty()) {
        if (settings_.files.confirm_permanent_delete) {
            ConfirmDialog dlg(QStringLiteral("Delete Permanently"),
                              QStringLiteral("Permanently delete %1 item(s)? This cannot be undone.").arg(targets.size()),
                              QStringLiteral("Delete"), true, this);
            if (dlg.exec() != QDialog::Accepted) return;
        }
        QJsonObject o;
        QJsonArray arr; for (const QString& t : targets) arr.append(t);
        o.insert(QStringLiteral("paths"), arr);
        emit_action(QStringLiteral("fs.delete"), o);
        return;
    }
    if (action_id == QStringLiteral("tools.compress") && !targets.isEmpty()) {
        CreateArchiveDialog dlg(targets, current_dir, settings_.files.default_compression_format, this);
        if (dlg.exec() == QDialog::Accepted) emit_action(QStringLiteral("archive.create"), dlg.result_json());
        return;
    }
    if (action_id == QStringLiteral("archive.extractTo") && !first.isEmpty()) {
        ExtractArchiveDialog dlg(first, current_dir, this);
        if (dlg.exec() == QDialog::Accepted) emit_action(QStringLiteral("archive.extract"), dlg.result_json());
        return;
    }
    if ((action_id == QStringLiteral("file.moveTo") || action_id == QStringLiteral("file.copyTo")) && !targets.isEmpty()) {
        const QString mode = (action_id == QStringLiteral("file.moveTo")) ? QStringLiteral("move") : QStringLiteral("copy");
        MoveCopyDialog dlg(mode, current_dir, settings_.files.conflict_policy, places_, this);
        if (dlg.exec() == QDialog::Accepted) {
            QJsonObject o = dlg.result_json();
            QJsonArray arr; for (const QString& t : targets) arr.append(t);
            o.insert(QStringLiteral("srcs"), arr);
            emit_action(QStringLiteral("transfer.start"), o);
        }
        return;
    }
    if (action_id == QStringLiteral("file.selectMatching") && ep) {
        SelectMatchingDialog dlg({}, this);
        if (dlg.exec() == QDialog::Accepted && !dlg.pattern().isEmpty()) ep->select_matching(dlg.pattern());
        return;
    }
    if (action_id == QStringLiteral("nav.bookmarkTarget") && !first.isEmpty()) {
        bool changed = false;
        if (!settings_.layout.favorites.contains(first)) {
            settings_.layout.favorites.append(first);
            settings_.layout.bookmark_order.append(first);
            changed = true;
        }
        const bool present = std::any_of(bookmarks_.begin(), bookmarks_.end(),
                                         [&first](const BookmarkItem& b) { return b.path == first; });
        if (!present) {
            bookmarks_.push_back({first, settings_.layout.favorite_labels.value(first)});
            changed = true;
        }
        if (changed) emit_bookmarks_changed();
        return;
    }

    // Forward all remaining backend actions uniformly
    QJsonObject payload;
    payload.insert(QStringLiteral("pane_id"), pane_id);
    payload.insert(QStringLiteral("dir"), current_dir);
    payload.insert(QStringLiteral("path"), first);
    QJsonArray arr;
    for (const QString& t : targets) arr.append(t);
    payload.insert(QStringLiteral("paths"), arr);
    emit_action(action_id, payload);
}

void MainWindow::emit_action(const QString& action_id, const QJsonObject& payload) {
    if (!callbacks_.on_action) return;
    const QByteArray act = action_id.toUtf8();
    const QByteArray json = QJsonDocument(payload).toJson(QJsonDocument::Compact);
    callbacks_.on_action(callbacks_.user_data, act.constData(), json.constData());
}

void MainWindow::emit_settings_changed() {
    if (!callbacks_.on_settings_changed) return;
    const QByteArray json = QJsonDocument(settings_.to_json()).toJson(QJsonDocument::Compact);
    callbacks_.on_settings_changed(callbacks_.user_data, json.constData());
}

void MainWindow::emit_bookmarks_changed() {
    // Send the FULL bookmark list (GTK-imported + favorites, held in
    // bookmarks_). Building it only from favorites/order previously
    // wiped every GTK-synced bookmark on the first remove/rename/reorder.
    const std::vector<BookmarkItem> list = bookmarks_;
    set_bookmarks(list);
    emit_settings_changed();
    if (callbacks_.on_bookmarks_changed) {
        QJsonArray arr;
        for (const auto& b : list) {
            QJsonObject o;
            o.insert(QStringLiteral("path"), b.path);
            o.insert(QStringLiteral("label"), b.label);
            arr.append(o);
        }
        const QByteArray json = QJsonDocument(arr).toJson(QJsonDocument::Compact);
        callbacks_.on_bookmarks_changed(callbacks_.user_data, json.constData());
    }
}

// ================= FFI Push Implementations =================

void MainWindow::apply_window_state(const QJsonObject& st) {
    const int w = std::max(200, st.value(QStringLiteral("width")).toInt(1200));
    const int h = std::max(200, st.value(QStringLiteral("height")).toInt(800));
    resize(w, h);
    if (st.contains(QStringLiteral("x")) && st.contains(QStringLiteral("y"))) {
        move(st.value(QStringLiteral("x")).toInt(0), st.value(QStringLiteral("y")).toInt(0));
    }
    if (st.value(QStringLiteral("fullscreen")).toBool(false)) showFullScreen();
    else if (st.value(QStringLiteral("maximized")).toBool(false)) showMaximized();
}

QJsonObject MainWindow::collect_window_state() const {
    QJsonObject o;
    const QRect g = isMaximized() || isFullScreen() ? normalGeometry() : geometry();
    o.insert(QStringLiteral("x"), g.x());
    o.insert(QStringLiteral("y"), g.y());
    o.insert(QStringLiteral("width"), std::max(200, g.width()));
    o.insert(QStringLiteral("height"), std::max(200, g.height()));
    o.insert(QStringLiteral("maximized"), isMaximized());
    o.insert(QStringLiteral("fullscreen"), isFullScreen());
    return o;
}

QJsonObject MainWindow::collect_session_layout() const {
    return pane_container_->serialize_layout();
}

void MainWindow::set_settings(const Settings& next, bool emit_back) {
    const bool bookmark_only = settings_.is_bookmark_only_diff(next);
    const bool lang_changed = (settings_.language != next.language);
    const bool show_hidden_changed = (settings_.files.show_hidden != next.files.show_hidden);
    settings_ = next;
    settings_.normalize();

    if (bookmark_only) {
        for (auto* ep : pane_container_->all_explorers()) {
            ep->set_favorited(settings_.layout.favorites.contains(ep->current_path()));
        }
        if (emit_back) emit_settings_changed();
        return;
    }

    if (lang_changed) {
        translator_.set_locale(settings_.language);
        app_bar_->retranslate();
        ribbon_->rebuild();
        sidebar_->retranslate();
        for (auto* ep : pane_container_->all_explorers()) ep->retranslate();
    }

    IconRegistry::clear_cache();
    QPixmapCache::setCacheLimit(std::max(16, settings_.performance.thumbnail_cache_mb) * 1024);

    active_theme_ = apply_theme_to_app(qobject_cast<QApplication*>(QApplication::instance()), this, settings_, extra_themes_);
    const QIcon icon = IconRegistry::build_app_icon(settings_.appearance.app_icon, active_theme_.scheme);
    setWindowIcon(icon);
    if (qApp) qApp->setWindowIcon(icon);
    app_bar_->set_app_icon(icon);

    ribbon_collapsed_ = settings_.layout.ribbon_collapsed;
    sync_chrome_state();
    apply_sidebar_position();

    std::vector<ThemeDefinition> all = builtin_themes();
    for (const auto& t : extra_themes_) all.push_back(t);
    pane_container_->set_inherit_pane_color_on_split(settings_.layout.inherit_pane_color_on_split);
    pane_container_->reapply_themes(active_theme_.tokens, all);
    for (auto* ep : pane_container_->all_explorers()) ep->apply_settings(settings_);
    if (show_hidden_changed) {
        for (auto* ep : pane_container_->all_explorers()) {
            const QString path = ep->current_path();
            if (!path.isEmpty()) ep->navigate_to(path, false);
        }
    }

    preview_panel_->set_theme_tokens(active_theme_.tokens);
    apply_terminal_theme();

    app_bar_->refresh_icons();
    minimal_toolbar_->refresh_icons();
    sidebar_->refresh_icons();
    pane_container_->refresh_icons();
    wire_shortcuts();

    if (emit_back) emit_settings_changed();
}

void MainWindow::set_available_themes(const std::vector<ThemeDefinition>& themes) {
    extra_themes_.clear();
    for (const auto& t : themes) {
        if (t.built_in) continue;
        // Dedupe by id (last definition wins) so re-listing/user re-import
        // never shows the same theme twice in the picker.
        bool replaced = false;
        for (auto& existing : extra_themes_) {
            if (existing.id == t.id) { existing = t; replaced = true; break; }
        }
        if (!replaced) extra_themes_.push_back(t);
    }
    set_settings(settings_, false);
}

void MainWindow::apply_theme_tokens(const ThemeTokens& tokens, const AppearanceSettings& ap) {
    active_theme_.tokens = tokens;
    if (auto* app = qobject_cast<QApplication*>(QApplication::instance())) {
        app->setPalette(tokens_to_qpalette(tokens));
        app->setStyleSheet(tokens_to_stylesheet(tokens, ap.font_family, ap.font_size, ap.window_opacity, ap.mono_font_family) + combo_arrow_qss(tokens.text_muted));
    }
    preview_panel_->set_theme_tokens(tokens);
    apply_terminal_theme();
}

void MainWindow::apply_qss_override(const QString& qss) {
    if (auto* app = qobject_cast<QApplication*>(QApplication::instance())) {
        app->setStyleSheet(qss);
    }
}

void MainWindow::set_keymap_overrides(const QMap<QString, QString>& bindings) {
    settings_.shortcuts.custom_bindings = bindings;
    wire_shortcuts();
}

void MainWindow::set_locale(const QString& locale) {
    settings_.language = Translator::normalize_locale(locale);
    translator_.set_locale(settings_.language);
    app_bar_->retranslate();
    ribbon_->rebuild();
    sidebar_->retranslate();
}

void MainWindow::set_layout(const QJsonObject& layout_obj) {
    pane_container_->restore_layout(layout_obj, QDir::homePath());
}

void MainWindow::set_places(const std::vector<PlaceItem>& places) {
    places_ = places;
    sidebar_->set_places(places);
}

void MainWindow::set_bookmarks(const std::vector<BookmarkItem>& bookmarks) {
    bookmarks_ = bookmarks;
    sidebar_->set_bookmarks(bookmarks);
}

void MainWindow::set_drives(const std::vector<DriveItem>& drives) {
    sidebar_->set_drives(drives);
}

void MainWindow::set_mountable(const std::vector<DriveItem>& devices) {
    sidebar_->set_mountable(devices);
}

void MainWindow::set_user_actions(const std::vector<UserActionItem>& actions) {
    user_actions_ = actions;
    for (auto* ep : pane_container_->all_explorers()) ep->set_user_actions(actions);
}

void MainWindow::set_entries(
    const QString& pane_id, const QString& tab_id, const QString& path,
    const std::vector<FileEntry>& entries, int file_count, int dir_count, uint64_t direct_bytes
) {
    ExplorerPane* ep = pane_container_->find_explorer(pane_id, tab_id);
    if (!ep) ep = pane_container_->active_explorer();
    if (!ep) return;
    ep->set_entries(path, entries, file_count, dir_count, direct_bytes);
    ep->set_favorited(settings_.layout.favorites.contains(path));
}

void MainWindow::update_folder_sizes(const QString& pane_id, const QJsonObject& batch) {
    ExplorerPane* ep = pane_container_->find_explorer(pane_id);
    if (!ep) ep = pane_container_->active_explorer();
    if (!ep) return;
    QHash<QString, std::pair<int64_t, QString>> sizes;
    for (const auto& v : batch.value(QStringLiteral("items")).toArray()) {
        const QJsonObject it = v.toObject();
        // Rust sizer emits snake_case (total_bytes); Go emits both snake_case
        // and camelCase aliases.
        qint64 total = it.value(QStringLiteral("total_bytes")).toInteger(-1);
        if (total < 0 && it.contains(QStringLiteral("totalBytes"))) total = it.value(QStringLiteral("totalBytes")).toInteger(-1);
        sizes.insert(it.value(QStringLiteral("path")).toString(), {
            static_cast<int64_t>(total),
            it.value(QStringLiteral("state")).toString()
        });
    }
    ep->update_folder_sizes(sizes);
}

void MainWindow::set_thumbnail(const QString& path, const QByteArray& png_bytes) {
    QPixmap pix;
    if (!pix.loadFromData(png_bytes)) return;
    for (auto* ep : pane_container_->all_explorers()) ep->set_thumbnail(path, pix);
}

void MainWindow::select_paths(const QString& pane_id, const QStringList& paths) {
    ExplorerPane* ep = pane_id.isEmpty() ? pane_container_->active_explorer() : pane_container_->find_explorer(pane_id);
    if (ep) ep->select_paths(paths);
}

void MainWindow::set_preview_text(const QString& path, const QString& title, const QString& text, bool truncated) {
    preview_panel_->set_text_preview(path, title, text, truncated);
}

void MainWindow::set_preview_markdown(const QString& path, const QString& title, const QString& markdown) {
    preview_panel_->set_markdown_preview(path, title, markdown);
}

void MainWindow::set_preview_image(const QString& path, const QString& title, const QByteArray& bytes) {
    preview_panel_->set_image_preview(path, title, bytes);
}

void MainWindow::set_preview_pdf(
    const QString& path, const QString& title, int page, int page_count, const QByteArray& png_bytes, const QString& text
) {
    preview_panel_->set_pdf_preview(path, title, page, page_count, png_bytes, text);
}

void MainWindow::set_preview_meta(const QString& path, const QString& title, const QString& meta_text, const QByteArray& poster_bytes) {
    preview_panel_->set_meta_preview(path, title, meta_text, poster_bytes);
}
void MainWindow::deliver_emoji_results(const QJsonObject& payload) {
    const QString req = payload.value(QStringLiteral("request_id")).toString();
    const QJsonArray items = payload.value(QStringLiteral("emojis")).toArray();
    sucuri::deliver_emoji_results(req, items);
}

void MainWindow::clear_search_results(const QString& job_id) { search_panel_->clear_results(job_id); }
void MainWindow::append_search_batch(const QString& job_id, const QJsonObject& batch) { search_panel_->append_batch(job_id, batch); }
void MainWindow::set_global_finder_results(const QStringList& paths) { global_finder_->set_results(paths); }
void MainWindow::update_transfer(const QJsonObject& progress) {
    // Keep the panel updated in the background; do NOT pop it open on every
    // copy/paste (user opens it explicitly via Ctrl+J or the toolbar).
    transfers_panel_->update_job(progress);
}
void MainWindow::show_transfer_conflict(const QJsonObject& conflict) {
    // Conflicts need user input, so surface the panel only in this case.
    transfers_panel_->show();
    transfers_panel_->show_conflict(conflict);
}
void MainWindow::append_pty_output(const QString&, const QByteArray& data) { terminal_panel_->feed_output(data); }
void MainWindow::mark_pty_exited(const QString&, int exit_code) {
    pty_started_ = false;
    terminal_panel_->mark_exited(exit_code);
}

void MainWindow::open_with_apps_ready(const QString& path, const QString& mime, const QJsonArray& apps) {
    OpenWithDialog dlg(path, mime, apps, this);
    if (dlg.exec() == QDialog::Accepted) {
        emit_action(QStringLiteral("system.open_with_app"), dlg.result_json());
    }
}

void MainWindow::properties_ready(const QJsonObject& eobj, const QJsonObject& mobj) {
    FileEntry e;
    e.name = eobj.value(QStringLiteral("name")).toString();
    e.path = eobj.value(QStringLiteral("path")).toString();
    e.is_dir = eobj.value(QStringLiteral("isDir")).toBool();
    e.size = static_cast<uint64_t>(std::max<qint64>(0, eobj.value(QStringLiteral("size")).toInteger()));
    e.modified_ms = static_cast<int64_t>(eobj.value(QStringLiteral("modified")).toInteger());
    e.extension = eobj.value(QStringLiteral("extension")).toString();
    e.mode = eobj.value(QStringLiteral("mode")).toString();
    e.owner = eobj.value(QStringLiteral("owner")).toString();
    e.group = eobj.value(QStringLiteral("group")).toString();
    e.emoji = eobj.value(QStringLiteral("emoji")).toString();

    QString media_summary;
    if (!mobj.isEmpty()) {
        media_summary = QString::fromUtf8(QJsonDocument(mobj).toJson(QJsonDocument::Compact));
    }

    PropertiesDialog dlg(e, media_summary, [this, p = e.path](const QString& emoji) {
        QJsonObject o;
        o.insert(QStringLiteral("path"), p);
        o.insert(QStringLiteral("emoji"), emoji);
        emit_action(QStringLiteral("fs.set_emoji"), o);
    }, this);
    dlg.set_emoji_search_handler([this](const QString& request_id, const QString& query, const QString& category, int limit) {
        QJsonObject o;
        o.insert(QStringLiteral("request_id"), request_id);
        o.insert(QStringLiteral("query"), query);
        o.insert(QStringLiteral("category"), category);
        o.insert(QStringLiteral("limit"), limit);
        emit_action(QStringLiteral("emoji.search"), o);
    });
    if (dlg.exec() == QDialog::Accepted) {
        emit_action(QStringLiteral("fs.apply_properties"), dlg.result_json());
    }
}

void MainWindow::show_text_result(const QString& title, const QString& text) {
    TextResultDialog dlg(title, text, this);
    dlg.exec();
}

void MainWindow::show_toast(const QString& pane_id, const QString& message, int timeout_ms) {
    ExplorerPane* ep = pane_id.isEmpty() ? pane_container_->active_explorer() : pane_container_->find_explorer(pane_id);
    if (ep) ep->show_toast(message, timeout_ms > 0 ? timeout_ms : 4000);
}

void MainWindow::show_message(const QString& title, const QString& message, bool is_error) {
    if (is_error) QMessageBox::critical(this, title, message);
    else QMessageBox::information(this, title, message);
}

void MainWindow::closeEvent(QCloseEvent* event) {
    if (pty_started_ && callbacks_.on_pty_close) {
        callbacks_.on_pty_close(callbacks_.user_data, "main");
    }
    if (callbacks_.on_close) {
        const QByteArray wj = QJsonDocument(collect_window_state()).toJson(QJsonDocument::Compact);
        const QByteArray sj = QJsonDocument(collect_session_layout()).toJson(QJsonDocument::Compact);
        callbacks_.on_close(callbacks_.user_data, wj.constData(), sj.constData());
    }
    QMainWindow::closeEvent(event);
}

} // namespace sucuri
