package e2ecompiler

import (
	"path/filepath"
	"testing"
)

// One test for the three targets took 22 minutes in one worker.
func TestSelfHostRetainedNativeBodiesArm64Linux(t *testing.T) {
	retainedNativeBodies(t, "arm64-linux")
}

func TestSelfHostRetainedNativeBodiesX86_64Linux(t *testing.T) {
	retainedNativeBodies(t, "x86-64-linux")
}

func TestSelfHostRetainedNativeBodiesWasm32Wasi(t *testing.T) {
	retainedNativeBodies(t, "wasm32-wasi")
}

func retainedNativeBodies(t *testing.T, target string) {
	cli := buildSelfHostCLI(t)
	for _, driver := range []string{"ssaretained_run", "ssaretainedmachines_run", "ssaallocationguards_run"} {
		path, err := filepath.Abs("../../../compiler/drivers/" + driver + ".fern")
		if err != nil {
			t.Fatal(err)
		}
		t.Run(driver, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("%s exited %d: %s", driver, code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}
