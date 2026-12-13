package e2e

import (
	"testing"
)

const freshLocalSrc = `enum List { Cons(i32, List), Nil }
function build(n: i32): List { if (n == 0) { return Nil; } return Cons(n, build(n - 1)); }
function sum(l: List): i32 { match (l) { Cons(h, t) => { return h + sum(t); }, Nil => { return 0; } } }
function relay(xs: List): List { let r: List = build(4); return r; }   // ignores xs, returns a fresh local
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 100) { total = total + sum(relay(build(3))); i = i + 1; }   // build(4) sum = 10
    if (total != 1000) { return 999; }
    return __rc_underflow_count();
}`

func TestX86_64FreshLocalReturn(t *testing.T) {
	if _, code := compileAndRunX86_64FreeOn(t, freshLocalSrc); code != 0 {
		t.Errorf("fresh-local return: got %d, want 0", code)
	}
}

func TestArm64FreshLocalReturn(t *testing.T) {
	if _, code := compileAndRunArm64FreeOn(t, freshLocalSrc); code != 0 {
		t.Errorf("fresh-local return: got %d, want 0", code)
	}
}

func TestWASMFreshLocalReturn(t *testing.T) {
	if got := runWasm(t, freshLocalSrc); got != 0 {
		t.Errorf("fresh-local return: got %d, want 0", got)
	}
	bump := func(n string) string {
		return `enum List { Cons(i32, List), Nil }
function build(n: i32): List { if (n == 0) { return Nil; } return Cons(n, build(n - 1)); }
function sum(l: List): i32 { match (l) { Cons(h, t) => { return h + sum(t); }, Nil => { return 0; } } }
function relay(xs: List): List { let r: List = build(4); return r; }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    while (i < ` + n + `) { let u: i32 = sum(relay(build(3))); i = i + 1; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
	}
	if small, large := heapWorkingSet(t, runWasmOutput, bump("500")), heapWorkingSet(t, runWasmOutput, bump("5000")); small != large {
		t.Errorf("fresh-local return should be bounded: N=500 -> %d, N=5000 -> %d", small, large)
	}
}
