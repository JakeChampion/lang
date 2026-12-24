# Fern Synth

Fern Synth is a synthesizer for Android (#20874). A person plays it with
the keyboard on the screen, which takes each finger, and a pad sets the
filter of the sound.

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## Build it

```sh
fern -apk fern-synth.apk examples/android/synth/app.fern
adb install -r fern-synth.apk
```

The app asks for no permission.

## What it has

| File | Contents |
|---|---|
| `app.fern` | The Android entry: the audio stream, and the function that the audio thread calls. |
| `synth.fern` | The screen: the sounds, the filter pad and the keyboard. It has no Android call. |
| `keys.fern` | The keyboard on the screen: the place of each key, and the key at a place. |
| `engine.fern` | The sound: 16 voices, the oscillators, the filter, the envelopes, the LFO, and the ring of events. |
| `patch.fern` | A sound in seconds and hertz, the parameters that the engine gets from it, five presets, and what a MIDI message tells the engine. |
| `midi.fern` | MIDI 1.0 messages: the bytes of a stream from a controller, and the messages that the bytes make. |
| `offline.fern` | The engine with no audio device, and a WAV file of its sound. |

## The screen

The tabs at the top choose one of the five sounds. `Lower` and `Higher`
move the keyboard by one octave, from C1 to the keys above C6. With `Hold`
on, each note goes on after its key goes up.

The keyboard has as many white keys as the width of the screen permits,
from 7 to 22. A phone on its side has two octaves. Each finger plays the
key that it is on. A finger that moves to the next key plays that key, and
a key is louder near its front edge. A key goes up when its last finger
leaves it.

The filter pad sets the cutoff of the filter across it, from 80 Hz to
16 kHz, and the resonance up it. The filter stays where the finger left
it until the sound changes.

The keyboard and the pad are elements of `on_fingers` of `std/android/ui`.
Thus a person can hold a chord with one hand and move the filter with the
other.

## The stream

`app.fern` opens a stream of `audio.driven` at the rate of the phone, in
the low-latency mode, with a buffer of two bursts. The audio thread of the
phone calls `render` of `app.fern` for each burst, and `render` calls
`engine.render`. The thread of the screen puts each note in the ring of
the engine. The audio thread takes it at the start of the next chunk.

The stream stops when the app leaves the screen, and the engine stops each
sound then. One time each second, the app looks at the stream. A stream
can lose its device, for example when headphones go away. The app then
opens a new stream, and the engine gets the sound again. A stream that had
a gap gets a buffer that is one burst longer.

## The engine

The audio thread of a phone calls `engine.render`. That thread must not wait:
it takes no lock, and it does not allocate. Thus each function that `render`
reaches is `@norc`. The compiler makes sure that such a function uses only
scalars and raw memory (E102).

All the state of the engine is in one block of raw memory of `engine.SIZE`
bytes. The other threads do not write to the block. They put events in a
ring with `engine.send`: a note, a parameter, the pedal. One thread at a
time can send. The engine does the events at the start of each chunk.

A chunk is 32 frames. The envelopes, the glide, the LFO, the pitch of each
oscillator and the cutoff of each filter change one time for each chunk. The
level of a voice goes from its old value to its new value in a line. Thus
a chunk makes no step in the sound. `render` gives the frames of a chunk to
as many calls as necessary, so the size of a call does not change the sound.

A voice has these parts:

- One to four layers. Each layer has two oscillators, and the layers are
  apart in pitch.
- An oscillator makes a saw, a square, a triangle or a sine. A step or a
  corner of a wave gets a correction of two samples (polyBLEP and
  polyBLAMP). Without it, the harmonics above the half of the sample rate
  come back as wrong frequencies.
- A state variable filter, of which the low-pass output sounds. Its cutoff
  follows the filter envelope, the key and the LFO.
- Two envelopes with an attack, a decay, a sustain level and a release.

A new note takes the voice that plays the same note. If there is none, it
takes a free voice, then the released voice with the lowest level, then the
oldest voice.

`engine.render` writes two channels of `f32` samples. A level above 1 does
not go to the device: the output curve is flat at 1.

## The patches

A `patch.Patch` has the units of a person. `patch.events` makes the events
that set the parameters of the engine, for a sample rate. The engine gets
coefficients. One example is the part of a cycle that the LFO goes in one
chunk. A second example is the part of its distance that a release goes in
one chunk. A `@norc` function
cannot call `exp` or `log2` of the standard library, so the thread of the
app does that math.

The engine itself needs three functions for each chunk of each voice: 2 to
a power, a tangent and a sine. `engine.fern` has an approximation of each.
The error of `exp2` is less than one part in 100,000, which is less than
0.02 cents of pitch.

`patch.presets` gives five sounds: `Plain saw`, `Wide pad`, `Round bass`,
`Glide lead` and `Soft keys`.

## MIDI

`midi.stream()` reads the bytes of a controller. `stream.feed` gives the
messages that the bytes completed:

- Data bytes with no status byte use the status byte before them.
- A real-time byte can come in the middle of a message.
- A system exclusive message ends at the byte `F7` or at a status byte. A
  message of more than 65,536 data bytes is dropped.
- A system common message stops the running status.
- A note on with the velocity zero is a note off.

`patch.from_midi` makes the events of the engine from a message. It uses
the notes, the bend wheel and the sustain pedal (controller 64). It also
uses the controller that stops each sound at once (120) and the controller
that lets each key go (123).

## What `@norc` code is like

The issue asks for a record of each place where the `@norc` rule makes the
code bad. These are the places:

| What the engine needs | What it does now |
|---|---|
| A struct in raw memory, for a voice and for the header | A constant for the offset of each field, and `f32_at(v + V_PITCH)`. The compiler cannot find a wrong offset or a wrong type. |
| An array in raw memory, for the voices and the buffers | `block + SCRATCH_AT + n as usize * 4` at each access. |
| Two results from one function | The function writes one result to the block. The filter keeps its two states in locals for the same reason, so its loop is not a function. |
| `exp2`, `tan` and `sin` | An approximation in `engine.fern`. A `@norc` function can call a `@norc` method of a scalar, and the methods of `std/f64` do not have the mark yet. |
| A store of 16 bits | None. The engine writes `f32` samples, which a device also takes. |

The compiler had four gaps, and the change that brought the engine closes
them. A `@norc` function could not read a float from raw memory or take a
square root. It could not use an `if` that gives a value. It could not use a
`for` over a range, and it could not use a `match` on a scalar.

A typed view of raw memory is the largest gain that remains: a struct of
scalars at an address, and an array of such structs. It makes the first two
rows of the table unnecessary. Issue #21116 has the list.

## Speed

One minute of 16 voices with four layers each is 128 oscillators and 16
filters. An x86-64 server renders it in 1.75 seconds, which is 34 times the
speed of the sound. The measurement on phones is not done yet.

## What it does not have

- The screens of a patch: a control for each parameter of a sound.
- The bend of a note by a finger that moves along its key.
- MIDI from USB and from Bluetooth LE: `AMidi`, the Java `MidiManager`, the USB permission, and the intent filter with the device filter.
- The effects: a delay, a chorus and a reverb.
- The sequencer of 16 steps.
- Presets in files, and the record of the output to a file in the app.
- The time of an event in a call. The engine does an event at the start of the next chunk, which is 0.7 ms at most after the call starts.
- More than one thread that sends events.
- Pulse width, noise, and a filter output other than the low-pass.
- The measurements on phones: the time from a touch to the sound, the underruns in one hour, and the CPU of the audio thread.

## Tests

`go test ./internal/testing/e2e/ -run TestAndroidSynth` builds each suite
for the host and runs it. One suite also runs alone:

```sh
fern -o engine_test examples/android/synth/engine_test.fern
./engine_test
```

`keys_test.fern` checks the note of each key and the key at each place.

`synth_test.fern` runs the screen on the simulator of `std/android/ui`. Its
device is the engine with no stream, so each test reads the voices of the
engine and the level of its sound: a key, a chord, a finger that moves from
key to key, the filter pad, the sounds, `Hold`, a pause, and a new stream.
With `SYNTH_UI_PNG` set to a directory, it writes the screen there as PNG
files.

`emulator_check.py` drives the APK on an emulator. It holds a key and
requires a voice in the engine, which only the audio thread of the phone
can make from the note.

`tests/stdlib/android_audio_driven_mock_test.fern` runs the stream of
`audio.driven` against a stand-in for the audio library of Android.

`engine_test.fern` runs the engine through `offline.fern`:

- The three approximations stay near the functions of `std/f64`.
- A wave with steps has harmonic 25 of 2093 Hz at 4325 Hz. Each wave of the engine has 38 dB less of it at least.
- The notes 45, 57, 69 and 81 have 110, 220, 440 and 880 cycles in one second.
- The envelope, the filter, the resonance and the key tracking each have a test of a measured value. So do the glide, the layers, the second oscillator, the bend and the LFO.
- 16 notes take 16 voices, and the test examines which voice note 17 takes.
- Calls of 256, 32, 100, 7 and 1 frames give the same samples.
- Each preset has a fingerprint of two seconds of a chord. A change to the engine that changes a sound changes its fingerprint.

With `SYNTH_WAV` set to a directory, the last test writes each preset there
as a WAV file. Listen to the file before you change a fingerprint.

The fingerprints are the same on x86-64 and on arm64. The engine uses add,
subtract, multiply, divide, the square root and the floor only, and each
gives the same bits on each target.

`midi_test.fern` sends 20,000 random messages through the encoder and the
stream. It also gives 60,000 random bytes to a stream in one part and in
small parts, and the two give the same messages.

`patch_test.fern` compares each parameter of the engine with the value of a
patch, and it plays the engine from a stream of MIDI bytes. A patch gives
the same pitch and the same envelope times at 44,100, 48,000 and 96,000
frames in a second.
