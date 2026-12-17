package checker

import (
	"strings"
	"testing"
)

// A nested pattern that does not fit the part it matches has one E035 that
// names the pattern and the type of the part. Its names have no type, so a
// use of them adds no diagnostic (#20391).
func TestNestedPatternOnAPartOfAnotherType(t *testing.T) {
	const decls = "struct P { a: i64 }\nstruct Q { a: i64 }\nenum E { V(i64), W(P) }\n"
	for _, c := range []struct{ value, pattern, use, want string }{
		{"E.V(1)", "E.V(P { a })", "a", "struct pattern names P, but the part it matches has type i64"},
		{"E.V(1)", "E.V(Some(a))", "a", "variant pattern names Some, but the part it matches has type i64"},
		{"E.W(P { a: 1 })", "E.W(Q { a })", "a", "struct pattern names Q, but the part it matches has type P"},
		{"E.W(P { a: 1 })", "E.W(Some(b))", "b", "a part of type P only accepts the struct pattern `P { … }` or `_`"},
		{"E.W(P { a: 1 })", "E.W(P { a: Some(b) })", "b", "variant pattern names Some, but the part it matches has type i64"},
		{"(1, 2)", "(Some(a), _)", "a", "variant pattern names Some, but the part it matches has type i32"},
	} {
		src := decls + "function main(): void {\n\tlet e = " + c.value + ";\n\tmatch (e) {\n\t\t" + c.pattern + " => print(" + c.use + "),\n\t\t_ => print(0),\n\t}\n}\n"
		err := checkSource(t, src)
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want only the E035 %q, got: %v", c.pattern, c.want, err)
		}
	}
	err := checkSource(t, "struct P { a: i64 }\nfunction main(): void {\n\tlet x: i64 = 1;\n\tmatch (x) {\n\t\tP { a } => print(a),\n\t\t_ => print(0),\n\t}\n}\n")
	if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), "match on non-enum value") {
		t.Errorf("struct pattern on a scalar: want only the E035, got: %v", err)
	}
}
