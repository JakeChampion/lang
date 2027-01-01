# Tensors and kernels

This module has the tensor value of `std/ai` and the kernels that the models are made of.

## Model

A tensor is a shape and its values in row-major order. The values are a flat array of 32-bit floats. A matrix can have BF16 values as bytes in their place: a BF16 value is the high 16 bits of a 32-bit float, so the matrix uses half the memory. A matrix can also have its 32-bit floats as the bytes of a file that the program maps. The values in a file can also be F16 values: the 16-bit floats of IEEE 754, 2 bytes for each value. `linear` reads each form, and `at` gives one value of each form.

A matrix can also have its values in blocks of 32 values. This is the type Q8_0 of a GGUF file. A block has 34 bytes: a scale as an F16 value, then one signed byte for each value. A value is its byte times the scale of its block.

A matrix of blocks uses 8.5 bits for each value. Each row has a multiple of 32 values. `blocks_of` makes the blocks of 32-bit floats.

A matrix can also have small blocks. This is the type Q4_0 of a GGUF file. A small block has 18 bytes: a scale as an F16 value, then 16 bytes for 32 values of 4 bits. The low half of byte `k` is value `k`, and the high half is value `16 + k`. A value is its 4 bits less 8, times the scale of its block. Such a matrix uses 4.5 bits for each value.

A kernel reads views of floats. A row of a matrix, a head of an attention row and a row of a cache are ranges of one array. Thus a kernel reads them with no copy.

## Contracts

`dot` is the inner kernel. It checks nothing but the bounds of the two arrays, and an index outside an array stops the program. Each other function checks its shapes and returns `Error` for a wrong one.

`linear` on a matrix of BF16 values gives the result for the 32-bit floats with those high halves. A kernel of the runtime makes the sums. It adds the products in a different order, with the same bound, and each product and its sum round one time. The result has the same bits on each target. An output value of a row does not change with the rows that are with it.

`linear` on a matrix of F16 values makes its products and its sums in 16-bit floats. Thus its result is less exact than the result for 32-bit floats: the difference is less than 1e-3 times (1 + `ins` / 16) times the sum of the absolute products. `ins` is the number of values in a row of the matrix. A value of the input that is too large for F16 becomes an infinity.

`linear` on a matrix of blocks makes blocks of the input also. The step of a block of the input is the largest absolute value of its 32 values, divided by 127. `linear` rounds each value to a whole number of steps, and it keeps the step as an F16 value. The products of the bytes are whole numbers with no error.

Thus the result differs from the result for the exact input by the error of the steps. For each block, the bound is 0.57 of a step times the sum of the absolute weights of the block: half a step for a value, and the rest for the step as an F16 value. `blocks_of` has the same step for the values of a matrix. `linear` on a matrix of small blocks makes the same blocks of the input, with the same bound. The result has the same bits on each target. An output value of a row does not change with the rows that are with it.

For a matrix of F16 values, the result has the same bits on each target. An output value of a row does not change with the rows that are with it. `reads_half_fast` tells whether the processor has the instructions for this form. On a target without them, the matrix of 32-bit floats is faster.

`head_dots` and `head_sums` give the same bits on each target and for each count of processors. A sum of `head_dots` has 16 parts, one for each place in a run of 16 numbers. A number of `head_sums` gets its products in the sequence of the values. Neither joins a product and a sum into one operation.

`attend` is the attention of rows of queries. It divides the rows by the root of the size of a head and takes `head_dots`. Then it applies `softmax` to the scores of each head and takes `head_sums`. It gives 64 rows to the two functions together, so that a processor reads the keys of a head one time for more than one row. An output value of a row does not change with the rows that are with it. `by_head` puts rows of keys or of values in the order that these functions read.

`dot` adds four sums of four lanes each. Thus its result is not the result of a sum in order to the last bit. For values near 1, the difference from a sum in 64-bit floats is less than 2e-6 times the sum of the absolute products. `linear`, `layer_norm` and `rms_norm` have the same bound for each output value.

`linear` on a matrix of 32-bit floats reads 4 rows of the input for each pass through a row of the matrix. A block of rows of the input stays in the cache while the matrix goes through it. For a matrix with 4 outputs or more, an output value of a row does not change with the rows that are with it. Thus two programs that divide the rows in different ways get the same values.

`linear` gives the same values for a matrix in a file and for the same matrix of 32-bit floats in memory. On arm64 it reads 2 rows of a matrix in a file for each pass, and the values are the same.

`softmax` subtracts the largest value before the exponent, so a large score does not give an infinity. `argmax` gives the lowest index among equal values.

`silus` gives each value of a view times its logistic function. Its relative error is less than 5e-7 for a value above -80. A result does not change with the place of its value in the view.

`gelu` is the exact form with the error function. Its absolute error is less than 3e-7. A result that a 32-bit float can only hold as a subnormal value is 0. Some processors are much slower with subnormal values, and such a result is less than 1.2e-38 from 0. `gelus` gives `gelu` of each value of a view, 4 lanes at a time, which is much faster. Its error is less than 3e-7 times the larger of 1 and the absolute value. A result does not change with the place of its value in the view.

`gelu_tanhs` gives the approximation of `gelu` that some models have: each value times the logistic function of `1.5957691216 * (x + 0.044715 * x * x * x)`. Its relative error is less than 1e-6.

## Executable example

```fern test name=std-ai-tensor-example
import "std/ai/tensor";
import "std/result";

function main(): i32 {
  // Two rows of three values through a matrix with two outputs.
  let w = tensor.of([2, 3], [1.0f32, 0.0f32, -1.0f32, 0.5f32, 0.5f32, 0.5f32]);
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
import "std/i32";
import "std/u32";
```

### `tensor and error`

```fern
<<tensor and error>>=
// A shape and its values, in row-major order. The values are in `data`, or
// they are in `half` as BF16: two bytes for each value, which are the high
// 16 bits of the `f32` value with the low byte first. Or they are in
// `file` from the byte `start`: four bytes for each `f32` value, with the
// low byte first. When `narrow` is true, `file` has two bytes for each
// value: an F16 value of IEEE 754. `file` is "" when the values are not
// there. Or the values are in `blocks`: 34 bytes for each 32 values,
// which are a scale as an F16 value and one signed byte for each value.
// Or the values are in `nibbles`: 18 bytes for each 32 values, which are
// a scale as an F16 value and 4 bits for each value.
pub struct Tensor { shape: i32[], data: f32[], half: u8[], file: string, start: i32, narrow: bool, blocks: u8[], nibbles: u8[] }

// The tensor with the shape `shape` and the values `data`.
pub function of(shape: i32[], data: f32[]): Tensor {
  Tensor { shape: shape, data: data, half: [], file: "", start: 0, narrow: false, blocks: [], nibbles: [] }
}

// The tensor with the shape `shape` and the BF16 values `half`.
pub function of_half(shape: i32[], half: u8[]): Tensor {
  Tensor { shape: shape, data: [], half: half, file: "", start: 0, narrow: false, blocks: [], nibbles: [] }
}

// The tensor with the shape `shape` and the F32 values of `file` from the
// byte `start`. `file` can be a file that the program maps, and then the
// values use no memory of the program.
pub function of_file(shape: i32[], file: string, start: i32): Tensor {
  Tensor { shape: shape, data: [], half: [], file: file, start: start, narrow: false, blocks: [], nibbles: [] }
}

// `of_file` for F16 values.
pub function of_half_file(shape: i32[], file: string, start: i32): Tensor {
  Tensor { shape: shape, data: [], half: [], file: file, start: start, narrow: true, blocks: [], nibbles: [] }
}

// The values of one block, and the bytes of one block.
const PACK: i32 = 32;

const PACKED: i32 = 34;

// The tensor with the shape `shape` and the blocks `blocks`. The last
// extent of the shape is a multiple of 32.
pub function of_blocks(shape: i32[], blocks: u8[]): Tensor {
  Tensor { shape: shape, data: [], half: [], file: "", start: 0, narrow: false, blocks: blocks, nibbles: [] }
}

// The bytes of a small block.
const SMALL: i32 = 18;

// The tensor with the shape `shape` and the small blocks `nibbles`. The
// last extent of the shape is a multiple of 32.
pub function of_nibbles(shape: i32[], nibbles: u8[]): Tensor {
  Tensor { shape: shape, data: [], half: [], file: "", start: 0, narrow: false, blocks: [], nibbles: nibbles }
}

// Whether `linear` is faster for a matrix of F16 values than for the same
// matrix of F32 values.
pub function reads_half_fast(): bool {
  target_arch() == "arm64"
}

// The value of the F16 bits `bits`.
pub function half_value(bits: i32): f32 {
  let sign = (bits & 32768) << 16;
  let rest = (bits & 32767) << 13;
  if (bits & 31744) == 31744 {
    return f32_from_bits(sign | rest | 2139095040);
  }
  // The exponent of `rest` is 112 too small, also for a subnormal value.
  f32_from_bits(sign | f32_bits(f32_from_bits(rest) * 5192296858534827628530496329220096.0f32))
}

// The F32 value at the byte `b` of `bytes`.
function wide_at(bytes: [u8], b: i32): f32 {
  f32_from_bits(bytes[b] as i32 | bytes[b + 1] as i32 << 8 | bytes[b + 2] as i32 << 16 | bytes[b + 3] as i32 << 24)
}

// The value `i` of the BF16 values `half`.
function half_at(half: [u8], i: i32): f32 {
  f32_from_bits(half[2 * i] as i32 << 16 | half[2 * i + 1] as i32 << 24)
}

// The scale of the block that starts at the byte `at` of `blocks`.
function scale_at(blocks: [u8], at: i32): f32 {
  half_value(blocks[at] as i32 | blocks[at + 1] as i32 << 8)
}

// The value of the byte `b` as a signed number.
function signed(b: u8): i32 {
  (b as i32 ^ 128) - 128
}

// The value at the index `i` of the row-major order.
pub function (t: Tensor) at(i: i32): f32 {
  if t.blocks.len() > 0 {
    let at = i / PACK * PACKED;
    return scale_at(t.blocks, at) * (signed(t.blocks[at + 2 + i % PACK]) as f32);
  }
  if t.nibbles.len() > 0 {
    let at = i / PACK * SMALL;
    let k = i % PACK;
    let both = t.nibbles[at + 2 + k % 16] as i32;
    let four = if k < 16 { both & 15 } else { both >> 4 };
    return scale_at(t.nibbles, at) * ((four - 8) as f32);
  }
  if t.half.len() > 0 {
    return half_at(t.half, i);
  }
  if t.narrow {
    let bytes = t.file.as_bytes();
    return half_value(bytes[t.start + 2 * i] as i32 | bytes[t.start + 2 * i + 1] as i32 << 8);
  }
  if t.file.len() > 0 {
    return wide_at(t.file.as_bytes(), t.start + 4 * i);
  }
  t.data[i]
}

// Whether the blocks are the only form of the tensor, `blocks` has the
// blocks for the `n` values of the shape, and each row is a number of
// blocks.
function (t: Tensor) has_blocks(n: i32): bool {
  let last = if t.shape.len() > 0 { t.shape[t.shape.len() - 1] } else { 1 };
  let alone = t.data.len() == 0 && t.half.len() == 0 && t.file.len() == 0 && t.nibbles.len() == 0;
  alone && last % PACK == 0 && t.blocks.len() / PACKED == n / PACK && t.blocks.len() % PACKED == 0
}

// `has_blocks` for the small blocks of `nibbles`.
function (t: Tensor) has_nibbles(n: i32): bool {
  let last = if t.shape.len() > 0 { t.shape[t.shape.len() - 1] } else { 1 };
  let alone = t.data.len() == 0 && t.half.len() == 0 && t.file.len() == 0 && t.blocks.len() == 0;
  alone && last % PACK == 0 && t.nibbles.len() / SMALL == n / PACK && t.nibbles.len() % SMALL == 0
}

// Whether the file is the only form of the tensor, and it has the `n`
// values of the shape from `start`.
function (t: Tensor) has_file(n: i32): bool {
  t.data.len() == 0 && t.half.len() == 0 && t.start >= 0 && t.start <= t.file.len() && n <= (t.file.len() - t.start) / (if t.narrow { 2 } else { 4 })
}

// Whether the tensor has one value for each value of its shape, in one
// form.
function (t: Tensor) is_full(): bool {
  let n = t.count();
  if n < 0 {
    return false;
  }
  if t.blocks.len() > 0 {
    return t.has_blocks(n);
  }
  if t.nibbles.len() > 0 {
    return t.has_nibbles(n);
  }
  if t.file.len() > 0 {
    return t.has_file(n);
  }
  t.data.len() == n && t.half.len() == 0 || t.data.len() == 0 && t.half.len() / 2 == n && t.half.len() % 2 == 0
}

// The number of values that the shape of the tensor needs. -1 for a
// negative extent, and for more values than an i32 holds.
pub function (t: Tensor) count(): i32 {
  let n = 1;
  for extent in t.shape {
    if extent < 0 || extent != 0 && n > 2147483647 / extent {
      return -1;
    }
    n *= extent;
  }
  n
}

// Whether the tensor has two extents, `rows` and `cols`, and the values
// for them.
pub function (t: Tensor) is_matrix(rows: i32, cols: i32): bool {
  t.shape.len() == 2 && t.shape[0] == rows && t.shape[1] == cols && t.is_full()
}

// Whether the tensor has one extent, `count`, and the values for it in
// `data`.
pub function (t: Tensor) is_vector(count: i32): bool {
  t.shape.len() == 1 && t.shape[0] == count && t.data.len() == count
}

// A shape that a function cannot use. The string has the name of the
// function and the argument that is wrong.
pub enum Error { BadShape(string) }

pub function (e: Error) message(): string {
  match e {
    BadShape(what) => {
      return "tensor: " + what;
    }
  }
}

pub function (e: Error) to_string(): string {
  e.message()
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
  while i + 16 <= count {
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), __f32x4_load_view(b, at_b + i), s0);
    s1 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 4), __f32x4_load_view(b, at_b + i + 4), s1);
    s2 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 8), __f32x4_load_view(b, at_b + i + 8), s2);
    s3 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 12), __f32x4_load_view(b, at_b + i + 12), s3);
    i += 16;
  }
  while i + 4 <= count {
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), __f32x4_load_view(b, at_b + i), s0);
    i += 4;
  }
  let s = s0 + s1 + (s2 + s3);
  let sum = __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
  while i < count {
    sum += a[at_a + i] * b[at_b + i];
    i += 1;
  }
  sum
}

// For each of the `heads` heads of the row `q`, the sum of the products
// with each of the first `count` keys of its head of `k`. `k` has `span`
// places for each of its heads, and the keys of one head are together. A
// query head reads the head of the keys with the number
// `head / (heads / kv_heads)`. The result has `count` sums for each head of
// `q`. The work runs in a kernel of the runtime, on more than one processor
// when it is large. A wrong shape stops the program.
pub function head_dots(q: [f32], k: [f32], heads: i32, span: i32, count: i32): f32[] {
  __attend_dots(q, k, heads, span, count)
}

// For each of the `heads` heads, the sum of the values of its head of `v`,
// each times its weight. `weights` has the weights of each head together,
// and `v` has the shape of the keys of `head_dots`, with `dim` numbers for
// a value. The result has `dim` numbers for each head. A wrong shape stops
// the program.
pub function head_sums(weights: [f32], v: [f32], heads: i32, span: i32, dim: i32): f32[] {
  __attend_sums(weights, v, heads, span, dim)
}

// The rows of queries that `attend` gives to the kernels together. The
// keys of one head then stay in the cache of the processor for more than
// one row, and the scores of the rows take little memory.
const TOGETHER: i32 = 64;

// The attention of the rows of queries `q` to `count` keys. A row has
// `heads` heads of `dim` values. `k` and `v` have the shape that
// `head_dots` reads, with `span` places for each head. Each row reads
// `more` keys more than the row before it: 0 when each row reads the same
// keys, and 1 when a row reads its own key and those before it. The result
// has one row of `heads * dim` values for each row of `q`.
pub function attend(q: [f32], heads: i32, dim: i32, k: [f32], v: [f32], span: i32, count: i32, more: i32): Result[f32[], Error] {
  let wide = heads * dim;
  if wide <= 0 || q.len() % wide != 0 {
    return Err(BadShape("attend: the queries are not rows of the heads"));
  }
  let rows = q.len() / wide;
  let out = __alloc_f32(q.len());
  let first = 0;
  while first < rows {
    let some = if rows - first < TOGETHER { rows - first } else { TOGETHER };
    let sums = attend_some(q[first * wide:(first + some) * wide], some, heads, dim, k, v, span, count + first * more, more)?;
    out = by_row(out, first * wide, sums, some, heads, dim);
    first += some;
  }
  Ok(out)
}

// `attend` for `rows` rows together. The kernels read the queries of one
// head for all the rows as `rows` heads that share the keys of that head.
// Thus the result has the rows of one head together.
function attend_some(q: [f32], rows: i32, heads: i32, dim: i32, k: [f32], v: [f32], span: i32, count: i32, more: i32): Result[f32[], Error] {
  let scale = 1.0f32 / (dim as f32).sqrt();
  let asks = by_head(__alloc_f32(q.len()), 0, rows, 0, q, rows, heads, dim);
  for i in 0..asks.len() {
    asks = asks.with(i, asks[i] * scale);
  }
  let most = count + (rows - 1) * more;
  let scores = head_dots(asks, k, heads * rows, span, most);
  for ask in 0..heads * rows {
    // A key after the last one of the row has the weight 0.
    let own_count = count + ask % rows * more;
    scores = softmax(scores, ask * most, own_count)?;
    for i in own_count..most {
      scores = scores.with(ask * most + i, 0.0f32);
    }
  }
  Ok(head_sums(scores, v, heads * rows, span, dim))
}

// `to` with `rows` rows from the index `at`, where a row has its heads in
// sequence. `x` has the rows of one head together.
function by_row(own to: f32[], at: i32, x: [f32], rows: i32, heads: i32, dim: i32): f32[] {
  for head in 0..heads {
    for row in 0..rows {
      let from = (head * rows + row) * dim;
      let start = at + (row * heads + head) * dim;
      for i in 0..dim {
        to = to.with(start + i, x[from + i]);
      }
    }
  }
  to
}

// `to` with the `rows` rows `x` of keys or of values, as `attend` reads
// them: the keys of one head are together, from `base`. A row of `x` has
// its `heads` heads of `dim` values in sequence. The row `i` becomes the
// key `first + i` of each head.
pub function by_head(own to: f32[], base: i32, span: i32, first: i32, x: [f32], rows: i32, heads: i32, dim: i32): f32[] {
  for head in 0..heads {
    let at = base + (head * span + first) * dim;
    for row in 0..rows {
      let from = (row * heads + head) * dim;
      for i in 0..dim {
        to = to.with(at + row * dim + i, x[from + i]);
      }
    }
  }
  to
}

// The sums of `dot` for 4 runs of `a` with the same `count` values of
// `b` from `at_b`. The runs start at `at_a`, `step` values apart. One
// pass reads the values of `b` for the 4 sums.
pub function dot4(a: [f32], at_a: i32, step: i32, b: [f32], at_b: i32, count: i32): (f32, f32, f32, f32) {
  let p0 = __f32x4_splat(0.0f32);
  let p1 = p0;
  let q0 = p0;
  let q1 = p0;
  let r0 = p0;
  let r1 = p0;
  let s0 = p0;
  let s1 = p0;
  let at_q = at_a + step;
  let at_r = at_q + step;
  let at_s = at_r + step;
  let i = 0;
  while i + 8 <= count {
    let b0 = __f32x4_load_view(b, at_b + i);
    let b1 = __f32x4_load_view(b, at_b + i + 4);
    p0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), b0, p0);
    p1 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 4), b1, p1);
    q0 = __f32x4_mul_add(__f32x4_load_view(a, at_q + i), b0, q0);
    q1 = __f32x4_mul_add(__f32x4_load_view(a, at_q + i + 4), b1, q1);
    r0 = __f32x4_mul_add(__f32x4_load_view(a, at_r + i), b0, r0);
    r1 = __f32x4_mul_add(__f32x4_load_view(a, at_r + i + 4), b1, r1);
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_s + i), b0, s0);
    s1 = __f32x4_mul_add(__f32x4_load_view(a, at_s + i + 4), b1, s1);
    i += 8;
  }
  let p = p0 + p1;
  let q = q0 + q1;
  let r = r0 + r1;
  let s = s0 + s1;
  let sp = __f32x4_lane(p, 0) + __f32x4_lane(p, 1) + __f32x4_lane(p, 2) + __f32x4_lane(p, 3);
  let sq = __f32x4_lane(q, 0) + __f32x4_lane(q, 1) + __f32x4_lane(q, 2) + __f32x4_lane(q, 3);
  let sr = __f32x4_lane(r, 0) + __f32x4_lane(r, 1) + __f32x4_lane(r, 2) + __f32x4_lane(r, 3);
  let ss = __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
  while i < count {
    let v = b[at_b + i];
    sp += a[at_a + i] * v;
    sq += a[at_q + i] * v;
    sr += a[at_r + i] * v;
    ss += a[at_s + i] * v;
    i += 1;
  }
  (sp, sq, sr, ss)
}

// The values of `x` in one block of rows of `linear_full`.
const BLOCK: i32 = 131072;

// The sums of 4 rows of `x` from the row `row` with the row `o` of the
// matrix `w`, which has its values in `data` or in `file`.
function four_rows(x: [f32], row: i32, w: Tensor, o: i32): (f32, f32, f32, f32) {
  let ins = w.shape[1];
  if w.file.len() > 0 {
    return dot4_file(x, row * ins, ins, w.file.as_bytes(), w.start + 4 * o * ins, ins);
  }
  dot4(x, row * ins, ins, w.data, o * ins, ins)
}

// The sums of the row `row` of `x` with 4 rows of the matrix `w` from the
// row `o`.
function four_outs(x: [f32], row: i32, w: Tensor, o: i32): (f32, f32, f32, f32) {
  let ins = w.shape[1];
  if w.file.len() > 0 {
    return dot4_of_file(w.file.as_bytes(), w.start + 4 * o * ins, 4 * ins, x, row * ins, ins);
  }
  dot4(w.data, o * ins, ins, x, row * ins, ins)
}

// `rows` rows of `x` through the f32 values of the matrix `w`, which are
// in `data` or in `file`. A matrix in `file` has 4 rows or more.
function linear_full(x: [f32], rows: i32, w: Tensor, bias: [f32]): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  let out = __alloc_f32(rows * outs);
  if rows < 4 && outs >= 4 {
    // 4 rows of the matrix for each pass through a row of `x`. The last
    // 4 rows of the matrix are one pass, so each sum has the same order.
    for row in 0..rows {
      let o = 0;
      while o < outs {
        let at = o.min(outs - 4);
        let (a, b, c, d) = four_outs(x, row, w, at);
        out = out.with(row * outs + at, a).with(row * outs + at + 1, b).with(row * outs + at + 2, c).with(row * outs + at + 3, d);
        o = at + 4;
      }
    }
  } else if rows < 4 {
    for row in 0..rows {
      for o in 0..outs {
        out = out.with(row * outs + o, dot(x, row * ins, w.data, o * ins, ins));
      }
    }
  } else {
    // 4 rows of `x` for each pass through a row of the matrix. A block
    // of rows stays in the cache while the matrix goes through it. The
    // last 4 rows of a block are one pass, so each sum has the same order.
    let fit = BLOCK / ins / 4 * 4;
    let block = fit.max(4);
    // On arm64 a pass reads 2 rows of a matrix in a file: the processor
    // has 32 vector registers for the 16 sums.
    let pass = if outs >= 2 && w.file.len() > 0 && target_arch() == "arm64" { 2 } else { 1 };
    let from = 0;
    while from < rows {
      let to = (from + block).min(rows);
      let o = 0;
      while o < outs {
        let first = o.min(outs - pass);
        let row = from;
        while row < to {
          let at = row.min(to - 4);
          out = if pass == 2 { with_pair(out, x, at, w, first) } else { with_four(out, x, at, w, first) };
          row = at + 4;
        }
        o = first + pass;
      }
      from = to;
    }
  }
  if bias.len() > 0 {
    for row in 0..rows {
      for o in 0..outs {
        out = out.with(row * outs + o, out[row * outs + o] + bias[o]);
      }
    }
  }
  out
}

// `dot4` with the `count` values of `b` as F32 bytes from the byte `at_b`.
function dot4_file(a: [f32], at_a: i32, step: i32, b: [u8], at_b: i32, count: i32): (f32, f32, f32, f32) {
  let p0 = __f32x4_splat(0.0f32);
  let p1 = p0;
  let q0 = p0;
  let q1 = p0;
  let r0 = p0;
  let r1 = p0;
  let s0 = p0;
  let s1 = p0;
  let at_q = at_a + step;
  let at_r = at_q + step;
  let at_s = at_r + step;
  let i = 0;
  while i + 8 <= count {
    let b0 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i));
    let b1 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i + 16));
    p0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), b0, p0);
    p1 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 4), b1, p1);
    q0 = __f32x4_mul_add(__f32x4_load_view(a, at_q + i), b0, q0);
    q1 = __f32x4_mul_add(__f32x4_load_view(a, at_q + i + 4), b1, q1);
    r0 = __f32x4_mul_add(__f32x4_load_view(a, at_r + i), b0, r0);
    r1 = __f32x4_mul_add(__f32x4_load_view(a, at_r + i + 4), b1, r1);
    s0 = __f32x4_mul_add(__f32x4_load_view(a, at_s + i), b0, s0);
    s1 = __f32x4_mul_add(__f32x4_load_view(a, at_s + i + 4), b1, s1);
    i += 8;
  }
  let p = p0 + p1;
  let q = q0 + q1;
  let r = r0 + r1;
  let s = s0 + s1;
  let sp = __f32x4_lane(p, 0) + __f32x4_lane(p, 1) + __f32x4_lane(p, 2) + __f32x4_lane(p, 3);
  let sq = __f32x4_lane(q, 0) + __f32x4_lane(q, 1) + __f32x4_lane(q, 2) + __f32x4_lane(q, 3);
  let sr = __f32x4_lane(r, 0) + __f32x4_lane(r, 1) + __f32x4_lane(r, 2) + __f32x4_lane(r, 3);
  let ss = __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
  while i < count {
    let v = wide_at(b, at_b + 4 * i);
    sp += a[at_a + i] * v;
    sq += a[at_q + i] * v;
    sr += a[at_r + i] * v;
    ss += a[at_s + i] * v;
    i += 1;
  }
  (sp, sq, sr, ss)
}

// `dot4_file` for 2 rows of the matrix at the same time: the sums of 4
// runs of `a` with the row at the byte `at_b`, and then with the row
// `wide` bytes after it. Each sum has the order of `dot4_file`.
function dot8_file(a: [f32], at_a: i32, step: i32, b: [u8], at_b: i32, wide: i32, count: i32): (f32, f32, f32, f32, f32, f32, f32, f32) {
  let z = __f32x4_splat(0.0f32);
  let s000 = z;
  let s001 = z;
  let s010 = z;
  let s011 = z;
  let s020 = z;
  let s021 = z;
  let s030 = z;
  let s031 = z;
  let s100 = z;
  let s101 = z;
  let s110 = z;
  let s111 = z;
  let s120 = z;
  let s121 = z;
  let s130 = z;
  let s131 = z;
  let a1 = at_a + 1 * step;
  let a2 = at_a + 2 * step;
  let a3 = at_a + 3 * step;
  let i = 0;
  while i + 8 <= count {
    let w00 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i));
    let w01 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i + 16));
    let w10 = __f32x4_from_bits(__u32x4_load_view(b, at_b + wide + 4 * i));
    let w11 = __f32x4_from_bits(__u32x4_load_view(b, at_b + wide + 4 * i + 16));
    let x00 = __f32x4_load_view(a, at_a + i);
    s000 = __f32x4_mul_add(x00, w00, s000);
    s100 = __f32x4_mul_add(x00, w10, s100);
    let x01 = __f32x4_load_view(a, at_a + i + 4);
    s001 = __f32x4_mul_add(x01, w01, s001);
    s101 = __f32x4_mul_add(x01, w11, s101);
    let x10 = __f32x4_load_view(a, a1 + i);
    s010 = __f32x4_mul_add(x10, w00, s010);
    s110 = __f32x4_mul_add(x10, w10, s110);
    let x11 = __f32x4_load_view(a, a1 + i + 4);
    s011 = __f32x4_mul_add(x11, w01, s011);
    s111 = __f32x4_mul_add(x11, w11, s111);
    let x20 = __f32x4_load_view(a, a2 + i);
    s020 = __f32x4_mul_add(x20, w00, s020);
    s120 = __f32x4_mul_add(x20, w10, s120);
    let x21 = __f32x4_load_view(a, a2 + i + 4);
    s021 = __f32x4_mul_add(x21, w01, s021);
    s121 = __f32x4_mul_add(x21, w11, s121);
    let x30 = __f32x4_load_view(a, a3 + i);
    s030 = __f32x4_mul_add(x30, w00, s030);
    s130 = __f32x4_mul_add(x30, w10, s130);
    let x31 = __f32x4_load_view(a, a3 + i + 4);
    s031 = __f32x4_mul_add(x31, w01, s031);
    s131 = __f32x4_mul_add(x31, w11, s131);
    i += 8;
  }
  let v00 = s000 + s001;
  let t00 = __f32x4_lane(v00, 0) + __f32x4_lane(v00, 1) + __f32x4_lane(v00, 2) + __f32x4_lane(v00, 3);
  let v01 = s010 + s011;
  let t01 = __f32x4_lane(v01, 0) + __f32x4_lane(v01, 1) + __f32x4_lane(v01, 2) + __f32x4_lane(v01, 3);
  let v02 = s020 + s021;
  let t02 = __f32x4_lane(v02, 0) + __f32x4_lane(v02, 1) + __f32x4_lane(v02, 2) + __f32x4_lane(v02, 3);
  let v03 = s030 + s031;
  let t03 = __f32x4_lane(v03, 0) + __f32x4_lane(v03, 1) + __f32x4_lane(v03, 2) + __f32x4_lane(v03, 3);
  let v10 = s100 + s101;
  let t10 = __f32x4_lane(v10, 0) + __f32x4_lane(v10, 1) + __f32x4_lane(v10, 2) + __f32x4_lane(v10, 3);
  let v11 = s110 + s111;
  let t11 = __f32x4_lane(v11, 0) + __f32x4_lane(v11, 1) + __f32x4_lane(v11, 2) + __f32x4_lane(v11, 3);
  let v12 = s120 + s121;
  let t12 = __f32x4_lane(v12, 0) + __f32x4_lane(v12, 1) + __f32x4_lane(v12, 2) + __f32x4_lane(v12, 3);
  let v13 = s130 + s131;
  let t13 = __f32x4_lane(v13, 0) + __f32x4_lane(v13, 1) + __f32x4_lane(v13, 2) + __f32x4_lane(v13, 3);
  while i < count {
    let u0 = wide_at(b, at_b + 4 * i);
    t00 += a[at_a + i] * u0;
    t01 += a[a1 + i] * u0;
    t02 += a[a2 + i] * u0;
    t03 += a[a3 + i] * u0;
    let u1 = wide_at(b, at_b + wide + 4 * i);
    t10 += a[at_a + i] * u1;
    t11 += a[a1 + i] * u1;
    t12 += a[a2 + i] * u1;
    t13 += a[a3 + i] * u1;
    i += 1;
  }
  (t00, t01, t02, t03, t10, t11, t12, t13)
}

// `out` with the sums of 4 rows of `x` from the row `at` with the rows
// `o` and `o + 1` of the matrix `w` in a file. One pass makes the 8 sums,
// with fewer reads for each product than 2 passes of `dot4_file`.
function with_pair(own out: f32[], x: [f32], at: i32, w: Tensor, o: i32): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  let (a, b, c, d, e, f, g, h) = dot8_file(x, at * ins, ins, w.file.as_bytes(), w.start + 4 * o * ins, 4 * ins, ins);
  out.with(at * outs + o, a).with((at + 1) * outs + o, b).with((at + 2) * outs + o, c).with((at + 3) * outs + o, d).with(at * outs + o + 1, e).with((at + 1) * outs + o + 1, f).with((at + 2) * outs + o + 1, g).with((at + 3) * outs + o + 1, h)
}

// `out` with the sums of 4 rows of `x` from the row `at` with the row `o`
// of the matrix `w`.
function with_four(own out: f32[], x: [f32], at: i32, w: Tensor, o: i32): f32[] {
  let outs = w.shape[0];
  let (a, b, c, d) = four_rows(x, at, w, o);
  out.with(at * outs + o, a).with((at + 1) * outs + o, b).with((at + 2) * outs + o, c).with((at + 3) * outs + o, d)
}

// `dot4` with the 4 runs of `a` as F32 bytes: the runs start at the byte
// `at_a`, `step` bytes apart.
function dot4_of_file(a: [u8], at_a: i32, step: i32, b: [f32], at_b: i32, count: i32): (f32, f32, f32, f32) {
  let p0 = __f32x4_splat(0.0f32);
  let p1 = p0;
  let q0 = p0;
  let q1 = p0;
  let r0 = p0;
  let r1 = p0;
  let s0 = p0;
  let s1 = p0;
  let at_q = at_a + step;
  let at_r = at_q + step;
  let at_s = at_r + step;
  let i = 0;
  while i + 8 <= count {
    let b0 = __f32x4_load_view(b, at_b + i);
    let b1 = __f32x4_load_view(b, at_b + i + 4);
    p0 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_a + 4 * i)), b0, p0);
    p1 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_a + 4 * i + 16)), b1, p1);
    q0 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_q + 4 * i)), b0, q0);
    q1 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_q + 4 * i + 16)), b1, q1);
    r0 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_r + 4 * i)), b0, r0);
    r1 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_r + 4 * i + 16)), b1, r1);
    s0 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_s + 4 * i)), b0, s0);
    s1 = __f32x4_mul_add(__f32x4_from_bits(__u32x4_load_view(a, at_s + 4 * i + 16)), b1, s1);
    i += 8;
  }
  let p = p0 + p1;
  let q = q0 + q1;
  let r = r0 + r1;
  let s = s0 + s1;
  let sp = __f32x4_lane(p, 0) + __f32x4_lane(p, 1) + __f32x4_lane(p, 2) + __f32x4_lane(p, 3);
  let sq = __f32x4_lane(q, 0) + __f32x4_lane(q, 1) + __f32x4_lane(q, 2) + __f32x4_lane(q, 3);
  let sr = __f32x4_lane(r, 0) + __f32x4_lane(r, 1) + __f32x4_lane(r, 2) + __f32x4_lane(r, 3);
  let ss = __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
  while i < count {
    let v = b[at_b + i];
    sp += wide_at(a, at_a + 4 * i) * v;
    sq += wide_at(a, at_q + 4 * i) * v;
    sr += wide_at(a, at_r + 4 * i) * v;
    ss += wide_at(a, at_s + 4 * i) * v;
    i += 1;
  }
  (sp, sq, sr, ss)
}

// `rows` rows of `x` through the BF16 values of the matrix `w`.
function linear_half(x: [f32], rows: i32, w: Tensor, bias: [f32]): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  if rows == 0 || outs == 0 {
    return [];
  }
  plus_bias(__bf16_rows(x[0:rows * ins], w.half[0:2 * outs * ins], rows, outs), rows, outs, bias)
}
```

### `linear`

```fern
<<linear>>=
// The bits of a float with no sign.
const MAGNITUDE: u32 = 2147483647u32;

// The largest absolute value of each 32 values of `x`, which has `blocks`
// times 32 values. Values that have one that is not a number, or that is
// infinite, give infinity or a value that is not a number.
function most_of(x: [f32], blocks: i32): f32[] {
  let out = __alloc_f32(blocks);
  let size = __u32x4_splat(MAGNITUDE);
  for b in 0..blocks {
    let at = 32 * b;
    let m0 = __u32x4_max(__u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at)), size), __u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 4)), size));
    let m1 = __u32x4_max(__u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 8)), size), __u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 12)), size));
    let m2 = __u32x4_max(__u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 16)), size), __u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 20)), size));
    let m3 = __u32x4_max(__u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 24)), size), __u32x4_and(__f32x4_to_bits(__f32x4_load_view(x, at + 28)), size));
    let most = __u32x4_max(__u32x4_max(m0, m1), __u32x4_max(m2, m3));
    let low = __u32x4_lane(most, 0).max(__u32x4_lane(most, 1));
    let high = __u32x4_lane(most, 2).max(__u32x4_lane(most, 3));
    out = out.with(b, f32_from_bits(low.max(high) as i32));
  }
  out
}

// The largest absolute value of the values `x` that are numbers.
function most_number(x: [f32]): f32 {
  let most = 0.0f32;
  for v in x {
    if v.abs() > most {
      most = v.abs();
    }
  }
  most
}

// `v` times `inv` as the nearest whole number, in the low 8 bits of each
// lane. Each product is a number from -127.5 to 127.5. A half goes away
// from 0. Each lane of `half` is 0.5, and each lane of `whole` is 1.5 times
// 2 to the power 23. The caller makes them one time for its loop.
@inline
function steps_of(v: f32x4, inv: f32x4, half: f32x4, whole: f32x4): u32x4 {
  let r = __f32x4_to_bits(v * inv);
  let sign = __u32x4_splat(0u32) - __u32x4_shr(r, 31);
  let t = __f32x4_from_bits(__u32x4_and(r, __u32x4_splat(MAGNITUDE))) + half;
  // The sum has the whole number nearest to t in its low bits. It is 1 too
  // large when it is more than t.
  let up = t + whole;
  let over = __u32x4_shr(__f32x4_to_bits(t - (up - whole)), 31);
  __u32x4_and(__u32x4_xor(__f32x4_to_bits(up) - over, sign) - sign, __u32x4_splat(255u32))
}

// `q` with one signed byte for each value of `x` from the index `to`: the
// value divided by the scale `d`, as the nearest whole number. A value
// that is not a number gives 0.
function with_steps(own q: u8[], to: i32, x: [f32], d: f32): u8[] {
  let inv = if d > 0.0f32 { 1.0f32 / d } else { 0.0f32 };
  for i in 0..x.len() {
    let r = x[i] * inv;
    let size = r.abs();
    let most = if size >= 127.0f32 { 127 } else if size >= 0.0f32 { (size + 0.5f32) as i32 } else { 0 };
    let n = if r < 0.0f32 { -most } else { most };
    q = q.with(to + i, (n & 255) as u8);
  }
  q
}

// `q` with the signed bytes of `inverse.len()` blocks from the index `to`:
// each of the 32 values of the block `b` of `x`, times `inverse[b]`.
function with_lane_steps(own q: u8[], to: i32, x: [f32], inverse: [f32]): u8[] {
  let half = __f32x4_splat(0.5f32);
  let whole = __f32x4_splat(12582912.0f32);
  for h in 0..2 * inverse.len() {
    let by = __f32x4_splat(inverse[h >> 1]);
    let at = 16 * h;
    let low = __u32x4_narrow(steps_of(__f32x4_load_view(x, at), by, half, whole), steps_of(__f32x4_load_view(x, at + 4), by, half, whole));
    let high = __u32x4_narrow(steps_of(__f32x4_load_view(x, at + 8), by, half, whole), steps_of(__f32x4_load_view(x, at + 12), by, half, whole));
    q = __u8x16_with(q, to + (h >> 1) * PACKED + 2 + 16 * (h & 1), __u16x8_narrow(low, high));
  }
  q
}

// `out` with the blocks of `values` from the index `to`. `values` has 32
// values for each block. The scale of a block is the largest absolute
// value of its values divided by 127, as an F16 value.
pub function with_blocks(own out: u8[], to: i32, values: [f32]): u8[] {
  let blocks = values.len() / PACK;
  let scales = most_of(values, blocks);
  let inverse = __alloc_f32(blocks);
  for b in 0..blocks {
    let most = scales[b];
    let d = most / 127.0f32;
    if most > 1.0e-30f32 && most < 1.0e38f32 {
      inverse = inverse.with(b, 1.0f32 / d);
    } else if most != 0.0f32 {
      // The lanes are not exact for these values. The steps go one at a
      // time below.
      inverse = inverse.with(b, -1.0f32);
      d = most_number(values[b * PACK:b * PACK + PACK]) / 127.0f32;
    }
    scales = scales.with(b, d);
  }
  out = with_lane_steps(out, to, values, inverse);
  let halves = __half_of(scales);
  for b in 0..blocks {
    let at = to + b * PACKED;
    out = out.with(at, halves[2 * b]).with(at + 1, halves[2 * b + 1]);
    if inverse[b] < 0.0f32 {
      out = with_steps(out, at + 2, values[b * PACK:b * PACK + PACK], scales[b]);
    }
  }
  out
}

// The blocks of `values`, which are a number of blocks.
function packed(values: [f32]): u8[] {
  with_blocks(__alloc_u8(values.len() / PACK * PACKED), 0, values)
}

// The blocks of `values`: 34 bytes for each 32 values, as `with_blocks`
// makes them.
pub function blocks_of(values: [f32]): Result[u8[], Error] {
  if values.len() % PACK != 0 {
    return Err(BadShape("blocks_of: the number of values is not a multiple of 32"));
  }
  Ok(packed(values))
}

// The matrix `t` in blocks, which `linear` reads faster than `f32` values
// and which use about a quarter of their memory. A value moves by 1/254 of
// the largest absolute value of its block at most, plus the error of the
// scale. A tensor that is not a matrix with a multiple of 32 columns stays
// as it is. So does a tensor that is in blocks.
pub function (t: Tensor) in_blocks(): Tensor {
  if t.shape.len() != 2 || t.shape[1] == 0 || t.shape[1] % PACK != 0 || t.count() <= 0 || t.blocks.len() > 0 || t.nibbles.len() > 0 {
    return t;
  }
  let cols = t.shape[1];
  let wide = cols / PACK * PACKED;
  let out = __alloc_u8(t.shape[0] * wide);
  let row = __alloc_f32(cols);
  for r in 0..t.shape[0] {
    for i in 0..cols {
      row = row.with(i, t.at(r * cols + i));
    }
    out = with_blocks(out, r * wide, row);
  }
  of_blocks(t.shape, out)
}

// `out` plus `bias` in each of its `rows` rows of `outs` values, when the
// bias has values.
function plus_bias(own out: f32[], rows: i32, outs: i32, bias: [f32]): f32[] {
  if bias.len() == 0 {
    return out;
  }
  for r in 0..rows {
    let i = 0;
    while i + 4 <= outs {
      out = __f32x4_with(out, r * outs + i, __f32x4_load_view(out, r * outs + i) + __f32x4_load_view(bias, i));
      i += 4;
    }
    while i < outs {
      out = out.with(r * outs + i, out[r * outs + i] + bias[i]);
      i += 1;
    }
  }
  out
}

// `rows` rows of `x` through the blocks or the small blocks of the matrix
// `w`.
function linear_blocks(x: [f32], rows: i32, w: Tensor, bias: [f32]): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  if rows == 0 || outs == 0 {
    return [];
  }
  let input = packed(x[0:rows * ins]);
  if w.nibbles.len() > 0 {
    return plus_bias(__nibble_rows(input, w.nibbles, rows, outs), rows, outs, bias);
  }
  plus_bias(__block_rows(input, w.blocks, rows, outs), rows, outs, bias)
}

// `rows` rows of `x` through the F16 values of the matrix `w`.
function linear_narrow(x: [f32], rows: i32, w: Tensor, bias: [f32]): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  if rows == 0 || outs == 0 {
    return [];
  }
  plus_bias(__half_rows(__half_of(x[0:rows * ins]), w.file.as_bytes()[w.start:w.start + 2 * outs * ins], rows, outs), rows, outs, bias)
}

// Whether `len` values have `rows` rows of `width` values.
function has_rows(len: i32, rows: i32, width: i32): bool {
  rows >= 0 && width > 0 && len / width >= rows
}

// `linear` for shapes that agree: the kernel for the form of `w`.
function linear_of(x: [f32], rows: i32, w: Tensor, bias: [f32]): f32[] {
  let outs = w.shape[0];
  let ins = w.shape[1];
  if w.narrow {
    return linear_narrow(x, rows, w, bias);
  }
  if w.blocks.len() > 0 || w.nibbles.len() > 0 {
    return linear_blocks(x, rows, w, bias);
  }
  if w.file.len() > 0 && outs < 4 {
    // A matrix of fewer than 4 rows is small: the kernel reads a copy.
    let copy = __alloc_f32(outs * ins);
    for i in 0..outs * ins {
      copy = copy.with(i, w.at(i));
    }
    return linear_full(x, rows, of(w.shape, copy), bias);
  }
  if w.half.len() > 0 { linear_half(x, rows, w, bias) } else { linear_full(x, rows, w, bias) }
}

// `rows` rows of `x` through the matrix `w`, which has one row for each
// output value, plus `bias` when it has values. The result has `rows` rows
// of `w.shape[0]` values.
pub function linear(x: [f32], rows: i32, w: Tensor, bias: [f32]): Result[f32[], Error] {
  if w.shape.len() != 2 || !w.is_matrix(w.shape[0], w.shape[1]) {
    return Err(BadShape("linear: the weights are not a matrix"));
  }
  let outs = w.shape[0];
  let ins = w.shape[1];
  if !has_rows(x.len(), rows, ins) {
    return Err(BadShape("linear: the input does not have the rows for the matrix"));
  }
  if bias.len() != 0 && bias.len() != outs {
    return Err(BadShape("linear: the bias does not have one value for each output"));
  }
  if rows as i64 * (outs as i64) > 2147483647i64 {
    return Err(BadShape("linear: the result has too many values"));
  }
  Ok(linear_of(x, rows, w, bias))
}
```

### `elementwise`

```fern
<<elementwise>>=
// `a` with the value of `b` at the same index added to each value.
pub function add(own a: f32[], b: [f32]): Result[f32[], Error] {
  if a.len() != b.len() {
    return Err(BadShape("add: the two inputs do not have the same length"));
  }
  for i in 0..a.len() {
    a = a.with(i, a[i] + b[i]);
  }
  Ok(a)
}

// Turns each pair of each head of the `rows` rows `x` by an angle (rotary
// positions). The pair `j` of a head of `dim` values is the value `j` and
// the value `j + dim / 2`. `turns` has `dim` values for each row: the
// cosine of the angle of each pair, and then the sine of each angle.
pub function turned(own x: f32[], rows: i32, heads: i32, dim: i32, turns: [f32]): f32[] {
  let half = dim / 2;
  for row in 0..rows {
    let turn = turns[row * dim:(row + 1) * dim];
    for head in 0..heads {
      let at = (row * heads + head) * dim;
      for j in 0..half {
        let a = x[at + j];
        let b = x[at + half + j];
        x = x.with(at + j, a * turn[j] - b * turn[half + j]).with(at + half + j, b * turn[j] + a * turn[half + j]);
      }
    }
  }
  x
}
```

### `norms`

```fern
<<norms>>=
// The mean of the `width` values of `x` from the index `from`, and 1 over
// the root of their variance plus `eps`.
function moments(x: [f32], from: i32, width: i32, eps: f32): (f32, f32) {
  let sums = __f32x4_splat(0.0f32);
  let i = 0;
  while i + 4 <= width {
    sums += __f32x4_load_view(x, from + i);
    i += 4;
  }
  let mean = __f32x4_lane(sums, 0) + __f32x4_lane(sums, 1) + __f32x4_lane(sums, 2) + __f32x4_lane(sums, 3);
  while i < width {
    mean += x[from + i];
    i += 1;
  }
  mean /= width as f32;
  let squares = __f32x4_splat(0.0f32);
  i = 0;
  while i + 4 <= width {
    let d = __f32x4_load_view(x, from + i) - __f32x4_splat(mean);
    squares = __f32x4_mul_add(d, d, squares);
    i += 4;
  }
  let spread = __f32x4_lane(squares, 0) + __f32x4_lane(squares, 1) + __f32x4_lane(squares, 2) + __f32x4_lane(squares, 3);
  while i < width {
    let d = x[from + i] - mean;
    spread += d * d;
    i += 1;
  }
  (mean, 1.0f32 / (spread / (width as f32) + eps).sqrt())
}

// Each row of `width` values of `x` gets a mean of 0 and a variance of 1.
// Then each value is multiplied by the value of `gain` at its index, and
// the value of `bias` is added when `bias` has values. `eps` is added to
// the variance.
pub function layer_norm(x: [f32], width: i32, gain: [f32], bias: [f32], eps: f32): Result[f32[], Error] {
  if width <= 0 || x.len() % width != 0 {
    return Err(BadShape("layer_norm: the input is not rows of the width"));
  }
  if gain.len() != width || bias.len() != 0 && bias.len() != width {
    return Err(BadShape("layer_norm: the gain or the bias does not have the width"));
  }
  let out = __alloc_f32(x.len());
  for row in 0..x.len() / width {
    let from = row * width;
    let (mean, scale) = moments(x, from, width, eps);
    let i = 0;
    while i + 4 <= width {
      let y = (__f32x4_load_view(x, from + i) - __f32x4_splat(mean)) * __f32x4_splat(scale) * __f32x4_load_view(gain, i);
      out = __f32x4_with(out, from + i, if bias.len() > 0 { y + __f32x4_load_view(bias, i) } else { y });
      i += 4;
    }
    while i < width {
      let y = (x[from + i] - mean) * scale * gain[i];
      out = out.with(from + i, if bias.len() > 0 { y + bias[i] } else { y });
      i += 1;
    }
  }
  Ok(out)
}

// Each row of `width` values of `x` is divided by the root of the mean of
// its squares plus `eps`. Then each value is multiplied by the value of
// `gain` at its index.
pub function rms_norm(x: [f32], width: i32, gain: [f32], eps: f32): Result[f32[], Error] {
  if width <= 0 || x.len() % width != 0 {
    return Err(BadShape("rms_norm: the input is not rows of the width"));
  }
  if gain.len() != width {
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
  Ok(out)
}
```

### `softmax and argmax`

```fern
<<softmax and argmax>>=
// The exponential of each lane of `x`. A lane below -80 or above 80 gives
// the value at that limit.
@inline
function exp_lanes(x: f32x4): f32x4 {
  let y = __f32x4_min(__f32x4_max(x, __f32x4_splat(-80.0f32)), __f32x4_splat(80.0f32));
  // The result is 2^n times exp(r), with r between -0.35 and 0.35.
  let n = __f32x4_round(y * __f32x4_splat(1.4426950408889634f32));
  let r = __f32x4_mul_add(n, __f32x4_splat(-0.000000000139990603f32), __f32x4_mul_add(n, __f32x4_splat(-0.693147182464599609f32), y));
  let one = __f32x4_splat(1.0f32);
  let e = __f32x4_mul_add(r, __f32x4_splat(0.001388888888f32), __f32x4_splat(0.008333333333f32));
  e = __f32x4_mul_add(e, r, __f32x4_splat(0.041666666666f32));
  e = __f32x4_mul_add(e, r, __f32x4_splat(0.166666666666f32));
  e = __f32x4_mul_add(e, r, __f32x4_splat(0.5f32));
  e = __f32x4_mul_add(e, r, one);
  e = __f32x4_mul_add(e, r, one);
  // The low bits of 12582912 + k are k, and `k << 23` is the exponent.
  e * __f32x4_from_bits(__u32x4_shl(__f32x4_to_bits(n + __f32x4_splat(12583039.0f32)), 23))
}

// `x` with the `count` values from the index `from` changed to their
// shares: each one is positive, and their sum is 1.
pub function softmax(own x: f32[], from: i32, count: i32): Result[f32[], Error] {
  if from < 0 || count <= 0 || from > x.len() || count > x.len() - from {
    return Err(BadShape("softmax: the range is not inside the input"));
  }
  let to = from + count;
  let top = x[from];
  let i = from;
  if count >= 4 {
    let tops = __f32x4_load_view(x, from);
    while i + 4 <= to {
      tops = __f32x4_max(tops, __f32x4_load_view(x, i));
      i += 4;
    }
    top = __f32x4_lane(tops, 0).max(__f32x4_lane(tops, 1)).max(__f32x4_lane(tops, 2)).max(__f32x4_lane(tops, 3));
  }
  while i < to {
    top = top.max(x[i]);
    i += 1;
  }
  let sums = __f32x4_splat(0.0f32);
  i = from;
  while i + 4 <= to {
    let e = exp_lanes(__f32x4_load_view(x, i) - __f32x4_splat(top));
    x = __f32x4_with(x, i, e);
    sums += e;
    i += 4;
  }
  let total = __f32x4_lane(sums, 0) + __f32x4_lane(sums, 1) + __f32x4_lane(sums, 2) + __f32x4_lane(sums, 3);
  while i < to {
    let e = __f32x4_lane(exp_lanes(__f32x4_splat(x[i] - top)), 0);
    x = x.with(i, e);
    total += e;
    i += 1;
  }
  i = from;
  while i + 4 <= to {
    x = __f32x4_with(x, i, __f32x4_load_view(x, i) / __f32x4_splat(total));
    i += 4;
  }
  while i < to {
    x = x.with(i, x[i] / total);
    i += 1;
  }
  Ok(x)
}

// The index of the largest value of `x`. None for no values.
pub function argmax(x: [f32]): Option[i32] {
  if x.len() == 0 {
    return None;
  }
  let at = 0;
  for i in 1..x.len() {
    if x[i] > x[at] {
      at = i;
    }
  }
  Some(at)
}
```

### `activations`

```fern
<<activations>>=
// Each lane of `x` times the logistic function of the lane.
@inline
function silu_lanes(x: f32x4): f32x4 {
  x / (exp_lanes(__f32x4_splat(0.0f32) - x) + __f32x4_splat(1.0f32))
}

@inline
function gelu_tanh_lanes(x: f32x4): f32x4 {
  let cube = x * x * x;
  let u = __f32x4_mul_add(cube, __f32x4_splat(0.044715f32), x) * __f32x4_splat(1.5957691216f32);
  x / (exp_lanes(__f32x4_splat(0.0f32) - u) + __f32x4_splat(1.0f32))
}

// Each value of `x` times its logistic function. The relative error of a
// result is less than 5e-7 for a value above -80.
pub function silus(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while i + 4 <= x.len() {
    out = __f32x4_with(out, i, silu_lanes(__f32x4_load_view(x, i)));
    i += 4;
  }
  while i < x.len() {
    out = out.with(i, __f32x4_lane(silu_lanes(__f32x4_splat(x[i])), 0));
    i += 1;
  }
  out
}

// The approximation of `gelu` that some models have in the place of the
// normal distribution function: each value of `x` times the logistic
// function of `1.5957691216 * (x + 0.044715 * x * x * x)`. The error is
// as for `silus`.
pub function gelu_tanhs(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while i + 4 <= x.len() {
    out = __f32x4_with(out, i, gelu_tanh_lanes(__f32x4_load_view(x, i)));
    i += 4;
  }
  while i < x.len() {
    out = out.with(i, __f32x4_lane(gelu_tanh_lanes(__f32x4_splat(x[i])), 0));
    i += 1;
  }
  out
}

// The complement of the error function. Its relative error is less than
// 1.2e-7.
function erfc(x: f64): f64 {
  let z = x.abs();
  let t = 1.0 / (1.0 + 0.5 * z);
  let poly = -1.26551223 + t * (1.00002368 + t * (0.37409196 + t * (0.09678418 + t * (-0.18628806 + t * (0.27886807 + t * (-1.13520398 + t * (1.48851587 + t * (-0.82215223 + t * 0.17087277))))))));
  let got = t * (poly - z * z).exp();
  if x >= 0.0 {
    return got;
  }
  2.0 - got
}

// The smallest f32 above 0 that is not subnormal.
const SMALLEST: f64 = 1.1754943508222875e-38;

// x times the normal distribution function of x. A result that f32 can
// only hold as a subnormal value is 0, because a processor can be much
// slower with subnormal values.
pub function gelu(x: f32): f32 {
  let wide = x as f64;
  let got = 0.5 * wide * erfc(-wide * 0.7071067811865476);
  if got.abs() < SMALLEST {
    return 0.0f32;
  }
  got as f32
}

// `gelu` of each lane of `x`, with the error of `gelus`. A lane below -6
// gives 0.
@inline
function gelu_lanes(x: f32x4): f32x4 {
  let one = __f32x4_splat(1.0f32);
  let zero = __f32x4_splat(0.0f32);
  let z = __f32x4_abs(x) * __f32x4_splat(0.7071067811865476f32);
  let t = one / __f32x4_mul_add(z, __f32x4_splat(0.5f32), one);
  let p = __f32x4_mul_add(t, __f32x4_splat(0.17087277f32), __f32x4_splat(-0.82215223f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(1.48851587f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(-1.13520398f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(0.27886807f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(-0.18628806f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(0.09678418f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(0.37409196f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(1.00002368f32));
  p = __f32x4_mul_add(p, t, __f32x4_splat(-1.26551223f32));
  // The part of the normal distribution function that is outside the
  // absolute value of the lane.
  let tail = __f32x4_splat(0.5f32) * t * exp_lanes(p - z * z);
  let got = x * __f32x4_select(tail, one - tail, __f32x4_lt(x, zero));
  got = __f32x4_select(zero, got, __f32x4_lt(__f32x4_abs(got), __f32x4_splat(1.1754944e-38f32)));
  __f32x4_select(zero, got, __f32x4_lt(x, __f32x4_splat(-6.0f32)))
}

// `gelu` of each value of `x`. The error of a result is less than 3e-7
// times the larger of 1 and the absolute value. A value has the same
// result at each place.
pub function gelus(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while i + 4 <= x.len() {
    out = __f32x4_with(out, i, gelu_lanes(__f32x4_load_view(x, i)));
    i += 4;
  }
  while i < x.len() {
    out = out.with(i, __f32x4_lane(gelu_lanes(__f32x4_splat(x[i])), 0));
    i += 1;
  }
  out
}
```
