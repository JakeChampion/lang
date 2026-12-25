#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
FERN=${FERN:-"$PWD/bin/fern"}
reference="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/jxl-sample-depth.XXXXXX")"
uv run --no-project python fern-image/tests/reference_source.py qualify_jxl_sample_depth "$reference/source"
uv run --no-project python fern-image/tests/qualify_jxl_sample_depth.py \
  --fern "$FERN" --target x86-64-linux --reference-source "$reference/source" --output "$reference/native"
uv run --no-project python fern-image/tests/qualify_jxl_sample_depth.py \
  --fern "$FERN" --target wasm32-wasi --reference-source "$reference/source" --output "$reference/wasm" \
  --runner wasmtime --runner run --runner=--dir=.
