package e2e

import "testing"

const synthApp = "examples/android/synth"

// engine_test.fern runs the engine of the synthesizer with no audio
// device: the waves, the pitch of a note, the envelopes, the filter, the
// voices, the ring of events, and a fingerprint of each preset.
func TestAndroidSynthEngine(t *testing.T) {
	runAppSuite(t, synthApp, "engine_test.fern")
}

// midi_test.fern checks the MIDI stream: each message, running status,
// real-time bytes in a message, system exclusive messages, and random
// bytes.
func TestAndroidSynthMidi(t *testing.T) {
	runAppSuite(t, synthApp, "midi_test.fern")
}

// patch_test.fern checks the parameters that a patch gives the engine at
// each sample rate, and an engine that a stream of MIDI bytes plays.
func TestAndroidSynthPatch(t *testing.T) {
	runAppSuite(t, synthApp, "patch_test.fern")
}
