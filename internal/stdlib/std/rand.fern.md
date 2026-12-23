# Random choices and seeded sequences

This module provides random integers, random array operations, and a seeded PCG32 generator.

## Model

`next_i32` and `bytes` read the operating system's entropy source; a program reaches that source only through them, since the `random_i32` and `random_bytes` builtins are reserved for the standard library (E097). Array helpers select, sample, or shuffle values. Seeded variants use a PCG32 state so callers can reproduce a sequence.

## Contracts

A seeded operation must retain its returned state for the next draw. A choice from an empty array has no value.

## Executable example

```fern test name=std-rand-example
import "std/rand";

function main(): i32 {
  let seed = rand.rng_seed(42);
  let (a, x) = rand.rng_next(seed);
  let (b, y) = rand.rng_next(seed);
  if (a != b || x != y) { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<1 pub function next_i32(): i32>>

<<2 pub function between(lo: i32, hi: i32): i32>>

<<3 pub function shuffle[T](xs: T[]): T[]>>

<<7 pub function shuffle_seeded[T](xs: T[], seed: i64): T[]>>

<<8 function __rng_word(state: i64): (i64, u64)>>

<<9 pub function rng_bytes(state: i64, n: i32): (i64, u8[])>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides random integers, random array operations, and a seeded PCG32 generator.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/rand/pcg";
pub use "std/rand/pcg".{rng_seed, rng_next, rng_below, rng_between};
```

### `1 pub function next_i32(): i32`

```fern
<<1 pub function next_i32(): i32>>=
// A uniformly random i32 from the operating system's entropy source.
pub function next_i32(): i32 {
  return random_i32();
}

// n bytes from the operating system's entropy source.
// A negative count stops the program with status 134.
pub function bytes(n: i32): u8[] {
  return random_bytes(n);
}
```

### `2 pub function between(lo: i32, hi: i32): i32`

```fern
<<2 pub function between(lo: i32, hi: i32): i32>>=
pub function between(lo: i32, hi: i32): i32 {
  if (hi <= lo) {
    return lo;
  }
  let range = (hi - lo) as u32;
  return lo + __random_below(range) as i32;
}

function __random_u32(): u32 {
  let b = random_bytes(4);
  return b[0] as u32 << 24 as u32
    | b[1] as u32 << 16 as u32
    | b[2] as u32 << 8 as u32
    | b[3] as u32;
}

function __random_below(range: u32): u32 {
  let wide = range as u64;
  let mask = (1 as u64 << 32 as u64) - 1 as u64;
  let product = __random_u32() as u64 * wide;
  let low = product & mask;
  if (low < wide) {
    let threshold = ((1 as u64 << 32 as u64) - wide) % wide;
    while (low < threshold) {
      product = __random_u32() as u64 * wide;
      low = product & mask;
    }
  }
  return (product >> 32 as u64) as u32;
}
```

### `3 pub function shuffle[T](xs: T[]): T[]`

```fern
<<3 pub function shuffle[T](xs: T[]): T[]>>=
pub function shuffle[T](xs: T[]): T[] {
  let out: T[] = [];
  let i = 0;
  while (i < xs.len()) {
    out = out.append(xs[i]);
    i += 1;
  }
  let j = out.len() - 1;
  while (j > 0) {
    let k = between(0, j + 1);
    let tmp = out[j];
    out = out.with(j, out[k]);
    out = out.with(k, tmp);
    j -= 1;
  }
  return out;
}

pub function choice[T](xs: T[]): Option[T] {
  if (xs.len() == 0) {
    return None;
  }
  return Some(xs[between(0, xs.len())]);
}

pub function sample[T](xs: T[], k: i32): T[] {
  let shuffled = shuffle(xs);
  if (k >= shuffled.len()) {
    return shuffled;
  }
  let out: T[] = [];
  let i = 0;
  while (i < k) {
    out = out.append(shuffled[i]);
    i += 1;
  }
  return out;
}
```

### `7 pub function shuffle_seeded[T](xs: T[], seed: i64): T[]`

```fern
<<7 pub function shuffle_seeded[T](xs: T[], seed: i64): T[]>>=
pub function shuffle_seeded[T](xs: T[], seed: i64): T[] {
  let out: T[] = [];
  let i = 0;
  while (i < xs.len()) {
    out = out.append(xs[i]);
    i += 1;
  }
  let st = pcg.rng_seed(seed);
  let j = out.len() - 1;
  while (j > 0) {
    let pick = pcg.rng_below(st, j + 1);
    st = pick.0;
    let k = pick.1;
    let tmp = out[j];
    out = out.with(j, out[k]);
    out = out.with(k, tmp);
    j -= 1;
  }
  return out;
}

pub function choice_seeded[T](xs: T[], seed: i64): Option[T] {
  if (xs.len() == 0) {
    return None;
  }
  let pick = pcg.rng_below(pcg.rng_seed(seed), xs.len());
  return Some(xs[pick.1]);
}

pub function rng_fill(state: i64, h: usize, n: i32): i64 {
  let mult = pcg.mult();
  let inc = pcg.inc();
  let st = state as u64;
  let left = n;
  while (left >= 8) {
    let lo = st;
    st = lo * mult + inc;
    let hi = st;
    st = hi * mult + inc;
    let a = pcg.rotr32(((lo >> 18 as u64 ^ lo) >> 27 as u64) as u32, (lo >> 59 as u64) as u32);
    let b = pcg.rotr32(((hi >> 18 as u64 ^ hi) >> 27 as u64) as u32, (hi >> 59 as u64) as u32);
    buf_push_u64(h, a as u64 | b as u64 << 32 as u64);
    left -= 8;
  }
  if (left <= 0) {
    return st as i64;
  }
  let tail = __rng_word(st as i64);
  let v = tail.1;
  let k = 0;
  while (k < left) {
    buf_push_byte(h, (v & 255 as u64) as i32);
    v = v >> 8 as u64;
    k += 1;
  }
  return tail.0;
}
```

### `8 function __rng_word(state: i64): (i64, u64)`

```fern
<<8 function __rng_word(state: i64): (i64, u64)>>=
function __rng_word(state: i64): (i64, u64) {
  let lo = pcg.rng_next(state);
  let hi = pcg.rng_next(lo.0);
  return (hi.0, lo.1 as u64 | hi.1 as u64 << 32 as u64);
}
```

### `9 pub function rng_bytes(state: i64, n: i32): (i64, u8[])`

```fern
<<9 pub function rng_bytes(state: i64, n: i32): (i64, u8[])>>=
pub function rng_bytes(state: i64, n: i32): (i64, u8[]) {
  if (n <= 0) {
    return (state, []);
  }
  let h = buf_new(n);
  let st = rng_fill(state, h, n);
  let out = buf_take_bytes(h);
  buf_free(h);
  return (st, out);
}

pub function rng_seed_from_os(): i64 {
  let bs = random_bytes(8);
  let seed = 0 as u64;
  let i = 0;
  while (i < bs.len()) {
    seed = seed << 8 as u64 | bs[i] as u64;
    i += 1;
  }
  return pcg.rng_seed(seed as i64);
}

pub function sample_seeded[T](xs: T[], k: i32, seed: i64): T[] {
  let out: T[] = [];
  if (k <= 0) {
    return out;
  }
  let pool = shuffle_seeded(xs, seed);
  let take = k;
  if (take > pool.len()) {
    take = pool.len();
  }
  let i = 0;
  while (i < take) {
    out = out.append(pool[i]);
    i += 1;
  }
  return out;
}
```
