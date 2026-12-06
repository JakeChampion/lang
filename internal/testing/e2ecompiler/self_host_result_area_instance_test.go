package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An instance of a generic function with an area result takes its argument
// as an owned box. Its contract must give that mode to the certifier and to
// each caller, with the area as the last parameter. The program has the shape
// of x509.__d in std/tls: a generic lift of a Result to a wider error enum.
func TestSelfHostResultAreaInstance(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaInstanceMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const resultAreaInstanceMain = `struct El { tag: i32, from: i32, to: i32, a: i32, b: i32 }
enum Low { Short(string), Bad(i32) }
enum High { Wrap(Low), Other(string) }

@noinline function lift[T](r: Result[T, Low]): Result[T, High] {
  match (r) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Wrap(e));
    }
  }
}

@noinline function read(i: i32): Result[El, Low] {
  if (i % 7 == 6) {
    return Err(Short("short"));
  }
  return Ok(El { tag: i, from: i + 1, to: i + 2, a: i + 3, b: i + 4 });
}

@noinline function step(i: i32): Result[i32, High] {
  let e = lift(read(i))?;
  return Ok(e.tag + e.b);
}

function main(): i32 {
  let t = 0;
  for i in 0..100 {
    match (step(i)) {
      Ok(v) => { t += v; },
      Err(x) => { t += 1; }
    }
  }
  if (t != 8816) {
    return 1;
  }
  return 0;
}
`
