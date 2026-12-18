#!/usr/bin/env bash
# Compila el instalador APK de Android (arm64-v8a) con el motor Go empaquetado (libfischglas.so).
# Requisitos: Go 1.27+, Node.js, JDK 17+, Android SDK/NDK y Gradle.
set -euo pipefail

node mobile/scripts/sync-shared-web.js
node mobile/scripts/sync-shared-web.js --check

NDK_DIR="${ANDROID_NDK_LATEST_HOME:-${ANDROID_NDK_HOME:-}}"
if [ -z "$NDK_DIR" ] && [ -d "${ANDROID_HOME:-}/ndk" ]; then
  NDK_DIR="$(ls -d "${ANDROID_HOME}"/ndk/* | sort -V | tail -n 1)"
fi
case "$(uname -s)" in
  Darwin) HOST_TAG="darwin-x86_64" ;;
  *)      HOST_TAG="linux-x86_64" ;;
esac
CC_BIN="$NDK_DIR/toolchains/llvm/prebuilt/$HOST_TAG/bin/aarch64-linux-android24-clang"
if [ ! -x "$CC_BIN" ]; then
  echo "ERROR: Android NDK clang no encontrado ($CC_BIN). Ver docs/ANDROID.md." >&2
  exit 1
fi

mkdir -p mobile/android-app/app/src/main/jniLibs/arm64-v8a
GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$CC_BIN" \
  go build -trimpath -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" \
  -o mobile/android-app/app/src/main/jniLibs/arm64-v8a/libfischglas.so ./cmd/fischglas

(cd mobile/android-app && gradle assembleDebug --no-daemon)

mkdir -p dist
cp mobile/android-app/app/build/outputs/apk/debug/app-debug.apk dist/Fischglas-android-arm64-debug.apk
(cd dist && sha256sum Fischglas-android-arm64-debug.apk > android-checksums.txt)
ls -lh dist/Fischglas-android-arm64-debug.apk
cat dist/android-checksums.txt
