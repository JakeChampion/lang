#!/usr/bin/env python3
"""Drives the Fern VPN APK on a running Android device or emulator.

Usage: emulator_check.py APK PEER ASK OUT_DIR

PEER is the program of peer.fern: a WireGuard server on this computer, which
the emulator reaches at 10.0.2.2. It answers each ping and each DNS question
by itself. ASK is the APK of examples/android/ask, an app that has the
permission for the network. The check installs the APK, which fern -apk wrote. The app
downloads a block list from this computer, and the switch turns the VPN on
with no server, with the consent from appops. A name of the list must have
no address, and a different name must have the answer of the network.

A connection with the number of the app of ASK must then work. The check
closes the network for this app. Its connection must fail, and one of the
shell must work. The connection of the app must work again after the switches
are on.

The check then shares the configuration of PEER with the app, which must ask
before it adds the tunnel. Pings must go through the tunnel, to an address
and to a name, and PEER must not see a question for a name of the list.
After the switch goes off, the interface must be gone. It fails on a crash
in logcat. OUT_DIR gets the frames, the trees of the screen, the output of
PEER and logcat.
"""

import http.server
from pathlib import Path
import re
import socket
import subprocess
import sys
import threading
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, finish, logcat, root, save_log, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.vpn"
ACTIVITY = PACKAGE + "/" + PACKAGE + ".Main"
ASK = "dev.fern.ask"
LIST = b"# a block list\n0.0.0.0 ads.test\n0.0.0.0 example.org\n"


def serve_list():
    """The block list on a port of this computer."""

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(200)
            self.send_header("Content-Length", str(len(LIST)))
            self.end_headers()
            self.wfile.write(LIST)

        def log_message(self, *args):
            pass

    httpd = http.server.ThreadingHTTPServer(("0.0.0.0", 0), Handler)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    return httpd.server_address[1]


def free_port():
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        s.bind(("0.0.0.0", 0))
        return s.getsockname()[1]


def node(out, step, name, timeout=20):
    """The node with the name `name`, or whose name starts with it when it
    ends with a space. None, with the names of the screen, when the time
    ends."""
    deadline = time.time() + timeout
    while True:
        found = buttons(dump(out, step))
        for said, x, y in found:
            if said == name or (name.endswith(" ") and said.startswith(name)):
                return said, x, y
        if time.time() > deadline:
            print(f"{step}: " + " | ".join(sorted({said for said, _, _ in found})), flush=True)
            return None
        time.sleep(1)


def tap(out, step, name):
    found = node(out, step, name)
    if not found:
        fail(f"{step}: the screen has no {name}")
        return False
    adb("shell", "input", "tap", str(found[1]), str(found[2]))
    time.sleep(1)
    return True


def scrolled(down):
    """Scrolls the list by less than one screen."""
    wide, high = map(int, re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
    low, top = high * 7 // 10, high * 3 // 10
    start, end = (low, top) if down else (top, low)
    adb("shell", "input", "swipe", str(wide // 2), str(start), str(wide // 2), str(end), "400")
    time.sleep(1)


def back():
    adb("shell", "input", "keyevent", "4")
    time.sleep(1)


def ping(where, count):
    """The number of answers, and the output of ping."""
    said = adb("shell", f"ping -c {count} -W 5 {where} 2>&1", check=False)
    got = re.search(r"(\d+) received", said)
    return int(got.group(1)) if got else 0, said.strip()


def interface(address):
    """Whether the phone has an interface with this address."""
    return address in adb("shell", "ip", "-o", "addr", check=False)


def add_tunnel(out, conf):
    adb("shell", "am", "start", "-W", "-n", ACTIVITY, "-a", "android.intent.action.SEND", "-t", "text/plain",
        "--es", "android.intent.extra.TEXT", "'" + conf + "'")
    tap(out, "offer", "Add this tunnel")
    screen(out, "tunnel")
    back()


def add_list(out, port):
    if not tap(out, "home", "Block lists, None") or not tap(out, "lists", "Link of a list"):
        return
    adb("shell", "input", "text", f"http://10.0.2.2:{port}/list")
    time.sleep(1)
    adb("shell", "input", "keyevent", "66")
    if not node(out, "listed", "10.0.2.2:" + str(port) + ", 2 names, on"):
        fail("the app did not get the block list")
    screen(out, "lists")
    # One back closes the keyboard, when it is open.
    for _ in range(3):
        if node(out, "after-lists", "VPN, ", timeout=2):
            return
        back()


def check_direct(out):
    """The VPN with no server: the phone asks the servers of the network."""
    got, text = ping("www.example.org", 1)
    if got or "unknown host" not in text:
        fail("a blocked name has an address with no server: " + text)
    _, text = ping("example.com", 1)
    if not re.search(r"PING example\.com \(", text):
        fail("the servers of the network gave no address: " + text)
    if not node(out, "direct", "VPN, On, on"):
        fail("the app does not show that the VPN is on")
    if not node(out, "direct", "Blocked names, "):
        fail("the app does not show the blocked names")
    screen(out, "direct")


def fetched(user, port):
    """Whether a connection of `user` to the web server of this computer
    gets the block list."""
    ask = f"(printf 'GET /list HTTP/1.0\\r\\n\\r\\n'; sleep 3) | su {user} nc -w 5 10.0.2.2 {port}"
    return "ads.test" in adb("shell", ask, check=False)


def set_networks(out, was, now):
    """Turns the two switches of the app of ASK, which are `was`."""
    for name in ("Wi-Fi", "Mobile"):
        found = node(out, "firewall", name + " for ")
        if not found or not found[0].endswith(", " + was):
            fail(f"the switch {name} is not {was}: {found}")
            return
        adb("shell", "input", "tap", str(found[1]), str(found[2]))
        time.sleep(1)
        found = node(out, "firewall", name + " for ")
        if not found or not found[0].endswith(", " + now):
            fail(f"the switch {name} did not go {now}: {found}")


def check_firewall(out, port):
    """The network closes for the app of ASK, and stays open for the shell."""
    number = re.search(r"package:" + ASK + r" uid:(\d+)", adb("shell", "pm", "list", "packages", "-U", ASK))
    if not number or not root():
        fail("the check cannot open a connection of a different app")
        return
    user = number.group(1)
    # Android closes the network for an app in the background, except for an
    # app on this list.
    adb("shell", "cmd", "deviceidle", "whitelist", "+" + ASK)
    if not fetched(user, port):
        fail("the app of the check has no network before it has a rule")
    # The row can be below the end of a small screen.
    if not node(out, "home", "Firewall, ", timeout=3):
        scrolled(True)
    if not tap(out, "home", "Firewall, ") or not tap(out, "firewall", "Search the apps"):
        return
    adb("shell", "input", "text", ASK)
    time.sleep(1)
    set_networks(out, "on", "off")
    time.sleep(3)
    screen(out, "firewall")
    if not fetched("shell", port):
        fail("the firewall stops an app with no rule")
    if fetched(user, port):
        fail("the firewall does not stop an app")
    set_networks(out, "off", "on")
    time.sleep(3)
    if not fetched(user, port):
        fail("the firewall stops an app after its switches are on")
    # One back closes the keyboard, when it is open.
    for _ in range(3):
        if node(out, "after-firewall", "Firewall, ", timeout=2):
            break
        back()
    scrolled(False)


def check_tunnel(out, said):
    got, text = ping("10.9.0.1", 5)
    if got < 4:
        fail(f"{got} of 5 pings came back through the tunnel: {text}")
    got, text = ping("free.test", 1)
    if got != 1:
        fail("a name of the tunnel has no answer: " + text)
    got, text = ping("x.ads.test", 1)
    if got or "unknown host" not in text:
        fail("a blocked name has an address: " + text)
    asked = said.read_text()
    if "question free.test" not in asked:
        fail("the server did not see the question for free.test")
    if "ads.test" in asked:
        fail("the server saw a question for a blocked name")
    if not node(out, "on", "VPN, Connected, on"):
        fail("the app does not show the connection")
    if not node(out, "on", "Blocked names, "):
        fail("the app does not show the blocked names")
    screen(out, "on")


def main(apk, peer, ask, out):
    Path(out).mkdir(parents=True, exist_ok=True)
    said = Path(out) / "peer.txt"
    with said.open("w") as f:
        server = subprocess.Popen([str(Path(peer).resolve()), str(free_port())], stdout=f)
    private_dns = adb("shell", "settings", "get", "global", "private_dns_mode", check=False).strip()
    try:
        deadline = time.time() + 10
        while "\n" not in said.read_text() and time.time() < deadline:
            time.sleep(0.2)
        conf = said.read_text().splitlines()[0].replace("|", "\n")
        adb("install", "-r", apk)
        adb("install", "-r", ask)
        adb("logcat", "-c")
        adb("shell", "appops", "set", PACKAGE, "ACTIVATE_VPN", "allow")
        # Encrypted DNS of Android goes past each block list.
        adb("shell", "settings", "put", "global", "private_dns_mode", "off")

        adb("shell", "am", "start", "-W", "-n", ACTIVITY)
        port = serve_list()
        add_list(out, port)
        tap(out, "off", "VPN, ")
        if not wait_for("vpn: the interface is open"):
            fail("the interface did not open")
        elif not interface("10.111.222.1"):
            fail("the phone has no interface for the questions")
        else:
            check_direct(out)
            check_firewall(out, port)
        add_tunnel(out, conf)
        time.sleep(2)
        if not interface("10.9.0.2"):
            fail("the phone has no interface with the address of the tunnel")
        else:
            check_tunnel(out, said)
            tap(out, "turn-off", "VPN, ")
            if not wait_for("vpn: the service stops"):
                fail("the service did not stop")
            time.sleep(2)
            if interface("10.9.0.2"):
                fail("the interface is still there after the switch went off")
            if not node(out, "end", "VPN, Off, off"):
                fail("the app does not show that the VPN is off")
    finally:
        server.kill()
        server.wait()
        adb("shell", "settings", "put", "global", "private_dns_mode", private_dns if private_dns != "null" else "opportunistic", check=False)
        adb("shell", "am", "force-stop", PACKAGE, check=False)

    save_log(out, "logcat.txt")
    for line in crashes(logcat()):
        fail("logcat: " + line)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 5:
        sys.exit(__doc__)
    main(*sys.argv[1:])
