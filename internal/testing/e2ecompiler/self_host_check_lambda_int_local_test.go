package e2ecompiler

import "testing"

const lambdaLocalPrelude = `import "std/option";
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function app[T](f: () => T): T { f() }
function pick[T](a: T, b: T): T { a }
function main(): i32 {
  `

// An integer literal local does not become a float, also when a lambda returns
// it at the float place of a generic call.
func TestSelfHostCheckLambdaKeepsIntegerLocalAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, lambdaLocalPrelude, "\n  return 0;\n}\n", []string{
		`let n = 5; let q: Option[f64] = Some("a").map((v: string) => n);`,
		`let n = 5; let q: Option[f32] = Some("a").map((v: string) => n + 1);`,
		`let n = 5; let q: f64 = app(() => n);`,
		`let n = 5; let q: f32 = -app(() => n);`,
		`let n = 5; let q: f32 = app(() => n + 1);`,
		`let n = 5; let q: f32 = app(() => { let k = 5; k });`,
		`let n = 5; let q: f32 = two(Some(3), () => n);`,
		`let n = 5; let q: f32 = two(Some(3), () => n); let k: i32 = n / 3;`,
		`let n = 5; let q: f32 = two(Some(n), () => n);`,
		`let n = 5; let q: f32 = two(None, () => n);`,
		`let n = 5; let q: f32 = two(Some(n), () => 4);`,
		`let n: i32 = 5; let q: f32 = two(Some(n), () => 4);`,
		`let n = 5; let q: f32 = Some(3).unwrap_or_else(() => n);`,
		`let n = 5; let q: f64 = Some(3.5).unwrap_or_else(() => n);`,
		`let n = 5; let q: u8 = Some(3.5).unwrap_or_else(() => n);`,
		`let n = 5; let q: string = Some(3.5).unwrap_or_else(() => n);`,
		`let n = 5; let q = Some(3.5).unwrap_or_else(() => n);`,
		`let n = 5; let q: f32 = Some("a").map_or(3, (v: string) => n);`,
		`let n = 5; let q: f32 = pick(3, n);`,
		`let n = 5; let q: f32 = pick(n, 3);`,
		`let n = 5; let q: f32 = pick(n, 2.5);`,
		`let n = 5; let q: f32 = Some(3).unwrap_or(n);`,
		`let n = 5; let q: f32 = Some(n).unwrap_or(3);`,
		`let o = Some(5); let q: f32 = o.unwrap_or(3);`,
		`let q: Option[(u8, i32)] = Some("a").map((v: string) => { let k = 5; let m: i32 = k; (k, m) });`,
	})
}

// A later use of the result of a method gives its type to the literal local
// that the lambda argument returns.
func TestSelfHostCheckLambdaLocalFollowsLaterUseAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, lambdaLocalPrelude, "\n  return 0;\n}\n", []string{
		`let n = 4; let q = Some(3).unwrap_or_else(() => n); let p: u8 = q;`,
		`let n = 4; let q = Some(3).unwrap_or_else(() => n); let p: u8 = n;`,
		`let n = 4; let q = Some(3).unwrap_or_else(() => n); let p: i64 = q; let r: u8 = n;`,
		`let n = 4; let q = Some(3).unwrap_or_else(() => n + 1); let p: u8 = q;`,
		`let n = 4; let q = Some(n).unwrap_or_else(() => n); let p: u8 = q;`,
		`let n = 4; let o = Some(3); let q = o.unwrap_or_else(() => n); let p: u8 = q;`,
		`let n = 300; let q = Some(3).unwrap_or_else(() => n); let p: u8 = q;`,
	})
}

// An integer literal local in a float array literal has its E034, and the
// destination gives no second error. A generic call that returns the type of the
// local is such an element too.
func TestSelfHostCheckIntegerLocalInFloatArrayAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, lambdaLocalPrelude, "\n  return 0;\n}\n", []string{
		`let n = 5; let q: f32[] = [1, n];`,
		`let n = 5; let q: f32[] = [-1, n];`,
		`let n = 5; let q: f32[] = [1.5, n];`,
		`let n = 5; let q: f32[] = [1, 2.5, n];`,
		`let n = 5; let q: f32[][] = [[1, n]];`,
		`let n = 5; let q: f32[] = [n, 1];`,
		`let n = 5; let q: f32[] = [1, pick(n, n)];`,
		`let n = 5; let q: f32[] = [1, app(() => n)];`,
		`let n = 5; let q: f32[] = [1.5, two(None, () => n)];`,
		`let n: i32 = 5; let q: f32[] = [1, n];`,
		`let n: i32 = 5; let q: f32[] = [1, app(() => n)];`,
	})
}
