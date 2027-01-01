package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// The view escape rules E063 and E065 are in the self-host checker only (#16331).
const arrayLiteralFitsViewFieldDecls = `struct H { xs: [i32] }
struct G[T] { xs: [T] }
`

const bytesOfLocalStringEscapeRejectedDecls = `struct H { bytes: [u8] }
function of_param(s: string): [u8] { return s.as_bytes(); }
`

const strCalleeEscapeRejectedDecls = `function mk(): string { return "a" + "b"; }
function id_view(s: str): str { return s; }
function hop2(s: str): str { return id_view(s); }
function rec(s: str, n: i32): str { if (n <= 0) { return s; } return rec(s, n - 1); }
function (s: string) view(): str { return s; }
`

const strCalleeEscapeAllowedDecls = `function mk(): string { return "a" + "b"; }
function id_view(s: str): str { return s; }
function second(a: str, b: str): str { return b; }
function lit_only(a: str): str { return "x"; }
function (s: string) view(): str { return s; }
`

const strFieldDecls = `struct T { text: string, n: i32 }
struct Outer { inner: T, n: i32 }
function mk(): T { return T { text: "a" + "b", n: 0 }; }
function head(t: T, k: i32): str { return slice_unchecked(t.text, 0, k); }
`

const sliceCalleeEscapeRejectedDecls = `function id_sl(x: [i32]): [i32] { return x; }
function hop(x: [i32]): [i32] { return id_sl(x); }
function second(a: [i32], b: [i32]): [i32] { return b; }
function idarr(x: i32[]): i32[] { return x; }
function (xs: T[]) win(): [T] { return xs[0:1]; }
`

const sliceCalleeEscapeAllowedDecls = `function id_sl(x: [i32]): [i32] { return x; }
function second(a: [i32], b: [i32]): [i32] { return b; }
function mkarr(): i32[] { let a: i32[] = [1, 2, 3]; return a; }
function (xs: T[]) win(): [T] { return xs[0:1]; }
`

const slicedTemporaryRejectedDecls = `function mkarr(): i32[] { let a: i32[] = [1, 2, 3]; return a; }
function fresharr(): i32[] { return [1, 2, 3]; }
function mkstr(): string { return "a" + "b"; }
function (s: string) own_copy(): string { return s + ""; }
`

const sliceEscapeThroughPartDecls = `struct Own { items: i32[], n: i32 }
struct H { v: [i32] }
struct Deep { o: Own }
function mk(n: i32): Own { return Own { items: [n, n], n: n }; }
function get(h: H): [i32] { return h.v; }
function id(o: Own): Own { return o; }
`

const slicedTemporaryAllowedDecls = `function idstr(s: string): string { return s; }
function lit(): string { return "hello"; }
`

const sliceOfOwnedCallResultRejectedDecls = `struct Own { items: i32[], n: i32 }
struct Deep { rows: i32[][] }
function idarr(x: i32[]): i32[] { return x; }
function pick(o: Own): i32[] { return o.items; }
function id(o: Own): Own { return o; }
function rows(o: Deep): i32[][] { return o.rows; }
function idstr(s: string): string { return s; }
function win(x: i32[]): [i32] { return x[0:2]; }
`

// An empty code is a program that the checker accepts.
var viewEscapeCases = []struct{ name, decls, src, code string }{
	{"array_literal_fits_view_field_1", arrayLiteralFitsViewFieldDecls, `function f(): H[] { return [H { xs: [1, 2] }]; }`, "E063"},
	{"array_literal_fits_view_field_2", arrayLiteralFitsViewFieldDecls, `function f(): Option[H] { let v: [i32] = [1]; return Some(H { xs: v }); }`, "E063"},
	{"bytes_of_local_string_escape_rejected_1", bytesOfLocalStringEscapeRejectedDecls, `function f(): [u8] { let s: string = "a" + "b"; return s.as_bytes(); }`, "E063"},
	{"bytes_of_local_string_escape_rejected_2", bytesOfLocalStringEscapeRejectedDecls, `function f(): H { let s: string = "a" + "b"; return H { bytes: s.as_bytes() }; }`, "E063"},
	{"bytes_of_local_string_escape_rejected_3", bytesOfLocalStringEscapeRejectedDecls, `function f(): [u8] { let s: string = "ab" + "c"; return s.as_bytes()[1:]; }`, "E063"},
	{"bytes_of_local_string_escape_rejected_4", bytesOfLocalStringEscapeRejectedDecls, `function f(): [u8] { let s: string = "a" + "b"; return of_param(s); }`, "E063"},
	{"bytes_of_local_string_escape_rejected_5", bytesOfLocalStringEscapeRejectedDecls, `function f(): [u8] { let s = "a" + "b"; return s.as_bytes(); }`, "E063"},
	{"bytes_of_local_string_escape_rejected_6", bytesOfLocalStringEscapeRejectedDecls, `function f(s: string): H { return H { bytes: s.as_bytes() }; }`, ""},
	{"bytes_of_local_string_escape_rejected_7", bytesOfLocalStringEscapeRejectedDecls, `function f(): [u8] { return "abc".as_bytes(); }`, ""},
	{"bytes_of_local_string_escape_rejected_8", bytesOfLocalStringEscapeRejectedDecls, `function f(s: string): [u8] { return of_param(s); }`, ""},
	{"bytes_of_local_string_escape_rejected_9", bytesOfLocalStringEscapeRejectedDecls, `function f(p: string): [u8] { let s: string = "a" + "b"; s = p; return s.as_bytes(); }`, ""},
	{"slice_escape_rejected_1", "", `function f(): [i32] { let xs: i32[] = [1, 2, 3]; return xs[0:2]; }`, "E063"},
	{"slice_escape_rejected_2", "", `function f(): [i32] { return [1, 2, 3][0:2]; }`, "E063"},
	{"slice_escape_rejected_3", "", `function f(): [i32] { let xs: i32[] = [1, 2, 3]; let s = xs[0:2]; return s; }`, "E063"},
	{"slice_escape_rejected_4", "", `function f(): [i32] { let xs: i32[] = [1, 2, 3]; let s = xs[0:3]; return s[0:2]; }`, "E063"},
	{"slice_escape_rejected_5", "", `function f(): [i32] { return [1, 2, 3]; }`, "E063"},
	{"slice_escape_rejected_6", "", `function f(): [i32] { return []; }`, "E063"},
	{"slice_escape_rejected_7", "", `function f(): [string] { return ["a"]; }`, "E063"},
	{"slice_escape_rejected_8", "", `function f[T](x: T): [T] { return [x]; }`, "E063"},
	{"aggregate_view_escape_rejected_1", "", `struct H { xs: [i32] } function f(): H { let a: i32[] = [1, 2, 3]; return H { xs: a[0:2] }; }`, "E063"},
	{"aggregate_view_escape_rejected_2", "", `struct H { xs: [i32] } function f(): H { return H { xs: [1, 2, 3][0:2] }; }`, "E063"},
	{"aggregate_view_escape_rejected_3", "", `struct H { xs: [i32] } function f(): H { let a: i32[] = [1, 2, 3]; let h: H = H { xs: a[0:2] }; return h; }`, "E063"},
	{"aggregate_view_escape_rejected_4", "", `struct H { xs: [i32], n: i32 } function f(h: H): H { let a: i32[] = [1, 2, 3]; return H { ...h, xs: a[0:2] }; }`, "E063"},
	{"aggregate_view_escape_rejected_5", "", `function f(): ([i32], i32) { let a: i32[] = [1, 2, 3]; return (a[0:2], 1); }`, "E063"},
	{"aggregate_view_escape_rejected_6", "", `enum E { V([i32]), N } function f(): E { let a: i32[] = [1, 2, 3]; return E.V(a[0:2]); }`, "E063"},
	{"aggregate_view_escape_rejected_7", "", `function f(): Option[[i32]] { let a: i32[] = [1, 2, 3]; return Some(a[0:2]); }`, "E063"},
	{"aggregate_view_escape_rejected_8", "", `function f(): [i32][] { let a: i32[] = [1, 2, 3]; return [a[0:2]]; }`, "E063"},
	{"aggregate_view_escape_rejected_9", "", `struct B[T] { v: T } function f(): B[[i32]] { let a: i32[] = [1, 2, 3]; return B { v: a[0:2] }; }`, "E063"},
	{"aggregate_view_escape_rejected_10", "", `struct H { xs: [i32] } function wrap(xs: [i32]): H { return H { xs: xs }; } function f(): H { let a: i32[] = [1, 2, 3]; return wrap(a[0:2]); }`, "E063"},
	{"aggregate_view_escape_rejected_11", "", `struct H { xs: [i32] } function wrap(xs: i32[]): H { return H { xs: xs[0:1] }; } function f(): H { let a: i32[] = [1, 2, 3]; return wrap(a); }`, "E063"},
	{"aggregate_view_escape_rejected_12", "", `struct H[T] { v: T } function wrap[T](x: T): H[T] { return H { v: x }; } function f(): H[[i32]] { let a: i32[] = [1, 2, 3]; return wrap(a[0:2]); }`, "E063"},
	{"aggregate_view_escape_rejected_13", "", `struct O { h: H, n: i32 } struct H { xs: [i32] } function f(): O { let a: i32[] = [1, 2, 3]; return O { h: H { xs: a[0:2] }, n: 1 }; }`, "E063"},
	{"aggregate_view_escape_rejected_14", "", `struct H { xs: [i32] } function f(): H { let v: [i32] = [1, 2]; return H { xs: v }; }`, "E063"},
	{"aggregate_view_escape_rejected_15", "", `function f(): (i32, [i32]) { let v: [i32] = [1]; return (1, v); }`, "E063"},
	{"aggregate_view_escape_rejected_16", "", `struct T { s: str } function f(): T { let s: string = "a" + "b"; return T { s: slice_unchecked(s, 0, 1) }; }`, "E065"},
	{"aggregate_view_escape_rejected_17", "", `struct N { s: str } function f(): N { let s: string = "a" + "b"; let v: str = s; return N { s: v }; }`, "E065"},
	{"aggregate_view_escape_rejected_18", "", `function f(): Option[str] { let s: string = "a" + "b"; let v: str = slice_unchecked(s, 0, 1); return Some(v); }`, "E065"},
	{"aggregate_view_escape_allowed_1", "", `struct H { xs: [i32] } function f(a: i32[]): H { return H { xs: a[0:2] }; }`, ""},
	{"aggregate_view_escape_allowed_2", "", `struct H { xs: [i32] } function f(v: [i32]): H { let h: H = H { xs: v }; return h; }`, ""},
	{"aggregate_view_escape_allowed_3", "", `struct H { xs: [i32] } function n(h: H): i32 { return h.xs.len(); } function f(): i32 { let a: i32[] = [1, 2, 3]; let h: H = H { xs: a[0:2] }; return n(h); }`, ""},
	{"aggregate_view_escape_allowed_4", "", `struct H { xs: i32[] } function f(): H { let a: i32[] = [1, 2, 3]; return H { xs: a }; }`, ""},
	{"aggregate_view_escape_allowed_5", "", `struct T { s: string } function f(): T { let s: string = "a" + "b"; return T { s: s }; }`, ""},
	{"aggregate_view_escape_allowed_6", "", `struct N { s: str } function f(): N { return N { s: "lit" }; }`, ""},
	{"aggregate_view_escape_allowed_7", "", `function f(s: string): (str, i32) { return (slice_unchecked(s, 0, 1), 1); }`, ""},
	{"aggregate_view_escape_allowed_8", "", `struct P[T] { tail: T[] } function mk[T](x: T): T[] { let t: T[] = [x]; return t; } function f[T](x: T): P[T] { let t: T[] = mk(x); return P { tail: t }; }`, ""},
	{"aggregate_view_escape_allowed_9", "", `struct P { parts: [i32][] } function mk(a: i32[]): [i32][] { return [a[0:1]]; } function f(a: i32[]): P { let p = mk(a); return P { parts: p }; }`, ""},
	{"slice_escape_allowed_1", "", `function f(xs: i32[]): [i32] { return xs[0:2]; }`, ""},
	{"slice_escape_allowed_2", "", `function f(xs: i32[]): [i32] { let s = xs[0:2]; return s; }`, ""},
	{"slice_escape_allowed_3", "", `function f(s: string): str { return slice_unchecked(s, 0, 2); }`, ""},
	{"slice_escape_allowed_4", "", `function f(s: string): Option[str] { return s[0:2]; }`, ""},
	{"slice_escape_allowed_5", "", `function f(s: string): string { return slice_unchecked(s, 0, 2) + ""; }`, ""},
	{"slice_escape_allowed_6", "", `function f(): i32[] { let xs: i32[] = [1, 2, 3]; return xs; }`, ""},
	{"slice_escape_allowed_7", "", `function (xs: T[]) head(): [T] { return xs[0:2]; }
function main(): i32 { let a: i32[] = [1,2,3]; return a.head()[0]; }`, ""},
	{"str_escape_rejected_1", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); return s; }`, "E065"},
	{"str_escape_rejected_2", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); let v: str = s; return v; }`, "E065"},
	{"str_escape_rejected_3", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); let v: str = s; let w: str = v; return w; }`, "E065"},
	{"str_escape_allowed_1", "", `function f(v: str): str { return v; }`, ""},
	{"str_escape_allowed_2", "", `function f(p: str): str { let v: str = p; return v; }`, ""},
	{"str_escape_allowed_3", "", `function f(): str { return "s"; }`, ""},
	{"str_escape_allowed_4", "", `function f(): str { let v: str = "s"; return v; }`, ""},
	{"str_escape_allowed_5", "", `function mk(): string { return "a" + "b"; } function f(): str { return mk(); }`, ""},
	{"str_slice_escape_rejected_1", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); return slice_unchecked(s, 0, 1); }`, "E065"},
	{"str_slice_escape_rejected_2", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); let v: str = slice_unchecked(s, 0, 1); return v; }`, "E065"},
	{"str_match_arm_escape_rejected_1", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); match (s[0:1]) { Some(v) => { return v; }, None => { return ""; } } }`, "E065"},
	{"str_match_arm_escape_rejected_2", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); let t = s[0:1]; match (t) { Some(v) => { return v; }, None => { return ""; } } }`, "E065"},
	{"str_match_arm_escape_rejected_3", "", `function mk(): string { return "a" + "b"; } function f(): str { let s: string = mk(); match (s[0:1]) { Some(v) => { let w: str = v; return w; }, None => { return ""; } } }`, "E065"},
	{"str_match_arm_escape_allowed_1", "", `function f(p: string): str { match (p[0:1]) { Some(v) => { return v; }, None => { return ""; } } }`, ""},
	{"str_match_arm_escape_allowed_2", "", `function f(): str { match ("hello"[0:1]) { Some(v) => { return v; }, None => { return ""; } } }`, ""},
	{"str_match_arm_escape_allowed_3", "", `function f(p: string): str { match (p[0:1]) { Some(p) => { return p; }, None => { return ""; } } }`, ""},
	{"str_callee_escape_rejected_1", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); return id_view(slice_unchecked(s, 0, 1)); }`, "E065"},
	{"str_callee_escape_rejected_2", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); return hop2(slice_unchecked(s, 0, 1)); }`, "E065"},
	{"str_callee_escape_rejected_3", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); return rec(slice_unchecked(s, 0, 1), 3); }`, "E065"},
	{"str_callee_escape_rejected_4", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); return s.view(); }`, "E065"},
	{"str_callee_escape_rejected_5", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); match (s[0:1]) { Some(v) => { return id_view(v); }, None => { return ""; } } }`, "E065"},
	{"str_callee_escape_rejected_6", strCalleeEscapeRejectedDecls, `function f(): str { let s: string = mk(); let t: str = id_view(slice_unchecked(s, 0, 1)); return t; }`, "E065"},
	{"str_callee_escape_allowed_1", strCalleeEscapeAllowedDecls, `function f(): str { let s: string = mk(); return second(slice_unchecked(s, 0, 1), "lit"); }`, ""},
	{"str_callee_escape_allowed_2", strCalleeEscapeAllowedDecls, `function f(): str { let s: string = mk(); return lit_only(slice_unchecked(s, 0, 1)); }`, ""},
	{"str_callee_escape_allowed_3", strCalleeEscapeAllowedDecls, `function f(p: string): str { return id_view(slice_unchecked(p, 0, 1)); }`, ""},
	{"str_callee_escape_allowed_4", strCalleeEscapeAllowedDecls, `function f(p: string): str { return p.view(); }`, ""},
	{"str_field_view_allowed_1", strFieldDecls, `function f(t: T, k: i32): str { return slice_unchecked(t.text, 0, k); }`, ""},
	{"str_field_view_allowed_2", strFieldDecls, `function f(o: Outer, k: i32): str { return slice_unchecked(o.inner.text, 0, k); }`, ""},
	{"str_field_view_allowed_3", strFieldDecls, `function f(t: T, k: i32): str { let u = t; return slice_unchecked(u.text, 0, k); }`, ""},
	{"str_field_view_allowed_4", strFieldDecls, `function f(t: T, k: i32): str { let u = t; let w = u; return slice_unchecked(w.text, 0, k); }`, ""},
	{"str_field_view_allowed_5", strFieldDecls, `function f(t: T, k: i32): str { let s = t.text; return slice_unchecked(s, 0, k); }`, ""},
	{"str_field_view_allowed_6", strFieldDecls, `function f(s: string, k: i32): str { let u = s; return slice_unchecked(u, 0, k); }`, ""},
	{"str_field_view_allowed_7", strFieldDecls, `function f(s: string): str { let u = s; return u; }`, ""},
	{"str_field_view_allowed_8", strFieldDecls, `function f(t: T, k: i32): Option[str] { return Some(slice_unchecked(t.text, 0, k)); }`, ""},
	{"str_field_view_allowed_9", strFieldDecls, `function (t: T) f(k: i32): str { return slice_unchecked(t.text, 0, k); }`, ""},
	{"str_field_view_allowed_10", strFieldDecls, `function f(o: Outer, k: i32): str { return head(o.inner, k); }`, ""},
	{"str_field_view_rejected_1", strFieldDecls, `function f(k: i32): str { let t = T { text: "a" + "b", n: 1 }; return slice_unchecked(t.text, 0, k); }`, "E065"},
	{"str_field_view_rejected_2", strFieldDecls, `function f(k: i32): str { let u = mk(); let s = u.text; return slice_unchecked(s, 0, k); }`, "E065"},
	{"str_field_view_rejected_3", strFieldDecls, `function f(k: i32): str { return slice_unchecked(mk().text, 0, k); }`, "E065"},
	{"str_field_view_rejected_4", strFieldDecls, `function f(t: T, k: i32): str { let u = t; u = mk(); return slice_unchecked(u.text, 0, k); }`, "E065"},
	{"str_field_view_rejected_5", strFieldDecls, `function f(s: string, k: i32): str { let u = s; u = "a" + "b"; return slice_unchecked(u, 0, k); }`, "E065"},
	{"str_field_view_rejected_6", strFieldDecls, `function f(t: T, k: i32, c: bool): str { if (c) { let u = t; return slice_unchecked(u.text, 0, k); } let u = mk(); return slice_unchecked(u.text, 0, k); }`, "E065"},
	{"str_field_view_rejected_7", strFieldDecls, `function f(k: i32): Option[str] { let t = mk(); return Some(slice_unchecked(t.text, 0, k)); }`, "E065"},
	{"str_field_view_rejected_8", strFieldDecls, `function f(k: i32): str { let t = mk(); return head(t, k); }`, "E065"},
	{"str_field_view_rejected_9", strFieldDecls, `function f(k: i32): str { return head(mk(), k); }`, "E065"},
	{"str_field_view_rejected_10", strFieldDecls, `function (t: T) tail(k: i32): str { return slice_unchecked(t.text, k, t.text.len()); } function f(k: i32): str { let t = mk(); return t.tail(k); }`, "E065"},
	{"str_field_view_rejected_11", strFieldDecls, `function text_of(t: T): string { return t.text; } function f(k: i32): str { let t = mk(); return slice_unchecked(text_of(t), 0, k); }`, "E065"},
	{"str_field_view_rejected_12", strFieldDecls, `function wrap(s: str, n: i32): (str, i32) { return (s, n); } function f(): (str, i32) { let p = wrap(head(mk(), 1), 1); return p; }`, "E065"},
	{"str_field_view_rejected_13", strFieldDecls, `function opt(t: T): Option[str] { return Some(head(t, 1)); } function f(): Option[str] { let p = opt(mk()); return p; }`, "E065"},
	{"generic_builder_chain_owns_its_strings", "", `struct E[M] { text: string, tap: Option[M] } function dist(far: f64): string { return f"{far}"; } function text[M](s: string): E[M] { return E { text: s, tap: None }; } function (e: E[M]) same(): E[M] { return E { ...e, tap: None }; } function f[M](far: f64): E[M] { let words = text[M](dist(far)).same(); return words; }`, ""},
	{"slice_callee_escape_rejected_1", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return id_sl(a[0:2]); }`, "E063"},
	{"slice_callee_escape_rejected_2", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return hop(a[0:2]); }`, "E063"},
	{"slice_callee_escape_rejected_3", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return id_sl(a)[0:1]; }`, "E063"},
	{"slice_callee_escape_rejected_4", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return a.win(); }`, "E063"},
	{"slice_callee_escape_rejected_5", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return second(a[0:2], [9]); }`, "E063"},
	{"slice_callee_escape_rejected_6", sliceCalleeEscapeRejectedDecls, `function f(): [i32] { let a: i32[] = [1, 2, 3]; return idarr(a)[0:1]; }`, "E063"},
	{"slice_callee_escape_allowed_1", sliceCalleeEscapeAllowedDecls, `function f(p: i32[]): [i32] { return id_sl(p[0:2]); }`, ""},
	{"slice_callee_escape_allowed_2", sliceCalleeEscapeAllowedDecls, `function f(p: i32[]): [i32] { return p.win(); }`, ""},
	{"slice_callee_escape_allowed_3", sliceCalleeEscapeAllowedDecls, `function f(p: i32[]): [i32] { let a: i32[] = [1, 2, 3]; return second(a[0:2], p[0:1]); }`, ""},
	{"slice_callee_escape_allowed_4", sliceCalleeEscapeAllowedDecls, `function f(): i32[] { return mkarr(); }`, ""},
	{"slice_callee_escape_allowed_5", sliceCalleeEscapeAllowedDecls, `function f(): i32[] { let a: i32[] = [1, 2, 3]; return a; }`, ""},
	{"sliced_temporary_rejected_1", slicedTemporaryRejectedDecls, `function f(): [i32] { return mkarr()[0:1]; }`, "E063"},
	{"sliced_temporary_rejected_2", slicedTemporaryRejectedDecls, `function f(): [i32] { return fresharr()[0:1]; }`, "E063"},
	{"sliced_temporary_rejected_3", slicedTemporaryRejectedDecls, `function f(): str { return slice_unchecked(mkstr(), 0, 1); }`, "E065"},
	{"sliced_temporary_rejected_4", slicedTemporaryRejectedDecls, `function f(): str { let s: string = mkstr(); return slice_unchecked(s.own_copy(), 0, 1); }`, "E065"},
	{"slice_escape_through_part_1", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let o: Own = Own { items: [n, n + 1], n: n }; return o.items[0:2]; }`, "E063"},
	{"slice_escape_through_part_2", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let d: Deep = Deep { o: Own { items: [n, n], n: n } }; return d.o.items[0:1]; }`, "E063"},
	{"slice_escape_through_part_3", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { return Own { items: [n, n], n: n }.items[0:1]; }`, "E063"},
	{"slice_escape_through_part_4", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { return mk(n).items[0:1]; }`, "E063"},
	{"slice_escape_through_part_5", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let t: (i32[], i32) = ([n, n], 1); return t.0[0:1]; }`, "E063"},
	{"slice_escape_through_part_6", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1]; let t: ([i32], i32) = (xs[0:2], 1); return t.0; }`, "E063"},
	{"slice_escape_through_part_7", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[][] = [[n, n + 1]]; return xs[0][0:2]; }`, "E063"},
	{"slice_escape_through_part_8", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1]; let h: H = H { v: xs[0:2] }; return h.v; }`, "E063"},
	{"slice_escape_through_part_9", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1]; let h: H = H { v: xs[0:2] }; return h.v[0:1]; }`, "E063"},
	{"slice_escape_through_part_10", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1]; let hs: H[] = [H { v: xs[0:2] }]; return hs[0].v; }`, "E063"},
	{"slice_escape_through_part_11", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1]; let h: H = H { v: xs[0:2] }; return get(h); }`, "E063"},
	{"slice_escape_through_part_12", sliceEscapeThroughPartDecls, `function f(n: i32): H { let xs: i32[] = [n, n + 1]; let t: (H, i32) = (H { v: xs[0:2] }, 1); return t.0; }`, "E063"},
	{"slice_escape_through_part_13", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1, n + 2]; let v: [i32] = if (n > 0) { xs[0:2] } else { xs[1:3] }; return v; }`, "E063"},
	{"slice_escape_through_part_14", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n, n + 1, n + 2]; return if (n > 0) { xs[0:2] } else { xs[1:3] }; }`, "E063"},
	{"slice_escape_through_part_15", sliceEscapeThroughPartDecls, `function f(a: i32[], n: i32): [i32] { let r: i32[] = if (n > 0) { a } else { [1, 2] }; return r[0:1]; }`, "E063"},
	{"slice_escape_through_part_16", sliceEscapeThroughPartDecls, `function f(a: i32[]): [i32] { let r: i32[] = a; r = [1, 2]; return r[0:1]; }`, "E063"},
	{"slice_escape_through_part_17", sliceEscapeThroughPartDecls, `function f(n: i32): [i32] { let xs: i32[] = [n]; let r: i32[] = xs; return r[0:1]; }`, "E063"},
	{"slice_escape_through_part_18", sliceEscapeThroughPartDecls, `function f(o: Own): [i32] { let t: (Own, i32) = (o, 1); return t.0.items[0:1]; }`, "E063"},
	{"slice_escape_through_part_19", sliceEscapeThroughPartDecls, `function f(o: Own): [i32] { return id(o).items[0:1]; }`, "E063"},
	{"slice_escape_through_part_20", sliceEscapeThroughPartDecls, `function f(o: Own): [i32] { return o.items[0:2]; }`, ""},
	{"slice_escape_through_part_21", sliceEscapeThroughPartDecls, `function f(d: Deep): [i32] { return d.o.items[0:1]; }`, ""},
	{"slice_escape_through_part_22", sliceEscapeThroughPartDecls, `function f(h: H): [i32] { return h.v; }`, ""},
	{"slice_escape_through_part_23", sliceEscapeThroughPartDecls, `function f(h: H): [i32] { return h.v[0:1]; }`, ""},
	{"slice_escape_through_part_24", sliceEscapeThroughPartDecls, `function f(hs: H[]): [i32] { return hs[0].v; }`, ""},
	{"slice_escape_through_part_25", sliceEscapeThroughPartDecls, `function f(xs: i32[][]): [i32] { return xs[0][0:2]; }`, ""},
	{"slice_escape_through_part_26", sliceEscapeThroughPartDecls, `function f(a: i32[]): [i32] { let h: H = H { v: a[0:2] }; return h.v; }`, ""},
	{"slice_escape_through_part_27", sliceEscapeThroughPartDecls, `function f(a: i32[]): [i32] { let h: H = H { v: a[0:2] }; return get(h); }`, ""},
	{"slice_escape_through_part_28", sliceEscapeThroughPartDecls, `function f(a: i32[]): [i32] { let t: ([i32], i32) = (a[0:2], 1); return t.0; }`, ""},
	{"slice_escape_through_part_29", sliceEscapeThroughPartDecls, `function f(a: i32[]): H { let t: (H, i32) = (H { v: a[0:2] }, 1); return t.0; }`, ""},
	{"slice_escape_through_part_30", sliceEscapeThroughPartDecls, `function f(a: i32[], b: i32[], n: i32): [i32] { let v: [i32] = if (n > 0) { a[0:2] } else { b[1:3] }; return v; }`, ""},
	{"slice_escape_through_part_31", sliceEscapeThroughPartDecls, `function f(a: i32[], b: i32[], n: i32): [i32] { let r: i32[] = if (n > 0) { a } else { b }; return r[0:1]; }`, ""},
	{"slice_escape_through_part_32", sliceEscapeThroughPartDecls, `function f(a: i32[]): [i32] { let r: i32[] = a; let s: i32[] = r; return s[0:1]; }`, ""},
	{"slice_escape_through_part_33", sliceEscapeThroughPartDecls, `function f(os: Own[]): [i32] { let o: Own = os[0]; return o.items[0:1]; }`, ""},
	{"sliced_builtin_result_rejected_1", "", `function f(a: i32[]): [i32] { return a.append(1)[0:1]; }`, "E063"},
	{"sliced_builtin_result_rejected_2", "", `function f(a: i32[]): [i32] { return a.with(0, 1)[0:1]; }`, "E063"},
	{"sliced_builtin_result_rejected_3", "", `function f(a: i32[]): [i32] { let v: [i32] = a.append(1)[0:1]; return v; }`, "E063"},
	{"sliced_builtin_result_rejected_4", "", `function f(s: string): [u8] { return s.as_bytes()[0:1]; }`, ""},
	{"sliced_builtin_result_rejected_5", "", `function f(a: i32[], n: i32): i32 { let v: [i32] = a.append(n)[0:1]; return v[0]; }`, ""},
	{"sliced_temporary_allowed_1", slicedTemporaryAllowedDecls, `function f(p: string): str { return slice_unchecked(idstr(p), 0, 1); }`, ""},
	{"sliced_temporary_allowed_2", slicedTemporaryAllowedDecls, `function f(p: string): str { return slice_unchecked(p, 0, 1); }`, ""},
	{"sliced_temporary_allowed_3", slicedTemporaryAllowedDecls, `function f(): str { return slice_unchecked(lit(), 0, 1); }`, ""},
	{"slice_of_owned_call_result_rejected_1", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): [i32] { return idarr(p)[0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_2", sliceOfOwnedCallResultRejectedDecls, `function f(o: Own): [i32] { return pick(o)[0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_3", sliceOfOwnedCallResultRejectedDecls, `function f(o: Own): [i32] { return id(o).items[0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_4", sliceOfOwnedCallResultRejectedDecls, `function f(o: Deep): [i32] { return rows(o)[0][0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_5", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): [i32] { return p.append(1)[0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_6", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): [i32] { return idarr(p)[0:2][0:1]; }`, "E063"},
	{"slice_of_owned_call_result_rejected_7", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): [i32] { return win(idarr(p)); }`, "E063"},
	{"slice_of_owned_call_result_rejected_8", sliceOfOwnedCallResultRejectedDecls, `function f(p: string): [u8] { return idstr(p).as_bytes(); }`, "E063"},
	{"slice_of_owned_call_result_rejected_9", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): [i32] { return win(p)[0:1]; }`, ""},
	{"slice_of_owned_call_result_rejected_10", sliceOfOwnedCallResultRejectedDecls, `function f(o: Own): [i32] { return o.items[0:1]; }`, ""},
	{"slice_of_owned_call_result_rejected_11", sliceOfOwnedCallResultRejectedDecls, `function f(o: Deep): [i32] { return o.rows[0][0:1]; }`, ""},
	{"slice_of_owned_call_result_rejected_12", sliceOfOwnedCallResultRejectedDecls, `function f(p: i32[]): i32 { let s = idarr(p)[0:1]; return s[0]; }`, ""},
	{"array_view_lend_1", "", `function bad(): [u8] { let owner: u8[] = [1]; let v: [u8] = owner; return v; }`, "E063"},
	{"assigned_storage_among_many_arrays_1", "", `function f(a: i32[]): [i32] { ` + manyArrayLocals + ` let r: i32[] = a; r = [1, 2]; return r[0:1]; }`, "E063"},
	{"assigned_storage_among_many_arrays_2", "", `function f(a: i32[]): [i32] { let r: i32[] = a; ` + manyArrayLocals + ` r = [1, 2]; return r[0:1]; }`, "E063"},
	{"assigned_storage_among_many_arrays_3", "", `function f(a: i32[]): [i32] { let r: i32[] = a; r = [1, 2]; ` + manyArrayLocals + ` r = [3]; return r[0:1]; }`, "E063"},
	{"assigned_storage_among_many_arrays_4", "", `function f(a: i32[]): [i32] { let r: i32[] = a; ` + manyArrayLocals + ` r = a; return r[0:1]; }`, ""},
}

// More array locals than the count from which the checker finds a local
// array through an index.
var manyArrayLocals = func() string {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "let q%d: i32[] = [%d]; ", i, i)
	}
	return b.String()
}()

func TestSelfHostViewEscapeX86_64(t *testing.T) {
	checkerBin, runner, _ := buildCheckerCodesBin(t)
	for _, c := range viewEscapeCases {
		t.Run(c.name, func(t *testing.T) {
			src := c.decls + c.src
			if !strings.Contains(src, "function main(") {
				src += "\nfunction main(): i32 { return 0; }"
			}
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(checkerBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], checkerBin)...)
			}
			cmd.Stdin = bytes.NewReader([]byte(src))
			ds := driverDiags(runCheckerDriver(t, cmd, c.name))
			if c.code == "" {
				if len(ds) != 0 {
					t.Errorf("want no diagnostic, got %v", ds)
				}
				return
			}
			if len(ds) == 0 {
				t.Fatalf("want %s, got no diagnostic", c.code)
			}
			for _, d := range ds {
				if d.code != c.code || !strings.Contains(d.msg, "dangling view") {
					t.Errorf("want only %s for a dangling view, got %s: %s", c.code, d.code, d.msg)
				}
			}
		})
	}
}
