#include "sucuri_ui.h"
#include <stddef.h>

int main(int argc, char** argv) {
    SucuriCallbacks cb = {0};
    cb.abi_version = SUCURI_UI_ABI_VERSION;
    cb.struct_size = sizeof(SucuriCallbacks);

    SucuriAppHandle app = sucuri_ui_create(argc, argv, &cb);
    if (!app) {
        return 1;
    }

    sucuri_ui_set_settings_json(app, "{\"version\":1,\"language\":\"pt-BR\",\"appearance\":{\"themeId\":\"catppuccin-mocha\"}}");

    SucuriEntry entry = {0};
    entry.struct_size = sizeof(SucuriEntry);
    entry.flags = SUCURI_ENTRY_STARRED;
    entry.name = "example.py";
    entry.path = "/tmp/example.py";
    entry.extension = "py";
    entry.mode = "-rw-r--r--";
    entry.size = 4096;
    entry.modified_ms = 1796436003000LL;

    sucuri_ui_set_entries(app, "pane-1", "tab-1", "/tmp", &entry, 1, "{\"fileCount\":1,\"dirCount\":0,\"directBytes\":4096}");
    sucuri_ui_set_preview_text(app, "/tmp/example.py", "example.py", "def hello():\n    return 42\n", 0);
    sucuri_ui_show_toast(app, "pane-1", "ABI v1 smoke test OK", 2000);
    sucuri_ui_destroy(app);
    return 0;
}
