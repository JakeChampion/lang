package e2eharness

import (
	"os"
	"path/filepath"
	"testing"
)

// GenericValueLocalProgram has a `match` on a tuple, on a nested pattern and
// on a struct pattern, and an `if let` chain, in each position that gives a
// destination to a value. The parser keeps the value of such a form in a
// local. Only the destination gives the type argument of the generic calls
// that the form stores there.
const GenericValueLocalProgram = `struct El[M] { n: i32 }
struct Box[M] { kid: El[M], tag: i32 }
struct P { a: i32, b: i32 }
struct Hold { xs: i64[] }
function leaf[M](s: string): El[M] { return El { n: s.len() }; }
function els[M](s: string): El[M][] { return [El { n: s.len() }]; }
function one[M](kid: El[M]): El[M] { return El { n: kid.n + 100 }; }
function two[M](a: El[M], b: El[M]): El[M] { return El { n: a.n * 10 + b.n }; }
function column[M](kids: El[M][]): El[M] { return El { n: kids.len() as i32 * 10 + kids[0].n }; }
function unbox[M](b: Box[M]): El[M] { return b.kid; }
function opt[M](o: Option[El[M]]): El[M] { return match (o) { Some(e) => e, None => El { n: 0 } }; }
function (e: El[M]) wrap(kid: El[M]): El[M] { return El { n: e.n * 10 + kid.n }; }
function zero[T](): T[] { return []; }
function unit[T](x: T): T { return x; }
function none_of[T](): Option[T] { return None; }
enum Other { C }
enum Sh { Dot, Rect(i32, i32) }

function by_arg(c: i32): i32 {
    let k: El[Other] = one(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") });
    return k.n;
}
function by_nested_call(c: i32): i32 {
    let k: El[Other] = one(one(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }));
    return k.n;
}
function by_return(c: i32): El[Other] { return one(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }); }
function by_assign(c: i32): i32 {
    let k: El[Other] = leaf("x");
    k = one(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") });
    return k.n;
}
function by_written(c: i32): i32 {
    let k = one[Other](match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") });
    return k.n;
}
function by_two(c: i32): i32 {
    let k: El[Other] = two(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }, match ((c, 1)) { (1, 1) => leaf("ccc"), _ => leaf("dddd") });
    return k.n;
}
function by_payload_pattern(s: Sh): i32 {
    let k: El[Other] = one(match (s) { Rect(0, _) => leaf("a"), Rect(_, w) => leaf("bb"), Dot => leaf("ccc") });
    return k.n;
}
function in_if(c: i32): i32 {
    let k: El[Other] = one(if (c == 0) { leaf("a") } else { one(match ((c, c)) { (1, _) => leaf("bb"), _ => leaf("ccc") }) });
    return k.n;
}
function in_match(c: i32): i32 {
    let k: El[Other] = match (c) { 0 => leaf("a"), _ => one(match ((c, c)) { (1, _) => leaf("bb"), _ => leaf("ccc") }) };
    return k.n;
}
function by_method(c: i32): i32 {
    let base: El[Other] = leaf("x");
    let k = base.wrap(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") });
    return k.n;
}
function in_array_arg(c: i32): i32 {
    let k: El[Other] = column([match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }, leaf("z")]);
    return k.n;
}
function in_field_arg(c: i32): i32 {
    let k: El[Other] = unbox(Box { kid: match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }, tag: 1 });
    return k.n;
}
function in_payload_arg(c: i32): i32 {
    let k: El[Other] = opt(Some(match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }));
    return k.n;
}
function in_array(c: i32): i32 {
    let k: El[Other][] = [match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }, leaf("z")];
    return k[0].n;
}
function in_field(c: i32): i32 {
    let k: Box[Other] = Box { kid: match ((c, c)) { (0, _) => leaf("a"), _ => leaf("bb") }, tag: 1 };
    return k.kid.n;
}
function arrays(c: i32): i32 {
    let k: i64[][] = [match ((c, c)) { (0, _) => zero(), _ => zero[i64]().append(7) }, zero()];
    return k.len() * 10 + k[0].len();
}
function options(c: i32): i32 {
    let k: Option[i64][] = [match ((c, c)) { (0, _) => none_of(), _ => Some(4) }];
    return match (k[0]) { Some(v) => v as i32, None => 9 };
}
function in_plain_field(c: i32): i32 {
    let k = Hold { xs: match ((c, c)) { (0, _) => zero(), _ => zero[i64]().append(7) } };
    return k.xs.len() + 1;
}
function in_tuple(c: i32): i32 {
    let k: (i64[], i32) = (match ((c, c)) { (0, _) => zero(), _ => zero[i64]().append(7) }, 1);
    return k.0.len() + k.1;
}
function in_payload(c: i32): i32 {
    let k: Option[i64[]] = Some(match ((c, c)) { (0, _) => zero(), _ => zero[i64]().append(7) });
    return match (k) { Some(xs) => xs.len() + 1, None => 0 };
}
function mixed(c: i32): i32 {
    let k: El[Other][][] = [match ((c, c)) { (0, _) => zero(), (1, _) => els("ab"), _ => [leaf("abc"), leaf("d")] }];
    return k[0].len() + 1;
}
function nested(c: i32): i32 {
    let k: i64[][] = [match ((c, c)) { (0, _) => zero(), _ => match ((c, 1)) { (1, 1) => zero[i64]().append(7), _ => zero() } }];
    return k[0].len() + 1;
}
function scalars(c: i32): i64 {
    let k: i64[] = [match ((c, c)) { (0, _) => unit(1), _ => unit(2) }];
    return k[0];
}
function strings(c: i32): i32 {
    let k: string[] = [match ((c, c)) { (0, _) => unit("a"), _ => "bb" }];
    return k[0].len();
}
function nested_pattern(o: Option[(i32, i32)]): i32 {
    let k: i64[][] = [match (o) { Some((0, x)) => zero(), Some((a, b)) => zero[i64]().append(a as i64), None => zero() }];
    return k[0].len() + 1;
}
function struct_pattern(p: P): i32 {
    let k: Option[i64][] = [match (p) { P { a: 0, b } => none_of(), P { a, b: 0 } => Some(a as i64), _ => none_of() }];
    return match (k[0]) { Some(v) => v as i32, None => 9 };
}
function if_let_chain(c: i32, o: Option[i32]): i32 {
    let k: i64[][] = [if let Some(v) = o { zero[i64]().append(v as i64) } else if (c == 0) { zero() } else { zero() }];
    return k[0].len() + 1;
}
function take(xs: i64[]): i32 { return xs.len(); }
function plain_arg(c: i32): i32 { return take(match ((c, c)) { (0, _) => zero(), _ => zero() }) + c + 1; }
function plain_arg_scalar(c: i32): i32 { return take(match (c) { 0 => zero(), _ => zero() }) + c + 1; }
function plain_arg_if(c: i32): i32 { return take(if (c == 0) { zero() } else { zero() }) + c + 1; }
function owned(xs: string[]): string[][] { return [match ((xs.len(), 1)) { (0, _) => zero(), _ => xs }]; }

function main(): i32 {
    if (by_arg(0) != 101 || by_arg(1) != 102) { return 1; }
    if (by_nested_call(0) != 201 || by_nested_call(1) != 202) { return 2; }
    if (by_return(0).n != 101 || by_return(1).n != 102) { return 3; }
    if (by_assign(0) != 101 || by_assign(1) != 102) { return 4; }
    if (by_written(0) != 101 || by_written(1) != 102) { return 5; }
    if (by_two(0) != 14 || by_two(1) != 23) { return 6; }
    if (by_payload_pattern(Rect(0, 1)) != 101 || by_payload_pattern(Rect(2, 3)) != 102 || by_payload_pattern(Dot) != 103) { return 7; }
    if (in_if(0) != 101 || in_if(1) != 202 || in_if(2) != 203) { return 8; }
    if (in_match(0) != 1 || in_match(1) != 102 || in_match(2) != 103) { return 9; }
    if (by_method(0) != 11 || by_method(1) != 12) { return 10; }
    if (in_array_arg(0) != 21 || in_array_arg(1) != 22) { return 11; }
    if (in_field_arg(0) != 1 || in_field_arg(1) != 2) { return 12; }
    if (in_payload_arg(0) != 1 || in_payload_arg(1) != 2) { return 13; }
    if (in_array(0) != 1 || in_array(1) != 2) { return 14; }
    if (in_field(0) != 1 || in_field(1) != 2) { return 15; }
    if (arrays(0) != 20 || arrays(1) != 21) { return 16; }
    if (options(0) != 9 || options(1) != 4) { return 17; }
    if (in_plain_field(0) != 1 || in_plain_field(1) != 2) { return 18; }
    if (in_tuple(0) != 1 || in_tuple(1) != 2) { return 19; }
    if (in_payload(0) != 1 || in_payload(1) != 2) { return 20; }
    if (mixed(0) != 1 || mixed(1) != 2 || mixed(2) != 3) { return 21; }
    if (nested(0) != 1 || nested(1) != 2 || nested(2) != 1) { return 22; }
    if (scalars(0) != 1 || scalars(1) != 2) { return 23; }
    if (strings(0) != 1 || strings(1) != 2) { return 24; }
    if (nested_pattern(Some((0, 1))) != 1 || nested_pattern(Some((2, 3))) != 2 || nested_pattern(None) != 1) { return 25; }
    if (struct_pattern(P { a: 0, b: 1 }) != 9 || struct_pattern(P { a: 4, b: 0 }) != 4 || struct_pattern(P { a: 5, b: 5 }) != 9) { return 26; }
    if (if_let_chain(0, Some(1)) != 2 || if_let_chain(0, None) != 1 || if_let_chain(1, None) != 1) { return 27; }
    let a = owned(["x", "yy"]);
    let b = owned(zero());
    if (a[0].len() != 2 || a[0][1].len() != 2 || b[0].len() != 0) { return 28; }
    if (plain_arg(0) != 1 || plain_arg(1) != 2 || plain_arg_scalar(0) != 1 || plain_arg_scalar(1) != 2) { return 29; }
    if (plain_arg_if(0) != 1 || plain_arg_if(1) != 2) { return 30; }
    return 0;
}
`

func WriteGenericValueLocalProgram(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(GenericValueLocalProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
