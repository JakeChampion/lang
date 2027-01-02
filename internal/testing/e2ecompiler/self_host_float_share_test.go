package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each left operand of an operation in these functions has its last use
// there. sub and div are in the mix because they do not commute. both reads
// the constants 0.5 and 0.1 as an f32 and as an f64 in one block.
const floatShareFuncs = `@noinline function mix(a: f64, b: f64, t: f64): f64 {
    return a * (1.0 - t) + b * t;
}
@noinline function bilinear(p: f64, q: f64, r: f64, s: f64, tx: f64, ty: f64): f64 {
    let top = p * (1.0 - tx) + q * tx;
    let bottom = r * (1.0 - tx) + s * tx;
    return top * (1.0 - ty) + bottom * ty;
}
@noinline function ratio(a: f64, b: f64, c: f64): f64 {
    return (a - b) / (c - b) - (b - a) / (b - c) * 0.5;
}
@noinline function ratio32(a: f32, b: f32, c: f32): f32 {
    return (a - b) / (c - b) + b * a;
}
@noinline function both(a: f32, b: f64): f64 {
    let x: f32 = a * (0.5 as f32) + (0.1 as f32);
    let y: f64 = b * 0.5 + 0.1;
    let z: f32 = (a + (0.1 as f32)) * (0.5 as f32);
    return x as f64 + y + z as f64 + (b + 0.1) * 0.5;
}
`

const floatShareMain = `import "std/process";

function main(): i32 {
    let one = process.arguments().len() as f64;
    let acc = 0.0;
    for i in 0..40 {
        let x = i as f64 * 0.37 * one;
        acc += mix(x, 3.0 - x, 0.25) + bilinear(x, x + 1.0, x * 2.0, 4.0, 0.5, 0.125) + ratio(x, 9.5, x * x + 10.0);
        acc += ratio32(x as f32, 2.5 as f32, 7.0 as f32) as f64 + both(x as f32, x);
    }
    return (acc * 16.0) as i32 & 127;
}
`

// A float result takes the register of an operand that has its last use at
// the operation. A block makes each float constant one time, so the two
// `1.0 - tx` of bilinear are one subtraction. The values stay the same on
// each target.
func TestSelfHostFloatResultSharesAnOperandRegister(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "share.fern")
	if err := os.WriteFile(src, []byte(floatShareFuncs+floatShareMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "share-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}

	asm, err := os.ReadFile(buildSelfHostCLI(t).emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	// An operation of x86-64 writes its left operand, so a result in another
	// register costs a copy. bilinear reads 1.0 two times, and its one copy
	// keeps the constant for the second read.
	shapes := []struct {
		name                    string
		copies, constants, subs int
	}{
		{"__fn_mix:", 0, 1, 1},
		{"__fn_bilinear:", 1, 1, 2},
	}
	for _, sh := range shapes {
		body := asmFunction(string(asm), sh.name)
		if body == "" {
			t.Fatalf("no %s in the listing", sh.name)
		}
		if n := strings.Count(body, "movapd") + strings.Count(body, "movaps"); n != sh.copies {
			t.Errorf("%s copies a float register %d times, want %d:\n%s", sh.name, n, sh.copies, body)
		}
		if n := strings.Count(body, "movabsq"); n != sh.constants {
			t.Errorf("%s makes %d float constants, want %d:\n%s", sh.name, n, sh.constants, body)
		}
		if n := strings.Count(body, "subsd"); n != sh.subs {
			t.Errorf("%s has %d subtractions, want %d:\n%s", sh.name, n, sh.subs, body)
		}
	}
}
