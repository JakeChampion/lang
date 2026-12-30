package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A return of a constant does not stop the area of a result that another
// return builds, also when one caller keeps the result whole
// (docs/RESULT-AREA.md). The callers that take the result apart then make no
// box. The shape is the run of the TLS server: an early Err of a constant,
// and an Ok of the record of a call.
func TestSelfHostResultAreaConstantReturn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaConstantMain), 0o644); err != nil {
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

const resultAreaConstantMain = `import "std/bench";

enum Failure { Alert(i32), Closed }
struct Conn { id: i32, buf: u8[] }
struct Step { conn: Conn, output: u8[], data: u8[], events: i32[] }

@noinline function step(c: Conn, x: u8[], i: i32): Step {
  return Step { conn: c, output: x, data: x, events: if (i < 0) { [i] } else { [] } };
}

@noinline function run(c: Conn, x: u8[], i: i32): Result[Step, Failure] {
  if (i % 97 == 96) {
    return Err(Alert(0));
  }
  if (i < -5) {
    return Err(Alert(i));
  }
  return Ok(step(c, x, i));
}

@noinline function keep(own all: Result[Step, Failure][], c: Conn, x: u8[]): Result[Step, Failure][] {
  return all.append(run(c, x, 96)).append(run(c, x, 1));
}

function main(): i32 {
  let x: u8[] = [1 as u8, 2 as u8, 3 as u8];
  let c = Conn { id: 4, buf: x };
  let t = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    match (run(c, x, i)) {
      Ok(s) => {
        t += (s.conn.id + s.data.len() + s.output.len() + s.events.len()) as i64;
      },
      Err(Alert(n)) => {
        t += (n + 1) as i64;
      },
      Err(Closed()) => {
        return 3;
      },
    }
  }
  let made = bench.alloc_count() - a0;
  for r in keep([], c, x) {
    match (r) {
      Ok(s) => {
        t += (s.conn.id * 1000) as i64;
      },
      Err(Alert(n)) => {
        t += (n + 500) as i64;
      },
      Err(Closed()) => {
        return 3;
      },
    }
  }
  print(t.to_string() + " " + made.to_string());
  if (t != 14410i64) {
    return 1;
  }
  if (made != 0i64) {
    return 2;
  }
  return 0;
}
`
