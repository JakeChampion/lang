package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

// A program reaches the host clock through std/clock. The builtins below it
// are E097 in a program, and the std/clock functions that call them check.
func TestClockBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, wrapper, args string }{
		{"now_ns", "clock.unix_nanos", ""},
		{"now_unix_ms", "clock.unix_millis", ""},
		{"monotonic_ns", "clock.monotonic_nanos", ""},
		{"clock_resolution", "clock.resolution_nanos", ""},
		{"clock_set", "clock.set", "0 as i64, 0 as i64"},
		{"sleep_ms", "clock.sleep_millis", "0 as i64"},
		{"sleep_ns", "clock.sleep_nanos", "0 as i64"},
	} {
		t.Run(tc.builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.builtin+"("+tc.args+"); return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), tc.wrapper+" from \"std/clock\"") {
				t.Fatalf("want E097 naming %s, got %v", tc.wrapper, err)
			}
			prog, _, err := modload.LoadSource("import \"std/clock\";\nfunction main(): i32 { let _ = " + tc.wrapper + "(" + tc.args + "); return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}
