package e2e

import (
	"os"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The std/fetch client over HTTP/3 on the simulated network: requests to an
// origin that offers HTTP/3 go over QUIC, the pool keeps the connection,
// lost datagrams are recovered, a kept ticket sends a GET in 0-RTT, a 425
// Too Early is answered by a second send, a dead first address gives way to
// the next, an alternative that does not answer falls back to TCP, and
// Alt-Svc field values are read and aged.
const simFetchH3Suite = "tests/stdlib/sim_fetch_h3_test.fern"

func simFetchH3Source(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(langSrcAbs(t, simFetchH3Suite))
	if err != nil {
		t.Fatalf("read %s: %v", simFetchH3Suite, err)
	}
	return string(src)
}

// TestSelfHostStdTestOracleVerdicts runs this suite through the Go interpreter.
func TestSimFetchH3NativeX86_64(t *testing.T) {
	out, code := compileAndRunX86_64(t, simFetchH3Source(t))
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, out)
	}
	e2eharness.CheckTAPSuite(t, out, "std/fetch over HTTP/3")
}

func TestSimFetchH3Arm64(t *testing.T) {
	out, code := compileAndRunArm64(t, simFetchH3Source(t))
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, out)
	}
	e2eharness.CheckTAPSuite(t, out, "std/fetch over HTTP/3")
}

func TestWASMSimFetchH3(t *testing.T) {
	out, _, code := runWasmArtifact(t, buildResultComponent(t, simFetchH3Source(t)), runOpts{workDir: t.TempDir()})
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, out)
	}
	e2eharness.CheckTAPSuite(t, out, "std/fetch over HTTP/3")
}
