# The picture of a PDF page

This module paints a page of a PDF file into pixels. `std/pdf/read` opens the file and gives the pages, and `std/vector` gives the coverage of each path.

## Model

The content of a page is a list of *operations*. Some operations make a *path* of lines and curves. A paint operation then fills the path, or it strokes the path with a pen, and the path ends. The other operations change the *graphics state*: the transform, the colours, the pen and the clip.

`page(d, p, scale)` gives a `Picture` of the crop box of the page. `scale` is the number of pixels for one unit of the page. One unit is 1/72 of an inch. The picture has four bytes for each pixel: red, green, blue and alpha. The page is white before the content paints it, and each pixel has the alpha 255.

The module follows the content from its start to its end. A paint operation changes the pixels at once, so the picture is the only large memory of the module.

This module paints paths. It does not paint text, images, shadings or patterns: #21520 has those parts.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- The picture has `ceil(width * scale)` by `ceil(height * scale)` pixels for the width and the height of the crop box. A page with a rotation of 90 or 270 has the two sizes the other way. `page` gives an error for a picture with no pixels or with more than `MAX_PIXELS` pixels. It also gives an error for a scale that is not a number above 0.
- `page` gives an error when a content stream of the page does not decode.
- The colour spaces are `DeviceGray`, `DeviceRGB` and `DeviceCMYK`, and the spaces that the module reads as one of them: `CalGray`, `CalRGB` and `ICCBased` with 1, 3 or 4 numbers. An `Indexed` space with one of those bases gives the colours of its table. The module does not change the colours for the profile of a space.
- A CMYK colour has the red `1 - min(1, c + k)`, and the green and the blue the same way from `m` and `y`.
- A fill or a stroke with a colour of a `Pattern` space paints nothing. A colour of each other space that the module does not read is black.
- A pen with the width 0 paints a line that is one pixel wide.
- The alpha of a fill is the `ca` of the graphics state, and the alpha of a stroke is its `CA`. A paint goes over the pixels below it with that alpha. The module does not read the blend mode and the soft mask of a graphics state.
- A clip is the coverage of its path in each pixel. The coverage of two clips is the product of the two.
- The module paints the content of a form that the content paints, and of the forms in that form, 16 deep at most. It does not paint a form that is in itself. A form clips to its `BBox`.
- An operator with fewer operands than it needs does nothing. An operator with more operands than it needs uses the last of them.
- `q` saves 256 graphics states at most. A form does not take off a state that the content before it saved.
- The module stops at the end of a budget of work for each page. The budget is the limit of the document, which is `read.LIMIT` unless the options of `read.open_with` gave a different limit. The picture then has the paints before that point.
- The bytes of the content and of each form use the budget. Each paint and each clip uses 1 for each 16 pixels of the rectangle of its mask. Each `Do` uses 1024. Each read of an indirect object uses the cost that `std/pdf/read` gives for it, which is the count of its bytes. A read of a named resource also uses the count of the entries of its dictionary.
- Each edge of the pieces of a stroke uses 16 of the budget, and a stroke makes only the edges that the budget has. Thus a stroke can lose its dashes, or all its pixels, near the end of the budget. A stroke also uses 1 for each length of its pattern of dashes.

## Executable example

```fern test name=std-pdf-render-example
import "std/pdf/read";
import "std/pdf/render";
import "std/result";
import "std/option";

function main(): i32 {
  // A red square of 4 by 4 units in the lower left corner of a page of 8
  // by 8 units.
  let content = "1 0 0 rg 0 0 4 4 re f";
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n"
    + "3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 8 8] /Contents 4 0 R >>\nendobj\n"
    + "4 0 obj\n<< /Length " + content.len().to_string() + " >>\nstream\n" + content + "\nendstream\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let Some(p) = d.page(0) else { return 2; };
  let Ok(picture) = render.page(d, p, 2.0) else { return 3; };
  if (picture.width != 16 || picture.height != 16) {
    return 4;
  }
  // The first pixel of the top row is white, and the first pixel of the
  // last row is red.
  let last = 4 * 16 * 15;
  if (picture.rgba[0] != 255u8 || picture.rgba[1] != 255u8 || picture.rgba[2] != 255u8) {
    return 5;
  }
  return if (picture.rgba[last] == 255u8 && picture.rgba[last + 1] == 0u8 && picture.rgba[last + 3] == 255u8) { 0 } else { 6 };
}
```

## Module assembly

```fern
<<*>>=
// This module paints the pages of PDF files into pixels.
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/read";
import "std/result";
import "std/vector";

<<pictures>>

<<colours>>

<<the graphics state>>

<<paths>>

<<paints>>

<<content>>

<<pub function page>>
```

### Pictures

A paint has a mask from `std/vector`, a colour and an alpha. `painted` puts the colour over each pixel of the mask. The part of the colour in a pixel is the product of three numbers: the coverage of the mask, the coverage of the clip and the alpha.

A *clip* is all the pixels of the picture, or a mask. Each paint asks `std/vector` for the pixels in the rectangle of the clip only. Thus each pixel of a paint has a place in the mask of the clip.

```fern
<<pictures>>=
// The pixels of a page. Each pixel has four bytes: its red, its green, its
// blue and its alpha. The rows go down from the top of the page.
pub struct Picture { width: i32, height: i32, rgba: u8[] }

// The most pixels of a picture.
pub const MAX_PIXELS: i32 = 16777216;

// A colour with three levels from 0 to 255. A paint with a colour whose
// `none` is true changes no pixel.
struct Color { r: i32, g: i32, b: i32, none: boolean }

// The pixels that a paint can change. `all` is true for each pixel of the
// picture. If not, `mask` has the part of each pixel that a paint can
// change, and a paint changes no pixel outside the mask.
struct Clip { all: boolean, mask: vector.Mask }

// The rectangle of the clip `c` in a picture of `w` by `h` pixels.
function region_of(c: Clip, w: i32, h: i32): vector.Region {
  if (c.all) {
    return vector.Region { left: 0, top: 0, width: w, height: h };
  }
  return vector.Region { left: c.mask.left, top: c.mask.top, width: c.mask.width, height: c.mask.height };
}

// The coverage of the clip `c` at the pixel (x, y) of its rectangle.
@inline
function clip_at(c: Clip, x: i32, y: i32): i32 {
  if (c.all) {
    return 255;
  }
  return c.mask.coverage[(y - c.mask.top) * c.mask.width + x - c.mask.left] as i32;
}

// The level `over` on the level `under`, with the alpha `a` from 0 to 255.
@inline
function mixed(under: u8, over: i32, a: i32): u8 {
  return ((under as i32 * (255 - a) + over * a + 127) / 255) as u8;
}

// `out` with the colour `c` over the pixel whose bytes start at `i`.
@inline
function over(own out: u8[], i: i32, c: Color, a: i32): u8[] {
  let (r, g, b) = (mixed(out[i], c.r, a), mixed(out[i + 1], c.g, a), mixed(out[i + 2], c.b, a));
  return out.with(i, r).with(i + 1, g).with(i + 2, b);
}

// `out` with the colour `c` over the pixels of the mask `m`, which is in
// the rectangle of `clip`. The picture has `w` pixels in a row, and
// `alpha` is from 0 to 255.
function painted(own out: u8[], w: i32, m: vector.Mask, clip: Clip, c: Color, alpha: i32): u8[] {
  for row in 0..m.height {
    let y = m.top + row;
    for col in 0..m.width {
      let cover = m.coverage[row * m.width + col] as i32;
      if (cover != 0) {
        let x = m.left + col;
        let a = (cover * clip_at(clip, x, y) * alpha + 32512) / 65025;
        out = over(out, 4 * (y * w + x), c, a);
      }
    }
  }
  return out;
}

// The clip `c` with only the part of each pixel that is also in the mask
// `m`. The mask is in the rectangle of `c`.
function narrowed(c: Clip, m: vector.Mask): Clip {
  if (c.all) {
    return Clip { all: false, mask: m };
  }
  let coverage = m.coverage;
  for row in 0..m.height {
    for col in 0..m.width {
      let i = row * m.width + col;
      let both = (coverage[i] as i32 * clip_at(c, m.left + col, m.top + row) + 127) / 255;
      coverage = coverage.with(i, both as u8);
    }
  }
  return Clip { all: false, mask: vector.Mask { left: m.left, top: m.top, width: m.width, height: m.height, coverage: coverage } };
}
```

### Colours

A *space* tells how many numbers a colour has, and what they are. The module keeps the kind of the space. An `Indexed` space also keeps its table, and the kind of the space of the table.

```fern
<<colours>>=
const UNKNOWN: i32 = 0;

const GRAY: i32 = 1;

const RGB: i32 = 3;

const CMYK: i32 = 4;

const INDEXED: i32 = 5;

const PATTERN: i32 = 6;

// A colour space. `base` and `table` are for the kind `INDEXED`: the kind
// of the space of the table, and the numbers of its colours as bytes.
struct Space { kind: i32, base: i32, table: u8[] }

@inline
function plain(kind: i32): Space {
  return Space { kind: kind, base: UNKNOWN, table: [] };
}

// The level from 0 to 255 of a number from 0 to 1.
function level(x: f64): i32 {
  if (!(x > 0.0)) {
    return 0;
  }
  if (x >= 1.0) {
    return 255;
  }
  return (x * 255.0 + 0.5) as i32;
}

@inline
function black(): Color {
  return Color { r: 0, g: 0, b: 0, none: false };
}

// The number `k` of `n`, or 0.
@inline
function part(n: f64[], k: i32): f64 {
  return if (k < n.len()) { n[k] } else { 0.0 };
}

// The level of one ink of a CMYK colour with the black `k`.
@inline
function ink(c: f64, k: f64): i32 {
  let both = c + k;
  return 255 - level(both);
}

// The colour of the numbers `n` in a space of the kind `kind`.
function device(kind: i32, n: f64[]): Color {
  if (kind == GRAY) {
    let v = level(part(n, 0));
    return Color { r: v, g: v, b: v, none: false };
  }
  if (kind == RGB) {
    return Color { r: level(part(n, 0)), g: level(part(n, 1)), b: level(part(n, 2)), none: false };
  }
  if (kind == CMYK) {
    let k = part(n, 3);
    return Color { r: ink(part(n, 0), k), g: ink(part(n, 1), k), b: ink(part(n, 2), k), none: false };
  }
  return Color { r: 0, g: 0, b: 0, none: kind == PATTERN };
}

// The colour of the index `i` of the table of `s`.
function indexed(s: Space, i: i32): Color {
  let size = s.base;
  let at = i.max(0) * size;
  if (size < 1 || at + size > s.table.len()) {
    return black();
  }
  let n: f64[] = [];
  for k in 0..size {
    n = n.append(s.table[at + k] as f64 / 255.0);
  }
  return device(s.base, n);
}

// The colour of the numbers `n` in the space `s`.
function color_in(s: Space, n: f64[]): Color {
  if (s.kind != INDEXED) {
    return device(s.kind, n);
  }
  let i = part(n, 0);
  return indexed(s, if (i >= 0.0 && i < 256.0) { i as i32 } else { 0 });
}

// The colour that a space has before the content sets one.
function first_in(s: Space): Color {
  if (s.kind == CMYK) {
    return black();
  }
  return color_in(s, []);
}

function name_of(o: pdf.Object): string {
  if let pdf.Name(name) = o {
    return name;
  }
  return "";
}

function real(o: pdf.Object): f64 {
  if let pdf.Int(n) = o {
    return n as f64;
  }
  if let pdf.Real(x) = o {
    return x;
  }
  return 0.0;
}

// The space of the family `name`, for a family that needs no more data.
function family(name: string): Space {
  if (name == "DeviceGray" || name == "G" || name == "CalGray") {
    return plain(GRAY);
  }
  if (name == "DeviceRGB" || name == "RGB" || name == "CalRGB") {
    return plain(RGB);
  }
  if (name == "DeviceCMYK" || name == "CMYK") {
    return plain(CMYK);
  }
  return plain(if (name == "Pattern") { PATTERN } else { UNKNOWN });
}

// The space of an `ICCBased` profile stream, from its count of numbers,
// and the cost of the read.
function profiled(d: read.Document, stream: pdf.Object): (Space, i64) {
  let (count, cost) = d.get_with_cost(stream, "N");
  let n = real(count) as i32;
  return (plain(if (n == GRAY || n == RGB || n == CMYK) { n } else { UNKNOWN }), cost);
}

// The bytes of the table of an `Indexed` space, which is a string or a
// stream, and the cost of the read.
function table_of(d: read.Document, o: pdf.Object): (u8[], i64) {
  if let pdf.Text(bytes) = o {
    return (bytes, 0i64);
  }
  let pdf.Ref(number) = o else {
    return ([], 0i64);
  };
  let (object, cost) = d.object_with_cost(number);
  if let pdf.Text(bytes) = object {
    return (bytes, cost);
  }
  let (stream, more) = d.stream_with_cost(number, 1024);
  if let Ok(data) = stream {
    return (if (data.codec == "") { data.bytes } else { [] }, cost + more);
  }
  return ([], cost + more);
}

// The space of the array `items` of an `Indexed` space, and the cost of
// the read.
function tabled(d: read.Document, items: [pdf.Object]): (Space, i64) {
  let (base, cost) = space_in(d, items[1], 1);
  if (base.kind != GRAY && base.kind != RGB && base.kind != CMYK) {
    return (plain(UNKNOWN), cost);
  }
  let (table, more) = table_of(d, items[3]);
  let most = 256 * base.kind;
  return (Space { kind: INDEXED, base: base.kind, table: if (table.len() > most) { table.truncate(most) } else { table } }, cost + more);
}

// The space of the object `o`, and the cost of the read. The object is a
// name, or an array whose first item is the family. `depth` is 1 for the
// base of an `Indexed` space, which cannot be an `Indexed` space.
function space_in(d: read.Document, o: pdf.Object, depth: i32): (Space, i64) {
  let (value, cost) = d.resolved_with_cost(o);
  if let pdf.Name(name) = value {
    return (family(name), cost);
  }
  let pdf.List(items) = value else {
    return (plain(UNKNOWN), cost);
  };
  if (items.len() == 0) {
    return (plain(UNKNOWN), cost);
  }
  let (first, more) = d.resolved_with_cost(items[0]);
  let name = name_of(first);
  let inner = (plain(UNKNOWN), 0i64);
  if (name == "ICCBased" && items.len() > 1) {
    inner = profiled(d, items[1]);
  } else if ((name == "Indexed" || name == "I") && items.len() > 3 && depth == 0) {
    inner = tabled(d, items);
  } else {
    inner = (family(name), 0i64);
  }
  return (inner.0, cost + more + inner.1);
}

// The space that the content names `name`, with the `ColorSpace` part
// `spaces` of the resources, and the cost of the read.
function space_named(d: read.Document, spaces: pdf.Object, name: string): (Space, i64) {
  let known = family(name);
  if (known.kind != UNKNOWN) {
    return (known, 0i64);
  }
  let (s, cost) = space_in(d, read.get(spaces, name), 0);
  return (s, cost + read.entry_count(spaces));
}
```

### The graphics state

```fern
<<the graphics state>>=
// What `q` saves and `Q` gives back. `matrix` takes the units of the
// content to pixels. The two alphas are from 0 to 255.
struct Graphics {
  matrix: vector.Matrix,
  fill: Color,
  stroke: Color,
  fill_space: Space,
  stroke_space: Space,
  fill_alpha: i32,
  stroke_alpha: i32,
  pen: vector.Pen,
  clip: Clip,
}

function cap_of(n: f64): vector.Cap {
  if (n == 1.0) {
    return vector.RoundCap;
  }
  return if (n == 2.0) { vector.SquareCap } else { vector.Butt };
}

function join_of(n: f64): vector.Join {
  if (n == 1.0) {
    return vector.RoundJoin;
  }
  return if (n == 2.0) { vector.Bevel } else { vector.Miter };
}

// The numbers of the array `o`, or an empty array, and the cost of the
// read.
function numbers_of(d: read.Document, o: pdf.Object): (f64[], i64) {
  let out: f64[] = [];
  let (value, cost) = d.resolved_with_cost(o);
  if let pdf.List(items) = value {
    cost += items.len() as i64;
    for item in items {
      let (number, more) = d.resolved_within(item, cost);
      out = out.append(real(number));
      cost += more;
    }
  }
  return (out, cost);
}

// `g` with the pattern of dashes `dashes` and the phase `phase`.
function (g: Graphics) dashed(dashes: f64[], phase: f64): Graphics {
  return Graphics { ...g, pen: vector.Pen { ...g.pen, dashes: dashes, phase: phase } };
}

// `g` with the key `key` of a graphics state dictionary, which has the
// number `n`.
function (g: Graphics) with_number(key: string, n: f64): Graphics {
  if (key == "LW") {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, width: n } };
  }
  if (key == "LC") {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, cap: cap_of(n) } };
  }
  if (key == "LJ") {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, join: join_of(n) } };
  }
  if (key == "ML") {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, miter_limit: n } };
  }
  if (key == "CA") {
    return Graphics { ...g, stroke_alpha: level(n) };
  }
  if (key == "ca") {
    return Graphics { ...g, fill_alpha: level(n) };
  }
  return g;
}

// `g` with the key `key` of a graphics state dictionary, which has the
// value `value`, and the cost of the read.
function (g: Graphics) with_entry(d: read.Document, key: string, value: pdf.Object): (Graphics, i64) {
  if (key == "D") {
    if let pdf.List(items) = value {
      if (items.len() == 2) {
        let (dashes, cost) = numbers_of(d, items[0]);
        let (phase, more) = d.resolved_with_cost(items[1]);
        return (g.dashed(dashes, real(phase)), cost + more);
      }
    }
    return (g, 0i64);
  }
  return (g.with_number(key, real(value)), 0i64);
}

// The keys of a graphics state dictionary that the module reads.
const STATE_KEYS: string[] = ["LW", "LC", "LJ", "ML", "CA", "ca", "D"];

// `g` with each key of the graphics state dictionary `dict` that the
// module reads, and the cost of the read.
function (g: Graphics) with_state(d: read.Document, dict: pdf.Object): (Graphics, i64) {
  let pdf.Dict(entries) = dict else {
    return (g, 0i64);
  };
  let out = g;
  let cost = entries.len() as i64;
  for e in entries {
    if (cost <= d.limit as i64 && STATE_KEYS.contains(e.key)) {
      let (value, read_cost) = d.resolved_with_cost(e.value);
      let (next, more) = out.with_entry(d, e.key, value);
      out = next;
      cost += read_cost + more;
    }
  }
  return (out, cost);
}

// The pen of `g` for a stroke. A pen with the width 0 gets the width of
// one pixel.
function (g: Graphics) nib(): vector.Pen {
  if (g.pen.width != 0.0) {
    return g.pen;
  }
  let m = g.matrix;
  let area = (m.a * m.d - m.b * m.c).abs();
  return vector.Pen { ...g.pen, width: if (area > 0.0) { 1.0 / area.sqrt() } else { 0.0 } };
}
```

### Paths

The path operations give their points in the units of the content. The module keeps the path in those units, because a stroke needs the pen and the path in the same units. `v` and `h` need the current point and the first point of the subpath, so a *trace* keeps the two.

`W` and `W*` do not change the clip at once. The clip changes after the next paint operation, with the path of that operation. `clip` keeps the rule until then.

```fern
<<paths>>=
// The path of the content before a paint operation. (x, y) is the current
// point, and (sx, sy) is the first point of the subpath. `clip` is 0, or
// 1 for a `W` and 2 for a `W*` that waits for the paint operation.
struct Trace { path: vector.Path, x: f64, y: f64, sx: f64, sy: f64, clip: i32 }

function no_trace(): Trace {
  return Trace { path: vector.path(), x: 0.0, y: 0.0, sx: 0.0, sy: 0.0, clip: 0 };
}

// The operand `k` of `op` as a real number, or 0.
function operand(op: read.Operation, k: i32): f64 {
  return if (k < op.operands.len()) { real(op.operands[k]) } else { 0.0 };
}

// `t` with a cubic curve to (x, y).
function (own t: Trace) curved(ax: f64, ay: f64, bx: f64, by: f64, x: f64, y: f64): Trace {
  let Trace { path, x: _, y: _, sx, sy, clip } = t;
  return Trace { path: path.cubic_to(ax, ay, bx, by, x, y), x: x, y: y, sx: sx, sy: sy, clip: clip };
}

// `t` after a path operation that is not a curve.
function (own t: Trace) lined(op: read.Operation): Trace {
  let Trace { path, x, y, sx, sy, clip } = t;
  let (px, py) = (operand(op, 0), operand(op, 1));
  if (op.operator == "m") {
    return Trace { path: path.move_to(px, py), x: px, y: py, sx: px, sy: py, clip: clip };
  }
  if (op.operator == "l") {
    return Trace { path: path.line_to(px, py), x: px, y: py, sx: sx, sy: sy, clip: clip };
  }
  if (op.operator == "re") {
    return Trace { path: path.rect(px, py, operand(op, 2), operand(op, 3)), x: px, y: py, sx: px, sy: py, clip: clip };
  }
  if (op.operator == "h") {
    return Trace { path: path.close(), x: sx, y: sy, sx: sx, sy: sy, clip: clip };
  }
  return Trace { path: path, x: x, y: y, sx: sx, sy: sy, clip: clip };
}

// `t` after the path operation `op`.
function (own t: Trace) traced(op: read.Operation): Trace {
  let (a, b, c, d) = (operand(op, 0), operand(op, 1), operand(op, 2), operand(op, 3));
  if (op.operator == "c") {
    return t.curved(a, b, c, d, operand(op, 4), operand(op, 5));
  }
  if (op.operator == "v") {
    let (x, y) = (t.x, t.y);
    return t.curved(x, y, a, b, c, d);
  }
  if (op.operator == "y") {
    return t.curved(a, b, c, d, c, d);
  }
  return t.lined(op);
}
```

### Paints

A *run* is the state of the module while it paints one page. `paint` gives the pixels of a mask their colour, and it takes the cost of the mask from the budget. The cost is in proportion to the rectangle of the mask, because `painted` looks at each pixel of that rectangle.

```fern
<<paints>>=
// The parts of the resources that the content names.
struct Scope { resources: pdf.Object, objects: pdf.Object, spaces: pdf.Object, states: pdf.Object }

// The scope of the resources `resources`, and the cost of the read.
function scope_of(d: read.Document, resources: pdf.Object): (Scope, i64) {
  let (objects, first) = d.get_with_cost(resources, "XObject");
  let (spaces, second) = d.get_with_cost(resources, "ColorSpace");
  let (states, third) = d.get_with_cost(resources, "ExtGState");
  return (Scope { resources: resources, objects: objects, spaces: spaces, states: states }, first + second + third);
}

// The state of the module while it paints the content of one page.
struct Run {
  out: u8[],
  w: i32,
  h: i32,
  g: Graphics,
  // The graphics states that `q` saved: the first `depth` of `saved`. `Q`
  // does not take off the first `floor` of them.
  saved: Graphics[],
  depth: i32,
  floor: i32,
  trace: Trace,
  scope: Scope,
  // The forms that the module is in.
  forms: i32[],
  budget: i64,
}

// The part of the budget that the mask `m` uses: 1 for each 16 pixels of
// its rectangle, and 1 more.
@inline
function cost_of(m: vector.Mask): i64 {
  return m.width as i64 * (m.height as i64) / 16i64 + 1i64;
}

// The part of the budget that each edge of a stroke uses.
const EDGE: i64 = 16i64;

// The trace of `r`, and `r` with no path.
function (own r: Run) taken(): (Trace, Run) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget } = r;
  return (trace, Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: no_trace(), scope: scope, forms: forms, budget: budget });
}

// `r` with the colour `c` over the pixels of the mask `m`.
function (own r: Run) paint(m: vector.Mask, c: Color, alpha: i32): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget } = r;
  let cost = cost_of(m);
  let next = painted(out, w, m, g.clip, c, alpha);
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost };
}

// `r` after a fill of `path` with the rule `rule`.
function (own r: Run) filled(path: vector.Path, rule: vector.Rule): Run {
  if (r.g.fill.none || r.g.fill_alpha == 0) {
    return r;
  }
  let m = vector.fill(path.transformed(r.g.matrix), rule, region_of(r.g.clip, r.w, r.h));
  let (c, alpha) = (r.g.fill, r.g.fill_alpha);
  return r.paint(m, c, alpha);
}

// `r` after a stroke of `path`.
function (own r: Run) stroked(path: vector.Path): Run {
  if (r.g.stroke.none || r.g.stroke_alpha == 0) {
    return r;
  }
  let most = if (r.budget / EDGE < vector.MAX_EDGES as i64) { (r.budget / EDGE) as i32 } else { vector.MAX_EDGES };
  let (m, made) = vector.stroke_with(path, r.g.nib(), r.g.matrix, region_of(r.g.clip, r.w, r.h), most);
  let (c, alpha) = (r.g.stroke, r.g.stroke_alpha);
  let spent = Run { ...r, budget: r.budget - made as i64 * EDGE - r.g.pen.dashes.len() as i64 };
  return spent.paint(m, c, alpha);
}

// `r` with a clip that has only the pixels in `path`, whose points are
// pixels.
function (own r: Run) clipped(path: vector.Path, rule: vector.Rule): Run {
  let m = vector.fill(path, rule, region_of(r.g.clip, r.w, r.h));
  let cost = cost_of(m);
  let g = Graphics { ...r.g, clip: narrowed(r.g.clip, m) };
  return Run { ...r, g: g, budget: r.budget - cost };
}

// The rule of a paint operator: 1 for a fill, 2 for a fill with the
// even-odd rule, and 0 for no fill.
function fill_of(name: string): i32 {
  if (name == "f" || name == "F" || name == "B" || name == "b") {
    return 1;
  }
  return if (name == "f*" || name == "B*" || name == "b*") { 2 } else { 0 };
}

function strokes(name: string): boolean {
  return name == "S" || name == "s" || name == "B" || name == "B*" || name == "b" || name == "b*";
}

function closes(name: string): boolean {
  return name == "s" || name == "b" || name == "b*";
}

@inline
function rule_of(n: i32): vector.Rule {
  return if (n == 2) { vector.EvenOdd } else { vector.NonZero };
}

// `r` after the paint operator `name`, which ends the path.
function (own r: Run) shown(name: string): Run {
  let (trace, rest) = r.taken();
  let Trace { path: open, x: _, y: _, sx: _, sy: _, clip } = trace;
  let path = if (closes(name)) { open.close() } else { open };
  let rule = fill_of(name);
  r = rest;
  if (rule != 0) {
    r = r.filled(path, rule_of(rule));
  }
  if (strokes(name)) {
    r = r.stroked(path);
  }
  if (clip != 0) {
    let m = r.g.matrix;
    r = r.clipped(path.transformed(m), rule_of(clip));
  }
  return r;
}
```

### Content

`interpreted` reads the operations of a content stream. The first byte of an operator tells which part of the module has the operator, and each part then looks at the full name.

A form is a content stream with its own resources. `formed` paints a form with the graphics state of the content that paints it, and then gives that state back. The form cannot change the saved states of that content.

```fern
<<content>>=
// The most graphics states that `q` saves.
const SAVED: i32 = 256;

// The most forms in a form.
const FORMS: i32 = 16;

// The part of the budget that each `Do` uses, with the size of its
// object.
const PAINT: i64 = 1024i64;

// The numbers of the operands of `op`, and true when an operand is a
// name.
function numbers(op: read.Operation): (f64[], boolean) {
  let out: f64[] = [];
  let named = false;
  for o in op.operands {
    if let pdf.Name(_) = o {
      named = true;
    } else {
      out = out.append(real(o));
    }
  }
  return (out, named);
}

// `g` with the fill colour or the stroke colour `c` in the space `s`.
function (g: Graphics) colored(stroke: boolean, s: Space, c: Color): Graphics {
  if (stroke) {
    return Graphics { ...g, stroke_space: s, stroke: c };
  }
  return Graphics { ...g, fill_space: s, fill: c };
}

// The operators that set the numbers of a colour in the current space.
const NUMBERS: string[] = ["sc", "scn", "SC", "SCN"];

// The kind of the space that a colour operator names, or `UNKNOWN`.
function kind_of(name: string): i32 {
  if (name == "g" || name == "G") {
    return GRAY;
  }
  if (name == "rg" || name == "RG") {
    return RGB;
  }
  return if (name == "k" || name == "K") { CMYK } else { UNKNOWN };
}

// `r` after the colour operator `op`. An operator with a capital letter
// first sets the colour of a stroke.
function (own r: Run) tinted(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  let stroke = name.as_bytes()[0] < 97u8;
  let (n, named) = numbers(op);
  let kind = kind_of(name);
  if (kind != UNKNOWN) {
    return Run { ...r, g: r.g.colored(stroke, plain(kind), device(kind, n)) };
  }
  if (name == "cs" || name == "CS") {
    let (s, cost) = space_named(d, r.scope.spaces, name_of(op.operands[0]));
    return Run { ...r, g: r.g.colored(stroke, s, first_in(s)), budget: r.budget - cost };
  }
  if (NUMBERS.contains(name)) {
    let s = if (stroke) { r.g.stroke_space } else { r.g.fill_space };
    let c = if (named) { Color { r: 0, g: 0, b: 0, none: true } } else { color_in(s, n) };
    return Run { ...r, g: r.g.colored(stroke, s, c) };
  }
  return r;
}

// The matrix of the six numbers `n`, or the unit matrix.
function matrix_of(n: f64[]): vector.Matrix {
  if (n.len() != 6) {
    return vector.identity();
  }
  return vector.Matrix { a: n[0], b: n[1], c: n[2], d: n[3], e: n[4], f: n[5] };
}

// The resources of the form `dict`, or `otherwise` for a form with none,
// and the cost of the read.
function resources_of(d: read.Document, dict: pdf.Object, otherwise: pdf.Object): (pdf.Object, i64) {
  let (inside, cost) = d.get_with_cost(dict, "Resources");
  if let pdf.Dict(_) = inside {
    return (inside, cost);
  }
  return (otherwise, cost);
}

// The path of the rectangle of the four numbers `n`, or `None` for a
// different count.
function box_of(n: f64[]): Option[vector.Path] {
  if (n.len() != 4) {
    return None;
  }
  return Some(vector.path().rect(n[0], n[1], n[2] - n[0], n[3] - n[1]));
}

// The matrix, the resources and the box of the form `dict`, and the cost
// of the read.
struct Form { matrix: vector.Matrix, scope: Scope, box: Option[vector.Path], cost: i64 }

function form_of(d: read.Document, dict: pdf.Object, outer: pdf.Object): Form {
  let (matrix, first) = d.get_with_cost(dict, "Matrix");
  let (six, second) = numbers_of(d, matrix);
  let (box, third) = d.get_with_cost(dict, "BBox");
  let (four, fourth) = numbers_of(d, box);
  let (resources, fifth) = resources_of(d, dict, outer);
  let (scope, sixth) = scope_of(d, resources);
  return Form { matrix: matrix_of(six), scope: scope, box: box_of(four), cost: first + second + third + fourth + fifth + sixth };
}

// `r` after the content of the form `number`, which has the dictionary
// `dict`. An object that is not a stream paints nothing.
function (own r: Run) formed(d: read.Document, number: i32, dict: pdf.Object): Run {
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - cost };
  let Ok(data) = stream else {
    return spent;
  };
  if (data.codec != "") {
    return spent;
  }
  let (g, trace, outer, depth, floor) = (spent.g, spent.trace, spent.scope, spent.depth, spent.floor);
  let form = form_of(d, dict, outer.resources);
  let m = form.matrix.then(g.matrix);
  let forms = spent.forms.append(number);
  let start = Run { ...spent, g: Graphics { ...g, matrix: m }, floor: depth, trace: no_trace(), scope: form.scope, forms: forms, budget: spent.budget - form.cost };
  if let Some(box) = form.box {
    start = start.clipped(box.transformed(m), vector.NonZero);
  }
  let done = interpreted(d, start, data.bytes);
  let before: i32[] = [];
  return Run { ...done, g: g, depth: depth, floor: floor, trace: trace, scope: outer, forms: before.concat(done.forms[0:done.forms.len() - 1]) };
}

// `r` after `Do` paints the external object `name`.
function (own r: Run) painted_object(d: read.Document, name: string): Run {
  let pdf.Ref(number) = read.get(r.scope.objects, name) else {
    return Run { ...r, budget: r.budget - read.entry_count(r.scope.objects) };
  };
  let (dict, cost) = d.object_with_cost(number);
  let spent = Run { ...r, budget: r.budget - PAINT - read.entry_count(r.scope.objects) - cost };
  if (name_of(read.get(dict, "Subtype")) != "Form" || spent.forms.len() >= FORMS) {
    return spent;
  }
  for inside in spent.forms {
    if (inside == number) {
      return spent;
    }
  }
  return spent.formed(d, number, dict);
}

// `r` with its graphics state saved.
function (own r: Run) kept(): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget } = r;
  let more = if (depth < saved.len()) { saved.with(depth, g) } else { saved.append(g) };
  return Run { out: out, w: w, h: h, g: g, saved: more, depth: depth + 1, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget };
}

// `r` after an operator of the pen.
function (own r: Run) penned(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  let n = operand(op, 0);
  let pen = r.g.pen;
  if (name == "w") {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, width: n } } };
  }
  if (name == "J") {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, cap: cap_of(n) } } };
  }
  if (name == "j") {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, join: join_of(n) } } };
  }
  if (name == "M") {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, miter_limit: n } } };
  }
  if (name == "d") {
    let (dashes, cost) = numbers_of(d, op.operands[0]);
    return Run { ...r, g: r.g.dashed(dashes, operand(op, 1)), budget: r.budget - cost };
  }
  return r;
}

// `r` after an operator of the graphics state.
function (own r: Run) drawn(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (name == "q" && r.depth < SAVED) {
    return r.kept();
  }
  if (name == "Q" && r.depth > r.floor) {
    return Run { ...r, g: r.saved[r.depth - 1], depth: r.depth - 1 };
  }
  if (name == "cm") {
    let m = vector.Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, g: Graphics { ...r.g, matrix: m.then(r.g.matrix) } };
  }
  if (name == "gs") {
    let (dict, cost) = d.get_with_cost(r.scope.states, name_of(op.operands[0]));
    let (g, more) = r.g.with_state(d, dict);
    return Run { ...r, g: g, budget: r.budget - cost - more };
  }
  if (name == "Do") {
    return r.painted_object(d, name_of(op.operands[0]));
  }
  return r.penned(d, op);
}

// Whether `name` is an operator that makes a path.
function makes_path(name: string): boolean {
  return name == "m" || name == "l" || name == "c" || name == "v" || name == "y" || name == "h" || name == "re";
}

// Whether `name` is an operator that ends a path.
function ends_path(name: string): boolean {
  return name == "n" || fill_of(name) != 0 || strokes(name);
}

// Whether `name` is an operator that sets a colour.
function sets_color(name: string): boolean {
  return kind_of(name) != UNKNOWN || name == "cs" || name == "CS" || NUMBERS.contains(name);
}

// The operators that need six operands, and those that need four, three,
// two and one.
const SIX: string[] = ["c", "cm"];

const FOUR: string[] = ["re", "v", "y", "k", "K"];

const THREE: string[] = ["rg", "RG"];

const TWO: string[] = ["m", "l", "d"];

const ONE: string[] = ["w", "J", "j", "M", "g", "G", "gs", "Do", "cs", "CS", "sc", "scn", "SC", "SCN"];

// The count of the operands that the operator `name` needs.
function needs(name: string): i32 {
  if (SIX.contains(name)) {
    return 6;
  }
  if (FOUR.contains(name)) {
    return 4;
  }
  if (THREE.contains(name)) {
    return 3;
  }
  if (TWO.contains(name)) {
    return 2;
  }
  return if (ONE.contains(name)) { 1 } else { 0 };
}

// `op` with only the last operands that its operator needs. The
// operators that set the numbers of a colour use each operand.
function trimmed(op: read.Operation): read.Operation {
  let need = needs(op.operator);
  let extra = op.operands.len() - need;
  if (extra <= 0 || NUMBERS.contains(op.operator)) {
    return op;
  }
  let kept: pdf.Object[] = [];
  return read.Operation { operator: op.operator, operands: kept.concat(op.operands[extra:op.operands.len()]), next: op.next };
}

// `r` after the operation `before`.
function (own r: Run) done(d: read.Document, before: read.Operation): Run {
  let op = trimmed(before);
  let name = op.operator;
  if (op.operands.len() < needs(name)) {
    return r;
  }
  if (makes_path(name)) {
    let (trace, rest) = r.taken();
    return Run { ...rest, trace: trace.traced(op) };
  }
  if (ends_path(name)) {
    return r.shown(name);
  }
  if (name == "W" || name == "W*") {
    return Run { ...r, trace: Trace { ...r.trace, clip: if (name == "W") { 1 } else { 2 } } };
  }
  if (sets_color(name)) {
    return r.tinted(d, op);
  }
  return r.drawn(d, op);
}

// `r` after the content `content`.
function interpreted(d: read.Document, own r: Run, content: [u8]): Run {
  r = Run { ...r, budget: r.budget - content.len() as i64 };
  let at = 0;
  while (r.budget >= 0i64) {
    let Some(op) = read.operation_at(content, at) else {
      break;
    };
    at = op.next;
    r = r.done(d, op);
  }
  return r;
}
```

### `page`

The *view* of a page is the size of the picture, and the transform from the units of the page to its pixels. The y of a page goes up, and the rows of a picture go down. A rotation of the page turns the picture to the right by that angle.

```fern
<<pub function page>>=
// The transform from the units of a page to pixels, and the size of the
// picture.
struct View { matrix: vector.Matrix, width: i32, height: i32 }

// The count of the pixels for the length `length`, or 0 for a count that
// is not from 1 to `MAX_PIXELS`.
function pixels_of(length: f64): i32 {
  let n = (length - 0.000001).ceil();
  return if (n >= 1.0 && n <= MAX_PIXELS as f64) { n as i32 } else { 0 };
}

// The matrix of the crop box `b` at the scale `s`, for the rotation
// `turn` in quarters of a circle.
function turned(b: read.Box, s: f64, turn: i32): vector.Matrix {
  let (left, right) = (b.left.min(b.right), b.left.max(b.right));
  let (bottom, top) = (b.bottom.min(b.top), b.bottom.max(b.top));
  if (turn == 1) {
    return vector.Matrix { a: 0.0, b: s, c: s, d: 0.0, e: 0.0 - bottom * s, f: 0.0 - left * s };
  }
  if (turn == 2) {
    return vector.Matrix { a: 0.0 - s, b: 0.0, c: 0.0, d: s, e: right * s, f: 0.0 - bottom * s };
  }
  if (turn == 3) {
    return vector.Matrix { a: 0.0, b: 0.0 - s, c: 0.0 - s, d: 0.0, e: top * s, f: right * s };
  }
  return vector.Matrix { a: s, b: 0.0, c: 0.0, d: 0.0 - s, e: 0.0 - left * s, f: top * s };
}

// The view of the page `p` at the scale `scale`, or `None` for a picture
// that the module cannot make.
function view_of(p: read.Page, scale: f64): Option[View] {
  if (!(scale > 0.0) || !scale.is_finite()) {
    return None;
  }
  let turn = (p.rotate / 90 % 4 + 4) % 4;
  let across = (p.crop.right - p.crop.left).abs() * scale;
  let up = (p.crop.top - p.crop.bottom).abs() * scale;
  let (w, h) = if (turn % 2 == 1) { (pixels_of(up), pixels_of(across)) } else { (pixels_of(across), pixels_of(up)) };
  if (w == 0 || h == 0 || w as i64 * (h as i64) > MAX_PIXELS as i64) {
    return None;
  }
  return Some(View { matrix: turned(p.crop, scale, turn), width: w, height: h });
}

// A picture of `w` by `h` white pixels.
function white(w: i32, h: i32): u8[] {
  let out = __alloc_u8(4 * w * h);
  for i in 0..4 * w * h {
    out = out.with(i, 255u8);
  }
  return out;
}

// The graphics state at the start of a page whose view has the matrix
// `m`.
function first_state(m: vector.Matrix): Graphics {
  return Graphics {
    matrix: m,
    fill: black(),
    stroke: black(),
    fill_space: plain(GRAY),
    stroke_space: plain(GRAY),
    fill_alpha: 255,
    stroke_alpha: 255,
    pen: vector.pen(1.0),
    clip: Clip { all: true, mask: vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] } },
  };
}

// The picture of the page `p` of `d`, with `scale` pixels for each unit
// of the page.
pub function page(d: read.Document, p: read.Page, scale: f64): Result[Picture, read.ReadError] {
  let content = d.contents(p)?;
  let Some(view) = view_of(p, scale) else {
    return Err(read.ReadError { offset: 0, reason: "the picture of the page has no size that the module can make", password: false });
  };
  let (scope, cost) = scope_of(d, p.resources);
  let start = Run {
    out: white(view.width, view.height),
    w: view.width,
    h: view.height,
    g: first_state(view.matrix),
    saved: [],
    depth: 0,
    floor: 0,
    trace: no_trace(),
    scope: scope,
    forms: [],
    budget: d.limit as i64 - cost,
  };
  let done = interpreted(d, start, content);
  return Ok(Picture { width: view.width, height: view.height, rgba: done.out });
}
```

