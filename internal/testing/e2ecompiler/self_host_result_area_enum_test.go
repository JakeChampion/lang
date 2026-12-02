package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An enum result with a record payload of three or more parts goes to an area
// of the caller's frame (docs/RESULT-AREA.md, step 2). The callee writes the
// tag to word 0 and the fields of the payload after it. The caller reads the
// tag and then the payload of each variant in its own branch, so neither the
// enum nor the payload takes a box. The program covers an Option, a Result
// with references in its payload, an enum of four variants, and a callee that
// returns the value of a call, which tests the variant before it writes. An
// enum payload with a payload of its own travels as one counted word, and an
// enum of unit variants as one plain word. A
// caller that keeps the payload of `keep` whole gets it in the pair words.
func TestSelfHostResultAreaEnum(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaEnumMain), 0o644); err != nil {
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

const resultAreaEnumMain = `import "std/bench";

struct Span { lo: i32, hi: i32, line: i32, ok: boolean }
struct Tok { kind: i32, text: string, at: i32, data: u8[] }
enum Item { Dot, Box(Span), Named(string), Count(i64) }
enum Failure { Closed, Bad(string) }
enum Mode { Fast, Slow }

@noinline function span(i: i32): Option[Span] {
  if (i % 4 == 0) {
    return None;
  }
  return Some(Span { lo: i, hi: i + 2, line: i / 3, ok: i % 2 == 0 });
}

@noinline function tok(i: i32, s: string, x: u8[]): Result[Tok, string] {
  if (i % 5 == 0) {
    return Err("bad" + i.to_string());
  }
  return Ok(Tok { kind: i % 7, text: s, at: i, data: x.append(i as u8) });
}

@noinline function item(i: i32, s: string): Item {
  if (i % 4 == 0) {
    return Dot;
  }
  if (i % 4 == 1) {
    return Box(Span { lo: i, hi: i * 2, line: 3, ok: true });
  }
  if (i % 4 == 2) {
    return Named(s);
  }
  return Count(i as i64 * 1000000000i64);
}

@noinline function keep(s: Span, i: i32): Option[Span] {
  if (i % 2 == 0) {
    return None;
  }
  return Some(s);
}

@noinline function parse(i: i32, s: string): Result[Span, Failure] {
  if (i % 9 == 0) {
    return Err(Closed);
  }
  return Ok(Span { lo: i, hi: s.len(), line: 1, ok: true });
}

@noinline function moded(i: i32): Result[Span, Mode] {
  if (i % 3 == 0) {
    return Err(if (i % 2 == 0) { Fast } else { Slow });
  }
  return Ok(Span { lo: i, hi: 2, line: 1, ok: false });
}

@noinline function relay(i: i32): Option[Span] {
  let s = span(i + 1);
  if (i % 3 == 0) {
    return span(i);
  }
  return s;
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8];
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    match (span(i)) {
      Some(s) => {
        t += (s.lo + s.hi + s.line) as i64;
        if (s.ok) {
          t += 1i64;
        }
      },
      None => {
        t += 5i64;
      },
    }
  }
  for i in 0..1000 {
    match (item(i, "nm")) {
      Dot => {
        t += 1i64;
      },
      Box(b) => {
        t += (b.lo + b.hi + b.line) as i64;
      },
      Named(n) => {
        t += n.len() as i64;
      },
      Count(c) => {
        t += c / 1000000i64;
      },
    }
  }
  for i in 0..1000 {
    match (relay(i)) {
      Some(s) => {
        t += (s.lo * 2 + s.hi) as i64;
      },
      None => {
        t += 3i64;
      },
    }
  }
  for i in 0..1000 {
    match (parse(i, "abc")) {
      Ok(s) => {
        t += (s.lo + s.hi) as i64;
      },
      Err(e) => {
        if let Bad(m) = e {
          t += m.len() as i64;
        }
        t += 7i64;
      },
    }
  }
  for i in 0..1000 {
    match (moded(i)) {
      Ok(s) => {
        t += (s.lo + s.hi) as i64;
      },
      Err(m) => {
        if let Slow = m {
          t += 3i64;
        }
      },
    }
  }
  let made = bench.alloc_count() - a0;
  for i in 0..300 {
    match (tok(i, "ab", x)) {
      Ok(k) => {
        t += (k.kind + k.text.len() + k.at + k.data.len()) as i64;
      },
      Err(e) => {
        t += e.len() as i64;
      },
    }
  }
  let kept: Span[] = [];
  for i in 0..20 {
    match (keep(Span { lo: i, hi: 1, line: 2, ok: false }, i)) {
      Some(s) => {
        kept = kept.append(s);
      },
      None => {
        t += 1i64;
      },
    }
  }
  for s in kept {
    t += s.lo as i64;
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 128450628i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`

// An enum result whose payload is a tuple goes to an area as the elements of
// the tuple, and a record of scalars in the tuple that each return builds is
// its fields there. Neither `step` nor `trio` takes a box. `walk` returns the
// record of a loop, which the area keeps whole, so the test checks only its
// values.
func TestSelfHostResultAreaEnumTuple(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaEnumTupleMain), 0o644); err != nil {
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

const resultAreaEnumTupleMain = `import "std/bench";

struct Cur { at: i32, bit: i32 }
enum Fault { Short, Bad(string) }

@noinline function step(input: u8[], c: Cur, n: i32): Result[(Cur, u32), Fault] {
  if (n < 0) {
    return Err(Bad("n"));
  }
  if (c.at + 1 >= input.len()) {
    return Err(Short);
  }
  let v = input[c.at] as u32 + n as u32;
  return Ok((Cur { at: c.at + 1, bit: (c.bit + n) % 8 }, v));
}

@noinline function walk(input: u8[], c: Cur, n: i32): Result[(Cur, u32), Fault] {
  let v = 0u32;
  let used = 0;
  while (used < n) {
    v += input[c.at] as u32;
    c = Cur { at: c.at + 1, bit: c.bit };
    used += 1;
  }
  return Ok((c, v));
}

@noinline function trio(i: i32): Option[(i32, i64, boolean)] {
  if (i % 3 == 0) {
    return None;
  }
  return Some((i, i as i64 * 3i64, i % 2 == 0));
}

function main(): i32 {
  let input: u8[] = [];
  for i in 0..64 {
    input = input.append(i as u8);
  }
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    match (step(input, Cur { at: i % 70, bit: 1 }, i % 5)) {
      Ok((c, v)) => {
        t += (c.at + c.bit) as i64 + v as i64;
      },
      Err(e) => {
        if let Bad(m) = e {
          t += m.len() as i64;
        }
        t += 2i64;
      },
    }
  }
  for i in 0..1000 {
    match (trio(i)) {
      Some((a, b, c)) => {
        t += a as i64 + b;
        if (c) {
          t += 1i64;
        }
      },
      None => {
        t += 4i64;
      },
    }
  }
  let made = bench.alloc_count() - a0;
  for i in 0..300 {
    match (walk(input, Cur { at: i % 20, bit: 3 }, i % 4)) {
      Ok((c, v)) => {
        t += (c.at * 2 + c.bit) as i64 + v as i64;
      },
      Err(_) => {
        t += 9i64;
      },
    }
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 1405375i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
