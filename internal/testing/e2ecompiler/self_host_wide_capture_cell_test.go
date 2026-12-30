package e2ecompiler

import "testing"

// Two closures of one block capture one wide variable, and thus share its
// cell. The first closure is called only, also after the second closure is
// bound, so the lift makes it a function that takes the cell.
const wideCaptureCellSrc = `function main(): i32 {
    let c0: i32 = 639;
    let b: i64 = 5i64 << 32i64;
    let f1: (i32) => i32 = (x: i32) => x + ((b >> 32i64) as i32);
    let r1: i32 = f1(if (c0 > 3) { f1(c0) } else { c0 });
    let f2: (i32) => i32 = (y: i32) => y ^ ((b >> 32i64) as i32);
    let g = [f2];
    let r2: i32 = g[0](f1(c0));
    let w: f64 = 2.5;
    let h1: (f64) => f64 = (x: f64) => x * w;
    let s1: f64 = h1(if (c0 > 3) { h1(1.0) } else { 0.0 });
    let h2: (f64) => f64 = (y: f64) => y + w;
    let hs = [h2];
    let s2: f64 = hs[0](h1(2.0));
    print(r1.to_string() + " " + r2.to_string() + " " + s1.to_string() + " " + s2.to_string());
    return 0;
}
`

func wideCaptureCellWant(t *testing.T) string {
	t.Helper()
	want, code := runInterp(t, wideCaptureCellSrc)
	if code != 0 || want != "649 641 6.25 7.5\n" {
		t.Fatalf("interpreter: exit %d, stdout %q", code, want)
	}
	return want
}

func TestSelfHostWideCaptureCellX86_64(t *testing.T) {
	cli := newStrictCLI(t)
	want := wideCaptureCellWant(t)
	if code, out := cli.runX86(t, cli.emit(t, "x86-64-linux", wideCaptureCellSrc)); code != 0 || out != want {
		t.Fatalf("exit %d, stdout %q; want 0, %q", code, out, want)
	}
}

func TestSelfHostWideCaptureCellArm64(t *testing.T) {
	gcc, qemu := arm64Tooling(t)
	cli := newStrictCLI(t)
	want := wideCaptureCellWant(t)
	if code, out := runArm64(t, gcc, qemu, cli.emit(t, "arm64-linux", wideCaptureCellSrc)); code != 0 || out != want {
		t.Fatalf("arm64: exit %d, stdout %q; want 0, %q", code, out, want)
	}
}

func TestSelfHostWideCaptureCellWasm(t *testing.T) {
	cli := newStrictCLI(t)
	want := wideCaptureCellWant(t)
	if code, out := runWasm(t, cli.emit(t, "wasm32-wasi", wideCaptureCellSrc)); code != 0 || out != want {
		t.Fatalf("wasm: exit %d, stdout %q; want 0, %q", code, out, want)
	}
}
