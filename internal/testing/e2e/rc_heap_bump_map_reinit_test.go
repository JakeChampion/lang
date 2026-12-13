package e2e

import (
	"testing"
)

func mapReinitBumpSrc(n string) string {
	return `import "core/map";
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < ` + n + `) {
        let m: Map[i32, i32] = map_new(8);
        m = m.insert(i, i * 2);
        m = m.insert(i + 1, i * 3);
        acc = acc + m.get_or(i, 0);
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const mapReinitUnderflowSrc = `import "core/map";
function main(): i32 {
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < 200) {
        let m: Map[string, i32] = map_new(8);
        m = m.insert("alpha", i);
        m = m.insert("beta", i + 1);
        acc = acc + m.get_or("alpha", 0) + m.get_or("beta", 0);
        i = i + 1;
    }
    if (acc != 40000) { return 999; }
    return __rc_underflow_count();
}`

func TestX86_64MapReinitReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, mapReinitBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, mapReinitBumpSrc("5000"))
	if small != large {
		t.Errorf("map loop-let bump should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunX86_64FreeOn(t, mapReinitUnderflowSrc); code != 0 {
		t.Errorf("map reinit string K/V: code=%d (999=value mismatch, >0=over-release)", code)
	}
}

func TestArm64MapReinitReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, mapReinitBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, mapReinitBumpSrc("5000"))
	if small != large {
		t.Errorf("map loop-let bump should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunArm64FreeOn(t, mapReinitUnderflowSrc); code != 0 {
		t.Errorf("map reinit string K/V: code=%d", code)
	}
}

func TestWASMMapReinitReclaim(t *testing.T) {
	small := heapWorkingSet(t, runWasmOutput, mapReinitBumpSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, mapReinitBumpSrc("5000"))
	if small != large {
		t.Errorf("map loop-let bump should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if got := runWasm(t, mapReinitUnderflowSrc); got != 0 {
		t.Errorf("map reinit string K/V: got %d", got)
	}
}
