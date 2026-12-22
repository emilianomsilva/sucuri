#pragma once

#include "core/i18n.hpp"
#include "core/settings.hpp"
#include "core/types.hpp"
#include "explorer/explorer_model.hpp"
#include "explorer/icon_delegate.hpp"

#include <QJsonObject>
#include <QString>
#include <QStringList>
#include <QTimer>
#include <QWidget>
#include <vector>

class QAbstractItemView;
class QCompleter;
class QLabel;
class QLineEdit;
class QListView;
class QPushButton;
class QRubberBand;
class QSplitter;
class QStackedWidget;
class QStandardItemModel;
class QStringListModel;
class QTreeView;

namespace sucuri {

class BreadcrumbsBar;

class ExplorerPane : public QWidget {
    Q_OBJECT

public:
    explicit ExplorerPane(const QString& pane_id, const QString& tab_id, Translator* translator, QWidget* parent = nullptr);

    QString pane_id() const { return pane_id_; }
    QString tab_id() const { return tab_id_; }
    void set_pane_id(const QString& id) { pane_id_ = id; }

    QString current_path() const { return current_path_; }
    QString view_mode() const { return view_mode_; }
    QString sort_by() const { return sort_by_; }
    QString sort_order() const { return sort_order_; }
    double zoom_scale() const { return zoom_scale_; }
    QStringList selected_paths() const;
    QString current_cursor_path() const;
    QJsonObject list_options_json() const;

    void set_entries(const QString& path, const std::vector<FileEntry>& entries, int file_count, int dir_count, uint64_t direct_bytes);
    void update_folder_sizes(const QHash<QString, std::pair<int64_t, QString>>& sizes);
    void set_thumbnail(const QString& path, const QPixmap& pix);
    void select_paths(const QStringList& paths);
    void select_all();
    void invert_selection();
    void select_matching(const QString& pattern);
    void begin_inline_rename();
    void show_toast(const QString& message, int timeout_ms = 4000);

    void set_view_mode(const QString& mode);
    void set_zoom_scale(double scale);
    void set_sort(const QString& field, const QString& order = QString());
    void toggle_sort_order();
    void apply_settings(const Settings& settings);
    void set_favorited(bool favorited);
    void set_user_actions(const std::vector<UserActionItem>& actions);

    void navigate_to(const QString& path, bool record_history = true);
    void go_back();
    void go_forward();
    void go_up();
    void focus_address_bar();
    void open_filter_bar();
    void close_filter_bar();
    void refresh_icons();
    void retranslate();

    QJsonObject serialize_tab_state() const;
    void restore_tab_state(const QJsonObject& obj);

signals:
    void navigate_requested(const QString& pane_id, const QString& tab_id, const QString& path, const QJsonObject& list_opts);
    void view_mode_changed(const QString& mode);
    void zoom_changed(double scale);
    void current_path_changed(const QString& pane_id, const QString& tab_id, const QString& path);
    void open_paths_requested(const QStringList& paths, bool shift_held);
    void selection_changed(const QString& pane_id, const QStringList& paths);
    void rename_committed(const QString& old_path, const QString& new_name);
    void favorite_toggled(const QString& path, bool favorited);
    void context_action_requested(const QString& pane_id, const QString& action_id, const QStringList& targets, const QString& current_dir);
    void drop_paths_requested(const QStringList& sources, const QString& dest_dir, bool copy);
    void request_thumbnail(const QString& path, int size_px);
    void request_folder_sizes(const QString& pane_id, const QStringList& dir_paths);
    void close_pane_requested(const QString& pane_id);
    void column_chooser_requested();

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;
    void mousePressEvent(QMouseEvent* event) override;
    void resizeEvent(QResizeEvent* event) override;

private:
    QAbstractItemView* active_item_view() const;
    void setup_address_bar();
    void setup_views();
    void setup_status_bar();
    void update_status_bar();
    void update_nav_buttons();
    void update_view_mode_icon();
    void apply_column_widths();
    void populate_columns_view();
    void populate_tree_view();
    void show_context_menu(const QPoint& global_pos, const QString& clicked_path);
    void handle_wheel_zoom(int delta_steps);
    QSize grid_cell_size() const;
    void handle_marquee_press(QAbstractItemView* view, QMouseEvent* e);
    void handle_marquee_move(QAbstractItemView* view, QMouseEvent* e);
    void handle_marquee_release(QAbstractItemView* view, QMouseEvent* e);
    void cancel_marquee();
    void marquee_autoscroll_tick();
    void update_marquee_selection(const QPoint& vp_pos, Qt::KeyboardModifiers mods);

    QString pane_id_;
    QString tab_id_;
    Translator* tr_ = nullptr;
    Settings settings_;
    QString current_path_;
    QString view_mode_ = QStringLiteral("list");
    QString sort_by_ = QStringLiteral("name");
    QString sort_order_ = QStringLiteral("asc");
    double zoom_scale_ = 1.0;
    bool favorited_ = false;
    int file_count_ = 0;
    int dir_count_ = 0;
    uint64_t direct_bytes_ = 0;
    int64_t completed_folder_bytes_ = 0;
    bool sizer_calculating_ = false;
    int sizer_request_seq_ = 0;
    QStringList current_dir_paths_;
    std::vector<UserActionItem> user_actions_;

    QStringList history_;
    int history_index_ = -1;

    // Address bar
    QPushButton* back_btn_ = nullptr;
    QPushButton* fwd_btn_ = nullptr;
    QPushButton* up_btn_ = nullptr;
    QPushButton* fav_btn_ = nullptr;
    QPushButton* copy_path_btn_ = nullptr;
    QStackedWidget* address_stack_ = nullptr;
    BreadcrumbsBar* breadcrumbs_ = nullptr;
    QLineEdit* address_edit_ = nullptr;
    QCompleter* completer_ = nullptr;
    QStringListModel* completer_model_ = nullptr;
    QLineEdit* filter_edit_ = nullptr;
    QLabel* filter_count_lbl_ = nullptr;
    QPushButton* filter_toggle_btn_ = nullptr;
    QPushButton* view_mode_btn_ = nullptr;
    QPushButton* close_pane_btn_ = nullptr;

    // Views & Model
    ExplorerModel* model_ = nullptr;
    IconDelegate* list_delegate_ = nullptr;
    IconDelegate* grid_delegate_ = nullptr;
    QStackedWidget* view_stack_ = nullptr;
    QTreeView* list_tree_view_ = nullptr; // hosts both List & Details
    QListView* grid_view_ = nullptr;
    QSplitter* columns_splitter_ = nullptr;
    QTreeView* tree_view_ = nullptr;
    QStandardItemModel* tree_model_ = nullptr;

    // PaneStatusBar (24px)
    QLabel* status_path_lbl_ = nullptr;
    QLabel* status_info_lbl_ = nullptr;
    QLabel* status_calc_lbl_ = nullptr;
    QPushButton* status_calc_btn_ = nullptr;
    QLabel* status_sel_lbl_ = nullptr;
    QString active_toast_;
    QTimer toast_timer_;

    // Marquee rubber-band state
    bool marquee_armed_ = false;
    bool marquee_active_ = false;
    bool marquee_additive_ = false;
    QAbstractItemView* marquee_view_ = nullptr;
    QPoint marquee_origin_vp_;
    QPoint marquee_last_vp_;
    QSet<int> marquee_base_rows_;
    QRubberBand* rubber_band_ = nullptr;
    QTimer marquee_scroll_timer_;

    // Hover-open (1000ms)
    QTimer hover_open_timer_;
    QString hover_open_path_;
};

} // namespace sucuri
