namespace transfer;

import std;
import os;
import fs.copy;

extern fn fb_transfer_set_paths(src: const u8[:], dst: const u8[:], move: i32) = "fb_transfer_set_paths";
extern fn fb_transfer_src_len() -> i32 = "fb_transfer_src_len";
extern fn fb_transfer_src_char(i: i32) -> i32 = "fb_transfer_src_char";
extern fn fb_transfer_dst_len() -> i32 = "fb_transfer_dst_len";
extern fn fb_transfer_dst_char(i: i32) -> i32 = "fb_transfer_dst_char";
extern fn fb_transfer_move() -> i32 = "fb_transfer_move";
extern fn fb_transfer_progress() -> i32 = "fb_transfer_progress";
extern fn fb_transfer_set_progress(v: i32) = "fb_transfer_set_progress";
extern fn fb_transfer_paused() -> i32 = "fb_transfer_paused";
extern fn fb_transfer_set_paused(v: i32) = "fb_transfer_set_paused";
extern fn fb_transfer_cancelled() -> i32 = "fb_transfer_cancelled";
extern fn fb_transfer_set_cancelled(v: i32) = "fb_transfer_set_cancelled";
extern fn fb_transfer_done() -> i32 = "fb_transfer_done";
extern fn fb_transfer_ok() -> i32 = "fb_transfer_ok";
extern fn fb_transfer_set_done(ok: i32) = "fb_transfer_set_done";
extern fn fb_transfer_conflict() -> i32 = "fb_transfer_conflict";
extern fn fb_transfer_set_conflict(v: i32) = "fb_transfer_set_conflict";

var transfer_active: bool = false;

fn build_src() -> u8[>..] {
    var out: u8[>..] = [];
    let n = fb_transfer_src_len();
    for i in n { out.push(fb_transfer_src_char(i) as! u8); }
    return out;
}
fn build_dst() -> u8[>..] {
    var out: u8[>..] = [];
    let n = fb_transfer_dst_len();
    for i in n { out.push(fb_transfer_dst_char(i) as! u8); }
    return out;
}

thread_fn transfer_worker() {
    fb_transfer_set_progress(0);
    // wait if paused
    while (fb_transfer_paused() != 0 && fb_transfer_cancelled() == 0) { sleep(0.1); }
    if (fb_transfer_cancelled() != 0) { fb_transfer_set_done(0); return; }
    let src = build_src();
    let dst = build_dst();
    let move = fb_transfer_move() != 0;
    // Conflict gate: destination exists -> pause for the host's choice
    // (2 = overwrite, 3 = skip) signalled via fb_transfer_conflict.
    if (file_exists(dst) || is_dir(dst)) {
        fb_transfer_set_conflict(1);
        while (fb_transfer_conflict() == 1 && fb_transfer_cancelled() == 0) { sleep(0.05); }
        if (fb_transfer_cancelled() != 0) { fb_transfer_set_done(0); return; }
        if (fb_transfer_conflict() == 3) { fb_transfer_set_done(1); return; }
        fb_transfer_set_conflict(0);
    }
    var ok = false;
    if (move) { ok = fs::move_path(src, dst); } else { ok = fs::copy_path(src, dst); }
    if (fb_transfer_cancelled() != 0) { fb_transfer_set_done(0); return; }
    fb_transfer_set_progress(100);
    fb_transfer_set_done(if ok { 1 } else { 0 });
}

fn start(src: const u8[:], dst: const u8[:], move: bool) {
    if (transfer_active) { return; }
    fb_transfer_set_paths(src, dst, if move { 1 } else { 0 });
    transfer_active = true;
    thread_spawn(transfer_worker);
}

fn poll() {
    if (!transfer_active) { return; }
    if (fb_transfer_done() != 0) {
        transfer_active = false;
    }
}

fn active() -> bool { return transfer_active; }
fn done() -> bool { return fb_transfer_done() != 0; }
fn progress() -> i32 { return fb_transfer_progress(); }
fn paused() -> bool { return fb_transfer_paused() != 0; }
fn cancelled() -> bool { return fb_transfer_cancelled() != 0; }
fn set_paused(v: bool) { fb_transfer_set_paused(if v { 1 } else { 0 }); }
fn cancel() { fb_transfer_set_cancelled(1); }
fn conflict_state() -> i32 { return fb_transfer_conflict(); }
fn set_conflict(v: i32) { fb_transfer_set_conflict(v); }
fn request_cancel() { fb_transfer_set_cancelled(1); }
