#pragma once

#include "core/i18n.hpp"

#include <QElapsedTimer>
#include <QHash>
#include <QJsonObject>
#include <QString>
#include <QWidget>

class QCheckBox;
class QFrame;
class QLabel;
class QListWidget;
class QProgressBar;
class QPushButton;

namespace sucuri {

class TransfersPanel : public QWidget {
    Q_OBJECT

public:
    explicit TransfersPanel(Translator* translator, QWidget* parent = nullptr);

    void update_job(const QJsonObject& progress);
    void show_conflict(const QJsonObject& conflict);
    void clear_finished();

signals:
    void control_requested(const QString& job_id, const QString& op);
    void conflict_resolved(const QString& job_id, const QString& conflict_id, const QString& choice, bool apply_all);
    void closed();

private:
    struct JobState {
        QString id;
        QString label;
        QString kind;
        QString state;
        double frac = 0.0;
        int done = 0;
        int total = 0;
        uint64_t bytes_done = 0;
        uint64_t bytes_total = 0;
        QElapsedTimer started;
    };

    void refresh_ui();
    QString selected_job_id() const;

    Translator* tr_ = nullptr;
    QHash<QString, JobState> jobs_;
    QStringList job_order_;

    QListWidget* jobs_list_ = nullptr;
    QProgressBar* progress_bar_ = nullptr;
    QLabel* progress_lbl_ = nullptr;
    QPushButton* pause_btn_ = nullptr;
    QPushButton* resume_btn_ = nullptr;
    QPushButton* cancel_btn_ = nullptr;
    QPushButton* clear_btn_ = nullptr;

    QFrame* conflict_box_ = nullptr;
    QLabel* conflict_lbl_ = nullptr;
    QCheckBox* apply_all_check_ = nullptr;
    QPushButton* merge_btn_ = nullptr;
    QString conflict_job_id_;
    QString conflict_id_;

    QListWidget* failures_list_ = nullptr;
};

} // namespace sucuri
