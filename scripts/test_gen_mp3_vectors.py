import runpy
import unittest
from pathlib import Path


frame_offsets = runpy.run_path(str(Path(__file__).with_name('gen-mp3-vectors.py')))['frame_offsets']


class FrameOffsetsTest(unittest.TestCase):
    frame = bytes.fromhex('fffb9000') + bytes(413)

    def test_consecutive_tags_and_footer(self):
        first = b'ID3\x03\x00\x00\x00\x00\x00\x02ab'
        header = b'ID3\x04\x00\x10\x00\x00\x01\x00'
        prefix = first + header + bytes(128) + b'3DI' + header[3:]
        self.assertEqual(frame_offsets(prefix + self.frame * 2),
                         [(len(prefix), 417, 44100, 2), (len(prefix) + 417, 417, 44100, 2)])

    def test_emphasis_in_second_frame(self):
        for emphasis in range(4):
            second = self.frame[:3] + bytes([emphasis]) + self.frame[4:]
            with self.subTest(emphasis=emphasis):
                if emphasis == 2:
                    with self.assertRaisesRegex(ValueError, "header at byte 417"):
                        frame_offsets(self.frame + second)
                else:
                    self.assertEqual(frame_offsets(self.frame + second)[1], (417, 417, 44100, 2))

    def test_invalid_footer(self):
        header = b'ID3\x04\x00\x10' + bytes(4)
        footer = b'3DI' + header[3:]
        for tail in [b'', footer[:-1], b'ID3' + footer[3:], footer[:-1] + b'\x01']:
            with self.subTest(tail=tail), self.assertRaisesRegex(ValueError, "ID3 footer"):
                frame_offsets(header + tail)

    def test_invalid_header_in_second_tag(self):
        first = b'ID3\x02\x00\x00' + bytes(4)
        for version, revision, flags in [(1, 0, 0), (4, 255, 0), (2, 0, 0x20),
                                         (3, 0, 0x10), (4, 0, 0x08)]:
            with self.subTest(version=version, revision=revision, flags=flags):
                with self.assertRaisesRegex(ValueError, "ID3 version or flags"):
                    frame_offsets(first + b'ID3' + bytes([version, revision, flags]) + bytes(4) + self.frame)


if __name__ == '__main__':
    unittest.main()
