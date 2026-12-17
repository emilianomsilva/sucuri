namespace fs;

import std;
import os;
import json;
import fs.copy;

struct MountInfo {
    name: u8[..256],
    path: u8[..1024],
    uri: u8[..1024],
}

struct BlockDevice {
    name: u8[..128],
    path: u8[..1024],
    dev_type: u8[..32],
    mountpoint: u8[..1024],
    fstype: u8[..32],
    size: u8[..32],
}

var json_scratch: u8[>..] = [];

fn list_mounts() -> MountInfo[>..] {
    var out: MountInfo[>..] = [];
    var data: u8[>..] = [];
    let argv: const u8[:][>..] = ["gio", "mount", "-l"];
    if capture_argv_data(copy(argv), "", data) != 0 { return out; }

    // parse lines: "Mount(0): name on /path"
    var line: u8[>..] = [];
    for b in data {
        if b == '\n' {
            // process line
            if line.len > 6 && line[0] == 'M' && line[1] == 'o' && line[2] == 'u' && line[3] == 'n' && line[4] == 't' {
                // find ": "
                var colon: i64 = -1;
                for i in line.len - 1 {
                    if line[i] == ':' && i + 1 < line.len && line[i+1] == ' ' { colon = i; break; }
                }
                if colon >= 0 {
                    var rest = line[colon + 2..];
                    // find " on "
                    var onpos: i64 = -1;
                    for i in rest.len - 3 {
                        if rest[i] == ' ' && rest[i+1] == 'o' && rest[i+2] == 'n' && rest[i+3] == ' ' {
                            onpos = i; break;
                        }
                    }
                    var namepart = rest;
                    var pathpart: u8[>..] = [];
                    if onpos >= 0 {
                        namepart = rest[..onpos];
                        pathpart.append(rest[onpos + 4..]);
                    }
                    var m = MountInfo { .. };
                    m.name.resize(0, 0); m.name.append(namepart);
                    m.path.resize(0, 0); m.path.append(pathpart);
                    m.uri.resize(0, 0); m.uri.append(pathpart);
                    out.push(m);
                }
            }
            line.resize(0, 0);
        } else {
            line.push(b);
        }
    }
    return out;
}

fn mount_uri(uri: const u8[:]) -> bool {
    return run_argv_to(["gio", "mount", uri], "");
}

fn unmount(uri_or_path: const u8[:]) -> bool {
    return run_argv_to(["gio", "mount", "-u", uri_or_path], "");
}

fn eject(device_or_uri: const u8[:]) -> bool {
    return run_argv_to(["gio", "mount", "-e", device_or_uri], "");
}
fn mount_device(dev: const u8[:]) -> bool {
    return run_argv_to(["udisksctl", "mount", "-b", dev], "");
}

fn unmount_device(dev: const u8[:]) -> bool {
    return run_argv_to(["udisksctl", "unmount", "-b", dev], "");
}

fn power_off_device(dev: const u8[:]) -> bool {
    return run_argv_to(["udisksctl", "power-off", "-b", dev], "");
}

recursive fn parse_device(r: json::Reader&, out: BlockDevice[>..]&) {
    if json::peek(r) != '{' { json::skip_value(r); return; }
    r.pos++;
    if json::peek(r) == '}' { r.pos++; return; }
    var dev = BlockDevice { .. };
    var has = false;
    loop {
        if json::peek(r) != '"' { json::fail(r, "expected key"); return; }
        var start = r.pos + 1;
        var end, escaped = json::scan_string(r.text, start);
        if end < 0 { json::fail(r, "bad string"); return; }
        r.pos = end + 1;
        if json::peek(r) != ':' { json::fail(r, "expected ':'"); return; }
        r.pos++;
        var key = r.text[start..end];
        if key == "name" {
            var s = json::read_string(r, json_scratch);
            dev.name.resize(0, 0); dev.name.append(s);
            dev.path.resize(0, 0); dev.path.append("/dev/"); dev.path.append(s);
            has = true;
        } else if key == "type" {
            var s = json::read_string(r, json_scratch);
            dev.dev_type.resize(0, 0); dev.dev_type.append(s);
        } else if key == "mountpoint" {
            if json::peek(r) == 'n' {
                json::word(r, "null");
                dev.mountpoint.resize(0, 0);
            } else {
                var s = json::read_string(r, json_scratch);
                dev.mountpoint.resize(0, 0); dev.mountpoint.append(s);
            }
        } else if key == "fstype" {
            if json::peek(r) == 'n' {
                json::word(r, "null");
                dev.fstype.resize(0, 0);
            } else {
                var s = json::read_string(r, json_scratch);
                dev.fstype.resize(0, 0); dev.fstype.append(s);
            }
        } else if key == "size" {
            var s = json::read_string(r, json_scratch);
            dev.size.resize(0, 0); dev.size.append(s);
        } else if key == "children" {
            if json::peek(r) == '[' {
                r.pos++;
                if json::peek(r) != ']' {
                    loop {
                        parse_device(r, out);
                        var c = json::peek(r);
                        if c == ',' { r.pos++; continue; }
                        if c == ']' { r.pos++; break; }
                        json::fail(r, "expected ',' or ']'"); r.pos = r.text.len; break;
                    }
                } else {
                    r.pos++;
                }
            } else {
                json::skip_value(r);
            }
        } else {
            json::skip_value(r);
        }
        var c = json::peek(r);
        if c == ',' { r.pos++; continue; }
        if c == '}' { r.pos++; break; }
        json::fail(r, "expected ',' or '}'"); return;
    }
    if has { out.push(dev); }
}

fn list_block_devices() -> BlockDevice[>..] {
    var out: BlockDevice[>..] = [];
    var data: u8[>..] = [];
    let argv: const u8[:][>..] = ["lsblk", "-J", "-o", "NAME,TYPE,MOUNTPOINT,FSTYPE,SIZE"];
    if capture_argv_data(copy(argv), "", data) != 0 { return out; }
    var r = json::reader(data);
    if json::peek(r) != '{' { return out; }
    json::each_member(r) { key =>
        if key == "blockdevices" {
            if json::peek(r) != '[' {
                json::skip_value(r);
            } else {
                r.pos++;
                if json::peek(r) != ']' {
                    loop {
                        parse_device(r, out);
                        var c = json::peek(r);
                        if c == ',' { r.pos++; continue; }
                        if c == ']' { r.pos++; break; }
                        json::fail(r, "expected ',' or ']'"); r.pos = r.text.len; break;
                    }
                } else {
                    r.pos++;
                }
            }
        } else {
            json::skip_value(r);
        }
    };
    return out;
}
