#pragma once

#include "core/i18n.hpp"
#include "core/settings.hpp"
#include "core/themes.hpp"

#include <QCheckBox>
#include <QDialog>
#include <QMap>
#include <QString>
#include <vector>

class QComboBox;
class QLabel;
class QLineEdit;
class QPlainTextEdit;
class QPushButton;
class QSlider;
class QSpinBox;
class QStackedWidget;
class QTabWidget;

namespace sucuri {

// Exact 38x22 painted pill switch matching PySide6 ui/dialogs/_widgets.py ToggleSwitch
class ToggleSwitch : public QCheckBox {
    Q_OBJECT
public:
    explicit ToggleSwitch(QWidget* parent = nullptr);
    QSize sizeHint() const override { return QSize(38, 22); }
protected:
    void paintEvent(QPaintEvent* event) override;
    bool hitButton(const QPoint& pos) const override { return rect().contains(pos); }
};

class SettingsDialog : public QDialog {
    Q_OBJECT

public:
    explicit SettingsDialog(
        const Settings& initial,
        const std::vector<ThemeDefinition>& available_themes,
        Translator* translator,
        QWidget* parent = nullptr
    );

    Settings current_settings() const { return current_; }

signals:
    void settings_changed(const Settings& settings);
    void theme_imported(const ThemeDefinition& theme);
    void default_manager_toggled(bool enable);

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;

private:
    QWidget* build_appearance_page();
    QWidget* build_layout_page();
    QWidget* build_files_page();
    QWidget* build_performance_page();
    QWidget* build_shortcuts_page();
    QWidget* build_about_page();

    void load_into_widgets(const Settings& s);
    void commit_live();
    void refresh_shortcut_cards();
    void begin_recording(const QString& cmd_id);
    void finish_recording(const QString& binding);
    void update_scheme_buttons(const QString& scheme);
    ThemeTokens current_tokens() const;
    void update_accent_swatch();
    void update_custom_color_buttons();

    Translator* tr_ = nullptr;
    Settings current_;
    std::vector<ThemeDefinition> themes_;
    bool loading_ = false;
    QString recording_cmd_id_;

    std::vector<QPushButton*> nav_buttons_;
    QStackedWidget* right_stack_ = nullptr;
    QTabWidget* tabs_ = nullptr;
    QLabel* error_label_ = nullptr;

    // Appearance
    QComboBox* language_combo_ = nullptr;
    QComboBox* theme_combo_ = nullptr;
    std::vector<std::pair<QString, QPushButton*>> scheme_buttons_;
    QPushButton* accent_swatch_ = nullptr;
    QComboBox* density_combo_ = nullptr;
    QComboBox* app_icon_combo_ = nullptr;
    QComboBox* icon_pack_combo_ = nullptr;
    QWidget* custom_colors_row_ = nullptr;
    QMap<QString, QPushButton*> kind_color_btns_;
    ToggleSwitch* system_icons_check_ = nullptr;
    QComboBox* terminal_theme_combo_ = nullptr;
    QLineEdit* font_edit_ = nullptr;
    QLineEdit* mono_font_edit_ = nullptr;
    QSlider* font_size_slider_ = nullptr;
    QLabel* font_size_readout_ = nullptr;
    QSlider* opacity_slider_ = nullptr;
    QLabel* opacity_readout_ = nullptr;
    ToggleSwitch* show_thumbs_check_ = nullptr;
    ToggleSwitch* reduce_motion_check_ = nullptr;

    // Layout
    ToggleSwitch* restore_session_check_ = nullptr;
    ToggleSwitch* show_sidebar_check_ = nullptr;
    QComboBox* sidebar_pos_combo_ = nullptr;
    QSpinBox* sidebar_width_spin_ = nullptr;
    ToggleSwitch* desktop_shortcut_check_ = nullptr;
    ToggleSwitch* single_click_check_ = nullptr;
    QComboBox* view_mode_combo_ = nullptr;
    ToggleSwitch* folder_counts_check_ = nullptr;
    ToggleSwitch* folder_sizes_check_ = nullptr;
    QComboBox* toolbar_mode_combo_ = nullptr;
    ToggleSwitch* ribbon_collapsed_check_ = nullptr;
    QComboBox* ribbon_density_combo_ = nullptr;
    ToggleSwitch* ctrl_wheel_check_ = nullptr;
    ToggleSwitch* inherit_color_check_ = nullptr;

    // Files
    ToggleSwitch* show_hidden_check_ = nullptr;
    ToggleSwitch* show_system_check_ = nullptr;
    ToggleSwitch* use_trash_check_ = nullptr;
    ToggleSwitch* confirm_delete_check_ = nullptr;
    ToggleSwitch* sort_folders_first_check_ = nullptr;
    ToggleSwitch* dnd_hover_check_ = nullptr;
    ToggleSwitch* mouse_extra_check_ = nullptr;
    QComboBox* conflict_combo_ = nullptr;
    QComboBox* size_unit_combo_ = nullptr;
    QComboBox* date_format_combo_ = nullptr;
    QComboBox* compression_combo_ = nullptr;

    // Performance
    QComboBox* folder_size_mode_combo_ = nullptr;
    QComboBox* sizer_depth_combo_ = nullptr;
    QSlider* sizer_workers_slider_ = nullptr;
    QLabel* sizer_workers_readout_ = nullptr;
    QSlider* transfer_limit_slider_ = nullptr;
    QLabel* transfer_limit_readout_ = nullptr;
    QSlider* thumb_cache_slider_ = nullptr;
    QLabel* thumb_cache_readout_ = nullptr;
    ToggleSwitch* search_index_check_ = nullptr;
    QLineEdit* search_roots_edit_ = nullptr;
    QPlainTextEdit* ignore_dirs_edit_ = nullptr;

    // Shortcuts
    QComboBox* profile_combo_ = nullptr;
    QLineEdit* ext_terminal_edit_ = nullptr;
    QLineEdit* ext_editor_edit_ = nullptr;
    QPlainTextEdit* custom_bindings_edit_ = nullptr;
    struct ShortcutRowUi {
        QPushButton* key_btn = nullptr;
        QPushButton* clear_btn = nullptr;
        QLabel* conflict_lbl = nullptr;
    };
    QMap<QString, ShortcutRowUi> shortcut_rows_;
};

} // namespace sucuri
