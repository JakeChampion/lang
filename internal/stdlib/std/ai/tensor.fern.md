# Tensors and kernels

This module has the tensor value of `std/ai` and the kernels that the models are made of.

## Model

A tensor is a shape and a flat array of 32-bit floats in row-major order. A kernel reads views of floats. A row of a matrix, a head of an attention row and a row of a cache are ranges of one array. Thus a kernel reads them with no copy.

## Contracts

`dot` is the inner kernel. It checks nothing but the bounds of the two arrays, and an index outside an array stops the program. Each other function checks its shapes and returns `Error` for a wrong one.

`dot` adds four sums of four lanes each. Thus its result is not the result of a sum in order to the last bit. For values near 1, the difference from a sum in 64-bit floats is less than 2e-6 times the sum of the absolute products. `linear`, `layer_norm` and `rms_norm` have the same bound for each output value.

`softmax` subtracts the largest value before the exponent, so a large score does not give an infinity. `argmax` gives the lowest index among equal values.

`gelu` is the exact form with the error function. Its absolute error is less than 3e-7.

## Executable example

```fern test name=std-ai-tensor-example
import "std/ai/tensor";
import "std/result";

function main(): i32 {
  // Two rows of three values through a matrix with two outputs.
  let w = tensor.Tensor { shape: [2, 3], data: [1.0f32, 0.0f32, -1.0f32, 0.5f32, 0.5f32, 0.5f32] };
  let x: f32[] = [1.0f32, 2.0f32, 3.0f32, 4.0f32, 5.0f32, 6.0f32];
  let Ok(y) = tensor.linear(x, 2, w, [10.0f32, 20.0f32]) else { return 1; };
  if (y.len() != 4 || y[0] != 8.0f32 || y[1] != 23.0f32 || y[2] != 8.0f32 || y[3] != 27.5f32) { return 2; }
  let Some(at) = tensor.argmax(y) else { return 3; };
  if (at != 3) { return 4; }
  if (tensor.linear(x, 2, w, [10.0f32]).is_ok()) { return 5; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<tensor and error>>

<<dot>>

<<linear>>

<<elementwise>>

<<norms>>

<<softmax and argmax>>

<<activations>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module has the tensor value of std/ai and the kernels that the
// models are made of.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/f32";
import "std/f64";
```

### `tensor and error`

```fern
<<tensor and error>>=
// A shape and its values, in row-major order.
pub struct Tensor { shape: i32[], data: f32[] }

// The number of values that the shape of the tensor needs. -1 for a
// negative extent, and for more values than an i32 holds.
pub function (t: Tensor) count(): i32 {
  let n = 1;
  for extent in t.shape {
    if (extent < 0 || extent != 0 && n > 2147483647 / extent) {
      return -1;
    }
    n *= extent;
  }
  return n;
}

// Whether the tensor has two extents, `rows` and `cols`, and the values
// for them.
pub function (t: Tensor) is_matrix(rows: i32, cols: i32): boolean {
  return t.shape.len() == 2 && t.shape[0] == rows && t.shape[1] == cols && t.data.len() == t.count();
}

// Whether the tensor has one extent, `count`, and the values for it.
pub function (t: Tensor) is_vector(count: i32): boolean {
  return t.shape.len() == 1 && t.shape[0] == count && t.data.len() == count;
}

// A shape that a function cannot use. The string has the name of the
// function and the argument that is wrong.
pub enum Error { BadShape(string) }

pub function (e: Error) message(): string {
  match (e) {
    BadShape(what) => {
      return "tensor: " + what;
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
}

impl error.Error for Error {}

impl cmp.Display for Error {}
```

### `dot`

```fern
<<dot>>=
// The sum of `a[at_a + i] * b[at_b + i]` for the `count` values of `i`
// from 0.
pub function dot(a: [f32], at_a: i32, b: [f32], at_b: i32, count: i32): f32 {
  let s0 = __f32x4_splat(0.0f32);
  let s1 = s0;
  let s2 = s0;
  let s3 = s0;
  let i = 0;
  while (i + 16 <= count) {
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), __f32x4_load_view(b, at_b + i), s0);
    s1 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 4), __f32x4_load_view(b, at_b + i + 4), s1);
    s2 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 8), __f32x4_load_view(b, at_b + i + 8), s2);
    s3 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 12), __f32x4_load_view(b, at_b + i + 12), s3);
    i += 16;
  }
  while (i + 4 <= count) {
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), __f32x4_load_view(b, at_b + i), s0);
    i += 4;
  }
  let s = s0 + s1 + (s2 + s3);
  let sum = __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
  while (i < count) {
    sum += a[at_a + i] * b[at_b + i];
    i += 1;
  }
  return sum;
}
```

### `linear`

```fern
<<linear>>=
// Whether `len` values have `rows` rows of `width` values.
function has_rows(len: i32, rows: i32, width: i32): boolean {
  return rows >= 0 && width > 0 && len / width >= rows;
}

// `rows` rows of `x` through the matrix `w`, which has one row for each
// output value, plus `bias` when it has values. The result has `rows` rows
// of `w.shape[0]` values.
pub function linear(x: [f32], rows: i32, w: Tensor, bias: [f32]): Result[f32[], Error] {
  if (w.shape.len() != 2 || !w.is_matrix(w.shape[0], w.shape[1])) {
    return Err(BadShape("linear: the weights are not a matrix"));
  }
  let outs = w.shape[0];
  let ins = w.shape[1];
  if (!has_rows(x.len(), rows, ins)) {
    return Err(BadShape("linear: the input does not have the rows for the matrix"));
  }
  if (bias.len() != 0 && bias.len() != outs) {
    return Err(BadShape("linear: the bias does not have one value for each output"));
  }
  if (rows as i64 * (outs as i64) > 2147483647i64) {
    return Err(BadShape("linear: the result has too many values"));
  }
  // Each row of the matrix is read one time for all the rows of `x`.
  let out = __alloc_f32(rows * outs);
  for o in 0..outs {
    for row in 0..rows {
      let sum = dot(x, row * ins, w.data, o * ins, ins);
      if (bias.len() > 0) {
        sum += bias[o];
      }
      out = out.with(row * outs + o, sum);
    }
  }
  return Ok(out);
}
```

### `elementwise`

```fern
<<elementwise>>=
// `a` with the value of `b` at the same index added to each value.
pub function add(own a: f32[], b: [f32]): Result[f32[], Error] {
  if (a.len() != b.len()) {
    return Err(BadShape("add: the two inputs do not have the same length"));
  }
  for i in 0..a.len() {
    a = a.with(i, a[i] + b[i]);
  }
  return Ok(a);
}
```

### `norms`

```fern
<<norms>>=
// The mean of the `width` values of `x` from the index `from`, and 1 over
// the root of their variance plus `eps`.
function moments(x: [f32], from: i32, width: i32, eps: f32): (f32, f32) {
  let mean = 0.0f32;
  for i in 0..width {
    mean += x[from + i];
  }
  mean /= width as f32;
  let spread = 0.0f32;
  for i in 0..width {
    let d = x[from + i] - mean;
    spread += d * d;
  }
  return (mean, 1.0f32 / (spread / (width as f32) + eps).sqrt());
}

// Each row of `width` values of `x` gets a mean of 0 and a variance of 1.
// Then each value is multiplied by the value of `gain` at its index, and
// the value of `bias` is added when `bias` has values. `eps` is added to
// the variance.
pub function layer_norm(x: [f32], width: i32, gain: [f32], bias: [f32], eps: f32): Result[f32[], Error] {
  if (width <= 0 || x.len() % width != 0) {
    return Err(BadShape("layer_norm: the input is not rows of the width"));
  }
  if (gain.len() != width || bias.len() != 0 && bias.len() != width) {
    return Err(BadShape("layer_norm: the gain or the bias does not have the width"));
  }
  let out: f32[] = [];
  for row in 0..x.len() / width {
    let from = row * width;
    let (mean, scale) = moments(x, from, width, eps);
    for i in 0..width {
      let y = (x[from + i] - mean) * scale * gain[i];
      if (bias.len() > 0) {
        y += bias[i];
      }
      out = out.append(y);
    }
  }
  return Ok(out);
}

// Each row of `width` values of `x` is divided by the root of the mean of
// its squares plus `eps`. Then each value is multiplied by the value of
// `gain` at its index.
pub function rms_norm(x: [f32], width: i32, gain: [f32], eps: f32): Result[f32[], Error] {
  if (width <= 0 || x.len() % width != 0) {
    return Err(BadShape("rms_norm: the input is not rows of the width"));
  }
  if (gain.len() != width) {
    return Err(BadShape("rms_norm: the gain does not have the width"));
  }
  let out: f32[] = [];
  for row in 0..x.len() / width {
    let from = row * width;
    let scale = 1.0f32 / (dot(x, from, x, from, width) / (width as f32) + eps).sqrt();
    for i in 0..width {
      out = out.append(x[from + i] * scale * gain[i]);
    }
  }
  return Ok(out);
}
```

### `softmax and argmax`

```fern
<<softmax and argmax>>=
// `x` with the `count` values from the index `from` changed to their
// shares: each one is positive, and their sum is 1.
pub function softmax(own x: f32[], from: i32, count: i32): Result[f32[], Error] {
  if (from < 0 || count <= 0 || from > x.len() || count > x.len() - from) {
    return Err(BadShape("softmax: the range is not inside the input"));
  }
  let top = x[from];
  for i in 1..count {
    top = top.max(x[from + i]);
  }
  let total = 0.0f32;
  for i in 0..count {
    let e = (x[from + i] - top).exp();
    x = x.with(from + i, e);
    total += e;
  }
  for i in 0..count {
    x = x.with(from + i, x[from + i] / total);
  }
  return Ok(x);
}

// The index of the largest value of `x`. None for no values.
pub function argmax(x: [f32]): Option[i32] {
  if (x.len() == 0) {
    return None;
  }
  let at = 0;
  for i in 1..x.len() {
    if (x[i] > x[at]) {
      at = i;
    }
  }
  return Some(at);
}
```

### `activations`

```fern
<<activations>>=
// x times the logistic function of x.
pub function silu(x: f32): f32 {
  return x / (1.0f32 + (-x).exp());
}

// The complement of the error function. Its relative error is less than
// 1.2e-7.
function erfc(x: f64): f64 {
  let z = x.abs();
  let t = 1.0 / (1.0 + 0.5 * z);
  let poly = -1.26551223 + t * (1.00002368 + t * (0.37409196 + t * (0.09678418 + t * (-0.18628806 + t * (0.27886807 + t * (-1.13520398 + t * (1.48851587 + t * (-0.82215223 + t * 0.17087277))))))));
  let got = t * (poly - z * z).exp();
  if (x >= 0.0) {
    return got;
  }
  return 2.0 - got;
}

// x times the normal distribution function of x.
pub function gelu(x: f32): f32 {
  let wide = x as f64;
  return (0.5 * wide * erfc(-wide * 0.7071067811865476)) as f32;
}
```
