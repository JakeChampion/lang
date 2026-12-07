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

// TestSelfHostExampleRemoteLink runs sessions on real TCP sockets on the
// loopback address: the records of the link, and the two peers.
func TestSelfHostExampleRemoteLink(t *testing.T) {
	for _, name := range []string{"link", "peer"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs("../../../examples/remote/" + name + "_test.fern")
			if err != nil {
				t.Fatal(err)
			}
			testCensusTargets(t, path, true)
		})
	}
}
