#include "widgets/transfers_panel.hpp"
#include "core/format.hpp"
#include "core/icon_registry.hpp"

#include <QCheckBox>
#include <QFrame>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QLabel>
#include <QListWidget>
#include <QProgressBar>
#include <QPushButton>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

TransfersPanel::TransfersPanel(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setMaximumHeight(280);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(8, 6, 8, 6);
    root->setSpacing(6);

    auto* hdr = new QHBoxLayout();
    auto* title = new QLabel(QStringLiteral("Transfers"), this);
    title->setObjectName(QStringLiteral("modalTitle"));
    pause_btn_ = new QPushButton(QStringLiteral("Pause"), this);
    resume_btn_ = new QPushButton(QStringLiteral("Resume"), this);
    cancel_btn_ = new QPushButton(QStringLiteral("Cancel"), this);
    clear_btn_ = new QPushButton(QStringLiteral("Clear Finished"), this);
    auto* close_btn = new QPushButton(this);
    close_btn->setProperty("flat", true);
    close_btn->setProperty("iconOnly", true);
    close_btn->setFixedSize(24, 24);
    close_btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 14));
    connect(close_btn, &QPushButton::clicked, this, &TransfersPanel::closed);

    hdr->addWidget(title);
    hdr->addStretch(1);
    hdr->addWidget(pause_btn_);
    hdr->addWidget(resume_btn_);
    hdr->addWidget(cancel_btn_);
    hdr->addWidget(clear_btn_);
    hdr->addWidget(close_btn);
    root->addLayout(hdr);

    progress_lbl_ = new QLabel(QStringLiteral("No active transfers"), this);
    progress_bar_ = new QProgressBar(this);
    progress_bar_->setRange(0, 100);
    progress_bar_->setFixedHeight(14);
    root->addWidget(progress_lbl_);
    root->addWidget(progress_bar_);

    conflict_box_ = new QFrame(this);
    conflict_box_->setObjectName(QStringLiteral("settingsShortcutCard"));
    conflict_box_->hide();
    auto* clay = new QVBoxLayout(conflict_box_);
    conflict_lbl_ = new QLabel(conflict_box_);
    apply_all_check_ = new QCheckBox(QStringLiteral("Apply to all"), conflict_box_);
    auto* cbtns = new QHBoxLayout();
    auto add_cbtn = [&](const QString& lbl, const QString& choice) {
        auto* b = new QPushButton(lbl, conflict_box_);
        connect(b, &QPushButton::clicked, this, [this, choice]() {
            conflict_box_->hide();
            emit conflict_resolved(conflict_job_id_, conflict_id_, choice, apply_all_check_->isChecked());
        });
        cbtns->addWidget(b);
        return b;
    };
    add_cbtn(QStringLiteral("Skip"), QStringLiteral("skip"));
    add_cbtn(QStringLiteral("Overwrite"), QStringLiteral("overwrite"));
    merge_btn_ = add_cbtn(QStringLiteral("Merge"), QStringLiteral("merge"));
    add_cbtn(QStringLiteral("Keep Both"), QStringLiteral("keep_both"));
    add_cbtn(QStringLiteral("Cancel"), QStringLiteral("cancel"));
    clay->addWidget(conflict_lbl_);
    clay->addWidget(apply_all_check_);
    clay->addLayout(cbtns);
    root->addWidget(conflict_box_);

    jobs_list_ = new QListWidget(this);
    root->addWidget(jobs_list_, 1);

    failures_list_ = new QListWidget(this);
    failures_list_->setMaximumHeight(64);
    failures_list_->hide();
    root->addWidget(failures_list_);

    connect(jobs_list_, &QListWidget::currentRowChanged, this, [this](int) { refresh_ui(); });
    connect(pause_btn_, &QPushButton::clicked, this, [this]() {
        if (const QString id = selected_job_id(); !id.isEmpty()) emit control_requested(id, QStringLiteral("pause"));
    });
    connect(resume_btn_, &QPushButton::clicked, this, [this]() {
        if (const QString id = selected_job_id(); !id.isEmpty()) emit control_requested(id, QStringLiteral("resume"));
    });
    connect(cancel_btn_, &QPushButton::clicked, this, [this]() {
        if (const QString id = selected_job_id(); !id.isEmpty()) emit control_requested(id, QStringLiteral("cancel"));
    });
    connect(clear_btn_, &QPushButton::clicked, this, &TransfersPanel::clear_finished);
    refresh_ui();
}

void TransfersPanel::update_job(const QJsonObject& p) {
    const QString id = p.value(QStringLiteral("job_id")).toVariant().toString();
    if (id.isEmpty()) return;

    const bool is_new = !jobs_.contains(id);
    JobState& j = jobs_[id];
    if (is_new) {
        j.id = id;
        j.started.start();
        job_order_.prepend(id);
    }
    if (p.contains(QStringLiteral("label"))) j.label = p.value(QStringLiteral("label")).toString();
    if (p.contains(QStringLiteral("kind"))) j.kind = p.value(QStringLiteral("kind")).toString();
    if (p.contains(QStringLiteral("state"))) j.state = p.value(QStringLiteral("state")).toString();
    if (p.contains(QStringLiteral("frac"))) j.frac = std::clamp(p.value(QStringLiteral("frac")).toDouble(), 0.0, 1.0);
    if (p.contains(QStringLiteral("done"))) j.done = p.value(QStringLiteral("done")).toInt();
    if (p.contains(QStringLiteral("total"))) j.total = p.value(QStringLiteral("total")).toInt();
    if (p.contains(QStringLiteral("bytes_done"))) j.bytes_done = static_cast<uint64_t>(std::max<qint64>(0, p.value(QStringLiteral("bytes_done")).toInteger()));
    if (p.contains(QStringLiteral("bytes_total"))) j.bytes_total = static_cast<uint64_t>(std::max<qint64>(0, p.value(QStringLiteral("bytes_total")).toInteger()));

    if (p.value(QStringLiteral("failed")).isArray()) {
        for (const auto& fv : p.value(QStringLiteral("failed")).toArray()) {
            const QJsonObject fo = fv.toObject();
            failures_list_->addItem(QStringLiteral("%1: %2").arg(
                fo.value(QStringLiteral("src")).toString(),
                fo.value(QStringLiteral("error")).toString()));
            failures_list_->show();
        }
    }
    refresh_ui();
}

void TransfersPanel::show_conflict(const QJsonObject& c) {
    conflict_job_id_ = c.value(QStringLiteral("job_id")).toVariant().toString();
    conflict_id_ = c.value(QStringLiteral("conflict_id")).toString();
    const QString dest_name = c.value(QStringLiteral("dest_name")).toString();
    conflict_lbl_->setText(QStringLiteral("“%1” already exists.").arg(dest_name));
    merge_btn_->setEnabled(c.value(QStringLiteral("is_dir")).toBool(false));
    apply_all_check_->setChecked(false);
    conflict_box_->show();
}

void TransfersPanel::clear_finished() {
    QStringList kept;
    for (const QString& id : job_order_) {
        const QString st = jobs_.value(id).state;
        if (st == QStringLiteral("running") || st == QStringLiteral("paused") || st == QStringLiteral("conflict")) {
            kept.append(id);
        } else {
            jobs_.remove(id);
        }
    }
    job_order_ = kept;
    failures_list_->clear();
    failures_list_->hide();
    refresh_ui();
}

QString TransfersPanel::selected_job_id() const {
    if (auto* it = jobs_list_->currentItem()) return it->data(Qt::UserRole).toString();
    return job_order_.isEmpty() ? QString() : job_order_.first();
}

void TransfersPanel::refresh_ui() {
    const QString prev_sel = selected_job_id();
    jobs_list_->blockSignals(true);
    jobs_list_->clear();
    int sel_row = 0;
    for (int i = 0; i < job_order_.size(); ++i) {
        const JobState& j = jobs_[job_order_[i]];
        // Fixed overall progress calculation (frac is already overall 0..1!)
        const int pct = (j.state == QStringLiteral("done")) ? 100
            : (j.frac > 0.0 ? static_cast<int>(j.frac * 100.0)
                            : (j.total > 0 ? static_cast<int>(100.0 * j.done / j.total) : 0));
        const QString title = !j.label.isEmpty() ? j.label : (!j.kind.isEmpty() ? j.kind : QStringLiteral("Transfer"));
        auto* item = new QListWidgetItem(QStringLiteral("%1 — %2% [%3]").arg(title).arg(pct).arg(j.state), jobs_list_);
        item->setData(Qt::UserRole, j.id);
        if (j.id == prev_sel) sel_row = i;
    }
    if (jobs_list_->count() > 0) jobs_list_->setCurrentRow(sel_row);
    jobs_list_->blockSignals(false);

    const QString cur_id = selected_job_id();
    if (cur_id.isEmpty() || !jobs_.contains(cur_id)) {
        progress_bar_->setValue(0);
        progress_lbl_->setText(QStringLiteral("No active transfers"));
        pause_btn_->setEnabled(false);
        resume_btn_->setEnabled(false);
        cancel_btn_->setEnabled(false);
        return;
    }

    const JobState& j = jobs_[cur_id];
    const int pct = (j.state == QStringLiteral("done")) ? 100 : static_cast<int>(std::clamp(j.frac, 0.0, 1.0) * 100.0);
    progress_bar_->setValue(pct);

    QString detail = QStringLiteral("%1 — %2% (%3)").arg(j.label.isEmpty() ? j.kind : j.label).arg(pct).arg(j.state);
    if (j.bytes_total > 0) {
        const double elapsed_s = std::max(0.1, j.started.elapsed() / 1000.0);
        const double bps = static_cast<double>(j.bytes_done) / elapsed_s;
        detail += QStringLiteral(" · %1 / %2 · %3/s")
            .arg(format_size(j.bytes_done), format_size(j.bytes_total), format_size(static_cast<uint64_t>(bps)));
        if (bps > 1.0 && j.bytes_total > j.bytes_done) {
            const int eta_s = static_cast<int>((j.bytes_total - j.bytes_done) / bps);
            detail += QStringLiteral(" · ETA %1s").arg(eta_s);
        }
    }
    progress_lbl_->setText(detail);

    pause_btn_->setEnabled(j.state == QStringLiteral("running"));
    resume_btn_->setEnabled(j.state == QStringLiteral("paused"));
    cancel_btn_->setEnabled(j.state == QStringLiteral("running") || j.state == QStringLiteral("paused") || j.state == QStringLiteral("conflict"));
}

} // namespace sucuri
