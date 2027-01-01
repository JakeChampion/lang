# Fern on Android — building a JNI `.so` and packaging an APK

An app with no Java code runs in NativeActivity through `std/android`, and
`fern -apk` writes the signed APK with no Android SDK.

Start a new app with `std/android/ui`. The app gives a state and two
functions. `view` makes a tree of elements from the state, and `update`
changes the state for each message. The module does the layout, the drawing
on the GPU, the touches, the lists that scroll, the dark theme and the
accessibility tree.

[`counter/`](counter/README.md) is the smallest such app, and
[`todo/`](todo/README.md) has a text field and a list that scrolls.
[`ask/`](ask/README.md) asks a language model that runs on the phone.
`std/android/ui/sim` runs the three in tests on the host. The
[Android guide](https://fern-lang.netlify.app/android/) explains each part.

`native/` is the smallest app that draws its own pixels. [`fluid/`](fluid/README.md)
is a fluid simulation that runs in its own OpenGL ES shaders, and it is a
live wallpaper also. [`stopwatch/`](stopwatch/README.md),
[`walkie/`](walkie/README.md), [`plex/`](plex/README.md), a Plex client,
and [`paper/`](paper/README.md), a home screen, are complete apps. They share the dot font of
`matrix.fern` and the look of `look.fern`.

[Fern Music for Plex](plexmusic/README.md) plays the music libraries of a
Plex server. It gets the file of each track as it is on the server, and the
decoders of [`tune/`](tune/README.md) play it.

[Fern Dim](dim/README.md) makes the screen darker than the lowest brightness
of the phone. It draws over each app from an accessibility service, and it
has a Quick Settings tile, a schedule and a pause for bright places.

[Fern Notes](notes/README.md) is for notes and drawings with a pen or a
finger. It draws each page as tiles on the GPU, and it follows the pressure of
the pen.

[Fern VPN](vpn/README.md) blocks the names of ads and trackers, with no
server or in a WireGuard tunnel. Its protocol, its block lists and its packet
loop are Fern code.

[Press](press/README.md) converts and compresses images, with the JPEG
and PNG encoders of the standard library and the WebP encoder of the phone.

[Fern Photos](photos/README.md) is a gallery of the photos and the videos of
the phone, by day and by album. The decoders of the standard library make its
small pictures in workers, and Android makes those of videos and HEIC photos.
A model on the phone finds photos by words.

[Fern Sensors](ble/README.md) is a Bluetooth LE sensor logger. It finds
heart rate, cycling, running and temperature sensors, and it shows their
values. It records a session, and it writes the session as a CSV file and a
FIT file.

[Fern Synth](synth/README.md) is a synthesizer. Its keyboard takes each
finger, and a pad sets its filter. The sound has 16 voices with
oscillators, a filter and envelopes, all in `@norc` code that the audio
thread of the phone calls.

[Fern Breaker](breaker/README.md) is a game. A ball breaks a wall of
bricks, and the bricks drop items that change the ball and the paddle. It
has the dot-matrix look of the stopwatch, and it draws each frame of the
display on the window with no GPU.

[Fern Pinball](pinball/README.md) is a game. Two flippers keep a ball on a
table with bumpers, slings, targets, lanes and a saucer that gives more
balls. It has the same look as Fern Breaker. The Fern games share their
pages (`arcade.fern`), their table of scores (`scores.fern`) and the tones
of their sounds (`tone.fern`).

[Fern Snake](snake/README.md) is a game. A swipe turns a snake that eats,
grows and becomes faster. Foods in a short time make a chain that
multiplies the score.

[Fern 2048](twenty48/README.md) is a game. A swipe moves each tile of the
board, and two equal tiles that meet become one. The player can undo the
last 10 moves. It has boards of three sizes, a board of the day, puzzles,
games for two players, and a film of each game. A player can share a game with
a link, and the phone can show the board as a live wallpaper.

[Fern Blocks](blocks/README.md) is a game. Pieces of 3 to 5 blocks fall
into a well, and a row with no gap goes away. A bomb takes the rows next
to it.

[Fern Shooter](shooter/README.md) is a game. A ship shoots the foes that
come down in waves. The foes leave drops for the gun of the ship, shields
and bombs, and each 5th wave has a boss.

[Fern Salvo](salvo/README.md) is a game in landscape, with the pixels and
the colors of a 16-bit console. A ship flies to the right through five
stages. It charges a beam, and it has a pod that it sends away and calls
back. A boss is at the end of each stage. Its music is Fern code also.

[Fern GB](gb/README.md) is an emulator of the Game Boy, Game Boy Color,
Game Boy Advance, NES and SNES consoles. The processor, the display and the
sound of each machine are Fern code. It runs a ROM file that the person
chose with the picker of documents (`document.fern`, which Press uses also).

[Fern Scan](scan/README.md) is a scanner of codes and of documents. It
reads each symbol that the back camera sees, and it keeps a list of the
messages. It also finds the page of a document in the picture, and makes
a PDF file of the pages. The detectors and the decoders are those of the
standard library.

[Fern Read](read/README.md) is a reader of EPUB books and of PDF files.
It makes the pages of a book with `std/epub/page`, and it draws each
glyph with `std/truetype`. It draws a page of a PDF file with
`std/pdf/render`. It opens a file that a different app gives it.

[Fern Map](map/README.md) is a map of vector tiles. It makes the triangles of
each tile with `std/tessellate`, and the GPU draws them at any size, turn and
lean. It gets the tiles on demand and keeps them. It finds the way by car, by
public transport, on foot and by bicycle. With a map file it needs no network.

[`nfc/`](nfc/README.md) is an NFC tool. The phone is a loyalty card for a
reader. It reads a tag and the loyalty card of a second phone, and it
writes a text or a link to a tag. It reads the chip of a passport. It also
has libraries for NDEF messages, BER-TLV data objects, the commands of a
card, and an e-passport chip. Its tests run on the host.

[Story Deck](yoto/README.md) uses `std/android/ui` to browse and control Yoto players.

[Fern Terminal](terminal/README.md) is a terminal emulator. It runs the
shell of the phone on a pseudo-terminal, and its parser and its screen are
Fern.

Fern also compiles to a native, position-independent shared object that an
Android app with Java code loads with `System.loadLibrary`. This directory
shows the smallest JNI library.

## 1. Build the shared object (verified in CI)

```sh
# arm64 device:
fern -target arm64-android -shared -jni-java java \
     -o libfern.so examples/android/fern_jni.fern

# x86-64 emulator: -target x86-64-android (same flags)
```

This emits an `ET_DYN`, W^X, position-independent `.so`. Its dynamic symbol
table has the exported functions, and it has the section headers that
Android's loader checks. An APK ships it as `lib/arm64-v8a/libfern.so`.
`internal/testing/e2e/shared_lib_test.go` and `TestAndroidJNIExampleBuilds`
test the build and the JNI ABI. The same file loads a library on the host
with `dlopen` and calls it.

Android discards the stderr of an app. On the Android targets, each line
that Fern writes to stderr also goes to logcat at priority W. A `std/log`
record is such a line. An abort report goes to logcat at priority F. The tag is
`fern`, so `adb logcat -s fern` shows them.

`@jni` binds a Fern function to a Java native method. Its arguments are the
Java class and the Java declaration:

```fern
@jni("dev.fern.demo.Native", "int charCodeAt(String, int)")
pub function char_code_at(env: jni.Env, thiz: jni.Object, s: jni.Object, i: i32): i32 {
```

The function takes the `JNIEnv*` and the `jobject` (or the `jclass` of a
`static` method) first, then the Java arguments. The `JNIEnv*` is a `jni.Env`
of `std/jni`, or a `usize`. Each Java type has the Fern
type in this table, and the compiler refuses a different one. The wrapper
extends a `byte` or a `short` with its sign and a `char` with zeros, so the
Fern function gets the Java value:

| Java | Fern |
|---|---|
| a reference, such as `String`, `Object` or `int[]` | `jni.Object`, a `usize`, or a struct with one `usize` field |
| `bool` | `u8` |
| `byte`, `char`, `short`, `int` | `i32` |
| `long` | `i64` |
| `float`, `double` | `f32`, `f64` |

The compiler exports each method under its JNI symbol, so `-export` is not
necessary. `-jni-java DIR` writes the Java class of each bound class under
`DIR`, with its `native` declarations and the `System.loadLibrary` call.

The class argument can be a Java class head, so that a class implements a
listener interface or extends a framework class. For example,
`@jni("dev.fern.demo.Tick implements java.lang.Runnable", "void run()")`.
Name the head on one method of the class. The other methods of the class
can give the name alone. Give an object type of a method with its full name,
such as `android.content.Intent`. `String` and `Object` are the two
exceptions.

The head can give the parameters of the constructor after the name of the
class. The constructor gives each parameter to the constructor of the
superclass, in the same order. For example,
`@jni("dev.fern.demo.Board(android.content.Context) extends android.view.View", "void onDraw(android.graphics.Canvas)")`
declares a view that Java code makes with `new Board(context)`. A head with
parameters must name a superclass.

A superclass that is an inner class takes its outer instance as the first
argument of its constructor. Mark that parameter with `outer`. For example,
`@jni("dev.fern.demo.Paper(outer android.service.wallpaper.WallpaperService) extends android.service.wallpaper.WallpaperService$Engine", "void onVisibilityChanged(boolean)")`.
Only the first parameter can have the mark. The Java source of `-jni-java`
then calls `a0.super()`, and the DEX constructor is the same with or without
the mark. Do not mark the parameter of a static nested class.

`-jni-dex FILE` writes the bound classes to a DEX file, with no Java source.
Each class gets a public constructor and a static initializer that calls
`System.loadLibrary`. `fern -apk` uses this flag. An app with `@jni` classes
gets `classes.dex`, and a class that extends `android.app.NativeActivity` is
its activity. `tests/android/dex` is an example that the emulator lane runs.

To call back into the JVM, use `std/jni`. Its typed wrappers, such as
`jni.get_version`, `jni.find_class` and `jni.int_field`, take a
`jni.Object` for each Java reference. A program cannot make a `jni.Object`
from a number in safe code. The lookups take Fern strings, for example
`jni.find_class(env, "java/lang/String")`. To return a Java string, use
`jni.new_string(env, s).raw()`. These functions free their temporary C copies.
For a C function that keeps a `const char*`, make it with `jni.cstr`, and
free it with `jni.free_buffer` in an `unsafe` block.

A call that makes a local reference gives a `jni.Local`, or a `jni.LocalClass`
for a class. Delete it with `jni.delete_local_ref` or `jni.delete_local_class`.
These functions refuse each other kind of reference, such as an argument of
the native method. The other calls take `.object()`, or `.borrow()` for a class.

To call a C function of an NDK library, such as `liblog.so` or
`libandroid.so`, declare it with `@import("liblog.so", "__android_log_write")`
on a function with no body. The library loads with the `.so`.

To give C a pointer to a Fern function, as a C callback, declare
`@callback("on_input") function on_input_entry(): usize;` with no body. The
declaration returns the address of the C entry of `on_input`. The entry takes
and returns the C types of the parameters and the result of `on_input`, as an
`-export` entry does. The entry is not a dynamic symbol.

To **invoke** a Java method, resolve a `jmethodID` with `jni.get_method_id`.
Pack the arguments with `jni.jvalues`. Then call `jni.call_int_method_a`,
`call_object_method_a` or another method of the fixed-arity
`Call<Type>MethodA` family. Free the arguments with `jni.free_args`.

## 2. The Java side

`-jni-java` writes `java/dev/fern/demo/Native.java` for this example: a
class with one `native` method for each `@jni` function. Compile it with the
rest of the app, in Java or in Kotlin.

An app with no Java code at all needs no class of its own: `std/android`
runs it in NativeActivity, as in `native/`, `stopwatch/` and `walkie/`.

## 3. Package the APK

`fern -apk` packages an app with no Java code. By default it stores each
library, aligned for 16 KB pages, and the manifest sets
`android:extractNativeLibs` to false. Android then maps the library from
the APK, and the installed app is the APK alone. `-apk-compress` deflates
the libraries, and Android extracts them at install. The file is smaller,
but the installed app is the APK and the libraries:

| stopwatch | APK file | installed |
|---|---|---|
| stored (default) | 589 KB | 589 KB |
| `-apk-compress` | 131 KB | 131 KB and 280 KB for the library of the ABI |

The Android emulator check records exact measurements for both library forms
in `native/installed-size.json` and `native-compressed/installed-size.json`
inside the `fern-stopwatch-emulator` CI artifact. Each record includes the
download file size, and the APK and extracted library sizes on the device.
It includes also the allocated storage of the installation directory before
the app starts.
The measurements exclude app data. They distinguish file sizes from allocated
storage. Directory and block allocation can make these totals differ.

Use the default for an app from a store, which compresses the download
itself. Use `-apk-compress` for an APK that people download as a file.

For an app with a Java
shell, use the Android SDK: `aapt` for the resources, `javac` and `d8` for
the Java code, `zipalign`, then `apksigner`. With Gradle, put the `.so` in
`src/main/jniLibs/arm64-v8a/` of a standard app module, and the generated
`Native.java` in its sources.

## What's validated where

| piece | validated here | needs your SDK/device |
|---|---|---|
| Fern → arm64/x86-64 `.so` with JNI exports | ✅ (CI) | |
| JNI method ABI (`env`/`thiz`/args, `jint` return) | ✅ (host dlopen) | |
| `JNIEnv` method dispatch via `std/jni` | ✅ (fake-env dlopen) | |
| section headers that Android's loader checks | ✅ (`sharedImageCheck`) | |
| `fern -apk` packaging | ✅ (`TestApk*`, and the emulator lane in CI) | |
| install + run on a device | — | ✅ |
