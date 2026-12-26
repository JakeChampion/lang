package e2ecompiler

import "testing"

// A generic call that only integer literals bind is an integer literal in a
// tuple or a struct literal element of an array. A typed element beside it
// gives the type (#21119).
func TestSelfHostCheckOpenCallInCompositeElementAgreesWithGo(t *testing.T) {
	before := "struct P[T] {\n  a: T,\n  b: T,\n}\n" +
		"struct Q[T] {\n  a: T,\n  b: u8,\n}\n" +
		"function id[T](x: T): T {\n  return x;\n}\n" +
		"function main(): i32 {\n  let u: u8 = 7;\n  let f: f32 = 1.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [(id(5), 1), (u, u)]; let g: boolean = a;",
		"let a = [(id(5), u), (u, u)]; let g: boolean = a;",
		"let a = [(u, u), (id(5), id(6))]; let g: boolean = a;",
		"let a = [(id(5), 1), (id(6), 2), (u, u)]; let g: boolean = a;",
		"let a = [((id(5), 1), 2), ((u, u), u)]; let g: boolean = a;",
		"let a = [(id(5), \"x\"), (u, \"y\")]; let g: boolean = a;",
		"let a = [(id(5), 1), (f, f)]; let g: boolean = a;",
		"let a: (u16, u16)[] = [(id(5), 1), (u, u)];",
		"let a = [Q { a: id(5), b: 1 }, Q { a: u, b: u }]; let g: boolean = a;",
		"let a = [Q { a: u, b: 1 }, Q { a: id(5), b: u }]; let g: boolean = a;",
		"let a = [Q { a: (id(5), 1), b: 1 }, Q { a: (u, u), b: u }]; let g: boolean = a;",
		"let a = [P { a: id(5), b: id(6) }, P { a: f, b: f }]; let g: boolean = a;",
		// The call is the payload of a variant.
		"let a = [Some(id(5)), Some(u)]; let g: boolean = a;",
		"let a = [Some(u), Some(id(5))]; let g: boolean = a;",
		"let a = [None, Some(id(5)), Some(u)]; let g: boolean = a;",
		"let a = [Some(id(300)), Some(u)];",
		// The literal does not fit the typed element.
		"let a = [(id(300), 1), (u, u)]; let g: boolean = a;",
		// A typed argument or a float literal gives the call its own type.
		"let a = [(id(u), 1), (5, u)]; let g: boolean = a;",
		"let a = [(id(2.5), 1), (f, u)]; let g: boolean = a;",
		// Two literals only keep the default.
		"let a = [(id(5), 1), (u, 2)]; let g: boolean = a;",
	})
}

func TestSelfHostOpenCallInCompositeElementRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `function id[T](x: T): T {
  return x;
}
struct Q[T] {
  a: T,
  b: u8,
}
function main(): i32 {
  let u: u8 = 7;
  let a = [(id(5), 1), (u, u)];
  let b = [(id(200), u), (u, u)];
  let c: u8 = a[0].0 + b[0].0;
  let q = [Q { a: id(50), b: 1 }, Q { a: u, b: u }];
  let d: u8 = q[0].a;
  if (c != 205 || a[1].1 != 7 || d != 50) {
    return 1;
  }
  return 0;
}
`)
}
