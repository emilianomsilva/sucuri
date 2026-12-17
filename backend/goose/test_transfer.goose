import std;
import transfer;
import os;
fn main() {
    write_file("/tmp/tr_src.txt", "hello transfer");
    transfer::start("/tmp/tr_src.txt", "/tmp/tr_dst.txt", false);
    var i = 0;
    while transfer::progress() < 100 && i < 50 {
        sleep(0.1);
        transfer::poll();
        i += 1;
    }
    transfer::poll();
    print("progress=", transfer::progress(), " done=", transfer::done());
    print("OK test_transfer");
}