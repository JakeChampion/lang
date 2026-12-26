# Fern Snake

Fern Snake is a snake game for Android. It is a NativeActivity with no
Java code. It has the dot-matrix look of the other Fern Android apps: a
black background, white and grey dots, and red only for what is live.

## How to play

- Tap PLAY on the title.
- Swipe on the screen to start the snake. The snake does not move before
  the first swipe.
- Swipe up, down, left or right to turn the snake. The finger can stay on
  the screen and swipe again.
- The back key pauses the game. A tap resumes it. A second back key ends
  the game and keeps its score.

The snake eats each food that its head touches, and it becomes one block
longer. The game ends when the head hits a wall, a rock or the body of the
snake. Each food makes the snake a small amount faster.

The grid has 16 columns. It has the rows that fill the screen: from 14 to
36.

## The grid

| Part | What it does |
|---|---|
| Food | A white ring. It gives 10 points. |
| Red food | A red disc that comes with each 5th food. It becomes small and goes away after 6 seconds. It gives 50 points, and the snake becomes 2 blocks longer. |
| Rock | A dark block that comes with each 8th food and stays. |

## The chain

A food that the snake eats 4 seconds or less after the food before it
continues the chain. The count of the foods in the chain, up to 8,
multiplies each score. The sound of a food becomes higher with the chain.
The chain ends when 4 seconds go by with no food.

## The settings and the best scores

The SETTINGS button on the title opens the page of the settings. A tap on
the SOUND row sets the sound on or off. The app keeps this value in the
file `settings` of its private directory. It keeps the 5 best scores in
the file `scores`. The title shows the table of scores.

## Where the code is

| File | What it does |
|---|---|
| `snake.fern` | The rules: the snake, the foods, the rocks, the chain and the score. Every function is pure. |
| `ui.fern` | The layout and the look of the grid and the title, and the launcher icon. It draws on a frame and does no other I/O. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behaviour of the app on its events: the finger, the back key, the frames of the display, the file of scores and the file of settings. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |
| `../arcade.fern` | The pages that the Fern games share: the table of scores, the settings, the pause and the end of a game. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. The Fern games make their sounds with it. |

## Build

```
fern -apk fern-snake.apk examples/android/snake/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `SNAKE_ICON` set to the path of `icon.png`. With `SNAKE_UI_PNG`
set to a directory, the test also writes each page there.
`control_test.fern` writes frames to the directory in `SNAKE_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_snake_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The title shows its PLAY button.
- The page of the settings sets the sound off and on.
- A tap starts a game, and the grid shows.
- The back key pauses the game, and a tap resumes it.
- A swipe down turns the snake.
- The game ends when the snake hits the wall, and the last page shows.
- The back key on the last page shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
