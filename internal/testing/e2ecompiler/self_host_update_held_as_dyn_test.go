package e2ecompiler

import (
	"path/filepath"
	"testing"
)

// A record that an array of dyn values holds is not unique. An update of
// that record must make a new box and leave the element as it was.
var castDonorCases = []struct {
	name      string
	src       string
	maxAllocs int64
}{
	{"retained-before-the-update", `struct Row { id: i64, cells: i64[], open: boolean, kept: boolean }
trait Seen { function (self: Self) kept(): i32; }
impl Seen for Row { function (self: Self) kept(): i32 { if (self.kept) { return 1; } return 0; } }
@noinline
function seed(): i64 { return 5i64; }
function main(): i32 {
    let a: Row = Row { id: 6i64, cells: [seed(), 6i64], open: true, kept: true };
    let b: Row = a;
    let cells: i64[] = b.cells;
    let held: dyn Seen[] = [a, (Row { id: 9i64, cells: [1i64, 7i64], open: false, kept: true })];
    let next: dyn Seen = Row { ...b, kept: false };
    if (held[0].kept() != 1) { return 1; }
    if (next.kept() != 0) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 4},
	{"retained-where-the-record-dies", `struct Row { id: i64, cells: i64[], open: boolean, kept: boolean }
trait Seen { function (self: Self) kept(): i32; }
impl Seen for Row { function (self: Self) kept(): i32 { if (self.kept) { return 1; } return 0; } }
@noinline
function seed(): i64 { return 5i64; }
function main(): i32 {
    let a: Row = Row { id: 6i64, cells: [seed(), 6i64], open: true, kept: true };
    let b: Row = a;
    let cells: i64[] = b.cells;
    let held: dyn Seen[] = [a, (Row { id: 9i64, cells: [1i64, 7i64], open: false, kept: true })];
    let next: dyn Seen = Row { ...b, kept: false };
    if (held[0].kept() != 1) { return 1; }
    if (next.kept() != 0) { return 2; }
    if (cells.len() != 2) { return 3; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 4},
	{"retained-two-times", `struct Row { id: i64, cells: i64[], open: boolean, kept: boolean }
trait Seen { function (self: Self) kept(): i32; }
impl Seen for Row { function (self: Self) kept(): i32 { if (self.kept) { return 1; } return 0; } }
@noinline
function seed(): i64 { return 5i64; }
function main(): i32 {
    let a: Row = Row { id: 6i64, cells: [seed(), 6i64], open: true, kept: true };
    let b: Row = a;
    let cells: i64[] = b.cells;
    let held: dyn Seen[] = [a, (Row { id: 9i64, cells: [cells[0], 7i64], open: false, kept: true }), a];
    let next: dyn Seen = Row { ...b, kept: false };
    let sum: i64 = 0i64;
    for x in cells { sum = sum + x; }
    if (held[0].kept() != 1) { return 1; }
    if (held[2].kept() != 1) { return 4; }
    if (next.kept() != 0) { return 2; }
    if (sum != 11i64) { return 3; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 6},
}

func TestSelfHostUpdateOfRecordHeldAsDyn(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	fernBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	for _, tc := range castDonorCases {
		t.Run(tc.name, func(t *testing.T) {
			if want := interpExit(t, interpBin, tc.src); want != 0 {
				t.Fatalf("interpreter = %d, want 0: the case does not hold on the oracle", want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					exit, stderr := selfHostCLIRun(t, fernBin, stdlibRoot, tc.src, target)
					if exit != 0 {
						t.Fatalf("exit = %d, want 0 (interp oracle)\n%s", exit, stderr)
					}
					censusWithin(t, tc.name, stderr, tc.maxAllocs)
				})
			}
		})
	}
}
