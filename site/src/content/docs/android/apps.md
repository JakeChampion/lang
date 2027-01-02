---
title: Download the apps
description: Install the Android apps that are written in Fern — a launcher, a Plex client, a file explorer, a music player and more — from the nightly build of the repository.
sidebar:
  order: 4
---

Each app on this page is written in Fern only. The source of each app is
in [`examples/android`][examples] in the repository.

The [nightly release][nightly] builds each app from `main` one time each
day. Each link on this page gets the newest build. The APKs run on arm64
phones and on x86-64 emulators.

| App | What it is | Download | Source |
|-----|------------|----------|--------|
| Paper | A minimal home screen | [`fern-paper.apk`][paper] | [`paper`][paper-src] |
| Fluid | A fluid simulation on the GPU | [`fern-fluid.apk`][fluid] | [`fluid`][fluid-src] |
| Plex | A Plex client for phones and TVs | [`fern-plex.apk`][plex] | [`plex`][plex-src] |
| Music for Plex | A music player for the music libraries of a Plex server | [`fern-plexmusic.apk`][plexmusic] | [`plexmusic`][plexmusic-src] |
| Files | A file explorer with SMB and WebDAV | [`fern-files.apk`][files] | [`files`][files-src] |
| Tune | A music player | [`fern-tune.apk`][tune] | [`tune`][tune-src] |
| Story Deck | An app for Yoto players | [`fern-story-deck.apk`][story-deck] | [`yoto`][story-deck-src] |
| Press | An image converter | [`fern-press.apk`][press] | [`press`][press-src] |
| Photos | A gallery of the photos and videos of the phone, with a map and a search by words | [`fern-photos.apk`][photos] | [`photos`][photos-src] |
| Loyalty | A loyalty card, an NFC reader and writer, and a passport reader | [`fern-loyalty.apk`][loyalty] | [`nfc`][loyalty-src] |
| Edit | An editor for Fern programs that checks, builds and runs them on the phone. The APK has the compiler | [`fern-edit.apk`][edit] | [`edit`][edit-src] |
| Terminal | A terminal emulator with the shell of the phone | [`fern-terminal.apk`][terminal] | [`terminal`][terminal-src] |
| Sensors | A logger of Bluetooth LE sensors | [`fern-sensors.apk`][sensors] | [`ble`][sensors-src] |
| Synth | A synthesizer with a keyboard for each finger | [`fern-synth.apk`][synth] | [`synth`][synth-src] |
| Breaker | A game: break a wall of bricks with a ball, and catch the items that fall | [`fern-breaker.apk`][breaker] | [`breaker`][breaker-src] |
| Pinball | A game: a pinball table with two flippers, bumpers, targets, lanes and more than one ball | [`fern-pinball.apk`][pinball] | [`pinball`][pinball-src] |
| Snake | A game: a snake that eats, grows and becomes faster, with a chain multiplier, red foods and rocks | [`fern-snake.apk`][snake] | [`snake`][snake-src] |
| 2048 | A game: a swipe moves the tiles, and two equal tiles become one, with undo, boards of three sizes, a board of the day with a race against your best game, puzzles, games for two players, a film of each game, links to share a game, and a live wallpaper | [`fern-2048.apk`][twenty48] | [`twenty48`][twenty48-src] |
| Blocks | A game: pieces of 3 to 5 blocks fall into a well, a full row goes away, and a bomb takes the rows next to it | [`fern-blocks.apk`][blocks] | [`blocks`][blocks-src] |
| Shooter | A game: a ship shoots waves of foes, with drops for its gun, shields, bombs, a chain multiplier and a boss | [`fern-shooter.apk`][shooter] | [`shooter`][shooter-src] |
| Salvo | A game in 16-bit pixels: a ship flies through five stages with a beam that charges, a pod that it sends away, three lasers and a boss at each end | [`fern-salvo.apk`][salvo] | [`salvo`][salvo-src] |
| GB | An emulator of the Game Boy, Game Boy Color and Game Boy Advance consoles: it runs a ROM file that the person chose, with sound, a pad and buttons for the fingers, and the files of cartridges with a battery | [`fern-gb.apk`][gb] | [`gb`][gb-src] |
| Scan | A scanner of QR codes, Data Matrix symbols, Aztec Code symbols, PDF417 symbols, barcodes and the pages of a document with the camera | [`fern-scan.apk`][scan] | [`scan`][scan-src] |
| Read | A reader of EPUB books and PDF files: pages with justified text and hyphens, the pages of a PDF file, the table of contents, and 8 sizes | [`fern-read.apk`][read] | [`read`][read-src] |
| Map | A map of the world with its streets, a terrain view with contour lines, a satellite view, 3D buildings, and a search for towns, addresses and UK postcodes. It gets the tiles on demand, and it shows the way by car, by public transport, on foot and by bicycle. With the map file of a region, it also works with no network | [`fern-map.apk`][map] | [`map`][map-src] |
| Ask | A language model that runs on the phone and can search the web. The app downloads the 1.5 GB model | [`fern-ask.apk`][ask] | [`ask`][ask-src] |
| Dictate | A keyboard with voice-to-text on the phone. It is not complete | [`fern-dictate.apk`][dictate] | [`dictate`][dictate-src] |
| Walkie | A walkie-talkie on the LAN | [`fern-walkie.apk`][walkie] | [`walkie`][walkie-src] |
| Stopwatch | A stopwatch | [`fern-stopwatch.apk`][stopwatch] | [`stopwatch`][stopwatch-src] |
| To-do | A to-do list with a text field | [`fern-todo.apk`][todo] | [`todo`][todo-src] |
| Dim | A screen that is darker than the lowest brightness, with a colour | [`fern-dim.apk`][dim] | [`dim`][dim-src] |
| Notes | Notes and drawings with a pen or a finger | [`fern-notes.apk`][notes] | [`notes`][notes-src] |
| VPN | Block lists for the names of ads, encrypted DNS, and WireGuard tunnels | [`fern-vpn.apk`][vpn] | [`vpn`][vpn-src] |
| Counter | A counter of `std/android/ui` | [`fern-counter.apk`][counter] | [`counter`][counter-src] |
| Native | The smallest NativeActivity | [`fern-native.apk`][native] | [`native`][native-src] |

## Install an app

1. Open this page on the phone and tap the download link of the app.
2. Open the downloaded file. Android asks for permission to install
   apps from the browser. Give the permission.
3. Tap **Install**.

With a computer, `adb install fern-paper.apk` does the same.

## Check a download

Each APK has a SHA-256 sum next to it in the release. Add `.sha256` to
the address of the APK to get the sum. Then compare the sum with the
output of this command:

```sh
shasum -a 256 fern-paper.apk
```

## Updates

The [notes of the nightly release][nightly] say which key signed the
APKs.

- With the release key, each nightly installs over the one before it.
  The data of the app stays.
- With a one-off key, a nightly does not install over an earlier one.
  Uninstall the app first. This deletes the data of the app.

[examples]: https://github.com/JakeChampion/lang/tree/main/examples/android
[nightly]: https://github.com/JakeChampion/lang/releases/tag/nightly
[paper]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-paper.apk
[fluid]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-fluid.apk
[plex]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-plex.apk
[plexmusic]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-plexmusic.apk
[files]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-files.apk
[tune]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-tune.apk
[story-deck]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-story-deck.apk
[press]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-press.apk
[photos]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-photos.apk
[loyalty]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-loyalty.apk
[edit]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-edit.apk
[terminal]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-terminal.apk
[sensors]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-sensors.apk
[synth]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-synth.apk
[breaker]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-breaker.apk
[pinball]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-pinball.apk
[snake]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-snake.apk
[twenty48]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-2048.apk
[blocks]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-blocks.apk
[shooter]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-shooter.apk
[salvo]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-salvo.apk
[gb]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-gb.apk
[scan]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-scan.apk
[read]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-read.apk
[map]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-map.apk
[ask]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-ask.apk
[dictate]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-dictate.apk
[walkie]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-walkie.apk
[stopwatch]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-stopwatch.apk
[todo]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-todo.apk
[dim]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-dim.apk
[notes]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-notes.apk
[vpn]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-vpn.apk
[counter]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-counter.apk
[native]: https://github.com/JakeChampion/lang/releases/download/nightly/fern-native.apk
[paper-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/paper
[fluid-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/fluid
[plex-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/plex
[plexmusic-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/plexmusic
[files-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/files
[tune-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/tune
[story-deck-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/yoto
[press-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/press
[photos-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/photos
[loyalty-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/nfc
[edit-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/edit
[terminal-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/terminal
[sensors-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/ble
[synth-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/synth
[breaker-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/breaker
[pinball-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/pinball
[snake-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/snake
[twenty48-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/twenty48
[blocks-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/blocks
[shooter-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/shooter
[salvo-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/salvo
[gb-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/gb
[scan-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/scan
[read-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/read
[map-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/map
[ask-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/ask
[dictate-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/dictate
[walkie-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/walkie
[stopwatch-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/stopwatch
[todo-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/todo
[dim-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/dim
[notes-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/notes
[vpn-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/vpn
[counter-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/counter
[native-src]: https://github.com/JakeChampion/lang/tree/main/examples/android/native
