package e2ecompiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The compiler built under -sanitize compiles itself with workers. It gives
// the bytes that the plain compiler gives, with no report and no leak.
func TestSelfHostSanitizedCompilerCompilesItself(t *testing.T) {
	if os.Getenv("FERN_SANITIZED_COMPILER") == "" {
		t.Skip("set FERN_SANITIZED_COMPILER=1: the compile takes about six minutes")
	}
	cli := buildSelfHostCLI(t)
	src := filepath.Join(e2eharness.RepoPath("compiler"), "fern.fern")
	dir := t.TempDir()
	compile := func(bin, name string, flags ...string) ([]byte, string) {
		out := filepath.Join(dir, name)
		args := append([]string{"-jobs", "2", "-target", "x86-64-linux"}, flags...)
		cmd := runX86_64Bin(cli.runner, bin, append(args, "-o", out, src, cli.stdlib)...)
		cmd.Env = childEnv()
		log, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, log)
		}
		image, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return image, string(log)
	}
	want, _ := compile(cli.bin, "plain")
	compile(cli.bin, "sanitized", "-sanitize", "-g")
	got, log := compile(filepath.Join(dir, "sanitized"), "again")
	if !bytes.Equal(got, want) {
		t.Errorf("the sanitized compiler gave %d bytes that differ from the %d bytes of the plain compiler", len(got), len(want))
	}
	assertBalancedCensus(t, log)
}
