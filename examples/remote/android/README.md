# Remote desktop client for Android

The Android client of the remote desktop of #19780. It runs in
`android.app.NativeActivity`, so the app has no Java source. Its sockets,
its handshake and its video decoder are Fern code.

- `app.fern` is the app. It reads the host or an invite from the Intent
  that starts it, connects to the host, and draws each picture on the
  window. The picture keeps its shape. A tap of three fingers shows the
  keyboard of the phone, and the back key hides it. When the keyboard does
  not show, the back key closes the app.
- `gpu.fern` gives the picture to the GPU as a texture, one time for each
  picture of the host. The GPU makes the picture larger or smaller, so a
  pan or a zoom needs no work on the pixels by the CPU.
- `screen.fern` puts the picture in the window, with the zoom and the
  position of the view. The picture stays in the part of the window that
  the system bars, the cutout of the display and the keyboard of the phone
  do not cover.
- `input.fern` makes input messages. A finger on the picture moves the
  pointer of the host there. A tap clicks the primary button, and a move of
  more than 16 pixels holds it down. Two fingers that move scroll, and a tap
  of two fingers clicks the secondary button. Two fingers that move apart
  or together change the view. In the trackpad mode, a finger moves the
  pointer from its position. A key of a keyboard goes to
  the host as its USB HID usage. The character of a key with no usage goes
  as text. When the text of the keyboard of the phone changes, Backspace
  removes each character after the common start of the old and the new
  text. Then the rest of the new text goes as text. A new line goes as
  Enter, and the action key of the keyboard is Enter.
- `settings.fern` reads the settings of the connection and starts the
  session: a pairing, or a connection to a kept host.
- `kept.fern` holds the record of the kept keys, and chooses between a
  pairing and a connection with no secret. It also finds a kept host among
  the hosts that answer on the local network.
- `again.fern` holds the times of the connections after a lost link.
- `beacon.fern` is a part of the emulator check. It announces a host for
  the app.

`screen.fern`, `input.fern`, `settings.fern`, `kept.fern` and `again.fern` have no Android
code, and their tests run on the host.

Build the APK and start it against a host on the computer that runs the
emulator. The emulator reaches the 127.0.0.1 of that computer at 10.0.2.2:

```sh
bin/fern -o /tmp/remote_host examples/remote/remote_host.fern
bin/fern -apk remote.apk examples/remote/android/app.fern
KEY=$(printf '02%.0s' $(seq 32))
SECRET=$(printf 'ab%.0s' $(seq 32))
/tmp/remote_host 127.0.0.1 47611 $KEY $SECRET &
adb install remote.apk
adb shell am start -n dev.fern.remote/android.app.NativeActivity \
    -e host 10.0.2.2 -e port 47611 -e secret $SECRET
adb logcat -s fern
```

The app also takes one extra, `invite`, with the text of the invite that a
host shows (`fern-remote:1?host=...`, in the README of `examples/remote`).
The app then ends a session with a host that does not have the key of the
invite. The shell of the device reads the command, so put the text in
quotes:

```sh
adb shell am start -n dev.fern.remote/android.app.NativeActivity \
    -e invite "'fern-remote:1?host=10.0.2.2&port=47611&key=$HOST_PUBLIC&secret=$SECRET'"
```

The app does not read a QR code: a person copies the text of the invite.

## The view and the trackpad mode

Two fingers that move apart make the picture larger, to 8 times at most.
Two fingers that move together make it smaller, down to the whole
picture. The point between the fingers stays below them, and the picture
moves with the fingers. The fingers scroll when the first finger moves
more than 16 pixels before the distance between them changes by 16
pixels.

In the touch mode, a finger that drags near an edge of the window moves
the view to that side. The band at each edge is 64 pixels wide, and the
view moves faster when the finger is nearer to the edge. The pointer of
the host stays below the finger, so a drag can go across the whole
picture with any zoom.

A tap of four fingers changes from the touch mode to the trackpad mode,
and one more tap changes back. The Intent extra `pointer` with the value
`trackpad` starts the app in the trackpad mode. In the trackpad mode:

- The app draws a cross at the pointer of the host.
- A finger that moves anywhere on the window moves the pointer the same
  distance, with no button down. With more zoom, the pointer moves less
  on the host, so a small target is easy to reach.
- A tap clicks the primary button at the pointer.

The trackpad mode also has a drag, a scroll and a view that follows:

- A tap, then a finger that goes down in 300 milliseconds or less, holds
  the primary button down. The finger then drags, and its lift releases
  the button.
- Two fingers scroll at the pointer, and a tap of two fingers clicks the
  secondary button at the pointer.
- The view moves to keep the pointer in the window.

The app does not keep the view or the pointer mode for the next start.

## Hosts on the local network

With no `invite` and no `host` extra, the app asks the local network for
hosts with multicast DNS (`../discovery.fern`). It holds a multicast lock
for 1.5 seconds while it waits for the answers, so it needs the
`CHANGE_WIFI_MULTICAST_STATE` permission. It connects with no secret to
the newest kept host that answers, at the address and the port that the
host announces now. Thus a host that moves to a new address on the local
network stays a kept host. The app then keeps the new address.

The app does not pair with a host that it finds: only an invite has the
secret. When no kept host answers, the app shows the cause. Discovery is
not authentication: the session checks the kept key of the host.

```sh
/tmp/remote_host 0.0.0.0 47611 $KEY $SECRET 0 "Office"
adb shell am start -n dev.fern.remote/android.app.NativeActivity
```

For a phone, give the host the address of the computer on the local
network in place of 127.0.0.1, and give the app the same address. These
keys are examples: a key or a secret must come from a random source.

## Kept keys

After a pairing, the app keeps its private key and the host: its address,
its port and its public key. The record has 16 hosts at most. The app
seals the record with an AES-GCM key of the Android Keystore. It writes
the record to the file `remote-kept` in the directory that Android does
not copy to a backup.

Each start reads the record:

- An invite finds a kept host by its key, and the extras `host` and
  `port` find it by its address and its port. The app then connects with
  no secret.
- When the session with a kept host ends before it opens, the app pairs
  again if it has a secret.
- When the host does not have the key of the invite, the app ends the
  connection at once and shows the cause. The host keeps its secret, and
  the app keeps no record of that host.

When the app cannot read the record, it starts with a new key and no
kept hosts. The cause can be the Keystore, a damaged file, or a record
that does not open. The app writes the cause to logcat, with no key in
it.

## The loop of the app

While a session is open, the app waits for the socket: `android.watch`
puts the socket on the looper of the app, and the loop gives `Ready` when
the host sent bytes. The app then steps the session and draws a new
picture. With no bytes to read or to send, the app steps the session each
250 milliseconds.

## A lost link

When the link to the host ends and the host did not end the session, the
app connects again. It shows `The link is lost. Connection N of 6` in
the window. The first connection starts after 1 second. The time between
two connections is 2 seconds, then 4 seconds, then 8 seconds. After six
connections that do not open a session, the app shows
`The link to the host is lost` and stops. When the host ends the session
or reports an error, the app does not connect again.
`again.fern` has this policy, and `again_test.fern` checks it.

The app connects again with its kept key. A host that started again must
know that key: the host for macOS keeps it in the Keychain, and the host
for Linux keeps it in the file of its last argument (`CLIENTS`). A host
for Linux with no file knows no client after it starts. The app must
then pair again, and it does that when its invite has a secret that the
host accepts.

## Limits

- The app has no middle button. In the touch mode, one finger that moves
  more than 16 pixels always holds the primary button down.
- The keyboard of the phone sends one Backspace for each Unicode scalar
  value that it removes. On the host, one Backspace can remove an emoji of
  more than one scalar value, such as a flag.
- A change in the middle of the text of the keyboard of the phone removes
  the text after the change on the host and types it again.
- While the app connects or has bytes to send, it steps the session each
  4 milliseconds. It does not wait until the socket takes bytes.
- The GPU scales the picture with no filter. A phone that gives no OpenGL
  ES 2 canvas scales the picture on the CPU.

## Tests

`TestSelfHostExampleRemoteUnit` and `TestSelfHostExampleRemoteLink` in
`internal/testing/e2ecompiler` run the five host tests on each target.
`TestRemoteAndroidLibrary` in `internal/testing/e2e` builds the library for
the two Android ABIs. `TestRemoteAndroidGPU` draws pictures with the GPU of
the host, and compares each one with the picture that the CPU makes. `emulator_check.py` drives the APK on the emulator of
`.github/workflows/android.yml` against a host process on the runner, and
`test_emulator_check.py` tests the assertions of that check. The check
starts the app five times. The first four starts are with the wrong key
of a host, with a pairing, with the kept key, and with no host. In the
fifth start, the host stops and starts again in the middle of the
session. That host keeps the keys of its clients in a file. The check
makes sure that the app connects again with no pairing. For the fourth start, the check runs
`beacon.fern` in the emulator, because multicast does not cross the link
from the emulator to the runner. The beacon announces the host of the
runner at 10.0.2.2. The third start is in the trackpad mode, and the check
moves the pointer with one finger. The check does not change the view:
`adb shell input` has no touch of two fingers. The check does not type with the keyboard of the
phone: `adb shell input` cannot tap with three fingers, and
`adb shell input text` sends key events, which the app gets before the
field of the keyboard.
