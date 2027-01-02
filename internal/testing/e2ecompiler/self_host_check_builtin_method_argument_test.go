package e2ecompiler

import "testing"

// A method of Cell, Map or an array gives each argument the type of its
// parameter, also when the receiver is a local of literals. A literal part
// beside an open call stays an integer (#22756).
func TestSelfHostCheckBuiltinMethodArgumentAgreesWithGo(t *testing.T) {
	before := "import \"core/map\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function mk[T](): T { mk() }\nfunction list[T](): T[] { [] }\nfunction same[T](a: T): T { a }\n" +
		"function pick[T](a: T, b: T): T { a }\n" +
		"function f(on: bool, n: u8): i32 {\n  let c = cell_new(3);\n  let b = cell_new(n);\n" +
		"  let m = Map { \"a\": 1 };\n  let xs = [1, 2];\n  let p = (1, 2);\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\nfunction main(): i32 { f(true, 5) }\n", []string{
		"c.set(mk());",
		"let r = c.replace(mk());",
		"c.set(pick(mk(), mk()));",
		"c.set(list());",
		"b.set(same(5));",
		"b.set(same(500));",
		"let k = m.insert(mk(), mk());",
		"let k = m.insert(\"b\", list());",
		"let k = m.get(mk());",
		"let k = m.contains(mk());",
		"let k = m.remove(mk());",
		"let k = m.get_or(mk(), mk());",
		"let k = xs.append(mk());",
		"let k = xs.with(0, mk());",
		"let k = xs.append(mk()); let z: u8[] = xs;",
		"let k = xs.append(mk()); let z: string[] = k;",
		"let k = xs.append(list());",
		"let k = xs.append(same(500)); let z: u8[] = xs;",
		"let k: u8[] = [1].append(mk());",
		"let k = [1].append(mk()).append(mk());",
		"let z: u8 = [1].with(0, mk())[0];",
		"let ys = [1.5]; let k = ys.append(mk()); let z: f32[] = ys;",
		"let ys = [(1, 2)]; let k = ys.append((mk(), 3)); let z: (u8, i64)[] = ys;",
		"let ys = [(1, 2)]; let k = ys.append((mk(), n));",
		"let ys = [(1, 2)]; let k = ys.append((mk(), 5000000000));",
		"let ys = [(1, 2)]; let k = ys.append((mk(), \"a\"));",
		"let ys = [[1]]; let k = ys.append([mk(), n]); let z: u8[][] = ys;",
		"let ys = [Some(1)]; let k = ys.append(Some(mk())); let z: Option[u8][] = ys;",
		"let ys = [Box { v: 1 }]; let k = ys.append(Box { v: mk() }); let z: Box[u8][] = ys;",
		"let k = xs.append(if on { mk() } else { 3 });",
		"let k = xs.append(if on { mk() } else { n }); let z: u8[] = xs;",
		"let k = xs.append(if on { p.0 } else { mk() });",
		"let k = xs.append(if on { mk() } else { p.0 });",
		"let k = m.insert(\"b\", if on { p.0 } else { mk() });",
		"let k = m.get_or(\"b\", if on { p.0 } else { mk() });",
		"let k = xs.append(match Some(n) { Some(_) => mk(), None => mk() });",
	})
}
