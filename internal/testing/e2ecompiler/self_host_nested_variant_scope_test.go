package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A pattern inside a variant pattern names a variant of the enum of its
// payload slot, when a second enum that the module reaches has a variant
// with the same name. The entry module imports the second enum first, so
// the second enum is the first that the flattening pass finds.
func TestSelfHostNestedVariantTakesTheEnumOfItsSlot(t *testing.T) {
	cli := buildSelfHostCLI(t)
	files := map[string]string{
		"shapes.fern": "pub enum Shape { Dot, Text(string) }\n",
		"mid.fern": `import "./shapes";

pub function dot(): shapes.Shape {
  return shapes.Dot;
}
`,
		"content.fern": `pub enum Content { Nothing, Text { language: string, text: string }, Pair(i32, i32) }

pub function content(n: i32): Result[Content, string] {
  if (n == 0) {
    return Ok(Nothing);
  }
  if (n == 1) {
    return Ok(Text { language: "en", text: "x" });
  }
  if (n == 2) {
    return Ok(Pair(3, 4));
  }
  return Err("none");
}
`,
		"user.fern": `import "./content";
import "./mid";

pub function line(n: i32): string {
  let d = mid.dot();
  return match (content.content(n)) {
    Ok(Nothing()) => "empty",
    Ok(Text { language, text }) => language + text,
    Ok(Pair(a, b)) => (a + b).to_string(),
    Err(f) => f,
  };
}

pub function size(n: i32): i32 {
  match (Some(content.content(n))) {
    Some(Ok(Text { .. })) => {
      return 1;
    },
    Some(Ok(Nothing())) => {
      return 2;
    },
    Some(Ok(Pair(_, _))) => {
      return 3;
    },
    Some(Err(_)) => {
      return 4;
    },
    None => {
      return 5;
    }
  }
}
`,
		"main.fern": `import "./shapes";
import "./user";

function main(): i32 {
  let text = user.line(0) + " " + user.line(1) + " " + user.line(2) + " " + user.line(3);
  if (text != "empty enx 7 none") {
    return 1;
  }
  return user.size(0) * 1000 + user.size(1) * 100 + user.size(2) * 10 + user.size(3) - 2000;
}
`,
	}
	dir := t.TempDir()
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if stderr, code := cli.exitOfFile(t, filepath.Join(dir, "main.fern"), "x86-64-linux", nil); code != 134 {
		t.Fatalf("exit %d, want 134\n%s", code, stderr)
	}
}

// A program cannot declare a struct with the name of a built-in handle, but
// a variant can have that name. The handle keeps its field, and the variant
// keeps its payload.
func TestSelfHostVariantWithTheNameOfAHandle(t *testing.T) {
	const src = `import "std/io";

enum Msg { Reader(i32), Writer { n: i32 }, Dir, Socket(i32, i32) }

function fd_of(r: Reader): i32 {
  return r.fd;
}

function value(m: Msg): i32 {
  return match (m) {
    Reader(n) => n,
    Writer { n } => n * 10,
    Dir => 100,
    Socket(a, b) => a * b,
  };
}

function main(): i32 {
  let total = value(Reader(1)) + value(Writer { n: 2 }) + value(Dir) + value(Socket(5, 4));
  return total - 100 + fd_of(io.stdin()) + io.stdout().fd;
}
`
	if err := typeChecks(src); err != nil {
		t.Fatalf("the Go checker refuses the program: %v", err)
	}
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	main := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(main, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOfFile(t, main, target, nil); code != 42 {
			t.Fatalf("%s: exit %d, want 42\n%s", target, code, stderr)
		}
	}
}
