package e2ecompiler

import "testing"

// A struct literal in a join that reads an integer literal local where a
// sibling gives a float is at fault at that field (#20849).
func TestSelfHostCheckStructArmLocalBesideFloatAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nstruct Two[T] {\n  a: T,\n  b: T,\n}\nfunction one(): i32 { return 1; }\nfunction main(): i32 {\n  let c = true;\n  let x = 1;\n  let y: i32 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = if (c) { Box { v: x } } else { Box { v: 2.5 } };",
		"let a = if (c) { Box { v: 2.5 } } else { Box { v: x } };",
		"let a = if (c) { Box { v: x + 1 } } else { Box { v: 2.5 } };",
		"let a = if (c) { Box { v: -x } } else { Box { v: 2.5 } };",
		"let a = if (c) { Box { v: x } } else { Box { v: 2.5 as f32 } };",
		"let a = if (c) { Box { v: x } } else { Box { v: 2.5 } }; let m: u8 = x;",
		"let a = if (c) { Box { v: 2.5 } } else if (y > 0) { Box { v: x } } else { Box { v: 3 } };",
		"let a = if (c) { Box { v: x } } else if (y > 0) { Box { v: x } } else { Box { v: 2.5 } };",
		"let a = if (c) { Two { a: x, b: 1 } } else { Two { a: 2.5, b: 1 } };",
		"let a = if (c) { Two { a: x, b: x } } else { Two { a: 2.5, b: 1 } };",
		"let a = if (c) { Box { v: Box { v: x } } } else { Box { v: Box { v: 2.5 } } };",
		"let a = if (c) { Box { v: [x] } } else { Box { v: [2.5] } };",
		"let a = if (c) { Box { v: (x, 1) } } else { Box { v: (2.5, 1) } };",
		"let a = if (c) { Box { v: Some(x) } } else { Box { v: Some(2.5) } };",
		"let a = if (c) { Some(Box { v: x }) } else { Some(Box { v: 2.5 }) };",
		"let a = if (c) { [Box { v: x }] } else { [Box { v: 2.5 }] };",
		"let a = if (c) { (Box { v: x }, 1) } else { (Box { v: 2.5 }, 2) };",
		"let a = match (1) { 1 => Box { v: x }, _ => Box { v: 2.5 } };",
		"let a = match (y) { 1 => Box { v: x }, _ => Box { v: 2.5 } };",
		"let a = match (one() + 1) { 1 => Box { v: 2.5 }, 2 => Box { v: x }, _ => Box { v: 3 } };",
		"let a = [Box { v: x }, Box { v: 2.5 }];",
		"let a = [Box { v: 2.5 }, Box { v: x }];",
		"let a = [Box { v: x }, Box { v: 2.5 }, Box { v: x }];",
		"let a = [Box { v: 1 }, Box { v: x }, Box { v: 2.5 }];",
		"let a = [Box { v: x }, Box { v: 2.5 }]; let m: u8 = x;",
		"let a = [[Box { v: x }], [Box { v: 2.5 }]];",
		"let a = [Some(Box { v: x }), None, Some(Box { v: 2.5 })];",
		"let a = [(Box { v: x }, 1), (Box { v: 2.5 }, 2)];",
		// A typed local, a call and a local of another struct stay a difference of the arms.
		"let a = if (c) { Box { v: y } } else { Box { v: 2.5 } };",
		"let a = if (c) { Box { v: one() } } else { Box { v: 2.5 } };",
		"let a = if (c) { Two { a: x, b: y } } else { Two { a: 2.5, b: 1 } };",
		"let b = Box { v: x }; let a = if (c) { b } else { Box { v: 2.5 } };",
		"let a = [Box { v: 2.5 }, Box { v: y }];",
		"let a = [Box { v: y }, Box { v: x }, Box { v: 2.5 }];",
		// With no float, the local and the literals share an integer type.
		"let a = if (c) { Box { v: x } } else { Box { v: 2 } }; let b: Box[u8] = a;",
		"let a = [Box { v: x }, Box { v: 2 }]; let b: Box[u8][] = a;",
		"let a: Box[f64] = if (c) { Box { v: x } } else { Box { v: 2.5 } };",
	})
}

// Two struct arms whose type arguments hold an open part, such as the error
// type of `Ok(1)`, join only when their other parts agree (#20921).
func TestSelfHostCheckStructArmOpenPartAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nfunction main(): i32 {\n  let c = true;\n  let x = 1;\n  let y: i32 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = if (c) { Box { v: Ok(y) } } else { Box { v: Ok(\"s\") } };",
		"let a = if (c) { Box { v: Ok(y) } } else { Box { v: Ok(2.5) } };",
		"let a = if (c) { Box { v: Err(y) } } else { Box { v: Err(2.5) } };",
		"let a = if (c) { Box { v: (Ok(y), 1) } } else { Box { v: (Ok(\"s\"), 1) } };",
		"let p = Box { v: Ok(y) }; let q = Box { v: Ok(\"s\") }; let a = if (c) { p } else { q };",
		"let a = match (y) { 1 => Box { v: Ok(y) }, 2 => Box { v: Err(\"e\") }, _ => Box { v: Ok(\"s\") } };",
		"let a = if (c) { Box { v: Ok(x) } } else { Box { v: Ok(2.5) } };",
		// The open part of one arm takes the part of the other.
		"let a = if (c) { Box { v: Ok(y) } } else { Box { v: Err(\"s\") } };",
		"let a = if (c) { Box { v: Ok(y) } } else { Box { v: Ok(3) } };",
		"let a = if (c) { Box { v: Ok(1) } } else { Box { v: Ok(2.5) } };",
		"let a = if (c) { Box { v: None } } else { Box { v: Some(3) } };",
		"let a = if (c) { Box { v: [Ok(y)] } } else { Box { v: [Err(\"s\")] } };",
		"let a: Box[Result[i32, string]] = if (c) { Box { v: Ok(y) } } else { Box { v: Err(\"s\") } };",
	})
}
