#!/usr/bin/env bash
# Runs the ICC TAP programs and the ICC-managed decoder on ARM64 under
# QEMU_AARCH64 (default: qemu-aarch64). The lists of test.sh and test-wasm.sh
# give the native and the Wasm run of the same programs.
set -euo pipefail
cd "$(dirname "$0")/.."
FERN=${FERN:-fern}
mkdir -p build
"$FERN" -version
./scripts/programs.sh arm64 \
  tests/icc_envelope_test.fern \
  tests/icc_tag_data_test.fern \
  tests/icc_curv_eval_test.fern \
  tests/icc_curv_inverse_test.fern \
  tests/icc_power_inverse_test.fern \
  tests/icc_affine_inverse_test.fern \
  tests/icc_parametric_eval_test.fern \
  tests/icc_app2_test.fern \
  tests/icc_matrix_eval_test.fern \
  tests/icc_matrix_model_test.fern \
  tests/icc_matrix_trc_eval_test.fern \
  tests/icc_matrix_solve_test.fern \
  tests/icc_srgb_destination_test.fern \
  tests/icc_srgb_transform_test.fern \
  tests/icc_srgb_image_test.fern \
  tests/jpeg_managed_test.fern \
  tests/icc_quadratic_inverse_test.fern \
  tests/icc_inverse_test.fern
