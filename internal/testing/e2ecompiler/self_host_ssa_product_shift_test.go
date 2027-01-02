package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

const ssaProductShiftProg = `import "std/process";

@noinline function left(i: i32): i32 { return 2 * i; }
@noinline function right(i: i32): i32 { return i * 8; }
@noinline function wide(i: i64): i64 { return 8 * i; }
@noinline function wide_top(i: i64): i64 { return i * 4611686018427387904; }
@noinline function long(b: u64): u64 { return 2 * b; }
@noinline function apart(a: i64, b: i64): i64 { return (4 * a - b) * (8 * a + b); }
@noinline function odd(i: i64): i64 { return 6 * i; }
@noinline function scaled(a: i32, b: i32): i32 { return a + 4 * b; }
@noinline function scaled_wide(a: i64, b: i64): i64 { return a + 8 * b; }

function main(): i32 {
  let n = process.arguments().len() as i32;
  return (left(n) + right(n)) + (wide(n as i64) + wide_top(n as i64) + long(n as u64) as i64 + apart(n as i64, 3) + odd(n as i64) + scaled_wide(n as i64, 5)) as i32 + scaled(n, n + 7);
}
`

// TestSelfHostSSAProductsOfPowersAreShifts pins that a product of a value and
// a power of two is a shift, with the constant on each side. On x86-64 a
// shift of 1, 2 or 3 bits whose operand stays live is one lea. On arm64 an
// add takes the shift as its operand, at 32 bits and at 64 bits, and an i32
// product is one sbfiz, which also extends the sign.
func TestSelfHostSSAProductsOfPowersAreShifts(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "products.fern")
	if err := os.WriteFile(src, []byte(ssaProductShiftProg), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		target   string
		multiply *regexp.Regexp
		shift    *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`(?m)^\s+imul`), regexp.MustCompile(`(?m)^\s+(?:shlq|leaq) `)},
		{"arm64-linux", regexp.MustCompile(`(?m)^\s+(?:mul|madd|msub) `), regexp.MustCompile(`(?m)^\s+(?:lsl|sbfiz) `)},
	}
	for _, c := range cases {
		out := filepath.Join(dir, "products-"+c.target+".s")
		if report, err := exec.Command(h.cli, "-target", c.target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", c.target, err, report)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"left", "right", "wide", "wide_top", "long"} {
			fn := functionListing(string(asm), "__fn_"+name)
			if fn == "" {
				t.Fatalf("%s: no __fn_%s in the listing", c.target, name)
			}
			if c.multiply.MatchString(fn) || !c.shift.MatchString(fn) {
				t.Errorf("%s: %s should shift, with no multiply:\n%s", c.target, name, fn)
			}
		}
		if fn := functionListing(string(asm), "__fn_odd"); !c.multiply.MatchString(fn) {
			t.Errorf("%s: odd should keep its multiply by 6:\n%s", c.target, fn)
		}
		if c.target != "x86-64-linux" {
			for _, name := range []string{"scaled", "scaled_wide"} {
				fn := functionListing(string(asm), "__fn_"+name)
				if !regexp.MustCompile(`(?m)^\s+add \w+, \w+, \w+, lsl #[23]$`).MatchString(fn) || regexp.MustCompile(`(?m)^\s+lsl `).MatchString(fn) {
					t.Errorf("%s: %s should be one add with a shifted operand:\n%s", c.target, name, fn)
				}
			}
			continue
		}
		fn := functionListing(string(asm), "__fn_apart")
		scaled := regexp.MustCompile(`(?m)^\s+leaq \(,%\w+,[48]\), %\w+$`)
		if !scaled.MatchString(fn) || regexp.MustCompile(`(?m)^\s+movq %\w+, %\w+$`).MatchString(fn) {
			t.Errorf("x86-64-linux: apart should scale its live operand with a lea, with no copy of it:\n%s", fn)
		}
	}
}
