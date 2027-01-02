package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function converts between an integer and a float that is in a float
// register. The scale functions convert an integer of each width and sign.
// The whole functions convert a product to an integer of each width and
// sign. total starts a sum at 0.0 and converts the counter of its loop.
const floatConvertFuncs = `@noinline function scale(a: i32, t: f64): f64 {
    return a as f64 * t;
}
@noinline function scale64(a: i64, t: f64): f64 {
    return a as f64 * t;
}
@noinline function scale_u32(a: u32, t: f64): f64 {
    return a as f64 * t;
}
@noinline function scale_u64(a: u64, t: f64): f64 {
    return a as f64 * t;
}
@noinline function scale32(a: i32, t: f32): f32 {
    return a as f32 * t;
}
@noinline function whole(x: f64, t: f64): i32 {
    return (x * t) as i32;
}
@noinline function whole64(x: f64, t: f64): i64 {
    return (x * t) as i64;
}
@noinline function whole_u32(x: f64, t: f64): u32 {
    return (x * t) as u32;
}
@noinline function whole_u64(x: f64, t: f64): u64 {
    return (x * t) as u64;
}
@noinline function total(n: i32, t: f64): f64 {
    let sum = 0.0;
    for i in 0..n {
        sum += i as f64 * t;
    }
    return sum;
}
`

// A NaN from a division has a sign that the processor chooses, so each NaN
// has one code.
const floatConvertMain = `import "std/process";

function code(v: f64): i64 {
    if (v != v) { return 7i64; }
    return f64_bits(v) % 1000003i64;
}
function main(): i32 {
    let zero = (process.arguments().len() - 1) as f64;
    let nan = zero / zero;
    let one = process.arguments().len();
    let ints: i64[] = [0i64, 1i64, -1i64, 255i64, 2147483647i64, -2147483648i64, 4294967295i64, 9007199254740993i64, 9223372036854775807i64, -9223372036854775807i64 - 1i64];
    let acc: i64 = code(total(1000 * one, 0.25));
    for v in ints {
        let s = code(scale(v as i32, 0.5)) + code(scale64(v, 0.5)) * 3i64 + code(scale_u32(v as u32, 0.5)) * 5i64 + code(scale_u64(v as u64, 0.5)) * 7i64;
        acc = (acc * 31i64 + s + code(scale32(v as i32, 0.5 as f32) as f64) * 11i64) % 1000000007i64;
    }
    let floats: f64[] = [nan, zero, 0.0 - zero, 1.0 / zero, -1.0 / zero, 0.5, -0.5, 1.5, -1.5, 255.9, 2147483647.5, 2147483648.0, -2147483648.5, -2147483649.0, 4294967295.5, 4294967296.0, 9.3e18, -9.3e18, 1.9e19, 1.0e300, -1.0e300];
    for x in floats {
        let s = whole(x, 1.0) as i64 + whole64(x, 1.0) % 1000003i64 * 3i64 + whole_u32(x, 1.0) as i64 * 5i64 + (whole_u64(x, 1.0) % 1000003u64) as i64 * 7i64;
        acc = (acc * 37i64 + s) % 1000000007i64;
    }
    if (acc < 0i64) { acc = 0i64 - acc; }
    return (acc % 251i64) as i32;
}
`

// The conversions change no result, for each width, for each sign, for NaN
// and for a float outside the range of the integer.
func TestSelfHostFloatConversionsAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "convert.fern")
	if err := os.WriteFile(src, []byte(floatConvertFuncs+floatConvertMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "convert-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

// On x86-64 a conversion uses the float register of the value. An integer
// converts with one instruction into the float register of the result. A
// float converts from its float register, and 0.0 is an exclusive OR. No
// float goes through a general register on its way to a float register. A
// float in the range of a signed integer converts with one instruction, one
// compare and one jump that the processor takes.
func TestSelfHostFloatConversionInstructions(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "convert.fern")
	// A parameter with one value in all the calls is a constant, so each
	// function has two calls with different values.
	program := floatConvertFuncs + `function sums(n: i32, t: f64): f64 {
    return scale(n, t) + scale64(n as i64, t) + scale_u32(n as u32, t) + scale_u64(n as u64, t) + scale32(n, t as f32) as f64 + total(n, t);
}
function wholes(x: f64, t: f64): i32 {
    return whole(x, t) + whole64(x, t) as i32 + whole_u32(x, t) as i32 + whole_u64(x, t) as i32;
}
function main(): i32 { return (sums(3, 0.5) + sums(4, 0.25)) as i32 + wholes(1.0, 2.0) + wholes(3.0, 4.0); }
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	// The destination is a register of the allocator, not the scratch %xmm0.
	direct := regexp.MustCompile(`    cvtsi2s[sd] %r\w+, %xmm([1-9]|1[0-5])\n`)
	// A signed conversion reads the register of the value. An unsigned one
	// changes its operand, so it has a copy.
	fromFloat := regexp.MustCompile(`    cvttsd2si %xmm([1-9]|1[0-5]), %\w+\n    (cmpl \$-2147483648, %\w+|movabsq \$0x8000000000000000, %rcx\n    cmpq %rcx, %\w+)\n    jne |    movapd %xmm\d+, %xmm0\n    (cvttsd2si|movaps) `)
	throughGeneral := regexp.MustCompile(`    movq %xmm\d+, (%r\w+)\n    movq (%r\w+), %xmm\d+\n`)
	shapes := []struct {
		name            string
		direct, convert int
	}{
		{"__fn_scale:", 1, 0},
		{"__fn_scale64:", 1, 0},
		{"__fn_scale_u32:", 1, 0},
		{"__fn_scale32:", 1, 0},
		{"__fn_total:", 1, 0},
		{"__fn_whole:", 0, 1},
		{"__fn_whole64:", 0, 1},
		{"__fn_whole_u32:", 0, 1},
		{"__fn_whole_u64:", 0, 1},
	}
	for _, sh := range shapes {
		body := asmFunction(string(asm), sh.name)
		if body == "" {
			t.Fatalf("no %s in the listing", sh.name)
		}
		if n := len(direct.FindAllString(body, -1)); n != sh.direct {
			t.Errorf("%s has %d conversions into a float register, want %d:\n%s", sh.name, n, sh.direct, body)
		}
		if n := len(fromFloat.FindAllString(body, -1)); n != sh.convert {
			t.Errorf("%s has %d conversions from a float register, want %d:\n%s", sh.name, n, sh.convert, body)
		}
		for _, m := range throughGeneral.FindAllStringSubmatch(body, -1) {
			if m[1] == m[2] {
				t.Errorf("%s moves a float through %s:\n%s", sh.name, m[1], body)
			}
		}
	}
	if whole := asmFunction(string(asm), "__fn_whole:"); regexp.MustCompile(`minsd|maxsd|movabsq`).MatchString(whole) {
		t.Errorf("__fn_whole clamps the float before it converts it:\n%s", whole)
	}
	total := asmFunction(string(asm), "__fn_total:")
	// The entry block also makes the 0 of the loop counter, in either order.
	if !regexp.MustCompile(`\.Lssa_total_0:\n(?:    xorl %\w+, %\w+\n)?    xorpd %xmm\d+, %xmm\d+\n`).MatchString(total) || strings.Contains(total, "movabsq $0,") {
		t.Errorf("__fn_total does not make 0.0 with an exclusive OR:\n%s", total)
	}
}
