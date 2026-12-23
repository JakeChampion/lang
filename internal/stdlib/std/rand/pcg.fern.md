# The seeded PCG32 generator

This module has the seeded generator of `std/rand`. It uses no source of the operating system, so a module that needs only seeded draws can import it on each target.

## Model

A generator is one `i64` state. `rng_seed` makes the state of a seed. Each draw gives the next state and a value. The generator is PCG32: a 64-bit linear step and a 32-bit output with a xorshift and a rotation.

## Contracts

The same state gives the same value and the same next state on each target. A caller must keep the state that a draw returns for the next draw.

`rng_below` gives 0 for an `n` of 0 or less, and it does not change the state. `rng_between` gives `lo` for an empty range.

`std/rand` exports `rng_seed`, `rng_next`, `rng_below` and `rng_between` again under the same names.

## Executable example

```fern test name=std-rand-pcg-example
import "std/rand/pcg";

function main(): i32 {
  let seed = pcg.rng_seed(42);
  let (a, x) = pcg.rng_next(seed);
  let (b, y) = pcg.rng_next(seed);
  if (a != b || x != y) { return 1; }
  let (_, n) = pcg.rng_below(a, 10);
  if (n < 0 || n >= 10) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk has the complete implementation.

```fern
<<*>>=
// This module has the seeded PCG32 generator of std/rand.

// The multiplier of each step.
pub function mult(): u64 {
  return 6364136223846793005 as u64;
}

// The increment of each step.
pub function inc(): u64 {
  return 1442695040888963407 as u64;
}

// The state of a generator for the seed `seed`.
pub function rng_seed(seed: i64): i64 {
  let s = 0 as u64;
  s = s * mult() + inc();
  s += seed as u64;
  s = s * mult() + inc();
  return s as i64;
}

// `v` with its bits turned right by `r` places.
pub function rotr32(v: u32, r: u32): u32 {
  let k = r & 31 as u32;
  let back = 32 as u32 - k & 31 as u32;
  return v >> k | v << back;
}

// The state after one step, and 32 bits.
pub function rng_next(state: i64): (i64, u32) {
  let old = state as u64;
  let advanced = old * mult() + inc();
  let xorshifted = ((old >> 18 as u64 ^ old) >> 27 as u64) as u32;
  let rot = (old >> 59 as u64) as u32;
  return (advanced as i64, rotr32(xorshifted, rot));
}

// The state after a draw, and a number from 0 to `n - 1` with no bias.
pub function rng_below(state: i64, n: i32): (i64, i32) {
  if (n <= 0) {
    return (state, 0);
  }
  let wide = n as u64;
  let mask = (1 as u64 << 32 as u64) - 1 as u64;
  let step = rng_next(state);
  let st = step.0;
  let product = step.1 as u64 * wide;
  let low = product & mask;
  if (low < wide) {
    let threshold = ((1 as u64 << 32 as u64) - wide) % wide;
    while (low < threshold) {
      let again = rng_next(st);
      st = again.0;
      product = again.1 as u64 * wide;
      low = product & mask;
    }
  }
  return (st, (product >> 32 as u64) as i32);
}

// The state after a draw, and a number from `lo` to `hi - 1`.
pub function rng_between(state: i64, lo: i32, hi: i32): (i64, i32) {
  if (hi <= lo) {
    return (state, lo);
  }
  let step = rng_below(state, hi - lo);
  return (step.0, lo + step.1);
}
```
