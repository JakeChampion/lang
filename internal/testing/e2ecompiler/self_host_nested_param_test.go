package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record parameter with a field that is a record of scalars travels as its
// scalars, so a call makes no box for it. The record comes from a
// construction at the call, from a call result, from a Result, and from the
// parameter of a caller that gives it on. A callee that uses the nested record
// whole keeps the parameter whole, and its value stays correct. A record whose
// nested record travels as one part keeps that layout in the callee too.
func TestSelfHostNestedParamParts(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(nestedParamMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2 to 5: boxes in that loop)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const nestedParamMain = `struct F { rate: i32, channels: i32, bits: i32 }
struct H { format: F, frames: i32, size: i32 }

@noinline function header(i: i32): H {
  return H { format: F { rate: i, channels: 2, bits: 16 }, frames: i, size: 3 };
}

@noinline function parsed(i: i32): Result[H, string] {
  if (i < 0) {
    return Err("negative");
  }
  return Ok(H { format: F { rate: i, channels: 2, bits: 16 }, frames: i, size: 3 });
}

@noinline function inner(h: H, own out: i32[]): i32[] {
  for c in 0..h.format.channels {
    out = out.with(c, out[c] + h.frames + h.format.bits);
  }
  return out;
}

@noinline function outer(h: H, own out: i32[]): i32[] {
  return inner(h, out.with(3, h.size));
}

@noinline function rate_of(f: F): i32 {
  return f.rate + f.bits;
}

@noinline function whole(h: H): i32 {
  return rate_of(h.format) + h.size;
}

struct L { neg: boolean, kind: i32, hi: u64, lo: u64, e: i32 }
struct P { v: L, erange: boolean, end: i32 }

@noinline function parse(i: i32): P {
  return P { v: L { neg: i % 2 == 0, kind: i, hi: 7, lo: 9, e: 3 }, erange: false, end: i };
}

@noinline function same(a: P, b: P): boolean {
  return a.v.neg == b.v.neg && a.v.kind == b.v.kind && a.v.hi == b.v.hi && a.v.lo == b.v.lo && a.v.e == b.v.e && a.erange == b.erange && a.end == b.end;
}

function step(i: i32, own out: i32[]): Result[i32[], string] {
  let h = parsed(i)?;
  return Ok(inner(h, out));
}

function main(): i32 {
  let out: i32[] = [0, 0, 0, 0];
  out = out.with(0, 1);
  let b = __heap_alloc_count();
  for i in 0..1000 {
    out = inner(H { format: F { rate: i, channels: 2, bits: 16 }, frames: i, size: 3 }, out);
  }
  if (__heap_alloc_count() != b) {
    return 2;
  }
  for i in 0..1000 {
    out = inner(header(i), out);
  }
  if (__heap_alloc_count() != b) {
    return 3;
  }
  for i in 0..1000 {
    match (step(i, out)) {
      Ok(o) => { out = o; },
      Err(e) => { return 1; }
    }
  }
  if (__heap_alloc_count() != b) {
    return 4;
  }
  for i in 0..1000 {
    out = outer(header(i), out);
  }
  if (__heap_alloc_count() != b) {
    return 5;
  }
  let t = 0;
  for i in 0..1000 {
    t += whole(header(i));
    if (!same(parse(i), parse(i))) {
      return 1;
    }
  }
  if (t != 518500 || out[0] != 2062001 || out[1] != 2062000 || out[3] != 3) {
    return 1;
  }
  return 0;
}
`
