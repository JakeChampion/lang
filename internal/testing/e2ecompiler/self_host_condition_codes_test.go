package e2ecompiler

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func compareAll[T int64 | uint64 | float64](vals []T) string {
	var out strings.Builder
	for _, a := range vals {
		for _, b := range vals {
			for _, r := range []bool{a == b, a != b, a < b, a <= b, a > b, a >= b} {
				if r {
					out.WriteByte('1')
				} else {
					out.WriteByte('0')
				}
			}
		}
	}
	return out.String()
}

// Each compare of a signed, an unsigned and a float operand, as a branch, as
// an inverted branch and as a select, gives the result that Go gives.
func TestSelfHostEveryConditionOnEveryTarget(t *testing.T) {
	var fns, body strings.Builder
	status := 1
	emit := func(ty, vals, want string) {
		var calls strings.Builder
		for k, op := range []string{"==", "!=", "<", "<=", ">", ">="} {
			fmt.Fprintf(&fns, `function branch_%[1]s_%[2]d(a: %[1]s, b: %[1]s, out: string): string {
  if (a %[3]s b) {
    return f"{out}1";
  }
  return f"{out}0";
}
function inverted_%[1]s_%[2]d(a: %[1]s, b: %[1]s, out: string): string {
  if (!(a %[3]s b)) {
    return f"{out}0";
  }
  return f"{out}1";
}
function select_%[1]s_%[2]d(a: %[1]s, b: %[1]s, x: i32, y: i32): i32 {
  return if (a %[3]s b) { x } else { y };
}
`, ty, k, op)
			fmt.Fprintf(&calls, "      p = branch_%[1]s_%[2]d(a, b, p);\n      q = inverted_%[1]s_%[2]d(a, b, q);\n      r = f\"{r}{select_%[1]s_%[2]d(a, b, one, one - 1)}\";\n", ty, k)
		}
		fmt.Fprintf(&fns, `function check_%[1]s(vals: %[1]s[], one: i32, want: string): boolean {
  let p = "";
  let q = "";
  let r = "";
  for a in vals {
    for b in vals {
%[2]s    }
  }
  return p == want && q == want && r == want;
}
`, ty, calls.String())
		fmt.Fprintf(&body, "  if (!check_%s([%s], 1, %q)) {\n    return %d;\n  }\n", ty, vals, want, status)
		status++
	}
	emit("i64", "-5, 0, 7, 9223372036854775807", compareAll([]int64{-5, 0, 7, math.MaxInt64}))
	emit("u64", "0, 7, 18446744073709551615", compareAll([]uint64{0, 7, math.MaxUint64}))
	emit("f64", "-1.5, 0.0, 2.5, 0.0 / 0.0", compareAll([]float64{-1.5, 0, 2.5, math.NaN()}))
	selfHostRunOnEveryTarget(t, fns.String()+"function main(): i32 {\n"+body.String()+"  return 0;\n}\n")
}
