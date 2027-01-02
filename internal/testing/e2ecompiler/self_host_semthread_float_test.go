package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// larger and smaller test their first operand for NaN, then their second,
// then compare the two. In clamped the second operand is a constant, and the
// result of larger is the first operand of smaller. In twice a test of x for
// NaN is above each other test of x. In joined and in three the join holds
// the test of its phi: one predecessor brings a tested value and each other
// predecessor brings a constant. In partly one predecessor decides nothing.
const semthreadFloatFuncs = `function larger(x: f64, y: f64): f64 {
    if (x != x) { return x; }
    if (y != y) { return y; }
    if (x > y) { return x; }
    return y;
}
function smaller(x: f64, y: f64): f64 {
    if (x != x) { return x; }
    if (y != y) { return y; }
    if (x < y) { return x; }
    return y;
}
@noinline function clamped(x: f64): f64 {
    return smaller(larger(x, 0.0), 255.0);
}
@noinline function both(x: f64, y: f64): f64 {
    return smaller(larger(x, y), 255.0);
}
@noinline function twice(x: f64): i32 {
    if (x != x) {
        if (x == x) { return 90; }
        return 1;
    }
    if (x != x) { return 91; }
    if (!(x == x)) { return 92; }
    return 2;
}
@noinline function joined(a: i32): i32 {
    let v = 40;
    if (a < 11) { v = a; }
    if (v < 20) { return v + 1; }
    return v + 100;
}
@noinline function three(a: i32): i32 {
    let v = 40;
    if (a < 11) { v = a; } else if (a > 50) { v = 30; }
    if (v < 20) { return v + 1; }
    return v + 100;
}
@noinline function partly(a: i32, b: i32): i32 {
    let v = b;
    if (a < 11) { v = a; } else if (a > 50) { v = 30; }
    let w = v * 3;
    if (v < 20) { return w + 1; }
    return w + v;
}
`

// A NaN from a division has a sign that the processor chooses, so each NaN
// has one code.
const semthreadFloatMain = `import "std/process";

function code(v: f64): i64 {
    if (v != v) { return 7i64; }
    return f64_bits(v) % 1000003i64;
}
function main(): i32 {
    let zero = (process.arguments().len() - 1) as f64;
    let nan = zero / zero;
    let xs: f64[] = [nan, 0.0 - nan, zero, 0.0 - zero, 1.0 / zero, -1.0 / zero, -3.5, 0.25, 254.5, 255.0, 255.5, 1.0e300, -1.0e300];
    let acc: i64 = 0i64;
    for x in xs {
        let s = code(clamped(x)) + (twice(x) * 7) as i64;
        acc = (acc * 31i64 + s) % 1000000007i64;
        for y in xs {
            acc = (acc * 37i64 + code(both(x, y))) % 1000000007i64;
        }
    }
    let a = 0 - 5;
    while (a < 60) {
        acc = (acc * 41i64 + (joined(a) + three(a) * 3 + partly(a, 7) * 5 + partly(a, 25) * 7) as i64) % 1000000007i64;
        a = a + 1;
    }
    if (acc < 0i64) { acc = 0i64 - acc; }
    return (acc % 251i64) as i32;
}
`

// The decided tests change no result, for NaN, for each zero and for each
// infinity.
func TestSelfHostSemthreadFloatTestsAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "floats.fern")
	if err := os.WriteFile(src, []byte(semthreadFloatFuncs+semthreadFloatMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "floats-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

// selfCompares counts the compares of a float register with itself.
func selfCompares(body string, compare *regexp.Regexp) int {
	n := 0
	for _, m := range compare.FindAllStringSubmatch(body, -1) {
		if m[1] == m[2] {
			n++
		}
	}
	return n
}

// clamped tests x for NaN one time. A constant is not NaN, and the result of
// larger is NaN only on the edge where x is NaN. both tests x and y one time
// each. twice tests x one time.
func TestSelfHostSemthreadTestsNaNOnce(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "nan.fern")
	program := semthreadFloatFuncs + "function main(): i32 { return (clamped(300.5) + both(1.5, 2.5)) as i32 + twice(0.5) - 3; }\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	compares := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`ucomisd\s+(%xmm\d+), (%xmm\d+)`),
		"arm64-linux":  regexp.MustCompile(`fcmp\s+(d\d+), (d\d+)`),
	}
	wants := map[string]int{"__fn_clamped:": 1, "__fn_both:": 2, "__fn_twice:": 1}
	for target, compare := range compares {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for name, want := range wants {
				body := asmFunction(string(asm), name)
				if body == "" {
					t.Fatalf("no %s in the listing", name)
				}
				if n := selfCompares(body, compare); n != want {
					t.Errorf("%s compares a value with itself %d times, want %d:\n%s", name, n, want, body)
				}
			}
		})
	}
}

// joined and three do not test v against 20: one predecessor of the join
// brings a < 11, and each other predecessor brings a constant.
func TestSelfHostSemthreadDecidesPhiOperands(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "joined.fern")
	program := semthreadFloatFuncs + "function main(): i32 { return joined(3) + joined(50) + three(60) - 274; }\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`cmp[lq]?\s+\$20,`),
		"arm64-linux":  regexp.MustCompile(`cmp\s+\w+, #20\b`),
	}
	for target, re := range tests {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"__fn_joined:", "__fn_three:"} {
				body := asmFunction(string(asm), name)
				if body == "" {
					t.Fatalf("no %s in the listing", name)
				}
				if n := len(re.FindAllString(body, -1)); n != 0 {
					t.Errorf("%s: %d compares match %s, want 0:\n%s", name, n, re, body)
				}
			}
		})
	}
}
