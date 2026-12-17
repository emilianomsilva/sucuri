import std;
import fs.archive;
fn main() {
    // create test dir/file
    make_dir("/tmp/fb_arch");
    write_file("/tmp/fb_arch/hello.txt", "hi");
    let ok = fs::create_archive("/tmp/fb_test.zip", "/tmp/fb_arch");
    print("create=", ok);
    make_dir("/tmp/fb_out");
    let ok2 = fs::extract_archive("/tmp/fb_test.zip", "/tmp/fb_out");
    print("extract=", ok2);
    print("OK test_archive");
}
