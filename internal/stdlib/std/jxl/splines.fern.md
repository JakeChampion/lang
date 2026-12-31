# The splines of JPEG XL

This module draws curved lines on a frame. An encoder can use them for thin objects such as hairs. `std/jxl/frame` calls it.

## Model

A spline goes through its points. Along its length the color and the width change, and each has 32 coefficients of a cosine transform.

The module puts a soft dot on the line at each step of one sample. The sum of the dots is the line.

## Contracts

`read` refuses points that are too far away. `draw` gives `None` when the dots cover too many samples, so a small file cannot make the decoder work for a long time.

## Module assembly

```fern
<<*>>=
// The splines of JPEG XL.
import "core/cmp";
import "std/f32";
import "std/i32";
import "std/i64";
import "std/jxl/canvas";
import "std/jxl/entropy";
import "std/jxl/header";

<<splines>>

<<reading>>

<<curves>>

<<dots>>

<<drawing>>
```

### `splines`

```fern
<<splines>>=
pub struct Spline { xs: f32[], ys: f32[], colors: f32[], widths: f32[] }

const FAR: i64 = 8388608i64;
```

### `reading`

The colors have the scale of their channel. The first coefficient has a factor of its own.

```fern
<<reading>>=
const SCALES: f32[] = [0.0042f32, 0.075f32, 0.07f32, 0.3333f32];

function near(x: i64, y: i64): bool {
  x < FAR && x > -FAR && y < FAR && y > -FAR
}

function pair(own s: entropy.In, data: [u8], codes: entropy.Codes, context: i32): (i32, i32, entropy.In) {
  let a = entropy.read_in(s, data, codes, context);
  let x = a.v;
  let b = entropy.read_in(a, data, codes, context);
  (x, b.v, b)
}

// The points where the splines start.
function read_starts(own s: entropy.In, data: [u8], codes: entropy.Codes, n: i32): (i64[], entropy.In) {
  let cur = s;
  let out: i64[] = [];
  let x = 0i64;
  let y = 0i64;
  for i in 0..n {
    let (a, b, r) = pair(cur, data, codes, 1);
    cur = r;
    x = if i == 0 { a as i64 } else { x + entropy.signed(a) as i64 };
    y = if i == 0 { b as i64 } else { y + entropy.signed(b) as i64 };
    if !near(x, y) || x < 0i64 && i == 0 || y < 0i64 && i == 0 {
      return (out, entropy.spoiled(cur));
    }
    out = out.append(x).append(y);
  }
  (out, cur)
}

// `x` and `y` are the start. The file has the changes of the steps.
function read_points(own s: entropy.In, data: [u8], codes: entropy.Codes, n: i32, x: i64, y: i64): (Spline, entropy.In) {
  let cur = s;
  let xs: f32[] = [x as f32];
  let ys: f32[] = [y as f32];
  let dx = 0i64;
  let dy = 0i64;
  let ax = x;
  let ay = y;
  for _ in 0..n {
    let (a, b, r) = pair(cur, data, codes, 4);
    cur = r;
    dx += entropy.signed(a) as i64;
    dy += entropy.signed(b) as i64;
    ax += dx;
    ay += dy;
    if !near(dx, dy) || !near(ax, ay) || dx == 0i64 && dy == 0i64 || entropy.failed(cur) {
      return (Spline { xs: xs, ys: ys, colors: [], widths: [] }, entropy.spoiled(cur));
    }
    xs = xs.append(ax as f32);
    ys = ys.append(ay as f32);
  }
  (Spline { xs: xs, ys: ys, colors: [], widths: [] }, cur)
}

function read_waves(own s: entropy.In, data: [u8], codes: entropy.Codes, own out: f32[], by: f32): (f32[], entropy.In) {
  let cur = s;
  for i in 0..32 {
    cur = entropy.read_in(cur, data, codes, 5);
    let v = entropy.signed(cur.v) as f32 * by;
    out = out.append(if i == 0 { v * 0.70710677f32 } else { v });
  }
  (out, cur)
}

function read_colors(own s: entropy.In, data: [u8], codes: entropy.Codes, own p: Spline, by: f32): (Spline, entropy.In) {
  let cur = s;
  let colors: f32[] = [];
  for c in 0..3 {
    let (more, r) = read_waves(cur, data, codes, colors, SCALES[c] * by);
    colors = more;
    cur = r;
  }
  let (widths, r) = read_waves(cur, data, codes, [], SCALES[3] * by);
  (Spline { ...p, colors: colors, widths: widths }, r)
}

pub function read(own s: entropy.In, data: [u8], z: header.Sizes): (Spline[], entropy.In) {
  let out: Spline[] = [];
  let (codes, c) = entropy.codes(s, data, 6, true);
  if entropy.failed(c) {
    return (out, entropy.spoiled(c));
  }
  let most = (z.w as i64 * (z.h as i64) / 2i64).min(1048576i64) as i32;
  let cur = entropy.read_in(entropy.start(c, data, codes, 0), data, codes, 2);
  let n = cur.v;
  if n < 0 || n >= most {
    return (out, entropy.spoiled(cur));
  }
  read_lines(cur, data, codes, n + 1, most - n - 1)
}

// Reads `n` splines with up to `most` points after the first ones.
function read_lines(own s: entropy.In, data: [u8], codes: entropy.Codes, n: i32, most: i32): (Spline[], entropy.In) {
  let out: Spline[] = [];
  let left = most;
  let (starts, r) = read_starts(s, data, codes, n);
  let cur = entropy.read_in(r, data, codes, 0);
  let fine = entropy.signed(cur.v) as f32 * 0.125f32;
  let by = if fine >= 0.0f32 { 1.0f32 / (1.0f32 + fine) } else { 1.0f32 - fine };
  for i in 0..n {
    cur = entropy.read_in(cur, data, codes, 3);
    let points = cur.v;
    if points < 0 || points > left || entropy.failed(cur) {
      return ([], entropy.spoiled(cur));
    }
    left -= points;
    let (p, e) = read_points(cur, data, codes, points, starts[2 * i], starts[2 * i + 1]);
    let (full, k) = read_colors(e, data, codes, p, by);
    cur = k;
    if entropy.failed(cur) {
      return ([], entropy.spoiled(cur));
    }
    out = out.append(full);
  }
  (out, entropy.finished(cur))
}
```

### `curves`

A Catmull-Rom curve goes through the points, with 16 straight steps between two of them.

```fern
<<curves>>=
struct Line { xs: f32[], ys: f32[] }

// The points with one more at each end.
function longer(v: [f32]): f32[] {
  let n = v.len();
  let out: f32[] = [v[0] + (v[0] - v[1])];
  for p in v {
    out = out.append(p);
  }
  out.append(v[n - 1] + (v[n - 1] - v[n - 2]))
}

// One coordinate of the curve. `t` has the times of the four points `p`.
function on_curve(p: [f32], k: i32, t: [f32], at: f32): f32 {
  let a0 = p[k] + (at - t[0]) / (t[1] - t[0]) * (p[k + 1] - p[k]);
  let a1 = p[k + 1] + (at - t[1]) / (t[2] - t[1]) * (p[k + 2] - p[k + 1]);
  let a2 = p[k + 2] + (at - t[2]) / (t[3] - t[2]) * (p[k + 3] - p[k + 2]);
  let b0 = a0 + (at - t[0]) / (t[2] - t[0]) * (a1 - a0);
  let b1 = a1 + (at - t[1]) / (t[3] - t[1]) * (a2 - a1);
  b0 + (at - t[1]) / (t[2] - t[1]) * (b1 - b0)
}

function curve(s: Spline): Line {
  if s.xs.len() == 1 {
    return Line { xs: s.xs, ys: s.ys };
  }
  let xs = longer(s.xs);
  let ys = longer(s.ys);
  let out_x: f32[] = [];
  let out_y: f32[] = [];
  for k in 0..xs.len() - 3 {
    let t: f32[] = [0.0f32];
    for i in 0..3 {
      let dx = xs[k + i + 1] - xs[k + i];
      let dy = ys[k + i + 1] - ys[k + i];
      t = t.append(t[i] + (dx * dx + dy * dy).sqrt().sqrt());
    }
    out_x = out_x.append(xs[k + 1]);
    out_y = out_y.append(ys[k + 1]);
    for i in 1..16 {
      let at = t[1] + i as f32 / 16.0f32 * (t[2] - t[1]);
      out_x = out_x.append(on_curve(xs, k, t, at));
      out_y = out_y.append(on_curve(ys, k, t, at));
    }
  }
  Line { xs: out_x.append(xs[xs.len() - 2]), ys: out_y.append(ys[ys.len() - 2]) }
}

// Points on the line at steps of one sample. `rest` is the last step.
struct Dots { xs: f32[], ys: f32[], rest: f32 }

function dots(l: Line, most: i64): Option[Dots] {
  let x = l.xs[0];
  let y = l.ys[0];
  let xs: f32[] = [x];
  let ys: f32[] = [y];
  let done = 0.0f32;
  let i = 0;
  while i < l.xs.len() {
    let dx = l.xs[i] - x;
    let dy = l.ys[i] - y;
    let next = (dx * dx + dy * dy).sqrt();
    if done + next >= 1.0f32 {
      let part = (1.0f32 - done) / next;
      x += part * dx;
      y += part * dy;
      xs = xs.append(x);
      ys = ys.append(y);
      done = 0.0f32;
      if xs.len() as i64 > most {
        return None;
      }
    } else {
      done += next;
      x = l.xs[i];
      y = l.ys[i];
      i += 1;
    }
  }
  Some(Dots { xs: xs.append(x), ys: ys.append(y), rest: done })
}
```

### `dots`

```fern
<<dots>>=
struct Dot { x: f32, y: f32, color: f32[], width: f32, strength: f32, reach: f32 }

// The value of 32 coefficients from `first` at the place `at`, from 0 to 1.
function wave(c: [f32], first: i32, at: f32): f32 {
  let sum = 0.0f32;
  for i in 0..32 {
    sum += c[first + i] * (0.09817477f32 * (i as f32) * (31.0f32 * at + 0.5f32)).cos();
  }
  sum * 1.4142135f32
}

function dot(s: Spline, x: f32, y: f32, at: f32, step: f32): Option[Dot] {
  let color: f32[] = [];
  let most = 0.01f32;
  for c in 0..3 {
    let v = wave(s.colors, 32 * c, at);
    color = color.append(v);
    most = most.max((v * step).abs());
  }
  let width = wave(s.widths, 0, at);
  let reach = (2.0f32 * width * width * (6.9077554f32 + most.log())).sqrt();
  if width == 0.0f32 || !(reach >= 0.0f32 && 1.0f32 / width.abs() < 1000000000000.0f32) {
    return None;
  }
  Some(Dot { x: x, y: y, color: color, width: width, strength: 0.25f32 * width * step, reach: reach })
}

// An approximation of the error function.
@inline
function bell(v: f32x4): f32x4 {
  let a = __f32x4_abs(v);
  let one = __f32x4_splat(1.0f32);
  let p = __f32x4_mul_add(a, __f32x4_splat(0.0777394369f32), __f32x4_splat(0.000205260015f32));
  let q = __f32x4_mul_add(p, a, __f32x4_splat(0.232120216f32));
  let r = __f32x4_mul_add(q, a, __f32x4_splat(0.277820801f32));
  let s = __f32x4_mul_add(r, a, one);
  let t = one / (s * s);
  let u = one - t * t;
  __f32x4_select(__f32x4_splat(0.0f32) - u, u, __f32x4_lt(v, __f32x4_splat(0.0f32)))
}
```

### `drawing`

```fern
<<drawing>>=
// Draws the samples of a row from `x0` to `x1`. `at` is the place of the row
// in the first plane, and `plane` is the size of a plane.
function draw_row(own px: f32[], d: Dot, at: i32, plane: i32, x0: i32, x1: i32, dy: f32): f32[] {
  let half = __f32x4_splat(0.5f32);
  let part = __f32x4_splat(0.35355339f32);
  let by = __f32x4_splat(1.0f32 / d.width);
  let x = x0;
  while x < x1 {
    let dx = __f32x4_of(x as f32, (x + 1) as f32, (x + 2) as f32, (x + 3) as f32) - __f32x4_splat(d.x);
    let away = __f32x4_sqrt(dx * dx + __f32x4_splat(dy * dy)) * half;
    let v = bell((away + part) * by) - bell((away - part) * by);
    let force = v * v * __f32x4_splat(d.strength);
    for c in 0..3 {
      let k = at + c * plane + x;
      px = __f32x4_with(px, k, __f32x4_mul_add(force, __f32x4_splat(d.color[c]), __f32x4_load(px, k)));
    }
    x += 4;
  }
  px
}

function draw_dot(own px: f32[], shape: canvas.Canvas, d: Dot): f32[] {
  let x0 = ((d.x - d.reach + 0.5f32) as i32).max(0);
  let x1 = ((d.x + d.reach + 1.5f32) as i32).min(shape.w);
  let y0 = ((d.y - d.reach + 0.5f32) as i32).max(0);
  let y1 = ((d.y + d.reach + 1.5f32) as i32).min(shape.h);
  let plane = canvas.at(shape, 1, 0) - canvas.at(shape, 0, 0);
  for y in y0..y1 {
    px = draw_row(px, d, canvas.at(shape, 0, y), plane, x0, x1, y as f32 - d.y);
  }
  px
}

// The number of samples that a dot can cover.
function cost(d: Dot): i64 {
  let side = 2.0f32 * d.reach + 2.0f32;
  if side >= 32768.0f32 { 1099511627776i64 } else { (side * side) as i64 }
}

function draw_spline(own px: f32[], shape: canvas.Canvas, s: Spline, left: i64): Option[(f32[], i64)] {
  let Some(line) = dots(curve(s), left) else {
    return None;
  };
  let n = line.xs.len();
  let long = (n - 2) as f32 + line.rest;
  if long <= 0.0f32 {
    return Some((px, left));
  }
  for i in 0..n {
    let at = (i as f32 / long).min(1.0f32);
    match dot(s, line.xs[i], line.ys[i], at, if i == n - 1 { line.rest } else { 1.0f32 }) {
      Some(d) => {
        left -= cost(d);
        if left <= 0i64 {
          return None;
        }
        px = draw_dot(px, shape, d);
      },
      None => {
        left -= 4i64;
      }
    }
  }
  Some((px, left))
}

// Adds the parts of Y to X and B.
function tinted(own s: Spline, x_part: f32, b_part: f32): Spline {
  let colors = s.colors;
  s = Spline { ...s, colors: [] };
  for i in 0..32 {
    let y = colors[32 + i];
    let x = colors[i] + x_part * y;
    let b = colors[64 + i] + b_part * y;
    colors = colors.with(i, x).with(64 + i, b);
  }
  Spline { ...s, colors: colors }
}

// `x_part` and `b_part` are the parts of Y in X and B.
pub function draw(own v: canvas.Canvas, list: [Spline], x_part: f32, b_part: f32): Option[canvas.Canvas] {
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  let left = (16i64 * (v.w as i64) * (v.h as i64) + 65536i64).min(1073741824i64);
  for s in list {
    let Some((next, rest)) = draw_spline(px, v, tinted(s, x_part, b_part), left) else {
      return None;
    };
    px = next;
    left = rest;
  }
  Some(canvas.Canvas { ...v, px: px })
}
```
