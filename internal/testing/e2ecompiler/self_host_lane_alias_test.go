package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"
)

// laneAliasProg folds an array with each float lane operation of two operands.
// In some orders the result has the register of the first operand, and in some
// it has the register of the second.
func laneAliasProg() string {
	var fns, calls strings.Builder
	for _, ty := range []struct {
		lanes, elem string
		n           int
	}{{"f64x2", "f64", 2}, {"f32x4", "f32", 4}} {
		for _, op := range []string{"min", "max", "lt", "ne", "zip_lo", "zip_hi"} {
			f := "__" + ty.lanes + "_" + op
			for form, body := range []string{
				f + "(x, y)",
				f + "(y, x)",
				f + "(" + f + "(x, y), x)",
				f + "(y, " + f + "(x, y))",
			} {
				name := fmt.Sprintf("%s_%s_%d", ty.lanes, op, form)
				fmt.Fprintf(&fns, `@noinline
function %[1]s(v: %[2]s[]): f64 {
  let x = __%[3]s_load(v, 0);
  let k = %[4]d;
  while (k >= 0 && k <= v.len() - %[4]d) {
    let y = __%[3]s_load(v, k);
    x = %[5]s;
    k += %[4]d;
  }
  let one = __%[3]s_splat(1.0%[6]s);
  let last = __%[3]s_select(one, x, __%[3]s_ne(x, x));
  return __%[3]s_lane(last, 0) as f64 + 100.0 * __%[3]s_lane(last, %[7]d) as f64;
}

`, name, ty.elem, ty.lanes, ty.n, body, map[string]string{"f64": "", "f32": "f32"}[ty.elem], ty.n-1)
				fmt.Fprintf(&calls, "  eprint(%s(%ss).to_string());\n", name, ty.elem)
			}
		}
	}
	return fns.String() + `function main(): i32 {
  let f64s = [1.5, -2.0, 0.25, 7.0, 0.5, 3.0, 1.0, -9.5, 2.0, 2.0, -1.0, 8.0];
  let f32s = [1.5f32, -2.0f32, 0.25f32, 7.0f32, 0.5f32, 3.0f32, 1.0f32, -9.5f32, 2.0f32, 2.0f32, -1.0f32, 8.0f32];
` + calls.String() + `  return 0;
}
`
}

var laneAliasWant = []string{
	"-951", "-951", "-951", "-951", "802", "802", "802", "802",
	"0", "1", "0", "1", "101", "101", "101", "101",
	"-98.5", "199", "151.5", "199", "802", "-192", "-192", "808",
	"-949.5", "-949.5", "-949.5", "-949.5", "802", "802", "802", "802",
	"101", "0", "0", "0", "101", "101", "101", "101",
	"201.5", "152", "151.5", "202", "807", "699", "707", "799",
}

// A lane operation reads its two operands before it writes its result, also
// when the result has the register of one of them.
func TestSelfHostLaneOperandsLastUntilTheResult(t *testing.T) {
	cli := buildSelfHostCLI(t)
	want := strings.Join(laneAliasWant, "\n") + "\n"
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if out, code := cli.exitOf(t, laneAliasProg(), target); code != 0 || out != want {
			t.Errorf("%s: exit %d, stderr\n%s\nwant\n%s", target, code, out, want)
		}
	}
}
