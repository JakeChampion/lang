"""Download the pinned sources of an offline reference reader."""

import hashlib
import importlib
from pathlib import Path
import sys
import time
import urllib.error
import urllib.request

LIBJXL = 'https://raw.githubusercontent.com/libjxl/libjxl/v0.12.0/'
HIGHWAY = 'https://raw.githubusercontent.com/google/highway/1.4.0/'

# The host answers a burst of requests with one of these codes. A file at a
# tag does not change, so a retry after a wait gets the same bytes.
RETRY_CODES = (429, 500, 502, 503, 504)
RETRY_WAITS = (5, 15, 45, 90)


def url_of(relative):
    if relative.startswith('highway/'):
        return HIGHWAY + relative.removeprefix('highway/')
    return LIBJXL + relative


def fetch(url, sleep=time.sleep, urlopen=urllib.request.urlopen):
    for wait in RETRY_WAITS + (None,):
        try:
            with urlopen(url, timeout=30) as response:
                return response.read()
        except urllib.error.HTTPError as error:
            if error.code not in RETRY_CODES or wait is None:
                raise
            reason = f'HTTP {error.code}'
        except (urllib.error.URLError, TimeoutError) as error:
            if wait is None:
                raise
            reason = str(error)
        print(f'{url}: {reason}; trying again in {wait} s', file=sys.stderr)
        sleep(wait)


def download(upstream, root, get=fetch):
    """Write each file of `upstream` below `root`, and require its hash."""
    root = Path(root)
    root.mkdir()
    for relative, expected in upstream.items():
        data = get(url_of(relative))
        if hashlib.sha256(data).hexdigest() != expected:
            raise ValueError('offline reference source hash differs: ' + relative)
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)


def main(arguments, get=fetch):
    module, root = arguments
    download(importlib.import_module(module).UPSTREAM, root, get)


if __name__ == '__main__':
    main(sys.argv[1:])
