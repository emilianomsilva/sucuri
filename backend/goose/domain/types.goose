namespace domain;

// Sort keys.
let SORT_NAME: i32 = 0;
let SORT_SIZE: i32 = 1;
let SORT_MODIFIED: i32 = 2;
let SORT_TYPE: i32 = 3;

struct FileEntry {
    is_dir: bool = false,
    is_hidden: bool = false,
    size: i64 = 0,
    modified: i64 = 0,
    created: i64 = 0,
    accessed: i64 = 0,
    starred: bool = false,
    name: u8[..256],
    path: u8[..1024],
    extension: u8[..32],
    mode: u8[..32],
    owner: u8[..64],
    group: u8[..64],
    link_target: u8[..1024],
    emoji: u8[..64],
}

struct DirListing {
    path: u8[..1024],
    file_count: i64 = 0,
    dir_count: i64 = 0,
    direct_bytes: i64 = 0,
    entries: FileEntry[>..],
}

struct DriveInfo {
    name: u8[..128],
    path: u8[..1024],
    free: i64 = 0,
    total: i64 = 0,
}

struct SearchHit {
    path: u8[..1024],
    name: u8[..256],
    is_dir: bool = false,
    size: i64 = 0,
    modified: i64 = 0,
    snippet: u8[..256],
}

struct Settings {
    show_hidden: bool = false,
    show_system_files: bool = false,
    sort_by: i32 = 0,
    sort_order: i32 = 0, // 0 asc, 1 desc
    sort_folders_first: bool = true,
    view_mode: i32 = 0,
    window_width: i64 = 1024,
    window_height: i64 = 720,
}