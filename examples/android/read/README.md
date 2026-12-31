# Fern Read

Fern Read is a reader of EPUB books and of PDF files for Android
(#20880). It is a NativeActivity. All of the work on a book is Fern code:
the archive, the XML, the style sheets, the line breaker, the fonts and
the pictures. All of the work on a PDF file is Fern code also. The app
uses no WebView.

| Step | Module |
|---|---|
| The files of the archive | `std/zip` |
| The package, the spine and the table of contents | `std/epub` |
| The style of each element | `std/css` |
| The blocks and the text of a document | `std/epub/flow` |
| The lines and the pages, and the places of a text on a page | `std/epub/page`, with `std/typeset` and `std/paragraph` |
| The hyphens | `std/hyphen` |
| The glyphs | `std/truetype` |
| The pictures | `std/png`, `std/jpeg`, `std/gif`, `std/webp` and `std/svg` |
| The objects, the pages and the outline of a PDF file | `std/pdf/read` |
| The picture of a page of a PDF file | `std/pdf/render` |
| The text of a page of a PDF file, for a voice and for a search | `std/pdf/text` |

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## Build it

```sh
fern -apk fern-read.apk examples/android/read/app.fern
adb install -r fern-read.apk
```

The app needs Android 8 or later, and no permission.

## Use it

The app starts with a short book that `sample.fern` makes. To read a
different book, open an EPUB file or a PDF file in a file manager and
select Fern Read. The app keeps the last file that it got, and it starts
with that file the next time.

- Touch the right side of the page for the next page, and the left side
  for the page before.
- Move a finger to the left or to the right to turn the page also.
- For a book whose pages go from right to left, the sides are the
  opposite. A Japanese book with vertical lines is such a book.
- On a keyboard, the arrow keys, Page Up, Page Down and the space bar
  turn the page.
- The volume down key turns to the next page, and the volume up key
  turns to the page before. The volume does not change.

Touch a link to go to its target in the book. The back key then comes
back to the page of the link. A browser shows a link to a web page.

Touch the middle of the page to show the bar. `A-` and `A+` change the
size of the text, from 80% to 200%. `Contents` shows the table of
contents, and a touch of an entry opens that part of the book. The back
key closes the table of contents or the bar, and then the app.

`Add a bookmark`, above the table of contents, sets a bookmark for the
open page. A page with a bookmark has a ribbon at its top right corner.
The bookmarks show above the table of contents with the first words of
their pages, and a touch of a bookmark opens its page. On a page with a
bookmark, the button is `Remove the bookmark`.

A comic or a book for children can have pages with a fixed layout. The
app shows such a page as the book gives it: on white paper, as large as
the column permits. The size of the text and the theme do not change it.

To select the text of a page, keep a finger on a word for half a second.
Then move the finger to the last word of the text, and lift it. A bar
shows with four buttons:

- `Copy` puts the text on the clipboard.
- `Note` keeps the text as a highlight, and shows a field for a note
  with the keyboard. The action key of the keyboard keeps the note. A
  highlight with a note has a line below its text.
- `Highlight` keeps the text with a colour behind it. The highlights
  show above the table of contents, after the bookmarks, and a touch of
  a highlight opens its page. A highlight with a note shows its note
  there.
- `Done` closes the selection. So does a touch of the page.

A long touch of a highlight selects all of it. The bar then shows the
note of the highlight, `Note` changes that note, and `Remove` removes
the highlight.

An accessibility service, such as TalkBack, reads the text of the page,
one paragraph at a time. Below the text, it finds the name of the part
of the book with the number of the page. Two buttons there turn the
page. The buttons of the bar and the entries of the table of contents
have names also.

`Read` in the bar starts a voice that reads the book from the top of
the page. It reads one sentence at a time, and that sentence has a
colour behind it. A full stop after a title such as `Dr` does not end a
sentence.

The voice turns the pages, and it stops at the end of the book. `Stop` in
the bar stops it. The button shows only when the device has a speech
engine. The voice reads each sentence in the language that the book
gives for it, when the engine has that language. If not, it reads in
the language of the device.

`Find` in the bar shows the bar of a search and the keyboard of the
system. Type a text, and touch the search key of the keyboard. The app
goes to the first page with that text, from the open page. Each place of
the text on the page has a colour.

`>` goes to the next page with the text, and `<` goes to the page before
with it. The line below the page tells when no more pages have the text.
The pages that you turn to show the places of the text also. `Done` and
the back key close the search. The keys of a hardware keyboard type in
the field also, and the Enter key starts the search.

- A letter of ASCII is equal to its other case. Each other character
  must be the same.
- The end of a line is equal to a space.
- A text that starts in one paragraph of a book and ends in the next
  paragraph is not found.

The app has dark paper when the system uses the dark theme. Text with a
dark colour then shows in the light ink of the app. The button at the left
of `Add a bookmark` changes the theme. `Auto` is the theme of the system.
`Light` and `Dark` keep one theme at all times. The app saves this choice
for all the documents.

The line below the page shows the title of the part of the book. It
shows also the number of the page and the count of the pages of the
document. The app saves the place and the size of the text at each turn
of a page. A new size of the text or of the window keeps the first words
of the page on the page.

The app saves the place, the bookmarks, the highlights and the notes of
each of the last 64 documents that you read. A document that you open again
starts at its place. A bookmark of a book is a place in the text, so it
stays with its words when the size of the text changes. A highlight is a
range of the text in the same way.

The app breaks a word at the end of a line with a hyphen. It has the
patterns of ten languages: Danish, Dutch, English, French, German,
Italian, Polish, Portuguese, Spanish and Ukrainian. English has the
patterns of the United States, and those of Great Britain for a region
that uses them. The app reads the patterns of a language when a document
of the book has text in it.

The language of a document that gives none is the language of the book.
The style of a book can stop the hyphens.

### A PDF file

A page of a PDF file has the width of the column. A page that then is up
to one third longer than the column shows whole. The outline of the file is
the table of contents, and the line below the page shows the number of
the page in the file.

- A turn of a page that is longer than the column shows its next part,
  and then the next page. A finger that moves up or down moves the page
  also.
- `A-` and `A+` change the size of the page, from 80% to 200%. A finger
  moves a page that is wider than the column in each direction. Such a
  page turns with a touch of its sides and with the keys.
- The app saves the page and the size, as it does for a book.

An encrypted file that does not open with the empty password shows a
field for its password. `Open` and the action key of the keyboard open
the file. The field shows a dot for each character. The back key closes
the field, and a touch of the page shows it again. The app does not save
the password, so it asks again at its next start.
- A touch of a link goes to its page, and the back key comes back. A
  browser shows a link to a web page.

A search finds the text of the pages of the file. A word that a line
breaks with a hyphen is two words for the search.

The voice reads the text of each page, and it goes over a page with no
text. It reads in the language that the catalog of the file gives. The sentence that the voice reads has a colour over it. An
accessibility service reads the same text in passages, and each passage
has the rectangle of its lines that show. A page of a PDF file has its
own colours in the dark theme.

A worker process makes the picture and the text of each page, so a page
with much work does not stop the app. The same worker looks for the
page of a search. The app waits 250 milliseconds for
the worker. After that time it shows a white page of the correct size,
and the picture comes when the worker gives it. A turn to a different
page stops the work on the page before. The voice waits for the text of
its page.

Many PDF files do not hold the font programs of their fonts. The text of
such a font shows in the serif, sans-serif and monospace fonts of the
system. The widths of the glyphs are the widths that the file gives, or
the widths of the 14 standard fonts of PDF.

## What it has

| File | Contents |
|---|---|
| `book.fern` | The reader of a book. It makes the pages of one document of the spine for a size of the page, and it keeps the place. It looks for the text of a search in the documents of the book, and it gives the word at a place of a page. |
| `pdfbook.fern` | The reader of a PDF file. Its worker makes the picture of one page for the size of the column, and the text of that page. It looks for the page of a search also, and it gives the words of a page for a selection. It keeps the place on the page. |
| `doc.fern` | The document that the app shows: a book or a PDF file. The first bytes of a file tell which it is. |
| `paint.fern` | The painter. It draws the glyphs, the lines, the rules and the pictures of a page on a frame. |
| `shelf.fern` | The text that the app saves: the size of the text, the theme, and the place, the bookmarks, the highlights and the notes of each document. |
| `control.fern` | The behaviour of the app on its events, with each call of the device in a `Device`. |
| `app.fern` | The activity. It gives `control.fern` the device of the phone: the window, the fonts of the system, the intent and the files. |
| `sample.fern` | The book that the app starts with: three chapters, a style sheet, a table of contents and a picture. |
| `fixture.fern` | A PDF file of four pages with an outline and links, a file with a page of much work, and a file whose page has a unit of two points, for the tests. |
| `world.fern` | Four short books for the tests: in Arabic, in Hebrew, in Hindi, and in Japanese with vertical lines. |
| `world_fonts.fern` | A part of a Noto font for each of those books. `scripts/gen-read-world-fonts.py` writes this file. The fonts have the SIL Open Font License 1.1, and each part keeps the notice and the license of its font. |

`book.fern` reads one document of the spine at a time. `book.open` gives
a `Reading` at the first page. `next` and `previous` turn the page. At the
end of a document they go to the next document or to the document before.
`resized` makes the pages again for a new size. It shows the page that
has the place of the reader.

`mark` and `at_mark` save and restore a place, and `at_entry` goes to an
entry of the table of contents.

`searched` gives the reader a query and a direction. The reader goes to
the nearest page of the open document that has the query. When the open
document has no such page, `seeks` is true. Each call of `sought` then
reads the text of one more document. The reader makes the pages only of
a document that has the query, so the app does not stop for a long
book.

`found` gives the rectangles of the places on the open page, from
`boxes` of `std/epub/page`. `missed` tells that the search found no
page.

The text shows in the fonts of the book. An `@font-face` rule of a
style sheet names a font file of the book: an OpenType font, or a WOFF
file or a WOFF2 file of one. The reader reads a font file one time, when
the first document that names it opens. Text with a different family
shows in the serif, sans-serif and monospace fonts of the system.

A family of a book can have a font file for each part of the characters,
with `unicode-range`. A variable font can have all the weights of its
family. The reader then makes a face for each weight of the text. Each
document of the book has only the font faces of its own style sheets.

```fern
import "./book";

let reader = book.open(bytes, fonts, book.View { width: 360.0, height: 640.0 })?;
let after = reader.next();
```

The painter keeps the bitmap of each glyph that it drew, for each quarter
of a pixel of the pen. It keeps also each picture at the size of the
page, while the pictures have the bytes of 4 frames at most. One painter
is for one document at one size.

A chapter holds the file of each picture and the size of its image. The
painter reads the pixels when it draws the picture for the first time. A
JPEG file gives its pixels at the smallest of its sizes that is not
smaller than the picture on the page.

`pdfbook.open` gives a `Reading` at the first page of a PDF file, and
`pdfbook.open_with` takes the password of an encrypted file. The
reader has a service of `std/worker`. The worker holds the file, and the
fonts that `std/pdf/render` and `std/pdf/text` read for the pages before.
For each page, the reader sends its place on the page and the size of
the column. The worker gives the pixels of the picture, and then the
passages of the text with the rectangle of each of their lines. The
rectangles of the places of the query come last.

`std/pdf/render` makes a picture of 16777216 pixels at most. For a
page whose picture is larger at the size that the person set, the
worker makes a rectangle of the picture with `render.section`. The
rectangle has two times the width and three times the height of the
column, with the column in its centre. When the column leaves the
rectangle, the reader asks for the picture of a new rectangle and for no
other part. The pixels that the reader does not have are white before
that picture comes.

The last part of a page is its text with the rectangle of each word.
`word_at` gives the word at a pixel of the column. `rects_of` and
`text_of` give the rectangles and the text of a range of the text. A
highlight of a PDF file is such a range of the text of one page.

`searched` gives the reader a query and a direction. The worker reads
the text of each page from the first page of the search. It gives
the number of the first page with the query. The parts of that page
follow. `found` gives the rectangles of the places that show, and
`missed` tells that the search found no page.

`spares` has the fonts for the text of a font with no font program in
the file. `doc.open` makes them from the fonts of a book.

The last argument of `pdfbook.open` is the time in milliseconds that
each turn waits for the worker. `busy` is true while the worker is at
work on the open page, and `settled` takes what the worker gave. The app
calls `settled` at each `Tick` of `android.run` while the reader is
busy. `closed` stops the worker. An engine with no processes makes each
page at its request.

```fern
import "./pdfbook";

let reader = pdfbook.open(bytes, spares, pdfbook.Room { width: 632, height: 1164, zoom: 100 }, 250)?;
let after = reader.next().settled(-1);
```

`control.fern` holds a `doc.Reading`. A function of the app that changes
the document moves it out of the app, and puts the new document in.

`shelf.fern` reads and writes the saved text. The text has one record on
each line: the size of the text, the theme, and then the identifier, the place,
the bookmarks, the highlights and the notes of each document. `shelf.parse` gives
an empty shelf for a text that the module did not write.

`word_at` of `book.fern` gives the range of the word at a place of the
page. `boxes_of` gives the rectangles of a range on the page, and
`text_of` gives its text. A `book.Range` is in one document of the
spine, and it can go across pages.

The tests of each part run on the host. `world_test.fern` compares a page
of a book in five languages with a picture of the page, as text. `control_test.fern` runs the app
on a device with a frame in memory. `emulator_check.py` runs the APK on
an emulator.

## Speed

The app puts one chapter on pages at a time. `scripts/bench-css` measures
`std/epub/page` on a novel that is one document: 532090 words in 3.0 MB,
which is 40 chapters of 180 paragraphs. Each time is the least of 12
runs on one x86-64 host on 2026-12-28, with `-O`.

| Pages | Work | Milliseconds |
|---|---|---|
| 1447 pages of 480 by 800 CSS pixels | The first layout | 319 |
| 2085 pages of 400 by 667 CSS pixels | The layout for the new size | 106 |

One run of the two layouts needs 263 MB of memory at most. The
documentation of `std/epub/page` has the time of each step.

The next table has the time to paint one page of a PDF file.
`scripts/bench-pdf-render` makes the files. Each page is A4 at 1083 by
1533 pixels, which is the width of the screen of a usual phone. The time
is the least of 12 runs on one x86-64 host on 2026-12-31, with `-O`,
divided by the count of the pages. It includes the open of the file.

| Page | Milliseconds |
|---|---|
| 50 lines of words in a TrueType font | 2.7 |
| Fills with two patterns of tiles | 6.0 |
| One scan of 2480 by 3508 samples, with Flate data | 9.0 |
| 400 shapes with an alpha and with dashes | 12.1 |
| The same scan, as a JPEG file | 17.0 |
| 60 lines of 80 glyphs of Type 3 fonts | 23.6 |
| A pattern and two shadings, one of them in a clip | 48.9 |

## Hostile files

A book and a PDF file can come from any app, so the readers of the files
get hostile data. The nightly run of the repository gives each fuzz target
20 minutes, and it keeps the corpus for the next night. The table has the
full nights up to 2026-12-30.

| Reader | Nights | Hours |
|---|---|---|
| `std/zip` and `std/truetype` | 47 | 15.7 for each |
| `std/jpeg` | 53 | 17.7 |
| `std/png` | 8 | 2.7 |
| `std/pdf/read` | 4 | 1.3 |
| `std/xml`, `std/woff` and `std/typeset` | 3 | 1 for each |
| `std/epub/flow` and `std/epub/page` | 2 | 0.7 for each |
| `std/css` | 1 | 0.3 |

`std/svg`, `std/pdf/render`, `std/jbig2`, `std/jpeg2000` and `std/icc`
have targets also, and they had no full night at that date.
[FUZZING-AUDIT.md](../../../docs/security/FUZZING-AUDIT.md) has the first
run of each target.

## What it does not have

- The patterns for hyphens of more languages.
- The filters of an SVG picture, and its text on a path.
- The frames of an animated GIF or WebP picture after the first frame.
- For a page with a fixed layout: a part that turns, a picture behind a
  box, and two pages side by side.
- For a PDF file: the text of a composite font that the file does not
  hold and gives no characters for.
  The parts of PDF that `std/pdf/render` does not draw are in its
  documentation.
