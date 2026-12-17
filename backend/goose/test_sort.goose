import std;
import fs.listing;
import fs.sort;
import domain.types;

fn main() {
    var l = fs::list_directory("/tmp", true);
    fs::sort_listing(l, 0, 0, true);
    print("sorted asc first=", l.entries[0].name);
    fs::sort_listing(l, 0, 1, true);
    print("sorted desc first=", l.entries[0].name);
    print("OK test_sort");
}
