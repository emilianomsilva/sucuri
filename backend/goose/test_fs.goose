import std;
import fs.listing;

fn main() {
    let l = fs::list_directory("/tmp", true);
    print("entries=", l.entries.len);
    if l.entries.len == 0 { abort("expected entries in /tmp"); }
    print("OK test_fs");
}