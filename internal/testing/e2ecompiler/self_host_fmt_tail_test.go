package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const fmtTailMain = `struct P { x: i32 }

trait Size {
  function (self: Self) size(): i32 { return 1; }
}

impl Size for P {
  function (self: P) size(): i32 { return self.x; }
}

function early(b: bool): i32 {
  if b {
    return 1;
  }
  // the value
  return -2;  // after
}

function pair(b: bool): (i32, i32) {
  if b { print("b"); }
  return (1, 2);
}

function list(n: i32): i32[] {
  match n { 1 => { print("one"); }, _ => {} }
  return [n];
}

function only(v: i32, f: (i32) => bool): Option[i32] { return if f(v) { Some(v) } else { None }; }

function first(v: i32): i32 {
  let Some(x) = only(v, (n: i32): bool => match n {
    1 => true,
    _ => false,
  }) else { return 0; };
  return x;
}

function rest(o: Option[i32]): i32 {
  let Some(a) = o else { return 0; };

  let Some(b) = o else { return 1; };
  let c = a + b;

  return if c > 2 { c } else { 3 };
}

function block(n: i32): i32 {
  return { let k = n; k + 1 };
}

function nested(n: i32): i32 {
  function twice(m: i32): i32 { return m * 2; }
  let g = (m: i32): i32 => { let k = m; return k + 1; };
  while true { return g(twice(n)); }
  return 0;
}

function each(f: (i32) => i32): i32 { return f(4); }

function used(): i32 {
  use n <- each();
  return n + 1;
}

function trusted(b: u8[]): i32 {
  let n = {
    print("t");
    (unsafe { string_from_bytes_unchecked(b) }).len()
  };
  return unsafe { string_from_bytes_unchecked(b) }.len() + n;
}

function whole(b: u8[]): string { return unsafe { string_from_bytes_unchecked(b) }; }

function operand(b: u8[]): i32 {
  if b.len() > 1 { print("o"); } else { print("p"); }
  return unsafe { string_from_bytes_unchecked(b) }.len();
}

const WORDS: string[] = [
  "aaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccc", "dddddddddddddddddddd",
  "eeeeeeeeeeeeeeeeeeee",
];

function quiet(): () { print("q"); return; }

function main(): i32 {
  let (a, b) = pair(false);
  return early(false) + a + b + list(2)[0] + rest(Some(2)) + block(1) + nested(3) + used() + P { x: 5 }.size() + trusted([65u8]) + whole([65u8]).len() + operand([65u8]) + first(1);
}
`

const fmtTailWant = `struct P { x: i32 }

trait Size {
  function (self: Self) size(): i32 {
    1
  }
}

impl Size for P {
  function (self: P) size(): i32 {
    self.x
  }
}

function early(b: bool): i32 {
  if b {
    return 1;
  }
  // the value
  -2  // after
}

function pair(b: bool): (i32, i32) {
  if b {
    print("b");
  }
  (1, 2)
}

function list(n: i32): i32[] {
  match n {
    1 => {
      print("one");
    },
    _ => {}
  }
  return [n];
}

function only(v: i32, f: (i32) => bool): Option[i32] {
  if f(v) { Some(v) } else { None }
}

function first(v: i32): i32 {
  let Some(x) = only(v, (n: i32): bool => match n {
    1 => true,
    _ => false,
  }) else {
    return 0;
  };
  x
}

function rest(o: Option[i32]): i32 {
  let Some(a) = o else {
    return 0;
  };

  let Some(b) = o else {
    return 1;
  };
  let c = a + b;

  if c > 2 { c } else { 3 }
}

function block(n: i32): i32 {
  { let k = n; k + 1 }
}

function nested(n: i32): i32 {
  function twice(m: i32): i32 {
    m * 2
  }
  let g = (m: i32): i32 => {
    let k = m;
    k + 1
  };
  while true {
    return g(twice(n));
  }
  0
}

function each(f: (i32) => i32): i32 {
  f(4)
}

function used(): i32 {
  use n <- each();
  return n + 1;
}

function trusted(b: u8[]): i32 {
  let n = {
    print("t");
    (unsafe { string_from_bytes_unchecked(b) }.len())
  };
  (unsafe { string_from_bytes_unchecked(b) }.len() + n)
}

function whole(b: u8[]): string {
  unsafe { string_from_bytes_unchecked(b) }
}

function operand(b: u8[]): i32 {
  if b.len() > 1 {
    print("o");
  } else {
    print("p");
  }
  return (unsafe { string_from_bytes_unchecked(b) }.len());
}

const WORDS: string[] = [
  "aaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccc", "dddddddddddddddddddd",
  "eeeeeeeeeeeeeeeeeeee",
];

function quiet(): () {
  print("q");
  return;
}

function main(): i32 {
  let (a, b) = pair(false);
  early(false) + a + b + list(2)[0] + rest(Some(2)) + block(1) + nested(3) + used() + P { x: 5 }.size() + trusted([65u8]) + whole([65u8]).len() + operand([65u8]) + first(1)
}
`

// The two formatters print the last return of a function as its tail, and the
// program keeps its result.
func TestSelfHostFmtTail(t *testing.T) {
	dir := t.TempDir()
	src, formatted := filepath.Join(dir, "main.fern"), filepath.Join(dir, "formatted.fern")
	for path, text := range map[string]string{src: fmtTailMain, formatted: fmtTailWant} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, bin := range map[string]string{"compiler": buildSelfHostCLI(t).bin, "oracle": buildLangBinForInterp(t)} {
		for _, path := range []string{src, formatted} {
			out, err := exec.Command(bin, "-fmt", path).Output()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if string(out) != fmtTailWant {
				t.Errorf("%s: got\n%s\nwant\n%s", name, out, fmtTailWant)
			}
			run := exec.Command(bin, "-run", path)
			_ = run.Run()
			if code := run.ProcessState.ExitCode(); code != 31 {
				t.Errorf("%s: %s gives %d, want 31", name, filepath.Base(path), code)
			}
		}
	}
}
