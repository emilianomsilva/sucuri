namespace fs;

import std;
import os;

extern fn fb_pty_spawn(shell: const u8[:], master_fd: i32&) -> i32 = "fb_pty_spawn";
extern fn fb_pty_read_byte(fd: i32) -> i32 = "fb_pty_read_byte";
extern fn fb_write_fd(fd: i32, data: const u8[:]) -> i32 = "fb_write_fd";
extern fn fb_close_fd(fd: i32) = "fb_close_fd";

var pty_fd: i32 = 0;
var pty_pid: i32 = 0;
var pty_open: bool = false;
var pty_output: u8[>..] = [];
var pty_read_pos: i64 = 0;

fn pty_start(shell: const u8[:]) -> bool {
    var fd: i32 = 0;
    let pid = fb_pty_spawn(shell, fd);
    if pid < 0 { return false; }
    pty_pid = pid;
    pty_fd = fd;
    pty_open = true;
    pty_output.resize(0, 0);
    return true;
}

fn pty_poll() {
    if !pty_open { return; }
    var in_escape = false;
    var csi = false;
    loop {
        let b = fb_pty_read_byte(pty_fd);
        if b < 0 { break; }
        if in_escape {
            if csi {
                if b >= 0x40 && b <= 0x7E { csi = false; in_escape = false; }
            } else {
                if b == '[' { csi = true; }
                else { in_escape = false; }
            }
        } else if b == 27 {
            in_escape = true;
        } else if b == '\r' {
            // ignore carriage return
        } else {
            pty_output.push(b as! u8);
        }
    }
    if pty_output.len > 20000 {
        var newb: u8[>..] = [];
        for i in 10000..pty_output.len { newb.push(pty_output[i]); }
        pty_output = copy(newb);
    }
}

fn pty_send(text: const u8[:]) {
    if !pty_open { return; }
    fb_write_fd(pty_fd, text);
}

fn pty_stop() {
    if !pty_open { return; }
    fb_close_fd(pty_fd);
    pty_open = false;
}

fn pty_read() -> u8[>..] {
    fs::pty_poll();
    if (pty_output.len < pty_read_pos) { pty_read_pos = 0; }
    var out: u8[>..] = [];
    if (pty_output.len > pty_read_pos) {
        for i in pty_read_pos..pty_output.len { out.push(pty_output[i]); }
        pty_read_pos = pty_output.len;
    }
    return out;
}

extern fn fb_pty_spawn2(shell: const u8[:], cwd: const u8[:], cols: i32, rows: i32, master_fd: i32&) -> i32 = "fb_pty_spawn2";
extern fn fb_pty_set_winsize(fd: i32, cols: i32, rows: i32) = "fb_pty_set_winsize";

fn pty_start2(shell: const u8[:], cwd: const u8[:], cols: i32, rows: i32) -> bool {
    var fd: i32 = 0;
    let pid = fb_pty_spawn2(shell, cwd, cols, rows, fd);
    if pid < 0 { return false; }
    pty_pid = pid;
    pty_fd = fd;
    pty_open = true;
    pty_read_pos = 0;
    return true;
}

fn pty_resize(cols: i32, rows: i32) {
    if pty_open { fb_pty_set_winsize(pty_fd, cols, rows); }
}

fn pty_is_open() -> bool { return pty_open; }

// Raw drain for the Sucuri VT frontend: bytes are passed through untouched
// (no escape stripping like pty_poll above).
fn pty_read_raw() -> u8[>..] {
    var out: u8[>..] = [];
    if !pty_open { return out; }
    loop {
        let b = fb_pty_read_byte(pty_fd);
        if b < 0 { break; }
        out.push(b as! u8);
    }
    return out;
}

extern fn fb_pty_eof(fd: i32) -> i32 = "fb_pty_eof";

fn pty_eof() -> bool {
    if !pty_open { return false; }
    return fb_pty_eof(pty_fd) != 0;
}
