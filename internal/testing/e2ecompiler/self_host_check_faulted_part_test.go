package e2ecompiler

import "testing"

// A value that has no type because of an error does not settle the join or
// the composite that holds it. A later use of that value adds no diagnostic
// (#20840, #20841).
func TestSelfHostCheckFaultedPartAgreesWithGo(t *testing.T) {
	before := "function f(x: Undef, c: boolean, o: Option[i32], y: i32): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n", []string{
		// A value of a type with an E064.
		"let p = [x, 1]; let q: string = p;",
		"let p = (x, 1); let q: string = p;",
		"let p = Some(x); let q: string = p;",
		"let q: string = x;",
		"let p = x.foo; let z = x.bar(); let q: string = z;",
		// An arm with an E001.
		"let m = match o { Some(v) => nope, None => 0 }; let n: string = m;",
		"let m = match o { Some(v) => 0, None => nope }; let n: string = m;",
		"let p = if (c) { nope } else { 1 }; let q: string = p;",
		"let p = if (c) { \"s\" } else { nope }; let q: i32 = p;",
		"let p = if (c) { nope } else { y }; let q: string = p;",
		"let p = if (c) { if (c) { nope } else { 2 } } else { 1 }; let q: string = p;",
		// A part with an E001.
		"let p = [nope, 1]; let q: string = p;",
		"let p = (1, nope); let q: string = p;",
		// Arms with no error still join.
		"let p = if (c) { 2 } else { 1 }; let q: string = p;",
	})
}
