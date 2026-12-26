package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// A float literal makes an integer literal part of another argument a float,
// where the call has no destination and is not the value of a `let`. The
// check of the instance reads the settled arguments.
func TestFloatJoinedCallPartsStayFloatInRecheck(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function id[T](v: T): T { return v; }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function gr[T](b: Box[T], c: T): T { return b.v; }\n" +
		"function pr[T](x: T, y: T): T { return x; }\n"
	for _, tc := range []struct{ name, body string }{
		{"field of a call of calls", "print(pr(mk(2), mk(2.5)).v);"},
		{"element of a call of arrays", "print(pr([2], [2.5])[0]);"},
		{"field of a call of struct literals", "print(pr(Box { v: 2 }, Box { v: 2.5 }).v);"},
		{"statement", "gr(mk(2), 2.5);"},
		{"call in a call", "print(pr(id(mk(2)), mk(2.5)).v);"},
		{"arithmetic in a part", "print(pr(mk(id(2) + 1), mk(2.5)).v);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(decls + "function main(): void { " + tc.body + " }\n")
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
