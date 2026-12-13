package e2e

import (
	"testing"
)

func arrOfStrBumpSrc(n string) string {
	return `@noinline function ids(s: string): string { return s; }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < ` + n + `) {
        let g: string[][] = [[ids("aa"), "bb"], [ids("cc")]];
        acc = acc + g[0][1].len();
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const arrOfStrUnderflowSrc = `@noinline function ids(s: string): string { return s; }
function main(): i32 {
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < 200) {
        let g: string[][] = [[ids("alpha"), "beta"], [ids("gamma")]];
        acc = acc + g[0][0].len() + g[1][0].len();
        i = i + 1;
    }
    // ("alpha"=5 + "gamma"=5) * 200 = 2000
    if (acc != 2000) { return 999; }
    return __rc_underflow_count();
}`

func TestX86_64ArrayOfStrReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, arrOfStrBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, arrOfStrBumpSrc("5000"))
	if small != large {
		t.Errorf("string[][] bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if _, code := compileAndRunX86_64FreeOn(t, arrOfStrUnderflowSrc); code != 0 {
		t.Errorf("string[][] reclaim: code=%d (999=value mismatch, >0=over-release)", code)
	}
}

func TestArm64ArrayOfStrReclaim(t *testing.T) {
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, arrOfStrBumpSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, arrOfStrBumpSrc("5000"))
	if small != large {
		t.Errorf("string[][] bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if _, code := compileAndRunArm64FreeOn(t, arrOfStrUnderflowSrc); code != 0 {
		t.Errorf("string[][] reclaim: code=%d", code)
	}
}

func TestWASMArrayOfStrReclaim(t *testing.T) {
	small := heapWorkingSet(t, runWasmOutput, arrOfStrBumpSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, arrOfStrBumpSrc("5000"))
	if small != large {
		t.Errorf("string[][] bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("wasm two-word string[][] heap-allocates; expected a non-zero bounded high-water, got 0")
	}
	if got := runWasm(t, arrOfStrUnderflowSrc); got != 0 {
		t.Errorf("string[][] reclaim: got %d", got)
	}
}
