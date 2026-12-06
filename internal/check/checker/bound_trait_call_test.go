package checker

import "testing"

func TestBoundDefaultMethodTypeArguments(t *testing.T) {
	for _, tc := range []struct{ name, body, codes string }{
		{"inferred", `let x: Option[string] = c.wrap("ok"); return 0;`, ""},
		{"written", `let x: Option[string] = c.wrap[string]("ok"); return 0;`, ""},
		{"argument", `let x = c.wrap[string](2); return 0;`, "E038"},
		{"arity", `let x = c.wrap[string, i32](2); return 0;`, "E040,E038"},
		{"result", `let x: string = c.wrap(2); return 0;`, "E003"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, `trait Cfg { function (self: Self) wrap[U](x: U): Option[U] { return Some(x); } }
function f[P: Cfg](c: P): i32 { `+tc.body+` }
function main(): i32 { return 0; }`)
			if got := errCodes(err); got != tc.codes {
				t.Fatalf("codes %q, want %q: %v", got, tc.codes, err)
			}
		})
	}
	err := checkSource(t, `trait Cfg { function (self: Self) keep[U](x: U): Self { return self; } }
function f[P: Cfg](c: P): string { return c.keep(2); }
function main(): i32 { return 0; }`)
	if got := errCodes(err); got != "E002" {
		t.Fatalf("enclosing type parameter was rebound: %q: %v", got, err)
	}
}

func TestBoundEnumTraitArgument(t *testing.T) {
	const decls = `trait Make[E] { function make(n: i32): Result[Self, E]; }
enum Problem { Empty }
struct Product { v: i32 }
impl Make[Problem] for Product {
	function make(n: i32): Result[Product, Problem] { if (n < 0) { return Err(Empty); } return Ok(Product { v: n }); }
}
`
	for _, tc := range []struct{ name, src, codes string }{
		{"function bound", decls + `function build[T: Make[Problem]](n: i32): Result[T, Problem] { return T.make(n); }
function main(): i32 { let r: Result[Product, Problem] = build[Product](1); return 0; }`, ""},
		{"method bound", decls + `trait Maker { function (self: Self) run[T: Make[Problem]](n: i32): Result[T, Problem] { return T.make(n); } }
struct M {}
impl Maker for M {}
function main(): i32 { let m = M {}; let r: Result[Product, Problem] = m.run(1); return 0; }`, ""},
		{"wrong argument", decls + `enum Other { Bad }
function build[T: Make[Other]](n: i32): i32 { return 0; }
function main(): i32 { return build[Product](1); }`, "E021"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errCodes(checkSource(t, tc.src)); got != tc.codes {
				t.Fatalf("codes %q, want %q", got, tc.codes)
			}
		})
	}
}

func TestMethodTypeArgumentUserType(t *testing.T) {
	const decls = `struct P { v: i32 }
struct M { fs: ((i32) => i32)[] }
function (self: M) id[T](x: T): T { return x; }
`
	for _, tc := range []struct{ name, main, codes string }{
		{"user type", `function main(): i32 { let m = M { fs: [] }; let a = m.id[P](P { v: 3 }); return a.v; }`, ""},
		{"wrong argument", `function main(): i32 { let m = M { fs: [] }; let a = m.id[P](3); return 0; }`, "E038"},
		{"index by a value", `function main(): i32 { let m = M { fs: [] }; let k = 0; return m.fs[k](1); }`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errCodes(checkSource(t, decls+tc.main)); got != tc.codes {
				t.Fatalf("codes %q, want %q", got, tc.codes)
			}
		})
	}
}

func TestBoundAssociatedFunctionTypeArguments(t *testing.T) {
	const decls = `trait Value { function make(): Self; }
trait Factory {
  function choose[T: Value](a: T, b: T): T { return a; }
  function empty[T: Value](): T { return T.make(); }
}
struct P {}
impl Value for P { function make(): P { return P {}; } }
`
	for _, tc := range []struct{ name, body, codes string }{
		{"conflicting arguments", "let x = F.choose(P {}, 1);", "E038"},
		{"unsatisfied bound", "let x = F.choose(1, 1);", "E021"},
		{"missing result context", "let x = F.empty();", "E040"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := decls + "function run[F: Factory](): i32 { " + tc.body + " return 0; }\nfunction main(): i32 { return 0; }"
			if err := checkSource(t, src); errCodes(err) != tc.codes {
				t.Fatalf("want %s, got %v", tc.codes, err)
			}
		})
	}
}
