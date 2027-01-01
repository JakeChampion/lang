# Edit

Fern Edit is an editor for Fern programs that runs on a phone. It checks a
program while the person types, builds it, and runs it. The compiler, its
language server and the standard library are in the APK, so the app needs no
network and has no permissions. It is a NativeActivity with no Java code of
its own.

```sh
scripts/fern-embed-stage build/embed
fern -O -embed build/embed -apk fern-edit.apk examples/android/edit/app.fern
adb install fern-edit.apk
```

The first start makes three programs: `hello.fern`, `guess.fern`, which
reads its input, and `life.fern`. The files stay in the private directory of
the app, and Android removes them with the app.

## What it does

- The list of the files opens, makes and removes files. A name such as
  `game/main.fern` makes a directory.
- A tap puts the caret at a letter. A long press selects a word, and a handle
  at each end moves the selection.
- The row above the keyboard has the signs of Fern that a phone keyboard
  hides, and Undo and Redo.
- The menu has the clipboard, the definition and the type of a name, comments,
  the indent, the outline and the formatter.
- The line of a problem shows in red, and its message shows below the text.
- The words that can follow show above the signs.
- The app saves each change.

The Run button builds the file and runs it. It uses `main.fern` of the same
directory when the file has no `main`. The console shows the output, sends
lines to the program, and stops it. A tap on an error of the build goes to its
place.

A hardware keyboard works also. Ctrl and R runs the program, and Ctrl and `/`
makes a comment. Ctrl and A, C, V, X, Z, Y or F does what it does in other
editors.

## How it runs a program

Android does not let an app with a target of API 29 or later execute a file
that it wrote. The app starts such a file with the loader of the system,
`/system/bin/linker64`, which maps the file. `std/process` does this, and the
compiler writes the headers that the loader needs. If a phone refuses that
also, the app runs the program with the interpreter of the compiler, and the
console says so.

The interpreter was more than 100 times slower for a loop with arithmetic.

## The parts

| File | Contents |
|---|---|
| `document.fern` | The text, the caret, the selection, the undo steps and the search. |
| `colors.fern` | The colors of a line. |
| `wrap.fern` | The rows of the screen for the lines of the text. |
| `server.fern` | The messages to the language server and from it. |
| `tools.fern` | The command lines of the compiler, and the output of a program as text. |
| `machine.fern` | The processes of the server and of the program. |
| `projects.fern` | The files. |
| `page.fern` | The state of the app, its messages, and what it asks of the phone. |
| `view.fern` | The screen for the state. |
| `program.fern` | The app as a program of `std/android/ui`. |
| `app.fern` | The activity. It gives `program.fern` the phone. |

Only `app.fern` calls Android. The tests run the other files on the host.
`whole_test.fern` runs the editor with a real compiler: it types an error,
reads the message, corrects it, and runs the program.

## Measurements

These numbers are from an x86-64 computer and not from a phone. The time of a
check is from the change to the answer of the server.

| Program | Check after a change | Memory of the server | Build |
|---|---|---|---|
| `hello.fern` | 1 ms | 27 MB | 10 ms |
| 1,000 lines | 55 ms | 37 MB | 60 ms |
| 10,000 lines | 270 ms | 58 MB | 350 ms |
| `examples/android/counter` | 4.7 s | 223 MB | 5.1 s |

A key in a file of 10,000 lines takes 0.7 ms in the editor. A frame takes
0.2 ms without its pixels.

The app stops the server when the system needs memory and when the app goes
out of view. The next change starts it again.

## What it does not have

- It does not read or write files of other apps, and it has no Git.
- It does not build an APK on the phone.
- It opens one file at a time.
