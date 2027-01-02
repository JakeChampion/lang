package e2ecompiler

import "testing"

// The methods of Slow and Many park, and only a dyn call reaches them. That
// call goes through a table on the tag, with an arm for each method.
const suspendDynProgram = `import "std/time";
import "std/async";
import "std/clock";

trait Step { function (self: Self) run(k: i32): i32; }
struct Quick { n: i32 }
struct Slow { n: i32, name: string }
enum Many { M0(string), M1(i32, string), M2(i32[]), M3(string, string), M4(i32), M5(i32[], i32) }
impl Step for Quick { function (self: Self) run(k: i32): i32 { self.n + k } }
impl Step for Slow { function (self: Self) run(k: i32): i32 { self.n + k + wait() + self.name.len() } }
impl Step for Many {
  function (self: Self) run(k: i32): i32 {
    let before = k * 2;
    let w = wait();
    match self { M0(s) => s.len() + w + before, M1(a, s) => a + s.len(), M2(xs) => xs.len() + w, M3(a, b) => a.len() + b.len(), M4(x) => x, M5(xs, y) => xs.len() * y }
  }
}

function wait(): i32 {
  let soon = clock.instant().add(time.duration_millis(1));
  match async.wait_any([], Some(soon)) { Woke(_) => -1, TimedOut => 0, Cancelled => -2 }
}

@noinline
function named(s: string): string { s + "c" }

@noinline
function step(d: dyn Step, label: string, k: i32): i32 {
  let base = label.len() * 1000;
  let got = d.run(k);
  base + got + label.len()
}

function body(): i32 {
  let steps: (dyn Step)[] = [];
  let s = named("ab");
  steps = steps.append(Quick { n: 5 });
  steps = steps.append(Slow { n: 7, name: s });
  steps = steps.append(M0(s));
  steps = steps.append(M1(3, s));
  steps = steps.append(M2([1, 2, 3]));
  steps = steps.append(M3(s, s + "c"));
  steps = steps.append(M4(11));
  steps = steps.append(M5([1, 2], 6));
  let total = 0;
  for i in 0..steps.len() { total = total * 3 + step(steps[i], s, i); }
  total
}

function main(): i32 {
  let t: async.Task[i32] = async.task_new(() => body());
  let st: async.TaskStatus[i32] = async.task_start(t);
  let parks = 0;
  while true {
    match st {
      Done(v) => { print("parks " + parks.to_string() + " total " + v.to_string() + " plain " + body().to_string()); return 0; },
      Suspended(w) => { parks += 1; st = async.task_resume(t, async.wait_any(w.set, w.until)); }
    }
  }
  0
}
`

func TestSelfHostTaskParksInADynMethod(t *testing.T) {
	checkTaskProgramOnTargets(t, suspendDynProgram, "parks 7 total 9871170 plain 9871170\n")
}
