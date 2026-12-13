package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var payloadTakeIRCases = []struct {
	name      string
	src       string
	maxAllocs int64
}{
	{"field-take-past-a-lend-of-other-slots", `struct A { pads: i32[], n: i32, s1: string, s2: string, s3: string, s4: string, s5: string, s6: string, s7: string, s8: string, s9: string, x1: i32[], x2: i32[], x3: i32[], x4: i32[] }
@noinline
function inner(a: A): i32 { return a.n + a.x1.len(); }
@noinline
function count(a: A): i32 { return inner(a) + a.s1.len(); }
@noinline
function step(own a: A, x: i32): A {
    return A { ...a, pads: a.pads.append(x).append(count(a)) };
}
function main(): i32 {
    let a = A { pads: [], n: 2, s1: "ab", s2: "", s3: "", s4: "", s5: "", s6: "", s7: "", s8: "", s9: "", x1: [7], x2: [], x3: [], x4: [] };
    let i: i32 = 0;
    while (i < 500) { a = step(a, i); i = i + 1; }
    if (a.pads.len() != 1000 || a.pads[1] != 5 || a.pads[998] != 499) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"field-lend-that-reads-the-slot-sees-the-old-field", `struct A { pads: i32[], n: i32, s1: string, s2: string, s3: string, s4: string, s5: string, s6: string, s7: string, s8: string, s9: string, x1: i32[], x2: i32[], x3: i32[], x4: i32[] }
@noinline
function count(a: A): i32 { return a.pads.len(); }
@noinline
function step(own a: A, x: i32): A {
    return A { ...a, pads: a.pads.append(x).append(count(a)) };
}
function main(): i32 {
    let a = A { pads: [], n: 2, s1: "ab", s2: "", s3: "", s4: "", s5: "", s6: "", s7: "", s8: "", s9: "", x1: [7], x2: [], x3: [], x4: [] };
    let i: i32 = 0;
    while (i < 50) { a = step(a, i); i = i + 1; }
    if (a.pads.len() != 100 || a.pads[1] != 0 || a.pads[3] != 2 || a.pads[99] != 98) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 1000},
	{"element-take-survives-a-keeping-update", `import "std/array";
struct Send { buf: u8[], fin: boolean }
struct St { id: i64, send: Send }
struct Streams { list: St[], n: i32, refused: string }
function refuse(own s: Streams, why: string): Streams {
    return Streams { ...s, refused: why };
}
function put(own s: Streams, i: i32, st: St): Streams {
    return Streams { ...s, list: s.list.with(i, st) };
}
@noinline
function write_at(own s: Streams, i: i32, data: u8[]): Streams {
    let st: St = s.list[i];
    let buf: u8[] = st.send.buf.concat(data);
    return put(refuse(s, ""), i, St { ...st, send: Send { ...st.send, buf: buf } });
}
function main(): i32 {
    let chunk: u8[] = [1 as u8, 2 as u8, 3 as u8, 4 as u8];
    let s: Streams = Streams { list: [St { id: 0, send: Send { buf: [], fin: false } }, St { id: 4, send: Send { buf: [], fin: false } }], n: 2, refused: "" };
    
    let i: i32 = 0;
    while (i < 200) { s = write_at(s, 1, chunk); i = i + 1; }
    if (s.list[1].send.buf.len() != 800 || s.list[0].send.buf.len() != 0 || s.list[1].id != 4) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"element-take-through-spliced-update", `import "std/array";
struct Send { buf: u8[], fin: boolean }
struct St { id: i64, send: Send }
struct Streams { list: St[], n: i32, refused: string }
function refuse(s: Streams, why: string): Streams {
    return Streams { ...s, refused: why };
}
function put(s: Streams, i: i32, st: St): Streams {
    return Streams { ...s, list: s.list.with(i, st) };
}
@noinline
function write_at(s: Streams, i: i32, data: u8[]): Streams {
    let st: St = s.list[i];
    let buf: u8[] = st.send.buf.concat(data);
    return put(refuse(s, ""), i, St { ...st, send: Send { ...st.send, buf: buf } });
}
function main(): i32 {
    let chunk: u8[] = [1 as u8, 2 as u8, 3 as u8, 4 as u8];
    let s: Streams = Streams { list: [St { id: 0, send: Send { buf: [], fin: false } }, St { id: 4, send: Send { buf: [], fin: false } }], n: 2, refused: "" };
    let keep: Streams = s;
    let i: i32 = 0;
    while (i < 200) { s = write_at(s, 1, chunk); i = i + 1; }
    if (s.list[1].send.buf.len() != 800 || s.list[0].send.buf.len() != 0 || s.list[1].id != 4 || keep.list[1].send.buf.len() != 0) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"variant-rebuilt-past-a-branch", `struct S { xs: i32[], n: i32 }
enum E { A(S), B }
struct C { es: E[], k: i32 }
@noinline
function step(s: S): Result[S, i32] {
    if (s.n < 0) { return Err(s.n); }
    return Ok(S { ...s, n: s.n + 1 });
}
@noinline
function send(c: C, at: i32): C {
    match (c.es[at]) {
        A(s) => {
            c = C { ...c, es: c.es.with(at, B) };
            match (step(s)) {
                Ok(s2) => { return C { ...c, es: c.es.with(at, A(s2)) }; },
                Err(_) => { return c; }
            }
        },
        _ => {}
    }
    return c;
}
function main(): i32 {
    let c: C = C { es: [A(S { xs: [1, 2], n: 0 }), B], k: 0 };
    let i: i32 = 0;
    while (i < 1000) { c = send(c, 0); i = i + 1; }
    if let A(s) = c.es[0] {
        if (s.n != 1000 || s.xs.len() != 2) { return 1; }
    } else {
        return 2;
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 10},
	{"variant-rebuilt-inside-a-kept-update", `struct S { xs: i32[], n: i32 }
enum E { A(S), B }
struct C { es: E[], k: i32, name: string, tags: i32[], m: i32, w: i32[] }
@noinline
function step(s: S): Result[S, i32] {
    if (s.n < 0) { return Err(s.n); }
    return Ok(S { ...s, n: s.n + 1 });
}
@noinline
function sink(c: C, at: i32): C {
    if (at < 0) { return C { ...c, k: c.k + 1 }; }
    return c;
}
@noinline
function send(c: C, at: i32): C {
    match (c.es[at]) {
        A(s) => {
            c = C { ...c, es: c.es.with(at, B) };
            match (step(s)) {
                Ok(s2) => { return sink(C { ...c, es: c.es.with(at, A(s2)) }, at); },
                Err(_) => { return c; }
            }
        },
        _ => {}
    }
    return c;
}
function main(): i32 {
    let c: C = C { es: [A(S { xs: [1, 2], n: 0 }), B], k: 3, name: "conn" + "-1", tags: [4, 5], m: 6, w: [7] };
    let i: i32 = 0;
    while (i < 1000) { c = send(c, 0); i = i + 1; }
    if let A(s) = c.es[0] {
        if (s.n != 1000 || s.xs.len() != 2 || c.k != 3 || c.name != "conn-1" || c.tags[1] != 5 || c.w[0] != 7) { return 1; }
    } else {
        return 2;
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 10},
	{"element-take-across-a-branch", `import "std/array";
struct Frames { buf: u8[], left: i64 }
struct Req { id: i64, frames: Frames, fin: boolean }
struct Sess { reqs: Req[], n: i32, tag: string }
function put(s: Sess, i: i32, r: Req): Sess {
    return Sess { ...s, reqs: s.reqs.with(i, r) };
}
@noinline
function on_bytes(s: Sess, i: i32, bytes: u8[], fin: boolean): Sess {
    let r: Req = s.reqs[i];
    r = Req { ...r, frames: Frames { ...r.frames, buf: r.frames.buf.concat(bytes) }, fin: r.fin || fin };
    return put(s, i, r);
}
function main(): i32 {
    let chunk: u8[] = [1 as u8, 2 as u8, 3 as u8, 4 as u8];
    let s: Sess = Sess { reqs: [Req { id: 0, frames: Frames { buf: [], left: 0 }, fin: false }, Req { id: 4, frames: Frames { buf: [], left: 0 }, fin: false }], n: 2, tag: "" };
    let keep: Sess = s;
    let i: i32 = 0;
    while (i < 200) { s = on_bytes(s, 1, chunk, i == 199); i = i + 1; }
    if (s.reqs[1].frames.buf.len() != 800 || !s.reqs[1].fin || s.reqs[0].fin || s.reqs[1].id != 4 || keep.reqs[1].frames.buf.len() != 0 || keep.reqs[1].fin) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"element-take-returns-through-a-spliced-join", `import "std/array";
enum RBody { Text(string), Bytes(u8[]) }
struct Resp { status: i32, body: RBody }
struct Conn { n: i64, date: string, log: u8[] }
struct Q { conns: Conn[], k: i32 }
struct Conns { quic: Q, date: string, serial: i32 }
function (r: Resp) body_bytes(): u8[] {
    match (r.body) {
        Text(s) => { return s.bytes(); },
        Bytes(b) => { return b; }
    }
}
@noinline
function (c: Conn) with_date(d: string): Conn {
    if (d == c.date) { return c; }
    return Conn { ...c, date: d };
}
@noinline
function (c: Conn) __respond_with(id: i64, bytes: [u8]): Conn {
    return Conn { ...c, n: c.n + id + bytes.len() as i64, log: c.log.append(bytes.len() as u8) };
}
function respond(c: Conn, id: i64, resp: Resp): Conn {
    match (resp.body) {
        Text(s) => { return c.__respond_with(id, s.as_bytes()); },
        _ => { return c.__respond_with(id, resp.body_bytes()); }
    }
}
@noinline
function h3_respond(own c: Conns, i: i32, id: i64, resp: Resp): Conns {
    if (i < 0) { return c; }
    let q: Q = c.quic;
    return Conns { ...c, quic: Q { ...q, conns: q.conns.with(i, respond(q.conns[i].with_date(c.date), id, resp)) } };
}
function main(): i32 {
    let conns: Conn[] = [];
    for i in 0..4 {
        conns = conns.append(Conn { n: i as i64, date: "", log: [] });
    }
    let c: Conns = Conns { quic: Q { conns: conns, k: 0 }, date: "today", serial: 7 };
    for round in 0..1000 {
        let body: RBody = if (round % 2 == 0) { Text("hello") } else { Bytes([1 as u8, 2 as u8]) };
        c = h3_respond(c, round % 4, round as i64, Resp { status: 200, body: body });
    }
    if (c.quic.conns[0].n != 125750 || c.quic.conns[1].log.len() != 250 || c.quic.conns[3].date != "today" || c.serial != 7) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 1100},
	{"element-take-through-a-reused-donor", `import "std/array";
struct Req { buf: u8[], fin: boolean }
struct St { reqs: Req[], n: i32 }
struct H { st: St, tag: i32 }
@noinline
function feed(h: H, i: i32, data: u8[], fin: boolean): H {
    let r: Req = h.st.reqs[i];
    let buf: u8[] = r.buf.concat(data);
    let done: boolean = r.fin || fin;
    let st: St = St { ...h.st, reqs: h.st.reqs.with(i, Req { ...r, buf: buf, fin: done }) };
    return H { ...h, st: st };
}
function main(): i32 {
    let chunk: u8[] = [1 as u8, 2 as u8, 3 as u8];
    let h: H = H { st: St { reqs: [Req { buf: [], fin: false }, Req { buf: [], fin: false }], n: 2 }, tag: 7 };
    let keep: H = h;
    let i: i32 = 0;
    while (i < 100) { h = feed(h, 1, chunk, i == 99); i = i + 1; }
    if (h.st.reqs[1].buf.len() != 300 || !h.st.reqs[1].fin || h.st.reqs[0].fin || h.st.n != 2 || h.tag != 7 || keep.st.reqs[1].buf.len() != 0) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 20},
	{"owned-box-updates-in-place", `enum Box { Full(i32[]), Empty }
@noinline
function put(own b: Box, i: i32, x: i32): Box {
    match (b) {
        Full(xs) => { return Full(xs.with(i, x)); },
        Empty => { return Empty; }
    }
}
function main(): i32 {
    let b: Box = Full([0, 0, 0]);
    let i: i32 = 0;
    while (i < 30) { b = put(b, i % 3, i); i = i + 1; }
    match (b) {
        Full(xs) => { if (xs[0] + xs[1] + xs[2] != 27 + 28 + 29) { return 1; } },
        Empty => { return 2; }
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 32},
	{"element-read-outlives-the-update", `enum Node { Branch(Node[]), Leaf(i32), Nil }
@noinline
function swap(own n: Node, at: i32, v: i32): Node {
    match (n) {
        Branch(kids) => {
            let nil: Node = Nil;
            let child: Node = kids[at];
            let rest: Node[] = kids.with(at, nil);
            child = swap(child, 0, v);
            return Branch(rest.with(at, child));
        },
        Leaf(_) => { return Leaf(v); },
        Nil => { return Nil; }
    }
}
function main(): i32 {
    let leaf: Node = Leaf(0);
    let inner: Node = Branch([leaf]);
    let n: Node = Branch([inner]);
    let i: i32 = 0;
    while (i < 20) { n = swap(n, 0, i); i = i + 1; }
    match (n) {
        Branch(a) => {
            match (a[0]) {
                Branch(b) => { match (b[0]) { Leaf(v) => { if (v != 19) { return 1; } }, Branch(_) => { return 2; }, Nil => { return 3; } } },
                Leaf(_) => { return 4; }, Nil => { return 5; }
            }
        },
        Leaf(_) => { return 6; }, Nil => { return 7; }
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 105},
	{"sibling-slot-survives-the-take", `enum Pair { Both(i32[], i32[]), Neither }
@noinline
function left(own p: Pair, x: i32): Pair {
    match (p) {
        Both(a, b) => { return Both(a.with(0, x), b); },
        Neither => { return Neither; }
    }
}
function main(): i32 {
    let p: Pair = Both([1, 2], [5, 6]);
    let i: i32 = 0;
    while (i < 20) { p = left(p, i); i = i + 1; }
    match (p) {
        Both(a, b) => { if (a[0] != 19 || a[1] != 2 || b[0] != 5 || b[1] != 6) { return 1; } },
        Neither => { return 2; }
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 23},
	{"borrowed-box-is-not-taken", `enum Box { Full(i32[]), Empty }
@noinline
function bump(b: Box, i: i32): Box {
    match (b) {
        Full(xs) => { return Full(xs.with(i, 7)); },
        Empty => { return Empty; }
    }
}
function main(): i32 {
    let b: Box = Full([1, 2, 3]);
    let c: Box = bump(b, 0);
    match (b) { Full(xs) => { if (xs[0] != 1) { return 1; } }, Empty => { return 2; } }
    match (c) { Full(ys) => { if (ys[0] != 7) { return 3; } }, Empty => { return 4; } }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 4},
	{"map-field-of-owned-record-updates-in-place", `import "core/map";
struct Db { entries: Map[i64, i64], n: i32 }
@noinline
function step(own db: Db, k: i64, v: i64): Db {
    return Db { ...db, entries: db.entries.insert(k, v), n: db.n + 1 };
}
function main(): i32 {
    let db: Db = Db { entries: Map {}, n: 0 };
    let i: i32 = 0;
    while (i < 200) { db = step(db, (i % 50) as i64, i as i64); i = i + 1; }
    if (db.entries.len() != 50 || db.n != 200 || db.entries.get_or(7i64, 0i64) != 157i64) { return 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 450},
	{"map-field-of-borrowed-record-is-not-taken", `import "core/map";
struct Db { entries: Map[i64, i64], n: i32 }
@noinline
function with_key(db: Db, k: i64): Db {
    return Db { ...db, entries: db.entries.insert(k, 9i64), n: db.n + 1 };
}
function main(): i32 {
    let db: Db = Db { entries: Map {}, n: 0 };
    db = Db { ...db, entries: db.entries.insert(1i64, 1i64) };
    let other: Db = with_key(db, 2i64);
    if (db.entries.len() != 1 || db.entries.get_or(2i64, 0i64) != 0i64) { return 1; }
    if (other.entries.len() != 2 || other.entries.get_or(2i64, 0i64) != 9i64) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 16},
	{"socket-field-of-a-fresh-record-is-not-taken", `struct Q { sock: Socket, names: string[] }
struct C { quic: Q, n: i32 }
function adopt(fd: i32): Socket {
    unsafe { return __socket_from_fd(fd); }
}
@noinline
function sent(s: Socket, name: string): i32 {
    return s.fd + name.len();
}
@noinline
function flush(own c: C): C {
    let built: C = C { ...c, quic: Q { ...c.quic, names: c.quic.names.append("x" + c.n.to_string()) } };
    let k: i32 = sent(built.quic.sock, built.quic.names[0]);
    return C { ...built, n: built.n + k };
}
@noinline
function closed(q: Q): i32 {
    if (q.sock.fd < 0) { return 0 - 100; }
    return q.names.len();
}
@noinline
function finish(own c: C): i32 {
    let n: i32 = c.n;
    return closed(c.quic) + n;
}
function main(): i32 {
    let c: C = C { quic: Q { sock: adopt(0 - 2), names: [] }, n: 0 };
    c = flush(c);
    c = flush(c);
    if (c.quic.sock.fd != 0 - 2 || c.n != 0 || c.quic.names.len() != 2) { return 1; }
    if (finish(c) != 0 - 100) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 16},
}

func censusWithin(t *testing.T, name, stderr string, maxAllocs int64) {
	t.Helper()
	summary := leakSummaryLine(stderr)
	if summary == "" {
		t.Fatalf("%s: no leakcheck summary on stderr: %q", name, stderr)
	}
	var allocs, frees, live int64
	if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
		t.Fatalf("%s: parse %q: %v", name, summary, err)
	}
	if allocs != frees || live != 0 {
		t.Errorf("%s: %s — every block the run takes must come back, and none twice", name, summary)
	}
	if allocs > maxAllocs {
		t.Errorf("%s: %s — allocs above %d: a buffer is being copied where it should be updated in place", name, summary, maxAllocs)
	}
}

func selfHostCLIRun(t *testing.T, fernBin, stdlibRoot, src, target string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prog")
	args := []string{"-target", target, "-o", out, in, stdlibRoot}
	if target == "wasm32-wasi" {
		out = filepath.Join(dir, "prog.wat")
		args = []string{"-target", target, "-emit", "asm", "-o", out, in, stdlibRoot}
	}
	cmd := exec.Command(fernBin, args...)
	cmd.Env = append(os.Environ(), "FERN_STRICT_IR=1", "FERN_LEAKCHECK=1")
	var buildErr strings.Builder
	cmd.Stderr = &buildErr
	if err := cmd.Run(); err != nil {
		t.Fatalf("compile (%s): %v\n%s", target, err, buildErr.String())
	}
	var run *exec.Cmd
	switch target {
	case "x86-64-linux":
		if err := os.Chmod(out, 0o755); err != nil {
			t.Fatal(err)
		}
		run = exec.Command(out)
	case "arm64-linux":
		if err := os.Chmod(out, 0o755); err != nil {
			t.Fatal(err)
		}
		_, qemu := arm64Tooling(t)
		run = runArm64Bin(qemu, out)
	default:
		if _, err := exec.LookPath("wasmtime"); err != nil {
			t.Skip("wasmtime not on PATH")
		}
		run = exec.Command("wasmtime", "run", out)
	}
	var runErr strings.Builder
	run.Stderr = &runErr
	_ = run.Run()
	return run.ProcessState.ExitCode(), runErr.String()
}

func TestSelfHostPayloadTakeIR(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	fernBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	for _, tc := range payloadTakeIRCases {
		t.Run(tc.name, func(t *testing.T) {
			if want := interpExit(t, interpBin, tc.src); want != 0 {
				t.Fatalf("interpreter = %d, want 0: the case does not hold on the oracle", want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					exit, stderr := selfHostCLIRun(t, fernBin, stdlibRoot, tc.src, target)
					if exit != 0 {
						t.Fatalf("exit = %d, want 0 (interp oracle)\n%s", exit, stderr)
					}
					censusWithin(t, tc.name, stderr, tc.maxAllocs)
				})
			}
		})
	}
}
