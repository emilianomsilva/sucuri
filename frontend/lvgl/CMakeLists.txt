# C-only LVGL frontend library: generated UI code + minimal runtime glue.
# The Go application lives in frontend/lvgl/go and links this archive.
set(SUCURI_LVGL_GEN_DIR "${CMAKE_CURRENT_SOURCE_DIR}/generated")

find_package(PkgConfig REQUIRED)
pkg_check_modules(SUCURI_SDL2 REQUIRED IMPORTED_TARGET sdl2)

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

add_subdirectory("${SUCURI_LVGL_DIR}" "${CMAKE_BINARY_DIR}/lvgl" EXCLUDE_FROM_ALL)

set(SUCURI_LVGL_GENERATED_SOURCES
    generated/ui_lvgl.c
    generated/ui_icons.c
)
if(EXISTS "${SUCURI_LVGL_GEN_DIR}/ui_fonts.c")
    list(APPEND SUCURI_LVGL_GENERATED_SOURCES generated/ui_fonts.c)
endif()
if(EXISTS "${SUCURI_LVGL_GEN_DIR}/ui_assets.c")
    list(APPEND SUCURI_LVGL_GENERATED_SOURCES generated/ui_assets.c)
endif()

add_library(sucuri_lvgl_ui STATIC
    ${SUCURI_LVGL_GENERATED_SOURCES}
    c/runtime.c
)

target_include_directories(sucuri_lvgl_ui
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}
        ${CMAKE_CURRENT_SOURCE_DIR}/generated
        ${CMAKE_CURRENT_SOURCE_DIR}/c
        ${SUCURI_LVGL_DIR}
        ${SUCURI_LVGL_DIR}/include
)

set_target_properties(sucuri_lvgl_ui PROPERTIES LINKER_LANGUAGE C)
target_compile_definitions(sucuri_lvgl_ui PUBLIC LV_CONF_INCLUDE_SIMPLE)
target_compile_options(sucuri_lvgl_ui PRIVATE -Wall -Wextra -Wno-unused-parameter)
target_link_libraries(sucuri_lvgl_ui PUBLIC lvgl PkgConfig::SUCURI_SDL2 m pthread)

find_program(GO_EXECUTABLE go)
if(GO_EXECUTABLE)
    set(SUCURI_LVGL_GO_BIN "${CMAKE_BINARY_DIR}/sucuri-lvgl")
    file(GLOB SUCURI_LVGL_GO_SOURCES CONFIGURE_DEPENDS "${CMAKE_CURRENT_SOURCE_DIR}/go/*.go")
    add_custom_command(
        OUTPUT "${SUCURI_LVGL_GO_BIN}"
        COMMAND ${CMAKE_COMMAND}
            "-DSUCURI_LVGL_UI_LIB=$<TARGET_FILE:sucuri_lvgl_ui>"
            "-DSUCURI_GO_CACHE=${CMAKE_BINARY_DIR}/go-cache"
            "-DSUCURI_GO_CFLAGS=-DLV_CONF_INCLUDE_SIMPLE -I${CMAKE_CURRENT_SOURCE_DIR} -I${CMAKE_CURRENT_SOURCE_DIR}/c -I${CMAKE_CURRENT_SOURCE_DIR}/generated -I${SUCURI_LVGL_DIR} -I${SUCURI_LVGL_DIR}/include"
            "-DSUCURI_GO_LDFLAGS=-L${CMAKE_BINARY_DIR}/frontend/lvgl -L${CMAKE_BINARY_DIR}/lvgl -lsucuri_lvgl_ui -llvgl -lSDL2 -lm -lpthread -ldl"
            "-DSUCURI_GO_EXECUTABLE=${GO_EXECUTABLE}"
            "-DSUCURI_GO_OUTPUT=${SUCURI_LVGL_GO_BIN}"
            "-DSUCURI_GO_DIR=${CMAKE_CURRENT_SOURCE_DIR}/go"
            -P "${CMAKE_CURRENT_SOURCE_DIR}/go_build.cmake"
        DEPENDS sucuri_lvgl_ui ${SUCURI_LVGL_GO_SOURCES} go/go.mod go_build.cmake
        VERBATIM
    )
    add_custom_target(sucuri_lvgl_sidecar ALL DEPENDS "${SUCURI_LVGL_GO_BIN}")
else()
    message(WARNING "Go toolchain not found; skipping sucuri-lvgl binary")
endif()
