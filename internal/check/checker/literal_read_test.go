package checker

import "testing"

func TestReadOfLiteralComparesItsPartWithTheDeclaredType(t *testing.T) {
	const head = `struct Box[T] { v: T }
function wrap[T](v: T): Box[T] { return Box { v: v }; }
function main(): i32 { `
	for _, c := range []struct{ let, code string }{
		{`let r: Box[i64] = (wrap(5000000000), 1).0;`, ""},
		{`let r: Box[i64] = [wrap(5)][0];`, ""},
		{`let r: i64[] = ([5i32], 1).0;`, ""},
		{`let r: Option[string] = (None, 1).0;`, ""},
		{`let r: string[] = ([], 1).0;`, ""},
		{`let r: string[] = ([1], 2).0;`, "E003"},
		{`let r: string[] = [[1]][0];`, "E003"},
		{`let r: bool[] = ([1.5], 2).0;`, "E003"},
		{`let r: Option[string] = [Some(1)][0];`, "E003"},
		{`let r: Box[string] = (wrap(1), 2).0;`, "E003"},
	} {
		err := checkSource(t, head+c.let+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.let, got, c.code, err)
		}
	}
}

func TestReadOfALiteralUnderAnOperatorTakesTheDeclaredType(t *testing.T) {
	const head = `function main(): i32 { let c = args().len() > 5; let k: i32 = 2; let x = 1; `
	for _, c := range []struct{ let, code string }{
		{`let z: f64 = [[2, 3][0] + 1][0];`, ""},
		{`let z: f64 = [-[2, 3][0]][0];`, ""},
		{`let z: f64 = -[-[2, 3][0]][0];`, ""},
		{`let z: f64 = [-[-[2, 3][0]][0]][0];`, ""},
		{`let z: f64 = [-[2, 3][0] + 1][0];`, ""},
		{`let z: f64 = ([2, 3][0] + 1, 4).0;`, ""},
		{`let z: f64 = [[2, 3][0] * 2][0] + 1;`, ""},
		{`let z: f64 = [if c { -[2, 3][0] } else { [4][0] + 1 }][0];`, ""},
		{`let z: f64 = [if c { [2, 3][0] } else { 5 }][0];`, ""},
		{`let z: u8 = [-[-[2, 3][0]][0]][0];`, ""},
		{`let z: i64 = [[[2, 3][0] % 2][0]][0];`, ""},
		{`let z: f64 = [[[2, 3][0] % 2][0]][0];`, "E003"},
		{`let z: f64 = ([2, 3][0] % 2, 1).0;`, "E003"},
		{`let z: f64 = [if c { [2, 3][0] % 2 } else { 5 }][0];`, "E003"},
		{`let z: f64 = [-[k][0]][0];`, "E003"},
		{`let z: f64 = [-[-[k, 3][0]][0]][0];`, "E003"},
		{`let z: f64 = [-[x][0]][0];`, "E003"},
		{`let z: f64 = [[2, 3][0] + 1.5][0];`, "E009"},
		{`let z: u8 = [[300, 3][0]][0];`, "E047"},
	} {
		err := checkSource(t, head+c.let+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.let, got, c.code, err)
		}
	}
}
