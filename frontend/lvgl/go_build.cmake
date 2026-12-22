# Invoked by CMake as: cmake -DSUCURI_GO_... -P go_build.cmake
file(SHA256 "${SUCURI_LVGL_UI_LIB}" SUCURI_LVGL_UI_HASH)
execute_process(
    COMMAND "${CMAKE_COMMAND}" -E env
        "CGO_ENABLED=1"
        "GOCACHE=${SUCURI_GO_CACHE}"
        "CGO_CFLAGS=${SUCURI_GO_CFLAGS}"
        "CGO_LDFLAGS=${SUCURI_GO_LDFLAGS}"
        "${SUCURI_GO_EXECUTABLE}"
        build -trimpath
        "-ldflags=-X main.buildStamp=${SUCURI_LVGL_UI_HASH}"
        -o "${SUCURI_GO_OUTPUT}" .
    WORKING_DIRECTORY "${SUCURI_GO_DIR}"
    RESULT_VARIABLE SUCURI_GO_RESULT
)
if(NOT SUCURI_GO_RESULT EQUAL 0)
    message(FATAL_ERROR "go build failed with exit code ${SUCURI_GO_RESULT}")
endif()
