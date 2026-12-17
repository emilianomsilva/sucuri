#pragma once

#include "core/i18n.hpp"
#include "core/settings.hpp"
#include "core/themes.hpp"
#include "explorer/explorer_pane.hpp"

#include <QJsonObject>
#include <QString>
#include <QWidget>
#include <functional>
#include <vector>

class QPushButton;
class QSplitter;
class QTabWidget;
class QVBoxLayout;

namespace sucuri {

class PaneLeaf : public QWidget {
    Q_OBJECT

public:
    explicit PaneLeaf(const QString& pane_id, Translator* translator, QWidget* parent = nullptr);

    QString pane_id() const { return pane_id_; }
    QTabWidget* tab_widget() const { return tabs_; }
    PaneAppearance appearance() const { return appearance_; }

    ExplorerPane* add_tab(ExplorerPane* pane, const QString& label);
    ExplorerPane* current_explorer() const;
    std::vector<ExplorerPane*> all_explorers() const;
    void set_tab_label_for_path(const QString& tab_id, const QString& path);
    void close_tab_at(int index);
    bool restore_last_closed_tab(const std::function<ExplorerPane*(const QString&, const QString&)>& factory);
    void select_tab_index(int index);
    void next_tab();
    void prev_tab();

    void set_appearance(const PaneAppearance& ap, const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool);
    void open_color_popover(const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool);
    void refresh_icons();

    QJsonObject serialize() const;

signals:
    void focus_requested(const QString& pane_id);
    void new_tab_requested(const QString& pane_id);
    void last_tab_closed(const QString& pane_id);
    void appearance_changed(const QString& pane_id);

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;

private:
    QString label_for_path(const QString& path) const;
    void install_tab_close_button(int idx, const QString& tab_id);

    QString pane_id_;
    Translator* tr_ = nullptr;
    QTabWidget* tabs_ = nullptr;
    QPushButton* new_tab_btn_ = nullptr;
    QPushButton* color_btn_ = nullptr;
    PaneAppearance appearance_;
    QStringList closed_tab_paths_;
};

class PaneContainer : public QWidget {
    Q_OBJECT

public:
    using PaneFactory = std::function<ExplorerPane*(const QString& pane_id, const QString& tab_id)>;

    explicit PaneContainer(Translator* translator, PaneFactory factory, QWidget* parent = nullptr);

    QString active_pane_id() const { return active_pane_id_; }
    PaneLeaf* active_leaf() const;
    ExplorerPane* active_explorer() const;
    ExplorerPane* find_explorer(const QString& pane_id, const QString& tab_id = QString()) const;
    std::vector<ExplorerPane*> all_explorers() const;
    std::vector<PaneLeaf*> all_leaves() const;

    PaneLeaf* create_initial_pane(const QString& initial_path);
    PaneLeaf* split_active(Qt::Orientation orientation, const QString& path = QString());
    void close_pane(const QString& pane_id);
    void focus_next_pane(int delta = 1);
    void swap_active_pane();

    ExplorerPane* open_new_tab(const QString& pane_id, const QString& path);
    void close_active_tab();
    void restore_closed_tab();

    // Terminal split directly below active explorer pane (never serialized)
    void attach_terminal_pane(QWidget* terminal_widget);
    void detach_terminal_pane();
    bool is_terminal_attached() const { return terminal_leaf_ != nullptr; }

    void set_inherit_pane_color_on_split(bool inherit) { inherit_color_on_split_ = inherit; }
    void reapply_themes(const ThemeTokens& base_tokens, const std::vector<ThemeDefinition>& pool);
    void refresh_icons();

    QJsonObject serialize_layout() const;
    void restore_layout(const QJsonObject& layout_obj, const QString& fallback_path);
    void notify_layout_changed();

signals:
    void active_pane_changed(const QString& pane_id);
    void layout_changed();
    void terminal_close_requested();

private:
    QString next_pane_id();
    QString next_tab_id();
    PaneLeaf* make_leaf(const QString& pane_id);
    QJsonObject serialize_widget(QWidget* w) const;
    QWidget* restore_node(const QJsonObject& node, const QString& fallback_path);
    void replace_widget_in_parent(QWidget* old_w, QWidget* new_w);
    void collapse_single_child_splitters(QSplitter* sp);

    Translator* tr_ = nullptr;
    PaneFactory factory_;
    QVBoxLayout* root_layout_ = nullptr;
    QWidget* root_widget_ = nullptr;
    QString active_pane_id_;
    bool inherit_color_on_split_ = false;
    bool restoring_layout_ = false;
    ThemeTokens base_tokens_;
    std::vector<ThemeDefinition> theme_pool_;
    int pane_seq_ = 1;
    int tab_seq_ = 1;

    // Hoisted terminal pane state
    QWidget* terminal_leaf_ = nullptr;
    QWidget* terminal_hosted_widget_ = nullptr;
};

} // namespace sucuri
