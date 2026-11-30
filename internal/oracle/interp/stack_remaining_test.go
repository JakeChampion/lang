package interp

import (
	"math"
	"testing"
)

// The oracle runs on a growable Go stack, so it reports no limit.
func TestStackRemainingIsUnbounded(t *testing.T) {
	v := evalProgramValue(t, "function main(): i64 {\n  unsafe {\n    return __stack_remaining();\n  }\n}\n")
	if v != Number(math.MaxInt64) {
		t.Fatalf("__stack_remaining() = %v, want %d", v, int64(math.MaxInt64))
	}
}
