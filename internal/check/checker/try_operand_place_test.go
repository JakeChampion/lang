package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestQuestionMarkOperandTakesTheTypeOfItsPlace(t *testing.T) {
	decls := `struct P { n: i32 }
function some[T](): Option[T] { None }
function result[T](): Result[T, string] { Err("x") }
function whole(n: i32): i32 { n }
`
	cases := []struct{ fn, want string }{
		{"function g(): Option[i32] { let n: i32 = some()?; Some(n) }", ""},
		{"function g(): Option[i32] { Some(some()?) }", ""},
		{"function g(): Option[i32] { Some(whole(-some()?)) }", ""},
		{"function g(on: bool): Option[i32] { let n: i32 = (if on { some() } else { None })?; Some(n) }", ""},
		{"function g(): Result[P, string] { Ok(P { n: result()? }) }", ""},
		{"function g(): Option[i32] { let n = some()?; Some(1) }", "could not infer type parameter T"},
		{"function g(): Result[i32, string] { let n: i32 = some()?; Ok(n) }", "could not infer type parameter T"},
	}
	for _, tc := range cases {
		prog, err := parser.Parse(decls + tc.fn + "\nfunction main(): i32 { return 0; }\n")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		_, err = Check(prog)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: want no error, got %v", tc.fn, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%q: want %q, got %v", tc.fn, tc.want, err)
		}
	}
}
