package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestALetFunctionTypeGivesItsResultToALambda(t *testing.T) {
	cases := []struct{ body, want string }{
		{"let f: (i32) => i64 = (x: i32) => x;", ""},
		{"let f: (i32) => Option[i64] = (x: i32) => Some(x);", ""},
		{"let f: (i32) => i64 = (x: i32) => { return x; };", ""},
		{"let f: (i32) => string = (x: i32) => x;", "2:38: return value: expected string, got i32"},
		{"let f: (i32) => i64 = (x: i32): i32 => x;", "variable \"f\": expected (i32) => i64, got (i32) => i32"},
		{"let g = (x: i32) => x;\nlet f: (i32) => i64 = g;", "variable \"f\": expected (i32) => i64, got (i32) => i32"},
	}
	for _, tc := range cases {
		prog, err := parser.Parse("function main(): i32 {\n" + tc.body + "\nreturn 0;\n}\n")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		_, err = Check(prog)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: want no error, got %v", tc.body, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%q: want %q, got %v", tc.body, tc.want, err)
		}
	}
}
