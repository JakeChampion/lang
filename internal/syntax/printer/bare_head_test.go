package printer

import (
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestBareHeadsParseAsParenthesizedHeads(t *testing.T) {
	for _, tc := range []struct{ bare, paren string }{
		{"if a < b { return 1; } else if a == b { return 2; }", "if (a < b) { return 1; } else if (a == b) { return 2; }"},
		{"if (a + b) * 2 > c { return 1; }", "if ((a + b) * 2 > c) { return 1; }"},
		{"while a < b { a += 1; }", "while (a < b) { a += 1; }"},
		{"match a { 1 => { return 1; }, _ => {} }", "match (a) { 1 => { return 1; }, _ => {} }"},
		{"let v = if a < b { 1 } else { 2 };", "let v = if (a < b) { 1 } else { 2 };"},
		{"let v = match a + b { 1 => 2, _ => 3 };", "let v = match (a + b) { 1 => 2, _ => 3 };"},
		{"match g((x: i32): i32 => x) { 1 => { return 1; }, _ => {} }", "match (g((x: i32): i32 => x)) { 1 => { return 1; }, _ => {} }"},
		{"let v = { if a < b { g(a) } else { g(b) } };", "let v = { if (a < b) { g(a) } else { g(b) } };"},
	} {
		wrap := func(body string) string {
			return "function f(a: i32, b: i32, c: i32): i32 { " + body + " return 0; }"
		}
		bare, err := parser.Parse(wrap(tc.bare))
		if err != nil {
			t.Errorf("%s: %v", tc.bare, err)
			continue
		}
		paren, err := parser.Parse(wrap(tc.paren))
		if err != nil {
			t.Fatalf("%s: %v", tc.paren, err)
		}
		if got, want := ASTShape(bare), ASTShape(paren); got != want {
			t.Errorf("%s:\n got %s\nwant %s", tc.bare, got, want)
		}
	}
}
