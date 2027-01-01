# Remote desktop in Fern: inventory and plan

Status: [tracker] the M0 inventory of #19780, of 2026-12-06, and the order of the work.

#19780 asks for a remote desktop application in Fern only. The host is an
Apple Silicon Mac. The client is an Android phone. The two connect on a local
network with no internet.

This document is milestone M0 of that issue. It records what Fern can do
today for each part of the application. Each capability has its source path,
and the important ones have a probe that you can run. It names each gap and the issue
that tracks it. It then gives the order of the work.

## Summary

- **The Android client has no compiler blocker.** `fern -apk` writes a signed
  APK with no SDK. The entry is `NativeActivity`. Touch, keys, the window
  surface and MediaCodec decode to a surface all exist.
- **The transport has no blocker.** TCP, Noise, TLS 1.3, the primitives, a
  monotonic clock and QTRLE all exist and run on the two targets.
- **The foreign interface of the macOS host exists.** An `arm64-darwin`
  program can call a framework function and send an Objective-C message. It
  can make a class and a block. It can run a `@norc` callback on a thread
  that a framework made. An `@import` gives the address of a data symbol. A
  callback takes and returns a struct by value. Screen capture, hardware encode and the user interface are
  application bindings on this interface.
- **This inventory accepts no milestone.** Acceptance needs a Mac and a
  phone. The container that made this inventory has neither.

## The boundary of "Fern only"

The application code, the protocol, the bindings and the packaging are Fern
sources. These things are not Fern, and the application uses them as they
are:

- The macOS frameworks: ScreenCaptureKit, VideoToolbox, CoreGraphics, AppKit,
  Security, and the Objective-C runtime that gives access to them.
- The Android platform: `NativeActivity`, the NDK libraries
  (`libandroid.so`, `libmediandk.so`) and the Java classes that JNI calls.
- The hardware H.264 encoder and decoder behind VideoToolbox and MediaCodec.
- The tools that install and approve an application: `adb`, an Apple signing
  certificate, and Apple notarization if a release needs it.

Fern has no H.264 encoder or decoder of its own (`docs/VIDEO-CODECS.md`), and
#19780 does not ask for one.

## Inventory

Paths that start with `std/` are in `internal/stdlib/std/`.

### macOS host (`arm64-darwin`)

| Capability | State | Evidence |
| --- | --- | --- |
| Executable that the system loads | Present | `macho_executable_binds` in `compiler/arm64_native.fern`. The image is an `MH_EXECUTE` that dyld loads. It links `/usr/lib/libSystem.B.dylib` and each dylib or framework that a C import names, and makes raw system calls. |
| TCP, UDP, kqueue reactor, `std/async` | Present | `compiler/runtime/arm64-darwin/__fern_reactor_new.fern`, `docs/BACKEND-PARITY.md`. |
| Secure random, monotonic clock, processes | Present | `std/rand`, `std/clock`, `std/process`. |
| Call through a C function address | Present | `__c_call0` to `__c_call6` in `compiler/asm_arm64_ir.fern`, and `__c_callv` for a float, a struct by value, or an argument on the stack. A C import gets the address from dyld. |
| C struct layout | Present | `std/ffi` (`ffi.CLayout`). |
| Import a function of a dylib or a framework | Present | `@import` with an absolute install name. `darwin_imports` in `compiler/fern.fern` gives each library a load command and each bind its dylib ordinal. `TestArm64DarwinCImports` runs on the macOS lane. |
| Import a data symbol, such as `kCFBooleanTrue` | Present | `@import` with `data`. The declaration returns the address of the variable. `std/keychain` and `std/objc` use it. |
| Call a variadic C function | Present | `@import` with `variadic(n)`. `variadic_arg` in `compiler/cabi.fern` puts each variadic argument in 8 bytes of the stack, as the Apple ABI needs. `TestArm64DarwinCImports` calls `snprintf` on the macOS lane. |
| `-shared` output | Absent | `compiler/fern.fern` refuses `-shared` for Darwin. The host does not need a dylib of its own. |
| C code calls a Fern function with arguments | Present | `@callback` gives the address of a C entry of a function, in an executable also. The function takes integer, `usize`, `f32` and `f64` parameters. C code calls the entry on the thread of the program. `TestArm64DarwinCallbacks` gives an entry to `qsort` on the macOS lane. |
| C code passes a struct by value to a Fern function | Present | The parameters and the result of a `@callback` target or of an `-export` function can be structs that derive `ffi.CLayout`. `frame_body` in `compiler/cabi.fern` reads them from the registers and the stack. `TestArm64DarwinCallbackStructs` runs on the macOS lane. |
| Objective-C blocks | Present, #19782 | `objc.block` of `std/objc` makes a global block around a callback entry, with one context word. `TestArm64DarwinBlocks` runs `qsort_b` and an `NSArray` enumeration on Apple Silicon. |
| Apple arm64 calling convention | Present | `to_stack` in `compiler/cabi.fern` packs a stack argument below 8 bytes at its own size and alignment. `TestArm64DarwinCImports` calls `CGImageCreate`, which has three arguments on the stack. |
| Threads | Present for callbacks, #19783 | A `@norc` callback runs on a thread that a framework made. It calls C imports of at most six integers, and `std/handover` moves words to the thread of the program. `TestArm64DarwinForeignThread` runs it on Apple Silicon. Reference counts are not atomic, and `std/worker` forks a process on Darwin. |
| Objective-C messages and delegate classes | Present, #19784 | `std/objc` sends messages and makes classes. `objc.block` makes a global block around a callback entry. `TestArm64DarwinObjC` and `TestArm64DarwinBlocks` run them on Apple Silicon. |
| Application bundle, `Info.plist`, entitlements | Present | `fern -app` writes the bundle, its resources and their seal ([MACOS-APP.md](MACOS-APP.md)). `TestArm64DarwinAppBundle` runs on the macOS lane. |
| Signature with a stable identity | Present | `-app-cert` and `-app-key` sign with RSA or P-256. The designated requirement names the certificate, so it stays the same across builds. |
| Keychain | Present, #19789 | `std/keychain` keeps a generic password item. It tries the data protection keychain first, which needs the entitlement of #19785. `TestArm64DarwinKeychain` runs it on Apple Silicon. `examples/remote/mac/store.fern` keeps the keys of the host program in it. |
| ScreenCaptureKit | Present | `examples/remote/mac/capture.fern` starts a stream of the first display and gives each picture as a `frame.Frame`. `TestArm64DarwinScreenCapture` runs `one_frame.fern` on the macOS lane, where it accepts a picture or the refusal of the system. |
| CoreGraphics events | Present | `examples/remote/mac/input.fern` posts pointer, scroll, key and text events. `keys.fern` has the virtual key code of each HID usage. |
| VideoToolbox, AppKit | Absent | They are application bindings on `std/objc`, not compiler work. |

### Android client (`arm64-android`)

| Capability | State | Evidence |
| --- | --- | --- |
| Signed APK with no SDK, JDK or Gradle | Present | `compiler/apk.fern`, `compiler/androidxml.fern`. APK Signature Scheme v2. |
| Entry with no Java source | Present | `NativeActivity` and `ANativeActivity_onCreate`: `std/android/launch`. |
| Java classes from Fern (`@jni`, `-jni-dex`) | Present | `compiler/dex.fern`, `examples/android/README.md`. |
| Window pixels, EGL and GLES, vsync | Present | `Window.lock` and `Window.post` in `std/android`, `std/android/gl`. Example: `examples/android/fluid`. |
| Touch, with each pointer | Present | `Touch` and `touch_pointers` in `std/android`. |
| Hardware keys and characters | Present | `Key` and `Char` events in `std/android`. |
| Pen, mouse and gamepad | Present | `motion_source`, `motion_buttons`, `motion_axis` and the `Joystick` event in `std/android`. `key_source` tells a gamepad button from a keyboard key. `tests/android/input` sends each one on the emulator with `adb shell input`. No run with a physical pen, mouse or gamepad is on record. |
| On-screen keyboard | Present | `std/android/keyboard` gives the text of a hidden field, not key presses. `edit` in `examples/remote/android/input.fern` compares the text with its last value to make key and text messages. |
| Lifecycle, orientation, insets, saved state | Present | `std/android`, `std/android/ui`. |
| H.264 decode to a surface | Present | `std/android/video`: `open`, `input`, `submit`, `output`, `release`, `set_output_surface`, `flush`. `std/video/nal` converts Annex B and makes the codec configuration. |
| Low-latency decode | Partial, #19788 | `std/android/video`: `Config` sets `low-latency`, `priority`, `operating-rate` and vendor keys. `open_preferred` prefers a codec with `FEATURE_LowLatency`. `tests/android/video/latency.fern` counts the access units before the first output on the emulator. No run on a physical device is on record. |
| TCP and UDP on the device | Present | `std/net`. `examples/android/walkie` uses the two on a phone. |
| `std/async` in an app | Not proven | The reactor is epoll. No example app uses `std/async`. M2 must prove it. |
| Permissions in the manifest | Present | `-apk-permission` and `[android] permissions` in `fern.toml`. |
| Key storage | Present | `std/android/keystore`. No run on a physical device is on record. |
| Multicast lock | Present | `std/android/service`: `receive_multicast` and `release_multicast` hold a `WifiManager.MulticastLock`. The app needs the `CHANGE_WIFI_MULTICAST_STATE` permission. No run on a physical device is on record. |
| Tests with no phone | Present | `std/android/ui/sim`, the mock NDK libraries of `tests/stdlib/android_*`, and the API 36 emulator in `.github/workflows/android.yml`. |
| Tests on a phone | Absent | No physical device is in CI. `docs/VIDEO-CODECS.md` has no physical-device run. |

### Transport, security and streaming (all targets)

| Capability | State | Evidence |
| --- | --- | --- |
| TCP listen on one address, connect, deadlines, cancel | Present | `std/net`: `listen_at`, `connect_start`, `read_deadline`, `read_watched_until`, `write_rest`, `set_nodelay`. |
| Tasks, deadlines, races | Present | `std/async`: `spawn`, `gather`, `race`, `with_deadline`, `cancel`. |
| Noise | Present | `std/noise`: NN, NK, XX, IK and KK, with X25519, ChaCha20-Poly1305 or AES-GCM, SHA-256, and pre-shared keys. `tests/stdlib/noise_test.fern` runs 26 Cacophony vectors. |
| TLS 1.3 client and server, mutual authentication | Present | `std/tls/client`, `std/tls/server`. Certificates only: no raw public keys and no external pre-shared key. |
| X25519, Ed25519, ChaCha20-Poly1305, AES-GCM, HKDF, HMAC | Present | `std/crypto`. Wycheproof vectors in `tests/stdlib/wycheproof_*_test.fern`. A constant-time gate is in `docs/TEST-GATES.md`. |
| QTRLE encode and decode | Present | `std/video/qtrle`: `encode`, `decode_into`. RGB24 and ARGB32. |
| Frame types and limits | Present | `std/video/frame`: `Format`, `Frame`, `Limits`. |
| Big-endian and little-endian fields with bounds checks | Present | `std/binary`: `u16`, `u32` and `u64`. |
| Message framing | Present in the application | `examples/remote/record.fern`. `std/frames` is a page allocator. |
| Bounded queue, slot that keeps the latest value | Present in the application | `examples/remote/queue.fern`. |
| UDP broadcast discovery | Present | `examples/android/walkie/lan.fern`. |
| Multicast | Present | `std/net`: `join_group`, `leave_group`, `set_multicast_ttl`, `set_multicast_loop`, `set_multicast_interface`, `udp_socket_with` for `SO_REUSEPORT`, and `udp_socket_shared` for a port that another program also holds, as mDNS on port 5353 needs (#20243). `tests/stdlib/net_multicast_test.fern`. |
| mDNS | Present | `std/mdns`: `browse`, `open`, `announce`, `withdraw`, `serve`, `collect`, and the message functions `response_to` and `sightings`. `std/dns` has SRV and TXT records and `decode_mdns`. The responder does not probe for a name in use. `tests/stdlib/mdns_test.fern`, `tests/stdlib/mdns_net_test.fern`. |
| QR code | Present | `std/qr`: `encode`, `encode_message`, `decode`, `Code.text`. The four modes, versions 1 to 40, the four levels. `std/qr/scan` finds the symbols in a grey picture. |
| Package capability for screen capture or input | Absent | `internal/pkg/caps` has `env`, `fs`, `mmio`, `net`, `privileged`, `random`, `subprocess` and `time`. A C import of a package is `privileged`. |

## Decisions that the inventory makes possible

**Secure channel: Noise XX, then a pinned key.** The first connection uses
`Noise_XXpsk3_25519_AESGCM_SHA256`. The pre-shared key is the one-time
pairing secret that the host shows. Each side then keeps the static public
key of the other side. Later connections use `Noise_IK_25519_AESGCM_SHA256`
from the phone, and the host refuses a static key that it does not keep. To
revoke a phone, the host deletes its key.

This is an established protocol, and it needs no certificates.
`tests/stdlib/noise_test.fern` has a Cacophony vector for each of the two
protocol names. TLS 1.3 is not selected because `std/tls` has no raw public
keys: each device needs an X.509 identity for it. The two CPU baselines have
AES instructions, so AES-GCM is the cipher.

**Framing.** A Noise message holds 65535 bytes at most. One encoded frame can
be larger. The protocol splits each frame into records, and each record is one
Noise message with a 2-byte length before it.

**Two connections.** Video and control use separate TCP connections with the
same pinned identities. A full video send buffer then cannot delay a key
release. The host releases each pressed key and button when the control
connection closes.

**Foreign threads do not touch the Fern heap.** A framework callback copies
plain words into a bounded ring and wakes the reactor. The callback is a
`@norc` function, and `std/handover` has the ring. The frame queue of the host keeps the latest raw frame only.

**Location.** The application is in `examples/remote/`, with one module
for each boundary: `protocol`, `session`, `queue`, `input`, `capture`,
`encode`, and the two user interfaces. A module moves to `std` after a second
program uses it.

## Probes

Build the compiler with `make build`. Each probe was run on 2026-12-06 with
the compiler of commit `d50ac1cc` on `x86-64-linux`.

### Secure frame pipeline

This program encodes a frame with QTRLE and makes a Noise XX session between
two peers in one process. It sends the packet through the session and decodes
it.

```fern
import "std/noise";
import "std/rand";
import "std/video/frame";
import "std/video/qtrle";

function peer(initiator: bool): noise.Handshake {
  let Ok(s) = noise.setup("Noise_XX_25519_ChaChaPoly_SHA256", initiator) else { eprint("setup"); exit(1); };
  let Ok(k) = s.with_static_key(rand.bytes(32)) else { eprint("static"); exit(1); };
  let Ok(h) = k.start() else { eprint("start"); exit(1); };
  return h;
}

function main(): () {
  let a = peer(true);
  let b = peer(false);
  let Ok((m1, a1)) = a.write_message([]) else { eprint("m1"); exit(1); };
  let Ok((_, b1)) = b.read_message(m1) else { eprint("r1"); exit(1); };
  let Ok((m2, b2)) = b1.write_message([]) else { eprint("m2"); exit(1); };
  let Ok((_, a2)) = a1.read_message(m2) else { eprint("r2"); exit(1); };
  let Ok((m3, a3)) = a2.write_message([]) else { eprint("m3"); exit(1); };
  let Ok((_, b3)) = b2.read_message(m3) else { eprint("r3"); exit(1); };
  let Ok(host) = a3.split() else { eprint("split a"); exit(1); };
  let Ok(client) = b3.split() else { eprint("split b"); exit(1); };

  let format = frame.Format { width: 64, height: 48 };
  let pixels: u32[] = [];
  for i in 0..(64 * 48) {
    pixels = pixels.append(0xFF000000 as u32 + ((i / 64) as u32) * 0x010101 as u32);
  }
  let limits = frame.default_limits();
  let Ok(packet) = qtrle.encode(pixels, [], format, 24, limits) else { eprint("encode"); exit(1); };
  let Ok((sealed, _)) = host.write_message(packet) else { eprint("seal"); exit(1); };
  let Ok((opened, _)) = client.read_message(sealed) else { eprint("open"); exit(1); };
  let Ok(blank) = frame.create(format, limits) else { eprint("create"); exit(1); };
  let Ok(shown) = qtrle.decode_into(opened, format, 24, blank.pixels, limits) else { eprint("decode"); exit(1); };
  let same = true;
  for i in 0..pixels.len() {
    if ((shown.pixels[i] & 0xFFFFFF as u32) != (pixels[i] & 0xFFFFFF as u32)) {
      same = false;
    }
  }
  print("raw=" + (pixels.len() * 4).to_string() + " qtrle=" + packet.len().to_string() + " sealed=" + sealed.len().to_string() + " same=" + same.to_string());
}
```

| Command | Result |
| --- | --- |
| `bin/fern -o pipe pipe.fern && ./pipe` | `raw=12288 qtrle=295 sealed=311 same=true` |
| `bin/fern -target arm64-android -o pipe-android pipe.fern && qemu-aarch64 ./pipe-android` | The same line. |
| `bin/fern -target arm64-darwin -o pipe-darwin pipe.fern` | Builds a Mach-O. Not run: no Mac. |

### Darwin framework import

```fern
@import("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", "CGMainDisplayID")
function main_display(): u32;

function main(): () {
  print(main_display().to_string());
}
```

`bin/fern -target arm64-darwin -o cg cg.fern` builds the program. The image
loads CoreGraphics, and `./cg` prints a display identifier on a Mac.
`TestArm64DarwinCImports` in `internal/testing/e2e` checks the load commands and
the binds, and runs the program on the macOS lane.

### Darwin callback and shared object

```fern
@import("/usr/lib/libSystem.B.dylib", "qsort")
function c_qsort(base: usize, n: usize, size: usize, cmp: usize): ();

@callback("descending")
function descending_entry(): usize;

function descending(a: usize, b: usize): i32 {
  unsafe {
    return __load_i32(b) - __load_i32(a);
  }
}
```

`bin/fern -target arm64-darwin -o cb cb.fern` builds a program that gives
`descending_entry()` to `c_qsort`. `TestArm64DarwinCallbacks` in
`internal/testing/e2e` runs such a program on the macOS lane. The entry
takes no lock, so C code must call it on the thread of the program, during
a call that the program made. A callback for a thread that a framework made
is a `@norc` function, which `std/handover` serves.

| Command | Result |
| --- | --- |
| `bin/fern -shared -target arm64-darwin -o cb.dylib cb.fern` | `fern: -shared is only supported with -target x86-64-linux, arm64-linux, x86-64-android or arm64-android (got "arm64-darwin")` |

## Order of the work

The two sides do not depend on each other until M5. The work that needs no
Mac comes first, because CI can test it today.

1. **Protocol and session modules** (M2, M3, no blocker), in
   `examples/remote/`. The versioned binary protocol, the record framing,
   the bounded queue, the latest-frame slot, the Noise pairing, the pinned
   reconnect, the TCP link, the peer that joins them, and the host and
   viewer logic with a synthetic capture source are done. A host program
   and a client program for Linux run a pairing and a session as two
   processes. Tests use `std/test` with real loopback sockets, slow
   readers and malformed input. A synthetic capture source and a synthetic
   display stand in for the platforms.
2. **Android client, view only** (M1 client half, M2). `examples/remote/android`
   is an APK that connects, pairs, decodes QTRLE frames and shows them on
   the window. The emulator lane runs it against a Linux host process with
   the synthetic source. The app keeps its key and the hosts that it
   paired with in one record, sealed with `std/android/keystore`
   (`examples/remote/android/kept.fern`). A later start connects to a kept
   host with no secret. When the host refuses the kept key, the app pairs
   again if it has a secret. When the host does not have the key of the
   invite, the app ends the connection before the pairing is complete.
   When the link to the host ends in the middle of a session, the app
   connects again, six times at most (`examples/remote/android/again.fern`).
   The host for Linux can keep the keys of its clients in a file
   (`examples/remote/clients.fern`), so the app needs no new pairing after
   that host starts again.
   The emulator lane checks the three starts and a host that stops and
   starts again. No run on a phone is on record.
3. **Android input** (M4 client half). `examples/remote/android/input.fern`
   maps a touch to the pointer and the primary button, and a key to its
   USB HID usage. Two fingers scroll or click the secondary button, and
   two fingers that move apart or together change the zoom of the view. A
   tap of four fingers changes to a trackpad mode, where a finger moves
   the pointer from its position with no button down. A tap
   of three fingers shows the keyboard of the phone. Each change of its
   text goes to the host as Backspace keys and text. Host tests and the
   emulator lane check it. The emulator lane does not type with the
   keyboard of the phone. The tests with `std/android/ui/sim` are not
   done.
4. **Darwin foreign interface** (#19781, #19782, #19783). Compiler work, in
   that order. The `macos-15` lane tests each step.
5. **`std/objc`** (#19784), then one captured frame from ScreenCaptureKit
   (M1 host half). `examples/remote/mac/capture.fern` has the stream and
   `one_frame.fern` prints one picture. `examples/remote/mac/remote_host.fern`
   sends the pictures to a client, and `TestArm64DarwinRemoteHost` runs it
   with a client process on the macOS lane.
6. **Application bundle and signature** (#19785), so that the permissions
   stay after a build. `fern -app` is done. A test of a kept permission
   needs a Mac and a person to approve the prompt.
7. **Input injection on the Mac** (M4 host half): CoreGraphics events behind
   the Accessibility permission. `examples/remote/mac/input.fern` posts the
   pointer, key and text events, and the host for macOS uses it.
   `TestArm64DarwinPointerInjection` moves the pointer on the macOS lane. A
   test of each key on a real keyboard layout needs a Mac and a person.
8. **H.264** (M5): VideoToolbox encode on the host, MediaCodec decode on the
   phone with #19788.
9. **Discovery and pairing by QR code** (M6): #19786, #19787, #19789. The
   host for macOS keeps its key and the keys of its clients in the
   Keychain, and prints an invite as text and as a QR code
   (`examples/remote/invite.fern`). The client takes the text of an invite
   and checks the key of the host. It does not read the QR code. The host
   announces itself with `std/mdns` (`examples/remote/discovery.fern`), and
   `remote_find.fern` shows the hosts of the local link. The client for
   Android asks for hosts when its Intent names no host. It connects to a
   kept host at the address that the host announces. The emulator lane
   checks this with a beacon in the emulator. No run on a phone is on
   record.
10. **Measurement and extraction of modules** (M7).

Each acceptance criterion of #19780 needs an Apple Silicon Mac and an
Android phone. The `macos-15` runner has the Screen Recording permission,
so the lane shows a captured frame and a session of the host with a client
process. It has no phone and no person.
