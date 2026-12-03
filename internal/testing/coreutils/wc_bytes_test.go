package coreutils

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestWcBytesParity(t *testing.T) {
	e2eharness.RunWcByteCasesAgainst(t, fernBin(t, "wc"), crossPrefix(), crossArgv(referenceBin(t, "wc")), nil)
}

func TestWcBytesReferenceCommand(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "oracle-used")
	// The prefix records execution before it starts the real GNU oracle.
	oracle := []string{shell, "-c", `marker=$1; shift; printf 'oracle\n' >> "$marker"; exec "$@"`, "wc-oracle", marker}
	oracle = append(oracle, crossArgv(referenceBin(t, "wc"))...)
	e2eharness.RunWcByteCasesAgainst(t, fernBin(t, "wc"), crossPrefix(), oracle, nil)
	used, err := os.ReadFile(marker)
	if err != nil || len(used) == 0 {
		t.Fatalf("GNU reference command prefix did not execute: %v", err)
	}
}

func TestWcByteCountFromStdinOffset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	oracle, port := referenceBin(t, "wc"), fernBin(t, "wc")
	for _, size := range []int64{4095, 8192, 131072} {
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		for _, start := range []int64{0, 64, size + 1} {
			run := func(bin string) (string, int64) {
				t.Helper()
				if _, err := f.Seek(start, io.SeekStart); err != nil {
					t.Fatal(err)
				}
				argv := crossArgv(bin, "-c", "-", "-")
				cmd := exec.Command(argv[0], argv[1:]...)
				cmd.Stdin = f
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v: %s", bin, err, out)
				}
				pos, err := f.Seek(0, io.SeekCurrent)
				if err != nil {
					t.Fatal(err)
				}
				return string(out), pos
			}
			want, pos := run(oracle)
			if got, end := run(port); got != want || end != pos {
				t.Errorf("size %d start %d: got %q at %d, want %q at %d", size, start, got, end, want, pos)
			}
		}
	}
}
