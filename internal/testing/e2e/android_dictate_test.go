package e2e

import "testing"

const dictateApp = "examples/android/dictate"

// transcript_test.fern checks the text of a dictation: a partial result
// replaces the provisional text, a final result commits one time, and a
// cancel discards the provisional text.
func TestAndroidDictateTranscript(t *testing.T) {
	runAppSuite(t, dictateApp, "transcript_test.fern")
}
