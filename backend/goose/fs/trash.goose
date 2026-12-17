namespace fs;

import std;
import os;
import fs.copy;

fn trash_path(path: const u8[:]) -> bool {
    if path.len == 0 || path == "/" { return false; }
    var home: u8[>..] = [];
    if !env("HOME", home) || home.len == 0 { home.append("/tmp"); }
    var trash: u8[>..] = [];
    trash.append(home);
    trash.append("/.local/share/Trash");
    var files_dir: u8[>..] = [];
    files_dir.append(trash);
    files_dir.append("/files");
    var info_dir: u8[>..] = [];
    info_dir.append(trash);
    info_dir.append("/info");
    make_dir(home);
    var local: u8[>..] = [];
    local.append(home); local.append("/.local"); make_dir(local);
    var share: u8[>..] = [];
    share.append(home); share.append("/.local/share"); make_dir(share);
    make_dir(trash);
    if !make_dir(files_dir) { return false; }
    make_dir(info_dir);

    var name: u8[..256] = [];
    var i = path.len - 1;
    var start = 0;
    while i >= 0 {
        if path[i] == '/' { start = i + 1; break; }
        i -= 1;
    }
    for j in start..path.len { if name.len < 255 { name.push(path[j]); } }

    // Pick a free destination name; never overwrite an existing trash item.
    var dst: u8[>..] = [];
    var n = 1;
    loop {
        dst.resize(0, 0);
        dst.append(files_dir);
        dst.push('/');
        dst.append(name);
        if n > 1 {
            dst.append(" (");
            dst.append(str(n));
            dst.push(')');
        }
        if fb_lstat_flags(dst) == 0 { break; }
        n += 1;
        if (n > 10000) { return false; }
    }
    return move_path(path, dst);
}
