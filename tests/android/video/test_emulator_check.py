"""Check media fixture permissions before video test startup."""

import importlib.util
import hashlib
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("video_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


class ActivityCleanupTests(unittest.TestCase):
    def test_cleanup_preserves_launch_and_playback_failures(self):
        for fail_launch in (True, False):
            stops = 0

            def device(*args):
                nonlocal stops
                if args[:2] == ("shell", "getprop"):
                    return "34"
                if args[:3] == ("shell", "am", "force-stop"):
                    stops += 1
                    if stops == 2:
                        raise OSError("cleanup sentinel")
                if fail_launch and args[:3] == ("shell", "am", "start"):
                    raise subprocess.TimeoutExpired("am start", 45)
                if args[:2] == ("logcat", "-d"):
                    return "videotest: FAIL playback sentinel"
                return ""

            with self.subTest(fail_launch=fail_launch), tempfile.TemporaryDirectory() as directory, \
                    patch.object(check, "adb", side_effect=device):
                expected = subprocess.TimeoutExpired if fail_launch else AssertionError
                with self.assertRaises(expected):
                    check.main("video.apk", directory)
                self.assertEqual(stops, 2)
                if not fail_launch:
                    self.assertIn("playback sentinel", Path(directory, "logcat.txt").read_text())


class LatencyTests(unittest.TestCase):
    @staticmethod
    def row(low, inputs):
        return (f"W/fern: videotest: latency low_latency={low} inputs_before_output={inputs} "
                "held_all=false feature=true decoder=c2.android.avc.decoder\n")

    def test_one_row_for_each_configuration(self):
        rows = check.latency_metrics(self.row("false", 3) + self.row("true", 1))
        self.assertEqual([row["inputs_before_output"] for row in rows], [3, 1])
        self.assertEqual([row["low_latency"] for row in rows], [False, True])
        self.assertTrue(all(not row["held_all"] and row["feature"] and row["decoder"] == "c2.android.avc.decoder" for row in rows))

    def test_missing_duplicate_or_empty_rows_fail(self):
        for log in ("", self.row("false", 3), self.row("true", 1) + self.row("false", 3),
                    self.row("false", 3) + self.row("true", 1) + self.row("true", 1),
                    self.row("false", 0) + self.row("true", 1)):
            with self.subTest(log=log), self.assertRaises(AssertionError):
                check.latency_metrics(log)


class ContentPermissionTests(unittest.TestCase):
    def test_content_fixture_uses_the_platform_media_permission(self):
        for sdk in (29, 32, 33, 35):
            def device(*args, **kwargs):
                if args == ("shell", "getprop", "ro.build.version.sdk"):
                    return str(sdk)
                if args[:3] == ("shell", "am", "start"):
                    raise RuntimeError("launch sentinel")
                return ""

            with self.subTest(sdk=sdk), tempfile.TemporaryDirectory() as directory, \
                    patch.object(check, "adb", side_effect=device) as calls:
                with self.assertRaisesRegex(RuntimeError, "launch sentinel"):
                    check.main("video.apk", directory, "content://media/external/video/media/42")
                permission = "READ_MEDIA_VIDEO" if sdk >= 33 else "READ_EXTERNAL_STORAGE"
                grant = ("shell", "pm", "grant", check.PACKAGE, "android.permission." + permission)
                calls.assert_any_call(*grant)
                commands = [call.args for call in calls.call_args_list]
                start = next(command for command in commands if command[:3] == ("shell", "am", "start"))
                self.assertLess(commands.index(grant), commands.index(start))
                self.assertNotIn("--grant-read-uri-permission", start)

    def test_permission_failure_prevents_content_launch(self):
        def device(*args, **kwargs):
            if args == ("shell", "getprop", "ro.build.version.sdk"):
                return "34\n"
            if args[:3] == ("shell", "pm", "grant"):
                raise subprocess.CalledProcessError(1, "permission grant")
            return ""

        with tempfile.TemporaryDirectory() as directory, patch.object(check, "adb", side_effect=device) as calls:
            with self.assertRaises(subprocess.CalledProcessError):
                check.main("video.apk", directory, "content://media/external/video/media/42")
            self.assertFalse(any(call.args[:3] == ("shell", "am", "start") for call in calls.call_args_list))

    def test_private_video_round_needs_no_media_permission(self):
        def device(*args, **kwargs):
            if args == ("shell", "getprop", "ro.build.version.sdk"):
                return "34\n"
            if args[:3] == ("shell", "am", "start"):
                raise RuntimeError("launch sentinel")
            return ""

        with tempfile.TemporaryDirectory() as directory, patch.object(check, "adb", side_effect=device) as calls:
            with self.assertRaisesRegex(RuntimeError, "launch sentinel"):
                check.main("video.apk", directory)
            self.assertFalse(any(call.args[:3] == ("shell", "pm", "grant") for call in calls.call_args_list))


class NativeAvDiagnosticsTests(unittest.TestCase):
    def log(self, first="unavailable", second="frames=0 monotonic_ns=0"):
        return ("W/fern: videotest: native AAC frames=19200 rate=48000 channels=2\n"
                "W/fern: videotest: native AV cursor peak_samples=2048\n"
                "W/fern: videotest: native AV submitted_frames=19200 origin_us=0\n"
                f"W/fern: videotest: native AV timestamp {first}\n"
                "W/fern: videotest: native AV cursor peak_samples=2048\n"
                "W/fern: videotest: native AV submitted_frames=14400 origin_us=100000\n"
                f"W/fern: videotest: native AV timestamp {second}\n")

    def test_available_and_unavailable_anchors_remain_distinct(self):
        for first, second in [('unavailable', 'frames=0 monotonic_ns=0'),
                              ('frames=19200 monotonic_ns=9223372036854775807', 'unavailable'),
                              ('unavailable', 'unavailable')]:
            with self.subTest(first=first, second=second):
                result = check.native_av_metrics(self.log(first, second))
                self.assertEqual(result['frames'], 19200)
                self.assertEqual(result['timestamps'][0] is None, first == 'unavailable')
                self.assertEqual(result['timestamps'][1] is None, second == 'unavailable')

    def test_invalid_timestamp_diagnostics_fail(self):
        for value in ['frames=-1 monotonic_ns=0', 'frames=0 monotonic_ns=-1',
                      'frames=0 monotonic_ns=9223372036854775808', 'frames=no monotonic_ns=1', '']:
            with self.subTest(value=value), self.assertRaises(AssertionError):
                check.native_av_metrics(self.log(second=value))

    def test_audio_counts_and_seek_origins_must_match(self):
        for before, after in [('channels=2', 'channels=1'), ('rate=48000', 'rate=44100'),
                              ('frames=19200 rate', 'frames=19456 rate'),
                              ('submitted_frames=14400', 'submitted_frames=14399'),
                              ('origin_us=100000', 'origin_us=0')]:
            with self.subTest(before=before), self.assertRaises(AssertionError):
                check.native_av_metrics(self.log().replace(before, after))

    def test_cursor_path_and_bounded_blocks_are_required(self):
        line = "W/fern: videotest: native AV cursor peak_samples=2048\n"
        valid = self.log()
        self.assertEqual(check.native_av_metrics(valid)['cursor_peak_samples'], [2048, 2048])
        for changed in [valid.replace(line, ''), valid.replace(line, '', 1), valid + line,
                        *[valid.replace('peak_samples=2048', 'peak_samples=' + value)
                          for value in ['0', '2049', '-1', 'x', '2048 trailing']]]:
            with self.subTest(log=changed), self.assertRaises(AssertionError):
                check.native_av_metrics(changed)

    def test_private_av_launch_needs_no_storage_grant(self):
        def device(*args, **kwargs):
            if args == ("shell", "getprop", "ro.build.version.sdk"):
                return "34\n"
            if args[:3] == ("shell", "am", "start"):
                raise RuntimeError("launch sentinel")
            return ""

        with tempfile.TemporaryDirectory() as directory, patch.object(check, "adb", side_effect=device) as calls:
            with self.assertRaisesRegex(RuntimeError, "launch sentinel"):
                check.main("video.apk", directory, av_path="/data/user/0/dev.fern.videotest/files/native-av.mp4")
            self.assertFalse(any(call.args[:3] == ("shell", "pm", "grant") for call in calls.call_args_list))
            start = next(call.args for call in calls.call_args_list if call.args[:3] == ("shell", "am", "start"))
            self.assertEqual(start[-3:], ('--es', 'av_path', '/data/user/0/dev.fern.videotest/files/native-av.mp4'))


class AudioCodecDiagnosticsTests(unittest.TestCase):
    @staticmethod
    def log(implementation="Software", second="frames=20480 packets=20 lag=0 peak=6 rms_milli=367"):
        return ("W/fern: videotest: audio codec name=c2.android.aac.decoder "
                f"implementation={implementation} attempts=0\n"
                "W/fern: videotest: audio codec format rate=48000 channels=2 encoding=2\n"
                "W/fern: videotest: audio codec pass=1 frames=20480 packets=20 lag=0 peak=1 rms_milli=412\n"
                f"W/fern: videotest: audio codec pass=2 {second}\n")

    def test_both_passes_match_the_native_decode(self):
        metrics = check.audio_codec_metrics(self.log())
        self.assertEqual(metrics["decoder"], "c2.android.aac.decoder")
        self.assertEqual([row["frames"] for row in metrics["passes"]], [20480, 20480])
        self.assertEqual([row["peak"] for row in metrics["passes"]], [1, 6])
        self.assertEqual([row["rms_milli"] for row in metrics["passes"]], [412, 367])

    def test_the_rms_limit_is_inclusive_and_the_peak_has_no_limit(self):
        for second in ["frames=20480 packets=20 lag=0 peak=6 rms_milli=4618",
                       "frames=20480 packets=20 lag=0 peak=200 rms_milli=367"]:
            with self.subTest(second=second):
                check.audio_codec_metrics(self.log(second=second))

    def test_any_implementation_class_is_recorded(self):
        for implementation in ("Software", "Hardware", "Unknown"):
            with self.subTest(implementation=implementation):
                self.assertEqual(check.audio_codec_metrics(self.log(implementation))["implementation"], implementation)

    def test_missing_or_duplicate_lines_fail(self):
        valid = self.log()
        lines = valid.splitlines(keepends=True)
        for changed in [*(valid.replace(line, "") for line in lines), valid + lines[0], valid + lines[1], valid + lines[3],
                        valid.replace("implementation=Software", "implementation=Fast")]:
            with self.subTest(log=changed), self.assertRaises(AssertionError):
                check.audio_codec_metrics(changed)

    def test_wrong_format_or_count_fails(self):
        for before, after in [("rate=48000", "rate=44100"), ("channels=2", "channels=1"), ("encoding=2", "encoding=4"),
                              ("pass=2 frames=20480", "pass=2 frames=19456"),
                              ("frames=20480 packets=20 lag=0 peak=1", "frames=20480 packets=19 lag=0 peak=1"),
                              ("frames=20480 packets=20 lag=0 peak=1", "frames=18432 packets=18 lag=0 peak=1")]:
            with self.subTest(before=before, after=after), self.assertRaises(AssertionError):
                check.audio_codec_metrics(self.log().replace(before, after))

    def test_pcm_mismatch_or_misalignment_fails(self):
        for second in ["frames=20480 packets=20 lag=0 peak=6 rms_milli=4619",
                       "frames=20480 packets=20 lag=1 peak=0 rms_milli=0",
                       "frames=20480 packets=20 lag=-1024 peak=0 rms_milli=0",
                       "frames=20480 packets=20 lag=0 peak=-1 rms_milli=0"]:
            with self.subTest(second=second), self.assertRaises(AssertionError):
                check.audio_codec_metrics(self.log(second=second))


class NativeContentDiagnosticsTests(unittest.TestCase):
    data = b'native content bytes\x00\xff'

    def line(self, count=None, digest=None):
        if count is None:
            count = len(self.data)
        if digest is None:
            digest = hashlib.sha256(self.data).hexdigest()
        return f'W/fern: videotest: native content bytes={count} sha256={digest}\n'

    def test_native_bytes_match_the_independent_content_read(self):
        value = check.native_content_metrics(self.line(), self.data)
        self.assertEqual(value, {'bytes': len(self.data), 'sha256': hashlib.sha256(self.data).hexdigest()})

    def test_missing_duplicate_or_malformed_diagnostics_fail(self):
        for log in ['', self.line() * 2, self.line(count=-1), self.line(digest='0' * 63),
                    self.line(digest='Z' * 64), self.line().replace('sha256=', 'sha256=0')]:
            with self.subTest(log=log), self.assertRaises(AssertionError):
                check.native_content_metrics(log, self.data)

    def test_wrong_byte_count_or_digest_fails(self):
        for log in [self.line(count=len(self.data) + 1), self.line(digest='0' * 64)]:
            with self.subTest(log=log), self.assertRaises(AssertionError):
                check.native_content_metrics(log, self.data)

    def test_independent_reference_must_fit_the_fixture_limit(self):
        for expected in [b'', b'x' * 2097153]:
            with self.subTest(length=len(expected)), self.assertRaises(AssertionError):
                check.native_content_metrics(self.line(), expected)

    def test_content_audio_requires_both_cursor_and_byte_evidence(self):
        audio = NativeAvDiagnosticsTests().log()
        source = 'W/fern: videotest: native AV source=content\n'
        log = audio + source + self.line()
        metrics = check.native_content_av_metrics(log, self.data)
        self.assertEqual(metrics['audio']['cursor_peak_samples'], [2048, 2048])
        self.assertEqual(metrics['content']['bytes'], len(self.data))
        for changed in [audio + self.line(), log + source, log.replace('source=content', 'source=file'),
                        source + self.line(), audio + source, log.replace('peak_samples=2048', 'peak_samples=2049')]:
            with self.subTest(log=changed), self.assertRaises(AssertionError):
                check.native_content_av_metrics(changed, self.data)

    def test_native_content_launch_uses_the_same_permission(self):
        def device(*args, **kwargs):
            if args == ('shell', 'getprop', 'ro.build.version.sdk'):
                return '34\n'
            if args[:3] == ('shell', 'am', 'start'):
                raise RuntimeError('launch sentinel')
            return ''

        uri = 'content://media/external/video/media/42'
        with tempfile.TemporaryDirectory() as directory, patch.object(check, 'adb', side_effect=device) as calls:
            with self.assertRaisesRegex(RuntimeError, 'launch sentinel'):
                check.main('video.apk', directory, av_uri=uri)
            commands = [call.args for call in calls.call_args_list]
            grant = ('shell', 'pm', 'grant', check.PACKAGE, 'android.permission.READ_MEDIA_VIDEO')
            start = next(command for command in commands if command[:3] == ('shell', 'am', 'start'))
            self.assertLess(commands.index(grant), commands.index(start))
            self.assertEqual(start[-5:], ('--es', 'av_uri', uri, '-d', uri))

    def test_fixture_sources_are_exclusive(self):
        with patch.object(check, 'adb') as calls, self.assertRaises(AssertionError):
            check.main('video.apk', 'unused', av_uri='content://media/42', av_path='/private.mp4')
        calls.assert_not_called()


if __name__ == "__main__":
    unittest.main()
