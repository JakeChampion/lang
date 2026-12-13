package e2e

import (
	"testing"
)

const wideReuseSrc = `struct Acc { total: i64, scale: f64, n: i32 }
function main(): i32 {
    let p: Acc = Acc { total: 0, scale: 1.0, n: 0 };
    let i: i32 = 0;
    while (i < 1000) {
        p = Acc { total: p.total + 3000000000, scale: p.scale, n: p.n + 1 };
        i = i + 1;
    }
    // 1000 * 3e9 = 3e12 — far past i32 range; a truncated temp cannot
    // reproduce it. Check via division back down to i32 range.
    let q: i64 = p.total / 3000000000;
    if (q != 1000) { return 90; }
    if (p.n != 1000) { return 91; }
    if (p.scale != 1.0) { return 92; }
    // Field SWAP through the wide temps — the read-before-overwrite hazard
    // the temps exist for: both i64 reads must complete (width-correct)
    // before the reused box is overwritten.
    let w: Swap = Swap { a: 6000000000, b: 7000000000 };
    let j: i32 = 0;
    while (j < 3) {
        w = Swap { a: w.b, b: w.a };
        j = j + 1;
    }
    if (w.a / 1000000000 != 7) { return 93; }
    if (w.b / 1000000000 != 6) { return 94; }
    return __rc_underflow_count();
}
struct Swap { a: i64, b: i64 }`

func TestX86_64WideFieldReuse(t *testing.T) {
	if out, code := compileAndRunX86_64FreeOn(t, wideReuseSrc); code != 0 {
		t.Errorf("wide-field reuse churn: got %d, want 0 (90/91/92 = value corrupted, else underflow)\n%s", code, out)
	}
}

func TestArm64WideFieldReuse(t *testing.T) {
	if out, code := compileAndRunArm64FreeOn(t, wideReuseSrc); code != 0 {
		t.Errorf("wide-field reuse churn: got %d, want 0 (90/91/92 = value corrupted, else underflow)\n%s", code, out)
	}
}

func TestWASMWideFieldReuse(t *testing.T) {
	if got := runWasm(t, wideReuseSrc); got != 0 {
		t.Errorf("wide-field reuse churn: got %d, want 0", got)
	}
	bump := func(n string) string {
		return `struct Acc { total: i64, scale: f64, n: i32 }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let p: Acc = Acc { total: 0, scale: 1.0, n: 0 };
    let i: i32 = 0;
    while (i < ` + n + `) {
        p = Acc { total: p.total + 1, scale: p.scale, n: p.n + 1 };
        i = i + 1;
    }
    if (p.n < 1) { return 0 - 1; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
	}
	small := heapWorkingSet(t, runWasmOutput, bump("2000"))
	large := heapWorkingSet(t, runWasmOutput, bump("20000"))
	if small != large {
		t.Errorf("wide-field self-overwrite should be in-place (bounded): N=2000 -> %d, N=20000 -> %d", small, large)
	}
}
