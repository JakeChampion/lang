"""Check the eager, row and provider observations of the PNG corpus worker."""
import unittest

from qualify_png import worker_fields


class WorkerFieldTests(unittest.TestCase):
    def setUp(self):
        self.case = {"name": "malformed", "expected": None}
        self.record = ("index=0 status=error error=scanline row_error=scanline provider_error=scanline "
                       "incremental_error=scanline incremental_provider_error=scanline")

    def test_each_decoder_reports_a_rejection(self):
        self.assertEqual(worker_fields(self.record, 0, self.case)["error"], "scanline")
        for token in self.record.split():
            with self.subTest(token=token), self.assertRaises(ValueError):
                worker_fields(" ".join(t for t in self.record.split() if t != token), 0, self.case)
        for record in ["index=0 status=error", self.record + " error=scanline",
                       self.record.replace("scanline", "unexpected"), self.record.replace("row_error=scanline", "row_error=crc")]:
            with self.subTest(record=record), self.assertRaises(ValueError):
                worker_fields(record, 0, self.case)

    def test_eager_and_row_paths_can_have_distinct_expected_errors(self):
        case = dict(self.case, eager_error="scanline", row_error="unsupported")
        record = self.record.replace("_error=scanline", "_error=unsupported")
        worker_fields(record, 0, case)
        with self.assertRaises(ValueError):
            worker_fields(record, 0, dict(case, eager_error="length"))

    def test_complete_success_record(self):
        case = dict(self.case, expected=((1, 1), "RGB", bytes(3)))
        record = "index=0 status=ok width=1 height=1 channels=3 first=0 count=1"
        worker_fields(record, 0, case)
        with self.assertRaises(ValueError):
            worker_fields(record + " width=1", 0, case)
