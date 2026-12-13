"""Check that timestamp diagnostics preserve their availability distinction."""
import hashlib
import importlib.util
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('audio_emulator', Path(__file__).with_name('emulator_check.py'))
audio = importlib.util.module_from_spec(spec)
spec.loader.exec_module(audio)


PATTERNS = ((audio.TIMESTAMP, 'timestamp'), (audio.MUSIC_TIMESTAMP, 'music timestamp'),
            (audio.BUFFERED_TIMESTAMP, 'buffered timestamp'))


class AdbOutput(unittest.TestCase):
    def test_invalid_bytes_preserve_output_and_exit_status(self):
        with tempfile.TemporaryDirectory() as tmp:
            executable = Path(tmp) / "adb"
            executable.write_text("#!/bin/sh\nprintf 'first\\n\\377last\\n'\nprintf 'warn\\376' >&2\nexit \"$1\"\n")
            executable.chmod(0o700)
            with patch.dict(os.environ, {"PATH": tmp}):
                self.assertEqual(audio.adb("0"), "first\n\ufffdlast\n")
                with self.assertRaises(subprocess.CalledProcessError) as failed:
                    audio.adb("7")
                self.assertEqual(failed.exception.returncode, 7)
                self.assertEqual(failed.exception.stdout, "first\n\ufffdlast\n")
                self.assertEqual(failed.exception.stderr, "warn\ufffd")


class RunIdentity(unittest.TestCase):
    def test_failed_property_replaces_previous_run_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"current build")
            report = directory / "run.json"
            for failure, detail in [
                (subprocess.CalledProcessError(1, "adb", stderr="offline"), {"exit_code": 1, "stderr": "offline"}),
                (subprocess.TimeoutExpired("adb", 40, stderr=b"late\xff"), {"timeout_seconds": 40, "stderr": "late\ufffd"}),
                (FileNotFoundError("adb missing"), {"error": "adb missing"}),
            ]:
                with self.subTest(failure=type(failure).__name__):
                    report.write_text('{"abi":"stale","playback":"previous"}')
                    previous = ["logcat.txt", "logcat-partial.txt", "device-before.json", "device-after.json"]
                    for name in previous:
                        (directory / name).write_text("previous run")
                    with patch.object(audio, "adb", side_effect=["new model\n", failure]) as adb:
                        with self.assertRaises(type(failure)):
                            audio.main(apk, directory)
                    self.assertEqual(adb.call_count, 2)
                    for name in previous:
                        self.assertFalse((directory / name).exists(), name)
                    self.assertEqual(json.loads(report.read_text()), {
                        "apk_sha256": hashlib.sha256(apk.read_bytes()).hexdigest(), "model": "new model",
                        "device_property_error": {"property": "ro.build.fingerprint", **detail},
                    })

    def test_setup_failure_identifies_command_and_preserves_device_identity(self):
        props = ["Pixel", "vendor/build", "16", "36", "arm64-v8a"]
        failures = [
            ("install", subprocess.CalledProcessError(1, "adb", "Failure [INSTALL_FAILED]", "install refused"),
             {"exit_code": 1, "stdout": "Failure [INSTALL_FAILED]", "stderr": "install refused"}),
            ("grant", subprocess.TimeoutExpired("adb", 40, output=b"partial", stderr=b"late\xff"),
             {"timeout_seconds": 40, "stdout": "partial", "stderr": "late\ufffd"}),
            ("clear_logcat", FileNotFoundError("adb missing"), {"error": "adb missing"}),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"audio test apk")
            report = directory / "run.json"
            for index, (stage, failure, details) in enumerate(failures):
                with self.subTest(stage=stage), patch.object(audio, "adb", side_effect=props + [""] * index + [failure]) as adb:
                    with self.assertRaises(type(failure)):
                        audio.main(apk, directory)
                    self.assertEqual(adb.call_count, len(props) + index + 1)
                    self.assertEqual(json.loads(report.read_text()), {
                        "apk_sha256": hashlib.sha256(apk.read_bytes()).hexdigest(),
                        "model": "Pixel", "fingerprint": "vendor/build", "android_release": "16",
                        "sdk": "36", "abi": "arm64-v8a", "setup_error": {"stage": stage, **details},
                    })
            with patch.object(audio, "adb", return_value="ok"), patch.object(audio, "LINES", (re.compile("ok"),)):
                audio.main(apk, directory)
            self.assertNotIn("setup_error", json.loads(report.read_text()))


class DeviceState(unittest.TestCase):
    def test_failed_service_launch_preserves_peer_snapshot(self):
        for failing in ("battery", "thermalservice"):
            def interrupted(*args, timeout):
                if args[-1] == failing:
                    raise FileNotFoundError("adb unavailable")
                return "available"

            with self.subTest(service=failing), tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", interrupted):
                audio.capture_device_state(Path(tmp), "before")
                snapshot = json.loads((Path(tmp) / "device-before.json").read_text())
                peer = "thermalservice" if failing == "battery" else "battery"
                self.assertEqual(snapshot[peer]["stdout"], "available")
                self.assertIsNone(snapshot[failing]["exit_code"])
                self.assertEqual(snapshot[failing]["error"], "adb unavailable")
                self.assertLessEqual(snapshot[failing]["host_start_ns"], snapshot[failing]["host_end_ns"])

    def test_timed_out_service_retains_partial_data_and_next_service(self):
        def fake_adb(*args, timeout):
            self.assertEqual(timeout, 10)
            if args[-1] == "battery":
                raise subprocess.TimeoutExpired(args, timeout, output=b"partial charge", stderr=b"interrupted")
            return "thermal reading"

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", fake_adb):
            directory = Path(tmp)
            audio.capture_device_state(directory, "after")
            snapshot = json.loads((directory / "device-after.json").read_text())
            self.assertIsNone(snapshot["battery"]["exit_code"])
            self.assertEqual(snapshot["battery"]["timeout_seconds"], 10)
            self.assertEqual(snapshot["battery"]["stdout"], "partial charge")
            self.assertEqual(snapshot["battery"]["stderr"], "interrupted")
            self.assertEqual(snapshot["thermalservice"]["stdout"], "thermal reading")

    def test_snapshots_bracket_playback_and_keep_unavailable_service(self):
        events = []

        def fake_adb(*args, **kwargs):
            if args[:2] == ("shell", "dumpsys"):
                service = args[2]
                events.append(service)
                if service == "thermalservice":
                    raise subprocess.CalledProcessError(1, args, "", "service unavailable")
                return f"charge counter: {events.count('battery')}\n"
            if args[:3] == ("shell", "am", "start"):
                events.append("start")
            if args[:2] == ("logcat", "-d"):
                events.append("log")
                return "\n".join(("audiotest: ok", "audiotest: playback underruns 0",
                                  "audiotest: music timestamp unavailable", "audiotest: music device id 7",
                                  "audiotest: music after flush device id unavailable",
                                  "audiotest: music stream format channels 2 sample_format 1",
                                  "audiotest: capture rate 48000, read 0 samples",
                                  "audiotest: capture stream format unavailable",
                                  "audiotest: buffered stream format channels 1 sample_format 2"))
            return ""

        with tempfile.TemporaryDirectory() as directory, patch.object(audio, "adb", fake_adb), \
                patch.object(audio, "LINES", (re.compile("audiotest: ok"),)):
            out = Path(directory)
            apk = out / "audio.apk"
            apk.write_bytes(b"apk")
            audio.main(apk, out)
            report = json.loads((out / "run.json").read_text())
            self.assertEqual(report["stream_configurations"], {
                "capture": {"rate_hz": 48000, "format": None},
                "buffered": {"format": {"channels": 1, "sample_format": 2}},
                "music": {"device_id": 7, "device_id_after_flush": None,
                          "format": {"channels": 2, "sample_format": 1}},
            })
            self.assertEqual(report["playback"],
                             {"playback": {"underruns": 0}, "music": {"timestamp": None}})
            self.assertEqual(events, ["battery", "thermalservice", "start", "log", "battery", "thermalservice"])
            for number, phase in enumerate(("before", "after"), start=1):
                snapshot = json.loads((out / f"device-{phase}.json").read_text())
                self.assertEqual(snapshot["battery"]["stdout"], f"charge counter: {number}\n")
                self.assertEqual(snapshot["battery"]["exit_code"], 0)
                self.assertEqual(snapshot["thermalservice"]["exit_code"], 1)
                self.assertEqual(snapshot["thermalservice"]["stderr"], "service unavailable")
                self.assertLessEqual(snapshot["battery"]["host_end_ns"], snapshot["thermalservice"]["host_start_ns"])


class PlaybackCleanup(unittest.TestCase):
    def test_logcat_launch_error_preserves_last_log_and_retry_clears_error(self):
        results = iter(["partial playback", OSError("could not launch adb"), "complete"])
        calls = []

        def interrupted(*args, **kwargs):
            calls.append(args)
            if args[:2] == ("logcat", "-d"):
                value = next(results)
                if isinstance(value, OSError):
                    raise value
                return value
            return ""

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", interrupted), \
                patch.object(audio, "LINES", (re.compile("complete"),)), patch.object(audio.time, "sleep"):
            out = Path(tmp)
            apk = out / "audio.apk"
            apk.write_bytes(b"apk")
            with self.assertRaisesRegex(OSError, "could not launch adb"):
                audio.main(apk, out)
            report = json.loads((out / "run.json").read_text())
            self.assertEqual(report["logcat_error"], {"exit_code": None, "error": "could not launch adb"})
            self.assertEqual((out / "logcat.txt").read_text(), "partial playback")
            self.assertTrue((out / "device-after.json").exists())
            self.assertEqual(calls[-1], ("shell", "am", "force-stop", audio.PACKAGE))
            audio.main(apk, out)
            self.assertNotIn("logcat_error", json.loads((out / "run.json").read_text()))

    def test_force_stop_failure_preserves_playback_error_and_allows_retry(self):
        poll_error = FileNotFoundError("adb logcat unavailable")
        stop_error = subprocess.CalledProcessError(1, "adb", "", "stop failed")

        def fake_adb(*args, **kwargs):
            if args[:2] == ("logcat", "-d") and poll_error is not None:
                raise poll_error
            if args[:3] == ("shell", "am", "force-stop") and stop_error is not None:
                raise stop_error
            return "ok"

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", side_effect=fake_adb), \
             patch.object(audio, "LINES", (re.compile("ok"),)):
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"audio")
            report = directory / "run.json"
            with self.assertRaises(FileNotFoundError) as failure:
                audio.main(apk, directory)
            self.assertIs(failure.exception, poll_error)
            record = json.loads(report.read_text())
            self.assertEqual(record["logcat_error"]["error"], str(poll_error))
            self.assertEqual(record["cleanup_error"], {"stage": "force_stop", "exit_code": 1,
                                                      "stdout": "", "stderr": "stop failed"})
            poll_error = None
            with self.assertRaises(subprocess.CalledProcessError) as failure:
                audio.main(apk, directory)
            self.assertIs(failure.exception, stop_error)
            self.assertNotIn("logcat_error", json.loads(report.read_text()))
            stop_error = None
            audio.main(apk, directory)
            self.assertNotIn("cleanup_error", json.loads(report.read_text()))

    def test_activity_start_failure_is_recorded_before_cleanup_and_retry(self):
        failure = subprocess.TimeoutExpired("adb", 40, output=b"Starting: Intent", stderr=b"late\xff")
        commands = []

        def fake_adb(*args, **kwargs):
            commands.append(args)
            if args[:3] == ("shell", "am", "start") and failure:
                raise failure
            return "complete"

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", fake_adb), \
                patch.object(audio, "LINES", (re.compile("complete"),)):
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"apk")
            with self.assertRaises(subprocess.TimeoutExpired):
                audio.main(apk, directory)
            report = json.loads((directory / "run.json").read_text())
            self.assertEqual(report["setup_error"], {"stage": "start", "timeout_seconds": 40,
                                                    "stdout": "Starting: Intent", "stderr": "late\ufffd"})
            self.assertFalse(any(args[:2] == ("logcat", "-d") for args in commands))
            self.assertTrue((directory / "device-after.json").is_file())
            self.assertEqual(commands[-1], ("shell", "am", "force-stop", audio.PACKAGE))
            failure = None
            audio.main(apk, directory)
            self.assertNotIn("setup_error", json.loads((directory / "run.json").read_text()))

    def test_crash_ends_polling_and_preserves_evidence(self):
        crash = "F/libc (123): Fatal signal 6"
        commands = []

        def fake_adb(*args, **kwargs):
            commands.append(args)
            return crash if args[:2] == ("logcat", "-d") else ""

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", fake_adb), \
                patch.object(audio.time, "sleep", side_effect=AssertionError("polled after crash")), \
                patch("builtins.print") as output:
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"apk")
            with self.assertRaises(SystemExit) as failure:
                audio.main(apk, directory)
            self.assertEqual(failure.exception.code, 1)
            output.assert_any_call("FAIL logcat: " + crash, flush=True)
            self.assertEqual((directory / "logcat.txt").read_text(), crash)
            self.assertTrue((directory / "device-after.json").is_file())
            self.assertEqual(commands[-1], ("shell", "am", "force-stop", audio.PACKAGE))

    def test_logcat_uses_remaining_playback_time_and_still_stops_activity(self):
        commands = []
        def fake_adb(*args, **kwargs):
            commands.append(args)
            if args[:2] == ("logcat", "-d"):
                self.assertEqual(kwargs["timeout"], 12)
                raise subprocess.TimeoutExpired(args, kwargs["timeout"], output=b"audiotest: playback underruns 2\npartial \xe2",
                                                stderr=b"adb stalled \xe2")
            return ""

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", fake_adb), \
                patch.object(audio.time, "monotonic", side_effect=[100, 128]):
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"apk")
            with self.assertRaises(subprocess.TimeoutExpired):
                audio.main(apk, directory)
            report = json.loads((directory / "run.json").read_text())
            self.assertEqual(report["logcat_error"], {"exit_code": None, "timeout_seconds": 12, "stderr": "adb stalled \ufffd"})
            self.assertEqual((directory / report["partial_logcat"]).read_bytes(),
                             b"audiotest: playback underruns 2\npartial \xe2")
            self.assertEqual((directory / "logcat.txt").read_text(), "")
            self.assertEqual(report["playback"], {})
            self.assertTrue((directory / "device-after.json").is_file())
            self.assertEqual(commands[-1], ("shell", "am", "force-stop", audio.PACKAGE))

    def test_interrupted_logcat_preserves_evidence_and_allows_retry(self):
        logs = iter(["first audio reading", subprocess.CalledProcessError(1, "adb", "unfinished reading", "device offline"), "complete"])
        lifecycle = []

        def fake_adb(*args, **kwargs):
            if args[:2] == ("shell", "am"):
                lifecycle.append(args[2])
            if args[:2] == ("logcat", "-d"):
                reading = next(logs)
                if isinstance(reading, Exception):
                    raise reading
                return reading
            return ""

        with tempfile.TemporaryDirectory() as tmp, patch.object(audio, "adb", fake_adb), \
                patch.object(audio.time, "sleep"), patch.object(audio, "LINES", (re.compile("complete"),)):
            directory = Path(tmp)
            apk = directory / "audio.apk"
            apk.write_bytes(b"apk")
            with self.assertRaises(subprocess.CalledProcessError):
                audio.main(apk, directory)
            report = json.loads((directory / "run.json").read_text())
            self.assertEqual(report["logcat_error"], {"exit_code": 1, "stderr": "device offline"})
            self.assertEqual((directory / report["partial_logcat"]).read_text(), "unfinished reading")
            self.assertEqual((directory / "logcat.txt").read_text(), "first audio reading")
            self.assertTrue((directory / "device-after.json").is_file())
            self.assertEqual(lifecycle, ["start", "force-stop"])

            audio.main(apk, directory)
            report = json.loads((directory / "run.json").read_text())
            self.assertNotIn("logcat_error", report)
            self.assertNotIn("partial_logcat", report)
            self.assertFalse((directory / "logcat-partial.txt").exists())
            self.assertEqual((directory / "logcat.txt").read_text(), "complete")
            self.assertEqual(lifecycle, ["start", "force-stop", "start", "force-stop"])


class TimestampDiagnostics(unittest.TestCase):
    def test_partial_playback_readings(self):
        log = "\n".join("W/fern (123): audiotest: " + diagnostic for diagnostic in (
            "timestamp frames 0 monotonic_ns 0", "playback pending frames 4294967296",
            "music timestamp frames 19 monotonic_ns 1125899906842624", "music underruns 3",
            "music pending frames unavailable", "buffered timestamp unavailable",
            "buffered underruns 0", "playback underruns 11 stale"))
        self.assertEqual(audio.stream_readings(log, audio.READINGS), {
            "playback": {"timestamp": {"frames": 0, "monotonic_ns": 0}, "pending_frames": 4294967296},
            "music": {"timestamp": {"frames": 19, "monotonic_ns": 1125899906842624},
                      "underruns": 3, "pending_frames": None},
            "buffered": {"timestamp": None, "underruns": 0},
        })

    def test_underrun_diagnostics(self):
        for kind, pattern in [('playback', audio.PLAYBACK_UNDERRUNS), ('music', audio.MUSIC_UNDERRUNS),
                              ('buffered', audio.BUFFERED_UNDERRUNS)]:
            for reading in ['0', '12', 'unavailable']:
                self.assertRegex('audiotest: ' + kind + ' underruns ' + reading, pattern)
            for reading in ['-1', '', '3 stale']:
                self.assertNotRegex('audiotest: ' + kind + ' underruns ' + reading, pattern)

    def test_pending_frames(self):
        for stream in ("music", "playback"):
            for value in ("0", "4294967296", "unavailable", "-1", "17 stale"):
                with self.subTest(stream=stream, value=value):
                    line = f"audiotest: {stream} pending frames {value}"
                    self.assertEqual(any(p.search(line) for p in audio.LINES),
                                     value in ("0", "4294967296", "unavailable"))

    def test_device_ids(self):
        for name in ("capture", "playback", "music", "music after flush", "buffered"):
            for value in ("42", "unavailable", "0", "-1", "42 stale"):
                with self.subTest(name=name, value=value):
                    line = f"audiotest: {name} device id {value}"
                    self.assertEqual(any(p.search(line) for p in audio.LINES), value in ("42", "unavailable"))

    def test_stream_format(self):
        for stream, channels in (("capture", 1), ("playback", 1), ("music", 2), ("buffered", 2)):
            prefix = f"audiotest: {stream} stream format "
            for text, valid in ((f"channels {channels} sample_format 1", True),
                                (f"channels {3-channels} sample_format 1", False),
                                (f"channels {channels} sample_format 2", False),
                                ("unavailable", False)):
                with self.subTest(stream=stream, text=text):
                    self.assertEqual(any(pattern.search(prefix + text) for pattern in audio.LINES), valid)

    def test_complete_playback(self):
        for full in (
            'audiotest: playback rate 48000, wrote 24000 samples',
            'audiotest: music rate 44100, channels 2, wrote 44100 samples, 0 odd, 4 after the flush',
        ):
            partial = full.replace('wrote 24000', 'wrote 23999').replace('wrote 44100', 'wrote 44098')
            self.assertTrue(any(pattern.search(full) for pattern in audio.LINES))
            self.assertFalse(any(pattern.search(partial) for pattern in audio.LINES))

    def test_complete_summary_lines(self):
        for message in (
            "sdk 36, record permission true",
            "capture rate 48000, read 24000 samples",
            "playback rate 48000, wrote 24000 samples",
            "music rate 44100, channels 2, wrote 44100 samples, 0 odd, 4 after the flush",
        ):
            line = "W/fern (123): audiotest: " + message
            for suffix, valid in (("", True), (" (incomplete)", False), ("0", False)):
                with self.subTest(message=message, suffix=suffix):
                    log = "starting\n" + line + suffix + "\nfinished\n"
                    self.assertEqual(any(p.search(log) for p in audio.LINES), valid)

    def test_buffered_playback(self):
        full = ('audiotest: buffered rate 48000, channels 2, wrote 44100 samples, 4 before the flush, played true, '
                'last 8000,0,8000,0, kept 0, 4 after the flush, played true, last 100,100,200,200')
        self.assertRegex(full, audio.BUFFERED)
        for old, new in (('wrote 44100', 'wrote 44098'), ('4 before the flush, played true', '4 before the flush, played false'),
                         ('last 8000,0,8000,0', 'last '), ('4 before', '2 before'), ('4 before', '0 before'),
                         ('kept 0', 'kept 2'), ('4 after', '0 after'),
                         ('flush, played true', 'flush, played false'),
                         ('100,100,200,200', '300,300,400,400'), ('200,200', '200,200,0')):
            with self.subTest(new=new):
                self.assertNotRegex(full.replace(old, new), audio.BUFFERED)

    def test_decoded_playback(self):
        full = 'audiotest: decoded rate 48000, channels 2, blocks 25, wrote 44100 samples, played true'
        self.assertRegex(full, audio.DECODED)
        for old, new in (('blocks 25', 'blocks 24'), ('wrote 44100', 'wrote 42336'), ('played true', 'played false'),
                         ('channels 2', 'channels 1'), ('played true', 'played true (late)')):
            with self.subTest(new=new):
                self.assertNotRegex(full.replace(old, new), audio.DECODED)

    def test_available(self):
        for pattern, name in PATTERNS:
            for values in ('0 monotonic_ns 0', '48000 monotonic_ns 123456789',
                           '1099511627776 monotonic_ns 1125899906842624'):
                with self.subTest(name=name, values=values):
                    line = 'W/fern (123): audiotest: ' + name + ' frames ' + values + '\n'
                    self.assertIsNotNone(pattern.search(line))

    def test_unavailable(self):
        for pattern, name in PATTERNS:
            self.assertIsNotNone(pattern.search('W/fern (123): audiotest: ' + name + ' unavailable\n'))

    def test_invalid_or_missing(self):
        for pattern, name in PATTERNS:
            for text in ('', 'frames -1 monotonic_ns 1', 'frames 1 monotonic_ns -1',
                         'frames 1', 'available', 'unavailable extra', 'frames 1 monotonic_ns 2 extra'):
                with self.subTest(name=name, text=text):
                    self.assertIsNone(pattern.search('audiotest: ' + name + ' ' + text + '\n'))


DECODED_LOG = "\n".join("W/fern (123): audiotest: " + line for line in (
    "buffered callbacks 52 largest frames 1102",
    "buffered callback gap ns 25120000",
    "decoded underruns 0",
    "decoded decode ns count 25 p50 40959 p95 73727 max 90112",
    "decoded allocations first 3 steady max 0",
    "decoded callbacks 48 largest frames 960",
    "decoded callback gap ns 21004133",
    "decoded rate 48000, channels 2, blocks 25, wrote 44100 samples, played true",
)) + "\n"


class DecodeMetrics(unittest.TestCase):
    def test_readings_keep_each_field(self):
        readings = audio.stream_readings(DECODED_LOG, audio.READINGS)
        self.assertEqual(readings["buffered"], {"callbacks": {"calls": 52, "largest_frames": 1102},
                                                 "callback_gap_ns": 25120000})
        self.assertEqual(readings["decoded"], {
            "underruns": 0,
            "decode_ns": {"count": 25, "p50": 40959, "p95": 73727, "max": 90112},
            "allocations": {"first": 3, "steady_max": 0},
            "callbacks": {"calls": 48, "largest_frames": 960},
            "callback_gap_ns": 21004133,
        })
        self.assertEqual(audio.stream_readings(DECODED_LOG, audio.CONFIGURATIONS)["decoded"], {"rate_hz": 48000})
        self.assertEqual(audio.metric_failures(readings), [])

    def test_unavailable_underruns(self):
        log = DECODED_LOG.replace("underruns 0", "underruns unavailable")
        decoded = audio.stream_readings(log, audio.READINGS)["decoded"]
        self.assertIsNone(decoded["underruns"])
        self.assertTrue(all(p.search(log) for p in audio.DECODED_READINGS.values()))

    def test_malformed_lines_are_missing(self):
        for old, new in (
            ("count 25 p50", "count -25 p50"), ("p95 73727", "p95 "), ("max 90112", "max 90112 ns"),
            ("first 3 steady", "first 3"), ("steady max 0", "steady max -1"),
            ("decoded callbacks 48", "decoded callbacks 0"), ("largest frames 960", "largest frames 0"),
            ("buffered callbacks 52", "buffered callbacks 0"), ("decoded underruns 0", "decoded underruns 0 stale"),
            ("gap ns 21004133", "gap ns -1"), ("gap ns 21004133", "gap ns unavailable"), ("gap ns 21004133", "gap ns"),
            ("gap ns 25120000", "gap ns 25120000 late"),
        ):
            with self.subTest(new=new):
                log = DECODED_LOG.replace(old, new)
                self.assertFalse(all(p.search(log) for p in audio.LINES if p.search(DECODED_LOG)))

    def test_decode_summary_must_be_well_formed(self):
        readings = audio.stream_readings(DECODED_LOG, audio.READINGS)
        for change, message in (
            ({"count": 24}, "decode time count 24, not 25"),
            ({"p50": 73728}, "decode time p50 73728, p95 73727 and max 90112 are not in order"),
            ({"max": 70000}, "decode time p50 40959, p95 73727 and max 70000 are not in order"),
        ):
            with self.subTest(change=change):
                broken = json.loads(json.dumps(readings))
                broken["decoded"]["decode_ns"].update(change)
                self.assertEqual(audio.metric_failures(broken), [message])
        self.assertEqual(audio.metric_failures({}), [])

    def test_allocations_and_timing_are_recorded_not_judged(self):
        readings = audio.stream_readings(DECODED_LOG.replace("steady max 0", "steady max 12")
                                         .replace("max 90112", "max 900000000000")
                                         .replace("gap ns 21004133", "gap ns 900000000000"), audio.READINGS)
        self.assertEqual(readings["decoded"]["allocations"]["steady_max"], 12)
        self.assertEqual(audio.metric_failures(readings), [])

    def test_run_json_records_metrics_and_fails_on_bad_summary(self):
        for summary, failed in (("count 25 p50 40959 p95 73727", False), ("count 24 p50 40959 p95 73727", True)):
            log = DECODED_LOG.replace("count 25 p50 40959 p95 73727", summary)
            with self.subTest(summary=summary), tempfile.TemporaryDirectory() as tmp:
                directory = Path(tmp)
                apk = directory / "audio.apk"
                apk.write_bytes(b"audio test apk")

                def fake_adb(*args, **kwargs):
                    return log if args[:2] == ("logcat", "-d") else "ok"

                lines = tuple(p for p in audio.LINES if p.search(DECODED_LOG))
                with patch.object(audio, "adb", fake_adb), patch.object(audio, "LINES", lines), \
                        patch("sys.stdout"):
                    if failed:
                        with self.assertRaises(SystemExit):
                            audio.main(apk, directory)
                    else:
                        audio.main(apk, directory)
                report = json.loads((directory / "run.json").read_text())
                self.assertEqual(report["playback"]["decoded"]["allocations"], {"first": 3, "steady_max": 0})
                self.assertEqual(report["playback"]["decoded"]["decode_ns"]["count"], 24 if failed else 25)
                self.assertEqual(report["stream_configurations"]["decoded"], {"rate_hz": 48000})


if __name__ == '__main__':
    unittest.main()
