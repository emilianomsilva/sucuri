#pragma once

// UI -> core action identifiers (see contracts/README.md).
// These strings are the action channel between any front-end and
// libsucuri_core (sucuri_core_action). Keep spelling stable: they are
// part of the cross-language contract, not internal detail.

namespace sucuri::actions {

// File operations handled by the core.
inline constexpr const char* kFsMutate = "fs.mutate";
inline constexpr const char* kFsRename = "fs.rename";
inline constexpr const char* kFsTrash = "fs.trash";
inline constexpr const char* kFsDelete = "fs.delete";
inline constexpr const char* kFsSetEmoji = "fs.set_emoji";
inline constexpr const char* kEmojiSearch = "emoji.search";
inline constexpr const char* kFsApplyProperties = "fs.apply_properties";
inline constexpr const char* kFileBatchRename = "file.batchRename";
inline constexpr const char* kFileToggleStar = "file.toggleStar";
inline constexpr const char* kFileProperties = "file.properties";
inline constexpr const char* kFileOpenWith = "file.openWith";
inline constexpr const char* kFileOpenEditor = "file.openEditor";
inline constexpr const char* kTransferStart = "transfer.start";
inline constexpr const char* kFilePaste = "file.paste";

// Archives / tools.
inline constexpr const char* kArchiveCreate = "archive.create";
inline constexpr const char* kArchiveExtract = "archive.extract";
inline constexpr const char* kArchiveExtractHere = "archive.extractHere";
inline constexpr const char* kToolsHash = "tools.hash";
inline constexpr const char* kToolsOpenTerminalHere = "tools.openTerminalHere";

// System integration.
inline constexpr const char* kSystemOpenWithApp = "system.open_with_app";
inline constexpr const char* kSystemSetWallpaper = "system.setWallpaper";
inline constexpr const char* kClipboardWriteFiles = "clipboard.write_files";
inline constexpr const char* kConfigImportTheme = "config.import_theme";
inline constexpr const char* kSystemRunActionPrefix = "system.run_action:";

} // namespace sucuri::actions
