# The noise of JPEG XL

This module adds noise to a frame. An encoder does not store the noise of a camera, but tells how strong it is. `std/jxl/frame` calls it.

## Model

A generator gives the same noise for each decoder. Its start comes from the number of the frame and the place of the group. A filter then keeps only the fine part of the noise.

The strength is a table of eight points on the brightness of the red and the green light.

## Contracts

`add` changes the planes X, Y and B of a full frame.

## Module assembly

```fern
<<*>>=
// The noise of JPEG XL.
import "std/f32";
import "std/i32";
import "std/jxl/canvas";
import "std/jxl/entropy";

<<strength>>

<<generator>>

<<filter>>

<<adding>>
```

### `strength`

```fern
<<strength>>=
pub function read(own s: entropy.In, data: [u8]): (f32[], entropy.In) {
  let cur = s;
  let out: f32[] = [];
  for _ in 0..8 {
    cur = entropy.bits(cur, data, 10);
    out = out.append(cur.v as f32 / 1024.0f32);
  }
  (out, cur)
}

function strength(table: [f32], v: f32): f32 {
  let at = (v * 6.0f32).max(0.0f32);
  let k = (at.min(100.0f32) as i32).min(5);
  let part = if at >= 6.0f32 { 1.0f32 } else { at - k as f32 };
  ((table[k + 1] - table[k]) * part + table[k]).max(0.0f32).min(1.0f32)
}
```

### `generator`

The generator is Xorshift128+ with eight lanes. Each lane gives two samples between 1 and 2.

```fern
<<generator>>=
function split(v: u64): u64 {
  let a = (v ^ v >> 30u64) * 0xBF58476D1CE4E5B9u64;
  let b = (a ^ a >> 27u64) * 0x94D049BB133111EBu64;
  b ^ b >> 31u64
}

function lanes(high: i32, low: i32): u64[] {
  let v = split((high as u64 << 32u64 | low as u64) + 0x9E3779B97F4A7C15u64);
  let out: u64[] = [v];
  for i in 1..8 {
    out = out.append(split(out[i - 1]));
  }
  out
}

struct Dice { a: u64[], b: u64[] }

// The part of a plane that one group has.
struct Part { x: i32, y: i32, w: i32, h: i32, stride: i32 }

function sample(v: u64): f32 {
  1.0f32 + ((v >> 9u64 & 8388607u64) as i32) as f32 / 8388608.0f32
}

function filled(own px: f32[], own d: Dice, p: Part): (f32[], Dice) {
  let a = d.a;
  let b = d.b;
  d = Dice { a: [], b: [] };
  for y in 0..p.h {
    let at = (p.y + y) * p.stride + p.x;
    let x = 0;
    // A row whose width is a multiple of 16 takes one more step.
    while x <= p.w {
      for i in 0..8 {
        let old = a[i];
        let s0 = b[i];
        let bits = old + s0;
        let s1 = old ^ old << 23u64;
        a = a.with(i, s0);
        b = b.with(i, s1 ^ s0 ^ s1 >> 18u64 ^ s0 >> 5u64);
        if x + 2 * i < p.w {
          px = px.with(at + x + 2 * i, sample(bits & 4294967295u64));
        }
        if x + 2 * i + 1 < p.w {
          px = px.with(at + x + 2 * i + 1, sample(bits >> 32u64));
        }
      }
      x += 16;
    }
  }
  (px, Dice { a: a, b: b })
}
```

### `filter`

```fern
<<filter>>=
function mirrored(i: i32, n: i32): i32 {
  let k = i;
  while k < 0 || k >= n {
    k = if k < 0 { -k - 1 } else { 2 * n - 1 - k };
  }
  k
}

// Takes away the average of the 25 samples around each sample.
function sharpened(px: [f32], w: i32, h: i32): f32[] {
  let out = __alloc_f32(w * h);
  let sums = __alloc_f32(w);
  for y in 0..h {
    for x in 0..w {
      sums = sums.with(x, 0.0f32);
    }
    for k in y - 2..y + 3 {
      let at = mirrored(k, h) * w;
      for x in 0..w {
        sums = sums.with(x, sums[x] + px[at + x]);
      }
    }
    for x in 0..w {
      let sum = 0.0f32;
      for k in x - 2..x + 3 {
        sum += sums[if k >= 0 && k < w { k } else { mirrored(k, w) }];
      }
      out = out.with(y * w + x, sum * 0.16f32 - 4.0f32 * px[y * w + x]);
    }
  }
  out
}
```

### `adding`

```fern
<<adding>>=
// The noise of a frame: red, green, and the part that both have.
function planes(w: i32, h: i32, side: i32, number: i32): f32[][] {
  let r = __alloc_f32(w * h);
  let g = __alloc_f32(w * h);
  let c = __alloc_f32(w * h);
  let y = 0;
  while y < h {
    let x = 0;
    while x < w {
      let p = Part { x: x, y: y, w: side.min(w - x), h: side.min(h - y), stride: w };
      let (r2, d) = filled(r, Dice { a: lanes(number >> 16, number & 65535), b: lanes(x, y) }, p);
      let (g2, e) = filled(g, d, p);
      let (c2, _) = filled(c, e, p);
      r = r2;
      g = g2;
      c = c2;
      x += side;
    }
    y += side;
  }
  [sharpened(r, w, h), sharpened(g, w, h), sharpened(c, w, h)]
}

// `number` is the number of the frame. The top half counts the shown frames,
// and the low half the hidden frames after them. `side` is the width of a group, and `x_part` and `b_part` are the parts of Y in X and B.
pub function add(own v: canvas.Canvas, table: [f32], side: i32, number: i32, x_part: f32, b_part: f32): canvas.Canvas {
  let from = planes(v.w, v.h, side, number);
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  for row in 0..v.h {
    let ax = canvas.at(v, 0, row);
    let ay = canvas.at(v, 1, row);
    let ab = canvas.at(v, 2, row);
    for k in 0..v.w {
      let i = row * v.w + k;
      let x = px[ax + k];
      let y = px[ay + k];
      let b = px[ab + k];
      let both = 0.9921875f32 * from[2][i];
      let red = 0.22f32 * strength(table, (y + x) * 0.5f32) * (0.0078125f32 * from[0][i] + both);
      let green = 0.22f32 * strength(table, (y - x) * 0.5f32) * (0.0078125f32 * from[1][i] + both);
      let sum = red + green;
      px = px.with(ax + k, x + x_part * sum + (red - green)).with(ay + k, y + sum).with(ab + k, b + b_part * sum);
    }
  }
  canvas.Canvas { ...v, px: px }
}
```
