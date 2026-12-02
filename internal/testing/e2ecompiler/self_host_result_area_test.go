package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record or tuple result that the words of the result cannot carry goes to
// an area of the caller's frame (docs/RESULT-AREA.md). The callee writes each
// part there, a reference with its count, and the caller reads the parts. The
// value needs no box. A callee with a caller that keeps the value whole keeps
// its box, because the area would only add code there.
func TestSelfHostResultArea(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaMain), 0o644); err != nil {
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

const resultAreaMain = `import "std/bench";

struct Five { a: i32, b: i32, c: i32, d: i32, e: i32 }
struct Inner { k: i32, d: u8[] }
struct Six { n: i32, body: u8[], name: string, inner: Inner, m: i64, ok: boolean }
struct Table { names: string[], classes: i32[], argc: i32[], host: boolean[], pops: i32[] }

@noinline function five(i: i32): Five {
  return Five { a: i, b: i + 1, c: i + 2, d: i + 3, e: i + 4 };
}

@noinline function six(i: i32, x: u8[], s: string, inn: Inner): Six {
  if (i % 3 == 0) {
    return Six { n: i, body: x, name: s, inner: inn, m: 7i64, ok: true };
  }
  return Six { n: i + 1, body: x.append(1 as u8), name: s + "!", inner: Inner { k: i, d: x }, m: 9i64, ok: false };
}

@noinline function six_kept(i: i32, x: u8[], inn: Inner): Six {
  return Six { n: i, body: x, name: "k", inner: inn, m: 1i64, ok: true };
}

@noinline function tup(i: i32, x: u8[]): (i32, u8[], i32, i32, string) {
  return (i, x, i * 2, i * 3, "t");
}

struct Step { kind: i32, a: i32, b: i32 }
struct Cursor { i: i32, st: i32, fresh: boolean }

// A flat array of records, and a record result part that the area takes with its count.
@noinline function step(items: Step[], c: Cursor): (i32, i32, Cursor) {
  let cur = c;
  while (cur.i < items.len()) {
    let it = items[cur.i];
    if (it.kind == 0) {
      return (it.a, 0, Cursor { i: cur.i + 1, st: 0, fresh: true });
    }
    let v = it.a;
    if (!cur.fresh) {
      v = cur.st + 1;
    }
    if (v >= it.b) {
      return (v, 1, Cursor { i: cur.i + 1, st: 0, fresh: true });
    }
    return (v, 2, Cursor { i: cur.i, st: v, fresh: false });
  }
  return (-1, 3, cur);
}

@noinline function pops(): i32[] {
  let out: i32[] = [];
  for i in 0..50 {
    out = out.append(i * 2);
  }
  return out;
}

@noinline function table(): Table {
  let names: string[] = [];
  let classes: i32[] = [];
  let argc: i32[] = [];
  let host: boolean[] = [];
  for id in 0..40 {
    names = names.append("k" + id.to_string());
    classes = classes.append(id % 3);
    argc = argc.append(id % 5);
    host = host.append(id % 2 == 0);
  }
  return Table { names: names, classes: classes, argc: argc, host: host, pops: pops() };
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8];
  let inn = Inner { k: 5, d: x };
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    let r = five(i);
    t += (r.a + r.e) as i64;
  }
  for i in 0..1000 {
    let (p, q, r, s, u) = tup(i, x);
    t += (p + q.len() + r + s + u.len()) as i64;
  }
  let made = bench.alloc_count() - a0;
  for i in 0..300 {
    let r = six(i, x, "ab", inn);
    t += (r.n + r.body.len() + r.name.len() + r.inner.k + r.inner.d.len()) as i64 + r.m;
    if (r.ok) {
      t += 1i64;
    }
  }
  let steps: Step[] = [];
  for i in 0..20 {
    steps = steps.append(Step { kind: i % 2, a: i, b: i + 3 });
  }
  let c = Cursor { i: 0, st: 0, fresh: true };
  while (c.i < steps.len()) {
    let (v, k, next) = step(steps, c);
    t += (v * 4 + k) as i64;
    c = next;
  }
  let kt = table();
  for i in 0..40 {
    t += (kt.names[i].len() + kt.classes[i] + kt.argc[i] + kt.pops[i]) as i64;
  }
  let kept: Six[] = [];
  for i in 0..5 {
    kept = kept.append(six_kept(i, x, inn));
  }
  for k in kept {
    t += k.n as i64 + k.name.len() as i64;
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 4087424i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
