package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A caller that gives a result on as the Ok payload of its own area result
// lets the callee write the parts, so neither call takes a box
// (docs/RESULT-AREA.md, step 5). The chain is the shape of std/tls: an update
// of a record parameter, a ? on the result, and a step that builds the
// record of the Ok payload. One payload has as many fields as the record
// parameter, and one has a field more.
func TestSelfHostResultAreaGivenOn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaGivenOnMain), 0o644); err != nil {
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

const resultAreaGivenOnMain = `import "std/bench";

struct Out { output: u8[], data: u8[], events: i32[], closed: boolean }
struct Conn { id: i32, buf: u8[] }
struct Absorbed { conn: Conn, out: Out }
struct Step { conn: Conn, output: u8[], data: u8[], events: i32[] }
struct Wide { conn: Conn, output: u8[], data: u8[], events: i32[], n: i32 }

function out0(): Out {
  return Out { output: [], data: [], events: [], closed: false };
}

@noinline function opened(c: Conn, x: u8[], i: i32, out: Out): Result[Absorbed, i32] {
  if (i % 97 == 96) {
    return Err(i);
  }
  return Ok(Absorbed { conn: c, out: Out { ...out, data: x } });
}

@noinline function absorb(c: Conn, x: u8[], i: i32, out: Out): Result[Absorbed, i32] {
  if (c.id < 0) {
    return Ok(Absorbed { conn: c, out: out });
  }
  return opened(c, x, i, out);
}

@noinline function step(c: Conn, out: Out): Step {
  return Step { conn: c, output: out.output, data: out.data, events: out.events };
}

@noinline function wide(c: Conn, out: Out): Wide {
  return Wide { conn: c, output: out.output, data: out.data, events: out.events, n: 1 };
}

@noinline function run(c: Conn, x: u8[], i: i32, out: Out): Result[Step, i32] {
  let a = absorb(c, x, i, out)?;
  return Ok(step(a.conn, a.out));
}

@noinline function run_wide(c: Conn, x: u8[], i: i32, out: Out): Result[Wide, i32] {
  let a = absorb(c, x, i, out)?;
  return Ok(wide(a.conn, a.out));
}

@noinline function read(c: Conn, x: u8[], i: i32): Result[Step, i32] {
  return run(c, x, i, out0());
}

@noinline function read_wide(c: Conn, x: u8[], i: i32): Result[Wide, i32] {
  return run_wide(c, x, i, out0());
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
  for i in 0..1000 {
    match (read_wide(c, x, i)) {
      Ok(s) => {
        t += (s.conn.id + s.data.len() + s.output.len() + s.events.len() + s.n) as i64;
      },
      Err(e) => {
        t += e as i64;
      },
    }
  }
  let made = bench.alloc_count() - a0;
  print(t.to_string() + " " + made.to_string());
  if (t != 25500i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
