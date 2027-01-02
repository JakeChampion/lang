# Hand-over from a foreign thread

A framework can call a callback on a thread that it made. The reference counts of Fern are not atomic, so that thread must not touch the heap of the program. This module moves plain words from such a thread to the thread of the program.

## Model

A ring holds 64-bit words in memory that has no reference count. One thread, the producer, calls `push`. One other thread, the consumer, calls `pop`. The two threads share the ring through the atomics only.

`push` and `signal` are `@norc` functions. A `@norc` function has only scalars and touches no heap. Thus a `@norc` target of a `@callback` declaration can call them on a foreign thread. The C entry of such a target takes no lock and writes no state of the runtime.

The consumer does not poll. When `pop` finds no word, the consumer calls `park`. When `park` returns `true`, the consumer waits until the wake descriptor is readable. Then it reads one byte and calls `pop` again. `signal` writes that byte only when the consumer parked, so a busy consumer costs the producer no system call.

A word is a number or an address. A word can be the address of a foreign object. Then the callback retains the object before `push`, and the consumer releases it after use.

## Contracts

`new` rounds the capacity up to a power of two, from 2 to 1 048 576 words. The wake descriptor is the write end of a pipe, or -1 when the consumer polls.

`push` returns `false` when the ring is full. It does not wait.

Only one thread at a time is the producer, and only one is the consumer. The module does not check this.

`signal` and `send` call `write` of libSystem. Thus a program that reaches them is for `arm64-darwin`. Each other function is for each native target.

Call `free` after the last callback returned. The module does not know when that is.

```fern test name=handover-one-thread
import "std/handover";
import "std/option";

function main(): i32 {
  let ring = handover.new(3, -1);
  if (handover.pop(ring).is_some()) { return 1; }
  if (!handover.park(ring)) { return 2; }
  if (!handover.push(ring, 7i64)) { return 3; }
  if (!handover.wanted(ring)) { return 4; }
  if (handover.wanted(ring)) { return 5; }
  for i in 0..3 {
    if (!handover.push(ring, i as i64)) { return 6; }
  }
  if (handover.push(ring, 9i64)) { return 7; }
  if (handover.park(ring)) { return 8; }
  let Some(first) = handover.pop(ring) else { return 9; };
  if (first != 7i64) { return 10; }
  if (!handover.push(ring, 9i64)) { return 11; }
  let sum = 0i64;
  while (true) {
    let Some(v) = handover.pop(ring) else { break; };
    sum += v;
  }
  handover.free(ring);
  if (sum != 12i64) { return 12; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<layout>>

<<consumer>>

<<producer>>
```

### `module introduction`

```fern
<<module introduction>>=
// A ring that moves plain words from a foreign thread to the thread of the
// program.

@import("/usr/lib/libSystem.B.dylib", "write")
function c_write(fd: i32, data: usize, len: usize): i64;
```

### `layout`

The read position and the write position are in different cache lines. Thus the two threads do not write the same line.

```fern
<<layout>>=
const MASK_AT: i32 = 0;

const WAKE_FD_AT: i32 = 8;

const BYTES_AT: i32 = 16;

const PARKED_AT: i32 = 24;

const READ_AT: i32 = 64;

const WRITE_AT: i32 = 128;

const WORDS_AT: i32 = 192;

const MAX_WORDS: i32 = 1048576;

// A new ring with room for `capacity` words at least. `wake_fd` is the
// descriptor that `signal` writes one byte to, or -1.
pub function new(capacity: i32, wake_fd: i32): usize {
  let words = 2;
  while words < capacity && words < MAX_WORDS {
    words *= 2;
  }
  let bytes = WORDS_AT + 8 * words;
  unsafe {
    let ring = __alloc(bytes);
    for i in 0..WORDS_AT / 8 {
      __store_i64(ring + (8 * i) as usize, 0i64);
    }
    __store_i64(ring + MASK_AT as usize, (words - 1) as i64);
    __store_i64(ring + WAKE_FD_AT as usize, wake_fd as i64);
    __store_i64(ring + BYTES_AT as usize, bytes as i64);
    return ring;
  }
}

// Gives the memory of `ring` back.
pub function free(ring: usize): () {
  unsafe {
    __free(ring, __load_i64(ring + BYTES_AT as usize) as i32);
  }
}
```

### `consumer`

```fern
<<consumer>>=
// The oldest word of `ring`, or None when the ring is empty.
pub function pop(ring: usize): Option[i64] {
  unsafe {
    let read = __load_i64(ring + READ_AT as usize);
    if read == __atomic_load("64.acquire", ring + WRITE_AT as usize) {
      return None;
    }
    let slot = read & __load_i64(ring + MASK_AT as usize);
    let word = __load_i64(ring + WORDS_AT as usize + (8i64 * slot) as usize);
    __atomic_store("64.release", ring + READ_AT as usize, read + 1i64);
    return Some(word);
  }
}

// Tells the producer that the consumer will wait. The result is false when
// a word arrived in the meantime: then the consumer does not wait.
pub function park(ring: usize): bool {
  unsafe {
    let was = __atomic_cas("64.seqcst", ring + PARKED_AT as usize, 0i64, 1i64);
    if __load_i64(ring + READ_AT as usize) == __atomic_load("64.acquire", ring + WRITE_AT as usize) {
      return true;
    }
    let now = __atomic_cas("64.seqcst", ring + PARKED_AT as usize, 1i64, 0i64);
    return false;
  }
}
```

### `producer`

```fern
<<producer>>=
// Puts `word` in `ring`. The result is false when the ring is full.
@norc
pub function push(ring: usize, word: i64): bool {
  unsafe {
    let write = __load_i64(ring + WRITE_AT as usize);
    let mask = __load_i64(ring + MASK_AT as usize);
    if write - __atomic_load("64.acquire", ring + READ_AT as usize) > mask {
      return false;
    }
    __store_i64(ring + WORDS_AT as usize + (8i64 * (write & mask)) as usize, word);
    __atomic_store("64.release", ring + WRITE_AT as usize, write + 1i64);
    return true;
  }
}

// True one time after each `park` that returned true: the consumer waits,
// and the producer must wake it.
@norc
pub function wanted(ring: usize): bool {
  unsafe {
    return __atomic_cas("64.seqcst", ring + PARKED_AT as usize, 1i64, 0i64) == 1i64;
  }
}

// Wakes the consumer when it waits: writes one byte to the wake descriptor.
@norc
pub function signal(ring: usize): () {
  if wanted(ring) {
    unsafe {
      let fd = __load_i64(ring + WAKE_FD_AT as usize) as i32;
      let n = c_write(fd, ring + WAKE_FD_AT as usize, 1 as usize);
    }
  }
}

// `push`, then `signal` when the word is in the ring.
@norc
pub function send(ring: usize, word: i64): bool {
  if !push(ring, word) {
    return false;
  }
  signal(ring);
  true
}
```
