# PDF417 scanner

This module finds the PDF417 symbols of `std/pdf417` in a picture and reads them.

## Model

`symbols(g)` takes a grey picture of `std/vision` and gives each symbol that it reads. `symbols_in(p)` takes a picture that `vision.picture` made, so that some scanners can use one picture.

A `Symbol` has the `Reading` of `std/pdf417` and four corners in the picture, so a caller can draw an outline. The corners are in the sequence top left, top right, bottom right and bottom left of the symbol.

Each row of a symbol starts with the *start pattern* and stops with the *stop pattern*. The first bar of each pattern is the *wide bar*: 8 modules in the start pattern, and 7 modules in the stop pattern. The scanner does these steps.

1. It looks along rows and columns of the picture for the widths of a start pattern or of a stop pattern, in the two directions.
2. It follows the wide bar of each pattern to its two ends. The result is the line through the middle of the bar.
3. It puts a start pattern together with a stop pattern that is opposite to it.
4. It draws lines from the wide bar of the start pattern to the wide bar of the stop pattern. It reads the brightness along each line. The lines are 1.5 pixels apart. It reads one line of each three, and the other lines only when the first lines do not decode.
5. It divides each line into dark and light runs with `runs` of `std/barcode/scan`. Each 8 runs after the start pattern are one symbol character.
6. It finds the codeword of each symbol character from the widths of its runs. The pattern gives the cluster also, and thus the row modulo 3.
7. The row indicators give the row of a line, the number of rows, the number of data columns and the error correction level.
8. Each codeword is a vote for one place of the symbol. The codewords with the most votes go to `pdf417.decode_codewords`, with the places that have no codeword.
9. It reads each pattern that is not in a symbol as a symbol with one pattern.

## Contracts

- A module must be 2 pixels wide or more, and a row must be 3 modules high or more. The symbol can have any rotation, and it can be in a mirror.
- The symbol must be dark on a light background, with a quiet zone of 2 modules on each side. A quiet zone that the side of the picture cuts can have each width.
- A line of step 1 must cross a full start pattern or a full stop pattern. Thus a symbol with few rows at an angle near 45 degrees can fail.
- A symbol with one pattern must be a rectangle in the picture: the scanner does not know the angle of the camera. It reads a compact symbol as a symbol with one pattern. A symbol with one pattern uses 2 fewer check codewords for the repair.
- A camera at an angle can make one side of the symbol 1.6 times as long as the opposite side. The bars can lean 30 degrees from the direction across the rows.
- A corner of a `Symbol` is accurate to 2 modules.
- A symbol that does not decode gives no symbol. The scanner gives no partial result and no error.
- A place with no vote is an erasure for the error correction, as `std/pdf417` uses them.
- The scanner has limits, so a picture with many shapes cannot use an unlimited time. It keeps 64 wide bars at most.

## Executable example

```fern test name=std-pdf417-scan-example
import "std/pdf417";
import "std/pdf417/scan";
import "std/result";
import "std/utf8";
import "std/vision";

function main(): i32 {
  let Ok(code) = pdf417.encode("Fern 2026".as_bytes()) else { return 1; };
  // Draw the symbol with 3 pixels for each module, rows of 9 pixels and a
  // border of 20 pixels.
  let width = code.width * 3 + 40;
  let height = code.rows * 9 + 40;
  let pixels = __alloc_u8(width * height);
  for y in 0..height {
    for x in 0..width {
      let dark = x >= 20 && y >= 20 && code.dark((x - 20) / 3, (y - 20) / 9);
      pixels = pixels.with(y * width + x, if (dark) { 20u8 } else { 230u8 });
    }
  }
  let Some(g) = vision.gray(width, height, pixels) else { return 2; };
  let found = scan.symbols(g);
  if (found.len() != 1) { return 3; }
  if (utf8.from_bytes_lossy(found[0].reading.bytes()) != "Fern 2026") { return 4; }
  let (x, y) = found[0].corners[0];
  if ((x - 20.0).abs() > 3.0 || (y - 20.0).abs() > 3.0) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<patterns>>

<<wide bar>>

<<pairs>>

<<symbol characters>>

<<lines>>

<<votes>>

<<one pattern>>

<<symbols>>
```

### Introduction

```fern
<<introduction>>=
// PDF417 scanner: finds the PDF417 symbols in a grey picture and reads
// them.

import "std/array";
import "std/barcode/scan" as bars;
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf417";
import "std/result";
import "std/vision";
```

### Types

A point of the picture is in pixel coordinates. The pixel in column `x` and row `y` has its edges at `x` and `x + 1`, and at `y` and `y + 1`.

A line of step 1 is a row or a column of the picture. Its *axis* is the direction of the line, and `along` is the position on the axis. `cross` is the number of the row or of the column.

```fern
<<types>>=
// A symbol in a picture: what it holds, and its corners in the sequence
// top left, top right, bottom right, bottom left.
pub struct Symbol { reading: pdf417.Reading, corners: (f64, f64)[] }

// The wide bar of a start pattern or of a stop pattern, from one end to
// the other end of the line through its middle. `vertical` is true when
// the scanner found the pattern on a column. `way` is 1 when the stop
// pattern is after the start pattern on the axis, and -1 when it is before.
// `module` is the width of a module on the axis, in pixels.
struct Bar { stop: boolean, vertical: boolean, way: i32, module: f64, x0: f64, y0: f64, x1: f64, y1: f64 }
```

### Patterns

The runs of the start pattern are 8, 1, 1, 1, 1, 1, 1 and 3 modules. The runs of the stop pattern are 7, 1, 1, 3, 1, 1, 1, 2 and 1 modules. The first run is a bar.

A line through a symbol that is upside down has the runs in the opposite sequence. Each pattern has its wide bar at one end. The scanner looks at one of each 5 pixels of a line. A wide bar is 10 pixels or more, so it has two such pixels that are adjacent. The scanner then finds the runs near them. Thus a line with no wide bar costs little, also in a picture with much noise.

```fern
<<patterns>>=
const START: i32[] = [8, 1, 1, 1, 1, 1, 1, 3];

const STOP: i32[] = [7, 1, 1, 3, 1, 1, 1, 2, 1];

const START_BACK: i32[] = [3, 1, 1, 1, 1, 1, 1, 8];

const STOP_BACK: i32[] = [1, 2, 1, 1, 1, 3, 1, 1, 7];

// The smallest width of a module, in tenths of a pixel.
const LEAST_MODULE: i32 = 15;

// The scanner looks at one of each `STRIDE` pixels of a line for a wide
// bar.
const STRIDE: i32 = 5;

// A row or a column of a mask. The pixel at the position `at` is
// `dark[first + at * step]`, and the line has `length` pixels.
struct Axis { first: i32, step: i32, length: i32 }

function axis(m: vision.Mask, vertical: boolean, cross: i32): Axis {
  if (vertical) {
    return Axis { first: cross, step: m.width, length: m.height };
  }
  return Axis { first: cross * m.width, step: 1, length: m.width };
}

// The first position after `at` on the line `a` where the colour is not
// that of the pixel `at`, or the length of the line.
function run_end(m: vision.Mask, a: Axis, at: i32): i32 {
  let colour = m.dark[a.first + at * a.step];
  let to = at + 1;
  while (to < a.length && m.dark[a.first + to * a.step] == colour) {
    to += 1;
  }
  return to;
}

// The first position of the run of the line `a` that has the pixel `at`.
function run_start(m: vision.Mask, a: Axis, at: i32): i32 {
  let colour = m.dark[a.first + at * a.step];
  let from = at;
  while (from > 0 && m.dark[a.first + (from - 1) * a.step] == colour) {
    from -= 1;
  }
  return from;
}

// The number of edges that the scanner keeps on each side of a wide bar:
// a pattern and its quiet zone have 10 edges at most after the wide bar.
const NEAR: i32 = 10;

// The positions on the line `a` where the colour changes, near the dark
// run from `low` to before `high`: `NEAR` positions or fewer before `low`,
// then `low` and `high`, then `NEAR` positions or fewer after `high`. The
// positions are not more than `reach` pixels from the run. The second
// result is the index of `low`.
function edges(m: vision.Mask, a: Axis, low: i32, high: i32, reach: i32): (i32[], i32) {
  let before = __alloc_i32(NEAR);
  let count = 0;
  let at = low;
  while (count < NEAR && at > 0 && at > low - reach) {
    at = run_start(m, a, at - 1);
    before = before.with(count, at);
    count += 1;
  }
  let out = __alloc_i32(count + 2 + NEAR);
  for i in 0..count {
    out = out.with(i, before[count - 1 - i]);
  }
  out = out.with(count, low).with(count + 1, high);
  let n = count + 2;
  at = high;
  while (n < count + 2 + NEAR && at < a.length && at < high + reach) {
    at = run_end(m, a, at);
    out = out.with(n, at);
    n += 1;
  }
  return (out.slice(0, n), count);
}

// The width of a module, in pixels, when the runs from the position `at`
// of `e` have the widths of `pattern`. 0.0 when they do not.
function fits(e: [i32], at: i32, pattern: [i32], modules: i32): f64 {
  let n = pattern.len();
  if (at < 0 || at + n >= e.len()) {
    return 0.0;
  }
  let total = e[at + n] - e[at];
  if (total * 10 < modules * LEAST_MODULE) {
    return 0.0;
  }
  // The difference of a run is half of a module and half of a pixel at
  // most. The widths are times `2 * modules`.
  let limit = total + modules;
  for i in 0..n {
    let wide = (e[at + i + 1] - e[at + i]) * modules * 2;
    if ((wide - pattern[i] * total * 2).abs() > limit) {
      return 0.0;
    }
  }
  return total as f64 / (modules as f64);
}

// True when the light run that starts at the position `at` of `e` is a
// quiet zone for a module of `module` pixels. A run that `e` does not have
// is a quiet zone: it is at an end of the line. A run that touches an end
// of the line of `length` pixels is a quiet zone also, because the side of
// the picture cuts it.
function quiet(e: [i32], at: i32, module: f64, length: i32): boolean {
  if (at < 0 || at + 1 >= e.len() || e[at] == 0 || e[at + 1] == length) {
    return true;
  }
  return (e[at + 1] - e[at]) as f64 >= 1.5 * module;
}

// The pattern whose wide bar is the dark run at the position `i` of `e`:
// 8 times the width of a module, plus 1 for a stop pattern and 2 for a
// pattern that goes back. 0.0 when the run is not a wide bar. `length` is
// the length of the line.
function pattern_at(e: [i32], i: i32, length: i32): (f64, boolean, i32) {
  let wide = e[i + 1] - e[i];
  let after = if (i + 2 < e.len()) { e[i + 2] - e[i + 1] } else { wide };
  let before = if (i > 0) { e[i] - e[i - 1] } else { wide };
  if (after * 3 < wide) {
    let (module, stop, way) = forward_at(e, i, length);
    if (module > 0.0) {
      return (module, stop, way);
    }
  }
  if (before * 3 < wide) {
    return backward_at(e, i, length);
  }
  return (0.0, false, 0);
}

// As `pattern_at`, for a pattern that starts at the wide bar.
function forward_at(e: [i32], i: i32, length: i32): (f64, boolean, i32) {
  let start = fits(e, i, START, 17);
  if (start > 0.0 && quiet(e, i - 1, start, length)) {
    return (start, false, 1);
  }
  let stop = fits(e, i, STOP, 18);
  if (stop > 0.0 && quiet(e, i + 9, stop, length)) {
    return (stop, true, 1);
  }
  return (0.0, false, 0);
}

// As `pattern_at`, for a pattern that ends at the wide bar.
function backward_at(e: [i32], i: i32, length: i32): (f64, boolean, i32) {
  let start = fits(e, i - 7, START_BACK, 17);
  if (start > 0.0 && quiet(e, i + 1, start, length)) {
    return (start, false, -1);
  }
  let stop = fits(e, i - 8, STOP_BACK, 18);
  if (stop > 0.0 && quiet(e, i - 9, stop, length)) {
    return (stop, true, -1);
  }
  return (0.0, false, 0);
}
```

### Wide bar

The scanner follows a wide bar from the line that found it, one row or one column at a time. On each line it takes the dark run that has the middle of the run before. It stops when the run is much wider or much narrower than the first run: the bar has an end there, or it touches a different shape.

A straight line through the middles of the runs is the middle line of the bar. A bar at an angle has narrower runs at each end, where a line of the picture goes through a corner of the bar. The middle of such a run is not on the middle line. Thus the straight line uses only the runs that have the full width of the bar, which is the median width.

The scanner then goes along that line until the pixels are light for 1.5 modules. Thus it finds the ends of a bar that is at an angle, where the runs become narrow. It also goes across a scratch that divides the bar.

```fern
<<wide bar>>=
// The largest number of wide bars of a picture.
const MOST_BARS: i32 = 64;

function dark_at(m: vision.Mask, vertical: boolean, along: i32, cross: i32): boolean {
  return if (vertical) { m.at(cross, along) } else { m.at(along, cross) };
}

// The first and the last position of the dark run of the line `cross`
// that has the dark pixel at `along`. The run has `most` pixels at most on
// each side of the pixel.
function run_of(m: vision.Mask, vertical: boolean, along: i32, cross: i32, most: i32): (i32, i32) {
  let low = along;
  while (along - low < most && dark_at(m, vertical, low - 1, cross)) {
    low -= 1;
  }
  let high = along;
  while (high - along < most && dark_at(m, vertical, high + 1, cross)) {
    high += 1;
  }
  return (low, high);
}

// The middles and the widths of the dark runs of a wide bar on the lines
// from `cross` in the direction `step`, without the line `cross`. `along`
// is a pixel of the bar on the line `cross`, and `wide` is the width of
// the bar.
function followed(m: vision.Mask, vertical: boolean, along: i32, cross: i32, wide: i32, step: i32): (f64[], f64[]) {
  let middles: f64[] = [];
  let widths: f64[] = [];
  let at = along;
  let c = cross + step;
  while (dark_at(m, vertical, at, c)) {
    let (low, high) = run_of(m, vertical, at, c, 2 * wide);
    let n = high - low + 1;
    if (n * 5 < wide * 3 || n * 5 > wide * 8) {
      return (middles, widths);
    }
    middles = middles.append((low + high + 1) as f64 / 2.0);
    widths = widths.append(n as f64);
    at = (low + high) / 2;
    c += step;
  }
  return (middles, widths);
}

// `forward` after the entries of `backward` in the opposite sequence, with
// `middle` between the two.
function joined(backward: [f64], middle: f64, forward: [f64]): f64[] {
  let out = __alloc_f64(backward.len() + 1 + forward.len());
  for i in 0..backward.len() {
    out = out.with(backward.len() - 1 - i, backward[i]);
  }
  out = out.with(backward.len(), middle);
  for i in 0..forward.len() {
    out = out.with(backward.len() + 1 + i, forward[i]);
  }
  return out;
}

// For each run of a wide bar: true when the run has the full width of the
// bar. That width is the median of `widths`.
function full(widths: f64[]): boolean[] {
  let usual = widths.median().unwrap_or(0.0);
  let out = __alloc_bool(widths.len());
  for i in 0..widths.len() {
    out = out.with(i, (widths[i] - usual).abs() <= 1.0 + usual / 16.0);
  }
  return out;
}

// The straight line `along = a + b * cross` through the points whose
// `cross` is `first + 0.5`, `first + 1.5` and so on. The line uses only
// the points whose entry of `used` is true.
function line_of(middles: [f64], used: [boolean], first: i32): (f64, f64) {
  let n = 0.0;
  let sum_c = 0.0;
  let sum_a = 0.0;
  for i in 0..middles.len() {
    if (used[i]) {
      n += 1.0;
      sum_c += first as f64 + 0.5 + i as f64;
      sum_a += middles[i];
    }
  }
  let mean_c = sum_c / n;
  let mean_a = sum_a / n;
  let above = 0.0;
  let below = 0.0;
  for i in 0..middles.len() {
    if (used[i]) {
      let dc = first as f64 + 0.5 + i as f64 - mean_c;
      above += dc * (middles[i] - mean_a);
      below += dc * dc;
    }
  }
  let b = if (below > 0.0) { above / below } else { 0.0 };
  return (mean_a - b * mean_c, b);
}

// The last line from `cross` in the direction `step` on which the line
// `along = a + b * cross` has a dark pixel. The line can have `gap` light
// pixels between two dark pixels.
function end_of(m: vision.Mask, vertical: boolean, a: f64, b: f64, cross: i32, step: i32, gap: i32): i32 {
  let c = cross;
  let light = 0;
  let at = cross + step;
  while (light <= gap && at >= 0 && at < m.width.max(m.height)) {
    if (dark_at(m, vertical, (a + b * (at as f64 + 0.5)).floor() as i32, at)) {
      c = at;
      light = 0;
    } else {
      light += 1;
    }
    at += step;
  }
  return c;
}

// The wide bar that has the dark run from `low` to before `high` on the
// line `cross`.
function bar_of(m: vision.Mask, vertical: boolean, cross: i32, low: i32, high: i32, stop: boolean, way: i32, module: f64): Bar {
  let middle = (low + high - 1) / 2;
  let (before, before_wide) = followed(m, vertical, middle, cross, high - low, -1);
  let (after, after_wide) = followed(m, vertical, middle, cross, high - low, 1);
  let middles = joined(before, (low + high) as f64 / 2.0, after);
  let (a, b) = line_of(middles, full(joined(before_wide, (high - low) as f64, after_wide)), cross - before.len());
  // A quiet zone is 2 modules. A scratch across the bar is narrower.
  let gap = (1.5 * module) as i32;
  let first = end_of(m, vertical, a, b, cross - before.len(), -1, gap) as f64;
  let last = end_of(m, vertical, a, b, cross + after.len(), 1, gap) as f64 + 1.0;
  if (vertical) {
    return Bar { stop: stop, vertical: true, way: way, module: module, x0: first, y0: a + b * first, x1: last, y1: a + b * last };
  }
  return Bar { stop: stop, vertical: false, way: way, module: module, x0: a + b * first, y0: first, x1: a + b * last, y1: last };
}

// The distance from the point (x, y) to the line through the middle of
// `b`, and -1.0 when the point is before or after the ends of the bar.
function distance(b: Bar, x: f64, y: f64): f64 {
  let dx = b.x1 - b.x0;
  let dy = b.y1 - b.y0;
  let length = (dx * dx + dy * dy).sqrt();
  let t = ((x - b.x0) * dx + (y - b.y0) * dy) / (length * length);
  if (t < 0.0 || t > 1.0) {
    return -1.0;
  }
  return ((x - b.x0) * dy - (y - b.y0) * dx).abs() / length;
}

// True when the pixel (x, y) is in one of `found`.
function known(found: [Bar], stop: boolean, x: f64, y: f64, wide: f64): boolean {
  for b in found {
    let d = distance(b, x, y);
    if (b.stop == stop && d >= 0.0 && d <= wide) {
      return true;
    }
  }
  return false;
}

// The smallest width of a wide bar, in pixels: 7 modules of 1.5 pixels.
const LEAST_WIDE: i32 = 10;

// True when the pixel `at` of the line `a` can be in a wide bar: it is
// dark, and the pixel `STRIDE` pixels after it and a pixel between them
// are dark.
function wide_at(m: vision.Mask, a: Axis, at: i32): boolean {
  let i = a.first + at * a.step;
  return m.dark[i] != 0u8 && at + STRIDE < a.length && m.dark[i + STRIDE * a.step] != 0u8 && m.dark[i + 2 * a.step] != 0u8;
}

// `found` with the wide bars of the patterns on the line `cross`. A wide
// bar has `LEAST_WIDE` pixels or more, so it has two adjacent pixels of
// those that are `STRIDE` pixels apart.
function with_line(own found: Bar[], m: vision.Mask, vertical: boolean, cross: i32): Bar[] {
  let a = axis(m, vertical, cross);
  let at = STRIDE / 2;
  while (at < a.length && found.len() < MOST_BARS) {
    if (!wide_at(m, a, at)) {
      at += STRIDE;
    } else {
      let low = run_start(m, a, at);
      let high = run_end(m, a, at);
      if (high - low >= LEAST_WIDE) {
        // The patterns are 18 modules or fewer, and the wide bar is 7
        // modules or more.
        let (e, i) = edges(m, a, low, high, 3 * (high - low));
        let (module, stop, way) = pattern_at(e, i, a.length);
        let middle = (low + high) as f64 / 2.0;
        let c = cross as f64 + 0.5;
        let (x, y) = if (vertical) { (c, middle) } else { (middle, c) };
        if (module > 0.0 && !known(found, stop, x, y, (high - low) as f64)) {
          found = found.append(bar_of(m, vertical, cross, low, high, stop, way, module));
        }
      }
      at = high + STRIDE - 1;
    }
  }
  return found;
}

// The wide bars of the picture. The scanner looks at each row and each
// column that is `gap` lines from the one before.
function wide_bars(m: vision.Mask, gap: i32): Bar[] {
  let found: Bar[] = [];
  let y = gap / 2;
  while (y < m.height) {
    found = with_line(found, m, false, y);
    y += gap;
  }
  let x = gap / 2;
  while (x < m.width) {
    found = with_line(found, m, true, x);
    x += gap;
  }
  return found;
}
```

### Pairs

A start pattern and a stop pattern are one symbol when they are opposite to each other. The two wide bars then have about the same direction and about the same length. The line from the middle of one bar to the middle of the other bar is across the bars. It goes the way of the two patterns.

```fern
<<pairs>>=
// The vector of `b` from its first end to its last end, and its length.
function vector(b: Bar): (f64, f64, f64) {
  let dx = b.x1 - b.x0;
  let dy = b.y1 - b.y0;
  return (dx, dy, (dx * dx + dy * dy).sqrt());
}

// The part of the vector (x, y) on the axis of `b`, in the direction from
// the start pattern to the stop pattern.
function ahead(b: Bar, x: f64, y: f64): f64 {
  return (if (b.vertical) { y } else { x }) * (b.way as f64);
}

// The distance from the middle of the start bar `s` to the middle of the
// stop bar `e`, when the two can be one symbol. 0.0 when they cannot.
function opposite(s: Bar, e: Bar): f64 {
  let (sx, sy, sl) = vector(s);
  let (ex, ey, el) = vector(e);
  if (sl < 1.0 || el < 1.0 || sl > 2.0 * el || el > 2.0 * sl) {
    return 0.0;
  }
  // A camera at an angle makes the two bars lean to opposite sides.
  if ((sx * ex + sy * ey).abs() < 0.5 * sl * el) {
    return 0.0;
  }
  let rx = (e.x0 + e.x1 - s.x0 - s.x1) / 2.0;
  let ry = (e.y0 + e.y1 - s.y0 - s.y1) / 2.0;
  let far = (rx * rx + ry * ry).sqrt();
  // The two middles are 17 * cols + 51.5 modules apart.
  if (far < 34.0 * s.module.min(e.module) || ahead(s, rx, ry) <= 0.0 || ahead(e, rx, ry) <= 0.0) {
    return 0.0;
  }
  return if ((rx * sx + ry * sy).abs() < 0.5 * far * sl) { far } else { 0.0 };
}
```

### Symbol characters

The standard gives a method to read a symbol character that does not use the width of one bar or of one space. It uses the six widths from an edge to the next edge of the same kind: a bar and the space after it, or a space and the bar after it. Ink that makes each bar wider does not change these widths.

Each of the six widths is 2 to 9 modules. With the width of the first bar they give the eight widths, and only one first bar gives a pattern of the standard. The widths give the cluster also: `(e1 - e2 + e5 - e6 + 9) mod 9` is 0, 3 or 6.

```fern
<<symbol characters>>=
// The pattern of 17 modules whose first bar has `first` modules and whose
// six widths from edge to edge are `e`. 0 when a bar or a space is not 1
// to 6 modules.
function pattern_of(e: [i32], first: i32): i32 {
  let bits = 0;
  let width = first;
  let used = 0;
  for i in 0..8 {
    if (i == 7) {
      width = 17 - used;
    }
    if (width < 1 || width > 6) {
      return 0;
    }
    for _ in 0..width {
      bits = bits << 1 | 1 - i % 2;
    }
    used += width;
    if (i < 6) {
      width = e[i] - width;
    }
  }
  return bits;
}

// The symbol character of the 8 runs from `at` of `r`: 1024 times its
// cluster plus its codeword. -1 when the runs are not a symbol character.
function character(r: [f64], at: i32): i32 {
  let total = 0.0;
  for i in 0..8 {
    total += r[at + i];
  }
  let e = __alloc_i32(6);
  for i in 0..6 {
    let wide = ((r[at + i] + r[at + i + 1]) * 17.0 / total).round() as i32;
    if (wide < 2 || wide > 9) {
      return -1;
    }
    e = e.with(i, wide);
  }
  let k = (e[0] - e[1] + e[4] - e[5] + 9) % 9;
  if (k % 3 != 0) {
    return -1;
  }
  for first in 1..7 {
    let bits = pattern_of(e, first);
    if (bits != 0) {
      let word = pdf417.codeword_of(k / 3, bits);
      if (word >= 0) {
        return k / 3 * 1024 + word;
      }
    }
  }
  return -1;
}
```

### Lines

A line goes from a point of the wide bar of the start pattern to a point of the wide bar of the stop pattern. The two points are the same part of the way along their bars. The line starts 12 modules before the first point and stops 27 modules after the second point. Thus it has the two quiet zones. A camera at an angle can make the modules larger at one end of the bars, and the line is long enough for that. The scanner reads only the part of the line that is in the picture, because a symbol can touch a side of the picture.

The symbol characters come after the 8 runs of the start pattern. The scanner reads them until it finds the 9 runs of the stop pattern. A line with noise can have one run too many or too few. After that place the symbol characters are not correct, and most of them are no pattern of the standard. Thus the scanner reads such a line from the stop pattern back also.

```fern
<<lines>>=
// The symbol characters of one line, from the left row indicator on. An
// entry is as `character` gives it. `whole` is true when the stop pattern
// comes after the last entry. `left` and `right` are then the distances
// along the line to the two sides of the symbol, in samples. `module` is
// the mean width of a module in the symbol characters that read, in
// samples, or 0.0 when no symbol character reads.
struct Read { words: i32[], whole: boolean, left: f64, right: f64, module: f64 }

// A line with no symbol characters.
function no_read(): Read {
  let none: i32[] = [];
  return Read { words: none, whole: false, left: 0.0, right: 0.0, module: 0.0 };
}

// The symbol characters of some lines and the sum of their widths.
struct Sizes { count: i32, samples: f64 }

// `s` with the symbol character `word`, which is `samples` samples wide.
function (s: Sizes) with(word: i32, samples: f64): Sizes {
  return if (word < 0) { s } else { Sizes { count: s.count + 1, samples: s.samples + samples } };
}

// The mean width of a module of `s`, or 0.0 for no symbol character.
function (s: Sizes) module(): f64 {
  return if (s.count == 0) { 0.0 } else { s.samples / ((17 * s.count) as f64) };
}

// The width of the 8 runs from `at` of `r`.
function width_of(r: [f64], at: i32): f64 {
  let total = 0.0;
  for i in at..at + 8 {
    total += r[i];
  }
  return total;
}

// True when the `pattern.len()` runs from `at` of `r` have the widths of
// `pattern`, which has `modules` modules.
function runs_fit(r: [f64], at: i32, pattern: [i32], modules: i32): boolean {
  let n = pattern.len();
  if (at < 0 || at + n > r.len()) {
    return false;
  }
  let total = 0.0;
  for i in 0..n {
    total += r[at + i];
  }
  let module = total / (modules as f64);
  for i in 0..n {
    if ((r[at + i] - pattern[i] as f64 * module).abs() > 0.5 * module + 0.5) {
      return false;
    }
  }
  return true;
}

// The index in `r` of the first run of the pattern, which is one of the
// first dark runs. -1 when the runs do not have the pattern.
function start_of(r: [f64]): i32 {
  for at in [1, 3, 5, 7] {
    if (runs_fit(r, at, START, 17)) {
      return at;
    }
  }
  return -1;
}

// The index in `r` of the first run of the stop pattern, which has one of
// the last dark runs as its last bar. -1 when the runs do not have the
// pattern.
function stop_of(r: [f64]): i32 {
  // The last dark run. The runs are light and dark in alternation, and the
  // first run is light.
  let last = r.len() - 1 - r.len() % 2;
  for back in [0, 2, 4, 6] {
    if (runs_fit(r, last - back - 8, STOP, 18)) {
      return last - back - 8;
    }
  }
  return -1;
}

// The symbol characters of the runs `r`, from the start pattern on.
function forward(r: [f64]): Read {
  let words: i32[] = [];
  let at = start_of(r);
  if (at < 0) {
    return no_read();
  }
  let left = 0.0;
  for i in 0..at {
    left += r[i];
  }
  let right = left + width_of(r, at);
  let sizes = Sizes { count: 0, samples: 0.0 };
  at += 8;
  // A row has 32 symbol characters at most.
  while (at + 8 < r.len() && words.len() <= 32) {
    if (words.len() > 0 && runs_fit(r, at, STOP, 18)) {
      return Read { words: words, whole: true, left: left, right: right + width_of(r, at) + r[at + 8], module: sizes.module() };
    }
    let word = character(r, at);
    words = words.append(word);
    sizes = sizes.with(word, width_of(r, at));
    right += width_of(r, at);
    at += 8;
  }
  return Read { words: words, whole: false, left: 0.0, right: 0.0, module: sizes.module() };
}

// The symbol characters of the runs `r`, from the stop pattern back, and
// the mean width of a module in those that read. The first entry is the
// right row indicator.
function backward(r: [f64]): (i32[], f64) {
  let words: i32[] = [];
  let sizes = Sizes { count: 0, samples: 0.0 };
  let at = stop_of(r) - 8;
  while (at >= 9 && words.len() < 32) {
    let word = character(r, at);
    words = words.append(word);
    sizes = sizes.with(word, width_of(r, at));
    at -= 8;
  }
  return (words, sizes.module());
}

// The line across the symbol of the start bar `s` and the stop bar `e`
// at the part `t` of the way along the two bars. It starts `before`
// modules before the middle of `s`, and it stops `after` modules after the
// middle of `e`. `turned` is true when the first end of `e` is opposite to
// the last end of `s`.
function across(s: Bar, e: Bar, turned: boolean, t: f64, before: f64, after: f64): (f64, f64, f64, f64) {
  let u = if (turned) { 1.0 - t } else { t };
  let ax = s.x0 + (s.x1 - s.x0) * t;
  let ay = s.y0 + (s.y1 - s.y0) * t;
  let bx = e.x0 + (e.x1 - e.x0) * u;
  let by = e.y0 + (e.y1 - e.y0) * u;
  let far = ((bx - ax) * (bx - ax) + (by - ay) * (by - ay)).sqrt();
  let dx = (bx - ax) / far;
  let dy = (by - ay) / far;
  // The width of a module on the line, at each bar.
  let first = before * s.module * ahead(s, dx, dy);
  let last = after * e.module * ahead(e, dx, dy);
  return (ax - dx * first, ay - dy * first, bx + dx * last, by + dy * last);
}

// The parts of the way from `a` to `a + d` between which the position is
// from `low` to `high`.
function inside(a: f64, d: f64, low: f64, high: f64): (f64, f64) {
  if (d == 0.0) {
    return (0.0, 1.0);
  }
  let first = (low - a) / d;
  let last = (high - a) / d;
  return (first.min(last), first.max(last));
}

// The symbol characters of the line from (x0, y0) to (x1, y1) of `g`,
// forward and then backward. The `module` of the result is that of the
// symbol characters backward when none reads forward. The scanner reads
// only the part of the line
// that is in the picture, because a symbol can touch a side of the picture.
function read_line(g: vision.Gray, least: i32, x0: f64, y0: f64, x1: f64, y1: f64): (Read, i32[]) {
  let (xa, xb) = inside(x0, x1 - x0, 0.5, g.width as f64 - 0.5);
  let (ya, yb) = inside(y0, y1 - y0, 0.5, g.height as f64 - 0.5);
  let from = xa.max(ya).max(0.0);
  let to = xb.min(yb).min(1.0);
  let none: i32[] = [];
  if (to <= from) {
    return (no_read(), none);
  }
  let dx = x1 - x0;
  let dy = y1 - y0;
  let r = bars.runs(g.line(x0 + dx * from, y0 + dy * from, x0 + dx * to, y0 + dy * to), least);
  let read = forward(r);
  // `left` and `right` are distances from the first point of the full line.
  let skip = from * (dx * dx + dy * dy).sqrt();
  if (read.whole) {
    return (Read { ...read, left: read.left + skip, right: read.right + skip }, none);
  }
  // A line with no start pattern has its module from the stop pattern back.
  let (behind, module) = backward(r);
  return (Read { ...read, module: if (read.module > 0.0) { read.module } else { module } }, behind);
}
```

### Votes

The left row indicator of a line gives its row: 3 times the number of the group of three rows, plus the cluster. When the left row indicator is not a pattern, the right row indicator gives the row.

A line can go across two rows, because the two wide bars give only its ends. The cluster of each symbol character gives the row modulo 3. When the cluster is not that of the row of the line, the symbol character goes to the row before or after it.

Each place of the symbol keeps one codeword and a count. A vote for the same codeword adds 1 to the count, and a vote for a different codeword subtracts 1. A count of 0 takes the new codeword. Thus the place has the codeword with more than half of the votes, when there is one.

A light mark on a symbol removes runs, and a line across it can have its two patterns and too few symbol characters. The symbol characters before the mark are in their columns from the left, and those after it are in their columns from the right. The symbol characters at the mark are no pattern of the standard, so they show where the mark is.

A place with no vote, or with a count of 0, is an erasure for the error correction: its place is known and its codeword is not.

```fern
<<votes>>=
// The value with the most entries in `counts`, or -1 when all are 0.
function most(counts: [i32]): i32 {
  let best = -1;
  let top = 0;
  for i in 0..counts.len() {
    if (counts[i] > top) {
      best = i;
      top = counts[i];
    }
  }
  return best;
}

// True when `word` is a row indicator.
function indicator(word: i32): boolean {
  return word >= 0 && word % 1024 < 900;
}

// What the row indicators of the lines give: the number of rows, the
// number of data columns and the error correction level. `rows` is 0 when
// the indicators do not give a symbol of the standard.
struct Shape { rows: i32, cols: i32, level: i32 }

// `counts` with one more for the entry `at`.
function counted(own counts: i32[], at: i32): i32[] {
  return counts.with(at, counts[at] + 1);
}

// `counts` with a vote of the row indicator `word`. `cluster` is 0 for a
// left indicator and 2 for a right indicator, because the right indicator
// of a cluster has what the left indicator of the cluster before it has.
// The three lists of `counts` are the number of groups of three rows, 3
// times the level plus the rows of the last group, and the number of data
// columns.
function tallied(own counts: i32[][], word: i32, cluster: i32): i32[][] {
  if (!indicator(word)) {
    return counts;
  }
  let what = (word / 1024 + cluster) % 3;
  let list = counts[what];
  return counts.with(what, counted(list, word % 1024 % 30));
}

// The shape that the most row indicators of `lines` give. The left
// indicator of a line is its first symbol character, and `rights` has the
// right indicator of each line, or -1.
function shape_of(lines: [Read], rights: [i32]): Shape {
  let counts = [__alloc_i32(30), __alloc_i32(30), __alloc_i32(30)];
  for i in 0..lines.len() {
    let left = if (lines[i].words.len() > 0) { lines[i].words[0] } else { -1 };
    counts = tallied(tallied(counts, left, 0), rights[i], 2);
  }
  let g = most(counts[0]);
  let l = most(counts[1]);
  let c = most(counts[2]);
  if (g < 0 || c < 0 || l < 0 || l > 26) {
    return Shape { rows: 0, cols: 0, level: 0 };
  }
  let rows = 3 * g + l % 3 + 1;
  if (rows < 3 || rows > 90 || rows * (c + 1) > 928) {
    return Shape { rows: 0, cols: 0, level: 0 };
  }
  return Shape { rows: rows, cols: c + 1, level: l / 3 };
}

// The row of the row indicator `word`, or -1 when `word` is not a row
// indicator of a symbol of `rows` rows.
function row_of(word: i32, rows: i32): i32 {
  if (!indicator(word)) {
    return -1;
  }
  let row = word % 1024 / 30 * 3 + word / 1024;
  return if (row < rows) { row } else { -1 };
}

// The codeword of each place, with its count.
struct Votes { words: i32[], counts: i32[] }

// `v` with a vote for the codeword `word` at the place `at`.
function (own v: Votes) vote(at: i32, word: i32): Votes {
  if (v.counts[at] == 0) {
    return Votes { words: v.words.with(at, word), counts: v.counts.with(at, 1) };
  }
  let step = if (v.words[at] == word) { 1 } else { -1 };
  return Votes { words: v.words, counts: v.counts.with(at, v.counts[at] + step) };
}

// `v` with the vote of the symbol character `word` of a line of the row
// `row`. `col` is its data column.
function (own v: Votes) place(s: Shape, row: i32, col: i32, word: i32): Votes {
  if (word < 0 || col < 0 || col >= s.cols) {
    return v;
  }
  // The row with the cluster of the symbol character: the row of the
  // line, the row after it or the row before it.
  let step = (word / 1024 - row % 3 + 3) % 3;
  let r = row + (if (step == 2) { -1 } else { step });
  if (r < 0 || r >= s.rows) {
    return v;
  }
  return v.vote(r * s.cols + col, word % 1024);
}

// The right row indicator of each line, or -1: the symbol character
// before the stop pattern.
function rights_of(lines: [Read], back: [i32[]]): i32[] {
  let out = __alloc_i32(lines.len());
  for i in 0..lines.len() {
    let n = lines[i].words.len();
    let word = if (lines[i].whole && n > 0) { lines[i].words[n - 1] } else if (back[i].len() > 0) { back[i][0] } else { -1 };
    out = out.with(i, word);
  }
  return out;
}

// `v` with the votes of a whole line of the row `row` that does not have
// `s.cols` data columns: a mark removed runs. The symbol characters before
// the first one that is no pattern are in their columns from the left row
// indicator. Those after the last one that is no pattern are in their
// columns from the right row indicator, which is the last entry of
// `words`. A line whose entries are all patterns gives no vote, because
// the place of its error is not known.
function (own v: Votes) parts(s: Shape, row: i32, words: [i32]): Votes {
  let n = words.len();
  let from = 1;
  while (from < n - 1 && words[from] >= 0) {
    from += 1;
  }
  let to = n - 2;
  while (to > from && words[to] >= 0) {
    to -= 1;
  }
  if (from == n - 1) {
    return v;
  }
  for j in 1..from {
    v = v.place(s, row, j - 1, words[j]);
  }
  for j in to + 1..n - 1 {
    v = v.place(s, row, s.cols - (n - 1 - j), words[j]);
  }
  return v;
}

// `v` with the votes of one line of the row `row`: the symbol characters
// `read` from the start pattern, and the symbol characters `back` from the
// stop pattern when the line is not whole.
function (own v: Votes) line(s: Shape, row: i32, read: Read, back: [i32]): Votes {
  let words = read.words;
  if (read.whole && words.len() != s.cols + 2) {
    return v.parts(s, row, words);
  }
  for j in 1..words.len().min(s.cols + 1) {
    v = v.place(s, row, j - 1, words[j]);
  }
  if (!read.whole) {
    for j in 1..back.len().min(s.cols + 1) {
      v = v.place(s, row, s.cols - j, back[j]);
    }
  }
  return v;
}

// The places of `v` that have no codeword: no vote, or as many votes
// against the codeword as for it.
function (v: Votes) unknown(): i32[] {
  let out: i32[] = [];
  for at in 0..v.counts.len() {
    if (v.counts[at] == 0) {
      out = out.append(at);
    }
  }
  return out;
}

// The votes for the codewords of the data columns of a symbol of the
// shape `s`, and the row of the first and of the last line that has a row.
function counted_votes(s: Shape, lines: [Read], back: [i32[]], rights: [i32]): (Votes, i32, i32) {
  let v = Votes { words: __alloc_i32(s.rows * s.cols), counts: __alloc_i32(s.rows * s.cols) };
  let first = -1;
  let last = -1;
  for i in 0..lines.len() {
    let words = lines[i].words;
    let row = if (words.len() > 0) { row_of(words[0], s.rows) } else { -1 };
    if (row < 0) {
      row = row_of(rights[i], s.rows);
    }
    if (row >= 0) {
      first = if (first < 0) { row } else { first };
      last = row;
      v = v.line(s, row, lines[i], back[i]);
    }
  }
  return (v, first, last);
}
```

### One pattern

A picture can have a symbol with only one pattern: the side of the picture cuts the other pattern off, or something is on top of it. A *compact* symbol has no stop pattern and no right row indicator: one bar comes after its data columns. The scanner reads such a symbol from each wide bar that is not in a symbol with two patterns.

The lines go at a right angle to the wide bar, as far as the widest symbol goes. The row indicators adjacent to the pattern give the row of each line. They also give the number of rows, the number of data columns and the error correction level, each in a third of the rows.

Most wide bars that are not in a symbol are other shapes of the picture. Thus the scanner reads 5 lines first, and it reads the other lines only when one of the 5 has a row indicator. One pattern is also less proof of a symbol than two patterns. Thus the repair must leave 2 check codewords or more with no use.

The scanner does not know where the opposite side of the symbol is. The corners come from the number of data columns and the width of a module. The symbol characters that read give that width: each one is 17 modules.

```fern
<<one pattern>>=
// The vector of 1 pixel at a right angle to the wide bar `b`, in the
// direction from the start pattern to the stop pattern.
function across_bar(b: Bar): (f64, f64) {
  let (dx, dy, length) = vector(b);
  let side = if (ahead(b, dy, -dx) > 0.0) { 1.0 } else { -1.0 };
  return (dy * side / length, -dx * side / length);
}

// `b` moved `modules` modules at a right angle to it, as the wide bar of
// the other pattern.
function moved(b: Bar, modules: f64): Bar {
  let (nx, ny) = across_bar(b);
  let far = modules * b.module * ahead(b, nx, ny);
  return Bar { ...b, stop: !b.stop, x0: b.x0 + nx * far, y0: b.y0 + ny * far, x1: b.x1 + nx * far, y1: b.y1 + ny * far };
}

// The width of a module on the lines `lines`, in pixels: the median of
// the lines that have one. The pattern of the wide bar `b` gives the width
// when no line has one.
function module_of(b: Bar, lines: [Read]): f64 {
  let wide: f64[] = [];
  for l in lines {
    if (l.module > 0.0) {
      wide = wide.append(l.module);
    }
  }
  let (nx, ny) = across_bar(b);
  return wide.median().unwrap_or(b.module * ahead(b, nx, ny));
}

// The entry `at` of `words`, or -1 when `words` is shorter.
function entry(words: [i32], at: i32): i32 {
  return if (at < words.len()) { words[at] } else { -1 };
}

// True when most lines of `lines` that have a left row indicator have a
// right row indicator after `cols` data columns. A line can be 2 rows from
// its first row there.
function has_right(lines: [Read], rows: i32, cols: i32): boolean {
  let with = 0;
  let total = 0;
  for l in lines {
    let row = row_of(entry(l.words, 0), rows);
    let right = row_of(entry(l.words, cols + 1), rows);
    if (row >= 0) {
      total += 1;
      if (right >= 0 && (right - row).abs() <= 2) {
        with += 1;
      }
    }
  }
  return 2 * with > total;
}

// The corners of a symbol that has only the pattern of the wide bar `b`,
// from the first end of the bar. The symbol goes from `left` modules to
// `right` modules from the middle of the bar, and a module is `module`
// pixels wide.
function beside(b: Bar, module: f64, left: f64, right: f64): (f64, f64)[] {
  let (nx, ny) = across_bar(b);
  let mx = nx * module;
  let my = ny * module;
  return [(b.x0 + mx * left, b.y0 + my * left), (b.x0 + mx * right, b.y0 + my * right), (b.x1 + mx * right, b.y1 + my * right), (b.x1 + mx * left, b.y1 + my * left)];
}

// The symbol that the lines from the one wide bar `b` give. The repair
// must leave 2 check codewords or more with no use, because one pattern
// is less proof of a symbol than two patterns.
function decoded_lone(b: Bar, lines: [Read], back: [i32[]]): Option[Symbol] {
  let Some((reading, first, last)) = reading_of(lines, back) else {
    return None;
  };
  if (reading.spare < 2) {
    return None;
  }
  let module = module_of(b, lines);
  // The start pattern, the left row indicator and the data columns.
  let wide = (17 * (reading.cols + 2)) as f64;
  // The middle of the wide bar is 3.5 modules into a stop pattern, which
  // has 14.5 modules after it and a right row indicator before it.
  if (b.stop) {
    return Some(Symbol { reading: reading, corners: from_top(beside(b, module, -20.5 - wide, 14.5), first, last) });
  }
  // A right row indicator and a stop pattern, or the one bar that a
  // compact symbol stops with.
  let rest = if (has_right(lines, reading.rows, reading.cols)) { 35.0 } else { 1.0 };
  // The middle of the wide bar is 4 modules into a start pattern.
  return Some(Symbol { reading: reading, corners: from_top(beside(b, module, -4.0, wide - 4.0 + rest), first, last) });
}

// True when one of 5 lines from the start bar `s` to the stop bar `e` has
// a row indicator: the right one when `right` is true, and the left one
// when it is not. Most wide bars that are not in a symbol have none.
function has_indicator(g: vision.Gray, least: i32, s: Bar, e: Bar, right: boolean): boolean {
  for i in 0..5 {
    let (x0, y0, x1, y1) = across(s, e, false, (i as f64 + 0.5) / 5.0, 12.0, 27.0);
    let (read, behind) = read_line(g, least, x0, y0, x1, y1);
    let words = if (right) { behind } else { read.words };
    if (words.len() > 0 && indicator(words[0])) {
      return true;
    }
  }
  return false;
}

// The symbol that has the pattern of the wide bar `b` and no other
// pattern. The lines go at a right angle to the bar, as far as the widest
// symbol goes: 30 data columns.
function read_lone(p: vision.Picture, least: i32, b: Bar): Option[Symbol] {
  let (_, _, length) = vector(b);
  let other = moved(b, if (b.stop) { -580.0 } else { 580.0 });
  let (s, e) = if (b.stop) { (other, b) } else { (b, other) };
  if (!has_indicator(p.gray, least, s, e, b.stop)) {
    return None;
  }
  let l = no_lines(length);
  for pass in 0..2 {
    l = l.read(p.gray, least, s, e, false, pass);
    if let Some(symbol) = decoded_lone(b, l.lines, l.back) {
      return Some(symbol);
    }
  }
  return None;
}

// `out` with the symbols that have one pattern only: each wide bar of
// `found` that is not in a symbol of `out`.
function with_lone(own out: Symbol[], picture: vision.Picture, found: [Bar], least: i32): Symbol[] {
  for b in found {
    if (!used(out, b)) {
      if (least == 0) {
        least = bars.contrast(picture.gray);
      }
      if let Some(symbol) = read_lone(picture, least, b) {
        out = out.append(symbol);
      }
    }
  }
  return out;
}
```

### Symbols

```fern
<<symbols>>=
// The largest number of lines across a symbol.
const MOST_LINES: i32 = 360;

// The point at the distance `far` along the line from (x0, y0) to
// (x1, y1).
function point(x0: f64, y0: f64, x1: f64, y1: f64, far: f64): (f64, f64) {
  let length = ((x1 - x0) * (x1 - x0) + (y1 - y0) * (y1 - y0)).sqrt();
  return (x0 + (x1 - x0) * far / length, y0 + (y1 - y0) * far / length);
}

// The point of the straight line through `a` and `b` at the part `t`. `a`
// is at the part `ta` and `b` is at the part `tb`.
function at_part(a: (f64, f64), ta: f64, b: (f64, f64), tb: f64, t: f64): (f64, f64) {
  let (ax, ay) = a;
  let (bx, by) = b;
  let k = (t - ta) / (tb - ta);
  return (ax + (bx - ax) * k, ay + (by - ay) * k);
}

// The four corners of the symbol, in the sequence of the lines: the two
// ends of the first line and then the two ends of the last line, as if a
// line was at each end of the wide bars. `lines` has two whole lines or
// more. The sides of the symbol on those lines give the corners.
function corners_of(s: Bar, e: Bar, turned: boolean, lines: [Read]): Option[(f64, f64)[]] {
  let n = lines.len();
  let first = 0;
  while (first < n && !lines[first].whole) {
    first += 1;
  }
  let last = n - 1;
  while (last > first && !lines[last].whole) {
    last -= 1;
  }
  if (last <= first) {
    return None;
  }
  let ta = (first as f64 + 0.5) / (n as f64);
  let tb = (last as f64 + 0.5) / (n as f64);
  let (ax0, ay0, ax1, ay1) = across(s, e, turned, ta, 12.0, 27.0);
  let (bx0, by0, bx1, by1) = across(s, e, turned, tb, 12.0, 27.0);
  let left_a = point(ax0, ay0, ax1, ay1, lines[first].left);
  let left_b = point(bx0, by0, bx1, by1, lines[last].left);
  let right_a = point(ax0, ay0, ax1, ay1, lines[first].right);
  let right_b = point(bx0, by0, bx1, by1, lines[last].right);
  return Some([at_part(left_a, ta, left_b, tb, 0.0), at_part(right_a, ta, right_b, tb, 0.0), at_part(right_a, ta, right_b, tb, 1.0), at_part(left_a, ta, left_b, tb, 1.0)]);
}

// What the lines `lines` across a symbol hold, and the row of the first
// and of the last line that has a row.
function reading_of(lines: [Read], back: [i32[]]): Option[(pdf417.Reading, i32, i32)] {
  let rights = rights_of(lines, back);
  let shape = shape_of(lines, rights);
  if (shape.rows == 0) {
    return None;
  }
  let (v, first, last) = counted_votes(shape, lines, back, rights);
  let Ok(reading) = pdf417.decode_codewords(v.words, shape.level, v.unknown()) else {
    return None;
  };
  return Some((pdf417.Reading { ...reading, rows: shape.rows, cols: shape.cols }, first, last));
}

// `c` in the sequence of a symbol whose lines go from the row `first` to
// the row `last`. The first line is at the top of the symbol when its row
// is the smaller.
function from_top(c: (f64, f64)[], first: i32, last: i32): (f64, f64)[] {
  return if (first <= last) { c } else { [c[3], c[2], c[1], c[0]] };
}

// What the lines `lines` across the symbol of the start bar `s` and the
// stop bar `e` give.
function decoded(s: Bar, e: Bar, turned: boolean, lines: [Read], back: [i32[]]): Option[Symbol] {
  let Some((reading, first, last)) = reading_of(lines, back) else {
    return None;
  };
  let Some(c) = corners_of(s, e, turned, lines) else {
    return None;
  };
  return Some(Symbol { reading: reading, corners: from_top(c, first, last) });
}

// What each line across a symbol gives, forward and backward.
struct Lines { lines: Read[], back: i32[][] }

// Lines with no symbol characters for a wide bar that is `length` pixels
// long: one line for each 1.5 pixels.
function no_lines(length: f64): Lines {
  let none: i32[] = [];
  let lines: Read[] = [];
  let back: i32[][] = [];
  for i in 0..((length / 1.5) as i32).max(4).min(MOST_LINES) {
    lines = lines.append(no_read());
    back = back.append(none);
  }
  return Lines { lines: lines, back: back };
}

// `l` with one line of each three from the start bar `s` to the stop bar
// `e` when `pass` is 0, and with the other lines when `pass` is 1.
function (own l: Lines) read(g: vision.Gray, least: i32, s: Bar, e: Bar, turned: boolean, pass: i32): Lines {
  let n = l.lines.len();
  let lines = l.lines;
  let back = l.back;
  for i in 0..n {
    if (i % 3 == 1 == (pass == 0)) {
      let (x0, y0, x1, y1) = across(s, e, turned, (i as f64 + 0.5) / (n as f64), 12.0, 27.0);
      let (read, behind) = read_line(g, least, x0, y0, x1, y1);
      back = back.with(i, behind);
      lines = lines.with(i, read);
    }
  }
  return Lines { lines: lines, back: back };
}

// The symbol of the start bar `s` and the stop bar `e`. The scanner reads
// one line of each three. When they do not decode, it reads the other
// lines also.
function read_pair(p: vision.Picture, least: i32, s: Bar, e: Bar): Option[Symbol] {
  let (sx, sy, sl) = vector(s);
  let (ex, ey, el) = vector(e);
  let turned = sx * ex + sy * ey < 0.0;
  let l = no_lines(sl.max(el));
  for pass in 0..2 {
    l = l.read(p.gray, least, s, e, turned, pass);
    if let Some(symbol) = decoded(s, e, turned, l.lines, l.back) {
      return Some(symbol);
    }
  }
  return None;
}

// True when the point (x, y) is in the symbol `s`.
function holds(s: Symbol, x: f64, y: f64): boolean {
  let inside = true;
  for k in 0..4 {
    let (ax, ay) = s.corners[k];
    let (bx, by) = s.corners[(k + 1) % 4];
    let (cx, cy) = s.corners[(k + 2) % 4];
    // The point and the next corner are on the same side of the line.
    let side = (bx - ax) * (y - ay) - (by - ay) * (x - ax);
    let own = (bx - ax) * (cy - ay) - (by - ay) * (cx - ax);
    inside = inside && side * own >= 0.0;
  }
  return inside;
}

// The stop bar of `found` that is nearest to the start bar `s` and can be
// opposite to it, or -1. `tried` has the stop bars that did not read.
function nearest(found: [Bar], s: Bar, tried: [boolean]): i32 {
  let best = -1;
  let near = 0.0;
  for j in 0..found.len() {
    if (found[j].stop && !tried[j]) {
      let far = opposite(s, found[j]);
      if (far > 0.0 && (best < 0 || far < near)) {
        best = j;
        near = far;
      }
    }
  }
  return best;
}

// Each symbol of a picture that `vision.picture` made.
pub function symbols_in(picture: vision.Picture): Symbol[] {
  let m = picture.mask;
  let gap = (m.width.min(m.height) / 135).max(2).min(8);
  let found = wide_bars(m, gap);
  let out: Symbol[] = [];
  let least = 0;
  for s in found {
    let seen = s.stop || used(out, s);
    let tried = __alloc_bool(found.len());
    while (!seen) {
      let j = nearest(found, s, tried);
      if (j < 0) {
        seen = true;
      } else {
        if (least == 0) {
          least = bars.contrast(picture.gray);
        }
        tried = tried.with(j, true);
        if let Some(symbol) = read_pair(picture, least, s, found[j]) {
          out = out.append(symbol);
          seen = true;
        }
      }
    }
  }
  return with_lone(out, picture, found, least);
}

// True when the middle of the wide bar `b` is in one of `symbols`.
function used(symbols: [Symbol], b: Bar): boolean {
  for symbol in symbols {
    if (holds(symbol, (b.x0 + b.x1) / 2.0, (b.y0 + b.y1) / 2.0)) {
      return true;
    }
  }
  return false;
}

// Each symbol of a grey picture.
pub function symbols(g: vision.Gray): Symbol[] {
  return symbols_in(vision.picture(g));
}
```
