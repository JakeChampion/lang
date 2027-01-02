package e2e

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"testing"
)

func matchScrutineeExprBumpSrc(n string) string {
	return `enum E3 { A(i32), B(i32), C }
function mk(v: i32): E3 { return A(v); }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < ` + n + `) {
        let r: i32 = match (mk(i)) { A(x) => x, B(y) => y, C => 0 };
        acc = acc + r;
        i = i + 1;
    }
    if (acc < 0) { return -1; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

func matchScrutineeStmtBumpSrc(n string) string {
	return `enum E3 { A(i32), B(i32), C }
function mk(v: i32): E3 { return A(v); }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < ` + n + `) {
        match (mk(i)) {
            A(x) => { acc = acc + x; },
            B(y) => { acc = acc + y; },
            C => {},
        }
        i = i + 1;
    }
    if (acc < 0) { return -1; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

func matchScrutineeLiteralBumpSrc(n string) string {
	return `enum E3 { A(i32), B(i32), C }
function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < ` + n + `) {
        let r: i32 = match (A(i)) { A(x) => x, B(y) => y, C => 0 };
        match (B(i)) { A(x) => { acc = acc + x; }, B(y) => { acc = acc + y; }, C => {}, }
        acc = acc + r;
        i = i + 1;
    }
    if (acc != i * (i - 1)) { return -1; }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const matchScrutineeLiteralAliasedPayloadSafe = `enum S3 { P(string), Q(i32), R }
function main(): i32 {
    let keep: string = "abc" + "def";
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < 200) {
        let r: i32 = match (P(keep)) { P(s) => s.len(), Q(y) => y, R => 0 };
        acc = acc + r;
        i = i + 1;
    }
    if (acc != 1200) { return 99; }
    if (keep.len() != 6) { return 88; }
    return __rc_underflow_count();
}`

const matchScrutineeAliasedSafe = `enum E3 { A(i32), B(i32), C }
@noinline function pass(b: E3): E3 { return b; }
function main(): i32 {
    let b: E3 = A(7);
    let i: i32 = 0;
    let acc: i32 = 0;
    while (i < 200) {
        let r: i32 = match (pass(b)) { A(x) => x, B(y) => y, C => 0 };
        acc = acc + r;
        i = i + 1;
    }
    let final: i32 = match (b) { A(x) => x, B(y) => y, C => 0 };
    if (acc != 1400) { return 99; }
    if (final != 7) { return 88; }
    return __rc_underflow_count();
}`

func checkMatchScrutineeSafe(t *testing.T, run func(*testing.T, string) (string, int)) {
	t.Helper()
	if _, code := run(t, matchScrutineeAliasedSafe); code != 0 {
		t.Errorf("aliased-scrutinee safety: code=%d (99=value, 88=UAF/freed-early, >0=over-release)", code)
	}
	if _, code := run(t, matchScrutineeLiteralAliasedPayloadSafe); code != 0 {
		t.Errorf("literal aliased-payload safety: code=%d (99=value, 88=payload freed under caller, >0=over-release)", code)
	}
}

func TestX86_64MatchScrutineeReclaim(t *testing.T) {
	for _, mk := range []func(string) string{matchScrutineeExprBumpSrc, matchScrutineeStmtBumpSrc, matchScrutineeLiteralBumpSrc} {
		small := heapWorkingSet(t, compileAndRunX86_64FreeOn, mk("50"))
		large := heapWorkingSet(t, compileAndRunX86_64FreeOn, mk("5000"))
		if small != large {
			t.Errorf("match-scrutinee bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
		}
	}
	checkMatchScrutineeSafe(t, compileAndRunX86_64FreeOn)
}

func TestArm64MatchScrutineeReclaim(t *testing.T) {
	for _, mk := range []func(string) string{matchScrutineeExprBumpSrc, matchScrutineeStmtBumpSrc, matchScrutineeLiteralBumpSrc} {
		small := heapWorkingSet(t, compileAndRunArm64FreeOn, mk("50"))
		large := heapWorkingSet(t, compileAndRunArm64FreeOn, mk("5000"))
		if small != large {
			t.Errorf("match-scrutinee bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
		}
	}
	checkMatchScrutineeSafe(t, compileAndRunArm64FreeOn)
}

func TestWASMMatchScrutineeReclaim(t *testing.T) {
	// The calls return boxed variants with inlining off. With each pass on, a
	// match on a literal constructor reads its payload directly and needs no box.
	for _, tc := range []struct {
		name    string
		makeSrc func(string) string
		boxed   bool
	}{
		{"expression-call", matchScrutineeExprBumpSrc, true},
		{"statement-call", matchScrutineeStmtBumpSrc, true},
		{"literal", matchScrutineeLiteralBumpSrc, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.boxed {
				e2eharness.BoxedProbes(t)
			}
			small := heapWorkingSet(t, runWasmOutput, tc.makeSrc("50"))
			large := heapWorkingSet(t, runWasmOutput, tc.makeSrc("5000"))
			if tc.boxed && small <= 0 {
				t.Errorf("%s: heap growth = %d, want positive", tc.name, small)
			}
			if !tc.boxed && small != 0 {
				t.Errorf("%s: heap growth = %d, want zero", tc.name, small)
			}
			if small != large {
				t.Errorf("match-scrutinee bump should be bounded: N=50 -> %d, N=5000 -> %d", small, large)
			}
		})
	}
	t.Run("safety", func(t *testing.T) {
		e2eharness.BoxedProbes(t)
		checkMatchScrutineeSafe(t, func(t *testing.T, src string) (string, int) {
			return "", runWasm(t, src)
		})
	})
}
