package e2ecompiler

import "testing"

// A generic call that only integer literals bind is an element of an array
// literal, beside a typed element. The typed element settles the call, as it
// settles an integer literal (#20602).
func TestSelfHostCheckOpenCallElementAgreesWithGo(t *testing.T) {
	before := "function id[T](x: T): T { return x; }\n" +
		"function pr[T](x: T, y: T): T { return y; }\n" +
		"function first[T](xs: T[]): T { return xs[0]; }\n" +
		"function main(): i32 {\n  let u: u8 = 7;\n  let n: u64 = 7;\n  let r: f32 = 1.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [id(5), u]; let c: boolean = a;",
		"let a = [u, id(5)]; let c: boolean = a;",
		"let b = [id(3000000000), n]; let c: boolean = b;",
		"let a = [id(id(5)), u]; let c: boolean = a;",
		"let a = [id(-5), u];",
		"let a = [pr(1, 2), u, id(3)]; let c: boolean = a;",
		"let a = [first([1, 2]), u]; let c: boolean = a;",
		"let a: u8[] = [id(5), u];",
		// The call does not fit the typed element.
		"let a = [id(300), u];",
		"let a = [id(5), r];",
		"let a = [id(5), u, n];",
		// No typed element settles the call.
		"let a = [id(5), id(6)]; let c: boolean = a;",
		"let a = [id(5), 2.5]; let c: boolean = a;",
		"let a = [5, u]; let c: boolean = a;",
		"let a = [id(2.5), 1.5 as f32]; let c: boolean = a;",
		// A typed call keeps its type.
		"let a = [id(n), u];",
		// An array destination settles the call.
		"let a: u8[] = [id(4), u];",
		"let a: u8[] = [id(4), 9];",
		"let a: u8[] = [id(4)];",
		"let a: u8[] = [id(300)];",
		"let a: u8[] = [id(4), n];",
		"let a: u8[] = [id(n)];",
		"let a: f32[] = [id(4), 2.5];",
		"let a: u64[] = [id(4), u];",
	})
}
