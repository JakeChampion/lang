package checker

import "testing"

// An enum value takes no literal pattern.
func TestLiteralPatternOnAnEnumValue(t *testing.T) {
	const head = "enum C { R, G }\nconst ONE: i32 = 1;\n"
	const tail = "\nfunction main(): i32 { return 0; }\n"
	for _, test := range []struct {
		name, src string
	}{
		{"expression match", "function k(c: C): i32 { return match (c) { R => 1, 2 => 2, _ => 0 }; }"},
		{"statement match", "function k(c: C): i32 { match (c) { 2 => { return 2; }, _ => { return 0; } } }"},
		{"constant", "function k(c: C): i32 { return match (c) { ONE => 2, _ => 0 }; }"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, head+test.src+tail)
			if got := errCodes(err); got != "E035" {
				t.Fatalf("want E035, got %q: %v", got, err)
			}
		})
	}
}
