#pragma once

#include "core/i18n.hpp"
#include "core/types.hpp"

#include <QDialog>
#include <QJsonArray>
#include <QJsonObject>
#include <QString>
#include <QStringList>
#include <functional>
#include <vector>

class QCheckBox;
class QComboBox;
class QGridLayout;
class QLabel;
class QLineEdit;
class QListWidget;
class QPushButton;
class QSpinBox;

namespace sucuri {

class CreateArchiveDialog : public QDialog {
    Q_OBJECT
public:
    CreateArchiveDialog(const QStringList& sources, const QString& dest_dir, const QString& default_fmt, QWidget* parent = nullptr);
    QJsonObject result_json() const;
private:
    QStringList sources_;
    QString dest_dir_;
    QLineEdit* name_edit_ = nullptr;
    QComboBox* fmt_combo_ = nullptr;
    QLineEdit* pass_edit_ = nullptr;
    QLineEdit* confirm_edit_ = nullptr;
    QLabel* err_lbl_ = nullptr;
};

class ExtractArchiveDialog : public QDialog {
    Q_OBJECT
public:
    ExtractArchiveDialog(const QString& archive_path, const QString& default_dest, QWidget* parent = nullptr);
    QJsonObject result_json() const;
private:
    QString archive_path_;
    QLineEdit* dest_edit_ = nullptr;
    QLineEdit* pass_edit_ = nullptr;
};

class BatchRenameDialog : public QDialog {
    Q_OBJECT
public:
    explicit BatchRenameDialog(const QStringList& names, QWidget* parent = nullptr);
    void set_preview_entries(const QJsonArray& entries);
    QJsonObject result_json() const;
    QJsonArray computed_steps() const { return last_steps_; }
private:
    void recompute_preview();
    QStringList names_;
    QLineEdit* pattern_edit_ = nullptr;
    QLineEdit* find_edit_ = nullptr;
    QLineEdit* replace_edit_ = nullptr;
    QCheckBox* regex_check_ = nullptr;
    QListWidget* preview_list_ = nullptr;
    QLabel* err_lbl_ = nullptr;
    QPushButton* apply_btn_ = nullptr;
    QJsonArray last_steps_;
};

class ColumnChooserDialog : public QDialog {
    Q_OBJECT
public:
    ColumnChooserDialog(const QStringList& current_cols, const QStringList& grid_captions, QWidget* parent = nullptr);
    QStringList selected_columns() const;
    QStringList selected_captions() const;
private:
    QListWidget* list_ = nullptr;
    QComboBox* cap1_ = nullptr;
    QComboBox* cap2_ = nullptr;
};

class ConfirmDialog : public QDialog {
    Q_OBJECT
public:
    ConfirmDialog(const QString& title, const QString& message, const QString& ok_label, bool danger, QWidget* parent = nullptr);
};

class ConnectServerDialog : public QDialog {
    Q_OBJECT
public:
    explicit ConnectServerDialog(QWidget* parent = nullptr);
    QString built_uri() const { return uri_; }
    QJsonObject result_json() const;
private:
    QComboBox* scheme_combo_ = nullptr;
    QLineEdit* host_edit_ = nullptr;
    QSpinBox* port_spin_ = nullptr;
    QLineEdit* user_edit_ = nullptr;
    QLineEdit* path_edit_ = nullptr;
    QLabel* err_lbl_ = nullptr;
    QString uri_;
};

class EmojiPickerDialog : public QDialog {
    Q_OBJECT
public:
    explicit EmojiPickerDialog(QWidget* parent = nullptr);
    ~EmojiPickerDialog() override;
    void set_search_handler(std::function<void(const QString& request_id, const QString& query, const QString& category, int limit)> handler);
    void deliver_results(const QString& request_id, const QJsonArray& items);
    QString chosen_emoji() const { return chosen_; }
signals:
    void emoji_chosen(const QString& emoji);
private:
    void request_results();
    void populate_from_items(const QJsonArray& items);
    std::function<void(const QString&, const QString&, const QString&, int)> search_handler_;
    QLineEdit* search_edit_ = nullptr;
    QComboBox* cat_combo_ = nullptr;
    QWidget* grid_host_ = nullptr;
    QGridLayout* grid_ = nullptr;
    QString chosen_;
    QString current_request_;
    int request_seq_ = 0;
};

void deliver_emoji_results(const QString& request_id, const QJsonArray& items);

class PropertiesDialog : public QDialog {
    Q_OBJECT
public:
    PropertiesDialog(
        const FileEntry& entry,
        const QString& media_summary,
        std::function<void(const QString&)> on_emoji_change,
        QWidget* parent = nullptr
    );
    void set_emoji_search_handler(std::function<void(const QString& request_id, const QString& query, const QString& category, int limit)> handler);
    QJsonObject result_json() const;
private:
    void update_octal();
    FileEntry entry_;
    std::function<void(const QString&)> on_emoji_change_;
    std::function<void(const QString&, const QString&, const QString&, int)> on_emoji_search_;
    QLineEdit* emoji_edit_ = nullptr;
    QLineEdit* owner_edit_ = nullptr;
    QLineEdit* group_edit_ = nullptr;
    QCheckBox* perm_[9] = {};
    QLabel* octal_lbl_ = nullptr;
    QString current_octal_;
};

class OpenWithDialog : public QDialog {
    Q_OBJECT
public:
    OpenWithDialog(const QString& path, const QString& mime, const QJsonArray& apps, QWidget* parent = nullptr);
    QJsonObject result_json() const;
private:
    QString path_;
    QString mime_;
    QListWidget* list_ = nullptr;
    QCheckBox* always_check_ = nullptr;
};

class MoveCopyDialog : public QDialog {
    Q_OBJECT
public:
    MoveCopyDialog(const QString& mode, const QString& current_dir, const QString& conflict_policy, const std::vector<PlaceItem>& places, QWidget* parent = nullptr);
    QJsonObject result_json() const;
private:
    QString mode_;
    QLineEdit* dest_edit_ = nullptr;
    QComboBox* conflict_combo_ = nullptr;
};

class SelectMatchingDialog : public QDialog {
    Q_OBJECT
public:
    explicit SelectMatchingDialog(const QStringList& names, QWidget* parent = nullptr);
    QString pattern() const;
private:
    QStringList names_;
    QLineEdit* edit_ = nullptr;
    QLabel* count_lbl_ = nullptr;
};

class RunProgramChoiceDialog : public QDialog {
    Q_OBJECT
public:
    explicit RunProgramChoiceDialog(const QString& path, QWidget* parent = nullptr);
    QString choice() const { return choice_; }
private:
    QString choice_;
};

class TextResultDialog : public QDialog {
    Q_OBJECT
public:
    TextResultDialog(const QString& title, const QString& text, QWidget* parent = nullptr);
};

class TextPromptDialog : public QDialog {
    Q_OBJECT
public:
    TextPromptDialog(const QString& title, const QString& prompt, const QString& initial_text, QWidget* parent = nullptr);
    QString value() const;
private:
    QLineEdit* edit_ = nullptr;
};

} // namespace sucuri
