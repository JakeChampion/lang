# Synthesizer

This directory has the first part of a synthesizer for Android (#20874): the
part that makes the sound. It has no Android call, and all its tests run on
the host.

It is not an app yet. [What it does not have](#what-it-does-not-have) lists
the parts that come later.

## What it has

| File | Contents |
|---|---|
| `engine.fern` | The sound: 16 voices, the oscillators, the filter, the envelopes, the LFO, and the ring of events. |
| `patch.fern` | A sound in seconds and hertz, the parameters that the engine gets from it, five presets, and what a MIDI message tells the engine. |
| `midi.fern` | MIDI 1.0 messages: the bytes of a stream from a controller, and the messages that the bytes make. |
| `offline.fern` | The engine with no audio device, and a WAV file of its sound. |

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
uses the two controllers that stop each note (120 and 123).

## What `@norc` code is like

The issue asks for a record of each place where the `@norc` rule makes the
code bad. These are the places:

| What the engine needs | What it does now |
|---|---|
| A struct in raw memory, for a voice and for the header | A constant for the offset of each field, and `f32_at(v + V_PITCH)`. The compiler cannot find a wrong offset or a wrong type. |
| An array in raw memory, for the voices and the buffers | `block + SCRATCH_AT + n as usize * 4` at each access. |
| Two results from one function | The function writes one result to the block. The filter keeps its two states in locals for the same reason, so its loop is not a function. |
| `exp2`, `tan` and `sin` | An approximation in `engine.fern`. The functions of `std/f64` are methods, and a `@norc` function cannot call a method. |
| A `match` on the kind of a wave or of an event | A chain of `if`. |
| `for n in 0..frames` | A `while` loop with a counter. |
| A store of 16 bits | None. The engine writes `f32` samples, which a device also takes. |

The compiler had two gaps that stopped the engine, and this change closes
them. A `@norc` function could not read a float from raw memory or take a
square root. It also could not use an `if` that gives a value.

A typed view of raw memory is the largest gain that remains: a struct of
scalars at an address, and an array of such structs. It makes the first two
rows of the table unnecessary. Issue #21116 has the list.

## Speed

One minute of 16 voices with four layers each is 128 oscillators and 16
filters. An x86-64 server renders it in 1.75 seconds, which is 34 times the
speed of the sound. The measurement for two phones comes with the app.

## What it does not have

- A stream of `std/android/audio` that calls a `@norc` function of the app. Today the callback of the module copies samples from a ring.
- The app: the keyboard for ten fingers, the X-Y pad, the screens of a patch.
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
