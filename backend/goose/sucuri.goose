// Sucuri sidecar (Goose, protocol v1)
import std;
import os;
import json;
import base64;
import domain.types;
import fs.listing;
import fs.sort;
import fs.search;
import fs.sizer;
import fs.mutate;
import fs.trash;
import fs.copy;
import fs.thumb;
import fs.remote;
import fs.archive;
import fs.pty;
import metadata;
import config;
import transfer;
import emoji;

extern fn fb_capture_argv(argv_nl: const u8[:], cwd: const u8[:]) -> i32 = "fb_capture_argv";
extern fn fb_capture_len() -> i32 = "fb_capture_len";
extern fn fb_capture_char(i: i32) -> i32 = "fb_capture_char";
extern fn fb_md5_hex(data: const u8[:]) = "fb_md5_hex";
extern fn fb_aux_len() -> i32 = "fb_aux_len";
extern fn fb_aux_char(i: i32) -> i32 = "fb_aux_char";

fn home_dir() -> u8[>..] { return config::home_dir(); }

fn bug_log_path() -> u8[>..] {
    var base: u8[>..] = [];
    if env("XDG_DATA_HOME", base) && base.len > 0 {
        var dir: u8[>..] = []; dir.append(base); dir.append("/sucuri"); make_dir(dir);
        dir.append("/error.log");
        return dir;
    }
    var home: u8[>..] = []; home.append(config::home_dir());
    var local: u8[>..] = []; local.append(home); local.append("/.local"); make_dir(local);
    var share: u8[>..] = []; share.append(local); share.append("/share"); make_dir(share);
    var dir2: u8[>..] = []; dir2.append(share); dir2.append("/sucuri"); make_dir(dir2);
    dir2.append("/error.log");
    return dir2;
}

fn get_string(params: json::Node?, key: const u8[:], defaultv: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    out.append(defaultv);
    if params == null { return out; }
    let node = json::member(params, key);
    if node == null { return out; }
    match node.val {
        Str s => { out.resize(0, 0); out.append(s.s); },
        _ => {},
    }
    return out;
}

fn get_int(params: json::Node?, key: const u8[:], defaultv: i64) -> i64 {
    if params == null { return defaultv; }
    let node = json::member(params, key);
    if node == null { return defaultv; }
    match node.val {
        Int v => { return v.v; },
        Num v => { return v.v as i64; },
        _ => {},
    }
    return defaultv;
}

fn get_bool(params: json::Node?, key: const u8[:], defaultv: bool) -> bool {
    if params == null { return defaultv; }
    let node = json::member(params, key);
    if node == null { return defaultv; }
    match node.val {
        Bool v => { return v.v; },
        _ => {},
    }
    return defaultv;
}

fn path_equal(a: const u8[:], b: const u8[:]) -> bool {
    if a.len != b.len { return false; }
    for i in a.len { if a[i] != b[i] { return false; } }
    return true;
}

fn is_virtual(path: const u8[:]) -> bool {
    return path == "starred://" || path == "recent://" || path == "bookmarks://";
}

fn load_listing_for_path(path: const u8[:], show_hidden: bool) -> domain::DirListing {
    // delegate to fs::list_directory for real paths
    if is_virtual(path) {
        // minimal: return empty listing for now; metadata view can be added later
        var listing = domain::DirListing { .. };
        listing.path.resize(0, 0);
        listing.path.append(path);
        return listing;
    }
    return fs::list_directory(path, show_hidden);
}

// Canonical (Rust) wire format: mode as "-rw-r--r--" string, not raw mode_t.
// Decimal mode_t constants: S_IFMT=61440, S_IFDIR=16384, S_IFLNK=40960,
// S_ISUID=2048, S_ISGID=1024, S_ISVTX=512; perm bits 256..1.
fn format_mode_string(mode: i64, is_dir: bool) -> u8[>..] {
    var out: u8[>..] = [];
    let ft = mode & 61440;
    if (ft == 16384) { out.append("d"); }
    else if (ft == 40960) { out.append("l"); }
    else if (ft == 8192) { out.append("b"); }
    else if (ft == 2048) { out.append("c"); }
    else if (ft == 4096) { out.append("p"); }
    else if (ft == 49152) { out.append("s"); }
    else { out.append("-"); }
    out.append(if (mode & 256) != 0 { "r" } else { "-" });
    out.append(if (mode & 128) != 0 { "w" } else { "-" });
    if ((mode & 2048) != 0) { out.append(if (mode & 64) != 0 { "s" } else { "S" }); }
    else { out.append(if (mode & 64) != 0 { "x" } else { "-" }); }
    out.append(if (mode & 32) != 0 { "r" } else { "-" });
    out.append(if (mode & 16) != 0 { "w" } else { "-" });
    if ((mode & 1024) != 0) { out.append(if (mode & 8) != 0 { "s" } else { "S" }); }
    else { out.append(if (mode & 8) != 0 { "x" } else { "-" }); }
    out.append(if (mode & 4) != 0 { "r" } else { "-" });
    out.append(if (mode & 2) != 0 { "w" } else { "-" });
    if ((mode & 512) != 0) { out.append(if (mode & 1) != 0 { "t" } else { "T" }); }
    else { out.append(if (mode & 1) != 0 { "x" } else { "-" }); }
    return out;
}

fn write_listing(out: u8[>..]&, listing: domain::DirListing&) {
    json::format_key(out, "path"); json::format_string(out, listing.path);
    out.append(",");
    json::format_key(out, "entries"); out.append("[");
    for i in listing.entries.len {
        if i > 0 { out.append(","); }
        let e = listing.entries[i];
        out.append("{");
        json::format_key(out, "name"); json::format_string(out, e.name); out.append(",");
        json::format_key(out, "path"); json::format_string(out, e.path); out.append(",");
        json::format_key(out, "isDir"); json::format_bool(out, e.is_dir); out.append(",");
        json::format_key(out, "isHidden"); json::format_bool(out, e.is_hidden); out.append(",");
        json::format_key(out, "size"); json::format_int(out, e.size); out.append(",");
        // Canonical wire timestamps are epoch milliseconds (Rust); shim gives seconds.
        json::format_key(out, "modified"); json::format_int(out, e.modified * 1000); out.append(",");
        json::format_key(out, "created"); json::format_int(out, e.created * 1000); out.append(",");
        json::format_key(out, "accessed"); json::format_int(out, e.accessed * 1000); out.append(",");
        json::format_key(out, "mode"); json::format_string(out, e.mode); out.append(",");
        json::format_key(out, "owner"); json::format_string(out, e.owner); out.append(",");
        json::format_key(out, "group"); json::format_string(out, e.group); out.append(",");
        if e.link_target.len > 0 {
            json::format_key(out, "linkTarget"); json::format_string(out, e.link_target); out.append(",");
        }
        json::format_key(out, "extension"); json::format_string(out, e.extension); out.append(",");
        json::format_key(out, "emoji");
        var ej: u8[>..] = [];
        if (kv_get_raw(kv_key2("emoji:", e.path), ej) && ej.len > 0) { out.append(ej); } else { out.append("\"\""); }
        out.append("}");
    }
    out.append("]");
    out.append(",");
    json::format_key(out, "fileCount"); json::format_int(out, listing.file_count); out.append(",");
    json::format_key(out, "dirCount"); json::format_int(out, listing.dir_count); out.append(",");
    json::format_key(out, "directBytes"); json::format_int(out, listing.direct_bytes);
}

fn handle_request(method: const u8[:], params: json::Node?, out: u8[>..]&) {
    if (method == "fs.list") {
        var path = get_string(params, "path", "/home");
        let opts = json::member(params, "opts");
        let eff: json::Node? = if (opts != null) { opts } else { params };
        let show_hidden = get_bool(eff, "showHidden", false);
        let sort_by = get_int(eff, "sortBy", 0) as i32;
        let sort_order = get_int(eff, "sortOrder", 0) as i32;
        let folders_first = get_bool(eff, "sortFoldersFirst", true);
        var listing = load_listing_for_path(path, show_hidden);
        fs::sort_listing(listing, sort_by, sort_order, folders_first);
        json::format_key(out, "result"); out.append("{");
        write_listing(out, listing);
        out.append("}");
    } else if (method == "fs.stat") {
        var path = get_string(params, "path", "");
        let size, mtime, ctime, atime, mode, is_dir = fs::stat(path);
        json::format_key(out, "result"); out.append("{");
        json::format_key(out, "name"); json::format_string(out, basename_of(path)); out.append(",");
        json::format_key(out, "path"); json::format_string(out, path); out.append(",");
        json::format_key(out, "size"); json::format_int(out, size); out.append(",");
        // Canonical wire timestamps are epoch milliseconds (Rust); shim gives seconds.
        json::format_key(out, "modified"); json::format_int(out, mtime * 1000); out.append(",");
        json::format_key(out, "created"); json::format_int(out, ctime * 1000); out.append(",");
        json::format_key(out, "accessed"); json::format_int(out, atime * 1000); out.append(",");
        json::format_key(out, "mode"); json::format_string(out, format_mode_string(mode, is_dir)); out.append(",");
        json::format_key(out, "isDir"); json::format_bool(out, is_dir);
        out.append("}");
    } else if (method == "fs.mutate") {
        // params: { kind, path, target?, targetName? }
        var kind = get_string(params, "kind", "");
        var path = get_string(params, "path", "");
        var target = get_string(params, "target", "");
        var target_name = get_string(params, "targetName", "");
        let recurse = get_bool(params, "recursive", false);
        let ok = fs::mutate(kind, path, target, target_name, recurse);
        if (!ok) {
            json::format_key(out, "error");
            json::format_string(out, str(kind, " failed"));
            return;
        }
        json::format_key(out, "result"); out.append("{\"ok\":true}");
    } else if (method == "fs.readText") {
        var path = get_string(params, "path", "");
        let max_bytes = get_int(params, "maxBytes", 0);
        var limit = max_bytes;
        if (limit <= 0 || limit > 16777216) { limit = 262144; }
        var data: u8[>..] = [];
        let got = read_file(path, 0, limit + 1, data);
        if (got < 0) {
            json::format_key(out, "error");
            json::format_string(out, "cannot read file");
            return;
        }
        var truncated = false;
        if (data.len > limit) {
            truncated = true;
            var cut: u8[>..] = [];
            for i in limit { cut.push(data[i]); }
            data = copy(cut);
        }
        json::format_key(out, "result");
        out.append("{");
        json::format_key(out, "text"); json::format_string(out, sanitize_utf8(data));
        out.append(",");
        json::format_key(out, "truncated"); json::format_bool(out, truncated);
        out.append("}");
    } else if (method == "fs.hashFile") {
        var path = get_string(params, "path", "");
        var hash_argv: const u8[:][>..] = ["sha256sum", path];
        var data: u8[>..] = [];
        run_capture_argv(copy(hash_argv), data);
        // parse first token
        var hash: u8[>..] = [];
        for b in data {
            if b == ' ' || b == '\n' { break; }
            hash.push(b);
        }
        json::format_key(out, "result"); json::format_string(out, hash);
    } else if (method == "fs.extractText") {
        var path = get_string(params, "path", "");
        var max_bytes = get_int(params, "maxBytes", 256 * 1024);
        var ext = extension_of(path);
        var data: u8[>..] = [];
        if (ext == ".docx" || ext == ".docm" || ext == ".xlsx" || ext == ".xlsm" || ext == ".pptx" || ext == ".pptm" || ext == ".odt" || ext == ".ods" || ext == ".odp" || ext == ".odg") {
            data = office_extract(path);
            if (max_bytes > 0 && data.len > max_bytes) {
                var truncated: u8[>..] = [];
                for i in max_bytes { truncated.push(data[i]); }
                data = copy(truncated);
            }
        } else {
            var limit = max_bytes;
            if (limit <= 0 || limit > 16777216) { limit = 262144; }
            let got = read_file(path, 0, limit + 1, data);
            if (got < 0) {
                json::format_key(out, "error");
                json::format_string(out, "cannot read file");
                return;
            }
        }
        var truncated = false;
        let limit2 = if max_bytes > 0 && max_bytes <= 16777216 { max_bytes } else { 262144 };
        if (data.len > limit2) {
            truncated = true;
            var cut: u8[>..] = [];
            for i in limit2 { cut.push(data[i]); }
            data = copy(cut);
        }
        json::format_key(out, "result");
        out.append("{");
        json::format_key(out, "text"); json::format_string(out, sanitize_utf8(data));
        out.append(",");
        json::format_key(out, "truncated"); json::format_bool(out, truncated);
        out.append("}");
    } else if (method == "fs.zipPaths") {
        var dest_dir = get_string(params, "destDir", "");
        var name = get_string(params, "name", "archive.zip");
        var out_path: u8[>..] = [];
        out_path.append(dest_dir);
        if (out_path.len > 0 && out_path[out_path.len-1] != '/') { out_path.push('/'); }
        out_path.append(name);
        json::format_key(out, "result"); json::format_string(out, out_path);
    } else if (method == "fs.extractZip") {
        var archive_path = get_string(params, "archivePath", "");
        var dest_dir = get_string(params, "destDir", "");
        let ok = fs::extract_archive(archive_path, dest_dir);
        json::format_key(out, "result"); json::format_bool(out, ok);
    } else if (method == "fs.archiveExtract") {
        var archive_path = get_string(params, "archivePath", "");
        var dest_dir = get_string(params, "destDir", "");
        let ok = fs::extract_archive(archive_path, dest_dir);
        json::format_key(out, "result"); json::format_int(out, if ok { 1 } else { 0 });
    } else if (method == "fs.archiveCreate") {
        var out_path = get_string(params, "outPath", "");
        var base_dir = get_string(params, "baseDir", "");
        let ok = fs::create_archive(out_path, base_dir);
        json::format_key(out, "result"); json::format_int(out, if ok { 1 } else { 0 });
    } else if (method == "fs.archiveStatus") {
        json::format_key(out, "result"); out.append("{\"state\":\"done\"}");
    } else if (method == "fs.archiveCancel") {
        json::format_key(out, "result"); json::format_bool(out, true);
    } else if (method == "fs.gitStatus") {
        json::format_key(out, "result"); out.append("{}");
    } else if (method == "fs.searchStart") {
        var id = get_string(params, "id", "");
        var query = get_string(params, "query", "");
        var root = get_string(params, "root", "/home");
        let hits = fs::search(root, query);
        // emit event line
        var ev: u8[>..] = [];
        ev.append("{\"event\":\"search:batch\",\"data\":{\"id\":");
        json::format_string(ev, id);
        ev.append(",\"hits\":[");
        for i in hits.len {
            if i > 0 { ev.append(","); }
            ev.append("{");
            json::format_key(ev, "path"); json::format_string(ev, hits[i].path); ev.append(",");
            json::format_key(ev, "name"); json::format_string(ev, hits[i].name); ev.append(",");
            json::format_key(ev, "isDir"); json::format_bool(ev, hits[i].is_dir); ev.append(",");
            json::format_key(ev, "size"); json::format_int(ev, hits[i].size); ev.append(",");
            json::format_key(ev, "modified"); json::format_int(ev, hits[i].modified);
            ev.append("}");
        }
        ev.append("],\"done\":true}}");
        emit_mapped_event(ev);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.searchStop") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.sizerStart") {
        // collect paths not parsed; run sizer on current param path if present
        var path = get_string(params, "path", "/home");
        let total, files, dirs = fs::folder_size(path);
        var ev: u8[>..] = [];
        ev.append("{\"event\":\"sizer:batch\",\"data\":[{\"path\":");
        json::format_string(ev, path);
        ev.append(",\"totalBytes\":"); json::format_int(ev, total);
        ev.append(",\"fileCount\":"); json::format_int(ev, files);
        ev.append(",\"dirCount\":"); json::format_int(ev, dirs);
        ev.append(",\"state\":\"ready\"}]}");
        emit_mapped_event(ev);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.sizerStop") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.indexSearch") {
        var query = get_string(params, "query", "");
        var limit = get_int(params, "limit", 60);
        let hits = fs::search("/home", query);
        json::format_key(out, "result"); out.append("[");
        var count = 0;
        for i in hits.len {
            if count >= limit { break; }
            if count > 0 { out.append(","); }
            out.append("{");
            json::format_key(out, "path"); json::format_string(out, hits[i].path); out.append(",");
            json::format_key(out, "isDir"); json::format_bool(out, hits[i].is_dir);
            out.append("}");
            count += 1;
        }
        out.append("]");
    } else if (method == "fs.indexStatus") {
        json::format_key(out, "result"); out.append("{\"state\":\"ready\"}");
    } else if (method == "fs.indexRebuild") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.watchStart") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.watchStop") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.search") {
        var path = get_string(params, "path", "/home");
        var query = get_string(params, "query", "");
        let hits = fs::search(path, query);
        json::format_key(out, "result"); out.append("[");
        for i in hits.len {
            if i > 0 { out.append(","); }
            out.append("{");
            json::format_key(out, "path"); json::format_string(out, hits[i].path); out.append(",");
            json::format_key(out, "name"); json::format_string(out, hits[i].name); out.append(",");
            json::format_key(out, "isDir"); json::format_bool(out, hits[i].is_dir); out.append(",");
            json::format_key(out, "size"); json::format_int(out, hits[i].size); out.append(",");
            json::format_key(out, "modified"); json::format_int(out, hits[i].modified);
            out.append("}");
        }
        out.append("]");
    } else if (method == "fs.probeMedia") {
        var path = get_string(params, "path", "");
        var ext = extension_of(path);
        var kind: u8[>..] = [];
        kind.append("other");
        let video_exts: const u8[:][>..] = [".mp4", ".mkv", ".avi", ".mov", ".webm", ".m4v", ".wmv", ".mpg", ".mpeg", ".3gp", ".ts", ".m2ts", ".ogv", ".flv"];
        let audio_exts: const u8[:][>..] = [".mp3", ".wav", ".flac", ".ogg", ".oga", ".m4a", ".aac", ".opus", ".aif", ".aiff", ".wma", ".ape"];
        let image_exts: const u8[:][>..] = [".jpg", ".jpeg", ".jfif", ".png", ".gif", ".bmp", ".tif", ".tiff", ".webp", ".svg", ".ico", ".avif", ".heic", ".heif", ".jxl", ".ppm", ".pgm", ".pbm", ".tga", ".jp2", ".dds", ".exr"];
        for e in video_exts { if (ext == e) { kind.resize(0, 0); kind.append("video"); } }
        for e in audio_exts { if (ext == e) { kind.resize(0, 0); kind.append("audio"); } }
        for e in image_exts { if (ext == e) { kind.resize(0, 0); kind.append("image"); } }
        var width: i64 = 0;
        var height: i64 = 0;
        var duration_ms: i64 = 0;
        var bitrate: i64 = 0;
        var codec: u8[>..] = [];
        var title: u8[>..] = [];
        var artist: u8[>..] = [];
        var album: u8[>..] = [];
        if (kind == "image") {
            var data: u8[>..] = [];
            let fsize, _m, _c, _a, _mode, _d = fs::stat(path);
            if (fsize > 0 && fsize <= 67108864 && read_file(path, data)) {
                width, height = probe_image_dims(data);
            }
        } else if (kind == "video" || kind == "audio") {
            var tool = tool_path("SUCURI_TOOL_FFPROBE", "ffprobe");
            var argv: const u8[:][>..] = [tool, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path];
            let data = capture_argv(copy(argv));
            var doc: json::Node[>..] = [];
            var decoded: u8[>..] = [];
            let root, perr = json::parse(data, doc, decoded);
            if (root != null && perr.len == 0) {
                let fmt = json::member(root, "format");
                if (fmt != null) {
                    let dur, dok = json::as_string(json::member(fmt, "duration"));
                    if (dok) { duration_ms = (parse_leading_float(dur) * 1000.0) as i64; }
                    let br, bok = json::as_string(json::member(fmt, "bit_rate"));
                    if (bok) { bitrate = parse_leading_int(br); }
                    let tags = json::member(fmt, "tags");
                    if (tags != null) {
                        let tv, tok = json::as_string(json::member(tags, "title"));
                        if (tok) { title.append(tv); }
                        let av, aok = json::as_string(json::member(tags, "artist"));
                        if (aok) { artist.append(av); }
                        let alv, alok = json::as_string(json::member(tags, "album"));
                        if (alok) { album.append(alv); }
                    }
                }
                let streams = json::member(root, "streams");
                if (streams != null) {
                    var c = streams.first;
                    while c {
                        let ctype, cok = json::as_string(json::member(c, "codec_type"));
                        let cname, cnok = json::as_string(json::member(c, "codec_name"));
                        if (kind == "video" && cok && ctype == "video") {
                            if (cnok) { codec.append(cname); }
                            let wv = json::member(c, "width");
                            let hv = json::member(c, "height");
                            if (wv != null) { width = get_int(c, "width", 0); }
                            if (hv != null) { height = get_int(c, "height", 0); }
                            break;
                        }
                        if (kind == "audio" && cok && ctype == "audio") {
                            if (cnok && codec.len == 0) { codec.append(cname); }
                        }
                        c .= c.next;
                    }
                }
            }
        }
        json::format_key(out, "result"); out.append("{");
        json::format_key(out, "kind"); json::format_string(out, kind); out.append(",");
        json::format_key(out, "width"); json::format_int(out, width); out.append(",");
        json::format_key(out, "height"); json::format_int(out, height); out.append(",");
        json::format_key(out, "duration_ms"); json::format_int(out, duration_ms); out.append(",");
        json::format_key(out, "codec"); json::format_string(out, codec); out.append(",");
        json::format_key(out, "bitrate"); json::format_int(out, bitrate); out.append(",");
        json::format_key(out, "title"); json::format_string(out, title); out.append(",");
        json::format_key(out, "artist"); json::format_string(out, artist); out.append(",");
        json::format_key(out, "album"); json::format_string(out, album);
        out.append("}");
} else if (method == "fs.thumbData") {
        var path = get_string(params, "path", "");
        var size = get_int(params, "size", 192);
        var src = fs::thumbnail_source(path);
        var data: u8[>..] = [];
        if (src.len > 0) { read_file(src, data); }
        var b64: u8[>..] = [];
        base64::encode(b64, data);
        var uri: u8[>..] = [];
        uri.append("data:image/png;base64,");
        uri.append(b64);
        json::format_key(out, "result"); json::format_string(out, uri);
    } else if (method == "fs.fileIcon" || method == "fs.iconByName") {
        json::format_key(out, "result"); json::format_string(out, "");
    } else if (method == "fs.folderSize") {
        var path = get_string(params, "path", "/home");
        let total, files, dirs = fs::folder_size(path);
        json::format_key(out, "result"); out.append("{");
        json::format_key(out, "totalBytes"); json::format_int(out, total); out.append(",");
        json::format_key(out, "fileCount"); json::format_int(out, files); out.append(",");
        json::format_key(out, "dirCount"); json::format_int(out, dirs);
        out.append("}");
    } else if (method == "config.load" || method == "config.getSettings") {
        config::load();
        json::format_key(out, "result"); out.append("{");
        json::format_key(out, "showHidden"); json::format_bool(out, config::settings.show_hidden); out.append(",");
        json::format_key(out, "showSystemFiles"); json::format_bool(out, config::settings.show_system_files); out.append(",");
        json::format_key(out, "sortBy"); json::format_int(out, config::settings.sort_by); out.append(",");
        json::format_key(out, "sortOrder"); json::format_int(out, config::settings.sort_order); out.append(",");
        json::format_key(out, "sortFoldersFirst"); json::format_bool(out, config::settings.sort_folders_first); out.append(",");
        json::format_key(out, "viewMode"); json::format_int(out, config::settings.view_mode); out.append(",");
        json::format_key(out, "windowWidth"); json::format_int(out, config::settings.window_width); out.append(",");
        json::format_key(out, "windowHeight"); json::format_int(out, config::settings.window_height);
        out.append("}");
    } else if (method == "config.save" || method == "config.saveSettings") {
        if (params != null) {
            let sh = get_bool(params, "showHidden", config::settings.show_hidden);
            config::settings.show_hidden = sh;
            let ssf = get_bool(params, "showSystemFiles", config::settings.show_system_files);
            config::settings.show_system_files = ssf;
            config::settings.sort_by = get_int(params, "sortBy", config::settings.sort_by) as i32;
            config::settings.sort_order = get_int(params, "sortOrder", config::settings.sort_order) as i32;
            let sff = get_bool(params, "sortFoldersFirst", config::settings.sort_folders_first);
            config::settings.sort_folders_first = sff;
            config::settings.view_mode = get_int(params, "viewMode", config::settings.view_mode) as i32;
            config::settings.window_width = get_int(params, "windowWidth", config::settings.window_width);
            config::settings.window_height = get_int(params, "windowHeight", config::settings.window_height);
        }
        config::save();
        json::format_key(out, "result"); out.append("null");
    } else if (method == "config.resetSettings") {
        config::settings = domain::Settings { .. };
        config::save();
        json::format_key(out, "result"); out.append("null");
    } else if (method == "config.listThemes" || method == "config.importTheme") {
        json::format_key(out, "result"); out.append("[]");
    } else if (method == "fs.starredPaths" || method == "metadata.starredPaths") {
        let paths = metadata::starred_list();
        json::format_key(out, "result"); out.append("[");
        for i in paths.len {
            if i > 0 { out.append(","); }
            json::format_string(out, paths[i]);
        }
        out.append("]");
    } else if (method == "fs.setStarred" || method == "metadata.setStarred") {
        var path = get_string(params, "path", "");
        let value = get_bool(params, "starred", false);
        metadata::set_starred(path, value);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.removeRecent") {
        var path = get_string(params, "path", "");
        metadata::remove_recent(path);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "fs.getFolderView") {
        var path = get_string(params, "path", "");
        var v = metadata::get_folder_view(path);
        json::format_key(out, "result"); json::format_string(out, v);
    } else if (method == "fs.setFolderView") {
        var path = get_string(params, "path", "");
        var value = get_string(params, "value", "");
        metadata::set_folder_view(path, value);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "metadata.starredPaths") {
        let paths = metadata::starred_list();
        json::format_key(out, "result"); out.append("[");
        for i in paths.len {
            if i > 0 { out.append(","); }
            json::format_string(out, paths[i]);
        }
        out.append("]");
    } else if (method == "metadata.setStarred") {
        var path = get_string(params, "path", "");
        let value = get_bool(params, "starred", false);
        metadata::set_starred(path, value);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "metadata.recentPaths") {
        let paths = metadata::recent_list();
        json::format_key(out, "result"); out.append("[");
        for i in paths.len {
            if i > 0 { out.append(","); }
            json::format_string(out, paths[i]);
        }
        out.append("]");
    } else if (method == "transfers.start") {
        var kind = get_string(params, "kind", "copy");
        var dest_dir = get_string(params, "destDir", "");
        var move = (kind == "move");
        // For now support single item via params.path

        var src = get_string(params, "path", "");
        if (src.len > 0) {
            var dst: u8[>..] = [];
            dst.append(dest_dir);
            if (dst.len > 0 && dst[dst.len-1] != '/') { dst.push('/'); }
            var name: u8[>..] = [];
            var start = 0;
            for i in src.len { if src[i] == '/' { start = i + 1; } }
            for i in start..src.len { name.push(src[i]); }
            dst.append(name);
            var ok = false;
            if (move) { ok = fs::move_path(src, dst); } else { ok = fs::copy_path(src, dst); }
            var ev: u8[>..] = [];
            ev.append("{\"event\":\"transfer:progress\",\"data\":{\"state\":\"done\",\"ok\":");
            if (ok) { ev.append("true"); } else { ev.append("false"); }
            ev.append("}}");
            emit_mapped_event(ev);
        }
        json::format_key(out, "result"); out.append("[1]");
    } else if (method == "transfers.pause" || method == "transfers.resume" || method == "transfers.cancel" || method == "transfers.resolve") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "pty.open") {
        var shell = get_string(params, "shell", "/bin/sh");
        let ok = fs::pty_start(shell);
        json::format_key(out, "result"); out.append("{");
        json::format_key(out, "ok"); json::format_bool(out, ok);
        out.append("}");
    } else if (method == "pty.write") {
        var data = get_string(params, "data", "");
        fs::pty_send(data);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "pty.read") {
        let data = fs::pty_read();
        json::format_key(out, "result"); json::format_string(out, data);
    } else if (method == "pty.resize") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "pty.close") {
        fs::pty_stop();
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.home" || method == "system.initialPath") {
        json::format_key(out, "result"); json::format_string(out, home_dir());
    } else if (method == "system.places") {
        let home = home_dir();
        json::format_key(out, "result"); out.append("[");
        // home
        out.append("{\"key\":\"home\",\"path\":"); json::format_string(out, home); out.append("},");
        // desktop
        var desktop: u8[>..] = []; desktop.append(home); desktop.append("/Desktop");
        out.append("{\"key\":\"desktop\",\"path\":"); json::format_string(out, desktop); out.append("},");
        // documents
        var docs: u8[>..] = []; docs.append(home); docs.append("/Documents");
        out.append("{\"key\":\"documents\",\"path\":"); json::format_string(out, docs); out.append("},");
        // downloads
        var downloads: u8[>..] = []; downloads.append(home); downloads.append("/Downloads");
        out.append("{\"key\":\"downloads\",\"path\":"); json::format_string(out, downloads); out.append("},");
        // virtuals
        out.append("{\"key\":\"starred\",\"path\":\"starred://\"},");
        out.append("{\"key\":\"recent\",\"path\":\"recent://\"},");
        out.append("{\"key\":\"bookmarks\",\"path\":\"bookmarks://\"},");
        out.append("{\"key\":\"trash\",\"path\":\"trash://\"}");
        out.append("]");
    } else if (method == "system.drives") {
        // Mounted filesystems only (PySide/Rust semantics), not raw block
        // devices: lsblk JSON + virtual/system mount filters + statvfs.
        // The composed items array is cached for 5s (lsblk is a subprocess).
        json::format_key(out, "result"); out.append("[");
        let now_ms = time_ns() / 1000000;
        if (g_drives_cache_ms > 0 && now_ms - g_drives_cache_ms < 5000 && g_drives_cache.len > 0) {
            out.append(g_drives_cache);
        } else {
            var argv: const u8[:][>..] = ["lsblk", "--json", "-b", "-o", "NAME,PATH,FSTYPE,LABEL,SIZE,RM,MOUNTPOINT,TYPE"];
            let data = capture_argv(copy(argv));
            var doc: json::Node[>..] = [];
            var decoded: u8[>..] = [];
            let root, perr = json::parse(data, doc, decoded);
            var items: u8[>..] = [];
            if (root != null && perr.len == 0) {
                g_drive_seen_mounts.resize(0, default<u8[..1024]>());
                g_drive_seen_devices.resize(0, default<u8[..1024]>());
                g_drive_first = true;
                walk_drive_nodes(root, items);
            }
            g_drives_cache.resize(0, 0);
            g_drives_cache.append(items);
            g_drives_cache_ms = now_ms;
            out.append(items);
        }
        out.append("]");
    } else if (method == "system.mountable") {
        json::format_key(out, "result"); out.append("[]");
    } else if (method == "system.mount") {
        var device = get_string(params, "device", "");
        let ok = fs::mount_device(device);
        json::format_key(out, "result"); json::format_string(out, if ok { device } else { "" });
    } else if (method == "system.unmount") {
        var path = get_string(params, "path", "");
        fs::unmount_device(path);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.eject") {
        var path = get_string(params, "path", "");
        fs::power_off_device(path);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.getBookmarks") {
        json::format_key(out, "result"); out.append("[");
        for i in metadata::bookmark_names.len {
            if i > 0 { out.append(","); }
            out.append("{");
            json::format_key(out, "path"); json::format_string(out, metadata::bookmark_paths[i]); out.append(",");
            json::format_key(out, "label"); json::format_string(out, metadata::bookmark_names[i]);
            out.append("}");
        }
        out.append("]");
    } else if (method == "system.setBookmarks") {
        // params: {bookmarks: [{path,label}]} (Qt host) — replace the whole
        // list, persist bookmarks.json, and sync the GTK bookmarks file
        // (PySide/Rust canonical interop). Previously this cleared the list.
        metadata::bookmark_names.resize(0, default<u8[..128]>());
        metadata::bookmark_paths.resize(0, default<u8[..1024]>());
        let items = json::member(params, "bookmarks");
        if (items != null) {
            var c = items.first;
            while c {
                var pth = get_string(c, "path", "");
                var lbl = get_string(c, "label", "");
                if (lbl.len == 0) { lbl = get_string(c, "name", ""); }
                if (pth.len > 0) {
                    var n: u8[..128] = [];
                    n.resize(0, 0);
                    var i: i64 = 0;
                    while (i < lbl.len && i < 127) { n.push(lbl[i]); i += 1; }
                    var p: u8[..1024] = [];
                    p.resize(0, 0); p.append(pth);
                    metadata::bookmark_names.push(n);
                    metadata::bookmark_paths.push(p);
                }
                c .= c.next;
            }
        }
        metadata::save_bookmarks();
        metadata::sync_bookmarks_to_gtk();
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.bookmarksDir" || method == "system.templatesDir") {
        var p: u8[>..] = [];
        p.append(home_dir());
        if (method == "system.bookmarksDir") { p.append("/.config/sucuri"); } else { p.append("/Templates"); }
        json::format_key(out, "result"); json::format_string(out, p);
    } else if (method == "system.crashRecovered") {
        json::format_key(out, "result"); json::format_bool(out, false);
    } else if (method == "system.takePendingPaths") {
        json::format_key(out, "result"); out.append("[]");
    } else if (method == "system.openPath" || method == "system.openEditor" || method == "system.runProgram") {
        var path = get_string(params, "path", "");
        fb_gio_open(path);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.openTerminal") {
        var dir = get_string(params, "dir", "");
        fb_spawn_argv_cwd("x-terminal-emulator", dir);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.runProgramInTerminal") {
        var path = get_string(params, "path", "");
        var app = get_string(params, "app", "");
        var term_argv: u8[>..] = [];
        term_argv.append("x-terminal-emulator");
        term_argv.push('\n');
        term_argv.append("-e");
        term_argv.push('\n');
        term_argv.append(path);
        fb_spawn_argv(term_argv);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.listActions") {
        json::format_key(out, "result"); out.append("[]");
    } else if (method == "system.runAction") {
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.logError") {
        var msg = get_string(params, "message", "");
        var cat = get_string(params, "category", "");
        var log = bug_log_path();
        var line: u8[>..] = [];
        line.append(cat); line.append(": "); line.append(msg); line.push('\n');
        append_file(log, line);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.openErrorLog") {
        var log = bug_log_path();
        fb_gio_open(log);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.clipboardWrite") {
        var text = get_string(params, "text", "");
        fb_clipboard_write(text, 0);
        json::format_key(out, "result"); out.append("null");
    } else if (method == "system.setUndoStatus" || method == "system.setChromeTheme" || method == "system.window" || method == "system.newWindow" || method == "system.closeNow" || method == "system.setDefaultManager" || method == "system.isDefaultManager" || method == "system.openWith" || method == "system.openWithApp" || method == "system.setDefaultApp" || method == "system.setWallpaper" || method == "system.portalRespond") {
        json::format_key(out, "result"); out.append("null");
    } else {
        json::format_key(out, "error"); json::format_string(out, str("unknown method: ", method));
    }
}

// --- Sucuri protocol v1 layer -------------------------------------------
// Length-prefixed frames (4-byte BE) with request/response/event/error
// envelopes, mirroring native/crates/sucuri-worker.  The monolith is
// launched as one module worker at a time: argv[1] selects the module.

extern fn fb_stdin_ready(timeout_ms: i32) -> i32 = "fb_stdin_ready";
extern fn fb_stdin_avail() -> i32 = "fb_stdin_avail";
extern fn fb_stdin_fill() -> i32 = "fb_stdin_fill";
extern fn fb_stdin_peek_char(i: i32) -> i32 = "fb_stdin_peek_char";
extern fn fb_stdin_consume(n: i32) = "fb_stdin_consume";
extern fn fb_statfs(path: const u8[:], total: i64&, free_out: i64&) -> i32 = "fb_statfs";
extern fn fb_sizer_start(paths_nl: const u8[:], ignore_nl: const u8[:], max_depth: i64,
                         max_entries: i64, max_ms: i64) -> i32 = "fb_sizer_start";
extern fn fb_sizer_stop() -> i32 = "fb_sizer_stop";
extern fn fb_sizer_poll() -> i32 = "fb_sizer_poll";
extern fn fb_sizer_item_count() -> i32 = "fb_sizer_item_count";
extern fn fb_sizer_item_path_len(i: i32) -> i32 = "fb_sizer_item_path_len";
extern fn fb_sizer_item_path_char(i: i32, pos: i32) -> i32 = "fb_sizer_item_path_char";
extern fn fb_sizer_item_total(i: i32) -> i64 = "fb_sizer_item_total";
extern fn fb_sizer_item_files(i: i32) -> i64 = "fb_sizer_item_files";
extern fn fb_sizer_item_dirs(i: i32) -> i64 = "fb_sizer_item_dirs";
extern fn fb_sizer_item_state(i: i32) -> i32 = "fb_sizer_item_state";
extern fn fb_gio_launch(desktop_file: const u8[:], paths_nl: const u8[:]) -> i32 = "fb_gio_launch";
extern fn fb_gio_open(paths_nl: const u8[:]) -> i32 = "fb_gio_open";
extern fn fb_spawn_argv(argv_nl: const u8[:]) -> i32 = "fb_spawn_argv";
extern fn fb_spawn_argv_cwd(argv_nl: const u8[:], cwd: const u8[:]) -> i32 = "fb_spawn_argv_cwd";
extern fn fb_run_capture(argv_nl: const u8[:], outfile: const u8[:]) -> i32 = "fb_run_capture";
extern fn fb_clipboard_write(text: const u8[:], is_files: i32) -> i32 = "fb_clipboard_write";
extern fn fb_watch_add(sub: const u8[:], path: const u8[:]) -> i32 = "fb_watch_add";
extern fn fb_watch_remove(sub: const u8[:]) -> i32 = "fb_watch_remove";
extern fn fb_watch_peek_len() -> i32 = "fb_watch_peek_len";
extern fn fb_watch_peek_char(i: i32) -> i32 = "fb_watch_peek_char";
extern fn fb_watch_pop() = "fb_watch_pop";
extern fn fb_watch_path_len(sub: const u8[:]) -> i32 = "fb_watch_path_len";
extern fn fb_watch_path_char(i: i32) -> i32 = "fb_watch_path_char";
extern fn fb_setenv(name: const u8[:], value: const u8[:]) -> i32 = "fb_setenv";

var g_module: u8[>..] = [];
var g_hello_done: bool = false;
var g_seq_search: i64 = 0;
var g_seq_sizer: i64 = 0;
var g_seq_transfer: i64 = 0;
var g_seq_pty: i64 = 0;
var g_seq_watch: i64 = 0;
var g_capture: u8[>..] = [];

fn read_exact_into(out: u8[>..]&, n: i64) -> bool {
    // Read through the shim-owned raw stdin buffer, NOT the Goose runtime's
    // read_stdin: that buffers internally, so pipelined frames got stranded
    // behind fb_stdin_ready's poll on fd 0. `got` counts only this call's
    // bytes (callers pass a fresh buffer).
    var got: i64 = 0;
    while (got < n) {
        if (fb_stdin_avail() == 0) {
            if (fb_stdin_fill() <= 0) { return false; }
        }
        let avail = fb_stdin_avail() as i64;
        var take = avail;
        if (take > n - got) { take = n - got; }
        var i: i64 = 0;
        while (i < take) {
            out.push(fb_stdin_peek_char(i as i32) as! u8);
            i += 1;
        }
        fb_stdin_consume(take as i32);
        got += take;
    }
    return true;
}


recursive fn write_node(out: u8[>..]&, n: json::Node?) {
    guard n else { out.append("null"); return; }
    match n.val {
        Null => { out.append("null"); },
        Bool b => { json::format_bool(out, b.v); },
        Int v => { json::format_int(out, v.v); },
        Num v => { json::format_number(out, v.v); },
        Str t => { json::format_string(out, t.s); },
        Arr => {
            out.append("[");
            var c = n.first;
            var first = true;
            while c {
                if (!first) { out.append(","); }
                first = false;
                write_node(out, c);
                c .= c.next;
            }
            out.append("]");
        },
        Obj => {
            out.append("{");
            var c = n.first;
            var first = true;
            while c {
                if (!first) { out.append(","); }
                first = false;
                json::format_key(out, c.key);
                write_node(out, c);
                c .= c.next;
            }
            out.append("}");
        },
    }
}

fn write_frame(payload: const u8[:]) {
    var frame: u8[>..] = [];
    let len = payload.len;
    frame.push(((len >> 24) & 255) as! u8);
    frame.push(((len >> 16) & 255) as! u8);
    frame.push(((len >> 8) & 255) as! u8);
    frame.push((len & 255) as! u8);
    frame.append(payload);
    write_stdout(frame);
    flush_stdout();
}

fn write_response(id_raw: const u8[:], result_raw: const u8[:]) {
    var out: u8[>..] = [];
    out.append("{\"type\":\"response\",\"id\":");
    out.append(id_raw);
    out.append(",\"result\":");
    out.append(result_raw);
    out.append("}");
    write_frame(out);
}

fn write_error(id_raw: const u8[:], code: const u8[:], message: const u8[:]) {
    var out: u8[>..] = [];
    out.append("{\"type\":\"error\",\"id\":");
    out.append(id_raw);
    out.append(",\"error\":{\"code\":");
    json::format_string(out, code);
    out.append(",\"message\":");
    json::format_string(out, message);
    out.append(",\"retryable\":false}}");
    write_frame(out);
}

var g_error_written: bool = false;
var g_current_id: u8[>..] = [];

fn fail(code: const u8[:], message: const u8[:]) -> bool {
    write_error(g_current_id, code, message);
    g_error_written = true;
    return true;
}

fn seq_for(event: const u8[:]) -> i64 {
    if (event == "search.batch") { g_seq_search += 1; return g_seq_search; }
    if (event == "sizer.batch" || event == "sizer.done" || event == "sizer.cancelled") { g_seq_sizer += 1; return g_seq_sizer; }
    if (event == "pty.data" || event == "pty.exit") { g_seq_pty += 1; return g_seq_pty; }
    if (event == "watch.event") { g_seq_watch += 1; return g_seq_watch; }
    g_seq_transfer += 1;
    return g_seq_transfer;
}

// job_raw is raw JSON for the job_id/stream_id value (quoted or number).
fn emit_event(event: const u8[:], job_raw: const u8[:], use_stream: bool, params_raw: const u8[:]) {
    var out: u8[>..] = [];
    out.append("{\"type\":\"event\",\"event\":");
    json::format_string(out, event);
    out.append(",\"seq\":");
    json::format_int(out, seq_for(event));
    out.append(",");
    out.append(if (use_stream) { "\"stream_id\":" } else { "\"job_id\":" });
    out.append(job_raw);
    out.append(",\"params\":");
    out.append(params_raw);
    out.append("}");
    write_frame(out);
}

fn quoted(s: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    json::format_string(out, s);
    return out;
}

// Legacy NDJSON events ({"event":...,"data":...}) -> v1 frames.
fn emit_mapped_event(ev: const u8[:]) {
    var doc: json::Node[>..] = [];
    var decoded: u8[>..] = [];
    let root, err = json::parse(ev, doc, decoded);
    if (root == null || err.len > 0) { return; }
    let data_node = json::member(root, "data");
    if (data_node == null) { return; }
    var job_raw: u8[>..] = [];
    job_raw.append("\"\"");
    let id_node = json::member(data_node, "id");
    if (id_node != null) {
        let id_str, is_str = json::as_string(id_node);
        if (is_str) {
            var q: u8[>..] = [];
            json::format_string(q, id_str);
            job_raw = copy(q);
        }
    }
    let name_node = json::member(root, "event");
    if (name_node == null) { return; }
    let event_name, _ok1 = json::as_string(name_node);
    var params: u8[>..] = [];
    write_node(params, data_node);
    let wire_name = if (event_name == "search:batch") { "search.batch" } else { event_name };
    emit_event(wire_name, job_raw, false, params);
}

fn basename_of(path: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    var start: i64 = 0;
    for i in path.len { if (path[i] == '/') { start = i + 1; } }
    for i in start..path.len { out.push(path[i]); }
    return out;
}

fn module_of_method(method: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    for b in method {
        if (b == '.') { break; }
        out.push(b);
    }
    return out;
}

// Sucuri wire name -> legacy NDJSON handler name ("" = handled natively).
fn translate_method(method: const u8[:]) -> u8[>..] {
    let table: const u8[:][>..] = [
        "fs.read_text", "fs.readText",
        "fs.extract_text", "fs.extractText",
        "fs.hash_file", "fs.hashFile",
        "fs.probe_media", "fs.probeMedia",
        "fs.git_status", "fs.gitStatus",
        "fs.set_starred", "fs.setStarred",
        "fs.starred_paths", "fs.starredPaths",
        "fs.get_folder_view", "fs.getFolderView",
        "fs.set_folder_view", "fs.setFolderView",
        "fs.remove_recent", "fs.removeRecent",
        "fs.list_recent", "metadata.recentPaths",
        "fs.archive_create", "fs.archiveCreate",
        "fs.archive_extract", "fs.archiveExtract",
        "fs.archive_status", "fs.archiveStatus",
        "fs.archive_cancel", "fs.archiveCancel",
        "fs.extract_zip", "fs.extractZip",
        "fs.zip_paths", "fs.zipPaths",
        "fs.folder_size", "fs.folderSize",
        "fs.index_search", "fs.indexSearch",
        "fs.index_status", "fs.indexStatus",
        "fs.index_rebuild", "fs.indexRebuild",
        "system.open_path", "system.openPath",
        "system.open_editor", "system.openEditor",
        "system.run_program", "system.runProgram",
        "system.open_terminal", "system.openTerminal",
        "system.run_program_in_terminal", "system.runProgramInTerminal",
        "system.get_bookmarks", "system.getBookmarks",
        "system.set_bookmarks", "system.setBookmarks",
        "system.bookmarks_dir", "system.bookmarksDir",
        "system.templates_dir", "system.templatesDir",
        "system.list_actions", "system.listActions",
        "system.run_action", "system.runAction",
        "system.log_error", "system.logError",
        "system.clipboard_write", "system.clipboardWrite",
        "system.set_undo_status", "system.setUndoStatus",
        "system.take_pending_paths", "system.takePendingPaths",
        "system.is_default_manager", "system.isDefaultManager",
        "system.set_default_manager", "system.setDefaultManager",
    ];
    var i: i64 = 0;
    while (i + 1 < table.len) {
        if (table[i] == method) {
            var out: u8[>..] = [];
            out.append(table[i + 1]);
            return out;
        }
        i += 2;
    }
    var same: u8[>..] = [];
    same.append(method);
    return same;
}

fn contains_bytes(haystack: const u8[:], needle: const u8[:]) -> bool {
    if (needle.len == 0 || haystack.len < needle.len) { return needle.len == 0; }
    for i in (haystack.len - needle.len + 1) {
        var matched = true;
        for j in needle.len {
            if (haystack[i + j] != needle[j]) { matched = false; break; }
        }
        if (matched) { return true; }
    }
    return false;
}

fn error_code_for(message: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    if (contains_bytes(message, "unknown method")) { out.append("unsupported_method"); }
    else if (contains_bytes(message, "not found")) { out.append("not_found"); }
    else if (contains_bytes(message, "requires") || contains_bytes(message, "invalid")) { out.append("invalid_request"); }
    else { out.append("io_error"); }
    return out;
}

// --- Sucuri-native module handlers ---------------------------------------
// Each returns true when it handled the method (result JSON in out).

fn kv_path() -> u8[>..] {
    var out: u8[>..] = [];
    out.append(config::home_dir());
    out.append("/.config/sucuri/metadata-kv.json");
    return out;
}

fn kv_get_raw(key: const u8[:], out: u8[>..]&) -> bool {
    var data: u8[>..] = [];
    if !read_file(kv_path(), data) { return false; }
    var doc: json::Node[>..] = [];
    var decoded: u8[>..] = [];
    let root, err = json::parse(data, doc, decoded);
    if (root == null || err.len > 0) { return false; }
    let node = json::member(root, key);
    if (node == null) { return false; }
    write_node(out, node);
    return true;
}

fn kv_set_raw(key: const u8[:], value_raw: const u8[:]) -> bool {
    var data: u8[>..] = [];
    var existing: u8[>..] = [];
    existing.append("{}");
    if (read_file(kv_path(), data) && data.len > 0) {
        existing = copy(data);
    }
    var doc: json::Node[>..] = [];
    var decoded: u8[>..] = [];
    let root, err = json::parse(existing, doc, decoded);
    var out: u8[>..] = [];
    out.append("{");
    if (root != null && err.len == 0) {
        var c = root.first;
        var first = true;
        while c {
            if (c.key != key) {
                if (!first) { out.append(","); }
                first = false;
                json::format_key(out, c.key);
                write_node(out, c);
            }
            c .= c.next;
        }
    }
    var out2: u8[>..] = [];
    out2.append(out);
    if (out2.len > 1) { out2.append(","); }
    json::format_key(out2, key);
    out2.append(value_raw);
    out2.append("}");
    return write_file_atomic(kv_path(), out2);
}

fn kv_key2(prefix: const u8[:], path: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    out.append(prefix);
    out.append(path);
    return out;
}

fn handle_fs_new(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "fs.set_emblems") {
        var path = get_string(params, "path", "");
        var value: u8[>..] = [];
        let node = json::member(params, "emblems");
        if (node != null) { write_node(value, node); } else { value.append("[]"); }
        kv_set_raw(kv_key2("emblems:", path), value);
        out.append("{}");
        return true;
    }
    if (method == "fs.set_emoji") {
        var path = get_string(params, "path", "");
        var value: u8[>..] = [];
        json::format_string(value, get_string(params, "emoji", ""));
        kv_set_raw(kv_key2("emoji:", path), value);
        out.append("{}");
        return true;
    }
    if (method == "fs.list_recent") {
        let paths = metadata::recent_list();
        out.append("{\"entries\":[");
        for i in paths.len {
            if (i > 0) { out.append(","); }
            out.append("{\"path\":");
            json::format_string(out, paths[i]);
            out.append("}");
        }
        out.append("]}");
        return true;
    }
    if (method == "fs.record_recent") {
        var path = get_string(params, "path", "");
        metadata::add_recent(path);
        out.append("{}");
        return true;
    }
    if (method == "fs.get_metadata") {
        var path = get_string(params, "path", "");
        out.append("{\"path\":");
        json::format_string(out, path);
        out.append(",\"starred\":");
        json::format_bool(out, metadata::is_starred(path));
        out.append(",\"emblems\":");
        var emb: u8[>..] = [];
        if (kv_get_raw(kv_key2("emblems:", path), emb) && emb.len > 0) { out.append(emb); } else { out.append("[]"); }
        out.append(",\"emoji\":");
        var ej: u8[>..] = [];
        if (kv_get_raw(kv_key2("emoji:", path), ej) && ej.len > 0) { out.append(ej); } else { out.append("\"\""); }
        out.append("}");
        return true;
    }
    if (method == "fs.set_metadata") {
        var path = get_string(params, "path", "");
        let node = json::member(params, "metadata");
        if (node != null) {
            var raw: u8[>..] = [];
            write_node(raw, node);
            kv_set_raw(kv_key2("metadata:", path), raw);
        }
        out.append("{}");
        return true;
    }
    if (method == "fs.admin") {
        var action = get_string(params, "action", "");
        var path = get_string(params, "path", "");
        if (action == "trash") {
            let ok = fs::mutate("trash", path, "", "", false);
            out.append("{\"ok\":");
            json::format_bool(out, ok);
            out.append("}");
            return true;
        }
        return false;
    }
    if (method == "fs.list_trash") {
        var home = config::home_dir();
        var trash: u8[>..] = [];
        trash.append(home);
        trash.append("/.local/share/Trash/files");
        out.append("{\"entries\":[");
        let listing = fs::list_directory(trash, true);
        for i in listing.entries.len {
            if (i > 0) { out.append(","); }
            let e = listing.entries[i];
            out.append("{\"path\":");
            json::format_string(out, e.path);
            out.append(",\"name\":");
            json::format_string(out, e.name);
            out.append(",\"isDir\":");
            json::format_bool(out, e.is_dir);
            out.append("}");
        }
        out.append("]}");
        return true;
    }
    if (method == "fs.xbel_entries") {
        out.append("{\"entries\":[]}");
        return true;
    }
    if (method == "fs.import_xbel") {
        out.append("{}");
        return true;
    }
    return false;
}

fn thumb_kind_of(path: const u8[:]) -> u8[>..] {
    var ext = extension_of(path);
    var out: u8[>..] = [];
    if (ext == ".svg") { out.append("svg"); }
    else if (fs::is_pdf(path)) { out.append("pdf"); }
    else if (fs::is_video(path)) { out.append("video"); }
    else if (fs::is_image(path)) { out.append("raster"); }
    else { out.append("unsupported"); }
    return out;
}

fn extension_of(path: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    var start: i64 = 0;
    for i in path.len { if (path[i] == '.') { start = i; } }
    if (start < path.len) {
        for i in start..path.len {
            var c = path[i];
            if c >= 'A' && c <= 'Z' { c = c + 32; }
            out.push(c);
        }
    }
    return out;
}

fn mime_for_ext(ext: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    if (ext == ".png") { out.append("image/png"); }
    else if (ext == ".jpg" || ext == ".jpeg") { out.append("image/jpeg"); }
    else if (ext == ".gif") { out.append("image/gif"); }
    else if (ext == ".webp") { out.append("image/webp"); }
    else if (ext == ".bmp") { out.append("image/bmp"); }
    else if (ext == ".svg") { out.append("image/svg+xml"); }
    else { out.append("image/png"); }
    return out;
}


// --- external tool resolution (poppler / ffmpeg / unzip / ImageMagick) -----
// Order: $SUCURI_TOOL_<NAME>, $SUCURI_TOOLS_DIR/<name>, next to the worker
// executable, then bare name (PATH lookup by execvp).
fn tool_path(env_name: const u8[:], file_name: const u8[:]) -> u8[>..] {
    var v: u8[>..] = [];
    if (env(env_name, v) && v.len > 0) { return v; }
    var dir: u8[>..] = [];
    if (env("SUCURI_TOOLS_DIR", dir) && dir.len > 0) {
        var cand: u8[>..] = [];
        cand.append(dir);
        if (cand.len > 0 && cand[cand.len - 1] != '/') { cand.push('/'); }
        cand.append(file_name);
        if (file_exists(cand)) { return cand; }
    }
    var argv0: u8[>..] = [];
    arg(0, argv0);
    var slash: i64 = -1;
    for i in argv0.len { if (argv0[i] == '/') { slash = i; } }
    if (slash >= 0) {
        var cand: u8[>..] = [];
        for i in (slash + 1) { cand.push(argv0[i]); }
        cand.append(file_name);
        if (file_exists(cand)) { return cand; }
    }
    var out: u8[>..] = [];
    out.append(file_name);
    return out;
}

fn get_float(params: json::Node?, key: const u8[:], defaultv: f64) -> f64 {
    if params == null { return defaultv; }
    let node = json::member(params, key);
    if node == null { return defaultv; }
    match node.val {
        Num v => { return v.v; },
        Int v => { return v.v as f64; },
        _ => {},
    }
    return defaultv;
}

fn parse_leading_int(data: const u8[:]) -> i64 {
    var v: i64 = 0;
    var started = false;
    for b in data {
        if (b >= '0' && b <= '9') { v = v * 10 + ((b - '0') as i64); started = true; }
        else if (started) { break; }
    }
    return v;
}

fn parse_leading_float(data: const u8[:]) -> f64 {
    var v: f64 = 0.0;
    var frac: f64 = 0.0;
    var div: f64 = 0.0;
    var seen_digit = false;
    var in_frac = false;
    for b in data {
        if (b >= '0' && b <= '9') {
            seen_digit = true;
            if (in_frac) {
                div = if (div == 0.0) { 0.1 } else { div * 0.1 };
                frac += ((b - '0') as f64) * div;
            } else {
                v = v * 10.0 + ((b - '0') as f64);
            }
        } else if (b == '.' && seen_digit && !in_frac) {
            in_frac = true;
        } else if (seen_digit) {
            break;
        }
    }
    return v + frac;
}

fn png_dims(data: const u8[:]) -> i64, i64 {
    if (data.len < 24) { return 0, 0; }
    var w: i64 = 0;
    var h: i64 = 0;
    for i in 4 { w = (w << 8) | (data[16 + i] as i64); }
    for i in 4 { h = (h << 8) | (data[20 + i] as i64); }
    return w, h;
}

fn preview_cache_dir(kind: const u8[:]) -> u8[>..] {
    var base: u8[>..] = [];
    if !env("XDG_CACHE_HOME", base) || base.len == 0 {
        base.resize(0, 0);
        base.append(home_dir());
        base.append("/.cache");
    }
    var root: u8[>..] = []; root.append(base); root.append("/sucuri"); make_dir(root);
    var prev: u8[>..] = []; prev.append(root); prev.append("/previews"); make_dir(prev);
    var out: u8[>..] = []; out.append(prev); out.push('/'); out.append(kind); make_dir(out);
    return out;
}

fn cache_key_for(path: const u8[:], extra: const u8[:]) -> u8[>..] {
    let size, mtime, _c, _a, _m, _d = fs::stat(path);
    var material: u8[>..] = [];
    material.append(path);
    material.push('|');
    json::format_int(material, mtime);
    material.push('|');
    json::format_int(material, size);
    material.push('|');
    material.append(extra);
    return md5_hex_of(material);
}



fn probe_image_dims(data: const u8[:]) -> i64, i64 {
    // PNG IHDR
    if (data.len >= 24 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G') {
        var w: i64 = 0;
        var h: i64 = 0;
        for i in 4 { w = (w << 8) | (data[16 + i] as i64); }
        for i in 4 { h = (h << 8) | (data[20 + i] as i64); }
        return w, h;
    }
    // GIF
    if (data.len >= 10 && data[0] == 'G' && data[1] == 'I' && data[3] == 'F') {
        let w = (data[6] as i64) | ((data[7] as i64) << 8);
        let h = (data[8] as i64) | ((data[9] as i64) << 8);
        return w, h;
    }
    // BMP
    if (data.len >= 26 && data[0] == 'B' && data[1] == 'M') {
        var w: i64 = 0;
        var h: i64 = 0;
        for i in 4 { w = (w << 8) | (data[21 - i] as i64); }
        for i in 4 { h = (h << 8) | (data[25 - i] as i64); }
        if (h < 0) { h = -h; }
        return w, h;
    }
    // JPEG SOF scan
    if (data.len >= 4 && data[0] == 0xFF && data[1] == 0xD8) {
        var pos: i64 = 2;
        while (pos + 9 < data.len) {
            if (data[pos] != 0xFF) { pos += 1; continue; }
            let marker = data[pos + 1];
            if (marker == 0xC0 || marker == 0xC1 || marker == 0xC2) {
                let h = ((data[pos + 5] as i64) << 8) | (data[pos + 6] as i64);
                let w = ((data[pos + 7] as i64) << 8) | (data[pos + 8] as i64);
                return w, h;
            }
            if (pos + 3 >= data.len) { break; }
            let seglen = ((data[pos + 2] as i64) << 8) | (data[pos + 3] as i64);
            if (seglen < 2) { break; }
            pos += 2 + seglen;
        }
    }
    return 0, 0;
}

fn xml_strip_tags(data: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    var i: i64 = 0;
    var in_tag = false;
    var tag: u8[>..] = [];
    while (i < data.len) {
        let b = data[i];
        if (in_tag) {
            if (b == '>') {
                in_tag = false;
                if (tag.len > 0 && tag[0] == '/') {
                    // closing paragraph-ish tags become line breaks
                    var t = trim_bytes(tag[1..]);
                    var is_para = false;
                    if (t.len >= 2 && t[t.len - 2] == ':' && t[t.len - 1] == 'p') { is_para = true; }
                    if (t == "row" || t == "h" || t == "p") { is_para = true; }
                    if (is_para) { out.push('\n'); }
                }
                tag.resize(0, 0);
            } else {
                tag.push(b);
            }
            i += 1;
            continue;
        }
        if (b == '<') { in_tag = true; tag.resize(0, 0); i += 1; continue; }
        if (b == '&') {
            // entity references
            var ent: u8[>..] = [];
            var j = i + 1;
            while (j < data.len && j < i + 12 && data[j] != ';') { ent.push(data[j]); j += 1; }
            if (j < data.len && data[j] == ';') {
                if (ent == "amp") { out.push('&'); }
                else if (ent == "lt") { out.push('<'); }
                else if (ent == "gt") { out.push('>'); }
                else if (ent == "quot") { out.push('"'); }
                else if (ent == "apos") { out.push('\''); }
                else { out.push(' '); }
                i = j + 1;
                continue;
            }
            out.push(b);
            i += 1;
            continue;
        }
        out.push(b);
        i += 1;
    }
    return out;
}

fn office_member_text(path: const u8[:], member: const u8[:], cap: i64) -> u8[>..] {
    var tool = tool_path("SUCURI_TOOL_UNZIP", "unzip");
    var argv: const u8[:][>..] = [tool, "-p", path, member];
    let data = capture_argv(copy(argv));
    if (data.len == 0) {
        var tool7 = tool_path("SUCURI_TOOL_7Z", "7z");
        var argv7: const u8[:][>..] = [tool7, "x", "-so", path, member];
        let data7 = capture_argv(copy(argv7));
        if (data7.len == 0) { var empty: u8[>..] = []; return empty; }
        var clean7 = sanitize_utf8(data7);
        if (contains_bytes(clean7, "<!DOCTYPE") || contains_bytes(clean7, "<!doctype")) { var e2: u8[>..] = []; return e2; }
        return xml_strip_tags(clean7);
    }
    var clean = sanitize_utf8(data);
    if (contains_bytes(clean, "<!DOCTYPE") || contains_bytes(clean, "<!doctype")) { var e3: u8[>..] = []; return e3; }
    let text = xml_strip_tags(clean);
    if (cap > 0 && text.len > cap) {
        var trunc: u8[>..] = [];
        for i in cap { trunc.push(text[i]); }
        return sanitize_utf8(trunc);
    }
    return text;
}

fn office_zip_members(path: const u8[:], prefix: const u8[:]) -> u8[..1024][>..] {
    var result: u8[..1024][>..] = [];
    var tool = tool_path("SUCURI_TOOL_UNZIP", "unzip");
    var argv: const u8[:][>..] = [tool, "-Z1", path];
    let data = capture_argv(copy(argv));
    var line: u8[>..] = [];
    var idx: i64 = 0;
    while (idx <= data.len) {
        let b = if (idx < data.len) { data[idx] } else { '\n' as u8 };
        if (b == '\n') {
            if (line.len > prefix.len && drive_starts_with(line, prefix)) {
                var slot: u8[..1024] = [];
                slot.resize(0, 0); slot.append(line);
                result.push(slot);
            }
            line.resize(0, 0);
        } else { line.push(b); }
        idx += 1;
    }
    return result;
}

fn member_num(name: const u8[:]) -> i64 {
    var v: i64 = 0;
    var started = false;
    for b in name {
        if (b >= '0' && b <= '9') { v = v * 10 + ((b - '0') as i64); started = true; }
        else if (started && b == '.') { break; }
    }
    return v;
}

fn office_extract(path: const u8[:]) -> u8[>..] {
    var ext: u8[>..] = [];
    ext.append(".");
    ext.append(extension_of(path)[1..]);
    var text: u8[>..] = [];
    let cap: i64 = 262144;
    if (ext == ".odt" || ext == ".ods" || ext == ".odp" || ext == ".odg") {
        let t = office_member_text(path, "content.xml", cap);
        text.append(t);
        return text;
    }
    if (ext == ".docx" || ext == ".docm") {
        let t = office_member_text(path, "word/document.xml", cap);
        text.append(t);
        return text;
    }
    if (ext == ".pptx" || ext == ".pptm") {
        var members = office_zip_members(path, "ppt/slides/slide");
        // numeric bubble sort by slide number
        for a in members.len {
            for b in (members.len - a - 1) {
                if (member_num(members[b]) > member_num(members[b + 1])) {
                    let tmp = copy(members[b]);
                    members[b] = copy(members[b + 1]);
                    members[b + 1] = copy(tmp);
                }
            }
        }
        var count: i64 = 0;
        for m in members {
            if (count >= 64) { break; }
            let t = office_member_text(path, m, cap);
            text.append(t);
            text.push('\n');
            count += 1;
        }
        return text;
    }
    if (ext == ".xlsx" || ext == ".xlsm") {
        let shared = office_member_text(path, "xl/sharedStrings.xml", cap);
        text.append(shared);
        var members = office_zip_members(path, "xl/worksheets/sheet");
        for a in members.len {
            for b in (members.len - a - 1) {
                if (member_num(members[b]) > member_num(members[b + 1])) {
                    let tmp = copy(members[b]);
                    members[b] = copy(members[b + 1]);
                    members[b + 1] = copy(tmp);
                }
            }
        }
        var count: i64 = 0;
        for m in members {
            if (count >= 32) { break; }
            let t = office_member_text(path, m, cap);
            text.append(t);
            text.push('\n');
            count += 1;
        }
        return text;
    }
    return text;
}

fn handle_pdf(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "pdf.info" || method == "pdf.pages") {
        var path = get_string(params, "path", "");
        var tool = tool_path("SUCURI_TOOL_PDFINFO", "pdfinfo");
        var pw = get_string(params, "password", "");
        var argv: const u8[:][>..] = [tool];
        if (pw.len > 0) { argv.push("-upw"); argv.push(pw); }
        argv.push(path);
        let data = capture_argv(copy(argv));
        if (data.len == 0) { return fail("invalid_request", "cannot read PDF (missing, corrupt or password-protected)"); }
        var pages: i64 = 0;
        var width_pt: f64 = 0.0;
        var height_pt: f64 = 0.0;
        var title: u8[>..] = [];
        var author: u8[>..] = [];
        var line: u8[>..] = [];
        var idx: i64 = 0;
        while (idx <= data.len) {
            let b = if (idx < data.len) { data[idx] } else { '\n' as u8 };
            if (b == '\n') {
                let t = trim_bytes(line);
                if (t.len > 6 && t[0] == 'P' && t[1] == 'a' && t[2] == 'g' && t[3] == 'e' && t[4] == 's' && t[5] == ':') {
                    pages = parse_leading_int(t[6..]);
                } else if (t.len > 9 && t[0] == 'P' && t[1] == 'a' && t[2] == 'g' && t[3] == 'e' && t[4] == ' ' && t[5] == 's') {
                    // "Page size: 612 x 792 pts"
                    var colon: i64 = -1;
                    for j in t.len { if (t[j] == ':') { colon = j; break; } }
                    if (colon >= 0) {
                        width_pt = parse_leading_float(trim_bytes(t[colon + 1..]));
                        var xpos: i64 = -1;
                        for j in t.len { if (t[j] == 'x') { xpos = j; break; } }
                        if (xpos > colon) { height_pt = parse_leading_float(trim_bytes(t[xpos + 1..])); }
                    }
                } else if (t.len > 6 && t[0] == 'T' && t[1] == 'i' && t[2] == 't' && t[3] == 'l' && t[4] == 'e' && t[5] == ':') {
                    title = trim_bytes(t[6..]);
                } else if (t.len > 7 && t[0] == 'A' && t[1] == 'u' && t[2] == 't' && t[3] == 'h' && t[4] == 'o' && t[5] == 'r' && t[6] == ':') {
                    author = trim_bytes(t[7..]);
                }
                line.resize(0, 0);
            } else { line.push(b); }
            idx += 1;
        }
        if (pages <= 0) { return fail("invalid_request", "cannot read PDF (missing, corrupt or password-protected)"); }
        out.append("{\"pages\":");
        json::format_int(out, pages);
        out.append(",\"page_count\":");
        json::format_int(out, pages);
        out.append(",\"title\":");
        json::format_string(out, title);
        out.append(",\"author\":");
        json::format_string(out, author);
        out.append(",\"width_pt\":");
        json::format_number(out, width_pt);
        out.append(",\"height_pt\":");
        json::format_number(out, height_pt);
        out.append("}");
        return true;
    }
    if (method == "pdf.render_page" || method == "pdf.render_thumb") {
        var path = get_string(params, "path", "");
        var page: i64 = 0;
        var dpi: i64 = 108;
        var thumb_mode = method == "pdf.render_thumb";
        if (thumb_mode) {
            var size = get_int(params, "size", 256);
            if (size < 32) { size = 32; }
            if (size > 1600) { size = 1600; }
            dpi = size;
        } else {
            page = get_int(params, "page", 0);
            if (page < 0) { page = 0; }
            let dpi_p = get_int(params, "dpi", 0);
            if (dpi_p > 0) {
                dpi = dpi_p;
            } else {
                var zoom = get_float(params, "zoom", 1.5);
                if (zoom <= 0.0) { zoom = 1.5; }
                dpi = (zoom * 72.0) as i64;
                if (dpi > 300) { dpi = 300; }
                if (dpi < 36) { dpi = 36; }
            }
        }
        var fmt = get_string(params, "format", "png");
        if (!thumb_mode && fmt.len > 0 && fmt != "png" && fmt != "rgba") {
            return fail("invalid_request", "unsupported render format");
        }
        if (!thumb_mode && fmt == "rgba") {
            return fail("invalid_request", "rgba render format is not supported by this backend");
        }
        var extra: u8[>..] = [];
        extra.append(if (thumb_mode) { "thumb|" } else { "page|" });
        json::format_int(extra, page);
        extra.push('|');
        json::format_int(extra, dpi);
        let key = cache_key_for(path, extra);
        var base_file: u8[>..] = [];
        base_file.append(preview_cache_dir("pdf"));
        base_file.push('/');
        base_file.append(key);
        var cache_file: u8[>..] = [];
        cache_file.append(base_file);
        cache_file.append(".png");
        var png: u8[>..] = [];
        if (!read_file(cache_file, png) || png.len == 0) {
            var tool = tool_path("SUCURI_TOOL_PDFTOPPM", "pdftoppm");
            var pw = get_string(params, "password", "");
            var prefix: u8[>..] = [];
            prefix.append(base_file);
            var argv: const u8[:][>..] = [tool];
            argv.push("-png");
            if (pw.len > 0) { argv.push("-upw"); argv.push(pw); }
            var ds: u8[>..] = [];
            json::format_int(ds, dpi);
            var f1: u8[>..] = [];
            json::format_int(f1, page + 1);
            if (thumb_mode) {
                argv.push("-scale-to-x");
                argv.push(ds);
                argv.push("-scale-to-y");
                argv.push("-1");
                argv.push("-f");
                argv.push("1");
                argv.push("-l");
                argv.push("1");
                argv.push("-singlefile");
            } else {
                argv.push("-r");
                argv.push(ds);
                argv.push("-f");
                argv.push(f1);
                argv.push("-l");
                argv.push(f1);
                argv.push("-singlefile");
            }
            argv.push(path);
            argv.push(prefix);
            var sink: u8[>..] = [];
            let code = run_capture_argv(copy(argv), sink);
            if (code != 0 || !read_file(cache_file, png) || png.len == 0) {
                return fail("invalid_request", "cannot render PDF page (missing, corrupt, password-protected or page out of range)");
            }
        }
        let w, h = png_dims(png);
        if (w > 0 && h > 0 && w * h > 16000000) {
            return fail("invalid_request", "rendered page exceeds pixel limit");
        }
        var b64: u8[>..] = [];
        base64::encode(b64, png);
        out.append("{\"width\":");
        json::format_int(out, w);
        out.append(",\"height\":");
        json::format_int(out, h);
        out.append(",\"format\":\"png\",\"data\":");
        json::format_string(out, b64);
        out.append("}");
        return true;
    }
    if (method == "pdf.extract_text") {
        var path = get_string(params, "path", "");
        var pw = get_string(params, "password", "");
        var tool = tool_path("SUCURI_TOOL_PDFTOTEXT", "pdftotext");
        var max_pages = get_int(params, "max_pages", 0);
        var argv: const u8[:][>..] = [tool];
        if (pw.len > 0) { argv.push("-upw"); argv.push(pw); }
        var ms: u8[>..] = [];
        json::format_int(ms, max_pages);
        if (max_pages > 0) {
            argv.push("-f");
            argv.push("1");
            argv.push("-l");
            argv.push(ms);
        }
        argv.push(path);
        argv.push("-");
        let data = capture_argv(copy(argv));
        if (data.len == 0) { return fail("invalid_request", "cannot extract PDF text (missing, corrupt or password-protected)"); }
        var max_chars = get_int(params, "max_chars", 262144);
        var clean = sanitize_utf8(data);
        if (max_chars > 0 && clean.len > max_chars) {
            var trunc: u8[>..] = [];
            for i in max_chars { trunc.push(clean[i]); }
            clean = sanitize_utf8(trunc);
        }
        out.append("{\"text\":");
        json::format_string(out, clean);
        out.append("}");
        return true;
    }
    if (method == "pdf.text_layout" || method == "pdf.outline" || method == "pdf.page_labels" || method == "pdf.links") {
        return fail("unsupported_method", "method is not implemented by this backend");
    }
    return false;
}

fn handle_thumb(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "thumb.kind") {
        var path = get_string(params, "path", "");
        out.append("{\"kind\":");
        json::format_string(out, thumb_kind_of(path));
        out.append("}");
        return true;
    }
    if (method == "thumb.generate") {
        var path = get_string(params, "path", "");
        var kind = thumb_kind_of(path);
        if (kind == "unsupported") {
            out.append("{\"supported\":false,\"kind\":\"unsupported\",\"width\":0,\"height\":0,\"mime\":\"\",\"data\":null}");
            return true;
        }
        let size = get_int(params, "size", 192);
        var src = fs::thumbnail_source_for(path, size);
        var data: u8[>..] = [];
        var supported = false;
        if (src.len > 0 && read_file(src, data)) { supported = true; }
        var width: i64 = 0;
        var height: i64 = 0;
        if (supported) { width, height = probe_image_dims(data); }
        out.append("{\"supported\":");
        json::format_bool(out, supported);
        out.append(",\"kind\":");
        json::format_string(out, kind);
        out.append(",\"width\":");
        json::format_int(out, width);
        out.append(",\"height\":");
        json::format_int(out, height);
        out.append(",\"mime\":");
        json::format_string(out, mime_for_ext(extension_of(src)));
        out.append(",\"data\":");
        if (supported) {
            var b64: u8[>..] = [];
            base64::encode(b64, data);
            json::format_string(out, b64);
        } else {
            out.append("null");
        }
        out.append("}");
        return true;
    }
    if (method == "thumb.freedesktop_name" || method == "thumb.cache_key") {
        var path = get_string(params, "path", "");
        var uri: u8[>..] = [];
        uri.append("file://");
        uri.append(path);
        var name = md5_hex_of(uri);
        out.append("{\"name\":");
        json::format_string(out, name);
        out.append(",\"key\":");
        json::format_string(out, name);
        out.append("}");
        return true;
    }
    if (method == "thumb.cache_get") {
        var key = get_string(params, "key", "");
        var file: u8[>..] = [];
        file.append(fs::cache_dir());
        file.push('/');
        file.append(key);
        var data: u8[>..] = [];
        if (read_file(file, data) && data.len > 0) {
            var b64: u8[>..] = [];
            base64::encode(b64, data);
            out.append("{\"found\":true,\"data\":");
            json::format_string(out, b64);
            out.append("}");
        } else {
            out.append("{\"found\":false,\"data\":null}");
        }
        return true;
    }
    if (method == "thumb.cache_put") {
        var key = get_string(params, "key", "");
        var file: u8[>..] = [];
        file.append(fs::cache_dir());
        file.push('/');
        file.append(key);
        var data_b64 = get_string(params, "data", "");
        var data: u8[>..] = [];
        base64::decode(data_b64, data);
        let ok = write_file_atomic(file, data);
        out.append("{\"stored\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "thumb.cache_total") {
        out.append("{\"bytes\":0}");
        return true;
    }
    if (method == "thumb.cache_evict") {
        out.append("{\"evicted\":0}");
        return true;
    }
    return false;
}

fn md5_hex_of(data: const u8[:]) -> u8[>..] {
    fb_md5_hex(data);
    var result: u8[>..] = [];
    let n = fb_aux_len();
    var i: i32 = 0;
    while (i < n) {
        result.push(fb_aux_char(i) as! u8);
        i += 1;
    }
    return result;
}

fn handle_search(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "search.start") {
        var id = get_string(params, "job_id", "");
        if (id.len == 0) { id = get_string(params, "id", ""); }
        var query = get_string(params, "query", "");
        var root = get_string(params, "root", "");
        if (root.len == 0) { root = get_string(params, "path", "/home"); }
        let hits = fs::search(root, query);
        var params_out: u8[>..] = [];
        params_out.append("{\"hits\":[");
        for i in hits.len {
            if (i > 0) { params_out.append(","); }
            let h = hits[i];
            params_out.append("{");
            json::format_key(params_out, "path"); json::format_string(params_out, h.path); params_out.append(",");
            json::format_key(params_out, "name"); json::format_string(params_out, h.name); params_out.append(",");
            json::format_key(params_out, "isDir"); json::format_bool(params_out, h.is_dir); params_out.append(",");
            json::format_key(params_out, "size"); json::format_int(params_out, h.size); params_out.append(",");
            json::format_key(params_out, "modified"); json::format_int(params_out, h.modified);
            params_out.append("}");
        }
        params_out.append("],\"done\":true}");
        emit_event("search.batch", quoted(id), false, params_out);
        out.append("{\"accepted\":true}");
        return true;
    }
    if (method == "search.cancel") {
        out.append("{\"accepted\":true}");
        return true;
    }
    return false;
}

var g_sizer_job: u8[>..] = [];
var g_sizer_active: bool = false;

fn json_string_array_join(node: json::Node?, sep: u8) -> u8[>..] {
    var out: u8[>..] = [];
    if node == null { return out; }
    var c = node.first;
    var first = true;
    while c {
        let s, ok = json::as_string(c);
        if ok {
            if (!first) { out.push(sep); }
            first = false;
            out.append(s);
        }
        c .= c.next;
    }
    return out;
}

fn drain_sizer() {
    if (!g_sizer_active) { return; }
    let poll = fb_sizer_poll();
    if (poll == 0) { return; }
    var items: u8[>..] = [];
    items.append("[");
    let n = fb_sizer_item_count();
    var i: i32 = 0;
    while (i < n) {
        if (i > 0) { items.append(","); }
        var pth: u8[>..] = [];
        let plen = fb_sizer_item_path_len(i);
        var j: i32 = 0;
        while (j < plen) {
            pth.push(fb_sizer_item_path_char(i, j) as! u8);
            j += 1;
        }
        let st = fb_sizer_item_state(i);
        var state: u8[>..] = [];
        if (st == 2) { state.append("truncated"); }
        else if (st == 3) { state.append("cancelled"); }
        else { state.append("done"); }
        items.append("{");
        json::format_key(items, "path"); json::format_string(items, pth); items.append(",");
        let total = fb_sizer_item_total(i);
        json::format_key(items, "total_bytes"); json::format_int(items, total); items.append(",");
        json::format_key(items, "totalBytes"); json::format_int(items, total); items.append(",");
        let files = fb_sizer_item_files(i);
        json::format_key(items, "file_count"); json::format_int(items, files); items.append(",");
        json::format_key(items, "fileCount"); json::format_int(items, files); items.append(",");
        let dirs = fb_sizer_item_dirs(i);
        json::format_key(items, "dir_count"); json::format_int(items, dirs); items.append(",");
        json::format_key(items, "dirCount"); json::format_int(items, dirs); items.append(",");
        json::format_key(items, "state"); json::format_string(items, state);
        items.append("}");
        i += 1;
    }
    items.append("]");
    var batch: u8[>..] = [];
    batch.append("{\"items\":");
    batch.append(items);
    batch.append("}");
    let job_raw = quoted(g_sizer_job);
    emit_event("sizer.batch", copy(job_raw), false, copy(batch));
    if (poll == 2) {
        emit_event("sizer.cancelled", copy(job_raw), false, "{}");
    } else {
        emit_event("sizer.done", copy(job_raw), false, copy(batch));
    }
    g_sizer_active = false;
    g_sizer_job.resize(0, 0);
}

fn handle_sizer(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "sizer.start") {
        var job = get_string(params, "job_id", "");
        let paths_nl = json_string_array_join(json::member(params, "paths"), '\n');
        let ignore_nl = json_string_array_join(json::member(params, "ignore_dirs"), '\n');
        let max_depth = get_int(params, "max_depth", 0);
        var max_entries = get_int(params, "max_entries", 200000);
        if (max_entries <= 0) { max_entries = 200000; }
        var max_ms = get_int(params, "max_ms", 2000);
        if (max_ms <= 0) { max_ms = 2000; }
        if (max_ms > 10000) { max_ms = 10000; }
        g_sizer_job.resize(0, 0);
        g_sizer_job.append(job);
        g_sizer_active = true;
        let ok = fb_sizer_start(copy(paths_nl), copy(ignore_nl), max_depth, max_entries, max_ms);
        if (ok == 0) { g_sizer_active = false; }
        out.append("{\"accepted\":");
        json::format_bool(out, ok != 0);
        out.append("}");
        return true;
    }
    if (method == "sizer.stop") {
        fb_sizer_stop();
        g_sizer_active = false;
        g_sizer_job.resize(0, 0);
        out.append("{\"stopped\":true}");
        return true;
    }
    if (method == "sizer.join") {
        drain_sizer();
        out.append("{\"done\":");
        json::format_bool(out, !g_sizer_active);
        out.append("}");
        return true;
    }
    return false;
}


fn run_capture_argv(argv: const u8[:][>..], runner_out: u8[>..]&) -> i32 {
    var joined: u8[>..] = [];
    for i in argv.len {
        if (i > 0) { joined.push('\n'); }
        joined.append(argv[i]);
    }
    let code = fb_capture_argv(joined, "");
    runner_out.resize(0, 0);
    let n = fb_capture_len();
    var i: i32 = 0;
    while (i < n) {
        runner_out.push(fb_capture_char(i) as! u8);
        i += 1;
    }
    return code;
}

fn handle_archive(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "archive.list") {
        var path = get_string(params, "path", "");
        var argv: const u8[:][>..] = [];
        var magic: u8[>..] = [];
        read_file(path, 0, 4, magic);
        let is_zip = (magic.len >= 2 && magic[0] == 'P' && magic[1] == 'K') || fs::ends_with(path, ".zip");
        if (is_zip) { argv = ["unzip", "-Z1", path]; }
        else { argv = ["tar", "-tf", path]; }
        var captured: u8[>..] = [];
        let list_code = run_capture_argv(copy(argv), captured);
        if (list_code != 0) { return fail("invalid_request", "cannot list archive"); }
        out.append("{\"entries\":[");
        var first = true;
        var line: u8[>..] = [];
        for i in captured.len {
            let b = captured[i];
            if (b == '\n') {
                if (line.len > 0) {
                    if (!first) { out.append(","); }
                    first = false;
                    out.append("{");
                    json::format_key(out, "name"); json::format_string(out, line); out.append(",");
                    json::format_key(out, "size"); json::format_int(out, 0); out.append(",");
                    json::format_key(out, "isDir"); json::format_bool(out, line[line.len - 1] == '/');
                    out.append("}");
                }
                line.resize(0, 0);
            } else {
                line.push(b);
            }
        }
        out.append("]}");
        return true;
    }
    if (method == "archive.create") {
        // Canonical params (Rust sucuri-archive): {dest_dir, name, format, srcs, passphrase}.
        // Legacy Goose params {archive_path|outPath, dest_dir|baseDir} still accepted.
        var archive_path = get_string(params, "archive_path", "");
        if (archive_path.len == 0) { archive_path = get_string(params, "outPath", ""); }
        var base_dir = get_string(params, "dest_dir", "");
        if (base_dir.len == 0) { base_dir = get_string(params, "baseDir", ""); }
        var format = get_string(params, "format", "zip");
        var passphrase = get_string(params, "passphrase", "");
        if (archive_path.len == 0) {
            var name = get_string(params, "name", "archive");
            var has_dot = false;
            for b in name { if (b == '.') { has_dot = true; } }
            if (!has_dot) {
                if (format == "tar.gz") { name.append(".tar.gz"); }
                else if (format == "tar.xz") { name.append(".tar.xz"); }
                else if (format == "tar.bz2") { name.append(".tar.bz2"); }
                else if (format == "7z") { name.append(".7z"); }
                else { name.append(".zip"); }
            }
            archive_path.append(base_dir);
            if (archive_path.len > 0 && archive_path[archive_path.len - 1] != '/') { archive_path.push('/'); }
            archive_path.append(name);
        }
        var members: const u8[:][>..] = [];
        let srcs_node = json::member(params, "srcs");
        if (srcs_node != null) {
            var c = srcs_node.first;
            while c {
                let pstr, ok2 = json::as_string(c);
                if (ok2) { members.push(pstr); }
                c .= c.next;
            }
        }
        let ok = if (members.len > 0) {
            fs::create_archive_srcs(archive_path, format, base_dir, passphrase, copy(members))
        } else {
            fs::create_archive(archive_path, base_dir)
        };
        out.append("{\"path\":");
        json::format_string(out, archive_path);
        out.append(",\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "archive.extract") {
        // Canonical params: {archive, dest_dir, passphrase?}.
        var archive_path = get_string(params, "archive_path", "");
        if (archive_path.len == 0) { archive_path = get_string(params, "archivePath", ""); }
        if (archive_path.len == 0) { archive_path = get_string(params, "archive", ""); }
        var dest = get_string(params, "dest_dir", "");
        if (dest.len == 0) { dest = get_string(params, "destDir", ""); }
        let ok = fs::extract_archive(archive_path, dest);
        out.append("{\"path\":");
        json::format_string(out, dest);
        out.append(",\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    return false;
}

fn handle_hash(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "hash.file") {
        var path = get_string(params, "path", "");
        var argv: const u8[:][>..] = ["sha256sum", path];
        var captured: u8[>..] = [];
        let code = run_capture_argv(copy(argv), captured);
        var digest: u8[>..] = [];
        for b in captured {
            if (b == ' ' || b == '\n') { break; }
            digest.push(b);
        }
        if (code != 0 || digest.len == 0) {
            out.append("{\"digest\":\"\",\"algorithm\":\"sha256\",\"bytes_read\":0}");
            return true;
        }
        let size, _m, _c, _a, _mode, _isdir = fs::stat(path);
        out.append("{\"digest\":");
        json::format_string(out, digest);
        out.append(",\"algorithm\":\"sha256\",\"bytes_read\":");
        json::format_int(out, size);
        out.append("}");
        return true;
    }
    return false;
}

fn handle_watch(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "watch.start") {
        var sub = get_string(params, "sub", "");
        var path = get_string(params, "path", "");
        let ok = fb_watch_add(sub, path) != 0;
        out.append("{\"accepted\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "watch.stop") {
        var sub = get_string(params, "sub", "");
        let ok = fb_watch_remove(sub) != 0;
        out.append("{\"stopped\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    return false;
}

fn config_doc_path(params: json::Node?) -> u8[>..] {
    var dir = get_string(params, "config_dir", "");
    var out: u8[>..] = [];
    if (dir.len > 0) {
        out.append(dir);
        if (out[out.len - 1] != '/') { out.push('/'); }
        out.append("settings.json");
    } else {
        out = config::settings_path();
    }
    return out;
}

fn handle_config(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "config.get_settings") {
        var data: u8[>..] = [];
        out.append("{\"settings\":");
        if (read_file(config_doc_path(params), data) && data.len > 0) {
            out.append(data);
        } else {
            out.append("{}");
        }
        out.append("}");
        return true;
    }
    if (method == "config.save_settings") {
        let node = json::member(params, "settings");
        var raw: u8[>..] = [];
        if (node != null) { write_node(raw, node); } else { raw.append("{}"); }
        write_file_atomic(config_doc_path(params), raw);
        out.append("{\"settings\":");
        out.append(raw);
        out.append("}");
        return true;
    }
    if (method == "config.reset_settings") {
        write_file_atomic(config_doc_path(params), str("{}"));
        out.append("{\"settings\":{}}");
        return true;
    }
    if (method == "config.list_themes") {
        var dir = get_string(params, "config_dir", "");
        var themes_dir: u8[>..] = [];
        themes_dir.append(dir);
        themes_dir.append("/themes");
        out.append("{\"themes\":[");
        var names: u8[>..] = [];
        var first = true;
        if (list_dir(themes_dir, names)) {
            var line: u8[>..] = [];
            for i in names.len {
                let b = names[i];
                if (b == '\n') {
                    if (line.len > 0 && fs::ends_with(line, ".json")) {
                        var file: u8[>..] = [];
                        file.append(themes_dir);
                        file.push('/');
                        file.append(line);
                        var data: u8[>..] = [];
                        if (read_file(file, data) && data.len > 0) {
                            if (!first) { out.append(","); }
                            first = false;
                            out.append(data);
                        }
                    }
                    line.resize(0, 0);
                } else {
                    line.push(b);
                }
            }
        }
        out.append("]}");
        return true;
    }
    if (method == "config.import_theme") {
        let node = json::member(params, "theme");
        if (node == null) { return fail("invalid_request", "config.import_theme requires theme"); }
        var tid = get_string(node, "id", "");
        // Mirror Rust sanitize_name: id becomes a file name, so it must be a
        // plain [A-Za-z0-9_-] token (no '/', '.', or traversal sequences).
        var tid_ok = tid.len >= 1 && tid.len <= 64;
        if (tid_ok) {
            for b in tid {
                let okc = (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '-';
                if (!okc) { tid_ok = false; }
            }
        }
        if (!tid_ok) { return fail("invalid_request", "theme id is not a valid file name"); }
        var dir = get_string(params, "config_dir", "");
        var themes_dir: u8[>..] = [];
        themes_dir.append(dir);
        themes_dir.append("/themes");
        make_dir(themes_dir);
        var file: u8[>..] = [];
        file.append(themes_dir);
        file.append("/");
        file.append(tid);
        file.append(".json");
        var raw: u8[>..] = [];
        write_node(raw, node);
        if (!write_file_atomic(file, raw)) { return fail("io_error", "failed to write theme file"); }
        out.append("{\"theme\":");
        out.append(raw);
        out.append("}");
        return true;
    }
    return false;
}

fn handle_session(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    var dir = get_string(params, "session_dir", "");
    var file: u8[>..] = [];
    file.append(dir);
    if (file.len > 0 && file[file.len - 1] != '/') { file.push('/'); }
    file.append("session.json");
    if (method == "session.save") {
        let node = json::member(params, "session");
        var raw: u8[>..] = [];
        if (node != null) { write_node(raw, node); } else { raw.append("{}"); }
        write_file_atomic(file, raw);
        out.append("{}");
        return true;
    }
    if (method == "session.load") {
        var data: u8[>..] = [];
        out.append("{\"session\":");
        if (read_file(file, data) && data.len > 0) { out.append(data); } else { out.append("null"); }
        out.append("}");
        return true;
    }
    return false;
}

// --- transfers (state machine driven from the main loop) ------------------

var tr_job_counter: i64 = 0;
var tr_active: bool = false;
var tr_cancelled: bool = false;
var tr_job: i64 = 0;
var tr_srcs: u8[..1024][>..] = [];
var tr_dsts: u8[..1024][>..] = [];
var tr_idx: i64 = 0;
var tr_total: i64 = 0;
var tr_done_count: i64 = 0;
var tr_kind: u8[..16] = [];
var tr_dest_dir: u8[>..] = [];
var tr_apply_all: bool = false;
var tr_conflict_emitted: bool = false;
var tr_conflict_choice: i32 = 0;

fn tr_join_path(dir: const u8[:], name: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    out.append(dir);
    if (out.len > 0 && out[out.len - 1] != '/') { out.push('/'); }
    out.append(name);
    return out;
}

fn tr_start_item() {
    if (tr_idx >= tr_total) { return; }
    let src = copy(tr_srcs[tr_idx]);
    let dst = copy(tr_dsts[tr_idx]);
    transfer::start(src, dst, tr_kind == "move");
    tr_conflict_emitted = false;
}

fn tr_job_raw() -> u8[>..] {
    var out: u8[>..] = [];
    json::format_int(out, tr_job);
    return out;
}

fn tr_emit_progress(state: const u8[:]) {
    var params: u8[>..] = [];
    params.append("{\"jobId\":");
    json::format_int(params, tr_job);
    params.append(",\"job_id\":");
    json::format_int(params, tr_job);
    params.append(",\"label\":");
    json::format_string(params, basename_of(tr_srcs[tr_idx]));
    params.append(",\"kind\":");
    json::format_string(params, tr_kind);
    params.append(",\"destDir\":");
    json::format_string(params, tr_dest_dir);
    params.append(",\"dest_dir\":");
    json::format_string(params, tr_dest_dir);
    params.append(",\"total\":");
    json::format_int(params, tr_total);
    params.append(",\"done\":");
    json::format_int(params, tr_done_count);
    params.append(",\"frac\":");
    let frac = if (tr_total > 0) { tr_done_count / tr_total } else { 0.0 };
    json::format_number(params, frac);
    params.append(",\"state\":");
    json::format_string(params, state);
    params.append(",\"src\":");
    json::format_string(params, tr_srcs[tr_idx]);
    params.append(",\"bytes\":");
    json::format_int(params, tr_done_count);
    params.append(",\"bytes_done\":");
    json::format_int(params, tr_done_count);
    params.append("}");
    emit_event("transfer.progress", tr_job_raw(), false, params);
}

fn tr_emit_conflict() {
    var params: u8[>..] = [];
    params.append("{\"jobId\":");
    json::format_int(params, tr_job);
    params.append(",\"job_id\":");
    json::format_int(params, tr_job);
    params.append(",\"src\":");
    json::format_string(params, tr_srcs[tr_idx]);
    params.append(",\"destName\":");
    json::format_string(params, basename_of(tr_dsts[tr_idx]));
    params.append(",\"dest_name\":");
    json::format_string(params, basename_of(tr_dsts[tr_idx]));
    params.append(",\"isDir\":");
    json::format_bool(params, is_dir(tr_srcs[tr_idx]));
    params.append(",\"conflict_id\":");
    json::format_string(params, str(tr_job, "-", tr_idx));
    params.append("}");
    emit_event("transfer.conflict", tr_job_raw(), false, params);
}

fn drain_transfer() {
    if (!tr_active) { return; }
    transfer::poll();
    if (transfer::conflict_state() == 1 && !tr_conflict_emitted) {
        if (tr_apply_all) {
            transfer::set_conflict(2);
        } else {
            tr_emit_conflict();
            tr_conflict_emitted = true;
        }
    }
    if (!transfer::done()) { return; }
    tr_done_count += 1;
    tr_idx += 1;
    tr_conflict_emitted = false;
    if (tr_cancelled) {
        var params: u8[>..] = [];
        params.append("{\"jobId\":");
        json::format_int(params, tr_job);
        params.append(",\"job_id\":");
        json::format_int(params, tr_job);
        params.append(",\"failures\":[]}");
        emit_event("transfer.cancelled", tr_job_raw(), false, params);
        tr_active = false;
        return;
    }
    if (tr_idx >= tr_total) {
        var params: u8[>..] = [];
        params.append("{\"jobId\":");
        json::format_int(params, tr_job);
        params.append(",\"job_id\":");
        json::format_int(params, tr_job);
        params.append(",\"failures\":[]}");
        emit_event("transfer.done", tr_job_raw(), false, params);
        tr_active = false;
        return;
    }
    tr_start_item();
    tr_emit_progress("running");
}

fn handle_transfer(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "transfer.start") {
        tr_job_counter += 1;
        tr_job = tr_job_counter;
        tr_kind.resize(0, 0);
        tr_kind.append(get_string(params, "kind", "copy"));
        tr_dest_dir = get_string(params, "dest_dir", "");
        tr_srcs.resize(0, default<u8[..1024]>());
        tr_dsts.resize(0, default<u8[..1024]>());
        let items = json::member(params, "items");
        if (items != null) {
            var c = items.first;
            while c {
                var src = get_string(c, "src", "");
                var dest_name = get_string(c, "destName", "");
                if (dest_name.len == 0) { dest_name = get_string(c, "dest_name", ""); }
                if (dest_name.len == 0) { dest_name = basename_of(src); }
                var src_slot: u8[..1024] = [];
                src_slot.resize(0, 0); src_slot.append(src);
                tr_srcs.push(src_slot);
                var dst_slot: u8[..1024] = [];
                dst_slot.resize(0, 0); dst_slot.append(tr_join_path(tr_dest_dir, dest_name));
                tr_dsts.push(dst_slot);
                c .= c.next;
            }
        }
        tr_total = tr_srcs.len;
        tr_idx = 0;
        tr_done_count = 0;
        tr_cancelled = false;
        tr_apply_all = false;
        tr_active = tr_total > 0;
        if (tr_active) {
            tr_start_item();
            tr_emit_progress("running");
        }
        out.append("{\"job_id\":");
        json::format_int(out, tr_job);
        out.append("}");
        return true;
    }
    if (method == "transfer.pause") {
        transfer::set_paused(true);
        out.append("{\"accepted\":true}");
        return true;
    }
    if (method == "transfer.resume") {
        transfer::set_paused(false);
        out.append("{\"accepted\":true}");
        return true;
    }
    if (method == "transfer.cancel") {
        tr_cancelled = true;
        transfer::request_cancel();
        if (transfer::conflict_state() == 1) { transfer::set_conflict(3); }
        out.append("{\"accepted\":true}");
        return true;
    }
    if (method == "transfer.resolve") {
        var choice = get_string(params, "choice", "skip");
        let apply_all = get_bool(params, "apply_all", false);
        if (apply_all) { tr_apply_all = true; }
        if (choice == "overwrite" || choice == "merge") {
            transfer::set_conflict(2);
        } else if (choice == "keep_both") {
            // Enqueue a suffixed copy, skip the conflicting destination.
            var dst = copy(tr_dsts[tr_idx]);
            var alt = copy(dst);
            alt.append(" (copy)");
            var keep_src: u8[..1024] = [];
            keep_src.resize(0, 0); keep_src.append(tr_srcs[tr_idx]);
            tr_srcs.push(keep_src);
            var keep_dst: u8[..1024] = [];
            keep_dst.resize(0, 0); keep_dst.append(alt);
            tr_dsts.push(keep_dst);
            tr_total += 1;
            transfer::set_conflict(3);
        } else {
            transfer::set_conflict(3);
        }
        out.append("{\"accepted\":true}");
        return true;
    }
    return false;
}

// --- pty -------------------------------------------------------------------

var g_pty_session: u8[>..] = [];
var g_pty_exited: bool = false;

fn sanitize_utf8(data: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    var i: i64 = 0;
    while (i < data.len) {
        let b = data[i];
        if (b < 0x80) { out.push(b); i += 1; continue; }
        var need: i64 = 0;
        if (b >= 0xC2 && b <= 0xDF) { need = 1; }
        else if (b >= 0xE0 && b <= 0xEF) { need = 2; }
        else if (b >= 0xF0 && b <= 0xF4) { need = 3; }
        var valid = need > 0 && i + need < data.len;
        if (valid) {
            for j in need {
                let cb = data[i + 1 + j];
                if (cb < 0x80 || cb > 0xBF) { valid = false; break; }
            }
        }
        if (valid) {
            for j in (need + 1) { out.push(data[i + j]); }
            i += need + 1;
        } else {
            i += 1;
        }
    }
    return out;
}

fn drain_pty() {
    if (!fs::pty_is_open()) { return; }
    let chunk = fs::pty_read_raw();
    if (chunk.len == 0) {
        if (fs::pty_eof() && !g_pty_exited) {
            g_pty_exited = true;
            var params: u8[>..] = [];
            params.append("{\"id\":");
            json::format_string(params, g_pty_session);
            params.append(",\"exit_code\":-1}");
            emit_event("pty.exit", quoted(g_pty_session), true, params);
            fs::pty_stop();
        }
        return;
    }
    var params: u8[>..] = [];
    params.append("{\"id\":");
    json::format_string(params, g_pty_session);
    params.append(",\"chunk\":");
    json::format_string(params, sanitize_utf8(chunk));
    params.append("}");
    emit_event("pty.data", quoted(g_pty_session), true, params);
}

fn handle_pty(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "pty.open") {
        // Canonical param is "id" (Rust sucuri-pty); "session_id" was the old Goose-only name.
        g_pty_session = get_string(params, "id", "");
        if (g_pty_session.len == 0) { g_pty_session = get_string(params, "session_id", "main"); }
        var shell = get_string(params, "shell", "");
        if (shell.len == 0) { shell = get_string(params, "app", ""); }
        var cwd = get_string(params, "cwd", "");
        let cols = get_int(params, "cols", 80) as i32;
        let rows = get_int(params, "rows", 24) as i32;
        g_pty_exited = false;
        let ok = fs::pty_start2(shell, cwd, cols, rows);
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "pty.write") {
        var data = get_string(params, "data", "");
        fs::pty_send(data);
        out.append("{}");
        return true;
    }
    if (method == "pty.resize") {
        let cols = get_int(params, "cols", 80) as i32;
        let rows = get_int(params, "rows", 24) as i32;
        fs::pty_resize(cols, rows);
        out.append("{}");
        return true;
    }
    if (method == "pty.close") {
        fs::pty_stop();
        out.append("{}");
        return true;
    }
    return false;
}

// --- watch drain -------------------------------------------------------------

fn drain_watch() {
    loop {
        let n = fb_watch_peek_len();
        if (n < 0) { break; }
        var sub: u8[>..] = [];
        for i in n { sub.push(fb_watch_peek_char(i) as! u8); }
        var path: u8[>..] = [];
        let plen = fb_watch_path_len(sub);
        if (plen >= 0) {
            for i in plen { path.push(fb_watch_path_char(i) as! u8); }
        }
        fb_watch_pop();
        var params: u8[>..] = [];
        params.append("{\"sub\":");
        json::format_string(params, sub);
        params.append(",\"path\":");
        json::format_string(params, path);
        params.append("}");
        emit_event("watch.event", quoted(sub), true, params);
    }
}

// --- system (subset; launch features via gio/exec shims) ---------------------


fn desktop_file_for_id(app_id: const u8[:]) -> u8[>..] {
    var result: u8[>..] = [];
    result.append(app_id);
    var home: u8[>..] = [];
    var candidate: u8[>..] = [];
    if (env("HOME", home) && home.len > 0) {
        candidate.append(home);
        candidate.append("/.local/share/applications/");
        candidate.append(app_id);
        if (file_exists(candidate)) { result = copy(candidate); }
    }
    var local: u8[>..] = [];
    local.append("/usr/local/share/applications/");
    local.append(app_id);
    if (file_exists(local) && result == app_id) { result = copy(local); }
    var syspath: u8[>..] = [];
    syspath.append("/usr/share/applications/");
    syspath.append(app_id);
    if (file_exists(syspath) && result == app_id) { result = copy(syspath); }
    return result;
}

fn join_nl(parts: const u8[:][>..]) -> u8[>..] {
    var out: u8[>..] = [];
    for i in parts.len {
        if (i > 0) { out.push('\n'); }
        out.append(parts[i]);
    }
    return out;
}

// --- system.drives (lsblk, mirroring PySide _sysinfo_mount / Rust devices) --
var g_drive_seen_mounts: u8[..1024][>..] = [];
var g_drive_seen_devices: u8[..1024][>..] = [];
var g_drive_first: bool = true;
var g_drives_cache: u8[>..] = [];
var g_drives_cache_ms: i64 = 0;

fn drive_is_virtual(fstype: const u8[:]) -> bool {
    let vfs: const u8[:][>..] = ["autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs", "cpuset", "debugfs", "devpts", "devtmpfs", "fusectl", "hugetlbfs", "mqueue", "nsfs", "overlay", "pipefs", "proc", "pstore", "ramfs", "rootfs", "securityfs", "sockfs", "squashfs", "sysfs", "tmpfs", "tracefs"];
    for v in vfs {
        if (fstype == v) { return true; }
    }
    return false;
}

fn drive_starts_with(s: const u8[:], prefix: const u8[:]) -> bool {
    if (s.len < prefix.len) { return false; }
    var i: i64 = 0;
    while (i < prefix.len) {
        if (s[i] != prefix[i]) { return false; }
        i += 1;
    }
    return true;
}

fn drive_is_system_mount(mp: const u8[:]) -> bool {
    if (mp == "/") { return false; }
    if (drive_starts_with(mp, "/run/media/") || drive_starts_with(mp, "/media/") || drive_starts_with(mp, "/mnt/")) { return false; }
    let prefixes: const u8[:][>..] = ["/boot", "/snap", "/sys", "/proc", "/dev", "/run", "/var/lib/docker", "/var/lib/containers", "/var/snap", "/etc", "/nix"];
    for p in prefixes {
        if (mp == p) { return true; }
        var with_slash: u8[>..] = [];
        with_slash.append(p);
        with_slash.push('/');
        if (drive_starts_with(mp, with_slash)) { return true; }
    }
    return false;
}

fn drive_seen(list: u8[..1024][>..]&, s: const u8[:]) -> bool {
    for i in list.len {
        if (metadata::path_equal(list[i], s)) { return true; }
    }
    return false;
}

fn drive_mark_seen(list: u8[..1024][>..]&, s: const u8[:]) {
    var slot: u8[..1024] = [];
    slot.resize(0, 0);
    slot.append(s);
    list.push(slot);
}

fn drive_name_for(mp: const u8[:], device: const u8[:], label_in: const u8[:]) -> u8[>..] {
    var out: u8[>..] = [];
    if (mp == "/") {
        out.append("System (");
        out.append(device);
        out.append(")");
        return out;
    }
    let label = metadata::trim_slice(label_in);
    if (label.len > 0) {
        out.append(label);
        return out;
    }
    var base_start: i64 = 0;
    var i: i64 = 0;
    while (i < mp.len) {
        if (mp[i] == '/') { base_start = i + 1; }
        i += 1;
    }
    if (base_start >= mp.len) {
        out.append(device);
        return out;
    }
    var j = base_start;
    while (j < mp.len) {
        var b = mp[j];
        if (j == base_start && b >= 'a' && b <= 'z') { b = (b - 32) as! u8; }
        out.push(b);
        j += 1;
    }
    if (out.len == 0) { out.append(device); }
    return out;
}

fn drive_emit(device: const u8[:], fstype: const u8[:], label: const u8[:], mp: const u8[:], out: u8[>..]&) {
    if (fstype.len > 0 && drive_is_virtual(fstype)) { return; }
    if (drive_is_system_mount(mp)) { return; }
    if (drive_seen(g_drive_seen_mounts, mp)) { return; }
    let is_dev = drive_starts_with(device, "/dev/");
    if (is_dev && drive_seen(g_drive_seen_devices, device)) { return; }
    var total: i64 = 0;
    var freeb: i64 = 0;
    if (fb_statfs(mp, total, freeb) == 0 || total <= 0) { return; }
    drive_mark_seen(g_drive_seen_mounts, mp);
    if (is_dev) { drive_mark_seen(g_drive_seen_devices, device); }
    if (freeb > total) { freeb = total; }
    if (freeb < 0) { freeb = 0; }
    if (!g_drive_first) { out.append(","); }
    g_drive_first = false;
    out.append("{");
    json::format_key(out, "name"); json::format_string(out, drive_name_for(mp, device, label)); out.append(",");
    json::format_key(out, "path"); json::format_string(out, mp); out.append(",");
    json::format_key(out, "free"); json::format_int(out, freeb); out.append(",");
    json::format_key(out, "total"); json::format_int(out, total);
    out.append("}");
}

recursive fn walk_drive_nodes(node: json::Node?, out: u8[>..]&) {
    guard node else { return; }
    match node.val {
        Arr => {
            var c = node.first;
            while c {
                walk_drive_nodes(c, out);
                c .= c.next;
            }
        },
        Obj => {
            let device, dok = json::as_string(json::member(node, "path"));
            let fstype, fok = json::as_string(json::member(node, "fstype"));
            let label, lok = json::as_string(json::member(node, "label"));
            if (dok || fok || lok) {
                var mps: u8[..1024][>..] = [];
                let mps_node = json::member(node, "mountpoints");
                if (mps_node != null) {
                    var c = mps_node.first;
                    while c {
                        let ms, mok = json::as_string(c);
                        if (mok && ms.len > 0) {
                            var slot: u8[..1024] = [];
                            slot.resize(0, 0); slot.append(ms);
                            mps.push(slot);
                        }
                        c .= c.next;
                    }
                }
                if (mps.len == 0) {
                    let ms, mok = json::as_string(json::member(node, "mountpoint"));
                    if (mok && ms.len > 0) {
                        var slot: u8[..1024] = [];
                        slot.resize(0, 0); slot.append(ms);
                        mps.push(slot);
                    }
                }
                for i in mps.len {
                    drive_emit(device, fstype, label, mps[i], out);
                }
            }
            let children = json::member(node, "children");
            if (children != null) { walk_drive_nodes(children, out); }
            let blockdevs = json::member(node, "blockdevices");
            if (blockdevs != null) { walk_drive_nodes(blockdevs, out); }
        },
        _ => {},
    }
}

fn capture_argv(argv: const u8[:][>..]) -> u8[>..] {
    var joined = join_nl(copy(argv));
    fb_capture_argv(joined, "");
    var data: u8[>..] = [];
    let n = fb_capture_len();
    var i: i32 = 0;
    while (i < n) {
        data.push(fb_capture_char(i) as! u8);
        i += 1;
    }
    return data;
}

fn trim_bytes(data: const u8[:]) -> u8[>..] {
    var start: i64 = 0;
    var end = data.len;
    while (start < end && (data[start] == ' ' || data[start] == '\n' || data[start] == '\r' || data[start] == '\t')) { start += 1; }
    while (end > start && (data[end - 1] == ' ' || data[end - 1] == '\n' || data[end - 1] == '\r' || data[end - 1] == '\t')) { end -= 1; }
    var out: u8[>..] = [];
    for i in start..end { out.push(data[i]); }
    return out;
}

fn handle_system(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (method == "system.search_emojis") {
        let query = get_string(params, "query", "");
        let category = get_string(params, "category", "");
        var limit = get_int(params, "limit", 240);
        if (limit <= 0) { limit = 240; }
        if (limit > 2000) { limit = 2000; }
        let result = emoji::search_json(query, category, limit);
        out.append(result);
        return true;
    }
    if (method == "system.home") {
        out.append("{\"path\":");
        json::format_string(out, config::home_dir());
        out.append("}");
        return true;
    }
    if (method == "system.open_files" || method == "system.open_path") {
        var paths: u8[..1024][>..] = [];
        if (method == "system.open_path") {
            var slot: u8[..1024] = [];
            slot.resize(0, 0);
            slot.append(get_string(params, "path", ""));
            paths.push(slot);
        } else {
            let node = json::member(params, "paths");
            if (node != null) {
                var c = node.first;
                while c {
                    let s, ok = json::as_string(c);
                    if (ok && s.len > 0) {
                        var slot: u8[..1024] = [];
                        slot.resize(0, 0);
                        slot.append(s);
                        paths.push(slot);
                    }
                    c .= c.next;
                }
            }
        }
        if (paths.len == 0) { return false; }
        // Resolve each file's default app via xdg-mime and launch
        // consecutive same-app runs once via gio (fallback: gio open).
        var launched_all = true;
        var i: i64 = 0;
        while (i < paths.len) {
            var mime = trim_bytes(capture_argv(["xdg-mime", "query", "filetype", copy(paths[i])]));
            var app_id = trim_bytes(capture_argv(["xdg-mime", "query", "default", copy(mime)]));
            var joined: u8[>..] = [];
            var j = i;
            while (j < paths.len) {
                var mime_j = trim_bytes(capture_argv(["xdg-mime", "query", "filetype", copy(paths[j])]));
                var app_j = trim_bytes(capture_argv(["xdg-mime", "query", "default", copy(mime_j)]));
                if (app_j != app_id) { break; }
                if (j > i) { joined.push('\n'); }
                joined.append(paths[j]);
                j += 1;
            }
            if (app_id.len == 0) {
                if (fb_gio_open(joined) != 0) { launched_all = false; }
            } else {
                let desktop = desktop_file_for_id(app_id);
                if (fb_gio_launch(desktop, joined) != 0 && fb_gio_open(joined) != 0) {
                    launched_all = false;
                }
            }
            i = j;
        }
        if (!launched_all) { return false; }
        out.append("{}");
        return true;
    }
    if (method == "system.open_with_app") {
        var path = get_string(params, "path", "");
        var app_id = get_string(params, "app_id", "");
        var group: const u8[:][>..] = [path];
        let desktop = desktop_file_for_id(app_id);
        if (fb_gio_launch(desktop, join_nl(copy(group))) == 0 || fb_gio_open(join_nl(copy(group))) == 0) {
            out.append("{}");
            return true;
        }
        return false;
    }
    if (method == "system.open_terminal") {
        var dir = get_string(params, "dir", "");
        var app = get_string(params, "app", "");
        var term: u8[>..] = [];
        if (app.len > 0) { term.append(app); }
        else if (!env("TERMINAL", term)) { term.append("x-terminal-emulator"); }
        let ok = fb_spawn_argv_cwd(term, dir) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.run_program") {
        var path = get_string(params, "path", "");
        let ok = fb_spawn_argv(path) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.run_program_in_terminal") {
        var path = get_string(params, "path", "");
        var app = get_string(params, "app", "");
        var term: u8[>..] = [];
        if (app.len > 0) { term.append(app); }
        else if (!env("TERMINAL", term)) { term.append("x-terminal-emulator"); }
        var joined: u8[>..] = [];
        joined.append(term);
        joined.push('\n');
        joined.append("-e");
        joined.push('\n');
        joined.append(path);
        let ok = fb_spawn_argv(joined) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.open_editor") {
        var path = get_string(params, "path", "");
        var app = get_string(params, "app", "");
        if (app.len == 0) { app = get_string(params, "editor", ""); }
        if (app.len == 0) {
            var visual: u8[>..] = [];
            if (env("VISUAL", visual) && visual.len > 0) { app = copy(visual); }
        }
        if (app.len == 0) {
            var editor: u8[>..] = [];
            if (env("EDITOR", editor) && editor.len > 0) { app = copy(editor); }
        }
        if (app.len == 0) {
            let ok = fb_gio_open(path) == 0;
            out.append("{\"ok\":");
            json::format_bool(out, ok);
            out.append("}");
            return true;
        }
        var joined: u8[>..] = [];
        joined.append(app);
        joined.push('\n');
        joined.append(path);
        let ok = fb_spawn_argv(joined) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.set_default_app") {
        var mime = get_string(params, "mime", "");
        var app_id = get_string(params, "app_id", "");
        var argv: const u8[:][>..] = ["xdg-mime", "default", app_id, mime];
        let code = run_capture_argv(copy(argv), out);
        out.resize(0, 0);
        out.append("{\"ok\":");
        json::format_bool(out, code == 0);
        out.append("}");
        return true;
    }
    if (method == "system.set_wallpaper") {
        var path = get_string(params, "path", "");
        var uri: u8[>..] = [];
        uri.append("file://");
        uri.append(path);
        var j1: u8[>..] = [];
        j1.append("gsettings\nset\norg.gnome.desktop.background\npicture-uri\n");
        j1.append(uri);
        var j2: u8[>..] = [];
        j2.append("gsettings\nset\norg.gnome.desktop.background\npicture-uri-dark\n");
        j2.append(uri);
        let c1 = fb_capture_argv(j1, "");
        let c2 = fb_capture_argv(j2, "");
        out.append("{\"ok\":");
        json::format_bool(out, c1 == 0 || c2 == 0);
        out.append("}");
        return true;
    }
    if (method == "system.is_default_manager") {
        var argv: const u8[:][>..] = ["xdg-mime", "query", "default", "inode/directory"];
        var sink: u8[>..] = [];
        run_capture_argv(copy(argv), sink);
        let current = trim_bytes(sink);
        out.append("{\"is_default\":");
        json::format_bool(out, current == "sucuri.desktop");
        out.append("}");
        return true;
    }
    if (method == "system.set_default_manager") {
        var enable = get_bool(params, "enable", true);
        var ok = false;
        if (enable) {
            var dir: u8[>..] = [];
            dir.append(config::home_dir());
            dir.append("/.local/share/applications");
            make_dir(dir);
            var file: u8[>..] = [];
            file.append(dir);
            file.append("/sucuri.desktop");
            var content: u8[>..] = [];
            content.append("[Desktop Entry]\nType=Application\nName=Sucuri\nExec=sucuri %F\nIcon=sucuri\nTerminal=false\nStartupNotify=false\nStartupWMClass=sucuri\nMimeType=inode/directory;\n");
            write_file_atomic(file, content);
            var argv: const u8[:][>..] = ["xdg-mime", "default", "sucuri.desktop", "inode/directory"];
            var sink: u8[>..] = [];
            ok = run_capture_argv(copy(argv), sink) == 0;
        } else {
            var argv: const u8[:][>..] = ["xdg-mime", "default", "org.gnome.Nautilus.desktop", "inode/directory"];
            var sink: u8[>..] = [];
            ok = run_capture_argv(copy(argv), sink) == 0;
        }
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.clipboard_write") {
        var text = get_string(params, "text", "");
        let ok = fb_clipboard_write(text, 0) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.clipboard_write_files") {
        var payload: u8[>..] = [];
        let node = json::member(params, "paths");
        if (node != null) {
            var c = node.first;
            while c {
                let s, ok = json::as_string(c);
                if (ok && s.len > 0) {
                    payload.append("file://");
                    payload.append(s);
                    payload.push('\n');
                }
                c .= c.next;
            }
        }
        let ok = fb_clipboard_write(payload, 1) != 0;
        out.append("{\"ok\":");
        json::format_bool(out, ok);
        out.append("}");
        return true;
    }
    if (method == "system.clipboard_read_text") {
        var argv: const u8[:][>..] = ["wl-paste", "--no-newline"];
        var sink: u8[>..] = [];
        var code = run_capture_argv(copy(argv), sink);
        if (code != 0) {
            var argv2: const u8[:][>..] = ["xclip", "-selection", "clipboard", "-o"];
            code = run_capture_argv(copy(argv2), sink);
        }
        out.append("{\"text\":");
        json::format_string(out, sink);
        out.append("}");
        return true;
    }
    if (method == "system.log_error") {
        var msg = get_string(params, "message", "");
        var cat = get_string(params, "category", "");
        var log = bug_log_path();
        var line: u8[>..] = [];
        line.append(cat);
        line.append(": ");
        line.append(msg);
        line.push('\n');
        append_file(log, line);
        out.append("{}");
        return true;
    }
    if (method == "system.read_log") {
        var log = bug_log_path();
        var data: u8[>..] = [];
        if (!read_file(log, data)) { data.resize(0, 0); }
        out.append("{\"text\":");
        json::format_string(out, data);
        out.append("}");
        return true;
    }
    if (method == "system.set_undo_status") {
        out.append("{}");
        return true;
    }
    if (method == "system.exec_args" || method == "system.clipboard_save_image") {
        return fail("unsupported_method", str(method, " is not served by the Goose worker"));
    }
    if (method == "system.clipboard_read_files") {
        var sink: u8[>..] = [];
        var argv: const u8[:][>..] = ["wl-paste", "--type", "text/uri-list", "--no-newline"];
        var code = run_capture_argv(copy(argv), sink);
        if (code != 0) {
            var argv2: const u8[:][>..] = ["xclip", "-selection", "clipboard", "-t", "text/uri-list", "-o"];
            code = run_capture_argv(copy(argv2), sink);
        }
        out.append("{\"paths\":[");
        var first = true;
        var line: u8[>..] = [];
        for i in sink.len + 1 {
            let b = if (i < sink.len) { sink[i] } else { '\n' };
            if (b == '\n') {
                if (line.len > 7 && line[0] == 'f' && line[1] == 'i' && line[2] == 'l' && line[3] == 'e' && line[4] == ':' && line[5] == '/' && line[6] == '/') {
                    if (!first) { out.append(","); }
                    first = false;
                    var decoded: u8[>..] = [];
                    var j: i64 = 7;
                    while (j < line.len) {
                        if (line[j] == '%' && j + 2 < line.len && line[j + 1] == '2' && line[j + 2] == '0') {
                            decoded.push(' ');
                            j += 3;
                        } else {
                            decoded.push(line[j]);
                            j += 1;
                        }
                    }
                    json::format_string(out, decoded);
                }
                line.resize(0, 0);
            } else {
                line.push(b);
            }
        }
        out.append("],\"cut\":false}");
        return true;
    }
    if (method == "system.open_with") {
        var path = get_string(params, "path", "");
        var mime = trim_bytes(capture_argv(["xdg-mime", "query", "filetype", copy(path)]));
        var default_id = trim_bytes(capture_argv(["xdg-mime", "query", "default", copy(mime)]));
        var app_ids: u8[..256][>..] = [];
        var app_names: u8[..256][>..] = [];
        var app_exact: bool[>..] = [];
        var dirs: u8[..1024][>..] = [];
        var home: u8[>..] = [];
        if (env("HOME", home) && home.len > 0) {
            var local: u8[..1024] = [];
            local.resize(0, 0); local.append(home); local.append("/.local/share/applications");
            dirs.push(local);
        }
        var d2: u8[..1024] = []; d2.resize(0, 0); d2.append("/usr/local/share/applications"); dirs.push(d2);
        var d3: u8[..1024] = []; d3.resize(0, 0); d3.append("/usr/share/applications"); dirs.push(d3);
        for dir in dirs {
            var names: u8[>..] = [];
            if (!list_dir(dir, names)) { continue; }
            var fname: u8[>..] = [];
            for i in names.len + 1 {
                let b = if (i < names.len) { names[i] } else { '\n' };
                if (b == '\n') {
                    if (fname.len > 8 && fname[fname.len - 8] == '.' && fname[fname.len - 7] == 'd') {
                        var full: u8[>..] = [];
                        full.append(dir);
                        full.push('/');
                        full.append(fname);
                        var content: u8[>..] = [];
                        if (read_file(full, content)) {
                            var app_name: u8[>..] = [];
                            var exact = false;
                            var wildcard = false;
                            var in_entry = false;
                            var line: u8[>..] = [];
                            for j in content.len + 1 {
                                let cb = if (j < content.len) { content[j] } else { '\n' };
                                if (cb == '\n') {
                                    if (line.len > 0 && line[0] == '[') {
                                        in_entry = line == "[Desktop Entry]";
                                    } else if (in_entry && line.len > 5 && line[0] == 'N' && line[1] == 'a' && line[2] == 'm' && line[3] == 'e' && line[4] == '=' && app_name.len == 0) {
                                        for k in 5..line.len { app_name.push(line[k]); }
                                    } else if (in_entry && line.len > 9 && line[0] == 'M' && line[1] == 'i' && line[2] == 'm' && line[3] == 'e' && line[4] == 'T' && line[5] == 'y' && line[6] == 'p' && line[7] == 'e' && line[8] == '=') {
                                        var mt: u8[>..] = [];
                                        for k in 9..line.len {
                                            if (line[k] == ';') {
                                                if (mt == mime) { exact = true; }
                                                if (mt.len > 2 && mt[mt.len - 2] == '/' && mt[mt.len - 1] == '*') {
                                                    var prefix: u8[>..] = [];
                                                    for q in (mt.len - 1) { prefix.push(mt[q]); }
                                                    if (mime.len >= prefix.len && mime[0] == prefix[0]) {
                                                        var pm = true;
                                                        for q in prefix.len { if (mime[q] != prefix[q]) { pm = false; break; } }
                                                        if (pm) { wildcard = true; }
                                                    }
                                                }
                                                mt.resize(0, 0);
                                            } else {
                                                mt.push(line[k]);
                                            }
                                        }
                                        if (mt == mime) { exact = true; }
                                    }
                                    line.resize(0, 0);
                                } else {
                                    line.push(cb);
                                }
                            }
                            if (app_name.len > 0 && (exact || wildcard)) {
                                var id_slot: u8[..256] = []; id_slot.resize(0, 0); id_slot.append(fname);
                                var name_slot: u8[..256] = []; name_slot.resize(0, 0); name_slot.append(app_name);
                                app_ids.push(id_slot);
                                app_names.push(name_slot);
                                app_exact.push(exact);
                            }
                        }
                    }
                    fname.resize(0, 0);
                } else {
                    fname.push(b);
                }
            }
        }
        // sort: exact matches first, then by name (bubble, small n)
        for a in app_names.len {
            for b in (app_names.len - a - 1) {
                let swap = (!app_exact[b] && app_exact[b + 1])
                    || (app_exact[b] == app_exact[b + 1] && bytes_less(app_names[b + 1], app_names[b]));
                if (swap) {
                    let ti = copy(app_ids[b]); app_ids[b] = copy(app_ids[b + 1]); app_ids[b + 1] = copy(ti);
                    let tn = copy(app_names[b]); app_names[b] = copy(app_names[b + 1]); app_names[b + 1] = copy(tn);
                    let te = app_exact[b]; app_exact[b] = app_exact[b + 1]; app_exact[b + 1] = te;
                }
            }
        }
        out.append("{\"mime\":");
        json::format_string(out, mime);
        out.append(",\"apps\":[");
        for i in app_ids.len {
            if (i > 0) { out.append(","); }
            out.append("{\"id\":");
            json::format_string(out, app_ids[i]);
            out.append(",\"name\":");
            json::format_string(out, app_names[i]);
            out.append(",\"default\":");
            json::format_bool(out, app_ids[i] == default_id);
            out.append(",\"recommended\":");
            json::format_bool(out, app_exact[i]);
            out.append("}");
        }
        out.append("]}");
        return true;
    }
    return false;
}

fn bytes_less(a: const u8[:], b: const u8[:]) -> bool {
    var i: i64 = 0;
    while (i < a.len && i < b.len) {
        if (a[i] != b[i]) { return a[i] < b[i]; }
        i += 1;
    }
    return a.len < b.len;
}

fn handle_new(method: const u8[:], params: json::Node?, out: u8[>..]&) -> bool {
    if (handle_fs_new(method, params, out)) { return true; }
    if (handle_thumb(method, params, out)) { return true; }
    if (handle_pdf(method, params, out)) { return true; }
    if (handle_search(method, params, out)) { return true; }
    if (handle_sizer(method, params, out)) { return true; }
    if (handle_archive(method, params, out)) { return true; }
    if (handle_hash(method, params, out)) { return true; }
    if (handle_watch(method, params, out)) { return true; }
    if (handle_config(method, params, out)) { return true; }
    if (handle_session(method, params, out)) { return true; }
    if (handle_transfer(method, params, out)) { return true; }
    if (handle_pty(method, params, out)) { return true; }
    if (handle_system(method, params, out)) { return true; }
    return false;
}

fn hello_result(out: u8[>..]&) {
    out.append("{\"protocol_version\":1,\"module\":");
    json::format_string(out, g_module);
    out.append(",\"module_version\":\"0.1.0\",\"backend\":\"goose\",\"capabilities\":{\"methods\":[");
    var methods: const u8[:][>..] = [];
    if (g_module == "fs") {
        methods = ["fs.list", "fs.stat", "fs.read_text", "fs.mutate", "fs.set_starred", "fs.starred_paths", "fs.set_emblems", "fs.set_emoji", "fs.get_folder_view", "fs.set_folder_view", "fs.remove_recent", "fs.record_recent", "fs.list_recent", "fs.get_metadata", "fs.set_metadata", "fs.extract_text", "fs.git_status", "fs.probe_media", "fs.admin", "fs.list_trash", "fs.xbel_entries", "fs.import_xbel", "fs.shutdown"];
    } else if (g_module == "thumb") {
        methods = ["thumb.cache_key", "thumb.cache_get", "thumb.cache_put", "thumb.cache_total", "thumb.cache_evict", "thumb.freedesktop_name", "thumb.generate", "thumb.kind", "thumb.shutdown"];
    } else if (g_module == "pdf") {
        methods = ["pdf.info", "pdf.pages", "pdf.render_page", "pdf.render_thumb", "pdf.extract_text", "pdf.shutdown"];
    } else if (g_module == "search") {
        methods = ["search.start", "search.cancel", "search.shutdown"];
    } else if (g_module == "sizer") {
        methods = ["sizer.start", "sizer.stop", "sizer.join", "sizer.shutdown"];
    } else if (g_module == "archive") {
        methods = ["archive.list", "archive.create", "archive.extract", "archive.shutdown"];
    } else if (g_module == "hash") {
        methods = ["hash.file", "hash.shutdown"];
    } else if (g_module == "watch") {
        methods = ["watch.start", "watch.stop", "watch.shutdown"];
    } else if (g_module == "config") {
        methods = ["config.get_settings", "config.save_settings", "config.reset_settings", "config.list_themes", "config.import_theme", "config.shutdown"];
    } else if (g_module == "session") {
        methods = ["session.save", "session.load", "session.shutdown"];
    } else if (g_module == "transfer") {
        methods = ["transfer.start", "transfer.pause", "transfer.resume", "transfer.cancel", "transfer.resolve", "transfer.shutdown"];
    } else if (g_module == "pty") {
        methods = ["pty.open", "pty.write", "pty.resize", "pty.close", "pty.shutdown"];
    } else if (g_module == "system") {
        methods = ["system.home", "system.search_emojis", "system.places", "system.templates_dir", "system.bookmarks_dir", "system.get_bookmarks", "system.set_bookmarks", "system.drives", "system.mountable", "system.mount", "system.unmount", "system.eject", "system.list_actions", "system.run_action", "system.open_path", "system.open_files", "system.open_terminal", "system.open_editor", "system.run_program", "system.run_program_in_terminal", "system.open_with", "system.exec_args", "system.open_with_app", "system.set_default_app", "system.set_wallpaper", "system.is_default_manager", "system.set_default_manager", "system.log_error", "system.read_log", "system.clipboard_write", "system.clipboard_write_files", "system.clipboard_read_files", "system.clipboard_read_text", "system.clipboard_save_image", "system.set_undo_status", "system.shutdown"];
    }
    for i in methods.len {
        if (i > 0) { out.append(","); }
        json::format_string(out, methods[i]);
    }
    out.append("],\"streaming_events\":true,\"cancellation\":false},\"limits\":{\"max_frame_bytes\":16777216,\"max_inflight_requests\":32},\"errors\":[\"invalid_request\",\"unsupported_method\",\"unsupported_version\",\"invalid_path\",\"not_found\",\"permission_denied\",\"already_exists\",\"conflict\",\"cancelled\",\"timeout\",\"overloaded\",\"closed\",\"io_error\",\"internal_error\"]}");
}

fn dispatch(method: const u8[:], params: json::Node?, id_raw: const u8[:]) {
    var result: u8[>..] = [];
    g_error_written = false;
    g_current_id.resize(0, 0);
    g_current_id.append(id_raw);
    if (handle_new(method, params, result)) {
        if (!g_error_written) { write_response(id_raw, result); }
        return;
    }
    let legacy = translate_method(method);
    g_capture.resize(0, 0);
    handle_request(legacy, params, g_capture);
    // The legacy handler writes `"result":<json>` or `"error":"<msg>"`
    // (no enclosing braces).  Extract the raw value by prefix instead of
    // re-parsing the whole payload (listings can be huge).
    var raw: u8[>..] = [];
    var is_error = false;
    if (g_capture.len > 9 && g_capture[0] == '"' && g_capture[1] == 'r') {
        for i in 9..g_capture.len { raw.push(g_capture[i]); }
    } else if (g_capture.len > 9 && g_capture[1] == 'e') {
        is_error = true;
        for i in 8..g_capture.len { raw.push(g_capture[i]); }
    } else {
        write_error(id_raw, "internal_error", "legacy handler produced no result");
        return;
    }
    if (is_error) {
        var message: u8[>..] = [];
        var doc: json::Node[>..] = [];
        var decoded: u8[>..] = [];
        let node, perr = json::parse(raw, doc, decoded);
        var extracted = false;
        if (node != null && perr.len == 0) {
            let msg, okm = json::as_string(node);
            if (okm) {
                for b in msg { message.push(b); }
                extracted = true;
            }
        }
        if (!extracted) { message.append("worker error"); }
        write_error(id_raw, error_code_for(message), message);
        return;
    }
    if (method == "fs.read_text" || method == "fs.extract_text") {
        if (raw.len > 0 && raw[0] == '"') {
            var wrapped: u8[>..] = [];
            wrapped.append("{\"text\":");
            wrapped.append(raw);
            wrapped.append(",\"truncated\":false}");
            write_response(id_raw, wrapped);
            return;
        }
    }
    if (method == "fs.probe_media") {
        if (raw.len > 0 && raw[0] == '"') {
            var doc: json::Node[>..] = [];
            var decoded: u8[>..] = [];
            let inner, perr = json::parse(raw, doc, decoded);
            if (inner != null && perr.len == 0) {
                let text, is_str = json::as_string(inner);
                if (is_str) {
                    var doc2: json::Node[>..] = [];
                    var decoded2: u8[>..] = [];
                    let media, merr = json::parse(text, doc2, decoded2);
                    if (media != null && merr.len == 0) {
                        var media_raw: u8[>..] = [];
                        write_node(media_raw, media);
                        write_response(id_raw, media_raw);
                        return;
                    }
                }
            }
            write_response(id_raw, "{}");
            return;
        }
    }
    var wrap_key: u8[>..] = [];
    if (method == "system.home" || method == "system.initial_path" || method == "system.bookmarks_dir" || method == "system.templates_dir" || method == "system.mount" || method == "fs.zip_paths") { wrap_key.append("path"); }
    else if (method == "system.get_bookmarks") { wrap_key.append("bookmarks"); }
    else if (method == "system.places") { wrap_key.append("places"); }
    else if (method == "system.drives") { wrap_key.append("drives"); }
    else if (method == "system.mountable") { wrap_key.append("devices"); }
    else if (method == "system.list_actions") { wrap_key.append("actions"); }
    else if (method == "fs.starred_paths") { wrap_key.append("paths"); }
    if (wrap_key.len > 0) {
        var wrapped: u8[>..] = [];
        wrapped.append("{");
        json::format_key(wrapped, wrap_key);
        wrapped.append(raw);
        wrapped.append("}");
        write_response(id_raw, wrapped);
        return;
    }
    if (method == "fs.git_status" && raw == "{}") {
        write_response(id_raw, "{\"statuses\":{}}");
        return;
    }
    if (raw.len == 0 || raw[0] != '{') {
        var wrapped: u8[>..] = [];
        wrapped.append("{\"value\":");
        wrapped.append(raw);
        wrapped.append("}");
        write_response(id_raw, wrapped);
        return;
    }
    if (method == "system.places") {
        var wrapped: u8[>..] = [];
        wrapped.append("{\"places\":");
        wrapped.append(raw);
        wrapped.append("}");
        write_response(id_raw, wrapped);
        return;
    }
    if (method == "system.drives") {
        var wrapped: u8[>..] = [];
        wrapped.append("{\"drives\":");
        wrapped.append(raw);
        wrapped.append("}");
        write_response(id_raw, wrapped);
        return;
    }
    write_response(id_raw, raw);
}

fn main() {
    metadata::load_all();
    config::load();
    g_module.append("fs");
    if (arg_count() > 1) {
        var argmod: u8[>..] = [];
        arg(1, argmod);
        if (argmod.len > 0) {
            g_module.resize(0, 0);
            g_module.append(argmod);
        }
    }
    loop {
        drain_transfer();
        drain_pty();
        drain_watch();
        drain_sizer();
        if (fb_stdin_ready(30) == 0) { continue; }
        var header: u8[>..] = [];
        if (!read_exact_into(header, 4)) { break; }
        let frame_len = ((header[0] as i64) << 24) | ((header[1] as i64) << 16) | ((header[2] as i64) << 8) | header[3];
        if (frame_len < 0 || frame_len > 16777216) { break; }
        var payload: u8[>..] = [];
        if (!read_exact_into(payload, frame_len)) { break; }
        var doc: json::Node[>..] = [];
        var decoded: u8[>..] = [];
        let root, err = json::parse(payload, doc, decoded);
        if (root == null || err.len > 0) { continue; }
        let type_node = json::member(root, "type");
        let type_str, _tok = json::as_string(type_node);
        if (type_str != "request") { continue; }
        let id_node = json::member(root, "id");
        var id_raw: u8[>..] = [];
        if (id_node != null) { write_node(id_raw, id_node); } else { id_raw.append("\"\""); }
        let method_node = json::member(root, "method");
        let method, _mok = json::as_string(method_node);
        let params = json::member(root, "params");
        let env_node = json::member(params, "env");
        if (env_node != null) {
            var home_v: u8[>..] = [];
            if (get_string(env_node, "HOME", "").len > 0) { fb_setenv("HOME", get_string(env_node, "HOME", "")); }
            if (get_string(env_node, "XDG_CONFIG_HOME", "").len > 0) { fb_setenv("XDG_CONFIG_HOME", get_string(env_node, "XDG_CONFIG_HOME", "")); }
            if (get_string(env_node, "XDG_DATA_HOME", "").len > 0) { fb_setenv("XDG_DATA_HOME", get_string(env_node, "XDG_DATA_HOME", "")); }
            if (get_string(env_node, "XDG_RUNTIME_DIR", "").len > 0) { fb_setenv("XDG_RUNTIME_DIR", get_string(env_node, "XDG_RUNTIME_DIR", "")); }
        }
        if (method == "protocol.hello") {
            let version, vok = json::as_i64(json::member(params, "protocol_version"));
            if (!vok) {
                write_error(id_raw, "invalid_request", "protocol.hello requires protocol_version");
                continue;
            }
            if (version != 1) {
                write_error(id_raw, "unsupported_version", "protocol version is not supported (expected 1)");
                continue;
            }
            g_hello_done = true;
            var hello: u8[>..] = [];
            hello_result(hello);
            write_response(id_raw, hello);
            continue;
        }
        if (!g_hello_done) {
            write_error(id_raw, "invalid_request", "protocol.hello must complete first");
            continue;
        }
        if (method == "protocol.flow") {
            write_response(id_raw, "{}");
            continue;
        }
        if (method == "protocol.cancel") {
            write_response(id_raw, "{\"accepted\":false}");
            continue;
        }
        if (method == "protocol.shutdown") {
            write_response(id_raw, "{}");
            break;
        }
        let mod_of_method = module_of_method(method);
        if (mod_of_method != g_module) {
            write_error(id_raw, "unsupported_method", str("method ", method, " is not served by module ", g_module));
            continue;
        }
        if (method == "fs.shutdown" || method == "thumb.shutdown" || method == "search.shutdown" || method == "sizer.shutdown" || method == "archive.shutdown" || method == "pdf.shutdown" || method == "hash.shutdown" || method == "watch.shutdown" || method == "config.shutdown" || method == "session.shutdown" || method == "transfer.shutdown" || method == "pty.shutdown" || method == "system.shutdown") {
            write_response(id_raw, "{}");
            break;
        }
        var owned_method: u8[>..] = [];
        owned_method.append(method);
        dispatch(owned_method, params, id_raw);
    }
}
