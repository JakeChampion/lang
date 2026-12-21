package checker

import "testing"

// A range pattern in a part of a larger pattern gets the checks of a range arm.
func TestRangePatternInAPatternPart(t *testing.T) {
	const tail = "\nfunction main(): i32 { return 0; }\n"
	for _, test := range []struct {
		name, src, codes string
	}{
		{"i32 payload", "function k(o: Option[i32]): i32 { return match (o) { Some(5..=10) => 2, Some(_) => 3, None => 0 }; }", ""},
		{"u64 payload", "function k(o: Option[u64]): i32 { return match (o) { Some(5..=18000000000000000000) => 2, Some(_) => 3, None => 0 }; }", ""},
		{"float payload", "function k(o: Option[f32]): i32 { return match (o) { Some(0.5..1.5) => 2, Some(_) => 3, None => 0 }; }", ""},
		{"string payload", "function k(o: Option[string]): i32 { return match (o) { Some(\"a\"..=\"x\") => 2, Some(_) => 3, None => 0 }; }", "E035"},
		{"char payload", "function k(o: Option[char]): i32 { return match (o) { Some('a'..='z') => 2, Some(_) => 3, None => 0 }; }", "E035"},
		{"boolean payload", "function k(o: Option[boolean]): i32 { return match (o) { Some(false..=true) => 2, Some(_) => 3, None => 0 }; }", "E035"},
		{"high bound of another type", "function k(o: Option[u64]): i32 { return match (o) { Some(0..=\"x\") => 2, Some(_) => 3, None => 0 }; }", "E035"},
		{"float bound on an integer", "function k(o: Option[i32]): i32 { return match (o) { Some(0..=2.5) => 2, Some(_) => 3, None => 0 }; }", "E035"},
		{"high bound out of range", "function k(o: Option[u8]): i32 { return match (o) { Some(0..=300) => 2, Some(_) => 3, None => 0 }; }", "E047"},
		{"negative bound on unsigned", "function k(o: Option[u8]): i32 { return match (o) { Some(1..3) => 2, Some(4..=-1) => 3, _ => 0 }; }", "E047"},
		{"statement match", "function k(o: Option[string]): i32 { match (o) { Some(\"a\"..\"x\") => { return 2; }, _ => { return 0; } } }", "E035"},
		{"second payload", "enum E { A(i32, string), B }\nfunction k(e: E): i32 { return match (e) { A(1..=3, \"a\"..\"c\") => 2, A(_, _) => 3, B => 0 }; }", "E035"},
		{"nested payload", "function k(o: Option[Option[u8]]): i32 { return match (o) { Some(Some(1..=300)) => 2, _ => 0 }; }", "E047"},
		{"payload in a tuple", "function k(t: (Option[string], i32)): i32 { return match (t) { (Some(\"a\"..=\"b\"), _) => 1, _ => 0 }; }", "E035"},
		{"struct field", "struct P { x: u8, s: string }\nfunction k(p: P): i32 { return match (p) { P { x: 0..=300, s: _ } => 2, P { x: _, s: \"a\"..=\"b\" } => 4, _ => 0 }; }", "E047,E035"},
		{"if let", "function k(o: Option[i32]): i32 { if let Some(1..=\"b\") = o { return 1; } return 0; }", "E035"},
		{"let else", "function k(o: Option[string]): i32 { let Some(\"a\"..\"x\") = o else { return 2; }; return 0; }", "E035"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src+tail)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
