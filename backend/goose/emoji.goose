namespace emoji;

import std;
import os;
import json;

// Search catalogue lives in the backend. The JSON asset is the same
// tools/data/emojis.json source-of-truth shipped as assets/emojis.json.
struct Entry {
    glyph: u8[..64],
    name: u8[..192],
    keywords: u8[..192],
    cat_index: i64,
}

struct Match {
    idx: i64,
    score: i64,
    cat: i64,
}

var g_loaded: bool = false;
var g_entries: Entry[>..] = [];
var g_category_order: u8[..32][>..] = [];

fn try_candidate(dir: const u8[:], suffix: const u8[:], out: u8[>..]&) -> bool {
    out.resize(0, 0);
    out.append(dir);
    out.append(suffix);
    return file_exists(out);
}

fn data_path() -> u8[>..] {
    var out: u8[>..] = [];
    if env("SUCURI_EMOJI_DATA", out) && out.len > 0 && file_exists(out) { return out; }

    var assets: u8[>..] = [];
    if env("SUCURI_ASSETS_DIR", assets) && assets.len > 0 {
        if try_candidate(assets, "/emojis.json", out) { return copy(out); }
        if try_candidate(assets, "/../tools/data/emojis.json", out) { return copy(out); }
    }
    if try_candidate("", "tools/data/emojis.json", out) { return copy(out); }
    if try_candidate("", "assets/emojis.json", out) { return copy(out); }

    var exe: u8[>..] = [];
    arg(0, exe);
    var slash: i64 = -1;
    for i in exe.len { if exe[i] == '/' { slash = i; } }
    if slash >= 0 {
        var dir: u8[>..] = [];
        for i in (slash + 1) { dir.push(exe[i]); }
        if try_candidate(dir, "/../../../tools/data/emojis.json", out) { return copy(out); }
        if try_candidate(dir, "/../share/sucuri/emojis.json", out) { return copy(out); }
        if try_candidate(dir, "/../../share/sucuri/emojis.json", out) { return copy(out); }
    }
    if try_candidate("/usr/share/sucuri", "/emojis.json", out) { return copy(out); }
    if try_candidate("/usr/local/share/sucuri", "/emojis.json", out) { return copy(out); }
    out.resize(0, 0);
    return out;
}

fn load() {
    if g_loaded { return; }
    g_loaded = true;
    let path = data_path();
    if path.len == 0 { return; }
    var data: u8[>..] = [];
    if !read_file(path, data) || data.len == 0 { return; }
    var doc: json::Node[>..] = [];
    var decoded: u8[>..] = [];
    let root, err = json::parse(data, doc, decoded);
    if root == null || err.len > 0 { return; }
    let cats = json::member(root, "categories");
    if cats == null { return; }

    var cat_node = cats.first;
    var cat_idx: i64 = 0;
    while cat_node {
        let cid, cok = json::as_string(json::member(cat_node, "id"));
        if cok {
            var cat_slot: u8[..32] = [];
            cat_slot.resize(0, 0);
            var ci: i64 = 0;
            while ci < cid.len && ci < 31 { cat_slot.push(cid[ci]); ci += 1; }
            g_category_order.push(cat_slot);

            let emojis_node = json::member(cat_node, "emojis");
            if emojis_node != null {
                var e = emojis_node.first;
                while e {
                    let glyph, gok = json::as_string(json::member(e, "e"));
                    let name, nok = json::as_string(json::member(e, "n"));
                    let kw, kok = json::as_string(json::member(e, "k"));
                    if gok && nok {
                        var entry = Entry { .. };
                        entry.glyph.resize(0, 0);
                        entry.name.resize(0, 0);
                        entry.keywords.resize(0, 0);
                        var i: i64 = 0;
                        while i < glyph.len && i < 63 { entry.glyph.push(glyph[i]); i += 1; }
                        i = 0;
                        while i < name.len && i < 191 { entry.name.push(name[i]); i += 1; }
                        if kok {
                            i = 0;
                            while i < kw.len && i < 191 { entry.keywords.push(kw[i]); i += 1; }
                        }
                        entry.cat_index = cat_idx;
                        g_entries.push(entry);
                    }
                    e .= e.next;
                }
            }
            cat_idx += 1;
        }
        cat_node .= cat_node.next;
    }
}

fn ascii_lower(b: u8) -> u8 {
    if b >= 'A' && b <= 'Z' { return b + 32; }
    return b;
}

fn equals_ci_range(text: const u8[:], q: const u8[:], start: i64, end: i64) -> bool {
    let qlen = end - start;
    if qlen <= 0 || text.len != qlen { return false; }
    for i in text.len {
        if ascii_lower(text[i]) != q[start + i] { return false; }
    }
    return true;
}

fn starts_ci_range(text: const u8[:], q: const u8[:], start: i64, end: i64) -> bool {
    let qlen = end - start;
    if qlen <= 0 || text.len < qlen { return false; }
    for i in qlen {
        if ascii_lower(text[i]) != q[start + i] { return false; }
    }
    return true;
}

fn contains_ci_range(text: const u8[:], q: const u8[:], start: i64, end: i64) -> bool {
    let qlen = end - start;
    if qlen <= 0 { return true; }
    if text.len < qlen { return false; }
    var pos: i64 = 0;
    while pos + qlen <= text.len {
        var matched = true;
        for j in qlen {
            if ascii_lower(text[pos + j]) != q[start + j] { matched = false; break; }
        }
        if matched { return true; }
        pos += 1;
    }
    return false;
}

fn subseq_ci_range(text: const u8[:], q: const u8[:], start: i64, end: i64) -> bool {
    let qlen = end - start;
    if qlen <= 0 { return true; }
    var j: i64 = 0;
    var i: i64 = 0;
    while i < text.len && j < qlen {
        if ascii_lower(text[i]) == q[start + j] { j += 1; }
        i += 1;
    }
    return j == qlen;
}

fn score_entry(entry: Entry&, raw_query: const u8[:], q: const u8[:]) -> i64 {
    if raw_query.len > 0 && entry.glyph == raw_query { return 5000; }
    if q.len == 0 { return 0; }
    var score: i64 = 0;
    let cat = g_category_order[entry.cat_index];

    if equals_ci_range(entry.name, q, 0, q.len) { score += 2000; }
    else if starts_ci_range(entry.name, q, 0, q.len) { score += 1000; }
    else if contains_ci_range(entry.name, q, 0, q.len) { score += 600; }
    if entry.keywords.len > 0 && contains_ci_range(entry.keywords, q, 0, q.len) { score += 400; }
    if contains_ci_range(cat, q, 0, q.len) { score += 150; }
    if subseq_ci_range(entry.name, q, 0, q.len) { score += 40; }
    if subseq_ci_range(cat, q, 0, q.len) { score += 15; }

    // Per-word bonuses for multi-word queries like "red heart" or "flag br".
    var word_start: i64 = 0;
    var i: i64 = 0;
    while i <= q.len {
        if (i == q.len || q[i] == ' ') {
            if i > word_start {
                if contains_ci_range(entry.name, q, word_start, i) { score += 180; }
                else if subseq_ci_range(entry.name, q, word_start, i) { score += 25; }
                if entry.keywords.len > 0 && contains_ci_range(entry.keywords, q, word_start, i) { score += 90; }
            }
            word_start = i + 1;
        }
        i += 1;
    }
    return score;
}

fn match_before(a: Match, b: Match) -> bool {
    if a.cat != b.cat { return a.cat < b.cat; }
    if a.score != b.score { return a.score > b.score; }
    return a.idx < b.idx;
}

fn append_item(out: u8[>..]&, entry: Entry&) {
    out.append("{");
    json::format_key(out, "glyph"); json::format_string(out, entry.glyph); out.append(",");
    json::format_key(out, "name"); json::format_string(out, entry.name); out.append(",");
    json::format_key(out, "category"); json::format_string(out, g_category_order[entry.cat_index]);
    out.append("}");
}

fn trim_copy(s: const u8[:], out: u8[>..]&) {
    out.resize(0, 0);
    var a: i64 = 0;
    var z: i64 = s.len;
    while a < z && (s[a] == ' ' || s[a] == '\t' || s[a] == '\r' || s[a] == '\n') { a += 1; }
    while z > a && (s[z - 1] == ' ' || s[z - 1] == '\t' || s[z - 1] == '\r' || s[z - 1] == '\n') { z -= 1; }
    var i = a;
    while i < z { out.push(s[i]); i += 1; }
}

fn search_json(query: const u8[:], category: const u8[:], limit: i64) -> u8[>..] {
    load();
    var out: u8[>..] = [];
    out.append("{\"emojis\":[");
    var emitted: i64 = 0;

    var raw_query: u8[>..] = [];
    trim_copy(query, raw_query);
    var q: u8[>..] = [];
    for b in raw_query { q.push(ascii_lower(b)); }

    if q.len == 0 {
        // Empty query lists the requested category (or the first category).
        var wanted: i64 = 0;
        if category.len > 0 {
            for c in g_category_order.len {
                if g_category_order[c] == category { wanted = c; }
            }
        }
        for i in g_entries.len {
            if g_entries[i].cat_index != wanted { continue; }
            if emitted >= limit { break; }
            if emitted > 0 { out.append(","); }
            append_item(out, g_entries[i]);
            emitted += 1;
        }
        out.append("],\"total\":");
        json::format_int(out, emitted);
        out.append("}");
        return out;
    }

    var matches: Match[>..] = [];
    for i in g_entries.len {
        let s = score_entry(g_entries[i], raw_query, q);
        if s > 0 {
            var m = Match { .. };
            m.idx = i;
            m.score = s;
            m.cat = g_entries[i].cat_index;
            matches.push(m);
        }
    }
    let total_matches = matches.len;

    // Shell sort: category asc, score desc, index asc.
    var gap = matches.len / 2;
    while gap > 0 {
        var i = gap;
        while i < matches.len {
            let key = matches[i];
            var j = i;
            while j >= gap && match_before(key, matches[j - gap]) {
                matches[j] = matches[j - gap];
                j -= gap;
            }
            matches[j] = key;
            i += 1;
        }
        gap = gap / 2;
    }

    // Round-robin across every category that has matches, so a large
    // category (for example People) cannot crowd out the other categories.
    var starts: i64[32] = [0; 32];
    var ends: i64[32] = [0; 32];
    var cursors: i64[32] = [0; 32];
    for c in 32 { starts[c] = -1; ends[c] = -1; cursors[c] = 0; }
    var pos: i64 = 0;
    while pos < matches.len {
        let cat = matches[pos].cat;
        if cat >= 0 && cat < 32 {
            var j = pos;
            while j < matches.len && matches[j].cat == cat { j += 1; }
            starts[cat] = pos;
            ends[cat] = j;
            cursors[cat] = pos;
            pos = j;
        } else {
            pos += 1;
        }
    }

    // Order categories by their best match score so the strongest result
    // appears first, then round-robin through all categories.
    var cat_order: i64[32] = [0; 32];
    var cat_count: i64 = 0;
    for c in g_category_order.len {
        if c >= 32 { break; }
        if starts[c] >= 0 {
            var pos2 = cat_count;
            while pos2 > 0 && matches[starts[c]].score > matches[starts[cat_order[pos2 - 1]]].score {
                cat_order[pos2] = cat_order[pos2 - 1];
                pos2 -= 1;
            }
            cat_order[pos2] = c;
            cat_count += 1;
        }
    }

    var progressed = true;
    while emitted < limit && progressed {
        progressed = false;
        var k: i64 = 0;
        while k < cat_count {
            let c = cat_order[k];
            if starts[c] >= 0 && cursors[c] < ends[c] {
                let m = matches[cursors[c]];
                cursors[c] += 1;
                if emitted > 0 { out.append(","); }
                append_item(out, g_entries[m.idx]);
                emitted += 1;
                progressed = true;
                if emitted >= limit { break; }
            }
            k += 1;
        }
    }
    out.append("],\"total\":");
    json::format_int(out, total_matches);
    out.append("}");
    return out;
}
