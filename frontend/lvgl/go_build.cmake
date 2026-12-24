# Invoked by CMake as: cmake -DSUCURI_GO_... -P go_build.cmake
file(SHA256 "${SUCURI_UI_LIB}" SUCURI_UI_HASH)
set(_sucuri_ldflags "-X main.buildStamp=${SUCURI_UI_HASH}")
if(NOT SUCURI_APP_VERSION)
    set(SUCURI_APP_VERSION "0.1.2")
endif()
if(NOT SUCURI_BUILD_DATE)
    string(TIMESTAMP SUCURI_BUILD_DATE "%Y-%m-%d" UTC)
endif()
string(APPEND _sucuri_ldflags " -X main.appVersion=${SUCURI_APP_VERSION}")
string(APPEND _sucuri_ldflags " -X main.buildDate=${SUCURI_BUILD_DATE}")
if(CMAKE_BUILD_TYPE STREQUAL "Release" OR CMAKE_BUILD_TYPE STREQUAL "MinSizeRel")
    string(APPEND _sucuri_ldflags " -s -w")
endif()
if(SUCURI_GO_WINDOWS)
    string(APPEND _sucuri_ldflags " -H=windowsgui")
endif()
execute_process(
    COMMAND "${CMAKE_COMMAND}" -E env
        "CGO_ENABLED=1"
        "GOCACHE=${SUCURI_GO_CACHE}"
        "CGO_CFLAGS=${SUCURI_GO_CFLAGS}"
        "CGO_LDFLAGS=${SUCURI_GO_LDFLAGS}"
        "${SUCURI_GO_EXECUTABLE}"
        build -trimpath
        "-ldflags=${_sucuri_ldflags}"
        -o "${SUCURI_GO_OUTPUT}" .
    WORKING_DIRECTORY "${SUCURI_GO_DIR}"
    RESULT_VARIABLE SUCURI_GO_RESULT
)
if(NOT SUCURI_GO_RESULT EQUAL 0)
    message(FATAL_ERROR "go build failed with exit code ${SUCURI_GO_RESULT}")
endif()
