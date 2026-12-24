package e2ecompiler

import "testing"

// An array literal whose elements do not join keeps the shape of its first
// element, so a later use of it has its diagnostic (#20861).
func TestSelfHostCheckUnjoinedArrayUseAgreesWithGo(t *testing.T) {
	before := "function main(): i32 {\n  let owned = [1];\n  let borrowed: [i32] = owned[:];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let rows = [([], 0), (borrowed, 1)]; let x: boolean = rows;",
		"let rows = [([], 0), (borrowed, 1)]; let x: ([i32], i32)[] = rows;",
		"let rows = [([], 0), (borrowed, 1)]; let y = rows; let x: boolean = y;",
		"let rows = [([], 0), (borrowed, 1)]; let x: boolean = [rows];",
		"let rows = [([], 0), (borrowed, 1)]; let x: i32 = rows[0].1;",
		"let rows = [([], 0), (borrowed, 1)]; print(rows);",
		"let rows = [([], 0), (borrowed, 1)]; let r = rows.push(([], 2));",
		"let rows = [[[]], [borrowed]]; let x: boolean = rows;",
		"let x: boolean = [([], 0), (borrowed, 1)];",
		// A use that has no fault of its own adds no diagnostic (#20926).
		"let rows = [([], 0), (borrowed, 1)]; let n = rows.len();",
		"let rows = [([], 0), (borrowed, 1)]; for r in rows { print(r.1); }",
		"let rows = [([], 0), (borrowed, 1)]; let n = rows[0].0.len();",
		"let rows = [([], 0), (borrowed, 1)]; let r = rows.append(([], 2));",
		"let rows = [[], borrowed]; let n = rows.len();",
		"let rows = [([], 0), (borrowed, 1)]; let n = rows.nope();",
		// An empty array that has no type is a different fault.
		"let a = [([], 0)]; let n = a.len();",
		"let a = [[]]; let n = a.len();",
		"let a = []; let n = a.len();",
	})
}
