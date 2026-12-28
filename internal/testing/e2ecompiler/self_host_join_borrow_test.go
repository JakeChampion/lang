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

// A part that a join borrows stays in its box (ssaunits.join_parts). A take of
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
