# The modular images of JPEG XL

This module decodes the modular part of a JPEG XL file: channels of integers with a tree of decisions, predictors and transforms. `std/jxl/decode` uses it for lossless pictures, for alpha, and for the low-frequency data of lossy pictures.

## Model

An image is a list of channels. Each channel has its own size and holds 32-bit integers. The first `metas` channels are palettes.

A tree selects a context, a predictor, an offset and a multiplier for each sample. Its decisions compare properties of the samples before the current one. The sample is the prediction, plus the offset, plus the multiplier times a number from the file.

Transforms change the list of channels. `decode` applies them to the sizes first, reads the samples, and leaves the transforms in the image. `undone` then gives the original channels back.

## Contracts

`plane` gives an empty channel for the caller to put in an image. `decode` reads only the first channels that are not larger than `most` in each dimension, and gives the others with zeros. Data that no encoder can write sets `bad` in `In`.

The arithmetic wraps at 32 bits, except in the weighted predictor, which uses 64 bits.

## Module assembly

```fern
<<*>>=
// The modular images of JPEG XL.
import "core/cmp";
import "std/i32";
import "std/i64";
import "std/jxl/entropy";

<<channels>>

<<trees>>

<<the weighted predictor>>

<<predictors>>

<<samples>>

<<transforms>>

<<RCT>>

<<palettes>>

<<squeeze>>

<<decoding>>
```

### `channels`

`hs` and `vs` are the binary logarithms of how much smaller a channel is than the image. A palette has -1 as `hs`.

```fern
<<channels>>=
pub struct Channel { w: i32, h: i32, hs: i32, vs: i32, px: i32[] }

pub struct Image { list: Channel[], metas: i32, bits: i32, undo: Transform[], wp: Weights }

pub function plane(w: i32, h: i32, hs: i32, vs: i32): Channel {
  Channel { w: w, h: h, hs: hs, vs: vs, px: [] }
}

pub function image(list: Channel[], bits: i32): Image {
  Image { list: list, metas: 0, bits: bits, undo: [], wp: default_weights() }
}

// The channel with room for its samples.
pub function roomy(own c: Channel): Channel {
  if c.px.len() == c.w * c.h {
    return c;
  }
  Channel { ...c, px: __alloc_i32(c.w * c.h) }
}

function inserted(list: [Channel], at: i32, c: Channel): Channel[] {
  let out: Channel[] = [];
  for i in 0..list.len() {
    if i == at {
      out = out.append(c);
    }
    out = out.append(list[i]);
  }
  if at >= list.len() {
    out = out.append(c);
  }
  out
}

function without(list: [Channel], from: i32, to: i32): Channel[] {
  let out: Channel[] = [];
  for i in 0..list.len() {
    if i < from || i >= to {
      out = out.append(list[i]);
    }
  }
  out
}
```

### `trees`

Each node has four numbers. A decision has a property, the value to compare it with, the node for a larger property and the node for the others. A leaf has -1 less its predictor, then its context, its offset and its multiplier.

`flat_tree` makes the tree of one channel. The first two properties are the number of the channel and the number of the group, so their decisions have one result in the channel. The leaves of the result have clusters, not contexts.

```fern
<<trees>>=
pub struct Tree { nodes: i32[], leaves: i32 }

pub function no_tree(): Tree {
  Tree { nodes: [], leaves: 0 }
}

function leaf(own s: entropy.In, data: [u8], c: entropy.Codes, context: i32): (i32[], entropy.In) {
  let p = entropy.read_in(s, data, c, 2);
  let kind = p.v;
  let o = entropy.read_in(p, data, c, 3);
  let offset = entropy.signed(o.v);
  let l = entropy.read_in(o, data, c, 4);
  let log = l.v;
  let m = entropy.read_in(l, data, c, 5);
  let more = m.v;
  if kind < 0 || kind > 13 || log < 0 || log > 30 || more < 0 || more + 1 >= 1 << 31 - log && log > 0 {
    return ([-1, 0, 0, 1], entropy.spoiled(m));
  }
  ([-1 - kind, context, offset, more + 1 << log], m)
}

// A tree with not more than about `limit` nodes.
pub function read_tree(own s: entropy.In, data: [u8], limit: i32): (Tree, entropy.In) {
  let (c, r) = entropy.codes(s, data, 6, true);
  if entropy.failed(r) {
    return (no_tree(), entropy.spoiled(r));
  }
  let cur = entropy.start(r, data, c, 0);
  let nodes: i32[] = [];
  let leaves = 0;
  let left = 1;
  while left > 0 {
    let at = nodes.len() / 4;
    cur = entropy.read_in(cur, data, c, 1);
    let property = cur.v - 1;
    if at > limit || property > 255 || property < -1 || entropy.failed(cur) {
      return (no_tree(), entropy.spoiled(cur));
    }
    left -= 1;
    if property < 0 {
      let (node, e) = leaf(cur, data, c, leaves);
      cur = e;
      nodes = nodes.append(node[0]).append(node[1]).append(node[2]).append(node[3]);
      leaves += 1;
      continue;
    }
    cur = entropy.read_in(cur, data, c, 0);
    let value = entropy.signed(cur.v);
    nodes = nodes.append(property).append(value).append(at + left + 1).append(at + left + 2);
    left += 2;
  }
  (Tree { nodes: nodes, leaves: leaves }, entropy.finished(cur))
}

function settled(t: Tree, from: i32, channel: i32, group: i32): i32 {
  let at = from;
  while t.nodes[4 * at] == 0 || t.nodes[4 * at] == 1 {
    let v = if t.nodes[4 * at] == 0 { channel } else { group };
    at = if v > t.nodes[4 * at + 1] { t.nodes[4 * at + 2] } else { t.nodes[4 * at + 3] };
  }
  at
}

// `most` is the largest property of a decision.
struct Flat { nodes: i32[], most: i32, weighted: bool }

function flat_tree(t: Tree, map: [i32], channel: i32, group: i32): Flat {
  let list: i32[] = [settled(t, 0, channel, group)];
  let nodes: i32[] = [];
  let most = 0;
  let weighted = false;
  let i = 0;
  while i < list.len() {
    let at = 4 * list[i];
    let p = t.nodes[at];
    if p < 0 {
      weighted = weighted || p == -7;
      nodes = nodes.append(p).append(map[t.nodes[at + 1]]).append(t.nodes[at + 2]).append(t.nodes[at + 3]);
    } else {
      weighted = weighted || p == 15;
      most = most.max(p);
      nodes = nodes.append(p).append(t.nodes[at + 1]).append(4 * list.len()).append(4 * list.len() + 4);
      list = list.append(settled(t, t.nodes[at + 2], channel, group)).append(settled(t, t.nodes[at + 3], channel, group));
    }
    i += 1;
  }
  Flat { nodes: nodes, most: most, weighted: weighted }
}
```

### `the weighted predictor`

This predictor makes four predictions and gives each a weight from the errors that it made near the current sample. The values have 3 more bits than the samples.

`errors` holds two rows. Each column of a row has five numbers: the error of each prediction, and the error of the result.

```fern
<<the weighted predictor>>=
// The two factors, the five factors and the four weights of the predictions.
pub struct Weights { p: i32[], w: i32[] }

function default_weights(): Weights {
  Weights { p: [16, 10, 7, 7, 7, 0, 0], w: [13, 12, 12, 12] }
}

function read_weights(own s: entropy.In, data: [u8]): (Weights, entropy.In) {
  let r = entropy.bits(s, data, 1);
  if r.v == 1 {
    return (default_weights(), r);
  }
  let cur = r;
  let p: i32[] = [];
  let w: i32[] = [];
  for _ in 0..7 {
    cur = entropy.bits(cur, data, 5);
    p = p.append(cur.v);
  }
  for _ in 0..4 {
    cur = entropy.bits(cur, data, 4);
    w = w.append(cur.v);
  }
  (Weights { p: p, w: w }, cur)
}

struct Weighted {
  errors: i32[],
  inverse: i64[],
  p: i64[],
  w: i64[],
  width: i32,
  a: i64,
  b: i64,
  c: i64,
  d: i64,
  sum: i64,
  worst: i32,
}

function wide(xs: [i32]): i64[] {
  let out: i64[] = [];
  for x in xs {
    out = out.append(x as i64);
  }
  out
}

function weighted(h: Weights, width: i32): Weighted {
  let inverse: i64[] = [];
  for i in 0..64 {
    inverse = inverse.append(16777216i64 / ((i + 1) as i64));
  }
  Weighted { errors: __alloc_i32(10 * (width + 2)), inverse: inverse, p: wide(h.p), w: wide(h.w), width: width, a: 0i64, b: 0i64, c: 0i64, d: 0i64, sum: 0i64, worst: 0 }
}

@inline
function log2(v: i64): i32 {
  63 - v.leading_zeros()
}

@inline
function weight(s: Weighted, k: i32, sum: i32): i64 {
  let e = sum as i64 & 4294967295i64;
  let shift = (log2(e + 1i64) - 5).max(0) as i64;
  4i64 + (s.w[k] * s.inverse[(e >> shift) as i32] >> shift)
}

@inline
function farther(a: i32, b: i32): i32 {
  if b.abs() > a.abs() { b } else { a }
}

// Sets `sum`, the prediction for the sample at column `x`, and `worst`, the
// largest error near it.
function weigh(own s: Weighted, x: i32, y: i32, top: i32, left: i32, topright: i32, topleft: i32, toptop: i32): Weighted {
  let row = 5 * (s.width + 2);
  let up = if (y & 1) == 1 { row } else { 0 };
  let here = row - up + 5 * x;
  let n = up + 5 * x;
  let ne = if x + 1 < s.width { n + 5 } else { n };
  let nw = if x > 0 { n - 5 } else { n };
  let near = __i32x4_load_elems(s.errors, n) + __i32x4_load_elems(s.errors, ne) + __i32x4_load_elems(s.errors, nw);
  let w0 = weight(s, 0, __i32x4_lane(near, 0));
  let w1 = weight(s, 1, __i32x4_lane(near, 1));
  let w2 = weight(s, 2, __i32x4_lane(near, 2));
  let w3 = weight(s, 3, __i32x4_lane(near, 3));
  let north = top as i64 << 3i64;
  let west = left as i64 << 3i64;
  let east = topright as i64 << 3i64;
  let corner = topleft as i64 << 3i64;
  let far = toptop as i64 << 3i64;
  let ew = if x > 0 { s.errors[here - 1] } else { 0 };
  let en = s.errors[n + 4];
  let enw = s.errors[nw + 4];
  let ene = s.errors[ne + 4];
  let both = en as i64 + ew as i64;
  let a = west + east - north;
  let b = north - ((both + ene as i64) * s.p[0] >> 5i64);
  let c = west - ((both + enw as i64) * s.p[1] >> 5i64);
  let d = north - (enw as i64 * s.p[2] + en as i64 * s.p[3] + ene as i64 * s.p[4] + (far - north) * s.p[5] + (corner - west) * s.p[6] >> 5i64);
  let shift = (log2(w0 + w1 + w2 + w3) - 4) as i64;
  let v0 = w0 >> shift;
  let v1 = w1 >> shift;
  let v2 = w2 >> shift;
  let v3 = w3 >> shift;
  let all = v0 + v1 + v2 + v3;
  let mean = ((all >> 1i64) - 1i64 + a * v0 + b * v1 + c * v2 + d * v3) * s.inverse[all as i32 - 1] >> 24i64;
  let sum = if (en ^ ew | en ^ enw) > 0 { mean } else { mean.min(west.max(east).max(north)).max(west.min(east).min(north)) };
  Weighted { ...s, a: a, b: b, c: c, d: d, sum: sum, worst: farther(farther(farther(ew, en), enw), ene) }
}

@inline
function miss(prediction: i64, value: i64): i32 {
  ((prediction - value).abs() + 3i64 >> 3i64) as i32
}

// Keeps the errors for the sample `value` at column `x`.
function learned(own s: Weighted, value: i32, x: i32, y: i32): Weighted {
  let row = 5 * (s.width + 2);
  let up = if (y & 1) == 1 { row } else { 0 };
  let at = row - up + 5 * x;
  let next = up + 5 * x + 5;
  let v = value as i64 << 3i64;
  let a = miss(s.a, v);
  let b = miss(s.b, v);
  let c = miss(s.c, v);
  let d = miss(s.d, v);
  let e = s.errors;
  let now = __i32x4_of(a, b, c, d);
  let sums = __i32x4_load_elems(e, next) + now;
  Weighted {
    ...s,
    errors: __i32x4_with_elems(__i32x4_with_elems(e, at, now), next, sums).with(at + 4, (s.sum - v) as i32),
  }
}
```

### `predictors`

```fern
<<predictors>>=
@inline
function gradient(left: i32, top: i32, topleft: i32): i32 {
  let low = left.min(top);
  let high = left.max(top);
  if topleft < low { high } else if topleft > high { low } else { left + top - topleft }
}

@inline
function selected(left: i32, top: i32, topleft: i32): i32 {
  let p = left + top - topleft;
  if (p - left).abs() < (p - top).abs() { left } else { top }
}

// The samples round the current one. A place outside the channel has the
// value of a place near it.
struct Near { left: i32, top: i32, topleft: i32, topright: i32, leftleft: i32, toptop: i32, far: i32 }

@inline
function near(px: [i32], at: i32, x: i32, y: i32, w: i32): Near {
  let up = at - w;
  let left = if x > 0 { px[at - 1] } else if y > 0 { px[up] } else { 0 };
  if y == 0 {
    return Near { left: left, top: left, topleft: left, topright: left, leftleft: if x > 1 { px[at - 2] } else { left }, toptop: left, far: left };
  }
  let top = px[up];
  let topright = if x + 1 < w { px[up + 1] } else { top };
  Near {
    left: left,
    top: top,
    topleft: if x > 0 { px[up - 1] } else { left },
    topright: topright,
    leftleft: if x > 1 { px[at - 2] } else { left },
    toptop: if y > 1 { px[up - w] } else { top },
    far: if x + 2 < w { px[up + 2] } else { topright },
  }
}

// fern-lint: allow cyclomatic-complexity
function guess(kind: i32, n: Near, weighed: i64): i32 {
  match kind {
    0 => 0,
    1 => n.left,
    2 => n.top,
    3 => (n.left + n.top) / 2,
    4 => selected(n.left, n.top, n.topleft),
    5 => gradient(n.left, n.top, n.topleft),
    6 => (weighed + 3i64 >> 3i64) as i32,
    7 => n.topright,
    8 => n.topleft,
    9 => n.leftleft,
    10 => (n.left + n.topleft) / 2,
    11 => (n.topleft + n.top) / 2,
    12 => (n.top + n.topright) / 2,
    _ => (6 * n.top - 2 * n.toptop + 7 * n.left + n.leftleft + n.far + 3 * n.topright + 8) / 16,
  }
}
```

### `samples`

```fern
<<samples>>=
// Four properties for each sample of row `y` from each earlier channel with
// the size of channel `k`, for the properties from 16 to `most`.
function references(list: [Channel], k: i32, y: i32, most: i32, own out: i32[]): i32[] {
  let w = list[k].w;
  let each = (most - 16) / 4 + 1;
  let done = 0;
  let j = k - 1;
  while j >= 0 && done < each {
    let c = list[j];
    if c.w == w && c.h == list[k].h && c.hs == list[k].hs && c.vs == list[k].vs {
      out = reference(c, y, 4 * done, 4 * each, out);
      done += 1;
    }
    j -= 1;
  }
  out
}

function reference(c: Channel, y: i32, first: i32, each: i32, own out: i32[]): i32[] {
  let row = y * c.w;
  let left = 0;
  let topleft = 0;
  for x in 0..c.w {
    let v = c.px[row + x];
    let top = if y > 0 { c.px[row - c.w + x] } else { left };
    let d = v - gradient(left, top, if x > 0 && y > 0 { topleft } else { left });
    let at = x * each + first;
    out = out.with(at, v.abs()).with(at + 1, v).with(at + 2, d.abs()).with(at + 3, d);
    left = v;
    topleft = top;
  }
  out
}

// The samples of channel `k` with one leaf for all of them.
function plain_samples(own s: entropy.In, data: [u8], c: entropy.Codes, nodes: [i32], w: i32, h: i32): (i32[], entropy.In) {
  let kind = -1 - nodes[0];
  let cluster = nodes[1];
  let offset = nodes[2];
  let times = nodes[3];
  let px = __alloc_i32(w * h);
  if kind == 0 {
    if let Some(v) = entropy.constant(s, c, cluster) {
      let value = entropy.signed(v) * times + offset;
      if value != 0 {
        for i in 0..w * h {
          px = px.with(i, value);
        }
      }
      return (px, s);
    }
  }
  let cur = s;
  let at = 0;
  for y in 0..h {
    for x in 0..w {
      let g = guess(kind, near(px, at, x, y, w), 0i64);
      cur = entropy.read(cur, data, c, cluster);
      px = px.with(at, entropy.signed(cur.v) * times + offset + g);
      at += 1;
    }
    if entropy.failed(cur) {
      return (px, entropy.spoiled(cur));
    }
  }
  (px, cur)
}

@inline
function found(nodes: [i32], props: [i32]): i32 {
  let at = 0;
  while nodes[at] >= 0 {
    at = if props[nodes[at]] > nodes[at + 1] { nodes[at + 2] } else { nodes[at + 3] };
  }
  at
}

function with_near(own p: i32[], n: Near, x: i32, before: i32): i32[] {
  p.with(3, x).with(4, n.top.abs()).with(5, n.left.abs()).with(6, n.top).with(7, n.left).with(8, n.left - before).with(9, n.left + n.top - n.topleft).with(10, n.left - n.topleft).with(11, n.topleft - n.top).with(12, n.top - n.topright).with(13, n.top - n.toptop).with(14, n.left - n.leftleft)
}

// The property of all the decisions of a tree. It is -1 when they have
// different ones, or a value that a table does not have.
function only_property(nodes: [i32]): i32 {
  let p = nodes[0];
  for i in 0..nodes.len() / 4 {
    let at = 4 * i;
    if nodes[at] >= 0 && (nodes[at] != p || nodes[at + 1] < -MOST_ENTRY || nodes[at + 1] > MOST_ENTRY - 2) {
      return -1;
    }
  }
  p
}

// The table has a leaf for each value of a property from `-MOST_ENTRY` to
// `MOST_ENTRY - 1`. A value outside has the leaf of the nearest one.
const MOST_ENTRY: i32 = 512;

function leaves_of(nodes: [i32]): i32[] {
  let out = __alloc_i32(2 * MOST_ENTRY);
  for v in 0..2 * MOST_ENTRY {
    let at = 0;
    while nodes[at] >= 0 {
      at = if v - MOST_ENTRY > nodes[at + 1] { nodes[at + 2] } else { nodes[at + 3] };
    }
    out = out.with(v, at);
  }
  out
}

// The samples of a channel whose tree reads only one property: the largest
// error of the weighted predictor when `by_error` is true, or the sum of the
// sample to the left and the one above less the one between them.
function table_samples(own s: entropy.In, data: [u8], c: entropy.Codes, f: Flat, leaves: [i32], by_error: bool, header: Weights, w: i32, h: i32): (i32[], entropy.In) {
  let nodes = f.nodes;
  let px = __alloc_i32(w * h);
  let state = weighted(header, w);
  let cur = s;
  let at = 0;
  for y in 0..h {
    for x in 0..w {
      let n = near(px, at, x, y, w);
      if f.weighted {
        state = weigh(state, x, y, n.top, n.left, n.topright, n.topleft, n.toptop);
      }
      let p = if by_error { state.worst } else { n.left + n.top - n.topleft };
      let leaf = leaves[p.max(-MOST_ENTRY).min(MOST_ENTRY - 1) + MOST_ENTRY];
      let g = guess(-1 - nodes[leaf], n, state.sum);
      cur = entropy.read(cur, data, c, nodes[leaf + 1]);
      let v = entropy.signed(cur.v) * nodes[leaf + 3] + nodes[leaf + 2] + g;
      px = px.with(at, v);
      at += 1;
      if f.weighted {
        state = learned(state, v, x, y);
      }
    }
    if entropy.failed(cur) {
      return (px, entropy.spoiled(cur));
    }
  }
  (px, cur)
}

function samples(own s: entropy.In, data: [u8], c: entropy.Codes, tree: Tree, header: Weights, list: [Channel], k: i32, group: i32): (i32[], entropy.In) {
  let f = flat_tree(tree, c.map, k, group);
  let w = list[k].w;
  let h = list[k].h;
  let nodes = f.nodes;
  if nodes.len() == 4 && !f.weighted {
    return plain_samples(s, data, c, nodes, w, h);
  }
  let p = only_property(nodes);
  if p == 9 || p == 15 {
    return table_samples(s, data, c, f, leaves_of(nodes), p == 15, header, w, h);
  }
  tree_samples(s, data, c, f, header, list, k, group)
}

function tree_samples(own s: entropy.In, data: [u8], c: entropy.Codes, f: Flat, header: Weights, list: [Channel], k: i32, group: i32): (i32[], entropy.In) {
  let w = list[k].w;
  let h = list[k].h;
  let nodes = f.nodes;
  let px = __alloc_i32(w * h);
  let props = __alloc_i32(f.most.max(15) + 4).with(0, k).with(1, group);
  let extra = if f.most > 15 { (f.most - 16) / 4 * 4 + 4 } else { 0 };
  let refs = __alloc_i32(extra * w);
  let state = weighted(header, w);
  let cur = s;
  let at = 0;
  for y in 0..h {
    props = props.with(2, y).with(9, 0);
    if extra > 0 {
      refs = references(list, k, y, f.most, refs);
    }
    for x in 0..w {
      let n = near(px, at, x, y, w);
      let before = props[9];
      props = with_near(props, n, x, before);
      if f.weighted {
        state = weigh(state, x, y, n.top, n.left, n.topright, n.topleft, n.toptop);
        props = props.with(15, state.worst);
      }
      for i in 0..extra {
        props = props.with(16 + i, refs[x * extra + i]);
      }
      let leaf = found(nodes, props);
      let g = guess(-1 - nodes[leaf], n, state.sum);
      cur = entropy.read(cur, data, c, nodes[leaf + 1]);
      let v = entropy.signed(cur.v) * nodes[leaf + 3] + nodes[leaf + 2] + g;
      px = px.with(at, v);
      at += 1;
      if f.weighted {
        state = learned(state, v, x, y);
      }
    }
    if entropy.failed(cur) {
      return (px, entropy.spoiled(cur));
    }
  }
  (px, cur)
}
```

### `transforms`

```fern
<<transforms>>=
pub struct Step { across: bool, beside: bool, first: i32, count: i32 }

pub enum Transform { Rct(i32, i32), Palette(i32, i32, i32, i32, i32), Squeeze(Step[]) }

function read_first(own s: entropy.In, data: [u8]): entropy.In {
  entropy.choice(s, data, [0, 8, 72, 1096], [3, 6, 10, 13])
}

function read_steps(own s: entropy.In, data: [u8]): (Step[], entropy.In) {
  let r = entropy.choice(s, data, [0, 1, 9, 41], [0, 4, 6, 8]);
  let n = r.v;
  let cur = r;
  let out: Step[] = [];
  for _ in 0..n {
    cur = entropy.bits(cur, data, 2);
    let flags = cur.v;
    cur = read_first(cur, data);
    let first = cur.v;
    cur = entropy.choice(cur, data, [1, 2, 3, 4], [0, 0, 0, 4]);
    out = out.append(Step { across: (flags & 1) == 1, beside: flags > 1, first: first, count: cur.v });
  }
  (out, cur)
}

function read_transform(own s: entropy.In, data: [u8]): (Transform, entropy.In) {
  let r = entropy.bits(s, data, 2);
  match r.v {
    0 => {
      let f = read_first(r, data);
      let first = f.v;
      let k = entropy.choice(f, data, [6, 0, 2, 10], [0, 2, 4, 6]);
      let kind = k.v;
      (Rct(first, kind), if kind > 41 { entropy.spoiled(k) } else { k })
    },
    1 => {
      let f = read_first(r, data);
      let first = f.v;
      let n = entropy.choice(f, data, [1, 3, 4, 1], [0, 0, 0, 13]);
      let count = n.v;
      let c = entropy.choice(n, data, [0, 256, 1280, 5376], [8, 10, 12, 16]);
      let colors = c.v;
      let d = entropy.choice(c, data, [0, 1, 257, 1281], [0, 8, 10, 16]);
      let deltas = d.v;
      let p = entropy.bits(d, data, 4);
      let kind = p.v;
      (Palette(first, count, colors, deltas, kind), if kind > 13 { entropy.spoiled(p) } else { p })
    },
    2 => {
      let (steps, e) = read_steps(r, data);
      (Squeeze(steps), e)
    },
    _ => (Rct(0, 0), entropy.spoiled(r)),
  }
}

// The channels from `first` have one size, and are all palettes or none is.
function alike(m: Image, first: i32, count: i32): bool {
  if first + count > m.list.len() || first < m.metas && first + count > m.metas {
    return false;
  }
  let a = m.list[first];
  for i in first + 1..first + count {
    let b = m.list[i];
    if a.w != b.w || a.h != b.h || a.hs != b.hs || a.vs != b.vs {
      return false;
    }
  }
  true
}

// The image after the transform, with the sizes of its channels only. `None`
// when the transform does not fit the channels.
function planned(own m: Image, t: Transform): Option[Image] {
  match t {
    Rct(first, _) => if alike(m, first, 3) { Some(noted(m, t)) } else { None },
    Palette(first, count, colors, deltas, _) => {
      if !alike(m, first, count) {
        return None;
      }
      let table = plane(colors + deltas, count, -1, 0);
      let list = inserted(without(m.list, first + 1, first + count), 0, table);
      Some(noted(Image { ...m, metas: if first >= m.metas { m.metas + 1 } else { m.metas + 2 - count }, list: list }, t))
    },
    Squeeze(given) => {
      let steps = if given.len() == 0 { default_steps(m) } else { given };
      let cur = m;
      for s in steps {
        let Some(next) = squeezed(cur, s) else {
          return None;
        };
        cur = next;
      }
      Some(noted(cur, Squeeze(steps)))
    },
  }
}

function noted(own m: Image, t: Transform): Image {
  Image { ...m, undo: m.undo.append(t) }
}
```

### `RCT`

An RCT changes three channels of colors. `kind % 7` is the change, and `kind / 7` is the order of the results.

```fern
<<RCT>>=
// The YCoCg change back to red, green and blue.
function from_ycocg(y: [i32], co: [i32], cg: [i32]): (i32[], i32[], i32[]) {
  let n = y.len();
  let r = __alloc_i32(n);
  let g = __alloc_i32(n);
  let b = __alloc_i32(n);
  for q in 0..n / 4 {
    let i = 4 * q;
    let o = __i32x4_load_elems(co, i);
    let u = __i32x4_load_elems(cg, i);
    let t = __i32x4_load_elems(y, i) - __i32x4_shr(u, 1);
    let blue = t - __i32x4_shr(o, 1);
    g = __i32x4_with_elems(g, i, t + u);
    b = __i32x4_with_elems(b, i, blue);
    r = __i32x4_with_elems(r, i, blue + o);
  }
  for i in n & ~3..n {
    let t = y[i] - (cg[i] >> 1);
    let blue = t - (co[i] >> 1);
    g = g.with(i, t + cg[i]);
    b = b.with(i, blue);
    r = r.with(i, blue + co[i]);
  }
  (r, g, b)
}

function from_sums(kind: i32, a: i32[], b: i32[], c: i32[]): (i32[], i32[], i32[]) {
  let second = b;
  let third = c;
  let n = a.len();
  if (kind & 1) == 1 {
    for i in 0..n {
      third = third.with(i, third[i] + a[i]);
    }
  }
  if kind >> 1 == 1 {
    for i in 0..n {
      second = second.with(i, second[i] + a[i]);
    }
  }
  if kind >> 1 == 2 {
    for i in 0..n {
      second = second.with(i, second[i] + (a[i] + third[i] >> 1));
    }
  }
  (a, second, third)
}

function undo_rct(own m: Image, first: i32, kind: i32): Image {
  let shape = plane(m.list[first].w, m.list[first].h, m.list[first].hs, m.list[first].vs);
  let a = m.list[first].px;
  let b = m.list[first + 1].px;
  let c = m.list[first + 2].px;
  let order = kind / 7;
  let (x, y, z) = if kind % 7 == 6 { from_ycocg(a, b, c) } else { from_sums(kind % 7, a, b, c) };
  Image {
    ...m,
    list: m.list.with(first + order % 3, Channel { ...shape, px: x }).with(first + (order + 1 + order / 3) % 3, Channel { ...shape, px: y }).with(first + (order + 2 - order / 3) % 3, Channel { ...shape, px: z }),
  }
}
```

### `palettes`

A palette replaces `count` channels with one channel of indexes. An index below 0 selects a fixed small change, and an index past the palette selects a color of a fixed cube.

The first `deltas` colors are changes from a prediction.

```fern
<<palettes>>=
function fixed_change(index: i32, c: i32, bits: i32): i32 {
  let table: i32[] = [
    0, 0, 0, 4, 4, 4, 11, 0, 0, 0, 0, -13, 0, -12, 0, -10, -10, -10,
    -18, -18, -18, -27, -27, -27, -18, -18, 0, 0, 0, -32, -32, 0, 0, -37, -37, -37,
    0, -32, -32, 24, 24, 45, 50, 50, 50, -45, -24, -24, -24, -45, -45, 0, -24, -24,
    -34, -34, 0, -24, 0, -24, -45, -45, -24, 64, 64, 64, -32, 0, -32, 0, -32, 0,
    -32, 0, 32, -24, -45, -24, 45, 24, 45, 24, -24, -45, -45, -24, 24, 80, 80, 80,
    64, 0, 0, 0, 0, -64, 0, -64, -64, -24, -24, 45, 96, 96, 96, 64, 64, 0,
    45, -24, -24, 34, -34, 0, 112, 112, 112, 24, -45, -45, 45, 45, -24, 0, -32, 32,
    24, -24, 45, 0, 96, 96, 45, -24, 24, 24, -45, -24, -24, -45, 24, 0, -64, 0,
    96, 0, 0, 128, 128, 128, 64, 0, 64, 144, 144, 144, 96, 96, 0, -36, -36, 36,
    45, -24, -45, 45, -45, -24, 0, 0, -96, 0, 128, 128, 0, 96, 0, 45, 24, -45,
    -128, 0, 0, 24, -45, 24, -45, 24, -45, 64, 0, -64, 64, -64, -64, 96, 0, 96,
    45, -45, 24, 24, 45, -45, 64, 64, -64, 128, 128, 0, 0, 0, -128, -24, 45, -45,
  ];
  let k = -(index + 1) % 143;
  let v = table[3 * (k + 1 >> 1) + c] * (if (k & 1) == 1 { 1 } else { -1 });
  if bits > 8 { v * (1 << bits - 8) } else { v }
}

function scaled(v: i32, bits: i32): i32 {
  (v as i64 * ((1i64 << bits as i64) - 1i64) >> 2i64) as i32
}

function cube_color(index: i32, c: i32, bits: i32): i32 {
  if index < 64 {
    return scaled((index >> 2 * c) % 4, bits) + (1 << (bits - 3).max(0));
  }
  let k = index - 64;
  scaled((if c == 0 { k } else if c == 1 { k / 5 } else { k / 25 }) % 5, bits)
}

function color(table: Channel, index: i32, c: i32, bits: i32): i32 {
  if index >= 0 && index < table.w {
    return table.px[c * table.w + index];
  }
  if c > 2 {
    return 0;
  }
  if index < 0 { fixed_change(index, c, bits) } else { cube_color(index - table.w, c, bits) }
}

function colored(table: Channel, indexes: [i32], c: i32, bits: i32): i32[] {
  let out = __alloc_i32(indexes.len());
  for i in 0..indexes.len() {
    let k = indexes[i];
    out = out.with(i, if k >= 0 && k < table.w { table.px[c * table.w + k] } else { color(table, k, c, bits) });
  }
  out
}

// The colors with a prediction for each index below `deltas`.
function changed(table: Channel, on: Channel, c: i32, bits: i32, deltas: i32, kind: i32, h: Weights): i32[] {
  let out = __alloc_i32(on.px.len());
  let state = weighted(h, on.w);
  let at = 0;
  for y in 0..on.h {
    for x in 0..on.w {
      let k = on.px[at];
      let v = color(table, k, c, bits);
      let n = near(out, at, x, y, on.w);
      if kind == 6 {
        state = weigh(state, x, y, n.top, n.left, n.topright, n.topleft, n.toptop);
      }
      if k < deltas {
        v += guess(kind, n, state.sum);
      }
      out = out.with(at, v);
      if kind == 6 {
        state = learned(state, v, x, y);
      }
      at += 1;
    }
  }
  out
}

function undo_palette(own m: Image, first: i32, count: i32, deltas: i32, kind: i32): Image {
  let table = m.list[0];
  let on = m.list[first + 1];
  let bits = m.bits.min(24);
  let list = without(m.list, 0, 1);
  for c in 0..count {
    let one = Channel { ...on, px: [] };
    let px = if count == 1 && deltas == 0 && kind == 0 {
      bounded_colors(table, on.px)
    } else if deltas == 0 && kind == 0 {
      colored(table, on.px, c, bits)
    } else {
      changed(table, on, c, bits, deltas, kind, m.wp)
    };
    let filled = Channel { ...one, px: px };
    list = if c == 0 { list.with(first, filled) } else { inserted(list, first + c, filled) };
  }
  Image { ...m, list: list, metas: if first + 1 >= m.metas { m.metas - 1 } else { m.metas + count - 2 } }
}

function bounded_colors(table: Channel, indexes: [i32]): i32[] {
  let out = __alloc_i32(indexes.len());
  for i in 0..indexes.len() {
    out = out.with(i, table.px[indexes[i].min(table.w - 1).max(0)]);
  }
  out
}
```

### `squeeze`

A step of the squeeze transform halves channels in one direction. The first channel of a pair has the means of two samples, and the second has the differences less a smooth part.

```fern
<<squeeze>>=
// The two steps for the second and the third color, when their size is the
// size of the first one.
function color_steps(m: Image, first: i32, n: i32): Step[] {
  if n < 3 || m.list[first + 1].w != m.list[first].w || m.list[first + 1].h != m.list[first].h {
    return [];
  }
  [Step { across: true, beside: false, first: first + 1, count: 2 }, Step { across: false, beside: false, first: first + 1, count: 2 }]
}

function default_steps(m: Image): Step[] {
  let first = m.metas;
  let n = m.list.len() - first;
  if n < 1 {
    return [];
  }
  let w = m.list[first].w;
  let h = m.list[first].h;
  let out = color_steps(m, first, n);
  // A picture that is not wider than high starts with its height.
  let across = w > h;
  while w > 8 || h > 8 {
    if across && w > 8 {
      out = out.append(Step { across: true, beside: true, first: first, count: n });
      w = (w + 1) / 2;
    } else if !across && h > 8 {
      out = out.append(Step { across: false, beside: true, first: first, count: n });
      h = (h + 1) / 2;
    }
    across = !across;
  }
  out
}

// The planes of the means and of the differences of `c`.
function halves(c: Channel, across: bool): (Channel, Channel) {
  if across {
    let w = (c.w + 1) / 2;
    return (plane(w, c.h, c.hs + 1, c.vs), plane(c.w - w, c.h, c.hs + 1, c.vs));
  }
  let h = (c.h + 1) / 2;
  (plane(c.w, h, c.hs, c.vs + 1), plane(c.w, c.h - h, c.hs, c.vs + 1))
}

function squeezed(own m: Image, s: Step): Option[Image] {
  let last = s.first + s.count;
  if last > m.list.len() || s.first < m.metas && (last > m.metas || !s.beside) {
    return None;
  }
  let to = if s.beside { last } else { m.list.len() };
  let list = m.list;
  let metas = if s.first < m.metas { m.metas + s.count } else { m.metas };
  for k in 0..s.count {
    let c = list[s.first + k];
    if c.hs > 30 || c.vs > 30 {
      return None;
    }
    let (low, high) = halves(c, s.across);
    list = inserted(list.with(s.first + k, low), to + k, high);
  }
  Some(Image { ...m, list: list, metas: metas })
}

// The smooth part of the difference between two samples with the mean `a`,
// from the sample `b` before them and the mean `n` after them.
function tendency(b: i32, a: i32, n: i32): i32 {
  if b >= a && a >= n {
    let d = (4 * b - 3 * n - a + 6) / 12;
    if d - (d & 1) > 2 * (b - a) {
      d = 2 * (b - a) + 1;
    }
    return if d + (d & 1) > 2 * (a - n) { 2 * (a - n) } else { d };
  }
  if b <= a && a <= n {
    let d = (4 * b - 3 * n - a - 6) / 12;
    if d + (d & 1) < 2 * (b - a) {
      d = 2 * (b - a) - 1;
    }
    return if d - (d & 1) < 2 * (a - n) { 2 * (a - n) } else { d };
  }
  0
}

function wider(c: Channel, r: Channel): Channel {
  let w = c.w + r.w;
  let px = __alloc_i32(w * c.h);
  for y in 0..c.h {
    let from = y * c.w;
    let to = y * w;
    let before = c.px[from];
    for x in 0..r.w {
      let mean = c.px[from + x];
      let next = if x + 1 < c.w { c.px[from + x + 1] } else { mean };
      let d = r.px[y * r.w + x] + tendency(before, mean, next);
      let a = mean + d / 2;
      before = a - d;
      px = px.with(to + 2 * x, a).with(to + 2 * x + 1, before);
    }
    if c.w > r.w {
      px = px.with(to + w - 1, c.px[from + c.w - 1]);
    }
  }
  Channel { w: w, h: c.h, hs: c.hs - 1, vs: c.vs, px: px }
}

function taller(c: Channel, r: Channel): Channel {
  let w = c.w;
  let px = __alloc_i32(w * (c.h + r.h));
  for y in 0..r.h {
    let from = y * w;
    let next = if y + 1 < c.h { from + w } else { from };
    let to = 2 * y * w;
    for x in 0..w {
      let mean = c.px[from + x];
      let before = if y > 0 { px[to - w + x] } else { mean };
      let d = r.px[from + x] + tendency(before, mean, c.px[next + x]);
      let a = mean + d / 2;
      px = px.with(to + x, a).with(to + w + x, a - d);
    }
  }
  if c.h > r.h {
    for x in 0..w {
      px = px.with(2 * r.h * w + x, c.px[(c.h - 1) * w + x]);
    }
  }
  Channel { w: w, h: c.h + r.h, hs: c.hs, vs: c.vs - 1, px: px }
}

function unsqueezed(own m: Image, s: Step): Image {
  let from = if s.beside { s.first + s.count } else { m.list.len() - s.count };
  let list = m.list;
  for k in 0..s.count {
    let c = list[s.first + k];
    let r = list[from + k];
    list = list.with(s.first + k, if s.across { wider(c, r) } else { taller(c, r) });
  }
  Image { ...m, list: without(list, from, from + s.count), metas: if s.first < m.metas { m.metas - s.count } else { m.metas } }
}
```

### `decoding`

```fern
<<decoding>>=
// The original channels of an image that `decode` gave.
pub function undone(own m: Image): Image {
  let cur = m;
  let i = cur.undo.len() - 1;
  while i >= 0 {
    cur = match cur.undo[i] {
      Rct(first, kind) => if kind == 0 { cur } else { undo_rct(cur, first, kind) },
      Palette(first, count, _, deltas, kind) => undo_palette(cur, first, count, deltas, kind),
      Squeeze(steps) => {
        let j = steps.len() - 1;
        while j >= 0 {
          cur = unsqueezed(cur, steps[j]);
          j -= 1;
        }
        cur
      },
    };
    i -= 1;
  }
  Image { ...cur, undo: [] }
}

// The tree and the codes for the images that do not have their own.
pub struct Shared { tree: Tree, codes: entropy.Codes }

pub function nothing_shared(): Shared {
  Shared { tree: no_tree(), codes: entropy.no_codes() }
}

function read_transforms(own m: Image, own s: entropy.In, data: [u8]): (Image, entropy.In) {
  let r = entropy.choice(s, data, [0, 1, 2, 18], [0, 0, 4, 8]);
  let n = r.v;
  let cur = r;
  let out = m;
  for _ in 0..n {
    let (t, e) = read_transform(cur, data);
    cur = e;
    if cur.bad {
      return (out, cur);
    }
    let Some(next) = planned(out, t) else {
      return (image([], 0), entropy.spoiled(cur));
    };
    out = next;
  }
  (out, cur)
}

// The count of the first channels that are not larger than `most`.
pub function small(m: Image, most: i32): i32 {
  let n = m.metas;
  while n < m.list.len() && m.list[n].w <= most && m.list[n].h <= most {
    n += 1;
  }
  n
}

// Reads the first channels of `m`. `group` is the number of the stream.
pub function decode(own m: Image, own s: entropy.In, data: [u8], group: i32, most: i32, shared: Shared): (Image, entropy.In) {
  if m.list.len() == 0 {
    return (m, s);
  }
  let g = entropy.bits(s, data, 1);
  let own_tree = g.v == 0;
  let (wp, r) = read_weights(g, data);
  let (plan, t) = read_transforms(Image { ...m, wp: wp }, r, data);
  if entropy.failed(t) {
    return (plan, entropy.spoiled(t));
  }
  let n = small(plan, most);
  let wide = 0;
  let total = 1024;
  for i in 0..n {
    if plan.list[i].w > 0 && plan.list[i].h > 0 {
      wide = wide.max(plan.list[i].w);
      total += plan.list[i].w * plan.list[i].h;
    }
  }
  if wide == 0 {
    return (plan, t);
  }
  let (with_tree, e) = if own_tree { read_shared(t, data, total.min(1 << 20)) } else { (shared, t) };
  if e.bad || with_tree.tree.nodes.len() == 0 {
    return (plan, entropy.spoiled(e));
  }
  read_channels(plan, entropy.start(e, data, with_tree.codes, wide), data, with_tree, n, group)
}

pub function read_shared(own s: entropy.In, data: [u8], limit: i32): (Shared, entropy.In) {
  let (tree, r) = read_tree(s, data, limit);
  if r.bad {
    return (Shared { tree: tree, codes: entropy.no_codes() }, r);
  }
  let (codes, e) = entropy.codes(r, data, tree.leaves, true);
  (Shared { tree: tree, codes: codes }, e)
}

function read_channels(own m: Image, own s: entropy.In, data: [u8], with_tree: Shared, n: i32, group: i32): (Image, entropy.In) {
  let list = m.list;
  let cur = s;
  for i in 0..n {
    let c = list[i];
    if c.w > 0 && c.h > 0 {
      let (px, e) = samples(cur, data, with_tree.codes, with_tree.tree, m.wp, list, i, group);
      cur = e;
      if cur.bad {
        return (m, cur);
      }
      list = list.with(i, Channel { ...c, px: px });
    }
  }
  (Image { ...m, list: list }, entropy.finished(cur))
}
```
