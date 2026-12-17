import std;
import fs.pty;
fn main() {
    let ok = fs::pty_start("/bin/sh");
    print("pty_start=", ok);
    fs::pty_send("echo hello\n");
    for i in 20 {
        sleep(0.1);
        fs::pty_poll();
        print("len=", fs::pty_output.len);
    }
    print("final len=", fs::pty_output.len);
    if fs::pty_output.len > 0 { print("first=", fs::pty_output[0] as i32); print("second=", fs::pty_output[1] as i32); }
    fs::pty_stop();
    print("OK test_pty");
}
