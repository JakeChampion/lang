# A keyboard with voice-to-text on the phone

This is the keyboard of issue #20956: an input method that writes what a
person says into the text field that has the focus. The recognition runs
on the phone, and no audio and no text leaves it.

The app is not complete. It has the keys, the microphone and the flow of
a dictation. On a phone with a speech recognizer that does all its work on
the phone (Android 12 and later), that recognizer gives the words. On
each other phone a stub takes its place.

The stub does not read the audio: it gives the words "this is the stub
recognizer", one at a time. The microphone is the only permission of the
app, so the app cannot reach the network.

- `app.fern` has the two Java classes of `std/android/ime`: the service
  `Keys` that Android binds as the input method, and the view `Board` that
  shows the keys. Its activity shows how to turn the keyboard on.
- `keys.fern` has the place of each key. `board.fern` has the states of the
  keyboard: a key gives text, and the microphone key starts a dictation
  with two keys, CANCEL and STOP. `screen.fern` draws the keys.

A dictation has three modules:

- `endpoint.fern` finds the end of the speech in the samples of the
  microphone.
- `recognizer.fern` has the results that a recognizer gives, and the stub.
- `transcript.fern` keeps the text of one dictation, and gives the edits
  for the editor. A partial result replaces the provisional text, a final
  result commits one time, and a cancel discards the provisional text.
  The text before the cursor decides the space and the capital letter of
  the first word.

A dictation ends after 1.8 seconds of quiet that follow speech, so a pause
between two phrases is not the end. It ends with the line NO SPEECH after
8 seconds with no speech. A click and steady noise are not speech.

The recognizer of the phone opens the microphone itself, and it finds
the end of each phrase. After each phrase the app starts it again, until
the STOP key or until it hears no more speech. The detector of
`endpoint.fern` is for the stub, and for the recognizer in Fern.

The microphone is open only while the strip shows LISTENING, with a red
dot and a meter of the loudness. The samples go to the detector and then
leave memory. The page of the activity asks for the permission after a
tap, and not before.

These parts are not there yet:

- The recognizer of the phone is the model of the vendor. The recognizer
  that runs in Fern is not there yet.
- No test runs the recognizer of the phone: the emulator has none.
- The font has capital letters only, so the keys show capital letters.
- The enter key writes a new line. It does not do the action of the editor.
- There are no keys for digits and symbols, and a held key does not repeat.

Build the app and install it:

```sh
fern -apk dictate.apk examples/android/dictate/app.fern
adb install dictate.apk
adb shell ime enable dev.fern.dictate/.Keys
adb shell ime set dev.fern.dictate/.Keys
```

Run the tests on the computer:

```sh
for t in transcript board keys screen endpoint; do
  fern -o "$t" "examples/android/dictate/${t}_test.fern" && "./$t"
done
```

`emulator_check.py` drives the keyboard on an emulator, in the text field
of `examples/android/todo`. The Android workflow runs it.
