# Fern Breaker for Android

Fern Breaker is a game. A ball breaks a wall of bricks. You move the paddle
to keep the ball in the field, and you catch the items that the bricks drop.

The look is the dot-matrix style of the [stopwatch](../stopwatch/README.md):
a black screen, white and grey bricks, and red for what is hot.

The app has no Java code. It is a NativeActivity app, and `fern -apk` writes
its APK with no Android SDK. It asks for no permission.

## How to play

- Tap PLAY on the title.
- Put a finger on the screen. The paddle goes below the finger.
- Lift the finger to launch the ball.
- Break each brick to clear the level. The game has 12 levels. After the
  last level, the levels start again, and each brick needs one more hit.
- A ball that falls below the paddle is lost. You lose a life when the last
  ball is lost. The game starts with 3 lives.
- The back key pauses the game. Tap to resume. A second back key ends the
  game and keeps the score.

The place of the ball on the paddle sets its angle. A ball that hits the
middle of the paddle goes straight up. A ball that hits an end of the
paddle leaves to that side.

## The chain

Each brick that breaks adds 1 to the chain. The chain ends when 2.5 seconds
pass with no broken brick. An item that you catch gives the chain its full
time again.

The multiplier is 1 plus 1 for each 4 bricks of the chain, to 10 at most.
The score of a brick is its points times the multiplier. The multiplier
shows in large red dots behind the balls, and each brick sounds higher as
the multiplier goes up.

| What | Points |
|---|---|
| A brick | 10 |
| A prize brick or a blink brick | 20 |
| A bomb | 30 |
| An item that the paddle catches | 50 |
| A clear level | 500 times the number of the level |

## The bricks

| Brick | Look | What it does |
|---|---|---|
| 1 hit | White | It breaks at the first hit. |
| 2 hits, 3 hits | Grey, dark grey | It gets lighter with each hit. |
| Steel | A dark frame with two rivets | It does not break. The level is clear without it. |
| Bomb | A red dot | It gives 3 hits to each of the 8 bricks around it. A bomb next to a bomb makes a chain. |
| Prize | A white frame with a white dot | It always drops an item. |
| Blink | Grey with a hole | It is solid for 1.8 seconds of each 3 seconds. At other times it shows as three dots, and the ball goes through it. |

One brick in 6 of the other kinds drops an item also.

## The items

An item falls as a capsule with two characters on it. A red capsule makes
the game harder. The effects with a time show below the paddle. Each has a row of dots for
the time that is left.

| Capsule | Item | What it does |
|---|---|---|
| `X3` | Multi ball | Each ball becomes three balls, to 30 at most. |
| `B+` | Big ball | For 12 seconds, each ball is larger and gives 2 hits. |
| `B-` | Small ball | For 12 seconds, each ball is smaller and faster, and each brick gives 2 times its score. |
| `<>` | Wide paddle | The paddle is wider for 16 seconds. |
| `><` | Narrow paddle | The paddle is narrower for 10 seconds. |
| `3P` | Wing paddles | For 14 seconds, a second and a third paddle move at each side of the paddle. |
| `F` | Fire ball | For 7 seconds, each ball goes through the bricks that it breaks. It bounces from steel only. |
| `\|\|` | Laser | For 8 seconds, each end of each paddle shoots. A shot gives 1 hit. |
| `SL` | Slow | The balls are slower for 10 seconds. |
| `!!` | Fast | The balls are faster for 8 seconds. |
| `BM` | Blast ball | For 9 seconds, each hit of a ball gives 1 hit to the 4 bricks next to that brick also. |
| `U` | Magnet | For 15 seconds, each item moves to the paddle while it falls. |
| `()` | Echo | For 12 seconds, a hit of a ball on a brick gives 1 hit to the brick at the same place on the other side of the field also. |
| `<<` | Open walls | For 12 seconds, a ball that goes out at one side wall comes in at the other. |
| `+1` | Extra life | One more life, to 9 at most. |
| `//` | Storm | Lightning breaks 6 bricks, chosen by chance. |
| `--` | Shield | A line of dots below the paddle sends one ball back up. |
| `?` | Mystery | One of the other items, chosen by chance. |

Big and small, wide and narrow, and slow and fast are opposites: one ends
the other. A lost life ends each effect.

## The settings

The SETTINGS button on the title opens the page of the settings. A tap on
the SOUND row sets the sound on or off. The app keeps this value in the
file `settings` of its private directory. The DONE button and the back key
go back to the title.

## The best scores

The app keeps the 5 best scores in the file `scores` of its private
directory, one score on each line. The title shows the table. The last page
shows the score of the game in red when it is the best score.

## Where the code is

| File | What it does |
|---|---|
| `breaker.fern` | The rules: the field, the levels, the bricks, the balls, the items, the chain and the lives. Every function is pure. |
| `ui.fern` | The layout and the look of the field and the title, and the launcher icon. It draws on a frame and does no other I/O. |
| `../arcade.fern` | The pages that the Fern games share: the table of scores, the settings, the pause and the end of a game. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. The Fern games make their sounds with it. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behaviour of the app on its events: the touches, the back key, the frames of the display, the file of scores and the file of settings. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity, and the `Device` of the phone. |
| `breaker_test.fern` | The tests of the rules (`std/test`). One test plays 4 minutes of the game with a paddle that follows the ball. |
| `ui_test.fern` | Draws each page and each level on a frame in memory, and checks the colours of its parts. |
| `sound_test.fern` | The tests of the sounds. |
| `control_test.fern` | Gives `control.fern` touches, keys and frames on the host through a fake `Device`, and checks the state and the frame. |
| `emulator_check.py` | Drives the APK on an emulator or a phone. |
| `icon.png` | The launcher icon that `ui.icon` draws. |

The field is 1000 units wide. Its height is the height that the window
gives at that width, from 1300 to 2200 units. The game moves by the time
between two frames of the display. Thus it has the same speed at 60 Hz and
at 120 Hz. A ball moves 7 units at most between two looks for a hit. Thus a
fast ball does not go through a brick.

To add a level, add its rows to `levels` in `breaker.fern`. To add an item,
add a kind and its row to `items`. Then give it an effect in `applied`, or
where the rules read `fx_on`.

## Build

The [nightly release](https://github.com/JakeChampion/lang/releases/tag/nightly)
has a signed `fern-breaker.apk` from `main`.

```sh
make build
./bin/fern -apk fern-breaker.apk examples/android/breaker/app.fern
adb install -r fern-breaker.apk
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `BREAKER_ICON` set to the path of `icon.png`. With `BREAKER_UI_PNG`
set to a directory, the test also writes each page and each level there.
`control_test.fern` writes frames to the directory in `BREAKER_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_breaker_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The title shows its PLAY button.
- A tap starts a game, and the wall shows.
- A tap launches the ball.
- The ball falls when the paddle is at the side of the field.
- The back key pauses the game, and a tap resumes it.
- A second back key on the pause ends the game and shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
