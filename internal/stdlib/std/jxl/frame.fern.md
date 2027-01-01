# The frames of JPEG XL

This module decodes one frame of a JPEG XL file to planes of samples. `std/jxl/decode` puts the frames together and changes the colors.

## Model

The result is a canvas and the filters that the caller must still do on it. `Before` has what the frame uses from earlier frames.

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
import "std/jxl/enlarge";
import "std/jxl/entropy";
import "std/jxl/header";
import "std/jxl/layer";
import "std/jxl/modular";
import "std/jxl/noise";
import "std/jxl/patches";
import "std/jxl/splines";

<<earlier frames>>

<<sections>>

<<modular channels>>

<<groups>>

<<samples>>

<<decoding>>
```

### `earlier frames`

```fern
<<earlier frames>>=
// `lows` are the low images for the levels 1 to 4 and `slots` the four frames
// that are kept. `number` counts the frames.
pub struct Before { lows: canvas.Canvas[], slots: layer.Layer[], number: i32 }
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

// The planes of the colors of a frame of integers.
function colors_of(m: modular.Image, p: header.Picture, f: header.Frame, quant: [f32]): f32[][] {
  if p.xyb {
    return [scaled(m.list[1].px, quant[0]), scaled(m.list[0].px, quant[1]), scaled_sum(m.list[2].px, m.list[0].px, quant[2])];
  }
  let out: f32[][] = [];
  for c in 0..modular_colors(p, f) {
    out = out.append(floats(m.list[c].px, p.samples));
  }
  out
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
  let groups = z.columns as i64 * (z.rows as i64);
  if groups == 1i64 && f.passes == 1 {
    return 1i64;
  }
  2i64 + z.low_columns as i64 * (z.low_rows as i64) + groups * (f.passes as i64)
}

// What the frame draws over its samples.
struct Over { patches: patches.Patch[], splines: splines.Spline[], noise: f32[] }

const NOTHING: Over = Over { patches: [], splines: [], noise: [] };

function read_over(own s: entropy.In, data: [u8], p: header.Picture, f: header.Frame, z: header.Sizes, before: Before): (Over, entropy.In) {
  let cur = s;
  let list: patches.Patch[] = [];
  let lines: splines.Spline[] = [];
  let table: f32[] = [];
  if (f.flags & header.PATCHES) != 0 {
    let (v, r) = patches.read(cur, data, p.extras.len(), z, before.slots);
    list = v;
    cur = r;
  }
  if (f.flags & header.SPLINES) != 0 && !cur.bad {
    let (v, r) = splines.read(cur, data, z);
    lines = v;
    cur = r;
  }
  if (f.flags & header.NOISE) != 0 && !cur.bad {
    let (v, r) = noise.read(cur, data);
    table = v;
    cur = r;
  }
  (Over { patches: list, splines: lines, noise: table }, cur)
}

// The part of a frame that all its sections use.
struct Start { image: modular.Image, first: i32, quant: f32[], shared: modular.Shared, numbers: blocks.Global, over: Over }

// The numbers of a frame of integers.
const NO_NUMBERS: blocks.Global = blocks.Global { scale: 1, low: 1, contexts: blocks.Contexts { lows: [], strengths: [], map: [], count: 0, places: 0 }, tints: blocks.Tints { unit: 0.0f32, x: 0.0f32, b: 1.0f32, low_x: 0.0f32, low_b: 0.0f32 } };

function read_start(own s: entropy.In, data: [u8], p: header.Picture, f: header.Frame, z: header.Sizes, before: Before): (Start, entropy.In) {
  let (over, o) = read_over(s, data, p, f, z, before);
  let (quant, q) = low_quant(o, data);
  let (numbers, n) = if f.modular { (NO_NUMBERS, q) } else { blocks.read_global(q, data, p.xyb) };
  let none = Start { image: modular.image([], 8), first: 0, quant: quant, shared: modular.nothing_shared(), numbers: numbers, over: over };
  if n.bad {
    return (none, n);
  }
  let t = entropy.bits(n, data, 1);
  let has_tree = t.v == 1;
  let list = channels_of(p, f, z);
  let limit = (1024i64 + z.w as i64 * (z.h as i64) * (list.len() as i64) / 16i64).min(4194304i64) as i32;
  let (shared, r) = if has_tree { modular.read_shared(t, data, limit) } else { (modular.nothing_shared(), t) };
  if entropy.failed(r) {
    return (none, entropy.spoiled(r));
  }
  let (m, cur) = modular.decode(modular.image(list, p.samples.bits), r, data, 0, z.side, shared);
  let first = modular.small(m, z.side);
  (Start { ...none, image: m, first: first, shared: shared }, cur)
}

// The planes of a picture that is one frame of integers.
pub function decode_plain(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections): Option[modular.Image] {
  let Some((m, _)) = decode_modular(data, p, f, all, Before { lows: [], slots: [], number: 0 }) else {
    return None;
  };
  Some(m)
}

function decode_modular(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, before: Before): Option[(modular.Image, Start)] {
  let z = f.sizes();
  let (start, cur) = read_start(entropy.open(all.start[0], all.start[0] + all.size[0]), data, p, f, z, before);
  if entropy.failed(cur) {
    return None;
  }
  let shared = start.shared;
  let first = start.first;
  let m = start.image;
  start = Start { ...start, image: modular.image([], 8) };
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
  Some((modular.undone(m), start))
}

function low_square(z: header.Sizes, g: i32): Square {
  Square { x: g % z.low_columns * 8 * z.side, y: g / z.low_columns * 8 * z.side, side: 8 * z.side, low: 3, high: 1000 }
}

function square(f: header.Frame, z: header.Sizes, g: i32, pass: i32): Square {
  let (low, high) = bracket(f, pass);
  Square { x: g % z.columns * z.side, y: g / z.columns * z.side, side: z.side, low: low, high: high }
}

// The low frequencies from an earlier frame, when the frame has none.
function low_planes(own q: blocks.Squares, z: header.Sizes, below: canvas.Canvas): Option[blocks.Squares] {
  if below.w != z.across || below.h != z.down {
    return None;
  }
  let planes: blocks.Plane[] = [];
  for c in 0..3 {
    planes = planes.append(blocks.Plane { w: below.w, h: below.h, px: cut(below, c) });
  }
  Some(blocks.Squares { ...q, lows: planes })
}

// The planes of integers, what the blocks have for each 8 by 8 samples, and
// the place in the data.
struct Parts { m: modular.Image, q: blocks.Squares, cur: entropy.In }

// Reads the sections with the low frequencies.
function read_low_sections(own l: Parts, data: [u8], f: header.Frame, z: header.Sizes, all: header.Sections, start: Start): Option[Parts] {
  let lows = z.low_columns * z.low_rows;
  let m = l.m;
  let q = l.q;
  let cur = l.cur;
  for g in 0..lows {
    cur = part(cur, all, 1 + g);
    if (f.flags & header.LOW_FRAME) == 0 {
      let (a, r) = blocks.read_lows(q, cur, data, f, z, start.numbers, start.quant, g, start.shared);
      q = a;
      cur = r;
      if cur.bad {
        return None;
      }
    }
    let (next, e) = read_group(m, cur, data, start.first, low_square(z, g), 1 + lows + g, start.shared);
    m = next;
    if e.bad {
      return None;
    }
    let (b, k) = blocks.read_kinds(q, e, data, f, z, start.numbers, g, start.shared);
    q = b;
    cur = k;
    if entropy.failed(cur) {
      return None;
    }
  }
  Some(Parts { m: m, q: q, cur: cur })
}

// Reads the sections with the high frequencies, and makes the samples.
function read_high_sections(own w: blocks.Work, own m: modular.Image, own cur: entropy.In, data: [u8], p: header.Picture, f: header.Frame, z: header.Sizes, all: header.Sections, start: Start, q: blocks.Squares, high: blocks.High): Option[(blocks.Work, modular.Image)] {
  let lows = z.low_columns * z.low_rows;
  let groups = z.columns * z.rows;
  for g in 0..groups {
    for pass in 0..f.passes {
      let k = pass * groups + g;
      let (drawn, e) = blocks.read_group(w, part(cur, all, 2 + lows + k), data, p, f, z, start.numbers, q, high, g, pass);
      w = drawn;
      if e.bad {
        return None;
      }
      let (next, t) = read_group(m, e, data, start.first, square(f, z, g, pass), 18 + 3 * lows + k, start.shared);
      m = next;
      cur = t;
      if entropy.failed(cur) {
        return None;
      }
    }
  }
  Some((w, m))
}

// The planes of a frame of blocks.
function decode_blocks(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, before: Before): Option[(canvas.Canvas, canvas.Filters)] {
  let z = f.sizes();
  let (start, cur) = read_start(entropy.open(all.start[0], all.start[0] + all.size[0]), data, p, f, z, before);
  if entropy.failed(cur) {
    return None;
  }
  let separate = (f.flags & header.LOW_FRAME) != 0;
  let Some(squares) = if separate { low_planes(blocks.squares(f, z), z, before.lows[f.level]) } else { Some(blocks.squares(f, z)) } else {
    return None;
  };
  let Some(low) = read_low_sections(Parts { m: start.image, q: squares, cur: cur }, data, f, z, all, start) else {
    return None;
  };
  let q = if separate || (f.flags & header.NO_SMOOTHING) != 0 { low.q } else { blocks.smoothed(low.q, start.numbers, start.quant) };
  let (high, r) = blocks.read_high(part(low.cur, all, 1 + z.low_columns * z.low_rows), data, f, z, start.numbers, q, start.shared);
  if entropy.failed(r) {
    return None;
  }
  let w = blocks.work(f, z, q, 3 + p.extras.len());
  let Some((drawn, m)) = read_high_sections(w, low.m, r, data, p, f, z, all, start, q, high) else {
    return None;
  };
  finished(canvas.full(drawn.canvas, f), canvas.filters(f.filter, q.edges, q.across), modular.undone(m), p, f, start, before)
}

// The means of the 8 by 8 blocks of a frame, in its own colors. It reads only
// the sections that have them. `None` is also for a frame with patches or
// splines, because the means do not have those.
pub function decode_small(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, before: Before): Option[canvas.Canvas] {
  let z = f.sizes();
  let (start, cur) = read_start(entropy.open(all.start[0], all.start[0] + all.size[0]), data, p, f, z, before);
  if entropy.failed(cur) || start.over.patches.len() + start.over.splines.len() > 0 {
    return None;
  }
  if (f.flags & header.LOW_FRAME) != 0 {
    let below = before.lows[f.level];
    return if below.w == z.across && below.h == z.down { Some(means_only(below, z)) } else { None };
  }
  let q = blocks.squares(f, z);
  for g in 0..z.low_columns * z.low_rows {
    let (next, e) = blocks.read_lows(q, part(cur, all, 1 + g), data, f, z, start.numbers, start.quant, g, start.shared);
    q = next;
    cur = e;
    if cur.bad {
      return None;
    }
  }
  if (f.flags & header.NO_SMOOTHING) == 0 {
    q = blocks.smoothed(q, start.numbers, start.quant);
  }
  let v = canvas.canvas(z.across, z.down, header.over(z.across, 8), header.over(z.down, 8), 3);
  for c in 0..3 {
    v = pasted_plane(v, c, q.lows[c].w, q.lows[c].px);
  }
  Some(means_only(canvas.full(v, f), z))
}

// A frame with less detail in the colors has more blocks than its size needs.
function means_only(own v: canvas.Canvas, z: header.Sizes): canvas.Canvas {
  canvas.Canvas { ...v, w: header.over(z.w, 8), h: header.over(z.h, 8) }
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

// Writes a plane of `w` samples a row to plane `c` of the canvas.
function pasted_plane(own v: canvas.Canvas, c: i32, w: i32, from: [f32]): canvas.Canvas {
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  for y in 0..from.len() / w {
    let to = canvas.at(v, c, y);
    for x in 0..w {
      px = px.with(to + x, from[y * w + x]);
    }
  }
  canvas.Canvas { ...v, px: px }
}

function decode_integers(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, before: Before): Option[(canvas.Canvas, canvas.Filters)] {
  let Some((m, start)) = decode_modular(data, p, f, all, before) else {
    return None;
  };
  let z = f.sizes();
  let v = canvas.canvas(z.w, z.h, z.across, z.down, 3 + p.extras.len());
  let planes = colors_of(m, p, f, start.quant);
  for c in 0..3 {
    v = pasted_plane(v, c, header.over(z.w, 1 << f.hs[c]), planes[c.min(planes.len() - 1)]);
  }
  let edges: f32[] = [];
  for _ in 0..z.across * z.down {
    edges = edges.append(-1.1715729f32 / f.filter.sigma);
  }
  finished(canvas.full(v, f), canvas.filters(f.filter, edges, z.across), m, p, f, start, before)
}

function place_of(v: canvas.Canvas, c: i32): enlarge.Plane {
  enlarge.Plane { at: canvas.at(v, c, 0), stride: v.stride, w: v.w, h: v.h }
}

// Writes an extra channel to the canvas. The canvas has `up` times its size.
function with_extra(own v: canvas.Canvas, i: i32, m: modular.Image, p: header.Picture, f: header.Frame, up: i32): canvas.Canvas {
  let from = m.list[modular_colors(p, f) + i];
  let samples = floats(from.px, p.extras[i].samples);
  if up == 1 {
    return pasted_plane(v, 3 + i, from.w, samples);
  }
  let to = place_of(v, 3 + i);
  let px = v.px;
  v = canvas.Canvas { ...v, px: [] };
  canvas.Canvas { ...v, px: enlarge.plane(px, to, samples, enlarge.Plane { at: 0, stride: from.w, w: from.w, h: from.h }, p, up) }
}

// The canvas in the full size of the frame.
function enlarged(v: canvas.Canvas, m: modular.Image, p: header.Picture, f: header.Frame): canvas.Canvas {
  let z = f.sizes();
  let out = canvas.canvas(z.full_w, z.full_h, header.over(z.full_w, 8), header.over(z.full_h, 8), v.count);
  let px = out.px;
  out = canvas.Canvas { ...out, px: [] };
  for c in 0..v.count {
    if c < 3 || f.extra_up[c - 3] == f.up {
      px = enlarge.plane(px, place_of(out, c), v.px, place_of(v, c), p, f.up);
    }
  }
  out = canvas.Canvas { ...out, px: px };
  for i in 0..f.extra_up.len() {
    if f.extra_up[i] != f.up {
      out = with_extra(out, i, m, p, f, f.extra_up[i]);
    }
  }
  out
}

// Draws the patches, the splines and the noise, and gives the full size.
function finished(own v: canvas.Canvas, todo: canvas.Filters, m: modular.Image, p: header.Picture, f: header.Frame, start: Start, before: Before): Option[(canvas.Canvas, canvas.Filters)] {
  for i in 0..f.extra_up.len() {
    if f.up == 1 || f.extra_up[i] == f.up {
      v = with_extra(v, i, m, p, f, f.extra_up[i] / f.up);
    }
  }
  let over = start.over;
  let tints = start.numbers.tints;
  if over.patches.len() + over.splines.len() + over.noise.len() == 0 && f.up == 1 {
    return Some((v, todo));
  }
  v = patches.draw(canvas.filtered(v, todo), p, over.patches, before.slots);
  if over.splines.len() > 0 {
    let Some(drawn) = splines.draw(v, over.splines, tints.x, tints.b) else {
      return None;
    };
    v = drawn;
  }
  if f.up > 1 {
    v = enlarged(v, m, p, f);
  }
  if over.noise.len() > 0 {
    v = noise.add(v, over.noise, f.sizes().side, before.number, tints.x, tints.b);
  }
  Some((v, canvas.no_filters()))
}

pub function decode(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, before: Before): Option[(canvas.Canvas, canvas.Filters)] {
  if f.modular { decode_integers(data, p, f, all, before) } else { decode_blocks(data, p, f, all, before) }
}
```
