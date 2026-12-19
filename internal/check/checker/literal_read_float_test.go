package checker

import "testing"

// A read of a composite literal part at an integer destination does not take
// a float literal part. A struct literal joins the integer and float literals
// that bind one type parameter to f64, in each order of the fields.
func TestLiteralReadKeepsAFloatPartAFloat(t *testing.T) {
	const decls = "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"array element", "let a: u8 = [5, 3.5][1];", "E003"},
		{"tuple part", "let b: u8 = (1, 2.5).1;", "E003"},
		{"tuple element of an array", "let c: (u8, u8) = [(1, 2.5)][0];", "E003"},
		{"integer element beside a float", "let d: i32 = [5, 3.5][0];", "E003"},
		{"struct field", "let e: u8 = Box { v: 2.5 }.v;", "E003"},
		{"struct field of an array element", "let f: u8 = [Box { v: 2.5 }][0].v;", "E003"},
		{"integer field beside a float field", "let g: u8 = Two { a: 1, b: 2.5 }.a;", "E003"},
		{"integer field first", "let t = Two { a: 1, b: 2.5 }; let x: f64 = t.a;", ""},
		{"float field first", "let t = Two { a: 2.5, b: 1 }; let x: f64 = t.b;", ""},
		{"integer field read at an integer", "let t = Two { a: 2.5, b: 1 }; let k: u8 = t.b;", "E003"},
		{"integer fields", "let k: u8 = Two { a: 9, b: 4 }.a;", ""},
		{"float read", "let k: f64 = Two { a: 1, b: 2.5 }.a;", ""},
		{"typed integer beside a float", "let u: u8 = 3; let t = Two { a: 2.5, b: u };", "E043"},
		{"integer literal beside a string", "let t = Two { a: 1, b: \"x\" };", "E043"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := decls + "function main(): i32 { " + test.body + " return 0; }\n"
			err := checkTwice(t, src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A typed field gives its type argument to a read of an integer literal local,
// in each order of the fields. Beside a float, the local keeps its integer
// type, and the float gives the type argument.
func TestStructLiteralSettlesAnIntegerLiteralLocal(t *testing.T) {
	const decls = "struct Two[T] { a: T, b: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"typed field first", "let x = 1; let z: u8 = 2; let t = Two { a: z, b: x }; let q: u8 = t.b;", ""},
		{"local first", "let x = 1; let z: u8 = 2; let t = Two { a: x, b: z }; let q: u8 = t.a;", ""},
		{"read of the literal", "let x = 1; let z: u8 = 2; let b: u8 = Two { a: z, b: x }.b;", ""},
		{"wide local", "let x = 300; let z: u8 = 2; let t = Two { a: z, b: x };", "E047"},
		{"float literal", "let x = 1; let t = Two { a: x, b: 2.5 };", "E043"},
		{"float local", "let x = 1; let y = 2.5; let t = Two { a: x, b: y };", "E043"},
		{"typed float", "let x = 1; let z: f32 = 1.5; let t = Two { a: x, b: z };", "E043"},
		{"integer literal", "let x = 1; let t = Two { a: x, b: 2 }; let q: u16 = t.a;", ""},
		{"sum beside a float", "let x = 1; let t = Two { a: x + 1, b: 2.5 };", "E043"},
		{"product beside a float", "let x = 1; let t = Two { a: x * 2, b: 2.5 };", "E043"},
		{"sum beside a float of a later width", "let x = 1; let t = Two { a: x + 1, b: 2.5 }; let f: f32 = t.b;", "E043"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := decls + "function main(): i32 { " + test.body + " return 0; }\n"
			err := checkTwice(t, src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A read of a composite literal part at an integer place settles the integer
// literal locals that the read can yield, as `let n: u8 = k;` does. A field
// that shares the type parameter of the read field settles too.
func TestLiteralReadSettlesAnIntegerLiteralLocal(t *testing.T) {
	const decls = "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"array element", "let k = 3; let n: u8 = [9, k][1];", ""},
		{"tuple part", "let k = 3; let n: u8 = (9, k).1;", ""},
		{"struct field", "let k = 3; let n: u8 = Box { v: k }.v;", ""},
		{"field beside a literal", "let k = 3; let n: u8 = Two { a: 9, b: k }.b;", ""},
		{"field of an array element", "let k = 3; let n: u8 = [Box { v: k }][0].v;", ""},
		{"nested array", "let k = 3; let n: u8 = [[k, 1], [2, 3]][0][0];", ""},
		{"index local", "let k = 3; let i = 1; let n: u8 = [9, k][i];", ""},
		{"operand", "let k = 3; let n: u8 = [9, k][1] + 1;", ""},
		{"wide local", "let k = 300; let n: u8 = [9, k][1];", "E047"},
		{"earlier wider use", "let k = 3; let m: i64 = k; let n: u8 = [9, k][1];", "E003"},
		{"later wider use", "let k = 3; let n: u8 = [9, k][1]; let m: i64 = k;", ""},
		{"typed sibling", "let k = 3; let z: u8 = 2; let n: u16 = Two { a: z, b: k }.b;", ""},
		{"open sibling", "let k = 3; let y = 2; let n: u8 = Two { a: y, b: k }.b; let m: i64 = y;", ""},
		{"float place", "let k = 3; let n: f64 = [9, k][1];", "E003"},
		{"float local", "let k = 2.5; let n: u8 = [9, k][1];", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := decls + "function main(): i32 { " + test.body + " return 0; }\n"
			err := checkTwice(t, src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
