package e2e

import (
	"testing"
)

func appendReturnPosBumpSrc(n string) string {
	return `function step(acc: i32[], v: i32): i32[] {
    if (v >= 0) { return acc.append(v); }
    return acc;
}
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let acc: i32[] = [];
    let i: i32 = 0;
    while (i < ` + n + `) { acc = step(acc, i); i = i + 1; }
    if (acc.len() != ` + n + `) { return 255; }
    print((((__heap_bump_bytes() as i32) - before) / 256).to_string());
    return 0;
}`
}

func TestX86_64AppendReturnPosBounded(t *testing.T) {
	n1 := heapWorkingSet(t, compileAndRunX86_64FreeOn, appendReturnPosBumpSrc("60"))
	n2 := heapWorkingSet(t, compileAndRunX86_64FreeOn, appendReturnPosBumpSrc("120"))
	assertSubQuadratic(t, "x86-64-linux", n1, n2)
}

func TestWASMAppendReturnPosBounded(t *testing.T) {
	n1 := heapWorkingSet(t, runWasmOutput, appendReturnPosBumpSrc("60"))
	n2 := heapWorkingSet(t, runWasmOutput, appendReturnPosBumpSrc("120"))
	assertSubQuadratic(t, "wasm32-wasi", n1, n2)
}
