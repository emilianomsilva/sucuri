namespace fs;

import std;
import os;
import fs.copy;
import fs.trash;

extern fn fb_chmod_path(path: const u8[:], mode: i64, recurse: i32) -> i32 = "fb_chmod_path";
extern fn fb_create_symlink(target: const u8[:], linkpath: const u8[:]) -> i32 = "fb_create_symlink";
extern fn fb_create_hardlink(target: const u8[:], linkpath: const u8[:]) -> i32 = "fb_create_hardlink";

fn parse_octal(text: const u8[:]) -> i64 {
    if text.len == 0 || text.len > 4 { return -1; }
    var value: i64 = 0;
    for b in text {
        if b < '0' || b > '7' { return -1; }
        value = value * 8 + (b - '0');
    }
    return value;
}

// MutateOp kinds as strings. Returns true on success.
fn mutate(kind: const u8[:], path: const u8[:], target: const u8[:], target_name: const u8[:], recurse: bool) -> bool {
    if kind == "mkdir" {
        var name = if target_name.len > 0 { target_name } else { target };
        var full: u8[>..] = [];
        full.append(path);
        if full.len > 0 && full[full.len-1] != '/' { full.push('/'); }
        full.append(name);
        return make_dir(full);
    }
    if kind == "mkfile" {
        var name = if target_name.len > 0 { target_name } else { target };
        var full: u8[>..] = [];
        full.append(path);
        if full.len > 0 && full[full.len-1] != '/' { full.push('/'); }
        full.append(name);
        return write_file(full, []);
    }
    if kind == "rename" {
        var new_path: u8[>..] = [];
        // target holds new name
        // path's parent
        var parent: u8[>..] = [];
        parent.append(path);
        // remove basename
        var i = parent.len - 1;
        while i >= 0 && parent[i] != '/' { parent.pop(); i -= 1; }
        if parent.len > 0 { parent.pop(); } // remove slash
        if parent.len == 0 { parent.push('/'); }
        new_path.append(parent);
        if new_path.len > 0 && new_path[new_path.len-1] != '/' { new_path.push('/'); }
        new_path.append(target);
        return rename_file(path, new_path);
    }
    if kind == "trash" {
        return trash_path(path);
    }
    if kind == "restore" {
        // best effort: move from trash back? requires original path; not implemented
        return false;
    }
    if kind == "delete" {
        if path.len == 0 || path == "/" { return false; }
        // symlink-safe: removes links themselves and never traverses targets
        return remove_recursive(path);
    }
    if kind == "empty_trash" {
        // not implemented
        return false;
    }
    if kind == "move" {
        var dst: u8[>..] = [];
        dst.append(target);
        if target_name.len > 0 {
            if dst.len > 0 && dst[dst.len-1] != '/' { dst.push('/'); }
            dst.append(target_name);
        } else {
            // append basename of path
            var name: u8[>..] = [];
            var start = 0;
            for i in path.len { if path[i] == '/' { start = i + 1; } }
            for i in start..path.len { name.push(path[i]); }
            if dst.len > 0 && dst[dst.len-1] != '/' { dst.push('/'); }
            dst.append(name);
        }
        return move_path(path, dst);
    }
    if kind == "copy" {
        var dst: u8[>..] = [];
        dst.append(target);
        if target_name.len > 0 {
            if dst.len > 0 && dst[dst.len-1] != '/' { dst.push('/'); }
            dst.append(target_name);
        } else {
            var name: u8[>..] = [];
            var start = 0;
            for i in path.len { if path[i] == '/' { start = i + 1; } }
            for i in start..path.len { name.push(path[i]); }
            if dst.len > 0 && dst[dst.len-1] != '/' { dst.push('/'); }
            dst.append(name);
        }
        return copy_path(path, dst);
    }
    if kind == "symlink" {
        return fb_create_symlink(target, path) != 0;
    }
    if kind == "hardlink" {
        return fb_create_hardlink(target, path) != 0;
    }
    if kind == "chmod" {
        let mode = parse_octal(target);
        if mode < 0 { return false; }
        return fb_chmod_path(path, mode, if recurse { 1 } else { 0 }) != 0;
    }
    if kind == "chown" {
        // owner changes are not supported by the Goose worker yet
        return false;
    }
    return false;
}
