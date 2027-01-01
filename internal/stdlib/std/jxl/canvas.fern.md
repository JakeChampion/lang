# The canvas of JPEG XL

This module holds the colors of a frame while the decoder makes them, and has the filters that remove the marks of the blocks. `std/jxl/frame` calls it.

## Model

A `Canvas` has all the planes of a frame in one array. First come the three planes of colors: X, Y and B, or Cb, Y and Cr, or red, green and blue. One plane for each extra channel follows. The samples are 32-bit floats, and 1.0 is the largest value of an integer sample.

Each row has eight samples of space before it and after it. The filters fill this space with a mirror of the row, so the loops need no special case at the sides.

After the rows of a plane there are four more rows for each filter. A filter works in place, and keeps its last rows from before the change there.

The filters go down the canvas together. Each one is some rows behind the one before it, so the rows stay in the cache of the processor. `Filters` tells which filters a frame has.

## Contracts

`at` gives the place of the first sample of a row. The samples after the width of the frame have no meaning.

`step` does one row of each filter. The caller calls it for each row from 0 to the height plus `behind`, and row `y - behind` is then ready.

## Module assembly

```fern
<<*>>=
// The canvas of JPEG XL.
import "core/cmp";
import "std/i32";
import "std/jxl/header";

<<canvas>>

<<smaller colors>>

<<rows>>

<<smoothing>>

<<edges>>

<<strong edges>>

<<weak edges>>

<<filters>>
```

### `canvas`

```fern
<<canvas>>=
pub struct Canvas { px: f32[], w: i32, h: i32, stride: i32, rows: i32, count: i32 }

const SPARE: i32 = 16;

// `across` and `down` count blocks of 8 samples, and `count` counts planes.
pub function canvas(w: i32, h: i32, across: i32, down: i32, count: i32): Canvas {
  let stride = 8 * across + 16;
  let rows = 8 * down;
  Canvas { px: __alloc_f32(count * stride * (rows + SPARE)), w: w, h: h, stride: stride, rows: rows, count: count }
}

pub function no_canvas(): Canvas {
  Canvas { px: [], w: 0, h: 0, stride: 0, rows: 0, count: 0 }
}

// The place of the first sample of row `y` in plane `c`.
pub function at(v: Canvas, c: i32, y: i32): i32 {
  (c * (v.rows + SPARE) + y) * v.stride + 8
}
```

### `smaller colors`

A picture from a JPEG file can have planes of color with half the width or half the height. Each new sample is between two old samples: three parts of the near one and one part of the other. The loops go from the end, because the result has more samples than the source.

```fern
<<smaller colors>>=
function widened(own px: f32[], at: i32, w: i32): f32[] {
  let after = px[at + w - 1];
  let x = w - 1;
  while x >= 0 {
    let here = px[at + x];
    let before = px[at + (x - 1).max(0)];
    px = px.with(at + 2 * x, here * 0.75f32 + before * 0.25f32).with(at + 2 * x + 1, here * 0.75f32 + after * 0.25f32);
    after = here;
    x -= 1;
  }
  px
}

function raised(own px: f32[], v: i32, stride: i32, w: i32, h: i32): f32[] {
  let y = h - 1;
  while y >= 0 {
    let here = v + y * stride;
    let above = v + (y - 1).max(0) * stride;
    let below = v + (y + 1).min(h - 1) * stride;
    let to = v + 2 * y * stride;
    for x in 0..w {
      let m = px[here + x] * 0.75f32;
      let a = px[above + x] * 0.25f32;
      let b = px[below + x] * 0.25f32;
      px = px.with(to + x, m + a).with(to + stride + x, m + b);
    }
    y -= 1;
  }
  px
}

// Gives each plane the size of the frame.
pub function full(own v: Canvas, f: header.Frame): Canvas {
  for c in 0..3 {
    let w = header.over(v.w, 1 << f.hs[c]);
    let h = header.over(v.h, 1 << f.vs[c]);
    let first = at(v, c, 0);
    let stride = v.stride;
    let px = v.px;
    v = Canvas { ...v, px: [] };
    if f.hs[c] > 0 {
      for y in 0..h {
        px = widened(px, first + y * stride, w);
      }
    }
    if f.vs[c] > 0 {
      px = raised(px, first, stride, w << f.hs[c], h);
    }
    v = Canvas { ...v, px: px };
  }
  v
}
```

### `rows`

```fern
<<rows>>=
// The place in `n` samples of a place outside them.
function mirrored(i: i32, n: i32): i32 {
  let k = i;
  while k < 0 || k >= n {
    k = if k < 0 { -k - 1 } else { 2 * n - 1 - k };
  }
  k
}

function sides(own px: f32[], at: i32, w: i32): f32[] {
  for i in 0..3 {
    let before = px[at + mirrored(-1 - i, w)];
    let after = px[at + mirrored(w + i, w)];
    px = px.with(at - 1 - i, before).with(at + w + i, after);
  }
  px
}

function saved(own px: f32[], from: i32, to: i32, w: i32): f32[] {
  let i = -4;
  while i < w + 4 {
    px = __f32x4_with(px, to + i, __f32x4_load(px, from + i));
    i += 4;
  }
  px
}

// The place in plane 0 of row `k` while filter `n` changes row `y`. The rows
// to `y` are among the four saved rows of the filter.
function source(v: Canvas, k: i32, y: i32, n: i32): i32 {
  let row = mirrored(k, v.h);
  (if row <= y { v.rows + 4 * n + (row & 3) } else { row }) * v.stride + 8
}
```

### `smoothing`

The encoder can make the picture sharper before the transforms. This filter takes the change back.

```fern
<<smoothing>>=
function smooth_row(own px: f32[], up: i32, mid: i32, low: i32, to: i32, w: i32, side: f32, corner: f32): f32[] {
  let all = 1.0f32 / (1.0f32 + 4.0f32 * (side + corner));
  let a = __f32x4_splat(all);
  let b = __f32x4_splat(side * all);
  let c = __f32x4_splat(corner * all);
  let x = 0;
  while x < w {
    let corners = __f32x4_load(px, up + x - 1) + __f32x4_load(px, up + x + 1) + (__f32x4_load(px, low + x - 1) + __f32x4_load(px, low + x + 1));
    let near = __f32x4_load(px, up + x) + __f32x4_load(px, low + x) + (__f32x4_load(px, mid + x - 1) + __f32x4_load(px, mid + x + 1));
    px = __f32x4_with(px, to + x, __f32x4_mul_add(__f32x4_load(px, mid + x), a, __f32x4_mul_add(near, b, corners * c)));
    x += 4;
  }
  px
}

// Row `y` of the filter, which is always the first one.
function smoothed(own px: f32[], v: Canvas, y: i32, f: header.Filter): f32[] {
  let up = source(v, y - 1, y, 0);
  let mid = source(v, y, y, 0);
  let low = source(v, y + 1, y, 0);
  for c in 0..3 {
    let plane = c * (v.rows + SPARE) * v.stride;
    let row = plane + y * v.stride + 8;
    px = saved(px, row, plane + mid, v.w);
    px = smooth_row(px, plane + up, plane + mid, plane + low, row, v.w, f.smoothing[2 * c], f.smoothing[2 * c + 1]);
    px = sides(px, row, v.w);
  }
  px
}
```

### `edges`

This filter mixes each sample with its neighbors, but only where the areas around them are alike. So it removes noise and keeps edges. The strength comes from the block, and it is less at the border of each 8 by 8 square.

`edges` has the inverse of the strength, which is negative. Below a limit the filter does nothing.

```fern
<<edges>>=
const LIMIT: f32 = -3.9052429f32;

// The factors of four samples. `half` is 1 for the right half of a square.
@inline
function factors(sigma: f32, scale: f32, border: f32, half: i32, outer: bool): f32x4 {
  let a = sigma * scale;
  let b = a * border;
  if outer {
    return __f32x4_splat(b);
  }
  if half == 0 { __f32x4_of(b, a, a, a) } else { __f32x4_of(a, a, a, b) }
}

// The rows that a filter reads, for plane 0. `plane` is the size of a plane.
struct Rows { a: i32, b: i32, c: i32, d: i32, e: i32, to: i32, plane: i32, w: i32, outer: bool }

@inline
function weight(sad: f32x4, by: f32x4): f32x4 {
  __f32x4_max(__f32x4_mul_add(sad, by, __f32x4_splat(1.0f32)), __f32x4_splat(0.0f32))
}

@inline
function apart(a: f32x4, b: f32x4): f32x4 {
  __f32x4_abs(a - b)
}

function edge_row(own px: f32[], r: Rows, edges: [f32], first: i32, f: header.Filter): f32[] {
  let x = 0;
  while x < r.w {
    let sigma = edges[first + (x >> 3)];
    if sigma < LIMIT {
      x = (x | 7) + 1;
      continue;
    }
    let by = factors(sigma, 1.65f32, f.border, x >> 2 & 1, r.outer);
    let s0 = __f32x4_splat(0.0f32);
    let s1 = s0;
    let s2 = s0;
    let s3 = s0;
    for c in 0..3 {
      let at = c * r.plane + x;
      let scale = __f32x4_splat(f.scale[c]);
      let p11 = __f32x4_load(px, r.b + at - 1);
      let p21 = __f32x4_load(px, r.b + at);
      let p31 = __f32x4_load(px, r.b + at + 1);
      let p12 = __f32x4_load(px, r.c + at - 1);
      let p22 = __f32x4_load(px, r.c + at);
      let p32 = __f32x4_load(px, r.c + at + 1);
      let p13 = __f32x4_load(px, r.d + at - 1);
      let p23 = __f32x4_load(px, r.d + at);
      let p33 = __f32x4_load(px, r.d + at + 1);
      let up = apart(p21, p22);
      let left = apart(p12, p22);
      let right = apart(p22, p32);
      let down = apart(p22, p23);
      s0 = __f32x4_mul_add(apart(__f32x4_load(px, r.a + at), p21) + apart(p11, p12) + up + apart(p31, p32) + down, scale, s0);
      s1 = __f32x4_mul_add(apart(p11, p21) + apart(__f32x4_load(px, r.c + at - 2), p12) + left + right + apart(p13, p23), scale, s1);
      s2 = __f32x4_mul_add(apart(p31, p21) + left + right + apart(__f32x4_load(px, r.c + at + 2), p32) + apart(p33, p23), scale, s2);
      s3 = __f32x4_mul_add(up + apart(p13, p12) + down + apart(p33, p32) + apart(__f32x4_load(px, r.e + at), p23), scale, s3);
    }
    let w0 = weight(s0, by);
    let w1 = weight(s1, by);
    let w2 = weight(s2, by);
    let w3 = weight(s3, by);
    let all = __f32x4_splat(1.0f32) / (__f32x4_splat(1.0f32) + w0 + w1 + (w2 + w3));
    for c in 0..3 {
      let at = c * r.plane + x;
      let near = __f32x4_mul_add(__f32x4_load(px, r.b + at), w0, __f32x4_load(px, r.d + at) * w3);
      let beside = __f32x4_mul_add(__f32x4_load(px, r.c + at - 1), w1, __f32x4_load(px, r.c + at + 1) * w2);
      px = __f32x4_with(px, r.to + at, (__f32x4_load(px, r.c + at) + near + beside) * all);
    }
    x += 4;
  }
  px
}
```

### `strong edges`

The strong form of the filter has 12 neighbors, up to two samples away.

```fern
<<strong edges>>=
const FAR_X: i32[] = [0, -1, 0, 1, -2, -1, 1, 2, -1, 0, 1, 0];

const FAR_Y: i32[] = [-2, -1, -1, -1, 0, 0, 0, 0, 1, 1, 1, 2];

// `rows` has the places of the rows from `y - 3` to `y + 3`.
function strong_row(own px: f32[], r: Rows, rows: [i32], edges: [f32], first: i32, f: header.Filter): f32[] {
  let x = 0;
  let scale = 1.65f32 * f.first;
  while x < r.w {
    let sigma = edges[first + (x >> 3)];
    if sigma < LIMIT {
      x = (x | 7) + 1;
      continue;
    }
    let by = factors(sigma, scale, f.border, x >> 2 & 1, r.outer);
    let all = __f32x4_splat(1.0f32);
    let sum_x = __f32x4_load(px, rows[3] + x);
    let sum_y = __f32x4_load(px, rows[3] + x + r.plane);
    let sum_b = __f32x4_load(px, rows[3] + x + 2 * r.plane);
    for k in 0..12 {
      let sad = __f32x4_splat(0.0f32);
      let dx = x + FAR_X[k];
      let row = 3 + FAR_Y[k];
      for c in 0..3 {
        let at = c * r.plane;
        let m = rows[3] + at;
        let n = rows[row] + at;
        let one = apart(__f32x4_load(px, m + x), __f32x4_load(px, n + dx)) + apart(__f32x4_load(px, m + x - 1), __f32x4_load(px, n + dx - 1));
        let two = apart(__f32x4_load(px, m + x + 1), __f32x4_load(px, n + dx + 1)) + apart(__f32x4_load(px, rows[2] + at + x), __f32x4_load(px, rows[row - 1] + at + dx));
        let three = apart(__f32x4_load(px, rows[4] + at + x), __f32x4_load(px, rows[row + 1] + at + dx));
        sad = __f32x4_mul_add(one + two + three, __f32x4_splat(f.scale[c]), sad);
      }
      let w = weight(sad, by);
      all += w;
      sum_x = __f32x4_mul_add(__f32x4_load(px, rows[row] + dx), w, sum_x);
      sum_y = __f32x4_mul_add(__f32x4_load(px, rows[row] + dx + r.plane), w, sum_y);
      sum_b = __f32x4_mul_add(__f32x4_load(px, rows[row] + dx + 2 * r.plane), w, sum_b);
    }
    px = __f32x4_with(px, r.to + x, sum_x / all);
    px = __f32x4_with(px, r.to + x + r.plane, sum_y / all);
    px = __f32x4_with(px, r.to + x + 2 * r.plane, sum_b / all);
    x += 4;
  }
  px
}
```

### `weak edges`

The weak form looks at the samples only, and not at the areas around them.

```fern
<<weak edges>>=
function weak_row(own px: f32[], r: Rows, edges: [f32], first: i32, f: header.Filter): f32[] {
  let x = 0;
  let scale = 1.65f32 * f.last;
  while x < r.w {
    let sigma = edges[first + (x >> 3)];
    if sigma < LIMIT {
      x = (x | 7) + 1;
      continue;
    }
    let by = factors(sigma, scale, f.border, x >> 2 & 1, r.outer);
    let all = __f32x4_splat(1.0f32);
    let mid_x = __f32x4_load(px, r.c + x);
    let mid_y = __f32x4_load(px, r.c + x + r.plane);
    let mid_b = __f32x4_load(px, r.c + x + 2 * r.plane);
    let sum_x = mid_x;
    let sum_y = mid_y;
    let sum_b = mid_b;
    for k in 0..4 {
      let at = x + (if k == 0 { r.b } else if k == 1 { r.c - 1 } else if k == 2 { r.c + 1 } else { r.d });
      let near_x = __f32x4_load(px, at);
      let near_y = __f32x4_load(px, at + r.plane);
      let near_b = __f32x4_load(px, at + 2 * r.plane);
      let sad = apart(near_x, mid_x) * __f32x4_splat(f.scale[0]) + apart(near_y, mid_y) * __f32x4_splat(f.scale[1]) + apart(near_b, mid_b) * __f32x4_splat(f.scale[2]);
      let w = weight(sad, by);
      all += w;
      sum_x = __f32x4_mul_add(near_x, w, sum_x);
      sum_y = __f32x4_mul_add(near_y, w, sum_y);
      sum_b = __f32x4_mul_add(near_b, w, sum_b);
    }
    px = __f32x4_with(px, r.to + x, sum_x / all);
    px = __f32x4_with(px, r.to + x + r.plane, sum_y / all);
    px = __f32x4_with(px, r.to + x + 2 * r.plane, sum_b / all);
    x += 4;
  }
  px
}
```

### `filters`

```fern
<<filters>>=
@derive(cmp.Eq)
enum Kind { Smooth, Strong, Usual, Weak }

// How many rows of samples above and below a row the filter reads.
function reach(k: Kind): i32 {
  match k {
    Smooth | Weak => 1,
    Strong => 3,
    Usual => 2,
  }
}

// `lags` has how many rows each filter is behind the last row with sides.
// `edges` has a number for each 8 by 8 square.
pub struct Filters { kinds: Kind[], lags: i32[], filter: header.Filter, edges: f32[], across: i32 }

pub function filters(f: header.Filter, edges: f32[], across: i32): Filters {
  let kinds: Kind[] = [];
  if f.smooth {
    kinds = kinds.append(Smooth);
  }
  if f.edges >= 3 {
    kinds = kinds.append(Strong);
  }
  if f.edges >= 1 {
    kinds = kinds.append(Usual);
  }
  if f.edges >= 2 {
    kinds = kinds.append(Weak);
  }
  let lags: i32[] = [];
  let lag = 0;
  for k in kinds {
    lag += reach(k);
    lags = lags.append(lag);
  }
  Filters { kinds: kinds, lags: lags, filter: f, edges: edges, across: across }
}

pub function no_filters(): Filters {
  filters(header.Filter { ...header.default_filter(), smooth: false, edges: 0 }, [], 0)
}

pub function behind(f: Filters): i32 {
  let n = f.lags.len();
  if n == 0 { 0 } else { f.lags[n - 1] }
}

// Row `y` of filter `n`, which is one of the three filters of edges.
function edge_filter(own px: f32[], v: Canvas, f: Filters, n: i32, y: i32): f32[] {
  let plane = (v.rows + SPARE) * v.stride;
  let row = y * v.stride + 8;
  let r = Rows {
    a: source(v, y - 2, y, n), b: source(v, y - 1, y, n), c: source(v, y, y, n), d: source(v, y + 1, y, n), e: source(v, y + 2, y, n),
    to: row, plane: plane, w: v.w, outer: (y & 7) == 0 || (y & 7) == 7,
  };
  for c in 0..3 {
    px = saved(px, c * plane + row, c * plane + r.c, v.w);
  }
  let first = (y >> 3) * f.across;
  let kind = f.kinds[n];
  if kind == Strong {
    px = strong_row(px, r, [source(v, y - 3, y, n), r.a, r.b, r.c, r.d, r.e, source(v, y + 3, y, n)], f.edges, first, f.filter);
  } else if kind == Usual {
    px = edge_row(px, r, f.edges, first, f.filter);
  } else {
    px = weak_row(px, r, f.edges, first, f.filter);
  }
  for c in 0..3 {
    px = sides(px, c * plane + row, v.w);
  }
  px
}

// `shape` is the canvas of `px` without its samples.
pub function step(own px: f32[], shape: Canvas, f: Filters, y: i32): f32[] {
  if f.kinds.len() > 0 && y < shape.h {
    for c in 0..3 {
      px = sides(px, at(shape, c, y), shape.w);
    }
  }
  for n in 0..f.kinds.len() {
    let row = y - f.lags[n];
    if row < 0 || row >= shape.h {
      continue;
    }
    px = if f.kinds[n] == Smooth { smoothed(px, shape, row, f.filter) } else { edge_filter(px, shape, f, n, row) };
  }
  px
}

// Does all the filters on all the rows.
pub function filtered(own v: Canvas, f: Filters): Canvas {
  let px = v.px;
  v = Canvas { ...v, px: [] };
  if f.kinds.len() > 0 {
    for y in 0..v.h + behind(f) {
      px = step(px, v, f, y);
    }
  }
  Canvas { ...v, px: px }
}
```
