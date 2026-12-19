package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

func errLines(err error) string {
	es, _ := err.(diag.Errors)
	var lines []string
	for _, e := range es {
		if ce, ok := e.(*Error); ok {
			lines = append(lines, ce.ErrCode+" "+ce.Msg)
		}
	}
	return strings.Join(lines, "\n")
}

// Literal arguments settle no type parameter. A destination that the literals
// cannot meet gives the error at the let, and a typed argument or part
// settles the literal parts that the error names.
func TestDestinationLiteralArguments(t *testing.T) {
	const fns = "function hh[M](x: Option[M][], y: M): M { return y; }\n" +
		"function first[T](xs: T[]): T { return xs[0]; }\n" +
		"function idg2[T](xs: T[], y: T): T { return xs[0]; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"struct Box[T] { v: T }\n" +
		"enum Opt[T] { S(T), N }\n"
	for _, test := range []struct {
		name, body, want string
	}{
		{"payload literal beside a literal", "let q: boolean = hh([Some(1)], 2);",
			`E003 variable "q": expected boolean, got i32`},
		{"payload literal", "let q: Option[boolean] = first([Some(1)]);",
			`E003 variable "q": expected Option[boolean], got Option[i32]`},
		{"typed payload", "let q: Option[boolean] = first([Some(1 as u8)]);",
			`E003 variable "q": expected Option[boolean], got Option[u8]`},
		{"float payload at an integer", "let a: Option[u8] = first([Some(1.5)]);",
			`E003 variable "a": expected Option[u8], got Option[f64]`},
		{"float part of a tuple payload", "let a: Option[(u8, u8)] = first([Some((1.5, 2))]);",
			`E003 variable "a": expected Option[(u8, u8)], got Option[(f64, u8)]`},
		{"float part of a tuple argument", "let a: (u8, u8) = first([(1.5, 4)]);",
			`E038 argument 1 to "first": expected (u8, u8)[], got (f64, u8)[]`},
		{"float payload of a user enum", "let a: Opt[u8] = first([Opt.S(1.5)]);",
			`E003 variable "a": expected Opt[u8], got Opt[f64]`},
		{"float field of a struct literal", "let a: Box[u8] = first([Box { v: 1.5 }]);",
			`E003 variable "a": expected Box[u8], got Box[f64]`},
		{"float field of a struct literal argument", "let a: Box[u8] = id(Box { v: 1.5 });",
			`E003 variable "a": expected Box[u8], got Box[f64]`},
		{"integer field at a boolean", "let a: Box[boolean] = first([Box { v: 1 }]);",
			`E003 variable "a": expected Box[boolean], got Box[i32]`},
		{"float element of a nested array", "let a: u8[] = first([[1, 2.5]]);",
			`E003 variable "a": expected u8[], got f64[]`},
		{"joined array argument", "let a: u8[] = id([1, 2.5]);",
			`E003 variable "a": expected u8[], got f64[]`},
		{"joined tuple elements of a nested array", "let a: (u8, u8)[] = first([[(1, 2.5), (3, 2)]]);",
			`E003 variable "a": expected (u8, u8)[], got (u8, f64)[]`},
		{"float literals of a nested array", "let a: u8[] = first([[2.5]]);",
			`E038 argument 1 to "first": expected u8[][], got f64[][]`},
		{"float element at an integer", "let a: u8 = first([1, 2.5]);",
			`E038 argument 1 to "first": expected u8[], got f64[]`},
		{"typed argument after the array", "let a = idg2([1, true], 1 as u8);",
			`E034 array element: expected u8, got boolean`},
		{"literal argument after the array", "let a = idg2([1, true], 2);",
			`E034 array element: expected i32, got boolean`},
		{"wide literal part beside a typed part", "let a = [(4000000000, 300.5), (1, 2 as u8)];",
			`E034 array element: expected (i64, f64), got (i32, u8)`},
		{"wide literal part beside a float part", "let a = [(4000000000, 300.5), (1, 2.5)];", ""},
		{"unknown let type", "let x: i8 = 1; let a = if (true) { (1, -200) } else { (2, x) };",
			`E064 cannot find type "i8" in this scope`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errLines(err); got != test.want {
				t.Fatalf("want\n%s\ngot\n%s", test.want, got)
			}
		})
	}
}

// A written type that nests too deep names only known types, so the value
// that the let binds keeps it as its destination. Only the E106 is reported.
func TestTooDeepLetTypeKeepsItsDestination(t *testing.T) {
	deep := "i32" + strings.Repeat("[]", 70)
	src := "struct Box[T] { v: T }\nfunction main(): i32 { let a: Box[Box[" + deep + "]] = Box { v: Box { v: [] } }; let c: " + deep + " = []; return 0; }\n"
	if got := errCodes(checkSource(t, src)); got != "E106,E106" {
		t.Fatalf("want E106,E106, got %s", got)
	}
}
