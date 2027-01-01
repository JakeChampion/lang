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

// A read of an array literal that holds a literal local gives the local and
// the literals beside it the declared type.
func TestReadBesideALiteralLocalTakesTheDeclaredType(t *testing.T) {
	const head = `struct Box[T] { v: T }
function main(): i32 { `
	for _, c := range []struct{ let, code string }{
		{`let t = [3]; let z: u64 = [t, [5]][1][0]; let q: u64[] = t;`, ""},
		{`let t = [3]; let z: u64 = [t, [5000000000]][1][0]; let q: u64[] = t;`, ""},
		{`let t = [3]; let z: u64 = [[5000000000], t][1][0];`, ""},
		{`let t = [3]; let z: u64[] = [t, [5000000000]][1];`, ""},
		{`let t = (3, 1); let z: u64 = [t, (5, 1)][1].0; let q: (u64, u8) = t;`, ""},
		{`let t = Box { v: 3 }; let z: Box[u64] = [t, Box { v: 5 }][1];`, ""},
		{`let t = [3.5]; let z: f32 = [t, [5.5]][1][0]; let q: f32[] = t;`, ""},
		{`let t = [3]; let z = [t, [5000000000]][1][0]; let q: i64 = z;`, ""},
		{`let t = Box { v: 3 }; let z = [t, Box { v: 5000000000 }][1].v; let q: i64 = t.v;`, ""},
		{`let t = [3]; let f = () => [t, [5000000000]][1][0]; let q: i64 = f(); let r: i64[] = t;`, ""},
		{`let t = 3; let f = () => t + 5000000000; let q: i64 = f(); let r: i64 = t;`, ""},
		{`let t = 3; let f = () => t + 5; let q: u64 = f(); let r: u64 = t;`, ""},
		{`let t = 3; let f = () => t + 5000000000; let q: u64 = f();`, "E003"},
		{`let t = [3]; let z: u64 = { let k = 1; t }[0]; let q: u64[] = t;`, ""},
		{`let t = Box { v: 3 }; let z: u64 = { let k = 1; t }.v; let q: u64 = t.v;`, ""},
		{`let z: u64 = { let t = (3, 1); t }.0;`, ""},
		{`let t = [3]; let z: u64 = { let k = 1; t }[0]; let q: u8 = t[0];`, "E003"},
		{`let t = [3]; let z: u64 = [t, [5]][1][0]; let q: i64[] = t;`, "E003"},
		{`let t = [3]; let z: f64 = [t, [5]][1][0];`, "E003"},
		{`let t = [3.5]; let z: u8 = [t, [5.5]][1][0];`, "E003"},
		{`let t = [3]; let z: u8 = [t, [300]][1][0];`, "E047"},
		{`let t = [300]; let z: u8 = [t, [3]][1][0];`, "E047"},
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

// A read through two composite literals, and a read of a float literal local,
// give the local the declared type.
func TestReadOfALiteralLocalSettlesTheLocal(t *testing.T) {
	const head = `struct Two[T] { a: T, b: T }
function main(): i32 { let x = 1; let f = 2.5; `
	for _, c := range []struct{ let, code string }{
		{`let r: i64 = ((x + 1, 2).0, 1).0; let y: i64 = x;`, ""},
		{`let r: i64 = ((x + 1, 2).0, 1).0; let y: i32 = x;`, "E003"},
		{`let r: i64 = (([x][0], 2).0, 1).0; let y: i32 = x;`, "E003"},
		{`let r: f32 = (-f, 2).0; let y: f64 = f;`, ""},
		{`let r: f32 = ((-f * 2.0, 2).0, 1).0;`, ""},
		{`let r: f32 = Two { a: -f, b: 1.5 }.a;`, ""},
		{`let r: f32 = (f % 2.0, 1).0;`, "E009"},
		{`let r: i32 = (f, 2).0;`, "E003"},
		{`let r: f32 = ((x, 2).0, 1).0;`, "E003"},
	} {
		err := checkSource(t, head+c.let+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.let, got, c.code, err)
		}
	}
}

func TestReceiverBesideALiteralLocalTakesTheDeclaredType(t *testing.T) {
	const head = `struct Box[T] { v: T }
function (b: Box[T]) got(): T { return b.v; }
function main(): i32 { `
	for _, c := range []struct{ let, code string }{
		{`let t = Box { v: 3 }; let z: u64 = [t, Box { v: 5000000000 }][1].got(); let q: u64 = t.v;`, ""},
		{`let t = Box { v: 3 }; let z: u64 = 1 + [t, Box { v: 18000000000000000000 }][1].got();`, ""},
		{`let t = Box { v: 3 }; let z = [t, Box { v: 5000000000 }][1].got(); let q: i64 = t.v; let r: i64 = z;`, ""},
		{`let t = [3]; let z = [t, [5000000000]][1].len(); let q: i64[] = t;`, ""},
		{`let t = Box { v: 3 }; let z = [t, Box { v: 18000000000000000000 }][1].got();`, "E047"},
		{`let t = Box { v: 3 }; let z: u8 = [t, Box { v: 300 }][1].got();`, "E047"},
		{`let t = Box { v: 3 }; let z = [t, Box { v: 5000000000 }][1].got(); let q: u64 = z;`, "E003"},
	} {
		err := checkSource(t, head+c.let+` return 0; }`)
		if got := firstErrCode(err); got != c.code {
			t.Errorf("%s: code = %q, want %q: %v", c.let, got, c.code, err)
		}
	}
}
