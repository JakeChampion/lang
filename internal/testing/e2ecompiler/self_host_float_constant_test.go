package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The values of these folds are in the conformance case
// float_constants_fold_to_the_values_of_the_run.
const floatConstantProg = `const STEPS: i32 = 1024;
@noinline function scaled(x: f64): f64 { x * (STEPS as f64) }
@noinline function in_a_local(x: f64): f64 { let k = 3i64 as f64; let s = k * 0.5; x + s }
@noinline function halved(x: f64): f64 { x / 2.0 }
@noinline function quarter(x: f32): f32 { x / 4.0f32 }
@noinline function third(x: f64): f64 { x / 3.0 }
@noinline function tiny(x: f64): f64 { x / 8.98846567431158e307 }
@noinline function not_a_number(): f64 { 0.0 / 0.0 }
function main(): i32 {
  print(f"{scaled(0.5)} {in_a_local(1.0)} {halved(3.0)} {quarter(3.0f32)} {third(1.0)} {tiny(1.0)} {not_a_number()}");
  0
}
`

// An operation of constants has no instruction, and a division by a power of
// two is a multiplication. The inverse of 2^1023 is not a normal number and
// the inverse of 3 is not exact, so those divisions stay.
func TestSelfHostFloatConstantsFold(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(floatConstantProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target, convert, divide, multiply string
	}{
		{"x86-64-linux", "cvtsi2sd", "divs", "muls"},
		{"arm64-linux", "scvtf", "fdiv", "fmul"},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		count := func(name, op string) int {
			return strings.Count(tailCallBody(t, string(asm), name), op)
		}
		for _, want := range []struct {
			name, op string
			n        int
		}{
			{"scaled", tc.convert, 0},
			{"scaled", tc.multiply, 1},
			{"in_a_local", tc.convert, 0},
			{"in_a_local", tc.multiply, 0},
			{"halved", tc.divide, 0},
			{"halved", tc.multiply, 1},
			{"quarter", tc.divide, 0},
			{"quarter", tc.multiply, 1},
			{"third", tc.divide, 1},
			{"tiny", tc.divide, 1},
			{"not_a_number", tc.divide, 1},
		} {
			if got := count(want.name, want.op); got != want.n {
				t.Errorf("%s: %s has %d of %q, want %d:\n%s", tc.target, want.name, got, want.op, want.n, tailCallBody(t, string(asm), want.name))
			}
		}
	}
}
