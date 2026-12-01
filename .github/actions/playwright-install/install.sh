#!/usr/bin/env bash
set -uo pipefail

# PLAYWRIGHT_INSTALL and RETRY_DELAY let a test replace the command and the
# delay.
install=${PLAYWRIGHT_INSTALL:-npx playwright install --with-deps chromium}
delay_unit=${RETRY_DELAY:-20}
max=4
attempt=1
while true; do
  echo "::group::Playwright install attempt $attempt/$max"
  if $install; then
    echo "::endgroup::"
    exit 0
  fi
  echo "::endgroup::"
  if [ "$attempt" -eq "$max" ]; then
    echo "::error::Playwright did not install Chromium and its packages in $max attempts. Check the Ubuntu archive and the Playwright download host."
    exit 1
  fi
  sleep $((attempt * delay_unit))
  attempt=$((attempt + 1))
done
