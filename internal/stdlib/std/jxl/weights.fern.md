# The quantization weights of JPEG XL

This module makes the tables that multiply the coefficients of each kind of block. `std/jxl/blocks` uses them.

## Model

There are 17 tables, and each has one part for each channel. Blocks that differ only by a quarter turn have the same table.

A file can give each table in one of seven forms, or it can use the usual table. Most forms have a small number of bands: the weights at equal distances from the first coefficient. The other weights are between them.

## Contracts

`table` gives `None` when a weight is too large or too small. `read_codings` reads the forms from the file.

## Module assembly

```fern
<<*>>=
// The quantization weights of JPEG XL.
import "std/f32";
import "std/i32";
import "std/jxl/entropy";
import "std/jxl/header";
import "std/jxl/modular";

<<codings>>

<<usual codings>>

<<reading>>

<<bands>>

<<forms>>

<<table>>
```

### `codings`

```fern
<<codings>>=
// The height and the width of each table in blocks of 8 numbers.
const SHORT: i32[] = [1, 1, 1, 1, 2, 4, 1, 1, 2, 1, 1, 8, 4, 16, 8, 32, 16];

const LONG: i32[] = [1, 1, 1, 1, 2, 4, 2, 4, 4, 1, 1, 8, 8, 16, 16, 32, 32];

// The table of each kind of block.
pub const OF_KIND: i32[] = [0, 1, 2, 3, 4, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 10, 10, 11, 12, 12, 13, 14, 14, 15, 16, 16];

// `mode` is 0 for the usual table and 7 for a table of integers. `extra`,
// `bands` and `more` have the numbers of the three channels in turn.
pub struct Coding { mode: i32, extra: f32[], bands: f32[], more: f32[] }
```

### `usual codings`

```fern
<<usual codings>>=
// fern-lint: allow cyclomatic-complexity
function usual(index: i32): Coding {
  match index {
    0 => Coding { mode: 6, extra: [], bands: [3150.0f32, 0.0f32, -0.4f32, -0.4f32, -0.4f32, -2.0f32, 560.0f32, 0.0f32, -0.3f32, -0.3f32, -0.3f32, -0.3f32, 512.0f32, -2.0f32, -1.0f32, 0.0f32, -1.0f32, -2.0f32], more: [] },
    1 => Coding { mode: 1, extra: [280.0f32, 3160.0f32, 3160.0f32, 60.0f32, 864.0f32, 864.0f32, 18.0f32, 200.0f32, 200.0f32], bands: [], more: [] },
    2 => Coding { mode: 2, extra: [3840.0f32, 2560.0f32, 1280.0f32, 640.0f32, 480.0f32, 300.0f32, 960.0f32, 640.0f32, 320.0f32, 180.0f32, 140.0f32, 120.0f32, 640.0f32, 320.0f32, 128.0f32, 64.0f32, 32.0f32, 16.0f32], bands: [], more: [] },
    3 => Coding { mode: 3, extra: [1.0f32, 1.0f32, 1.0f32, 1.0f32, 1.0f32, 1.0f32], bands: [2200.0f32, 0.0f32, 0.0f32, 0.0f32, 392.0f32, 0.0f32, 0.0f32, 0.0f32, 112.0f32, -0.25f32, -0.25f32, -0.5f32], more: [] },
    4 => Coding { mode: 6, extra: [], bands: [8996.87257f32, -1.30007774f32, -0.494245298f32, -0.439093774f32, -0.635010183f32, -0.901772641f32, -1.61620992f32, 3191.48366f32, -0.674245821f32, -0.807458134f32, -0.449258375f32, -0.35865441f32, -0.313223891f32, -0.376150253f32, 1157.50408f32, -2.05314232f32, -1.4f32, -0.5068713f32, -0.427087306f32, -1.48568345f32, -4.92091429f32], more: [] },
    5 => Coding { mode: 6, extra: [], bands: [15718.4083f32, -1.025f32, -0.98f32, -0.9012f32, -0.4f32, -0.488193955f32, -0.421064f32, -0.27f32, 7305.76368f32, -0.804195821f32, -0.763303646f32, -0.5566038f32, -0.497853047f32, -0.436995927f32, -0.401808665f32, -0.273216831f32, 3803.53174f32, -3.06073358f32, -2.04132701f32, -2.02356502f32, -0.549538951f32, -0.4f32, -0.4f32, -0.3f32], more: [] },
    6 => Coding { mode: 6, extra: [], bands: [7240.77344f32, -0.7f32, -0.7f32, -0.2f32, -0.2f32, -0.2f32, -0.5f32, 1448.15469f32, -0.5f32, -0.5f32, -0.5f32, -0.2f32, -0.2f32, -0.2f32, 506.854141f32, -1.4f32, -0.2f32, -0.5f32, -0.5f32, -1.5f32, -3.6f32], more: [] },
    7 => Coding { mode: 6, extra: [], bands: [16283.2495f32, -1.78128453f32, -1.6309059f32, -1.0382179f32, -0.85f32, -0.7f32, -0.9f32, -1.23606386f32, 5089.15751f32, -0.320049391f32, -0.353628499f32, -0.3034f32, -0.61f32, -0.5f32, -0.5f32, -0.6f32, 3397.77603f32, -0.321327363f32, -0.345076192f32, -0.7034f32, -0.9f32, -1.0f32, -1.0f32, -1.17546056f32], more: [] },
    8 => Coding { mode: 6, extra: [], bands: [13844.9708f32, -0.971138f32, -0.658f32, -0.42026f32, -0.22712f32, -0.2206f32, -0.226f32, -0.6f32, 4798.96408f32, -0.61125309f32, -0.837707866f32, -0.790148621f32, -0.269272746f32, -0.382727695f32, -0.229242227f32, -0.207190988f32, 1807.23695f32, -1.2f32, -1.2f32, -0.7f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    9 => Coding { mode: 4, extra: [1.0f32, 1.0f32, 1.0f32], bands: [2198.05056f32, -0.96269623f32, -0.76194253f32, -0.655114067f32, 764.365525f32, -0.926302009f32, -0.96752296f32, -0.278452909f32, 527.107574f32, -1.45943858f32, -1.45008209f32, -1.58437225f32], more: [] },
    10 => Coding { mode: 5, extra: [3072.0f32, 3072.0f32, 256.0f32, 256.0f32, 256.0f32, 414.0f32, 0.0f32, 0.0f32, 0.0f32, 1024.0f32, 1024.0f32, 50.0f32, 50.0f32, 50.0f32, 58.0f32, 0.0f32, 0.0f32, 0.0f32, 384.0f32, 384.0f32, 12.0f32, 12.0f32, 12.0f32, 22.0f32, -0.25f32, -0.25f32, -0.25f32], bands: [2198.05056f32, -0.96269623f32, -0.76194253f32, -0.655114067f32, 764.365525f32, -0.926302009f32, -0.96752296f32, -0.278452909f32, 527.107574f32, -1.45943858f32, -1.45008209f32, -1.58437225f32], more: [2200.0f32, 0.0f32, 0.0f32, 0.0f32, 392.0f32, 0.0f32, 0.0f32, 0.0f32, 112.0f32, -0.25f32, -0.25f32, -0.5f32] },
    11 => Coding { mode: 6, extra: [], bands: [23966.1665f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 8380.19148f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 4493.02378f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    12 => Coding { mode: 6, extra: [], bands: [15358.898f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 5597.36052f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 2919.96162f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    13 => Coding { mode: 6, extra: [], bands: [47932.3331f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 16760.383f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 8986.04756f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    14 => Coding { mode: 6, extra: [], bands: [30717.7961f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 11194.721f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 5839.92324f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    15 => Coding { mode: 6, extra: [], bands: [95864.6661f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 33520.7659f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 17972.0951f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
    _ => Coding { mode: 6, extra: [], bands: [61435.5922f32, -1.025f32, -0.78f32, -0.65012f32, -0.190415741f32, -0.208193955f32, -0.421064f32, -0.327338455f32, 22389.4421f32, -0.304195821f32, -0.363303646f32, -0.3566038f32, -0.344307446f32, -0.336995927f32, -0.301808665f32, -0.273216831f32, 11679.8465f32, -1.2f32, -1.2f32, -0.8f32, -0.7f32, -0.7f32, -0.4f32, -0.5f32], more: [] },
  }
}

function not_given(): Coding {
  Coding { mode: 0, extra: [], bands: [], more: [] }
}
```

### `reading`

```fern
<<reading>>=
const LEAST: f32 = 0.00000001f32;

// Reads three rows of `n` numbers. The first `large` of each row have a unit
// of 64.
function read_rows(own s: entropy.In, data: [u8], n: i32, large: i32): (f32[], entropy.In) {
  let (v, r) = header.halves(s, data, 3 * n);
  for i in 0..3 * n {
    if i % n < large {
      v = v.with(i, v[i] * 64.0f32);
    }
  }
  (v, r)
}

function read_bands(own s: entropy.In, data: [u8]): (f32[], entropy.In) {
  let r = entropy.bits(s, data, 4);
  let n = r.v + 1;
  read_rows(r, data, n, 1)
}

function has_small(v: [f32]): bool {
  for x in v {
    if x.abs() < LEAST {
      return true;
    }
  }
  false
}

// The table of integers. The first number is the size of one step.
function read_integers(own s: entropy.In, data: [u8], index: i32, stream: i32, shared: modular.Shared): (Coding, entropy.In) {
  let (step, r) = header.half(s, data);
  let w = 8 * SHORT[index];
  let h = 8 * LONG[index];
  let (m, e) = modular.decode(modular.image([modular.plane(w, h, 0, 0), modular.plane(w, h, 0, 0), modular.plane(w, h, 0, 0)], 8), r, data, stream, 1 << 30, shared);
  if step < LEAST || e.bad {
    return (not_given(), entropy.spoiled(e));
  }
  let done = modular.undone(m);
  let out: f32[] = [];
  let good = true;
  for c in 0..3 {
    for v in done.list[c].px {
      good = good && v > 0;
      out = out.append(1.0f32 / (step * (v as f32)));
    }
  }
  (Coding { ...not_given(), mode: 7, extra: out }, if good { e } else { entropy.spoiled(e) })
}

function read_coding(own s: entropy.In, data: [u8], index: i32, stream: i32, shared: modular.Shared): (Coding, entropy.In) {
  let cur = entropy.bits(s, data, 3);
  let mode = cur.v;
  if mode == 0 {
    return (not_given(), cur);
  }
  if mode == 7 {
    return read_integers(cur, data, index, stream, shared);
  }
  if mode != 6 && SHORT[index] * LONG[index] != 1 {
    return (not_given(), entropy.spoiled(cur));
  }
  let counts: i32[] = [0, 3, 6, 2, 1, 9, 0];
  let large: i32[] = [0, 3, 6, 0, 0, 6, 0];
  let (extra, r) = read_rows(cur, data, counts[mode], large[mode]);
  if mode < 3 {
    return (Coding { ...not_given(), mode: mode, extra: extra }, if has_small(extra) { entropy.spoiled(r) } else { r });
  }
  let (bands, e) = read_bands(r, data);
  if mode != 5 {
    return (Coding { mode: mode, extra: extra, bands: bands, more: [] }, if has_small(extra) { entropy.spoiled(e) } else { e });
  }
  let (more, k) = read_bands(e, data);
  (Coding { mode: mode, extra: extra, bands: bands, more: more }, k)
}

// Reads the forms of the 17 tables. The tables of integers have the streams
// from `stream`.
pub function read_codings(own s: entropy.In, data: [u8], stream: i32, shared: modular.Shared): (Coding[], entropy.In) {
  let out: Coding[] = [];
  let cur = entropy.bits(s, data, 1);
  let all_usual = cur.v == 1;
  for i in 0..17 {
    if all_usual {
      out = out.append(not_given());
    } else {
      let (c, r) = read_coding(cur, data, i, stream + i, shared);
      out = out.append(c);
      cur = r;
      if entropy.failed(cur) {
        return (out, entropy.spoiled(cur));
      }
    }
  }
  (out, cur)
}
```

### `bands`

```fern
<<bands>>=
function growth(v: f32): f32 {
  if v > 0.0f32 { 1.0f32 + v } else { 1.0f32 / (1.0f32 - v) }
}

// The weights of row `c` of `coded`, from its first weight and the growth to
// each next weight. The result is empty when a weight is too small.
function weights_of(coded: [f32], c: i32, from: i32, n: i32): f32[] {
  let first = c * (coded.len() / 3) + from;
  let out = [coded[first]];
  for i in 1..n {
    out = out.append(out[i - 1] * growth(coded[first + i]));
  }
  for v in out {
    if !(v >= LEAST) {
      return [];
    }
  }
  out
}

function between(weights: [f32], at: f32): f32 {
  if weights.len() == 1 {
    return weights[0];
  }
  let i = (at as i32).min(weights.len() - 2);
  weights[i] * (weights[i + 1] / weights[i]).pow(at - i as f32)
}

// `rows` rows of `cols` weights for channel `c`.
function spread(bands: [f32], c: i32, rows: i32, cols: i32): f32[] {
  let n = bands.len() / 3;
  let weights = weights_of(bands, c, 0, n);
  if weights.len() == 0 {
    return [];
  }
  let scale = (n - 1) as f32 / 1.4142145f32;
  let out = __alloc_f32(rows * cols);
  for y in 0..rows {
    let dy = y as f32 * (scale / ((rows - 1) as f32));
    for x in 0..cols {
      let dx = x as f32 * (scale / ((cols - 1) as f32));
      out = out.with(y * cols + x, between(weights, (dx * dx + dy * dy).sqrt()));
    }
  }
  out
}
```

### `forms`

```fern
<<forms>>=
function direct_form(e: [f32], c: i32): f32[] {
  let out = __alloc_f32(64);
  for i in 0..64 {
    out = out.with(i, e[3 * c]);
  }
  out.with(1, e[3 * c + 1]).with(8, e[3 * c + 1]).with(9, e[3 * c + 2])
}

// Each square of the table has twice the side of the square before it.
function pairs_form(e: [f32], c: i32): f32[] {
  let out = __alloc_f32(64);
  for i in 0..64 {
    let x = i % 8;
    let y = i / 8;
    let far = x.max(y);
    let step = if far < 2 { 0 } else if far < 4 { 1 } else { 2 };
    let inside = x.min(y) >= (if step == 0 { 1 } else { 2 * step });
    out = out.with(i, e[6 * c + 2 * step + (if inside { 1 } else { 0 })]);
  }
  out
}

function quarters_form(g: Coding, c: i32): f32[] {
  let small = spread(g.bands, c, 4, 4);
  if small.len() == 0 {
    return [];
  }
  let out = __alloc_f32(64);
  for i in 0..64 {
    out = out.with(i, small[i / 16 * 4 + i % 8 / 2]);
  }
  let beside = g.extra[2 * c];
  out.with(1, out[1] / beside).with(8, out[8] / beside).with(9, out[9] / g.extra[2 * c + 1])
}

function halves_form(g: Coding, c: i32): f32[] {
  let small = spread(g.bands, c, 4, 8);
  if small.len() == 0 {
    return [];
  }
  let out = __alloc_f32(64);
  for i in 0..64 {
    out = out.with(i, small[i / 16 * 8 + i % 8]);
  }
  out.with(8, out[8] / g.extra[c])
}

// The distances of the 16 coefficients of the corner.
const DISTANCES: f32[] = [0.0f32, 0.0f32, 0.85177789f32, 5.37778437f32, 0.0f32, 0.0f32, 4.7347479f32, 5.44924538f32, 1.65982703f32, 4.0f32, 7.2757491f32, 10.4232276f32, 2.66293229f32, 7.63065778f32, 8.96238861f32, 12.971662f32];

function corner_form(g: Coding, c: i32): f32[] {
  let wide = spread(g.bands, c, 4, 8);
  let small = spread(g.more, c, 4, 4);
  let bands = weights_of(g.extra, c, 5, 4);
  if wide.len() == 0 || small.len() == 0 || bands.len() == 0 {
    return [];
  }
  let out = __alloc_f32(64);
  for i in 0..32 {
    out = out.with(i / 8 * 16 + 8 + i % 8, wide[i]);
  }
  for i in 0..16 {
    out = out.with(i / 4 * 16 + i % 4 * 2 + 1, small[i]);
    out = out.with(i / 4 * 16 + i % 4 * 2, between(bands, (DISTANCES[i] - 0.85177789f32).max(0.0f32) * 3.0f32 / 12.1198851f32));
  }
  let e = 9 * c;
  out.with(0, 1.0f32).with(8, g.extra[e]).with(1, g.extra[e + 1]).with(16, g.extra[e + 2]).with(2, g.extra[e + 3]).with(18, g.extra[e + 4])
}
```

### `table`

```fern
<<table>>=
function part(v: [f32], from: i32, n: i32): f32[] {
  let out = __alloc_f32(n);
  for i in 0..n {
    out = out.with(i, v[from + i]);
  }
  out
}

function form(g: Coding, index: i32, c: i32): f32[] {
  let size = 64 * SHORT[index] * LONG[index];
  match g.mode {
    1 => direct_form(g.extra, c),
    2 => pairs_form(g.extra, c),
    3 => quarters_form(g, c),
    4 => halves_form(g, c),
    5 => corner_form(g, c),
    6 => spread(g.bands, c, 8 * SHORT[index], 8 * LONG[index]),
    _ => part(g.extra, c * size, size),
  }
}

// The factors of table `index` for channel `c`.
pub function table(given: Coding, index: i32, c: i32): Option[f32[]] {
  let out = form(if given.mode == 0 { usual(index) } else { given }, index, c);
  if out.len() == 0 {
    return None;
  }
  for i in 0..out.len() {
    let v = out[i];
    if !(v >= LEAST && v < 100000000.0f32) {
      return None;
    }
    out = out.with(i, 1.0f32 / v);
  }
  Some(out)
}
```
