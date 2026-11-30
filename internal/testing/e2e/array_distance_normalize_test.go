package e2e

import "testing"

const arrayDistanceNormalizeProg = `
import "std/array" as array;
function approx(a: f64, b: f64): boolean { let d: f64 = a - b; if (d < 0.0) { d = 0.0 - d; } return d < 0.0001; }
function main(): i32 {
    if (!approx([0.0, 0.0].distance([3.0, 4.0]), 5.0)) { return 1; }
    if (!approx([1.0, 2.0].distance([1.0, 2.0]), 0.0)) { return 2; }  // equal -> 0
    if (!approx([1.0, 2.0, 3.0].distance([4.0, 6.0, 3.0]), 5.0)) { return 3; }  // sqrt(9+16+0)
    // mismatched lengths -> shorter
    if (!approx([0.0, 0.0, 9.0].distance([3.0, 4.0]), 5.0)) { return 4; }
    // normalize -> unit vector
    let u: f64[] = [3.0, 4.0].normalize();
    if (!approx(u[0], 0.6)) { return 5; }
    if (!approx(u[1], 0.8)) { return 6; }
    if (!approx(u.norm(), 1.0)) { return 7; }
    // zero vector returned unchanged (no NaN from div by zero)
    let z: f64[] = [0.0, 0.0].normalize();
    if (!approx(z[0], 0.0)) { return 8; }
    if (!approx(z[1], 0.0)) { return 9; }
    // empty returned unchanged
    if (([] as f64[]).normalize().len() != 0) { return 10; }
    return 42;
}
`

func TestArrayDistanceNormalizeInterp(t *testing.T) {
	if got := runInterpExit(t, arrayDistanceNormalizeProg); got != 42 {
		t.Fatalf("interp got %d, want 42", got)
	}
}

func TestArrayDistanceNormalizeX86_64(t *testing.T) {
	if _, got := compileAndRunX86_64(t, arrayDistanceNormalizeProg); got != 42 {
		t.Fatalf("x86-64 got %d, want 42", got)
	}
}

func TestArrayDistanceNormalizeWasm(t *testing.T) {
	if got := compileAndRunWasmbinMain(t, arrayDistanceNormalizeProg); got != 42 {
		t.Fatalf("wasm got %d, want 42", got)
	}
}

func TestArrayDistanceNormalizeArm64(t *testing.T) {
	if _, got := compileAndRunArm64(t, arrayDistanceNormalizeProg); got != 42 {
		t.Fatalf("arm64 got %d, want 42", got)
	}
}
