package e2ecompiler

import "testing"

const literalReadLocalBefore = "import \"core/map\";\nimport \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
	"function id[T](a: T): T { a }\nfunction main(): i32 {\n  let n: u8 = 5;\n  let on = n > 2;\n  let t = [3];\n  let p = (3, 1);\n  let k = 3;\n  let x = 2.5;\n  "

// A later use gives its type to a literal local that a read of a composite
// literal yields, also in a variant, a tuple, a field or an argument (#22559).
func TestSelfHostCheckLiteralReadOfLocalAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, literalReadLocalBefore, "\n  return 0;\n}\n", []string{
		"let j = Some([t, [50]][1]); let q: Option[u64[]] = j;",
		"let j = Some([t, [50]][1]); let q: Option[u8[]] = j;",
		"let j = Some([t, [500]][1]); let q: Option[u8[]] = j;",
		"let j = Some([[3], [50]][1]); let q: Option[u64[]] = j;",
		"let j = Some([t, [50]][1]); let q: Option[string[]] = j;",
		"let j = Some([k, 500][1]); let q: Option[u8] = j;",
		"let j = Some([p, (500, 1)][1]); let q: Option[(u8, i32)] = j;",
		"let j = [t, [500]][1]; let q: u8[] = j;",
		"let j = [k, 500][1]; let q: u8 = j;",
		"let j = ([t, [500]][1], 1); let q: (u8[], i32) = j;",
		"let j = id([t, [500]][1]); let q: u8[] = j;",
		"let j = Box { v: [t, [500]][1] }; let q: Box[u8[]] = j;",
		"let j = ([t, [50]][1], 1); let q: (u64[], i32) = j;",
		"let j = Some([k, 50][1]); let q: Option[u64] = j;",
		"let j = id([t, [50]][1]); let q: u64[] = j;",
		"let j = id([[t, [50]]][0][1]); let q: u64[] = j;",
		"let j = Box { v: [t, [50]][1] }; let q: Box[u64[]] = j;",
		"let j = Box { v: [k, 50][1] }; let q: Box[u64] = j;",
		"let j = Box { v: [p, (50, 2)] }; let q: Box[(u64, i32)[]] = j;",
		"let j = Box { v: [p, (50, 2)][1] }; let q: Box[(u64, i32)] = j;",
		"let j = Some([[x, 1.5]][0][1]); let q: Option[f32] = j;",
		"let q: f32 = [[x, 1.5]][0][1];",
		"let q: f32 = [[x * 2.0, 1.5]][0][1]; let r: f64 = x;",
		"let r: f64 = x; let q: f32 = [[x, 1.5]][0][1];",
	})
}

// An empty array gives no type to the literal arrays beside it (#22559).
func TestSelfHostCheckEmptyArrayBesideLiteralsAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, literalReadLocalBefore, "\n  return 0;\n}\n", []string{
		"let y = [[4], []]; let q: u64 = y[0][0];",
		"let y = [[], [4]]; let q: u64[][] = y;",
		"let y = [[4], t, []]; let q: u64 = y[0][0];",
		"let y = [[], t]; let q: u64[][] = y;",
		"let y = [[[4]], [[]]]; let q: u64[][][] = y;",
		"let y = [([4], 1), ([], 2)]; let q: (u64[], i32)[] = y;",
		"let y = [Some([]), Some([4])]; let q: Option[u64[]][] = y;",
		"let y = Some([[4], []]); let q: Option[u64[][]] = y;",
		"let y = Map { \"k\": [[4], []] }; let q: Map[string, u64[][]] = y;",
		"let y = if on { [[4], []] } else { [[9]] }; let q: u64[][] = y;",
		"let y = if on { [[], t] } else { [[9]] }; let q: u64[][] = y;",
		"let y = if on { ([4], []) } else { ([9], [3]) }; let q: (u64[], u8[]) = y;",
		"let y = [[2.5], [], [4]]; let q: f32[][] = y;",
		"let y = [[n], [], [4]]; let q: u8[][] = y;",
		"let y = [[n], [], [4]]; let q: u64[][] = y;",
		"let y = [[300], [], [n]];",
		"let y = [[4], []]; let q: string[][] = y;",
		"let y = [[], []];",
	})
}

// A read can yield a literal array from beside an empty array. It also takes the
// type of its place as the source of a for loop and as the value of a branch
// (#22559).
func TestSelfHostCheckReadBesideEmptyArrayAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, literalReadLocalBefore, "\n  return 0;\n}\n", []string{
		"let j = ([[50], []][0], 1); let q: (u64[], i32) = j;",
		"let j = [[50], []][0]; let q: u64[] = j;",
		"let j = Some([[50], []][0]); let q: Option[u64[]] = j;",
		"let j = Box { v: [[50], []][0] }; let q: Box[u64[]] = j;",
		"let j = id([[50], []][0]); let q: u64[] = j;",
		"let q: u64[] = [[50], []][0];",
		"let q: (u64[], i32) = ([[50], []][0], 1);",
		"let t = [3]; let j = ([t, []][0], 1); let q: (u64[], i32) = j;",
		"let t = [3]; let q: u64[] = [t, []][0];",
		"let j = ([[], [50]][1], 1); let q: (u64[], i32) = j;",
		"let j = [[500], []][0]; let q: u8[] = j;",
		"let j = ([(50, [1]), (2, [])][0], 1); let q: ((u64, u8[]), i32) = j;",
		"let j = [[], []][0];",
		"let j = [[], []][0]; let q: u64[] = j;",
		"let q: u64[] = [[], []][0];",
		"let j = Some([[], []][0]); let q: Option[u64[]] = j;",
		"let j = [[], [[50]]][1]; let q: u64[][] = j;",
		"let q: u64 = [[50], []][0][0];",
		"let j = [[50], []][0][0]; let q: u64 = j;",
		"let q = [[50], []][0]; let w: string[] = q;",
		"let q: string[] = [[\"a\"], []][0];",
		"let q: f32[] = [[2.5], []][0];",
		"let j = [[2.5], []][0]; let q: f32[] = j;",
		"let j = id([[], [50]][1]); let q: u64[] = j;",
		"let q: i32[] = [[5000000000], []][0];",
		"let q = [[5000000000], []][0];",
		"for v in [[50], []][0] { let q: u64 = v; }",
		"let q = [[50], []][0].len();",
		"let q: u64[] = [[n], []][0];",
		"let q = if on { [[50], []][0] } else { [3] }; let w: u64[] = q;",
		"let q = [[5000000000], [1]][0];",
		"let q = [[5000000000], []];",
		"let q = [[5000000000], []][0]; let w: i64[] = q;",
		"for v in [[50], [3]][0] { let q: u64 = v; }",
		"for v in [50, 3] { let q: u64 = v; }",
		"let q: u64[] = [[n], [3]][0];",
		"let q: u64[] = [[n]][0];",
		"let q: u64[][] = [[n], []];",
		"let q: u64[] = ([n], 1).0;",
		"let q = if on { [[50], [1]][0] } else { [3] }; let w: u64[] = q;",
		"let t = [3]; let q = if on { [t, [1]][0] } else { [3] }; let w: u64[] = q;",
		"for v in [[500], [3]][0] { let q: u8 = v; }",
		"for v in ([500], 1).0 { let q: u8 = v; }",
		"for (a, b) in [[(1, 2)], []][0] { let q: u64 = a; }",
		"for v in [[1.5], []][0] { let q: f32 = v; }",
		"for v in [[\"a\"], []][0] { let q: string = v; }",
		"for v in [[50], []][0] { print(v.to_string()); }",
		"let q = if on { [[500], [1]][0] } else { [3] }; let w: u8[] = q;",
		"let q = if on { ([5], 1).0 } else { [3] }; let w: u64[] = q;",
		"let q = if on { ([5], 1).1 } else { 3 }; let w: u64 = q;",
		"let q = if on { [1.5, 2.5][0] } else { 3.5 }; let w: f32 = q;",
		"let q: u64[] = [[n], []][1];",
		"let q: u8[] = [[n], []][0];",
		"let q = [[n], []][0]; let w: u8[] = q;",
		"let q = [[n], []][0]; let w: u64[] = q;",
	})
}
