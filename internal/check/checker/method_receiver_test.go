package checker

import (
	"strings"
	"testing"
)

func TestMethodReceiverCheckedOnce(t *testing.T) {
	const decls = `import "core/cmp";
struct P { n: i32 }
function (self: P) get(): i32 { return self.n; }
function (self: P) to_string(): string { return "p"; }
impl cmp.Display for P {}
function mk(a: i32): P { return P { n: a }; }
`
	cases := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "nested f-string",
			src:  `function main(): i32 { let s = f"x{f"y{qqq}"}"; return 0; }`,
			want: 1,
		},
		{
			name: "single-level f-string",
			src:  `function main(): i32 { let s = f"x{qqq}"; return 0; }`,
			want: 1,
		},
		{
			name: "resolved method on an erroring receiver",
			src:  decls + `function main(): i32 { return mk(qqq).get(); }`,
			want: 1,
		},
		{
			name: "unresolved method on an erroring receiver",
			src:  decls + `function main(): i32 { return mk(qqq).nosuch(); }`,
			want: 1,
		},
		{
			name: "method chain on an erroring receiver",
			src:  decls + `function main(): i32 { return mk(qqq).get().to_string().len(); }`,
			want: 1,
		},
		{
			name: "two undefined identifiers in one receiver",
			src:  decls + `function main(): i32 { return mk(qqq + rrr).get(); }`,
			want: 2,
		},
		{
			name: "field access on an erroring target",
			src:  decls + `function main(): i32 { return mk(qqq).n; }`,
			want: 1,
		},
		{
			name: "display spine wraps a print argument",
			src:  decls + `function main(): i32 { print(mk(qqq)); return 0; }`,
			want: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, tc.src)
			if err == nil {
				t.Fatal("expected an undefined-identifier error, got none")
			}
			n := 0
			for _, e := range flattenErrors(err) {
				if strings.Contains(e.Error(), "cannot find") {
					n++
				}
			}
			if n != tc.want {
				t.Errorf("got %d undefined-identifier errors, want %d:\n%v", n, tc.want, err)
			}
		})
	}
}

func TestMethodReceiverNamesACallerTypeParameter(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) has(): boolean { return true; }\n" +
		"function (self: Box[T]) get(): T { return self.v; }\n" +
		"function (self: Box[T]) put(v: T): Box[T] { return Box { v: v }; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"method without a type parameter use", "function f[T](x: T): boolean { let b = Box { v: (1, x) }; return b.has(); }", ""},
		{"result names the type parameter", "function f[T](x: T): T { let b: Box[(i32, T)] = Box { v: (1, x) }; return b.get().1; }", ""},
		{"argument names the type parameter", "function f[T](x: T): T { let b: Box[(i32, T)] = Box { v: (1, x) }; return b.put((2, x)).v.1; }", ""},
		{"argument of the wrong type", "function f[T](x: T): T { let b: Box[(i32, T)] = Box { v: (1, x) }; return b.put(x).v.1; }", "E038"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+test.body+"\nfunction main(): void { }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestMethodReceiverNestsATypeParameter(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) get(): T { return self.v; }\n" +
		"function (self: Box[Box[T]]) inner(): Box[T] { return self.v; }\n" +
		"enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\n" +
		"function (self: Opt[Opt[T]]) flat(): Opt[T] { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return Opt.None; } } }\n" +
		"struct Pair[A, B] { a: A, b: B }\n" +
		"function (self: Pair[T, i32]) first(): T { return self.a; }\n" +
		"function (self: Pair[T, i32]) with_first[U](u: U): Pair[U, i32] { return Pair { a: u, b: self.b }; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct receiver of a struct", "let b: Box[Box[i32]] = Box { v: Box { v: 5 } }; let x: i32 = b.inner().get();", ""},
		{"enum receiver of an enum", "let o: Opt[Opt[i32]] = Opt.Some(Opt.Some(5)); let x: i32 = o.flat().or_else(1);", ""},
		{"receiver with a written argument", "let p: Pair[string, i32] = Pair { a: \"x\", b: 1 }; let s: string = p.first();", ""},
		{"own type parameter beside a written argument", "let p: Pair[string, i32] = Pair { a: \"x\", b: 1 }; let q = p.with_first(true); let f: boolean = q.first();", ""},
		{"result of the wrong type", "let b: Box[Box[i32]] = Box { v: Box { v: 5 } }; let g: Box[Box[i32]] = b.inner();", "E003"},
		{"receiver that does not fit", "let b: Box[i32] = Box { v: 5 }; let g = b.inner();", "E043"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): void { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLiteralReceiverOfANestedReceiverFollowsTheCall(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[Box[T]]) inner(): Box[T] { return self.v; }\n" +
		"enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[Opt[T]]) flat(): Opt[T] { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return Opt.None; } } }\n" +
		"struct Pair[A, B] { a: A, b: B }\n" +
		"function (self: Pair[T, i32]) first(): T { return self.a; }\n" +
		"struct Wrap[P] { p: P }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"receiver with a fixed argument", "let r = Pair { a: 250, b: 1 }; let x: u8 = r.first();", ""},
		{"struct receiver of a struct", "let b = Box { v: Box { v: 250 } }; let x: Box[u8] = b.inner();", ""},
		{"enum receiver of an enum", "let o = Opt.Some(Opt.Some(250)); let f: Opt[u8] = o.flat();", ""},
		{"field receiver", "let w = Wrap { p: Pair { a: 200, b: 1 } }; let x: u8 = w.p.first();", ""},
		{"tuple element receiver", "let t = (Pair { a: 7, b: 2 }, 1); let y: i64 = t.0.first();", ""},
		{"fixed argument that does not fit", "let r = Pair { a: 300, b: 1 }; let x: u8 = r.first();", "E047"},
		{"nested part that does not fit", "let b = Box { v: Box { v: 300 } }; let x: Box[u8] = b.inner();", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): void { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
