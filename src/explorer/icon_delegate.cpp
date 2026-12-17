#include "explorer/icon_delegate.hpp"
#include "core/format.hpp"
#include "core/icon_registry.hpp"
#include "core/themes.hpp"

#include <QFontMetrics>
#include <QPainter>
#include <QPainterPath>
#include <QPalette>
#include <algorithm>
#include <cmath>

namespace sucuri {

IconDelegate::IconDelegate(bool grid_mode, int base_icon_px, QObject* parent)
    : QStyledItemDelegate(parent), grid_mode_(grid_mode), base_icon_px_(base_icon_px) {}

void IconDelegate::set_grid_mode(bool grid_mode) {
    grid_mode_ = grid_mode;
}

void IconDelegate::set_show_inline_size(bool show) {
    show_inline_size_ = show;
}

void IconDelegate::set_scale(double scale) {
    scale_ = std::clamp(scale, 0.6, 2.5);
}

void IconDelegate::set_appearance(const Settings& s) {
    density_ = s.appearance.density;
    icon_pack_ = s.appearance.icon_pack;
    icon_colors_ = s.appearance.icon_colors;
    icon_overrides_ = s.appearance.icon_overrides;
    show_thumbnails_ = s.appearance.show_thumbnails;
    typical_file_icons_ = s.appearance.typical_file_icons;
    size_unit_ = s.files.size_unit;
    date_format_ = s.files.date_format;
    mono_font_ = safe_font_family(s.appearance.mono_font_family);
    grid_captions_ = s.layout.grid_captions;
}

void IconDelegate::set_thumbnail_pixmap(const QString& path, const QPixmap& pix) {
    if (!pix.isNull()) thumb_cache_.insert(path, pix);
}

void IconDelegate::clear_caches() {
    thumb_cache_.clear();
    thumb_requested_.clear();
}

int IconDelegate::scaled_icon_px() const {
    return std::max(8, static_cast<int>(std::round(base_icon_px_ * scale_)));
}

QSize IconDelegate::sizeHint(const QStyleOptionViewItem& option, const QModelIndex&) const {
    const int icon_px = scaled_icon_px();
    const int line_h = option.fontMetrics.height();

    if (grid_mode_) {
        int pad = 12, min_w = 96;
        if (density_ == QStringLiteral("compact")) { pad = 8; min_w = 88; }
        else if (density_ == QStringLiteral("spacious")) { pad = 18; min_w = 108; }
        const int extra_lines = static_cast<int>(grid_captions_.size());
        return QSize(std::max(icon_px + 24, min_w), icon_px + line_h * (2 + extra_lines) + pad + 8);
    }

    int pad = 4;
    if (density_ == QStringLiteral("compact")) pad = 2;
    else if (density_ == QStringLiteral("spacious")) pad = 12;
    return QSize(180, std::max(icon_px + pad + 4, line_h + pad + 4));
}

void IconDelegate::paint_background(QPainter* p, const QStyleOptionViewItem& opt) const {
    const bool selected = (opt.state & QStyle::State_Selected);
    const bool hovered = (opt.state & QStyle::State_MouseOver);
    if (!selected && !hovered) return;

    p->save();
    p->setRenderHint(QPainter::Antialiasing, true);
    const QRectF r = grid_mode_
        ? QRectF(opt.rect).adjusted(3, 3, -3, -3)
        : QRectF(opt.rect).adjusted(2, 1, -2, -1);
    const double rad = grid_mode_ ? 8.0 : 6.0;

    if (selected) {
        p->setBrush(opt.palette.color(QPalette::Highlight));
        QColor border = opt.palette.color(QPalette::Link);
        border.setAlpha(160);
        p->setPen(QPen(border, 1.0));
        p->drawRoundedRect(r, rad, rad);
    } else if (hovered) {
        QColor fill = opt.palette.color(QPalette::AlternateBase);
        fill.setAlpha(180);
        p->setBrush(fill);
        p->setPen(Qt::NoPen);
        p->drawRoundedRect(r, rad, rad);
    }
    p->restore();
}

QPixmap IconDelegate::resolve_icon(const FileEntry& entry, int icon_px, bool* is_thumb) const {
    *is_thumb = false;
    // 1. Per-path override
    const QString ov = icon_overrides_.value(entry.path);
    if (!ov.isEmpty()) {
        return IconRegistry::entry_pixmap(entry.name, entry.is_dir, icon_px, icon_pack_, icon_colors_, ov, typical_file_icons_);
    }
    // 2. Async thumbnail for thumb-eligible kinds
    if (!entry.is_dir && show_thumbnails_) {
        const QString kind = IconRegistry::kind_for_name(entry.name, false);
        if (kind == QStringLiteral("image") || kind == QStringLiteral("video") ||
            kind == QStringLiteral("pdf") || kind == QStringLiteral("doc") || kind == QStringLiteral("sheet")) {
            auto it = thumb_cache_.find(entry.path);
            if (it != thumb_cache_.end() && !it.value().isNull()) {
                *is_thumb = true;
                return it.value();
            }
            if (on_request_thumbnail && !thumb_requested_.contains(entry.path)) {
                thumb_requested_.insert(entry.path);
                const int req_px = std::clamp(icon_px * 2, grid_mode_ ? 64 : 48, 256);
                on_request_thumbnail(entry.path, req_px);
            }
        }
    }
    // 3. Embedded typical file-type icons (or selected Lucide icon pack)
    return IconRegistry::entry_pixmap(entry.name, entry.is_dir, icon_px, icon_pack_, icon_colors_, QString(), typical_file_icons_);
}

void IconDelegate::paint_badges(QPainter* p, const QRect& icon_rect, const FileEntry& entry) const {
    // Emblems (up to 3 bottom-right chips)
    QStringList emblems = entry.emblems;
    if (entry.is_symlink && !emblems.contains(QStringLiteral("symlink"))) emblems.prepend(QStringLiteral("symlink"));
    if (entry.readonly && !emblems.contains(QStringLiteral("readonly"))) emblems.append(QStringLiteral("readonly"));

    const int badge_sz = std::clamp(icon_rect.width() / 2, 10, 16);
    const int count = std::min(3, static_cast<int>(emblems.size()));
    for (int i = 0; i < count; ++i) {
        const int bx = icon_rect.right() - badge_sz - i * (badge_sz - 2);
        const int by = icon_rect.bottom() - badge_sz;
        const QRect br(bx, by, badge_sz, badge_sz);
        p->save();
        p->setRenderHint(QPainter::Antialiasing, true);
        p->setBrush(QColor(QStringLiteral("#f5c542")));
        p->setPen(QPen(QColor(QStringLiteral("#8a6d1d")), 1.0));
        p->drawEllipse(br);
        QFont f = p->font();
        f.setPixelSize(std::max(7, badge_sz - 4));
        f.setBold(true);
        p->setFont(f);
        p->setPen(QColor(QStringLiteral("#3d2f00")));
        const QString ch = emblems[i].isEmpty() ? QStringLiteral("!") : emblems[i].left(1).toUpper();
        p->drawText(br, Qt::AlignCenter, ch);
        p->restore();
    }

    // Emoji badge: match the PySide implementation — ~62% of the icon box
    // (10 px minimum, never below 30%), anchored in the bottom-right corner.
    if (!entry.emoji.isEmpty()) {
        const int width = std::max(1, icon_rect.width());
        const int esz = std::max({10,
                                  static_cast<int>(std::round(width * 0.62)),
                                  static_cast<int>(width * 0.30 + 0.999)});
        const QRect er(icon_rect.left() + width - esz,
                       icon_rect.top() + icon_rect.height() - esz,
                       esz, esz);
        p->save();
        p->setRenderHint(QPainter::TextAntialiasing, true);
        QFont f = p->font();
        f.setPixelSize(esz);
        f.setFamilies({f.family(), QStringLiteral("Noto Color Emoji"), QStringLiteral("DejaVu Sans")});
        p->setFont(f);
        p->drawText(er, Qt::AlignCenter, first_grapheme_cluster(entry.emoji));
        p->restore();
    }
}

void IconDelegate::paint(QPainter* p, const QStyleOptionViewItem& option, const QModelIndex& index) const {
    QStyleOptionViewItem opt(option);
    initStyleOption(&opt, index);

    paint_background(p, opt);

    const auto* model = qobject_cast<const ExplorerModel*>(index.model());
    const FileEntry* entry = model ? model->entry_at(index.row()) : nullptr;

    // Details columns > 0
    if (!grid_mode_ && index.column() > 0) {
        p->save();
        const bool right_align = (index.data(Qt::TextAlignmentRole).toInt() & Qt::AlignRight) != 0;
        if (right_align) {
            QFont mf(mono_font_);
            mf.setPixelSize(std::max(10, opt.font.pixelSize() > 0 ? opt.font.pixelSize() - 1 : 12));
            p->setFont(mf);
            p->setPen(opt.palette.color(QPalette::PlaceholderText));
        } else {
            p->setPen(opt.palette.color(QPalette::WindowText));
        }
        const QRect tr = opt.rect.adjusted(6, 0, -6, 0);
        const QString txt = p->fontMetrics().elidedText(index.data(Qt::DisplayRole).toString(), Qt::ElideRight, tr.width());
        p->drawText(tr, right_align ? (Qt::AlignRight | Qt::AlignVCenter) : (Qt::AlignLeft | Qt::AlignVCenter), txt);
        p->restore();
        return;
    }

    if (!entry) {
        QStyledItemDelegate::paint(p, option, index);
        return;
    }

    const int icon_px = scaled_icon_px();
    bool is_thumb = false;
    const QPixmap pix = resolve_icon(*entry, icon_px, &is_thumb);

    auto draw_icon_in = [&](const QRect& r) {
        if (pix.isNull()) return;
        p->save();
        p->setRenderHint(QPainter::SmoothPixmapTransform, true);
        if (is_thumb) {
            QPainterPath clip;
            clip.addRoundedRect(QRectF(r), 3.0, 3.0);
            p->setClipPath(clip);
            const QPixmap scaled = pix.scaled(r.size(), Qt::KeepAspectRatioByExpanding, Qt::SmoothTransformation);
            const int sx = std::max(0, (scaled.width() - r.width()) / 2);
            const int sy = std::max(0, (scaled.height() - r.height()) / 2);
            p->drawPixmap(r, scaled, QRect(sx, sy, r.width(), r.height()));
        } else {
            p->drawPixmap(r, pix);
        }
        p->restore();
        paint_badges(p, r, *entry);
    };

    if (grid_mode_) {
        const QRect ir(opt.rect.center().x() - icon_px / 2, opt.rect.top() + 8, icon_px, icon_px);
        draw_icon_in(ir);

        if (entry->starred) {
            const QPixmap star = IconRegistry::svg_pixmap(QStringLiteral("star"), 13, QColor(QStringLiteral("#f9e2af")));
            p->drawPixmap(opt.rect.right() - 18, opt.rect.top() + 6, star);
        }

        const int line_h = opt.fontMetrics.height();
        const QRect name_r(opt.rect.left() + 6, ir.bottom() + 4, opt.rect.width() - 12, line_h);
        p->save();
        p->setPen(opt.palette.color(QPalette::WindowText));
        const QString elided = opt.fontMetrics.elidedText(entry->name, Qt::ElideRight, name_r.width());
        p->drawText(name_r, Qt::AlignHCenter | Qt::AlignVCenter, elided);

        QFont mf(mono_font_);
        mf.setPixelSize(std::max(9, (opt.font.pixelSize() > 0 ? opt.font.pixelSize() : 13) - 3));
        p->setFont(mf);
        p->setPen(opt.palette.color(QPalette::PlaceholderText));

        int y = name_r.bottom() + 1;
        const QString sz_str = entry->is_dir
            ? (entry->folder_size_bytes >= 0 ? format_size(static_cast<uint64_t>(entry->folder_size_bytes), size_unit_) : QString())
            : format_size(entry->size, size_unit_);
        if (!sz_str.isEmpty()) {
            p->drawText(QRect(opt.rect.left() + 6, y, opt.rect.width() - 12, line_h - 1), Qt::AlignHCenter | Qt::AlignVCenter, sz_str);
            y += line_h - 1;
        }
        for (const QString& cap : grid_captions_) {
            QString val;
            if (cap == QStringLiteral("modified")) val = format_date(entry->modified_ms, date_format_);
            else if (cap == QStringLiteral("type")) val = format_type_label(entry->is_dir, entry->extension);
            else if (cap == QStringLiteral("permissions")) val = entry->mode;
            else if (cap == QStringLiteral("owner")) val = entry->owner;
            if (!val.isEmpty() && y + line_h <= opt.rect.bottom()) {
                p->drawText(QRect(opt.rect.left() + 6, y, opt.rect.width() - 12, line_h - 1), Qt::AlignHCenter | Qt::AlignVCenter, val);
                y += line_h - 1;
            }
        }
        p->restore();
        return;
    }

    // List / Details col 0
    const int iy = opt.rect.top() + (opt.rect.height() - icon_px) / 2;
    const QRect ir(opt.rect.left() + 6, iy, icon_px, icon_px);
    draw_icon_in(ir);

    int right_pad = 8;
    if (entry->starred) {
        const QPixmap star = IconRegistry::svg_pixmap(QStringLiteral("star"), 13, QColor(QStringLiteral("#f9e2af")));
        p->drawPixmap(opt.rect.right() - 18, opt.rect.top() + (opt.rect.height() - 13) / 2, star);
        right_pad += 18;
    }

    if (show_inline_size_ && opt.rect.width() > icon_px + 110) {
        QString sz_text;
        if (entry->is_dir) {
            if (entry->folder_size_state == QStringLiteral("calculating")) sz_text = QStringLiteral("…");
            else if (entry->folder_size_bytes >= 0) {
                sz_text = format_size(static_cast<uint64_t>(entry->folder_size_bytes), size_unit_);
                if (entry->folder_size_state == QStringLiteral("truncated")) sz_text = QStringLiteral("≈ ") + sz_text;
            }
        } else {
            sz_text = format_size(entry->size, size_unit_);
        }
        if (!sz_text.isEmpty()) {
            p->save();
            QFont mf(mono_font_);
            mf.setPixelSize(std::max(10, (opt.font.pixelSize() > 0 ? opt.font.pixelSize() : 13) - 2));
            p->setFont(mf);
            p->setPen(opt.palette.color(QPalette::PlaceholderText));
            const int sw = std::min(92, p->fontMetrics().horizontalAdvance(sz_text) + 6);
            const QRect sr(opt.rect.right() - right_pad - sw, opt.rect.top(), sw, opt.rect.height());
            p->drawText(sr, Qt::AlignRight | Qt::AlignVCenter, sz_text);
            p->restore();
            right_pad += sw + 8;
        }
    }

    p->save();
    p->setPen(opt.palette.color(QPalette::WindowText));
    const QRect nr(ir.right() + 8, opt.rect.top(), std::max(18, opt.rect.right() - right_pad - (ir.right() + 8)), opt.rect.height());
    const QString elided = QFontMetrics(opt.font).elidedText(entry->name, Qt::ElideRight, nr.width());
    p->drawText(nr, Qt::AlignLeft | Qt::AlignVCenter, elided);
    p->restore();
}

} // namespace sucuri
