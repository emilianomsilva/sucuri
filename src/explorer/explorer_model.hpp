#pragma once

#include "core/types.hpp"

#include <QAbstractTableModel>
#include <QHash>
#include <QStringList>
#include <QTimer>
#include <vector>

namespace sucuri {

enum ExplorerRole {
    kEntryRole = Qt::UserRole + 1,
    kNameRole = Qt::UserRole + 2,
    kPathRole = Qt::UserRole + 3,
    kIsDirRole = Qt::UserRole + 4,
    kSizeRole = Qt::UserRole + 5,
    kModifiedRole = Qt::UserRole + 6,
    kExtensionRole = Qt::UserRole + 7,
    kFolderSizeRole = Qt::UserRole + 8,
    kFolderSizeStateRole = Qt::UserRole + 9,
};

class ExplorerModel : public QAbstractTableModel {
    Q_OBJECT

public:
    explicit ExplorerModel(QObject* parent = nullptr);

    void set_entries(const std::vector<FileEntry>& entries);
    void set_columns(const QStringList& detail_columns);
    void set_filter(const QString& query);
    void set_formatting(const QString& size_unit, const QString& date_format);
    void update_folder_sizes(const QHash<QString, std::pair<int64_t, QString>>& sizes);
    void finish_loading();

    const FileEntry* entry_at(int row) const;
    int row_for_path(const QString& path) const;
    int total_entry_count() const { return static_cast<int>(all_entries_.size()); }
    int visible_entry_count() const { return static_cast<int>(visible_.size()); }
    QStringList column_ids() const { return columns_; }

    // QAbstractTableModel overrides
    int rowCount(const QModelIndex& parent = QModelIndex()) const override;
    int columnCount(const QModelIndex& parent = QModelIndex()) const override;
    QVariant data(const QModelIndex& index, int role = Qt::DisplayRole) const override;
    QVariant headerData(int section, Qt::Orientation orientation, int role = Qt::DisplayRole) const override;
    Qt::ItemFlags flags(const QModelIndex& index) const override;
    bool setData(const QModelIndex& index, const QVariant& value, int role = Qt::EditRole) override;
    QStringList mimeTypes() const override;
    QMimeData* mimeData(const QModelIndexList& indexes) const override;
    Qt::DropActions supportedDropActions() const override;

signals:
    void rename_committed(const QString& old_path, const QString& new_name);
    void load_finished(int count);

private:
    void rebuild_visible();
    void append_next_chunk();
    QString format_cell(const FileEntry& e, const QString& col_id) const;

    static constexpr int kChunkSize = 256;

    std::vector<FileEntry> all_entries_;
    std::vector<FileEntry> pending_visible_;
    std::vector<FileEntry> visible_;
    QHash<QString, int> path_to_row_;
    QStringList columns_ = {QStringLiteral("name"), QStringLiteral("size"), QStringLiteral("modified"), QStringLiteral("type")};
    QString filter_query_;
    QString size_unit_ = QStringLiteral("iec");
    QString date_format_ = QStringLiteral("relative");
    QTimer chunk_timer_;
    size_t loaded_count_ = 0;
};

} // namespace sucuri
