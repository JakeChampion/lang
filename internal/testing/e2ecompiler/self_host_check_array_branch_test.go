package e2ecompiler

import "testing"

// The branches of an if or a match take the array type of the place of the
// value. Branches that do not fit the place give one E031.
func TestSelfHostCheckArrayBranchAtAReturnAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "function id[T](a: T): T { a }\n", "\nfunction main(): i32 { 0 }\n", []string{
		"function r(n: i32): i64[] { if n > 0 { id([n]) } else { [n] } }",
		"function r(n: i32): i64[] { if n > 0 { [n] } else { id([n]) } }",
		"function r(n: i32): i64[] { let a: i64[] = if n > 0 { id([n]) } else { [n] }; a }",
		"function r(n: i32): i64[] { match (n) { 1 => id([n]), _ => [n] } }",
		"function r(n: i32): i64[] { if n > 0 { id([5]) } else { [n] } }",
		"function r(n: i32, m: i32[]): i64[] { if n > 0 { id([n]) } else { m } }",
		"function r(n: i32, m: i64[]): i64[] { if n > 0 { [n] } else { m } }",
		"function r(n: i32, m: i32[]): i64[] { if n > 0 { [n] } else { m } }",
		"function r(n: i32): string[] { if n > 0 { [\"a\"] } else { [n] } }",
		"function r(n: i32): string[] { if n > 0 { [n] } else { [n] } }",
		"function r(n: i32): f64[] { if n > 0 { [1.5] } else { [n] } }",
		"function r(n: i32): f64[] { if n > 0 { [1.5] } else { [2] } }",
		"function r(n: i32): u8[] { if n > 0 { [1] } else { [300] } }",
		"function r(n: i32): i64[][] { if n > 0 { [id([n])] } else { [[n]] } }",
		"function r(n: i32): i64[] { if n > 0 { id([n]) } else if n < 0 { [n, 1] } else { [] } }",
		"function r(n: i32): i64[] { let m = [1]; if n > 0 { [n] } else { m } }",
	})
}

func TestSelfHostCheckArrayBranchAtAPlaceAgreesWithGo(t *testing.T) {
	before := `struct Bx { v: i64[] }
struct Gs[T] { v: T }
enum Ev { Hit(i64[]), No }
enum Gv[T] { Put(T, i32), Nil }
enum Tw[T] { Two(T, i64[]), Nx }
function id[T](a: T): T { a }
function gt[T](a: T, b: T): T { a }
function take(a: i64[]): i32 { 0 }
function look(a: [i64]): i32 { 0 }
function own_(own a: i64[]): i32 { 0 }
function take2(e: Ev): i32 { 0 }
function take3(e: Option[i64[]]): i32 { 0 }
function for_(n: i32, a: i64[]): i64[] { a }
function (self: i64[]) tk(a: i64[]): i32 { 0 }
function r(n: i32, m: i32[], w: i64[]): i32 { `
	linesAgreeWithGo(t, before, " 0 }\nfunction main(): i32 { 0 }\n", []string{
		"let a: i64[] = if n > 0 { [n] } else { m };",
		"let a: i64[] = match (n) { 1 => [n], _ => m };",
		"let a: i64[] = []; a = if n > 0 { [n] } else { m };",
		"take(if n > 0 { [n] } else { m });",
		"take(if n > 0 { id([n]) } else { m });",
		"take(if n > 0 { id([n]) } else { [n] });",
		"take(if n > 0 { [n] } else { w });",
		"take(match (n) { 1 => [n], _ => m });",
		"take(match (n) { 1 => [n], _ => w });",
		"gt([1i64], if n > 0 { [n] } else { m });",
		"let b = Bx { v: if n > 0 { [n] } else { m } };",
		"let b = Bx { v: if n > 0 { [n] } else { w } };",
		"let b: (i64[], i32) = (if n > 0 { [n] } else { m }, 1);",
		"let b: i64[][] = [if n > 0 { [n] } else { m }];",
		"let b: i64[][] = [if n > 0 { [n] } else { w }];",
		"let b: Option[i64[]] = Some(if n > 0 { [n] } else { m });",
		"let b: Option[i64[]] = Some(if n > 0 { [n] } else { w });",
		"let a: string = if n > 0 { \"a\" } else { m };",
		"let a: string = if n > 0 { 1 } else { m };",
		"let a: string = if n > 0 { m } else { m };",
		"let a: u8 = if n > 0 { 1 } else { \"x\" };",
		"let a: u8 = if n > 0 { n } else { \"x\" };",
		"let a: f64 = if n > 0 { n } else { 2.5 };",
		"let a: (i64, i64) = if n > 0 { (1, 2) } else { (n, n) };",
		"take(if n > 0 { m } else { m });",
		"w.append(if n > 0 { 1 } else { \"x\" });",
		"let b: Result[i64[], string] = Ok(if n > 0 { [n] } else { w });",
		"let b: Result[i64[], string] = Ok(if n > 0 { [n] } else { m });",
		"let b: Result[i64[], string] = Err(if n > 0 { \"a\" } else { m });",
		"let b: Option[i64[]] = Some(match (n) { 1 => [n], _ => w });",
		"let b: Option[i64[]][] = [Some(if n > 0 { [n] } else { w })];",
		"let b: Option[(i64[], i32)] = Some((if n > 0 { [n] } else { w }, 1));",
		"let b: Ev = Hit(if n > 0 { [n] } else { w });",
		"let b: Ev = Hit(if n > 0 { [n] } else { m });",
		"let b = Hit(if n > 0 { [n] } else { w });",
		"let b = Hit(if n > 0 { [n] } else { m });",
		"let b: Gv[i64[]] = Put(if n > 0 { [n] } else { w }, 1);",
		"let b: Gv[i64[]] = Put(if n > 0 { [n] } else { m }, 1);",
		"let b: Option[u8] = Some(if n > 0 { 1 } else { 300 });",
		"let b: Option[f64] = Some(if n > 0 { 1 } else { 2.5 });",
		"let b: Option[i64] = Some(if n > 0 { n } else { 5 });",
		"let b: Option[string] = Some(if n > 0 { 1 } else { m });",
		"take({ let q = 1; [q] });",
		"take({ let q = 1; if n > 0 { [q] } else { w } });",
		"take(if n > 0 { let q = [n]; q } else { w });",
		"take(if n > 0 { [] } else { w });",
		"take(if n > 0 { [1, 2] } else { [] });",
		"take(if n > 0 { [1.5] } else { w });",
		"take(if n > 0 { [\"a\"] } else { w });",
		"take(if n > 0 { [n] } else { [n + 1, n] });",
		"let q = [w]; let z = q.append(if n > 0 { [n] } else { m });",
		"let q = [w]; let z = q.with(0, if n > 0 { [n] } else { m });",
		"let q = [w]; let z = q.append(if n > 0 { [n] } else { w });",
		"let b = Bx { v: w }; let z = Bx { ...b, v: if n > 0 { [n] } else { m } };",
		"let f = (x: i32): i64[] => if x > 0 { [n] } else { m };",
		"let f = (x: i32): i64[] => { return if x > 0 { [n] } else { m }; };",
		"let f: (i32) => i64[] = (x: i32) => if x > 0 { [n] } else { m };",
		"let c: Cell[i64[]] = cell_new(w); c.set(if n > 0 { [n] } else { m });",
		"let d = new_map[string, i64[]](); let z = d.insert(\"a\", if n > 0 { [n] } else { m });",
		"let b: Ev = Ev.Hit(if n > 0 { [n] } else { m });",
		"let b = Ev.Hit(if n > 0 { [n] } else { m });",
		"let b = Ev.Hit(if n > 0 { [n] } else { w });",
		"let b: Tw[i32] = Two(1, if n > 0 { [n] } else { m });",
		"let b = take2(Hit(if n > 0 { [n] } else { m }));",
		"let b = take3(Some(if n > 0 { [n] } else { m }));",
		"let b = take3(Some(if n > 0 { [n] } else { w }));",
		"let b = [Hit(if n > 0 { [n] } else { m })];",
		"let b = id(Hit(if n > 0 { [n] } else { m }));",
		"let b: Gs[i64[]] = Gs { v: if n > 0 { [n] } else { m } };",
		"let b = if n > 0 { Hit(if n > 0 { [n] } else { m }) } else { No };",
		"let b: i64[] = if n > 0 { w } else { if n > 1 { [n] } else { m } };",
		"let b: i64[] = if n > 0 { let k = [n]; k } else { m };",
		"let b: i64[] = (if n > 0 { [n] } else { m }) ;",
		"let b: i64 = (if n > 0 { [n] } else { m })[0];",
		"let b: i64 = (if n > 0 { [n] } else { m }).len();",
		"let b: ()=>i64[] = () => if n > 0 { [n] } else { m };",
		"let b: i64[][][] = [[if n > 0 { [n] } else { m }]];",
		"w.tk(if n > 0 { [n] } else { m });",
		"w.tk(if n > 0 { [n] } else { w });",
		"let b: i64[] = match (Some(n)) { Some(k) => [k], None => m };",
		"let b: u8[] = if n > 0 { [n] } else { [n] };",
		"let b: i64[] = for_(n, if n > 0 { [n] } else { m });",
		"for z in (if n > 0 { [n] } else { m }) { take([z]); }",
		"look(if n > 0 { [n] } else { w });",
		"look(if n > 0 { w } else { [n] });",
		"look(if n > 0 { [n] } else { m });",
		"look(if n > 0 { [1, 2] } else { w });",
		"look(if n > 0 { [n] } else { [n, n] });",
		"look(match (n) { 1 => [n], _ => w });",
		"look(if n > 0 { [1.5] } else { w });",
		"look(if n > 0 { [\"a\"] } else { w });",
		"own_(if n > 0 { [n] } else { [1] });",
		"let a: i64[] = if n > 0 { m } else { [n] };",
		"let a: i64[] = match (n) { 1 => m, _ => [n] };",
		"take(if n > 0 { m } else { [n] });",
		"let b = Bx { v: if n > 0 { m } else { [n] } };",
		"let b: Option[i64[]] = Some(if n > 0 { m } else { [n] });",
		"let b: (i64[], i32) = (if n > 0 { m } else { [n] }, 1);",
	})
}

// An array literal argument with a typed element takes the array type of the
// place of the call, and so do the literals beside it.
func TestSelfHostCheckArrayArgumentTakesThePlaceAgreesWithGo(t *testing.T) {
	before := `function id[T](a: T): T { a }
function k(a: i64[]): () { }
function ar[T](a: T, b: T[]): T { a }
function a2[T](a: T, b: T): T { a }
function f(n: i32, m: i32[], w: i64[]): () { `
	linesAgreeWithGo(t, before, " }\nfunction main(): i32 { 0 }\n", []string{
		"let r: i64[] = ar([n], [[1, 2]]);",
		"let r: i64[] = ar([n], [[9000000000]]);",
		"let r: i64[] = ar([n], [[1, 9000000000]]);",
		"let r: i64[] = a2([n], [9000000000]);",
		"let r: i64[] = a2([9000000000], [n]);",
		"let r: i64[] = a2([n], [1, 9000000000]);",
		"let r: i64[] = a2([n, 9000000000], [1]);",
		"let r: i64[] = a2(m, [9000000000]);",
		"let r: i64[] = a2(w, [9000000000]);",
		"let r: i64[] = a2([n], m);",
		"let r: i64[] = a2([n], w);",
		"let q = [1]; let r: i64[] = a2([n], q);",
		"let q = [1]; let r: i64[] = a2(q, [n]);",
		"let q = [1]; let r: i64[] = a2([1], q);",
		"let q = [1]; let r: i64[] = ar([n], [q]);",
		"let q = [1]; let r: i64[] = a2([n], q); let z: i32[] = q;",
		"let r = a2([n], [9000000000]);",
		"let r: u8[] = a2([n], [300]);",
		"let r: u8[] = a2([1], [300]);",
		"let r: f64[] = a2([n], [2.5]);",
		"let r: f64[] = a2([1], [2.5]);",
		"let r: i64[][] = a2([[n]], [[9000000000]]);",
		"let r: (i64[], i32) = a2(([n], 1), ([9000000000], 2));",
		"let r: i64[] = a2([n], id([9000000000]));",
		"let r: Option[i64[]] = Some(a2([n], [9000000000]));",
		"k(a2([n], [9000000000]));",
		"k(a2([n], [1]));",
		"k(a2([n], m));",
		"k(a2(m, m));",
		"k(a2([1], [2]));",
		"k(id([n]));",
		"k(id(id([n])));",
		"k(id(m));",
		"k(if n > 0 { a2([n], [9000000000]) } else { w });",
	})
}
