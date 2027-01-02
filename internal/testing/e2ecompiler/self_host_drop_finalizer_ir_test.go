package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

type dropCase struct {
	name  string
	src   string
	lines string
}

var dropFinalizerCases = []dropCase{
	{"generic-specializations-and-aliases", `import "core/mem" as memory;
struct Leaf[T] { n: T }
impl[T] memory.Drop for Leaf[T] {
    function (self: Self) drop(): () { print("drop Leaf"); }
}
struct Plain[T] { n: T }
function (self: Plain[T]) drop(): () { print("unexpected inherent drop"); }
@noinline function make(n: i32): Leaf[i32] { return Leaf { n: n }; }
@noinline function read(l: Leaf[i32]): i32 { return l.n; }
@noinline function text(s: string): Leaf[string] { return Leaf { n: s }; }
function main(): i32 {
    let a: Leaf[i32] = make(7);
    let alias: Leaf[i32] = a;
    let n = read(a) + read(alias);
    let s: Leaf[string] = text("hello");
    print(s.n);
    let wide: Leaf[i64] = Leaf { n: 9 };
    let p: Plain[i32] = Plain { n: 3 };
    if (wide.n != 9) { return 5; }
    print("used");
    return n + p.n - 17;
}
`, "hello\nused\ndrop Leaf\ndrop Leaf\ndrop Leaf"},
	{"trait-method-collision", `import "core/mem";
trait Other { function (self: Self) drop(): (); }
struct Leaf[T] { n: T }
impl[T] Other for Leaf[T] {
    function (self: Self) drop(): () { print("wrong generic Other"); }
}
impl[T] mem.Drop for Leaf[T] {
    function (self: Self) drop(): () { print("generic Drop"); }
}
struct Plain { n: i32 }
impl Other for Plain {
    function (self: Self) drop(): () { print("wrong plain Other"); }
}
impl mem.Drop for Plain {
    function (self: Self) drop(): () { print("plain Drop"); }
}
@noinline function make(n: i32): Leaf[i32] { return Leaf { n: n }; }
function main(): i32 {
    let a = make(7);
    let b = Plain { n: 9 };
    print("used");
    return a.n + b.n - 16;
}
`, "used\ngeneric Drop\nplain Drop"},
	{"generic-enum-specializations", `import "core/mem";
enum Signal[T] { Value(T), Empty }
impl[T] mem.Drop for Signal[T] {
  function (self: Self) drop(): () { print("drop Signal"); }
}
@noinline function make(n: i32): Signal[i32] { return Signal.Value(n); }
@noinline function read(s: Signal[i32]): i32 {
  match (s) { Value(n) => { return n; }, Empty => { return 0; } }
}
function main(): i32 {
  let a = make(7);
  let alias = a;
  let n = read(a) + read(alias);
  let text: Signal[string] = Signal.Value("hello");
  match (text) { Value(s) => { print(s); }, Empty => { return 2; } }
  let empty: Signal[i32] = Signal.Empty();
  if (read(empty) != 0) { return 3; }
  print("used");
  return n - 14;
}
`, "hello\nused\ndrop Signal\ndrop Signal\ndrop Signal"},
	{"every-container-shape", `import "core/mem";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop " + self.n.to_string()); }
}
struct Holder { w: W }
enum E { Wrap(W), Empty }
function make(n: i32): W { return W { n: n }; }
function main(): i32 {
    let xs: W[] = [W { n: 1 }, W { n: 2 }];
    print("len " + xs.len().to_string());
    let h: Holder = Holder { w: W { n: 3 } };
    print("field " + h.w.n.to_string());
    let e: E = E.Wrap(W { n: 4 });
    match (e) { Wrap(v) => { print("payload " + v.n.to_string()); }, Empty => {} }
    let r: W = make(5);
    print("returned " + r.n.to_string());
    return 0;
}
`, "len 2\nfield 3\npayload 4\nreturned 5\ndrop 1\ndrop 2\ndrop 3\ndrop 4\ndrop 5"},
	{"enum-of-structs", `import "core/mem";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop W " + self.n.to_string()); }
}
struct V { s: string }
enum Carried { Wrap(W), Other(V) }
struct Note { text: string }
struct Memo { text: string }
enum Tagged { Note(Note), Memo(Memo) }
impl mem.Drop for Tagged {
    function (self: Self) drop(): () { print("drop Tagged"); }
}
@noinline function carried(n: i32): Carried { if (n > 0) { return Wrap(W { n: n }); } return Other(V { s: "v" }); }
@noinline function tagged(n: i32): Tagged { if (n > 0) { return Note(Note { text: "a" }); } return Memo(Memo { text: "b" }); }
function main(): i32 {
    let cs: Carried[] = [carried(1), carried(0), carried(2)];
    for c in cs {
        match (c) { Wrap(w) => { print("wrap " + w.n.to_string()); }, Other(v) => { print("other " + v.s); } }
    }
    let ts: Tagged[] = [tagged(1), tagged(0)];
    print("tagged " + ts.len().to_string());
    return 0;
}
`, "wrap 1\nother v\nwrap 2\ntagged 2\ndrop W 1\ndrop W 2\ndrop Tagged\ndrop Tagged"},
	{"static-constant-and-alias", `import "core/mem";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop " + self.n.to_string()); }
}
function main(): i32 {
    let a: W = W { n: 1 };
    let b: W = a;
    print("both " + a.n.to_string() + b.n.to_string());
    return 0;
}
`, "both 11\ndrop 1"},
	{"all-scalar-enum", `import "core/mem";
import "std/i32";
enum Sig { Open(i32), Closed }
impl mem.Drop for Sig {
    function (self: Self) drop(): () { print("drop Sig"); }
}
function main(): i32 {
    let s: Sig = Sig.Open(7);
    match (s) { Open(v) => { print("v " + v.to_string()); }, Closed => {} }
    print("end");
    return 0;
}
`, "v 7\ndrop Sig\nend"},
	{"self-overwrite", `import "core/mem";
import "std/i32";
struct W { v: i32[] }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop W" + self.v.len().to_string()); }
}
enum B { Keep(i32[]), Swap(i32[]) }
impl mem.Drop for B {
    function (self: Self) drop(): () { print("drop B"); }
}
function main(): i32 {
    let w: W = W { v: [0, 0] };
    let i: i32 = 0;
    while (i < 2) { w = W { v: [i] }; print("wi"); i = i + 1; }
    let b: B = B.Keep([0, 0]);
    let j: i32 = 0;
    while (j < 2) { b = B.Keep([j]); print("bj"); j = j + 1; }
    print("end");
    return 0;
}
`, "drop W2\nwi\ndrop W1\nwi\ndrop B\nbj\ndrop B\nbj\nend\ndrop W1\ndrop B"},
	{"reuse-donor", `import "core/mem";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop " + self.n.to_string()); }
}
@noinline function passthru(w: W): W { return w; }
function main(): i32 {
    let p: W = passthru(W { n: 2 });
    print("p " + p.n.to_string());
    let i: i32 = 0;
    while (i < 2) {
        let t: W = W { n: 10 + i };
        print("iter " + t.n.to_string());
        i = i + 1;
    }
    print("end");
    return 0;
}
`, "p 2\niter 10\ndrop 10\niter 11\nend\ndrop 2\ndrop 11"},
	{"cell-backed-root-lifetime", `import "core/mem";

struct State { roots: i32, drops: i32 }
struct Heap { state: Cell[State] }
struct Root { state: Cell[State], key: i32 }

impl mem.Drop for Root {
  @noinline function (self: Self) drop(): () {
    let state = self.state.get();
    self.state.set(State { roots: state.roots - 1, drops: state.drops + 1 });
  }
}

function require(ok: bool): () {
  if (!ok) {
    print("root lease check failed");
    exit(1);
  }
}

function root(h: Heap): Root {
  let state = h.state.get();
  h.state.set(State { ...state, roots: state.roots + 1 });
  return Root { state: h.state, key: 7 };
}

@noinline function observe(h: Heap, roots: Root[]): i32 {
  require(h.state.get().roots == 1);
  return roots[0].key;
}

@noinline function aliases(h: Heap): () {
  let first = root(h);
  let second = first;
  let values = [first, second];
  require(observe(h, values) == 7);
}

@noinline function escaped(h: Heap): Root {
  return root(h);
}

@noinline function returned(h: Heap): () {
  let kept = escaped(h);
  require(observe(h, [kept]) == 7);
}

@noinline function temporary(h: Heap): () {
  require(observe(h, [root(h)]) == 7);
}

@noinline function captured(h: Heap): () {
  let kept = root(h);
  let read = (): i32 => {
    require(h.state.get().roots == 1);
    return kept.key;
  };
  require(read() == 7);
}

function main(): i32 {
  let h = Heap { state: cell_new(State { roots: 0, drops: 0 }) };
  aliases(h);
  require(h.state.get().roots == 0 && h.state.get().drops == 1);
  returned(h);
  require(h.state.get().roots == 0 && h.state.get().drops == 2);
  temporary(h);
  require(h.state.get().roots == 0 && h.state.get().drops == 3);
  captured(h);
  require(h.state.get().roots == 0 && h.state.get().drops == 4);
  print("root leases pass");
  return 0;
}
`, "root leases pass"},
}

// rawTextDecls keeps text in raw memory: a length byte, then the bytes. The
// address is a plain usize, which no reference count keeps alive.
const rawTextDecls = `@noinline function raw_new(n: i32): usize { unsafe { let h: usize = __alloc(n + 8); __store_u8(h, 0); return h; } }
@noinline function raw_free(h: usize): () { unsafe { __free(h, 16); } }
@noinline function raw_len(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
@noinline function raw_push(h: usize, s: string): () {
    unsafe {
        let n: i32 = raw_len(h);
        for i in 0..s.len() { __store_u8(h + ((n + i + 1) as usize), s[i] as i32); }
        __store_u8(h, n + s.len());
    }
}
@noinline function raw_take(h: usize): string {
    unsafe {
        let out: u8[] = [];
        for i in 0..raw_len(h) { out = out.append(__load_u8(h + ((i + 1) as usize)) as u8); }
        __store_u8(h, 0);
        return string_from_bytes_unchecked(out);
    }
}
`

var dropOrderCases = []dropCase{
	{"handle-from-a-branch-a-loop-and-a-call", `import "core/mem";
import "std/process";
` + rawTextDecls + `struct Blk { h: usize }
impl mem.Drop for Blk {
    function (self: Blk) drop(): () { print("drop"); raw_free(self.h); }
}
enum Pick { A, B, C }
@noinline function make(n: i32): Blk { return Blk { h: raw_new(n) }; }
@noinline function same(h: usize): usize { return h; }
@noinline function either(a: usize, b: usize, first: bool): usize { if (first) { return a; } return b; }
@noinline function yes(): bool { return process.arguments().len() < 5; }
@noinline function pick(): Pick {
    let n = process.arguments().len();
    if (n > 7) { return Pick.A; }
    if (n < 5) { return Pick.B; }
    return Pick.C;
}
function branch(): i32 {
    let a: Blk = make(8);
    let b: Blk = make(8);
    let h: usize = if (yes()) { a.h } else { b.h };
    raw_push(h, "i");
    print("branch");
    print(raw_take(h));
    return 1;
}
function arms(p: Pick): i32 {
    let a: Blk = make(8);
    let b: Blk = make(8);
    let c: Blk = make(8);
    let h: usize = match (p) { A => a.h, B => b.h, C => c.h };
    raw_push(h, "m");
    print("arms");
    print(raw_take(h));
    return 2;
}
function turns(n: i32): i32 {
    let a: Blk = make(8);
    let b: Blk = make(8);
    let h: usize = a.h;
    for i in 0..n {
        h = if (i % 2 == 0) { b.h } else { a.h };
    }
    raw_push(h, "l");
    print("turns");
    print(raw_take(h));
    return 3;
}
function wide(): i32 {
    let a: Blk = make(8);
    let b: Blk = make(8);
    let x = a.h as u64;
    let y = b.h as u64;
    let h = (if (yes()) { x } else { y }) as usize;
    raw_push(h, "c");
    print("wide");
    print(raw_take(h));
    return 4;
}
function result(): i32 {
    let b: Blk = make(8);
    let h = same(b.h);
    raw_push(h, "r");
    print("result");
    print(raw_take(h));
    return 5;
}
function two(): i32 {
    let a: Blk = make(8);
    let b: Blk = make(8);
    let h = either(a.h, b.h, yes());
    raw_push(h, "t");
    print("two");
    print(raw_take(h));
    return 6;
}
function main(): i32 {
    print("= " + branch().to_string());
    print("= " + arms(pick()).to_string());
    print("= " + turns(process.arguments().len() + 3).to_string());
    print("= " + wide().to_string());
    print("= " + result().to_string());
    print("= " + two().to_string());
    return 0;
}
`, "branch\ndrop\ndrop\ni\n= 1\narms\ndrop\ndrop\ndrop\nm\n= 2\nturns\ndrop\ndrop\nl\n= 3\nwide\ndrop\ndrop\nc\n= 4\nresult\ndrop\nr\n= 5\ntwo\ndrop\ndrop\nt\n= 6"},
	{"record-in-the-frame-drops-at-each-exit", `import "core/mem";
struct Gate { id: i32 }
impl mem.Drop for Gate {
    function (self: Gate) drop(): () { print("drop " + self.id.to_string()); }
}
@noinline function early(n: i32): i32 {
    let g: Gate = Gate { id: n };
    if (n > 2) { return g.id * 10; }
    print("late");
    return g.id;
}
@noinline function keep(g: Gate): i32 { return g.id; }
@noinline function escapes(n: i32): i32 {
    let g: Gate = Gate { id: n };
    let k = keep(g);
    print("kept");
    return k;
}
function main(): i32 {
    let total: i32 = 0;
    for i in 0..3 {
        let g: Gate = Gate { id: i };
        total += g.id;
    }
    print("= " + total.to_string());
    print("= " + early(1).to_string());
    print("= " + early(5).to_string());
    print("= " + escapes(9).to_string());
    let a: Gate = Gate { id: 100 };
    let b: Gate = Gate { id: 200 };
    print("= " + (a.id + b.id).to_string());
    return 0;
}
`, "drop 0\ndrop 1\ndrop 2\n= 3\nlate\ndrop 1\n= 1\ndrop 5\n= 50\ndrop 9\nkept\n= 9\ndrop 100\ndrop 200\n= 300"},
	{"handle-outlives-call-result-and-payload", `import "core/mem";
` + rawTextDecls + `struct Blk { h: usize }
impl mem.Drop for Blk {
    function (self: Blk) drop(): () { print("drop"); raw_free(self.h); }
}
enum Slot { Full(usize), Empty }
impl mem.Drop for Slot {
    function (self: Slot) drop(): () {
        print("drop slot");
        match (self) { Full(h) => { raw_free(h); }, Empty => {} }
    }
}
@noinline function make(n: i32): Blk { return Blk { h: raw_new(n) }; }
@noinline function slot(n: i32): Slot { return Slot.Full(raw_new(n)); }
@noinline function same(h: usize): usize { return h; }
function size(b: Blk): i32 { return raw_len(same(b.h)); }
function through_call(): i32 {
    let b: Blk = make(8);
    raw_push(b.h, "abc");
    let n = size(b);
    print("sized");
    return n;
}
function payload(): i32 {
    let s: Slot = slot(8);
    match (s) {
        Full(h) => {
            raw_push(h, "p");
            print("payload");
            print(raw_take(h));
        },
        Empty => {}
    }
    return 5;
}
function main(): i32 {
    print("= " + through_call().to_string());
    print("= " + payload().to_string());
    return 0;
}
`, "drop\nsized\n= 3\npayload\ndrop slot\np\n= 5"},
	{"handle-outlives-last-read-of-owner", `import "core/mem";
` + rawTextDecls + `struct Blk { h: usize }
impl mem.Drop for Blk {
    function (self: Blk) drop(): () { print("drop"); raw_free(self.h); }
}
struct Pair { b: Blk, n: i32 }
@noinline function make(n: i32): Blk { return Blk { h: raw_new(n) }; }
function add(b: Blk, s: string): () { raw_push(b.h, s); }
function local(): i32 {
    let b: Blk = make(8);
    let h: usize = b.h;
    raw_push(h, "x");
    print("pushed");
    raw_push(h, "y");
    print(raw_take(h));
    return 1;
}
function spliced(): i32 {
    let b: Blk = make(8);
    add(b, "a");
    print("added");
    add(b, "b");
    let h: usize = b.h;
    print(raw_take(h));
    return 2;
}
function nested(): i32 {
    let p: Pair = Pair { b: make(8), n: 3 };
    let h: usize = p.b.h;
    raw_push(h, "n");
    print("held");
    print(raw_take(h));
    return 3;
}
function main(): i32 {
    print("= " + local().to_string());
    print("= " + spliced().to_string());
    print("= " + nested().to_string());
    return 0;
}
`, "pushed\ndrop\nxy\n= 1\nadded\ndrop\nab\n= 2\nheld\ndrop\nn\n= 3"},
	{"inlined-finalizer-reads-counted-field", `import "core/mem";
struct Res { id: i32, name: string }
impl mem.Drop for Res {
    function (self: Self) drop(): () { print(self.name); }
}
@noinline function make(n: i32): Res {
    return Res { id: n, name: "r" + n.to_string() };
}
function main(): i32 {
    for i in 0..3 {
        let a = make(i);
        let k = a.id;
    }
    return 0;
}
`, "r0\nr1\nr2"},
	{"inlined-finalizer-reads-counted-field-on-one-branch", `import "core/mem";
struct Res { id: i32, name: string, tag: string }
impl mem.Drop for Res {
    function (self: Self) drop(): () {
        if (self.id > 0) {
            print(self.name);
        }
        print(self.tag + self.name);
    }
}
@noinline function make(n: i32): Res {
    return Res { id: n, name: "r" + n.to_string(), tag: "t" };
}
function main(): i32 {
    for i in 0..2 {
        let a = make(i);
        let k = a.id;
    }
    return 0;
}
`, "tr0\nr1\ntr1"},
	{"inlined-producer-read-by-field", `import "std/string";
import "std/i32";
import "core/mem";
struct Guard { name: string, n: i32 }
impl mem.Drop for Guard {
    function (self: Self) drop(): () { print(f"dropping {self.name}"); }
}
function make(n: i32): Guard {
    return Guard { name: "g" + n.to_string(), n: n };
}
function use_it(n: i32): i32 {
    let g: Guard = make(n);
    print("in use_it");
    print(g.name);
    return g.n;
}
function main(): i32 {
    let r: i32 = use_it(7);
    print("after");
    return r - 7;
}
`, "in use_it\ng7\ndropping g7\nafter"},
	{"local-construction-and-join", `import "core/mem";
import "std/i32";
struct Guard { name: string, n: i32 }
impl mem.Drop for Guard {
    function (self: Self) drop(): () { print("drop " + self.name); }
}
function local_fields(): i32 {
    let g: Guard = Guard { name: "local", n: 1 };
    print("local in");
    print(g.name);
    return g.n;
}
function joined(c: bool): i32 {
    let g: Guard = Guard { name: "else", n: 11 };
    if (c) {
        g = Guard { name: "then", n: 10 };
    }
    print("joined " + g.name);
    return g.n;
}
function main(): i32 {
    print("= " + local_fields().to_string());
    print("= " + joined(true).to_string());
    print("= " + joined(false).to_string());
    return 0;
}
`, "local in\nlocal\ndrop local\n= 1\ndrop else\njoined then\ndrop then\n= 10\njoined else\ndrop else\n= 11"},
	{"argument-borrowed-and-consumed", `import "core/mem";
import "std/i32";
struct Guard { name: string, n: i32 }
impl mem.Drop for Guard {
    function (self: Self) drop(): () { print("drop " + self.name); }
}
function mk(s: string, n: i32): Guard { return Guard { name: s, n: n }; }
function show(g: Guard): () { print("show " + g.name); }
function consume(g: Guard): i32 { print("consume " + g.name); return g.n; }
function borrowed(): i32 {
    let g: Guard = mk("borrowed", 2);
    show(g);
    print("after show");
    return g.n;
}
function consumed(): i32 {
    let g: Guard = mk("consumed", 3);
    print("before consume");
    let r: i32 = consume(g);
    print("after consume");
    return r;
}
function main(): i32 {
    print("= " + borrowed().to_string());
    print("= " + consumed().to_string());
    return 0;
}
`, "show borrowed\nafter show\ndrop borrowed\n= 2\nbefore consume\nconsume consumed\ndrop consumed\nafter consume\n= 3"},
	{"returned-and-reassigned", `import "core/mem";
import "std/i32";
struct Guard { name: string, n: i32 }
impl mem.Drop for Guard {
    function (self: Self) drop(): () { print("drop " + self.name); }
}
function built_returned(): Guard {
    let g: Guard = Guard { name: "returned", n: 4 };
    print("built " + g.name);
    return g;
}
function returned(): i32 {
    let g: Guard = built_returned();
    print("got " + g.name);
    return g.n;
}
function reassigned(): i32 {
    let g: Guard = Guard { name: "first", n: 8 };
    print("re " + g.name);
    let a: i32 = g.n;
    g = Guard { name: "second", n: 9 };
    print("re " + g.name);
    return a + g.n;
}
function main(): i32 {
    print("= " + returned().to_string());
    print("= " + reassigned().to_string());
    return 0;
}
`, "built returned\ngot returned\ndrop returned\n= 4\nre first\ndrop first\nre second\ndrop second\n= 17"},
	{"containers-and-payloads", `import "core/mem";
import "std/i32";
struct Guard { name: string, n: i32 }
impl mem.Drop for Guard {
    function (self: Self) drop(): () { print("drop " + self.name); }
}
struct Holder { g: Guard, k: i32 }
enum Slot { Full(Guard), Empty }
enum Sig { Open(i32), Closed }
impl mem.Drop for Sig {
    function (self: Self) drop(): () { print("drop Sig"); }
}
function in_struct(): i32 {
    let h: Holder = Holder { g: Guard { name: "field", n: 5 }, k: 1 };
    print("holder");
    print(h.g.name);
    return h.g.n + h.k;
}
function in_array(): i32 {
    let xs: Guard[] = [Guard { name: "a0", n: 6 }, Guard { name: "a1", n: 7 }];
    print("array");
    print(xs[0].name);
    return xs[0].n + xs[1].n;
}
function payload(): i32 {
    let s: Slot = Slot.Full(Guard { name: "payload", n: 12 });
    print("slot");
    match (s) { Full(v) => { print(v.name); return v.n; }, Empty => { return 0; } }
}
function sig(): i32 {
    let s: Sig = Sig.Open(13);
    print("sig");
    match (s) { Open(v) => { return v; }, Closed => { return 0; } }
}
function main(): i32 {
    print("= " + in_struct().to_string());
    print("= " + in_array().to_string());
    print("= " + payload().to_string());
    print("= " + sig().to_string());
    return 0;
}
`, "holder\nfield\ndrop field\n= 6\narray\na0\ndrop a0\ndrop a1\n= 13\nslot\npayload\ndrop payload\n= 12\nsig\ndrop Sig\n= 13"},
}

func sortedLines(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func importedGenericDropProject(t *testing.T) string {
	t.Helper()
	module := filepath.Join(t.TempDir(), "leaf.fern")
	source := `import "core/mem" as memory;
pub struct Leaf[T] { n: T }
impl[T] memory.Drop for Leaf[T] {
    function (self: Self) drop(): () { print("imported Drop"); }
}
@noinline pub function make(n: i32): Leaf[i32] { return Leaf { n: n }; }
`
	if err := os.WriteFile(module, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(filepath.Dir(module), "main.fern")
	main := `import "./leaf" as leaves;
function main(): i32 {
    let a: leaves.Leaf[i32] = leaves.make(7);
    print("used");
    return a.n - 7;
}
`
	if err := os.WriteFile(entry, []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	return entry
}

func runDropCases(t *testing.T, run func(t *testing.T, src string) (int, string)) {
	check := func(cases []dropCase, norm func(string) string, how string) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				code, out := run(t, tc.src)
				if code != 0 || norm(out) != norm(tc.lines) {
					t.Errorf("exit %d; lines %q, want %s %q", code, out, how, tc.lines)
				}
			})
		}
	}
	check(dropFinalizerCases, sortedLines, "the multiset of")
	check(dropOrderCases, func(s string) string { return strings.TrimRight(s, "\n") }, "in order")
}

func TestSelfHostDropFinalizersRunOnceIRX86_64(t *testing.T) {
	cli := newStrictCLI(t)
	runDropCases(t, func(t *testing.T, src string) (int, string) {
		return cli.runX86(t, cli.emit(t, "x86-64-linux", src))
	})
}

func TestSelfHostDropFinalizersRunOnceIRArm64(t *testing.T) {
	gcc, qemu := arm64Tooling(t)
	cli := newStrictCLI(t)
	runDropCases(t, func(t *testing.T, src string) (int, string) {
		return runArm64(t, gcc, qemu, cli.emit(t, "arm64-linux", src))
	})
}

func TestSelfHostDropFinalizersRunOnceIRArm64Darwin(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires an ARM64 Darwin host")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driver := buildSelfHostBinArm64Darwin(t, dir, "fern.fern", "fern")
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	runDropCases(t, func(t *testing.T, src string) (int, string) {
		proj := t.TempDir()
		entry := filepath.Join(proj, "main.fern")
		if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(proj, "main")
		compile := exec.Command(driver, "-target", "arm64-darwin", "-sanitize", "-o", bin, entry, stdlib)
		compile.Env = childEnv("FERN_IR_VERIFY=1", "FERN_STRICT_IR=1")
		if out, err := compile.CombinedOutput(); err != nil {
			t.Fatalf("compile finalizer case: %v\n%s", err, out)
		}
		run := exec.Command(bin)
		run.Env = childEnv("FERN_LEAKCHECK=1")
		var stderr bytes.Buffer
		run.Stderr = &stderr
		out, err := run.Output()
		if err != nil {
			t.Fatalf("run finalizer case: %v\nstdout: %s\nstderr: %s", err, out, stderr.String())
		}
		assertBalancedCensus(t, stderr.String())
		return run.ProcessState.ExitCode(), string(out)
	})
}

func TestSelfHostDropFinalizersRunOnceWasmIR(t *testing.T) {
	cli := newStrictCLI(t)
	runDropCases(t, func(t *testing.T, src string) (int, string) {
		return runWasm(t, cli.emit(t, "wasm32-wasi", src))
	})
}

func TestSelfHostGenericDropCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []dropCase{dropFinalizerCases[0], dropFinalizerCases[1], dropFinalizerCases[2]} {
		t.Run(tc.name, func(t *testing.T) {
			for _, target := range []string{"arm64-linux", "x86-64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					stderr, code := cli.exitOf(t, tc.src, target, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
					if code != 0 {
						t.Fatalf("generic finalizer exited %d: %s", code, stderr)
					}
					assertBalancedCensus(t, stderr)
				})
			}
		})
	}
}

func TestSelfHostImportedGenericDrop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	entry := importedGenericDropProject(t)
	env := []string{"FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1"}
	for _, target := range []string{"arm64-linux", "x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			var cmd *exec.Cmd
			switch target {
			case "arm64-linux":
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, entry, env...))
			case "x86-64-linux":
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, entry, env...))
			case "wasm32-wasi":
				cmd = exec.Command(e2eharness.Wasmtime(t), "run", cli.emit(t, entry, target, env...))
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil || string(out) != "used\nimported Drop\n" {
				t.Fatalf("imported finalizer: %v; stdout %q; stderr %s", err, out, stderr.String())
			}
			assertBalancedCensus(t, stderr.String())
		})
	}
}
