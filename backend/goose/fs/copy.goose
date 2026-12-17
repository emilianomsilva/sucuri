namespace fs;

import std;
import os;

extern fn fb_capture_argv(argv_nl: const u8[:], cwd: const u8[:]) -> i32 = "fb_capture_argv";
extern fn fb_capture_len() -> i32 = "fb_capture_len";
extern fn fb_capture_char(i: i32) -> i32 = "fb_capture_char";
extern fn fb_lstat_flags(path: const u8[:]) -> i32 = "fb_lstat_flags";
extern fn fb_copy_file_stream(src: const u8[:], dst: const u8[:]) -> i32 = "fb_copy_file_stream";
extern fn fb_copy_symlink(src: const u8[:], dst: const u8[:]) -> i32 = "fb_copy_symlink";

fn joined_argv(argv: const u8[:][>..]) -> u8[>..] {
    var out: u8[>..] = [];
    for i in argv.len {
        if (i > 0) { out.push('\n'); }
        out.append(argv[i]);
    }
    return out;
}

fn capture_argv_data(argv: const u8[:][>..], cwd: const u8[:], out: u8[>..]&) -> i32 {
    let code = fb_capture_argv(joined_argv(copy(argv)), cwd);
    out.resize(0, 0);
    let n = fb_capture_len();
    var i: i32 = 0;
    while (i < n) {
        out.push(fb_capture_char(i) as! u8);
        i += 1;
    }
    return code;
}

// Legacy helpers keep their signatures; output is captured in memory, never
// through a shared /tmp file, and the outfile argument is ignored.
fn run_argv_to(argv: const u8[:][>..], outfile: const u8[:]) -> bool {
    var sink: u8[>..] = [];
    let code = capture_argv_data(copy(argv), "", sink);
    return code == 0;
}

fn run_argv_cwd_to(argv: const u8[:][>..], outfile: const u8[:], cwd: const u8[:]) -> bool {
    var sink: u8[>..] = [];
    let code = capture_argv_data(copy(argv), cwd, sink);
    return code == 0;
}

fn copy_file(src: const u8[:], dst: const u8[:]) -> bool {
    return fb_copy_file_stream(src, dst) != 0;
}

fn copy_entry_or_dir(sf: const u8[:], df: const u8[:],
                     srcs: u8[..1024][>..]&, dsts: u8[..1024][>..]&) -> bool {
    let flags = fb_lstat_flags(sf);
    if flags == 0 { return false; }
    if (flags & 4) != 0 {
        // Symlink: copy the link itself, never traverse its target.
        return fb_copy_symlink(sf, df) != 0;
    }
    if (flags & 2) != 0 {
        var s2: u8[..1024] = [];
        var d2: u8[..1024] = [];
        s2.resize(0, 0); s2.append(sf);
        d2.resize(0, 0); d2.append(df);
        srcs.push(s2);
        dsts.push(d2);
        return true;
    }
    return copy_file(sf, df);
}

fn copy_dir(src: const u8[:], dst: const u8[:]) -> bool {
    var srcs: u8[..1024][>..] = [];
    var dsts: u8[..1024][>..] = [];
    var s0: u8[..1024] = [];
    var d0: u8[..1024] = [];
    s0.resize(0,0); s0.append(src);
    d0.resize(0,0); d0.append(dst);
    srcs.push(s0);
    dsts.push(d0);

    while srcs.len > 0 {
        var s = srcs[srcs.len-1];
        var d = dsts[dsts.len-1];
        srcs.pop();
        dsts.pop();
        if !make_dir(d) { return false; }
        var names: u8[>..] = [];
        if !list_dir(s, names) { return false; }
        var current: u8[>..] = [];
        for b in names {
            if b == '\n' {
                if current.len > 0 {
                    var sf: u8[..1024] = [];
                    var df: u8[..1024] = [];
                    sf.resize(0,0); sf.append(s); if s.len>0 && s[s.len-1]!='/' { sf.push('/'); } sf.append(current);
                    df.resize(0,0); df.append(d); if d.len>0 && d[d.len-1]!='/' { df.push('/'); } df.append(current);
                    if !copy_entry_or_dir(sf, df, srcs, dsts) { return false; }
                    current.resize(0,0);
                }
            } else {
                current.push(b);
            }
        }
        if current.len > 0 {
            var sf: u8[..1024] = [];
            var df: u8[..1024] = [];
            sf.resize(0,0); sf.append(s); if s.len>0 && s[s.len-1]!='/' { sf.push('/'); } sf.append(current);
            df.resize(0,0); df.append(d); if d.len>0 && d[d.len-1]!='/' { df.push('/'); } df.append(current);
            if !copy_entry_or_dir(sf, df, srcs, dsts) { return false; }
        }
    }
    return true;
}

fn copy_path(src: const u8[:], dst: const u8[:]) -> bool {
    let flags = fb_lstat_flags(src);
    if flags == 0 { return false; }
    if (flags & 4) != 0 { return fb_copy_symlink(src, dst) != 0; }
    if (flags & 2) != 0 { return copy_dir(src, dst); }
    return copy_file(src, dst);
}

fn remove_recursive(path: const u8[:]) -> bool {
    let root_flags = fb_lstat_flags(path);
    if root_flags == 0 { return false; }
    // A symlink (even to a directory) is removed as a link, never followed.
    if (root_flags & 4) != 0 { return delete_file(path); }
    if (root_flags & 2) == 0 { return delete_file(path); }

    var stack: u8[..1024][>..] = [];
    var dirs: u8[..1024][>..] = [];
    var p0: u8[..1024] = [];
    p0.resize(0,0); p0.append(path);
    stack.push(p0);
    var ok = true;
    while stack.len > 0 {
        var d = stack[stack.len-1];
        stack.pop();
        dirs.push(d);
        var names: u8[>..] = [];
        if !list_dir(d, names) { ok = false; continue; }
        var current: u8[>..] = [];
        for b in names {
            if b == '\n' {
                if current.len > 0 {
                    var full: u8[..1024] = [];
                    full.resize(0,0); full.append(d); if d.len>0 && d[d.len-1]!='/' { full.push('/'); } full.append(current);
                    let flags = fb_lstat_flags(full);
                    if flags != 0 {
                        if (flags & 4) != 0 || (flags & 2) == 0 {
                            if !delete_file(full) { ok = false; }
                        } else {
                            var f2: u8[..1024] = [];
                            f2.resize(0,0); f2.append(full);
                            stack.push(f2);
                        }
                    }
                    current.resize(0,0);
                }
            } else {
                current.push(b);
            }
        }
        if current.len > 0 {
            var full: u8[..1024] = [];
            full.resize(0,0); full.append(d); if d.len>0 && d[d.len-1]!='/' { full.push('/'); } full.append(current);
            let flags = fb_lstat_flags(full);
            if flags != 0 {
                if (flags & 4) != 0 || (flags & 2) == 0 {
                    if !delete_file(full) { ok = false; }
                } else {
                    var f2: u8[..1024] = [];
                    f2.resize(0,0); f2.append(full);
                    stack.push(f2);
                }
            }
        }
    }
    // Delete directories deepest-first (preorder reversed).
    var i = dirs.len;
    while i > 0 {
        i -= 1;
        if !delete_dir(dirs[i]) { ok = false; }
    }
    return ok;
}

fn move_path(src: const u8[:], dst: const u8[:]) -> bool {
    if rename_file(src, dst) { return true; }
    if copy_path(src, dst) {
        return remove_recursive(src);
    }
    return false;
}
