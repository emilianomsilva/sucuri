namespace fs;

import std;
import domain.types;

fn name_less(a: domain::FileEntry, b: domain::FileEntry) -> bool {
    let n = if a.name.len < b.name.len { a.name.len } else { b.name.len };
    for i in n {
        if a.name[i] != b.name[i] { return a.name[i] < b.name[i]; }
    }
    return a.name.len < b.name.len;
}

fn sort_listing(l: domain::DirListing&, sort_by: i32, sort_order: i32, folders_first: bool) {
    sort(l.entries) { a, b =>
        var x = a;
        var y = b;
        if folders_first && x.is_dir != y.is_dir {
            x.is_dir
        } else {
            if sort_order == 1 {
                let t = x;
                x = y;
                y = t;
            }
            if sort_by == 1 {
                x.size < y.size
            } else if sort_by == 2 {
                x.modified < y.modified
            } else {
                name_less(x, y)
            }
        }
    };
}