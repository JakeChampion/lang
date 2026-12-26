# Fern Shooter

Fern Shooter is a space shooter game for Android. It is a NativeActivity
with no Java code. It has the dot-matrix look of the other Fern Android
apps: a black background, white and grey dots, and red only for what is
live.

## How to play

- Tap PLAY on the title.
- Move a finger on the screen to move the ship. The ship moves as the
  finger moves, from where the ship is. Thus the finger does not cover
  the ship.
- The ship shoots without a button.
- The back key pauses the game. A tap resumes it. A second back key ends
  the game and keeps its score.

The foes come down in waves. A bullet or a foe that touches the ship
takes one ship. The ship is safe for 2 seconds after a hit. A game has 3
ships, and it ends with the last ship.

Space is as wide as the screen and as high as the screen below the
scores. Thus a high phone shows more of space above the ship.

## The foes

| Foe | What it does | Points |
|---|---|---|
| Drone | A ring that comes down on a curve. | 50 |
| Diver | It comes down slowly, and then it goes fast at the ship. It comes from the wave 2. | 80 |
| Tank | A box that stays near the top and shoots at the ship. It takes 4 shots. It comes from the wave 3. | 200 |
| Boss | It comes with each 5th wave and shoots 3 bullets at a time. A red line shows the strength that it has left. | 2000 |

A wave with no foe left gives 100 points for each wave.

## The drops

A tank and a boss leave a drop, and one in 8 of the other foes. The drop
is a white disc with a letter. The ship takes a drop that it touches.

| Letter | Drop | What it does |
|---|---|---|
| G | Gun | The ship shoots one more shot at a time, up to 3. With 3 shots, the drop gives 300 points. |
| S | Shield | A ring around the ship stops one hit. The ship has 2 shields at most. |
| R | Rapid | The ship shoots two times as fast for 8 seconds. |
| B | Bomb | Each foe goes down and each bullet goes away. A boss takes the damage of 15 shots. |
| L | Life | One more ship. It comes only to a game with less than 3 ships. |

A hit takes one step of the gun and the rapid shots.

## The chain

A foe that goes down 2.5 seconds or less after the foe before it
continues the chain. Each 4 foes of the chain add 1 to the multiplier of
the score, up to 8. The chain ends when a foe goes out at the bottom, or
when the ship takes a hit.

## The settings and the best scores

The SETTINGS button on the title opens the page of the settings. A tap on
the SOUND row sets the sound on or off. The app keeps this value in the
file `settings` of its private directory. It keeps the 5 best scores in
the file `scores`. The title shows the table of scores.

## Where the code is

| File | What it does |
|---|---|
| `shooter.fern` | The rules: the ship, the foes, the waves, the drops, the chain and the score. Every function is pure. |
| `ui.fern` | The layout and the look of space and the title, and the launcher icon. It draws on a frame and does no other I/O. |
| `sound.fern` | The samples of each sound. |
| `control.fern` | The behaviour of the app on its events: the finger, the back key, the frames of the display, the file of scores and the file of settings. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |
| `../arcade.fern` | The pages that the Fern games share: the table of scores, the settings, the pause and the end of a game. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. The Fern games make their sounds with it. |

## Build

```
fern -apk fern-shooter.apk examples/android/shooter/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `SHOOTER_ICON` set to the path of `icon.png`. With `SHOOTER_UI_PNG`
set to a directory, the test also writes each page there.
`control_test.fern` writes frames to the directory in `SHOOTER_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_shooter_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The title shows its PLAY button.
- The page of the settings sets the sound off and on.
- A tap starts a game, and the ship shows.
- The first wave comes.
- A finger that moves from side to side makes the ship down a foe.
- The back key pauses the game, and a tap resumes it.
- A second back key on the pause ends the game and shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
