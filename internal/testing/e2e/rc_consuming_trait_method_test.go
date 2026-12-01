package e2e

import (
	"testing"
)

const consumingTraitMethodSrc = `enum List { Cons(i32, List), Nil }
trait Mapper { function (own self: Self) inc(): List; }
impl Mapper for List {
    function (own self: Self) inc(): List {
        match (self) {
            Cons(h, t) => { return Cons(h + 1, t.inc()); },
            Nil => { return Nil; },
        }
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
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 200) { total = total + sum(build(5).inc()); i = i + 1; }
    if (total != 4000) { return 999; }
    return __rc_underflow_count();
}`

func TestX86_64ConsumingTraitMethod(t *testing.T) {
	if _, code := compileAndRunX86_64FreeOn(t, consumingTraitMethodSrc); code != 0 {
		t.Errorf("consuming trait method: got %d, want 0", code)
	}
}

func TestArm64ConsumingTraitMethod(t *testing.T) {
	if _, code := compileAndRunArm64FreeOn(t, consumingTraitMethodSrc); code != 0 {
		t.Errorf("consuming trait method: got %d, want 0", code)
	}
}

func TestWASMConsumingTraitMethod(t *testing.T) {
	if got := runWasm(t, consumingTraitMethodSrc); got != 0 {
		t.Errorf("consuming trait method: got %d, want 0", got)
	}
}
