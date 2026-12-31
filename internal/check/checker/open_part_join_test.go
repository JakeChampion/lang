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
