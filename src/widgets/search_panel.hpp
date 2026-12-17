#pragma once

#include "core/i18n.hpp"

#include <QJsonObject>
#include <QString>
#include <QWidget>

class QCheckBox;
class QComboBox;
class QLabel;
class QLineEdit;
class QListWidget;
class QPushButton;
class QRadioButton;

namespace sucuri {

class SearchPanel : public QWidget {
    Q_OBJECT

public:
    explicit SearchPanel(Translator* translator, QWidget* parent = nullptr);

    void clear_results(const QString& job_id);
    void append_batch(const QString& job_id, const QJsonObject& batch);
    void focus_input();

signals:
    void search_started(const QString& job_id, const QJsonObject& opts);
    void search_stopped(const QString& job_id);
    void hit_activated(const QString& path);
    void closed();

private:
    void start_search();
    void stop_search();

    Translator* tr_ = nullptr;
    QString current_job_id_;
    int job_seq_ = 1;
    int hit_count_ = 0;

    QLineEdit* query_edit_ = nullptr;
    QPushButton* start_btn_ = nullptr;
    QPushButton* stop_btn_ = nullptr;
    QRadioButton* names_radio_ = nullptr;
    QRadioButton* content_radio_ = nullptr;
    QComboBox* type_combo_ = nullptr;
    QCheckBox* recursive_check_ = nullptr;
    QListWidget* results_ = nullptr;
    QLabel* status_lbl_ = nullptr;
    QPushButton* copy_path_btn_ = nullptr;
};

} // namespace sucuri
