package e2e

import (
	"testing"
)

const mapOverwriteFreshKeySrc = `import "core/map";
import "std/i32";
@noinline
function suffix(i: i32): string { return "-a-wide-payload-past-any-inline-threshold-" + (i % 4).to_string(); }
function main(): i32 {
    let m: Map[string, i32] = map_new(4);
    let i: i32 = 0;
    while (i < 500) {
        m = m.insert("k" + suffix(i), i);
        i = i + 1;
    }
    return m.len() - 4;
}`

func mapOverwriteFreshKeyBumpSrc(n string) string {
	return `import "core/map";
import "std/i32";
@noinline
function suffix(i: i32): string { return "-a-wide-payload-past-any-inline-threshold-" + (i % 4).to_string(); }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let m: Map[string, i32] = map_new(4);
    let i: i32 = 0;
    while (i < ` + n + `) {
        m = m.insert("k" + suffix(i), i);
        i = i + 1;
    }
    if (m.len() != 4) { return 99; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const mapOverwriteAliasedKeyUnderflowSrc = `import "core/map";
import "std/i32";
@noinline
function suffix(i: i32): string { return "-a-wide-payload-past-any-inline-threshold-" + (i % 4).to_string(); }
function main(): i32 {
    let acc: i32 = 0;
    let i: i32 = 0;
    while (i < 200) {
        let m: Map[string, i32] = map_new(4);
        let k: string = "k" + suffix(i);
        m = m.insert(k, 1);
        m = m.insert(k, 2);
        m = m.insert("lit-key-long-literal", 1);
        m = m.insert("lit-key-long-literal", 2);
        let ks: string[] = ["e" + suffix(i)];
        m = m.insert(ks[0], 3);
        m = m.insert(ks[0], 4);
        acc = acc + (k.len() - ks[0].len()) + (m.get_or(k, 0) - 2) + (m.get_or(ks[0], 0) - 4) + (m.len() - 3);
        i = i + 1;
    }
    if (acc != 0) { return 99; }
    return __rc_underflow_count();
}`

func TestX86_64MapOverwriteKeyReclaim(t *testing.T) {
	_, stderr, code := runLeakCheckX86_64(t, mapOverwriteFreshKeySrc)
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	allocs, frees, live := parseLeakCheckLine(t, stderr)
	if allocs == 0 {
		t.Fatalf("expected allocations (keys are heap strings), got 0")
	}
	if allocs != frees || live != 0 {
		t.Errorf("overwritten map keys leak: allocs=%d frees=%d live_bytes=%d, want balanced / 0", allocs, frees, live)
	}
	if _, code := compileAndRunX86_64FreeOn(t, mapOverwriteAliasedKeyUnderflowSrc); code != 0 {
		t.Errorf("aliased-key overwrite: code=%d (99=wrong value, >0=over-release)", code)
	}
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, mapOverwriteFreshKeyBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, mapOverwriteFreshKeyBumpSrc("5000"))
	if small != large {
		t.Errorf("overwrite bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
}

func TestArm64MapOverwriteKeyReclaim(t *testing.T) {
	_, stderr, code := runLeakCheckArm64(t, mapOverwriteFreshKeySrc)
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	allocs, frees, live := parseLeakCheckLine(t, stderr)
	if allocs == 0 {
		t.Fatalf("expected allocations (keys are heap strings), got 0")
	}
	if allocs != frees || live != 0 {
		t.Errorf("overwritten map keys leak: allocs=%d frees=%d live_bytes=%d, want balanced / 0", allocs, frees, live)
	}
	if _, code := compileAndRunArm64FreeOn(t, mapOverwriteAliasedKeyUnderflowSrc); code != 0 {
		t.Errorf("aliased-key overwrite: code=%d (99=wrong value, >0=over-release)", code)
	}
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, mapOverwriteFreshKeyBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, mapOverwriteFreshKeyBumpSrc("5000"))
	if small != large {
		t.Errorf("overwrite bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
}

func TestWASMMapOverwriteKeyReclaim(t *testing.T) {
	small := heapWorkingSet(t, runWasmOutput, mapOverwriteFreshKeyBumpSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, mapOverwriteFreshKeyBumpSrc("5000"))
	if small != large {
		t.Errorf("overwrite bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if got := runWasm(t, mapOverwriteAliasedKeyUnderflowSrc); got != 0 {
		t.Errorf("aliased-key overwrite: code=%d (99=wrong value, >0=over-release)", got)
	}
}
