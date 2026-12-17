namespace fs;

import std;
import os;
import domain.types;

extern fn fb_stat(path: const u8[:], size: i64&, mtime: i64&, ctime: i64&,
                  atime: i64&, mode: i64&, is_dir: i64&) -> bool = "fb_stat";
extern fn fb_stat2(path: const u8[:], size: i64&, mtime: i64&, ctime: i64&,
                   atime: i64&, mode: i64&, is_dir: i64&, is_symlink: i64&,
                   uid: i64&, gid: i64&) -> bool = "fb_stat2";
extern fn fb_format_mode(mode: i64) = "fb_format_mode";
extern fn fb_id_name(id: i64, is_group: i32) = "fb_id_name";
extern fn fb_readlink_aux(path: const u8[:]) = "fb_readlink_aux";
extern fn fb_aux_len() -> i32 = "fb_aux_len";
extern fn fb_aux_char(i: i32) -> i32 = "fb_aux_char";

fn stat(path: const u8[:]) -> i64, i64, i64, i64, i64, bool {
    var size: i64 = 0;
    var mtime: i64 = 0;
    var ctime: i64 = 0;
    var atime: i64 = 0;
    var mode: i64 = 0;
    var is_dir: i64 = 0;
    let ok = fb_stat(path, size, mtime, ctime, atime, mode, is_dir);
    return size, mtime, ctime, atime, mode, ok && is_dir != 0;
}

fn aux_bytes() -> u8[>..] {
    var out: u8[>..] = [];
    let n = fb_aux_len();
    var i: i32 = 0;
    while (i < n) {
        out.push(fb_aux_char(i) as! u8);
        i += 1;
    }
    return out;
}

// Full canonical entry metadata from one lstat/stat pair (mode string,
// owner/group names, link target, epoch-seconds timestamps). Keeps the
// UI/core from having to re-stat every entry on the GUI thread.
fn entry_from_stat(full: const u8[:]) -> domain::FileEntry {
    var entry = domain::FileEntry { .. };
    entry.path.resize(0, 0);
    entry.path.append(full);
    var size: i64 = 0;
    var mtime: i64 = 0;
    var ctime: i64 = 0;
    var atime: i64 = 0;
    var mode: i64 = 0;
    var is_dir: i64 = 0;
    var is_symlink: i64 = 0;
    var uid: i64 = 0;
    var gid: i64 = 0;
    if !fb_stat2(full, size, mtime, ctime, atime, mode, is_dir, is_symlink, uid, gid) {
        return entry;
    }
    entry.is_dir = is_dir != 0;
    entry.size = if is_symlink != 0 { 0 } else { size };
    entry.modified = mtime;
    entry.created = ctime;
    entry.accessed = atime;
    fb_format_mode(mode);
    let mb = aux_bytes();
    entry.mode.resize(0, 0);
    var k: i64 = 0;
    while (k < mb.len && k < 31) { entry.mode.push(mb[k]); k += 1; }
    fb_id_name(uid, 0);
    let ob = aux_bytes();
    entry.owner.resize(0, 0);
    k = 0;
    while (k < ob.len && k < 63) { entry.owner.push(ob[k]); k += 1; }
    fb_id_name(gid, 1);
    let gb = aux_bytes();
    entry.group.resize(0, 0);
    k = 0;
    while (k < gb.len && k < 63) { entry.group.push(gb[k]); k += 1; }
    if is_symlink != 0 {
        fb_readlink_aux(full);
        let lb = aux_bytes();
        entry.link_target.resize(0, 0);
        k = 0;
        while (k < lb.len && k < 1023) { entry.link_target.push(lb[k]); k += 1; }
    }
    return entry;
}

// List directory entries into a DirListing (no sorting yet).
fn list_directory(path: const u8[:], show_hidden: bool) -> domain::DirListing {
    var listing = domain::DirListing { .. };
    // copy path
    listing.path.resize(0, 0);
    listing.path.append(path);

    var names: u8[>..] = [];
    guard list_dir(path, names) else {
        return listing;
    }

    // names is newline-separated
    var line_start: i64 = 0;
    var i: i64 = 0;
    // We'll iterate bytes
    // Collect entries
    var current: u8[>..] = [];
    for b in names {
        if b == '\n' {
            if current.len > 0 {
                // build full path
                var full: u8[>..] = [];
                full.append(path);
                if path.len > 0 && path[path.len - 1] != '/' { full.push('/'); }
                full.append(current);

                var entry = entry_from_stat(full);
                entry.name.resize(0, 0);
                entry.name.append(current);

                let hidden = current.len > 0 && current[0] == '.';
                entry.is_hidden = hidden;

                let is_dir = entry.is_dir;
                let size = entry.size;

                // extension
                // simple: after last dot
                var ext: u8[>..] = [];
                // find dot
                var dot: i64 = -1;
                for j in current.len {
                    if current[j] == '.' { dot = j; }
                }
                if dot >= 0 && dot + 1 < current.len {
                    ext.append(current[dot + 1..]);
                }
                entry.extension.resize(0, 0);
                entry.extension.append(ext);

                if !show_hidden && hidden {
                    // skip
                } else {
                    listing.entries.push(entry);
                    if is_dir { listing.dir_count += 1; } else { listing.file_count += 1; }
                    if !is_dir { listing.direct_bytes += size; }
                }

                current.resize(0, 0);
            }
            i += 1;
        } else {
            current.push(b);
            i += 1;
        }
    }
    // trailing without newline
    if current.len > 0 {
        var full: u8[>..] = [];
        full.append(path);
        if path.len > 0 && path[path.len - 1] != '/' { full.push('/'); }
        full.append(current);
        var entry = entry_from_stat(full);
        entry.name.resize(0, 0);
        entry.name.append(current);
        let hidden = current[0] == '.';
        entry.is_hidden = hidden;
        let is_dir = entry.is_dir;
        let size = entry.size;
        if !show_hidden && hidden {
        } else {
            listing.entries.push(entry);
            if is_dir { listing.dir_count += 1; } else { listing.file_count += 1; }
            if !is_dir { listing.direct_bytes += size; }
        }
    }

    return listing;
}