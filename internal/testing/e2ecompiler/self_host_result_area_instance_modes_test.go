package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An instance of a generic function that returns through a result area has
// one parameter more than its declaration. Its contract must still carry the
// modes that the inference gave it. Here lift owns its parameter, because its
// Err arm moves a child of the parameter into a new variant. A borrowed mode in
// the contract makes the certifier refuse the caller (exit 5). The caller
// gives the result of read to lift and does not release it.
func TestSelfHostResultAreaInstanceModes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(resultAreaInstanceModesMain), 0o644); err != nil {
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

const resultAreaInstanceModesMain = `struct Element { tag: i32, from: i32, to: i32 }
enum DerError { Short(string), Bad(i32) }
enum Error { Der(DerError), Other(string) }

@noinline function read(b: u8[], at: i32): Result[Element, DerError] {
  if (at >= b.len()) {
    return Err(Short("end " + at.to_string()));
  }
  if (b[at] == 0 as u8) {
    return Err(Bad(at));
  }
  return Ok(Element { tag: b[at] as i32, from: at, to: at + 1 });
}

@noinline function lift[T](r: Result[T, DerError]): Result[T, Error] {
  match (r) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Der(e));
    }
  }
}

@noinline function pair(b: u8[], at: i32): Result[i32, Error] {
  let e = lift(read(b, at))?;
  let n = lift(read(b, e.to))?;
  return Ok(e.tag + n.tag + n.to);
}

function main(): i32 {
  let b: u8[] = [3 as u8, 5 as u8, 0 as u8, 7 as u8];
  let t = 0;
  for i in 0..6 {
    match (pair(b, i)) {
      Ok(v) => {
        t += v;
      },
      Err(Der(Short(s))) => {
        t += s.len() * 100;
      },
      Err(Der(Bad(at))) => {
        t += at * 1000;
      },
      Err(Other(s)) => {
        t += s.len();
      },
    }
  }
  print(t.to_string());
  if (t != 5510) {
    return 1;
  }
  return 0;
}
`
