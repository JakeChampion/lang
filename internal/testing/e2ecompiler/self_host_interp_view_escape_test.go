package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fern -interp refuses a program that fern -check refuses for a view that
// outlives its storage. The interpreter keeps the storage alive, so a run
// would hide the fault that the compiled program has.
func TestSelfHostInterpRefusesAViewEscape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	cases := []struct{ name, code, src string }{
		{"a slice of a temporary through a generic call", "E063",
			"function apply[T, R](f: (T) => R, x: T): R { return f(x); }\n" +
				"function items(a: string[]): [string] { return a[0:1]; }\n" +
				"function main(): i32 { let v = apply(items, [\"a\" + 1.to_string(), \"b\"]); print(v[0]); return 0; }\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"-check", "-interp"} {
				stdout, stderr, code := runFmtCapture(runX86_64Bin(cli.runner, cli.bin, mode, "-stdlib", cli.stdlib, path))
				if code == 0 {
					t.Errorf("fern %s exited 0, want a refusal\nstdout: %s", mode, stdout)
				}
				if !strings.Contains(stderr, "error["+tc.code+"]") {
					t.Errorf("fern %s has no %s:\n%s", mode, tc.code, stderr)
				}
				if stdout != "" {
					t.Errorf("fern %s ran the program: %q", mode, stdout)
				}
			}
		})
	}
}
