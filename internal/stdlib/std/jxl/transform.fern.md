# The transforms of JPEG XL

This module changes blocks of coefficients to samples. `std/jxl/blocks` reads the coefficients.

## Model

A block has a kind from 0 to 26. Most kinds are cosine transforms with sides from 8 to 256. The other kinds divide 8 by 8 samples into smaller parts.

The coefficients of a block come in rows, and the long side of the block is the length of a row. For a block that is wide, the row number is the vertical frequency. For the other blocks, the row number is the horizontal frequency.

`inverse` makes the samples in the same array. The array must have space for three blocks and 12 rows of the longest side.

## Contracts

The kind must be from 0 to 26, and the array must have the size that `room` gives.

## Module assembly

```fern
<<*>>=
// The transforms of JPEG XL.
import "std/f64";
import "std/i32";

<<kinds>>

<<tables>>

<<short transforms>>

<<long transforms>>

<<low frequencies>>

<<small kinds>>

<<corners>>

<<inverse>>
```

### `kinds`

```fern
<<kinds>>=
// The width and the height of each kind in blocks of 8 samples.
pub const WIDE: i32[] = [1, 1, 1, 1, 2, 4, 1, 2, 1, 4, 2, 4, 1, 1, 1, 1, 1, 1, 8, 4, 8, 16, 8, 16, 32, 16, 32];

pub const TALL: i32[] = [1, 1, 1, 1, 2, 4, 2, 1, 4, 1, 4, 2, 1, 1, 1, 1, 1, 1, 8, 8, 4, 16, 16, 8, 32, 32, 16];

// The floats that a block of `size` coefficients needs.
pub function room(size: i32): i32 {
  3 * size + 3072
}
```

### `tables`

`halves` has the factors of the butterflies: the factors for a length of `n` start at `n / 2`. `lows[k]` changes the means of `1 << k` blocks to the lowest frequencies.

```fern
<<tables>>=
pub struct Tables { halves: f32[], lows: f32[][] }

const PI: f64 = 3.141592653589793;

function low_table(n: i32): f32[] {
  let out = __alloc_f32(n * n);
  for k in 0..n {
    let a = k as f64 * PI / ((16 * n) as f64);
    let size = a.cos() * (2.0 * a).cos() * (4.0 * a).cos();
    let each = (if k == 0 { 1.0 } else { 1.4142135623730951 }) / (n as f64 * size);
    for i in 0..n {
      out = out.with(k * n + i, (each * (k as f64 * ((2 * i + 1) as f64) * PI / ((2 * n) as f64)).cos()) as f32);
    }
  }
  out
}

pub function tables(): Tables {
  let halves = __alloc_f32(256);
  let n = 4;
  while n <= 256 {
    for i in 0..n / 2 {
      halves = halves.with(n / 2 + i, (0.5 / ((2 * i + 1) as f64 * PI / ((2 * n) as f64)).cos()) as f32);
    }
    n *= 2;
  }
  let lows: f32[][] = [];
  for k in 0..6 {
    lows = lows.append(low_table(1 << k));
  }
  Tables { halves: halves, lows: lows }
}
```

### `short transforms`

Each transform does four columns at the same time. `t` has the four samples of row `i` at `at + 4 * i`.

```fern
<<short transforms>>=
function two(own t: f32[], at: i32): f32[] {
  let a = __f32x4_load(t, at);
  let b = __f32x4_load(t, at + 4);
  __f32x4_with(__f32x4_with(t, at, a + b), at + 4, a - b)
}

function four_in(own t: f32[], at: i32): f32[] {
  let x0 = __f32x4_load(t, at);
  let x1 = __f32x4_load(t, at + 4);
  let x2 = __f32x4_load(t, at + 8);
  let x3 = __f32x4_load(t, at + 12);
  let e = x0 + x2;
  let f = x0 - x2;
  let p = x1 * __f32x4_splat(1.4142135f32);
  let q = x1 + x3;
  let g = (p + q) * __f32x4_splat(0.5411961f32);
  let h = (p - q) * __f32x4_splat(1.306563f32);
  __f32x4_with(__f32x4_with(__f32x4_with(__f32x4_with(t, at, e + g), at + 4, f + h), at + 8, f - h), at + 12, e - g)
}

function eight_in(own t: f32[], at: i32): f32[] {
  let x0 = __f32x4_load(t, at);
  let x2 = __f32x4_load(t, at + 8);
  let x4 = __f32x4_load(t, at + 16);
  let x6 = __f32x4_load(t, at + 24);
  let e = x0 + x4;
  let f = x0 - x4;
  let p = x2 * __f32x4_splat(1.4142135f32);
  let q = x2 + x6;
  let g = (p + q) * __f32x4_splat(0.5411961f32);
  let h = (p - q) * __f32x4_splat(1.306563f32);
  let e0 = e + g;
  let e1 = f + h;
  let e2 = f - h;
  let e3 = e - g;
  let x1 = __f32x4_load(t, at + 4);
  let x3 = __f32x4_load(t, at + 12);
  let x5 = __f32x4_load(t, at + 20);
  let x7 = __f32x4_load(t, at + 28);
  let y0 = x1 * __f32x4_splat(1.4142135f32);
  let y1 = x1 + x3;
  let y2 = x3 + x5;
  let y3 = x5 + x7;
  let i = y0 + y2;
  let j = y0 - y2;
  let r = y1 * __f32x4_splat(1.4142135f32);
  let s = y1 + y3;
  let k = (r + s) * __f32x4_splat(0.5411961f32);
  let l = (r - s) * __f32x4_splat(1.306563f32);
  let o0 = (i + k) * __f32x4_splat(0.5097956f32);
  let o1 = (j + l) * __f32x4_splat(0.6013449f32);
  let o2 = (j - l) * __f32x4_splat(0.8999762f32);
  let o3 = (i - k) * __f32x4_splat(2.5629154f32);
  let low = __f32x4_with(__f32x4_with(__f32x4_with(__f32x4_with(t, at, e0 + o0), at + 4, e1 + o1), at + 8, e2 + o2), at + 12, e3 + o3);
  __f32x4_with(__f32x4_with(__f32x4_with(__f32x4_with(low, at + 16, e3 - o3), at + 20, e2 - o2), at + 24, e1 - o1), at + 28, e0 - o0)
}
```

### `long transforms`

A long transform is two transforms of half the length: one for the even rows and one for the odd rows. `free` is the start of the space for the halves.

Only the first `live` rows have numbers. The other rows are zero, and nothing has to write them. Most blocks of a picture have few numbers, so this saves much work.

```fern
<<long transforms>>=
function columns(own t: f32[], n: i32, live: i32, at: i32, free: i32, halves: [f32]): f32[] {
  if live == 1 {
    return repeated(t, at, n);
  }
  if n <= 8 {
    return short_columns(zeroed(t, at + 4 * live, n - live), n, at);
  }
  let half = n / 2;
  let odd = free + 4 * half;
  let evens = live + 1 >> 1;
  let odds = half.min((live >> 1) + 1);
  for i in 0..evens {
    t = __f32x4_with(t, free + 4 * i, __f32x4_load(t, at + 8 * i));
  }
  let before = __f32x4_splat(0.0f32);
  for i in 0..odds {
    let x = if 2 * i + 1 < live { __f32x4_load(t, at + 8 * i + 4) } else { __f32x4_splat(0.0f32) };
    t = __f32x4_with(t, odd + 4 * i, if i == 0 { x * __f32x4_splat(1.4142135f32) } else { x + before });
    before = x;
  }
  let first = columns(t, half, evens, free, free + 4 * n, halves);
  let both = columns(first, half, odds, odd, free + 4 * n, halves);
  for i in 0..half {
    let e = __f32x4_load(both, free + 4 * i);
    let o = __f32x4_load(both, odd + 4 * i) * __f32x4_splat(halves[half + i]);
    both = __f32x4_with(__f32x4_with(both, at + 4 * i, e + o), at + 4 * (n - 1 - i), e - o);
  }
  both
}

function short_columns(own t: f32[], n: i32, at: i32): f32[] {
  match n {
    8 => eight_in(t, at),
    4 => four_in(t, at),
    2 => two(t, at),
    _ => t,
  }
}

function zeroed(own t: f32[], at: i32, n: i32): f32[] {
  for i in 0..n {
    t = __f32x4_with(t, at + 4 * i, __f32x4_splat(0.0f32));
  }
  t
}

// Gives `n` rows the numbers of the first one.
function repeated(own t: f32[], at: i32, n: i32): f32[] {
  let v = __f32x4_load(t, at);
  for i in 1..n {
    t = __f32x4_with(t, at + 4 * i, v);
  }
  t
}

// Transforms the columns of `n` rows of `m` numbers at `from`. The rows of
// the result are the columns at `to`. The columns from `live_x` are zero, and
// their rows are not written.
function across(own t: f32[], n: i32, m: i32, live_x: i32, live: i32, from: i32, to: i32, free: i32, halves: [f32]): f32[] {
  for j in 0..live_x + 3 >> 2 {
    let col = from + 4 * j;
    for i in 0..live {
      t = __f32x4_with(t, free + 4 * i, __f32x4_load(t, col + i * m));
    }
    t = columns(t, n, live, free, free + 4 * n, halves);
    t = turned(t, n, free, to + 4 * j * n);
  }
  t
}

// Writes four columns at `free` as four rows of `n` numbers at `to`.
function turned(own t: f32[], n: i32, free: i32, to: i32): f32[] {
  for i in 0..n / 4 {
    let a = __f32x4_load(t, free + 16 * i);
    let b = __f32x4_load(t, free + 16 * i + 4);
    let c = __f32x4_load(t, free + 16 * i + 8);
    let d = __f32x4_load(t, free + 16 * i + 12);
    let p = __f32x4_zip_lo(a, c);
    let q = __f32x4_zip_hi(a, c);
    let r = __f32x4_zip_lo(b, d);
    let s = __f32x4_zip_hi(b, d);
    let at = to + 4 * i;
    t = __f32x4_with(t, at, __f32x4_zip_lo(p, r));
    t = __f32x4_with(t, at + n, __f32x4_zip_hi(p, r));
    t = __f32x4_with(t, at + 2 * n, __f32x4_zip_lo(q, s));
    t = __f32x4_with(t, at + 3 * n, __f32x4_zip_hi(q, s));
  }
  t
}

// Transforms the columns of `n` rows of `m` numbers at `from`.
function down(own t: f32[], n: i32, m: i32, live: i32, from: i32, to: i32, free: i32, halves: [f32]): f32[] {
  for j in 0..m / 4 {
    for i in 0..live {
      t = __f32x4_with(t, free + 4 * i, __f32x4_load(t, from + 4 * j + i * m));
    }
    t = columns(t, n, live, free, free + 4 * n, halves);
    for i in 0..n {
      t = __f32x4_with(t, to + 4 * j + i * m, __f32x4_load(t, free + 4 * i));
    }
  }
  t
}

// Changes the coefficients at `at` to `rows` rows of `cols` samples. Only the
// first `live_y` rows and `live_x` columns have numbers that are not zero.
function cosine(own t: f32[], rows: i32, cols: i32, live_x: i32, live_y: i32, at: i32, halves: [f32]): f32[] {
  let size = rows * cols;
  let short = rows.min(cols);
  let long = rows.max(cols);
  let half = across(t, short, long, live_x, live_y, at, at + size, at + 2 * size, halves);
  if rows < cols {
    return across(half, long, short, short, live_x, at + size, at, at + 2 * size, halves);
  }
  down(half, long, short, live_x, at + size, at, at + 2 * size, halves)
}
```

### `low frequencies`

The means of the 8 by 8 parts of a large block come before its other coefficients. A small transform changes them to the lowest frequencies of the block.

```fern
<<low frequencies>>=
// Puts the lowest frequencies in the block at the start of `t`. `lows` has a
// mean for each 8 by 8 samples, and `at` is the first of the block.
pub function with_lows(own t: f32[], kind: i32, lows: [f32], at: i32, stride: i32, own_tables: Tables): f32[] {
  let w = WIDE[kind];
  let h = TALL[kind];
  if w * h == 1 {
    return t.with(0, lows[at]);
  }
  let a = own_tables.lows[31 - w.leading_zeros()];
  let b = own_tables.lows[31 - h.leading_zeros()];
  let free = 64 * w * h;
  for y in 0..h {
    for u in 0..w {
      let sum = 0.0f32;
      for x in 0..w {
        sum += a[u * w + x] * lows[at + y * stride + x];
      }
      t = t.with(free + y * w + u, sum);
    }
  }
  let long = 8 * w.max(h);
  for v in 0..h {
    for u in 0..w {
      let sum = 0.0f32;
      for y in 0..h {
        sum += b[v * h + y] * t[free + y * w + u];
      }
      t = t.with(if h < w { v * long + u } else { u * long + v }, sum);
    }
  }
  t
}
```

### `small kinds`

These kinds have the coefficients of their parts at each second row or each second column. The first coefficients of the parts come mixed.

```fern
<<small kinds>>=
// The sums and differences of the first coefficients of four parts.
function firsts(t: [f32]): f32[] {
  let a = t[0] + t[1];
  let b = t[0] - t[1];
  let c = t[8] + t[9];
  let d = t[8] - t[9];
  [a + c, a - c, b + d, b - d]
}

// Moves the 8 by 8 samples at 192 to the start.
function moved(own t: f32[]): f32[] {
  for i in 0..16 {
    t = __f32x4_with(t, 4 * i, __f32x4_load(t, 192 + 4 * i));
  }
  t
}

// Puts `h` rows of `w` samples from `from` at a place of the samples at 192.
function placed(own t: f32[], from: i32, w: i32, h: i32, x: i32, y: i32): f32[] {
  for j in 0..h {
    for i in 0..w {
      t = t.with(192 + 8 * (y + j) + x + i, t[from + j * w + i]);
    }
  }
  t
}

// Four parts of 4 by 4 samples without a transform.
function direct(own t: f32[]): f32[] {
  let first = firsts(t);
  for k in 0..4 {
    let y = k / 2;
    let x = k % 2;
    let sum = 0.0f32;
    for i in 1..16 {
      sum += t[(y + i / 4 * 2) * 8 + x + i % 4 * 2];
    }
    let mean = first[k] - sum * 0.0625f32;
    for i in 1..16 {
      if i != 5 {
        t = t.with(192 + (4 * y + i / 4) * 8 + 4 * x + i % 4, t[(y + i / 4 * 2) * 8 + x + i % 4 * 2] + mean);
      }
    }
    t = t.with(192 + (4 * y + 1) * 8 + 4 * x + 1, mean);
    t = t.with(192 + 4 * y * 8 + 4 * x, t[(y + 2) * 8 + x + 2] + mean);
  }
  moved(t)
}

// Sums and differences of pairs, in the first `n` rows and columns.
function pairs(own t: f32[], n: i32): f32[] {
  let half = n / 2;
  for y in 0..half {
    for x in 0..half {
      let a = t[y * 8 + x];
      let b = t[y * 8 + half + x];
      let c = t[(y + half) * 8 + x];
      let d = t[(y + half) * 8 + half + x];
      t = t.with(64 + 2 * y * 8 + 2 * x, a + b + c + d);
      t = t.with(64 + 2 * y * 8 + 2 * x + 1, a + b - c - d);
      t = t.with(64 + (2 * y + 1) * 8 + 2 * x, a - b + c - d);
      t = t.with(64 + (2 * y + 1) * 8 + 2 * x + 1, a - b - c + d);
    }
  }
  for y in 0..n {
    for x in 0..n {
      t = t.with(y * 8 + x, t[64 + y * 8 + x]);
    }
  }
  t
}

// Four cosine transforms of 4 by 4 samples.
function quarters(own t: f32[], halves: [f32]): f32[] {
  let first = firsts(t);
  for k in 0..4 {
    for i in 1..16 {
      t = t.with(64 + i, t[(k / 2 + i / 4 * 2) * 8 + k % 2 + i % 4 * 2]);
    }
    t = placed(cosine(t.with(64, first[k]), 4, 4, 4, 4, 64, halves), 64, 4, 4, k % 2 * 4, k / 2 * 4);
  }
  moved(t)
}

// Two cosine transforms of 8 by 4 samples, one beside or below the other.
function both_halves(own t: f32[], beside: bool, halves: [f32]): f32[] {
  let a = t[0];
  let b = t[8];
  for k in 0..2 {
    for i in 1..32 {
      t = t.with(64 + i, t[(k + i / 8 * 2) * 8 + i % 8]);
    }
    t = t.with(64, if k == 0 { a + b } else { a - b });
    t = if beside { placed(cosine(t, 8, 4, 8, 4, 64, halves), 64, 4, 8, 4 * k, 0) } else { placed(cosine(t, 4, 8, 8, 4, 64, halves), 64, 8, 4, 0, 4 * k) };
  }
  moved(t)
}
```

### `corners`

These kinds have a corner of 4 by 4 samples with a transform of its own. `right` and `low` tell which corner it is. The square beside the corner has a cosine transform, and the other half of the block has a third transform.

```fern
<<corners>>=
const CORNER: f32[] = [
  0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32,
  0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32, 0.25f32,
  0.87690293f32, 0.220651811f32, -0.101400504f32, -0.101400504f32, 0.220651811f32, -0.101400504f32, -0.101400504f32, -0.101400504f32,
  -0.101400504f32, -0.101400504f32, -0.101400504f32, -0.101400504f32, -0.101400504f32, -0.101400504f32, -0.101400504f32, -0.101400504f32,
  0.0f32, 0.0f32, 0.406700758f32, 0.444448166f32, 0.0f32, 0.0f32, 0.195743994f32, 0.292910014f32,
  -0.406700758f32, -0.195743994f32, 0.0f32, 0.113790745f32, -0.444448166f32, -0.292910014f32, -0.113790745f32, 0.0f32,
  0.0f32, 0.0f32, -0.212557481f32, 0.308549706f32, 0.0f32, 0.470670226f32, -0.16212052f32, 0.0f32,
  -0.212557481f32, -0.16212052f32, -0.470670226f32, -0.146429187f32, 0.308549706f32, 0.0f32, -0.146429187f32, 0.425114961f32,
  0.0f32, -0.707106781f32, 0.0f32, 0.0f32, 0.707106781f32, 0.0f32, 0.0f32, 0.0f32,
  0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32,
  -0.410537759f32, 0.623548537f32, -0.0643507166f32, -0.0643507166f32, 0.623548537f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32,
  -0.0643507166f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32, -0.0643507166f32,
  0.0f32, 0.0f32, -0.451755659f32, 0.158545036f32, 0.0f32, -0.0403851516f32, 0.00741822638f32, 0.393510343f32,
  -0.451755659f32, 0.00741822638f32, 0.110741658f32, 0.0829816309f32, 0.158545036f32, 0.393510343f32, 0.0829816309f32, -0.451755659f32,
  0.0f32, 0.0f32, -0.304684751f32, 0.511261614f32, 0.0f32, 0.0f32, -0.29048013f32, -0.0657870155f32,
  0.304684751f32, 0.29048013f32, 0.0f32, -0.238897735f32, -0.511261614f32, 0.0657870155f32, 0.238897735f32, 0.0f32,
  0.0f32, 0.0f32, 0.301792952f32, 0.257923628f32, 0.0f32, 0.162723401f32, 0.0952002265f32, 0.0f32,
  0.301792952f32, 0.0952002265f32, -0.162723401f32, -0.353123854f32, 0.257923628f32, 0.0f32, -0.353123854f32, -0.603585903f32,
  0.0f32, 0.0f32, 0.40824829f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32, -0.40824829f32,
  -0.40824829f32, 0.0f32, 0.0f32, -0.40824829f32, 0.0f32, 0.40824829f32, 0.40824829f32, 0.0f32,
  0.0f32, 0.0f32, 0.174786698f32, 0.0812611177f32, 0.0f32, 0.0f32, -0.367539801f32, -0.307882214f32,
  -0.174786698f32, 0.367539801f32, 0.0f32, 0.482668912f32, -0.0812611177f32, 0.307882214f32, -0.482668912f32, 0.0f32,
  0.0f32, 0.0f32, -0.21105601f32, 0.185671809f32, 0.0f32, 0.0f32, 0.49215859f32, -0.385250137f32,
  0.21105601f32, -0.49215859f32, 0.0f32, 0.174194127f32, -0.185671809f32, 0.385250137f32, -0.174194127f32, 0.0f32,
  0.0f32, 0.0f32, -0.142660848f32, -0.341644684f32, 0.0f32, 0.736749754f32, 0.246271077f32, -0.0857401904f32,
  -0.142660848f32, 0.246271077f32, 0.148833992f32, -0.0476868035f32, -0.341644684f32, -0.0857401904f32, -0.0476868035f32, -0.142660848f32,
  0.0f32, 0.0f32, -0.138135404f32, 0.330228255f32, 0.0f32, 0.08755115f32, -0.0794670661f32, -0.461337489f32,
  -0.138135404f32, -0.0794670661f32, 0.497246471f32, 0.125380594f32, 0.330228255f32, -0.461337489f32, 0.125380594f32, -0.138135404f32,
  0.0f32, 0.0f32, -0.174376026f32, 0.0702790691f32, 0.0f32, -0.292102664f32, 0.362381733f32, 0.0f32,
  -0.174376026f32, 0.362381733f32, 0.292102664f32, -0.432660802f32, 0.0702790691f32, 0.0f32, -0.432660802f32, 0.348752052f32,
  0.0f32, 0.0f32, 0.113549873f32, -0.074175046f32, 0.0f32, 0.19402893f32, -0.435190497f32, 0.219186848f32,
  0.113549873f32, -0.435190497f32, 0.555044381f32, -0.254682771f32, -0.074175046f32, 0.219186848f32, -0.254682771f32, 0.113549873f32,
];

function corner_part(own t: f32[], right: bool, low: bool): f32[] {
  let c = __alloc_f32(16);
  for i in 0..16 {
    c = c.with(i, if i == 0 { (t[0] + t[1] + t[8]) * 4.0f32 } else { t[i / 4 * 16 + i % 4 * 2] });
  }
  for i in 0..16 {
    let sum = 0.0f32;
    for j in 0..16 {
      sum += c[j] * CORNER[16 * j + i];
    }
    let x = if right { 7 - i % 4 } else { i % 4 };
    let y = if low { 7 - i / 4 } else { i / 4 };
    t = t.with(192 + 8 * y + x, sum);
  }
  t
}

function corner(own t: f32[], right: bool, low: bool, halves: [f32]): f32[] {
  let first = t[0] + t[8] - t[1];
  let second = t[0] - t[8];
  let r = corner_part(t, right, low);
  for i in 1..16 {
    r = r.with(64 + i, r[i / 4 * 16 + i % 4 * 2 + 1]);
  }
  r = placed(cosine(r.with(64, first), 4, 4, 4, 4, 64, halves), 64, 4, 4, if right { 0 } else { 4 }, if low { 4 } else { 0 });
  for i in 1..32 {
    r = r.with(64 + i, r[(1 + i / 8 * 2) * 8 + i % 8]);
  }
  moved(placed(cosine(r.with(64, second), 4, 8, 8, 4, 64, halves), 64, 8, 4, 0, if low { 0 } else { 4 }))
}
```

### `inverse`

```fern
<<inverse>>=
// Changes the coefficients at the start of `t` to rows of samples.
// Only the first `live_y` rows and `live_x` columns of a cosine transform have
// numbers that are not zero.
pub function inverse(own t: f32[], kind: i32, live_x: i32, live_y: i32, with_tables: Tables): f32[] {
  let halves = with_tables.halves;
  match kind {
    1 => direct(t),
    2 => pairs(pairs(pairs(t, 2), 4), 8),
    3 => quarters(t, halves),
    12 => both_halves(t, false, halves),
    13 => both_halves(t, true, halves),
    14 => corner(t, false, false, halves),
    15 => corner(t, true, false, halves),
    16 => corner(t, false, true, halves),
    17 => corner(t, true, true, halves),
    _ => cosine(t, 8 * TALL[kind], 8 * WIDE[kind], live_x, live_y, 0, halves),
  }
}
```
