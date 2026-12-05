import importlib.util
from pathlib import Path
import struct
import unittest

spec = importlib.util.spec_from_file_location('mp2_vectors', Path(__file__).with_name('gen-mp2-vectors.py'))
vectors = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vectors)


class IndexedFrames(unittest.TestCase):
    def test_frame_boundaries_and_invalid_second_header(self):
        frame = bytes.fromhex('ff fd a0 00') + bytes(622)
        self.assertEqual([row[:2] for row in vectors.frame_offsets(frame * 2)], [(0, 626), (626, 626)])
        for header in ('ff 1d a0 00', 'ff fd ac 00', 'ff fd f0 00', 'ff fd 00 00', 'ff fd a0 02'):
            with self.subTest(header=header), self.assertRaisesRegex(ValueError, 'byte 626'):
                vectors.frame_offsets(frame + bytes.fromhex(header) + frame[4:])


class ReferencePCM(unittest.TestCase):
    def test_nonfinite_sample_after_matching_prefix(self):
        valid = struct.pack('<ff', 0.0, 0.5)
        self.assertEqual(vectors.compare_pcm('fixture', valid, valid), 0.0)
        for value in (float('nan'), float('inf'), float('-inf')):
            invalid = struct.pack('<ff', 0.0, value)
            for pair in ((invalid, valid), (valid, invalid)):
                with self.subTest(value=value), self.assertRaisesRegex(ValueError, 'nonfinite'):
                    vectors.compare_pcm('fixture', *pair)
