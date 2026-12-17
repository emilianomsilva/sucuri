namespace fs;

import std;
import os;
import fs.copy;
import domain.types;

fn contains(haystack: const u8[:], needle: const u8[:]) -> bool {
    if needle.len == 0 { return true; }
    if haystack.len < needle.len { return false; }
    for i in (haystack.len - needle.len + 1) {
        var ok = true;
        for j in needle.len {
            if haystack[i + j] != needle[j] { ok = false; }
        }
        if ok { return true; }
    }
    return false;
}

fn search(root: const u8[:], query: const u8[:]) -> domain::SearchHit[>..] {
    var results: domain::SearchHit[>..] = [];
    if query.len == 0 { return results; }

    var dirs: u8[..1024][>..] = [];
    var start: u8[..1024] = [];
    start.resize(0, 0);
    start.append(root);
    dirs.push(start);

    while dirs.len > 0 {
        // pop last
        var dir = dirs[dirs.len - 1];
        dirs.pop();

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

                    if contains(current, query) {
                        var hit = domain::SearchHit { .. };
                        hit.path.resize(0, 0);
                        hit.path.append(full);
                        hit.name.resize(0, 0);
                        hit.name.append(current);
                        results.push(hit);
                    }
                    // check dir
                    let _flags = fb_lstat_flags(full);
                    var isd = (_flags & 2) != 0 && (_flags & 4) == 0;
                    if isd {
                        var d2: u8[..1024] = [];
                        d2.resize(0, 0);
                        d2.append(full);
                        dirs.push(d2);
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
            if contains(current, query) {
                var hit = domain::SearchHit { .. };
                hit.path.resize(0, 0);
                hit.path.append(full);
                hit.name.resize(0, 0);
                hit.name.append(current);
                results.push(hit);
            }
            let _flags = fb_lstat_flags(full);
            var isd = (_flags & 2) != 0 && (_flags & 4) == 0;
            if isd {
                var d2: u8[..1024] = [];
                d2.resize(0, 0);
                d2.append(full);
                dirs.push(d2);
            }
        }
    }

    return results;
}