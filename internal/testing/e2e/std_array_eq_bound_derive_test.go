package e2e

import (
	"fmt"
	"testing"
)

const eqBoundPointPreamble = `import "std/array" as array;
import "core/cmp" as cmp;
@derive(%s)
struct Point { x: i32, y: i32 }
`

var eqBoundDeriveCases = []struct {
	name string
	hash bool
	body string
}{
	{
		name: "all_equal",
		body: `    let same: Point[] = [Point { x: 1, y: 2 }, Point { x: 1, y: 2 }];
    if (!same.all_equal()) { return 1; }
    if (!array.all_equal(same)) { return 2; }
    let mixed: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }];
    if (mixed.all_equal()) { return 3; }
    let one: Point[] = [Point { x: 1, y: 2 }];
    if (!one.all_equal()) { return 4; }
    let none: Point[] = [];
    if (!none.all_equal()) { return 5; }`,
	},
	{
		name: "dedup",
		body: `    let runs: Point[] = [Point { x: 1, y: 2 }, Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 1, y: 2 }];
    let d: Point[] = runs.dedup();
    if (d.len() != 3) { return 1; }
    if (!d[0].eq(Point { x: 1, y: 2 })) { return 2; }
    if (!d[1].eq(Point { x: 3, y: 4 })) { return 3; }
    if (!d[2].eq(Point { x: 1, y: 2 })) { return 4; }
    let none: Point[] = [];
    if (array.dedup(none).len() != 0) { return 5; }`,
	},
	{
		name: "distinct",
		hash: true,
		body: `    let runs: Point[] = [Point { x: 3, y: 4 }, Point { x: 1, y: 2 }, Point { x: 3, y: 4 }];
    let d: Point[] = cmp.distinct(runs);
    if (d.len() != 2) { return 1; }
    if (!d[0].eq(Point { x: 3, y: 4 })) { return 2; }
    if (!d[1].eq(Point { x: 1, y: 2 })) { return 3; }
    let m: Point[] = runs.distinct();
    if (m.len() != 2) { return 4; }
    if (!m[0].eq(Point { x: 3, y: 4 })) { return 5; }
    if (!m[1].eq(Point { x: 1, y: 2 })) { return 6; }
    let none: Point[] = [];
    if (none.distinct().len() != 0) { return 7; }`,
	},
	{
		name: "count",
		body: `    let runs: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 1, y: 2 }];
    if (array.count(runs, Point { x: 1, y: 2 }) != 2) { return 1; }
    if (array.count(runs, Point { x: 3, y: 4 }) != 1) { return 2; }
    if (array.count(runs, Point { x: 9, y: 9 }) != 0) { return 3; }`,
	},
	{
		name: "index_of_last",
		body: `    let runs: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 1, y: 2 }];
    match (runs.index_of_last(Point { x: 1, y: 2 })) {
        Some(i) => { if (i != 2) { return 1; } },
        None => { return 2; }
    }
    match (runs.index_of_last(Point { x: 9, y: 9 })) {
        Some(_) => { return 3; },
        None => {}
    }`,
	},
	{
		name: "starts_with",
		body: `    let xs: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 5, y: 6 }];
    if (!xs.starts_with([Point { x: 1, y: 2 }, Point { x: 3, y: 4 }])) { return 1; }
    if (xs.starts_with([Point { x: 3, y: 4 }])) { return 2; }
    let none: Point[] = [];
    if (!xs.starts_with(none)) { return 3; }
    if (xs.starts_with([Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 5, y: 6 }, Point { x: 7, y: 8 }])) { return 4; }`,
	},
	{
		name: "ends_with",
		body: `    let xs: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 5, y: 6 }];
    if (!xs.ends_with([Point { x: 3, y: 4 }, Point { x: 5, y: 6 }])) { return 1; }
    if (xs.ends_with([Point { x: 3, y: 4 }])) { return 2; }
    let none: Point[] = [];
    if (!xs.ends_with(none)) { return 3; }
    if (xs.ends_with([Point { x: 9, y: 9 }, Point { x: 5, y: 6 }])) { return 4; }`,
	},
	{
		name: "set algebra",
		hash: true,
		body: `    let a: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }];
    let b: Point[] = [Point { x: 3, y: 4 }, Point { x: 5, y: 6 }];
    if (array.union(a, b).len() != 3) { return 1; }
    let i: Point[] = array.intersection(a, b);
    if (i.len() != 1) { return 2; }
    if (!i[0].eq(Point { x: 3, y: 4 })) { return 3; }
    let d: Point[] = array.difference(a, b);
    if (d.len() != 1) { return 4; }
    if (!d[0].eq(Point { x: 1, y: 2 })) { return 5; }`,
	},
	{
		name: "equal and index_of",
		body: `    let a: Point[] = [Point { x: 1, y: 2 }, Point { x: 3, y: 4 }];
    if (!a.eq([Point { x: 1, y: 2 }, Point { x: 3, y: 4 }])) { return 1; }
    if (a.eq([Point { x: 1, y: 2 }])) { return 2; }
    match (a.index_of(Point { x: 3, y: 4 })) { Some(i) => { if (i != 1) { return 3; } }, None => { return 3; } }
    if (!a.contains(Point { x: 1, y: 2 })) { return 4; }`,
	},
}

func eqBoundDeriveSrc(hash bool, body string) string {
	derive := "cmp.Eq"
	if hash {
		derive = "cmp.Eq, cmp.Hash"
	}
	return fmt.Sprintf(eqBoundPointPreamble, derive) + "function main(): i32 {\n" + body + "\n    return 42;\n}\n"
}

func TestStdArrayEqBoundDeriveElement(t *testing.T) {
	for _, c := range eqBoundDeriveCases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			src := eqBoundDeriveSrc(c.hash, c.body)
			if got := runInterpByte(t, src); got != 42 {
				t.Errorf("interp: got exit %d, want 42", got)
			}
			t.Run("wasm", func(t *testing.T) {
				if got := compileAndRunWasmbinMain(t, src); got != 42 {
					t.Errorf("wasm: got exit %d, want 42", got)
				}
			})
			t.Run("x86-64 native", func(t *testing.T) {
				if _, got := compileAndRunX86_64(t, src); got != 42 {
					t.Errorf("x86-64 native: got exit %d, want 42", got)
				}
			})
		})
	}
}

const setDeriveEqProg = `import "std/pset";
import "core/cmp" as cmp;
@derive(cmp.Eq, cmp.Hash)
struct Point { x: i32, y: i32 }
function main(): i32 {
    let s: pset.PSet[Point] = pset.of([Point { x: 1, y: 2 }, Point { x: 3, y: 4 }, Point { x: 1, y: 2 }]);
    if (s.len() != 2) { return 1; }
    if (!s.contains(Point { x: 1, y: 2 })) { return 2; }
    if (s.contains(Point { x: 9, y: 9 })) { return 3; }
    let r: pset.PSet[Point] = s.remove(Point { x: 1, y: 2 });
    if (r.len() != 1) { return 4; }
    if (r.contains(Point { x: 1, y: 2 })) { return 5; }
    if (s.len() != 2) { return 6; }
    let other: pset.PSet[Point] = pset.of([Point { x: 3, y: 4 }, Point { x: 5, y: 6 }]);
    if (s.union(other).len() != 3) { return 7; }
    if (s.intersection(other).len() != 1) { return 8; }
    if (s.difference(other).len() != 1) { return 9; }
    if (s.is_disjoint(other)) { return 10; }
    if (!r.is_subset(s)) { return 11; }
    if (s == other) { return 12; }
    if (s.symmetric_difference(other).len() != 2) { return 13; }
    return 42;
}
`

func TestStdPSetEqHashDeriveElement(t *testing.T) {
	if got := runInterpByte(t, setDeriveEqProg); got != 42 {
		t.Errorf("interp: got exit %d, want 42", got)
	}
	t.Run("wasm", func(t *testing.T) {
		if got := compileAndRunWasmbinMain(t, setDeriveEqProg); got != 42 {
			t.Errorf("wasm: got exit %d, want 42", got)
		}
	})
	t.Run("x86-64 native", func(t *testing.T) {
		if _, got := compileAndRunX86_64(t, setDeriveEqProg); got != 42 {
			t.Errorf("x86-64 native: got exit %d, want 42", got)
		}
	})
}
