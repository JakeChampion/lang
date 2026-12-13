package checker

import "testing"

// A literal pattern does not fix the width of a literal local scrutinee. The
// local takes the width of its first use, and the patterns take that width.
func TestLiteralPatternLeavesTheScrutineeOpen(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"statement match", "function main(): i32 { let k = 3; match (k) { 3 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", ""},
		{"match expression", "function main(): i32 { let k = 3; let r = match (k) { 3 => \"y\", _ => \"n\" }; let e: u64 = k; return 0; }\n", ""},
		{"pattern takes the width", "function main(): i32 { let k = 3; match (k) { 300 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", "E047"},
		{"negative pattern", "function main(): i32 { let k = 3; match (k) { -1 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", "E047"},
		{"range on unsigned", "function main(): i32 { let k = 3; match (k) { 1..5 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", "E035"},
		{"range on signed", "function main(): i32 { let k = 3; match (k) { 1..5 => print(\"y\"), _ => print(\"n\") } let e: i64 = k; return 0; }\n", ""},
		{"binding is the first use", "function main(): i32 { let k = 3; match (k) { 3 => print(\"y\"), n => { let z: u8 = n; } } let e: u64 = k; return 0; }\n", ""},
		{"binding shares the width", "function main(): i32 { let k = 3; match (k) { 3 => print(\"y\"), n => { let z: u16 = n; } } let f: u8 = k; return 0; }\n", "E003"},
		{"at binding", "function main(): i32 { let k = 250; match (k) { n @ 250 => { let z: u8 = n; }, _ => print(\"n\") } return 0; }\n", ""},
		{"wide pattern fixes an i64", "function main(): i32 { let k = 3; match (k) { 3000000000 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", "E003"},
		{"unused local is an i32", "function main(): i32 { let k = 3; match (k) { 3000000000 => print(\"y\"), _ => print(\"n\") } return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer literal local shares the width of the literal locals that its
// initializer reads, also through the arms of an if or a match.
func TestIntegerLiteralLocalSharesItsInitWidth(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"copy", "function main(): i32 { let k = 3; let j = k; let e: u8 = k; let w: u16 = j; return 0; }\n", ""},
		{"arithmetic", "function main(): i32 { let k = 3; let r = k + 1; let e: u8 = k; let w: u16 = r; return 0; }\n", ""},
		{"if arm", "function main(): i32 { let k = 3; let r = if (true) { 10 } else { k + 1 }; let e: u8 = k; let w: u16 = r; return 0; }\n", ""},
		{"match arm", "function main(): i32 { let k = 3; let r = match (1) { 1 => 10, _ => k }; let e: u8 = k; let w: u16 = r; return 0; }\n", ""},
		{"narrow read", "function main(): i32 { let k = 3; let r = k + 1; let e: u16 = k; let w: u8 = r; return 0; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
