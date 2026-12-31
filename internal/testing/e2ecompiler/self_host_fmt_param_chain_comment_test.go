package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A comment in a parameter list keeps one parameter on each line, and a
// comment before a link of a method chain keeps the link on its own line. A
// method of a trait or an impl keeps a default value and a pattern parameter.
func TestSelfHostFmtCommentInParametersAndChain(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const source = `struct P { x: i32 }

trait Shape {
  function (self: Self) area(
    // the scale
    k: i32, // in units
    // before the end
  ): i32; // after the head
  function (self: Self) sum((a, b): (i32, i32)): i32 { a + b }
}

impl Shape for P {
  function (self: P) area( // on the head
    k: i32 = 2,
  ): i32 {
    // in the body
    self.x * k
  }
}

function pick(
  own a: i32, b: i32, // both
  // before the pattern
  (c, d): (i32, i32),
): i32 { // on the brace
  a + b + c + d
}

function joined(
  a: i32,
  b: i32,
): i32 {
  a + b
}

function main(): () {
  let p = P { x: 2 };
  let n = p // the value
    .area(3) // the area
    // then the text
    .to_string()
    .len(); // the end
  let m = p.sum((1, 2))
    .to_string()
    .len();
  print(n + m + pick(1, 2, (3, 4)) + joined(1, 2) + p.sum((1, 2)));
}
`
	const want = `struct P { x: i32 }

trait Shape {
  function (self: Self) area(
    // the scale
    k: i32,  // in units
    // before the end
  ): i32;  // after the head
  function (self: Self) sum((a, b): (i32, i32)): i32 {
    a + b
  }
}

impl Shape for P {
  function (self: P) area(  // on the head
    k: i32 = 2,
  ): i32 {
    // in the body
    self.x * k
  }
}

function pick(
  own a: i32,
  b: i32,  // both
  // before the pattern
  (c, d): (i32, i32),
): i32 {  // on the brace
  a + b + c + d
}

function joined(a: i32, b: i32): i32 {
  a + b
}

function main(): () {
  let p = P { x: 2 };
  let n = p  // the value
    .area(3)  // the area
    // then the text
    .to_string().len();  // the end
  let m = p.sum((1, 2)).to_string().len();
  print(n + m + pick(1, 2, (3, 4)) + joined(1, 2) + p.sum((1, 2)));
}
`
	for _, text := range []string{source, want} {
		path := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runX86_64Bin(cli.runner, cli.bin, "-fmt", path).CombinedOutput()
		if err != nil {
			t.Fatalf("fern -fmt: %v\n%s", err, out)
		}
		if string(out) != want {
			t.Errorf("-fmt =\n%s\nwant\n%s", out, want)
		}
	}
}
