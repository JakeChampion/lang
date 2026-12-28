# Vector paths

This module has paths of lines and curves, and it gives the coverage of the pixels that a path fills.

## Model

A *path* is a list of verbs, and each verb has its points. `move_to` starts a subpath. `line_to`, `quad_to` and `cubic_to` add a line, a quadratic curve and a cubic curve from the current point. `close` adds a line to the start of the subpath. `rect` adds a rectangle as one subpath.

A `Matrix` is a transform of the plane. It has the six numbers that PDF, PostScript and SVG write, in the same order: the point (x, y) goes to (a * x + c * y + e, b * x + d * y + f). `m.then(n)` is the transform that applies `m` first. `Path.transformed(m)` gives the path with each point moved.

The coordinates of a path that `fill` reads are pixels. The pixel (x, y) is the square from (x, y) to (x + 1, y + 1), and y goes down. `fill(p, rule, within)` gives a `Mask`: a rectangle of pixels and one byte for each pixel. The byte is the part of the pixel that the path covers, from 0 to 255. The rectangle of the mask is the part of `within` that the path can touch, so a small path gives a small mask.

The *winding number* of a point counts the subpaths around it: a subpath that goes one way adds 1, and a subpath that goes the other way subtracts 1. With the rule `NonZero`, the path covers each point whose winding number is not 0. With the rule `EvenOdd`, it covers each point whose winding number is odd. `fill` closes each subpath that is open.

`fill` goes down the rows of the mask. In each row, it adds the signed area of each line to the pixels that the line crosses. The sum of the row from its left is then the mean winding number of each pixel. The rule gives the coverage from that number. The rasterizers of FreeType and of font-rs find the coverage in the same way.

## Contracts

- The coverage of a pixel is exact for a path of lines whose winding number is 0 or 1 in the pixel: it is the area of the pixel that the path covers, to the nearest of 255 parts.
- For a pixel that has parts with different winding numbers that are not 0, the coverage comes from the mean winding number. With `NonZero` the coverage is then not less than the exact value. With `EvenOdd` it can be less.
- A curve becomes lines that stay within 1/16 of a pixel of the curve.
- A path from another program is not trusted. No path makes the module read outside an array or loop without an end.
- A path with a coordinate that is not finite, or with a coordinate whose size is above `LIMIT`, gives a mask with no pixels. A path whose verbs and points do not agree does also.
- `line_to`, `quad_to` and `cubic_to` on a path with no verb add a move to (0, 0) first. A program can make a `Path` whose first verb is not a move. Such a path starts at (0, 0), and `transformed` gives the result a move to the place of that point.
- After `close`, the current point is the start of the subpath.
- The mask is in `within`, and the caller sets its size with `within`. A mask of more than `MAX_PIXELS` pixels has no pixels. `fill` also allocates 48 bytes for each line that can change a pixel.
- The time of `fill` is in proportion to three counts together: the rows of the mask, the rows and the columns that each line crosses in it, and the pixels that the path covers. A curve that is outside the mask costs the same as one line.
- `Matrix.inverse` gives `None` for a transform that has no inverse.

## Speed

`scripts/bench-vector` fills four shapes, and it compares the module with two Rust rasterizers. zeno keeps only the cells that an edge crosses, as FreeType does. ab_glyph_rasterizer has one number for each pixel, as font-rs does. The two use 32-bit floats, and the module uses 64-bit floats.

The table has microseconds for one fill: the least time of 200 fills on one x86-64 host on 2026-12-28, with `-O`. A fill makes a mask with one byte for each pixel, and the time has no part for the path.

| Shape | `std/vector` | zeno 0.3.3 | ab_glyph_rasterizer 0.1.10 |
|---|---|---|---|
| A rectangle of 599 by 599 pixels | 57 | 25 | 425 |
| A circle with a radius of 290 pixels | 72 | 41 | 426 |
| A circle with a radius of 10.5 pixels | 3.1 | 1.6 | 2.1 |
| 200 lines that cross, in 600 by 600 pixels | 975 | 3145 | 622 |

The module is not the fastest for any of the shapes. zeno needs about one half of its time for the first three. ab_glyph_rasterizer needs about two thirds of its time for the lines that cross, where zeno needs three times as much. #21515 has the profile and the next steps.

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
  let large = square.transformed(vector.scaling(2.0, 2.0).then(vector.translation(1.0, 0.0)));
  let n = vector.fill(large, vector.NonZero, vector.Region { left: 0, top: 0, width: 16, height: 16 });
  return if (n.left == 4 && n.width == 4 && n.coverage[0] == 255u8) { 0 } else { 3 };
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

<<the rows of a mask>>

<<pub function fill>>
```

### Module introduction

```fern
<<module introduction>>=
// This module has paths of lines and curves, and the coverage of the
// pixels that a path fills.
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

An *edge* is a line of the path that can change a pixel, cut to the rows of the mask. It is six numbers in an array. The first three are the x of its top, the y of its top, and the change of x for one row. The last three are the y of its bottom, the x of its bottom, and 1 or -1 for its direction. A line that goes up in the path is an edge that goes down, with the direction -1.

A line with no height is no edge. A line that is above the mask, below it or to its right changes no pixel, so it is no edge. A line whose height is so small that its slope is not finite is no edge: its area is less than any part of a pixel that a coverage can show.

```fern
<<the edges of a path>>=
// The count of the numbers of an edge.
const EDGE: i32 = 6;

// Adds the edge from (ax, ay) down to (bx, by), for a mask of `w` by `h`
// pixels.
function edge(own edges: f64[], w: i32, h: i32, a: Point, b: Point, dir: f64): f64[] {
  let low = h as f64;
  if (b.y <= 0.0 || a.y >= low || lesser(a.x, b.x) >= w as f64) {
    return edges;
  }
  let slope = (b.x - a.x) / (b.y - a.y);
  if (!slope.is_finite()) {
    return edges;
  }
  let top = if (a.y < 0.0) { a.x - a.y * slope } else { a.x };
  let bottom = if (b.y > low) { a.x + (low - a.y) * slope } else { b.x };
  return edges.append(top).append(greater(a.y, 0.0)).append(slope).append(lesser(b.y, low)).append(bottom).append(dir);
}

// Adds the line from (x0, y0) to (x1, y1) to the edges.
function line(own edges: f64[], w: i32, h: i32, x0: f64, y0: f64, x1: f64, y1: f64): f64[] {
  if (y0 < y1) {
    return edge(edges, w, h, Point { x: x0, y: y0 }, Point { x: x1, y: y1 }, 1.0);
  }
  if (y0 > y1) {
    return edge(edges, w, h, Point { x: x1, y: y1 }, Point { x: x0, y: y0 }, -1.0);
  }
  return edges;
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

// Where the box of some points is: `OUTSIDE` when it is above the pixels,
// below them or to their right, `LEFT` when it is to their left, and
// `NEAR` when it can touch them.
function place(w: i32, h: i32, left: f64, top: f64, right: f64, bottom: f64): i32 {
  if (bottom <= 0.0 || top >= h as f64 || left >= w as f64) {
    return OUTSIDE;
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

function quad_steps(own edges: f64[], w: i32, h: i32, a: Point, c: Point, b: Point, n: i32): f64[] {
  let (px, py) = (a.x, a.y);
  for i in 1..n {
    let t = i as f64 / (n as f64);
    let u = 1.0 - t;
    let x = u * u * a.x + 2.0 * u * t * c.x + t * t * b.x;
    let y = u * u * a.y + 2.0 * u * t * c.y + t * t * b.y;
    edges = line(edges, w, h, px, py, x, y);
    px = x;
    py = y;
  }
  return line(edges, w, h, px, py, b.x, b.y);
}

// Adds the quadratic curve from `a` to `b` with the control point `c`.
function quad(own edges: f64[], w: i32, h: i32, a: Point, c: Point, b: Point): f64[] {
  let where = place(w, h, lesser(lesser(a.x, c.x), b.x), lesser(lesser(a.y, c.y), b.y), greater(greater(a.x, c.x), b.x), greater(greater(a.y, c.y), b.y));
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
  return quad_steps(edges, w, h, a, c, b, greater(n, 1.0) as i32);
}

// The control points of a cubic curve: it goes from `a` to `b`.
struct Cubic { a: Point, c: Point, d: Point, b: Point }

function cubic_steps(own edges: f64[], w: i32, h: i32, k: Cubic, n: i32): f64[] {
  let (px, py) = (k.a.x, k.a.y);
  for i in 1..n {
    let t = i as f64 / (n as f64);
    let u = 1.0 - t;
    let (p, q, r, s) = (u * u * u, 3.0 * u * u * t, 3.0 * u * t * t, t * t * t);
    let x = p * k.a.x + q * k.c.x + r * k.d.x + s * k.b.x;
    let y = p * k.a.y + q * k.c.y + r * k.d.y + s * k.b.y;
    edges = line(edges, w, h, px, py, x, y);
    px = x;
    py = y;
  }
  return line(edges, w, h, px, py, k.b.x, k.b.y);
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
  return cubic_steps(edges, w, h, k, greater(n, 1.0) as i32);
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

### The rows of a mask

`by_row` puts the edges in the order of the rows where they start, with a counting sort. `covered` then goes down the rows with the list of the edges that cross the row.

In a row, each edge adds its signed area to the cells that it crosses, and the height that remains to the cell after them. The cells are one array with one more cell than the pixels of a row, and each row uses it again. The sum of the cells from the left is the mean winding number of each pixel. The cell after the pixels takes what an edge adds at the right edge, and the sum does not read it.

`span` has the part of an edge in one row. The part to the left of the pixels counts as a line down the left edge. The part to the right of the pixels changes no pixel. `span` also adds the first cell and the last cell that it changed to `hits`.

Between two cells that the edges changed, the pixels have one coverage, and `run` writes them together. Thus a row costs its changed cells and not its pixels. `arranged` puts the ranges of the changed cells in order. When a row has many ranges that are near, it gives one range for them all. The sort then costs more than the cells between the ranges.

```fern
<<the rows of a mask>>=
// The index of each edge, in the order of the rows where the edges start.
// The second array has the place of the first edge of each row in the
// first array, and one more place for the end.
function by_row(edges: f64[], h: i32): (i32[], i32[]) {
  let n = edges.len() / EDGE;
  let starts = __alloc_i32(h + 2);
  for e in 0..n {
    let row = edges[e * EDGE + 1] as i32 + 2;
    starts = starts.with(row, starts[row] + 1);
  }
  for y in 2..h + 2 {
    starts = starts.with(y, starts[y] + starts[y - 1]);
  }
  let order = __alloc_i32(n);
  for e in 0..n {
    let row = edges[e * EDGE + 1] as i32 + 1;
    let at = starts[row];
    order = order.with(at, e);
    starts = starts.with(row, at + 1);
  }
  return (order, starts);
}

@inline
function add(own acc: f64[], i: i32, v: f64): f64[] {
  let old = acc[i];
  return acc.with(i, old + v);
}

// Adds a part of an edge in one row to the cells. The part goes from the x
// `lo` to the x `hi`, in the pixels of the row, and `d` is its height with
// the sign of its direction.
function cells(own acc: f64[], lo: f64, hi: f64, d: f64): f64[] {
  let first = lo.floor();
  let i = first as i32;
  let j = hi.ceil() as i32;
  if (j <= i + 1) {
    let part = 0.5 * (lo + hi) - first;
    return add(add(acc, i, d - d * part), i + 1, d * part);
  }
  let s = 1.0 / (hi - lo);
  let before = 1.0 - (lo - first);
  let a0 = 0.5 * s * before * before;
  let after = hi - hi.ceil() + 1.0;
  let am = 0.5 * s * after * after;
  acc = add(acc, i, d * a0);
  if (j == i + 2) {
    return add(add(acc, i + 1, d * (1.0 - a0 - am)), j, d * am);
  }
  let a1 = s * (0.5 + before);
  acc = add(acc, i + 1, d * (a1 - a0));
  for k in i + 2..j - 1 {
    acc = add(acc, k, d * s);
  }
  let a2 = a1 + (j - i - 3) as f64 * s;
  return add(add(acc, j - 1, d * (1.0 - a2 - am)), j, d * am);
}

// `hits` with the range of the cells that `cells` changes for a part from
// `lo` to `hi`.
@inline
function hit(own hits: i32[], lo: f64, hi: f64): i32[] {
  let i = lo.floor() as i32;
  return hits.append(i).append((hi.ceil() as i32).max(i + 1));
}

// Adds a part of an edge in one row, from the x `lo` to the x `hi` with
// `lo` not above `hi`. The row has `w` pixels.
function span(own acc: f64[], own hits: i32[], w: f64, lo: f64, hi: f64, d: f64): (f64[], i32[]) {
  if (lo >= w) {
    return (acc, hits);
  }
  if (hi <= 0.0) {
    return (add(acc, 0, d), hits.append(0).append(0));
  }
  if (lo >= 0.0 && hi <= w) {
    return (cells(acc, lo, hi, d), hit(hits, lo, hi));
  }
  let each = d / (hi - lo);
  let from = greater(lo, 0.0);
  let to = lesser(hi, w);
  if (lo < 0.0) {
    acc = add(acc, 0, 0.0 - each * lo);
  }
  return (cells(acc, from, to, each * (to - from)), hit(hits, from, to));
}

// Adds the part of each edge of `active` in the row `y`.
function spans(own acc: f64[], own hits: i32[], edges: f64[], active: i32[], y: i32, w: i32): (f64[], i32[]) {
  let top = y as f64;
  let bottom = top + 1.0;
  for e in active {
    let k = e * EDGE;
    let (ay, by) = (edges[k + 1], edges[k + 3]);
    let x0 = if (ay >= top) { edges[k] } else { edges[k] + (top - ay) * edges[k + 2] };
    let x1 = if (by <= bottom) { edges[k + 4] } else { edges[k] + (bottom - ay) * edges[k + 2] };
    let (a, h) = span(acc, hits, w as f64, lesser(x0, x1), greater(x0, x1), (lesser(by, bottom) - greater(ay, top)) * edges[k + 5]);
    acc = a;
    hits = h;
  }
  return (acc, hits);
}

// `active` without the edges that end in the row `y`.
function remaining(own active: i32[], edges: f64[], y: i32): i32[] {
  let bottom = (y + 1) as f64;
  let kept = 0;
  for i in 0..active.len() {
    let e = active[i];
    if (edges[e * EDGE + 3] > bottom) {
      active = active.with(kept, e);
      kept += 1;
    }
  }
  return active.truncate(kept);
}

// The ranges of `hits` in the order of their first cells.
function sorted(own hits: i32[]): i32[] {
  let i = 2;
  while (i < hits.len()) {
    let (first, last) = (hits[i], hits[i + 1]);
    let j = i;
    while (j > 0 && hits[j - 2] > first) {
      hits = hits.with(j, hits[j - 2]).with(j + 1, hits[j - 1]);
      j -= 2;
    }
    hits = hits.with(j, first).with(j + 1, last);
    i += 2;
  }
  return hits;
}

// The ranges of a row for `swept`: the ranges of `hits` in order, or one
// range that has them all.
function arranged(own hits: i32[]): i32[] {
  let k = hits.len() / 2;
  if (k < 2) {
    return hits;
  }
  let (first, last) = (hits[0], hits[1]);
  for i in 1..k {
    first = first.min(hits[2 * i]);
    last = last.max(hits[2 * i + 1]);
  }
  if (last - first > k * k) {
    return sorted(hits);
  }
  return hits.truncate(2).with(0, first).with(1, last);
}

// The coverage that a mean winding number gives, from 0 to 255.
@inline
function level(sum: f64, even_odd: boolean): u8 {
  let a = sum.abs();
  if (even_odd) {
    a -= 2.0 * (0.5 * a).floor();
    if (a > 1.0) {
      a = 2.0 - a;
    }
  }
  return (lesser(a, 1.0) * 255.0 + 0.5) as u8;
}

// `out` with the coverage `v` from `from` to before `to`. A new mask has 0
// in each pixel.
@inline
function run(own out: u8[], from: i32, to: i32, v: u8): u8[] {
  if (v == 0u8) {
    return out;
  }
  for i in from..to {
    out = out.with(i, v);
  }
  return out;
}

// What `swept` knows in a row: the sum of the cells before the pixel `at`.
struct Sweep { at: i32, sum: f64, even_odd: boolean }

// Writes the pixels from `s.at` to `to` of the row that starts at `row` in
// `out`, and makes their cells 0. The result has the sum after them.
function pixels(own out: u8[], own acc: f64[], row: i32, to: i32, s: Sweep): (u8[], f64[], f64) {
  let sum = s.sum;
  for c in s.at..to + 1 {
    sum += acc[c];
    acc = acc.with(c, 0.0);
    out = out.with(row + c, level(sum, s.even_odd));
  }
  return (out, acc, sum);
}

// Writes the row of `w` pixels that starts at `row` in `out`, from the
// cells and the ranges of their changed cells. Each cell is 0 after it.
function swept(own out: u8[], own acc: f64[], hits: i32[], row: i32, w: i32, even_odd: boolean): (u8[], f64[]) {
  let s = Sweep { at: 0, sum: 0.0, even_odd: even_odd };
  for r in 0..hits.len() / 2 {
    let (i, j) = (hits[2 * r], hits[2 * r + 1]);
    if (i > s.at) {
      out = run(out, row + s.at, row + i, level(s.sum, even_odd));
      s = Sweep { ...s, at: i };
    }
    let (o, a, sum) = pixels(out, acc, row, j.min(w - 1), s);
    out = o;
    acc = a.with(w, 0.0);
    s = Sweep { ...s, at: s.at.max(j + 1), sum: sum };
  }
  return (run(out, row + s.at, row + w, level(s.sum, even_odd)), acc);
}

// The coverage of the pixels of a mask of `w` by `h` pixels, from its
// edges.
function covered(edges: f64[], w: i32, h: i32, even_odd: boolean): u8[] {
  let (order, starts) = by_row(edges, h);
  let out = __alloc_u8(w * h);
  let acc = __alloc_f64(w + 1);
  let active: i32[] = [];
  let hits: i32[] = [];
  for y in 0..h {
    for k in starts[y]..starts[y + 1] {
      active = active.append(order[k]);
    }
    let (a, found) = spans(acc, hits.truncate(0), edges, active, y, w);
    active = remaining(active, edges, y);
    hits = arranged(found);
    let (o, cleared) = swept(out, a, hits, y * w, w, even_odd);
    out = o;
    acc = cleared;
  }
  return out;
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
  let none = Mask { left: within.left, top: within.top, width: 0, height: 0, coverage: [] };
  if (!readable(p) || within.width <= 0 || within.height <= 0) {
    return none;
  }
  let Some(b) = p.bounds() else {
    return none;
  };
  let r = touched(b, within);
  if (r.width <= 0 || r.height <= 0 || r.width as i64 * (r.height as i64) > MAX_PIXELS) {
    return none;
  }
  let o = Point { x: 0.0 - r.left as f64, y: 0.0 - r.top as f64 };
  let edges = traced([], r.width, r.height, p, o);
  let even_odd = match (rule) {
    NonZero => false,
    EvenOdd => true,
  };
  return Mask { left: r.left, top: r.top, width: r.width, height: r.height, coverage: covered(edges, r.width, r.height, even_odd) };
}
```
