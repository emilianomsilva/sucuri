#include "widgets/preview_panel.hpp"

#include <QBuffer>
#include <QCheckBox>
#include <QDir>
#include <QFileInfo>
#include <QHBoxLayout>
#include <QImage>
#include <QImageReader>
#include <QLabel>
#include <QMouseEvent>
#include <QPushButton>
#include <QRegularExpression>
#include <QStackedWidget>
#include <QTextBrowser>
#include <QTextCharFormat>
#include <QTextCursor>
#include <QTextDocument>
#include <QUrl>
#include <QVBoxLayout>
#include <algorithm>

namespace sucuri {

// SEC-09 Guarded QTextBrowser: never opens links; blocks all remote/escape resources
class GuardedPreviewBrowser : public QTextBrowser {
public:
    explicit GuardedPreviewBrowser(QWidget* parent = nullptr) : QTextBrowser(parent) {
        setOpenLinks(false);
        setOpenExternalLinks(false);
        setReadOnly(true);
    }

    void set_allowed_dir(const QString& dir_path) {
        allowed_dir_ = dir_path.isEmpty() ? QString() : QFileInfo(dir_path).canonicalFilePath();
    }

    QVariant loadResource(int type, const QUrl& url) override {
        if (!allowed_dir_.isEmpty() && url.isLocalFile()) {
            const QString host = url.host();
            if (host.isEmpty() || host == QStringLiteral("localhost")) {
                const QString canon = QFileInfo(url.toLocalFile()).canonicalFilePath();
                if (!canon.isEmpty() && (canon == allowed_dir_ || canon.startsWith(allowed_dir_ + QLatin1Char('/')))) {
                    return QTextBrowser::loadResource(type, url);
                }
            }
        }
        // Return empty QImage/QByteArray (never invalid QVariant, which falls back to Qt loader!)
        if (type == QTextDocument::ImageResource) return QImage();
        return QByteArray();
    }

private:
    QString allowed_dir_;
};

class FitImageLabel : public QLabel {
public:
    explicit FitImageLabel(QWidget* parent = nullptr) : QLabel(parent) {
        setAlignment(Qt::AlignCenter);
        setWordWrap(true);
        setSizePolicy(QSizePolicy::Ignored, QSizePolicy::Ignored);
    }
    QSize sizeHint() const override { return QSize(160, 90); }
    QSize minimumSizeHint() const override { return QSize(0, 0); }

    void set_source_pixmap(const QPixmap& pix) {
        source_ = pix;
        update_scaled();
    }
    void clear_source() {
        source_ = QPixmap();
        setPixmap(QPixmap());
    }

protected:
    void resizeEvent(QResizeEvent* e) override {
        QLabel::resizeEvent(e);
        update_scaled();
    }

private:
    void update_scaled() {
        if (source_.isNull() || width() <= 4 || height() <= 4) return;
        setPixmap(source_.scaled(size(), Qt::KeepAspectRatio, Qt::SmoothTransformation));
    }
    QPixmap source_;
};

// ================= PreviewResizeHandle =================

PreviewResizeHandle::PreviewResizeHandle(QWidget* parent) : QWidget(parent) {
    setObjectName(QStringLiteral("previewResizeHandle"));
    setAttribute(Qt::WA_StyledBackground, true);
    setFixedWidth(5);
    setSizePolicy(QSizePolicy::Fixed, QSizePolicy::Expanding);
    setCursor(Qt::SplitHCursor);
    setToolTip(QStringLiteral("Drag to resize preview"));
}

void PreviewResizeHandle::mousePressEvent(QMouseEvent* e) {
    if (e->button() == Qt::LeftButton) {
        dragging_ = true;
        last_x_ = e->globalPosition().toPoint().x();
        e->accept();
    }
}

void PreviewResizeHandle::mouseMoveEvent(QMouseEvent* e) {
    if (dragging_) {
        const int x = e->globalPosition().toPoint().x();
        const int dx = x - last_x_;
        last_x_ = x;
        if (on_drag_delta && dx != 0) on_drag_delta(dx);
        e->accept();
    }
}

void PreviewResizeHandle::mouseReleaseEvent(QMouseEvent* e) {
    if (dragging_) {
        dragging_ = false;
        e->accept();
    }
}

// ================= PreviewPanel =================

PreviewPanel::PreviewPanel(Translator* translator, QWidget* parent)
    : QWidget(parent), tr_(translator) {
    setMinimumWidth(120);
    setFixedWidth(280);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(6, 6, 6, 6);
    root->setSpacing(6);

    status_label_ = new QLabel(QStringLiteral("No file selected"), this);
    status_label_->setObjectName(QStringLiteral("previewStatus"));
    status_label_->setWordWrap(true);
    root->addWidget(status_label_);

    stack_ = new QStackedWidget(this);

    // 0: Image / Empty
    image_label_ = new FitImageLabel(stack_);
    image_label_->setObjectName(QStringLiteral("previewImage"));
    stack_->addWidget(image_label_);

    // 1: PDF
    pdf_page_widget_ = new QWidget(stack_);
    auto* pdf_lay = new QVBoxLayout(pdf_page_widget_);
    pdf_lay->setContentsMargins(0, 0, 0, 0);
    pdf_lay->setSpacing(4);
    auto* pdf_bar = new QHBoxLayout();
    pdf_prev_btn_ = new QPushButton(QStringLiteral("◀"), pdf_page_widget_);
    pdf_next_btn_ = new QPushButton(QStringLiteral("▶"), pdf_page_widget_);
    pdf_page_lbl_ = new QLabel(QStringLiteral("Page 0 / 0"), pdf_page_widget_);
    pdf_text_check_ = new QCheckBox(QStringLiteral("Text"), pdf_page_widget_);
    pdf_bar->addWidget(pdf_prev_btn_);
    pdf_bar->addWidget(pdf_page_lbl_);
    pdf_bar->addWidget(pdf_next_btn_);
    pdf_bar->addStretch(1);
    pdf_bar->addWidget(pdf_text_check_);
    pdf_image_label_ = new FitImageLabel(pdf_page_widget_);
    pdf_text_browser_ = new GuardedPreviewBrowser(pdf_page_widget_);
    pdf_text_browser_->hide();
    pdf_lay->addLayout(pdf_bar);
    pdf_lay->addWidget(pdf_image_label_, 1);
    pdf_lay->addWidget(pdf_text_browser_, 1);
    connect(pdf_prev_btn_, &QPushButton::clicked, this, [this]() {
        if (pdf_page_ > 0) emit pdf_page_requested(current_path_, pdf_page_ - 1, pdf_zoom_);
    });
    connect(pdf_next_btn_, &QPushButton::clicked, this, [this]() {
        if (pdf_page_ + 1 < pdf_page_count_) emit pdf_page_requested(current_path_, pdf_page_ + 1, pdf_zoom_);
    });
    connect(pdf_text_check_, &QCheckBox::toggled, this, [this](bool show_text) {
        pdf_image_label_->setVisible(!show_text);
        pdf_text_browser_->setVisible(show_text);
    });
    stack_->addWidget(pdf_page_widget_);

    // 2: Text / Code
    text_browser_ = new GuardedPreviewBrowser(stack_);
    text_browser_->setObjectName(QStringLiteral("previewText"));
    stack_->addWidget(text_browser_);

    // 3: Markdown
    md_browser_ = new GuardedPreviewBrowser(stack_);
    md_browser_->setObjectName(QStringLiteral("previewMarkdown"));
    stack_->addWidget(md_browser_);

    // 4: Metadata / Video poster / Other
    meta_widget_ = new QWidget(stack_);
    auto* mlay = new QVBoxLayout(meta_widget_);
    mlay->setContentsMargins(0, 0, 0, 0);
    mlay->setSpacing(8);
    meta_poster_ = new FitImageLabel(meta_widget_);
    meta_poster_->setMaximumHeight(180);
    meta_poster_->hide();
    meta_label_ = new QLabel(meta_widget_);
    meta_label_->setWordWrap(true);
    meta_label_->setTextInteractionFlags(Qt::TextSelectableByMouse);
    open_ext_btn_ = new QPushButton(QStringLiteral("Open externally"), meta_widget_);
    connect(open_ext_btn_, &QPushButton::clicked, this, [this]() {
        if (!current_path_.isEmpty()) emit open_external_requested(current_path_);
    });
    mlay->addWidget(meta_poster_);
    mlay->addWidget(meta_label_);
    mlay->addWidget(open_ext_btn_);
    mlay->addStretch(1);
    stack_->addWidget(meta_widget_);

    root->addWidget(stack_, 1);
}

void PreviewPanel::set_theme_tokens(const ThemeTokens& tokens) {
    tokens_ = tokens;
}

void PreviewPanel::clear_preview() {
    current_path_.clear();
    text_browser_->set_allowed_dir({});
    md_browser_->set_allowed_dir({});
    pdf_text_browser_->set_allowed_dir({});
    text_browser_->clear();
    md_browser_->clear();
    pdf_text_browser_->clear();
    image_label_->clear_source();
    image_label_->setText(QString());
    status_label_->setText(tr_ ? tr_->t("preview.empty", QStringLiteral("No file selected")) : QStringLiteral("No file selected"));
    stack_->setCurrentWidget(image_label_);
}

void PreviewPanel::set_loading(const QString& path) {
    current_path_ = path;
    status_label_->setText(QFileInfo(path).fileName() + QStringLiteral(" — Loading…"));
}

// SEC-10 decompression-bomb gate (<= 20000px per side, <= 40 MP)
QPixmap PreviewPanel::decode_safe_pixmap(const QByteArray& bytes, QString* err_out) const {
    if (bytes.isEmpty()) return {};
    QByteArray copy = bytes;
    QBuffer buf(&copy);
    buf.open(QIODevice::ReadOnly);
    QImageReader reader(&buf);
    reader.setDecideFormatFromContent(true);
    const QSize sz = reader.size();
    if (sz.isValid()) {
        if (sz.width() <= 0 || sz.height() <= 0 || sz.width() > 20000 || sz.height() > 20000 ||
            static_cast<int64_t>(sz.width()) * sz.height() > 40000000LL) {
            if (err_out) *err_out = QStringLiteral("Image exceeds safe preview bounds (40 MP limit).");
            return {};
        }
    }
    const QImage img = reader.read();
    if (img.isNull()) {
        if (err_out) *err_out = QStringLiteral("Unable to decode image.");
        return {};
    }
    return QPixmap::fromImage(img);
}

void PreviewPanel::apply_syntax_highlighting(const QString& path, const QString& text, bool truncated) {
    // Theme-responsive syntax palette (high contrast on both dark and light themes!)
    QTextCharFormat fmt_plain, fmt_kw, fmt_str, fmt_cmt, fmt_num;
    fmt_plain.setForeground(QColor(tokens_.text_primary));
    fmt_kw.setForeground(QColor(tokens_.accent));
    fmt_kw.setFontWeight(QFont::Bold);
    fmt_str.setForeground(QColor(tokens_.success));
    fmt_cmt.setForeground(QColor(tokens_.text_muted));
    fmt_cmt.setFontItalic(true);
    fmt_num.setForeground(QColor(tokens_.warning));

    const QString ext = QFileInfo(path).suffix().toLower();
    const bool hash_cmt = (ext == QStringLiteral("py") || ext == QStringLiteral("sh") || ext == QStringLiteral("bash") ||
                           ext == QStringLiteral("yaml") || ext == QStringLiteral("yml") || ext == QStringLiteral("toml"));
    const bool dash_cmt = (ext == QStringLiteral("sql") || ext == QStringLiteral("lua"));

    static const QRegularExpression kKwRe(QStringLiteral(
        "\\b(fn|def|class|struct|enum|impl|trait|pub|const|let|var|auto|int|void|bool|char|double|float|"
        "if|else|elif|for|while|loop|match|switch|case|break|continue|return|import|from|as|use|mod|namespace|"
        "public|private|protected|virtual|override|explicit|static|inline|template|typename|true|false|null|nullptr|None|async|await|try|except|catch|throw|new|delete)\\b"
    ));
    static const QRegularExpression kStrRe(QStringLiteral("(\"([^\"\\\\]|\\\\.)*\"|'([^'\\\\]|\\\\.)*')"));
    static const QRegularExpression kNumRe(QStringLiteral("\\b(0x[0-9a-fA-F]+|[0-9]+(\\.[0-9]+)?)\\b"));

    text_browser_->clear();
    QTextCursor cur = text_browser_->textCursor();
    const QStringList lines = text.split(QLatin1Char('\n'));
    const int limit = std::min<int>(static_cast<int>(lines.size()), 2000);
    bool in_block_cmt = false;

    for (int i = 0; i < limit; ++i) {
        const QString& line = lines[i];
        const int line_start = cur.position();
        cur.insertText(line, fmt_plain);
        if (i + 1 < limit) cur.insertText(QStringLiteral("\n"), fmt_plain);

        auto paint_range = [&](int offset, int len, const QTextCharFormat& f) {
            if (len <= 0) return;
            QTextCursor c(text_browser_->document());
            c.setPosition(line_start + offset);
            c.setPosition(line_start + offset + len, QTextCursor::KeepAnchor);
            c.setCharFormat(f);
        };

        if (in_block_cmt) {
            const int end = line.indexOf(QStringLiteral("*/"));
            if (end < 0) {
                paint_range(0, line.size(), fmt_cmt);
                continue;
            }
            paint_range(0, end + 2, fmt_cmt);
            in_block_cmt = false;
        }

        auto k_it = kKwRe.globalMatch(line);
        while (k_it.hasNext()) { auto m = k_it.next(); paint_range(m.capturedStart(), m.capturedLength(), fmt_kw); }
        auto n_it = kNumRe.globalMatch(line);
        while (n_it.hasNext()) { auto m = n_it.next(); paint_range(m.capturedStart(), m.capturedLength(), fmt_num); }
        auto s_it = kStrRe.globalMatch(line);
        while (s_it.hasNext()) { auto m = s_it.next(); paint_range(m.capturedStart(), m.capturedLength(), fmt_str); }

        const QString cmt_tok = hash_cmt ? QStringLiteral("#") : (dash_cmt ? QStringLiteral("--") : QStringLiteral("//"));
        const int ci = line.indexOf(cmt_tok);
        if (ci >= 0) paint_range(ci, line.size() - ci, fmt_cmt);
        if (!hash_cmt && !dash_cmt) {
            const int bs = line.indexOf(QStringLiteral("/*"));
            if (bs >= 0) {
                const int be = line.indexOf(QStringLiteral("*/"), bs + 2);
                if (be >= 0) paint_range(bs, be - bs + 2, fmt_cmt);
                else { paint_range(bs, line.size() - bs, fmt_cmt); in_block_cmt = true; }
            }
        }
    }
    if (truncated || lines.size() > 2000) {
        cur.insertText(QStringLiteral("\n… (truncated at 2000 lines)"), fmt_cmt);
    }
    text_browser_->moveCursor(QTextCursor::Start);
}

void PreviewPanel::set_text_preview(const QString& path, const QString& title, const QString& text, bool truncated) {
    current_path_ = path;
    text_browser_->set_allowed_dir({});
    status_label_->setText(title.isEmpty() ? QFileInfo(path).fileName() : title);
    apply_syntax_highlighting(path, text, truncated);
    stack_->setCurrentWidget(text_browser_);
}

void PreviewPanel::set_markdown_preview(const QString& path, const QString& title, const QString& markdown) {
    current_path_ = path;
    const QString parent_dir = QFileInfo(path).absolutePath();
    md_browser_->set_allowed_dir(parent_dir);
    md_browser_->document()->setBaseUrl(QUrl::fromLocalFile(parent_dir + QLatin1Char('/')));
    md_browser_->setMarkdown(markdown);
    status_label_->setText(title.isEmpty() ? QFileInfo(path).fileName() : title);
    stack_->setCurrentWidget(md_browser_);
}

void PreviewPanel::set_image_preview(const QString& path, const QString& title, const QByteArray& bytes) {
    current_path_ = path;
    status_label_->setText(title.isEmpty() ? QFileInfo(path).fileName() : title);
    QString err;
    const QPixmap pix = decode_safe_pixmap(bytes, &err);
    if (pix.isNull()) {
        image_label_->clear_source();
        image_label_->setText(err.isEmpty() ? QStringLiteral("Preview unavailable") : err);
    } else {
        image_label_->set_source_pixmap(pix);
    }
    stack_->setCurrentWidget(image_label_);
}

void PreviewPanel::set_pdf_preview(
    const QString& path, const QString& title, int page, int page_count,
    const QByteArray& png_bytes, const QString& extracted_text
) {
    current_path_ = path;
    pdf_page_ = page;
    pdf_page_count_ = page_count;
    status_label_->setText(title.isEmpty() ? QFileInfo(path).fileName() : title);
    pdf_page_lbl_->setText(QStringLiteral("Page %1 / %2").arg(page + 1).arg(std::max(1, page_count)));
    pdf_prev_btn_->setEnabled(page > 0);
    pdf_next_btn_->setEnabled(page + 1 < page_count);
    const QPixmap pix = decode_safe_pixmap(png_bytes, nullptr);
    if (!pix.isNull()) pdf_image_label_->set_source_pixmap(pix);
    if (!extracted_text.isEmpty()) pdf_text_browser_->setPlainText(extracted_text);
    stack_->setCurrentWidget(pdf_page_widget_);
}

void PreviewPanel::set_meta_preview(
    const QString& path, const QString& title, const QString& meta_text, const QByteArray& poster_bytes
) {
    current_path_ = path;
    status_label_->setText(title.isEmpty() ? QFileInfo(path).fileName() : title);
    if (!poster_bytes.isEmpty()) {
        const QPixmap pix = decode_safe_pixmap(poster_bytes, nullptr);
        if (!pix.isNull()) {
            meta_poster_->set_source_pixmap(pix);
            meta_poster_->show();
        } else {
            meta_poster_->hide();
        }
    } else {
        meta_poster_->hide();
    }
    meta_label_->setText(meta_text);
    stack_->setCurrentWidget(meta_widget_);
}

} // namespace sucuri
