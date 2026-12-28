#!/bin/sh
# Writes build/walkie-rooms.tar.gz, with the room server for the two CPU types.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../../.." && pwd)
out="$root/build/walkie-rooms"
mkdir -p "$out"
cp "$here/Caddyfile" "$here/Dockerfile" "$here/README.md" "$here/check.py" "$here/compose.yaml" "$here/setup.sh" "$out/"
for cpu in x86-64:amd64 arm64:arm64; do
  "$root/bin/fern" -target "${cpu%:*}-linux" -O -o "$out/walkie-server-${cpu#*:}" "$here/../server.fern"
done
tar czf "$root/build/walkie-rooms.tar.gz" -C "$root/build" walkie-rooms
echo "build/walkie-rooms.tar.gz"
