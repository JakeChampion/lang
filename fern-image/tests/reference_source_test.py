"""Require a retry of each transient error, and the pinned hash of each file."""

import hashlib
import io
from pathlib import Path
import tempfile
import unittest
import urllib.error

import reference_source


def http_error(code):
    return urllib.error.HTTPError('https://example.invalid/file', code, 'refused', None, None)


class Host:
    """Answers each request with the next item: an error to raise, or bytes."""

    def __init__(self, answers):
        self.answers = list(answers)
        self.requests = []

    def __call__(self, url, timeout):
        self.requests.append(url)
        answer = self.answers.pop(0)
        if isinstance(answer, Exception):
            raise answer
        return io.BytesIO(answer)


class FetchTests(unittest.TestCase):
    def fetch(self, answers):
        host = Host(answers)
        waits = []
        try:
            return reference_source.fetch('https://example.invalid/file', sleep=waits.append, urlopen=host), waits, host
        except Exception as error:
            return error, waits, host

    def test_first_answer(self):
        data, waits, host = self.fetch([b'source'])
        self.assertEqual((data, waits, len(host.requests)), (b'source', [], 1))

    def test_each_retry_code(self):
        for code in reference_source.RETRY_CODES:
            with self.subTest(code=code):
                data, waits, host = self.fetch([http_error(code), b'source'])
                self.assertEqual((data, waits, len(host.requests)), (b'source', [5], 2))

    def test_connection_errors(self):
        data, waits, _ = self.fetch([urllib.error.URLError('reset'), TimeoutError('slow'), b'source'])
        self.assertEqual((data, waits), (b'source', [5, 15]))

    def test_other_code_has_no_retry(self):
        error, waits, host = self.fetch([http_error(404), b'source'])
        self.assertIsInstance(error, urllib.error.HTTPError)
        self.assertEqual((error.code, waits, len(host.requests)), (404, [], 1))

    def test_last_error_after_each_wait(self):
        error, waits, host = self.fetch([http_error(503)] * 5)
        self.assertIsInstance(error, urllib.error.HTTPError)
        self.assertEqual((error.code, waits, len(host.requests)), (503, list(reference_source.RETRY_WAITS), 5))

    def test_last_connection_error_after_each_wait(self):
        error, waits, _ = self.fetch([urllib.error.URLError('reset')] * 5)
        self.assertIsInstance(error, urllib.error.URLError)
        self.assertEqual(waits, list(reference_source.RETRY_WAITS))


class DownloadTests(unittest.TestCase):
    files = {'lib/jxl/a.h': b'first', 'highway/hwy/b.h': b'second'}

    def test_each_file_from_its_repository(self):
        urls = []

        def get(url):
            urls.append(url)
            return self.files['highway/hwy/b.h' if 'highway' in url else 'lib/jxl/a.h']

        upstream = {name: hashlib.sha256(data).hexdigest() for name, data in self.files.items()}
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary) / 'source'
            reference_source.download(upstream, root, get)
            self.assertEqual({name: (root / name).read_bytes() for name in upstream}, self.files)
        self.assertEqual(urls, [reference_source.LIBJXL + 'lib/jxl/a.h', reference_source.HIGHWAY + 'hwy/b.h'])

    def test_other_bytes(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaisesRegex(ValueError, 'hash differs: lib/jxl/a.h'):
                reference_source.download({'lib/jxl/a.h': '0' * 64}, Path(temporary) / 'source', lambda url: b'other')

    def test_a_cached_file_needs_no_request(self):
        urls = []

        def get(url):
            urls.append(url)
            return b'first'

        good = hashlib.sha256(b'first').hexdigest()
        with tempfile.TemporaryDirectory() as temporary:
            cache = Path(temporary) / 'cache'
            for name in ('one', 'two'):
                reference_source.download({'lib/jxl/a.h': good}, Path(temporary) / name, get, cache)
                self.assertEqual((Path(temporary) / name / 'lib/jxl/a.h').read_bytes(), b'first')
            self.assertEqual(len(urls), 1)
            self.assertEqual([path.name for path in cache.iterdir()], [good])
            (cache / good).write_bytes(b'damaged')
            reference_source.download({'lib/jxl/a.h': good}, Path(temporary) / 'three', get, cache)
            self.assertEqual((Path(temporary) / 'three' / 'lib/jxl/a.h').read_bytes(), b'first')
            self.assertEqual(len(urls), 2)
            self.assertEqual((cache / good).read_bytes(), b'first')

    def test_the_cache_does_not_keep_other_bytes(self):
        with tempfile.TemporaryDirectory() as temporary:
            cache = Path(temporary) / 'cache'
            with self.assertRaisesRegex(ValueError, 'hash differs: lib/jxl/a.h'):
                reference_source.download({'lib/jxl/a.h': '0' * 64}, Path(temporary) / 'source', lambda url: b'other', cache)
            self.assertFalse(cache.exists())

    def test_sources_of_a_qualification(self):
        import qualify_jxl_bits

        seen = []

        def get(url):
            seen.append(url)
            return b'other'

        first = next(iter(qualify_jxl_bits.UPSTREAM))
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaisesRegex(ValueError, 'hash differs: ' + first):
                reference_source.main(['qualify_jxl_bits', str(Path(temporary) / 'source')], get)
        self.assertEqual(seen, [reference_source.LIBJXL + first])


if __name__ == '__main__':
    unittest.main()
