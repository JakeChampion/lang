package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// clampw gives `min` an integer that became a float. The value of pick is a
// phi of two such floats. The value of maybe is a phi of one such float and a
// parameter, which can be a NaN.
const floatNumberFuncs = `import "std/f64";
@noinline function clampw(x: f64, w: i32): f64 {
    return x.max(0.0).min((w - 1) as f64);
}
@noinline function pick(a: i32, b: i32, t: bool): bool {
    let c = if (t) { a as f64 } else { b as f64 };
    return c == c && !(c != c) && c <= c && c >= c && !(c < c) && !(c > c);
}
@noinline function maybe(a: i32, x: f64, t: bool): bool {
    let c = if (t) { a as f64 } else { x };
    return c != c;
}
`

const floatNumberMain = `import "std/process";

function main(): i32 {
    let n = process.arguments().len();
    let zero = (n - 1) as f64;
    let nan = zero / zero;
    let acc = 0;
    let xs: f64[] = [nan, -3.5, 0.0, 2.25, 4.0, 100.0, 1.0 / zero, -1.0 / zero];
    for x in xs {
        let c = clampw(x, 5 * n);
        acc = (acc * 7 + (if (c != c) { 5 } else { (c * 4.0) as i32 })) % 100003;
        acc = acc * 3 + (if (maybe(n, x, false)) { 1 } else { 0 }) + (if (maybe(n, x, true)) { 2 } else { 0 });
    }
    if (!pick(3, 4, n == 1) || !pick(3, 4, n != 1)) {
        return 1;
    }
    return acc % 251;
}
`

// A float compare of a value with itself is a constant when the value is not
// a NaN. The branch on that constant goes, and a value that can be a NaN
// keeps its test.
func TestSelfHostFloatCompareOfANumberWithItselfFolds(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "number.fern")
	if err := os.WriteFile(src, []byte(floatNumberFuncs+floatNumberMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	if want == 1 {
		t.Fatalf("the interpreter gives 1: pick is false")
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "number-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}

	asm, err := os.ReadFile(buildSelfHostCLI(t).emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	compare := regexp.MustCompile(`    ucomis[sd] (%xmm\d+), (%xmm\d+)\n`)
	shapes := []struct {
		name          string
		self, compare int
	}{
		// The test of x for a NaN, and the test of x against 0.0.
		{"__fn_clampw:", 1, 2},
		{"__fn_pick:", 0, 0},
		{"__fn_maybe:", 1, 1},
	}
	for _, sh := range shapes {
		body := asmFunction(string(asm), sh.name)
		if body == "" {
			t.Fatalf("no %s in the listing", sh.name)
		}
		all := compare.FindAllStringSubmatch(body, -1)
		self := 0
		for _, m := range all {
			if m[1] == m[2] {
				self++
			}
		}
		if self != sh.self || len(all) != sh.compare {
			t.Errorf("%s has %d float compares, %d of a value with itself, want %d and %d:\n%s", sh.name, len(all), self, sh.compare, sh.self, body)
		}
	}
}
