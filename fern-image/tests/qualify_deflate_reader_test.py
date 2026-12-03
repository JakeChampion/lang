import unittest

from unittest.mock import patch

from qualify_deflate_reader import corpus, worker_fields


class DeflateResultTests(unittest.TestCase):
    def test_known_stream_checks_reference_output_and_consumption(self):
        for wrong in (None, (b"x", 5), (b"", 0)):
            with self.subTest(wrong=wrong), patch("qualify_deflate_reader.reference", return_value=wrong):
                with self.assertRaisesRegex(ValueError, "zlib-0-zero-0-0"):
                    corpus()

    def test_rejections_require_both_decoder_results(self):
        case = dict(name="invalid", expected=None)
        prefix = "index=0 status=error"
        fields = worker_fields(case, prefix + " error=malformed eager_error=truncated", 0)
        self.assertEqual((fields["error"], fields["eager_error"]), ("malformed", "truncated"))
        for tail in ("", " error=malformed", " eager_error=truncated", " error=unexpected eager_error=truncated",
                     " error=malformed eager_error=limit eager_error=truncated"):
            with self.subTest(tail=tail), self.assertRaises(ValueError):
                worker_fields(case, prefix + tail, 0)

    def test_output_limit_is_distinct_from_corrupt_data(self):
        case = dict(name="output-limit", expected=None)
        worker_fields(case, "index=0 status=error error=limit eager_error=limit", 0)
        with self.assertRaises(ValueError):
            worker_fields(case, "index=0 status=error error=limit eager_error=malformed", 0)

    def test_empty_output_and_consumed_input(self):
        case = dict(name="empty", expected=(b"", 2))
        good = "index=7 status=ok bytes=0 consumed=2"
        worker_fields(case, good, 7)
        for line in (good + " bytes=0", good.replace("7", "0"), good.replace("bytes=0", "bytes=1"),
                     good.replace("consumed=2", "consumed=4")):
            with self.subTest(line=line), self.assertRaises(ValueError):
                worker_fields(case, line, 7)
