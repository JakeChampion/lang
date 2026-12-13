package checker

import "testing"

// A generic call that returns its type parameter shares one width with its
// literal arguments, the literal locals among them, and a local that holds it.
func TestGenericLiteralCallSharesItsFirstUse(t *testing.T) {
	const id = "function id[T](v: T): T { return v; }\n"
	for _, test := range []struct {
		name, src, codes string
	}{
		{"local of the call", id + "function main(): i32 { let y = id(1); let z: u8 = y; return 0; }\n", ""},
		{"argument settles first", id + "function main(): i32 { let x = 1; let y = id(x); let d: u8 = x; let e: u8 = y; return 0; }\n", ""},
		{"call settles the argument", id + "function main(): i32 { let x = 300; let y = id(x); let z: u8 = y; return 0; }\n", "E047"},
		{"argument fixed twice", id + "function main(): i32 { let x = 1; let y = id(x); let w: i64 = x; let z: u8 = y; return 0; }\n", "E003"},
		{"float local", id + "function main(): i32 { let x = 0.1; let y = id(x); let z: f32 = y; let w: f32 = x; return 0; }\n", ""},
		{"float local fixed twice", id + "function main(): i32 { let x = 0.1; let y = id(x); let z: f64 = y; let w: f32 = x; return 0; }\n", "E003"},
		{"float literal", id + "function main(): i32 { let y = id(0.1); let z: f32 = y; return 0; }\n", ""},
		{"receiver leaves it open", id + "function main(): i32 { let x = 1; print(id(x).to_string()); let d: u8 = x; return 0; }\n", ""},
		{"float receiver leaves it open", id + "function main(): i32 { let m = 0.1; print(id(m).to_string()); let n: f32 = m; return 0; }\n", ""},
		{"nested call", id + "function main(): i32 { let x = 1; let y = id(id(x)); let z: u8 = y; let w: u8 = x; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A generic call that returns a struct, an enum, an array or a tuple of its
// type parameter shares one width with its literal arguments and the local
// that holds it.
func TestGenericLiteralCallPartSharesItsFirstUse(t *testing.T) {
	const fns = "struct Box[T] { v: T }\n" +
		"function boxed[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function wrap[T](v: T): Option[T] { return Some(v); }\n" +
		"function two[T](v: T): (T, T) { return (v, v); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct field", "let x = 300; let b = boxed(x); let z: u16 = b.v;", ""},
		{"struct field takes its first use", "let x = 300; let b = boxed(x); let z: u8 = b.v;", "E047"},
		{"argument settles the struct", "let y = 1; let c = boxed(y); let d: u8 = y; let e: u8 = c.v;", ""},
		{"argument settles the struct first", "let y = 1; let c = boxed(y); let d: i64 = y; let e: u8 = c.v;", "E003"},
		{"float struct field", "let f = 0.1; let g = boxed(f); let h: f32 = g.v; let i: f32 = f;", ""},
		{"enum payload", "let n = 2; let o = wrap(n); let q: Option[u8] = o; let r: u8 = n;", ""},
		{"tuple parts are one group", "let t = two(1); let w: i64 = t.1; let v: u8 = t.0;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := fns + "function main(): i32 { " + test.body + " return 0; }\n"
			err := checkSource(t, src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
