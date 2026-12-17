package parser

import (
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

// parseFaults returns the parse errors of src as "line:col: message".
func parseFaults(t *testing.T, src string) []string {
	t.Helper()
	_, err := Parse(src)
	errs, ok := err.(diag.Errors)
	if !ok {
		t.Fatalf("err = %v, want parse errors", err)
	}
	var got []string
	for _, e := range errs {
		pe, ok := e.(*Error)
		if !ok {
			t.Fatalf("error %v is not a parse error", e)
		}
		got = append(got, pe.Pos.String()+": "+pe.Msg)
	}
	return got
}

func wantFaults(t *testing.T, src string, want []string) {
	t.Helper()
	got := parseFaults(t, src)
	if len(got) != len(want) {
		t.Fatalf("errors = %q, want %q", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("errors = %q, want %q", got, want)
		}
	}
}

// A fault in an item of a trait or impl body is the one fault of that item.
// The parse continues at the next item of the same body.
func TestTraitAndImplItemRecovery(t *testing.T) {
	const traitT = "struct A { }\ntrait T { function f(self: Self): i32; }\n"
	const main = "function main(): i32 { return 0; }\n"
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"trait-token", "trait T { function f(self: Self): i32; 42 }\n" + main,
			[]string{"1:40: unexpected token in a trait body: expected `function`, `type` or `const`"}},
		{"impl-token", traitT + "impl T for A { 42 function f(self: A): i32 { return 1; } }\n" + main,
			[]string{"3:16: unexpected token in an impl body: expected `function`, `type` or `const`"}},
		{"next-item-parses", traitT + "impl T for A { function f(self: A): i32 { return 1; } 42 function g(self: A): i32 { return @; } }\n",
			[]string{"3:55: unexpected token in an impl body: expected `function`, `type` or `const`", `3:92: expected an expression, got "@"`}},
		{"pub-impl-method", traitT + "impl T for A { pub function f(self: A): i32 { return 1; } }\n" + main,
			[]string{"3:16: unexpected token in an impl body: expected `function`, `type` or `const`"}},
		{"attribute-on-const", traitT + "impl T for A { @inline const N: i32 = 1; function f(self: A): i32 { return 1; } }\n" + main,
			[]string{"3:24: unexpected token in an impl body: expected `function`, `type` or `const`"}},
		{"trait-signature-at-close", "trait T { function f(self: Self): i32 }\n" + main + "function g(): i32 { return @; }\n",
			[]string{`1:39: expected ";", got "}"`, `3:28: expected an expression, got "@"`}},
		{"trait-signature-before-item", "trait T { function f(self: Self): i32 return 1; function g(self: Self): i32; }\n" + main,
			[]string{`1:39: expected ";", got "return"`}},
		{"impl-method-without-brace", traitT + "impl T for A { function f(self: A): i32 return 1; }\n" + main,
			[]string{`3:41: expected "{", got "return"`}},
		{"impl-without-brace", traitT + "impl T for A\nfunction f(self: A): i32 { return 1; }\n" + main,
			[]string{`4:1: expected "{", got "function"`}},
		{"trait-parameter-default", "trait T { function f(self: Self, x: i32 = @): i32 { return x; } }\n" + main,
			[]string{`1:41: expected ")", got "="`}},
		{"default-body-fault-once", "struct A { }\nstruct B { }\ntrait T { function f(self: Self): i32 { return @; } }\nimpl T for A { }\nimpl T for B { }\n" + main,
			[]string{`3:48: expected an expression, got "@"`}},
		{"default-const-fault-once", "trait T { const N: i32 = @; }\nstruct A { }\nstruct B { }\nimpl T for A { }\nimpl T for B { }\n" + main,
			[]string{`1:26: expected an expression, got "@"`}},
		{"associated-type-keyword", "trait T { type match; function f(self: Self): i32; }\n" + main,
			[]string{"1:16: malformed associated type declaration: its name could not be read (a keyword such as `type` or `match` cannot be a name)"}},
		{"associated-binding-without-name", traitT + "impl T for A { type = i32; function f(self: A): i32 { return 1; } }\n" + main,
			[]string{"3:21: malformed associated type binding: its name could not be read (a keyword such as `type` or `match` cannot be a name)"}},
		{"impl-method-without-body", traitT + "impl T for A { function f(self: A): i32; }\n" + main,
			[]string{`3:16: impl method "f" has no body (only @import functions may omit a body)`}},
		{"inherent-impl-skips-body", "struct S { a: i32 }\nimpl S {\n  function get(self): i32 return self.a;\n}\n" + main,
			[]string{"2:6: `impl S` needs a trait, as in `impl cmp.Eq for S`; declare a method as `function (self: S) name(…)` and a constructor as a plain function"}},
		{"trait-type-parameter-skips-body", "trait U[X Y] { function f(self: Self): i32; }\n" + main,
			[]string{`1:11: expected "]", got "Y"`}},
		{"trait-const-parameter-skips-body", "trait U[const N: usize] { function f(self: Self): i32; }\n" + main,
			[]string{`1:18: const parameter N has type i32, got "usize"`}},
		{"trait-supertrait-skips-body", "trait U: { function f(self: Self): i32; }\n" + main,
			[]string{`1:10: expected a name, got "{"`}},
		{"trait-name-skips-body", "trait { function f(self: Self): i32; }\n" + main,
			[]string{`1:7: expected a name, got "{"`}},
		{"impl-type-skips-body", traitT + "impl T for { function f(self: A): i32 { return 1; } }\n" + main,
			[]string{`3:12: expected a type, got "{"`}},
		{"impl-type-parameter-skips-body", traitT + "impl[X Y] T for A { function f(self: A): i32 { return 1; } }\n" + main,
			[]string{`3:8: expected "]", got "Y"`}},
		{"fault-after-a-skipped-body", traitT + "impl T for { function f(self: A): i32 { return 1; } }\n" + "function g(): i32 { return @; }\n",
			[]string{`3:12: expected a type, got "{"`, `4:28: expected an expression, got "@"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantFaults(t, tc.src, tc.want) })
	}
}

// A function has a body unless an attribute says otherwise, and a fault in
// its signature is the one fault of the declaration.
func TestFunctionBodyFaults(t *testing.T) {
	const main = "function main(): i32 { return 0; }\n"
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"no-body", "function f(): void;\nfunction main(): i32 { f(); return 0; }\n",
			[]string{`1:1: function "f" has no body (only @import functions may omit a body)`}},
		{"local-no-body", "function main(): i32 { function g(): i32; return 0; }\n",
			[]string{`1:24: function "g" has no body (only @import functions may omit a body)`}},
		{"import-with-body", "@import(\"env\", \"f\")\nfunction f(): i32 { return 1; }\n" + main,
			[]string{"2:1: @import function \"f\" must be body-less (end with `;`)"}},
		{"export-without-body", "@export(\"env\", \"f\")\nfunction f(): i32;\n" + main,
			[]string{`2:1: @export function "f" must have a body`}},
		{"import-signature-fault", "@import(\"env\", \"f\")\nfunction f(x): i32;\n" + main,
			[]string{`2:13: expected ":", got ")"`}},
		{"import-body-fault", "@import(\"env\", \"f\")\nfunction f(): i32 { return @; }\n" + main,
			[]string{`2:28: expected an expression, got "@"`, "2:1: @import function \"f\" must be body-less (end with `;`)"}},
		{"signature-then-declaration", "function f(x): i32\n" + main,
			[]string{`1:13: expected ":", got ")"`}},
		{"signature-then-statement", "function f(x: i32, y): i32 return 1;\n" + main,
			[]string{`1:21: expected ":", got ")"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantFaults(t, tc.src, tc.want) })
	}
}
