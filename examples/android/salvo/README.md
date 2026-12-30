# Fern Salvo

Fern Salvo is a space shooter game for Android in landscape. It is a
NativeActivity with no Java code. It has the pixels, the colors and the
music of a 16-bit console. The view moves to the right, as in the shooters
of that time. The stages, the pictures, the names and the music are new.

## How to play

- Tap the title to start.
- Move a finger on the left side to move the ship. The ship moves as the
  finger moves, from where the ship is.
- The ship shoots without a button.
- Hold BEAM to charge the beam, and lift the finger to shoot it. A beam
  goes through each foe that it destroys. When the bar is all red, the beam
  is a blast in 7 directions. The ship does not shoot while it charges.
- Tap POD to send the pod away, and tap it again to call the pod back.
- The back key pauses the game. A tap resumes it. A second back key ends
  the game and keeps its score.

A gamepad or a keyboard also plays the game.

| Control | Gamepad | Keyboard |
|---|---|---|
| Move the ship | The D-pad or the left stick | The arrow keys |
| Beam | A | Space |
| Pod | B | X |
| Start or pause | Start | Enter |

A bullet or a foe that touches the ship destroys it. The ship slides over
low steps of the ground, but a high wall destroys it. The next ship starts
at the last of the 4 checkpoints of the stage, with a crystal in front of
it and no weapons. A game has 3 ships, and each 30000 points give one more,
up to 5. After the fifth stage, the stages start again with stronger foes.

A stage has the same foes at the same places each time.

| Stage | Name | Its boss |
|---|---|---|
| 1 | The Scrap Reef | Warden |
| 2 | The Living Cave | Eel |
| 3 | The Iron Fleet | Engine |
| 4 | The Glass Deep | Twins |
| 5 | The Ember Forge | Press |

## The pod

The first crystal brings the pod. The pod stops bullets, and it harms each
foe that it touches. It is on the front of the ship or on its back. A pod
that comes back stops on the side of the ship that it comes to. A pod that
is away shoots also.

Each crystal gives the pod one more level, up to 3. From the level 2, a pod
on the ship shoots the laser of the color of the last crystal.

| Letter | Item | What it does |
|---|---|---|
| R | Red crystal | Lances that go straight and through weak foes. |
| B | Blue crystal | Prism shots that turn back at the ground. |
| G | Gold crystal | Creepers that go along the floor and the ceiling. |
| M | Missiles | Two missiles at a time that go to the nearest foe. |
| O | Guard | A ball near the ship that stops bullets, up to 2. |

A carrier, which is gold, leaves an item.

## The foes

| Foe | What it does | Points |
|---|---|---|
| Dart | It flies on a wave. | 100 |
| Hook | It flies in, turns and flies out. | 120 |
| Mine | It leaves 4 bullets when it goes down. | 150 |
| Turret | It stays on the ground and shoots at the ship. | 200 |
| Walker | It walks on the ground and shoots at the ship. | 300 |
| Hatch | It lets out up to 6 darts. | 400 |
| Gunship | It stays in front of the ship for 10 seconds and shoots 3 bullets at a time. | 800 |
| Warden | The boss of the stage 1. Its core opens and shuts, and only an open core takes damage. | 10000 |
| Eel | The boss of the stage 2. Only its head takes damage. | 15000 |
| Engine | The boss of the stage 3. Balls go round it, and a thin line tells where its laser comes. | 30000 |
| Twins | The boss of the stage 4. Two bodies go round each other. Only the twin with the open eye takes damage, and the twins change each 4 seconds. | 35000 |
| Press | The boss of the stage 5. It follows the ship, and two thin lines tell where its rams come. The way between the rams is free. Its eye is open from the lines until the rams go back. | 50000 |

## The settings and the best scores

The button on the title sets the sound on or off. The app keeps this value
in the file `settings` of its private directory. It keeps the 5 best scores
in the file `scores`.

## Where the code is

| File | What it does |
|---|---|
| `stages.fern` | The ground and the waves of foes of each stage. Every function is pure. |
| `salvo.fern` | The rules: the ship, the pod, the shots, the foes, the bosses and the score. Every function is pure. |
| `art.fern` | The pixel pictures, the palettes and the pens. |
| `ui.fern` | The stages, the pages and the buttons. It draws a picture that is 216 pixels high. The GPU makes the picture larger in whole pixels, and draws the buttons on it. |
| `music.fern` | The songs, the synthesizer that plays them, and the sounds. Every function is pure. |
| `control.fern` | The behaviour of the app on its events: the fingers, the keys, the frames of the display, the sound and the files. Each input and output goes through a `Device`. |
| `../gpu.fern` | The canvas of the GPU, with the texture of the picture and the texture of the buttons. Fern GB uses it also. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. On a phone with no OpenGL ES 2, `ui.fern` copies the picture to the window with the CPU. |
| `../scores.fern` | The table of the best scores and the text of its file. |
| `../tone.fern` | The samples of one tone. |

## Build

```
fern -apk fern-salvo.apk examples/android/salvo/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `SALVO_ICON` set to the path of `icon.png`. With `SALVO_UI_PNG` set to
a directory, the test also writes each page there.

## Tests

`internal/testing/e2e/android_salvo_test.go` runs each test file on the
host, and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colors of the screen. It requires these results:

- The window is in landscape, and the title shows its colors.
- The button of the title sets the sound off and on.
- A tap starts a game.
- A finger that moves up and down makes the ship down a foe.
- The back key pauses the game, and a tap resumes it.
- A second back key on the pause ends the game and shows the title.
- The back key on the title closes the app.
- logcat shows no crash.
