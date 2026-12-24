# Fern Scan

Fern Scan is a scanner of QR codes, Data Matrix symbols and barcodes for
Android (#20885). It reads each symbol that the back camera sees, and it
keeps a list of the messages. All of the computer vision is Fern code. The
app uses no ML Kit and no OpenCV, and no picture leaves the phone.

| Symbol | Finds it | Decodes it |
|---|---|---|
| QR code | `std/qr/scan` | `std/qr` |
| Data Matrix | `std/datamatrix/scan` | `std/datamatrix` |
| Barcode | `std/barcode/scan` | `std/barcode` |

The barcodes are EAN-13, EAN-8, UPC-A, Code 128 and Code 39.

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## Build it

```sh
fern -apk fern-scan.apk examples/android/scan/app.fern
adb install -r fern-scan.apk
```

The app asks for the camera permission at its first start.

## What it has

| File | Contents |
|---|---|
| `app.fern` | The Android entry: the camera, the clock, the clipboard and the browser of the phone. |
| `scanner.fern` | The app: its state, its messages and its screen. It has no Android call. |
| `rules.fern` | The list of the messages, the rate of the detector, the place of the camera picture, and which message is a link. |
| `picture.fern` | The camera picture as an image: the colours of a frame, its turn, and the outline of a symbol. |

## The screen

The top of the screen shows the picture of the camera. A red outline goes
around each symbol that the detector read. Below the picture is the list of
the messages, with the newest message first. Each message has the kind of
its symbol above it, for example `QR code`, `Data Matrix` or `EAN-13`. A red dot marks each
message that is in the picture now. `Copy` puts a message on the clipboard, and
`Clear` empties the list.

A message that is a link of the web has the button `Open`. A link starts
with `http://` or `https://`, and it has no space. The list shows the full
link, so a person reads the link before `Open` sends it to a browser. The
app opens no link by itself, and it opens no link of another scheme.

A message that the list has keeps its place when the camera sees it again.
Thus two symbols in one picture do not change places at each frame. The
same text from symbols of two kinds is two messages. The list keeps 50
messages.

## The camera

The app asks the camera for frames of 1280 by 720 pixels, and takes the
nearest size that the camera has. The detector reads the luma plane of a
frame, with no conversion. The picture on the screen is a smaller image
with the colours of the frame, at 640 pixels on its longer side.

The sensor of a camera has its own top side. `camera.orientation` gives the
turn that shows a frame upright, and the picture and the outlines follow
it. The app keeps the screen in the portrait shape.

The app closes the camera when it leaves the screen, and opens it again
when it comes back.

## The rate of the detector

The detector reads a frame only when it is due. The time from the start of
one read to the start of the next is at least two times the duration of the
read. Thus the detector uses at most half of the time of one core, and a
slow frame does not delay the frames after it. The picture shows each frame
that the camera gives, and keeps the outlines of the last read.

The app gives each frame to the three detectors. On a frame of 1920 by 1080
pixels with one symbol, they take 3 ms together on an x86-64 desktop CPU.
`std/qr/scan`, `std/datamatrix/scan` and `std/barcode/scan` tell how they find a symbol.

## Tests

```sh
go test ./internal/testing/e2e/ -run 'TestAndroidScan'
```

- `rules_test.fern` checks the list, the rate of the detector and the place
  of the picture for each turn.
- `picture_test.fern` checks the colours of a frame, its turn and the
  outline of a symbol.
- `scanner_test.fern` runs the app on the simulator of `std/android/ui`.
  Its camera gives frames that the test draws with `std/qr`,
  `std/datamatrix` and `std/barcode`.
- `emulator_check.py` runs the APK on an emulator with the emulated back
  camera. It requires the frames in the app, their picture on the screen,
  and a closed camera after the back key.

## What it does not have

- The other symbologies of #20885: Aztec and PDF417.
- Control of the torch, of the focus and of the zoom.
- A picture that follows a phone that is upside down, or a tablet whose
  usual position is on its side.
- A read of the frame with no copy, and a picture that the GPU draws.
- The detector on a worker, so that a slow frame does not delay the screen.
- An emulator check that reads a symbol in the virtual scene of the
  emulator.
- A scan of a document, and a PDF file of its pages.
