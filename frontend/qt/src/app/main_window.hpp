#pragma once

#include "core/i18n.hpp"
#include "core/settings.hpp"
#include "core/themes.hpp"
#include "core/types.hpp"
#include "sucuri_ui.h"

#include <QByteArray>
#include <QJsonArray>
#include <QJsonObject>
#include <QMainWindow>
#include <QMap>
#include <QString>
#include <QStringList>
#include <vector>

class QAction;
class QCloseEvent;
class QHBoxLayout;
class QKeySequence;
class QVBoxLayout;

namespace sucuri {

class AppBar;
class CommandPalette;
class ExplorerPane;
class GlobalFinder;
class MinimalToolbar;
class PaneContainer;
class PreviewPanel;
class PreviewResizeHandle;
class Ribbon;
class SearchPanel;
class SidebarWidget;
class TerminalPanel;
class TransfersPanel;

class MainWindow : public QMainWindow {
    Q_OBJECT

public:
    explicit MainWindow(const SucuriCallbacks& callbacks, QWidget* parent = nullptr);
    ~MainWindow() override = default;

    // FFI push handlers (always called on GUI thread)
    void apply_window_state(const QJsonObject& state);
    QJsonObject collect_window_state() const;
    QJsonObject collect_session_layout() const;

    void set_settings(const Settings& settings, bool emit_back = false);
    void set_available_themes(const std::vector<ThemeDefinition>& themes);
    void apply_theme_tokens(const ThemeTokens& tokens, const AppearanceSettings& ap);
    void apply_qss_override(const QString& qss);
    void set_keymap_overrides(const QMap<QString, QString>& bindings);
    void set_locale(const QString& locale);

    void set_layout(const QJsonObject& layout_obj);
    void set_places(const std::vector<PlaceItem>& places);
    void set_bookmarks(const std::vector<BookmarkItem>& bookmarks);
    void set_drives(const std::vector<DriveItem>& drives);
    void set_mountable(const std::vector<DriveItem>& devices);
    void set_user_actions(const std::vector<UserActionItem>& actions);

    void set_entries(const QString& pane_id, const QString& tab_id, const QString& path,
                     const std::vector<FileEntry>& entries, int file_count, int dir_count, uint64_t direct_bytes);
    void update_folder_sizes(const QString& pane_id, const QJsonObject& batch);
    void set_thumbnail(const QString& path, const QByteArray& png_bytes);
    void select_paths(const QString& pane_id, const QStringList& paths);

    void set_preview_text(const QString& path, const QString& title, const QString& text, bool truncated);
    void set_preview_markdown(const QString& path, const QString& title, const QString& markdown);
    void set_preview_image(const QString& path, const QString& title, const QByteArray& bytes);
    void set_preview_pdf(const QString& path, const QString& title, int page, int page_count, const QByteArray& png_bytes, const QString& text);
    void set_preview_meta(const QString& path, const QString& title, const QString& meta_text, const QByteArray& poster_bytes);
    void deliver_emoji_results(const QJsonObject& payload);

    void clear_search_results(const QString& job_id);
    void append_search_batch(const QString& job_id, const QJsonObject& batch);
    void set_global_finder_results(const QStringList& paths);
    void update_transfer(const QJsonObject& progress);
    void show_transfer_conflict(const QJsonObject& conflict);
    void append_pty_output(const QString& session_id, const QByteArray& data);
    void mark_pty_exited(const QString& session_id, int exit_code);

    void open_with_apps_ready(const QString& path, const QString& mime, const QJsonArray& apps);
    void properties_ready(const QJsonObject& entry_obj, const QJsonObject& media_obj);
    void show_text_result(const QString& title, const QString& text);
    void show_toast(const QString& pane_id, const QString& message, int timeout_ms);
    void show_message(const QString& title, const QString& message, bool is_error);

    void dispatch_command(const QString& cmd_id);

protected:
    void closeEvent(QCloseEvent* event) override;

private:
    void setup_ui();
    ExplorerPane* create_explorer_pane(const QString& pane_id, const QString& tab_id);
    void wire_shortcuts();
    void update_focus_guard(QWidget* now);
    void sync_chrome_state();
    void apply_sidebar_position();
    void apply_terminal_theme();
    void toggle_terminal();
    void toggle_preview();
    void toggle_search();
    void toggle_global_finder();
    void toggle_transfers();
    void open_command_palette();
    void open_settings_dialog();
    void open_column_chooser();
    void open_connect_server_dialog();
    void cycle_theme();
    void handle_pane_context_action(const QString& pane_id, const QString& action_id, const QStringList& targets, const QString& current_dir);
    void emit_action(const QString& action_id, const QJsonObject& payload);
    void emit_settings_changed();
    void emit_bookmarks_changed();
    std::vector<CommandInfo> build_command_list() const;

    SucuriCallbacks callbacks_;
    Translator translator_;
    Settings settings_;
    ThemeChoice active_theme_;
    std::vector<ThemeDefinition> extra_themes_;
    std::vector<PlaceItem> places_;
    std::vector<BookmarkItem> bookmarks_;
    std::vector<UserActionItem> user_actions_;

    // Layout widgets
    AppBar* app_bar_ = nullptr;
    MinimalToolbar* minimal_toolbar_ = nullptr;
    Ribbon* ribbon_ = nullptr;
    QHBoxLayout* body_layout_ = nullptr;
    QVBoxLayout* bottom_layout_ = nullptr;
    SidebarWidget* sidebar_ = nullptr;
    PaneContainer* pane_container_ = nullptr;
    PreviewResizeHandle* preview_handle_ = nullptr;
    PreviewPanel* preview_panel_ = nullptr;
    SearchPanel* search_panel_ = nullptr;
    GlobalFinder* global_finder_ = nullptr;
    TransfersPanel* transfers_panel_ = nullptr;
    TerminalPanel* terminal_panel_ = nullptr;
    bool pty_started_ = false;
    bool ribbon_collapsed_ = true;

    // Keymap & focus guard
    QMap<QString, QAction*> shortcut_actions_;
    QMap<QString, QKeySequence> saved_guarded_seqs_;
    bool input_shortcuts_suppressed_ = false;
};

} // namespace sucuri
