package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var ownershipCases = []struct {
	name      string
	src       string
	maxAllocs int64
}{
	{"append-into-element-takes-only-a-sole-owned-slot", `@noinline
function bucket(out: i32[][], n: i32, from: i32): i32[][] {
    let i: i32 = from;
    while (i < from + n) {
        let b: i32 = i % 2;
        out = out.with(b, out[b].append(i));
        i = i + 1;
    }
    return out;
}
function main(): i32 {
    let base: i32[][] = [[], []];
    let kept: i32[][] = base;
    let grown: i32[][] = bucket(base, 10, 0);
    if (kept[0].len() != 0 || kept[1].len() != 0) { return 1; }
    if (grown[0].len() != 5 || grown[1].len() != 5 || grown[1][4] != 9) { return 2; }
    let own: i32[][] = bucket([[], []], 10, 0);
    let again: i32[][] = bucket(own, 4, 10);
    if (again[0].len() != 7 || again[1].len() != 7 || again[0][6] != 12) { return 3; }
    if (kept[0].len() != 0) { return 4; }
    return 0;
}`, 13},
	{"rebuilt-tree-parameter-is-counted", `enum Tree { Node(Tree[]), Leaf(i32), Nil }
@noinline
function set_leaf(t: Tree, at: i32, v: i32): Tree {
    match (t) {
        Node(kids) => {
            let nil: Tree = Nil;
            let child: Tree = kids[at];
            let rest: Tree[] = kids.with(at, nil);
            child = set_leaf(child, 0, v);
            return Node(rest.with(at, child));
        },
        Leaf(_) => { return Leaf(v); },
        Nil => { return Nil; }
    }
}
function main(): i32 {
    let leaf: Tree = Leaf(0);
    let inner: Tree = Node([leaf]);
    let t: Tree = Node([inner]);
    let i: i32 = 0;
    while (i < 20) { t = set_leaf(t, 0, i); i = i + 1; }
    match (t) {
        Node(a) => {
            match (a[0]) {
                Node(b) => { match (b[0]) { Leaf(v) => { if (v != 19) { return 1; } }, Node(_) => { return 2; }, Nil => { return 3; } } },
                Leaf(_) => { return 4; }, Nil => { return 5; }
            }
        },
        Leaf(_) => { return 6; }, Nil => { return 7; }
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 24},
	{"receiver-counted-through-an-escaping-callee", `enum Chain { Link(i32[]), Stop }
@noinline
function keep(c: Chain, at: i32, v: i32): Chain {
    match (c) {
        Link(xs) => { return Link(xs.with(at, v)); },
        Stop => { return c; }
    }
}
struct Carrier { tag: i32, c: Chain }
@noinline
function (b: Carrier) step(at: i32, v: i32): Carrier {
    let inner: Chain = b.c;
    let stop: Chain = Stop;
    b = Carrier { ...b, c: stop };
    return Carrier { ...b, c: keep(inner, at, v) };
}
function main(): i32 {
    let b: Carrier = Carrier { tag: 7, c: Link([0, 0, 0]) };
    let i: i32 = 0;
    while (i < 30) { b = b.step(i % 3, i); i = i + 1; }
    match (b.c) {
        Link(xs) => { if (xs[0] + xs[1] + xs[2] != 27 + 28 + 29) { return 1; } },
        Stop => { return 2; }
    }
    if (b.tag != 7) { return 3; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 93},
	{"reader-parameter-stays-borrowed", `enum Node { Leaf(i32), Label(string), Empty }
@noinline
function weigh(n: Node): i32 {
    match (n) {
        Leaf(v) => { return v * 2; },
        Label(s) => { return s.len(); },
        Empty => { return 0; }
    }
}
@noinline
function make(k: i32): Node {
    if (k % 3 == 0) { return Leaf(k); }
    if (k % 3 == 1) { return Label("a" + "bc"); }
    return Empty;
}
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 30) { total = total + weigh(make(i)); i = i + 1; }
    if (total != 300) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 30},
	{"returned-projection-keeps-the-parameter-borrowed", `enum Tok { Word(string), Num(i32), End }
struct Cursor { toks: Tok[], pos: i32 }
@noinline
function (c: Cursor) peek(): Tok {
    if (c.pos < c.toks.len()) { return c.toks[c.pos]; }
    return End;
}
@noinline
function (c: Cursor) advance(): Cursor { return Cursor { toks: c.toks, pos: c.pos + 1 }; }
function main(): i32 {
    let c: Cursor = Cursor { toks: [Word("ab" + "c"), Num(4), Word("de" + "")], pos: 0 };
    let total: i32 = 0;
    while (c.pos < 4) {
        match (c.peek()) { Word(s) => { total = total + s.len(); }, Num(n) => { total = total + n; }, End => { total = total + 100; } }
        c = c.advance();
    }
    if (total != 109) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 4},
	{"update-base-is-counted", `struct Hm { names: string[], values: string[] }
@noinline
function (h: Hm) add(n: string, v: string): Hm {
    return Hm { ...h, names: h.names.append(n), values: h.values.append(v) };
}
function main(): i32 {
    let h: Hm = Hm { names: [], values: [] };
    let i: i32 = 0;
    while (i < 30) { h = h.add("k", "v"); i = i + 1; }
    let kept: Hm = h;
    let more: Hm = kept.add("x", "y");
    if (h.names.len() != 30 || more.names.len() != 31 || kept.values.len() != 30) { return 1; }
    if (more.names[30] != "x" || h.values[29] != "v") { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 12},
	{"returned-parameter-is-counted", `enum Boxed { One(i32[]), None2 }
@noinline
function pass(b: Boxed): Boxed { return b; }
function main(): i32 {
    let b: Boxed = One([4, 5, 6]);
    let i: i32 = 0;
    while (i < 20) { b = pass(b); i = i + 1; }
    match (b) { One(xs) => { if (xs[2] != 6) { return 1; } }, None2 => { return 2; } }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 6},
	{"array-parameter-given-to-a-sink-is-not-copied", `@noinline
function decode(bytes: u8[]): string {
    return unsafe { string_from_bytes_unchecked(bytes) };
}
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 50) {
        let b: u8[] = __alloc_u8(4096);
        b = b.with(0, 65);
        let s: string = decode(b);
        total = total + s.len();
        i = i + 1;
    }
    if (total != 50 * 4096) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 50},
	{"array-parameter-the-caller-reads-after-a-sink", `@noinline
function decode(bytes: u8[]): string {
    return unsafe { string_from_bytes_unchecked(bytes) };
}
function main(): i32 {
    let b: u8[] = __alloc_u8(16);
    b = b.with(0, 66);
    let s: string = decode(b);
    b = b.with(1, 67);
    let t: string = decode(b);
    if (s.len() != 16 || s.as_bytes()[0] != 66 || s.as_bytes()[1] != 0) { return 1; }
    if (b[0] != 66 || b[1] != 67 || t.as_bytes()[1] != 67) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 3},
	{"array-parameter-sunk-on-one-branch", `@noinline
function decode_even(bytes: u8[], k: i32): string {
    if (k % 2 == 0) {
        return unsafe { string_from_bytes_unchecked(bytes) };
    }
    return "odd";
}
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 20) {
        let c: u8[] = __alloc_u8(32);
        c = c.with(0, 65);
        total = total + decode_even(c, i).len();
        i = i + 1;
    }
    if (total != 10 * 32 + 10 * 3) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"counted-arrays-of-strings-and-records-released-on-each-path", `struct P { name: string, n: i32 }
struct Holder { names: string[], k: i32 }
@noinline
function hold(names: string[], k: i32): Holder {
    if (k > 0) { return Holder { names: names, k: k }; }
    return Holder { names: [], k: k };
}
@noinline
function keep_points(ps: P[], k: i32): P[] {
    if (k % 3 == 0) { return ps; }
    if (k % 3 == 1) { return ps.append(P { name: "x" + "", n: k }); }
    return [];
}
function main(): i32 {
    let held: i32 = 0;
    let i: i32 = 0;
    while (i < 6) {
        let names: string[] = ["a" + "b", "c" + "d"];
        held = held + hold(names, i % 2).names.len();
        i = i + 1;
    }
    if (held != 6) { return 1; }
    let names: string[] = ["e" + "f"];
    let h1: Holder = hold(names, 1);
    let h0: Holder = hold(names, 0);
    if (h1.names.len() != 1 || h0.names.len() != 0 || names[0] != "ef") { return 2; }
    let count: i32 = 0;
    let j: i32 = 0;
    while (j < 9) {
        let ps: P[] = [P { name: "p" + "q", n: j }, P { name: "r" + "s", n: j + 1 }];
        count = count + keep_points(ps, j).len();
        j = j + 1;
    }
    if (count != 3 * 2 + 3 * 3) { return 3; }
    let shared: P[] = [P { name: "m" + "n", n: 1 }];
    let grown: P[] = keep_points(shared, 1);
    if (shared.len() != 1 || grown.len() != 2 || shared[0].name != "mn" || grown[1].name != "x") { return 4; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 35},
	{"map-parameter-inserted-and-returned-is-not-copied", `import "core/map";
@noinline
function add(m: Map[string, i32], k: string, v: i32): Map[string, i32] {
    return m.insert(k, v);
}
function main(): i32 {
    let m: Map[string, i32] = Map { };
    let i: i32 = 0;
    while (i < 200) {
        m = add(m, "k", i);
        m = add(m, "j", i);
        i = i + 1;
    }
    if (m.get_or("k", 0) != 199 || m.get_or("j", 0) != 199) { return 1; }
    let kept: Map[string, i32] = m;
    let more: Map[string, i32] = add(kept, "z", 5);
    if (kept.get_or("z", 0) != 0 || more.get_or("z", 0) != 5 || more.get_or("k", 0) != 199) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 4},
	{"string-parameter-extended-by-each-call-grows-in-place", `@noinline
function extend(s: string, k: i32): string {
    return s + "ab";
}
function main(): i32 {
    let s: string = "";
    let i: i32 = 0;
    while (i < 200) {
        s = extend(s, i);
        i = i + 1;
    }
    if (s.len() != 400) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 5},
	{"string-parameter-grown-in-a-loop-a-recursion-and-a-branch", `@noinline
function pad(s: string, n: i32): string {
    let i: i32 = 0;
    while (i < n) {
        s = s + " ";
        i = i + 1;
    }
    return s;
}
@noinline
function grow(s: string, n: i32): string {
    if (n == 0) {
        return s;
    }
    return grow(s + "ab", n - 1);
}
@noinline
function line(s: string, k: i32): string {
    if (k % 2 == 0) {
        return s + "e";
    }
    return s + "o";
}
function main(): i32 {
    let a: string = "x" + "";
    let i: i32 = 0;
    while (i < 100) {
        a = pad(a, 2);
        i = i + 1;
    }
    let b: string = grow("" + "", 100);
    let c: string = "";
    let k: i32 = 0;
    while (k < 100) {
        c = line(c, k);
        k = k + 1;
    }
    if (a.len() != 201 || b.len() != 200 || c.len() != 100) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 11},
	{"string-parameter-the-caller-reads-after-the-call", `@noinline
function extend(s: string): string {
    return s + "!";
}
function main(): i32 {
    let base: string = "hello" + "";
    base = base + " world";
    let grown: string = extend(base);
    if (base != "hello world") { return 1; }
    if (grown != "hello world!") { return 2; }
    let twice: string = extend(base);
    if (base.len() != 11 || twice != "hello world!") { return 3; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 3},
	{"shared-literal-sliced-and-field-strings-are-copied", `struct Named { name: string, n: i32 }
@noinline
function extend(s: string): string {
    return s + "!";
}
@noinline
function slice_of(s: string): string {
    return extend(slice_unchecked(s, 0, 3));
}
function main(): i32 {
    let a: string = "ab" + "cd";
    let b: string = a;
    let c: string = extend(a);
    if (a != "abcd" || b != "abcd" || c != "abcd!") { return 1; }
    let lit: string = extend("xyz");
    if (lit != "xyz!") { return 2; }
    let r: Named = Named { name: "na" + "me", n: 1 };
    let d: string = extend(r.name);
    if (r.name != "name" || d != "name!") { return 3; }
    let e: string = slice_of("hello" + "");
    if (e != "hel!") { return 4; }
    let parts: string[] = ["p" + "q", "r" + "s"];
    let f: string = extend(parts[0]);
    if (parts[0] != "pq" || f != "pq!") { return 5; }
    let g: string = "loop" + "";
    let h: string = g;
    let i: i32 = 0;
    while (i < 10) {
        h = extend(h);
        i = i + 1;
    }
    if (g != "loop" || h.len() != 14) { return 6; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 7},
	{"string-method-lowered-to-a-kernel-keeps-its-modes", `import "std/string";
@noinline
function tidy(a: string, b: string): string {
    return (a + b).replace("\t", " ");
}
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 20) {
        total = total + tidy("a\tb" + "", "\tc").len();
        i = i + 1;
    }
    let kept: string = "x\ty" + "";
    let same: string = kept.replace("q", "r");
    if (total != 20 * 5 || kept != "x\ty" || same != "x\ty") { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 41},
	{"cycle-slot-consumed-outside-the-cycle-takes-a-count", `struct St { items: i32[], n: i32 }
struct V { s: St, id: i32 }
enum E { Num(i32), Call(E), Add(E, E) }
@noinline
function emit(s: St, x: i32): St {
    return St { ...s, items: s.items.append(x) };
}
@noinline
function expr(e: E, s: St): V {
    match (e) {
        Num(k) => { return V { s: emit(s, k), id: k }; },
        Call(x) => { return method(x, s); },
        Add(a, b) => {
            let l: V = expr(a, s);
            let r: V = expr(b, l.s);
            return V { s: emit(r.s, l.id + r.id), id: l.id + r.id };
        },
    }
}
@noinline
function method(x: E, s: St): V {
    let probe: i32 = s.n;
    let v: V = expr(x, s);
    return V { s: v.s, id: v.id + probe };
}
function main(): i32 {
    let kept: St = St { items: [7], n: 2 };
    let once: V = expr(Num(5), kept);
    if (once.id != 5 || kept.items.len() != 1 || once.s.items.len() != 2) { return 1; }
    let e: E = Num(0);
    let i: i32 = 0;
    while (i < 300) {
        e = Call(Add(Num(i), e));
        i = i + 1;
    }
    let v: V = expr(e, St { items: [], n: 1 });
    if (v.s.items.len() != 601 || v.id != 45150) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 920},
}

func TestSelfHostOwnershipInference(t *testing.T) {
	cli := buildSelfHostCLI(t)
	interpBin := buildLangBinForInterp(t)
	for _, tc := range ownershipCases {
		t.Run(tc.name, func(t *testing.T) {
			if want := interpExit(t, interpBin, tc.src); want != 0 {
				t.Fatalf("interpreter = %d, want 0: the case does not hold on the oracle", want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					stderr, exit := cli.exitOf(t, tc.src, target,
						"FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
					if exit != 0 {
						t.Fatalf("exit = %d, want 0 (interp oracle)\n%s", exit, stderr)
					}
					censusWithin(t, tc.name, stderr, tc.maxAllocs)
				})
			}
		})
	}
	t.Run("modes-in-the-emitted-code", func(t *testing.T) {
		assertInferredModes(t, cli.runner, cli.bin, cli.stdlib)
	})
	t.Run("modes-program-runs", func(t *testing.T) {
		stderr, exit := cli.exitOf(t, inferredModesProgram, "x86-64-linux",
			"FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
		if exit != 0 {
			t.Fatalf("exit = %d, want 0\n%s", exit, stderr)
		}
		censusWithin(t, "modes-program", stderr, 27)
	})
}

const inferredModesProgram = `import "std/crypto/chacha20poly1305";
import "std/string";
enum Node { Leaf(i32), Label(string), Empty }
enum Tree { Tip(i32), Fork(Tree, Tree) }
struct Rec { text: string, n: i32 }
struct Cursor { toks: Node[], pos: i32 }
@noinline
function (c: Cursor) peek(): Node {
    if (c.pos < c.toks.len()) { return c.toks[c.pos]; }
    return Empty;
}
@noinline
function (c: Cursor) advance(): Cursor { return Cursor { toks: c.toks, pos: c.pos + 1 }; }
@noinline
function depth(t: Tree): i32 {
    match (t) { Tip(_) => { return 1; }, Fork(l, r) => { return 1 + depth(l) + depth(r); } }
}
@noinline
function visit_depth(t: Tree, f: (Tree) => i32): i32 {
    match (t) { Tip(_) => { return f(t); }, Fork(l, r) => { return f(t) + visit_depth(l, f) + visit_depth(r, f); } }
}
function one_node(t: Tree): i32 { return 1; }
@noinline
function names_of(t: Tree, own acc: string[]): string[] {
    match (t) { Tip(_) => { return acc.append("tip"); }, Fork(l, r) => { return names_of(r, names_of(l, acc)); } }
}
@noinline
function hand_to(own t: Tree, f: (own Tree) => Tree): Tree { return f(t); }
function keep_tree(own t: Tree): Tree { return t; }
@noinline
function pick(a: Tree, b: Tree, k: i32): Tree {
    if (k > 0) { return a; }
    return b;
}
@noinline
function lends_to_builtin(r: Rec): i32 { return __count_byte(r.text, 97) + r.n; }
@noinline
function keep_or_new(r: Rec, k: i32): Rec {
    if (k > 0) { return r; }
    return Rec { text: "z" + "", n: k };
}
@noinline
function checked_keep(r: Rec, k: i32): Rec {
    if (lends_to_builtin(r) > k) { return r; }
    return Rec { text: "y" + "", n: k };
}
@noinline
function text_view(r: Rec): str {
    let v: str = r.text;
    return v;
}
@noinline
function view_keep(r: Rec, k: i32): Rec {
    if (text_view(r).len() > k) { return r; }
    return Rec { text: "x" + "", n: k };
}
// Five fields keep a Sealer whole at a call.
struct Sealer { key: u8[], n: i32, a: i32, b: i32, c: i32 }
@noinline
function sealed_len(s: Sealer, nonce: [u8]): i32 {
    let Ok(k) = chacha20poly1305.key(s.key) else { return s.n; };
    match (k.seal(nonce, nonce, nonce)) { Ok(x) => { return x.len() + s.n; }, Err(_) => { return s.n; } }
    return 0;
}
@noinline
function sealer_or_new(s: Sealer, k: i32): Sealer {
    if (k > 0) { return s; }
    return Sealer { key: __alloc_u8(32), n: k, a: 0, b: 0, c: 0 };
}
@noinline
function reads_only(n: Node): i32 {
    match (n) { Leaf(v) => { return v * 2; }, Label(s) => { return s.len(); }, Empty => { return 0; } }
}
@noinline
function hands_back(n: Node, v: i32): Node {
    match (n) { Leaf(_) => { return Leaf(v); }, Label(s) => { return Label(s); }, Empty => { return n; } }
}
@noinline
function make(k: i32): Node {
    if (k % 3 == 0) { return Leaf(k); }
    if (k % 3 == 1) { return Label("a" + "bc"); }
    return Empty;
}
@noinline
function decode_even(bytes: u8[], k: i32): string {
    if (k % 2 == 0) { return unsafe { string_from_bytes_unchecked(bytes) }; }
    return "odd";
}
@noinline
function byte_total(bytes: u8[]): i32 {
    let t: i32 = 0;
    for b in bytes { t = t + (b as i32); }
    return t;
}
@noinline
function exclaim(s: string): string { return s + "!"; }
@noinline
function exclaim_len(s: string): i32 {
    let t: string = s + "!";
    return t.len() + s.len();
}
@noinline
function rec_exclaim(r: Rec): string { return r.text + "!"; }
@noinline
function text_or(s: string, k: i32): string {
    if (k > 0) { return s; }
    return "z";
}
@noinline
function trimmed_keep(r: Rec, k: i32): Rec {
    if (r.text.trim().len() > k) { return r; }
    return Rec { text: "w" + "", n: k };
}
enum Chain { End, Link(Rec, Chain) }
@noinline
function rec_total(c: Chain, acc: i32): i32 {
    match (c) {
        End => { return acc; },
        Link(r, rest) => {
            let n: i32 = acc;
            for p in [r] { n = n + p.n; }
            return rec_total(rest, n);
        }
    }
}
@noinline
function chain_rest(own c: Chain): Chain {
    match (c) { End => { return End; }, Link(_, rest) => { return rest; } }
}
struct Slot { tab: Cell[i32[]], n: i32 }
@noinline
function slot_push(s: Slot, k: i32): i32 {
    let d: i32[] = s.tab.get();
    s.tab.set(d.append(k));
    return s.n;
}
@noinline
function slot_or_new(s: Slot, k: i32): Slot {
    if (k > 0) { return s; }
    let none: i32[] = [];
    return Slot { tab: cell_new(none), n: k };
}
function main(): i32 {
    let unit: i32 = 1 + __rc_underflow_count();
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 6) { total = total + reads_only(make(i)); i = i + 1; }
    let bytes: u8[] = __alloc_u8(4);
    bytes = bytes.with(0, 7);
    if (byte_total(bytes) != 7 || decode_even(bytes, 1) != "odd" || decode_even(bytes, 0).len() != 4) { return 12; }
    let n: Node = hands_back(make(1), 5);
    if (total != 12) { return 1; }
    if (reads_only(n) != 3) { return 2; }
    let r: Rec = Rec { text: "banana" + "", n: 1 };
    let j: i32 = 0;
    let seen: i32 = 0;
    while (j < 4) { seen = seen + lends_to_builtin(r); r = keep_or_new(r, j); j = j + 1; }
    if (seen != 4) { return 3; }
    let q: Rec = Rec { text: "aab" + "", n: 0 };
    q = checked_keep(q, 1);
    q = view_keep(q, 2);
    q = checked_keep(q, 5);
    if (q.text != "y" || q.n != 5) { return 7; }
    let t: Tree = Fork(Tip(1), Fork(Tip(2), Tip(3)));
    if (depth(t) != 5) { return 4; }
    t = pick(t, Tip(9), unit);
    if (depth(t) != 5) { return 5; }
    let visit: (Tree) => i32 = one_node;
    if (depth(t) > 99) { visit = depth; }
    if (visit_depth(t, visit) != 5) { return 8; }
    if (names_of(t, []).len() != 3) { return 10; }
    t = hand_to(t, keep_tree);
    if (depth(t) != 5) { return 9; }
    let c: Cursor = Cursor { toks: [Leaf(2), Label("xy" + "")], pos: 0 };
    let w: i32 = 0;
    while (c.pos < 3) { w = w + reads_only(c.peek()); c = c.advance(); }
    if (w != 6) { return 6; }
    let sl: Sealer = sealer_or_new(Sealer { key: __alloc_u8(32), n: 4, a: 0, b: 0, c: 0 }, unit);
    if (sealed_len(sl, __alloc_u8(12)) != 32) { return 11; }
    let one: i32[] = [1];
    let slot: Slot = slot_or_new(Slot { tab: cell_new(one), n: 2 }, unit);
    let m: i32 = 0;
    while (m < 5) { m = m + slot_push(slot, m); }
    if (m != 6 || slot.tab.get().len() != 4 || slot.tab.get()[3] != 4) { return 13; }
    let e: string = exclaim("hi" + "");
    if (e != "hi!" || exclaim_len(e) != 7 || rec_exclaim(q) != "y!" || q.text != "y") { return 14; }
    if (text_or(e, 1) != "hi!" || text_or(e, 0) != "z" || e != "hi!") { return 15; }
    q = trimmed_keep(q, 0);
    q = trimmed_keep(q, 3);
    if (q.text != "w" || q.n != 3) { return 16; }
    let ch: Chain = Link(Rec { text: "a" + "", n: 2 }, Link(Rec { text: "b" + "", n: 3 }, End));
    if (rec_total(ch, 0) != 5 || rec_total(ch, 1) != 6 || rec_total(chain_rest(ch), 0) != 3) { return 17; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}
`

func asmWholeFunc(asm, name string) (string, bool) {
	lines := strings.Split(asm, "\n")
	start := -1
	for i, l := range lines {
		if l == "__fn_"+name+":" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "__fn_") && strings.HasSuffix(lines[i], ":") && lines[i] != "__fn_"+name+".r:" && lines[i] != "__fn_"+name+".k:" {
			return strings.Join(lines[start:i], "\n"), true
		}
	}
	return strings.Join(lines[start:], "\n"), true
}

// releases reports a call in body that ends the function's own reference to
// a value of the type that the symbol `release` names. The function either
// releases the value, or drops its fields and gives its box to a new value
// of the same size.
func releases(body, release string) bool {
	return strings.Contains(body, release) || strings.Contains(body, strings.Replace(release, "__sem_release_", "__sem_drop_", 1))
}

func assertInferredModes(t *testing.T, runner []string, fernBin, stdlibRoot string) {
	t.Helper()
	proj := t.TempDir()
	mainPath := filepath.Join(proj, "main.fern")
	if err := os.WriteFile(mainPath, []byte(inferredModesProgram), 0o644); err != nil {
		t.Fatalf("write main.fern: %v", err)
	}
	asmPath := filepath.Join(proj, "out.s")
	cmd := runX86_64Bin(runner, fernBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, mainPath, stdlibRoot)
	cmd.Env = append(os.Environ(), "FERN_STRICT_IR=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v (%s)", err, out)
	}
	asm, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	const drop = "__sem_release_Node"
	back, ok := asmWholeFunc(string(asm), "hands_back")
	if !ok {
		t.Fatal("no __fn_hands_back in the emitted code")
	}
	if !releases(back, drop) {
		t.Fatalf("hands_back does not call %s — the marker this reads is gone, so the reader assertion below proves nothing", drop)
	}
	reader, ok := asmWholeFunc(string(asm), "reads_only")
	if !ok {
		t.Fatal("no __fn_reads_only in the emitted code")
	}
	if releases(reader, drop) {
		t.Errorf("reads_only calls %s: a parameter the body only reads was inferred COUNTED, which costs a retain and a release per call and reclaims nothing", drop)
	}
	const recDrop = "__sem_release_Rec"
	keep, ok := asmWholeFunc(string(asm), "keep_or_new")
	if !ok {
		t.Fatal("no __fn_keep_or_new in the emitted code")
	}
	if !releases(keep, recDrop) {
		t.Fatalf("keep_or_new does not call %s — the marker this reads is gone, so the builtin assertion below proves nothing", recDrop)
	}
	lends, ok := asmWholeFunc(string(asm), "lends_to_builtin")
	if !ok {
		t.Fatal("no __fn_lends_to_builtin in the emitted code")
	}
	if releases(lends, recDrop) {
		t.Errorf("lends_to_builtin calls %s: a record whose field only reaches a builtin's lent slot was inferred COUNTED", recDrop)
	}
	checked, ok := asmWholeFunc(string(asm), "checked_keep")
	if !ok {
		t.Fatal("no __fn_checked_keep in the emitted code")
	}
	if !releases(checked, recDrop) {
		t.Errorf("checked_keep does not call %s: a record read only through a user function whose result holds no reference was inferred BORROWED", recDrop)
	}
	viewed, ok := asmWholeFunc(string(asm), "view_keep")
	if !ok {
		t.Fatal("no __fn_view_keep in the emitted code")
	}
	if releases(viewed, recDrop) {
		t.Errorf("view_keep calls %s: a record lent to a user function returning a view of it was inferred COUNTED", recDrop)
	}
	const slotDrop = "__sem_release_Slot"
	slotNew, ok := asmWholeFunc(string(asm), "slot_or_new")
	if !ok {
		t.Fatal("no __fn_slot_or_new in the emitted code")
	}
	if !releases(slotNew, slotDrop) {
		t.Fatalf("slot_or_new does not call %s — the marker this reads is gone, so the cell assertion below proves nothing", slotDrop)
	}
	writer, ok := asmWholeFunc(string(asm), "slot_push")
	if !ok {
		t.Fatal("no __fn_slot_push in the emitted code")
	}
	if releases(writer, slotDrop) {
		t.Errorf("slot_push calls %s: a record whose cell field the body only writes was inferred COUNTED", slotDrop)
	}
	const treeDrop = "__sem_release_Tree"
	picked, ok := asmWholeFunc(string(asm), "pick")
	if !ok {
		t.Fatal("no __fn_pick in the emitted code")
	}
	if !releases(picked, treeDrop) {
		t.Fatalf("pick does not call %s — the marker this reads is gone, so the traversal assertion below proves nothing", treeDrop)
	}
	walk, ok := asmWholeFunc(string(asm), "depth")
	if !ok {
		t.Fatal("no __fn_depth in the emitted code")
	}
	if releases(walk, treeDrop) {
		t.Errorf("depth calls %s: a recursive walk whose result holds no reference was inferred COUNTED through its own recursive call", treeDrop)
	}
	visit, ok := asmWholeFunc(string(asm), "visit_depth")
	if !ok {
		t.Fatal("no __fn_visit_depth in the emitted code")
	}
	if releases(visit, treeDrop) {
		t.Errorf("visit_depth calls %s: a parameter lent to a function value's borrowing slot was inferred COUNTED", treeDrop)
	}
	names, ok := asmWholeFunc(string(asm), "names_of")
	if !ok {
		t.Fatal("no __fn_names_of in the emitted code")
	}
	if releases(names, treeDrop) {
		t.Errorf("names_of calls %s: a recursive walk whose result cannot hold the tree was inferred COUNTED through its own recursive call", treeDrop)
	}
	const boxFree = "__fern_box_free"
	rest, ok := asmWholeFunc(string(asm), "chain_rest")
	if !ok {
		t.Fatal("no __fn_chain_rest in the emitted code")
	}
	if !strings.Contains(rest, boxFree) {
		t.Fatalf("chain_rest does not call %s — the marker this reads is gone, so the loop-slot assertion below proves nothing", boxFree)
	}
	total, ok := asmWholeFunc(string(asm), "rec_total")
	if !ok {
		t.Fatal("no __fn_rec_total in the emitted code")
	}
	if strings.Contains(total, boxFree) {
		t.Errorf("rec_total calls %s: a tail-recursive walk that puts a part of its loop slot into a local array was inferred COUNTED", boxFree)
	}
	const sealerDrop = "__sem_release_Sealer"
	fresh, ok := asmWholeFunc(string(asm), "sealer_or_new")
	if !ok {
		t.Fatal("no __fn_sealer_or_new in the emitted code")
	}
	if !releases(fresh, sealerDrop) {
		t.Fatalf("sealer_or_new does not call %s — the marker this reads is gone, so the view-parameter assertion below proves nothing", sealerDrop)
	}
	sealing, ok := asmWholeFunc(string(asm), "sealed_len")
	if !ok {
		t.Fatal("no __fn_sealed_len in the emitted code")
	}
	if releases(sealing, sealerDrop) {
		t.Errorf("sealed_len calls %s: a record whose field only reaches a callee's view parameter, which the callee never counts, was inferred COUNTED", sealerDrop)
	}
	arrDrop := regexp.MustCompile(`__fern_(arr|box)_dec`)
	sink, ok := asmWholeFunc(string(asm), "decode_even")
	if !ok {
		t.Fatal("no __fn_decode_even in the emitted code")
	}
	if !arrDrop.MatchString(sink) {
		t.Errorf("decode_even does not call %s: an array parameter given to a consuming sink on one branch was inferred BORROWED, so the sink copies it", arrDrop)
	}
	scan, ok := asmWholeFunc(string(asm), "byte_total")
	if !ok {
		t.Fatal("no __fn_byte_total in the emitted code")
	}
	if arrDrop.MatchString(scan) {
		t.Errorf("byte_total calls %s: an array parameter the body only reads was inferred COUNTED", arrDrop)
	}
	// A release is the helper, or the decrement of a count on the path
	// where the box has more than one reference.
	cursorDrop := regexp.MustCompile(`__sem_release_Cursor|subl \$1, -8\(`)
	step, ok := asmWholeFunc(string(asm), "Cursor__advance")
	if !ok {
		t.Fatal("no __fn_Cursor__advance in the emitted code")
	}
	if !cursorDrop.MatchString(step) {
		t.Fatalf("Cursor.advance has no release (%s) — the marker this reads is gone, so the projection assertion below proves nothing", cursorDrop)
	}
	look, ok := asmWholeFunc(string(asm), "Cursor__peek")
	if !ok {
		t.Fatal("no __fn_Cursor__peek in the emitted code")
	}
	if cursorDrop.MatchString(look) {
		t.Errorf("Cursor.peek has a release (%s): a receiver whose projection is returned was inferred COUNTED, so every call retains and releases the whole cursor", cursorDrop)
	}
	const grow = "__fern_str_grow"
	grown, ok := asmWholeFunc(string(asm), "exclaim")
	if !ok {
		t.Fatal("no __fn_exclaim in the emitted code")
	}
	if !strings.Contains(grown, grow) {
		t.Errorf("exclaim does not call %s: a string parameter whose last use is the left operand of a concatenation was inferred BORROWED, so the concatenation copies it", grow)
	}
	both, ok := asmWholeFunc(string(asm), "exclaim_len")
	if !ok {
		t.Fatal("no __fn_exclaim_len in the emitted code")
	}
	if strings.Contains(both, grow) {
		t.Errorf("exclaim_len calls %s: a string parameter read after its concatenation was inferred COUNTED", grow)
	}
	field, ok := asmWholeFunc(string(asm), "rec_exclaim")
	if !ok {
		t.Fatal("no __fn_rec_exclaim in the emitted code")
	}
	if releases(field, recDrop) {
		t.Errorf("rec_exclaim calls %s: a record whose string field is only concatenated was inferred COUNTED", recDrop)
	}
	const strDrop = "__fern_str_free"
	if !strings.Contains(grown, strDrop) {
		t.Fatalf("exclaim does not call %s — the marker this reads is gone, so the kept-string assertion below proves nothing", strDrop)
	}
	kept, ok := asmWholeFunc(string(asm), "text_or")
	if !ok {
		t.Fatal("no __fn_text_or in the emitted code")
	}
	if strings.Contains(kept, strDrop) {
		t.Errorf("text_or calls %s: a string parameter that is only returned was inferred COUNTED, so each call that does not return it pays a release", strDrop)
	}
	trimmed, ok := asmWholeFunc(string(asm), "trimmed_keep")
	if !ok {
		t.Fatal("no __fn_trimmed_keep in the emitted code")
	}
	if !releases(trimmed, recDrop) {
		t.Errorf("trimmed_keep does not call %s: a record whose string field reaches a string method that the lowering replaces with a kernel was inferred BORROWED", recDrop)
	}
}
