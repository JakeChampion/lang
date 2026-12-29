package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each comparison of two values of an enum with no payload, and the enums
// next to it that a word does not compare: one with an `eq` of its own, one
// with a payload and one with a finalizer.
const enumWordEqualityProg = `import "core/cmp";
import "core/mem";
@derive(cmp.Eq)
enum Shade { Red, Green, Blue, Black }
@derive(cmp.Eq)
enum One { Only }
enum Own { Left, Right }
impl cmp.Eq for Own { function (self: Self) eq(other: Self): boolean { return true; } }
@derive(cmp.Eq)
enum Sum { Num(i32), Zero }
@derive(cmp.Eq)
struct Pair { shade: Shade, n: i32 }
@derive(cmp.Eq)
enum Held { HeldA, HeldB }
impl mem.Drop for Held { function (self: Self) drop(): void { } }

function pick(i: i32): Shade { return [Red, Green, Blue, Black][i % 4]; }
function same[T: cmp.Eq](a: T, b: T): boolean { return a == b; }
function holds(xs: Shade[], x: Shade): boolean {
    for v in xs { if (v == x) { return true; } }
    return false;
}
function main(): i32 {
    for i in 0..4 {
        for j in 0..4 {
            let (a, b) = (pick(i), pick(j));
            let want = i == j;
            if ((a == b) != want || (a != b) == want || a.eq(b) != want || same(a, b) != want) { return 1; }
            if ((Pair { shade: a, n: 1 } == Pair { shade: b, n: 1 }) != want) { return 2; }
            if (([a, Red] == [b, Red]) != want) { return 3; }
        }
        let c = Blue;
        let blue = i == 2;
        if ((pick(i) == Blue) != blue || (Blue == pick(i)) != blue || (pick(i) != Blue) == blue || (pick(i) != c) == blue) { return 4; }
    }
    if (!holds([Red, Blue], Blue) || holds([Red, Blue], Black)) { return 5; }
    if (Only != Only) { return 6; }
    if (Left != Right) { return 7; }
    if (Num(3) != Num(3) || Num(3) == Num(4) || Num(3) == Zero || Zero != Zero) { return 8; }
    let (h, k) = (HeldA, HeldB);
    if (h == k || h != h) { return 9; }
    return 0;
}
`

func TestSelfHostEnumWordEquality(t *testing.T) {
	selfHostRunOnEveryTarget(t, enumWordEqualityProg)
}

// A comparison of two values of an enum with no payload is one compare. It
// is not a jump on the variant.
func TestSelfHostEnumWordEqualityIsOneCompare(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "shade.fern")
	prog := `import "core/cmp";
@derive(cmp.Eq)
enum Shade { Red, Green, Blue, Black, White, Pink }
@noinline
function equal(a: Shade, b: Shade): boolean { return a == b; }
@noinline
function is_blue(a: Shade, n: i32): i32 { if (a == Blue) { return 77; } return n; }
function main(): i32 {
    let all = [Red, Green, Blue, Black, White, Pink];
    let n = 0;
    for a in all { for b in all { if (equal(a, b)) { n += is_blue(a, 1); } } }
    return n;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "shade.s")
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"equal", "is_blue"} {
		_, body, found := strings.Cut(string(asm), "__fn_"+name+":\n")
		if !found {
			t.Fatalf("no function %s in the listing", name)
		}
		body, _, _ = strings.Cut(body, ".cfi_endproc")
		if n := strings.Count(body, "cmp"); n != 1 || strings.Contains(body, "jmp") {
			t.Errorf("%s has %d compares, want one compare and no jump:\n%s", name, n, body)
		}
	}
}
