package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record parameter of scalar fields that the function returns travels as
// its fields. The callee builds the record again at the entry, and the return
// takes that record apart, so neither side makes a box. The same holds for a
// parameter that goes into a variant of the result when the return carries
// the payload as parts: a payload of one field or of two fields in the pair
// words, and a payload of three fields in the area (#21389). A record with a
// counted field keeps its value and its count.
const returnedRecordParamLib = `pub struct Id { raw: usize }

pub struct Small { v: u8 }

pub struct Two { a: usize, b: usize }

pub struct Three { a: usize, b: usize, c: usize }

pub struct Named { name: string, at: i32 }

@noinline pub function back(x: Two, n: usize): Two {
  if (n == 9999999 as usize) {
    return Two { a: 0 as usize, b: 0 as usize };
  }
  return x;
}

@noinline pub function either(x: Two, y: Two, n: usize): Two {
  if (n % (2 as usize) == 0 as usize) {
    return x;
  }
  return y;
}

@noinline pub function some1(x: Id, n: usize): Option[Id] {
  if (n % (7 as usize) == 3 as usize) {
    return None;
  }
  return Some(x);
}

@noinline pub function small(x: Small, n: usize): Result[Small, Id] {
  if (n % (5 as usize) == 1 as usize) {
    return Err(Id { raw: n });
  }
  return Ok(x);
}

@noinline pub function some2(x: Two, n: usize): Option[Two] {
  if (n == 9999999 as usize) {
    return None;
  }
  return Some(x);
}

@noinline pub function some3(x: Three, n: usize): Option[Three] {
  if (n == 9999999 as usize) {
    return None;
  }
  return Some(x);
}

@noinline pub function pass[T](x: T, n: usize): Result[T, string] {
  if (n == 9999999 as usize) {
    return Err("no");
  }
  return Ok(x);
}

@noinline pub function named(x: Named, n: i32): Named {
  if (n < 0) {
    return Named { name: "none", at: 0 };
  }
  return x;
}
`

const returnedRecordParamMain = `import "std/bench";
import "./lib";

function main(): i32 {
  let total: usize = 0;
  let held: lib.Two[] = [lib.Two { a: 1 as usize, b: 2 as usize }, lib.Two { a: 5 as usize, b: 7 as usize }];
  let a0: i64 = bench.alloc_count();
  for i in 0..200 {
    let v = lib.back(lib.Two { a: i as usize, b: 1 as usize }, i as usize);
    total = total + v.a + v.b;
    let w = lib.back(held[i % 2], i as usize);
    total = total + w.a;
    let e = lib.either(held[0], lib.Two { a: i as usize, b: 3 as usize }, i as usize);
    total = total + e.a + e.b;
  }
  let a1: i64 = bench.alloc_count();
  for i in 0..200 {
    if let Some(v) = lib.some2(lib.Two { a: i as usize, b: 2 as usize }, i as usize) {
      total = total + v.a + v.b;
    }
    if let Some(v) = lib.some3(lib.Three { a: i as usize, b: 2 as usize, c: 3 as usize }, i as usize) {
      total = total + v.a + v.b + v.c;
    }
  }
  let a2: i64 = bench.alloc_count();
  for i in 0..200 {
    if let Ok(v) = lib.pass(lib.Two { a: i as usize, b: 4 as usize }, i as usize) {
      total = total + v.a + v.b;
    }
    if let Ok(v) = lib.pass(lib.Three { a: i as usize, b: 4 as usize, c: 5 as usize }, i as usize) {
      total = total + v.a + v.b + v.c;
    }
  }
  let a3: i64 = bench.alloc_count();
  for i in 0..200 {
    if let Some(v) = lib.some1(lib.Id { raw: i as usize }, i as usize) {
      total = total + v.raw;
    }
    if let Ok(v) = lib.pass(lib.Id { raw: i as usize }, i as usize) {
      total = total + v.raw;
    }
    match (lib.small(lib.Small { v: (i % 200) as u8 }, i as usize)) {
      Ok(v) => { total = total + v.v as usize; },
      Err(e) => { total = total + e.raw; }
    }
  }
  let a4: i64 = bench.alloc_count();
  let n = lib.Named { name: "name" + total.to_string(), at: 3 };
  let seen = 0;
  for i in 0..50 {
    let m = lib.named(n, i - 1);
    seen = seen + m.name.len() + m.at;
  }
  print(total.to_string() + " " + seen.to_string());
  if (total != 171671 as usize || seen != 641) {
    return 1;
  }
  if (a1 - a0 != 0) {
    print("returned allocs " + (a1 - a0).to_string());
    return 2;
  }
  if (a2 - a1 != 0) {
    print("option allocs " + (a2 - a1).to_string());
    return 3;
  }
  if (a3 - a2 != 0) {
    print("result allocs " + (a3 - a2).to_string());
    return 4;
  }
  if (a4 - a3 != 0) {
    print("one field allocs " + (a4 - a3).to_string());
    return 5;
  }
  return 0;
}
`

func TestSelfHostReturnedRecordParam(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(returnedRecordParamLib), 0o644); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(src, []byte(returnedRecordParamMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a returned record took a box, 3: an Option payload took a box, 4: a Result payload took a box, 5: a payload of one field took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
