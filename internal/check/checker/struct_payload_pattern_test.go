package checker

import (
	"strings"
	"testing"
)

func TestStructPatternAtPayloadSlot(t *testing.T) {
	src := `struct Pt { x: i32, y: i32, z: i32 }
		enum H { S(Pt), N(i32) }
		function f(h: H): i32 {
			match (h) {
				S(Pt { x, .. }) => { return x; },
				N(n) => { return n; }
			}
		}
		function main(): i32 { return f(N(1)); }`
	if err := checkSource(t, src); err != nil {
		t.Fatalf("struct pattern at a payload slot should type-check: %v", err)
	}
}

func TestStructPatternAtPayloadSlotIsIrrefutable(t *testing.T) {
	src := `struct Pt { x: i32, y: i32 }
		enum H { S(Pt), N(i32) }
		function f(h: H): i32 {
			match (h) {
				S(Pt { x, y }) => { return x + y; },
				N(n) => { return n; }
			}
		}
		function main(): i32 { return f(N(1)); }`
	if err := checkSource(t, src); err != nil {
		t.Fatalf("a struct slot covers its variant on its own: %v", err)
	}
}

func TestStructPatternFieldLiteralIsRefutable(t *testing.T) {
	src := `struct Pt { x: i32, y: i32 }
		enum H { S(Pt), N(i32) }
		function f(h: H): i32 {
			match (h) {
				S(Pt { x: 1, y }) => { return y; },
				N(n) => { return n; }
			}
		}
		function main(): i32 { return f(N(1)); }`
	err := checkSource(t, src)
	if err == nil {
		t.Fatal("a field literal makes the slot refutable, so S is not covered")
	}
	if !strings.Contains(err.Error(), "does not cover") {
		t.Errorf("want the exhaustiveness diagnostic, got %v", err)
	}
}

func TestVariantPatternAtPayloadSlotUnaffected(t *testing.T) {
	src := `enum In { Ok2(i32), Er2(i32) }
		enum H { S(In), N(i32) }
		function f(h: H): i32 {
			match (h) {
				S(Nope(a)) => { return a; },
				N(n) => { return n; }
			}
		}
		function main(): i32 { return f(N(1)); }`
	err := checkSource(t, src)
	if err == nil {
		t.Fatal("expected the unknown-variant diagnostic")
	}
	if !strings.Contains(err.Error(), "Nope") {
		t.Errorf("error should name the unknown variant; got %v", err)
	}
}

func TestStructPatternAtPayloadSlotNameMismatch(t *testing.T) {
	src := `struct Pt { x: i32 }
		struct Other { x: i32 }
		enum H { S(Pt), N(i32) }
		function f(h: H): i32 {
			match (h) {
				S(Other { x }) => { return x; },
				N(n) => { return n; }
			}
		}
		function main(): i32 { return f(N(1)); }`
	err := checkSource(t, src)
	if err == nil {
		t.Fatal("expected a struct-name mismatch diagnostic")
	}
	if !strings.Contains(err.Error(), "Other") {
		t.Errorf("error should name the mismatched struct; got %v", err)
	}
}

func TestStructPatternDiscardDeclaresNoName(t *testing.T) {
	const decls = `struct P { x: u8, s: string }
		struct Q { t: i32, p: P }
		`
	for name, body := range map[string]string{
		"two discards":             `function f(p: P): i32 { return match (p) { P { x: _, s: _ } => 2 }; }`,
		"discard and nested":       `function f(q: Q): i32 { return match (q) { Q { t: _, p: P { x: 2, s: _ } } => 2, _ => 0 }; }`,
		"nested discards":          `function f(q: Q): i32 { return match (q) { Q { t: _, p: P { x: _, s: _ } } => 2 }; }`,
		"if let":                   `function f(q: Q): i32 { if let Q { t: _, p: P { x: 2, s: _ } } = q { return 1; } return 0; }`,
		"let else":                 `function f(q: Q): i32 { let Q { t: _, p: P { x: 3, s: _ } } = q else { return 0; }; return 1; }`,
		"discard is not a binding": `function f(p: P): i32 { let u: i32 = 4; return match (p) { P { x: _, s: _ } => u }; }`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkSource(t, decls+body+"\nfunction main(): i32 { return 0; }"); err != nil {
				t.Fatalf("`_` in a struct pattern declares no name: %v", err)
			}
		})
	}
}

func TestStructPatternNameOfTwoFieldsIsE013(t *testing.T) {
	src := `struct P { x: u8, s: string }
		struct Q { t: i32, p: P }
		function f(q: Q): i32 { return match (q) { Q { t: a, p: P { x: a, s: _ } } => 2 }; }
		function main(): i32 { return 0; }`
	err := checkSource(t, src)
	if err == nil || !strings.Contains(err.Error(), `variable "a" already declared`) {
		t.Fatalf("want E013 for the name of two fields; got %v", err)
	}
}
