package e2e

import (
	"testing"
)

const ownedConsumingSrc = `enum List { Cons(i32, List), Nil }
function step(l: List): List {
    match (l) {
        Cons(h, t) => { return Cons(h + 1, t); },
        Nil => { return Nil; },
    }
}
function sum(l: List): i32 {
    match (l) { Cons(h, t) => { return h + sum(t); }, Nil => { return 0; } }
}
function build(n: i32): List {
    if (n == 0) { return Nil; }
    return Cons(n, build(n - 1));
}
function main(): i32 {
    // UNIQUE path: fresh build -> step consumes (frees the head box in the
    // arm, repacks) -> the loop-let reinit drop reclaims l2 next iteration.
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 200) {
        let l2: List = step(build(5));           // [5..1] -> [6,4,3,2,1]
        total = total + sum(l2);                 // 16
        i = i + 1;
    }
    if (total != 3200) { return 999; }
    // SHARED path: keep aliases the box (call-site retain inc -> rc 2), so
    // step's arm takes the dup + flat-dec branch: out shares keep's tail,
    // keep survives the call, and both lists stay readable.
    let keep: List = build(3);        // [3,2,1]
    let out: List = step(keep);       // [4,2,1] sharing keep's tail
    let a: i32 = sum(keep);           // 6
    let b: i32 = sum(out);            // 7
    if (a != 6) { return 90; }
    if (b != 7) { return 91; }
    return __rc_underflow_count();
}`

func TestX86_64OwnedConsumingMatch(t *testing.T) {
	if out, code := compileAndRunX86_64FreeOn(t, ownedConsumingSrc); code != 0 {
		t.Errorf("owned consuming match: got %d, want 0 (999=unique-path value, 90/91=shared-path value, else underflow)\n%s", code, out)
	}
}

func TestArm64OwnedConsumingMatch(t *testing.T) {
	if out, code := compileAndRunArm64FreeOn(t, ownedConsumingSrc); code != 0 {
		t.Errorf("owned consuming match: got %d, want 0 (999=unique-path value, 90/91=shared-path value, else underflow)\n%s", code, out)
	}
}

func TestWASMOwnedConsumingMatch(t *testing.T) {
	if got := runWasm(t, ownedConsumingSrc); got != 0 {
		t.Errorf("owned consuming match: got %d, want 0", got)
	}
	bump := func(n string) string {
		return `enum List { Cons(i32, List), Nil }
function step(l: List): List { match (l) { Cons(h, t) => { return Cons(h + 1, t); }, Nil => { return Nil; } } }
function sum(l: List): i32 { match (l) { Cons(h, t) => { return h + sum(t); }, Nil => { return 0; } } }
function build(n: i32): List { if (n == 0) { return Nil; } return Cons(n, build(n - 1)); }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    while (i < ` + n + `) {
        let l2: List = step(build(8));
        let unused: i32 = sum(l2);
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
	}
	small := heapWorkingSet(t, runWasmOutput, bump("2000"))
	large := heapWorkingSet(t, runWasmOutput, bump("20000"))
	if small != large {
		t.Errorf("consuming step should be bounded (boxes recycled): N=2000 -> %d, N=20000 -> %d", small, large)
	}
}
