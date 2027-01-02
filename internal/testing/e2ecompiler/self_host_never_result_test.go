package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const neverResultProg = `import "std/process";
import "std/string";

function fail(msg: string): never {
  eprint(msg);
  exit(3);
}

function forever(): never {
  while true {
    eprint("tick");
    exit(8);
  }
}

@noinline
function relay[T](x: T, n: i32): never {
  if n > 2 {
    fail("big");
  } else {
    match n {
      1 => {
        fail("one");
      },
      _ => {
        forever();
      }
    }
  }
}

@noinline
function pick(n: i32): i32 {
  if n > 5 {
    return 1;
  }
  let owned = "a" + n.to_string();
  eprint(owned);
  fail("bad" + owned);
}

@noinline
function inner(o: Option[i32]): i32 {
  let Some(k) = o else {
    fail("none");
  };
  k
}

@noinline
function value(n: i32): i32 {
  let v = match Some(n) {
    Some(k) => k,
    None => {
      fail("x");
    },
  };
  if v == 4 {
    relay("s", v);
  }
  v
}

function main(): i32 {
  let n = process.arguments().len();
  let f: (string) => () = fail;
  match n {
    1 => pick(9) + inner(Some(3)) + value(5),
    2 => pick(n),
    3 => inner(None),
    4 => value(n),
    5 => {
      relay(1, 0);
    },
    _ => {
      f("value");
      0
    },
  }
}
`

// A call of a function with the result `never` ends its path: with owned
// values in scope, in a let-else, in an arm of a match, and in a generic
// function. Each target gives the status of the interpreter.
func TestSelfHostNeverResult(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "never.fern")
	if err := os.WriteFile(src, []byte(neverResultProg), 0o644); err != nil {
		t.Fatal(err)
	}
	status := func(cmd *exec.Cmd) int {
		out, _ := cmd.CombinedOutput()
		if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
			t.Fatalf("%v did not exit normally: %v\n%s", cmd.Args, cmd.ProcessState, out)
		}
		return cmd.ProcessState.ExitCode()
	}
	args := []string{"a", "b", "c", "d", "e"}
	wants := []int{9, 3, 3, 3, 8, 3}
	for n, want := range wants {
		if got := status(exec.Command(h.native, append([]string{"-interp", src}, args[:n]...)...)); got != want {
			t.Errorf("the interpreter with %d arguments: exit %d, want %d", n, got, want)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "never-"+tg.target)
		h.compileWith(t, tg, src, bin)
		for n, want := range wants {
			if got := status(exec.Command(append(tg.runner, bin)[0], append(append(tg.runner, bin), args[:n]...)[1:]...)); got != want {
				t.Errorf("%s with %d arguments: exit %d, want %d", tg.target, n, got, want)
			}
		}
	}
	for _, tool := range []string{h.cli, h.native} {
		out, err := exec.Command(tool, "-fmt", src).Output()
		if err != nil || string(out) != neverResultProg {
			t.Errorf("%s -fmt: %v\n%s", tool, err, out)
		}
	}
}
