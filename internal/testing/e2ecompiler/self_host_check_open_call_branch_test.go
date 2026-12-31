package e2ecompiler

import "testing"

// A branch value that is a generic call on a struct literal of literals takes
// the type of a typed branch value beside it, in each order (#20896).
func TestSelfHostCheckOpenCallBranchAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"struct W[T] {\n  b: Box[T],\n}\n" +
		"function idt[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let c = true;\n  let u: u8 = 1;\n  let f: f32 = 1.5;\n  let k = 2;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let w = if (c) { idt(Box { v: 2 }) } else { Box { v: u } };",
		"let w = if (c) { idt(Box { v: 2 }) } else { Box { v: u } }; let g: bool = w;",
		"let w = if (c) { Box { v: u } } else { idt(Box { v: 2 }) }; let g: bool = w;",
		"let w = if (c) { idt(Box { v: 2 }) } else { idt(Box { v: u }) }; let g: bool = w;",
		"let w = if (c) { idt(Box { v: 2 }) } else { Box { v: f } }; let g: bool = w;",
		"let w = if (c) { two(Box { v: 2 }, Box { v: 3 }) } else { Box { v: u } }; let g: bool = w;",
		"let w = if (c) { idt(Box { v: 2 }) } else if (k > 1) { idt(Box { v: 4 }) } else { Box { v: u } }; let g: bool = w;",
		"let w = match k { 1 => idt(Box { v: 2 }), 2 => Box { v: u }, _ => idt(Box { v: 3 }) }; let g: bool = w;",
		"let w = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: u } } }; let g: bool = w;",
		"let w: W[u8] = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: u } } };",
		// The literal does not fit the typed branch value.
		"let w = if (c) { idt(Box { v: 300 }) } else { Box { v: u } };",
		// The typed branch value does not fit a later use.
		"let w = if (c) { idt(Box { v: 2 }) } else { Box { v: u } }; let x: Box[u16] = w;",
		// Literals only stay open for a later use.
		"let w = if (c) { idt(Box { v: 2 }) } else { idt(Box { v: 3 }) }; let x: Box[u16] = w;",
		// Branches that do not agree get the E031 only.
		"let w = if (c) { idt(Box { v: u }) } else { Box { v: \"s\" } };",
		"let w = if (c) { idt(Box { v: 2 }) } else { Box { v: \"s\" } };",
		"let w = if (c) { idt(Box { v: 2.5 }) } else { Box { v: u } };",
		"let w = if (c) { idt(Box { v: u }) } else { Box { v: f } };",
		"let w = if (c) { Box { v: \"s\" } } else { idt(Box { v: 2 }) };",
		"let w = match k { 1 => idt(Box { v: u }), _ => Box { v: \"s\" } };",
	})
}

func TestSelfHostCheckReadBranchAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function idt[T](a: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let c = true;\n  let u: u8 = 1;\n  let k: i64 = 9;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let w = if (c) { [[2]][0] } else { [u] }; let g: bool = w;",
		"let w = if (c) { [u] } else { ([2], 1).0 }; let g: bool = w;",
		"let w = if (c) { [(2, 3)][0] } else { (u, 3) }; let g: bool = w;",
		"let w = if (c) { [Box { v: 2 }][0] } else { Box { v: u } }; let g: bool = w;",
		"let w: u8[] = if (c) { [[2]][0] } else { idt([1]) }; let g: bool = w;",
		// Each literal that the read can yield must fit the typed branch value.
		"let w = if (c) { [300] } else { [u] };",
		"let w = if (c) { [[300]][0] } else { [u] };",
		"let w = if (c) { [[1], [300]][0] } else { [u] };",
		"let w = if (c) { [(300, 3)][0] } else { (u, 3) };",
		"let w = if (c) { [Box { v: 300 }][0] } else { Box { v: u } };",
		"let w: Box[u8] = if (c) { [Box { v: 1 }, Box { v: 300 }][0] } else { idt(Box { v: 1 }) };",
		// A read of a typed value does not take the type of the other branch.
		"let w: i64[] = if (c) { [[2], [u]][0] } else { [k] };",
		"let w = if (c) { [[\"s\"]][0] } else { [u] };",
		// A branch in an argument or a payload.
		"let w: Option[u8] = idt(Some(if (c) { 300 } else { 7 }));",
		"let w: Option[u8] = idt(Some(if (c) { 8.5 } else { 7.5 }));",
		"let w: Option[u8] = idt(Some(if (c) { 8 } else { k }));",
		"let w: u8 = idt((if (c) { 3 } else { k }, 16).0);",
		// An open call in a payload.
		"let w: Option[u8[]] = Some([idt(300)]);",
		"let w: Option[u8[]] = Some([idt(2.5)]);",
		"let w: Option[u8[]] = Some([idt(k)]);",
		// A branch in a branch.
		"let w = if (c) { [[u]] } else { if (c) { [[6]] } else { [[3]] } }; let g: bool = w;",
		"let w = if (c) { [[u]] } else { if (c) { [[6]] } else { [[300]] } };",
		"let w = if (c) { [[u]] } else { if (c) { [[2.5]] } else { [[3.5]] } };",
		"let w: u8[][] = if (c) { idt([[4]]) } else { if (c) { [[6]] } else { [[k]] } };",
	})
}

func TestSelfHostOpenCallBranchRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, "struct Box[T] {\n  v: T,\n}\n"+
		"function idt[T](a: T): T {\n  return a;\n}\n"+
		"function pick(c: bool): i32 {\n"+
		"  let u: u8 = 7;\n"+
		"  let w = if (c) { idt(Box { v: 2 }) } else { Box { v: u } };\n"+
		"  return w.v as i32;\n}\n"+
		"function main(): i32 {\n"+
		"  if (pick(true) != 2 || pick(false) != 7) {\n    return 1;\n  }\n"+
		"  return 0;\n}\n")
}
