package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const ieee754Dir = "testdata/ieee754"

// ieee754Program writes a program that compares float operations with the
// exact results of testdata/ieee754/reference.py.
func ieee754Program(t *testing.T, args ...string) string {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the IEEE 754 reference")
	}
	cmd := exec.Command(python, append([]string{"-B", filepath.Join(ieee754Dir, "programs.py")}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	source, err := cmd.Output()
	if err != nil {
		t.Fatalf("programs.py %v: %v\n%s", args, err, stderr.String())
	}
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, source, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkIEEE754(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "bad 0\n" {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestIEEE754Reference(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the IEEE 754 reference")
	}
	if out, err := exec.Command(python, "-B", filepath.Join(ieee754Dir, "reference.py")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestSelfHostFloatIEEE754(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, args := range [][]string{{"code", "600"}, {"constants", "200"}, {"patterns", "20"}, {"loops", "203"}, {"lanes", "40"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			src := ieee754Program(t, args...)
			t.Run("x86-64-linux", func(t *testing.T) {
				checkIEEE754(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
			})
			t.Run("arm64-linux", func(t *testing.T) {
				checkIEEE754(t, e2eharness.RunArm64Bin(e2eharness.Arm64Runner(t), cli.arm64Binary(t, src)))
			})
			t.Run("wasm32-wasi", func(t *testing.T) {
				checkIEEE754(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, src)))
			})
		})
	}
}

func TestSelfHostInterpFloatIEEE754(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, args := range [][]string{{"code", "40"}, {"constants", "40"}, {"patterns", "1"}, {"loops", "65"}, {"lanes", "1"}} {
		t.Run(args[0], func(t *testing.T) {
			src := ieee754Program(t, args...)
			t.Run("self-host", func(t *testing.T) {
				checkIEEE754(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib))
			})
			t.Run("oracle", func(t *testing.T) {
				checkIEEE754(t, exec.Command(oracle, "-interp", src))
			})
		})
	}
}

// A wrong expected bit must give a message for each kind of program.
func TestSelfHostFloatIEEE754FindsFault(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, args := range [][]string{{"code", "1"}, {"constants", "1"}, {"patterns", "1"}, {"loops", "1"}, {"lanes", "1"}} {
		t.Run(args[0], func(t *testing.T) {
			bin := cli.x86Binary(t, ieee754Program(t, append(args, "--fault")...))
			out, err := runX86_64Bin(cli.runner, bin).CombinedOutput()
			if err == nil || !strings.HasSuffix(string(out), "\nbad 1\n") {
				t.Fatalf("the program accepted a wrong value: %v\n%s", err, out)
			}
		})
	}
}
