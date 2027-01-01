# Terminal

Fern Terminal is a terminal emulator for Android. It runs the shell of the
phone, `/system/bin/sh`, on a pseudo-terminal. It is a NativeActivity with
no Java code of its own.

```sh
fern -apk fern-terminal.apk examples/android/terminal/app.fern
adb install fern-terminal.apk
```

Tap the screen to show the soft keyboard. Move a finger up or down to read
the scrollback. A hardware keyboard works also, with Ctrl and Alt. The back
key puts the app in the background, and the shell continues to run while
Android keeps the process.

The parts are the parser of escape sequences, the screen, the bytes of the
input, and a session that runs a program on a pseudo-terminal. They are
also the painter and the behaviour of the app on its events. The tests of
each part run on the host.
[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## What it has

| File | Contents |
|---|---|
| `vt.fern` | The parser. It reads bytes and gives actions: print, execute, ESC, CSI, OSC and DCS. |
| `grid.fern` | The screen. It does the actions on the cells, the cursor, the modes and the scrollback. |
| `cell.fern` | The four words of a cell: the character, the colours, the attributes and the link. |
| `width.fern` | The number of cells of a character: 0, 1 or 2. |
| `scrollback.fern` | The lines that left the top of the primary screen. |
| `term.fern` | The parser and the screen as one value, with `feed` and `resize`. |
| `input.fern` | The bytes that the terminal sends to the program for a key, a character, a mouse event and a paste. |
| `session.fern` | A program on a pseudo-terminal, and the terminal that shows its output. |
| `view.fern` | The screen as lists that a painter draws, and the colours of a theme. |
| `paint.fern` | The painter. It draws the lists of a view and the cursor on a frame. |
| `keys.fern` | The bytes for a key of Android, and for a change of the text of the soft keyboard. |
| `control.fern` | The behaviour of the app on its events, with each call of the device in a `Device`. |
| `app.fern` | The activity. It gives `control.fern` the device of the phone. |
| `throughput.fern` | The measurement of [Throughput](#throughput). |

A caller makes a terminal, gives it each chunk that the program writes, and
reads the screen:

```fern
import "./term";

let t = term.new(24, 80, 100000);
t = t.feed(chunk);
```

`t.screen.word(y, x, k)` is the word `k` of the cell at the row `y` and the
column `x`. `t.screen.damaged(y)` tells that the cells of the row `y`
changed, and `shown` clears the flags. A scroll moves rows and damages only
the row that comes in. `t.screen.places()` gives the place of each row, which
a scroll does not change. `t.screen.out` holds the replies for the program,
and `flushed` clears them. `t.screen.clips` holds the clipboard requests,
and `answered` clears them.

### The parser

The parser is the state machine of Paul Williams for DEC terminals, with
UTF-8 in the ground state. A chunk can end at any byte: in a character, in
an escape sequence or in a string.

- A run of printable ASCII bytes is one action, which names its bytes in the
  chunk.
- A byte sequence that is not correct UTF-8 gives U+FFFD. The parser reads
  the byte that stopped the sequence again.
- A C1 control as a character (U+0080 to U+009F) does nothing. A byte from
  0x80 to 0x9F that is not part of a character is not correct UTF-8.
- BEL or `ESC \` ends a string. CAN, SUB, or ESC with a different byte after
  it drops the string.
- A sequence has at most 32 parameters, and the parser drops the others. A
  number is 65535 at most. A string has at most 1 MiB, and the parser drops
  a string that is longer.
- A sub-parameter comes after a colon, as in `38:2::255:0:0`.

### The screen

A cell is four 32-bit words in one flat array. A scroll moves the numbers of
the rows and no cell.

A wide character has two cells. A combining mark, a variation selector, a
skin tone and the characters around a zero width joiner join the cell before
them. Two regional indicators are one flag.

The width data is that of `std/unicode`: the `Extend`, `ZWJ` and
`Emoji_Presentation` properties, and the wide and the fullwidth ranges of
East_Asian_Width. A terminal reads the width of a character from a table of
two levels that it makes from them.

The scrollback keeps the lines that leave the top of the primary screen. Each
line has a number, and `next` is the number of the next line. The scrollback
drops its oldest line when it is full. The alternate screen gives it no
line. A scroll region that does not start at the first row gives it no line.

A new size keeps the text, but it does not join the rows of a long line
again.

### The input

`input.fern` gives the bytes that the terminal writes to the pseudo-terminal.
Each function takes the modes of the screen, `t.screen.modes`. The sequences
are those of xterm.

```fern
import "./input";

let up = input.key(input.Up, input.CTRL, t.screen.modes);
let typed = input.character(0x63, input.CTRL);
let text = input.paste(clip, t.screen.modes);
```

- `key` is for a key that has no character: the arrows, Home, End, Insert,
  Delete, Page Up, Page Down, Enter, Tab, Backspace, Escape, and F1 to F12.
  A modifier adds a parameter, as in `ESC [ 1 ; 5 A` for Ctrl and Up. With
  DECCKM, an arrow, Home or End with no modifier starts with `ESC O`.

- `character` is for a typed character. Ctrl makes a control character from
  a letter and from some other characters. Alt sends ESC first.

- `keypad` is for a key of the numeric keypad. With DECKPAM it sends `ESC O`
  and a letter.

- `paste` puts the text between `ESC [ 200 ~` and `ESC [ 201 ~` when the
  mode 2004 is on, and removes each ESC from the text. Without the mode,
  each end of a line becomes CR.

- `mouse` gives the report of a press, a release, a motion or a wheel step.
  The modes 1000, 1002 and 1003 select the events that have a report. The
  mode 1006 selects the form `ESC [ < b ; x ; y M`. The other form cannot
  hold a column or a row above 223, and such an event has no report.

The caller reports a motion only when the cell under the pointer changes.

### The session

`session.fern` starts a program on a pseudo-terminal of `std/pty`, and holds
the terminal that shows its output.

```fern
import "std/poll";
import "./input";
import "./session";

let s = session.open("/system/bin/sh", [], 24, 80, 100000)?;
while !s.ended && poll.wait([s.fd()], -1) == 0 {
  s = s.read(65536);
}
```

`read` gives the next output of the program to the terminal. It then writes
the replies of the terminal to the program, for example the cursor position.
`ended` is true after the end of the output.

`write` sends the bytes of `input.fern` to the program. `resize` gives the
terminal and the pseudo-terminal a new size, and the program gets `SIGWINCH`.

`finish` closes the pseudo-terminal and waits for the program. Its result is
the exit status of the program: the exit code, or 128 and the number of the
signal that stopped the program. A program that still runs gets `SIGHUP`.
After the end of the output, `finish` waits first, because a program closes
its terminal a moment before it exits.

`reap` asks for the exit status and does not wait. `status` has the result
after the program stopped. A caller with an event loop uses `reap`, because
a program can close its terminal and continue to run. `note` writes a text
on the screen, and the program does not get that text.

The tests run `sh`, `cat` and `sleep` of the host. The app uses the same
module with the shell of the device.

### The view

`view.fern` reads the cells of the screen into lists for a painter. A
painter does not read a cell. It asks the screen only for the text of a
character.

```fern
import "./view";

let theme = view.theme();
let v = view.new();
v = v.update(s.term.screen, theme, 0);
```

`v.row(y)` has four lists for the row `y`:

| List | Contents |
|---|---|
| `fills` | The runs of cells with a background colour that is not the colour of the theme. |
| `glyphs` | The column, the character, the colour and the style of each cell with a character. A space has no entry. |
| `under` | The runs of cells with a line under them. |
| `strike` | The runs of cells with a line through them. |

A colour is 24 bits of red, green and blue. The view finds it from the
theme, the palette of 256 colours, and the inverse and faint attributes.

`update` reads only the rows that changed since the screen was last shown.
`v.rows` has the lists at the place of each row, and `v.places[y]` is the
place of the row `y`. `changed` tells for each place that `update` read the
row there.

The third argument is the number of lines of the scrollback above
the screen. When that number changes, the rows move, and `update` reads
only the rows that come in. `update` reads each row after a new size and
after a change between the two screens.

New output goes below the lines of the scrollback in view. The app adds the
number of new lines to that third argument, so these lines stay at their rows.
When no row and no cursor changed, the app does not draw on the window.

`view.cursor` gives the column, the row and the shape of the cursor. The
cursor is not shown when the program hid it, or when the lines of the
scrollback moved its row out of the view.

### The painter

`paint.fern` draws a view on a picture, which is a frame of `std/android/draw`. The fonts come
from `std/android/text`.

```fern
import "./paint";

let p = paint.new(fonts, 28, find);
let (rows, cols) = p.size(frame.width, frame.height);
p = p.paint(picture, s.term.screen, theme, v, view.cursor(s.term.screen, 0), 0, 0, false);
p.show(frame, picture, v, 0);
```

A cell has the width of a digit of the regular face and the height of a
line. `size` gives the number of rows and of columns that a frame has room
for.

`paint` draws only the rows that `update` read. It draws also the row that
the cursor left and the row that the cursor came to. Thus, the caller
keeps the picture from one call to the next. With `true` as the last
argument, `paint` draws each row.

The picture has each row at its place, and not in the order of the screen. A
scroll thus draws only the row that comes in. `show` copies the picture to
the frame of the window with the rows in the order of the screen.

`find` gives the font files for a character that the fonts do not have, as
`text.system_fallbacks` does on a device. The painter asks one time for
each such character.

A block cursor fills its cell, and the character in it has the background
colour of the theme. The other shapes are a line at the bottom of the cell
and a bar at its left.

With `TERMINAL_PAINT_PNG` set to a directory, `paint_test.fern` writes its
frames there as PNG files.

### The keys

`keys.fern` gives the bytes for the input of Android.

```fern
import "./keys";

let bytes = keys.down(code, meta, typed, s.term.screen.modes);
let more = keys.edit(before, after, s.term.screen.modes);
```

`down` is for a key that goes down. `code` and `meta` are the key code and
the `META_` bits of the key event. `typed` is the character that the key
types with no Ctrl and no Alt, from `android.key_character`.

The arrows, the function keys and the keys of the numeric keypad give the
sequences of `input.key`. With Num Lock on, a key of the keypad types its
character.

`edit` is for the soft keyboard, which gives the full text of its field
after each change. `edit` compares the text with the text before the
change. It gives one Backspace for each character that the person deleted,
and then the characters that the person typed. A line feed in the text is
the Enter key.

### The control

`control.fern` has the behaviour of the app. `step` takes the app and one
event of `std/android`, and gives the app after the event:

```fern
import "./control";

let app = control.new(device, painter);
app = control.step(app, event);
let wait = control.timeout(app);
```

Each call that needs the phone is a field of `Device`. Examples are the
frame of the window, the start of the session, the request for a frame and
the soft keyboard. The tests give a `Device` with a frame in memory and a
shell of the host.

| Event | Behaviour |
|---|---|
| `WindowCreated`, `WindowResized`, `Insets` | The terminal gets the rows and the columns of the window without its insets. The first such event starts the session. |
| `Ready` | The app reads the output of the program and asks for one frame. |
| `Vsync` | The app draws the rows that changed on a picture, and shows the picture on the window. |
| `Key` | The program gets the bytes of `keys.down`. The back key puts the app in the background. |
| `Text`, `TextAction` | The program gets the bytes of `keys.edit`, and the Enter key for the action key. |
| `Touch` | A finger that moves up or down moves the text through the scrollback. A tap shows the soft keyboard. |
| `Tick` | The app asks if a program that closed its terminal stopped. |

The field of the soft keyboard has one space between two changes. Thus,
the keyboard can delete a character when the person typed none, and the
app sees the change.

After the program stopped, the screen tells the exit status. The Enter key,
the action key and the back key then end the activity. `timeout` is the
time to the next `Tick` that the app needs: 50 milliseconds while a program
that closed its terminal still runs, and no `Tick` at all other times.

With `TERMINAL_CONTROL_PNG` set to a directory, `control_test.fern` writes
the last frame of each test there as a PNG file.

### The activity

`app.fern` gives `control.fern` the device of the phone. The loop of
`std/android` watches the descriptor of the session, and gives a `Ready`
event when the shell wrote.

The shell starts in the data directory of the app. It gets these variables,
and the other variables of the app process:

| Variable | Value |
|---|---|
| `TERM` | `xterm-256color` |
| `COLORTERM` | `truecolor` |
| `HOME` | The data directory of the app |
| `TMPDIR` | The cache directory of the app |

The font is the `monospace` family of the device, at 13 scale-independent
pixels. Thus, the text follows the font size of the settings of the
person. A character that the font does not have comes from the fallback
fonts of the system.

## Sequences

The tests in `vt_test.fern` and `grid_test.fern` check each row that shows
"Yes".

| Sequence | Name | Supported |
|---|---|---|
| Printable text, UTF-8 | | Yes, with autowrap and the pending wrap |
| `BEL` | | Yes: `bells` counts them |
| `BS`, `HT`, `LF`, `VT`, `FF`, `CR` | | Yes |
| `SO`, `SI` | Shift to G1, to G0 | Yes |
| `ESC ( 0`, `ESC ) 0`, `ESC ( B`, `ESC ) B` | DEC special graphics, ASCII | Yes |
| `ESC 7`, `ESC 8` | DECSC, DECRC | Yes |
| `ESC D`, `ESC E`, `ESC M` | IND, NEL, RI | Yes |
| `ESC H` | HTS | Yes |
| `ESC c` | RIS | Yes: it clears the scrollback also |
| `ESC =`, `ESC >` | DECKPAM, DECKPNM | Yes: `input.keypad` reads the mode |
| `ESC # 8` | DECALN | Yes |
| `CSI A`, `B`, `C`, `D`, `E`, `F` | CUU, CUD, CUF, CUB, CNL, CPL | Yes |
| `CSI G`, `` CSI ` ``, `CSI d`, `CSI H`, `CSI f` | CHA, HPA, VPA, CUP, HVP | Yes |
| `CSI a`, `CSI e` | HPR, VPR | Yes |
| `CSI I`, `CSI Z` | CHT, CBT | Yes |
| `CSI J` | ED 0, 1, 2 and 3 | Yes: ED 3 clears the scrollback |
| `CSI K` | EL 0, 1 and 2 | Yes |
| `CSI X` | ECH | Yes |
| `CSI @`, `CSI P` | ICH, DCH | Yes |
| `CSI L`, `CSI M` | IL, DL | Yes |
| `CSI S`, `CSI T` | SU, SD | Yes |
| `CSI r` | DECSTBM | Yes |
| `CSI b` | REP | Yes |
| `CSI g` | TBC 0 and 3 | Yes |
| `CSI s`, `CSI u` | Save and restore the cursor | Yes |
| `CSI m` | SGR 0, 1, 2, 3, 4, 7, 9, 21 to 24, 27, 29 | Yes |
| `CSI m` | SGR 30 to 37, 39, 40 to 47, 49, 90 to 97, 100 to 107 | Yes |
| `CSI m` | SGR 38 and 48 with `5;n`, `2;r;g;b`, `5:n`, `2::r:g:b` and `2:r:g:b` | Yes |
| `CSI m` | SGR 58 | Read and ignored |
| `CSI m` | SGR 5, 6, 8, 53, and `4:n` underline styles | Not yet: `4:n` is a plain underline |
| `CSI 5 n`, `CSI 6 n`, `CSI ? 6 n` | DSR | Yes |
| `CSI c`, `CSI > c` | DA1, DA2 | Yes: `ESC [ ? 62 ; 22 c` and `ESC [ > 1 ; 10 ; 0 c` |
| `CSI ! p` | DECSTR | Yes |
| `CSI SP q` | DECSCUSR | Yes: the shape is a number for the caller |
| `CSI ? 1 h` | DECCKM | Yes: `input.key` reads the mode |
| `CSI ? 6 h`, `CSI ? 7 h` | DECOM, DECAWM | Yes |
| `CSI ? 25 h` | DECTCEM | Yes: a flag for the caller |
| `CSI ? 47 h`, `? 1047 h`, `? 1048 h`, `? 1049 h` | Alternate screen, cursor | Yes |
| `CSI ? 1000 h`, `? 1002 h`, `? 1003 h`, `? 1006 h` | Mouse modes | Yes: `input.mouse` reads the modes |
| `CSI ? 2004 h` | Bracketed paste | Yes: `input.paste` reads the mode |
| `CSI ? 1004 h`, `? 2026 h`, `? 2027 h` | Focus, synchronized output, grapheme clusters | Not yet |
| `CSI 4 h` | IRM | Not yet |
| `CSI ? 5 h`, `CSI ? 12 h` | DECSCNM, cursor blink | Not yet |
| `CSI $ p` | DECRQM | Not yet |
| `CSI ? J`, `CSI ? K`, `CSI " q` | DECSED, DECSEL, DECSCA | Not yet |
| `CSI t` | Window operations | Not yet |
| `CSI > u`, `CSI = u` | Kitty keyboard protocol | Not yet |
| `OSC 0`, `OSC 2` | Title | Yes |
| `OSC 8` | Hyperlink | Yes: the cell has the number of the link |
| `OSC 52` | Clipboard | The caller gets the request. The terminal does not read or write a clipboard. |
| `OSC 4`, `10`, `11`, `12`, `104`, `110`, `111`, `112` | Colours of the palette | Not yet |
| `OSC 7`, `OSC 133` | Directory, shell marks | Not yet |
| `DCS`, `SOS`, `PM`, `APC` | | The parser reads them, and the screen ignores them. No Sixel and no DECRQSS. |

## What it does not have

- A service that keeps the session when Android stops the activity, and
  its notification.
- More than one session.
- The clipboard, and the mouse reports for a touch.
- A row of keys for Ctrl, Alt, Esc, Tab and the arrows on the screen.
- The focus reports of the mode 1004, and the Kitty keyboard protocol.
- The selection and the copy of text.
- The join of the rows of a long line at a new width. A row that is too long
  for the new width loses its end.
- The removal of old entries from the cluster table and the link table. Each
  table stops at 65,536 entries, and RIS clears it. After that, a new mark
  does not join its cell and new text has no link.
- A smaller form of the scrollback. A cell of a line uses 16 bytes.

## Tests

`go test ./internal/testing/e2e/ -run TestAndroidTerminal` builds each suite
for the host and runs it, and builds the APK. One suite also runs alone:

```sh
fern -o grid_test examples/android/terminal/grid_test.fern
(cd examples/android/terminal && ../../../grid_test)
```

`emulator_check.py` drives the APK on a device or an emulator, and CI runs
it. It types commands with key events. It requires their effect, the
environment of the shell, the interrupt key, the text on the screen, and the
exit status of the shell.

Two tests use random input. The first test sends the same bytes three
times: as one chunk, one byte at a time, and in chunks of random sizes. Each
time, the terminal gets a new size at two points. The three screens must be
the same.

The second test checks the cells after each chunk:

- The cursor is on the screen.
- A wide character has its two halves.
- A cell names a cluster and a link that are in their tables.
- An erased cell has no attribute and no link.

## Throughput

`throughput.fern` sends five types of output through one terminal. The
terminal has 50 rows, 132 columns and a scrollback of 100,000 lines. The
program sends chunks of 64 KiB and clears the damage flags after each chunk.
It first sends 32 MiB that it does not measure, so that the scrollback is
full.

```sh
fern -o throughput examples/android/terminal/throughput.fern
./throughput 100
```

These are the numbers of three runs of that command on 2026-12-21. One MB
is 1,048,576 bytes. The compiler was the commit `91e78d96` of `main`.

The machine was a cloud container with Linux 6.18 on x86-64. It had 4 cores
of an Intel Xeon at 2.3 GHz and 15 GB of memory. The load average was
below 1 during the runs.

| Output | What it is | MB/s, three runs | Allocations for each MB |
|---|---|---|---|
| `plain` | Lines of ASCII words, as in a log file | 103.5, 103.1, 102.3 | 0.0 |
| `coloured` | The same words with an SGR sequence before each word | 71.8, 69.3, 71.8 | 0.0 |
| `unicode` | Accents, wide characters, marks that join, and emoji | 41.1, 41.3, 40.4 | 23,901.9 |
| `screen` | Cursor addresses, erases and short text on the alternate screen | 71.7, 72.2, 72.1 | 0.2 |
| `mixed` | `plain`, `coloured` and `unicode` in turn | 61.8, 61.3, 58.8 | 7,962.9 |

The numbers are for this parser and this screen only. They include no
pseudo-terminal and no code that draws. No other terminal ran on this
machine, so there is no comparison.

The allocations of `unicode` come from the lookup of a cluster in a `Map`:
each `get` that finds its key makes one allocation.
