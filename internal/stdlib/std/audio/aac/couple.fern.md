# AAC coupling-channel elements

This module reads a coupling-channel element and gives its contribution to the channels that it targets.
A dependent element adds its spectrum to each target before or after temporal noise shaping of the target.
An independent element adds its time signal to each target after synthesis.
The first gain list of an element has the gain 1. Each other list has a common gain or one gain for each band.
The order of targets and gain lists follows ISO/IEC 14496-3, 4.6.8.3, as the FFmpeg decoder applies it.

```fern
<<*>>=
// Coupling-channel elements of AAC-LC: their syntax, gains and targets.

import "std/audio/aac/bits";
import "std/audio/aac/ics";
import "std/audio/aac/tables";
import "std/audio/pcm";
import "std/f64";

// The points of a coupling: before temporal noise shaping, after it, and after synthesis.
pub const BEFORE_TNS: i32 = 0;

pub const AFTER_TNS: i32 = 1;

pub const AFTER_SYNTHESIS: i32 = 2;

// `select` holds cc_l and cc_r of a channel pair as cc_l * 2 + cc_r. It is 0 for a single channel.
pub struct Target { pair: boolean, tag: i32, select: i32 }

// `gains` holds one row for each gain list: one gain for each band, or one gain for an independent element.
pub struct Coupling { tag: i32, point: i32, targets: Target[], channel: ics.Channel, width: i32, gains: f32[] }

const SCALES: f32[] = [1.09050773266525765921f32, 1.18920711500272106672f32, 1.41421356237309504880f32, 2.0f32];

function gain(scale: f32, value: i32): f32 {
  return (scale as f64).pow(-(value as f64)) as f32;
}

function factor(input: [u8], reader: bits.Reader): Result[(bits.Reader, i32), pcm.AudioError] {
  let (next, value) = bits.huffman(input, reader, 0)?;
  return Ok((next, value - 60));
}

function targets(input: [u8], reader: bits.Reader): Result[(bits.Reader, Target[], i32), pcm.AudioError] {
  let (b1, count) = bits.read(input, reader, 3)?;
  reader = b1;
  let found: Target[] = [];
  let lists = 0;
  for _ in 0..count as i32 + 1 {
    let (b2, pair) = bits.read(input, reader, 1)?;
    let (b3, tag) = bits.read(input, b2, 4)?;
    reader = b3;
    let select = 0;
    if (pair != 0u32) {
      let (b4, value) = bits.read(input, reader, 2)?;
      reader = b4;
      select = value as i32;
    }
    lists += if (select == 3) { 2 } else { 1 };
    found = found.append(Target { pair: pair != 0u32, tag: tag as i32, select: select });
  }
  return Ok((reader, found, lists));
}

// The gains of one list for each band. A band of codebook 0 keeps the gain 0 and is not coupled.
// fern-lint: allow cyclomatic-complexity
function band_gains(input: [u8], reader: bits.Reader, books: [i32], first: boolean, signed: boolean, scale: f32, own gains: f32[]): Result[(bits.Reader, f32[]), pcm.AudioError] {
  let common = true;
  let total = 0;
  let current = 1.0f32;
  if (!first) {
    let (b1, flag) = bits.read(input, reader, 1)?;
    reader = b1;
    common = flag != 0u32;
    if (common) {
      let (b2, value) = factor(input, reader)?;
      reader = b2;
      current = gain(scale, value);
    }
  }
  for book in books {
    if (book == 0) {
      gains = gains.append(0.0f32);
      continue;
    }
    if (!common) {
      let (next, delta) = factor(input, reader)?;
      reader = next;
      if (delta != 0) {
        total += delta;
        let sign = if (signed && (total & 1) != 0) { -1.0f32 } else { 1.0f32 };
        let power = if (signed) { total >> 1 } else { total };
        current = gain(scale, power) * sign;
      }
    }
    gains = gains.append(current);
  }
  return Ok((reader, gains));
}

// Read a coupling-channel element after its identifier. The channel stream has its noise shaping applied.
pub function read(input: [u8], reader: bits.Reader, grid: tables.Grid, seed: u32): Result[(bits.Reader, Coupling, u32), pcm.AudioError] {
  let (b1, tag) = bits.read(input, reader, 4)?;
  let (b2, independent) = bits.read(input, b1, 1)?;
  let (b3, found, lists) = targets(input, b2)?;
  let (b4, domain) = bits.read(input, b3, 1)?;
  let (b5, signed) = bits.read(input, b4, 1)?;
  let (b6, scale_index) = bits.read(input, b5, 2)?;
  let (b7, decoded, next_seed) = ics.decode(input, b6, None, grid, seed, None, [])?;
  let channel = ics.shape(decoded, grid)?;
  let scale = SCALES[scale_index as i32];
  reader = b7;
  let gains: f32[] = [];
  let width = 1;
  if (independent != 0u32) {
    gains = gains.append(1.0f32);
    for _ in 1..lists {
      let (next, value) = factor(input, reader)?;
      reader = next;
      gains = gains.append(gain(scale, value));
    }
  } else {
    width = channel.books.len();
    for list in 0..lists {
      let (next, more) = band_gains(input, reader, channel.books, list == 0, signed != 0u32, scale, gains)?;
      reader = next;
      gains = more;
    }
  }
  let point = if (independent != 0u32) { AFTER_SYNTHESIS } else { domain as i32 };
  return Ok((reader, Coupling { tag: tag as i32, point: point, targets: found, channel: channel, width: width, gains: gains }, next_seed));
}

// The gain lists that couple to one channel of an element. Side 0 is the first channel and side 1 the second.
pub function lists(c: Coupling, pair: boolean, tag: i32, side: i32): i32[] {
  let found: i32[] = [];
  let index = 0;
  for t in c.targets {
    if (t.pair != pair || t.tag != tag) {
      index += if (t.select == 3) { 2 } else { 1 };
      continue;
    }
    if (t.select != 1) {
      if (side == 0) {
        found = found.append(index);
      }
      if (t.select != 0) {
        index += 1;
      }
    }
    if (t.select != 2) {
      if (side == 1 && pair) {
        found = found.append(index);
      }
      index += 1;
    }
  }
  return found;
}

// Add the spectrum of a dependent element, with the gains of one list, to a target spectrum.
// The bands and windows are those of the coupling channel.
pub function add_spectrum(own values: f32[], c: Coupling, list: i32, grid: tables.Grid): f32[] {
  let info = c.channel.info;
  let bands = tables.bands(grid, info.sequence == 2);
  let width = tables.window(grid, true);
  let source = c.channel.coefficients;
  for group in 0..info.groups.len() - 1 {
    for sfb in 0..info.max_sfb {
      let band = group * info.max_sfb + sfb;
      if (c.channel.books[band] == 0) {
        continue;
      }
      let g = c.gains[list * c.width + band];
      for window in info.groups[group]..info.groups[group + 1] {
        let start = window * width + tables.BANDS[bands.start + sfb];
        let end = window * width + tables.BANDS[bands.start + sfb + 1];
        for at in start..end {
          values = values.with(at, values[at] + g * source[at]);
        }
      }
    }
  }
  return values;
}

// Apply each dependent element of one point to one channel, in tag order.
pub function dependent(own values: f32[], couplings: [Coupling], point: i32, pair: boolean, tag: i32, side: i32, grid: tables.Grid): f32[] {
  for t in 0..16 {
    for c in couplings {
      if (c.tag == t && c.point == point) {
        for list in lists(c, pair, tag, side) {
          values = add_spectrum(values, c, list, grid);
        }
      }
    }
  }
  return values;
}
```
