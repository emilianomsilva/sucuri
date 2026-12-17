import std;
import fs.sizer;

fn main() {
    let total, files, dirs = fs::folder_size("/tmp");
    print("total=", total, " files=", files, " dirs=", dirs);
    print("OK test_sizer");
}