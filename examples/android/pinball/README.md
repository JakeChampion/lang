# Fern Pinball

Fern Pinball is a pinball game for Android. It is a NativeActivity with no
Java code. It has the dot-matrix look of the other Fern Android apps: a
black background, white and grey dots, and red only for what is live.

## How to play

- Tap PLAY on the title.
- Hold a finger on the right half of the screen to charge the plunger.
  Lift the finger to launch the ball. A longer hold gives a faster ball.
- Hold a finger on the left half of the screen to hold the left flipper up.
- Hold a finger on the right half of the screen to hold the right flipper
  up. Two fingers hold the two flippers at the same time.
- The back key pauses the game. A tap resumes it. A second back key ends
  the game and keeps its score.

A game has 3 balls. A ball that falls between the flippers is lost. The
game ends with the last ball.

## The table

| Part | What it does |
|---|---|
| Bumper | A ring that kicks the ball away. It gives 100 points. |
| Sling | The long edge of each triangle above the flippers kicks the ball. It gives 10 points. |
| Target | A white bar at the side. It goes down when the ball hits it, and it gives 500 points. |
| Lane | One of the letters F, E, R and N at the top. It lights when the ball goes through it, and it gives 200 points. |
| Saucer | The ring at the right. It holds the ball for a moment, and it gives 2500 points. |
| Plunger | The lane at the right edge. It launches each ball. |

## The display

A high screen has room above the table. A display there shows what the
player must know now. It shows the number of the ball before a launch,
and the multiplier with the bonus in play. It shows the count of the
balls, the ball save and the lit saucer in red.

## The multiplier

The 4 lit lanes add 1 to the multiplier, up to 8, and then go dark. The
multiplier multiplies each score. A flipper that goes up moves the lit
lanes one place to its side. Thus the player can put a dark lane below the
ball. The multiplier goes back to 1 when a ball is lost.

## More balls

Each side of the table has a bank of 3 targets. A bank with its 3 targets
down gives 2000 points, lights the saucer in red and comes back up. A ball
that goes into the lit saucer comes out with 2 more balls. A ball that
falls is not lost while a second ball is on the table.

## The ball save

The word SAVE shows between the flippers for 8 seconds after the first
launch of each ball. A ball that falls in that time comes back to the
plunger one time.

## The bonus

A lost ball gives a bonus: 50 points for each hit of a bumper by that ball,
with the multiplier.

## The settings and the best scores

The SETTINGS button on the title opens the page of the settings. A tap on
the SOUND row sets the sound on or off. The app keeps this value in the
file `settings` of its private directory. It keeps the 5 best scores in
the file `scores`. The title shows the table of scores.

## Where the code is

| File | What it does |
|---|---|
| `pinball.fern` | The rules: the table, the balls, the flippers, the plunger and the scores. Every function is pure. |
| `ui.fern` | The layout and the look of the table and the title, and the launcher icon. It draws on a frame and does no other I/O. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behaviour of the app on its events: the fingers, the back key, the frames of the display, the file of scores and the file of settings. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |
| `../arcade.fern` | The pages that the Fern games share: the table of scores, the settings, the pause and the end of a game. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. The Fern games make their sounds with it. |

The rules move the balls in steps of 1/600 second. Thus a fast ball does
not go through a wall or a flipper. A flipper that moves gives the ball the
speed of the point that the ball touches.

## Build

```
fern -apk fern-pinball.apk examples/android/pinball/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `PINBALL_ICON` set to the path of `icon.png`. With `PINBALL_UI_PNG`
set to a directory, the test also writes each page there.
`control_test.fern` writes frames to the directory in `PINBALL_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_pinball_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The title shows its PLAY button.
- The page of the settings sets the sound off and on.
- A tap starts a game, and the table shows.
- A finger on the right side launches the ball.
- The ball falls when no finger moves a flipper.
- The back key pauses the game, and a tap resumes it.
- A second back key on the pause ends the game and shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
