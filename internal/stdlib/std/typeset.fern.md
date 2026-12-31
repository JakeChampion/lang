# Typesetting

This module sets the text of a paragraph in lines. It gives the text of each line, and the place of each glyph on the line.

## Model

A program that shows a paragraph has a text, one or more fonts, and a width. It must know which glyphs to draw, where each line ends, and where each glyph goes.

Four modules give the parts of the answer. `std/shape` gives the glyphs of a text and their advances. `std/linebreak` gives the places where a line can end. `std/hyphen` gives the places where a word can break. `std/paragraph` chooses the ends of the lines as TeX does. This module puts the four together.

A `Face` is a font at a size, for the text of one script. `face(font, script, size)` makes it. The size is the count of the units of the program for each em of the font. Each width that the module gives is in these units.

A unit can be a pixel, a part of a pixel, or a point. A small unit gives exact places: with a unit of 1/64 of a pixel, a face of 16 pixels has the size 1024.

A face holds a shaper of `std/shape`, with the prepared lookups of the font. Make each face one time, and use it for each paragraph of the text.

A `Text` is the text of one paragraph in parts, and each part has a face. `text()` gives an empty text, and `add(part, face)` adds a part. The face is an index in the list of faces that `prepare` gets.

A `Text` can have more than text. `add_box(face, width, ascent, descent)` adds a box: a picture or a different object that is in the line. `spaced(by)` gives each character of the parts that come next more space after it, as `letter-spacing` of CSS does. `joined(true)` starts parts in which no line ends, as `white-space: nowrap` of CSS does, and `joined(false)` ends them.

`add_across(part, face, width)` puts a short text, such as the number of a month, on a horizontal line of its own across a vertical line. `held(from, width)` makes a group of the text from the byte `from` to the end of the text. No line ends in a group, and it is `width` units wide or more. A program can thus put a small text above a word, as a `ruby` element of HTML does. `width_of(from, to)` of a `Prepared` gives the width of a part of the text.

`prepare(text, faces, options)` does the work that does not change with the width of the lines. It shapes each part, it finds each place where a line can end, and it makes the list of items that `std/paragraph` reads. Its result is a `Prepared`.

A document has most of its words many times. `prepare_with(text, faces, options, known, ids)` gives the result of `prepare`, and it shapes each different word one time only. `known` is a store of words. `words()` gives an empty store. The call gives the store back with the new words, and the program gives it to the call for the next paragraph. `ids[k]` is a number for `faces[k]`: two faces that are not the same must have different numbers for one store.

`lines(widths)` of a `Prepared` chooses the lines. The line `k` has the width `widths[k]`, and each line after the last width has the last width. Thus a list of one width gives a column. A list of more widths gives lines around a picture, or a first line that is indented. A `Line` tells which bytes of the text the line has, the width of the line, and the largest ascent and descent of its faces.

`glyphs(line)` of a `Prepared` gives the glyphs of a line from left to right, and the place of each. A place is the distance of the origin of the glyph from the start of the line and from the baseline.

A text can have words from right to left, such as Hebrew or Arabic words, and words from left to right. `prepare` gets the level of each character from `std/bidi`. The lines are chosen in the order of the text. Then `glyphs` puts the words of each line in the order in which a person reads them, as the Unicode Bidirectional Algorithm tells.

`add_scripts(text, faces, face)` of a `Text` adds a text with letters of more than one script. Each part of one script tries `face` first when that face has the script, and then the other faces of the script. A character that the font of the face does not have gets the first face whose font has it. Thus a second font can give the characters that the first font does not have.

A Japanese or a Chinese book can have vertical lines. `vertical_face(font, script, size)` makes a face for them. A width is then the length of a line from the top to the bottom. The lines go from right to left on the page. A character such as a kana stays upright, and a letter of Latin turns by 90 degrees clockwise. `stays_upright` of `std/shape` selects between the two.

A mark goes with the character before it. A vertical line has a center line in place of a baseline. The middle of each face is on it. Thus a line with one face has the same ascent and descent. In a `Glyphs`, `xs[k]` goes down from the start of the line, and `ys[k]` goes to the right from the center line. `sides[k]` tells which glyphs turn.

`Options.direction` is the direction of the paragraph: `bidi.Ltr`, `bidi.Rtl`, or `bidi.Auto` for the direction of its first strong letter. A `Line` has `rtl` when its paragraph goes from right to left. The program puts the right end of such a line at the right edge of the column.

A program can call `lines` many times for one `Prepared`. When the size of all the text changes, the program does not have to shape the text again. A paragraph that is prepared with the size 1000 has widths in units of 1/1000 of an em. For a column of 600 pixels and a text of 20 pixels, the width of a line is 30000 of these units. For a text of 24 pixels it is 25000. The program multiplies each place by the size of the text in pixels and divides by 1000.

With `justify`, each line but the last has the full width, and the spaces of a line become wider or narrower. A line of Chinese or Japanese text gets space between its characters. Without it, the spaces keep their width, and the lines have different widths. In the two modes, the module looks at the full paragraph before it chooses a line. It prefers lines whose spaces change by the same small amount, and it prefers few hyphens.

A line can end at a space, after a hyphen of the text, at a soft hyphen, and at each other place that `std/linebreak` gives. With `patterns`, a line can end in a word also, and such a line gets the hyphen of its face. A line that ends at a soft hyphen gets that hyphen also. The line feed and each other character that ends a line start a new line.

## Contracts

- All the faces of a paragraph are for horizontal lines, or all of them are for vertical lines.
- On a vertical line, each digit is on its side. `add_across` puts two or more digits side by side and upright.
- A face has one font and one script. For a part that `add` gives, the module does not use a second font: a character that the font does not have gets the glyph 0 of the font. `add_scripts` selects the face of each character from the faces.
- The shaper of a face shapes in the direction of its script, and the level of a character gives the direction on the line. A program gives the text of each script a face of that script. The digits in an Arabic or Hebrew text stay in the face of that text.
- A bracket at a level from right to left shows its mirror. For a face whose script has the other direction, the module changes the character to its mirror before the shaper gets it. The font must have the two brackets.
- The width that `held` gives is the least width of its group. A group that is wider keeps its width. A character that ends a line does so in a group also.
- A line feed starts a new paragraph for the direction. With `bidi.Auto`, each such paragraph has the direction of its own first strong letter.
- A text with no character from U+0590 has no level, unless the direction is `bidi.Rtl`. The module then does no work for the direction.
- The spaces of a justified line change in a line from right to left also. The module does not make an Arabic line wider with kashidas.
- A line does not show the spaces at its end. It does not show the spaces at its start. But it shows the spaces at the start of the paragraph and those after a mandatory break. No line ends in such spaces.
- A tab has no width when a line can end after it. A program that uses tab stops replaces each tab before it adds the text.
- A word is a sequence of letters and combining marks. The patterns of `Options` break a word of each face.
- A word does not break in a ligature. A face whose font has no hyphen has no break in a word: the hyphen is U+2010 or, without it, U+002D.
- In a justified line, space goes between two characters of Chinese or Japanese text where a line can end. Thus no space goes before a comma, and the characters do not come nearer to each other.
- `lines` first uses the parameters of `Options.breaks`. When they give no set of lines, the module permits each line that is not too wide, with spaces of each width. A line is wider than its place only when a part of the text with no place to break is wider.
- The ascent and the descent of a face are those of the `hhea` table of its font. In a face for vertical lines, each of the two is one half of their sum. A line with no glyph has those of the face of its text.
- A box is the character U+FFFC of `Text.text`. A line can end before a box and after it. A box gives its ascent and its descent to its line only when they are larger than those of the faces of the line. Its glyph in `glyphs` is a negative number.
- A width, an ascent or a descent of a box that is negative is 0.
- The space of `spaced` goes after each glyph that has an advance. Thus a mark gets none, and a ligature gets it one time. The module does not stop the ligatures of a part with such a space. An advance with a negative space is not less than 0.
- A space of the text in a part of `joined(true)` does not change its width in a justified line. A character that ends a line does so in such a part also.
- A part whose face is not in the list has no glyph and no width. A text with no part has no line, and a call of `lines` with no width gives no line.
- Bytes of a part that are not UTF-8 become U+FFFD when `add` gets them. The offsets of a `Line` and of a glyph are byte offsets in `Text.text`.
- A width or a place is not more than 0x3fffffff units.
- `prepare_with` uses its store only for a face whose shaper gives `true` for `has_words_apart`, and only for text in the direction of the script. It shapes the other text as `prepare` does. The number of a face is not negative. A face with no number in `ids` does not use the store.
- A store of words has 65536 words at most, or 1 MiB of text, when a part of the text starts. A store with more words starts again with no word.
- The time of `prepare` increases in proportion to the length of the text, and most of it is the time of `std/shape`. The time of `lines` is that of `std/paragraph` for one item for each word and each space. The options limit the active breaks to 256. Thus the time of `lines` also increases in proportion to the length of the text at the most.

## Executable example

```fern test name=std-typeset-example
import "std/base64";
import "std/truetype";
import "std/typeset";

// A font with no outlines: a space of 250 units, a hyphen of 300 units, and
// the letters `a`, `b` and `c` of 500 units each. An em has 1000 units.
// `scripts/gen-typeset-vectors.py --example` makes it.
const FONT: string = "AAEAAAAHAEAAAgAwY21hcABBAO0AAAEMAAAARGdseWYAAAAAAAABYAAAAAFoZWFkXxZA4AAAAHwAAAA2aGhlYQMiATEAAAC0AAAAJGhtdHgFFAAAAAAA+AAAABRsb2NhAAAAAAAAAVAAAAAObWF4cAAHAAIAAADYAAAAIAABAAAAAQAABJgvyV8PPPUAAwPoAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAwACAAAAAAAAAAEAAAMg/zgAAAH0AAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAEAAEAAAAGAAAAAAAAAAAAAgAAAAAAAAAAAAAAAAAAAAAA+gAAAPoAAAEsAAAB9AAAAAAAAAAAAAIAAAADAAAAFAADAAEAAAAUAAQAMAAAAAgACAACAAAAIAAtAGP//wAAACAALQBh////4f/V/6IAAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";

function main(): i32 {
  let Ok(bytes) = base64.decode(FONT) else {
    return 1;
  };
  let Some(font) = truetype.parse(bytes) else {
    return 2;
  };
  // One unit of the program is 1/1000 of an em.
  let faces = [typeset.face(font, "latn", 1000)];
  let p = typeset.prepare(typeset.text().add("abc abc abc abc", 0), faces, typeset.options());
  // Two words and a space have 3250 units.
  let lines = p.lines([3250]);
  if (lines.len() != 2 || lines[0].to != 7 || lines[1].from != 8 || lines[0].width != 3250) {
    return 3;
  }
  // In a line of 3500 units the space is 250 units wider, and the second
  // word starts at 2000 units. The last line is not justified.
  let wide = p.lines([3500]);
  let g = p.glyphs(wide[0]);
  if (g.glyphs.len() != 6 || g.xs[3] != 2000 || wide[1].width != 3250) {
    return 4;
  }
  // The same paragraph gives lines of each width with no new shaping.
  return if (p.lines([1500]).len() == 4 && p.lines([9000]).len() == 1) { 0 } else { 5 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<pub struct Face>>

<<pub struct Text>>

<<pub struct Options>>

<<the levels of a text>>

<<the glyphs of a text>>

<<the places where a line can end>>

<<the items of a paragraph>>

<<pub struct Prepared>>

<<pub struct Line>>

<<pub struct Glyphs>>
```

### Module introduction

```fern
<<module introduction>>=
// This module sets the text of a paragraph in lines. It shapes the text,
// finds the places where a line can end, and gives the glyphs of each line
// with their places.
import "std/array";
import "std/bidi";
import "std/hyphen";
import "std/i32";
import "std/linebreak";
import "std/option";
import "std/paragraph";
import "std/shape";
import "std/truetype";
import "std/unicode";
import "std/utf8";

// The largest width of a part of a line, and the largest offset of a glyph.
const LIMIT: i64 = 0x3fffffffi64;

// The kinds of a place where a line can end.
const BREAK: i32 = 0;

const MANDATORY: i32 = 1;

const HYPHENATION: i32 = 2;
```

### A face

```fern
<<pub struct Face>>=
// A font at a size, with the shaper of the font for one script. `size` is
// the count of the units of the program for each em of the font: each width
// and each place that the module gives is in these units.
//
// A face for vertical lines has in `down` the shaper of the characters
// that stay upright. A face for horizontal lines has no shaper there.
pub struct Face { shaper: shape.Shaper, size: i32, down: shape.Shaper[] }

// The face of `font` at `size` for the script `script`, the OpenType tag of
// the script of the text, such as "latn". Make a face one time and use it
// for each paragraph: the shaper of a face holds the prepared lookups of the
// font.
pub function face(font: truetype.Font, script: string, size: i32): Face {
  return Face { shaper: shape.shaper(font, script), size: size, down: [] };
}

// `face` for vertical lines. All the faces of a paragraph are for vertical
// lines, or all of them are for horizontal lines.
pub function vertical_face(font: truetype.Font, script: string, size: i32): Face {
  return Face { ...face(font, script, size), down: [shape.vertical_shaper(font, script)] };
}

function is_vertical(f: Face): bool {
  return f.down.len() > 0;
}

// How far the middle of `f` is above its baseline: the middle is on the
// center line of a vertical line. It is 0 in a face for horizontal lines.
function middle_of(f: Face): i32 {
  return if is_vertical(f) { scaled(f.shaper.font.ascender + f.shaper.font.descender, f) / 2 } else { 0 };
}

// The ascent and the descent of `f`: from the center line, each of them is
// one half of the height in a face for vertical lines.
function heights_of(f: Face): (i32, i32) {
  let ascent = scaled(f.shaper.font.ascender, f);
  let descent = scaled(-f.shaper.font.descender, f);
  if !is_vertical(f) {
    return (ascent, descent);
  }
  let half = clamped(ascent as i64 + descent as i64) / 2;
  return (half, half);
}
```

### The text of a paragraph

One string has all the parts, so that a place where a line can end is found with the text on its two sides. A line can end between two parts, and a word can have letters of two faces.

```fern
<<pub struct Text>>=
// The text of a paragraph. The part `k` ends at the byte `ends[k]` of
// `text`, and `faces[k]` is the index of its face.
//
// `tracks[k]` is the space after each character of the part. A line does
// not end in a part with `whole[k]`. `boxes[k]` is the number of the box
// of a part that is a box, or -1. `sizes` has the width, the ascent and
// the descent of each box. `track` and `unbroken` are the values for the
// parts that come next. `groups` has the first byte, the end and the
// width of each group of `held`. `across[k]` is the width of a part of
// `add_across`, or 0.
pub struct Text { text: string, ends: i32[], faces: i32[], tracks: i32[], whole: bool[], boxes: i32[], sizes: i32[], track: i32, unbroken: bool, groups: i32[], across: i32[] }

// A text with no part.
pub function text(): Text {
  return Text { text: "", ends: [], faces: [], tracks: [], whole: [], boxes: [], sizes: [], track: 0, unbroken: false, groups: [], across: [] };
}

// `true` when a new part with the face `face` continues the last part of
// `t`.
function continues(t: Text, face: i32): bool {
  let last = t.ends.len() - 1;
  return last >= 0 && t.faces[last] == face && t.boxes[last] < 0 && t.tracks[last] == t.track && t.whole[last] == t.unbroken && t.across[last] == 0;
}

// `t` with `part` after it, in the face `face` of the list of faces. Bytes
// of `part` that are not UTF-8 become U+FFFD.
pub function (own t: Text) add(part: string, face: i32): Text {
  if part.len() == 0 {
    return t;
  }
  let all = t.text + utf8.from_bytes_lossy(part.as_bytes());
  if continues(t, face) {
    return Text { ...t, text: all, ends: t.ends.with(t.ends.len() - 1, all.len()) };
  }
  return Text { ...t, text: all, ends: t.ends.append(all.len()), faces: t.faces.append(face), tracks: t.tracks.append(t.track), whole: t.whole.append(t.unbroken), boxes: t.boxes.append(-1), across: t.across.append(0) };
}

// `t` in which each character of the parts that come next has `by` units
// more after it. A negative number brings the characters nearer.
pub function (own t: Text) spaced(by: i32): Text {
  return Text { ...t, track: clamped(by as i64) };
}

// `t` in which, with `on`, no line ends in the parts that come next. A
// line can end before the first of these parts and after the last of them.
pub function (own t: Text) joined(on: bool): Text {
  return Text { ...t, unbroken: on };
}

// `t` with `part` after it on a horizontal line of its own, which goes
// across a vertical line. The part is `width` units long in the vertical
// line, and no line ends in it. With a face for horizontal lines, the
// result is that of `add`.
pub function (own t: Text) add_across(part: string, face: i32, width: i32): Text {
  if part.len() == 0 {
    return t;
  }
  let all = t.text + utf8.from_bytes_lossy(part.as_bytes());
  return Text { ...t, text: all, ends: t.ends.append(all.len()), faces: t.faces.append(face), tracks: t.tracks.append(0), whole: t.whole.append(true), boxes: t.boxes.append(-1), across: t.across.append(size_of(width).max(1)) };
}

// `t` in which the text from the byte `from` of `t.text` to its end is a
// group: no line ends in it, and it is `width` units wide or more. The
// text of the group is after each other group.
pub function (own t: Text) held(from: i32, width: i32): Text {
  let n = t.groups.len();
  let start = if n > 0 { from.max(t.groups[n - 2]) } else { from.max(0) };
  if start >= t.text.len() {
    return t;
  }
  return Text { ...t, groups: t.groups.append(start).append(t.text.len()).append(size_of(width)) };
}

// A number from 0 to `LIMIT`.
function size_of(v: i32): i32 {
  return if v < 0 { 0 } else { clamped(v as i64) };
}

// `t` with a box after it: a picture or a different object in the line.
// The box is `width` units wide. It goes `ascent` units above the baseline
// and `descent` units below it. `face` is the face of the text near the
// box. A line can end before the box and after it.
pub function (own t: Text) add_box(face: i32, width: i32, ascent: i32, descent: i32): Text {
  let all = t.text + "￼";
  let box = t.sizes.len() / 3;
  return Text {
    ...t,
    text: all,
    ends: t.ends.append(all.len()),
    faces: t.faces.append(face),
    tracks: t.tracks.append(0),
    whole: t.whole.append(t.unbroken),
    boxes: t.boxes.append(box),
    across: t.across.append(0),
    sizes: t.sizes.append(size_of(width)).append(size_of(ascent)).append(size_of(descent)),
  };
}

// Whether the face `k` of `faces` is a face with the script tag `tag`.
function has_script(faces: Face[], k: i32, tag: string): bool {
  return k >= 0 && k < faces.len() && faces[k].shaper.script == tag;
}

// `order` with each face of `faces` other than `face` that has the script
// tag `tag`, or with each one that does not have it when `with` is false.
function with_faces(own order: i32[], faces: Face[], tag: string, face: i32, with: bool): i32[] {
  for k in 0..faces.len() {
    if k != face && has_script(faces, k, tag) == with {
      order = order.append(k);
    }
  }
  return order;
}

// The faces that a part with the script tag `tag` can have, the best one
// first: `face` when it has the script, each other face with the script,
// `face` when it does not have the script, and then each other face.
function faces_for(faces: Face[], tag: string, face: i32): i32[] {
  if has_script(faces, face, tag) {
    return with_faces(with_faces([face], faces, tag, face, true), faces, tag, face, false);
  }
  let order = with_faces([], faces, tag, face, true);
  if face >= 0 && face < faces.len() {
    order = order.append(face);
  }
  return with_faces(order, faces, tag, face, false);
}

// The first face of `order` whose font has a glyph for `c`. When no font
// has one, it is the first face of `order`, or `other` with no face.
function face_with(faces: Face[], order: i32[], c: i32, other: i32): i32 {
  for k in order {
    if faces[k].shaper.font.glyph(c) != 0 {
      return k;
    }
  }
  return if order.len() > 0 { order[0] } else { other };
}

// Whether `c` stays in the face `k` of the character before it: a mark or
// a joiner that the font of that face has.
function stays(faces: Face[], k: i32, c: i32): bool {
  if k < 0 || k >= faces.len() || faces[k].shaper.font.glyph(c) == 0 {
    return false;
  }
  return (c as char).is_mark() || c == 0x200C || c == 0x200D;
}

// `t` with the bytes from `from` to `to` of `part`, which is UTF-8. Each
// character has the face that face_with gives, or the face before it when
// it stays.
function add_covered(own t: Text, part: string, from: i32, to: i32, faces: Face[], order: i32[], other: i32): Text {
  let start = from;
  let current = -1;
  let i = from;
  while i < to {
    let (c, size) = utf8.decode_at(part, i).unwrap_or((0xFFFD, 1));
    let k = if stays(faces, current, c) { current } else { face_with(faces, order, c, other) };
    if k != current && i > start {
      t = t.add(part[start:i].unwrap_or(""), current);
      start = i;
    }
    current = k;
    i += size;
  }
  return t.add(part[start:to].unwrap_or(""), current);
}

// `t` with `part` after it. Each part of one script, as
// `unicode.script_runs` gives it, tries the faces in the order of
// faces_for, and each character gets the first face whose font has it.
// Bytes of `part` that are not UTF-8 become U+FFFD.
pub function (own t: Text) add_scripts(part: string, faces: Face[], face: i32): Text {
  let clean = utf8.from_bytes_lossy(part.as_bytes());
  for run in unicode.script_runs(clean) {
    let order = faces_for(faces, shape.script_tag(run.script), face);
    t = add_covered(t, clean, run.start, run.end, faces, order, face);
  }
  return t;
}
```

### The options

```fern
<<pub struct Options>>=
// How to set a paragraph.
//
// With `justify`, each line but the last has the full width. Without it,
// the lines start together and the spaces do not change.
//
// `patterns` finds the places where a word can break. `hyphen_cost` is the
// cost of a line that ends at such a place. `explicit_hyphen_cost` is the
// cost of a line that ends at a hyphen of the text or at a soft hyphen.
//
// `breaks` has the parameters of the algorithm that chooses the lines. Its
// `active` is 256, which is more than a line of usual text needs and which
// limits the time for a paragraph that is made to cost much.
//
// `direction` is the direction of the paragraph: `bidi.Ltr`, `bidi.Rtl`, or
// `bidi.Auto` for the direction of its first strong letter.
pub struct Options { justify: bool, patterns: Option[hyphen.Patterns], hyphen_cost: i32, explicit_hyphen_cost: i32, breaks: paragraph.Options, direction: bidi.Direction }

// Justified lines with no hyphenation, the costs of Plain TeX, and the
// direction of the first strong letter.
pub function options(): Options {
  return Options { justify: true, patterns: None, hyphen_cost: 50, explicit_hyphen_cost: 50, breaks: paragraph.Options { ...paragraph.options(), active: 256 }, direction: bidi.Auto };
}
```

### The levels of a text

`std/bidi` gives a level to each character: an even level for text from left to right, and an odd level for text from right to left. `levels_of` keeps one level for each byte of the text, after the part of the rule L1 that does not change with the lines. A tab and the spaces before it have the level of the paragraph.

A character that the algorithm removes, such as a zero width joiner, keeps the level of the character before it. Thus it does not divide the text that is shaped together.

A line feed starts a new paragraph for `std/bidi`, with a direction of its own.

Most texts have no character from right to left. For such a text `Levels` has no level, and no later step does work for the direction.

```fern
<<the levels of a text>>=
// The level of each byte of a text, and the paragraphs of `std/bidi`: the
// byte where each one starts, and its level. A text whose levels are all 0
// has empty lists.
struct Levels { of: u8[], starts: i32[], paras: i32[] }

// `false` when a text with the bytes `b` has no character from right to
// left and no character that sets a direction. Each such character is
// U+0590 or after it.
function may_turn(b: [u8]): bool {
  for i in 0..b.len() {
    if b[i] >= 0xd6u8 {
      return true;
    }
  }
  return false;
}

// The count of the bytes of the code point `cp` in UTF-8.
function utf8_size(cp: i32): i32 {
  if cp < 0x80 {
    return 1;
  }
  if cp < 0x800 {
    return 2;
  }
  return if cp < 0x10000 { 3 } else { 4 };
}

// `l` with the levels `lv` of the code points of `r` from `a` to `b`, which
// are one paragraph that starts at the byte `at`.
function with_paragraph(own l: Levels, r: bidi.Resolved, lv: i32[], a: i32, para: i32, at: i32): Levels {
  let of = l.of;
  let starts = l.starts.append(at);
  let paras = l.paras.append(para);
  l = Levels { of: [], starts: [], paras: [] };
  let level = para;
  for i in 0..lv.len() {
    if lv[i] != bidi.REMOVED {
      level = lv[i];
    }
    for k in 0..utf8_size(r.cps[a + i]) {
      of = of.append(level as u8);
    }
  }
  return Levels { of: of, starts: starts, paras: paras };
}

// The code point after the paragraph of `std/bidi` that starts at the code
// point `a`. A paragraph ends after a character of the class B.
function paragraph_end(cls: bidi.Class[], a: i32): i32 {
  for b in a..cls.len() {
    if cls[b] == bidi.B {
      return b + 1;
    }
  }
  return cls.len();
}

// `true` when no level of `lv` is more than 0.
function flat(lv: i32[]): bool {
  for v in lv {
    if v > 0 {
      return false;
    }
  }
  return true;
}

// The levels of `text` in a paragraph of the direction `direction`.
function levels_of(text: string, direction: bidi.Direction): Levels {
  let none = Levels { of: [], starts: [], paras: [] };
  if direction != bidi.Rtl && !may_turn(text.as_bytes()) {
    return none;
  }
  let r = bidi.resolve(text, direction);
  let out = none;
  let all_flat = true;
  let a = 0;
  while a < r.cls.len() {
    let b = paragraph_end(r.cls, a);
    let para = r.paragraph_level_at(a);
    let lv = bidi.line_levels(r.cls.take(b).drop(a), r.levels.take(b).drop(a), para);
    all_flat = all_flat && para == 0 && flat(lv);
    let at = out.of.len();
    out = with_paragraph(out, r, lv, a, para, at);
    a = b;
  }
  return if all_flat { none } else { out };
}

// The level of the paragraph that has the byte `at`.
function paragraph_level(starts: i32[], paras: i32[], at: i32): i32 {
  let level = 0;
  for k in 0..starts.len() {
    if starts[k] <= at {
      level = paras[k];
    }
  }
  return level;
}

// `part` with each character that has a mirror changed to that mirror.
function mirrored(part: string): string {
  let out = "";
  for c in part.chars() {
    out += bidi.mirrored(c).to_string();
  }
  return out;
}
```

### The glyphs of a text

`std/shape` gives the cluster of each glyph: the index of the first character of the text that the glyph is for. The items of a paragraph and the lines use byte offsets, so `shaped_part` changes each cluster to a byte offset in the full text.

`pen` is the sum of the advances before each glyph. The width of a sequence of glyphs is then the difference of two values. `glyphs` gets the place of a glyph in a box in the same way.

Each part is shaped alone. A ligature or a kern is thus not possible between the last glyph of a part and the first glyph of the next part. In a text with two directions, each sequence of characters with one level is shaped alone also.

```fern
<<the glyphs of a text>>=
// The glyphs of a text in the order of the text. `at` is the byte offset of
// the first character of a glyph. `pen` has the place of each glyph on a
// line with no end, and then the width of the full text. `level` has the
// level of each glyph, and it is empty for a text whose levels are all 0.
// `side` tells which glyphs of vertical lines are on their side, and it is
// empty for horizontal lines.
struct Shaped { face: i32[], glyph: i32[], at: i32[], dx: i32[], dy: i32[], pen: i64[], level: u8[], side: bool[] }

function clamped(v: i64): i32 {
  if v > LIMIT {
    return LIMIT as i32;
  }
  if v < -LIMIT {
    return -(LIMIT as i32);
  }
  return v as i32;
}

// The units of an em of the font of `f`.
function em_of(f: Face): i64 {
  return if f.shaper.font.units_per_em > 0 { f.shaper.font.units_per_em as i64 } else { 1000i64 };
}

// `a / em` for an `a` that is not negative. `inverse` is 1 divided by `em`.
// The product with `inverse` is the quotient or one from it, for an `a` of
// 51 bits, and a product is faster than a division.
@inline
function quotient(a: i64, em: i64, inverse: f64): i64 {
  if a >= 0x8000000000000i64 {
    return a / em;
  }
  let q = (a as f64 * inverse) as i64;
  let rest = a - q * em;
  return if rest < 0i64 { q - 1i64 } else if rest >= em { q + 1i64 } else { q };
}

// `v` units of a font in the units of the program, for a face of the size
// `size` whose font has `em` units for each em.
@inline
function scaled_by(v: i32, size: i64, em: i64, inverse: f64): i32 {
  if v == 0 {
    return 0;
  }
  let n = v as i64 * size;
  if n >= 0i64 {
    return clamped(quotient(n + em / 2i64, em, inverse));
  }
  return clamped(-quotient(em / 2i64 - n, em, inverse));
}

// `v` units of the font of `f` in the units of the program.
function scaled(v: i32, f: Face): i32 {
  let em = em_of(f);
  return scaled_by(v, f.size as i64, em, 1.0 / (em as f64));
}

// The byte offset of each character of the part of `b` from `from` to `to`.
function starts_of(b: [u8], from: i32, to: i32): i32[] {
  let out: i32[] = [];
  for i in from..to {
    if (b[i] as i32 & 0xc0) != 0x80 {
      out = out.append(i);
    }
  }
  return out;
}

// The value `j` of `xs`, or 0 for a run with no positions.
function value(xs: i32[], j: i32): i32 {
  return if j < xs.len() { xs[j] } else { 0 };
}

// `s` with the glyphs of the part of `text` from `from` to `to`, which has
// the level `level`, or -1 for a text whose levels are all 0.
//
// A face with a number in `ids` takes its words from the store.
function shaped_part(own w: Work, text: string, from: i32, to: i32, f: Face, face: i32, level: i32, track: i32): Work {
  let turned = level >= 0 && (level & 1) == 1;
  if turned || face >= w.ids.len() || !f.shaper.has_words_apart() {
    return Work { ...w, shaped: shaped_anew(w.shaped, text, from, to, f, face, level, track) };
  }
  let words = with_words(w.words, text, from, to, f, w.ids[face]);
  return Work { shaped: with_known(w.shaped, words, face, level, track), words: words, ids: w.ids };
}

// `shaped_part` with no store.
//
// The shaper of a face shapes in the direction of its script. It changes a
// bracket to its mirror in a script from right to left. When the level has
// the other direction, the part gets the mirrors first, so that each bracket
// is correct for the level.
function shaped_anew(own s: Shaped, text: string, from: i32, to: i32, f: Face, face: i32, level: i32, track: i32): Shaped {
  let Some(part) = text[from:to] else {
    return s;
  };
  let turned = level >= 0 && (level & 1) == 1;
  let r = if turned != shape.rtl(f.shaper.script) { f.shaper.shape(mirrored(part)) } else { f.shaper.shape(part) };
  // On a vertical line, x goes down and y goes to the right.
  let along = if r.pos.down { r.pos.dy } else { r.pos.dx };
  let across = if r.pos.down { r.pos.dx } else { r.pos.dy };
  let way = if r.pos.down { -1 } else { 1 };
  let starts = starts_of(text.as_bytes(), from, to);
  let faces = s.face;
  let glyphs = s.glyph;
  let ats = s.at;
  let dxs = s.dx;
  let dys = s.dy;
  let pens = s.pen;
  let levels = s.level;
  let sides = s.side;
  s = no_glyphs();
  let pen = pens[pens.len() - 1];
  let last = from;
  let em = em_of(f);
  let size = f.size as i64;
  let inverse = 1.0 / (em as f64);
  for j in 0..r.glyphs.len() {
    let c = r.clusters[j];
    let at = if c >= 0 && c < starts.len() { starts[c] } else { to };
    // The offsets must not decrease: the items of a paragraph are in the
    // order of the text.
    last = if at > last { at } else { last };
    faces = faces.append(face);
    glyphs = glyphs.append(r.glyphs[j]);
    ats = ats.append(last);
    dxs = dxs.append(scaled_by(way * value(along, j), size, em, inverse));
    dys = dys.append(scaled_by(value(across, j), size, em, inverse));
    let advance = scaled_by(value(r.pos.advances, j), size, em, inverse);
    pen += tracked(advance, track);
    pens = pens.append(pen);
    if level >= 0 {
      levels = levels.append(level as u8);
    }
  }
  return Shaped { face: faces, glyph: glyphs, at: ats, dx: dxs, dy: dys, pen: pens, level: levels, side: sides };
}

// The advance `advance` with the space `track` after it. A mark has no
// advance, and it gets no space after it.
@inline
function tracked(advance: i32, track: i32): i64 {
  return (if advance != 0 { (advance + track).max(0) } else { 0 }) as i64;
}

function no_glyphs(): Shaped {
  return Shaped { face: [], glyph: [], at: [], dx: [], dy: [], pen: [], level: [], side: [] };
}

// The end of the characters of `text` from `from` that all stay upright on
// a vertical line, or that are all on their side as `side` tells. A mark
// and a joiner stay with the character before them.
function side_end(text: string, from: i32, to: i32, f: Face, side: bool): i32 {
  let i = from;
  while i < to {
    let (cp, size) = utf8.decode_at(text, i).unwrap_or((0xFFFD, 1));
    let c = cp as char;
    let joins = i > from && (c.is_mark() || c == '\u{200C}' || c == '\u{200D}');
    if !joins && f.down[0].stays_upright(c) == side {
      return i;
    }
    i += size;
  }
  return to;
}

// `s` in which each glyph that has no value in `side` gets `side`.
function sided(own s: Shaped, side: bool): Shaped {
  let sides = s.side;
  for k in sides.len()..s.glyph.len() {
    sides = sides.append(side);
  }
  return Shaped { ...s, side: sides };
}

// `shaped_part`, in which a face for vertical lines shapes the characters
// that stay upright apart from those that are on their side.
function shaped_sides(own w: Work, text: string, from: i32, to: i32, f: Face, face: i32, level: i32, track: i32): Work {
  if !is_vertical(f) {
    return shaped_part(w, text, from, to, f, face, level, track);
  }
  let upright = Face { ...f, shaper: f.down[0] };
  let a = from;
  while a < to {
    // One of the two ends is `a`.
    let b = side_end(text, a, to, f, false);
    if b > a {
      w = Work { ...w, shaped: sided(shaped_anew(w.shaped, text, a, b, upright, face, level, track), false) };
    } else {
      b = side_end(text, a, to, f, true);
      w = shaped_part(w, text, a, b, f, face, level, track);
      w = Work { ...w, shaped: sided(w.shaped, true) };
    }
    a = b;
  }
  return w;
}

// `w` with the glyphs of the part of `text` from `from` to `to`. Each
// sequence of bytes with one level is shaped alone.
function shaped_levels(own w: Work, text: string, from: i32, to: i32, f: Face, face: i32, of: u8[], track: i32): Work {
  if of.len() == 0 {
    return shaped_sides(w, text, from, to, f, face, -1, track);
  }
  let a = from;
  while a < to {
    let b = a + 1;
    while b < to && of[b] == of[a] {
      b += 1;
    }
    w = shaped_sides(w, text, a, b, f, face, of[a] as i32, track);
    a = b;
  }
  return w;
}

// `s` with the box `box` at the byte `at`, which is `width` units wide.
// The glyph of a box is a negative number: -1 for the box 0.
function shaped_box(own s: Shaped, at: i32, face: i32, box: i32, width: i32, of: u8[], down: bool): Shaped {
  let pen = s.pen[s.pen.len() - 1] + width as i64;
  let levels = if of.len() == 0 { s.level } else { s.level.append(of[at]) };
  let sides = if down { s.side.append(false) } else { s.side };
  return Shaped { face: s.face.append(face), glyph: s.glyph.append(-1 - box), at: s.at.append(at), dx: s.dx.append(0), dy: s.dy.append(0), pen: s.pen.append(pen), level: levels, side: sides };
}

// `w` with the bytes `from` to `to` of `text` on a horizontal line that is
// `width` units long in the vertical line. The middle of the face is the
// middle of that length, and the text is on the center line.
function shaped_across(own w: Work, text: string, from: i32, to: i32, f: Face, face: i32, of: u8[], width: i32): Work {
  let first = w.shaped.glyph.len();
  let level = if of.len() == 0 { -1 } else { of[from] as i32 };
  let s = shaped_anew(w.shaped, text, from, to, f, face, level, 0);
  let start = s.pen[first];
  let half = (s.pen[s.pen.len() - 1] - start) / 2;
  let base = width as i64 / 2 + middle_of(f) as i64;
  let Shaped { pen, dx, dy, .. } = s;
  for j in first..s.glyph.len() {
    let right = s.pen[j] - start - half + s.dx[j] as i64;
    dx = dx.with(j, clamped(base - s.dy[j] as i64));
    dy = dy.with(j, clamped(right));
    pen = pen.with(j + 1, if j + 1 == s.glyph.len() { start + width as i64 } else { start });
  }
  return Work { ...w, shaped: sided(Shaped { ...s, pen: pen, dx: dx, dy: dy }, false) };
}

// The glyphs of each part of `t`, whose bytes have the levels `of`. A part
// whose face is not in `faces` has no glyph. `words` and `ids` are those of
// `prepare_with`.
function shaped(t: Text, faces: Face[], of: u8[], own words: Words, ids: i32[]): Work {
  let w = Work { shaped: Shaped { ...no_glyphs(), pen: [0i64] }, words: words, ids: ids };
  let from = 0;
  for k in 0..t.ends.len() {
    let face = t.faces[k];
    let known = face >= 0 && face < faces.len();
    if known && t.boxes[k] >= 0 {
      w = Work { ...w, shaped: shaped_box(w.shaped, from, face, t.boxes[k], t.sizes[3 * t.boxes[k]], of, is_vertical(faces[face])) };
    } else if known && t.across[k] > 0 && is_vertical(faces[face]) {
      w = shaped_across(w, t.text, from, t.ends[k], faces[face], face, of, t.across[k]);
    } else if known {
      w = shaped_levels(w, t.text, from, t.ends[k], faces[face], face, of, t.tracks[k]);
    }
    from = t.ends[k];
  }
  return w;
}

// The first glyph from `from` whose character is at `offset` or after it.
function glyph_at(s: Shaped, from: i32, offset: i32): i32 {
  for g in from..s.at.len() {
    if s.at[g] >= offset {
      return g;
    }
  }
  return s.at.len();
}
```

### The groups

A group that is not as wide as its `held` asks gets the free space around its characters. Between two characters of Chinese or Japanese text, a part of the space goes in. One half of such a part goes at each end of the group. Thus two kana over a long word are far apart, as in a Japanese book. The letters of Latin stay together, and their space is at the two ends.

```fern
<<the glyphs of a text>>=
// The characters of Chinese and Japanese text, as pairs of a first and a
// last code point. Hangul is not in the list: a line of Korean text has
// spaces between its words.
const IDEOGRAPHS: i32[] = [0x2E80, 0xA4CF, 0xE000, 0xFAFF, 0xFE30, 0xFE6F, 0xFF00, 0xFFEF, 0x1B000, 0x10FFFF];

function is_ideograph(c: i32): bool {
  let k = 0;
  while k + 2 < IDEOGRAPHS.len() && c > IDEOGRAPHS[k + 1] {
    k += 2;
  }
  return c >= IDEOGRAPHS[k];
}

// Can space go between the glyphs `j` and `j + 1` of `s`, which are of the
// text `b`? It can between two characters of Chinese or Japanese text.
function is_open(s: Shaped, b: [u8], j: i32): bool {
  let (i, k) = (s.at[j], s.at[j + 1]);
  return i != k && s.pen[j + 2] > s.pen[j + 1] && is_ideograph(char_at(b, i) >> 3) && is_ideograph(char_at(b, k) >> 3);
}

// The space in each place of the glyphs `first` to `last - 1` of `s` that
// share `free` units.
function share(s: Shaped, b: [u8], first: i32, last: i32, free: i64): i64 {
  let count = 1i64;
  for j in first..last - 1 {
    if is_open(s, b, j) {
      count += 1;
    }
  }
  return free / count;
}

// The places of the glyphs with the space of the groups. `pen` has the
// new places of the first glyphs, and `more` is the space before the next
// glyph.
struct Room { pen: i64[], dx: i32[], more: i64 }

// `r` with the places of the glyphs of `s` before the glyph `to`, and the
// place of the glyph `to`.
function (own r: Room) up_to(s: Shaped, to: i32): Room {
  let pen = r.pen;
  for j in pen.len()..to + 1 {
    pen = pen.append(s.pen[j] + r.more);
  }
  return Room { ...r, pen: pen };
}

// `r` with the glyphs `first` to `last - 1` of `s`, which share `free`
// units.
function (own r: Room) widened(s: Shaped, b: [u8], first: i32, last: i32, free: i64): Room {
  let by = share(s, b, first, last, free);
  // The glyphs of a line from right to left start at the right.
  let back = s.level.len() > 0 && s.level[first] % 2u8 == 1u8;
  let Room { pen, dx, more } = r;
  let end = more + free;
  for j in first..last {
    let mine = if j + 1 == last { end - more } else if is_open(s, b, j) { by } else { 0i64 };
    dx = dx.with(j, clamped(dx[j] as i64 + (if back { mine - by / 2 } else { by / 2 })));
    more += mine;
    pen = pen.append(s.pen[j + 1] + more);
  }
  return Room { pen: pen, dx: dx, more: more };
}

// `s` in which each group of `t` is as wide as it asks.
function with_groups(own s: Shaped, t: Text): Shaped {
  if t.groups.len() == 0 {
    return s;
  }
  let b = t.text.as_bytes();
  let r = Room { pen: [], dx: s.dx, more: 0 };
  let last = 0;
  for q in 0..t.groups.len() / 3 {
    let first = glyph_at(s, last, t.groups[3 * q]);
    last = glyph_at(s, first, t.groups[3 * q + 1]);
    let free = t.groups[3 * q + 2] as i64 - (s.pen[last] - s.pen[first]);
    if free > 0 && last > first {
      r = r.up_to(s, first).widened(s, b, first, last, free);
    }
  }
  let Room { pen, dx, more: _ } = r.up_to(s, s.pen.len() - 1);
  return Shaped { ...s, pen: pen, dx: dx };
}
```

### The words that are known

`Words` keeps the scaled glyphs of each different word of a face, so that the shaper gets each word one time. `with_words` finds the words of a part in the store, and it gives the shaper all the new words of the part in one text. `with_known` then copies the glyphs of each word.

A word is alone only when its glyphs do not depend on the other words of the text. `has_words_apart` of a shaper tells this for all the words of a font. The kerning between a letter and a space can still change the advance of the two. Thus an entry has the space before the word and the word, and it tells whether a space is after the word. A combining mark after a space can join it, so a text does not divide there.

`Words` starts again with no entry when it has `MAX_WORDS` words or `MAX_WORD_BYTES` bytes.

```fern
<<the glyphs of a text>>=
// The glyphs of the words of a text. The entry `e` has three numbers from
// `3 * e` in `entries`: the number of its face times 2, plus 1 when a space
// is after the word, the end of its bytes in `bytes`, and the end of its
// glyphs in `glyphs`. A glyph has five numbers: the glyph, its byte from
// the start of the entry, its two offsets, and its advance. The numbers of
// an entry are together because a text finds its words in no order, and
// each list that it reads takes time. `slots` is a table of the entries by
// their hash: the entry plus 1, or 0. `found` has the entries of the last
// part, and `starts` has the byte of the text for each of them.
pub struct Words {
  slots: i32[],
  entries: i32[],
  bytes: u8[],
  glyphs: i32[],
  found: i32[],
  starts: i32[],
}

const MAX_WORDS: i32 = 65536;

const MAX_WORD_BYTES: i32 = 1048576;

// No word.
pub function words(): Words {
  return Words { slots: [], entries: [], bytes: [], glyphs: [], found: [], starts: [] };
}

// The number `j` of the entry before `e`, or 0 for the first entry.
@inline
function before(w: Words, e: i32, j: i32): i32 {
  return if e == 0 { 0 } else { w.entries[3 * e - 3 + j] };
}

// The state of `shaped`.
struct Work { shaped: Shaped, words: Words, ids: i32[] }

// Whether the text can divide before the space at `i` of `b`: the character
// after the space is not a combining mark. Only a character of a block with
// no such mark permits it.
@inline
function divides(b: [u8], i: i32): bool {
  if b[i] != 32u8 || i + 1 >= b.len() {
    return false;
  }
  let c = b[i + 1] as i32;
  // 0xC3 to 0xCB start the characters U+00C0 to U+02FF. With 0xE2 and
  // 0x80, a character is from U+2000 to U+203F.
  return c > 32 && c < 0x80 || c >= 0xC3 && c <= 0xCB || c == 0xE2 && i + 2 < b.len() && b[i + 2] == 0x80u8;
}

const HASH_STEP: u32 = 16777619u32;

// The slot of the entry for the bytes of `b` from `a` to `z` and the face
// `id`: that of the entry, or an empty one.
function word_slot(w: Words, id: i32, b: [u8], a: i32, z: i32): i32 {
  let h = (id as u32 ^ 2166136261u32) * HASH_STEP;
  for i in a..z {
    h = (h ^ b[i] as u32) * HASH_STEP;
  }
  let mask = w.slots.len() - 1;
  let k = (h ^ h >> 15u32) as i32 & mask;
  while w.slots[k] != 0 && !is_entry(w, w.slots[k] - 1, id, b, a, z) {
    k = k + 1 & mask;
  }
  return k;
}

// Whether the entry `e` is for the bytes of `b` from `a` to `z` and `id`.
function is_entry(w: Words, e: i32, id: i32, b: [u8], a: i32, z: i32): bool {
  let first = before(w, e, 1);
  if w.entries[3 * e] != id || w.entries[3 * e + 1] - first != z - a {
    return false;
  }
  for i in a..z {
    if w.bytes[first + i - a] != b[i] {
      return false;
    }
  }
  return true;
}

// `w`, or no word when `w` is full.
function (own w: Words) with_room(): Words {
  return if w.entries.len() >= 3 * MAX_WORDS || w.bytes.len() >= MAX_WORD_BYTES { words() } else { w };
}

// `w` with a table of two times the size.
@noinline
function (own w: Words) grown(): Words {
  w = Words { ...w, slots: __alloc_i32((2 * w.slots.len()).max(1024)) };
  let first = 0;
  for e in 0..w.entries.len() / 3 {
    let end = w.entries[3 * e + 1];
    let k = word_slot(w, w.entries[3 * e], w.bytes, first, end);
    first = end;
    w = Words { ...w, slots: w.slots.with(k, e + 1) };
  }
  return w;
}

// `w` with an entry at the empty slot `k` for the bytes of `b` from `a` to
// `z` and the number `id`. `with_glyphs` gives the entry its glyphs.
function (own w: Words) with_entry(k: i32, id: i32, b: [u8], a: i32, z: i32): Words {
  let Words { slots, entries, bytes, glyphs, found, starts } = w;
  for i in a..z {
    bytes = bytes.append(b[i]);
  }
  entries = entries.append(id).append(bytes.len()).append(glyphs.len());
  return Words { slots: slots.with(k, entries.len() / 3), entries: entries, bytes: bytes, glyphs: glyphs, found: found, starts: starts };
}

// `w` with the glyphs of its last `ats.len()` entries, which have none. In
// `text` each of them starts at its byte in `ats`, and the last one ends at
// `to`. The face is `f`.
@noinline
function (own w: Words) with_glyphs(text: string, ats: i32[], to: i32, f: Face): Words {
  let r = f.shaper.shape(text);
  let from = starts_of(text.as_bytes(), 0, text.len());
  let Words { slots, entries, bytes, glyphs, found, starts } = w;
  let end = entries.len() / 3 - ats.len();
  let em = em_of(f);
  let size = f.size as i64;
  let inverse = 1.0 / (em as f64);
  let last = 0;
  let e = 0;
  for j in 0..r.glyphs.len() {
    let c = r.clusters[j];
    last = last.max(if c >= 0 && c < from.len() { from[c] } else { to });
    if last >= to {
      break;
    }
    while e + 1 < ats.len() && last >= ats[e + 1] {
      entries = entries.with(3 * (end + e) + 2, glyphs.len());
      e += 1;
    }
    glyphs = glyphs.append(r.glyphs[j]).append(last - ats[e]);
    glyphs = glyphs.append(scaled_by(value(r.pos.dx, j), size, em, inverse));
    glyphs = glyphs.append(scaled_by(value(r.pos.dy, j), size, em, inverse));
    glyphs = glyphs.append(scaled_by(value(r.pos.advances, j), size, em, inverse));
  }
  for k in e..ats.len() {
    entries = entries.with(3 * (end + k) + 2, glyphs.len());
  }
  return Words { slots: slots, entries: entries, bytes: bytes, glyphs: glyphs, found: found, starts: starts };
}

// `w` whose `found` and `starts` tell the words of `text` from `from` to
// `to`, in the face `f` of the number `id`. `starts` also has `to`. The
// shaper gets all the new words in one text, because a call for each of
// them takes much more time.
function with_words(own w: Words, text: string, from: i32, to: i32, f: Face, id: i32): Words {
  let b = text.as_bytes()[0:to];
  let found: i32[] = [];
  let starts: i32[] = [];
  let fresh: string[] = [];
  let ats: i32[] = [];
  let size = 0;
  let spaced = 0;
  let a = from;
  w = w.with_room();
  for i in from + 1..to + 1 {
    if i < to && !divides(b, i) {
      continue;
    }
    let kind = 2 * id + (if i < to { 1 } else { 0 });
    if 2 * w.entries.len() >= 3 * w.slots.len() {
      w = w.grown();
    }
    let k = word_slot(w, kind, b, a, i);
    if w.slots[k] == 0 {
      w = w.with_entry(k, kind, b, a, i);
      fresh = fresh.append(text[a:i].unwrap_or("").to_owned());
      ats = ats.append(size);
      size += i - a;
      spaced = kind & 1;
    }
    found = found.append(w.slots[k] - 1);
    starts = starts.append(a);
    a = i;
  }
  if ats.len() > 0 {
    w = w.with_glyphs(fresh.append(if spaced == 1 { " " } else { "" }).join(""), ats, size, f);
  }
  return Words { ...w, found: found, starts: starts.append(to) };
}

// `s` with the glyphs of the words that `with_words` found.
function with_known(own s: Shaped, w: Words, face: i32, level: i32, track: i32): Shaped {
  let Shaped { face: faces, glyph: glyphs, at: ats, dx: dxs, dy: dys, pen: pens, level: levels, side: sides } = s;
  let pen = pens[pens.len() - 1];
  let k = 0;
  for e in w.found {
    let a = w.starts[k];
    k += 1;
    let end = w.entries[3 * e + 2];
    let j = before(w, e, 2);
    while j < end {
      faces = faces.append(face);
      glyphs = glyphs.append(w.glyphs[j]);
      ats = ats.append(a + w.glyphs[j + 1]);
      dxs = dxs.append(w.glyphs[j + 2]);
      dys = dys.append(w.glyphs[j + 3]);
      pen += tracked(w.glyphs[j + 4], track);
      pens = pens.append(pen);
      if level >= 0 {
        levels = levels.append(level as u8);
      }
      j += 5;
    }
  }
  return Shaped { face: faces, glyph: glyphs, at: ats, dx: dxs, dy: dys, pen: pens, level: levels, side: sides };
}
```

### The places where a line can end

`places` joins the two sources of places in the order of the text. Between two places of `std/linebreak`, `hyphenated` finds each word and asks the patterns for its breaks. A word that has such a place in it is two words for the patterns.

The spaces before a place are not text of the line that ends there. `content_end` finds where the text of the line ends.

```fern
<<the places where a line can end>>=
// The code point at `i` of the UTF-8 text `b` times 8, plus the count of
// its bytes.
function char_at(b: [u8], i: i32): i32 {
  let c = b[i] as i32;
  if c < 0x80 {
    return c << 3 | 1;
  }
  if c < 0xe0 {
    return ((c & 0x1f) << 6 | b[i + 1] as i32 & 0x3f) << 3 | 2;
  }
  if c < 0xf0 {
    return ((c & 15) << 12 | (b[i + 1] as i32 & 0x3f) << 6 | b[i + 2] as i32 & 0x3f) << 3 | 3;
  }
  return ((c & 7) << 18 | (b[i + 1] as i32 & 0x3f) << 12 | (b[i + 2] as i32 & 0x3f) << 6 | b[i + 3] as i32 & 0x3f) << 3 | 4;
}

// `true` for a character of a word: a letter or a mark.
function is_word(cp: i32): bool {
  if cp < 128 {
    return (cp | 32) >= 97 && (cp | 32) <= 122;
  }
  let Some(c) = utf8.char_from_i32(cp) else {
    return false;
  };
  return c.is_letter() || c.is_mark();
}

// `out` with the places where the words of the part of `text` from `from`
// to `to` can break.
function hyphenated(own out: i32[], p: hyphen.Patterns, text: string, from: i32, to: i32): i32[] {
  let b = text.as_bytes();
  let i = from;
  let start = -1;
  while i <= to {
    let size = 1;
    let word = false;
    if i < to {
      let d = char_at(b, i);
      size = d & 7;
      word = is_word(d >> 3);
    }
    if word && start < 0 {
      start = i;
    }
    if !word && start >= 0 {
      for at in p.breaks_in(text, start, i) {
        out = out.append(at << 2 | HYPHENATION);
      }
      start = -1;
    }
    i += size;
  }
  return out;
}

// Each place where a line of `text` can end, in order: its byte offset
// times 4, plus its kind.
function places(text: string, patterns: Option[hyphen.Patterns]): i32[] {
  let out: i32[] = [];
  let prev = 0;
  for f in linebreak.breaks(text) {
    let at = linebreak.offset(f);
    if let Some(p) = patterns {
      out = hyphenated(out, p, text, prev, at);
    }
    out = out.append(at << 2 | (if linebreak.mandatory(f) { MANDATORY } else { BREAK }));
    prev = at;
  }
  return out;
}

// `true` when a part of `t` is a part in which no line ends.
function has_whole(t: Text): bool {
  for w in t.whole {
    if w {
      return true;
    }
  }
  return false;
}

// `true` when no line can end at the byte `at` of `t`, which is in the
// part `k`: the part `k` is a part in which no line ends, and so is the
// part of the character before `at`.
function in_whole(t: Text, k: i32, at: i32): bool {
  if k >= t.ends.len() || !t.whole[k] {
    return false;
  }
  return if k > 0 && t.ends[k - 1] == at { t.whole[k - 1] } else { true };
}

// The places of `all` where a line of `t` can end. A place in a part in
// which no line ends is not one of them, and neither is a place between two
// such parts. A place in a group is not one of them also. A place where a
// line must end stays.
function permitted(t: Text, all: i32[]): i32[] {
  if !has_whole(t) && t.groups.len() == 0 {
    return all;
  }
  let out: i32[] = [];
  let k = 0;
  let q = 0;
  for place in all {
    let at = place >> 2;
    while k < t.ends.len() && t.ends[k] <= at {
      k += 1;
    }
    while q < t.groups.len() && t.groups[q + 1] <= at {
      q += 3;
    }
    let held = q < t.groups.len() && t.groups[q] < at;
    if (place & 3) == MANDATORY || !held && !in_whole(t, k, at) {
      out = out.append(place);
    }
  }
  return out;
}

// The count of the bytes of the character before `s` in `b`, when it is
// U+0085, U+2028 or U+2029, which end a line. If not, 0.
function line_end_before(b: [u8], from: i32, s: i32): i32 {
  let c = b[s - 1] as i32;
  if c == 0x85 && s - from >= 2 && b[s - 2] == 0xc2u8 {
    return 2;
  }
  if (c == 0xa8 || c == 0xa9) && s - from >= 3 && b[s - 3] == 0xe2u8 && b[s - 2] == 0x80u8 {
    return 3;
  }
  return 0;
}

// The count of the bytes of the character before `s` in `b`, when it is a
// space or a character that ends a line. If not, 0.
function space_before(b: [u8], from: i32, s: i32): i32 {
  let c = b[s - 1] as i32;
  if c == 0x20 || c >= 0x09 && c <= 0x0d {
    return 1;
  }
  return line_end_before(b, from, s);
}

// The end of the part of `b` from `from` to `to`, without the spaces and
// the characters that end a line.
function content_end(b: [u8], from: i32, to: i32): i32 {
  let s = to;
  while s > from {
    let size = space_before(b, from, s);
    if size == 0 {
      break;
    }
    s -= size;
  }
  return s;
}

// What the part of `b` from `from` to `end` ends with: 1 for a hyphen, 2
// for a soft hyphen, and 0 for other text.
function hyphen_end(b: [u8], from: i32, end: i32): i32 {
  let n = end - from;
  if n >= 1 && b[end - 1] == 0x2du8 {
    return 1;
  }
  if n >= 3 && b[end - 3] == 0xe2u8 && b[end - 2] == 0x80u8 && b[end - 1] == 0x90u8 {
    return 1;
  }
  return if n >= 2 && b[end - 2] == 0xc2u8 && b[end - 1] == 0xadu8 { 2 } else { 0 };
}
```

### The items of a paragraph

`std/paragraph` reads boxes, glue and penalties, as TeX does. A box is text that does not break. Glue is a space that can become wider or narrower. A penalty is a place where a line can end and its cost.

For a justified paragraph, the text between two places is a box. The spaces between two boxes are glue: its width is the width of the spaces, it can become wider by half of its width, and it can become narrower by a third. Those are the amounts of the fonts of TeX. Where a line can end with no space, the item is a penalty with no cost. A place in a word is a hyphen item with the width of the hyphen, and a line that ends there gets that width.

Between two characters of Chinese or Japanese text, the item is glue with no width. It can become wider by one eighth of the size of the text.

A mandatory break is glue that fills the line, and then a penalty that forces the break. A penalty before the glue forbids a line that ends at the glue.

Each item knows its glyphs and its bytes, in arrays that are parallel to the arrays of `std/paragraph`. The items of the text are made directly in those arrays, and `finish` adds the end of the paragraph.

```fern
<<the items of a paragraph>>=
// The items of a paragraph for `std/paragraph`, and what each item has of
// the text: the glyphs from `first` to `last` and the bytes from `from` to
// `to`. A box has the glyphs of its text. The last item of the space
// between two boxes has the spaces. `mark` is 1 plus the face of the hyphen
// that a line gets when it ends at the item, or 0.
//
// `at` and `g` are the byte and the glyph after the last item.
struct Parts { kind: u8[], width: i32[], stretch: i32[], shrink: i32[], first: i32[], last: i32[], from: i32[], to: i32[], mark: i32[], at: i32, g: i32 }

// What the items need of the faces and of the options. `marks` has the
// glyph of the hyphen of each face, or 0, and `mark_widths` has its width.
struct Setup { justify: bool, hyphen_cost: i32, explicit_hyphen_cost: i32, sizes: i32[], marks: i32[], mark_widths: i32[] }

function no_parts(): Parts {
  return Parts { kind: [], width: [], stretch: [], shrink: [], first: [], last: [], from: [], to: [], mark: [], at: 0, g: 0 };
}

// `p` with an item that has the glyphs up to `last` and the bytes up to
// `to`.
function part(own p: Parts, kind: u8, width: i32, stretch: i32, shrink: i32, last: i32, to: i32, mark: i32): Parts {
  let kinds = p.kind;
  let widths = p.width;
  let stretches = p.stretch;
  let shrinks = p.shrink;
  let firsts = p.first;
  let lasts = p.last;
  let froms = p.from;
  let tos = p.to;
  let marks = p.mark;
  let at = p.at;
  let g = p.g;
  p = no_parts();
  return Parts { kind: kinds.append(kind), width: widths.append(width), stretch: stretches.append(stretch), shrink: shrinks.append(shrink), first: firsts.append(g), last: lasts.append(last), from: froms.append(at), to: tos.append(to), mark: marks.append(mark), at: to, g: last };
}

// `p` with an item that has no glyph and no byte.
function mark_part(own p: Parts, kind: u8, width: i32, stretch: i32, shrink: i32, mark: i32): Parts {
  let g = p.g;
  let at = p.at;
  return part(p, kind, width, stretch, shrink, g, at, mark);
}

// `p` with a box for the text up to the byte `end`.
function box_to(own p: Parts, s: Shaped, end: i32): Parts {
  let last = glyph_at(s, p.g, end);
  let width = clamped(s.pen[last] - s.pen[p.g]);
  return part(p, paragraph.BOX, width, 0, 0, last, end, 0);
}

// `p` with the items between two boxes where a line can end. The glyphs
// up to `last` and the bytes up to `to` are spaces, and `space` is their
// width, or a negative number when the text has no space there. With no
// space, the line ends at an item of the kind `kind` with the width `width`
// and the cost `cost`.
//
// For lines that are not justified, glue with the stretch `r` goes before
// the place and glue with the opposite stretch goes after it, as Knuth and
// Plass show. Thus the stretch is at the end of a line only. A penalty
// before the first glue forbids a line that ends there, with no stretch.
function gap(own p: Parts, c: Setup, r: i32, space: i32, kind: u8, width: i32, cost: i32, mark: i32, last: i32, to: i32): Parts {
  if c.justify {
    if space >= 0 {
      return part(p, paragraph.GLUE, space, space / 2, space / 3, last, to, 0);
    }
    return part(p, kind, width, cost, 0, last, to, mark);
  }
  p = mark_part(p, paragraph.PENALTY, 0, paragraph.INFINITE, 0, 0);
  p = mark_part(p, paragraph.GLUE, 0, r, 0, 0);
  if space >= 0 {
    p = mark_part(p, paragraph.PENALTY, 0, 0, 0, 0);
    return part(p, paragraph.GLUE, space, -r, 0, last, to, 0);
  }
  p = mark_part(p, kind, width, cost, 0, mark);
  if kind != paragraph.PENALTY {
    // Without this item, a line can end at the glue after the hyphen, and
    // it gets no hyphen.
    p = mark_part(p, paragraph.PENALTY, 0, paragraph.INFINITE, 0, 0);
  }
  return part(p, paragraph.GLUE, 0, -r, 0, last, to, 0);
}

// The face of the glyph before the glyph `g`, or the face 0.
function face_before(s: Shaped, g: i32): i32 {
  return if g > 0 && g <= s.face.len() { s.face[g - 1] } else { 0 };
}

// `p` with a box up to the byte `cur` and a place where a word can break
// there. A place in a ligature is not used, and neither is a place in a
// face with no hyphen.
function with_hyphenation(own p: Parts, s: Shaped, c: Setup, cur: i32): Parts {
  let last = glyph_at(s, p.g, cur);
  if last == p.g || last >= s.at.len() || s.at[last] != cur {
    return p;
  }
  let face = s.face[last - 1];
  if c.marks[face] == 0 {
    return p;
  }
  p = box_to(p, s, cur);
  return gap(p, c, c.sizes[face], -1, paragraph.HYPHEN, c.mark_widths[face], c.hyphen_cost, face + 1, last, cur);
}

// The width of the spaces of the glyphs from `first` to `last`. A tab has
// no width.
function space_width(s: Shaped, b: [u8], first: i32, last: i32): i32 {
  let width = 0i64;
  for j in first..last {
    if b[s.at[j]] == 0x20u8 {
      width += s.pen[j + 1] - s.pen[j];
    }
  }
  return clamped(width);
}

// `p` with the items for a place after a box where a line can end, when
// the text has no space there. `ends` tells what the box ends with, as
// `hyphen_end` gives it. With `open`, the place is between two characters
// of Chinese or Japanese text.
function with_break(own p: Parts, c: Setup, face: i32, ends: i32, open: bool, last: i32, to: i32): Parts {
  let r = if face < c.sizes.len() { c.sizes[face] } else { 0 };
  if open && c.justify {
    return part(p, paragraph.GLUE, 0, r / 8, 0, last, to, 0);
  }
  if ends == 1 {
    return gap(p, c, r, -1, paragraph.EXPLICIT, 0, c.explicit_hyphen_cost, 0, last, to);
  }
  if ends == 2 && face < c.marks.len() && c.marks[face] != 0 {
    return gap(p, c, r, -1, paragraph.EXPLICIT, c.mark_widths[face], c.explicit_hyphen_cost, face + 1, last, to);
  }
  return gap(p, c, r, -1, paragraph.PENALTY, 0, 0, 0, last, to);
}

// `true` when `p` has no item after the start of the paragraph or after
// the last place where a line must end.
function at_line_start(p: Parts): bool {
  let n = p.kind.len();
  return n == 0 || p.kind[n - 1] == paragraph.PENALTY && p.stretch[n - 1] == -paragraph.INFINITE;
}

// `p` with the text up to the byte `cur`, where a line can end or, with
// `forced`, must end.
function with_place(own p: Parts, s: Shaped, c: Setup, b: [u8], cur: i32, forced: bool): Parts {
  let from = p.at;
  let end = content_end(b, from, cur);
  if end == from && !forced && at_line_start(p) {
    // No line ends in the spaces at the start of a paragraph or after a
    // mandatory break. They are text, and their width does not change.
    return box_to(p, s, cur);
  }
  // An empty line needs a box: the algorithm discards a forced break that
  // follows a break.
  if end > from || forced {
    p = box_to(p, s, end);
  }
  if cur == b.len() {
    return p;
  }
  let first = p.g;
  let last = glyph_at(s, first, cur);
  if forced {
    // Without the first penalty, a line that is too wide can end at the
    // glue, and the break after the glue then gives an empty line.
    p = mark_part(p, paragraph.PENALTY, 0, paragraph.INFINITE, 0, 0);
    p = mark_part(p, paragraph.FIL, 0, 0, 0, 0);
    return part(p, paragraph.PENALTY, 0, -paragraph.INFINITE, 0, last, cur, 0);
  }
  let face = face_before(s, first);
  if end < cur {
    let r = if face < c.sizes.len() { c.sizes[face] } else { 0 };
    return gap(p, c, r, space_width(s, b, first, last), paragraph.PENALTY, 0, 0, 0, last, cur);
  }
  // A line can end at glue only when a box is before it.
  let open = end > from && first > 0 && is_ideograph(char_at(b, s.at[first - 1]) >> 3) && is_ideograph(char_at(b, cur) >> 3);
  return with_break(p, c, face, hyphen_end(b, from, end), open, last, cur);
}

// The items of the text `t`.
function parts_of(t: Text, s: Shaped, c: Setup, patterns: Option[hyphen.Patterns]): Parts {
  let b = t.text.as_bytes();
  let p = no_parts();
  for place in permitted(t, places(t.text, patterns)) {
    let cur = place >> 2;
    let kind = place & 3;
    if kind == HYPHENATION {
      p = with_hyphenation(p, s, c, cur);
    } else {
      p = with_place(p, s, c, b, cur, kind == MANDATORY);
    }
  }
  return p;
}

// What the items need of `faces` and `o`.
function setup_of(faces: Face[], o: Options): Setup {
  let sizes: i32[] = [];
  let marks: i32[] = [];
  let widths: i32[] = [];
  for f in faces {
    let g = f.shaper.font.glyph(0x2010);
    if g == 0 {
      g = f.shaper.font.glyph(0x2d);
    }
    sizes = sizes.append(f.size);
    marks = marks.append(g);
    widths = widths.append(scaled(f.shaper.font.advance(g), f));
  }
  return Setup { justify: o.justify, hyphen_cost: o.hyphen_cost, explicit_hyphen_cost: o.explicit_hyphen_cost, sizes: sizes, marks: marks, mark_widths: widths };
}
```

### A paragraph that is ready

`prepare` keeps all that `lines` and `glyphs` read, so that these two do not read the fonts or the text.

```fern
<<pub struct Prepared>>=
// A paragraph that is ready for lines of each width: its glyphs, and its
// items for `std/paragraph`. The arrays are those of `Shaped` and of
// `Parts`. `count` is the count of the items of the text. `ascents` and
// `descents` have the two heights of each face. `level` has the level of
// each glyph, and `starts` and `paras` are those of `Levels`. The three are
// empty for a text whose levels are all 0. `box_at` has the glyph of each
// box of the text, in order.
pub struct Prepared {
  text: Text,
  justify: bool,
  breaks: paragraph.Options,
  face: i32[],
  glyph: i32[],
  at: i32[],
  dx: i32[],
  dy: i32[],
  pen: i64[],
  items: paragraph.Items,
  count: i32,
  first: i32[],
  last: i32[],
  from: i32[],
  to: i32[],
  mark: i32[],
  marks: i32[],
  ascents: i32[],
  descents: i32[],
  level: u8[],
  side: bool[],
  middles: i32[],
  starts: i32[],
  paras: i32[],
  box_at: i32[],
}

// The first glyph of `p` whose character is at `offset` or after it.
function (p: Prepared) glyph_from(offset: i32): i32 {
  let low = 0;
  let high = p.at.len();
  while low < high {
    let mid = low + (high - low) / 2;
    if p.at[mid] < offset {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  return low;
}

// The width of the bytes `from` to `to` of the text on one line.
pub function (p: Prepared) width_of(from: i32, to: i32): i32 {
  return clamped(p.pen[p.glyph_from(to.max(from))] - p.pen[p.glyph_from(from)]);
}

// The index of each glyph of `glyph` that is a box.
function boxes_of(t: Text, glyph: i32[]): i32[] {
  let out: i32[] = [];
  if t.sizes.len() == 0 {
    return out;
  }
  for j in 0..glyph.len() {
    if glyph[j] < 0 {
      out = out.append(j);
    }
  }
  return out;
}

// The paragraph `t` with the faces `faces`, shaped and ready for lines.
// The index of a face in `faces` is the number that `add` takes.
pub function prepare(t: Text, faces: Face[], o: Options): Prepared {
  let (p, _) = prepare_with(t, faces, o, words(), []);
  return p;
}

// `prepare` for one paragraph of many, and `known` with the words of `t`.
// `ids[k]` is the number of the face `k` of `faces` in `known`. Each face
// of `known` must have its own number, and it must keep that number. A face
// with no entry in `ids` does not use `known`.
pub function prepare_with(t: Text, faces: Face[], o: Options, own known: Words, ids: i32[]): (Prepared, Words) {
  let levels = levels_of(t.text, o.direction);
  let Work { shaped: plain, words: after, ids: _ } = shaped(t, faces, levels.of, known, ids);
  let s = with_groups(plain, t);
  let c = setup_of(faces, o);
  let p = parts_of(t, s, c, o.patterns);
  let count = p.kind.len();
  let items = paragraph.Items { kind: p.kind, width: p.width, stretch: p.stretch, shrink: p.shrink };
  let ascents: i32[] = [];
  let descents: i32[] = [];
  let middles: i32[] = [];
  for f in faces {
    let (ascent, descent) = heights_of(f);
    ascents = ascents.append(ascent);
    descents = descents.append(descent);
    middles = middles.append(middle_of(f));
  }
  let box_at = boxes_of(t, s.glyph);
  let made = Prepared {
    text: t,
    justify: o.justify,
    breaks: o.breaks,
    face: s.face,
    glyph: s.glyph,
    at: s.at,
    dx: s.dx,
    dy: s.dy,
    pen: s.pen,
    items: if count > 0 { items.finish() } else { items },
    count: count,
    first: p.first,
    last: p.last,
    from: p.from,
    to: p.to,
    mark: p.mark,
    marks: c.marks,
    ascents: ascents,
    descents: descents,
    level: s.level,
    side: s.side,
    middles: middles,
    starts: levels.starts,
    paras: levels.paras,
    box_at: box_at,
  };
  return (made, after);
}
```

### The lines

`std/paragraph` gives the first item and the last item of each line, and how much the glue of the line changes: `ratio` is the part of the stretch that the line uses, or the part of the shrink when it is negative. `line_of` changes the items to byte offsets and adds the widths.

TeX gives a line that is too wide when its two passes find no set of lines, unless the document has an emergency stretch. The module always has an emergency stretch. The third pass adds one eighth of the width of a line to the stretch of each line, or the stretch of `Options.breaks`. With a small stretch the badness still tells a loose line from a good line, and few breaks are active. When that pass finds no set of lines, a fourth pass adds the full width of a line. With that stretch each line that is not too wide is permitted, and the lines with the least change of their spaces are still preferred.

```fern
<<pub struct Line>>=
// One line of a paragraph.
//
// The line has the bytes of the text from `from` to `to`, without the
// spaces at its end. With `hyphen`, the line ends in a word, and it gets a
// hyphen that the text does not have.
//
// `width` is the width of the line as it is set, from the start of its
// first glyph to the end of its last glyph. `ascent` is the largest height
// of its faces above the baseline, and `descent` is the largest depth
// below it.
//
// With `rtl`, the line is in a paragraph from right to left. Such a line
// starts at the right edge of its place.
//
// `first`, `last` and `ratio` are for `glyphs`: the items of the line, and
// how its spaces change.
pub struct Line { from: i32, to: i32, hyphen: bool, width: i32, ascent: i32, descent: i32, rtl: bool, first: i32, last: i32, ratio: f64 }

function rounded(v: f64): i64 {
  return if v >= 0.0 { (v + 0.5) as i64 } else { -((0.5 - v) as i64) };
}

// The face of the byte `offset` of the text.
pub function (t: Text) face_of(offset: i32): i32 {
  if t.ends.len() == 0 {
    return 0;
  }
  let low = 0;
  let high = t.ends.len() - 1;
  while low < high {
    let mid = low + (high - low) / 2;
    if offset < t.ends[mid] {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  return t.faces[low];
}

// The larger of `have` and the value of the face `face` in `of`.
function larger(have: i32, of: i32[], face: i32): i32 {
  if face < 0 || face >= of.len() || of[face] <= have {
    return have;
  }
  return of[face];
}

// The largest value in `of` for the faces of the items from `first` to
// `last`. A line with no glyph has the value of the face of its text.
function height(p: Prepared, of: i32[], first: i32, last: i32): i32 {
  if p.text.faces.len() == 1 {
    return larger(0, of, p.text.faces[0]);
  }
  let out = 0;
  let found = false;
  for i in first..last {
    for j in p.first[i]..p.last[i] {
      out = larger(out, of, p.face[j]);
      found = true;
    }
  }
  return if found { out } else { larger(0, of, p.text.face_of(p.from[first])) };
}

// The first box of `p` whose glyph is `g` or a later glyph.
function box_from(p: Prepared, g: i32): i32 {
  let low = 0;
  let high = p.box_at.len();
  while low < high {
    let mid = (low + high) / 2;
    if p.box_at[mid] < g {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  return low;
}

// The largest ascent and the largest descent of the boxes of the items
// from `first` to `last`, or 0 for each when the items have no box.
function box_heights(p: Prepared, first: i32, last: i32): (i32, i32) {
  let ascent = 0;
  let descent = 0;
  if p.box_at.len() == 0 || last <= first {
    return (ascent, descent);
  }
  let end = p.last[last - 1];
  let k = box_from(p, p.first[first]);
  while k < p.box_at.len() && p.box_at[k] < end {
    let box = -1 - p.glyph[p.box_at[k]];
    ascent = ascent.max(p.text.sizes[3 * box + 1]);
    descent = descent.max(p.text.sizes[3 * box + 2]);
    k += 1;
  }
  return (ascent, descent);
}

// How much wider the glue of the item `i` is than its width, for a line
// with `ratio`: its stretch or its shrink, as `ratio` selects.
function change(p: Prepared, i: i32, ratio: f64): i32 {
  if p.items.kind[i] != paragraph.GLUE {
    return 0;
  }
  return if ratio >= 0.0 { p.items.stretch[i] } else { p.items.shrink[i] };
}

function line_of(p: Prepared, l: paragraph.Line): Line {
  let last = if l.to < p.count { l.to } else { p.count };
  // The spaces of a line that is not justified do not change.
  let ratio = if p.justify { l.ratio } else { 0.0 };
  let width = 0i64;
  let changes = 0i64;
  let from = p.from[l.from];
  let to = from;
  for i in l.from..last {
    let kind = p.items.kind[i];
    if kind == paragraph.BOX {
      to = p.to[i];
    }
    if kind == paragraph.BOX || kind == paragraph.GLUE {
      width += p.items.width[i] as i64;
    }
    changes += change(p, i, ratio) as i64;
  }
  let hyphen = last < p.count && p.mark[last] != 0;
  if hyphen {
    width += p.items.width[last] as i64;
  }
  width += rounded(ratio * (changes as f64));
  let rtl = (paragraph_level(p.starts, p.paras, from) & 1) == 1;
  let (above, below) = box_heights(p, l.from, last);
  let ascent = height(p, p.ascents, l.from, last).max(above);
  let descent = height(p, p.descents, l.from, last).max(below);
  return Line { from: from, to: to, hyphen: hyphen, width: clamped(width), ascent: ascent, descent: descent, rtl: rtl, first: l.from, last: last, ratio: ratio };
}

// The part of the width of a line that the third pass adds to the stretch
// of each line.
const FRACTION: i32 = 8;

// The parameters for lines of the widths `widths`. When the two passes of
// the algorithm find no set of lines, the third pass adds a part of the
// width of a line to the stretch of each line, or the stretch that the
// parameters of the paragraph give. When that pass also finds no set, the
// last pass adds the full width. Thus it permits each line that is not too
// wide, and it prefers the lines whose spaces change the least.
function parameters(p: Prepared, widths: i32[]): paragraph.Options {
  let most = p.breaks.emergency_stretch;
  for w in widths {
    if w > most {
      most = w;
    }
  }
  let given = p.breaks.first_stretch.max(p.breaks.emergency_stretch);
  return paragraph.Options { ...p.breaks, emergency_stretch: most, first_stretch: if given > 0 { given } else { most / FRACTION } };
}

// The lines of the paragraph. The line `k` has the width `widths[k]`, and
// each line after the last width has the last width. A paragraph with no
// text has no line, and so does a call with no width.
pub function (p: Prepared) lines(widths: i32[]): Line[] {
  let out: Line[] = [];
  if p.count == 0 || widths.len() == 0 {
    return out;
  }
  for l in paragraph.lines_shaped(p.items, widths, parameters(p, widths)).lines {
    if l.from < p.count {
      out = out.append(line_of(p, l));
    }
  }
  return out;
}
```

### The glyphs of a line

A line is a sequence of pieces. A piece is a sequence of glyphs with one level, a space, or the hyphen of the line. The rule L2 of `std/bidi` gives the order of the pieces from left to right. The glyphs of a piece with an odd level go from right to left: the last glyph of the piece is at the left.

The place of a piece is the sum of the widths of the pieces at its left, plus the change of their spaces. That change is the part of their stretch or shrink that the line uses. The sum of the changes is rounded, not each change. Thus the last glyph of a justified line ends at the width of the line.

```fern
<<pub struct Glyphs>>=
// The glyphs of a line from left to right. The glyph `k` is the glyph
// `glyphs[k]` of the face `faces[k]`. Its origin is `xs[k]` from the start
// of the line and `ys[k]` above the baseline. `offsets[k]` is the byte
// offset of its first character in the text.
//
// A box has a negative number in `glyphs`: -1 for the box 0, -2 for the
// box 1. Its `xs[k]` is the left edge of the box.
//
// On a vertical line, `xs[k]` goes down from the start of the line and
// `ys[k]` goes to the right from its center line. `sides[k]` tells whether
// the glyph turns by 90 degrees clockwise. For a horizontal line, `sides`
// is empty.
pub struct Glyphs { faces: i32[], glyphs: i32[], xs: i32[], ys: i32[], offsets: i32[], sides: bool[] }

function no_line(): Glyphs {
  return Glyphs { faces: [], glyphs: [], xs: [], ys: [], offsets: [], sides: [] };
}

function with_glyph(own g: Glyphs, face: i32, glyph: i32, x: i64, y: i32, offset: i32): Glyphs {
  let faces = g.faces;
  let glyphs = g.glyphs;
  let xs = g.xs;
  let ys = g.ys;
  let offsets = g.offsets;
  let sides = g.sides;
  g = no_line();
  return Glyphs { faces: faces.append(face), glyphs: glyphs.append(glyph), xs: xs.append(clamped(x)), ys: ys.append(y), offsets: offsets.append(offset), sides: sides };
}

// `g` whose last glyph is on its side, or not, as `side` tells.
function with_side(own g: Glyphs, side: bool): Glyphs {
  return Glyphs { ...g, sides: g.sides.append(side) };
}

// The pieces of a line in the order of the text. The piece `k` has the
// glyphs from `first[k]` to `last[k]`, which have the level `level[k]`. A
// space has no glyph. The hyphen of the line has -1 for `first`. `change`
// is the stretch or the shrink of a space.
struct Pieces { level: i32[], first: i32[], last: i32[], width: i64[], change: i32[] }

function with_piece(own q: Pieces, level: i32, first: i32, last: i32, width: i64, change: i32): Pieces {
  let levels = q.level;
  let firsts = q.first;
  let lasts = q.last;
  let widths = q.width;
  let changes = q.change;
  q = Pieces { level: [], first: [], last: [], width: [], change: [] };
  return Pieces { level: levels.append(level), first: firsts.append(first), last: lasts.append(last), width: widths.append(width), change: changes.append(change) };
}

// The level of the glyph `j`.
function level_of(p: Prepared, j: i32): i32 {
  return if j < p.level.len() { p.level[j] as i32 } else { 0 };
}

// `q` with one piece for each sequence of glyphs from `a` to `b` that has
// one level.
function with_box(own q: Pieces, p: Prepared, a: i32, b: i32): Pieces {
  let from = a;
  while from < b {
    let to = from + 1;
    while to < b && level_of(p, to) == level_of(p, from) {
      to += 1;
    }
    q = with_piece(q, level_of(p, from), from, to, p.pen[to] - p.pen[from], 0);
    from = to;
  }
  return q;
}

// The level of the last piece of `q`, or that of the paragraph of `l`.
function last_level(q: Pieces, l: Line): i32 {
  let n = q.level.len();
  if n > 0 {
    return q.level[n - 1];
  }
  return if l.rtl { 1 } else { 0 };
}

// `q` with the space of the item `i`. The space has the level of its first
// character.
function with_space(own q: Pieces, p: Prepared, l: Line, i: i32): Pieces {
  let width = p.items.width[i];
  let change = change(p, i, l.ratio);
  if width == 0 && change == 0 {
    return q;
  }
  let level = if p.first[i] < p.last[i] { level_of(p, p.first[i]) } else { last_level(q, l) };
  return with_piece(q, level, 0, 0, width as i64, change);
}

// The pieces of the line `l`.
function pieces_of(p: Prepared, l: Line): Pieces {
  let q = Pieces { level: [], first: [], last: [], width: [], change: [] };
  for i in l.first..l.last {
    let kind = p.items.kind[i];
    if kind == paragraph.BOX {
      q = with_box(q, p, p.first[i], p.last[i]);
    }
    if kind == paragraph.GLUE {
      q = with_space(q, p, l, i);
    }
  }
  if l.hyphen && l.last < p.count && p.mark[l.last] != 0 {
    let level = last_level(q, l);
    q = with_piece(q, level, -1, -1, p.items.width[l.last] as i64, 0);
  }
  return q;
}

// The order of the pieces with the levels `levels` from left to right.
function order_of(p: Prepared, l: Line, levels: i32[]): i32[] {
  if p.level.len() == 0 {
    let order: i32[] = [];
    for k in 0..levels.len() {
      order = order.append(k);
    }
    return order;
  }
  let plain: bidi.Class[] = [];
  for k in 0..levels.len() {
    plain = plain.append(bidi.L);
  }
  return bidi.visual_order_of(plain, levels, if l.rtl { 1 } else { 0 });
}

// `g` with the glyphs from `a` to `b`, whose piece starts at `x`. With
// `turned`, the glyphs go from right to left.
function with_run(own g: Glyphs, p: Prepared, a: i32, b: i32, x: i64, turned: bool): Glyphs {
  for k in 0..b - a {
    let j = if turned { b - 1 - k } else { a + k };
    let before = if turned { p.pen[b] - p.pen[j + 1] } else { p.pen[j] - p.pen[a] };
    if p.side.len() == 0 {
      g = with_glyph(g, p.face[j], p.glyph[j], x + before + p.dx[j] as i64, p.dy[j], p.at[j]);
    } else {
      let down = if p.side[j] { p.middles[p.face[j]] } else { 0 };
      g = with_side(with_glyph(g, p.face[j], p.glyph[j], x + before + p.dx[j] as i64, p.dy[j] - down, p.at[j]), p.side[j]);
    }
  }
  return g;
}

// The glyphs of the line `l` of the paragraph.
pub function (p: Prepared) glyphs(l: Line): Glyphs {
  let g = no_line();
  if l.first < 0 || l.last > p.count {
    return g;
  }
  let q = pieces_of(p, l);
  let pen = 0i64;
  let changes = 0i64;
  for k in order_of(p, l, q.level) {
    let x = pen + rounded(l.ratio * (changes as f64));
    if q.first[k] < 0 {
      let face = p.mark[l.last] - 1;
      g = with_glyph(g, face, p.marks[face], x, -p.middles[face], l.to);
      if p.side.len() > 0 {
        g = with_side(g, true);
      }
    } else {
      g = with_run(g, p, q.first[k], q.last[k], x, (q.level[k] & 1) == 1);
    }
    pen += q.width[k];
    changes += q.change[k] as i64;
  }
  return g;
}
```
