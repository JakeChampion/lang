package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// An address from __bytes_data or __str_bytes must keep its storage until the
// call that uses the address ends. The sanitizer reports a read of a released
// block, and a hardened build gives the wrong sum.
func TestSelfHostAddressKeepsItsStorage(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, name := range []string{
		"an_address_of_bytes_keeps_its_storage_until_the_copy_ends",
		"an_address_of_a_string_keeps_its_storage_until_the_copy_ends",
	} {
		dir := langSrcAbs(t, filepath.Join("conformance/cases", name))
		want, err := os.ReadFile(filepath.Join(dir, "expected.stdout"))
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"-sanitize", "-harden"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				bin := filepath.Join(t.TempDir(), "prog")
				compile := exec.Command(cli.bin, "-stdlib", cli.stdlib, "-target", "x86-64-linux", mode, "-o", bin, filepath.Join(dir, "main.fern"))
				if out, err := compile.CombinedOutput(); err != nil {
					t.Fatalf("compile: %v\n%s", err, out)
				}
				var stdout, stderr strings.Builder
				run := exec.Command(bin)
				run.Stdout, run.Stderr = &stdout, &stderr
				if err := run.Run(); err != nil {
					t.Fatalf("run: %v\n%s%s", err, stdout.String(), stderr.String())
				}
				if stdout.String() != string(want) {
					t.Errorf("stdout = %q, want %q\n%s", stdout.String(), want, stderr.String())
				}
			})
		}
	}
}
