package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An enum result whose payload is a tuple with a record of scalars goes to an
// area of the caller's frame, with the record taken apart into its fields
// (docs/RESULT-AREA.md). A record that a loop carries is fresh when each
// value that enters the loop and each value of its body is a construction,
// and a zero that fills a join of the `?` operator holds no box. The program
// covers a callee with no loop, a callee whose record a loop carries, a
// payload with a string element, and a caller that gives the payload on.
// An Option of a scalar in the payload goes as its flag and its payload, so
// the callee makes no box of it in each call.
func TestSelfHostResultAreaTuplePayload(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaTuplePayloadMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: wrong original value, 2: boxed result, 3–4: forwarded result, 5–7: recursive result, 8: boxed Option, 9: wrong Option result)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const resultAreaTuplePayloadMain = `import "std/bench";

struct Pt { at: i32, bit: i32 }
enum Fault { Short, Bad }

function advance(input: [u8], p: Pt, n: i32): Result[Pt, Fault] {
  if (p.at + n > input.len()) {
    return Err(Short);
  }
  return Ok(Pt { at: p.at + n, bit: (p.bit + n) % 8 });
}

@noinline function step(input: [u8], p: Pt): Result[(Pt, i32), Fault] {
  if (p.at >= input.len()) {
    return Err(Short);
  }
  let v = input[p.at] as i32;
  if (v == 255) {
    return Err(Bad);
  }
  return Ok((Pt { at: p.at + 1, bit: (p.bit + v) % 8 }, v));
}

@noinline function walk(input: [u8], p: Pt): Result[(Pt, i32), Fault] {
  let q = advance(input, p, 1)?;
  for _ in 0..8 {
    let v = input[q.at - 1] as i32;
    if (v < 100) {
      return Ok((q, v));
    }
    q = advance(input, q, 1)?;
  }
  return Err(Bad);
}

@noinline function named(input: [u8], p: Pt, s: string): Result[(Pt, string, i32), Fault] {
  if (p.at >= input.len()) {
    return Err(Short);
  }
  let v = input[p.at] as i32;
  return Ok((Pt { at: p.at + 1, bit: v % 8 }, s + v.to_string(), v));
}

@noinline function relay(input: [u8], p: Pt): Result[(Pt, Option[i32]), Fault] {
  return match (walk(input, p)) {
    Ok((next, v)) => Ok((next, Some(v))),
    Err(Short()) => Ok((Pt { at: input.len(), bit: 0 }, None)),
    Err(Bad()) => Err(Bad),
  };
}

@noinline function total(input: [u8], p: Pt): Result[i32, Fault] {
  let t = 0;
  while (true) {
    let (next, v) = relay(input, p)?;
    p = next;
    match (v) {
      Some(x) => { t += x; },
      None => { return Ok(t); },
    }
  }
  return Ok(t);
}

@noinline function read(input: [u8], p: Pt, n: i32): Result[(Pt, i32), Fault] {
  let v = 0;
  for _ in 0..n {
    if (p.at >= input.len()) { return Err(Short); }
    v += input[p.at] as i32;
    p = Pt { at: p.at + 1, bit: (p.bit + 1) % 8 };
  }
  return Ok((p, v));
}

@noinline function wide(input: [u8], p: Pt): Result[(Pt, i32), Fault] {
  let (q, a) = read(input, p, 1)?;
  let (r, b) = read(input, q, 1)?;
  return Ok((r, a + b));
}

@noinline function even(p: Pt, n: i32): Result[(Pt, i32), Fault] {
  if (n <= 0) { return Ok((p, p.at)); }
  let (q, v) = odd(p, n - 1)?;
  return Ok((q, v + 1));
}

@noinline function odd(p: Pt, n: i32): Result[(Pt, i32), Fault] {
  if (n <= 0) { return Err(Bad); }
  let (q, v) = even(p, n - 1)?;
  return Ok((q, v + 1));
}

function main(): i32 {
  let input: u8[] = [];
  for i in 0..2000 {
    input = input.append(((i * 37) % 160) as u8);
  }
  let cur = Pt { at: 0, bit: 0 };
  let start = bench.alloc_count();
  let sum = 0;
  while (cur.at < input.len()) {
    let Ok((next, value)) = wide(input, cur) else { return 3; };
    cur = next;
    sum += value;
  }
  if (bench.alloc_count() != start || sum != 158680 || cur.bit != 0) { return 4; }
  let Ok((end, value)) = even(cur, 8) else { return 5; };
  if (end.at != 2000 || value != 2008) { return 6; }
  if let Ok(_) = even(end, 7) { return 7; }
  let t = 0i64;
  let a0 = bench.alloc_count();
  let p = Pt { at: 0, bit: 0 };
  while (p.at < input.len()) {
    let Ok((next, v)) = step(input, p) else { break; };
    p = next;
    t += (v + p.bit) as i64;
  }
  p = Pt { at: 0, bit: 0 };
  while (p.at < input.len()) {
    let Ok((next, v)) = walk(input, p) else { break; };
    p = next;
    t += (v * 3 + p.bit) as i64;
  }
  let made = bench.alloc_count() - a0;
  p = Pt { at: 0, bit: 0 };
  let n = 0;
  while (p.at < input.len() && n < 200) {
    let Ok((next, s, v)) = named(input, p, "v") else { break; };
    p = next;
    t += (s.len() + v + p.bit) as i64;
    n += 1;
  }
  p = Pt { at: 0, bit: 0 };
  let a1 = bench.alloc_count();
  while (p.at < input.len()) {
    match (relay(input, p)) {
      Ok((next, Some(v))) => {
        p = next;
        t += (v + p.at) as i64;
      },
      Ok((next, None())) => {
        p = next;
        t += 1i64;
      },
      Err(_) => {
        break;
      },
    }
  }
  let Ok(all) = total(input, Pt { at: 0, bit: 0 }) else { return 9; };
  t += all as i64;
  let options = bench.alloc_count() - a1;
  print(t.to_string() + " " + made.to_string() + " " + options.to_string());
  if (t != 1747406i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  // The loop of total carries a Pt, which can take one box (#18362).
  if (options > 1i64) {
    return 8;
  }
  return 0;
}
`
