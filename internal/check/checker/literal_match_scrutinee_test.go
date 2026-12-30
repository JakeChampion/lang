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
		{"range on unsigned", "function main(): i32 { let k = 3; match (k) { 1..5 => print(\"y\"), _ => print(\"n\") } let e: u8 = k; return 0; }\n", ""},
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

// A literal in a part of a pattern takes the width that the literal local
// of the scrutinee gets from a later use.
func TestLiteralPatternPartTakesTheWidthOfItsLocal(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"payload", "function main(): i32 { let o = Some(3); let r = match (o) { Some(300) => 1, _ => 0 }; let e: Option[u8] = o; return r; }\n", "E047"},
		{"payload that fits", "function main(): i32 { let o = Some(3); let r = match (o) { Some(200) => 1, _ => 0 }; let e: Option[u8] = o; return r; }\n", ""},
		{"payload range bound", "function main(): i32 { let o = Some(3); let r = match (o) { Some(1..=300) => 1, _ => 0 }; let e: Option[u8] = o; return r; }\n", "E047"},
		{"tuple element", "function main(): i32 { let t = (3, 4); let r = match (t) { (300, _) => 1, _ => 0 }; let d: (u8, u8) = t; return r; }\n", "E047"},
		{"negative tuple element", "function main(): i32 { let t = (3, 4); let r = match (t) { (-1, _) => 1, _ => 0 }; let d: (u8, u8) = t; return r; }\n", "E047"},
		{"nested tuple element", "function main(): i32 { let t = (3, (4, 5)); let r = match (t) { (_, (_, 300)) => 1, _ => 0 }; let d: (u8, (u8, u8)) = t; return r; }\n", "E047"},
		{"tuple in a payload", "function main(): i32 { let o = Some((3, 4)); let r = match (o) { Some((300, _)) => 1, _ => 0 }; let e: Option[(u8, u8)] = o; return r; }\n", "E047"},
		{"payload in a tuple", "function main(): i32 { let t = (3, Some(4)); let r = match (t) { (_, Some(300)) => 1, _ => 0 }; let d: (u8, Option[u8]) = t; return r; }\n", "E047"},
		{"struct field", "struct Box[T] { v: T, n: i32 }\nfunction main(): i32 { let b = Box { v: 3, n: 1 }; let r = match (b) { Box { v: 300, n: _ } => 1, _ => 0 }; let c: Box[u8] = b; return r; }\n", "E047"},
		{"user enum", "enum Tree[T] { Leaf(T), Pair(T, T), Nil }\nfunction main(): i32 { let tr = Pair(3, 4); let r = match (tr) { Pair(_, 300) => 1, _ => 0 }; let c: Tree[u8] = tr; return r; }\n", "E047"},
		{"if let", "function main(): i32 { let o = Some(3); if let Some(300) = o { return 1; } let e: Option[u8] = o; return 0; }\n", "E047"},
		{"let else", "function main(): i32 { let o = Some(3); let Some(300) = o else { return 1; }; let e: Option[u8] = o; return 0; }\n", "E047"},
		{"call fixes the width", "function take(o: Option[u8]): i32 { return 1; }\nfunction main(): i32 { let o = Some(3); let r = match (o) { Some(300) => 1, _ => 0 }; return r + take(o); }\n", "E047"},
		{"tuple of a local", "function main(): i32 { let a = 3; let r = match ((a, 1)) { (300, _) => 1, _ => 0 }; let c: u8 = a; return r; }\n", "E047"},
		{"element of an array", "function main(): i32 { let os = [Some(3)]; let r = match (os[0]) { Some(300) => 1, _ => 0 }; let c: Option[u8][] = os; return r; }\n", "E047"},
		{"wide payload on an i64", "function main(): i32 { let o = Some(3); let r = match (o) { Some(5000000000) => 1, _ => 0 }; let e: Option[i64] = o; return r; }\n", ""},
		{"default width", "function main(): i32 { let t = (3, 4); let r = match (t) { (300, _) => 1, _ => 0 }; return r; }\n", ""},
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

// A name in a struct pattern reads its literal field, so the literal takes the
// type of the first use of the name.
func TestStructPatternNameReadsItsLiteralField(t *testing.T) {
	const box = "struct Box[T] { v: T }\n"
	for _, test := range []struct {
		name, src, codes string
	}{
		{"literal takes u8", "function main(): i32 { match (Box { v: 3 }) { Box { v: a } => { let r: u8 = a + 5u8; } } return 0; }\n", ""},
		{"literal does not fit", "function main(): i32 { match (Box { v: 300 }) { Box { v: a } => { let r: u8 = a + 5u8; } } return 0; }\n", "E047"},
		{"local does not fit", "function main(): i32 { let t = Box { v: 300 }; match (t) { Box { v: a } => { let r: u8 = a + 5u8; } } return 0; }\n", "E047"},
		{"value match does not fit", "function main(): i32 { let r: u8 = match (Box { v: 300 }) { Box { v: a } => a + 5u8 }; return 0; }\n", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, box+test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
