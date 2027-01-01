# Fern GB

Fern GB is an emulator of nine game consoles for Android. They are the Game
Boy, the Game Boy Color, the Game Boy Advance, the NES and the SNES. The
others are the Mega Drive, the Master System, the Game Gear and the SG-1000.
The app runs the program of a ROM file. The
header of the ROM tells which machine runs it.

The first machine is the Game Boy, with the display of four shades. It is
the colour model for a ROM that asks for it. The second machine is the
Game Boy Advance, the third machine is the NES, and the fourth machine is
the SNES. The fifth machine is the three first consoles of Sega. The sixth
machine is the Mega Drive, which has the name Genesis in America.

Each machine has the processor, the display, the sound, the timers and the
buttons of its console. Each part is Fern code.

The app is a NativeActivity, and its only Java method gets the file that
the person chose. It has the dot-matrix look of the other Fern Android
apps: a black background, white and grey dots, and red only for what is
live.

The app has no game with it, and no code of the console. It has one small
ROM of its own, which `demo.fern` makes, so the machine has a program to
run. Use only the ROM files that you have the right to use.

## How to use it

- The first page is the list of the ROMs, the last one that ran first. Each
  game has a picture of the moment when you left it. Tap DEMO to start the
  ROM of the app.
- Tap OPEN A ROM to choose a ROM file with the picker of documents of
  Android. The app copies the file to its private directory, puts its
  name in the list and starts it. The app needs no permission for this.
- A ROM can be in a ZIP file.
- Open a patch file (IPS, BPS or UPS) to use a ROM hack.
- Tap the cross of a ROM to delete it. The row asks first. Tap the row to
  delete the ROM and its saves, or tap the cross again to keep them.
- A game goes on from the moment that you left it.
- Tap FREE GAMES to show the free games. Tap a game to get it.
- Tap FIND to look for a game by a part of its name.

Many ROMs of the first consoles of Sega do not name their console. Thus the
name of such a file must end in `.sms`, `.gg` or `.sg`. A ROM of the Mega
Drive names its console, so its file can have each name.

A different app, such as a file manager, can also give a ROM to Fern GB. Use
the "open with" or the "share" of that app if the picker does not show the
file.

After you open a patch, tap the ROM that it is for. The app makes a new ROM
with the name of the patch and starts it. The old ROM stays in the list.

A BPS or a UPS patch knows its ROM, so the app refuses a different one. An
IPS patch does not, so the new ROM does not work if the old ROM is wrong.
The app has no patches with it.

## The free games

The page of the free games has 33 games from the Homebrew Hub of
gbdev.io. Their makers give each one with an open licence. The app has only
their names and addresses, and the ROM comes from the hub.

The page has no game that its maker calls a demo or a prototype. It also
has no game that is known to end after a short time.

A tap on a game starts its download with the download manager of Android,
so the app has the permission INTERNET. It uses the network for nothing
else. The row shows how much of the ROM came, and a second tap stops the
download. The game starts when the ROM came. If a different game runs at
that time, the free game only goes in the list.

Each game of the page ran for 1500 frames on the machines of the app
before it came in the list. A game that a maker changes or removes on the
hub can stop working.

| Game | Console | Maker | Licence |
|---|---|---|---|
| Skyland | Game Boy Advance | evanbowman | MPL-2.0 |
| Apotris | Game Boy Advance | akouzoukos | GPL-3.0 |
| Grimlight | Game Boy Advance | retroromrunner | MIT |
| Minicraft | Game Boy Advance | Vulcalien | GPL-3.0 |
| uCity Advance | Game Boy Advance | AntonioND | GPL-3.0 |
| MeteoRain | Game Boy Advance | Dr. Ludos | MIT |
| Annalog | NES | mdsteele | GPL-3.0 |
| Nova the Squirrel | NES | Nova Squirrel | GPL-3.0, CC-BY-NC-SA-4.0 |
| Thwaite | NES | Damian Yerrick | GPL-3.0 |
| Concentration Room | NES | Damian Yerrick | GPL-3.0 |
| Cybercoaster | NES | Fizzer, noby | CC-BY-4.0 |
| GBHack | Game Boy Color | statico | MIT |
| Airaki | Game Boy Color | furrtek | GPL-3.0 |
| Geometrix | Game Boy Color | AntonioND | GPL-3.0 |
| uCity | Game Boy Color | AntonioND | GPL-3.0 |
| Tobu Tobu Girl Deluxe | Game Boy Color | Tangram Games | MIT |
| Big2Small | Game Boy Color | mdsteele | GPL-3.0 |
| CrossConnect | Game Boy Color | quinnp | MIT |
| A Slime Travel | Game Boy Color | Dribble Studios | Zlib |
| Flooder | Game Boy Color | Oliver Balfour | MIT |
| Qulqy | Game Boy Color | plyr0 | BSD-3-Clause |
| Escape Obliterizer | Game Boy Color | Joao Godinho | GPL-3.0 |
| Waternet | Game Boy Color | Willems Davy | MIT |
| Shock Lobster | Game Boy | tbsp | Zlib |
| Renegade Rush | Game Boy | quinnp | MIT |
| Dawn Will Come | Game Boy | eishiya | MIT, CC-BY-4.0 |
| El Dueloroso | Game Boy | Adrian JG | GPL-3.0 |
| Wyrmhole | Game Boy | quinnp | MIT |
| Porklike | Game Boy | binji | MIT |
| Sushi Nights | Game Boy | Zalo | MIT |
| GB Corp | Game Boy | Dr. Ludos | MIT |
| Grub Glide | Game Boy | Ethan Hazel | Zlib |
| Max Pirate Extra Boom | Game Boy | Lemmy Hawkins | MIT |

## The cheats

While a game waits, its list has a CHEATS row. ADD A CHEAT opens a page with
a keyboard. Type a code there, or copy a text with codes in a different app
and tap PASTE. A line that is not a code gives the name of the codes below
it. Tap NEXT LINE between the lines of a code with more than one line. A tap
on a cheat sets it on or off, and its cross deletes it.

| Console | Codes |
|---|---|
| Game Boy, Game Boy Color | GameShark (`01VVAAAA`) and Game Genie (`XXX-XXX-XXX`) |
| Game Boy Advance | CodeBreaker, GameShark and Action Replay |
| NES | Game Genie (6 or 8 letters), and `AAAA:VV` |
| SNES | Action Replay (`AAAAAAVV`), Game Genie (`XXXX-XXXX`), and `AAAAAA:VV` |
| Master System, Game Gear, SG-1000 | Action Replay (`00AAAAVV`), Game Genie (`XXX-XXX-XXX`), and `AAAA:VV` |
| Mega Drive | Game Genie (`XXXX-XXXX`), `AAAAAA:VVVV` and `AAAAAA:VV` |

A code of the Game Boy Advance must not need a key of its own for each game.
The app does not have the kinds of codes that use a button of the device of
that time.

## Two players

Two persons can play together with two phones. A cable joins two Game Boy
consoles, or two Game Boy Advance consoles, so games such as Pokémon can
exchange and battle. On the NES, the SNES, the Mega Drive, the Master System
and the SG-1000, the two persons use one console, each with a pad. The Game Gear has no game of
two persons in this app.

1. Connect both phones to the same Wi-Fi. The hotspot of one phone is good
   also.
2. Start the game on each phone, and go to the place in the game where the
   two persons meet.
3. Tap MENU and then TWO PLAYERS on both phones.
4. Tap the other phone in the list on one of them.
5. Both phones show a code of six digits. Tap YES on both if it is the same.

Each phone runs the consoles of both persons, and only the buttons go over
the Wi-Fi. So the cable has no delay, and a slow network does not break an
exchange. A button acts some pictures late, as the network needs. For this,
each phone must have the ROM of both games. The app does not send a ROM. If
the two games are Red and Blue, open both of them on both phones first.

FAST, REW, SAVE, LOAD and the cheats do not work while two persons play.
MENU stops both phones, and the page has GO ON and STOP. After the end, each
person has the console with the save of that moment. On a console with two
pads, the person who used the console of the other phone goes back to the
game of before.

The messages are secret. Each phone makes new keys for each game, and the
code tells that no other phone is between the two. Say YES only to a person
that you know, because the phones exchange the states of the consoles.

## The saves on a different phone

SAVES in the settings writes one ZIP file with the saves of all games. It
has the memory of each cartridge, the states, the pictures and the cheats,
but no ROM. Open that file with OPEN A ROM on the other phone. The order
does not matter: the saves wait for their ROMs. If the file replaces other
saves, the app asks you to open it again.

The app also takes a save of a different emulator, a file with the end
`.sav` or `.srm`. Open the file and then tap its game.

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
| L | A | L1 |
| R | S | R1 |
| X | D | X |
| Y | C | Y |
| REW | Backspace | L2 |
| FAST | Tab | R2 |

The sticks of a controller hold the pad also. On the other pages, the pad
moves a white line from one part to the next, A taps, and B goes back.

KEYS in the settings gives each button a key of your choice. Tap a button
and then press the key.

BUTTONS in the settings moves the buttons on the screen. Drag a group of
buttons to its new place. Tap a group and then SMALLER or LARGER to change
its size. A high and a wide screen each have their own places.

Turn the phone on its side to have the display in the middle and the buttons
on the two sides. SCREEN in the settings can keep one of the two forms.

The phone vibrates when a finger goes down on a button. VIBRATION in the settings
stops that. The app
has the permission VIBRATE for this.

The second machine and the fourth machine have the buttons L and R also.
They are below the display. The fourth machine also has X and Y. On the fifth
machine, B is the button 1, A is the button 2, and START is the start button
or the pause button.

On the sixth machine, the buttons show the names of its own pad. The table
gives the keys of the other machines. There, Y is A, B is B, A is C, L is X, X
is Y, R is Z, and SELECT is MODE.

The ROM of the app shows a ball. The pad moves the ball, A makes a tone,
and B turns the shades of the background over.

## The states and the speed

The app keeps the whole state of a game when you leave it. The game goes on
from there, also after Android stops the app.

SAVE shows six slots for the game, each with its picture and its age. Tap a
slot to keep the state in it. A slot that is full asks before it changes.
LOAD shows the same slots. Tap one to go back to its state. START AGAIN on
that page starts the game from its first moment, with the memory of its
cartridge.

Hold REW to turn the game back, at three times its speed. The app keeps up
to 32 MiB of the last moments. That is a minute or more of most games.

FAST runs the machine faster than the console, with no sound. Tap FAST again
for the speed of the console. The settings have the speed: 2, 3, 4 or 8
times that of the console. A slow phone does not reach the highest speeds.

## What the machine has

| Part | What it does |
|---|---|
| Processor | Each instruction, with its flags and its time: each read and each write takes 4 cycles of the clock. The interrupts, HALT with its fault, and the delay of EI. |
| Display | The background, the window and the objects of 8 or 16 rows, one line at a time. The interrupts of the end of a picture and of STAT. |
| Sound | The two square waves with their envelope and the sweep, the wave from a table, and the noise. A program can also make a sound with only the volume. A frame of sound is the mean of the level over its time. |
| Timer | DIV and TIMA from one counter of 16 bits. |
| Colour model | The palettes of 15 bits, the attributes of the tiles, the two banks of the memory of the display, the 8 banks of the memory of the console, the processor at two times its speed, and the copy to the memory of the display. |
| Cartridge | A ROM with no chip, and the chips MBC1, MBC2, MBC3, MBC5 and MBC7 with their memory. An MBC3 can have 8 banks of memory. |
| Clock | The clock of an MBC3 cartridge follows the time of the phone, also while the app does not run. |
| Battery | The memory of a cartridge with a battery goes in a file when the person leaves the machine, and comes back when the ROM starts again. |

The machine does not have these parts:

- The infrared port.
- The program that the console runs before a cartridge. The machine
  starts with the registers and the tiles that this program leaves.

The display draws a line in parts. A program that changes a register in
the middle of a line shows the change from the pixel of that moment. The
objects and the data of the tiles do not change the length of a line: on
the console they do.

## What the second machine has

| Part | What it does |
|---|---|
| Processor | Each long instruction and each short instruction of the ARM7TDMI processor, with the registers of each mode and the interrupts. An instruction takes the cycles of the processor, the waits of the memory that it uses, and the waits that the register WAITCNT sets for the ROM. |
| System | The app has no copy of the ROM of the system of the console. Fern code does the work of each call of the system that a program makes: the waits, the division, the square root, the angles, the copies, the numbers of a turn, the four small forms of data and the pitch of a note. A call takes time on the clock, by the size of its work. |
| Display | The six modes: the backgrounds of tiles, the turned backgrounds, the pictures, the objects with a turn, the two windows and the window of the objects, the mix of two layers, and the mosaic effect. |
| Sound | The four channels of the first machine, and the two queues of samples that a timer plays. Each sample of the phone is the mean of the level of a queue in its time, through a filter that removes the high tones. |
| Timers | The four timers, with a timer that counts the ends of the timer before it. |
| Copies | The four copies of memory: at once, between two pictures, at the end of a line, and for a queue of the sound. |
| Cartridge | A plain memory of 32 KB, a flash memory of 64 KB or 128 KB, or a small memory with a serial line (EEPROM) of 512 bytes or 8 KB. A text in the ROM tells the kind. The length of the first request tells the size of a small memory. |
| Clock | The clock of a cartridge gives the date and the time of the phone. |
| Motor and sensors | The motor of a cartridge that shakes, and the sensors of how the person holds the console, of its turn and of the light. |
| Empty addresses | A read of an address with no memory gives the bits that are still on the bus, as on the console: those of an instruction or of a copy. |

The second machine does not have these parts:

- The exact cycle of each read and each write in an instruction. The
  parts of the machine get the time of an instruction after it ends.
- A list of games. A ROM that does not have the text of its memory gets
  a plain memory.

## What the third machine has

| Part | What it does |
|---|---|
| Processor | Each instruction, with those that the maker did not document. Each read and each write takes one cycle, and the other parts go on at each cycle. |
| Display | The background and the objects of 8 or 16 lines, one dot at a time. It has the limit of 8 objects on a line, the hit of the first object, and the interrupt of the end of a picture. |
| Sound | The two square waves, the triangle, the noise and the samples from the memory of the program. |
| Cartridge | The chips with these numbers in the header: 0 to 5, 7, 9 to 11, 13, 19, 21 to 26, 28, 30, 34, 66, 69 to 71, 73, 75, 78, 79, 85, 87, 89, 93, 94, 97, 118, 119, 140, 146, 152, 180, 184 and 206. |
| Consoles | The console of 60 pictures a second, and the console of 50 for a ROM with that mark in its header. |

The third machine does not have these parts:

- A cartridge with a different chip. The list shows the number of the
  chip, and the machine does not start.
- The sound that the chip VRC7 of one cartridge adds.
- The disk drive.
- The colours of one television. The machine makes its colours from the
  signal of the console, so they can be different from those of other
  emulators.

## What the fourth machine has

| Part | What it does |
|---|---|
| Processor | Each instruction of the 65C816, with its two widths of a register, the decimal numbers and the interrupts. Each read and each write takes the time of its part of the address space. |
| Display | The modes 0 to 7 with the scroll of a column, the turned background, the objects, the windows, the sums of colours and the mosaic effect. It draws one line at a time. It has the limits of 32 objects and of 34 tiles on a line. A GPU shows all of the 512 dots of a line in the modes 5 and 6, and all lines of two half pictures. |
| Copies | The eight channels, for a copy at once and for a copy at the end of each line. |
| Sound | The SPC700 processor with its timers. The sound chip has eight voices with their envelopes, the noise, the voice that changes the pitch of the next one, and the echo. |
| Cartridge | A ROM in halves of a bank or in whole banks, also one of more than 4 MB, and a memory of up to 128 KB. A copier header before the ROM is not a problem. |
| Chips | The DSP-1, the SA-1 with its second processor, the Super FX, the S-DD1 that unpacks pictures, and the OBC1. |
| Consoles | The console of 60 pictures a second, and the console of 50 for a ROM with that mark in its header. |

The app has no copy of the small ROM of the sound processor. Fern code
does the work of that ROM: it takes the program of a game and starts it.

The fourth machine does not have these parts:

- A cartridge with a different chip, such as the S-RTC or the DSP-2. The app shows
  the name of the chip, and the machine does not start.
- A change of a register in the middle of a line. The change shows from
  the next line.
- The first 7 lines and the last 8 lines of a picture of 239 lines.

## What the fifth machine has

| Part | What it does |
|---|---|
| Processor | Each instruction of the Z80, with those that the maker did not document, their flags and their time. |
| Display | The mode with tiles of 16 colours: the scroll, the parts that do not scroll, the pictures of 192, 224 and 240 lines, and the interrupts of a line and of the end of a picture. It has the limit of 8 objects on a line. It also has the four modes of the SG-1000, with 4 objects on a line. |
| Game Gear | The colours of 12 bits, the middle part of the picture, the start button, and the sound of two sides. |
| Sound | The three square waves and the noise. |
| Cartridge | The chip of most cartridges with its memory, the chip of the maker Codemasters, and a ROM of the SG-1000 with a memory of 8 KB. |

A ROM of these consoles does not always name its console. When only the
name of the file tells it, the app puts a mark at the end of its copy of the
ROM. The mark has 16 bytes.

The fifth machine does not have these parts:

- The sound chip YM2413, which was sold for the Master System in Japan.
- The console of 50 pictures a second. A ROM does not tell that it needs it.
- The chips of the cartridges from Korea, and the memory with a serial line of
  a few cartridges of the Game Gear.
- The cable between two Game Gear consoles.
- The wheel, the 3-D glasses and the cards.
- A change of the scroll in the middle of a line.

## What the sixth machine has

| Part | What it does |
|---|---|
| Main processor | Each instruction of the 68000, with its flags and its time. |
| Sound processor | The Z80 of the fifth machine, with its window to the ROM and the time that it waits there. |
| Display | The two planes with the scroll of lines and columns, the window, the sprites with the limits of a line, the shadow and the light, and the pictures of 256 and 320 dots. It has the pictures of 224 and 240 lines. A GPU shows all lines of a picture with two fields, such as that of two players in one game. |
| Copies | The copies from the ROM and the memory, the fill, and the copy in the memory of the display. |
| Sound | The chip YM2612 with its six channels, its samples and its timers, and the chip of the fifth machine. |
| Pad | The six buttons and MODE. |
| Cartridge | A ROM of up to 4 MB, a larger one with banks, and the memory for the saves, also the one with a serial line. A ROM of a copier (`.smd`) also starts. |

The country in the header tells the speed of the console: 50 pictures a second
for a ROM that is only for Europe, and 60 for the others.

The sixth machine does not have these parts:

- The additional consoles 32X and Mega-CD. The app refuses a ROM of the 32X.
- The chip SVP, which one game has in its cartridge.
- The memory with a serial line of a product that `drive/chips.fern` does not
  have. Such a game starts, but it does not keep its save.
- The pads that connect to the cartridge of a few games.
- A change of a colour in the middle of a line. The change shows from the next
  line.
- The mouse, the light gun, and the device for four pads.

## The cartridges that shake and feel

Some cartridges of the Game Boy and the Game Boy Advance have a motor or a
sensor. The header of the ROM tells which one.

| Part of the cartridge | Part of the phone |
|---|---|
| The motor of a cartridge with the chip MBC5, or at the pins of the second machine | The motor, if VIBRATION is ON |
| The sensor of how the person holds the console, with the chip MBC7 or in the second machine | The acceleration sensor |
| The sensor of a turn | The gyroscope |
| The sensor of the light of the sun | The light sensor. It starts at 200 lux, so most rooms are dark for the game. |

A sensor of the phone is on only while such a game runs. It is off in a game of
two persons, because the two phones must do the same work.

No free document tells each direction of these sensors, and no test with a
console was possible. If a game moves the wrong way, change TILT in the
settings. FLIP X turns left and right round, and also the direction of a turn.
FLIP Y turns up and down round.

## The light gun

Some games of the NES, the SNES and the Master System are for a light gun. Put the setting
TOUCH to LIGHT GUN before you start such a game. Then tap the target on the
picture. A finger on the picture points the gun and holds its trigger.

- The gun is in the second port of the console. The first pad stays.
- On the Master System, the gun is in the first port. The buttons of the first
  pad also stay.
- On the SNES, the button Start is also the pause button of the gun, and
  Select is also its cursor button. A game can ask you to shoot at the middle
  of the picture first. Do this, because the game measures the gun with it.
- Put the setting to BUTTONS for the other games. A game for two pads can take
  the gun for the second pad.
- A game of two persons on two phones has no light gun.

The gun of the NES looks for bright pixels near its point while the display
draws them, as the gun of the console does. The gun of the Master System does
the same.

## The mouse

Some games of the SNES are for a mouse. Put the setting TOUCH to MOUSE before
you start such a game.

- Move a finger on the picture to move the mouse. The pointer does not jump to
  the finger, and you can lift the finger and start again.
- Tap the picture to click the left button.
- The button A is also the left button, and B is the right button. Hold A and
  move a finger to draw a line or to pull a thing.
- The mouse is in the first port of the console, and the first pad is in the
  second port. Put the setting to BUTTONS for the other games.
- A game of two persons on two phones has no mouse.

## The settings

The SETTINGS button on the list opens the page of the settings. A tap on
the SOUND row sets the sound on or off. A tap on the SHADES row changes
the four colours of the display of the first model: GREY, GREEN or SEPIA.
A ROM of the colour model has its own colours.

LOOK gives the display a dark line around each pixel (GRID) or below it
(LINES). COLORS set to SOFT gives a handheld the pale colours of its own
display. The sections above tell what the other rows do.

Many games show the effect of a button one or two pictures after the console
reads it. RUN AHEAD makes the machine run 1 or 2 pictures more, shows the
result, and takes the machine back. The effect of a button then shows
earlier. It costs the time of those pictures, so a slow phone can become too
slow. A game with no such delay does not need it.

TIMES shows a line below the display with the times of the last 60 pictures:

| Text | What it is |
|---|---|
| FPS | The pictures a second that the app gave to Android. |
| WORK, MAX | The mean time and the longest time of the work for one picture, in milliseconds. A display of 60 pictures a second leaves 16.7. |
| SOUND | The milliseconds of sound that wait. The app tries to keep 60. |
| BUTTON | The longest time from a button to the picture after it, in milliseconds. The time that the phone takes for the touch and for the display comes with it. |

## The files

The app keeps each file in its private directory. `NAME` is the name of
the ROM file in capital letters and digits. A hyphen replaces each other
run of characters.

| File | What it holds |
|---|---|
| `library` | The names of the ROMs of the list, the last one that ran first. The list keeps 200 names. |
| `download` | The number of the download that runs, and its game. |
| `NAME.gb` | The ROM, for each of the machines. |
| `NAME.sav` | The memory of a cartridge with a battery, and then its clock. Other emulators use the same file. |
| `NAME.state` | The state of the machine that SAVE kept. A later version of the app can refuse it. |
| `NAME.left` | The state of the machine when the person left the game. |
| `NAME.cover` | The small picture of the game in the list. |
| `NAME.cheats` | The cheats of the game, as text. |
| `settings` | The values of the settings. |

## Where the code is

| File | What it does |
|---|---|
| `mem.fern` | The block of memory that holds each part of the machine, and the words of its state. |
| `cpu.fern` | The processor. It decodes an opcode by its fields. |
| `bus.fern` | The address space, the timer, the buttons and the serial port. |
| `ppu.fern` | The display. |
| `apu.fern` | The sound. |
| `cart.fern` | The header of a ROM and the chips of the cartridges. |
| `tilt.fern` | The sensor and the memory of the chip MBC7. |
| `shake.fern` | The motor of the phone, which follows that of a cartridge. |
| `gb.fern` | The machine: it starts a ROM, runs it for a count of cycles, takes the buttons, and gives the picture and the sound. |
| `console.fern` | The machines behind one face. The header of a ROM tells which machine runs it. |
| `advance/gba.fern` | The second machine: it starts a ROM, runs it, takes the buttons, and gives the picture and the sound. |
| `advance/arm.fern`, `advance/thumb.fern`, `advance/cpu.fern` | The processor of the second machine: the long instructions and the short instructions. |
| `advance/bios.fern` | The calls of the system. |
| `advance/bus.fern`, `advance/io.fern`, `advance/state.fern` | The address space, the registers and the block of memory of the second machine. |
| `advance/waits.fern` | The time of an access to each part of the address space. |
| `advance/spin.fern` | The loops in which a program waits. The machine counts the time of a turn that changes nothing, and does not run it. |
| `advance/video.fern` | The display of the second machine. |
| `advance/audio.fern` | The sound of the second machine. It uses `apu.fern` for the four channels. |
| `advance/timer.fern`, `advance/dma.fern`, `advance/copies.fern`, `advance/devices.fern` | The timers, the copies of memory, and the step that moves the parts with the clock. |
| `advance/save.fern`, `advance/rtc.fern` | The memory and the clock of a cartridge. |
| `advance/motion.fern` | The motor and the sensors of a cartridge of the second machine. |
| `block.fern` | The block of memory of a machine, and the sound that waits in it. All machines from the third use it. |
| `nes/nes.fern` | The third machine: it starts a ROM, runs it, takes the buttons, and gives the picture and the sound. |
| `nes/cpu.fern`, `nes/bus.fern`, `nes/state.fern` | The processor, the address space and the block of memory of the third machine. |
| `nes/ppu.fern`, `nes/apu.fern`, `nes/extra.fern` | The display and the sound of the third machine, and the sound that a chip of a cartridge adds. |
| `nes/cart.fern`, `nes/banks.fern` | The header of a ROM of the third machine, and the places of its banks. |
| `nes/plain.fern`, `nes/mmc.fern`, `nes/mmc5.fern`, `nes/counters.fern` | The chips of the cartridges of the third machine. |
| `snes/snes.fern` | The fourth machine: it starts a ROM, runs it, takes the buttons, and gives the picture and the sound. |
| `snes/cpu.fern`, `snes/bus.fern`, `snes/state.fern` | The processor, the address space with the copies and the clock, and the block of memory of the fourth machine. |
| `snes/ppu.fern`, `snes/draw.fern`, `snes/layers.fern`, `snes/objects.fern`, `snes/row.fern` | The registers of the display, the line of the picture, the backgrounds, the objects and the row of dots of a layer. |
| `snes/solver.fern`, `snes/second.fern`, `snes/plotter.fern` | The chips DSP-1, SA-1 and Super FX of a cartridge. |
| `snes/unpack.fern`, `snes/lister.fern` | The chips S-DD1 and OBC1 of a cartridge. |
| `snes/spc.fern`, `snes/boot.fern`, `snes/dsp.fern` | The sound processor, its start and the sound chip. |
| `snes/cart.fern` | The header of a ROM of the fourth machine, and the places of its banks. |
| `sega/sega.fern` | The fifth machine: it starts a ROM, runs it, takes the buttons, and gives the picture and the sound. |
| `sega/cpu.fern`, `sega/bus.fern`, `sega/state.fern` | The processor, the address space with the ports, and the block of memory of the fifth machine. |
| `sega/vdp.fern`, `sega/classic.fern`, `sega/psg.fern` | The display, its first modes, and the sound of the fifth machine. |
| `sega/light.fern` | The light gun of the fifth machine. |
| `sega/cart.fern` | The header and the mark of a ROM of the fifth machine, and the places of its banks. |
| `fine.fern` | The picture with 512 dots in a line, or with the lines of two half pictures, for the fourth and the sixth machine. |
| `drive/drive.fern` | The sixth machine: it starts a ROM, runs it, takes the buttons, and gives the picture and the sound. |
| `drive/cpu.fern`, `drive/bus.fern`, `drive/port.fern`, `drive/state.fern` | The main processor, its address space, that of the sound processor with the ports of both, and the block of memory of the sixth machine. |
| `drive/vdp.fern`, `drive/rows.fern`, `drive/fm.fern` | The display with its copies, the line of the picture, and the FM sound of the sixth machine. |
| `drive/cart.fern`, `drive/serial.fern` | The header of a ROM of the sixth machine, its banks, and its memory with that of a serial line. |
| `gun.fern` | The point and the trigger of the light gun, in one word. |
| `mouse.fern` | The finger that moves the mouse, and the bits that the mouse sends. |
| `patch.fern` | The patches in the formats IPS, BPS and UPS. |
| `tape.fern` | The last states of the machine, to turn the game back. |
| `meter.fern` | The times of the line of TIMES. |
| `slots.fern` | The files of the slots, with their pictures. |
| `archive.fern` | The ROM or the patch in a ZIP file. |
| `cheats.fern` | The codes of cheats, and what they change in a machine. |
| `cable.fern`, `advance/cable.fern` | The serial ports, and the cable between two machines. |
| `party.fern` | The game of two persons: the search, the code, the states and the buttons of each step. It does no input and no output. |
| `wire.fern` | The network of that game. |
| `backup.fern` | The file with the saves of all games. |
| `demo.fern` | The ROM of the app. |
| `free.fern` | The free games and their addresses. |
| `panel.fern` | The places of the display and of the buttons, and the buttons below the fingers. |
| `keys.fern` | The keys and the sticks of keyboards and controllers. |
| `typing.fern` | The keyboard on the pages that take a text. |
| `roam.fern` | The way of a controller from one part of a page to the next. |
| `ui.fern` | The look of each page and the launcher icon. It draws on a frame and does no other I/O. |
| `control.fern` | The behaviour of the app on its events: the fingers, the keys, the frames of the display and the files. Each input and output goes through a `Device`. |
| `../gpu.fern` | The GPU makes the picture of the machine larger and draws the frame of the app on it. The app draws its frame again only when the frame changed. Fern Salvo uses it also. |
| `app.fern` | The NativeActivity. It gives `control.fern` the device of the phone. On a phone with no OpenGL ES 2, the app draws each frame with the CPU. |
| `testrom.fern` | Small ROMs for the tests. |
| `../secure.fern`, `../tcp.fern` | The keys and the messages between two phones. The walkie-talkie uses them also. |
| `../document.fern` | The pickers of Android for a document and for a new document, and the bytes of the document. |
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
results. It checks each part of the table above. `gba_test.fern` does the
same for the second machine, `nes_test.fern` for the third and
`snes_test.fern` for the fourth. `patch_test.fern` checks the patches and
the ZIP files, and `tape_test.fern` the tape and the slots.
`cheats_test.fern` checks one code or more of each kind. `party_test.fern`
runs two apps side by side with a cable and with two pads.

The cable ran the battle of two persons of the free game Apotris. Each of 17
games and programs also ran for 400 steps on two phones of a test, with random
buttons. The memory of the consoles was the same after each step.

The first three machines ran 1327 free programs from the Homebrew Hub of
gbdev.io for 1495 frames, with the same buttons. A script compared six
pictures of each program with those of mGBA, Gambatte or Nestopia, and it
permitted four frames before or after. For 887 programs, 99% or more of
the dots were the same in all six pictures. For 1242 programs, this is so
for the first two pictures. A look at the largest differences found games
that take numbers at random, and demos that are some frames apart. Those
ROM files are not in the repository.

These differences stay:

- The program Superconnard reads the memory during a copy to the objects,
  and finds that this machine is not a console.
- The console loses a write to the memory of the display while it draws a
  line, and this machine does not.

During the work on the machine, it also ran six public test ROMs. The
ROMs `cpu_instrs`, `instr_timing`, `mem_timing` and `halt_bug` of Blargg
passed. The pictures of `dmg-acid2` and `cgb-acid2` of Matt Currie were
the same as their reference pictures. Those ROM files are not in the
repository.

The second machine ran six public test ROMs of Julian Smolka: `arm`,
`thumb`, `memory`, `sram`, `flash64` and `flash128`. Each one passed. The
ROM `bios` of that set passes too: it looks at the values that a program
gets when it reads the ROM of the system.

The second machine also ran 43 games from the Homebrew Hub of gbdev.io
that their makers give with their source. Each game ran for 1800 frames
with the same buttons on this machine and on mGBA. For 41 of them, the
pictures of this machine were at most one frame before or after the
pictures of mGBA. Most of those pictures were the same in each pixel.
Those ROM files are not in the repository.

The processor also passed the ROMs `ARM_Any` and `THUMB_Any` of the
FuzzARM set. It passed the pages of the long instructions of
`armwrestler`.

The 34 examples of the Tonc guide of Jasper Vijn drew their pictures. No
person compared those pictures with a console. Those ROM files are not in
the repository.

The third machine ran the public test ROM `nestest` of Kevin Horton. Each
of its 8991 lines of registers and cycles was the same as in the log of
that ROM. The machine also ran 50 test ROMs of Blargg for the processor,
the display, the sound and the chip MMC3. It passed 48 of them. The other
two test the first revision of the MMC3, and the colours of one console
when its power comes on.

The program Zap Ruder of Damian Yerrick found the light gun at its place on its
menu. Its tests of the two axes, the trigger and a ball also found it.

The third machine ran 24 games and tools from the Homebrew Hub for 1500 frames, with the
same buttons as the emulator Nestopia. Most of their pictures were the
same in each dot. The others were a frame apart, or had numbers that the
game takes at random. Those ROM files are not in the repository.

The fourth machine ran programs of random instructions, and the registers
after each one were compared with those of the emulator bsnes. For the
main processor, all of 4096 results were the same. For the sound
processor, 2006 programs ran, and only three opcodes for one bit had other
results. The emulator Snes9x gives the same results as this machine for
those three.

Random settings of the display made pictures on this machine and on bsnes.
Most of the pictures were the same in each dot. The differences are in
these parts:

- The mosaic effect in the modes with 512 dots.
- The scroll of a column in the mode 6.
- The first dot of a line in the modes with 512 dots.

The other emulators do not agree with each other in the first two parts.

The machine also ran 16 homebrew programs with the same buttons as Snes9x.
A comparison by eye found no wrong picture. The sound of one program was
compared with bsnes, one sample at a time. The samples were the same, but
four notes started up to half a millisecond earlier. Those ROM files are
not in the repository.

The fifth machine ran the public test ROM ZEXALL of Frank Cringle, in its
form for the Master System. The ROM tests the results and all the flags of
the processor. Each group passed.

The fifth machine also ran 96 homebrew programs from SMS Power for 1495
frames, with the same buttons as the emulator Genesis Plus GX. For 64 of
them, all six pictures were the same in each dot. The others were a frame
apart, had numbers that the game takes at random, or do not start on that
emulator. Those ROM files are not in the repository.

The sixth machine ran 90,000 random instructions of the 68000 and the same
ones on a different emulator. The registers and the flags were the same, but
for flags that the maker calls undefined.

The sixth machine also ran 74 demos for 1495 frames, with the same buttons as
the emulator Genesis Plus GX. For 14 of them, all six pictures were the same
in each dot. Most of the others were some frames apart. A comparison by eye
found one wrong picture and one wrong line, and both are correct now. The
sound of the demos has the same mix of low and high notes, within 6 percent.
Those ROM files are not in the repository.

Random codes of cheats changed the memory of small programs on this app and
on a different emulator: Gambatte, mGBA, Nestopia and Snes9x. For three of
the consoles, all of the results were the same. For the Game Boy Advance, 8
of 400 were different. In three of those, this app compares two numbers with
their sign, as the documents of CodeBreaker tell. In the others, mGBA took
the code for one of a different device.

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
