package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function picks one of two floats by a compare of the two. gt and lt
// return in each arm. over and under join, with the operands of the compare
// exchanged in under. clamp and clamp32 join the NaN path of the library
// function with the two arms of its compare. not_strict picks with `>=`,
// which gives the other zero for +0.0 and -0.0, so it keeps its branch. An
// f32 that is a parameter stays in a register as an f64, so its pick is the
// f64 instruction. top picks one of two f32 results of the loop, which are in
// registers as f32. cap and low write their constant two times, in the
// compare and in the arm. total reads three float constants in its loop. largest
// sets an integer by the same compare as the float, so it keeps its branch:
// a select of the integer needs the result of the compare as a value.
const floatPickFuncs = `import "std/f64";
import "std/f32";

@noinline function gt(x: f64, y: f64): f64 {
    if (x > y) { return x; }
    return y;
}
@noinline function lt(x: f64, y: f64): f64 {
    if (x < y) { return x; }
    return y;
}
@noinline function over(x: f64, y: f64): f64 {
    let r = y;
    if (x > y) { r = x; }
    return r * 2.0;
}
@noinline function under(x: f64, y: f64): f64 {
    let r = x;
    if (y > x) { r = y; }
    return r * 2.0;
}
@noinline function clamp(x: f64): f64 {
    return x.max(0.0).min(255.0);
}
@noinline function most(x: f64, y: f64): f64 {
    return x.max(y);
}
@noinline function gt32(x: f32, y: f32): f32 {
    if (x > y) { return x; }
    return y;
}
@noinline function clamp32(x: f32): f32 {
    return x.max(0.0 as f32).min(255.0 as f32);
}
@noinline function not_strict(x: f64, y: f64): f64 {
    if (x >= y) { return x; }
    return y;
}
@noinline function top(xs: f32[], k: f32): f32 {
    let acc = 0.0 as f32;
    for x in xs {
        let y = x * k;
        let z = x + k;
        let m = y;
        if (z > y) { m = z; }
        acc = acc + m;
    }
    return acc;
}
@noinline function cap(x: f64): f64 {
    if (x > 255.0) { return 255.0; }
    return x;
}
@noinline function low(x: f64): f64 {
    let r = x;
    if (x < 0.5) { r = 0.5; }
    return r * 3.0;
}
@noinline function largest(xs: f64[]): i32 {
    let best = xs[0];
    let at = 0;
    for i in 1..xs.len() {
        if (xs[i] > best) {
            best = xs[i];
            at = i;
        }
    }
    return at;
}
@noinline function total(n: i32): f64 {
    let sum = 0.0;
    let x = -3.0;
    for _ in 0..n {
        sum += x.max(0.5).min(1919.0);
        x += 0.25;
    }
    return sum;
}
`

// A NaN from a division has a sign that the processor chooses, so each NaN
// has one code.
const floatPickMain = `import "std/process";

function code(v: f64): i64 {
    if (v != v) { return 7i64; }
    return f64_bits(v) % 1000003i64;
}
function main(): i32 {
    let zero = (process.arguments().len() - 1) as f64;
    let nan = zero / zero;
    let xs: f64[] = [nan, zero, 0.0 - zero, 1.0 / zero, -1.0 / zero, -3.5, 0.25, 254.5, 255.0, 255.5, 1.0e300, -1.0e300, 1.0e-320];
    let acc: i64 = (largest(xs) + largest([zero, -3.5, 254.5, 1.0e300, 255.5]) * 13) as i64 + code(total(9000)) + code(top([1.5 as f32, -7.0 as f32, 3.25 as f32, 0.0 as f32], 2.0 as f32) as f64) * 3i64;
    for x in xs {
        let s = code(clamp(x)) + code(clamp32(x as f32) as f64) * 3i64 + code(top([x as f32, 1.0 as f32], x as f32) as f64) * 5i64;
        acc = (acc * 31i64 + s + code(cap(x)) * 7i64 + code(low(x)) * 11i64) % 1000000007i64;
        for y in xs {
            let t = code(gt(x, y)) + code(lt(x, y)) * 3i64 + code(over(x, y)) * 5i64 + code(under(x, y)) * 7i64;
            let u = code(most(x, y)) + code(gt32(x as f32, y as f32) as f64) * 3i64 + code(not_strict(x, y)) * 5i64;
            acc = (acc * 37i64 + t + u * 11i64) % 1000000007i64;
        }
    }
    if (acc < 0i64) { acc = 0i64 - acc; }
    return (acc % 251i64) as i32;
}
`

// The picks change no result, for NaN, for each zero and for each infinity.
func TestSelfHostFloatPicksAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "picks.fern")
	if err := os.WriteFile(src, []byte(floatPickFuncs+floatPickMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "picks-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

// A compare of two floats that picks one of the two is one instruction on
// x86-64, and a compare with a conditional select on arm64. The library max
// and min keep the test of their first operand for NaN.
func TestSelfHostFloatPickInstructions(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "picks.fern")
	program := floatPickFuncs + "function main(): i32 { return (gt(1.0, 2.0) + lt(1.0, 2.0) + over(1.0, 2.0) + under(1.0, 2.0) + clamp(300.0) + cap(300.0) + low(0.25) + most(1.0, 2.0) + not_strict(1.0, 2.0)) as i32 + (gt32(1.0 as f32, 2.0 as f32) + clamp32(9.0 as f32) + top([1.0 as f32], 2.0 as f32)) as i32 + total(4) as i32 + largest([1.0, 3.0, 2.0]); }\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	type shape struct {
		name     string
		picks    []string
		compares int
	}
	targets := map[string]struct {
		compare *regexp.Regexp
		shapes  []shape
	}{
		"x86-64-linux": {regexp.MustCompile(`\bucomis[sd]\b`), []shape{
			{"__fn_gt:", []string{"maxsd"}, 0},
			{"__fn_lt:", []string{"minsd"}, 0},
			{"__fn_over:", []string{"maxsd"}, 0},
			{"__fn_under:", []string{"maxsd"}, 0},
			{"__fn_clamp:", []string{"maxsd", "minsd"}, 1},
			{"__fn_most:", []string{"maxsd"}, 2},
			{"__fn_gt32:", []string{"maxsd"}, 0},
			{"__fn_clamp32:", []string{"maxsd", "minsd"}, 1},
			{"__fn_not_strict:", nil, 1},
			{"__fn_top:", []string{"maxss"}, 0},
			{"__fn_cap:", []string{"minsd"}, 0},
			{"__fn_low:", []string{"maxsd"}, 0},
			{"__fn_largest:", nil, 1},
		}},
		"arm64-linux": {regexp.MustCompile(`\bfcmp\b`), []shape{
			{"__fn_gt:", []string{"fcsel"}, 1},
			{"__fn_lt:", []string{"fcsel"}, 1},
			{"__fn_over:", []string{"fcsel"}, 1},
			{"__fn_under:", []string{"fcsel"}, 1},
			{"__fn_clamp:", []string{"fcsel", "fcsel"}, 3},
			{"__fn_most:", []string{"fcsel"}, 3},
			{"__fn_gt32:", []string{"fcsel"}, 1},
			{"__fn_clamp32:", []string{"fcsel", "fcsel"}, 3},
			{"__fn_not_strict:", nil, 1},
			{"__fn_top:", []string{"fcsel"}, 1},
			{"__fn_cap:", []string{"fcsel"}, 1},
			{"__fn_low:", []string{"fcsel"}, 1},
			{"__fn_largest:", nil, 1},
		}},
	}
	for target, want := range targets {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for _, sh := range want.shapes {
				body := asmFunction(string(asm), sh.name)
				if body == "" {
					t.Fatalf("no %s in the listing", sh.name)
				}
				counts := map[string]int{}
				for _, p := range sh.picks {
					counts[p]++
				}
				for _, op := range []string{"maxsd", "minsd", "maxss", "minss", "fcsel"} {
					if n := strings.Count(body, "    "+op+" "); n != counts[op] {
						t.Errorf("%s has %d %s, want %d:\n%s", sh.name, n, op, counts[op], body)
					}
				}
				if n := len(want.compare.FindAllString(body, -1)); n != sh.compares {
					t.Errorf("%s has %d float compares, want %d:\n%s", sh.name, n, sh.compares, body)
				}
			}
		})
	}
}

// A loop makes each of its float constants one time, in front of the loop.
// On x86-64 the constant 0.0 is an exclusive OR of its register.
func TestSelfHostFloatConstantsLeaveLoops(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "total.fern")
	if err := os.WriteFile(src, []byte(floatPickFuncs+"function main(): i32 { return total(4) as i32; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	targets := map[string]struct{ constant, pick *regexp.Regexp }{
		"x86-64-linux": {regexp.MustCompile(`movq %r\d+, %xmm\d+|xorpd %xmm\d+, %xmm\d+`), regexp.MustCompile(`\bmaxsd\b`)},
		"arm64-linux":  {regexp.MustCompile(`ldr\s+d\d+, =`), regexp.MustCompile(`\bfcsel\b`)},
	}
	for target, re := range targets {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			body := asmFunction(string(asm), "__fn_total:")
			made := re.constant.FindAllStringIndex(body, -1)
			pick := re.pick.FindStringIndex(body)
			if len(made) != 5 || pick == nil {
				t.Fatalf("%d float constants and pick %v, want 5 constants and one pick:\n%s", len(made), pick, body)
			}
			if last := made[len(made)-1][0]; last > pick[0] {
				t.Errorf("a float constant is made after the pick, in the loop:\n%s", body)
			}
		})
	}
}
