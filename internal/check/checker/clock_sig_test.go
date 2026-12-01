package checker_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestClockBuiltinSignatures(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"resolution is an i64", `import "std/clock";
function main(): i32 { let r: i64 = clock.resolution_nanos(); if (r > 0) { return 0; } return 1; }`, ""},
		{"resolution is not a string", `import "std/clock";
function main(): i32 { let r: string = clock.resolution_nanos(); return 0; }`, "i64"},
		{"resolution takes nothing", `import "std/clock";
function main(): i32 { let r: i64 = clock.resolution_nanos(1); return 0; }`, "argument"},
		{"set answers a Result", `import "std/clock";
function main(): i32 { match (clock.set(0, 0)) { Ok(_) => { return 0; }, Err(e) => { return 1; } } }`, ""},
		{"set takes seconds and nanoseconds", `import "std/clock";
function main(): i32 { match (clock.set(0)) { Ok(_) => { return 0; }, Err(e) => { return 1; } } }`, "argument"},
		{"set takes numbers", `import "std/clock";
function main(): i32 { match (clock.set("0", 0)) { Ok(_) => { return 0; }, Err(e) => { return 1; } } }`, "string"},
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
