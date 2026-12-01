package e2e

import "testing"

const numCumulativeProg = `
import "std/array";
function main(): i32 {
    let xs: i32[] = [1, 2, 3, 4];
    let cs: i32[] = xs.cumsum();
    if (cs.len() != 4 || cs[0] != 1 || cs[1] != 3 || cs[2] != 6 || cs[3] != 10) { return 1; }
    let cp: i32[] = xs.cumproduct();
    if (cp.len() != 4 || cp[0] != 1 || cp[1] != 2 || cp[2] != 6 || cp[3] != 24) { return 2; }
    // Empty and single-element.
    let e: i32[] = [];
    if (e.cumsum().len() != 0 || e.cumproduct().len() != 0) { return 3; }
    let one: i32[] = [42];
    if (one.cumsum()[0] != 42 || one.cumproduct()[0] != 42) { return 4; }
    // Last element equals the full reduction.
    if (xs.cumsum()[3] != xs.sum()) { return 5; }
    if (xs.cumproduct()[3] != xs.product()) { return 6; }
    // i64 width.
    let ls: i64[] = [1000000000, 2000000000, 3000000000];
    let lcs: i64[] = ls.cumsum();
    if (lcs[2] != 6000000000) { return 7; }
    return 42;
}
`

func TestNumCumulativeInterp(t *testing.T) {
	if got := runInterpExit(t, numCumulativeProg); got != 42 {
		t.Fatalf("interp got %d, want 42", got)
	}
}

func TestNumCumulativeX86_64(t *testing.T) {
	if _, got := compileAndRunX86_64(t, numCumulativeProg); got != 42 {
		t.Fatalf("x86-64 got %d, want 42", got)
	}
}

func TestNumCumulativeWasm(t *testing.T) {
	if got := compileAndRunWasmbinMain(t, numCumulativeProg); got != 42 {
		t.Fatalf("wasm got %d, want 42", got)
	}
}

func TestNumCumulativeArm64(t *testing.T) {
	if _, got := compileAndRunArm64(t, numCumulativeProg); got != 42 {
		t.Fatalf("arm64 got %d, want 42", got)
	}
}
