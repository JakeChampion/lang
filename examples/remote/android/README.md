# Remote desktop client for Android

The Android client of the remote desktop of #19780. It runs in
`android.app.NativeActivity`, so the app has no Java source. Its sockets,
its handshake and its video decoder are Fern code.

- `app.fern` is the app. It reads the host or an invite from the Intent that starts it,
  pairs with the host, and draws each picture on the window. The picture
  keeps its shape. The back key closes the app.
- `screen.fern` puts the picture in the window.
- `input.fern` makes input messages. A finger on the picture moves the
  pointer of the host there. A tap clicks the primary button, and a move of
  more than 16 pixels holds it down. Two fingers that move scroll, and a tap
  of two fingers clicks the secondary button. A key of a keyboard goes to
  the host as its USB HID usage. The character of a key with no usage goes
  as text.
- `settings.fern` reads the settings of the connection and starts the
  pairing.

- `kept.fern` is the record that the client keeps after a pairing: its
  private key, and the public key and the address of the host.

The four modules have no Android code, and their tests run on the host.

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

After a pairing, the app keeps its private key, and the public key and the
address of the host. Android Keystore seals the file, and Android does not
copy the file to a backup. A start with no extras is a session with the
kept host, and it is not a pairing:

```sh
adb shell am start -n dev.fern.remote/android.app.NativeActivity
```

A start with an invite makes a new key and replaces the kept host. The app
does not look for the host on the local link: when the address of the host
changes, the client needs a new invite.

For a phone, give the host the address of the computer on the local
network in place of 127.0.0.1, and give the app the same address. These
keys are examples: a key or a secret must come from a random source.

## Limits

- The app makes a new key at each start, so each start is a pairing. The
  host accepts one pairing for each secret.
- The app has no middle button. One finger that moves more than 16
  pixels always holds the primary button down, so the pointer cannot move
  with no button down.
- The app does not show the keyboard of the phone. Keys come from a
  keyboard that is connected to the phone.
- The app steps the session each 4 milliseconds. It does not wait on the
  socket.
- The app scales the picture on the CPU.

## Tests

`TestSelfHostExampleRemoteUnit` and `TestSelfHostExampleRemoteLink` in
`internal/testing/e2ecompiler` run the three host tests on each target.
`TestRemoteAndroidLibrary` in `internal/testing/e2e` builds the library for
the two Android ABIs. `emulator_check.py` drives the APK on the emulator of
`.github/workflows/android.yml` against a host process on the runner, and
`test_emulator_check.py` tests the assertions of that check.
