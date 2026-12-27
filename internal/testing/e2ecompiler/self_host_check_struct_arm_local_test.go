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
		"let a = [None, Some(Box { v: x }), Some(Box { v: 2.5 })];",
		"let a = [Some((Box { v: x }, 1)), Some((Box { v: 2.5 }, 1))];",
		"let a = [Some([Box { v: x }]), Some([Box { v: 2.5 }])];",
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

// The elements of an array literal, and the parts of a tuple or an array in a
// join, compare the known parts of a type argument that holds an open part
// (#20921).
func TestSelfHostCheckOpenPartInArrayAndTupleAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nfunction main(): i32 {\n  let c = true;\n  let x = 1;\n  let y: i32 = 1;\n  let z: i32 = 2;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [Box { v: Ok(y) }, Box { v: Ok(\"s\") }];",
		"let a = [Box { v: Ok(y) }, Box { v: Err(\"s\") }, Box { v: Ok(\"t\") }];",
		"let a = [Box { v: Ok(y) }, Box { v: Err(\"s\") }, Box { v: Err(1) }];",
		"let a = [Box { v: Ok(y) }, Box { v: Ok(z) }, Box { v: Ok(\"s\") }];",
		"let a = [Box { v: Ok(x) }, Box { v: Ok(2.5) }];",
		"let a = [Box { v: Ok(1) }, Box { v: Ok(\"s\") }];",
		"let a = [Box { v: Ok(y) }, Box { v: Ok(2.5) }];",
		"let a = [Box { v: Ok(y) }, Box { v: Ok(\"s\") }];",
		"let a = [Box { v: Ok(\"s\") }, Box { v: Ok(y) }];",
		"let a = [Box { v: Ok(1 as u8) }, Box { v: Ok(y) }];",
		"let a = [[Box { v: Ok(y) }], [Box { v: Ok(\"s\") }]];",
		"let a = [(Box { v: Ok(y) }, 1), (Box { v: Ok(\"s\") }, 2)];",
		"let a = [Some(Box { v: Ok(y) }), Some(Box { v: Ok(\"s\") })];",
		"let a = if (c) { [Box { v: Ok(y) }] } else { [Box { v: Ok(\"s\") }] };",
		"let a = if (c) { (Box { v: Ok(y) }, 1) } else { (Box { v: Ok(\"s\") }, 2) };",
		"let a = if (c) { Some(Box { v: Ok(y) }) } else { Some(Box { v: Ok(\"s\") }) };",
		"let a = if (c) { [Ok(y)] } else { [Ok(\"s\")] };",
		"let a = if (c) { (Ok(y), 1) } else { (Ok(\"s\"), 2) };",
		// The elements join.
		"let a = [Box { v: Ok(y) }, Box { v: Ok(z) }];",
		"let a = [Box { v: Ok(y) }, Box { v: Err(z) }];",
		"let a = [Box { v: Ok(1) }, Box { v: Ok(2.5) }];",
		"let a = [Box { v: Ok(2.5) }, Box { v: Ok(1) }];",
		"let a = [Box { v: Ok(y) }, Box { v: Ok(1) }];",
		"let a = [Box { v: Ok(1) }, Box { v: Err(\"s\") }, Box { v: Ok(2.5) }];",
		"let a = [[Box { v: Ok(y) }], [Box { v: Ok(z) }]];",
		"let a = (Box { v: Ok(y) }, Box { v: Ok(\"s\") });",
		"let a = if (c) { [Box { v: Ok(y) }] } else { [Box { v: Err(\"s\") }] };",
		"let a = if (c) { [None] } else { [Some(y)] };",
		"let a: Box[Result[i32, string]][] = [Box { v: Ok(y) }, Box { v: Ok(\"s\") }];",
		"let a: Box[Result[i32, string]][] = [Box { v: Ok(y) }, Box { v: Err(\"s\") }];",
	})
}

// An array of an integer literal local in a field of an array element is at
// fault one time, at that field. The array literal then has the type of the
// element with the float (#20921).
func TestSelfHostCheckArrayOfLocalInElementFieldAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nfunction main(): i32 {\n  let x = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [Box { v: [x] }, Box { v: [2.5] }];",
		"let a = [Box { v: [2.5] }, Box { v: [x] }];",
		"let a = [Box { v: [x] }, Box { v: [2.5] }, Box { v: [x] }];",
		"let a = [Box { v: [[x]] }, Box { v: [[2.5]] }];",
		"let a = [[Box { v: [x] }], [Box { v: [2.5] }]];",
		"let a = [(Box { v: [x] }, 1), (Box { v: [2.5] }, 2)];",
		"let a = [Box { v: [x] }, Box { v: [2.5] }]; let b: Box[f64[]][] = a;",
		"let a = [Box { v: x }, Box { v: 2.5 }]; let b: Box[f64][] = a;",
		"let a = [Box { v: (x, 1) }, Box { v: (2.5, 1) }]; let b: Box[(f64, i32)][] = a;",
		"let a = [Box { v: [[x]] }, Box { v: [[2.5]] }]; let b: Box[f64[][]][] = a;",
		// With no float, the local and the literals share an integer type.
		"let a = [Box { v: [x] }, Box { v: [2] }]; let b: Box[u8[]][] = a;",
		"let b = Box { v: [x] }; let m: u8 = x;",
	})
}
