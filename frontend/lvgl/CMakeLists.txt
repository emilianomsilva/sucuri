# C-only Sucuri UI library: generated JSON->LVGL C + minimal runtime glue.
# The Go application lives in frontend/lvgl/go and links this archive plus the
# in-process Go backend service.
set(SUCURI_UI_GEN_DIR "${CMAKE_CURRENT_SOURCE_DIR}/generated")

find_package(PkgConfig QUIET)
if(PkgConfig_FOUND)
    pkg_check_modules(SUCURI_SDL2 QUIET IMPORTED_TARGET sdl2)
endif()

set(_sdl2_target "")
if(TARGET PkgConfig::SUCURI_SDL2)
    set(_sdl2_target PkgConfig::SUCURI_SDL2)
else()
    find_package(SDL2 QUIET CONFIG)
    if(TARGET SDL2::SDL2)
        set(_sdl2_target SDL2::SDL2)
    elseif(TARGET SDL2::SDL2-static)
        set(_sdl2_target SDL2::SDL2-static)
    else()
        find_path(SUCURI_SDL2_INCLUDE_DIR NAMES SDL2/SDL.h)
        find_library(SUCURI_SDL2_LIBRARY NAMES SDL2 SDL2-static)
        if(SUCURI_SDL2_INCLUDE_DIR AND SUCURI_SDL2_LIBRARY)
            add_library(sucuri_sdl2 INTERFACE)
            target_include_directories(sucuri_sdl2 INTERFACE ${SUCURI_SDL2_INCLUDE_DIR})
            target_link_libraries(sucuri_sdl2 INTERFACE ${SUCURI_SDL2_LIBRARY})
            set(_sdl2_target sucuri_sdl2)
        endif()
    endif()
endif()
if(NOT _sdl2_target)
    message(FATAL_ERROR "SDL2 development files not found (install SDL2 or set pkg-config)")
endif()

set(LV_BUILD_CONF_DIR "${CMAKE_CURRENT_SOURCE_DIR}" CACHE PATH "" FORCE)
set(LV_BUILD_LVGL_H_SIMPLE_INCLUDE OFF CACHE BOOL "" FORCE)
set(LV_CONF_SKIP OFF CACHE BOOL "" FORCE)
set(CONFIG_LV_BUILD_DEMOS OFF CACHE BOOL "" FORCE)
set(CONFIG_LV_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(CONFIG_LV_USE_THORVG OFF CACHE BOOL "" FORCE)
set(LV_BUILD_INSTALL OFF CACHE BOOL "" FORCE)
set(LV_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(LV_USE_FIND_PACKAGE ON CACHE BOOL "" FORCE)
set(LV_USE_PKG_CONFIG ON CACHE BOOL "" FORCE)
set(LV_FETCH_DEPENDENCIES OFF CACHE BOOL "" FORCE)

add_subdirectory("${LVGL_SOURCE_DIR}" "${CMAKE_BINARY_DIR}/lvgl" EXCLUDE_FROM_ALL)

set(SUCURI_APP_VERSION "${CMAKE_PROJECT_VERSION}" CACHE STRING "Product version injected into the Sucuri binary")
if(NOT SUCURI_APP_VERSION)
    set(SUCURI_APP_VERSION "0.1.1")
endif()
if(NOT DEFINED SUCURI_BUILD_DATE OR SUCURI_BUILD_DATE STREQUAL "")
    string(TIMESTAMP SUCURI_BUILD_DATE "%Y-%m-%d" UTC)
endif()
set(SUCURI_BUILD_DATE "${SUCURI_BUILD_DATE}" CACHE STRING "Build date injected into the Sucuri binary (UTC YYYY-MM-DD)")

set(SUCURI_GENERATED_SOURCES
    generated/ui_lvgl.c
    generated/ui_icons.c
)
if(EXISTS "${SUCURI_UI_GEN_DIR}/ui_fonts.c")
    list(APPEND SUCURI_GENERATED_SOURCES generated/ui_fonts.c)
endif()
if(EXISTS "${SUCURI_UI_GEN_DIR}/ui_assets.c")
    list(APPEND SUCURI_GENERATED_SOURCES generated/ui_assets.c)
endif()

add_library(sucuri_ui STATIC
    ${SUCURI_GENERATED_SOURCES}
    c/runtime.c
)

target_include_directories(sucuri_ui
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}
        ${CMAKE_CURRENT_SOURCE_DIR}/generated
        ${CMAKE_CURRENT_SOURCE_DIR}/c
        ${LVGL_SOURCE_DIR}
        ${LVGL_SOURCE_DIR}/include
)

set_target_properties(sucuri_ui PROPERTIES LINKER_LANGUAGE C)
target_compile_definitions(sucuri_ui PUBLIC LV_CONF_INCLUDE_SIMPLE)
if(CMAKE_C_COMPILER_ID MATCHES "GNU|Clang")
    target_compile_options(sucuri_ui PRIVATE -Wall -Wextra -Wno-unused-parameter)
endif()
target_link_libraries(sucuri_ui PUBLIC lvgl ${_sdl2_target})
if(UNIX AND NOT APPLE)
    target_link_libraries(sucuri_ui PUBLIC m pthread dl)
elseif(APPLE)
    target_link_libraries(sucuri_ui PUBLIC m pthread)
elseif(WIN32)
    target_link_libraries(sucuri_ui PUBLIC winmm)
endif()

# CGO/LDFLAGS shared between the build and the ctest go test invocation.
set(_sucuri_go_include_flags
    "-DLV_CONF_INCLUDE_SIMPLE -I${CMAKE_CURRENT_SOURCE_DIR} -I${CMAKE_CURRENT_SOURCE_DIR}/c -I${CMAKE_CURRENT_SOURCE_DIR}/generated -I${LVGL_SOURCE_DIR} -I${LVGL_SOURCE_DIR}/include")
set(_sucuri_go_lib_dirs
    "-L${CMAKE_BINARY_DIR}/frontend/lvgl -L${CMAKE_BINARY_DIR}/lvgl")
set(_sucuri_go_system_libs "-lsucuri_ui -llvgl")
if(WIN32)
    set(_sucuri_go_system_libs "${_sucuri_go_system_libs} -lSDL2 -lwinmm")
elseif(APPLE)
    set(_sucuri_go_system_libs "${_sucuri_go_system_libs} -lSDL2 -lm -lpthread")
else()
    set(_sucuri_go_system_libs "${_sucuri_go_system_libs} -lSDL2 -lm -lpthread -ldl")
endif()
set(SUCURI_GO_CFLAGS "${_sucuri_go_include_flags}" CACHE INTERNAL "")
set(SUCURI_GO_LDFLAGS "${_sucuri_go_lib_dirs} ${_sucuri_go_system_libs}" CACHE INTERNAL "")
set(SUCURI_GO_TEST_CFLAGS "${_sucuri_go_include_flags}" CACHE INTERNAL "")
set(SUCURI_GO_TEST_LDFLAGS "${_sucuri_go_lib_dirs} ${_sucuri_go_system_libs}" CACHE INTERNAL "")
set(SUCURI_GO_SERVICE_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../../backend/go" CACHE INTERNAL "")

find_program(GO_EXECUTABLE go)
if(GO_EXECUTABLE)
    if(WIN32)
        set(SUCURI_GO_BIN "${CMAKE_BINARY_DIR}/sucuri${CMAKE_EXECUTABLE_SUFFIX}")
        set(SUCURI_GO_WINDOWS TRUE)
    else()
        set(SUCURI_GO_BIN "${CMAKE_BINARY_DIR}/sucuri")
        set(SUCURI_GO_WINDOWS FALSE)
    endif()
    file(GLOB SUCURI_GO_SOURCES CONFIGURE_DEPENDS "${CMAKE_CURRENT_SOURCE_DIR}/go/*.go")
    file(GLOB_RECURSE SUCURI_BACKEND_GO_SOURCES CONFIGURE_DEPENDS "${SUCURI_GO_SERVICE_DIR}/*.go")
    add_custom_command(
        OUTPUT "${SUCURI_GO_BIN}"
        COMMAND ${CMAKE_COMMAND}
            "-DSUCURI_UI_LIB=$<TARGET_FILE:sucuri_ui>"
            "-DSUCURI_GO_CACHE=${CMAKE_BINARY_DIR}/go-cache"
            "-DSUCURI_GO_CFLAGS=${SUCURI_GO_CFLAGS}"
            "-DSUCURI_GO_LDFLAGS=${SUCURI_GO_LDFLAGS}"
            "-DSUCURI_GO_WINDOWS=${SUCURI_GO_WINDOWS}"
            "-DSUCURI_APP_VERSION=${SUCURI_APP_VERSION}"
            "-DSUCURI_BUILD_DATE=${SUCURI_BUILD_DATE}"
            "-DSUCURI_GO_EXECUTABLE=${GO_EXECUTABLE}"
            "-DSUCURI_GO_OUTPUT=${SUCURI_GO_BIN}"
            "-DSUCURI_GO_DIR=${CMAKE_CURRENT_SOURCE_DIR}/go"
            -P "${CMAKE_CURRENT_SOURCE_DIR}/go_build.cmake"
        DEPENDS sucuri_ui ${SUCURI_GO_SOURCES} ${SUCURI_BACKEND_GO_SOURCES} go/go.mod go_build.cmake
        VERBATIM
    )
    add_custom_target(sucuri_app ALL DEPENDS "${SUCURI_GO_BIN}")
else()
    message(WARNING "Go toolchain not found; skipping Sucuri binary")
endif()
