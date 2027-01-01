# The text of form fields and text annotations

A PDF file can hold a form. A *field* of the form has a value, and a *widget* shows it on a page. The file usually has a picture of each widget, its *appearance*. When it has none, the reader makes one from the value. This module makes the content of that picture, for a widget and for a `FreeText` annotation. `std/pdf/render` paints it.

## Model

`appearance(d, a, budget)` gives the content for the annotation `a` of the document `d`. The result is a content stream with its resources, in the units of the page. The content changes the graphics state, so a program that paints it starts with the state of the start of a page.

A widget and its field are often one dictionary. When they are two, `Parent` of the widget names the field. A field can have a parent also, and it takes the keys that it does not have from there. The dictionary `AcroForm` of the catalog has the keys that no field of a chain has. It also has the fonts.

The string `DA` of a field has the operators that start its text: a font, a size and a colour. A size of 0 tells the reader to find a size that fits.

The module puts the text in lines. A line breaks at a space, and a word that is wider than the field breaks at a character.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- `appearance` is for a `Widget` and a `FreeText`. An annotation of a different kind gives no content. An annotation whose `AP` dictionary has an `N` entry gives no content also, because the file tells how it looks.
- A text field shows `V`. The flags `Multiline`, `Password` and `Comb` have their effect. A rich text value has no effect, and its plain text shows.
- A choice field with the flag `Combo` shows the name of its value. A list shows its options from `TI`, and the options of its value have a blue background.
- A push button shows its caption. A check box and a radio button show a mark when `AS` names a state that is not `Off`. Without `AS`, `V` names the state. `CA` of `MK` selects the mark: a tick, a circle, a cross, a diamond, a square or a star. The marks are paths, so they need no font.
- A signature field shows its border and its background only.
- `MK` gives the background, the border and the rotation of a widget. The width and the dashes of the border are those of `BS`, or those of `Border`. The styles `B` and `I` paint as `S`.
- A `FreeText` shows `Contents`. `C` is its background, and its border has the colour of its text. `RD` gives the space between the rectangle and the border. The module does not read `RC`, `DS` and `BE`. The line of a callout, `CL`, has no end mark.
- `Q` puts the text at the left, in the middle or at the right.
- A font that `AcroForm` does not have is a standard font, from its name: Helvetica, Times or Courier. A string `DA` with no font has Helvetica.
- Of the operators in `DA`, only the font and the colour of the text have an effect.
- A size of 0 in one line is the largest size, to 144 units, at which the line fits the field. In more lines it is from 4 to 12 units. A `FreeText` then has 12 units.
- A character that the font does not have does not show. The text stops at 65536 characters.
- The result has the cost of the reads. Each byte of the text uses 16, and it uses more in a composite font, which searches the characters of its collection. When the cost is more than the budget, the text does not show.

## Executable example

```fern test name=std-pdf-field-example
import "std/pdf/field";
import "std/pdf/read";
import "std/option";
import "std/result";
import "std/string";
import "std/utf8";

function main(): i32 {
  let form = "/AcroForm << /DA (/Helv 10 Tf 0 g) /Fields [4 0 R] >>";
  let file = "%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R " + form + " >>\nendobj\n" +
    "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
    "3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 99 99] /Annots [4 0 R] >>\nendobj\n" +
    "4 0 obj\n<< /Subtype /Widget /FT /Tx /V (Fern) /Rect [10 10 90 30] >>\nendobj\n" +
    "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else {
    return 1;
  };
  let Some(p) = d.page(0) else {
    return 2;
  };
  let all = d.annotations(p);
  let (drawn, _) = field.appearance(d, all[0], 100000i64);
  if !utf8.from_bytes_lossy(drawn.content).contains("<4665726e> Tj") { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module makes the content of form fields and text annotations that
// have no appearance.
import "core/cmp";
import "core/map";
import "std/f64";
import "std/hex";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/cmap";
import "std/pdf/font";
import "std/pdf/read";
import "std/result";
import "std/string";
import "std/utf8";

<<reads>>

<<operators>>

<<text>>

<<marks of buttons>>

<<fields>>

<<pub function appearance>>
```

### The keys of a field

```fern
<<reads>>=
// The flags of a field.
const MULTILINE: i32 = 4096;

const PASSWORD: i32 = 8192;

const RADIO: i32 = 32768;

const PUSH: i32 = 65536;

const COMBO: i32 = 131072;

const COMB: i32 = 16777216;

// The most parents of a field that the module reads.
const PARENTS: i32 = 32;

// A document with the dictionaries of one annotation, and the cost of the
// reads so far.
struct Source { d: read.Document, note: pdf.Object, form: pdf.Object, cost: i64 }

// The value of the key `key` of `o`.
function (own s: Source) get(o: pdf.Object, key: string): (Source, pdf.Object) {
  let (value, more) = s.d.get_with_cost(o, key);
  (Source { ...s, cost: s.cost + more }, value)
}

// The value of the key `key` of the annotation, of the fields above it,
// or of the form.
function (own s: Source) inherited(key: string): (Source, pdf.Object) {
  let at = s.note;
  for _ in 0..PARENTS {
    let (next, value) = s.get(at, key);
    s = next;
    if let pdf.Null = value {} else {
      return (s, value);
    }
    let (after, above) = s.get(at, "Parent");
    s = after;
    let pdf.Dict(_) = above else {
      break;
    };
    at = above;
  }
  let form = s.form;
  s.get(form, key)
}

// The text of the value `o`: a string, a name, or a number.
function text_of(o: pdf.Object): string {
  match o {
    pdf.Text(bytes) => read.text(bytes),
    pdf.Name(name) => name,
    pdf.Int(n) => n.to_string(),
    _ => "",
  }
}

// The text of the key `V`, which can be a stream.
function (own s: Source) value_text(): (Source, string) {
  let at = s.note;
  for _ in 0..PARENTS {
    if let pdf.Ref(number) = read.get(at, "V") {
      let (stream, more) = s.d.stream_with_cost(number, s.d.limit);
      s = Source { ...s, cost: s.cost + more };
      if let Ok(data) = stream {
        return (s, read.text(data.bytes));
      }
    }
    let (next, above) = s.get(at, "Parent");
    s = next;
    let pdf.Dict(_) = above else {
      break;
    };
    at = above;
  }
  let (last, value) = s.inherited("V");
  (last, text_of(value))
}

// The numbers of the array with the key `key` of `o`, and no numbers for
// a different value.
function (own s: Source) numbers(o: pdf.Object, key: string): (Source, f64[]) {
  let (next, value) = s.get(o, key);
  s = next;
  let out: f64[] = [];
  if let pdf.List(items) = value {
    for item in items {
      let (number, more) = s.d.resolved_with_cost(item);
      s = Source { ...s, cost: s.cost + more };
      out = out.append(read.real(number));
    }
  }
  (s, out)
}
```

### The operators of the content

```fern
<<operators>>=
// A number for a content stream.
function num(x: f64): string {
  if !(x.abs() < 1000000000.0) {
    return "0";
  }
  let digits = x.to_string_prec(4).trim_end_chars("0").trim_end_chars(".");
  if digits == "-0" { "0" } else { digits }
}

// The operator `name` with the operands `numbers`.
function op(numbers: [f64], name: string): string {
  let out = "";
  for n in numbers {
    out += num(n) + " ";
  }
  out + name + "\n"
}

// The operator that sets the colour `c` of a line or of an inside, or ""
// for a count of numbers that is no colour.
function color(c: [f64], line: bool): string {
  if c.len() == 1 {
    return op(c, if line { "G" } else { "g" });
  }
  if c.len() == 3 {
    return op(c, if line { "RG" } else { "rg" });
  }
  if c.len() == 4 { op(c, if line { "K" } else { "k" }) } else { "" }
}

// A rectangle: its left bottom corner and its size.
struct Area { x: f64, y: f64, w: f64, h: f64 }

// `a` with `by` less at each side.
function (a: Area) inset(by: f64): Area {
  Area { x: a.x + by, y: a.y + by, w: a.w - 2.0 * by, h: a.h - 2.0 * by }
}

function (a: Area) path(): string {
  op([a.x, a.y, a.w, a.h], "re")
}

function (a: Area) is_empty(): bool {
  !(a.w > 0.0) || !(a.h > 0.0)
}

// The path of the ellipse in `a`.
function (a: Area) ellipse(): string {
  // The length of the sides of a curve that is almost a quarter circle.
  let k = 0.5522847498;
  let (rx, ry) = (0.5 * a.w, 0.5 * a.h);
  let (x, y) = (a.x + rx, a.y + ry);
  op([x + rx, y], "m")
    + op([x + rx, y + k * ry, x + k * rx, y + ry, x, y + ry], "c")
    + op([x - k * rx, y + ry, x - rx, y + k * ry, x - rx, y], "c")
    + op([x - rx, y - k * ry, x - k * rx, y - ry, x, y - ry], "c")
    + op([x + k * rx, y - ry, x + rx, y - k * ry, x + rx, y], "c")
    + "h\n"
}

// A border: its width, and the operator of its dashes or "". An `under`
// border is only the line at the bottom.
struct Border { width: f64, dashes: string, under: bool }

// The border of the annotation, whose width is `usual` when the
// annotation has no width.
function (own s: Source) border(usual: f64): (Source, Border) {
  let note = s.note;
  let (next, style) = s.get(note, "BS");
  s = next;
  if let pdf.Dict(_) = style {
    let (one, width) = s.get(style, "W");
    let (two, kind) = one.get(style, "S");
    let (three, dashes) = two.numbers(style, "D");
    let name = read.name_of(kind);
    let wide = if let pdf.Null = width { 1.0 } else { read.real(width) };
    return (three, Border { width: wide, dashes: if name == "D" { dashed(if dashes.len() == 0 { [3.0] } else { dashes }) } else { "" }, under: name == "U" });
  }
  let (last, old) = s.numbers(note, "Border");
  (last, Border { width: if old.len() >= 3 { old[2] } else { usual }, dashes: "", under: false })
}

// The operator of the dashes `lengths`.
function dashed(lengths: f64[]): string {
  "[" + lengths.map((n: f64): string => num(n)).join(" ") + "] 0 d\n"
}

// The background `back` and the border `b` of the colour `line` in `a`.
// A round one is an ellipse.
function framed(a: Area, back: [f64], line: [f64], b: Border, round: bool): string {
  let out = "";
  let fill = color(back, false);
  if fill != "" {
    out += fill + (if round { a.ellipse() } else { a.path() }) + "f\n";
  }
  let stroke = color(line, true);
  let middle = a.inset(0.5 * b.width);
  if stroke == "" || !(b.width > 0.0) || middle.is_empty() {
    return out;
  }
  out += stroke + op([b.width], "w") + b.dashes;
  if b.under {
    return out + op([a.x, middle.y], "m") + op([a.x + a.w, middle.y], "l") + "S\n";
  }
  out + (if round { middle.ellipse() } else { middle.path() }) + "S\n"
}
```

### The lines of a text

```fern
<<text>>=
// The start of the text of a field: the name of its font, its size, and
// the operator of its colour.
struct Start { font: string, size: f64, color: string }

// What the string `da` sets.
function start_of(da: [u8]): Start {
  let s = Start { font: "Helv", size: 0.0, color: "0 g\n" };
  let at = 0;
  loop {
    let Some(next) = read.operation_at(da, at) else {
      break;
    };
    at = next.next;
    let n = next.operands.len();
    if next.operator == "Tf" && n >= 2 {
      s = Start { ...s, font: read.name_of(next.operands[n - 2]), size: read.real(next.operands[n - 1]).abs() };
    } else if next.operator == "g" || next.operator == "rg" || next.operator == "k" {
      let set = color(next.operands.map((o: pdf.Object): f64 => read.real(o)), false);
      s = Start { ...s, color: if set == "" { s.color } else { set } };
    }
  }
  s
}

// The dictionary of the standard font for a font with the name `name`.
function standard(name: string): pdf.Object {
  let lower = name.to_ascii_lower();
  let bold = lower.contains("bo");
  let base = if lower.starts_with("co") {
    if bold { "Courier-Bold" } else { "Courier" }
  } else if lower.starts_with("ti") {
    if bold { "Times-Bold" } else { "Times-Roman" }
  } else if bold {
    "Helvetica-Bold"
  } else {
    "Helvetica"
  };
  pdf.Dict([
    pdf.Entry { key: "Type", value: pdf.Name("Font") },
    pdf.Entry { key: "Subtype", value: pdf.Name("Type1") },
    pdf.Entry { key: "BaseFont", value: pdf.Name(base) },
    pdf.Entry { key: "Encoding", value: pdf.Name("WinAnsiEncoding") },
  ])
}

// One character of a text in a font. `width` is in units of the font
// size. A `newline` ends a line.
struct Glyph { code: u8[], width: f64, space: bool, newline: bool }

// The most characters of a text.
const CHARACTERS: i32 = 65536;

// The glyph of the character `point` in the font `f`, or `None` for a
// character that it does not have.
function glyph_of(f: font.Font, point: i32): Option[Glyph] {
  let code = f.code_for(point);
  if code.len() == 0 {
    return None;
  }
  let value = cmap.code_of(code);
  let width = if f.composite { f.wide(f.id(code.len(), value)) } else { f.width(value as i32) };
  Some(Glyph { code: code, width: width, space: point == 32, newline: false })
}

// The glyphs of `text` in the font `f`.
function glyphs_of(f: font.Font, text: string): Glyph[] {
  let out: Glyph[] = [];
  let known: Map[i32, Option[Glyph]] = Map { };
  // A carriage return and a line feed are one end.
  for c in text.replace("\r\n", "\n").chars() {
    if out.len() >= CHARACTERS {
      break;
    }
    let point = c as i32;
    let glyph = if let Some(before) = known.get(point) {
      before
    } else {
      match point {
        10 | 13 => Some(Glyph { code: [], width: 0.0, space: false, newline: true }),
        // A tab and a space that does not break a line.
        9 | 160 => glyph_of(f, 32),
        _ => glyph_of(f, point),
      }
    };
    known = known.insert(point, glyph);
    if let Some(g) = glyph {
      out = out.append(g);
    }
  }
  out
}

// The glyphs of a line from `from` to `to`, and their width in units of
// the font size. The spaces at its end have no width.
struct Line { from: i32, to: i32, width: f64 }

function line_of(g: [Glyph], from: i32, to: i32): Line {
  while to > from && g[to - 1].space {
    to -= 1;
  }
  let width = 0.0;
  for k in from..to {
    width += g[k].width;
  }
  Line { from: from, to: to, width: width }
}

// The lines of `g`. A line is not wider than `most`, which is in units of
// the font size, when it has more than one glyph.
function lines_of(g: [Glyph], most: f64): Line[] {
  let out: Line[] = [];
  let from = 0;
  let width = 0.0;
  // The start of the word at `k`.
  let word = 0;
  let k = 0;
  while k < g.len() {
    if g[k].newline {
      out = out.append(line_of(g, from, k));
      from = k + 1;
      word = from;
      width = 0.0;
    } else if g[k].space {
      width += g[k].width;
      word = k + 1;
    } else if k > from && width + g[k].width > most {
      let cut = if word > from { word } else { k };
      out = out.append(line_of(g, from, cut));
      from = cut;
      word = cut;
      width = 0.0;
      // The part of the word before `k` starts the next line.
      for j in cut..k + 1 {
        width += g[j].width;
      }
    } else {
      width += g[k].width;
    }
    k += 1;
  }
  out.append(line_of(g, from, g.len()))
}

// The operator that shows the glyphs of `l`.
function shown(g: [Glyph], l: Line): string {
  let bytes: u8[] = [];
  for k in l.from..l.to {
    bytes = bytes.concat(g[k].code);
  }
  "<" + hex.encode(bytes) + "> Tj\n"
}

// A text that is ready for a field: its font, its size, the operator of
// its colour and its place in a line, from `Q`.
struct Ready { font: font.Font, size: f64, color: string, side: i32 }

// The height of a line in units of the font size.
function (t: Ready) leading(): f64 {
  (t.font.ascent - t.font.descent).max(1.0)
}

// The x of a line of the width `w` in `a`.
function (t: Ready) across(a: Area, w: f64): f64 {
  if t.side == 1 {
    return a.x + 0.5 * (a.w - w);
  }
  if t.side == 2 { a.x + a.w - w } else { a.x }
}

// The line `l` with its baseline at `y`.
function (t: Ready) line(g: [Glyph], l: Line, a: Area, y: f64, size: f64): string {
  if l.to == l.from {
    return "";
  }
  op([1.0, 0.0, 0.0, 1.0, t.across(a, l.width * size), y], "Tm") + shown(g, l)
}

// The y of the baseline of a line in the middle of `a`.
function (t: Ready) middle(a: Area, size: f64): f64 {
  a.y + 0.5 * a.h - 0.5 * (t.font.ascent + t.font.descent) * size
}

// The operators of a text object with the content `inside`.
function (t: Ready) object(size: f64, inside: string): string {
  if inside == "" {
    return "";
  }
  "BT\n" + t.color + "/F " + op([size], "Tf") + inside + "ET\n"
}

// The content of `text` in one line in the middle of `a`.
function (t: Ready) one_line(text: string, a: Area): string {
  let g = glyphs_of(t.font, text).filter((c: Glyph): bool => !c.newline);
  let l = line_of(g, 0, g.len());
  let size = t.size;
  if !(size > 0.0) {
    size = (a.h / t.leading()).min(144.0);
    if l.width * size > a.w {
      size = a.w / l.width;
    }
  }
  t.object(size, t.line(g, l, a, t.middle(a, size), size))
}

// The sizes of a text with no size of its own that has more than one
// line.
const LARGEST: f64 = 12.0;

const SMALLEST: f64 = 4.0;

// The content of `text` in lines from the top of `a`.
function (t: Ready) many_lines(text: string, a: Area): string {
  let g = glyphs_of(t.font, text);
  let size = if t.size > 0.0 { t.size } else { LARGEST };
  let all = lines_of(g, a.w / size);
  while !(t.size > 0.0) && size > SMALLEST && all.len() as f64 * size * t.leading() > a.h {
    size -= 1.0;
    all = lines_of(g, a.w / size);
  }
  let out = "";
  let y = a.y + a.h - t.font.ascent * size;
  for l in all {
    // A line that is all below the field does not show.
    if y + t.font.ascent * size < a.y {
      break;
    }
    out += t.line(g, l, a, y, size);
    y -= t.leading() * size;
  }
  t.object(size, out)
}

// The content of `text` in `cells` cells with the same width. Each has
// one character in its middle.
function (t: Ready) in_cells(text: string, cells: i32, a: Area): string {
  let g = glyphs_of(t.font, text).filter((c: Glyph): bool => !c.newline);
  let wide = a.w / (cells as f64);
  let size = if t.size > 0.0 { t.size } else { (a.h / t.leading()).min(144.0) };
  let free = (cells - g.len()).max(0);
  let first = if t.side == 1 { free / 2 } else if t.side == 2 { free } else { 0 };
  let centred = Ready { ...t, side: 1 };
  let out = "";
  for k in 0..g.len().min(cells) {
    let cell = Area { ...a, x: a.x + (first + k) as f64 * wide, w: wide };
    out += centred.line(g, Line { from: k, to: k + 1, width: g[k].width }, cell, t.middle(a, size), size);
  }
  t.object(size, out)
}
```

### The marks of buttons

A file names the mark of a check box as a character of the font ZapfDingbats. A reader does not always have that font, so the module draws each of the marks that programs use.

```fern
<<marks of buttons>>=
// The path of the polygon with the points `points` in the square `a`. A
// point is from 0 to 1 across and up.
function polygon(a: Area, points: [f64]): string {
  let out = "";
  for k in 0..points.len() / 2 {
    out += op([a.x + points[2 * k] * a.w, a.y + points[2 * k + 1] * a.h], if k == 0 { "m" } else { "l" });
  }
  out + "h\n"
}

// The mark `kind` in the middle of `a`: a character of ZapfDingbats.
function mark(kind: string, a: Area, size: f64): string {
  let whole = a.w.min(a.h);
  let side = if size > 0.0 { size.min(whole) } else { whole };
  let b = Area { x: a.x + 0.5 * (a.w - side), y: a.y + 0.5 * (a.h - side), w: side, h: side };
  let path = match kind {
    "l" => b.inset(0.22 * side).ellipse(),
    "8" => polygon(b, [0.15, 0.25, 0.25, 0.15, 0.5, 0.4, 0.75, 0.15, 0.85, 0.25, 0.6, 0.5, 0.85, 0.75, 0.75, 0.85, 0.5, 0.6, 0.25, 0.85, 0.15, 0.75, 0.4, 0.5]),
    "u" => polygon(b, [0.5, 0.1, 0.85, 0.5, 0.5, 0.9, 0.15, 0.5]),
    "n" => b.inset(0.2 * side).path(),
    "H" => polygon(b, [0.5, 0.92, 0.606, 0.606, 0.937, 0.602, 0.671, 0.404, 0.77, 0.088, 0.5, 0.28, 0.23, 0.088, 0.329, 0.404, 0.063, 0.602, 0.394, 0.606]),
    _ => polygon(b, [0.12, 0.47, 0.25, 0.55, 0.4, 0.34, 0.8, 0.88, 0.88, 0.82, 0.42, 0.12]),
  };
  path + "f\n"
}
```

### Widgets and text annotations

```fern
<<fields>>=
// A content stream and its resources.
pub struct Drawn { content: u8[], resources: pdf.Object }

// The dictionary of the font `name` of the form, or of a standard font.
// The first part is the value for the resources: a reference when the
// form has one.
function (own s: Source) font_named(name: string): (Source, pdf.Object, pdf.Object) {
  let form = s.form;
  let (one, resources) = s.get(form, "DR");
  let (two, fonts) = one.get(resources, "Font");
  let value = read.get(fonts, name);
  let (three, dict) = two.get(fonts, name);
  if let pdf.Dict(_) = dict {
    return (three, value, dict);
  }
  let usual = standard(name);
  (three, usual, usual)
}

// The text state of the annotation, and the value of its font for the
// resources.
function (own s: Source) ready(budget: i64): (Source, Ready, pdf.Object) {
  let (one, da) = s.inherited("DA");
  let start = start_of(cmap.string_of(da));
  let (two, side) = one.inherited("Q");
  let (three, value, dict) = two.font_named(start.font);
  let left = budget - three.cost;
  let (f, after) = font.font_of(three.d, dict, left);
  let next = Source { ...three, cost: three.cost + left - after };
  (next, Ready { font: f, size: start.size, color: start.color, side: read.int_of(side, 0) }, value)
}

// One option of a choice field: the value that the file stores, and the
// name that a person sees.
struct Choice { value: string, name: string }

// The options of a choice field.
function (own s: Source) choices(): (Source, Choice[]) {
  let (next, value) = s.inherited("Opt");
  s = next;
  let out: Choice[] = [];
  let pdf.List(items) = value else {
    return (s, out);
  };
  for item in items {
    let (one, more) = s.d.resolved_with_cost(item);
    s = Source { ...s, cost: s.cost + more + 1i64 };
    if let pdf.List(pair) = one {
      if pair.len() >= 2 {
        let (first, second) = s.d.resolved_with_cost(pair[0]);
        let (third, fourth) = s.d.resolved_with_cost(pair[1]);
        s = Source { ...s, cost: s.cost + second + fourth };
        out = out.append(Choice { value: text_of(first), name: text_of(third) });
      }
    } else {
      out = out.append(Choice { value: text_of(one), name: text_of(one) });
    }
  }
  (s, out)
}

// The values of a choice field: the text of `V`, or each text of the
// array `V`.
function (own s: Source) chosen(): (Source, string[]) {
  let (next, value) = s.inherited("V");
  s = next;
  let pdf.List(items) = value else {
    let text = text_of(value);
    return (s, if text == "" { [] } else { [text] });
  };
  let out: string[] = [];
  for item in items {
    let (one, more) = s.d.resolved_with_cost(item);
    s = Source { ...s, cost: s.cost + more + 1i64 };
    out = out.append(text_of(one));
  }
  (s, out)
}

// The colour behind a chosen option of a list.
const CHOSEN: f64[] = [0.6, 0.757, 0.855];

// The content of a list with the options `all` from the option `top`.
function (t: Ready) list(all: [Choice], values: string[], top: i32, a: Area): string {
  let size = if t.size > 0.0 { t.size } else { LARGEST };
  let high = t.leading() * size;
  let out = "";
  let y = a.y + a.h - high;
  let k = top.max(0);
  while k < all.len() && y + high > a.y {
    let row = Area { ...a, y: y, h: high };
    if values.contains(all[k].value) || values.contains(all[k].name) {
      out += color(CHOSEN, false) + row.path() + "f\n";
    }
    let sized = Ready { ...t, size: size };
    out += sized.one_line(all[k].name, row.narrowed());
    y -= high;
    k += 1;
  }
  out
}

// `a` with the space of a text at its left and its right.
function (a: Area) narrowed(): Area {
  Area { ...a, x: a.x + 2.0, w: a.w - 4.0 }
}

// The content inside the border of a widget, and the font of its text or
// `Null`.
struct Inside { content: string, font: pdf.Object }

const EMPTY: Inside = Inside { content: "", font: pdf.Null };

// The content of a button: a caption or a mark. `look` is its `MK`
// dictionary.
function (own s: Source) button(flags: i32, look: pdf.Object, a: Area, budget: i64): (Source, Inside) {
  let (one, caption) = s.get(look, "CA");
  let text = text_of(caption);
  if (flags & PUSH) != 0 {
    if text == "" {
      return (one, EMPTY);
    }
    let (two, t, value) = one.ready(budget);
    let centred = Ready { ...t, side: 1 };
    let last = two.spent_on(text, t.font);
    return if last.cost > budget { (last, EMPTY) } else { (last, Inside { content: centred.one_line(text, a.narrowed()), font: value }) };
  }
  let note = one.note;
  let (two, state) = one.get(note, "AS");
  let (three, held) = two.inherited("V");
  let name = if read.name_of(state) != "" { read.name_of(state) } else { read.name_of(held) };
  if name == "" || name == "Off" {
    return (three, EMPTY);
  }
  let (four, da) = three.inherited("DA");
  let start = start_of(cmap.string_of(da));
  let usual = if (flags & RADIO) != 0 { "l" } else { "4" };
  (four, Inside { ...EMPTY, content: start.color + mark(if text == "" { usual } else { text }, a, start.size) })
}

// The content of a choice field: the options of a list, or the value of a
// combo box.
function (own s: Source) choice(flags: i32, a: Area, budget: i64): (Source, Inside) {
  let (one, all) = s.choices();
  let (two, values) = one.chosen();
  let (three, t, value) = two.ready(budget);
  if (flags & COMBO) == 0 {
    let (four, top) = three.inherited("TI");
    let text = all.map((c: Choice): string => c.name).join("");
    let last = four.spent_on(text, t.font);
    return if last.cost > budget { (last, EMPTY) } else { (last, Inside { content: t.list(all, values, read.int_of(top, 0), a), font: value }) };
  }
  let text = if values.len() > 0 { values[0] } else { "" };
  for c in all {
    if c.value == text {
      text = c.name;
      break;
    }
  }
  let last = three.spent_on(text, t.font);
  if last.cost > budget { (last, EMPTY) } else { (last, Inside { content: t.one_line(text, a.narrowed()), font: value }) }
}

// The content of a text field.
function (own s: Source) text_field(flags: i32, a: Area, budget: i64): (Source, Inside) {
  let (one, text) = s.value_text();
  if text == "" {
    return (one, EMPTY);
  }
  let (two, t, value) = one.ready(budget);
  let (three, most) = two.inherited("MaxLen");
  let cells = read.int_of(most, 0);
  let last = three.spent_on(text, t.font);
  if last.cost > budget {
    return (last, EMPTY);
  }
  let content = if (flags & PASSWORD) != 0 {
    t.one_line("*".repeat(text.chars().len().min(CHARACTERS)), a.narrowed())
  } else if (flags & MULTILINE) != 0 {
    t.many_lines(text, a.inset(2.0))
  } else if (flags & COMB) != 0 && cells > 0 && cells <= CHARACTERS {
    t.in_cells(text, cells, a)
  } else {
    t.one_line(text, a.narrowed())
  };
  (last, Inside { content: content, font: value })
}

// The content of a field of the kind `kind`.
function (own s: Source) inside(kind: string, flags: i32, look: pdf.Object, a: Area, budget: i64): (Source, Inside) {
  match kind {
    "Btn" => s.button(flags, look, a, budget),
    "Ch" => s.choice(flags, a, budget),
    "Tx" => s.text_field(flags, a, budget),
    _ => (s, EMPTY),
  }
}

// `s` after the work for the characters of `text` in the font `f`. A
// composite font searches its collection for each character.
function (own s: Source) spent_on(text: string, f: font.Font): Source {
  Source { ...s, cost: s.cost + (16 + f.ids.points.len() / 8) as i64 * (text.len() as i64) }
}

// The operator that turns a widget by `turn` quarters of a circle to the
// left in the rectangle `box`, and its area before that.
function turned(box: read.Box, turn: i32): (string, Area) {
  let (w, h) = (box.right - box.left, box.top - box.bottom);
  if turn == 1 {
    return (op([0.0, 1.0, -1.0, 0.0, box.right, box.bottom], "cm"), Area { x: 0.0, y: 0.0, w: h, h: w });
  }
  if turn == 2 {
    return (op([-1.0, 0.0, 0.0, -1.0, box.right, box.top], "cm"), Area { x: 0.0, y: 0.0, w: w, h: h });
  }
  if turn == 3 {
    return (op([0.0, -1.0, 1.0, 0.0, box.left, box.top], "cm"), Area { x: 0.0, y: 0.0, w: h, h: w });
  }
  ("", Area { x: box.left, y: box.bottom, w: w, h: h })
}

// The content `inside` with the font `value`, in a clip to `a`.
function drawn(before: string, a: Area, inside: string, value: pdf.Object): Drawn {
  let resources = pdf.Dict([pdf.Entry { key: "Font", value: pdf.Dict([pdf.Entry { key: "F", value: value }]) }]);
  let content = if inside == "" { before } else { before + a.path() + "W n\n" + inside };
  Drawn { content: content.bytes(), resources: resources }
}

// The content of the widget in `box`.
function (own s: Source) widget(box: read.Box, budget: i64): (Source, Drawn) {
  let note = s.note;
  let (one, kind) = s.inherited("FT");
  let (two, flags) = one.inherited("Ff");
  let (three, look) = two.get(note, "MK");
  let (four, turn) = three.get(look, "R");
  let (five, back) = four.numbers(look, "BG");
  let (six, line) = five.numbers(look, "BC");
  let (seven, b) = six.border(1.0);
  let (name, bits) = (read.name_of(kind), read.int_of(flags, 0));
  let quarter = (read.int_of(turn, 0) / 90 % 4 + 4) % 4;
  let (matrix, a) = turned(box, quarter);
  let round = name == "Btn" && (bits & RADIO) != 0;
  let frame = matrix + framed(a, back, line, b, round);
  let inner = a.inset(if line.len() > 0 { b.width.max(0.0) } else { 0.0 });
  if inner.is_empty() {
    return (seven, drawn(frame, a, "", pdf.Null));
  }
  let (last, held) = seven.inside(name, bits, look, inner, budget);
  (last, drawn(frame, inner, held.content, held.font))
}

// The background `back` and the border `b` of a text annotation in `a`,
// with its line to the point that it is about. `line` is the operator of
// the colour: that of an inside in upper case.
function note_frame(a: Area, back: [f64], line: string, b: Border, points: [f64]): string {
  let fill = color(back, false);
  let whole = if fill == "" { "" } else { fill + a.path() + "f\n" };
  let middle = a.inset(0.5 * b.width);
  if !(b.width > 0.0) || middle.is_empty() {
    return whole;
  }
  let pen = line + op([b.width], "w");
  if points.len() >= 4 {
    for k in 0..points.len() / 2 {
      pen += op([points[2 * k], points[2 * k + 1]], if k == 0 { "m" } else { "l" });
    }
    pen += "S\n";
  }
  pen + whole + b.dashes + middle.path() + "S\n"
}

// The content of the `FreeText` annotation in `box`.
function (own s: Source) free_text(box: read.Box, budget: i64): (Source, Drawn) {
  let note = s.note;
  let (one, back) = s.numbers(note, "C");
  let (two, b) = one.border(1.0);
  let (three, rd) = two.numbers(note, "RD");
  let (four, points) = three.numbers(note, "CL");
  let (five, contents) = four.get(note, "Contents");
  let (six, t, value) = five.ready(budget);
  let whole = turned(box, 0).1;
  let a = if rd.len() == 4 { Area { x: whole.x + rd[0], y: whole.y + rd[1], w: whole.w - rd[0] - rd[2], h: whole.h - rd[1] - rd[3] } } else { whole };
  if a.is_empty() {
    return (six, drawn("", a, "", pdf.Null));
  }
  let out = note_frame(a, back, t.color.to_ascii_upper(), b, points);
  let inner = a.inset(b.width.max(0.0) + 2.0);
  if inner.is_empty() {
    return (six, drawn(out, a, "", pdf.Null));
  }
  let text = text_of(contents);
  let sized = Ready { ...t, size: if t.size > 0.0 { t.size } else { LARGEST } };
  let last = six.spent_on(text, t.font);
  if last.cost > budget {
    return (last, drawn(out, a, "", pdf.Null));
  }
  (last, drawn(out, inner, sized.many_lines(text, inner), value))
}
```

### `appearance`

```fern
<<pub function appearance>>=
// The kinds of annotations that `appearance` is for.
pub const KINDS: string[] = ["FreeText", "Widget"];

// The content for the annotation `a` of `d`, which has no appearance, and
// the cost of the reads. With a budget below 0, there is no content.
pub function appearance(d: read.Document, a: read.Annotation, budget: i64): (Drawn, i64) {
  let none = Drawn { content: [], resources: pdf.Null };
  if budget < 0i64 || !KINDS.contains(a.kind) {
    return (none, 0i64);
  }
  let (looks, first) = d.get_with_cost(a.dict, "AP");
  if let pdf.Null = read.get(looks, "N") {} else {
    return (none, first);
  }
  let (root, second) = d.get_with_cost(pdf.Dict(d.trailer), "Root");
  let (form, third) = d.get_with_cost(root, "AcroForm");
  let s = Source { d: d, note: a.dict, form: form, cost: first + second + third };
  let (after, out) = if a.kind == "Widget" { s.widget(a.box, budget) } else { s.free_text(a.box, budget) };
  (out, after.cost)
}
```
