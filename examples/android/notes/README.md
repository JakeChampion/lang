# Fern Notes

This app is for notes and drawings, with a pen or a finger. A page has no end: two fingers move it and make it larger or smaller. The app has no permission, and a note goes out of the phone only when a person shares it.

## What it does

- A pen draws a line that follows its pressure. A finger draws a line of one width.
- A marker has a colour that shows the ink below it.
- The eraser takes away each line that it touches. The eraser end of a pen does the same.
- The selection tool selects the lines inside a loop, or the line below a tap. A finger then moves them. The buttons copy them or delete them.
- Undo and redo go through the last 200 changes of a page.
- The palm of the hand draws nothing while a pen is in use. After the first touch of a pen, a finger only moves the page. The switch "A finger draws" changes this.
- The app saves a note 1.5 seconds after the last line, and when the app goes away. After a new start, the same note is open.
- The list shows a picture of each note. Hold a note to rename it or to delete it.
- A note goes to another app as a PNG picture or as a PDF file with pages of A4. A sheet of the PDF file ends between two lines of text. The phone keeps a copy in `Pictures/Fern Notes` or `Documents/Fern Notes`.
- The page and its inks follow the dark theme of the phone. Black ink is white on a dark page.

## How it draws

The lines of a page are curves, not pixels. `stage.fern` draws them on tiles of 256 by 256 pixels. The tiles are textures of the GPU, and a frame puts the tiles at the place of the page. A line that the finger draws now changes only the tiles below it. Thus a page with many lines costs the same as an empty one while a person writes.

Android gives all samples of a pen between two frames, and the app uses each one. So a fast line stays round.

The display shows a frame some milliseconds after the app draws it, and the pen moves in that time. Thus `ahead.fern` guesses the next place of the pen from its last 30 ms, and the frame draws the line to that place. The guess goes 16 ms ahead at most. It is only on the screen. The next frame replaces it, and the note does not get it. When the finger stops, the guess goes away.

The page "How late is the line?" has the delay of the last 600 frames that had a line. Android gives the time of each place of the finger and the time when the display showed a frame. The difference is the delay. Tap the color button, and then the name of the page.

While two fingers zoom, the GPU makes the tiles larger or smaller. When the fingers lift, the app draws new tiles for the new size, the middle of the window first.

When a finger moves selected lines, the app draws them one time on tiles with no paper. Then each frame only puts these tiles at a new place. They stay until the page below has the lines again.

## Limits

- The app does not use the angle of the pen.
- Android 9 and earlier cannot share a note.
- The PDF file has pictures of the ink at 150 dots for each inch, not curves.
- The line can be some milliseconds behind the pen. There is no measurement of this time on a phone yet. The page "How late is the line?" measures it.

## The files

| File | What it has |
|---|---|
| `ink.fern` | A line: its curves, its edge, and the pixels that it covers. |
| `doc.fern` | A page: its lines, undo and redo, and the format of its file. |
| `hand.fern` | The fingers and the pen: what draws, erases and selects, and what moves the page. |
| `ahead.fern` | The guess of the next place of the pen. |
| `pace.fern` | The delay of the line on the display. |
| `paper.fern` | The colours of a page, and the pixels of a part of it. |
| `stage.fern` | The tiles of the page on the GPU. |
| `shelf.fern` | The files of the notes. |
| `notes.fern` | The program of `std/android/ui`: its state and its pages. |
| `send.fern` | A note as a PNG picture or a PDF file. |
| `icons.fern` | The pictures of the buttons. |
| `app.fern` | The phone. |

## Tests

`ink_test.fern`, `ahead_test.fern`, `pace_test.fern`, `hand_test.fern`, `send_test.fern` and `notes_test.fern` run on a computer:

```
fern -run examples/android/notes/notes_test.fern
```

`gpu_test.fern` compares the tiles with the same page in one piece, with the OpenGL ES of Mesa. `emulator_check.py` draws a line on an Android emulator and shares the note.
