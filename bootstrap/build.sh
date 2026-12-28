#!/bin/sh
# Ichor Zero-Dependency Self-Hosting Bootstrapper
# Requires ONLY: clang (LLVM) and gzip. Zero Go, Rust, Python, or Node required!
#
# Usage:
#   sh bootstrap/build.sh            # Build native self-hosted compiler at build/ichor
#   sh bootstrap/build.sh --verify   # Full Stage-0 -> Stage-1 -> Stage-2 bit-for-bit fixed-point check
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BUILD="$ROOT/build"
mkdir -p "$BUILD"

CC="${CC:-clang}"
CFLAGS="-O3 -Wno-override-module -I$ROOT/runtime"
# Add -mcpu=native on arm64/macOS and -march=native on x86_64 when supported
case "$(uname -m)" in
    arm64|aarch64) CFLAGS="$CFLAGS -mcpu=native" ;;
    x86_64|amd64)  CFLAGS="$CFLAGS -march=native" ;;
esac

sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    else
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}

echo "[ichor bootstrap] decompressing seed IR (bootstrap/ichor_stage0.ll.gz)..."
gzip -dc "$ROOT/bootstrap/ichor_stage0.ll.gz" > "$BUILD/stage0.ll"

echo "[ichor bootstrap] compiling Stage-0 seed compiler with $CC..."
$CC $CFLAGS "$BUILD/stage0.ll" "$ROOT/runtime/ichor_rt.c" -o "$BUILD/ichor_stage0" -lm

echo "[ichor bootstrap] Stage-0 compiling compiler/ichorc.ichor -> build/stage1.ll..."
"$BUILD/ichor_stage0" emit-llvm "$ROOT/compiler/ichorc.ichor" "$BUILD/stage1.ll"

echo "[ichor bootstrap] compiling Stage-1 self-hosted compiler -> build/ichor..."
$CC $CFLAGS "$BUILD/stage1.ll" "$ROOT/runtime/ichor_rt.c" -o "$BUILD/ichor" -lm

if [ "${1:-}" = "--verify" ]; then
    echo "[ichor bootstrap] Stage-1 compiling compiler/ichorc.ichor -> build/stage2.ll..."
    "$BUILD/ichor" emit-llvm "$ROOT/compiler/ichorc.ichor" "$BUILD/stage2.ll"
    H1="$(sha256_of "$BUILD/stage1.ll")"
    H2="$(sha256_of "$BUILD/stage2.ll")"
    echo "  stage1.ll sha256: $H1"
    echo "  stage2.ll sha256: $H2"
    if [ "$H1" != "$H2" ]; then
        echo "ERROR: self-hosting fixed-point mismatch!" >&2
        exit 1
    fi
    echo "[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)"
fi

"$BUILD/ichor" --version
echo "[ichor bootstrap] ready: $BUILD/ichor"
