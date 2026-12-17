import std;
import fs.trash;
import os;
fn main() {
    write_file("/tmp/fb_trashme.txt", "x");
    let ok = fs::trash_path("/tmp/fb_trashme.txt");
    print("trash=", ok, " exists=", file_exists("/tmp/fb_trashme.txt"));
    print("OK test_trash");
}
