package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tuple result with an enum element goes to an area of the caller's frame,
// with the tag and the parts of the payload of the element in place of its
// box (docs/RESULT-AREA.md). The program covers a record element that each
// return builds, a record element that the callee hands on, a tuple with no
// record, an element that a join gives, and a payload with a string. A
// caller that matches the element in place makes no box of it or of its
// payload. A caller that keeps the element whole builds it again. When such
// a caller keeps a payload whole that the callee does not build, the payload
// goes whole, so the area makes no more boxes than the box of the element.
func TestSelfHostResultAreaTupleEnum(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaTupleEnumMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: wrong value, 2: boxed element, 3: a box for a payload that the callee hands on)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const resultAreaTupleEnumMain = `import "std/bench";

struct Work { buf: i32[], pos: i32 }
struct Frame { n: i32, bits: i32, xs: i32[] }
enum Fault { Short, Bad(string) }

@noinline function fresh(w: Work, k: i32): (Work, Result[Frame, Fault]) {
  if (k % 50 == 49) {
    return (Work { buf: w.buf, pos: w.pos + 1 }, Err(Short));
  }
  return (Work { buf: w.buf, pos: w.pos + 1 }, Ok(Frame { n: k, bits: k % 7, xs: w.buf }));
}

@noinline function kept(own w: Work, k: i32): (Work, Result[Frame, Fault]) {
  if (k % 40 == 39) {
    return (w, Err(Short));
  }
  let ys = w.buf;
  return (w, Ok(Frame { n: k, bits: k % 5, xs: ys }));
}

@noinline function pair(k: i32, xs: i32[]): (i32, Result[Frame, Fault]) {
  if (k % 30 == 29) {
    return (k, Err(Bad("p")));
  }
  return (k * 2, Ok(Frame { n: k, bits: k % 3, xs: xs }));
}

@noinline function joined(k: i32, xs: i32[]): (i32, Result[Frame, Fault]) {
  let r = if (k % 20 == 19) { Err(Short) } else { Ok(Frame { n: k + 1, bits: 1, xs: xs }) };
  return (k, r);
}

@noinline function given(k: i32, f: Frame): (i32, Result[Frame, Fault]) {
  if (k % 10 == 9) {
    return (k, Err(Short));
  }
  return (k, Ok(f));
}

@noinline function weigh(r: Result[Frame, Fault]): i32 {
  return match (r) {
    Ok(f) => f.n % 3 + f.bits + f.xs.len(),
    Err(Short()) => 1,
    Err(Bad(s)) => s.len(),
  };
}

function main(): i32 {
  let xs = [1, 2, 3];
  let w = Work { buf: xs, pos: 0 };
  let t = 0;
  let a0 = bench.alloc_count();
  for k in 0..1000 {
    let (nw, r) = fresh(w, k);
    w = nw;
    match (r) {
      Ok(f) => { t += f.n % 3 + f.bits + f.xs.len(); },
      Err(_) => { t += 1; },
    }
  }
  for k in 0..1000 {
    let (nw, r) = kept(w, k);
    w = nw;
    match (r) {
      Ok(f) => { t += f.bits + f.xs.len(); },
      Err(_) => { t += 2; },
    }
  }
  for k in 0..1000 {
    let (k2, r) = pair(k, xs);
    match (r) {
      Ok(f) => { t += f.n % 3 + f.bits + k2 % 2; },
      Err(Bad(s)) => { t += s.len(); },
      Err(_) => { t += 3; },
    }
  }
  for k in 0..1000 {
    let (k2, r) = joined(k, xs);
    match (r) {
      Ok(f) => { t += f.n % 3 + k2 % 3; },
      Err(_) => { t += 1; },
    }
  }
  let made = bench.alloc_count() - a0;
  let held: Result[Frame, Fault][] = [];
  for k in 0..100 {
    let (_, r) = pair(k, xs);
    held = held.append(r);
  }
  for r in held {
    t += weigh(r);
  }
  let f = Frame { n: 4, bits: 2, xs: xs };
  let a1 = bench.alloc_count();
  for k in 0..100 {
    let (k2, r) = given(k, f);
    t += weigh(r) + k2 % 2;
  }
  let boxes = bench.alloc_count() - a1;
  print(t.to_string() + " " + made.to_string() + " " + boxes.to_string());
  if (t != 16683 || w.pos != 1000) {
    return 1;
  }
  // The loop of fresh carries a Work, which can take one box (#18362).
  if (made > 1i64) {
    return 2;
  }
  if (boxes > 100i64) {
    return 3;
  }
  return 0;
}
`
