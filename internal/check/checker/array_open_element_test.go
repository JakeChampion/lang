package checker

import (
	"strings"
	"testing"
)

// An array element whose type parameter nothing infers yet takes the type of
// a known element, as the self-hosted checker does.
func TestArrayOpenElementTakesTheKnownType(t *testing.T) {
	decls := `enum Msg { Go, Stop } struct El[M] { tap: Option[M] }
function text[M](s: string): El[M] { return El { tap: None }; }
function button(m: Msg): El[Msg] { return El { tap: Some(m) }; }
function row[M](kids: El[M][]): El[M] { return kids[0]; }
`
	for _, body := range []string{
		`let t = row([button(Go), row([text("a"), text("b")])]);`,
		`let t = row([row([text("a"), text("b")]), button(Go)]);`,
		`let t = row([button(Go), text("a"), row([text("b")])]); let k: El[Msg][] = [t];`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	// A type parameter of the function that holds the array is a type of its
	// own, not an open one.
	err := checkSource(t, decls+`function both[M](e: El[M]): i32 { let t = [e, button(Go)]; return 0; } function main(): i32 { return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "array element: expected El[M], got El[Msg]") {
		t.Errorf("a type parameter in scope must not take the known type; got: %v", err)
	}
}

// A method chain on an open generic call takes part in a join as the call
// itself does, in place or named. A chain that its argument settles is a
// typed value. A chain on a call that holds an open call is not settled by
// a typed sibling (#20406).
func TestMethodChainOnAnOpenCallTakesPartInAJoin(t *testing.T) {
	decls := `enum Msg { A, B } struct El[M] { tap: Option[M] }
function space[M](): El[M] { return El { tap: None }; }
function text[M](s: string): El[M] { return El { tap: None }; }
function mine(s: string): El[i32] { return El { tap: Some(1) }; }
function icon(m: Msg): El[Msg] { return El { tap: Some(m) }; }
function (e: El[M]) on_tap(m: M): El[M] { return El { tap: Some(m) }; }
function (e: El[M]) wide(): El[M] { return e; }
function row[M](kids: El[M][]): El[M] { return kids[0]; }
function first[M](kids: M[]): M { return kids[0]; }
`
	for _, body := range []string{
		`let d = [text("t").wide(), icon(Msg.A)];`,
		`let h = [mine("a"), text("b").wide()];`,
		`let h = [mine("a"), text("b").wide().wide()];`,
		`let a = first([mine("a"), text("b").wide()]);`,
		`let b = first([mine("a"), text("b")]);`,
		`let t = text("b").wide(); let r = row([mine("a"), t]);`,
		`let t = text("b").wide(); let arr = [mine("a"), t];`,
		`let t = text("b").wide(); let a = first([mine("a"), t]);`,
		`let e = row([space(), text("t").on_tap(Msg.B)]);`,
		`let f = [space(), text("t").on_tap(Msg.B)];`,
		`let t = text("t").on_tap(Msg.B);`,
		`let r = row([row([text("a")]).wide(), mine("b")]);`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, body := range []string{
		`let t = text("b").wide();`,
		`let x = [text("a").wide(), text("b").wide()];`,
		`let t = text("b").wide(); let x = [5, t];`,
		`let x = [row([text("a")]).wide(), mine("b")];`,
		`let t = row([text("a")]).wide(); let x = [t, mine("b")];`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "could not infer type parameter M for text") {
			t.Errorf("%s: want E040 for text, got: %v", body, err)
		}
	}
}
