package e2ecompiler

import "testing"

const dynEnumPayloadProgram = `import "std/option";
import "std/i32";
struct Foo { n: i32 }
trait Plain { function (self: Self) ok(): i32; }
trait Other { function (self: Self) hi(): string; }
impl Plain for Foo { function (self: Self) ok(): i32 { self.n } }
impl Other for Foo { function (self: Self) hi(): string { f"hi{self.n}" } }
impl Plain for i32 { function (self: Self) ok(): i32 { self + 100 } }
enum En[T] { Is(T), No }
enum Two[A, B] { L(A), R(B), Both(A, B) }
enum Rec[T] { Item { v: T, k: i32 }, Nil }
struct Bx[T] { v: T }
impl[T: Plain] Plain for En[T] { function (self: Self) ok(): i32 { match self { Is(v) => v.ok(), No => 0 } } }
impl[A: Plain, B: Plain] Plain for Two[A, B] { function (self: Self) ok(): i32 { match self { L(a) => a.ok(), R(b) => b.ok() + 1, Both(a, b) => a.ok() * 10 + b.ok() } } }
impl[T: Plain] Plain for Rec[T] { function (self: Self) ok(): i32 { match self { Item { v, k } => v.ok() + k, Nil => 0 } } }
impl[T: Plain] Plain for Bx[T] { function (self: Self) ok(): i32 { self.v.ok() } }
function plain(): dyn Plain { Foo { n: 9 } }
function both(): dyn Plain + Other { Foo { n: 8 } }
function rd[T: Plain](t: T): i32 { t.ok() }
trait Conv[T] { function (self: Self) conv(x: T): T; }
impl Conv[i32] for Foo { function (self: Self) conv(x: i32): i32 { x + self.n } }
impl Conv[string] for Bx[i32] { function (self: Self) conv(x: string): string { x + "!" } }
function ci(): dyn Conv[i32] { Foo { n: 5 } }
function cs(): dyn Conv[string] { Bx { v: 1 } }
function cp(): dyn Conv[i32] + Plain { Foo { n: 4 } }
function pc(): dyn Plain + Conv[i32] { Foo { n: 4 } }
struct Pr[A, B] { a: A, b: B }
impl[A: Plain, B: Plain] Plain for Pr[A, B] { function (self: Self) ok(): i32 { self.a.ok() * 100 + self.b.ok() } }
function apply[T, U](e: En[T], f: (T) => U): En[U] { match e { Is(v) => Is(f(v)), No => No } }
function tried(n: i32): Result[dyn Plain, string] { if n > 0 { Ok(plain()) } else { Err("bad") } }
function main(): i32 {
  let xs: dyn Plain[] = [Is(plain()), Is(Foo { n: 2 }), Both(plain(), 1), Both(3, plain()), Is(both()), 5];
  for x in xs { print(f"{x.ok()}"); }
  let ys: dyn Plain[] = [Item { v: plain(), k: 2 }, Is(Is(plain())), Bx { v: Is(plain()) }, Is(Bx { v: plain() })];
  for y in ys { print(f"{y.ok()}"); }
  let pair: dyn Plain = Pr { a: Both(plain(), 2), b: Is(plain()) };
  print(f"{pair.ok()} {rd(Both(pc(), 3))} {rd(Pr { a: 1, b: both() })}");
  match Is(both()) { Is(v) => print(v.hi()), No => print("none") }
  match Both(ci(), cs()) { Both(a, b) => print(f"{a.conv(1)} {b.conv("x")}"), _ => print("none") }
  match Both(cp(), 3) { Both(a, b) => print(f"{a.conv(1)} {a.ok()} {b}"), _ => print("none") }
  match Both((plain(), 1), [plain(), plain()]) { Both(a, b) => print(f"{a.0.ok()} {b[1].ok()}"), _ => print("none") }
  match Both((x: i32): i32 => x + 1, plain()) { Both(f, p) => print(f"{f(p.ok())}"), _ => print("none") }
  match apply(Is(3), (p: i32): dyn Plain => Foo { n: p }) { Is(v) => print(f"{v.ok()}"), No => print("none") }
  for n in 0..2 { match tried(n) { Ok(p) => print(f"{p.ok()}"), Err(e) => print(e) } }
  0
}
`

// TestDynEnumPayloadRun gives a dyn type to a parameter of a generic enum or
// struct. The name of the instance must give the dyn type back.
func TestDynEnumPayloadRun(t *testing.T) {
	checkConstructorTypeArgsRun(t, dynEnumPayloadProgram, "9\n2\n191\n1039\n8\n105\n11\n9\n9\n9\n19209 143 10108\nhi8\n6 x!\n5 4 3\n9 9\n10\n3\nbad\n9\n")
}
