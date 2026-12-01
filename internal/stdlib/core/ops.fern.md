# Operator traits

This module defines the traits behind the arithmetic and bit operators.

## Model

Each binary operator has one trait with one method of the same name. `+`, `-`, `*`, `/` and `%` use `Add`, `Sub`, `Mul`, `Div` and `Rem`. `&`, `|`, `^`, `<<` and `>>` use `BitAnd`, `BitOr`, `BitXor`, `Shl` and `Shr`. Unary `-` uses `Neg`. `Zero` and `One` supply the identity values, and `Num` combines the four arithmetic traits.

## Contracts

A trait bound selects the operators available to a generic function. It does not change the overflow or precision rules of the concrete number type. The integer types implement every trait. The float and vector types implement the arithmetic traits and `Neg`, but not `Rem` or the bit traits.

## Executable example

```fern test name=core-ops-example
import "core/ops";

struct Mod7 { v: i32 }

impl ops.Add for Mod7 {
  function (self: Mod7) add(o: Mod7): Mod7 { return Mod7 { v: (self.v + o.v) % 7 }; }
}

impl ops.Rem for Mod7 {
  function (self: Mod7) rem(o: Mod7): Mod7 { return Mod7 { v: self.v % o.v }; }
}

function wrap[T: ops.Rem](a: T, m: T): T {
  return a % m;
}

function main(): i32 {
  let s = Mod7 { v: 5 } + Mod7 { v: 4 };
  if (s.v != 2) { return 1; }
  if ((Mod7 { v: 6 } % Mod7 { v: 4 }).v != 2) { return 2; }
  if (wrap(17, 5) != 2 || (12 & 10) != 8) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<operator traits>>

<<impls for i32>>

<<impls for i64>>

<<impls for f64>>

<<impls for f32>>

<<impls for f64x2>>

<<impls for f32x4>>

<<impls for u32>>

<<impls for u64>>

<<impls for u8>>

<<impls for usize>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module defines the traits behind the arithmetic and bit operators.
```

### `operator traits`

```fern
<<operator traits>>=
pub trait Add {
  function (self: Self) add(o: Self): Self;
}

pub trait Sub {
  function (self: Self) sub(o: Self): Self;
}

pub trait Mul {
  function (self: Self) mul(o: Self): Self;
}

pub trait Div {
  function (self: Self) div(o: Self): Self;
}

pub trait Rem {
  function (self: Self) rem(o: Self): Self;
}

pub trait Neg {
  function (self: Self) neg(): Self;
}

pub trait BitAnd {
  function (self: Self) bitand(o: Self): Self;
}

pub trait BitOr {
  function (self: Self) bitor(o: Self): Self;
}

pub trait BitXor {
  function (self: Self) bitxor(o: Self): Self;
}

pub trait Shl {
  function (self: Self) shl(o: Self): Self;
}

pub trait Shr {
  function (self: Self) shr(o: Self): Self;
}

pub trait Zero {
  function zero(): Self;
}

pub trait One {
  function one(): Self;
}

// The greatest common divisor and least common multiple of two integers.
pub trait Gcd {
  function (self: Self) gcd(o: Self): Self;
  function (self: Self) lcm(o: Self): Self;
}

pub trait Num: Add + Sub + Mul + Div {}
```

### `impls for i32`

```fern
<<impls for i32>>=
impl Add for i32 {
  function (self: i32) add(o: i32): i32 {
    return self + o;
  }
}

impl Sub for i32 {
  function (self: i32) sub(o: i32): i32 {
    return self - o;
  }
}

impl Mul for i32 {
  function (self: i32) mul(o: i32): i32 {
    return self * o;
  }
}

impl Div for i32 {
  function (self: i32) div(o: i32): i32 {
    return self / o;
  }
}

impl Neg for i32 {
  function (self: i32) neg(): i32 {
    return -self;
  }
}

impl Zero for i32 {
  function zero(): i32 {
    return 0;
  }
}

impl One for i32 {
  function one(): i32 {
    return 1;
  }
}

impl Rem for i32 {
  function (self: i32) rem(o: i32): i32 {
    return self % o;
  }
}

impl BitAnd for i32 {
  function (self: i32) bitand(o: i32): i32 {
    return self & o;
  }
}

impl BitOr for i32 {
  function (self: i32) bitor(o: i32): i32 {
    return self | o;
  }
}

impl BitXor for i32 {
  function (self: i32) bitxor(o: i32): i32 {
    return self ^ o;
  }
}

impl Shl for i32 {
  function (self: i32) shl(o: i32): i32 {
    return self << o;
  }
}

impl Shr for i32 {
  function (self: i32) shr(o: i32): i32 {
    return self >> o;
  }
}

impl Num for i32 {}
```

### `impls for i64`

```fern
<<impls for i64>>=
impl Add for i64 {
  function (self: i64) add(o: i64): i64 {
    return self + o;
  }
}

impl Sub for i64 {
  function (self: i64) sub(o: i64): i64 {
    return self - o;
  }
}

impl Mul for i64 {
  function (self: i64) mul(o: i64): i64 {
    return self * o;
  }
}

impl Div for i64 {
  function (self: i64) div(o: i64): i64 {
    return self / o;
  }
}

impl Neg for i64 {
  function (self: i64) neg(): i64 {
    return -self;
  }
}

impl Zero for i64 {
  function zero(): i64 {
    return 0;
  }
}

impl One for i64 {
  function one(): i64 {
    return 1;
  }
}

impl Rem for i64 {
  function (self: i64) rem(o: i64): i64 {
    return self % o;
  }
}

impl BitAnd for i64 {
  function (self: i64) bitand(o: i64): i64 {
    return self & o;
  }
}

impl BitOr for i64 {
  function (self: i64) bitor(o: i64): i64 {
    return self | o;
  }
}

impl BitXor for i64 {
  function (self: i64) bitxor(o: i64): i64 {
    return self ^ o;
  }
}

impl Shl for i64 {
  function (self: i64) shl(o: i64): i64 {
    return self << o;
  }
}

impl Shr for i64 {
  function (self: i64) shr(o: i64): i64 {
    return self >> o;
  }
}

impl Num for i64 {}
```

### `impls for f64`

```fern
<<impls for f64>>=
impl Add for f64 {
  function (self: f64) add(o: f64): f64 {
    return self + o;
  }
}

impl Sub for f64 {
  function (self: f64) sub(o: f64): f64 {
    return self - o;
  }
}

impl Mul for f64 {
  function (self: f64) mul(o: f64): f64 {
    return self * o;
  }
}

impl Div for f64 {
  function (self: f64) div(o: f64): f64 {
    return self / o;
  }
}

impl Neg for f64 {
  function (self: f64) neg(): f64 {
    return -self;
  }
}

impl Zero for f64 {
  function zero(): f64 {
    return 0.0;
  }
}

impl One for f64 {
  function one(): f64 {
    return 1.0;
  }
}

impl Num for f64 {}
```

### `impls for f32`

```fern
<<impls for f32>>=
impl Add for f32 {
  function (self: f32) add(o: f32): f32 {
    return self + o;
  }
}

impl Sub for f32 {
  function (self: f32) sub(o: f32): f32 {
    return self - o;
  }
}

impl Mul for f32 {
  function (self: f32) mul(o: f32): f32 {
    return self * o;
  }
}

impl Div for f32 {
  function (self: f32) div(o: f32): f32 {
    return self / o;
  }
}

impl Neg for f32 {
  function (self: f32) neg(): f32 {
    return -self;
  }
}

impl Zero for f32 {
  function zero(): f32 {
    return 0.0;
  }
}

impl One for f32 {
  function one(): f32 {
    return 1.0;
  }
}

impl Num for f32 {}
```

### `impls for f64x2`

```fern
<<impls for f64x2>>=
impl Add for f64x2 {
  function (self: f64x2) add(o: f64x2): f64x2 {
    return self + o;
  }
}

impl Sub for f64x2 {
  function (self: f64x2) sub(o: f64x2): f64x2 {
    return self - o;
  }
}

impl Mul for f64x2 {
  function (self: f64x2) mul(o: f64x2): f64x2 {
    return self * o;
  }
}

impl Div for f64x2 {
  function (self: f64x2) div(o: f64x2): f64x2 {
    return self / o;
  }
}

impl Neg for f64x2 {
  function (self: f64x2) neg(): f64x2 {
    return -self;
  }
}

impl Zero for f64x2 {
  function zero(): f64x2 {
    return __f64x2_splat(0.0);
  }
}

impl One for f64x2 {
  function one(): f64x2 {
    return __f64x2_splat(1.0);
  }
}

impl Num for f64x2 {}
```

### `impls for f32x4`

```fern
<<impls for f32x4>>=
impl Add for f32x4 {
  function (self: f32x4) add(o: f32x4): f32x4 {
    return self + o;
  }
}

impl Sub for f32x4 {
  function (self: f32x4) sub(o: f32x4): f32x4 {
    return self - o;
  }
}

impl Mul for f32x4 {
  function (self: f32x4) mul(o: f32x4): f32x4 {
    return self * o;
  }
}

impl Div for f32x4 {
  function (self: f32x4) div(o: f32x4): f32x4 {
    return self / o;
  }
}

impl Neg for f32x4 {
  function (self: f32x4) neg(): f32x4 {
    return -self;
  }
}

impl Zero for f32x4 {
  function zero(): f32x4 {
    return __f32x4_splat(0.0);
  }
}

impl One for f32x4 {
  function one(): f32x4 {
    return __f32x4_splat(1.0);
  }
}

impl Num for f32x4 {}
```

### `impls for u32`

```fern
<<impls for u32>>=
impl Add for u32 {
  function (self: u32) add(o: u32): u32 {
    return self + o;
  }
}

impl Sub for u32 {
  function (self: u32) sub(o: u32): u32 {
    return self - o;
  }
}

impl Mul for u32 {
  function (self: u32) mul(o: u32): u32 {
    return self * o;
  }
}

impl Div for u32 {
  function (self: u32) div(o: u32): u32 {
    return self / o;
  }
}

impl Zero for u32 {
  function zero(): u32 {
    return 0;
  }
}

impl One for u32 {
  function one(): u32 {
    return 1;
  }
}

impl Rem for u32 {
  function (self: u32) rem(o: u32): u32 {
    return self % o;
  }
}

impl BitAnd for u32 {
  function (self: u32) bitand(o: u32): u32 {
    return self & o;
  }
}

impl BitOr for u32 {
  function (self: u32) bitor(o: u32): u32 {
    return self | o;
  }
}

impl BitXor for u32 {
  function (self: u32) bitxor(o: u32): u32 {
    return self ^ o;
  }
}

impl Shl for u32 {
  function (self: u32) shl(o: u32): u32 {
    return self << o;
  }
}

impl Shr for u32 {
  function (self: u32) shr(o: u32): u32 {
    return self >> o;
  }
}

impl Num for u32 {}
```

### `impls for u64`

```fern
<<impls for u64>>=
impl Add for u64 {
  function (self: u64) add(o: u64): u64 {
    return self + o;
  }
}

impl Sub for u64 {
  function (self: u64) sub(o: u64): u64 {
    return self - o;
  }
}

impl Mul for u64 {
  function (self: u64) mul(o: u64): u64 {
    return self * o;
  }
}

impl Div for u64 {
  function (self: u64) div(o: u64): u64 {
    return self / o;
  }
}

impl Zero for u64 {
  function zero(): u64 {
    return 0;
  }
}

impl One for u64 {
  function one(): u64 {
    return 1;
  }
}

impl Rem for u64 {
  function (self: u64) rem(o: u64): u64 {
    return self % o;
  }
}

impl BitAnd for u64 {
  function (self: u64) bitand(o: u64): u64 {
    return self & o;
  }
}

impl BitOr for u64 {
  function (self: u64) bitor(o: u64): u64 {
    return self | o;
  }
}

impl BitXor for u64 {
  function (self: u64) bitxor(o: u64): u64 {
    return self ^ o;
  }
}

impl Shl for u64 {
  function (self: u64) shl(o: u64): u64 {
    return self << o;
  }
}

impl Shr for u64 {
  function (self: u64) shr(o: u64): u64 {
    return self >> o;
  }
}

impl Num for u64 {}
```

### `impls for u8`

```fern
<<impls for u8>>=
impl Add for u8 {
  function (self: u8) add(o: u8): u8 {
    return self + o;
  }
}

impl Sub for u8 {
  function (self: u8) sub(o: u8): u8 {
    return self - o;
  }
}

impl Mul for u8 {
  function (self: u8) mul(o: u8): u8 {
    return self * o;
  }
}

impl Div for u8 {
  function (self: u8) div(o: u8): u8 {
    return self / o;
  }
}

impl Zero for u8 {
  function zero(): u8 {
    return 0 as u8;
  }
}

impl One for u8 {
  function one(): u8 {
    return 1 as u8;
  }
}

impl Rem for u8 {
  function (self: u8) rem(o: u8): u8 {
    return self % o;
  }
}

impl BitAnd for u8 {
  function (self: u8) bitand(o: u8): u8 {
    return self & o;
  }
}

impl BitOr for u8 {
  function (self: u8) bitor(o: u8): u8 {
    return self | o;
  }
}

impl BitXor for u8 {
  function (self: u8) bitxor(o: u8): u8 {
    return self ^ o;
  }
}

impl Shl for u8 {
  function (self: u8) shl(o: u8): u8 {
    return self << o;
  }
}

impl Shr for u8 {
  function (self: u8) shr(o: u8): u8 {
    return self >> o;
  }
}

impl Num for u8 {}
```

### `impls for usize`

```fern
<<impls for usize>>=
impl Add for usize {
  function (self: usize) add(o: usize): usize {
    return self + o;
  }
}

impl Sub for usize {
  function (self: usize) sub(o: usize): usize {
    return self - o;
  }
}

impl Mul for usize {
  function (self: usize) mul(o: usize): usize {
    return self * o;
  }
}

impl Div for usize {
  function (self: usize) div(o: usize): usize {
    return self / o;
  }
}

impl Zero for usize {
  function zero(): usize {
    return 0 as usize;
  }
}

impl One for usize {
  function one(): usize {
    return 1 as usize;
  }
}

impl Rem for usize {
  function (self: usize) rem(o: usize): usize {
    return self % o;
  }
}

impl BitAnd for usize {
  function (self: usize) bitand(o: usize): usize {
    return self & o;
  }
}

impl BitOr for usize {
  function (self: usize) bitor(o: usize): usize {
    return self | o;
  }
}

impl BitXor for usize {
  function (self: usize) bitxor(o: usize): usize {
    return self ^ o;
  }
}

impl Shl for usize {
  function (self: usize) shl(o: usize): usize {
    return self << o;
  }
}

impl Shr for usize {
  function (self: usize) shr(o: usize): usize {
    return self >> o;
  }
}

impl Num for usize {}

function __abs_i32(x: i32): i32 {
  if (x < 0) {
    return 0 - x;
  }
  return x;
}

function __abs_i64(x: i64): i64 {
  if (x < 0 as i64) {
    return 0 as i64 - x;
  }
  return x;
}

impl Gcd for i32 {
  function (self: i32) gcd(other: i32): i32 {
    let a = __abs_i32(self);
    let b = __abs_i32(other);
    while (b != 0) {
      let t = b;
      b = a % b;
      a = t;
    }
    return a;
  }

  function (self: i32) lcm(other: i32): i32 {
    if (self == 0 || other == 0) {
      return 0;
    }
    let g = self.gcd(other);
    return __abs_i32(self / g) * __abs_i32(other);
  }
}

impl Gcd for i64 {
  function (self: i64) gcd(other: i64): i64 {
    let a = __abs_i64(self);
    let b = __abs_i64(other);
    while (b != 0 as i64) {
      let t = b;
      b = a % b;
      a = t;
    }
    return a;
  }

  function (self: i64) lcm(other: i64): i64 {
    if (self == 0 as i64 || other == 0 as i64) {
      return 0 as i64;
    }
    let g = self.gcd(other);
    return __abs_i64(self / g) * __abs_i64(other);
  }
}

impl Gcd for u32 {
  function (self: u32) gcd(other: u32): u32 {
    let a = self;
    let b = other;
    while (b != 0 as u32) {
      let t = b;
      b = a % b;
      a = t;
    }
    return a;
  }

  function (self: u32) lcm(other: u32): u32 {
    if (self == 0 as u32 || other == 0 as u32) {
      return 0 as u32;
    }
    return self / self.gcd(other) * other;
  }
}

impl Gcd for u64 {
  function (self: u64) gcd(other: u64): u64 {
    let a = self;
    let b = other;
    while (b != 0 as u64) {
      let t = b;
      b = a % b;
      a = t;
    }
    return a;
  }

  function (self: u64) lcm(other: u64): u64 {
    if (self == 0 as u64 || other == 0 as u64) {
      return 0 as u64;
    }
    return self / self.gcd(other) * other;
  }
}
```
