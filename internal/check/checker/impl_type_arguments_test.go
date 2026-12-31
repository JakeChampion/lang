package checker

import "testing"

const twoImplsHead = `trait Conv[T] { function conv(v: T): Self; }
struct A { n: i32 }
struct B { n: i32 }
enum E { OfA(A), OfB(B) }
impl Conv[A] for E { function conv(v: A): Self { return OfA(v); } }
impl Conv[B] for E { function conv(v: B): Self { return OfB(v); } }
`

func TestOneTraitWithTwoTypeArgumentsIsAccepted(t *testing.T) {
	for name, body := range map[string]string{
		"declared":      "return 0;",
		"first-impl":    "match E.conv(A { n: 1 }) { OfA(a) => { return a.n - 1; }, OfB(_) => { return 1; } }",
		"second-impl":   "match E.conv(B { n: 1 }) { OfB(b) => { return b.n - 1; }, OfA(_) => { return 1; } }",
		"bound-binding": "let b = B { n: 2 }; match E.conv(b) { OfB(v) => { return v.n - 2; }, OfA(_) => { return 1; } }",
	} {
		t.Run(name, func(t *testing.T) {
			if errs := checkErrors(t, twoImplsHead+"function main(): i32 { "+body+" }\n"); len(errs) != 0 {
				t.Fatalf("got %v, want no error", errs)
			}
		})
	}
}

func TestArgumentOfNoImplIsRefused(t *testing.T) {
	errs := checkErrors(t, twoImplsHead+"function main(): i32 { let _ = E.conv(3); return 0; }\n")
	if len(errs) != 1 || errs[0].ErrCode != "E038" {
		t.Fatalf("got %v, want one E038", errs)
	}
}
