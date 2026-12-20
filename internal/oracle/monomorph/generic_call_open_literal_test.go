package monomorph_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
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

func checkOpenLiteralBody(t *testing.T, body string) error {
	t.Helper()
	prog, err := parser.Parse(openLiteralDecls + "function main(): void { let c = true; " + body + " }\n")
	if err != nil {
		t.Fatal(err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		return err
	}
	return monomorph.Run(prog, info)
}

// An integer literal part of a generic argument takes the float type that a
// float literal gives the type parameter, so the f64 instance accepts it.
func TestF64InstanceTakesAnIntegerLiteralOfAGenericArgument(t *testing.T) {
	for name, body := range map[string]string{
		"struct literal":                  `let t = W { b: Box { v: 2 }, c: 2.5 };`,
		"call":                            `gg(Box { v: 2 }, 2.5);`,
		"call in a struct literal":        `let t = W { b: idt(Box { v: 2 }), c: 2.5 };`,
		"call in a call":                  `gg(idt(Box { v: 2 }), 2.5);`,
		"if":                              `let t = if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } };`,
		"if in a call":                    `g(if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } });`,
		"if in a struct literal":          `let t = V { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } };`,
		"array":                           `let t = [idt(Box { v: 2 }), Box { v: 2.5 }];`,
		"typed let":                       `let b: Box[f64] = idt(Box { v: 2 });`,
		"two struct arguments":            `h(Box { v: 2 }, Box { v: 2.5 });`,
		"two variant arguments":           `h(Opt.Some(2), Opt.Some(2.5));`,
		"two tuple arguments":             `h((2, 1), (2.5, 1));`,
		"two array arguments":             `h([2], [2.5]);`,
		"variant call in a call":          `ho(idt(Opt.Some(2)), 2.5);`,
		"float literal first":             `gg(Box { v: 2.5 }, 2);`,
		"made struct in a call":           `gg(mk(2), 2.5);`,
		"made struct in two calls":        `gg(idt(mk(2)), 2.5);`,
		"else of an if in a struct":       `let t = V { b: if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) } };`,
		"else of an if in a call":         `g(if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) });`,
		"call beside a float call":        `gg(idt(Box { v: 2 }), idt(2.5));`,
		"call beside an f64 local":        `let x: f64 = 1.5; gg(idt(Box { v: 2 }), x);`,
		"made struct in a struct literal": `let t = W { b: mk(2), c: 2.5 };`,
		"made struct in an if":            `let t = V { b: if (c) { mk(2) } else { Box { v: 2.5 } } };`,
		"dropped result":                  `hr(Box { v: 2 }, Box { v: 2.5 });`,
		"dropped result of made structs":  `hr(mk(2), mk(2.5));`,
		"integer literal beside":          `gg(idt(Box { v: 2 }), 3);`,
		"typed integer beside":            `let x: u8 = 1; let t = W { b: idt(Box { v: 2 }), c: x };`,
		"float call beside an integer":    `let t = W { b: idt(Box { v: 2.5 }), c: 3 };`,
		"float call in a call":            `gg(idt(Box { v: 2.5 }), 3);`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkOpenLiteralBody(t, body); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestF64InstanceRefusesAnIntegerThatIsNotAnOpenLiteral(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"string":            {`gg(Box { v: 2 }, "a");`, `argument 2 to "gg": expected i32, got string`},
		"boolean":           {`gg(Box { v: true }, 2.5);`, `argument 2 to "gg": expected boolean, got f64`},
		"typed integer":     {`let x: i32 = 5; gg(Box { v: x }, 2.5);`, `argument 2 to "gg": expected i32, got f64`},
		"boolean in a call": {`let t = W { b: idt(Box { v: true }), c: 2.5 };`, `field "c": expected boolean, got f64`},
		"integer local":     {`let n = 2; gg(Box { v: n }, 2.5);`, `field "v": expected f64, got i32`},
		"local in a call":   {`let n = 2; gg(idt(Box { v: n }), 2.5);`, `expected Box__f64, got Box__i32`},
		"local in a join":   {`let n = 2; h(Box { v: n }, Box { v: 2.5 });`, `field "v": expected f64, got i32`},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkOpenLiteralBody(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
