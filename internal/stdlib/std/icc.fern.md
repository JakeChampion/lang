# ICC profiles

This module reads an ICC profile and gives the sRGB colour of a colour of the profile. It reads the profiles that a display or a camera has: a matrix and a curve for each channel. It also makes such a profile from the numbers of a calibrated colour space of PDF.

## Model

A *profile* says what the numbers of a colour mean. The profiles that this module reads have one channel or three. Each channel has a *curve*, which gives the linear light for a level from 0 to 1. A profile with three channels also has a matrix. The matrix gives the colour in the *connection space* of ICC for the linear light of the three channels. The connection space is CIE XYZ with the white D50.

The module keeps one matrix for a profile: the matrix of the profile, and then the matrix from the connection space to the linear light of sRGB. The Bradford method changes a colour for the white of sRGB, which is D65. A colour of a profile with one channel is a gray: the red, the green and the blue have the light of its curve.

A curve is a power function with a linear part, or a list of samples. The power function has the seven numbers of the parametric curve of ICC with the most numbers: the result is `(a * x + b) ^ g + e` from the level `d`, and `c * x + f` below it. Each other parametric curve of ICC is that function with some numbers at 0 or 1. Between two samples, a curve of samples is linear.

A *table* is a profile in a form for bytes. It has the linear light of each of the 256 levels of each channel, and the sRGB level for each of 16385 steps of light.

## Contracts

- `parse` reads the header and the tags of a profile. It reads a profile with the colour space `RGB` or `GRAY` and the connection space `XYZ`. The profile must have the three colorant tags and the three curve tags, or the gray curve tag.
- `parse` gives `Unsupported` for each other colour space or connection space. It gives the same error for a profile with a table from the device to the connection space (an `A2B` or a `D2B` tag). A caller then uses the device colour.
- `parse` gives `NotProfile` for data of fewer than 132 bytes, and for data without the signature `acsp`. It gives `Truncated` for a tag that continues after the end of the data. It gives `BadTag` for a tag that is not there, or that is not valid.
- `parse` reads the curve types `curv` and `para`. A `curv` curve has no number, one number or samples. With no number, the light is the level. One number is a gamma.
- `channels_of` gives the count of the channels from the header only: 1, 3 or 4, or 0 for a different colour space.
- `calibrated` makes a profile from the white point, the gammas and the matrix of a `CalGray` or a `CalRGB` space of PDF. One gamma makes a profile with one channel. The result is `None` for a white point with no light, and for counts of numbers that are not valid.
- `light_of(white)` gives the matrix, in rows, from a CIE XYZ colour under the white `white` to the linear light of sRGB. The result is empty for a white point that the Bradford method cannot change.
- `Profile.linear` gives the linear light of the red, the green and the blue for the numbers of a colour. A light can be less than 0 or more than 1 for a colour that sRGB does not have. `Profile.srgb` gives the sRGB levels from 0 to 255, with each such light at its limit.
- A number of a colour that is less than 0, more than 1, or not a number, is 0 or 1.
- `Profile.is_srgb` is true when the colours of the profile are the colours of sRGB within about 1 level. A caller can then use the numbers of a colour with no change.
- `Table.rgb(src, count)` gives 3 bytes for each of the `count` colours of `src`, which has one byte for each channel. A level is within 1 of the level that `Profile.srgb` gives. `src` must have `count` colours.
- The module does not apply a rendering intent, and it does not read the black point of a profile.

## Executable example

```fern test name=std-icc-example
import "std/icc";
import "std/option";

function main(): i32 {
  // A space with the primaries of sRGB, the white D65 and a gamma of 2.2.
  let white = [0.9505, 1.0, 1.089];
  let matrix = [0.4124, 0.2126, 0.0193, 0.3576, 0.7152, 0.1192, 0.1805, 0.0722, 0.9505];
  let Some(p) = icc.calibrated(white, [2.2, 2.2, 2.2], matrix) else {
    return 1;
  };
  let (r, g, b) = p.srgb([1.0, 1.0, 1.0]);
  if (r != 255 || g != 255 || b != 255) {
    return 2;
  }
  // The sRGB curve is near a gamma of 2.2, so a level stays near itself.
  let (mid, _, _) = p.srgb([0.5, 0.5, 0.5]);
  if (mid < 126 || mid > 130) {
    return 3;
  }
  let out = p.table().rgb([255u8, 0u8, 0u8], 1);
  return if (out[0] == 255u8 && out[1] == 0u8 && out[2] == 0u8) { 0 } else { 4 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads an ICC profile with a matrix and curves, and gives
// the sRGB colour of a colour of the profile.

import "core/cmp";
import "core/error";
import "std/f64";
import "std/i32";

<<the curves>>

<<the white point>>

<<the profile>>

<<the tags>>

<<the colours>>

<<the table>>
```

### `the curves`

The parametric curves of ICC have five types. The type 0 is a power function only. The types 1 and 2 are 0, or a constant, below the level where `a * x + b` is 0. The types 3 and 4 have a linear part below the level `d`. One struct has each of them.

```fern
<<the curves>>=
// The curve of a channel: the linear light for a level from 0 to 1. With
// two samples or more in `samples`, the curve is linear between them.
// Without them, the light is `(a * x + b) ^ g + e` from the level `d`,
// and `c * x + f` below it.
pub struct Curve { g: f64, a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, samples: f64[] }

// The curve that is a power function with the exponent `g`.
pub function gamma(g: f64): Curve {
  return Curve { g: g, a: 1.0, b: 0.0, c: 0.0, d: 0.0, e: 0.0, f: 0.0, samples: [] };
}

// The number `x`, or the nearest number from 0 to 1. The result is 0
// for a value that is not a number.
@inline
function held(x: f64): f64 {
  return if (x > 0.0) { x.min(1.0) } else { 0.0 };
}

// The linear light for the level `x`.
pub function (k: Curve) at(x: f64): f64 {
  let v = held(x);
  let n = k.samples.len();
  if (n > 1) {
    let pos = v * ((n - 1) as f64);
    let low = (pos as i32).min(n - 2);
    let part = pos - low as f64;
    return k.samples[low] * (1.0 - part) + k.samples[low + 1] * part;
  }
  if (v < k.d) {
    return held(k.c * v + k.f);
  }
  let base = k.a * v + k.b;
  return held((if (base > 0.0) { base.pow(k.g) } else { 0.0 }) + k.e);
}
```

### `the white point`

A profile gives its colours under the white D50, and sRGB has the white D65. The Bradford method changes a colour for a different white: it scales the three responses of the cones of the eye.

```fern
<<the white point>>=
// The Bradford matrix in rows. It gives the responses of the cones of
// the eye for a CIE XYZ colour.
const CONES: f64[] = [0.8951, 0.2664, -0.1614, -0.7502, 1.7135, 0.0367, 0.0389, -0.0685, 1.0296];

// The responses of the cones for the white of sRGB, which is D65.
const WHITE: f64[] = [0.9414285, 1.0404175, 1.0895327];

// A matrix in rows. It gives the linear light of sRGB for the responses
// of the cones.
const LIGHT: f64[] = [2.538044, -1.2932769, -0.0402366, -0.1460037, 1.1166483, -0.0223291, -0.0422986, -0.0716073, 1.0227527];

// The white of the connection space of ICC, which is D50.
const D50: f64[] = [0.9642, 1.0, 0.8249];

// The matrix in rows from a CIE XYZ colour under the white `white` to
// the linear light of sRGB. The result is empty for a white point that
// has no such change.
pub function light_of(white: [f64]): f64[] {
  if (white.len() < 3) {
    return [];
  }
  let seen: f64[] = [];
  for k in 0..3 {
    let cone = CONES[3 * k] * white[0] + CONES[3 * k + 1] * white[1] + CONES[3 * k + 2] * white[2];
    if (!(cone > 0.0) || !cone.is_finite()) {
      return [];
    }
    seen = seen.append(WHITE[k] / cone);
  }
  let out: f64[] = [];
  for at in 0..9 {
    let (i, j) = (at / 3, at % 3);
    let sum = 0.0;
    for k in 0..3 {
      sum += LIGHT[3 * i + k] * seen[k] * CONES[3 * k + j];
    }
    out = out.append(sum);
  }
  return out;
}

// The matrix `a` times the matrix `b`. Each is in rows.
function product(a: [f64], b: [f64]): f64[] {
  let out: f64[] = [];
  for at in 0..9 {
    let (i, j) = (at / 3, at % 3);
    out = out.append(a[3 * i] * b[j] + a[3 * i + 1] * b[3 + j] + a[3 * i + 2] * b[6 + j]);
  }
  return out;
}
```

### `the profile`

```fern
<<the profile>>=
pub enum IccError { NotProfile, Truncated, BadTag, Unsupported }

pub function (e: IccError) message(): string {
  match (e) {
    NotProfile => {
      return "icc: the data is not an ICC profile";
    },
    Truncated => {
      return "icc: the data ends early";
    },
    BadTag => {
      return "icc: a tag is not valid";
    },
    Unsupported => {
      return "icc: the module does not read a profile of this type";
    }
  }
}

pub function (e: IccError) to_string(): string {
  return e.message();
}

impl error.Error for IccError {}

impl cmp.Display for IccError {}

// A profile with `channels` channels: 1 or 3. `curves` has the curve of
// each channel. `light` is a matrix in rows, from the linear light of
// the three channels to the linear light of sRGB. It is empty for a
// profile with one channel.
pub struct Profile { channels: i32, curves: Curve[], light: f64[] }

// The profile of a calibrated space of PDF with the white point `white`.
// `gammas` has the exponent of each channel: one number for a `CalGray`
// space and three for a `CalRGB` space. `matrix` has the nine numbers of
// the `Matrix` entry of a `CalRGB` space.
pub function calibrated(white: [f64], gammas: [f64], matrix: [f64]): Option[Profile] {
  if (white.len() < 3 || !(white[1] > 0.0)) {
    return None;
  }
  let to_light = light_of([white[0] / white[1], 1.0, white[2] / white[1]]);
  if (to_light.len() == 0) {
    return None;
  }
  if (gammas.len() == 1) {
    return Some(Profile { channels: 1, curves: [gamma(gammas[0])], light: [] });
  }
  if (gammas.len() != 3 || matrix.len() != 9) {
    return None;
  }
  // The entry has the three parts of each channel in turn, so the rows
  // of the matrix are its columns.
  let rows: f64[] = [];
  for at in 0..9 {
    rows = rows.append(matrix[3 * (at % 3) + at / 3]);
  }
  return Some(Profile { channels: 3, curves: [gamma(gammas[0]), gamma(gammas[1]), gamma(gammas[2])], light: product(to_light, rows) });
}
```

### `the tags`

A profile has a header of 128 bytes, a count of tags, and a table with 12 bytes for each tag: the signature, the offset and the size of its data. Each number has its most significant byte first. A number with a fraction has 16 bits before the point and 16 bits after it.

```fern
<<the tags>>=
// The four bytes at `at` as a number. The caller makes sure that `data`
// has them.
@inline
function u32_at(data: [u8], at: i32): i64 {
  return data[at] as i64 << 24 | data[at + 1] as i64 << 16 | data[at + 2] as i64 << 8 | data[at + 3] as i64;
}

// The number with a sign and 16 bits of fraction at `at`.
@inline
function fraction_at(data: [u8], at: i32): f64 {
  let v = u32_at(data, at);
  return (if (v >= 0x80000000i64) { v - 0x100000000i64 } else { v }) as f64 / 65536.0;
}

// The signature `ACSP` of a profile, and the signatures of the colour
// spaces and of the tags that the module reads.
const ACSP: i64 = 0x61637370i64;

const RGB: i64 = 0x52474220i64;

const GRAY: i64 = 0x47524159i64;

const CMYK: i64 = 0x434d594bi64;

const XYZ: i64 = 0x58595a20i64;

const CURV: i64 = 0x63757276i64;

const PARA: i64 = 0x70617261i64;

// The tags of the red, the green and the blue colorant, and of their
// curves. The last tag is the curve of a gray profile.
const COLORANTS: i64[] = [0x7258595ai64, 0x6758595ai64, 0x6258595ai64];

const CURVES: i64[] = [0x72545243i64, 0x67545243i64, 0x62545243i64];

const GRAY_CURVE: i64 = 0x6b545243i64;

// The offset and the size of the data of a tag, or an offset of -1 for a
// tag that the profile does not have.
struct Tag { at: i32, size: i32 }

// The count of the tags of `data`, which has a header.
function tag_count(data: [u8]): Result[i32, IccError] {
  let count = u32_at(data, 128);
  if (132i64 + 12i64 * count > data.len() as i64) {
    return Err(Truncated);
  }
  return Ok(count as i32);
}

// The tag with the signature `sig` among the `count` tags of `data`.
function tag_of(data: [u8], count: i32, sig: i64): Result[Tag, IccError] {
  for k in 0..count {
    let row = 132 + 12 * k;
    if (u32_at(data, row) != sig) {
      continue;
    }
    let (at, size) = (u32_at(data, row + 4), u32_at(data, row + 8));
    if (at + size > data.len() as i64) {
      return Err(Truncated);
    }
    return Ok(Tag { at: at as i32, size: size as i32 });
  }
  return Ok(Tag { at: -1, size: 0 });
}

// Whether the profile has a table from the device to the connection
// space: a tag whose signature starts with `A2B` or `D2B`.
function has_table(data: [u8], count: i32): bool {
  for k in 0..count {
    let start = u32_at(data, 132 + 12 * k) >> 8;
    if (start == 0x413242i64 || start == 0x443242i64) {
      return true;
    }
  }
  return false;
}

// The parametric curve of the type `kind` with the numbers at `at`.
function parametric(data: [u8], at: i32, size: i32, kind: i32): Result[Curve, IccError] {
  let counts = [1, 3, 4, 5, 7];
  if (kind > 4 || size < 12 + 4 * counts[kind]) {
    return Err(BadTag);
  }
  let p: f64[] = [];
  for k in 0..counts[kind] {
    p = p.append(fraction_at(data, at + 12 + 4 * k));
  }
  if (kind == 0) {
    return Ok(gamma(p[0]));
  }
  if (kind < 3) {
    if (p[1] == 0.0) {
      return Err(BadTag);
    }
    let below = if (kind == 2) { p[3] } else { 0.0 };
    return Ok(Curve { g: p[0], a: p[1], b: p[2], c: 0.0, d: -p[2] / p[1], e: below, f: below, samples: [] });
  }
  let (e, f) = if (kind == 4) { (p[5], p[6]) } else { (0.0, 0.0) };
  return Ok(Curve { g: p[0], a: p[1], b: p[2], c: p[3], d: p[4], e: e, f: f, samples: [] });
}

// The curve of the tag `sig`.
function curve_of(data: [u8], count: i32, sig: i64): Result[Curve, IccError] {
  let t = tag_of(data, count, sig)?;
  if (t.at < 0 || t.size < 12) {
    return Err(BadTag);
  }
  let kind = u32_at(data, t.at);
  if (kind == PARA) {
    return parametric(data, t.at, t.size, (u32_at(data, t.at + 8) >> 16) as i32);
  }
  if (kind != CURV) {
    return Err(BadTag);
  }
  let n = u32_at(data, t.at + 8);
  if (12i64 + 2i64 * n > t.size as i64) {
    return Err(BadTag);
  }
  if (n == 0i64) {
    return Ok(gamma(1.0));
  }
  if (n == 1i64) {
    return Ok(gamma((data[t.at + 12] as i32 << 8 | data[t.at + 13] as i32) as f64 / 256.0));
  }
  let samples: f64[] = [];
  for k in 0..n as i32 {
    let at = t.at + 12 + 2 * k;
    samples = samples.append((data[at] as i32 << 8 | data[at + 1] as i32) as f64 / 65535.0);
  }
  return Ok(Curve { ...gamma(1.0), samples: samples });
}

// The count of the channels of the profile `data` from its header: 1, 3
// or 4, or 0 for a different colour space and for data with no header.
pub function channels_of(data: [u8]): i32 {
  if (data.len() < 132 || u32_at(data, 36) != ACSP) {
    return 0;
  }
  let space = u32_at(data, 16);
  if (space == GRAY) {
    return 1;
  }
  if (space == RGB) {
    return 3;
  }
  return if (space == CMYK) { 4 } else { 0 };
}

// The matrix in rows whose columns are the three colorants of `data`.
function colorants(data: [u8], count: i32): Result[f64[], IccError] {
  let out = [0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0];
  for k in 0..3 {
    let t = tag_of(data, count, COLORANTS[k])?;
    if (t.at < 0 || t.size < 20 || u32_at(data, t.at) != XYZ) {
      return Err(BadTag);
    }
    for row in 0..3 {
      out = out.with(3 * row + k, fraction_at(data, t.at + 8 + 4 * row));
    }
  }
  return Ok(out);
}

// The profile that the bytes `data` are.
pub function parse(data: [u8]): Result[Profile, IccError] {
  let channels = channels_of(data);
  if (data.len() < 132 || u32_at(data, 36) != ACSP) {
    return Err(NotProfile);
  }
  if (channels != 1 && channels != 3 || u32_at(data, 20) != XYZ) {
    return Err(Unsupported);
  }
  let count = tag_count(data)?;
  if (has_table(data, count)) {
    return Err(Unsupported);
  }
  if (channels == 1) {
    return Ok(Profile { channels: 1, curves: [curve_of(data, count, GRAY_CURVE)?], light: [] });
  }
  let curves: Curve[] = [];
  for k in 0..3 {
    curves = curves.append(curve_of(data, count, CURVES[k])?);
  }
  return Ok(Profile { channels: 3, curves: curves, light: product(light_of(D50), colorants(data, count)?) });
}
```

### `the colours`

```fern
<<the colours>>=
// The level from 0 to 255 of the sRGB colour for the linear light `x`.
pub function encoded(x: f64): i32 {
  if (!(x > 0.0031308)) {
    return if (x > 0.0) { (12.92 * x * 255.0 + 0.5) as i32 } else { 0 };
  }
  if (x >= 1.0) {
    return 255;
  }
  return ((1.055 * x.pow(1.0 / 2.4) - 0.055) * 255.0 + 0.5) as i32;
}

// The number `k` of `n`, or 0.
@inline
function part(n: [f64], k: i32): f64 {
  return if (k < n.len()) { n[k] } else { 0.0 };
}

// The linear light of the red, the green and the blue of sRGB for the
// numbers `n` of a colour.
pub function (p: Profile) linear(n: [f64]): (f64, f64, f64) {
  let a = p.curves[0].at(part(n, 0));
  if (p.channels == 1) {
    return (a, a, a);
  }
  let b = p.curves[1].at(part(n, 1));
  let c = p.curves[2].at(part(n, 2));
  let t = p.light;
  return (t[0] * a + t[1] * b + t[2] * c, t[3] * a + t[4] * b + t[5] * c, t[6] * a + t[7] * b + t[8] * c);
}

// The sRGB levels of the red, the green and the blue for the numbers `n`
// of a colour.
pub function (p: Profile) srgb(n: [f64]): (i32, i32, i32) {
  let (r, g, b) = p.linear(n);
  return (encoded(r), encoded(g), encoded(b));
}

// Whether the colours of `p` are the colours of sRGB within about 1
// level.
pub function (p: Profile) is_srgb(): bool {
  if (p.channels != 3) {
    return false;
  }
  for at in 0..9 {
    let want = if (at % 4 == 0) { 1.0 } else { 0.0 };
    if ((p.light[at] - want).abs() > 0.002) {
      return false;
    }
  }
  for k in 0..3 {
    for v in 0..256 {
      if ((encoded(p.curves[k].at(v as f64 / 255.0)) - v).abs() > 1) {
        return false;
      }
    }
  }
  return true;
}
```

### `the table`

A picture has many colours, and each is some bytes. A table has the light of each byte of each channel, so a colour needs no power function. The sRGB level of a light comes from a list with 16385 steps. Near black, one step is 0.2 of a level, so the level is within 1 of the exact level.

```fern
<<the table>>=
const STEPS: i32 = 16384;

// The level that `encoded` gives for each of the `STEPS + 1` steps of
// light. The levels do not decrease, thus the function looks only for
// the first step of each level. The inverse of the sRGB curve gives a
// step near it.
function levels_of(): u8[] {
  let levels = __alloc_u8(STEPS + 1);
  let from = 0;
  for v in 0..255 {
    let e = (v as f64 + 0.5) / 255.0;
    let light = if (e > 0.04045) { ((e + 0.055) / 1.055).pow(2.4) } else { e / 12.92 };
    let next = ((light * (STEPS as f64)) as i32).max(from).min(STEPS);
    while (next > from && encoded((next - 1) as f64 / (STEPS as f64)) > v) {
      next -= 1;
    }
    while (next <= STEPS && encoded(next as f64 / (STEPS as f64)) <= v) {
      next += 1;
    }
    for s in from..next {
      levels = levels.with(s, v as u8);
    }
    from = next;
  }
  for s in from..STEPS + 1 {
    levels = levels.with(s, 255u8);
  }
  return levels;
}

// A profile in a form for bytes. `linear` has the light of each of the
// 256 levels of each channel, times `STEPS`. `light` is the matrix of
// the profile. `levels` has the sRGB level of each step of light. For a
// profile with one channel, `gray` has the sRGB level of each level.
pub struct Table { channels: i32, linear: f64[], light: f64[], levels: u8[], gray: u8[] }

pub function (p: Profile) table(): Table {
  if (p.channels == 1) {
    let gray = __alloc_u8(256);
    for v in 0..256 {
      gray = gray.with(v, encoded(p.curves[0].at(v as f64 / 255.0)) as u8);
    }
    return Table { channels: 1, linear: [], light: [], levels: [], gray: gray };
  }
  let linear: f64[] = [];
  for k in 0..3 {
    for v in 0..256 {
      linear = linear.append(p.curves[k].at(v as f64 / 255.0) * (STEPS as f64));
    }
  }
  return Table { channels: 3, linear: linear, light: p.light, levels: levels_of(), gray: [] };
}

// The step of the light `x`, which is a count of steps.
@inline
function step_of(x: f64): i32 {
  if (!(x > 0.0)) {
    return 0;
  }
  return if (x >= 16384.0) { STEPS } else { (x + 0.5) as i32 };
}

// The red, the green and the blue of sRGB for each of the `count`
// colours of `src`, which has one byte for each channel.
pub function (t: Table) rgb(src: [u8], count: i32): u8[] {
  let out = __alloc_u8(3 * count);
  if (t.channels == 1) {
    for i in 0..count {
      let v = t.gray[src[i]];
      out = out.with(3 * i, v).with(3 * i + 1, v).with(3 * i + 2, v);
    }
    return out;
  }
  let (lin, m, levels) = (t.linear, t.light, t.levels);
  for i in 0..count {
    let a = lin[src[3 * i]];
    let b = lin[256 + src[3 * i + 1] as i32];
    let c = lin[512 + src[3 * i + 2] as i32];
    out = out.with(3 * i, levels[step_of(m[0] * a + m[1] * b + m[2] * c)]);
    out = out.with(3 * i + 1, levels[step_of(m[3] * a + m[4] * b + m[5] * c)]);
    out = out.with(3 * i + 2, levels[step_of(m[6] * a + m[7] * b + m[8] * c)]);
  }
  return out;
}
```
