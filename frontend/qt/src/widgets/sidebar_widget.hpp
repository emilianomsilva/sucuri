#pragma once

#include "core/i18n.hpp"
#include "core/types.hpp"

#include <QMap>
#include <QString>
#include <QStringList>
#include <QWidget>
#include <vector>

class QHBoxLayout;
class QListWidget;
class QListWidgetItem;
class QPushButton;
class QScrollArea;
class QVBoxLayout;

namespace sucuri {

class SidebarResizeHandle;

class SidebarWidget : public QWidget {
    Q_OBJECT

public:
    explicit SidebarWidget(Translator* translator, QWidget* parent = nullptr);

    void set_places(const std::vector<PlaceItem>& places);
    void set_bookmarks(const std::vector<BookmarkItem>& bookmarks);
    void set_drives(const std::vector<DriveItem>& drives);
    void set_mountable(const std::vector<DriveItem>& devices);
    void set_collapsed_sections(const QStringList& ids);
    void set_handle_edge(const QString& side); // "left" | "right" (sidebar position)
    void set_sidebar_width(int width_px);
    void refresh_icons();
    void retranslate();

signals:
    void location_selected(const QString& path);
    void bookmarks_reordered(const QStringList& ordered_paths);
    void bookmark_renamed(const QString& path, const QString& new_label);
    void bookmark_removed(const QString& path);
    void width_changed(int new_width);
    void collapsed_sections_changed(const QStringList& ids);
    void connect_server_requested();
    void mount_requested(const QString& device);
    void unmount_requested(const QString& path);
    void eject_requested(const QString& path);

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;
    void resizeEvent(QResizeEvent* event) override;

private:
    struct Section {
        QString id;
        QString title_key;
        QString fallback_title;
        QPushButton* header = nullptr;
        QListWidget* list = nullptr;
        bool expanded = true;
    };

    Section create_section(const QString& id, const QString& title_key, const QString& fb, QVBoxLayout* parent_layout);
    void layout_sections();
    void update_header_text(Section& s);
    void show_bookmark_context_menu(const QPoint& pos);
    void show_drive_context_menu(const QPoint& pos);
    void rebuild_drives_list();

    Translator* tr_ = nullptr;
    QHBoxLayout* outer_layout_ = nullptr;
    QScrollArea* scroll_ = nullptr;
    QWidget* content_ = nullptr;
    SidebarResizeHandle* resize_handle_ = nullptr;
    QString sidebar_pos_ = QStringLiteral("left");

    Section places_sec_;
    Section bookmarks_sec_;
    Section drives_sec_;
    std::vector<DriveItem> drives_;
    std::vector<DriveItem> mountable_;
    QPushButton* connect_btn_ = nullptr;
    bool relayouting_ = false;
    bool editing_bookmark_ = false;
};

} // namespace sucuri
