# A keyboard with voice-to-text on the phone

This is the keyboard of issue #20956: an input method that writes what a
person says into the text field that has the focus. The recognition runs
on the phone, and no audio and no text leaves it.

The app is not complete. It has the keys, the microphone and the flow of
a dictation. Three recognizers can give the words. The speech model in
Fern does it when the phone has its files. If not, the speech
recognizer of the phone does it, when the phone has one that does all
its work on the phone (Android 12 and later). On each other phone a stub
takes its place.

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

- With the model in Fern, the text comes after the speech ends, not
  while the person speaks.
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

## The speech model in Fern

`moonshine/` has the Moonshine streaming speech model in Fern. The
keyboard uses it when the phone has the files of the model.

- `std/ai/files` loads the tensors of the model. It reads the file one part at a time.
- `model.fern` has the encoder and the decoder. The encoder reads audio
  at 16000 samples for each second. The decoder gives one token at a
  time.
- `std/ai/tensor` has the kernels that the layers are made of.
- `vocabulary.fern` gives the text of the tokens.
- `engine.fern` copies the files of the model with a check of their
  checksums, and gives the text of a recording.

The model is `UsefulSensors/moonshine-streaming-tiny` on Hugging Face,
at the commit `f8e9dfd8c562c257c151a907b7b7f2fe8ff8511a`. Its licence
is MIT. The repository does not have the weights: the file is 176 MB.

| File | SHA-256 |
| --- | --- |
| `model.safetensors` | `0ab3443dabd95a4afb35f0a26155428c03b7c3c450fa6923ffdac4510ba3d040` |
| `tokenizer.json` | `28bbc54a47dfa33673affa26010f23ac452685b18c76e81451d9b3ea25a54d54` |

The reference is the implementation in the `transformers` library
(`models/moonshine_streaming`, Apache-2.0). `moonshine_test.fern`
compares the Fern model with it. `moonshine/testdata/make.py` made the
two files of that test with the reference: a small model with random
weights, and the values that the reference gives for it.

`moonshine_tool.fern` runs the model on a file of audio with one channel
and 16000 samples for each second. A file whose name ends with `.flac` is
FLAC with 16 bits for each sample. Each other file has 32-bit floats in
little-endian order. With `--tokens`, the tool also prints the token
numbers.

```
fern -o moonshine_tool moonshine_tool.fern
./moonshine_tool model.safetensors tokenizer.json speech.f32
```

The tool prints the text, then one line of measurements that starts with
`stats: `. `docs/AI-BENCHMARKS.md` has the meaning of each key and the
baseline.

### The model on the phone

The app has no permission for the network, so it cannot get the files
of the model. Put the two files in the directory of the app on shared
storage, and then open the app:

```
adb push model.safetensors /sdcard/Android/data/dev.fern.dictate/files/
adb push tokenizer.json /sdcard/Android/data/dev.fern.dictate/files/
```

The page of the app shows COPYING THE SPEECH MODEL. The app copies each
file to its private directory only when the checksum of the file is
correct. Then the page shows THE SPEECH MODEL IS READY, and you can
delete the two files from shared storage.

With the model, the keyboard records the speech in memory, at most 60
seconds. At the STOP key or at a pause of 1.8 seconds, a second process
makes the text, and the keyboard commits it. The recording does not go
to a file.

No test runs this path on a phone or on the emulator.

On one x86-64 computer, 10.4 seconds of speech took 2.3 seconds in the
encoder and 1.4 seconds in the decoder (`docs/AI-BENCHMARKS.md`).
`scripts/ai-checkpoints check` compares the tokens of a recording with the
tokens of the reference, with the real weights (`docs/AI-RUNTIME.md`). The model reads the full audio at one time. It
does not give text while the person speaks.
