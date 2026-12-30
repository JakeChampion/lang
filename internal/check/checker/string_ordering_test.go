package checker

import (
	"strings"
	"testing"
)

func TestStringOrderingAccepted(t *testing.T) {
	for _, src := range []string{
		`function f(): bool { return "abc" < "abd"; }`,
		`function f(): bool { return "abc" <= "abd"; }`,
		`function f(): bool { return "abc" > "abd"; }`,
		`function f(): bool { return "abc" >= "abd"; }`,
		`function f(s: string): bool { return s < "abd"; }`,
		`function f(v: str): bool { return v < "abd"; }`,
		`function f(v: str, s: string): bool { return v < s; }`,
		`function f(v: str, s: string): bool { return s < v; }`,
		`function f(a: str, b: str): bool { return a >= b; }`,
	} {
		if err := checkSource(t, src); err != nil {
			t.Errorf("%q: unexpected error: %v", src, err)
		}
	}
}

func TestStringOrderingMixedOperandsRejected(t *testing.T) {
	for _, src := range []string{
		`function f(): bool { return "abc" < 1; }`,
		`function f(): bool { return 1 < "abc"; }`,
		`function f(): bool { return "abc" < 1.5; }`,
		`function f(): bool { return "abc" < true; }`,
	} {
		err := checkSource(t, src)
		if err == nil {
			t.Errorf("%q: expected an error, got nil", src)
			continue
		}
		if !strings.Contains(err.Error(), `operator "<" requires`) {
			t.Errorf("%q: error %q is not the operand diagnostic", src, err.Error())
		}
	}
}

func TestStringNonOrderingOperatorsRejected(t *testing.T) {
	for _, src := range []string{
		`function f(): i32 { return "a" - "b"; }`,
		`function f(): i32 { return "a" * "b"; }`,
		`function f(): i32 { return "a" & "b"; }`,
		`function f(): i32 { return "a" << "b"; }`,
	} {
		if err := checkSource(t, src); err == nil {
			t.Errorf("%q: expected an error, got nil", src)
		}
	}
}
