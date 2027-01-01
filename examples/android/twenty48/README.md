# Fern 2048

Fern 2048 is the number game 2048 for Android. It is a NativeActivity with
no Java code. It has the dot-matrix look of the other Fern Android apps. The tiles go from grey to
white, then to orange, and the tile 2048 is red. Each larger tile has its own
color.

## How to play

- Choose a game on the title, then tap PLAY.
- Swipe up, down, left or right. Each tile goes as far as it can.
- Turn the finger before you lift it to make one more move.
- Make the tile 2048. Then tap GO ON to make larger tiles.
- Tap UNDO to go back one move. The app keeps the last 10 moves.
- Tap PEEK to see where the next tile goes. A red mark shows the tile for each
  direction. You have 3 looks in each game.
- Tap NEW two times to start a new game.

The arrow keys of a keyboard also move the tiles.

| Game | What it is |
|---|---|
| 3X3 | A board of 3 by 3. The goal is the tile 256. |
| 4X4 | The usual board. |
| 5X5 | A board of 5 by 5. |
| DAILY | A board of 4 by 4 that is the same on each phone for one day. The same moves give the same new tiles. You can play it again on that day. |
| PUZZLE | A board that is nearly full, and a goal such as "make 128 in 9 moves". It is the same on each phone for one day. |
| DUO | Two players on one phone. |
| DUEL | Two phones play the same board for two minutes. |
| RACE | A game against a shared game. It works after you open a link to a game. |

Each board keeps its own game and its own best scores. A puzzle, DUO and DUEL
have no table of scores. A new day ends the game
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

### Races

The second game on the board of the day is a race against your best game of that
day. A small board above the large one shows the other game after the same
count of moves. Its edge is red while the other game has more points.

After a game, tap SHARE. The page shows a QR code, and SEND THE LINK gives the
link to a different app. The link has the full game: its first board and the
direction of each move. A person who opens the link can watch the game or race
against it. A game with too many moves for a QR code has only the link.

### Rewind

After a game, tap REWIND. Move the finger on the line to see each move, or tap
ROLL to run the game as a film. The red mark is the move where the largest tile
left its corner and did not come back. The film starts there.

Tap PLAY HERE to start a game from that position. Such a game has BRANCH above
its board and its own table of scores. It does not count in STATS.

### Puzzles

The app makes each puzzle from a game that it plays. A search finds an answer
before you get the puzzle. The goal has 2 moves more than that answer.

After a game, tap RESCUE to make a puzzle of its end: make more moves than you
did. The button shows NO PUZZLE when the search finds no such moves. Tap
PUZZLE again on the title to go back to the puzzle of the day.

### Two players

In DUO, one player swipes. The other player then taps an empty cell to put a 2
there. After each fifth move that player can select a 4. The player who swipes
wins with the tile 128. The other player wins when no tile can move.

In DUEL, one player taps HOST and the other one taps JOIN. Hold the two phones
back to back, and the same board starts on both. After two minutes, or when no
tile can move, hold them together again to compare the scores. The two phones
need NFC.

## Settings

| Setting | What it does |
|---|---|
| SOUND | The sounds of the moves. |
| MUSIC | A chord after each move. Each tile value is a note, and a larger tile is a higher note. You can thus hear the board. |
| TILT TO MOVE | A fast tilt of the phone moves the tiles. Bring the phone back before the next tilt. |
| MY BOARD ON WALL | The live wallpaper shows your board. When it is off, the phone plays a slow game of its own. |
| SET WALLPAPER | Opens the list of the live wallpapers of the phone. |

An undo gives the same board, and the same move then gives the same new
tile.

## What the app keeps

The app writes these files to its private directory. It writes a second
file and then gives it the name. Thus a stop of the app does not lose a game.

| File | What it has |
|---|---|
| `game` | The board, the score, the last 10 positions, and the record of the game: its first board and each move. The app writes it after each move, and the next start continues the game. |
| `scores` | The 5 best scores. |
| `branches` | The 5 best scores of the games that started from a position of a different game. |
| `stats` | The record of all the games. |
| `settings` | The settings, and the game of the title. |
| `best-daily` | Your best game on the board of the day. |
| `rival` | The game to race against. |

The files of the other boards have the names `game-3`, `game-5` and
`game-daily`, and the same for `scores` and `branches`. The other games use
`-puzzle`, `-duo` and `-race`.

The back key shows the title. The game stays, and CONTINUE shows it again.

## Where the code is

| File | What it does |
|---|---|
| `board.fern` | The rules: the moves, the merges, the new tiles, undo, and the text of the file of a game. Every function is pure. |
| `run.fern` | The record of a game: its moves, its text in a file and in a link, and the move where it went wrong. |
| `ai.fern` | The player for the wallpaper and the puzzles. |
| `puzzle.fern` | The puzzles and the search for an answer. |
| `duel.fern` | The states of a duel and the bytes that the two phones send. |
| `modes.fern` | The games, the names of their files, the settings, and the seed of the board of the day. |
| `stats.fern` | The record of all the games. |
| `ui.fern` | The layout and the look of the board, the tiles that move, and the launcher icon. It draws on a frame and does no other I/O. |
| `pages.fern` | Each page and its buttons. |
| `wall.fern` | The live wallpaper. |
| `tilt.fern` | The moves from the accelerometer. |
| `music.fern` | The notes of the board. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behavior of the app on its events. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity, the service of the wallpaper and the service of the NFC card. It gives `control.fern` the device of the phone. |

The Fern games share `../arcade.fern`, `../scores.fern` and `../tone.fern`.
`../save.fern` writes the files of this app and of other Fern apps.

## Build

```
fern -apk fern-2048.apk examples/android/twenty48/app.fern
```

The APK has the library for `arm64-v8a` and for `x86_64` emulators. It needs
Android 8 (API 26) or later. Its one permission is `NFC`, for a duel, and Android
gives it with no question. A phone with no NFC can install the app.

A shared link goes to `site/public/2048/index.html` of the docs site. That page
opens the app with a link of the scheme `fern2048`. The game is in the part of
the link after `#`, which a browser does not send to the server.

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
- PEEK shows the next tile.
- A link opens a shared game, and the game runs as a film and starts a race.
- PUZZLE and DUO start, and the second player puts a tile.
- The live wallpaper draws its board.
- The back key on the title closes the app.
- logcat shows no crash.

No check has two phones, so the NFC link of a duel has a test on the host only:
`control_test.fern` connects two apps in memory. The values of `tilt.fern` also
have a test on the host only.
