import importlib.util
from pathlib import Path
import unittest
from unittest import mock
import zlib


spec = importlib.util.spec_from_file_location("files_emulator_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


def tree(*rows):
    body = "".join(f'<node package="{package}" text="{text}" content-desc="{desc}" bounds="{bounds}" />'
                   for package, text, desc, bounds in rows)
    return f"<hierarchy><node package='android' bounds='[0,0][1080,2400]'>{body}</node></hierarchy>"


def pixels(width, height, row):
    """A screen whose pixel at x, y has the colour row(x, y)."""
    out = bytearray()
    for y in range(height):
        for x in range(width):
            out += bytes(row(x, y)) + b"\xff"
    return bytes(out)


class VideoTests(unittest.TestCase):
    def test_pattern_rows(self):
        bars = [(255, 255, 255), (255, 255, 0), (0, 255, 255), (0, 255, 0), (255, 0, 255), (255, 0, 0), (0, 0, 255), (0, 0, 0)]
        plain = (250, 248, 255)
        px = pixels(160, 400, lambda x, y: bars[x * 8 // 160] if 100 <= y < 220 else plain)
        self.assertEqual(check.video_rows(160, 400, px), (100, 220))
        self.assertEqual(check.video_fault(160, 400, px), "")
        busy = pixels(160, 400, lambda x, y: bars[x * 8 // 160] if 100 <= y < 220 or 300 <= y < 310 else plain)
        self.assertEqual(check.video_rows(160, 400, busy), (100, 220))
        self.assertIn("no row", check.video_fault(160, 400, pixels(160, 400, lambda x, y: plain)))
        thin = pixels(160, 400, lambda x, y: bars[x * 8 // 160] if 100 <= y < 120 else plain)
        self.assertIn("not 4:3", check.video_fault(160, 400, thin))

    def test_film_time(self):
        xml = tree(("dev.fern.files", "1:05 / 3:20", "", "[16,72][282,89]"))
        self.assertEqual(check.film_time(xml), 65)
        self.assertIsNone(check.film_time(tree(("dev.fern.files", "Opening…", "", "[16,72][282,89]"))))

    def test_film_fills(self):
        full = tree(("dev.fern.files", "", f"Video {check.FILM}, full screen", "[0,0][1080,2400]"))
        self.assertTrue(check.film_fills(full))
        self.assertFalse(check.film_fills(tree(("dev.fern.files", "", f"Video {check.FILM}", "[0,100][1080,900]"))))


class Film:
    """The Video page: the controls hide 3 seconds after a touch, a dump
    takes `slow` seconds, and the video has 20 seconds."""

    def __init__(self, slow, at):
        self.slow, self.now, self.at, self.seen = slow, 0.0, at, 0.0
        self.playing, self.bare = True, False

    def wait(self, seconds):
        self.now += seconds
        if self.playing:
            self.at += seconds
            self.bare = self.bare or self.now - self.seen >= 3
        if self.at >= 20:
            self.at, self.playing, self.bare = 0, False, False

    def dump(self, out, step):
        self.wait(self.slow)
        if self.bare:
            return tree(("dev.fern.files", "", f"Video {check.FILM}, full screen", "[0,0][1080,2400]"))
        return tree(("dev.fern.files", f"0:{int(self.at):02d} / 0:20", "", "[0,2000][1080,2100]"),
                    ("dev.fern.files", "Pause" if self.playing else "Play", "", "[400,2200][600,2300]"))

    def press(self, point):
        self.seen = self.now
        if self.bare:
            self.bare = False
        elif point == (500, 2250):
            self.playing = not self.playing
        else:
            self.bare = True
        self.wait(0.5)


class PauseTests(unittest.TestCase):
    def test_the_controls_hide_before_the_tap(self):
        for slow in (0.5, 2.0, 3.5, 6.0):
            for at in (2.0, 19.0):
                film = Film(slow, at)
                with mock.patch.multiple(check, dump=film.dump, press=film.press), mock.patch.object(check.time, "monotonic", lambda: film.now):
                    self.assertTrue(check.pause_film("out"), (slow, at))
                self.assertFalse(film.playing)
                self.assertGreater(film.at, 0)


class NodeTests(unittest.TestCase):
    def test_text_and_description(self):
        xml = tree(("dev.fern.files", "Open", "", "[100,200][300,400]"),
                   ("dev.fern.files", "", "Phone storage", "[0,500][1080,700]"))
        self.assertEqual(check.point_of(xml, "Open"), (200, 300))
        self.assertEqual(check.point_of(xml, "Phone storage"), (540, 600))

    def test_wrapped_preview(self):
        xml = tree(("dev.fern.files", "The WebDAV folder of the emulator check has ", "", "[16,72][282,89]"),
                   ("dev.fern.files", "this line.", "", "[16,89][65,106]"))
        self.assertTrue(check.preview_shows(xml, check.DAV_TEXT))
        self.assertFalse(check.preview_shows(xml, check.SMB_TEXT))
        self.assertFalse(check.preview_shows(xml, "this line. The WebDAV folder"))

    def test_other_apps_and_empty_bounds_do_not_match(self):
        xml = tree(("com.android.launcher3", "Open", "", "[100,200][300,400]"),
                   ("dev.fern.files", "Delete", "", "[0,0][0,0]"),
                   ("dev.fern.files", "Copy", "", ""))
        for label in ("Open", "Delete", "Copy", "Paste here"):
            with self.subTest(label=label):
                self.assertIsNone(check.point_of(xml, label))

    def test_installer_buttons(self):
        ask = tree(("dev.fern.files", "Install", "", "[10,10][90,50]"),
                   ("com.google.android.packageinstaller", "Cancel", "", "[100,900][300,1000]"),
                   ("com.google.android.packageinstaller", "INSTALL", "", "[400,900][600,1000]"))
        self.assertEqual(check.installer_point(ask), (500, 950))
        update = tree(("com.android.packageinstaller", " Update ", "", "[0,0][200,100]"))
        self.assertEqual(check.installer_point(update), (100, 50))
        done = tree(("dev.fern.files", "Install", "", "[10,10][90,50]"),
                    ("com.android.packageinstaller", "Done", "", "[0,0][200,100]"),
                    ("com.android.packageinstaller", "Install", "", "[0,0][0,0]"))
        self.assertIsNone(check.installer_point(done))
        self.assertIsNone(check.installer_point("not a tree"))

    def test_only_the_whole_name_matches(self):
        xml = tree(("dev.fern.files", "Confirm delete", "", "[0,0][10,10]"))
        self.assertIsNone(check.point_of(xml, "Delete"))
        self.assertIsNone(check.point_of(xml, "delete"))

    def test_media_id(self):
        self.assertEqual(check.media_id("Row: 0 _id=57\n"), "57")
        self.assertIsNone(check.media_id("No result found.\n"))
        self.assertIsNone(check.media_id("Row: 0 _id=57\nRow: 1 _id=58\n"))

    def test_text_that_is_not_xml(self):
        self.assertEqual(check.nodes("ERROR: could not get idle state."), [])
        self.assertEqual(check.nodes(""), [])


def fields(*rows):
    body = "".join(f'<node package="dev.fern.files" text="{text}" content-desc="{desc}" clickable="{click}" bounds="{bounds}" />'
                   for text, desc, click, bounds in rows)
    return f"<hierarchy><node package='android' bounds='[0,0][1080,2400]'>{body}</node></hierarchy>"


class FieldTests(unittest.TestCase):
    def test_empty_field_has_its_hint(self):
        xml = fields(("", "Leave empty for a guest", "true", "[0,400][1080,560]"))
        self.assertEqual(check.field_point(xml, "Leave empty for a guest"), (540, 480))

    def test_field_with_text(self):
        xml = fields(("", "Leave empty for a guest, jo", "true", "[0,400][1080,560]"))
        self.assertEqual(check.field_point(xml, "Leave empty for a guest"), (540, 480))

    def test_a_label_with_the_same_words_is_not_the_field(self):
        for rows in [(("Password", "", "false", "[0,300][1080,360]"), ("", "Password", "true", "[0,400][1080,560]")),
                     (("", "Password", "true", "[0,400][1080,560]"), ("Password", "", "false", "[0,300][1080,360]"))]:
            with self.subTest(rows=rows):
                self.assertEqual(check.field_point(fields(*rows), "Password"), (540, 480))

    def test_no_field(self):
        xml = fields(("Passwords", "", "true", "[0,300][1080,360]"), ("Password", "", "false", "[0,300][1080,360]"))
        self.assertIsNone(check.field_point(xml, "Password"))

    def test_keyboard(self):
        self.assertTrue(check.keyboard_shown("  mShowRequested=true mInputShown=true mInFullscreenMode=false\n"))
        self.assertFalse(check.keyboard_shown("  mShowRequested=false mInputShown=false\n"))
        self.assertFalse(check.keyboard_shown(""))


class CrashTests(unittest.TestCase):
    def test_block_of_one_process(self):
        log = ("I/fern    ( 812): files: started\n"
               "E/AndroidRuntime( 8659): FATAL EXCEPTION: main\n"
               "E/AndroidRuntime( 8659): Process: dev.fern.files, PID: 8659\n"
               "E/AndroidRuntime( 8659): java.lang.NullPointerException\n"
               "E/AndroidRuntime(  901): other\n"
               "E/AndroidRuntime( 8659): at x\n")
        self.assertEqual(check.crash_blocks(log), ["E/AndroidRuntime( 8659): FATAL EXCEPTION: main\n"
                                                   "E/AndroidRuntime( 8659): Process: dev.fern.files, PID: 8659\n"
                                                   "E/AndroidRuntime( 8659): java.lang.NullPointerException"])

    def test_no_crash(self):
        self.assertEqual(check.crash_blocks("E/AndroidRuntime( 1): something\n"), [])


class WindowTests(unittest.TestCase):
    def test_focused_window(self):
        dump = ("  mCurrentFocus=Window{9f1c2d u0 com.android.permissioncontroller/com.android.permissioncontroller.permission.ui.GrantPermissionsActivity}\n"
                "  mFocusedApp=ActivityRecord{1 u0 dev.fern.files/dev.fern.files.Main t9}\n")
        self.assertEqual(check.focused_window(dump),
                         "com.android.permissioncontroller/com.android.permissioncontroller.permission.ui.GrantPermissionsActivity")

    def test_no_focus(self):
        self.assertEqual(check.focused_window("  mCurrentFocus=null\n"), "null")
        self.assertEqual(check.focused_window(""), "")


class DocumentTests(unittest.TestCase):
    def test_root_of_a_server(self):
        self.assertEqual(check.document_uri("0:", children=True),
                         "content://dev.fern.files.Documents/document/0%3A/children")

    def test_file_in_a_folder(self):
        self.assertEqual(check.document_uri("2:Films/a b.mkv"),
                         "content://dev.fern.files.Documents/document/2%3AFilms%2Fa%20b.mkv")


class TrashTests(unittest.TestCase):
    def test_entry_of_the_file(self):
        listing = ".\n..\n1795000000~L3N0b3JhZ2U~other.txt\n1795000001~L3N0b3JhZ2U~notes.txt\n"
        self.assertEqual(check.trash_entry(listing, "notes.txt"), "1795000001~L3N0b3JhZ2U~notes.txt")

    def test_a_name_with_the_separator(self):
        self.assertEqual(check.trash_entry("17~QQ~a~b.txt\n", "a~b.txt"), "17~QQ~a~b.txt")

    def test_no_entry(self):
        for listing in ["", "notes.txt\n", "x~QQ~notes.txt\n", "17~QQ~notes.txt.bak\n", "ls: /sdcard/.FernTrash: No such file or directory\n"]:
            with self.subTest(listing=listing):
                self.assertIsNone(check.trash_entry(listing, "notes.txt"))


class SwipeTests(unittest.TestCase):
    def test_above_the_bars(self):
        self.assertEqual(check.swipe_up(tree()), ((540, 1320), (540, 360)))

    def test_no_screen(self):
        for xml in ("", "ERROR: could not get idle state.", "<hierarchy />",
                    "<hierarchy><node bounds='[0,0][0,0]' /></hierarchy>"):
            with self.subTest(xml=xml):
                self.assertIsNone(check.swipe_up(xml))


class PdfTests(unittest.TestCase):
    def test_rc4(self):
        # The vectors of the first description of the cipher.
        self.assertEqual(check.rc4(b"Key", b"Plaintext").hex(), "bbf316e8d940af0ad3")
        self.assertEqual(check.rc4(b"Wiki", b"pedia").hex(), "1021bf0420")

    def test_locked_pdf(self):
        data = check.pdf(2, "open-sesame-1")
        self.assertIn(b"/Encrypt 5 0 R /ID [<", data)
        self.assertIn(b"5 0 obj\n<< /Filter /Standard /V 1 /R 2 /O <", data)
        self.assertNotIn(b"/Encrypt", check.pdf(2))


class ServerTests(unittest.TestCase):
    def test_served(self):
        self.assertEqual(check.served("/tmp/a:b/files-ftp:44421"), ("/tmp/a:b/files-ftp", "/tmp/a:b/files-ftp/share", "44421"))

    def test_shows_unbroken(self):
        xml = ("<hierarchy><node package='dev.fern.files' content-desc='SHA256:abc' bounds='[0,0][10,10]' />"
               "<node package='dev.fern.files' content-desc='def ' bounds='[0,10][10,20]' /></hierarchy>")
        self.assertTrue(check.shows_unbroken(xml, "SHA256:abcdef"))
        self.assertFalse(check.shows_unbroken(xml, "SHA256:abcdeg"))


class FileTests(unittest.TestCase):
    def test_digest(self):
        self.assertEqual(check.digest("abc123  /storage/emulated/0/Pictures/dot.png\n"), "abc123")
        self.assertEqual(check.digest(""), "")

    def test_png(self):
        data = check.png(3, 2, (215, 25, 33))
        self.assertEqual(data[:8], b"\x89PNG\r\n\x1a\n")
        self.assertEqual(data[16:24], b"\x00\x00\x00\x03\x00\x00\x00\x02")
        at = data.index(b"IDAT")
        size = int.from_bytes(data[at - 4:at], "big")
        self.assertEqual(zlib.decompress(data[at + 4:at + 4 + size]), (b"\x00" + bytes((215, 25, 33)) * 3) * 2)


if __name__ == "__main__":
    unittest.main()
