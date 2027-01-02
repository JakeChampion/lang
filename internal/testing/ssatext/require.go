package ssatext

import (
	"os"
	"testing"
)

// Notes is the setting that makes the compiler write the notes.
const Notes = "FERN_DEBUG_SSA_NOTES=1"

// minReached is the least part of the instructions that a walk reaches. The
// rest is text after a call that does not return.
const minReached = 0.97

// Require checks the text in the file at path, and reports each fault. It
// fails when the walk leaves out much of the text.
func Require(t testing.TB, path string, m *ISA) Report {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(string(text), m)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range r.Faults {
		if i == 20 {
			t.Errorf("and %d more", len(r.Faults)-i)
			break
		}
		t.Errorf("the text does not agree with its SSA: %v", f)
	}
	if r.Functions == 0 {
		t.Error("the text has no function with notes")
	}
	if len(r.Faults) == 0 && float64(r.Reached) < minReached*float64(r.Lines) {
		t.Errorf("the walk reached %d of %d instructions", r.Reached, r.Lines)
	}
	return r
}
