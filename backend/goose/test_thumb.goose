import std;
import fs.thumb;
fn main() {
    // create a dummy png? Just test image path passthrough
    let p = fs::thumbnail_source("/tmp/nope.png");
    print("thumb=", p);
    print("OK test_thumb");
}
