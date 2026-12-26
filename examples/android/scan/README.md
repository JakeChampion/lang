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

The barcodes are EAN-13, EAN-8, UPC-A, UPC-E, Code 128 and Code 39.
The app shows the ASCII text of a Code 39 symbol in the full ASCII form.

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
| `app.fern` | The Android entry: the camera, the clock, the clipboard, the browser, the shared storage and the thermal status of the phone. |
| `scanner.fern` | The app: its state, its messages and its screen. It has no Android call. |
| `rules.fern` | The list of the messages, the rate of the detector, the place of the camera picture, the corners that a person moves, and which message is a link. |
| `document.fern` | The pages of a document: an upright flat page, its small image, and the PDF file. |
| `picture.fern` | The camera picture as an image: the colours of a frame, its turn, the outline of a symbol, and the marks of the corners of a page. |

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

When the app finds no page in that frame, the frame stays on the screen.
A green outline with a mark on each corner shows on it. Move each mark to
a corner of the page with a finger. `Use page` adds the page of the
outline, and `Cancel` goes back to the camera.

The last page that `Add page` gave has the button `Adjust` in the list.
`Adjust` shows the frame of that page with the corners that the app found.
`Use page` then puts the page of the moved corners in the place of that
page. The app keeps the frame of the last page only.

The list below the buttons shows a small picture of each page. `Up` and
`Down` move a page one place in the document, and `Remove` removes it.
`Clear` empties the document.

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

The app reads the thermal status of the phone one time each second, with
`std/android/thermal`. Below the level `moderate`, the rate does not
change. From `moderate`, the time between two reads is at least four times
the duration of a read. From `severe`, the level at which a person sees
that the system slows the phone, it is at least eight times. While the
level is `moderate` or more, the screen shows a line that says so.

The status needs Android 11. An older version always gives the level
`none`.

The app gives each frame to the five detectors. The four detectors of
matrix symbols and of PDF417 symbols read the same levels and the same dark
pixels. Thus the app
makes one `vision.Picture` of the frame for them.

These are the times of the five detectors together on an x86-64 desktop
CPU, for a frame of 1920 by 1080 pixels. `bench/scan/frame.fern` measures
them.

| Frame | Time |
|---|---|
| No symbol | 1.9 ms |
| One Data Matrix symbol | 2.7 ms |
| One Aztec Code symbol | 2.9 ms |
| One PDF417 symbol | 3.0 ms |
| One QR code | 3.1 ms |

The `vision.Picture` takes 0.6 ms of each frame. The barcode detector
takes 1.1 ms of a frame with no symbol, and at most 1.5 ms.

The Data Matrix detector follows the outline of each dark shape. Thus it
takes 0.6 ms of a frame with a QR code and 0.5 ms of a frame with a PDF417
symbol. When a shape has four sides and gives no symbol, the detector
reads the frame a second time with one level for the full picture. The
middle of an Aztec Code symbol is such a shape, and the second time is
0.5 ms of that frame. The PDF417 detector takes 0.1 ms of a frame with no
symbol, and 0.3 ms of a frame with a PDF417 symbol.

`std/qr/scan`, `std/datamatrix/scan`, `std/aztec/scan`, `std/pdf417/scan`
and `std/barcode/scan` tell how they find a symbol.

## The rate against ZXing

`scripts/bench-scan` gives the five scan modules the test pictures of
ZXing. They are in `core/src/test/resources/blackbox` of the ZXing
sources. Many are photographs from a phone, with blur, with glare and
with a symbol at an angle. Each picture has a file with the message of its
symbol. A picture counts only when the reader gives that message.

```sh
FERN=bin/fern scripts/bench-scan --table zxing/core/src/test/resources/blackbox
```

The table has the count of the pictures that each reader read with no
rotation.

- "zxing-cpp" is the Python package of zxing-cpp 3.2. It has its default
  options and only the formats of the kind.
- "ZXing" is the count that the tests of ZXing require with its "try
  harder" option.
- The times are for all the pictures of a set, on one core of an x86-64
  CPU at 2.3 GHz. They do not include the time to read the file.

| Kind | Pictures | Fern | zxing-cpp | ZXing | Fern, ms | zxing-cpp, ms |
|---|---|---|---|---|---|---|
| EAN, UPC-A, UPC-E, Code 128, Code 39 | 459 | 349 | 339 | 339 | 400 | 370 |
| QR code | 179 | 162 | 165 | 157 | 47 | 35 |
| Data Matrix | 59 | 57 | 57 | 54 | 9 | 11 |
| Aztec Code | 39 | 39 | 39 | 22 | 16 | 23 |
| PDF417 | 58 | 54 | 54 | 58 | 67 | 1202 |

These are the numbers for each set.

| Set | Pictures | Fern | zxing-cpp | ZXing | Fern, ms | zxing-cpp, ms |
|---|---|---|---|---|---|---|
| `aztec-1` | 17 | 17 | 17 | 17 | 11.7 | 16.8 |
| `aztec-2` | 22 | 22 | 22 | 5 | 4.6 | 6.1 |
| `code128-1` | 7 | 6 | 7 | 7 | 7.6 | 9.7 |
| `code128-2` | 40 | 38 | 39 | 39 | 62.9 | 66.5 |
| `code128-3` | 2 | 2 | 2 | 2 | 0.9 | 0.8 |
| `code39-1` | 4 | 3 | 4 | 4 | 5.7 | 3.8 |
| `code39-2` | 2 | 1 | 2 | 2 | 1.8 | 0.8 |
| `code39-3` | 17 | 17 | 17 | 17 | 16.3 | 24.9 |
| `datamatrix-1` | 23 | 21 | 21 | 23 | 4.0 | 3.3 |
| `datamatrix-2` | 18 | 18 | 18 | 13 | 3.7 | 7.1 |
| `datamatrix-3` | 18 | 18 | 18 | 18 | 1.7 | 0.5 |
| `ean13-1` | 34 | 31 | 32 | 32 | 48.4 | 59.3 |
| `ean13-2` | 28 | 22 | 17 | 17 | 26.0 | 20.7 |
| `ean13-3` | 55 | 55 | 55 | 55 | 32.1 | 22.2 |
| `ean13-4` | 22 | 12 | 13 | 13 | 17.3 | 8.2 |
| `ean13-5` | 18 | 0 | 0 |  | 4.5 | 4.2 |
| `ean8-1` | 8 | 8 | 8 | 8 | 3.8 | 2.6 |
| `pdf417-1` | 14 | 12 | 14 | 14 | 18.2 | 438.6 |
| `pdf417-2` | 25 | 24 | 24 | 25 | 11.9 | 45.7 |
| `pdf417-3` | 19 | 18 | 16 | 19 | 36.4 | 717.9 |
| `qrcode-1` | 20 | 19 | 20 | 17 | 6.5 | 8.3 |
| `qrcode-2` | 35 | 31 | 31 | 32 | 9.6 | 9.9 |
| `qrcode-3` | 42 | 39 | 42 | 38 | 8.6 | 4.1 |
| `qrcode-4` | 48 | 39 | 38 | 36 | 8.9 | 3.9 |
| `qrcode-5` | 19 | 19 | 19 | 19 | 11.0 | 5.5 |
| `qrcode-6` | 15 | 15 | 15 | 15 | 2.6 | 2.9 |
| `upca-1` | 21 | 18 | 18 | 18 | 24.5 | 27.7 |
| `upca-2` | 52 | 33 | 35 | 36 | 37.3 | 23.2 |
| `upca-3` | 21 | 10 | 11 | 9 | 13.8 | 7.7 |
| `upca-4` | 19 | 14 | 11 | 11 | 28.2 | 29.9 |
| `upca-5` | 35 | 27 | 23 | 23 | 36.2 | 34.9 |
| `upca-6` | 19 | 0 | 0 |  | 4.8 | 4.6 |
| `upce-1` | 3 | 3 | 3 | 3 | 0.7 | 0.6 |
| `upce-2` | 41 | 39 | 35 | 35 | 21.9 | 14.9 |
| `upce-3` | 11 | 10 | 7 | 8 | 5.7 | 3.1 |

The scan modules are behind in these areas.

- PDF417: the scanner does not read a module of one pixel.
- Data Matrix: two pictures of `datamatrix-1` have a dark area around
  the symbol. `std/datamatrix/scan` requires a light quiet zone, as
  zxing-cpp does.
- QR code: the scanner takes 1.4 times as long as zxing-cpp. For the
  small photographs of `qrcode-3` and `qrcode-4`, it takes two times as
  long.
- One picture of `code39-2` has no light space after the last bar of its
  symbol. `std/barcode` requires one module of each quiet zone.

`ean13-5` and `upca-6` have much blur. The tests of ZXing do not require
them, and no reader of the table reads them.

The sets `falsepositives` and `falsepositives-2` have 47 pictures with no
symbol. At each of the four rotations, no scan module finds a symbol in
them.

## Tests

```sh
go test ./internal/testing/e2e/ -run 'TestAndroidScan'
```

- `rules_test.fern` checks the list, the rate of the detector for each
  thermal level, the place of the picture for each turn, and the corners
  that a finger takes and moves.
- `picture_test.fern` checks the colours of a frame, its turn, the outline
  of a symbol and the marks of the corners.
- `document_test.fern` checks the corners of an upright page for each
  turn, the flat page in grey and in colour, its small image, and the PDF
  file for each of the three tabs.
- `scanner_test.fern` runs the app on the simulator of `std/android/ui`.
  Its camera gives frames that the test draws: the symbols of each kind,
  and a page on a table.
- `emulator_check.py` runs the APK on an emulator with the emulated back
  camera.

The fingers of the simulator move the corners of a page in
`scanner_test.fern`.

The emulator check requires the frames in the app, their picture on the
screen and a read of the thermal status. For a document, it requires a
second start of the camera and an answer to `Add page`: a page, or the
corners of a frame with no page. `Use page` must then give a page, and
`Save PDF` must write the file. The back key must close the camera.

## What it does not have

- A picture that follows a phone that is upside down, or a tablet whose
  usual position is on its side.
- A read of the frame with no copy, and a picture that the GPU draws.
- The detector on a worker, so that a slow frame does not delay the screen.
- An emulator check that reads a symbol in the virtual scene of the
  emulator.
- The corners of a page that is not the last one.
- A page from a still picture of the full size of the sensor.
- Text that a person can select in the PDF file.
