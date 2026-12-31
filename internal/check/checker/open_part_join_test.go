package checker

import "testing"

func TestCallJoinsTheOpenPartsOfItsArguments(t *testing.T) {
	const head = `function two[T](x: T, y: T): T { return y; }
function main(): i32 { let t = `
	for _, c := range []struct{ call, code string }{
		{`two((None, "a"), (Some(true), "b"))`, ""},
		{`two((Some(true), "a"), (None, "b"))`, ""},
		{`two((None, 1), (Some("a"), 2))`, ""},
		{`two([None], [Some("a")])`, ""},
		{`two((["a"], 1), ([], 2))`, ""},
		{`two((3, 4), (5000000000, 2))`, ""},
		{`two((None, 1), (Some(true), "b"))`, "E038"},
		{`two((None, "a"), ("c", "b"))`, "E038"},
	} {
		err := checkSource(t, head+c.call+`; return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.call, got, c.code, err)
		}
	}
}

func TestIntegerLiteralIsAFloatBesideTheFloatOfAReceiver(t *testing.T) {
	const head = `function (o: Option[T]) or_give(d: T): T { return match o { Some(v) => v, None => d }; }
function main(): i32 { `
	for _, c := range []struct{ stmt, code string }{
		{`let r = Some(2.5).or_give(5);`, ""},
		{`let r: f32 = Some(2.5).or_give(5);`, ""},
		{`let o = Some(2.5); let r: f32 = o.or_give(5);`, ""},
		{`let r = Some(5).or_give(2.5);`, "E038"},
	} {
		err := checkSource(t, head+c.stmt+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.stmt, got, c.code, err)
		}
	}
}

func TestWideLiteralWidensAnOpenCompositeLocalBesideIt(t *testing.T) {
	const head = `function two[T](x: T, y: T): T { return y; }
function take(o: Option[i32]): i32 { return 0; }
function (o: Option[T]) or_give(d: T): T { return match o { Some(v) => v, None => d }; }
function main(): i32 { `
	for _, c := range []struct{ stmt, code string }{
		{`let t = [3]; let n: i64 = two(t, [5000000000])[0];`, ""},
		{`let t = [3]; let n: i64 = [t, [5000000000]][1][0];`, ""},
		{`let t = (3, 1); let n: i64 = two((5000000000, 1), t).0;`, ""},
		{`let t = Some(3); match two(t, Some(5000000000)) { Some(x) => { let n: i64 = x; }, None => {} }`, ""},
		{`let t = Some(3); let n: i64 = (if true { t } else { Some(5000000000) }).or_give(1);`, ""},
		{`let t: Option[i32] = Some(3); let u = two(t, Some(5000000000));`, "E047"},
		{`let t = Some(3); let n = take(t); let u = two(t, Some(5000000000));`, "E047"},
		{`let t = Some(3); let u = two(t, Some(5000000000)); let n = take(t);`, "E038"},
	} {
		err := checkSource(t, head+c.stmt+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.stmt, got, c.code, err)
		}
	}
}

func TestWideLiteralInNestedCallsWidensTheResultOfALambda(t *testing.T) {
	const head = `function ident[T](x: T): T { return x; }
function call[T, U](x: T, f: (T) => U): U { return f(x); }
function main(): i32 { `
	for _, stmt := range []string{
		`let n: bool = call(1, (x: i32) => ident(ident((5000000000, "b")))).0 == 5000000000;`,
		`let r = call(1, (x: i32) => ident(ident([5000000000]))); let n: i64 = r[0];`,
		`let f = (x: i32) => ident(ident((5000000000, 1))); let n: i64 = f(1).0;`,
	} {
		if err := checkSource(t, head+stmt+` return 0; }`); err != nil {
			t.Errorf("%s: %v", stmt, err)
		}
	}
}

func TestCallJoinsTheOpenPartsOfItsStructArguments(t *testing.T) {
	const head = `struct Box[T] { v: T }
function two[T](x: T, y: T): T { return y; }
function main(): i32 { `
	for _, c := range []struct{ stmt, code string }{
		{`let t = two(Box { v: None }, Box { v: Some("a") }); let n: Option[string] = t.v;`, ""},
		{`let b = Box { v: Some("a") }; let t = two(Box { v: None }, b); let n: Option[string] = t.v;`, ""},
		{`let t = two(Box { v: None }, Box { v: "a" });`, "E043"},
		{`let t = two(Box { v: Some(true) }, Box { v: Some("a") });`, "E043"},
	} {
		err := checkSource(t, head+c.stmt+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.stmt, got, c.code, err)
		}
	}
}
