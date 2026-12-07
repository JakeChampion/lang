package e2ecompiler

import (
	"path/filepath"
	"testing"
)

func TestSelfHostExampleRemoteUnit(t *testing.T) {
	for _, name := range []string{"protocol", "record", "queue", "session", "pipeline"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs("../../../examples/remote/" + name + "_test.fern")
			if err != nil {
				t.Fatal(err)
			}
			testCensusTargets(t, path)
		})
	}
}

// TestSelfHostExampleRemoteLink runs a pairing and a session on real TCP
// sockets on the loopback address.
func TestSelfHostExampleRemoteLink(t *testing.T) {
	path, err := filepath.Abs("../../../examples/remote/link_test.fern")
	if err != nil {
		t.Fatal(err)
	}
	testCensusTargets(t, path, true)
}
