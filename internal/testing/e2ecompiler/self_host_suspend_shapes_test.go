package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const suspendShapesProgram = `import "std/time";
import "std/async";
import "std/poll";

function wait(): i32 {
  let set: i32[] = [poll.timer(5).token, 1];
  match (async.wait_any(set, None)) {
    Woke(i) => {
      return i;
    },
    TimedOut => {
      return 0 - 1;
    },
    Cancelled => {
      return 0 - 2;
    }
  }
  return 0 - 3;
}

function ready(): bool {
  return wait() >= 0;
}

function twice(n: i32): i32 {
  return n * 2;
}

@noinline function apply(f: (i32) => i32, n: i32): i32 {
  return f(n);
}

@noinline function through(p: () => i32): i32 {
  return p() + 1;
}

// The clone of gated for its one call suspends, and no closure makes it.
@noinline function gated(g: (i32) => i32): i32 {
  return g(wait());
}

@noinline function first(fs: ((i32) => i32)[], n: i32): i32 {
  return fs[0](n);
}

function body(): i32 {
  let total: i32 = 0;
  if (ready()) {
    total = total + 1;
  }
  total = total + 10 * (1 + wait());
  total = total + twice(wait() + 50);
  total = total + apply((x: i32): i32 => x + 1, 1000);
  let base: i32 = total * 0 + 2000;
  total = total + through((): i32 => { return wait() + base; });
  total = total + gated((x: i32): i32 => x + 3);
  total = total + first([twice], 4);
  return total;
}

function drive(t: async.Task[i32]): i32 {
  let st: async.TaskStatus[i32] = async.task_start(t);
  let parks: i32 = 0;
  while (true) {
    match (st) {
      Done(v) => {
        print("parks " + parks.to_string());
        return v;
      },
      Suspended(w) => {
        parks = parks + 1;
        st = async.task_resume(t, async.wait_any(w.set, w.until));
      }
    }
  }
  return 0;
}

function main(): i32 {
  let t: async.Task[i32] = async.task_new(() => body());
  print("task " + drive(t).to_string());
  print("plain " + body().to_string());
  return 0;
}
`

func TestSelfHostSuspendShapes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(suspendShapesProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		fn        string
		rewritten bool
	}{
		{"body", true},
		{"through", true},
		{"apply", false},
		{"first", false},
	} {
		cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, cli.stdlib)
		cmd.Env = append(os.Environ(), "FERN_DEBUG_SUSPEND_DUMP="+c.fn)
		msg, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("self-host CLI: %v\n%s", err, msg)
		}
		if got := strings.Contains(string(msg), "== "+c.fn+" before"); got != c.rewritten {
			t.Errorf("%s rewritten for suspension = %v, want %v", c.fn, got, c.rewritten)
		}
	}
	bin := cli.x86Binary(t, src, "FERN_STRICT_IR=1")
	cmd := exec.Command(bin)
	if len(cli.runner) > 0 {
		cmd = exec.Command(cli.runner[0], append(append([]string{}, cli.runner[1:]...), bin)...)
	}
	out, err := cmd.CombinedOutput()
	if want := "parks 5\ntask 3124\nplain 3124\n"; err != nil || string(out) != want {
		t.Errorf("%v\n--- got ---\n%s--- want ---\n%s", err, out, want)
	}
}
