#!/usr/bin/env bash
# Compiles the showcase's browser assets with the Fern compiler named by $1:
# the Wasm kernels, and the Swarm kernel editor (the Fern compiler built
# for the browser, its WASI host, and the tangled kernel source).
set -euo pipefail
case "$1" in
  /*) fern="$1" ;;
  */*) fern="$PWD/$1" ;;
  *) fern="$(command -v "$1")" ;;
esac
cd "$(dirname "$0")"
root=../..

"$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o web/swarm/kernel.wasm swarm.fern.md
"$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o web/blockyard/kernel.wasm voxel.fern.md
"$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o web/contour/kernel.wasm contour.fern.md
"$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o web/uxn/kernel.wasm uxn.fern.md
mkdir -p web/bench
for kernel in measure handshake imaging torrent; do
  "$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o "web/bench/$kernel.wasm" "$kernel.fern.md"
done
for kernel in foundry circuit patchbay prism; do
  "$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -O -o "web/labs/$kernel.wasm" "$kernel.fern.md"
done

editor=web/swarm/compiler
mkdir -p "$editor"
"$fern" -stdlib "$root/internal/stdlib" -target wasm32-wasi -emit core-module -embed "$root/internal/stdlib" -o "$editor/playground.wasm" \
  "$PWD/$root/compiler/playground_run.fern"
cp "$root/web/wasi-shim.js" "$root/web/driver-worker.js" "$editor/"
"$fern" -tangle swarm.fern.md > "$editor/kernel.fern"
