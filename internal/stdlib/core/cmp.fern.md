# Comparison and display traits

This module defines comparison and display traits.

## Model

`Eq`, `Ord`, and `Hash` define the operations that generic collections require. `Display`, `Debug`, and `Default` define value presentation and defaults.

## Contracts

The comparison helpers use these traits rather than a representation-specific comparison. Array extrema return an option because an empty array has no element.

### Equality, order, and hash laws

An `Eq` implementation defines an equivalence relation.
For all values, equality must be reflexive, symmetric, and transitive.

An `Ord` implementation defines a total order.
The sign of `a.cmp(b)` must reverse when the operands reverse.
Comparison must be transitive, and `a.cmp(a)` must return zero.
Only the sign of a nonzero result matters.
When a type implements both traits, `a.eq(b)` must equal `a.cmp(b) == 0`.

When a type implements `Eq` and `Hash`, equal values must have equal hashes.
Unequal values can share a hash. A hash does not identify a value uniquely.
These laws apply to custom implementations and comparison callbacks.
The compiler checks method signatures but does not prove these laws.

For `f32` and `f64`, `Eq` treats all NaNs as equal.
`Ord` places that NaN class after every number, including positive infinity.
Positive and negative zero compare equal. Their hashes are equal.

All NaNs also share a hash, regardless of sign or payload.
These collection traits intentionally differ from IEEE operators: `NaN == NaN` remains false.

## Executable example

```fern test name=core-cmp-example
import "core/cmp";

function main(): i32 {
  if (cmp.min(7, 3) != 3 || cmp.max(7, 3) != 7) { return 1; }
  if (cmp.clamp(17, 0, 10) != 10) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub trait Display>>

<<4 impl Ord for i32>>

<<5 impl Ord for string>>

<<6 function __hash_mix_i32(x: i32): i32>>

<<7 impl Hash for i32>>

<<8 impl Debug for u64>>

<<9 pub function min[T: Ord](a: T, b: T): T>>

<<10 function __cmp_min_run(): i32>>

<<11 function __cmp_sort_adaptive[T: Ord](arr: T[], desc: bool): T[]>>

<<12 pub function sort[T: Ord](arr: T[]): T[]>>

<<13 function __cmp_insertion_by[T](own a: T[], lo: i32, hi: i32, order: (T, T)>>

<<14 pub function is_sorted_by[T](arr: T[], order: (T, T)>>

<<15 function __cmp_ascending[T: Ord](a: T, b: T): i32>>

<<16 pub function contains[T: Eq](xs: T[], target: T): bool>>

```
### `module introduction`

```fern
<<module introduction>>=
// This module defines comparison and display traits.
```
### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/error";
import "core/f64_text";
import "core/int";
import "core/utf8_scalar";
```
### `3 pub trait Display`

```fern
<<3 pub trait Display>>=
pub trait Display {
  function (self: Self) to_string(): string;
}

pub trait Eq {
  function (self: Self) eq(other: Self): bool;
}

pub trait Ord {
  function (self: Self) cmp(other: Self): i32;

  // Eight bytes from offset of an encoding whose byte order is the order of cmp, as a big-endian word.
  // For a and b that share their first offset bytes, a.cmp(b) < 0 gives
  // a.cmp_prefix(offset) <= b.cmp_prefix(offset), and equal values give equal words.
  function (self: Self) cmp_prefix(offset: i32): u64 {
    0u64
  }

  // The number of leading bytes that the encodings of self and other share. A type
  // whose cmp_prefix ignores its offset keeps this default, so the offset is always 0.
  function (self: Self) cmp_shared(other: Self): i32 {
    0
  }
}

pub trait Hash {
  function (self: Self) hash(): i32;

  // A hash that depends on seed. Equal values give equal results for one seed.
  // A hashed container passes a seed that is not known outside the process, so
  // that no person can select keys that share a hash. This default cannot
  // separate two values with one hash(). A type that holds a string, a wide
  // number or a value of such a type passes the seed to each part.
  function (self: Self) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self.hash(), seed)
  }
}

pub trait Default {
  function default(): Self;
}

pub trait Debug {
  function (self: Self) to_debug(): string;
}

impl Display for i32 {
  // The decimal text of `self`, with a leading `-` when it is negative.
  function (self: i32) to_string(): string {
    int.int_to_string(self)
  }
}

impl Display for i64 {
  function (self: i64) to_string(): string {
    if self < 0 {
      return int.__int_to_string_u64(-self, 1);
    }
    int.__int_to_string_u64(self, 0)
  }
}

impl Display for u32 {
  function (self: u32) to_string(): string {
    int.__int_to_string_u64(self as i64 & 4294967295 as i64, 0)
  }
}

impl Display for u64 {
  function (self: u64) to_string(): string {
    int.__int_to_string_u64(self as i64, 0)
  }
}

impl Display for usize {
  function (self: usize) to_string(): string {
    int.__int_to_string_u64(self as i64, 0)
  }
}

impl Display for f64 {
  function (self: f64) to_string(): string {
    f64_text.__primitive_f64_to_string(self)
  }
}

impl Display for f32 {
  function (self: f32) to_string(): string {
    f64_text.__primitive_f32_to_string(self)
  }
}

impl Display for string {
  function (self: string) to_string(): string {
    self
  }
}

impl Display for IoError {}

impl Display for StreamFault {}

impl Display for u8 {
  function (self: u8) to_string(): string {
    (self as i32).to_string()
  }
}

impl Display for u16 {
  function (self: u16) to_string(): string {
    (self as i32).to_string()
  }
}

impl Display for i16 {
  function (self: i16) to_string(): string {
    (self as i32).to_string()
  }
}

impl Display for bool {
  function (self: bool) to_string(): string {
    if self {
      return "true";
    }
    "false"
  }
}

impl Display for char {
  function (self: char) to_string(): string {
    utf8_scalar.from_codepoint(self)
  }
}

// ---- Eq --------------------------------------------------------

impl Eq for i32 {
  function (self: i32) eq(other: i32): bool {
    self == other
  }
}

impl Eq for i64 {
  function (self: i64) eq(other: i64): bool {
    self == other
  }
}

impl Eq for u32 {
  function (self: u32) eq(other: u32): bool {
    self == other
  }
}

impl Eq for u64 {
  function (self: u64) eq(other: u64): bool {
    self == other
  }
}

impl Eq for usize {
  function (self: usize) eq(other: usize): bool {
    self == other
  }
}

impl Eq for u8 {
  function (self: u8) eq(other: u8): bool {
    self == other
  }
}

impl Eq for u16 {
  function (self: u16) eq(other: u16): bool {
    self == other
  }
}

impl Eq for i16 {
  function (self: i16) eq(other: i16): bool {
    self == other
  }
}

impl Eq for string {
  function (self: string) eq(other: string): bool {
    self == other
  }
}

impl Eq for bool {
  function (self: bool) eq(other: bool): bool {
    self == other
  }
}

impl Eq for char {
  function (self: char) eq(other: char): bool {
    self == other
  }
}

impl Eq for f64 {
  function (self: f64) eq(other: f64): bool {
    if self != self {
      return other != other;
    }
    self == other
  }
}

impl Eq for f32 {
  function (self: f32) eq(other: f32): bool {
    if self != self {
      return other != other;
    }
    self == other
  }
}

// ---- Ord -------------------------------------------------------

impl Ord for bool {
  function (self: bool) cmp(other: bool): i32 {
    if self == other {
      return 0;
    }
    if self {
      return 1;
    }
    -1
  }

  function (self: bool) cmp_prefix(offset: i32): u64 {
    if self {
      return 1u64;
    }
    0u64
  }
}

// ---- Option and Result ------------------------------------------
// The orders follow declaration order, as in Rust: None < Some, Ok < Err.

impl[T: Eq] Eq for Option[T] {
  function (self: Option[T]) eq(other: Option[T]): bool {
    match self {
      Some(a) => {
        if let Some(b) = other {
          return a.eq(b);
        }
        return false;
      },
      None => {
        if let Some(_) = other {
          return false;
        }
        return true;
      }
    }
  }
}

impl[T: Ord] Ord for Option[T] {
  function (self: Option[T]) cmp(other: Option[T]): i32 {
    match self {
      Some(a) => {
        if let Some(b) = other {
          return a.cmp(b);
        }
        return 1;
      },
      None => {
        if let Some(_) = other {
          return -1;
        }
        return 0;
      }
    }
  }
}

impl[T: Hash] Hash for Option[T] {
  function (self: Option[T]) hash(): i32 {
    if let Some(a) = self {
      return __hash_mix_i32(a.hash() + 1);
    }
    __hash_mix_i32(0)
  }

  function (self: Option[T]) hash_seeded(seed: i32): i32 {
    if let Some(a) = self {
      return a.hash_seeded(__hash_seed_i32(1, seed));
    }
    __hash_seed_i32(0, seed)
  }
}

impl[T: Eq, E: Eq] Eq for Result[T, E] {
  function (self: Result[T, E]) eq(other: Result[T, E]): bool {
    match self {
      Ok(a) => {
        if let Ok(b) = other {
          return a.eq(b);
        }
        return false;
      },
      Err(a) => {
        if let Err(b) = other {
          return a.eq(b);
        }
        return false;
      }
    }
  }
}

impl[T: Ord, E: Ord] Ord for Result[T, E] {
  function (self: Result[T, E]) cmp(other: Result[T, E]): i32 {
    match self {
      Ok(a) => {
        match other {
          Ok(b) => {
            return a.cmp(b);
          },
          Err(_) => {
            return -1;
          }
        }
      },
      Err(a) => {
        match other {
          Ok(_) => {
            return 1;
          },
          Err(b) => {
            return a.cmp(b);
          }
        }
      }
    }
  }
}

impl[T: Hash, E: Hash] Hash for Result[T, E] {
  function (self: Result[T, E]) hash(): i32 {
    match self {
      Ok(a) => {
        return __hash_mix_i32(a.hash() * 2);
      },
      Err(e) => {
        return __hash_mix_i32(e.hash() * 2 + 1);
      }
    }
  }

  function (self: Result[T, E]) hash_seeded(seed: i32): i32 {
    match self {
      Ok(a) => {
        return a.hash_seeded(__hash_seed_i32(0, seed));
      },
      Err(e) => {
        return e.hash_seeded(__hash_seed_i32(1, seed));
      }
    }
  }
}

// ---- Arrays and tuples ------------------------------------------
// An array orders lexicographically, so a prefix comes first. A tuple orders
// by its first element, then by the next.

impl[T: Eq] Eq for T[] {
  function (self: T[]) eq(other: T[]): bool {
    if self.len() != other.len() {
      return false;
    }
    for i in 0..self.len() {
      if !self[i].eq(other[i]) {
        return false;
      }
    }
    true
  }
}

impl[T: Ord] Ord for T[] {
  function (self: T[]) cmp(other: T[]): i32 {
    let n = self.len();
    if other.len() < n {
      n = other.len();
    }
    for i in 0..n {
      let c = self[i].cmp(other[i]);
      if c != 0 {
        return c;
      }
    }
    self.len().cmp(other.len())
  }
}

impl[T: Hash] Hash for T[] {
  function (self: T[]) hash(): i32 {
    let h = self.len();
    for x in self {
      h = h * 31 + x.hash();
    }
    __hash_mix_i32(h)
  }

  function (self: T[]) hash_seeded(seed: i32): i32 {
    let h = __hash_seed_i32(self.len(), seed);
    for x in self {
      h = x.hash_seeded(h);
    }
    h
  }
}

impl[A: Eq, B: Eq] Eq for (A, B) {
  function (self: (A, B)) eq(other: (A, B)): bool {
    self.0.eq(other.0) && self.1.eq(other.1)
  }
}

impl[A: Ord, B: Ord] Ord for (A, B) {
  function (self: (A, B)) cmp(other: (A, B)): i32 {
    let c = self.0.cmp(other.0);
    if c != 0 {
      return c;
    }
    self.1.cmp(other.1)
  }
}

impl[A: Hash, B: Hash] Hash for (A, B) {
  function (self: (A, B)) hash(): i32 {
    __hash_mix_i32(self.0.hash() * 31 + self.1.hash())
  }

  function (self: (A, B)) hash_seeded(seed: i32): i32 {
    self.1.hash_seeded(self.0.hash_seeded(seed))
  }
}

impl[A: Eq, B: Eq, C: Eq] Eq for (A, B, C) {
  function (self: (A, B, C)) eq(other: (A, B, C)): bool {
    self.0.eq(other.0) && self.1.eq(other.1) && self.2.eq(other.2)
  }
}

impl[A: Ord, B: Ord, C: Ord] Ord for (A, B, C) {
  function (self: (A, B, C)) cmp(other: (A, B, C)): i32 {
    let c = self.0.cmp(other.0);
    if c != 0 {
      return c;
    }
    c = self.1.cmp(other.1);
    if c != 0 {
      return c;
    }
    self.2.cmp(other.2)
  }
}

impl[A: Hash, B: Hash, C: Hash] Hash for (A, B, C) {
  function (self: (A, B, C)) hash(): i32 {
    __hash_mix_i32((self.0.hash() * 31 + self.1.hash()) * 31 + self.2.hash())
  }

  function (self: (A, B, C)) hash_seeded(seed: i32): i32 {
    self.2.hash_seeded(self.1.hash_seeded(self.0.hash_seeded(seed)))
  }
}

impl[A: Eq, B: Eq, C: Eq, D: Eq] Eq for (A, B, C, D) {
  function (self: (A, B, C, D)) eq(other: (A, B, C, D)): bool {
    self.0.eq(other.0) && self.1.eq(other.1) && self.2.eq(other.2) && self.3.eq(other.3)
  }
}

impl[A: Ord, B: Ord, C: Ord, D: Ord] Ord for (A, B, C, D) {
  function (self: (A, B, C, D)) cmp(other: (A, B, C, D)): i32 {
    let c = self.0.cmp(other.0);
    if c != 0 {
      return c;
    }
    c = self.1.cmp(other.1);
    if c != 0 {
      return c;
    }
    c = self.2.cmp(other.2);
    if c != 0 {
      return c;
    }
    self.3.cmp(other.3)
  }
}

impl[A: Hash, B: Hash, C: Hash, D: Hash] Hash for (A, B, C, D) {
  function (self: (A, B, C, D)) hash(): i32 {
    __hash_mix_i32(((self.0.hash() * 31 + self.1.hash()) * 31 + self.2.hash()) * 31 + self.3.hash())
  }

  function (self: (A, B, C, D)) hash_seeded(seed: i32): i32 {
    self.3.hash_seeded(self.2.hash_seeded(self.1.hash_seeded(self.0.hash_seeded(seed))))
  }
}
```
### `4 impl Ord for i32`

```fern
<<4 impl Ord for i32>>=
impl Ord for i32 {
  function (self: i32) cmp(other: i32): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: i32) cmp_prefix(offset: i32): u64 {
    (self as i64) as u64 ^ 1u64 << 63u64
  }
}

impl Ord for i64 {
  function (self: i64) cmp(other: i64): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: i64) cmp_prefix(offset: i32): u64 {
    self as u64 ^ 1u64 << 63u64
  }
}

impl Ord for u32 {
  function (self: u32) cmp(other: u32): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: u32) cmp_prefix(offset: i32): u64 {
    self as u64
  }
}

impl Ord for u64 {
  function (self: u64) cmp(other: u64): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: u64) cmp_prefix(offset: i32): u64 {
    self as u64
  }
}

impl Ord for usize {
  function (self: usize) cmp(other: usize): i32 {
    if self < other {
      return -1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: usize) cmp_prefix(offset: i32): u64 {
    self as u64
  }
}

impl Ord for u8 {
  function (self: u8) cmp(other: u8): i32 {
    if self < other {
      return -1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: u8) cmp_prefix(offset: i32): u64 {
    self as u64
  }
}

impl Ord for u16 {
  function (self: u16) cmp(other: u16): i32 {
    if self < other {
      return -1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: u16) cmp_prefix(offset: i32): u64 {
    self as u64
  }
}

impl Ord for i16 {
  function (self: i16) cmp(other: i16): i32 {
    if self < other {
      return -1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: i16) cmp_prefix(offset: i32): u64 {
    (self as i64) as u64 ^ 1u64 << 63u64
  }
}

impl Ord for char {
  function (self: char) cmp(other: char): i32 {
    let a = self as i32;
    let b = other as i32;
    if a < b {
      return -1;
    }
    if a > b {
      return 1;
    }
    0
  }

  function (self: char) cmp_prefix(offset: i32): u64 {
    (self as i32) as u64
  }
}

impl Ord for f64 {
  function (self: f64) cmp(other: f64): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    if self != self {
      if other != other {
        return 0;
      }
      return 1;
    }
    if other != other {
      return 0 - 1;
    }
    0
  }
}

impl Ord for f32 {
  function (self: f32) cmp(other: f32): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    if self != self {
      if other != other {
        return 0;
      }
      return 1;
    }
    if other != other {
      return 0 - 1;
    }
    0
  }
}
```
### `5 impl Ord for string`

```fern
<<5 impl Ord for string>>=
impl Ord for string {
  function (self: string) cmp(other: string): i32 {
    if self < other {
      return 0 - 1;
    }
    if self > other {
      return 1;
    }
    0
  }

  function (self: string) cmp_prefix(offset: i32): u64 {
    let w: u64 = 0u64;
    let i = offset;
    while i < offset + 8 {
      w = w << 8u64;
      if i < self.len() {
        w = w | self[i] as u64;
      }
      i += 1;
    }
    w
  }

  function (self: string) cmp_shared(other: string): i32 {
    let n = self.len();
    if other.len() < n {
      n = other.len();
    }
    __mismatch(self, 0, other, 0, n)
  }
}
```
### `6 function __hash_mix_i32(x: i32): i32`

```fern
<<6 function __hash_mix_i32(x: i32): i32>>=
function __hash_mix_i32(x: i32): i32 {
  let h = x ^ 61;
  h = h ^ (h as u32 >> 16 as u32) as i32;
  h += h << 3;
  h = h ^ (h as u32 >> 4 as u32) as i32;
  h *= 668265261;
  h = h ^ (h as u32 >> 15 as u32) as i32;
  h
}

// Each bit of `x` changes about half of the bits of the result. The first
// product brings the low bits up, the shift brings the high bits down, and
// the second product brings all of them to the high half.
pub(package) function __hash_mix_i64(x: i64): i32 {
  let k = 0x9e3779b97f4a7c15 as u64;
  let h = x as u64 * k;
  h = (h ^ h >> 32 as u64) * k;
  (h >> 32 as u64) as i32
}

// The seed is one half of the 64-bit state and `x` is the other half.
pub(package) function __hash_seed_i32(x: i32, seed: i32): i32 {
  __hash_mix_i64(((seed as u32) as u64 << 32 as u64 | (x as u32) as u64) as i64)
}

// The first product spreads the seed over the 64 bits before `x` goes in.
pub(package) function __hash_seed_i64(x: i64, seed: i32): i32 {
  let k = 0x9e3779b97f4a7c15 as u64;
  let s = ((seed as u32) as u64 | 1 as u64 << 32 as u64) * k;
  __hash_mix_i64((x as u64 ^ (s ^ s >> 29 as u64)) as i64)
}

// Each 4-byte word goes into a 64-bit product, and the high half of the
// product comes down into the low half before the next word. A change in one
// word then makes a change of the state that depends on the seed, so no two
// keys have the same hash for each seed. The length is in the first state,
// so the last 1 to 3 bytes go in as one word.
pub(package) function __hash_str(s: string, seed: i32): i32 {
  let n = s.len();
  let k = 0x9e3779b97f4a7c15 as u64;
  let h = (2166136261 as u32 ^ seed as u32) as u64 | n as u64 << 32 as u64;
  let i = 0;
  while i + 8 <= n {
    let a: u32 = s[i] as u32
      | s[i + 1] as u32 << 8 as u32
      | s[i + 2] as u32 << 16 as u32
      | s[i + 3] as u32 << 24 as u32;
    let b: u32 = s[i + 4] as u32
      | s[i + 5] as u32 << 8 as u32
      | s[i + 6] as u32 << 16 as u32
      | s[i + 7] as u32 << 24 as u32;
    h = (h ^ a as u64) * k;
    h ^= h >> 32 as u64;
    h = (h ^ b as u64) * k;
    h ^= h >> 32 as u64;
    i += 8;
  }
  if i + 4 <= n {
    let w: u32 = s[i] as u32
      | s[i + 1] as u32 << 8 as u32
      | s[i + 2] as u32 << 16 as u32
      | s[i + 3] as u32 << 24 as u32;
    h = (h ^ w as u64) * k;
    h ^= h >> 32 as u64;
    i += 4;
  }
  if i < n {
    let w = s[i] as u32;
    if i + 1 < n {
      w |= s[i + 1] as u32 << 8 as u32;
    }
    if i + 2 < n {
      w |= s[i + 2] as u32 << 16 as u32;
    }
    h = (h ^ w as u64) * k;
    h ^= h >> 32 as u64;
  }
  (h as u32) as i32
}
```
### `7 impl Hash for i32`

```fern
<<7 impl Hash for i32>>=
impl Hash for i32 {
  function (self: i32) hash(): i32 {
    __hash_mix_i32(self)
  }

  function (self: i32) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self, seed)
  }
}

impl Hash for u8 {
  function (self: u8) hash(): i32 {
    __hash_mix_i32(self as i32)
  }

  function (self: u8) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self as i32, seed)
  }
}

impl Hash for u16 {
  function (self: u16) hash(): i32 {
    __hash_mix_i32(self as i32)
  }

  function (self: u16) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self as i32, seed)
  }
}

impl Hash for i16 {
  function (self: i16) hash(): i32 {
    __hash_mix_i32(self as i32)
  }

  function (self: i16) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self as i32, seed)
  }
}

impl Hash for u32 {
  function (self: u32) hash(): i32 {
    __hash_mix_i32(self as i32)
  }

  function (self: u32) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self as i32, seed)
  }
}

impl Hash for char {
  function (self: char) hash(): i32 {
    __hash_mix_i32(self as i32)
  }

  function (self: char) hash_seeded(seed: i32): i32 {
    __hash_seed_i32(self as i32, seed)
  }
}

impl Hash for i64 {
  function (self: i64) hash(): i32 {
    __hash_mix_i64(self)
  }

  function (self: i64) hash_seeded(seed: i32): i32 {
    __hash_seed_i64(self, seed)
  }
}

impl Hash for u64 {
  function (self: u64) hash(): i32 {
    __hash_mix_i64(self as i64)
  }

  function (self: u64) hash_seeded(seed: i32): i32 {
    __hash_seed_i64(self as i64, seed)
  }
}

// Float hashes follow Eq: both zeros share a hash, and all NaNs share a hash.
impl Hash for f64 {
  function (self: f64) hash(): i32 {
    if self == 0.0 {
      return __hash_mix_i32(0);
    }
    if self != self {
      return __hash_mix_i32(0x7ff80000);
    }
    __hash_mix_i64(f64_bits(self))
  }

  function (self: f64) hash_seeded(seed: i32): i32 {
    if self == 0.0 {
      return __hash_seed_i32(0, seed);
    }
    if self != self {
      return __hash_seed_i32(0x7ff80000, seed);
    }
    __hash_seed_i64(f64_bits(self), seed)
  }
}

impl Hash for f32 {
  function (self: f32) hash(): i32 {
    if self == 0.0 as f32 {
      return __hash_mix_i32(0);
    }
    if self != self {
      return __hash_mix_i32(0x7fc00000);
    }
    __hash_mix_i32(f32_bits(self))
  }
}

impl Hash for usize {
  function (self: usize) hash(): i32 {
    __hash_mix_i64(self as i64)
  }

  function (self: usize) hash_seeded(seed: i32): i32 {
    __hash_seed_i64(self as i64, seed)
  }
}

impl Hash for bool {
  function (self: bool) hash(): i32 {
    if self {
      return 1;
    }
    0
  }
}

impl Hash for string {
  function (self: string) hash(): i32 {
    // FNV-1a over the bytes.
    let h: u32 = 2166136261u32;
    for i in 0..self.len() {
      h = (h ^ self[i] as u32) * 16777619u32;
    }
    h as i32
  }

  function (self: string) hash_seeded(seed: i32): i32 {
    __hash_str(self, seed)
  }
}

impl Default for i32 {
  function default(): i32 {
    0
  }
}

impl Default for i64 {
  function default(): i64 {
    0 as i64
  }
}

impl Default for u32 {
  function default(): u32 {
    0 as u32
  }
}

impl Default for u64 {
  function default(): u64 {
    0 as u64
  }
}

impl Default for u8 {
  function default(): u8 {
    0 as u8
  }
}

impl Default for u16 {
  function default(): u16 {
    0 as u16
  }
}

impl Default for i16 {
  function default(): i16 {
    0 as i16
  }
}

impl Default for string {
  function default(): string {
    ""
  }
}

impl Default for bool {
  function default(): bool {
    false
  }
}

impl Default for f32 {
  function default(): f32 {
    0.0 as f32
  }
}

impl Default for f64 {
  function default(): f64 {
    0.0 as f64
  }
}

impl Debug for i32 {
  function (self: i32) to_debug(): string {
    self.to_string()
  }
}

impl Debug for i64 {
  function (self: i64) to_debug(): string {
    self.to_string()
  }
}

impl Debug for u32 {
  function (self: u32) to_debug(): string {
    self.to_string()
  }
}
```
### `8 impl Debug for u64`

```fern
<<8 impl Debug for u64>>=
impl Debug for u64 {
  function (self: u64) to_debug(): string {
    self.to_string()
  }
}

impl Debug for u8 {
  function (self: u8) to_debug(): string {
    (self as i32).to_string()
  }
}

impl Debug for u16 {
  function (self: u16) to_debug(): string {
    (self as i32).to_string()
  }
}

impl Debug for i16 {
  function (self: i16) to_debug(): string {
    (self as i32).to_string()
  }
}

impl Debug for f64 {
  function (self: f64) to_debug(): string {
    self.to_string()
  }
}

impl Debug for f32 {
  function (self: f32) to_debug(): string {
    self.to_string()
  }
}

impl Debug for bool {
  function (self: bool) to_debug(): string {
    if self {
      return "true";
    }
    "false"
  }
}

impl Debug for string {
  function (self: string) to_debug(): string {
    let out: u8[] = [];
    let i = 0;
    let n = self.len();
    while i < n {
      let b = self[i] as i32;
      if b == 34 {
        out = out.append(92 as u8);
        out = out.append(34 as u8);
      } else {
        if b == 92 {
          out = out.append(92 as u8);
          out = out.append(92 as u8);
        } else {
          if b == 10 {
            out = out.append(92 as u8);
            out = out.append(110 as u8);
          } else {
            if b == 9 {
              out = out.append(92 as u8);
              out = out.append(116 as u8);
            } else {
              out = out.append(self[i]);
            }
          }
        }
      }
      i += 1;
    }
    unsafe {
      return "\"" + string_from_bytes_unchecked(out) + "\"";
    }
  }
}

impl Debug for usize {
  function (self: usize) to_debug(): string {
    self.to_string()
  }
}

// A char shows in quotes, as the source has it: `'a'`, `'\n'`, `'\''`.
impl Debug for char {
  function (self: char) to_debug(): string {
    if self == '\'' {
      return "'\\''";
    }
    if self == '\\' {
      return "'\\\\'";
    }
    if self == '\n' {
      return "'\\n'";
    }
    if self == '\t' {
      return "'\\t'";
    }
    "'" + self.to_string() + "'"
  }
}

// An array, an Option, a Result and a tuple show their parts in the form
// that the source has: `[1, 2]`, `Some("a")`, `Err(3)`, `(1, "a")`.

impl[T: Debug] Debug for T[] {
  function (self: T[]) to_debug(): string {
    let out = "[";
    for i in 0..self.len() {
      if i > 0 {
        out += ", ";
      }
      out += self[i].to_debug();
    }
    out + "]"
  }
}

impl[T: Debug] Debug for Option[T] {
  function (self: Option[T]) to_debug(): string {
    match self {
      Some(v) => {
        return "Some(" + v.to_debug() + ")";
      },
      None => {
        return "None";
      }
    }
  }
}

impl[T: Debug, E: Debug] Debug for Result[T, E] {
  function (self: Result[T, E]) to_debug(): string {
    match self {
      Ok(v) => {
        return "Ok(" + v.to_debug() + ")";
      },
      Err(e) => {
        return "Err(" + e.to_debug() + ")";
      }
    }
  }
}

impl[A: Debug, B: Debug] Debug for (A, B) {
  function (self: (A, B)) to_debug(): string {
    "(" + self.0.to_debug() + ", " + self.1.to_debug() + ")"
  }
}

impl[A: Debug, B: Debug, C: Debug] Debug for (A, B, C) {
  function (self: (A, B, C)) to_debug(): string {
    "(" + self.0.to_debug() + ", " + self.1.to_debug() + ", " + self.2.to_debug() + ")"
  }
}

impl[A: Debug, B: Debug, C: Debug, D: Debug] Debug for (A, B, C, D) {
  function (self: (A, B, C, D)) to_debug(): string {
    "(" + self.0.to_debug() + ", " + self.1.to_debug() + ", " + self.2.to_debug() + ", " + self.3.to_debug() + ")"
  }
}
```
### `9 pub function min[T: Ord](a: T, b: T): T`

```fern
<<9 pub function min[T: Ord](a: T, b: T): T>>=
pub function min[T: Ord](a: T, b: T): T {
  if b.cmp(a) < 0 {
    return b;
  }
  a
}

pub function max[T: Ord](a: T, b: T): T {
  if a.cmp(b) < 0 {
    return b;
  }
  a
}

pub function clamp[T: Ord](x: T, lo: T, hi: T): T {
  if x.cmp(lo) < 0 {
    return lo;
  }
  if x.cmp(hi) > 0 {
    return hi;
  }
  x
}

pub function max_of[T: Ord](xs: T[]): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let i = 1;
  while i < xs.len() {
    if xs[i].cmp(best) > 0 {
      best = xs[i];
    }
    i += 1;
  }
  Some(best)
}

pub function min_of[T: Ord](xs: T[]): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let i = 1;
  while i < xs.len() {
    if xs[i].cmp(best) < 0 {
      best = xs[i];
    }
    i += 1;
  }
  Some(best)
}

pub function lt[T: Ord](a: T, b: T): bool {
  a.cmp(b) < 0
}

pub function lte[T: Ord](a: T, b: T): bool {
  a.cmp(b) <= 0
}

pub function gt[T: Ord](a: T, b: T): bool {
  a.cmp(b) > 0
}

pub function gte[T: Ord](a: T, b: T): bool {
  a.cmp(b) >= 0
}

pub function is_sorted[T: Ord](arr: T[]): bool {
  let i = 1;
  let n = arr.len();
  while i < n {
    if arr[i].cmp(arr[i - 1]) < 0 {
      return false;
    }
    i += 1;
  }
  true
}
```
### `10 function __cmp_min_run(): i32`

```fern
<<10 function __cmp_min_run(): i32>>=
function __cmp_min_run(): i32 {
  32
}

function __cmp_insertion[T: Ord](own a: T[], lo: i32, hi: i32, desc: bool): T[] {
  let i = lo + 1;
  while i < hi {
    let j = i;
    let moving = true;
    while moving && j > lo {
      let o = a[j - 1].cmp(a[j]);
      if desc {
        o = 0 - o;
      }
      if o > 0 {
        a = a.swap(j - 1, j);
        j -= 1;
      } else {
        moving = false;
      }
    }
    i += 1;
  }
  a
}
```
### `11 function __cmp_sort_adaptive[T: Ord](arr: T[], desc: bool): T[]`

```fern
<<11 function __cmp_sort_adaptive[T: Ord](arr: T[], desc: bool): T[]>>=
function __cmp_sort_adaptive[T: Ord](arr: T[], desc: bool): T[] {
  let n = arr.len();
  if n < 2 {
    return arr;
  }

  let a: T[] = [];
  let c = 0;
  while c < n {
    a = a.append(arr[c]);
    c += 1;
  }

  if n <= 32 {
    a = __cmp_insertion(a, 0, n, desc);
    return a;
  }

  let bounds: i32[] = [];
  let i = 0;
  while i < n {
    bounds = bounds.append(i);
    let e = i + 1;
    if e < n {
      let head = a[i].cmp(a[e]);
      if desc {
        head = 0 - head;
      }
      if head > 0 {
        let falling = true;
        while falling {
          e += 1;
          falling = false;
          if e < n {
            let od = a[e - 1].cmp(a[e]);
            if desc {
              od = 0 - od;
            }
            if od > 0 {
              falling = true;
            }
          }
        }
        let lo = i;
        let hi = e - 1;
        while lo < hi {
          a = a.swap(lo, hi);
          lo += 1;
          hi -= 1;
        }
      } else {
        let rising = true;
        while rising {
          e += 1;
          rising = false;
          if e < n {
            let oa = a[e - 1].cmp(a[e]);
            if desc {
              oa = 0 - oa;
            }
            if oa <= 0 {
              rising = true;
            }
          }
        }
      }
    }
    if e - i < __cmp_min_run() {
      let ext = i + __cmp_min_run();
      if ext > n {
        ext = n;
      }
      if ext > e {
        a = __cmp_insertion(a, i, ext, desc);
        e = ext;
      }
    }
    i = e;
  }
  bounds = bounds.append(n);

  while bounds.len() > 2 {
    let out: T[] = [];
    let next: i32[] = [];
    let r = 0;
    while r + 1 < bounds.len() {
      let mlo = bounds[r];
      next = next.append(mlo);
      if r + 2 < bounds.len() {
        let mmid = bounds[r + 1];
        let mhi = bounds[r + 2];
        let p = mlo;
        let q = mmid;
        // Keep both run heads and reload only the one consumed.
        let left = a[p];
        let right = a[q];
        while true {
          let om = left.cmp(right);
          if desc {
            om = 0 - om;
          }
          if om > 0 {
            out = out.append(right);
            q += 1;
            if q == mhi {
              break;
            }
            right = a[q];
          } else {
            out = out.append(left);
            p += 1;
            if p == mmid {
              break;
            }
            left = a[p];
          }
        }
        while p < mmid {
          out = out.append(a[p]);
          p += 1;
        }
        while q < mhi {
          out = out.append(a[q]);
          q += 1;
        }
        r += 2;
      } else {
        let mend = bounds[r + 1];
        let mk = mlo;
        while mk < mend {
          out = out.append(a[mk]);
          mk += 1;
        }
        r += 1;
      }
    }
    next = next.append(n);
    a = out;
    bounds = next;
  }
  a
}
```
### `12 pub function sort[T: Ord](arr: T[]): T[]`

```fern
<<12 pub function sort[T: Ord](arr: T[]): T[]>>=
pub function sort[T: Ord](arr: T[]): T[] {
  __cmp_sort_adaptive(arr, false)
}

pub function sort_desc[T: Ord](arr: T[]): T[] {
  __cmp_sort_adaptive(arr, true)
}

pub function sort_by[T](arr: T[], order: (T, T) => i32): T[] {
  let n = arr.len();
  if n < 2 {
    return arr;
  }

  let a: T[] = [];
  let c = 0;
  while c < n {
    a = a.append(arr[c]);
    c += 1;
  }

  if n <= 32 {
    a = __cmp_insertion_by(a, 0, n, order);
    return a;
  }

  let bounds: i32[] = [];
  let i = 0;
  while i < n {
    bounds = bounds.append(i);
    let e = i + 1;
    if e < n {
      if order(a[i], a[e]) > 0 {
        let falling = true;
        while falling {
          e += 1;
          falling = false;
          if e < n {
            if order(a[e - 1], a[e]) > 0 {
              falling = true;
            }
          }
        }
        let lo = i;
        let hi = e - 1;
        while lo < hi {
          a = a.swap(lo, hi);
          lo += 1;
          hi -= 1;
        }
      } else {
        let rising = true;
        while rising {
          e += 1;
          rising = false;
          if e < n {
            if order(a[e - 1], a[e]) <= 0 {
              rising = true;
            }
          }
        }
      }
    }
    i = e;
  }
  bounds = bounds.append(n);

  while bounds.len() > 2 {
    let out: T[] = [];
    let next: i32[] = [];
    let r = 0;
    while r + 1 < bounds.len() {
      let mlo = bounds[r];
      next = next.append(mlo);
      if r + 2 < bounds.len() {
        let mmid = bounds[r + 1];
        let mhi = bounds[r + 2];
        let p = mlo;
        let q = mmid;
        // Keep both run heads and reload only the one consumed.
        let left = a[p];
        let right = a[q];
        while true {
          if order(left, right) > 0 {
            out = out.append(right);
            q += 1;
            if q == mhi {
              break;
            }
            right = a[q];
          } else {
            out = out.append(left);
            p += 1;
            if p == mmid {
              break;
            }
            left = a[p];
          }
        }
        while p < mmid {
          out = out.append(a[p]);
          p += 1;
        }
        while q < mhi {
          out = out.append(a[q]);
          q += 1;
        }
        r += 2;
      } else {
        let mend = bounds[r + 1];
        let mk = mlo;
        while mk < mend {
          out = out.append(a[mk]);
          mk += 1;
        }
        r += 1;
      }
    }
    next = next.append(n);
    a = out;
    bounds = next;
  }
  a
}
```
### `13 function __cmp_insertion_by[T](own a: T[], lo: i32, hi: i32, order: (T, T)`

```fern
<<13 function __cmp_insertion_by[T](own a: T[], lo: i32, hi: i32, order: (T, T)>>=
function __cmp_insertion_by[T](own a: T[], lo: i32, hi: i32, order: (T, T) => i32): T[] {
  let i = lo + 1;
  while i < hi {
    let j = i;
    let moving = true;
    while moving && j > lo {
      if order(a[j - 1], a[j]) > 0 {
        a = a.swap(j - 1, j);
        j -= 1;
      } else {
        moving = false;
      }
    }
    i += 1;
  }
  a
}
```
### `14 pub function is_sorted_by[T](arr: T[], order: (T, T)`

```fern
<<14 pub function is_sorted_by[T](arr: T[], order: (T, T)>>=
pub function is_sorted_by[T](arr: T[], order: (T, T) => i32): bool {
  let i = 1;
  let n = arr.len();
  while i < n {
    if order(arr[i], arr[i - 1]) < 0 {
      return false;
    }
    i += 1;
  }
  true
}

pub function sort_by_key[T, K: Ord](arr: T[], key: (T) => K): T[] {
  let srcv = arr;
  let srck: K[] = [];
  for x in srcv {
    srck = srck.append(key(x));
  }
  let n = srcv.len();
  if n < 2 {
    return srcv;
  }
  let width = 1;
  while width < n {
    let dstv: T[] = [];
    let dstk: K[] = [];
    let c = 0;
    while c < n {
      dstv = dstv.append(srcv[c]);
      dstk = dstk.append(srck[c]);
      c += 1;
    }
    let lo = 0;
    while lo < n {
      let mid = lo + width;
      if mid > n {
        mid = n;
      }
      let hi = lo + width + width;
      if hi > n {
        hi = n;
      }
      let i = lo;
      let j = mid;
      let k = lo;
      while i < mid && j < hi {
        if srck[j].cmp(srck[i]) < 0 {
          dstv = dstv.with(k, srcv[j]);
          dstk = dstk.with(k, srck[j]);
          j += 1;
        } else {
          dstv = dstv.with(k, srcv[i]);
          dstk = dstk.with(k, srck[i]);
          i += 1;
        }
        k += 1;
      }
      while i < mid {
        dstv = dstv.with(k, srcv[i]);
        dstk = dstk.with(k, srck[i]);
        i += 1;
        k += 1;
      }
      while j < hi {
        dstv = dstv.with(k, srcv[j]);
        dstk = dstk.with(k, srck[j]);
        j += 1;
        k += 1;
      }
      lo = lo + width + width;
    }
    srcv = dstv;
    srck = dstk;
    width += width;
  }
  srcv
}

pub function sort_in_place[T: Ord](own arr: T[]): T[] {
  __cmp_heap_sort(arr, __cmp_ascending)
}

pub function sort_desc_in_place[T: Ord](own arr: T[]): T[] {
  __cmp_reverse_in_place(__cmp_heap_sort(arr, __cmp_ascending))
}

pub function sort_by_in_place[T](own arr: T[], order: (T, T) => i32): T[] {
  __cmp_heap_sort(arr, order)
}

pub function sort_by_key_in_place[T, K: Ord](own arr: T[], key: (T) => K): T[] {
  __cmp_heap_sort(arr, (a: T, b: T): i32 => key(a).cmp(key(b)))
}
```
### `15 function __cmp_ascending[T: Ord](a: T, b: T): i32`

```fern
<<15 function __cmp_ascending[T: Ord](a: T, b: T): i32>>=
function __cmp_ascending[T: Ord](a: T, b: T): i32 {
  a.cmp(b)
}

function __cmp_reverse_in_place[T](own a: T[]): T[] {
  let i = 0;
  let j = a.len() - 1;
  while i < j {
    a = a.swap(i, j);
    i += 1;
    j -= 1;
  }
  a
}

function __cmp_heap_sort[T](own a: T[], order: (T, T) => i32): T[] {
  let n = a.len();
  let start = n / 2 - 1;
  while start >= 0 {
    a = __cmp_sift_down(a, start, n, order);
    start -= 1;
  }
  let end = n - 1;
  while end > 0 {
    a = a.swap(0, end);
    a = __cmp_sift_down(a, 0, end, order);
    end -= 1;
  }
  a
}

function __cmp_sift_down[T](own a: T[], root: i32, n: i32, order: (T, T) => i32): T[] {
  let r = root;
  while 2 * r + 1 < n {
    let child = 2 * r + 1;
    if child + 1 < n && order(a[child], a[child + 1]) < 0 {
      child += 1;
    }
    if order(a[r], a[child]) >= 0 {
      return a;
    }
    a = a.swap(r, child);
    r = child;
  }
  a
}
```
### `16 pub function contains[T: Eq](xs: T[], target: T): bool`

```fern
<<16 pub function contains[T: Eq](xs: T[], target: T): bool>>=
pub function contains[T: Eq](xs: T[], target: T): bool {
  for x in xs {
    if x.eq(target) {
      return true;
    }
  }
  false
}

pub function index_of[T: Eq](xs: T[], target: T): Option[i32] {
  let i = 0;
  for x in xs {
    if x.eq(target) {
      return Some(i);
    }
    i += 1;
  }
  None
}

pub function distinct[T: Eq](xs: T[]): T[] {
  let out: T[] = [];
  for x in xs {
    if !contains(out, x) {
      out = out.append(x);
    }
  }
  out
}
```
