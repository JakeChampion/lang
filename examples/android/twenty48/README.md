# Fern 2048

Fern 2048 is the number game 2048 for Android. It is a NativeActivity with
no Java code. It has the dot-matrix look of the other Fern Android apps. The tiles go from grey to
white, then to orange, and the tile 2048 is red. Each larger tile has its own
color.

## How to play

- Choose a board on the title, then tap PLAY.
- Swipe up, down, left or right. Each tile goes as far as it can.
- Turn the finger before you lift it to make one more move.
- Make the tile 2048. Then tap GO ON to make larger tiles.
- Tap UNDO to go back one move. The app keeps the last 10 moves.
- Tap NEW two times to start a new game.

The arrow keys of a keyboard also move the tiles.

| Board | What it is |
|---|---|
| 3X3 | A board of 3 by 3. The goal is the tile 256. |
| 4X4 | The usual board. |
| 5X5 | A board of 5 by 5. |
| DAILY | A board of 4 by 4 that is the same on each phone for one day. The same moves give the same new tiles. You can play it again on that day. |

Each board keeps its own game and its own best scores. A new day ends the game
of the day before. But a game on the screen goes on until you leave it.

Two equal tiles that meet become one tile of their sum, and the sum is
added to the score. A tile merges one time at most in a move. Each move
adds a new tile: one of 10 is a 4, and each other one is a 2. The game ends
when no tile can move. Then a card shows UNDO and END.

The score of a move shows above the score. A merge gives the short vibration
of a key. The settings of the phone can turn that vibration off.

STATS shows the games, the games that made the goal, the largest tile and the
moves. A game with no score does not count.

An accessibility service, such as TalkBack, reads the scores, each row of the
board and the buttons. It takes the swipes of the finger. Thus the app gives
it four buttons below the board that move the tiles.

An undo gives the same board, and the same move then gives the same new
tile.

## What the app keeps

The app writes these files to its private directory. It writes a second
file and then gives it the name. Thus a stop of the app does not lose a game.

| File | What it has |
|---|---|
| `game` | The board, the score and the last 10 moves. The app writes it after each move, and the next start continues the game. |
| `scores` | The 5 best scores. |
| `stats` | The record of all the games. |
| `settings` | The setting of the sound, and the board. |

The files of the other boards have the names `game-3`, `game-5` and
`game-daily`, and `scores-3`, `scores-5` and `scores-daily`.

The back key shows the title. The game stays, and CONTINUE shows it again.

## Where the code is

| File | What it does |
|---|---|
| `board.fern` | The rules: the moves, the merges, the new tiles, undo, and the text of the file of a game. Every function is pure. |
| `modes.fern` | The boards, the names of their files, and the seed of the board of the day. |
| `stats.fern` | The record of all the games. |
| `ui.fern` | The layout and the look of the board and the title, the tiles that move, and the launcher icon. It draws on a frame and does no other I/O. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behavior of the app on its events. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |

The Fern games share `../arcade.fern`, `../scores.fern` and `../tone.fern`.
`../save.fern` writes the files of this app and of other Fern apps.

## Build

```
fern -apk fern-2048.apk examples/android/twenty48/app.fern
```

The APK has the library for `arm64-v8a` and for `x86_64` emulators. It needs
Android 8 (API 26) or later, and it asks for no permission.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `TWENTY48_ICON` set to the path of `icon.png`. With `TWENTY48_UI_PNG`
set to a directory, the test also writes each page there.

## Tests

`internal/testing/e2e/android_twenty48_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the colors
of the screen. It requires these results:

- The title shows its PLAY button, and a tap starts a game.
- Swipes move the tiles, and UNDO goes back.
- The game continues with the same score after Android stops the app.
- NEW asks for a second tap, and then starts a new game.
- The back key shows the title.
- An accessibility service reads the scores, the rows and the buttons.
- DAILY shows the board of the day, and PLAY starts it.
- The back key on the title closes the app.
- logcat shows no crash.
