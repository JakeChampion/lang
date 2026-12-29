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
| Find the page | 1.0 ms | 6.6 ms | A smaller picture, a blur, Canny edges, and the largest contour with four corners |
| Find the page, with the chroma | 1.4 ms | | The recipe reads only the luma |
| Make it flat | 0.7 ms | 0.7 ms | `warpPerspective` with `INTER_LINEAR` |
| Make it clean | 0.6 ms | 0.8 ms | A closing, a box blur and a division |
| Make the colours from the luma and the chroma | 0.2 ms | 0.2 ms | `cvtColor` from YCrCb to RGB |
| Make it clean in colour | 1.8 ms | 1.9 ms | The recipe of the clean step on three colours |

A page of 1042 by 725 pixels takes 1.2 ms, and 1.6 ms with the chroma.
Its other steps take 1.2 ms, 0.9 ms, 0.4 ms and 2.5 ms. OpenCV takes
7.3 ms, 1.2 ms, 1.1 ms, 0.4 ms and 4.9 ms for its five recipes.
OpenCV 5 is up to 1.1 times faster than `page.flatten` for the first page.
For the second page, the two times are equal to within 7% (#21245). A page on
its side takes 0.25 ms more for the first page.

`scripts/bench-page` makes these measures again: `bench/vision/page.fern`
draws the frames, and OpenCV reads the same pixels.

## The camera

For the codes, the app asks the camera for frames of 1280 by 720 pixels,
and takes the nearest size that the camera has. For a document it asks for
frames of 1920 by 1080 pixels, because the text of a page needs more
pixels than a code. A change of the tab starts the camera again. The detector reads the luma plane of a
frame, with no conversion. The detector of the page also reads the two
chroma planes, because paper and a table can have one brightness and two
colours. The picture on the screen is a smaller image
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
| EAN, UPC-A, UPC-E, Code 128, Code 39 | 459 | 349 | 339 | 339 | 402 | 387 |
| QR code | 179 | 162 | 165 | 157 | 31 | 32 |
| Data Matrix | 59 | 57 | 57 | 54 | 8 | 11 |
| Aztec Code | 39 | 39 | 39 | 22 | 14 | 24 |
| PDF417 | 58 | 54 | 54 | 58 | 69 | 1264 |

These are the numbers for each set.

| Set | Pictures | Fern | zxing-cpp | ZXing | Fern, ms | zxing-cpp, ms |
|---|---|---|---|---|---|---|
| `aztec-1` | 17 | 17 | 17 | 17 | 10.4 | 17.6 |
| `aztec-2` | 22 | 22 | 22 | 5 | 3.8 | 6.3 |
| `code128-1` | 7 | 6 | 7 | 7 | 7.7 | 10.2 |
| `code128-2` | 40 | 38 | 39 | 39 | 63.8 | 69.8 |
| `code128-3` | 2 | 2 | 2 | 2 | 0.9 | 0.9 |
| `code39-1` | 4 | 3 | 4 | 4 | 5.6 | 4.0 |
| `code39-2` | 2 | 1 | 2 | 2 | 1.6 | 0.8 |
| `code39-3` | 17 | 17 | 17 | 17 | 16.3 | 26.0 |
| `datamatrix-1` | 23 | 21 | 21 | 23 | 3.3 | 3.5 |
| `datamatrix-2` | 18 | 18 | 18 | 13 | 3.2 | 7.3 |
| `datamatrix-3` | 18 | 18 | 18 | 18 | 1.4 | 0.5 |
| `ean13-1` | 34 | 31 | 32 | 32 | 49.2 | 62.5 |
| `ean13-2` | 28 | 22 | 17 | 17 | 26.4 | 21.6 |
| `ean13-3` | 55 | 55 | 55 | 55 | 31.6 | 22.9 |
| `ean13-4` | 22 | 12 | 13 | 13 | 17.2 | 8.5 |
| `ean13-5` | 18 | 0 | 0 |  | 4.5 | 4.4 |
| `ean8-1` | 8 | 8 | 8 | 8 | 3.6 | 2.7 |
| `pdf417-1` | 14 | 12 | 14 | 14 | 19.2 | 462.8 |
| `pdf417-2` | 25 | 24 | 24 | 25 | 12.2 | 48.0 |
| `pdf417-3` | 19 | 18 | 16 | 19 | 37.9 | 753.4 |
| `qrcode-1` | 20 | 19 | 20 | 17 | 4.4 | 7.8 |
| `qrcode-2` | 35 | 31 | 31 | 32 | 7.1 | 8.7 |
| `qrcode-3` | 42 | 39 | 42 | 38 | 4.4 | 3.6 |
| `qrcode-4` | 48 | 39 | 38 | 36 | 5.0 | 3.5 |
| `qrcode-5` | 19 | 19 | 19 | 19 | 7.6 | 5.3 |
| `qrcode-6` | 15 | 15 | 15 | 15 | 2.1 | 2.8 |
| `upca-1` | 21 | 18 | 18 | 18 | 24.7 | 29.1 |
| `upca-2` | 52 | 33 | 35 | 36 | 37.3 | 23.5 |
| `upca-3` | 21 | 10 | 11 | 9 | 13.8 | 7.9 |
| `upca-4` | 19 | 14 | 11 | 11 | 28.3 | 31.4 |
| `upca-5` | 35 | 27 | 23 | 23 | 36.7 | 36.8 |
| `upca-6` | 19 | 0 | 0 |  | 4.8 | 4.5 |
| `upce-1` | 3 | 3 | 3 | 3 | 0.6 | 0.6 |
| `upce-2` | 41 | 39 | 35 | 35 | 21.9 | 15.4 |
| `upce-3` | 11 | 10 | 7 | 8 | 5.8 | 3.2 |

The scan modules are behind in these areas.

- PDF417: the scanner does not read a module of one pixel.
- Data Matrix: two pictures of `datamatrix-1` have a dark area around
  the symbol. `std/datamatrix/scan` requires a light quiet zone, as
  zxing-cpp does.
- QR code: for the small photographs of `qrcode-3` and `qrcode-4`, the
  scanner takes 1.2 and 1.4 times as long as zxing-cpp.
- One picture of `code39-2` has no light space after the last bar of its
  symbol. `std/barcode` requires one module of each quiet zone.

`ean13-5` and `upca-6` have much blur. The tests of ZXing do not require
them, and no reader of the table reads them.

The sets `falsepositives` and `falsepositives-2` have 47 pictures with no
symbol. At each of the four rotations, no scan module finds a symbol in
them.

## The page against SmartDoc

The test set of challenge 1 of the SmartDoc competition of ICDAR 2015 has
150 videos of a document on five backgrounds. It has the four corners of
the document in each frame. The score of a frame is the Jaccard index of
the competition, in the plane of the document: the area that the found
shape and the document share, divided by the area that the two cover. A
frame with no page has the score 0.

| Background | Frames | `page.find_color` | Frames with no page | `page.find` | Frames with no page | OpenCV recipe | LRDE |
|---|---|---|---|---|---|---|---|
| `background01` | 6180 | 0.9884 | 0 | 0.9626 | 113 | 0.0390 | 0.9869 |
| `background02` | 6011 | 0.9708 | 88 | 0.8614 | 685 | 0.0098 | 0.9775 |
| `background03` | 5952 | 0.9881 | 3 | 0.9876 | 12 | 0.8005 | 0.9889 |
| `background04` | 4169 | 0.9814 | 13 | 0.0161 | 4075 | 0.0069 | 0.9837 |
| `background05` | 2577 | 0.7817 | 88 | 0.1422 | 1638 | 0.0011 | 0.8613 |
| All | 24889 | 0.9615 | 192 | 0.7007 | 6523 | 0.2048 | 0.9716 |

`page.find_color` reads the luma and the two chroma planes of a frame, and
the app uses it. `page.find` reads only the luma. The OpenCV recipe is that
of the table of the steps. LRDE is the method that won the competition, and
its numbers are from table 1 of arXiv:2206.02136.

The tables of `background01`, `background02` and `background04` are almost
as light as the paper, but they have a different colour. Thus the chroma
shows the sides of the page there, and the luma does not. `background03`
has a dark table.

On `background05`, the page is on other sheets of paper. A cable, two pens
and an orange hide parts of its sides, and a magazine is near it. The second
search of `page.find_color` finds the page in most of these frames. The
limits of that search come from trials on frames of this set, so another set
can give a lower score.

The second search can also give a shape in a picture with no page. In 2011
parts of these frames that show only the table and the things on it,
`page.find_color` gives a shape 22 times. In 139 parts that show only the
inside of a page, it gives a shape 14 times. With the first search alone,
the counts are 13 and 1.

One call takes 1.9 ms to 2.0 ms for a picture that the first search
completes. It takes 14 ms for a picture of `background05`, which needs the
two searches. Four programs used the computer during this measure.

`scripts/bench-find DATASET` makes these measures again, with the set of
https://zenodo.org/records/1230218 in `DATASET`.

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

- A page on other sheets of paper, and a page below a pen or a cable
  (#21349).
- A picture that follows a phone that is upside down, or a tablet whose
  usual position is on its side.
- A read of the frame with no copy, and a picture that the GPU draws.
- The detector on a worker, so that a slow frame does not delay the screen.
- An emulator check that reads a symbol in the virtual scene of the
  emulator.
- The corners of a page that is not the last one.
- A page from a still picture of the full size of the sensor.
- Text that a person can select in the PDF file.
