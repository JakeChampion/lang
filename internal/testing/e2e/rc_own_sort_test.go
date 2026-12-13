package e2e

import (
	"testing"
)

const ownInplaceSortSrc = `
import "core/cmp";
function main(): i32 {
    let acc: i32 = 0;
    let i: i32 = 0;
    while (i < 100) {
        let a: i32[] = cmp.sort_in_place([5, 3, 8, 1, 9, 2, 7, 4, 6]);
        if (a[0] != 1) { return 10; }
        if (a[8] != 9) { return 11; }
        if (a[4] != 5) { return 12; }   // median
        let b: i32[] = cmp.sort_desc_in_place([5, 3, 8, 1, 9, 2, 7, 4, 6]);
        if (b[0] != 9) { return 20; }
        if (b[8] != 1) { return 21; }
        acc = acc + a[0] + b[0];        // 1 + 9 = 10 per iter
        i = i + 1;
    }
    if (acc != 1000) { return 1; }
    return __rc_underflow_count();
}`

func TestX86_64OwnInplaceSort(t *testing.T) {
	if _, code := compileAndRunX86_64FreeOn(t, ownInplaceSortSrc); code != 0 {
		t.Errorf("in-place own sort: got %d, want 0", code)
	}
}

func TestArm64OwnInplaceSort(t *testing.T) {
	if _, code := compileAndRunArm64FreeOn(t, ownInplaceSortSrc); code != 0 {
		t.Errorf("in-place own sort: got %d, want 0", code)
	}
}

func TestWASMOwnInplaceSort(t *testing.T) {
	if got := runWasm(t, ownInplaceSortSrc); got != 0 {
		t.Errorf("in-place own sort: got %d, want 0", got)
	}
	bump := func(n string) string {
		return `
import "core/cmp";
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    while (i < ` + n + `) {
        let a: i32[] = cmp.sort_in_place([5, 3, 8, 1, 9, 2, 7, 4, 6]);
        let u: i32 = a[0];
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
	}
	if small, large := heapWorkingSet(t, runWasmOutput, bump("500")), heapWorkingSet(t, runWasmOutput, bump("5000")); small != large {
		t.Errorf("in-place sort should be bounded: N=500 -> %d, N=5000 -> %d", small, large)
	}
}
