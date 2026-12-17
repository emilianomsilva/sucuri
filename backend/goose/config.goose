namespace config;

import std;
import os;
import json;
import domain.types;

var settings: domain::Settings;

fn home_dir() -> u8[>..] {
    var out: u8[>..] = [];
    if !env("HOME", out) { out.append("/tmp"); }
    return out;
}

fn settings_path() -> u8[>..] {
    var out: u8[>..] = [];
    out.append(home_dir());
    out.append("/.config/sucuri/settings.json");
    return out;
}

fn ensure_parent() {
    var home: u8[>..] = [];
    home.append(home_dir());
    var cfg: u8[>..] = [];
    cfg.append(home); cfg.append("/.config"); make_dir(cfg);
    var fb: u8[>..] = [];
    fb.append(home); fb.append("/.config/sucuri"); make_dir(fb);
}

fn load() {
    var path = settings_path();
    var data: u8[>..] = [];
    if !read_file(path, data) { return; }
    var r = json::reader(data);
    var scratch: u8[>..] = [];
    if json::peek(r) != '{' {
        print("config: not an object");
        return;
    }
    json::each_member(r) { key =>
        if key == "show_hidden" {
            settings.show_hidden = json::read_bool(r);
        } else if key == "show_system_files" {
            settings.show_system_files = json::read_bool(r);
        } else if key == "sort_by" {
            settings.sort_by = json::read_int(r) as i32;
        } else if key == "sort_order" {
            settings.sort_order = json::read_int(r) as i32;
        } else if key == "sort_folders_first" {
            settings.sort_folders_first = json::read_bool(r);
        } else if key == "view_mode" {
            settings.view_mode = json::read_int(r) as i32;
        } else if key == "window_width" {
            settings.window_width = json::read_int(r);
        } else if key == "window_height" {
            settings.window_height = json::read_int(r);
        } else {
            json::skip_value(r);
        }
    };
    if r.error.len > 0 {
        print("config load error: ", json::message(r));
    }
}

fn save() {
    ensure_parent();
    var out: u8[>..] = [];
    out.append("{");
    json::format_key(out, "show_hidden"); json::format_bool(out, settings.show_hidden);
    out.append(",");
    json::format_key(out, "show_system_files"); json::format_bool(out, settings.show_system_files);
    out.append(",");
    json::format_key(out, "sort_by"); json::format_int(out, settings.sort_by);
    out.append(",");
    json::format_key(out, "sort_order"); json::format_int(out, settings.sort_order);
    out.append(",");
    json::format_key(out, "sort_folders_first"); json::format_bool(out, settings.sort_folders_first);
    out.append(",");
    json::format_key(out, "view_mode"); json::format_int(out, settings.view_mode);
    out.append(",");
    json::format_key(out, "window_width"); json::format_int(out, settings.window_width);
    out.append(",");
    json::format_key(out, "window_height"); json::format_int(out, settings.window_height);
    out.append("}");
    let path = settings_path();
    if !write_file_atomic(path, out) {
        print("config save failed");
    }
}