package checker_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestProcWaitAnyBuiltinSignature(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"no arguments, a process and its end", `import "std/process"; function main(): i32 { let Ok((pid, end)) = process.wait_any() else { return 1; }; return pid.number() + end.code(); }`, ""},
		{"an argument is refused", `import "std/process"; function main(): i32 { let _ = process.wait_any(0 - 1); return 0; }`, "argument"},
		{"the result is not an i32", `import "std/process"; function main(): i32 { let r: i32 = process.wait_any(); return r; }`, "Result"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, _, err := modload.LoadSource(tc.src)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			_, err = checker.Check(prog)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("check accepted %s", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("check error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}
