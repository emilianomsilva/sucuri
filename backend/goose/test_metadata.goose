import std;
import metadata;
fn main() {
    metadata::set_starred("/tmp/foo", true);
    print("starred=", metadata::is_starred("/tmp/foo"));
    metadata::add_recent("/tmp/bar");
    print("recent len=", metadata::recent_list().len);
    metadata::add_bookmark("home", "/home/emiliano");
    print("bookmarks=", metadata::bookmark_names.len);
    metadata::remove_bookmark(0);
    print("bookmarks after remove=", metadata::bookmark_names.len);
    print("OK test_metadata");
}
