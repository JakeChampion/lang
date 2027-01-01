# The pages of a content document

This module puts the blocks of a content document of a book on pages. It gives the rows of each page, and the place of each glyph of a row.

## Model

`std/epub/flow` gives the blocks of a content document: the paragraphs, the pictures and the rules. A program that shows the book then needs pages. It must know the lines of each paragraph, the height of each line, and the page that each line is on.

The work has two steps. The first step is slow, and its result does not change with the size of the page. The second step is fast.

`shape(f, fonts, natural, l)` is the first step. It gives each part of the text a font, and `std/typeset` shapes the text of each block. Its result is a `Shaped`.

`pages()` of a `Shaped` is the second step. It breaks each block into lines, and it puts the lines on pages. Its result is a `Pages`.

Each length that the module gets is in CSS pixels. Each length that the module gives is in units, and one CSS pixel has `UNIT` units.

### The fonts

A `Fonts` is the table of the fonts that the program has. `fonts()` gives an empty table. `add(family, weight, italic, font)` adds one font of a family. The fonts of a book and the fonts of the program go in one table.

`named(generic, family)` gives a family to a generic name of CSS, such as `serif`. `hyphenated(language, patterns)` gives the patterns of `std/hyphen` for the blocks of a language with `hyphens: auto`.

A text gets the first family of its `font-family` that the table has. In that family it gets the font with the nearest weight, as CSS orders the weights.

A family can have some fonts with one weight and one slope, each for a part of the characters. A character gets the last one of them that has it.

A character that the font does not have gets the font of the next family of the list. After the list, it gets the font of each other family of the table. Thus the first family of the table is the default family.

### The size of the page

A `Layout` has the width and the height of the column of a page. `layout(width, height)` makes it. The width is the width that the flow got in its options.

`natural` has the size of each picture of `Flow.pictures`, as the file of the picture gives it. A picture with a width and a height in the document does not need it.

A person who reads a book changes the size of the text. For the module, a larger text is a smaller page: the program divides the size of its window by the scale of the text. The program then calls `flow` of `std/epub/flow` for the new width, and `shape_again(old, f, fonts, natural, l)` for the new flow. `shape_again` shapes only the blocks that changed. For a new size of the page, those are the blocks with pictures.

### Vertical lines

A flow with `Flow.vertical` has vertical lines. The first line is at the right of the page, and each line goes from the top to the bottom. A `Row`, a `Span` and an `Ink` have their places as the lines see them: `x` goes along the line, and `y` goes from the first line to the last line. `Shaped.width` is then the height of the page, and `Shaped.widths` has the height of each picture on the page.

`on_page(box)` of a `Shaped` gives the place on the page of such a rectangle. `in_lines(x, y)` goes the other way. For horizontal lines, the two change nothing. `boxes` and `place_at` have the places of the page.

`Row.base` gives the center line of a vertical row. `Ink.sides[k]` tells that the glyph `k` turns by 90 degrees clockwise about its origin, as a letter of Latin does. Each other glyph stays upright.

A text with `Inline.across`, such as the two digits of a day, goes side by side in a vertical line. It is as high as one character. A text that is wider than 1.1 em gets a smaller font.

### A fixed page

A flow with areas is one page. `Pages.areas` has the place of each area, and the rows have their places in them. A row can be on top of a different row. `painted(0)` gives the rows and the areas in the order to draw them: a number that is 0 or more is a row, and `-1 - a` is the background and the borders of the area `a`. `row_at` gives the row at a point.

`painted(k)` gives the rows of a page of each other flow in their order.

### The text of a ruby

A Japanese book gives the sound of a word in a small text above it, or at its right in a vertical line. `Flow.rubies` has these texts. The small text goes in the middle of its base, and the two stay on one line. The one with less width gets more space between its characters when they are Chinese or Japanese. In an `Ink`, `runs[k]` is `-2 - j` for a glyph of the ruby `j`.

An emphasis mark is the small text of one character. It does not change the width of the character. When no font has the mark, the module uses a circle. When no font has the circle also, the character has no mark.

The small text is not in the text of the line. Thus `words`, `spans`, `boxes`, `span` and `place_at` do not see it.

### The pages

`Pages.count()` gives the count of the pages. `rows(k)` gives the rows of the page `k` from the top to the bottom. A `Row` is one line of a `Text` block, one picture, or one rule.

`Row.x` and `Row.y` are the left end and the top of the row on the page. `Row.base` is the distance from the top of the row to the baseline of its text. `Row.line` is the number of the line in the lines of its block, or -1 for a row with no line.

`ink(pages, row)` of a `Shaped` gives the glyphs of a row and the place of each on the page. `Ink.faces[k]` is a place in `Shaped.faces`: the font and the size of the glyph `k`. `Ink.runs[k]` is the run of the glyph in `Flow.runs`, which gives the colour and the link. The marker of a list item is in the ink of the first row of the item, and its run is -1.

A picture in a line is a glyph also. Its glyph number is negative: -1 is the picture 0 of `Flow.pictures`. Its place is its lower left corner. `Shaped.widths` and `Shaped.heights` have the size of each picture.

`spans(pages, row)` gives the parts of a row that have one run each, with the left end and the right end of each part. A program uses them for an underline and to find the link at a place.

`boxes(pages, k, block, from, to)` gives the rectangles of the page `k` that have a range of the bytes of `Flow.text` in one block. A program uses them to mark a text that a person looks for.

`span(pages, row)` gives the bytes of `Flow.text` that the line of a row has. A program uses it for the text of a block that is on one page.

`place_at(pages, k, x, y)` gives the place of the character at a point of the page `k`. A program uses it for the word that a person touches. Two places are equal with `==` when they have the same block and the same byte.

`words(pages, row)` gives the text of a row, for a search and for a program that reads the page aloud.

### Places in the book

A reader stays at its place in the book when the size of the page changes. `Pages.place(k)` gives the place of the first text of the page `k`: a block, and a byte of `Flow.text`. `page_at(pages, place)` gives the page of a place. `Pages.page_of(block)` gives the page of the first row of a block, for a link or for an entry of a table of contents.

### How a page ends

A page ends where the next row does not fit. These rules of the flow move the end:

- `Block.before` of `Page`, `LeftPage` or `RightPage` starts a new page. `LeftPage` and `RightPage` leave one page empty when that is necessary. The page 0 is a right page, unless `Layout.first_left` is set.
- `Block.before` of `Avoid` keeps the first row of the block on the page of the row before it.
- `Block.whole` keeps the rows of a block on one page.
- `Block.orphans` is the least count of the lines of a block at the end of a page. `Block.widows` is the least count at the start of a page.

The space above a block that starts a page is not there, as in CSS. It stays above the first block of the document and after a break that the document asks for.

## Contracts

- A flow from a document of another program is not trusted. No flow makes the module read outside an array or loop without an end.
- The time of `shape` and the time of `pages` are in proportion to the size of the flow. `shape` shapes the text with `std/typeset`, and `pages` breaks the lines with `std/paragraph`.
- A `Shaped` keeps the shaped text of each block and of each marker. That is about 1.6 KB for a text of one letter, because `std/typeset` keeps each text in its own lists.
- `std/typeset` keeps 256 breaks at most for a paragraph. Thus the lines of a paragraph with very many words in a line can be other than those of TeX.
- `Layout.width` is the width of `flow.options`. With a different width, the lengths of the blocks are those of a different column.
- A table with no font gives text with no glyph and no width.
- The module makes no bold font and no italic font. A family with no italic font shows its upright font.
- `font-variant: small-caps` changes nothing.
- The height of a line is the largest height of its text and of the text of its block element. `Leading.Normal` is the ascent, the descent and the line gap of the font of the text. `Leading.Times` and `Leading.Pixels` put the same space above and below the text, as CSS does.
- Text above or below the baseline does not make its line higher. Text above the baseline goes up by 2/5 of its font size for each level. Text below the baseline goes down by 1/5 of its font size for each level.
- The text of a ruby in the first line of a page can go above the top of the page. It goes there by its own height at the most.
- A text with `Inline.across` that has a space in it, or more than 6 characters, is as each other text of the vertical line.
- The text of a ruby does not go over the characters at the two sides of its base. When it is wider than its base, the line has free space there.
- A picture in a line stands on the baseline. In a vertical line, its middle is on the center line.
- A picture is not wider than the column of its block, and not higher than the page. On a fixed page, that is so only for a picture with no size in the document. The module keeps the ratio of its width and its height. A picture with no size in the document and no size in `natural` has the size 0. The module does not show the `alt` text.
- A rule has no height. Its space is in the space above it and above the next block.
- A group of rows that the rules keep on one page, but that is higher than a page, breaks between two rows. A row that is higher than a page goes below the end of its page.
- `Flow.below` changes nothing.
- A block with `hyphens: none` has no line that ends at a soft hyphen. The module removes the soft hyphens from its text.
- A tab in a `pre` element has no width.
- A marker of a list item ends a quarter of its font size before the edge of the text of its block. It is in the font of the block.
- A part of `spans` starts at its first glyph and ends at the end of its last glyph. A space at the start or at the end of a run is not in the part of the run.
- `shape_again` gives the result of `shape`. It uses the text of the old result for a block only when the block, its runs and its styles did not change.
- A rectangle of `boxes` starts at its first glyph and ends at the end of its last glyph. It has the height of its row. A range in two rows has one rectangle for each row. Text from right to left in a row from left to right can give more than one rectangle for a row.
- `place_at` gives the character of a row of text that is nearest to the point. A point above, below or between the rows of text has no place.
- `place`, `page_at`, `boxes`, `span` and `place_at` are exact to the line, not to the character, for two texts: one with bytes that are not UTF-8, and one with soft hyphens that the module removed.
- A part of a fixed page can go past the edges of the page. The program that draws the page cuts it there.
- A document always has one page or more. A flow with no block has one page with no row.

## Speed

The table has the times for two documents of `scripts/bench-css`. The pages are 480 by 800 CSS pixels, and the fonts are the Roboto fonts of `examples/android/paper/testfonts`.

The book is the document of the style benchmarks: 13921 elements with a style sheet of 1500 rules, on 4128 pages. The novel has 40 chapters of 180 paragraphs of justified text: 532090 words in 3.0 MB, on 1447 pages. Its words come from 20000 different words, and a small number of them are frequent, as in a text of a person.

`bench/css/pages.fern` gives the times. Each time is the least of 12 runs on one x86-64 host on 2026-12-28, with `-O`.

| Step | Book, milliseconds | Novel, milliseconds |
|---|---|---|
| The style pass and `flow` | 71 | 21 |
| `shape` | 20 | 220 |
| `pages` | 11 | 79 |
| A new size of the page: `flow`, `shape_again` and `pages` | 27 | 106 |

The new size is 400 by 667 CSS pixels. The book has 4135 pages of that size, and the novel has 2085 pages. One run of the two layouts needs 63 MB of memory at most for the book, and 263 MB for the novel.

Chromium is the program to compare with. `bench/css/layout.js` gives the time of Chromium 159 for the novel with the same fonts. Its first layout is in a column of 480 CSS pixels, and its second layout is for a width of 400 CSS pixels.

| Work on the novel | `std/epub/page`, milliseconds | Chromium 159, milliseconds |
|---|---|---|
| The first layout | 319 | 332 |
| The layout for a new width | 106 | 119 |

The module is faster than Chromium for the two: it needs 96% of the time for the first layout, and 89% for a new width.

The two programs do not do the same work. Chromium ends a line at the last word that fits, and it makes no pages. The module finds the best lines of each paragraph with the algorithm of TeX, and it puts the lines on pages.

About 69% of the first layout is `shape`. It shapes each different word of a font one time, with the store of `std/typeset`. A text with fewer different words needs less time: with 612 different words, a novel of the same length needs 126 milliseconds for `shape`. A font with a rule that joins glyphs over a space does not permit the store. Without the store, `shape` needs 278 milliseconds for the novel.

About 87% of the time of `pages` is the line breaker of `std/paragraph`. Text with no hyphenation frequently does not fit the tolerance of TeX in a column of this width. For 29% of the paragraphs of the novel the line breaker does three passes.

`TestSelfHostStdPageCost` has documents that are made to cost much, with 100000 texts or blocks each. The time stays in proportion to the size for each of them. The memory does also: 100000 paragraphs of one letter need 160 MB.

## Executable example

```fern test name=std-epub-page-example
import "std/base64";
import "std/css";
import "std/epub/flow";
import "std/epub/page";
import "std/result";
import "std/truetype";
import "std/xml";

// A font with no outlines: a space of 250 units, and the letters `a`, `b`
// and `c` of 500 units each. An em has 1000 units, and the font goes 800
// units above the baseline and 200 units below it.
const FONT: string = "AAEAAAAHAEAAAgAwY21hcABBAO0AAAEMAAAARGdseWYAAAAAAAABYAAAAAFoZWFkXxZA4AAAAHwAAAA2aGhlYQMiATEAAAC0AAAAJGhtdHgFFAAAAAAA+AAAABRsb2NhAAAAAAAAAVAAAAAObWF4cAAHAAIAAADYAAAAIAABAAAAAQAABJgvyV8PPPUAAwPoAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAwACAAAAAAAAAAEAAAMg/zgAAAH0AAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAEAAEAAAAGAAAAAAAAAAAAAgAAAAAAAAAAAAAAAAAAAAAA+gAAAPoAAAEsAAAB9AAAAAAAAAAAAAIAAAADAAAAFAADAAEAAAAUAAQAMAAAAAgACAACAAAAIAAtAGP//wAAACAALQBh////4f/V/6IAAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";

function main(): i32 {
  let Ok(data) = base64.decode(FONT) else {
    return 1;
  };
  let Some(font) = truetype.parse(data) else {
    return 1;
  };
  let book = "<html xmlns=\"http://www.w3.org/1999/xhtml\"><head><title>One</title></head>"
    + "<body><p>abc abc abc abc</p><p>cab</p></body></html>";
  let Ok(d) = xml.parse(book) else {
    return 1;
  };
  // A page of 100 by 50 CSS pixels. The text is 20 pixels high: a letter
  // is 10 pixels wide, and a line is 20 pixels high.
  let styler = css.styler(css.screen(100.0, 50.0)).add(flow.sheet(), css.Agent).add(css.parse("body{font-size:20px} p{margin:0}"), css.Author);
  let f = flow.flow(d, styler.style(d), flow.options(100.0));
  let s = page.shape(f, page.fonts().add("serif", 400, false, font), [], page.layout(100.0, 50.0));
  let p = s.pages();
  // The first paragraph has two lines, and a page holds two lines.
  for k in 0..p.count() {
    for row in p.rows(k) {
      print("page " + k.to_string() + ": block " + row.block.to_string() + " line " + row.line.to_string() + " at " + (row.y / page.UNIT).to_string() + ", " + (row.width / page.UNIT).to_string() + " wide");
    }
  }
  // The glyphs of the row of the second page: three letters, 10 pixels
  // apart, on a baseline 16 pixels below the top of the page.
  let ink = s.ink(p, 2);
  for k in 0..ink.glyphs.len() {
    print((ink.xs[k] / page.UNIT).to_string() + "," + (ink.ys[k] / page.UNIT).to_string());
  }
  print(p.page_of(1).to_string());
  return 0;
}
```

```output
page 0: block 0 line 0 at 0, 100 wide
page 0: block 0 line 1 at 20, 30 wide
page 1: block 1 line 0 at 0, 30 wide
0,16
10,16
20,16
1
```

## Units

```fern
<<units>>=
// One CSS pixel has `UNIT` units.
pub const UNIT: i32 = 64;

const LIMIT: i32 = 0x3fffffff;

// `v` CSS pixels in units. A value that is not a number is 0.
function units(v: f64): i32 {
  if v != v {
    return 0;
  }
  let u = v * 64.0;
  if u >= 1073741823.0 {
    return LIMIT;
  }
  if u <= -1073741823.0 {
    return -LIMIT;
  }
  if u >= 0.0 { (u + 0.5) as i32 } else { -((0.5 - u) as i32) }
}

function limited(v: i64): i32 {
  if v > LIMIT as i64 { LIMIT } else if v < -(LIMIT as i64) { -LIMIT } else { v as i32 }
}

// The size of the column of a page in CSS pixels. `first_left` tells that
// the page 0 is a left page, as in a book whose pages go from right to
// left.
pub struct Layout { width: f64, height: f64, first_left: bool }

pub function layout(width: f64, height: f64): Layout {
  Layout { width: width, height: height, first_left: false }
}

// The size of a picture in CSS pixels, or 0 for a size that is not known.
pub struct Size { width: f64, height: f64 }
```

## The table of the fonts

The names of the families are in lower case, because CSS compares them without the case of the ASCII letters.

```fern
<<fonts>>=
pub struct Fonts {
  families: string[],
  weights: i32[],
  italics: bool[],
  fonts: truetype.Font[],
  generics: string[],
  targets: string[],
  languages: string[],
  patterns: hyphen.Patterns[],
}

// The most parts of a language tag that the module reads.
const MOST_PARTS: i32 = 8;

pub function fonts(): Fonts {
  Fonts { families: [], weights: [], italics: [], fonts: [], generics: [], targets: [], languages: [], patterns: [] }
}

// `f` with `font` as the font of `family` for the weight `weight`, from 1
// to 1000. `italic` tells that the font is italic or oblique. Some fonts
// can have the same family, weight and slope: a character gets the last
// one of them that has it. `truetype.Font.only` makes a font for a part of
// the characters.
pub function (own f: Fonts) add(family: string, weight: i32, italic: bool, font: truetype.Font): Fonts {
  Fonts { ...f, families: f.families.append(family.trim().to_lower()), weights: f.weights.append(weight), italics: f.italics.append(italic), fonts: f.fonts.append(font.with_character_table()) }
}

// `f` in which the generic name `generic` of CSS, such as "serif", is the
// family `family`.
pub function (own f: Fonts) named(generic: string, family: string): Fonts {
  Fonts { ...f, generics: f.generics.append(generic.trim().to_lower()), targets: f.targets.append(family.trim().to_lower()) }
}

// `f` with the patterns for the blocks of `language`, such as "en" or
// "en-GB". A block uses the patterns of the longest tag that is the start
// of its own tag, so "en" is for each block in English that has no
// patterns of its own.
pub function (own f: Fonts) hyphenated(language: string, patterns: hyphen.Patterns): Fonts {
  Fonts { ...f, languages: f.languages.append(plain_tag(language)), patterns: f.patterns.append(patterns) }
}

// The language tag `tag` in lower case, with hyphens between its parts.
function plain_tag(tag: string): string {
  tag.trim().to_lower().replace("_", "-")
}

// The tags for the search of a value for the language tag `tag`: the tag
// in lower case, and then each shorter tag, such as "en-gb" and "en".
pub function tags_of(tag: string): string[] {
  let parts = plain_tag(tag).split("-").take(MOST_PARTS);
  let out: string[] = [];
  for n in 0..parts.len() {
    out = out.append(parts.take(parts.len() - n).join("-"));
  }
  out
}

// The patterns for the language `tag`, when the table has them.
function patterns_for(f: Fonts, tag: string): Option[hyphen.Patterns] {
  for t in tags_of(tag) {
    if let Some(k) = f.languages.index_of(t) {
      return Some(f.patterns[k]);
    }
  }
  None
}
```

A value of `font-family` is a list of names with commas between them. A name can have quotation marks.

```fern
<<families>>=
// `name` with no quotation marks around it.
function bare(name: string): string {
  let b = name.as_bytes();
  let n = b.len();
  if n >= 2 && (b[0] == 0x22u8 || b[0] == 0x27u8) && b[n - 1] == b[0] {
    return name[1:n - 1].unwrap_or("").trim();
  }
  name
}

// The family of the name `name` of a `font-family` value: the family of a
// generic name, or the name.
function family_of(f: Fonts, name: string): string {
  let Some(k) = f.generics.index_of(name) else {
    return name;
  };
  f.targets[k]
}

// How far the weight `have` is from the weight `want`, in the order in
// which CSS tries the weights of a family. A smaller number is nearer.
function weight_distance(want: i32, have: i32): i32 {
  if have == want {
    return 0;
  }
  if want >= 400 && want <= 500 {
    if have > want && have <= 500 {
      return have - want;
    }
    return if have < want { 1000 + want - have } else { 3000 + have };
  }
  if want < 400 {
    return if have < want { want - have } else { 2000 + have };
  }
  if have > want { have - want } else { 2000 + want - have }
}

// `out` with the fonts of `family` that are nearest to the weight and to
// the slope, the last one of the table first.
function with_nearest(own out: i32[], f: Fonts, family: string, weight: i32, italic: bool): i32[] {
  let best: i32[] = [];
  let least = 0;
  for k in 0..f.families.len() {
    if f.families[k] != family {
      continue;
    }
    let far = weight_distance(weight, f.weights[k]) + (if f.italics[k] != italic { 10000 } else { 0 });
    if best.len() == 0 || far < least {
      best = [k];
      least = far;
    } else if far == least {
      best = best.append(k);
    }
  }
  out.concat(best.reverse())
}

// The fonts for a text with the family list `names`, the best first: the
// fonts of each family of the list that the table has, and then those of
// each other family of the table.
function order_of(f: Fonts, names: string, weight: i32, italic: bool): i32[] {
  let out: i32[] = [];
  let used: string[] = [];
  for part in names.split(",") {
    let family = family_of(f, bare(part.trim()).to_lower());
    if used.contains(family) {
      continue;
    }
    out = with_nearest(out, f, family, weight, italic);
    used = used.append(family);
  }
  for family in f.families {
    if !used.contains(family) {
      out = with_nearest(out, f, family, weight, italic);
      used = used.append(family);
    }
  }
  out
}
```

## The faces

A face of `std/typeset` is a font at a size for one script. A document can ask for many sizes. Thus a table finds the face of a font, a script and a size in a constant time. A second table finds the shaper of a font and a script. The shaper holds the prepared lookups of the font, and it does not change with the size.

```fern
<<tables>>=
// A set of keys. `slots` has the place of each key in `keys`, or -1.
struct Table { slots: i32[], keys: i64[] }

function table(): Table {
  Table { slots: empty_slots(16), keys: [] }
}

function empty_slots(size: i32): i32[] {
  let slots: i32[] = [];
  for _ in 0..size {
    slots = slots.append(-1);
  }
  slots
}

function slot_of(slots: i32[], keys: i64[], key: i64): i32 {
  let last = slots.len() - 1;
  let h = key as u64;
  let a = (h ^ h >> 33) * 0xff51afd7ed558ccdu64;
  let at = ((a ^ a >> 29) & last as u64) as i32;
  while slots[at] >= 0 && keys[slots[at]] != key {
    at = at + 1 & last;
  }
  at
}

// The place of `key` in the keys of `t`, or -1.
function (t: Table) find(key: i64): i32 {
  t.slots[slot_of(t.slots, t.keys, key)]
}

// `t` with `key`, which it does not have, as its last key.
function (own t: Table) with_key(key: i64): Table {
  let keys = t.keys.append(key);
  let slots = t.slots;
  if keys.len() * 2 > slots.len() {
    slots = empty_slots(slots.len() * 2);
    for k in 0..keys.len() - 1 {
      slots = slots.with(slot_of(slots, keys, keys[k]), k);
    }
  }
  Table { slots: slots.with(slot_of(slots, keys, key), keys.len() - 1), keys: keys }
}
```

`Build` is the state of `shape`. A paragraph gets only the faces that its text uses: `typeset.prepare` does work for each face of its list. `local` has those faces for the text that is in work, and `spot` has the place of each face in `local`.

`faces` can start with the faces of an old result, which are in no table. `first` is their count: the key `k` of `keys` is the face `first + k`.

```fern
<<the build>>=
struct Build {
  faces: typeset.Face[],
  first: i32,
  keys: Table,
  vertical: bool,
  shapers: typeset.Face[],
  shaper_keys: Table,
  scripts: string[],
  spot: i32[],
  local: i32[],
  text: typeset.Text,
  last: i32,
}

function build(vertical: bool): Build {
  Build { faces: [], first: 0, keys: table(), vertical: vertical, shapers: [], shaper_keys: table(), scripts: [], spot: [], local: [], text: typeset.text(), last: -1 }
}

// `b` in which `b.last` is the number of the script `tag`.
function (own b: Build) script(tag: string): Build {
  if let Some(k) = b.scripts.index_of(tag) {
    return Build { ...b, last: k };
  }
  Build { ...b, last: b.scripts.len(), scripts: b.scripts.append(tag) }
}

// `b` in which `b.last` is the place in `b.shapers` of the font `font` of
// `f` for the script `script` of `b.scripts`: a face with the size 0.
function (own b: Build) shaper(f: Fonts, font: i32, script: i32): Build {
  let key = font as i64 << 20 | script as i64;
  let k = b.shaper_keys.find(key);
  if k >= 0 {
    return Build { ...b, last: k };
  }
  let made = if b.vertical { typeset.vertical_face(f.fonts[font], b.scripts[script], 0) } else { typeset.face(f.fonts[font], b.scripts[script], 0) };
  Build { ...b, last: b.shapers.len(), shapers: b.shapers.append(made), shaper_keys: b.shaper_keys.with_key(key) }
}

// `b` in which `b.last` is the face of the font `font` of `f` for the
// script `tag` at `size` units for each em.
function (own b: Build) face(f: Fonts, font: i32, tag: string, size: i32): Build {
  b = b.script(tag);
  let script = b.last;
  let key = (font as i64 << 20 | script as i64) << 32 | size as i64;
  let k = b.keys.find(key);
  if k >= 0 {
    return Build { ...b, last: b.first + k };
  }
  b = b.shaper(f, font, script);
  let made = typeset.Face { ...b.shapers[b.last], size: size };
  Build { ...b, last: b.faces.len(), faces: b.faces.append(made), keys: b.keys.with_key(key), spot: b.spot.append(-1) }
}

// `b` in which `b.last` is the place in `b.local` of that face.
function (own b: Build) placed(f: Fonts, font: i32, tag: string, size: i32): Build {
  b = b.face(f, font, tag, size);
  let k = b.last;
  if b.spot[k] >= 0 {
    return Build { ...b, last: b.spot[k] };
  }
  Build { ...b, last: b.local.len(), spot: b.spot.with(k, b.local.len()), local: b.local.append(k) }
}

// `b` with no text in work.
function (own b: Build) cleared(): Build {
  let spot = b.spot;
  for k in b.local {
    spot = spot.with(k, -1);
  }
  Build { ...b, spot: spot, local: [], text: typeset.text() }
}

// The faces of the text that is in work.
function (b: Build) faces_in_work(): typeset.Face[] {
  let out: typeset.Face[] = [];
  for k in b.local {
    out = out.append(b.faces[k]);
  }
  out
}
```

## The text of a block

Each character gets the first font of the order of its style that has a glyph for it. A mark or a joiner stays in the font of the character before it, when that font has it: a mark in a different font does not go on its base.

```fern
<<the text of a block>>=
// The first font of `order` that has a glyph for `c`, or the first font
// of `order`. With no font it is -1.
function font_with(f: Fonts, order: i32[], c: i32): i32 {
  for k in order {
    if f.fonts[k].glyph(c) != 0 {
      return k;
    }
  }
  if order.len() > 0 { order[0] } else { -1 }
}

// The font of `order` that gives the height of a line with no text: the
// first one that has a space, or the first one.
function strut(f: Fonts, order: i32[]): i32 {
  font_with(f, order, 32)
}

// Does `c` stay in the font `k` of the character before it?
function stays(f: Fonts, k: i32, c: i32): bool {
  if k < 0 || f.fonts[k].glyph(c) == 0 {
    return false;
  }
  (c as char).is_mark() || c == 0x200C || c == 0x200D
}

// `b` with the bytes from `from` to `to` of `part` in the font `font` of
// `f`, or with no face when `font` is -1.
function (own b: Build) piece(f: Fonts, part: string, from: i32, to: i32, font: i32, tag: string, size: i32): Build {
  if to <= from {
    return b;
  }
  let face = -1;
  if font >= 0 {
    b = b.placed(f, font, tag, size);
    face = b.last;
  }
  Build { ...b, text: b.text.add(part[from:to].unwrap_or(""), face) }
}

// `b` with the bytes from `from` to `to` of `part`, which have one script.
function (own b: Build) covered(f: Fonts, part: string, from: i32, to: i32, order: i32[], tag: string, size: i32): Build {
  let bytes = part.as_bytes();
  let start = from;
  let current = -1;
  let i = from;
  while i < to {
    let (c, width) = if bytes[i] < 0x80u8 { (bytes[i] as i32, 1) } else { utf8.decode_at(part, i).unwrap_or((0xFFFD, 1)) };
    // The first font of the order that has the character is the result
    // with `stays` and without it.
    let same = current >= 0 && current == order[0] && f.fonts[current].glyph(c) != 0;
    let k = if same || stays(f, current, c) { current } else { font_with(f, order, c) };
    if k != current && i > start {
      b = b.piece(f, part, start, i, current, tag, size);
      start = i;
    }
    current = k;
    i += width;
  }
  b.piece(f, part, start, to, current, tag, size)
}

// `b` with `part` in the fonts `order` at `size`.
function (own b: Build) written(f: Fonts, part: string, order: i32[], size: i32): Build {
  let clean = utf8.from_bytes_lossy(part.as_bytes());
  for run in unicode.script_runs(clean) {
    b = b.covered(f, clean, run.start, run.end, order, shape.script_tag(run.script), size);
  }
  b
}

// The most characters that go side by side in a vertical line.
const SIDE_BY_SIDE: i32 = 6;

// `b` with `part` side by side across a vertical line, one em high. A text
// that is wider than 1.1 em gets a smaller font, and the spaces at the
// ends of `part` stay in the vertical line. A text with a space in it or
// with too many characters stays in the vertical line also.
function (own b: Build) side_by_side(f: Fonts, part: string, order: i32[], size: i32): Build {
  let clean = utf8.from_bytes_lossy(part.as_bytes());
  let text = clean.trim();
  if text == "" || text.contains(" ") || text.contains("\n") || text.codepoint_count() > SIDE_BY_SIDE {
    return b.written(f, clean, order, size);
  }
  let from = clean.index_of(text).unwrap_or(0);
  b = b.written(f, clean[0:from].unwrap_or(""), order, size);
  let (c, _) = utf8.decode_at(text, 0).unwrap_or((0xFFFD, 1));
  let font = font_with(f, order, c);
  let tag = shape.script_tag(unicode.script_runs(text)[0].script);
  b = b.face(f, font, tag, size);
  let one = typeset.prepare(typeset.text().add(text, 0), [b.faces[b.last]], typeset.options());
  let most = size as i64 * 11 / 10;
  let wide = one.width_of(0, LIMIT) as i64;
  b = b.placed(f, font, tag, if wide > most { (size as i64 * most / wide) as i32 } else { size });
  b = Build { ...b, text: b.text.add_across(text, b.last, size) };
  b.written(f, clean[from + text.len():clean.len()].unwrap_or(""), order, size)
}

// `part` with no soft hyphen.
function unhyphenated(part: string): string {
  if !part.contains("\u{00AD}") {
    return part;
  }
  let b = part.as_bytes();
  let out = builder.new(b.len());
  let i = 0;
  while i < b.len() {
    if i + 1 < b.len() && b[i] == 0xc2u8 && b[i + 1] == 0xadu8 {
      i += 2;
    } else {
      out.push_byte(b[i]);
      i += 1;
    }
  }
  let text = out.take();
  text
}
```

## The outline of a text

A program that paints text into a drawing needs one path for a text and not the rows of a page. `Fonts.outline` gives that path.

```fern
<<the outline of a text>>=
// A text on one line as a path. An em is 1, and y goes down. The text
// starts at (0, 0), which is on its baseline, and `width` is the distance
// to its end. `ascent` is the height of its fonts above the baseline, and
// `descent` is their depth below it.
pub struct Outline { path: vector.Path, width: f64, ascent: f64, descent: f64 }

// The units of an em of an outline.
const EM: i32 = 16384;

// The outline of `text` in the fonts of the list `family`, as the
// `font-family` property has it. `spacing` is the space after each
// character in ems. `rtl` tells that the text goes from right to left. A
// glyph with no outline has its width only.
pub function (f: Fonts) outline(text: string, family: string, weight: i32, italic: bool, spacing: f64, rtl: bool): Outline {
  let space = (spacing * (EM as f64)).round() as i32;
  let b = Build { ...build(false), text: typeset.text().spaced(space) }.written(f, text, order_of(f, family, weight, italic), EM);
  let faces = b.faces_in_work();
  let p = typeset.prepare(b.text, faces, typeset.Options { ...typeset.options(), direction: if rtl { bidi.Rtl } else { bidi.Ltr } });
  let out = vector.path();
  let (ascent, descent) = (0, 0);
  // A line has no width for the spaces at its end. They are at its left
  // when it goes from right to left.
  let width = p.width_of(0, text.len());
  for l in p.lines([LIMIT]) {
    let g = p.glyphs(l);
    let left = if l.rtl { width - l.width } else { 0 };
    for k in 0..g.glyphs.len() {
      if g.faces[k] >= 0 && g.glyphs[k] >= 0 {
        let font = faces[g.faces[k]].shaper.font;
        let one = 1.0 / (font.units_per_em as f64);
        let (x, y) = ((left + g.xs[k]) as f64 / (EM as f64), g.ys[k] as f64 / (EM as f64));
        out = out.with_path(font.path(g.glyphs[k]), vector.Matrix { a: one, b: 0.0, c: 0.0, d: 0.0 - one, e: x, f: 0.0 - y });
      }
    }
    ascent = ascent.max(l.ascent);
    descent = descent.max(l.descent);
  }
  let em = EM as f64;
  Outline { path: out, width: width as f64 / em, ascent: ascent as f64 / em, descent: descent as f64 / em }
}
```

## The pictures

```fern
<<pictures>>=
// `v`, or 0 when `v` is not a number above 0.
function positive(v: f64): f64 {
  if v > 0.0 && v - v == 0.0 { v } else { 0.0 }
}

// The size of the picture `p` in CSS pixels. `natural` is the size of its
// file. The picture is not wider than `width` and not higher than
// `height`. With `fixed`, that is so only for a picture whose size the
// document does not give.
function size_of(p: flow.Picture, natural: Size, width: f64, height: f64, fixed: bool): Size {
  let nw = positive(natural.width * p.zoom);
  let nh = positive(natural.height * p.zoom);
  let w = positive(p.width);
  let h = positive(p.height);
  if w == 0.0 && h == 0.0 {
    w = nw;
    h = nh;
  } else if w == 0.0 {
    w = if nh > 0.0 { h * nw / nh } else { 0.0 };
  } else if h == 0.0 {
    h = if nw > 0.0 { w * nh / nw } else { 0.0 };
  }
  let whole = Size { width: w, height: h };
  if fixed && positive(p.width) + positive(p.height) > 0.0 { whole } else { fitted(whole, positive(width), positive(height)) }
}

// `s` at the largest scale of 1 at most at which it is not wider than
// `width` and not higher than `height`.
function fitted(s: Size, width: f64, height: f64): Size {
  let scale = 1.0;
  if s.width > width {
    scale = width / s.width;
  }
  if s.height * scale > height {
    scale = height / s.height;
  }
  Size { width: positive(s.width * scale), height: positive(s.height * scale) }
}
```

## The shaped text

`Shaped.texts` has the text of each `Text` block and of each marker. `text_of[b]` and `marker_of[b]` are the places of the text and of the marker of the block `b`, or -1. The faces of the text `t` are `used[used_from[t]..used_from[t + 1]]`, and each is a place in `faces`.

`ends[r]` is the end of the run `r` in the text of its block. The offsets of `std/typeset` are offsets in that text and not in `Flow.text`: the text of a block can lose its soft hyphens, and bytes that are not UTF-8 change.

`sizes`, `ascents`, `descents` and `gaps` have the font size and the metrics of the first font of each style, in units. `tops` has the top of the em box of that font above the baseline.

`note_of[j]` is the place of the text of the `Ruby` `j` of the flow, or -1 for one that is in no block.

```fern
<<pub struct Shaped>>=
pub struct Shaped {
  source: flow.Flow,
  width: i32,
  height: i32,
  first_left: bool,
  faces: typeset.Face[],
  texts: typeset.Prepared[],
  text_of: i32[],
  marker_of: i32[],
  used: i32[],
  used_from: i32[],
  ends: i32[],
  sizes: i32[],
  ascents: i32[],
  descents: i32[],
  gaps: i32[],
  widths: i32[],
  heights: i32[],
  tops: i32[],
  note_of: i32[],
}
```

```fern
<<shape>>=
// The lists of `shape` that get one entry for each text.
struct Texts { texts: typeset.Prepared[], used: i32[], used_from: i32[], words: typeset.Words }

// `t` with the text in work of `b` in the place of the text `k`. The two
// texts have the same faces.
function (own t: Texts) changed(k: i32, b: Build, o: typeset.Options): Texts {
  let (made, words) = typeset.prepare_with(b.text, b.faces_in_work(), o, t.words, b.local);
  Texts { ...t, texts: t.texts.with(k, made), words: words }
}

// `t` with the text in work of `b` as its last text.
function (own t: Texts) with_text(b: Build, o: typeset.Options): Texts {
  let (made, words) = typeset.prepare_with(b.text, b.faces_in_work(), o, t.words, b.local);
  let used = t.used;
  for k in b.local {
    used = used.append(k);
  }
  Texts { texts: t.texts.append(made), used: used, used_from: t.used_from.append(used.len()), words: words }
}

function is_justified(a: flow.Align): bool {
  match a {
    flow.Justify => true,
    _ => false,
  }
}

function is_text(k: flow.Kind): bool {
  match k {
    flow.Text => true,
    _ => false,
  }
}

// 0 for `Manual`, 1 for `Automatic` and 2 for `Never`.
function hyphens_of(h: flow.Hyphens): i32 {
  match h {
    flow.Automatic => 1,
    flow.Never => 2,
    _ => 0,
  }
}

// The options of `std/typeset` for the block `b`, whose element has the
// language `lang`.
function options_for(f: Fonts, b: flow.Block, lang: string): typeset.Options {
  let o = typeset.options();
  let patterns = if hyphens_of(b.hyphens) == 1 { patterns_for(f, lang) } else { None };
  typeset.Options { ...o, justify: is_justified(b.align), patterns: patterns, direction: if b.rtl { bidi.Rtl } else { bidi.Ltr } }
}

// The style `k` of `f`, or a style with no font for a place outside the
// list.
function style_of(f: flow.Flow, k: i32): flow.Inline {
  if k >= 0 && k < f.styles.len() {
    return f.styles[k];
  }
  let black = css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 };
  flow.Inline { family: "", size: 0.0, weight: 400, italic: false, caps: false, color: black, underline: false, strike: false, shift: 0, spacing: 0.0, wrap: true, across: false, mark: "", mark_color: black, lang: "" }
}

// The fonts of each style of `f`.
function orders_of(fonts: Fonts, f: flow.Flow): i32[][] {
  let out: i32[][] = [];
  for s in f.styles {
    out = out.append(order_of(fonts, s.family, s.weight, s.italic));
  }
  out
}

// The fonts of the style `k`, or no font for a place outside the list.
function order_at(orders: i32[][], k: i32): i32[] {
  if k >= 0 && k < orders.len() { orders[k] } else { [] }
}

// What `shape` knows of the flow: the fonts and the size of each style,
// and the size of each picture in units.
struct Known { orders: i32[][], sizes: i32[], widths: i32[], heights: i32[] }

// How much of a picture of the height `height` is below the baseline of
// its line: one half in a vertical line, whose baseline is its center.
function half_below(f: flow.Flow, height: i32): i32 {
  if f.vertical { height / 2 } else { 0 }
}

// `b` with the run `r` of the block `block`, or with a part of it, after
// its text.
function (own b: Build) run(fonts: Fonts, f: flow.Flow, known: Known, block: flow.Block, r: flow.Run): Build {
  let style = style_of(f, r.style);
  let order = order_at(known.orders, r.style);
  let size = if r.style >= 0 && r.style < known.sizes.len() { known.sizes[r.style] } else { 0 };
  if r.picture >= 0 && r.picture < known.widths.len() {
    let face = -1;
    let below = half_below(f, known.heights[r.picture]);
    if order.len() > 0 {
      b = b.placed(fonts, strut(fonts, order), "DFLT", size);
      face = b.last;
    }
    return Build { ...b, text: b.text.add_box(face, known.widths[r.picture], known.heights[r.picture] - below, below) };
  }
  let part = if hyphens_of(block.hyphens) == 2 { unhyphenated(f.part(r)) } else { f.part(r) };
  b = Build { ...b, text: b.text.spaced(units(style.spacing)).joined(!style.wrap) };
  if f.vertical && style.across && order.len() > 0 {
    return b.side_by_side(fonts, part, order, size);
  }
  b.written(fonts, part, order, size)
}

// The size in units of each picture of `f` in a column of the page `l`,
// whose lines are not longer than `length`. A picture in a block is not
// wider than the text of the block. For vertical lines, the width of a
// picture is its height on the page.
function picture_sizes(f: flow.Flow, natural: Size[], l: Layout): Known {
  let length = if f.vertical { l.height } else { l.width };
  let column: f64[] = [];
  for _ in f.pictures {
    column = column.append(length);
  }
  for b in f.blocks {
    for k in b.from.max(0)..b.to.min(f.runs.len()) {
      let p = f.runs[k].picture;
      if p >= 0 && p < column.len() {
        column = column.with(p, length - b.left - b.right);
      }
    }
    if b.picture >= 0 && b.picture < column.len() {
      column = column.with(b.picture, length - b.left - b.right);
    }
  }
  let widths: i32[] = [];
  let heights: i32[] = [];
  for k in 0..f.pictures.len() {
    let given = if k < natural.len() { natural[k] } else { Size { width: 0.0, height: 0.0 } };
    let s = if f.vertical { size_of(f.pictures[k], given, l.width, column[k], false) } else { size_of(f.pictures[k], given, column[k], l.height, f.areas.len() > 0) };
    widths = widths.append(units(if f.vertical { s.height } else { s.width }));
    heights = heights.append(units(if f.vertical { s.width } else { s.height }));
  }
  Known { orders: [], sizes: [], widths: widths, heights: heights }
}

// The metrics of the first font of each style of `f` in units, in a
// `Shaped` with no text.
function metrics_of(fonts: Fonts, f: flow.Flow, known: Known, l: Layout): Shaped {
  let ascents: i32[] = [];
  let descents: i32[] = [];
  let gaps: i32[] = [];
  let tops: i32[] = [];
  for k in 0..f.styles.len() {
    let order = known.orders[k];
    if order.len() == 0 {
      ascents = ascents.append(0);
      descents = descents.append(0);
      gaps = gaps.append(0);
      tops = tops.append(0);
      continue;
    }
    let font = fonts.fonts[strut(fonts, order)];
    let em = (font.units_per_em as i64).max(1);
    let size = known.sizes[k] as i64;
    // The middle of the font is on the center of a vertical line.
    let middle = if f.vertical { (font.ascender as i64 + font.descender as i64) / 2 } else { 0 };
    ascents = ascents.append(limited((font.ascender as i64 - middle) * size / em));
    descents = descents.append(limited((middle - font.descender as i64) * size / em));
    gaps = gaps.append(limited(font.line_gap as i64 * size / em));
    tops = tops.append(if f.vertical { limited(size / 2) } else { limited(font.em_top as i64 * size / em) });
  }
  Shaped {
    source: f,
    width: units(if f.vertical { l.height } else { l.width }).max(0),
    height: units(if f.vertical { l.width } else { l.height }).max(0),
    first_left: l.first_left,
    faces: [],
    texts: [],
    text_of: [],
    marker_of: [],
    used: [],
    used_from: [0],
    ends: [],
    sizes: known.sizes,
    ascents: ascents,
    descents: descents,
    gaps: gaps,
    widths: known.widths,
    heights: known.heights,
    tops: tops,
    note_of: [],
  }
}

// What `shape` knows of `f` for the fonts `fonts` and the page `l`.
function known_of(fonts: Fonts, f: flow.Flow, natural: Size[], l: Layout): Known {
  let k = picture_sizes(f, natural, l);
  let sizes: i32[] = [];
  for s in f.styles {
    sizes = sizes.append(units(s.size).max(0));
  }
  Known { ...k, orders: orders_of(fonts, f), sizes: sizes }
}

// Can the block `k` of `f` use its text of `old`? It can when `same`
// tells that the blocks, the runs and the styles did not change, and the
// block has no picture in a line.
function reusable(old: Shaped, f: flow.Flow, same: bool, k: i32): bool {
  if !same || k >= old.text_of.len() || old.text_of[k] < 0 {
    return false;
  }
  let b = f.blocks[k];
  for r in b.from.max(0)..b.to.min(f.runs.len()) {
    if f.runs[r].picture >= 0 {
      return false;
    }
  }
  true
}
```

`shape_again` keeps the text of a block and its faces. The faces of the old result come first in the new list of faces. Thus a place in `used` of the old result is a place in the new list.

```fern
<<shape>>=
// The state of `shape`: the faces, the texts, and the lists of the
// result with one entry for each block, run or ruby. `next` is the next
// ruby of the block in work, and `group` is the start of its text.
struct Work { build: Build, texts: Texts, text_of: i32[], marker_of: i32[], ends: i32[], note_of: i32[], next: i32, group: i32 }

// `t` with the text `k` of `old` as its last text.
function (own t: Texts) kept(old: Shaped, k: i32): Texts {
  let used = t.used;
  for j in old.used_from[k]..old.used_from[k + 1] {
    used = used.append(old.used[j]);
  }
  Texts { ...t, texts: t.texts.append(old.texts[k]), used: used, used_from: t.used_from.append(used.len()) }
}

// `w` with the marker of the block `k` of `f`, when it has one.
function (own w: Work) marker(fonts: Fonts, f: flow.Flow, known: Known, k: i32): Work {
  let b = f.blocks[k];
  if b.marker.len() == 0 {
    return Work { ...w, marker_of: w.marker_of.append(-1) };
  }
  let size = if b.style >= 0 && b.style < known.sizes.len() { known.sizes[b.style] } else { 0 };
  let build = w.build.written(fonts, b.marker, order_at(known.orders, b.style), size);
  let o = typeset.options();
  let texts = w.texts.with_text(build, typeset.Options { ...o, justify: false, direction: if b.rtl { bidi.Rtl } else { bidi.Ltr } });
  Work { ...w, build: build.cleared(), texts: texts, marker_of: w.marker_of.append(texts.texts.len() - 1) }
}

// `b` with its text from the byte `from` as a group of `width` units.
function (own b: Build) held(from: i32, width: i32): Build {
  Build { ...b, text: b.text.held(from, width) }
}

// The rubies of the block `b` of `f`: the first one, and the one after the
// last.
function rubies_in(f: flow.Flow, b: flow.Block): (i32, i32) {
  let from = b.from.max(0);
  let to = b.to.min(f.runs.len());
  if f.rubies.len() == 0 || to <= from {
    return (0, 0);
  }
  (ruby_from(f, f.runs[from].from), ruby_from(f, f.runs[to - 1].to))
}

// The first ruby of `f` that starts at the byte `at` or after it.
function ruby_from(f: flow.Flow, at: i32): i32 {
  let lo = 0;
  let hi = f.rubies.len();
  while lo < hi {
    let mid = lo + (hi - lo) / 2;
    if f.rubies[mid].from < at {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  lo
}

function same_mark(a: flow.Ruby, b: flow.Ruby): bool {
  a.mark && b.mark && a.style == b.style && a.text == b.text
}

// The emphasis mark `text`, or a circle when no font of `order` has the
// mark. "" when no font has the circle.
function mark_for(f: Fonts, order: i32[], text: string): string {
  let hole = text == "◦" || text == "△" || text == "◎" || text == "﹆";
  for mark in [text, if hole { "○" } else { "●" }] {
    let c = utf8.decode_at(mark, 0).unwrap_or((32, 1)).0;
    let k = font_with(f, order, c);
    if k >= 0 && f.fonts[k].glyph(c) != 0 {
      return mark;
    }
  }
  ""
}

// `w` with the text of the ruby `j` of `f`, which is `width` units wide or
// more. The text in work is empty.
function (own w: Work) note(fonts: Fonts, f: flow.Flow, known: Known, j: i32, rtl: bool, width: i32): Work {
  let r = f.rubies[j];
  if r.mark && j > 0 && same_mark(f.rubies[j - 1], r) && w.note_of[j - 1] >= 0 {
    return Work { ...w, note_of: w.note_of.with(j, w.note_of[j - 1]) };
  }
  let size = if r.style >= 0 && r.style < known.sizes.len() { known.sizes[r.style] } else { 0 };
  let order = order_at(known.orders, r.style);
  let build = w.build.written(fonts, if r.mark { mark_for(fonts, order, r.text) } else { r.text }, order, size).held(0, width);
  let o = typeset.Options { ...typeset.options(), justify: false, direction: if rtl { bidi.Rtl } else { bidi.Ltr } };
  if w.note_of[j] >= 0 {
    return Work { ...w, texts: w.texts.changed(w.note_of[j], build, o), build: build.cleared() };
  }
  let texts = w.texts.with_text(build, o);
  Work { ...w, build: build.cleared(), texts: texts, note_of: w.note_of.with(j, texts.texts.len() - 1) }
}

function (w: Work) width_of_note(j: i32): i32 {
  w.texts.texts[w.note_of[j]].width_of(0, LIMIT)
}

// `w` with the run `r` of the block `b` after the text in work. The text
// of a ruby is a group that is as wide as the text at its side. `next` is
// the next ruby of the block, and `last` is the end of its rubies.
function (own w: Work) run(fonts: Fonts, f: flow.Flow, known: Known, b: flow.Block, r: flow.Run, last: i32): Work {
  let at = r.from;
  while at < r.to {
    let j = w.next;
    if j >= last || f.rubies[j].from >= r.to {
      return Work { ...w, build: w.build.run(fonts, f, known, b, flow.Run { ...r, from: at }) };
    }
    let u = f.rubies[j];
    if at == u.from {
      w = Work { ...w, group: w.build.text.text.len() };
    }
    let to = (if at < u.from { u.from } else { u.to.min(r.to) }).max(at);
    w = Work { ...w, build: w.build.run(fonts, f, known, b, flow.Run { ...r, from: at, to: to }) };
    if to >= u.to {
      let width = if u.mark { 0 } else { w.width_of_note(j) };
      w = Work { ...w, build: w.build.held(w.group, width), next: j + 1 };
    }
    at = to;
  }
  w
}

// `w` with the text of the block `k` of `f`.
function (own w: Work) block(fonts: Fonts, f: flow.Flow, known: Known, k: i32): Work {
  let b = f.blocks[k];
  if !is_text(b.kind) {
    return Work { ...w, text_of: w.text_of.append(-1) };
  }
  let (first, last) = rubies_in(f, b);
  for j in first..last {
    w = w.note(fonts, f, known, j, b.rtl, 0);
  }
  w = Work { ...w, next: first };
  for r in b.from.max(0)..b.to.min(f.runs.len()) {
    w = w.run(fonts, f, known, b, f.runs[r], last);
    w = Work { ...w, ends: w.ends.with(r, w.build.text.text.len()) };
  }
  let texts = w.texts.with_text(w.build, options_for(fonts, b, style_of(f, b.style).lang));
  let at = texts.texts.len() - 1;
  w = Work { ...w, build: w.build.cleared(), texts: texts, text_of: w.text_of.append(at) };
  for j in first..last {
    if f.rubies[j].mark {
      continue;
    }
    let g = w.texts.texts[at].text.groups;
    let q = 3 * (j - first);
    let wide = if q < g.len() { w.texts.texts[at].width_of(g[q], g[q + 1]) } else { 0 };
    if wide > w.width_of_note(j) {
      w = w.note(fonts, f, known, j, b.rtl, wide);
    }
  }
  w
}

// `w` with the text and the ends of the runs of the block `k`, which are
// those of `old`.
function (own w: Work) block_of(old: Shaped, f: flow.Flow, k: i32): Work {
  let b = f.blocks[k];
  let at = w.texts.texts.len();
  let texts = w.texts.kept(old, old.text_of[k]);
  let ends = w.ends;
  for r in b.from.max(0)..b.to.min(f.runs.len()) {
    ends = ends.with(r, old.ends[r]);
  }
  let note_of = w.note_of;
  let (first, last) = rubies_in(f, b);
  for j in first..last {
    if j > first && old.note_of[j] == old.note_of[j - 1] {
      note_of = note_of.with(j, note_of[j - 1]);
      continue;
    }
    note_of = note_of.with(j, texts.texts.len());
    texts = texts.kept(old, old.note_of[j]);
  }
  Work { ...w, texts: texts, text_of: w.text_of.append(at), ends: ends, note_of: note_of }
}

// `w` with the marker of the block `k`, which is that of `old`.
function (own w: Work) marker_of_old(old: Shaped, k: i32): Work {
  if old.marker_of[k] < 0 {
    return Work { ...w, marker_of: w.marker_of.append(-1) };
  }
  let at = w.texts.texts.len();
  let texts = w.texts.kept(old, old.marker_of[k]);
  Work { ...w, texts: texts, marker_of: w.marker_of.append(at) }
}

function shaped(old: Shaped, same: bool, f: flow.Flow, fonts: Fonts, natural: Size[], l: Layout): Shaped {
  let known = known_of(fonts, f, natural, l);
  let ends: i32[] = [];
  for _ in f.runs {
    ends = ends.append(0);
  }
  let note_of: i32[] = [];
  for _ in f.rubies {
    note_of = note_of.append(-1);
  }
  let start = build(f.vertical);
  if same {
    start = Build { ...start, faces: old.faces, first: old.faces.len(), spot: empty_slots(old.faces.len()) };
  }
  let w = Work { build: start, texts: Texts { texts: [], used: [], used_from: [0], words: typeset.words() }, text_of: [], marker_of: [], ends: ends, note_of: note_of, next: 0, group: 0 };
  for k in 0..f.blocks.len() {
    if reusable(old, f, same, k) {
      w = w.block_of(old, f, k);
      w = w.marker_of_old(old, k);
    } else {
      w = w.block(fonts, f, known, k);
      w = w.marker(fonts, f, known, k);
    }
  }
  let s = metrics_of(fonts, f, known, l);
  Shaped { ...s, faces: w.build.faces, texts: w.texts.texts, text_of: w.text_of, marker_of: w.marker_of, used: w.texts.used, used_from: w.texts.used_from, ends: w.ends, note_of: w.note_of }
}

// The shaped text of the flow `f` for the fonts `fonts`. `natural[k]` is
// the size of the file of the picture `k` of `f.pictures`. `l` is the
// column of a page, and its width is the width that the flow got.
pub function shape(f: flow.Flow, fonts: Fonts, natural: Size[], l: Layout): Shaped {
  let none = flow.Flow { text: "", blocks: [], runs: [], styles: [], pictures: [], rubies: [], links: [], ids: [], places: [], below: 0.0, vertical: false, areas: [] };
  shaped(metrics_of(fonts, none, Known { orders: [], sizes: [], widths: [], heights: [] }, l), false, f, fonts, natural, l)
}
```

The faces of the old result are not in the tables of the new `Build`. A block that is shaped again makes its faces again, after the old faces. The cost is a small count of faces that are in the list two times.

```fern
<<shape>>=
function same_style(a: flow.Inline, b: flow.Inline): bool {
  if a.family != b.family || a.size != b.size || a.weight != b.weight || a.italic != b.italic {
    return false;
  }
  a.spacing == b.spacing && a.wrap == b.wrap && a.across == b.across && a.mark == b.mark && a.lang == b.lang
}

function same_run(a: flow.Run, b: flow.Run): bool {
  a.from == b.from && a.to == b.to && a.style == b.style && a.picture == b.picture
}

function same_block(a: flow.Block, b: flow.Block): bool {
  if a.from != b.from || a.to != b.to || a.style != b.style || a.rtl != b.rtl || a.marker != b.marker {
    return false;
  }
  is_text(a.kind) == is_text(b.kind) && is_justified(a.align) == is_justified(b.align) && hyphens_of(a.hyphens) == hyphens_of(b.hyphens)
}

function same_styles(a: flow.Flow, b: flow.Flow): bool {
  for k in 0..a.styles.len() {
    if !same_style(a.styles[k], b.styles[k]) {
      return false;
    }
  }
  true
}

function same_runs(a: flow.Flow, b: flow.Flow): bool {
  for k in 0..a.runs.len() {
    if !same_run(a.runs[k], b.runs[k]) {
      return false;
    }
  }
  true
}

function same_blocks(a: flow.Flow, b: flow.Flow): bool {
  for k in 0..a.blocks.len() {
    if !same_block(a.blocks[k], b.blocks[k]) {
      return false;
    }
  }
  true
}

function same_rubies(a: flow.Flow, b: flow.Flow): bool {
  if a.rubies.len() != b.rubies.len() {
    return false;
  }
  for k in 0..a.rubies.len() {
    let (x, y) = (a.rubies[k], b.rubies[k]);
    if x.from != y.from || x.to != y.to || x.style != y.style || x.mark != y.mark || x.text != y.text {
      return false;
    }
  }
  true
}

// Do `a` and `b` have the same text in the same blocks, runs and styles?
// The lengths of the blocks can be different.
function same_text(a: flow.Flow, b: flow.Flow): bool {
  if a.blocks.len() != b.blocks.len() || a.runs.len() != b.runs.len() || a.styles.len() != b.styles.len() || a.vertical != b.vertical || a.text != b.text {
    return false;
  }
  same_styles(a, b) && same_runs(a, b) && same_rubies(a, b) && same_blocks(a, b)
}

// The shaped text of the flow `f`, as `shape` gives it. `old` is the
// result for the same document and the same fonts, for a different size
// of the page. The call uses the text of each block of `old` that did
// not change.
pub function shape_again(old: Shaped, f: flow.Flow, fonts: Fonts, natural: Size[], l: Layout): Shaped {
  shaped(old, same_text(old.source, f), f, fonts, natural, l)
}
```

## The rows

`pages` first makes the list of all the rows of the document, and then it puts them on pages. The lists of `Rows` have one entry for each row.

`gap` is the space above the row. `flag` tells how the row starts. `GLUED` is for a row that stays on the page of the row before it. `PAGE`, `LEFT` and `RIGHT` are for a row that starts a page.

```fern
<<rows>>=
const GLUED: i32 = 1;

const PAGE: i32 = 2;

const LEFT: i32 = 4;

const RIGHT: i32 = 6;

struct Rows {
  block: i32[],
  line: i32[],
  x: i32[],
  width: i32[],
  up: i32[],
  down: i32[],
  gap: i32[],
  flag: i32[],
  all: typeset.Line[],
  first: i32[],
}

function (own r: Rows) with_row(block: i32, line: i32, x: i32, width: i32, up: i32, down: i32, gap: i32, flag: i32): Rows {
  Rows {
    ...r,
    block: r.block.append(block),
    line: r.line.append(line),
    x: r.x.append(x),
    width: r.width.append(width),
    up: r.up.append(up),
    down: r.down.append(down),
    gap: r.gap.append(gap),
    flag: r.flag.append(flag),
  }
}

// How the first row of the block `b` starts.
function start_of(b: flow.Block): i32 {
  match b.before {
    flow.Avoid => GLUED,
    flow.Page => PAGE,
    flow.LeftPage => LEFT,
    flow.RightPage => RIGHT,
    _ => 0,
  }
}
```

The height of a line is that of CSS. Each text of the line has a height: the leading of the block for the font size of the text. The space that the font does not fill goes above and below the text in two equal parts. The line is as high as the highest part above the baseline and the lowest part below it. The font of the block element is always one of the parts.

```fern
<<rows>>=
// The space above and below the baseline for text of the style `k` in a
// block with the leading `leading`.
function (s: Shaped) reach(k: i32, leading: flow.Leading): (i32, i32) {
  if k < 0 || k >= s.sizes.len() {
    return (0, 0);
  }
  let filled = s.ascents[k] as i64 + s.descents[k] as i64;
  let height = match leading {
    flow.Times(by) => units(by * (s.sizes[k] as f64) / 64.0) as i64,
    flow.Pixels(by) => units(by) as i64,
    _ => filled + s.gaps[k] as i64,
  };
  let up = s.ascents[k] as i64 + (height.max(0) - filled) / 2;
  (limited(up), limited(height.max(0) - up))
}

// The first run from `from` to `to - 1` that ends after the byte `at` of
// the text of its block, or `to - 1`.
function (s: Shaped) run_at(from: i32, to: i32, at: i32): i32 {
  let lo = from;
  let hi = to - 1;
  while lo < hi {
    let mid = lo + (hi - lo) / 2;
    if s.ends[mid] > at {
      hi = mid;
    } else {
      lo = mid + 1;
    }
  }
  lo
}

// The space above and below the baseline of the line `l` of the block
// `b`.
function (s: Shaped) height_of(b: flow.Block, l: typeset.Line): (i32, i32) {
  let (up, down) = s.reach(b.style, b.leading);
  let from = b.from.max(0);
  let to = b.to.min(s.source.runs.len());
  if to <= from || l.to <= l.from {
    return (up, down);
  }
  for k in s.run_at(from, to, l.from)..to {
    let r = s.source.runs[k];
    if r.picture >= 0 && r.picture < s.heights.len() {
      let below = half_below(s.source, s.heights[r.picture]);
      up = up.max(s.heights[r.picture] - below);
      down = down.max(below);
    } else {
      let (a, d) = s.reach(r.style, b.leading);
      up = up.max(a);
      down = down.max(d);
    }
    if s.ends[k] >= l.to {
      break;
    }
  }
  (up, down)
}
```

The text of a ruby goes above its base, and it is one em box high. It first uses the space above the base in its own line. Then it uses the free space below the text of the line before it. When the two are not sufficient, the line becomes higher. In a book with a normal leading, no line thus changes its height.

```fern
<<rows>>=
// The rubies whose base is in the line `l` of the block `block`: the
// first one, and the one after the last.
function (s: Shaped) notes_in(block: i32, l: typeset.Line): (i32, i32) {
  if s.source.rubies.len() == 0 || l.to <= l.from {
    return (0, 0);
  }
  (ruby_from(s.source, s.byte_of(block, l.from)), ruby_from(s.source, s.byte_of(block, l.to)))
}

// How far the em box goes up from the baseline in the font of the byte
// `at` of the text `t`.
function (s: Shaped) box_top(t: i32, at: i32): i32 {
  let k = s.face_of(t, s.texts[t].text.face_of(at));
  if k < 0 {
    return 0;
  }
  let face = s.faces[k];
  if s.source.vertical { face.size / 2 } else { limited(in_units(face, face.shaper.font.em_top)) }
}

// How far the text goes up from the baseline at the byte `at` of the
// block `block`, without the text of a ruby.
function (s: Shaped) top_at(block: i32, at: i32): i32 {
  let b = s.source.blocks[block];
  let r = s.source.runs[s.run_at(b.from.max(0), b.to.min(s.source.runs.len()), at)];
  if r.picture >= 0 && r.picture < s.heights.len() {
    return s.heights[r.picture] - half_below(s.source, s.heights[r.picture]);
  }
  limited(s.box_top(s.text_of[block], at) as i64 + s.rise(r.style) as i64)
}

function (s: Shaped) size_of_note(j: i32): i32 {
  let k = s.source.rubies[j].style;
  if k >= 0 && k < s.sizes.len() { s.sizes[k] } else { 0 }
}

// How far the rubies of the line `l` of the block `block` go up from the
// baseline, or 0 for a line with no ruby.
function (s: Shaped) reach_of_notes(block: i32, l: typeset.Line): i32 {
  let out = 0;
  let (first, last) = s.notes_in(block, l);
  for j in first..last {
    let base = s.top_at(block, s.byte_in(block, s.source.rubies[j].from));
    out = out.max(limited(base as i64 + s.size_of_note(j) as i64));
  }
  out
}

// The free space below text of the style `k` in a line that goes `down`
// units below its baseline.
function (s: Shaped) under(k: i32, down: i32): i32 {
  if k >= 0 && k < s.sizes.len() { (down - (s.sizes[k] - s.tops[k])).max(0) } else { 0 }
}

// The free space below the last row of `r`.
function (r: Rows) free_below(s: Shaped): i32 {
  let last = r.block.len() - 1;
  if last < 0 || s.text_of[r.block[last]] < 0 {
    return 0;
  }
  s.under(s.source.blocks[r.block[last]].style, r.down[last])
}
```

A line starts at the left edge of its block, and the alignment of the block moves it. The first line is shorter by the indent.

```fern
<<rows>>=
// 0 for a block whose lines start at the left, 1 for lines in the middle
// and 2 for lines that end at the right.
function side_of(b: flow.Block): i32 {
  match b.align {
    flow.Left => 0,
    flow.Center => 1,
    flow.Right => 2,
    flow.End => if b.rtl { 0 } else { 2 },
    _ => if b.rtl { 2 } else { 0 },
  }
}

// The left end of a row of `width` units in a place of `room` units that
// starts at `from`.
function moved(from: i32, room: i32, width: i32, side: i32, rtl: bool): i32 {
  let free = room as i64 - width as i64;
  if side == 0 {
    return from;
  }
  if side == 1 {
    return limited(from as i64 + free.max(0) / 2);
  }
  limited(from as i64 + (if rtl { free } else { free.max(0) }))
}

// The place of the lines of a block: the left edge, the room of a line
// and of the first line, and the side of the lines.
struct Column { left: i32, room: i32, short: i32, side: i32, rtl: bool }

function (s: Shaped) column_of(b: flow.Block): Column {
  let left = units(b.left);
  let room = (s.width as i64 - left as i64 - units(b.right) as i64).max(0) as i32;
  let short = (room as i64 - units(b.indent) as i64).max(0) as i32;
  Column { left: left, room: room, short: short, side: side_of(b), rtl: b.rtl }
}

// The left end of the line `j` of the width `width` in the column `c` of
// a block with the indent `indent`.
function (c: Column) start_of_line(j: i32, width: i32, indent: i32): i32 {
  if j > 0 {
    return moved(c.left, c.room, width, c.side, c.rtl);
  }
  let from = if c.rtl { c.left } else { limited(c.left as i64 + indent as i64) };
  moved(from, c.short, width, c.side, c.rtl)
}

// Does the line `j` of the `count` lines of the block `b` stay on the
// page of the line before it?
function glued(b: flow.Block, j: i32, count: i32): bool {
  j > 0 && (b.whole || j < b.orphans.max(1) || count - j < b.widows.max(1))
}

// `r` with the rows of the `Text` block `k`.
function (own r: Rows) with_lines(s: Shaped, k: i32): Rows {
  let b = s.source.blocks[k];
  let c = s.column_of(b);
  let lines = s.texts[s.text_of[k]].lines([c.short, c.room]);
  let count = lines.len();
  if count == 0 {
    if s.marker_of[k] < 0 {
      return r;
    }
    let (up, down) = s.reach(b.style, b.leading);
    return r.with_row(k, -1, c.left, 0, up, down, units(b.above), start_of(b));
  }
  // `r` does not hold the lines while the loop adds to them, so that the
  // list grows in place.
  let all = r.all;
  r = Rows { ...r, all: [] };
  let free = r.free_below(s) + units(b.above).max(0);
  for j in 0..count {
    let l = lines[j];
    let (up, down) = s.height_of(b, l);
    up = up.max(s.reach_of_notes(k, l) - free);
    free = s.under(b.style, down);
    let flag = if j == 0 { start_of(b) } else if glued(b, j, count) { GLUED } else { 0 };
    r = r.with_row(k, j, c.start_of_line(j, l.width, units(b.indent)), l.width, up, down, if j == 0 { units(b.above) } else { 0 }, flag);
    all = all.append(l);
  }
  Rows { ...r, all: all }
}

// `r` with the row of the block `k`, which is a picture or a rule.
function (own r: Rows) with_box(s: Shaped, k: i32): Rows {
  let b = s.source.blocks[k];
  let c = s.column_of(b);
  if b.picture < 0 || b.picture >= s.widths.len() {
    return r.with_row(k, -1, c.left, c.room, 0, 0, units(b.above), start_of(b));
  }
  let width = s.widths[b.picture];
  r.with_row(k, -1, moved(c.left, c.room, width, c.side, false), width, s.heights[b.picture], 0, units(b.above), start_of(b))
}

// The rows of the document of `s`. `first[k]` is the place in `all` of
// the first line of the block `k`.
function rows_of(s: Shaped): Rows {
  let r = Rows { block: [], line: [], x: [], width: [], up: [], down: [], gap: [], flag: [], all: [], first: [] };
  for k in 0..s.source.blocks.len() {
    r = Rows { ...r, first: r.first.append(r.all.len()) };
    r = if s.text_of[k] >= 0 { r.with_lines(s, k) } else { r.with_box(s, k) };
  }
  r
}
```

## The pages

`Fill` is the state of the second step. `y` is the top of the next row on the page. `kept` tells that the page starts where the document asks for it, and thus that the space above its first row stays.

A chunk is a sequence of rows in which each row but the first is `GLUED`. A chunk goes on one page. The chunk that does not fit starts a page.

```fern
<<pub struct Pages>>=
// The rows of the pages of a document. The rows of the page `k` are the
// rows `starts[k]` to `starts[k + 1] - 1`. The other lists have one entry
// for each row. `lines` has the lines of each block, and `first[b]` is
// the place of the first line of the block `b`. `areas` has the place of
// each area of a fixed page, and `order` has its rows and its areas in the
// order of `painted`. For each other document, the two lists are empty.
pub struct Pages {
  starts: i32[],
  block: i32[],
  line: i32[],
  x: i32[],
  y: i32[],
  width: i32[],
  height: i32[],
  base: i32[],
  lines: typeset.Line[],
  first: i32[],
  areas: Box[],
  order: i32[],
}

// One row of a page: a line of text, a picture or a rule. The lengths
// are in units. `line` is the number of the line in its block, or -1.
pub struct Row { block: i32, line: i32, x: i32, y: i32, width: i32, height: i32, base: i32 }

// A place in a book: a block, and a byte of `Flow.text` in the block, or
// -1 for a block with no text.
@derive(cmp.Eq)
pub struct Place { block: i32, at: i32 }
```

```fern
<<fill>>=
struct Fill { starts: i32[], y: i32[], count: i32, top: i64, kept: bool }

// Has the page that is in work no row?
function (f: Fill) empty(): bool {
  f.starts[f.starts.len() - 1] == f.count
}

// `f` with a new page.
function (own f: Fill) turned(kept: bool): Fill {
  Fill { ...f, starts: f.starts.append(f.count), top: 0, kept: kept }
}

// `f` at the start of a page for a row that starts with `flag`. `left`
// tells that the page 0 is a left page.
function (own f: Fill) started(flag: i32, left: bool): Fill {
  if flag < PAGE {
    return f;
  }
  if !f.empty() {
    f = f.turned(true);
  }
  f = Fill { ...f, kept: true };
  let odd = (f.starts.len() - 1) % 2 == 1;
  let is_left = odd != left;
  if flag == LEFT && !is_left || flag == RIGHT && is_left {
    f = f.turned(true);
  }
  f
}

// `f` with the row `k` of `r` after a space of `gap`.
function (own f: Fill) put(r: Rows, k: i32, gap: i32): Fill {
  let y = (f.top + gap as i64).max(0);
  Fill { ...f, y: f.y.append(limited(y)), count: f.count + 1, top: y + r.up[k] as i64 + r.down[k] as i64 }
}

// The end of the chunk that starts at the row `from` of `r`.
function chunk_end(r: Rows, from: i32): i32 {
  let to = from + 1;
  while to < r.flag.len() && r.flag[to] == GLUED {
    to += 1;
  }
  to
}

// The top of the row after the rows `from` to `to - 1` of `r`, when the
// first of them goes below `top` after a space of `gap`.
function end_of(r: Rows, from: i32, to: i32, top: i64, gap: i32): i64 {
  let y = top;
  for k in from..to {
    let above = if k == from { gap } else { r.gap[k] };
    y = (y + above as i64).max(0) + r.up[k] as i64 + r.down[k] as i64;
  }
  y
}

// The space above the first row of a page, for rows that are `need`
// high and start with the space `gap`. A page of the height `height`
// that starts where the document asks for it keeps the space, but not
// more than its free space.
function (f: Fill) lead(gap: i32, need: i64, height: i32): i32 {
  if !f.kept {
    return 0;
  }
  limited((gap as i64).min((height as i64 - need).max(0)))
}

// `f` with the rows `from` to `to - 1` of `r`, each on the page where it
// fits.
function (own f: Fill) put_each(r: Rows, from: i32, to: i32, height: i32): Fill {
  for k in from..to {
    if !f.empty() && end_of(r, k, k + 1, f.top, r.gap[k]) > height as i64 {
      f = f.turned(false);
    }
    let gap = if f.empty() { f.lead(r.gap[k], end_of(r, k, k + 1, 0, 0), height) } else { r.gap[k] };
    f = f.put(r, k, gap);
  }
  f
}

// `f` with the chunk of the rows `from` to `to - 1` of `r`.
function (own f: Fill) put_chunk(r: Rows, from: i32, to: i32, height: i32): Fill {
  if !f.empty() && end_of(r, from, to, f.top, r.gap[from]) > height as i64 {
    f = f.turned(false);
  }
  if !f.empty() {
    for k in from..to {
      f = f.put(r, k, r.gap[k]);
    }
    return f;
  }
  let need = end_of(r, from, to, 0, 0);
  if need > height as i64 {
    return f.put_each(r, from, to, height);
  }
  let gap = f.lead(r.gap[from], need, height);
  f = f.put(r, from, gap);
  for k in from + 1..to {
    f = f.put(r, k, r.gap[k]);
  }
  f
}

// The pages of the document of `s`.
pub function (s: Shaped) pages(): Pages {
  let r = rows_of(s);
  if s.source.areas.len() > 0 {
    return s.sheet(r);
  }
  let f = Fill { starts: [0], y: [], count: 0, top: 0, kept: true };
  let from = 0;
  while from < r.block.len() {
    let to = chunk_end(r, from);
    f = f.started(r.flag[from], s.first_left);
    f = f.put_chunk(r, from, to, s.height);
    from = to;
  }
  let height = r.heights();
  Pages { starts: f.starts.append(f.count), block: r.block, line: r.line, x: r.x, y: f.y, width: r.width, height: height, base: r.up, lines: r.all, first: r.first, areas: [], order: [] }
}
```

## A fixed page

The rows of a fixed page go in the areas of the flow, and all of them are on one page. The work has three steps.

`fall` goes through the blocks in the order of the document, and it gives each row its distance from the top of its area. An area that is `InFlow` moves the content after it down by its height. At the end of an area, its height is known.

`tops` then gives each area its place on the page. An area comes after its parent and after its holder in the list. Thus one pass from the first area to the last is sufficient, also for an area with a distance from the bottom of its holder.

An area with no width is as wide as its widest line. `slack` is the space that no line of the area uses. A line in the middle moves to the left by one half of it, and a line at the right edge by all of it. An area that ends at the right edge then moves to the right by all of it.

```fern
<<a fixed page>>=
// The heights of the rows of `r`.
function (r: Rows) heights(): i32[] {
  let out: i32[] = [];
  for k in 0..r.block.len() {
    out = out.append(limited(r.up[k] as i64 + r.down[k] as i64));
  }
  out
}

// The areas in work. `y` is the distance of each row from the top of its
// area, and `row_area` is its area. The other lists have one entry for
// each area: `at` is the distance from the top of the parent, `next` is
// the end of the content, `height` is that of the area, and `slack` is the
// space that no row uses, or -1 for an area with no row. `items` has the
// rows of each area that has a place in the layers, and -1 - k for the
// background of the area `k`, in the order of the document. `layered` has
// the area of `items` for each area.
struct Fallen {
  y: i64[],
  row_area: i32[],
  at: i64[],
  next: i64[],
  height: i64[],
  slack: i32[],
  items: i32[][],
  layered: i32[],
}

function is_flowing(a: flow.Area): bool {
  match a.anchor {
    flow.InFlow => true,
    _ => false,
  }
}

// `f` at the start of the area `k`.
function (own f: Fallen) entered(areas: flow.Area[], k: i32): Fallen {
  let a = areas[k];
  let up = if a.parent < 0 { 0 } else { f.next[a.parent] };
  let none: i32[] = [];
  let layer = if a.raised || a.parent < 0 { k } else { f.layered[a.parent] };
  let items = f.items.append(none);
  Fallen {
    ...f,
    at: f.at.append(up + units(a.at) as i64),
    next: f.next.append(0),
    height: f.height.append(0),
    slack: f.slack.append(-1),
    items: items.with(layer, items[layer].append(-1 - k)),
    layered: f.layered.append(layer),
  }
}

// `height` units before the scale of the area `a`.
function unscaled(a: flow.Area, height: i64): i64 {
  if a.grow == 1.0 { height } else { units(height as f64 / 64.0 / a.grow) as i64 }
}

// `f` at the end of the area `k`.
function (own f: Fallen) left(areas: flow.Area[], k: i32): Fallen {
  let a = areas[k];
  let content = f.next[k] + units(a.below) as i64;
  let height = if a.height < 0.0 || a.share != 0.0 { content.max(0) } else { units(a.height * a.grow) as i64 };
  let done = Fallen { ...f, height: f.height.with(k, height) };
  if a.parent < 0 || !is_flowing(a) {
    return done;
  }
  Fallen { ...done, next: done.next.with(a.parent, done.at[k] + unscaled(a, height)) }
}

// `f` with the row `k` of `r`, which is in the area `a` and has `free`
// units that it does not use.
function (own f: Fallen) row(r: Rows, k: i32, a: i32, free: i32): Fallen {
  let y = f.next[a] + r.gap[k] as i64;
  let layer = f.layered[a];
  Fallen {
    ...f,
    y: f.y.append(y),
    row_area: f.row_area.append(a),
    next: f.next.with(a, y + r.up[k] as i64 + r.down[k] as i64),
    slack: f.slack.with(a, if f.slack[a] < 0 { free.max(0) } else { f.slack[a].min(free.max(0)) }),
    items: f.items.with(layer, f.items[layer].append(k)),
  }
}

// `f` in which the area `to` is the open one. `from` is the open area, and
// `to` is an area that has it.
function (own f: Fallen) back(areas: flow.Area[], from: i32, to: i32): Fallen {
  let k = from;
  while k != to && k >= 0 {
    f = f.left(areas, k);
    k = areas[k].parent;
  }
  f
}

// The rows `r` of `s` in their areas.
function (s: Shaped) fallen(r: Rows): Fallen {
  let areas = s.source.areas;
  let f = Fallen { y: [], row_area: [], at: [], next: [], height: [], slack: [], items: [], layered: [] };
  let open = -1;
  let next = 0;
  let row = 0;
  for k in 0..s.source.blocks.len() + 1 {
    while next < areas.len() && areas[next].first <= k {
      f = f.back(areas, open, areas[next].parent).entered(areas, next);
      open = next;
      next += 1;
    }
    if k == s.source.blocks.len() {
      break;
    }
    let b = s.source.blocks[k];
    f = f.back(areas, open, b.area);
    open = b.area;
    let c = s.column_of(b);
    while row < r.block.len() && r.block[row] == k {
      f = f.row(r, row, open, (if r.line[row] == 0 { c.short } else { c.room }) - r.width[row]);
      row += 1;
    }
  }
  f.back(areas, open, -1)
}

// The part `part` of `whole` units.
function part_of(part: f64, whole: i64): i64 {
  limited((part * (whole as f64)).round() as i64) as i64
}

// The top of each area of `f` on the page. A height that is a part of the
// height of a holder goes into `f`.
function (own f: Fallen) tops(areas: flow.Area[]): (Fallen, i64[]) {
  let out: i64[] = [];
  for k in 0..areas.len() {
    let a = areas[k];
    let h = a.holder;
    let above = if k == 0 { 0 } else { units(areas[h].borders[0]) as i64 };
    let under = units(areas[h].borders[2]) as i64;
    let whole = (f.height[h] - above - under).max(0);
    if a.share != 0.0 {
      let height = limited(((a.height + a.share * (whole as f64 / 64.0)) * 64.0 * a.grow) as i64).max(0);
      f = Fallen { ...f, height: f.height.with(k, height as i64) };
    }
    let at = units(a.at) as i64 + part_of(a.rise, whole);
    let base = match a.anchor {
      flow.FromTop => (if k == 0 { 0 } else { out[h] + above }) + at,
      flow.FromBottom => out[h] + f.height[h] - under - at - unscaled(a, f.height[k]),
      _ => (if a.parent < 0 { 0 } else { out[a.parent] }) + f.at[k],
    };
    out = out.append(limited(base + units(a.shift) as i64 + part_of(a.lift, f.height[k])) as i64);
  }
  (f, out)
}

// How far the area `a` moves to the right, when no row uses `slack` units
// of its width.
function swayed(a: flow.Area, slack: i32): i32 {
  match a.extent {
    flow.Given => 0,
    flow.FromLeft => part_of(a.sway, slack as i64) as i32,
    flow.FromRight => limited(slack as i64 + part_of(a.sway, slack as i64)),
  }
}

// How far the area `a` moves its rows of the side `side`, when no row uses
// `slack` units of its width.
function pulled(a: flow.Area, side: i32, slack: i32): i32 {
  match a.extent {
    flow.Given => 0,
    _ => limited(swayed(a, slack) as i64 - slack as i64 * (side as i64) / 2),
  }
}

// The place of the area `k` of `s` with its top at `top`.
function (s: Shaped) box_of(f: Fallen, k: i32, top: i64): Box {
  let a = s.source.areas[k];
  let left = units(a.left);
  let slack = f.slack[k].max(0);
  let less = match a.extent {
    flow.Given => 0,
    _ => slack,
  };
  let from = limited(left as i64 + swayed(a, slack) as i64);
  Box { x: from, y: limited(top), width: limited((s.width as i64 - left as i64 - units(a.right) as i64 - less as i64).max(0)), height: limited(f.height[k]) }
}

// The areas and the rows of `f` in the order of their layers: an area with
// a layer less than 0 goes below the content of the area that has it, and
// each other area goes above that content.
function (f: Fallen) order(areas: flow.Area[]): i32[] {
  let kids: i32[][] = areas.map((a: flow.Area): i32[] => []);
  for k in 1..areas.len() {
    if areas[k].raised {
      let up = f.layered[areas[k].parent];
      kids = kids.with(up, kids[up].append(k));
    }
  }
  let out: i32[] = [];
  // An entry `k` is an area to open, and -1 - k is the content of `k`.
  let waiting: i32[] = [0];
  while waiting.len() > 0 {
    let k = waiting[waiting.len() - 1];
    waiting = waiting.truncate(waiting.len() - 1);
    if k < 0 {
      for item in f.items[-1 - k] {
        out = if item != k { out.append(item) } else { out };
      }
      continue;
    }
    out = out.append(-1 - k);
    let sorted = cmp.sort_by(kids[k], (a: i32, b: i32): i32 => if areas[a].layer != areas[b].layer { areas[b].layer.cmp(areas[a].layer) } else { b - a });
    let above = sorted.filter((j: i32): bool => areas[j].layer >= 0);
    let below = sorted.filter((j: i32): bool => areas[j].layer < 0);
    waiting = waiting.concat(above).append(-1 - k).concat(below);
  }
  out
}

// The fixed page with the rows `r`.
function (s: Shaped) sheet(own r: Rows): Pages {
  let areas = s.source.areas;
  let (f, tops) = s.fallen(r).tops(areas);
  let x: i32[] = [];
  let y: i32[] = [];
  for k in 0..r.block.len() {
    let a = f.row_area[k];
    x = x.append(limited(r.x[k] as i64 + pulled(areas[a], side_of(s.source.blocks[r.block[k]]), f.slack[a].max(0)) as i64));
    y = y.append(limited(tops[a] + f.y[k]));
  }
  let boxes: Box[] = [];
  for k in 0..areas.len() {
    boxes = boxes.append(s.box_of(f, k, tops[k]));
  }
  let height = r.heights();
  Pages { starts: [0, r.block.len()], block: r.block, line: r.line, x: x, y: y, width: r.width, height: height, base: r.up, lines: r.all, first: r.first, areas: boxes, order: f.order(areas) }
}
```

## What a program reads

```fern
<<readers>>=
// The count of the pages.
pub function (p: Pages) count(): i32 {
  p.starts.len() - 1
}

// The row `k` of all the rows.
pub function (p: Pages) row(k: i32): Row {
  Row { block: p.block[k], line: p.line[k], x: p.x[k], y: p.y[k], width: p.width[k], height: p.height[k], base: p.base[k] }
}

// The rows of the page `k`, or no row for a page that is not there.
pub function (p: Pages) rows(k: i32): Row[] {
  let out: Row[] = [];
  if k < 0 || k >= p.count() {
    return out;
  }
  for j in p.starts[k]..p.starts[k + 1] {
    out = out.append(p.row(j));
  }
  out
}

// What a program draws for the page `k`, from the first thing to the last
// one. A number that is 0 or more is a row. The number -1 - a is the
// background of the area `a` of a fixed page: the colour `Area.color` in
// the rectangle `Pages.areas[a]`, and its borders at the edges of it.
pub function (p: Pages) painted(k: i32): i32[] {
  if p.areas.len() > 0 {
    return if k == 0 { p.order } else { [] };
  }
  let out: i32[] = [];
  if k >= 0 && k < p.count() {
    for row in p.starts[k]..p.starts[k + 1] {
      out = out.append(row);
    }
  }
  out
}

// Is the distance `across` between the top and the bottom of the row `row`?
function (p: Pages) is_across(row: i32, across: i32): bool {
  across >= p.y[row] && across < p.y[row] + p.height[row]
}

// The row of the page `k` at the point (along, across) of the lines, or
// -1. On a page that is not fixed, `along` can be at a side of the row.
// On a fixed page, a row of text comes before a picture, and the row that
// a program draws last comes first.
pub function (p: Pages) row_at(k: i32, along: i32, across: i32): i32 {
  let at = p.painted(k).filter((row: i32): bool => row >= 0 && p.is_across(row, across));
  if p.areas.len() == 0 {
    return if at.len() > 0 { at[0] } else { -1 };
  }
  let inside = at.filter((row: i32): bool => along >= p.x[row] && along < p.x[row] + p.width[row]);
  let texts = inside.filter((row: i32): bool => p.line[row] >= 0);
  let best = if texts.len() > 0 { texts } else { inside };
  if best.len() > 0 { best[best.len() - 1] } else { -1 }
}

// The page of the row `row`.
function (p: Pages) page_of_row(row: i32): i32 {
  let lo = 0;
  let hi = p.count() - 1;
  while lo < hi {
    let mid = lo + (hi - lo + 1) / 2;
    if p.starts[mid] <= row {
      lo = mid;
    } else {
      hi = mid - 1;
    }
  }
  lo
}

// The first row of the block `block` or of a block after it, or the
// count of the rows.
function (p: Pages) row_of(block: i32): i32 {
  let lo = 0;
  let hi = p.block.len();
  while lo < hi {
    let mid = lo + (hi - lo) / 2;
    if p.block[mid] >= block {
      hi = mid;
    } else {
      lo = mid + 1;
    }
  }
  lo
}

// The page of the first row of the block `block`. A block with no row
// gives the page of the next row, and a block after the last row gives
// the last page.
pub function (p: Pages) page_of(block: i32): i32 {
  p.page_of_row(p.row_of(block).min(p.block.len() - 1).max(0))
}

// The byte of `Flow.text` for the byte `at` of the text of the block
// `block`.
function (s: Shaped) byte_of(block: i32, at: i32): i32 {
  let b = s.source.blocks[block];
  let from = b.from.max(0);
  let to = b.to.min(s.source.runs.len());
  if to <= from {
    return -1;
  }
  let k = s.run_at(from, to, at);
  let start = if k > from { s.ends[k - 1] } else { 0 };
  let r = s.source.runs[k];
  (r.from + (at - start).max(0)).min(r.to)
}

// The place of the first row of the page `k`, or of the first row after
// it. A page after the last row gives the place after the last block.
pub function (s: Shaped) place(p: Pages, k: i32): Place {
  let row = if k < 0 { 0 } else if k >= p.count() { p.block.len() } else { p.starts[k] };
  if row >= p.block.len() {
    return Place { block: s.source.blocks.len(), at: -1 };
  }
  let block = p.block[row];
  if p.line[row] < 0 || s.text_of[block] < 0 {
    return Place { block: block, at: -1 };
  }
  Place { block: block, at: s.byte_of(block, p.lines[p.first[block] + p.line[row]].from) }
}

// The part of the run `k` in the bytes `from` to `to` of `text`, which is
// the text of its block. The run starts at `start`. A picture gives its
// `alt` text.
function (s: Shaped) run_words(k: i32, text: string, start: i32, from: i32, to: i32): string {
  let lo = start.max(from);
  let hi = s.ends[k].min(to);
  if lo >= hi {
    return "";
  }
  let picture = s.source.runs[k].picture;
  if picture < 0 || picture >= s.source.pictures.len() {
    return text[lo:hi].unwrap_or("").to_owned();
  }
  s.source.pictures[picture].alt
}

// The text of the line of the row `row`, or "" for a row with no text.
// A picture in the line gives its `alt` text. A space at the end of the
// line is not in the text, and a soft hyphen is not. The text does not
// have the hyphen that a break in a word adds. `hyphen` of the line of
// the row tells that the word goes on in the next row.
pub function (s: Shaped) words(p: Pages, row: i32): string {
  if row < 0 || row >= p.block.len() || p.line[row] < 0 || s.text_of[p.block[row]] < 0 {
    return "";
  }
  let block = p.block[row];
  let line = p.lines[p.first[block] + p.line[row]];
  let text = s.texts[s.text_of[block]].text.text;
  let b = s.source.blocks[block];
  let out = "";
  let start = 0;
  for k in b.from.max(0)..b.to.min(s.ends.len()) {
    out += s.run_words(k, text, start, line.from.max(0), line.to.min(text.len()));
    start = s.ends[k];
  }
  out.trim_end().replace("\u{00AD}", "")
}

// The byte of the text of the block `block` for the byte `at` of
// `Flow.text`.
function (s: Shaped) byte_in(block: i32, at: i32): i32 {
  let b = s.source.blocks[block];
  let from = b.from.max(0);
  let to = b.to.min(s.source.runs.len());
  if to <= from {
    return 0;
  }
  let k = from;
  let hi = to - 1;
  while k < hi {
    let mid = k + (hi - k) / 2;
    if s.source.runs[mid].to <= at {
      k = mid + 1;
    } else {
      hi = mid;
    }
  }
  let start = if k > from { s.ends[k - 1] } else { 0 };
  (start + (at - s.source.runs[k].from).max(0)).min(s.ends[k])
}

// The page of the place `at`.
pub function (s: Shaped) page_at(p: Pages, at: Place): i32 {
  let row = p.row_of(at.block);
  if row >= p.block.len() || p.block[row] != at.block || at.at < 0 || p.line[row] < 0 {
    return p.page_of(at.block);
  }
  let byte = s.byte_in(at.block, at.at);
  let first = p.first[at.block];
  let hi = p.row_of(at.block + 1) - 1;
  while row < hi {
    let mid = row + (hi - row + 1) / 2;
    if p.lines[first + p.line[mid]].from <= byte {
      row = mid;
    } else {
      hi = mid - 1;
    }
  }
  p.page_of_row(row)
}
```

The rows of a block are in the order of its lines, and the runs of a block are in the order of the text. Thus `page_at` finds the run and the row with two searches that divide their range in half at each step.

## The ink

```fern
<<ink>>=
// The glyphs of a row. `faces[k]` is a place in `Shaped.faces`, or -1.
// `glyphs[k]` is a glyph of the font of the face, or a negative number
// for a picture: -1 is the picture 0 of `Flow.pictures`. `xs[k]` and
// `ys[k]` are the place of the origin of the glyph on the page, and the
// origin of a picture is its lower left corner. `runs[k]` is a place in
// `Flow.runs`, or -1 for a glyph of the marker of a list item. It is -2
// for a glyph of the ruby 0 of `Flow.rubies`, and -3 for the ruby 1. `sides[k]`
// is `true` for a glyph of a vertical line that turns by 90 degrees
// clockwise.
pub struct Ink { faces: i32[], glyphs: i32[], xs: i32[], ys: i32[], runs: i32[], sides: bool[] }

// A part of a row with one run. `from` and `to` are its left end and its
// right end on the page.
pub struct Span { run: i32, from: i32, to: i32 }

function (own i: Ink) with_glyph(face: i32, glyph: i32, x: i32, y: i32, run: i32, side: bool): Ink {
  Ink { faces: i.faces.append(face), glyphs: i.glyphs.append(glyph), xs: i.xs.append(x), ys: i.ys.append(y), runs: i.runs.append(run), sides: i.sides.append(side) }
}

// Does the glyph `k` of a line turn?
function on_side(g: typeset.Glyphs, k: i32): bool {
  k < g.sides.len() && g.sides[k]
}

function picture_height(s: Shaped, k: i32): i32 {
  if k >= 0 && k < s.heights.len() { s.heights[k] } else { 0 }
}

// The face of `s.faces` for the face `face` of the text `t`.
function (s: Shaped) face_of(t: i32, face: i32): i32 {
  let k = s.used_from[t] + face;
  if face >= 0 && k < s.used_from[t + 1] { s.used[k] } else { -1 }
}

// How far text of the style `k` goes up from the baseline.
function (s: Shaped) rise(k: i32): i32 {
  if k < 0 || k >= s.source.styles.len() {
    return 0;
  }
  let shift = s.source.styles[k].shift as i64;
  let by = if shift > 0 { shift * 2 * (s.sizes[k] as i64) / 5 } else { shift * (s.sizes[k] as i64) / 5 };
  limited(by)
}

// `i` with the marker of the block `block`, which ends a quarter of its
// font size before the edge of the text of the block. `base` is the
// baseline of the row.
function (s: Shaped) with_marker(own i: Ink, block: i32, base: i32): Ink {
  let t = s.marker_of[block];
  if t < 0 {
    return i;
  }
  let lines = s.texts[t].lines([LIMIT]);
  if lines.len() == 0 {
    return i;
  }
  let b = s.source.blocks[block];
  let g = s.texts[t].glyphs(lines[0]);
  let space = if b.style >= 0 && b.style < s.sizes.len() { s.sizes[b.style] as i64 / 4 } else { 0 };
  let from = if b.rtl { s.width as i64 - units(b.right) as i64 + space } else { units(b.left) as i64 - space - lines[0].width as i64 };
  for k in 0..g.glyphs.len() {
    i = i.with_glyph(s.face_of(t, g.faces[k]), g.glyphs[k], limited(from + g.xs[k] as i64), limited(base as i64 - g.ys[k] as i64), -1, on_side(g, k));
  }
  i
}

// The glyphs of the row `row` of all the rows of `p`.
pub function (s: Shaped) ink(p: Pages, row: i32): Ink {
  if row < 0 || row >= p.block.len() || s.text_of[p.block[row]] < 0 {
    return no_ink();
  }
  let block = p.block[row];
  let i = no_ink();
  if p.line[row] <= 0 {
    i = s.with_marker(i, block, p.base_of(row));
  }
  if p.line[row] < 0 {
    return i;
  }
  let skip = i.glyphs.len();
  let l = p.lines[p.first[block] + p.line[row]];
  let g = s.texts[s.text_of[block]].glyphs(l);
  i = s.with_line(i, p, row, g);
  let (first, last) = s.notes_in(block, l);
  let bases = s.bases_of(i, block, first, last, g, skip);
  for j in first..last {
    i = s.with_note(i, block, j, p.base_of(row), bases[j - first].0, bases[j - first].1);
  }
  i
}

function no_ink(): Ink {
  Ink { faces: [], glyphs: [], xs: [], ys: [], runs: [], sides: [] }
}

// The baseline of the row `row`.
function (p: Pages) base_of(row: i32): i32 {
  limited(p.y[row] as i64 + p.base[row] as i64)
}

// `i` with the glyphs `g` of the line of the row `row`.
function (s: Shaped) with_line(own i: Ink, p: Pages, row: i32, g: typeset.Glyphs): Ink {
  let base = p.base_of(row);
  let t = s.text_of[p.block[row]];
  let b = s.source.blocks[p.block[row]];
  for k in 0..g.glyphs.len() {
    let run = s.run_at(b.from.max(0), b.to.min(s.source.runs.len()), g.offsets[k]);
    let r = s.source.runs[run];
    let x = limited(p.x[row] as i64 + g.xs[k] as i64);
    if g.glyphs[k] < 0 {
      i = i.with_glyph(-1, -1 - r.picture, x, base + half_below(s.source, picture_height(s, r.picture)), run, false);
    } else {
      i = i.with_glyph(s.face_of(t, g.faces[k]), g.glyphs[k], x, limited(base as i64 - g.ys[k] as i64 - s.rise(r.style) as i64), run, on_side(g, k));
    }
  }
  i
}

// The left end and the right end of the base of each ruby from `first` to
// `last - 1`. The glyphs `g` of a line of the block `block` are in `i`
// from the place `skip`.
function (s: Shaped) bases_of(i: Ink, block: i32, first: i32, last: i32, g: typeset.Glyphs, skip: i32): (i32, i32)[] {
  let out: (i32, i32)[] = [];
  for _ in first..last {
    out = out.append((LIMIT, -LIMIT));
  }
  if first == last {
    return out;
  }
  for k in 0..g.glyphs.len() {
    let at = s.byte_of(block, g.offsets[k]);
    let j = ruby_from(s.source, at + 1) - 1;
    if j >= first && j < last && at < s.source.rubies[j].to {
      let (left, right) = out[j - first];
      out = out.with(j - first, (left.min(s.left_of(i, skip + k)), right.max(s.right_of(i, skip + k))));
    }
  }
  out
}

// `i` with the text of the ruby `j` in the middle of its base, which goes
// from `left` to `right`. `base` is the baseline of the line.
function (s: Shaped) with_note(own i: Ink, block: i32, j: i32, base: i32, left: i32, right: i32): Ink {
  let t = s.note_of[j];
  let r = s.source.rubies[j];
  if t < 0 || left > right {
    return i;
  }
  let lines = s.texts[t].lines([LIMIT]);
  if lines.len() == 0 {
    return i;
  }
  let x = (left as i64 + right as i64 - lines[0].width as i64) / 2;
  let below = s.size_of_note(j) - s.box_top(t, 0);
  let y = base as i64 - s.top_at(block, s.byte_in(block, r.from)) as i64 - below as i64;
  let note = s.texts[t].glyphs(lines[0]);
  for k in 0..note.glyphs.len() {
    i = i.with_glyph(s.face_of(t, note.faces[k]), note.glyphs[k], limited(x + note.xs[k] as i64), limited(y - note.ys[k] as i64), -2 - j, on_side(note, k));
  }
  i
}

// Is the glyph `k` of `i` upright on a vertical line?
function (s: Shaped) is_upright(i: Ink, k: i32): bool {
  s.source.vertical && !i.sides[k] && i.glyphs[k] >= 0 && i.faces[k] >= 0
}

// The left end of the glyph `k` of `i`.
function (s: Shaped) left_of(i: Ink, k: i32): i32 {
  if !s.is_upright(i, k) {
    return i.xs[k];
  }
  let face = s.faces[i.faces[k]];
  limited(i.xs[k] as i64 - in_units(face, face.shaper.font.vertical_origin(i.glyphs[k])))
}

// `v` units of the font of `face` in the units of the page.
function in_units(face: typeset.Face, v: i32): i64 {
  v as i64 * (face.size as i64) / (face.shaper.font.units_per_em as i64).max(1)
}

// The right end of the glyph `k` of `i`.
function (s: Shaped) right_of(i: Ink, k: i32): i32 {
  let g = i.glyphs[k];
  if g < 0 {
    return limited(i.xs[k] as i64 + (if -1 - g < s.widths.len() { s.widths[-1 - g] } else { 0 }) as i64);
  }
  if i.faces[k] < 0 {
    return i.xs[k];
  }
  let face = s.faces[i.faces[k]];
  if s.is_upright(i, k) {
    return limited(s.left_of(i, k) as i64 + in_units(face, face.shaper.font.vertical_advance(g)));
  }
  limited(i.xs[k] as i64 + in_units(face, face.shaper.font.advance(g)))
}

// The parts of the row `row` of all the rows of `p` that have one run
// each, from left to right. A part starts at its first glyph and ends
// at the end of its last glyph. The marker of a list item is in no part.
pub function (s: Shaped) spans(p: Pages, row: i32): Span[] {
  let i = s.ink(p, row);
  let out: Span[] = [];
  let start = -1;
  let last = -1;
  for k in 0..i.runs.len() {
    if i.runs[k] < 0 {
      continue;
    }
    if start >= 0 && i.runs[k] != i.runs[start] {
      out = out.append(Span { run: i.runs[start], from: s.left_of(i, start), to: s.right_of(i, last).max(s.left_of(i, start)) });
      start = -1;
    }
    if start < 0 {
      start = k;
    }
    last = k;
  }
  if start >= 0 {
    out = out.append(Span { run: i.runs[start], from: s.left_of(i, start), to: s.right_of(i, last).max(s.left_of(i, start)) });
  }
  out
}
```

## The places of a range of text

A reader marks the text that a person looks for. `boxes` gives the rectangles of a range of the bytes of a block on one page. Each glyph of a row has the byte of the text that it is from. A rectangle has the glyphs of the range that follow one another in the row.

```fern
<<marks>>=
// A rectangle of a page. The lengths are in units.
pub struct Box { x: i32, y: i32, width: i32, height: i32 }

// The place on the page of the rectangle `b`, whose place is that of a
// `Row` or of an `Ink`. On a page with vertical lines, `x` goes down from
// the top of the page and `y` goes to the left from its right edge.
pub function (s: Shaped) on_page(b: Box): Box {
  if !s.source.vertical {
    return b;
  }
  Box { x: limited(s.height as i64 - b.y as i64 - b.height as i64), y: b.x, width: b.height, height: b.width }
}

// The point (x, y) of the page as a point of a `Row`: how far it is along
// the lines, and how far it is across them from the first line.
pub function (s: Shaped) in_lines(x: i32, y: i32): (i32, i32) {
  if s.source.vertical { (y, limited(s.height as i64 - 1 - x as i64)) } else { (x, y) }
}

// The parts of the row `row` whose glyphs are from the bytes `from` to
// `to` of the text of the block of the row. A part is its left end and
// its right end. Glyphs that follow one another are one part.
function (s: Shaped) reaches(p: Pages, row: i32, from: i32, to: i32): (i32, i32)[] {
  let block = p.block[row];
  let out: (i32, i32)[] = [];
  if p.line[row] < 0 || s.text_of[block] < 0 {
    return out;
  }
  let line = p.lines[p.first[block] + p.line[row]];
  if line.to <= from || line.from >= to {
    return out;
  }
  let g = s.texts[s.text_of[block]].glyphs(line);
  let i = s.with_line(no_ink(), p, row, g);
  let open = false;
  for k in 0..g.glyphs.len() {
    let inside = g.offsets[k] >= from && g.offsets[k] < to;
    let (left, right) = (s.left_of(i, k), s.right_of(i, k));
    if inside && open {
      let last = out[out.len() - 1];
      out = out.with(out.len() - 1, (last.0.min(left), last.1.max(right)));
    } else if inside {
      out = out.append((left, right.max(left)));
    }
    open = inside;
  }
  out
}

// The rectangles of the page `k` of `p` that have the bytes `from` to
// `to` of `Flow.text`. The bytes are in the block `block`. A page that
// is not there has no rectangle, and a block with no text has none.
pub function (s: Shaped) boxes(p: Pages, k: i32, block: i32, from: i32, to: i32): Box[] {
  let out: Box[] = [];
  if k < 0 || k >= p.count() || block < 0 || block >= s.text_of.len() || s.text_of[block] < 0 {
    return out;
  }
  let (lo, hi) = (s.byte_in(block, from), s.byte_in(block, to));
  for row in p.starts[k]..p.starts[k + 1] {
    if p.block[row] == block {
      for part in s.reaches(p, row, lo, hi) {
        out = out.append(s.on_page(Box { x: part.0, y: p.y[row], width: part.1 - part.0, height: p.height[row] }));
      }
    }
  }
  out
}
```

`place_at` goes the other way. It finds the row that has the point, and then the glyph of the row that is nearest to the point.

```fern
<<marks>>=
// The bytes of `Flow.text` that the line of the row `row` has: the first
// byte, and the byte after the last byte. A space at the end of the
// line is not in them. A row with no text gives (-1, -1).
pub function (s: Shaped) span(p: Pages, row: i32): (i32, i32) {
  if row < 0 || row >= p.block.len() || p.line[row] < 0 || s.text_of[p.block[row]] < 0 {
    return (-1, -1);
  }
  let block = p.block[row];
  let line = p.lines[p.first[block] + p.line[row]];
  (s.byte_of(block, line.from), s.byte_of(block, line.to))
}

// The place of the glyph of the row `row` that is nearest to `x`, or
// `None` for a row with no text.
function (s: Shaped) place_in(p: Pages, row: i32, x: i32): Option[Place] {
  let block = p.block[row];
  if p.line[row] < 0 || s.text_of[block] < 0 {
    return None;
  }
  let g = s.texts[s.text_of[block]].glyphs(p.lines[p.first[block] + p.line[row]]);
  let i = s.with_line(no_ink(), p, row, g);
  let best = -1;
  let least = 0;
  for k in 0..g.glyphs.len() {
    let (left, right) = (s.left_of(i, k), s.right_of(i, k));
    let far = if x < left { left - x } else { (x - right + 1).max(0) };
    if best < 0 || far < least {
      best = k;
      least = far;
    }
  }
  if best < 0 { None } else { Some(Place { block: block, at: s.byte_of(block, g.offsets[best]) }) }
}

// The place of the character of the page `k` of `p` at the point (x, y).
// The point is in units from the top left corner of the column. A point
// in a row of text gives the character of the row that is nearest to it.
// A point in no row of text gives `None`.
pub function (s: Shaped) place_at(p: Pages, k: i32, x: i32, y: i32): Option[Place] {
  if k < 0 || k >= p.count() {
    return None;
  }
  let (along, across) = s.in_lines(x, y);
  let row = p.row_at(k, along, across);
  if row < 0 { None } else { s.place_in(p, row, along) }
}
```

## The module

```fern
<<*>>=
// This module puts the blocks of a content document of a book on pages.
import "core/cmp";
import "std/bidi";
import "std/builder";
import "std/css";
import "std/epub/flow";
import "std/f64";
import "std/hyphen";
import "std/i32";
import "std/i64";
import "std/option";
import "std/shape";
import "std/string";
import "std/truetype";
import "std/typeset";
import "std/unicode";
import "std/utf8";
import "std/vector";

<<units>>
<<fonts>>
<<families>>
<<tables>>
<<the build>>
<<the text of a block>>
<<the outline of a text>>
<<pictures>>
<<pub struct Shaped>>
<<shape>>
<<rows>>
<<pub struct Pages>>
<<fill>>
<<a fixed page>>
<<readers>>
<<ink>>
<<marks>>
```
