# The blocks of JPEG XL

This module reads the blocks of a lossy JPEG XL frame and makes their samples. `std/jxl/frame` calls it for each section of the frame.

## Model

The lossy frames divide the picture into blocks of 8 to 256 samples a side. The mean of each 8 by 8 square is an image of its own, the low image. The other coefficients of a block come later, in one or more passes.

`Global` has the numbers for the whole frame. `Squares` has the low image, and the kind and the strength of each block. `High` has the tables and the codes of the coefficients. `Work` has the canvas and the space for one group.

## Contracts

Damaged data sets `bad` in the reader. The caller must look at it before the next call.

## Module assembly

```fern
<<*>>=
// The blocks of JPEG XL.
import "core/cmp";
import "std/f32";
import "std/i32";
import "std/jxl/canvas";
import "std/jxl/entropy";
import "std/jxl/header";
import "std/jxl/modular";
import "std/jxl/transform";
import "std/jxl/weights";

<<global numbers>>

<<squares>>

<<low image>>

<<smoothing>>

<<kinds of blocks>>

<<orders>>

<<high tables>>

<<coefficients>>

<<samples>>

<<groups>>
```

### `global numbers`

`Contexts` tells which codes a block uses. The cluster comes from the channel, the kind, the strength and the low image. `Tints` has the parts of Y that the blocks of X and B get.

```fern
<<global numbers>>=
pub struct Contexts { lows: i32[][], strengths: i32[], map: i32[], count: i32, places: i32 }

pub struct Tints { unit: f32, x: f32, b: f32, low_x: f32, low_b: f32 }

pub struct Global { scale: i32, low: i32, contexts: Contexts, tints: Tints }

const USUAL_MAP: i32[] = [0, 1, 2, 2, 3, 3, 4, 5, 6, 6, 6, 6, 6, 7, 8, 9, 9, 10, 11, 12, 13, 14, 14, 14, 14, 14, 7, 8, 9, 9, 10, 11, 12, 13, 14, 14, 14, 14, 14];

function read_contexts(own s: entropy.In, data: [u8]): (Contexts, entropy.In) {
  let cur = entropy.bits(s, data, 1);
  let usual = Contexts { lows: [[], [], []], strengths: [], map: USUAL_MAP, count: 15, places: 1 };
  if cur.v == 1 {
    return (usual, cur);
  }
  let lows: i32[][] = [];
  let places = 1;
  for _ in 0..3 {
    cur = entropy.bits(cur, data, 4);
    let n = cur.v;
    let list: i32[] = [];
    for _ in 0..n {
      cur = entropy.choice(cur, data, [0, 16, 272, 65808], [4, 8, 16, 32]);
      list = list.append(entropy.signed(cur.v));
    }
    lows = lows.append(list);
    places *= n + 1;
  }
  cur = entropy.bits(cur, data, 4);
  let n = cur.v;
  let strengths: i32[] = [];
  for _ in 0..n {
    cur = entropy.choice(cur, data, [1, 5, 13, 45], [2, 3, 5, 8]);
    strengths = strengths.append(cur.v);
  }
  if places * (n + 1) > 64 {
    return (usual, entropy.spoiled(cur));
  }
  let (map, r) = entropy.read_map(cur, data, 39 * places * (n + 1));
  if entropy.failed(r) {
    return (usual, entropy.spoiled(r));
  }
  let count = entropy.cluster_count(map);
  (Contexts { lows: lows, strengths: strengths, map: map, count: count, places: places }, if count < 1 || count > 16 { entropy.spoiled(r) } else { r })
}

function read_tints(own s: entropy.In, data: [u8], xyb: bool): (Tints, entropy.In) {
  let r = entropy.bits(s, data, 1);
  let base = if xyb { 1.0f32 } else { 0.0f32 };
  if r.v == 1 {
    return (Tints { unit: 1.0f32 / 84.0f32, x: 0.0f32, b: base, low_x: 0.0f32, low_b: base }, r);
  }
  let t = entropy.choice(r, data, [84, 256, 2, 258], [0, 0, 8, 16]);
  let unit = 1.0f32 / (t.v as f32);
  let (v, e) = header.halves(t, data, 2);
  let a = entropy.bits(e, data, 8);
  let x = (a.v - 128) as f32;
  let b = entropy.bits(a, data, 8);
  let tints = Tints { unit: unit, x: v[0], b: v[1], low_x: v[0] + x * unit, low_b: v[1] + (b.v - 128) as f32 * unit };
  (tints, if v[0].abs() > 4.0f32 || v[1].abs() > 4.0f32 { entropy.spoiled(b) } else { b })
}

pub function read_global(own s: entropy.In, data: [u8], xyb: bool): (Global, entropy.In) {
  let a = entropy.choice(s, data, [1, 2049, 4097, 8193], [11, 11, 12, 16]);
  let scale = a.v;
  let b = entropy.choice(a, data, [16, 1, 1, 1], [0, 5, 8, 16]);
  let low = b.v;
  let (contexts, r) = read_contexts(b, data);
  let (tints, e) = read_tints(r, data, xyb);
  (Global { scale: scale, low: low, contexts: contexts, tints: tints }, e)
}
```

### `squares`

```fern
<<squares>>=
pub struct Plane { w: i32, h: i32, px: f32[] }

// `kinds` is 0 for a square that is not read, the kind plus 1 for the first
// square of a block, and -1 for its other squares. `edges` is the inverse of
// the strength of the filter for edges. `tint_x` and `tint_b` have a number
// for each 8 by 8 squares.
pub struct Squares {
  across: i32,
  down: i32,
  lows: Plane[],
  places: i32[],
  kinds: i32[],
  strengths: i32[],
  edges: f32[],
  tints: i32,
  tint_x: i32[],
  tint_b: i32[],
  used: i32,
}

pub function no_squares(): Squares {
  Squares { across: 0, down: 0, lows: [], places: [], kinds: [], strengths: [], edges: [], tints: 0, tint_x: [], tint_b: [], used: 0 }
}

pub function squares(f: header.Frame, z: header.Sizes): Squares {
  let n = z.across * z.down;
  let lows: Plane[] = [];
  for c in 0..3 {
    let w = z.across >> f.hs[c];
    let h = z.down >> f.vs[c];
    lows = lows.append(Plane { w: w, h: h, px: __alloc_f32(w * h) });
  }
  let tints = (z.across + 7) / 8;
  let m = tints * ((z.down + 7) / 8);
  Squares {
    across: z.across, down: z.down, lows: lows, places: __alloc_i32(n), kinds: __alloc_i32(n), strengths: __alloc_i32(n),
    edges: __alloc_f32(n), tints: tints, tint_x: __alloc_i32(m), tint_b: __alloc_i32(m), used: 0,
  }
}
```

### `low image`

```fern
<<low image>>=
// The square of squares of a low group.
struct Area { x: i32, y: i32, w: i32, h: i32 }

function area(q: Squares, side: i32, columns: i32, g: i32): Area {
  let x = g % columns * side;
  let y = g / columns * side;
  Area { x: x, y: y, w: side.min(q.across - x), h: side.min(q.down - y) }
}

function low_plane(own px: f32[], w: i32, at: i32, from: modular.Channel, by: f32): f32[] {
  for y in 0..from.h {
    for x in 0..from.w {
      px = px.with(at + y * w + x, from.px[y * from.w + x] as f32 * by);
    }
  }
  px
}

function add_part(own px: f32[], luma: [f32], w: i32, a: Area, by: f32): f32[] {
  for y in 0..a.h {
    let at = (a.y + y) * w + a.x;
    for i in at..at + a.w {
      px = px.with(i, px[i] + luma[i] * by);
    }
  }
  px
}

function above(v: i32, limits: [i32]): i32 {
  let n = 0;
  for t in limits {
    if v > t {
      n += 1;
    }
  }
  n
}

// The number that the low image gives to the contexts of each square.
function low_places(own places: i32[], across: i32, a: Area, list: [modular.Channel], f: header.Frame, c: Contexts): i32[] {
  let limits = c.lows;
  for y in 0..a.h {
    for x in 0..a.w {
      let px = list[1].px[(y >> f.vs[0]) * list[1].w + (x >> f.hs[0])];
      let py = list[0].px[(y >> f.vs[1]) * list[0].w + (x >> f.hs[1])];
      let pb = list[2].px[(y >> f.vs[2]) * list[2].w + (x >> f.hs[2])];
      let n = (above(px, limits[0]) * (limits[2].len() + 1) + above(pb, limits[2])) * (limits[1].len() + 1) + above(py, limits[1]);
      places = places.with((a.y + y) * across + a.x + x, n);
    }
  }
  places
}

function unscaled(v: i32, low: f32, g: Global): f32 {
  low * 65536.0f32 / (g.scale as f32) / (g.low as f32) / ((1 << v) as f32)
}

// Reads the low image of low group `n`.
pub function read_lows(own q: Squares, own s: entropy.In, data: [u8], f: header.Frame, z: header.Sizes, g: Global, quant: [f32], n: i32, shared: modular.Shared): (Squares, entropy.In) {
  let a = area(q, z.side, z.low_columns, n);
  let fine = entropy.bits(s, data, 2);
  let extra = fine.v;
  let list: modular.Channel[] = [];
  for c in [1, 0, 2] {
    list = list.append(modular.plane(a.w >> f.hs[c], a.h >> f.vs[c], 0, 0));
  }
  let (m, r) = modular.decode(modular.image(list, 8), fine, data, 1 + n, 1 << 30, shared);
  if entropy.failed(r) {
    return (q, entropy.spoiled(r));
  }
  let done = modular.undone(m).list;
  let old = q.lows;
  let places = q.places;
  let rest = Squares { ...q, lows: [], places: [] };
  let px: f32[][] = [old[0].px, old[1].px, old[2].px];
  let wide = [old[0].w, old[1].w, old[2].w];
  let high = [old[0].h, old[1].h, old[2].h];
  old = [];
  for c in [1, 0, 2] {
    let plane = px[c];
    px = px.with(c, []);
    plane = low_plane(plane, wide[c], (a.y >> f.vs[c]) * wide[c] + (a.x >> f.hs[c]), done[if c < 2 { 1 - c } else { 2 }], unscaled(extra, quant[c], g));
    if c != 1 && !subsampled(f) {
      plane = add_part(plane, px[1], wide[c], a, if c == 0 { g.tints.low_x } else { g.tints.low_b });
    }
    px = px.with(c, plane);
  }
  if g.contexts.places > 1 {
    places = low_places(places, rest.across, a, done, f, g.contexts);
  }
  let lows: Plane[] = [];
  for c in 0..3 {
    lows = lows.append(Plane { w: wide[c], h: high[c], px: px[c] });
  }
  (Squares { ...rest, lows: lows, places: places }, r)
}

pub function subsampled(f: header.Frame): bool {
  for c in 0..3 {
    if f.hs[c] + f.vs[c] > 0 {
      return true;
    }
  }
  false
}
```

### `smoothing`

The low image has fewer steps than the eye can see, so flat areas can show bands. A blur removes the bands where the difference from the blur is small against one step.

```fern
<<smoothing>>=
function blurred(px: [f32], i: i32, w: i32): f32 {
  let corners = px[i - w - 1] + px[i - w + 1] + px[i + w - 1] + px[i + w + 1];
  let sides = px[i - 1] + px[i + 1] + px[i - w] + px[i + w];
  px[i] * 0.052263264f32 + sides * 0.2034514f32 + corners * 0.033482919f32
}

pub function smoothed(own q: Squares, g: Global, quant: [f32]): Squares {
  let w = q.across;
  let h = q.down;
  if w <= 2 || h <= 2 {
    return q;
  }
  let x = q.lows[0].px;
  let y = q.lows[1].px;
  let b = q.lows[2].px;
  let steps = [1.0f32 / unscaled(0, quant[0], g), 1.0f32 / unscaled(0, quant[1], g), 1.0f32 / unscaled(0, quant[2], g)];
  let out_x = x;
  let out_y = y;
  let out_b = b;
  for j in 1..h - 1 {
    for i in j * w + 1..j * w + w - 1 {
      let u = blurred(x, i, w) - x[i];
      let v = blurred(y, i, w) - y[i];
      let t = blurred(b, i, w) - b[i];
      let gap = (u * steps[0]).abs().max((v * steps[1]).abs()).max((t * steps[2]).abs()).max(0.5f32);
      let part = 3.0f32 - 4.0f32 * gap;
      if part > 0.0f32 {
        out_x = out_x.with(i, x[i] + u * part);
        out_y = out_y.with(i, y[i] + v * part);
        out_b = out_b.with(i, b[i] + t * part);
      }
    }
  }
  Squares { ...q, lows: [Plane { w: w, h: h, px: out_x }, Plane { w: w, h: h, px: out_y }, Plane { w: w, h: h, px: out_b }] }
}
```

### `kinds of blocks`

```fern
<<kinds of blocks>>=
// A list of the kinds and the strengths, and the squares that have no block.
struct Blocks { kinds: i32[], strengths: i32[], used: i32, next: i32, good: bool }

function fits(kinds: [i32], across: i32, down: i32, x: i32, y: i32, kind: i32): bool {
  let w = transform.WIDE[kind];
  let h = transform.TALL[kind];
  if x % 32 + w > 32 || y % 32 + h > 32 || x + w > across || y + h > down {
    return false;
  }
  for j in 0..h {
    for i in 0..w {
      if kinds[(y + j) * across + x + i] != 0 {
        return false;
      }
    }
  }
  true
}

function add_block(own b: Blocks, across: i32, down: i32, x: i32, y: i32, list: modular.Channel, whole: bool): Blocks {
  let k = b.next;
  let kind = if k < list.w { list.px[k] } else { -1 };
  if kind < 0 || kind > 26 || !whole && transform.WIDE[kind] * transform.TALL[kind] > 1 || !fits(b.kinds, across, down, x, y, kind) {
    return Blocks { ...b, good: false };
  }
  let strength = list.px[list.w + k].max(0).min(255) + 1;
  let kinds = b.kinds;
  let strengths = b.strengths;
  let used = b.used | 1 << kind;
  for j in 0..transform.TALL[kind] {
    for i in 0..transform.WIDE[kind] {
      let at = (y + j) * across + x + i;
      kinds = kinds.with(at, if i + j == 0 { kind + 1 } else { -1 });
      strengths = strengths.with(at, strength);
    }
  }
  Blocks { kinds: kinds, strengths: strengths, used: used, next: k + 1, good: true }
}

function tint_part(own out: i32[], stride: i32, a: Area, from: modular.Channel): i32[] {
  for y in 0..from.h {
    for x in 0..from.w {
      out = out.with((a.y / 8 + y) * stride + a.x / 8 + x, from.px[y * from.w + x].max(-128).min(127));
    }
  }
  out
}

// The inverse of the strength of the filter for edges in each square.
function edges_of(own out: f32[], strengths: [i32], across: i32, a: Area, sharp: modular.Channel, f: header.Frame, g: Global): f32[] {
  for y in 0..a.h {
    for x in 0..a.w {
      let at = (a.y + y) * across + a.x + x;
      let all = f.filter.quant * 65536.0f32 / (g.scale as f32) / (strengths[at] as f32 * -1.1715729f32);
      let sigma = (all * f.filter.sharp[sharp.px[y * a.w + x]]).min(-0.0001f32);
      out = out.with(at, 1.0f32 / sigma);
    }
  }
  out
}

function in_range(c: modular.Channel, most: i32): bool {
  for v in c.px {
    if v < 0 || v > most {
      return false;
    }
  }
  true
}

// Reads the kinds of the blocks of low group `n`.
pub function read_kinds(own q: Squares, own s: entropy.In, data: [u8], f: header.Frame, z: header.Sizes, g: Global, n: i32, shared: modular.Shared): (Squares, entropy.In) {
  let a = area(q, z.side, z.low_columns, n);
  let c = entropy.bits(s, data, entropy.ceil_log2(a.w * a.h));
  let count = c.v + 1;
  let w = (a.w + 7) / 8;
  let h = (a.h + 7) / 8;
  let list: modular.Channel[] = [modular.plane(w, h, 3, 3), modular.plane(w, h, 3, 3), modular.plane(count, 2, 0, 0), modular.plane(a.w, a.h, 0, 0)];
  let (m, r) = modular.decode(modular.image(list, 8), c, data, 1 + 2 * z.low_columns * z.low_rows + n, 1 << 30, shared);
  if entropy.failed(r) {
    return (q, entropy.spoiled(r));
  }
  let done = modular.undone(m).list;
  let whole = !subsampled(f);
  let across = q.across;
  let down = q.down;
  let b = Blocks { kinds: q.kinds, strengths: q.strengths, used: q.used, next: 0, good: in_range(done[3], 7) };
  let edges = q.edges;
  let tint_x = q.tint_x;
  let tint_b = q.tint_b;
  let rest = Squares { ...q, kinds: [], strengths: [], edges: [], tint_x: [], tint_b: [] };
  for y in a.y..a.y + a.h {
    for x in a.x..a.x + a.w {
      if b.good && b.kinds[y * across + x] == 0 {
        b = add_block(b, across, down, x, y, done[2], whole);
      }
    }
  }
  let good = b.good;
  let used = b.used;
  let strengths = b.strengths;
  let kinds = b.kinds;
  if good && f.filter.edges > 0 {
    edges = edges_of(edges, strengths, across, a, done[3], f, g);
  }
  tint_x = tint_part(tint_x, rest.tints, a, done[0]);
  tint_b = tint_part(tint_b, rest.tints, a, done[1]);
  (Squares { ...rest, kinds: kinds, strengths: strengths, edges: edges, tint_x: tint_x, tint_b: tint_b, used: used }, if good { r } else { entropy.spoiled(r) })
}
```

### `orders`

The coefficients come from low to high frequencies, in a zigzag. A file can give a different order for each class of blocks and each channel.

```fern
<<orders>>=
// The class of each kind, and the first kind of each class.
const CLASS: i32[] = [0, 1, 1, 1, 2, 3, 4, 4, 5, 5, 6, 6, 1, 1, 1, 1, 1, 1, 7, 8, 8, 9, 10, 10, 11, 12, 12];

const FIRST: i32[] = [0, 1, 4, 5, 6, 8, 10, 18, 19, 21, 22, 24, 25];

function zigzag(kind: i32): i32[] {
  let long = transform.WIDE[kind].max(transform.TALL[kind]);
  let short = transform.WIDE[kind].min(transform.TALL[kind]);
  let ratio = long / short;
  let side = 8 * long;
  let out = __alloc_i32(64 * long * short);
  let next = long * short;
  for i in 0..2 * side - 1 {
    for j in 0..if i < side { i + 1 } else { 2 * side - 1 - i } {
      let far = if i < side { i - j } else { side - 1 - j };
      let near = i - far;
      let x = if i % 2 == 1 { far } else { near };
      let y = if i % 2 == 1 { near } else { far };
      if y % ratio == 0 {
        let row = y / ratio;
        if x < long && row < short {
          out = out.with(row * long + x, row * side + x);
        } else {
          out = out.with(next, row * side + x);
          next += 1;
        }
      }
    }
  }
  out
}

function permuted(order: [i32], by: [i32]): i32[] {
  let out = __alloc_i32(order.len());
  for i in 0..order.len() {
    out = out.with(i, order[by[i]]);
  }
  out
}

// The classes of the kinds of blocks in `used`.
function classes_of(used: i32): i32 {
  let out = 0;
  for k in 0..27 {
    if (used >> k & 1) == 1 {
      out |= 1 << CLASS[k];
    }
  }
  out
}

// Reads the orders of one pass: three for each class. `used` has a bit for
// each kind.
function read_orders(own s: entropy.In, data: [u8], used: i32, own out: i32[][]): (i32[][], entropy.In) {
  let cur = entropy.choice(s, data, [95, 19, 0, 0], [0, 0, 0, 13]);
  let given = cur.v;
  let needed = given | classes_of(used);
  let codes = entropy.no_codes();
  if given != 0 {
    let (c, r) = entropy.codes(cur, data, 8, true);
    if entropy.failed(r) {
      return (out, entropy.spoiled(r));
    }
    codes = c;
    cur = entropy.start(r, data, codes, 0);
  }
  for k in 0..13 {
    let usual = if (needed >> k & 1) == 1 { zigzag(FIRST[k]) } else { [] };
    if (given >> k & 1) == 0 {
      out = out.append(usual).append(usual).append(usual);
      continue;
    }
    for _ in 0..3 {
      let (by, e) = header.read_order(cur, data, codes, usual.len() / 64, usual.len());
      cur = e;
      if entropy.failed(cur) {
        return (out, entropy.spoiled(cur));
      }
      out = out.append(permuted(usual, by));
    }
  }
  (out, if given != 0 { entropy.finished(cur) } else { cur })
}
```

### `high tables`

```fern
<<high tables>>=
// `orders` has 39 lists for each pass, and `factors` has three tables for
// each of the 17 forms.
pub struct High { orders: i32[][], codes: entropy.Codes[], sets: i32, factors: f32[][], tables: transform.Tables }

pub function no_high(): High {
  High { orders: [], codes: [], sets: 0, factors: [], tables: transform.Tables { halves: [], lows: [] } }
}

function read_factors(own s: entropy.In, data: [u8], used: i32, stream: i32, shared: modular.Shared): (f32[][], entropy.In) {
  let (codings, r) = weights.read_codings(s, data, stream, shared);
  let out: f32[][] = [];
  if entropy.failed(r) {
    return (out, entropy.spoiled(r));
  }
  let forms = 0;
  for k in 0..27 {
    if (used >> k & 1) == 1 {
      forms |= 1 << weights.OF_KIND[k];
    }
  }
  for i in 0..51 {
    if (forms >> i / 3 & 1) == 1 {
      let Some(t) = weights.table(codings[i / 3], i / 3, i % 3) else {
        return (out, entropy.spoiled(r));
      };
      out = out.append(t);
    } else {
      out = out.append([]);
    }
  }
  (out, r)
}

// The number of contexts of one set of codes.
function contexts_of(c: Contexts): i32 {
  c.count * 495
}

pub function read_high(own s: entropy.In, data: [u8], f: header.Frame, z: header.Sizes, g: Global, q: Squares, shared: modular.Shared): (High, entropy.In) {
  let (factors, r) = read_factors(s, data, q.used, 1 + 3 * z.low_columns * z.low_rows, shared);
  if entropy.failed(r) {
    return (no_high(), entropy.spoiled(r));
  }
  let cur = entropy.bits(r, data, entropy.ceil_log2(z.columns * z.rows));
  let sets = cur.v + 1;
  let orders: i32[][] = [];
  let codes: entropy.Codes[] = [];
  for _ in 0..f.passes {
    let (o, e) = read_orders(cur, data, q.used, orders);
    orders = o;
    if entropy.failed(e) {
      return (no_high(), entropy.spoiled(e));
    }
    let (c, k) = entropy.codes(e, data, sets * contexts_of(g.contexts), true);
    if entropy.failed(k) {
      return (no_high(), entropy.spoiled(k));
    }
    codes = codes.append(entropy.wider(c, 16));
    cur = k;
  }
  (High { orders: orders, codes: codes, sets: sets, factors: factors, tables: transform.tables() }, cur)
}
```

### `coefficients`

The count of the coefficients that are not zero comes first. The context of each coefficient has how many are left, its place in the order, and if the coefficient before it is zero.

```fern
<<coefficients>>=
const BY_PLACE: i32[] = [0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 15, 16, 16, 17, 17, 18, 18, 19, 19, 20, 20, 21, 21, 22, 22, 23, 23, 23, 23, 24, 24, 24, 24, 25, 25, 25, 25, 26, 26, 26, 26, 27, 27, 27, 27, 28, 28, 28, 28, 29, 29, 29, 29, 30, 30, 30, 30];

const BY_COUNT: i32[] = [0, 0, 31, 62, 62, 93, 93, 93, 93, 123, 123, 123, 123, 152, 152, 152, 152, 152, 152, 152, 152, 180, 180, 180, 180, 180, 180, 180, 180, 180, 180, 180, 180, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206];

function block_context(c: Contexts, channel: i32, kind: i32, strength: i32, place: i32): i32 {
  let row = (if channel < 2 { 1 - channel } else { 2 }) * 13 + CLASS[kind];
  c.map[(row * (c.strengths.len() + 1) + above(strength, c.strengths)) * c.places + place]
}

// The count that the blocks above and to the left suggest. `at` is the place
// in the 32 by 32 counts of a channel.
function expected(counts: [i32], at: i32): i32 {
  let x = at & 31;
  let y = at >> 5 & 31;
  if x == 0 {
    return if y == 0 { 32 } else { counts[at - 32] };
  }
  if y == 0 { counts[at - 1] } else { (counts[at - 32] + counts[at - 1] + 1) / 2 }
}

function marked(own counts: i32[], at: i32, w: i32, h: i32, v: i32): i32[] {
  for y in 0..h {
    for x in 0..w {
      counts = counts.with(at + 32 * y + x, v);
    }
  }
  counts
}

// Reads `count` coefficients and adds them to `out` from `at`. `log` is the
// binary logarithm of the squares of the block, and `first` is the first
// context. The second result has the bits of all the places with a number.
function read_coefficients(own out: i32[], own s: entropy.In, data: [u8], c: entropy.Codes, order: [i32], at: i32, log: i32, first: i32, count: i32, shift: i32): (i32[], i32, entropy.In) {
  let left = count;
  let seen = 0;
  let size = order.len();
  let up = (1 << log) - 1;
  let before = if left > size / 16 { 0 } else { 1 };
  let k = up + 1;
  while k < size && left > 0 {
    s = entropy.read_in(s, data, c, first + 2 * (BY_COUNT[left + up >> log] + BY_PLACE[k >> log]) + before);
    before = 0;
    if s.v != 0 {
      let i = at + order[k];
      seen |= order[k];
      out = out.with(i, out[i] + (entropy.signed(s.v) << shift));
      before = 1;
      left -= 1;
    }
    k += 1;
  }
  (out, seen, if left != 0 { entropy.spoiled(s) } else { s })
}
```

### `samples`

```fern
<<samples>>=
// The part of a block that can have numbers: `rows` rows of `cols` numbers.
// The other numbers are zero. The start of each row is `stride` after the
// last one.
struct Live { cols: i32, rows: i32, stride: i32 }

// `seen` has the bits of all the places with a number.
function live(kind: i32, seen: i32): Live {
  let wide = transform.WIDE[kind];
  let tall = transform.TALL[kind];
  let long = 8 * wide.max(tall);
  if CLASS[kind] == 1 {
    return Live { cols: 8, rows: 8, stride: 8 };
  }
  Live { cols: above_all(seen & long - 1).max(wide.max(tall)), rows: above_all(seen / long).max(wide.min(tall)), stride: long }
}

// The least power of two that is larger than `v`.
function above_all(v: i32): i32 {
  if v == 0 { 1 } else { 1 << 32 - v.leading_zeros() }
}

// Changes the coefficients to floats in `t`. A number of 1 becomes `one`, and
// the others move to zero by `rest` divided by them.
function weighed(own t: f32[], from: [i32], at: i32, l: Live, factors: [f32], by: f32, one: f32, rest: f32): f32[] {
  let scale = __f32x4_splat(by);
  let ones = __f32x4_splat(one);
  let rests = __f32x4_splat(rest);
  let limit = __f32x4_splat(1.125f32);
  for y in 0..l.rows {
    let i = y * l.stride;
    let ends = i + l.cols;
    while i < ends {
      let v = __f32x4_from_i32(__i32x4_load_elems(from, at + i));
      let moved = __f32x4_select(v * ones, v - rests / v, __f32x4_lt(__f32x4_abs(v), limit));
      t = __f32x4_with(t, i, moved * scale * __f32x4_load_view(factors, i));
      i += 4;
    }
  }
  t
}

function cleared(own v: i32[], at: i32, l: Live): i32[] {
  let zero = __i32x4_splat(0);
  for y in 0..l.rows {
    let i = at + y * l.stride;
    let ends = i + l.cols;
    while i < ends {
      v = __i32x4_with_elems(v, i, zero);
      i += 4;
    }
  }
  v
}

function tinted(own t: f32[], luma: [f32], l: Live, by: f32): f32[] {
  let k = __f32x4_splat(by);
  for y in 0..l.rows {
    let i = y * l.stride;
    let ends = i + l.cols;
    while i < ends {
      t = __f32x4_with(t, i, __f32x4_mul_add(__f32x4_load_view(luma, i), k, __f32x4_load(t, i)));
      i += 4;
    }
  }
  t
}

function copied(own out: f32[], from: [f32], l: Live): f32[] {
  for y in 0..l.rows {
    let i = y * l.stride;
    let ends = i + l.cols;
    while i < ends {
      out = __f32x4_with(out, i, __f32x4_load_view(from, i));
      i += 4;
    }
  }
  out
}

function drawn(own px: f32[], t: [f32], w: i32, h: i32, at: i32, stride: i32): f32[] {
  for y in 0..h {
    let to = at + y * stride;
    let from = y * w;
    let i = 0;
    while i < w {
      px = __f32x4_with(px, to + i, __f32x4_load_view(t, from + i));
      i += 4;
    }
  }
  px
}
```

### `groups`

`Work` has the canvas of the frame. `coefficients` has the numbers of one block, or of a whole group when there is more than one pass.

```fern
<<groups>>=
pub struct Work { canvas: canvas.Canvas, coefficients: i32[], t: f32[], luma: f32[] }

// The numbers that make floats from the coefficients of each channel.
struct Scales { by: f32[], ones: f32[], rest: f32 }

pub function work(f: header.Frame, z: header.Sizes, q: Squares, count: i32): Work {
  let largest = 64;
  for k in 0..27 {
    if (q.used >> k & 1) == 1 {
      largest = largest.max(64 * transform.WIDE[k] * transform.TALL[k]);
    }
  }
  let kept = if f.passes > 1 { 65536 } else { largest };
  Work { canvas: canvas.canvas(z.w, z.h, z.across, z.down, count), coefficients: __alloc_i32(3 * kept), t: __alloc_f32(transform.room(largest)), luma: __alloc_f32(largest) }
}

function power(by: f32, n: i32): f32 {
  let v = 1.0f32;
  for _ in 0..n.abs() {
    v *= by;
  }
  if n < 0 { 1.0f32 / v } else { v }
}

function scales(f: header.Frame, g: Global, o: header.Opsin): Scales {
  let all = 65536.0f32 / (g.scale as f32);
  Scales { by: [all * power(0.8f32, f.x_scale - 2), all, all * power(0.8f32, f.b_scale - 2)], ones: [o.quant[0], o.quant[1], o.quant[2]], rest: o.quant[3] }
}

// The bits of `x` and `y` that a smaller channel does not have must be zero.
function has_channel(f: header.Frame, c: i32, x: i32, y: i32): bool {
  (x & (1 << f.hs[c]) - 1) == 0 && (y & (1 << f.vs[c]) - 1) == 0
}

// Makes the samples of one block. `at` is the start of its coefficients, and
// `gap` is the distance between the channels. `seen` has the bits of the places
// with a number for each channel.
function draw(own w: Work, f: header.Frame, q: Squares, g: Global, h: High, u: Scales, x: i32, y: i32, at: i32, gap: i32, seen: [i32]): Work {
  let square = y * q.across + x;
  let kind = q.kinds[square] - 1;
  let wide = 8 * transform.WIDE[kind];
  let tall = 8 * transform.TALL[kind];
  let y_live = live(kind, seen[1]);
  let tint = y / 8 * q.tints + x / 8;
  let form = 3 * weights.OF_KIND[kind];
  let v = w.canvas;
  let px = v.px;
  let coefficients = w.coefficients;
  let t = w.t;
  let luma = w.luma;
  w = Work { canvas: canvas.no_canvas(), coefficients: [], t: [], luma: [] };
  v = canvas.Canvas { ...v, px: [] };
  for c in [1, 0, 2] {
    if has_channel(f, c, x, y) {
      let l = if c == 1 { y_live } else { live(kind, seen[1] | seen[c]) };
      t = weighed(t, coefficients, at + c * gap, l, h.factors[form + c], u.by[c] / (q.strengths[square] as f32), u.ones[c], u.rest);
      if c == 1 {
        luma = copied(luma, t, l);
      } else {
        t = tinted(t, luma, y_live, if c == 0 { g.tints.x + q.tint_x[tint] as f32 * g.tints.unit } else { g.tints.b + q.tint_b[tint] as f32 * g.tints.unit });
      }
      let low = q.lows[c];
      let sx = x >> f.hs[c];
      let sy = y >> f.vs[c];
      t = transform.with_lows(t, kind, low.px, sy * low.w + sx, low.w, h.tables);
      t = transform.inverse(t, kind, l.cols, l.rows, h.tables);
      px = drawn(px, t, wide, tall, canvas.at(v, c, 8 * sy) + 8 * sx, v.stride);
    }
    coefficients = cleared(coefficients, at + c * gap, live(kind, seen[c]));
  }
  Work { canvas: canvas.Canvas { ...v, px: px }, coefficients: coefficients, t: t, luma: luma }
}

// Where a group is in the frame, and the state of its numbers. `at` is the
// start of the numbers of the next block, and `gap` the distance between two
// channels. `counts` has the counts that `expected` uses.
struct Group { left: i32, top: i32, base: i32, pass: i32, at: i32, gap: i32, many: bool, counts: i32[] }

// Reads the numbers of channel `c` of a block. The bits of the places with a
// number come with them.
function read_channel(own w: Work, own s: entropy.In, data: [u8], f: header.Frame, g: Global, q: Squares, h: High, own r: Group, c: i32, x: i32, y: i32): (Work, i32, Group, entropy.In) {
  let codes = h.codes[r.pass];
  let square = y * q.across + x;
  let kind = q.kinds[square] - 1;
  let wide = transform.WIDE[kind];
  let tall = transform.TALL[kind];
  let log = 31 - (wide * tall).leading_zeros();
  let place = 1024 * c + 32 * (y - r.top >> f.vs[c]) + (x - r.left >> f.hs[c]);
  let context = block_context(g.contexts, c, kind, q.strengths[square], q.places[square]);
  let guess = expected(r.counts, place).min(64);
  let base = r.base;
  let cur = entropy.read_in(s, data, codes, base + (if guess < 8 { guess } else { 4 + guess / 2 }) * g.contexts.count + context);
  let count = cur.v;
  if count < 0 || count > 63 * wide * tall || cur.bad {
    return (w, 0, r, entropy.spoiled(cur));
  }
  let at = r.at + c * r.gap;
  let order = h.orders[39 * r.pass + 3 * CLASS[kind] + c];
  let shift = f.shifts[r.pass];
  r = Group { ...r, counts: marked(r.counts, place, wide, tall, count + wide * tall - 1 >> log) };
  if count == 0 {
    return (w, 0, r, cur);
  }
  let numbers = w.coefficients;
  w = Work { ...w, coefficients: [] };
  let (next, places, e) = read_coefficients(numbers, cur, data, codes, order, at, log, base + g.contexts.count * 37 + 458 * context, count, shift);
  (Work { ...w, coefficients: next }, places, r, e)
}

// Reads one pass of group `n`. The last pass makes the samples.
pub function read_group(own w: Work, own s: entropy.In, data: [u8], p: header.Picture, f: header.Frame, z: header.Sizes, g: Global, q: Squares, h: High, n: i32, pass: i32): (Work, entropy.In) {
  let cur = entropy.bits(s, data, entropy.ceil_log2(h.sets));
  if cur.v >= h.sets {
    return (w, entropy.spoiled(cur));
  }
  let left = n % z.columns * 32;
  let top = n / z.columns * 32;
  let many = f.passes > 1;
  let r = Group { left: left, top: top, base: cur.v * contexts_of(g.contexts), pass: pass, at: 0, gap: 65536, many: many, counts: __alloc_i32(3072) };
  cur = entropy.start(cur, data, h.codes[pass], 0);
  let u = scales(f, g, p.opsin);
  for y in top..(top + 32).min(q.down) {
    for x in left..(left + 32).min(q.across) {
      let kind = q.kinds[y * q.across + x] - 1;
      if kind >= 0 {
        let (drawn, next, e) = read_block(w, cur, data, f, g, q, h, r, u, x, y);
        w = drawn;
        r = next;
        cur = e;
      }
    }
    if entropy.failed(cur) {
      return (w, entropy.spoiled(cur));
    }
  }
  (w, entropy.finished(cur))
}

function read_block(own w: Work, own s: entropy.In, data: [u8], f: header.Frame, g: Global, q: Squares, h: High, own r: Group, u: Scales, x: i32, y: i32): (Work, Group, entropy.In) {
  if s.bad {
    return (w, r, s);
  }
  let kind = q.kinds[y * q.across + x] - 1;
  let size = 64 * transform.WIDE[kind] * transform.TALL[kind];
  let cur = s;
  // More than one pass can write to a block, so all of it can have numbers.
  let seen: i32[] = if r.many { [size - 1, size - 1, size - 1] } else { [0, 0, 0] };
  if !r.many {
    r = Group { ...r, gap: size };
  }
  for c in [1, 0, 2] {
    if !has_channel(f, c, x, y) {
      continue;
    }
    let (next, places, more, e) = read_channel(w, cur, data, f, g, q, h, r, c, x, y);
    w = next;
    r = more;
    cur = e;
    if cur.bad {
      return (w, r, cur);
    }
    seen = seen.with(c, seen[c] | places);
  }
  if r.pass == f.passes - 1 {
    w = draw(w, f, q, g, h, u, x, y, r.at, r.gap, seen);
  }
  let at = if r.many { r.at + size } else { 0 };
  (w, Group { ...r, at: at }, cur)
}
```
