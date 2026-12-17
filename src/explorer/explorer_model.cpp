#include "explorer/explorer_model.hpp"
#include "core/format.hpp"

#include <QMimeData>
#include <algorithm>

namespace sucuri {

ExplorerModel::ExplorerModel(QObject* parent) : QAbstractTableModel(parent) {
    chunk_timer_.setInterval(0);
    connect(&chunk_timer_, &QTimer::timeout, this, &ExplorerModel::append_next_chunk);
}

void ExplorerModel::set_entries(const std::vector<FileEntry>& entries) {
    all_entries_ = entries;
    rebuild_visible();
}

void ExplorerModel::set_columns(const QStringList& detail_columns) {
    QStringList cols;
    cols.append(QStringLiteral("name"));
    for (const QString& c : detail_columns) {
        if (c != QStringLiteral("name") && !cols.contains(c)) cols.append(c);
    }
    if (cols == columns_) return;
    beginResetModel();
    columns_ = cols;
    endResetModel();
}

void ExplorerModel::set_filter(const QString& query) {
    if (filter_query_ == query) return;
    filter_query_ = query;
    rebuild_visible();
}

void ExplorerModel::set_formatting(const QString& size_unit, const QString& date_format) {
    if (size_unit_ == size_unit && date_format_ == date_format) return;
    size_unit_ = size_unit;
    date_format_ = date_format;
    if (!visible_.empty() && columns_.size() > 1) {
        emit dataChanged(index(0, 1), index(static_cast<int>(visible_.size()) - 1, columns_.size() - 1), {Qt::DisplayRole});
    }
}

void ExplorerModel::rebuild_visible() {
    chunk_timer_.stop();
    pending_visible_.clear();
    for (const auto& e : all_entries_) {
        if (filter_query_.trimmed().isEmpty() || fuzzy_match(e.name, filter_query_)) {
            pending_visible_.push_back(e);
        }
    }

    beginResetModel();
    visible_.clear();
    path_to_row_.clear();
    loaded_count_ = 0;

    const size_t first_batch = std::min(pending_visible_.size(), static_cast<size_t>(kChunkSize));
    visible_.reserve(pending_visible_.size());
    for (size_t i = 0; i < first_batch; ++i) {
        path_to_row_.insert(pending_visible_[i].path, static_cast<int>(i));
        visible_.push_back(pending_visible_[i]);
    }
    loaded_count_ = first_batch;
    endResetModel();

    if (loaded_count_ < pending_visible_.size()) {
        chunk_timer_.start();
    } else {
        emit load_finished(static_cast<int>(visible_.size()));
    }
}

void ExplorerModel::append_next_chunk() {
    if (loaded_count_ >= pending_visible_.size()) {
        chunk_timer_.stop();
        emit load_finished(static_cast<int>(visible_.size()));
        return;
    }
    const size_t start = loaded_count_;
    const size_t end = std::min(pending_visible_.size(), start + static_cast<size_t>(kChunkSize));
    beginInsertRows(QModelIndex(), static_cast<int>(start), static_cast<int>(end - 1));
    for (size_t i = start; i < end; ++i) {
        path_to_row_.insert(pending_visible_[i].path, static_cast<int>(i));
        visible_.push_back(pending_visible_[i]);
    }
    loaded_count_ = end;
    endInsertRows();

    if (loaded_count_ >= pending_visible_.size()) {
        chunk_timer_.stop();
        emit load_finished(static_cast<int>(visible_.size()));
    }
}

void ExplorerModel::finish_loading() {
    if (loaded_count_ >= pending_visible_.size()) return;
    chunk_timer_.stop();
    const size_t start = loaded_count_;
    const size_t end = pending_visible_.size();
    beginInsertRows(QModelIndex(), static_cast<int>(start), static_cast<int>(end - 1));
    for (size_t i = start; i < end; ++i) {
        path_to_row_.insert(pending_visible_[i].path, static_cast<int>(i));
        visible_.push_back(pending_visible_[i]);
    }
    loaded_count_ = end;
    endInsertRows();
    emit load_finished(static_cast<int>(visible_.size()));
}

void ExplorerModel::update_folder_sizes(const QHash<QString, std::pair<int64_t, QString>>& sizes) {
    if (sizes.isEmpty()) return;
    for (auto& e : all_entries_) {
        auto it = sizes.find(e.path);
        if (it != sizes.end()) {
            e.folder_size_bytes = it.value().first;
            e.folder_size_state = it.value().second;
        }
    }
    int min_row = INT_MAX, max_row = -1;
    for (auto it = sizes.begin(); it != sizes.end(); ++it) {
        const int r = path_to_row_.value(it.key(), -1);
        if (r >= 0 && r < static_cast<int>(visible_.size())) {
            visible_[r].folder_size_bytes = it.value().first;
            visible_[r].folder_size_state = it.value().second;
            min_row = std::min(min_row, r);
            max_row = std::max(max_row, r);
        }
    }
    if (min_row <= max_row) {
        const int sz_col = columns_.indexOf(QStringLiteral("size"));
        const int c1 = (sz_col >= 0) ? 0 : 0;
        const int c2 = (sz_col >= 0) ? sz_col : 0;
        emit dataChanged(index(min_row, c1), index(max_row, c2), {Qt::DisplayRole, kFolderSizeRole, kFolderSizeStateRole});
    }
}

const FileEntry* ExplorerModel::entry_at(int row) const {
    if (row < 0 || row >= static_cast<int>(visible_.size())) return nullptr;
    return &visible_[static_cast<size_t>(row)];
}

int ExplorerModel::row_for_path(const QString& path) const {
    return path_to_row_.value(path, -1);
}

int ExplorerModel::rowCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : static_cast<int>(visible_.size());
}

int ExplorerModel::columnCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : static_cast<int>(columns_.size());
}

QString ExplorerModel::format_cell(const FileEntry& e, const QString& col_id) const {
    if (col_id == QStringLiteral("name")) return e.name;
    if (col_id == QStringLiteral("size")) {
        if (e.is_dir) {
            if (e.folder_size_state == QStringLiteral("calculating")) return QStringLiteral("…");
            if (e.folder_size_bytes >= 0) {
                const QString sz = format_size(static_cast<uint64_t>(e.folder_size_bytes), size_unit_);
                return e.folder_size_state == QStringLiteral("truncated") ? QStringLiteral("≈ ") + sz : sz;
            }
            return QStringLiteral("—");
        }
        return format_size(e.size, size_unit_);
    }
    if (col_id == QStringLiteral("modified")) return format_date(e.modified_ms, date_format_);
    if (col_id == QStringLiteral("type")) return format_type_label(e.is_dir, e.extension);
    if (col_id == QStringLiteral("created")) return format_date(e.created_ms, date_format_);
    if (col_id == QStringLiteral("accessed")) return format_date(e.accessed_ms, date_format_);
    if (col_id == QStringLiteral("owner")) return e.owner.isEmpty() ? QStringLiteral("—") : e.owner;
    if (col_id == QStringLiteral("group")) return e.group.isEmpty() ? QStringLiteral("—") : e.group;
    if (col_id == QStringLiteral("permissions")) return e.mode.isEmpty() ? QStringLiteral("—") : e.mode;
    if (col_id == QStringLiteral("link")) return e.link_target.isEmpty() ? QStringLiteral("—") : e.link_target;
    return QStringLiteral("—");
}

QVariant ExplorerModel::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() < 0 || index.row() >= static_cast<int>(visible_.size())) {
        return {};
    }
    const FileEntry& e = visible_[static_cast<size_t>(index.row())];
    const QString col_id = (index.column() >= 0 && index.column() < columns_.size()) ? columns_[index.column()] : QString();

    switch (role) {
        case Qt::DisplayRole:
            return format_cell(e, col_id);
        case Qt::EditRole:
            return (index.column() == 0) ? QVariant(e.name) : QVariant();
        case Qt::TextAlignmentRole:
            return (col_id == QStringLiteral("size"))
                ? QVariant(int(Qt::AlignRight | Qt::AlignVCenter))
                : QVariant(int(Qt::AlignLeft | Qt::AlignVCenter));
        case Qt::ToolTipRole:
            return e.path;
        case kNameRole: return e.name;
        case kPathRole: return e.path;
        case kIsDirRole: return e.is_dir;
        case kSizeRole: return QVariant::fromValue<qulonglong>(e.size);
        case kModifiedRole: return QVariant::fromValue<qlonglong>(e.modified_ms);
        case kExtensionRole: return e.extension;
        case kFolderSizeRole: return QVariant::fromValue<qlonglong>(e.folder_size_bytes);
        case kFolderSizeStateRole: return e.folder_size_state;
        default: return {};
    }
}

QVariant ExplorerModel::headerData(int section, Qt::Orientation orientation, int role) const {
    if (orientation != Qt::Horizontal || role != Qt::DisplayRole) return {};
    if (section < 0 || section >= columns_.size()) return {};
    const QString id = columns_[section];
    if (id == QStringLiteral("name")) return QStringLiteral("Name");
    if (id == QStringLiteral("size")) return QStringLiteral("Size");
    if (id == QStringLiteral("modified")) return QStringLiteral("Modified");
    if (id == QStringLiteral("type")) return QStringLiteral("Type");
    if (id == QStringLiteral("created")) return QStringLiteral("Created");
    if (id == QStringLiteral("accessed")) return QStringLiteral("Accessed");
    if (id == QStringLiteral("owner")) return QStringLiteral("Owner");
    if (id == QStringLiteral("group")) return QStringLiteral("Group");
    if (id == QStringLiteral("permissions")) return QStringLiteral("Permissions");
    if (id == QStringLiteral("link")) return QStringLiteral("Link");
    return id;
}

Qt::ItemFlags ExplorerModel::flags(const QModelIndex& index) const {
    if (!index.isValid()) return Qt::ItemIsDropEnabled;
    Qt::ItemFlags f = Qt::ItemIsEnabled | Qt::ItemIsSelectable | Qt::ItemIsDragEnabled;
    if (index.column() == 0) f |= Qt::ItemIsEditable;
    const FileEntry* e = entry_at(index.row());
    if (e && e->is_dir) f |= Qt::ItemIsDropEnabled;
    return f;
}

bool ExplorerModel::setData(const QModelIndex& index, const QVariant& value, int role) {
    if (role != Qt::EditRole || !index.isValid() || index.column() != 0) return false;
    const FileEntry* e = entry_at(index.row());
    if (!e) return false;
    const QString next = value.toString().trimmed();
    if (next.isEmpty() || next == e->name || next.contains(QLatin1Char('/'))) return false;
    emit rename_committed(e->path, next);
    return true;
}

QStringList ExplorerModel::mimeTypes() const {
    return {
        QStringLiteral("text/uri-list"),
        QStringLiteral("application/x-sucuri-paths"),
        QStringLiteral("text/plain")
    };
}

QMimeData* ExplorerModel::mimeData(const QModelIndexList& indexes) const {
    QStringList paths;
    for (const QModelIndex& idx : indexes) {
        if (idx.column() != 0) continue;
        const FileEntry* e = entry_at(idx.row());
        if (e && !paths.contains(e->path)) paths.append(e->path);
    }
    return build_paths_mime_data(paths, false);
}

Qt::DropActions ExplorerModel::supportedDropActions() const {
    return Qt::MoveAction | Qt::CopyAction;
}

} // namespace sucuri
