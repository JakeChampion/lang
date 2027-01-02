package e2ecompiler

import "testing"

// A generic call of a composite literal keeps its number literals open when it
// is a part of an outer literal (#22252).
func TestSelfHostCheckGenericCallInCompositeAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let q: i32 = 4;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = (ident((2, 1)), 1); let r: i64 = a.0.0;",
		"let a = (1, ident((2, 1))); let r = a.1.1 + 5000000000;",
		"let a = [ident((2, 1))]; let r = a[0].1 + 5000000000;",
		"let a = (two((2, 1), (3, 4)), 1); let r = a.0.0 + 5000000000;",
		"let a = ((ident((2, 1)), 1), 1); let r = a.0.0.0 + 5000000000;",
		"let a = (ident((2, 1)), 1); let r: (u8, i32) = a.0;",
		"let a = Box { v: ident([2]) }; let r: Box[u8[]] = a;",
		"let a = Some(ident([2])); let r: Option[u8[]] = a;",
		"let a = (ident((300, 1)), 1); let r: u8 = a.0.0;",
		"let a = (ident((5000000000, 1)), 1); let r: i32 = a.0.0;",
		"let a = (ident((q, 1)), 1); let r = a.0.0 + 5000000000;",
		"let a = (ident((q, 1)), 1); let r = a.0.1 + 5000000000;",
		"let t = (3, 1); let a = (ident(t), 1); let r = t.0 + 5000000000;",
	})
}

// A read of an outer literal reaches the generic call in it, so the use of the
// read gives the call its type (#22271).
func TestSelfHostCheckDirectReadOfGenericCallAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let xs: i32[] = [1, 2];\n  let q: i64 = 5;\n  let u: u8 = 5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = (ident((2, 1)), 1).0.0 + 5000000000;",
		"let r = [ident((2, 1)), (3, 4)][1].1 + 5000000000;",
		"let r = Box { v: ident((2, 1)) }.v.0 + 5000000000;",
		"let r = (ident((2, 1)), 1).0.0 == 5000000000;",
		"let r = 5000000000 == (ident((2, 1)), 1).0.0;",
		"let r = [ident(2)][0] == 5000000000;",
		"let r = (ident((5000000000, 1)), 1).0.0 + 1; let w: i32 = r;",
		"let r = ident(Box { v: (5000000000, 1) }).v.0 + 1; let w: i32 = r;",
		"let r = (ident((2, 1)), 1).0.0 + q;",
		"let r = (ident((300, 1)), 1).0.0 + u;",
		"let r = (ident((2.5, 1)), 1).0.0 + 1;",
		"let r = (xs.len(), 1).0 + 5000000000;",
		"let r = ([xs.len(), 4], 1).0[1] + 5000000000;",
		"let r = two((ident((2, 1)), 1).0, (5000000000, 1)).0;",
		"let r = (ident((2, 1)), 1).0; let w = r.0 + 5000000000;",
	})
}

// A number that a part of a generic call gives stays open in a composite
// local (#22275).
func TestSelfHostCheckCallPartInCompositeLocalAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  let x = 7;\n  let f: f32 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = (ident((2, 1)).0, 3); let r = a.0 + 5000000000;",
		"let a = [ident((2, 1)).0, 3]; let r = a[0] + 5000000000;",
		"let a = (ident([2, 1])[0], \"s\"); let r = a.0 + 5000000000;",
		"let a = Some(ident((2, 1)).0); let r = a.unwrap_or(1) + 5000000000;",
		"let a = Some([2, 1][0]); let r = a.unwrap_or(1) + 5000000000;",
		"let a = ([ident(2)][0], 3); let r = a.0 + 5000000000;",
		"let a = (ident((2, 1)).0 + 1, 3); let r = a.0 + 5000000000;",
		"let a = Box { v: ident((2, 1)).0 }; let r = a.v + 5000000000;",
		"let a = Box { v: (ident((2, 1)).0, 1) }; let r = a.v.0 + 5000000000;",
		"let a = Box { v: ([2, 1][0], 1) }; let r = a.v.0 + 5000000000;",
		"let a = (ident((x, 1)).0, 3); let r = a.0 + 5000000000;",
		"let a = (ident((q, 1)).0, 3); let r: i32 = a.0;",
		"let a = (ident((300, 1)).0, 3); let r: u8 = a.0;",
		"let a = (ident((2, 1)).0, 3); let r: i32 = a.0; let w: i64 = a.0;",
		"let a = [ident((2, 1)).0, 4.5]; let r = a[0] + f;",
		"let a = Box { v: ident((2.5, 1)).0 }; let r = a.v + f;",
	})
}

// A wide literal in the receiver of a method call gives its width to the
// method before the call reads its type arguments.
func TestSelfHostCheckWideReceiverAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function last[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"print(Some(Some(5000000000)).unwrap_or(None).unwrap_or(2));",
		"print(ident(Some(Some(5000000000))).unwrap_or(None).unwrap_or(2));",
		"print(last(None, Some(5000000000)).unwrap_or(2));",
		"print(ident(Some([5000000000])).unwrap_or([1])[0] + 1);",
		"let a: u64 = ident(Some(5000000000)).unwrap_or(2);",
		"let a: u64 = 1 + ident(Some(5000000000)).unwrap_or(2);",
		"let a: u64 = ident(Some(ident(Some(5000000000)).unwrap_or(2))).unwrap_or(2);",
		"let a: u64 = ident(ident(Some(5000000000)).unwrap_or(2));",
		"let a: u32 = ident(Some(3000000000)).unwrap_or(2);",
	})
}

// A read of an array or a tuple literal does not give the type of a literal to
// an open local beside it. A typed value gives its type.
func TestSelfHostCheckReadOfAnOpenLocalInALiteralAgreesWithGo(t *testing.T) {
	before := "function mk[U](xs: i32[], ys: U[]): U { ys[0] }\nfunction main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let o = mk([1], []); let n = [o, 1][0];",
		"let o = mk([1], []); let n = (o, 1).0;",
		"let o = mk([1], []); let n = [(o, 1)][0].0;",
		"let o = mk([1], []); let n = [[o], [1]][0][0];",
		"let o = mk([1], []); let n: i64 = [o, 1][0];",
		"let o = mk([1], []); let n = [o, 1][0] + 5000000000;",
		"let o = mk([1], []); let w: i64 = 2; let n = [o, w][0];",
	})
}

// A number that a part of a generic call gives takes the type of the value
// beside it (#22290).
func TestSelfHostCheckCallPartBesideATypedValueAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function last[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  let f: f32 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [ident((30, 1)).0, u]; let r: u8 = a[0];",
		"let a = [ident((300, 1)).0, u];",
		"let a = [u, ident(ident((30, 1))).0]; let r: u8 = a[1];",
		"let a = [u, last((u, 1), (40, 1)).0]; let r: u8 = a[1];",
		"let a = [u, (ident(30), 1).0]; let r: u8 = a[1];",
		"let a = [u, ident(30) + 1]; let r: u8 = a[1];",
		"let a = [ident((u, 1)).0, q];",
		"let a = [f, ident((30, 1)).0];",
		"let r = last(ident((2, 1)), (q, 1)); let w: i64 = r.0;",
		"let r = last(ident((300, 1)), (u, 1));",
		"let r = last([(2, 1)][0], (q, 1)); let w: i64 = r.0;",
		"let r = last(ident((2, 1)), (f, 1)); let w: f32 = r.0;",
		"let r = last(ident(Box { v: 2 }), Box { v: q }); let w: i64 = r.v;",
		"let r = last(Some(ident((300, 1))), Some((u, 1)));",
		"let r: i64 = Some(ident((2, 1)).0).unwrap_or(4);",
		"let r: u8 = Some(ident((300, 1)).0).unwrap_or(4);",
		"let r = Some(ident((2, 1)).0).unwrap_or(q); let w: i64 = r;",
		"let r = Some(ident((q, 1)).0).unwrap_or(4); let w: i32 = r;",
		"let r = Some(ident(2) + 1).unwrap_or(4) + 5000000000;",
		"let r: u8 = Some((300, 1).0).unwrap_or(4);",
		"let a = Some(-ident(2)); let r = a.unwrap_or(4) + 5000000000;",
		"let r = last(Some((300, 1)), Some((u, 1)));",
	})
}

// A constructor call that holds a generic call of literals takes the type of
// the value that joins it, or that it compares with (#22352).
func TestSelfHostCheckConstructorOfACallJoinsAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function last[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let w: i32 = 7;\n  let q: i64 = 7;\n  let u: u8 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = [Some(ident((2, 1)).0), Some(5000000000)]; let v: Option[i64] = r[0];",
		"let r = [[ident((300, 1)).0], [u]];",
		"let r = [[u], [ident(300)]];",
		"let r = [Some(ident((300, 1)).0), Some(u)];",
		"let r = [Some(ident((300, 1))), Some((u, 1))];",
		"let r = [ident((300, 1)).0] == [u];",
		"let r = [(ident((w, 1)).0, 1), (5000000000, 1)];",
		"let r = Some(ident(2)) == Some(5000000000);",
		"let r = Some(ident((2, 1)).0) == Some(q);",
		"let r = Some(ident(w)) == Some(5000000000);",
		"let r = Some(ident(300)) == Some(u);",
		"let r = Some(ident(2)) == Some(2.5);",
		"let r = [ident((2, 1)).0] == [5000000000];",
		"let r = ident(Some(ident(2))).unwrap_or(4) + 5000000000;",
		"let r = ident(Some(ident(w))).unwrap_or(4) + 5000000000;",
		"let r = last(Some(ident(2)), Some(q)).unwrap_or(4) + 5000000000;",
		"let r = last(Some(ident(2)), Some(w)).unwrap_or(4) + 5000000000;",
		"let r = last(None, Some(ident(2))).unwrap_or(4) + 5000000000;",
		"let r: u8 = ident(Some(ident(300))).unwrap_or(4);",
		"let k = 7; let r = Some(ident((k, 1)).0).unwrap_or(4) + 5000000000; let v: i64 = k;",
	})
}

// A branch that holds a generic call of literals in a constructor takes the
// type of the other branch (#22365).
func TestSelfHostCheckConstructorOfACallInABranchAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] {\n  v: T\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let w: i32 = 7;\n  let q: i64 = 7;\n  let u: u8 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = if w > 3 { Some(ident((30, 1))) } else { Some((q, 1)) }; let v: Option[(i64, i32)] = r;",
		"let r = if w > 3 { Some((q, 1)) } else { Some(ident((30, 1))) }; let v: Option[(i64, i32)] = r;",
		"let r = if w > 3 { Some(ident(30)) } else { Some(q) }; let v: Option[i64] = r;",
		"let r = if w > 3 { Box { v: ident((30, 1)) } } else { Box { v: (q, 1) } }; let v: i64 = r.v.0;",
		"let r = match w { 7 => Some(ident((30, 1))), _ => Some((q, 1)) }; let v: Option[(i64, i32)] = r;",
		"let r = if w > 3 { None } else if w > 2 { Some(ident((30, 1))) } else { Some((q, 1)) }; let v: Option[(i64, i32)] = r;",
		"let r = if w > 3 { Some(ident((w, 1))) } else { Some((q, 1)) };",
		"let r = if w > 3 { Some(ident((300, 1))) } else { Some((u, 1)) };",
		"let r = if w > 3 { Some(ident(300)) } else { Some(u) };",
		"let r = if w > 3 { Box { v: ident((300, 1)) } } else { Box { v: (u, 1) } };",
		"let v: i64 = (if w > 3 { Some(ident((30, 1))) } else { Some((q, 1)) }).unwrap_or((1, 1)).0;",
		"let r = (if w > 3 { Some(ident((300, 1))) } else { Some((u, 1)) }).unwrap_or((1, 1)).0;",
	})
}

// A branch such as `None` or `[]` gives no type to the generic call in another
// branch, so a typed value beside the block gives it (#22369).
func TestSelfHostCheckEmptyBranchBesideACallAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let w: i32 = 7;\n  let q: i64 = 7;\n  let u: u8 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"print(two(if w > 3 { Some(ident((30, 1))) } else { None }, Some((q, 1))).unwrap_or((1, 1)).0);",
		"print(two(Some((q, 1)), if w > 3 { None } else { Some(ident((30, 1))) }).unwrap_or((1, 1)).0);",
		"print(two(if w > 3 { [ident((30, 1))] } else { [] }, [(q, 1)])[0].0);",
		"let r = [if w > 3 { [[ident(30)]] } else { [] }, [[q]]]; let v: i64[][][] = r;",
		"let r = if w > 3 { [ident(30)] } else { [] }; let v: i64 = r[0] + 5000000000;",
		"let r = if w > 3 { [ident((w, 1))] } else { [] }; let v: i64 = r[0].0;",
		"print(two(if w > 3 { Some(ident((300, 1))) } else { None }, Some((u, 1))).unwrap_or((1, 1)).0);",
		"print(two(if w > 3 { [ident((300, 1))] } else { [] }, [(u, 1)])[0].0);",
		"print(two(if w > 3 { Some(ident((w, 1))) } else { None }, Some((q, 1))).unwrap_or((1, 1)).0);",
	})
}

// An open local in a composite takes the type of the typed part beside it, also
// when a read of the composite is its only use (#22352).
func TestSelfHostCheckOpenLocalBesideATypedPartAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let p = 300;\n  let w: i32 = 7;\n  let q: i64 = 7;\n  let u: u8 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"print(two((p, 1), (q, 1)).0);",
		"print(two((q, 1), (p, 1)).0);",
		"print(two([p], [q])[0]);",
		"print(two(Box { v: p }, Box { v: q }).v);",
		"print([(p, 1), (q, 1)][0].0);",
		"print([Box { v: p }, Box { v: q }][0].v);",
		"print([(p, 1), (q, 1)][0].0 + 5000000000);",
		"print(two((p, 1), (u, 1)).0);",
		"print([(p, 1), (u, 1)][0].0);",
		"print(two((p, w), (q, 1)).0);",
		"print(two((w, 1), (q, 1)).0);",
		"print([(w, 1), (q, 1)][0].0);",
	})
}

// An open float call in a constructor takes the float type of the destination.
// At an integer destination, the destination refuses it (#22360).
func TestSelfHostCheckFloatCallInAConstructorAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"struct Box[T] {\n  v: T\n}\n" +
		"function opt[T](o: Option[T], d: T): T {\n  return o.unwrap_or(d);\n}\n" +
		"function (b: Box[T]) or(d: T): T {\n  return d;\n}\n" +
		"function main(): i32 {\n  let w: f32 = 1.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let v: f32 = Some(ident(2.5)).unwrap_or(4.5);",
		"let v: f32 = Some(-ident(2.5)).unwrap_or(4.5);",
		"let v: f32 = ident(Some((2.5, 1).0)).unwrap_or(4.5);",
		"let v: f32 = two(Some(ident(2.5)), None).unwrap_or(4.5);",
		"let v: f32 = ident(Some([2.5][0])).unwrap_or(4.5);",
		"let v: f32 = ident(Some((ident(2.5), 1))).unwrap_or((4.5, 2)).0;",
		"let v: f32 = Some([ident(2.5)]).unwrap_or([4.5])[0];",
		"let r = Some(ident(2.5)); let v: f32 = r.unwrap_or(4.5);",
		"let r = Some(ident(2.5)).unwrap_or(4.5); let v: f32 = r;",
		"let v = [Some(ident(2.5)), Some(w)][0].unwrap_or(w);",
		"let v: f64 = Some(ident(2.5)).unwrap_or(w);",
		"let v: u8 = Some(3.5).unwrap_or(4);",
		"let v: u8 = Some(ident(3.5)).unwrap_or(4);",
		"let v: u8 = Some((3.5, 1).0).unwrap_or(4);",
		"let v: u8 = ident([5, 3.5][1]);",
		"let v: u8 = Box { v: 3.5 }.or(4);",
		"let v: u8 = opt(Some(3.5), 4);",
		"let v: f32 = opt(Some(ident(3.5)), 4);",
		"let v: u8 = ident(ident(3.5));",
		"let v: Option[u8] = Some(ident(3.5));",
		"let v: Option[u8] = ident(Some(ident(3.5)));",
	})
}

// A read of a part with no destination leaves the local in that part open, as a
// read of the local does (#22372).
func TestSelfHostCheckReadOfAPartLeavesALocalOpen(t *testing.T) {
	before := "struct Box[T] {\n  v: T\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let w: i32 = 3;\n  let q = 7;\n  "
	linesAgreeWithGo(t, before, "\n  let z: i64 = q;\n  return 0;\n}\n", []string{
		"print((q, 1).0);",
		"print([q][0]);",
		"print([q, 2][0]);",
		"print([(q, 1)][0].0);",
		"print(Box { v: q }.v);",
		"print((q + 1, 1).0);",
		"print((-q, 1).0);",
		"print(ident((q, 1).0));",
		"print(ident((q, 1)).0);",
		"print(ident([q])[0]);",
		"print(two((q, 1), (2, 1)).0);",
		"print(ident(ident((q, 1))).0);",
		"print([q, w][0]);",
	})
}

// A composite field of a struct literal takes part in the join of the values
// beside it, and a local keeps the literals of such a field open (#22359).
func TestSelfHostCheckCompositeFieldBesideATypedPartAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T\n}\n" +
		"function (b: Box[T]) me(): Box[T] {\n  return b;\n}\n" +
		"function (b: Box[T]) sm(o: Box[T]): Box[T] {\n  return o;\n}\n" +
		"function same[T](b: Box[T], o: Box[T]): Box[T] {\n  return o;\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  let w: u8 = 3;\n  let a = Box { v: (2, 1) };\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"print(same(a, Box { v: (y, 1) }).v.0);",
		"print(a.sm(Box { v: (y, 1) }).v.0);",
		"print(same(Box { v: (y, 1) }, a).v.0);",
		"print(two(a, Box { v: (y, 1) }).v.0);",
		"print([a, Box { v: (y, 1) }][0].v.0);",
		"print(if c { a } else { Box { v: (y, 1) } }.v.0);",
		"print(same(a, Box { v: (5000000000, 1) }).v.0);",
		"print(same(a, Box { v: (w, 1) }).v.0);",
		"let b = Box { v: (y, 1) }; print(b.v.1 + 5000000000);",
		"let b = Box { v: (y, 300) }; let z: u8 = b.v.1;",
		"let b = Box { v: (c, 1) }; print(same(b, Box { v: (c, y) }).v.1);",
		"print([Box { v: Some((1, 1)) }, Box { v: Some((y, 1)) }].len());",
		"let f: f32 = 1.5; let b = Box { v: (f, 250) }; let z: u8 = b.v.1;",
		"let f: f32 = 1.5; let b = Box { v: [3, f] }; print(b.v[0] / 2.0);",
	})
}

// A number read from a value that holds an open struct local stays open with
// that local (#22347).
func TestSelfHostCheckReadOfACallOfAnOpenStructAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T\n}\n" +
		"function (b: Box[T]) me(): Box[T] {\n  return b;\n}\n" +
		"function (b: Box[T]) sm(o: Box[T]): Box[T] {\n  return o;\n}\n" +
		"function same[T](b: Box[T], o: Box[T]): Box[T] {\n  return o;\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  let w: u8 = 3;\n  let a = Box { v: 2 };\n  "
	linesAgreeWithGo(t, before, "\n  let z: i64 = a.v;\n  return 0;\n}\n", []string{
		"print(a.me().v);",
		"print(same(a, a).v);",
		"print(a.me().v + 1);",
		"print(-a.me().v);",
		"print(a.me().me().v);",
		"let c1 = a.me().v;",
		"let c1 = a.me().v + 1;",
		"print((a, 1).0.v);",
		"print([a][0].v);",
		"print(Box { v: a }.v.v);",
		"let c1 = Box { v: a }.v.v;",
		"let c1 = Box { v: a }.v;",
		"let c1 = ident((a, 1)).0;",
		"let c1 = (a, 1).0.v;",
		"print(a.me().v + w);",
	})
}

// A literal local in a composite argument of a generic call stays open, and the
// call follows the type that a later use gives.
func TestSelfHostCheckCompositeArgumentFollowsItsLocalAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Bx[T] {\n  v: T\n}\n" +
		"struct Tw[T] {\n  a: T,\n  b: T\n}\n" +
		"function (b: Bx[T]) get(): T {\n  return b.v;\n}\n" +
		"function ident[T](x: T): T {\n  return x;\n}\n" +
		"function two[T](x: T, y: T): T {\n  return y;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c0 = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let q = 7; let r = 8; print(two((q, 1), (r, 1)).1); print(q + 5000000000); print(r + 5000000000);",
		"let q = 7; let r = 8; print(two((q, 1), (r, 1)).0); let z: u8 = r; print(q + 255);",
		"let q = 7; print(two((1, q), (q, 1)).1); let z: u8 = q; print(z);",
		"let q = 7; let k: i64 = 3; print(two((q, 1), (k, 1)).1); print(q + 5000000000);",
		"let q = 7; let t = [ident((q, 1))]; print(t[0].1); print(q + 5000000000);",
		"let q = 7; let m = two((q, 1), (2, 1)); print(m.0); let z: u8 = q; print(z);",
		"let q = 7; print(two(Bx { v: q }, Bx { v: 2 }).v); print(q + 5000000000);",
		"let q = 7; print(two([q], [2]).len()); print(q + 5000000000);",
		"let q = 7; print(ident((ident((q, 1)), 2)).1); print(q + 5000000000);",
		"let q = 7; print(Bx { v: (q, 2) }.v.1); print(q + 5000000000);",
		"let q = 7; let c = Bx { v: Bx { v: q } }; print(q + 5000000000);",
		"let q = 7; ident((q, 1)); print(q + 5000000000);",
		"let q = 7; two(Some((q, 1)), Some((2, 1))); print(q + 5000000000);",
		"let q = 7; ident(Some((q, 1))); print(q + 5000000000);",
		"let q = 2.5; two((q, 1), (2, 1)); let z: f32 = q; print(z);",
		"let q = 7; print(ident((q, 1)).1); print(q + 5000000000);",
		"let q = 7; print(ident([(q, 1)])[0].1); print(q + 5000000000);",
		"let q = 7; print(ident(Bx { v: (q, 1) }).v.1); print(q + 5000000000);",
		"let q = 7; print(ident((q, 1)).1); let z: u8 = q; print(z);",
		"let q = 2.5; print(ident((q, 1)).1); let z: f32 = q; print(z);",
		"let q = 7; let t = ident((q, 1)); print(t.1); print(q + 5000000000);",
		"let q = 7; let z: u8 = ident((q, 1)).1; print(z); print(q + 5000000000);",
		"let q = 7; print(two((q, 1), (2, 1)).1); print(q + 5000000000);",
		"let q = 7; print(ident((q, 1)) == (7, 1)); print(q + 5000000000);",
	})
}

// The open locals that the branches of one value yield are one group.
func TestSelfHostCheckBranchLinksItsOpenLocalsAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Bx[T] {\n  v: T\n}\n" +
		"struct Tw[T] {\n  a: T,\n  b: T\n}\n" +
		"function (b: Bx[T]) get(): T {\n  return b.v;\n}\n" +
		"function ident[T](x: T): T {\n  return x;\n}\n" +
		"function two[T](x: T, y: T): T {\n  return y;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c0 = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = 2; let b = 3; print(match y { 7 => a, _ => b }); print(b + 5000000000);",
		"let a = (2, 1); let b = (3, 1); print(match y { 7 => a, _ => b }.0); print(b.0 + 5000000000);",
		"let a = (2, 1); let b = (3, 1); let c = (4, 1); print(match y { 7 => a, 8 => b, _ => c }.0); let z: u8 = c.0; print(a.0 + 255);",
		"let a = 2; let b = 3; print(if c0 { a } else { b }); let z: u8 = a; print(b + 255);",
		"let a = 2.5; let b = 3.5; print(if c0 { a } else { b }); let z: f32 = a; print(z);",
		"let a = 2; let b = 3; let w: i64 = if c0 { a } else { b }; print(w); print(a + 5000000000);",
		"let a = 2; let b = 3; let m = if c0 { a } else { b }; print(m); print(b + 5000000000); print(a);",
		"let a = 2; let b = 3; print(if c0 { a } else if y == 3 { b } else { 4 }); print(a + 5000000000);",
		"let a = Some(2); let b = Some(3); print(if c0 { a } else { b }.unwrap_or(1)); let z: u8 = b.unwrap_or(4); print(z);",
		"let a = [2]; let b = [3]; for x in if c0 { a } else { b } { print(x); } print(b[0] + 5000000000);",
		"let a = Bx { v: 2 }; let b = Bx { v: 3 }; let m = if c0 { a } else { b }; print(m.v); print(b.v + 5000000000);",
		"let a = Bx { v: 2 }; let b = Bx { v: 3 }; print(if c0 { a } else { b }.v); print(b.v + 5000000000);",
		"let a = Bx { v: 2 }; let b = Bx { v: 3 }; print(match y { 7 => a, _ => b }.v); print(b.v + 5000000000);",
		"let a = Bx { v: 2 }; let b = Bx { v: 3 }; print(if c0 { a } else { b }.get()); print(b.v + 5000000000);",
		"let a = Bx { v: 2 }; print(if c0 { a } else { Bx { v: 3 } }.v); print(a.v + 5000000000);",
		"let a = Bx { v: 2 }; print(if c0 { a } else { Bx { v: y } }.v); print(a.v + 5000000000);",
		"let a = [2]; let b = [3]; for x in if c0 { a } else { b } { print(x); } print(b[0] + 5000000000);",
		"let a = [2]; for x in if c0 { a } else { [3] } { let z: u8 = x; print(z); } print(a[0]);",
		"let a = [2]; for x in match y { 7 => a, _ => [3] } { print(x); } print(a[0] + 5000000000);",
		"for x in if c0 { [2] } else { [3] } { let z: u8 = x; print(z); }",
		"for x in if c0 { [2, 5000000000] } else { [3] } { print(x); }",
		"for x in if c0 { [] } else { [3] } { print(x); }",
		"for x in if c0 { [2.5] } else { [3] } { let z: f32 = x; print(z); }",
		"let a = [(2, 1)]; for x in if c0 { a } else { [(3, 1)] } { print(x.0); } print(a[0].0 + 5000000000);",
		"let a = [2]; for x in if c0 { a } else { [y] } { print(x); } print(a[0] + 5000000000);",
	})
}

// The result of a lambda follows the open part of a local that it reads.
func TestSelfHostCheckLambdaResultReadsAnOpenPartAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Bx[T] {\n  v: T\n}\n" +
		"struct Tw[T] {\n  a: T,\n  b: T\n}\n" +
		"function (b: Bx[T]) get(): T {\n  return b.v;\n}\n" +
		"function ident[T](x: T): T {\n  return x;\n}\n" +
		"function two[T](x: T, y: T): T {\n  return y;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c0 = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let b = (y, 7); let g = () => b.1; let z: u8 = g(); print(z);",
		"let b = Bx { v: 7 }; let g = () => b.v; let z: u8 = g(); print(z);",
		"let b = Bx { v: (y, 7) }; let g = () => b.v.1; let z: u8 = g(); print(z);",
		"let b = [7]; let g = () => b[0]; let z: u8 = g(); print(z);",
		"let b = (y, 7); let g = () => b.1; print(g()); print(b.1 + 5000000000);",
		"let b = (y, 7); let g = () => b.1 + 1; print(g()); print(b.1 + 5000000000);",
		"let b = (y, 7); let g = () => b; let z: u8 = g().1; print(z);",
		"let b = (y, 7); let g = () => b; print(g().1); print(b.1 + 5000000000);",
		"let b = [7]; let g = () => b; print(g().len()); print(b[0] + 5000000000);",
		"let b = (y, 7); let g = (n: i32) => b.1; print(g(1)); let z: u8 = b.1; print(z);",
		"let b = (y, 7.5); let g = () => b.1; let z: f32 = g(); print(z);",
		"let b = (y, 7); let g = () => { if c0 { return b.1; } 3 }; let z: u8 = g(); print(z);",
		"let b = (y, 7); let g = () => [b.1]; print(g()[0]); print(b.1 + 5000000000);",
		"let b = 7; let g = () => (b, 1); print(g().1); print(b + 5000000000);",
		"let b = 7; let g = () => (b, 1); print(g().0); print(b + 5000000000);",
		"let b = 7; let g = () => Some(b); print(g().unwrap_or(1)); print(b + 5000000000);",
		"let b = (y, 7); let g = () => () => b.1; let z: u8 = g()(); print(z);",
		"let g = () => (3, 1); let z: u8 = g().0; print(z);",
	})
}

// A name of a nested pattern follows the open part that it takes.
func TestSelfHostCheckPatternNameFollowsItsOpenPartAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Bx[T] {\n  v: T\n}\n" +
		"struct Tw[T] {\n  a: T,\n  b: T\n}\n" +
		"function (b: Bx[T]) get(): T {\n  return b.v;\n}\n" +
		"function ident[T](x: T): T {\n  return x;\n}\n" +
		"function two[T](x: T, y: T): T {\n  return y;\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  let c0 = process.arguments().len() >= 0;\n  let y: i64 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let b = Bx { v: 7 }; match b { Bx { v: q } => { print(q); } } print(b.v + 5000000000);",
		"let b = Bx { v: (y, 7) }; match b { Bx { v: (p, q) } => { print(q); } } print(b.v.1 + 5000000000);",
		"let b = Bx { v: (y, 7) }; match b { Bx { v: p } => { let z: u8 = p.1; print(z); } }",
		"let b = (y, 7); match b { (p, q) => { let z: u8 = q; print(z); } }",
		"let b = ((1, 7), 2); match b { ((p, q), r) => { let z: u8 = q; print(z); } } print(b.0.0 + 5000000000);",
		"let b = (Bx { v: 7 }, 2); match b { (Bx { v: q }, r) => { let z: u8 = q; print(z); } }",
		"let b = Some((y, 7)); match b { Some((p, q)) => { let z: u8 = q; print(z); }, None => {} }",
		"let b = Some(Bx { v: 7 }); match b { Some(Bx { v: q }) => { let z: u8 = q; print(z); }, None => {} }",
		"let b = Tw { a: (1, 7), b: (2, 3) }; match b { Tw { a: (p, q), b: (r, t) } => { let z: u8 = q; print(z); } } print(b.b.0 + 5000000000);",
		"let b = Bx { v: Some(7) }; match b { Bx { v: Some(q) } => { let z: u8 = q; print(z); }, _ => {} }",
		"let b = Bx { v: Bx { v: 7 } }; match b { Bx { v: Bx { v: q } } => { let z: u8 = q; print(z); } }",
		"let b = ((1, 7), 2); match b { (p, r) => { let z: u8 = p.1; print(z); } }",
		"let b = ((1, 7), 2); match b { (p, r) => { print(p.1); } } print(b.0.1 + 5000000000);",
		"let b = Bx { v: (Some(7), 1) }; match b { Bx { v: (Some(q), r) } => { let z: u8 = q; print(z); }, _ => {} }",
		"let b = Bx { v: (3, 7) }; match b { Bx { v: (3, q) } => { let z: u8 = q; print(z); }, _ => {} }",
		"let b = Bx { v: (3, 7) }; match b { Bx { v: (3, q) } => { print(q); }, _ => {} } print(b.v.0 + 5000000000);",
		"let b = Bx { v: (3, 7) }; match b { Bx { v: (p, q) } when p == y => { print(q); }, Bx { v: (r, t) } => { print(t); } } let z: i64 = b.v.0; print(z);",
		"let b = Bx { v: (1.5, 7) }; match b { Bx { v: (p, q) } => { let z: f32 = p; print(z); } }",
		"let b = [Bx { v: (1, 7) }]; match b[0] { Bx { v: (p, q) } => { let z: u8 = q; print(z); } }",
		"let b = (Bx { v: (1, 7) }, 1); match b.0 { Bx { v: (p, q) } => { let z: u8 = q; print(z); } }",
		"let b = Bx { v: (1, 7) }; let m = match b { Bx { v: (p, q) } => q }; let z: u8 = m; print(z);",
		"let b = Bx { v: (1, 7) }; print(match b { Bx { v: (p, q) } => q }); print(b.v.1 + 5000000000);",
		"match (Bx { v: 7 }, 1) { (Bx { v: q }, r) => { let z: u8 = q; print(z); } }",
		"match Some(Bx { v: 7 }) { Some(Bx { v: q }) => { let z: u8 = q; print(z); }, None => {} }",
		"let b = Bx { v: 7 }; match b { Bx { v: 7 } => { print(1); }, Bx { v: q } => { let z: u8 = q; print(z); } }",
		"let b = Bx { v: (1, 7) }; match b { Bx { v: (p, q) } => { let z: u8 = q; let x: i64 = b.v.1; } }",
		"let q = 7; let b = Bx { v: (q, 1) }; match b { Bx { v: (p, r) } => { let z: u8 = p; print(z); } } print(q + 255);",
		"let b = Some(7); match b { Some(q) => { let z: u8 = q; print(z); }, None => {} }",
		"let b = Bx { v: [7] }; match b { Bx { v: xs } => { let z: u8 = xs[0]; print(z); } }",
		"let b = Some([7]); match b { Some(xs) => { print(xs.len()); }, None => {} } let z: u8 = b.unwrap_or([2])[0]; print(z);",
		"let b = (Bx { v: 7 }, 1); match b { (c, r) => { let z: u8 = c.v; print(z); } }",
		"let b = (Bx { v: 7 }, 1); match b { (c, r) => { print(c.get()); } } print(b.0.v + 5000000000);",
		"let b = (Some(7), 1); match b { (c, r) => { print(c.unwrap_or(2)); } } let z: u8 = b.0.unwrap_or(1); print(z);",
		"let b = Some((1, 7)); match b { Some(w @ (p, q)) => { let z: u8 = w.0; print(z); }, None => {} }",
		"let b = Some((1, 7)); match b { Some(w @ (p, q)) => { let z: u8 = w.0; let k: i64 = p; print(z); }, None => {} }",
		"let b = Bx { v: (1, 7) }; match b { Bx { v: w @ (p, q) } => { let z: u8 = w.1; print(z + q); } }",
		"let b = Some((1, \"s\")); match b { Some(w @ (p, q)) => { let z: i32 = w.1; print(z); }, None => {} }",
		"let b = Some((1, 7)); let z = match b { Some(w @ (p, _)) => w.q, None => 0 }; print(z);",
		"let b = Some((1, 7)); let z = match b { Some(w @ (p, p)) => 1, None => 0 }; print(z);",
		"let b = Some((1, 7)); if let Some((p, q)) = b { let z: u8 = q; print(z); }",
		"let b = Some((1, 7)); let Some((p, q)) = b else { return 0; }; let z: u8 = q; print(z);",
	})
}

// The type that a use gives to the result of a method sets the width of the
// wide literals in the receiver.
func TestSelfHostCheckWideReceiverTakesTheTypeOfItsUse(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] {\n  v: T[]\n}\n" +
		"function (b: Box[T]) first(): T {\n  return b.v[0];\n}\n" +
		"function (b: Box[T]) all(): T[] {\n  return b.v;\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function tu(x: u64): i32 {\n  return 1;\n}\n" +
		"function main(): i32 {\n  let u: u64 = 3;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let x: u64 = Some(Some(5000000000)).unwrap_or(None).unwrap_or(2);",
		"let x: u64 = ident(Some([5000000000])).unwrap_or([1])[0] + 1;",
		"let x: u64 = ident(ident(Box { v: [5000000000] })).first();",
		"let x: u64[] = ident(Box { v: [5000000000] }).all();",
		"let x: (u64, i32) = (ident(Box { v: [5000000000] }).first(), 1);",
		"let x = tu(ident(Box { v: [5000000000] }).first());",
		"u = ident(Box { v: [5000000000] }).first();",
		"let x: string = ident(Box { v: [5000000000] }).first();",
		"let x = ident(Some((5000000000, 1))).unwrap_or((1, 1)).0 + 1; let y: i64 = x;",
		"let x = Some([5000000000]).unwrap_or([1])[0] + 1; let y: i64 = x;",
		"let x = ident([Some(5000000000)])[0].unwrap_or(1) + 1; let y: i64 = x;",
	})
}

// The number that a method, a function or a read takes from a literal has the
// type of the value beside it.
func TestSelfHostCheckMethodOfALiteralTakesTheTypeBesideItAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] {\n  v: T[]\n}\n" +
		"enum Held[T] {\n  Many(T[]),\n  Nothing,\n}\n" +
		"function (b: Box[T]) first(): T {\n  return b.v[0];\n}\n" +
		"function first_of[T](b: Box[T]): T {\n  return b.v[0];\n}\n" +
		"function (h: Held[T]) first(or: T): T {\n  return match h {\n    Many(xs) => xs[0],\n    Nothing => or,\n  };\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function second[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let u: u64 = 3;\n  let s: u8 = 3;\n  let f: f64 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let x = Box { v: [5000000000] }.first() + u;",
		"let x = u + first_of(Box { v: [18000000000000000000] });",
		"let x = u == ident(Box { v: [5000000000] }).first();",
		"let x = second(ident(ident(Box { v: [5000000000] })).first(), u);",
		"let x = Many([5000000000]).first(1) + u;",
		"let x = Some(Some(5000000000)).unwrap_or(None).unwrap_or(2) + u;",
		"let x: u64 = ident(Box { v: [5000000000] }).first() + 1;",
		"let x = (5000000000, 1).0 + u;",
		"let x = u - ([5, 1][0] + 1);",
		"let x = Box { v: [300] }.first() + s;",
		"let x = s + (300, 1).0;",
		"let x = Box { v: [s] }.first() + u;",
		"let x = Box { v: [5] }.first() + f;",
		"let x = Box { v: [\"a\"] }.first() + u;",
		"let x = ident([Some(5000000000)])[0].unwrap_or(1) + u;",
		"let x: Option[u64] = ident([Some(5000000000)])[0];",
	})
}
