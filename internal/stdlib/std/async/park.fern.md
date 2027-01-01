# The park of a task

This module parks the task that calls it. It knows no reactor, no descriptor and no clock, so `std/clock` can park a task and stay a module that only reads the clock.

## Model

A task runs on a scheduler. `in_task` tells whether the caller is in a task. `park` stops the task until its scheduler resumes it, and the answer is the `Wake` that the scheduler gives. The runtime holds the record of the current task.

## Contracts

The scheduler decides what the pairs of a wait set mean, and its clock decides when a deadline is reached. `std/async` gives the meaning that the schedulers of the standard library use.

Outside a task nothing parks, and the answer is `Cancelled`. A cancelled task does not park either, so a caller can use `task_cancelled` to stop its work.

`std/async` exports `Wake`, `in_task`, `task_cancelled` and `park_until` again under the same names.

## Executable example

```fern test name=std-async-park-example
import "std/async/park";
import "std/time";

function main(): i32 {
  if (park.in_task()) { return 1; }
  match (park.park_until(time.Instant { sec: 1, nsec: 0 })) {
    Cancelled => { return 0; },
    _ => { return 2; }
  }
}
```

## Module assembly

The root chunk has the complete implementation.

```fern
<<*>>=
// This module parks the task that calls it.
import "std/time";

// `Woke` holds the index of the pair that became ready.
pub enum Wake { Woke(i32), TimedOut, Cancelled }

pub function in_task(): bool {
  unsafe {
    return __task_cur() != 0;
  }
}

pub function task_cancelled(): bool {
  unsafe {
    return __task_cancelled() != 0;
  }
}

// Parks the calling task until the clock of its scheduler reaches `until`.
// Outside a task nothing parks, and the answer is Cancelled.
pub function park_until(until: time.Instant): Wake {
  let none: i32[] = [];
  park(none, Some(until))
}

// Parks the calling task until a pair of `set` is ready, or until the clock of
// its scheduler reaches `until`. The set has no holes.
pub function park(set: i32[], until: Option[time.Instant]): Wake {
  unsafe {
    if __task_cur() == 0 {
      return Wake.Cancelled;
    }
    let stored = set;
    let marked: i32 = 0 - 1;
    if let Some(at) = until {
      stored = set.append(__sec_word(at.sec)).append(at.nsec);
      marked = 1;
    }
    let word = __task_park(stored, marked);
    if word >= 0 {
      return Woke(word);
    }
    if word == 0 - 2 {
      return Wake.Cancelled;
    }
    return TimedOut;
  }
}

// The seconds of a deadline as one word of a wait set. An instant past the
// range of the word is the last instant of the range, which no clock reaches.
function __sec_word(sec: i64): i32 {
  if sec > 2147483647 {
    return 2147483647;
  }
  sec as i32
}
```
