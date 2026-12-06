package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A loop that carries a record of strings, arrays and scalars carries one
// phi for each field, so a result area can take the record apart after the
// loop (docs/RESULT-AREA.md, step 5). keep carries the record of an Ok
// payload. drain carries it through a ? in the loop and gives it on to a
// step. keys updates its record in place on rare turns, and a loop that
// does not update it makes no box.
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
struct Step { conn: Conn, output: u8[], data: u8[], events: i32[] }
struct Ran { conn: Conn, out: Out }
struct Keys { transmit: u8[], receive: u8[] }

function out0(): Out {
  return Out { output: [], data: [], events: [], closed: false };
}

@noinline function absorb(c: Conn, x: u8[], i: i32, out: Out): Result[Absorbed, i32] {
  if (i % 97 == 96) {
    return Err(i);
  }
  return Ok(Absorbed { conn: c, out: Out { ...out, data: x } });
}

@noinline function keep(c: Conn, x: u8[], n: i32): i32 {
  let o = out0();
  for i in 0..n {
    match (absorb(c, x, i, o)) {
      Ok(a) => {
        o = a.out;
      },
      Err(_) => {},
    }
  }
  return o.data.len();
}

@noinline function message(c: Conn, x: u8[], i: i32, out: Out): Result[Ran, i32] {
  if (i % 89 == 88) {
    return Err(i);
  }
  return Ok(Ran { conn: c, out: Out { ...out, events: out.events } });
}

@noinline function drain(c: Conn, x: u8[], i: i32, out: Out): Result[Ran, i32] {
  let conn = c;
  let k = 0;
  while (k < 2) {
    let r = message(conn, x, i + k, out)?;
    conn = r.conn;
    out = r.out;
    k += 1;
  }
  return Ok(Ran { conn: conn, out: out });
}

@noinline function step(c: Conn, out: Out): Step {
  return Step { conn: c, output: out.output, data: out.data, events: out.events };
}

@noinline function serve(c: Conn, x: u8[], i: i32): Result[Step, i32] {
  let r = drain(c, x, i, out0())?;
  return Ok(step(r.conn, r.out));
}

@noinline function keys(events: i32[], x: u8[]): Keys {
  let k = Keys { transmit: [], receive: [] };
  for e in events {
    if (e == 1) {
      k = Keys { ...k, transmit: x };
    } else if (e == 2) {
      k = Keys { ...k, receive: x };
    }
  }
  return k;
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8, 3 as u8];
  let c = Conn { id: 4, buf: x };
  let quiet: i32[] = [0, 0, 0];
  let t = 0i64;
  let a0 = bench.alloc_count();
  t += keep(c, x, 1000) as i64;
  for i in 0..1000 {
    match (serve(c, x, i)) {
      Ok(s) => {
        t += (s.conn.id + s.data.len() + s.events.len()) as i64;
      },
      Err(e) => {
        t += e as i64;
      },
    }
  }
  for i in 0..1000 {
    let k = keys(quiet, x);
    t += (k.transmit.len() + k.receive.len() + i % 3) as i64;
  }
  let made = bench.alloc_count() - a0;
  let k = keys([1, 2], x);
  t += (k.transmit.len() + k.receive.len()) as i64;
  print(t.to_string() + " " + made.to_string());
  if (t != 16646i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
