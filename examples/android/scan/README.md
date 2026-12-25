# Fern Scan

Fern Scan is a scanner of QR codes, Data Matrix symbols, Aztec Code symbols,
PDF417 symbols and barcodes for Android (#20885). It reads each symbol that the back camera sees, and it
keeps a list of the messages. It also scans the pages of a document, and
makes a PDF file of them. All of the computer vision is Fern code. The
app uses no ML Kit and no OpenCV, and no picture leaves the phone.

| Symbol | Finds it | Decodes it |
|---|---|---|
| QR code | `std/qr/scan` | `std/qr` |
| Data Matrix | `std/datamatrix/scan` | `std/datamatrix` |
| Aztec Code | `std/aztec/scan` | `std/aztec` |
| PDF417 | `std/pdf417/scan` | `std/pdf417` |
| Barcode | `std/barcode/scan` | `std/barcode` |

The barcodes are EAN-13, EAN-8, UPC-A, Code 128 and Code 39.

`std/vision/page` finds the page of a document and makes it flat, and
`std/pdf` writes the PDF file.

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## Build it

```sh
fern -apk fern-scan.apk examples/android/scan/app.fern
adb install -r fern-scan.apk
```

The app asks for the camera permission at its first start. It needs
Android 10 or later.

## What it has

| File | Contents |
|---|---|
| `app.fern` | The Android entry: the camera, the clock, the clipboard, the browser and the shared storage of the phone. |
| `scanner.fern` | The app: its state, its messages and its screen. It has no Android call. |
| `rules.fern` | The list of the messages, the rate of the detector, the place of the camera picture, and which message is a link. |
| `document.fern` | The pages of a document: an upright flat page, its small image, and the PDF file. |
| `picture.fern` | The camera picture as an image: the colours of a frame, its turn, and the outline of a symbol. |

## The screen

The tabs `Codes` and `Document` select what the app reads in the picture.
The app starts with `Codes`.

The top of the screen shows the picture of the camera. A red outline goes
around each symbol that the detector read. Below the picture is the list of
the messages, with the newest message first. Each message has the kind of
its symbol above it, for example `QR code`, `Data Matrix`, `Aztec`, `PDF417` or `EAN-13`. A red dot marks each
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

## A document

With `Document`, a green outline goes around the page that the app found
in the picture. A page is a shape with four sides that is lighter or
darker than the surface below it. `Add page` adds the page of the next
frame to the document. The app makes the page flat and upright, and makes
its paper white. Thus a shadow on the page does not show, and warm light
does not make the paper yellow. The page keeps the colours of the frame.

The list below the buttons shows a small picture of each page. `Clear`
empties the document.

`Save PDF` writes a PDF file to the folder `Documents/Fern Scan` of the
shared storage. `Share` writes the same file and opens the share sheet.
The name of the file is the date and the time in UTC, for example
`Scan 2026-12-25 140512.pdf`. Each page of the file has one picture, and
the longer side of the page is that of an A4 sheet. The app needs no
permission for a file that it adds.

Three tabs set how the file keeps each page. With `Color`, a page is a
JPEG picture of quality 85. With `Grey`, a page has one byte for each
pixel. With `Black and white`, each pixel of the file is black or white.
That file is much smaller, and it is correct for a page of text. A picture
on the page loses its grey levels.

These are the times of the steps on an x86-64 server CPU. The frame has
1920 by 1080 pixels, and its page has 543 by 782 pixels. OpenCV 5.1 does
the same work on one thread.

| Step | `std/vision/page` | OpenCV | The recipe of OpenCV |
|---|---|---|---|
| Find the page | 1.1 ms | 5.3 ms | A smaller picture, a blur, Canny edges, and the largest contour with four corners |
| Make it flat | 1.0 ms | 0.6 ms | `warpPerspective` with `INTER_LINEAR` |
| Make it clean | 0.6 ms | 0.7 ms | A closing, a box blur and a division |
| Make the colours from the luma and the chroma | 0.3 ms | 0.2 ms | `cvtColor` from YCrCb to RGB |
| Make it clean in colour | 1.6 ms | 1.6 ms | The recipe of the clean step on three colours |

A page of 1042 by 725 pixels takes 1.2 ms, 1.3 ms, 0.9 ms, 0.5 ms and
2.5 ms. OpenCV takes 5.7 ms, 1.1 ms, 0.9 ms, 0.4 ms and 4.1 ms for it.
OpenCV 5 is 1.8 times faster than `page.flatten` for the first page and
1.2 times faster for the second page (#21245). A page on its side takes
0.25 ms more for the first page. `scripts/bench-page` makes these
measures again:
`bench/vision/page.fern` draws the frames, and OpenCV reads the same
pixels.

## The camera

For the codes, the app asks the camera for frames of 1280 by 720 pixels,
and takes the nearest size that the camera has. For a document it asks for
frames of 1920 by 1080 pixels, because the text of a page needs more
pixels than a code. A change of the tab starts the camera again. The detector reads the luma plane of a
frame, with no conversion. The picture on the screen is a smaller image
with the colours of the frame, at 640 pixels on its longer side.

The sensor of a camera has its own top side. `camera.orientation` gives the
turn that shows a frame upright, and the picture and the outlines follow
it. The app keeps the screen in the portrait shape.

The app closes the camera when it leaves the screen, and opens it again
when it comes back.

A row below the picture has a switch for the torch and a slider for the
zoom. The slider goes to the largest zoom of the camera, or to 8 when the
camera can do more. Two fingers on the picture change the zoom also: the
zoom becomes larger as the fingers move apart.

A touch of one finger on the picture puts the focus on that point when the
finger lifts. The lens stays there for 5 seconds, and then the camera
keeps the picture sharp again.

The app shows a control only when `camera.lens` tells that the camera has
it. A camera that starts again has no torch and no zoom.

## The rate of the detector

The detector reads a frame only when it is due. The time from the start of
one read to the start of the next is at least two times the duration of the
read. Thus the detector uses at most half of the time of one core, and a
slow frame does not delay the frames after it. The picture shows each frame
that the camera gives, and keeps the outlines of the last read.

The app gives each frame to the five detectors. The four detectors of
matrix symbols and of PDF417 symbols read the same levels and the same dark
pixels. Thus the app
makes one `vision.Picture` of the frame for them.

These are the times of the five detectors together on an x86-64 desktop
CPU, for a frame of 1920 by 1080 pixels.

| Frame | Time |
|---|---|
| No symbol | 2.1 ms |
| One Data Matrix symbol or one Aztec Code symbol | 2.3 ms |
| One QR code | 3.5 ms |
| One PDF417 symbol | 3.7 ms |

A QR code has shapes with four sides, and the Data Matrix detector reads
none of them. It then reads the frame a second time with one level for
the full picture, which is 1.2 ms of the 3.5 ms. The bars of a PDF417
symbol have the same effect. The PDF417 detector takes 0.1 ms of a frame
with no symbol. It takes 0.3 ms to 0.8 ms of a frame with a PDF417 symbol.

`std/qr/scan`, `std/datamatrix/scan`, `std/aztec/scan`, `std/pdf417/scan`
and `std/barcode/scan` tell how they find a symbol.

## Tests

```sh
go test ./internal/testing/e2e/ -run 'TestAndroidScan'
```

- `rules_test.fern` checks the list, the rate of the detector and the place
  of the picture for each turn.
- `picture_test.fern` checks the colours of a frame, its turn and the
  outline of a symbol.
- `document_test.fern` checks the corners of an upright page for each
  turn, the flat page in grey and in colour, its small image, and the PDF
  file for each of the three tabs.
- `scanner_test.fern` runs the app on the simulator of `std/android/ui`.
  Its camera gives frames that the test draws: the symbols of each kind,
  and a page on a table.
- `emulator_check.py` runs the APK on an emulator with the emulated back
  camera.

The emulator check requires the frames in the app and their picture on the
screen. For a document, it requires a second start of the camera and an
answer to `Add page`. The back key must close the camera.

## What it does not have

- A picture that follows a phone that is upside down, or a tablet whose
  usual position is on its side.
- A read of the frame with no copy, and a picture that the GPU draws.
- The detector on a worker, so that a slow frame does not delay the screen.
- An emulator check that reads a symbol in the virtual scene of the
  emulator.
- A person who moves the corners of a page, removes one page, or changes
  the sequence of the pages.
- A page from a still picture of the full size of the sensor.
- Text that a person can select in the PDF file.
