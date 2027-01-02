package checker

import (
	"strings"
	"testing"
)

func TestDestinationGivesGenericCall(t *testing.T) {
	const prelude = `enum Maybe[T] { Just(T), Nil }
function id[T](x: T): T { return x; }
function (o: Maybe[T]) or_else(f: () => T): T { return match (o) { Just(v) => v, Nil => f() }; }
function run(n: u8, k: u16): () {
  `
	for _, tc := range []struct{ name, src, want string }{
		{"a tuple beside a narrower one", "let a: (u16, u16)[] = [(id(5), 1), (n, n)];", ""},
		{"a narrower tuple first", "let a: (u16, u16)[] = [(n, n), (k, k), (n, 1)];", ""},
		{"a tuple local keeps its type", "let p = (n, n); let a: (u16, u16)[] = [p, (k, k)];", "array element: expected"},
		{"no destination", "let a = [(n, n), (k, k)];", "array element: expected"},
		{"an integral argument at a float", "let a: f64[] = [id(7 % 2)];", `variable "a": expected f64[], got i32[]`},
		{"a receiver keeps its type", "let q: u8 = Just(3.5).or_else(() => 2.5);", `variable "q": expected u8, got f64`},
		{"a later use types an enum in an array", "let a = id([Nil]); let b: Maybe[u8][] = a;", ""},
		{"a later use types an enum in a tuple", `let a = id((Nil, "a")); let b: (Maybe[u8], string) = a;`, ""},
		{"a later use types two enums", "let a = id((Nil, Nil)); let b: (Maybe[u8], Maybe[string]) = a;", ""},
		{"a later use types an enum in an enum", "let a = id(Just(Nil)); let b: Maybe[Maybe[u8]] = a;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := prelude + tc.src + "\n}\nfunction main(): i32 { run(1, 2); return 0; }\n"
			err := checkSource(t, src)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
