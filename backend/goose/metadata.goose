namespace metadata;

import std;
import os;
import json;

var starred: u8[..1024][>..];
var recent: u8[..1024][>..];
var bookmark_names: u8[..128][>..];
var bookmark_paths: u8[..1024][>..];
var folder_view_paths: u8[..1024][>..];
var folder_view_values: u8[..256][>..];

fn home_dir() -> u8[>..] {
    var out: u8[>..] = [];
    if !env("HOME", out) { out.append("/tmp"); }
    return out;
}

fn path_of(name: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    out.append(home_dir());
    out.append("/.config/sucuri/");
    out.append(name);
    return out;
}

fn load_string_array(path: const u8[:], out: u8[..1024][>..]&) {
    var data: u8[>..] = [];
    if !read_file(path, data) { return; }
    var r = json::reader(data);
    var scratch: u8[>..] = [];
    if json::peek(r) != '[' { return; }
    json::each_element(r) {
        var s = json::read_string(r, scratch);
        var p: u8[..1024] = [];
        p.resize(0, 0);
        p.append(s);
        out.push(p);
    };
}

fn save_string_array(path: const u8[:], arr: u8[..1024][>..]) {
    var out: u8[>..] = [];
    out.append("[");
    for i in arr.len {
        if i > 0 { out.append(","); }
        json::format_string(out, arr[i]);
    }
    out.append("]");
    write_file_atomic(path, out);
}

fn load_bookmarks() {
    bookmark_names.resize(0, default<u8[..128]>());
    bookmark_paths.resize(0, default<u8[..1024]>());
    var data: u8[>..] = [];
    let p = path_of("bookmarks.json");
    if !read_file(p, data) { return; }
    var r = json::reader(data);
    var scratch: u8[>..] = [];
    if json::peek(r) != '[' { return; }
    json::each_element(r) {
        if json::peek(r) != '{' { json::skip_value(r); return; }
        r.pos++;
        var name: u8[..128] = [];
        var pathv: u8[..1024] = [];
        var have = false;
        if json::peek(r) != '}' {
            loop {
                if json::peek(r) != '"' { json::skip_value(r); break; }
                var start = r.pos + 1;
                var end, escaped = json::scan_string(r.text, start);
                if end < 0 { json::fail(r, "bad string"); break; }
                r.pos = end + 1;
                if json::peek(r) != ':' { json::fail(r, "expected ':'"); break; }
                r.pos++;
                var key = r.text[start..end];
                if key == "name" {
                    var s = json::read_string(r, scratch);
                    name.resize(0, 0); name.append(s);
                } else if key == "path" {
                    var s = json::read_string(r, scratch);
                    pathv.resize(0, 0); pathv.append(s);
                    have = true;
                } else {
                    json::skip_value(r);
                }
                var c = json::peek(r);
                if c == ',' { r.pos++; continue; }
                if c == '}' { r.pos++; break; }
                json::fail(r, "expected ',' or '}'"); break;
            }
        } else {
            r.pos++;
        }
        if have {
            bookmark_names.push(name);
            bookmark_paths.push(pathv);
        }
    };
}

// --- GTK bookmarks interop (PySide/Rust canonical store) -------------------
// PySide and the Rust workers keep bookmarks in $XDG_CONFIG_HOME/gtk-3.0/
// bookmarks (GTK format); bookmarks.json here is a Goose-local mirror.
// Loading merges GTK entries not already present; syncing rewrites the GTK
// file preserving foreign lines verbatim (tracked via bookmarks-synced.txt),
// mirroring fallback _sysinfo_bookmarks.sync_bookmarks_to_file.

fn config_base_dir() -> u8[>..] {
    var out: u8[>..] = [];
    if !env("XDG_CONFIG_HOME", out) {
        out.append(home_dir());
        out.append("/.config");
    }
    return out;
}

fn gtk_bookmarks_path() -> u8[>..] {
    var out = config_base_dir();
    out.append("/gtk-3.0/bookmarks");
    return out;
}

fn hex_val(b: u8) -> i64 {
    if (b >= '0' && b <= '9') { return (b - '0') as i64; }
    if (b >= 'A' && b <= 'F') { return (b - 'A' + 10) as i64; }
    if (b >= 'a' && b <= 'f') { return (b - 'a' + 10) as i64; }
    return -1;
}

fn percent_decode(s: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    var i: i64 = 0;
    while (i < s.len) {
        let b = s[i];
        if (b == '%' && i + 2 < s.len) {
            let hi = hex_val(s[i + 1]);
            let lo = hex_val(s[i + 2]);
            if (hi >= 0 && lo >= 0) {
                out.push(((hi << 4) | lo) as! u8);
                i += 3;
                continue;
            }
        }
        out.push(b);
        i += 1;
    }
    return out;
}

fn percent_encode_path(s: const u8[:]) -> u8[>..] {
    // Mirrors PySide percent_encode_path: UTF-8 byte-wise, safe="/-._~".
    var out: u8[>..] = [];
    for b in s {
        let safe = (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
            b == '/' || b == '-' || b == '.' || b == '_' || b == '~';
        if (safe) {
            out.push(b);
        } else {
            let hexd: const u8[:] = "0123456789ABCDEF";
            out.push('%');
            out.push(hexd[b >> 4]);
            out.push(hexd[b & 15]);
        }
    }
    return out;
}

fn trim_slice(s: const u8[:]) -> u8[>..] {
    var a: i64 = 0;
    var z: i64 = s.len;
    while (a < z && (s[a] == ' ' || s[a] == '\t' || s[a] == '\r')) { a += 1; }
    while (z > a && (s[z - 1] == ' ' || s[z - 1] == '\t' || s[z - 1] == '\r' || s[z - 1] == '\n')) { z -= 1; }
    var out: u8[>..] = [];
    var i = a;
    while (i < z) { out.push(s[i]); i += 1; }
    return out;
}

fn contains_substr(s: const u8[:], needle: const u8[:]) -> bool {
    if (needle.len == 0) { return true; }
    if (s.len < needle.len) { return false; }
    var i: i64 = 0;
    while (i + needle.len <= s.len) {
        var j: i64 = 0;
        var matched = true;
        while (j < needle.len) {
            if (s[i + j] != needle[j]) { matched = false; break; }
            j += 1;
        }
        if (matched) { return true; }
        i += 1;
    }
    return false;
}

// Parse one GTK bookmarks line -> (path, label, ok). Mirrors PySide
// _parse_bookmark_line: first token is the URI/path, rest is the label.
fn gtk_parse_line(line_in: const u8[:]) -> u8[>..], u8[>..], bool {
    var empty: u8[>..] = [];
    let t = trim_slice(line_in);
    if (t.len == 0 || t[0] == '#') { return empty, empty, false; }
    var sp: i64 = -1;
    var i: i64 = 0;
    while (i < t.len) {
        if (t[i] == ' ') { sp = i; break; }
        i += 1;
    }
    var uri: u8[>..] = [];
    var label: u8[>..] = [];
    if (sp < 0) {
        uri.append(t);
    } else {
        var j: i64 = 0;
        while (j < sp) { uri.push(t[j]); j += 1; }
        label = trim_slice(t[sp + 1..]);
    }
    let valid = contains_substr(uri, "://") || (uri.len > 0 && uri[0] == '/');
    if (!valid) { return empty, empty, false; }
    var path: u8[>..] = [];
    if (uri.len >= 7 && uri[0] == 'f' && uri[1] == 'i' && uri[2] == 'l' && uri[3] == 'e' && uri[4] == ':' && uri[5] == '/' && uri[6] == '/') {
        path = percent_decode(uri[7..]);
    } else {
        path.append(uri);
    }
    return path, label, true;
}

fn bookmark_path_index(path: const u8[:]) -> i64 {
    for i in bookmark_paths.len {
        if (path_equal(bookmark_paths[i], path)) { return i as i64; }
    }
    return -1;
}

fn push_bookmark(label: const u8[:], path: const u8[:]) {
    var n: u8[..128] = [];
    n.resize(0, 0);
    var i: i64 = 0;
    while (i < label.len && i < 127) { n.push(label[i]); i += 1; }
    var p: u8[..1024] = [];
    p.resize(0, 0);
    p.append(path);
    bookmark_names.push(n);
    bookmark_paths.push(p);
}

fn load_bookmarks_gtk() {
    var data: u8[>..] = [];
    if !read_file(gtk_bookmarks_path(), data) { return; }
    var line: u8[>..] = [];
    var idx: i64 = 0;
    while (idx <= data.len) {
        let b = if (idx < data.len) { data[idx] } else { '\n' as u8 };
        if (b == '\n') {
            if (line.len > 0) {
                let path, label, ok = gtk_parse_line(line);
                if (ok && bookmark_path_index(path) < 0) { push_bookmark(label, path); }
                line.resize(0, 0);
            }
        } else {
            line.push(b);
        }
        idx += 1;
    }
}

fn sync_bookmarks_to_gtk() {
    // Drop set: sidecar paths + current paths (PySide algorithm).
    var drop: u8[..1024][>..] = [];
    var state: u8[>..] = [];
    if (read_file(path_of("bookmarks-synced.txt"), state)) {
        var cur: u8[>..] = [];
        for b in state {
            if (b == '\n') {
                if (cur.len > 0) {
                    var p: u8[..1024] = [];
                    p.resize(0, 0); p.append(cur);
                    drop.push(p);
                    cur.resize(0, 0);
                }
            } else { cur.push(b); }
        }
        if (cur.len > 0) {
            var p: u8[..1024] = [];
            p.resize(0, 0); p.append(cur);
            drop.push(p);
        }
    }
    for i in bookmark_paths.len {
        var seen = false;
        for d in drop { if (path_equal(d, bookmark_paths[i])) { seen = true; } }
        if (!seen) { drop.push(bookmark_paths[i]); }
    }
    let gtk_path = gtk_bookmarks_path();
    var old_content: u8[>..] = [];
    read_file(gtk_path, old_content);
    var body: u8[>..] = [];
    if (old_content.len > 0) {
        var line: u8[>..] = [];
        var idx: i64 = 0;
        while (idx <= old_content.len) {
            let b = if (idx < old_content.len) { old_content[idx] } else { '\n' as u8 };
            if (b == '\n') {
                let t = trim_slice(line);
                if (t.len > 0) {
                    let path, _label, ok = gtk_parse_line(line);
                    var is_drop = false;
                    if (ok) {
                        for d in drop { if (path_equal(d, path)) { is_drop = true; } }
                    }
                    if (!is_drop) {
                        body.append(line);
                        body.push('\n');
                    }
                }
                line.resize(0, 0);
            } else { line.push(b); }
            idx += 1;
        }
    }
    for i in bookmark_paths.len {
        body.append("file://");
        body.append(percent_encode_path(bookmark_paths[i]));
        var clean: u8[>..] = [];
        for b in bookmark_names[i] {
            clean.push(if (b == '\n' || b == '\r') { ' ' as u8 } else { b });
        }
        let clean_t = trim_slice(clean);
        if (clean_t.len > 0) {
            body.push(' ');
            body.append(clean_t);
        }
        body.push('\n');
    }
    var new_state: u8[>..] = [];
    for i in bookmark_paths.len {
        new_state.append(bookmark_paths[i]);
        new_state.push('\n');
    }
    var old_state: u8[>..] = [];
    read_file(path_of("bookmarks-synced.txt"), old_state);
    if (path_equal(body, old_content) && path_equal(new_state, old_state)) { return; }
    var gtk_dir = config_base_dir();
    gtk_dir.append("/gtk-3.0");
    make_dir(gtk_dir);
    if (!write_file_atomic(gtk_path, body)) { return; }
    if (!path_equal(new_state, old_state)) {
        write_file_atomic(path_of("bookmarks-synced.txt"), new_state);
    }
}

fn save_bookmarks() {
    var out: u8[>..] = [];
    out.append("[");
    for i in bookmark_names.len {
        if i > 0 { out.append(","); }
        out.append("{");
        json::format_key(out, "name"); json::format_string(out, bookmark_names[i]);
        out.append(",");
        json::format_key(out, "path"); json::format_string(out, bookmark_paths[i]);
        out.append("}");
    }
    out.append("]");
    write_file_atomic(path_of("bookmarks.json"), out);
}

fn load_all() {
    starred.resize(0, default<u8[..1024]>());
    recent.resize(0, default<u8[..1024]>());
    load_string_array(path_of("starred.json"), starred);
    load_string_array(path_of("recent.json"), recent);
    load_bookmarks();
    load_bookmarks_gtk();
    load_folder_views();
}

fn save_starred() { save_string_array(path_of("starred.json"), copy(starred)); }
fn save_recent() { save_string_array(path_of("recent.json"), copy(recent)); }

fn is_starred(path: const u8[:]) -> bool {
    for i in starred.len {
        if path_equal(starred[i], path) { return true; }
    }
    return false;
}

fn set_starred(path: const u8[:], value: bool) {
    // remove existing
    var newlist: u8[..1024][>..] = [];
    for i in starred.len {
        if !path_equal(starred[i], path) { newlist.push(starred[i]); }
    }
    if value {
        var p: u8[..1024] = [];
        p.resize(0, 0);
        p.append(path);
        newlist.push(p);
    }
    starred = copy(newlist);
    save_starred();
}

fn path_equal(a: const u8[:], b: const u8[:]) -> bool {
    if a.len != b.len { return false; }
    for i in a.len { if a[i] != b[i] { return false; } }
    return true;
}

fn remove_recent(path: const u8[:]) {
    var newlist: u8[..1024][>..] = [];
    for i in recent.len {
        if !path_equal(recent[i], path) { newlist.push(recent[i]); }
    }
    recent = copy(newlist);
    save_recent();
}

fn add_recent(path: const u8[:]) {
    // remove existing
    var newlist: u8[..1024][>..] = [];
    for i in recent.len {
        if !path_equal(recent[i], path) { newlist.push(recent[i]); }
    }
    var p: u8[..1024] = [];
    p.resize(0, 0);
    p.append(path);
    newlist.push(p);
    // cap to 50
    if newlist.len > 50 {
        var capped: u8[..1024][>..] = [];
        for i in 50 { capped.push(newlist[newlist.len - 50 + i]); }
        newlist = copy(capped);
    }
    recent = copy(newlist);
    save_recent();
}

fn starred_list() -> u8[..1024][>..] { return copy(starred); }
fn recent_list() -> u8[..1024][>..] { return copy(recent); }

fn add_bookmark(name: const u8[:], path: const u8[:]) {
    var n: u8[..128] = [];
    n.resize(0, 0); n.append(name);
    var p: u8[..1024] = [];
    p.resize(0, 0); p.append(path);
    bookmark_names.push(n);
    bookmark_paths.push(p);
    save_bookmarks();
}

fn remove_bookmark(index: i64) {
    if index < 0 || index >= bookmark_names.len { return; }
    var nn: u8[..128][>..] = [];
    var np: u8[..1024][>..] = [];
    for i in bookmark_names.len {
        if i != index {
            nn.push(bookmark_names[i]);
            np.push(bookmark_paths[i]);
        }
    }
    bookmark_names = copy(nn);
    bookmark_paths = copy(np);
    save_bookmarks();
}
fn load_folder_views() {
    folder_view_paths.resize(0, default<u8[..1024]>());
    folder_view_values.resize(0, default<u8[..256]>());
    var data: u8[>..] = [];
    if !read_file(path_of("folderViews.json"), data) { return; }
    var r = json::reader(data);
    var scratch: u8[>..] = [];
    if json::peek(r) != '[' { return; }
    json::each_element(r) {
        if json::peek(r) != '{' { json::skip_value(r); return; }
        r.pos++;
        var p: u8[..1024] = [];
        var v: u8[..256] = [];
        var have = false;
        if json::peek(r) != '}' {
            loop {
                if json::peek(r) != '"' { json::skip_value(r); break; }
                var start = r.pos + 1;
                var end, escaped = json::scan_string(r.text, start);
                if end < 0 { json::fail(r, "bad string"); break; }
                r.pos = end + 1;
                if json::peek(r) != ':' { json::fail(r, "expected ':'"); break; }
                r.pos++;
                var key = r.text[start..end];
                if key == "path" {
                    var s = json::read_string(r, scratch);
                    p.resize(0, 0); p.append(s);
                    have = true;
                } else if key == "value" {
                    var s = json::read_string(r, scratch);
                    v.resize(0, 0); v.append(s);
                } else {
                    json::skip_value(r);
                }
                var c = json::peek(r);
                if c == ',' { r.pos++; continue; }
                if c == '}' { r.pos++; break; }
                json::fail(r, "expected ',' or '}'"); break;
            }
        } else {
            r.pos++;
        }
        if have {
            folder_view_paths.push(p);
            folder_view_values.push(v);
        }
    };
}

fn save_folder_views() {
    var out: u8[>..] = [];
    out.append("[");
    for i in folder_view_paths.len {
        if i > 0 { out.append(","); }
        out.append("{");
        json::format_key(out, "path"); json::format_string(out, folder_view_paths[i]); out.append(",");
        json::format_key(out, "value"); json::format_string(out, folder_view_values[i]);
        out.append("}");
    }
    out.append("]");
    write_file_atomic(path_of("folderViews.json"), out);
}

fn get_folder_view(path: const u8[:]) -> u8[>..] {
    for i in folder_view_paths.len {
        if path_equal(folder_view_paths[i], path) {
            var out: u8[>..] = [];
            out.append(folder_view_values[i]);
            return out;
        }
    }
    var out: u8[>..] = [];
    return out;
}

fn set_folder_view(path: const u8[:], value: const u8[:]) {
    var found = -1;
    for i in folder_view_paths.len {
        if path_equal(folder_view_paths[i], path) { found = i; }
    }
    if found >= 0 {
        folder_view_values[found].resize(0, 0);
        folder_view_values[found].append(value);
    } else {
        var p: u8[..1024] = [];
        p.resize(0, 0); p.append(path);
        var v: u8[..256] = [];
        v.resize(0, 0); v.append(value);
        folder_view_paths.push(p);
        folder_view_values.push(v);
    }
    save_folder_views();
}
