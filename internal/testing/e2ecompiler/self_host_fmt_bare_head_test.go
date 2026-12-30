package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const bareHeadMain = `struct P { x: i32 }

function pick(a: Result[i32, string], b: bool, o: Option[P]): Result[i32, string] {
  let v = match (if (b) { a } else { Ok(1) }) {
    Ok(value) => value, Err(e) => { return Err(e); },
  };
  let w = match (if let Some(P { x }) = o { let k = x; k } else { v }) {
    1 => 2, _ => { return Ok(v); },
  };
  match (match (a) { Ok(n) => n, Err(_) => 0 }) {
    3 => { return Ok(w); }, _ => {}
  }
  let Some(q) = (unsafe { Some(v) }) else { return Ok(0); };
  if (P { x: v }.x == 1) { return Ok(1); } else if (v == 2) { return Ok(2); }
  while (P { x: w }.x > 5 || false) { w -= 1; }
  match (P { x: q }) { P { x } => { return Ok(x); } }
}

function main(): i32 {
  return pick(Ok(1), true, None).unwrap_or(0);
}
`

const bareHeadWant = `struct P { x: i32 }

function pick(a: Result[i32, string], b: bool, o: Option[P]): Result[i32, string] {
  let v = match if b { a } else { Ok(1) } {
    Ok(value) => value, Err(e) => { return Err(e); },
  };
  let w = match if let Some(P { x }) = o { let k = x; k } else { v } {
    1 => 2, _ => { return Ok(v); },
  };
  match match a { Ok(n) => n, Err(_) => 0 } {
    3 => {
      return Ok(w);
    },
    _ => {}
  }
  let Some(q) = unsafe { Some(v) } else {
    return Ok(0);
  };
  if (P { x: v }.x == 1) {
    return Ok(1);
  } else if v == 2 {
    return Ok(2);
  }
  while (P { x: w }.x > 5 || false) {
    w -= 1;
  }
  match (P { x: q }) {
    P { x } => {
      return Ok(x);
    }
  }
}

function main(): i32 {
  return pick(Ok(1), true, None).unwrap_or(0);
}
`

// The two formatters print a head with no parentheses, and keep them for a
// struct literal. The "{" of an if in the head of a match is not the "{" of
// the match.
func TestSelfHostFmtBareHead(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(bareHeadMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, bin := range map[string]string{"compiler": buildSelfHostCLI(t).bin, "oracle": buildLangBinForInterp(t)} {
		out, err := exec.Command(bin, "-fmt", src).Output()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(out) != bareHeadWant {
			t.Errorf("%s: got\n%s\nwant\n%s", name, out, bareHeadWant)
		}
	}
}
