# The colors of JPEG XL

This module changes the samples of a frame to sRGB, and then to bytes. `std/jxl/decode` calls it.

## Model

Most lossy pictures use XYB. Its three planes are near to what the eye sees: red against green, brightness, and blue. The file tells the change from XYB to linear light, and the result of that change has the red, green and blue of sRGB.

Other pictures have the samples of their own space. A curve gives the light of a sample, and a matrix changes the light to the colors of sRGB.

A picture with a high brightness range keeps its usual colors. Only light that is near to the limit of sRGB, or above it, gets darker.

## Contracts

`from_space` knows the profiles that `std/icc` can read. It leaves the samples as they are for a different profile.

A `Change` works on one row at a time. It can change up to three samples after the end of the row.

## Module assembly

```fern
<<*>>=
// The colors of JPEG XL.
import "std/f32";
import "std/f64";
import "std/i32";
import "std/icc";
import "std/jxl/canvas";
import "std/jxl/header";

<<the curve>>

<<changes>>

<<bright light>>

<<from xyb>>

<<from ycc>>

<<curves>>

<<other spaces>>

<<spot colors>>

<<bytes>>

<<pictures>>
```

### `the curve`

The curve of sRGB has a power function. A quotient of two polynomials in the square root of the light is within 0.000001 of it, from 0 to 1.

```fern
<<the curve>>=
// The curve of sRGB, from light to samples.
@inline
function shown(v: f32x4): f32x4 {
  let a = __f32x4_abs(v);
  let s = __f32x4_sqrt(a);
  let p = __f32x4_mul_add(s, __f32x4_splat(12.5531494f32), __f32x4_splat(60.8929013f32));
  p = __f32x4_mul_add(__f32x4_mul_add(p, s, __f32x4_splat(27.7924339f32)), s, __f32x4_splat(0.890596545f32));
  p = __f32x4_mul_add(p, s, __f32x4_splat(-0.0502256606f32));
  let q = __f32x4_mul_add(s, __f32x4_splat(19.2037879f32), __f32x4_splat(60.1342604f32));
  q = __f32x4_mul_add(__f32x4_mul_add(q, s, __f32x4_splat(21.7408204f32)), s, __f32x4_splat(1.0f32));
  let e = __f32x4_select(a * __f32x4_splat(12.92f32), p / q, __f32x4_lt(a, __f32x4_splat(0.0031308f32)));
  __f32x4_select(__f32x4_splat(0.0f32) - e, e, __f32x4_lt(v, __f32x4_splat(0.0f32)))
}
```

### `changes`

```fern
<<changes>>=
// What the three samples of a pixel are before the change.
enum Samples { Srgb, Xyb, Ycc, Curved }

// `matrix` goes from light to the light of sRGB. `curves` has the light for
// each step of the three samples. `white` is the brightness of white, and
// `most` the brightest light, where white is 1.
pub struct Change { from: Samples, matrix: f32[], bias: f32[], curves: f32[], high: bool, scene: bool, white: f32, most: f32 }

const NONE: Change = Change { from: Srgb, matrix: [], bias: [], curves: [], high: false, scene: false, white: 1.0f32, most: 1.0f32 };

// The places of the three rows of colors.
struct Rows { a: i32, b: i32, c: i32, w: i32 }

function rows_at(v: canvas.Canvas, y: i32): Rows {
  Rows { a: canvas.at(v, 0, y), b: canvas.at(v, 1, y), c: canvas.at(v, 2, y), w: v.w }
}

function changed(own px: f32[], by: Change, r: Rows): f32[] {
  match by.from {
    Xyb => xyb_row(px, by, r),
    Ycc => ycc_row(px, r),
    Curved => space_row(px, by, r),
    Srgb => px,
  }
}
```

### `bright light`

White in a usual picture has 203 candelas for each square meter in a picture with a high range. Light below 60% of that stays as it is. The brightest light of the picture becomes white.

```fern
<<bright light>>=
const PQ: i32 = 16;

const HLG: i32 = 18;

function is_high(c: header.Colors): bool {
  !c.profile && (c.transfer == PQ || c.transfer == HLG)
}

const KNEE: f32 = 0.6f32;

// The factor for a color whose largest part is `m`. `most` is the largest
// part that a color of the picture can have.
@inline
function dimmed(m: f32x4, most: f32): f32x4 {
  let one = __f32x4_splat(1.0f32);
  let knee = __f32x4_splat(KNEE);
  let room = __f32x4_splat(1.0f32 - KNEE);
  let end = (most.max(1.0f32) - KNEE) / (1.0f32 - KNEE);
  let x = __f32x4_max(m - knee, __f32x4_splat(0.0f32)) / room;
  let y = x * __f32x4_mul_add(x, __f32x4_splat(1.0f32 / (end * end)), one) / (one + x);
  __f32x4_select(one, __f32x4_mul_add(y, room, knee) / __f32x4_max(m, knee), __f32x4_lt(m, knee))
}
```

### `from xyb`

```fern
<<from xyb>>=
@inline
function row_of(m: [f32], k: i32, a: f32x4, b: f32x4, c: f32x4): f32x4 {
  __f32x4_mul_add(a, __f32x4_splat(m[k]), __f32x4_mul_add(b, __f32x4_splat(m[k + 1]), c * __f32x4_splat(m[k + 2])))
}

@inline
function cubed(v: f32x4, bias: f32): f32x4 {
  __f32x4_mul_add(v * v, v, __f32x4_splat(bias))
}

function root(v: f32): f32 {
  if v < 0.0f32 { 0.0f32 - (0.0f32 - v).pow(0.33333334f32) } else { v.pow(0.33333334f32) }
}

pub function from_xyb(p: header.Picture): Change {
  let high = is_high(p.colors);
  let white = if high { 203.0f32 } else { p.nits };
  let m: f32[] = [];
  for v in p.opsin.matrix {
    m = m.append(v * 255.0f32 / white);
  }
  Change { ...NONE, from: Xyb, matrix: m, bias: p.opsin.bias, high: high, white: white, most: p.nits / white }
}

function xyb_row(own px: f32[], by: Change, r: Rows): f32[] {
  let m = by.matrix;
  let bias = by.bias;
  let ra = __f32x4_splat(root(bias[0]));
  let rb = __f32x4_splat(root(bias[1]));
  let rc = __f32x4_splat(root(bias[2]));
  let i = 0;
  while i < r.w {
    let x = __f32x4_load(px, r.a + i);
    let y = __f32x4_load(px, r.b + i);
    let a = cubed(y + x - ra, bias[0]);
    let b = cubed(y - x - rb, bias[1]);
    let c = cubed(__f32x4_load(px, r.c + i) - rc, bias[2]);
    let red = row_of(m, 0, a, b, c);
    let green = row_of(m, 3, a, b, c);
    let blue = row_of(m, 6, a, b, c);
    if by.high {
      let less = dimmed(__f32x4_max(__f32x4_max(red, green), blue), by.most);
      red *= less;
      green *= less;
      blue *= less;
    }
    px = __f32x4_with(px, r.a + i, shown(red));
    px = __f32x4_with(px, r.b + i, shown(green));
    px = __f32x4_with(px, r.c + i, shown(blue));
    i += 4;
  }
  px
}
```

### `from ycc`

```fern
<<from ycc>>=
// From Cb, Y and Cr to red, green and blue.
pub function from_ycc(): Change {
  Change { ...NONE, from: Ycc }
}

function ycc_row(own px: f32[], r: Rows): f32[] {
  let i = 0;
  while i < r.w {
    let y = __f32x4_load(px, r.b + i) + __f32x4_splat(0.5019608f32);
    let cb = __f32x4_load(px, r.a + i);
    let cr = __f32x4_load(px, r.c + i);
    px = __f32x4_with(px, r.a + i, __f32x4_mul_add(cr, __f32x4_splat(1.402f32), y));
    px = __f32x4_with(px, r.b + i, __f32x4_mul_add(cb, __f32x4_splat(-0.34413629f32), __f32x4_mul_add(cr, __f32x4_splat(-0.71413629f32), y)));
    px = __f32x4_with(px, r.c + i, __f32x4_mul_add(cb, __f32x4_splat(1.772f32), y));
    i += 4;
  }
  px
}
```

### `curves`

```fern
<<curves>>=
// The light of the sample `v`, from 0 to 1. For the two curves of a high
// range, 1 is the white of a usual picture.
function light(c: header.Colors, v: f64): f64 {
  if c.gamma > 0.0 {
    return v.pow(1.0 / c.gamma);
  }
  match c.transfer {
    1 => if v < 0.081242858 { v / 4.5 } else { ((v + 0.099296827) / 1.099296827).pow(1.0 / 0.45) },
    8 => v,
    16 => from_pq(v) * 10000.0 / 203.0,
    17 => v.pow(2.6),
    18 => from_hlg(v),
    _ => if v <= 0.04045 { v / 12.92 } else { ((v + 0.055) / 1.055).pow(2.4) },
  }
}

function from_pq(v: f64): f64 {
  let e = v.pow(1.0 / 78.84375);
  ((e - 0.8359375).max(0.0) / (18.8515625 - 18.6875 * e)).pow(1.0 / 0.1593017578125)
}

// The light of the scene, from 0 to 1.
function from_hlg(v: f64): f64 {
  if v <= 0.5 { v * v / 3.0 } else { (((v - 0.55991073) / 0.17883277).exp() + 0.28466892) / 12.0 }
}
```

### `other spaces`

```fern
<<other spaces>>=
const STEPS: i32 = 4096;

const SAME: f32[] = [1.0f32, 0.0f32, 0.0f32, 0.0f32, 1.0f32, 0.0f32, 0.0f32, 0.0f32, 1.0f32];

function space(curves: f32[], matrix: f32[]): Change {
  Change { ...NONE, from: Curved, curves: curves, matrix: if matrix.len() == 9 { matrix } else { SAME } }
}

// The matrix in columns from red, green and blue to XYZ. `at` has the places
// of white, red, green and blue.
function to_xyz(at: [f64]): f64[] {
  let m: f64[] = [];
  for k in 1..4 {
    let x = at[2 * k];
    let y = at[2 * k + 1];
    m = m.append(x / y).append(1.0).append((1.0 - x - y) / y);
  }
  let wx = at[0] / at[1];
  let wz = (1.0 - at[0] - at[1]) / at[1];
  // The three factors that give white.
  let all = determinant(m);
  let by: f64[] = [];
  for k in 0..3 {
    by = by.append(determinant(m.with(3 * k, wx).with(3 * k + 1, 1.0).with(3 * k + 2, wz)) / all);
  }
  let out: f64[] = [];
  for i in 0..9 {
    out = out.append(m[i] * by[i / 3]);
  }
  out
}

// The determinant of a matrix with three columns.
function determinant(m: [f64]): f64 {
  m[0] * (m[4] * m[8] - m[7] * m[5]) - m[3] * (m[1] * m[8] - m[7] * m[2]) + m[6] * (m[1] * m[5] - m[4] * m[2])
}

function narrow(v: [f64]): f32[] {
  let out: f32[] = [];
  for x in v {
    out = out.append(x as f32);
  }
  out
}

function space_of(c: header.Colors): Option[Change] {
  let curve: f32[] = [];
  for i in 0..STEPS + 1 {
    curve = curve.append(light(c, i as f64 / (STEPS as f64)) as f32);
  }
  if c.space == 1 {
    return Some(space(thrice(curve), []));
  }
  let at = c.points;
  let white: f64[] = [at[0] / at[1], 1.0, (1.0 - at[0] - at[1]) / at[1]];
  let Some(p) = icc.calibrated(white, [1.0, 1.0, 1.0], to_xyz(at)) else {
    return None;
  };
  Some(space(thrice(curve), narrow(p.light)))
}

function thrice(v: [f32]): f32[] {
  let out: f32[] = [];
  for _ in 0..3 {
    for x in v {
      out = out.append(x);
    }
  }
  out
}

function profiled(profile: [u8]): Option[Change] {
  match icc.parse(profile) {
    Err(_) => None,
    Ok(p) => {
      let curves: f32[] = [];
      for c in p.curves {
        for i in 0..STEPS + 1 {
          curves = curves.append(c.at(i as f64 / (STEPS as f64)) as f32);
        }
      }
      Some(space(if p.curves.len() == 1 { thrice(curves) } else { curves }, narrow(p.light)))
    },
  }
}

@inline
function bent(curves: [f32], first: i32, v: f32): f32 {
  let at = v.max(0.0f32).min(1.0f32) * (STEPS as f32);
  let i = at as i32;
  let k = first + i;
  if i >= STEPS {
    return curves[k];
  }
  curves[k] + (curves[k + 1] - curves[k]) * (at - i as f32)
}

function bent_row(own px: f32[], curves: [f32], c: i32, at: i32, w: i32): f32[] {
  let first = c * (STEPS + 1);
  for i in at..at + w {
    px = px.with(i, bent(curves, first, px[i]));
  }
  px
}

// The light that a screen gives for the light of a scene.
function on_screen(y: f32x4, most: f32): f32x4 {
  let v = __f32x4_max(y, __f32x4_splat(0.000001f32));
  __f32x4_splat(most) * __f32x4_of(__f32x4_lane(v, 0).pow(0.2f32), __f32x4_lane(v, 1).pow(0.2f32), __f32x4_lane(v, 2).pow(0.2f32), __f32x4_lane(v, 3).pow(0.2f32))
}

function space_row(own px: f32[], by: Change, r: Rows): f32[] {
  px = bent_row(px, by.curves, 0, r.a, r.w);
  px = bent_row(px, by.curves, 1, r.b, r.w);
  px = bent_row(px, by.curves, 2, r.c, r.w);
  let m = by.matrix;
  let i = 0;
  while i < r.w {
    let x = __f32x4_load(px, r.a + i);
    let y = __f32x4_load(px, r.b + i);
    let z = __f32x4_load(px, r.c + i);
    let red = row_of(m, 0, x, y, z);
    let green = row_of(m, 3, x, y, z);
    let blue = row_of(m, 6, x, y, z);
    if by.high {
      let more = if by.scene { on_screen(row_of(BRIGHT, 0, red, green, blue), by.most) } else { __f32x4_splat(1.0f32) };
      let less = more * dimmed(more * __f32x4_max(__f32x4_max(red, green), blue), by.most);
      red *= less;
      green *= less;
      blue *= less;
    }
    px = __f32x4_with(px, r.a + i, shown(red));
    px = __f32x4_with(px, r.b + i, shown(green));
    px = __f32x4_with(px, r.c + i, shown(blue));
    i += 4;
  }
  px
}

// The parts of red, green and blue in the brightness.
const BRIGHT: f32[] = [0.2126f32, 0.7152f32, 0.0722f32];

// From red, green and blue of a different space to sRGB.
pub function from_space(p: header.Picture, profile: [u8]): Change {
  let found = if p.colors.profile { profiled(profile) } else { space_of(p.colors) };
  let Some(s) = found else {
    return NONE;
  };
  Change { ...s, high: is_high(p.colors), scene: p.colors.transfer == HLG, white: 203.0f32, most: p.nits / 203.0f32 }
}
```

### `spot colors`

```fern
<<spot colors>>=
// Prints the spot colors over row `y`.
function printed(own px: f32[], v: canvas.Canvas, p: header.Picture, y: i32): f32[] {
  for i in 0..p.extras.len() {
    let e = p.extras[i];
    if e.kind != 2 || e.spot.len() < 4 {
      continue;
    }
    let from = canvas.at(v, 3 + i, y);
    for c in 0..3 {
      let to = canvas.at(v, c, y);
      for x in 0..v.w {
        let ink = px[from + x] * e.spot[3];
        px = px.with(to + x, ink * e.spot[c] + (1.0f32 - ink) * px[to + x]);
      }
    }
  }
  px
}
```

### `bytes`

```fern
<<bytes>>=
// Four samples as numbers from 0 to 255.
@inline
function levels(v: f32x4): i32x4 {
  let zero = __f32x4_splat(0.0f32);
  let one = __f32x4_splat(1.0f32);
  __f32x4_to_i32(__f32x4_mul_add(__f32x4_max(__f32x4_min(v, one), zero), __f32x4_splat(255.0f32), __f32x4_splat(0.5f32)))
}

// Writes a row of pixels from byte `to`. `alpha` is the place of the row of
// alpha, or -1.
function packed(own out: u8[], to: i32, px: [f32], r: Rows, alpha: i32): u8[] {
  let i = 0;
  while i < r.w {
    let red = levels(__f32x4_load_view(px, r.a + i));
    let green = __i32x4_shl(levels(__f32x4_load_view(px, r.b + i)), 8);
    let blue = __i32x4_shl(levels(__f32x4_load_view(px, r.c + i)), 16);
    let a = if alpha < 0 { __i32x4_splat(-16777216) } else { __i32x4_shl(levels(__f32x4_load_view(px, alpha + i)), 24) };
    let v = __i32x4_or(__i32x4_or(red, green), __i32x4_or(blue, a));
    let at = to + 4 * i;
    out = if at + 16 <= out.len() { __i32x4_with(out, at, v) } else { last_bytes(out, at, v) };
    i += 4;
  }
  out
}

function last_bytes(own out: u8[], at: i32, v: i32x4): u8[] {
  let four = __i32x4_with(__alloc_u8(16), 0, v);
  for i in at..out.len() {
    out = out.with(i, four[i - at]);
  }
  out
}
```

### `pictures`

```fern
<<pictures>>=
// Changes the colors of the whole canvas.
pub function change(own v: canvas.Canvas, by: Change): canvas.Canvas {
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  for y in 0..v.h {
    px = changed(px, by, rows_at(v, y));
  }
  canvas.Canvas { ...v, px: px }
}

// The red, green, blue and alpha of the picture. This does the filters and
// the changes of the colors row by row.
pub function pixels(own v: canvas.Canvas, todo: canvas.Filters, list: [Change], p: header.Picture): u8[] {
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  let out = __alloc_u8(4 * v.w * v.h);
  let a = p.alpha();
  let behind = canvas.behind(todo);
  for y in 0..v.h + behind {
    px = canvas.step(px, v, todo, y);
    let row = y - behind;
    if row < 0 {
      continue;
    }
    let r = rows_at(v, row);
    for by in list {
      px = changed(px, by, r);
    }
    px = printed(px, v, p, row);
    out = packed(out, 4 * row * v.w, px, r, if a < 0 { -1 } else { canvas.at(v, 3 + a, row) });
  }
  out
}
```
