"""Reject invalid benchmark evidence before any performance comparison."""

import struct
import unittest

from benchmark_qoi import observation, timing_summary, trial_order
from qualify_qoi import Descriptor, check_framing


class FramingTests(unittest.TestCase):
    def test_chunk_boundaries_and_pixel_count(self):
        desc = Descriptor(1, 1, 4, 0)
        header = struct.pack(">4sIIBB", b"qoif", 1, 1, 4, 0)
        marker = bytes(7) + b"\1"
        for body in [b"\0", b"\x40", b"\x80\0", b"\xc0", b"\xfeRGB", b"\xffRGBA"]:
            check_framing(header + body + marker, desc)
        for body in [b"", b"\0\0", b"\xc1", b"\x80", b"\xfeRG", b"\xffRGB"]:
            with self.subTest(body=body), self.assertRaises(ValueError):
                check_framing(header + body + marker, desc)
        for ending in [bytes(8), marker + b"\0", marker * 2]:
            with self.subTest(ending=ending), self.assertRaises(ValueError):
                check_framing(header + b"\0" + ending, desc)


class ObservationTests(unittest.TestCase):
    value = bytes([2, 7, 4])
    stdout = '100 27 3 18'
    stderr = '  1048576 maximum resident set size\nleakcheck: allocs=8 frees=8 live_bytes=0\n'

    def test_valid_and_resolution_limited_samples(self):
        result = observation(self.stdout, self.stderr, self.value, 3, 1000, True)
        self.assertEqual(result['inner_ns'], 100)
        self.assertFalse(result['timer_resolution_limited'])
        self.assertEqual(result['worker_heap'], {'allocs': 8, 'frees': 8, 'live_bytes': 0})
        self.assertNotIn('worker_heap', observation(self.stdout, self.stderr, self.value, 3, 1000, False))
        result = observation('0 27 3 18', self.stderr, self.value, 3, 1000, True)
        self.assertTrue(result['timer_resolution_limited'])

    def test_reject_corrupt_loop_and_timer_records(self):
        for text in ['100 28 3 18', '100 27 4 18', '100 27 3 19',
                     '100 27 3', '100 27 3 18 0', 'nan 27 3 18',
                     '-1 27 3 18', '1000 27 3 18', '1001 27 3 18']:
            with self.subTest(stdout=text), self.assertRaises(ValueError):
                observation(text, self.stderr, self.value, 3, 1000, True)

    def test_reject_missing_duplicate_and_zero_memory(self):
        for text in ['', self.stderr + self.stderr, '0 maximum resident set size\n']:
            with self.subTest(stderr=text), self.assertRaises(ValueError):
                observation(self.stdout, text, self.value, 3, 1000, False)

    def test_linux_rss_units_and_unavailable_measurements(self):
        for raw, expected in [(37, 37 * 1024), (0, None)]:
            observed = observation(self.stdout, f'peak_rss_kib={raw}\n', self.value,
                                   3, 1000, False, 'Linux')
            self.assertEqual(observed['peak_rss_time_kib'], raw)
            self.assertEqual(observed['peak_rss_bytes'], expected)
        for text in ['', 'peak_rss_kib=-1', 'peak_rss_kib=1\npeak_rss_kib=2', self.stderr]:
            with self.subTest(stderr=text), self.assertRaises(ValueError):
                observation(self.stdout, text, self.value, 3, 1000, False, 'Linux')

    def test_reject_missing_duplicate_or_unbalanced_heap(self):
        for census in ['', 'allocs=0 frees=0 live_bytes=0', 'allocs=8 frees=7 live_bytes=0',
                       'allocs=8 frees=8 live_bytes=1', 'allocs=8 frees=8 live_bytes=0x1', 'allocs=8 frees=8 live_bytes=0\nleakcheck: allocs=8 frees=8 live_bytes=0']:
            text = '1048576 maximum resident set size\nleakcheck: ' + census
            with self.subTest(census=census), self.assertRaises(ValueError):
                observation(self.stdout, text, self.value, 3, 1000, True)


class TrialTests(unittest.TestCase):
    def test_order_alternates_and_sanitized_runs_once(self):
        self.assertEqual(list(trial_order(0, 0, 2)), [
            (1, 'fern'), (1, 'reference'), (2, 'reference'), (2, 'fern'), (1, 'sanitized-correctness')])
        self.assertEqual(next(trial_order(1, 0, 1)), (1, 'reference'))

    def test_nearest_rank_and_aggregate_throughput(self):
        result = timing_summary(list(range(20, 0, -1)), 100, 2)
        self.assertEqual((result['p50_batch_ns'], result['p95_batch_ns']), (10, 19))
        self.assertEqual(result['pixels_per_second'], 4000 * 1_000_000_000 / 210)
        self.assertEqual(result['p99_batch_ns'], 20)
        self.assertEqual(timing_summary(list(range(100, 0, -1)), 1, 1)['p99_batch_ns'], 99)
        self.assertEqual(timing_summary([0], 1, 1)['p99_batch_ns'], 0)
        result = timing_summary([2, 0], 3, 1)
        self.assertEqual(result['resolution_limited_trials'], 1)
        self.assertIsNone(result['pixels_per_second'])


if __name__ == '__main__':
    unittest.main()
