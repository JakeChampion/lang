# Barcode scanner

This module finds the barcodes of `std/barcode` in a picture and reads them: EAN-13, EAN-8, UPC-A, UPC-E, Code 128 and Code 39.

## Model

`symbols(g)` takes a grey picture of `std/vision` and gives each symbol that it reads.

A `Symbol` has the `Reading` of `std/barcode` and four corners in the picture, so a caller can draw an outline. The corners are in the sequence top left, top right, bottom right and bottom left of the symbol. The top is the top of a symbol whose text reads from left to right. Two sides of the outline are along the first and the last bar. The outline has the ends of each line that read the symbol.

The scanner does these steps.

1. It draws lines across the picture in eight directions, 22.5 degrees apart. The lines of one direction are parallel.
2. It takes one pixel as a sample for each position along the main axis of a line.
3. It divides the samples into dark and light. The level for a sample is the middle of the darkest and the lightest sample near it. A part of the line with little contrast is light. The noise of the picture gives the limit of that contrast.
4. It makes the runs of the line. The end of a run is where the brightness crosses the level, between two samples.
5. It gives the runs to `barcode.line`, which reads each symbol in the two directions.
6. A line with 16 runs or more can read no symbol. The scanner then makes the runs again from the peaks and the valleys of the samples, and it reads them.
7. It puts together the lines that read one symbol.

## Contracts

- A module must be 2 pixels wide or more. The symbol can have any rotation. An upright symbol with no blur reads from 1.4 pixels.
- The symbol must be dark on a light background, with the quiet zone that `std/barcode` requires.
- A line must cross each bar of the symbol. Thus a symbol that is much longer than it is high reads only when a line of one of the eight directions is along it.
- The scanner gives a symbol only when two lines read the same kind and the same text. One line can read a symbol with much blur incorrectly, and the check digit of an EAN symbol does not find each such error.
- Two symbols with the same kind and the same text give two `Symbol` values. The exception is two such symbols of which one is above the other. They can give one `Symbol`.
- The outline has only the part of the symbol that the lines read. Thus the outline can be smaller than the bars. With no blur, the difference at the top or at the bottom is the distance between two lines at most.
- A line that does not decode gives nothing. The scanner gives no partial result and no error.

## Executable example

```fern test name=std-barcode-scan-example
import "std/barcode";
import "std/barcode/scan";
import "std/vision";

function main(): i32 {
  let Ok(widths) = barcode.encode(barcode.Kind.Code128, "Fern") else { return 1; };
  let bars = barcode.modules(widths);
  // Draw the symbol with 3 pixels for each module and a border of 40 pixels.
  let width = bars.len() * 3 + 80;
  let pixels = __alloc_u8(width * 120);
  for y in 0..120 {
    for x in 0..width {
      let dark = x >= 40 && x < width - 40 && y >= 20 && y < 100 && bars[(x - 40) / 3];
      pixels = pixels.with(y * width + x, (if (dark) { 20 } else { 230 }) as u8);
    }
  }
  let Some(picture) = vision.gray(width, 120, pixels) else { return 2; };
  let found = scan.symbols(picture);
  if (found.len() != 1) { return 3; }
  if (found[0].reading.text != "Fern") { return 4; }
  let (x, y) = found[0].corners[0];
  if ((x - 40.0).abs() > 1.0 || y < 20.0 || y > 40.0) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<levels>>

<<runs>>

<<lines>>

<<groups>>

<<symbols>>
```

### Introduction

```fern
<<introduction>>=
// Find the barcodes of std/barcode in a picture and read them.

import "std/array";
import "std/barcode";
import "std/f64";
import "std/i32";
import "std/option";
import "std/simd";
import "std/u8";
import "std/vision";
```

### Types

```fern
<<types>>=
// A symbol in a picture. `corners` has the top left, top right, bottom
// right and bottom left corner of the part of the symbol that the scanner
// read, as points of the picture.
pub struct Symbol { reading: barcode.Reading, corners: (f64, f64)[] }

// One line that read a symbol, from the point `from` to the point `to` in
// the direction of the text. `way` is the direction of the line, and `row`
// is the number of the line among the lines of that direction.
struct Hit { reading: barcode.Reading, from: (f64, f64), to: (f64, f64), way: i32, row: i32 }
```

### Levels

The samples of a line are in blocks of 32. A level comes from three blocks: one block and the two blocks adjacent to it. The level is the middle of the darkest and the lightest sample of those blocks. Thus the level follows a change of the light along the line. A wide bar does not fill all the samples that give a level.

The darkest sample of a block comes from 16 lanes. Each step puts the smaller of two lanes into one lane, so four steps put the smallest lane into lane 0.

```fern
<<levels>>=
const BLOCK: i32 = 32;

// The limits of the smallest difference between the darkest and the
// lightest sample that can be a bar and a space.
const LEAST_CONTRAST: i32 = 24;

const MOST_CONTRAST: i32 = 96;

// The smallest difference between the darkest and the lightest sample that
// can be a bar and a space in the picture `g`. It is 8 times the usual
// difference between two adjacent pixels, which is the median over a grid
// of 64 by 64 pixels. Thus the noise of a picture makes no bars.
pub function contrast(g: vision.Gray): i32 {
  let counts = __alloc_i32(256);
  let down = (g.height / 64).max(1);
  let across = (g.width / 64).max(1);
  let total = 0;
  let y = down / 2;
  while (y < g.height) {
    let x = across / 2;
    while (x + 1 < g.width) {
      let d = (g.pixels[y * g.width + x] as i32 - g.pixels[y * g.width + x + 1] as i32).abs();
      counts = counts.with(d, counts[d] + 1);
      total += 1;
      x += across;
    }
    y += down;
  }
  let median = 0;
  let below = counts[0];
  while (below * 2 < total) {
    median += 1;
    below += counts[median];
  }
  return (8 * median).max(LEAST_CONTRAST).min(MOST_CONTRAST);
}

// For each step: the lane that goes with each lane.
const FOLDS: u8[] = [
  8u8, 9u8, 10u8, 11u8, 12u8, 13u8, 14u8, 15u8, 0u8, 1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8,
  4u8, 5u8, 6u8, 7u8, 0u8, 1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 0u8, 1u8, 2u8, 3u8,
  2u8, 3u8, 0u8, 1u8, 2u8, 3u8, 0u8, 1u8, 2u8, 3u8, 0u8, 1u8, 2u8, 3u8, 0u8, 1u8,
  1u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 0u8,
];

// The darkest and the lightest sample of each block of `v`, one byte for
// each block. Each array has 15 more bytes than blocks.
function ranges(v: [u8]): (u8[], u8[]) {
  let full = v.len() / BLOCK;
  let lows = __alloc_u8(full + 16);
  let highs = __alloc_u8(full + 16);
  for b in 0..full {
    let a = simd.load_view_u8x16(v, b * BLOCK);
    let c = simd.load_view_u8x16(v, b * BLOCK + 16);
    let low = simd.min_u8x16(a, c);
    let high = simd.max_u8x16(a, c);
    for step in 0..4 {
      let with = simd.load_u8x16(FOLDS, step * 16);
      low = simd.min_u8x16(low, simd.swizzle_u8x16(low, with));
      high = simd.max_u8x16(high, simd.swizzle_u8x16(high, with));
    }
    lows = simd.with_u8x16(lows, b, low);
    highs = simd.with_u8x16(highs, b, high);
  }
  // The last block, when it has less than BLOCK samples.
  let low = 255u8;
  let high = 0u8;
  for i in full * BLOCK..v.len() {
    low = low.min(v[i]);
    high = high.max(v[i]);
  }
  return (lows.with(full, low), highs.with(full, high));
}

// The level of each block of `v`: a sample below it is dark. The level is
// 0 for a block whose contrast is less than `least`.
function levels(v: [u8], least: i32): i32[] {
  let (lows, highs) = ranges(v);
  let blocks = (v.len() + BLOCK - 1) / BLOCK;
  let out = __alloc_i32(blocks);
  for b in 0..blocks {
    let low = 255;
    let high = 0;
    for k in (b - 1).max(0)..(b + 2).min(blocks) {
      low = low.min(lows[k] as i32);
      high = high.max(highs[k] as i32);
    }
    out = out.with(b, if (high - low < least) { 0 } else { (low + high + 1) / 2 });
  }
  return out;
}
```

### Runs

An edge is between the last sample of one colour and the first sample of the other colour. Its position is where a straight line through the two samples crosses the level.

A line can start in a bar that is wider than two blocks. The first blocks then have no contrast and no level. The samples before the first block with a level have one colour. The level of that block gives the colour, from the last of those samples.

One comparison gives the colour of 16 samples as 16 bits. The bits that are different from the bit before them are the edges. Most groups of 16 samples have no edge, and they cost one comparison.

A bar of one module can be one or two samples wide. It is then not as dark as a wide bar, and it can stay above the level. A reflection of a lamp on the symbol has the same effect on a part of the bars.

`fine_runs` does not use a level. It finds each peak and each valley of the samples. It puts an edge between the two, where the samples cross the middle of them. A change of less than an eighth of the contrast near the sample is noise: it makes no peak and no valley.

A symbol can be on a label that is darker than the surface beside it. The samples then fall from the surface to the label, stay level in the quiet zone, and fall again to the first bar. The label is light for the symbol. Thus a level part beside a valley takes the place of the peak, and the edge is between the level part and the valley.

A level part has three samples with almost one value, each 2 samples from the next. The value is far from the valley and from the peak: the smallest change that makes a peak, or more. `fine_runs` looks for a level part only between a peak and a valley that are more than 18 samples apart.

`fine_runs` looks at each sample, so it is about three times slower than `runs`. The two functions do not read the same symbols. With blur, the middle between a wide space and a thin bar is not the middle of the full contrast. `fine_runs` then makes the thin bar too wide. Thus the scanner uses `runs` first.

```fern
<<runs>>=
// The position of the edge between sample `i - 1` and sample `i` of `v`,
// which are on different sides of `level`. An edge at sample 0 is at 0.
// When the two samples are on one side, because their levels are
// different, the edge is in the middle.
function edge(v: [u8], i: i32, level: i32): f64 {
  if (i == 0) {
    return 0.0;
  }
  let a = v[i - 1] as i32;
  let b = v[i] as i32;
  let part = (a - level) * (a - b);
  if (part < 0 || part > (a - b) * (a - b) || a == b) {
    return i as f64 - 0.5;
  }
  return (i - 1) as f64 + (a - level) as f64 / ((a - b) as f64);
}

// One bit for each of the 16 samples from `at`: the bit is set when the
// sample is dark and the sample before it is not, or the opposite. `dark`
// is the colour of the sample before `at`. The samples from `to` are not
// in the result.
function changes(v: [u8], at: i32, to: i32, level: i32, dark: boolean): i32 {
  let bits = 0;
  if (at + 16 <= to) {
    bits = simd.bitmask_u8x16(simd.lt_u8x16(simd.load_view_u8x16(v, at), simd.splat_u8x16(level as u8)));
  } else {
    for i in at..to {
      bits |= if (v[i] as i32 < level) { 1 << i - at } else { 0 };
    }
    // The samples after the last one have its colour, so they are no edge.
    let last = bits >> to - at - 1 & 1;
    bits |= -last << to - at;
  }
  return (bits ^ (bits << 1 | (if (dark) { 1 } else { 0 }))) & 65535;
}

// The index of the first block that has a level, or the count of the
// blocks.
function first_level(level: [i32]): i32 {
  let first = 0;
  while (first < level.len() && level[first] == 0) {
    first += 1;
  }
  return first;
}

// True when the samples before the block `first` are dark. They have one
// colour: that of the last of them, for the level of the block.
function dark_before(v: [u8], level: [i32], first: i32): boolean {
  return first > 0 && first < level.len() && v[first * BLOCK - 1] as i32 < level[first];
}

// The widths of the light and dark runs of the samples `v` in alternation.
// The first run is light, and it is empty when the first sample is dark.
// `least` is the smallest contrast of a bar and a space, as `contrast`
// gives it.
pub function runs(v: [u8], least: i32): f64[] {
  let level = levels(v, least);
  let first = first_level(level);
  let dark = dark_before(v, level, first);
  let out: f64[] = if (dark) { [0.0] } else { [] };
  let last = 0.0;
  for b in first..level.len() {
    let to = ((b + 1) * BLOCK).min(v.len());
    let at = if (level[b] != 0 || dark) { b * BLOCK } else { to };
    // An edge into a block with no level uses the level of the block before.
    let l = if (level[b] == 0 && b > 0) { level[b - 1] } else { level[b] };
    while (at < to) {
      let bits = changes(v, at, to, level[b], dark);
      while (bits != 0) {
        let e = edge(v, at + bits.trailing_zeros(), l);
        out = out.append(e - last);
        last = e;
        dark = !dark;
        bits &= bits - 1;
      }
      at += 16;
    }
  }
  return out.append((v.len() - 1) as f64 - last);
}

// The position between sample `a` and the later sample `b` of `v` where
// the samples cross the middle of the two. It is the last such position
// before `b`, and it is `a` when the two samples are the same.
function crossing(v: [u8], a: i32, b: i32): f64 {
  let twice = v[a] as i32 + v[b] as i32;
  let side = 2 * (v[b] as i32) - twice;
  let i = b;
  while (i > a && (2 * (v[i - 1] as i32) - twice) * side > 0) {
    i -= 1;
  }
  if (i <= a) {
    return a as f64;
  }
  let before = 2 * (v[i - 1] as i32) - twice;
  let after = 2 * (v[i] as i32) - twice;
  return (i - 1) as f64 + before as f64 / ((before - after) as f64);
}

// For each block of `v`, the smallest change of the samples that makes a
// peak or a valley: an eighth of the contrast of the block and of the two
// blocks adjacent to it, and half of `least` or more.
function swings(v: [u8], least: i32): i32[] {
  let (lows, highs) = ranges(v);
  let blocks = (v.len() + BLOCK - 1) / BLOCK;
  let out = __alloc_i32(blocks);
  for b in 0..blocks {
    let low = 255;
    let high = 0;
    for k in (b - 1).max(0)..(b + 2).min(blocks) {
      low = low.min(lows[k] as i32);
      high = high.max(highs[k] as i32);
    }
    out = out.with(b, ((high - low) / 8).max(least / 2).max(1));
  }
  return out;
}

// The samples of a level part are this far apart.
const APART: i32 = 2;

// The first sample that is not dark is not more than this far from its
// valley.
const REACH: i32 = 12;

// True when the three samples from `i`, each `step` from the next, have
// values that are not more than `most` apart.
function level(v: [u8], i: i32, step: i32, most: i32): boolean {
  let a = v[i] as i32;
  let b = v[i + step] as i32;
  let c = v[i + 2 * step] as i32;
  return (a - b).abs() <= most && (b - c).abs() <= most && (a - c).abs() <= most;
}

// The light sample of the edge between the valley `dark` and the peak
// `light`. It is `light`, or a sample of a level part beside the valley.
// The level part is `change` or more from the valley and from the peak.
function light_side(v: [u8], dark: i32, light: i32, change: i32): i32 {
  let one = if (light > dark) { 1 } else { -1 };
  let low = v[dark] as i32 + change;
  let i = dark + one;
  let end = dark + one * REACH;
  while (i != end && v[i] as i32 < low) {
    i += one;
  }
  if (i == end || (light - i) * one <= 3 * APART) {
    return light;
  }
  let at = i + one * APART;
  if (!level(v, at, one * APART, change / 4)) {
    return light;
  }
  return if (v[at] as i32 >= low && v[light] as i32 - v[at] as i32 >= change) { at } else { light };
}

// A level part does not go between a peak and a valley that are this
// near.
const NEAR: i32 = 18;

// The position of the edge between the peak or the valley `from` and the
// valley or the peak `best` after it. A valley is after `from` when `way`
// is -1.
@noinline
function far_edge(v: [u8], from: i32, best: i32, way: i32, change: i32): f64 {
  // A level part does not go between samples that are less than two times
  // `change` apart.
  if ((v[best] as i32 - v[from] as i32) * way < 2 * change) {
    return crossing(v, from, best);
  }
  if (way < 0) {
    return crossing(v, light_side(v, best, from, change), best);
  }
  return crossing(v, from, light_side(v, from, best, change));
}

// As `runs`, from the peaks and the valleys of the samples. A peak and the
// valley after it have an edge between them, where the samples cross the
// middle of the two. Thus a bar of one sample between two spaces is a run,
// although it is not as dark as a wide bar.
pub function fine_runs(v: [u8], least: i32): f64[] {
  let small = swings(v, least);
  let out: f64[] = [];
  let last = 0.0;
  // The last peak or valley. `way` is -1 when a valley comes after it.
  // `best` is then the first of the darkest samples after it, and `top` is
  // that sample with the opposite sign. For a peak, `way` is 1 and they
  // are the lightest sample.
  let from = 0;
  let way = -1;
  let best = 0;
  let top = -(v[0] as i32);
  for b in 0..small.len() {
    let change = small[b];
    for i in b * BLOCK..((b + 1) * BLOCK).min(v.len()) {
      let u = v[i] as i32 * way;
      // All bits are set when `u` is more than `top`.
      best += i - best & top - u >> 31;
      top = top.max(u);
      if (top - u >= change) {
        let e = if (best - from > NEAR) { far_edge(v, from, best, way, change) } else { crossing(v, from, best) };
        out = out.append(e - last);
        last = e;
        from = best;
        way = -way;
        best = i;
        top = -u;
      }
    }
  }
  // The samples after the last peak or valley have one more edge when they
  // change as much as a peak and a valley.
  if (top - v[from] as i32 * way >= small[small.len() - 1]) {
    let e = far_edge(v, from, best, way, small[small.len() - 1]);
    out = out.append(e - last);
    last = e;
  }
  return out.append((v.len() - 1) as f64 - last);
}
```

### Lines

The lines of one direction are `gap` pixels apart. A row of the picture gives its samples with no calculation.

Each other line has a main axis, which is the axis that its direction is nearer to. The line has one sample for each pixel along the main axis. The sample is the pixel that the line is in at that position. Thus the distance between two samples is 1 to 1.42 pixels, and each run is a count of samples. The decoders compare the runs of a symbol only with each other, so the unit is not important.

```fern
<<lines>>=
// The slope of the lines of each direction but the rows: the change of
// the other coordinate for one pixel along the main axis. The main axis is
// x for the first two directions and the last one, and y for the others.
const SLOPE: f64[] = [0.0, 0.41421356237309503, 1.0, 0.41421356237309503, 0.0, -0.41421356237309503, -1.0, -0.41421356237309503];

function along_x(way: i32): boolean {
  return way < 3 || way == 7;
}

// The shortest line that the scanner reads, in samples.
const SHORTEST: i32 = 40;

// One line of samples. Sample `i` is at the point (x + i * dx, y + i * dy).
struct Line { v: u8[], x: f64, y: f64, dx: f64, dy: f64 }

// The first and the last position on the main axis where the line
// `at + slope * (position + 0.5)` is in 0.5 to `limit - 0.5`. `count` is the
// count of the positions.
function reach(at: f64, slope: f64, limit: i32, count: i32): (i32, i32) {
  if (slope == 0.0) {
    return if (at < 0.5 || at > limit as f64 - 0.5) { (0, -1) } else { (0, count - 1) };
  }
  let a = (0.5 - at) / slope - 0.5;
  let b = (limit as f64 - 0.5 - at) / slope - 0.5;
  return ((a.min(b).ceil() as i32).max(0), (a.max(b).floor() as i32).min(count - 1));
}

// The samples of the line whose other coordinate is
// `at + slope * (position + 0.5)`: the pixel that has each such point.
// `main` and `other` are the distances in `px` between two pixels on the
// main axis and on the other axis.
function sampled(px: [u8], first: i32, n: i32, at: f64, slope: f64, main: i32, other: i32): u8[] {
  let out = __alloc_u8(n);
  let step = (slope * 65536.0) as i64;
  let u = ((at + slope * (first as f64 + 0.5)) * 65536.0) as i64;
  let base = first * main;
  for i in 0..n {
    out = out.with(i, px[base + (u >> 16) as i32 * other]);
    u += step;
    base += main;
  }
  return out;
}

// The line of the direction `way` whose other coordinate is `at` where the
// main coordinate is 0. Its samples are empty when it is shorter than
// SHORTEST.
function line_at(g: vision.Gray, way: i32, at: f64): Line {
  let slope = SLOPE[way];
  let by_x = along_x(way);
  let count = if (by_x) { g.width } else { g.height };
  let limit = if (by_x) { g.height } else { g.width };
  let (first, last) = reach(at, slope, limit, count);
  let n = last - first + 1;
  if (n < SHORTEST) {
    return Line { v: [], x: 0.0, y: 0.0, dx: 0.0, dy: 0.0 };
  }
  let v = sampled(g.pixels, first, n, at, slope, if (by_x) { 1 } else { g.width }, if (by_x) { g.width } else { 1 });
  let m = first as f64 + 0.5;
  let o = at + slope * m;
  return if (by_x) { Line { v: v, x: m, y: o, dx: 1.0, dy: slope } } else { Line { v: v, x: o, y: m, dx: slope, dy: 1.0 } };
}

// The count of runs of a line that can have a symbol with small modules.
const FINE_LEAST: i32 = 16;

// `hits` with the symbols of the samples `v`. Sample `i` is at the point
// (x + i * dx, y + i * dy).
function with_line(own hits: Hit[], v: [u8], least: i32, x: f64, y: f64, dx: f64, dy: f64, way: i32, row: i32): Hit[] {
  let widths = runs(v, least);
  let spans = barcode.line(widths);
  if (spans.len() == 0 && widths.len() >= FINE_LEAST) {
    widths = fine_runs(v, least);
    spans = barcode.line(widths);
  }
  if (spans.len() == 0) {
    return hits;
  }
  let ends: f64[] = [0.0];
  for w in widths {
    ends = ends.append(ends[ends.len() - 1] + w);
  }
  for s in spans {
    let a = (x + dx * ends[s.first], y + dy * ends[s.first]);
    let b = (x + dx * ends[s.first + s.count], y + dy * ends[s.first + s.count]);
    hits = hits.append(Hit { reading: s.reading, from: if (s.reversed) { b } else { a }, to: if (s.reversed) { a } else { b }, way: way, row: row });
  }
  return hits;
}

// `hits` with the symbols of the rows of the picture.
function with_rows(own hits: Hit[], g: vision.Gray, gap: i32, least: i32): Hit[] {
  let y = gap / 2;
  let row = 0;
  while (y < g.height && g.width >= SHORTEST) {
    hits = with_line(hits, g.pixels[y * g.width:(y + 1) * g.width], least, 0.5, y as f64 + 0.5, 1.0, 0.0, 0, row);
    y += gap;
    row += 1;
  }
  return hits;
}

// `hits` with the symbols of the lines of the direction `way`, which are
// `gap` pixels apart.
function with_way(own hits: Hit[], g: vision.Gray, way: i32, gap: i32, least: i32): Hit[] {
  let slope = SLOPE[way];
  let count = if (along_x(way)) { g.width } else { g.height };
  let limit = if (along_x(way)) { g.height } else { g.width };
  // Lines that are `gap` apart are this far apart on the other axis.
  let step = gap as f64 * (1.0 + slope * slope).sqrt();
  let at = step / 2.0 - (slope * (count as f64)).max(0.0);
  let end = limit as f64 - (slope * (count as f64)).min(0.0);
  let row = 0;
  while (at < end) {
    let l = line_at(g, way, at);
    if (l.v.len() > 0) {
      hits = with_line(hits, l.v, least, l.x, l.y, l.dx, l.dy, way, row);
    }
    at += step;
    row += 1;
  }
  return hits;
}
```

### Groups

Each line that reads a symbol starts on the first bar and stops on the last bar. Two lines read one symbol when they read the same kind and the same text. Their starts must be on one bar, and their ends must be on one bar.

A line reads a symbol when it crosses each bar, so its direction can be some degrees away from the direction of the text. Thus one line gives the direction of the bars only to a range. A second line is on the same bar when its start is in that range of directions from the start of the first line. The range is 24 degrees to each side, because the directions of the lines are 22.5 degrees apart. The scanner does that test from each of the two lines. A group has each line that such a test connects to a line of the group.

The direction with the most lines has the most accurate ends. Two lines of that direction give two slopes of the bars: one from their starts and one from their ends. The direction of the bars has the median of the slopes of many such pairs. Thus a line that starts on the end of a bar does not change it. The outline goes along the bars, from the highest end of a line of the group to the lowest end.

```fern
<<groups>>=
function same(a: barcode.Reading, b: barcode.Reading): boolean {
  return a.text == b.text && a.kind.name() == b.kind.name();
}

// The direction of the text of the hit `h`, as a vector of length 1.
function text_way(h: Hit): (f64, f64) {
  let tx = h.to.0 - h.from.0;
  let ty = h.to.1 - h.from.1;
  let length = (tx * tx + ty * ty).sqrt();
  return (tx / length, ty / length);
}

// True when the point `b` can be on the bar through the point `a`.
// (tx, ty) is the direction of a line that reads the symbol. The tangent
// of 24 degrees is 0.45, and the limit has room for an edge that is not
// sharp.
function on_bar(a: (f64, f64), b: (f64, f64), tx: f64, ty: f64): boolean {
  let along = (b.0 - a.0) * tx + (b.1 - a.1) * ty;
  let down = (b.1 - a.1) * tx - (b.0 - a.0) * ty;
  return along.abs() <= 0.45 * down.abs() + 4.0;
}

// True when the ends of the hit `h` can be on the bars that the ends of
// the hit `g` are on, as `g` gives the direction.
function on_bars(g: Hit, h: Hit): boolean {
  let (tx, ty) = text_way(g);
  return on_bar(g.from, h.from, tx, ty) && on_bar(g.to, h.to, tx, ty);
}

// True when the hit `h` reads the symbol that the hit `g` reads.
function same_symbol(g: Hit, h: Hit): boolean {
  return same(g.reading, h.reading) && (on_bars(g, h) || on_bars(h, g));
}

// The hits that read the symbol of the hit `i`, with `i` first. `used` is
// true for each hit that has a group.
function members_of(hits: [Hit], i: i32, own used: boolean[]): (i32[], boolean[]) {
  let members: i32[] = [i];
  used = used.with(i, true);
  let next = 0;
  while (next < members.len()) {
    for k in 0..hits.len() {
      if (!used[k] && same_symbol(hits[members[next]], hits[k])) {
        members = members.append(k);
        used = used.with(k, true);
      }
    }
    next += 1;
  }
  return (members, used);
}

// The direction that has the most of the hits `members`.
function best_way(hits: [Hit], members: [i32]): i32 {
  let counts: i32[] = [0, 0, 0, 0, 0, 0, 0, 0];
  for m in members {
    counts = counts.with(hits[m].way, counts[hits[m].way] + 1);
  }
  let best = 0;
  for way in 1..8 {
    if (counts[way] > counts[best]) {
      best = way;
    }
  }
  return best;
}

// The direction of the bars of the symbol of the hits `members`, as a
// vector of length 1 that points to the bottom of the symbol. The first
// bar goes through the start of each hit, and the last bar goes through
// the end of each hit. The hits of the direction with the most hits give
// the direction of the bars, because their ends are the most accurate.
// Each two of those hits that are half of the hits apart give two slopes
// of the bars, and the result has the median of the slopes. Thus a hit
// that starts on the end of a bar does not change the result.
function bars_way(hits: [Hit], members: [i32]): (f64, f64) {
  let way = best_way(hits, members);
  let lines: Hit[] = [];
  for m in members {
    if (hits[m].way == way) {
      lines = lines.append(hits[m]);
    }
  }
  let (tx, ty) = text_way(lines[0]);
  let apart = (lines.len() / 2).max(1);
  let slopes: f64[] = [];
  for i in 0..lines.len() - apart {
    let a = lines[i];
    let b = lines[i + apart];
    for (dx, dy) in [(b.from.0 - a.from.0, b.from.1 - a.from.1), (b.to.0 - a.to.0, b.to.1 - a.to.1)] {
      // Two lines of one direction are not at the same position.
      slopes = slopes.append((dx * tx + dy * ty) / (dy * tx - dx * ty));
    }
  }
  let slope = slopes.median().unwrap_or(0.0);
  let length = (1.0 + slope * slope).sqrt();
  return ((slope * tx - ty) / length, (slope * ty + tx) / length);
}

// The symbol that the hits `members` read.
function symbol_of(hits: [Hit], members: [i32]): Symbol {
  let a = hits[members[0]];
  let (ex, ey) = bars_way(hits, members);
  // The position of each end of each hit along the bars, from `a.from`.
  let top = 0.0;
  let bottom = 0.0;
  for m in members {
    for (x, y) in [hits[m].from, hits[m].to] {
      let t = (x - a.from.0) * ex + (y - a.from.1) * ey;
      top = top.min(t);
      bottom = bottom.max(t);
    }
  }
  let end = (a.to.0 - a.from.0) * ex + (a.to.1 - a.from.1) * ey;
  return Symbol {
    reading: a.reading,
    corners: [
      (a.from.0 + ex * top, a.from.1 + ey * top),
      (a.to.0 + ex * (top - end), a.to.1 + ey * (top - end)),
      (a.to.0 + ex * (bottom - end), a.to.1 + ey * (bottom - end)),
      (a.from.0 + ex * bottom, a.from.1 + ey * bottom),
    ],
  };
}

// The lines that one symbol needs before the scanner gives it.
const NEEDED: i32 = 2;

// One symbol for each group of hits that read one symbol, in the sequence
// of the first hit of each group.
function grouped(hits: [Hit]): Symbol[] {
  let out: Symbol[] = [];
  let used: boolean[] = [];
  for _ in hits {
    used = used.append(false);
  }
  for i in 0..hits.len() {
    if (!used[i]) {
      let (members, now) = members_of(hits, i, used);
      used = now;
      if (members.len() >= NEEDED) {
        out = out.append(symbol_of(hits, members));
      }
    }
  }
  return out;
}
```

### Symbols

```fern
<<symbols>>=
// The distance between two lines of one direction, for a picture of this
// size.
function gap_of(g: vision.Gray): i32 {
  return (g.width.min(g.height) / 48).max(4).min(16);
}

// Each barcode that the scanner reads in the picture.
pub function symbols(g: vision.Gray): Symbol[] {
  let gap = gap_of(g);
  let least = contrast(g);
  let hits = with_rows([], g, gap, least);
  for way in 1..8 {
    hits = with_way(hits, g, way, gap, least);
  }
  return grouped(hits);
}
```
