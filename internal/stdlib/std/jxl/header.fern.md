# The headers of JPEG XL

This module reads the headers of a JPEG XL file: the size and the colors of the picture, the header of each frame, and the places of its sections. `std/jxl/decode` uses it.

## Model

`Picture` has the data that is the same for all frames. `Frame` has the header of one frame, and `Sizes` the sizes that come from it. A frame is a list of sections, and `Sections` has the start and the length of each one.

Most fields are a small number of bits, or a choice of four forms: a fixed value, or an offset plus a count of bits.

## Contracts

A header that this module cannot use sets `bad` in `In`. The caller must stop then.

A profile of colors in the file has a coding of its own. `read_profile` gives the bytes of the profile.

## Module assembly

```fern
<<*>>=
// The headers of JPEG XL.
import "core/cmp";
import "std/i32";
import "std/i64";
import "std/jxl/entropy";

<<fields>>

<<picture>>

<<colors>>

<<upsampling weights>>

<<profile>>

<<frame>>

<<sizes>>

<<permutations>>

<<sections>>
```

### `fields`

```fern
<<fields>>=
// A number of 16 bits with a binary point.
pub function half(own s: entropy.In, data: [u8]): (f32, entropy.In) {
  let r = entropy.bits(s, data, 16);
  let e = r.v >> 10 & 31;
  let m = r.v & 1023;
  let size = if e == 0 { m as f32 / 16777216.0f32 } else { (1024 + m) as f32 * ((1 << e) as f32) / 33554432.0f32 };
  let v = if r.v >= 32768 { 0.0f32 - size } else { size };
  (v, if e == 31 { entropy.spoiled(r) } else { r })
}

pub function halves(own s: entropy.In, data: [u8], n: i32): (f32[], entropy.In) {
  let cur = s;
  let out: f32[] = [];
  for _ in 0..n {
    let (v, r) = half(cur, data);
    cur = r;
    out = out.append(v);
  }
  (out, cur)
}

// A number of up to 64 bits. The low 32 bits go to `v`.
function long(own s: entropy.In, data: [u8]): entropy.In {
  let r = entropy.bits(s, data, 2);
  match r.v {
    0 => r,
    1 => added(r, data, 4, 1),
    2 => added(r, data, 8, 17),
    _ => longer(r, data),
  }
}

function added(own s: entropy.In, data: [u8], n: i32, offset: i32): entropy.In {
  let r = entropy.bits(s, data, n);
  entropy.In { ...r, v: r.v + offset }
}

function longer(own s: entropy.In, data: [u8]): entropy.In {
  let cur = entropy.bits(s, data, 12);
  let v = cur.v as i64;
  let shift = 12;
  loop {
    cur = entropy.bits(cur, data, 1);
    if cur.v == 0 {
      break;
    }
    cur = entropy.bits(cur, data, if shift == 60 { 4 } else { 8 });
    v |= cur.v as i64 << shift as i64;
    if shift == 60 {
      break;
    }
    shift += 8;
  }
  entropy.In { ...cur, v: v as i32, bad: cur.bad || v >> 32i64 != 0i64 }
}

function choose(own s: entropy.In, data: [u8]): entropy.In {
  entropy.choice(s, data, [0, 1, 2, 18], [0, 0, 4, 6])
}

// Fields of later versions, which the decoder must skip.
function extensions(own s: entropy.In, data: [u8]): entropy.In {
  let r = long(s, data);
  let mask = r.v;
  let cur = r;
  let total = 0i64;
  while mask != 0 {
    cur = long(cur, data);
    total += cur.v as i64;
    mask &= mask - 1;
  }
  if total > 1000000i64 || cur.bad {
    return entropy.spoiled(cur);
  }
  for _ in 0..total as i32 {
    cur = entropy.bits(cur, data, 1);
  }
  cur
}
```

### `picture`

`exponent` is 0 for samples that are integers. `turn` is the orientation of EXIF, from 1 to 8.

```fern
<<picture>>=
pub struct Samples { bits: i32, exponent: i32 }

// `kind` is 0 for alpha, 2 for a spot color and 4 for black. `shift` is the
// binary logarithm of how much smaller the channel is.
pub struct Extra { kind: i32, samples: Samples, shift: i32, premultiplied: bool, spot: f32[] }

pub struct Picture {
  w: i32,
  h: i32,
  turn: i32,
  preview_w: i32,
  preview_h: i32,
  animated: bool,
  timecodes: bool,
  samples: Samples,
  extras: Extra[],
  xyb: bool,
  colors: Colors,
  nits: f32,
  opsin: Opsin,
  double: f32[],
  fourfold: f32[],
  eightfold: f32[],
}

// The number of the alpha channel, or -1.
pub function (p: Picture) alpha(): i32 {
  for i in 0..p.extras.len() {
    if p.extras[i].kind == 0 {
      return i;
    }
  }
  -1
}

function wide_of(ratio: i32, h: i32): i32 {
  let top: i32[] = [1, 12, 4, 3, 16, 5, 2];
  let bottom: i32[] = [1, 10, 3, 2, 9, 4, 1];
  (h as i64 * (top[ratio - 1] as i64) / (bottom[ratio - 1] as i64)).min(2147483647i64) as i32
}

function read_size(own s: entropy.In, data: [u8]): (i32, i32, entropy.In) {
  let r = entropy.bits(s, data, 1);
  let small = r.v == 1;
  let y = side(r, data, small);
  let h = y.v;
  let k = entropy.bits(y, data, 3);
  let ratio = k.v;
  if ratio > 0 {
    return (wide_of(ratio, h), h, k);
  }
  let x = side(k, data, small);
  (x.v, h, x)
}

function side(own s: entropy.In, data: [u8], small: bool): entropy.In {
  if small {
    let r = entropy.bits(s, data, 5);
    return entropy.In { ...r, v: 8 * r.v + 8 };
  }
  entropy.choice(s, data, [1, 1, 1, 1], [9, 13, 18, 30])
}

function preview_side(own s: entropy.In, data: [u8], eighth: bool): entropy.In {
  if eighth {
    let r = entropy.choice(s, data, [16, 32, 1, 33], [0, 0, 5, 9]);
    return entropy.In { ...r, v: 8 * r.v };
  }
  entropy.choice(s, data, [1, 65, 321, 1345], [6, 8, 10, 12])
}

function read_preview(own s: entropy.In, data: [u8]): (i32, i32, entropy.In) {
  let r = entropy.bits(s, data, 1);
  let eighth = r.v == 1;
  let y = preview_side(r, data, eighth);
  let h = y.v;
  let k = entropy.bits(y, data, 3);
  let ratio = k.v;
  if ratio > 0 {
    return (wide_of(ratio, h), h, k);
  }
  let x = preview_side(k, data, eighth);
  (x.v, h, x)
}

// Skips the clock of an animation. `v` is 1 when frames have time codes.
function skip_clock(own s: entropy.In, data: [u8]): entropy.In {
  let a = entropy.choice(s, data, [100, 1000, 1, 1], [0, 0, 10, 30]);
  let b = entropy.choice(a, data, [1, 1001, 1, 1], [0, 0, 8, 10]);
  let c = entropy.choice(b, data, [0, 0, 0, 0], [0, 3, 16, 32]);
  entropy.bits(c, data, 1)
}

function read_samples(own s: entropy.In, data: [u8]): (Samples, entropy.In) {
  let r = entropy.bits(s, data, 1);
  if r.v == 0 {
    let b = entropy.choice(r, data, [8, 10, 12, 1], [0, 0, 0, 6]);
    return (Samples { bits: b.v, exponent: 0 }, if b.v > 31 { entropy.spoiled(b) } else { b });
  }
  let b = entropy.choice(r, data, [32, 16, 24, 1], [0, 0, 0, 6]);
  let bits = b.v;
  let e = entropy.bits(b, data, 4);
  let exponent = e.v + 1;
  let mantissa = bits - exponent - 1;
  let good = exponent >= 2 && exponent <= 8 && mantissa >= 2 && mantissa <= 23;
  (Samples { bits: bits, exponent: exponent }, if good { e } else { entropy.spoiled(e) })
}

function read_extra(own s: entropy.In, data: [u8]): (Extra, entropy.In) {
  let r = entropy.bits(s, data, 1);
  if r.v == 1 {
    return (Extra { kind: 0, samples: Samples { bits: 8, exponent: 0 }, shift: 0, premultiplied: false, spot: [] }, r);
  }
  let k = choose(r, data);
  let kind = k.v;
  let (samples, d) = read_samples(k, data);
  let sh = entropy.choice(d, data, [0, 3, 4, 1], [0, 0, 0, 3]);
  let shift = sh.v;
  let cur = skip_name(sh, data);
  let premultiplied = false;
  let spot: f32[] = [];
  if kind == 0 {
    cur = entropy.bits(cur, data, 1);
    premultiplied = cur.v == 1;
  } else if kind == 2 {
    let (v, e) = halves(cur, data, 4);
    spot = v;
    cur = e;
  } else if kind == 5 {
    cur = entropy.choice(cur, data, [1, 0, 3, 19], [0, 2, 4, 8]);
  }
  return (Extra { kind: kind, samples: samples, shift: shift, premultiplied: premultiplied, spot: spot }, if shift > 3 || kind >= 7 && kind <= 15 { entropy.spoiled(cur) } else { cur });
}

function skip_name(own s: entropy.In, data: [u8]): entropy.In {
  let r = entropy.choice(s, data, [0, 0, 16, 48], [0, 4, 5, 10]);
  let n = r.v;
  let cur = r;
  for _ in 0..n {
    cur = entropy.bits(cur, data, 8);
  }
  cur
}

struct More { turn: i32, preview_w: i32, preview_h: i32, animated: bool, timecodes: bool }

function read_more(own s: entropy.In, data: [u8]): (More, entropy.In) {
  let t = entropy.bits(s, data, 3);
  let turn = t.v + 1;
  let i = entropy.bits(t, data, 1);
  let own_size = i.v == 1;
  let (_, _, j) = if own_size { read_size(i, data) } else { (0, 0, i) };
  let p = entropy.bits(j, data, 1);
  let preview = p.v == 1;
  let (preview_w, preview_h, after) = if preview { read_preview(p, data) } else { (0, 0, p) };
  let q = entropy.bits(after, data, 1);
  let animated = q.v == 1;
  let e = if animated { skip_clock(q, data) } else { entropy.In { ...q, v: 0 } };
  (More { turn: turn, preview_w: preview_w, preview_h: preview_h, animated: animated, timecodes: e.v == 1 }, e)
}

// The brightness of white in candelas for each square meter.
function read_tones(own s: entropy.In, data: [u8]): (f32, entropy.In) {
  let d = entropy.bits(s, data, 1);
  if d.v == 1 {
    return (255.0f32, d);
  }
  let (nits, r) = half(d, data);
  let (_, m) = half(r, data);
  let (_, e) = half(entropy.bits(m, data, 1), data);
  (nits, if nits > 0.0f32 { e } else { entropy.spoiled(e) })
}

function plain_picture(w: i32, h: i32): Picture {
  Picture {
    w: w, h: h, turn: 1, preview_w: 0, preview_h: 0, animated: false, timecodes: false,
    samples: Samples { bits: 8, exponent: 0 }, extras: [], xyb: true, colors: srgb(), nits: 255.0f32,
    opsin: default_opsin(), double: DOUBLE, fourfold: FOURFOLD, eightfold: EIGHTFOLD,
  }
}

// The picture from the size to the end of its description.
function read_description(own s: entropy.In, data: [u8], own p: Picture): (Picture, entropy.In) {
  let d = entropy.bits(s, data, 1);
  if d.v == 1 {
    return (p, d);
  }
  let x = entropy.bits(d, data, 1);
  let more = x.v == 1;
  let (m, r) = if more { read_more(x, data) } else { (More { turn: 1, preview_w: 0, preview_h: 0, animated: false, timecodes: false }, x) };
  let (samples, b) = read_samples(r, data);
  let n = entropy.choice(entropy.bits(b, data, 1), data, [0, 1, 2, 1], [0, 0, 4, 12]);
  let count = n.v;
  let cur = n;
  let extras: Extra[] = [];
  for _ in 0..count {
    let (extra, e) = read_extra(cur, data);
    cur = e;
    if entropy.failed(cur) {
      return (p, entropy.spoiled(cur));
    }
    extras = extras.append(extra);
  }
  cur = entropy.bits(cur, data, 1);
  let xyb = cur.v == 1;
  let (colors, c) = read_colors(cur, data);
  let (nits, t) = if more { read_tones(c, data) } else { (255.0f32, c) };
  let e = extensions(t, data);
  (Picture { ...p, turn: m.turn, preview_w: m.preview_w, preview_h: m.preview_h, animated: m.animated, timecodes: m.timecodes, samples: samples, extras: extras, xyb: xyb, colors: colors, nits: nits }, e)
}

function read_weights(own s: entropy.In, data: [u8], own p: Picture): (Picture, entropy.In) {
  let d = entropy.bits(s, data, 1);
  if d.v == 1 {
    return (p, d);
  }
  let (opsin, o) = if p.xyb { read_opsin(d, data) } else { (default_opsin(), d) };
  let m = entropy.bits(o, data, 3);
  let mask = m.v;
  let (two, a) = if (mask & 1) != 0 { halves(m, data, 15) } else { (DOUBLE, m) };
  let (four, b) = if (mask & 2) != 0 { halves(a, data, 55) } else { (FOURFOLD, a) };
  let (eight, c) = if (mask & 4) != 0 { halves(b, data, 210) } else { (EIGHTFOLD, b) };
  (Picture { ...p, opsin: opsin, double: two, fourfold: four, eightfold: eight }, c)
}

// The size of the picture. The place is the byte after the signature.
pub function read_dimensions(own s: entropy.In, data: [u8]): (i32, i32, entropy.In) {
  read_size(s, data)
}

// The picture and the bytes of its profile, up to the first frame.
pub function read_picture(own s: entropy.In, data: [u8]): (Picture, u8[], entropy.In) {
  let (w, h, z) = read_size(s, data);
  let (p, r) = read_description(z, data, plain_picture(w, h));
  let (all, t) = read_weights(r, data, p);
  let (profile, e) = if all.colors.profile { read_profile(t, data) } else { (__alloc_u8(0), t) };
  (all, profile, entropy.aligned(e, data))
}
```

### `colors`

`space` is 0 for red, green and blue, 1 for gray and 2 for XYB. `points` has the place of white, red, green and blue in the chromaticity diagram. `gamma` is 0 when `transfer` selects the curve.

```fern
<<colors>>=
pub struct Colors { profile: bool, space: i32, points: f64[], transfer: i32, gamma: f64 }

pub const SRGB_CURVE: i32 = 13;

pub function srgb(): Colors {
  Colors { profile: false, space: 0, points: [0.3127, 0.329, 0.639998686, 0.330010138, 0.300003784, 0.600003357, 0.150002046, 0.059997204], transfer: SRGB_CURVE, gamma: 0.0 }
}

function read_point(own s: entropy.In, data: [u8]): (f64, f64, entropy.In) {
  let x = entropy.choice(s, data, [0, 524288, 1048576, 2097152], [19, 19, 20, 21]);
  let a = entropy.signed(x.v) as f64 / 1000000.0;
  let y = entropy.choice(x, data, [0, 524288, 1048576, 2097152], [19, 19, 20, 21]);
  (a, entropy.signed(y.v) as f64 / 1000000.0, y)
}

function read_white(own s: entropy.In, data: [u8]): (f64[], entropy.In) {
  let r = choose(s, data);
  match r.v {
    1 => ([0.3127, 0.329], r),
    2 => {
      let (x, y, e) = read_point(r, data);
      ([x, y], e)
    },
    10 => ([1.0 / 3.0, 1.0 / 3.0], r),
    11 => ([0.314, 0.351], r),
    _ => ([0.3127, 0.329], entropy.spoiled(r)),
  }
}

function read_primaries(own s: entropy.In, data: [u8]): (f64[], entropy.In) {
  let r = choose(s, data);
  match r.v {
    1 => ([0.639998686, 0.330010138, 0.300003784, 0.600003357, 0.150002046, 0.059997204], r),
    2 => {
      let (rx, ry, a) = read_point(r, data);
      let (gx, gy, b) = read_point(a, data);
      let (bx, by, e) = read_point(b, data);
      ([rx, ry, gx, gy, bx, by], e)
    },
    9 => ([0.708, 0.292, 0.17, 0.797, 0.131, 0.046], r),
    11 => ([0.68, 0.32, 0.265, 0.69, 0.15, 0.06], r),
    _ => ([], entropy.spoiled(r)),
  }
}

// Bit `k` is for curve `k`: 1, 8, 13, 16, 17 and 18.
const KNOWN_CURVES: i32 = 467202;

function read_curve(own s: entropy.In, data: [u8]): (i32, f64, entropy.In) {
  let r = entropy.bits(s, data, 1);
  if r.v == 1 {
    let g = entropy.bits(r, data, 24);
    let gamma = g.v as f64 / 10000000.0;
    return (0, gamma, if gamma > 1.0 || gamma < 0.0001220703125 { entropy.spoiled(g) } else { g });
  }
  let t = choose(r, data);
  let good = t.v < 19 && (KNOWN_CURVES >> t.v & 1) == 1;
  (t.v, 0.0, if good { t } else { entropy.spoiled(t) })
}

function read_colors(own s: entropy.In, data: [u8]): (Colors, entropy.In) {
  let d = entropy.bits(s, data, 1);
  if d.v == 1 {
    return (srgb(), d);
  }
  let p = entropy.bits(d, data, 1);
  let profile = p.v == 1;
  let k = choose(p, data);
  let space = k.v;
  if profile || space > 2 {
    return (Colors { ...srgb(), profile: profile, space: space }, if space > 3 || !profile { entropy.spoiled(k) } else { k });
  }
  if space == 2 {
    return (Colors { ...srgb(), space: 2, transfer: 0, gamma: 1.0 / 3.0 }, entropy.choice(k, data, [0, 1, 2, 18], [0, 0, 4, 6]));
  }
  let (white, w) = read_white(k, data);
  let (primaries, r) = if space == 0 { read_primaries(w, data) } else { ([0.64, 0.33, 0.3, 0.6, 0.15, 0.06], w) };
  let (transfer, gamma, t) = read_curve(r, data);
  let e = choose(t, data);
  let points = white;
  for v in primaries {
    points = points.append(v);
  }
  (Colors { profile: false, space: space, points: points, transfer: transfer, gamma: gamma }, if e.v > 3 { entropy.spoiled(e) } else { e })
}

// The change from XYB to red, green and blue: a matrix, the value to take
// from each number, and what to add to small coefficients.
pub struct Opsin { matrix: f32[], bias: f32[], quant: f32[] }

function default_opsin(): Opsin {
  Opsin {
    matrix: [11.031566901960783f32, -9.866943921568629f32, -0.16462299647058826f32, -3.254147380392157f32, 4.418770392156863f32, -0.16462299647058826f32, -3.6588512862745097f32, 2.7129230470588235f32, 1.9459282392156863f32],
    bias: [-0.0037930732552754493f32, -0.0037930732552754493f32, -0.0037930732552754493f32],
    quant: [0.94534993f32, 0.9299455f32, 0.9500649f32, 0.145f32],
  }
}

function read_opsin(own s: entropy.In, data: [u8]): (Opsin, entropy.In) {
  let d = entropy.bits(s, data, 1);
  if d.v == 1 {
    return (default_opsin(), d);
  }
  let (matrix, a) = halves(d, data, 9);
  let (bias, b) = halves(a, data, 3);
  let (quant, c) = halves(b, data, 4);
  (Opsin { matrix: matrix, bias: bias, quant: quant }, c)
}
```

### `upsampling weights`

Each table has one half of a symmetric matrix of weights, row by row.

```fern
<<upsampling weights>>=
const DOUBLE: f32[] = [
  -0.017162f32, -0.03452303f32, -0.04022174f32, -0.02921014f32, -0.00624645f32, 0.14111091f32, 0.28896755f32, 0.00278718f32, -0.01610267f32, 0.5666155f32,
  0.03777607f32, -0.01986694f32, -0.03144731f32, -0.01185068f32, -0.00213539f32,
];

const FOURFOLD: f32[] = [
  -0.02419067f32, -0.03491987f32, -0.03693351f32, -0.03094285f32, -0.00529785f32, -0.01663432f32, -0.03556863f32, -0.03888905f32, -0.0351685f32, -0.00989469f32,
  0.23651958f32, 0.33392945f32, -0.01073543f32, -0.01313181f32, -0.03556694f32, 0.13048175f32, 0.40103025f32, 0.0395115f32, -0.02077584f32, 0.46914198f32,
  -0.0020927f32, -0.01484589f32, -0.04064806f32, 0.1894253f32, 0.56279892f32, 0.066744f32, -0.02335494f32, -0.03551682f32, -0.0075483f32, -0.02267919f32,
  -0.02363578f32, 0.00315804f32, -0.03399098f32, -0.01359519f32, -0.00091653f32, -0.00335467f32, -0.01163294f32, -0.01610294f32, -0.00974088f32, -0.00191622f32,
  -0.01095446f32, -0.03198464f32, -0.04455121f32, -0.0279979f32, -0.00645912f32, 0.06390599f32, 0.22963888f32, 0.00630981f32, -0.01897349f32, 0.67537268f32,
  0.08483369f32, -0.02534994f32, -0.02205197f32, -0.01667999f32, -0.00384443f32,
];

const EIGHTFOLD: f32[] = [
  -0.02928613f32, -0.03706353f32, -0.03783812f32, -0.03324558f32, -0.00447632f32, -0.02519406f32, -0.03752601f32, -0.03901508f32, -0.03663285f32, -0.00646649f32,
  -0.02066407f32, -0.03838633f32, -0.04002101f32, -0.03900035f32, -0.00901973f32, -0.01626393f32, -0.03954148f32, -0.0404662f32, -0.03979621f32, -0.01224485f32,
  0.29895328f32, 0.35757708f32, -0.02447552f32, -0.01081748f32, -0.04314594f32, 0.23903219f32, 0.41119301f32, -0.00573046f32, -0.01450239f32, -0.04246845f32,
  0.17567618f32, 0.45220643f32, 0.02287757f32, -0.01936783f32, -0.03583255f32, 0.11572472f32, 0.47416733f32, 0.0628444f32, -0.02685066f32, 0.4272005f32,
  -0.02248939f32, -0.01155273f32, -0.04562755f32, 0.28689496f32, 0.49093869f32, -0.00007891f32, -0.01545926f32, -0.04562659f32, 0.2123892f32, 0.53980934f32,
  0.03369474f32, -0.02070211f32, -0.03866988f32, 0.1422955f32, 0.56593398f32, 0.08045181f32, -0.02888298f32, -0.03680918f32, -0.00542229f32, -0.02920477f32,
  -0.02788574f32, -0.0211818f32, -0.03942402f32, -0.00775547f32, -0.02433614f32, -0.03193943f32, -0.02030828f32, -0.04044014f32, -0.01074016f32, -0.01930822f32,
  -0.03620399f32, -0.01974125f32, -0.03919545f32, -0.01456093f32, -0.00045072f32, -0.0036011f32, -0.01020207f32, -0.01231907f32, -0.00638988f32, -0.00071592f32,
  -0.00279122f32, -0.00957115f32, -0.01288327f32, -0.00730937f32, -0.00107783f32, -0.00210156f32, -0.00890705f32, -0.01317668f32, -0.00813895f32, -0.00153491f32,
  -0.02128481f32, -0.04173044f32, -0.04831487f32, -0.0329319f32, -0.0052526f32, -0.01720322f32, -0.04052736f32, -0.05045706f32, -0.03607317f32, -0.0073803f32,
  -0.01341764f32, -0.03965629f32, -0.05151616f32, -0.03814886f32, -0.01005819f32, 0.18968273f32, 0.33063684f32, -0.01300105f32, -0.0137295f32, -0.04017465f32,
  0.13727832f32, 0.36402234f32, 0.0102789f32, -0.01832107f32, -0.03365072f32, 0.08734506f32, 0.38194295f32, 0.04338228f32, -0.02525993f32, 0.56408126f32,
  0.00458352f32, -0.01648227f32, -0.04887868f32, 0.24585519f32, 0.62026135f32, 0.04314807f32, -0.02213737f32, -0.04158014f32, 0.16637289f32, 0.65027023f32,
  0.09621636f32, -0.03101388f32, -0.04082742f32, -0.00904519f32, -0.02790922f32, -0.02117818f32, 0.00798662f32, -0.03995711f32, -0.01243427f32, -0.02231705f32,
  -0.02946266f32, 0.00992055f32, -0.03600283f32, -0.0168492f32, -0.00111684f32, -0.00411204f32, -0.0129713f32, -0.01723725f32, -0.01022545f32, -0.00165306f32,
  -0.0031311f32, -0.01218016f32, -0.01763266f32, -0.0112562f32, -0.00231663f32, -0.01374149f32, -0.0379762f32, -0.05142937f32, -0.03117307f32, -0.00581914f32,
  -0.01064003f32, -0.03608089f32, -0.05272168f32, -0.0337567f32, -0.00795586f32, 0.09628104f32, 0.27129991f32, -0.00353779f32, -0.01734151f32, -0.03153981f32,
  0.0568623f32, 0.28500998f32, 0.02230594f32, -0.02374955f32, 0.68214326f32, 0.05018048f32, -0.02320852f32, -0.04383616f32, 0.18459474f32, 0.71517975f32,
  0.10805613f32, -0.03263677f32, -0.03637639f32, -0.01394373f32, -0.02511203f32, -0.01728636f32, 0.05407331f32, -0.02867568f32, -0.01893131f32, -0.00240854f32,
  -0.00446511f32, -0.01636187f32, -0.02377053f32, -0.01522848f32, -0.00333334f32, -0.00819975f32, -0.02964169f32, -0.04499287f32, -0.0274535f32, -0.00612408f32,
  0.02727416f32, 0.194466f32, 0.00159832f32, -0.02232473f32, 0.74982506f32, 0.1145262f32, -0.03348048f32, -0.01605681f32, -0.02070339f32, -0.00458223f32,
];
```

### `profile`

The bytes of an ICC profile have a coding of their own. A context from the two bytes before it selects the code for each byte. The bytes are then a list of commands and the data for them.

```fern
<<profile>>=
function letter(b: i32): bool {
  (b | 32) >= 97 && (b | 32) <= 122
}

function digit(b: i32): bool {
  b >= 48 && b <= 57 || b == 46 || b == 44
}

function kind_of_last(b: i32): i32 {
  if letter(b) {
    return 0;
  }
  if digit(b) {
    return 1;
  }
  if b < 16 {
    return if b < 2 { 2 + b } else { 4 };
  }
  if b == 255 { 6 } else if b > 240 { 5 } else { 7 }
}

function kind_before(b: i32): i32 {
  if letter(b) { 0 } else if digit(b) { 1 } else if b < 16 { 2 } else if b > 240 { 3 } else { 4 }
}

const MOST_PROFILE: i32 = 4194304;

function read_profile(own s: entropy.In, data: [u8]): (u8[], entropy.In) {
  let r = long(s, data);
  let size = r.v;
  if size < 1 || size > MOST_PROFILE {
    return (__alloc_u8(0), entropy.spoiled(r));
  }
  let (c, e) = entropy.codes(r, data, 41, true);
  if entropy.failed(e) {
    return (__alloc_u8(0), entropy.spoiled(e));
  }
  let cur = entropy.start(e, data, c, 0);
  let out = __alloc_u8(size);
  let last = 0;
  let before = 0;
  for i in 0..size {
    cur = entropy.read_in(cur, data, c, if i > 128 { 1 + kind_of_last(last) + 8 * kind_before(before) } else { 0 });
    out = out.with(i, cur.v as u8);
    before = last;
    last = cur.v & 255;
    if (i & 255) == 0 && entropy.failed(cur) {
      return (__alloc_u8(0), entropy.spoiled(cur));
    }
  }
  match rebuilt(out) {
    Some(profile) => (profile, entropy.finished(cur)),
    None => (__alloc_u8(0), entropy.spoiled(cur)),
  }
}

// The place in the commands and in the data, and the last number.
struct Two { at: i32, data: i32, v: i32 }

function number(enc: [u8], at: i32): (i32, i32) {
  let v = 0;
  let shift = 0;
  let i = at;
  while i < enc.len() && shift < 28 {
    let b = enc[i] as i32;
    v |= (b & 127) << shift;
    i += 1;
    if b < 128 {
      return (v, i);
    }
    shift += 7;
  }
  (-1, i)
}

function put32(own out: u8[], v: i32): u8[] {
  out.append((v >> 24) as u8).append((v >> 16) as u8).append((v >> 8) as u8).append(v as u8)
}

function first_guess(size: i32): u8[] {
  let h = __alloc_u8(128);
  h = h.with(0, (size >> 24) as u8).with(1, (size >> 16) as u8).with(2, (size >> 8) as u8).with(3, size as u8).with(8, 4u8);
  let names = "mntrRGB XYZ ";
  for i in 0..12 {
    h = h.with(12 + i, names[i]);
  }
  let acsp = "acsp";
  for i in 0..4 {
    h = h.with(36 + i, acsp[i]);
  }
  h.with(70, 246u8).with(71, 214u8).with(73, 1u8).with(78, 211u8).with(79, 45u8)
}

function filled(own h: u8[], from: i32, name: string): u8[] {
  for i in 0..name.len() {
    h = h.with(from + i, name[i]);
  }
  h
}

// The guess for byte `i` of the header, from the bytes before it.
function guess_at(own h: u8[], out: [u8], i: i32): u8[] {
  if i == 8 {
    return h.with(80, out[4]).with(81, out[5]).with(82, out[6]).with(83, out[7]);
  }
  if i == 41 {
    return if out[40] == 65u8 { filled(h, 41, "PPL") } else if out[40] == 77u8 { filled(h, 41, "SFT") } else { h };
  }
  if i == 42 && out[40] == 83u8 {
    return if out[41] == 71u8 { filled(h, 42, "I ") } else if out[41] == 85u8 { filled(h, 42, "NW") } else { h };
  }
  h
}

const TAGS: string = "cprtwtptbkptrXYZgXYZbXYZkXYZrTRCgTRCbTRCkTRCchaddescchrmdmnddmddlumi";

const TYPES: string = "XYZ desctextmlucparacurvsf32gbd ";

// Name `k` of a list, as a number of four bytes.
function name_at(list: string, k: i32): i32 {
  big(list.as_bytes(), 4 * k, 4)
}

function put_entry(own out: u8[], name: i32, start: i32, size: i32): u8[] {
  put32(put32(put32(out, name), start), size)
}

// The tags for a white point, a black point, a brightness and a primary
// color have 20 bytes.
function has_fixed_size(name: i32): bool {
  for k in 1..7 {
    if name == name_at(TAGS, k) {
      return true;
    }
  }
  name == name_at(TAGS, 16)
}

// The list of the tags. Gives the output and the places after the list.
// The two entries that come with the first one for code 2 and code 3.
function put_more(own out: u8[], code: i32, start: i32, size: i32): u8[] {
  match code {
    2 => put_entry(put_entry(out, name_at(TAGS, 8), start, size), name_at(TAGS, 9), start, size),
    3 => put_entry(put_entry(out, name_at(TAGS, 4), start + size, size), name_at(TAGS, 5), start + 2 * size, size),
    _ => out,
  }
}

function tag_list(enc: [u8], ends: i32, own out: u8[], from: Two): Option[(u8[], Two)] {
  let (count, next) = number(enc, from.at);
  if count < 0 || next > ends {
    return None;
  }
  let p = Two { ...from, at: next };
  if count == 0 {
    return Some((out, p));
  }
  out = put32(out, count - 1);
  let start = 128 + 12 * (count - 1);
  let size = 0;
  while p.at < ends {
    let command = enc[p.at] as i32;
    p = Two { ...p, at: p.at + 1 };
    let code = command & 63;
    if code == 0 {
      break;
    }
    let Some((name, q)) = tag_name(enc, code, p) else {
      return None;
    };
    let Some((a, b, e)) = tag_place(enc, command, q, start + size, if has_fixed_size(name) { 20 } else { size }) else {
      return None;
    };
    start = a;
    size = b;
    p = e;
    out = put_more(put_entry(out, name, start, size), code, start, size);
  }
  Some((out, p))
}

function tag_name(enc: [u8], code: i32, p: Two): Option[(i32, Two)] {
  match code {
    1 => if p.data + 4 > enc.len() { None } else { Some((big(enc, p.data, 4), Two { ...p, data: p.data + 4 })) },
    2 => Some((name_at(TAGS, 7), p)),
    3 => Some((name_at(TAGS, 3), p)),
    _ => if code - 4 >= TAGS.len() / 4 { None } else { Some((name_at(TAGS, code - 4), p)) },
  }
}

function tag_place(enc: [u8], command: i32, p: Two, start: i32, size: i32): Option[(i32, i32, Two)] {
  let at = p.at;
  let a = start;
  let n = size;
  if (command & 64) != 0 {
    let (v, next) = number(enc, at);
    a = v;
    at = next;
  }
  if (command & 128) != 0 {
    let (v, next) = number(enc, at);
    n = v;
    at = next;
  }
  if a < 0 || n < 0 || at > enc.len() { None } else { Some((a, n, Two { ...p, at: at })) }
}

function big(out: [u8], at: i32, n: i32): i32 {
  let v = 0;
  for i in 0..n {
    v = v << 8 | out[at + i] as i32;
  }
  v
}

// Byte `i` of a list of numbers of `width` bytes, from the numbers before.
function predicted(out: [u8], from: i32, i: i32, stride: i32, width: i32, order: i32): i32 {
  let p = from + (i & ~(width - 1));
  let a = big(out, p - stride, width);
  let v = if order == 0 { a } else if order == 1 { 2 * a - big(out, p - 2 * stride, width) } else { 3 * a - 3 * big(out, p - 2 * stride, width) + big(out, p - 3 * stride, width) };
  v >> 8 * (width - 1 - (i & width - 1)) & 255
}

// The `n` bytes at `at`, which are in rows of `width`: first the first byte of
// each number, then the second one.
function unshuffled(enc: [u8], at: i32, n: i32, width: i32): u8[] {
  let step = (n + width - 1) / width;
  let out = __alloc_u8(n);
  let from = 0;
  let first = 0;
  for i in 0..n {
    out = out.with(i, enc[at + from]);
    from += step;
    if from >= n {
      first += 1;
      from = first;
    }
  }
  out
}

// How a list of numbers is in the data. `order` is -1 when the numbers are
// not relative to the ones before them. The data goes on at `at`.
struct Plan { width: i32, order: i32, stride: i32, at: i32 }

function plan(enc: [u8], at: i32, size: i32): Option[Plan] {
  if at >= enc.len() {
    return None;
  }
  let flags = enc[at] as i32;
  let width = (flags & 3) + 1;
  let order = flags >> 2 & 3;
  let (stride, next) = if (flags & 16) != 0 { number(enc, at + 1) } else { (width, at + 1) };
  if width == 3 || order == 3 || stride < width || size - 1 >> 2 < stride {
    return None;
  }
  Some(Plan { width: width, order: order, stride: stride, at: next })
}

function lists(enc: [u8], own out: u8[], p: Two, command: i32): Option[(u8[], Two)] {
  let plain = Plan { width: if command < 3 { command } else { 4 }, order: -1, stride: 0, at: p.at };
  let Some(l) = if command == 4 { plan(enc, p.at, out.len()) } else { Some(plain) } else {
    return None;
  };
  let (n, next) = number(enc, l.at);
  if n < 0 || n > enc.len() - p.data || out.len() > MOST_PROFILE {
    return None;
  }
  let from = out.len();
  let bytes = unshuffled(enc, p.data, n, l.width);
  for i in 0..n {
    let v = bytes[i] as i32;
    let g = if l.order < 0 { 0 } else { predicted(out, from, i, l.stride, l.width, l.order) };
    out = out.append((v + g) as u8);
  }
  Some((out, Two { ...p, at: next, data: p.data + n }))
}

function one_command(enc: [u8], own out: u8[], p: Two, command: i32): Option[(u8[], Two)] {
  if command >= 1 && command <= 4 {
    return lists(enc, out, p, command);
  }
  if command == 10 {
    if p.data + 12 > enc.len() {
      return None;
    }
    out = put32(put32(out, name_at(TYPES, 0)), 0);
    for i in 0..12 {
      out = out.append(enc[p.data + i]);
    }
    return Some((out, Two { ...p, data: p.data + 12 }));
  }
  if command < 16 || command > 23 {
    return None;
  }
  Some((put32(put32(out, name_at(TYPES, command - 16)), 0), p))
}

// The first `n` bytes of a profile, which are the difference from a guess.
function first_bytes(enc: [u8], at: i32, size: i32, n: i32): u8[] {
  let guess = first_guess(size);
  let out: u8[] = [];
  for i in 0..n {
    guess = guess_at(guess, out, i);
    out = out.append((enc[at + i] as i32 + guess[i] as i32) as u8);
  }
  out
}

function rebuilt(enc: [u8]): Option[u8[]] {
  let (size, a) = number(enc, 0);
  let (commands, b) = number(enc, a);
  let ends = b + commands;
  let n = size.min(128);
  if size < 0 || size > MOST_PROFILE || commands < 0 || ends + n > enc.len() {
    return None;
  }
  let out = first_bytes(enc, ends, size, n);
  if size <= 128 {
    return Some(out);
  }
  let Some((tagged, p)) = tag_list(enc, ends, out, Two { at: b, data: ends + n, v: 0 }) else {
    return None;
  };
  out = tagged;
  while p.at < ends {
    let Some((more, next)) = one_command(enc, out, Two { ...p, at: p.at + 1 }, enc[p.at] as i32) else {
      return None;
    };
    out = more;
    p = next;
  }
  if out.len() == size { Some(out) } else { None }
}
```

### `frame`

`kind` is 0 for a frame that is part of the picture, and 1 for the low frequencies of a later frame. It is 2 for a frame that others use, and 3 for a frame of a picture that is not complete.

```fern
<<frame>>=
// `mode` is 0 to replace, 1 to add, 2 to blend, 3 to add with alpha and 4 to
// multiply. `source` is the number of the frame below.
pub struct Blend { mode: i32, alpha: i32, clamp: bool, source: i32 }

pub struct Filter {
  smooth: bool,
  smoothing: f32[],
  edges: i32,
  sharp: f32[],
  scale: f32[],
  quant: f32,
  first: f32,
  last: f32,
  border: f32,
  sigma: f32,
}

pub struct Frame {
  kind: i32,
  modular: bool,
  flags: i32,
  ycc: bool,
  hs: i32[],
  vs: i32[],
  up: i32,
  extra_up: i32[],
  group: i32,
  x_scale: i32,
  b_scale: i32,
  passes: i32,
  shifts: i32[],
  shrink: i32[],
  ends: i32[],
  level: i32,
  x: i32,
  y: i32,
  w: i32,
  h: i32,
  partial: bool,
  blend: Blend,
  extra_blends: Blend[],
  duration: i32,
  last: bool,
  slot: i32,
  early: bool,
  filter: Filter,
}

pub const NOISE: i32 = 1;

pub const PATCHES: i32 = 2;

pub const SPLINES: i32 = 16;

pub const LOW_FRAME: i32 = 32;

pub const NO_SMOOTHING: i32 = 128;

const REPLACE: Blend = Blend { mode: 0, alpha: 0, clamp: false, source: 0 };

pub function default_filter(): Filter {
  Filter {
    smooth: true,
    smoothing: [0.115169525f32, 0.061248592f32, 0.115169525f32, 0.061248592f32, 0.115169525f32, 0.061248592f32],
    edges: 2,
    sharp: [0.0f32, 1.0f32 / 7.0f32, 2.0f32 / 7.0f32, 3.0f32 / 7.0f32, 4.0f32 / 7.0f32, 5.0f32 / 7.0f32, 6.0f32 / 7.0f32, 1.0f32],
    scale: [40.0f32, 5.0f32, 3.5f32],
    quant: 0.46f32,
    first: 0.9f32,
    last: 6.5f32,
    border: 0.6666667f32,
    sigma: 1.0f32,
  }
}

function plain_frame(p: Picture): Frame {
  let ups: i32[] = [];
  let blends: Blend[] = [];
  for e in p.extras {
    ups = ups.append(1 << e.shift);
    blends = blends.append(REPLACE);
  }
  Frame {
    kind: 0, modular: false, flags: 0, ycc: false, hs: [0, 0, 0], vs: [0, 0, 0], up: 1, extra_up: ups, group: 1,
    x_scale: 3, b_scale: 2, passes: 1, shifts: [0], shrink: [], ends: [], level: 0, x: 0, y: 0, w: p.w, h: p.h, partial: false,
    blend: REPLACE, extra_blends: blends, duration: 0, last: true, slot: 0, early: false, filter: default_filter(),
  }
}

function flag(own s: entropy.In, data: [u8]): (bool, entropy.In) {
  let r = entropy.bits(s, data, 1);
  (r.v == 1, r)
}

function read_edges(own s: entropy.In, data: [u8], modular: bool, own f: Filter): (Filter, entropy.In) {
  let cur = s;
  let custom = false;
  if !modular {
    cur = entropy.bits(cur, data, 1);
    custom = cur.v == 1;
    if custom {
      let (sharp, r) = halves(cur, data, 8);
      cur = r;
      f = Filter { ...f, sharp: sharp };
    }
  }
  cur = entropy.bits(cur, data, 1);
  custom = cur.v == 1;
  if custom {
    let (scale, r) = halves(cur, data, 5);
    cur = r;
    f = Filter { ...f, scale: scale };
  }
  cur = entropy.bits(cur, data, 1);
  custom = cur.v == 1;
  if custom {
    let (v, r) = halves(cur, data, if modular { 3 } else { 4 });
    cur = r;
    let at = v.len() - 3;
    f = Filter { ...f, quant: if modular { 0.46f32 } else { v[0] }, first: v[at], last: v[at + 1], border: v[at + 2] };
  }
  if modular {
    let (sigma, r) = half(cur, data);
    cur = if sigma < 0.00000001f32 { entropy.spoiled(r) } else { r };
    f = Filter { ...f, sigma: sigma };
  }
  (f, cur)
}

function read_filter(own s: entropy.In, data: [u8], modular: bool): (Filter, entropy.In) {
  let f = default_filter();
  let (plain, cur) = flag(s, data);
  if plain {
    return (f, cur);
  }
  let smooth = false;
  let custom = false;
  cur = entropy.bits(cur, data, 1);
  smooth = cur.v == 1;
  if smooth {
    cur = entropy.bits(cur, data, 1);
    custom = cur.v == 1;
    if custom {
      let (v, r) = halves(cur, data, 6);
      cur = r;
      f = Filter { ...f, smoothing: v };
    }
  }
  cur = entropy.bits(cur, data, 2);
  let edges = cur.v;
  f = Filter { ...f, smooth: smooth, edges: edges };
  if edges > 0 {
    let (more, r) = read_edges(cur, data, modular, f);
    f = more;
    cur = r;
  }
  (f, extensions(cur, data))
}

function read_blend(own s: entropy.In, data: [u8], extras: i32, partial: bool): (Blend, entropy.In) {
  let cur = entropy.choice(s, data, [0, 1, 2, 3], [0, 0, 0, 2]);
  let mode = cur.v;
  let mixed = extras > 0 && (mode == 2 || mode == 3);
  cur = if mixed { entropy.choice(cur, data, [0, 1, 2, 3], [0, 0, 0, 3]) } else { unread(cur) };
  let alpha = cur.v;
  let good = mode <= 4 && alpha < extras.max(1);
  cur = optional(cur, data, mixed || mode == 4, 1);
  let clamp = cur.v == 1;
  cur = optional(cur, data, mode != 0 || partial, 2);
  let source = cur.v;
  (Blend { mode: mode, alpha: alpha, clamp: clamp, source: source }, if good { cur } else { entropy.spoiled(cur) })
}

// A field of `n` bits, or zero when the file does not have it.
function optional(own s: entropy.In, data: [u8], given: bool, n: i32): entropy.In {
  if given { entropy.bits(s, data, n) } else { unread(s) }
}

// The zero of a field that the file does not have.
function unread(own s: entropy.In): entropy.In {
  entropy.In { ...s, v: 0 }
}

function read_passes(own s: entropy.In, data: [u8], own f: Frame): (Frame, entropy.In) {
  let cur = entropy.choice(s, data, [1, 2, 3, 4], [0, 0, 0, 3]);
  let passes = cur.v;
  if passes == 1 {
    return (f, cur);
  }
  cur = entropy.choice(cur, data, [0, 1, 2, 3], [0, 0, 0, 1]);
  let n = cur.v;
  let shifts: i32[] = [];
  let shrink: i32[] = [];
  let ends: i32[] = [];
  for _ in 1..passes {
    cur = entropy.bits(cur, data, 2);
    shifts = shifts.append(cur.v);
  }
  for _ in 0..n {
    cur = entropy.bits(cur, data, 2);
    shrink = shrink.append(1 << cur.v);
  }
  for _ in 0..n {
    cur = entropy.choice(cur, data, [0, 1, 2, 0], [0, 0, 0, 3]);
    ends = ends.append(cur.v);
  }
  let good = n <= passes && are_steps(shrink, ends, passes);
  (Frame { ...f, passes: passes, shifts: shifts.append(0), shrink: shrink, ends: ends }, if good { cur } else { entropy.spoiled(cur) })
}

// Each step must be larger than the one before it, and must end later.
function are_steps(shrink: [i32], ends: [i32], passes: i32): bool {
  for i in 0..ends.len() {
    if ends[i] >= passes || i > 0 && (shrink[i] >= shrink[i - 1] || ends[i] <= ends[i - 1]) {
      return false;
    }
  }
  true
}

// The size of each channel of Y, Cb and Cr.
function read_chroma(own s: entropy.In, data: [u8], own f: Frame): (Frame, entropy.In) {
  let cur = s;
  let across: i32[] = [];
  let down: i32[] = [];
  for _ in 0..3 {
    cur = entropy.bits(cur, data, 2);
    across = across.append(if cur.v == 1 || cur.v == 2 { 1 } else { 0 });
    down = down.append(if cur.v == 1 || cur.v == 3 { 1 } else { 0 });
  }
  let w = across[0].max(across[1]).max(across[2]);
  let h = down[0].max(down[1]).max(down[2]);
  (Frame { ...f, hs: [w - across[0], w - across[1], w - across[2]], vs: [h - down[0], h - down[1], h - down[2]] }, cur)
}

function read_ups(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  let cur = entropy.bits(s, data, 2);
  let up = 1 << cur.v;
  let ups: i32[] = [];
  let good = true;
  for e in p.extras {
    cur = entropy.bits(cur, data, 2);
    let v = 1 << cur.v + e.shift;
    good = good && v >= up && v <= 8;
    ups = ups.append(v);
  }
  (Frame { ...f, up: up, extra_up: ups }, if good { cur } else { entropy.spoiled(cur) })
}

function origin_part(own s: entropy.In, data: [u8]): entropy.In {
  entropy.choice(s, data, [0, 256, 2304, 18688], [8, 11, 14, 30])
}

function read_place(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  let (custom, cur) = flag(s, data);
  if !custom {
    return (f, cur);
  }
  let x = 0;
  let y = 0;
  if f.kind != 2 {
    cur = origin_part(cur, data);
    x = entropy.signed(cur.v);
    cur = origin_part(cur, data);
    y = entropy.signed(cur.v);
  }
  cur = origin_part(cur, data);
  let w = cur.v;
  cur = origin_part(cur, data);
  let h = cur.v;
  let partial = f.kind != 2 && (x > 0 || y > 0 || w as i64 + x as i64 < p.w as i64 || h as i64 + y as i64 < p.h as i64);
  (Frame { ...f, x: x, y: y, w: w, h: h, partial: partial }, if w < 1 || h < 1 { entropy.spoiled(cur) } else { cur })
}

// The blending, the time and the last flag of a frame of the picture.
function read_blends(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  let n = p.extras.len();
  let (blend, cur) = read_blend(s, data, n, f.partial);
  let extras: Blend[] = [];
  for _ in 0..n {
    let (b, r) = read_blend(cur, data, n, f.partial);
    cur = r;
    extras = extras.append(b);
  }
  let duration = 0;
  if p.animated {
    cur = entropy.choice(cur, data, [0, 1, 0, 0], [0, 0, 8, 32]);
    duration = cur.v;
    if p.timecodes {
      cur = entropy.bits(cur, data, 32);
    }
  }
  let last = false;
  cur = entropy.bits(cur, data, 1);
  last = cur.v == 1;
  (Frame { ...f, blend: blend, extra_blends: extras, duration: duration, last: last && f.kind == 0 }, cur)
}

// True when a later frame can use this one.
pub function (f: Frame) kept(): bool {
  !f.last && f.kind != 1 && (f.duration == 0 || f.slot != 0)
}

function read_slot(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  if f.kind == 1 {
    return (Frame { ...f, early: true }, s);
  }
  let cur = s;
  if !f.last {
    cur = entropy.bits(cur, data, 2);
    f = Frame { ...f, slot: cur.v };
  }
  let early = false;
  if f.kind == 2 {
    cur = entropy.bits(cur, data, 1);
    early = cur.v == 1;
    if !early && (f.w < p.w || f.h < p.h) {
      return (f, entropy.spoiled(cur));
    }
  } else if f.kept() && f.blend.mode == 0 && !f.partial {
    cur = entropy.bits(cur, data, 1);
    early = cur.v == 1;
  }
  return (Frame { ...f, early: early }, cur);
}

function read_scales(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  if f.modular {
    let r = entropy.bits(s, data, 2);
    return (Frame { ...f, group: r.v, x_scale: 2, b_scale: 2 }, r);
  }
  if !p.xyb {
    return (Frame { ...f, x_scale: 2, b_scale: 2 }, s);
  }
  let x = entropy.bits(s, data, 3);
  let a = x.v;
  let b = entropy.bits(x, data, 3);
  (Frame { ...f, x_scale: a, b_scale: b.v }, b)
}

// True when a color channel has fewer samples than the frame.
function (f: Frame) small_colors(): bool {
  f.hs[0] + f.hs[1] + f.hs[2] + f.vs[0] + f.vs[1] + f.vs[2] > 0
}

// Reads how the samples are in the file: the kind of code, the flags, the
// sizes of the channels and the passes.
function read_shape(own s: entropy.In, data: [u8], p: Picture, own f: Frame): (Frame, entropy.In) {
  let cur = entropy.bits(s, data, 1);
  let modular = cur.v == 1;
  cur = long(cur, data);
  let flags = cur.v;
  cur = if p.xyb { unread(cur) } else { entropy.bits(cur, data, 1) };
  f = Frame { ...f, modular: modular, flags: flags, ycc: cur.v == 1 };
  if (flags & LOW_FRAME) == 0 {
    let (next, r) = if f.ycc { read_chroma(cur, data, f) } else { (f, cur) };
    let (sized, e) = read_ups(r, data, p, next);
    f = sized;
    cur = e;
  }
  let (scaled, r) = read_scales(cur, data, p, f);
  if scaled.kind == 2 { (scaled, r) } else { read_passes(r, data, scaled) }
}

pub function read_frame(own s: entropy.In, data: [u8], p: Picture): (Frame, entropy.In) {
  let f = plain_frame(p);
  let (plain, cur) = flag(s, data);
  if plain {
    return (f, cur);
  }
  cur = entropy.bits(cur, data, 2);
  f = Frame { ...f, kind: cur.v };
  let (sized, more) = read_shape(cur, data, p, f);
  f = sized;
  cur = more;
  if f.kind == 1 {
    cur = entropy.bits(cur, data, 2);
    f = Frame { ...f, level: cur.v + 1 };
  } else {
    let (next, r) = read_place(cur, data, p, f);
    f = next;
    cur = r;
  }
  if f.kind == 0 || f.kind == 3 {
    let (next, r) = read_blends(cur, data, p, f);
    f = next;
    cur = r;
  } else {
    f = Frame { ...f, last: false };
  }
  let (slotted, k) = read_slot(cur, data, p, f);
  let (filter, e) = read_filter(skip_name(k, data), data, slotted.modular);
  if !slotted.modular && (slotted.flags & NO_SMOOTHING) == 0 && slotted.small_colors() {
    return (slotted, entropy.spoiled(e));
  }
  (Frame { ...slotted, filter: filter }, extensions(e, data))
}
```

### `sizes`

`side` is the width of a group, and a low group is 8 times wider. `across` and `down` count blocks of 8 samples.

```fern
<<sizes>>=
pub struct Sizes {
  w: i32,
  h: i32,
  full_w: i32,
  full_h: i32,
  side: i32,
  across: i32,
  down: i32,
  columns: i32,
  rows: i32,
  low_columns: i32,
  low_rows: i32,
}

pub function over(a: i32, b: i32): i32 {
  (a - 1) / b + 1
}

pub function (f: Frame) sizes(): Sizes {
  let k = 1 << 3 * f.level;
  let full_w = over(f.w, k);
  let full_h = over(f.h, k);
  let w = over(full_w, f.up);
  let h = over(full_h, f.up);
  let hs = f.hs[0].max(f.hs[1]).max(f.hs[2]);
  let vs = f.vs[0].max(f.vs[1]).max(f.vs[2]);
  let across = over(w, 8 << hs) << hs;
  let down = over(h, 8 << vs) << vs;
  let side = 128 << f.group;
  Sizes {
    w: w, h: h, full_w: full_w, full_h: full_h, side: side, across: across, down: down,
    columns: over(w, side), rows: over(h, side), low_columns: over(across, side), low_rows: over(down, side),
  }
}
```

### `permutations`

A permutation comes as a count and one number for each place: how many of the free numbers to pass over. A tree of counts finds the number in logarithmic time.

```fern
<<permutations>>=
pub function order_context(v: i32): i32 {
  if v == 0 { 0 } else { (32 - v.leading_zeros()).min(7) }
}

function placed(code: [i32], n: i32): i32[] {
  let log = entropy.ceil_log2(n);
  let size = 1 << log;
  let tree = __alloc_i32(size + 1);
  for i in 1..size + 1 {
    tree = tree.with(i, i & -i);
  }
  let out = __alloc_i32(n);
  for i in 0..n {
    let rank = code[i] + 1;
    let at = 0;
    let bit = size;
    while bit > 0 {
      if at + bit <= size && tree[at + bit] < rank {
        at += bit;
        rank -= tree[at];
      }
      bit >>= 1;
    }
    out = out.with(i, at);
    let k = at + 1;
    while k <= size {
      tree = tree.with(k, tree[k] - 1);
      k += k & -k;
    }
  }
  out
}

// A permutation of `n` numbers. The first `skip` numbers keep their places.
pub function read_order(own s: entropy.In, data: [u8], c: entropy.Codes, skip: i32, n: i32): (i32[], entropy.In) {
  let cur = entropy.read_in(s, data, c, order_context(n));
  let ends = cur.v;
  let code = __alloc_i32(n);
  if ends < 0 || ends > n - skip {
    return (code, entropy.spoiled(cur));
  }
  let last = 0;
  for i in skip..skip + ends {
    cur = entropy.read_in(cur, data, c, order_context(last));
    last = cur.v;
    if last < 0 || last >= n - i {
      return (code, entropy.spoiled(cur));
    }
    code = code.with(i, last);
  }
  (placed(code, n), cur)
}
```

### `sections`

A frame has one section when it has one group and one pass. If not, it has a global section, one section for each low group, a second global section, and one for each group of each pass.

```fern
<<sections>>=
pub struct Sections { start: i32[], size: i32[], ends: i32 }

pub function read_sections(own s: entropy.In, data: [u8], count: i32): (Sections, entropy.In) {
  let none = Sections { start: [], size: [], ends: 0 };
  let left = 8i64 * (s.end as i64) - entropy.place(s);
  if 12i64 * (count as i64) > left {
    return (none, entropy.spoiled(s));
  }
  let (moved, cur) = flag(s, data);
  let order: i32[] = [];
  if moved {
    let (c, r) = entropy.codes(cur, data, 8, true);
    if entropy.failed(r) {
      return (none, entropy.spoiled(r));
    }
    let (o, e) = read_order(entropy.start(r, data, c, 0), data, c, 0, count);
    order = o;
    cur = entropy.finished(e);
  }
  cur = entropy.aligned(cur, data);
  let size: i32[] = [];
  for _ in 0..count {
    cur = entropy.choice(cur, data, [0, 1024, 17408, 4211712], [10, 14, 22, 30]);
    size = size.append(cur.v);
  }
  cur = entropy.aligned(cur, data);
  if entropy.failed(cur) {
    return (none, entropy.spoiled(cur));
  }
  let at = (entropy.place(cur) >> 3i64) as i32;
  let start: i32[] = [];
  for n in size {
    start = start.append(at);
    if n > cur.end - at {
      return (none, entropy.spoiled(cur));
    }
    at += n;
  }
  if moved {
    let sorted: i32[] = [];
    let sizes: i32[] = [];
    for k in order {
      sorted = sorted.append(start[k]);
      sizes = sizes.append(size[k]);
    }
    return (Sections { start: sorted, size: sizes, ends: at }, cur);
  }
  (Sections { start: start, size: size, ends: at }, cur)
}
```
