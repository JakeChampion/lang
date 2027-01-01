package e2ecompiler

import "testing"

// A later use gives its type to each literal and each literal local that a
// struct in an array literal or a value block joins (#22537).
func TestSelfHostCheckStructJoinLaterUseAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct P2[A, B] { a: A, b: B }\nstruct Bx[T] { v: T }\n" +
		"function (b: Bx[T]) got(): T { b.v }\nfunction take(a: u64): i32 { 0 }\nfunction tb(a: Bx[u64]): i32 { 0 }\n" +
		"function main(): i32 {\n  let c = true;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1].v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1].v; let q: u64 = z; let r: i32 = t.v;",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1].v; let q: u64 = z; let r: u64 = t.v;",
		"let t = [3]; let z = [t, [50]][1][0]; let q: u64 = z; let r: i32 = t[0];",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][0].v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1]; let q: u64 = z.v;",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1]; tb(z);",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1]; tb(t); take(z.v);",
		"let t = Some(3); let z = [t, Some(50)][1]; let q: Option[u64] = z;",
		"let t = Bx { v: 3 }; let z = [t, t][1].v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = [Bx { v: 50 }, t][1].got(); let q: u64 = z;",
		"let t = P2 { a: 3, b: 4 }; let z = [t, P2 { a: 5, b: 6 }][1].a; let q: u64 = z; let r: i32 = t.b;",
		"let t = P2 { a: 3, b: 4 }; let z = [t, P2 { a: 5, b: 6 }][1]; let q: u64 = z.a; let r: u8 = z.b;",
		"let t = Bx { v: 3.5 }; let z = [t, Bx { v: 5.5 }][1].v; let q: f32 = z;",
		"let t = Bx { v: 3.5 }; let z = [t, Bx { v: 5.5 }][1]; let q: f32 = z.v;",
		"let t = Bx { v: 3 }; let z = (if c { t } else { Bx { v: 50 } }).v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = if c { t } else { Bx { v: 50 } }; let q: u64 = z.v;",
		"let t = Bx { v: 3 }; let z = (if c { t } else { Bx { v: 50 } }).got(); let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = (if c { Bx { v: 50 } } else { t }).got(); let q: u64 = z;",
		"let t = Some(3); let z = (if c { t } else { Some(50) }).unwrap_or(1); let q: u64 = z;",
		"let z = (if c { Some(3) } else { Some(50) }).unwrap_or(1); let q: u64 = z;",
		"let z = (if c { Bx { v: 3 } } else { Bx { v: 50 } }).got(); let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = (t, 1).0.v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = (t, Bx { v: 50 }).1.v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1].v; take(z);",
		"let t = Bx { v: 3 }; let z = [t, Bx { v: 50 }][1].got(); take(z + 1);",
		"let t = [Bx { v: 3 }]; let z = [t, [Bx { v: 50 }]][1][0].v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = [[t], [Bx { v: 50 }]][1][0].v; let q: u64 = z;",
		"let t = Bx { v: 3 }; let z = (if c { t } else { Bx { v: 50 } }); let y = z.got(); let q: u64 = y;",
		"let t = Bx { v: 3 }; let z = (if c { t } else { t }).got(); let q: u64 = z;",
		"let t = Some(3); let z = (if c { t } else { Some(50) }).unwrap_or(1); let q: u64 = z; let r: Option[u64] = t;",
		"let t = Bx { v: 3 }; let z = (if c { t } else { Bx { v: 50 } }).got(); let q: i32 = z;",
		"let t = Bx { v: 3 }; let z = { print(1); t }.got(); let q: u64 = z;",
		"let t = Bx { v: 3 }; let y = [t, Bx { v: 50 }]; let q: u64 = t.v;",
		"let t = Bx { v: 3 }; let y = [Bx { v: 50 }, t, Bx { v: 60 }]; let q: u64 = y[0].v;",
		"let t = (3, 1); let y = [(4, 2), t]; let q: u64 = y[0].0; let r: u8 = t.1;",
		"let t = Some(3); let y = [Some(4), t, None]; let q: Option[u64] = y[0];",
		"let t = Bx { v: 3 }; let y = [(t, 1), (Bx { v: 50 }, 2)]; let q: u64 = y[0].0.v; let r: u8 = y[1].1;",
		"let t = Bx { v: 3 }; let u = Bx { v: 4 }; let y = [t, Bx { v: 50 }, u]; let q: u64 = u.v;",
		"let t = Bx { v: 3.5 }; let y = [Bx { v: 1.5 }, t]; let q: f32 = t.v;",
		"let t = Bx { v: [3] }; let y = [Bx { v: [5] }, t][0].v[0]; let q: u64 = y;",
		"let t = Bx { v: Bx { v: 3 } }; let y = [Bx { v: Bx { v: 50 } }, t][0].v.v; let q: u64 = y;",
		"let t = P2 { a: 3, b: 1.5 }; let y = [P2 { a: 5, b: 2.5 }, t][0]; let q: u64 = y.a; let r: f32 = y.b;",
		"let n: u64 = 3; let t = Bx { v: n }; let y = [Bx { v: 50 }, t][0].v; let q: u64 = y;",
	})
}
