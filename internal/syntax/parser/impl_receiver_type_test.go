package parser

import (
	"strings"
	"testing"
)

func TestImplMethodReceiverOfAnotherTypeRejected(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"another-struct", `trait Show { function (self: Self) show(): string; }
struct P { x: i32 }
struct Q { y: string }
impl Show for P { function (self: Q) show(): string { return "q"; } }`,
			`4:29: the receiver of impl method "show" has type Q, not the type P of its impl block: write the receiver type as Self`},
		{"another-instance", `trait Size { function (self: Self) size(): i32; }
struct Box[T] { v: T }
impl[T] Size for Box[T] { function (own b: Box[i32]) size(): i32 { return 1; } }`,
			`the receiver of impl method "size" has type Box[i32], not the type Box[T] of its impl block: write the receiver type as Self`},
		{"array-of-self", `trait Size { function (self: Self) size(): i32; }
struct P { x: i32 }
impl Size for P { function (self: Self[]) size(): i32 { return 1; } }`,
			`the receiver of impl method "size" has type P[], not the type P of its impl block: write the receiver type as Self`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want %q, got: %v", tc.want, err)
			}
		})
	}
}

func TestImplMethodReceiverSpellings(t *testing.T) {
	src := `trait Size { function (self: Self) size(): i32; function (self: Self) twice(): i32; }
struct Box[T] { v: T }
impl[T] Size for Box[T] {
  function (self: Self) size(): i32 { return 1; }
  function (own b: Box[T]) twice(): i32 { return 2; }
}`
	if _, err := Parse(src); err != nil {
		t.Fatalf("Self and the impl type are the two receiver spellings: %v", err)
	}
}
