package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

// A character has more bytes than the width of the line, and the program
// must still go on to the next one.
func TestExampleFoldKeepsCharactersWhole(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(input, []byte("aébc日本\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for width, want := range map[string]string{
		"1": "a\né\nb\nc\n日\n本\n",
		"3": "aé\nbc\n日\n本\n",
		"6": "aébc\n日本\n",
	} {
		got := runAppProgram(t, "examples/cli", "fold.fern", nil, "-w", width, input)
		if string(got) != want {
			t.Errorf("fold -w %s gives %q, want %q", width, got, want)
		}
	}
}
