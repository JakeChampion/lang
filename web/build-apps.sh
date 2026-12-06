#!/usr/bin/env bash
# Compile the apps of std/android/ui that web/app.html shows.
#
#   ./web/build-apps.sh DEST     # writes DEST/apps/NAME.wasm and DEST/apps/fonts/
#
# Each app is the web.fern of an example, a WASI command of
# std/android/ui/web. The compiler is bin/fern-selfhost, or the one that
# FERN_SELFHOST names.
set -euo pipefail

if [ $# -ne 1 ]; then
  echo "usage: web/build-apps.sh DEST" >&2
  exit 2
fi

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/.." && pwd)"
dest="$1"
selfhost="${FERN_SELFHOST:-$root/bin/fern-selfhost}"

mkdir -p "$dest/apps"
for app in counter todo press tune; do
  "$selfhost" -target wasm32-wasi -emit core-module \
    -o "$dest/apps/$app.wasm" "$root/examples/android/$app/web.fern" "$root/internal/stdlib"
  echo "wrote $dest/apps/$app.wasm"
done

# The fonts that the page gives each app.
fonts="$root/examples/android/paper/testfonts"
mkdir -p "$dest/apps/fonts"
cp -L "$fonts/Roboto-Regular.ttf" "$fonts/Roboto-Medium.ttf" "$fonts/Roboto-Bold.ttf" "$fonts/OFL.txt" "$dest/apps/fonts/"
