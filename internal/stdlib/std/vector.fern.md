# Vector paths

This module has paths of lines and curves. It gives the coverage of the pixels that a path fills, and of the pixels that a pen covers along a path.

## Model

A *path* is a list of verbs, and each verb has its points. `move_to` starts a subpath. `line_to`, `quad_to` and `cubic_to` add a line, a quadratic curve and a cubic curve from the current point. `close` adds a line to the start of the subpath. `rect` adds a rectangle as one subpath.

A `Matrix` is a transform of the plane. It has the six numbers that PDF, PostScript and SVG write, in the same order: the point (x, y) goes to (a * x + c * y + e, b * x + d * y + f). `m.then(n)` is the transform that applies `m` first. `Path.transformed(m)` gives the path with each point moved. `p.with_path(q, m)` adds the moved path `q` to the end of `p`.

The coordinates of a path that `fill` reads are pixels. The pixel (x, y) is the square from (x, y) to (x + 1, y + 1), and y goes down. `fill(p, rule, within)` gives a `Mask`: a rectangle of pixels and one byte for each pixel. The byte is the part of the pixel that the path covers, from 0 to 255. The rectangle of the mask is the part of `within` that the path can touch, so a small path gives a small mask.

The *winding number* of a point counts the subpaths around it: a subpath that goes one way adds 1, and a subpath that goes the other way subtracts 1. With the rule `NonZero`, the path covers each point whose winding number is not 0. With the rule `EvenOdd`, it covers each point whose winding number is odd. `fill` closes each subpath that is open.

`fill` goes down the rows of the mask. In each row, it adds the signed area of each line to the pixels that the line crosses. The sum of the row from its left is then the mean winding number of each pixel. The rule gives the coverage from that number. The rasterizers of FreeType and of font-rs find the coverage in the same way.

`stroke(p, pen, m, within)` gives the mask of a pen that goes along a path. A `Pen` has a width, the shape of its caps, the shape of its corners and a pattern of dashes. The path and the width are in the coordinates before the transform `m`, as PDF and SVG have them. Thus a transform that is not uniform gives lines that are thick in one direction and thin in another. `stroke` does not close a subpath that is open.

## Contracts

- The coverage of a pixel is exact for a path of lines whose winding number is 0 or 1 in the pixel: it is the area of the pixel that the path covers, to the nearest of 255 parts.
- For a pixel that has parts with different winding numbers that are not 0, the coverage comes from the mean winding number. With `NonZero` the coverage is then not less than the exact value. With `EvenOdd` it can be less.
- A curve becomes lines that stay within 1/16 of a pixel of the curve.
- A path from another program is not trusted. No path makes the module read outside an array or loop without an end.
- A path with a coordinate that is not finite, or with a coordinate whose size is above `LIMIT`, gives a mask with no pixels. A path whose verbs and points do not agree does also.
- `line_to`, `quad_to` and `cubic_to` on a path with no verb add a move to (0, 0) first. A program can make a `Path` whose first verb is not a move. Such a path starts at (0, 0), and `transformed` gives the result a move to the place of that point.
- After `close`, the current point is the start of the subpath.
- The mask is in `within`, and the caller sets its size with `within`. A mask of more than `MAX_PIXELS` pixels has no pixels. `fill` also allocates 48 bytes for each line that can change a pixel, and 64 bytes for each column of the mask.
- The time of `fill` is in proportion to three counts together: the rows of the mask, the rows and the columns that each line crosses in it, and the pixels that the path covers. A curve that is outside the mask costs the same as one line.
- The *work* of a mask has 2 for each line of a fill or each edge of a stroke. It also has 1 for each row that an edge crosses in the mask, and 1 for each 8 columns. `fill_with` and `stroke_with` give the work, and they take a limit from a caller with a budget. A mask that needs more work than the limit has no pixel. The module then stops before the rows of the mask, which are the slow part.
- A fill of more than `MAX_EDGES` lines gives no pixels. A curve that is not near the pixels counts as one line.
- `Matrix.inverse` gives `None` for a transform that has no inverse.
- A stroke is the pixels of its pieces: a piece for each line, a piece for each corner and a piece for each cap. The pieces do not overlap at a corner whose two lines are long for the width of the pen. Where two pieces overlap in a part of a pixel, the coverage comes from the sum of the two areas. Thus it can be more than the exact value at a corner between short lines, and where a stroke crosses itself.
- A line of no length gets a disc from a `RoundCap` pen and no pixel from the other pens. A subpath that has only a move gets no pixel.
- A `miter_limit` below 1 is 1.
- A pen whose width is not above 0 or is not finite gives no pixels. A transform that has no inverse does also, and a pen whose reach in pixels is above one half of `LIMIT`.
- A pattern of dashes with a length that is below 0 or not finite gives a stroke with no dashes. A pattern with no length above 0 does also, and a phase that is not finite.
- A dash of no length is a disc for a `RoundCap` pen. The end of a subpath does not start a dash.
- A stroke of more than `MAX_LINES` lines, after its curves become lines, gives no pixels.
- A stroke makes `MAX_EDGES` edges at most, and `stroke_with` takes a smaller limit from a caller with a budget of work. A stroke whose dashes need more edges than the limit has no dashes. A stroke that needs more edges with no dashes gives no pixels.
- The module makes no dash when two times the steps of the dashes is more than the limit of the edges. It knows the steps before it makes the first dash. A line can need one step for each length of the pattern. It can need one more for each length that starts where the pen can draw into the mask.
- The time of `stroke` has the lines and the dashes that the pen can draw into the mask, and not those of the full path. A curve that the pen cannot draw into the mask costs the same as one line.
- The mask of a stroke has no empty row and no empty column at its sides. A piece to the left of `within` is the exception: its rows stay.

## Speed

`scripts/bench-vector` fills four shapes and strokes four shapes, and it compares the module with two Rust rasterizers. zeno keeps only the cells that an edge crosses, as FreeType does. ab_glyph_rasterizer has one number for each pixel, as font-rs does, and it has no stroke. The two use 32-bit floats. The module has 64-bit floats for the edges and 32-bit integers for the cells.

The table has microseconds for one mask: the least time of 200 masks, in several runs on one x86-64 host on 2026-12-29, with `-O`. A mask has one byte for each pixel, and the time has no part for the path.

| Mask | `std/vector` | zeno 0.3.3 | ab_glyph_rasterizer 0.1.10 |
|---|---|---|---|
| The fill of a rectangle of 599 by 599 pixels | 8.7 | 17 | 337 |
| The fill of a circle with a radius of 290 pixels | 30 | 32 | 342 |
| The fill of a circle with a radius of 10.5 pixels | 1.5 | 1.1 | 1.6 |
| The fill of 200 lines that cross, in 600 by 600 pixels | 238 | 2626 | 534 |
| The stroke of the large circle, 4 pixels, round | 52 | 64 | |
| The stroke of the small circle, 1.5 pixels | 3.5 | 3.4 | |
| The stroke of the 200 lines, 2 pixels | 468 | 7157 | |
| The stroke of the large circle, 3 pixels, with dashes | 77 | 113 | |

The module is the fastest for six of the masks. For the stroke of the small circle, the module and zeno need almost the same time. For the fill of the small circle, zeno needs 75% of the time of the module. #21515 has the profile and the next steps.

## Executable example

```fern test name=std-vector-example
import "std/vector";

function main(): i32 {
  // A square from (1.5, 1) to (3.5, 3). Its left column and its right
  // column cover one half of their pixels.
  let square = vector.path().rect(1.5, 1.0, 2.0, 2.0);
  let m = vector.fill(square, vector.NonZero, vector.Region { left: 0, top: 0, width: 8, height: 8 });
  if (m.left != 1 || m.top != 1 || m.width != 3 || m.height != 2) {
    return 1;
  }
  if (m.coverage[0] != 128u8 || m.coverage[1] != 255u8 || m.coverage[2] != 128u8) {
    return 2;
  }
  // The same square at two times the size, moved 1 to the right.
  let twice = vector.scaling(2.0, 2.0).then(vector.translation(1.0, 0.0));
  let n = vector.fill(square.transformed(twice), vector.NonZero, vector.Region { left: 0, top: 0, width: 16, height: 16 });
  if (n.left != 4 || n.width != 4 || n.coverage[0] != 255u8) {
    return 3;
  }
  // A line from (1, 2) to (5, 2) with a pen of the width 1. The transform
  // makes the line two times as long and two times as thick.
  let line = vector.path().move_to(1.0, 2.0).line_to(5.0, 2.0);
  let s = vector.stroke(line, vector.pen(1.0), vector.scaling(2.0, 2.0), vector.Region { left: 0, top: 0, width: 16, height: 16 });
  return if (s.left == 2 && s.top == 3 && s.width == 8 && s.height == 2 && s.coverage[0] == 255u8) { 0 } else { 4 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<pub struct Matrix>>

<<pub struct Path>>

<<the edges of a path>>

<<the lines of a curve>>

<<the lines of a path>>

<<the work of a mask>>

<<the rows of a mask>>

<<pub function fill>>

<<the pieces of a stroke>>

<<the lines that a pen draws>>

<<the dashes of a pen>>

<<pub function stroke>>
```

### Module introduction

```fern
<<module introduction>>=
// This module has paths of lines and curves, and the coverage of the
// pixels that a path fills or that a pen covers along a path.
import "std/f64";
import "std/i32";

struct Point { x: f64, y: f64 }

// The lesser of two numbers that are not NaN.
@inline
function lesser(a: f64, b: f64): f64 {
  return if (a < b) { a } else { b };
}

// The greater of two numbers that are not NaN.
@inline
function greater(a: f64, b: f64): f64 {
  return if (a > b) { a } else { b };
}

// A coordinate of a path that `fill` reads has this size at most.
pub const LIMIT: f64 = 1073741824.0;

// The most pixels of a mask.
pub const MAX_PIXELS: i64 = 67108864i64;

// The most lines of one fill, and the most edges of the pieces of one
// stroke.
pub const MAX_EDGES: i32 = 1048576;

// A limit of work that no fill and no stroke reaches.
pub const MAX_WORK: i64 = 4611686018427387904i64;
```

### Transforms

`then` multiplies two transforms. The names of the fields are those of the PDF specification.

```fern
<<pub struct Matrix>>=
// A transform of the plane: the point (x, y) goes to
// (a * x + c * y + e, b * x + d * y + f).
pub struct Matrix { a: f64, b: f64, c: f64, d: f64, e: f64, f: f64 }

// The transform that moves no point.
pub function identity(): Matrix {
  return Matrix { a: 1.0, b: 0.0, c: 0.0, d: 1.0, e: 0.0, f: 0.0 };
}

// The transform that moves each point by (x, y).
pub function translation(x: f64, y: f64): Matrix {
  return Matrix { a: 1.0, b: 0.0, c: 0.0, d: 1.0, e: x, f: y };
}

// The transform that multiplies each x by `x` and each y by `y`.
pub function scaling(x: f64, y: f64): Matrix {
  return Matrix { a: x, b: 0.0, c: 0.0, d: y, e: 0.0, f: 0.0 };
}

// The transform that turns each point around (0, 0) by `radians`, from the
// x axis to the y axis.
pub function rotation(radians: f64): Matrix {
  let s = radians.sin();
  let c = radians.cos();
  return Matrix { a: c, b: s, c: 0.0 - s, d: c, e: 0.0, f: 0.0 };
}

// The transform that applies `m` and then `n`.
pub function (m: Matrix) then(n: Matrix): Matrix {
  return Matrix {
    a: m.a * n.a + m.b * n.c,
    b: m.a * n.b + m.b * n.d,
    c: m.c * n.a + m.d * n.c,
    d: m.c * n.b + m.d * n.d,
    e: m.e * n.a + m.f * n.c + n.e,
    f: m.e * n.b + m.f * n.d + n.f,
  };
}

// The place of the point (x, y) after the transform.
@inline
pub function (m: Matrix) apply(x: f64, y: f64): (f64, f64) {
  return (m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f);
}

// The transform that puts each point back, or `None` when two points go to
// one place.
pub function (m: Matrix) inverse(): Option[Matrix] {
  let det = m.a * m.d - m.b * m.c;
  if (det == 0.0 || !det.is_finite()) {
    return None;
  }
  let (a, b, c, d) = (m.d / det, (0.0 - m.b) / det, (0.0 - m.c) / det, m.a / det);
  return Some(Matrix { a: a, b: b, c: c, d: d, e: 0.0 - (m.e * a + m.f * c), f: 0.0 - (m.e * b + m.f * d) });
}
```

### Paths

A path has two arrays, so a path of many verbs has two allocations. A function that adds a verb takes the path as its own, and the arrays grow in place.

```fern
<<pub struct Path>>=
// The verbs of a path, as `Path.verbs` has them. A move and a line have one
// point, a quadratic curve has two, a cubic curve has three, and a close
// has none.
pub const MOVE: u8 = 0u8;

pub const LINE: u8 = 1u8;

pub const QUAD: u8 = 2u8;

pub const CUBIC: u8 = 3u8;

pub const CLOSE: u8 = 4u8;

// A path. `points` has the x and the y of each point of each verb, in the
// order of the verbs.
pub struct Path { verbs: u8[], points: f64[] }

// A path with no verb.
pub function path(): Path {
  return Path { verbs: [], points: [] };
}

function with_verb(own p: Path, verb: u8): Path {
  let verbs = p.verbs;
  let points = p.points;
  p = Path { verbs: [], points: [] };
  return Path { verbs: verbs.append(verb), points: points };
}

function with_point(own p: Path, x: f64, y: f64): Path {
  let verbs = p.verbs;
  let points = p.points;
  p = Path { verbs: [], points: [] };
  return Path { verbs: verbs, points: points.append(x).append(y) };
}

// `p` with a new subpath that starts at (x, y).
pub function (own p: Path) move_to(x: f64, y: f64): Path {
  return with_point(with_verb(p, MOVE), x, y);
}

// `p` with the verb `verb`. A path with no verb gets a move to (0, 0)
// first, so each point of its first subpath is in the path.
function started(own p: Path, verb: u8): Path {
  if (p.verbs.len() == 0) {
    return with_verb(p.move_to(0.0, 0.0), verb);
  }
  return with_verb(p, verb);
}

// `p` with a line from the current point to (x, y).
pub function (own p: Path) line_to(x: f64, y: f64): Path {
  return with_point(started(p, LINE), x, y);
}

// `p` with a quadratic curve from the current point to (x, y), with the
// control point (cx, cy).
pub function (own p: Path) quad_to(cx: f64, cy: f64, x: f64, y: f64): Path {
  return with_point(with_point(started(p, QUAD), cx, cy), x, y);
}

// `p` with a cubic curve from the current point to (x, y), with the control
// points (ax, ay) and (bx, by).
pub function (own p: Path) cubic_to(ax: f64, ay: f64, bx: f64, by: f64, x: f64, y: f64): Path {
  return with_point(with_point(with_point(started(p, CUBIC), ax, ay), bx, by), x, y);
}

// `p` with a line from the current point to the start of the subpath.
pub function (own p: Path) close(): Path {
  return with_verb(p, CLOSE);
}

// `p` with a rectangle as one closed subpath: the corner (x, y), the width
// `w` and the height `h`.
pub function (own p: Path) rect(x: f64, y: f64, w: f64, h: f64): Path {
  return p.move_to(x, y).line_to(x + w, y).line_to(x + w, y + h).line_to(x, y + h).close();
}

// `p` with each point at its place after the transform `m`. A path whose
// first verb is not a move starts at (0, 0), and the result has a move to
// the place of that point.
pub function (p: Path) transformed(m: Matrix): Path {
  let verbs = p.verbs;
  let points: f64[] = [];
  if (p.verbs.len() > 0 && p.verbs[0] != MOVE) {
    let (x, y) = m.apply(0.0, 0.0);
    points = points.append(x).append(y);
    verbs = [MOVE];
    for verb in p.verbs {
      verbs = verbs.append(verb);
    }
  }
  let i = 0;
  while (i + 1 < p.points.len()) {
    let (x, y) = m.apply(p.points[i], p.points[i + 1]);
    points = points.append(x).append(y);
    i += 2;
  }
  return Path { verbs: verbs, points: points };
}

// `p` and then the verbs of the path `q`, with each point of `q` at its
// place after the transform `m`.
pub function (own p: Path) with_path(q: Path, m: Matrix): Path {
  let verbs = p.verbs;
  let points = p.points;
  p = Path { verbs: [], points: [] };
  for verb in q.verbs {
    verbs = verbs.append(verb);
  }
  let i = 0;
  while (i + 1 < q.points.len()) {
    let (x, y) = m.apply(q.points[i], q.points[i + 1]);
    points = points.append(x).append(y);
    i += 2;
  }
  return Path { verbs: verbs, points: points };
}

// The least x and y of the points of a path, and the greatest. The control
// points of a curve are points of the path.
pub struct Bounds { left: f64, top: f64, right: f64, bottom: f64 }

// The bounds of `p`, or `None` for a path with no point. A path whose
// first verb is not a move has the point (0, 0), where it starts.
pub function (p: Path) bounds(): Option[Bounds] {
  if (p.points.len() < 2 || p.verbs.len() == 0) {
    return None;
  }
  let b = Bounds { left: p.points[0], top: p.points[1], right: p.points[0], bottom: p.points[1] };
  if (p.verbs[0] != MOVE) {
    b = Bounds { left: b.left.min(0.0), top: b.top.min(0.0), right: b.right.max(0.0), bottom: b.bottom.max(0.0) };
  }
  let i = 2;
  while (i + 1 < p.points.len()) {
    let (x, y) = (p.points[i], p.points[i + 1]);
    b = Bounds { left: b.left.min(x), top: b.top.min(y), right: b.right.max(x), bottom: b.bottom.max(y) };
    i += 2;
  }
  return Some(b);
}

// The count of the points of a verb, or -1 for a byte that is no verb.
@inline
function points_of(verb: u8): i32 {
  if (verb <= LINE) {
    return 1;
  }
  if (verb == CLOSE) {
    return 0;
  }
  return if (verb == QUAD) { 2 } else if (verb == CUBIC) { 3 } else { -1 };
}

// True when `fill` can read `p`: its verbs have their points, and each
// coordinate is finite and of a size that is not above `LIMIT`.
function readable(p: Path): boolean {
  let count = 0;
  for verb in p.verbs {
    let n = points_of(verb);
    if (n < 0) {
      return false;
    }
    count += 2 * n;
  }
  if (count != p.points.len()) {
    return false;
  }
  for v in p.points {
    if (!(v.abs() <= LIMIT)) {
      return false;
    }
  }
  return true;
}
```

### The edges of a path

An *edge* is a line of the path that can change a pixel, cut to the rows of the mask. A flat line can be two edges, and "The rows of a mask" has the cause. It is six numbers in an array. The first four are the x of its top, the x of its bottom, the y of its top, and the y of its bottom. The last two are the change of x for one row, and 1 or -1 for its direction. A line that goes up in the path is an edge that goes down, with the direction -1.

A line with no height is no edge. A line that is above the mask, below it or to its right changes no pixel, so it is no edge. A line whose height is so small that its slope is not finite is no edge: its area is less than any part of a pixel that a coverage can show.

```fern
<<the edges of a path>>=
// The count of the numbers of an edge.
const EDGE: i32 = 6;

// The largest finite number.
const MAX_SLOPE: f64 = 1.7976931348623157e308;

// Adds the edge from (ax, ay) down to (bx, by), for a mask of `w` by `h`
// pixels.
@inline
function edge(own edges: f64[], w: i32, h: i32, ax: f64, ay: f64, bx: f64, by: f64, dir: f64): f64[] {
  let low = h as f64;
  if (by <= 0.0 || ay >= low || lesser(ax, bx) >= w as f64) {
    return edges;
  }
  let slope = (bx - ax) / (by - ay);
  if (!(slope.abs() <= MAX_SLOPE)) {
    return edges;
  }
  if (by > low) {
    bx = ax + (low - ay) * slope;
    by = low;
  }
  if (ay < 0.0) {
    ax -= ay * slope;
    ay = 0.0;
  }
  let wide = (bx - ax).abs();
  if (wide > REACH && wide <= 2.0 * REACH && slope.abs() > REACH) {
    let (x, y) = (0.5 * (ax + bx), 0.5 * (ay + by));
    edges = edges.append(ax).append(x).append(ay).append(y).append(slope).append(dir);
    ax = x;
    ay = y;
  }
  return edges.append(ax).append(bx).append(ay).append(by).append(slope).append(dir);
}

// The edges with each edge that goes past a side of the mask cut there.
function inside(edges: f64[], w: i32): f64[] {
  let least = __f64x2_splat(0.0);
  let most = least;
  let k = 0;
  while (k >= 0 && k <= edges.len() - EDGE) {
    let x = __f64x2_load(edges, k);
    least = __f64x2_min(least, x);
    most = __f64x2_max(most, x);
    k += EDGE;
  }
  let side = w as f64;
  if (__f64x2_bitmask(__f64x2_lt(least, __f64x2_splat(0.0))) + __f64x2_bitmask(__f64x2_lt(__f64x2_splat(side), most)) == 0) {
    return edges;
  }
  let out: f64[] = [];
  for e in 0..edges.len() / EDGE {
    let at = e * EDGE;
    out = sided(out, side, edges[at], edges[at + 2], edges[at + 1], edges[at + 3], edges[at + 4], edges[at + 5]);
  }
  return out;
}

// Adds the part of an edge from the row `ay` to the row `by`. A cut at a
// corner of the mask can leave a part with no height, which is no edge.
@inline
function side_part(own edges: f64[], ax: f64, ay: f64, bx: f64, by: f64, slope: f64, dir: f64): f64[] {
  if (!(ay < by)) {
    return edges;
  }
  return edges.append(ax).append(bx).append(ay).append(by).append(slope).append(dir);
}

// Adds an edge that goes past a side of the mask. The part to the left of the
// pixels becomes a line down their left edge. The part to the right of `w`
// changes no pixel, so it is no edge.
@noinline
function sided(own edges: f64[], w: f64, ax: f64, ay: f64, bx: f64, by: f64, slope: f64, dir: f64): f64[] {
  if (lesser(ax, bx) >= w) {
    return edges;
  }
  if (greater(ax, bx) <= 0.0) {
    return side_part(edges, 0.0, ay, 0.0, by, 0.0, dir);
  }
  if (ax < 0.0) {
    let y = lesser(ay - ax / slope, by);
    edges = side_part(edges, 0.0, ay, 0.0, y, 0.0, dir);
    ax = 0.0;
    ay = y;
  } else if (bx < 0.0) {
    let y = lesser(ay - ax / slope, by);
    edges = side_part(edges, 0.0, y, 0.0, by, 0.0, dir);
    bx = 0.0;
    by = y;
  }
  if (ax > w) {
    ay = lesser(ay + (w - ax) / slope, by);
    ax = w;
  } else if (bx > w) {
    by = lesser(ay + (w - ax) / slope, by);
    bx = w;
  }
  return side_part(edges, ax, ay, bx, by, slope, dir);
}

// Adds the line from (x0, y0) to (x1, y1) to the edges.
@inline
function line_edge(own edges: f64[], w: i32, h: i32, x0: f64, y0: f64, x1: f64, y1: f64): f64[] {
  if (y0 < y1) {
    return edge(edges, w, h, x0, y0, x1, y1, 1.0);
  }
  if (y0 > y1) {
    return edge(edges, w, h, x1, y1, x0, y0, -1.0);
  }
  return edges;
}

// `line_edge` as a call.
@noinline
function line(own edges: f64[], w: i32, h: i32, x0: f64, y0: f64, x1: f64, y1: f64): f64[] {
  return line_edge(edges, w, h, x0, y0, x1, y1);
}
```

### The lines of a curve

A curve becomes lines of equal steps of its parameter. The count of the lines comes from the second differences of the control points, with the formula of Wang. For a quadratic curve, the square of the count is 4 times the size of the second difference. The lines then stay within 1/16 of a pixel. For a cubic curve the factor is 12, with the larger of its two second differences.

A curve whose control points are all above the pixels, below them or to their right changes no pixel. A curve whose control points are all to the left of the pixels changes them as its chord does. The cause is that the heights of its lines in a row have the height of the chord in that row as their sum. A curve that needs more than `STEPS` lines becomes two halves, and each half has that test again. Thus a very large curve costs lines only where it is near the pixels.

```fern
<<the lines of a curve>>=
// The most lines of a curve that is not cut in two halves.
const STEPS: f64 = 32.0;

const OUTSIDE: i32 = 0;

const LEFT: i32 = 1;

const NEAR: i32 = 2;

const INSIDE: i32 = 3;

// Where the box of some points is: `OUTSIDE` when it is above the pixels,
// below them or to their right, `LEFT` when it is to their left, `INSIDE`
// when it is in the mask, and `NEAR` when it can touch it.
function place(w: i32, h: i32, left: f64, top: f64, right: f64, bottom: f64): i32 {
  if (bottom <= 0.0 || top >= h as f64 || left >= w as f64) {
    return OUTSIDE;
  }
  if (left >= 0.0 && top >= 0.0 && right <= w as f64 && bottom <= h as f64) {
    return INSIDE;
  }
  return if (right <= 0.0) { LEFT } else { NEAR };
}

@inline
function mid(a: Point, b: Point): Point {
  return Point { x: 0.5 * (a.x + b.x), y: 0.5 * (a.y + b.y) };
}

// The size of the second difference of three points.
@inline
function bend(a: Point, b: Point, c: Point): f64 {
  let x = a.x - 2.0 * b.x + c.x;
  let y = a.y - 2.0 * b.y + c.y;
  return (x * x + y * y).sqrt();
}

// Adds the `n` lines of the curve `((third t + second) t + first) t + start`
// that ends at `b`.
@noinline
function curve_steps(own edges: f64[], start: f64x2, first: f64x2, second: f64x2, third: f64x2, w: i32, h: i32, b: Point, n: i32, inside: boolean): f64[] {
  if (inside) {
    return inner_steps(edges, start, first, second, third, __f64x2_of(b.x, b.y), n);
  }
  let (px, py) = (__f64x2_lane(start, 0), __f64x2_lane(start, 1));
  let count = n as f64;
  for i in 1..n + 1 {
    let t = __f64x2_splat(i as f64 / count);
    let p = ((third * t + second) * t + first) * t + start;
    let (x, y) = if (i == n) { (b.x, b.y) } else { (__f64x2_lane(p, 0), __f64x2_lane(p, 1)) };
    edges = line_edge(edges, w, h, px, py, x, y);
    px = x;
    py = y;
  }
  return edges;
}

// `curve_steps` for a curve in the mask, so no line needs a cut at a side.
@noinline
function inner_steps(own edges: f64[], start: f64x2, first: f64x2, second: f64x2, third: f64x2, b: f64x2, n: i32): f64[] {
  let count = __f64x2_splat(n as f64);
  let one = __f64x2_splat(1.0);
  let at = one;
  let p = start;
  for i in 1..n + 1 {
    let t = at / count;
    let q = if (i == n) { b } else { ((third * t + second) * t + first) * t + start };
    at += one;
    // The x of the two ends and then their y, from the top of the line.
    let down = __f64x2_lane(p, 1) < __f64x2_lane(q, 1);
    let above = p;
    let below = q;
    if (!down) {
      above = q;
      below = p;
    }
    p = q;
    let xs = __f64x2_zip_lo(above, below);
    let ys = __f64x2_zip_hi(above, below);
    let size = below - above;
    let slope = __f64x2_lane(size, 0) / __f64x2_lane(size, 1);
    let steep = slope.abs();
    // A line with no height has no finite slope.
    if (!(steep <= MAX_SLOPE)) {
      continue;
    }
    let dir = if (down) { 1.0 } else { -1.0 };
    let (ax, ay) = (__f64x2_lane(xs, 0), __f64x2_lane(ys, 0));
    if (steep > REACH && __f64x2_lane(size, 0).abs() > REACH && __f64x2_lane(size, 0).abs() <= 2.0 * REACH) {
      let (x, y) = (0.5 * (ax + __f64x2_lane(xs, 1)), 0.5 * (ay + __f64x2_lane(ys, 1)));
      edges = edges.append(ax).append(x).append(ay).append(y).append(slope).append(dir);
      ax = x;
      ay = y;
    }
    edges = edges.append(ax).append(__f64x2_lane(xs, 1)).append(ay).append(__f64x2_lane(ys, 1)).append(slope).append(dir);
  }
  return edges;
}

function quad_steps(own edges: f64[], w: i32, h: i32, a: Point, c: Point, b: Point, n: i32, inside: boolean): f64[] {
  let start = __f64x2_of(a.x, a.y);
  let half = __f64x2_of(c.x, c.y) - start;
  let second = __f64x2_of(b.x, b.y) - __f64x2_of(c.x, c.y) - half;
  return curve_steps(edges, start, half + half, second, __f64x2_splat(0.0), w, h, b, n, inside);
}

function quad_place(w: i32, h: i32, a: Point, c: Point, b: Point): i32 {
  return place(w, h, lesser(lesser(a.x, c.x), b.x), lesser(lesser(a.y, c.y), b.y), greater(greater(a.x, c.x), b.x), greater(greater(a.y, c.y), b.y));
}

// Adds the quadratic curve from `a` to `b` with the control point `c`.
function quad(own edges: f64[], w: i32, h: i32, a: Point, c: Point, b: Point): f64[] {
  let where = quad_place(w, h, a, c, b);
  if (where == OUTSIDE) {
    return edges;
  }
  if (where == LEFT) {
    return line(edges, w, h, a.x, a.y, b.x, b.y);
  }
  let n = (4.0 * bend(a, c, b)).sqrt().ceil();
  if (n > STEPS) {
    let ac = mid(a, c);
    let cb = mid(c, b);
    let m = mid(ac, cb);
    return quad(quad(edges, w, h, a, ac, m), w, h, m, cb, b);
  }
  return quad_steps(edges, w, h, a, c, b, greater(n, 1.0) as i32, where == INSIDE);
}

// The control points of a cubic curve: it goes from `a` to `b`.
struct Cubic { a: Point, c: Point, d: Point, b: Point }

function cubic_steps(own edges: f64[], w: i32, h: i32, k: Cubic, n: i32, inside: boolean): f64[] {
  let start = __f64x2_of(k.a.x, k.a.y);
  let c = __f64x2_of(k.c.x, k.c.y);
  let three = __f64x2_splat(3.0);
  let first = (c - start) * three;
  let second = (__f64x2_of(k.d.x, k.d.y) - c) * three - first;
  let third = __f64x2_of(k.b.x, k.b.y) - start - first - second;
  return curve_steps(edges, start, first, second, third, w, h, k.b, n, inside);
}

function cubic_place(w: i32, h: i32, k: Cubic): i32 {
  let left = lesser(lesser(k.a.x, k.c.x), lesser(k.d.x, k.b.x));
  let top = lesser(lesser(k.a.y, k.c.y), lesser(k.d.y, k.b.y));
  let right = greater(greater(k.a.x, k.c.x), greater(k.d.x, k.b.x));
  let bottom = greater(greater(k.a.y, k.c.y), greater(k.d.y, k.b.y));
  return place(w, h, left, top, right, bottom);
}

// Adds the cubic curve `k`.
function cubic(own edges: f64[], w: i32, h: i32, k: Cubic): f64[] {
  let where = cubic_place(w, h, k);
  if (where == OUTSIDE) {
    return edges;
  }
  if (where == LEFT) {
    return line(edges, w, h, k.a.x, k.a.y, k.b.x, k.b.y);
  }
  let n = (12.0 * greater(bend(k.a, k.c, k.d), bend(k.c, k.d, k.b))).sqrt().ceil();
  if (n > STEPS) {
    let ac = mid(k.a, k.c);
    let cd = mid(k.c, k.d);
    let db = mid(k.d, k.b);
    let first = mid(ac, cd);
    let second = mid(cd, db);
    let m = mid(first, second);
    edges = cubic(edges, w, h, Cubic { a: k.a, c: ac, d: first, b: m });
    return cubic(edges, w, h, Cubic { a: m, c: second, d: db, b: k.b });
  }
  return cubic_steps(edges, w, h, k, greater(n, 1.0) as i32, where == INSIDE);
}
```

### The lines of a path

`traced` adds each verb of a path. The points of the path move by (`dx`, `dy`), which puts the first pixel of the mask at (0, 0). A move and the end of the path close the subpath before them.

```fern
<<the lines of a path>>=
@inline
function point(p: Path, k: i32, dx: f64, dy: f64): Point {
  return Point { x: p.points[k] + dx, y: p.points[k + 1] + dy };
}

// Adds the verb `verb` from the point `at`. Its points start at `k` in the
// points of `p`.
function drawn(own edges: f64[], w: i32, h: i32, p: Path, verb: u8, k: i32, at: Point, o: Point): f64[] {
  if (verb == LINE) {
    let to = point(p, k, o.x, o.y);
    return line(edges, w, h, at.x, at.y, to.x, to.y);
  }
  if (verb == QUAD) {
    return quad(edges, w, h, at, point(p, k, o.x, o.y), point(p, k + 2, o.x, o.y));
  }
  if (verb == CUBIC) {
    return cubic(edges, w, h, Cubic { a: at, c: point(p, k, o.x, o.y), d: point(p, k + 2, o.x, o.y), b: point(p, k + 4, o.x, o.y) });
  }
  return edges;
}

// Adds the lines of `p`, which is readable, to the edges of a mask of `w` by
// `h` pixels.
function traced(own edges: f64[], w: i32, h: i32, p: Path, o: Point): f64[] {
  let start = o;
  let at = o;
  let k = 0;
  for verb in p.verbs {
    let n = points_of(verb);
    if (verb == MOVE || verb == CLOSE) {
      edges = line(edges, w, h, at.x, at.y, start.x, start.y);
      at = start;
    }
    if (verb == MOVE) {
      start = point(p, k, o.x, o.y);
      at = start;
    } else if (n > 0) {
      edges = drawn(edges, w, h, p, verb, k, at, o);
      at = point(p, k + 2 * n - 2, o.x, o.y);
    }
    k += 2 * n;
  }
  return line(edges, w, h, at.x, at.y, start.x, start.y);
}
```

### The work of a mask

The *work* of a mask is a count that is in proportion to the time of its edges. It has 2 for each line. It also has 1 for each row and 1 for each 8 columns that an edge crosses in the mask. A caller with a budget of work gives a limit, and the module does not make a mask that needs more.

`fill` counts the lines of a path before it makes them. The count goes into the halves of a curve as `cubic` and `quad` do. Thus a very large curve counts lines only where it is near the pixels. A curve that is not near the pixels counts as one line.

```fern
<<the work of a mask>>=
// The count of the lines that `quad` makes for a curve, and 1 for a curve
// that is outside the pixels.
function quad_lines(w: i32, h: i32, a: Point, c: Point, b: Point): f64 {
  let where = quad_place(w, h, a, c, b);
  if (where == OUTSIDE || where == LEFT) {
    return 1.0;
  }
  let n = (4.0 * bend(a, c, b)).sqrt().ceil();
  if (n > STEPS) {
    let ac = mid(a, c);
    let cb = mid(c, b);
    let m = mid(ac, cb);
    return quad_lines(w, h, a, ac, m) + quad_lines(w, h, m, cb, b);
  }
  return greater(n, 1.0);
}

// The count of the lines that `cubic` makes for `k`, and 1 for a curve
// that is outside the pixels.
function cubic_lines(w: i32, h: i32, k: Cubic): f64 {
  let where = cubic_place(w, h, k);
  if (where == OUTSIDE || where == LEFT) {
    return 1.0;
  }
  let n = (12.0 * greater(bend(k.a, k.c, k.d), bend(k.c, k.d, k.b))).sqrt().ceil();
  if (n > STEPS) {
    let ac = mid(k.a, k.c);
    let cd = mid(k.c, k.d);
    let db = mid(k.d, k.b);
    let first = mid(ac, cd);
    let second = mid(cd, db);
    let m = mid(first, second);
    return cubic_lines(w, h, Cubic { a: k.a, c: ac, d: first, b: m }) + cubic_lines(w, h, Cubic { a: m, c: second, d: db, b: k.b });
  }
  return greater(n, 1.0);
}

// The count of the lines that `drawn` makes for the verb `verb` from the
// point `at`.
function lines_of_verb(w: i32, h: i32, p: Path, verb: u8, k: i32, at: Point, o: Point): f64 {
  if (verb == QUAD) {
    return quad_lines(w, h, at, point(p, k, o.x, o.y), point(p, k + 2, o.x, o.y));
  }
  if (verb == CUBIC) {
    return cubic_lines(w, h, Cubic { a: at, c: point(p, k, o.x, o.y), d: point(p, k + 2, o.x, o.y), b: point(p, k + 4, o.x, o.y) });
  }
  return 1.0;
}

// The count of the lines that `traced` makes for `p`, which is readable.
function lines_of(w: i32, h: i32, p: Path, o: Point): f64 {
  let count = 1.0;
  let start = o;
  let at = o;
  let k = 0;
  for verb in p.verbs {
    let n = points_of(verb);
    if (verb == MOVE) {
      start = point(p, k, o.x, o.y);
      at = start;
      count += 1.0;
    } else if (verb == CLOSE) {
      at = start;
      count += 1.0;
    } else if (n > 0) {
      count += lines_of_verb(w, h, p, verb, k, at, o);
      at = point(p, k + 2 * n - 2, o.x, o.y);
    }
    k += 2 * n;
  }
  return count;
}

// The rows that the edges cross, and 1 more for each 8 columns that they
// cross in a mask of `w` columns.
function crossings(edges: f64[], w: i32): i64 {
  let wide = __f64x2_splat(w as f64);
  let zero = __f64x2_splat(0.0);
  // The top of an edge and the negative of its bottom, each rounded down.
  // Their sum is the negative of the count of the rows.
  let signs = __f64x2_of(1.0, -1.0);
  let rows = zero;
  let columns = zero;
  let i = 0;
  while (i <= edges.len() - EDGE) {
    let x = __f64x2_min(__f64x2_max(__f64x2_load(edges, i), zero), wide);
    rows += __f64x2_floor(__f64x2_load(edges, i + 2) * signs);
    columns += __f64x2_abs(x - __f64x2_swap_halves(x));
    i += EDGE;
  }
  let crossed = 0.0 - (__f64x2_lane(rows, 0) + __f64x2_lane(rows, 1));
  return (crossed + __f64x2_lane(columns, 0) / 8.0).ceil() as i64;
}
```

### The rows of a mask

The rows of a mask are in *bands* of 16 rows, and `covered` makes the pixels of one band at a time. It has a list of the edges that cross the band, and `by_band` gives the edges that start in each band with a counting sort.

A row of a band has one cell for each pixel, and more cells after them. In a row, an edge adds its signed area to the cells that it crosses, and the height that remains to the cell after them. The sum of the cells from the left is the mean winding number of each pixel. The cell after the pixels takes what an edge adds at the right edge, and no pixel reads it.

A cell is an integer of 32 bits in 4 bytes, with `scale` bits after the point. The parts of an edge in a row have its height as their exact sum. Thus edges in two directions cancel to 0, and no error goes to the pixels after them. A band of many edges has a smaller `scale`, so that no sum is out of range.

`inside` first cuts each edge at the sides of the mask. The part to the left of the pixels becomes a line down their left edge. The part to the right of the pixels changes no pixel, so it is no edge.

`crossed` then adds the edges to a band. It makes *parts* of the edges in an array. A part is the piece of an edge in one row. `parted` makes the parts, and `settled` adds four parts to the cells at a time. A part touches three pixels at most, so an edge has parts when it is steep or not wider than `REACH`. A flat edge that is up to two times as wide is two edges, because the two together need less time than one that has no parts.

`shallow` is for each wider edge, and `part` has one row of it.

A row has one bit for each group of 4 cells that an edge changed. `swept` reads the bits from the left. It makes the 8 pixels of a changed group and of the group after it together, and makes their cells 0 again. Between them, the pixels have one coverage, and `run` writes them together. Thus a row costs its changed groups and not its pixels.

A mask of 64 by 64 pixels or less has one band and no bits. Most of its groups have a change, so `swept_all` reads all the cells.

Where each edge of a band goes straight down through all its rows, the rows are the same. `covered` then makes one row and copies it, also for the bands after it that have the same edges.

```fern
<<the rows of a mask>>=
// The count of the rows of a band.
const BAND: i32 = 16;

// The index of each edge, in the order of the bands where the edges start.
// The second array has the place of the first edge of each band in the
// first array, and one more place for the end.
function by_band(edges: f64[], bands: i32): (i32[], i32[]) {
  let n = edges.len() / EDGE;
  let starts = __alloc_i32(bands + 2);
  for e in 0..n {
    let band = (edges[e * EDGE + 2] as i32 >> 4) + 2;
    starts = starts.with(band, starts[band] + 1);
  }
  for b in 2..bands + 2 {
    starts = starts.with(b, starts[b] + starts[b - 1]);
  }
  let order = __alloc_i32(n);
  for e in 0..n {
    let band = (edges[e * EDGE + 2] as i32 >> 4) + 1;
    let at = starts[band];
    order = order.with(at, e);
    starts = starts.with(band, at + 1);
  }
  return (order, starts);
}

// The size of a band. The mask has `w` columns, and a row has `stride` bytes
// of cells. The cells of a row are in groups of 4, and `words` words have a
// bit for each group that an edge changed. A `dense` band has no bits, because
// each cell is read. `scale` is the count of the bits after the point in a
// cell.
struct Band { w: i32, stride: i32, words: i32, scale: i32, dense: boolean }

// Adds `v` to the cell at the byte `at`.
@inline
function add(own acc: u8[], at: i32, v: i32): u8[] {
  let sum = (acc[at] as i32 | acc[at + 1] as i32 << 8 | acc[at + 2] as i32 << 16 | acc[at + 3] as i32 << 24) + v;
  return acc.with(at, sum as u8).with(at + 1, (sum >> 8) as u8).with(at + 2, (sum >> 16) as u8).with(at + 3, (sum >> 24) as u8);
}

// `v` to the nearest integer. `v` is not negative.
@inline
function whole(v: f64): i32 {
  return (v + 0.5) as i32;
}

// `bits` with a bit for each group from the cell `i` to the cell `j` of the
// row whose bits start at the word `at`.
@inline
function marked(own bits: i64[], at: i32, i: i32, j: i32): i64[] {
  let k = i >> 8;
  if (k == j >> 8) {
    return bits.with(at + k, bits[at + k] | (2i64 << (j >> 2 & 63) as i64) - (1i64 << (i >> 2 & 63) as i64));
  }
  return marked_groups(bits, at, i >> 2, j >> 2);
}

@noinline
function marked_groups(own bits: i64[], at: i32, first: i32, last: i32): i64[] {
  for g in first..last + 1 {
    let k = at + (g >> 6);
    bits = bits.with(k, bits[k] | 1i64 << (g & 63) as i64);
  }
  return bits;
}

// The part of the pixel `j` that is to the left of an edge. The edge goes
// from the x `lo` to the x `hi` and ends in that pixel. `tall` is the height
// of the edge, and `each` is its height for each pixel across.
@inline
function left_of(lo: f64, hi: f64, j: i32, tall: i32, each: f64): i32 {
  let start = j as f64;
  if (lo >= start) {
    return whole(tall as f64 * (0.5 * (lo + hi) - start));
  }
  return whole(0.5 * each * (hi - start) * (hi - start));
}

// Adds a part of an edge in the row `r` of a band, between the x `x0` and the
// x `x1`, which are in the mask. `tall` is the height of the part in the
// units of the cells, and `dir` is 1 or -1.
@noinline
function part(own acc: u8[], own bits: i64[], b: Band, r: i32, x0: f64, x1: f64, tall: i32, dir: i32): (u8[], i64[]) {
  let lo = lesser(x0, x1);
  let hi = greater(x0, x1);
  let row = r * b.stride;
  let at = r * b.words;
  let i = lo as i32;
  let j = i.max(hi.ceil() as i32 - 1);
  let each = tall as f64 / greater(hi - lo, 1e-9);
  let after = left_of(lo, hi, j, tall, each);
  let k = i;
  // The height that the pixels before `k` have, and the pixels up to `k`.
  let had = 0;
  let next = (i + 1) as f64;
  let have = if (j > i) { whole(0.5 * each * (next - lo) * (next - lo)) } else { 0 };
  while (k + 2 < j) {
    acc = add(acc, row + 4 * k, (have - had) * dir);
    had = have;
    k += 1;
    have = whole(each * (k as f64 + 0.5 - lo));
  }
  // The last 4 cells or less together.
  let cells = if (k == j) {
    __i32x4_of(tall - after, after, 0, 0)
  } else if (k + 1 == j) {
    __i32x4_of(have - had, tall - after - have, after, 0)
  } else {
    let most = whole(each * (k as f64 + 1.5 - lo));
    __i32x4_of(have - had, most - have, tall - after - most, after)
  };
  let c = row + 4 * k;
  if (c >= 0 && c <= acc.len() - 16) {
    let old = __i32x4_load(acc, c);
    acc = __i32x4_with(acc, c, if (dir < 0) { old - cells } else { old + cells });
  }
  return (acc, marked(bits, at, i, j + 1));
}

// The widest piece of an edge that is in one step of `crossed`. A piece then
// touches three pixels or less in a row.
const REACH: f64 = 2.0;

// The area to the left of `x`, for a part that goes from `lo` to `hi`. The
// sum starts at `lo`. `wide` is `hi - lo`, `tall` is the height of the part,
// and `half` is one half of its height for each pixel across.
@inline
function area_to(x: f32x4, lo: f32x4, wide: f32x4, hi: f32x4, tall: f32x4, half: f32x4, zero: f32x4): f32x4 {
  let u = __f32x4_min(x - lo, wide);
  return u * u * half + tall * __f32x4_max(x - hi, zero);
}

// 1.5 times 2^23. A float near it has the integers in steps of 1.
const EXACT: f32 = 12582912.0f32;

// Adds four cells to the cells from the cell `i`, and marks their groups. A
// cell is an integer, and its size is less than 2^22.
@inline
function with_cells(own acc: u8[], own bits: i64[], dense: boolean, i: i32, cells: f32x4): (u8[], i64[]) {
  let c = 4 * i;
  if (c >= 0 && c <= acc.len() - 16) {
    // The bits of `EXACT + v` are the bits of `EXACT` and the integer `v`.
    let added = __f32x4_to_bits(cells + __f32x4_splat(EXACT)) - __f32x4_to_bits(__f32x4_splat(EXACT));
    acc = __u32x4_with(acc, c, __u32x4_load(acc, c) + added);
  }
  if (!dense) {
    let g = i >> 2;
    let h = i + 3 >> 2;
    bits = bits.with(g >> 6, bits[g >> 6] | 1i64 << (g & 63) as i64);
    bits = bits.with(h >> 6, bits[h >> 6] | 1i64 << (h & 63) as i64);
  }
  return (acc, bits);
}

// The count of the parts that `parted` has a place for. Four numbers make a
// part: its x at the top, its x at the bottom, its height and its cell. They
// are this count from each other.
const ROOM: i32 = 112;

// 2 to the power 23. A float from it to its double is an integer.
const COLUMN: f32 = 8388608.0f32;

// Adds the first `count` parts to the cells of a band, four parts at a time.
// The heights are integers in floats, so their sums are exact.
@noinline
function settled(own acc: u8[], own bits: i64[], dense: boolean, own parts: f32[], count: i32): (u8[], i64[], f32[]) {
  let zero = __f32x4_splat(0.0f32);
  let near = __f32x4_splat(0.5f32);
  let pixel = __f32x4_splat(1.0f32);
  // The parts after the last one have no height, and they are in the first cell.
  if (count >= 0 && count <= parts.len() - (3 * ROOM + 4)) {
    parts = __f32x4_with(__f32x4_with(parts, count, zero), count + ROOM, zero);
    parts = __f32x4_with(__f32x4_with(parts, count + 2 * ROOM, zero), count + 3 * ROOM, zero);
  }
  let k = 0;
  while (k < count && k >= 0 && k <= parts.len() - (3 * ROOM + 4)) {
    let a = __f32x4_load(parts, k);
    let z = __f32x4_load(parts, k + ROOM);
    let tall = __f32x4_load(parts, k + 2 * ROOM);
    let at = __f32x4_to_bits(__f32x4_load(parts, k + 3 * ROOM));
    let first = __f32x4_min(a, z);
    let floor = __f32x4_floor(first);
    // The bits of `COLUMN + v` are the bits of `COLUMN` and the integer `v`.
    let i = at + __f32x4_to_bits(floor + __f32x4_splat(COLUMN)) - __f32x4_to_bits(__f32x4_splat(COLUMN));
    let lo = first - floor;
    let wide = __f32x4_max(a, z) - first;
    let hi = lo + wide;
    let half = near * tall / __f32x4_max(wide, __f32x4_splat(1e-9f32));
    let to_one = area_to(pixel, lo, wide, hi, tall, half, zero);
    let to_two = area_to(pixel + pixel, lo, wide, hi, tall, half, zero);
    let to_three = area_to(pixel + pixel + pixel, lo, wide, hi, tall, half, zero);
    let c0 = __f32x4_floor(to_one + near);
    let s1 = __f32x4_floor(to_two - to_one + near);
    let s2 = __f32x4_floor(to_three - to_two + near);
    let c1 = s1 - c0;
    let c2 = s2 - s1;
    let c3 = tall - s2;
    let evens = __f32x4_zip_lo(c0, c2);
    let odds = __f32x4_zip_lo(c1, c3);
    let evens2 = __f32x4_zip_hi(c0, c2);
    let odds2 = __f32x4_zip_hi(c1, c3);
    let (a0, b0) = with_cells(acc, bits, dense, __u32x4_lane(i, 0) as i32, __f32x4_zip_lo(evens, odds));
    let (a1, b1) = with_cells(a0, b0, dense, __u32x4_lane(i, 1) as i32, __f32x4_zip_hi(evens, odds));
    let (a2, b2) = with_cells(a1, b1, dense, __u32x4_lane(i, 2) as i32, __f32x4_zip_lo(evens2, odds2));
    let (a3, b3) = with_cells(a2, b2, dense, __u32x4_lane(i, 3) as i32, __f32x4_zip_hi(evens2, odds2));
    acc = a3;
    bits = b3;
    k += 4;
  }
  return (acc, bits, parts);
}

// `parted` stops when it has more parts than this. The next edge can have one
// part in each of `rows` rows, and 3 parts with no height below them.
@inline
function room_of(rows: i32): i32 {
  return ROOM - rows - 4;
}

// Makes the parts of the edges of `active` from `i`, for the rows of a band
// from `y0` to before `y1`.
//
// A *part* is the piece of an edge in one row. The heights are integers from
// the top of the band, so two edges that share a point have the same height
// there. One step makes the parts of four rows. The parts below the edge have
// no height, and the parts of the next step replace them. An edge that
// touches more than three pixels in a row becomes pieces that are not wider
// than `REACH`.
@noinline
function parted(own parts: f32[], b: Band, edges: f64[], active: i32[], i: i32, y0: i32, y1: i32): (f32[], i32, i32) {
  let Band { w: _, stride, words: _, scale, dense } = b;
  let n = 0;
  let one = (1 << scale) as f64;
  let cells = stride >> 2;
  let ones = __f64x2_splat(one);
  // The inverse of a power of two is exact.
  let unit = __f64x2_splat(1.0 / one);
  let half = __f64x2_splat(0.5);
  let base = __f64x2_splat(y0 as f64);
  let top = __f64x2_splat(0.0);
  let low = __f64x2_splat((y1 - y0) as f64 * one);
  let four = __f64x2_splat(4.0 * one);
  let wide = __f64x2_splat(cells as f64);
  let row = __f32x4_splat(one as f32);
  let rows = __f32x4_of(0.0f32, one as f32, (2.0 * one) as f32, (3.0 * one) as f32);
  let below = __u32x4_of(0u32, cells as u32, (2 * cells) as u32, (3 * cells) as u32);
  let units = __f32x4_splat((1.0 / one) as f32);
  let most = room_of(y1 - y0);
  while (i < active.len() && n <= most) {
    let k = active[i] * EDGE;
    if (k < 0 || k > edges.len() - EDGE) {
      break;
    }
    // The heights and the x of the two ends in the band.
    let y = __f64x2_load(edges, k + 2);
    let ends = __f64x2_max(__f64x2_min(__f64x2_floor((y - base) * ones + half), low), top);
    i += 1;
    if (__f64x2_lane(ends, 1) <= __f64x2_lane(ends, 0)) {
      continue;
    }
    let x = __f64x2_load(edges, k);
    let line = __f64x2_load(edges, k + 4);
    let across = x;
    if (!dense) {
      // The edge can start above the band or end below it.
      let far = __f64x2_swap_halves(x);
      let cut = __f64x2_zip_lo(x, x) + (ends * unit + base - __f64x2_zip_lo(y, y)) * __f64x2_zip_lo(line, line);
      across = __f64x2_max(__f64x2_min(cut, __f64x2_max(x, far)), __f64x2_min(x, far));
    }
    let other = __f64x2_swap_halves(across);
    let left = __f64x2_floor(__f64x2_min(across, other));
    if (__f64x2_lane(line, 0).abs() > REACH && (__f64x2_lane(across, 0) - __f64x2_lane(other, 0)).abs() > REACH) {
      i -= 1;
      break;
    }
    let r = __f64x2_floor(__f64x2_zip_lo(ends, ends) * unit);
    let rest = ends - r * ones;
    let packed = __f32x4_pack(across - __f64x2_zip_lo(left, left), __f64x2_min(rest, four));
    let xs = __f32x4_zip_lo(packed, packed);
    let ys = __f32x4_zip_hi(packed, packed);
    let a = __f32x4_zip_lo(xs, xs);
    let z = __f32x4_zip_hi(xs, xs);
    let first = __f32x4_zip_lo(ys, ys);
    let last = __f32x4_zip_hi(ys, ys);
    let least = __f32x4_min(a, z);
    let largest = __f32x4_max(a, z);
    let lines = __f32x4_pack(line, line);
    let evens = __f32x4_zip_lo(lines, lines);
    let slopes = __f32x4_zip_lo(evens, evens) * units;
    let dirs = __f32x4_zip_hi(evens, evens);
    let at = below + __u32x4_splat((__f64x2_lane(r * wide + left, 0) as i32) as u32);
    while (n >= 0 && n <= parts.len() - (3 * ROOM + 4)) {
      let from_y = __f32x4_min(__f32x4_max(rows, first), last);
      let to_y = __f32x4_min(rows + row, last);
      parts = __f32x4_with(parts, n, __f32x4_max(__f32x4_min(a + (from_y - first) * slopes, largest), least));
      parts = __f32x4_with(parts, n + ROOM, __f32x4_max(__f32x4_min(a + (to_y - first) * slopes, largest), least));
      parts = __f32x4_with(parts, n + 2 * ROOM, (to_y - from_y) * dirs);
      parts = __f32x4_with(parts, n + 3 * ROOM, __f32x4_from_bits(at));
      n += __popcount32(__f32x4_bitmask(__f32x4_lt(rows, last)) as u32) as i32;
      rest -= four;
      if (__f64x2_lane(rest, 1) <= 0.0) {
        break;
      }
      a += (row + row + row + row - first) * slopes;
      first = __f32x4_splat(0.0f32);
      last = __f32x4_splat(__f64x2_lane(__f64x2_min(rest, four), 1) as f32);
      at += __u32x4_splat((4 * cells) as u32);
    }
  }
  return (parts, n, i);
}

// Adds the edges of `active` to the rows of a band from `y0` to before `y1`.
function crossed(own acc: u8[], own bits: i64[], b: Band, edges: f64[], active: i32[], y0: i32, y1: i32): (u8[], i64[]) {
  let parts = __alloc_f32(4 * ROOM);
  let i = 0;
  while (i < active.len()) {
    let (made, n, stop) = parted(parts, b, edges, active, i, y0, y1);
    let (a, m, p) = settled(acc, bits, b.dense, made, n);
    acc = a;
    bits = m;
    parts = p;
    i = stop;
    if (n <= room_of(y1 - y0) && i < active.len()) {
      let (a2, m2) = shallow(acc, bits, b, edges, active[i] * EDGE, y0, y1);
      acc = a2;
      bits = m2;
      i += 1;
    }
  }
  return (acc, bits);
}

// Adds the edge at `k` of `edges` to the rows of a band from `y0` to before
// `y1`, a row at a time.
@noinline
function shallow(own acc: u8[], own bits: i64[], b: Band, edges: f64[], k: i32, y0: i32, y1: i32): (u8[], i64[]) {
  let (x, ay, by, slope) = (edges[k], edges[k + 2], edges[k + 3], edges[k + 4]);
  let dir = edges[k + 5] as i32;
  let one = (1 << b.scale) as f64;
  let w = b.w as f64;
  let from = y0.max(ay as i32);
  let top = greater(ay, from as f64);
  let x0 = greater(lesser(x + (top - ay) * slope, w), 0.0);
  let above = whole((top - from as f64) * one);
  for y in from..y1.min(by.ceil() as i32) {
    let bottom = lesser(by, (y + 1) as f64);
    let x1 = greater(lesser(x + (bottom - ay) * slope, w), 0.0);
    let below = whole((bottom - y as f64) * one);
    let (a, m) = part(acc, bits, b, y - y0, x0, x1, below - above, dir);
    acc = a;
    bits = m;
    x0 = x1;
    above = 0;
  }
  return (acc, bits);
}

// The coverages of four pixels, from 0 to 255, from the sums of their cells.
@inline
function levels(sum: u32x4, scale: i32, even_odd: boolean): u32x4 {
  let one = __u32x4_splat(1u32 << scale as u32);
  let part = __u32x4_min(sum, __u32x4_splat(0u32) - sum);
  if (even_odd) {
    part = __u32x4_and(part, one + one - __u32x4_splat(1u32));
    part = __u32x4_min(part, one + one - part);
  } else {
    part = __u32x4_min(part, one);
  }
  return __u32x4_shr(__u32x4_shl(part, 8) - part + __u32x4_shr(one, 1), scale);
}

// The sums of the cells up to each of four cells. The last lane of `before`
// is the sum of the cells before them.
@inline
function summed(cells: u32x4, before: u32x4): u32x4 {
  let zero = __f32x4_splat(0.0f32);
  let v = __f32x4_from_bits(cells);
  let evens = __f32x4_zip_lo(v, __f32x4_swap_halves(v));
  let pairs = cells + __f32x4_to_bits(__f32x4_zip_lo(zero, evens));
  let p = __f32x4_from_bits(pairs);
  let low = __u32x4_and(__f32x4_to_bits(__f32x4_zip_lo(p, p)), __u32x4_of(0u32, 0u32, 4294967295u32, 4294967295u32));
  let b = __f32x4_from_bits(before);
  let high = __f32x4_zip_hi(b, b);
  return pairs + low + __f32x4_to_bits(__f32x4_zip_hi(high, high));
}

// `out` with the coverage `v` from `from` to before `to`. It can write up to
// 63 pixels more, and `out` has 64 bytes or more after `to`. There is no call
// here, so that the loops of `swept` can keep their lane values in registers.
@inline
function run(own out: u8[], from: i32, to: i32, v: u8): u8[] {
  let lanes = __u8x16_splat(v);
  let i = from;
  while (i >= 0 && i < to && i <= out.len() - 64) {
    out = __u8x16_with(__u8x16_with(out, i, lanes), i + 16, lanes);
    out = __u8x16_with(__u8x16_with(out, i + 32, lanes), i + 48, lanes);
    i += 64;
  }
  return out;
}

// Writes `rows` rows of pixels from `at` in `out`, from the cells of a band.
// The cells and the bits of the rows are 0 after it. It makes 8 pixels at a
// time from the start of a changed group, because the cells that an edge
// changes in a row are often in two groups. The pixels that it writes after
// the end of a row are in the row after it, which then writes them again.
@noinline
function swept(own out: u8[], own acc: u8[], own bits: i64[], b: Band, rows: i32, at: i32, even_odd: boolean): (u8[], u8[], i64[]) {
  let Band { w, stride, words, scale, dense: _ } = b;
  let zero = __u32x4_splat(0u32);
  for r in 0..rows {
    let done = 0;
    let sum = zero;
    // The coverage of the last pixel, which the pixels before the next
    // changed group have also.
    let last = 0u8;
    for k in 0..words {
      let left = bits[r * words + k] as u64;
      if (left == 0u64) {
        continue;
      }
      bits = bits.with(r * words + k, 0i64);
      if (done > 256 * k) {
        left &= ~1u64;
      }
      while (left != 0u64) {
        let g = __ctz64(left);
        left &= ~(3u64 << g as u64);
        let x = 256 * k + 4 * g;
        if (x > done) {
          out = run(out, at + done, at + x, last);
        }
        let c = r * stride + 4 * x;
        let o = at + x;
        if (c < 0 || c > acc.len() - 32 || o < 0 || o > out.len() - 16) {
          break;
        }
        let left_sums = summed(__u32x4_load(acc, c), sum);
        sum = summed(__u32x4_load(acc, c + 16), left_sums);
        acc = __u32x4_with(__u32x4_with(acc, c, zero), c + 16, zero);
        let right = levels(sum, scale, even_odd);
        let pixels = __u32x4_narrow(levels(left_sums, scale, even_odd), right);
        out = __u8x16_with(out, o, __u16x8_narrow(pixels, pixels));
        last = __u32x4_lane(right, 3) as u8;
        done = x + 8;
      }
    }
    if (done < w) {
      out = run(out, at + done, at + w, last);
    }
    at += w;
  }
  return (out, acc, bits);
}

// Copies the row of `w` pixels at `at` to the `count` rows after it. Each
// copy has all the rows that are there before it.
function repeated(own out: u8[], at: i32, w: i32, count: i32): u8[] {
  let done = 1;
  while (done <= count) {
    let rows = done.min(count + 1 - done);
    let to = at + done * w;
    for i in 0..rows * w {
      out = out.with(to + i, out[at + i]);
    }
    done += rows;
  }
  return out;
}

// The end of the rows from `y0` where each edge of `active` goes straight
// down. It is `y0` when an edge does not, or when it does not start at `y0`
// or above it.
function straight(edges: f64[], active: i32[], y0: i32, h: i32): i32 {
  let end = h;
  for e in active {
    let k = e * EDGE;
    if (edges[k + 4] != 0.0 || edges[k + 2] > y0 as f64) {
      return y0;
    }
    end = end.min(edges[k + 3] as i32);
  }
  return end;
}

// `active` without the edges that end above the row `y`.
function remaining(own active: i32[], edges: f64[], y: i32): i32[] {
  let kept = 0;
  for i in 0..active.len() {
    let e = active[i];
    if (edges[e * EDGE + 3] > y as f64) {
      active = active.with(kept, e);
      kept += 1;
    }
  }
  return active.truncate(kept);
}

// The most columns and rows of a mask that has one band.
const SMALL: i32 = 64;

// `covered` for a small mask. Its band has all the rows, and it has no marks,
// so each cell of a row is read.
@noinline
function covered_small(edges: f64[], w: i32, h: i32, even_odd: boolean): u8[] {
  let count = edges.len() / EDGE;
  // A row has the 3 cells after its last pixel, and `swept_all` reads the
  // cells of 8 pixels together.
  let stride = 4 * (w + 7 & -8) + 32;
  let scale = 20.min(__clz32(count as u32) - 1);
  let b = Band { w: w, stride: stride, words: 1, scale: scale, dense: true };
  let all = __alloc_i32(count);
  for e in 0..count {
    all = all.with(e, e);
  }
  let (acc, _) = crossed(__alloc_u8(stride * h), __alloc_i64(h), b, edges, all, 0, h);
  // `swept_all` writes each pixel, so no byte needs a value first.
  return swept_all(unsafe { __alloc_u8_uninit(w * h + 16) }, acc, b, h, even_odd).truncate(w * h);
}

// The coverages of all the pixels of a band, from its cells. The pixels after
// the end of a row are in the row after it, which then writes them again.
@noinline
function swept_all(own out: u8[], acc: u8[], b: Band, rows: i32, even_odd: boolean): u8[] {
  let zero = __u32x4_splat(0u32);
  for r in 0..rows {
    let sum = zero;
    let c = r * b.stride;
    let o = r * b.w;
    let end = o + b.w;
    while (o < end && c >= 0 && c <= acc.len() - 32 && o >= 0 && o <= out.len() - 16) {
      let left = summed(__u32x4_load(acc, c), sum);
      sum = summed(__u32x4_load(acc, c + 16), left);
      let pixels = __u32x4_narrow(levels(left, b.scale, even_odd), levels(sum, b.scale, even_odd));
      out = __u8x16_with(out, o, __u16x8_narrow(pixels, pixels));
      c += 32;
      o += 8;
    }
  }
  return out;
}

// The coverage of the pixels of a mask of `w` by `h` pixels, from its
// edges.
function covered(edges: f64[], w: i32, h: i32, even_odd: boolean): u8[] {
  edges = inside(edges, w);
  if (w <= SMALL && h <= SMALL) {
    return covered_small(edges, w, h, even_odd);
  }
  let bands = h + BAND - 1 >> 4;
  let (order, starts) = by_band(edges, bands);
  // `run` and `swept` write after the last row. `swept` and `repeated` write
  // each pixel of each row, so no byte needs a value first.
  let out = unsafe { __alloc_u8_uninit(w * h + 64) };
  let rows = h.min(BAND);
  // An edge can mark the group of the third cell after the last pixel, and
  // `swept` reads the 4 cells after that group. The cells of a mark word are
  // in one row.
  let stride = 4 * (w + 265 & -256);
  let band = Band { w: w, stride: stride, words: stride >> 10, scale: 20, dense: false };
  let acc = __alloc_u8(band.stride * rows);
  let bits = __alloc_i64(band.words * rows);
  let active: i32[] = [];
  let b = 0;
  while (b < bands) {
    let y0 = b * BAND;
    let y1 = h.min(y0 + BAND);
    for k in starts[b]..starts[b + 1] {
      active = active.append(order[k]);
    }
    let end = straight(edges, active, y0, h);
    let last = if (end >= y1) { y0 + 1 } else { y1 };
    // The sum of the cells of a row is less than 2^31.
    let scale = 20.min(__clz32(active.len() as u32) - 1);
    if (scale != band.scale) {
      band = Band { ...band, scale: scale };
    }
    let (a, m) = crossed(acc, bits, band, edges, active, y0, last);
    acc = a;
    bits = m;
    let (o, a2, m2) = swept(out, acc, bits, band, last - y0, y0 * w, even_odd);
    out = o;
    acc = a2;
    bits = m2;
    b += 1;
    if (last < y1) {
      while (b < bands && h.min((b + 1) * BAND) <= end && starts[b] == starts[b + 1]) {
        b += 1;
      }
      out = repeated(out, y0 * w, w, h.min(b * BAND) - y0 - 1);
    }
    active = remaining(active, edges, b * BAND);
  }
  return out.truncate(w * h);
}
```

### `fill`

The mask is the part of `within` that the bounds of the path touch. The control points of a curve are in the bounds, so the mask can have empty pixels at its edges.

```fern
<<pub function fill>>=
// The rule that gives the points that a path covers, from their winding
// numbers.
pub enum Rule { NonZero, EvenOdd }

// A rectangle of pixels: the pixel (left, top) is its first, and it has
// `width` columns and `height` rows.
pub struct Region { left: i32, top: i32, width: i32, height: i32 }

// The coverage of the pixels of a rectangle. `coverage` has one byte for
// each pixel, row after row from the top: 0 for a pixel that the path does
// not touch, and 255 for a pixel that it covers.
pub struct Mask { left: i32, top: i32, width: i32, height: i32, coverage: u8[] }

// The part of `within` that the bounds `b` touch. Its width or its height
// is 0 or less when they touch no pixel.
function touched(b: Bounds, within: Region): Region {
  let left = (b.left.floor() as i32).max(within.left);
  let top = (b.top.floor() as i32).max(within.top);
  let right = (b.right.ceil() as i32).min(within.left + within.width);
  let bottom = (b.bottom.ceil() as i32).min(within.top + within.height);
  return Region { left: left, top: top, width: right - left, height: bottom - top };
}

// The coverage of the pixels of `within` that `p` fills with the rule
// `rule`. The mask has no pixel for a path that touches no pixel of
// `within`, and for a path that the module cannot read.
pub function fill(p: Path, rule: Rule, within: Region): Mask {
  let (mask, _) = fill_with(p, rule, within, MAX_WORK);
  return mask;
}

// `fill` for a caller with a budget of work. The second value is the work
// of the mask. A fill that needs more work than `most` has no pixel, and
// the second value is then more than `most`.
pub function fill_with(p: Path, rule: Rule, within: Region, most: i64): (Mask, i64) {
  let none = Mask { left: within.left, top: within.top, width: 0, height: 0, coverage: [] };
  if (!readable(p) || within.width <= 0 || within.height <= 0) {
    return (none, 0i64);
  }
  let Some(b) = p.bounds() else {
    return (none, 0i64);
  };
  let r = touched(b, within);
  if (r.width <= 0 || r.height <= 0 || r.width as i64 * (r.height as i64) > MAX_PIXELS) {
    return (none, 0i64);
  }
  let o = Point { x: 0.0 - r.left as f64, y: 0.0 - r.top as f64 };
  let lines = lines_of(r.width, r.height, p, o);
  if (lines > MAX_EDGES as f64 || 2.0 * lines > most as f64) {
    return (none, 2i64 * (lines as i64));
  }
  // The first lines of a small path then need no larger array.
  let room = __alloc_f64(2 * EDGE * (lesser(lines, 64.0) as i32)).truncate(0);
  let edges = traced(room, r.width, r.height, p, o);
  let work = 2i64 * (lines as i64) + crossings(edges, r.width);
  if (work > most) {
    return (none, work);
  }
  let even_odd = match (rule) {
    NonZero => false,
    EvenOdd => true,
  };
  return (Mask { left: r.left, top: r.top, width: r.width, height: r.height, coverage: covered(edges, r.width, r.height, even_odd) }, work);
}
```

### The pieces of a stroke

A *nib* has the numbers of one stroke: the transform without its translation, the inverse of that, and one half of the width of the pen. A direction is a vector of length 1 in the coordinates of the path. The pen is a circle there, so a transform that is not uniform gives a pen that is an ellipse in pixels.

A stroke is the sum of pieces: a piece for each line, a piece for each corner on its outer side, and a piece for each cap. Each piece goes around its points in one direction, so `NonZero` gives the pixels that one piece or more covers. Two pieces that touch have one edge in the two directions, and the two edges add nothing. Thus `band` and `corner` do not add an edge between two pieces, and the edges are the outline of the stroke.

Some corners come to a point. The sides of the two lines then go to that point, and the corner has no piece. Almost all the corners in a curve are of this type. Thus a line of a curve has only two edges. `smoothed` makes the edges of a run of such lines in one loop, with no `Seg` for each line.

An arc is cubic curves, and `nib.arc` is the largest angle of one curve that stays within 1/32 of a pixel of the circle.

```fern
<<the pieces of a stroke>>=
// The shape of the end of an open subpath, and of the two ends of a dash.
// `Butt` ends the stroke at the end of the line. `RoundCap` adds one half
// of a disc. `SquareCap` adds one half of the width of the pen.
pub enum Cap { Butt, RoundCap, SquareCap }

// The shape of the corner between two lines. `Miter` continues the two
// sides to the point where they meet. `RoundJoin` adds a part of a disc.
// `Bevel` adds a triangle.
pub enum Join { Miter, RoundJoin, Bevel }

// A pen. `width` is in the coordinates of the path. A `Miter` corner
// becomes a `Bevel` corner when its length is more than `miter_limit` times
// `width`. `dashes` has the lengths of the dashes and of the gaps between
// them, in turn, and an empty array gives a line with no gaps. `phase` is
// the length into the pattern at the start of each subpath.
pub struct Pen { width: f64, cap: Cap, join: Join, miter_limit: f64, dashes: f64[], phase: f64 }

// A pen of the width `width` with the defaults of PDF: `Butt` caps, `Miter`
// corners with the limit 10, and no dashes.
pub function pen(width: f64): Pen {
  return Pen { width: width, cap: Butt, join: Miter, miter_limit: 10.0, dashes: [], phase: 0.0 };
}

// The most lines of one stroke.
pub const MAX_LINES: i32 = 262144;

const PI: f64 = 3.141592653589793;

struct Nib {
  w: i32,
  h: i32,
  a: f64,
  b: f64,
  c: f64,
  d: f64,
  ia: f64,
  ib: f64,
  ic: f64,
  id: f64,
  half: f64,
  radius: f64,
  reach: f64,
  cap: Cap,
  join: Join,
  miter: f64,
  arc: f64,
}

@inline
function plus(p: Point, v: Point): Point {
  return Point { x: p.x + v.x, y: p.y + v.y };
}

@inline
function minus(p: Point, v: Point): Point {
  return Point { x: p.x - v.x, y: p.y - v.y };
}

// The vector `v` of the path, in pixels.
@inline
function to_pixels(n: Nib, v: Point): Point {
  return Point { x: n.a * v.x + n.c * v.y, y: n.b * v.x + n.d * v.y };
}

// The vector `v` of pixels, in the coordinates of the path.
@inline
function to_path(n: Nib, v: Point): Point {
  return Point { x: n.ia * v.x + n.ic * v.y, y: n.ib * v.x + n.id * v.y };
}

// The length of the vector `v` of pixels, in the coordinates of the path.
@inline
function measure(n: Nib, v: Point): f64 {
  let u = to_path(n, v);
  return (u.x * u.x + u.y * u.y).sqrt();
}

// The direction `u` turned by one quarter, with the length of one half of
// the pen.
@inline
function across(n: Nib, u: Point): Point {
  return Point { x: 0.0 - u.y * n.half, y: u.x * n.half };
}

// A width that no edge is to the right of. An edge to the right of the mask
// stays, so the edges give the pixels that a stroke can change.
const WIDE: i32 = 2147483647;

@inline
function side(own edges: f64[], n: Nib, p: Point, q: Point): f64[] {
  return line(edges, WIDE, n.h, p.x, p.y, q.x, q.y);
}

// An end of a line that has its edge: no corner and no round cap is there.
const OPEN: f64 = 0.0;

// An end of a line with no edge, where the next piece starts at the two
// corners of the rectangle.
const FLUSH: f64 = 2.0;

// An end of a line at a corner that comes to a point. The sides of the two
// lines meet on the left and on the right, so the corner has no piece.
const POINTED: f64 = 3.0;

// A line of a stroke from `a` to `b`, with the direction `u` and the length
// `len` in the coordinates of the path. `side_a` tells the end at `a`:
// `OPEN`, `FLUSH`, `POINTED`, or the side of a corner. The sides of a
// `POINTED` corner meet at `a` plus `in_a` and at `a` minus `in_a`. For 1, the sides of the corner
// meet on the left of the line, at `a` plus `in_a`. For -1 they meet on the
// right. `side_b` and `in_b` are the same for `b`.
struct Seg { a: Point, b: Point, u: Point, len: f64, in_a: Point, side_a: f64, in_b: Point, side_b: f64 }

// The ends of the left side and of the right side of a line at its end `p`.
// `o` is one half of the pen to the left of the line, and `v` and `side` are
// `in_a` and `side_a` of a `Seg`, or `in_b` and `side_b`.
@inline
function ends_at(p: Point, o: Point, v: Point, side: f64): (Point, Point) {
  let left = plus(p, if (side == 1.0 || side == POINTED) { v } else { o });
  if (side == -1.0) {
    return (left, plus(p, v));
  }
  return (left, minus(p, if (side == POINTED) { v } else { o }));
}

// Adds the piece of the line `s`: its two sides, and the edge of each end
// that is `OPEN`. The inner corner at an end with a corner is the point
// where the sides of the corner meet.
function band(own edges: f64[], n: Nib, s: Seg): f64[] {
  let o = to_pixels(n, across(n, s.u));
  let (left_a, right_a) = ends_at(s.a, o, s.in_a, s.side_a);
  let (left_b, right_b) = ends_at(s.b, o, s.in_b, s.side_b);
  edges = side(side(edges, n, left_a, left_b), n, right_b, right_a);
  if (s.side_b == OPEN) {
    edges = side(edges, n, left_b, right_b);
  }
  return if (s.side_a == OPEN) { side(edges, n, right_a, left_a) } else { edges };
}

// The line from `a` to `b` with the direction `u`, with no corner.
@inline
function plain(n: Nib, a: Point, b: Point, u: Point): Seg {
  return Seg { a: a, b: b, u: u, len: measure(n, minus(b, a)), in_a: a, side_a: OPEN, in_b: a, side_b: OPEN };
}

// True when the outer side of a corner comes to a point. `dot` is the cosine
// of the angle between the two lines. A round corner has a point when the
// point is within 1/64 of a pixel of the arc.
@inline
function pointed(n: Nib, dot: f64, round: boolean): boolean {
  let shape = join_number(n.join);
  if (round || shape == 1) {
    return n.radius * (1.0 - dot) <= 0.0625;
  }
  return shape == 0 && dot >= n.miter;
}

// The point where the inner sides of the corner between the lines `s` and
// `t` meet, from the corner, and the side of the lines where it is. The
// side is `FLUSH` for two lines of one direction. It is `OPEN` when one of
// the lines is too short for the sides to meet there. For a corner that is
// `POINTED`, the point is the one on the left. `round` is as in `join`.
function inner(n: Nib, s: Seg, t: Seg, round: boolean): (Point, f64) {
  let cross = s.u.x * t.u.y - s.u.y * t.u.x;
  let dot = s.u.x * t.u.x + s.u.y * t.u.y;
  if (cross == 0.0) {
    return (s.b, if (dot > 0.0) { FLUSH } else { OPEN });
  }
  if (!(1.0 + dot > 0.0) || n.half * cross.abs() / (1.0 + dot) > 0.5 * lesser(s.len, t.len)) {
    return (s.b, OPEN);
  }
  let (n1, n2) = (across(n, s.u), across(n, t.u));
  if (pointed(n, dot, round)) {
    return (to_pixels(n, Point { x: (n1.x + n2.x) / (1.0 + dot), y: (n1.y + n2.y) / (1.0 + dot) }), POINTED);
  }
  let turn = if (cross > 0.0) { 1.0 } else { -1.0 };
  return (to_pixels(n, Point { x: turn * (n1.x + n2.x) / (1.0 + dot), y: turn * (n1.y + n2.y) / (1.0 + dot) }), turn);
}

// Adds the arc of the pen at `v` that starts at the vector `from` and turns
// by `angle`, in the direction of the sides of a line.
function arc(own edges: f64[], n: Nib, v: Point, from: Point, angle: f64): f64[] {
  let count = greater((angle / n.arc).ceil(), 1.0) as i32;
  let step = angle / (count as f64);
  let (s, c) = (step.sin(), step.cos());
  let k = 4.0 / 3.0 * (0.25 * step).tan();
  let r = from;
  let at = plus(v, to_pixels(n, r));
  for i in 0..count {
    let next = Point { x: r.x * c + r.y * s, y: r.y * c - r.x * s };
    let first = plus(v, to_pixels(n, Point { x: r.x + k * r.y, y: r.y - k * r.x }));
    let second = plus(v, to_pixels(n, Point { x: next.x - k * next.y, y: next.y + k * next.x }));
    let to = plus(v, to_pixels(n, next));
    edges = cubic(edges, WIDE, n.h, Cubic { a: at, c: first, d: second, b: to });
    r = next;
    at = to;
  }
  return edges;
}

// The vector `from`, turned by `angle` in the direction of `arc`.
@inline
function turned_by(from: Point, angle: f64): Point {
  let (s, c) = (angle.sin(), angle.cos());
  return Point { x: from.x * c + from.y * s, y: from.y * c - from.x * s };
}

// Adds the outer side of a corner at `v`, between the vectors `from` and
// `to` to the two sides: a point for `pointed`, and a line if not. `dot` is
// the cosine of the angle between the two lines. `whole` adds the two edges
// from `v`, for a corner whose lines keep the edges of their ends.
function corner(own edges: f64[], n: Nib, v: Point, from: Point, to: Point, dot: f64, pointed: boolean, whole: boolean): f64[] {
  let p = plus(v, to_pixels(n, from));
  let q = plus(v, to_pixels(n, to));
  if (whole) {
    edges = side(edges, n, v, p);
  }
  if (pointed) {
    let tip = plus(v, to_pixels(n, Point { x: (from.x + to.x) / (1.0 + dot), y: (from.y + to.y) / (1.0 + dot) }));
    edges = side(side(edges, n, p, tip), n, tip, q);
  } else {
    edges = side(edges, n, p, q);
  }
  return if (whole) { side(edges, n, q, v) } else { edges };
}

// Adds the outer side of a round corner, which is an arc.
function round_corner(own edges: f64[], n: Nib, v: Point, from: Point, to: Point, cross: f64, dot: f64, whole: boolean): f64[] {
  if (whole) {
    edges = side(edges, n, v, plus(v, to_pixels(n, from)));
  }
  edges = arc(edges, n, v, from, cross.abs().atan2(dot));
  return if (whole) { side(edges, n, plus(v, to_pixels(n, to)), v) } else { edges };
}

// Adds the corner at `v` between a line of the direction `u1` and a line
// of the direction `u2`. The corner is round when `round` is true or the
// pen has `RoundJoin` corners. `whole` is true for a corner whose lines keep
// the edges of their ends.
function join(own edges: f64[], n: Nib, v: Point, u1: Point, u2: Point, round: boolean, whole: boolean): f64[] {
  let cross = u1.x * u2.y - u1.y * u2.x;
  let dot = u1.x * u2.x + u1.y * u2.y;
  if (cross == 0.0 && dot > 0.0) {
    return edges;
  }
  let (n1, n2) = (across(n, u1), across(n, u2));
  let from = if (cross > 0.0) { Point { x: 0.0 - n2.x, y: 0.0 - n2.y } } else { n1 };
  let to = if (cross > 0.0) { Point { x: 0.0 - n1.x, y: 0.0 - n1.y } } else { n2 };
  let point = pointed(n, dot, round);
  if (!point && (round || join_number(n.join) == 1)) {
    return round_corner(edges, n, v, from, to, cross, dot, whole);
  }
  return corner(edges, n, v, from, to, dot, point, whole);
}

@inline
function join_number(j: Join): i32 {
  return match (j) {
    Miter => 0,
    RoundJoin => 1,
    Bevel => 2,
  };
}

@inline
function cap_number(c: Cap): i32 {
  return match (c) {
    Butt => 0,
    RoundCap => 1,
    SquareCap => 2,
  };
}

// The line `s` with the cap of the pen at its start, for `first`, or at its
// end. A `SquareCap` makes the line longer. A `RoundCap` adds its arc, and
// the end of the line then has no edge.
function capped(own edges: f64[], n: Nib, s: Seg, first: boolean): (f64[], Seg) {
  let shape = cap_number(n.cap);
  if (shape == 0) {
    return (edges, s);
  }
  if (shape == 2) {
    let e = to_pixels(n, Point { x: s.u.x * n.half, y: s.u.y * n.half });
    return (edges, if (first) { Seg { ...s, a: minus(s.a, e) } } else { Seg { ...s, b: plus(s.b, e) } });
  }
  let o = across(n, s.u);
  if (first) {
    return (arc(edges, n, s.a, Point { x: 0.0 - o.x, y: 0.0 - o.y }, PI), Seg { ...s, side_a: FLUSH });
  }
  return (arc(edges, n, s.b, o, PI), Seg { ...s, side_b: FLUSH });
}

// Adds the disc of a `RoundCap` pen at `v`, for a line of no length.
function dot_at(own edges: f64[], n: Nib, v: Point): f64[] {
  if (cap_number(n.cap) == 1) {
    return arc(edges, n, v, Point { x: n.half, y: 0.0 }, 2.0 * PI);
  }
  return edges;
}
```

### The lines that a pen draws

`walked` makes the lines of a path, as an array with three numbers for each point: its x, its y and a tag. The tag `START` is the first point of a subpath. `SHARP` is a line with a corner at its start, and `SMOOTH` is a line that continues a curve. `CLOSED` is the line that closes a subpath.

A tag below 0 is a *jump*, which is a part of the path that the pen cannot draw into the mask. The tag of a jump is -1 minus the length of that part, which the dashes need.

A line or a curve is a jump when its box, made larger by the reach of the pen, does not touch the mask. A curve that needs more than `STEPS` lines becomes two halves, as for `fill`. Thus a very large curve costs lines only where the pen can draw.

`inked` adds the pieces of the lines. A *chain* is a run of lines with no jump. The piece of a line waits for the next line, because the corner between the two changes it. The first line of a subpath waits for the end of the subpath, because a closed subpath has a corner there.

On the inner side of a corner, the sides of the two lines meet at one point. The two pieces end at the line from the corner to that point, and thus they do not overlap. When a line is too short for that point, its piece stays a rectangle, and the two pieces overlap there.

```fern
<<the lines that a pen draws>>=
const START: f64 = 0.0;

const SHARP: f64 = 1.0;

const SMOOTH: f64 = 2.0;

const CLOSED: f64 = 3.0;

@inline
function vertex(own v: f64[], p: Point, tag: f64): f64[] {
  return v.append(p.x).append(p.y).append(tag);
}

// True when a box, made larger by the reach of the pen, touches the mask.
@inline
function near(n: Nib, left: f64, top: f64, right: f64, bottom: f64): boolean {
  return right + n.reach > 0.0 && left - n.reach < n.w as f64 && bottom + n.reach > 0.0 && top - n.reach < n.h as f64;
}

// Adds the line from `a` to `b` with the tag `tag`, or a jump.
function reached(own v: f64[], n: Nib, a: Point, b: Point, tag: f64): f64[] {
  if (near(n, lesser(a.x, b.x), lesser(a.y, b.y), greater(a.x, b.x), greater(a.y, b.y))) {
    return vertex(v, b, tag);
  }
  return vertex(v, b, -1.0 - measure(n, minus(b, a)));
}

// The points and the weights of the Gauss-Legendre rule with five points,
// for the range from 0 to 1.
const GAUSS_AT: f64[] = [0.046910077030668, 0.230765344947158, 0.5, 0.769234655052842, 0.953089922969332];

const GAUSS_WEIGHT: f64[] = [0.118463442528095, 0.239314335249683, 0.284444444444444, 0.239314335249683, 0.118463442528095];

// The length of the curve `k`, in the coordinates of the path.
function curve_length(n: Nib, k: Cubic): f64 {
  let sum = 0.0;
  for i in 0..5 {
    let t = GAUSS_AT[i];
    let u = 1.0 - t;
    let (p, q, r) = (3.0 * u * u, 6.0 * u * t, 3.0 * t * t);
    let x = p * (k.c.x - k.a.x) + q * (k.d.x - k.c.x) + r * (k.b.x - k.d.x);
    let y = p * (k.c.y - k.a.y) + q * (k.d.y - k.c.y) + r * (k.b.y - k.d.y);
    sum += GAUSS_WEIGHT[i] * measure(n, Point { x: x, y: y });
  }
  return sum;
}

function bent_steps(own v: f64[], k: Cubic, count: i32): f64[] {
  for i in 1..count {
    let t = i as f64 / (count as f64);
    let u = 1.0 - t;
    let (p, q, r, s) = (u * u * u, 3.0 * u * u * t, 3.0 * u * t * t, t * t * t);
    let x = p * k.a.x + q * k.c.x + r * k.d.x + s * k.b.x;
    let y = p * k.a.y + q * k.c.y + r * k.d.y + s * k.b.y;
    v = vertex(v, Point { x: x, y: y }, SMOOTH);
  }
  return vertex(v, k.b, SMOOTH);
}

// Adds the lines of the curve `k`, and a jump for each part that the pen
// cannot draw into the mask.
function bent(own v: f64[], n: Nib, k: Cubic): f64[] {
  if (v.len() > 3 * MAX_LINES) {
    return v;
  }
  let left = lesser(lesser(k.a.x, k.c.x), lesser(k.d.x, k.b.x));
  let top = lesser(lesser(k.a.y, k.c.y), lesser(k.d.y, k.b.y));
  let right = greater(greater(k.a.x, k.c.x), greater(k.d.x, k.b.x));
  let bottom = greater(greater(k.a.y, k.c.y), greater(k.d.y, k.b.y));
  if (!near(n, left, top, right, bottom)) {
    return vertex(v, k.b, -1.0 - curve_length(n, k));
  }
  let count = (12.0 * greater(bend(k.a, k.c, k.d), bend(k.c, k.d, k.b))).sqrt().ceil();
  if (count > STEPS) {
    let ac = mid(k.a, k.c);
    let cd = mid(k.c, k.d);
    let db = mid(k.d, k.b);
    let first = mid(ac, cd);
    let second = mid(cd, db);
    let m = mid(first, second);
    v = bent(v, n, Cubic { a: k.a, c: ac, d: first, b: m });
    return bent(v, n, Cubic { a: m, c: second, d: db, b: k.b });
  }
  return bent_steps(v, k, greater(count, 1.0) as i32);
}

// The curve of the verb `verb` from the point `at`, as a cubic curve. Its
// points start at `k` in the points of `p`.
function curve_of(p: Path, verb: u8, k: i32, at: Point, o: Point): Cubic {
  let c = point(p, k, o.x, o.y);
  let b = point(p, k + 2, o.x, o.y);
  if (verb == CUBIC) {
    return Cubic { a: at, c: c, d: b, b: point(p, k + 4, o.x, o.y) };
  }
  let first = Point { x: at.x + (c.x - at.x) * 2.0 / 3.0, y: at.y + (c.y - at.y) * 2.0 / 3.0 };
  let second = Point { x: b.x + (c.x - b.x) * 2.0 / 3.0, y: b.y + (c.y - b.y) * 2.0 / 3.0 };
  return Cubic { a: at, c: first, d: second, b: b };
}

// Adds the verb `verb` from the point `at` of a subpath that starts at
// `start`.
function walked_verb(own v: f64[], n: Nib, p: Path, verb: u8, k: i32, at: Point, start: Point, o: Point): f64[] {
  if (verb == MOVE) {
    return vertex(v, point(p, k, o.x, o.y), START);
  }
  if (verb == LINE) {
    return reached(v, n, at, point(p, k, o.x, o.y), SHARP);
  }
  if (verb == CLOSE) {
    return vertex(reached(v, n, at, start, CLOSED), start, START);
  }
  let from = v.len();
  v = bent(v, n, curve_of(p, verb, k, at, o));
  if (v.len() > from + 2 && v[from + 2] == SMOOTH) {
    return v.with(from + 2, SHARP);
  }
  return v;
}

// The lines of `p`, whose first verb is a move. The points of the path
// move by `o`.
function walked(p: Path, n: Nib, o: Point): f64[] {
  let v: f64[] = [];
  let start = o;
  let at = o;
  let k = 0;
  for verb in p.verbs {
    let count = points_of(verb);
    v = walked_verb(v, n, p, verb, k, at, start, o);
    if (verb == MOVE) {
      start = point(p, k, o.x, o.y);
      at = start;
    } else if (verb == CLOSE) {
      at = start;
    } else {
      at = point(p, k + 2 * count - 2, o.x, o.y);
    }
    k += 2 * count;
  }
  return v;
}

// A run of lines with no jump. `start` is the first point of the subpath.
// `lines` is true after a line, also a line of no length. `first` is true
// for the run that starts the subpath. When `has` is true, `pend` is the
// last line, whose piece waits for the corner at its end. `lead` is true
// when that line is the first of the subpath. When `waits` is true, `head`
// is the first line of the subpath, whose piece waits for the end of the
// subpath.
struct Chain { start: Point, at: Point, lines: boolean, first: boolean, pend: Seg, has: boolean, lead: boolean, head: Seg, waits: boolean }

// The run at the start of a subpath at `p`.
function chain_at(n: Nib, p: Point): Chain {
  let none = plain(n, p, p, p);
  return Chain { start: p, at: p, lines: false, first: true, pend: none, has: false, lead: false, head: none, waits: false };
}

// Adds what remains of the run `c` at the end of its subpath: the pieces of
// the lines that wait, and the caps.
function finished(own edges: f64[], n: Nib, c: Chain): f64[] {
  if (c.has) {
    let (e, last) = capped(edges, n, c.pend, false);
    let (f, only) = if (c.lead) { capped(e, n, last, true) } else { (e, last) };
    edges = band(f, n, only);
  } else if (c.lines) {
    edges = dot_at(edges, n, c.at);
  }
  if (c.waits) {
    let (e, head) = capped(edges, n, c.head, true);
    edges = band(e, n, head);
  }
  return edges;
}

// Ends the run `c` at a jump to `to`, and gives the run after it.
function jumped(own edges: f64[], n: Nib, c: Chain, to: Point): (f64[], Chain) {
  let next = Chain { start: c.start, at: to, lines: false, first: false, pend: c.pend, has: false, lead: false, head: c.head, waits: c.waits };
  if (!c.has) {
    return (if (c.lines) { dot_at(edges, n, c.at) } else { edges }, next);
  }
  let (e, last) = capped(edges, n, c.pend, false);
  if (c.lead) {
    return (e, Chain { ...next, head: last, waits: true });
  }
  return (band(e, n, last), next);
}

// Adds the corner of a subpath that closes, and gives the run after it.
function closed(own edges: f64[], n: Nib, c: Chain): (f64[], Chain) {
  if (!c.has || !c.waits) {
    return (finished(edges, n, c), chain_at(n, c.start));
  }
  let (v, turn) = inner(n, c.pend, c.head, false);
  if (turn != POINTED) {
    edges = join(edges, n, c.start, c.pend.u, c.head.u, false, turn == OPEN);
  }
  edges = band(edges, n, Seg { ...c.pend, in_b: v, side_b: turn });
  return (band(edges, n, Seg { ...c.head, in_a: v, side_a: turn }), chain_at(n, c.start));
}

// Adds the corner between the last line of the run `c` and the line `s`,
// and the piece of that last line when it does not wait.
function cornered(own edges: f64[], n: Nib, c: Chain, s: Seg, smooth: boolean): (f64[], Chain) {
  let (v, turn) = inner(n, c.pend, s, smooth);
  let done = Seg { ...c.pend, in_b: v, side_b: turn };
  let next = Chain { ...c, at: s.b, lines: true, pend: Seg { ...s, in_a: v, side_a: turn }, has: true, lead: false };
  if (turn != POINTED) {
    edges = join(edges, n, c.at, c.pend.u, s.u, smooth, turn == OPEN);
  }
  if (c.lead) {
    return (edges, Chain { ...next, head: done, waits: true });
  }
  return (band(edges, n, done), next);
}

// Adds the line from the end of the run `c` to `to`, with the corner or
// the cap at its start.
function inked_line(own edges: f64[], n: Nib, c: Chain, to: Point, tag: f64): (f64[], Chain) {
  let len = measure(n, minus(to, c.at));
  let next = Chain { ...c, at: to, lines: true };
  if (len > 0.0) {
    let u = to_path(n, minus(to, c.at));
    let s = plain(n, c.at, to, Point { x: u.x / len, y: u.y / len });
    if (c.has) {
      let (e, after) = cornered(edges, n, c, s, tag == SMOOTH);
      edges = e;
      next = after;
    } else {
      let (e, first) = if (c.first) { (edges, s) } else { capped(edges, n, s, true) };
      edges = e;
      next = Chain { ...c, at: to, lines: true, pend: first, has: true, lead: c.first };
    }
  }
  if (tag == CLOSED) {
    return closed(edges, n, next);
  }
  return (edges, next);
}

// Adds the pieces of the lines from `i` in `v` whose corners at their start
// come to a point. It gives the place of the next line, and the run before
// that line. `c` has a line that waits, and that line is not the first of its
// subpath.
@noinline
function smoothed(own edges: f64[], n: Nib, c: Chain, v: f64[], i: i32, most: i32): (f64[], i32, Chain) {
  let s = c.pend;
  let (px, py) = (s.a.x, s.a.y);
  let (ax, ay) = (c.at.x, c.at.y);
  let (ux, uy, len) = (s.u.x, s.u.y, s.len);
  let o = to_pixels(n, across(n, s.u));
  let (left, right) = ends_at(s.a, o, s.in_a, s.side_a);
  let (lx, ly, rx, ry) = (left.x, left.y, right.x, right.y);
  let (ix, iy) = (0.0, 0.0);
  let begin = i;
  while (i + 2 < v.len() && edges.len() <= most) {
    let (x, y, tag) = (v[i], v[i + 1], v[i + 2]);
    if (tag != SHARP && tag != SMOOTH) {
      break;
    }
    let (dx, dy) = (n.ia * (x - ax) + n.ic * (y - ay), n.ib * (x - ax) + n.id * (y - ay));
    let next = (dx * dx + dy * dy).sqrt();
    if (!(next > 0.0)) {
      break;
    }
    let each = 1.0 / next;
    let (wx, wy) = (dx * each, dy * each);
    let cross = ux * wy - uy * wx;
    let dot = ux * wx + uy * wy;
    if (cross == 0.0 || !(1.0 + dot > 0.0) || n.half * cross.abs() > 0.5 * lesser(len, next) * (1.0 + dot) || !pointed(n, dot, tag == SMOOTH)) {
      break;
    }
    let size = n.half / (1.0 + dot);
    let (mx, my) = (0.0 - (uy + wy) * size, (ux + wx) * size);
    ix = n.a * mx + n.c * my;
    iy = n.b * mx + n.d * my;
    edges = line_edge(edges, WIDE, n.h, lx, ly, ax + ix, ay + iy);
    edges = line_edge(edges, WIDE, n.h, ax - ix, ay - iy, rx, ry);
    lx = ax + ix;
    ly = ay + iy;
    rx = ax - ix;
    ry = ay - iy;
    px = ax;
    py = ay;
    ax = x;
    ay = y;
    ux = wx;
    uy = wy;
    len = next;
    i += 3;
  }
  if (i == begin) {
    return (edges, i, c);
  }
  let (a, b) = (Point { x: px, y: py }, Point { x: ax, y: ay });
  let last = Seg { a: a, b: b, u: Point { x: ux, y: uy }, len: len, in_a: Point { x: ix, y: iy }, side_a: POINTED, in_b: b, side_b: OPEN };
  return (edges, i, Chain { ...c, at: b, pend: last });
}

// The edges of the pieces of the lines `v`. The function stops after the
// piece that makes more than `most` edges.
function inked(v: f64[], n: Nib, most: i32): f64[] {
  let edges: f64[] = [];
  let c = chain_at(n, Point { x: 0.0, y: 0.0 });
  let i = 0;
  while (i + 2 < v.len() && edges.len() / EDGE <= most) {
    if (c.has && !c.lead && c.pend.side_a != OPEN) {
      let (e, k, next) = smoothed(edges, n, c, v, i, most * EDGE);
      edges = e;
      c = next;
      if (k != i) {
        i = k;
        continue;
      }
    }
    let to = Point { x: v[i], y: v[i + 1] };
    let tag = v[i + 2];
    if (tag == START) {
      edges = finished(edges, n, c);
      c = chain_at(n, to);
    } else if (tag < 0.0) {
      let (e, next) = jumped(edges, n, c, to);
      edges = e;
      c = next;
    } else {
      let (e, next) = inked_line(edges, n, c, to, tag);
      edges = e;
      c = next;
    }
    i += 3;
  }
  return finished(edges, n, c);
}
```

### The dashes of a pen

`dashed` makes the lines of the dashes from the lines of a path. A *walk* has the place in the pattern: the number of the length, and how much of that length remains. The lengths with an even number are dashes, and the others are gaps. Each subpath starts at the phase of the pen.

A jump moves the walk and adds no dash. The part of a long line that the pen cannot draw into the mask is a jump also. Thus a line costs only the dashes that the mask can show. Each dash after the first of a subpath starts with a jump, which gives it a cap. When a closed subpath ends in a dash, that dash and the first dash get a corner between them.

`steps_of` gives the most steps that the dashes can need, from the lengths of the lines. `stroke` reads it before it makes a dash, so a pattern of very short dashes costs only one pass over the lines. A dash is two steps, and it has four edges when it has `Butt` caps. Thus `stroke` makes the dashes only when two times the steps is in the limit of the edges.

```fern
<<the dashes of a pen>>=
// The lengths of the dashes and the gaps of `p`, or an empty array for a pen
// with no dashes. A pattern with an odd count of lengths is there two
// times.
function pattern(p: Pen): f64[] {
  let sum = 0.0;
  for length in p.dashes {
    if (!(length >= 0.0)) {
      return [];
    }
    sum += length;
  }
  if (!(sum > 0.0) || !sum.is_finite() || !p.phase.is_finite()) {
    return [];
  }
  let out = p.dashes;
  if (out.len() % 2 == 1) {
    for length in p.dashes {
      out = out.append(length);
    }
  }
  return out;
}

function sum_of(lengths: f64[]): f64 {
  let sum = 0.0;
  for length in lengths {
    sum += length;
  }
  return sum;
}

// A place in a pattern. `at` is the number of a length, and `left` is how
// much of it remains. `open` is true when the last point of the dashes is
// in a dash that continues.
struct Walk { at: i32, left: f64, open: boolean }

// The walk `w` after `distance` more, with no dash that continues.
function advanced(lengths: f64[], w: Walk, distance: f64): Walk {
  let period = sum_of(lengths);
  let d = distance - (distance / period).floor() * period;
  if (!(d >= 0.0)) {
    d = 0.0;
  }
  let (at, left) = (w.at, w.left);
  let turns = 0;
  while (d >= left && (d > 0.0 || left > 0.0) && turns <= lengths.len()) {
    d -= left;
    at = (at + 1) % lengths.len();
    left = lengths[at];
    turns += 1;
  }
  return Walk { at: at, left: greater(left - d, 0.0), open: false };
}

// The parts of the range from `t0` to `t1` of a line where one coordinate
// is between `low` and `high`. The coordinate starts at `from` and changes
// by `delta`.
function cut(t0: f64, t1: f64, from: f64, delta: f64, low: f64, high: f64): (f64, f64) {
  if (delta == 0.0) {
    return if (from < low || from > high) { (1.0, 0.0) } else { (t0, t1) };
  }
  let (p, q) = ((low - from) / delta, (high - from) / delta);
  return (greater(t0, lesser(p, q)), lesser(t1, greater(p, q)));
}

@inline
function along(a: Point, b: Point, t: f64): Point {
  return Point { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t };
}

// The walk `w` at the next length of the pattern.
@inline
function turned(lengths: f64[], w: Walk): Walk {
  let at = (w.at + 1) % lengths.len();
  return Walk { at: at, left: lengths[at], open: false };
}

// The part of the line from `a` to `b` that the pen can draw into the mask,
// as two places from 0 to 1. The first is not below the second when the pen
// can draw no part.
function shown(n: Nib, a: Point, b: Point): (f64, f64) {
  let (x0, x1) = cut(0.0, 1.0, a.x, b.x - a.x, 0.0 - n.reach, n.w as f64 + n.reach);
  return cut(x0, x1, a.y, b.y - a.y, 0.0 - n.reach, n.h as f64 + n.reach);
}

// Adds the dashes of the part from the place `t0` to the place `t1` of the
// line from `a` to `b`, which has the length `length`.
function dashed_part(own out: f64[], lengths: f64[], w: Walk, a: Point, b: Point, length: f64, t0: f64, t1: f64, tag: f64): (f64[], Walk) {
  let part = (t1 - t0) * length;
  let pos = 0.0;
  while (pos < part) {
    let step = lesser(w.left, part - pos);
    if (w.at % 2 == 0) {
      if (!w.open) {
        out = vertex(out, along(a, b, t0 + pos / length), -1.0);
      }
      out = vertex(out, along(a, b, if (step >= part - pos) { t1 } else { t0 + (pos + step) / length }), tag);
    }
    pos += step;
    w = if (step >= w.left) { turned(lengths, w) } else { Walk { at: w.at, left: w.left - step, open: w.at % 2 == 0 } };
  }
  return (out, w);
}

// Adds the dashes of the line from `a` to `b`.
function dashed_line(own out: f64[], lengths: f64[], w: Walk, n: Nib, a: Point, b: Point, tag: f64): (f64[], Walk) {
  let length = measure(n, minus(b, a));
  if (!(length > 0.0)) {
    if (w.at % 2 != 0) {
      return (out, w);
    }
    if (!w.open) {
      out = vertex(out, b, -1.0);
    }
    return (vertex(out, b, tag), Walk { at: w.at, left: w.left, open: true });
  }
  let (t0, t1) = shown(n, a, b);
  if (!(t0 < t1)) {
    return (out, advanced(lengths, w, length));
  }
  if (t0 > 0.0) {
    w = advanced(lengths, w, t0 * length);
  }
  let (o, after) = dashed_part(out, lengths, w, a, b, length, t0, t1, tag);
  if (t1 < 1.0) {
    return (o, advanced(lengths, after, (1.0 - t1) * length));
  }
  return (o, after);
}

// The most steps that the dashes of the lines `v` can need. A line needs
// one step for each length of the pattern, and one more for each length
// that starts in the part of the line that the pen can draw.
function steps_of(v: f64[], lengths: f64[], n: Nib): f64 {
  let period = sum_of(lengths);
  let count = lengths.len() as f64;
  let steps = 0.0;
  let at = Point { x: 0.0, y: 0.0 };
  let i = 0;
  while (i + 2 < v.len()) {
    let to = Point { x: v[i], y: v[i + 1] };
    if (v[i + 2] > START) {
      let (t0, t1) = shown(n, at, to);
      steps += greater(t1 - t0, 0.0) * measure(n, minus(to, at)) / period * count;
    }
    steps += count;
    at = to;
    i += 3;
  }
  return steps;
}

// The lines of the dashes of the lines `v`.
function dashed(v: f64[], lengths: f64[], phase: f64, n: Nib): f64[] {
  let out: f64[] = [];
  let w = Walk { at: 0, left: lengths[0], open: false };
  let at = Point { x: 0.0, y: 0.0 };
  let i = 0;
  while (i + 2 < v.len()) {
    let to = Point { x: v[i], y: v[i + 1] };
    let tag = v[i + 2];
    if (tag == START) {
      let first = advanced(lengths, Walk { at: 0, left: lengths[0], open: false }, phase);
      out = vertex(out, to, START);
      w = Walk { at: first.at, left: first.left, open: first.at % 2 == 0 };
    } else if (tag < 0.0) {
      w = advanced(lengths, w, -1.0 - tag);
    } else {
      let (o, after) = dashed_line(out, lengths, w, n, at, to, if (tag == CLOSED) { SHARP } else { tag });
      out = if (tag == CLOSED && after.open) { vertex(o, to, CLOSED) } else { o };
      w = after;
    }
    at = to;
    i += 3;
  }
  return out;
}
```

### `stroke`

The pen can touch the bounds of the path after the transform, made larger by the reach of the pen. The reach is one half of the width in pixels, times the limit of a `Miter` corner or times 1.5 for the other corners. `walked` uses the part of `within` in those bounds. The mask is then the rectangle of the pixels that the edges of the pieces can change. Thus it has no empty row and no empty column at its sides.

```fern
<<pub function stroke>>=
// The largest angle of one cubic curve of an arc with the radius `radius`
// in pixels.
function arc_of(radius: f64): f64 {
  let angle = 0.5 * PI;
  let error = 0.00027 * radius;
  while (error > 0.03125) {
    angle *= 0.5;
    error /= 64.0;
  }
  return angle;
}

// The nib of `p` after the transform `m`, for a mask with no pixels, or
// `None` for a pen or a transform that the module cannot read.
function nib_of(p: Pen, m: Matrix): Option[Nib] {
  let Some(back) = m.inverse() else {
    return None;
  };
  if (!(p.width > 0.0) || !(m.e + m.f).is_finite()) {
    return None;
  }
  let limit = if (p.miter_limit >= 1.0) { p.miter_limit } else { 1.0 };
  let far = match (p.join) {
    Miter => greater(limit, 1.5),
    RoundJoin => 1.5,
    Bevel => 1.5,
  };
  let scale = (m.a * m.a + m.b * m.b + m.c * m.c + m.d * m.d).sqrt();
  let reach = 0.5 * p.width * scale * far + 1.0;
  if (!(reach <= 0.5 * LIMIT) || !(back.a + back.b + back.c + back.d).is_finite()) {
    return None;
  }
  return Some(Nib {
    w: 0,
    h: 0,
    a: m.a,
    b: m.b,
    c: m.c,
    d: m.d,
    ia: back.a,
    ib: back.b,
    ic: back.c,
    id: back.d,
    half: 0.5 * p.width,
    radius: 0.5 * p.width * scale,
    reach: reach,
    cap: p.cap,
    join: p.join,
    miter: 2.0 / (limit * limit) - 1.0,
    arc: arc_of(0.5 * p.width * scale),
  });
}

// The edges of the dashes of the lines `v`, and the count of the edges
// that the function made. The edges are `None` for dashes that need more
// than `most` edges.
function dashes_of(v: f64[], lengths: f64[], p: Pen, n: Nib, most: i32): (Option[f64[]], i32) {
  if (!(2.0 * steps_of(v, lengths, n) <= most as f64)) {
    return (None, 0);
  }
  let edges = inked(dashed(v, lengths, p.phase, n), n, most);
  let made = edges.len() / EDGE;
  return if (made <= most) { (Some(edges), made) } else { (None, made) };
}

// The edges of the stroke of the lines `v`, and the count of the edges
// that the function made. The edges are those of the dashes when the pen
// has dashes and they need `most` edges at most. The stroke has no edges
// when it needs more than `most` edges with no dashes.
function stroked(v: f64[], p: Pen, n: Nib, most: i32): (f64[], i32) {
  let lengths = pattern(p);
  let wasted = 0;
  if (lengths.len() > 0) {
    let (dashes, made) = dashes_of(v, lengths, p, n, most);
    if let Some(edges) = dashes {
      return (edges, made);
    }
    wasted = made;
  }
  let edges = inked(v, n, most);
  let made = edges.len() / EDGE;
  return if (made <= most) { (edges, wasted + made) } else { ([], wasted + made) };
}

// The rectangle of the pixels that the edges can change, in a mask of `w`
// by `h` pixels.
function fitted(edges: f64[], w: i32, h: i32): Region {
  let (left, right) = (w as f64, 0.0);
  let (top, bottom) = (h as f64, 0.0);
  let i = 0;
  while (i + 5 < edges.len()) {
    left = lesser(left, lesser(edges[i], edges[i + 1]));
    right = greater(right, greater(edges[i], edges[i + 1]));
    top = lesser(top, edges[i + 2]);
    bottom = greater(bottom, edges[i + 3]);
    i += EDGE;
  }
  let x = greater(left, 0.0).floor() as i32;
  let y = top.floor() as i32;
  return Region { left: x, top: y, width: lesser(right, w as f64).ceil() as i32 - x, height: bottom.ceil() as i32 - y };
}

// The edges, moved to the left by `dx` and up by `dy`.
function moved(own edges: f64[], dx: f64, dy: f64): f64[] {
  let across = __f64x2_splat(dx);
  let down = __f64x2_splat(dy);
  let i = 0;
  while (i >= 0 && i <= edges.len() - EDGE) {
    edges = __f64x2_with(edges, i, __f64x2_load(edges, i) - across);
    edges = __f64x2_with(edges, i + 2, __f64x2_load(edges, i + 2) - down);
    i += EDGE;
  }
  return edges;
}

// The mask of the stroke of `q`, whose points are pixels, in the rectangle
// `r`. Also the count of the edges that the function made, and the work
// of the mask. The nib `n` has the size of `r`. The stroke makes `most`
// edges at most, and it has no pixel when its work is more than `work`.
function stroke_in(q: Path, pen: Pen, n: Nib, r: Region, most: i32, work: i64): (Mask, i32, i64) {
  let none = Mask { left: r.left, top: r.top, width: 0, height: 0, coverage: [] };
  let v = walked(q, n, Point { x: 0.0 - r.left as f64, y: 0.0 - r.top as f64 });
  if (v.len() > 3 * MAX_LINES) {
    return (none, 0, 0i64);
  }
  let (edges, made) = stroked(v, pen, n, most);
  let needed = 2i64 * ((edges.len() / EDGE) as i64) + crossings(edges, r.width);
  let fit = fitted(edges, r.width, r.height);
  if (needed > work || fit.width <= 0 || fit.height <= 0 || fit.width as i64 * (fit.height as i64) > MAX_PIXELS) {
    return (none, made, needed);
  }
  let coverage = covered(moved(edges, fit.left as f64, fit.top as f64), fit.width, fit.height, false);
  return (Mask { left: r.left + fit.left, top: r.top + fit.top, width: fit.width, height: fit.height, coverage: coverage }, made, needed);
}

// The coverage of the pixels of `within` that the pen `pen` covers when it
// goes along `p`. The path and the pen are in the coordinates before `m`,
// and `m` takes them to pixels. The mask has no pixel for a stroke that
// touches no pixel of `within`, and for a path, a pen or a transform that
// the module cannot read.
pub function stroke(p: Path, pen: Pen, m: Matrix, within: Region): Mask {
  let (mask, _, _) = stroke_with(p, pen, m, within, MAX_EDGES, MAX_WORK);
  return mask;
}

// `stroke` for a caller with a budget of work. The stroke makes `edges`
// edges at most, and not more than `MAX_EDGES`. The second value is the
// count of the edges that the function made, which can be some edges more
// than the limit. The third value is the work of the mask. A stroke that
// needs more work than `most` has no pixel, and the third value is then
// more than `most`.
pub function stroke_with(p: Path, pen: Pen, m: Matrix, within: Region, edges: i32, most: i64): (Mask, i32, i64) {
  let none = Mask { left: within.left, top: within.top, width: 0, height: 0, coverage: [] };
  let q = p.transformed(m);
  if (!readable(q) || within.width <= 0 || within.height <= 0) {
    return (none, 0, 0i64);
  }
  let Some(nib) = nib_of(pen, m) else {
    return (none, 0, 0i64);
  };
  let Some(b) = q.bounds() else {
    return (none, 0, 0i64);
  };
  let r = touched(Bounds { left: b.left - nib.reach, top: b.top - nib.reach, right: b.right + nib.reach, bottom: b.bottom + nib.reach }, within);
  if (r.width <= 0 || r.height <= 0) {
    return (none, 0, 0i64);
  }
  let limit = if (edges < MAX_EDGES) { edges } else { MAX_EDGES };
  return stroke_in(q, pen, Nib { ...nib, w: r.width, h: r.height }, r, limit, most);
}
```
