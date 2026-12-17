cmake_minimum_required(VERSION 3.20)
project(sucuri LANGUAGES CXX C)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)
set(CMAKE_AUTOUIC ON)

include(GNUInstallDirs)

find_package(Qt6 REQUIRED COMPONENTS Widgets Core Gui)
find_package(Qt6 QUIET COMPONENTS Svg)

# --- UI library: Qt Widgets behind the sucuri_ui.h C ABI -------------------
add_library(sucuri_ui SHARED
    src/ffi/sucuri_ffi.cpp
    src/core/settings.cpp
    src/core/i18n.cpp
    src/core/format.cpp
    src/core/themes.cpp
    src/core/svg_renderer.cpp
    src/core/icon_registry.cpp
    src/core/keymap.cpp
    src/chrome/app_bar.cpp
    src/chrome/toolbar.cpp
    src/chrome/ribbon.cpp
    src/explorer/explorer_model.cpp
    src/explorer/icon_delegate.cpp
    src/explorer/explorer_pane.cpp
    src/layout/pane_container.cpp
    src/widgets/breadcrumbs_bar.cpp
    src/widgets/sidebar_widget.cpp
    src/widgets/preview_panel.cpp
    src/widgets/search_panel.cpp
    src/widgets/global_finder.cpp
    src/widgets/transfers_panel.cpp
    src/widgets/terminal_panel.cpp
    src/dialogs/settings_dialog.cpp
    src/dialogs/all_dialogs.cpp
    src/app/command_palette.cpp
    src/app/main_window.cpp
)

target_include_directories(sucuri_ui
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/src
        ${CMAKE_CURRENT_SOURCE_DIR}
)

target_compile_definitions(sucuri_ui PRIVATE SUCURI_UI_BUILDING)

target_link_libraries(sucuri_ui
    PUBLIC
        Qt6::Widgets
        Qt6::Core
        Qt6::Gui
)

if(Qt6Svg_FOUND)
    target_compile_definitions(sucuri_ui PRIVATE SUCURI_HAS_QT_SVG)
    target_link_libraries(sucuri_ui PRIVATE Qt6::Svg)
endif()

set_target_properties(sucuri_ui PROPERTIES
    OUTPUT_NAME sucuri_ui
    WINDOWS_EXPORT_ALL_SYMBOLS ON
)

# --- Core library: backend gateway behind the sucuri_core.h C ABI ---------
# Language- and OS-agnostic: no Qt Widgets types in the ABI, UTF-8 paths,
# fixed-width integers. Any front (Qt app, ctypes, Rust, C#, ...) links it.
add_library(sucuri_core SHARED
    core/core_api.cpp
    core/app_host.cpp
    core/backend_gateway.cpp
    core/protocol_client.cpp
    core/dialect.cpp
)

target_include_directories(sucuri_core
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/core
        ${CMAKE_CURRENT_SOURCE_DIR}
)

target_compile_definitions(sucuri_core PRIVATE SUCURI_CORE_BUILDING)

target_link_libraries(sucuri_core
    PRIVATE
        sucuri_ui
        Qt6::Core
)

set_target_properties(sucuri_core PROPERTIES
    OUTPUT_NAME sucuri_core
    WINDOWS_EXPORT_ALL_SYMBOLS ON
)

# --- Application: thin native front (Qt UI + core, in-process) -------------
add_executable(sucuri app/main.cpp)

target_link_libraries(sucuri
    PRIVATE
        sucuri_core
        sucuri_ui
        Qt6::Core
)

# --- Install (Linux/macOS/Windows layouts via GNUInstallDirs) --------------
install(TARGETS sucuri_ui sucuri_core
    LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
    ARCHIVE DESTINATION ${CMAKE_INSTALL_LIBDIR}
    RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR}
)
install(TARGETS sucuri
    RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR}
)
install(FILES include/sucuri_ui.h include/sucuri_core.h
    DESTINATION ${CMAKE_INSTALL_INCLUDEDIR}/sucuri
)
# The Goose worker is built by scripts/build_backend.sh; when present in
# the build tree it installs next to the executable.
if(EXISTS ${CMAKE_BINARY_DIR}/backend/goose/sucuri-worker)
    install(PROGRAMS ${CMAKE_BINARY_DIR}/backend/goose/sucuri-worker
        DESTINATION ${CMAKE_INSTALL_BINDIR})
elseif(EXISTS ${CMAKE_BINARY_DIR}/backend/goose/sucuri-worker.exe)
    install(PROGRAMS ${CMAKE_BINARY_DIR}/backend/goose/sucuri-worker.exe
        DESTINATION ${CMAKE_INSTALL_BINDIR})
endif()
install(DIRECTORY assets/
    DESTINATION ${CMAKE_INSTALL_DATADIR}/sucuri
)

# --- Tests -------------------------------------------------------------------
enable_testing()

add_executable(test_ffi_smoke tests/test_ffi_smoke.c)
target_link_libraries(test_ffi_smoke PRIVATE sucuri_ui)
add_test(NAME ffi_smoke COMMAND test_ffi_smoke)

add_executable(test_core_dialect tests/test_core_dialect.cpp)
target_include_directories(test_core_dialect PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/core)
target_link_libraries(test_core_dialect PRIVATE sucuri_core Qt6::Core)
add_test(NAME core_dialect COMMAND test_core_dialect)

find_package(Python3 COMPONENTS Interpreter QUIET)
if(Python3_Interpreter_FOUND)
    add_test(NAME backend_protocol
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_backend_protocol.py
                ${CMAKE_BINARY_DIR}/backend/goose/sucuri-worker)
    set_tests_properties(backend_protocol PROPERTIES TIMEOUT 120)
endif()
