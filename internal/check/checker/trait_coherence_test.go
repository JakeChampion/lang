package checker

import (
	"strings"
	"testing"
)

func wantE021Contains(t *testing.T, name, src, substr string) {
	t.Helper()
	err := checkSource(t, src)
	if err == nil {
		t.Fatalf("%s: expected a conformance error, got none", name)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Errorf("%s: expected error containing %q, got: %v", name, substr, err)
	}
}

func TestTraitEnumReturnConforms(t *testing.T) {
	wantOK(t, "borrowed enum-return method", `enum E { A(i32), B }
trait T { function (self: Self) f(): E; }
impl T for E { function (self: Self) f(): E { match (self) { A(x) => { return A(x + 1); }, B => { return B; } } } }`)

	wantOK(t, "consuming enum-return method (own self)", `enum List { Cons(i32, List), Nil }
trait Mapper { function (own self: Self) inc(): List; }
impl Mapper for List { function (own self: Self) inc(): List { match (self) { Cons(h, t) => { return Cons(h + 1, t.inc()); }, Nil => { return Nil; } } } }`)

	wantOK(t, "enum nested in tuple result", `enum E { A(i32), B }
trait T { function (self: Self) f(): (E, i32); }
impl T for E { function (self: Self) f(): (E, i32) { return (B, 0); } }`)
}

func TestTraitOwnershipMustMatch(t *testing.T) {
	wantOK(t, "own == own", `enum L { C(i32, L), N }
trait M { function (own self: Self) f(): L; }
impl M for L { function (own self: Self) f(): L { match (self) { C(h, t) => { return C(h, t.f()); }, N => { return N; } } } }`)

	wantE021Contains(t, "trait borrows, impl consumes", `enum L { C(i32, L), N }
trait M { function (self: Self) f(): L; }
impl M for L { function (own self: Self) f(): L { match (self) { C(h, t) => { return C(h, t.f()); }, N => { return N; } } } }`, "must not take `own`")

	wantE021Contains(t, "trait consumes, impl borrows", `enum L { C(i32, L), N }
trait M { function (own self: Self) f(): L; }
impl M for L { function (self: Self) f(): L { match (self) { C(h, t) => { return C(h, t.f()); }, N => { return N; } } } }`, "must take `own`")
}
