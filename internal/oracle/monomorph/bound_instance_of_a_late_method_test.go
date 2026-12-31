package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestAMethodOfAGenericStructGetsTheInstancesOfItsNestedArrays(t *testing.T) {
	const source = `trait Dbg { function (self: Self) dbg(): string; }
impl Dbg for i32 {
    function (self: i32) dbg(): string { return "n"; }
}
impl[T: Dbg] Dbg for T[] {
    function (self: T[]) dbg(): string {
        let out = "[";
        for i in 0..self.len() { out += self[i].dbg(); }
        return out + "]";
    }
}
struct Grid[T] { rows: T[][] }
impl[T: Dbg] Dbg for Grid[T] {
    function (self: Grid[T]) dbg(): string { return self.rows.dbg(); }
}
function show[T: Dbg](v: T): string { return v.dbg(); }
function main(): i32 {
    print(show(Grid { rows: [[1]] }));
    return 0;
}`
	prog, err := parser.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	if err := monomorph.Run(prog, info); err != nil {
		t.Fatalf("the instance for the inner array is missing: %v", err)
	}
}
