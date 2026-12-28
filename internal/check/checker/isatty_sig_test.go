package checker_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestIsattyIsTypedAsAPredicate(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"used as a condition", `import "std/terminal"; function main(): i32 { if (terminal.is_terminal(1)) { return 1; } return 0; }`, ""},
		{"assigned to a boolean", `import "std/terminal"; function main(): i32 { let b: boolean = terminal.is_terminal(0); if (b) { return 1; } return 0; }`, ""},
		{"not a number", `import "std/terminal"; function main(): i32 { return terminal.is_terminal(1) + 1; }`, "boolean"},
		{"takes an fd", `import "std/terminal"; function main(): i32 { if (terminal.is_terminal()) { return 1; } return 0; }`, "argument"},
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
