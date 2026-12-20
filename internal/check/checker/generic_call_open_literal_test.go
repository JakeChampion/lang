package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

const openLiteralDecls = "enum Opt[T] { Some(T), None }\n" +
	"struct Box[T] { v: T }\n" +
	"struct W[T] { b: Box[T], c: T }\n" +
	"struct V[T] { b: Box[T] }\n" +
	"function idt[T](v: T): T { return v; }\n" +
	"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
	"function h[T](a: T, c: T): void {}\n" +
	"function hr[T](a: T, c: T): T { return a; }\n" +
	"function ho[T](a: Opt[T], c: T): void {}\n" +
	"function g[T](b: Box[T]): void {}\n" +
	"function gg[T](b: Box[T], c: T): void {}\n"

// The integer literal 2 of each row is a part of a value whose type parameter
// a float literal binds, so the literal is a float literal after the check.
func TestIntegerLiteralStaysOpenUntilTheTypeParameterHasItsType(t *testing.T) {
	for name, body := range map[string]string{
		"struct literal":                    `let t = W { b: Box { v: 2 }, c: 2.5 };`,
		"call":                              `gg(Box { v: 2 }, 2.5);`,
		"call in a struct literal":          `let t = W { b: idt(Box { v: 2 }), c: 2.5 };`,
		"call in a call":                    `gg(idt(Box { v: 2 }), 2.5);`,
		"if":                                `let t = if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } };`,
		"if in a call":                      `g(if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } });`,
		"if in a struct literal":            `let t = V { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } };`,
		"array":                             `let t = [idt(Box { v: 2 }), Box { v: 2.5 }];`,
		"typed let":                         `let b: Box[f64] = idt(Box { v: 2 });`,
		"two struct arguments":              `h(Box { v: 2 }, Box { v: 2.5 });`,
		"two variant arguments":             `h(Opt.Some(2), Opt.Some(2.5));`,
		"two tuple arguments":               `h((2, 1), (2.5, 1));`,
		"two array arguments":               `h([2], [2.5]);`,
		"variant call in a call":            `ho(idt(Opt.Some(2)), 2.5);`,
		"made struct in a call":             `gg(mk(2), 2.5);`,
		"made struct in two calls":          `gg(idt(mk(2)), 2.5);`,
		"else of an if in a struct":         `let t = V { b: if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) } };`,
		"else of an if in a call":           `g(if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) });`,
		"call beside a float call":          `gg(idt(Box { v: 2 }), idt(2.5));`,
		"call beside an f64 local":          `let x: f64 = 1.5; gg(idt(Box { v: 2 }), x);`,
		"made struct in a struct literal":   `let t = W { b: mk(2), c: 2.5 };`,
		"made struct in an if":              `let t = V { b: if (c) { mk(2) } else { Box { v: 2.5 } } };`,
		"dropped result":                    `hr(Box { v: 2 }, Box { v: 2.5 });`,
		"dropped result of made structs":    `hr(mk(2), mk(2.5));`,
		"bare argument":                     `h(2, 2.5);`,
		"float literal in the struct first": `gg(Box { v: 2.5 }, 2);`,
	} {
		t.Run(name, func(t *testing.T) {
			prog, err := parser.Parse(openLiteralDecls + "function main(): void { let c = true; " + body + " }\n")
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if _, err := Check(prog); err != nil {
				t.Fatalf("check: %v", err)
			}
			found := false
			ast.WalkProgram(prog, func(n ast.Node) bool {
				if lit, ok := n.(*ast.NumberLit); ok && lit.Value == 2 {
					found = true
					if !lit.IsFloat {
						t.Errorf("the literal 2 at %d:%d is an integer literal", lit.P.Line, lit.P.Col)
					}
				}
				return true
			})
			if !found {
				t.Fatal("the program has no literal 2")
			}
		})
	}
}

// The integer literal 2 of each row has no float literal beside it, or a typed
// integer beside it, so it stays an integer literal.
func TestIntegerLiteralOfAGenericArgumentStaysAnInteger(t *testing.T) {
	for name, body := range map[string]string{
		"integer literal beside":       `gg(idt(Box { v: 2 }), 3);`,
		"typed integer beside":         `let x: u8 = 1; let t = W { b: idt(Box { v: 2 }), c: x };`,
		"integer literal of the other": `let t = W { b: idt(Box { v: 2.5 }), c: 2 };`,
	} {
		t.Run(name, func(t *testing.T) {
			prog, err := parser.Parse(openLiteralDecls + "function main(): void { " + body + " }\n")
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if _, err := Check(prog); err != nil {
				t.Fatalf("check: %v", err)
			}
			wantFloat := name == "integer literal of the other"
			ast.WalkProgram(prog, func(n ast.Node) bool {
				if lit, ok := n.(*ast.NumberLit); ok && lit.Value == 2 && lit.IsFloat != wantFloat {
					t.Errorf("the literal 2 at %d:%d: IsFloat is %v", lit.P.Line, lit.P.Col, lit.IsFloat)
				}
				return true
			})
		})
	}
}

func TestGenericCallRefusesAValueThatIsNotAnOpenLiteral(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"string":            {`gg(Box { v: 2 }, "a");`, `argument 2 to "gg": expected i32, got string`},
		"boolean":           {`gg(Box { v: true }, 2.5);`, `argument 2 to "gg": expected boolean, got f64`},
		"typed integer":     {`let x: i32 = 5; gg(Box { v: x }, 2.5);`, `argument 2 to "gg": expected i32, got f64`},
		"boolean in a call": {`let t = W { b: idt(Box { v: true }), c: 2.5 };`, `field "c": expected boolean, got f64`},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkSource(t, openLiteralDecls+"function main(): void { "+tc.body+" }\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
