cmake_minimum_required(VERSION 3.20)
project(sucuri VERSION 0.1.3 LANGUAGES C)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
include(GNUInstallDirs)
enable_testing()

option(SUCURI_BUILD_APP "Build the Sucuri Go + C/LVGL application" ON)
set(LVGL_SOURCE_DIR "" CACHE PATH "Path to the LVGL v9.6.1 source tree")

if(SUCURI_BUILD_APP)
    if(NOT LVGL_SOURCE_DIR)
        set(_lvgl_candidates
            "$ENV{LVGL_SOURCE_DIR}"
            "${CMAKE_CURRENT_SOURCE_DIR}/third_party/lvgl"
            "${CMAKE_CURRENT_SOURCE_DIR}/vendor/lvgl"
        )
        foreach(_cand IN LISTS _lvgl_candidates)
            if(_cand AND EXISTS "${_cand}/lvgl.h")
                set(LVGL_SOURCE_DIR "${_cand}" CACHE PATH "Path to the LVGL v9.6.1 source tree" FORCE)
                break()
            endif()
        endforeach()
    endif()
    if(LVGL_SOURCE_DIR AND EXISTS "${LVGL_SOURCE_DIR}/lvgl.h")
        add_subdirectory(frontend/lvgl)
    else()
        message(WARNING "LVGL source not found (set -DLVGL_SOURCE_DIR=...); skipping Sucuri binary")
    endif()
endif()

# ---------------------------------------------------------------------------
# Tests (Go + Blood backends + Protocol v1 probes + optional JSON UI sync)
# ---------------------------------------------------------------------------
find_package(Python3 COMPONENTS Interpreter QUIET)
find_program(GO_EXECUTABLE go)
find_program(BLOOD_EXECUTABLE blood)

if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/tools/regen_ui.sh")
    if(DEFINED ENV{UI_CODEGEN} AND EXISTS "$ENV{UI_CODEGEN}")
        add_test(NAME ui_json_sync COMMAND "${CMAKE_CURRENT_SOURCE_DIR}/tools/regen_ui.sh" --check)
        set_tests_properties(ui_json_sync PROPERTIES
            TIMEOUT 120
            ENVIRONMENT "UI_CODEGEN=$ENV{UI_CODEGEN}"
        )
    endif()
endif()

set(_sucuri_ext "")
if(WIN32)
    set(_sucuri_ext ".exe")
endif()

# Legacy Go sidecar probes and unit tests.
if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_BINARY_DIR}/backend/go/sucuri-worker${_sucuri_ext}")
    add_test(NAME backend_protocol
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_backend_protocol.py
                ${CMAKE_BINARY_DIR}/backend/go/sucuri-worker${_sucuri_ext})
    set_tests_properties(backend_protocol PROPERTIES TIMEOUT 120)
endif()

if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_BINARY_DIR}/backend/go/sucuri-bridge${_sucuri_ext}")
    add_test(NAME bridge_protocol
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_bridge_protocol.py
                ${CMAKE_BINARY_DIR}/backend/go/sucuri-bridge${_sucuri_ext})
    set_tests_properties(bridge_protocol PROPERTIES TIMEOUT 120)
endif()

if(GO_EXECUTABLE AND EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/backend/go/go.mod")
    add_test(NAME backend_go_unit
        COMMAND ${GO_EXECUTABLE} test ./...
        WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/backend/go)
    set_tests_properties(backend_go_unit PROPERTIES TIMEOUT 180)
endif()

# Blood sidecar probes and unit tests.
if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_BINARY_DIR}/backend/blood/sucuri-worker${_sucuri_ext}")
    add_test(NAME backend_protocol_blood
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_backend_protocol.py
                ${CMAKE_BINARY_DIR}/backend/blood/sucuri-worker${_sucuri_ext})
    set_tests_properties(backend_protocol_blood PROPERTIES TIMEOUT 120)
endif()

if(Python3_Interpreter_FOUND AND EXISTS "${CMAKE_BINARY_DIR}/backend/blood/sucuri-bridge${_sucuri_ext}")
    add_test(NAME bridge_protocol_blood
        COMMAND ${Python3_EXECUTABLE} ${CMAKE_CURRENT_SOURCE_DIR}/tests/test_bridge_protocol.py
                ${CMAKE_BINARY_DIR}/backend/blood/sucuri-bridge${_sucuri_ext})
    set_tests_properties(bridge_protocol_blood PROPERTIES TIMEOUT 120)
endif()

if(BLOOD_EXECUTABLE)
    add_test(NAME backend_blood_unit
        COMMAND ${BLOOD_EXECUTABLE} test
        WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/backend/blood)
    set_tests_properties(backend_blood_unit PROPERTIES TIMEOUT 300)
endif()

if(TARGET sucuri_ui AND GO_EXECUTABLE)
    add_test(NAME sucuri_go
        COMMAND ${GO_EXECUTABLE} test ./...
        WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/frontend/lvgl/go)
    set_tests_properties(sucuri_go PROPERTIES
        TIMEOUT 600
        ENVIRONMENT "CGO_ENABLED=1;GOCACHE=${CMAKE_BINARY_DIR}/go-cache;CGO_CFLAGS=${SUCURI_GO_TEST_CFLAGS};CGO_LDFLAGS=${SUCURI_GO_TEST_LDFLAGS};SUCURI_BRIDGE=${CMAKE_BINARY_DIR}/backend/blood/sucuri-bridge${_sucuri_ext}"
    )
endif()
