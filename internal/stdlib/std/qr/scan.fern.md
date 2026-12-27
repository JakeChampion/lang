# QR code scanner

This module finds the QR code symbols in a picture and reads them. It finds the three finder patterns of a symbol and calculates the perspective of the symbol. Then it takes one sample for each module and gives the modules to `std/qr`.

## Model

`symbols(g)` takes a grey picture of `std/vision` and gives each symbol that it reads. `symbols_in(p)` takes a `vision.Picture`, for a program that gives one frame to two or more scanners.

A `Symbol` has the `Reading` of `std/qr` and the four corners of the symbol in the picture. The corners are in the sequence top left, top right, bottom right and bottom left of the symbol, so a caller can draw the outline.

The scanner does these steps.

1. It makes the dark and light pixels with `vision.levels`.
2. It looks along rows of the picture for the runs dark, light, dark, light, dark in the ratio 1:1:3:1:1. Each line through the middle of a finder pattern has these runs. It examines each candidate again down the column and along the diagonals.
3. It selects groups of three finder patterns that make a right angle with two equal sides.
4. It counts the modules of the timing patterns between the finder patterns. That count gives the size of the symbol.
5. It finds the fourth corner of the symbol, where the outer edges of two finder patterns cross. The four points give the perspective transform.
6. It examines the three finder patterns and the timing patterns through the transform. Shapes that are not finder patterns, or a size that is not correct, stop here.
7. For a symbol of version 2 or more, it looks for the alignment pattern near the fourth corner. That pattern gives a better transform.
8. It reads the brightness at the middle of each module, between the pixels, and decodes the modules.
9. It does not use a finder pattern in a symbol that it read for a second symbol. Such a shape is a part of the data of that symbol.

## Contracts

- A module must be 2 pixels wide or more. The symbol can have any rotation, and it can be in a mirror.
- The symbol must be dark on a light background, with a quiet zone around the finder patterns.
- When `symbols` finds a finder pattern and reads no symbol with `vision.levels`, it tries again with `vision.levels_global`. One level for the full picture is better for a picture with much noise.
- A corner of a `Symbol` is accurate to one module.
- A group of finder patterns that does not decode gives no symbol. The scanner gives no partial result and no error.
- One transform gives the position of each module. A symbol on a surface that is not flat can fail.
- The scanner has limits, so a picture with many shapes cannot use an unlimited time. It makes groups from the 48 finder patterns that the most rows gave, and it tries the 16 best groups.

## Executable example

```fern test name=std-qr-scan-example
import "std/qr";
import "std/qr/scan";
import "std/utf8";
import "std/vision";

function main(): i32 {
  let Ok(code) = qr.encode("fern".as_bytes(), qr.Ecc.Medium) else { return 1; };
  // Draw the symbol with 4 pixels for each module and a border of 16 pixels.
  let side = code.size * 4 + 32;
  let pixels = __alloc_u8(side * side);
  for y in 0..side {
    for x in 0..side {
      let dark = code.dark((x - 16) / 4, (y - 16) / 4) && x >= 16 && y >= 16;
      pixels = pixels.with(y * side + x, (if (dark) { 20 } else { 230 }) as u8);
    }
  }
  let Some(picture) = vision.gray(side, side, pixels) else { return 2; };
  let found = scan.symbols(picture);
  if (found.len() != 1) { return 3; }
  if (utf8.from_bytes_lossy(found[0].reading.message.bytes()) != "fern") { return 4; }
  let (x, y) = found[0].corners[0];
  if ((x - 16.0).abs() > 1.0 || (y - 16.0).abs() > 1.0) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<finder patterns>>

<<groups>>

<<size>>

<<fourth corner>>

<<alignment pattern>>

<<read>>
```

### Introduction

```fern
<<introduction>>=
// Find the QR code symbols in a picture and read them.

import "std/f64";
import "std/i32";
import "std/option";
import "std/qr";
import "std/vision";
```

### Types

```fern
<<types>>=
// A symbol in a picture. `corners` has the top left, top right, bottom
// right and bottom left corner of the symbol, as points of the picture.
pub struct Symbol { reading: qr.Reading, corners: (f64, f64)[] }

// The middle of a finder pattern, the width of a module there, and the
// number of rows that gave it.
struct Finder { x: f64, y: f64, module: f64, count: i32 }
```

### Finder patterns

Each line through the middle of a finder pattern crosses five runs. They are the dark ring, the light ring, the dark middle of 3 modules, the light ring and the dark ring. The scanner keeps the last five runs of each row. When a dark run ends and the five runs have the ratio 1:1:3:1:1, the middle run is a candidate. `run_end` of `std/vision` finds the end of a run 16 pixels at a time.

A candidate must have the same ratio down its column, along its row again, and along one of its two diagonals. The second and the third examination also move the middle of the candidate to the middle of the pattern.

A row crosses the middle 3 modules of a pattern, so the rows of one pattern are near each other. A candidate is open while a later row can cross it. The scanner compares a new candidate only with the open ones. When a candidate is not open any longer, it is a finder pattern if two rows or more gave it.

```fern
<<finder patterns>>=
// True when `count` pixels are `n` modules, for a module of `module / 256`
// pixels. The tolerance is half a module for each module of the run, and
// half a pixel for the edges of the run.
function wide(count: i32, n: i32, module: i32): boolean {
  return count > 0 && ((count << 8) - n * module).abs() <= n * (module / 2) + 128;
}

// True when five runs have the ratio 1:1:3:1:1.
function finder_ratio(r0: i32, r1: i32, r2: i32, r3: i32, r4: i32): boolean {
  let total = r0 + r1 + r2 + r3 + r4;
  if (total < 7) {
    return false;
  }
  let module = (total << 8) / 7;
  if (!wide(r0, 1, module) || !wide(r1, 1, module)) {
    return false;
  }
  if (!wide(r3, 1, module) || !wide(r4, 1, module)) {
    return false;
  }
  return wide(r2, 3, module);
}

// The number of pixels with the color `dark` from (x, y) along the step
// (dx, dy). It stops at the edge of the picture, and at `most + 1`.
function run(m: vision.Mask, x: i32, y: i32, dx: i32, dy: i32, dark: boolean, most: i32): i32 {
  let n = 0;
  let px = x;
  let py = y;
  while (n <= most && px >= 0 && py >= 0 && px < m.width && py < m.height && m.dark[py * m.width + px] != 0u8 == dark) {
    n += 1;
    px += dx;
    py += dy;
  }
  return n;
}

// Examines the finder pattern through the dark pixel (x, y) along the step
// (dx, dy). `middle` and `total` are the middle run and the sum of the runs
// of the row that gave the candidate. The result is the distance in steps
// from (x, y) to the middle of the pattern. A row and a column through the
// middle of a pattern have the same length, at each rotation. A diagonal
// does not, so its sum has no limit.
function cross(m: vision.Mask, x: i32, y: i32, dx: i32, dy: i32, middle: i32, total: i32): Option[f64] {
  let b2 = run(m, x, y, -dx, -dy, true, total);
  let b1 = run(m, x - b2 * dx, y - b2 * dy, -dx, -dy, false, middle);
  let b0 = run(m, x - (b2 + b1) * dx, y - (b2 + b1) * dy, -dx, -dy, true, middle);
  let f2 = run(m, x + dx, y + dy, dx, dy, true, total);
  let f1 = run(m, x + (1 + f2) * dx, y + (1 + f2) * dy, dx, dy, false, middle);
  let f0 = run(m, x + (1 + f2 + f1) * dx, y + (1 + f2 + f1) * dy, dx, dy, true, middle);
  let sum = b0 + b1 + b2 + f2 + f1 + f0;
  if (dx * dy == 0 && 5 * (sum - total).abs() >= 2 * total) {
    return None;
  }
  if (!finder_ratio(b0, b1, b2 + f2, f1, f0)) {
    return None;
  }
  return Some((f2 - b2 + 2) as f64 / 2.0);
}

// The scanner keeps this number of open candidates at most. A picture with
// more shapes than this cannot use an unlimited time.
const CANDIDATES: i32 = 1024;

// The scanner makes groups from this number of finder patterns at most.
const STRONGEST: i32 = 48;

// Adds a finder pattern to `found`, or adds it to the pattern of `found`
// that is at the same place.
function merged(own found: Finder[], x: f64, y: f64, module: f64): Finder[] {
  for i in 0..found.len() {
    let f = found[i];
    if ((f.x - x).abs() <= module && (f.y - y).abs() <= module && (f.module - module).abs() <= f.module.max(1.0)) {
      let k = f.count as f64;
      return found.with(i, Finder { x: (f.x * k + x) / (k + 1.0), y: (f.y * k + y) / (k + 1.0), module: (f.module * k + module) / (k + 1.0), count: f.count + 1 });
    }
  }
  if (found.len() >= CANDIDATES) {
    return found;
  }
  return found.append(Finder { x: x, y: y, module: module, count: 1 });
}

// Examines the candidate whose five runs end before column `end` of row
// `y`. `tail` is the sum of the last two runs.
function confirm(m: vision.Mask, end: i32, y: i32, middle: i32, tail: i32, total: i32, own found: Finder[]): Finder[] {
  let x = end - tail - (middle + 1) / 2;
  let Some(down) = cross(m, x, y, 0, 1, middle, total) else {
    return found;
  };
  let cy = y as f64 + down;
  let Some(along) = cross(m, x, cy as i32, 1, 0, middle, total) else {
    return found;
  };
  let cx = x as f64 + along;
  if let None = cross(m, cx as i32, cy as i32, 1, 1, middle, total) {
    // Damage to a corner of the pattern changes one diagonal only.
    if let None = cross(m, cx as i32, cy as i32, 1, -1, middle, total) {
      return found;
    }
  }
  return merged(found, cx, cy, total as f64 / 7.0);
}

// The finder patterns that row `y` crosses, added to `found`.
function scan_row(m: vision.Mask, y: i32, own found: Finder[]): Finder[] {
  let r0 = 0;
  let r1 = 0;
  let r2 = 0;
  let r3 = 0;
  // The row starts with a light run, which can have no pixels.
  let start = 0;
  let dark = false;
  while (start < m.width) {
    let end = m.run_end(start, y, dark);
    let r4 = end - start;
    if (dark && finder_ratio(r0, r1, r2, r3, r4)) {
      found = confirm(m, end, y, r2, r3 + r4, r0 + r1 + r2 + r3 + r4, found);
    }
    r0 = r1;
    r1 = r2;
    r2 = r3;
    r3 = r4;
    start = end;
    dark = !dark;
  }
  return found;
}

// `strong` with `f` added. The patterns are in the sequence of their
// counts, from the largest, and the list keeps `STRONGEST` patterns.
function with_finder(own strong: Finder[], f: Finder): Finder[] {
  if (strong.len() == STRONGEST) {
    if (strong[STRONGEST - 1].count >= f.count) {
      return strong;
    }
    strong = strong.with(STRONGEST - 1, f);
  } else {
    strong = strong.append(f);
  }
  let at = strong.len() - 1;
  while (at > 0 && strong[at - 1].count < f.count) {
    strong = strong.with(at, strong[at - 1]);
    at -= 1;
  }
  return strong.with(at, f);
}

// Moves the candidates that no row after row `y` can cross from `open` to
// `strong`. A row crosses the middle 3 modules of a pattern. A candidate
// that only one row gave is not a finder pattern.
function settled(own open: Finder[], y: f64, own strong: Finder[]): (Finder[], Finder[]) {
  let still: Finder[] = [];
  for f in open {
    if (f.y + 2.0 * f.module + 1.0 >= y) {
      still = still.append(f);
    } else if (f.count >= 2) {
      strong = with_finder(strong, f);
    }
  }
  return (still, strong);
}

// The finder patterns of the picture that two rows or more gave. When the
// picture has many, the result has the patterns that the most rows gave.
function finders(m: vision.Mask): Finder[] {
  let open: Finder[] = [];
  let strong: Finder[] = [];
  let step = if (m.height < 240) { 1 } else { 2 };
  let y = step - 1;
  while (y < m.height) {
    let (still, done) = settled(scan_row(m, y, open), y as f64, strong);
    open = still;
    strong = done;
    y += step;
  }
  let (_, done) = settled(open, f64.INFINITY, strong);
  return done;
}
```

### Groups

The three finder patterns of a symbol make a right angle with two equal sides. For the squares `a`, `b` and `c` of the three distances, with `c` the largest, a correct group has `c = 2a = 2b`. The score of a group is how far it is from that, and the scanner tries the groups from the best score.

The pattern opposite the longest side is the top left one. The sign of a cross product tells the top right pattern from the bottom left one. A symbol in a mirror gets the two exchanged, and `std/qr` reads such a symbol.

```fern
<<groups>>=
// Three finder patterns, as indexes: `corner` is opposite the longest
// side. A lower score is a better right angle.
struct Group { score: f64, corner: i32, p: i32, q: i32 }

// A group does not decode when its score is this or more.
const WORST: f64 = 0.9;

// The scanner tries this number of groups at most.
const TRIES: i32 = 16;

// The scanner keeps this number of groups at most.
const GROUPS: i32 = 64;

function distance2(a: Finder, b: Finder): f64 {
  return (a.x - b.x) * (a.x - b.x) + (a.y - b.y) * (a.y - b.y);
}

// The group of the patterns i, j and k, or None when it cannot be a symbol.
function group(found: Finder[], i: i32, j: i32, k: i32): Option[Group] {
  let least = found[i].module.min(found[j].module).min(found[k].module);
  let most = found[i].module.max(found[j].module).max(found[k].module);
  if (most > least * 2.5) {
    return None;
  }
  let ij = distance2(found[i], found[j]);
  let ik = distance2(found[i], found[k]);
  let jk = distance2(found[j], found[k]);
  let c = ij.max(ik).max(jk);
  // The two sides at the corner.
  let (corner, a, b, p, q) = if (jk == c) { (i, ij, ik, j, k) } else if (ik == c) { (j, ij, jk, i, k) } else { (k, ik, jk, i, j) };
  let score = ((c - 2.0 * a).abs() + (c - 2.0 * b).abs()) / c;
  // The middles of two finder patterns are 14 modules or more apart.
  if (score >= WORST || a.min(b) < 100.0 * least * least) {
    return None;
  }
  return Some(Group { score: score, corner: corner, p: p, q: q });
}

// `groups` with `g` added, in the sequence of the scores. The list keeps
// the `GROUPS` best groups.
function with_group(own groups: Group[], g: Group): Group[] {
  if (groups.len() == GROUPS) {
    if (groups[GROUPS - 1].score <= g.score) {
      return groups;
    }
    groups = groups.with(GROUPS - 1, g);
  } else {
    groups = groups.append(g);
  }
  let at = groups.len() - 1;
  while (at > 0 && groups[at - 1].score > g.score) {
    groups = groups.with(at, groups[at - 1]);
    at -= 1;
  }
  return groups.with(at, g);
}

// The groups of three finder patterns, from the best score.
function groups_of(found: Finder[]): Group[] {
  let out: Group[] = [];
  for i in 0..found.len() {
    for j in i + 1..found.len() {
      for k in j + 1..found.len() {
        if let Some(g) = group(found, i, j, k) {
          out = with_group(out, g);
        }
      }
    }
  }
  return out;
}
```

### Size

The width of a module at a finder pattern comes from a walk along a line through the middle of the pattern. The walk from the middle to the outer edge crosses the dark middle, the light ring and the dark ring. The two walks in opposite directions are 7 modules.

Row 6 and column 6 of a symbol have the timing patterns: modules that alternate between the finder patterns. The timing pattern continues the dark ring of a finder pattern. Thus the walk also gives the distance from the middle of a finder pattern to the timing pattern.

Along that line from one finder pattern to the next, the color changes `size - 13` times. This count gives the size of a large symbol with no error. A division of a distance by the width of a module does not.

```fern
<<size>>=
// The distances from (x, y) along the unit step (ux, uy) to the start and
// to the end of the third run: the walk crosses the dark middle, the light
// ring and the dark ring. They are negative when the walk does not end in
// `limit` pixels.
function dark_ring(m: vision.Mask, x: f64, y: f64, ux: f64, uy: f64, limit: f64): (f64, f64) {
  let changes = 0;
  let dark = true;
  let start = 0.0;
  let d = 0.0;
  while (d < limit) {
    let now = m.at((x + d * ux).floor() as i32, (y + d * uy).floor() as i32);
    if (now != dark) {
      changes += 1;
      dark = now;
      if (changes == 2) {
        start = d;
      }
      if (changes == 3) {
        return (start, d);
      }
    }
    d += 0.25;
  }
  return (-1.0, -1.0);
}

// The width of a module at the finder pattern `f` along the unit step
// (ux, uy).
function module_along(m: vision.Mask, f: Finder, ux: f64, uy: f64): f64 {
  let limit = f.module * 8.0;
  let (_, ahead) = dark_ring(m, f.x, f.y, ux, uy, limit);
  let (_, back) = dark_ring(m, f.x, f.y, -ux, -uy, limit);
  if (ahead < 0.0 || back < 0.0) {
    return f.module;
  }
  return (ahead + back) / 7.0;
}

// The distance from the middle of the finder pattern `f` along the unit
// step (ux, uy) to the middle of its dark ring.
function ring_middle_along(m: vision.Mask, f: Finder, ux: f64, uy: f64): f64 {
  let (start, end) = dark_ring(m, f.x, f.y, ux, uy, f.module * 8.0);
  if (end < 0.0) {
    return 3.0 * f.module;
  }
  return (start + end) / 2.0;
}

// The number of times that the color changes from (x0, y0) to (x1, y1).
function changes(m: vision.Mask, x0: f64, y0: f64, x1: f64, y1: f64): i32 {
  let dx = x1 - x0;
  let dy = y1 - y0;
  let steps = (dx * dx + dy * dy).sqrt().ceil() as i32;
  let count = 0;
  let dark = m.at(x0.floor() as i32, y0.floor() as i32);
  for i in 1..steps + 1 {
    let t = i as f64 / (steps as f64);
    let now = m.at((x0 + dx * t).floor() as i32, (y0 + dy * t).floor() as i32);
    if (now != dark) {
      count += 1;
      dark = now;
    }
  }
  return count;
}

function permitted(size: i32): boolean {
  return size >= 21 && size <= 177 && size % 4 == 1;
}

// The size of the symbol from the timing pattern between the finder
// patterns `a` and `b`. (ux, uy) is the unit step from the top left finder
// pattern to the third finder pattern.
function timing_size(m: vision.Mask, a: Finder, b: Finder, ux: f64, uy: f64): i32 {
  let to_a = ring_middle_along(m, a, ux, uy);
  let to_b = ring_middle_along(m, b, ux, uy);
  return 13 + changes(m, a.x + to_a * ux, a.y + to_a * uy, b.x + to_b * ux, b.y + to_b * uy);
}

// `sizes` with the permitted sizes that are nearest to `estimate`: the
// estimate, or the permitted size below it and the one above it.
function with_estimate(own sizes: i32[], estimate: i32): i32[] {
  let below = 17 + (estimate - 17) / 4 * 4;
  let first = if (estimate - below > 2) { below + 4 } else { below };
  let second = if (first == below) { below + 4 } else { below };
  for size in [first, second] {
    if (permitted(size) && !sizes.contains(size) && (size == estimate || !permitted(estimate))) {
      sizes = sizes.append(size);
    }
  }
  return sizes;
}

// The sizes to try for the symbol with the finder patterns `tl`, `tr` and
// `bl`, the best one first.
function sizes(m: vision.Mask, tl: Finder, tr: Finder, bl: Finder): i32[] {
  let across = distance2(tl, tr).sqrt();
  let down = distance2(tl, bl).sqrt();
  let rx = (tr.x - tl.x) / across;
  let ry = (tr.y - tl.y) / across;
  let dx = (bl.x - tl.x) / down;
  let dy = (bl.y - tl.y) / down;
  let out = with_estimate([], timing_size(m, tl, tr, dx, dy));
  out = with_estimate(out, timing_size(m, tl, bl, rx, ry));
  // The distance between two finder patterns is `size - 7` modules.
  let wide = (module_along(m, tl, rx, ry) + module_along(m, tr, rx, ry)) / 2.0;
  let high = (module_along(m, tl, dx, dy) + module_along(m, bl, dx, dy)) / 2.0;
  let modules = (across / wide + down / high) / 2.0;
  return with_estimate(out, 7 + modules.round() as i32);
}
```

### Fourth corner

The bottom right corner of a symbol has no finder pattern. The right edge of the symbol continues the right edge of the top right finder pattern. The bottom edge continues the bottom edge of the bottom left finder pattern. The scanner finds points on each of those two edges of the finder patterns and puts a line through them. The two lines cross at the corner of the symbol.

```fern
<<fourth corner>>=
// A line as a point and a step.
struct Line { x: f64, y: f64, dx: f64, dy: f64 }

// The distance from (x, y) along the unit step (ux, uy) to the first light
// pixel after a dark pixel, from the distance `from` to the distance `to`.
// It is negative when the walk has no such pixel.
function leave(m: vision.Mask, x: f64, y: f64, ux: f64, uy: f64, from: f64, to: f64): f64 {
  let d = from;
  let dark = false;
  while (d < to) {
    let now = m.at((x + d * ux).floor() as i32, (y + d * uy).floor() as i32);
    if (dark && !now) {
      return d;
    }
    dark = now;
    d += 0.25;
  }
  return -1.0;
}

// The line that best fits the distances `out[i]` at the positions
// `along[i]`: the distance at position 0, and the change of the distance
// for each unit of position.
function fit(along: f64[], out: f64[]): (f64, f64) {
  let n = along.len() as f64;
  let sa = 0.0;
  let so = 0.0;
  let saa = 0.0;
  let sao = 0.0;
  for i in 0..along.len() {
    sa += along[i];
    so += out[i];
    saa += along[i] * along[i];
    sao += along[i] * out[i];
  }
  let below = n * saa - sa * sa;
  if (below == 0.0) {
    return (so / n, 0.0);
  }
  let slope = (n * sao - sa * so) / below;
  return ((so - slope * sa) / n, slope);
}

// The index of the point that is farthest from the line.
function farthest(along: f64[], out: f64[], at: f64, slope: f64): i32 {
  let worst = 0;
  for i in 1..along.len() {
    if ((out[i] - at - slope * along[i]).abs() > (out[worst] - at - slope * along[worst]).abs()) {
      worst = i;
    }
  }
  return worst;
}

// `values` with no item `at`.
function without(values: f64[], at: i32): f64[] {
  let out: f64[] = [];
  for i in 0..values.len() {
    if (i != at) {
      out = out.append(values[i]);
    }
  }
  return out;
}

// The outer edge of the finder pattern `f`. (ox, oy) is the unit step out
// of the symbol through that edge, and (ax, ay) is the unit step along it.
function finder_edge(m: vision.Mask, f: Finder, ox: f64, oy: f64, ax: f64, ay: f64): Option[Line] {
  let out_module = module_along(m, f, ox, oy);
  let along_module = module_along(m, f, ax, ay);
  let along: f64[] = [];
  let out: f64[] = [];
  // The dark ring is from 2.5 to 3.5 modules from the middle.
  for j in -6..7 {
    let a = j as f64 * 0.5 * along_module;
    let d = leave(m, f.x + a * ax, f.y + a * ay, ox, oy, 2.2 * out_module, 5.0 * out_module);
    if (d >= 0.0) {
      along = along.append(a);
      out = out.append(d);
    }
  }
  if (along.len() < 6) {
    return None;
  }
  // Remove the point that is farthest from the line, while one is far.
  for _ in 0..4 {
    let (at, slope) = fit(along, out);
    let worst = farthest(along, out, at, slope);
    if (along.len() > 6 && (out[worst] - at - slope * along[worst]).abs() > 0.25 * out_module) {
      along = without(along, worst);
      out = without(out, worst);
    }
  }
  let (at, slope) = fit(along, out);
  return Some(Line { x: f.x + at * ox, y: f.y + at * oy, dx: ax + slope * ox, dy: ay + slope * oy });
}

// The point where two lines cross.
function crossing(a: Line, b: Line): Option[(f64, f64)] {
  let below = a.dx * b.dy - a.dy * b.dx;
  if (below.abs() < 0.000001) {
    return None;
  }
  let t = ((b.x - a.x) * b.dy - (b.y - a.y) * b.dx) / below;
  return Some((a.x + t * a.dx, a.y + t * a.dy));
}

// The bottom right corner of the symbol with the finder patterns `tl`,
// `tr` and `bl`.
function fourth_corner(m: vision.Mask, tl: Finder, tr: Finder, bl: Finder): Option[(f64, f64)] {
  let across = distance2(tl, tr).sqrt();
  let down = distance2(tl, bl).sqrt();
  let rx = (tr.x - tl.x) / across;
  let ry = (tr.y - tl.y) / across;
  let dx = (bl.x - tl.x) / down;
  let dy = (bl.y - tl.y) / down;
  let right = finder_edge(m, tr, rx, ry, dx, dy)?;
  let bottom = finder_edge(m, bl, dx, dy, rx, ry)?;
  return crossing(right, bottom);
}
```

### Alignment pattern

A symbol of version 2 or more has an alignment pattern. Its middle is 6.5 modules from the bottom edge and from the right edge. It is a dark module in a light ring in a dark ring. Dark modules of the data can touch the dark ring. Thus the scanner looks for the runs light, dark, light of one module each, and examines the column of each candidate.

The scanner looks in a square around the place that the fourth corner gives. The transform through that corner gives the width of a module there. The square grows when it has no candidate.

```fern
<<alignment pattern>>=
// True when three runs are one module each.
function ring(r0: i32, r1: i32, r2: i32, module: f64): boolean {
  let slack = module / 2.0;
  return (r0 as f64 - module).abs() < slack && (r1 as f64 - module).abs() < slack && (r2 as f64 - module).abs() < slack;
}

// The middle of the alignment pattern through the dark pixel (x, y), from
// the runs of its column. None when the column does not have the pattern.
function ring_middle(m: vision.Mask, x: i32, y: i32, module: f64): Option[f64] {
  let most = (module * 2.0).ceil() as i32;
  let up = run(m, x, y, 0, -1, true, most);
  let above = run(m, x, y - up, 0, -1, false, most);
  let below_middle = run(m, x, y + 1, 0, 1, true, most);
  let below = run(m, x, y + 1 + below_middle, 0, 1, false, most);
  if (!ring(above, up + below_middle, below, module)) {
    return None;
  }
  return Some(y as f64 + (below_middle - up + 2) as f64 / 2.0);
}

// The alignment patterns that row `y` crosses from column `x0` to column
// `x1`: the one nearest to (px, py), or `best`.
function ring_row(m: vision.Mask, y: i32, x0: i32, x1: i32, module: f64, px: f64, py: f64, best: Option[(f64, f64)]): Option[(f64, f64)] {
  let out = best;
  let row = y * m.width;
  let r0 = 0;
  let r1 = 0;
  let r2 = 0;
  let dark = m.dark[row + x0] != 0u8;
  for x in x0..x1 {
    let now = m.dark[row + x] != 0u8;
    if (now == dark) {
      r2 += 1;
    } else {
      // A light run ended: the three runs are light, dark, light.
      if (!dark && ring(r0, r1, r2, module)) {
        let cx = x - r2 - (r1 + 1) / 2;
        if let Some(cy) = ring_middle(m, cx, y, module) {
          out = nearer(out, (x - r2) as f64 - r1 as f64 / 2.0, cy, px, py);
        }
      }
      r0 = r1;
      r1 = r2;
      r2 = 1;
      dark = now;
    }
  }
  return out;
}

// The point (x, y), or `best` when that one is nearer to (px, py).
function nearer(best: Option[(f64, f64)], x: f64, y: f64, px: f64, py: f64): Option[(f64, f64)] {
  if let Some((bx, by)) = best {
    if ((bx - px) * (bx - px) + (by - py) * (by - py) <= (x - px) * (x - px) + (y - py) * (y - py)) {
      return best;
    }
  }
  return Some((x, y));
}

// The middle of the alignment pattern near (px, py), for a module of
// `module` pixels.
function alignment(m: vision.Mask, px: f64, py: f64, module: f64): Option[(f64, f64)] {
  for reach in [4.0, 8.0, 16.0] {
    let x0 = ((px - reach * module).floor() as i32).max(0);
    let x1 = ((px + reach * module).ceil() as i32).min(m.width);
    let y0 = ((py - reach * module).floor() as i32).max(0);
    let y1 = ((py + reach * module).ceil() as i32).min(m.height);
    let best: Option[(f64, f64)] = None;
    if (x1 - x0 >= 3) {
      for y in y0..y1 {
        best = ring_row(m, y, x0, x1, module, px, py, best);
      }
    }
    if let Some(_) = best {
      return best;
    }
  }
  return None;
}
```

### Read

The middles of the finder patterns are 3.5 modules from the edges of the symbol. With a fourth point they are four points of the symbol and of the picture, which give the perspective transform. The scanner tries three fourth points in sequence: the alignment pattern, the fourth corner, and the point that completes a parallelogram. It does not try the parallelogram when the alignment pattern is less than a module from the place that the fourth corner gives.

Before the scanner reads each module, it reads the three finder patterns and the two timing patterns through the transform. More than an eighth of incorrect modules in the finder patterns shows a group of shapes that are not finder patterns. More than a quarter in the timing patterns shows a size that is not correct. This examination is 157 samples for the smallest symbol, where a full read of a large symbol is more than 30000 samples and a decode.

The search for the alignment pattern looks at each pixel of a square around the fourth corner, so it comes after that examination. The scanner searches only when the transform through the fourth corner, or the one of the parallelogram, shows these patterns.

The data of a large symbol can have shapes with the runs of a finder pattern. After the scanner reads a symbol, it ignores each finder pattern in the four corners of that symbol.

```fern
<<read>>=
// Whether the module in column `u` and row `v` is dark: the brightness at
// its middle, through the transform `t` from modules to pixels.
function dark_module(p: vision.Picture, t: vision.Transform, u: i32, v: i32): boolean {
  let (x, y) = t.map(u as f64 + 0.5, v as f64 + 0.5);
  // The pixels `level - 1` and `level` are on the two sides of a level.
  return p.gray.sample(x, y) < p.levels.at(x.floor() as i32, y.floor() as i32) as f64 - 0.5;
}

// The modules of a symbol of `size` modules.
function sample(p: vision.Picture, t: vision.Transform, size: i32): boolean[] {
  let out = __alloc_bool(size * size);
  for v in 0..size {
    for u in 0..size {
      if (dark_module(p, t, u, v)) {
        out = out.with(v * size + u, true);
      }
    }
  }
  return out;
}

// Whether the module in column `u` and row `v` of a finder pattern is dark.
function finder_module(u: i32, v: i32): boolean {
  let ring = u == 0 || u == 6 || v == 0 || v == 6;
  return ring || u >= 2 && u <= 4 && v >= 2 && v <= 4;
}

// The number of modules that are not correct in the finder pattern with
// its first module in column `left` and row `top`.
function finder_errors(p: vision.Picture, t: vision.Transform, left: i32, top: i32): i32 {
  let errors = 0;
  for v in 0..7 {
    for u in 0..7 {
      if (dark_module(p, t, left + u, top + v) != finder_module(u, v)) {
        errors += 1;
      }
    }
  }
  return errors;
}

// The number of modules that are not correct in the two timing patterns of
// a symbol of `size` modules.
function timing_errors(p: vision.Picture, t: vision.Transform, size: i32): i32 {
  let errors = 0;
  for k in 8..size - 8 {
    let dark = k % 2 == 0;
    if (dark_module(p, t, k, 6) != dark) {
      errors += 1;
    }
    if (dark_module(p, t, 6, k) != dark) {
      errors += 1;
    }
  }
  return errors;
}

// Whether the transform `t` shows the finder patterns and the timing
// patterns of a symbol of `size` modules. Shapes that are not finder
// patterns, or a size that is not correct, stop here, before the scanner
// reads each module of a symbol.
function shows_patterns(p: vision.Picture, t: vision.Transform, size: i32): boolean {
  let errors = finder_errors(p, t, 0, 0) + finder_errors(p, t, size - 7, 0) + finder_errors(p, t, 0, size - 7);
  // An eighth of the 147 modules, and a quarter of the timing patterns.
  return errors <= 18 && timing_errors(p, t, size) * 4 <= 2 * (size - 16);
}

// The transform from the modules of a symbol of `size` modules to the
// pixels that moves the middles of the finder patterns to `tl`, `tr` and
// `bl`, and the module point (u, u) to (x, y).
function transform(tl: Finder, tr: Finder, bl: Finder, size: i32, u: f64, x: f64, y: f64): Option[vision.Transform] {
  let far = size as f64 - 3.5;
  return vision.quad_to_quad([(3.5, 3.5), (far, 3.5), (u, u), (3.5, far)], [(tl.x, tl.y), (tr.x, tr.y), (x, y), (bl.x, bl.y)]);
}

// The transform `t`, when it shows the patterns of a symbol of `size`
// modules.
function shown(p: vision.Picture, size: i32, t: Option[vision.Transform]): Option[vision.Transform] {
  let found = t?;
  return if (shows_patterns(p, found, size)) { Some(found) } else { None };
}

// The transform through the alignment pattern near the place that the
// transform `guess` gives, and whether that place is less than a module
// from the pattern.
function through_alignment(m: vision.Mask, tl: Finder, tr: Finder, bl: Finder, size: i32, guess: vision.Transform): Option[(vision.Transform, boolean)] {
  let s = size as f64;
  let (px, py) = guess.map(s - 6.5, s - 6.5);
  // Perspective changes the width of a module across the symbol.
  let (qx, qy) = guess.map(s - 5.5, s - 5.5);
  let module = ((qx - px) * (qx - px) + (qy - py) * (qy - py)).sqrt() / 2.0.sqrt();
  let (ax, ay) = alignment(m, px, py, module)?;
  let near = (ax - px) * (ax - px) + (ay - py) * (ay - py) < module * module;
  return Some((transform(tl, tr, bl, size, s - 6.5, ax, ay)?, near));
}

// The symbol of `size` modules that the transform `t` shows.
function read_through(p: vision.Picture, t: vision.Transform, size: i32): Option[Symbol] {
  let Ok(reading) = qr.decode(size, sample(p, t, size)) else {
    return None;
  };
  let s = size as f64;
  return Some(Symbol { reading: reading, corners: [t.map(0.0, 0.0), t.map(s, 0.0), t.map(s, s), t.map(0.0, s)] });
}

// The symbol of `size` modules through its alignment pattern near the place
// that `guess` gives. With no symbol, the result tells whether the pattern is
// less than a module from that place.
function read_aligned(p: vision.Picture, tl: Finder, tr: Finder, bl: Finder, size: i32, guess: vision.Transform): (Option[Symbol], boolean) {
  let Some((t, near)) = through_alignment(p.mask, tl, tr, bl, size, guess) else {
    return (None, false);
  };
  if (!shows_patterns(p, t, size)) {
    return (None, false);
  }
  return (read_through(p, t, size), near);
}

// The symbol of `size` modules with the finder patterns `tl`, `tr` and
// `bl`. `corner` is the fourth corner that the edges of the symbol give.
function read_size(p: vision.Picture, tl: Finder, tr: Finder, bl: Finder, size: i32, corner: Option[(f64, f64)]): Option[Symbol] {
  let s = size as f64;
  let edges: Option[vision.Transform] = None;
  if let Some((x, y)) = corner {
    edges = shown(p, size, transform(tl, tr, bl, size, s, x, y));
  }
  // With no perspective, the symbol is a parallelogram.
  let flat = () => shown(p, size, transform(tl, tr, bl, size, s - 3.5, tr.x + bl.x - tl.x, tr.y + bl.y - tl.y));
  let guess = match (edges) { Some(t) => t, None => flat()? };
  let (aligned, sure) = if (size > 21) { read_aligned(p, tl, tr, bl, size, guess) } else { (None, false) };
  let found = if (aligned.is_none()) { read_through(p, guess, size) } else { aligned };
  if (found.is_some()) {
    return found;
  }
  // The alignment pattern and the edges give the same perspective, so the
  // parallelogram is not better.
  if (sure || edges.is_none()) {
    return None;
  }
  return read_through(p, flat()?, size);
}

// The symbol with the finder patterns `tl`, `tr` and `bl`.
function read_group(p: vision.Picture, tl: Finder, tr: Finder, bl: Finder): Option[Symbol] {
  let corner = fourth_corner(p.mask, tl, tr, bl);
  for size in sizes(p.mask, tl, tr, bl) {
    if let Some(found) = read_size(p, tl, tr, bl, size, corner) {
      return Some(found);
    }
  }
  return None;
}

// True when the point (x, y) is in the shape with the corners `c`, which
// has no corner that points in.
function within(c: [(f64, f64)], x: f64, y: f64): boolean {
  let left = 0;
  let right = 0;
  for k in 0..c.len() {
    let (ax, ay) = c[k];
    let (bx, by) = c[(k + 1) % c.len()];
    let side = (bx - ax) * (y - ay) - (by - ay) * (x - ax);
    if (side > 0.0) {
      left += 1;
    } else if (side < 0.0) {
      right += 1;
    }
  }
  return left == 0 || right == 0;
}

// `used` with each finder pattern in the symbol `s`. A shape there that is
// not one of its three finder patterns is a part of its data.
function with_used(own used: boolean[], found: Finder[], s: Symbol): boolean[] {
  for i in 0..found.len() {
    if (within(s.corners, found[i].x, found[i].y)) {
      used = used.with(i, true);
    }
  }
  return used;
}

// The symbol of a group of finder patterns.
function read_one(picture: vision.Picture, found: Finder[], g: Group): Option[Symbol] {
  let tl = found[g.corner];
  let p = found[g.p];
  let q = found[g.q];
  // In a picture, y grows down: the top right pattern is on the left of
  // the line from the top left pattern to the bottom left one.
  let turn = (p.x - tl.x) * (q.y - tl.y) - (p.y - tl.y) * (q.x - tl.x);
  if (turn > 0.0) {
    return read_group(picture, tl, p, q);
  }
  return read_group(picture, tl, q, p);
}

// Each symbol of the picture, and the number of finder patterns.
function symbols_with(picture: vision.Picture): (Symbol[], i32) {
  let found = finders(picture.mask);
  let used = __alloc_bool(found.len());
  let out: Symbol[] = [];
  let tries = 0;
  for group in groups_of(found) {
    if (tries < TRIES && !used[group.corner] && !used[group.p] && !used[group.q]) {
      tries += 1;
      if let Some(s) = read_one(picture, found, group) {
        used = with_used(used, found, s);
        out = out.append(s);
      }
    }
  }
  return (out, found.len());
}

// Each symbol of a picture that `vision.picture` made.
pub function symbols_in(p: vision.Picture): Symbol[] {
  let (out, patterns) = symbols_with(p);
  // A small picture has one level, and that level is the global one.
  if (out.len() > 0 || patterns == 0 || p.levels.across * p.levels.down == 1) {
    return out;
  }
  let (again, _) = symbols_with(vision.levels_global(p.gray).picture(p.gray));
  return again;
}

// Each symbol of a grey picture.
pub function symbols(g: vision.Gray): Symbol[] {
  return symbols_in(vision.picture(g));
}
```
