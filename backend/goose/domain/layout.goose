namespace domain;

struct Tab {
    path: u8[..1024],
    title: u8[..128],
}

struct Pane {
    active_tab: i64 = 0,
    tabs: i64[>..],
}