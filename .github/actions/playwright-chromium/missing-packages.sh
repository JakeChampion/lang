#!/usr/bin/env bash
# Prints `packages=` and the Ubuntu packages that Chromium needs and the
# runner does not have, separated by spaces. Run it in the directory of a
# Playwright suite.
set -uo pipefail

report="$(npx playwright install-deps --dry-run chromium 2>&1)"
status=$?
echo "$report" >&2

if [ "$status" -eq 0 ] && grep -q '^All system dependencies are installed\.$' <<<"$report"; then
  echo "packages="
  exit 0
fi

# Playwright exits with 1 and prints the count, then one package on each line.
count="$(sed -n 's/^Missing system dependencies (\([0-9][0-9]*\)):$/\1/p' <<<"$report")"
packages="$(sed -n '/^Missing system dependencies (/,$p' <<<"$report" |
  sed -n 's/^  \([a-z0-9][a-z0-9+.:-]*\)$/\1/p' | tr '\n' ' ' | sed 's/ $//')"
if [ -z "$count" ] || [ "$(wc -w <<<"$packages")" -ne "$count" ]; then
  echo "::error::The dry run of playwright install-deps did not print a package list that this script can read." >&2
  exit 1
fi
echo "packages=$packages"
