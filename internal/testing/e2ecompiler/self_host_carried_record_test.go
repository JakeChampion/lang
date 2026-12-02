package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A loop that carries a record of scalars through a call that is not inlined
// makes no box (#18588). The record enters the loop from a parameter, and the
// loop gives it to a return. The split of the reads reads the fields of the
// parameter where it is made. Each return builds the record again from its
// fields, and the failure arm of `?` builds its variant again. Then the phis
// carry only the fields, and the result area takes the record apart.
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
				t.Errorf("exit %d, want 0 (1, 2, 4, 5: wrong result, 3: box in the loop to a return, 6: box in the loop to a field read, 7-10: wrong failure)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const carriedRecordMain = `import "std/bench";

struct Cur { at: i32, bit: i32 }
enum Fault { Short, Bad }

@noinline function read(input: [u8], c: Cur, n: i32): Result[(Cur, u32), Fault] {
  if (c.at + n > input.len()) {
    return Err(Fault.Short);
  }
  let v = 0u32;
  for i in 0..n {
    v = v * 3u32 + input[c.at + i] as u32;
  }
  return Ok((Cur { at: c.at + n, bit: (c.bit + n) % 8 }, v));
}

function sign(input: [u8], c: Cur, v: i32): Result[(Cur, i32), Fault] {
  if (v % 3 != 0) {
    return Ok((c, v));
  }
  let (next, s) = read(input, c, 1)?;
  if (s == 255u32) {
    return Err(Fault.Bad);
  }
  if (s % 2u32 == 1u32) {
    return Ok((next, -v));
  }
  return Ok((next, v));
}

function group(input: [u8], c: Cur): Result[(Cur, i32), Fault] {
  let (a, x) = read(input, c, 2)?;
  let sum = 0;
  for j in 0..3 {
    let (b, v) = sign(input, a, (x as i32 + j) % 7)?;
    a = b;
    sum += v;
  }
  return Ok((a, sum));
}

// The loop carries the record from the parameter c to the return.
@noinline function scan(input: [u8], c: Cur, n: i32): Result[(Cur, i32), Fault] {
  let sum = 0;
  for k in 0..n {
    let (next, v) = group(input, c)?;
    c = next;
    sum += v;
  }
  return Ok((c, sum));
}

// The loop carries the record to the caller only through its fields.
@noinline function total(input: [u8], c: Cur, n: i32): Result[i32, Fault] {
  let sum = 0;
  for k in 0..n {
    let (next, v) = group(input, c)?;
    c = next;
    sum += v;
  }
  return Ok(sum + c.at);
}

function main(): i32 {
  let input: u8[] = [];
  for i in 0..20000 {
    input = input.append((i * 7919 % 251) as u8);
  }
  let start = Cur { at: 0, bit: 0 };
  let before = bench.alloc_count();
  let Ok((end, sum)) = scan(input, start, 2000) else { return 1; };
  let made = bench.alloc_count() - before;
  if (end.at != 6520 || end.bit != 0 || sum != 10443) { return 2; }
  if (made != 0) { return 3; }
  before = bench.alloc_count();
  let Ok(t) = total(input, start, 2000) else { return 4; };
  made = bench.alloc_count() - before;
  if (t != 16963) { return 5; }
  if (made != 0) { return 6; }
  match (scan(input, start, 20000)) {
    Ok(_) => { return 7; },
    Err(Fault.Short) => {},
    Err(Fault.Bad) => { return 8; },
  }
  let bad: u8[] = [3, 0, 255, 255, 255, 255];
  match (scan(bad, start, 1)) {
    Ok(_) => { return 9; },
    Err(Fault.Short) => { return 10; },
    Err(Fault.Bad) => {},
  }
  return 0;
}
`
