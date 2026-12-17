package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestQuestionMarkOnABareConstructorHasNoSuccessType(t *testing.T) {
	const want = "`?` on Result has no success type: its operand does not give one, so return the operand instead"
	cases := []struct{ body, want string }{
		{"let v: i32 = Err(\"x\")?;\nreturn Ok(v);", want},
		{"let v = Err(\"x\")?;\nreturn Ok(v + 1);", want},
		{"return Ok(Err(\"x\")? + 1);", want},
		{"let r: Result[i32, string] = Err(\"x\");\nlet v: i32 = r?;\nreturn Ok(v);", ""},
		{"return Err(\"x\");", ""},
	}
	for _, tc := range cases {
		src := "function g(): Result[i32, string] {\n" + tc.body + "\n}\nfunction main(): i32 { return 0; }\n"
		prog, err := parser.Parse(src)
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

func TestQuestionMarkOnABareVariantPathHasNoSuccessType(t *testing.T) {
	src := "function h(): Option[i32] {\nlet n = Option.None?;\nreturn Option.Some(1);\n}\nfunction main(): i32 { return 0; }\n"
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	const want = "`?` on Option has no success type: its operand does not give one, so return the operand instead"
	if _, err := Check(prog); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("want %q, got %v", want, err)
	}
}
