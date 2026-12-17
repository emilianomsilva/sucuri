#pragma once

#include "core/settings.hpp"
#include "explorer/explorer_model.hpp"

#include <QHash>
#include <QPixmap>
#include <QSet>
#include <QStyledItemDelegate>
#include <functional>

namespace sucuri {

class IconDelegate : public QStyledItemDelegate {
    Q_OBJECT

public:
    explicit IconDelegate(bool grid_mode, int base_icon_px = 20, QObject* parent = nullptr);

    void set_grid_mode(bool grid_mode);
    void set_show_inline_size(bool show);
    void set_scale(double scale);
    void set_appearance(const Settings& settings);
    void set_thumbnail_pixmap(const QString& path, const QPixmap& pix);
    void clear_caches();

    std::function<void(const QString& path, int size_px)> on_request_thumbnail;

    void paint(QPainter* painter, const QStyleOptionViewItem& option, const QModelIndex& index) const override;
    QSize sizeHint(const QStyleOptionViewItem& option, const QModelIndex& index) const override;

private:
    int scaled_icon_px() const;
    QPixmap resolve_icon(const FileEntry& entry, int icon_px, bool* is_thumb) const;
    void paint_background(QPainter* p, const QStyleOptionViewItem& opt) const;
    void paint_badges(QPainter* p, const QRect& icon_rect, const FileEntry& entry) const;

    bool grid_mode_ = false;
    bool show_inline_size_ = true;
    int base_icon_px_ = 20;
    double scale_ = 1.0;

    QString density_ = QStringLiteral("comfortable");
    QString icon_pack_ = QStringLiteral("auto");
    QMap<QString, QString> icon_colors_;
    QMap<QString, QString> icon_overrides_;
    bool show_thumbnails_ = true;
    bool typical_file_icons_ = true;
    QString size_unit_ = QStringLiteral("iec");
    QString date_format_ = QStringLiteral("relative");
    QString mono_font_ = QStringLiteral("JetBrains Mono");
    QStringList grid_captions_;

    mutable QHash<QString, QPixmap> thumb_cache_;
    mutable QSet<QString> thumb_requested_;
};

} // namespace sucuri
