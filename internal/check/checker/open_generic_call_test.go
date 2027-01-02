package checker

import (
	"strings"
	"testing"
)

func TestOpenGenericCallTakesTheTypeOfItsFirstUse(t *testing.T) {
	const decls = "struct Pairs[K, V] { ks: K[], vs: V[] }\n" +
		"function pairs[K, V](): Pairs[K, V] { return Pairs { ks: [], vs: [] }; }\n" +
		"function (p: Pairs[K, V]) put(k: K, v: V): Pairs[K, V] { return Pairs { ks: p.ks.append(k), vs: p.vs.append(v) }; }\n" +
		"function (p: Pairs[K, V]) size(): i32 { return p.ks.len(); }\n" +
		"function count(p: Pairs[i32, string]): i32 { return p.size(); }\n" +
		"function empty[T](): T[] { return []; }\n" +
		"function total(xs: i64[]): i32 { return xs.len(); }\n" +
		"enum Bag[T] { Nothing, One(T) }\n" +
		"function bag[T](): Bag[T] { return Nothing; }\n" +
		"function (b: Bag[T]) with(x: T): Bag[T] { return One(x); }\n"
	good := []struct{ name, body string }{
		{"method", "function main(): i32 { let p = pairs(); p = p.put(1, 2); return p.size(); }"},
		{"argument", "function main(): i32 { let p = pairs(); return count(p); }"},
		{"return", "function fresh(): Pairs[i32, i32] { let p = pairs(); return p; }\nfunction main(): i32 { return fresh().size(); }"},
		{"array argument", "function main(): i32 { let xs = empty(); return total(xs); }"},
		{"enum method", "function main(): i32 { let b = bag(); b = b.with(\"x\"); return 0; }"},
		{"method in a range loop", "function main(): i32 { let p = pairs(); for i in 0..4 { p = p.put(i * 7, i); } return p.size(); }"},
	}
	for _, c := range good {
		if err := checkSource(t, decls+c.body+"\n"); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	bad := []struct{ name, body, want string }{
		{"no use", "function main(): i32 { let p = pairs(); return 0; }", "could not infer type parameter K for pairs"},
		{"a second use at another type", "function main(): i32 { let p = pairs(); p = p.put(1, 2); p = p.put(\"a\", 3); return 0; }", "expected i32, got string"},
	}
	for _, c := range bad {
		err := checkSource(t, decls+c.body+"\n")
		if err == nil {
			t.Errorf("%s: accepted", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got:\n%v", c.name, c.want, err)
		}
	}
}

// The plain error type of the result has no part that a use must give.
func TestOpenGenericCallBesideAPlainErrorType(t *testing.T) {
	for _, fault := range []string{"struct Fault { at: i32 }\nfunction fault(): Fault { Fault { at: 3 } }\n", "enum Fault { Early, Late(i32) }\nfunction fault(): Fault { Fault.Late(3) }\n"} {
		src := fault + "function fail[T](): Result[T, Fault] { Err(fault()) }\n" +
			"function half(n: i32): Result[i32, Fault] { let none = fail(); if n < 0 { return none; } Ok(n / 2) }\n" +
			"function main(): i32 { match half(4) { Ok(n) => { return n; }, Err(_) => { return 1; } } }\n"
		if err := checkSource(t, src); err != nil {
			t.Errorf("%s: %v", fault, err)
		}
	}
}

func TestDestinationBindsACallInsideItsValue(t *testing.T) {
	const decls = "struct El[M] { kids: El[M][], tap: Option[M], pad: f64 }\n" +
		"function text[M](s: string): El[M] { return El { kids: [], tap: None, pad: 0.0 }; }\n" +
		"function column[M](kids: El[M][]): El[M] { return El { kids: kids, tap: None, pad: 0.0 }; }\n" +
		"function button[M](s: string, m: M): El[M] { return El { kids: [], tap: Some(m), pad: 0.0 }; }\n" +
		"function (e: El[M]) padded(v: f64): El[M] { return El { ...e, pad: v }; }\n" +
		"function space[M](): El[M] { return El { kids: [], tap: None, pad: 0.0 }; }\n" +
		"function (e: El[M]) on(m: M): El[M] { return El { ...e, tap: Some(m) }; }\n" +
		"function (e: El[M]) made(f: (string) => M): El[M] { return El { ...e, tap: Some(f(\"x\")) }; }\n" +
		"enum Msg { Inc, Dec }\n"
	const end = "\nfunction main(): i32 { return 0; }\n"
	good := []struct{ name, body string }{
		{"receiver", "function view(): El[Msg] { let e: El[Msg] = text(\"a\").padded(2.0); return e; }"},
		{"receiver of a receiver", "function view(): El[Msg] { return text(\"a\").padded(1.0).padded(2.0); }"},
		{"receiver in a generic function", "function wide[M](s: string): El[M] { return column([text(s).padded(1.0)]).padded(6.0).padded(7.0); }\nfunction view(): El[Msg] { return wide(\"a\"); }"},
		{"receiver in a generic function with a parameter of another name", "function wide[T](s: string): El[T] { return column([text(s).padded(1.0)]).padded(6.0).padded(7.0); }\nfunction view(): El[Msg] { return wide(\"a\"); }"},
		{"receivers in an array argument", "function view(): El[Msg] { return column([text(\"a\").padded(1.0), button(\"+\", Inc).padded(2.0)]).padded(3.0); }"},
		{"struct update base", "function view(): El[Msg] { return El { ...text(\"a\"), pad: 1.0 }; }"},
		{"struct update base in a generic function", "function wide[M](s: string): El[M] { return El { ...text(s), pad: 1.0 }; }\nfunction view(): El[Msg] { return wide(\"a\"); }"},
		{"call with no argument after the first element", "function view(): i32 { let xs = [button(\"+\", Inc), space()]; return xs.len(); }"},
		{"call with no argument in an array argument", "function view(): i32 { let e = column([button(\"+\", Inc), space(), button(\"-\", Dec)]).padded(1.0); return 0; }"},
		{"call with no argument before the first element with arguments", "function view(): i32 { let e = column([space(), space(), button(\"+\", Inc)]).padded(1.0); return 0; }"},
		{"method argument binds the receiver with no destination", "function view(): i32 { let e = text(\"a\").on(Inc); return 0; }"},
		{"method argument binds the receiver", "function view(): i32 { let e = column([text(\"a\").on(Inc)]); return 0; }"},
		{"function argument binds the receiver of a chain", "function view(): i32 { let e = column([text(\"a\").made((s: string): Msg => Dec).on(Inc)]).padded(1.0); return 0; }"},
		{"tuple element", "function view(): El[Msg] { let p: (El[Msg], i32) = (text(\"a\").padded(5.0), 1); return p.0; }"},
	}
	for _, c := range good {
		if err := checkSource(t, decls+c.body+end); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	bad := []struct{ name, body, want string }{
		{"receiver with no destination", "function view(): i32 { let e = text(\"a\").padded(1.0); return 0; }", "could not infer type parameter M for text"},
		{"array with no destination", "function view(): i32 { let e = [text(\"a\")]; return 0; }", "could not infer type parameter M for text"},
	}
	for _, c := range bad {
		err := checkSource(t, decls+c.body+end)
		if err == nil {
			t.Errorf("%s: accepted", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got:\n%v", c.name, c.want, err)
		}
	}
}

// Each parameter type is the destination of its argument. Through the
// receiver of a method call, it binds the type parameter of a generic call
// whose arguments leave it open, such as the T of `of2([])` (#20367).
func TestParameterTypeBindsTheReceiverOfAnArgument(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function (t: Two[T]) first(): T { return t.v[0]; }\n" +
		"function (t: Two[T]) all(): T[] { return t.v; }\n" +
		"function (t: Two[T]) me(): Two[T] { return t; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function t8(x: u8): u8 { return x; }\n" +
		"function ta(x: u8[]): i32 { return 0; }\n"
	for _, body := range []string{
		"print(t8(of2([]).first()));",
		"print(t8(of2([]).me().first()));",
		"print(t8(id(of2([]).first())));",
		"print(ta(of2([]).all()));",
		"let x: u8 = of2([]).first(); print(x);",
		"let y: u8[] = of2([]).all(); print(y.len());",
	} {
		if err := checkSource(t, decls+"function main(): () { "+body+" }\n"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, c := range []struct{ body, want string }{
		{"print(id(of2([]).first()));", "could not infer type parameter T for of2"},
		{"print(t8(of2([\"a\"]).first()));", "argument 1 to \"t8\": expected u8, got string"},
	} {
		err := checkSource(t, decls+"function main(): () { "+c.body+" }\n")
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want only %q, got: %v", c.body, c.want, err)
		}
	}
}

// A parameter type is also the destination of each value that a value block
// argument gives. It binds the type parameter of a generic call there, as it
// does for a call that is the argument itself (#21159).
func TestParameterTypeBindsACallThatAValueBlockArgumentGives(t *testing.T) {
	const decls = "function zero[T](): T[] { return []; }\n" +
		"function dflt[T](): Option[T] { return None; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function take(xs: i64[]): i32 { return xs.len(); }\n" +
		"function pick(o: Option[i64]): i32 { return 0; }\n"
	for _, body := range []string{
		"print(take(match (c) { 0 => zero(), _ => zero() }));",
		"print(take(if (c == 0) { zero() } else { zero() }));",
		"print(take(match ((c, c)) { (0, _) => zero(), _ => zero() }));",
		"print(take({ let n = c; if (n == 0) { zero() } else { zero() } }));",
		"print(take(match (c) { 0 => zero(), _ => match (c) { 1 => zero(), _ => [5] } }));",
		"print(pick(match (c) { 0 => dflt(), _ => Some(2) }));",
	} {
		if err := checkSource(t, decls+"function main(): () { let c = 1; "+body+" }\n"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, c := range []struct{ body, want string }{
		{"print(id(match (c) { 0 => zero(), _ => zero() }).len());", "could not infer type parameter T for zero"},
		{"print(take(match (c) { 0 => zero(), _ => [\"a\"] }));", "match arms have incompatible types: i64[] vs string[]"},
	} {
		err := checkSource(t, decls+"function main(): () { let c = 1; "+c.body+" }\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got: %v", c.body, c.want, err)
		}
	}
}

// An open call in an argument does not bind the type parameter of the call
// around it. A later argument or the first typed use of the local binds it.
// Otherwise the innermost open call has the E040, and the result has no type
// (#20368).
func TestOpenCallInAnArgumentBindsNothing(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n" +
		"function wrap[T](t: Two[T]): Two[T] { return t; }\n" +
		"function both[T](a: Two[T], b: Two[T]): T { return b.v[0]; }\n"
	good := []struct{ name, body string }{
		{"later argument", "function main(): () { let x: u8 = 3; let p = both(of2([]), of2([x])); let n: u8 = p; }"},
		{"later argument through a call", "function main(): () { let p = both(wrap(of2([])), of2([1u8])); let n: u8 = p; }"},
		{"later argument in a generic function", "function f[T](x: T): T { return both(of2([]), of2([x])); }\nfunction main(): () { let n: u8 = f(1u8); }"},
		{"destination", "function main(): () { let n: u8 = get2(wrap(of2([]))); }"},
		{"annotated use", "function main(): () { let b = get2(of2([])); let n: u8 = b; }"},
		{"annotated use of two open arguments", "function main(): () { let d = both(of2([]), of2([])); let m: u8 = d; }"},
		{"use in a generic function", "function f[T](x: T): () { let b = get2(of2([])); let n: u8 = b; }\nfunction main(): () { f(1); }"},
	}
	for _, c := range good {
		if err := checkSource(t, decls+c.body+"\n"); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	bad := []struct{ name, body, want string }{
		{"operator use", "function main(): () { let b = get2(of2([])); print(b + 1); }", "6:39: could not infer type parameter T for of2"},
		{"operator use through a call", "function main(): () { let b = get2(wrap(of2([]))); print(b + 1); }", "6:44: could not infer type parameter T for of2"},
	}
	for _, c := range bad {
		err := checkSource(t, decls+c.body+"\n")
		if err == nil {
			t.Errorf("%s: accepted", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) || diagCount(err) != 1 {
			t.Errorf("%s: want only %q, got:\n%v", c.name, c.want, err)
		}
	}
}

// A local that holds a nested open call settles at its first typed use: a
// bare type parameter of the outer call, or an element of an array beside a
// typed element. A typed sibling of a join settles a nested open call in
// place too (#20368, #20601).
func TestFirstTypedUseSettlesANestedOpenCallLocal(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n" +
		"function mk0[U](): U { return mk0(); }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"struct El[M] { kids: El[M][], tap: Option[M] }\n" +
		"enum Msg { A, B }\n" +
		"function leaf[M](): El[M] { return El { kids: [], tap: None }; }\n" +
		"function row[M](kids: El[M][]): El[M] { return El { kids: kids, tap: None }; }\n"
	for _, body := range []string{
		"let o = id(mk0()); let n: u8 = o;",
		"let x: u8 = 3; let o = id(mk0()); let d = [o, x];",
		"let h = row([leaf()]); let t = row([h, El { kids: [], tap: Some(Msg.A) }]);",
		"let t = row([El { kids: [], tap: Some(Msg.A) }, row([leaf()])]);",
		"let x: u8 = 3; let d = [get2(of2([])), x];",
		"let x: u8 = 3; let d = [id(mk0()), x];",
	} {
		if err := checkSource(t, decls+"function main(): () { "+body+" }\n"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// An open call under a method chain in an argument takes the type that the
// outer call binds. A nested open call that no use can settle has one E040,
// and its result has no type (#20368).
func TestOuterCallBindsAnOpenCallInItsArgument(t *testing.T) {
	const decls = "struct El[M] { kids: El[M][], tap: Option[M] }\n" +
		"enum Msg { A, B }\n" +
		"function text[M](s: string): El[M] { return El { kids: [], tap: None }; }\n" +
		"function row[M](kids: El[M][]): El[M] { return El { kids: kids, tap: None }; }\n" +
		"function column[M](kids: El[M][]): El[M] { return El { kids: kids, tap: None }; }\n" +
		"function (e: El[M]) wide(): El[M] { return e; }\n" +
		"function (e: El[M]) sized(n: f64): El[M] { return e; }\n" +
		"struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n"
	const good = "function main(): () { let c: El[Msg] = El { kids: [], tap: Some(Msg.A) }; " +
		"let card = row([c, column([text(\"a\").sized(15.0), text(\"b\")]).wide(), c]); }\n"
	if err := checkSource(t, decls+good); err != nil {
		t.Errorf("method chain in an argument: %v", err)
	}
	err := checkSource(t, decls+"function main(): () { print(get2(of2([])) + 1); }\n")
	const want = "11:37: could not infer type parameter T for of2"
	if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), want) {
		t.Errorf("nested open call: want only %q, got: %v", want, err)
	}
}

// An open call in an argument of a generic call is held as its own open
// call when the parameter of the argument is still open. The outer call
// settles it when the outer call binds that parameter, or when a use settles
// the outer call. When nothing settles it, the held call has the only E040.
// A typed value beside the outer call in a join settles the two calls.
func TestOpenCallHeldInAnArgument(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function id2[T](x: T, y: T): T { return x; }\n" +
		"function none[U](): U[] { return []; }\n" +
		"function take(t: Two[u8]): i32 { return 0; }\n"
	for _, body := range []string{
		"let o = id(of2([])); let n: Two[u8] = o;",
		"let e = id(none()); let w: u8[] = e;",
		"let o = id(id(of2(none()))); let n: Two[u8] = o;",
		"let x: Two[u8] = of2([]); let o = id2(of2([]), x);",
		"let x: Two[u8] = of2([]); print(id2(of2([]), x).v.len());",
		"let o = id2(of2([]), of2([])); let n: Two[u8] = o;",
		"let o = id(of2([])); let n = take(o);",
		"let x: u8 = 1; let o = id2(none(), [x]);",
		"let x: Two[u8] = of2([]); let d = [id(of2([])), x];",
	} {
		if err := checkSource(t, decls+"function main(): () { "+body+" }\n"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, c := range []struct{ body, want string }{
		{"let o = id(of2([]));", "8:37: could not infer type parameter T for of2"},
		{"let o = id(of2([])); let n: u8 = o;", "8:37: could not infer type parameter T for of2"},
		{"print(get2(id(of2([]))) + 1);", "8:40: could not infer type parameter T for of2"},
	} {
		err := checkSource(t, decls+"function main(): () { "+c.body+" }\n")
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want only %q, got: %v", c.body, c.want, err)
		}
	}
}

// A read of a generic call in an argument, or in an arm of an argument, takes
// the type of the destination. A value that has a type keeps it.
func TestReadOfACallInAnArgumentTakesTheFloatOfTheDestination(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function wrap[T](x: T): Box[T] { return Box { v: x }; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function two[T](x: T, y: T): T { return x; }\n"
	for _, c := range []struct{ value, want string }{
		{"wrap(id(wrap(8.5).v)).v", ""},
		{"wrap(two(wrap(8.5).v, 2.5)).v", ""},
		{"wrap(match (c) { true => wrap(10.5).v, _ => 2.5 }).v", ""},
		{"wrap(if (c) { 2.5 } else { wrap(10.5).v }).v", ""},
		{"wrap(id(wrap(d).v)).v", "expected f32, got f64"},
		{"wrap(two(wrap(d).v, 2.5)).v", "expected f32, got f64"},
		{"wrap(if (c) { wrap(d).v } else { 2.5 }).v", "expected f32, got f64"},
	} {
		err := checkSource(t, decls+"function main(): () { let c = true; let d: f64 = 0.5; let r: f32 = "+c.value+"; print(r); }\n")
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", c.value, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: want %q, got: %v", c.value, c.want, err)
		}
	}
}
