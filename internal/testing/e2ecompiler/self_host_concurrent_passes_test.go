package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The builds that leave out passes. FERN_QUICK=1 leaves out the most.
var concurrentBuilds = map[string][]string{
	"no range proofs": {noRangeProofs},
	"no optimization": {"FERN_QUICK=1", noRangeProofs, "FERN_DEBUG_SELFHOST_NO_REUSE=1", "FERN_DEBUG_SEM_INLINE=", "FERN_DEBUG_NO_ARRAY_FUSION=1", "FERN_DEBUG_NO_FLAT_ARRAYS=1", "FERN_DEBUG_NO_FRAME_BOXES=1"},
}

const concurrentSpawn = `import "std/worker";
struct Part { name: string, sums: i32[] }
@noinline function sums(xs: i32[], from: i32, n: i32): i32[] {
  let out: i32[] = [];
  let t: i32 = 0;
  for i in 0..n { t = t + xs[from + i]; out = out.append(t); }
  return out;
}
function numbers(n: i32): i32[] {
  let xs = __alloc_i32(n);
  for i in 0..n { xs = xs.with(i, i * i % 1009); }
  return xs;
}
function show(p: Part): () { print(p.name + " " + p.sums.len().to_string() + " " + p.sums[p.sums.len() - 1].to_string()); }
`

const concurrentPool = `import "std/worker";
@noinline function answer(bs: u8[]): u8[] {
  let out: u8[] = [];
  let k = bs[0] as i32;
  for i in 1..bs.len() { out = out.append(bs[i] ^ bs[k]); }
  return out;
}
function mixed(sum: i32, bs: u8[]): i32 {
  let h = sum;
  for b in bs { h = h * 31 + b as i32; }
  return h;
}
function main(): i32 {
  let p = worker.pool(3, (bs: u8[]): u8[] => answer(bs));
  let sums = __alloc_i32(24);
  for i in 0..24 {
    if (p.idle() == 0) {
      let (next, ticket, out) = worker.wait_pool(p);
      p = next;
      sums = sums.with(ticket.number, mixed(sums[ticket.number], out));
    }
    let (next, _) = worker.submit(p, [(if (i == BAD) { 9 } else { i % 4 }) as u8, i as u8, 7u8, 200u8]);
    p = next;
  }
  while (p.pending() > 0) {
    let (next, ticket, out) = worker.wait_pool(p);
    p = next;
    sums = sums.with(ticket.number, mixed(sums[ticket.number], out));
  }
  for s in sums { print(s.to_string()); }
  worker.close(p);
  return 0;
}`

const concurrentService = `import "std/worker";
struct State { seen: i32[], hits: i32 }
@noinline function handle(own s: State, input: u8[], out: worker.Outbox): State {
  let hits = s.hits + 1;
  let seen = s.seen;
  for i in 0..input.len() {
    let at = input[i] as i32;
    seen = seen.with(at, seen[at] + 1);
    out.emit([at as u8, seen[at] as u8, hits as u8]);
  }
  return State { seen: seen, hits: hits };
}
function main(): i32 {
  let s = worker.service((): own State => State { seen: __alloc_i32(16), hits: 0 }, (own s: State, input: u8[], out: worker.Outbox): own State => handle(s, input, out));
  for turn in 0..5 {
    s = s.request([turn as u8, 3u8, TOP]);
    let open = true;
    while (open) {
      let (next, event) = s.wait();
      s = next;
      match (event) {
        Part(bs) => { print(bs[0].to_string() + " " + bs[1].to_string() + " " + bs[2].to_string()); },
        End => { print("end"); open = false; },
        Nothing => { print("nothing"); },
        Gone(end) => { print("gone " + worker.end_status(end).to_string()); return 3; },
      }
    }
  }
  return worker.end_status(s.close());
}`

func withText(src string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(src) }

// Each program that aborts has a twin before it that does not. A program
// prints in an order that it controls, so its output is the same for each
// order in which the workers run.
var concurrentPrograms = []struct {
	name, src string
	aborts    bool
	// A pool and a service need a process for each worker, and wasm refuses them.
	processes bool
}{
	{"join", concurrentSpawn + `function main(): i32 {
  let xs = numbers(4000);
  let ws: worker.Worker[Part][] = [];
  for k in 0..4 { ws = ws.append(worker.spawn((): Part => Part { name: "part " + k.to_string(), sums: sums(xs, k * 1000, 1000) })); }
  for w in ws { show(w.join()); }
  return 0;
}`, false, false},
	{"join_of_a_worker_that_reads_past_the_end", concurrentSpawn + `function main(): i32 {
  let xs = numbers(3999);
  let ws: worker.Worker[Part][] = [];
  for k in 0..4 { ws = ws.append(worker.spawn((): Part => Part { name: "part " + k.to_string(), sums: sums(xs, k * 1000, 1000) })); }
  for w in ws { show(w.join()); }
  return 0;
}`, true, false},
	{"outcome", concurrentSpawn + `function main(): i32 {
  let xs = numbers(100);
  let w = worker.spawn((): Part => Part { name: "ok", sums: sums(xs, 50, 50) });
  match (w.outcome()) { Joined(p) => { show(p); }, Ended(end) => { print("ended " + worker.end_status(end).to_string()); } }
  return 0;
}`, false, false},
	{"pool", withText(concurrentPool, "BAD", "99"), false, true},
	{"pool_with_a_request_past_the_end", withText(concurrentPool, "BAD", "5"), true, true},
	{"service", withText(concurrentService, "TOP", "15u8"), false, true},
	{"service_with_a_request_past_the_end", withText(concurrentService, "TOP", "(12 + turn) as u8", "seen: __alloc_i32(16)", "seen: __alloc_i32(14)"), true, true},
}

// A program with workers does the same when the compiler leaves out passes, on
// each target: the same lines, the same exit code, and the same cause of an
// abort or none. A worker is a process on the native targets. On wasm `spawn`
// runs it in the program of its caller.
func TestSelfHostConcurrentProgramsWithoutPasses(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	wasmtime := e2eharness.Wasmtime(t)
	for _, p := range concurrentPrograms {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(p.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			engines := map[string]func(env ...string) *exec.Cmd{
				"x86-64-linux": func(env ...string) *exec.Cmd { return runX86_64Bin(cli.runner, cli.x86Binary(t, src, env...)) },
				"arm64-linux":  func(env ...string) *exec.Cmd { return runArm64Bin(qemu, cli.arm64Binary(t, src, env...)) },
				"wasm32-wasi":  func(env ...string) *exec.Cmd { return exec.Command(wasmtime, "run", cli.wasmComponent(t, src, env...)) },
			}
			if p.processes {
				delete(engines, "wasm32-wasi")
			}
			for target, engine := range engines {
				want := runProofProgram(t, engine())
				if aborted := want.cause != ""; aborted != p.aborts {
					t.Errorf("%s: exit %d, cause %q, stdout %q, want abort %v", target, want.code, want.cause, want.stdout, p.aborts)
				}
				for name, env := range concurrentBuilds {
					if got := runProofProgram(t, engine(env...)); got != want {
						t.Errorf("%s with %s: stdout %q, exit %d, cause %q\nwant stdout %q, exit %d, cause %q", target, name, got.stdout, got.code, got.cause, want.stdout, want.code, want.cause)
					}
				}
			}
		})
	}
}
