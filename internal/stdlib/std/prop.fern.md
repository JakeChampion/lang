# Property tests with typed values

This module tests a property with generated values of any type, and shrinks a value that fails.

## Model

A generator makes a value from a sequence of choices. Each choice is a number from zero to a limit. A generator reads the choices from a `Source`.

A check draws random choices, records them, and gives the value to the property. When the property fails, the check makes the recorded sequence shorter and its numbers smaller, and builds the value again. It keeps each change that still fails.

The check shrinks the choices and not the value. So a value that `map`, `and_then` or `filter` makes also shrinks, and no type needs a shrinker of its own. A shrunk value is always a value that the generator can make.

## Contracts

A choice of zero gives the simplest value: `false`, the number nearest to zero, an empty array, `None`, or the first generator of `one_of`. A generator that you write with `Source.choose` must keep this rule, because the check moves each choice to zero.

A property must give the same outcome for the same value. A check with the same seed makes the same values on each target. The default seed is constant. The message of a failure gives the seed.

A property that traps stops the test program, and the check does not shrink its value.

A `filter` that refuses too many values fails the check, because such a check tests almost nothing.

## Executable example

```fern test name=std-prop-example
import "std/array";
import "std/prop";
import "std/string";
import "std/test";

function main(): i32 {
  let lists = prop.i32s().array(20);
  let good = prop.check(prop.config(), lists, (xs: i32[]): test.TestOutcome => test.assert_eq_array(xs.reverse().reverse(), xs));
  let bad = prop.check(prop.config(), lists, (xs: i32[]): test.TestOutcome => test.assert_true(xs.len() < 3));
  if let Fail(_) = good { return 1; }
  if let Fail(m) = bad {
    if (m.contains("value  [0, 0, 0]")) { return 0; }
  }
  return 2;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies>>

<<source>>

<<generator>>

<<numbers>>

<<text>>

<<containers>>

<<arbitrary>>

<<shrink>>

<<check>>
```

### Dependencies

The module uses the seeded generator of `std/rand`.

```fern
<<dependencies>>=
// This module tests properties with generated values of any type.
import "core/cmp";
import "std/array";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/rand";
import "std/string";
import "std/test";
import "std/u64";
```

### The source of choices

A source draws random choices, or it replays a sequence of them. After the end of a replayed sequence, each choice is zero. A replayed choice above the limit becomes the limit.

The source records each choice that it gives. The record is the sequence that the check shrinks. A source stops at `MAX_CHOICES`: each later choice is zero, and the check does not use the value.

```fern
<<source>>=
/// The largest number of choices that one value can use.
pub const MAX_CHOICES: i32 = 16384;

/// The choices that a generator reads.
pub struct Source { state: Cell[i64], replay: Option[u64[]], taken: Cell[u64[]], refused: Cell[bool] }

function __random(seed: i64): Source {
  let none: u64[] = [];
  Source { state: cell_new(rand.rng_seed(seed)), replay: None, taken: cell_new(none), refused: cell_new(false) }
}

function __replay(choices: u64[]): Source {
  let none: u64[] = [];
  Source { state: cell_new(0 as i64), replay: Some(choices), taken: cell_new(none), refused: cell_new(false) }
}

function (s: Source) random_word(): u64 {
  let (mid, high) = rand.rng_next(s.state.get());
  let (after, low) = rand.rng_next(mid);
  s.state.set(after);
  high as u64 << 32 as u64 | low as u64
}

// A random number from 0 to `max`. The mask is the smallest one that holds
// `max`, so a draw is above `max` less than half of the time.
function (s: Source) random_up_to(max: u64): u64 {
  if max == 0 as u64 {
    return 0 as u64;
  }
  let mask = ~(0 as u64) >> max.leading_zeros() as u64;
  let word = s.random_word() & mask;
  while word > max {
    word = s.random_word() & mask;
  }
  word
}

/// The next choice: a number from 0 to `max`. Zero must give the simplest value.
pub function (s: Source) choose(max: u64): u64 {
  let taken = s.taken.get();
  let at = taken.len();
  if at >= MAX_CHOICES {
    s.refused.set(true);
    return 0 as u64;
  }
  let word = match s.replay {
    Some(choices) => if at < choices.len() { choices[at].min(max) } else { 0 as u64 },
    None => s.random_up_to(max),
  };
  s.taken.set(taken.append(word));
  word
}

/// The next choice as an `i32` from 0 to `n - 1`.
pub function (s: Source) below(n: i32): i32 {
  s.choose((n - 1).max(0) as u64) as i32
}

/// Refuses the value at work. The check does not give it to the property.
pub function (s: Source) refuse(): () {
  s.refused.set(true);
}
```

### Generators

A generator has two functions. `draw` makes a value from a source. `show` gives the text of a value for the message of a failure, so a check needs no trait on the type of the value.

```fern
<<generator>>=
/// Makes values of type `T`, and gives their text.
pub struct Gen[T] { draw: (Source) => T, show: (T) => string }

/// A generator from its two functions.
pub function gen[T](draw: (Source) => T, show: (T) => string): Gen[T] {
  Gen { draw: draw, show: show }
}

/// A value from the choices of `s`, for the `draw` of another generator.
pub function (g: Gen[T]) value(s: Source): T {
  let draw = g.draw;
  draw(s)
}

/// The text of `v`, for the `show` of another generator.
pub function (g: Gen[T]) text(v: T): string {
  let show = g.show;
  show(v)
}

/// Always gives `value`.
pub function just[T: cmp.Debug](value: T): Gen[T] {
  gen((s: Source): T => value, (v: T): string => v.to_debug())
}

/// The result of `f` on each value.
pub function (g: Gen[T]) map[U: cmp.Debug](f: (T) => U): Gen[U] {
  g.map_show(f, (v: U): string => v.to_debug())
}

/// As `map`, with the function that gives the text of a result.
pub function (g: Gen[T]) map_show[U](f: (T) => U, show: (U) => string): Gen[U] {
  gen((s: Source): U => f(g.value(s)), show)
}

/// The generator that `f` makes from a value, for a value that depends on
/// an earlier one.
pub function (g: Gen[T]) and_then[U: cmp.Debug](f: (T) => Gen[U]): Gen[U] {
  gen((s: Source): U => f(g.value(s)).value(s), (v: U): string => v.to_debug())
}

/// The values that `keep` accepts. A draw tries ten times, and then the
/// check drops the value. Use it when `keep` accepts most values.
pub function (g: Gen[T]) filter(keep: (T) => bool): Gen[T] {
  gen((s: Source): T => {
    let v = g.value(s);
    let tries = 1;
    while !keep(v) && tries < 10 {
      v = g.value(s);
      tries += 1;
    }
    if !keep(v) {
      s.refuse();
    }
    v
  }, g.show)
}
```

### Numbers

A uniform draw from a range of 64 bits almost never gives a small number. So a wide range first chooses a count of bits, and then a number of that width. One count in each range gives the end of the range.

The sign is a choice of its own. Then a smaller choice is always a number nearer to zero.

```fern
<<numbers>>=
// A distance from 0 to `max`. Small distances and `max` are frequent.
function __distance(s: Source, max: u64): u64 {
  if max < 256 as u64 {
    return s.choose(max);
  }
  let bits = 64 - max.leading_zeros();
  let width = s.choose(bits as u64 + 1 as u64) as i32;
  if width > bits {
    // The choice stays at the end of the range until the width shrinks.
    let _ = s.choose(0 as u64);
    return max;
  }
  if width == 0 {
    let _ = s.choose(0 as u64);
    return 0 as u64;
  }
  s.choose((~(0 as u64) >> (64 - width) as u64).min(max))
}

/// The numbers from `lo` to `hi`. The simplest is the one nearest to zero.
pub function i64_between(lo: i64, hi: i64): Gen[i64] {
  gen((s: Source): i64 => __i64_in(s, lo, hi.max(lo)), (v: i64): string => v.to_string())
}

function __i64_in(s: Source, lo: i64, hi: i64): i64 {
  let from = (0 as i64).max(lo).min(hi);
  let up = hi as u64 - from as u64;
  let down = from as u64 - lo as u64;
  let negative = up == 0 as u64;
  if up > 0 as u64 && down > 0 as u64 {
    negative = s.choose(1 as u64) == 1 as u64;
  }
  if negative {
    return (from as u64 - __distance(s, down)) as i64;
  }
  (from as u64 + __distance(s, up)) as i64
}

/// Each `i64`.
pub function i64s(): Gen[i64] {
  i64_between((1 as u64 << 63 as u64) as i64, (~(0 as u64) >> 1 as u64) as i64)
}

/// The numbers from `lo` to `hi`. The simplest is the one nearest to zero.
pub function i32_between(lo: i32, hi: i32): Gen[i32] {
  gen((s: Source): i32 => __i64_in(s, lo as i64, hi.max(lo) as i64) as i32, (v: i32): string => v.to_string())
}

/// Each `i32`.
pub function i32s(): Gen[i32] {
  i32_between(-2147483648, 2147483647)
}

/// Each `u8`.
pub function u8s(): Gen[u8] {
  gen((s: Source): u8 => s.choose(255 as u64) as u8, (v: u8): string => v.to_string())
}

/// Each `u32`.
pub function u32s(): Gen[u32] {
  gen((s: Source): u32 => __distance(s, 4294967295 as u64) as u32, (v: u32): string => v.to_string())
}

/// Each `u64`.
pub function u64s(): Gen[u64] {
  gen((s: Source): u64 => __distance(s, ~(0 as u64)), (v: u64): string => v.to_string())
}

/// `false` and `true`.
pub function bools(): Gen[bool] {
  gen((s: Source): bool => s.choose(1 as u64) == 1 as u64, (v: bool): string => v.to_string())
}

/// Each finite `f64` from `lo` to `hi`. The simplest is the whole number
/// nearest to zero.
pub function f64_between(lo: f64, hi: f64): Gen[f64] {
  gen((s: Source): f64 => {
    let v = __finite(s);
    if v < lo { lo } else if v > hi { hi } else { v }
  }, (v: f64): string => v.to_string())
}

// Whole numbers, then binary fractions, then any finite pattern of bits.
function __finite(s: Source): f64 {
  let kind = s.below(4);
  if kind < 2 {
    return __i64_in(s, -(1000000 as i64), 1000000 as i64) as f64;
  }
  if kind == 2 {
    return __i64_in(s, -(1000000 as i64), 1000000 as i64) as f64 / 1024.0;
  }
  let v = f64_from_bits(s.choose(~(0 as u64)) as i64);
  if v - v == 0.0 { v } else { 0.0 }
}

/// Each `f64`, with the infinities, the negative zero and NaN.
pub function f64s(): Gen[f64] {
  gen((s: Source): f64 => {
    let special = s.below(16);
    match special {
      15 => 0.0 / 0.0,
      14 => 1.0 / 0.0,
      13 => -1.0 / 0.0,
      12 => -0.0,
      _ => __finite(s),
    }
  }, (v: f64): string => v.to_string())
}
```

### Text

The simplest character is `a`. A character of `strings` is usually ASCII. The others come from the whole of Unicode.

```fern
<<text>>=
const __LETTERS: string = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~\n\t";

function __letter(s: Source): u8 {
  __LETTERS[s.below(__LETTERS.len())]
}

// The bytes of one character in UTF-8. The surrogates are not characters.
function __char_bytes(s: Source, own out: u8[]): u8[] {
  if s.below(4) < 3 {
    return out.append(__letter(s));
  }
  let c = s.choose(1112063 as u64) as i32;
  if c >= 55296 {
    c += 2048;
  }
  if c < 128 {
    return out.append(c as u8);
  }
  if c < 2048 {
    return out.append((192 | c >> 6) as u8).append((128 | c & 63) as u8);
  }
  if c < 65536 {
    return out.append((224 | c >> 12) as u8).append((128 | c >> 6 & 63) as u8).append((128 | c & 63) as u8);
  }
  out.append((240 | c >> 18) as u8).append((128 | c >> 12 & 63) as u8).append((128 | c >> 6 & 63) as u8).append((128 | c & 63) as u8)
}

/// Text of at most `max` ASCII characters.
pub function ascii(max: i32): Gen[string] {
  gen((s: Source): string => {
    let out: u8[] = [];
    let n = 0;
    while n < max && __more(s, max) {
      out = out.append(__letter(s));
      n += 1;
    }
    unsafe {
      return string_from_bytes_unchecked(out);
    }
  }, (v: string): string => v.to_debug())
}

/// Text of at most `max` Unicode characters.
pub function strings(max: i32): Gen[string] {
  gen((s: Source): string => {
    let out: u8[] = [];
    let n = 0;
    while n < max && __more(s, max) {
      out = __char_bytes(s, out);
      n += 1;
    }
    unsafe {
      return string_from_bytes_unchecked(out);
    }
  }, (v: string): string => v.to_debug())
}
```

### Containers

An array chooses before each element whether to continue. So the check can remove one element with its choice, and the other elements do not change.

```fern
<<containers>>=
// Whether a container of at most `max` parts takes one more. The mean
// length is half of `max`, and 16 at most.
function __more(s: Source, max: i32): bool {
  s.below((max / 2).min(16).max(1) + 1) != 0
}

function __array_of[T](draw: (Source) => T, s: Source, min: i32, max: i32): T[] {
  let out: T[] = [];
  while out.len() < min || out.len() < max && __more(s, max - min) {
    out = out.append(draw(s));
  }
  out
}

/// Arrays of at most `max` values.
pub function (g: Gen[T]) array(max: i32): Gen[T[]] {
  g.array_between(0, max)
}

/// Arrays of `min` to `max` values.
pub function (g: Gen[T]) array_between(min: i32, max: i32): Gen[T[]] {
  gen((s: Source): T[] => __array_of(g.draw, s, min, max), (xs: T[]): string => {
    let text = "[";
    let i = 0;
    while i < xs.len() {
      if i > 0 {
        text += ", ";
      }
      text += g.text(xs[i]);
      i += 1;
    }
    text + "]"
  })
}

/// `None`, or `Some` of a value.
pub function (g: Gen[T]) option(): Gen[Option[T]] {
  gen((s: Source): Option[T] => {
    if s.below(4) == 0 {
      return None;
    }
    Some(g.value(s))
  }, (v: Option[T]): string => match v {
    Some(x) => "Some(" + g.text(x) + ")",
    None => "None",
  })
}

/// A pair of values.
pub function pair[A, B](a: Gen[A], b: Gen[B]): Gen[(A, B)] {
  gen((s: Source): (A, B) => {
    let x = a.value(s);
    let y = b.value(s);
    (x, y)
  }, (v: (A, B)): string => "(" + a.text(v.0) + ", " + b.text(v.1) + ")")
}

/// Three values.
pub function triple[A, B, C](a: Gen[A], b: Gen[B], c: Gen[C]): Gen[(A, B, C)] {
  gen((s: Source): (A, B, C) => {
    let x = a.value(s);
    let y = b.value(s);
    let z = c.value(s);
    (x, y, z)
  }, (v: (A, B, C)): string => "(" + a.text(v.0) + ", " + b.text(v.1) + ", " + c.text(v.2) + ")")
}

/// A value of one of the generators. The first one is the simplest. The
/// list must not be empty.
pub function one_of[T](gens: Gen[T][]): Gen[T] {
  assert(gens.len() > 0, "prop.one_of: the list is empty");
  gen((s: Source): T => gens[s.below(gens.len())].value(s), gens[0].show)
}

/// One of the values. The first one is the simplest. The list must not be
/// empty.
pub function element[T: cmp.Debug](values: T[]): Gen[T] {
  assert(values.len() > 0, "prop.element: the list is empty");
  gen((s: Source): T => values[s.below(values.len())], (v: T): string => v.to_debug())
}
```

### The values of a type

A type with the `Arbitrary` trait knows how to make a value of its own. `any[T]()` is the generator of those values. `@derive(prop.Arbitrary)` implements the trait for a struct or an enum when each field implements it. The text of a value comes from `Debug`, so derive that trait too.

An enum chooses one of its variants. The derive gives the variant that a choice of zero makes: the first one with no payload, or the first one that does not hold the enum itself. A large value takes that variant only, so a recursive enum comes to an end.

```fern
<<arbitrary>>=
/// A type that makes any of its values from the choices of a source.
pub trait Arbitrary {
  function arbitrary(s: Source): Self;
}

/// The generator of the values of `T`.
pub function any[T: Arbitrary + cmp.Debug](): Gen[T] {
  gen((s: Source): T => T.arbitrary(s), (v: T): string => v.to_debug())
}

/// A value of `T`, for a type that implements `Arbitrary` by hand.
pub function draw[T: Arbitrary](s: Source): T {
  T.arbitrary(s)
}

// The number of choices after which an enum takes its simplest variant.
const __LARGE: i32 = 200;

/// The variant of an enum of `n` variants, where `simplest` has no part of
/// the type of the enum.
pub function (s: Source) variant(n: i32, simplest: i32): i32 {
  if s.taken.get().len() > __LARGE {
    return simplest;
  }
  (s.below(n) + simplest) % n
}

impl Arbitrary for i32 {
  function arbitrary(s: Source): i32 {
    i32s().value(s)
  }
}

impl Arbitrary for i64 {
  function arbitrary(s: Source): i64 {
    i64s().value(s)
  }
}

impl Arbitrary for u8 {
  function arbitrary(s: Source): u8 {
    u8s().value(s)
  }
}

impl Arbitrary for u32 {
  function arbitrary(s: Source): u32 {
    u32s().value(s)
  }
}

impl Arbitrary for u64 {
  function arbitrary(s: Source): u64 {
    u64s().value(s)
  }
}

impl Arbitrary for f64 {
  function arbitrary(s: Source): f64 {
    f64s().value(s)
  }
}

impl Arbitrary for bool {
  function arbitrary(s: Source): bool {
    bools().value(s)
  }
}

impl Arbitrary for string {
  function arbitrary(s: Source): string {
    strings(32).value(s)
  }
}

impl[T: Arbitrary] Arbitrary for T[] {
  function arbitrary(s: Source): T[] {
    __array_of((s: Source): T => T.arbitrary(s), s, 0, 32)
  }
}

impl[T: Arbitrary] Arbitrary for Option[T] {
  function arbitrary(s: Source): Option[T] {
    if s.below(4) == 0 {
      return None;
    }
    Some(T.arbitrary(s))
  }
}

impl Arbitrary for u16 {
  function arbitrary(s: Source): u16 {
    s.choose(65535 as u64) as u16
  }
}

impl Arbitrary for i16 {
  function arbitrary(s: Source): i16 {
    __i64_in(s, -(32768 as i64), 32767 as i64) as i16
  }
}

impl[T: Arbitrary, E: Arbitrary] Arbitrary for Result[T, E] {
  function arbitrary(s: Source): Result[T, E] {
    if s.below(4) == 3 {
      return Err(E.arbitrary(s));
    }
    Ok(T.arbitrary(s))
  }
}

impl[A: Arbitrary, B: Arbitrary] Arbitrary for (A, B) {
  function arbitrary(s: Source): (A, B) {
    let x = A.arbitrary(s);
    let y = B.arbitrary(s);
    (x, y)
  }
}

impl[A: Arbitrary, B: Arbitrary, C: Arbitrary] Arbitrary for (A, B, C) {
  function arbitrary(s: Source): (A, B, C) {
    let x = A.arbitrary(s);
    let y = B.arbitrary(s);
    let z = C.arbitrary(s);
    (x, y, z)
  }
}

impl[A: Arbitrary, B: Arbitrary, C: Arbitrary, D: Arbitrary] Arbitrary for (A, B, C, D) {
  function arbitrary(s: Source): (A, B, C, D) {
    let x = A.arbitrary(s);
    let y = B.arbitrary(s);
    let z = C.arbitrary(s);
    let w = D.arbitrary(s);
    (x, y, z, w)
  }
}
```

### The shrink

The check compares two sequences by their length and then by their numbers. A candidate must be smaller in this order, so the shrink always ends.

The shrink has three passes. The first pass removes runs of choices. The second pass sets runs of choices to zero. The third pass makes each choice smaller with a binary search. The passes run again until none of them changes the sequence, or until the limit of runs.

```fern
<<shrink>>=
struct __Failure { choices: u64[], message: string, shown: string }

struct __Shrink { best: __Failure, left: i32, steps: i32 }

// Whether `a` is before `b`: it is shorter, or as long with a smaller number first.
function __smaller(a: u64[], b: u64[]): bool {
  if a.len() != b.len() {
    return a.len() < b.len();
  }
  for i in 0..a.len() {
    if a[i] != b[i] {
      return a[i] < b[i];
    }
  }
  false
}

// The failure of the property on the value of the source, or None when the
// property passes or the source refused the value.
function __failure[T](g: Gen[T], s: Source, body: (T) => test.TestOutcome): Option[__Failure] {
  let v = g.value(s);
  if s.refused.get() {
    return None;
  }
  match body(v) {
    Fail(message) => Some(__Failure { choices: s.taken.get(), message: message, shown: g.text(v) }),
    Pass => None,
  }
}

function __try[T](st: __Shrink, g: Gen[T], choices: u64[], body: (T) => test.TestOutcome): (__Shrink, bool) {
  if st.left <= 0 || !__smaller(choices, st.best.choices) {
    return (st, false);
  }
  let left = st.left - 1;
  match __failure(g, __replay(choices), body) {
    Some(f) => {
      if __smaller(f.choices, st.best.choices) {
        return (__Shrink { best: f, left: left, steps: st.steps + 1 }, true);
      }
    },
    None => {}
  }
  return (__Shrink { ...st, left: left }, false);
}

function __without(xs: u64[], at: i32, n: i32): u64[] {
  xs.take(at).concat(xs.drop(at + n))
}

function __zeroed(xs: u64[], at: i32, n: i32): u64[] {
  let i = at;
  while i < at + n {
    xs = xs.with(i, 0 as u64);
    i += 1;
  }
  xs
}

// Tries `edit` on each run of 8 choices to 1 choice, from the end.
function __runs[T](st: __Shrink, g: Gen[T], body: (T) => test.TestOutcome, edit: (u64[], i32, i32) => u64[]): __Shrink {
  let n = 8;
  while n > 0 {
    let at = st.best.choices.len() - n;
    while at >= 0 {
      if at + n <= st.best.choices.len() {
        let (after, _) = __try(st, g, edit(st.best.choices, at, n), body);
        st = after;
      }
      at -= 1;
    }
    n -= 1;
  }
  st
}

// Finds the smallest number for each choice. `low` passes and the number of
// the best sequence fails.
function __lower[T](st: __Shrink, g: Gen[T], body: (T) => test.TestOutcome): __Shrink {
  let at = 0;
  while at < st.best.choices.len() {
    let low = 0 as u64;
    while at < st.best.choices.len() && st.best.choices[at] > low && st.left > 0 {
      let high = st.best.choices[at];
      let middle = low + (high - low) / (2 as u64);
      let (after, ok) = __try(st, g, st.best.choices.with(at, middle), body);
      st = after;
      if !ok {
        low = middle + 1 as u64;
      }
    }
    at += 1;
  }
  st
}

function __shrink[T](first: __Failure, limit: i32, g: Gen[T], body: (T) => test.TestOutcome): __Shrink {
  let st = __Shrink { best: first, left: limit, steps: 0 };
  let before = -1;
  while st.steps != before && st.left > 0 {
    before = st.steps;
    st = __runs(st, g, body, __without);
    st = __runs(st, g, body, __zeroed);
    st = __lower(st, g, body);
  }
  st
}
```

### The check

Each value has its own seed. So the message of a failure gives the seed of one value, and a check with that seed fails on its first value.

```fern
<<check>>=
/// How a check runs. `values` is the count of values that the property must
/// pass. `shrinks` is the limit of runs that make a failure smaller.
pub struct Config { seed: i64, values: i32, shrinks: i32 }

/// 100 values from a constant seed, and 2000 runs for a failure.
pub function config(): Config {
  Config { seed: 1 as i64, values: 100, shrinks: 2000 }
}

/// Tests `body` with values of `g`.
pub function check[T](opts: Config, g: Gen[T], body: (T) => test.TestOutcome): test.TestOutcome {
  if opts.values <= 0 {
    return test.fail("prop.check: values must be > 0, got " + opts.values.to_string());
  }
  let passed = 0;
  let refused = 0;
  let seed = opts.seed;
  while passed < opts.values {
    let s = __random(seed);
    match __failure(g, s, body) {
      Some(first) => {
        let st = __shrink(first, opts.shrinks, g, body);
        return test.fail(__report(first, st, seed, passed));
      },
      None => {}
    }
    if s.refused.get() {
      refused += 1;
      if refused > opts.values * 10 {
        return test.fail("prop.check: the generator refused " + refused.to_string() + " values and gave " + passed.to_string()
          + ", so the property has no test; make a generator that needs no filter");
      }
    } else {
      passed += 1;
    }
    seed += 1 as i64;
  }
  test.pass()
}

function __report(first: __Failure, st: __Shrink, seed: i64, passed: i32): string {
  let text = st.best.message + "\n  value  " + st.best.shown;
  if st.steps > 0 {
    text += "\n  before the shrink  " + first.shown;
  }
  text + "\n  seed " + seed.to_string() + ", after " + passed.to_string() + " values that pass"
}

/// Adds the test `name`, which checks `body` with the default configuration.
pub function (r: test.TestRunner) property[T](name: string, g: Gen[T], body: (T) => test.TestOutcome): test.TestRunner {
  r.it(name, (): test.TestOutcome => check(config(), g, body))
}
```
