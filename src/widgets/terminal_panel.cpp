#include "widgets/terminal_panel.hpp"

#include <QApplication>
#include <QClipboard>
#include <QFontMetrics>
#include <QKeyEvent>
#include <QMenu>
#include <QMouseEvent>
#include <QPainter>
#include <QResizeEvent>
#include <QWheelEvent>
#include <algorithm>

namespace sucuri {

namespace {
// Verbatim PySide6 terminal_appearance palettes (_BASIC_FG/_BASIC_FG_BRIGHT):
// normal[0-7] then bright[8-15]; _BASIC_BG aliases the same lists.
const QColor kAnsiNormal[8] = {
    QColor("#000000"), QColor("#cc0000"), QColor("#00cc00"), QColor("#cccc00"),
    QColor("#0000cc"), QColor("#cc00cc"), QColor("#00cccc"), QColor("#cccccc"),
};
const QColor kAnsiBright[8] = {
    QColor("#666666"), QColor("#ff0000"), QColor("#00ff00"), QColor("#ffff00"),
    QColor("#0000ff"), QColor("#ff00ff"), QColor("#00ffff"), QColor("#ffffff"),
};
const QColor kAnsi16[16] = {
    QColor("#000000"), QColor("#cc0000"), QColor("#00cc00"), QColor("#cccc00"),
    QColor("#0000cc"), QColor("#cc00cc"), QColor("#00cccc"), QColor("#cccccc"),
    QColor("#666666"), QColor("#ff0000"), QColor("#00ff00"), QColor("#ffff00"),
    QColor("#0000ff"), QColor("#ff00ff"), QColor("#00ffff"), QColor("#ffffff"),
};
} // namespace

TerminalPanel::TerminalPanel(QWidget* parent) : QWidget(parent) {
    setFocusPolicy(Qt::StrongFocus);
    setAttribute(Qt::WA_OpaquePaintEvent, true);
    setContextMenuPolicy(Qt::CustomContextMenu);
    connect(this, &QWidget::customContextMenuRequested, this, [this](const QPoint& pos) {
        QMenu m(this);
        m.addAction(QStringLiteral("Paste"), this, [this]() {
            const QByteArray clip = QApplication::clipboard()->text().toUtf8();
            if (!clip.isEmpty()) emit input_submitted(clip);
        });
        m.addAction(QStringLiteral("Clear"), this, [this]() {
            emit input_submitted(QByteArray("\x1b[2J\x1b[H"));
        });
        m.exec(mapToGlobal(pos));
    });

    font_ = QFont(QStringLiteral("JetBrains Mono"));
    font_.setPixelSize(13);
    font_.setStyleHint(QFont::Monospace);
    const QFontMetrics fm(font_);
    char_w_ = std::max(6, fm.horizontalAdvance(QLatin1Char('M')));
    char_h_ = std::max(12, fm.lineSpacing());
    reset_grid(80, 24);
}

void TerminalPanel::reset_grid(int c, int r) {
    cols_ = std::max(10, c);
    rows_ = std::max(4, r);
    grid_.assign(static_cast<size_t>(rows_), std::vector<Cell>(static_cast<size_t>(cols_)));
    cx_ = std::clamp(cx_, 0, cols_ - 1);
    cy_ = std::clamp(cy_, 0, rows_ - 1);
    pending_wrap_ = false;
}

void TerminalPanel::apply_appearance(const QString& mono_font_family, int font_size, const ThemeTokens& tokens) {
    font_ = QFont(safe_font_family(mono_font_family));
    // Glyph fallback for box-drawing/arrows/symbols missing in JetBrains Mono.
    font_.setFamilies({font_.family(), QStringLiteral("Noto Sans Symbols 2"), QStringLiteral("Noto Sans Symbols"),
                       QStringLiteral("DejaVu Sans"), QStringLiteral("Noto Color Emoji")});
    font_.setPixelSize(std::clamp(font_size, 11, 22));
    font_.setStyleHint(QFont::Monospace);
    const QFontMetrics fm(font_);
    char_w_ = std::max(6, fm.horizontalAdvance(QLatin1Char('M')));
    char_h_ = std::max(12, fm.lineSpacing());
    bg_color_ = QColor(tokens.bg_base);
    fg_color_ = QColor(tokens.text_primary);
    cursor_color_ = QColor(tokens.accent);
    recompute_grid_size();
    update();
}

void TerminalPanel::recompute_grid_size() {
    const int nc = std::max(20, (width() - 12) / char_w_);
    const int nr = std::max(4, (height() - 8) / char_h_);
    if (nc == cols_ && nr == rows_) return;

    std::vector<std::vector<Cell>> next(static_cast<size_t>(nr), std::vector<Cell>(static_cast<size_t>(nc)));
    const int copy_r = std::min(rows_, nr);
    const int copy_c = std::min(cols_, nc);
    for (int r = 0; r < copy_r; ++r) {
        for (int c = 0; c < copy_c; ++c) next[static_cast<size_t>(r)][static_cast<size_t>(c)] = grid_[static_cast<size_t>(r)][static_cast<size_t>(c)];
    }
    grid_ = std::move(next);
    cols_ = nc;
    rows_ = nr;
    cx_ = std::clamp(cx_, 0, cols_ - 1);
    cy_ = std::clamp(cy_, 0, rows_ - 1);
    emit size_changed(cols_, rows_);
}

QColor TerminalPanel::ansi_256_color(int idx) const {
    if (idx < 0) return {};
    if (idx < 16) return kAnsi16[idx];
    if (idx < 232) {
        const int n = idx - 16;
        static constexpr int kSteps[6] = {0, 95, 135, 175, 215, 255};
        return QColor(kSteps[(n / 36) % 6], kSteps[(n / 6) % 6], kSteps[n % 6]);
    }
    const int g = std::clamp(8 + (idx - 232) * 10, 0, 255);
    return QColor(g, g, g);
}

void TerminalPanel::scroll_up_line() {
    if (!alt_screen_ && !grid_.empty()) {
        scrollback_.push_back(grid_.front());
        if (scrollback_.size() > kMaxScrollback) scrollback_.pop_front();
    }
    for (int r = 1; r < rows_; ++r) grid_[static_cast<size_t>(r - 1)] = std::move(grid_[static_cast<size_t>(r)]);
    grid_[static_cast<size_t>(rows_ - 1)].assign(static_cast<size_t>(cols_), Cell{});
}

namespace {
// Combining marks (Unicode Mn/Me ranges + VS/ZWJ) must append to the previous
// cell, never occupy their own: "Rose"+U+0301 (NFD Rosé) otherwise paints the
// acute in the next cell, detached from the base letter.
bool is_combining_mark(char32_t cp) {
    return (cp >= 0x0300 && cp <= 0x036F) || (cp >= 0x0483 && cp <= 0x0489) ||
           (cp >= 0x0591 && cp <= 0x05BD) || cp == 0x05BF || (cp >= 0x05C1 && cp <= 0x05C2) ||
           (cp >= 0x05C4 && cp <= 0x05C7) || (cp >= 0x0610 && cp <= 0x061A) ||
           (cp >= 0x064B && cp <= 0x065F) || cp == 0x0670 || (cp >= 0x06D6 && cp <= 0x06DC) ||
           cp == 0x0E31 || (cp >= 0x0E34 && cp <= 0x0E3A) || (cp >= 0x0E47 && cp <= 0x0E4E) ||
           (cp >= 0x1AB0 && cp <= 0x1AFF) || (cp >= 0x1DC0 && cp <= 0x1DFF) ||
           (cp >= 0x20D0 && cp <= 0x20FF) || (cp >= 0xFE00 && cp <= 0xFE0F) ||
           (cp >= 0xFE20 && cp <= 0xFE2F) || cp == 0x200C || cp == 0x200D;
}
} // namespace

void TerminalPanel::put_codepoint(char32_t cp) {
    if (is_combining_mark(cp)) {
        const int px = pending_wrap_ ? cols_ - 1 : cx_ - 1;
        if (px >= 0 && cy_ >= 0 && cy_ < rows_) {
            grid_[static_cast<size_t>(cy_)][static_cast<size_t>(px)].ch += QString::fromUcs4(&cp, 1);
            return;
        }
        // No base cell yet (line start): fall through and occupy one cell.
    }
    if (pending_wrap_) {
        pending_wrap_ = false;
        cx_ = 0;
        if (cy_ + 1 < rows_) ++cy_;
        else scroll_up_line();
    }
    Cell c = current_attr_;
    // Full codepoint (astral emoji etc. become a surrogate pair, not '?').
    c.ch = QString::fromUcs4(&cp, 1);
    grid_[static_cast<size_t>(cy_)][static_cast<size_t>(cx_)] = c;
    if (cx_ + 1 >= cols_) pending_wrap_ = true;
    else ++cx_;
}

void TerminalPanel::handle_sgr(const QStringList& parts) {
    if (parts.isEmpty() || (parts.size() == 1 && parts[0].isEmpty())) {
        current_attr_ = Cell{};
        return;
    }
    for (int i = 0; i < parts.size(); ++i) {
        const int code = parts[i].toInt();
        if (code == 0) current_attr_ = Cell{};
        else if (code == 1) current_attr_.bold = true;
        else if (code == 3) current_attr_.italic = true;
        else if (code == 4) current_attr_.underline = true;
        else if (code == 7) current_attr_.inverse = true;
        else if (code == 22) current_attr_.bold = false;
        else if (code == 23) current_attr_.italic = false;
        else if (code == 24) current_attr_.underline = false;
        else if (code == 27) current_attr_.inverse = false;
        else if (code >= 30 && code <= 37) { current_attr_.fg_idx = code - 30; current_attr_.fg = kAnsiNormal[code - 30]; }
        else if (code == 39) { current_attr_.fg_idx = -1; current_attr_.fg = QColor(); }
        else if (code >= 40 && code <= 47) current_attr_.bg = kAnsi16[code - 40];
        else if (code == 49) current_attr_.bg = QColor();
        else if (code >= 90 && code <= 97) { current_attr_.fg_idx = 8 + (code - 90); current_attr_.fg = kAnsiBright[code - 90]; }
        else if (code >= 100 && code <= 107) current_attr_.bg = kAnsi16[8 + (code - 100)];
        else if ((code == 38 || code == 48) && i + 2 < parts.size()) {
            const int mode = parts[i + 1].toInt();
            QColor col;
            if (mode == 5) {
                const int n = parts[i + 2].toInt();
                col = ansi_256_color(n);
                if (code == 38) current_attr_.fg_idx = (n >= 0 && n < 16) ? n : -1;
                i += 2;
            } else if (mode == 2 && i + 4 < parts.size()) {
                col = QColor(
                    std::clamp(parts[i + 2].toInt(), 0, 255),
                    std::clamp(parts[i + 3].toInt(), 0, 255),
                    std::clamp(parts[i + 4].toInt(), 0, 255)
                );
                i += 4;
            }
            if (col.isValid()) {
                if (code == 38) {
                    current_attr_.fg = col;
                    if (mode == 2) current_attr_.fg_idx = -1;
                } else current_attr_.bg = col;
            }
        }
    }
}

void TerminalPanel::handle_csi(const QString& params, char cmd) {
    const bool priv = params.startsWith(QLatin1Char('?'));
    const QString clean = priv ? params.mid(1) : params;
    const QStringList parts = clean.split(QLatin1Char(';'));
    auto p1 = [&](int idx, int def) {
        if (idx >= parts.size() || parts[idx].isEmpty()) return def;
        const int v = parts[idx].toInt();
        return v == 0 ? def : v;
    };

    if (priv) {
        const int mode = clean.toInt();
        if ((mode == 1049 || mode == 47) && cmd == 'h' && !alt_screen_) {
            saved_grid_ = grid_;
            grid_.assign(static_cast<size_t>(rows_), std::vector<Cell>(static_cast<size_t>(cols_)));
            alt_screen_ = true;
            cx_ = cy_ = 0;
        } else if ((mode == 1049 || mode == 47) && cmd == 'l' && alt_screen_) {
            if (!saved_grid_.empty()) grid_ = std::move(saved_grid_);
            alt_screen_ = false;
        }
        return;
    }

    pending_wrap_ = false;
    switch (cmd) {
        case 'A': cy_ = std::max(0, cy_ - p1(0, 1)); break;
        case 'B': cy_ = std::min(rows_ - 1, cy_ + p1(0, 1)); break;
        case 'C': cx_ = std::min(cols_ - 1, cx_ + p1(0, 1)); break;
        case 'D': cx_ = std::max(0, cx_ - p1(0, 1)); break;
        case 'G': cx_ = std::clamp(p1(0, 1) - 1, 0, cols_ - 1); break;
        case 'd': cy_ = std::clamp(p1(0, 1) - 1, 0, rows_ - 1); break;
        case 'H': case 'f':
            cy_ = std::clamp(p1(0, 1) - 1, 0, rows_ - 1);
            cx_ = std::clamp(p1(1, 1) - 1, 0, cols_ - 1);
            break;
        case 'J': {
            const int n = parts.isEmpty() ? 0 : parts[0].toInt();
            if (n == 2 || n == 3) {
                grid_.assign(static_cast<size_t>(rows_), std::vector<Cell>(static_cast<size_t>(cols_)));
            } else if (n == 0) {
                for (int c = cx_; c < cols_; ++c) grid_[static_cast<size_t>(cy_)][static_cast<size_t>(c)] = Cell{};
                for (int r = cy_ + 1; r < rows_; ++r) grid_[static_cast<size_t>(r)].assign(static_cast<size_t>(cols_), Cell{});
            } else if (n == 1) {
                for (int r = 0; r < cy_; ++r) grid_[static_cast<size_t>(r)].assign(static_cast<size_t>(cols_), Cell{});
                for (int c = 0; c <= cx_; ++c) grid_[static_cast<size_t>(cy_)][static_cast<size_t>(c)] = Cell{};
            }
            break;
        }
        case 'K': {
            const int n = parts.isEmpty() ? 0 : parts[0].toInt();
            if (n == 0) {
                for (int c = cx_; c < cols_; ++c) grid_[static_cast<size_t>(cy_)][static_cast<size_t>(c)] = Cell{};
            } else if (n == 1) {
                for (int c = 0; c <= cx_; ++c) grid_[static_cast<size_t>(cy_)][static_cast<size_t>(c)] = Cell{};
            } else if (n == 2) {
                grid_[static_cast<size_t>(cy_)].assign(static_cast<size_t>(cols_), Cell{});
            }
            break;
        }
        case 'm':
            handle_sgr(parts);
            break;
        default:
            break;
    }
}

void TerminalPanel::feed_output(const QByteArray& data) {
    if (data.isEmpty()) return;
    scroll_offset_ = 0;
    utf8_pending_.append(data);

    // Decode complete UTF-8 sequences cleanly across chunk boundaries
    int valid_end = utf8_pending_.size();
    while (valid_end > 0) {
        const unsigned char b = static_cast<unsigned char>(utf8_pending_[valid_end - 1]);
        if ((b & 0x80) == 0) break;
        int seq_start = valid_end - 1;
        while (seq_start > 0 && (static_cast<unsigned char>(utf8_pending_[seq_start]) & 0xC0) == 0x80) --seq_start;
        const unsigned char lead = static_cast<unsigned char>(utf8_pending_[seq_start]);
        int expected = 1;
        if ((lead & 0xE0) == 0xC0) expected = 2;
        else if ((lead & 0xF0) == 0xE0) expected = 3;
        else if ((lead & 0xF8) == 0xF0) expected = 4;
        if (valid_end - seq_start < expected) valid_end = seq_start;
        break;
    }

    const QString text = QString::fromUtf8(utf8_pending_.constData(), valid_end);
    utf8_pending_.remove(0, valid_end);

    const auto ucs4 = text.toUcs4();
    for (char32_t cp : ucs4) {
        switch (state_) {
            case State::Ground:
                if (cp == 0x1B) { state_ = State::Esc; }
                else if (cp == '\r') { cx_ = 0; pending_wrap_ = false; }
                else if (cp == '\n') {
                    pending_wrap_ = false;
                    if (cy_ + 1 < rows_) ++cy_;
                    else scroll_up_line();
                } else if (cp == '\b') {
                    pending_wrap_ = false;
                    cx_ = std::max(0, cx_ - 1);
                } else if (cp == '\t') {
                    pending_wrap_ = false;
                    cx_ = std::min(cols_ - 1, ((cx_ / 8) + 1) * 8);
                } else if (cp >= 0x20 && cp != 0x7F) {
                    put_codepoint(cp);
                }
                break;
            case State::Esc:
                if (cp == '[') { csi_buf_.clear(); state_ = State::Csi; }
                else if (cp == ']') { state_ = State::Osc; }
                else if (cp == '(' || cp == ')' || cp == '#') { state_ = State::EscCharset; }
                else { state_ = State::Ground; }
                break;
            case State::EscCharset:
                state_ = State::Ground;
                break;
            case State::Csi:
                if (cp >= 0x40 && cp <= 0x7E) {
                    handle_csi(csi_buf_, static_cast<char>(cp));
                    state_ = State::Ground;
                } else if (csi_buf_.size() < 64) {
                    csi_buf_.append(QChar(static_cast<char16_t>(cp)));
                }
                break;
            case State::Osc:
                if (cp == 0x07) state_ = State::Ground;
                else if (cp == 0x1B) state_ = State::OscEsc;
                break;
            case State::OscEsc:
                state_ = State::Ground;
                break;
        }
    }
    update();
}

void TerminalPanel::mark_exited(int exit_code) {
    feed_output(QStringLiteral("\r\n[process exited with code %1]\r\n").arg(exit_code).toUtf8());
}

void TerminalPanel::paintEvent(QPaintEvent*) {
    QPainter p(this);
    p.fillRect(rect(), bg_color_);
    p.setFont(font_);
    const int ascent = QFontMetrics(font_).ascent();
    const int ox = 6, oy = 4;

    const int sb_sz = static_cast<int>(scrollback_.size());
    const int clamped_off = std::clamp(scroll_offset_, 0, sb_sz);

    for (int r = 0; r < rows_; ++r) {
        const int virt = sb_sz - clamped_off + r;
        const std::vector<Cell>* row_ptr = nullptr;
        if (virt < sb_sz) row_ptr = &scrollback_[static_cast<size_t>(virt)];
        else if (virt - sb_sz < rows_) row_ptr = &grid_[static_cast<size_t>(virt - sb_sz)];
        if (!row_ptr) continue;

        const int y = oy + r * char_h_;
        const int nc = std::min(cols_, static_cast<int>(row_ptr->size()));
        for (int c = 0; c < nc; ++c) {
            const Cell& cell = (*row_ptr)[static_cast<size_t>(c)];
            QColor fg = cell.fg.isValid() ? cell.fg : fg_color_;
            // PySide rule: bold + indexed fg 0-7 paints with the bright palette.
            if (cell.fg_idx >= 0 && cell.fg_idx < 8 && cell.bold) fg = kAnsiBright[cell.fg_idx];
            else if (cell.fg_idx >= 8 && cell.fg_idx < 16) fg = kAnsiBright[cell.fg_idx - 8];
            QColor bg = cell.bg.isValid() ? cell.bg : bg_color_;
            if (cell.inverse) std::swap(fg, bg);
            const int x = ox + c * char_w_;
            if (bg != bg_color_) p.fillRect(x, y, char_w_, char_h_, bg);
            if (cell.ch != QStringLiteral(" ")) {
                if (cell.bold || cell.italic || cell.underline) {
                    QFont f = font_;
                    f.setBold(cell.bold);
                    f.setItalic(cell.italic);
                    f.setUnderline(cell.underline);
                    p.setFont(f);
                    p.setPen(fg);
                    p.drawText(x, y + ascent, cell.ch);
                    p.setFont(font_);
                } else {
                    p.setPen(fg);
                    p.drawText(x, y + ascent, cell.ch);
                }
            }
        }
    }

    // Cursor block/bar when not scrolled back
    if (clamped_off == 0) {
        const int cur_x = ox + cx_ * char_w_;
        const int cur_y = oy + cy_ * char_h_;
        p.fillRect(cur_x, cur_y, 2, char_h_, cursor_color_);
    }
}

void TerminalPanel::resizeEvent(QResizeEvent* event) {
    QWidget::resizeEvent(event);
    recompute_grid_size();
}

void TerminalPanel::wheelEvent(QWheelEvent* event) {
    const int delta = event->angleDelta().y() > 0 ? 3 : -3;
    scroll_offset_ = std::clamp(scroll_offset_ + delta, 0, static_cast<int>(scrollback_.size()));
    update();
    event->accept();
}

void TerminalPanel::mousePressEvent(QMouseEvent* event) {
    setFocus();
    QWidget::mousePressEvent(event);
}

void TerminalPanel::keyPressEvent(QKeyEvent* event) {
    const int k = event->key();
    const Qt::KeyboardModifiers m = event->modifiers();

    // Paste with Ctrl+Shift+V or Ctrl+V
    if ((m & Qt::ControlModifier) && k == Qt::Key_V) {
        const QByteArray clip = QApplication::clipboard()->text().toUtf8();
        if (!clip.isEmpty()) emit input_submitted(clip);
        event->accept();
        return;
    }

    // Fixed Ctrl+A..Z handling (fixes PySide6 bug where ord(c)<0x20 was dropped!)
    if ((m & Qt::ControlModifier) && !(m & Qt::ShiftModifier) && k >= Qt::Key_A && k <= Qt::Key_Z) {
        const char ctrl_byte = static_cast<char>(k - Qt::Key_A + 1);
        emit input_submitted(QByteArray(1, ctrl_byte));
        event->accept();
        return;
    }

    QByteArray seq;
    switch (k) {
        case Qt::Key_Return: case Qt::Key_Enter: seq = "\r"; break;
        case Qt::Key_Backspace: seq = "\x7f"; break;
        case Qt::Key_Tab: seq = "\t"; break;
        case Qt::Key_Backtab: seq = "\x1b[Z"; break;
        case Qt::Key_Escape: seq = "\x1b"; break;
        case Qt::Key_Up: seq = "\x1b[A"; break;
        case Qt::Key_Down: seq = "\x1b[B"; break;
        case Qt::Key_Right: seq = "\x1b[C"; break;
        case Qt::Key_Left: seq = "\x1b[D"; break;
        case Qt::Key_Home: seq = "\x1b[H"; break;
        case Qt::Key_End: seq = "\x1b[F"; break;
        case Qt::Key_PageUp: seq = "\x1b[5~"; break;
        case Qt::Key_PageDown: seq = "\x1b[6~"; break;
        case Qt::Key_Delete: seq = "\x1b[3~"; break;
        case Qt::Key_Insert: seq = "\x1b[2~"; break;
        case Qt::Key_F1: seq = "\x1bOP"; break;
        case Qt::Key_F2: seq = "\x1bOQ"; break;
        case Qt::Key_F3: seq = "\x1bOR"; break;
        case Qt::Key_F4: seq = "\x1bOS"; break;
        case Qt::Key_F5: seq = "\x1b[15~"; break;
        case Qt::Key_F6: seq = "\x1b[17~"; break;
        case Qt::Key_F7: seq = "\x1b[18~"; break;
        case Qt::Key_F8: seq = "\x1b[19~"; break;
        case Qt::Key_F9: seq = "\x1b[20~"; break;
        case Qt::Key_F10: seq = "\x1b[21~"; break;
        case Qt::Key_F11: seq = "\x1b[23~"; break;
        case Qt::Key_F12: seq = "\x1b[24~"; break;
        default:
            if (!event->text().isEmpty()) {
                if (m & Qt::AltModifier) seq.append('\x1b');
                seq.append(event->text().toUtf8());
            }
            break;
    }

    if (!seq.isEmpty()) {
        scroll_offset_ = 0;
        emit input_submitted(seq);
        event->accept();
        return;
    }
    QWidget::keyPressEvent(event);
}

} // namespace sucuri
