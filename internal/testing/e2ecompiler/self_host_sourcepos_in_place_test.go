package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// sourceposDriver adds n positions to one table, as a pass does that copies a
// loop, and counts the appends that copy a shared array.
const sourceposDriver = `import "./sourcepos"; import "./util";

function start(): sourcepos.SourceInfo {
  let first = sourcepos.SourcePos { line: 7, col: "3", scope: 0 };
  sourcepos.SourceInfo { values: [first], terms: [first], entry: first, inlined: [] }
}

function report(what: string, n: i32, copies: i32, rows: sourcepos.SourcePos[]): () {
  print(what + " " + util.i32_to_string(n) + ": " + util.i32_to_string(copies) + " copies, line " + util.i32_to_string(rows[rows.len() - 1].line) + " in row " + util.i32_to_string(rows.len() - 1));
}

function main(): i32 {
  for n in [16, 64] {
    let values = start();
    let before = __arr_push_shared_count();
    for k in 1..n + 1 {
      values = sourcepos.copied_value(values, k - 1, k);
    }
    report("values", n, __arr_push_shared_count() - before, values.values);
    let terms = start();
    before = __arr_push_shared_count();
    for k in 1..n + 1 {
      terms = sourcepos.continued(terms, k - 1, k);
    }
    report("terms", n, __arr_push_shared_count() - before, terms.terms);
  }
  return 0;
}
`

// A pass that adds the position of each copied value or block to the table of
// a function does not copy the table for each one.
func TestSelfHostSourcePositionsGrowInPlace(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "sourcepos_grow.fern"), []byte(sourceposDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := buildSelfHostBin(t, gcc, dir, "sourcepos_grow.fern", "sourcepos-grow")
	got, err := runX86_64Bin(runner, driver).CombinedOutput()
	if err != nil {
		t.Fatalf("sourcepos driver: %v\n%s", err, got)
	}
	want := `values 16: 0 copies, line 7 in row 16
terms 16: 0 copies, line 7 in row 16
values 64: 0 copies, line 7 in row 64
terms 64: 0 copies, line 7 in row 64
`
	if string(got) != want {
		t.Fatalf("copies of the table of positions:\n%s\nwant:\n%s", got, want)
	}
}
