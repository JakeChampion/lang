package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record field of a result that each return builds fresh goes to the area
// as its own fields (docs/RESULT-AREA.md, step 3). The caller builds the
// nested record again only where it keeps it. The program covers a fresh
// nested record, one that the callee gives on from a parameter and that stays
// one part, a record with two nested records, and an Ok payload in the shape
// of the Absorbed of std/tls: a parameter and a fresh nested record of four
// fields. None of the measured loops takes a box.
func TestSelfHostResultAreaNested(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaNestedMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a result took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const resultAreaNestedMain = `import "std/bench";

struct Inner { k: i32, d: u8[], m: i64 }
struct Outer { n: i32, inner: Inner, s: string }
struct Wide { a: i32, p: Inner, q: Inner, z: boolean }

@noinline function fresh(i: i32, x: u8[]): Outer {
  return Outer { n: i, inner: Inner { k: i * 2, d: x, m: 7i64 }, s: "ab" };
}

@noinline function pass(i: i32, inn: Inner): Outer {
  return Outer { n: i, inner: inn, s: "p" };
}

@noinline function wide(i: i32, x: u8[]): Wide {
  if (i % 2 == 0) {
    return Wide { a: i, p: Inner { k: 1, d: x, m: 2i64 }, q: Inner { k: 3, d: x, m: 4i64 }, z: true };
  }
  return Wide { a: -i, p: Inner { k: 5, d: x, m: 6i64 }, q: Inner { k: 7, d: x, m: 8i64 }, z: false };
}

struct Conn { id: i32, buf: u8[] }
struct Out { output: u8[], data: u8[], closed: boolean, n: i32 }
struct Absorbed { conn: Conn, out: Out }
enum Fail { Closed, Bad(string) }

@noinline function opened(c: Conn, i: i32, x: u8[]): Result[Absorbed, Fail] {
  if (i % 7 == 0) {
    return Err(Closed);
  }
  return Ok(Absorbed { conn: c, out: Out { output: x, data: x, closed: i % 2 == 0, n: i } });
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8, 3 as u8];
  let held = Inner { k: 9, d: x, m: 1i64 };
  let c = Conn { id: 4, buf: x };
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    let r = fresh(i, x);
    t += (r.n + r.inner.k + r.inner.d.len() + r.s.len()) as i64 + r.inner.m;
  }
  for i in 0..1000 {
    let r = pass(i, held);
    t += (r.n + r.inner.k + r.s.len()) as i64;
  }
  for i in 0..1000 {
    let w = wide(i, x);
    t += (w.a + w.p.k + w.q.k + w.q.d.len()) as i64 + w.p.m;
    if (w.z) {
      t += 1i64;
    }
  }
  for i in 0..1000 {
    match (opened(c, i, x)) {
      Ok(a) => {
        t += (a.conn.id + a.out.output.len() + a.out.data.len() + a.out.n) as i64;
        if (a.out.closed) {
          t += 1i64;
        }
      },
      Err(e) => {
        if let Bad(m) = e {
          t += m.len() as i64;
        }
        t += 3i64;
      },
    }
  }
  let made = bench.alloc_count() - a0;
  let kept: Inner[] = [];
  for i in 0..10 {
    kept = kept.append(fresh(i, x).inner);
  }
  for k in kept {
    t += k.k as i64;
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 2472946i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
