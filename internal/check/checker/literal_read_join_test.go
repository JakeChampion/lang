package checker

import "testing"

// A read of calls of integer literals, or of a call of a composite literal,
// takes the float type that its place or the field beside it gives.
func TestReadOfALiteralCallTakesAFloat(t *testing.T) {
	const decls = "struct Two[T] { a: T, b: T }\n" +
		"function id[T](a: T): T { return a; }\n"
	for _, test := range []struct {
		name, body, want string
	}{
		{"read with a call part", "let t = Two { a: [id(2), 3][0], b: 2.5 };", ""},
		{"tuple read with a call part", "let t = Two { a: (id(2), 3).0, b: 2.5 };", ""},
		{"element of a call before a float", "let t = Two { a: id([2, 3])[0], b: 2.5 };", ""},
		{"element of a call after a float", "let t = Two { a: 2.5, b: id([2, 3])[0] };", ""},
		{"later width", "let t = Two { a: id([2, 3])[0], b: 2.5 }; let f: f32 = t.a;", ""},
		{"later integer", "let t = Two { a: id([2, 3])[0], b: 2.5 }; let f: i32 = t.a;",
			`E003 variable "f": expected i32, got f64`},
		{"typed local in the call", "let x: i32 = 1; let t = Two { a: 2.5, b: id([x, 3])[0] };",
			`E043 field "b": expected f64, got i32`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errLines(err); got != test.want {
				t.Fatalf("want\n%s\ngot\n%s", test.want, got)
			}
		})
	}
}
