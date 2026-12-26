"""Download the pinned sources of an offline reference reader."""

import hashlib
import importlib
import os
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


def matches(data, expected):
    return hashlib.sha256(data).hexdigest() == expected


def source(relative, expected, get, cache):
    """The bytes of a file, from `cache` when it has them.

    The cache is a directory with one file for each hash. A file with other
    bytes than its name says does not count.
    """
    kept = cache / expected if cache else None
    if kept and kept.is_file():
        data = kept.read_bytes()
        if matches(data, expected):
            return data
    data = get(url_of(relative))
    if not matches(data, expected):
        raise ValueError('offline reference source hash differs: ' + relative)
    if kept:
        cache.mkdir(parents=True, exist_ok=True)
        part = cache / f'{expected}.{os.getpid()}'
        part.write_bytes(data)
        part.replace(kept)
    return data


def download(upstream, root, get=fetch, cache=None):
    """Write each file of `upstream` below `root`, and require its hash."""
    root = Path(root)
    root.mkdir()
    for relative, expected in upstream.items():
        data = source(relative, expected, get, cache)
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)


def main(arguments, get=fetch):
    module, root = arguments
    cache = os.environ.get('FERN_REFERENCE_CACHE')
    download(importlib.import_module(module).UPSTREAM, root, get, Path(cache) if cache else None)


if __name__ == '__main__':
    main(sys.argv[1:])
