#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
toolchain="${ANDROID_NDK_HOME:?Set ANDROID_NDK_HOME to the Android NDK folder}/toolchains/llvm/prebuilt/linux-x86_64/bin"
build_abi() {
    local abi="$1" arch="$2" compiler="$3"
    local dest="android/app/src/main/jniLibs/$abi"
    mkdir -p "$dest"
    GOOS=android GOARCH="$arch" GOARM=7 CGO_ENABLED=1 CC="$toolchain/$compiler" \
        go build -buildvcs=false -trimpath -buildmode=c-shared \
        -ldflags='-s -w -extldflags=-Wl,-z,max-page-size=16384' \
        -o "$dest/libwifibox.so" .
    rm "$dest/libwifibox.h"
}
build_abi armeabi-v7a arm armv7a-linux-androideabi24-clang
build_abi arm64-v8a arm64 aarch64-linux-android24-clang
