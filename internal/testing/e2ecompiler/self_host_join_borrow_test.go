package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// probe keeps a and b after the loop, and the join xs only reads its value.
const joinBorrowProg = `@noinline function build(n: i32, m: i32): i32[] {
  let out: i32[] = [];
  for k in 0..n {
    out = out.append(k * m);
  }
  return out;
}

@noinline function probe(n: i32): i32 {
  let a = build(n, 1);
  let b = build(n, 2);
  let s = 0;
  for k in 0..n {
    let xs = if ((k & 1) == 0) { a } else { b };
    s += xs[k];
  }
  return s + a.len() + b.len();
}

function main(): i32 {
  return probe(10);
}
`

// A join of two arrays that the frame keeps borrows them
// (ssaunits.borrows_join): the arms of the loop count nothing, and probe
// changes a count only to release a and b after the loop.
func TestSelfHostJoinOfKeptArraysBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "join.fern")
	if err := os.WriteFile(src, []byte(joinBorrowProg), 0o644); err != nil {
		t.Fatal(err)
	}
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(addl|subl) \$1, -8\(`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+stur w\d+, \[x\d+, #-8\]`),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		at := strings.Index(text, "\n__fn_probe.r:\n")
		if at < 0 {
			t.Fatalf("%s: no probe in the listing", target)
		}
		body := text[at:]
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if got := len(counts[target].FindAllString(body, -1)); got != 2 {
			t.Errorf("%s: probe changes a count %d times, want 2 (the release of a and of b):\n%s", target, got, body)
		}
	}
	// The even turns read k and the odd turns read 2k: 20 + 50, plus the
	// two lengths of 10.
	const want = 90
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, joinBorrowProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "join-borrow", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// Each peer reads the bytes of a box through a join of the arms of a match,
// and then builds an address of them. The record that holds the box stays in
// use after the join.
const joinedPayloadProg = `enum Ip { V4(u8[]), V6(u8[]) }
struct Addr { ip: Ip, port: i32 }

@noinline function four(a: i32, b: i32, c: i32, d: i32): Ip {
  return V4([a as u8, b as u8, c as u8, d as u8]);
}

function (a: Ip) bytes(): u8[] {
  match (a) { V4(b) => { return b; }, V6(b) => { return b; } }
}

function (a: Ip) mapped(): bool {
  return match (a) { V4(_) => false, V6(b) => b[10] == 255 && b[11] == 255 };
}

function (a: Ip) canonical(): Ip {
  if (!a.mapped()) { return a; }
  let b = a.bytes();
  return four(b[12] as i32, b[13] as i32, b[14] as i32, b[15] as i32);
}

@noinline function name_of(n: i32): Result[Addr, i32] {
  if (n < 0) { return Err(n); }
  let b: u8[] = [];
  for i in 0..16 { b = b.append(if (i == 10 || i == 11) { 255u8 } else { (i + n) as u8 }); }
  return Ok(Addr { ip: V6(b), port: n });
}

@noinline function peer(n: i32): Result[Addr, i32] {
  match (name_of(n)) {
    Ok(a) => { return Ok(Addr { ip: a.ip.canonical(), port: a.port }); },
    Err(e) => { return Err(e); }
  }
}

@noinline function kept(all: Option[Addr][], a: Option[Addr]): Option[Addr][] {
  return all.append(a);
}

function main(): i32 {
  let all: Option[Addr][] = [];
  for n in 1..4 {
    all = kept(all, match (peer(n)) { Ok(a) => Some(a), Err(_) => None });
  }
  let sum = 0;
  for o in all {
    if let Some(a) = o {
      let b = a.ip.bytes();
      sum += a.port + b[0] as i32 + b[3] as i32;
    }
  }
  return sum;
}
`

// A join that borrows reads its value out of the box that keeps it, so no arm
// takes the value from that box (ssaunits.joined_reads).
func TestSelfHostJoinOfPayloadsKeepsThem(t *testing.T) {
	cli := buildSelfHostCLI(t)
	// The ports 1 to 3, and the bytes 12+n and 15+n of each address.
	const want = 6 + 81 + 12
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, joinedPayloadProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "joined-payload", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// hold keeps Addr in a box. peer reads the array of the address through a
// join, and then reads the port, so the box lends the array to the join.
const joinPartBorrowProg = `enum Ip { V4(u8[]), V6(u8[]) }
enum Fault { Closed, Other(i32) }
struct Addr { ip: Ip, port: i32 }
@noinline function made(n: i32): Result[Addr, Fault] {
  if (n < 0) { return Err(Other(n)); }
  let b = __alloc_u8(16).with(12, 20u8).with(15, 1u8);
  return Ok(Addr { ip: if (n == 4) { V4(b) } else { V6(b) }, port: 7 });
}
@noinline function hold(a: Addr): Addr[] { return [a]; }
@noinline function sum(a: i32, b: i32): i32 { return a + b; }
@noinline function peer(n: i32): Result[i32, Fault] {
  match (made(n)) {
    Ok(a) => {
      let b = match (a.ip) { V4(x) => x, V6(x) => x };
      return Ok(sum(b[12] as i32, b[15] as i32) + a.port);
    },
    Err(e) => { return Err(e); }
  }
}
function got(n: i32): i32 { return match (peer(n)) { Ok(v) => v, Err(e) => 0 }; }
function main(): i32 {
  match (made(6)) { Ok(a) => { if (hold(a).len() != 1) { return 2; } }, Err(e) => { return 3; } }
  return if (got(4) == 28 && got(6) == 28 && got(-1) == 0) { 0 } else { 1 };
}
`

// A part that a join borrows stays in its box (ssaunits.joined_reads). A take of
// the part released it on the edge to the join, before the reads there.
func TestSelfHostJoinOfPartsReadsBeforeTheRelease(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, joinPartBorrowProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != 0 {
			t.Fatalf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
		assertBalancedCensus(t, stderr)
	}
}

const joinOfPartsProg = `import "std/bench";

struct Dec { at: i32, sum: i32, seen: i32[] }

struct Conn { dec: Dec, inbox: u8[], block: u8[], n: i32 }

struct Run { conn: Conn, out: u8[] }

struct Outer { run: Run, id: i32 }

function bytes_of(c: Conn, inbox: bool): u8[] {
  if inbox { c.inbox } else { c.block }
}

@noinline
function next(d: Dec, block: u8[]): Dec {
  Dec { ...d, at: d.at + 1, sum: d.sum + block[d.at] as i32 }
}

// The join picks a part of r.conn, which lives on until the update.
@noinline
function summed(r: Run, inbox: bool): Run {
  let c = r.conn;
  let block = bytes_of(c, inbox);
  let d = Dec { ...c.dec, at: 0 };
  while d.at < block.len() {
    d = next(d, block);
  }
  Run { ...r, conn: Conn { ...c, dec: d, n: c.n + 1 } }
}

// The join is read after the update, which drops both parts.
@noinline
function emptied(r: Run, inbox: bool): (Run, i32) {
  let c = r.conn;
  let block = bytes_of(c, inbox);
  let after = Run { ...r, conn: Conn { ...c, inbox: [], block: [], n: c.n + 1 } };
  (after, block.len() * 1000 + block[0] as i32)
}

// Only one arm picks a part of o.run.conn.
@noinline
function mixed(o: Outer, other: u8[], k: bool): Outer {
  let c = o.run.conn;
  let block = if k { c.block } else { other };
  let d = Dec { ...c.dec, at: 0 };
  while d.at < block.len() {
    d = next(d, block);
  }
  Outer { ...o, run: Run { ...o.run, conn: Conn { ...c, dec: d } } }
}

@noinline
function fresh(): Run {
  Run { conn: Conn { dec: Dec { at: 0, sum: 0, seen: [7] }, inbox: "abc".bytes(), block: "de".bytes(), n: 0 }, out: [] }
}

function main(): i32 {
  let r = fresh();
  let before = bench.alloc_count();
  for i in 0..1000 {
    r = summed(r, i % 2 == 0);
  }
  let made = bench.alloc_count() - before;
  let held = fresh();
  let (left, first) = emptied(held, true);
  let (_, second) = emptied(fresh(), false);
  let o = Outer { run: fresh(), id: 1 };
  let other = "xyz".bytes();
  for i in 0..10 {
    o = mixed(o, other, i % 3 == 0);
  }
  if r.conn.n != 1000 || r.conn.dec.sum != 247500 || r.conn.dec.seen[0] != 7 {
    return 1;
  }
  if first != 3097 || second != 2100 || held.conn.inbox.len() != 3 || left.conn.inbox.len() != 0 {
    return 2;
  }
  if o.run.conn.dec.sum != 4 * 201 + 6 * 363 || other.len() != 3 {
    return 3;
  }
  if made > 100 { 4 } else { 0 }
}
`

// A join can pick a part of `r.conn` while `r.conn` itself lives on. The take
// of `r.conn` then makes it the value that lends (ssaunits.part_lends), and the
// update writes in its box. Exit 4 is an update that made a new box.
func TestSelfHostJoinOfPartsKeepsTheUpdateInPlace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, joinOfPartsProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != 0 {
			t.Fatalf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "join-of-parts", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
