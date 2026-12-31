# The patches of JPEG XL

This module copies parts of an earlier frame into a frame. An encoder uses this for shapes that a picture has many times, such as letters. `std/jxl/frame` calls it.

## Model

A `Patch` is a rectangle of an earlier frame, and each patch has a list of places. At each place, each channel has its own way to mix.

## Contracts

`read` refuses a patch that is not fully in its source or not fully in the frame. It also limits the number of patches.

## Module assembly

```fern
<<*>>=
// The patches of JPEG XL.
import "core/cmp";
import "std/i32";
import "std/i64";
import "std/jxl/canvas";
import "std/jxl/entropy";
import "std/jxl/header";
import "std/jxl/layer";

<<patches>>

<<reading>>

<<drawing>>
```

### `patches`

```fern
<<patches>>=
// `mode` is 0 to do nothing, 1 to replace, 2 to add, 3 to multiply, 4 to
// blend and 6 to add with alpha. In mode 5 and mode 7 the patch is below.
struct Mode { mode: i32, alpha: i32, clamp: bool }

struct Spot { x: i32, y: i32, modes: Mode[] }

pub struct Patch { source: i32, x: i32, y: i32, w: i32, h: i32, spots: Spot[] }
```

### `reading`

```fern
<<reading>>=
function read_mode(own s: entropy.In, data: [u8], codes: entropy.Codes, extras: i32): (Mode, entropy.In) {
  let r = entropy.read_in(s, data, codes, 5);
  let mode = r.v;
  let cur = r;
  let alpha = 0;
  let clamp = false;
  if mode >= 4 && extras > 1 {
    cur = entropy.read_in(cur, data, codes, 8);
    alpha = cur.v;
  }
  if mode >= 3 {
    cur = entropy.read_in(cur, data, codes, 9);
    clamp = cur.v != 0;
  }
  let good = mode >= 0 && mode <= 7 && alpha >= 0 && (alpha == 0 || alpha < extras);
  (Mode { mode: mode, alpha: alpha, clamp: clamp }, if good { cur } else { entropy.spoiled(cur) })
}

function inside(x: i32, w: i32, all: i32): bool {
  x >= 0 && w > 0 && w <= all && x <= all - w
}

function read_patch(own s: entropy.In, data: [u8], codes: entropy.Codes): (Patch, i32, entropy.In) {
  let cur = s;
  let v: i32[] = [];
  for context in [1, 3, 3, 2, 2, 7] {
    cur = entropy.read_in(cur, data, codes, context);
    v = v.append(cur.v);
  }
  (Patch { source: v[0], x: v[1], y: v[2], w: v[3] + 1, h: v[4] + 1, spots: [] }, v[5] + 1, cur)
}

function is_good(p: Patch, slots: [layer.Layer]): bool {
  p.source >= 0 && p.source < slots.len() && slots[p.source].raw && inside(p.x, p.w, slots[p.source].v.w) && inside(p.y, p.h, slots[p.source].v.h)
}

// The places of a patch. Each place after the first is relative to the last.
function read_spots(own s: entropy.In, data: [u8], codes: entropy.Codes, extras: i32, own p: Patch, count: i32, z: header.Sizes): (Patch, entropy.In) {
  let cur = s;
  let spots: Spot[] = [];
  let x = 0;
  let y = 0;
  for i in 0..count {
    cur = entropy.read_in(cur, data, codes, if i == 0 { 4 } else { 6 });
    x = if i == 0 { cur.v } else { x + entropy.signed(cur.v) };
    cur = entropy.read_in(cur, data, codes, if i == 0 { 4 } else { 6 });
    y = if i == 0 { cur.v } else { y + entropy.signed(cur.v) };
    let modes: Mode[] = [];
    for _ in 0..extras + 1 {
      let (m, r) = read_mode(cur, data, codes, extras);
      cur = r;
      modes = modes.append(m);
    }
    if entropy.failed(cur) || !inside(x, p.w, z.w) || !inside(y, p.h, z.h) {
      return (p, entropy.spoiled(cur));
    }
    spots = spots.append(Spot { x: x, y: y, modes: modes });
  }
  (Patch { ...p, spots: spots }, cur)
}

pub function read(own s: entropy.In, data: [u8], extras: i32, z: header.Sizes, slots: [layer.Layer]): (Patch[], entropy.In) {
  let out: Patch[] = [];
  let (codes, c) = entropy.codes(s, data, 10, true);
  if entropy.failed(c) {
    return (out, entropy.spoiled(c));
  }
  let cur = entropy.read_in(entropy.start(c, data, codes, 0), data, codes, 0);
  let n = cur.v;
  let most = 1024i64 + z.w as i64 * (z.h as i64) / 4i64;
  if n < 0 || n as i64 > most {
    return (out, entropy.spoiled(cur));
  }
  read_all(cur, data, codes, n, (4i64 * most).min(4194304i64) as i32, extras, z, slots)
}

// Reads `n` patches with up to `most` places.
function read_all(own s: entropy.In, data: [u8], codes: entropy.Codes, n: i32, most: i32, extras: i32, z: header.Sizes, slots: [layer.Layer]): (Patch[], entropy.In) {
  let out: Patch[] = [];
  let cur = s;
  let left = most;
  for _ in 0..n {
    let (p, count, r) = read_patch(cur, data, codes);
    cur = r;
    if count < 1 || count > left || !is_good(p, slots) || entropy.failed(cur) {
      return ([], entropy.spoiled(cur));
    }
    left -= count;
    let (full, e) = read_spots(cur, data, codes, extras, p, count, z);
    cur = e;
    if cur.bad {
      return ([], cur);
    }
    out = out.append(full);
  }
  (out, entropy.finished(cur))
}
```

### `drawing`

A mix uses the alpha from before the patch, so the rows of alpha are copied before the first channel changes.

```fern
<<drawing>>=
// A rectangle in a plane. `at` is the place of its first sample.
struct Rect { at: i32, w: i32, h: i32, stride: i32 }

function rows_of(px: [f32], r: Rect): f32[] {
  let out = __alloc_f32(r.w * r.h);
  for y in 0..r.h {
    let at = r.at + y * r.stride;
    for x in 0..r.w {
      out = out.with(y * r.w + x, px[at + x]);
    }
  }
  out
}

const REPLACE: layer.Way = layer.Way { kind: 0, clamp: false, alpha: false, premultiplied: false };

function mixed(own px: f32[], r: Rect, way: layer.Way, below: bool, over: [f32], a: [f32], under_a: [f32]): f32[] {
  for y in 0..r.h {
    let at = r.at + y * r.stride;
    for x in 0..r.w {
      let i = y * r.w + x;
      let old = px[at + x];
      let v = if below { layer.mix(way, over[i], old, under_a[i], a[i]) } else { layer.mix(way, old, over[i], a[i], under_a[i]) };
      px = px.with(at + x, v);
    }
  }
  px
}

function added(own px: f32[], r: Rect, over: [f32]): f32[] {
  for y in 0..r.h {
    let at = r.at + y * r.stride;
    for x in 0..r.w {
      px = px.with(at + x, px[at + x] + over[y * r.w + x]);
    }
  }
  px
}

function plain_mode(m: Mode, p: header.Picture): Mode {
  if m.mode < 4 || p.alpha() >= 0 {
    return m;
  }
  Mode { ...m, mode: if m.mode >= 6 { 2 } else { 1 } }
}

function rect(v: canvas.Canvas, c: i32, x: i32, y: i32, q: Patch): Rect {
  Rect { at: canvas.at(v, c, y) + x, w: q.w, h: q.h, stride: v.stride }
}

// The rows of the alpha of a mode, or none when the mode has no alpha.
function alpha_rows(v: canvas.Canvas, px: [f32], m: Mode, x: i32, y: i32, q: Patch): f32[] {
  if m.mode < 4 || 3 + m.alpha >= v.count { [] } else { rows_of(px, rect(v, 3 + m.alpha, x, y, q)) }
}

// The mode for each plane. A blend of the colors also blends their alpha.
function modes_of(s: Spot, p: header.Picture): Mode[] {
  let out: Mode[] = [];
  for m in s.modes {
    out = out.append(plain_mode(m, p));
  }
  let first = out[0];
  if first.mode == 4 || first.mode == 5 { out.with(1 + first.alpha, first) } else { out }
}

function draw_spot(own v: canvas.Canvas, p: header.Picture, q: Patch, s: Spot, from: canvas.Canvas): canvas.Canvas {
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  let modes = modes_of(s, p);
  let alphas: f32[][] = [];
  for m in modes {
    alphas = alphas.append(alpha_rows(v, px, m, s.x, s.y, q));
  }
  for c in 0..v.count.min(from.count) {
    let k = (c - 2).max(0);
    let m = modes[k];
    let to = rect(v, c, s.x, s.y, q);
    let over = rows_of(from.px, rect(from, c, q.x, q.y, q));
    px = match m.mode {
      0 => px,
      1 => mixed(px, to, REPLACE, false, over, over, over),
      2 => added(px, to, over),
      3 => mixed(px, to, layer.Way { kind: 4, clamp: m.clamp, alpha: false, premultiplied: false }, false, over, over, over),
      _ => {
        let way = layer.Way { kind: if m.mode < 6 { 2 } else { 3 }, clamp: m.clamp, alpha: c == 3 + m.alpha, premultiplied: p.extras[m.alpha].premultiplied };
        mixed(px, to, way, m.mode % 2 == 1, over, alpha_rows(from, from.px, m, q.x, q.y, q), alphas[k])
      },
    };
  }
  canvas.Canvas { ...v, px: px }
}

pub function draw(own v: canvas.Canvas, p: header.Picture, list: [Patch], slots: [layer.Layer]): canvas.Canvas {
  for q in list {
    for s in q.spots {
      v = draw_spot(v, p, q, s, slots[q.source].v);
    }
  }
  v
}
```
