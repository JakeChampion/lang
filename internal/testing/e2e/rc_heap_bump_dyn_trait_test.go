package e2e

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"testing"
)

func dynTraitBumpGrowthSrc(n string) string {
	return `import "std/i32";
trait Shape {
    function (self: Self) area(): i32;
}
struct Boxed { tag: string }
@noinline function ids(s: string): string { return s; }
impl Shape for Boxed {
    function (self: Self) area(): i32 { return 1; }
}
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let d: dyn Shape = Boxed { tag: ids("a heap-allocated string behind dyn") };
        sum = sum + d.area();
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

func TestWASMDynTraitHeapBumpBounded(t *testing.T) {
	e2eharness.BoxedProbes(t)
	small := heapWorkingSet(t, runWasmOutput, dynTraitBumpGrowthSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, dynTraitBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("dyn-trait bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d (a leak would grow with N)", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
}

func TestWASMDynTraitNoUnderflow(t *testing.T) {
	src := `import "std/i32";
trait Shape {
    function (self: Self) area(): i32;
}
struct Boxed { tag: string }
@noinline function ids(s: string): string { return s; }
impl Shape for Boxed {
    function (self: Self) area(): i32 { return 1; }
}
function main(): i32 {
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < 200) {
        let d: dyn Shape = Boxed { tag: ids("another heap string for the dyn box") };
        sum = sum + d.area();
        i = i + 1;
    }
    return __rc_underflow_count();
}`
	if got := runWasm(t, src); got != 0 {
		t.Errorf("dyn-trait over-releases = %d, want 0", got)
	}
}

func TestWASMDynTraitMultiTraitDrop(t *testing.T) {
	e2eharness.BoxedProbes(t)
	src := func(n string) string {
		return `import "std/i32";
trait A { function (self: Self) a1(): i32; }
trait B { function (self: Self) b1(): i32; function (self: Self) b2(): i32; }
struct Both { tag: string }
@noinline function ids(s: string): string { return s; }
impl A for Both { function (self: Self) a1(): i32 { return 1; } }
impl B for Both {
    function (self: Self) b1(): i32 { return 2; }
    function (self: Self) b2(): i32 { return 3; }
}
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let d: dyn A + B = Both { tag: ids("string owned behind a multi-trait dyn") };
        sum = sum + d.a1() + d.b1() + d.b2();
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
	}
	small := heapWorkingSet(t, runWasmOutput, src("50"))
	large := heapWorkingSet(t, runWasmOutput, src("5000"))
	if small != large {
		t.Errorf("multi-trait dyn bump growth should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water, got 0")
	}
}

func TestWASMDynTraitBorrowedParamNoDrop(t *testing.T) {
	mk := func(tail string) string {
		return `import "std/i32";
trait Shape {
    function (self: Self) area(): i32;
}
struct Boxed { tag: string }
@noinline function ids(s: string): string { return s; }
impl Shape for Boxed {
    function (self: Self) area(): i32 { return 7; }
}
// s is dispatched-only → borrowed; the callee must not drop it.
function use_it(s: dyn Shape): i32 {
    return s.area();
}
function main(): i32 {
    ` + tail + `
}`
	}
	underflow := mk(`let i: i32 = 0;
    let sum: i32 = 0;
    while (i < 200) {
        let d: dyn Shape = Boxed { tag: ids("borrowed dyn param string value") };
        sum = sum + use_it(d);
        i = i + 1;
    }
    return __rc_underflow_count();`)
	if got := runWasm(t, underflow); got != 0 {
		t.Errorf("borrowed dyn param over-releases = %d, want 0", got)
	}
	bumped := func(n string) string {
		return mk(`let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let d: dyn Shape = Boxed { tag: ids("borrowed dyn param string value") };
        sum = sum + use_it(d);
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;`)
	}
	small := heapWorkingSet(t, runWasmOutput, bumped("50"))
	large := heapWorkingSet(t, runWasmOutput, bumped("5000"))
	if small != large {
		t.Errorf("borrowed-dyn-param bump growth should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
	}
}
