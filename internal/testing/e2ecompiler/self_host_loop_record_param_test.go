package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record parameter of scalar fields that a loop gives a new value travels
// as its fields. The callee builds the record again at the entry for the
// loop's phi, and the result takes that record apart, so neither side makes
// a box: also not when the caller holds the record whole in an array. A
// record with a counted field travels whole. Its loop carries the fields, and
// the exit puts them back into the caller's box. A record that returns in an
// enum payload stays whole too: the pair words carry it as a box.
//
// A record that two nested loops carry has a cycle of two phis. The split
// makes that cycle dead, and a cycle that stays holds the arrays of the
// record, so the append after the loops copies one at each call.
const loopRecordParamLib = `pub struct Cursor { at: i32, bit: i32 }

pub struct Named { name: string, at: i32 }

@noinline pub function step(input: [u8], c: Cursor, count: i32): (Cursor, i32) {
  let used = 0;
  let acc = 0;
  while (used < count) {
    acc = acc + input[c.at] as i32 + c.bit;
    let bit = c.bit + 3;
    c = Cursor { at: c.at + bit / 8, bit: bit % 8 };
    used += 1;
  }
  return (c, acc);
}

@noinline pub function walk(n: Named, count: i32): (Named, i32) {
  let used = 0;
  let acc = 0;
  while (used < count) {
    acc = acc + n.name.len() + n.at;
    n = Named { name: n.name, at: n.at + 1 };
    used += 1;
  }
  return (n, acc);
}

pub struct Tape { out: u64[], heads: i32[], names: string[], parts: u64[], cuts: i32[] }

function put(own t: Tape, w: u64): Tape {
  return Tape { ...t, out: t.out.append(w) };
}

@noinline pub function emit(own t: Tape): Tape {
  let head = t.out.len();
  t = put(t, 0u64);
  let k = t.cuts.len() - 1;
  while (k >= 0) {
    let last = if (k + 1 < t.cuts.len()) { t.cuts[k + 1] } else { t.parts.len() };
    let i = t.cuts[k];
    while (i < last) {
      let w = t.parts[i];
      t = put(t, w);
      i = i + 1;
    }
    k = k - 1;
  }
  let n = (t.out.len() - head) as u64;
  return Tape { ...t, out: t.out.with(head, n), heads: t.heads.append(head) };
}

@noinline pub function checked(input: [u8], c: Cursor, count: i32): Result[(Cursor, i32), string] {
  if (count < 0) {
    return Err("count");
  }
  let used = 0;
  let acc = 0;
  while (used < count) {
    acc = acc + input[c.at] as i32;
    c = Cursor { at: c.at + 1, bit: c.bit };
    used += 1;
  }
  return Ok((c, acc));
}
`

const loopRecordParamMain = `import "std/bench";
import "./lib";

function main(): i32 {
  let data: u8[] = [];
  for i in 0..256 {
    data = data.append((i * 37 % 251) as u8);
  }
  let held: lib.Cursor[] = [lib.Cursor { at: 1, bit: 2 }, lib.Cursor { at: 5, bit: 7 }];
  let total = 0;
  let a0: i64 = bench.alloc_count();
  for k in 0..200 {
    let (c, v) = lib.step(data, held[k % 2], k % 5);
    total = total + v + c.at * 10 + c.bit;
  }
  let at = 0;
  let bit = 0;
  for k in 0..200 {
    let (c, v) = lib.step(data, lib.Cursor { at: at % 200, bit: bit }, 3);
    total = total + v;
    at = c.at;
    bit = c.bit;
  }
  let a1: i64 = bench.alloc_count();
  let n = lib.Named { name: "name" + total.to_string(), at: 0 };
  for k in 0..200 {
    let (m, v) = lib.walk(n, k % 3);
    total = total + v;
    n = m;
  }
  let a2: i64 = bench.alloc_count();
  let r = lib.Cursor { at: 0, bit: 1 };
  for k in 0..100 {
    let Ok((s, v)) = lib.checked(data, r, 1) else {
      return 1;
    };
    total = total + v;
    r = lib.Cursor { at: s.at % 200, bit: s.bit };
  }
  let a3: i64 = bench.alloc_count();
  let t = lib.Tape { out: [], heads: [], names: ["a"], parts: [1u64, 2u64, 3u64], cuts: [0, 1] };
  for k in 0..200 {
    t = lib.emit(t);
  }
  let a4: i64 = bench.alloc_count();
  if (t.out.len() != 800 || t.out[796] != 4u64 || t.out[797] != 2u64 || t.heads[199] != 796) {
    return 1;
  }
  if (a4 - a3 > 40) {
    print("tape allocs " + (a4 - a3).to_string());
    return 5;
  }
  print(total.to_string() + " " + n.at.to_string() + " " + r.at.to_string());
  if (total != 166219 || n.at != 199 || r.at != 100) {
    return 1;
  }
  if (a1 - a0 != 0) {
    print("cursor allocs " + (a1 - a0).to_string());
    return 2;
  }
  if (a2 - a1 > 4) {
    print("named allocs " + (a2 - a1).to_string());
    return 3;
  }
  if (a3 - a2 > 101) {
    print("checked allocs " + (a3 - a2).to_string());
    return 4;
  }
  return 0;
}
`

func TestSelfHostLoopRecordParam(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(loopRecordParamLib), 0o644); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(src, []byte(loopRecordParamMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a scalar record took a box, 3: a counted record lost its reuse, 4: an enum result made an extra box, 5: a dead cycle holds an array)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
