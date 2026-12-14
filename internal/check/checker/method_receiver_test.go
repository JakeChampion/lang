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
