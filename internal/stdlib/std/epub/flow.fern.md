# The flow of a content document

This module reads a content document of a book with its styles. It gives the blocks of the document in their order: the paragraphs, the pictures and the rules. Each block has the text of its lines and the space around it.

## Model

A content document of an EPUB book is an XHTML document. `std/xml` reads it, and `std/css` gives each element its style. A program that shows the document then needs boxes: which text is one paragraph, how much space a paragraph has above it, and where its left edge is. CSS calls this step box generation.

`sheet()` gives the style sheet of the defaults of XHTML: a `p` element is a block, an `h1` element has a large bold font, and a `script` element shows nothing. Add it to the styler with the origin `css.Agent`, before the style sheets of the book. The sheet gives the `body` element no margin, because the margins of a page are the business of the program.

The padding of a list is on the side where its lines start: the sheet gives it with `-webkit-padding-start`. That property gives a side only when the element has no `padding-left` or `padding-right` for that side. The margins of the sheet are of the same type, such as `-webkit-margin-before`.

`flow(d, styles, o)` gives a `Flow`. `o.width` is the width of the column of the page in CSS pixels. `options(width).in_language(tag)` gives the language of the text that no `lang` attribute applies to, such as the language of the package of a book.

A Japanese or a Chinese book can ask for vertical lines with the property `writing-mode`. `options(width).with_height(height)` permits them, and `Flow.vertical` then tells that the lines of the document are vertical. Such a flow has its lengths as the lines see them. The left of a block is where its lines start, which is the top of the page. The space above a block is at its right on the page. The width of the column is then `height`.

A `Block` is one box that goes below the box before it:

- A `Text` block has lines of text. It is a paragraph, a heading, a list item, or a part of text between two blocks.
- A `Picture` block is a picture that is a block.
- A `Rule` block is the line of an `hr` element.

`Block.above` is the space between the block and the block before it. It has the margins as CSS collapses them, and the borders and the padding of the elements that start or end between the two blocks. `Flow.below` is the space after the last block.

`Block.left` and `Block.right` are the distances from the edges of the column to the edges of the text, or to the ends of a rule. A picture goes between these edges. `Block.align` of a `Picture` block is `Center` for a picture with `margin-left: auto` and `margin-right: auto`. It is `Right` for a picture with only `margin-left: auto`, and `Left` for each other picture.

`Block.before` tells if a page can end before the block. `Page`, `LeftPage` and `RightPage` start a new page. `Avoid` keeps the block on the page of the block before it. `Block.whole` asks for all the lines of the block on one page.

`Block.marker` is the marker of a list item, such as `•` or `4.`. It goes before the left edge of the block. `Block.style` is the style of the element of the block: the style of the marker.

The runs `Block.from` to `Block.to - 1` of `Flow.runs` are the text of a block. A `Run` is text with one style, from one text node. Its bytes are `Flow.text[Run.from:Run.to]`, and `Flow.part(run)` gives them. `Run.style` is a place in `Flow.styles`: the font, the colour and the decoration of the text. A program makes one face of `std/typeset` for each style that it finds there.

`Run.link` is a place in `Flow.links` for the text of a link, or -1. `Run.picture` is a place in `Flow.pictures` for a picture in a line, or -1. The text of such a run is U+FFFC. A `br` element gives a run with a line feed.

The text is as CSS shows it. A sequence of white space is one space, and a block has no space at its start or at its end. `white-space` keeps the spaces and the line feeds of a `pre` element. `text-transform` changes the letters.

A line feed in the text of a block ends a line. One line feed at the end of a block starts no new line.

`Flow.block_of(id)` gives the first block of the element with that `id`, for a link or for an entry of a table of contents.

The module gives no lines. `std/typeset` breaks the text of a block into lines, and the program puts the lines on pages.

## Contracts

- All the lines of a document are horizontal, or all of them are vertical. The `writing-mode` of the `body` element tells it, or that of the root element. The property changes nothing on a different element. `vertical-lr` gives the flow of `vertical-rl`.
- `text-combine-upright: all` gives `Inline.across`. The names `-webkit-text-combine` and `-epub-text-combine` with the value `horizontal` give it also. The value `digits` of the property gives nothing, as in a browser.
- `text-emphasis` gives `Flow.rubies` a mark for each character: a small text with `Ruby.mark`. A space, a sign of punctuation, a character with the text of an `rt` element and a text with `Inline.across` take no mark. The module reads the prefixes `-epub-` and `-webkit-`, and it does not read `text-emphasis-position`.
- With no `with_height`, the lines of each document are horizontal.
- `styles` is the result of `style` of a styler for the document `d`, and the styler has the sheet of `sheet()`. With a different style, the result has blocks, but they are not the blocks of the document.
- A document from another program is not trusted. No document and no style sheet makes the module read outside an array or loop without an end. The module does not call itself for a child element.
- The time and the memory are in proportion to the size of the document.
- Each length of the result is a number. A length of a box is not longer than 16777216 CSS pixels, as in a browser.
- The module opens no file. A reference of a picture or of a link is the text of its attribute. `resolve` of `std/epub` gives its file.
- A percentage of a margin, a padding or a width is a part of the width of the box that the element is in. `margin-left: auto` and `margin-right: auto` with a `width` put a block in the middle or at an edge.
- `margin-inline-start`, `margin-inline-end`, `padding-inline-start` and `padding-inline-end` give a side of an element for its direction. `margin-block-start`, `margin-block-end`, `padding-block-start` and `padding-block-end` give the sides before and after its lines. Each wins over the property of that side, also when that property comes after it in the style sheet.
- `float` and `position` change nothing: the element stays in the flow. `visibility` changes nothing.
- A block is not wider than the box that it is in.
- A table gives the blocks of its cells in the order of the document. Each cell has the full width of the table.
- The module makes no box for `::before`, `::after`, `::first-line` and `::first-letter`. It keeps no counter but the counter of the items of a list. A list with `reversed` counts up.
- A list style that the module does not know is `decimal`. The module knows `disc`, `circle`, `square`, `none`, `decimal`, `decimal-leading-zero`, `lower-alpha`, `upper-alpha`, `lower-latin`, `upper-latin`, `lower-roman`, `upper-roman` and `lower-greek`.
- The text of an `rt` element of a `ruby` element is in `Flow.rubies` and not in `Flow.text`. An `rp` element gives no text. `ruby-position` and `ruby-align` change nothing.
- The first `rt` element after an `rb` element is for the first `rb` element that has no `rt` element yet. With no `rb` element, an `rt` element is for the text of the `ruby` element from the `rt` element before it. The text of an `rt` element that is for no text goes after the text of the `rt` element before it.
- An `rt` element is for text of one block and of one line. With a `br` element in that text, it is for the text after the `br` element.
- `monospace` has no smaller font size, which it has in a browser.
- An `svg` element is a picture with the source "". `Picture.node` is its element.
- A border and a background of a block give no box to draw. The width of a border is space.
- `height` gives space only for an element with no block in it.
- The module does not know the height of a line. A browser gives the content of an element a height of 0 when negative margins put its end above its start. The module does that only for an element with no block in it.
- `Picture.width` and `Picture.height` are 0 when the document gives no size.

## Speed

The table has the time for the document of `scripts/bench-css`: 13921 elements with a style sheet of 1500 rules. The flow has 17793 blocks. `bench/css/flow.fern` gives the times. Each time is the least of 12 runs on one x86-64 host on 2026-12-28, with `-O`.

| Step | Milliseconds |
|---|---|
| `xml.parse`, `css.parse`, `styler.add` and `styler.style` | 81 |
| `flow` | 12 |

No other program does only this step: a browser and a reader of books do it together with the layout of the lines. Thus the table has no time of a different program.

The space and the text agree with Chromium 158 for 1000 documents of random blocks with margins, padding and borders. They agree also for 2000 random documents with vertical lines, and for the cases of `tests/stdlib/epub_flow_test.fern`. The cases that do not agree are in the Contracts: a table, a float, a block that is wider than its box, and the font size of `monospace`. A logical property with the property of its side after it is one more.

## Executable example

```fern test name=std-epub-flow-example
import "std/css";
import "std/epub/flow";
import "std/f64";
import "std/result";
import "std/xml";

function main(): i32 {
  let page = "<html xmlns=\"http://www.w3.org/1999/xhtml\"><head><title>One</title></head>"
    + "<body><h1>Chapter  1</h1><p>The <em>first</em>\n line.</p></body></html>";
  let Ok(d) = xml.parse(page) else {
    return 1;
  };
  let styler = css.styler(css.screen(400.0, 600.0)).add(flow.sheet(), css.Agent);
  let f = flow.flow(d, styler.style(d), flow.options(400.0));
  for b in f.blocks {
    let line = "";
    for k in b.from..b.to {
      line = line + "[" + f.part(f.runs[k]) + "]";
    }
    print(line + " " + b.above.to_string());
  }
  print(f.styles[f.runs[2].style].italic.to_string());
  return 0;
}
```

```output
[Chapter 1] 21.44
[The ][first][ line.] 21.44
true
```

## Module assembly

```fern
<<*>>=
// This module gives the blocks of a content document of a book.
import "core/cmp";
import "std/css";
import "std/f64";
import "std/option";
import "std/string";
import "std/unicode";
import "std/utf8";
import "std/xml";

<<the sheet>>
<<types>>
<<properties>>
<<the walk>>
<<values>>
<<styles>>
<<boxes>>
<<blocks>>
<<text>>
<<elements>>
<<the flow>>
```

## The sheet

The sheet has the rules of the rendering section of HTML that a book needs. A selector has no namespace, so the sheet is also correct for a document with a wrong namespace.

```fern
<<the sheet>>=
const SHEET: string[] = [
  "html,address,article,aside,blockquote,body,center,dd,details,dir,div,dl,dt,fieldset,figcaption,figure,footer,form,h1,h2,h3,h4,h5,h6,header,hgroup,hr,legend,main,menu,nav,ol,p,pre,section,summary,ul{display:block}",
  "li{display:list-item}",
  "head,script,style,title,meta,link,base,template,param,datalist,area,audio,video,iframe,canvas,embed,col,colgroup,[hidden]{display:none}",
  "table{display:table}caption{display:table-caption;text-align:center}thead,tbody,tfoot{display:table-row-group}tr{display:table-row}td,th{display:table-cell;padding:1px}th{font-weight:bold;text-align:center}",
  "h1{font-size:2em;-webkit-margin-before:.67em;-webkit-margin-after:.67em}h2{font-size:1.5em;-webkit-margin-before:.83em;-webkit-margin-after:.83em}h3{font-size:1.17em;-webkit-margin-before:1em;-webkit-margin-after:1em}h4{-webkit-margin-before:1.33em;-webkit-margin-after:1.33em}h5{font-size:.83em;-webkit-margin-before:1.67em;-webkit-margin-after:1.67em}h6{font-size:.67em;-webkit-margin-before:2.33em;-webkit-margin-after:2.33em}",
  "h1,h2,h3,h4,h5,h6,b,strong{font-weight:bold}",
  "p,dl,pre,ol,ul,dir,menu,blockquote,figure{-webkit-margin-before:1em;-webkit-margin-after:1em}blockquote,figure{-webkit-margin-start:40px;-webkit-margin-end:40px}",
  "i,cite,em,var,address,dfn{font-style:italic}",
  "pre,tt,code,kbd,samp{font-family:monospace}pre{white-space:pre}",
  "big{font-size:larger}small,sub,sup{font-size:smaller}sub{vertical-align:sub}sup{vertical-align:super}",
  "s,strike,del{text-decoration:line-through}u,ins{text-decoration:underline}",
  "a[href]{color:#0000ee;text-decoration:underline}",
  "ol,ul,dir,menu{-webkit-padding-start:40px}ul,dir,menu{list-style-type:disc}ol{list-style-type:decimal}",
  "ol ol,ol ul,ul ol,ul ul{-webkit-margin-before:0;-webkit-margin-after:0}ol ul,ul ul{list-style-type:circle}ol ol ul,ol ul ul,ul ol ul,ul ul ul{list-style-type:square}",
  "dd{-webkit-margin-start:40px}center{text-align:center}hr{-webkit-margin-before:.5em;-webkit-margin-after:.5em;-webkit-margin-start:auto;-webkit-margin-end:auto;border:1px inset}",
  "rp{display:none}rt{display:ruby-text;font-size:50%}",
  "[dir=rtl]{direction:rtl}[dir=ltr]{direction:ltr}[align=left]{text-align:left}[align=right]{text-align:right}[align=center]{text-align:center}[align=justify]{text-align:justify}",
];

// The style sheet of the defaults of XHTML, for the origin `css.Agent`.
pub function sheet(): css.Stylesheet {
  return css.parse(SHEET.join("\n"));
}
```

## Types

```fern
<<types>>=
pub enum Kind {
  Text,
  Picture,
  Rule,
}

// `Start` is the left edge in a block from left to right, and the right
// edge in a block from right to left.
pub enum Align {
  Start,
  End,
  Left,
  Right,
  Center,
  Justify,
}

// The distance between two baselines. `Normal` is the distance of the
// font. `Times` multiplies the font size of each text. `Pixels` is in CSS
// pixels.
pub enum Leading {
  Normal,
  Times(f64),
  Pixels(f64),
}

pub enum Break {
  Anywhere,
  Avoid,
  Page,
  LeftPage,
  RightPage,
}

// `Manual` breaks a word only at a soft hyphen, and `Never` not there.
pub enum Hyphens {
  Manual,
  Automatic,
  Never,
}

// One box of the flow. `node` is the element that the text is in, or the
// element of the picture or of the rule. `from` and `to` are places in
// the runs. The lengths are in CSS pixels. `picture` is a place in the
// pictures for a `Picture` block, or -1. `style` is the style of the
// element of the block: the style of its marker, and its font size is
// the size that `Times` multiplies for a line with no larger text.
pub struct Block {
  kind: Kind,
  node: i32,
  from: i32,
  to: i32,
  above: f64,
  left: f64,
  right: f64,
  indent: f64,
  align: Align,
  leading: Leading,
  before: Break,
  whole: bool,
  widows: i32,
  orphans: i32,
  rtl: bool,
  hyphens: Hyphens,
  marker: string,
  picture: i32,
  style: i32,
}

// Text of one style. `from` and `to` are byte offsets in the text of the
// flow. `node` is the text node, or the element of a line break or of a
// picture.
pub struct Run { from: i32, to: i32, style: i32, node: i32, link: i32, picture: i32 }

// The style of the text of a run. `size` and `spacing` are in CSS pixels.
// `weight` is from 1 to 1000, and 400 is normal. `shift` is 1 for text
// above the baseline, -1 for text below it, and more for text in such
// text. `wrap` tells that a line can end in the text. `across` tells that
// the text goes side by side in a vertical line. `mark` is the emphasis
// mark of each character, or "".
pub struct Inline {
  family: string,
  size: f64,
  weight: i32,
  italic: bool,
  caps: bool,
  color: css.Color,
  underline: bool,
  strike: bool,
  shift: i32,
  spacing: f64,
  wrap: bool,
  across: bool,
  mark: string,
  mark_color: css.Color,
  lang: string,
}

// A picture. `source` is its reference in the document. `width` and
// `height` are in CSS pixels, or 0.
pub struct Picture { node: i32, source: string, alt: string, width: f64, height: f64 }

// The small text of an `rt` element, which goes at the side of the bytes
// `from` to `to` of the text of the flow. The bytes are in one block, and
// `text` is not in the text of the flow. `node` is the `rt` element. With
// `mark`, `text` is the emphasis mark of one character, and `node` is that
// of the character.
pub struct Ruby { from: i32, to: i32, text: string, style: i32, node: i32, mark: bool }

// `places[k]` is the block of the element with the id `ids[k]`. `rubies`
// is in the order of the text, and no two of them have a byte that is the
// same.
pub struct Flow {
  text: string,
  blocks: Block[],
  runs: Run[],
  styles: Inline[],
  pictures: Picture[],
  rubies: Ruby[],
  links: string[],
  ids: string[],
  places: i32[],
  below: f64,
  vertical: bool,
}

pub struct Options { width: f64, height: f64, language: string }

// The options for a column of `width` CSS pixels. The lines of each
// document are horizontal.
pub function options(width: f64): Options {
  return Options { width: width, height: 0.0, language: "" };
}

// `o` for a column of `height` CSS pixels from the top to the bottom. A
// document that asks for vertical lines gets them.
pub function (o: Options) with_height(height: f64): Options {
  return Options { ...o, height: height };
}

// `o` in which `tag` is the language of the text that no `lang` attribute
// applies to.
pub function (o: Options) in_language(tag: string): Options {
  return Options { ...o, language: tag };
}

// The text of the run `r`.
pub function (f: Flow) part(r: Run): string {
  return slice_unchecked(f.text, r.from.max(0), r.to.min(f.text.len())).to_owned();
}

// The first block of the element with the id `id`, or -1. An element at
// the end of the document, with no block after it, gives the number of
// blocks.
pub function (f: Flow) block_of(id: string): i32 {
  let Some(k) = f.ids.index_of(id) else {
    return -1;
  };
  return f.places[k];
}
```

## Properties

The module reads the entries of each element one time. `NAMES` has the properties that it reads, and the place of a name there is the number of the property. `keys` gives the number for each name of the style.

```fern
<<properties>>=
const P_DISPLAY: i32 = 0;

const P_MARGIN: i32 = 1;

const P_PADDING: i32 = 5;

const P_BORDER: i32 = 9;

const P_BORDER_STYLE: i32 = 13;

const P_WIDTH: i32 = 17;

const P_MAX_WIDTH: i32 = 18;

const P_HEIGHT: i32 = 19;

const P_ALIGN: i32 = 20;

const P_INDENT: i32 = 21;

const P_LEADING: i32 = 22;

const P_WHITE: i32 = 23;

const P_TRANSFORM: i32 = 24;

const P_FAMILY: i32 = 25;

const P_WEIGHT: i32 = 26;

const P_SLANT: i32 = 27;

const P_VARIANT: i32 = 28;

const P_COLOR: i32 = 29;

const P_DECORATION: i32 = 30;

const P_SHIFT: i32 = 31;

const P_SPACING: i32 = 32;

const P_DIRECTION: i32 = 33;

const P_LIST: i32 = 34;

const P_BEFORE: i32 = 35;

const P_AFTER: i32 = 36;

const P_INSIDE: i32 = 37;

const P_WIDOWS: i32 = 38;

const P_ORPHANS: i32 = 39;

const P_HYPHENS: i32 = 40;

const P_OVERFLOW: i32 = 41;

const P_MARGIN_START: i32 = 42;

const P_PADDING_START: i32 = 46;

const P_MARGIN_BEFORE: i32 = 50;

const P_PADDING_BEFORE: i32 = 54;

const P_MAX_HEIGHT: i32 = 58;

const P_WRITING: i32 = 59;

const P_COMBINE: i32 = 60;

const P_MARK: i32 = 61;

const P_MARK_COLOR: i32 = 62;

const NAMES: string[] = [
  "display", "margin-top", "margin-right", "margin-bottom", "margin-left",
  "padding-top", "padding-right", "padding-bottom", "padding-left", "border-top-width",
  "border-right-width", "border-bottom-width", "border-left-width", "border-top-style", "border-right-style",
  "border-bottom-style", "border-left-style", "width", "max-width", "height",
  "text-align", "text-indent", "line-height", "white-space", "text-transform",
  "font-family", "font-weight", "font-style", "font-variant", "color",
  "text-decoration", "vertical-align", "letter-spacing", "direction", "list-style-type",
  "break-before", "break-after", "break-inside", "widows", "orphans",
  "hyphens", "overflow", "margin-inline-start", "margin-inline-end", "-webkit-margin-start",
  "-webkit-margin-end", "padding-inline-start", "padding-inline-end", "-webkit-padding-start", "-webkit-padding-end",
  "margin-block-start", "margin-block-end", "-webkit-margin-before", "-webkit-margin-after", "padding-block-start",
  "padding-block-end", "-webkit-padding-before", "-webkit-padding-after", "max-height", "writing-mode",
  "text-combine-upright", "text-emphasis-style", "text-emphasis-color",
];

// A second name of a property, and the number of the property.
const OTHER_NAMES: string[] = ["page-break-before", "page-break-after", "page-break-inside", "text-decoration-line", "font-variant-caps", "-webkit-hyphens", "-epub-hyphens", "-webkit-writing-mode", "-epub-writing-mode", "-webkit-text-combine", "-epub-text-combine", "-webkit-text-emphasis-style", "-epub-text-emphasis-style", "-webkit-text-emphasis-color", "-epub-text-emphasis-color"];

const OTHER_KEYS: i32[] = [35, 36, 37, 30, 28, 40, 40, 59, 59, 60, 60, 61, 61, 62, 62];

// For each name of `names`, the number of its property, or -1.
function keys(names: string[]): i32[] {
  let out: i32[] = [];
  for name in names {
    let k = NAMES.index_of(name).unwrap_or(-1);
    let other = OTHER_NAMES.index_of(name).unwrap_or(-1);
    out = out.append(if other >= 0 { OTHER_KEYS[other] } else { k });
  }
  return out;
}
```

## The walk

A `Frame` has the values of one open element. An element takes the frame of its parent, and its entries then change it. Thus the module reads no property of an element above the element in work.

`cont` is the place in the stack of the nearest element that is a block. The values of a block come from that frame. A `text-align` of a `span` element does not change the lines that the `span` is in.

```fern
<<the walk>>=
// The values of an open element. `style` is the place of its `Inline`,
// or -1 before a text needs it. `left`, `right` and `width` are those of
// the content of the nearest block. `bottom` is the bottom margin of a
// block, and `solid` its bottom border and padding. `first` is the number
// of blocks before the element. `edged` tells that the place of the top
// of the content of a block is known, and `base` is then the space
// before that place. `counter` is the number of the next list item in
// the element, and `counted` tells that the element had an item. `whole`
// is the first block of the outermost
// element with `break-inside: avoid`, or -1.
struct Frame {
  node: i32,
  style: i32,
  cont: i32,
  family: string,
  size: f64,
  weight: i32,
  italic: bool,
  caps: bool,
  color: css.Color,
  spacing: f64,
  white: i32,
  transform: i32,
  lang: string,
  underline: bool,
  strike: bool,
  shift: i32,
  link: i32,
  align: i32,
  indent: f64,
  indent_part: bool,
  lead: i32,
  lead_by: f64,
  rtl: bool,
  list: i32,
  widows: i32,
  orphans: i32,
  hyphens: i32,
  across: bool,
  mark: string,
  mark_hue: i32,
  block: bool,
  item: bool,
  left: f64,
  right: f64,
  width: f64,
  bottom: f64,
  solid: f64,
  barrier: bool,
  after: i32,
  height: f64,
  first: i32,
  edged: bool,
  base: f64,
  counter: i32,
  counted: bool,
  whole: i32,
}

// The state of the spaces of the open block: at the start of a line,
// after a character that is not a space, and after a space that the
// next character makes real. `OwnSpaceWaits` is `SpaceWaits` in the text that has
// the space.
@derive(cmp.Eq)
enum Space { LineStart, AfterText, SpaceWaits, OwnSpaceWaits }

// The state of a flow in work. `texts` has the values of the style, and
// `lens` and `colors` have the length and the colour of each value that
// is one: `colored` is 0 for a value that was not read, 1 for no colour
// and 2 for a colour. `at` is the place in the style of the last element
// that was read. `vals[p]` is the value of the element in work for the property
// `p`: a place in `texts`, `INITIAL`, or `ABSENT` for no entry. `touched`
// has the properties that have an entry. `root` is the font size of the
// root element. `slots` is the table of the styles in `inlines`. `open` tells that a block of text is open, and
// `first` is its first run. `word` tells that the text of the open block
// ends in a word. `gap_style`, `gap_link` and `gap_node` are those of
// the text that has the space that waits. `pos`, `neg` and `solid` are the space after the last
// block: the largest positive margin, the least negative margin, and the
// space that does not collapse. The first `based` frames of the stack
// have a `base`. `brk` is the break before the next block. `marker` is the marker of the list item `marked`, which has no
// block yet. `bases` has the open `ruby` elements, and `starts` the starts of their
// texts. `rubies` has the text
// of each `rt` element, and the space at the ends of its bytes is not
// yet removed.
struct Walk {
  keys: i32[],
  texts: string[],
  lengths: bool[],
  lens: css.Length[],
  colored: u8[],
  colors: css.Color[],
  at: i32,
  vals: i32[],
  touched: i32[],
  root: f64,
  media: css.Media,
  vertical: bool,
  slots: i32[],
  stack: Frame[],
  h: usize,
  blocks: Block[],
  runs: Run[],
  inlines: Inline[],
  pictures: Picture[],
  bases: Bases[],
  starts: i32[],
  rubies: Ruby[],
  links: string[],
  ids: string[],
  places: i32[],
  open: bool,
  first: i32,
  space: Space,
  word: bool,
  gap_style: i32,
  gap_link: i32,
  gap_node: i32,
  pos: f64,
  neg: f64,
  solid: f64,
  based: i32,
  brk: i32,
  marker: string,
  marked: i32,
}

// The frame of the root: the initial value of each inherited property.
function root_frame(width: f64, lang: string): Frame {
  return Frame {
    node: -1,
    style: -1,
    cont: 0,
    family: "",
    size: 16.0,
    weight: 400,
    italic: false,
    caps: false,
    color: css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 },
    spacing: 0.0,
    white: 0,
    transform: 0,
    lang: lang,
    underline: false,
    strike: false,
    shift: 0,
    link: -1,
    align: 0,
    indent: 0.0,
    indent_part: false,
    lead: 0,
    lead_by: 0.0,
    rtl: false,
    list: 0,
    widows: 2,
    orphans: 2,
    hyphens: 0,
    across: false,
    mark: "",
    mark_hue: -1,
    block: true,
    item: false,
    left: 0.0,
    right: 0.0,
    width: width,
    bottom: 0.0,
    solid: 0.0,
    barrier: false,
    after: 0,
    height: 0.0,
    first: 0,
    edged: false,
    base: 0.0,
    counter: 1,
    counted: false,
    whole: -1,
  };
}

function (w: Walk) top(): Frame {
  return w.stack[w.stack.len() - 1];
}

const INITIAL: i32 = -1;

const ABSENT: i32 = -2;

// `w` with the colour of the value `id`, when it is one.
function (own w: Walk) hued(id: i32): Walk {
  if id < 0 || w.colored[id] != 0u8 {
    return w;
  }
  let Some(c) = css.color(w.texts[id]) else {
    return Walk { ...w, colored: w.colored.with(id, 1u8) };
  };
  return Walk { ...w, colored: w.colored.with(id, 2u8), colors: w.colors.with(id, c) };
}

// `w` with the entries of the element at the place `k` of the style
// `st`.
function (own w: Walk) read(st: css.Styles, k: i32): Walk {
  let none: i32[] = [];
  let vals = w.vals;
  let touched = w.touched;
  w = Walk { ...w, vals: none, touched: none, at: if k < 0 { w.at } else { k } };
  for p in touched {
    vals = vals.with(p, ABSENT);
  }
  touched = touched.truncate(0);
  let (from, to) = st.entries(k);
  for i in from..to {
    let p = w.keys[st.entry_name(i)];
    if p >= 0 {
      vals = vals.with(p, st.entry_text(i));
      touched = touched.append(p);
    }
  }
  let hue = vals[P_COLOR];
  let mark = vals[P_MARK_COLOR];
  return Walk { ...w, vals: vals, touched: touched }.hued(hue).hued(mark);
}

// Does the element in work have an entry for the property `p`?
@inline
function (w: Walk) has(p: i32): bool {
  return w.vals[p] != ABSENT;
}

// The value of the property `p` of the element in work. "" for no entry,
// and for an entry that gives the initial value.
function (w: Walk) given(p: i32): string {
  return if w.vals[p] < 0 { "" } else { w.texts[w.vals[p]] };
}
```

## Values

Each list of keywords starts with the initial value of its property.

```fern
<<values>>=
const WHITES: string[] = ["normal", "nowrap", "pre", "pre-wrap", "pre-line", "break-spaces"];

const WHITE_NOWRAP: i32 = 1;

const WHITE_PRE: i32 = 2;

const WHITE_PRE_LINE: i32 = 4;

const TRANSFORMS: string[] = ["none", "uppercase", "lowercase", "capitalize"];

const ALIGNS: string[] = ["start", "end", "left", "right", "center", "justify"];

const LISTS: string[] = ["disc", "circle", "square", "none", "decimal", "decimal-leading-zero", "lower-alpha", "upper-alpha", "lower-latin", "upper-latin", "lower-roman", "upper-roman", "lower-greek"];

const BREAKS: string[] = ["auto", "avoid", "page", "left", "right", "always", "avoid-page", "recto", "verso"];

// The break of each word of `BREAKS`: 0 for none, 1 for `avoid`, and 2,
// 3 and 4 for a new page, a left page and a right page.
const BREAK_KINDS: i32[] = [0, 1, 2, 3, 4, 2, 1, 4, 3];

const HYPHENS: string[] = ["manual", "auto", "none"];

const COMBINES: string[] = ["none", "all", "horizontal"];

const WEIGHTS: string[] = ["normal", "bold", "bolder", "lighter"];

const B_AVOID: i32 = 1;

// The place in `words` of the value of the property `p`. It is `kept`
// when the element has no entry for `p`, and when the value is not a
// word of the list. It is 0 for an entry that gives the initial value.
function (w: Walk) pick(p: i32, words: string[], kept: i32): i32 {
  let id = w.vals[p];
  if id < 0 {
    return if id == ABSENT { kept } else { 0 };
  }
  return words.index_of(w.texts[id]).unwrap_or(kept);
}

// A length of a box is not longer than this number of CSS pixels, as in
// a browser. Thus a sum of the lengths of a document is a number.
const LONGEST: f64 = 16777216.0;

// The number `v` as a length that is not longer than `LONGEST`.
function bound(v: f64): f64 {
  if v > LONGEST {
    return LONGEST;
  }
  return if v >= -LONGEST { v } else if v < -LONGEST { -LONGEST } else { 0.0 };
}

// The CSS pixels of the length `l`. `em` is the font size, and `whole`
// is the length that a percentage is a part of.
function (w: Walk) pixels(l: css.Length, em: f64, whole: f64): f64 {
  return bound(l.pixels(em, w.root, whole, w.media));
}

// The CSS pixels of the property `p`, or `none` when the element has no
// length for it.
function (w: Walk) size(p: i32, em: f64, whole: f64, none: f64): f64 {
  let id = w.vals[p];
  if id < 0 || !w.lengths[id] {
    return none;
  }
  return w.pixels(w.lens[id], em, whole);
}

// The number of the value `id` when it is a number with no unit from 1
// to 1000, or 0.
function (w: Walk) plain(id: i32): f64 {
  if id < 0 || !w.lengths[id] {
    return 0.0;
  }
  let l = w.lens[id];
  let n = match l.unit {
    css.Unitless => l.number,
    _ => 0.0,
  };
  return if n >= 1.0 && n <= 1000.0 { n } else { 0.0 };
}

// The count of the property `p`: `kept` for no entry and for a value
// that is not a whole number from 1 to 1000, and `initial` for the
// initial value.
function (w: Walk) count(p: i32, kept: i32, initial: i32): i32 {
  let id = w.vals[p];
  if id < 0 {
    return if id == ABSENT { kept } else { initial };
  }
  let n = w.plain(id);
  return if n >= 1.0 && n.floor() == n { n as i32 } else { kept };
}

// The weight of the value of `font-weight`, for an element whose parent
// has the weight `up`.
function (w: Walk) weight(up: i32): i32 {
  let word = w.pick(P_WEIGHT, WEIGHTS, -1);
  if word == 0 || word == 1 {
    return 400 + 300 * word;
  }
  if word == 2 {
    return if up < 350 { 400 } else if up < 550 { 700 } else { 900 };
  }
  if word == 3 {
    return if up < 550 { 100 } else if up < 750 { 400 } else { 700 };
  }
  let n = w.plain(w.vals[P_WEIGHT]);
  return if n >= 1.0 { n as i32 } else { up };
}

// Does the value `text` have the word `word` among its parts?
function has_word(text: string, word: string): bool {
  if text.len() <= word.len() {
    return text == word;
  }
  return text.contains(word) && css.parts(text).index_of(word).is_some();
}
```

## Styles

`inherited` gives a frame the values that the element has an entry for. A value with no entry stays as the parent has it.

`text-decoration` and `vertical-align` are not inherited in CSS. But a line under the text of an element is also under the text of the elements in it. Text in raised text is also raised. Thus a frame keeps them for the elements below.

```fern
<<styles>>=
// `f` with the font of the element in work. `up` is the weight of the
// parent.
function (w: Walk) fonts(own f: Frame, up: i32): Frame {
  let family = if w.has(P_FAMILY) { w.given(P_FAMILY) } else { f.family };
  let weight = if w.has(P_WEIGHT) { w.weight(up) } else { f.weight };
  let slant = w.given(P_SLANT);
  let italic = if w.has(P_SLANT) { slant == "italic" || slant.starts_with("oblique") } else { f.italic };
  let caps = if w.has(P_VARIANT) { has_word(w.given(P_VARIANT), "small-caps") } else { f.caps };
  return Frame { ...f, family: family, weight: weight, italic: italic, caps: caps };
}

// `f` with the colour and the lines of the element in work.
function (w: Walk) paints(own f: Frame): Frame {
  let id = w.vals[P_COLOR];
  let color = if id == INITIAL { css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 } } else if id >= 0 && w.colored[id] == 2u8 { w.colors[id] } else { f.color };
  let lines = w.given(P_DECORATION);
  let shift = w.given(P_SHIFT);
  let moved = if shift == "super" { 1 } else if shift == "sub" { -1 } else { 0 };
  return Frame { ...f, color: color, underline: f.underline || has_word(lines, "underline"), strike: f.strike || has_word(lines, "line-through"), shift: f.shift + moved };
}

// The marks of `text-emphasis-style`: a mark with a fill and an open mark
// for each word of `MARK_SHAPES`.
const MARKS: string[] = ["•", "◦", "●", "○", "◉", "◎", "▲", "△", "﹅", "﹆"];

const MARK_SHAPES: string[] = ["dot", "circle", "double-circle", "triangle", "sesame"];

// The mark of the value `text` of `text-emphasis-style`, or "".
function mark_of(text: string, vertical: bool): string {
  if text == "" || text == "none" {
    return "";
  }
  if let Some(s) = css.quoted(text) {
    return s[0:unicode.grapheme_end(s, 0).unwrap_or(0)].unwrap_or("").to_owned();
  }
  let shape = if vertical { 4 } else { 1 };
  let hole = 0;
  for part in css.parts(text) {
    let k = MARK_SHAPES.index_of(part).unwrap_or(-1);
    shape = if k >= 0 { k } else { shape };
    hole = if part == "open" { 1 } else { hole };
  }
  return MARKS[2 * shape + hole];
}

// The value in `colors` that is the colour of the marks, or -1 for the
// colour of the text. `kept` is that of the parent.
function (w: Walk) mark_hue(kept: i32): i32 {
  let id = w.vals[P_MARK_COLOR];
  if id < 0 {
    return if id == ABSENT { kept } else { -1 };
  }
  return if w.colored[id] == 2u8 { id } else if css.parts(w.texts[id]) == ["currentcolor"] { -1 } else { kept };
}

// `f` with the values of the element in work for the text of a line.
function (w: Walk) texts(own f: Frame): Frame {
  let spacing = if w.has(P_SPACING) { w.size(P_SPACING, f.size, 0.0, 0.0) } else { f.spacing };
  return Frame {
    ...f,
    spacing: spacing,
    white: w.pick(P_WHITE, WHITES, f.white),
    transform: w.pick(P_TRANSFORM, TRANSFORMS, f.transform),
    hyphens: w.pick(P_HYPHENS, HYPHENS, f.hyphens),
    across: w.pick(P_COMBINE, COMBINES, if f.across { 1 } else { 0 }) > 0,
    mark: if w.has(P_MARK) { mark_of(w.given(P_MARK), w.vertical) } else { f.mark },
    mark_hue: w.mark_hue(f.mark_hue),
    list: w.pick(P_LIST, LISTS, if w.has(P_LIST) { 4 } else { f.list }),
    widows: w.count(P_WIDOWS, f.widows, 2),
    orphans: w.count(P_ORPHANS, f.orphans, 2),
  };
}

// The value `text` of `text-align` without the prefix of a browser.
function plain_align(text: string): string {
  return if text.starts_with("-webkit-") { slice_unchecked(text, 8, text.len()).to_owned() } else if text.starts_with("-moz-") { slice_unchecked(text, 5, text.len()).to_owned() } else { text };
}

// The length of the value `id` of `text-indent`: the first part of it.
function (w: Walk) indent(id: i32): Option[css.Length] {
  if id < 0 {
    return None;
  }
  if w.lengths[id] {
    return Some(w.lens[id]);
  }
  let parts = css.parts(w.texts[id]);
  return if parts.len() > 1 { css.length(parts[0]) } else { None };
}

// `f` with the values of the element in work for a paragraph.
function (w: Walk) paragraphs(own f: Frame): Frame {
  let align = if w.has(P_ALIGN) { ALIGNS.index_of(plain_align(w.given(P_ALIGN))).unwrap_or(if w.given(P_ALIGN) == "" { 0 } else { f.align }) } else { f.align };
  let rtl = if w.has(P_DIRECTION) { w.given(P_DIRECTION) == "rtl" } else { f.rtl };
  let id = w.vals[P_INDENT];
  if id == ABSENT {
    return Frame { ...f, align: align, rtl: rtl };
  }
  let Some(l) = w.indent(id) else {
    return Frame { ...f, align: align, rtl: rtl, indent: if id == INITIAL { 0.0 } else { f.indent }, indent_part: id != INITIAL && f.indent_part };
  };
  let part = match l.unit {
    css.Percent => true,
    _ => false,
  };
  return Frame { ...f, align: align, rtl: rtl, indent: if part { bound(l.number) } else { w.pixels(l, f.size, 0.0) }, indent_part: part };
}

// `f` with the distance between the baselines of the element in work. A
// percentage is a part of the font size of this element, and the
// elements below take the length.
function (w: Walk) leads(own f: Frame): Frame {
  let id = w.vals[P_LEADING];
  if id == ABSENT {
    return f;
  }
  if id < 0 || !w.lengths[id] {
    return Frame { ...f, lead: 0, lead_by: 0.0 };
  }
  let l = w.lens[id];
  let times = match l.unit {
    css.Unitless => true,
    _ => false,
  };
  if l.number < 0.0 {
    return f;
  }
  return Frame { ...f, lead: if times { 1 } else { 2 }, lead_by: if times { bound(l.number) } else { w.pixels(l, f.size, f.size) } };
}

// The frame of the element `n` with the font size `size`, in the element
// of the frame `up`, with each inherited value.
function (w: Walk) inherited(up: Frame, n: i32, size: f64): Frame {
  let f = Frame {
    ...up,
    node: n,
    style: if w.touched.len() == 0 && size == up.size { up.style } else { -1 },
    size: size,
    block: false,
    item: false,
    bottom: 0.0,
    solid: 0.0,
    barrier: false,
    after: 0,
    height: 0.0,
    edged: false,
    base: 0.0,
    counter: 1,
    counted: false,
  };
  if w.touched.len() == 0 {
    return f;
  }
  return w.leads(w.paragraphs(w.texts(w.paints(w.fonts(f, up.weight)))));
}

function same_font(a: Inline, b: Inline): bool {
  return a.size == b.size && a.weight == b.weight && a.italic == b.italic && a.caps == b.caps && a.family == b.family && a.lang == b.lang;
}

function same_color(a: css.Color, b: css.Color): bool {
  return a.r == b.r && a.g == b.g && a.b == b.b && a.a == b.a;
}

function same_paint(a: Inline, b: Inline): bool {
  return same_color(a.color, b.color) && same_color(a.mark_color, b.mark_color) && a.mark == b.mark && a.underline == b.underline && a.strike == b.strike && a.shift == b.shift && a.spacing == b.spacing && a.wrap == b.wrap && a.across == b.across;
}

const PRIME: u32 = 16777619u32;

// The hash `h` with the number `v`. Two numbers that are equal give the
// same hash: the sum makes -0 the same as 0.
function keyed(h: u32, v: f64): u32 {
  let bits = f64_bits(v + 0.0);
  return ((h ^ (bits & 0xffffffff) as u32) * PRIME ^ (bits >> 32 & 0xffffffff) as u32) * PRIME;
}

// The hash `h` with each of its bits in each bit of the result. The
// table uses the low bits, and the multiplications of the hash do not
// bring a high bit down.
function mixed(h: u32): u32 {
  let a = (h ^ h >> 16) * 0x85ebca6bu32;
  let b = (a ^ a >> 13) * 0xc2b2ae35u32;
  return b ^ b >> 16;
}

// The key of the style `s` for the table of the styles.
function key_of(s: Inline): u32 {
  let h = 2166136261u32;
  for k in 0..s.family.len() {
    h = (h ^ s.family[k] as u32) * PRIME;
  }
  for k in 0..s.lang.len() {
    h = (h ^ s.lang[k] as u32) * PRIME;
  }
  for k in 0..s.mark.len() {
    h = (h ^ s.mark[k] as u32) * PRIME;
  }
  let flags = (if s.italic { 1 } else { 0 }) | (if s.caps { 2 } else { 0 }) | (if s.underline { 4 } else { 0 }) | (if s.strike { 8 } else { 0 }) | (if s.wrap { 16 } else { 0 }) | (if s.across { 32 } else { 0 });
  let color = s.color.r as u32 << 24 | s.color.g as u32 << 16 | s.color.b as u32 << 8 | s.color.a as u32;
  h = (h ^ (s.weight << 8 | flags) as u32) * PRIME;
  h = (h ^ color) * PRIME;
  h = (h ^ s.shift as u32) * PRIME;
  return mixed(keyed(keyed(h, s.size), s.spacing));
}

// The slot of the style `s` with the key `key` in the table `slots`, or
// the free slot for it.
function slot_for(slots: i32[], list: Inline[], s: Inline, key: u32): i32 {
  let last = slots.len() - 1;
  let at = (key & last as u32) as i32;
  while slots[at] >= 0 && !(same_font(list[slots[at]], s) && same_paint(list[slots[at]], s)) {
    at = at + 1 & last;
  }
  return at;
}

// A table with two slots or more for each of `count` styles, with the
// styles of `list`.
function table_for(list: Inline[], count: i32): i32[] {
  let size = 16;
  while size < count * 2 {
    size *= 2;
  }
  let slots: i32[] = [];
  for _ in 0..size {
    slots = slots.append(-1);
  }
  for k in 0..list.len() {
    slots = slots.with(slot_for(slots, list, list[k], key_of(list[k])), k);
  }
  return slots;
}

// `w` with a style for the text of the top element.
function (own w: Walk) styled(): Walk {
  let at = w.stack.len() - 1;
  return w.styled_at(at);
}

// `w` in which the open element `at` has its place in the styles.
function (own w: Walk) styled_at(at: i32): Walk {
  let f = w.stack[at];
  if f.style >= 0 {
    return w;
  }
  let s = Inline {
    family: f.family,
    size: f.size,
    weight: f.weight,
    italic: f.italic,
    caps: f.caps,
    color: f.color,
    underline: f.underline,
    strike: f.strike,
    shift: f.shift,
    spacing: f.spacing,
    wrap: f.white != WHITE_NOWRAP && f.white != WHITE_PRE,
    across: f.across,
    mark: f.mark,
    mark_color: if f.mark == "" || f.mark_hue < 0 { f.color } else { w.colors[f.mark_hue] },
    lang: f.lang,
  };
  let key = key_of(s);
  if w.inlines.len() * 2 >= w.slots.len() {
    w = Walk { ...w, slots: table_for(w.inlines, w.inlines.len() + 1) };
  }
  let slot = slot_for(w.slots, w.inlines, s, key);
  let k = w.slots[slot];
  if k >= 0 {
    return Walk { ...w, stack: w.stack.with(at, Frame { ...f, style: k }) };
  }
  let new = w.inlines.len();
  return Walk { ...w, inlines: w.inlines.append(s), slots: w.slots.with(slot, new), stack: w.stack.with(at, Frame { ...f, style: new }) };
}
```

## Boxes

The margins above and below a block collapse, as CSS 2.1 tells in section 8.3.1. The margins that touch are one space: the largest positive margin plus the least negative margin. The margins of an element and of its first child touch when the element has no border and no padding at its top. The margins of an element with no content touch each other.

`pos` and `neg` are the margins that touch at this place of the walk. A border, a padding or a block ends them: `settled` moves their sum to `solid`.

A block with a `width` and an `auto` margin goes to the middle or to one edge. Else the margin at the end of the lines of its box takes the space that is free.

```fern
<<boxes>>=
// The four sides of an element, in CSS pixels.
struct Sides { top: f64, right: f64, bottom: f64, left: f64 }

// The property that gives a side of the element in work. `logical` wins
// when it has a value. `old` gives the side only when `physical` has no
// value.
function (w: Walk) side(physical: i32, logical: i32, old: i32): i32 {
  if w.has(logical) {
    return logical;
  }
  return if !w.has(physical) && w.has(old) { old } else { physical };
}

// The property of the side `k` of the four properties from `first`. The
// sides are 0 for the top, 1 for the right, 2 for the bottom and 3 for the
// left of horizontal lines. On a page with vertical lines, the lines start
// at the top of the page and the first line is at the right.
//
// `ends` is the first of four properties for the two ends of a line: the
// logical properties of the start and of the end, and then the `-webkit-`
// properties of the start and of the end. `along` is the first of four
// such properties for the sides before and after the lines. `rtl` is the
// direction of the element.
function (w: Walk) side_property(first: i32, ends: i32, along: i32, k: i32, rtl: bool): i32 {
  let group = if (k & 1) == 0 { along } else { ends };
  let second = if (k & 1) == 0 { k == 2 } else { k == 1 != rtl };
  let logical = if second { group + 1 } else { group };
  return w.side(first + w.edge(k), logical, logical + 2);
}

// The side of the page that is the side `k` of the lines.
@inline
function (w: Walk) edge(k: i32): i32 {
  return if w.vertical { k + 1 & 3 } else { k };
}

function (w: Walk) margins(rtl: bool, em: f64, whole: f64): Sides {
  let at = (k: i32): f64 => w.size(w.side_property(P_MARGIN, P_MARGIN_START, P_MARGIN_BEFORE, k, rtl), em, whole, 0.0);
  return Sides { top: at(0), right: at(1), bottom: at(2), left: at(3) };
}

function (w: Walk) paddings(rtl: bool, em: f64, whole: f64): Sides {
  let at = (k: i32): f64 => w.size(w.side_property(P_PADDING, P_PADDING_START, P_PADDING_BEFORE, k, rtl), em, whole, 0.0);
  return Sides { top: at(0), right: at(1), bottom: at(2), left: at(3) };
}

// Is the margin of the side `k` `auto`?
function (w: Walk) is_auto(k: i32, rtl: bool): bool {
  return w.given(w.side_property(P_MARGIN, P_MARGIN_START, P_MARGIN_BEFORE, k, rtl)) == "auto";
}

// The width of the border of the side `side`: 0 with no border style.
function (w: Walk) border(side: i32, em: f64): f64 {
  let k = w.edge(side);
  let style = w.given(P_BORDER_STYLE + k);
  if style == "" || style == "none" || style == "hidden" {
    return 0.0;
  }
  let text = w.given(P_BORDER + k);
  if text == "thin" {
    return 1.0;
  }
  return if text == "thick" { 5.0 } else { w.size(P_BORDER + k, em, 0.0, 3.0).max(0.0) };
}

// `w` with the margin `m` among the margins that touch.
function (own w: Walk) margin(m: f64): Walk {
  return Walk { ...w, pos: w.pos.max(m), neg: w.neg.min(m) };
}

// `w` after a border or a padding of `space` CSS pixels, or after the
// edge of a box whose margins do not touch the margins in it. The
// content of each open block with no `base` starts there.
function (own w: Walk) settled(space: f64, barrier: bool): Walk {
  if space <= 0.0 && !barrier {
    return w;
  }
  let at = w.solid + w.pos + w.neg;
  while w.based < w.stack.len() {
    let k = w.based;
    let f = w.stack[k];
    w = Walk { ...w, stack: w.stack.with(k, Frame { ...f, edged: true, base: at }), based: k + 1 };
  }
  return Walk { ...w, solid: at + space, pos: 0.0, neg: 0.0 };
}

// The width of the content of a block in a box of `whole` CSS pixels,
// when the element gives one: its `width`, and its `max-width` when that
// is less. -1 for no width. `fill` is the width with no `width`. The
// width of vertical lines is a height of the page.
function (w: Walk) wide(em: f64, whole: f64, fill: f64): f64 {
  let given = w.size(if w.vertical { P_HEIGHT } else { P_WIDTH }, em, whole, -1.0);
  let most = w.size(if w.vertical { P_MAX_HEIGHT } else { P_MAX_WIDTH }, em, whole, -1.0);
  if most >= 0.0 && most < (if given < 0.0 { fill } else { given }) {
    return most;
  }
  return given;
}

// `f` as the frame of a block with the margins `m` and the borders and
// the padding `inner`, in the block of the frame `up`.
function (w: Walk) placed(own f: Frame, up: Frame, m: Sides, inner: Sides): Frame {
  let fill = up.width - m.left - m.right - inner.left - inner.right;
  let given = w.wide(f.size, up.width, fill);
  if given < 0.0 || given >= fill {
    return Frame { ...f, left: up.left + m.left + inner.left, right: up.right + m.right + inner.right, width: fill.max(0.0) };
  }
  let free = fill - given;
  let left_auto = w.is_auto(3, f.rtl);
  let right_auto = w.is_auto(1, f.rtl);
  let before = if left_auto && right_auto { free / 2.0 } else if left_auto || up.rtl && !right_auto { free } else { 0.0 };
  return Frame { ...f, left: up.left + m.left + inner.left + before, right: up.right + m.right + inner.right + free - before, width: given };
}

// The kinds of box. An element with no box has the kind `NoBox`, and the
// children of an element with the kind `Contents` take its place.
@derive(cmp.Eq)
enum Display { NoBox, Inline, Block, ListItem, Cell, Contents }

// The kind of box of the element in work.
// One arm for each value of the property.
// fern-lint: allow cyclomatic-complexity
function (w: Walk) display(): Display {
  let text = w.given(P_DISPLAY);
  if text == "" || text.starts_with("inline") || text.starts_with("ruby") {
    return Inline;
  }
  return match text {
    "none" | "table-column" | "table-column-group" => NoBox,
    "list-item" => ListItem,
    "table-cell" | "table-caption" | "flow-root" => Cell,
    "contents" => Contents,
    _ => Block,
  };
}

// The stronger of two breaks: a new page, then `avoid`, then none.
function stronger(a: i32, b: i32): i32 {
  return if a >= b { a } else { b };
}

// `w` at the top edge of the block `f` of the kind `kind`, and the frame
// of the block.
function (own w: Walk) block_top(own f: Frame, kind: Display): (Walk, Frame) {
  let up = w.stack[f.cont];
  let m = w.margins(f.rtl, f.size, up.width);
  let pad = w.paddings(f.rtl, f.size, up.width);
  let inner = Sides { top: pad.top.max(0.0) + w.border(0, f.size), right: pad.right.max(0.0) + w.border(1, f.size), bottom: pad.bottom.max(0.0) + w.border(2, f.size), left: pad.left.max(0.0) + w.border(3, f.size) };
  let barrier = kind == Cell || w.has(P_OVERFLOW) && w.given(P_OVERFLOW) != "visible" && w.given(P_OVERFLOW) != "";
  let avoid = BREAK_KINDS[w.pick(P_INSIDE, BREAKS, 0)] == B_AVOID;
  let boxed = w.placed(
    Frame {
      ...f,
      cont: w.stack.len(),
      block: true,
      item: kind == ListItem,
      bottom: m.bottom,
      solid: inner.bottom,
      barrier: barrier,
      after: BREAK_KINDS[w.pick(P_AFTER, BREAKS, 0)],
      height: w.size(if w.vertical { P_WIDTH } else { P_HEIGHT }, f.size, 0.0, 0.0),
      first: w.blocks.len(),
      whole: if f.whole < 0 && avoid { w.blocks.len() } else { f.whole },
    },
    up, m, inner,
  );
  let before = BREAK_KINDS[w.pick(P_BEFORE, BREAKS, 0)];
  let next = Walk { ...w, brk: stronger(w.brk, before) }.margin(m.top).settled(inner.top, barrier);
  let base = next.solid;
  return (next, Frame { ...boxed, edged: inner.top > 0.0 || barrier, base: base });
}

// `w` with a content that is not higher than its start `base`: negative
// margins give no negative height. `closed` tells that the last margins
// do not touch the bottom margin of the element.
function (own w: Walk) floored(base: f64, closed: bool): Walk {
  if closed {
    return if w.solid + w.pos + w.neg < base { Walk { ...w, solid: base, pos: 0.0, neg: 0.0 } } else { w };
  }
  return if w.solid < base { Walk { ...w, solid: base } } else { w };
}

// `w` at the bottom edge of the block of the frame `f`.
function (own w: Walk) block_bottom(f: Frame): Walk {
  if w.blocks.len() > f.first {
    let after = w.settled(f.solid, f.barrier).margin(f.bottom);
    return Walk { ...after, brk: stronger(after.brk, f.after) };
  }
  let fit = if f.height > 0.0 && f.edged {
    Walk { ...w, solid: f.base + f.height, pos: 0.0, neg: 0.0 }
  } else if f.height > 0.0 {
    w.settled(f.height, false)
  } else if f.edged {
    w.floored(f.base, f.solid > 0.0 || f.barrier)
  } else {
    w
  };
  let next = fit.settled(f.solid, f.barrier).margin(f.bottom);
  return Walk { ...next, brk: stronger(next.brk, f.after) };
}
```

## Blocks

```fern
<<blocks>>=
function break_of(k: i32): Break {
  return if k == 1 { Avoid } else if k == 2 { Page } else if k == 3 { LeftPage } else if k == 4 { RightPage } else { Anywhere };
}

function align_of(k: i32): Align {
  return if k == 1 { End } else if k == 2 { Left } else if k == 3 { Right } else if k == 4 { Center } else if k == 5 { Justify } else { Start };
}

function leading_of(f: Frame): Leading {
  return if f.lead == 1 { Times(f.lead_by) } else if f.lead == 2 { Pixels(f.lead_by) } else { Normal };
}

// `w` with a block of the kind `kind` for the runs from `from`. The
// block takes the space and the break that wait, and the marker.
function (own w: Walk) emitted(kind: Kind, node: i32, from: i32, picture: i32): Walk {
  let at = w.top().cont;
  w = w.styled_at(at);
  let c = w.stack[at];
  let inside = c.whole >= 0 && w.blocks.len() > c.whole;
  let b = Block {
    kind: kind,
    node: node,
    from: from,
    to: w.runs.len(),
    above: w.solid + w.pos + w.neg,
    left: c.left,
    right: c.right,
    indent: if c.indent_part { bound(c.indent * c.width / 100.0) } else { c.indent },
    align: align_of(c.align),
    leading: leading_of(c),
    before: break_of(if inside { stronger(w.brk, B_AVOID) } else { w.brk }),
    whole: c.whole >= 0,
    widows: c.widows,
    orphans: c.orphans,
    rtl: c.rtl,
    hyphens: if c.hyphens == 1 { Automatic } else if c.hyphens == 2 { Never } else { Manual },
    marker: w.marker,
    picture: picture,
    style: c.style,
  };
  return Walk { ...w, blocks: w.blocks.append(b), pos: 0.0, neg: 0.0, solid: 0.0, brk: 0, marker: "", marked: -1 };
}

// `w` with no open block of text. An open block with a run becomes a
// block. A space at its end goes.
function (own w: Walk) closed(): Walk {
  if !w.open {
    return w;
  }
  let from = w.first;
  let at = Walk { ...w, open: false, space: LineStart, word: false };
  if from == at.runs.len() {
    return at;
  }
  let node = at.stack[at.top().cont].node;
  return at.emitted(Text, node, from, -1);
}

// `w` with an open block of text.
function (own w: Walk) opened(): Walk {
  if w.open {
    return w;
  }
  return Walk { ...w, open: true, first: w.runs.len(), space: LineStart, word: false };
}
```

## Text

White space collapses as CSS Text tells in section 4.1. A space, a tab and a line feed are white space. A sequence of them is one space, and it goes at the start and at the end of a line. The sequence can be in more than one element: the space of `a <b> b</b>` is in the first text.

Thus a space is not written when the walk reads it. `SpaceWaits` tells that a space waits, and the next character that is not a space writes it first. The space has the style and the link of the text that had its first character. Thus a line under a link does not go under a space after the link.

```fern
<<text>>=
@inline
function is_space(c: u8): bool {
  return c == 32u8 || c == 10u8 || c == 9u8 || c == 13u8 || c == 12u8;
}

// The first place from `i` in `s` with white space, or the length.
function word_end(s: string, i: i32): i32 {
  let j = i;
  let n = s.len();
  while j < n && !is_space(s[j]) {
    j += 1;
  }
  return j;
}

// The text `s` with a capital at the start of each word. `word` tells
// that the text before `s` ends in a word.
function capitals(s: string, word: bool): string {
  let h = buf_new(s.len());
  let inside = word;
  let i = 0;
  while i < s.len() {
    let Some(pair) = utf8.decode_at(s, i) else {
      buf_push_range(h, s, i, s.len());
      break;
    };
    let c = pair.0 as char;
    let letter = c.is_alphanumeric() || pair.0 == 39;
    if letter && !inside {
      buf_push(h, utf8.encode(c.to_upper()));
    } else {
      buf_push_range(h, s, i, i + pair.1);
    }
    inside = letter;
    i += pair.1;
  }
  let out = buf_take(h);
  buf_free(h);
  return out;
}

// The text `s` with the letters that `text-transform` asks for.
function shaped(s: string, transform: i32, word: bool): string {
  if transform == 1 {
    return s.to_upper();
  }
  if transform == 2 {
    return s.to_lower();
  }
  return if transform == 3 { capitals(s, word) } else { s };
}

// Does `s` end in a letter or a digit?
function ends_word(s: string, before: bool): bool {
  if s.len() == 0 {
    return before;
  }
  let c = s[s.len() - 1];
  return c >= 128u8 || c >= 48u8 && c <= 57u8 || c >= 65u8 && c <= 90u8 || c >= 97u8 && c <= 122u8;
}

// `w` with a run for the bytes of the buffer from `start`, when it has
// some.
function (own w: Walk) run(start: i32, node: i32, picture: i32): Walk {
  let end = buf_len(w.h);
  if end == start {
    return w;
  }
  let at = w.stack.len() - 1;
  return Walk { ...w, runs: w.runs.append(Run { from: start, to: end, style: w.stack[at].style, node: node, link: w.stack[at].link, picture: picture }) };
}

// `w` with the space that waits at the end of the text. The space is of
// the text that had it: it goes to the run before when that run has the
// style and the link of that text, and else it is a run.
function (own w: Walk) joined(): Walk {
  let at = buf_len(w.h);
  buf_push_byte(w.h, 32);
  let last = w.runs.len() - 1;
  if last >= w.first && w.runs[last].picture < 0 && w.runs[last].style == w.gap_style && w.runs[last].link == w.gap_link {
    let r = w.runs[last];
    return Walk { ...w, runs: w.runs.with(last, Run { ...r, to: at + 1 }) };
  }
  return Walk { ...w, runs: w.runs.append(Run { from: at, to: at + 1, style: w.gap_style, node: w.gap_node, link: w.gap_link, picture: -1 }) };
}

// `w` with the space that waits.
function (own w: Walk) spaced(): Walk {
  if w.space != SpaceWaits {
    return w;
  }
  let at = w.joined();
  return Walk { ...at, space: AfterText };
}

// `w` with the bytes `s[from:to]` of the node `node`, and each sequence
// of white space as one space. A space of this text is in the run of
// this text.
function (own w: Walk) collapsed(s: string, from: i32, to: i32, node: i32): Walk {
  let h = w.h;
  let i = from;
  let start = -1;
  let space = w.space;
  while i < to {
    if is_space(s[i]) {
      space = if space == AfterText { OwnSpaceWaits } else { space };
      i += 1;
      continue;
    }
    if space == SpaceWaits {
      w = w.joined();
    }
    start = if start < 0 { buf_len(h) } else { start };
    if space == OwnSpaceWaits {
      buf_push_byte(h, 32);
    }
    let j = word_end(s, i).min(to);
    buf_push_range(h, s, i, j);
    space = AfterText;
    i = j;
  }
  let top = w.stack.len() - 1;
  if space == OwnSpaceWaits {
    w = Walk { ...w, space: SpaceWaits, gap_style: w.stack[top].style, gap_link: w.stack[top].link, gap_node: node };
  } else {
    w = Walk { ...w, space: space };
  }
  if start < 0 {
    return w;
  }
  return w.run(start, node, -1);
}

// `w` with the text `s` of the node `node`: each line feed stays, and
// the other white space collapses.
function (own w: Walk) lined(s: string, node: i32): Walk {
  let from = 0;
  for i in 0..s.len() {
    if s[i] == 10u8 {
      w = w.collapsed(s, from, i, node).line_break(node);
      from = i + 1;
    }
  }
  return w.collapsed(s, from, s.len(), node);
}

// `w` with the text `s` of the node `node` as it is.
function (own w: Walk) kept(s: string, node: i32): Walk {
  if s.len() == 0 {
    return w;
  }
  let at = w.spaced();
  let start = buf_len(at.h);
  buf_push(at.h, s);
  let next = Walk { ...at, space: if s[s.len() - 1] == 10u8 { LineStart } else { AfterText } };
  return next.run(start, node, -1);
}

// `w` with the line feed of a `br` element or of a text with
// `white-space: pre-line`. A space before it goes.
function (own w: Walk) line_break(n: i32): Walk {
  let at = w.opened().styled();
  let start = buf_len(at.h);
  buf_push_byte(at.h, 10);
  let next = Walk { ...at, space: LineStart, word: false };
  return next.run(start, n, -1);
}

// `w` with the text of the text node `n`.
function (own w: Walk) text(d: xml.Document, n: i32): Walk {
  let f = w.top();
  let keeps = f.white == WHITE_PRE || f.white == 3 || f.white == 5;
  if !keeps && (!w.open || w.in_ruby()) && d.is_blank(n) {
    return w;
  }
  let s = shaped(d.value(n), f.transform, w.word);
  let word = ends_word(s, w.word);
  let at = w.opened().styled();
  let next = if keeps { at.kept(s, n) } else if f.white == WHITE_PRE_LINE { at.lined(s, n) } else { at.collapsed(s, 0, s.len(), n) };
  return Walk { ...next, word: word };
}
```

## Elements

A list item takes its number from the frame of its list. `start` of an `ol` element gives the first number, and `value` of an `li` element gives the number of that item.

```fern
<<elements>>=
const ROMANS: string[] = ["m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"];

const ROMAN_VALUES: i32[] = [1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1];

// The number `n` in Roman numerals, from 1 to 3999.
function roman(n: i32): string {
  let out = "";
  let left = n;
  for k in 0..ROMANS.len() {
    while left >= ROMAN_VALUES[k] {
      out += ROMANS[k];
      left -= ROMAN_VALUES[k];
    }
  }
  return out;
}

const LATIN: string = "abcdefghijklmnopqrstuvwxyz";

const GREEK: string = "αβγδεζηθικλμνξοπρστυφχψω";

// The number `n` in the letters of `alphabet`, each of `size` bytes: a,
// b, and aa after z.
function letters(n: i32, alphabet: string, size: i32): string {
  let out = "";
  let left = n;
  let count = alphabet.len() / size;
  while left > 0 {
    let k = (left - 1) % count;
    out = slice_unchecked(alphabet, k * size, k * size + size).to_owned() + out;
    left = (left - 1) / count;
  }
  return out;
}

// The text of the number `n` from 1 in the list style `list` of letters
// or of Roman numerals.
function spelled(list: i32, n: i32): string {
  if list == 12 {
    return letters(n, GREEK, 2);
  }
  if list >= 10 && n > 3999 {
    return n.to_string();
  }
  let low = if list >= 10 { roman(n) } else { letters(n, LATIN, 1) };
  return if list == 6 || list == 8 || list == 10 { low } else { low.to_ascii_upper() };
}

// The text of the number `n` in the list style `list`, without its dot.
// A number that the style cannot write is a decimal number.
function numbered(list: i32, n: i32): string {
  if list == 5 && n >= 0 && n < 10 {
    return "0" + n.to_string();
  }
  return if list >= 6 && n >= 1 { spelled(list, n) } else { n.to_string() };
}

const BULLETS: string[] = ["•", "◦", "▪"];

// The marker of the item `n` of a list with the style `list`.
function marker_of(list: i32, n: i32): string {
  if list == 3 {
    return "";
  }
  if list < 3 {
    return BULLETS[list];
  }
  return numbered(list, n) + ".";
}

// The whole number of the attribute `name` of the element `n`.
function number_of(d: xml.Document, n: i32, name: string): Option[i32] {
  let Some(text) = d.attribute(n, name) else {
    return None;
  };
  let Some(l) = css.length(text.trim()) else {
    return None;
  };
  return if l.number > -1000000000.0 && l.number < 1000000000.0 { Some(l.number as i32) } else { None };
}

// `w` with a block with no text for a list item that has a marker and
// no block.
function (own w: Walk) bare(): Walk {
  if w.marker == "" {
    return Walk { ...w, marked: -1 };
  }
  let from = w.runs.len();
  let node = w.marked;
  return w.emitted(Text, node, from, -1);
}

// `w` with the marker of the list item `n` of the style `style`. The
// item takes the next number of its list, whose frame is at `list` in
// the stack.
function (own w: Walk) item(d: xml.Document, n: i32, style: i32, list: i32): Walk {
  let f = w.stack[list];
  let next = if f.counted { f.counter } else { number_of(d, f.node, "start").unwrap_or(1) };
  let number = number_of(d, n, "value").unwrap_or(next);
  let at = if w.marked >= 0 { w.bare() } else { w };
  return Walk { ...at, stack: at.stack.with(list, Frame { ...f, counter: number + 1, counted: true }), marker: marker_of(style, number), marked: n };
}

// The length of the attribute or of the property of a picture.
function (w: Walk) measure(d: xml.Document, n: i32, name: string, p: i32, em: f64, whole: f64): f64 {
  let styled = w.size(p, em, whole, -1.0);
  if styled >= 0.0 {
    return styled;
  }
  let Some(text) = d.attribute(n, name) else {
    return 0.0;
  };
  let Some(l) = css.length(text.trim()) else {
    return 0.0;
  };
  return w.pixels(l, em, whole).max(0.0);
}

// `w` with the top frame as the box of a rule, or of a picture that is
// a block. `m` has its margins. A rule has the edges of a block. A
// picture has the side that its `auto` margins put it at.
function (own w: Walk) boxed(m: Sides, rule: bool): Walk {
  let at = w.stack.len() - 1;
  let f = w.stack[at];
  let c = w.stack[f.cont];
  if rule {
    let box = w.placed(Frame { ...f, cont: at }, c, m, Sides { top: 0.0, right: 0.0, bottom: 0.0, left: 0.0 });
    return Walk { ...w, stack: w.stack.with(at, box) };
  }
  let align = if !w.is_auto(3, f.rtl) { 2 } else if w.is_auto(1, f.rtl) { 4 } else { 3 };
  return Walk { ...w, stack: w.stack.with(at, Frame { ...f, cont: at, left: c.left + m.left, right: c.right + m.right, align: align }) };
}

// U+FFFC, the character that is in the place of an object.
const OBJECT: string = "￼";

// `w` with the picture of the element `n`: a block, or a run in the open
// block.
function (own w: Walk) picture(d: xml.Document, n: i32, up: Frame, kind: Display): Walk {
  let c = w.stack[up.cont];
  let svg = d.has_local(n, "svg");
  let source = if svg { "" } else { d.attribute(n, "src").unwrap_or("") };
  let p = Picture { node: n, source: source, alt: d.attribute(n, "alt").unwrap_or(""), width: w.measure(d, n, "width", P_WIDTH, up.size, if w.vertical { 0.0 } else { c.width }), height: w.measure(d, n, "height", P_HEIGHT, up.size, if w.vertical { c.width } else { 0.0 }) };
  let k = w.pictures.len();
  let m = w.margins(up.rtl, up.size, c.width);
  let with = Walk { ...w, pictures: w.pictures.append(p) };
  if kind != Inline {
    let at = with.closed().margin(m.top).boxed(m, false);
    let from = at.runs.len();
    return at.emitted(Picture, n, from, k).margin(m.bottom);
  }
  let at = with.opened().styled().spaced();
  let start = buf_len(at.h);
  buf_push(at.h, OBJECT);
  let next = Walk { ...at, space: AfterText, word: false };
  return next.run(start, n, k);
}

// `w` with the rule of an `hr` element `n`.
function (own w: Walk) rule(n: i32, up: Frame): Walk {
  let c = w.stack[up.cont];
  let m = w.margins(up.rtl, up.size, c.width);
  let at = w.closed().margin(m.top).boxed(m, true);
  let from = at.runs.len();
  return at.emitted(Rule, n, from, -1).margin(m.bottom);
}

// An open `ruby` element, whose place in the stack is `depth`. The texts
// that its next `rt` elements are for start at `starts[next]` and at the
// places after it, and each one ends where the next one starts. `first`
// is the count of the places before the element.
struct Bases { depth: i32, first: i32, next: i32 }

// Is the element of the top frame a `ruby` element?
function (w: Walk) in_ruby(): bool {
  return w.bases.len() > 0 && w.bases[w.bases.len() - 1].depth == w.stack.len() - 1;
}

// `w` in the element `n` of the top frame, which can be a `ruby` element
// or an `rb` element.
function (own w: Walk) based_at(d: xml.Document, n: i32): Walk {
  let here = buf_len(w.h);
  if d.has_local(n, "ruby") {
    let count = w.starts.len();
    return Walk { ...w, bases: w.bases.append(Bases { depth: w.stack.len() - 1, first: count, next: count }), starts: w.starts.append(here) };
  }
  if w.bases.len() == 0 || !d.has_local(n, "rb") || w.starts[w.starts.len() - 1] == here {
    return w;
  }
  return Walk { ...w, starts: w.starts.append(here) };
}

// `text` with one space for each sequence of white space, and with no
// space at its ends.
function trimmed(text: string): string {
  let words: string[] = [];
  let i = 0;
  while i < text.len() {
    let j = if is_space(text[i]) { i } else { word_end(text, i) };
    if j > i {
      words = words.append(slice_unchecked(text, i, j).to_owned());
    }
    i = j.max(i + 1);
  }
  return words.join(" ");
}

// `w` with the text of the `rt` element `n`.
function (own w: Walk) noted(d: xml.Document, n: i32, transform: i32): Walk {
  let last = w.bases.len() - 1;
  let b = w.bases[last];
  let here = buf_len(w.h);
  let from = w.starts[b.next];
  if b.next + 1 == w.starts.len() {
    w = Walk { ...w, starts: w.starts.append(here) };
  }
  let to = w.starts[b.next + 1];
  let line = if w.open && w.runs.len() > w.first { w.runs[w.first].from } else { here };
  let at = Walk { ...w, bases: w.bases.with(last, Bases { ...b, next: b.next + 1 }) }.styled();
  let text = trimmed(shaped(d.text(n), transform, false));
  let r = Ruby { from: from.max(line).min(to), to: to, text: text, style: at.top().style, node: n, mark: false };
  return if text == "" { at } else { Walk { ...at, rubies: at.rubies.append(r) } };
}

// The bytes `from` to `to` of `text` with no space at the ends, and with
// no text before a line feed.
function inner_of(text: string, from: i32, to: i32): (i32, i32) {
  let a = from;
  let z = to;
  while z > a && is_space(text[z - 1]) {
    z -= 1;
  }
  for i in a..z {
    if text[i] == 10u8 {
      a = i + 1;
    }
  }
  while a < z && is_space(text[a]) {
    a += 1;
  }
  return (a, z);
}

// The texts `all` with their bytes in `text`. A text for no byte goes
// after the text before it when nothing is between them.
function rubies_of(text: string, all: Ruby[]): Ruby[] {
  let out: Ruby[] = [];
  let parts: string[] = [];
  let end = 0;
  for r in all {
    let (from, to) = inner_of(text, r.from.max(end), r.to.max(end));
    if from < to {
      out = with_parts(out, parts).append(Ruby { ...r, from: from, to: to });
      parts = [r.text];
    } else if r.from <= end {
      parts = parts.append(r.text);
    }
    end = end.max(r.to);
  }
  return with_parts(out, parts);
}

// `out` whose last ruby has the texts `parts`.
function with_parts(own out: Ruby[], parts: string[]): Ruby[] {
  let last = out.len() - 1;
  return if last < 0 || parts.len() < 2 { out } else { out.with(last, Ruby { ...out[last], text: parts.join(" ") }) };
}

// Is the code point `c` in one of the ranges `all`, which are pairs of a
// first and a last code point in their order?
function is_in(all: i32[], c: i32): bool {
  let lo = 0;
  let hi = all.len() / 2;
  while lo < hi {
    let mid = lo + (hi - lo) / 2;
    if all[2 * mid + 1] < c {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return 2 * lo < all.len() && all[2 * lo] <= c;
}

// The punctuation that takes an emphasis mark, as CSS Text Decoration
// Level 3 tells.
const MARKED_SIGNS: string = "#%‰‱٪؉؊&⁊@§¶⁋⁂＃％＆＠﹟﹠﹪﹫";

// The characters that take no emphasis mark: a space, a control character
// and a sign of punctuation.
struct Unmarked { spaces: i32[], controls: i32[], formats: i32[], signs: i32[] }

function ranges(name: string): i32[] {
  return unicode.property_ranges(name).unwrap_or([]);
}

function (u: Unmarked) has(text: string, from: i32, to: i32): bool {
  let c = utf8.decode_at(text, from).unwrap_or((32, 1)).0;
  if is_in(u.spaces, c) || is_in(u.controls, c) || is_in(u.formats, c) {
    return true;
  }
  return is_in(u.signs, c) && !MARKED_SIGNS.contains(slice_unchecked(text, from, to));
}

// The style of the marks of the text with the style `s`.
function style_of_mark(s: Inline): Inline {
  return Inline { ...s, size: s.size / 2.0, color: s.mark_color, underline: false, strike: false, shift: 0, spacing: 0.0, across: false, mark: "" };
}

// The styles `styles` with the style of the marks of each one that has
// marks. The second list has the place of that style for each style of
// `styles`, or -1.
function styles_with_marks(own styles: Inline[]): (Inline[], i32[]) {
  let small: i32[] = [];
  for k in 0..styles.len() {
    let s = styles[k];
    if s.mark == "" || s.across {
      small = small.append(-1);
    } else {
      small = small.append(styles.len());
      styles = styles.append(style_of_mark(s));
    }
  }
  return (styles, small);
}

// `out` with a ruby for each character of the bytes `from` to `to` of the
// run `r` that takes the mark `mark` with the style `style`.
function marked(own out: Ruby[], none: Unmarked, text: string, r: Run, from: i32, to: i32, mark: string, style: i32): Ruby[] {
  let i = from;
  while i < to {
    let end = unicode.grapheme_end(text, i).unwrap_or(i + 1).min(to);
    if !none.has(text, i, end) {
      out = out.append(Ruby { from: i, to: end, text: mark, style: style, node: r.node, mark: true });
    }
    i = end;
  }
  return out;
}

// The rubies `rubies` of a flow with a ruby for each character that has an
// emphasis mark. `small[k]` is the style of the marks of the style `k`, or
// -1. A character with the text of an `rt` element at its side has no
// mark.
function with_marks(text: string, runs: Run[], styles: Inline[], small: i32[], own rubies: Ruby[]): Ruby[] {
  if styles.len() == small.len() {
    return rubies;
  }
  let none = Unmarked { spaces: ranges("Z"), controls: ranges("Cc"), formats: ranges("Cf"), signs: ranges("P") };
  let out: Ruby[] = [];
  let j = 0;
  let i = 0;
  for r in runs {
    while i < r.to {
      let to = if j < rubies.len() { rubies[j].from.max(i).min(r.to) } else { r.to };
      if r.picture < 0 && small[r.style] >= 0 {
        out = marked(out, none, text, r, i, to, styles[r.style].mark, small[r.style]);
      }
      i = to;
      if i < r.to {
        out = out.append(rubies[j]);
        i = rubies[j].to;
        j += 1;
      }
    }
  }
  return out;
}

const XML_SPACE: string = "http://www.w3.org/XML/1998/namespace";

// `w` and the frame `f` of the element `n` with what its attributes
// give: the language, the link and the id.
function (own w: Walk) attributed(d: xml.Document, n: i32, own f: Frame): (Walk, Frame) {
  if d.attribute_count(n) == 0 {
    return (w, f);
  }
  let lang = d.attribute_in(n, XML_SPACE, "lang").unwrap_or(d.attribute(n, "lang").unwrap_or(f.lang));
  if lang != f.lang {
    f = Frame { ...f, lang: lang, style: -1 };
  }
  let at = w;
  if let Some(id) = d.attribute(n, "id") {
    at = Walk { ...at, ids: at.ids.append(id), places: at.places.append(at.blocks.len()) };
  }
  if !d.has_local(n, "a") {
    return (at, f);
  }
  let Some(href) = d.attribute(n, "href") else {
    return (at, f);
  };
  let link = at.links.len();
  return (Walk { ...at, links: at.links.append(href) }, Frame { ...f, link: link });
}

// 1 for a line break, 2 for a picture, 3 for a rule and 4 for an `rt`
// element: the elements that the module gives no children of. 0 for each
// other element.
function replaced(d: xml.Document, n: i32): i32 {
  let name = d.local(n);
  if name.len() != 2 && name.len() != 3 {
    return 0;
  }
  if name == "br" {
    return 1;
  }
  return if name == "img" || name == "svg" { 2 } else if name == "hr" { 3 } else if name == "rt" { 4 } else { 0 };
}

// `w` with the box of the element `n` that has no children in the flow:
// a line break, a picture, a rule or the text of a `ruby` element.
function (own w: Walk) atom(d: xml.Document, n: i32, what: i32, f: Frame, kind: Display): Walk {
  if what == 1 {
    return w.line_break(n);
  }
  if what == 2 {
    return w.picture(d, n, f, kind);
  }
  if what == 4 {
    return w.noted(d, n, f.transform);
  }
  return w.rule(n, f);
}

// `w` at the start of the element `n`, and true when the walk goes to
// its children. The element then has a frame on the stack.
function (own w: Walk) entered(d: xml.Document, st: css.Styles, n: i32): (Walk, bool) {
  let k = st.place_after(n, w.at);
  let read = w.read(st, k);
  let kind = read.display();
  if kind == NoBox {
    return (read, false);
  }
  let level = kind != Inline && kind != Contents;
  let ready = if level { read.closed() } else { read };
  let up = ready.top();
  let own_frame = ready.inherited(up, n, bound(st.size_at(k)));
  let (at, f) = ready.attributed(d, n, own_frame);
  let name = replaced(d, n);
  let what = if name == 4 && at.bases.len() == 0 { 0 } else { name };
  if what != 0 {
    let with = Walk { ...at, stack: at.stack.append(f) };
    let pushed = with.atom(d, n, what, f, kind);
    let depth = pushed.stack.len() - 1;
    return (Walk { ...pushed, stack: pushed.stack.truncate(depth), based: pushed.based.min(depth) }, false);
  }
  if !level {
    return (Walk { ...at, stack: at.stack.append(f) }.based_at(d, n), true);
  }
  let style = f.list;
  let (edged, boxed) = at.block_top(f, kind);
  let listed = if kind == ListItem { edged.item(d, n, style, up.cont) } else { edged };
  let based = listed.based + (if boxed.edged { 1 } else { 0 });
  return (Walk { ...listed, stack: listed.stack.append(boxed), based: based }, true);
}

// `w` at the end of the element of the top frame.
function (own w: Walk) left(): Walk {
  let depth = w.stack.len() - 1;
  if w.in_ruby() {
    let last = w.bases.len() - 1;
    w = Walk { ...w, starts: w.starts.truncate(w.bases[last].first), bases: w.bases.truncate(last) };
  }
  if !w.stack[depth].block {
    return Walk { ...w, stack: w.stack.truncate(depth), based: w.based.min(depth) };
  }
  let done = w.closed();
  let bare = if done.stack[depth].item && done.marked == done.stack[depth].node { done.bare() } else { done };
  let f = bare.stack[depth];
  let popped = Walk { ...bare, stack: bare.stack.truncate(depth), based: bare.based.min(depth) };
  return popped.block_bottom(f);
}
```

## The flow

The walk does not call itself. `path` has the open elements, and the walk goes to the next child of the last one, or it closes it.

```fern
<<the flow>>=
// `w` at the node `n`, and true when the walk goes to its children.
function (own w: Walk) visited(d: xml.Document, st: css.Styles, n: i32): (Walk, bool) {
  return match d.kind(n) {
    xml.Element => w.entered(d, st, n),
    xml.Text => (w.text(d, n), false),
    xml.CData => (w.text(d, n), false),
    _ => (w, false),
  };
}

// `w` after the nodes below the node `root`.
function (own w: Walk) walked(d: xml.Document, st: css.Styles, root: i32): Walk {
  let path: i32[] = [root];
  let here = d.first(root);
  while path.len() > 0 {
    let parent = path[path.len() - 1];
    let Some(n) = here else {
      path = path.truncate(path.len() - 1);
      if path.len() > 0 {
        w = w.left();
        here = d.next(path[path.len() - 1], parent);
      }
      continue;
    };
    let (next, down) = w.visited(d, st, n);
    w = next;
    if down {
      path = path.append(n);
      here = d.first(n);
    } else {
      here = d.next(parent, n);
    }
  }
  return w;
}

// `w` in which `vertical` tells if the document asks for vertical lines.
// Its `body` element tells it, or its root element.
function (own w: Walk) turned(d: xml.Document, st: css.Styles): Walk {
  let mode = "";
  for n in [d.root()].concat(d.elements(d.root())) {
    if n == d.root() || d.has_local(n, "body") {
      let k = st.place_after(n, w.at);
      w = w.read(st, k);
      mode = if w.has(P_WRITING) { w.given(P_WRITING) } else { mode };
    }
  }
  return Walk { ...w, at: -1, vertical: mode.starts_with("vertical-") || mode == "tb-rl" || mode == "tb" };
}

// The flow of the document `d` with the style `styles` of its elements.
pub function flow(d: xml.Document, styles: css.Styles, o: Options): Flow {
  let vals: i32[] = [];
  for _ in 0..NAMES.len() {
    vals = vals.append(ABSENT);
  }
  let texts = styles.texts();
  let lengths: bool[] = [];
  let lens: css.Length[] = [];
  let colored: u8[] = [];
  let colors: css.Color[] = [];
  for text in texts {
    let l = css.length(text);
    lengths = lengths.append(l.is_some());
    lens = lens.append(l.unwrap_or(css.Length { number: 0.0, unit: css.Px }));
    colored = colored.append(0u8);
    colors = colors.append(css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 });
  }
  let none: i32[] = [];
  let blocks: Block[] = [];
  let runs: Run[] = [];
  let inlines: Inline[] = [];
  let pictures: Picture[] = [];
  let bases: Bases[] = [];
  let rubies: Ruby[] = [];
  let names: string[] = [];
  let start = Walk {
    keys: keys(styles.names()),
    texts: texts,
    lengths: lengths,
    lens: lens,
    colored: colored,
    colors: colors,
    at: -1,
    vals: vals,
    touched: none,
    root: styles.root,
    media: css.screen(styles.media.width, styles.media.height),
    vertical: false,
    slots: none,
    stack: [],
    h: buf_new(d.text.len()),
    blocks: blocks,
    runs: runs,
    inlines: inlines,
    pictures: pictures,
    bases: bases,
    starts: none,
    rubies: rubies,
    links: names,
    ids: names,
    places: none,
    open: false,
    first: 0,
    space: LineStart,
    word: false,
    gap_style: -1,
    gap_link: -1,
    gap_node: -1,
    pos: 0.0,
    neg: 0.0,
    solid: 0.0,
    based: 0,
    brk: 0,
    marker: "",
    marked: -1,
  };
  if o.height > 0.0 {
    start = start.turned(d, styles);
  }
  let width = if start.vertical { o.height } else { o.width };
  let w = Walk { ...start, stack: [root_frame(if width > 0.0 { bound(width) } else { 0.0 }, o.language)] }.walked(d, styles, d.top()).closed();
  let text = buf_take(w.h);
  buf_free(w.h);
  let (styles_of, small) = styles_with_marks(w.inlines);
  let noted = with_marks(text, w.runs, styles_of, small, rubies_of(text, w.rubies));
  return Flow { text: text, blocks: w.blocks, runs: w.runs, styles: styles_of, pictures: w.pictures, rubies: noted, links: w.links, ids: w.ids, places: w.places, below: w.solid + w.pos + w.neg, vertical: w.vertical };
}
```
