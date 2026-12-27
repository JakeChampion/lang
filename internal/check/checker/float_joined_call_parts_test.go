package checker

import "testing"

// A float literal makes an integer literal part of another argument a float,
// where the call has no destination and is not the value of a `let`. A part
// that is no literal keeps its type.
func TestFloatJoinsLiteralPartsOfACallWithNoDestination(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function id[T](v: T): T { return v; }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function gr[T](b: Box[T], c: T): T { return b.v; }\n" +
		"function pr[T](x: T, y: T): T { return x; }\n"
	for _, test := range []struct {
		name, body, want string
	}{
		{"arithmetic in a part", "print(pr(mk(id(2) + 1), mk(2.5)).v);", ""},
		{"arithmetic in a field", "print(pr(Box { v: id(2) + 1 }, Box { v: 2.5 }).v);", ""},
		{"later width of a local", "let q = pr(mk(id(2) + 1), mk(2.5)); let z: Box[f32] = q;", ""},
		{"later width of a field", "let q = pr(Box { v: id(2) }, Box { v: 2.5 }); let z: Box[f32] = q;", ""},
		{"destination of a field", "let z: f32 = pr(mk(2), mk(2.5)).v;", ""},
		{"destination of a sum", "let q = pr(id(2) + 1, 2.5); let z: f32 = q;", ""},
		{"argument with an error", "let q = pr(id(2) + 1.0, id(2)); print(q / 4.0);",
			`E009 operator "+" requires float, got i32`},
		{"refused argument of a local", "let b = id(mk(2)); let f = gr(b, 2.5);",
			`E038 argument 2 to "gr": expected i32, got f64`},
		{"boolean part", "print(pr(mk(true), mk(2.5)).v);",
			`E038 argument 2 to "pr": expected Box[boolean], got Box[f64]`},
		{"integer local part", "let n = 2; print(pr(mk(n), mk(2.5)).v);",
			`E038 argument 2 to "pr": expected Box[i32], got Box[f64]`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errLines(err); got != test.want {
				t.Fatalf("want\n%s\ngot\n%s", test.want, got)
			}
		})
	}
}
