# The text of PDF pages

This module reads the text of a page of a PDF file. `std/pdf/read` opens the file and gives the pages.

## Model

The content of a page shows *strings*. A string is a list of codes, and the font of the string gives a glyph to each code. A PDF file does not hold the text of a page directly. The module finds the characters of each code from the font: from its character map, from its encoding, or from the names of its glyphs.

The content puts each string at a place on the page. It does not say where a word or a line ends. The module follows the place of each glyph. It writes a space where a string starts some distance after the last glyph. It writes a line feed where a string starts on a different line.

`page(d, p)` gives the text of one page. `page_with(d, p, known)` gives the text and the fonts that the module read. The fonts of one page are frequently the fonts of the next page. The module does not read a font again when the caller gives the fonts back.

`placed(d, p)` gives the text of a page as a `Placed`, which also has the place of each glyph. A place is a `Cell`: a parallelogram with a corner and two sides. One side goes along the text for the width of the glyph. The other side goes across the text, from the descent of the font to its ascent.

`cells_of(from, to)` gives the cells of a part of the text, with one cell for the glyphs that continue on one line. A caller uses those cells to show a selection, a result of a search, or the words that a voice reads.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- The text is in the order of the content. The module does not sort the text by its place on the page.
- The module gives the text of each string, also when the page does not show it: text outside the page, invisible text, and text below an image.
- A code with no known text gives the character U+FFFD.
- `std/pdf/font` gives the text of each code and the width of each glyph. Its contracts tell which map or encoding a font uses. The widths only change where the module writes a space.
- The module reads the text of a form that the content paints, and of the forms in that form, 16 deep at most. It does not read a form that is in itself.
- `q` saves 256 graphics states at most.
- The module stops at the end of a budget of work for each page. The budget is the limit of the document, which is `read.LIMIT` unless the options of `read.open_with` gave a different limit. The bytes of the content, of each form and of each character map use the budget, and each `Do` uses 1024 of it. Each read of an indirect object uses the cost that `std/pdf/read` gives for it, which is the count of its bytes. A read of a named resource also uses the count of the entries of its dictionary. The text before that point is the text of the page.
- `page` gives an error when a content stream of the page does not decode.
- The text of a `Placed` is the text that `page` gives. Each glyph that has text has one cell, in the order of the text. `starts[k]` is the byte of the text where the text of the glyph `k` starts, and the numbers do not decrease. A space or a line feed that the module writes between two strings is no glyph, and it has no cell.
- The numbers of a cell are in the units of the page, before its `UserUnit` and its `Rotate`. `std/pdf/render.page_matrix` gives the matrix from those units to a picture of the page.
- The cell of a glyph of a horizontal font starts at the origin of the glyph, below the baseline by the descent of the font. The cell of a glyph of a vertical font is as long down the page as the move of the text after the glyph. The origin of that glyph is at the middle of the top of its cell.
- `cells_of` puts a glyph into the cell before it when the two have the same side across the text. The glyph must also start near the end of that cell. It starts half of the height of the cell before that end at most, and one height after it at most.

## Executable example

```fern test name=std-pdf-text-example
import "std/pdf/read";
import "std/pdf/text";
import "std/result";
import "std/option";

function main(): i32 {
  let content = "BT /F1 12 Tf 72 720 Td (Hello) Tj 40 0 Td (world) Tj 0 -14 Td (Line 2) Tj ET";
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n"
    + "3 0 obj\n<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n"
    + "4 0 obj\n<< /Length " + content.len().to_string() + " >>\nstream\n" + content + "\nendstream\nendobj\n"
    + "5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let Some(p) = d.page(0) else { return 2; };
  let Ok(found) = text.page(d, p) else { return 3; };
  if (found != "Hello world\nLine 2") { return 4; }
  // The word "world" is one cell: 28.668 units long from 112 units, and
  // from 2.4 units below the baseline of 720 units.
  let Ok(placed) = text.placed(d, p) else { return 5; };
  let cells = placed.cells_of(6, 11);
  if (cells.len() != 1 || placed.count() != 16) { return 6; }
  let c = cells[0];
  let near = (c.x - 112.0).abs() < 0.001 && (c.y - 717.6).abs() < 0.001 && (c.ax - 28.668).abs() < 0.001 && c.by == 12.0;
  return if (near) { 0 } else { 7 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads the text of the pages of PDF files.
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/font";
import "std/pdf/read";
import "std/result";
import "std/string";
import "std/utf8";

<<lines>>

<<strings>>

<<content>>

<<pages>>
```

### Lines

The module writes the text in the order of the content. It keeps the *pen*: the place after the last glyph, the direction of the text there, and the size of the text.

The start of each string is a place also. The module compares that place with the pen. Three things start a new line: a place on a different line of text, a place a long way behind the pen, and text in a different direction. A place ahead of the pen by more than `GAP` of the font size is a space.

```fern
<<lines>>=
// A matrix of PDF: the point (x, y) goes to (a x + c y + e, b x + d y + f).
struct Matrix { a: f64, b: f64, c: f64, d: f64, e: f64, f: f64 }

function unit(): Matrix {
  return Matrix { a: 1.0, b: 0.0, c: 0.0, d: 1.0, e: 0.0, f: 0.0 };
}

// The matrix that does `m` and then `n`.
function (m: Matrix) then(n: Matrix): Matrix {
  return Matrix {
    a: m.a * n.a + m.b * n.c,
    b: m.a * n.b + m.b * n.d,
    c: m.c * n.a + m.d * n.c,
    d: m.c * n.b + m.d * n.d,
    e: m.e * n.a + m.f * n.c + n.e,
    f: m.e * n.b + m.f * n.d + n.f,
  };
}

// The part of the font size that is a space between two words.
const GAP: f64 = 0.17;

// The part of the font size that is a different line.
const LINE: f64 = 0.7;

// The place after the last glyph, the direction of the text as a vector
// of length 1, and the font size along the text and across it.
struct Pen { x: f64, y: f64, dx: f64, dy: f64, along: f64, across: f64 }

// A parallelogram on a page: the corner (x, y), the side (ax, ay) along
// the text, and the side (bx, by) across the text.
pub struct Cell { x: f64, y: f64, ax: f64, ay: f64, bx: f64, by: f64 }

// The places of the glyphs that have text. `starts` has the index in
// the bytes of the text where the text of each glyph starts. `cells`
// has the six numbers of the `Cell` of each glyph. `wanted` is false
// for a caller that reads the text only, and the module then keeps no
// place.
struct Marks { wanted: boolean, starts: i32[], cells: f64[] }

// The text of a page while the module writes it. `open` is true when the
// line has a glyph. `blank` is true after a space. `gap` is true when a
// space is necessary before the next glyph.
struct Out { bytes: u8[], pen: Pen, open: boolean, blank: boolean, gap: boolean, marks: Marks }

// Where an operator shows its glyphs. The glyph at the advance `t` is at
// the origin and `t` times the axis. `pen` has the direction and the
// sizes of the text. The cell of a glyph is across the text from `low`
// to `high` times the vector (ux, uy).
struct Place { ox: f64, oy: f64, ax: f64, ay: f64, pen: Pen, ux: f64, uy: f64, low: f64, high: f64 }

// `m` and then a glyph of the place `p`. The text of the glyph starts
// at the byte `start`. The glyph is at the advance `at`, and `extent` is
// its length along the text.
function (own m: Marks) with_glyph(start: i32, p: Place, at: f64, extent: f64): Marks {
  let Marks { wanted, starts, cells } = m;
  let tall = p.high - p.low;
  let x = p.ox + at * p.ax + p.low * p.ux;
  let y = p.oy + at * p.ay + p.low * p.uy;
  let more = cells.append(x).append(y).append(extent * p.ax).append(extent * p.ay).append(tall * p.ux).append(tall * p.uy);
  return Marks { wanted: wanted, starts: starts.append(start), cells: more };
}

// `o` at the start of a string at (x, y) of the place `p`.
function (own o: Out) moved(x: f64, y: f64, p: Place): Out {
  if (!o.open) {
    return o;
  }
  let vx = x - o.pen.x;
  let vy = y - o.pen.y;
  let ahead = vx * p.pen.dx + vy * p.pen.dy;
  let aside = (vx * p.pen.dy - vy * p.pen.dx).abs();
  let along = p.pen.along.max(o.pen.along);
  let turned = o.pen.dx * p.pen.dx + o.pen.dy * p.pen.dy < 0.9;
  if (turned || aside > LINE * p.pen.across.max(o.pen.across) || ahead < -along) {
    let Out { bytes, pen, open, blank, gap, marks } = o;
    return Out { bytes: bytes.append(10u8), pen: pen, open: false, blank: true, gap: false, marks: marks };
  }
  return Out { ...o, gap: o.gap || ahead > GAP * along };
}

// `out` and then the UTF-8 bytes of the code point `point`. A surrogate
// and a number above the last code point give U+FFFD.
function with_point(own out: u8[], point: i32): u8[] {
  if (point >= 0xd800 && point < 0xe000 || point > 0x10ffff) {
    return with_point(out, font.UNKNOWN);
  }
  if (point < 128) {
    return out.append(point as u8);
  }
  if (point < 2048) {
    return out.append((192 | point >> 6) as u8).append((128 | point & 63) as u8);
  }
  if (point < 65536) {
    return out.append((224 | point >> 12) as u8).append((128 | point >> 6 & 63) as u8).append((128 | point & 63) as u8);
  }
  return out.append((240 | point >> 18 & 7) as u8).append((128 | point >> 12 & 63) as u8).append((128 | point >> 6 & 63) as u8).append((128 | point & 63) as u8);
}

// Whether the code point `point` is a space.
function is_blank(point: i32): boolean {
  return point > 0 && point <= 32 || point == 160;
}

// `out` and then the text of the value `value` of a font.
function with_value(own out: u8[], value: i32, texts: [string]): u8[] {
  if (value == 0) {
    return out;
  }
  if (value < 0) {
    return out.concat(texts[-value - 1].as_bytes());
  }
  if (is_blank(value)) {
    return out.append(32u8);
  }
  return with_point(out, value);
}

// Whether the module writes a space before the text of a glyph. `o` has
// a gap, and its last text is not a space. `texted` is true for a glyph
// with text of its own before its value `value`. A glyph with no text,
// and a glyph that is a space, get no space before them.
@inline
function needs_space(gap: boolean, blank: boolean, texted: boolean, value: i32): boolean {
  return gap && !blank && (texted || value != 0 && !is_blank(value));
}
```

### Strings

The glyphs of a string go along the axis of its place. The width of a glyph, the character spacing and the word spacing move the next glyph. The word spacing is only for the code 32 of one byte.

```fern
<<strings>>=
// The text state: the font and its size, the character spacing, the word
// spacing, the horizontal scale, the leading and the rise.
struct Style { font: i32, size: f64, spacing: f64, word: f64, scale: f64, leading: f64, rise: f64 }

// `o` and then the glyphs of the string `b` in the simple font `f`, from
// the advance `start`. Also the advance after the string.
function shown_simple(own o: Out, f: font.Font, t: Style, p: Place, start: f64, b: [u8]): (Out, f64) {
  let Out { bytes, pen, open, blank, gap, marks } = o.moved(p.ox + start * p.ax, p.oy + start * p.ay, p);
  let wanted = marks.wanted;
  let at = start;
  for c in b {
    let code = c as i32;
    let value = f.values[code];
    if (needs_space(gap, blank, false, value)) {
      bytes = bytes.append(32u8);
    }
    if (wanted && value != 0) {
      marks = marks.with_glyph(bytes.len(), p, at, f.width(code) * t.size * t.scale);
    }
    bytes = with_value(bytes, value, f.texts);
    blank = if (value == 0) { blank } else { is_blank(value) };
    gap = gap && value == 0;
    at += (f.width(code) * t.size + t.spacing + (if (code == 32) { t.word } else { 0.0 })) * t.scale;
  }
  let end = Pen { ...p.pen, x: p.ox + at * p.ax, y: p.oy + at * p.ay };
  return (Out { bytes: bytes, pen: if (b.len() > 0) { end } else { pen }, open: open || b.len() > 0, blank: blank, gap: gap, marks: marks }, at);
}

// The length along the text of the glyph of the code `code` in the
// composite font `f`, for the cell of the glyph. A glyph of a vertical
// font is as long as the move of the text after it.
function extent(f: font.Font, t: Style, code: i64): f64 {
  return if (f.vertical) { f.tall(code).fall * t.size } else { f.wide(code) * t.size * t.scale };
}

// The advance of the glyph of the code `code` of `n` bytes in the
// composite font `f`.
function advance(f: font.Font, t: Style, n: i32, code: i64): f64 {
  let word = if (n == 1 && code == 32i64) { t.word } else { 0.0 };
  if (f.vertical) {
    return f.tall(code).fall * t.size + t.spacing + word;
  }
  return (f.wide(code) * t.size + t.spacing + word) * t.scale;
}

// As `shown_simple`, for the composite font `f`.
function shown_composite(own o: Out, f: font.Font, t: Style, p: Place, start: f64, b: [u8]): (Out, f64) {
  let Out { bytes, pen, open, blank, gap, marks } = o.moved(p.ox + start * p.ax, p.oy + start * p.ay, p);
  let wanted = marks.wanted;
  let at = start;
  let i = 0;
  while (i < b.len()) {
    let n = f.length_at(b, i);
    let code = font.code_of(b[i:i + n]);
    let (value, before) = f.value(n, code);
    let texted = before.len() > 0;
    if (needs_space(gap, blank, texted, value)) {
      bytes = bytes.append(32u8);
    }
    if (wanted && (texted || value != 0)) {
      marks = marks.with_glyph(bytes.len(), p, at, extent(f, t, code));
    }
    bytes = if (texted) { with_point(bytes.concat(before.as_bytes()), value) } else { with_value(bytes, value, f.texts) };
    blank = if (value == 0) { blank } else { !texted && is_blank(value) };
    gap = gap && value == 0;
    at += advance(f, t, n, code);
    i += n;
  }
  let end = Pen { ...p.pen, x: p.ox + at * p.ax, y: p.oy + at * p.ay };
  return (Out { bytes: bytes, pen: if (b.len() > 0) { end } else { pen }, open: open || b.len() > 0, blank: blank, gap: gap, marks: marks }, at);
}
```

### Content

The module keeps the graphics state that moves text: the transformation matrix and the text state. `q` and `Q` save and restore them. `BT` starts a text object, with a text matrix and a line matrix. `Td`, `TD`, `Tm` and `T*` move the line. `Tj`, `TJ`, `'` and `"` show strings, and each glyph moves the text matrix.

`Do` paints an external object. A *form* is an external object with its own content, and the module reads the text of that content. A form can have its own resources.

```fern
<<content>>=
// The transformation matrix and the text state.
struct Graphics { matrix: Matrix, style: Style }

// The resources of the content: the fonts and the external objects by
// name, and the index in the fonts of the run for each font name that the
// content used.
struct Scope { resources: pdf.Object, fonts: pdf.Object, objects: pdf.Object, names: string[], slots: i32[] }

// The fonts of a document that the module read: the object number of
// each, and the font. The first font is for text with no font.
pub struct Fonts { numbers: i32[], fonts: font.Font[] }

// The fonts of no document.
pub function fonts(): Fonts {
  return Fonts { numbers: [-1], fonts: [font.plain()] };
}

// The state of the module while it reads the content of one page.
struct Run {
  out: Out,
  g: Graphics,
  // The graphics states that `q` saved: the first `depth` of `saved`.
  saved: Graphics[],
  depth: i32,
  text: Matrix,
  line: Matrix,
  known: Fonts,
  scope: Scope,
  // The object numbers of the forms that the module is in.
  forms: i32[],
  budget: i64,
}

// The most graphics states that `q` saves.
const SAVED: i32 = 256;

// The most forms in a form.
const FORMS: i32 = 16;

// The part of the budget that each `Do` uses, with the size of its
// object.
const PAINT: i64 = 1024i64;

// The most font names of one content that the module keeps.
const NAMED: i32 = 256;

// The operand `k` of `op` as a real number, or 0.
function operand(op: read.Operation, k: i32): f64 {
  return if (k < op.operands.len()) { read.real(op.operands[k]) } else { 0.0 };
}

// The scope of the resources `resources`, and the cost of the read.
function scope_of(d: read.Document, resources: pdf.Object): (Scope, i64) {
  let (fonts, first) = d.get_with_cost(resources, "Font");
  let (objects, second) = d.get_with_cost(resources, "XObject");
  return (Scope { resources: resources, fonts: fonts, objects: objects, names: [], slots: [] }, first + second);
}

// The object number of the reference `o`, or -1.
function number_of(o: pdf.Object): i32 {
  if let pdf.Ref(number) = o {
    return number;
  }
  return -1;
}

// `r` with the font `name` of its resources in its fonts, and the index
// of that font.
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
  let (read_font, left) = font.font_of(d, dict, r.budget - search - cost);
  let slot = r.known.fonts.len();
  return (Run { ...r, known: Fonts { numbers: r.known.numbers.append(number), fonts: r.known.fonts.append(read_font) }, budget: left }, slot);
}

// `r` with the font `name` and the size `size`.
function (own r: Run) with_font(d: read.Document, name: string, size: f64): Run {
  let slot = -1;
  for k in 0..r.scope.names.len() {
    if (r.scope.names[k] == name) {
      slot = r.scope.slots[k];
    }
  }
  if (slot < 0) {
    let (next, found) = r.loaded(d, name);
    r = next;
    slot = found;
    if (r.scope.names.len() < NAMED) {
      r = Run { ...r, scope: Scope { ...r.scope, names: r.scope.names.append(name), slots: r.scope.slots.append(slot) } };
    }
  }
  return Run { ...r, g: Graphics { ...r.g, style: Style { ...r.g.style, font: slot, size: size } } };
}

// `r` with the text state `style`.
function (own r: Run) with_style(style: Style): Run {
  return Run { ...r, g: Graphics { ...r.g, style: style } };
}

// `r` after an operator that sets one value of the text state.
function (own r: Run) set(d: read.Document, op: read.Operation): Run {
  let t = r.g.style;
  let x = operand(op, 0);
  if (op.operator == "Tf") {
    return r.with_font(d, if (op.operands.len() > 0) { read.name_of(op.operands[0]) } else { "" }, operand(op, 1));
  }
  if (op.operator == "Tc") {
    return r.with_style(Style { ...t, spacing: x });
  }
  if (op.operator == "Tw") {
    return r.with_style(Style { ...t, word: x });
  }
  if (op.operator == "Tz") {
    return r.with_style(Style { ...t, scale: x / 100.0 });
  }
  if (op.operator == "TL") {
    return r.with_style(Style { ...t, leading: x });
  }
  return if (op.operator == "Ts") { r.with_style(Style { ...t, rise: x }) } else { r };
}

// `r` with its line moved by (x, y).
function (own r: Run) lined(x: f64, y: f64): Run {
  let line = Matrix { ...r.line, e: x * r.line.a + y * r.line.c + r.line.e, f: x * r.line.b + y * r.line.d + r.line.f };
  return Run { ...r, text: line, line: line };
}

// `r` after an operator that moves the line.
function (own r: Run) placed(op: read.Operation): Run {
  if (op.operator == "Td") {
    return r.lined(operand(op, 0), operand(op, 1));
  }
  if (op.operator == "TD") {
    let down = operand(op, 1);
    let style = Style { ...r.g.style, leading: -down };
    return r.with_style(style).lined(operand(op, 0), down);
  }
  if (op.operator == "T*") {
    let down = r.g.style.leading;
    return r.lined(0.0, -down);
  }
  if (op.operator == "Tm") {
    let m = Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, text: m, line: m };
  }
  return r;
}

// The length of the vector (x, y).
function length(x: f64, y: f64): f64 {
  return (x * x + y * y).sqrt();
}

// The pen at (x, y) for text along the vector (vx, vy), with the font
// sizes `along` and `across`. A vector of no length gives the direction
// of the x axis.
function pen_at(x: f64, y: f64, vx: f64, vy: f64, along: f64, across: f64): Pen {
  let size = length(vx, vy);
  if (size == 0.0) {
    return Pen { x: x, y: y, dx: 1.0, dy: 0.0, along: along.abs(), across: across.abs() };
  }
  let way = if (along < 0.0) { -size } else { size };
  return Pen { x: x, y: y, dx: vx / way, dy: vy / way, along: along.abs() * size, across: across.abs() };
}

// Where `r` shows glyphs now, in the font `f`.
function (r: Run) place(f: font.Font): Place {
  let t = r.g.style;
  let m = r.text.then(r.g.matrix);
  let ox = m.e + t.rise * m.c;
  let oy = m.f + t.rise * m.d;
  if (f.vertical) {
    let wide = t.size * t.scale;
    return Place { ox: ox, oy: oy, ax: m.c, ay: m.d, pen: pen_at(ox, oy, m.c, m.d, -t.size, wide * length(m.a, m.b)), ux: wide * m.a, uy: wide * m.b, low: -0.5, high: 0.5 };
  }
  return Place { ox: ox, oy: oy, ax: m.a, ay: m.b, pen: pen_at(ox, oy, m.a, m.b, t.size * t.scale, t.size * length(m.c, m.d)), ux: t.size * m.c, uy: t.size * m.d, low: f.descent, high: f.ascent };
}

// `r` with its text matrix moved along the text by the advance `t`.
function (own r: Run) advanced(f: font.Font, t: f64): Run {
  let m = r.text;
  if (f.vertical) {
    return Run { ...r, text: Matrix { ...m, e: m.e + t * m.c, f: m.f + t * m.d } };
  }
  return Run { ...r, text: Matrix { ...m, e: m.e + t * m.a, f: m.f + t * m.b } };
}

// `r` after it shows the strings and the moves of `items`. A number moves
// the next glyph back by that number of 1/1000 of the font size.
function (own r: Run) shown(items: [pdf.Object]): Run {
  let f = r.known.fonts[r.g.style.font];
  let t = r.g.style;
  let p = r.place(f);
  let Run { out, g, saved, depth, text, line, known, scope, forms, budget } = r;
  let at = 0.0;
  for item in items {
    if let pdf.Text(b) = item {
      let (next, end) = if (f.composite) { shown_composite(out, f, t, p, at, b) } else { shown_simple(out, f, t, p, at, b) };
      out = next;
      at = end;
    } else {
      at -= read.real(item) * 0.001 * t.size * (if (f.vertical) { 1.0 } else { t.scale });
    }
  }
  let after = Run { out: out, g: g, saved: saved, depth: depth, text: text, line: line, known: known, scope: scope, forms: forms, budget: budget };
  return after.advanced(f, at);
}

// `r` after an operator that shows text.
function (own r: Run) painted(op: read.Operation): Run {
  let n = op.operands.len();
  if (n == 0) {
    return r;
  }
  if (op.operator == "TJ") {
    if let pdf.List(items) = op.operands[n - 1] {
      return r.shown(items);
    }
    return r;
  }
  if (op.operator == "Tj") {
    return r.shown([op.operands[n - 1]]);
  }
  if (op.operator == "\"" && n >= 3) {
    let style = Style { ...r.g.style, word: operand(op, n - 3), spacing: operand(op, n - 2) };
    r = r.with_style(style);
  }
  let down = r.g.style.leading;
  return r.lined(0.0, -down).shown([op.operands[n - 1]]);
}

// `r` after an operator of the text state or of a text object.
function (own r: Run) typed(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (name == "Tj" || name == "TJ" || name == "'" || name == "\"") {
    return r.painted(op);
  }
  if (name == "Td" || name == "TD" || name == "Tm" || name == "T*") {
    return r.placed(op);
  }
  if (name == "BT") {
    return Run { ...r, text: unit(), line: unit() };
  }
  return r.set(d, op);
}

// The matrix of the six numbers of the array `o`, or the unit matrix.
function matrix_of(o: pdf.Object): Matrix {
  if let pdf.List(n) = o {
    if (n.len() == 6) {
      return Matrix { a: read.real(n[0]), b: read.real(n[1]), c: read.real(n[2]), d: read.real(n[3]), e: read.real(n[4]), f: read.real(n[5]) };
    }
  }
  return unit();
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

// `r` after the content of the form `number`, whose dictionary is `dict`.
// An object that is not a stream gives no text.
function (own r: Run) formed(d: read.Document, number: i32, dict: pdf.Object): Run {
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - cost };
  let Ok(data) = stream else {
    return spent;
  };
  if (data.codec != "") {
    return spent;
  }
  let (g, text, line, outer) = (spent.g, spent.text, spent.line, spent.scope);
  let (resources, first) = resources_of(d, dict, outer.resources);
  let (inner, second) = scope_of(d, resources);
  let (matrix, third) = d.get_with_cost(dict, "Matrix");
  let m = matrix_of(matrix).then(g.matrix);
  let inside = spent.forms.append(number);
  let start = Run { ...spent, g: Graphics { ...g, matrix: m }, scope: inner, forms: inside, budget: spent.budget - first - second - third };
  let done = interpreted(d, start, data.bytes);
  let forms: i32[] = [];
  return Run { ...done, g: g, text: text, line: line, scope: outer, forms: forms.concat(done.forms[0:done.forms.len() - 1]) };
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
  let Run { out, g, saved, depth, text, line, known, scope, forms, budget } = r;
  let more = if (depth < saved.len()) { saved.with(depth, g) } else { saved.append(g) };
  return Run { out: out, g: g, saved: more, depth: depth + 1, text: text, line: line, known: known, scope: scope, forms: forms, budget: budget };
}

// `r` after an operator of the graphics state.
function (own r: Run) drawn(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (name == "q" && r.depth < SAVED) {
    return r.kept();
  }
  if (name == "Q" && r.depth > 0) {
    return Run { ...r, g: r.saved[r.depth - 1], depth: r.depth - 1 };
  }
  if (name == "cm") {
    let m = Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, g: Graphics { ...r.g, matrix: m.then(r.g.matrix) } };
  }
  if (name == "Do" && op.operands.len() > 0) {
    return r.painted_object(d, read.name_of(op.operands[0]));
  }
  return r;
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
    let first = op.operator.as_bytes()[0];
    if (first == 84u8 || first == 66u8 || first == 39u8 || first == 34u8) {
      r = r.typed(d, op);
    } else {
      r = r.drawn(d, op);
    }
  }
  return r;
}
```

### Pages

```fern
<<pages>>=
// The module after the content of the page `p` of `d`. `known` has the
// fonts of the pages of `d` that the module read before. `wanted` is
// true for a caller that needs the place of each glyph.
function read_page(d: read.Document, p: read.Page, own known: Fonts, wanted: boolean): Result[Run, read.ReadError] {
  let content = d.contents(p)?;
  let style = Style { font: 0, size: 0.0, spacing: 0.0, word: 0.0, scale: 1.0, leading: 0.0, rise: 0.0 };
  let (scope, cost) = scope_of(d, p.resources);
  let start = Run {
    out: Out { bytes: [], pen: Pen { x: 0.0, y: 0.0, dx: 1.0, dy: 0.0, along: 0.0, across: 0.0 }, open: false, blank: true, gap: false, marks: Marks { wanted: wanted, starts: [], cells: [] } },
    g: Graphics { matrix: unit(), style: style },
    saved: [],
    depth: 0,
    text: unit(),
    line: unit(),
    known: known,
    scope: scope,
    forms: [],
    budget: d.limit as i64 - cost,
  };
  return Ok(interpreted(d, start, content));
}

// The text of the page `p` of `d`, and `known` with the fonts of the
// page. `known` has the fonts of the pages of `d` that the module read
// before.
pub function page_with(d: read.Document, p: read.Page, own known: Fonts): Result[(string, Fonts), read.ReadError] {
  let done = read_page(d, p, known, false)?;
  return Ok((utf8.from_bytes_lossy(done.out.bytes), done.known));
}

// The text of a page, and the place of each glyph that has text. The
// text of the glyph `k` starts at the byte `starts[k]` of `text`.
// `cells` has the six numbers of the `Cell` of each glyph.
pub struct Placed { text: string, starts: i32[], cells: f64[] }

// The count of the glyphs of `t`.
pub function (t: Placed) count(): i32 {
  return t.starts.len();
}

// The cell of the glyph `k` of `t`.
pub function (t: Placed) cell(k: i32): Cell {
  let c = t.cells;
  let at = 6 * k;
  return Cell { x: c[at], y: c[at + 1], ax: c[at + 2], ay: c[at + 3], bx: c[at + 4], by: c[at + 5] };
}

// The first glyph of `t` whose text starts at the byte `from` or after
// it.
function (t: Placed) first_from(from: i32): i32 {
  let lo = 0;
  let hi = t.starts.len();
  while (lo < hi) {
    let mid = (lo + hi) / 2;
    if (t.starts[mid] < from) {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return lo;
}

// The part of the height of a cell that a glyph can be off the line of
// the cell before it.
const ASIDE: f64 = 0.25;

// The cell `c` with the cell `next` in it, when `next` continues `c` on
// the same line. The two cells then have the same side across the text.
// `next` starts near the end of `c`: half of the height before it at
// most, and one height after it at most.
function joined(c: Cell, next: Cell): Option[Cell] {
  let long = length(c.ax, c.ay);
  let tall = length(c.bx, c.by);
  if (long == 0.0 || length(next.bx - c.bx, next.by - c.by) > 0.02 * tall) {
    return None;
  }
  let (dx, dy) = (c.ax / long, c.ay / long);
  let (vx, vy) = (next.x - c.x, next.y - c.y);
  let ahead = vx * dx + vy * dy;
  if ((vx * dy - vy * dx).abs() > ASIDE * tall || ahead < long - 0.5 * tall || ahead > long + tall) {
    return None;
  }
  let end = long.max(ahead + next.ax * dx + next.ay * dy);
  return Some(Cell { ...c, ax: end * dx, ay: end * dy });
}

// The cells of the text of `t` from the byte `from` to the byte `to`.
// Glyphs that continue on one line have one cell.
pub function (t: Placed) cells_of(from: i32, to: i32): Cell[] {
  let out: Cell[] = [];
  let k = t.first_from(from);
  while (k < t.starts.len() && t.starts[k] < to) {
    let next = t.cell(k);
    let last = out.len() - 1;
    let both = if (last >= 0) { joined(out[last], next) } else { None };
    out = match (both) {
      Some(c) => out.with(last, c),
      None => out.append(next),
    };
    k += 1;
  }
  return out;
}

// The text of the page `p` of `d` with the place of each glyph, and
// `known` with the fonts of the page.
pub function placed_with(d: read.Document, p: read.Page, own known: Fonts): Result[(Placed, Fonts), read.ReadError] {
  let done = read_page(d, p, known, true)?;
  let Marks { wanted: _, starts, cells } = done.out.marks;
  return Ok((Placed { text: utf8.from_bytes_lossy(done.out.bytes), starts: starts, cells: cells }, done.known));
}

// The text of the page `p` of `d` with the place of each glyph.
pub function placed(d: read.Document, p: read.Page): Result[Placed, read.ReadError] {
  let (out, _) = placed_with(d, p, fonts())?;
  return Ok(out);
}

// The text of the page `p` of `d`.
pub function page(d: read.Document, p: read.Page): Result[string, read.ReadError] {
  let (text, _) = page_with(d, p, fonts())?;
  return Ok(text);
}
```

