package e2e

import (
	"testing"
)

func genEnumCompositeBumpSrc(n string) string {
	return `enum Wrap[T] { W(T[]), Empty }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    let stem: string = "alpha";
    while (i < ` + n + `) {
        let d: string = (i % 10).to_string();
        let w: Wrap[string] = W([stem + d, stem + "y" + d, stem + "zz" + d]);
        match (w) {
            W(xs) => { acc = acc + xs.len(); },
            Empty => {},
        }
        i = i + 1;
    }
    if (acc < 0) { return acc; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const genEnumCompositeUnderflowSrc = `enum Wrap[T] { W(T[]), Empty }
function main(): i32 {
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < 200) {
        let stem: string = "s";
        let a: string[] = [stem + "x", stem + "yy", stem + "zzz"];
        let w: Wrap[string] = W(a);
        acc = acc + a[0].len() + a[2].len();
        match (w) { W(xs) => { acc = acc + xs[1].len(); }, Empty => {} }
        i = i + 1;
    }
    // per iter: len(sx)+len(szzz)+len(syy) = 2+4+3 = 9; sum over 200 = 1800
    if (acc != 1800) { return 999; }
    return __rc_underflow_count();
}`

func TestX86_64GenericEnumCompositePayloadReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, genEnumCompositeBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, genEnumCompositeBumpSrc("5000"))
	if small != large {
		t.Errorf("Wrap[string] bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if _, code := compileAndRunX86_64FreeOn(t, genEnumCompositeUnderflowSrc); code != 0 {
		t.Errorf("Wrap[string] reclaim: code=%d (999=value/UAF, >0=over-release)", code)
	}
}

func TestArm64GenericEnumCompositePayloadReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, genEnumCompositeBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, genEnumCompositeBumpSrc("5000"))
	if small != large {
		t.Errorf("Wrap[string] bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if _, code := compileAndRunArm64FreeOn(t, genEnumCompositeUnderflowSrc); code != 0 {
		t.Errorf("Wrap[string] reclaim: code=%d", code)
	}
}

func TestWASMGenericEnumCompositePayloadReclaim(t *testing.T) {
	small := heapWorkingSet(t, runWasmOutput, genEnumCompositeBumpSrc("5000"))
	large := heapWorkingSet(t, runWasmOutput, genEnumCompositeBumpSrc("50000"))
	if small != large {
		t.Errorf("Wrap[string] bump should be bounded: N=5000 -> %d, N=50000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("wasm heap-allocates; expected a non-zero bounded high-water, got 0")
	}
	if got := runWasm(t, genEnumCompositeUnderflowSrc); got != 0 {
		t.Errorf("Wrap[string] reclaim: got %d", got)
	}
}
