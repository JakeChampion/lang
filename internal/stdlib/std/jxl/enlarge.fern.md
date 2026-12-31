# The enlargement of JPEG XL

This module makes a plane 2, 4 or 8 times larger. An encoder can store a smaller picture when the quality is very low. `std/jxl/frame` calls it.

## Model

Each new sample is a sum of the 25 old samples around it. It stays between the smallest and the largest of these samples, so an edge gets no bright line beside it.

The weights have symmetry, so a file has only one part of them.

## Contracts

`plane` fills a plane of the size that the caller gives, which can be less than the full multiple.

## Module assembly

```fern
<<*>>=
// The enlargement of JPEG XL.
import "std/i32";
import "std/jxl/header";

<<weights>>

<<samples>>

<<planes>>
```

### `weights`

```fern
<<weights>>=
function table(p: header.Picture, up: i32): f32[] {
  if up == 2 { p.double } else if up == 4 { p.fourfold } else { p.eightfold }
}

// The place of a weight on one axis. `o` is the place in the new samples of
// one old sample, and `i` is the old sample, from 0 to 4.
function place(o: i32, i: i32, up: i32): i32 {
  let half = up / 2;
  if o < half { 5 * o + i } else { 5 * (up - 1 - o) + 4 - i }
}

// The 25 weights of one new sample.
function weights(from: [f32], ox: i32, oy: i32, up: i32): f32[] {
  let out: f32[] = [];
  for iy in 0..5 {
    for ix in 0..5 {
      let a = place(ox, ix, up);
      let b = place(oy, iy, up);
      let y = a.min(b);
      let x = a.max(b);
      out = out.append(from[5 * up / 2 * y - y * (y - 1) / 2 + x - y]);
    }
  }
  out
}
```

### `samples`

```fern
<<samples>>=
function mirrored(i: i32, n: i32): i32 {
  let k = i;
  while k < 0 || k >= n {
    k = if k < 0 { -k - 1 } else { 2 * n - 1 - k };
  }
  k
}

// A plane in an array. `at` is the place of its first sample.
pub struct Plane { at: i32, stride: i32, w: i32, h: i32 }

// The five rows around row `y`, with two samples of space at each side.
function around(own five: f32[], px: [f32], p: Plane, y: i32, stride: i32): f32[] {
  let w = p.w;
  for k in 0..5 {
    let at = p.at + mirrored(y + k - 2, p.h) * p.stride;
    for x in 0..w {
      five = five.with(k * stride + 2 + x, px[at + x]);
    }
    for x in 0..2 {
      five = five.with(k * stride + 1 - x, px[at + mirrored(-1 - x, w)]);
    }
    for x in w..stride - 2 {
      five = five.with(k * stride + 2 + x, px[at + mirrored(x, w)]);
    }
  }
  five
}

// The least of the samples around four samples.
function least(five: [f32], at: i32, stride: i32): f32x4 {
  let v = __f32x4_load_view(five, at);
  for k in 0..25 {
    v = __f32x4_min(v, __f32x4_load_view(five, at + k / 5 * stride + k % 5));
  }
  v
}

function most(five: [f32], at: i32, stride: i32): f32x4 {
  let v = __f32x4_load_view(five, at);
  for k in 0..25 {
    v = __f32x4_max(v, __f32x4_load_view(five, at + k / 5 * stride + k % 5));
  }
  v
}

@inline
function sum_of(five: [f32], at: i32, stride: i32, by: [f32]): f32x4 {
  let sum = __f32x4_splat(0.0f32);
  for k in 0..5 {
    let row = at + k * stride;
    for i in 0..5 {
      sum = __f32x4_mul_add(__f32x4_load_view(five, row + i), __f32x4_splat(by[5 * k + i]), sum);
    }
  }
  sum
}
```

### `planes`

```fern
<<planes>>=
function put(own out: f32[], at: i32, step: i32, n: i32, v: f32x4): f32[] {
  let four = __f32x4_with(__alloc_f32(4), 0, v);
  for i in 0..n {
    out = out.with(at + i * step, four[i]);
  }
  out
}

// Writes the plane `a` of `px` to the plane `b` of `out`.
pub function plane(own out: f32[], b: Plane, px: [f32], a: Plane, p: header.Picture, up: i32): f32[] {
  let w = a.w;
  let from = table(p, up);
  let by: f32[][] = [];
  for oy in 0..up {
    for ox in 0..up {
      by = by.append(weights(from, ox, oy, up));
    }
  }
  // A whole number of vectors fits in the rows of the result.
  let wide = (w + 3 & -4) * up;
  let stride = (w + 3 & -4) + 4;
  let five = __alloc_f32(5 * stride);
  let rows = __alloc_f32(up * wide);
  for y in 0..a.h {
    five = around(five, px, a, y, stride);
    let x = 0;
    while x < w {
      let low = least(five, x, stride);
      let high = most(five, x, stride);
      for k in 0..up * up {
        let v = __f32x4_max(__f32x4_min(sum_of(five, x, stride, by[k]), high), low);
        rows = put(rows, k / up * wide + x * up + k % up, up, 4, v);
      }
      x += 4;
    }
    for oy in 0..up.min(b.h - y * up) {
      let to = b.at + (y * up + oy) * b.stride;
      for i in 0..b.w {
        out = out.with(to + i, rows[oy * wide + i]);
      }
    }
  }
  out
}
```
