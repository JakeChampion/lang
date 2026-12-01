package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

// A program reaches the host clock through std/clock. The builtins below it
// are E097 in a program, and the std/clock functions that call them check.
func TestClockBuiltinsAreStdlibOnly(t *testing.T) {
	for builtin, wrapper := range map[string]string{
		"now_ns":       "clock.unix_nanos",
		"now_unix_ms":  "clock.unix_millis",
		"monotonic_ns": "clock.monotonic_nanos",
	} {
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { return ("+builtin+"() % 2 as i64) as i32; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), wrapper+" from \"std/clock\"") {
				t.Fatalf("want E097 naming %s, got %v", wrapper, err)
			}
			prog, _, err := modload.LoadSource("import \"std/clock\";\nfunction main(): i32 { return (" + wrapper + "() % 2 as i64) as i32; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", wrapper, err)
			}
		})
	}
}

