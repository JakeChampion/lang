package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// A read of a generic call of a literal that does not fit in i32 makes the
// i64 instance. A later call that makes the i32 instance does not share it.
func TestReadOfAWideLiteralCallKeepsItsOwnInstance(t *testing.T) {
	const fns = "enum Opt[T] { Has(T), No }\n" +
		"function (self: Opt[T]) or(d: T): T { match self { Has(v) => v, No => d } }\n" +
		"function ident[T](x: T): T { return x; }\n" +
		"function no_of[T](): Opt[T] { No }\n" +
		"function wide(x: u64): () {}\n" +
		"function some[T](x: T): Opt[T] { Has(x) }\n" +
		"struct W[T] { v: T }\n" +
		"function (self: W[T]) get(): T { self.v }\n"
	const narrowArray = " let z = [3i32]; let q = ident(z);"
	const narrowTuple = " let z: (i32, i32) = (3, 1); let q = ident(z);"
	for _, tc := range []struct{ name, body string }{
		{"method", "print(ident(Has(5000000000)).or(1)); let q = ident(no_of[i32]());"},
		{"method on a struct", "print(ident(W { v: 5000000000 }).get()); let q = ident(W { v: 3i32 }).get();"},
		{"method on a call in a call", "print(ident(some(5000000000)).or(1)); let q = ident(some(3i32)).or(1);"},
		{"method on a method", "print(some(W { v: 5000000000 }).or(W { v: 1 }).get()); let q = some(W { v: 3i32 }).or(W { v: 1 }).get();"},
		{"element", "print(ident([5000000000])[0]);" + narrowArray},
		{"element method", "let s = ident([5000000000])[0].to_string();" + narrowArray},
		{"element in an f-string", `let s = f"{ident([5000000000])[0]}";` + narrowArray},
		{"element operand", "let w = ident([5000000000])[0] + 1;" + narrowArray},
		{"element comparison", "let b = ident([5000000000])[0] == 5;" + narrowArray},
		{"tuple part", "print(ident((5000000000, 1)).0 == 5);" + narrowTuple},
		{"tuple part method", "let s = ident((5000000000, 1)).0.to_string();" + narrowTuple},
		{"element of an element", "let s = ident([[5000000000]])[0][0] + 1; let z = [[3i32]]; let q = ident(z);"},
		{"part of a part", "let s = ident(((5000000000, 1), 2)).0.0; let z: ((i32, i32), i32) = ((3, 1), 2); let q = ident(z);"},
		{"method result to a wider parameter", "wide(ident(Has(5000000000)).or(1)); let q = ident(no_of[i32]());"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(fns + "function main(): () { " + tc.body + " }\n")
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
