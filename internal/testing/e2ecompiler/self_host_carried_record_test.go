package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A loop carries a record of scalars through a call that is not inlined
// (#18588). The loop starts from a parameter, and the result keeps the record
// whole after the loop. The loop carries only the fields, and the record is
// built once at the return. The program also covers a loop that keeps each
// record in an array, and a loop that gives on its parameter unchanged.
func TestSelfHostCarriedRecord(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(carriedRecordMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: the loop took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const carriedRecordMain = `import "std/bench";

struct Cur { at: i32, bit: i32 }
enum Fault { Short }

@noinline function step(input: u8[], c: Cur, n: i32): Result[(Cur, u32), Fault] {
  if (c.at + 1 >= input.len()) {
    return Err(Short);
  }
  let tail = c.bit + n;
  return Ok((Cur { at: c.at + tail / 8, bit: tail % 8 }, input[c.at] as u32 >> c.bit as u32 & 7u32));
}

@noinline function walk(input: u8[], c: Cur, n: i32): Result[(Cur, u32), Fault] {
  let sum = 0u32;
  for k in 0..n {
    let (next, v) = step(input, c, 3)?;
    c = next;
    for j in 0..2 {
      if (v % 2u32 == 1u32) {
        let (again, w) = step(input, c, 1)?;
        c = again;
        sum += w;
      }
    }
    sum += v;
  }
  return Ok((c, sum));
}

@noinline function trail(input: u8[], c: Cur, n: i32): Cur[] {
  let kept: Cur[] = [];
  for k in 0..n {
    match (step(input, c, 5)) {
      Ok((next, v)) => {
        c = next;
      },
      Err(e) => {
        return kept;
      },
    }
    kept = kept.append(c);
  }
  return kept;
}

@noinline function same(c: Cur, n: i32): Cur {
  let t = 0;
  for k in 0..n {
    t += c.at;
  }
  if (t < 0) {
    return Cur { at: 0, bit: 0 };
  }
  return c;
}

function main(): i32 {
  let input: u8[] = [];
  for i in 0..20000 {
    input = input.append((i * 7919 % 251) as u8);
  }
  let a0 = bench.alloc_count();
  let r = match (walk(input, Cur { at: 0, bit: 0 }, 4000)) {
    Ok((c, sum)) => c.at as i64 * 100000i64 + c.bit as i64 * 10000i64 + sum as i64,
    Err(e) => -1i64,
  };
  let s = same(Cur { at: 3, bit: 1 }, 100);
  let made = bench.alloc_count() - a0;
  let short = match (walk(input, Cur { at: 0, bit: 0 }, 100000)) {
    Ok((c, sum)) => 0,
    Err(e) => 1,
  };
  let k = trail(input, Cur { at: 0, bit: 0 }, 300);
  let last = k[k.len() - 1];
  print(r.to_string() + " " + s.at.to_string() + " " + short.to_string() + " " + k.len().to_string() + " " + last.at.to_string() + " " + last.bit.to_string() + " " + made.to_string() + "\n");
  if (r != 196961968i64 || s.at != 3 || short != 1 || k.len() != 300 || last.at != 187 || last.bit != 4) {
    return 1;
  }
  if (made > 2i64) {
    return 2;
  }
  return 0;
}
`
