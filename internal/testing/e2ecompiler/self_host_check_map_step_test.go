package e2ecompiler

import "testing"

// A call of a built-in method of a map links the literals of the map and of
// its arguments, as a method of a generic struct does (#22776).
func TestSelfHostCheckMapStepAgreesWithGo(t *testing.T) {
	before := "import \"core/map\";\nimport \"std/option\";\nstruct Two[K, V] {\n  k: K,\n  v: V,\n}\n" +
		"function (m: Two[K, V]) ins(k: K, v: V): Two[K, V] { Two { k: k, v: v } }\n" +
		"function (m: Two[K, V]) rem(k: K): Two[K, V] { m }\n" +
		"function id[T](a: T): T { a }\nfunction list[T](a: T[]): T[] { a }\n" +
		"function f(on: bool, n: u8): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\nfunction main(): i32 { f(true, 5) }\n", []string{
		"let m = Map { \"a\": 1 }; let k = m.insert(\"b\", 2); let z: Map[string, u8] = k;",
		"let m = Map { \"a\": 1 }; let k = m.insert(\"b\", 2); let z: Map[string, u8] = k; let y: Map[string, i64] = m;",
		"let m = Map { \"a\": 1 }; let k = m.insert(\"b\", n); let z: Map[string, u8] = m;",
		"let m = Map { \"a\": 1 }; let k = m.insert(\"b\", 300); let z: Map[string, u8] = k;",
		"let m = Map { \"a\": 1 }; let k = m.insert(\"b\", 2.5);",
		"let m = Map { \"a\": 1 }; let k = m.remove(\"b\"); let z: Map[string, u8] = k;",
		"let m = Map { 1: 1 }; let k = m.remove(n); let z: Map[u8, i64] = k;",
		"let m = Map { 1: 1 }; let k = m.contains(n); let z: Map[u8, i64] = m;",
		"let m = Map { 1: 1 }; let k = m.get(n); let z: Map[u8, i64] = m;",
		"let m = Map { 1: 1 }; let k = m.insert(\"b\", 1);",
		"let m = Map { 1: 2 }; let v: u8[] = m.values();",
		"let m = Map { 1: 2 }; let v: u8 = m.keys()[0]; let z: Map[u8, i64] = m;",
		"let m = Map { 1: 2 }; let v: string[] = m.values();",
		"let m = Map { 1: 2.5 }; let v: f32 = m.values()[0];",
		"let m = Map { 1: 2.5 }; let v: f32[] = m.values();",
		"let xs = [2.5]; let v: f32 = list(xs)[0]; let z: f32[] = xs;",
		"let k = id([Map { \"a\": 1 }]); let z: Map[string, u8][] = k;",
		"let k = id((Map { \"a\": 1 }, 1)); let z: (Map[string, u8], i32) = k;",
		"let k: (Map[string, u8], i32) = id((Map { \"a\": 300 }, 1));",
		"let m = Two { k: 1, v: 1 }; let k = m.rem(n); let z: Two[u8, i64] = m;",
		"let m = Two { k: 1, v: 1 }; let k = m.ins(\"b\", 1);",
		"let m = Two { k: 1, v: 2.5 }; let k = m.rem(n); let z: Two[u8, f32] = k;",
	})
}

// The right operand of == or != has the type of the left one as its
// destination. A literal gives no type to an open call beside it (#22776).
func TestSelfHostCheckOpenCallBesideALiteralAgreesWithGo(t *testing.T) {
	before := "import \"core/map\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function mk[T](): T { mk() }\nfunction id[T](a: T): T { a }\n" +
		"function f(on: bool, n: u8): i32 {\n  let p = (1, 2);\n  let q = 1;\n  let xs = [1];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\nfunction main(): i32 { f(true, 5) }\n", []string{
		"let b = 1 == mk();",
		"let b = n != mk();",
		"let b = mk() == n;",
		"let b = mk() == mk();",
		"let b = n < mk();",
		"let b = n + mk();",
		"let b = n == mk() + n;",
		"let b = 1.5 == mk();",
		"let b = \"a\" == mk();",
		"let b = n == id(mk());",
		"let b = n == [mk()][0];",
		"let b = [n] == [mk()];",
		"let b = Some(n) == Some(mk());",
		"let b = (n, 1) == (mk(), 1);",
		"let b = None == mk();",
		"let b = [] == mk();",
		"let b = None == id(missing);",
		"let b = xs[0] == if on { p.0 } else { mk() };",
		"let b = xs == mk(); let z: u8[] = xs;",
		"let b = n == if on { 1 } else { mk() };",
		"let b = n == if on { mk() } else { 300 };",
		"let b = n == if on { let w = 2; w } else { mk() };",
		"let b = [n] == [if on { 1 } else { mk() }];",
		"let b = q == if on { 1 } else { mk() }; let z: u8 = q;",
		"let k = [1, if on { p.0 } else { mk() }];",
		"let k = [1, if on { 2 } else { mk() }];",
		"let k = [1, n, if on { 2 } else { mk() }];",
		"let k = [n, if on { n } else { mk() }];",
		"let k: u8[] = [1, if on { 2 } else { mk() }];",
		"let k = [[1], if on { [2] } else { mk() }];",
		"let k = [[1], [if on { 2 } else { mk() }]];",
		"let k = [1.5, if on { 2.5 } else { mk() }];",
		"let k = (1, if on { p.0 } else { mk() });",
		"let k = (1, (2, if on { p.0 } else { mk() }));",
		"let k = Map { \"a\": 1, \"b\": mk() };",
		"let k = Map { \"a\": n, \"b\": mk() };",
		"let k = Map { \"a\": [n], \"b\": [mk()] };",
		"let k = Map { \"a\": 1, \"b\": if on { 2 } else { mk() } };",
		"let k: Map[string, u8] = Map { \"a\": 1, \"b\": if on { 2 } else { mk() } };",
	})
}

// A name that a pattern takes from a literal stays a literal until a use
// settles it, so it gives no type to an open call beside it (#22776).
func TestSelfHostCheckPatternNameOfALiteralAgreesWithGo(t *testing.T) {
	before := "import \"core/map\";\nimport \"core/cmp\";\nimport \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function mk[T](): T { mk() }\n" +
		"function f(on: bool, n: u8): () {\n  "
	linesAgreeWithGo(t, before, "\n}\nfunction main(): i32 { f(true, 5); 0 }\n", []string{
		"let o = Some(3); let k = match o { Some(q) => q, None => mk() };",
		"let o = Some(3); let k = match o { Some(q) => [q], None => mk() };",
		"let o = Some(3); let k = if let Some(q) = o { q } else { mk() };",
		"let o = Some(3); let Some(q) = o else { return; }; let k = if on { q } else { mk() };",
		"let o = Some(3); let z: Option[u8] = o; let k = match o { Some(q) => q, None => mk() };",
		"let o = Some(3); let k = match o { Some(q) => { let z: u8 = q; q }, None => mk() };",
		"let o = Some(3); let k: u8 = match o { Some(q) => q, None => mk() };",
		"let o = Some(n); let k = match o { Some(q) => q, None => mk() };",
		"let o = Some(1.5); let k = match o { Some(q) => q, None => mk() };",
		"let o: Result[i32, string] = Ok(3); let k = match o { Ok(q) => q, Err(_) => mk() };",
		"let o = Some((3, n)); let k = match o { Some((a, b)) => a, None => mk() };",
		"let o = Some((3, n)); let k = match o { Some((a, b)) => b, None => mk() };",
		"let o = (3, n); let k = match o { (1, b) => mk(), (a, b) => a };",
		"let o = (3, n); let k = match o { (1, b) => mk(), (a, b) => b };",
		"let o = (3, n); let k = match o { (1, b) => mk(), (a, b) => mk() };",
		"let o = (3, n); let k = match o { (a, b) => if on { a } else { mk() } };",
		"let (a, b) = (3, n); let k = if on { a } else { mk() };",
		"let (a, b) = (3, n); let k = if on { b } else { mk() };",
		"let (a, b) = (3, n); let z: u8 = a; let k = if on { a } else { mk() };",
		"let (a, (b, c)) = (3, (1, n)); let k = if on { b } else { mk() };",
		"let b = Box { v: 1 }; let k = match b { Box { v } => if on { v } else { mk() } };",
		"let b = Box { v: 1 }; let k = match b { Box { v } => if on { b.v } else { mk() } };",
		"let b = Box { v: 1 }; let k = match b { Box { v: 2 } => mk(), Box { v } => v };",
		"let b = Box { v: Some(1) }; let k = match b { Box { v: Some(q) } => q, _ => mk() };",
		"let b = Box { v: 1 }; let Box { v } = b; let k = if on { v } else { mk() };",
		"let b = Box { v: n }; let Box { v } = b; let k = if on { v } else { mk() };",
		"let xs = [1]; for x in xs { let k = if on { x } else { mk() }; }",
		"let xs = [n]; for x in xs { let k = if on { x } else { mk() }; }",
		"let xs = [1]; for x in xs { let k = if on { x } else { mk() }; } let z: u8[] = xs;",
		"let xs = [(1, n)]; for (a, b) in xs { let k = if on { a } else { mk() }; }",
		"let xs = [(1, n)]; for (a, b) in xs { let k = if on { b } else { mk() }; }",
		"for x in 0..3 { let k = if on { x } else { mk() }; }",
		"for x in 0..n { let k = if on { x } else { mk() }; }",
		"let m = Map { \"a\": 1 }; for (a, b) in m { let k = if on { b } else { mk() }; }",
		"let m = Map { \"a\": 1 }; for (a, b) in m { let k = if on { a } else { mk() }; }",
		"let p = 3; let k = match p { 1 => mk(), q => q };",
		"let k = match 3 { 1 => mk(), q => q };",
		"let o = 3; { let o = (o, 1); let k = if on { o } else { mk() }; }",
		"let o = n; { let o = (o, o); let k = if on { o } else { mk() }; }",
		"let b = [n] == [if on { 1 } else { mk() }];",
		"let b = (n, 1) == (if on { 1 } else { mk() }, 2);",
		"let b = [(n, 1)] == [(if on { mk() } else { 1 }, 2)];",
		"let b = [n] == [if on { 300 } else { mk() }];",
	})
}
