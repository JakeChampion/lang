package checker

import (
	"strings"
	"testing"
)

func TestDeclarationThatNamesNoTypeIsRefused(t *testing.T) {
	const selfHint = "cannot find type \"Self\" in this scope (`Self` names a type only in a trait or an impl)"
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"enum_payload", `enum H { Has(Fooo) }
function main(): i32 { return 0; }`, []string{`cannot find type "Fooo"`}},
		{"enum_payload_parts", `enum H { Has(Fooo[]), Two(i32, Map[string, Baar]) }
function main(): i32 { return 0; }`, []string{`cannot find type "Fooo"`, `cannot find type "Baar"`}},
		{"generic_enum_payload", `enum H[U] { Has(T), No }
function main(): i32 { return 0; }`, []string{`cannot find type "T"`}},
		{"generic_struct_field", `struct P[U] { a: T }
function main(): i32 { return 0; }`, []string{`cannot find type "T"`}},
		{"trait_method_signature", `trait Tr { function (self: Self) m(x: Fooo): Baar; }
function main(): i32 { return 0; }`, []string{`cannot find type "Fooo"`, `cannot find type "Baar"`}},
		{"trait_default_method_signature", `trait Tr { function (self: Self) m(x: Fooo): i32 { return 1; } }
function main(): i32 { return 0; }`, []string{`cannot find type "Fooo"`}},
		{"self_in_a_struct_field", `struct P { a: Self }
function main(): i32 { return 0; }`, []string{selfHint}},
		{"self_in_an_enum_payload", `enum L { Nil, Cons(i32, Self) }
function main(): i32 { return 0; }`, []string{selfHint}},
		{"self_in_a_function", `function f(x: Self): i32 { return 1; }
function main(): i32 { return 0; }`, []string{selfHint}},
		{"self_in_a_method_outside_an_impl", `struct S { v: i32 }
function (s: S) m(o: Self): i32 { return 1; }
function main(): i32 { return 0; }`, []string{selfHint}},
		{"self_in_a_local", `function main(): i32 { let x: Self = 1; return 0; }`, []string{selfHint}},
		{"self_in_a_trait_and_an_impl", `trait Tr { function (self: Self) same(o: Self): Self; }
struct S { v: i32 }
impl Tr for S { function (self: Self) same(o: Self): Self { return o; } }
function main(): i32 { return 0; }`, nil},
		{"generic_declarations", `struct P[U] { a: U, b: U[] }
enum H[U] { Has(U), Both(U, Option[U]), No }
trait Tr[A] { function (self: Self) m[B](x: A, y: B): A { return x; } function (self: Self) n(x: A): A; }
function main(): i32 { return 0; }`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkSrc(t, c.src)
			if c.want == nil {
				if got != "" {
					t.Errorf("want no diagnostic, got:\n%s", got)
				}
				return
			}
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("want a diagnostic containing %q, got:\n%s", want, got)
				}
			}
		})
	}
}
