#pragma once

#include "core/i18n.hpp"
#include "core/themes.hpp"

#include <QByteArray>
#include <QHash>
#include <QPixmap>
#include <QString>
#include <QWidget>
#include <functional>

class QCheckBox;
class QLabel;
class QPushButton;
class QStackedWidget;
class QTextBrowser;

namespace sucuri {

class GuardedPreviewBrowser;
class FitImageLabel;

class PreviewResizeHandle : public QWidget {
    Q_OBJECT
public:
    explicit PreviewResizeHandle(QWidget* parent = nullptr);
    std::function<void(int)> on_drag_delta;
protected:
    void mousePressEvent(QMouseEvent* e) override;
    void mouseMoveEvent(QMouseEvent* e) override;
    void mouseReleaseEvent(QMouseEvent* e) override;
private:
    bool dragging_ = false;
    int last_x_ = 0;
};

class PreviewPanel : public QWidget {
    Q_OBJECT

public:
    explicit PreviewPanel(Translator* translator, QWidget* parent = nullptr);

    void clear_preview();
    void set_loading(const QString& path);
    void set_text_preview(const QString& path, const QString& title, const QString& text, bool truncated);
    void set_markdown_preview(const QString& path, const QString& title, const QString& markdown);
    void set_image_preview(const QString& path, const QString& title, const QByteArray& bytes);
    void set_pdf_preview(const QString& path, const QString& title, int page, int page_count, const QByteArray& png_bytes, const QString& extracted_text);
    void set_meta_preview(const QString& path, const QString& title, const QString& meta_text, const QByteArray& poster_bytes);
    void set_theme_tokens(const ThemeTokens& tokens);

signals:
    void open_external_requested(const QString& path);
    void pdf_page_requested(const QString& path, int page, double zoom);

private:
    QPixmap decode_safe_pixmap(const QByteArray& bytes, QString* err_out) const;
    void apply_syntax_highlighting(const QString& path, const QString& text, bool truncated);

    Translator* tr_ = nullptr;
    ThemeTokens tokens_;
    QString current_path_;
    int pdf_page_ = 0;
    int pdf_page_count_ = 0;
    double pdf_zoom_ = 1.5;

    QLabel* status_label_ = nullptr;
    QStackedWidget* stack_ = nullptr;

    // 0: Image / Empty
    FitImageLabel* image_label_ = nullptr;
    // 1: PDF
    QWidget* pdf_page_widget_ = nullptr;
    FitImageLabel* pdf_image_label_ = nullptr;
    GuardedPreviewBrowser* pdf_text_browser_ = nullptr;
    QPushButton* pdf_prev_btn_ = nullptr;
    QPushButton* pdf_next_btn_ = nullptr;
    QLabel* pdf_page_lbl_ = nullptr;
    QCheckBox* pdf_text_check_ = nullptr;
    // 2: Text / Code / Office
    GuardedPreviewBrowser* text_browser_ = nullptr;
    // 3: Markdown
    GuardedPreviewBrowser* md_browser_ = nullptr;
    // 4: Metadata / Video poster / Audio / Other
    QWidget* meta_widget_ = nullptr;
    FitImageLabel* meta_poster_ = nullptr;
    QLabel* meta_label_ = nullptr;
    QPushButton* open_ext_btn_ = nullptr;
};

} // namespace sucuri
