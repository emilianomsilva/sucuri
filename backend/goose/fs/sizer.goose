namespace fs;

import std;
import os;
import fs.copy;

extern fn fb_stat_size(path: const u8[:], size: i64&, mtime: i64&, ctime: i64&,
                       atime: i64&, mode: i64&, is_dir: i64&) -> bool = "fb_stat";

fn folder_size(path: const u8[:]) -> i64, i64, i64 {
    var total: i64 = 0;
    var files: i64 = 0;
    var dirs: i64 = 0;
    var stack: u8[..1024][>..] = [];
    var start: u8[..1024] = [];
    start.resize(0, 0);
    start.append(path);
    stack.push(start);

    while stack.len > 0 {
        var dir = stack[stack.len - 1];
        stack.pop();
        var names: u8[>..] = [];
        if !list_dir(dir, names) { continue; }
        var current: u8[>..] = [];
        for b in names {
            if b == '\n' {
                if current.len > 0 {
                    var full: u8[..1024] = [];
                    full.resize(0, 0);
                    full.append(dir);
                    if dir.len > 0 && dir[dir.len - 1] != '/' { full.push('/'); }
                    full.append(current);
                    // stat size
                    var size: i64 = 0;
                    var mtime: i64 = 0;
                    var ctime: i64 = 0;
                    var atime: i64 = 0;
                    var mode: i64 = 0;
                    var isd = false;
                    // use os? stat via fb_stat not available here? use is_dir
                    let _flags = fb_lstat_flags(full);
                    isd = (_flags & 2) != 0 && (_flags & 4) == 0;
                    if isd {
                        dirs += 1;
                        var d2: u8[..1024] = [];
                        d2.resize(0, 0);
                        d2.append(full);
                        stack.push(d2);
                    } else {
                        files += 1;
                        var sz: i64 = 0; var mt: i64 = 0; var ct: i64 = 0; var at: i64 = 0; var md: i64 = 0; var id: i64 = 0;
                        if fb_stat_size(full, sz, mt, ct, at, md, id) { total += sz; }
                    }
                    current.resize(0, 0);
                }
            } else {
                current.push(b);
            }
        }
        if current.len > 0 {
            var full: u8[..1024] = [];
            full.resize(0, 0);
            full.append(dir);
            if dir.len > 0 && dir[dir.len - 1] != '/' { full.push('/'); }
            full.append(current);
            let _flags = fb_lstat_flags(full);
            var isd = (_flags & 2) != 0 && (_flags & 4) == 0;
            if isd {
                dirs += 1;
                var d2: u8[..1024] = [];
                d2.resize(0, 0);
                d2.append(full);
                stack.push(d2);
            } else {
                files += 1;
                var sz: i64 = 0; var mt: i64 = 0; var ct: i64 = 0; var at: i64 = 0; var md: i64 = 0; var id: i64 = 0;
                if fb_stat_size(full, sz, mt, ct, at, md, id) { total += sz; }
            }
        }
    }
    return total, files, dirs;
}