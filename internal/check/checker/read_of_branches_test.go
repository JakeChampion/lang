package checker

import (
	"strings"
	"testing"
)

const boxSrc = "struct Box[T] { v: T }\nfunction wrap[T](x: T): Box[T] { return Box { v: x }; }\n"

// A read of a value if or match gives its type to the generic calls in the branches.
func TestReadOfBranchesTakesTheTypeOfItsUse(t *testing.T) {
	for _, tc := range []struct{ stmt, want string }{
		{"let r: f32 = (if (c) { wrap(7.5) } else { wrap(1.5) }).v;", ""},
		{"let r: f32 = (if (c) { wrap(7.5) } else { Box { v: 1.5 } }).v;", ""},
		{"let r: i64 = (if (c) { wrap(6000000001) } else { wrap(1) }).v;", ""},
		{"let r: i64 = (match (c) { true => wrap(6000000001), false => wrap(1) }).v;", ""},
		{"let r: u8 = (if (c) { wrap(7) } else { wrap(300) }).v;", "literal 300 does not fit in u8"},
		{"let k = 2.5f64; let r: f32 = (if (c) { wrap(k) } else { wrap(1.5) }).v;", "expected f32, got f64"},
		{"let k = 2i32; let r: u8 = (if (c) { wrap(k) } else { wrap(1) }).v;", "expected u8, got i32"},
	} {
		msg := checkSrc(t, boxSrc+"function main(): i32 { let c = true; "+tc.stmt+" return 0; }\n")
		if tc.want == "" && msg != "" || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.stmt, msg, tc.want)
		}
	}
}

// A typed argument of a method decides the literals in a composite receiver.
func TestCompositeArgumentDecidesTheReceiver(t *testing.T) {
	src := boxSrc + "enum Opt[T] { Has(T), Not }\nfunction (o: Opt[T]) or_else(d: T): T { return match (o) { Has(x) => x, Not => d }; }\n"
	for _, tc := range []struct{ stmt, want string }{
		{"let r = Has([5000000000]).or_else([2i64]);", ""},
		{"let r = Has((5000000000, 1)).or_else((2i64, 1));", ""},
		{"let r = Has([5]).or_else([2u8]);", ""},
		{"let r = Has(wrap(5)).or_else(wrap(2i64));", ""},
		{"let r: u64[] = Has([5000000000]).or_else([1]);", ""},
		{"let r = Has([300]).or_else([2u8]);", "literal 300 does not fit in u8"},
		{"let r = Has([1i32]).or_else([2i64]);", "expected i32[], got i64[]"},
		{"let r = Has([1]).or_else([\"a\"]);", "expected i32[], got string[]"},
	} {
		msg := checkSrc(t, src+"function main(): i32 { "+tc.stmt+" return 0; }\n")
		if tc.want == "" && msg != "" || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.stmt, msg, tc.want)
		}
	}
}

// A receiver built from a literal local follows the type that a later use gives the local.
func TestBuiltReceiverFollowsItsLocals(t *testing.T) {
	src := boxSrc + "function (xs: T[]) count(): i32 { return 1; }\nfunction (b: Box[T]) size(): i32 { return 1; }\n"
	for _, stmt := range []string{
		"let k = 5; let n = [k].count(); let r: i64 = k;",
		"let k = 5; let n = [2, k].count(); let r: i64 = k;",
		"let k = 5; let n = [(k, 1)].count(); let r: i64 = k;",
		"let k = 5; let n = Box { v: k }.size(); let r: i64 = k;",
		"let k = 2.5; let n = [k].count(); let r: f32 = k;",
	} {
		if msg := checkSrc(t, src+"function main(): i32 { "+stmt+" return 0; }\n"); msg != "" {
			t.Errorf("%s: %s", stmt, msg)
		}
	}
}

// The result of a lambda is widened as the value of a let is.
func TestLambdaResultWidensAReceiver(t *testing.T) {
	src := boxSrc + "enum Opt[T] { Has(T), Not }\nfunction (o: Opt[T]) or_else(d: T): T { return match (o) { Has(x) => x, Not => d }; }\n"
	for _, stmt := range []string{
		"let f = (x: i32) => Has(wrap(5000000000)).or_else(wrap(7000000000)); let r = f(1).v == 5000000000;",
		"let f = (x: i32) => Has([wrap(5000000000)]).or_else([wrap(2)]); let r = f(1)[0].v == 5000000000;",
	} {
		if msg := checkSrc(t, src+"function main(): i32 { "+stmt+" return 0; }\n"); msg != "" {
			t.Errorf("%s: %s", stmt, msg)
		}
	}
}

// A read of a literal is an element of an array literal, or the value that a
// match reads. The literal takes the type that it needs there.
func TestReadOfALiteralInAnArrayAndInAMatch(t *testing.T) {
	for _, tc := range []struct{ stmt, want string }{
		{"let r = [(7596230406, 1).0, 5][0] == 7596230406i64;", ""},
		{"let r = [[(7596230406, 1).0, 5][0], 4][0] == 7596230406i64;", ""},
		{"let r: u8 = [(75, 1).0, 5][0];", ""},
		{"let r: f64 = [(75, 1).0, 5][0];", ""},
		{"let r: u8 = [(75, 1).0, 500][0];", "literal 500 does not fit in u8"},
		{"let r = match ((Has(7749510492), false).0) { Has(x) => x, Not => 1 };", ""},
		{"let r = match ([Has(7749510492)][0]) { Has(x) => x, Not => 1 };", ""},
		{"let r = if let Has(x) = (Has(7749510492), false).0 { x } else { 1 };", ""},
	} {
		msg := checkSrc(t, "enum Opt[T] { Has(T), Not }\nfunction main(): i32 { "+tc.stmt+" return 0; }\n")
		if tc.want == "" && msg != "" || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.stmt, msg, tc.want)
		}
	}
}
