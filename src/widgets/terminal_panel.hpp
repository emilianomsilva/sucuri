#pragma once

#include "core/themes.hpp"

#include <QByteArray>
#include <QColor>
#include <QFont>
#include <QString>
#include <QWidget>
#include <deque>
#include <vector>

class QKeyEvent;
class QPaintEvent;
class QResizeEvent;
class QWheelEvent;

namespace sucuri {

// High-performance custom QPainter VT100/xterm terminal emulator (fixes PySide6 QPlainTextEdit
// rebuild churn, Ctrl+A..Z bug, missing scrollback, missing alt-screen, and missing F1-F12!)
class TerminalPanel : public QWidget {
    Q_OBJECT

public:
    explicit TerminalPanel(QWidget* parent = nullptr);

    void feed_output(const QByteArray& data);
    void mark_exited(int exit_code);
    void apply_appearance(const QString& mono_font_family, int font_size, const ThemeTokens& tokens);
    int cols() const { return cols_; }
    int rows() const { return rows_; }

signals:
    void input_submitted(const QByteArray& bytes);
    void size_changed(int cols, int rows);

protected:
    void paintEvent(QPaintEvent* event) override;
    void resizeEvent(QResizeEvent* event) override;
    void keyPressEvent(QKeyEvent* event) override;
    void wheelEvent(QWheelEvent* event) override;
    void mousePressEvent(QMouseEvent* event) override;

private:
    struct Cell {
        QString ch = QStringLiteral(" ");
        QColor fg; // invalid = default fg
        int fg_idx = -1; // indexed ANSI fg (0-15) for PySide bold->bright rule; -1 = direct/default
        QColor bg; // invalid = default bg
        bool bold = false;
        bool italic = false;
        bool underline = false;
        bool inverse = false;
    };

    void reset_grid(int c, int r);
    void put_codepoint(char32_t cp);
    void scroll_up_line();
    void handle_csi(const QString& params, char cmd);
    void handle_sgr(const QStringList& parts);
    void recompute_grid_size();
    QColor ansi_256_color(int idx) const;

    int cols_ = 80;
    int rows_ = 24;
    int cx_ = 0;
    int cy_ = 0;
    bool pending_wrap_ = false;
    bool alt_screen_ = false;
    int scroll_offset_ = 0;

    std::vector<std::vector<Cell>> grid_;
    std::vector<std::vector<Cell>> saved_grid_;
    std::deque<std::vector<Cell>> scrollback_;
    static constexpr size_t kMaxScrollback = 1000;

    Cell current_attr_;
    enum class State { Ground, Esc, EscCharset, Csi, Osc, OscEsc };
    State state_ = State::Ground;
    QString csi_buf_;
    QByteArray utf8_pending_;

    QFont font_;
    int char_w_ = 8;
    int char_h_ = 16;
    QColor bg_color_ = QColor(QStringLiteral("#11111b"));
    QColor fg_color_ = QColor(QStringLiteral("#cdd6f4"));
    QColor cursor_color_ = QColor(QStringLiteral("#89b4fa"));
};

} // namespace sucuri
