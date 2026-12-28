#!/bin/sh
# Starts the room server on a new Ubuntu host: sh setup.sh NAME
set -eu
[ $# -eq 1 ] || { echo "usage: sh setup.sh NAME" >&2; exit 2; }
name=$1
cd "$(dirname "$0")"

# The server has no code path for an older CPU.
case $(uname -m) in
  x86_64) need="avx2 bmi2 aes pclmulqdq sha_ni" ;;
  aarch64) need="aes pmull sha2 crc32 atomics asimdhp asimddp" ;;
  *) echo "The CPU type $(uname -m) has no build." >&2; exit 1 ;;
esac
have=" $(grep -m1 -E '^(flags|Features)' /proc/cpuinfo | cut -d: -f2) "
for flag in $need; do
  case $have in
    *" $flag "*) ;;
    *) echo "This CPU does not have $flag. Use an ARM or a recent AMD server." >&2; exit 1 ;;
  esac
done
echo "CPU: ok"

if ! docker compose version >/dev/null 2>&1; then
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y docker.io docker-compose-v2 docker-buildx
fi
echo "WALKIE_HOST=$name" > .env
docker compose up -d --build
echo "Wait for the certificate, then run on your computer: python3 check.py $name"
