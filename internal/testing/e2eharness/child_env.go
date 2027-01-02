package e2eharness

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func ChildEnv(extra ...string) []string {
	return strippedEnv(ProbeEnv(extra...)...)
}

func strippedEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "FERN_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, extra...)
}

const BoxedProbe = "FERN_SEM_INLINE="

// HeapProbe keeps a box that no other value holds on the heap.
const HeapProbe = "FERN_NO_FRAME_BOXES=1"

var probes []string

func BoxedProbes(t testing.TB) {
	t.Helper()
	setProbe(t, BoxedProbe)
}

// HeapBoxes is for a test of the count or the release of a box that the frame
// can have.
func HeapBoxes(t testing.TB) {
	t.Helper()
	setProbe(t, HeapProbe)
}

func setProbe(t testing.TB, probe string) {
	t.Helper()
	name, value, _ := strings.Cut(probe, "=")
	t.Setenv(name, value)
	before := probes
	probes = append(slices.Clip(before), probe)
	t.Cleanup(func() { probes = before })
}

func ProbeEnv(env ...string) []string {
	return append(env, probes...)
}

const SelfHostVerify = "FERN_IR_VERIFY=quiet"

func SelfHostChildEnv(extra ...string) []string {
	return ChildEnv(append([]string{SelfHostVerify}, extra...)...)
}
