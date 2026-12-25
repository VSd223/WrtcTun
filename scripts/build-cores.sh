#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CORE_DIR="$ROOT/core"
DIST_SERVER="$ROOT/dist/core/server"
DIST_CLIENT="$ROOT/dist/core/client"
JNI_LIBS="$ROOT/android/app/src/main/jniLibs"
ANDROID_ASSETS="$ROOT/android/app/src/main/assets"
CORE_BIN="$CORE_DIR/bin"

mkdir -p "$DIST_SERVER" "$DIST_CLIENT" "$CORE_BIN" "$ANDROID_ASSETS"
cd "$CORE_DIR"

echo "==> Building server cores..."
export CGO_ENABLED=0
for spec in \
  "linux amd64 wrtctun-server-linux-amd64" \
  "linux arm64 wrtctun-server-linux-arm64" \
  "linux 386 wrtctun-server-linux-386" \
  "windows amd64 wrtctun-server-windows-amd64.exe" \
  "darwin amd64 wrtctun-server-darwin-amd64" \
  "darwin arm64 wrtctun-server-darwin-arm64"; do
  read -r os arch bin <<<"$spec"
  mkdir -p "$DIST_SERVER/$os-$arch"
  GOOS="$os" GOARCH="$arch" go build -ldflags="-s -w" -o "$DIST_SERVER/$os-$arch/$bin" ./cmd/server
  echo "  [OK] $DIST_SERVER/$os-$arch/$bin"
done
cp "$DIST_SERVER/linux-amd64/wrtctun-server-linux-amd64" "$CORE_BIN/wrtctun-server-linux-amd64"
cp "$DIST_SERVER/linux-amd64/wrtctun-server-linux-amd64" "$ANDROID_ASSETS/wrtctun-server-linux-amd64"

echo "==> Building desktop/Linux client cores..."
for spec in \
  "linux amd64 wrtctun-client-linux-amd64" \
  "linux arm64 wrtctun-client-linux-arm64" \
  "windows amd64 wrtctun-client-windows-amd64.exe" \
  "darwin arm64 wrtctun-client-darwin-arm64"; do
  read -r os arch bin <<<"$spec"
  mkdir -p "$DIST_CLIENT/$os-$arch"
  GOOS="$os" GOARCH="$arch" go build -ldflags="-checklinkname=0 -s -w" -o "$DIST_CLIENT/$os-$arch/$bin" ./cmd/client
  echo "  [OK] $DIST_CLIENT/$os-$arch/$bin"
done

if [[ -n "${ANDROID_NDK_HOME:-}" ]]; then
  NDK_BIN="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin"
  if [[ -d "$NDK_BIN" ]]; then
    echo "==> Building Android client cores (4 ABIs)..."
    export GOOS=android CGO_ENABLED=1
    for spec in \
      "arm64-v8a arm64 '' aarch64-linux-android24-clang" \
      "armeabi-v7a arm 7 armv7a-linux-androideabi24-clang" \
      "x86_64 amd64 '' x86_64-linux-android24-clang" \
      "x86 386 '' i686-linux-android24-clang"; do
      read -r abi arch arm cc <<<"$spec"
      arm="${arm//\'/}"
      mkdir -p "$JNI_LIBS/$abi" "$DIST_CLIENT/android-$abi"
      GOARCH="$arch" GOARM="$arm" CC="$NDK_BIN/$cc" go build -ldflags="-checklinkname=0 -s -w" -o "$JNI_LIBS/$abi/libclient.so" ./cmd/client
      cp "$JNI_LIBS/$abi/libclient.so" "$DIST_CLIENT/android-$abi/libclient.so"
      echo "  [OK] Android $abi"
    done
  fi
fi
