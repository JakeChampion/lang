package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// An integer tree that a float destination settles stays a float operation.
func TestFloatDestinationIntegerTreeStaysFloatInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"division", "let a: f64 = 7 / 2; print(a);"},
		{"sum at f32", "let b: f32 = 1 + 2; print(b);"},
		{"value if arm", "let c: f64 = if (true) { 7 / 2 } else { 1 }; print(c);"},
		{"negated product", "let d: f32 = -(2 * 3); print(d);"},
		{"return", "print(half());"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("function id[T](x: T): T { return x; }\nfunction half(): f64 { return 7 / 2; }\nfunction main(): void { " + tc.body + " }\n")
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
