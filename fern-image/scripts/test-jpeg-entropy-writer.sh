#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
FERN=${FERN:-fern}
CC=${CC:-cc}
UV=${UV:-uv}
mode=${1:-native}
runner=()
case "$mode" in
  native) target=x86-64-linux; runner=(--native-target "$target") ;;
  arm64) target=arm64-linux; runner=(--qemu "$(command -v "${QEMU_AARCH64:-qemu-aarch64}")") ;;
  wasm) target=wasm32-wasi; runner=(--wasmtime "$(command -v wasmtime)") ;;
  *) echo "usage: test-jpeg-entropy-writer.sh native|wasm|arm64" >&2; exit 1 ;;
esac
read -r -a jpeg_flags <<<"$(pkg-config --cflags --libs libjpeg)"
library=${JPEG_REFERENCE_LIBRARY:-$(pkg-config --variable=libdir libjpeg)/libjpeg.so}
mkdir -p build
"$CC" -Wall -Wextra -Werror tests/reference_jpeg_coefficients.c "${jpeg_flags[@]}" -o "build/jpeg-entropy-oracle-$mode"
"$FERN" -check tests/jpeg_entropy_writer.fern
"$FERN" -target "$target" -sanitize -o "build/jpeg-entropy-writer-$mode" tests/jpeg_entropy_writer.fern
"$UV" run --no-project python tests/qualify_jpeg_entropy_writer.py \
  "build/jpeg-entropy-writer-$mode" "$(command -v "$FERN")" "build/jpeg-entropy-oracle-$mode" \
  "build/jpeg-entropy-writer-$mode.json" --reference-library "$library" "${runner[@]}"
