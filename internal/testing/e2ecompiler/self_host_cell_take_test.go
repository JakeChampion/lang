package e2ecompiler

import (
	"bytes"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
)

// A closure reads `key`, and the function assigns `key`, so `key` lives in a
// cell. Each update of it must change the array in place (#20561). The
// appends find no second holder, and the updates by `with` make no copy. So
// the sanitized run allocates far fewer boxes than it makes updates. The two
// updates at the end read the cell between the read and the store, so they
// keep the copy. `plain` makes the same updates on a local that no closure
// captures, and the two results must agree.
//
// In `branched` and `plain_branched` an operand of each update has a branch, so
// the read and the update are in different blocks. A branch that reads the
// array through the closure must see its elements.
//
// Note has a finalizer, so the module has one. That must not stop the take.
// An update of a captured array of notes must drop each note one time, in
// the same order as a copy.
const cellTakeProg = `import "core/mem";

struct Note { n: i32 }

impl mem.Drop for Note {
  @noinline function (self: Self) drop(): () { print("drop " + self.n.to_string()); }
}

@noinline
function notes(): i32 {
  let key: Note[] = [Note { n: 1 }, Note { n: 2 }];
  let read = (a: i32): i32 => key[a].n;
  key = key.with(0, Note { n: 3 });
  print("after with");
  return read(0) + read(1);
}

function apply(xs: i32[], g: (i32) => i32): i32 {
  let s: i32 = 0;
  for x in xs {
    s = s + g(x);
  }
  return s;
}

@noinline
function captured(n: i32): i32[] {
  let key: i32[] = [];
  let read = (a: i32): i32 => key[a];
  let i: i32 = 0;
  while (i < n) {
    key = key.append(i);
    i = i + 1;
  }
  let j: i32 = 0;
  while (j < n) {
    let s = read(0) + read(1);
    key = key.with(j, s + j);
    j = j + 1;
  }
  key = key.with(0, key[1]);
  key = key.with(1, apply([2], (a: i32): i32 => key[a]));
  return key;
}

@noinline
function plain(n: i32): i32[] {
  let key: i32[] = [];
  let i: i32 = 0;
  while (i < n) {
    key = key.append(i);
    i = i + 1;
  }
  let j: i32 = 0;
  while (j < n) {
    let s = key[0] + key[1];
    key = key.with(j, s + j);
    j = j + 1;
  }
  key = key.with(0, key[1]);
  key = key.with(1, key[2]);
  return key;
}

@noinline
function branched(n: i32): i32[] {
  let key: i32[] = [];
  let read = (a: i32): i32 => key[a];
  for i in 0..n {
    key = key.append(if i % 3 == 0 && i > 4 { i * 2 } else { i });
  }
  for i in 0..n {
    key = key.with(if i % 2 == 0 { i } else { 0 }, if i > 9 { i + 1 } else { i - 1 });
  }
  key = key.with(2, if n > 3 { read(1) + 1 } else { 0 });
  return key;
}

@noinline
function plain_branched(n: i32): i32[] {
  let key: i32[] = [];
  for i in 0..n {
    key = key.append(if i % 3 == 0 && i > 4 { i * 2 } else { i });
  }
  for i in 0..n {
    key = key.with(if i % 2 == 0 { i } else { 0 }, if i > 9 { i + 1 } else { i - 1 });
  }
  key = key.with(2, if n > 3 { key[1] + 1 } else { 0 });
  return key;
}

function differs(a: i32[], b: i32[]): bool {
  if (a.len() != b.len()) {
    print("length " + a.len().to_string());
    return true;
  }
  for i in 0..a.len() {
    if (a[i] != b[i]) {
      print("differs at " + i.to_string());
      return true;
    }
  }
  return false;
}

function main(): i32 {
  let before: i32 = __arr_push_shared_count();
  let a = captured(20000);
  let c = branched(20000);
  let shared: i32 = __arr_push_shared_count() - before;
  if (differs(a, plain(20000)) || differs(c, plain_branched(20000))) {
    return 1;
  }
  print("same, shared appends " + shared.to_string());
  print(notes().to_string());
  return 0;
}
`

func TestSelfHostCellUpdateInPlace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	leak := regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=0`)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			for _, sanitize := range []bool{false, true} {
				var flags []string
				if sanitize {
					flags = append(flags, "-sanitize")
				}
				bin := compileCPUProfile(t, cli, cellTakeProg, target, "", flags...)
				var cmd *exec.Cmd
				switch target {
				case "x86-64-linux":
					cmd = runX86_64Bin(cli.runner, bin)
				case "arm64-linux":
					_, qemu := arm64Tooling(t)
					cmd = runArm64Bin(qemu, bin)
				default:
					cmd = exec.Command("wasmtime", "run", bin)
				}
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("sanitize=%v: %v: stdout %q; stderr %s", sanitize, err, &stdout, &stderr)
				}
				if want := "same, shared appends 0\ndrop 1\nafter with\ndrop 3\ndrop 2\n5\n"; stdout.String() != want {
					t.Errorf("sanitize=%v: printed %q, want %q", sanitize, stdout.String(), want)
				}
				if !sanitize {
					continue
				}
				m := leak.FindStringSubmatch(stderr.String())
				if len(m) != 3 || m[1] != m[2] {
					t.Fatalf("unbalanced sanitized run: %s", &stderr)
				}
				// A copy for each update would be 20,000 boxes in captured alone.
				if allocs, _ := strconv.Atoi(m[1]); allocs > 5000 {
					t.Errorf("sanitized run allocated %d boxes; the updates of the cell copy the array", allocs)
				}
			}
		})
	}
}
