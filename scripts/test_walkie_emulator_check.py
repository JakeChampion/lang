import contextlib
import importlib.util
import io
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock


spec = importlib.util.spec_from_file_location(
    "walkie_emulator_check",
    Path(__file__).resolve().parents[1] / "examples/android/walkie/emulator_check.py",
)
walkie = importlib.util.module_from_spec(spec)
spec.loader.exec_module(walkie)


class AdbTextTest(unittest.TestCase):
    def test_malformed_device_text_preserves_logs_and_command_status(self):
        with tempfile.TemporaryDirectory() as directory, mock.patch.dict(os.environ, PATH=directory):
            adb = Path(directory, "adb")
            adb.write_text("#!/bin/sh\nprintf 'Walkie\\377ready'\nprintf 'error\\376detail' >&2\nexit \"$1\"\n")
            adb.chmod(0o700)
            self.assertEqual(walkie.adb("0"), "Walkie\ufffdready")
            self.assertEqual(walkie.adb("7", check=False, include_stderr=True), "Walkie\ufffdreadyerror\ufffddetail")
            with self.assertRaises(subprocess.CalledProcessError) as failure:
                walkie.adb("7")
            self.assertEqual(failure.exception.returncode, 7)
            self.assertEqual(failure.exception.stderr, "error\ufffddetail")


class PhaseLogTest(unittest.TestCase):
    def test_restart_phases_save_each_log_before_clearing_it(self):
        phases = iter(["call", "reconnect", "server-entry"])
        with tempfile.TemporaryDirectory() as directory, contextlib.ExitStack() as mocks:
            def adb(*args, **kwargs):
                if args == ("logcat", "-c"):
                    phase = next(phases)
                    self.assertEqual(Path(directory, f"logcat-{phase}.txt").read_text(), phase)
                return ""

            mocks.enter_context(mock.patch.object(walkie, "adb", side_effect=adb))
            mocks.enter_context(mock.patch.object(walkie, "logcat", side_effect=[
                "call", "identity check", "reconnect", "server-entry", "final startup"
            ]))
            mocks.enter_context(mock.patch.object(walkie, "start_both", return_value=("1", "2")))
            mocks.enter_context(mock.patch.object(walkie, "known_phones", return_value=1))
            for name in ("wait_for", "to_front"):
                mocks.enter_context(mock.patch.object(walkie, name))
            mocks.enter_context(mock.patch.object(walkie.time, "sleep"))
            walkie.meet_again(directory)
            walkie.type_server(720, 1280, directory)
            walkie.save(directory)
            self.assertEqual(list(phases), [])
            self.assertEqual(Path(directory, "logcat.txt").read_text(), "final startup")

    def test_failed_capture_keeps_device_log(self):
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie, "logcat", side_effect=walkie.Failure("capture failed")
        ), mock.patch.object(walkie, "adb") as adb:
            with self.assertRaises(walkie.Failure):
                walkie.archive_log(directory, "call")
            adb.assert_not_called()


class FreezerTest(unittest.TestCase):
    def test_waits_for_the_live_state_without_a_reboot(self):
        states = iter(["use_freezer=true\n", "  use_freezer=false\n"])
        commands = []

        def adb(*args, **kwargs):
            commands.append(args)
            if args[:2] == ("shell", "dumpsys"):
                return next(states)
            return ""

        with mock.patch.object(walkie, "adb", side_effect=adb), mock.patch.object(
            walkie.time, "sleep"
        ) as sleep:
            walkie.disable_freezer()

        self.assertEqual(commands[0], ("shell", "settings", "put", "global", "cached_apps_freezer", "disabled"))
        self.assertEqual(commands[1:], [("shell", "dumpsys", "activity", "settings")] * 2)
        sleep.assert_called_once_with(0.5)

    def test_a_written_setting_does_not_replace_the_effective_state(self):
        with mock.patch.object(walkie, "adb", return_value="use_freezer=true\n"), mock.patch.object(
            walkie.time, "monotonic", side_effect=[0, 0, walkie.WAIT_SECONDS + 1]
        ), mock.patch.object(walkie.time, "sleep"):
            with self.assertRaisesRegex(walkie.Failure, "did not disable"):
                walkie.disable_freezer()


class FreezerCleanupTest(unittest.TestCase):
    def test_restores_the_previous_setting_even_if_disabling_fails(self):
        setting = ("global", "cached_apps_freezer")
        for original, restore in [
            ("null", ("delete", *setting)),
            ("enabled", ("put", *setting, "enabled")),
            ("disabled", None),
        ]:
            for failure in (None, walkie.Failure("freezer stayed active")):
                with self.subTest(original=original, failure=failure), mock.patch.object(
                    walkie, "adb", return_value=original + "\n"
                ) as adb, mock.patch.object(walkie, "disable_freezer", side_effect=failure):
                    if failure is None:
                        # Stop at install, after the setting has been applied.
                        adb.side_effect = [original + "\n", walkie.Failure("install failed"), ""]
                    with self.assertRaises(walkie.Failure), contextlib.ExitStack() as cleanup:
                        walkie.run("first.apk", "second.apk", ".", cleanup)
                    adb.assert_any_call("shell", "settings", "get", *setting)
                    settings_writes = [c.args[2:] for c in adb.call_args_list
                                       if c.args[:2] == ("shell", "settings") and c.args[2] != "get"]
                    self.assertEqual(settings_writes, [restore] if restore else [])


class WakeLockTest(unittest.TestCase):
    def test_each_copy_must_hold_an_enabled_partial_lock(self):
        row = "  PARTIAL_WAKE_LOCK              'fern:walkie' ACQ=-4s (uid=10180 pid=123)"
        other = row.replace("pid=123", "pid=456")
        dump = "\n".join(["Wake Locks: size=5", row, row, other.replace("ACQ=", "DISABLED ACQ="),
                          other.replace("PARTIAL_WAKE_LOCK", "SCREEN_DIM_WAKE_LOCK"),
                          other.replace("fern:walkie", "fern:walkie-other"), "", "History:", other])
        self.assertEqual(walkie.walkie_wake_lock_owners(dump), {"123"})
        self.assertEqual(walkie.walkie_wake_lock_owners("Wake Locks: size=2\n" + row + "\n" + other),
                         {"123", "456"})


class AdbTest(unittest.TestCase):
    def test_screen_size_uses_the_active_dimensions(self):
        for output, expected in [
            ("Physical size: 1080x1920", (1080, 1920)),
            ("Override size: 640x960\nPhysical size: 1080x1920\nextra info", (640, 960)),
        ]:
            with self.subTest(output=output), mock.patch.object(walkie, "adb", return_value=output):
                self.assertEqual(walkie.screen_size(), expected)

    def test_unusable_screen_size_is_a_device_check_failure(self):
        for output in ["", "display unavailable", "Physical size: 0x1920",
                       "Physical size: 1080x1920\nOverride size: unknown"]:
            with self.subTest(output=output), mock.patch.object(walkie, "adb", return_value=output):
                with self.assertRaises(walkie.Failure):
                    walkie.screen_size()

    def test_refocus_uses_a_launcher_intent_that_reuses_the_top_activity(self):
        with mock.patch.object(walkie, "adb") as adb, mock.patch.object(walkie.time, "sleep"):
            walkie.to_front(walkie.FIRST)
        command = adb.call_args.args
        self.assertIn("--activity-single-top", command)
        self.assertEqual(command[command.index("-a") + 1], "android.intent.action.MAIN")
        self.assertEqual(command[command.index("-c") + 1], "android.intent.category.LAUNCHER")
        self.assertEqual(command[-1], walkie.FIRST + walkie.ACTIVITY)

    def test_an_unresponsive_command_has_a_deadline(self):
        def stalled(command, **kwargs):
            self.assertEqual(command, ["adb", "shell", "pidof", walkie.FIRST])
            self.assertEqual(kwargs["timeout"], walkie.WAIT_SECONDS)
            raise subprocess.TimeoutExpired(command, kwargs["timeout"])

        with mock.patch.object(walkie.subprocess, "run", side_effect=stalled):
            with self.assertRaises(subprocess.TimeoutExpired):
                walkie.pid(walkie.FIRST)

    def test_a_screenshot_requires_a_png(self):
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, stdout=b"")
        ) as run:
            with self.assertRaisesRegex(walkie.Failure, "PNG"):
                walkie.screenshot(str(Path(directory, "screen.png")))
            self.assertTrue(run.call_args.kwargs["check"])
            self.assertEqual(run.call_args.kwargs["timeout"], walkie.WAIT_SECONDS)

    def test_screenshot_timeout_is_a_failure(self):
        timeout = subprocess.TimeoutExpired(["adb", "exec-out", "screencap", "-p"], walkie.WAIT_SECONDS)
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie.subprocess, "run", side_effect=timeout
        ):
            with self.assertRaises(subprocess.TimeoutExpired):
                walkie.screenshot(str(Path(directory, "screen.png")))


class NodeTest(unittest.TestCase):
    def line(self, socket="73"):
        return f"W/fern    ( 1918): walkie: node 123, port 47120, socket {socket}, speaker rate 16000\n"

    def test_a_single_node_is_accepted(self):
        walkie.check_node(self.line(), "1918")

    def test_only_the_fern_header_identifies_the_node(self):
        real = self.line()
        other_pid = real.replace("( 1918)", "( 19180)") + "I/fern(22): forwarded " + real
        other_tag = real.replace("W/fern", "F/DEBUG")
        self.assertEqual(walkie.lines_of(other_pid + other_tag + real, "1918"), [real.rstrip()])
        with self.assertRaisesRegex(walkie.Failure, "expected one Walkie node"):
            walkie.check_node(other_pid + other_tag, "1918")

    def test_a_second_node_in_the_same_process_is_rejected(self):
        with self.assertRaisesRegex(walkie.Failure, "expected one Walkie node"):
            walkie.check_node(self.line() + self.line("-1"), "1918")

    def test_a_negative_socket_is_a_startup_failure(self):
        with self.assertRaisesRegex(walkie.Failure, "UDP socket"):
            walkie.check_node(self.line("-1"), "1918")


class DiagnosticTest(unittest.TestCase):
    def test_nonzero_force_stop_fails_the_check_and_attempts_both_packages(self):
        with tempfile.TemporaryDirectory() as directory, mock.patch.dict(os.environ, PATH=directory), \
             mock.patch.object(walkie, "run"), mock.patch.object(walkie, "save", return_value=""), \
             contextlib.redirect_stdout(io.StringIO()):
            adb = Path(directory, "adb")
            adb.write_text('#!/bin/sh\nprintf "%s\\n" "$4" >> "$0.calls"\nexit 7\n')
            adb.chmod(0o700)
            with self.assertRaises(SystemExit) as result:
                walkie.main("first.apk", "second.apk", directory)
            self.assertEqual(result.exception.code, 1)
            self.assertEqual(Path(directory, "adb.calls").read_text().splitlines(), [walkie.FIRST, walkie.SECOND])
            failure = Path(directory, "failure.txt").read_text()
            self.assertIn(walkie.FIRST, failure)
            self.assertIn("exit status 7", failure)

    def test_an_unreachable_device_keeps_the_first_failure_and_diagnostics(self):
        timeout = subprocess.TimeoutExpired(["adb", "logcat"], walkie.WAIT_SECONDS)
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie, "run", side_effect=walkie.Failure("the peer was lost")
        ), mock.patch.object(walkie, "logcat", side_effect=timeout), mock.patch.object(
            walkie, "adb", side_effect=timeout
        ), contextlib.redirect_stdout(io.StringIO()) as output:
            with self.assertRaises(SystemExit) as result:
                walkie.main("first.apk", "second.apk", directory)
            self.assertEqual(result.exception.code, 1)
            self.assertIn("FAIL the peer was lost", output.getvalue())
            self.assertEqual(Path(directory, "failure.txt").read_text(), "the peer was lost\n")
            self.assertIn("timed out", Path(directory, "logcat.txt").read_text())

    def test_host_launch_errors_preserve_the_first_failure_and_attempt_both_stops(self):
        for stage in ("run", "logcat", "force-stop"):
            with self.subTest(stage=stage), tempfile.TemporaryDirectory() as directory:
                run_error = FileNotFoundError("missing install executable") if stage == "run" else None
                log_error = PermissionError("logcat launch denied") if stage != "force-stop" else None

                def adb(*args, **kwargs):
                    if args == ("shell", "am", "force-stop", walkie.FIRST):
                        raise OSError("first force-stop failed")
                    return ""

                with mock.patch.object(walkie, "run", side_effect=run_error), mock.patch.object(
                    walkie, "logcat", side_effect=log_error, return_value=""
                ), mock.patch.object(walkie, "adb", side_effect=adb) as commands, contextlib.redirect_stdout(io.StringIO()):
                    with self.assertRaises(SystemExit) as result:
                        walkie.main("first.apk", "second.apk", directory)
                self.assertEqual(result.exception.code, 1)
                self.assertEqual([call.args for call in commands.call_args_list[-2:]], [
                    ("shell", "am", "force-stop", walkie.FIRST), ("shell", "am", "force-stop", walkie.SECOND)
                ])
                expected = str(run_error or log_error or "first force-stop failed")
                self.assertEqual(Path(directory, "failure.txt").read_text(), expected + "\n")
                if log_error:
                    self.assertIn(str(log_error), Path(directory, "logcat.txt").read_text())
                    self.assertIn("/proc/net/udp", Path(directory, "diagnostics.txt").read_text())

    def test_a_timeout_during_the_run_fails_after_cleanup(self):
        timeout = subprocess.TimeoutExpired(["adb", "install"], walkie.WAIT_SECONDS)
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie, "run", side_effect=timeout
        ), mock.patch.object(walkie, "logcat", return_value="walkie: diagnostic\n"), mock.patch.object(
            walkie, "adb", return_value=""
        ) as adb, contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit) as result:
                walkie.main("first.apk", "second.apk", directory)
            self.assertEqual(result.exception.code, 1)
            cleanup = [call for call in adb.call_args_list if call.args[:3] == ("shell", "am", "force-stop")]
            self.assertEqual(len(cleanup), 2)
            self.assertIn("timed out", Path(directory, "failure.txt").read_text())

    def test_failure_saves_stacks_and_network_state_before_stopping_apps(self):
        commands = []

        def adb(*args, **kwargs):
            commands.append((args, kwargs))
            return "1234" if args[:2] == ("shell", "pidof") else "device state"

        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie, "run", side_effect=walkie.Failure("keys not ready")
        ), mock.patch.object(walkie, "logcat", return_value="fern log"), mock.patch.object(
            walkie, "adb", side_effect=adb
        ), contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit) as result:
                walkie.main("first.apk", "second.apk", directory)
            self.assertEqual(result.exception.code, 1)
            text = Path(directory, "diagnostics.txt").read_text()
            self.assertIn("debuggerd -b 1234", text)
            self.assertIn("/proc/net/udp", text)
            self.assertEqual(Path(directory, "failure.txt").read_text(), "keys not ready\n")
        self.assertTrue(all(args[:3] == ("shell", "am", "force-stop") for args, _ in commands[-2:]))
        for _, kwargs in commands[:-2]:
            self.assertGreater(kwargs["timeout"], 0)
            self.assertLessEqual(kwargs["timeout"], walkie.WAIT_SECONDS)

    def test_timeout_preserves_partial_streams_without_using_a_partial_pid(self):
        def adb(*args, **kwargs):
            if args[:2] == ("shell", "pidof"):
                raise subprocess.TimeoutExpired(args, 1, output=b"123", stderr=b"offline\xff")
            return ""

        with tempfile.TemporaryDirectory() as directory, mock.patch.object(walkie, "adb", side_effect=adb) as calls:
            walkie.diagnostics(directory)
            report = Path(directory, "diagnostics.txt").read_text()
            self.assertIn("123", report)
            self.assertIn("offline\ufffd", report)
            self.assertIn("timed out", report)
            self.assertFalse(any(call.args[:2] == ("shell", "debuggerd") for call in calls.call_args_list))

    def test_diagnostic_commands_share_one_deadline(self):
        times = iter([0])
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            walkie.time, "monotonic", side_effect=lambda: next(times, walkie.WAIT_SECONDS + 1)
        ), mock.patch.object(walkie, "adb") as adb:
            walkie.diagnostics(directory)
            adb.assert_not_called()
            self.assertIn("deadline reached", Path(directory, "diagnostics.txt").read_text())


class ForegroundTalkTest(unittest.TestCase):
    def replay(self, sender, hearing):
        before = ("I/fern(101): walkie: node 1, port 47120, socket 3, speaker rate 48000\n"
                  "I/fern(101): walkie: state TRANSMITTING\n"
                  "I/fern(202): walkie: hearing the peer\n"
                  "I/fern(101): walkie: state CONNECTED_LISTENING\n")
        current = before
        if sender:
            current += "I/fern(101): walkie: state TRANSMITTING\n"
        later = current
        if hearing:
            later += "I/fern(202): walkie: hearing the peer\n"
        final = later + "I/fern(101): walkie: state CONNECTED_LISTENING\n"

        logs = iter((before, current, later, final))
        ticks = iter(range(60))
        with mock.patch.object(walkie, "logcat", side_effect=lambda: next(logs, final)), mock.patch.object(
            walkie, "adb"
        ), mock.patch.object(walkie, "to_front"), mock.patch.object(
            walkie.time, "monotonic", side_effect=lambda: next(ticks)
        ), mock.patch.object(walkie.time, "sleep"):
            walkie.talk(walkie.FIRST, "101", "202", 480, 800)

    def test_fresh_sender_and_delayed_listener(self):
        self.replay(True, True)

    def test_stale_sender_or_listener_is_rejected(self):
        for sender, hearing in [(False, True), (True, False)]:
            with self.subTest(sender=sender, hearing=hearing), self.assertRaises(walkie.Failure):
                self.replay(sender, hearing)


class NotificationTalkTest(unittest.TestCase):
    def replay(self, talker, same_flush, hears=True, stop_event=True, stop_state=True):
        listener = "202" if talker == "101" else "101"

        def line(pid, text):
            return f"I/fern( {pid}): walkie: {text}\n"

        stale = (line(listener, "hearing the peer") + line(listener, "talk from the notification true")
                 + line(talker, "talk from the notification false") + line(talker, "state CONNECTED_LISTENING"))
        event = line(listener, "hearing the peer") if hears else ""
        current = stale
        stopped = False

        def tap(label, out):
            nonlocal current, stopped
            if label == "Talk":
                current += line(talker, "talk from the notification true")
                if same_flush:
                    current += event
            else:
                stopped = True
                if stop_event:
                    current += line(talker, "talk from the notification false")
                if stop_state:
                    current += line(talker, "state CONNECTED_LISTENING")

        def wait(label, predicate, timeout):
            nonlocal current
            if "other copy hears" in label and not same_flush:
                current += event
            if not predicate(current):
                raise walkie.Failure(label)
            return current

        with mock.patch.object(walkie, "logcat", side_effect=lambda: current), mock.patch.object(
            walkie, "tap_notice_button", side_effect=tap
        ), mock.patch.object(walkie, "wait_for", side_effect=wait):
            walkie.talk_from_notice("101", "202", ".")
        self.assertTrue(stopped)

    def test_reopens_shade_if_the_previous_action_closed_it(self):
        screens = iter([
            '<node package="dev.fern.walkie" text="" />',
            '<node package="com.android.systemui" text="Stop talking" bounds="[2,4][10,12]" />',
        ])

        def adb(*args):
            if args[:2] == ("shell", "cat"):
                return next(screens)
            return ""

        with mock.patch.object(walkie, "adb", side_effect=adb) as device, mock.patch.object(walkie.time, "sleep"):
            walkie.tap_notice_button("Stop talking", ".")
        expand = mock.call("shell", "cmd", "statusbar", "expand-notifications")
        self.assertEqual(device.call_args_list.count(expand), 2)
        device.assert_any_call("shell", "input", "tap", "6", "8")

    def test_listener_audio_before_or_after_the_talk_log_read(self):
        for talker in ["101", "202"]:
            for same_flush in [False, True]:
                with self.subTest(talker=talker, same_flush=same_flush):
                    self.replay(talker, same_flush)

    def test_stop_requires_both_the_toggle_and_listening_state_after_the_tap(self):
        for event, state in [(False, False), (False, True), (True, False)]:
            with self.subTest(event=event, state=state), self.assertRaisesRegex(walkie.Failure, "stops talking"):
                self.replay("101", True, stop_event=event, stop_state=state)

    def test_stale_listener_audio_does_not_pass(self):
        for talker in ["101", "202"]:
            with self.subTest(talker=talker), self.assertRaisesRegex(walkie.Failure, "other copy hears"):
                self.replay(talker, True, hears=False)


if __name__ == "__main__":
    unittest.main()
