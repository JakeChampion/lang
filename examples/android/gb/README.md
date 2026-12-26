# Fern GB

Fern GB is an emulator of the Game Boy console for Android. It is the
first model, with the display of four shades, or the colour model for a
ROM that asks for it. It runs the program of a ROM file. The machine has the processor, the display, the sound, the
timer and the buttons of the console. Each part is Fern code.

The app is a NativeActivity, and its only Java method gets the file that
the person chose. It has the dot-matrix look of the other Fern Android
apps: a black background, white and grey dots, and red only for what is
live.

The app has no game with it, and no code of the console. It has one small
ROM of its own, which `demo.fern` makes, so the machine has a program to
run. Use only the ROM files that you have the right to use.

## How to use it

- The first page is the list of the ROMs. Tap DEMO to start the ROM of
  the app.
- Tap OPEN A ROM to choose a ROM file with the picker of documents of
  Android. The app copies the file to its private directory, puts its
  name in the list and starts it. The app needs no permission.

## The buttons

- On the page of the machine, the fingers hold the pad, A, B, SELECT and
  START. More than one finger can hold buttons at the same time. A finger
  between two directions of the pad holds the two.
- A keyboard or a controller holds the buttons also. The table below
  gives the keys.
- MENU or the back key shows the list. The machine waits, and the first
  row of the list goes back to it. The back key on the list closes the
  app.

| Button | Keyboard | Controller |
|---|---|---|
| The pad | The arrow keys | The pad |
| A | X | A |
| B | Z | B |
| START | Enter | Start |
| SELECT | Space | Select |

The ROM of the app shows a ball. The pad moves the ball, A makes a tone,
and B turns the shades of the background over.

## What the machine has

| Part | What it does |
|---|---|
| Processor | Each instruction, with its flags and its time: each read and each write takes 4 cycles of the clock. The interrupts, HALT with its fault, and the delay of EI. |
| Display | The background, the window and the objects of 8 or 16 rows, one line at a time. The interrupts of the end of a picture and of STAT. |
| Sound | The two square waves with their envelope and the sweep, the wave from a table, and the noise. A frame of sound is the mean of the level over its time. |
| Timer | DIV and TIMA from one counter of 16 bits. |
| Colour model | The palettes of 15 bits, the attributes of the tiles, the two banks of the memory of the display, the 8 banks of the memory of the console, the processor at two times its speed, and the copy to the memory of the display. |
| Cartridge | A ROM with no chip, and the chips MBC1, MBC2, MBC3 and MBC5 with their memory. An MBC3 can have 8 banks of memory. |
| Clock | The clock of an MBC3 cartridge follows the time of the phone, also while the app does not run. |
| Battery | The memory of a cartridge with a battery goes in a file when the person leaves the machine, and comes back when the ROM starts again. |

The machine does not have these parts:

- The later console with the 32-bit processor. A ROM of that console is
  not a ROM of this machine. The app tells the person so and does not
  start it.
- The infrared port and the motor of a cartridge that shakes.
- The serial cable to a second console. A byte that the program sends
  goes nowhere, and the port reads FF.
- The program that the console runs before a cartridge. The machine
  starts with the registers that this program leaves.
- A file of the state of the machine. The machine starts each ROM from
  its start.

The display is drawn one whole line at a time. A program that changes a
register in the middle of a line shows the change from the next line.

## The settings

The SETTINGS button on the list opens the page of the settings. A tap on
the SOUND row sets the sound on or off. A tap on the SHADES row changes
the four colours of the display of the first model: GREY, GREEN or SEPIA.
A ROM of the colour model has its own colours. The app keeps the
two values in the file `settings` of its private directory.

## The files

The app keeps each file in its private directory. `NAME` is the name of
the ROM file in capital letters and digits. A hyphen replaces each other
run of characters.

| File | What it holds |
|---|---|
| `library` | The names of the ROMs of the list, the newest first. The list keeps 40 names. |
| `NAME.gb` | The ROM. |
| `NAME.sav` | The memory of a cartridge with a battery, and then its clock. Other emulators use the same file. |
| `settings` | The sound and the shades. |

## Where the code is

| File | What it does |
|---|---|
| `mem.fern` | The block of memory that holds each part of the machine, and the words of its state. |
| `cpu.fern` | The processor. It decodes an opcode by its fields. |
| `bus.fern` | The address space, the timer, the buttons and the serial port. |
| `ppu.fern` | The display. |
| `apu.fern` | The sound. |
| `cart.fern` | The header of a ROM and the chips of the cartridges. |
| `gb.fern` | The machine: it starts a ROM, runs it for a count of cycles, takes the buttons, and gives the picture and the sound. |
| `demo.fern` | The ROM of the app. |
| `ui.fern` | The layout and the look of each page, the buttons below the fingers, and the launcher icon. It draws on a frame and does no other I/O. |
| `control.fern` | The behaviour of the app on its events: the fingers, the keys, the frames of the display and the files. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. |
| `testrom.fern` | Small ROMs for the tests. |
| `../document.fern` | The picker of documents of Android, and the bytes of the document that the person chose. Press uses it also. |
| `../arcade.fern` | The head of the first page and the page of the settings, which the Fern games have also. |

## Build

```
fern -apk fern-gb.apk examples/android/gb/app.fern
```

The `[android]` table of `fern.toml` gives the package, the label, the icon
and the API level. The APK has the library for `arm64-v8a` and for `x86_64`
emulators. It needs Android 8 (API 26) or later.

To write `icon.png` again after a change to `ui.icon`, run `ui_test.fern`
with `GB_ICON` set to the path of `icon.png`. With `GB_UI_PNG` set to a
directory, the test also writes each page there. `control_test.fern`
writes frames to the directory in `GB_CONTROL_PNG`.

## Tests

`internal/testing/e2e/android_gb_test.go` runs each test file on the host,
and it builds the APK. It requires that `icon.png` is the icon that
`ui.icon` draws.

`gb_test.fern` runs small programs on the machine and reads their
results. It checks each part of the table above.

During the work on the machine, it also ran six public test ROMs. The
ROMs `cpu_instrs`, `instr_timing`, `mem_timing` and `halt_bug` of Blargg
passed. The pictures of `dmg-acid2` and `cgb-acid2` of Matt Currie were
the same as their reference pictures. Those ROM files are not in the
repository.

The Android CI lane runs the APK on an x86-64 emulator with
`emulator_check.py`. The check reads the log lines of the app and the
colours of the screen. It requires these results:

- The list shows the row of the ROM of the app.
- The page of the settings sets the sound off and on, and changes the
  shades.
- The OPEN A ROM button starts the picker of documents, and the app gets
  the result of a picker that the back key closed.
- A tap on the row starts the machine, and the machine makes 60 pictures.
- The display shows the picture in the green shades.
- A finger on the pad holds RIGHT, and a tap on A holds A.
- The back key shows the list, and its first row goes back to the
  machine.
- The back key on the list closes the app.
- logcat shows no crash.
