# SVG drawings

This module paints SVG drawings into pixels. It is for the covers and the figures of books, for icons and for charts.

## Model

`parse(text)` reads an SVG file and gives a `Drawing`. The drawing has a size in CSS pixels. `render(width, height, images)` paints it into a picture of `width` by `height` pixels, with a new scale and no loss. Thus a caller selects the pixels for its screen.

A document in another language can have drawings in it, for example an XHTML page. `source(document, sheets)` reads the identifiers and the `style` elements of the document one time. `drawing(node)` then gives the drawing of one `svg` element. `sheets` has the style sheets of the document that are not in its text.

The module does not read files. `sources()` gives the reference of each `image` element, and the caller decodes the images that it permits. `render` paints the images that the caller gives, and it paints nothing for a reference with no image.

The module has no fonts. `with_writer(write)` gives a drawing the program that writes its text. `write` gets `Words`: a text with its family, its weight and its slope. It gives `Written`: the outline of the text as a path, and its width.

With no such program, a drawing has no text. `Fonts.outline` of `std/epub/page` gives an outline from a table of fonts.

A `Picture` has four bytes for each pixel, as `std/raster` has them. `straight()` gives the levels that a PNG file has.

`path(data)` gives the path of the data of a `d` attribute.

## Contents of a drawing

- The elements `svg`, `g`, `a`, `use`, `symbol`, `switch`, `defs`, `style` and `image`.
- The shapes `path`, `rect`, `circle`, `ellipse`, `line`, `polyline` and `polygon`.
- The attributes `transform`, `viewBox` and `preserveAspectRatio`, and the units of CSS.
- The properties from attributes, from the `style` attribute and from the rules of a style sheet, in the order of the CSS cascade.
- A fill and a stroke with a colour, an alpha, dashes, caps and joins.
- `linearGradient` and `radialGradient`, with a reference to a second gradient.
- `pattern`, with a reference to a second pattern, a transform and a `viewBox`.
- `marker` at the points of a `path`, a `line`, a `polyline` and a `polygon`. The paints `context-fill` and `context-stroke` give the paint of the shape in a marker, and the paint of the `use` element in its content.
- `opacity`, `clipPath` and `mask`.
- The text of the elements `text` and `tspan`, with the attributes `x`, `y`, `dx` and `dy`, and the properties `text-anchor`, `dominant-baseline`, `baseline-shift`, `direction` and `letter-spacing`.

The module does not paint `textPath`, the attributes `rotate` and `textLength`, a line under a text and vertical text. The module does not paint filters and `foreignObject`. A shape with a pattern that has no size or no content gets the second colour of its `fill` property, or no paint. A `clip-path` property with a CSS shape has no effect. A `clip-path` property on an element in a `clipPath` element also has no effect. The module does no animation and no script.

## Contracts

- A drawing with no `width` and no `height` has the size of its `viewBox`, and `stretches` is true. A browser gives such a drawing the full width of its column. With no `viewBox` also, its size is 300 by 150.
- A picture has `MAX_PIXELS` pixels at most. `render` gives a picture of 0 by 0 pixels for a larger one, and for a side less than 1.
- The paint has a limit of work, and it stops at the limit. The picture then has the elements before that point. A small file that repeats an element very many times thus comes to an end.
- A `use` element or a mask in the content that it refers to gives no paint.
- The paint does not go into more than 64 elements, each in the one before it.
- The content of a pattern has one paint, in a picture with about the pixels of one tile. A side of that picture has 4,096 pixels at most, thus a larger tile is not sharp. A tile that does not agree with the pixels of the drawing gets a mean of the 4 pixels around each point.
- Patterns and markers are 8 deep at most together. A pattern in its own tile gives the second colour, and a marker in its own content gives no paint.
- The clip of a marker has hard sides. A line of no length has the direction of the line before it.
- A text with two styles is two calls of `write`. Thus letters with different styles do not join. The parts go from left to right, or from right to left when `direction` is `rtl`.
- `baseline-shift` with the value `super` or `sub` moves the text by 0.58 of its font size, which is near the distance of a browser. `hanging` is 0.8 of the ascent.
- Path data with an error gives the path before the error, as the SVG standard tells.

## Executable example

```fern test name=std-svg-example
import "std/array";
import "std/svg";

function main(): i32 {
  let text = "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 2 1'><rect width='1' height='1' fill='#0a0'/></svg>";
  let Ok(drawing) = svg.parse(text) else {
    return 1;
  };
  // The drawing is 2 by 1. The picture has two pixels for each unit.
  let picture = drawing.render(4, 2, []);
  if picture.rgba.take(4) != [0u8, 170u8, 0u8, 255u8] {
    return 2;
  }
  return if picture.rgba[12] == 0u8 && picture.rgba[15] == 0u8 { 0 } else { 3 };
}
```

## Module assembly

```fern
<<*>>=
// This module paints SVG drawings into pixels.

import "core/map";
import "std/array";
import "std/css";
import "std/f64";
import "std/i32";
import "std/math";
import "std/option";
import "std/raster";
import "std/result";
import "std/string";
import "std/utf8";
import "std/vector";
import "std/xml";

<<numbers>>

<<the data of a path>>

<<transforms>>

<<the properties of an element>>

<<drawings>>

<<shapes>>

<<gradients>>

<<patterns>>

<<markers>>

<<the text of a drawing>>

<<the paint of a drawing>>
```

### Numbers

```fern
<<numbers>>=
// A number of a text: its value, and the index after it. `end` is -1 when
// the text has no number at the index.
struct Found { v: f64, end: i32 }

@inline
function byte(b: [u8], i: i32): i32 {
  if i < b.len() { b[i] as i32 } else { -1 }
}

// The first index from `at` that has no white space and no comma.
function gap(b: [u8], at: i32): i32 {
  let i = at;
  while i < b.len() && (b[i] == 32u8 || b[i] == 44u8 || b[i] >= 9u8 && b[i] <= 13u8) {
    i += 1;
  }
  i
}

// The digits from `at`, after the digits of `m`. `count` is the count of
// the digits. A number with more than 15 digits has no exact `m`.
struct Digits { m: i64, count: i32, end: i32 }

function digits(b: [u8], at: i32, m: i64, before: i32): Digits {
  let i = at;
  while i < b.len() && b[i] >= 48u8 && b[i] <= 57u8 {
    if before + i - at < 15 {
      m = m * 10i64 + (b[i] - 48u8) as i64;
    }
    i += 1;
  }
  Digits { m: m, count: i - at, end: i }
}

// The index after the exponent at `at`, or `at` for no exponent. The `e`
// of a unit such as `em` is not an exponent.
function exponent_end(b: [u8], at: i32): i32 {
  if byte(b, at) != 69 && byte(b, at) != 101 {
    return at;
  }
  let sign = byte(b, at + 1) == 43 || byte(b, at + 1) == 45;
  let d = digits(b, if sign { at + 2 } else { at + 1 }, 0i64, 0);
  if d.count == 0 { at } else { d.end }
}

const POWERS: f64[] = [1.0, 10.0, 100.0, 1000.0, 10000.0, 100000.0, 1000000.0, 10000000.0, 100000000.0, 1000000000.0, 10000000000.0, 100000000000.0, 1000000000000.0, 10000000000000.0, 100000000000000.0, 1000000000000000.0];

// The number of `text` at `at`. `b` has the bytes of `text`.
function number(text: string, b: [u8], at: i32): Found {
  let minus = byte(b, at) == 45;
  let from = if minus || byte(b, at) == 43 { at + 1 } else { at };
  let whole = digits(b, from, 0i64, 0);
  let point = byte(b, whole.end) == 46;
  let part = if point { digits(b, whole.end + 1, whole.m, whole.count) } else { Digits { m: whole.m, count: 0, end: whole.end } };
  let count = whole.count + part.count;
  if count == 0 {
    return Found { v: 0.0, end: -1 };
  }
  let end = exponent_end(b, part.end);
  if end > part.end || count > 15 {
    return Found { v: slice_unchecked(text, at, end).parse[f64]().unwrap_or(0.0), end: end };
  }
  let v = part.m as f64 / POWERS[part.count];
  Found { v: if minus { 0.0 - v } else { v }, end: end }
}

// The numbers of a list with white space or commas between them. The list
// ends before the first text that is not a number.
function numbers(text: string): f64[] {
  let b = text.as_bytes();
  let out: f64[] = [];
  let at = gap(b, 0);
  while at < b.len() {
    let n = number(text, b, at);
    if n.end < 0 {
      return out;
    }
    out = out.append(n.v);
    at = gap(b, n.end);
  }
  out
}
```

### The data of a path

```fern
<<the data of a path>>=
// Where the pen is in the data of a path. (sx, sy) is the start of the
// subpath, and (cx, cy) is the last control point. `last` is the letter
// of the last command.
struct Place { x: f64, y: f64, sx: f64, sy: f64, cx: f64, cy: f64, last: i32 }

// The count of the numbers of the command `kind`, a small letter, or -1
// for a letter that is not a command.
function count_of(kind: i32): i32 {
  match kind {
    122 => 0,
    104 | 118 => 1,
    109 | 108 | 116 => 2,
    115 | 113 => 4,
    99 => 6,
    97 => 7,
    _ => -1,
  }
}

// `v` with the `n` numbers of the command `kind` from `at`, and the index
// after them, or -1. The two flags of an arc are one digit each, and a
// flag can have no space after it.
function arguments(text: string, b: [u8], at: i32, kind: i32, n: i32, own v: f64[]): (f64[], i32) {
  for k in 0..n {
    at = gap(b, at);
    if kind == 97 && (k == 3 || k == 4) {
      let flag = byte(b, at) - 48;
      if flag != 0 && flag != 1 {
        return (v, -1);
      }
      v = v.with(k, flag as f64);
      at += 1;
      continue;
    }
    let f = number(text, b, at);
    if f.end < 0 {
      return (v, -1);
    }
    v = v.with(k, f.v);
    at = f.end;
  }
  (v, at)
}

// The control point of a smooth curve: the last control point on the
// other side of the pen. After a command of a different kind, it is the
// place of the pen.
function smooth(o: Place, a: i32, b: i32): (f64, f64) {
  if o.last != a && o.last != b {
    return (o.x, o.y);
  }
  (2.0 * o.x - o.cx, 2.0 * o.y - o.cy)
}

// The place `o` after a curve to (x, y) with the last control point
// (cx, cy).
function curved(o: Place, cx: f64, cy: f64, x: f64, y: f64, kind: i32): Place {
  Place { x: x, y: y, sx: o.sx, sy: o.sy, cx: cx, cy: cy, last: kind }
}

// `p` after the curve `kind` from `o`. (bx, by) is the point that the
// numbers `v` start from.
function bent(own p: vector.Path, o: Place, kind: i32, bx: f64, by: f64, v: [f64]): (vector.Path, Place) {
  if kind == 99 {
    return (p.cubic_to(bx + v[0], by + v[1], bx + v[2], by + v[3], bx + v[4], by + v[5]), curved(o, bx + v[2], by + v[3], bx + v[4], by + v[5], kind));
  }
  if kind == 115 {
    let (cx, cy) = smooth(o, 99, 115);
    return (p.cubic_to(cx, cy, bx + v[0], by + v[1], bx + v[2], by + v[3]), curved(o, bx + v[0], by + v[1], bx + v[2], by + v[3], kind));
  }
  if kind == 113 {
    return (p.quad_to(bx + v[0], by + v[1], bx + v[2], by + v[3]), curved(o, bx + v[0], by + v[1], bx + v[2], by + v[3], kind));
  }
  let (cx, cy) = smooth(o, 113, 116);
  (p.quad_to(cx, cy, bx + v[0], by + v[1]), curved(o, cx, cy, bx + v[0], by + v[1], kind))
}

// `p` after the command `kind`, a small letter, with the numbers `v`.
function stepped(own p: vector.Path, o: Place, kind: i32, relative: bool, v: [f64]): (vector.Path, Place) {
  let (bx, by) = if relative { (o.x, o.y) } else { (0.0, 0.0) };
  if kind == 97 {
    let (x, y) = (bx + v[5], by + v[6]);
    return (arc(p, o.x, o.y, v, x, y), curved(o, x, y, x, y, kind));
  }
  if kind == 122 {
    return (p.close(), Place { x: o.sx, y: o.sy, sx: o.sx, sy: o.sy, cx: o.sx, cy: o.sy, last: kind });
  }
  if kind == 109 {
    let (x, y) = (bx + v[0], by + v[1]);
    return (p.move_to(x, y), Place { x: x, y: y, sx: x, sy: y, cx: x, cy: y, last: kind });
  }
  if kind == 108 || kind == 104 || kind == 118 {
    let x = if kind == 118 { o.x } else { bx + v[0] };
    let y = if kind == 104 { o.y } else if kind == 118 { by + v[0] } else { by + v[1] };
    return (p.line_to(x, y), curved(o, x, y, x, y, kind));
  }
  bent(p, o, kind, bx, by, v)
}

// The angle from the vector (ux, uy) to the vector (vx, vy).
function angle_between(ux: f64, uy: f64, vx: f64, vy: f64): f64 {
  (ux * vy - uy * vx).atan2(ux * vx + uy * vy)
}

// `p` with an arc of an ellipse from (x0, y0) to (x, y). `v` has the two
// radii, the turn of the ellipse in degrees, the flag of the large arc and
// the flag of the sweep. Appendix B.2 of SVG 2 gives the center of the
// ellipse from the two points.
function arc(own p: vector.Path, x0: f64, y0: f64, v: [f64], x: f64, y: f64): vector.Path {
  let (rx, ry) = (v[0].abs(), v[1].abs());
  if x0 == x && y0 == y {
    return p;
  }
  if !(rx > 0.0 && ry > 0.0) {
    return p.line_to(x, y);
  }
  let turn = v[2] * math.PI / 180.0;
  let (cos, sin) = (turn.cos(), turn.sin());
  let (hx, hy) = ((x0 - x) / 2.0, (y0 - y) / 2.0);
  let (px, py) = (cos * hx + sin * hy, cos * hy - sin * hx);
  let excess = px / rx * (px / rx) + py / ry * (py / ry);
  if excess > 1.0 {
    rx *= excess.sqrt();
    ry *= excess.sqrt();
  }
  let far = px / rx * (px / rx) + py / ry * (py / ry);
  let size = (1.0 / far - 1.0).max(0.0).sqrt() * (if v[3] == v[4] { -1.0 } else { 1.0 });
  let (qx, qy) = (size * rx * py / ry, 0.0 - size * ry * px / rx);
  let (cx, cy) = (cos * qx - sin * qy + (x0 + x) / 2.0, sin * qx + cos * qy + (y0 + y) / 2.0);
  let first = angle_between(1.0, 0.0, (px - qx) / rx, (py - qy) / ry);
  let sweep = angle_between((px - qx) / rx, (py - qy) / ry, (0.0 - px - qx) / rx, (0.0 - py - qy) / ry);
  if v[4] == 0.0 && sweep > 0.0 {
    sweep -= 2.0 * math.PI;
  } else if v[4] != 0.0 && sweep < 0.0 {
    sweep += 2.0 * math.PI;
  }
  let to = vector.Matrix { a: rx * cos, b: rx * sin, c: 0.0 - ry * sin, d: ry * cos, e: cx, f: cy };
  turned(p, to, first, sweep, x, y)
}

// `p` with the arc of the unit circle from the angle `first` for the
// angle `sweep`, moved by `to`. The arc ends at (x, y). Each curve is one
// quarter of the circle at most.
function turned(own p: vector.Path, to: vector.Matrix, first: f64, sweep: f64, x: f64, y: f64): vector.Path {
  let count = ((sweep.abs() / (math.PI / 2.0) - 0.000001).ceil() as i32).max(1).min(4);
  let step = sweep / (count as f64);
  let k = 4.0 / 3.0 * (step / 4.0).tan();
  for i in 0..count {
    let (a, b) = (first + step * (i as f64), first + step * ((i + 1) as f64));
    let (ax, ay) = to.apply(a.cos() - k * a.sin(), a.sin() + k * a.cos());
    let (bx, by) = to.apply(b.cos() + k * b.sin(), b.sin() - k * b.cos());
    let (ex, ey) = if i + 1 == count { (x, y) } else { to.apply(b.cos(), b.sin()) };
    p = p.cubic_to(ax, ay, bx, by, ex, ey);
  }
  p
}

// The letter of the command that numbers after the command `letter` have
// with no letter of their own. A move has lines after its first point.
function repeated(letter: i32): i32 {
  if letter == 109 || letter == 77 { letter - 1 } else if letter == 122 || letter == 90 { 0 } else { letter }
}

// The path of the text `data`, which is the `d` attribute of a `path`
// element. When the text has an error, the path has the commands before
// the error.
pub function path(data: string): vector.Path {
  let (p, _) = commands(data, false);
  p
}

// The path of `data`. When `keeps` is true, the second result has the
// count of the verbs after each command: an arc has some verbs.
function commands(data: string, keeps: bool): (vector.Path, i32[]) {
  let b = data.as_bytes();
  let p = vector.path();
  let ends: i32[] = [];
  let o = Place { x: 0.0, y: 0.0, sx: 0.0, sy: 0.0, cx: 0.0, cy: 0.0, last: 0 };
  let v = __alloc_f64(7);
  let at = gap(b, 0);
  let letter = 0;
  while at < b.len() {
    let c = b[at] as i32;
    if c >= 65 {
      letter = c;
      at += 1;
    }
    let kind = letter | 32;
    let n = count_of(kind);
    if n < 0 || letter == 0 || o.last == 0 && kind != 109 {
      return (p, ends);
    }
    let (read, end) = arguments(data, b, at, kind, n, v);
    v = read;
    if end < 0 {
      return (p, ends);
    }
    let (next, place) = stepped(p, o, kind, letter >= 97, v);
    p = next;
    o = place;
    if keeps {
      ends = ends.append(p.verbs.len());
    }
    letter = repeated(letter);
    at = gap(b, end);
  }
  (p, ends)
}
```

### Transforms

```fern
<<transforms>>=
// The factor that gives degrees from an angle with the unit at `at`.
function degrees(text: string, at: i32): f64 {
  let rest = text.drop(at);
  if rest.starts_with("rad") {
    return 180.0 / math.PI;
  }
  if rest.starts_with("turn") { 360.0 } else if rest.starts_with("grad") { 0.9 } else { 1.0 }
}

// The numbers of the arguments of a transform. An angle is in degrees,
// and a length is in pixels.
function transform_numbers(text: string): f64[] {
  let b = text.as_bytes();
  let out: f64[] = [];
  let at = gap(b, 0);
  while at < b.len() {
    let n = number(text, b, at);
    if n.end < 0 {
      return out;
    }
    out = out.append(n.v * degrees(text, n.end));
    at = n.end;
    while byte(b, at) >= 65 {
      at += 1;
    }
    at = gap(b, at);
  }
  out
}

// The rotation of the numbers `v`: an angle in degrees, and the point
// that does not move.
function rotation_of(v: [f64]): Option[vector.Matrix] {
  let turn = vector.rotation(v[0] * math.PI / 180.0);
  match v.len() {
    1 => Some(turn),
    3 => Some(vector.translation(0.0 - v[1], 0.0 - v[2]).then(turn).then(vector.translation(v[1], v[2]))),
    _ => None,
  }
}

// The transform `name` with one number, or `None` for a different name.
function transform_of_one(name: string, v: f64): Option[vector.Matrix] {
  match name {
    "translate" | "translateX" => Some(vector.translation(v, 0.0)),
    "translateY" => Some(vector.translation(0.0, v)),
    "scale" => Some(vector.scaling(v, v)),
    "scaleX" => Some(vector.scaling(v, 1.0)),
    "scaleY" => Some(vector.scaling(1.0, v)),
    "skewX" => Some(vector.Matrix { ...vector.identity(), c: (v * math.PI / 180.0).tan() }),
    "skewY" => Some(vector.Matrix { ...vector.identity(), b: (v * math.PI / 180.0).tan() }),
    _ => None,
  }
}

// The transform `name` with the numbers `v`, or `None` for a transform
// that is not correct.
function transform_of(name: string, v: f64[]): Option[vector.Matrix] {
  if name == "rotate" && v.len() > 0 {
    return rotation_of(v[:]);
  }
  match (name, v.len()) {
    (_, 1) => transform_of_one(name, v[0]),
    ("translate", 2) => Some(vector.translation(v[0], v[1])),
    ("scale", 2) => Some(vector.scaling(v[0], v[1])),
    ("matrix", 6) => Some(vector.Matrix { a: v[0], b: v[1], c: v[2], d: v[3], e: v[4], f: v[5] }),
    _ => None,
  }
}

// The transform of a `transform` attribute or property. A list with an
// error gives no transform.
function transform(text: string): vector.Matrix {
  let out = vector.identity();
  let rest = text.trim();
  while rest.len() > 0 {
    let Some((name, inside)) = rest.split_once("(") else {
      return vector.identity();
    };
    let Some((v, after)) = inside.split_once(")") else {
      return vector.identity();
    };
    let Some(m) = transform_of(name.trim(), transform_numbers(v)) else {
      return vector.identity();
    };
    out = m.then(out);
    rest = after.trim_start_chars(", \t\r\n");
  }
  out
}

// A rectangle in the coordinates of a user.
struct Box { x: f64, y: f64, width: f64, height: f64 }

const NO_BOX: Box = Box { x: 0.0, y: 0.0, width: 0.0, height: 0.0 };

// The rectangle of a `viewBox` attribute, or `None`.
function view_box(text: string): Option[Box] {
  let v = numbers(text);
  if v.len() != 4 || !(v[2] > 0.0 && v[3] > 0.0) {
    return None;
  }
  Some(Box { x: v[0], y: v[1], width: v[2], height: v[3] })
}

// The part of the free space that goes before the content: the text of
// `preserveAspectRatio` has `Min`, `Mid` or `Max` after the letter of the
// axis.
function share(text: string, axis: string): f64 {
  if text.contains(axis + "Min") { 0.0 } else if text.contains(axis + "Max") { 1.0 } else { 0.5 }
}

// The transform that puts the rectangle `from` into the rectangle `to`.
// `aspect` is the `preserveAspectRatio` attribute.
function fitted(from: Box, to: Box, aspect: string): vector.Matrix {
  let (x, y) = (to.width / from.width, to.height / from.height);
  if !aspect.contains("none") {
    let both = if aspect.contains("slice") { x.max(y) } else { x.min(y) };
    x = both;
    y = both;
  }
  let left = to.x + (to.width - from.width * x) * share(aspect, "x");
  let top = to.y + (to.height - from.height * y) * share(aspect, "Y");
  vector.Matrix { a: x, b: 0.0, c: 0.0, d: y, e: left - from.x * x, f: top - from.y * y }
}
```

### The properties of an element

```fern
<<the properties of an element>>=
// The paint of a fill or of a stroke. A `Server` has the identifier of a
// gradient or of a pattern, and the colour for one that is not there. An
// `Around` is the fill of the shape that has the marker around the element
// or of the `use` element around it, or the stroke for the value true.
enum Paint { Nothing, Plain(css.Color), Server(string, Option[css.Color]), Around(bool) }

// The identifiers of the markers at the first point of a shape, at its
// last point and at the points between them. An identifier can be "".
struct Marks { start: string, mid: string, end: string }

// The properties that an element takes from its parent. `even` and
// `clip_even` tell that the rule of the fill and of the clip is `evenodd`.
// `size` is the size of the font, for a length in `em`.
struct Look {
  fill: Paint,
  fill_alpha: f64,
  even: bool,
  clip_even: bool,
  stroke: Paint,
  stroke_alpha: f64,
  width: f64,
  cap: vector.Cap,
  join: vector.Join,
  miter: f64,
  dashes: f64[],
  phase: f64,
  color: css.Color,
  seen: bool,
  size: f64,
  letters: Lettering,
  marks: Marks,
}

// The properties of a text. `spacing` is the space after each character.
// `part` is the part of a text that is before its position: 0 for the
// value `start` of `text-anchor`, 0.5 for `middle` and 1 for `end`.
// `raise` is the distance above the baseline. `line` is the value of
// `dominant-baseline`. `kept` tells that each space of the document is in
// the text.
struct Lettering { family: string, weight: i32, italic: bool, spacing: f64, part: f64, rtl: bool, raise: f64, line: string, kept: bool }

const BLACK: css.Color = css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 };

// The look of an element with no properties.
function plain_look(): Look {
  Look {
    fill: Plain(BLACK),
    fill_alpha: 1.0,
    even: false,
    clip_even: false,
    stroke: Nothing,
    stroke_alpha: 1.0,
    width: 1.0,
    cap: vector.Butt,
    join: vector.Miter,
    miter: 4.0,
    dashes: [],
    phase: 0.0,
    color: BLACK,
    seen: true,
    size: 16.0,
    letters: Lettering { family: "", weight: 400, italic: false, spacing: 0.0, part: 0.0, rtl: false, raise: 0.0, line: "", kept: false },
    marks: Marks { start: "", mid: "", end: "" },
  }
}

// The value of the property `name` in `own`, where the last declaration
// wins. A value that takes the property of the parent is `None`.
function value(own_properties: [css.Declaration], name: string): Option[string] {
  let k = own_properties.len() - 1;
  while k >= 0 {
    if own_properties[k].name == name {
      let v = own_properties[k].value.trim();
      return if v == "inherit" { None } else { Some(v) };
    }
    k -= 1;
  }
  None
}

// The size of the viewport in the coordinates of the user.
struct Port { width: f64, height: f64 }

// The length that a percentage of a length with no direction is a part
// of.
function (p: Port) across(): f64 {
  ((p.width * p.width + p.height * p.height) / 2.0).sqrt()
}

// The length `text` in the coordinates of the user. `size` is the size of
// the font, and `whole` is the length for 100%.
function length(text: string, size: f64, whole: f64): Option[f64] {
  let Some(l) = css.length(text.trim()) else {
    return None;
  };
  Some(l.pixels(size, 16.0, whole, css.screen(whole, whole)))
}

// The number from 0 to 1 of an opacity, which can be a percentage.
function part(text: string, other: f64): f64 {
  length(text, 16.0, 1.0).unwrap_or(other).max(0.0).min(1.0)
}

// The identifier of a `url(#name)` value and the text after it, or
// `None`.
function reference(text: string): Option[(string, string)] {
  let (name, after, shut) = text.partition(")");
  if !name.starts_with("url(") || after == "" {
    return None;
  }
  let Some(id) = name.drop(4).trim_chars(" \"'").strip_prefix("#") else {
    return None;
  };
  Some((id, shut.trim()))
}

// The colour `text`. `color` is the `color` property of the element.
function color_of(text: string, color: css.Color): Option[css.Color] {
  if text.eq_ignore_ascii_case("currentcolor") { Some(color) } else { css.color(text) }
}

// The paint of the property `name`, or `other` when the element has no
// correct value for it.
function paint_of(own_properties: [css.Declaration], name: string, other: Paint, color: css.Color): Paint {
  let Some(text) = value(own_properties, name) else {
    return other;
  };
  if text == "none" {
    return Nothing;
  }
  if text == "context-fill" || text == "context-stroke" {
    return Around(text == "context-stroke");
  }
  if let Some((id, after)) = reference(text) {
    return Server(id, color_of(after, color));
  }
  let Some(c) = color_of(text, color) else {
    return other;
  };
  Plain(c)
}

// The opacity of the property `name`.
function opacity_of(own_properties: [css.Declaration], name: string, other: f64): f64 {
  let Some(text) = value(own_properties, name) else {
    return other;
  };
  part(text, other)
}

// The lengths of a list. A list with a length that is not correct is
// empty.
function lengths(text: string, size: f64, whole: f64): f64[] {
  let out: f64[] = [];
  for p in css.parts(text) {
    if p != "," {
      let Some(l) = length(p, size, whole) else {
        return [];
      };
      out = out.append(l);
    }
  }
  out
}

// The lengths of the dashes. A list with an odd count goes two times.
function dashes_of(text: string, size: f64, whole: f64): f64[] {
  let out = lengths(text, size, whole);
  if out.len() % 2 == 1 { out.concat(out) } else { out }
}

// Is the property `name` equal to `wanted`? `other` is the result when
// the element has no value for it.
function is_value(own_properties: [css.Declaration], name: string, wanted: string, other: bool): bool {
  let Some(text) = value(own_properties, name) else {
    return other;
  };
  text == wanted
}

// The identifier of the marker of the property `name`, or `other` when the
// element has no such property.
function mark_of(own_properties: [css.Declaration], name: string, other: string): string {
  let Some(text) = value(own_properties, name) else {
    return other;
  };
  let Some((id, _)) = reference(text) else {
    return "";
  };
  id
}

function (m: Marks) with(own_properties: [css.Declaration]): Marks {
  Marks { start: mark_of(own_properties, "marker-start", m.start), mid: mark_of(own_properties, "marker-mid", m.mid), end: mark_of(own_properties, "marker-end", m.end) }
}

function (m: Marks) is_empty(): bool {
  m.start == "" && m.mid == "" && m.end == ""
}

// The properties of the lines of `l` with those of an element.
function (l: Look) with_pen(own_properties: [css.Declaration], size: f64, port: Port): Look {
  let whole = port.across();
  let cap = match value(own_properties, "stroke-linecap").unwrap_or("") {
    "butt" => vector.Butt,
    "round" => vector.RoundCap,
    "square" => vector.SquareCap,
    _ => l.cap,
  };
  let join = match value(own_properties, "stroke-linejoin").unwrap_or("") {
    "miter" => vector.Miter,
    "round" => vector.RoundJoin,
    "bevel" => vector.Bevel,
    _ => l.join,
  };
  let dashes = if let Some(text) = value(own_properties, "stroke-dasharray") { dashes_of(text, size, whole) } else { l.dashes };
  Look {
    ...l,
    width: length(value(own_properties, "stroke-width").unwrap_or(""), size, whole).unwrap_or(l.width),
    cap: cap,
    join: join,
    miter: length(value(own_properties, "stroke-miterlimit").unwrap_or(""), size, whole).unwrap_or(l.miter),
    dashes: dashes,
    phase: length(value(own_properties, "stroke-dashoffset").unwrap_or(""), size, whole).unwrap_or(l.phase),
  }
}

// The weight of the value `text` of `font-weight` in a text of the weight
// `up`.
function weight_of(text: string, up: i32): i32 {
  match text {
    "normal" => 400,
    "bold" => 700,
    "bolder" => if up < 350 { 400 } else if up < 550 { 700 } else { 900 },
    "lighter" => if up < 550 { 100 } else if up < 750 { 400 } else { 700 },
    _ => text.parse[i32]().unwrap_or(up).max(1).min(1000),
  }
}

// The distance above the baseline of the value `text` of
// `baseline-shift` for a font of `size`. A browser moves the text by one
// half of the height of its font, which is about 1.16 ems.
function raise_of(text: string, size: f64): f64 {
  match text {
    "super" => size * 0.58,
    "sub" => 0.0 - size * 0.58,
    _ => length(text, size, size).unwrap_or(0.0),
  }
}

// `t` with the properties of an element whose font has the size `size`.
function (t: Lettering) with(own_properties: [css.Declaration], size: f64): Lettering {
  let spacing = value(own_properties, "letter-spacing").unwrap_or("");
  let slope = value(own_properties, "font-style").unwrap_or(if t.italic { "italic" } else { "" });
  let part = match value(own_properties, "text-anchor").unwrap_or("") {
    "start" => 0.0,
    "middle" => 0.5,
    "end" => 1.0,
    _ => t.part,
  };
  Lettering {
    family: value(own_properties, "font-family").unwrap_or(t.family),
    weight: weight_of(value(own_properties, "font-weight").unwrap_or(""), t.weight),
    italic: slope.starts_with("italic") || slope.starts_with("oblique"),
    spacing: if spacing == "normal" { 0.0 } else { length(spacing, size, size).unwrap_or(t.spacing) },
    part: part,
    rtl: is_value(own_properties, "direction", "rtl", t.rtl),
    raise: t.raise + raise_of(value(own_properties, "baseline-shift").unwrap_or(""), size),
    line: value(own_properties, "dominant-baseline").unwrap_or(t.line),
    kept: value(own_properties, "white-space").map((text: string) => text.starts_with("pre")).unwrap_or(t.kept),
  }
}

// `l` with the properties of an element.
function (l: Look) with(own_properties: [css.Declaration], port: Port): Look {
  if own_properties.len() == 0 {
    return l;
  }
  let color = color_of(value(own_properties, "color").unwrap_or(""), l.color).unwrap_or(l.color);
  let size = length(value(own_properties, "font-size").unwrap_or(""), l.size, l.size).unwrap_or(l.size);
  let next = l.with_pen(own_properties, size, port);
  Look {
    ...next,
    fill: paint_of(own_properties, "fill", l.fill, color),
    fill_alpha: opacity_of(own_properties, "fill-opacity", l.fill_alpha),
    even: is_value(own_properties, "fill-rule", "evenodd", l.even),
    clip_even: is_value(own_properties, "clip-rule", "evenodd", l.clip_even),
    stroke: paint_of(own_properties, "stroke", l.stroke, color),
    stroke_alpha: opacity_of(own_properties, "stroke-opacity", l.stroke_alpha),
    color: color,
    seen: is_value(own_properties, "visibility", "visible", l.seen),
    size: size,
    letters: l.letters.with(own_properties, size),
    marks: l.marks.with(own_properties),
  }
}
```

### Drawings

```fern
<<drawings>>=
const XLINK: string = "http://www.w3.org/1999/xlink";

// The deepest nest of the elements that the module paints. An element in
// a `use` element counts from the `use` element.
const DEPTH: i32 = 64;

// The work to read an element.
const ELEMENT: i64 = 2560i64;

// An XML document with drawings. `rules` is the count of the rules in its
// style sheets. `ids` has the element of each identifier. `above` has the
// parent of each element. `write` gives the outline of the text. `images`
// has the images of a paint, and `names` has the index of each reference.
pub struct Source {
  document: xml.Document,
  styler: css.Styler,
  rules: i64,
  ids: Map[string, i32],
  above: Map[i32, i32],
  write: (Words) => Written,
  images: Image[],
  names: Map[string, i32],
}

// Words of one style on one line. `family` is the value of the property
// `font-family`, or "" for a drawing with no such property. `weight` is
// from 1 to 1000. `spacing` is the space after each character in ems.
// `rtl` tells that the text goes from right to left.
pub struct Words { text: string, family: string, weight: i32, italic: bool, spacing: f64, rtl: bool }

// The outline of words. An em is 1, and y goes down. The words start at
// (0, 0), which is on their baseline, and `width` is the distance to their
// end. `ascent` is the height of the font above the baseline, and
// `descent` is its depth below it.
pub struct Written { path: vector.Path, width: f64, ascent: f64, descent: f64 }

function unwritten(_w: Words): Written {
  Written { path: vector.path(), width: 0.0, ascent: 0.0, descent: 0.0 }
}

// The drawing of the `svg` element `node` of `source`. `width` and
// `height` are its size in CSS pixels. `stretches` tells that the drawing
// gives only the ratio of its sides. A page then gives it the full width
// of its column.
pub struct Drawing { source: Source, node: i32, width: f64, height: f64, stretches: bool }

// The pixels of a drawing. Each pixel has its red, its green, its blue
// and its alpha, and the three levels are multiplied by the alpha.
pub struct Picture { width: i32, height: i32, rgba: u8[] }

// The pixels of the image that an `image` element names. `source` is the
// reference in the element. A pixel has its red, its green, its blue and
// its alpha, and the levels are not multiplied by the alpha.
pub struct Image { source: string, width: i32, height: i32, rgba: u8[] }

// The pixels of `p` with levels that are not multiplied by the alpha, as
// a PNG file has them.
pub function (p: Picture) straight(): u8[] {
  let out = p.rgba;
  for i in 0..out.len() / 4 {
    let a = out[4 * i + 3] as i32;
    if a != 0 && a != 255 {
      for k in 4 * i..4 * i + 3 {
        out = out.with(k, ((out[k] as i32 * 255 + a / 2) / a).min(255) as u8);
      }
    }
  }
  out
}

// The text of each `style` element of `d`, the identifiers and the
// parents of the elements.
struct Survey { styles: string[], ids: Map[string, i32], above: Map[i32, i32] }

function surveyed(d: xml.Document): Survey {
  let ids: Map[string, i32] = map_new(16);
  let above: Map[i32, i32] = map_new(16);
  let styles: string[] = [];
  let open = [d.root()];
  while open.len() > 0 {
    let n = open[open.len() - 1];
    open = open.drop_last(1);
    if let Some(id) = d.attribute(n, "id") {
      if !ids.contains(id) {
        ids = ids.insert(id, n);
      }
    }
    if d.has_local(n, "style") {
      styles = styles.append(d.text(n));
    }
    let inside = d.elements(n);
    for i in 0..inside.len() {
      let child = inside[inside.len() - 1 - i];
      above = above.insert(child, n);
      open = open.append(child);
    }
  }
  Survey { styles: styles, ids: ids, above: above }
}

// The drawings of the XML document `d`, for example an XHTML document
// with `svg` elements. `sheets` has the style sheets of the document that
// are not in it.
pub function source(d: xml.Document, sheets: css.Stylesheet[]): Source {
  let Survey { styles, ids, above } = surveyed(d);
  let styler = css.styler(css.screen(1024.0, 768.0));
  let rules = 0;
  for sheet in sheets.concat(styles.map((text: string) => css.parse(text))) {
    rules += sheet.rules.len();
    styler = styler.add(sheet, css.Author);
  }
  Source { document: d, styler: styler, rules: rules as i64, ids: ids, above: above, write: unwritten, images: [], names: map_new(1) }
}

// `s` with a program that writes its text. With no such program, a
// drawing has no text.
pub function (s: Source) with_writer(write: (Words) => Written): Source {
  Source { ...s, write: write }
}

// `g` with a program that writes its text.
pub function (g: Drawing) with_writer(write: (Words) => Written): Drawing {
  Drawing { ...g, source: g.source.with_writer(write) }
}

// The length `name` of the element `n` in CSS pixels, or 0 for no length
// and for a percentage.
function (s: Source) own_size(n: i32, name: string): f64 {
  let text = value(s.properties(n), name).unwrap_or("");
  if text.contains("%") { 0.0 } else { length(text, 16.0, 0.0).unwrap_or(0.0).max(0.0) }
}

// The drawing of the `svg` element `n` of `s`.
pub function (s: Source) drawing(n: i32): Drawing {
  let (width, height) = (s.own_size(n, "width"), s.own_size(n, "height"));
  let shape = view_box(s.document.attribute(n, "viewBox").unwrap_or(""));
  let (w, h) = if let Some(b) = shape { (b.width, b.height) } else { (300.0, 150.0) };
  if width > 0.0 && height > 0.0 {
    return Drawing { source: s, node: n, width: width, height: height, stretches: false };
  }
  if shape.is_none() {
    return Drawing { source: s, node: n, width: if width > 0.0 { width } else { w }, height: if height > 0.0 { height } else { h }, stretches: false };
  }
  let scale = if width > 0.0 { width / w } else if height > 0.0 { height / h } else { 1.0 };
  Drawing { source: s, node: n, width: w * scale, height: h * scale, stretches: width <= 0.0 && height <= 0.0 }
}

// The drawing of the text of an SVG file.
pub function parse(text: string): Result[Drawing, string] {
  let d = xml.parse(text).map_err((e: xml.XmlError): string => e.message())?;
  if !d.has_local(d.root(), "svg") {
    return Err("the document element is not svg");
  }
  Ok(source(d, []).drawing(d.root()))
}

// The reference of the `href` attribute of the element `n`, or "".
function href(d: xml.Document, n: i32): string {
  if let Some(text) = d.attribute(n, "href") {
    return text.trim();
  }
  d.attribute_in(n, XLINK, "href").unwrap_or(d.attribute(n, "xlink:href").unwrap_or("")).trim()
}

// The element that the element `n` refers to, or -1.
function (s: Source) used(n: i32): i32 {
  let Some(id) = href(s.document, n).strip_prefix("#") else {
    return -1;
  };
  s.ids.get(id).unwrap_or(-1)
}

// The references of the `image` elements of the drawing, in the order of
// the document. A caller reads the image of each one, and gives it to
// `render`.
pub function (g: Drawing) sources(): string[] {
  let d = g.source.document;
  let out: string[] = [];
  let open = [g.node];
  while open.len() > 0 {
    let n = open[open.len() - 1];
    open = open.drop_last(1);
    if d.has_local(n, "image") {
      let name = href(d, n);
      if name != "" && !out.contains(name) {
        out = out.append(name);
      }
    }
    let inside = d.elements(n);
    for i in 0..inside.len() {
      open = open.append(inside[inside.len() - 1 - i]);
    }
  }
  out
}

// The elements from the element of the document down to `n`.
function (s: Source) way_to(n: i32): i32[] {
  let up = [n];
  let at = n;
  while s.above.get(at).unwrap_or(-1) >= 0 {
    at = s.above.get(at).unwrap_or(-1);
    up = up.append(at);
  }
  up.reverse()
}

// The work to read the element `n` and to find its declarations.
function (s: Source) cost(n: i32): i64 {
  let out = ELEMENT + 16i64 * s.rules;
  for a in s.document.attributes(n) {
    out += 32i64 * (a.value.len() as i64);
  }
  out
}

// The declarations of the element `n` in the order of the cascade: its
// attributes, then the rules of the style sheets and its `style`
// attribute.
function (s: Source) properties(n: i32): css.Declaration[] {
  let out: css.Declaration[] = [];
  let style = "";
  for a in s.document.attributes(n) {
    if a.name == "style" {
      style = a.value;
    } else if a.namespace == "" {
      out = out.append(css.Declaration { name: a.name, value: a.value, important: false });
    } else if a.local == "space" {
      out = out.append(css.Declaration { name: "white-space", value: if a.value == "preserve" { "pre" } else { "normal" }, important: false });
    }
  }
  if s.rules > 0i64 {
    return out.concat(with_parts(s.styler.declarations(s.document, s.way_to(n), style)));
  }
  if style == "" { out } else { out.concat(with_parts(css.parse_declarations(style))) }
}

// `all` with the parts of each `font` and each `marker` property in the
// place of that property.
function with_parts(all: css.Declaration[]): css.Declaration[] {
  if !all.any((d: css.Declaration) => d.name == "font" || d.name == "marker") {
    return all;
  }
  let out: css.Declaration[] = [];
  for d in all {
    if d.name == "font" {
      out = out.concat(css.expand(d));
    } else if d.name == "marker" {
      out = out.concat(["marker-start", "marker-mid", "marker-end"].map((name: string) => css.Declaration { ...d, name: name }));
    } else {
      out = out.append(d);
    }
  }
  out
}
```

### Shapes

```fern
<<shapes>>=
// The length of the control line of a curve that is one quarter of a
// circle with the radius 1.
const QUARTER: f64 = 0.5522847498307936;

// An ellipse as four curves.
function ellipse(cx: f64, cy: f64, rx: f64, ry: f64): vector.Path {
  if !(rx > 0.0 && ry > 0.0) {
    return vector.path();
  }
  let (kx, ky) = (QUARTER * rx, QUARTER * ry);
  let p = vector.path().move_to(cx + rx, cy).cubic_to(cx + rx, cy + ky, cx + kx, cy + ry, cx, cy + ry);
  p = p.cubic_to(cx - kx, cy + ry, cx - rx, cy + ky, cx - rx, cy).cubic_to(cx - rx, cy - ky, cx - kx, cy - ry, cx, cy - ry);
  p.cubic_to(cx + kx, cy - ry, cx + rx, cy - ky, cx + rx, cy).close()
}

// A rectangle whose corners are quarters of an ellipse with the radii
// `rx` and `ry`.
function rounded(b: Box, rx: f64, ry: f64): vector.Path {
  if !(b.width > 0.0 && b.height > 0.0) {
    return vector.path();
  }
  if !(rx > 0.0 && ry > 0.0) {
    return vector.path().rect(b.x, b.y, b.width, b.height);
  }
  let (x, y, right, low) = (b.x, b.y, b.x + b.width, b.y + b.height);
  let (kx, ky) = ((1.0 - QUARTER) * rx, (1.0 - QUARTER) * ry);
  let p = vector.path().move_to(x + rx, y).line_to(right - rx, y).cubic_to(right - kx, y, right, y + ky, right, y + ry);
  p = p.line_to(right, low - ry).cubic_to(right, low - ky, right - kx, low, right - rx, low);
  p = p.line_to(x + rx, low).cubic_to(x + kx, low, x, low - ky, x, low - ry);
  p.line_to(x, y + ry).cubic_to(x, y + ky, x + kx, y, x + rx, y).close()
}

// The lengths of the attributes of one element. `size` is the size of the
// font.
struct Lengths { own_properties: css.Declaration[], size: f64, port: Port }

// The length `name`, where `whole` is the length for 100%.
function (l: Lengths) at(name: string, whole: f64): Option[f64] {
  length(value(l.own_properties, name).unwrap_or(""), l.size, whole)
}

function (l: Lengths) x(name: string): f64 {
  l.at(name, l.port.width).unwrap_or(0.0)
}

function (l: Lengths) y(name: string): f64 {
  l.at(name, l.port.height).unwrap_or(0.0)
}

// The rectangle of a `rect` element. A radius with no value is that of
// the other direction.
function (l: Lengths) rectangle(): vector.Path {
  let b = Box { x: l.x("x"), y: l.y("y"), width: l.x("width"), height: l.y("height") };
  let (rx, ry) = (l.at("rx", l.port.width), l.at("ry", l.port.height));
  let across = rx.unwrap_or(ry.unwrap_or(0.0));
  let down = ry.unwrap_or(rx.unwrap_or(0.0));
  rounded(b, across.min(b.width / 2.0), down.min(b.height / 2.0))
}

// The lines between the points `v`.
function lines(v: f64[], shut: bool): vector.Path {
  let p = vector.path();
  if v.len() < 2 {
    return p;
  }
  p = p.move_to(v[0], v[1]);
  for i in 1..v.len() / 2 {
    p = p.line_to(v[2 * i], v[2 * i + 1]);
  }
  if shut { p.close() } else { p }
}

// The path of the shape `name`, or `None` for an element that is not a
// shape.
function (l: Lengths) shape(name: string): Option[vector.Path] {
  match name {
    "path" => Some(path(value(l.own_properties, "d").unwrap_or(""))),
    "rect" => Some(l.rectangle()),
    "circle" => Some(ellipse(l.x("cx"), l.y("cy"), l.at("r", l.port.across()).unwrap_or(0.0), l.at("r", l.port.across()).unwrap_or(0.0))),
    "ellipse" => Some(ellipse(l.x("cx"), l.y("cy"), l.x("rx"), l.y("ry"))),
    "line" => Some(lines([l.x("x1"), l.y("y1"), l.x("x2"), l.y("y2")], false)),
    "polyline" => Some(lines(numbers(value(l.own_properties, "points").unwrap_or("")), false)),
    "polygon" => Some(lines(numbers(value(l.own_properties, "points").unwrap_or("")), true)),
    _ => None,
  }
}

// The least and the greatest number of a coordinate of a path.
struct Span { low: f64, high: f64 }

function (s: Span) with(v: f64): Span {
  Span { low: s.low.min(v), high: s.high.max(v) }
}

// The coordinate of a curve at the part `t`.
function on_curve(a: f64, b: f64, c: f64, d: f64, t: f64): f64 {
  let u = 1.0 - t;
  u * u * u * a + 3.0 * u * u * t * b + 3.0 * u * t * t * c + t * t * t * d
}

// `s` with a coordinate of a cubic curve: its ends, and the places where
// the curve turns back.
function (s: Span) with_curve(a: f64, b: f64, c: f64, d: f64): Span {
  let out = s.with(a).with(d);
  // The curve turns where p * t * t + q * t + r is 0.
  let (p, q, r) = (d - a + 3.0 * (b - c), 2.0 * (a - 2.0 * b + c), b - a);
  let under = q * q - 4.0 * p * r;
  if !(under >= 0.0) {
    return out;
  }
  let root = under.sqrt();
  for t in [(root - q) / (2.0 * p), (0.0 - root - q) / (2.0 * p), 0.0 - r / q] {
    if t > 0.0 && t < 1.0 {
      out = out.with(on_curve(a, b, c, d, t));
    }
  }
  out
}

// The span of the coordinate `k` of the points of `p`: 0 for x and 1 for
// y.
function span_of(p: vector.Path, k: i32): Span {
  let s = Span { low: f64.INFINITY, high: 0.0 - f64.INFINITY };
  let at = k;
  let last = 0.0;
  for verb in p.verbs {
    if verb == vector.CLOSE {
      continue;
    }
    if verb == vector.CUBIC {
      s = s.with_curve(last, p.points[at], p.points[at + 2], p.points[at + 4]);
      at += 4;
    } else if verb == vector.QUAD {
      let (c, d) = (p.points[at], p.points[at + 2]);
      s = s.with_curve(last, last + (c - last) * 2.0 / 3.0, d + (c - d) * 2.0 / 3.0, d);
      at += 2;
    } else {
      s = s.with(p.points[at]);
    }
    last = p.points[at];
    at += 2;
  }
  s
}

// The least rectangle that has the path `p`, without its stroke.
function box_of(p: vector.Path): Box {
  let (x, y) = (span_of(p, 0), span_of(p, 1));
  if !(x.high >= x.low && y.high >= y.low) {
    return NO_BOX;
  }
  Box { x: x.low, y: y.low, width: x.high - x.low, height: y.high - y.low }
}
```

### Gradients

```fern
<<gradients>>=
// The count of the steps of a ramp.
const STEPS: i32 = 1024;

// The most references from a gradient to a gradient.
const CHAIN: i32 = 16;

// How a gradient goes on after its ends.
enum Spread { Pad, Reflect, Repeat }

// A gradient for the pixels of a paint. `back` moves a pixel to the space
// of the numbers. `numbers` has x1, y1, x2 and y2 of a line, or the center
// and the radius of the first circle and of the last circle. `ramp` has a
// pixel for each of `STEPS` + 1 places, and then a pixel with no paint. The
// low byte of a pixel is the red, and the green, the blue and the alpha
// come after it.
struct Shade { radial: bool, back: vector.Matrix, numbers: f64[], spread: Spread, ramp: i32[] }

// A colour of a gradient at the place `at` from 0 to 1.
struct Stop { at: f64, color: css.Color }

@inline
function level(a: u8, b: u8, t: f64): u8 {
  (a as f64 + (b as f64 - a as f64) * t + 0.5) as u8
}

// The colour of `stops` at the place `t`, where `k` is the last stop that
// is not after `t`.
function color_at(stops: [Stop], k: i32, t: f64): css.Color {
  let a = stops[k].color;
  if t < stops[k].at || k + 1 >= stops.len() {
    return a;
  }
  let b = stops[k + 1].color;
  let part = (t - stops[k].at) / (stops[k + 1].at - stops[k].at);
  css.Color { r: level(a.r, b.r, part), g: level(a.g, b.g, part), b: level(a.b, b.b, part), a: level(a.a, b.a, part) }
}

// The ramp of the colours `stops`, which has one stop or more.
function ramp_of(stops: [Stop]): i32[] {
  let out = __alloc_i32(STEPS + 2);
  let k = 0;
  for i in 0..STEPS + 1 {
    let t = i as f64 / (STEPS as f64);
    while k + 1 < stops.len() && stops[k + 1].at <= t {
      k += 1;
    }
    let c = color_at(stops, k, t);
    out = out.with(i, c.r as i32 | c.g as i32 << 8 | c.b as i32 << 16 | c.a as i32 << 24);
  }
  out
}

// The gradient `n` and each gradient that it refers to.
function (s: Source) chain(n: i32): i32[] {
  let out = [n];
  let at = n;
  while out.len() < CHAIN {
    at = s.used(at);
    if at < 0 {
      return out;
    }
    out = out.append(at);
  }
  out
}

// The attribute `name` of the first gradient of `chain` that has it, or
// `other`.
function (s: Source) first(chain: [i32], name: string, other: string): string {
  for n in chain {
    if let Some(text) = s.document.attribute(n, name) {
      return text.trim();
    }
  }
  other
}

// The work to read the stops of the gradients of `chain`.
function (s: Source) stops_cost(chain: [i32]): i64 {
  let out = 0i64;
  for n in chain {
    for e in s.document.elements(n) {
      out += s.cost(e);
    }
  }
  out
}

// The stops of the first gradient of `chain` that has a stop.
function (s: Source) stops(chain: [i32], look: Look): Stop[] {
  let out: Stop[] = [];
  for n in chain {
    let low = 0.0;
    for e in s.document.elements(n) {
      if s.document.has_local(e, "stop") {
        let own_properties = s.properties(e);
        let color = color_of(value(own_properties, "stop-color").unwrap_or("black"), look.color).unwrap_or(BLACK);
        let alpha = color.a as f64 * opacity_of(own_properties, "stop-opacity", 1.0);
        low = low.max(part(value(own_properties, "offset").unwrap_or("0"), 0.0));
        out = out.append(Stop { at: low, color: css.Color { ...color, a: (alpha + 0.5) as u8 } });
      }
    }
    if out.len() > 0 {
      return out;
    }
  }
  out
}

// The length `name` of the gradient of `chain`, or the length `other`.
function (s: Source) measured(chain: [i32], name: string, other: string, whole: f64): f64 {
  length(s.first(chain, name, other), 16.0, whole).unwrap_or(0.0)
}

// The numbers of the gradient of `chain`. A percentage is a part of the
// lengths of `port`.
function (s: Source) gradient_numbers(chain: [i32], radial: bool, port: Port): f64[] {
  let (w, h, both) = (port.width, port.height, port.across());
  if !radial {
    return [s.measured(chain, "x1", "0%", w), s.measured(chain, "y1", "0%", h), s.measured(chain, "x2", "100%", w), s.measured(chain, "y2", "0%", h)];
  }
  let (cx, cy) = (s.first(chain, "cx", "50%"), s.first(chain, "cy", "50%"));
  let first = [s.measured(chain, "fx", cx, w), s.measured(chain, "fy", cy, h), s.measured(chain, "fr", "0%", both)];
  first.concat([s.measured(chain, "cx", cx, w), s.measured(chain, "cy", cy, h), s.measured(chain, "r", "50%", both)])
}

function (s: Source) is_gradient(n: i32): bool {
  s.document.has_local(n, "linearGradient") || s.document.has_local(n, "radialGradient")
}

// The spread of the gradient of `chain`.
function (s: Source) spread(chain: [i32]): Spread {
  match s.first(chain, "spreadMethod", "") {
    "reflect" => Reflect,
    "repeat" => Repeat,
    _ => Pad,
  }
}

// A line of no length and a circle with no radius have no gradient. A
// shape has the last colour of the stops there.
function is_flat(radial: bool, numbers: [f64]): bool {
  if radial { !(numbers[5] > 0.0) } else { numbers[0] == numbers[2] && numbers[1] == numbers[3] }
}

// The gradient of the elements `chain` for a shape with the box `box`.
// `to` moves a point of the user to the picture. The result is `None` for
// a gradient that gives no paint.
function (s: Source) shade(chain: [i32], box: Box, to: vector.Matrix, look: Look, port: Port): Option[Shade] {
  let radial = s.document.has_local(chain[0], "radialGradient");
  let stops = s.stops(chain, look);
  let user = s.first(chain, "gradientUnits", "") == "userSpaceOnUse";
  if stops.len() == 0 || !user && !(box.width > 0.0 && box.height > 0.0) {
    return None;
  }
  let own_to = transform(s.first(chain, "gradientTransform", ""));
  let unit = vector.Matrix { a: box.width, b: 0.0, c: 0.0, d: box.height, e: box.x, f: box.y };
  let whole = if user { own_to.then(to) } else { own_to.then(unit).then(to) };
  let Some(back) = whole.inverse() else {
    return None;
  };
  let numbers = s.gradient_numbers(chain, radial, if user { port } else { Port { width: 1.0, height: 1.0 } });
  if is_flat(radial, numbers[:]) {
    return Some(Shade { radial: false, back: back, numbers: [0.0, 0.0, 1.0, 0.0], spread: Pad, ramp: ramp_of([stops[stops.len() - 1]]) });
  }
  Some(Shade { radial: radial, back: back, numbers: numbers, spread: s.spread(chain), ramp: ramp_of(stops) })
}

// The index in the ramp of the place `t`. A place that is not a number has
// the pixel with no paint.
function (s: Shade) step(t: f64): i32 {
  if !(t > -1000000000.0 && t < 1000000000.0) {
    return if t > 0.0 { STEPS } else if t < 0.0 { 0 } else { STEPS + 1 };
  }
  let at = match s.spread {
    Pad => t.max(0.0).min(1.0),
    Repeat => t - t.floor(),
    Reflect => {
      let two = t - 2.0 * (t / 2.0).floor();
      two.min(2.0 - two)
    },
  };
  (at * (STEPS as f64) + 0.5) as i32
}

// `row` with the pixels of `s` for the 4 places `t` from the pixel `col`.
@inline
function (s: Shade) four(own row: u8[], col: i32, t: f32x4): u8[] {
  let one = __f32x4_splat(1.0f32);
  let two = __f32x4_splat(2.0f32);
  let at = match s.spread {
    Pad => __f32x4_min(__f32x4_max(t, __f32x4_splat(0.0f32)), one),
    Repeat => t - __f32x4_floor(t),
    Reflect => {
      let x = t - two * __f32x4_floor(t * __f32x4_splat(0.5f32));
      __f32x4_min(x, two - x)
    },
  };
  let k = __f32x4_to_i32(at * __f32x4_splat(STEPS as f32) + __f32x4_splat(0.5f32));
  let pixels = __i32x4_of(s.ramp[__i32x4_lane(k, 0)], s.ramp[__i32x4_lane(k, 1)], s.ramp[__i32x4_lane(k, 2)], s.ramp[__i32x4_lane(k, 3)]);
  __i32x4_with(row, 4 * col, pixels)
}

// The rows of the pixels of a gradient have a count of pixels that is a
// multiple of 4. (x, y) is the first pixel of a row.

// `row` with the pixels of a gradient on a line. The place changes by one
// amount from each pixel to the next.
function (s: Shade) line_row(own row: u8[], x: i32, y: i32): u8[] {
  let (c, m) = (s.numbers, s.back);
  let (dx, dy) = (c[2] - c[0], c[3] - c[1]);
  let size = dx * dx + dy * dy;
  let (u, v) = m.apply(x as f64 + 0.5, y as f64 + 0.5);
  let start = ((u - c[0]) * dx + (v - c[1]) * dy) / size;
  let step = (m.a * dx + m.b * dy) / size;
  let pad = match s.spread {
    Pad => true,
    Repeat | Reflect => false,
  };
  let more = __f32x4_of(0.0f32, step as f32, (2.0 * step) as f32, (3.0 * step) as f32);
  for i in 0..row.len() / 16 {
    let t = start + step * ((4 * i) as f64);
    // A place near 0 keeps its precision in an f32.
    let near = if pad { t } else { t - 2.0 * (t / 2.0).floor() };
    row = s.four(row, 4 * i, __f32x4_splat(near as f32) + more);
  }
  row
}

// `row` with the pixels of a gradient between two circles.
function (s: Shade) circle_row(own row: u8[], x: i32, y: i32): u8[] {
  let (m, r) = (s.back, raster.rings(s.numbers));
  let (u, v) = m.apply(x as f64 + 0.5, y as f64 + 0.5);
  if r.nested() {
    for i in 0..row.len() / 16 {
      let at = (4 * i) as f64;
      row = s.four(row, 4 * i, r.four(u + m.a * at, v + m.b * at, m.a, m.b));
    }
    return row;
  }
  for col in 0..row.len() / 4 {
    let (first, second) = r.at(u + m.a * (col as f64), v + m.b * (col as f64));
    let t = if r.radius(first) >= 0.0 { first } else if r.radius(second) >= 0.0 { second } else { 0.0 / 0.0 };
    let p = s.ramp[s.step(t)];
    row = row.with(4 * col, p as u8).with(4 * col + 1, (p >> 8) as u8).with(4 * col + 2, (p >> 16) as u8).with(4 * col + 3, (p >> 24) as u8);
  }
  row
}

// `out` with the gradient `s` over the pixels of the mask `m`.
function shaded(own out: u8[], w: i32, m: vector.Mask, clip: raster.Clip, s: Shade, alpha: i32): u8[] {
  let colours = __alloc_u8((4 * m.width + 15) / 16 * 16);
  for row in 0..m.height {
    colours = if s.radial { s.circle_row(colours, m.left, m.top + row) } else { s.line_row(colours, m.left, m.top + row) };
    out = raster.row_painted(out, w, m, row, colours, clip, alpha);
  }
  out
}
```

### Patterns

```fern
<<patterns>>=
// The tiles of a pattern. `node` is the element that has the content.
// `size` is the size of a tile in the coordinates of the pattern, and `to`
// moves a point of the tile at the start to the picture. `inside` moves a
// point of the content to the tile, and `port` is the size for a
// percentage in the content.
struct Tile { node: i32, size: Port, to: vector.Matrix, inside: vector.Matrix, port: Port }

// The tiles of the element `n` for the paint `k`. The result is `None` for
// an element that is not a pattern, for tiles with no size or no content,
// and for a pattern in its own tile.
function (s: Source) tile(n: i32, k: Ink): Option[Tile] {
  if n < 0 || !s.document.has_local(n, "pattern") || k.view.open.len() >= NEST {
    return None;
  }
  let chain = s.chain(n);
  let node = s.filled_one(chain);
  let (b, user) = (k.box, s.first(chain, "patternUnits", "") == "userSpaceOnUse");
  if node < 0 || k.view.open.contains(node) || !user && !(b.width > 0.0 && b.height > 0.0) {
    return None;
  }
  let port = if user { k.view.port } else { Port { width: 1.0, height: 1.0 } };
  let unit = if user { vector.identity() } else { unit_box(b) };
  let (x, y) = unit.apply(s.measured(chain, "x", "0", port.width), s.measured(chain, "y", "0", port.height));
  let size = Port { width: s.measured(chain, "width", "0", port.width) * unit.a, height: s.measured(chain, "height", "0", port.height) * unit.d };
  if !(size.width > 0.0 && size.height > 0.0) {
    return None;
  }
  let to = vector.translation(x, y).then(transform(s.first(chain, "patternTransform", ""))).then(k.view.to);
  if let Some(shape) = view_box(s.first(chain, "viewBox", "")) {
    let whole = Box { x: 0.0, y: 0.0, width: size.width, height: size.height };
    let inside = fitted(shape, whole, s.first(chain, "preserveAspectRatio", ""));
    return Some(Tile { node: node, size: size, to: to, inside: inside, port: Port { width: shape.width, height: shape.height } });
  }
  let part = s.first(chain, "patternContentUnits", "") == "objectBoundingBox";
  Some(Tile { node: node, size: size, to: to, inside: if part { vector.scaling(b.width, b.height) } else { vector.identity() }, port: k.view.port })
}

// The first element of `chain` that has an element in it, or -1.
function (s: Source) filled_one(chain: [i32]): i32 {
  for n in chain {
    if s.document.elements(n).len() > 0 {
      return n;
    }
  }
  -1
}

// The count of the pixels for the length `size`, from 1 to `most`. A size
// that is very near a whole number is that number.
function pixels_for(size: f64, most: i32): i32 {
  ((size - 0.001).ceil().min(most as f64) as i32).max(1)
}

// `r` with the tiles `t` over the pixels of `m`. The content of a tile has
// one paint, in a picture of its own with about the pixels of the tile.
function (own r: Run) tiled(s: Source, m: vector.Mask, k: Ink, t: Tile): Run {
  let Some(back) = t.to.inverse() else {
    return r;
  };
  let (w, h) = (pixels_for(t.size.width * t.to.a.hypot(t.to.b), TILE), pixels_for(t.size.height * t.to.c.hypot(t.to.d), TILE));
  let grown = vector.scaling(w as f64 / t.size.width, h as f64 / t.size.height);
  let (over, left) = s.look_over(t.node, t.port, r.budget - 4i64 * (w as i64) * (h as i64));
  let v = View { to: t.inside.then(grown), port: t.port, depth: k.view.depth + 1, within: k.view.within.append(t.node), open: k.view.open.append(t.node), around: [] };
  let cell = Run { out: __alloc_u8(4 * w * h), w: w, h: h, clip: raster.no_clip(), budget: left };
  let made = cell.contents(s, t.node, over.with(s.properties(t.node), t.port), v);
  let Run { out, w: across, h: down, clip, budget: _ } = r;
  let area = PIXEL * (m.width as i64) * (m.height as i64);
  let next = raster.tiled(out, across, m, clip, raster.tile(w, h, made.out), back.then(grown), level_of(k.alpha));
  Run { out: next, w: across, h: down, clip: clip, budget: made.budget - area }
}
```

### Markers

```fern
<<markers>>=
// The shapes that can have markers.
const MARKED: string[] = ["path", "line", "polyline", "polygon"];

// The direction of a line at a point. A line of no length has the
// direction (0, 0).
struct Toward { x: f64, y: f64 }

const NOWHERE: Toward = Toward { x: 0.0, y: 0.0 };

function (t: Toward) is_none(): bool {
  t.x == 0.0 && t.y == 0.0
}

// A command of a path. It ends at (x, y), and it has the direction `first`
// at its start and `last` at its end.
struct Way { verb: u8, x: f64, y: f64, first: Toward, last: Toward }

// The verb `verb` from the first point of `v` to the last one. The other
// points of `v` are control points.
function way_of(verb: u8, v: [f64]): Way {
  let n = v.len();
  let (first, last) = (NOWHERE, NOWHERE);
  for i in 1..n / 2 {
    if first.is_none() {
      first = Toward { x: v[2 * i] - v[0], y: v[2 * i + 1] - v[1] };
    }
    if last.is_none() {
      last = Toward { x: v[n - 2] - v[n - 2 - 2 * i], y: v[n - 1] - v[n - 1 - 2 * i] };
    }
  }
  Way { verb: verb, x: v[n - 2], y: v[n - 1], first: first, last: last }
}

// The commands of the path `p`. `ends` is from `commands`, or it is empty
// for a path with one verb for each command.
function ways(p: vector.Path, ends: [i32]): Way[] {
  let out: Way[] = [];
  let (x, y, sx, sy) = (0.0, 0.0, 0.0, 0.0);
  let (k, at) = (0, 0);
  for i in 0..p.verbs.len() {
    let verb = p.verbs[i];
    let n = if verb == vector.CLOSE { 0 } else if verb == vector.CUBIC { 6 } else if verb == vector.QUAD { 4 } else { 2 };
    let one = way_of(verb, if n == 0 { [x, y, sx, sy] } else { [x, y].concat(p.points[k:k + n]) });
    k += n;
    while at < ends.len() && ends[at] <= i {
      at += 1;
    }
    let starts = ends.len() == 0 || i == (if at == 0 { 0 } else { ends[at - 1] });
    if starts {
      out = out.append(one);
    } else {
      let before = out[out.len() - 1];
      out = out.with(out.len() - 1, Way { ...one, first: if before.first.is_none() { one.first } else { before.first } });
    }
    x = one.x;
    y = one.y;
    if verb == vector.MOVE {
      sx = x;
      sy = y;
    }
  }
  out
}

// A point of a shape where a marker can be. `angle` is the direction of
// the shape there, in radians.
struct Vertex { x: f64, y: f64, angle: f64 }

// The angle between the direction `a` into a point and the direction `b`
// out of it.
function middle_angle(a: Toward, b: Toward): f64 {
  if a.is_none() || b.is_none() {
    return if a.is_none() { b.y.atan2(b.x) } else { a.y.atan2(a.x) };
  }
  let (into, out) = (a.y.atan2(a.x), b.y.atan2(b.x));
  (into + out) / 2.0 + (if (into - out).abs() > math.PI { math.PI } else { 0.0 })
}

// For each command of `all`, its first direction. A line of no length has
// the first direction of the next command of its subpath.
function ahead(all: Way[]): Toward[] {
  let out: Toward[] = [];
  let next = NOWHERE;
  for i in 0..all.len() {
    let w = all[all.len() - 1 - i];
    if w.verb == vector.MOVE || w.verb == vector.CLOSE || !w.first.is_none() {
      next = if w.verb == vector.MOVE { NOWHERE } else { w.first };
    }
    out = out.append(next);
  }
  out.reverse()
}

// The points of the commands `all`. The two ends of a closed subpath have
// one direction. A line of no length keeps the direction before it.
function vertices(all: Way[]): Vertex[] {
  let next = ahead(all);
  let out: Vertex[] = [];
  let into = NOWHERE;
  let start = 0;
  for i in 0..all.len() {
    let w = all[i];
    if w.verb == vector.MOVE {
      into = NOWHERE;
      start = i;
    } else if !w.last.is_none() {
      into = w.last;
    }
    let shuts = w.verb == vector.CLOSE && start + 1 < all.len();
    let after = if shuts {
      next[start + 1]
    } else if i + 1 == all.len() || all[i + 1].verb == vector.MOVE {
      NOWHERE
    } else if all[i + 1].first.is_none() && !into.is_none() {
      into
    } else {
      next[i + 1]
    };
    let angle = middle_angle(into, after);
    out = out.append(Vertex { x: w.x, y: w.y, angle: angle });
    if shuts {
      out = out.with(start, Vertex { ...out[start], angle: angle });
      start = i;
    }
  }
  out
}

function (e: Subject) has_marks(): bool {
  !e.look.marks.is_empty() && MARKED.contains(e.name)
}

// The rectangle of the content of a marker.
function (l: Lengths) marker_box(): Box {
  Box { x: 0.0, y: 0.0, width: l.at("markerWidth", l.port.width).unwrap_or(3.0), height: l.at("markerHeight", l.port.height).unwrap_or(3.0) }
}

// `r` with the markers of the shape `e`, whose path is `p`.
function (own r: Run) marked(s: Source, e: Subject, p: vector.Path, box: Box, v: View): Run {
  let ends: i32[] = [];
  if e.name == "path" {
    let (_, found) = commands(value(e.lengths.own_properties, "d").unwrap_or(""), true);
    ends = found;
  }
  let at = vertices(ways(p, ends[:]));
  let to = v.around_with(e.look, box);
  let last = at.len() - 1;
  if last < 0 {
    return r;
  }
  let m = e.look.marks;
  r.spent(at.len() as i64).marked_from(s, m.start, e.look.width, at, 0, 1, to).marked_from(s, m.mid, e.look.width, at, 1, last, to).marked_from(s, m.end, e.look.width, at, last, last + 1, to)
}

// The angle of the marker with the declarations `own_properties`, in
// radians. `angle` is the direction of the shape. A marker at the start
// can go in the opposite direction.
function marker_angle(own_properties: [css.Declaration], angle: f64, starts: bool): f64 {
  let text = value(own_properties, "orient").unwrap_or("");
  if text == "auto-start-reverse" {
    return if starts { angle + math.PI } else { angle };
  }
  let v = transform_numbers(text);
  if text == "auto" { angle } else if v.len() == 0 { 0.0 } else { v[0] * math.PI / 180.0 }
}

// `r` with the marker `id` at the points `at` from `first` to before
// `end`. `width` is the width of the stroke of the shape.
function (own r: Run) marked_from(s: Source, id: string, width: f64, at: Vertex[], first: i32, end: i32, v: View): Run {
  let n = s.ids.get(id).unwrap_or(-1);
  if n < 0 || first >= end || !s.document.has_local(n, "marker") || v.open.contains(n) || v.open.len() >= NEST {
    return r;
  }
  let own_properties = s.properties(n);
  let (over, left) = s.look_over(n, v.port, r.budget);
  r = Run { ...r, budget: left };
  let look = over.with(own_properties, v.port);
  let l = Lengths { own_properties: own_properties, size: look.size, port: v.port };
  let box = l.marker_box();
  let inside = if let Some(shape) = view_box(value(own_properties, "viewBox").unwrap_or("")) { fitted(shape, box, value(own_properties, "preserveAspectRatio").unwrap_or("")) } else { vector.identity() };
  let (x, y) = inside.apply(l.x("refX"), l.y("refY"));
  let scale = if is_value(own_properties, "markerUnits", "userSpaceOnUse", false) { 1.0 } else { width };
  let base = vector.translation(0.0 - x, 0.0 - y).then(vector.scaling(scale, scale));
  let to = View { ...v.deeper(n), open: v.open.append(n) };
  let e = Subject { node: n, name: "marker", lengths: l, look: look };
  for k in first..end {
    if r.budget < 0i64 {
      return r;
    }
    let turn = vector.rotation(marker_angle(own_properties, at[k].angle, first == 0));
    r = r.spent(s.cost(n)).effected(s, e, None, over, to.moved(base.then(turn).then(vector.translation(at[k].x, at[k].y))));
  }
  r
}
```

### The text of a drawing

The text of a `text` element becomes pieces. A piece has the characters that have one look and that follow each other. A new position in an `x` or a `y` attribute starts a new part of the text, and `text-anchor` moves each part.

```fern
<<the text of a drawing>>=
// The work to write a character.
const LETTER: i64 = 2048i64;

// A part of a text with one look, in the coordinates of the user. `box`
// goes from the top to the bottom of its font.
struct Piece { path: vector.Path, box: Box, look: Look }

// The text of a `text` element up to the pen (x, y). `count` is the count
// of its characters. The pieces from `first` on are the part that starts
// at `from`, and `part` of its width goes before `from`. `rtl` tells that
// this part goes from right to left. `begun` tells
// that the text has a character, and `gap` that a space comes before the
// next one.
struct Typed { pieces: Piece[], x: f64, y: f64, count: i32, first: i32, from: f64, part: f64, rtl: bool, begun: bool, gap: bool, budget: i64 }

// The positions that an element gives to its characters. `from` is the
// place of the first one in the text.
struct Given { from: i32, x: f64[], y: f64[], dx: f64[], dy: f64[] }

function (l: Lengths) given(from: i32): Given {
  let of = (name: string, whole: f64): f64[] => lengths(value(l.own_properties, name).unwrap_or(""), l.size, whole);
  Given { from: from, x: of("x", l.port.width), y: of("y", l.port.height), dx: of("dx", l.port.width), dy: of("dy", l.port.height) }
}

// The place after the last character that has a position.
function (g: Given) end(): i32 {
  g.from + g.x.len().max(g.y.len()).max(g.dx.len()).max(g.dy.len())
}

// The number for the character `at` in the list that `pick` gives. The
// element that is nearest to the character comes first.
function given_at(given: Given[], at: i32, pick: (Given) => f64[]): Option[f64] {
  let k = given.len() - 1;
  while k >= 0 {
    let list = pick(given[k]);
    let i = at - given[k].from;
    if i >= 0 && i < list.len() {
      return Some(list[i]);
    }
    k -= 1;
  }
  None
}

// `t` with its last part moved for the property `text-anchor`. The pieces
// of a part from right to left go to the other order.
function (own t: Typed) anchored(): Typed {
  let by = (t.from - t.x) * t.part;
  let pieces = t.pieces;
  if by != 0.0 || t.rtl {
    for k in t.first..pieces.len() {
      let one = pieces[k];
      let to = by + (if t.rtl { t.from + t.x - 2.0 * one.box.x - one.box.width } else { 0.0 });
      pieces = pieces.with(k, Piece { path: one.path.transformed(vector.translation(to, 0.0)), box: Box { ...one.box, x: one.box.x + to }, look: one.look });
    }
  }
  Typed { ...t, pieces: pieces, first: pieces.len(), from: t.x }
}

// `t` with the pen at the position of its next character.
function (own t: Typed) placed(given: Given[], letters: Lettering): Typed {
  let x = given_at(given, t.count, (g: Given) => g.x);
  let y = given_at(given, t.count, (g: Given) => g.y);
  if x.is_some() || y.is_some() || !t.begun {
    t = t.anchored();
    let from = x.unwrap_or(t.x);
    t = Typed { ...t, x: from, y: y.unwrap_or(t.y), from: from, part: if letters.rtl { 1.0 - letters.part } else { letters.part }, rtl: letters.rtl, begun: true, gap: false };
  }
  let dx = given_at(given, t.count, (g: Given) => g.dx).unwrap_or(0.0);
  let dy = given_at(given, t.count, (g: Given) => g.dy).unwrap_or(0.0);
  Typed { ...t, x: t.x + dx, y: t.y + dy }
}

// How far the baseline is below the position of the words `w` for the
// value `line` of `dominant-baseline`, in ems.
function (s: Source) below(w: Words, one: Written, line: string): f64 {
  match line {
    "middle" => box_of(s.write(Words { ...w, text: "x" }).path).height / 2.0,
    "central" => (one.ascent - one.descent) / 2.0,
    "hanging" => one.ascent * 0.8,
    "text-before-edge" | "text-top" => one.ascent,
    "text-after-edge" | "text-bottom" | "ideographic" => 0.0 - one.descent,
    _ => 0.0,
  }
}

// `t` with the words `text` at the pen.
function (own t: Typed) with_words(s: Source, text: string, look: Look): Typed {
  let letters = look.letters;
  let size = look.size;
  let words = Words { text: text, family: letters.family, weight: letters.weight, italic: letters.italic, spacing: if size > 0.0 { letters.spacing / size } else { 0.0 }, rtl: letters.rtl };
  let one = s.write(words);
  let y = t.y - letters.raise + size * s.below(words, one, letters.line);
  let next = t.x + size * one.width;
  let pieces = t.pieces;
  if look.seen {
    let box = Box { x: t.x, y: y - size * one.ascent, width: next - t.x, height: size * (one.ascent + one.descent) };
    pieces = pieces.append(Piece { path: one.path.transformed(vector.Matrix { a: size, b: 0.0, c: 0.0, d: size, e: t.x, f: y }), box: box, look: look });
  }
  Typed { ...t, pieces: pieces, x: next, budget: t.budget - LETTER * (text.len() as i64) }
}

function is_space(c: u8): bool {
  c == 32u8 || c >= 9u8 && c <= 13u8
}

// `text` with a space for each tab and for each end of a line.
function spaced(text: string): string {
  text.replace("\r\n", " ").replace("\n", " ").replace("\t", " ")
}

// `t` with the characters of `text` in a row. Each character with a position
// is a piece. A byte that is not part of a character counts as one.
function (own t: Typed) with_letters(s: Source, text: string, given: Given[], look: Look): Typed {
  let last = given.fold(0, (most: i32, g: Given) => most.max(g.end()));
  let at = 0;
  while at < text.len() && t.budget >= 0i64 {
    let end = if t.count + 1 < last { at + utf8.decode_at(text, at).unwrap_or((0, 1)).1 } else { text.len() };
    t = t.placed(given, look.letters);
    let part = slice_unchecked(text, at, end).to_owned();
    let words = if t.gap { " " + part } else { part };
    t = t.with_words(s, words, look);
    t = Typed { ...t, gap: false, count: t.count + part.codepoint_count() };
    at = end;
  }
  t
}

// `t` with the text of one node. The spaces at the end wait for the next
// character.
function (own t: Typed) with_text(s: Source, text: string, given: Given[], look: Look): Typed {
  if look.letters.kept {
    return t.with_letters(s, spaced(text), given, look);
  }
  let words = text.fields().join(" ");
  let bytes = text.as_bytes();
  if bytes.len() > 0 && is_space(bytes[0]) {
    t = t.with_gap();
  }
  t = t.with_letters(s, words, given, look);
  if words != "" && is_space(bytes[bytes.len() - 1]) { t.with_gap() } else { t }
}

// `t` with a space before its next character. The first character of the
// text and a character after a space get no space.
function (own t: Typed) with_gap(): Typed {
  if t.gap || !t.begun { t } else { Typed { ...t, gap: true, count: t.count + 1 } }
}

function is_text(d: xml.Document, n: i32): bool {
  match d.kind(n) {
    xml.Text | xml.CData => true,
    _ => false,
  }
}

// `t` with the text in the element `n`, which has the look `look`.
function (own t: Typed) with_content(s: Source, n: i32, given: Given[], look: Look, port: Port): Typed {
  let d = s.document;
  for e in d.children(n) {
    if is_text(d, e) {
      t = t.with_text(s, d.value(e), given, look);
    } else if given.len() < DEPTH && (d.has_local(e, "tspan") || d.has_local(e, "a")) {
      let own_properties = s.properties(e);
      t = Typed { ...t, budget: t.budget - s.cost(e) };
      if !is_value(own_properties, "display", "none", false) {
        let next = look.with(own_properties, port);
        let l = Lengths { own_properties: own_properties, size: next.size, port: port };
        let inner = given.append(l.given(t.count));
        t = t.with_content(s, e, inner, next, port);
      }
    }
  }
  t
}

// The text of the `text` element `n` with the look `look` and the lengths
// `l`. `budget` is the work that is left.
function (s: Source) typed(n: i32, look: Look, l: Lengths, budget: i64): Typed {
  let t = Typed { pieces: [], x: 0.0, y: 0.0, count: 0, first: 0, from: 0.0, part: 0.0, rtl: false, begun: false, gap: false, budget: budget };
  t.with_content(s, n, [l.given(0)], look, l.port).anchored()
}

// The box of all the text.
function (t: Typed) box(): Box {
  t.pieces.fold(Box { x: 0.0, y: 0.0, width: -1.0, height: -1.0 }, (b: Box, one: Piece) => joined(b, one.box))
}
```

### The paint of a drawing

```fern
<<the paint of a drawing>>=
// The most pixels of a picture.
pub const MAX_PIXELS: i32 = 16777216;

// The most work of a picture. A pixel of a colour is about 1 unit.
const WORK: i64 = 2147483648i64;

// The work of a pixel of a gradient, of a pattern, of an image and of a
// layer.
const PIXEL: i64 = 8i64;

// The most pixels in a side of the picture of a tile, and the most
// patterns and markers, each in the content of the one before it.
const TILE: i32 = 4096;

const NEST: i32 = 8;

// The state of a paint. `out` has the pixels of a picture of `w` by `h`
// pixels. `budget` is the work that the paint can do before it stops.
struct Run { out: u8[], w: i32, h: i32, clip: raster.Clip, budget: i64 }

// Where an element is: `to` moves a point of the user to the picture, and
// `depth` is the count of the elements around the element. `within` has the
// elements whose content has the element, so a reference to one of them is
// not correct and has no effect. `open` has the
// patterns and the markers whose content has the element. `around` has the
// fill and the stroke of the shape of the nearest marker or of the nearest
// `use` element, or no item.
struct View { to: vector.Matrix, port: Port, depth: i32, within: i32[], open: i32[], around: Ink[] }

function (v: View) moved(m: vector.Matrix): View {
  View { ...v, to: m.then(v.to) }
}

// The element that the element `n` of the view `v` refers to, or -1. An
// element whose content has `n` also gives -1.
function (s: Source) used_in(n: i32, v: View): i32 {
  let to = s.used(n);
  if v.within.contains(to) { -1 } else { to }
}

// The view of the content with the `viewBox` rectangle `shape` in the
// rectangle `b` of `v`. `aspect` is as in `fitted`.
function (v: View) framed(shape: Box, b: Box, aspect: string): View {
  View { ...v.moved(fitted(shape, b, aspect)), port: Port { width: shape.width, height: shape.height } }
}

// The view of the elements in the element `n` with the view `v`.
function (v: View) deeper(n: i32): View {
  View { ...v.holding(n), depth: v.depth + 1 }
}

function (v: View) holding(n: i32): View {
  View { ...v, within: v.within.append(n) }
}

function (own r: Run) spent(work: i64): Run {
  Run { ...r, budget: r.budget - work }
}

function (own r: Run) with_clip(clip: raster.Clip): Run {
  Run { ...r, clip: clip }
}

// The alpha `a` as a number from 0 to 255.
function level_of(a: f64): i32 {
  (a * 255.0 + 0.5) as i32
}

// `r` with the colour `c` over the pixels of `m`.
function (own r: Run) coloured(m: vector.Mask, c: css.Color, alpha: f64): Run {
  let Run { out, w, h, clip, budget } = r;
  let color = raster.Color { r: c.r as i32, g: c.g as i32, b: c.b as i32, none: false };
  let next = raster.painted(out, w, m, clip, color, level_of(alpha * (c.a as f64) / 255.0));
  Run { out: next, w: w, h: h, clip: clip, budget: budget - m.width as i64 * (m.height as i64) }
}

// What a paint needs besides its mask. `box` is the box of the shape.
struct Ink { paint: Paint, alpha: f64, box: Box, look: Look, view: View }

// `r` with the paint `k` over the pixels of `m`.
function (own r: Run) inked(s: Source, m: vector.Mask, k: Ink): Run {
  if m.width <= 0 || m.height <= 0 {
    return r;
  }
  match k.paint {
    Nothing => r,
    Plain(c) => r.coloured(m, c, k.alpha),
    Server(id, other) => r.served(s, m, k, id, other),
    Around(line) => if k.view.around.len() == 0 { r } else { r.inked(s, m, Ink { ...k.view.around[if line { 1 } else { 0 }], alpha: k.alpha }) },
  }
}

// `v` for the content of an element with the look `look` and the box
// `box`.
function (v: View) around_with(look: Look, box: Box): View {
  let fill = Ink { paint: look.fill, alpha: 1.0, box: box, look: look, view: v };
  View { ...v, around: [fill, Ink { ...fill, paint: look.stroke }] }
}

// `inked` for the gradient or the pattern `id`, or for the colour `other`
// when the document has no such element.
function (own r: Run) served(s: Source, m: vector.Mask, k: Ink, id: string, other: Option[css.Color]): Run {
  let n = s.ids.get(id).unwrap_or(-1);
  if let Some(t) = s.tile(n, k) {
    return r.tiled(s, m, k, t);
  }
  let chain = if n >= 0 && s.is_gradient(n) { s.chain(n) } else { [] };
  r = r.spent(s.stops_cost(chain) + 4i64 * (STEPS as i64));
  let shade = if chain.len() == 0 || r.budget < 0i64 { None } else { s.shade(chain, k.box, k.view.to, k.look, k.view.port) };
  let Some(g) = shade else {
    let Some(c) = other else {
      return r;
    };
    return r.coloured(m, c, k.alpha);
  };
  let Run { out, w, h, clip, budget } = r;
  let next = shaded(out, w, m, clip, g, level_of(k.alpha));
  Run { out: next, w: w, h: h, clip: clip, budget: budget - PIXEL * (m.width as i64) * (m.height as i64) }
}

function rule_of(even: bool): vector.Rule {
  if even { vector.EvenOdd } else { vector.NonZero }
}

// `r` with the fill of the path `p`.
function (own r: Run) filled(s: Source, p: vector.Path, box: Box, look: Look, v: View, alpha: f64): Run {
  if let Nothing = look.fill {
    return r;
  }
  let (m, work) = vector.fill_with(p.transformed(v.to), rule_of(look.even), raster.region_of(r.clip, r.w, r.h), r.budget.max(0i64));
  r.spent(work).inked(s, m, Ink { paint: look.fill, alpha: look.fill_alpha * alpha, box: box, look: look, view: v })
}

// `r` with the stroke of the path `p`.
function (own r: Run) stroked(s: Source, p: vector.Path, box: Box, look: Look, v: View, alpha: f64): Run {
  if let Nothing = look.stroke {
    return r;
  }
  let pen = vector.Pen { width: look.width, cap: look.cap, join: look.join, miter_limit: look.miter, dashes: look.dashes, phase: look.phase };
  let (m, edges, work) = vector.stroke_with(p, pen, v.to, raster.region_of(r.clip, r.w, r.h), vector.MAX_EDGES, r.budget.max(0i64));
  r.spent(work + edges as i64).inked(s, m, Ink { paint: look.stroke, alpha: look.stroke_alpha * alpha, box: box, look: look, view: v })
}

// The transform of an element with the declarations `own_properties`.
function transform_in(own_properties: [css.Declaration]): vector.Matrix {
  transform(value(own_properties, "transform").unwrap_or(""))
}

// The transform of the content of a `use` element, or of the content of
// the units `objectBoundingBox`.
function offset(l: Lengths): vector.Matrix {
  vector.translation(l.x("x"), l.y("y"))
}

function unit_box(b: Box): vector.Matrix {
  vector.Matrix { a: b.width, b: 0.0, c: 0.0, d: b.height, e: b.x, f: b.y }
}

// The coverage of a clip: the pixels of the shapes of a `clipPath`
// element in the rectangle `box`.
struct Cut { box: vector.Region, coverage: u8[] }

// `c` with the pixels of the mask `m` also.
function (own c: Cut) with(m: vector.Mask): Cut {
  let Cut { box, coverage } = c;
  for row in 0..m.height {
    let to = (m.top + row - box.top) * box.width + m.left - box.left;
    for col in 0..m.width {
      let (a, b) = (coverage[to + col] as i32, m.coverage[row * m.width + col] as i32);
      coverage = coverage.with(to + col, (a + b - (a * b + 127) / 255) as u8);
    }
  }
  Cut { box: box, coverage: coverage }
}

// `c` with the shape of the element `n` of a clip, and the work.
function (s: Source) cut(own c: Cut, n: i32, look: Look, v: View, budget: i64): (Cut, i64) {
  if n < 0 || v.depth > DEPTH || budget < 0i64 {
    return (c, budget);
  }
  let left = budget - s.cost(n);
  let own_properties = s.properties(n);
  if is_value(own_properties, "display", "none", false) {
    return (c, left);
  }
  let next = look.with(own_properties, v.port);
  let l = Lengths { own_properties: own_properties, size: next.size, port: v.port };
  let to = v.moved(transform_in(own_properties));
  if s.document.has_local(n, "use") {
    return s.cut(c, s.used_in(n, to), next, to.moved(offset(l)).deeper(n), left);
  }
  let shapes: Piece[] = [];
  if let Some(p) = l.shape(s.document.local(n)) {
    if next.seen {
      let box = box_of(p);
      shapes = [Piece { path: p, box: box, look: next }];
    }
  } else if s.document.has_local(n, "text") {
    let t = s.typed(n, next, l, left);
    shapes = t.pieces;
    left = t.budget;
  }
  for one in shapes {
    let (m, work) = vector.fill_with(one.path.transformed(to.to), rule_of(one.look.clip_even), c.box, left.max(0i64));
    c = c.with(m);
    left -= work + m.width as i64 * (m.height as i64);
  }
  (c, left)
}

// The look that the element `n` gets from the elements that contain it,
// and the work.
function (s: Source) look_over(n: i32, port: Port, budget: i64): (Look, i64) {
  let look = plain_look();
  let left = budget;
  for e in s.way_to(n).drop_last(1) {
    if left >= 0i64 {
      look = look.with(s.properties(e), port);
      left -= s.cost(e);
    }
  }
  (look, left)
}

// `r` with the clip of the element `n`, a `clipPath`, on its own clip.
// `box` is the box of the element that has the clip.
function (own r: Run) clipped(s: Source, n: i32, box: Box, v: View): Run {
  if n < 0 || v.depth > DEPTH || v.within.contains(n) || !s.document.has_local(n, "clipPath") {
    return r;
  }
  let own_properties = s.properties(n);
  r = r.referred(s, own_properties, box, v.deeper(n));
  let units = is_value(own_properties, "clipPathUnits", "objectBoundingBox", false);
  let inside = v.moved(if units { unit_box(box) } else { vector.identity() }).moved(transform_in(own_properties)).deeper(n);
  let area = raster.region_of(r.clip, r.w, r.h);
  let c = Cut { box: area, coverage: __alloc_u8(area.width * area.height) };
  let (over, rest) = s.look_over(n, v.port, r.budget);
  let look = over.with(own_properties, v.port);
  let left = rest - (area.width * area.height) as i64;
  for e in s.document.elements(n) {
    let (more, rest) = s.cut(c, e, look, inside, left);
    c = more;
    left = rest;
  }
  let m = vector.Mask { left: area.left, top: area.top, width: area.width, height: area.height, coverage: c.coverage };
  let Run { out, w, h, clip, budget: _ } = r;
  Run { out: out, w: w, h: h, clip: raster.narrowed(clip, m), budget: left }
}

// `r` with the clip that the `clip-path` property names.
function (own r: Run) referred(s: Source, own_properties: [css.Declaration], box: Box, v: View): Run {
  let Some((id, _)) = reference(value(own_properties, "clip-path").unwrap_or("")) else {
    return r;
  };
  r.clipped(s, s.ids.get(id).unwrap_or(-1), box, v)
}

// `m` with a coverage of 0 or 255 for each pixel. The middle of a pixel
// tells which one, and a middle on a side is in the shape.
function hard(m: vector.Mask): vector.Mask {
  vector.Mask { ...m, coverage: m.coverage.map((c: u8) => if c >= 120u8 { 255u8 } else { 0u8 }) }
}

// `r` with a clip to the rectangle `b` of the user. A soft clip has a part
// of the pixels at the sides of the rectangle.
function (own r: Run) boxed(b: Box, to: vector.Matrix, soft: bool): Run {
  let area = raster.region_of(r.clip, r.w, r.h);
  let m = vector.fill(vector.path().rect(b.x, b.y, b.width, b.height).transformed(to), vector.NonZero, area);
  m = if soft { m } else { hard(m) };
  let Run { out, w, h, clip, budget } = r;
  Run { out: out, w: w, h: h, clip: raster.narrowed(clip, m), budget: budget - m.width as i64 * (m.height as i64) }
}

// The path of the shape `name`, or the rectangle of an image.
function (l: Lengths) outline(name: string): Option[vector.Path] {
  if name == "image" { Some(vector.path().rect(l.x("x"), l.y("y"), l.x("width"), l.y("height"))) } else { l.shape(name) }
}

// The box of the element `n` and its content in the coordinates of its
// parent, and what is left of the work `budget`.
function (s: Source) extent(n: i32, look: Look, v: View, budget: i64): (Box, i64) {
  let around = Box { x: 0.0, y: 0.0, width: -1.0, height: -1.0 };
  if n < 0 || v.depth > DEPTH || budget < 0i64 {
    return (around, budget);
  }
  let left = budget - s.cost(n);
  let own_properties = s.properties(n);
  let next = look.with(own_properties, v.port);
  let l = Lengths { own_properties: own_properties, size: next.size, port: v.port };
  let to = transform_in(own_properties).then(v.to);
  let name = s.document.local(n);
  if let Some(p) = l.outline(name) {
    return (if p.verbs.len() == 0 { around } else { box_of(p.transformed(to)) }, left);
  }
  if name == "text" {
    let t = s.typed(n, next, l, left);
    return (moved_box(t.box(), to), t.budget);
  }
  let inside = View { ...v.deeper(n), to: to };
  if name == "use" {
    return s.extent(s.used_in(n, v), next, inside.moved(offset(l)), left);
  }
  if !["g", "a", "svg", "symbol"].contains(name) {
    return (around, left);
  }
  for e in s.document.elements(n) {
    let (one, rest) = s.extent(e, next, inside, left);
    around = joined(around, one);
    left = rest;
  }
  (around, left)
}

// The box of the box `b` after the transform `to`.
function moved_box(b: Box, to: vector.Matrix): Box {
  if b.width < 0.0 { b } else { box_of(vector.path().rect(b.x, b.y, b.width, b.height).transformed(to)) }
}

// The least box that has the two boxes. A box with a width below 0 has no
// point.
function joined(a: Box, b: Box): Box {
  if a.width < 0.0 {
    return b;
  }
  if b.width < 0.0 {
    return a;
  }
  let (x, y) = (a.x.min(b.x), a.y.min(b.y));
  Box { x: x, y: y, width: (a.x + a.width).max(b.x + b.width) - x, height: (a.y + a.height).max(b.y + b.height) - y }
}

// `r` with no paint, and with the pixels of `r`.
function (own r: Run) opened(): (u8[], Run) {
  let Run { out, w, h, clip, budget } = r;
  (out, Run { out: __alloc_u8(4 * w * h), w: w, h: h, clip: clip, budget: budget - (w * h) as i64 })
}

// `r` with its pixels over the pixels `below`. `values` has the part of
// each pixel that stays.
function (own r: Run) closed(own below: u8[], values: raster.Clip, alpha: i32): Run {
  let Run { out: top, w, h, clip, budget } = r;
  let box = raster.region_of(clip, w, h);
  Run { out: raster.layered(below, top, w, box, values, alpha), w: w, h: h, clip: clip, budget: budget - PIXEL * (box.width as i64) * (box.height as i64) }
}

// The value of the pixels of a layer as a mask, for each pixel of `box`:
// the alpha, or the luminance.
function values_of(layer: [u8], w: i32, box: vector.Region, alpha: bool): raster.Clip {
  let coverage = __alloc_u8(box.width * box.height);
  for row in 0..box.height {
    for col in 0..box.width {
      let i = 4 * ((box.top + row) * w + box.left + col);
      let light = 13933 * (layer[i] as i32) + 46871 * (layer[i + 1] as i32) + 4732 * (layer[i + 2] as i32) + 32768 >> 16;
      coverage = coverage.with(row * box.width + col, if alpha { layer[i + 3] } else { light as u8 });
    }
  }
  raster.Clip { all: false, mask: vector.Mask { left: box.left, top: box.top, width: box.width, height: box.height, coverage: coverage } }
}

// The values of the `mask` element `n` for an element with the box `box`,
// and `r` after the work. The run `r` keeps its pixels.
function (own r: Run) mask_values(s: Source, n: i32, box: Box, v: View): (raster.Clip, Run) {
  let own_properties = s.properties(n);
  let user = is_value(own_properties, "maskUnits", "userSpaceOnUse", false);
  let l = Lengths { own_properties: own_properties, size: 16.0, port: if user { v.port } else { Port { width: 1.0, height: 1.0 } } };
  let area = Box { x: l.at("x", l.port.width).unwrap_or(-0.1 * l.port.width), y: l.at("y", l.port.height).unwrap_or(-0.1 * l.port.height), width: l.at("width", l.port.width).unwrap_or(1.2 * l.port.width), height: l.at("height", l.port.height).unwrap_or(1.2 * l.port.height) };
  let units = is_value(own_properties, "maskContentUnits", "objectBoundingBox", false);
  let inside = v.moved(if units { unit_box(box) } else { vector.identity() }).deeper(n);
  let kept = r.clip;
  let (below, over) = r.boxed(area, if user { v.to } else { unit_box(box).then(v.to) }, true).opened();
  let (look, left) = s.look_over(n, v.port, over.budget);
  over = Run { ...over, budget: left }.contents(s, n, look.with(own_properties, v.port), inside);
  let Run { out: layer, w, h, clip, budget } = over;
  let values = values_of(layer, w, raster.region_of(clip, w, h), is_value(own_properties, "mask-type", "alpha", false));
  (values, Run { out: below, w: w, h: h, clip: kept, budget: budget })
}

// The samples of an image for `std/raster`.
function samples_of(i: Image): raster.Samples {
  let n = i.width * i.height;
  let data = __alloc_u8(3 * n);
  let alpha = __alloc_u8(n);
  let full = true;
  for k in 0..n {
    data = data.with(3 * k, i.rgba[4 * k]).with(3 * k + 1, i.rgba[4 * k + 1]).with(3 * k + 2, i.rgba[4 * k + 2]);
    alpha = alpha.with(k, i.rgba[4 * k + 3]);
    full = full && i.rgba[4 * k + 3] == 255u8;
  }
  raster.Samples { width: i.width, height: i.height, parts: 3, data: data, alpha: if full { [] } else { alpha }, smooth: true }
}

// `r` with the image of the `image` element `n`.
function (own r: Run) imaged(s: Source, n: i32, l: Lengths, v: View, alpha: f64): Run {
  let k = s.names.get(href(s.document, n)).unwrap_or(-1);
  if k < 0 {
    return r;
  }
  let i = s.images[k];
  if i.width <= 0 || i.height <= 0 || i.rgba.len() < 4 * i.width * i.height {
    return r;
  }
  let own_box = Box { x: 0.0, y: 0.0, width: i.width as f64, height: i.height as f64 };
  let (w, h) = (l.at("width", l.port.width), l.at("height", l.port.height));
  let wide = w.unwrap_or(h.unwrap_or(own_box.height) * own_box.width / own_box.height);
  let place = Box { x: l.x("x"), y: l.y("y"), width: wide, height: h.unwrap_or(wide * own_box.height / own_box.width) };
  if !(place.width > 0.0 && place.height > 0.0) {
    return r;
  }
  let aspect = value(l.own_properties, "preserveAspectRatio").unwrap_or("");
  let kept = r.clip;
  if aspect.contains("slice") {
    r = r.boxed(place, v.to, true);
  }
  // The first row of an image is at the side of the unit square where y
  // is 1.
  let square = vector.Matrix { a: own_box.width, b: 0.0, c: 0.0, d: 0.0 - own_box.height, e: 0.0, f: own_box.height };
  let to = square.then(fitted(own_box, place, aspect)).then(v.to);
  let Run { out: pixels, w: across, h: down, clip, budget } = r;
  let (out, m) = raster.image(pixels, across, down, clip, samples_of(i), to, raster.black(), level_of(alpha));
  let work = PIXEL * (m.width as i64) * (m.height as i64) + PIXEL * (i.width as i64) * (i.height as i64);
  Run { out: out, w: across, h: down, clip: kept, budget: budget - work }
}

// `r` with the elements in the element `n`. A `switch` element has only
// its first element.
function (own r: Run) contents(s: Source, n: i32, look: Look, v: View): Run {
  let one = s.document.has_local(n, "switch");
  for e in s.document.elements(n) {
    if one && s.document.has_local(e, "foreignObject") {
      continue;
    }
    r = r.drawn(s, e, look, v);
    if one || r.budget < 0i64 {
      return r;
    }
  }
  r
}

// `r` with the content of the element `n`, an `svg`, a `symbol` or a
// `marker`, in the box `b` of the view `v`. The clip of a marker has hard
// sides, thus a shape that ends at a side of the box keeps its edge.
function (own r: Run) framed(s: Source, n: i32, b: Box, look: Look, v: View): Run {
  if !(b.width > 0.0 && b.height > 0.0) {
    return r;
  }
  let d = s.document;
  let kept = r.clip;
  let own_properties = s.properties(n);
  let next = if is_value(own_properties, "overflow", "visible", false) { r } else { r.boxed(b, v.to, !d.has_local(n, "marker")) };
  let inside = if let Some(shape) = view_box(d.attribute(n, "viewBox").unwrap_or("")) {
    v.framed(shape, b, d.attribute(n, "preserveAspectRatio").unwrap_or(""))
  } else {
    View { ...v.moved(vector.translation(b.x, b.y)), port: Port { width: b.width, height: b.height } }
  };
  next.contents(s, n, look, inside).with_clip(kept)
}

// `r` with the element that the `use` element with the lengths `l`
// refers to.
function (own r: Run) reused(s: Source, n: i32, l: Lengths, look: Look, v: View): Run {
  let to = s.used_in(n, v);
  if to < 0 {
    return r;
  }
  let at = v.moved(offset(l));
  if !s.document.has_local(to, "symbol") && !s.document.has_local(to, "svg") {
    return r.drawn(s, to, look, at);
  }
  let own_properties = s.properties(to);
  let inner = Lengths { own_properties: own_properties, size: l.size, port: l.port };
  let width = l.at("width", l.port.width).unwrap_or(inner.at("width", l.port.width).unwrap_or(l.port.width));
  let height = l.at("height", l.port.height).unwrap_or(inner.at("height", l.port.height).unwrap_or(l.port.height));
  r.framed(s, to, Box { x: 0.0, y: 0.0, width: width, height: height }, look.with(own_properties, l.port), at.holding(to))
}

// The element that a paint works on: its number, its name, its lengths
// and its look.
struct Subject { node: i32, name: string, lengths: Lengths, look: Look }

// `r` with the subject `e`, without its clip, its mask and its opacity.
// `alpha` is the opacity of a shape or of an image that has no layer.
function (own r: Run) inside(s: Source, e: Subject, p: Option[vector.Path], v: View, alpha: f64): Run {
  let l = e.lengths;
  if let Some(shape) = p {
    if !e.look.seen {
      return r;
    }
    let box = box_of(shape);
    let done = r.filled(s, shape, box, e.look, v, alpha).stroked(s, shape, box, e.look, v, alpha);
    return if e.has_marks() { done.marked(s, e, shape, box, v) } else { done };
  }
  match e.name {
    "image" => if e.look.seen { r.imaged(s, e.node, l, v, alpha) } else { r },
    "text" => r.written(s, e, v),
    "marker" => r.framed(s, e.node, l.marker_box(), e.look, v),
    "use" => {
      let (box, left) = if is_server(e.look.fill) || is_server(e.look.stroke) { s.box_in(e, None, e.look, v, r.budget) } else { (NO_BOX, r.budget) };
      Run { ...r, budget: left }.reused(s, e.node, l, e.look, v.around_with(e.look, box).deeper(e.node))
    },
    "svg" => r.framed(s, e.node, Box { x: l.x("x"), y: l.y("y"), width: l.at("width", v.port.width).unwrap_or(v.port.width), height: l.at("height", v.port.height).unwrap_or(v.port.height) }, e.look, v.deeper(e.node)),
    _ => r.contents(s, e.node, e.look, v.deeper(e.node)),
  }
}

// `r` with the text of the subject `e`. A gradient goes over the box of
// all the text.
function (own r: Run) written(s: Source, e: Subject, v: View): Run {
  let t = s.typed(e.node, e.look, e.lengths, r.budget);
  let box = t.box();
  r = Run { ...r, budget: t.budget };
  for one in t.pieces {
    r = r.filled(s, one.path, box, one.look, v, 1.0).stroked(s, one.path, box, one.look, v, 1.0);
  }
  r
}

// The elements that the module paints and that are not shapes.
const HOLDERS: string[] = ["g", "a", "svg", "use", "image", "switch", "text"];

// The box of `e` in its own coordinates, for the units
// `objectBoundingBox`.
function (s: Source) box_in(e: Subject, p: Option[vector.Path], look: Look, v: View, budget: i64): (Box, i64) {
  if let Some(shape) = p {
    return (box_of(shape), budget);
  }
  let Some(back) = transform_in(e.lengths.own_properties).inverse() else {
    return (NO_BOX, budget);
  };
  let (b, left) = s.extent(e.node, look, View { ...v, to: back }, budget);
  (Box { ...b, width: b.width.max(0.0), height: b.height.max(0.0) }, left)
}

// Does the opacity of `e` need a layer? A shape with only a fill or only
// a stroke and an image can use the opacity directly.
function (e: Subject) is_layer(opacity: f64, shape: bool): bool {
  if opacity >= 1.0 || e.name == "image" {
    return false;
  }
  !shape || !is_nothing(e.look.fill) && !is_nothing(e.look.stroke) || e.has_marks()
}

function is_server(p: Paint): bool {
  if let Server(_, _) = p { true } else { false }
}

function is_nothing(p: Paint): bool {
  match p {
    Nothing => true,
    _ => false,
  }
}

// `r` with the element `n` of the view `v`, whose parent has the look
// `look`.
function (own r: Run) drawn(s: Source, n: i32, look: Look, v: View): Run {
  let name = s.document.local(n);
  if v.depth > DEPTH || r.budget < 0i64 {
    return r;
  }
  r = r.spent(s.cost(n));
  let own_properties = s.properties(n);
  if is_value(own_properties, "display", "none", false) {
    return r;
  }
  let next = look.with(own_properties, v.port);
  let l = Lengths { own_properties: own_properties, size: next.size, port: v.port };
  let shape = l.shape(name);
  if shape.is_none() && !HOLDERS.contains(name) {
    return r;
  }
  let e = Subject { node: n, name: name, lengths: l, look: next };
  r.effected(s, e, shape, look, v.moved(transform_in(own_properties)))
}

// `r` with the subject `e`, its clip, its mask and its opacity.
function (own r: Run) effected(s: Source, e: Subject, p: Option[vector.Path], look: Look, v: View): Run {
  let own_properties = e.lengths.own_properties;
  let opacity = opacity_of(own_properties, "opacity", 1.0);
  let has_clip = reference(value(own_properties, "clip-path").unwrap_or("")).is_some();
  let mask = if let Some((id, _)) = reference(value(own_properties, "mask").unwrap_or("")) { s.ids.get(id).unwrap_or(-1) } else { -1 };
  let has_mask = mask >= 0 && s.document.has_local(mask, "mask");
  if has_mask && v.within.contains(mask) {
    return r;
  }
  let layer = has_mask || e.is_layer(opacity, p.is_some());
  if !has_clip && !layer {
    return r.inside(s, e, p, v, opacity);
  }
  let kept = r.clip;
  let (box, left) = if has_clip || has_mask { s.box_in(e, p, look, v, r.budget) } else { (NO_BOX, r.budget) };
  r = Run { ...r, budget: left };
  r = r.referred(s, own_properties, box, v);
  if !layer {
    return r.inside(s, e, p, v, opacity).with_clip(kept);
  }
  let values = raster.no_clip();
  if has_mask {
    let (found, after) = r.mask_values(s, mask, box, v.deeper(e.node));
    values = found;
    let Run { out, w, h, clip, budget } = after;
    r = Run { out: out, w: w, h: h, clip: raster.within(clip, raster.region_of(found, w, h)), budget: budget };
  }
  let (below, over) = r.opened();
  over.inside(s, e, p, v, 1.0).closed(below, values, level_of(opacity)).with_clip(kept)
}

// The picture of the drawing with `width` by `height` pixels. `images`
// has the images of `sources`. An image that is not there gives no
// pixels. A picture with no pixels, or with more than `MAX_PIXELS`, has
// the width 0.
pub function (g: Drawing) render(width: i32, height: i32, images: Image[]): Picture {
  if width <= 0 || height <= 0 || width as i64 * (height as i64) > MAX_PIXELS as i64 {
    return Picture { width: 0, height: 0, rgba: [] };
  }
  let names: Map[string, i32] = map_new(images.len() + 1);
  for k in 0..images.len() {
    names = names.insert(images[k].source, k);
  }
  let s = Source { ...g.source, images: images, names: names };
  let (w, h) = (width as f64, height as f64);
  let r = Run { out: __alloc_u8(4 * width * height), w: width, h: height, clip: raster.no_clip(), budget: WORK };
  let shape = view_box(s.document.attribute(g.node, "viewBox").unwrap_or(""));
  let view = if let Some(b) = shape {
    let to = fitted(b, Box { x: 0.0, y: 0.0, width: w, height: h }, s.document.attribute(g.node, "preserveAspectRatio").unwrap_or(""));
    View { to: to, port: Port { width: b.width, height: b.height }, depth: 0, within: [g.node], open: [], around: [] }
  } else {
    View { to: vector.scaling(w / g.width, h / g.height), port: Port { width: g.width, height: g.height }, depth: 0, within: [g.node], open: [], around: [] }
  };
  let own_properties = s.properties(g.node);
  let (over, left) = s.look_over(g.node, view.port, r.budget);
  let look = over.with(own_properties, view.port);
  let done = Run { ...r, budget: left }.contents(s, g.node, look, view);
  Picture { width: width, height: height, rgba: done.out }
}
```
