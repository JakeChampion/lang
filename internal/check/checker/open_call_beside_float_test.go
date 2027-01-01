package checker

import (
	"strings"
	"testing"
)

func TestOpenCallBesideAFloatTakesTheFloat(t *testing.T) {
	const prelude = `struct P[T] { v: T, k: i64 }
function idt[T](a: T): T { return a; }
function pr[T](a: T, b: T): T { return a; }
function half(x: f32): f32 { return x / 2.0; }
`
	good := []string{
		`let b = pr(idt(2), 2.5) == 2.0;`,
		`let b = pr(2.5, idt(2)) == 2.0;`,
		`let b = 2.0 == pr(idt(2), 2.5);`,
		`let b = pr(idt(2), 2.5) < 3.0;`,
		`if pr(idt(2), 2.5) == 2.0 { return 1; }`,
		`let z = idt(pr(idt(2), 2.5));`,
		`let z = idt(idt(pr(idt(2), 2.5)));`,
		`let z = pr(pr(idt(2), 2.5), 3.5);`,
		`let z = idt(-pr(idt(2), 2.5));`,
		`let p = P { v: pr([idt(2)], [2.5])[0], k: 1 };`,
		`let z = idt((pr([idt(2)], [2.5])[0], 1));`,
		`let z = idt((pr([2], [2.5])[0], 1));`,
		`let z = idt(pr([idt(2)], [2.5])[0]);`,
		`let x: f32 = 1.5; let b = pr(idt(2), 2.5) == x;`,
		`let x: f32 = 1.5; let b = x == pr(idt(2), 2.5);`,
		`let z = half(pr(idt(2), 2.5));`,
		`let z = idt(pr(idt(2), 2.5)); let w: f32 = z;`,
		`let p: P[f32] = P { v: pr(idt(2), 2.5), k: 1 };`,
		`let b = [pr(idt(2), 2.5), 1.0][0] == 1.0;`,
		`let b = [pr(idt(2), 2.5), 1.0][0] < 1.0;`,
		`let b = 1.0 == [pr(idt(2), 2.5), 1.0][0];`,
		`let b = (pr(idt(2), 2.5), 1).0 == 2.0;`,
		`let x = 2.5; let b = [pr(idt(2), x), 1.0][0] == 1.0; let w: f32 = x;`,
	}
	for _, body := range good {
		if err := checkSource(t, prelude+"function main(): i32 { "+body+" return 0; }"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	bad := []struct{ body, want string }{
		{`let b = pr(idt(2), 3) == 2.0;`, "cannot compare i32 with f64"},
		{`let n = 2; let b = pr(idt(n), 2.5) == 2.0;`, `argument 2 to "pr": expected i32, got f64`},
		{`let x: i32 = 1; let b = pr(idt(x), 2.5) == 2.0;`, `argument 2 to "pr": expected i32, got f64`},
		{`let z = pr(2, 2.5) + 1;`, `operator "+" requires float, got i32`},
		{`let b = [1, 2][0] == 2.0;`, "cannot compare i32 with f64"},
	}
	for _, c := range bad {
		err := checkSource(t, prelude+"function main(): i32 { "+c.body+" return 0; }")
		if err == nil {
			t.Errorf("%s: accepted", c.body)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}

// An integer parameter of the outer call settles the inner call, so only the
// float literal has a fault.
func TestCallUnderAnIntegerParameterKeepsItsIntegerLiterals(t *testing.T) {
	const prelude = `function idt[T](a: T): T { return a; }
function pr[T](a: T, b: T): T { return b; }
`
	for _, c := range []struct{ body, want, not string }{
		{`let f: u8 = idt(pr(1, 2.5));`, `argument 2 to "pr": expected u8, got f64`, `argument 1 to "pr"`},
		{`let f: u8 = pr(1, pr(2.5, 1));`, `argument 1 to "pr": expected u8, got f64`, `argument 2 to "pr"`},
	} {
		err := checkSource(t, prelude+"function main(): i32 { "+c.body+" return 0; }")
		if err == nil {
			t.Errorf("%s: accepted", c.body)
			continue
		}
		if !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), c.not) {
			t.Errorf("%s: got %v, want only %q", c.body, err, c.want)
		}
	}
}

// A branch beside a float reads an integer literal local as a float, also
// through a generic call or a read. An array element and an argument do not.
func TestBranchBesideAFloatReadsALiteralLocalAsAFloat(t *testing.T) {
	const prelude = `function idt[T](a: T): T { return a; }
function pr[T](a: T, b: T): T { return a; }
`
	good := []string{
		`let n = 7; let t = if c { idt(n) } else { 2.5 }; let u: f64 = t;`,
		`let n = 7; let t = if c { idt(n) + 1 } else { 2.5 }; let u: f64 = t;`,
		`let n = 7; let t = if c { pr(n, 3) } else { 2.5 }; let m: u8 = n;`,
		`let n = 7; let t = if c { [n, 3][0] } else { 2.5 }; let u: f64 = t;`,
		`let n = 7; let t = if c { (idt(n), 1) } else { (2.5, 1) }; let u: (f64, i32) = t;`,
		`let n = 7; let t = if c { (if c { n } else { 3 }) + 1 } else { 2.5 }; let u: f64 = t;`,
		`let n = 7; let t = if c { -(match c { true => n, false => 3 }) } else { 2.5 }; let u: f64 = t;`,
		`let n = 7; let t: f32 = if c { n } else { 2.5 };`,
		`let n = 7; let t: f32 = if c { idt(n) + 1 } else { 2.5 };`,
	}
	for _, body := range good {
		if err := checkSource(t, prelude+"function f(c: bool): () { "+body+" }"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	bad := []struct{ body, want string }{
		{`let n: i32 = 7; let t = if c { idt(n) } else { 2.5 };`, "if-expression branches differ: i32 vs f64"},
		{`let n = 7; let t = if c { [idt(n)] } else { [2.5] };`, "if-expression branches differ: i32[] vs f64[]"},
		{`let n = 7; let t = [idt(n), 2.5];`, "array element: expected i32, got f64"},
		{`let n = 7; let t = pr(idt(n), 2.5);`, `argument 2 to "pr": expected i32, got f64`},
		{`let n = 7; let t = if c { idt(n) % 2 } else { 2.5 };`, "if-expression branches differ: i32 vs f64"},
	}
	for _, b := range bad {
		err := checkSource(t, prelude+"function f(c: bool): () { "+b.body+" }")
		if err == nil || !strings.Contains(err.Error(), b.want) {
			t.Errorf("%s: got %v, want %q", b.body, err, b.want)
		}
	}
}
