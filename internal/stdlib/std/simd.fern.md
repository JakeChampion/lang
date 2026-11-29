# Generic scalar and vector kernels

This module evaluates numeric kernels with scalar or SIMD operations.

## Model

Lane traits express numeric operations for scalar and SIMD types. Dual numbers retain a value and derivative, while double-double values retain high and low components.

## Contracts

Generic kernels use the lane trait contract. Approximation accuracy and exceptional-value behavior still depend on the selected operation and concrete lane type.

## Executable example

```fern test name=std-simd-example
import "std/simd";

function main(): i32 {
  let text: u8[] = [97u8, 44u8, 98u8, 44u8, 99u8, 100u8, 101u8, 102u8, 103u8, 104u8, 105u8, 106u8, 107u8, 108u8, 109u8, 44u8];
  // One bit for each of the 16 bytes that is a comma.
  let commas = simd.bitmask_u8x16(simd.eq_u8x16(simd.load_u8x16(text, 0), simd.splat_u8x16(44u8)));
  if (commas != (1 << 1 | 1 << 3 | 1 << 15)) { return 1; }
  let capped = simd.min_u8x16(simd.load_u8x16(text, 0), simd.splat_u8x16(100u8));
  let out = simd.with_u8x16(text, 0, capped);
  if (out[0] != 97u8 || out[6] != 100u8 || out[14] != 100u8) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<packed float memory>>

<<lane permutations>>

<<byte lanes>>
<<integer lanes>>
<<64-bit lanes>>
<<lane shapes>>

<<dependencies 2>>

<<3 pub trait Lanes: ops.Num + ops.Neg>>

<<4 function pow2_f64(k: f64): f64>>

<<5 impl Lanes for f32>>

<<6 impl Lanes for f32x4>>

<<impl[const N: i32, T] Math for Vec[N, T]>>

<<7 pub function eq[T: Lanes](a: T, b: T): T>>

<<8 pub struct Dual[T]>>

<<9 pub function seed[T: Lanes](x: f64): Dual[T]>>

<<10 impl[T: Lanes] ops.Add for Dual[T]>>

<<11 pub function dd[T: Lanes](hi: T, lo: T): DoubleDouble[T]>>

<<12 function two_sum[T: Lanes](a: T, b: T): DoubleDouble[T]>>

<<13 impl[T: Lanes] ops.Add for DoubleDouble[T]>>

<<14 pub function dd_of[T: Lanes](x: T): DoubleDouble[T]>>

<<15 function dd_select[T: Lanes](m: T, a: DoubleDouble[T], b: DoubleDouble[T]): DoubleDouble[T]>>

<<16 impl[T: Lanes] Lanes for DoubleDouble[T]>>

<<17 function dd_ln2[T: Lanes](): DoubleDouble[T]>>

<<18 struct Reduced[T]>>

<<19 function dd_quadrant[T: Lanes](x: DoubleDouble[T]): Reduced[T]>>

<<20 impl[T: Math] Math for DoubleDouble[T]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module evaluates numeric kernels with scalar or SIMD operations.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/ops";
import "std/f32";
import "std/f64";
```

### `3 pub trait Lanes: ops.Num + ops.Neg`

```fern
<<3 pub trait Lanes: ops.Num + ops.Neg>>=
pub trait Lanes: ops.Num + ops.Neg {
  const LANES: i32;
  const SPLIT: f64;
  function splat(x: f64): Self;
  function lane(self: Self, i: i32): f64;
  function with_lane(self: Self, i: i32, x: f64): Self;
  function mul_add(self: Self, b: Self, c: Self): Self;
  function sqrt(self: Self): Self;
  function abs(self: Self): Self;
  function floor(self: Self): Self;
  function round(self: Self): Self;
  function min(self: Self, o: Self): Self;
  function max(self: Self, o: Self): Self;
  function lt(self: Self, o: Self): Self;
  function ne(self: Self, o: Self): Self;
  function select(m: Self, a: Self, b: Self): Self;
  function ldexp(self: Self, k: Self): Self;
}

pub trait Math: Lanes {
  function exp(self: Self): Self;
  function log(self: Self): Self;
  function sin(self: Self): Self;
  function cos(self: Self): Self;
  function tan(self: Self): Self;
  function tanh(self: Self): Self;
  function atan(self: Self): Self;
  function expm1(self: Self): Self;
  function log1p(self: Self): Self;
  function pow(self: Self, y: Self): Self;
}

impl Lanes for f64 {
  const LANES: i32 = 1;
  const SPLIT: f64 = 134217729.0;
  function splat(x: f64): f64 {
    return x;
  }
  function lane(self: f64, i: i32): f64 {
    return self;
  }
  function with_lane(self: f64, i: i32, x: f64): f64 {
    return x;
  }
  function lt(self: f64, o: f64): f64 {
    if (self < o) {
      return 1.0;
    }
    return 0.0;
  }
  function ne(self: f64, o: f64): f64 {
    if (self != o) {
      return 1.0;
    }
    return 0.0;
  }
  function select(m: f64, a: f64, b: f64): f64 {
    if (m != 0.0) {
      return a;
    }
    return b;
  }
  function ldexp(self: f64, k: f64): f64 {
    return self * pow2_f64(k);
  }
}

impl Math for f64 {}
```

### `4 function pow2_f64(k: f64): f64`

```fern
<<4 function pow2_f64(k: f64): f64>>=
function pow2_f64(k: f64): f64 {
  let kk = k as i64;
  if (kk > 2046) {
    kk = 2046;
  }
  if (kk < -2044) {
    kk = -2044;
  }
  let k1 = kk >> 1;
  return f64_from_bits(k1 + 1023 << 52) * f64_from_bits(kk - k1 + 1023 << 52);
}
```

### `5 impl Lanes for f32`

```fern
<<5 impl Lanes for f32>>=
impl Lanes for f32 {
  const LANES: i32 = 1;
  const SPLIT: f64 = 4097.0;
  function splat(x: f64): f32 {
    return x as f32;
  }
  function lane(self: f32, i: i32): f64 {
    return self as f64;
  }
  function with_lane(self: f32, i: i32, x: f64): f32 {
    return x as f32;
  }
  function lt(self: f32, o: f32): f32 {
    if (self < o) {
      return 1.0;
    }
    return 0.0;
  }
  function ne(self: f32, o: f32): f32 {
    if (self != o) {
      return 1.0;
    }
    return 0.0;
  }
  function select(m: f32, a: f32, b: f32): f32 {
    if (m != 0.0) {
      return a;
    }
    return b;
  }
  function ldexp(self: f32, k: f32): f32 {
    return (self as f64 * pow2_f64(k as f64)) as f32;
  }
}

impl Math for f32 {}

impl Lanes for f64x2 {
  const LANES: i32 = 2;
  const SPLIT: f64 = 134217729.0;
  function splat(x: f64): f64x2 {
    return __f64x2_splat(x);
  }
  @inline
  function lane(self: f64x2, i: i32): f64 {
    if (i == 0) {
      return __f64x2_lane(self, 0);
    }
    return __f64x2_lane(self, 1);
  }
  @inline
  function with_lane(self: f64x2, i: i32, x: f64): f64x2 {
    if (i == 0) {
      return __f64x2_of(x, __f64x2_lane(self, 1));
    }
    return __f64x2_of(__f64x2_lane(self, 0), x);
  }
  function mul_add(self: f64x2, b: f64x2, c: f64x2): f64x2 {
    return __f64x2_mul_add(self, b, c);
  }
  function sqrt(self: f64x2): f64x2 {
    return __f64x2_sqrt(self);
  }
  function abs(self: f64x2): f64x2 {
    return __f64x2_abs(self);
  }
  function floor(self: f64x2): f64x2 {
    return __f64x2_floor(self);
  }
  function round(self: f64x2): f64x2 {
    return __f64x2_round(self);
  }
  function min(self: f64x2, o: f64x2): f64x2 {
    return __f64x2_min(self, o);
  }
  function max(self: f64x2, o: f64x2): f64x2 {
    return __f64x2_max(self, o);
  }
  function lt(self: f64x2, o: f64x2): f64x2 {
    return __f64x2_select(__f64x2_splat(1.0), __f64x2_splat(0.0), __f64x2_lt(self, o));
  }
  function ne(self: f64x2, o: f64x2): f64x2 {
    return __f64x2_select(__f64x2_splat(1.0), __f64x2_splat(0.0), __f64x2_ne(self, o));
  }
  function select(m: f64x2, a: f64x2, b: f64x2): f64x2 {
    return __f64x2_select(a, b, __f64x2_ne(m, __f64x2_splat(0.0)));
  }
  function ldexp(self: f64x2, k: f64x2): f64x2 {
    return __f64x2_of(__f64x2_lane(self, 0) * pow2_f64(__f64x2_lane(k, 0)), __f64x2_lane(self, 1) * pow2_f64(__f64x2_lane(k, 1)));
  }
}
```

### `6 impl Lanes for f32x4`

```fern
<<6 impl Lanes for f32x4>>=
impl Lanes for f32x4 {
  const LANES: i32 = 4;
  const SPLIT: f64 = 4097.0;
  function splat(x: f64): f32x4 {
    return __f32x4_splat(x as f32);
  }
  @inline
  function lane(self: f32x4, i: i32): f64 {
    if (i == 0) {
      return __f32x4_lane(self, 0) as f64;
    }
    if (i == 1) {
      return __f32x4_lane(self, 1) as f64;
    }
    if (i == 2) {
      return __f32x4_lane(self, 2) as f64;
    }
    return __f32x4_lane(self, 3) as f64;
  }
  @inline
  function with_lane(self: f32x4, i: i32, x: f64): f32x4 {
    let a = __f32x4_lane(self, 0);
    let b = __f32x4_lane(self, 1);
    let c = __f32x4_lane(self, 2);
    let d = __f32x4_lane(self, 3);
    if (i == 0) {
      return __f32x4_of(x as f32, b, c, d);
    }
    if (i == 1) {
      return __f32x4_of(a, x as f32, c, d);
    }
    if (i == 2) {
      return __f32x4_of(a, b, x as f32, d);
    }
    return __f32x4_of(a, b, c, x as f32);
  }
  function mul_add(self: f32x4, b: f32x4, c: f32x4): f32x4 {
    return __f32x4_mul_add(self, b, c);
  }
  function sqrt(self: f32x4): f32x4 {
    return __f32x4_sqrt(self);
  }
  function abs(self: f32x4): f32x4 {
    return __f32x4_abs(self);
  }
  function floor(self: f32x4): f32x4 {
    return __f32x4_floor(self);
  }
  function round(self: f32x4): f32x4 {
    return __f32x4_round(self);
  }
  function min(self: f32x4, o: f32x4): f32x4 {
    return __f32x4_min(self, o);
  }
  function max(self: f32x4, o: f32x4): f32x4 {
    return __f32x4_max(self, o);
  }
  function lt(self: f32x4, o: f32x4): f32x4 {
    return __f32x4_select(__f32x4_splat(1.0), __f32x4_splat(0.0), __f32x4_lt(self, o));
  }
  function ne(self: f32x4, o: f32x4): f32x4 {
    return __f32x4_select(__f32x4_splat(1.0), __f32x4_splat(0.0), __f32x4_ne(self, o));
  }
  function select(m: f32x4, a: f32x4, b: f32x4): f32x4 {
    return __f32x4_select(a, b, __f32x4_ne(m, __f32x4_splat(0.0)));
  }
  function ldexp(self: f32x4, k: f32x4): f32x4 {
    return __f32x4_of((__f32x4_lane(self, 0) as f64 * pow2_f64(__f32x4_lane(k, 0) as f64)) as f32, (__f32x4_lane(self, 1) as f64 * pow2_f64(__f32x4_lane(k, 1) as f64)) as f32, (__f32x4_lane(self, 2) as f64 * pow2_f64(__f32x4_lane(k, 2) as f64)) as f32, (__f32x4_lane(self, 3) as f64 * pow2_f64(__f32x4_lane(k, 3) as f64)) as f32);
  }
}
```

### `impl[const N: i32, T] Math for Vec[N, T]`

Each method applies the scalar method to each lane. The loop has a constant trip count, so the compiler unrolls it and reads each lane directly.

```fern
<<impl[const N: i32, T] Math for Vec[N, T]>>=
impl[const N: i32, T] Math for Vec[N, T] {
  function exp(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).exp());
    }
    return out;
  }
  function log(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).log());
    }
    return out;
  }
  function sin(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).sin());
    }
    return out;
  }
  function cos(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).cos());
    }
    return out;
  }
  function tan(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).tan());
    }
    return out;
  }
  function tanh(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).tanh());
    }
    return out;
  }
  function atan(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).atan());
    }
    return out;
  }
  function expm1(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).expm1());
    }
    return out;
  }
  function log1p(self: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).log1p());
    }
    return out;
  }
  function pow(self: Vec[N, T], y: Vec[N, T]): Vec[N, T] {
    let out = self;
    for i in 0..N {
      out = out.with_lane(i, self.lane(i).pow(y.lane(i)));
    }
    return out;
  }
}
```

### `7 pub function eq[T: Lanes](a: T, b: T): T`

```fern
<<7 pub function eq[T: Lanes](a: T, b: T): T>>=
pub function eq[T: Lanes](a: T, b: T): T {
  return T.splat(1.0) - a.ne(b);
}

pub function horner[T: Lanes](x: T, c: f64[]): T {
  let acc = T.splat(c[c.len() - 1]);
  let i = c.len() - 2;
  while (i >= 0) {
    acc = acc.mul_add(x, T.splat(c[i]));
    i -= 1;
  }
  return acc;
}
```

### `8 pub struct Dual[T]`

```fern
<<8 pub struct Dual[T]>>=
pub struct Dual[T] { v: T, d: T }
```

### `9 pub function seed[T: Lanes](x: f64): Dual[T]`

```fern
<<9 pub function seed[T: Lanes](x: f64): Dual[T]>>=
pub function seed[T: Lanes](x: f64): Dual[T] {
  return Dual { v: T.splat(x), d: T.splat(1.0) };
}

pub function dual[T: Lanes](v: T, d: T): Dual[T] {
  return Dual { v: v, d: d };
}
```

### `10 impl[T: Lanes] ops.Add for Dual[T]`

```fern
<<10 impl[T: Lanes] ops.Add for Dual[T]>>=
impl[T: Lanes] ops.Add for Dual[T] {
  function add(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v + o.v, d: self.d + o.d };
  }
}

impl[T: Lanes] ops.Sub for Dual[T] {
  function sub(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v - o.v, d: self.d - o.d };
  }
}

impl[T: Lanes] ops.Mul for Dual[T] {
  function mul(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v * o.v, d: self.d * o.v + self.v * o.d };
  }
}

impl[T: Lanes] ops.Div for Dual[T] {
  function div(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v / o.v, d: (self.d * o.v - self.v * o.d) / (o.v * o.v) };
  }
}

impl[T: Lanes] ops.Neg for Dual[T] {
  function neg(self: Dual[T]): Dual[T] {
    return Dual { v: -self.v, d: -self.d };
  }
}

impl[T: Lanes] ops.Num for Dual[T] {}

impl[T: Lanes] Lanes for Dual[T] {
  const LANES: i32 = T.LANES;
  const SPLIT: f64 = T.SPLIT;
  function splat(x: f64): Dual[T] {
    return Dual { v: T.splat(x), d: T.splat(0.0) };
  }
  function lane(self: Dual[T], i: i32): f64 {
    return self.v.lane(i);
  }
  function with_lane(self: Dual[T], i: i32, x: f64): Dual[T] {
    return Dual { v: self.v.with_lane(i, x), d: self.d.with_lane(i, 0.0) };
  }
  function mul_add(self: Dual[T], b: Dual[T], c: Dual[T]): Dual[T] {
    return Dual { v: self.v.mul_add(b.v, c.v), d: self.d * b.v + self.v * b.d + c.d };
  }
  function sqrt(self: Dual[T]): Dual[T] {
    let r = self.v.sqrt();
    return Dual { v: r, d: self.d / (r + r) };
  }
  function abs(self: Dual[T]): Dual[T] {
    let neg = self.v.lt(T.splat(0.0));
    return Dual { v: self.v.abs(), d: T.select(neg, -self.d, self.d) };
  }
  function floor(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.floor(), d: T.splat(0.0) };
  }
  function round(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.round(), d: T.splat(0.0) };
  }
  function min(self: Dual[T], o: Dual[T]): Dual[T] {
    let m = o.v.lt(self.v);
    return Dual { v: T.select(m, o.v, self.v), d: T.select(m, o.d, self.d) };
  }
  function max(self: Dual[T], o: Dual[T]): Dual[T] {
    let m = self.v.lt(o.v);
    return Dual { v: T.select(m, o.v, self.v), d: T.select(m, o.d, self.d) };
  }
  function lt(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v.lt(o.v), d: T.splat(0.0) };
  }
  function ne(self: Dual[T], o: Dual[T]): Dual[T] {
    return Dual { v: self.v.ne(o.v), d: T.splat(0.0) };
  }
  function select(m: Dual[T], a: Dual[T], b: Dual[T]): Dual[T] {
    return Dual { v: T.select(m.v, a.v, b.v), d: T.select(m.v, a.d, b.d) };
  }
  function ldexp(self: Dual[T], k: Dual[T]): Dual[T] {
    return Dual { v: self.v.ldexp(k.v), d: self.d.ldexp(k.v) };
  }
}

impl[T: Math] Math for Dual[T] {
  function exp(self: Dual[T]): Dual[T] {
    let e = self.v.exp();
    return Dual { v: e, d: self.d * e };
  }
  function log(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.log(), d: self.d / self.v };
  }
  function sin(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.sin(), d: self.d * self.v.cos() };
  }
  function cos(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.cos(), d: -(self.d * self.v.sin()) };
  }
  function tan(self: Dual[T]): Dual[T] {
    let t = self.v.tan();
    return Dual { v: t, d: self.d * (T.splat(1.0) + t * t) };
  }
  function tanh(self: Dual[T]): Dual[T] {
    let t = self.v.tanh();
    return Dual { v: t, d: self.d * (T.splat(1.0) - t * t) };
  }
  function atan(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.atan(), d: self.d / (T.splat(1.0) + self.v * self.v) };
  }
  function expm1(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.expm1(), d: self.d * self.v.exp() };
  }
  function log1p(self: Dual[T]): Dual[T] {
    return Dual { v: self.v.log1p(), d: self.d / (T.splat(1.0) + self.v) };
  }
  function pow(self: Dual[T], y: Dual[T]): Dual[T] {
    let p = self.v.pow(y.v);
    return Dual { v: p, d: p * (y.d * self.v.log() + y.v * self.d / self.v) };
  }
}

pub struct DoubleDouble[T] { hi: T, lo: T }
```

### `11 pub function dd[T: Lanes](hi: T, lo: T): DoubleDouble[T]`

```fern
<<11 pub function dd[T: Lanes](hi: T, lo: T): DoubleDouble[T]>>=
pub function dd[T: Lanes](hi: T, lo: T): DoubleDouble[T] {
  return DoubleDouble { hi: hi, lo: lo };
}
```

### `12 function two_sum[T: Lanes](a: T, b: T): DoubleDouble[T]`

```fern
<<12 function two_sum[T: Lanes](a: T, b: T): DoubleDouble[T]>>=
function two_sum[T: Lanes](a: T, b: T): DoubleDouble[T] {
  let s = a + b;
  let bb = s - a;
  return DoubleDouble { hi: s, lo: a - (s - bb) + (b - bb) };
}

function quick_two_sum[T: Lanes](a: T, b: T): DoubleDouble[T] {
  let s = a + b;
  return DoubleDouble { hi: s, lo: b - (s - a) };
}

function split[T: Lanes](a: T): DoubleDouble[T] {
  let t = T.splat(T.SPLIT) * a;
  let hi = t - (t - a);
  return DoubleDouble { hi: hi, lo: a - hi };
}

function two_prod[T: Lanes](a: T, b: T): DoubleDouble[T] {
  let p = a * b;
  let sa = split(a);
  let sb = split(b);
  let e = sa.hi * sb.hi - p + sa.hi * sb.lo + sa.lo * sb.hi + sa.lo * sb.lo;
  return DoubleDouble { hi: p, lo: e };
}
```

### `13 impl[T: Lanes] ops.Add for DoubleDouble[T]`

```fern
<<13 impl[T: Lanes] ops.Add for DoubleDouble[T]>>=
impl[T: Lanes] ops.Add for DoubleDouble[T] {
  function add(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    let s = two_sum(self.hi, o.hi);
    let t = two_sum(self.lo, o.lo);
    let u = quick_two_sum(s.hi, s.lo + t.hi);
    return quick_two_sum(u.hi, u.lo + t.lo);
  }
}

impl[T: Lanes] ops.Sub for DoubleDouble[T] {
  function sub(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    return self + -o;
  }
}

impl[T: Lanes] ops.Mul for DoubleDouble[T] {
  function mul(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    let p = two_prod(self.hi, o.hi);
    return quick_two_sum(p.hi, p.lo + (self.hi * o.lo + self.lo * o.hi));
  }
}

impl[T: Lanes] ops.Div for DoubleDouble[T] {
  function div(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    let q1 = self.hi / o.hi;
    let r = self - o * dd_of(q1);
    let q2 = r.hi / o.hi;
    r = r - o * dd_of(q2);
    let q3 = r.hi / o.hi;
    let q = quick_two_sum(q1, q2);
    return q + dd_of(q3);
  }
}

impl[T: Lanes] ops.Neg for DoubleDouble[T] {
  function neg(self: DoubleDouble[T]): DoubleDouble[T] {
    return DoubleDouble { hi: -self.hi, lo: -self.lo };
  }
}

impl[T: Lanes] ops.Num for DoubleDouble[T] {}
```

### `14 pub function dd_of[T: Lanes](x: T): DoubleDouble[T]`

```fern
<<14 pub function dd_of[T: Lanes](x: T): DoubleDouble[T]>>=
pub function dd_of[T: Lanes](x: T): DoubleDouble[T] {
  return DoubleDouble { hi: x, lo: T.splat(0.0) };
}

pub function dd_splat[T: Lanes](x: f64): DoubleDouble[T] {
  return DoubleDouble { hi: T.splat(x), lo: T.splat(0.0) };
}

pub function dd_value[T: Lanes](x: DoubleDouble[T]): T {
  return x.hi + x.lo;
}
```

### `15 function dd_select[T: Lanes](m: T, a: DoubleDouble[T], b: DoubleDouble[T]): DoubleDouble[T]`

```fern
<<15 function dd_select[T: Lanes](m: T, a: DoubleDouble[T], b: DoubleDouble[T]): DoubleDouble[T]>>=
function dd_select[T: Lanes](m: T, a: DoubleDouble[T], b: DoubleDouble[T]): DoubleDouble[T] {
  return DoubleDouble { hi: T.select(m, a.hi, b.hi), lo: T.select(m, a.lo, b.lo) };
}
```

### `16 impl[T: Lanes] Lanes for DoubleDouble[T]`

```fern
<<16 impl[T: Lanes] Lanes for DoubleDouble[T]>>=
impl[T: Lanes] Lanes for DoubleDouble[T] {
  const LANES: i32 = T.LANES;
  const SPLIT: f64 = T.SPLIT;
  function splat(x: f64): DoubleDouble[T] {
    return DoubleDouble { hi: T.splat(x), lo: T.splat(0.0) };
  }
  function lane(self: DoubleDouble[T], i: i32): f64 {
    return self.hi.lane(i) + self.lo.lane(i);
  }
  function with_lane(self: DoubleDouble[T], i: i32, x: f64): DoubleDouble[T] {
    return DoubleDouble { hi: self.hi.with_lane(i, x), lo: self.lo.with_lane(i, 0.0) };
  }
  function mul_add(self: DoubleDouble[T], b: DoubleDouble[T], c: DoubleDouble[T]): DoubleDouble[T] {
    return self * b + c;
  }
  function sqrt(self: DoubleDouble[T]): DoubleDouble[T] {
    let x = self.hi.sqrt();
    let xd = dd_of(x);
    let r: DoubleDouble[T] = (self - xd * xd) / (xd + xd);
    let zero = self.hi.lt(T.splat(0.0)) + eq(self.hi, T.splat(0.0));
    let root = xd + r;
    return DoubleDouble { hi: T.select(zero, x, root.hi), lo: T.select(zero, T.splat(0.0), root.lo) };
  }
  function abs(self: DoubleDouble[T]): DoubleDouble[T] {
    let neg = self.hi.lt(T.splat(0.0));
    return DoubleDouble { hi: T.select(neg, -self.hi, self.hi), lo: T.select(neg, -self.lo, self.lo) };
  }
  function floor(self: DoubleDouble[T]): DoubleDouble[T] {
    let f = self.hi.floor();
    let whole = eq(f, self.hi);
    return quick_two_sum(f, T.select(whole, self.lo.floor(), T.splat(0.0)));
  }
  function round(self: DoubleDouble[T]): DoubleDouble[T] {
    let r = self.hi.round();
    let whole = eq(r, self.hi);
    return quick_two_sum(r, T.select(whole, self.lo.round(), T.splat(0.0)));
  }
  function min(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    return dd_select(o.lt(self).hi, o, self);
  }
  function max(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    return dd_select(self.lt(o).hi, o, self);
  }
  function lt(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    let m = self.hi.lt(o.hi) + eq(self.hi, o.hi) * self.lo.lt(o.lo);
    return DoubleDouble { hi: m, lo: T.splat(0.0) };
  }
  function ne(self: DoubleDouble[T], o: DoubleDouble[T]): DoubleDouble[T] {
    return DoubleDouble { hi: T.splat(1.0) - eq(self.hi, o.hi) * eq(self.lo, o.lo), lo: T.splat(0.0) };
  }
  function select(m: DoubleDouble[T], a: DoubleDouble[T], b: DoubleDouble[T]): DoubleDouble[T] {
    return DoubleDouble { hi: T.select(m.hi, a.hi, b.hi), lo: T.select(m.hi, a.lo, b.lo) };
  }
  function ldexp(self: DoubleDouble[T], k: DoubleDouble[T]): DoubleDouble[T] {
    return DoubleDouble { hi: self.hi.ldexp(k.hi), lo: self.lo.ldexp(k.hi) };
  }
}
```

### `17 function dd_ln2[T: Lanes](): DoubleDouble[T]`

```fern
<<17 function dd_ln2[T: Lanes](): DoubleDouble[T]>>=
function dd_ln2[T: Lanes](): DoubleDouble[T] {
  return DoubleDouble { hi: T.splat(6.93147180559945286227e-01), lo: T.splat(2.31904681384629955842e-17) };
}

function dd_pio2[T: Lanes](): DoubleDouble[T] {
  return DoubleDouble { hi: T.splat(1.57079632679489655800e+00), lo: T.splat(6.12323399573676603587e-17) };
}

function dd_series[T: Lanes](x: DoubleDouble[T], first: i32, last: i32, acc: DoubleDouble[T]): DoubleDouble[T] {
  let term = dd_splat[T](1.0);
  let k = 1;
  let sum = acc;
  while (k <= last) {
    term = term * x / dd_splat[T](k as f64);
    if (k >= first) {
      sum += term;
    }
    k += 1;
  }
  return sum;
}

function dd_exp_reduced[T: Lanes](r: DoubleDouble[T]): DoubleDouble[T] {
  let s = r.ldexp(dd_splat[T](-9.0));
  let p = dd_series(s, 1, 12, dd_splat[T](0.0));
  let two = dd_splat[T](2.0);
  let i = 0;
  while (i < 9) {
    p *= p + two;
    i += 1;
  }
  return p;
}

function dd_sin_reduced[T: Lanes](r: DoubleDouble[T]): DoubleDouble[T] {
  let x2 = r * r;
  let term = r;
  let sum = r;
  let k = 1;
  while (k < 15) {
    let n = (2 * k) as f64;
    term = -(term * x2) / dd_splat[T](n * (n + 1.0));
    sum += term;
    k += 1;
  }
  return sum;
}

function dd_cos_reduced[T: Lanes](r: DoubleDouble[T]): DoubleDouble[T] {
  let x2 = r * r;
  let term = dd_splat[T](1.0);
  let sum = term;
  let k = 1;
  while (k < 15) {
    let n = (2 * k) as f64;
    term = -(term * x2) / dd_splat[T](n * (n - 1.0));
    sum += term;
    k += 1;
  }
  return sum;
}
```

### `18 struct Reduced[T]`

```fern
<<18 struct Reduced[T]>>=
struct Reduced[T] { r: DoubleDouble[T], q: T }
```

### `19 function dd_quadrant[T: Lanes](x: DoubleDouble[T]): Reduced[T]`

```fern
<<19 function dd_quadrant[T: Lanes](x: DoubleDouble[T]): Reduced[T]>>=
function dd_quadrant[T: Lanes](x: DoubleDouble[T]): Reduced[T] {
  let k = (x.hi / dd_pio2[T]().hi).round();
  let r = x - dd_pio2[T]() * dd_of(k);
  let four = T.splat(4.0);
  let q = k - four * (k / four).floor();
  return Reduced { r: r, q: q };
}

function dd_pick[T: Lanes](q: T, s: DoubleDouble[T], c: DoubleDouble[T], shift: f64): DoubleDouble[T] {
  let qq = q + T.splat(shift);
  qq = qq - T.splat(4.0) * (qq / T.splat(4.0)).floor();
  let odd = eq(qq, T.splat(1.0)) + eq(qq, T.splat(3.0));
  let flip = eq(qq, T.splat(2.0)) + eq(qq, T.splat(3.0));
  let y = dd_select(odd, c, s);
  return dd_select(flip, -y, y);
}
```

### `20 impl[T: Math] Math for DoubleDouble[T]`

```fern
<<20 impl[T: Math] Math for DoubleDouble[T]>>=
impl[T: Math] Math for DoubleDouble[T] {
  function exp(self: DoubleDouble[T]): DoubleDouble[T] {
    let k = (self.hi / dd_ln2[T]().hi).round();
    let r = self - dd_ln2[T]() * dd_of(k);
    let e = dd_exp_reduced(r) + dd_splat[T](1.0);
    return e.ldexp(dd_of(k));
  }
  function log(self: DoubleDouble[T]): DoubleDouble[T] {
    let y = dd_of(self.hi.log());
    let one = dd_splat[T](1.0);
    y = y + self * (-y).exp() - one;
    y = y + self * (-y).exp() - one;
    return y;
  }
  function sin(self: DoubleDouble[T]): DoubleDouble[T] {
    let red = dd_quadrant(self);
    return dd_pick(red.q, dd_sin_reduced(red.r), dd_cos_reduced(red.r), 0.0);
  }
  function cos(self: DoubleDouble[T]): DoubleDouble[T] {
    let red = dd_quadrant(self);
    return dd_pick(red.q, dd_sin_reduced(red.r), dd_cos_reduced(red.r), 1.0);
  }
  function tan(self: DoubleDouble[T]): DoubleDouble[T] {
    return self.sin() / self.cos();
  }
  function tanh(self: DoubleDouble[T]): DoubleDouble[T] {
    let e = (self + self).expm1();
    return e / (e + dd_splat[T](2.0));
  }
  function atan(self: DoubleDouble[T]): DoubleDouble[T] {
    let y = dd_of(self.hi.atan());
    let i = 0;
    while (i < 2) {
      let s = y.sin();
      let c = y.cos();
      y = y - (s - self * c) / (c + self * s);
      i += 1;
    }
    return y;
  }
  function expm1(self: DoubleDouble[T]): DoubleDouble[T] {
    let small = self.hi.abs().lt(T.splat(0.5));
    let direct = dd_series(self, 1, 30, dd_splat[T](0.0));
    let far = self.exp() - dd_splat[T](1.0);
    return dd_select(small, direct, far);
  }
  function log1p(self: DoubleDouble[T]): DoubleDouble[T] {
    let small = self.hi.abs().lt(T.splat(0.5));
    let s = self / (self + dd_splat[T](2.0));
    let s2 = s * s;
    let term = s;
    let sum = s;
    let k = 1;
    while (k < 26) {
      term *= s2;
      sum = sum + term / dd_splat[T]((2 * k + 1) as f64);
      k += 1;
    }
    let far = (self + dd_splat[T](1.0)).log();
    return dd_select(small, sum + sum, far);
  }
  function pow(self: DoubleDouble[T], y: DoubleDouble[T]): DoubleDouble[T] {
    return (y * self.log()).exp();
  }
}
```

## Packed float memory

Packed memory uses IEEE floats in little-endian byte order.
Each load and store accesses 16 bytes at the byte offset.
Loads and stores permit an unaligned byte offset.
An access outside the byte array stops the program.
A store returns a new array value and preserves aliases of the input.
The caller retains the returned array.

`pack_f32x4` converts two double vectors to one float vector, with the low vector first.

The unsafe intrinsic `__f64x2_load_f32_ptr(address)` reads exactly eight bytes from a pointer.
It converts two adjacent IEEE floats to a double vector, with the first sample in the low lane.
The load permits an unaligned pointer with eight readable bytes.
Conversion preserves finite values, infinities, and signed zero.
NaN conversion follows the scalar float-to-double conversion.

```fern
<<packed float memory>>=
pub function load_f32x4_le(bytes: u8[], offset: i32): f32x4 {
  return __f32x4_load_bytes(bytes, offset);
}

pub function with_f32x4_le(own bytes: u8[], offset: i32, value: f32x4): u8[] {
  return __f32x4_with_bytes(bytes, offset, value);
}

pub function load_f64x2_le(bytes: u8[], offset: i32): f64x2 {
  return __f64x2_load_bytes(bytes, offset);
}

pub function with_f64x2_le(own bytes: u8[], offset: i32, value: f64x2): u8[] {
  return __f64x2_with_bytes(bytes, offset, value);
}

pub function pack_f32x4(low: f64x2, high: f64x2): f32x4 {
  return __f32x4_pack(low, high);
}
```

## Lane permutations

These operations preserve all bits, such as NaN payloads and signed zero.
`reverse` reverses the lane order.
`swap_halves` exchanges the low and high 64-bit halves.
`zip_lo` interleaves lanes from the low halves of two vectors.
`zip_hi` interleaves lanes from the high halves of two vectors.
The first output lane comes from the first input.

The intrinsics `__f32x4_lane_bits` and `__f64x2_lane_bits` read one lane as an unsigned integer.
Their lane index is an integer literal, as with `__f32x4_lane` and `__f64x2_lane`.
They preserve the original bits and perform no float conversion.

```fern
<<lane permutations>>=
pub function reverse_f32x4(value: f32x4): f32x4 {
  return __f32x4_reverse(value);
}

pub function reverse_f64x2(value: f64x2): f64x2 {
  return __f64x2_reverse(value);
}

pub function swap_halves_f32x4(value: f32x4): f32x4 {
  return __f32x4_swap_halves(value);
}

pub function swap_halves_f64x2(value: f64x2): f64x2 {
  return __f64x2_swap_halves(value);
}

pub function zip_lo_f32x4(a: f32x4, b: f32x4): f32x4 {
  return __f32x4_zip_lo(a, b);
}

pub function zip_lo_f64x2(a: f64x2, b: f64x2): f64x2 {
  return __f64x2_zip_lo(a, b);
}

pub function zip_hi_f32x4(a: f32x4, b: f32x4): f32x4 {
  return __f32x4_zip_hi(a, b);
}

pub function zip_hi_f64x2(a: f64x2, b: f64x2): f64x2 {
  return __f64x2_zip_hi(a, b);
}
```

## Byte lanes

A `u8x16` has 16 lanes of `u8`. The operators `+` and `-` add and subtract the lanes, and each lane wraps at 256.
The functions of this section are the other operations.

A compare gives a mask: each lane is 255 where the compare holds, and 0 where it does not.
`select_u8x16` takes such a mask, and `bitmask_u8x16` makes an `i32` from it, with lane `k` in bit `k`.

`load_u8x16` reads 16 bytes of an array from an index. `with_u8x16` writes 16 bytes and gives the new array.
The 16 bytes must be inside the array, or the program stops.
`load_view_u8x16` reads 16 bytes of a view of bytes: a part of an array, or the bytes of a string.
A function that takes `[u8]` uses it, and a caller gives that function an array with no copy.
Each integer lane type has the two loads.

The builtin `__u8x16_lane(v, k)` reads one lane. Its index `k` is an integer literal from 0 to 15.
The builtin `__u8x16_of` makes a value from 16 bytes.

```fern
<<byte lanes>>=
// Each lane has the byte `x`.
pub function splat_u8x16(x: u8): u8x16 {
  return __u8x16_splat(x);
}

// The 16 bytes of `bytes` from `offset`.
pub function load_u8x16(bytes: u8[], offset: i32): u8x16 {
  return __u8x16_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`.
pub function load_view_u8x16(bytes: [u8], offset: i32): u8x16 {
  return __u8x16_load_view(bytes, offset);
}

// `bytes` with the 16 lanes of `value` from `offset`.
pub function with_u8x16(own bytes: u8[], offset: i32, value: u8x16): u8[] {
  return __u8x16_with(bytes, offset, value);
}

// The sum of each pair of lanes, with a limit of 255.
pub function add_sat_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_add_sat(a, b);
}

// The difference of each pair of lanes, with a limit of 0.
pub function sub_sat_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_sub_sat(a, b);
}

// The smaller byte of each pair of lanes.
pub function min_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_min(a, b);
}

// The larger byte of each pair of lanes.
pub function max_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_max(a, b);
}

// The average of each pair of lanes, rounded up.
pub function avg_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_avg(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_u8x16(a: u8x16, b: u8x16): u8x16 {
  return __u8x16_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_u8x16(a: u8x16, b: u8x16, mask: u8x16): u8x16 {
  return __u8x16_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_u8x16(value: u8x16): i32 {
  return __u8x16_bitmask(value);
}
```

## Integer lanes

The other integer lane types are `i8x16`, `u16x8`, `i16x8`, `u32x4` and `i32x4`.
A name gives the sign, the bits of a lane and the number of lanes: `i16x8` has 8 lanes of 16 bits with a sign.
The operators `+` and `-` add and subtract the lanes, and each lane wraps. Lanes of 16 and 32 bits have the operator `*`.
A type with a sign has the unary `-`.

Fern has no scalar type of 8 bits with a sign, and none of 16 bits. The functions of `i8x16`, `u16x8` and `i16x8` take an `i32` for one lane and keep its low bits.

A function of this section has the name of its function of `u8x16`, with the name of its type.
A compare, a minimum and a maximum use the sign of a type that has one.
A shift moves each lane by one count of bits. The count is modulo the bits of a lane. `shr` of a type with a sign keeps the sign.
Lanes of 8 and 16 bits have the sum and the difference with a limit. The limits are the smallest and the largest number of a lane.

`load` and `with` read and write 16 bytes of a `u8[]`. The low byte of a lane is first.

In an `unsafe` block, the builtins `__T_load_ptr(p)` and `__T_store(p, v)` of each integer lane type `T` read and write the 16 bytes at the address `p`. The address can have any alignment.

```fern
<<integer lanes>>=
// Each lane of `value` moved up by `count` bits. The count is modulo 8.
pub function shl_u8x16(value: u8x16, count: i32): u8x16 {
  return __u8x16_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 8.
pub function shr_u8x16(value: u8x16, count: i32): u8x16 {
  return __u8x16_shr(value, count);
}

// Each lane has the low 8 bits of `x`.
pub function splat_i8x16(x: i32): i8x16 {
  return __i8x16_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 16 lanes.
pub function load_i8x16(bytes: u8[], offset: i32): i8x16 {
  return __i8x16_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 16 lanes.
pub function load_view_i8x16(bytes: [u8], offset: i32): i8x16 {
  return __i8x16_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_i8x16(own bytes: u8[], offset: i32, value: i8x16): u8[] {
  return __i8x16_with(bytes, offset, value);
}

// The sum of each pair of lanes, held to the limits of a lane.
pub function add_sat_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_add_sat(a, b);
}

// The difference of each pair of lanes, held to the limits of a lane.
pub function sub_sat_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_sub_sat(a, b);
}

// Each lane with no sign. The smallest number of a lane stays.
pub function abs_i8x16(value: i8x16): i8x16 {
  return __i8x16_abs(value);
}

// The smaller number of each pair of lanes.
pub function min_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_min(a, b);
}

// The larger number of each pair of lanes.
pub function max_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_max(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_i8x16(a: i8x16, b: i8x16): i8x16 {
  return __i8x16_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_i8x16(a: i8x16, b: i8x16, mask: i8x16): i8x16 {
  return __i8x16_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_i8x16(value: i8x16): i32 {
  return __i8x16_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 8.
pub function shl_i8x16(value: i8x16, count: i32): i8x16 {
  return __i8x16_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 8. The sign stays.
pub function shr_i8x16(value: i8x16, count: i32): i8x16 {
  return __i8x16_shr(value, count);
}

// Each lane has the low 16 bits of `x`.
pub function splat_u16x8(x: i32): u16x8 {
  return __u16x8_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 8 lanes.
pub function load_u16x8(bytes: u8[], offset: i32): u16x8 {
  return __u16x8_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 8 lanes.
pub function load_view_u16x8(bytes: [u8], offset: i32): u16x8 {
  return __u16x8_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_u16x8(own bytes: u8[], offset: i32, value: u16x8): u8[] {
  return __u16x8_with(bytes, offset, value);
}

// The sum of each pair of lanes, held to the limits of a lane.
pub function add_sat_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_add_sat(a, b);
}

// The difference of each pair of lanes, held to the limits of a lane.
pub function sub_sat_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_sub_sat(a, b);
}

// The average of each pair of lanes, rounded up.
pub function avg_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_avg(a, b);
}

// The smaller number of each pair of lanes.
pub function min_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_min(a, b);
}

// The larger number of each pair of lanes.
pub function max_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_max(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_u16x8(a: u16x8, b: u16x8): u16x8 {
  return __u16x8_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_u16x8(a: u16x8, b: u16x8, mask: u16x8): u16x8 {
  return __u16x8_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_u16x8(value: u16x8): i32 {
  return __u16x8_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 16.
pub function shl_u16x8(value: u16x8, count: i32): u16x8 {
  return __u16x8_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 16.
pub function shr_u16x8(value: u16x8, count: i32): u16x8 {
  return __u16x8_shr(value, count);
}

// Each lane has the low 16 bits of `x`.
pub function splat_i16x8(x: i32): i16x8 {
  return __i16x8_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 8 lanes.
pub function load_i16x8(bytes: u8[], offset: i32): i16x8 {
  return __i16x8_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 8 lanes.
pub function load_view_i16x8(bytes: [u8], offset: i32): i16x8 {
  return __i16x8_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_i16x8(own bytes: u8[], offset: i32, value: i16x8): u8[] {
  return __i16x8_with(bytes, offset, value);
}

// The sum of each pair of lanes, held to the limits of a lane.
pub function add_sat_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_add_sat(a, b);
}

// The difference of each pair of lanes, held to the limits of a lane.
pub function sub_sat_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_sub_sat(a, b);
}

// Each lane with no sign. The smallest number of a lane stays.
pub function abs_i16x8(value: i16x8): i16x8 {
  return __i16x8_abs(value);
}

// The smaller number of each pair of lanes.
pub function min_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_min(a, b);
}

// The larger number of each pair of lanes.
pub function max_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_max(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_i16x8(a: i16x8, b: i16x8): i16x8 {
  return __i16x8_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_i16x8(a: i16x8, b: i16x8, mask: i16x8): i16x8 {
  return __i16x8_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_i16x8(value: i16x8): i32 {
  return __i16x8_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 16.
pub function shl_i16x8(value: i16x8, count: i32): i16x8 {
  return __i16x8_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 16. The sign stays.
pub function shr_i16x8(value: i16x8, count: i32): i16x8 {
  return __i16x8_shr(value, count);
}

// Each lane has the number `x`.
pub function splat_u32x4(x: u32): u32x4 {
  return __u32x4_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 4 lanes.
pub function load_u32x4(bytes: u8[], offset: i32): u32x4 {
  return __u32x4_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 4 lanes.
pub function load_view_u32x4(bytes: [u8], offset: i32): u32x4 {
  return __u32x4_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_u32x4(own bytes: u8[], offset: i32, value: u32x4): u8[] {
  return __u32x4_with(bytes, offset, value);
}

// The smaller number of each pair of lanes.
pub function min_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_min(a, b);
}

// The larger number of each pair of lanes.
pub function max_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_max(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_u32x4(a: u32x4, b: u32x4): u32x4 {
  return __u32x4_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_u32x4(a: u32x4, b: u32x4, mask: u32x4): u32x4 {
  return __u32x4_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_u32x4(value: u32x4): i32 {
  return __u32x4_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 32.
pub function shl_u32x4(value: u32x4, count: i32): u32x4 {
  return __u32x4_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 32.
pub function shr_u32x4(value: u32x4, count: i32): u32x4 {
  return __u32x4_shr(value, count);
}

// Each lane has the number `x`.
pub function splat_i32x4(x: i32): i32x4 {
  return __i32x4_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 4 lanes.
pub function load_i32x4(bytes: u8[], offset: i32): i32x4 {
  return __i32x4_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 4 lanes.
pub function load_view_i32x4(bytes: [u8], offset: i32): i32x4 {
  return __i32x4_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_i32x4(own bytes: u8[], offset: i32, value: i32x4): u8[] {
  return __i32x4_with(bytes, offset, value);
}

// Each lane with no sign. The smallest number of a lane stays.
pub function abs_i32x4(value: i32x4): i32x4 {
  return __i32x4_abs(value);
}

// The smaller number of each pair of lanes.
pub function min_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_min(a, b);
}

// The larger number of each pair of lanes.
pub function max_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_max(a, b);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_i32x4(a: i32x4, b: i32x4): i32x4 {
  return __i32x4_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_i32x4(a: i32x4, b: i32x4, mask: i32x4): i32x4 {
  return __i32x4_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_i32x4(value: i32x4): i32 {
  return __i32x4_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 32.
pub function shl_i32x4(value: i32x4, count: i32): i32x4 {
  return __i32x4_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 32. The sign stays.
pub function shr_i32x4(value: i32x4, count: i32): i32x4 {
  return __i32x4_shr(value, count);
}
```

## Lanes of 64 bits

`u64x2` and `i64x2` have 2 lanes of 64 bits. The element of `u64x2` is `u64`, and the element of `i64x2` is `i64`.
The operators `+` and `-` add and subtract the lanes, and each lane wraps. `i64x2` has the unary `-`.

A compare of `i64x2` uses the sign. A compare of `u64x2` does not.
A shift moves each lane by one count of bits. The count is modulo 64. `shr` of `i64x2` keeps the sign.

These types have no minimum, no maximum, no absolute value and no operator `*`.
They also have no sum or difference with a limit, no average, no widen, no narrow and no swizzle.
Below AVX-512, x86-64 has no instruction for these operations on lanes of 64 bits.
wasm has no minimum and no maximum for them.
A call to a builtin that a type does not have, such as `__u64x2_min`, is E001. The operator `*` is E009.

`load` and `with` read and write 16 bytes of a `u8[]`. The low byte of a lane is first.
In an `unsafe` block, `__u64x2_load_ptr(p)`, `__u64x2_store(p, v)`, `__i64x2_load_ptr(p)` and `__i64x2_store(p, v)` read and write the 16 bytes at the address `p`.

```fern
<<64-bit lanes>>=
// Each lane has the number `x`.
pub function splat_u64x2(x: u64): u64x2 {
  return __u64x2_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 2 lanes.
pub function load_u64x2(bytes: u8[], offset: i32): u64x2 {
  return __u64x2_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 2 lanes.
pub function load_view_u64x2(bytes: [u8], offset: i32): u64x2 {
  return __u64x2_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_u64x2(own bytes: u8[], offset: i32, value: u64x2): u8[] {
  return __u64x2_with(bytes, offset, value);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_u64x2(a: u64x2, b: u64x2): u64x2 {
  return __u64x2_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_u64x2(a: u64x2, b: u64x2, mask: u64x2): u64x2 {
  return __u64x2_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_u64x2(value: u64x2): i32 {
  return __u64x2_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 64.
pub function shl_u64x2(value: u64x2, count: i32): u64x2 {
  return __u64x2_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 64.
pub function shr_u64x2(value: u64x2, count: i32): u64x2 {
  return __u64x2_shr(value, count);
}

// Each lane has the number `x`.
pub function splat_i64x2(x: i64): i64x2 {
  return __i64x2_splat(x);
}

// The 16 bytes of `bytes` from `offset`, as 2 lanes.
pub function load_i64x2(bytes: u8[], offset: i32): i64x2 {
  return __i64x2_load(bytes, offset);
}

// The 16 bytes of the view `bytes` from `offset`, as 2 lanes.
pub function load_view_i64x2(bytes: [u8], offset: i32): i64x2 {
  return __i64x2_load_view(bytes, offset);
}

// `bytes` with the 16 bytes of `value` from `offset`.
pub function with_i64x2(own bytes: u8[], offset: i32, value: i64x2): u8[] {
  return __i64x2_with(bytes, offset, value);
}

// A lane of ones where the lanes are equal, and a lane of zeros where they are not.
pub function eq_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_eq(a, b);
}

// A lane of ones where the lanes are not equal, and a lane of zeros where they are.
pub function ne_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_ne(a, b);
}

// A lane of ones where the lane of `a` is below the lane of `b`, and a lane of zeros where it is not.
pub function lt_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_lt(a, b);
}

// The bits that `a` and `b` both have.
pub function and_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_and(a, b);
}

// The bits that `a` or `b` has.
pub function or_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_or(a, b);
}

// The bits that only one of `a` and `b` has.
pub function xor_i64x2(a: i64x2, b: i64x2): i64x2 {
  return __i64x2_xor(a, b);
}

// The bits of `a` where `mask` has a one, and the bits of `b` where it has
// a zero.
pub function select_i64x2(a: i64x2, b: i64x2, mask: i64x2): i64x2 {
  return __i64x2_select(a, b, mask);
}

// The top bit of lane `k` in bit `k`.
pub function bitmask_i64x2(value: i64x2): i32 {
  return __i64x2_bitmask(value);
}

// Each lane of `value` moved up by `count` bits. The count is modulo 64.
pub function shl_i64x2(value: i64x2, count: i32): i64x2 {
  return __i64x2_shl(value, count);
}

// Each lane of `value` moved down by `count` bits. The count is modulo 64. The sign stays.
pub function shr_i64x2(value: i64x2, count: i32): i64x2 {
  return __i64x2_shr(value, count);
}
```

## The shape of integer lanes

A widen takes one half of the lanes and gives each lane two times the bits. `widen_lo` takes the first half and `widen_hi` takes the second half.
A lane of a type with a sign keeps its sign.

A narrow takes two values and gives each lane half of the bits. The lanes of the first value come first.
A number that the narrow lane cannot hold becomes the nearest limit of that lane.
`narrow_u` takes lanes with a sign and gives lanes with no sign, so a negative number becomes 0.

A pixel kernel uses the two together: it widens bytes to lanes of 16 bits, does its arithmetic there, and narrows the result.

`swizzle_u8x16` gives the bytes of a value at the indexes of another value. An index above 15 gives 0.
`shuffle_u8x16` does the same for two values: the indexes from 16 to 31 read the second value. It is two swizzles.

```fern
<<lane shapes>>=
// The first 8 lanes of `value`, each as a lane of `u16x8`.
pub function widen_lo_u8x16(value: u8x16): u16x8 {
  return __u8x16_widen_lo(value);
}

// The last 8 lanes of `value`, each as a lane of `u16x8`.
pub function widen_hi_u8x16(value: u8x16): u16x8 {
  return __u8x16_widen_hi(value);
}

// The first 8 lanes of `value`, each as a lane of `i16x8`.
pub function widen_lo_i8x16(value: i8x16): i16x8 {
  return __i8x16_widen_lo(value);
}

// The last 8 lanes of `value`, each as a lane of `i16x8`.
pub function widen_hi_i8x16(value: i8x16): i16x8 {
  return __i8x16_widen_hi(value);
}

// The first 4 lanes of `value`, each as a lane of `u32x4`.
pub function widen_lo_u16x8(value: u16x8): u32x4 {
  return __u16x8_widen_lo(value);
}

// The last 4 lanes of `value`, each as a lane of `u32x4`.
pub function widen_hi_u16x8(value: u16x8): u32x4 {
  return __u16x8_widen_hi(value);
}

// The first 4 lanes of `value`, each as a lane of `i32x4`.
pub function widen_lo_i16x8(value: i16x8): i32x4 {
  return __i16x8_widen_lo(value);
}

// The last 4 lanes of `value`, each as a lane of `i32x4`.
pub function widen_hi_i16x8(value: i16x8): i32x4 {
  return __i16x8_widen_hi(value);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `u8x16`.
pub function narrow_u16x8(a: u16x8, b: u16x8): u8x16 {
  return __u16x8_narrow(a, b);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `i8x16`.
pub function narrow_i16x8(a: i16x8, b: i16x8): i8x16 {
  return __i16x8_narrow(a, b);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `u16x8`.
pub function narrow_u32x4(a: u32x4, b: u32x4): u16x8 {
  return __u32x4_narrow(a, b);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `i16x8`.
pub function narrow_i32x4(a: i32x4, b: i32x4): i16x8 {
  return __i32x4_narrow(a, b);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `u8x16`.
pub function narrow_u_i16x8(a: i16x8, b: i16x8): u8x16 {
  return __i16x8_narrow_u(a, b);
}

// The lanes of `a` and then of `b`, each held to the limits of a lane of `u16x8`.
pub function narrow_u_i32x4(a: i32x4, b: i32x4): u16x8 {
  return __i32x4_narrow_u(a, b);
}

// Byte `indexes[k]` of `value` in lane `k`, or 0 for an index above 15.
pub function swizzle_u8x16(value: u8x16, indexes: u8x16): u8x16 {
  return __u8x16_swizzle(value, indexes);
}

// Byte `indexes[k]` of `a` for an index below 16, and of `b` for an index
// from 16 to 31. An index above 31 gives 0.
pub function shuffle_u8x16(a: u8x16, b: u8x16, indexes: u8x16): u8x16 {
  return __u8x16_or(__u8x16_swizzle(a, indexes), __u8x16_swizzle(b, indexes - __u8x16_splat(16 as u8)));
}
```
