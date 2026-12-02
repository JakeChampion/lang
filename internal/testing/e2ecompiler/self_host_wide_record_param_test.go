package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record parameter of five to eight scalar fields travels as its fields,
// so the caller makes no box. With the other parameters the call passes more
// arguments than the registers hold, and float fields take float slots. A
// record of nine scalar fields, and a record of five fields with a string,
// stay whole.
const wideRecordParamLib = `pub struct Five { depth: i32, mode: i32, shift: i32, factor: u32, order: i32 }

pub struct Eight { a: i64, b: f64, c: i32, d: u8, e: f64, f: i64, g: boolean, h: u32 }

pub struct Nine { a: i32, b: i32, c: i32, d: i32, e: i32, f: i32, g: i32, h: i32, i: i32 }

pub struct Named { name: string, a: i32, b: i32, c: i32, d: i32 }

@noinline pub function five(input: [u8], at: i32, p: Five, own taps: i32[]): i32[] {
  for i in 0..p.order {
    taps = taps.with(i, input[at + i] as i32 * p.mode + p.shift + p.factor as i32 + p.depth);
  }
  return taps;
}

@noinline pub function handed(input: [u8], p: Five, own taps: i32[]): i32[] {
  return five(input, p.depth % 8, p, taps);
}

@noinline pub function eight(x: i32, p: Eight, y: i64, z: f64): f64 {
  let flag = if (p.g) { 1.0 } else { 0.0 };
  return (p.a + p.f + y + x as i64 + p.c as i64 + p.d as i64 + p.h as i64) as f64 + p.b * p.e + z + flag;
}

@noinline pub function nine(p: Nine): i32 {
  return p.a + p.b + p.c + p.d + p.e + p.f + p.g + p.h + p.i;
}

@noinline pub function named(p: Named): i32 {
  return p.name.len() + p.a + p.b + p.c + p.d;
}
`

const wideRecordParamMain = `import "std/bench";
import "./lib";

function main(): i32 {
  let data: u8[] = [];
  for i in 0..64 {
    data = data.append((i * 37 % 251) as u8);
  }
  let taps: i32[] = [];
  for _ in 0..8 {
    taps = taps.append(0);
  }
  let held: lib.Five[] = [lib.Five { depth: 1, mode: 2, shift: 3, factor: 4u32, order: 5 }, lib.Five { depth: 6, mode: 7, shift: 8, factor: 9u32, order: 3 }];
  let total = 0;
  let sum = 0.0;
  let a0: i64 = bench.alloc_count();
  for k in 0..200 {
    let p = lib.Five { depth: k, mode: k % 3, shift: k % 5, factor: (k % 7) as u32, order: k % 9 };
    taps = lib.five(data, k % 32, p, taps);
    taps = lib.handed(data, p, taps);
    total += taps[k % 8];
    let q = lib.Eight { a: k as i64, b: 0.5, c: k, d: (k % 256) as u8, e: 2.0, f: 7i64, g: k % 2 == 0, h: 3u32 };
    sum += lib.eight(k, q, 11i64, 0.25);
  }
  let a1: i64 = bench.alloc_count();
  for k in 0..200 {
    taps = lib.five(data, k % 32, held[k % 2], taps);
    total += taps[k % 8];
  }
  let a2: i64 = bench.alloc_count();
  for k in 0..100 {
    total += lib.nine(lib.Nine { a: k, b: 1, c: 2, d: 3, e: 4, f: 5, g: 6, h: 7, i: 8 });
    total += lib.named(lib.Named { name: "n" + k.to_string(), a: k, b: 1, c: 2, d: 3 });
  }
  print(total.to_string() + " " + sum.to_string());
  if (total != 154336 || sum != 84150.0) {
    return 1;
  }
  if (a1 - a0 != 0) {
    print("built allocs " + (a1 - a0).to_string());
    return 2;
  }
  if (a2 - a1 != 0) {
    print("held allocs " + (a2 - a1).to_string());
    return 3;
  }
  return 0;
}
`

func TestSelfHostWideRecordParam(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(wideRecordParamLib), 0o644); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(src, []byte(wideRecordParamMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a built record took a box, 3: a held record took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
