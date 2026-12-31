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

const boundHead = twoImplsHead + `struct C { n: i32 }
function to[S, T: Conv[S]](v: S): T { return T.conv(v); }
`

func TestBoundFindsEachImplOfOneTrait(t *testing.T) {
	for _, arg := range []string{"A { n: 1 }", "B { n: 1 }"} {
		src := boundHead + "function main(): i32 { let e: E = to(" + arg + "); match e { OfA(a) => { return a.n; }, OfB(b) => { return b.n; } } }\n"
		if errs := checkErrors(t, src); len(errs) != 0 {
			t.Fatalf("to(%s): got %v, want no error", arg, errs)
		}
	}
}

func TestBoundThatNoImplMeetsIsE021(t *testing.T) {
	src := boundHead + "function main(): i32 { let e: E = to(C { n: 1 }); match e { OfA(a) => { return a.n; }, OfB(b) => { return b.n; } } }\n"
	errs := checkErrors(t, src)
	if len(errs) != 1 || errs[0].ErrCode != "E021" {
		t.Fatalf("got %v, want one E021", errs)
	}
}
