package parser

import (
	"strings"
	"testing"
)

func TestImplMethodReceiverMustBeTheImplType(t *testing.T) {
	const prelude = "struct P { x: i32 }\nstruct Q { y: i32 }\nstruct B[T] { v: T }\ntrait T { function (self: Self) get(): i32; }\n"
	for _, tc := range []struct{ name, src, want string }{
		{"another-struct", `impl T for P { function (self: Q) get(): i32 { return 0; } }`, "receiver of type Q, but the impl is for P"},
		{"another-instance", `impl T for B[i32] { function (self: B[i64]) get(): i32 { return 0; } }`, "receiver of type B[i64], but the impl is for B[i32]"},
		{"another-type-parameter", `impl[U] T for B[U] { function (self: B[i32]) get(): i32 { return 0; } }`, "receiver of type B[i32], but the impl is for B[U]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(prelude + tc.src)
			if err == nil {
				t.Fatalf("a receiver of another type must be refused, got no error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error should name both types, got: %v", err)
			}
		})
	}
	for _, tc := range []struct{ name, src string }{
		{"self", `impl T for P { function (self: Self) get(): i32 { return self.x; } }`},
		{"impl-type", `impl T for P { function (self: P) get(): i32 { return self.x; } }`},
		{"generic-impl-type", `impl[U] T for B[U] { function (self: B[U]) get(): i32 { return 0; } }`},
		{"instance-impl-type", `impl T for B[i32] { function (self: B[i32]) get(): i32 { return self.v; } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(prelude + tc.src); err != nil {
				t.Errorf("should parse: %v", err)
			}
		})
	}
}
