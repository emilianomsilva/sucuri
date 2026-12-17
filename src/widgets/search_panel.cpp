#include "widgets/search_panel.hpp"
#include "core/icon_registry.hpp"

#include <QApplication>
#include <QCheckBox>
#include <QClipboard>
#include <QComboBox>
#include <QFileInfo>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QPushButton>
#include <QRadioButton>
#include <QVBoxLayout>

namespace sucuri {

SearchPanel::SearchPanel(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setMaximumHeight(260);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(8, 6, 8, 6);
    root->setSpacing(6);

    auto* top = new QHBoxLayout();
    query_edit_ = new QLineEdit(this);
    query_edit_->setObjectName(QStringLiteral("searchQuery"));
    query_edit_->setPlaceholderText(QStringLiteral("Search files or contents…"));
    start_btn_ = new QPushButton(QStringLiteral("Search"), this);
    start_btn_->setProperty("variant", QStringLiteral("primary"));
    stop_btn_ = new QPushButton(QStringLiteral("Stop"), this);
    stop_btn_->setEnabled(false);
    auto* close_btn = new QPushButton(this);
    close_btn->setProperty("flat", true);
    close_btn->setProperty("iconOnly", true);
    close_btn->setFixedSize(24, 24);
    close_btn->setIcon(IconRegistry::svg_icon(QStringLiteral("x"), 14));
    connect(close_btn, &QPushButton::clicked, this, &SearchPanel::closed);

    top->addWidget(query_edit_, 1);
    top->addWidget(start_btn_);
    top->addWidget(stop_btn_);
    top->addWidget(close_btn);
    root->addLayout(top);

    auto* opts = new QHBoxLayout();
    names_radio_ = new QRadioButton(QStringLiteral("Names"), this);
    names_radio_->setChecked(true);
    content_radio_ = new QRadioButton(QStringLiteral("Content"), this);
    type_combo_ = new QComboBox(this);
    type_combo_->setObjectName(QStringLiteral("searchType"));
    type_combo_->addItems({
        QStringLiteral("all"), QStringLiteral("audio"), QStringLiteral("documents"),
        QStringLiteral("folders"), QStringLiteral("images"), QStringLiteral("pdf"),
        QStringLiteral("spreadsheets"), QStringLiteral("text"), QStringLiteral("videos")
    });
    recursive_check_ = new QCheckBox(QStringLiteral("Recursive"), this);
    recursive_check_->setObjectName(QStringLiteral("searchRecursive"));
    recursive_check_->setChecked(true);
    opts->addWidget(names_radio_);
    opts->addWidget(content_radio_);
    opts->addWidget(type_combo_);
    opts->addWidget(recursive_check_);
    opts->addStretch(1);
    root->addLayout(opts);

    results_ = new QListWidget(this);
    results_->setObjectName(QStringLiteral("searchResults"));
    root->addWidget(results_, 1);

    auto* bottom = new QHBoxLayout();
    status_lbl_ = new QLabel(QStringLiteral("Ready"), this);
    status_lbl_->setObjectName(QStringLiteral("searchStatus"));
    copy_path_btn_ = new QPushButton(this);
    copy_path_btn_->setObjectName(QStringLiteral("searchCopyPathButton"));
    copy_path_btn_->setProperty("flat", true);
    copy_path_btn_->setProperty("iconOnly", true);
    copy_path_btn_->setFixedSize(24, 24);
    copy_path_btn_->setIcon(IconRegistry::svg_icon(QStringLiteral("copy"), 13));
    copy_path_btn_->setToolTip(QStringLiteral("Copy selected hit path"));
    bottom->addWidget(status_lbl_, 1);
    bottom->addWidget(copy_path_btn_);
    root->addLayout(bottom);

    connect(query_edit_, &QLineEdit::returnPressed, this, &SearchPanel::start_search);
    connect(start_btn_, &QPushButton::clicked, this, &SearchPanel::start_search);
    connect(stop_btn_, &QPushButton::clicked, this, &SearchPanel::stop_search);
    connect(copy_path_btn_, &QPushButton::clicked, this, [this]() {
        QListWidgetItem* it = results_->currentItem();
        if (!it && results_->count() > 0) it = results_->item(0);
        if (it) QApplication::clipboard()->setText(it->data(Qt::UserRole).toString());
    });
    connect(results_, &QListWidget::itemActivated, this, [this](QListWidgetItem* it) {
        if (it) emit hit_activated(it->data(Qt::UserRole).toString());
    });
}

void SearchPanel::start_search() {
    const QString q = query_edit_->text().trimmed();
    if (q.isEmpty()) return;
    if (!current_job_id_.isEmpty()) emit search_stopped(current_job_id_);
    current_job_id_ = QStringLiteral("search-%1").arg(job_seq_++);
    hit_count_ = 0;
    results_->clear();
    stop_btn_->setEnabled(true);
    status_lbl_->setText(QStringLiteral("Searching…"));

    QJsonObject opts;
    opts.insert(QStringLiteral("query"), q);
    opts.insert(QStringLiteral("mode"), content_radio_->isChecked() ? QStringLiteral("content") : QStringLiteral("names"));
    opts.insert(QStringLiteral("type_filter"), type_combo_->currentText());
    opts.insert(QStringLiteral("recursive"), recursive_check_->isChecked());
    emit search_started(current_job_id_, opts);
}

void SearchPanel::stop_search() {
    if (current_job_id_.isEmpty()) return;
    const QString jid = current_job_id_;
    current_job_id_.clear();
    stop_btn_->setEnabled(false);
    status_lbl_->setText(QStringLiteral("Stopped (%1 results)").arg(hit_count_));
    emit search_stopped(jid);
}

void SearchPanel::clear_results(const QString& job_id) {
    if (!job_id.isEmpty() && job_id != current_job_id_) return;
    results_->clear();
    hit_count_ = 0;
}

void SearchPanel::append_batch(const QString& job_id, const QJsonObject& batch) {
    if (!current_job_id_.isEmpty() && !job_id.isEmpty() && job_id != current_job_id_) return;
    const QJsonArray hits = batch.value(QStringLiteral("hits")).toArray();
    for (const auto& v : hits) {
        const QJsonObject h = v.toObject();
        const QString path = h.value(QStringLiteral("path")).toString();
        const QString name = h.value(QStringLiteral("name")).toString(QFileInfo(path).fileName());
        const QString snippet = h.value(QStringLiteral("snippet")).toString();
        const QString dir = QFileInfo(path).path();
        const QString label = snippet.isEmpty()
            ? QStringLiteral("%1  (%2)").arg(name, dir)
            : QStringLiteral("%1 — %2  (%3)").arg(name, snippet, dir);
        auto* item = new QListWidgetItem(label, results_);
        item->setData(Qt::UserRole, path);
        item->setToolTip(path);
        ++hit_count_;
    }
    const bool done = batch.value(QStringLiteral("done")).toBool(false);
    if (done) {
        stop_btn_->setEnabled(false);
        status_lbl_->setText(QStringLiteral("%1 results").arg(hit_count_));
    } else {
        status_lbl_->setText(QStringLiteral("Searching… (%1 results)").arg(hit_count_));
    }
}

void SearchPanel::focus_input() {
    query_edit_->setFocus();
    query_edit_->selectAll();
}

} // namespace sucuri
