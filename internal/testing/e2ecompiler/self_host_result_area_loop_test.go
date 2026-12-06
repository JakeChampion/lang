package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The loops of std/tls carry a record through phis and give it to the next
// call, so a record parameter, the result area and each loop must keep the
// record as its parts together (docs/RESULT-AREA.md, step 5). The program
// has each shape of the TLS server: a phi of the record in the loop of drain,
// a phi of the result in the loop of run, an update of an update, a
// parameter that goes whole into a returned construction, an Ok payload that
// a caller wraps again, and a caller that keeps the step result whole.
func TestSelfHostResultAreaLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaLoopMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a loop took a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const resultAreaLoopMain = `import "std/bench";

struct Out { output: u8[], data: u8[], events: i32[], closed: boolean }
struct Conn { id: i32, buf: u8[] }
struct Absorbed { conn: Conn, out: Out }
struct Run { conn: Conn, out: Out }
struct Step { conn: Conn, output: u8[], data: u8[], events: i32[] }

function out0(): Out {
  return Out { output: [], data: [], events: [], closed: false };
}

@noinline function content(c: Conn, x: u8[], i: i32, out: Out): Result[Absorbed, i32] {
  if (i % 89 == 88) {
    return Err(i);
  }
  if (i % 3 == 0) {
    return Ok(Absorbed { conn: c, out: out });
  }
  return Ok(Absorbed { conn: c, out: Out { ...out, data: x } });
}

@noinline function opened(c: Conn, x: u8[], i: i32, out: Out): Result[Absorbed, i32] {
  if (i % 2 == 0) {
    return Ok(Absorbed { conn: c, out: Out { ...out, output: x } });
  }
  return content(c, x, i, out);
}

@noinline function message(c: Conn, k: i32, x: u8[], out: Out): Result[Run, i32] {
  if (k < 0) {
    return Err(k);
  }
  let sent = Out { ...out, output: x };
  return Ok(Run { conn: c, out: Out { ...sent, closed: k == 4 } });
}

@noinline function drain(c: Conn, n: i32, x: u8[], out: Out): Result[Run, i32] {
  let k = n % 5;
  while (k > 2) {
    let r = message(c, k, x, out)?;
    out = r.out;
    k -= 1;
  }
  return Ok(Run { conn: c, out: out });
}

@noinline function step(c: Conn, out: Out): Step {
  return Step { conn: c, output: out.output, data: out.data, events: out.events };
}

@noinline function run(c: Conn, x: u8[], i: i32, out: Out): Result[Step, i32] {
  let r = drain(c, i, x, out)?;
  let j = 0;
  while (j < 2) {
    let a = opened(r.conn, x, i + j, r.out)?;
    r = drain(a.conn, i + j, x, a.out)?;
    j += 1;
  }
  return Ok(step(r.conn, r.out));
}

@noinline function read(c: Conn, x: u8[], i: i32): Result[Step, i32] {
  match (run(c, x, i, out0())) {
    Ok(s) => {
      return Ok(s);
    },
    Err(e) => {
      return Err(e + 1);
    },
  }
}

@noinline function kept(c: Conn, x: u8[]): Result[Step, i32] {
  return Ok(step(c, Out { ...out0(), output: x }));
}

@noinline function total(r: Result[Step, i32]): i64 {
  match (r) {
    Ok(s) => {
      return (s.conn.id + s.output.len() + s.data.len() + s.events.len()) as i64;
    },
    Err(e) => {
      return e as i64;
    },
  }
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8, 3 as u8];
  let c = Conn { id: 4, buf: x };
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    match (read(c, x, i)) {
      Ok(s) => {
        t += (s.conn.id + s.data.len() + s.output.len() + s.events.len()) as i64;
      },
      Err(e) => {
        t += e as i64;
      },
    }
  }
  let made = bench.alloc_count() - a0;
  t += total(kept(c, x));
  print(t.to_string() + " " + made.to_string());
  if (t != 14257i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
