#include "dialogs/all_dialogs.hpp"
#include "core/format.hpp"
#include "generated/emojis_data.hpp"

#include <QCheckBox>
#include <QComboBox>
#include <QDate>
#include <QDialogButtonBox>
#include <QFileDialog>
#include <QFileInfo>
#include <QFont>
#include <QFormLayout>
#include <QFrame>
#include <QGridLayout>
#include <QGuiApplication>
#include <QHBoxLayout>
#include <QHash>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QPushButton>
#include <QRegularExpression>
#include <QScreen>
#include <QScrollArea>
#include <QSet>
#include <QSpinBox>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

namespace {

// Emoji buttons must not inherit the generic QPushButton horizontal padding
// (5px 12px) or the fixed 32/46 px cells clip the glyph and make it look
// squeezed. Clear the padding and pick a generous emoji font size.
QPushButton* make_emoji_button(const QString& glyph, int box_px, int font_px, QWidget* parent) {
    auto* b = new QPushButton(glyph, parent);
    b->setObjectName(QStringLiteral("emojiButton"));
    b->setProperty("flat", true);
    b->setFixedSize(box_px, box_px);
    b->setAutoDefault(false);
    b->setDefault(false);
    QFont f = b->font();
    f.setPixelSize(font_px);
    f.setFamilies({f.family(), QStringLiteral("Noto Color Emoji"), QStringLiteral("DejaVu Sans")});
    b->setFont(f);
    b->setCursor(Qt::PointingHandCursor);
    b->setStyleSheet(QStringLiteral(
        "QPushButton { background-color: transparent; border: none; padding: 0px; min-height: 0px; font-size: %1px; }"
        " QPushButton:hover { background-color: transparent; border: none; }"
        " QPushButton:pressed { background-color: transparent; border: none; }").arg(font_px));
    return b;
}

QSet<EmojiPickerDialog*> g_open_emoji_pickers;

} // namespace

// ================= CreateArchiveDialog =================

CreateArchiveDialog::CreateArchiveDialog(
    const QStringList& sources, const QString& dest_dir, const QString& default_fmt, QWidget* parent
) : QDialog(parent), sources_(sources), dest_dir_(dest_dir) {
    setWindowTitle(QStringLiteral("Create Archive"));
    resize(420, 240);
    auto* root = new QVBoxLayout(this);
    auto* form = new QFormLayout();

    name_edit_ = new QLineEdit(this);
    name_edit_->setObjectName(QStringLiteral("archiveName"));
    name_edit_->setText(sources.size() == 1 ? QFileInfo(sources.first()).completeBaseName() : QStringLiteral("archive"));

    fmt_combo_ = new QComboBox(this);
    fmt_combo_->setObjectName(QStringLiteral("archiveFormat"));
    fmt_combo_->addItems({QStringLiteral("zip"), QStringLiteral("tar.gz"), QStringLiteral("tar.xz"), QStringLiteral("7z"), QStringLiteral("encryptedZip")});
    const int fi = fmt_combo_->findText(default_fmt);
    if (fi >= 0) fmt_combo_->setCurrentIndex(fi);

    pass_edit_ = new QLineEdit(this);
    pass_edit_->setEchoMode(QLineEdit::Password);
    confirm_edit_ = new QLineEdit(this);
    confirm_edit_->setEchoMode(QLineEdit::Password);

    form->addRow(QStringLiteral("Name:"), name_edit_);
    form->addRow(QStringLiteral("Format:"), fmt_combo_);
    form->addRow(QStringLiteral("Password:"), pass_edit_);
    form->addRow(QStringLiteral("Confirm:"), confirm_edit_);
    root->addLayout(form);

    auto sync_pass = [this, form]() {
        const bool enc = (fmt_combo_->currentText() == QStringLiteral("encryptedZip") || fmt_combo_->currentText() == QStringLiteral("7z"));
        pass_edit_->setVisible(enc);
        confirm_edit_->setVisible(enc);
        if (auto* l = form->labelForField(pass_edit_)) l->setVisible(enc);
        if (auto* l = form->labelForField(confirm_edit_)) l->setVisible(enc);
    };
    connect(fmt_combo_, &QComboBox::currentTextChanged, this, [sync_pass](const QString&) { sync_pass(); });
    sync_pass();

    err_lbl_ = new QLabel(this);
    err_lbl_->setObjectName(QStringLiteral("dialogError"));
    err_lbl_->hide();
    root->addWidget(err_lbl_);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    connect(bb, &QDialogButtonBox::accepted, this, [this]() {
        if (name_edit_->text().trimmed().isEmpty()) {
            err_lbl_->setText(QStringLiteral("Archive name is required."));
            err_lbl_->show();
            return;
        }
        if (fmt_combo_->currentText() == QStringLiteral("encryptedZip")) {
            if (pass_edit_->text().isEmpty() || pass_edit_->text() != confirm_edit_->text()) {
                err_lbl_->setText(QStringLiteral("Passwords must be non-empty and match."));
                err_lbl_->show();
                return;
            }
        }
        accept();
    });
    root->addWidget(bb);
}

QJsonObject CreateArchiveDialog::result_json() const {
    QJsonObject o;
    QJsonArray arr;
    for (const QString& s : sources_) arr.append(s);
    const QString fmt = fmt_combo_->currentText();
    o.insert(QStringLiteral("srcs"), arr);
    o.insert(QStringLiteral("dest_dir"), dest_dir_);
    o.insert(QStringLiteral("name"), name_edit_->text().trimmed());
    o.insert(QStringLiteral("format"), fmt == QStringLiteral("encryptedZip") ? QStringLiteral("7z") : fmt);
    o.insert(QStringLiteral("passphrase"), pass_edit_->text());
    return o;
}

// ================= ExtractArchiveDialog =================

ExtractArchiveDialog::ExtractArchiveDialog(const QString& archive_path, const QString& default_dest, QWidget* parent)
    : QDialog(parent), archive_path_(archive_path) {
    setWindowTitle(QStringLiteral("Extract Archive"));
    resize(420, 170);
    auto* root = new QVBoxLayout(this);
    auto* form = new QFormLayout();
    dest_edit_ = new QLineEdit(default_dest, this);
    pass_edit_ = new QLineEdit(this);
    pass_edit_->setEchoMode(QLineEdit::Password);
    pass_edit_->setPlaceholderText(QStringLiteral("Optional passphrase"));
    form->addRow(QStringLiteral("Destination:"), dest_edit_);
    form->addRow(QStringLiteral("Passphrase:"), pass_edit_);
    root->addLayout(form);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QJsonObject ExtractArchiveDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("archive"), archive_path_);
    o.insert(QStringLiteral("dest_dir"), dest_edit_->text().trimmed());
    o.insert(QStringLiteral("passphrase"), pass_edit_->text());
    return o;
}

// ================= BatchRenameDialog =================

BatchRenameDialog::BatchRenameDialog(const QStringList& names, QWidget* parent)
    : QDialog(parent), names_(names) {
    setWindowTitle(QStringLiteral("Batch Rename"));
    resize(540, 420);
    auto* root = new QVBoxLayout(this);
    auto* form = new QFormLayout();

    pattern_edit_ = new QLineEdit(QStringLiteral("{name}_{n:3}.{ext}"), this);
    pattern_edit_->setObjectName(QStringLiteral("renamePattern"));
    find_edit_ = new QLineEdit(this);
    find_edit_->setObjectName(QStringLiteral("renameFind"));
    replace_edit_ = new QLineEdit(this);
    replace_edit_->setObjectName(QStringLiteral("renameReplace"));
    regex_check_ = new QCheckBox(QStringLiteral("Regular expression"), this);
    regex_check_->setObjectName(QStringLiteral("renameRegex"));

    form->addRow(QStringLiteral("Pattern:"), pattern_edit_);
    form->addRow(QStringLiteral("Find:"), find_edit_);
    form->addRow(QStringLiteral("Replace:"), replace_edit_);
    form->addRow(QString(), regex_check_);
    root->addLayout(form);

    preview_list_ = new QListWidget(this);
    preview_list_->setObjectName(QStringLiteral("renamePreview"));
    root->addWidget(preview_list_, 1);

    err_lbl_ = new QLabel(this);
    err_lbl_->setObjectName(QStringLiteral("dialogError"));
    err_lbl_->hide();
    root->addWidget(err_lbl_);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    apply_btn_ = bb->button(QDialogButtonBox::Ok);
    apply_btn_->setText(QStringLiteral("Rename"));
    apply_btn_->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);

    connect(pattern_edit_, &QLineEdit::textChanged, this, &BatchRenameDialog::recompute_preview);
    connect(find_edit_, &QLineEdit::textChanged, this, &BatchRenameDialog::recompute_preview);
    connect(replace_edit_, &QLineEdit::textChanged, this, &BatchRenameDialog::recompute_preview);
    connect(regex_check_, &QCheckBox::toggled, this, &BatchRenameDialog::recompute_preview);
    recompute_preview();
}

void BatchRenameDialog::recompute_preview() {
    preview_list_->clear();
    last_steps_ = QJsonArray();
    err_lbl_->hide();
    apply_btn_->setEnabled(true);

    const QString find_s = find_edit_->text();
    const QString rep_s = replace_edit_->text();
    const QString pat = pattern_edit_->text();
    const QString today = QDate::currentDate().toString(QStringLiteral("yyyyMMdd"));

    QRegularExpression re;
    if (regex_check_->isChecked() && !find_s.isEmpty()) {
        re = QRegularExpression(find_s);
        if (!re.isValid()) {
            err_lbl_->setText(QStringLiteral("Invalid regex: ") + re.errorString());
            err_lbl_->show();
            apply_btn_->setEnabled(false);
            return;
        }
    }

    QSet<QString> taken;
    for (int i = 0; i < names_.size(); ++i) {
        const QString orig = names_[i];
        QString work = orig;
        if (!find_s.isEmpty()) {
            if (regex_check_->isChecked()) work.replace(re, rep_s);
            else work.replace(find_s, rep_s);
        }
        const int dot = work.lastIndexOf(QLatin1Char('.'));
        const QString stem = (dot > 0) ? work.left(dot) : work;
        const QString ext = (dot > 0) ? work.mid(dot + 1) : QString();

        QString out = pat.isEmpty() ? work : pat;
        out.replace(QStringLiteral("{name}"), stem, Qt::CaseInsensitive);
        out.replace(QStringLiteral("{ext}"), ext, Qt::CaseInsensitive);
        out.replace(QStringLiteral("{date}"), today, Qt::CaseInsensitive);
        static const QRegularExpression kNumTok(QStringLiteral("\\{n(?::([0-9]+))?\\}"), QRegularExpression::CaseInsensitiveOption);
        auto it = kNumTok.globalMatch(out);
        QString built;
        int pos = 0;
        while (it.hasNext()) {
            auto m = it.next();
            built += out.mid(pos, m.capturedStart() - pos);
            const int w = m.captured(1).isEmpty() ? 1 : std::clamp(m.captured(1).toInt(), 1, 10);
            built += QString::number(i + 1).rightJustified(w, QLatin1Char('0'));
            pos = m.capturedEnd();
        }
        built += out.mid(pos);
        if (built.endsWith(QLatin1Char('.')) && ext.isEmpty()) built.chop(1);

        // Collision avoidance
        QString final_name = built;
        int suffix = 2;
        while (taken.contains(final_name)) {
            const int d2 = built.lastIndexOf(QLatin1Char('.'));
            final_name = (d2 > 0)
                ? QStringLiteral("%1 (%2).%3").arg(built.left(d2)).arg(suffix++).arg(built.mid(d2 + 1))
                : QStringLiteral("%1 (%2)").arg(built).arg(suffix++);
        }
        taken.insert(final_name);

        preview_list_->addItem(QStringLiteral("%1  →  %2").arg(orig, final_name));
        QJsonObject step;
        step.insert(QStringLiteral("old"), orig);
        step.insert(QStringLiteral("new"), final_name);
        last_steps_.append(step);
    }
}

void BatchRenameDialog::set_preview_entries(const QJsonArray& entries) {
    preview_list_->clear();
    last_steps_ = entries;
    for (const auto& v : entries) {
        const QJsonObject o = v.toObject();
        preview_list_->addItem(QStringLiteral("%1  →  %2").arg(
            o.value(QStringLiteral("old")).toString(),
            o.value(QStringLiteral("new")).toString()));
    }
}

QJsonObject BatchRenameDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("pattern"), pattern_edit_->text());
    o.insert(QStringLiteral("find"), find_edit_->text());
    o.insert(QStringLiteral("replace"), replace_edit_->text());
    o.insert(QStringLiteral("use_regex"), regex_check_->isChecked());
    o.insert(QStringLiteral("steps"), last_steps_);
    return o;
}

// ================= ColumnChooserDialog =================

ColumnChooserDialog::ColumnChooserDialog(const QStringList& current_cols, const QStringList& grid_captions, QWidget* parent)
    : QDialog(parent) {
    setWindowTitle(QStringLiteral("Choose Columns"));
    resize(380, 380);
    auto* root = new QVBoxLayout(this);

    const QStringList all = {
        QStringLiteral("size"), QStringLiteral("modified"), QStringLiteral("type"),
        QStringLiteral("created"), QStringLiteral("accessed"), QStringLiteral("owner"),
        QStringLiteral("group"), QStringLiteral("permissions")
    };
    list_ = new QListWidget(this);
    list_->setObjectName(QStringLiteral("columnList"));

    // Preserve active order first, then inactive
    QStringList ordered = current_cols;
    for (const QString& c : all) if (!ordered.contains(c)) ordered.append(c);
    for (const QString& c : ordered) {
        if (!all.contains(c)) continue;
        auto* it = new QListWidgetItem(c, list_);
        it->setFlags(it->flags() | Qt::ItemIsUserCheckable);
        it->setCheckState(current_cols.contains(c) ? Qt::Checked : Qt::Unchecked);
    }
    root->addWidget(list_, 1);

    auto* mv = new QHBoxLayout();
    auto* up = new QPushButton(QStringLiteral("Move Up"), this);
    auto* dn = new QPushButton(QStringLiteral("Move Down"), this);
    auto* rst = new QPushButton(QStringLiteral("Reset"), this);
    connect(up, &QPushButton::clicked, this, [this]() {
        const int r = list_->currentRow();
        if (r > 0) { auto* it = list_->takeItem(r); list_->insertItem(r - 1, it); list_->setCurrentRow(r - 1); }
    });
    connect(dn, &QPushButton::clicked, this, [this]() {
        const int r = list_->currentRow();
        if (r >= 0 && r + 1 < list_->count()) { auto* it = list_->takeItem(r); list_->insertItem(r + 1, it); list_->setCurrentRow(r + 1); }
    });
    connect(rst, &QPushButton::clicked, this, [this]() {
        const QStringList def = {QStringLiteral("size"), QStringLiteral("modified"), QStringLiteral("type")};
        for (int i = 0; i < list_->count(); ++i) {
            list_->item(i)->setCheckState(def.contains(list_->item(i)->text()) ? Qt::Checked : Qt::Unchecked);
        }
    });
    mv->addWidget(up);
    mv->addWidget(dn);
    mv->addStretch(1);
    mv->addWidget(rst);
    root->addLayout(mv);

    auto* caps = new QFormLayout();
    cap1_ = new QComboBox(this);
    cap2_ = new QComboBox(this);
    cap1_->addItem(QStringLiteral("(None)"), QString());
    cap2_->addItem(QStringLiteral("(None)"), QString());
    for (const QString& c : all) { cap1_->addItem(c, c); cap2_->addItem(c, c); }
    if (grid_captions.size() >= 1) cap1_->setCurrentIndex(std::max(0, cap1_->findData(grid_captions[0])));
    if (grid_captions.size() >= 2) cap2_->setCurrentIndex(std::max(0, cap2_->findData(grid_captions[1])));
    caps->addRow(QStringLiteral("Grid caption 1:"), cap1_);
    caps->addRow(QStringLiteral("Grid caption 2:"), cap2_);
    root->addLayout(caps);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QStringList ColumnChooserDialog::selected_columns() const {
    QStringList out;
    for (int i = 0; i < list_->count(); ++i) {
        if (list_->item(i)->checkState() == Qt::Checked) out.append(list_->item(i)->text());
    }
    return out;
}

QStringList ColumnChooserDialog::selected_captions() const {
    QStringList out;
    const QString c1 = cap1_->currentData().toString();
    const QString c2 = cap2_->currentData().toString();
    if (!c1.isEmpty()) out.append(c1);
    if (!c2.isEmpty() && c2 != c1) out.append(c2);
    return out;
}

// ================= ConfirmDialog =================

ConfirmDialog::ConfirmDialog(const QString& title, const QString& message, const QString& ok_label, bool danger, QWidget* parent)
    : QDialog(parent) {
    setWindowTitle(title);
    resize(400, 140);
    auto* root = new QVBoxLayout(this);
    auto* lbl = new QLabel(message, this);
    lbl->setObjectName(QStringLiteral("confirmMessage"));
    lbl->setWordWrap(true);
    root->addWidget(lbl);
    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    auto* ok = bb->button(QDialogButtonBox::Ok);
    ok->setText(ok_label);
    ok->setProperty("variant", danger ? QStringLiteral("danger") : QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

// ================= ConnectServerDialog (SEC-14) =================

ConnectServerDialog::ConnectServerDialog(QWidget* parent) : QDialog(parent) {
    setWindowTitle(QStringLiteral("Connect to Server"));
    resize(440, 260);
    auto* root = new QVBoxLayout(this);
    auto* form = new QFormLayout();

    scheme_combo_ = new QComboBox(this);
    scheme_combo_->addItems({
        QStringLiteral("sftp"), QStringLiteral("ssh"), QStringLiteral("smb"),
        QStringLiteral("davs"), QStringLiteral("dav"), QStringLiteral("ftp"),
        QStringLiteral("ftps"), QStringLiteral("nfs"), QStringLiteral("afp")
    });
    host_edit_ = new QLineEdit(this);
    host_edit_->setPlaceholderText(QStringLiteral("server.example.com"));
    user_edit_ = new QLineEdit(this);
    port_spin_ = new QSpinBox(this);
    port_spin_->setRange(0, 65535);
    port_spin_->setSpecialValueText(QStringLiteral("(default)"));
    path_edit_ = new QLineEdit(QStringLiteral("/"), this);

    form->addRow(QStringLiteral("Protocol:"), scheme_combo_);
    form->addRow(QStringLiteral("Host:"), host_edit_);
    form->addRow(QStringLiteral("User:"), user_edit_);
    form->addRow(QStringLiteral("Port:"), port_spin_);
    form->addRow(QStringLiteral("Path:"), path_edit_);
    root->addLayout(form);

    err_lbl_ = new QLabel(this);
    err_lbl_->setObjectName(QStringLiteral("dialogError"));
    err_lbl_->hide();
    root->addWidget(err_lbl_);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setText(QStringLiteral("Connect"));
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    connect(bb, &QDialogButtonBox::accepted, this, [this]() {
        QString err;
        uri_ = build_server_uri(scheme_combo_->currentText(), host_edit_->text(), user_edit_->text(), port_spin_->value(), path_edit_->text(), &err);
        if (uri_.isEmpty()) {
            err_lbl_->setText(err);
            err_lbl_->show();
            return;
        }
        accept();
    });
    root->addWidget(bb);
}

QJsonObject ConnectServerDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("uri"), uri_);
    o.insert(QStringLiteral("scheme"), scheme_combo_->currentText());
    o.insert(QStringLiteral("host"), host_edit_->text().trimmed());
    return o;
}

// ================= EmojiPickerDialog (4,782 CLDR emojis) =================

EmojiPickerDialog::EmojiPickerDialog(QWidget* parent) : QDialog(parent) {
    setWindowTitle(QStringLiteral("Insert Emoji"));
    setSizeGripEnabled(true);
    auto* root = new QVBoxLayout(this);

    search_edit_ = new QLineEdit(this);
    search_edit_->setObjectName(QStringLiteral("emojiSearch"));
    search_edit_->setPlaceholderText(QStringLiteral("Search emoji…"));
    {
        QFont f = search_edit_->font();
        f.setPixelSize(15);
        search_edit_->setFont(f);
    }
    root->addWidget(search_edit_);

    cat_combo_ = new QComboBox(this);
    cat_combo_->setObjectName(QStringLiteral("emojiCategory"));
    {
        QFont f = cat_combo_->font();
        f.setPixelSize(15);
        cat_combo_->setFont(f);
    }
    for (const auto& c : gen::kEmojiCategories) {
        const QString lbl = QStringLiteral("%1  %2")
            .arg(QString::fromUtf8(c.icon.data(), static_cast<int>(c.icon.size())),
                 QString::fromUtf8(c.label.data(), static_cast<int>(c.label.size())));
        cat_combo_->addItem(lbl, QString::fromUtf8(c.id.data(), static_cast<int>(c.id.size())));
    }
    root->addWidget(cat_combo_);

    auto* scroll = new QScrollArea(this);
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);
    scroll->setMinimumHeight(300);
    scroll->setMinimumWidth(8 * 46 + 7 * 4 + 24);
    grid_host_ = new QWidget(scroll);
    grid_ = new QGridLayout(grid_host_);
    grid_->setSpacing(4);
    scroll->setWidget(grid_host_);
    root->addWidget(scroll, 1);

    auto* err_lbl = new QLabel(this);
    err_lbl->setObjectName(QStringLiteral("dialogError"));
    err_lbl->setWordWrap(true);
    err_lbl->hide();
    root->addWidget(err_lbl);

    auto* footer = new QHBoxLayout();
    footer->addStretch(1);
    auto* cancel_btn = new QPushButton(QStringLiteral("Cancel"), this);
    auto* insert_btn = new QPushButton(QStringLiteral("Insert"), this);
    insert_btn->setDefault(true);
    connect(cancel_btn, &QPushButton::clicked, this, &QDialog::reject);
    connect(insert_btn, &QPushButton::clicked, this, [this, err_lbl]() {
        if (chosen_.isEmpty()) {
            err_lbl->setText(QStringLiteral("No emoji selected."));
            err_lbl->show();
            return;
        }
        accept();
    });
    footer->addWidget(cancel_btn);
    footer->addWidget(insert_btn);
    root->addLayout(footer);

    g_open_emoji_pickers.insert(this);
    connect(search_edit_, &QLineEdit::textChanged, this, [this](const QString&) { request_results(); });
    connect(cat_combo_, &QComboBox::currentIndexChanged, this, [this](int) { request_results(); });

    // Match the PySide BaseDialog behaviour: size from content hint, clamped
    // to the available screen area and freely resizable.
    layout()->activate();
    QSize hint = sizeHint().expandedTo(minimumSizeHint());
    int w = std::max(280, hint.width());
    int h = std::max(120, hint.height());
    if (QScreen* scr = QGuiApplication::primaryScreen()) {
        const QRect avail = scr->availableGeometry();
        w = std::min(w, std::max(280, avail.width() - 48));
        h = std::min(h, std::max(160, avail.height() - 64));
    }
    resize(w, h);
}

EmojiPickerDialog::~EmojiPickerDialog() {
    g_open_emoji_pickers.remove(this);
}

void EmojiPickerDialog::set_search_handler(std::function<void(const QString&, const QString&, const QString&, int)> handler) {
    search_handler_ = std::move(handler);
    if (search_handler_) request_results();
}

void EmojiPickerDialog::request_results() {
    if (!search_handler_) return;
    current_request_ = QStringLiteral("emoji-%1").arg(++request_seq_);
    search_handler_(current_request_, search_edit_->text().trimmed(), cat_combo_->currentData().toString(), 240);
}

void EmojiPickerDialog::populate_from_items(const QJsonArray& items) {
    while (QLayoutItem* it = grid_->takeAt(0)) {
        if (it->widget()) it->widget()->deleteLater();
        delete it;
    }
    int added = 0;
    for (const QJsonValue& v : items) {
        const QJsonObject o = v.toObject();
        const QString g = o.value(QStringLiteral("glyph")).toString();
        if (g.isEmpty()) continue;
        const QString name = o.value(QStringLiteral("name")).toString();
        const QString cat = o.value(QStringLiteral("category")).toString();
        auto* btn = make_emoji_button(g, 46, 28, grid_host_);
        btn->setToolTip(cat.isEmpty() ? name : QStringLiteral("%1 — %2").arg(name, cat));
        connect(btn, &QPushButton::clicked, this, [this, g]() {
            chosen_ = g;
            emit emoji_chosen(g);
            accept();
        });
        grid_->addWidget(btn, added / 8, added % 8);
        ++added;
    }
}

void EmojiPickerDialog::deliver_results(const QString& request_id, const QJsonArray& items) {
    if (request_id != current_request_) return;
    populate_from_items(items);
}

void deliver_emoji_results(const QString& request_id, const QJsonArray& items) {
    const auto open = g_open_emoji_pickers;
    for (EmojiPickerDialog* dlg : open) {
        if (dlg) dlg->deliver_results(request_id, items);
    }
}

// ================= PropertiesDialog =================

PropertiesDialog::PropertiesDialog(
    const FileEntry& entry,
    const QString& media_summary,
    std::function<void(const QString&)> on_emoji_change,
    QWidget* parent
) : QDialog(parent), entry_(entry), on_emoji_change_(std::move(on_emoji_change)) {
    setWindowTitle(QStringLiteral("Properties — ") + entry.name);
    resize(520, 680);
    auto* root = new QVBoxLayout(this);
    root->setSpacing(10);

    auto* info = new QFormLayout();
    info->addRow(QStringLiteral("Name:"), new QLabel(entry.name, this));
    info->addRow(QStringLiteral("Path:"), new QLabel(entry.path, this));
    info->addRow(QStringLiteral("Type:"), new QLabel(format_type_label(entry.is_dir, entry.extension), this));
    info->addRow(QStringLiteral("Size:"), new QLabel(format_size(entry.size), this));
    info->addRow(QStringLiteral("Modified:"), new QLabel(format_date(entry.modified_ms, QStringLiteral("iso")), this));
    info->addRow(QStringLiteral("Mode:"), new QLabel(entry.mode.isEmpty() ? QStringLiteral("—") : entry.mode, this));
    if (!media_summary.isEmpty()) info->addRow(QStringLiteral("Media:"), new QLabel(media_summary, this));
    root->addLayout(info);

    // Emoji section (PySide layout: preview + input, 11-column quick grid)
    auto* ebox = new QFrame(this);
    ebox->setObjectName(QStringLiteral("settingsShortcutCard"));
    auto* elay = new QVBoxLayout(ebox);
    elay->setContentsMargins(0, 2, 0, 2);
    elay->setSpacing(6);

    auto* erow = new QHBoxLayout();
    erow->setContentsMargins(0, 0, 0, 0);
    erow->setSpacing(6);
    erow->addWidget(new QLabel(QStringLiteral("Emoji badge"), ebox));

    auto* preview = new QLabel(QStringLiteral("·"), ebox);
    preview->setObjectName(QStringLiteral("propsEmojiPreview"));
    preview->setAlignment(Qt::AlignCenter);
    preview->setFixedSize(34, 34);
    {
        QFont f = preview->font();
        f.setPixelSize(22);
        f.setFamilies({f.family(), QStringLiteral("Noto Color Emoji"), QStringLiteral("DejaVu Sans")});
        preview->setFont(f);
    }
    preview->setStyleSheet(QStringLiteral("QLabel#propsEmojiPreview { font-size: 22px; background: transparent; }"));
    erow->addWidget(preview);

    emoji_edit_ = new QLineEdit(entry.emoji, ebox);
    emoji_edit_->setPlaceholderText(QStringLiteral("Type or paste an emoji…"));
    erow->addWidget(emoji_edit_, 1);
    auto* eapply = new QPushButton(QStringLiteral("Apply"), ebox);
    auto* eclear = new QPushButton(QStringLiteral("Remove"), ebox);
    erow->addWidget(eapply);
    erow->addWidget(eclear);
    elay->addLayout(erow);

    QHash<QString, QPushButton*> suggested;
    auto* qgrid = new QGridLayout();
    qgrid->setContentsMargins(0, 0, 0, 0);
    qgrid->setSpacing(3);
    for (size_t i = 0; i < gen::kSuggestedEmojis.size(); ++i) {
        const QString g = QString::fromUtf8(gen::kSuggestedEmojis[i].data(), static_cast<int>(gen::kSuggestedEmojis[i].size()));
        auto* b = new QPushButton(g, ebox);
        b->setObjectName(QStringLiteral("propsEmojiOption%1").arg(i));
        b->setCheckable(true);
        b->setCursor(Qt::PointingHandCursor);
        b->setFixedSize(34, 34);
        QFont f = b->font();
        f.setPixelSize(20);
        f.setFamilies({f.family(), QStringLiteral("Noto Color Emoji"), QStringLiteral("DejaVu Sans")});
        b->setFont(f);
        b->setStyleSheet(QStringLiteral(
            "QPushButton { background-color: transparent; border: 1px solid transparent; padding: 0px; min-height: 0px; font-size: 20px; }"
            " QPushButton:hover { background-color: transparent; border-color: palette(mid); }"
            " QPushButton:checked { background-color: transparent; border: 2px solid palette(highlight); }"));
        b->setToolTip(g);
        qgrid->addWidget(b, static_cast<int>(i / 11), static_cast<int>(i % 11));
        suggested.insert(g, b);
    }
    elay->addLayout(qgrid);

    auto* all_row = new QHBoxLayout();
    all_row->setContentsMargins(0, 0, 0, 0);
    all_row->addStretch(1);
    auto* eall = new QPushButton(QStringLiteral("All emojis…"), ebox);
    all_row->addWidget(eall);
    elay->addLayout(all_row);
    root->addWidget(ebox);

    auto update_preview = [preview, edit = emoji_edit_]() {
        const QString g = first_grapheme_cluster(edit->text());
        preview->setText(g.isEmpty() ? QStringLiteral("·") : g);
    };
    auto sync_checks = [suggested, edit = emoji_edit_]() {
        const QString g = first_grapheme_cluster(edit->text());
        for (auto it = suggested.constBegin(); it != suggested.constEnd(); ++it) {
            it.value()->setChecked(!g.isEmpty() && it.key() == g);
        }
    };
    auto apply_glyph = [this, update_preview, sync_checks](const QString& glyph) {
        const QString g = first_grapheme_cluster(glyph);
        if (emoji_edit_->text() != g) emoji_edit_->setText(g);
        update_preview();
        sync_checks();
        if (on_emoji_change_) on_emoji_change_(g);
    };

    connect(emoji_edit_, &QLineEdit::textChanged, this,
            [update_preview, sync_checks](const QString&) { update_preview(); sync_checks(); });
    connect(emoji_edit_, &QLineEdit::returnPressed, this,
            [apply_glyph, edit = emoji_edit_]() { apply_glyph(edit->text()); });
    connect(eapply, &QPushButton::clicked, this,
            [apply_glyph, edit = emoji_edit_]() { apply_glyph(edit->text()); });
    connect(eclear, &QPushButton::clicked, this, [apply_glyph]() { apply_glyph(QString()); });
    for (auto it = suggested.constBegin(); it != suggested.constEnd(); ++it) {
        const QString g = it.key();
        connect(it.value(), &QPushButton::clicked, this, [apply_glyph, g]() { apply_glyph(g); });
    }
    connect(eall, &QPushButton::clicked, this, [this, apply_glyph]() {
        EmojiPickerDialog dlg(this);
        dlg.set_search_handler(on_emoji_search_);
        if (dlg.exec() == QDialog::Accepted && !dlg.chosen_emoji().isEmpty()) {
            apply_glyph(dlg.chosen_emoji());
        }
    });
    update_preview();
    sync_checks();

    // Owner/Group & 3x3 Permissions
    auto* og = new QFormLayout();
    owner_edit_ = new QLineEdit(entry.owner, this);
    group_edit_ = new QLineEdit(entry.group, this);
    og->addRow(QStringLiteral("Owner:"), owner_edit_);
    og->addRow(QStringLiteral("Group:"), group_edit_);
    root->addLayout(og);

    auto* pgrid = new QGridLayout();
    pgrid->addWidget(new QLabel(QStringLiteral("Read"), this), 0, 1);
    pgrid->addWidget(new QLabel(QStringLiteral("Write"), this), 0, 2);
    pgrid->addWidget(new QLabel(QStringLiteral("Exec"), this), 0, 3);
    const char* rows_lbl[3] = {"Owner", "Group", "Other"};
    const QString m = entry.mode.size() == 10 ? entry.mode.mid(1) : entry.mode;
    for (int r = 0; r < 3; ++r) {
        pgrid->addWidget(new QLabel(QLatin1String(rows_lbl[r]), this), r + 1, 0);
        for (int c = 0; c < 3; ++c) {
            const int idx = r * 3 + c;
            perm_[idx] = new QCheckBox(this);
            if (idx < m.size()) perm_[idx]->setChecked(m.at(idx) != QLatin1Char('-'));
            connect(perm_[idx], &QCheckBox::toggled, this, &PropertiesDialog::update_octal);
            pgrid->addWidget(perm_[idx], r + 1, c + 1);
        }
    }
    root->addLayout(pgrid);

    octal_lbl_ = new QLabel(this);
    octal_lbl_->setObjectName(QStringLiteral("monoValue"));
    root->addWidget(octal_lbl_);
    update_octal();

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Apply | QDialogButtonBox::Close, this);
    connect(bb->button(QDialogButtonBox::Apply), &QPushButton::clicked, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

void PropertiesDialog::update_octal() {
    int mode = 0;
    static constexpr int kBits[9] = {0400, 0200, 0100, 0040, 0020, 0010, 0004, 0002, 0001};
    for (int i = 0; i < 9; ++i) if (perm_[i]->isChecked()) mode |= kBits[i];
    current_octal_ = QString::number(mode, 8).rightJustified(3, QLatin1Char('0'));
    octal_lbl_->setText(QStringLiteral("Octal: %1").arg(current_octal_));
}

void PropertiesDialog::set_emoji_search_handler(std::function<void(const QString&, const QString&, const QString&, int)> handler) {
    on_emoji_search_ = std::move(handler);
}

QJsonObject PropertiesDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("path"), entry_.path);
    o.insert(QStringLiteral("octal"), current_octal_);
    o.insert(QStringLiteral("owner"), owner_edit_->text().trimmed());
    o.insert(QStringLiteral("group"), group_edit_->text().trimmed());
    o.insert(QStringLiteral("emoji"), emoji_edit_->text().trimmed());
    return o;
}

// ================= OpenWithDialog =================

OpenWithDialog::OpenWithDialog(const QString& path, const QString& mime, const QJsonArray& apps, QWidget* parent)
    : QDialog(parent), path_(path), mime_(mime) {
    setWindowTitle(QStringLiteral("Open With"));
    resize(400, 340);
    auto* root = new QVBoxLayout(this);
    root->addWidget(new QLabel(QStringLiteral("Open %1 (%2) with:").arg(QFileInfo(path).fileName(), mime), this));
    list_ = new QListWidget(this);
    int def_row = 0;
    for (int i = 0; i < apps.size(); ++i) {
        const QJsonObject a = apps[i].toObject();
        QString lbl = a.value(QStringLiteral("name")).toString();
        if (a.value(QStringLiteral("default")).toBool()) { lbl += QStringLiteral(" (default)"); def_row = i; }
        else if (a.value(QStringLiteral("recommended")).toBool()) { lbl += QStringLiteral(" ★"); }
        auto* it = new QListWidgetItem(lbl, list_);
        it->setData(Qt::UserRole, a.value(QStringLiteral("id")).toString());
    }
    if (list_->count() > 0) list_->setCurrentRow(def_row);
    connect(list_, &QListWidget::itemDoubleClicked, this, &QDialog::accept);
    root->addWidget(list_, 1);

    always_check_ = new QCheckBox(QStringLiteral("Always use this application"), this);
    root->addWidget(always_check_);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setText(QStringLiteral("Open"));
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QJsonObject OpenWithDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("path"), path_);
    o.insert(QStringLiteral("mime"), mime_);
    o.insert(QStringLiteral("app_id"), list_->currentItem() ? list_->currentItem()->data(Qt::UserRole).toString() : QString());
    o.insert(QStringLiteral("set_default"), always_check_->isChecked());
    return o;
}

// ================= MoveCopyDialog =================

MoveCopyDialog::MoveCopyDialog(
    const QString& mode, const QString& current_dir, const QString& conflict_policy,
    const std::vector<PlaceItem>& places, QWidget* parent
) : QDialog(parent), mode_(mode) {
    setWindowTitle(mode == QStringLiteral("move") ? QStringLiteral("Move to…") : QStringLiteral("Copy to…"));
    resize(440, 340);
    auto* root = new QVBoxLayout(this);

    auto* drow = new QHBoxLayout();
    dest_edit_ = new QLineEdit(current_dir, this);
    auto* browse = new QPushButton(QStringLiteral("Browse…"), this);
    connect(browse, &QPushButton::clicked, this, [this]() {
        const QString d = QFileDialog::getExistingDirectory(this, QStringLiteral("Select Destination"), dest_edit_->text());
        if (!d.isEmpty()) dest_edit_->setText(d);
    });
    drow->addWidget(dest_edit_, 1);
    drow->addWidget(browse);
    root->addLayout(drow);

    auto* plist = new QListWidget(this);
    for (const auto& p : places) {
        if (p.path.contains(QStringLiteral("://"))) continue;
        auto* it = new QListWidgetItem(p.label.isEmpty() ? p.path : p.label, plist);
        it->setData(Qt::UserRole, p.path);
    }
    connect(plist, &QListWidget::itemDoubleClicked, this, [this](QListWidgetItem* it) {
        if (it) dest_edit_->setText(it->data(Qt::UserRole).toString());
    });
    root->addWidget(plist, 1);

    conflict_combo_ = new QComboBox(this);
    conflict_combo_->addItems({QStringLiteral("ask"), QStringLiteral("overwrite"), QStringLiteral("skip"), QStringLiteral("keep_both")});
    conflict_combo_->setCurrentText(conflict_policy);
    auto* cf = new QFormLayout();
    cf->addRow(QStringLiteral("On conflict:"), conflict_combo_);
    root->addLayout(cf);

    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QJsonObject MoveCopyDialog::result_json() const {
    QJsonObject o;
    o.insert(QStringLiteral("mode"), mode_);
    o.insert(QStringLiteral("dest_dir"), dest_edit_->text().trimmed());
    o.insert(QStringLiteral("conflict_policy"), conflict_combo_->currentText());
    return o;
}

// ================= SelectMatchingDialog =================

SelectMatchingDialog::SelectMatchingDialog(const QStringList& names, QWidget* parent)
    : QDialog(parent), names_(names) {
    setWindowTitle(QStringLiteral("Select Items Matching"));
    resize(380, 140);
    auto* root = new QVBoxLayout(this);
    edit_ = new QLineEdit(this);
    edit_->setPlaceholderText(QStringLiteral("*.jpg"));
    count_lbl_ = new QLabel(QStringLiteral("0 matching"), this);
    connect(edit_, &QLineEdit::textChanged, this, [this](const QString& pat) {
        int n = 0;
        const QRegularExpression re(QRegularExpression::wildcardToRegularExpression(pat), QRegularExpression::CaseInsensitiveOption);
        for (const QString& s : names_) if (!pat.isEmpty() && (re.match(s).hasMatch() || fuzzy_match(s, pat))) ++n;
        count_lbl_->setText(QStringLiteral("%1 matching").arg(n));
    });
    root->addWidget(edit_);
    root->addWidget(count_lbl_);
    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setText(QStringLiteral("Select"));
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QString SelectMatchingDialog::pattern() const { return edit_->text().trimmed(); }

// ================= RunProgramChoiceDialog =================

RunProgramChoiceDialog::RunProgramChoiceDialog(const QString& path, QWidget* parent) : QDialog(parent) {
    setWindowTitle(QStringLiteral("Run Executable"));
    resize(420, 160);
    auto* root = new QVBoxLayout(this);
    root->addWidget(new QLabel(QStringLiteral("Do you want to run “%1”, or display its contents?").arg(QFileInfo(path).fileName()), this));
    auto* pl = new QLabel(path, this);
    pl->setObjectName(QStringLiteral("monoValue"));
    pl->setTextInteractionFlags(Qt::TextSelectableByMouse);
    root->addWidget(pl);

    auto* row = new QHBoxLayout();
    auto* cancel = new QPushButton(QStringLiteral("Cancel"), this);
    auto* disp = new QPushButton(QStringLiteral("Display"), this);
    auto* term = new QPushButton(QStringLiteral("Run in Terminal"), this);
    auto* run = new QPushButton(QStringLiteral("Run"), this);
    run->setProperty("variant", QStringLiteral("primary"));
    connect(cancel, &QPushButton::clicked, this, &QDialog::reject);
    connect(disp, &QPushButton::clicked, this, [this]() { choice_ = QStringLiteral("display"); accept(); });
    connect(term, &QPushButton::clicked, this, [this]() { choice_ = QStringLiteral("terminal"); accept(); });
    connect(run, &QPushButton::clicked, this, [this]() { choice_ = QStringLiteral("run"); accept(); });
    row->addWidget(cancel);
    row->addStretch(1);
    row->addWidget(disp);
    row->addWidget(term);
    row->addWidget(run);
    root->addLayout(row);
}

// ================= TextResultDialog & TextPromptDialog =================

TextResultDialog::TextResultDialog(const QString& title, const QString& text, QWidget* parent) : QDialog(parent) {
    setWindowTitle(title);
    resize(480, 140);
    auto* root = new QVBoxLayout(this);
    auto* lbl = new QLabel(text, this);
    lbl->setObjectName(QStringLiteral("monoValue"));
    lbl->setWordWrap(true);
    lbl->setTextInteractionFlags(Qt::TextSelectableByMouse | Qt::TextSelectableByKeyboard);
    root->addWidget(lbl);
    auto* bb = new QDialogButtonBox(QDialogButtonBox::Close, this);
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::accept);
    root->addWidget(bb);
}

TextPromptDialog::TextPromptDialog(const QString& title, const QString& prompt, const QString& initial_text, QWidget* parent)
    : QDialog(parent) {
    setWindowTitle(title);
    resize(380, 120);
    auto* root = new QVBoxLayout(this);
    root->addWidget(new QLabel(prompt, this));
    edit_ = new QLineEdit(initial_text, this);
    edit_->selectAll();
    root->addWidget(edit_);
    auto* bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel, this);
    bb->button(QDialogButtonBox::Ok)->setProperty("variant", QStringLiteral("primary"));
    connect(bb, &QDialogButtonBox::accepted, this, [this]() {
        if (!edit_->text().trimmed().isEmpty()) accept();
    });
    connect(bb, &QDialogButtonBox::rejected, this, &QDialog::reject);
    root->addWidget(bb);
}

QString TextPromptDialog::value() const { return edit_->text().trimmed(); }

} // namespace sucuri
