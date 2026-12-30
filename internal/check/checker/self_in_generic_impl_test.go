package checker

import "testing"

func TestSelfNamesTheTypeOfAGenericImpl(t *testing.T) {
	const decls = `trait A { const N: i32; function unit(): i32; function (self: Self) n(): i32; }
struct G[T] { v: T }
`
	cases := []struct{ name, src string }{
		{"constant", decls + `impl[T] A for G[T] { const N: i32 = 4; function unit(): i32 { return 1; } function (self: Self) n(): i32 { return Self.N; } }
function main(): i32 { return G { v: 1 }.n(); }`},
		{"constant_in_an_associated_function", decls + `impl[T] A for G[T] { const N: i32 = 4; function unit(): i32 { return Self.N; } function (self: Self) n(): i32 { return Self.unit(); } }
function main(): i32 { return G { v: 1 }.n(); }`},
		{"constant_in_a_lambda", decls + `impl[T] A for G[T] { const N: i32 = 4; function unit(): i32 { return 1; } function (self: Self) n(): i32 { let f = (k: i32) => k * Self.N; return f(2); } }
function main(): i32 { return G { v: 1 }.n(); }`},
		{"lambda_in_a_plain_impl", `trait A { const N: i32; function (self: Self) n(): i32; }
struct P { v: i32 }
impl A for P { const N: i32 = 4; function (self: Self) n(): i32 { let f = (k: i32) => k * Self.N; return f(2); } }
function main(): i32 { return P { v: 1 }.n(); }`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := checkSrc(t, c.src); got != "" {
				t.Errorf("want no diagnostic, got:\n%s", got)
			}
		})
	}
}
