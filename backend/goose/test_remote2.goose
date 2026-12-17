import std;
import fs.remote;
fn main() {
    let devs = fs::list_block_devices();
    print("devices=", devs.len);
    for d in devs { print(d.name, " ", d.dev_type, " ", d.mountpoint, " ", d.size); }
    print("OK test_remote2");
}
