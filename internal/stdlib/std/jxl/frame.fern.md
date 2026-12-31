# The frames of JPEG XL

This module decodes one frame of a JPEG XL file to planes of samples. `std/jxl/decode` puts the frames together and changes the colors.

## Model

A `Layer` has three planes of colors and one plane for each extra channel. The samples are 32-bit floats, and 1.0 is the largest value of an integer sample. The planes of colors are X, Y and B, or Cb, Y and Cr, or red, green and blue.

A frame has a global section, one section for each low group, and one section for each group and pass. A frame with one group and one pass has all of them in one section.

## Contracts

`decode` gives `None` when the data of the frame is damaged. The caller must limit the size of the picture before the call.

## Module assembly

```fern
<<*>>=
// The frames of JPEG XL.
import "core/cmp";
import "std/i32";
import "std/jxl/blocks";
import "std/jxl/canvas";
import "std/jxl/entropy";
import "std/jxl/header";
import "std/jxl/modular";

<<layers>>

<<sections>>

<<modular channels>>

<<groups>>

<<samples>>

<<decoding>>
```

### `layers`

```fern
<<layers>>=
pub struct Layer { w: i32, h: i32, x: f32[], y: f32[], b: f32[], extras: f32[][] }

pub function no_layer(): Layer {
  Layer { w: 0, h: 0, x: [], y: [], b: [], extras: [] }
}
```

### `sections`

```fern
<<sections>>=
// The start of section `k`. In a frame of one section each part starts where
// the part before it ends.
function part(own cur: entropy.In, all: header.Sections, k: i32): entropy.In {
  if all.start.len() == 1 {
    return cur;
  }
  entropy.open(all.start[k], all.start[k] + all.size[k])
}
```

### `modular channels`

```fern
<<modular channels>>=
function modular_colors(p: header.Picture, f: header.Frame): i32 {
  if !f.modular { 0 } else if p.colors.space == 1 && !p.xyb && !f.ycc { 1 } else { 3 }
}

// The binary logarithm of a small power of two.
function log(v: i32): i32 {
  entropy.ceil_log2(v)
}

function channels_of(p: header.Picture, f: header.Frame, z: header.Sizes): modular.Channel[] {
  let list: modular.Channel[] = [];
  for c in 0..modular_colors(p, f) {
    list = list.append(modular.plane(header.over(z.w, 1 << f.hs[c]), header.over(z.h, 1 << f.vs[c]), f.hs[c], f.vs[c]));
  }
  for up in f.extra_up {
    let shift = log(up) - log(f.up);
    list = list.append(modular.plane(header.over(z.full_w, up), header.over(z.full_h, up), shift, shift));
  }
  list
}
```

### `groups`

A group has the part of each large channel that is in its square. The shift of a channel tells which section has it: the low group for a shift of 3 or more, and one of the passes for the others.

```fern
<<groups>>=
// The square of a group, and the shifts of the channels in the section.
struct Square { x: i32, y: i32, side: i32, low: i32, high: i32 }

function inside(c: modular.Channel, q: Square): bool {
  let shift = c.hs.min(c.vs);
  shift >= q.low && shift <= q.high && q.x >> c.hs < c.w && q.y >> c.vs < c.h
}

function pasted(own px: i32[], w: i32, from: modular.Channel, x: i32, y: i32): i32[] {
  for row in 0..from.h {
    let at = (y + row) * w + x;
    let src = row * from.w;
    for i in 0..from.w {
      px = px.with(at + i, from.px[src + i]);
    }
  }
  px
}

function put(own list: modular.Channel[], k: i32, from: modular.Channel, q: Square): modular.Channel[] {
  let c = list[k];
  list = list.with(k, modular.plane(0, 0, 0, 0));
  let w = c.w;
  let x = q.x >> c.hs;
  let y = q.y >> c.vs;
  let room = modular.roomy(c);
  list.with(k, modular.Channel { ...room, px: pasted(room.px, w, from, x, y) })
}

// Reads the channels from `first` that are in the square.
function read_group(own m: modular.Image, own s: entropy.In, data: [u8], first: i32, q: Square, stream: i32, shared: modular.Shared): (modular.Image, entropy.In) {
  let list: modular.Channel[] = [];
  for k in first..m.list.len() {
    let c = m.list[k];
    if inside(c, q) {
      let x = q.x >> c.hs;
      let y = q.y >> c.vs;
      list = list.append(modular.plane((q.side >> c.hs).min(c.w - x), (q.side >> c.vs).min(c.h - y), c.hs, c.vs));
    }
  }
  if list.len() == 0 {
    return (m, s);
  }
  let (part, r) = modular.decode(modular.image(list, m.bits), s, data, stream, 1 << 30, shared);
  if r.bad {
    return (m, r);
  }
  let done = modular.undone(part);
  let all = m.list;
  let kept = modular.Image { ...m, list: [] };
  let i = 0;
  for k in first..all.len() {
    if inside(all[k], q) {
      all = put(all, k, done.list[i], q);
      i += 1;
    }
  }
  (modular.Image { ...kept, list: all }, r)
}

// The smallest and the largest shift of the channels in a pass.
function bracket(f: header.Frame, pass: i32): (i32, i32) {
  let high = 2;
  let low = 3;
  let i = 0;
  loop {
    for j in 0..f.ends.len() {
      if i == f.ends[j] {
        low = log(f.shrink[j]);
      }
    }
    if i == f.passes - 1 {
      low = 0;
    }
    if i == pass {
      return (low, high);
    }
    high = low - 1;
    i += 1;
  }
}
```

### `samples`

```fern
<<samples>>=
function scaled(px: [i32], by: f32): f32[] {
  let n = px.len();
  let out = __alloc_f32(n);
  for i in 0..n {
    out = out.with(i, px[i] as f32 * by);
  }
  out
}

function scaled_sum(a: [i32], b: [i32], by: f32): f32[] {
  let n = a.len();
  let out = __alloc_f32(n);
  for i in 0..n {
    out = out.with(i, (a[i] + b[i]) as f32 * by);
  }
  out
}

// A number with `d.exponent` bits of exponent, from its bits.
function float_of(v: i32, d: header.Samples): f32 {
  let places = d.bits - d.exponent - 1;
  let e = v >> places & (1 << d.exponent) - 1;
  let m = v & (1 << places) - 1;
  let bias = (1 << d.exponent - 1) - 1;
  let size = if e == 0 { m as f32 * power(1 - bias - places) } else { (m + (1 << places)) as f32 * power(e - bias - places) };
  if (v >> d.bits - 1 & 1) == 1 { 0.0f32 - size } else { size }
}

function power(e: i32): f32 {
  let v = 1.0f32;
  let by = if e < 0 { 0.5f32 } else { 2.0f32 };
  for _ in 0..e.abs() {
    v *= by;
  }
  v
}

pub function largest(d: header.Samples): f32 {
  ((1i64 << d.bits as i64) - 1i64) as f32
}

function floats(px: [i32], d: header.Samples): f32[] {
  if d.exponent == 0 {
    return scaled(px, 1.0f32 / largest(d));
  }
  let out = __alloc_f32(px.len());
  for i in 0..px.len() {
    out = out.with(i, float_of(px[i], d));
  }
  out
}

function layer_of(m: modular.Image, p: header.Picture, f: header.Frame, z: header.Sizes, quant: [f32]): Layer {
  let n = modular_colors(p, f);
  let extras: f32[][] = [];
  for i in 0..p.extras.len() {
    extras = extras.append(floats(m.list[n + i].px, p.extras[i].samples));
  }
  let out = Layer { ...no_layer(), w: z.w, h: z.h, extras: extras };
  if n == 0 {
    return out;
  }
  if p.xyb {
    return Layer { ...out, x: scaled(m.list[1].px, quant[0]), y: scaled(m.list[0].px, quant[1]), b: scaled_sum(m.list[2].px, m.list[0].px, quant[2]) };
  }
  let x = floats(m.list[0].px, p.samples);
  if n == 1 {
    return Layer { ...out, x: x, y: x, b: x };
  }
  Layer { ...out, x: x, y: floats(m.list[1].px, p.samples), b: floats(m.list[2].px, p.samples) }
}
```

### `decoding`

```fern
<<decoding>>=
// The numbers that multiply the low frequencies of X, Y and B.
function low_quant(own s: entropy.In, data: [u8]): (f32[], entropy.In) {
  let r = entropy.bits(s, data, 1);
  if r.v == 1 {
    return ([1.0f32 / 4096.0f32, 1.0f32 / 512.0f32, 1.0f32 / 256.0f32], r);
  }
  let (v, e) = header.halves(r, data, 3);
  let q: f32[] = [v[0] / 128.0f32, v[1] / 128.0f32, v[2] / 128.0f32];
  let good = q[0] >= 0.00000001f32 && q[1] >= 0.00000001f32 && q[2] >= 0.00000001f32;
  (q, if good { e } else { entropy.spoiled(e) })
}

pub function count_of(f: header.Frame, z: header.Sizes): i64 {
  let groups = z.columns as i64 * z.rows as i64;
  if groups == 1i64 && f.passes == 1 {
    return 1i64;
  }
  2i64 + z.low_columns as i64 * z.low_rows as i64 + groups * f.passes as i64
}

// The part of a frame that all its sections use.
struct Start { image: modular.Image, first: i32, quant: f32[], shared: modular.Shared, numbers: blocks.Global }

const NO_NUMBERS: blocks.Global = blocks.Global { scale: 1, low: 1, contexts: blocks.Contexts { lows: [], strengths: [], map: [], count: 0, places: 0 }, tints: blocks.Tints { unit: 0.0f32, x: 0.0f32, b: 0.0f32, low_x: 0.0f32, low_b: 0.0f32 } };

function read_start(own s: entropy.In, data: [u8], p: header.Picture, f: header.Frame, z: header.Sizes): (Start, entropy.In) {
  let (quant, q) = low_quant(s, data);
  let (numbers, n) = if f.modular { (NO_NUMBERS, q) } else { blocks.read_global(q, data, p.xyb) };
  let none = Start { image: modular.image([], 8), first: 0, quant: quant, shared: modular.nothing_shared(), numbers: numbers };
  let t = entropy.bits(n, data, 1);
  let has_tree = t.v == 1;
  let list = channels_of(p, f, z);
  let limit = (1024i64 + z.w as i64 * z.h as i64 * list.len() as i64 / 16i64).min(4194304i64) as i32;
  let (shared, r) = if has_tree { modular.read_shared(t, data, limit) } else { (modular.nothing_shared(), t) };
  if entropy.failed(r) {
    return (none, entropy.spoiled(r));
  }
  let (m, cur) = modular.decode(modular.image(list, p.samples.bits), r, data, 0, z.side, shared);
  let first = modular.small(m, z.side);
  (Start { ...none, image: m, first: first, shared: shared }, cur)
}

// The planes of a frame of integers.
pub function decode_modular(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections): Option[(modular.Image, f32[])] {
  let z = f.sizes();
  let (start, cur) = read_start(entropy.open(all.start[0], all.start[0] + all.size[0]), data, p, f, z);
  if entropy.failed(cur) {
    return None;
  }
  let shared = start.shared;
  let first = start.first;
  let m = start.image;
  let quant = start.quant;
  let lows = z.low_columns * z.low_rows;
  for g in 0..lows {
    let (next, e) = read_group(m, part(cur, all, 1 + g), data, first, low_square(z, g), 1 + lows + g, shared);
    m = next;
    cur = e;
    if entropy.failed(cur) {
      return None;
    }
  }
  let groups = z.columns * z.rows;
  for pass in 0..f.passes {
    for g in 0..groups {
      let k = pass * groups + g;
      let (next, e) = read_group(m, part(cur, all, 2 + lows + k), data, first, square(f, z, g, pass), 18 + 3 * lows + k, shared);
      m = next;
      cur = e;
      if entropy.failed(cur) {
        return None;
      }
    }
  }
  Some((modular.undone(m), quant))
}

function low_square(z: header.Sizes, g: i32): Square {
  Square { x: g % z.low_columns * 8 * z.side, y: g / z.low_columns * 8 * z.side, side: 8 * z.side, low: 3, high: 1000 }
}

function square(f: header.Frame, z: header.Sizes, g: i32, pass: i32): Square {
  let (low, high) = bracket(f, pass);
  Square { x: g % z.columns * z.side, y: g / z.columns * z.side, side: z.side, low: low, high: high }
}

// The planes of a frame of blocks. `below` is the low image of a frame that
// has it in an earlier frame.
function decode_blocks(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, below: Layer): Option[Layer] {
  let z = f.sizes();
  let (start, cur) = read_start(entropy.open(all.start[0], all.start[0] + all.size[0]), data, p, f, z);
  if entropy.failed(cur) {
    return None;
  }
  let shared = start.shared;
  let first = start.first;
  let numbers = start.numbers;
  let m = start.image;
  let lows = z.low_columns * z.low_rows;
  let q = blocks.squares(f, z);
  let separate = f.flags & header.LOW_FRAME != 0;
  if separate {
    if below.w != z.across || below.h != z.down {
      return None;
    }
    q = blocks.Squares { ...q, lows: [blocks.Plane { w: below.w, h: below.h, px: below.x }, blocks.Plane { w: below.w, h: below.h, px: below.y }, blocks.Plane { w: below.w, h: below.h, px: below.b }] };
  }
  for g in 0..lows {
    cur = part(cur, all, 1 + g);
    if !separate {
      let (a, r) = blocks.read_lows(q, cur, data, f, z, numbers, start.quant, g, shared);
      q = a;
      cur = r;
      if cur.bad {
        return None;
      }
    }
    let (next, e) = read_group(m, cur, data, first, low_square(z, g), 1 + lows + g, shared);
    m = next;
    if e.bad {
      return None;
    }
    let (b, k) = blocks.read_kinds(q, e, data, f, z, numbers, g, shared);
    q = b;
    cur = k;
    if entropy.failed(cur) {
      return None;
    }
  }
  if !separate && f.flags & header.NO_SMOOTHING == 0 {
    q = blocks.smoothed(q, numbers, start.quant);
  }
  let (high, r) = blocks.read_high(part(cur, all, 1 + lows), data, f, z, numbers, q, shared);
  cur = r;
  if entropy.failed(cur) {
    return None;
  }
  let w = blocks.work(f, z, q);
  let groups = z.columns * z.rows;
  for g in 0..groups {
    for pass in 0..f.passes {
      let k = pass * groups + g;
      let (drawn, e) = blocks.read_group(w, part(cur, all, 2 + lows + k), data, p, f, z, numbers, q, high, g, pass);
      w = drawn;
      if e.bad {
        return None;
      }
      let (next, t) = read_group(m, e, data, first, square(f, z, g, pass), 18 + 3 * lows + k, shared);
      m = next;
      cur = t;
      if entropy.failed(cur) {
        return None;
      }
    }
  }
  let extra = layer_of(modular.undone(m), p, f, z, start.quant);
  let v = canvas.filtered(canvas.full(w.canvas, f), f.filter, q.edges, q.across);
  Some(with_colors(extra, v))
}

// The part of the canvas that is in the frame.
function cut(v: canvas.Canvas, c: i32): f32[] {
  let out = __alloc_f32(v.w * v.h);
  for y in 0..v.h {
    let from = canvas.at(v, c, y);
    for x in 0..v.w {
      out = out.with(y * v.w + x, v.px[from + x]);
    }
  }
  out
}

function with_colors(own l: Layer, v: canvas.Canvas): Layer {
  Layer { ...l, x: cut(v, 0), y: cut(v, 1), b: cut(v, 2) }
}

function pasted_plane(own px: f32[], v: canvas.Canvas, c: i32, f: header.Frame, from: [f32]): f32[] {
  let w = header.over(v.w, 1 << f.hs[c]);
  for y in 0..header.over(v.h, 1 << f.vs[c]) {
    let to = canvas.at(v, c, y);
    for x in 0..w {
      px = px.with(to + x, from[y * w + x]);
    }
  }
  px
}

// Gives a frame of integers planes of its full size, and does its filters.
function smoothed(own l: Layer, f: header.Frame): Layer {
  if !f.filter.smooth && f.filter.edges == 0 && !blocks.subsampled(f) {
    return l;
  }
  let across = f.sizes().across;
  let down = f.sizes().down;
  let v = canvas.canvas(l.w, l.h, across, down);
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  px = pasted_plane(pasted_plane(pasted_plane(px, v, 0, f, l.x), v, 1, f, l.y), v, 2, f, l.b);
  let edges = __alloc_f32(across * down);
  for i in 0..across * down {
    edges = edges.with(i, -1.1715729f32 / f.filter.sigma);
  }
  with_colors(l, canvas.filtered(canvas.full(canvas.Canvas { ...v, px: px }, f), f.filter, edges, across))
}

pub function decode(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, below: Layer): Option[Layer] {
  if !f.modular {
    return decode_blocks(data, p, f, all, below);
  }
  let Some((m, quant)) = decode_modular(data, p, f, all) else { return None; };
  Some(smoothed(layer_of(m, p, f, f.sizes(), quant), f))
}
```
