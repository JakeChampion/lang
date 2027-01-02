# Atomic words

Two threads, two cores, or a program and its interrupt handler can share a word of memory. A plain access of such a word is an error: the compiler can keep the value in a register, and the processor can change the order of the accesses. This module has one type for each width of a shared word. The word has no plain access, so each access names its order.

`AtomicI64`, `AtomicI32`, `AtomicU16` and `AtomicU8` each name one word. A value of such a type is the address of the word and has no heap box. It is also valid in a `@norc` function, such as an interrupt handler. A copy of the value names the same word.

`new_i64(v)` takes a word from the heap. `at_i64(p)` names a word that exists, such as a counter in shared memory. It is `unsafe`, because the address must be valid and must be a multiple of the size of the word. `free` gives back a word that `new_i64` took, and it is `unsafe` because a copy of the value can remain.

## Orders

A method without a suffix is sequentially consistent: all threads see these accesses in one order. Use it unless a measurement shows that it is too slow. A suffix gives a weaker order:

- `_acquire`: no later access occurs before this one. It sees each write that came before the release that it reads.
- `_release`: no earlier access occurs after this one.
- `_relaxed`: only this access is atomic. It gives no order to other accesses.

`add`, `and`, `or` and `swap` change the word and give the old value. `compare_exchange(old, new)` writes `new` only when the word is `old`, and it gives the value that it read. The exchange occurred when that value is `old`. Addition wraps.

`fence` is a fence with no word. `docs/BARE-METAL-PLAN.md` has the rules that a program can use, and the instructions of each target.

The reference counts of Fern are not atomic. A second thread can use the words of this module, but it must not touch a value of the heap. On WebAssembly each access is sequentially consistent, which is correct for each weaker order. Build with `-shared-memory` to let the host share the memory between threads.

```fern test name=atomic-counter
import "std/atomic";

@norc
function count(hits: atomic.AtomicI32): () {
  let before = hits.add(1);
  if before == 2 {
    hits.or_relaxed(64);
  }
}

function main(): i32 {
  let hits = atomic.new_i32(0);
  for i in 0..3 {
    count(hits);
  }
  if hits.compare_exchange(67, 5) != 67 {
    return 1;
  }
  hits.load_acquire() - 5
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<fences>>

<<64 bits>>

<<32 bits>>

<<16 bits>>

<<8 bits>>
```

### `module introduction`

```fern
<<module introduction>>=
// Words of memory that two threads, or a program and its interrupt handler,
// can share.
```

### `fences`

A fence orders the plain and the relaxed accesses around it.

```fern
<<fences>>=
// Orders each access before the fence before each access after it.
@norc
pub function fence(): () {
  __atomic_fence("seqcst");
}

// No access after the fence occurs before a load that is before the fence.
@norc
pub function fence_acquire(): () {
  __atomic_fence("acquire");
}

// No access before the fence occurs after a store that is after the fence.
@norc
pub function fence_release(): () {
  __atomic_fence("release");
}
```

### `64 bits`

```fern
<<64 bits>>=
// A word of 64 bits. The value is its address.
pub opaque struct AtomicI64 { at: usize }

// A new word that holds `value`. It stays until `free`.
pub function new_i64(value: i64): AtomicI64 {
  unsafe {
    let word = AtomicI64 { at: __alloc(8) };
    word.store_relaxed(value);
    return word;
  }
}

// The word at the address `p`. `p` is a multiple of 8.
@norc
pub unsafe function at_i64(p: usize): AtomicI64 {
  AtomicI64 { at: p }
}

// Gives back a word of `new_i64`. No thread uses the word after this.
pub unsafe function (word: AtomicI64) free(): () {
  unsafe {
    __free(word.at, 8);
  }
}

@norc
pub function (word: AtomicI64) load(): i64 {
  unsafe {
    return __atomic_load("64.seqcst", word.at);
  }
}

@norc
pub function (word: AtomicI64) load_acquire(): i64 {
  unsafe {
    return __atomic_load("64.acquire", word.at);
  }
}

@norc
pub function (word: AtomicI64) load_relaxed(): i64 {
  unsafe {
    return __atomic_load("64.relaxed", word.at);
  }
}

@norc
pub function (word: AtomicI64) store(value: i64): () {
  unsafe {
    __atomic_store("64.seqcst", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) store_release(value: i64): () {
  unsafe {
    __atomic_store("64.release", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) store_relaxed(value: i64): () {
  unsafe {
    __atomic_store("64.relaxed", word.at, value);
  }
}

// Writes `value` and gives the old value.
@norc
pub function (word: AtomicI64) swap(value: i64): i64 {
  unsafe {
    return __atomic_swap("64.seqcst", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) swap_acquire(value: i64): i64 {
  unsafe {
    return __atomic_swap("64.acquire", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) swap_release(value: i64): i64 {
  unsafe {
    return __atomic_swap("64.release", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) swap_relaxed(value: i64): i64 {
  unsafe {
    return __atomic_swap("64.relaxed", word.at, value);
  }
}

// Adds `value` and gives the old value. The sum wraps.
@norc
pub function (word: AtomicI64) add(value: i64): i64 {
  unsafe {
    return __atomic_add("64.seqcst", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) add_acquire(value: i64): i64 {
  unsafe {
    return __atomic_add("64.acquire", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) add_release(value: i64): i64 {
  unsafe {
    return __atomic_add("64.release", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) add_relaxed(value: i64): i64 {
  unsafe {
    return __atomic_add("64.relaxed", word.at, value);
  }
}

// Keeps only the bits of `value` and gives the old value.
@norc
pub function (word: AtomicI64) and(value: i64): i64 {
  unsafe {
    return __atomic_and("64.seqcst", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) and_acquire(value: i64): i64 {
  unsafe {
    return __atomic_and("64.acquire", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) and_release(value: i64): i64 {
  unsafe {
    return __atomic_and("64.release", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) and_relaxed(value: i64): i64 {
  unsafe {
    return __atomic_and("64.relaxed", word.at, value);
  }
}

// Sets the bits of `value` and gives the old value.
@norc
pub function (word: AtomicI64) or(value: i64): i64 {
  unsafe {
    return __atomic_or("64.seqcst", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) or_acquire(value: i64): i64 {
  unsafe {
    return __atomic_or("64.acquire", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) or_release(value: i64): i64 {
  unsafe {
    return __atomic_or("64.release", word.at, value);
  }
}

@norc
pub function (word: AtomicI64) or_relaxed(value: i64): i64 {
  unsafe {
    return __atomic_or("64.relaxed", word.at, value);
  }
}

// Writes `new` when the word is `old`, and gives the value that it read.
@norc
pub function (word: AtomicI64) compare_exchange(old: i64, new: i64): i64 {
  unsafe {
    return __atomic_cas("64.seqcst", word.at, old, new);
  }
}

@norc
pub function (word: AtomicI64) compare_exchange_acquire(old: i64, new: i64): i64 {
  unsafe {
    return __atomic_cas("64.acquire", word.at, old, new);
  }
}

@norc
pub function (word: AtomicI64) compare_exchange_release(old: i64, new: i64): i64 {
  unsafe {
    return __atomic_cas("64.release", word.at, old, new);
  }
}

@norc
pub function (word: AtomicI64) compare_exchange_relaxed(old: i64, new: i64): i64 {
  unsafe {
    return __atomic_cas("64.relaxed", word.at, old, new);
  }
}
```

### `32 bits`

```fern
<<32 bits>>=
// A word of 32 bits. The value is its address.
pub opaque struct AtomicI32 { at: usize }

// A new word that holds `value`. It stays until `free`.
pub function new_i32(value: i32): AtomicI32 {
  unsafe {
    let word = AtomicI32 { at: __alloc(8) };
    word.store_relaxed(value);
    return word;
  }
}

// The word at the address `p`. `p` is a multiple of 4.
@norc
pub unsafe function at_i32(p: usize): AtomicI32 {
  AtomicI32 { at: p }
}

// Gives back a word of `new_i32`. No thread uses the word after this.
pub unsafe function (word: AtomicI32) free(): () {
  unsafe {
    __free(word.at, 8);
  }
}

@norc
pub function (word: AtomicI32) load(): i32 {
  unsafe {
    return __atomic_load("32.seqcst", word.at) as i32;
  }
}

@norc
pub function (word: AtomicI32) load_acquire(): i32 {
  unsafe {
    return __atomic_load("32.acquire", word.at) as i32;
  }
}

@norc
pub function (word: AtomicI32) load_relaxed(): i32 {
  unsafe {
    return __atomic_load("32.relaxed", word.at) as i32;
  }
}

@norc
pub function (word: AtomicI32) store(value: i32): () {
  unsafe {
    __atomic_store("32.seqcst", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicI32) store_release(value: i32): () {
  unsafe {
    __atomic_store("32.release", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicI32) store_relaxed(value: i32): () {
  unsafe {
    __atomic_store("32.relaxed", word.at, value as i64);
  }
}

// Writes `value` and gives the old value.
@norc
pub function (word: AtomicI32) swap(value: i32): i32 {
  unsafe {
    return __atomic_swap("32.seqcst", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) swap_acquire(value: i32): i32 {
  unsafe {
    return __atomic_swap("32.acquire", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) swap_release(value: i32): i32 {
  unsafe {
    return __atomic_swap("32.release", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) swap_relaxed(value: i32): i32 {
  unsafe {
    return __atomic_swap("32.relaxed", word.at, value as i64) as i32;
  }
}

// Adds `value` and gives the old value. The sum wraps.
@norc
pub function (word: AtomicI32) add(value: i32): i32 {
  unsafe {
    return __atomic_add("32.seqcst", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) add_acquire(value: i32): i32 {
  unsafe {
    return __atomic_add("32.acquire", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) add_release(value: i32): i32 {
  unsafe {
    return __atomic_add("32.release", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) add_relaxed(value: i32): i32 {
  unsafe {
    return __atomic_add("32.relaxed", word.at, value as i64) as i32;
  }
}

// Keeps only the bits of `value` and gives the old value.
@norc
pub function (word: AtomicI32) and(value: i32): i32 {
  unsafe {
    return __atomic_and("32.seqcst", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) and_acquire(value: i32): i32 {
  unsafe {
    return __atomic_and("32.acquire", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) and_release(value: i32): i32 {
  unsafe {
    return __atomic_and("32.release", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) and_relaxed(value: i32): i32 {
  unsafe {
    return __atomic_and("32.relaxed", word.at, value as i64) as i32;
  }
}

// Sets the bits of `value` and gives the old value.
@norc
pub function (word: AtomicI32) or(value: i32): i32 {
  unsafe {
    return __atomic_or("32.seqcst", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) or_acquire(value: i32): i32 {
  unsafe {
    return __atomic_or("32.acquire", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) or_release(value: i32): i32 {
  unsafe {
    return __atomic_or("32.release", word.at, value as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) or_relaxed(value: i32): i32 {
  unsafe {
    return __atomic_or("32.relaxed", word.at, value as i64) as i32;
  }
}

// Writes `new` when the word is `old`, and gives the value that it read.
@norc
pub function (word: AtomicI32) compare_exchange(old: i32, new: i32): i32 {
  unsafe {
    return __atomic_cas("32.seqcst", word.at, old as i64, new as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) compare_exchange_acquire(old: i32, new: i32): i32 {
  unsafe {
    return __atomic_cas("32.acquire", word.at, old as i64, new as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) compare_exchange_release(old: i32, new: i32): i32 {
  unsafe {
    return __atomic_cas("32.release", word.at, old as i64, new as i64) as i32;
  }
}

@norc
pub function (word: AtomicI32) compare_exchange_relaxed(old: i32, new: i32): i32 {
  unsafe {
    return __atomic_cas("32.relaxed", word.at, old as i64, new as i64) as i32;
  }
}
```

### `16 bits`

```fern
<<16 bits>>=
// A word of 16 bits. The value is its address.
pub opaque struct AtomicU16 { at: usize }

// A new word that holds `value`. It stays until `free`.
pub function new_u16(value: u16): AtomicU16 {
  unsafe {
    let word = AtomicU16 { at: __alloc(8) };
    word.store_relaxed(value);
    return word;
  }
}

// The word at the address `p`. `p` is a multiple of 2.
@norc
pub unsafe function at_u16(p: usize): AtomicU16 {
  AtomicU16 { at: p }
}

// Gives back a word of `new_u16`. No thread uses the word after this.
pub unsafe function (word: AtomicU16) free(): () {
  unsafe {
    __free(word.at, 8);
  }
}

@norc
pub function (word: AtomicU16) load(): u16 {
  unsafe {
    return __atomic_load("16.seqcst", word.at) as u16;
  }
}

@norc
pub function (word: AtomicU16) load_acquire(): u16 {
  unsafe {
    return __atomic_load("16.acquire", word.at) as u16;
  }
}

@norc
pub function (word: AtomicU16) load_relaxed(): u16 {
  unsafe {
    return __atomic_load("16.relaxed", word.at) as u16;
  }
}

@norc
pub function (word: AtomicU16) store(value: u16): () {
  unsafe {
    __atomic_store("16.seqcst", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicU16) store_release(value: u16): () {
  unsafe {
    __atomic_store("16.release", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicU16) store_relaxed(value: u16): () {
  unsafe {
    __atomic_store("16.relaxed", word.at, value as i64);
  }
}

// Writes `value` and gives the old value.
@norc
pub function (word: AtomicU16) swap(value: u16): u16 {
  unsafe {
    return __atomic_swap("16.seqcst", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) swap_acquire(value: u16): u16 {
  unsafe {
    return __atomic_swap("16.acquire", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) swap_release(value: u16): u16 {
  unsafe {
    return __atomic_swap("16.release", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) swap_relaxed(value: u16): u16 {
  unsafe {
    return __atomic_swap("16.relaxed", word.at, value as i64) as u16;
  }
}

// Adds `value` and gives the old value. The sum wraps.
@norc
pub function (word: AtomicU16) add(value: u16): u16 {
  unsafe {
    return __atomic_add("16.seqcst", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) add_acquire(value: u16): u16 {
  unsafe {
    return __atomic_add("16.acquire", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) add_release(value: u16): u16 {
  unsafe {
    return __atomic_add("16.release", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) add_relaxed(value: u16): u16 {
  unsafe {
    return __atomic_add("16.relaxed", word.at, value as i64) as u16;
  }
}

// Keeps only the bits of `value` and gives the old value.
@norc
pub function (word: AtomicU16) and(value: u16): u16 {
  unsafe {
    return __atomic_and("16.seqcst", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) and_acquire(value: u16): u16 {
  unsafe {
    return __atomic_and("16.acquire", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) and_release(value: u16): u16 {
  unsafe {
    return __atomic_and("16.release", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) and_relaxed(value: u16): u16 {
  unsafe {
    return __atomic_and("16.relaxed", word.at, value as i64) as u16;
  }
}

// Sets the bits of `value` and gives the old value.
@norc
pub function (word: AtomicU16) or(value: u16): u16 {
  unsafe {
    return __atomic_or("16.seqcst", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) or_acquire(value: u16): u16 {
  unsafe {
    return __atomic_or("16.acquire", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) or_release(value: u16): u16 {
  unsafe {
    return __atomic_or("16.release", word.at, value as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) or_relaxed(value: u16): u16 {
  unsafe {
    return __atomic_or("16.relaxed", word.at, value as i64) as u16;
  }
}

// Writes `new` when the word is `old`, and gives the value that it read.
@norc
pub function (word: AtomicU16) compare_exchange(old: u16, new: u16): u16 {
  unsafe {
    return __atomic_cas("16.seqcst", word.at, old as i64, new as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) compare_exchange_acquire(old: u16, new: u16): u16 {
  unsafe {
    return __atomic_cas("16.acquire", word.at, old as i64, new as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) compare_exchange_release(old: u16, new: u16): u16 {
  unsafe {
    return __atomic_cas("16.release", word.at, old as i64, new as i64) as u16;
  }
}

@norc
pub function (word: AtomicU16) compare_exchange_relaxed(old: u16, new: u16): u16 {
  unsafe {
    return __atomic_cas("16.relaxed", word.at, old as i64, new as i64) as u16;
  }
}
```

### `8 bits`

```fern
<<8 bits>>=
// A word of 8 bits. The value is its address.
pub opaque struct AtomicU8 { at: usize }

// A new word that holds `value`. It stays until `free`.
pub function new_u8(value: u8): AtomicU8 {
  unsafe {
    let word = AtomicU8 { at: __alloc(8) };
    word.store_relaxed(value);
    return word;
  }
}

// The word at the address `p`. `p` is valid while the program uses it.
@norc
pub unsafe function at_u8(p: usize): AtomicU8 {
  AtomicU8 { at: p }
}

// Gives back a word of `new_u8`. No thread uses the word after this.
pub unsafe function (word: AtomicU8) free(): () {
  unsafe {
    __free(word.at, 8);
  }
}

@norc
pub function (word: AtomicU8) load(): u8 {
  unsafe {
    return __atomic_load("8.seqcst", word.at) as u8;
  }
}

@norc
pub function (word: AtomicU8) load_acquire(): u8 {
  unsafe {
    return __atomic_load("8.acquire", word.at) as u8;
  }
}

@norc
pub function (word: AtomicU8) load_relaxed(): u8 {
  unsafe {
    return __atomic_load("8.relaxed", word.at) as u8;
  }
}

@norc
pub function (word: AtomicU8) store(value: u8): () {
  unsafe {
    __atomic_store("8.seqcst", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicU8) store_release(value: u8): () {
  unsafe {
    __atomic_store("8.release", word.at, value as i64);
  }
}

@norc
pub function (word: AtomicU8) store_relaxed(value: u8): () {
  unsafe {
    __atomic_store("8.relaxed", word.at, value as i64);
  }
}

// Writes `value` and gives the old value.
@norc
pub function (word: AtomicU8) swap(value: u8): u8 {
  unsafe {
    return __atomic_swap("8.seqcst", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) swap_acquire(value: u8): u8 {
  unsafe {
    return __atomic_swap("8.acquire", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) swap_release(value: u8): u8 {
  unsafe {
    return __atomic_swap("8.release", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) swap_relaxed(value: u8): u8 {
  unsafe {
    return __atomic_swap("8.relaxed", word.at, value as i64) as u8;
  }
}

// Adds `value` and gives the old value. The sum wraps.
@norc
pub function (word: AtomicU8) add(value: u8): u8 {
  unsafe {
    return __atomic_add("8.seqcst", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) add_acquire(value: u8): u8 {
  unsafe {
    return __atomic_add("8.acquire", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) add_release(value: u8): u8 {
  unsafe {
    return __atomic_add("8.release", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) add_relaxed(value: u8): u8 {
  unsafe {
    return __atomic_add("8.relaxed", word.at, value as i64) as u8;
  }
}

// Keeps only the bits of `value` and gives the old value.
@norc
pub function (word: AtomicU8) and(value: u8): u8 {
  unsafe {
    return __atomic_and("8.seqcst", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) and_acquire(value: u8): u8 {
  unsafe {
    return __atomic_and("8.acquire", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) and_release(value: u8): u8 {
  unsafe {
    return __atomic_and("8.release", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) and_relaxed(value: u8): u8 {
  unsafe {
    return __atomic_and("8.relaxed", word.at, value as i64) as u8;
  }
}

// Sets the bits of `value` and gives the old value.
@norc
pub function (word: AtomicU8) or(value: u8): u8 {
  unsafe {
    return __atomic_or("8.seqcst", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) or_acquire(value: u8): u8 {
  unsafe {
    return __atomic_or("8.acquire", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) or_release(value: u8): u8 {
  unsafe {
    return __atomic_or("8.release", word.at, value as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) or_relaxed(value: u8): u8 {
  unsafe {
    return __atomic_or("8.relaxed", word.at, value as i64) as u8;
  }
}

// Writes `new` when the word is `old`, and gives the value that it read.
@norc
pub function (word: AtomicU8) compare_exchange(old: u8, new: u8): u8 {
  unsafe {
    return __atomic_cas("8.seqcst", word.at, old as i64, new as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) compare_exchange_acquire(old: u8, new: u8): u8 {
  unsafe {
    return __atomic_cas("8.acquire", word.at, old as i64, new as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) compare_exchange_release(old: u8, new: u8): u8 {
  unsafe {
    return __atomic_cas("8.release", word.at, old as i64, new as i64) as u8;
  }
}

@norc
pub function (word: AtomicU8) compare_exchange_relaxed(old: u8, new: u8): u8 {
  unsafe {
    return __atomic_cas("8.relaxed", word.at, old as i64, new as i64) as u8;
  }
}
```
