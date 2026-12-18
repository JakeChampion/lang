package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// An outer generic call takes its type argument from an inner generic call of
// a literal that does not fit in i32, so every instance is an i64 instance.
func TestOuterCallOfAWideLiteralCallTakesI64(t *testing.T) {
	const fns = "struct P[A, B] { a: A, b: B }\n" +
		"function twice[T](x: T): P[T, T] { return P { a: x, b: x }; }\n" +
		"function wrap[T](x: T): T[] { return [x]; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function both[T](x: T, y: T): T[] { return [x, y]; }\n"
	for _, tc := range []struct{ name, body string }{
		{"struct of a struct", "let a = twice(twice(4294967296)); print(a.a.b);"},
		{"array of an array", "let a = wrap(wrap(4294967296)); print(a[0][0]);"},
		{"bare of an array", "let a = id(wrap(4294967296)); print(a[0]);"},
		{"array of a bare", "let a = wrap(id(4294967296)); print(a[0]);"},
		{"field of the outer call", "let a = twice(twice(4294967296)).a; print(a.b);"},
		{"bare sibling first", "let a = both(id(4294967296), 5); print(a[1]);"},
		{"bare sibling last", "let a = both(5, id(4294967296)); print(a[0]);"},
		{"negative bare sibling", "let a = both(id(-2147483649), 0); print(a[0]);"},
		{"array sibling last", "let a = both([7], wrap(4294967296)); print(a[0][0]);"},
		{"array sibling first", "let a = both(wrap(4294967296), [7]); print(a[1][0]);"},
		{"three levels", "let a = id(id(id(wrap(4294967296)))); print(a[0]);"},
		{"tuple part", "let (x, y) = (id(wrap(4294967296)), 1); print(x[0] + y);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(fns + "function main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}
