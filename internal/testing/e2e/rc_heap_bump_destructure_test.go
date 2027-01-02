package e2e

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"testing"
)

func destructureBumpGrowthSrc(n string) string {
	return `function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let p: (i32[], i32) = ([i, i + 1, i + 2], i);
        let (a, b) = p;
        sum = sum + a[0] + b;
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const destructureUnderflowSrc = `function main(): i32 {
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < 200) {
        let p: (i32[], i32) = ([i, i + 1, i + 2], i);
        let (a, b) = p;
        sum = sum + a[0] + b;
        i = i + 1;
    }
    return __rc_underflow_count();
}`

func TestX86_64DestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, destructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, destructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d (a leak would grow with N)", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunX86_64FreeOn(t, destructureUnderflowSrc); code != 0 {
		t.Errorf("destructure over-releases = %d, want 0", code)
	}
}

func TestArm64DestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, destructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, destructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunArm64FreeOn(t, destructureUnderflowSrc); code != 0 {
		t.Errorf("destructure over-releases = %d, want 0", code)
	}
}

func TestWASMDestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, runWasmOutput, destructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, destructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if got := runWasm(t, destructureUnderflowSrc); got != 0 {
		t.Errorf("destructure over-releases = %d, want 0", got)
	}
}

func nestedDestructureBumpGrowthSrc(n string) string {
	return `function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let p: (i32, (i32[], i32)) = (i, ([i, i + 1, i + 2], i));
        let (x, (a, b)) = p;
        sum = sum + x + a[0] + b;
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const nestedDestructureUnderflowSrc = `function main(): i32 {
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < 200) {
        let p: (i32, (i32[], i32)) = (i, ([i, i + 1, i + 2], i));
        let (x, (a, b)) = p;
        sum = sum + x + a[0] + b;
        i = i + 1;
    }
    return __rc_underflow_count();
}`

func TestX86_64NestedDestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, nestedDestructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, nestedDestructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("nested destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d (a leaked inner box would grow with N)", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunX86_64FreeOn(t, nestedDestructureUnderflowSrc); code != 0 {
		t.Errorf("nested destructure over-releases = %d, want 0", code)
	}
}

func TestArm64NestedDestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, nestedDestructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, nestedDestructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("nested destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if _, code := compileAndRunArm64FreeOn(t, nestedDestructureUnderflowSrc); code != 0 {
		t.Errorf("nested destructure over-releases = %d, want 0", code)
	}
}

func TestWASMNestedDestructureHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	small := heapWorkingSet(t, runWasmOutput, nestedDestructureBumpGrowthSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, nestedDestructureBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("nested destructure bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
	if got := runWasm(t, nestedDestructureUnderflowSrc); got != 0 {
		t.Errorf("nested destructure over-releases = %d, want 0", got)
	}
}
