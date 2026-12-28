# The picture of a PDF page

This module paints a page of a PDF file into pixels. `std/pdf/read` opens the file and gives the pages, and `std/vector` gives the coverage of each path. `std/pdf/font` reads the fonts, and `std/truetype` gives the outline of each glyph.

## Model

The content of a page is a list of *operations*. Some operations make a *path* of lines and curves. A paint operation then fills the path, or it strokes the path with a pen, and the path ends. The other operations change the *graphics state*: the transform, the colours, the pen and the clip.

`page(d, p, scale)` gives a `Picture` of the crop box of the page. `scale` is the number of pixels for one unit of the page. One unit is 1/72 of an inch. The picture has four bytes for each pixel: red, green, blue and alpha. The page is white before the content paints it, and each pixel has the alpha 255.

The module follows the content from its start to its end. A paint operation changes the pixels at once, so the picture is the only large memory of the module.

`page_with(d, p, scale, known)` also gives the fonts that the module read, with the masks of the glyphs that it painted. A caller gives them back for the next page. The module then does not read a font again, and it does not fill the outline of a glyph again.

This module paints paths and text. It paints the text of a font whose program has TrueType outlines or CFF outlines. It does not paint the text of each other font, and it does not paint images, shadings or patterns: #21520 has those parts.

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
- The module paints the text of a font with a `FontFile2` stream or a `FontFile3` stream. The first stream is a font program with TrueType outlines. The second stream is a CFF font program, or a font with tables and CFF outlines. Text of each other font paints nothing, and the widths of that font still move the text after it. The hints of a font program have no effect.
- A simple font with TrueType outlines and the `Nonsymbolic` flag finds a glyph from the character of a code. So does one with the encoding `WinAnsiEncoding` or `MacRomanEncoding`. It uses the Unicode map of its program, or the Macintosh map of a program with no Unicode map. The module does not find a glyph from its name in the `post` table.
- Each other simple font with TrueType outlines finds a glyph from the code. It uses the symbol map of its program first, then the Macintosh map, then the Unicode map. A program with no map has the code as the number of the glyph.
- A simple font with CFF outlines finds a glyph from the name that its `Differences` array gives to a code. A name with no glyph has the glyph of a name with the same code point. A code with no name has the glyph of its character when the font names a base encoding: `WinAnsiEncoding`, `MacRomanEncoding` or `StandardEncoding`. In each other font, such a code has the glyph that the encoding of the program gives to it.
- A composite font paints text only when its encoding is `Identity-H` or `Identity-V`. The glyph of a code is the entry of the code in the `CIDToGIDMap` stream. A font with no such stream has the code as the number of the glyph. A CID-keyed CFF program has the character identifier of each glyph, and the module does not read a `CIDToGIDMap` stream for it.
- A code with no glyph paints nothing, and the glyph 0 paints nothing.
- A vertical font has the usual metrics only. Each glyph moves the text down by the font size. The origin of a glyph is at the middle of its width, and 0.88 of the font size above its baseline.
- The text render modes 0, 1 and 2 fill the glyphs, stroke them, or do the two. The mode 3 paints nothing. The modes from 4 do the same, and `ET` then adds the glyphs of the text object to the clip. A text object with no such glyph does not change the clip.
- The module *stamps* upright text that a fill paints with no alpha, when the em of the font is 64 pixels at most. It paints each glyph from a mask that it keeps. The origin of such a glyph goes to the nearest 1/8 of a pixel across and the nearest 1/4 of a pixel down.
- A glyph with an outline more than 128 pixels from its origin has no mask. The module fills its outline.
- The fonts of a document keep the masks of 32 sizes at most. One size keeps 2048 masks and 1048576 bytes of masks at most.
- The glyphs of one string of each other text are one path with the non-zero rule. Thus a paint does not go two times over the pixels where two glyphs of a string overlap.
- An operator with fewer operands than it needs does nothing. An operator with more operands than it needs uses the last of them.
- `q` saves 256 graphics states at most. A form does not take off a state that the content before it saved.
- The module stops at the end of a budget of work for each page. The budget is the limit of the document, which is `read.LIMIT` unless the options of `read.open_with` gave a different limit. The picture then has the paints before that point.
- The bytes of the content and of each form use the budget. Each paint and each clip uses 1 for each 16 pixels of the rectangle of its mask. Each `Do` uses 1024. Each read of an indirect object uses the cost that `std/pdf/read` gives for it, which is the count of its bytes. A read of a named resource also uses the count of the entries of its dictionary.
- Each glyph of a string uses 1 of the budget, and 16 more for each verb of its outline. A glyph that the module stamps uses 1, and 1 more for each 16 pixels of its mask. It uses 16 for each verb of its outline only when the module makes its mask. The read of a font uses the cost that `std/pdf/font` gives for it, and the cost of the read of its font program. A simple font with a program also uses 4096.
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
import "core/map";
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/font";
import "std/pdf/read";
import "std/result";
import "std/truetype";
import "std/vector";

<<pictures>>

<<colours>>

<<the graphics state>>

<<paths>>

<<fonts>>

<<glyph masks>>

<<paints>>

<<text>>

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
  if (a == 255) {
    return out.with(i, c.r as u8).with(i + 1, c.g as u8).with(i + 2, c.b as u8);
  }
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
  let n = read.real(count) as i32;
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
  let name = read.name_of(first);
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
// The text state. `face` is the index of the font in the fonts of the
// module, and `scale` is the horizontal scale. `mode` is the text render
// mode.
struct Style { face: i32, size: f64, spacing: f64, word: f64, scale: f64, leading: f64, rise: f64, mode: i32 }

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
  style: Style,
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
      let (number, more) = d.resolved_with_cost(item);
      out = out.append(read.real(number));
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
        return (g.dashed(dashes, read.real(phase)), cost + more);
      }
    }
    return (g, 0i64);
  }
  return (g.with_number(key, read.real(value)), 0i64);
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
    if (STATE_KEYS.contains(e.key)) {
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
  return if (k < op.operands.len()) { read.real(op.operands[k]) } else { 0.0 };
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

### Fonts

`std/pdf/font` reads the dictionary of a font: the lengths of its codes and the widths of its glyphs. A `Face` adds the font program, which has the outline of each glyph.

A simple font finds the glyph of a code in one of two ways. A font with the `Nonsymbolic` flag, or with the encoding `WinAnsiEncoding` or `MacRomanEncoding`, uses the character that its encoding gives to the code. Each other font uses the code directly, in the symbol map of its program first.

A code of a composite font is a character identifier. The `CIDToGIDMap` stream of the font has two bytes for the glyph of each identifier.

```fern
<<fonts>>=
// A font of a document: what its dictionary gives, and its font program.
// `glyphs` has the glyph of each code of a simple font. `map` has the
// bytes of the `CIDToGIDMap` stream of a composite font.
struct Face { font: font.Font, program: Option[truetype.Font], glyphs: i32[], map: u8[] }

// The fonts of a document that the module read: the object number of
// each, and the font. The first font is for text with no font. `strikes`
// has the masks of the glyphs of the fonts, and `turn` is the count of
// the strikes that took the place of a strike.
pub struct Fonts { numbers: i32[], faces: Face[], strikes: Strike[], turn: i32 }

// The fonts of no document.
pub function fonts(): Fonts {
  return Fonts { numbers: [-1], faces: [no_program(font.plain())], strikes: [], turn: 0 };
}

// The font `f` with no font program. Its text paints nothing.
function no_program(own f: font.Font): Face {
  return Face { font: f, program: None, glyphs: [], map: [] };
}

// The part of the budget that the search for the glyphs of a simple font
// uses.
const GLYPHS: i64 = 4096i64;

// The object number of the stream of the font program of `descriptor`,
// or -1: a `FontFile2` stream, or else a `FontFile3` stream.
function program_number(descriptor: pdf.Object): i32 {
  if let pdf.Ref(number) = read.get(descriptor, "FontFile2") {
    return number;
  }
  if let pdf.Ref(number) = read.get(descriptor, "FontFile3") {
    return number;
  }
  return -1;
}

// The font of the bytes of a font program. A program that starts as a
// font with tables is such a font, and each other program is a CFF font
// program.
function parsed_program(bytes: u8[]): Option[truetype.Font] {
  if (bytes.len() < 4) {
    return None;
  }
  let tag = bytes[0] as i32 << 24 | bytes[1] as i32 << 16 | bytes[2] as i32 << 8 | bytes[3] as i32;
  if (tag == 0x00010000 || tag == 0x4f54544f || tag == 0x74727565) {
    return truetype.parse_program(bytes);
  }
  return truetype.parse_cff(bytes);
}

// The font program of the font descriptor `descriptor`, and the cost of
// the read.
function program_of(d: read.Document, descriptor: pdf.Object): (Option[truetype.Font], i64) {
  let search = read.entry_count(descriptor);
  let number = program_number(descriptor);
  if (number < 0) {
    return (None, search);
  }
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    if (data.codec == "") {
      return (parsed_program(data.bytes), search + cost);
    }
  }
  return (None, search + cost);
}

// The character maps of a font program: a Unicode map, a Macintosh map
// and a symbol map.
struct Maps { unicode: boolean, mac: boolean, symbol: boolean }

// The glyph of the code `code` in the symbol map of `p`, or 0. The codes
// of such a map start at F000, at F100, at F200 or at 0.
function symbol_glyph(p: truetype.Font, code: i32): i32 {
  for start in [0xf000, 0xf100, 0xf200, 0] {
    let g = p.glyph_in(3, 0, start + code);
    if (g != 0) {
      return g;
    }
  }
  return 0;
}

// The glyph of the code `code`, whose encoding gives the value `point`.
function named_glyph(p: truetype.Font, maps: Maps, code: i32, point: i32): i32 {
  if (point <= 0 || point == font.UNKNOWN) {
    return 0;
  }
  if (maps.unicode) {
    return p.glyph(point);
  }
  if (maps.mac) {
    let mac = font.mac_code(point);
    return if (mac == 0) { 0 } else { p.glyph_in(1, 0, mac) };
  }
  return if (maps.symbol) { symbol_glyph(p, code) } else { 0 };
}

// The glyph of the code `code` of a font that uses its codes directly.
function coded_glyph(p: truetype.Font, maps: Maps, code: i32): i32 {
  if (maps.symbol) {
    return symbol_glyph(p, code);
  }
  if (maps.mac) {
    return p.glyph_in(1, 0, code);
  }
  if (maps.unicode) {
    return p.glyph(code);
  }
  return if (code < p.glyphs) { code } else { 0 };
}

// The glyph of each code of the simple font `f` in its program `p`.
// `named` tells if the font uses the characters of its encoding.
function glyphs_of(p: truetype.Font, f: font.Font, named: boolean): i32[] {
  let maps = Maps { unicode: p.cmap >= 0, mac: p.has_map(1, 0), symbol: p.has_map(3, 0) };
  let out: i32[] = [];
  for code in 0..256 {
    out = out.append(if (named) { named_glyph(p, maps, code, f.encoded[code]) } else { coded_glyph(p, maps, code) });
  }
  return out;
}

// The glyphs of a CFF program by their names, and by the code points of
// their names.
struct Named { names: Map[string, i32], points: Map[i32, i32] }

// `points` with the glyph `g` for the code point of the name `name`. A
// name with a suffix, such as "A.small", is not the glyph of a code
// point. The first glyph of a code point stays.
function with_point(own points: Map[i32, i32], name: string, g: i32): Map[i32, i32] {
  let point = if (name.contains(".")) { font.UNKNOWN } else { font.name_point(name) };
  if (point == font.UNKNOWN || points.contains(point)) {
    return points;
  }
  return points.insert(point, g);
}

// The glyphs of the CFF program `p` by name. The first glyph with a name
// has that name.
function named_of(p: truetype.Font): Named {
  let names: Map[string, i32] = Map { };
  let points: Map[i32, i32] = Map { };
  let ids = p.cff_charset();
  for g in 1..ids.len() {
    let name = p.cff_string(ids[g]);
    if (name != "" && !names.contains(name)) {
      names = names.insert(name, g);
      points = with_point(points, name, g);
    }
  }
  return Named { names: names, points: points };
}

// The glyph of `n` with the name `name`, or else with a name for the
// same code point, or 0.
function (n: Named) glyph(name: string): i32 {
  if let Some(g) = n.names.get(name) {
    return g;
  }
  return n.points.get(font.name_point(name)).unwrap_or(0);
}

// The glyph of each code of the simple font `f` in its CFF program `p`.
// A code with a name in the `Differences` array of the font has the glyph
// of that name. In a font with a base encoding, each other code has the
// glyph of its character. In a font with no base encoding, it has the
// glyph that the encoding of the program gives to it.
function cff_glyphs_of(p: truetype.Font, f: font.Font): i32[] {
  let named = named_of(p);
  let built = p.cff_encoding();
  let out: i32[] = [];
  for code in 0..256 {
    let g = 0;
    if (f.names[code] != "") {
      g = named.glyph(f.names[code]);
    } else if (f.based) {
      g = named.points.get(f.encoded[code]).unwrap_or(0);
    } else if (code < built.len()) {
      g = built[code];
    }
    out = out.append(g);
  }
  return out;
}

// The glyph of each character identifier of the CID-keyed CFF program
// `p`, in two bytes, as a `CIDToGIDMap` stream has them.
function cid_map(p: truetype.Font): u8[] {
  let ids = p.cff_charset();
  let most = 0;
  for id in ids {
    most = most.max(id.min(65535));
  }
  let out = __alloc_u8(2 * most + 2);
  for g in 1..ids.len() {
    let id = ids[g];
    if (id > 0 && id <= most) {
      out = out.with(2 * id, (g >> 8) as u8).with(2 * id + 1, (g & 255) as u8);
    }
  }
  return out;
}

// Whether the simple font `dict` uses the characters of its encoding to
// find its glyphs, and the cost of the read.
function is_named(d: read.Document, dict: pdf.Object, descriptor: pdf.Object): (boolean, i64) {
  let (flags, first) = d.get_with_cost(descriptor, "Flags");
  let (encoding, second) = d.get_with_cost(dict, "Encoding");
  let name = read.name_of(encoding);
  return ((read.int_of(flags, 0) & 32) != 0 || name == "WinAnsiEncoding" || name == "MacRomanEncoding", first + second);
}

// The bytes of the `CIDToGIDMap` stream of the font `below`, and the cost
// of the read. A font with no such stream has no bytes.
function map_of(d: read.Document, below: pdf.Object): (u8[], i64) {
  let search = read.entry_count(below);
  let pdf.Ref(number) = read.get(below, "CIDToGIDMap") else {
    return ([], search);
  };
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    return (data.bytes, search + cost);
  }
  return ([], search + cost);
}

// The composite font `f` of the dictionary `dict` with its program, and
// `budget` less the cost of the read.
function composite_face(d: read.Document, dict: pdf.Object, own f: font.Font, budget: i64): (Face, i64) {
  let (below, first) = font.below_of(d, dict);
  let (descriptor, second) = d.get_with_cost(below, "FontDescriptor");
  let (program, third) = program_of(d, descriptor);
  if let Some(p) = program {
    if (p.cff_is_cid()) {
      return (Face { font: f, program: program, glyphs: [], map: cid_map(p) }, budget - first - second - third);
    }
  }
  let (map, fourth) = map_of(d, below);
  return (Face { font: f, program: program, glyphs: [], map: map }, budget - first - second - third - fourth);
}

// The font of the dictionary `dict`, and `budget` less the cost of the
// read. A font that the budget does not have has no program.
function face_of(d: read.Document, dict: pdf.Object, budget: i64): (Face, i64) {
  let (f, left) = font.font_of(d, dict, budget);
  if (left < 0i64) {
    return (no_program(f), left);
  }
  if (f.composite) {
    return composite_face(d, dict, f, left);
  }
  let (descriptor, first) = d.get_with_cost(dict, "FontDescriptor");
  let (program, second) = program_of(d, descriptor);
  let Some(p) = program else {
    return (no_program(f), left - first - second);
  };
  if (p.cff.top >= 0) {
    let glyphs = cff_glyphs_of(p, f);
    return (Face { font: f, program: Some(p), glyphs: glyphs, map: [] }, left - first - second - GLYPHS);
  }
  let (named, third) = is_named(d, dict, descriptor);
  let glyphs = glyphs_of(p, f, named);
  return (Face { font: f, program: Some(p), glyphs: glyphs, map: [] }, left - first - second - third - GLYPHS);
}

// The glyph of the code `code` in `c`, or 0 for a code with no glyph.
function (c: Face) glyph(code: i64): i32 {
  if (code < 0i64 || code > 65535i64) {
    return 0;
  }
  let k = code as i32;
  if (!c.font.composite) {
    return if (k < c.glyphs.len()) { c.glyphs[k] } else { 0 };
  }
  if (!c.font.identity) {
    return 0;
  }
  if (c.map.len() == 0) {
    return k;
  }
  return if (2 * k + 1 < c.map.len()) { c.map[2 * k] as i32 << 8 | c.map[2 * k + 1] as i32 } else { 0 };
}
```

### Glyph masks

Most text is upright and small, and a page shows each glyph of a font many times. The module keeps the mask of such a glyph. A later paint of the glyph copies the mask into the picture, which is much less work than a fill of its outline. The masks of a font at one size are a *strike*, and the fonts of a document have 32 strikes at most.

The module takes a strike out of the fonts while an operator shows its strings, and puts it back after. Thus a new mask does not copy the strike.

The origin of a glyph is at some part of a pixel. The module moves the origin to the nearest 1/8 of a pixel across and the nearest 1/4 of a pixel down. A strike has one mask of a glyph for each such place.

A strike finds a mask with a hash table. The table has two times the entries that a strike can have masks, so a search always finds an empty entry.

```fern
<<glyph masks>>=
// The places of the origin of a glyph in a pixel: across, and down.
const ACROSS: i32 = 8;

const DOWN: i32 = 4;

// The most pixels from the origin of a glyph to a side of its mask.
const REACH: i32 = 128;

// The most pixels of the em of a font whose glyphs have masks.
const LARGEST: f64 = 64.0;

// The count of the entries of the hash table of a strike, the most masks
// of a strike, and the most bytes of those masks.
const SLOTS: i32 = 4096;

const MASKS: i32 = 2048;

const BYTES: i32 = 1048576;

// The most strikes of the fonts of a document.
const STRIKES: i32 = 32;

// The masks of the glyphs of the font `face` at one size. `a` and `d`
// are the scales from the units of the font program to pixels. An entry
// of `slots` is 0, or 1 more than an index in `keys` and `masks`. A key
// has the glyph and the place of its origin in a pixel. The place of a
// mask is from the pixel of the origin.
struct Strike { face: i32, a: f64, d: f64, slots: i32[], keys: i32[], masks: vector.Mask[], bytes: i32 }

// A strike with no mask.
function strike(face: i32, a: f64, d: f64): Strike {
  return Strike { face: face, a: a, d: d, slots: [], keys: [], masks: [], bytes: 0 };
}

@inline
function slot_of(key: i32): i32 {
  return key * 73 + (key >> 5) * 151 & SLOTS - 1;
}

// The index of the mask of `key` in `s`, or -1.
function (s: Strike) find(key: i32): i32 {
  if (s.slots.len() == 0) {
    return -1;
  }
  let at = slot_of(key);
  for probe in 0..SLOTS {
    let k = s.slots[at];
    if (k == 0) {
      return -1;
    }
    if (s.keys[k - 1] == key) {
      return k - 1;
    }
    at = at + 1 & SLOTS - 1;
  }
  return -1;
}

// `s` with the mask `m` for `key`, as its last mask. A strike with no
// more room starts again with no mask.
function (own s: Strike) with_mask(key: i32, m: vector.Mask): Strike {
  let Strike { face, a, d, slots, keys, masks, bytes } = s;
  let size = m.coverage.len();
  if (slots.len() == 0 || keys.len() >= MASKS || bytes + size > BYTES) {
    slots = __alloc_i32(SLOTS);
    keys = [];
    masks = [];
    bytes = 0;
  }
  let at = slot_of(key);
  while (slots[at] != 0) {
    at = at + 1 & SLOTS - 1;
  }
  return Strike { face: face, a: a, d: d, slots: slots.with(at, keys.len() + 1), keys: keys.append(key), masks: masks.append(m), bytes: bytes + size };
}

// The index of the strike of the font `face` with the scales `a` and
// `d` in `strikes`, or -1.
function strike_at(strikes: [Strike], face: i32, a: f64, d: f64): i32 {
  for k in 0..strikes.len() {
    if (strikes[k].face == face && strikes[k].a == a && strikes[k].d == d) {
      return k;
    }
  }
  return -1;
}

// The strike `fresh` and `known` with no mask in its place, with the
// index of that place. The strike takes the place of the strike at `k`
// that has its font and its scales. For `k` below 0, it is a new strike,
// or it takes the place of the oldest strike.
function lent_strike(own known: Fonts, k: i32, fresh: Strike): (Strike, Fonts, i32) {
  let Fonts { numbers, faces, strikes, turn } = known;
  let none = strike(fresh.face, fresh.a, fresh.d);
  if (k >= 0) {
    let found = strikes[k];
    return (found, Fonts { numbers: numbers, faces: faces, strikes: strikes.with(k, none), turn: turn }, k);
  }
  if (strikes.len() < STRIKES) {
    let at = strikes.len();
    return (fresh, Fonts { numbers: numbers, faces: faces, strikes: strikes.append(none), turn: turn }, at);
  }
  let at = turn % STRIKES;
  return (fresh, Fonts { numbers: numbers, faces: faces, strikes: strikes.with(at, none), turn: turn + 1 }, at);
}

// The mask of the glyph `g` of `p` in a strike with the scales `a` and
// `d`. The origin of the glyph is at the place (px, py) of a pixel. A
// glyph that is more than `REACH` pixels from its origin gives `None`.
// Also the part of the budget that the outline uses.
function glyph_mask(p: truetype.Font, g: i32, a: f64, d: f64, px: i32, py: i32): (Option[vector.Mask], i64) {
  let outline = p.path(g);
  let cost = outline.verbs.len() as i64 * EDGE;
  let placed = outline.transformed(vector.Matrix { a: a, b: 0.0, c: 0.0, d: d, e: px as f64 / (ACROSS as f64), f: py as f64 / (DOWN as f64) });
  let Some(b) = placed.bounds() else {
    return (Some(vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] }), cost);
  };
  let reach = REACH as f64;
  if (b.left >= -reach && b.top >= -reach && b.right <= reach && b.bottom <= reach) {
    let m = vector.fill(placed, vector.NonZero, vector.Region { left: -REACH, top: -REACH, width: 2 * REACH, height: 2 * REACH });
    return (Some(m), cost);
  }
  return (None, cost);
}

// `out` with the colour `c` over the pixels of the mask `m`, moved by
// (x, y). A paint changes only the pixels in `within`, which is the
// rectangle of `clip`. The picture has `w` pixels in a row.
function stamped(own out: u8[], w: i32, m: vector.Mask, x: i32, y: i32, within: vector.Region, clip: Clip, c: Color): u8[] {
  let left = m.left + x;
  let top = m.top + y;
  let last_row = (within.top + within.height - top).min(m.height);
  let last_col = (within.left + within.width - left).min(m.width);
  for row in (within.top - top).max(0)..last_row {
    for col in (within.left - left).max(0)..last_col {
      let cover = m.coverage[row * m.width + col] as i32;
      if (cover != 0) {
        let a = (cover * clip_at(clip, left + col, top + row) + 127) / 255;
        out = over(out, 4 * ((top + row) * w + left + col), c, a);
      }
    }
  }
  return out;
}

// The pixel of the place `q`, which is a count of `parts` of a pixel, and
// the part of that pixel.
@inline
function split(q: i32, parts: i32): (i32, i32) {
  let part = (q % parts + parts) % parts;
  return ((q - part) / parts, part);
}
```

### Paints

A *run* is the state of the module while it paints one page. `paint` gives the pixels of a mask their colour, and it takes the cost of the mask from the budget. The cost is in proportion to the rectangle of the mask, because `painted` looks at each pixel of that rectangle.

```fern
<<paints>>=
// The parts of the resources that the content names.
struct Scope { resources: pdf.Object, objects: pdf.Object, spaces: pdf.Object, states: pdf.Object, fonts: pdf.Object }

// The scope of the resources `resources`, and the cost of the read.
function scope_of(d: read.Document, resources: pdf.Object): (Scope, i64) {
  let (objects, first) = d.get_with_cost(resources, "XObject");
  let (spaces, second) = d.get_with_cost(resources, "ColorSpace");
  let (states, third) = d.get_with_cost(resources, "ExtGState");
  let (fonts, fourth) = d.get_with_cost(resources, "Font");
  return (Scope { resources: resources, objects: objects, spaces: spaces, states: states, fonts: fonts }, first + second + third + fourth);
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
  // The text matrix, and the text matrix at the start of the line.
  text: vector.Matrix,
  line: vector.Matrix,
  // The glyphs of a text object that go into the clip at its end. Their
  // points are pixels.
  letters: vector.Path,
  known: Fonts,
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
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known } = r;
  return (trace, Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: no_trace(), scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: known });
}

// `r` with the colour `c` over the pixels of the mask `m`.
function (own r: Run) paint(m: vector.Mask, c: Color, alpha: i32): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known } = r;
  let cost = cost_of(m);
  let next = painted(out, w, m, g.clip, c, alpha);
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known };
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

### Text

A text object is the content from `BT` to `ET`. The *text matrix* takes the units of the text to the units of the content. Each glyph moves that matrix by the width of the glyph. The module makes one path from the glyphs of each string, in the units of the content. It then fills or strokes that path as it does each other path.

The text render mode tells what a string does: fill, stroke, the two, or nothing. The modes from 4 also add the glyphs to a path that becomes a clip at the end of the text object.

```fern
<<text>>=
// The object number of the reference `o`, or -1.
function number_of(o: pdf.Object): i32 {
  if let pdf.Ref(number) = o {
    return number;
  }
  return -1;
}

// `r` with the font `name` of its resources in its fonts, and the index
// of that font. A name with no font gives the index 0.
function (own r: Run) loaded(d: read.Document, name: string): (Run, i32) {
  let value = read.get(r.scope.fonts, name);
  let number = number_of(value);
  let search = read.entry_count(r.scope.fonts) + r.known.numbers.len() as i64;
  if (number >= 0) {
    for k in 0..r.known.numbers.len() {
      if (r.known.numbers[k] == number) {
        return (Run { ...r, budget: r.budget - search }, k);
      }
    }
  }
  let (dict, cost) = d.resolved_with_cost(value);
  let pdf.Dict(_) = dict else {
    return (Run { ...r, budget: r.budget - search - cost }, 0);
  };
  let (face, left) = face_of(d, dict, r.budget - search - cost);
  let slot = r.known.faces.len();
  return (Run { ...r, known: Fonts { ...r.known, numbers: r.known.numbers.append(number), faces: r.known.faces.append(face) }, budget: left }, slot);
}

// `r` with the text state `style`.
function (own r: Run) with_style(style: Style): Run {
  return Run { ...r, g: Graphics { ...r.g, style: style } };
}

// `r` after `Tf` sets the font `name` and the size `size`.
function (own r: Run) with_face(d: read.Document, name: string, size: f64): Run {
  let (next, slot) = r.loaded(d, name);
  let style = Style { ...next.g.style, face: slot, size: size };
  return next.with_style(style);
}

// The text state `s` after the operator `name` sets one of its numbers
// to `n`.
function (s: Style) with_number(name: string, n: f64): Style {
  if (name == "Tc") {
    return Style { ...s, spacing: n };
  }
  if (name == "Tw") {
    return Style { ...s, word: n };
  }
  if (name == "Tz") {
    return Style { ...s, scale: n * 0.01 };
  }
  if (name == "TL") {
    return Style { ...s, leading: n };
  }
  if (name == "Ts") {
    return Style { ...s, rise: n };
  }
  return Style { ...s, mode: if (n >= 0.0 && n < 8.0) { n as i32 } else { 0 } };
}

// `r` with the start of a new line at (x, y) from the start of the line
// before.
function (own r: Run) lined(x: f64, y: f64): Run {
  let m = vector.translation(x, y).then(r.line);
  return Run { ...r, text: m, line: m };
}

// `r` after an operator that moves the text.
function (own r: Run) placed(op: read.Operation): Run {
  let name = op.operator;
  if (name == "Td") {
    return r.lined(operand(op, 0), operand(op, 1));
  }
  if (name == "TD") {
    let style = Style { ...r.g.style, leading: -operand(op, 1) };
    return r.with_style(style).lined(operand(op, 0), operand(op, 1));
  }
  if (name == "Tm") {
    let m = vector.Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, text: m, line: m };
  }
  let leading = r.g.style.leading;
  return r.lined(0.0, -leading);
}

// What stays the same while one operator shows its strings. `stamps` is
// true when the module paints each glyph from the masks of a strike.
// `within` is the rectangle of `clip`, and `matrix` takes the units of
// the content to pixels.
struct Ink { stamps: boolean, w: i32, within: vector.Region, clip: Clip, color: Color, matrix: vector.Matrix }

// The glyphs of the strings of one operator: the text matrix after the
// last glyph, and the part of the budget that they use. `path` has the
// glyphs in the units of the content, for text that the module does not
// stamp. `out` has the pixels of the picture and `strike` has the masks,
// for text that it stamps.
struct Shown { path: vector.Path, text: vector.Matrix, cost: i64, out: u8[], strike: Strike }

// The part of an em from the origin of a glyph of a vertical font down to
// its baseline.
const ABOVE: f64 = 0.88;

// The matrix from the units of the program of `c` to the units of the
// text, for a glyph with the width `w`.
function shape_of(c: Face, t: Style, upem: i32, w: f64): vector.Matrix {
  let unit = 1.0 / (upem as f64);
  if (c.font.vertical) {
    return vector.Matrix { a: t.size * t.scale * unit, b: 0.0, c: 0.0, d: t.size * unit, e: -0.5 * w * t.size * t.scale, f: t.rise - ABOVE * t.size };
  }
  return vector.Matrix { a: t.size * t.scale * unit, b: 0.0, c: 0.0, d: t.size * unit, e: 0.0, f: t.rise };
}

// The move of the text after a glyph with the width `w`. `word` is the
// word spacing for that glyph.
function advance_of(c: Face, t: Style, w: f64, word: f64): vector.Matrix {
  if (c.font.vertical) {
    return vector.translation(0.0, t.spacing + word - t.size);
  }
  return vector.translation((w * t.size + t.spacing + word) * t.scale, 0.0);
}

// `s` with the outline of the glyph `g` of `p` in its path. `m` takes the
// units of the program to the units of the content.
function (own s: Shown) with_outline(p: truetype.Font, g: i32, m: vector.Matrix): Shown {
  let Shown { path, text, cost, out, strike } = s;
  let outline = p.path(g);
  return Shown { path: path.with_path(outline, m), text: text, cost: cost + outline.verbs.len() as i64 * EDGE, out: out, strike: strike };
}

// The most pixels from the picture to the origin of a glyph that the
// module stamps.
const FAR: f64 = 1000000.0;

// `s` after a stamp of the glyph `g` of `p`. `m` takes the units of the
// program to pixels. A glyph with no mask in the strike gets one. A glyph
// that is too large for a mask is a fill of its outline.
function (own s: Shown) with_stamp(p: truetype.Font, g: i32, m: vector.Matrix, ink: Ink): Shown {
  if (!(m.e.abs() < FAR && m.f.abs() < FAR)) {
    return s;
  }
  let Shown { path, text, cost, out, strike } = s;
  let (x, px) = split((m.e * (ACROSS as f64)).round() as i32, ACROSS);
  let (y, py) = split((m.f * (DOWN as f64)).round() as i32, DOWN);
  let key = g * (ACROSS * DOWN) + py * ACROSS + px;
  let k = strike.find(key);
  if (k < 0) {
    let (made, more) = glyph_mask(p, g, strike.a, strike.d, px, py);
    cost += more;
    if let Some(mask) = made {
      strike = strike.with_mask(key, mask);
      k = strike.keys.len() - 1;
    } else {
      let whole = vector.fill(p.path(g).transformed(m), vector.NonZero, ink.within);
      cost += cost_of(whole);
      out = painted(out, ink.w, whole, ink.clip, ink.color, 255);
    }
  }
  if (k >= 0) {
    let mask = strike.masks[k];
    cost += mask.coverage.len() as i64 / 16i64;
    out = stamped(out, ink.w, mask, x, y, ink.within, ink.clip, ink.color);
  }
  return Shown { path: path, text: text, cost: cost, out: out, strike: strike };
}

// `s` after the code `code` of `n` bytes in the font `c`. Each glyph
// uses 1 of the budget. A new outline uses 16 more for each of its verbs,
// and a stamp uses 1 more for each 16 pixels of its mask.
function (own s: Shown) with_code(c: Face, t: Style, ink: Ink, n: i32, code: i64): Shown {
  let w = if (c.font.composite) { c.font.wide(code) } else { c.font.width(code as i32) };
  let g = c.glyph(code);
  if let Some(p) = c.program {
    if (g > 0 && t.mode != 3) {
      let shape = shape_of(c, t, p.units_per_em, w).then(s.text);
      s = if (ink.stamps) { s.with_stamp(p, g, shape.then(ink.matrix), ink) } else { s.with_outline(p, g, shape) };
    }
  }
  let word = if (n == 1 && code == 32i64) { t.word } else { 0.0 };
  let Shown { path, text, cost, out, strike } = s;
  return Shown { path: path, text: advance_of(c, t, w, word).then(text), cost: cost + 1i64, out: out, strike: strike };
}

// `s` after the string `b` in the font `c`. The string stops when its
// cost is more than `most`.
function (own s: Shown) with_string(c: Face, t: Style, ink: Ink, b: [u8], most: i64): Shown {
  let at = 0;
  while (at < b.len() && s.cost <= most) {
    let n = if (c.font.composite) { c.font.length_at(b, at) } else { 1 };
    s = s.with_code(c, t, ink, n, font.code_of(b[at:at + n]));
    at += n;
  }
  return s;
}

// `r` after a paint of the glyphs `path` in the text render mode `mode`.
function (own r: Run) inked(path: vector.Path, mode: i32): Run {
  if (path.verbs.len() == 0) {
    return r;
  }
  if (mode % 2 == 0) {
    r = r.filled(path, vector.NonZero);
  }
  if (mode % 4 == 1 || mode % 4 == 2) {
    r = r.stroked(path);
  }
  if (mode >= 4) {
    let before = r.letters;
    let m = r.g.matrix;
    r = Run { ...r, letters: vector.path() };
    r = Run { ...r, letters: before.with_path(path, m) };
  }
  return r;
}

// The pixels of `r` and the strike for the text state of `r`, with `r`
// that has no pixel and no mask in that strike. Also the index of the
// strike in the fonts of `r`. `k` and `fresh` are as in `lent_strike`.
function (own r: Run) lent(k: i32, fresh: Strike): (u8[], Strike, Run, i32) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known } = r;
  let (strike, rest, at) = lent_strike(known, k, fresh);
  return (out, strike, Run { out: [], w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: rest }, at);
}

// `r` with the pixels `out`, and with the strike `s` at the index `k` of
// its strikes.
function (own r: Run) with_stamps(own out: u8[], s: Strike, k: i32): Run {
  let Run { out: _, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known } = r;
  let Fonts { numbers, faces, strikes, turn } = known;
  let rest = Fonts { numbers: numbers, faces: faces, strikes: strikes.with(k, s), turn: turn };
  return Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: rest };
}

// How `r` paints text of the font `c` in the text state `t`. The module
// stamps upright text that a fill paints with no alpha, when its em is
// `LARGEST` pixels at most. For such text, the result also has an empty
// strike. Its last part is the index of the strike with the same scales
// in the fonts, or -1.
function (r: Run) ink_of(c: Face, t: Style): (Ink, Strike, i32) {
  let ink = Ink { stamps: false, w: r.w, within: region_of(r.g.clip, r.w, r.h), clip: r.g.clip, color: r.g.fill, matrix: r.g.matrix };
  let none = strike(t.face, 0.0, 0.0);
  let Some(p) = c.program else {
    return (ink, none, -1);
  };
  if (t.mode != 0 || r.g.fill.none || r.g.fill_alpha != 255) {
    return (ink, none, -1);
  }
  let m = shape_of(c, t, p.units_per_em, 0.0).then(r.text).then(r.g.matrix);
  let em = p.units_per_em as f64;
  if (m.b == 0.0 && m.c == 0.0 && m.a.abs() * em <= LARGEST && m.d.abs() * em <= LARGEST) {
    return (Ink { ...ink, stamps: true }, strike(t.face, m.a, m.d), strike_at(r.known.strikes, t.face, m.a, m.d));
  }
  return (ink, none, -1);
}

// `r` after it shows `items`: each string, and each number that moves
// the text back by a part of 1000 of the font size.
function (own r: Run) lettered(items: [pdf.Object]): Run {
  let t = r.g.style;
  let c = r.known.faces[t.face];
  let (ink, fresh, found) = r.ink_of(c, t);
  let pixels: u8[] = [];
  let masks = fresh;
  let index = found;
  if (ink.stamps) {
    let (lent, strike, rest, at) = r.lent(found, fresh);
    pixels = lent;
    masks = strike;
    r = rest;
    index = at;
  }
  let s = Shown { path: vector.path(), text: r.text, cost: 0i64, out: pixels, strike: masks };
  for item in items {
    if let pdf.Text(b) = item {
      s = s.with_string(c, t, ink, b, r.budget);
    } else {
      let back = read.real(item) * 0.001 * t.size;
      let move = if (c.font.vertical) { vector.translation(0.0, -back) } else { vector.translation(-back * t.scale, 0.0) };
      s = Shown { ...s, text: move.then(s.text) };
    }
  }
  let Shown { path, text, cost, out, strike: after } = s;
  r = Run { ...r, text: text, budget: r.budget - cost };
  if (ink.stamps) {
    return r.with_stamps(out, after, index);
  }
  return r.inked(path, t.mode);
}

// `r` after an operator that shows text.
function (own r: Run) written(op: read.Operation): Run {
  let name = op.operator;
  if (name == "\"") {
    let style = r.g.style.with_number("Tw", operand(op, 0)).with_number("Tc", operand(op, 1));
    r = r.with_style(style);
  }
  if (name == "'" || name == "\"") {
    let leading = r.g.style.leading;
    r = r.lined(0.0, -leading);
  }
  let last = op.operands[op.operands.len() - 1];
  if let pdf.List(items) = last {
    return r.lettered(items);
  }
  return r.lettered([last]);
}

// `r` at the end of a text object. The glyphs of the clip modes go into
// the clip.
function (own r: Run) ended(): Run {
  let letters = r.letters;
  if (letters.verbs.len() == 0) {
    return r;
  }
  let rest = Run { ...r, letters: vector.path() };
  return rest.clipped(letters, vector.NonZero);
}

const SHOWS: string[] = ["Tj", "TJ", "'", "\""];

const MOVES: string[] = ["Td", "TD", "Tm", "T*"];

const STYLES: string[] = ["Tc", "Tw", "Tz", "TL", "Ts", "Tr"];

// Whether `name` is an operator of text.
function is_text(name: string): boolean {
  return SHOWS.contains(name) || MOVES.contains(name) || STYLES.contains(name) || name == "BT" || name == "ET" || name == "Tf";
}

// `r` after the operator of text `op`.
function (own r: Run) typed(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (SHOWS.contains(name)) {
    return r.written(op);
  }
  if (MOVES.contains(name)) {
    return r.placed(op);
  }
  if (STYLES.contains(name)) {
    let style = r.g.style.with_number(name, operand(op, 0));
    return r.with_style(style);
  }
  if (name == "Tf") {
    return r.with_face(d, read.name_of(op.operands[0]), operand(op, 1));
  }
  if (name == "BT") {
    return Run { ...r, text: vector.identity(), line: vector.identity(), letters: vector.path() };
  }
  return r.ended();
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
      out = out.append(read.real(o));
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
    let (s, cost) = space_named(d, r.scope.spaces, read.name_of(op.operands[0]));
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
  if (read.name_of(read.get(dict, "Subtype")) != "Form" || spent.forms.len() >= FORMS) {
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
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known } = r;
  let more = if (depth < saved.len()) { saved.with(depth, g) } else { saved.append(g) };
  return Run { out: out, w: w, h: h, g: g, saved: more, depth: depth + 1, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: known };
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
    let (dict, cost) = d.get_with_cost(r.scope.states, read.name_of(op.operands[0]));
    let (g, more) = r.g.with_state(d, dict);
    return Run { ...r, g: g, budget: r.budget - cost - more };
  }
  if (name == "Do") {
    return r.painted_object(d, read.name_of(op.operands[0]));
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
const SIX: string[] = ["c", "cm", "Tm"];

const FOUR: string[] = ["re", "v", "y", "k", "K"];

const THREE: string[] = ["rg", "RG", "\""];

const TWO: string[] = ["m", "l", "d", "Tf", "Td", "TD"];

const ONE: string[] = ["w", "J", "j", "M", "g", "G", "gs", "Do", "cs", "CS", "sc", "scn", "SC", "SCN", "Tj", "TJ", "'", "Tc", "Tw", "Tz", "TL", "Ts", "Tr"];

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
  if (is_text(name)) {
    return r.typed(d, op);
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
    style: Style { face: 0, size: 0.0, spacing: 0.0, word: 0.0, scale: 1.0, leading: 0.0, rise: 0.0, mode: 0 },
  };
}

// The picture of the page `p` of `d`, with `scale` pixels for each unit
// of the page.
pub function page(d: read.Document, p: read.Page, scale: f64): Result[Picture, read.ReadError] {
  let (picture, _) = page_with(d, p, scale, fonts())?;
  return Ok(picture);
}

// As `page`, with the fonts `known` that the module read before. Also the
// fonts after the page.
pub function page_with(d: read.Document, p: read.Page, scale: f64, own known: Fonts): Result[(Picture, Fonts), read.ReadError] {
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
    text: vector.identity(),
    line: vector.identity(),
    letters: vector.path(),
    known: known,
  };
  let done = interpreted(d, start, content);
  return Ok((Picture { width: view.width, height: view.height, rgba: done.out }, done.known));
}
```

