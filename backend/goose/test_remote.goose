import std;
import fs.remote;
fn main() {
    let mounts = fs::list_mounts();
    print("mounts=", mounts.len);
    for m in mounts { print("mount: ", m.name, " -> ", m.path); }
    print("OK test_remote");
}