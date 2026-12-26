package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each left operand of an operation in these functions has its last use
// there. sub and div are in the mix because they do not commute.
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
`

const floatShareMain = `function main(): i32 {
    let one = args().len() as f64;
    let acc = 0.0;
    for i in 0..40 {
        let x = i as f64 * 0.37 * one;
        acc += mix(x, 3.0 - x, 0.25) + bilinear(x, x + 1.0, x * 2.0, 4.0, 0.5, 0.125) + ratio(x, 9.5, x * x + 10.0);
        acc += ratio32(x as f32, 2.5 as f32, 7.0 as f32) as f64;
    }
    return (acc * 16.0) as i32 & 127;
}
`

// A float result takes the register of an operand that has its last use at
// the operation. The values stay the same on each target.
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
	// register costs a copy.
	for _, name := range []string{"__fn_mix:", "__fn_bilinear:"} {
		body := asmFunction(string(asm), name)
		if body == "" {
			t.Fatalf("no %s in the listing", name)
		}
		if n := strings.Count(body, "movapd") + strings.Count(body, "movaps"); n != 0 {
			t.Errorf("%s copies a float register %d times:\n%s", name, n, body)
		}
	}
}
