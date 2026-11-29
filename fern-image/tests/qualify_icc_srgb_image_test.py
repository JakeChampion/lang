"""Reject byte, alpha, boundary, offline CMM, layout, protocol, reference, process, and heap faults."""
import copy
import unittest
import qualify_icc_srgb_image as c
from generate_icc_matrix_trc_eval import curve
from generate_icc_srgb_destination import MATRIX
from generate_icc_srgb_image import DEFAULTS, TABLE_BYTES, expected, layout
from generate_icc_srgb_transform import expected as scalar


def pixel(device):
    return scalar(MATRIX, [curve()]*3, list(device), 0)


def build(name, api, channels, data, width=0, height=0, padding=0, **options):
    stride = width * channels + padding
    case = dict(DEFAULTS, name=name, api=api, channels=channels, profile=-1, matrix=MATRIX, curves=[curve()]*3, width=width,
                height=height, stride=stride, declared_bytes=stride * height, data=bytes(data).hex(), control=False, lcms_applicable=False)
    case.update(options)
    case['expected'] = expected(case, pixel)
    case['payload_sha256'] = c.sha(c.packet(case))
    return case


class ImageProtocolTests(unittest.TestCase):
    def setUp(self):
        # Two RGBA pixels and one byte of padding in each of two rows.
        data = bytes([255, 255, 255, 7, 0, 0, 0, 9, 99, 128, 128, 128, 0, 255, 255, 255, 200, 98])
        self.case = build('image', 'image', 4, data, width=2, height=2, padding=1, lcms_applicable=True)
        self.case['lcms'] = bytes([255, 255, 255, 0, 0, 0, 188, 188, 188, 255, 255, 255]).hex()
        self.output = bytes([255, 255, 255, 7, 0, 0, 0, 9, 188, 188, 188, 0, 255, 255, 255, 200])
        self.error = build('cancelled', 'row', 3, bytes(6), cancel_at=2561)
        self.cases = [self.case, self.error]
        self.names = ['case-0.icc-worker', 'case-1.icc-worker']
        self.stdout = f'image {self.names[0]} ok 2560 5 2 2 8 16 18 {34 + TABLE_BYTES}\nimage {self.names[1]} error pixels Cancelled 2561\n'
        self.stderr = 'leakcheck: allocs=19 frees=19 live_bytes=0\n'

    def check(self, stdout=None, stderr=None, cases=None, names=None, outputs=None, code=0):
        return c.check_output(self.stdout if stdout is None else stdout, self.stderr if stderr is None else stderr,
                              self.cases if cases is None else cases, self.names if names is None else names,
                              {self.names[0]: self.output} if outputs is None else outputs, code)

    def changed(self, offset, byte):
        output = bytearray(self.output)
        output[offset] = byte
        return {self.names[0]: bytes(output)}

    def test_reference(self):
        e = self.case['expected']
        self.assertEqual(bytes.fromhex(e['output']), self.output)
        self.assertEqual([e[k] for k in c.GEOMETRY], [2560, 5, 2, 2, 8, 16, 18, 34 + TABLE_BYTES])
        self.assertEqual(self.error['expected'], dict(status='error', stage='pixels', error='Cancelled', polls=2561))

    def test_success_and_error(self):
        samples, census = self.check()
        self.assertEqual(samples[0]['observation']['lcms_differences_of_one'], 0)
        self.assertEqual(samples[0]['observation']['lcms_channels'], 12)
        self.assertEqual(samples[0]['observation']['boundary_differences'], [])
        self.assertEqual(census['live_bytes'], 0)

    def test_exact_bytes_and_alpha(self):
        for offset, byte in [(0, 254), (8, 187), (10, 189), (3, 8), (11, 1), (15, 255)]:
            with self.assertRaises(ValueError):
                self.check(outputs=self.changed(offset, byte))

    def test_storage_and_files(self):
        for outputs in [{}, {self.names[0]: self.output[:-1]}, {self.names[0]: self.output + b'\0'},
                        {self.names[0]: self.output, self.names[1]: b''}, {self.names[0]: self.output, 'other': b''}]:
            with self.assertRaises(ValueError):
                self.check(outputs=outputs)

    def test_boundary_allowance_is_recorded(self):
        case = copy.deepcopy(self.case)
        case['expected']['alternates'] = [[9, 187, 1e-12]]
        samples, _ = self.check(cases=[case, self.error], outputs=self.changed(9, 187))
        self.assertEqual(samples[0]['observation']['boundary_differences'], [dict(offset=9, byte=187, exact=188, gap=1e-12)])
        self.assertEqual(self.check(cases=[case, self.error])[0][0]['observation']['boundary_differences'], [])
        for offset, byte in [(9, 189), (8, 187)]:
            with self.assertRaises(ValueError):
                self.check(cases=[case, self.error], outputs=self.changed(offset, byte))
        for alternates in [[[9, 186, 1e-12]], [[9, 187, 1e-8]], [[11, 1, 0.0]], [[16, 1, 0.0]], [[9, 187, 0.0], [9, 189, 0.0]]]:
            case['expected']['alternates'] = alternates
            with self.assertRaises(ValueError):
                self.check(cases=[case, self.error])
        case['expected']['alternates'] = [[9, 187, 1e-12]]
        case['control'] = True
        with self.assertRaises(ValueError):
            self.check(cases=[case, self.error])

    def test_offline_cmm_within_one(self):
        cases = copy.deepcopy(self.cases)
        cases[0]['lcms'] = bytes([254, 255, 255, 1, 0, 0, 188, 188, 188, 255, 255, 255]).hex()
        self.assertEqual(self.check(cases=cases)[0][0]['observation']['lcms_differences_of_one'], 2)
        cases[0]['lcms'] = bytes([253, 255, 255, 0, 0, 0, 188, 188, 188, 255, 255, 255]).hex()
        with self.assertRaises(ValueError):
            self.check(cases=cases)

    def test_errors_layout_and_polls(self):
        for text in ['error pixels Limit 2561', 'error pixels Cancelled 2562', 'error tables Cancelled 2561', 'error pixels Unknown 2561']:
            with self.assertRaises(ValueError):
                self.check(stdout=self.stdout.replace('error pixels Cancelled 2561', text))
        for text in ['ok 2559 5 2 2 8 16 18', 'ok 2560 4 2 2 8 16 18', 'ok 2560 5 2 2 9 16 18', 'ok 2560 5 2 2 8 16 16']:
            with self.assertRaises(ValueError):
                self.check(stdout=self.stdout.replace('ok 2560 5 2 2 8 16 18', text))

    def test_reference_admission(self):
        self.assertEqual(layout(0, 1, 4, 4, 1, 4), 'Dimensions')
        self.assertEqual(layout(2**30, 1, 4, 4, 1, 4), 'Overflow')
        self.assertEqual(layout(2, 1, 7, 4, 2, 8), 'Stride')
        self.assertEqual(layout(2, 2**28, 8, 4, 2, 8), 'Overflow')
        self.assertEqual(layout(2, 1, 8, 4, 1, 8), 'Limit')
        self.assertEqual(layout(2, 1, 8, 4, 2, 7), 'Limit')
        self.assertEqual(layout(2, 1, 8, 4, 2, 8), 8)
        data = bytes.fromhex(self.case['data'])
        for options, stage, error, polls in [
                (dict(max_table_bytes=TABLE_BYTES - 1), 'tables', 'Limit', 0), (dict(cancel_at=2560), 'tables', 'Cancelled', 2560),
                (dict(declared_bytes=17), 'pixels', 'Image(Storage)', 2560), (dict(max_planned_bytes=33 + TABLE_BYTES), 'pixels', 'Limit', 2560),
                (dict(max_pixels=3), 'pixels', 'Image(Limit)', 2560), (dict(cancel_at=2565), 'pixels', 'Cancelled', 2565)]:
            self.assertEqual(build('admission', 'image', 4, data, width=2, height=2, padding=1, **options)['expected'],
                             dict(status='error', stage=stage, error=error, polls=polls))
        self.assertEqual(build('row', 'row', 3, bytes(7))['expected']['error'], 'Shape')
        self.assertEqual(build('row', 'row', 3, bytes(6), max_bytes=5)['expected']['error'], 'Limit')
        self.assertEqual(build('row', 'row', 3, bytes(195))['expected']['pixel_polls'], 5)

    def test_missing_extra_reordered_and_duplicate(self):
        lines = self.stdout.splitlines()
        for text in ['', lines[0] + '\n', self.stdout + 'extra\n', '\n'.join(reversed(lines)) + '\n']:
            with self.assertRaises(ValueError):
                self.check(stdout=text)
        for names in [self.names[::-1], self.names[:1], [self.names[0]]*2]:
            with self.assertRaises(ValueError):
                self.check(names=names)

    def test_heap_requirements(self):
        for text in ['', self.stderr*2, 'leakcheck: allocs=19 frees=18 live_bytes=0', 'leakcheck: allocs=19 frees=19 live_bytes=1', 'leakcheck: allocs=0 frees=0 live_bytes=0']:
            with self.assertRaises(ValueError):
                self.check(stderr=text)

    def test_process_and_sanitizer(self):
        for code in [1, 3, 137, -9]:
            with self.assertRaises(ValueError):
                self.check(code=code)
        with self.assertRaises(ValueError):
            self.check(stderr=self.stderr + 'fern-sanitizer: fault\n')

    def test_reference_identity_and_shape(self):
        ok = self.case['expected']
        for change in [dict(data='00'), dict(profile=16), dict(cancel_at=True), dict(api='tile'), dict(channels=2), dict(lcms_applicable=False),
                       dict(lcms='00'), dict(expected=dict(ok, output=ok['output'][2:])), dict(expected=dict(ok, stride=9)),
                       dict(expected=dict(ok, planned_bytes=ok['planned_bytes'] + 1)),
                       dict(expected=dict(status='error', stage='pixels', error='Numeric', polls=0)),
                       dict(expected=dict(status='error', stage='rows', error='Limit', polls=0))]:
            case = copy.deepcopy(self.case)
            case.update(change)
            with self.assertRaises(ValueError):
                self.check(cases=[case, self.error])


if __name__ == '__main__':
    unittest.main()
