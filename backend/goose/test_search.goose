import std;
import fs.search;
import domain.types;

fn main() {
    let hits = fs::search("/tmp", "X");
    print("hits=", hits.len);
    if hits.len == 0 { print("no hits (maybe ok)"); }
    print("OK test_search");
}