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
