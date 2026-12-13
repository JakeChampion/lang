package checker

import (
	"strings"
	"testing"
)

func TestIntegerLiteralBindsATypeParameterLast(t *testing.T) {
	const fns = "function second[T](a: T, b: T): T { return b; }\n"
	for _, src := range []string{
		"function main(): i32 { let v = second(7, 2.5); let k: f64 = v; return 0; }",
		"function main(): i32 { let v = second(2.5, 7); let k: f64 = v; return 0; }",
		"function main(): i32 { let y: i64 = 5; let v = second(1, y); let k: i64 = v; return 0; }",
		"function main(): i32 { let f: f32 = 1.5f32; let v = second(f, 2); let k: f32 = v; return 0; }",
	} {
		if err := checkSource(t, fns+src); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
	err := checkSource(t, fns+"function main(): i32 { let x: i32 = 3; let v = second(x, 2.5); return v; }")
	if err == nil || !strings.Contains(err.Error(), "expected i32, got f64") {
		t.Errorf("a float for a type parameter that an i32 variable binds: got %v", err)
	}
}
