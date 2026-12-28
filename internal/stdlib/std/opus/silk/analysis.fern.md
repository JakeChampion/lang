# SILK signal analysis

This module holds the linear prediction kernels of the SILK encoder.
Each sum uses 64-bit floats and each stored result uses 32-bit floats, in the order of operations of libopus.
An argument `at` is the index of the first value.

The implementation derives from `burg_modified_FLP.c`, `schur_FLP.c`, `k2a_FLP.c`, `warped_autocorrelation_FLP.c`, `apply_sine_window_FLP.c` and the other small files of `silk/float` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK linear prediction kernels.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/f64";

<<sums>>
<<filters>>
<<prediction>>
<<burg>>
```

## Sums

```fern
<<sums>>=
pub function zeros(count: i32): f32[] {
  let out: f32[] = [];
  for _ in 0..count {
    out = out.append(0.0f32);
  }
  return out;
}

pub function part(x: [f32], at: i32, count: i32): f32[] {
  let out: f32[] = [];
  for i in at..at + count {
    out = out.append(x[i]);
  }
  return out;
}

// The nearest integer, with a half to the even one.
pub function nearest(x: f32): i32 {
  return (x as f64).rint() as i32;
}

// Four products at a time, because the order of the additions sets the
// last bits of the result.
pub function inner_product(x: [f32], xa: i32, y: [f32], ya: i32, count: i32): f64 {
  let sum = 0.0;
  let i = 0;
  while (i < count - 3) {
    sum += x[xa + i] as f64 * (y[ya + i] as f64) + x[xa + i + 1] as f64 * (y[ya + i + 1] as f64) + x[xa + i + 2] as f64 * (y[ya + i + 2] as f64) + x[xa + i + 3] as f64 * (y[ya + i + 3] as f64);
    i += 4;
  }
  while (i < count) {
    sum += x[xa + i] as f64 * (y[ya + i] as f64);
    i += 1;
  }
  return sum;
}

pub function energy(x: [f32], at: i32, count: i32): f64 {
  return inner_product(x, at, x, at, count);
}

// The correlation of `count` values at the lags 0 to `order`.
pub function autocorrelation(x: [f32], count: i32, order: i32): f32[] {
  let out: f32[] = [];
  for lag in 0..order + 1 {
    out = out.append(inner_product(x, 0, x, lag, count - lag) as f32);
  }
  return out;
}

// The correlation of `x` on a frequency axis that `warping` bends. `order`
// is even.
pub function warped_autocorrelation(x: [f32], warping: f32, order: i32): f32[] {
  let w = warping as f64;
  let state: f64[] = [];
  let sums: f64[] = [];
  for _ in 0..order + 1 {
    state = state.append(0.0);
    sums = sums.append(0.0);
  }
  for sample in x {
    let first = sample as f64;
    let value = first;
    let current = state[0];
    for i in 0..order {
      let next = state[i + 1];
      let following = current + w * next - w * value;
      state = state.with(i, value);
      sums = sums.with(i, sums[i] + first * value);
      current = next;
      value = following;
    }
    state = state.with(order, value);
    sums = sums.with(order, sums[order] + first * value);
  }
  let out: f32[] = [];
  for sum in sums {
    out = out.append(sum as f32);
  }
  return out;
}
```

## Filters

```fern
<<filters>>=
// Appends `count` values with a sine slope: from 0 to 1, or from 1 to 0
// when `falling`. `count` is a multiple of 4.
pub function sine_window(own out: f32[], x: [f32], at: i32, count: i32, falling: boolean): f32[] {
  let step = 3.1415926536f32 / ((count + 1) as f32);
  let c = 2.0f32 - step * step;
  let s0 = if (falling) { 1.0f32 } else { 0.0f32 };
  let s1 = if (falling) { 0.5f32 * c } else { step };
  for k in 0..count / 4 {
    let i = at + 4 * k;
    out = out.append(x[i] * 0.5f32 * (s0 + s1)).append(x[i + 1] * s1);
    s0 = c * s1 - s0;
    out = out.append(x[i + 2] * 0.5f32 * (s1 + s0)).append(x[i + 3] * s0);
    s1 = c * s0 - s1;
  }
  return out;
}

// The prediction error of `count` values. The first values, which have no
// history, are 0.
pub function residual(x: [f32], at: i32, coefficients: [f32], count: i32): f32[] {
  let order = coefficients.len();
  let out = zeros(order);
  let i = at + order;
  // Four values at one time, each with its products in the order of the loop
  // below, so the results are the same.
  while (i + 4 <= at + count) {
    let prediction = __f32x4_load_view(x, i - 1) * __f32x4_splat(coefficients[0]);
    for j in 1..order {
      prediction += __f32x4_load_view(x, i - 1 - j) * __f32x4_splat(coefficients[j]);
    }
    let v = __f32x4_load_view(x, i) - prediction;
    out = out.append(__f32x4_lane(v, 0)).append(__f32x4_lane(v, 1)).append(__f32x4_lane(v, 2)).append(__f32x4_lane(v, 3));
    i += 4;
  }
  while (i < at + count) {
    let prediction = x[i - 1] * coefficients[0];
    for j in 1..order {
      prediction += x[i - 1 - j] * coefficients[j];
    }
    out = out.append(x[i] - prediction);
    i += 1;
  }
  return out;
}

// Moves the poles of a filter towards the origin.
pub function expand_bandwidth(own coefficients: f32[], chirp: f32): f32[] {
  let factor = chirp;
  for i in 0..coefficients.len() {
    coefficients = coefficients.with(i, coefficients[i] * factor);
    factor *= chirp;
  }
  return coefficients;
}
```

## Prediction

```fern
<<prediction>>=
// The reflection coefficients for a correlation, and the residual energy.
pub function schur(correlation: [f32], order: i32): (f32[], f32) {
  let a: f64[] = [];
  let b: f64[] = [];
  for value in correlation {
    a = a.append(value as f64);
    b = b.append(value as f64);
  }
  let out: f32[] = [];
  for k in 0..order {
    let floor = 1.0e-9f32 as f64;
    let reflection = -a[k + 1] / (if (b[0] > floor) { b[0] } else { floor });
    out = out.append(reflection as f32);
    for n in 0..order - k {
      let x = a[n + k + 1];
      let y = b[n];
      a = a.with(n + k + 1, x + y * reflection);
      b = b.with(n, y + x * reflection);
    }
  }
  return (out, b[0] as f32);
}

// The prediction filter for reflection coefficients.
pub function to_filter(reflection: [f32]): f32[] {
  let out = zeros(reflection.len());
  for k in 0..reflection.len() {
    let r = reflection[k];
    for n in 0..k + 1 >> 1 {
      let x = out[n];
      let y = out[k - n - 1];
      out = out.with(n, x + y * r).with(k - n - 1, y + x * r);
    }
    out = out.with(k, -r);
  }
  return out;
}
```

## Burg

`burg` finds the filter of `order` that predicts `blocks` blocks of `length` values from `at`.
It stops when the prediction gain reaches `1 / min_inverse_gain`.
The second result is the energy of the prediction error.

```fern
<<burg>>=
const CONDITIONING: f32 = 1.0e-5f32;

struct Rows { first: f64[], last: f64[], forward: f64[], backward: f64[] }

// Moves the correlation rows to the next order `n`.
function next_rows(own rows: Rows, x: [f32], at: i32, length: i32, blocks: i32, n: i32, filter: [f64]): Rows {
  let Rows { first, last, forward, backward } = rows;
  for s in 0..blocks {
    let start = at + s * length;
    let end = start + length;
    let head = x[start + n];
    let tail = x[end - n - 1];
    let a = head as f64;
    let b = tail as f64;
    for k in 0..n {
      let before = x[start + n - k - 1];
      let after = x[end - n + k];
      first = first.with(k, first[k] - (head * before) as f64);
      last = last.with(k, last[k] - (tail * after) as f64);
      a += before as f64 * filter[k];
      b += after as f64 * filter[k];
    }
    for k in 0..n + 1 {
      forward = forward.with(k, forward[k] - a * (x[start + n - k] as f64));
      backward = backward.with(k, backward[k] - b * (x[end - n + k - 1] as f64));
    }
  }
  let a = first[n];
  let b = last[n];
  for k in 0..n {
    a += last[n - k - 1] * filter[k];
    b += first[n - k - 1] * filter[k];
  }
  return Rows { first: first, last: last, forward: forward.append(a), backward: backward.append(b) };
}

// The reflection coefficient of order `n`, and the correlation that sets
// its sign.
function reflection_of(rows: Rows, n: i32, filter: [f64]): (f64, f64) {
  let cross = rows.backward[n + 1];
  let behind = rows.backward[0];
  let ahead = rows.forward[0];
  for k in 0..n {
    cross += rows.backward[n - k] * filter[k];
    behind += rows.backward[k + 1] * filter[k];
    ahead += rows.forward[k + 1] * filter[k];
  }
  return (-2.0 * cross / (ahead + behind), cross);
}

function raise_order(own filter: f64[], n: i32, reflection: f64): f64[] {
  for k in 0..n + 1 >> 1 {
    let x = filter[k];
    let y = filter[n - k - 1];
    filter = filter.with(k, x + reflection * y).with(n - k - 1, y + reflection * x);
  }
  return filter.append(reflection);
}

function negated(filter: [f64], order: i32): f32[] {
  let out: f32[] = [];
  for k in 0..order {
    out = out.append(if (k < filter.len()) { (-filter[k]) as f32 } else { -0.0f32 });
  }
  return out;
}

pub function burg(x: [f32], at: i32, min_inverse_gain: f32, length: i32, blocks: i32, order: i32): (f32[], f32) {
  let conditioning = CONDITIONING as f64;
  let total = energy(x, at, blocks * length);
  let first: f64[] = [];
  for n in 1..order + 1 {
    let sum = 0.0;
    for s in 0..blocks {
      let start = at + s * length;
      sum += inner_product(x, start, x, start + n, length - n);
    }
    first = first.append(sum);
  }
  let start = total + conditioning * total + 1.0e-9f32 as f64;
  let rows = Rows { first: first, last: first, forward: [start], backward: [start] };
  let filter: f64[] = [];
  let inverse_gain = 1.0;
  let floor = min_inverse_gain as f64;
  for n in 0..order {
    rows = next_rows(rows, x, at, length, blocks, n, filter);
    let (reflection, cross) = reflection_of(rows, n, filter);
    let next = inverse_gain * (1.0 - reflection * reflection);
    if (next <= floor) {
      let limit = (1.0 - floor / inverse_gain).sqrt();
      filter = raise_order(filter, n, if (cross > 0.0) { -limit } else { limit });
      for s in 0..blocks {
        total -= energy(x, at + s * length, order);
      }
      return (negated(filter, order), (total * floor) as f32);
    }
    inverse_gain = next;
    filter = raise_order(filter, n, reflection);
    let Rows { first: a, last: b, forward, backward } = rows;
    for k in 0..n + 2 {
      let ahead = forward[k];
      let behind = backward[n + 1 - k];
      forward = forward.with(k, ahead + reflection * behind);
      backward = backward.with(n + 1 - k, behind + reflection * ahead);
    }
    rows = Rows { first: a, last: b, forward: forward, backward: backward };
  }
  let error = rows.forward[0];
  let squares = 1.0;
  for k in 0..order {
    error += rows.forward[k + 1] * filter[k];
    squares += filter[k] * filter[k];
  }
  error -= conditioning * total * squares;
  return (negated(filter, order), error as f32);
}
```
