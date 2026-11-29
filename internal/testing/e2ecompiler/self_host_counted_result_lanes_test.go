package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record of three or four fields, with a counted field in any position,
// returns in the lanes of the result: the callee gives each reference with
// its count, and the caller takes it back. The record needs no box. A caller
// that keeps the record whole builds it again, and a caller that never reads
// a counted lane releases it. A tuple with a reference after its first
// element keeps its box. A field of an enum with a payload is a counted
// reference, as a record field is. A field of an enum of unit variants has
// no count, and travels as a plain word.
func TestSelfHostCountedResultLanes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(countedResultLanesMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a lane result took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const countedResultLanesMain = `import "std/bench";

struct Mixed { n: i32, body: u8[], m: i32 }
struct Named { id: i32, name: string, tag: string, k: i32 }
struct Why { n: i32, cause: Cause, m: i32 }
enum Cause { Gone, Text(u8[]) }
enum Speed { Low, High }
struct Paced { n: i32, speed: Speed, m: i32 }

@noinline function lent(i: i32, x: u8[]): Mixed {
  return Mixed { n: i, body: x, m: i * 2 };
}

@noinline function fresh(i: i32): Mixed {
  let b: u8[] = [];
  b = b.append(i as u8).append((i + 1) as u8);
  return Mixed { n: i, body: b, m: 3 };
}

@noinline function either(i: i32, x: u8[], y: u8[]): Mixed {
  if (i % 2 == 0) {
    return Mixed { n: 0, body: x, m: 1 };
  }
  return Mixed { n: 1, body: y.append(9 as u8), m: 2 };
}

@noinline function named(i: i32, s: string): Named {
  return Named { id: i, name: s, tag: s + "!", k: i + 1 };
}

@noinline function why(i: i32, x: u8[]): Why {
  if (i % 2 == 0) {
    return Why { n: i, cause: Text(x), m: 1 };
  }
  return Why { n: i, cause: Gone, m: 2 };
}

@noinline function lent_why(i: i32, c: Cause): Why {
  return Why { n: i, cause: c, m: 3 };
}

@noinline function paced(i: i32): Paced {
  return Paced { n: i, speed: if (i % 2 == 0) { Low } else { High }, m: 4 };
}

@noinline function middle(i: i32, x: u8[]): (i32, u8[], i32) {
  return (i, x, i + 5);
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8];
  let y: u8[] = [3 as u8];
  let t = 0;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    let r = lent(i, x);
    t += r.n + r.body.len() + r.m;
  }
  for i in 0..1000 {
    let r = lent(i, x);
    t += r.n;
  }
  let held = Text(x);
  for i in 0..1000 {
    let r = lent_why(i, held);
    t += r.n + r.m;
    if let Text(b) = r.cause {
      t += b.len();
    }
  }
  for i in 0..1000 {
    let r = paced(i);
    t += r.n + r.m;
    if let High = r.speed {
      t += 1;
    }
  }
  let made = bench.alloc_count() - a0;
  for i in 0..100 {
    let r = why(i, x);
    t += r.n + r.m;
    if let Text(b) = r.cause {
      t += b.len();
    }
  }
  for i in 0..100 {
    let r = fresh(i);
    t += r.body[1] as i32 + r.m;
  }
  for i in 0..100 {
    let r = either(i, x, y);
    t += r.n + r.body.len() + r.m;
  }
  for i in 0..100 {
    let r = named(i, "ab");
    t += r.id + r.name.len() + r.tag.len() + r.k;
  }
  for i in 0..1000 {
    let (a, b, c) = middle(i, x);
    t += a + b.len() + c;
  }
  let kept: Mixed[] = [];
  for i in 0..10 {
    kept = kept.append(fresh(i));
  }
  for k in kept {
    t += k.body[0] as i32;
  }
  let f = (i: i32): Mixed => lent(i, y);
  for i in 0..10 {
    let r = f(i);
    t += r.body.len() + r.n;
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 4036050) {
    return 1;
  }
  if (made != 0) {
    return 2;
  }
  return 0;
}
`
