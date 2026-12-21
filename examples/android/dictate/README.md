# A keyboard with voice-to-text on the phone

This is the keyboard of issue #20956: an input method that writes what a
person says into the text field that has the focus. The recognition runs
on the phone, and no audio and no text leaves it.

The app is not complete. This directory has its parts as they land:

- `transcript.fern` keeps the text of one dictation. The recognizer gives
  partial results while the person speaks, and then a final result. The
  module gives the edits for the editor: a partial result replaces the
  provisional text, a final result commits one time, and a cancel discards
  the provisional text. The text before the cursor decides the space and
  the capital letter of the first word.

Run the tests on the computer:

```sh
fern -o transcript_test examples/android/dictate/transcript_test.fern
./transcript_test
```
