#pragma once

#include <QMap>
#include <QString>
#include <QStringList>
#include <cstdint>
#include <vector>

namespace sucuri {

struct FileEntry {
    QString name;
    QString path;
    QString extension;
    QString mode;
    QString owner;
    QString group;
    QString link_target;
    QString emoji;
    QString git_status;
    uint64_t size = 0;
    int64_t modified_ms = 0;
    int64_t accessed_ms = 0;
    int64_t created_ms = 0;
    bool is_dir = false;
    bool is_hidden = false;
    bool is_symlink = false;
    bool starred = false;
    bool readonly = false;
    bool executable = false;
    QStringList emblems;

    // Async folder size overlay
    int64_t folder_size_bytes = -1;
    QString folder_size_state; // "", "calculating", "done", "error"
};

struct CommandInfo {
    QString id;
    QString title;
    QString title_key;
    QString shortcut;
    QString group;
    QString icon;
    bool enabled = true;
};

struct PlaceItem {
    QString key;
    QString label;
    QString path;
};

struct BookmarkItem {
    QString path;
    QString label;
};

struct DriveItem {
    QString name;
    QString path;
    uint64_t free_bytes = 0;
    uint64_t total_bytes = 0;
};

struct UserActionItem {
    QString id;
    QString name;
};

} // namespace sucuri
