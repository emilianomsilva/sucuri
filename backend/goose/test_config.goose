import std;
import config;

fn main() {
    config::settings.show_hidden = true;
    config::settings.sort_by = 2;
    config::save();
    config::settings.show_hidden = false;
    config::load();
    print("show_hidden=", config::settings.show_hidden, " sort_by=", config::settings.sort_by);
    if !config::settings.show_hidden { abort("load failed"); }
    if config::settings.sort_by != 2 { abort("sort load failed"); }
    print("OK test_config");
}