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
// typed value (#20406).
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
		`let x = [row([text("a")]).wide(), mine("b")];`,
		`let t = row([text("a")]).wide(); let x = [t, mine("b")];`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, body := range []string{
		`let t = text("b").wide();`,
		`let x = [text("a").wide(), text("b").wide()];`,
		`let t = text("b").wide(); let x = [5, t];`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "could not infer type parameter M for text") {
			t.Errorf("%s: want E040 for text, got: %v", body, err)
		}
	}
}

// A generic call whose type parameters only open values bind is an open
// value too, at any depth. A typed value beside it in a join settles it, in
// a generic argument or in place. An argument that binds the parameter makes
// the call a typed value (#20601).
func TestNestedOpenCallTakesPartInAJoin(t *testing.T) {
	decls := `enum Msg { A, B } struct El[M] { tap: Option[M] }
function text[M](s: string): El[M] { return El { tap: None }; }
function icon(m: Msg): El[Msg] { return El { tap: Some(m) }; }
function (e: El[M]) wide(): El[M] { return e; }
function row[M](kids: El[M][]): El[M] { return kids[0]; }
function column[M](kids: El[M][]): El[M] { return kids[0]; }
function same[T](x: T): T { return x; }
function first[M](kids: M[]): M { return kids[0]; }
`
	const cover = `let cover = icon(Msg.A); let k = 1; `
	for _, body := range []string{
		`let r = row([column([text("c")]), cover]);`,
		`let r = row([row([row([text("c")])]), cover]);`,
		`let arr = [column([text("c")]), cover];`,
		`let arr = [cover, row([row([text("c")])])];`,
		`let arr = [column([text("c")]).wide(), cover];`,
		`let v = if (k > 0) { column([text("c")]) } else { cover };`,
		`let v = match (k) { 1 => cover, _ => column([text("c")]) };`,
		`let arr = [column([text("c"), cover]), icon(Msg.B)];`,
		`let e = first([same(text("c")), cover]);`,
		`let e = first([cover, same(column([text("c")]))]);`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+cover+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, body := range []string{
		`let arr = [column([text("c")])];`,
		`let arr = [column([text("c")]), text("d")];`,
		`let arr = [column([text("c")]).wide(), row([text("d")])];`,
		`let e = first([same(text("c"))]);`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+cover+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "could not infer type parameter M for text") {
			t.Errorf("%s: want E040 for text, got: %v", body, err)
		}
	}
}

// A typed element settles the open value beside it, so a bad element of the
// join has the only diagnostic. Without a typed element that fits, the open
// value keeps its E040 (#20651).
func TestABadElementBesideASettledOpenValueHasTheOnlyDiagnostic(t *testing.T) {
	decls := `function text[M](s: string): Option[M] { return None; }
function first[M](xs: Option[M][]): Option[M] { return xs[0]; }
`
	for _, tc := range []struct {
		body string
		want []string
		e040 bool
	}{
		{`let y = first([text("c"), Some(true), 5]);`, []string{"expected Option[boolean], got i32"}, false},
		{`let o: Option[boolean] = Some(true); let y = first([text("c"), o, 5]);`, []string{"expected Option[boolean], got i32"}, false},
		{`let y = first([text("c"), 5]);`, []string{"expected Option[M], got i32"}, true},
		{`let y = first([text("c"), true, 5]);`, []string{"expected Option[M], got boolean", "expected Option[M], got i32"}, true},
	} {
		err := checkSource(t, decls+`function main(): i32 { `+tc.body+` return 0; }`)
		if err == nil {
			t.Errorf("%s: want an error", tc.body)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: want %q, got: %v", tc.body, w, err)
			}
		}
		if got := strings.Contains(err.Error(), "could not infer type parameter M for text"); got != tc.e040 {
			t.Errorf("%s: E040 for text = %v, want %v; got: %v", tc.body, got, tc.e040, err)
		}
	}
}

// A literal does not settle an open generic call beside it, at any join. Such
// a literal is a number literal tree. It is also a tuple, array, variant or
// struct literal that holds one at a type parameter of its type. A value whose type
// is fixed settles the call (#20659).
func TestALiteralDoesNotSettleAnOpenCallAtAnyJoin(t *testing.T) {
	decls := `struct Box[T] { v: T }
function text[M](s: string): Option[M] { return None; }
function first[M](xs: Option[M][]): Option[M] { return xs[0]; }
function boxed[U](): Box[U] { return boxed(); }
function pair[U](): (U, U) { return pair(); }
`
	for _, body := range []string{
		`let a = [text("a"), Some(1)];`,
		`let a = [Some(1), text("a")];`,
		`let a = if (true) { text("a") } else { Some(1) };`,
		`let k = 1; let a = match (k) { 1 => Some(1), _ => text("a") };`,
		`let a = [boxed(), Box { v: 1 }];`,
		`let a = [pair(), (1, 2)];`,
		`let a = text("a"); a = Some(1);`,
		`let a = first([text("a"), Some(1)]);`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), "could not infer type parameter") {
			t.Errorf("%s: want one E040, got: %v", body, err)
		}
	}
	for _, body := range []string{
		`let a = [text("a"), Some(true)];`,
		`let x: i32 = 3; let a = if (true) { text("a") } else { Some(x) };`,
		`let a = [text("a"), Some(1 as u8)];`,
		`let a = text("a"); a = Some(true);`,
		`let a = text("a"); a = Some(1); let b: Option[u8] = a;`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	// A typed element settles the open call, and each literal beside it that
	// does not fit has an E034.
	for _, tc := range []struct {
		body  string
		count int
	}{
		{`let a = first([text("a"), Some(1), Some(true)]);`, 1},
		{`let a = first([text("a"), Some(1), Some(true), Some(2)]);`, 2},
		{`let a = first([Some(1), text("a"), Some(true)]);`, 1},
	} {
		err := checkSource(t, decls+`function main(): i32 { `+tc.body+` return 0; }`)
		if err == nil || diagCount(err) != tc.count || strings.Count(err.Error(), "array element: expected Option[boolean], got Option[i32]") != tc.count {
			t.Errorf("%s: want %d E034 at the literals, got: %v", tc.body, tc.count, err)
		}
	}
}

// A value if or match whose results are all number literals is a literal, so
// it does not settle an open call beside it (#20749).
func TestAValueMatchOfLiteralsDoesNotSettleAnOpenCall(t *testing.T) {
	decls := "function mk[T](): T { return mk(); }\n"
	for _, body := range []string{
		`let a = [mk(), match (1) { 1 => 1.5, _ => 2.5 }];`,
		`let a = [mk(), match (1) { 1 => { 1.5 }, _ => 2.5 }];`,
		`let a = [mk(), match (1) { 1 => 1.5, _ => 2 }];`,
		`let a = [mk(), -match (1) { 1 => 1.5, _ => 2.5 }];`,
		`let a = [mk(), match (1) { 1 => 1.5, _ => 2.5 } + 1.0];`,
		`let a = [mk(), if (true) { let z = 1; 1.5 } else { 2.5 }];`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if errCodes(err) != "E040" || diagCount(err) != 1 {
			t.Errorf("%s: want one E040, got: %v", body, err)
		}
	}
	if err := checkSource(t, decls+`function main(): i32 { let a: f32[] = [match (1) { 1 => 1.5, _ => 2.5 }, 1.0]; return 0; }`); err != nil {
		t.Errorf("a typed destination settles the match: %v", err)
	}
}

// A value with a type error has no type, so it does not settle an open call
// beside it. The open call keeps its E040 (#20671).
func TestABadValueDoesNotSettleAnOpenCall(t *testing.T) {
	decls := `struct Box[T] { v: T }
function text[M](s: string): Option[M] { return None; }
function first[M](xs: Option[M][]): Option[M] { return xs[0]; }
function boxed[U](): Box[U] { return boxed(); }
function mk[T](): T { return mk(); }
`
	for _, body := range []string{
		`let a = first([text("a"), Some(1 + 2.5)]);`,
		`let a = [text("a"), Some(1 + 2.5)];`,
		`let a = text("a"); a = Some(1 + 2.5);`,
		`let a = [boxed(), Box { v: 1 + 2.5 }];`,
		`let a = [mk(), [1 + 2.5]];`,
		`let a = first([text("a"), Some(true + 1)]);`,
		`let a = [boxed(), Box { v: true + 1 }];`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if codes := errCodes(err); codes != "E040,E009" && codes != "E009,E040" {
			t.Errorf("%s: want one E040 and one E009, got: %v", body, err)
		}
	}
	// An operator with an integer and a float literal has no type and is not
	// a literal tree. Option[_] settles mk.
	for _, body := range []string{
		`let w: boolean = 1 + 2.5;`,
		`let a = [mk(), Some(-1 * 2.5)];`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); errCodes(err) != "E009" {
			t.Errorf("%s: want only the E009, got: %v", body, err)
		}
	}
}

// A destination settles an open call in a tuple argument, as it does in an
// array argument (#20693).
func TestADestinationSettlesAnOpenCallInATupleArgument(t *testing.T) {
	decls := `function text[M](s: string): Option[M] { return None; }
function pair[T](p: (T, T)): T { return p.0; }
`
	for _, body := range []string{
		`let y: Option[u8] = pair((text("c"), Some(1)));`,
		`let y: Option[u8] = pair((Some(1), text("c")));`,
		`let y: Option[u8] = pair((text("c"), text("d")));`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, body := range []string{
		`let y = pair((text("c"), Some(1)));`,
		`let y = pair((text("c"), text("d")));`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "could not infer type parameter") {
			t.Errorf("%s: want E040, got: %v", body, err)
		}
	}
	err := checkSource(t, decls+`function main(): i32 { let y: Option[u8] = pair((Some(1), Some(300))); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
		t.Errorf("want the E047 of 300 at u8, got: %v", err)
	}
}

func TestADestinationHintKeepsATypedElementOfAnArrayArgument(t *testing.T) {
	decls := "function mx[T](xs: T[]): T { return xs[0]; }\n"
	for _, body := range []string{
		`let y: Option[u8] = mx([Some(1 as i32)]);`,
		`let y: Option[u8] = mx([Some(1), Some(2 as i32)]);`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), `variable "y": expected Option[u8], got Option[i32]`) || strings.Contains(err.Error(), "array element") {
			t.Errorf("%s: want only the E003 of y, got: %v", body, err)
		}
	}
	for _, body := range []string{
		`let a: Option[u8][] = [Some(1 as i32)];`,
		`let y: Option[u8] = mx([Some(1 as u8), Some(2 as i32)]);`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "array element: expected Option[u8], got Option[i32]") {
			t.Errorf("%s: want E034, got: %v", body, err)
		}
	}
	if err := checkSource(t, decls+`function main(): i32 { let y: Option[u8] = mx([Some(1), None]); return 0; }`); err != nil {
		t.Errorf("a destination settles the literal payload: %v", err)
	}
}

// A read of a literal local, or of a part of one, is a literal at a join
// until a use before it settles that part. A read of a part of a composite
// literal is a literal too.
func TestAReadOfALiteralLocalDoesNotSettleAnOpenCall(t *testing.T) {
	decls := "struct Box[T] { v: T }\nfunction mk[T](): T { return mk(); }\n"
	for _, body := range []string{
		`let t = (1, 2); let a = [mk(), t];`,
		`let xs = [1, 2]; let a = [mk(), xs];`,
		`let b = Box { v: 1 }; let a = [mk(), b];`,
		`let o = Some(1); let a = [mk(), o];`,
		`let t = ((1, 2), 3); let a = [mk(), t.0];`,
		`let a = [mk(), (1, 2).0];`,
		`let a = [mk(), [1, 2][0]];`,
		`let t = (1, 2); let a = [mk(), t.0]; let y: u8 = t.0;`,
		`let t = (1, 2); let y: u8 = t.0; let a = [mk(), t];`,
	} {
		err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`)
		if errCodes(err) != "E040" || diagCount(err) != 1 {
			t.Errorf("%s: want one E040, got: %v", body, err)
		}
	}
	for _, body := range []string{
		`let t = (1, 2); let y: u8 = t.0; let a = [mk(), t.0];`,
		`let xs = [1, 2]; let y: u8[] = xs; let a = [mk(), xs[0]];`,
		`let t = (1, 2); let y: (u8, u8) = t; let a = [mk(), t];`,
	} {
		if err := checkSource(t, decls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}
