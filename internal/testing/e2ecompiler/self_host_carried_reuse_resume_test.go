package e2ecompiler

import "testing"

// A token that a loop carries past a second suspend point is released on the
// back edge. The resume point at the top of the loop writes the resume state,
// so that release cannot reach the reuse call after the loop. The carried
// reuse check must not refuse the function (FERN_IR_VERIFY), and the tokens
// of three turns of the loop must give the same result on each target.
func TestSelfHostCarriedReuseAcrossResumePoints(t *testing.T) {
	checkTaskProgramOnTargets(t, carriedReuseResumeProgram, "1 6 1 after 6 parks\n")
}

const carriedReuseResumeProgram = `import "std/array";
import "std/async";

struct Cur { data: u8[], at: i32 }

@noinline
function word(c: Cur): (Cur, i64) {
  return (Cur { ...c, at: c.at + 1 }, c.data[c.at] as i64);
}

// Parks when it runs in a task, so each caller can suspend.
@noinline
function split(held: u8[], count: i32): (u8[], u8[]) {
  let wake = async.wait_any([], None);
  return (held.take(count), held.drop(count));
}

@noinline
function parts(input: u8[]): (u8[], Cur) {
  let body: u8[] = [];
  let held = input;
  while (true) {
    let (mark, after) = split(held, 1);
    let (_, size) = word(Cur { data: mark, at: 0 });
    let (part, rest) = split(after, (size & 127i64) as i32);
    body = body.concat(part);
    held = rest;
    if (size > 127i64) {
      break;
    }
  }
  let (next, first) = word(Cur { data: body, at: 0 });
  return (held, next);
}

function main(): void {
  let input: u8[] = [2u8, 7u8, 8u8, 1u8, 9u8, 131u8, 4u8, 5u8, 6u8, 3u8];
  let t = async.task_new((): string => {
    let (held, cur) = parts(input);
    return held.len().to_string() + " " + cur.data.len().to_string() + " " + cur.at.to_string();
  });
  let status = async.task_start(t);
  let parked = 0;
  while (true) {
    match (status) {
      Done(text) => {
        print(text + " after " + parked.to_string() + " parks");
        break;
      },
      Suspended(_) => {
        parked += 1;
        status = async.task_resume(t, async.Wake.Woke(0));
      }
    }
  }
}
`
