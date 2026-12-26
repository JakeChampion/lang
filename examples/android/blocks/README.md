# Fern Blocks

Fern Blocks is a puzzle game with pieces that fall, for Android. It is a
NativeActivity with no Java code. It has the dot-matrix look of the other
Fern Android apps: a black background, white and grey dots, and red only
for what is live.

## How to play

- Tap PLAY on the title.
- Move a finger to the left or to the right to move the piece. The piece
  goes one column for each width of a block that the finger goes.
- Move a finger down to move the piece down. Each row gives 1 point.
- Tap the screen to turn the piece.
- The back key pauses the game. A tap resumes it. A second back key ends
  the game and keeps its score.

A piece falls into a well of 10 columns. The well has the rows that fill
the screen: from 14 to 24. An outline shows
where the piece comes to rest. A row with no gap goes away, and the rows
above it come down. The game ends when a new piece has no room at the top.

## The pieces

A piece has 3, 4 or 5 blocks. The pieces of 5 blocks come from level 4.
The bar at the top shows the next piece.

One piece in 9 has a red block: a bomb. When the row of a bomb goes away,
the row above it and the row below it go away too.

## The score

| Rows at the same time | Points |
|---|---|
| 1 | 100 |
| 2 | 300 |
| 3 | 500 |
| 4 | 800 |
| 5 or more | 400 more for each row |

The level multiplies these points. Each piece in a row that makes rows go
away adds 50 more points than the piece before it. Each 10 rows start the
next level, and the pieces fall faster.

## The settings and the best scores

The SETTINGS button on the title opens the page of the settings. A tap on
the SOUND row sets the sound on or off. The app keeps this value in the
file `settings` of its private directory. It keeps the 5 best scores in
the file `scores`. The title shows the table of scores.

## Where the code is

| File | What it does |
|---|---|
| `blocks.fern` | The rules: the well, the pieces, the bombs, the rows and the score. Every function is pure. |
| `ui.fern` | The layout and the look of the well and the title, and the launcher icon. It draws on a frame and does no other I/O. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behaviour of the app on its events: the finger, the back key, the frames of the display, the file of scores and the file of settings. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |
| `../arcade.fern` | The pages that the Fern games share: the table of scores, the settings, the pause and the end of a game. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. The Fern games make their sounds with it. |

## Build

```
fern -apk fern-blocks.apk examples/android/blocks/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `BLOCKS_ICON` set to the path of `icon.png`. With `BLOCKS_UI_PNG`
set to a directory, the test also writes each page there.
`control_test.fern` writes frames to the directory in `BLOCKS_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_blocks_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The title shows its PLAY button.
- The page of the settings sets the sound off and on.
- A tap starts a game, and the well shows.
- A tap turns the piece.
- A finger that moves down puts the piece at rest, and the next piece comes.
- The back key pauses the game, and a tap resumes it.
- A second back key on the pause ends the game and shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
