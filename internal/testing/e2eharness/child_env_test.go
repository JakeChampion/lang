package e2eharness

import (
	"slices"
	"strings"
	"testing"
)

func TestProbesReachProgramsNotDriverBuilds(t *testing.T) {
	for _, kv := range ChildEnv() {
		if kv == BoxedProbe || kv == HeapProbe {
			t.Fatalf("ChildEnv carries %s outside a probe test", kv)
		}
	}
	t.Run("set", func(t *testing.T) {
		BoxedProbes(t)
		HeapBoxes(t)
		for _, probe := range []string{BoxedProbe, HeapProbe} {
			if !slices.Contains(ChildEnv(), probe) {
				t.Errorf("ChildEnv lacks %s in a probe test", probe)
			}
			if !slices.Contains(SelfHostChildEnv(), probe) {
				t.Errorf("SelfHostChildEnv lacks %s in a probe test", probe)
			}
		}
		for _, kv := range strippedEnv() {
			if strings.HasPrefix(kv, "FERN_") {
				t.Errorf("the driver build's env carries %s", kv)
			}
		}
	})
	if len(probes) != 0 {
		t.Errorf("the probes %v stay after the test that set them", probes)
	}
}
