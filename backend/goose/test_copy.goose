import std;
import fs.copy;
import os;

fn main() {
    // create src file
    write_file("/tmp/fb_src.txt", "hello");
    let ok = fs::copy_path("/tmp/fb_src.txt", "/tmp/fb_dst.txt");
    print("copy=", ok);
    let ok2 = fs::move_path("/tmp/fb_dst.txt", "/tmp/fb_moved.txt");
    print("move=", ok2);
    print("exists moved=", file_exists("/tmp/fb_moved.txt"));
    print("OK test_copy");
}
