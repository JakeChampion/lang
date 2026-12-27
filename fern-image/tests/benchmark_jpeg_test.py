"""Reject invalid JPEG benchmark evidence."""

import tempfile
import unittest
from pathlib import Path

from PIL import Image

from benchmark_jpeg import Bench, checked, corpus, intervals, largest_difference, psnr, rgb_image, summary, table


class RecordTests(unittest.TestCase):
    def test_intervals(self):
        self.assertEqual(intervals('3\n5\n4\n', 3), [3, 5, 4])
        for text, count in (('3\n5\n', 3), ('3\n0\n4\n', 3), ('3\n-1\n4\n', 3), ('x\n', 1)):
            with self.subTest(text=text), self.assertRaises(ValueError):
                intervals(text, count)

    def test_summary(self):
        self.assertEqual(summary([9, 1, 4]), dict(calls=3, min_ns=1, median_ns=4))

    def test_table_divides_by_the_turbo_row_of_the_same_input(self):
        def row(implementation, image, median):
            return dict(operation='encode', image=image, quality=75, implementation=implementation,
                        median_ns=median, bytes=7, psnr_db=30.0)
        text = table([row('std/jpeg', 'a', 3000000), row('libjpeg-turbo', 'a', 1000000),
                      row('std/jpeg', 'b', 3000000), row('libjpeg-turbo', 'b', 2000000)])
        self.assertIn('| encode | a | 75 | std/jpeg | 3.000 | 3.00 | 7 | 30.0 |', text)
        self.assertIn('| encode | b | 75 | std/jpeg | 3.000 | 1.50 | 7 | 30.0 |', text)


class PixelTests(unittest.TestCase):
    def test_alpha_is_removed_and_a_wrong_length_is_rejected(self):
        self.assertEqual(rgb_image(bytes([1, 2, 3, 255]), 1, 1).tobytes(), bytes([1, 2, 3]))
        for data in (b'', bytes(2), bytes(5), bytes(8)):
            with self.subTest(data=data), self.assertRaises(ValueError):
                rgb_image(data, 1, 1)

    def test_difference_and_psnr(self):
        a = Image.new('RGB', (2, 1), (10, 20, 30))
        b = Image.new('RGB', (2, 1), (10, 25, 30))
        self.assertEqual(largest_difference(a, b), 5)
        self.assertIsNone(psnr(a, a))
        # The mean of the squares is 25 / 3.
        self.assertAlmostEqual(psnr(a, b), 38.923, places=3)


class InputTests(unittest.TestCase):
    def test_wrong_bytes_are_rejected(self):
        with tempfile.NamedTemporaryFile() as file:
            with self.assertRaises(ValueError):
                checked(file.name, '0' * 64)
            with self.assertRaises(ValueError):
                corpus(file.name)

    def test_a_changed_output_is_rejected(self):
        bench = Bench(Path('.'), {}, 2, 1)
        outputs = iter([b'a', b'b'])
        bench.call = lambda *arguments: (next(outputs), [1])
        with self.assertRaises(ValueError):
            bench.compare('encode', ('x', 1, 1, b''), 75, None, [('l', 'l', 'encode', 1)], lambda *a: {})


if __name__ == '__main__':
    unittest.main()
