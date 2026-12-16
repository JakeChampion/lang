package parser

import (
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

// An input that ends inside a bracket gives one error at its end, and it names
// the innermost open bracket. A missing "{" or ")" is an error where it is
// missing.
func TestEndOfInputAndMissingBrackets(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"block", "function main(): i32 {\n  return 1;\n",
			[]string{`3:1: expected "}" before the end of the input, to close the "{" at 1:22`}},
		{"expression-in-block", "function main(): i32 {\n  let x = 1 +\n",
			[]string{`3:1: expected "}" before the end of the input, to close the "{" at 1:22`}},
		{"array", "function main(): i32 { return [1, 2",
			[]string{`1:36: expected "]" before the end of the input, to close the "[" at 1:31`}},
		{"call", "function main(): i32 { return f(1, 2",
			[]string{`1:37: expected ")" before the end of the input, to close the "(" at 1:32`}},
		{"parameters", "function f(",
			[]string{`1:12: expected ")" before the end of the input, to close the "(" at 1:11`}},
		{"nested-blocks", "function main(): i32 { let x = 1; if (x > 0) {",
			[]string{`1:47: expected "}" before the end of the input, to close the "{" at 1:46`}},
		{"match-arms", "function main(): i32 { match (1) { 1 => 2,",
			[]string{`1:43: expected "}" before the end of the input, to close the "{" at 1:34`}},
		{"struct-fields", "struct S {\n  a: i32,\n",
			[]string{`3:1: expected "}" before the end of the input, to close the "{" at 1:10`}},
		{"earlier-fault-stays", "function main(): i32 {\n  if x > 1) { return 1;\n  return 2;\n}\n",
			[]string{`2:11: expected "{", got ")"`, `5:1: expected "}" before the end of the input, to close the "{" at 1:22`}},
		{"no-bracket-open", "function f(): i32",
			[]string{`1:18: expected "{", got the end of the file`}},
		{"enum-at-end", "enum E",
			[]string{`1:7: expected "{", got the end of the file`}},
		{"enum-without-body", "enum E\nfunction main(): i32 { return 0; }\n",
			[]string{`2:1: expected "{", got "function"`}},
		{"struct-without-body", "struct S\nfunction main(): i32 { return 0; }\n",
			[]string{`2:1: expected "{", got "function"`}},
		{"enum-variants-without-brace", "enum E A, B }\nfunction main(): i32 { return 0; }\n",
			[]string{`1:8: expected "{", got "A"`}},
		{"function-without-body", "function f(): i32 return 1;\nfunction main(): i32 { return 0; }\n",
			[]string{`1:19: expected "{", got "return"`}},
		{"paren-without-close", "function main(): i32 { let x = (1 + 2; let y = (3); return y; }\n",
			[]string{`1:38: expected ")", got ";"`, `2:1: expected ")" before the end of the input, to close the "(" at 1:32`}},
		{"tuple-without-close", "function main(): i32 { let t = (1, 2; return 0; }\n",
			[]string{`1:37: expected ")", got ";"`, `2:1: expected ")" before the end of the input, to close the "(" at 1:32`}},
		{"const-paren-without-close", "const N: i32 = (1 + 2;\nfunction main(): i32 { return N; }\n",
			[]string{`1:22: expected ")", got ";"`, `3:1: expected ")" before the end of the input, to close the "(" at 1:16`}},
		{"parameters-without-close", "function f(a: i32, b: i32 { return a; }\nfunction main(): i32 { return 0; }\n",
			[]string{`1:27: expected ")", got "{"`, `3:1: expected ")" before the end of the input, to close the "(" at 1:11`}},
		{"default-closes-the-wrong-paren", "function f(a: i32 = (1 + 2): i32 { return a; }",
			[]string{`1:28: expected ")", got ":"`, `1:47: expected ")" before the end of the input, to close the "(" at 1:11`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			errs, ok := err.(diag.Errors)
			if !ok {
				t.Fatalf("err = %v, want parse errors", err)
			}
			var got []string
			for _, e := range errs {
				pe, ok := e.(*Error)
				if !ok {
					t.Fatalf("error %v is not a parse error", e)
				}
				got = append(got, pe.Pos.String()+": "+pe.Msg)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("errors = %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("errors = %q, want %q", got, tc.want)
				}
			}
		})
	}
}
