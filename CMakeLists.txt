cmake_minimum_required(VERSION 3.20)
project(sucuri LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
include(GNUInstallDirs)
enable_testing()

option(SUCURI_BUILD_QT "Build the Qt 6 frontend (legacy Goose / Go retirement path)" ON)
option(SUCURI_BUILD_LVGL "Build the Go + C/LVGL sidecar" ON)
set(SUCURI_LVGL_DIR "" CACHE PATH "Path to the LVGL v9.6.1 source tree")

# ---------------------------------------------------------------------------
# Qt-free Go + C/LVGL sidecar (UI generated from frontend/lvgl/ui JSON)
# ---------------------------------------------------------------------------
if(SUCURI_BUILD_LVGL)
    if(NOT SUCURI_LVGL_DIR)
        set(_lvgl_candidates
            "$ENV{SUCURI_LVGL_DIR}"
            "${CMAKE_CURRENT_SOURCE_DIR}/third_party/lvgl"
            "${CMAKE_CURRENT_SOURCE_DIR}/vendor/lvgl"
            "$ENV{HOME}/github/lvgl"
        )
        foreach(_cand IN LISTS _lvgl_candidates)
            if(_cand AND EXISTS "${_cand}/lvgl.h")
                set(SUCURI_LVGL_DIR "${_cand}" CACHE PATH "Path to the LVGL v9.6.1 source tree" FORCE)
                break()
            endif()
        endforeach()
    endif()
    if(SUCURI_LVGL_DIR AND EXISTS "${SUCURI_LVGL_DIR}/lvgl.h")
        add_subdirectory(frontend/lvgl)
    else()
        message(WARNING "LVGL source not found (set -DSUCURI_LVGL_DIR=...); skipping sucuri-lvgl")
    endif()
endif()

# ---------------------------------------------------------------------------
# Qt 6 frontend + core (C++20, kept functional; speaks Sucuri Protocol v1)
# ---------------------------------------------------------------------------
if(SUCURI_BUILD_QT)
    find_package(Qt6 QUIET COMPONENTS Widgets Core Gui)
    if(Qt6_FOUND)
        set(CMAKE_AUTOMOC ON)
        set(CMAKE_AUTORCC ON)
        set(CMAKE_AUTOUIC ON)
        find_package(Qt6 QUIET COMPONENTS Svg)

        add_library(sucuri_ui SHARED
            frontend/qt/src/ffi/sucuri_ffi.cpp
            frontend/qt/src/core/settings.cpp
            frontend/qt/src/core/i18n.cpp
            frontend/qt/src/core/format.cpp
            frontend/qt/src/core/themes.cpp
            frontend/qt/src/core/svg_renderer.cpp
            frontend/qt/src/core/icon_registry.cpp
            frontend/qt/src/core/keymap.cpp
            frontend/qt/src/chrome/app_bar.cpp
            frontend/qt/src/chrome/toolbar.cpp
            frontend/qt/src/chrome/ribbon.cpp
            frontend/qt/src/explorer/explorer_model.cpp
            frontend/qt/src/explorer/icon_delegate.cpp
            frontend/qt/src/explorer/explorer_pane.cpp
            frontend/qt/src/layout/pane_container.cpp
            frontend/qt/src/widgets/breadcrumbs_bar.cpp
            frontend/qt/src/widgets/sidebar_widget.cpp
            frontend/qt/src/widgets/preview_panel.cpp
            frontend/qt/src/widgets/search_panel.cpp
            frontend/qt/src/widgets/global_finder.cpp
            frontend/qt/src/widgets/transfers_panel.cpp
            frontend/qt/src/widgets/terminal_panel.cpp
            frontend/qt/src/dialogs/settings_dialog.cpp
            frontend/qt/src/dialogs/all_dialogs.cpp
            frontend/qt/src/app/command_palette.cpp
            frontend/qt/src/app/main_window.cpp
        )
        target_include_directories(sucuri_ui
            PUBLIC
                ${CMAKE_CURRENT_SOURCE_DIR}/contracts/include
            PRIVATE
                ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/src
                ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt
                ${CMAKE_CURRENT_SOURCE_DIR}
        )
        target_compile_definitions(sucuri_ui PRIVATE SUCURI_UI_BUILDING)
        target_link_libraries(sucuri_ui PUBLIC Qt6::Widgets Qt6::Core Qt6::Gui)
        if(Qt6Svg_FOUND)
            target_compile_definitions(sucuri_ui PRIVATE SUCURI_HAS_QT_SVG)
            target_link_libraries(sucuri_ui PRIVATE Qt6::Svg)
        endif()
        set_target_properties(sucuri_ui PROPERTIES OUTPUT_NAME sucuri_ui WINDOWS_EXPORT_ALL_SYMBOLS ON)

        add_library(sucuri_core SHARED
            frontend/qt/core/core_api.cpp
            frontend/qt/core/app_host.cpp
            frontend/qt/core/backend_gateway.cpp
            frontend/qt/core/protocol_client.cpp
            frontend/qt/core/dialect.cpp
        )
        target_include_directories(sucuri_core
            PUBLIC
                ${CMAKE_CURRENT_SOURCE_DIR}/contracts/include
            PRIVATE
                ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/core
                ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/src
                ${CMAKE_CURRENT_SOURCE_DIR}
        )
        target_compile_definitions(sucuri_core PRIVATE SUCURI_CORE_BUILDING)
        target_link_libraries(sucuri_core PRIVATE sucuri_ui Qt6::Core)
        set_target_properties(sucuri_core PROPERTIES OUTPUT_NAME sucuri_core WINDOWS_EXPORT_ALL_SYMBOLS ON)

        add_executable(sucuri frontend/qt/app/main.cpp)
        target_link_libraries(sucuri PRIVATE sucuri_core sucuri_ui Qt6::Core)

        install(TARGETS sucuri_ui sucuri_core
            LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
            ARCHIVE DESTINATION ${CMAKE_INSTALL_LIBDIR}
            RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR}
        )
        install(TARGETS sucuri RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
        install(FILES contracts/include/sucuri_ui.h contracts/include/sucuri_core.h
            DESTINATION ${CMAKE_INSTALL_INCLUDEDIR}/sucuri
        )
    else()
        message(WARNING "Qt6 Widgets/Core/Gui not found; skipping Qt frontend")
    endif()
endif()

foreach(_go_bin sucuri-worker sucuri-bridge)
    if(EXISTS ${CMAKE_BINARY_DIR}/backend/go/${_go_bin})
        install(PROGRAMS ${CMAKE_BINARY_DIR}/backend/go/${_go_bin}
            DESTINATION ${CMAKE_INSTALL_BINDIR})
    elseif(EXISTS ${CMAKE_BINARY_DIR}/backend/go/${_go_bin}.exe)
        install(PROGRAMS ${CMAKE_BINARY_DIR}/backend/go/${_go_bin}.exe
            DESTINATION ${CMAKE_INSTALL_BINDIR})
    endif()
endforeach()
install(DIRECTORY assets/ DESTINATION ${CMAKE_INSTALL_DATADIR}/sucuri)

# ---------------------------------------------------------------------------
# Tests
# ---------------------------------------------------------------------------
find_package(Python3 COMPONENTS Interpreter QUIET)
find_program(GO_EXECUTABLE go)

if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/tools/regen_ui.sh")
    if(DEFINED ENV{UI_CODEGEN} AND EXISTS "$ENV{UI_CODEGEN}")
        add_test(NAME ui_json_sync COMMAND "${CMAKE_CURRENT_SOURCE_DIR}/tools/regen_ui.sh" --check)
        set_tests_properties(ui_json_sync PROPERTIES
            TIMEOUT 120
            ENVIRONMENT "UI_CODEGEN=$ENV{UI_CODEGEN}"
        )
    endif()
endif()

if(Python3_Interpreter_FOUND AND EXISTS ${CMAKE_BINARY_DIR}/backend/go/sucuri-worker)
    add_test(NAME backend_protocol
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_backend_protocol.py
                ${CMAKE_BINARY_DIR}/backend/go/sucuri-worker)
    set_tests_properties(backend_protocol PROPERTIES TIMEOUT 120)
endif()

if(Python3_Interpreter_FOUND AND EXISTS ${CMAKE_BINARY_DIR}/backend/go/sucuri-bridge)
    add_test(NAME bridge_protocol
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_bridge_protocol.py
                ${CMAKE_BINARY_DIR}/backend/go/sucuri-bridge)
    set_tests_properties(bridge_protocol PROPERTIES TIMEOUT 120)
endif()

if(GO_EXECUTABLE)
    add_test(NAME backend_go_unit
        COMMAND ${GO_EXECUTABLE} test ./...
        WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/backend/go)
    set_tests_properties(backend_go_unit PROPERTIES TIMEOUT 180)
endif()

if(TARGET sucuri_lvgl_ui AND GO_EXECUTABLE)
    add_test(NAME lvgl_sidecar_go
        COMMAND ${GO_EXECUTABLE} test ./...
        WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/frontend/lvgl/go)
    set_tests_properties(lvgl_sidecar_go PROPERTIES
        TIMEOUT 180
        ENVIRONMENT "CGO_ENABLED=1;GOCACHE=${CMAKE_BINARY_DIR}/go-cache;CGO_CFLAGS=-DLV_CONF_INCLUDE_SIMPLE -I${CMAKE_CURRENT_SOURCE_DIR}/frontend/lvgl -I${CMAKE_CURRENT_SOURCE_DIR}/frontend/lvgl/c -I${CMAKE_CURRENT_SOURCE_DIR}/frontend/lvgl/generated -I${SUCURI_LVGL_DIR} -I${SUCURI_LVGL_DIR}/include;CGO_LDFLAGS=-L${CMAKE_BINARY_DIR}/frontend/lvgl -L${CMAKE_BINARY_DIR}/lvgl -lsucuri_lvgl_ui -llvgl -lSDL2 -lm -lpthread -ldl"
    )
endif()

if(TARGET sucuri_ui)
    add_executable(test_ffi_smoke frontend/qt/tests/test_ffi_smoke.c)
    target_link_libraries(test_ffi_smoke PRIVATE sucuri_ui)
    add_test(NAME ffi_smoke COMMAND test_ffi_smoke)

    add_executable(test_core_dialect frontend/qt/tests/test_core_dialect.cpp)
    target_include_directories(test_core_dialect PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/core)
    target_link_libraries(test_core_dialect PRIVATE sucuri_core Qt6::Core)
    add_test(NAME core_dialect COMMAND test_core_dialect)
endif()

if(TARGET sucuri_ui AND EXISTS ${CMAKE_BINARY_DIR}/backend/go/sucuri-worker)
    add_executable(test_ui_wiring frontend/qt/tests/test_ui_wiring.cpp)
    target_include_directories(test_ui_wiring PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/src
        ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt/core
        ${CMAKE_CURRENT_SOURCE_DIR}/frontend/qt
        ${CMAKE_CURRENT_SOURCE_DIR}
    )
    target_link_libraries(test_ui_wiring PRIVATE sucuri_core sucuri_ui Qt6::Widgets Qt6::Core Qt6::Gui)
    add_test(NAME ui_wiring
        COMMAND test_ui_wiring ${CMAKE_BINARY_DIR}/backend/go/sucuri-worker)
    set_tests_properties(ui_wiring PROPERTIES
        TIMEOUT 120
        ENVIRONMENT "QT_QPA_PLATFORM=offscreen;SUCURI_ASSETS_DIR=${CMAKE_CURRENT_SOURCE_DIR}/assets"
    )
endif()
