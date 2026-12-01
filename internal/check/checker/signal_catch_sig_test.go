package checker_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestSignalCatchSignatures(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"catch answers an i32", `import "std/signal";
function main(): i32 { let r: i32 = signal.catch(10); return r; }`, ""},
		{"catch is not a boolean", `import "std/signal";
function main(): i32 { if (signal.catch(10)) { return 1; } return 0; }`, "boolean"},
		{"catch takes one signal", `import "std/signal";
function main(): i32 { return signal.catch(); }`, "argument"},
		{"catch takes a number", `import "std/signal";
function main(): i32 { return signal.catch("USR1"); }`, "string"},
		{"taken answers a boolean", `import "std/signal";
function main(): i32 { if (signal.taken(10)) { return 1; } return 0; }`, ""},
		{"taken is not an i32", `import "std/signal";
function main(): i32 { let n: i32 = signal.taken(10); return n; }`, "boolean"},
		{"taken takes one signal", `import "std/signal";
function main(): i32 { if (signal.taken(10, 12)) { return 1; } return 0; }`, "argument"},
		{"interrupting catch answers an i32", `import "std/signal";
function main(): i32 { let r: i32 = signal.catch_interrupting(2); return r; }`, ""},
		{"interrupting catch is not a boolean", `import "std/signal";
function main(): i32 { if (signal.catch_interrupting(2)) { return 1; } return 0; }`, "boolean"},
		{"interrupting catch takes one signal", `import "std/signal";
function main(): i32 { return signal.catch_interrupting(2, 15); }`, "argument"},
		{"interrupting catch takes a number", `import "std/signal";
function main(): i32 { return signal.catch_interrupting("INT"); }`, "string"},
		{"raise answers an i32", `import "std/signal";
function main(): i32 { let r: i32 = signal.raise(15); return r; }`, ""},
		{"raise is not a boolean", `import "std/signal";
function main(): i32 { if (signal.raise(15)) { return 1; } return 0; }`, "boolean"},
		{"raise takes one signal", `import "std/signal";
function main(): i32 { return signal.raise(); }`, "argument"},
		{"raise takes a number", `import "std/signal";
function main(): i32 { return signal.raise("TERM"); }`, "string"},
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
