# Style sheets

This module reads a CSS style sheet. It gives the rules of the style sheet, their declarations and their selectors, and it tells if a selector matches an element of an `xml.Document`. It decides media queries and the conditions of `@supports` rules, and it gives the declarations of an element in the order of the cascade. It reads the lengths and the colours of a value, and it gives the longhand declarations of a shorthand property. It also gives the style of each element of a document: the values of the cascade, with the values that an element takes from its parent.

## Model

`parse(text)` reads the text of a style sheet and gives a `Stylesheet`. `parse_bytes(bytes)` reads the bytes of a file: it finds the encoding of the bytes and it decodes them. `parse_declarations(text)` reads the value of a `style` attribute.

A rule of a style sheet is a number, and so is a selector. The methods of the style sheet read a rule or a selector. `rules()` gives the rules at the top of the style sheet. `rules_in(r)` gives the rules in the block of a `@media` rule or of a `@supports` rule.

A style rule has a list of selectors and a list of declarations. `selectors(r)` gives the selectors, and `declarations(r)` gives the declarations in the order of the style sheet. A `Declaration` has the name of a property in lower case, the text of the value, and `important`. A value is the text between the colon and the end of the declaration. It has no white space and no comment at its two ends, and it does not have `!important`.

`matches(sel, d, path)` tells if the selector `sel` matches an element of the XML document `d`. `path` has the elements from the element of the document down to the element: the document has no pointer from an element to its parent. `specificity(sel)` gives the specificity of a selector as one number, thus a program can sort the declarations that match an element. `pseudo_element(sel)` gives the pseudo-element of a selector, for example `before`.

`media_matches(queries, m)` tells if a list of media queries is true for the `Media` value `m`. `screen(width, height)` gives the media of a screen, and a program changes its fields for a different device. `set(name, value)` gives a value to a feature whose value is a word, for example `prefers-color-scheme`. `supports(condition, can)` tells if the condition of an `@supports` rule is true. The module does not know the properties that a program can show, thus the program gives the function `can(name, value)`.

`active(m, can)` gives the rules of a style sheet that apply for a media: the rules at the top, and the rules in the blocks of the `@media` rules and the `@supports` rules whose conditions are true. `import_media(r)` gives the media queries of an `@import` rule.

A `Styler` has the style sheets of a document. `styler(m)` makes one for a media, and `add(sheet, origin)` adds a style sheet of the program, of the user or of the author.

`declarations(d, path, inline)` gives the declarations that apply to an element, in the order of the cascade: the origin and `!important`, then the specificity, then the order of the rules. A declaration wins over each declaration before it in the list. Thus a program applies the list from its start to its end, and it does not compare the declarations. `inline` is the value of the `style` attribute of the element. `pseudo_declarations(d, path, pseudo)` gives the declarations of a pseudo-element.

`parts(value)` gives the component values of a value: `1px solid rgb(1, 2, 3)` has three parts. `length(text)` reads a length, a percentage or a number, and `pixels` gives the CSS pixels of a `Length` for a font size and a media. `color(text)` reads a colour and gives its red, green, blue and alpha.

`expand(declaration)` gives the longhand declarations of a shorthand property: `margin: 1px 2px` becomes four declarations. A program expands each declaration of the cascade in its order, and then it reads only longhand properties.

`style(d)` does that work for a whole document. It makes one pass through the elements, and it gives a `Styles` value. `value(node, name)` gives the value of a longhand property for an element, and `properties(node)` gives each property that has a value. An inherited property has the value of the parent when the element has no declaration for it, and `inherits(name)` tells which properties those are. `font_size(node)` gives the font size of an element in CSS pixels, and `pixels(node, name, whole)` gives the CSS pixels of a property whose value is a length.

A program that reads many properties of each element can read the entries of the style. An element has one entry for each property that it has a declaration for. `place_after(node, before)` gives the place of an element, and `entries(place)` gives its entries. `entry_name(i)` is a place in `names()`, and `entry_text(i)` is a place in `texts()`. `size_at(place)` gives the font size. The program must give an inherited property of an element with no entry for it the value of the parent.

The style sheet keeps its text and three arrays of numbers. A rule, a declaration and a part of a selector are not objects in the heap: each is some words of an array, and each name is a range of the text.

## Contracts

- A style sheet from another program is not trusted. No style sheet makes the module read outside an array, call itself without a limit, or loop without an end.
- The module follows CSS Syntax Module Level 3. Each text is a style sheet: the module does not give an error. It drops a rule or a declaration that is not correct, as the specification tells, and it reads the rules that follow.
- The module does not read a style rule in the block of a style rule. Such a rule and the declarations before its `;` are dropped, as Level 3 tells.
- A declaration whose value has a string that a line end stops, or a URL that is not correct, is dropped.
- The module reads the selectors of Selectors Level 3. These are type selectors and `*` with a namespace prefix, `#id`, `.class`, and the attribute selectors with the flags `i` and `s`. These are also the four combinators, the structural pseudo-classes, `:not()`, `:lang()`, `:link` and `:any-link`. `:not()` takes a list of compound selectors without `:not()` in them.
- The pseudo-classes of the state of a user interface are correct selectors that match no element: `:visited`, `:hover`, `:active`, `:focus`, `:target`, `:enabled`, `:disabled` and `:checked`.
- The pseudo-elements are `::before`, `::after`, `::first-line` and `::first-letter`, also with one colon. `matches` does not look at the pseudo-element of a selector.
- A style rule with a selector that is not correct is dropped. A selector with a pseudo-class or a pseudo-element that the module does not know is not correct. A selector with more than `COMPOUNDS` compound selectors is not correct.
- The names of elements and of attributes compare as bytes, as XML and XHTML need. The names of pseudo-classes, of properties and of at-rules compare without the case of the ASCII letters.
- An `@namespace` rule gives a prefix to the selectors after it. A type selector without a prefix matches the elements of the default namespace. When the style sheet declares no default namespace, it matches the elements of each namespace.
- An `@import` rule is a rule only before each other rule, and an `@namespace` rule only before each rule that is not `@import`. `@charset` is not a rule. The module does not open the file of an `@import` rule.
- `rules` and `rules_in` give the rules in the blocks of `@media` and `@supports` rules, and they do not decide if their conditions are true. `active` does. The declarations of `@font-face` and `@page` rules are declarations as those of a style rule. The block of a different at-rule is not read.
- `font_face` reads five descriptors of an `@font-face` rule. It does not read `font-stretch`, `font-display` and the descriptors of font features. The `tech()` hint of a source is not in the result.
- In the argument of `:nth-child()` and the three pseudo-classes like it, a comment is white space.
- A backslash before a line end is not an escape. A value keeps the line end after such a backslash, also at the end of the value. The value thus reads again as it is before other text, such as `!important`.
- A media query follows Media Queries Level 4. It has the media types, `not` and `only`, and the conditions with `not`, `and` and `or`. A feature has a value or a range, such as `(400px <= width < 50em)`. A query that is not correct is false, and the other queries of its list keep their values.
- The features with a range are `width`, `height`, `device-width`, `device-height`, `aspect-ratio`, `device-aspect-ratio`, `color`, `color-index`, `monochrome` and `resolution`. `orientation` comes from the width and the height. Each other feature is a feature of `Media.keywords`. The value of a feature that the media does not have is not known, and so is the value of `calc()`.
- A length of a media query is in `px`, `cm`, `mm`, `q`, `in`, `pt`, `pc`, `em`, `rem`, `ex`, `ch`, `vw`, `vh`, `vmin` or `vmax`. `ex` and `ch` are one half of `Media.em`. A resolution is in `dppx`, `x`, `dpi` or `dpcm`.
- A part of a condition that the module cannot read has a value that is not known, as the specifications tell. `not` of such a value is not known, and a condition whose value is not known is not true. A part that is deeper than `NESTING` pairs of parentheses is such a part.
- `supports` reads `not`, `and`, `or`, a declaration in parentheses, and `selector()`. `selector()` is true for one selector that the module can read.
- The cascade is that of CSS Cascading and Inheritance Level 3 without animations. The declarations of the program are first, then those of the user, then those of the author. The `!important` declarations of the author are next, then those of the user, then those of the program. The `style` attribute is after the rules of the author. For one origin, a larger specificity is later, and for one specificity, a later rule is later. A rule that has more than one selector that matches has the largest specificity of those selectors.
- `declarations` gives each declaration that applies, and it does not expand a shorthand. A program that applies the list in its order gets the correct value of each property.
- `style` gives the value that wins the cascade for each longhand property, with the shorthand properties of `expand`. `inherit`, `initial` and `unset` are those of CSS Cascading and Inheritance Level 4. `revert` gives the value of the origin before the origin of the declaration. `revert-layer` is `revert`, because the module has no layers.
- `value` gives `None` for a property with no value. The element then has the initial value of the property. The module does not know the initial values.
- The inherited properties are those of CSS 2.1 and of the text, font and writing-mode modules, with the `-epub-` names of EPUB 3. A custom property is inherited. The module does not replace `var()`.
- A font size is in CSS pixels. `medium` is 16 pixels, and `larger` and `smaller` change the size of the parent by the factor 1.2. A declaration of `font-size` whose value is not a font size is ignored, as CSS tells. A font size with a function gives the size of the parent.
- A length in `em`, `rem`, `ex` or `ch` of an inherited property is in CSS pixels in the style, also in a function. A percentage of `line-height` is too. An element then takes the computed value from its parent. A custom property keeps its text.
- A property that is not inherited keeps the text of its value, and `pixels` gives its CSS pixels with the font size of the element. With `inherit`, the element gets the value of the parent with its lengths in CSS pixels.
- A style has no pseudo-element. `pseudo_declarations` gives the declarations of a pseudo-element.
- The time of `style` is the time of `declarations` for each element. The count of the longhand declarations is in the place of the count of the declarations. The memory of a style is in proportion to the count of the longhand declarations that apply to the elements. An inherited value has no copy for each element.
- The time of `value` is in proportion to the count of the properties that the element has a declaration for. For an inherited property, the count of the inherited properties of the elements above adds to it.
- `length` reads one number with one of the units of a media query, with `%` or with no unit. An absolute unit becomes CSS pixels: an inch is 96 pixels. `calc()` and the other functions are not lengths.
- `color` reads the 148 names of CSS Color Level 4 and `transparent`, without the case of the ASCII letters. It reads `#` with 3, 4, 6 or 8 hexadecimal digits. It reads `rgb()`, `rgba()`, `hsl()` and `hsla()` with commas or with spaces and `/`. `currentcolor`, a system colour and each other function are not colours.
- `color` is not a validator. It takes a mix of numbers and percentages, and `none`, in each form of a function. A channel outside its range becomes the nearest value of the range, and a channel rounds to the nearest byte.
- The shorthand properties of `expand` are `margin`, `padding`, `border`, the border of one side, `border-width`, `border-style`, `border-color`, `font`, `list-style`, `background` and `text-emphasis`. They follow CSS 2.1, and `font` also takes `font-stretch`. `-epub-text-emphasis` and `-webkit-text-emphasis` give the declarations of `text-emphasis`. A longhand that the value does not give gets its initial value.
- `expand` gives an empty list for a shorthand whose value is not correct, because CSS ignores such a declaration. It does not examine the family of a `font` value or the image of a value.
- Three values of a shorthand stay as they are: a value with `var()`, a system font such as `caption`, and a `background` value with a size or with more than one layer. One of `inherit`, `initial`, `unset` and `revert` goes to each longhand.
- `length` and `color` read a text with no comment and no escape from its bytes, and each other text from its tokens. The two give the same value.
- The time of `parts`, of `length`, of `color` and of `expand` is in proportion to the size of the value.
- A styler does not open the file of an `@import` rule. A program adds the style sheet of the file before the style sheet that imports it.
- The time of `media_matches` and of `supports` is in proportion to the size of the text times `NESTING` at the most. The time of `add` is in proportion to the size of the style sheet.
- The time of `declarations` is in proportion to the count of the selectors that the styler tries, times the time of a match. The count of the declarations in the result adds to it. The styler tries the selectors whose key the element has. In the worst case, these are all the selectors of the styler.
- `parse_bytes` reads UTF-8, UTF-16 with a byte order mark, and each encoding of `std/encoding` that an `@charset` rule at the start of the bytes names. Bytes that are not correct in the encoding become U+FFFD.
- The time of `parse` is in proportion to the size of the text. The time of `matches` is in proportion to the size of the selector times the size of the path. The size of the path is the depth of the element plus the count of the children of each element of the path.

## Speed

The table has megabytes each second on one x86-64 host on 2026-12-28: the least time of 12 runs of a parse of a style sheet in memory, with `-O`. Each style sheet has 5 to 11 megabytes. `scripts/bench-css` makes the four style sheets and gives the three rows.

| Parser | Components | Selectors | Media rules | Minified |
| --- | --- | --- | --- | --- |
| `std/css`: rules, declarations, selectors | 194 | 127 | 179 | 184 |
| cssparser 0.33: tokens | 162 | 132 | 144 | 161 |
| lightningcss 1.0.0-alpha.72: rules, selectors, values | 31 | 45 | 27 | 28 |

cssparser is the tokenizer of Servo. Its row is a pass through the tokens, and it makes no rule. lightningcss also reads the value of each declaration, which `std/css` does not.

`scripts/bench-css` also makes a book: a style sheet of 1500 rules and a document of 400 sections with 13921 elements. The second table has milliseconds for the book on the same host: the least time of 12 runs.

| Program | Milliseconds | Work |
| --- | --- | --- |
| `std/css` with `std/xml`: `declarations` | 80 | reads the two texts, makes the index, and gives each element its declarations |
| `std/css` with `std/xml`: `style` | 69 | reads the two texts, makes the index, and gives each element its style |
| css-inline 1.0.3 | 113 | reads the two texts, gives each element the declarations of its rules, and writes the document |

The three rows are not the same work. css-inline reads the document as HTML, and it writes the document with a `style` attribute on each element. `declarations` gives 984693 declarations in 76 of its 80 milliseconds. `style` expands the shorthand properties and gives each element the values of its parent in 66 of its 69 milliseconds. The match of the selectors is the largest part of each time.

`scripts/bench-css` also makes three files of 4000 colours each. The third table has nanoseconds for one colour on the same host: the least time of 12 passes through a file.

| Parser | Names | Hexadecimal | `rgb()` and `hsl()` |
| --- | --- | --- | --- |
| `std/css`: `color` | 35 | 19 | 132 |
| csscolorparser 0.7.2 | 54 | 19 | 140 |
| cssparser-color 0.1.0 | 64 | 68 | 225 |

Each parser reads each of the 12000 lines as a colour. `color` reads a plain colour from its bytes, and it reads a colour with a comment or an escape from its tokens.

## Executable example

```fern test name=std-css-example
import "std/css";
import "std/result";
import "std/xml";

function main(): i32 {
  let sheet = css.parse("@namespace epub 'http://www.idpf.org/2007/ops'; p.note > em, h1 { color: #333; margin: 0 !important }");
  let rules = sheet.rules();
  if (rules.len() != 2 || sheet.kind(rules[1]) != css.Style) {
    return 1;
  }
  let found = sheet.declarations(rules[1]);
  if (found.len() != 2 || found[0].name != "color" || found[0].value != "#333" || !found[1].important) {
    return 2;
  }
  let Ok(d) = xml.parse("<body><p class='note'>a <em>b</em></p></body>") else {
    return 3;
  };
  let p = d.elements(d.root())[0];
  let em = d.elements(p)[0];
  let sels = sheet.selectors(rules[1]);
  // `p.note > em` has one class and two types.
  if (!sheet.matches(sels[0], d, [d.root(), p, em]) || sheet.specificity(sels[0]) != 1026) {
    return 4;
  }
  return if (sheet.matches(sels[1], d, [d.root(), p, em])) { 5 } else { 0 };
}
```

The second example gives the declarations of an element. The style sheet of the program comes first in the list, and the `!important` declaration of the author comes last.

```fern test name=std-css-cascade-example
import "std/css";
import "std/result";
import "std/xml";

function main(): i32 {
  let media = css.screen(1024.0, 768.0);
  if (!css.media_matches("screen and (min-width: 40em)", media) || css.media_matches("print, (width < 600px)", media)) {
    return 1;
  }
  let program = css.parse("p { margin: 1em 0 } em { font-style: italic }");
  let book = css.parse("p.note { margin: 0; color: gray !important } @media (max-width: 600px) { p { margin: 2px } }");
  let st = css.styler(media).add(program, css.Agent).add(book, css.Author);
  let Ok(d) = xml.parse("<body><p class='note' style='color: red'>a</p></body>") else {
    return 2;
  };
  let p = d.elements(d.root())[0];
  let found = st.declarations(d, [d.root(), p], d.attribute(p, "style").unwrap_or(""));
  let text = "";
  for decl in found {
    text += decl.name + ": " + decl.value + "; ";
  }
  return if (text == "margin: 1em 0; margin: 0; color: red; color: gray; ") { 0 } else { 3 };
}
```

The third example reads the values of the cascade for an element.

```fern test name=std-css-values-example
import "std/css";
import "std/option";

function main(): i32 {
  let media = css.screen(1024.0, 768.0);
  let width = 0.0;
  let ink = css.Color { r: 0u8, g: 0u8, b: 0u8, a: 255u8 };
  for d in css.parse_declarations("border: 0.25em solid #369; border-left-color: rgb(100% 0% 0% / 50%)") {
    for long in css.expand(d) {
      if let Some(l) = css.length(long.value) {
        width = if (long.name == "border-left-width") { l.pixels(16.0, 16.0, 0.0, media) } else { width };
      }
      if (long.name == "border-left-color") {
        ink = css.color(long.value).unwrap_or(ink);
      }
    }
  }
  if (width != 4.0) {
    return 1;
  }
  return if (ink.r == 255u8 && ink.g == 0u8 && ink.b == 0u8 && ink.a == 128u8) { 0 } else { 2 };
}
```

The fourth example gives each element of a document its style.

```fern test name=std-css-style-example
import "std/css";
import "std/option";
import "std/result";
import "std/xml";

function main(): i32 {
  let sheet = css.parse("body { font: 20px serif; color: navy } p { margin: 1em 0; text-indent: 1.5em } em { font-size: 150%; color: inherit }");
  let Ok(d) = xml.parse("<body><p>One <em>two</em></p></body>") else {
    return 1;
  };
  let style = css.styler(css.screen(1024.0, 768.0)).add(sheet, css.Author).style(d);
  let Some(p) = d.first(d.root()) else {
    return 2;
  };
  let Some(em) = d.child(p, "em") else {
    return 3;
  };
  if (style.pixels(p, "margin-top", 0.0) != Some(20.0) || style.font_size(em) != 30.0) {
    return 4;
  }
  if (style.value(em, "text-indent") != Some("30px") || style.value(em, "margin-top").is_some()) {
    return 5;
  }
  return if (style.value(em, "color") == Some("navy") && style.value(em, "font-family") == Some("serif")) { 0 } else { 6 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads CSS style sheets.
import "core/cmp";
import "core/map";
import "std/builder";
import "std/encoding";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/number_parse";
import "std/option";
import "std/result";
import "std/string";
import "std/utf8";
import "std/xml";

<<tapes>>

<<byte tables>>

<<bytes>>

<<tokens>>

<<blocks>>

<<text>>

<<state>>

<<names of a selector>>

<<attribute selectors>>

<<pseudo-classes>>

<<selectors>>

<<declarations>>

<<rules>>

<<api>>

<<the tree of an element>>

<<matching>>

<<media>>

<<media features>>

<<conditions>>

<<the rules that apply>>

<<the cascade>>

<<values>>

<<shorthands>>

<<computed styles>>

<<encodings>>
```

### Tapes

A style sheet has three tapes. A word of a tape is a `u64` that holds two numbers of 32 bits.

A rule has four words on the tape of the rules:

| Word | Low number | High number |
| --- | --- | --- |
| 0 | the kind | the rule after this rule and the rules in its block |
| 1 | the start of the prelude | the end of the prelude |
| 2 | the first declaration | the declaration after the last one |
| 3 | the first selector, or the start of the name of an at-rule | the selector after the last one, or the end of the name |

A declaration has three words: the range of its name, the range of its value, and its flags.

A selector has three words and then two words for each of its parts. The three words have the specificity and the word after the selector, the range of the text of the selector, and the pseudo-element. The compound selectors are in the order from the right to the left, because a match starts at the element. A combinator is a part between two compound selectors.

```fern
<<tapes>>=
// A word of a tape: two numbers of 32 bits.
@inline
function pair(low: i32, high: i32): u64 {
  (low as u32) as u64 | (high as u32) as u64 << 32 as u64
}

@inline
function low(w: u64): i32 {
  (w & 0xFFFFFFFFu64) as i32
}

@inline
function high(w: u64): i32 {
  (w >> 32 as u64) as i32
}

// The number of words of a rule, of a declaration, of the head of a
// selector, and of a part of a selector.
const RULE: i32 = 4;

const DECLARATION: i32 = 3;

const HEAD: i32 = 3;

const PART: i32 = 2;

// The kinds of the rules on the tape.
const R_STYLE: i32 = 0;

const R_MEDIA: i32 = 1;

const R_SUPPORTS: i32 = 2;

const R_FONT_FACE: i32 = 3;

const R_PAGE: i32 = 4;

const R_IMPORT: i32 = 5;

const R_NAMESPACE: i32 = 6;

const R_OTHER: i32 = 7;

// The flag of a declaration with `!important`.
const IMPORTANT: i32 = 1;

// The parts of a selector. The low 8 bits of the first number of a part
// have the kind of the part, and the bits above them have its flags.
const E_TYPE: i32 = 1;

const E_SPACE: i32 = 2;

const E_ID: i32 = 3;

const E_CLASS: i32 = 4;

const E_ATTRIBUTE: i32 = 5;

const E_VALUE: i32 = 6;

const E_PSEUDO: i32 = 7;

const E_NTH: i32 = 8;

const E_LANG: i32 = 9;

const E_NOT: i32 = 10;

const E_OR: i32 = 11;

const E_COMBINATOR: i32 = 12;

// The name of the part is in `names`, because the text has it with an
// escape.
const NAMED: i32 = 128;

// The value of the attribute selector compares without the case of the
// ASCII letters.
const CASELESS: i32 = 16;

// The operators of an attribute selector, in the low bits of its flags.
const A_EXISTS: i32 = 0;

const A_EQUAL: i32 = 1;

const A_WORD: i32 = 2;

const A_DASH: i32 = 3;

const A_PREFIX: i32 = 4;

const A_SUFFIX: i32 = 5;

const A_PART: i32 = 6;

// The combinators.
const C_DESCENDANT: i32 = 1;

const C_CHILD: i32 = 2;

const C_NEXT: i32 = 3;

const C_LATER: i32 = 4;

// The pseudo-classes without an argument, in the flags of an `E_PSEUDO`
// part. `P_NEVER` matches no element.
const P_FIRST_CHILD: i32 = 1;

const P_LAST_CHILD: i32 = 2;

const P_ONLY_CHILD: i32 = 3;

const P_FIRST_OF_TYPE: i32 = 4;

const P_LAST_OF_TYPE: i32 = 5;

const P_ONLY_OF_TYPE: i32 = 6;

const P_EMPTY: i32 = 7;

const P_ROOT: i32 = 8;

const P_LINK: i32 = 9;

const P_NEVER: i32 = 10;

// The flags of an `E_NTH` part: the siblings have the type of the
// element, and the count starts at the last sibling.
const N_TYPED: i32 = 1;

const N_LAST: i32 = 2;

// The namespace of a part: each namespace, no namespace, or a namespace
// that is not known. A different number is an index of `uris`.
const NS_ANY: i32 = -1;

const NS_NONE: i32 = -2;

const NS_BAD: i32 = -3;

// The name has no prefix.
const NS_DEFAULT: i32 = -4;
```

### Byte tables

`CLASS` has the classes of each byte. `LEAD` tells how a token starts with each byte. It is 0 for a token of one byte that has no kind of its own. It is the kind of the token for a byte that is a token. For each other byte it is one of the numbers from `L_SPACE`. The other tables have 1 for the bytes that stop a scan.

```fern
<<byte tables>>=
// The classes of a byte.
const SPACE: i32 = 1;

const START: i32 = 2;

const DIGIT: i32 = 4;

const DASH: i32 = 8;

const HEX: i32 = 16;

const LINE: i32 = 32;

// A byte of a name.
const NAME: i32 = 14;

// The classes of each byte.
const CLASS: u8[] = [
  2, 0, 0, 0, 0, 0, 0, 0, 0, 1, 33, 0, 33, 33, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 8, 0, 0,
  20, 20, 20, 20, 20, 20, 20, 20, 20, 20, 0, 0, 0, 0, 0, 0,
  0, 18, 18, 18, 18, 18, 18, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 0, 0, 0, 0, 2,
  0, 18, 18, 18, 18, 18, 18, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 0, 0, 0, 0, 0,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
];

// How a token starts with each byte.
const LEAD: u8[] = [
  41, 0, 0, 0, 0, 0, 0, 0, 0, 40, 40, 0, 40, 40, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  40, 0, 43, 44, 0, 0, 0, 43, 21, 22, 0, 45, 18, 46, 47, 51,
  42, 42, 42, 42, 42, 42, 42, 42, 42, 42, 16, 17, 48, 0, 0, 0,
  49, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 19, 50, 20, 0, 41,
  0, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 23, 0, 24, 0, 0,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
  41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41, 41,
];

// 1 for each byte that stops the scan of a string.
const STRING_STOP: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops the scan of a URL without quotes.
const URL_STOP: u8[] = [
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 0, 1, 0, 0, 0, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that is not a byte of a name.
const NAME_STOP: u8[] = [
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 0,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for `)` and for a backslash.
const URL_END: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// The operator of an attribute selector that starts with each byte.
const OPERATORS: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 5, 0, 0, 0, 0, 0, 6, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0, 2, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];
```

### Bytes

```fern
<<bytes>>=
// The byte `i` of `s`, or -1 after its end.
@inline
function byte(s: string, i: i32): i32 {
  if i >= s.len() {
    return -1;
  }
  s[i] as i32
}

// The classes of the byte `i` of `s`, or 0 after its end.
@inline
function bits(s: string, i: i32): i32 {
  if i >= s.len() {
    return 0;
  }
  CLASS[s[i] as i32] as i32
}

// Are the bytes of `s` at `i` the bytes of `word`?
function starts(s: string, i: i32, word: string): bool {
  let end = i + word.len();
  end <= s.len() && slice_unchecked(s, i, end) == word
}

// The end of the white space at `i`.
@inline
function spaces(s: string, i: i32): i32 {
  let at = i;
  while (bits(s, at) & SPACE) != 0 {
    at += 1;
  }
  at
}

// The end of the digits at `i`.
function digits(s: string, i: i32): i32 {
  let at = i;
  while (bits(s, at) & DIGIT) != 0 {
    at += 1;
  }
  at
}

// Is the name `s[from:to]` the word `word`, without the case of the ASCII
// letters? `word` is in lower case.
function word_is(s: string, from: i32, to: i32, word: string): bool {
  if to - from != word.len() {
    let escaped = to - from > word.len() && slash_at(s, from, to) < to;
    return escaped && unescaped(s, from, to, true).to_ascii_lower() == word;
  }
  for k in 0..word.len() {
    if (s[from + k] as i32 | 32) != word[k] as i32 {
      return false;
    }
  }
  true
}
```

### Tokens

The tokens are those of section 4 of CSS Syntax Module Level 3. `token(s, i)` gives the kind of the token at `i` and the position after it, as the two numbers of a word. The module keeps no list of tokens.

A byte from 0x80 is a byte of a name. Thus the tokenizer does not decode UTF-8.

```fern
<<tokens>>=
// The kinds of the tokens. Each kind is less than 32, thus a set of
// kinds is the bits of a number.
const T_EOF: i32 = 0;

const T_SPACE: i32 = 1;

const T_COMMENT: i32 = 2;

const T_IDENT: i32 = 3;

const T_FUNCTION: i32 = 4;

const T_AT: i32 = 5;

const T_HASH: i32 = 6;

const T_STRING: i32 = 7;

const T_BAD_STRING: i32 = 8;

const T_URL: i32 = 9;

const T_BAD_URL: i32 = 10;

const T_NUMBER: i32 = 11;

const T_PERCENT: i32 = 12;

const T_DIMENSION: i32 = 13;

const T_CDO: i32 = 14;

const T_CDC: i32 = 15;

const T_COLON: i32 = 16;

const T_SEMICOLON: i32 = 17;

const T_COMMA: i32 = 18;

const T_OPEN_SQUARE: i32 = 19;

const T_CLOSE_SQUARE: i32 = 20;

const T_OPEN_PAREN: i32 = 21;

const T_CLOSE_PAREN: i32 = 22;

const T_OPEN_CURLY: i32 = 23;

const T_CLOSE_CURLY: i32 = 24;

const T_DELIM: i32 = 25;

// How a token starts, for the bytes that are not a token.
const L_SPACE: i32 = 40;

const L_NAME: i32 = 41;

const L_DIGIT: i32 = 42;

const L_QUOTE: i32 = 43;

const L_HASH: i32 = 44;

const L_PLUS: i32 = 45;

const L_MINUS: i32 = 46;

const L_DOT: i32 = 47;

const L_LESS: i32 = 48;

const L_AT: i32 = 49;

const L_ESCAPE: i32 = 50;

const L_SLASH: i32 = 51;

// The end of the escape whose backslash is before `i`.
function escape_end(s: string, i: i32): i32 {
  if (bits(s, i) & HEX) == 0 {
    return if i < s.len() { i + 1 } else { i };
  }
  let at = i + 1;
  while at < i + 6 && (bits(s, at) & HEX) != 0 {
    at += 1;
  }
  if byte(s, at) == 13 && byte(s, at + 1) == 10 {
    return at + 2;
  }
  if (bits(s, at) & SPACE) != 0 { at + 1 } else { at }
}

// Is the byte at `i` a backslash that starts an escape?
@inline
function escapes(s: string, i: i32): bool {
  byte(s, i) == 92 && (bits(s, i + 1) & LINE) == 0
}

// The end of the name at `i`.
function name_end(s: string, i: i32): i32 {
  let at = i;
  while at < s.len() {
    at = __scan_set(s, at, NAME_STOP);
    if !escapes(s, at) {
      return at;
    }
    at = escape_end(s, at + 1);
  }
  at
}

// Do the bytes at `i` start an identifier?
function starts_ident(s: string, i: i32): bool {
  if (bits(s, i) & START) != 0 {
    return true;
  }
  if byte(s, i) != 45 {
    return escapes(s, i);
  }
  (bits(s, i + 1) & START) != 0 || byte(s, i + 1) == 45 || escapes(s, i + 1)
}

// Do the bytes at `i` start a number?
function starts_number(s: string, i: i32): bool {
  let b = byte(s, i);
  let at = if b == 43 || b == 45 { i + 1 } else { i };
  if (bits(s, at) & DIGIT) != 0 {
    return true;
  }
  byte(s, at) == 46 && (bits(s, at + 1) & DIGIT) != 0
}

// Do the bytes at `i` start the exponent of a number?
@inline
function exponent_at(s: string, i: i32): bool {
  if (byte(s, i) | 32) != 101 {
    return false;
  }
  let sign = byte(s, i + 1);
  (bits(s, if sign == 43 || sign == 45 { i + 2 } else { i + 1 }) & DIGIT) != 0
}

// The end of the number at `i`.
function number_end(s: string, i: i32): i32 {
  let b = byte(s, i);
  let at = digits(s, if b == 43 || b == 45 { i + 1 } else { i });
  if byte(s, at) == 46 && (bits(s, at + 1) & DIGIT) != 0 {
    at = digits(s, at + 2);
  }
  if !exponent_at(s, at) {
    return at;
  }
  let sign = byte(s, at + 1);
  digits(s, if sign == 43 || sign == 45 { at + 3 } else { at + 2 })
}

// The token of the number at `i`.
function numeric(s: string, i: i32): u64 {
  let end = number_end(s, i);
  if starts_ident(s, end) {
    return pair(T_DIMENSION, name_end(s, end));
  }
  if byte(s, end) == 37 { pair(T_PERCENT, end + 1) } else { pair(T_NUMBER, end) }
}

// The end of the escape in a string whose backslash is before `i`. A
// backslash before a line end continues the string on the next line.
function string_escape(s: string, i: i32): i32 {
  if byte(s, i) == 13 && byte(s, i + 1) == 10 {
    return i + 2;
  }
  if (bits(s, i) & LINE) != 0 { i + 1 } else { escape_end(s, i) }
}

// The end of the text of the string whose quote is at `i`: the position
// of the quote that ends the string, of a line end, or of the end of `s`.
function string_end(s: string, i: i32): i32 {
  let quote = s[i] as i32;
  let at = i + 1;
  while true {
    at = __scan_set(s, at, STRING_STOP);
    let b = byte(s, at);
    if b == quote || b != 92 && b != 34 && b != 39 {
      return at;
    }
    at = if b == 92 { string_escape(s, at + 1) } else { at + 1 };
  }
}

// The token of the string whose quote is at `i`.
function string_token(s: string, i: i32): u64 {
  let end = string_end(s, i);
  let b = byte(s, end);
  if b < 0 {
    return pair(T_STRING, end);
  }
  if b == s[i] as i32 { pair(T_STRING, end + 1) } else { pair(T_BAD_STRING, end) }
}

// The end of a URL that is not correct, from `i`.
function bad_url_end(s: string, i: i32): i32 {
  let at = i;
  while true {
    at = __scan_set(s, at, URL_END);
    let b = byte(s, at);
    if b < 0 || b == 41 {
      return if b < 0 { at } else { at + 1 };
    }
    at = if escapes(s, at) { escape_end(s, at + 1) } else { at + 1 };
  }
}

// The token of a URL whose text ends at `at`: `)` or the end of `s` ends
// the token there.
function url_close(s: string, at: i32): u64 {
  let b = byte(s, at);
  if b < 0 || b == 41 {
    return pair(T_URL, if b < 0 { at } else { at + 1 });
  }
  pair(T_BAD_URL, bad_url_end(s, at))
}

// The token of the URL without quotes whose text starts at `i`.
function url_token(s: string, i: i32): u64 {
  let at = i;
  while true {
    at = __scan_set(s, at, URL_STOP);
    if !escapes(s, at) {
      return url_close(s, spaces(s, at));
    }
    at = escape_end(s, at + 1);
  }
}

// Is the name `s[i:end]` the name `url`?
function is_url(s: string, i: i32, end: i32): bool {
  end - i == 3 && (s[i] as i32 | 32) == 117 && (s[i + 1] as i32 | 32) == 114 && (s[i + 2] as i32 | 32) == 108
}

// The token that starts with the name at `i`: an identifier, a function,
// or a URL.
function ident_like(s: string, i: i32): u64 {
  let end = name_end(s, i);
  if byte(s, end) != 40 {
    return pair(T_IDENT, end);
  }
  if !is_url(s, i, end) {
    return pair(T_FUNCTION, end + 1);
  }
  let at = spaces(s, end + 1);
  let b = byte(s, at);
  if b == 34 || b == 39 { pair(T_FUNCTION, end + 1) } else { url_token(s, at) }
}

// The end of the comment whose text starts at `i`.
function comment_end(s: string, i: i32): i32 {
  let at = i;
  while true {
    let star = __memchr(s, 42, at);
    if star < 0 {
      return s.len();
    }
    if byte(s, star + 1) == 47 {
      return star + 2;
    }
    at = star + 1;
  }
}

// The token at `i` that starts with a sign, a dot or a backslash.
function signed_token(s: string, i: i32, lead: i32): u64 {
  if lead != L_ESCAPE && starts_number(s, i) {
    return numeric(s, i);
  }
  if lead == L_MINUS && byte(s, i + 1) == 45 && byte(s, i + 2) == 62 {
    return pair(T_CDC, i + 3);
  }
  if lead == L_MINUS && starts_ident(s, i) || lead == L_ESCAPE && escapes(s, i) {
    return ident_like(s, i);
  }
  // A backslash before a line end is a delimiter. The token has the line
  // end, because the backslash starts an escape before each other byte.
  pair(T_DELIM, if lead == L_ESCAPE { string_escape(s, i + 1) } else { i + 1 })
}

// The token at `i` that starts with `#`, `@`, `<` or `/`.
function marked_token(s: string, i: i32, lead: i32): u64 {
  let end = i + 1;
  if lead == L_SLASH && byte(s, end) == 42 {
    return pair(T_COMMENT, comment_end(s, i + 2));
  }
  if lead == L_HASH && ((bits(s, end) & NAME) != 0 || escapes(s, end)) {
    return pair(T_HASH, name_end(s, end));
  }
  if lead == L_AT && starts_ident(s, end) {
    return pair(T_AT, name_end(s, end));
  }
  if lead == L_LESS && starts(s, i, "<!--") { pair(T_CDO, i + 4) } else { pair(T_DELIM, end) }
}

// The token at `i` whose first byte has the less frequent start `lead`.
function rare_token(s: string, i: i32, lead: i32): u64 {
  if lead == L_QUOTE {
    return string_token(s, i);
  }
  if lead == L_HASH || lead == L_AT || lead == L_LESS || lead == L_SLASH {
    return marked_token(s, i, lead);
  }
  signed_token(s, i, lead)
}

// The token at `i`: its kind, and the position after it.
function token(s: string, i: i32): u64 {
  if i >= s.len() {
    return pair(T_EOF, s.len());
  }
  let lead = LEAD[s[i] as i32] as i32;
  if lead == L_NAME {
    return ident_like(s, i);
  }
  if lead == L_SPACE {
    return pair(T_SPACE, spaces(s, i + 1));
  }
  if lead < L_SPACE {
    return pair(if lead == 0 { T_DELIM } else { lead }, i + 1);
  }
  if lead == L_DIGIT { numeric(s, i) } else { rare_token(s, i, lead) }
}
```

### Blocks

A block starts with `{`, `[`, `(` or a function, and it ends with the token that closes it. A token that closes a different block does not end the block. The functions keep the tokens that they wait for in an array. Thus a text with many open blocks does not make a function call itself.

```fern
<<blocks>>=
// The sets of the kinds of tokens that stop a scan.
const AT_CURLY: i32 = 1 << 23;

const AT_CLOSE: i32 = 1 << 24;

const AT_SEMICOLON: i32 = 1 << 17;

// The kind of the token that closes the block that a token of the kind
// `k` opens, or 0.
function closer(k: i32): i32 {
  if k == T_OPEN_CURLY {
    return T_CLOSE_CURLY;
  }
  if k == T_OPEN_SQUARE {
    return T_CLOSE_SQUARE;
  }
  if k == T_OPEN_PAREN || k == T_FUNCTION { T_CLOSE_PAREN } else { 0 }
}

// The position after the block that a token of the kind `close` ends.
// `i` is the position after the token that opens the block.
function block_end(s: string, i: i32, close: i32): i32 {
  let outer: i32[] = [];
  let want = close;
  let at = i;
  while true {
    let t = token(s, at);
    let k = low(t);
    at = high(t);
    if k == T_EOF || k == want && outer.len() == 0 {
      return at;
    }
    if k == want {
      want = outer[outer.len() - 1];
      outer = outer.truncate(outer.len() - 1);
    } else if closer(k) != 0 {
      outer = outer.append(want);
      want = closer(k);
    }
  }
}

// The position after the token `t` at `at`, and after its block when the
// token opens a block.
function past(s: string, t: u64): i32 {
  let close = closer(low(t));
  if close != 0 { block_end(s, high(t), close) } else { high(t) }
}

// The position of the first token at or after `i`, outside each block,
// whose kind is in the set `stops`. The end of `s` when no such token is
// there.
function stop_at(s: string, i: i32, stops: i32): i32 {
  let at = i;
  while true {
    let t = token(s, at);
    let k = low(t);
    if k == T_EOF || (stops >> k & 1) != 0 {
      return at;
    }
    at = past(s, t);
  }
}

// The position of the first token at or after `i` that is not white space
// and not a comment.
function skip(s: string, i: i32): i32 {
  let at = i;
  while true {
    let b = byte(s, at);
    if b != 47 && (bits(s, at) & SPACE) == 0 || b == 47 && byte(s, at + 1) != 42 {
      return at;
    }
    at = high(token(s, at));
  }
}

// The white space and the comments at `i`: 1 when white space is there,
// and the position after them.
function gap(s: string, i: i32): u64 {
  let at = i;
  let spaced = 0;
  while true {
    if (bits(s, at) & SPACE) != 0 {
      spaced = 1;
      at = spaces(s, at + 1);
    } else if byte(s, at) == 47 && byte(s, at + 1) == 42 {
      at = high(token(s, at));
    } else {
      return pair(spaced, at);
    }
  }
}

// The end of the last token of `s[from:to]` that is not white space and
// not a comment, or `from`.
function last_end(s: string, from: i32, to: i32): i32 {
  let at = from;
  let last = from;
  while at < to {
    let t = token(s, at);
    if low(t) != T_SPACE && low(t) != T_COMMENT {
      last = high(t);
    }
    at = high(t);
  }
  last.min(to)
}
```

### Text

A name or a string can have escapes. `unescaped` gives the text that the escapes are for.

```fern
<<text>>=
// Add the UTF-8 bytes of the character `c` to `h`.
function push_character(h: builder.Builder, c: i32): () {
  if c < 0x80 {
    h.push_byte(c);
  } else if c < 0x800 {
    h.push_byte(0xC0 | c >> 6);
    h.push_byte(0x80 | c & 63);
  } else if c < 0x10000 {
    h.push_byte(0xE0 | c >> 12);
    h.push_byte(0x80 | c >> 6 & 63);
    h.push_byte(0x80 | c & 63);
  } else {
    h.push_byte(0xF0 | c >> 18);
    h.push_byte(0x80 | c >> 12 & 63);
    h.push_byte(0x80 | c >> 6 & 63);
    h.push_byte(0x80 | c & 63);
  }
}

// The number of the hexadecimal digit `b`.
@inline
function hex_value(b: i32): i32 {
  (b & 15) + (b >> 6) * 9
}

// The character of the hexadecimal digits at `i`. U+FFFD for 0, for a
// surrogate and for a number above U+10FFFF.
function hex_character(s: string, i: i32): i32 {
  let c = 0;
  let at = i;
  while at < i + 6 && (bits(s, at) & HEX) != 0 {
    c = c * 16 + hex_value(s[at] as i32);
    at += 1;
  }
  if c == 0 || c > 0x10FFFF || c >= 0xD800 && c <= 0xDFFF {
    return 0xFFFD;
  }
  c
}

// Add to `h` the character of the escape whose backslash is before `i`,
// and give the position after the escape. `to` is the end of the text. In
// a name, an escape at the end of the text is U+FFFD. In a string, it is
// nothing, and so is an escape of a line end.
function push_escape(s: string, i: i32, to: i32, h: builder.Builder, name: bool): i32 {
  if i >= to {
    if name {
      push_character(h, 0xFFFD);
    }
    return to;
  }
  if (bits(s, i) & LINE) != 0 {
    return string_escape(s, i);
  }
  if (bits(s, i) & HEX) != 0 {
    push_character(h, hex_character(s, i));
    return escape_end(s, i).min(to);
  }
  h.push_byte(s[i] as i32);
  i + 1
}

// The position of the first backslash of `s[from:to]`, or `to`.
function slash_at(s: string, from: i32, to: i32): i32 {
  let at = from;
  while at < to && s[at] != 92u8 {
    at += 1;
  }
  at
}

// The text of `s[from:to]` without its escapes. `name` is true for a
// name and false for the text of a string.
function unescaped(s: string, from: i32, to: i32, name: bool): string {
  if slash_at(s, from, to) == to {
    return slice_unchecked(s, from, to).to_owned();
  }
  let h = builder.new(to - from);
  let at = from;
  while at < to {
    let end = slash_at(s, at, to);
    h.push_range(s, at, end);
    at = if end < to { push_escape(s, end + 1, to, h, name) } else { to };
  }
  let out = h.take();
  out
}

// The range of the URL of the token at `i`, as the start in the low
// number and the end in the high number: the text of a string, or the
// text in `url()`. The start is -1 when the token is not a URL.
function link_range(s: string, i: i32): u64 {
  let t = token(s, i);
  if low(t) == T_STRING {
    return pair(i + 1, string_end(s, i));
  }
  if low(t) == T_URL {
    let from = spaces(s, i + 4);
    return pair(from, url_text_end(s, from, high(t)));
  }
  let quote = spaces(s, high(t));
  if low(t) != T_FUNCTION || !is_url(s, i, high(t) - 1) || low(token(s, quote)) != T_STRING {
    return pair(-1, -1);
  }
  pair(quote + 1, string_end(s, quote))
}

// The end of the text of a URL without quotes in `s[from:to]`: the white
// space before `)` is not text of the URL.
function url_text_end(s: string, from: i32, to: i32): i32 {
  let at = from;
  while true {
    at = __scan_set(s, at, URL_STOP);
    if at >= to || !escapes(s, at) {
      return at.min(to);
    }
    at = escape_end(s, at + 1);
  }
}
```

### The state of a parse

The functions of the parser take the state `P` and give the next state. The compiler changes the state in place, because each function owns it.

`parts` and `cuts` hold the selector that the parser reads. `cuts` has two numbers for each compound selector: the first word of the compound selector in `parts`, and the combinator before it. The counts `ids`, `classes` and `types` make the specificity.

`phase` is 0 while an `@import` rule is permitted, 1 while an `@namespace` rule is permitted, and 2 after them.

```fern
<<state>>=
// The most compound selectors of one selector.
pub const COMPOUNDS: i32 = 256;

struct P {
  rules: u64[],
  decls: u64[],
  sels: u64[],
  heads: i32[],
  names: string[],
  prefixes: string[],
  uris: string[],
  fallback: i32,
  open: i32[],
  phase: i32,
  at: i32,
  parts: u64[],
  cuts: i32[],
  ids: i32,
  classes: i32,
  types: i32,
  pieces: i32,
  pseudo: i32,
  bad: bool,
  inner: bool,
}

// The state of a parse that starts at `at`.
function start(at: i32): P {
  P {
    rules: [],
    decls: [],
    sels: [],
    heads: [],
    names: [],
    prefixes: [],
    uris: [],
    fallback: -1,
    open: [],
    phase: 0,
    at: at,
    parts: [],
    cuts: [],
    ids: 0,
    classes: 0,
    types: 0,
    pieces: 0,
    pseudo: 0,
    bad: false,
    inner: false,
  }
}

// The selector is not correct.
function failed(own p: P): P {
  P { ...p, bad: true }
}

// Add a part to the selector.
function part(own p: P, kind: i32, flags: i32, a: i32, b: i32, c: i32): P {
  P { ...p, parts: p.parts.append(pair(kind | flags << 8, a)).append(pair(b, c)) }
}

// Add a part whose name is `s[from:to]`. `name` is false for the text
// of a string. The part has the range of a name with no escape.
function named_part(s: string, own p: P, kind: i32, flags: i32, from: i32, to: i32, c: i32, name: bool): P {
  if __scan_set(s, from, NAME_STOP) >= to || slash_at(s, from, to) == to {
    return part(p, kind, flags, from, to, c);
  }
  let index = p.names.len();
  let text = unescaped(s, from, to, name);
  p = P { ...p, names: p.names.append(text) };
  part(p, kind, flags | NAMED, index, 0, c)
}

// The specificity of a selector with these counts, as one number.
function packed(ids: i32, classes: i32, types: i32): i32 {
  ids.min(1023) << 20 | classes.min(1023) << 10 | types.min(1023)
}
```

### The names of a selector

A type selector and an attribute selector have a name with an optional prefix: `p`, `svg|a`, `*|a`, `|a`, and `*` for a type selector.

```fern
<<names of a selector>>=
// A name with an optional prefix at a position. `space` is the namespace
// of the prefix, `NS_DEFAULT` for no prefix, or `NS_BAD`. `from` is -1 for
// `*`. `end` is the position after the name, or -1 when no name is there.
struct QName { space: i32, from: i32, to: i32, end: i32 }

// The piece of a name at `i`: 0 for none, 1 for a name and 2 for `*`,
// and the position after it.
function name_piece(s: string, i: i32): u64 {
  if !starts_ident(s, i) {
    return if byte(s, i) == 42 { pair(2, i + 1) } else { pair(0, i) };
  }
  let t = token(s, i);
  if low(t) == T_IDENT { pair(1, high(t)) } else { pair(0, i) }
}

// The namespace of the prefix `s[from:to]`. The last declaration of a
// prefix is the declaration that counts.
function prefix_space(s: string, prefixes: string[], from: i32, to: i32): i32 {
  let name = unescaped(s, from, to, true);
  let k = prefixes.len() - 1;
  while k >= 0 {
    if prefixes[k] == name {
      return k;
    }
    k -= 1;
  }
  NS_BAD
}

// The name at `i`.
function qname(s: string, prefixes: string[], i: i32): QName {
  let first = name_piece(s, i);
  let bar = high(first);
  if byte(s, bar) != 124 || byte(s, bar + 1) == 61 {
    let from = if low(first) == 2 { -1 } else { i };
    return QName { space: NS_DEFAULT, from: from, to: bar, end: if low(first) == 0 { -1 } else { bar } };
  }
  let second = name_piece(s, bar + 1);
  if low(second) == 0 {
    return QName { space: NS_BAD, from: -1, to: -1, end: bar + 1 };
  }
  let space = if low(first) == 0 { NS_NONE } else if low(first) == 2 { NS_ANY } else { prefix_space(s, prefixes, i, bar) };
  QName { space: space, from: if low(second) == 2 { -1 } else { bar + 1 }, to: high(second), end: high(second) }
}

// Read the type selector or `*` at `i`. A compound selector without them
// is for the default namespace, but not in `:not()`.
function type_part(s: string, own p: P, i: i32): P {
  let q = qname(s, p.prefixes, i);
  let fallback = p.fallback;
  if q.end < 0 {
    if fallback >= 0 && !p.inner {
      p = part(p, E_SPACE, 0, 0, 0, fallback);
    }
    return P { ...p, at: i };
  }
  if q.space == NS_BAD {
    return failed(p);
  }
  let space = if q.space != NS_DEFAULT { q.space } else if fallback >= 0 { fallback } else { NS_ANY };
  if q.from >= 0 {
    return named_part(s, P { ...p, at: q.end, types: p.types + 1, pieces: 1 }, E_TYPE, 0, q.from, q.to, space, true);
  }
  if space != NS_ANY {
    p = part(p, E_SPACE, 0, 0, 0, space);
  }
  P { ...p, at: q.end, pieces: 1 }
}
```

### Attribute selectors

An attribute selector with an operator is two parts: the name with the operator, and the value.

```fern
<<attribute selectors>>=
// The operator of an attribute selector at `i`, and the position after
// it. `A_EXISTS` when no operator is there.
function operator_at(s: string, i: i32): u64 {
  let b = byte(s, i);
  if b == 61 {
    return pair(A_EQUAL, i + 1);
  }
  if b < 0 || byte(s, i + 1) != 61 {
    return pair(A_EXISTS, i);
  }
  let op = OPERATORS[b] as i32;
  pair(op, if op == A_EXISTS { i } else { i + 2 })
}

// The flag `i` or `s` of an attribute selector at `at`: `pair(flags, end)`.
// `end` is `at` when no flag is there.
function attribute_flag(s: string, at: i32): u64 {
  let t = token(s, at);
  if low(t) != T_IDENT {
    return pair(0, at);
  }
  if word_is(s, at, high(t), "i") {
    return pair(CASELESS, skip(s, high(t)));
  }
  pair(0, if word_is(s, at, high(t), "s") { skip(s, high(t)) } else { at })
}

// Read the value of an attribute selector at `i`, its flag, and `]`.
function attribute_value(s: string, own p: P, i: i32): P {
  let t = token(s, i);
  if low(t) != T_IDENT && low(t) != T_STRING {
    return failed(p);
  }
  let quoted = low(t) == T_STRING;
  let from = if quoted { i + 1 } else { i };
  let to = if quoted { string_end(s, i) } else { high(t) };
  let flag = attribute_flag(s, skip(s, high(t)));
  if byte(s, high(flag)) != 93 {
    return failed(p);
  }
  named_part(s, P { ...p, at: high(flag) + 1 }, E_VALUE, low(flag), from, to, 0, !quoted)
}

// Read the attribute selector whose `[` is before `i`.
function attribute(s: string, own p: P, i: i32): P {
  let q = qname(s, p.prefixes, skip(s, i));
  if q.end < 0 || q.space == NS_BAD || q.from < 0 {
    return failed(p);
  }
  let space = if q.space == NS_DEFAULT { NS_NONE } else { q.space };
  let at = skip(s, q.end);
  let op = operator_at(s, at);
  p = P { ...p, classes: p.classes + 1 };
  if low(op) != A_EXISTS {
    return attribute_value(s, named_part(s, p, E_ATTRIBUTE, low(op), q.from, q.to, space, true), skip(s, high(op)));
  }
  if byte(s, at) != 93 {
    return failed(p);
  }
  named_part(s, P { ...p, at: at + 1 }, E_ATTRIBUTE, A_EXISTS, q.from, q.to, space, true)
}
```

### Pseudo-classes

`an+b` in the argument of `:nth-child()` is read from the bytes, because the tokens of such an argument have many forms: `2n+1` is one token, and `2n + 1` is three tokens.

```fern
<<pseudo-classes>>=
const PSEUDO_ELEMENTS: string[] = ["before", "after", "first-line", "first-letter"];

const PSEUDO_CLASSES: string[] = [
  "first-child", "last-child", "only-child", "first-of-type", "last-of-type", "only-of-type", "empty", "root", "link",
  "any-link", "visited", "hover", "active", "focus", "target", "enabled", "disabled", "checked",
];

// The pseudo-class of each name of `PSEUDO_CLASSES`.
const PSEUDO_CODES: i32[] = [1, 2, 3, 4, 5, 6, 7, 8, 9, 9, 10, 10, 10, 10, 10, 10, 10, 10];

const NTH_CLASSES: string[] = ["nth-child", "nth-of-type", "nth-last-child", "nth-last-of-type"];

// The index of the name `s[from:to]` in `words`, from 1. 0 when `words`
// does not have the name.
function word_index(s: string, from: i32, to: i32, words: string[]): i32 {
  if slash_at(s, from, to) < to {
    let Some(k) = words.index_of(unescaped(s, from, to, true).to_ascii_lower()) else {
      return 0;
    };
    return k + 1;
  }
  for k in 0..words.len() {
    if to - from == words[k].len() && word_is(s, from, to, words[k]) {
      return k + 1;
    }
  }
  0
}

// The numbers of `an+b`.
struct Nth { ok: bool, a: i32, b: i32 }

// The number of the digits `s[from:to]`: 1 for no digits, and 2 to the
// power 30 at the most.
function count_of(s: string, from: i32, to: i32): i32 {
  if to == from {
    return 1;
  }
  let n = 0i64;
  for k in from..to {
    n = (n * 10i64 + (s[k] as i64 - 48i64)).min(1073741824i64);
  }
  n as i32
}

// The `+b` of `an+b` at `i`, for the number `a`. `to` is the end of the
// argument.
function nth_step(s: string, a: i32, i: i32, to: i32): Nth {
  let at = high(gap(s, i));
  if at == to {
    return Nth { ok: true, a: a, b: 0 };
  }
  let sign = byte(s, at);
  let start = high(gap(s, at + 1));
  let end = digits(s, start);
  let ok = (sign == 43 || sign == 45) && end > start && high(gap(s, end)) == to;
  let b = count_of(s, start, end);
  Nth { ok: ok, a: a, b: if sign == 45 { -b } else { b } }
}

// The numbers of the argument `s[from:to]` of `:nth-child()`.
function nth(s: string, from: i32, to: i32): Nth {
  let i = high(gap(s, from));
  let t = token(s, i);
  let odd = low(t) == T_IDENT && word_is(s, i, high(t), "odd");
  if odd || low(t) == T_IDENT && word_is(s, i, high(t), "even") {
    return Nth { ok: high(gap(s, high(t))) == to, a: 2, b: if odd { 1 } else { 0 } };
  }
  nth_numbers(s, i, to)
}

// The numbers of `an+b` or `b` at `s[i:to]`.
function nth_numbers(s: string, i: i32, to: i32): Nth {
  let first = byte(s, i);
  let sign = if first == 45 { -1 } else { 1 };
  let start = if first == 43 || first == 45 { i + 1 } else { i };
  let end = digits(s, start);
  if (byte(s, end) | 32) == 110 {
    return nth_step(s, sign * count_of(s, start, end), end + 1, to);
  }
  Nth { ok: end > start && high(gap(s, end)) == to, a: 0, b: sign * count_of(s, start, end) }
}

// Read the argument `s[open:close]` of `:lang()`.
function lang(s: string, own p: P, open: i32, close: i32): P {
  let at = skip(s, open);
  let t = token(s, at);
  if low(t) != T_IDENT || skip(s, high(t)) != close {
    return failed(p);
  }
  named_part(s, P { ...p, classes: p.classes + 1, at: close + 1 }, E_LANG, 0, at, high(t), 0, true)
}

// End the argument of `:not()` whose part is at `head`. `best` is the
// specificity of the most specific compound selector of the argument.
function negated(own p: P, head: i32, best: i32, close: i32): P {
  let size = p.parts.len() - head - PART;
  P {
    ...p,
    parts: p.parts.with(head, pair(E_NOT, size)),
    ids: p.ids + (best >> 20),
    classes: p.classes + (best >> 10 & 1023),
    types: p.types + (best & 1023),
    inner: false,
    at: close + 1,
  }
}

// Read the argument `s[open:close]` of `:not()`: a list of compound
// selectors.
function negation(s: string, own p: P, open: i32, close: i32): P {
  let head = p.parts.len();
  let ids = p.ids;
  let classes = p.classes;
  let types = p.types;
  let pieces = p.pieces;
  p = part(P { ...p, inner: true }, E_NOT, 0, 0, 0, 0);
  let best = 0;
  let at = open;
  while true {
    p = compound(s, P { ...p, ids: 0, classes: 0, types: 0 }, skip(s, at));
    let next = skip(s, p.at);
    if p.bad || next != close && byte(s, next) != 44 {
      return failed(p);
    }
    best = best.max(packed(p.ids, p.classes, p.types));
    if next == close {
      return negated(P { ...p, ids: ids, classes: classes, types: types, pieces: pieces }, head, best, close);
    }
    p = part(p, E_OR, 0, 0, 0, 0);
    at = next + 1;
  }
}

// Read the pseudo-class with an argument whose name is at `from`. `open`
// is the position after its `(`.
function functional(s: string, own p: P, from: i32, open: i32): P {
  let close = block_end(s, open, T_CLOSE_PAREN) - 1;
  if word_is(s, from, open - 1, "not") {
    return if p.inner { failed(p) } else { negation(s, p, open, close) };
  }
  if word_is(s, from, open - 1, "lang") {
    return lang(s, p, open, close);
  }
  let which = word_index(s, from, open - 1, NTH_CLASSES);
  let n = nth(s, open, close);
  if which == 0 || !n.ok {
    return failed(p);
  }
  part(P { ...p, classes: p.classes + 1, at: close + 1 }, E_NTH, which - 1, n.a, n.b, 0)
}

// Read the pseudo-class or the pseudo-element whose first colon is
// before `i`.
function pseudo(s: string, own p: P, i: i32): P {
  let two = byte(s, i) == 58;
  let at = if two { i + 1 } else { i };
  let t = token(s, at);
  if low(t) == T_FUNCTION && !two {
    return functional(s, p, at, high(t));
  }
  if low(t) != T_IDENT {
    return failed(p);
  }
  let element = word_index(s, at, high(t), PSEUDO_ELEMENTS);
  if element != 0 {
    return if p.inner { failed(p) } else { P { ...p, pseudo: element, types: p.types + 1, at: high(t) } };
  }
  let which = word_index(s, at, high(t), PSEUDO_CLASSES);
  if two || which == 0 {
    return failed(p);
  }
  part(P { ...p, classes: p.classes + 1, at: high(t) }, E_PSEUDO, PSEUDO_CODES[which - 1], 0, 0, 0)
}
```

### Selectors

`complex` reads a selector from the left to the right into `parts`. `emit` then writes its compound selectors to the tape from the right to the left.

```fern
<<selectors>>=
// Read the piece of a compound selector at `at`: `#id`, `.class`, an
// attribute selector or a pseudo-class. `p.pieces` does not change when
// no piece is there.
function piece(s: string, own p: P, at: i32): P {
  let t = token(s, at);
  let k = low(t);
  if k == T_DELIM {
    let name = if s[at] == 46u8 { token(s, at + 1) } else { t };
    if low(name) != T_IDENT {
      return p;
    }
    t = name;
  } else if k != T_HASH && k != T_OPEN_SQUARE && k != T_COLON {
    return p;
  }
  if p.pseudo != 0 || k == T_HASH && !starts_ident(s, at + 1) {
    return failed(p);
  }
  known_piece(s, P { ...p, pieces: p.pieces + 1 }, at, k, high(t))
}

// Read the piece at `at`. Its first token has the kind `k`. `end` is the
// end of that token, or the end of the name of a class.
function known_piece(s: string, own p: P, at: i32, k: i32, end: i32): P {
  if k == T_HASH {
    return named_part(s, P { ...p, ids: p.ids + 1, at: end }, E_ID, 0, at + 1, end, 0, true);
  }
  if k == T_DELIM {
    return named_part(s, P { ...p, classes: p.classes + 1, at: end }, E_CLASS, 0, at + 1, end, 0, true);
  }
  if k == T_COLON { pseudo(s, p, at + 1) } else { attribute(s, p, at + 1) }
}

// Read the compound selector at `i`.
function compound(s: string, own p: P, i: i32): P {
  p = type_part(s, P { ...p, pieces: 0 }, i);
  while !p.bad {
    let before = p.pieces;
    let at = p.at;
    p = piece(s, p, at);
    if p.pieces == before {
      return if before == 0 { failed(p) } else { p };
    }
  }
  p
}

// The combinator that starts with the byte `b`. `spaced` is 1 when white
// space is before the byte. 0 for no combinator.
function combinator(b: i32, spaced: i32): i32 {
  if b == 62 {
    return C_CHILD;
  }
  if b == 43 {
    return C_NEXT;
  }
  if b == 126 { C_LATER } else if spaced != 0 { C_DESCENDANT } else { 0 }
}

// Add a word to the tape of the selectors.
function put(own p: P, w: u64): P {
  P { ...p, sels: p.sels.append(w) }
}

// Write the selector of `parts` to the tape. `s[from:end]` is its text.
function emit(own p: P, from: i32, end: i32): P {
  let head = p.sels.len();
  let tail = pair(p.pseudo, p.cuts.len() / 2);
  p = put(put(put(p, 0u64), pair(from, end)), tail);
  let k = p.cuts.len() - 2;
  while k >= 0 {
    let last = if k + 2 < p.cuts.len() { p.cuts[k + 2] } else { p.parts.len() };
    let i = p.cuts[k];
    while i < last {
      let w = p.parts[i];
      p = put(p, w);
      i += 1;
    }
    if k > 0 {
      let how = pair(E_COMBINATOR | p.cuts[k + 1] << 8, 0);
      p = put(put(p, how), 0u64);
    }
    k -= 2;
  }
  let first = pair(packed(p.ids, p.classes, p.types), p.sels.len());
  P { ...p, sels: p.sels.with(head, first), heads: p.heads.append(head) }
}

// Read the selector at `i`, and add it to the tape. `p.at` is then the
// position of the token after the selector.
function complex(s: string, own p: P, i: i32): P {
  let from = skip(s, i);
  let at = from;
  let how = 0;
  p = P { ...p, parts: p.parts.truncate(0), cuts: p.cuts.truncate(0), ids: 0, classes: 0, types: 0, pseudo: 0, inner: false };
  while true {
    if p.pseudo != 0 || p.cuts.len() >= 2 * COMPOUNDS {
      return failed(p);
    }
    p = compound(s, P { ...p, cuts: p.cuts.append(p.parts.len()).append(how) }, at);
    let end = p.at;
    let g = gap(s, end);
    let b = byte(s, high(g));
    if p.bad {
      return p;
    }
    if b == 44 || b == 123 || b < 0 {
      return emit(P { ...p, at: high(g) }, from, end);
    }
    how = combinator(b, low(g));
    if how == 0 {
      return failed(p);
    }
    at = if how == C_DESCENDANT { high(g) } else { skip(s, high(g) + 1) };
  }
}

// Read the list of selectors at `from`.
function selectors(s: string, own p: P, from: i32): P {
  let at = from;
  while true {
    p = complex(s, p, at);
    if p.bad || byte(s, p.at) != 44 {
      return p;
    }
    at = p.at + 1;
  }
}
```

### Declarations

A declaration is a name, a colon and a value. The value ends at `;` or at the end of the block. `!important` is the last two tokens of a value that has them.

```fern
<<declarations>>=
// The state of the scan of a value: the position, the end of the last
// token that is not white space, the position of the last `!` or -1, the
// end of the last token before it, the count of the tokens after it, and
// if the value has a token that is not correct.
struct V { at: i32, last: i32, bang: i32, before: i32, since: i32, bad: bool }

// The state after the token `t` at `v.at`.
function value_token(s: string, v: V, t: u64): V {
  let k = low(t);
  let end = past(s, t);
  if k == T_SPACE || k == T_COMMENT {
    return V { ...v, at: end };
  }
  let bad = v.bad || k == T_BAD_STRING || k == T_BAD_URL;
  if k == T_DELIM && s[v.at] == 33u8 {
    return V { at: end, last: end, bang: v.at, before: v.last, since: 0, bad: bad };
  }
  V { ...v, at: end, last: end, since: v.since + 1, bad: bad }
}

// Scan the value at `i` to the token that ends the declaration. `stops`
// is the set of the kinds of such tokens.
function value_scan(s: string, i: i32, stops: i32): V {
  let v = V { at: i, last: i, bang: -1, before: i, since: 0, bad: false };
  while true {
    let t = token(s, v.at);
    if low(t) == T_EOF || (stops >> low(t) & 1) != 0 {
      return v;
    }
    v = value_token(s, v, t);
  }
}

// Does the value end with `!important`?
function is_important(s: string, v: V): bool {
  if v.bang < 0 || v.since != 1 {
    return false;
  }
  let at = skip(s, v.bang + 1);
  let t = token(s, at);
  low(t) == T_IDENT && word_is(s, at, high(t), "important")
}

// Read the declaration whose name is `s[from:to]`. `p.at` is then the
// position of the token that ends the declaration.
function declaration(s: string, own p: P, from: i32, to: i32, stops: i32): P {
  let colon = skip(s, to);
  if byte(s, colon) != 58 {
    return P { ...p, at: stop_at(s, colon, stops) };
  }
  let start = skip(s, colon + 1);
  let v = value_scan(s, start, stops);
  if v.bad {
    return P { ...p, at: v.at };
  }
  let important = is_important(s, v);
  let end = if important { v.before } else { v.last };
  let flags = if important { IMPORTANT } else { 0 };
  P { ...p, at: v.at, decls: p.decls.append(pair(from, to)).append(pair(start, end)).append(pair(flags, 0)) }
}

// The position after the tokens at `at` that are not a declaration. `t`
// is the first of them.
function junk_end(s: string, at: i32, t: u64, stops: i32): i32 {
  if low(t) == T_SEMICOLON {
    return high(t);
  }
  if low(t) != T_AT {
    return stop_at(s, at, stops);
  }
  let stop = stop_at(s, high(t), stops | AT_CURLY);
  if byte(s, stop) == 123 { block_end(s, stop + 1, T_CLOSE_CURLY) } else { stop }
}

// Read the declarations from `i`. With `AT_CLOSE` in `stops`, they end
// at the `}` of their block, and `p.at` is then the position after it.
function declarations(s: string, own p: P, i: i32, stops: i32): P {
  let at = i;
  while true {
    at = skip(s, at);
    let t = token(s, at);
    let k = low(t);
    if k == T_EOF || k == T_CLOSE_CURLY && (stops & AT_CLOSE) != 0 {
      return P { ...p, at: high(t) };
    }
    if k == T_IDENT {
      p = declaration(s, p, at, high(t), stops);
      at = p.at;
    } else {
      at = junk_end(s, at, t, stops);
    }
  }
}
```

### Rules

The parser does not call itself for the rules in a block. `open` has the `@media` and `@supports` rules whose block is open.

```fern
<<rules>>=
// The names of the at-rules, in the order of their kinds from `R_MEDIA`.
const AT_RULES: string[] = ["media", "supports", "font-face", "page", "import", "namespace"];

// Add a rule to the tape.
function rule(own p: P, kind: i32, prelude: u64, body: u64, tail: u64): P {
  let after = p.rules.len() / RULE + 1;
  P { ...p, rules: p.rules.append(pair(kind, after)).append(prelude).append(body).append(tail) }
}

// The position after the qualified rule at `from` that is not correct:
// the end of its block, or the `}` that ends the group that the rule is
// in when `nested` is true.
function rule_end(s: string, from: i32, nested: bool): i32 {
  let brace = stop_at(s, from, if nested { AT_CURLY | AT_CLOSE } else { AT_CURLY });
  if byte(s, brace) == 123 { block_end(s, brace + 1, T_CLOSE_CURLY) } else { brace }
}

// Read the style rule at `p.at`. A list of selectors that is correct ends
// at the `{` of the rule, because a selector has no token that is a block
// with a `{` in it.
function style_rule(s: string, own p: P): P {
  let from = p.at;
  let first = p.heads.len();
  let words = p.sels.len();
  let names = p.names.len();
  p = selectors(s, P { ...p, bad: false }, from);
  let brace = p.at;
  if p.bad || byte(s, brace) != 123 {
    p = P { ...p, bad: false, heads: p.heads.truncate(first), sels: p.sels.truncate(words), names: p.names.truncate(names) };
    return P { ...p, at: rule_end(s, from, p.open.len() > 0) };
  }
  let d0 = p.decls.len() / DECLARATION;
  p = declarations(s, p, brace + 1, AT_SEMICOLON | AT_CLOSE);
  let d1 = p.decls.len() / DECLARATION;
  let last = p.heads.len();
  rule(P { ...p, phase: 2 }, R_STYLE, pair(from, brace), pair(d0, d1), pair(first, last))
}

// Read the at-rule with a block. `prelude` is the range of its prelude,
// and the `{` is at the end of the range.
function block_rule(s: string, own p: P, kind: i32, prelude: u64, name: u64): P {
  let open = high(prelude) + 1;
  if kind == R_MEDIA || kind == R_SUPPORTS {
    let index = p.rules.len() / RULE;
    p = rule(P { ...p, phase: 2, at: open }, kind, prelude, 0u64, name);
    return P { ...p, open: p.open.append(index) };
  }
  if kind != R_FONT_FACE && kind != R_PAGE {
    return rule(P { ...p, at: block_end(s, open, T_CLOSE_CURLY) }, R_OTHER, prelude, 0u64, name);
  }
  let d0 = p.decls.len() / DECLARATION;
  p = declarations(s, p, open, AT_SEMICOLON | AT_CLOSE);
  let d1 = p.decls.len() / DECLARATION;
  rule(P { ...p, phase: 2 }, kind, prelude, pair(d0, d1), name)
}

// Read the prelude of an `@namespace` rule: a prefix or nothing, and
// then the name of the namespace.
function space_rule(s: string, own p: P, prelude: u64, name: u64): P {
  let from = low(prelude);
  let t = token(s, from);
  let named = low(t) == T_IDENT;
  let at = if named { skip(s, high(t)) } else { from };
  let link = link_range(s, at);
  if low(link) < 0 || skip(s, past(s, token(s, at))) != high(prelude) {
    return p;
  }
  let prefix = if named { unescaped(s, from, high(t), true) } else { "" };
  let fallback = if named { p.fallback } else { p.uris.len() };
  let uri = unescaped(s, low(link), high(link), false);
  rule(P { ...p, phase: 1, fallback: fallback, prefixes: p.prefixes.append(prefix), uris: p.uris.append(uri) }, R_NAMESPACE, prelude, 0u64, name)
}

// Read the at-rule without a block, whose prelude is `prelude`.
function statement(s: string, own p: P, kind: i32, prelude: u64, name: u64): P {
  let top = p.open.len() == 0;
  if kind == R_IMPORT && top && p.phase == 0 && low(link_range(s, low(prelude))) >= 0 {
    return rule(p, R_IMPORT, prelude, 0u64, name);
  }
  if kind == R_NAMESPACE && top && p.phase <= 1 {
    return space_rule(s, p, prelude, name);
  }
  p
}

// Read the at-rule at `p.at`. `name_to` is the end of its name.
function at_rule(s: string, own p: P, name_to: i32): P {
  let name = pair(p.at + 1, name_to);
  let from = skip(s, name_to);
  let stops = if p.open.len() > 0 { AT_SEMICOLON | AT_CURLY | AT_CLOSE } else { AT_SEMICOLON | AT_CURLY };
  let stop = stop_at(s, from, stops);
  let index = word_index(s, p.at + 1, name_to, AT_RULES);
  let kind = if index == 0 { R_OTHER } else { index };
  if byte(s, stop) == 123 {
    return block_rule(s, p, kind, pair(from, stop), name);
  }
  let end = if byte(s, stop) == 59 { stop + 1 } else { stop };
  statement(s, P { ...p, at: end }, kind, pair(from, stop), name)
}

// End the block of the last open rule at the position `at`.
function close_group(own p: P, at: i32): P {
  let last = p.open.len() - 1;
  let word = p.open[last] * RULE;
  let after = p.rules.len() / RULE;
  P { ...p, at: at, open: p.open.truncate(last), rules: p.rules.with(word, pair(low(p.rules[word]), after)) }
}

// Read the rule that starts with the token `t` at `p.at`.
function rule_at(s: string, own p: P, t: u64): P {
  let k = low(t);
  let nested = p.open.len() > 0;
  if k == T_CLOSE_CURLY && nested {
    return close_group(p, high(t));
  }
  if (k == T_CDO || k == T_CDC) && !nested {
    return P { ...p, at: high(t) };
  }
  if k == T_AT { at_rule(s, p, high(t)) } else { style_rule(s, p) }
}

// Read the rules of `s` from `p.at`.
function read(s: string, own p: P): P {
  while true {
    let at = skip(s, p.at);
    let t = token(s, at);
    if low(t) == T_EOF {
      while p.open.len() > 0 {
        p = close_group(p, at);
      }
      return p;
    }
    p = rule_at(s, P { ...p, at: at }, t);
  }
}
```

### Style sheets

Each method accepts each number as a rule or as a selector. A number that is not a rule reads as a rule of the kind `Other` with no text. A number that is not a selector reads as a selector that matches no element.

```fern
<<api>>=
// A parsed style sheet. A rule and a selector of the style sheet are
// numbers, and the methods of the style sheet read them.
pub struct Stylesheet { text: string, rules: u64[], decls: u64[], sels: u64[], heads: i32[], names: string[], uris: string[] }

// The kinds of the rules. `Other` is an at-rule that the module does not
// read.
@derive(cmp.Eq)
pub enum RuleKind {
  Style,
  Media,
  Supports,
  FontFace,
  Page,
  Import,
  Namespace,
  Other,
}

// A declaration: the name of the property in lower case, the text of the
// value, and true for a value with `!important`. The name of a custom
// property keeps its case.
pub struct Declaration { name: string, value: string, important: bool }

// The style sheet of the text `text`.
pub function parse(text: string): Stylesheet {
  let mark = byte(text, 0) == 0xEF && byte(text, 1) == 0xBB && byte(text, 2) == 0xBF;
  let p = read(text, start(if mark { 3 } else { 0 }));
  Stylesheet { text: text, rules: p.rules, decls: p.decls, sels: p.sels, heads: p.heads, names: p.names, uris: p.uris }
}

// The name of a property: `s[from:to]` in lower case, or as it is for a
// custom property.
function property(s: string, from: i32, to: i32): string {
  let name = unescaped(s, from, to, true);
  if starts(name, 0, "--") { name } else { name.to_ascii_lower() }
}

// The declarations `from` to `to` of the tape `decls`.
function listed(s: string, decls: u64[], from: i32, to: i32): Declaration[] {
  let out: Declaration[] = [];
  for k in from..to {
    let w = k * DECLARATION;
    let value = slice_unchecked(s, low(decls[w + 1]), high(decls[w + 1])).to_owned();
    out = out.append(Declaration { name: property(s, low(decls[w]), high(decls[w])), value: value, important: (low(decls[w + 2]) & IMPORTANT) != 0 });
  }
  out
}

// The declarations of the text `text`, which is the value of a `style`
// attribute.
pub function parse_declarations(text: string): Declaration[] {
  let p = declarations(text, start(0), 0, AT_SEMICOLON);
  listed(text, p.decls, 0, p.decls.len() / DECLARATION)
}

// The word `k` of the rule `r`, or 0 for a number that is not a rule.
function (s: Stylesheet) rule_word(r: i32, k: i32): u64 {
  if r < 0 || r >= s.rules.len() / RULE {
    return 0u64;
  }
  s.rules[r * RULE + k]
}

// The rule after the rule `r` and the rules in its block.
function (s: Stylesheet) after(r: i32): i32 {
  high(s.rule_word(r, 0)).max(r + 1)
}

// The rules from `from` to `end` that are not in the block of one of
// them.
function (s: Stylesheet) level(from: i32, end: i32): i32[] {
  let out: i32[] = [];
  let r = from;
  while r < end {
    out = out.append(r);
    r = s.after(r);
  }
  out
}

// The rules at the top of the style sheet, in its order.
pub function (s: Stylesheet) rules(): i32[] {
  s.level(0, s.rules.len() / RULE)
}

// The rules in the block of the `@media` or `@supports` rule `r`.
pub function (s: Stylesheet) rules_in(r: i32): i32[] {
  s.level(r + 1, high(s.rule_word(r, 0)))
}

// The kind of the rule `r`.
pub function (s: Stylesheet) kind(r: i32): RuleKind {
  let k = if r < 0 || r >= s.rules.len() / RULE { R_OTHER } else { low(s.rules[r * RULE]) };
  if k == R_STYLE {
    return Style;
  }
  if k == R_MEDIA {
    return Media;
  }
  if k == R_SUPPORTS {
    return Supports;
  }
  if k == R_FONT_FACE {
    return FontFace;
  }
  if k == R_PAGE {
    return Page;
  }
  if k == R_IMPORT {
    return Import;
  }
  if k == R_NAMESPACE { Namespace } else { Other }
}

// Is the rule `r` an at-rule?
function (s: Stylesheet) is_at(r: i32): bool {
  low(s.rule_word(r, 0)) != R_STYLE
}

// The name of the at-rule `r` in lower case, without the `@`. "" for a
// style rule.
pub function (s: Stylesheet) name(r: i32): string {
  if !s.is_at(r) {
    return "";
  }
  let w = s.rule_word(r, 3);
  unescaped(s.text, low(w), high(w), true).to_ascii_lower()
}

// The text before the block of the rule `r`: the selectors of a style
// rule, or the text after the name of an at-rule.
pub function (s: Stylesheet) prelude(r: i32): string {
  let w = s.rule_word(r, 1);
  slice_unchecked(s.text, low(w), last_end(s.text, low(w), high(w))).to_owned()
}

// The URL of the `@import` rule `r`, or the name of the namespace of the
// `@namespace` rule `r`. "" for a different rule.
pub function (s: Stylesheet) url(r: i32): string {
  let k = low(s.rule_word(r, 0));
  if k != R_IMPORT && k != R_NAMESPACE {
    return "";
  }
  let from = low(s.rule_word(r, 1));
  let t = token(s.text, from);
  let link = link_range(s.text, if low(t) == T_IDENT { skip(s.text, high(t)) } else { from });
  unescaped(s.text, low(link), high(link), false)
}

// The declarations of the rule `r`, in the order of the style sheet.
pub function (s: Stylesheet) declarations(r: i32): Declaration[] {
  let w = s.rule_word(r, 2);
  listed(s.text, s.decls, low(w), high(w))
}

// The selectors of the style rule `r`.
pub function (s: Stylesheet) selectors(r: i32): i32[] {
  let out: i32[] = [];
  if s.is_at(r) {
    return out;
  }
  let w = s.rule_word(r, 3);
  for sel in low(w)..high(w) {
    out = out.append(sel);
  }
  out
}

// The word `k` of the head of the selector `sel`, or 0 for a number that
// is not a selector.
function (s: Stylesheet) head_word(sel: i32, k: i32): u64 {
  if sel < 0 || sel >= s.heads.len() {
    return 0u64;
  }
  s.sels[s.heads[sel] + k]
}

// The text of the selector `sel`.
pub function (s: Stylesheet) selector_text(sel: i32): string {
  let w = s.head_word(sel, 1);
  slice_unchecked(s.text, low(w), high(w)).to_owned()
}

// The specificity of the selector `sel` as one number: the count of the
// ID selectors times 1048576, plus the count of the class selectors, the
// attribute selectors and the pseudo-classes times 1024, plus the count
// of the type selectors and the pseudo-elements. Each count is 1023 at
// the most.
pub function (s: Stylesheet) specificity(sel: i32): i32 {
  low(s.head_word(sel, 0))
}

// The pseudo-element of the selector `sel`, for example `before`. "" for
// a selector without one.
pub function (s: Stylesheet) pseudo_element(sel: i32): string {
  let which = low(s.head_word(sel, 2));
  if which <= 0 || which > PSEUDO_ELEMENTS.len() { "" } else { PSEUDO_ELEMENTS[which - 1] }
}
```

### The tree of an element

A match looks at the element, at its attributes, at the elements before it, and at the elements above it.

```fern
<<the tree of an element>>=
// A document and the path to an element: the elements from the element
// of the document down to the element. With `known`, the tree has the
// keys of each element of the path: its name without the prefix, its ID
// and its classes. A match then does not read them from the document for
// each selector. `above` has a bit for each key of the elements above the
// last element. A style pass also gives `olds` and `starts`: for each
// element of the path, `olds` has the element children of its parent
// from the first one to the element, and `starts` has the start of that
// list. `ranks` has what `ranked_level` gives for each of those lists, and
// `rank_starts` has its start. A different tree has four empty lists.
struct Tree { d: xml.Document, path: i32[], known: bool, locals: string[], ids: string[], classes: string[], above: u64, olds: i32[], starts: i32[], ranks: i32[], rank_starts: i32[] }

// The tree of the last element of `path`, without the keys.
function tree(d: xml.Document, path: i32[]): Tree {
  Tree { d: d, path: path, known: false, locals: [], ids: [], classes: [], above: 0u64, olds: [], starts: [], ranks: [], rank_starts: [] }
}

// The bit of the name `name` of the kind `kind` in a set of keys.
function bit_of(kind: i32, name: str): u64 {
  1u64 << (hashed(kind, name) as u32 >> 26u32) as u64
}

// The bits of the classes of `value`.
function class_bits(value: string): u64 {
  let out = 0u64;
  let at = spaces(value, 0);
  while at < value.len() {
    let end = word_end(value, at);
    out |= bit_of(E_CLASS, slice_unchecked(value, at, end));
    at = spaces(value, end);
  }
  out
}

// The tree of the last element of `path`, with the keys.
function keyed_tree(d: xml.Document, path: i32[]): Tree {
  let locals: string[] = [];
  let ids: string[] = [];
  let classes: string[] = [];
  let above = 0u64;
  for k in 0..path.len() {
    let local = d.local(path[k]);
    let id = d.attribute(path[k], "id").unwrap_or("");
    let class = d.attribute(path[k], "class").unwrap_or("");
    if k + 1 < path.len() {
      above |= bit_of(E_TYPE, local) | class_bits(class) | (if id == "" { 0u64 } else { bit_of(E_ID, id) });
    }
    locals = locals.append(local);
    ids = ids.append(id);
    classes = classes.append(class);
  }
  Tree { d: d, path: path, known: true, locals: locals, ids: ids, classes: classes, above: above, olds: [], starts: [], ranks: [], rank_starts: [] }
}

// Does the tree have the keys of the element `node` at the depth `depth`?
function (t: Tree) knows(depth: i32, node: i32): bool {
  t.known && node == t.path[depth]
}

// The parent of the element at the depth `depth` of the path.
function parent_of(t: Tree, depth: i32): i32 {
  if depth <= 0 { t.d.top() } else { t.path[depth - 1] }
}

// The end of the word of `value` at `i`.
function word_end(value: string, i: i32): i32 {
  let at = i;
  while at < value.len() && (bits(value, at) & SPACE) == 0 {
    at += 1;
  }
  at
}

// Is `word` one of the words of `value`, which white space separates?
function has_word(value: string, word: string): bool {
  let at = 0;
  while at < value.len() {
    let from = spaces(value, at);
    at = word_end(value, from);
    if at > from && at - from == word.len() && slice_unchecked(value, from, at) == word {
      return true;
    }
  }
  false
}

// Does `v` start with `w` and then `-`, or is it `w`?
function dashed(v: string, w: string): bool {
  v == w || v.len() > w.len() && starts(v, 0, w) && v[w.len()] == 45u8
}

// Does the value `v` of an attribute have the text `w` in the way of the
// operator `op`?
function compares(op: i32, v: string, w: string): bool {
  if op == A_EQUAL {
    return v == w;
  }
  if op == A_WORD || op == A_DASH {
    return if op == A_WORD { has_word(v, w) } else { dashed(v, w) };
  }
  if w == "" || v.len() < w.len() {
    return false;
  }
  if op == A_PREFIX {
    return starts(v, 0, w);
  }
  if op == A_SUFFIX { starts(v, v.len() - w.len(), w) } else { v.contains(w) }
}

// Do the elements `a` and `b` have the same name?
function same_name(d: xml.Document, a: i32, b: i32): bool {
  d.local(a) == d.local(b) && d.namespace(a) == d.namespace(b)
}

// Does the child `child` count for the place of `node`?
function counts(d: xml.Document, child: i32, node: i32, typed: bool): bool {
  if child == node || !d.is_element(child) {
    return child == node;
  }
  !typed || same_name(d, child, node)
}

// The place of the element `node` in the element children of `parent`,
// from 1. With `typed`, only the children with the name of `node` count.
// With `last`, the count starts at the last child. 0 when `node` is not a
// child of `parent`.
function ordinal(d: xml.Document, parent: i32, node: i32, typed: bool, last: bool): i32 {
  let count = 0;
  let place = 0;
  let at = d.first(parent);
  while true {
    let Some(child) = at else {
      return if place == 0 { 0 } else if last { count - place + 1 } else { place };
    };
    if counts(d, child, node, typed) {
      count += 1;
      place = if child == node { count } else { place };
    }
    if child == node && !last {
      return place;
    }
    at = d.next(parent, child);
  }
}

// The element children of `parent` before `node`, in the order of the
// document.
function elements_before(d: xml.Document, parent: i32, node: i32): i32[] {
  let out: i32[] = [];
  let at = d.first(parent);
  while true {
    let Some(child) = at else {
      return out;
    };
    if child == node {
      return out;
    }
    if d.is_element(child) {
      out = out.append(child);
    }
    at = d.next(parent, child);
  }
}

// The end in `t.olds` of the list of the depth `depth`: the place after
// the element of the path.
function (t: Tree) level_end(depth: i32): i32 {
  if depth + 1 < t.starts.len() { t.starts[depth + 1] } else { t.olds.len() }
}

// The place of the element `node` at the depth `depth` in its list of
// `t.olds`, from 0, or -1 when the tree does not have the list. The nodes
// of a list go up.
function (t: Tree) level_place(depth: i32, node: i32): i32 {
  if depth >= t.starts.len() {
    return -1;
  }
  let from = t.starts[depth];
  let to = t.level_end(depth);
  if node == t.path[depth] {
    return to - from - 1;
  }
  let lo = from;
  while lo < to {
    let at = (lo + to) / 2;
    if t.olds[at] == node {
      return at - from;
    }
    if t.olds[at] < node {
      lo = at + 1;
    } else {
      to = at;
    }
  }
  -1
}

// What a style pass must know of the elements of one parent: nothing, the
// count of them, or also their places among the elements of one name.
const NEED_NONE: i32 = 0;

const NEED_COUNT: i32 = 1;

const NEED_TYPED: i32 = 2;

// What the part `w` of a selector needs of a style pass.
function need_of(w: u64): i32 {
  let kind = low(w) & 255;
  let flags = low(w) >> 8;
  if kind == E_NTH {
    return if (flags & N_TYPED) != 0 { NEED_TYPED } else if (flags & N_LAST) != 0 { NEED_COUNT } else { NEED_NONE };
  }
  if kind != E_PSEUDO || flags < P_LAST_CHILD || flags >= P_EMPTY {
    return NEED_NONE;
  }
  if flags >= P_FIRST_OF_TYPE { NEED_TYPED } else { NEED_COUNT }
}

// What the selectors of `s` need of a style pass.
function (s: Stylesheet) need(): i32 {
  let out = NEED_NONE;
  for head in s.heads {
    let i = head + HEAD;
    while i < high(s.sels[head]) {
      out = out.max(need_of(s.sels[i]));
      i += s.part_size(i);
    }
  }
  out
}

// `ranks` with the count of the elements of `parent`. For `NEED_TYPED`, each
// element then has its place among the elements with its name, and the
// index in `ranks` of the count of those elements.
function ranked_level(own ranks: i32[], d: xml.Document, parent: i32, need: i32): i32[] {
  let kids = d.elements(parent);
  ranks = ranks.append(kids.len());
  if need != NEED_TYPED {
    return ranks;
  }
  let first = ranks.len() + 2 * kids.len();
  let ids: Map[string, i32] = Map { };
  let totals: i32[] = [];
  for kid in kids {
    let name = d.namespace(kid) + " " + d.local(kid);
    let id = ids.get(name).unwrap_or(totals.len());
    if id == totals.len() {
      ids = ids.insert(name, id);
      totals = totals.append(0);
    }
    totals = totals.with(id, totals[id] + 1);
    ranks = ranks.append(totals[id]).append(first + id);
  }
  ranks.concat(totals)
}

// The place of the element `node` at the depth `depth` in the element
// children of its parent, as `ordinal` gives it.
function place_of(t: Tree, depth: i32, node: i32, typed: bool, last: bool): i32 {
  let k = t.level_place(depth, node);
  if k < 0 {
    return ordinal(t.d, parent_of(t, depth), node, typed, last);
  }
  if !typed && !last {
    return k + 1;
  }
  let base = t.rank_starts[depth];
  if !typed {
    return t.ranks[base] - k;
  }
  let place = t.ranks[base + 1 + 2 * k];
  if last { t.ranks[t.ranks[base + 2 + 2 * k]] - place + 1 } else { place }
}

// Does the element `node` have no element and no text in it?
function is_empty(d: xml.Document, node: i32): bool {
  let at = d.first(node);
  while true {
    let Some(child) = at else {
      return true;
    };
    if d.is_element(child) || d.value(child) != "" && !is_remark(d, child) {
      return false;
    }
    at = d.next(node, child);
  }
}

// Is the node `n` a comment or a processing instruction?
function is_remark(d: xml.Document, n: i32): bool {
  match d.kind(n) {
    xml.Comment => {
      return true;
    },
    xml.Instruction => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

// Is the element `node` a link: `a`, `area` or `link` with `href`?
function is_link(d: xml.Document, node: i32): bool {
  if !d.has_local(node, "a") && !d.has_local(node, "area") && !d.has_local(node, "link") {
    return false;
  }
  if let Some(_) = d.attribute(node, "href") {
    return true;
  }
  false
}

// The language that the element `node` gives, in lower case.
function lang_of(d: xml.Document, node: i32): Option[string] {
  if let Some(v) = d.attribute(node, "xml:lang") {
    return Some(v.to_ascii_lower());
  }
  if let Some(v) = d.attribute(node, "lang") {
    return Some(v.to_ascii_lower());
  }
  None
}

// Is `an+b` the number `place` for an `n` that is not negative?
function nth_holds(a: i32, b: i32, place: i32): bool {
  let rest = place as i64 - b as i64;
  if a == 0 || place == 0 {
    return place != 0 && rest == 0i64;
  }
  rest % (a as i64) == 0i64 && rest / (a as i64) >= 0i64
}
```

### Matching

`chain` reads the parts of a selector from the element. It gives one of four results, as the selector matchers of the browsers do. `Fails` tells that a different element can match the same parts. `FailsSiblings` tells that no sibling can match them, and `FailsAll` tells that no element can. Thus a selector with many combinators does not make the match try each set of elements.

```fern
<<matching>>=
@derive(cmp.Eq)
enum Outcome { Matches, Fails, FailsSiblings, FailsAll }

// The name of the part at `i`.
function (s: Stylesheet) word(i: i32): str {
  let w = s.sels[i];
  if (low(w) >> 8 & NAMED) != 0 {
    return s.names[high(w)];
  }
  slice_unchecked(s.text, high(w), low(s.sels[i + 1]))
}

// Does the element `node` have the name and the namespace of the type
// part at `i`?
function (s: Stylesheet) typed(i: i32, t: Tree, depth: i32, node: i32): bool {
  let d = t.d;
  let space = high(s.sels[i + 1]);
  let any = (low(s.sels[i]) & 255) == E_SPACE;
  if space == NS_ANY {
    return any || (if t.knows(depth, node) { t.locals[depth] == s.word(i) } else { d.has_local(node, s.word(i)) });
  }
  let uri = if space >= 0 { s.uris[space] } else { "" };
  if any { d.namespace(node) == uri } else { d.named_in(node, uri, s.word(i)) }
}

// The value of the attribute of the element `node` that the part at `i`
// names.
function (s: Stylesheet) attribute_of(i: i32, d: xml.Document, node: i32): Option[string] {
  let space = high(s.sels[i + 1]);
  if space == NS_NONE {
    return d.attribute(node, s.word(i));
  }
  if space >= 0 {
    return d.attribute_in(node, s.uris[space], s.word(i));
  }
  for a in d.attributes(node) {
    if a.local == s.word(i) {
      return Some(a.value);
    }
  }
  None
}

// The count of the words of the attribute selector at `i` when the
// element `node` has the attribute, or 0.
function (s: Stylesheet) attributed(i: i32, d: xml.Document, node: i32): i32 {
  let op = low(s.sels[i]) >> 8 & 15;
  let Some(v) = s.attribute_of(i, d, node) else {
    return 0;
  };
  if op == A_EXISTS {
    return PART;
  }
  let want = s.word(i + PART);
  let caseless = (low(s.sels[i + PART]) >> 8 & CASELESS) != 0;
  let ok = if caseless { compares(op, v.to_ascii_lower(), want.to_ascii_lower()) } else { compares(op, v, want) };
  if ok { 2 * PART } else { 0 }
}

// Does the element `node` have the ID or the class of the part at `i`?
function (s: Stylesheet) marked(i: i32, t: Tree, depth: i32, node: i32): bool {
  let by_class = (low(s.sels[i]) & 255) == E_CLASS;
  if t.knows(depth, node) {
    return if by_class { has_word(t.classes[depth], s.word(i)) } else { t.ids[depth] == s.word(i) };
  }
  let Some(v) = t.d.attribute(node, if by_class { "class" } else { "id" }) else {
    return false;
  };
  if by_class { has_word(v, s.word(i)) } else { v == s.word(i) }
}

// Is the element `node` at the depth `depth` in the state of the
// pseudo-class `which`?
function structural(which: i32, t: Tree, depth: i32, node: i32): bool {
  if which >= P_EMPTY {
    if which == P_ROOT {
      return depth == 0;
    }
    return if which == P_EMPTY { is_empty(t.d, node) } else { which == P_LINK && is_link(t.d, node) };
  }
  let typed = which >= P_FIRST_OF_TYPE;
  let side = if typed { which - 3 } else { which };
  let first = side == P_LAST_CHILD || place_of(t, depth, node, typed, false) == 1;
  first && (side == P_FIRST_CHILD || place_of(t, depth, node, typed, true) == 1)
}

// Does the element `node`, or the nearest element above it with a
// language, have the language of the part at `i`?
function (s: Stylesheet) speaks(i: i32, t: Tree, depth: i32, node: i32): bool {
  let want = s.word(i).to_ascii_lower();
  let at = node;
  let k = depth;
  while true {
    if let Some(v) = lang_of(t.d, at) {
      return dashed(v, want);
    }
    if k <= 0 {
      return false;
    }
    k -= 1;
    at = t.path[k];
  }
}

// The count of the words of the part at `i`.
function (s: Stylesheet) part_size(i: i32): i32 {
  let w = low(s.sels[i]);
  if (w & 255) == E_ATTRIBUTE && (w >> 8 & 15) != A_EXISTS { 2 * PART } else { PART }
}

// The count of the words of the `:not()` at `i` when the element `node`
// matches no compound selector of its argument, or 0.
function (s: Stylesheet) refuses(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let end = i + PART + high(s.sels[i]);
  let at = i + PART;
  let every = true;
  while at < end {
    let bar = (low(s.sels[at]) & 255) == E_OR;
    if bar && every {
      return 0;
    }
    let size = if bar || !every { 0 } else { s.holds(at, t, depth, node) };
    every = bar || every && size != 0;
    at += if size != 0 { size } else { s.part_size(at) };
  }
  if every { 0 } else { end - i }
}

// The count of the words of the pseudo-class at `i` when the element
// `node` is in its state, or 0.
function (s: Stylesheet) stated(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let w = s.sels[i];
  let kind = low(w) & 255;
  let flags = low(w) >> 8;
  if kind == E_NOT {
    return s.refuses(i, t, depth, node);
  }
  let ok = if kind == E_PSEUDO {
    structural(flags, t, depth, node)
  } else if kind == E_LANG {
    s.speaks(i, t, depth, node)
  } else {
    kind == E_NTH && nth_holds(high(w), low(s.sels[i + 1]), place_of(t, depth, node, (flags & N_TYPED) != 0, (flags & N_LAST) != 0))
  };
  if ok { PART } else { 0 }
}

// The count of the words of the part at `i` when the element `node` at
// the depth `depth` has what the part tells, or 0.
function (s: Stylesheet) holds(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let kind = low(s.sels[i]) & 255;
  if kind == E_TYPE || kind == E_SPACE {
    return if s.typed(i, t, depth, node) { PART } else { 0 };
  }
  if kind == E_ID || kind == E_CLASS {
    return if s.marked(i, t, depth, node) { PART } else { 0 };
  }
  if kind == E_ATTRIBUTE { s.attributed(i, t.d, node) } else { s.stated(i, t, depth, node) }
}

// Match the parts from `rest` with an element above the element at the
// depth `depth`: with its parent for `child`, or with each element above
// it.
function (s: Stylesheet) above(rest: i32, end: i32, t: Tree, depth: i32, child: bool): Outcome {
  let k = depth - 1;
  while k >= 0 {
    let r = s.chain(rest, end, t, k, t.path[k]);
    if r == Matches || r == FailsAll {
      return r;
    }
    if child {
      return FailsSiblings;
    }
    k -= 1;
  }
  FailsAll
}

// Match the parts from `rest` with the elements `from` to `to` of
// `list`, which are the element children before an element at the depth
// `depth`, from the last one. With `next`, only the last one can match.
function (s: Stylesheet) beside(rest: i32, end: i32, t: Tree, depth: i32, next: bool, list: i32[], from: i32, to: i32): Outcome {
  let k = to - 1;
  while k >= from {
    let r = s.chain(rest, end, t, depth, list[k]);
    if next || r != Fails {
      return r;
    }
    k -= 1;
  }
  FailsSiblings
}

// Match the parts after the combinator at `i` with the elements that the
// combinator gives for the element `node`.
function (s: Stylesheet) related(i: i32, end: i32, t: Tree, depth: i32, node: i32): Outcome {
  let how = low(s.sels[i]) >> 8;
  let rest = i + PART;
  if how == C_CHILD || how == C_DESCENDANT {
    return s.above(rest, end, t, depth, how == C_CHILD);
  }
  let k = t.level_place(depth, node);
  if k >= 0 {
    return s.beside(rest, end, t, depth, how == C_NEXT, t.olds, t.starts[depth], t.starts[depth] + k);
  }
  let before = elements_before(t.d, parent_of(t, depth), node);
  s.beside(rest, end, t, depth, how == C_NEXT, before, 0, before.len())
}

// Match the parts from `at` to `end` with the element `node` at the
// depth `depth` of the path.
function (s: Stylesheet) chain(at: i32, end: i32, t: Tree, depth: i32, node: i32): Outcome {
  let i = at;
  while i < end && (low(s.sels[i]) & 255) != E_COMBINATOR {
    let size = s.holds(i, t, depth, node);
    if size == 0 {
      return Fails;
    }
    i += size;
  }
  if i >= end { Matches } else { s.related(i, end, t, depth, node) }
}

// Does the selector `sel` match the last element of `path`? `path` has
// the elements of the document `d` from its element down to the element.
pub function (s: Stylesheet) matches(sel: i32, d: xml.Document, path: i32[]): bool {
  if sel < 0 || sel >= s.heads.len() || path.len() == 0 {
    return false;
  }
  let head = s.heads[sel];
  let depth = path.len() - 1;
  s.chain(head + HEAD, high(s.sels[head]), tree(d, path), depth, path[depth]) == Matches
}
```

### Media

A `Media` value tells what a program shows a document on. A media query compares the features of the value with its numbers and its words.

```fern
<<media>>=
// What a document is shown on. `kind` is a media type in lower case, such
// as "screen" or "print". The lengths are in CSS pixels, `resolution` is
// in dots for each CSS pixel, and `em` is the size of the initial font.
// `keywords` has a name and then a value for each feature whose value is
// a word.
pub struct Media {
  kind: string,
  width: f64,
  height: f64,
  device_width: f64,
  device_height: f64,
  resolution: f64,
  color: i32,
  color_index: i32,
  monochrome: i32,
  em: f64,
  keywords: string[],
}

// A screen with a viewport of `width` by `height` CSS pixels, with 8 bits
// for each colour, a mouse, and no preference of the user.
pub function screen(width: f64, height: f64): Media {
  Media {
    kind: "screen",
    width: width,
    height: height,
    device_width: width,
    device_height: height,
    resolution: 1.0,
    color: 8,
    color_index: 0,
    monochrome: 0,
    em: 16.0,
    keywords: [
      "scan", "progressive", "grid", "0", "update", "fast", "overflow-block", "scroll", "overflow-inline", "scroll", "color-gamut", "srgb", "pointer", "fine", "hover", "hover", "any-pointer", "fine", "any-hover", "hover",
      "prefers-color-scheme", "light", "prefers-reduced-motion", "no-preference", "prefers-contrast", "no-preference", "prefers-reduced-transparency", "no-preference", "forced-colors", "none", "inverted-colors", "none", "scripting", "none", "dynamic-range", "standard", "video-dynamic-range", "standard", "display-mode", "browser",
    ],
  }
}

// `m` with the value `value` for the feature `name`, which are in lower
// case. The feature is one whose value is a word, such as
// `prefers-color-scheme`.
pub function (m: Media) set(name: string, value: string): Media {
  let k = 0;
  while k + 1 < m.keywords.len() {
    if m.keywords[k] == name {
      return Media { ...m, keywords: m.keywords.with(k + 1, value) };
    }
    k += 2;
  }
  Media { ...m, keywords: m.keywords.append(name).append(value) }
}

// The value of the feature `name` whose value is a word.
function (m: Media) keyword(name: string): Option[string] {
  if name == "orientation" {
    return Some(if m.height >= m.width { "portrait" } else { "landscape" });
  }
  let k = 0;
  while k + 1 < m.keywords.len() {
    if m.keywords[k] == name {
      return Some(m.keywords[k + 1]);
    }
    k += 2;
  }
  None
}

// A value of a media feature: its kind, its number, and the position
// after it in the text. A length is in CSS pixels, and a resolution is in
// dots for each CSS pixel.
struct Quantity { kind: Measure, v: f64, end: i32 }

// `Percentage` is only in the arguments of a colour function.
@derive(cmp.Eq)
enum Measure { NoValue, Count, Pixels, Ratio, Resolution, Percentage }

// The features that have a range, in the order that `ranged` reads.
const RANGED: string[] = ["width", "height", "device-width", "device-height", "aspect-ratio", "device-aspect-ratio", "color", "color-index", "monochrome", "resolution"];

// `a / b`, or 0 when `b` is 0.
function ratio(a: f64, b: f64): f64 {
  if b == 0.0 { 0.0 } else { a / b }
}

// The length of the feature `k` of `RANGED`, for `k` less than 4.
function (m: Media) length_of(k: i32): f64 {
  if k < 2 {
    return if k == 0 { m.width } else { m.height };
  }
  if k == 2 { m.device_width } else { m.device_height }
}

// The count of the feature `k` of `RANGED`, for `k` from 6 to 8.
function (m: Media) count_of(k: i32): i32 {
  if k == 6 {
    return m.color;
  }
  if k == 7 { m.color_index } else { m.monochrome }
}

// The value of the feature `k` of `RANGED`.
function (m: Media) ranged(k: i32): Quantity {
  if k < 4 {
    return Quantity { kind: Pixels, v: m.length_of(k), end: 0 };
  }
  if k < 6 {
    let v = if k == 4 { ratio(m.width, m.height) } else { ratio(m.device_width, m.device_height) };
    return Quantity { kind: Ratio, v: v, end: 0 };
  }
  if k < 9 {
    return Quantity { kind: Count, v: m.count_of(k) as f64, end: 0 };
  }
  Quantity { kind: Resolution, v: m.resolution, end: 0 }
}

// The units of a length, and then the units of a resolution.
const UNITS: string[] = ["px", "cm", "mm", "q", "in", "pt", "pc", "em", "rem", "ex", "ch", "vw", "vh", "vmin", "vmax", "dppx", "x", "dpi", "dpcm"];

// The CSS pixels of the first seven units.
const PIXELS: f64[] = [1.0, 37.79527559055118, 3.7795275590551185, 0.9448818897637796, 96.0, 1.3333333333333333, 16.0];

// The first unit of a resolution in `UNITS`.
const U_RESOLUTION: i32 = 15;

// The places of `em`, `rem` and `ch` in `UNITS`.
const U_EM: i32 = 7;

const U_REM: i32 = 8;

const U_CH: i32 = 10;

// The CSS pixels of one of the unit `k` of `UNITS`, which is a unit of a
// length. The units `ex` and `ch` are one half of the font size.
function (m: Media) pixels(k: i32): f64 {
  if k < 7 {
    return PIXELS[k];
  }
  if k < 11 {
    return if k < 9 { m.em } else { m.em * 0.5 };
  }
  if k < 13 {
    return (if k == 11 { m.width } else { m.height }) / 100.0;
  }
  (if k == 13 { m.width.min(m.height) } else { m.width.max(m.height) }) / 100.0
}

// The letters of each unit of `UNITS` in one number, with the first
// letter in the highest byte that the unit uses.
const UNIT_KEYS: u32[] = [0x7078u32, 0x636Du32, 0x6D6Du32, 0x71u32, 0x696Eu32, 0x7074u32, 0x7063u32, 0x656Du32, 0x72656Du32, 0x6578u32, 0x6368u32, 0x7677u32, 0x7668u32, 0x766D696Eu32, 0x766D6178u32, 0x64707078u32, 0x78u32, 0x647069u32, 0x6470636Du32];

// Is `b` an ASCII letter?
@inline
function is_letter(b: i32): bool {
  let c = (b | 32) - 97;
  c >= 0 && c < 26
}

// The letters `s[from:to]` in lower case in one number, or 0 when the
// range is not one to four ASCII letters.
@inline
function unit_key(s: string, from: i32, to: i32): u32 {
  if to <= from || to - from > 4 {
    return 0u32;
  }
  let key = 0u32;
  for k in from..to {
    if !is_letter(s[k] as i32) {
      return 0u32;
    }
    key = key << 8u32 | s[k] as u32 | 32u32;
  }
  key
}

// The place in `UNITS` of the unit with the key `key`, or -1.
@inline
function unit_place(key: u32): i32 {
  for k in 0..UNIT_KEYS.len() {
    if UNIT_KEYS[k] == key {
      return k;
    }
  }
  -1
}

// The place in `UNITS` of the unit `s[from:to]`, or -1.
function unit_of(s: string, from: i32, to: i32): i32 {
  let key = unit_key(s, from, to);
  if key != 0u32 {
    return unit_place(key);
  }
  UNITS.index_of(lowered(s, from, to)).unwrap_or(-1)
}

// The quantity of the number `v` with the unit `s[from:to]`.
function (m: Media) measured(v: f64, s: string, from: i32, to: i32): Quantity {
  let k = unit_of(s, from, to);
  if k < 0 {
    return Quantity { kind: NoValue, v: 0.0, end: to };
  }
  if k < U_RESOLUTION {
    return Quantity { kind: Pixels, v: v * m.pixels(k), end: to };
  }
  let dots = if k < 17 { v } else if k == 17 { v / 96.0 } else { v * 2.54 / 96.0 };
  Quantity { kind: Resolution, v: dots, end: to }
}

// The name `s[from:to]` in lower case.
function lowered(s: string, from: i32, to: i32): string {
  unescaped(s, from, to, true).to_ascii_lower()
}

// The powers of ten that a number of 15 digits can need.
const POWERS: f64[] = [1.0, 10.0, 100.0, 1000.0, 10000.0, 100000.0, 1000000.0, 10000000.0, 100000000.0, 1000000000.0, 10000000000.0, 100000000000.0, 1000000000000.0, 10000000000000.0, 100000000000000.0, 1000000000000000.0];

// The low 56 bits of a number.
const LOW56: u64 = 0xFFFFFFFFFFFFFFu64;

// The digits at `at` after the digits of `start`. The number of all the
// digits is in the low 56 bits, and the count of the digits is above
// them. The count stays less than 256.
@inline
function more_digits(s: string, at: i32, start: u64): u64 {
  let whole = start & LOW56;
  let k = at;
  let c = byte(s, k) - 48;
  while c >= 0 && c <= 9 {
    whole = whole * 10u64 + c as u64;
    k += 1;
    c = byte(s, k) - 48;
  }
  (start >> 56u64) + (k - at).min(100) as u64 << 56u64 | whole & LOW56
}

// The number at `at` when it has 15 digits at the most and no exponent.
// One division of two numbers that are exact gives such a number. `kind`
// is `Count`, and `end` is the position after the number. `kind` is
// `NoValue` for a different number, and when no number is at `at`.
@inline
function plain_number(s: string, at: i32): Quantity {
  let b = byte(s, at);
  let from = if b == 43 || b == 45 { at + 1 } else { at };
  let first = more_digits(s, from, 0u64);
  let n1 = (first >> 56u64) as i32;
  let dotted = byte(s, from + n1) == 46 && (bits(s, from + n1 + 1) & DIGIT) != 0;
  let all = if dotted { more_digits(s, from + n1 + 1, first) } else { first };
  let n = (all >> 56u64) as i32;
  let end = if dotted { from + n + 1 } else { from + n };
  if n == 0 || n > 15 || exponent_at(s, end) {
    return Quantity { kind: NoValue, v: 0.0, end: at };
  }
  let size = ((all & LOW56) as i64) as f64 / POWERS[n - n1];
  Quantity { kind: Count, v: if b == 45 { -size } else { size }, end: end }
}

// The number of the token at `at`, which is a number or a dimension.
function number_at(s: string, at: i32): Option[f64] {
  let q = plain_number(s, at);
  if q.kind == NoValue {
    return slice_unchecked(s, at, number_end(s, at)).parse[f64]().ok();
  }
  Some(q.v)
}

// The ratio whose first number is `v` and whose `/` is at `slash`.
function over(s: string, v: f64, slash: i32): Quantity {
  let at = skip(s, slash + 1);
  let t = token(s, at);
  let Some(w) = number_at(s, at) else {
    return Quantity { kind: NoValue, v: 0.0, end: at };
  };
  if low(t) != T_NUMBER || w <= 0.0 {
    return Quantity { kind: NoValue, v: 0.0, end: high(t) };
  }
  Quantity { kind: Ratio, v: v / w, end: high(t) }
}

// The quantity at `at` in `s[:to]`: a number, a number with a unit, or
// two numbers with `/` between them.
function (m: Media) quantity(s: string, at: i32, to: i32): Quantity {
  let t = token(s, at);
  let k = low(t);
  if at >= to || k != T_NUMBER && k != T_DIMENSION {
    return Quantity { kind: NoValue, v: 0.0, end: at };
  }
  let Some(v) = number_at(s, at) else {
    return Quantity { kind: NoValue, v: 0.0, end: high(t) };
  };
  if k == T_DIMENSION {
    return m.measured(v, s, number_end(s, at), high(t));
  }
  let slash = skip(s, high(t));
  if slash < to && byte(s, slash) == 47 {
    return over(s, v, slash);
  }
  Quantity { kind: Count, v: v, end: high(t) }
}
```

### Media features

A feature in parentheses has one of four forms: a name, a name with a value, a name that an operator compares with a value, or a name between two values.

```fern
<<media features>>=
// The operators of a range.
const O_EQUAL: i32 = 0;

const O_LESS: i32 = 1;

const O_LESS_EQUAL: i32 = 2;

const O_MORE: i32 = 3;

const O_MORE_EQUAL: i32 = 4;

// The operator at `at` and the position after it, or -1 and `at`.
function operator(s: string, at: i32): u64 {
  let b = byte(s, at);
  if b == 61 {
    return pair(O_EQUAL, at + 1);
  }
  if b != 60 && b != 62 {
    return pair(-1, at);
  }
  let strict = if b == 60 { O_LESS } else { O_MORE };
  if byte(s, at + 1) == 61 { pair(strict + 1, at + 2) } else { pair(strict, at + 1) }
}

// The operator `op'` for which `a op b` is `b op' a`.
function mirrored(op: i32): i32 {
  if op == O_EQUAL { op } else { (op - 1 ^ 2) + 1 }
}

// Is `a op b` true?
function ordered(a: f64, op: i32, b: f64): bool {
  if op == O_EQUAL {
    return a == b;
  }
  if op == O_LESS || op == O_LESS_EQUAL {
    return a < b || op == O_LESS_EQUAL && a == b;
  }
  a > b || op == O_MORE_EQUAL && a == b
}

// Can a feature of the kind `kind` compare with `q`? A length compares
// with the number 0, and a ratio compares with a number.
function comparable(kind: Measure, q: Quantity): bool {
  if q.kind == kind {
    return true;
  }
  q.kind == Count && (kind == Ratio || kind == Pixels && q.v == 0.0)
}

// The value of `feature op q` for the feature `k` of `RANGED`.
function (m: Media) compared(k: i32, op: i32, q: Quantity): i32 {
  let have = m.ranged(k);
  if comparable(have.kind, q) { truth(ordered(have.v, op, q.v)) } else { V_UNKNOWN }
}

// The value of the feature `name` with no value.
function (m: Media) present(name: string): i32 {
  if let Some(k) = RANGED.index_of(name) {
    return truth(m.ranged(k).v != 0.0);
  }
  let Some(have) = m.keyword(name) else {
    return V_UNKNOWN;
  };
  truth(have != "none" && have != "0" && have != "no-preference")
}

// The value of the feature `name` whose value is the word or the number
// at `at` in `s[:to]`.
function (m: Media) worded(name: string, s: string, at: i32, to: i32): i32 {
  let t = token(s, at);
  let Some(have) = m.keyword(name) else {
    return V_UNKNOWN;
  };
  if low(t) != T_IDENT && low(t) != T_NUMBER || skip(s, high(t)) < to {
    return V_UNKNOWN;
  }
  truth(word_is(s, at, high(t), have))
}

// The value of the feature `name` with the value at `at` in `s[:to]`.
function (m: Media) plain(name: string, s: string, at: i32, to: i32): i32 {
  let least = starts(name, 0, "min-");
  let prefixed = least || starts(name, 0, "max-");
  let base = if prefixed { slice_unchecked(name, 4, name.len()).to_owned() } else { name };
  let Some(k) = RANGED.index_of(base) else {
    return if prefixed { V_UNKNOWN } else { m.worded(name, s, at, to) };
  };
  let q = m.quantity(s, at, to);
  if skip(s, q.end) < to {
    return V_UNKNOWN;
  }
  let op = if !prefixed { O_EQUAL } else if least { O_MORE_EQUAL } else { O_LESS_EQUAL };
  m.compared(k, op, q)
}

// The value of the range in `s[:to]` whose name is `name` and whose
// operator is at `at`.
function (m: Media) range_after(name: string, s: string, at: i32, to: i32): i32 {
  let op = operator(s, at);
  let q = m.quantity(s, skip(s, high(op)), to);
  let Some(k) = RANGED.index_of(name) else {
    return V_UNKNOWN;
  };
  if low(op) < 0 || skip(s, q.end) < to { V_UNKNOWN } else { m.compared(k, low(op), q) }
}

// Do the two operators of a range with two values have one direction?
function one_direction(a: i32, b: i32): bool {
  a != O_EQUAL && b != O_EQUAL && a <= O_LESS_EQUAL == b <= O_LESS_EQUAL
}

// The value of the second part of a range in `s[:to]`: the feature `k`,
// the operator at `at`, and a quantity. `first` is the operator of the
// first part, and `left` is its value.
function (m: Media) range_end(k: i32, first: i32, left: i32, s: string, at: i32, to: i32): i32 {
  if at >= to {
    return left;
  }
  let op = operator(s, at);
  let q = m.quantity(s, skip(s, high(op)), to);
  if low(op) < 0 || skip(s, q.end) < to || !one_direction(first, low(op)) {
    return V_UNKNOWN;
  }
  joined(left, m.compared(k, low(op), q), false)
}

// The value of the range in `s[from:to]` that starts with a quantity.
function (m: Media) range_before(s: string, from: i32, to: i32): i32 {
  let q = m.quantity(s, from, to);
  let op = operator(s, skip(s, q.end));
  let at = skip(s, high(op));
  let t = token(s, at);
  if q.kind == NoValue || low(op) < 0 || low(t) != T_IDENT || at >= to {
    return V_UNKNOWN;
  }
  let Some(k) = RANGED.index_of(lowered(s, at, high(t))) else {
    return V_UNKNOWN;
  };
  m.range_end(k, low(op), m.compared(k, mirrored(low(op)), q), s, skip(s, high(t)), to)
}

// The value of the media feature `s[from:to]`, which is the text between
// two parentheses. `from` is the position of its first token.
function (m: Media) feature(s: string, from: i32, to: i32): i32 {
  let t = token(s, from);
  if low(t) != T_IDENT || from >= to {
    return m.range_before(s, from, to);
  }
  let name = lowered(s, from, high(t));
  let after = skip(s, high(t));
  if after >= to {
    return m.present(name);
  }
  if byte(s, after) == 58 {
    return m.plain(name, s, skip(s, after + 1), to);
  }
  m.range_after(name, s, after, to)
}
```

### Conditions

The condition of an `@supports` rule and the condition of a media query have the same structure. A part in parentheses has a value. `not` changes the value of a part, and `and` or `or` joins the values of some parts.

A value is true, false or not known. The value of a part that the module cannot read is not known, as the specifications tell: a later version of CSS can give a meaning to the part. A condition whose value is not known is not true. `INVALID` is the value of a text that is not a condition.

```fern
<<conditions>>=
const V_FALSE: i32 = 0;

const V_TRUE: i32 = 1;

const V_UNKNOWN: i32 = 2;

const V_INVALID: i32 = 3;

// The largest depth of the parentheses of a condition. The value of a
// part that is deeper is not known.
pub const NESTING: i32 = 32;

// What a condition is about: the media of a media query, or the function
// that tells if the program supports a declaration. `queries` is true for
// a media query.
struct Terms { media: Media, can: (string, string) => bool, queries: bool }

function truth(b: bool): i32 {
  if b { V_TRUE } else { V_FALSE }
}

// The value of `not v`.
function inverted(v: i32): i32 {
  if v == V_TRUE {
    return V_FALSE;
  }
  if v == V_FALSE { V_TRUE } else { v }
}

// The value of `a and b`, or of `a or b` when `either` is true.
function joined(a: i32, b: i32, either: bool): i32 {
  if a == V_INVALID || b == V_INVALID {
    return V_INVALID;
  }
  let decides = truth(either);
  if a == decides || b == decides {
    return decides;
  }
  if a == V_UNKNOWN || b == V_UNKNOWN { V_UNKNOWN } else { inverted(decides) }
}

// Is the token at `at` the name `word`?
function names(s: string, at: i32, word: string): bool {
  let t = token(s, at);
  low(t) == T_IDENT && word_is(s, at, high(t), word)
}

// Is `text` one selector that the module can read?
function selects(text: string): bool {
  if stop_at(text, 0, AT_CURLY) < text.len() {
    return false;
  }
  let sheet = parse(text + "{}");
  let rules = sheet.rules();
  rules.len() == 1 && sheet.selectors(rules[0]).len() == 1
}

// The value of the function whose name starts at `at` and whose
// arguments are `s[open:to]`.
function (c: Terms) called(s: string, at: i32, open: i32, to: i32): i32 {
  if c.queries || !word_is(s, at, open - 1, "selector") {
    return V_UNKNOWN;
  }
  truth(selects(slice_unchecked(s, open, to).to_owned()))
}

// The value of the declaration `s[from:to]` of an `@supports` condition.
// `from` is the position of its first token.
function (c: Terms) declared(s: string, from: i32, to: i32): i32 {
  let t = token(s, from);
  let colon = skip(s, high(t));
  if low(t) != T_IDENT || colon >= to || byte(s, colon) != 58 {
    return V_UNKNOWN;
  }
  let start = skip(s, colon + 1);
  let v = value_scan(s, start, 1 << T_CLOSE_PAREN);
  if v.bad {
    return V_UNKNOWN;
  }
  let end = if is_important(s, v) { v.before } else { v.last };
  truth(c.can(property(s, from, high(t)), slice_unchecked(s, start, end.min(to)).to_owned()))
}

// The value of the text `s[from:to]` between two parentheses.
function (c: Terms) grouped(s: string, from: i32, to: i32, depth: i32): i32 {
  let at = skip(s, from);
  let t = token(s, at);
  let k = low(t);
  let next = low(token(s, skip(s, high(t))));
  let inner = k == T_OPEN_PAREN || k == T_FUNCTION || names(s, at, "not") && (next == T_OPEN_PAREN || next == T_FUNCTION);
  if !inner {
    return if c.queries { c.media.feature(s, at, to) } else { c.declared(s, at, to) };
  }
  if depth >= NESTING {
    return V_UNKNOWN;
  }
  let v = c.condition(s, from, to, depth + 1, true);
  if v == V_INVALID { V_UNKNOWN } else { v }
}

// The value of the part at `at` in `s[:to]`, which is in parentheses or
// is a function, and the position after it.
function (c: Terms) enclosed(s: string, at: i32, to: i32, depth: i32): u64 {
  let t = token(s, at);
  let k = low(t);
  if at >= to || k != T_OPEN_PAREN && k != T_FUNCTION {
    return pair(V_INVALID, to);
  }
  let close = stop_at(s, high(t), 1 << T_CLOSE_PAREN).min(to);
  let v = if k == T_FUNCTION { c.called(s, at, high(t), close) } else { c.grouped(s, high(t), close, depth) };
  pair(v, (close + 1).min(to))
}

// The value of the parts of `s[:to]` after the part `first`, which `and`
// or `or` joins to it. `either` is false where `or` is not correct.
function (c: Terms) rest(s: string, first: u64, to: i32, depth: i32, either: bool): i32 {
  let v = low(first);
  let at = skip(s, high(first));
  let any = names(s, at, "or");
  if any && !either {
    return V_INVALID;
  }
  while at < to && v != V_INVALID {
    if !names(s, at, if any { "or" } else { "and" }) {
      return V_INVALID;
    }
    let part = c.enclosed(s, skip(s, high(token(s, at))), to, depth);
    v = joined(v, low(part), any);
    at = skip(s, high(part));
  }
  v
}

// The value of the condition `s[from:to]`.
function (c: Terms) condition(s: string, from: i32, to: i32, depth: i32, either: bool): i32 {
  let at = skip(s, from);
  if !names(s, at, "not") {
    return c.rest(s, c.enclosed(s, at, to, depth), to, depth, either);
  }
  let part = c.enclosed(s, skip(s, high(token(s, at))), to, depth);
  if skip(s, high(part)) < to { V_INVALID } else { inverted(low(part)) }
}

// Is the name `s[from:to]` a word that is not a media type?
function reserved(s: string, from: i32, to: i32): bool {
  let word = lowered(s, from, to);
  ["and", "or", "not", "only", "layer"].index_of(word).is_some()
}

// Is the media query in `s[:to]` true? Its media type is at `at`.
function (c: Terms) of_type(s: string, at: i32, to: i32, negate: bool): bool {
  let t = token(s, at);
  if at >= to || low(t) != T_IDENT || reserved(s, at, high(t)) {
    return false;
  }
  let v = truth(word_is(s, at, high(t), "all") || word_is(s, at, high(t), c.media.kind));
  let joiner = skip(s, high(t));
  if joiner < to {
    if !names(s, joiner, "and") {
      return false;
    }
    v = joined(v, c.condition(s, high(token(s, joiner)), to, 0, false), false);
  }
  (if negate { inverted(v) } else { v }) == V_TRUE
}

// Is the media query `s[from:to]` true?
function (c: Terms) query(s: string, from: i32, to: i32): bool {
  let at = skip(s, from);
  let t = token(s, at);
  let next = skip(s, high(t));
  let negate = low(t) == T_IDENT && word_is(s, at, high(t), "not");
  if low(t) != T_IDENT || negate && low(token(s, next)) != T_IDENT {
    return c.condition(s, at, to, 0, true) == V_TRUE;
  }
  let only = word_is(s, at, high(t), "only");
  c.of_type(s, if negate || only { next } else { at }, to, negate)
}

// Is one of the media queries of the list `s[from:to]` true? A list
// with no query is true.
function (c: Terms) listed_queries(s: string, from: i32, to: i32): bool {
  if skip(s, from) >= to {
    return true;
  }
  let at = from;
  while at < to {
    let end = stop_at(s, at, 1 << T_COMMA | AT_CURLY).min(to);
    if c.query(s, at, end) {
      return true;
    }
    at = end + 1;
  }
  false
}

// The answer of a program that supports no declaration.
function supports_nothing(name: string, value: string): bool {
  false
}

// Is the list of media queries `queries` true for the media `m`?
pub function media_matches(queries: string, m: Media): bool {
  let c = Terms { media: m, can: supports_nothing, queries: true };
  c.listed_queries(queries, 0, queries.len())
}

// Is the condition `condition` of an `@supports` rule true? `can(name,
// value)` tells if the program supports the declaration with the name
// `name`, which is in lower case, and the value `value`.
pub function supports(condition: string, can: (string, string) => bool): bool {
  let c = Terms { media: screen(0.0, 0.0), can: can, queries: false };
  c.condition(condition, 0, condition.len(), 0, true) == V_TRUE
}
```

### The rules that apply

```fern
<<the rules that apply>>=
// Is the condition of the rule `r` true? The rule is an `@media` rule
// or an `@supports` rule.
function (s: Stylesheet) holds_for(r: i32, asks: Terms, tests: Terms): bool {
  let w = s.rules[r * RULE + 1];
  if low(s.rules[r * RULE]) == R_MEDIA {
    return asks.listed_queries(s.text, low(w), high(w));
  }
  tests.condition(s.text, low(w), high(w), 0, true) == V_TRUE
}

// The rules of the style sheet that apply for the media `m`, in the
// order of the style sheet. A rule in the block of an `@media` rule or
// of an `@supports` rule applies when the condition of that rule is
// true. The list does not have the `@media` rules and the `@supports`
// rules. `can` is the function that `supports` takes.
pub function (s: Stylesheet) active(m: Media, can: (string, string) => bool): i32[] {
  let asks = Terms { media: m, can: can, queries: true };
  let tests = Terms { media: m, can: can, queries: false };
  let out: i32[] = [];
  let r = 0;
  let n = s.rules.len() / RULE;
  while r < n {
    let k = low(s.rules[r * RULE]);
    if k != R_MEDIA && k != R_SUPPORTS {
      out = out.append(r);
      r += 1;
    } else {
      r = if s.holds_for(r, asks, tests) { r + 1 } else { s.after(r) };
    }
  }
  out
}

// The media queries of the `@import` rule `r`: the text after its URL.
// "" for a different rule.
pub function (s: Stylesheet) import_media(r: i32): string {
  if low(s.rule_word(r, 0)) != R_IMPORT {
    return "";
  }
  let w = s.rule_word(r, 1);
  let t = token(s.text, low(w));
  let from = skip(s.text, past(s.text, t)).min(high(w));
  slice_unchecked(s.text, from, last_end(s.text, from, high(w))).to_owned()
}
```

### The cascade

A `Styler` has some style sheets and an index of their selectors. The index is a hash table. The key of a selector is one thing that an element must have to match the selector: the ID, a class or the type of the last compound selector. A selector with none of them has the key `ANY`.

For an element, the styler tries only the selectors whose key is the ID, a class or the type of the element. It also tries the selectors with the key `ANY`. The table does not compare names: the full match of a selector does that.

An entry of the index is a selector. `chain` has the key of each entry and the next entry of its slot. `what` has the selector and its rule, and `whose` has the style sheet and the pseudo-element. `needs` has a bit for each ID, class and type that the selector tells of an element above its subject. The styler makes the same bits from the elements above an element. A selector with a bit that those elements do not have cannot match, and the styler does not try it.

The styler makes the declarations of each rule one time, when it takes the style sheet. `given` has them, `spans` has the range of each rule in `given`, and `urgent` has the count of the declarations of each rule with `!important`. The list for an element shares the names and the values with `given`.

```fern
<<the cascade>>=
// Where a style sheet comes from: the program, the user, or the author
// of the document.
@derive(cmp.Eq)
pub enum Origin {
  Agent,
  User,
  Author,
}

pub struct Styler {
  media: Media,
  can: (string, string) => bool,
  sheets: Stylesheet[],
  origins: i32[],
  chain: u64[],
  what: u64[],
  whose: u64[],
  needs: u64[],
  slots: i32[],
  spans: u64[],
  urgent: i32[],
  given: Declaration[],
  words: Words,
  longs: u64[],
  long_spans: u64[],
  long_splits: i32[],
}

// The key of a selector with no ID, no class and no type in its last
// compound selector.
const ANY: i32 = 0;

// A styler with no style sheet for the media `m`. A declaration of an
// `@supports` condition is not supported.
pub function styler(m: Media): Styler {
  styler_with(m, supports_nothing)
}

// A styler with no style sheet for the media `m`. `can` is the function
// that `supports` takes.
pub function styler_with(m: Media, can: (string, string) => bool): Styler {
  Styler { media: m, can: can, sheets: [], origins: [], chain: [], what: [], whose: [], needs: [], slots: [], spans: [], urgent: [], given: [], words: words(), longs: [], long_spans: [], long_splits: [] }
}

function level(origin: Origin): i32 {
  if origin == Agent {
    return 0;
  }
  if origin == User { 1 } else { 2 }
}

// The key of the name `name` of the kind `kind`, which is `E_ID`,
// `E_CLASS` or `E_TYPE`.
function hashed(kind: i32, name: str): i32 {
  let h = 2166136261u32 ^ kind as u32;
  for k in 0..name.len() {
    h = (h ^ name[k] as u32) * 16777619u32;
  }
  h as i32
}

// How much a part of the kind `kind` is preferred as the key.
function rank(kind: i32): i32 {
  if kind == E_ID {
    return 3;
  }
  if kind == E_CLASS { 2 } else if kind == E_TYPE { 1 } else { 0 }
}

// The key of the selector whose head is at `head`.
function (s: Stylesheet) key_of(head: i32): i32 {
  let end = high(s.sels[head]);
  let i = head + HEAD;
  let best = 0;
  let key = ANY;
  while i < end {
    let kind = low(s.sels[i]) & 255;
    if kind == E_COMBINATOR {
      return key;
    }
    if rank(kind) > best {
      best = rank(kind);
      key = hashed(kind, s.word(i));
    }
    i += if kind == E_NOT { PART + high(s.sels[i]) } else { s.part_size(i) };
  }
  key
}

// A bit for each ID, class and type that the selector whose head is at
// `head` tells of an element above its subject. `:not()` gives no bit.
function (s: Stylesheet) needed(head: i32): u64 {
  let end = high(s.sels[head]);
  let i = head + HEAD;
  let above = false;
  let out = 0u64;
  while i < end {
    let w = low(s.sels[i]);
    let kind = w & 255;
    if kind == E_COMBINATOR {
      above = w >> 8 == C_CHILD || w >> 8 == C_DESCENDANT;
    } else if above && rank(kind) > 0 {
      out |= bit_of(kind, s.word(i));
    }
    i += if kind == E_NOT { PART + high(s.sels[i]) } else { s.part_size(i) };
  }
  out
}

// The count of the declarations `from` to `to` of the tape `decls` with
// `!important`.
function urgent_in(decls: u64[], from: i32, to: i32): i32 {
  let n = 0;
  for k in from..to {
    n += low(decls[k * DECLARATION + 2]) & IMPORTANT;
  }
  n
}

// `st` with the declarations of the style rule `r` and an entry for
// each of its selectors. `owner` is the number of the style sheet.
function (own st: Styler) entered(sheet: Stylesheet, owner: i32, r: i32): Styler {
  let w = sheet.rules[r * RULE + 3];
  let body = sheet.rules[r * RULE + 2];
  let rule = st.spans.len();
  let from = st.given.len();
  let given = gathered(gathered(st.given, sheet.text, sheet.decls, low(body), high(body), false), sheet.text, sheet.decls, low(body), high(body), true);
  let chain = st.chain;
  let what = st.what;
  let whose = st.whose;
  let needs = st.needs;
  for sel in low(w)..high(w) {
    let head = sheet.heads[sel];
    chain = chain.append(pair(sheet.key_of(head), -1));
    what = what.append(pair(sel, rule));
    whose = whose.append(pair(owner, low(sheet.sels[head + 2])));
    needs = needs.append(sheet.needed(head));
  }
  let urgent = urgent_in(sheet.decls, low(body), high(body));
  let first = st.longs.len();
  let l = Longs { w: st.words, longs: st.longs }.with_range(given, from, given.len() - urgent);
  let split = l.longs.len();
  l = l.with_range(given, given.len() - urgent, given.len());
  Styler {
    ...st,
    chain: chain,
    what: what,
    whose: whose,
    needs: needs,
    spans: st.spans.append(pair(from, given.len())),
    urgent: st.urgent.append(urgent),
    given: given,
    words: l.w,
    longs: l.longs,
    long_spans: st.long_spans.append(pair(first, l.longs.len())),
    long_splits: st.long_splits.append(split),
  }
}

// The slot of the key `key` in a table of `size` slots. `size` is a power
// of two.
function slot_of(key: i32, size: i32): i32 {
  (key as u32 & (size - 1) as u32) as i32
}

// `st` with the entries from `from` in the table. The table grows when
// it has less than two slots for each entry, and then each entry goes in
// again. The last entry goes in first, thus a slot gives its entries of
// one `add` from the first to the last, which is the order that the sort
// of `ranked` wants.
function (own st: Styler) indexed(from: i32): Styler {
  let n = st.chain.len();
  let slots = st.slots;
  let chain = st.chain;
  let first = from;
  if slots.len() < 2 * n {
    let size = 16;
    while size < 4 * n {
      size *= 2;
    }
    slots = [];
    for k in 0..size {
      slots = slots.append(-1);
    }
    first = 0;
  }
  let e = n - 1;
  while e >= first {
    let at = slot_of(low(chain[e]), slots.len());
    chain = chain.with(e, pair(low(chain[e]), slots[at]));
    slots = slots.with(at, e);
    e -= 1;
  }
  Styler { ...st, chain: chain, slots: slots }
}

// `st` with the style sheet `sheet`, which comes after each style sheet
// that `st` has. The styler takes the style rules of `sheet.active` for
// its media.
pub function (own st: Styler) add(sheet: Stylesheet, origin: Origin): Styler {
  let owner = st.sheets.len();
  let from = st.chain.len();
  let rules = sheet.active(st.media, st.can);
  let next = Styler { ...st, sheets: st.sheets.append(sheet), origins: st.origins.append(level(origin)) };
  for r in rules {
    if !sheet.is_at(r) {
      next = next.entered(sheet, owner, r);
    }
  }
  next.indexed(from)
}

// Does the selector of the entry `e` match the element of `t`, with the
// pseudo-element `pseudo`?
function (st: Styler) fits(e: i32, t: Tree, pseudo: i32): bool {
  let who = st.whose[e];
  if high(who) != pseudo {
    return false;
  }
  let sheet = st.sheets[low(who)];
  let head = sheet.heads[low(st.what[e])];
  let depth = t.path.len() - 1;
  sheet.chain(head + HEAD, high(sheet.sels[head]), t, depth, t.path[depth]) == Matches
}

// `found` and the entries with the key `key` that match the element of
// `t`.
function (st: Styler) probed(own found: u64[], t: Tree, pseudo: i32, key: i32): u64[] {
  let e = st.slots[slot_of(key, st.slots.len())];
  while e >= 0 {
    let link = st.chain[e];
    if low(link) == key && (st.needs[e] & t.above) == st.needs[e] && st.fits(e, t, pseudo) {
      found = found.append(e as u64);
    }
    e = high(link);
  }
  found
}

// `found` and the entries that match the element of `t` and whose key is
// a class of `value`.
function (st: Styler) classed(own found: u64[], t: Tree, pseudo: i32, value: string): u64[] {
  let at = spaces(value, 0);
  while at < value.len() {
    let end = word_end(value, at);
    found = st.probed(found, t, pseudo, hashed(E_CLASS, slice_unchecked(value, at, end)));
    at = spaces(value, end);
  }
  found
}

// The entries that match the element of `t`. An entry can be in the list
// more than one time.
function (st: Styler) hits(t: Tree, pseudo: i32): u64[] {
  let found: u64[] = [];
  if st.slots.len() == 0 {
    return found;
  }
  let depth = t.path.len() - 1;
  found = st.probed(found, t, pseudo, ANY);
  found = st.probed(found, t, pseudo, hashed(E_TYPE, t.locals[depth]));
  if t.ids[depth] != "" {
    found = st.probed(found, t, pseudo, hashed(E_ID, t.ids[depth]));
  }
  st.classed(found, t, pseudo, t.classes[depth])
}

// The specificity of the selector of the entry `e`.
function (st: Styler) weight(e: i32): i32 {
  let sheet = st.sheets[low(st.whose[e])];
  low(sheet.sels[sheet.heads[low(st.what[e])]])
}

// Are the entries `a` and `b` selectors of one rule?
function (st: Styler) one_rule(a: i32, b: i32): bool {
  high(st.what[a]) == high(st.what[b])
}

// The entry of a key.
function entry_of(key: u64): i32 {
  (key & 0x7FFFFFFFu64) as i32
}

// The origin of a key.
function origin_of(key: u64): i32 {
  (key >> 62 as u64) as i32
}

// A key for each rule of the entries `found`, in the order of the
// cascade. A key has the origin of the rule, then the largest
// specificity of its selectors in `found`, then its first entry. The
// entries of one rule are next to one another in the index.
function (st: Styler) ranked(own found: u64[]): u64[] {
  let sorted = cmp.sort(found);
  let keys: u64[] = [];
  let i = 0;
  while i < sorted.len() {
    let e = sorted[i] as i32;
    let best = st.weight(e);
    i += 1;
    while i < sorted.len() && st.one_rule(e, sorted[i] as i32) {
      best = best.max(st.weight(sorted[i] as i32));
      i += 1;
    }
    let origin = st.origins[low(st.whose[e])];
    keys = keys.append(origin as u64 << 62 as u64 | best as u64 << 31 as u64 | e as u64);
  }
  cmp.sort(keys)
}

// `out` and the declarations `from` to `to` of the tape `decls` that
// have `!important`, or those that do not have it.
function gathered(own out: Declaration[], s: string, decls: u64[], from: i32, to: i32, important: bool): Declaration[] {
  for k in from..to {
    let w = k * DECLARATION;
    if (low(decls[w + 2]) & IMPORTANT) != 0 == important {
      let value = slice_unchecked(s, low(decls[w + 1]), high(decls[w + 1])).to_owned();
      out = out.append(Declaration { name: property(s, low(decls[w]), high(decls[w])), value: value, important: important });
    }
  }
  out
}

// `out` and the declarations of the rules of `keys[from:to]` that have
// `!important`, or those that do not have it. The declarations of a rule
// with `!important` are after its other declarations in `given`.
function (st: Styler) chosen(own out: Declaration[], keys: u64[], from: i32, to: i32, important: bool): Declaration[] {
  for k in from..to {
    let rule = high(st.what[entry_of(keys[k])]);
    let span = st.spans[rule];
    let split = high(span) - st.urgent[rule];
    for i in if important { split } else { low(span) }..if important { high(span) } else { split } {
      out = out.append(st.given[i]);
    }
  }
  out
}

// The first key of `keys` whose origin is `origin` or a later origin.
function first_of(keys: u64[], origin: i32): i32 {
  let k = 0;
  while k < keys.len() && origin_of(keys[k]) < origin {
    k += 1;
  }
  k
}

// The declarations for the element of `t` in the order of the cascade.
// `inline` is the value of the `style` attribute of the element.
function (st: Styler) cascaded(t: Tree, pseudo: i32, inline: string): Declaration[] {
  let keys = st.ranked(st.hits(t, pseudo));
  let own_rule = declarations(inline, start(0), 0, AT_SEMICOLON);
  let count = own_rule.decls.len() / DECLARATION;
  let user = first_of(keys, 1);
  let author = first_of(keys, 2);
  let out: Declaration[] = [];
  out = st.chosen(out, keys, 0, keys.len(), false);
  out = gathered(out, inline, own_rule.decls, 0, count, false);
  out = st.chosen(out, keys, author, keys.len(), true);
  out = gathered(out, inline, own_rule.decls, 0, count, true);
  out = st.chosen(out, keys, user, author, true);
  st.chosen(out, keys, 0, user, true)
}

// The declarations that apply to the last element of `path`, in the
// order of the cascade: a declaration wins over each declaration before
// it in the list. `path` has the elements of the document `d` from its
// element down to the element. `inline` is the value of the `style`
// attribute of the element, or "".
pub function (st: Styler) declarations(d: xml.Document, path: i32[], inline: string): Declaration[] {
  if path.len() == 0 {
    return [];
  }
  st.cascaded(keyed_tree(d, path), 0, inline)
}

// The declarations that apply to the pseudo-element `pseudo` of the last
// element of `path`, in the order of the cascade. `pseudo` is a result
// of `pseudo_element`, for example `before`.
pub function (st: Styler) pseudo_declarations(d: xml.Document, path: i32[], pseudo: string): Declaration[] {
  let Some(which) = PSEUDO_ELEMENTS.index_of(pseudo) else {
    return [];
  };
  if path.len() == 0 {
    return [];
  }
  st.cascaded(keyed_tree(d, path), which + 1, "")
}
```

### Values

The value of a declaration is text. `parts` gives its component values. `length` and `color` read one component. `expand` gives the longhand declarations of a shorthand property, thus a program reads only longhand properties.

```fern
<<values>>=
// The range of each part of `value`: the positions of its start and its
// end.
function part_spans(value: string): u64[] {
  let out: u64[] = [];
  let at = skip(value, 0);
  while at < value.len() {
    let end = past(value, token(value, at));
    out = out.append(pair(at, end));
    at = skip(value, end);
  }
  out
}

// The parts of the value of a declaration: the text of each component
// value. White space and comments are between two parts, and they are in
// no part. A function with its arguments is one part, and so is a block.
// A `,` and a `/` are parts of their own.
pub function parts(value: string): string[] {
  let out: string[] = [];
  for span in part_spans(value) {
    out = out.append(slice_unchecked(value, low(span), high(span)).to_owned());
  }
  out
}

// The unit of a length. `Px` is for each absolute unit, `Percent` for a
// percentage, and `Unitless` for a number with no unit.
@derive(cmp.Eq)
pub enum Unit {
  Px,
  Em,
  Rem,
  Ex,
  Ch,
  Vw,
  Vh,
  Vmin,
  Vmax,
  Percent,
  Unitless,
}

// A length, a percentage or a number. A length in an absolute unit is in
// CSS pixels.
pub struct Length { number: f64, unit: Unit }

// The unit of the unit `k` of `UNITS`, from `em` to `vmax`.
function relative(k: i32): Unit {
  match k {
    7 => Em,
    8 => Rem,
    9 => Ex,
    10 => Ch,
    11 => Vw,
    12 => Vh,
    13 => Vmin,
    _ => Vmax,
  }
}

// The length of the number `v` with the unit `k` of `UNITS`, or -1.
function with_unit(v: f64, k: i32): Option[Length] {
  if k < 0 || k >= U_RESOLUTION {
    return None;
  }
  Some(if k < 7 { Length { number: v * PIXELS[k], unit: Px } } else { Length { number: v, unit: relative(k) } })
}

// The length that all of `text` is, from its tokens.
function token_length(text: string): Option[Length] {
  let at = skip(text, 0);
  let t = token(text, at);
  let kind = low(t);
  if skip(text, high(t)) < text.len() || kind < T_NUMBER || kind > T_DIMENSION {
    return None;
  }
  let Some(v) = number_at(text, at) else {
    return None;
  };
  if kind == T_DIMENSION {
    return with_unit(v, unit_of(text, number_end(text, at), high(t)));
  }
  Some(Length { number: v, unit: if kind == T_NUMBER { Unitless } else { Percent } })
}

// The end of `text` without the white space before it, which is not
// before `from`.
@inline
function back(text: string, from: i32): i32 {
  let to = text.len();
  while to > from && (bits(text, to - 1) & SPACE) != 0 {
    to -= 1;
  }
  to
}

// The length, the percentage or the number that all of `text` is. A
// length has one of the units of a media query. `calc()` is not a length.
pub function length(text: string): Option[Length] {
  let from = spaces(text, 0);
  let to = back(text, from);
  let q = plain_number(text, from);
  let key = unit_key(text, q.end, to);
  let percent = to == q.end + 1 && byte(text, q.end) == 37;
  if q.kind == NoValue || q.end < to && key == 0u32 && !percent {
    return if is_letter(byte(text, from)) { None } else { token_length(text) };
  }
  if key != 0u32 {
    return with_unit(q.v, unit_place(key));
  }
  Some(Length { number: q.v, unit: if percent { Percent } else { Unitless } })
}

// The CSS pixels of one of a unit of the viewport.
function (m: Media) viewport(unit: Unit): f64 {
  let side = match unit {
    Vw => m.width,
    Vh => m.height,
    Vmin => m.width.min(m.height),
    _ => m.width.max(m.height),
  };
  side / 100.0
}

// The CSS pixels of the length. `em` is the font size of the element and
// `rem` that of the root element, in CSS pixels. `whole` is the length
// that a percentage is a part of. `ex` and `ch` are one half of `em`. A
// number with no unit gives that number.
pub function (l: Length) pixels(em: f64, rem: f64, whole: f64, m: Media): f64 {
  let one = match l.unit {
    Px => 1.0,
    Unitless => 1.0,
    Em => em,
    Rem => rem,
    Ex => em * 0.5,
    Ch => em * 0.5,
    Percent => whole / 100.0,
    _ => m.viewport(l.unit),
  };
  l.number * one
}

// A colour: red, green, blue and alpha, each from 0 to 255. An alpha of 0
// is transparent.
pub struct Color { r: u8, g: u8, b: u8, a: u8 }

// The names of the colours of CSS Color Level 4 and `transparent`, in the
// order of the alphabet.
const COLOR_NAMES: string[] = [
  "aliceblue", "antiquewhite", "aqua", "aquamarine", "azure", "beige",
  "bisque", "black", "blanchedalmond", "blue", "blueviolet", "brown",
  "burlywood", "cadetblue", "chartreuse", "chocolate", "coral", "cornflowerblue",
  "cornsilk", "crimson", "cyan", "darkblue", "darkcyan", "darkgoldenrod",
  "darkgray", "darkgreen", "darkgrey", "darkkhaki", "darkmagenta", "darkolivegreen",
  "darkorange", "darkorchid", "darkred", "darksalmon", "darkseagreen", "darkslateblue",
  "darkslategray", "darkslategrey", "darkturquoise", "darkviolet", "deeppink", "deepskyblue",
  "dimgray", "dimgrey", "dodgerblue", "firebrick", "floralwhite", "forestgreen",
  "fuchsia", "gainsboro", "ghostwhite", "gold", "goldenrod", "gray",
  "green", "greenyellow", "grey", "honeydew", "hotpink", "indianred",
  "indigo", "ivory", "khaki", "lavender", "lavenderblush", "lawngreen",
  "lemonchiffon", "lightblue", "lightcoral", "lightcyan", "lightgoldenrodyellow", "lightgray",
  "lightgreen", "lightgrey", "lightpink", "lightsalmon", "lightseagreen", "lightskyblue",
  "lightslategray", "lightslategrey", "lightsteelblue", "lightyellow", "lime", "limegreen",
  "linen", "magenta", "maroon", "mediumaquamarine", "mediumblue", "mediumorchid",
  "mediumpurple", "mediumseagreen", "mediumslateblue", "mediumspringgreen", "mediumturquoise", "mediumvioletred",
  "midnightblue", "mintcream", "mistyrose", "moccasin", "navajowhite", "navy",
  "oldlace", "olive", "olivedrab", "orange", "orangered", "orchid",
  "palegoldenrod", "palegreen", "paleturquoise", "palevioletred", "papayawhip", "peachpuff",
  "peru", "pink", "plum", "powderblue", "purple", "rebeccapurple",
  "red", "rosybrown", "royalblue", "saddlebrown", "salmon", "sandybrown",
  "seagreen", "seashell", "sienna", "silver", "skyblue", "slateblue",
  "slategray", "slategrey", "snow", "springgreen", "steelblue", "tan",
  "teal", "thistle", "tomato", "transparent", "turquoise", "violet",
  "wheat", "white", "whitesmoke", "yellow", "yellowgreen",
];

// The red, the green, the blue and the alpha of each name of
// `COLOR_NAMES`, from the highest byte to the lowest.
const COLOR_VALUES: u32[] = [
  0xF0F8FFFFu32, 0xFAEBD7FFu32, 0x00FFFFFFu32, 0x7FFFD4FFu32, 0xF0FFFFFFu32, 0xF5F5DCFFu32,
  0xFFE4C4FFu32, 0x000000FFu32, 0xFFEBCDFFu32, 0x0000FFFFu32, 0x8A2BE2FFu32, 0xA52A2AFFu32,
  0xDEB887FFu32, 0x5F9EA0FFu32, 0x7FFF00FFu32, 0xD2691EFFu32, 0xFF7F50FFu32, 0x6495EDFFu32,
  0xFFF8DCFFu32, 0xDC143CFFu32, 0x00FFFFFFu32, 0x00008BFFu32, 0x008B8BFFu32, 0xB8860BFFu32,
  0xA9A9A9FFu32, 0x006400FFu32, 0xA9A9A9FFu32, 0xBDB76BFFu32, 0x8B008BFFu32, 0x556B2FFFu32,
  0xFF8C00FFu32, 0x9932CCFFu32, 0x8B0000FFu32, 0xE9967AFFu32, 0x8FBC8FFFu32, 0x483D8BFFu32,
  0x2F4F4FFFu32, 0x2F4F4FFFu32, 0x00CED1FFu32, 0x9400D3FFu32, 0xFF1493FFu32, 0x00BFFFFFu32,
  0x696969FFu32, 0x696969FFu32, 0x1E90FFFFu32, 0xB22222FFu32, 0xFFFAF0FFu32, 0x228B22FFu32,
  0xFF00FFFFu32, 0xDCDCDCFFu32, 0xF8F8FFFFu32, 0xFFD700FFu32, 0xDAA520FFu32, 0x808080FFu32,
  0x008000FFu32, 0xADFF2FFFu32, 0x808080FFu32, 0xF0FFF0FFu32, 0xFF69B4FFu32, 0xCD5C5CFFu32,
  0x4B0082FFu32, 0xFFFFF0FFu32, 0xF0E68CFFu32, 0xE6E6FAFFu32, 0xFFF0F5FFu32, 0x7CFC00FFu32,
  0xFFFACDFFu32, 0xADD8E6FFu32, 0xF08080FFu32, 0xE0FFFFFFu32, 0xFAFAD2FFu32, 0xD3D3D3FFu32,
  0x90EE90FFu32, 0xD3D3D3FFu32, 0xFFB6C1FFu32, 0xFFA07AFFu32, 0x20B2AAFFu32, 0x87CEFAFFu32,
  0x778899FFu32, 0x778899FFu32, 0xB0C4DEFFu32, 0xFFFFE0FFu32, 0x00FF00FFu32, 0x32CD32FFu32,
  0xFAF0E6FFu32, 0xFF00FFFFu32, 0x800000FFu32, 0x66CDAAFFu32, 0x0000CDFFu32, 0xBA55D3FFu32,
  0x9370DBFFu32, 0x3CB371FFu32, 0x7B68EEFFu32, 0x00FA9AFFu32, 0x48D1CCFFu32, 0xC71585FFu32,
  0x191970FFu32, 0xF5FFFAFFu32, 0xFFE4E1FFu32, 0xFFE4B5FFu32, 0xFFDEADFFu32, 0x000080FFu32,
  0xFDF5E6FFu32, 0x808000FFu32, 0x6B8E23FFu32, 0xFFA500FFu32, 0xFF4500FFu32, 0xDA70D6FFu32,
  0xEEE8AAFFu32, 0x98FB98FFu32, 0xAFEEEEFFu32, 0xDB7093FFu32, 0xFFEFD5FFu32, 0xFFDAB9FFu32,
  0xCD853FFFu32, 0xFFC0CBFFu32, 0xDDA0DDFFu32, 0xB0E0E6FFu32, 0x800080FFu32, 0x663399FFu32,
  0xFF0000FFu32, 0xBC8F8FFFu32, 0x4169E1FFu32, 0x8B4513FFu32, 0xFA8072FFu32, 0xF4A460FFu32,
  0x2E8B57FFu32, 0xFFF5EEFFu32, 0xA0522DFFu32, 0xC0C0C0FFu32, 0x87CEEBFFu32, 0x6A5ACDFFu32,
  0x708090FFu32, 0x708090FFu32, 0xFFFAFAFFu32, 0x00FF7FFFu32, 0x4682B4FFu32, 0xD2B48CFFu32,
  0x008080FFu32, 0xD8BFD8FFu32, 0xFF6347FFu32, 0x00000000u32, 0x40E0D0FFu32, 0xEE82EEFFu32,
  0xF5DEB3FFu32, 0xFFFFFFFFu32, 0xF5F5F5FFu32, 0xFFFF00FFu32, 0x9ACD32FFu32,
];

// A hash table of `COLOR_NAMES`: 0, or 1 plus the place of a name. A name
// is in the first free slot at or after the slot of its hash.
const COLOR_SLOTS: u8[] = [
  0, 0, 4, 115, 0, 40, 0, 83, 0, 21, 0, 0, 0, 70, 148, 0,
  110, 146, 0, 2, 0, 0, 77, 120, 38, 0, 0, 0, 126, 0, 8, 0,
  0, 32, 11, 63, 6, 35, 89, 17, 74, 97, 123, 14, 125, 60, 129, 66,
  0, 53, 76, 98, 0, 0, 111, 101, 0, 61, 87, 0, 57, 109, 140, 0,
  0, 0, 51, 142, 0, 0, 0, 42, 0, 45, 67, 0, 0, 84, 0, 47,
  15, 0, 0, 0, 100, 0, 136, 0, 0, 36, 73, 113, 116, 12, 31, 82,
  143, 0, 0, 56, 128, 137, 105, 0, 0, 24, 0, 25, 3, 69, 29, 117,
  37, 99, 132, 72, 80, 0, 86, 39, 55, 49, 65, 139, 114, 0, 0, 0,
  0, 0, 0, 78, 0, 0, 0, 0, 18, 7, 0, 0, 0, 135, 144, 0,
  16, 10, 95, 0, 0, 0, 0, 0, 149, 108, 0, 44, 0, 0, 0, 141,
  30, 81, 94, 54, 19, 85, 0, 0, 133, 33, 58, 131, 71, 75, 48, 0,
  112, 0, 34, 130, 0, 92, 13, 0, 0, 0, 0, 0, 0, 0, 147, 0,
  20, 79, 134, 0, 43, 103, 0, 0, 0, 0, 9, 0, 102, 0, 5, 26,
  64, 23, 119, 121, 50, 106, 91, 124, 68, 22, 138, 145, 0, 62, 0, 107,
  0, 0, 0, 0, 0, 0, 0, 90, 0, 93, 52, 0, 127, 46, 88, 1,
  104, 59, 0, 0, 27, 0, 0, 118, 41, 0, 28, 96, 122, 0, 0, 0,
];

// The colour of the four bytes of `v`.
@inline
function unpacked(v: u32): Color {
  Color { r: (v >> 24u32) as u8, g: (v >> 16u32 & 255u32) as u8, b: (v >> 8u32 & 255u32) as u8, a: (v & 255u32) as u8 }
}

// The four bytes of a colour in one number.
@inline
function rgba(r: u8, g: u8, b: u8, a: u8): i64 {
  (r as u32 << 24u32 | g as u32 << 16u32 | b as u32 << 8u32 | a as u32) as i64
}

// Are the bytes of `s` at `from` the letters of `word`, without the case
// of the ASCII letters? `word` is in lower case.
@inline
function letters_are(s: string, from: i32, word: string): bool {
  for k in 0..word.len() {
    if (s[from + k] as i32 | 32) != word[k] as i32 {
      return false;
    }
  }
  true
}

// The end of the ASCII letters of `s` at `from`, which is not after `to`,
// and a hash of the letters in lower case.
@inline
function letters(s: string, from: i32, to: i32): u64 {
  let h = 2166136261u32;
  let at = from;
  while at < to && is_letter(s[at] as i32) {
    h = (h ^ (s[at] as u32 | 32u32)) * 16777619u32;
    at += 1;
  }
  pair(h as i32, at)
}

// The colour of the name `s[from:to]`, which has the hash `h`, or -1.
function named_color(s: string, from: i32, to: i32, h: u32): i64 {
  let at = ((h >> 4u32 ^ h) & 255u32) as i32;
  while COLOR_SLOTS[at] != 0u8 {
    let k = COLOR_SLOTS[at] as i32 - 1;
    if COLOR_NAMES[k].len() == to - from && letters_are(s, from, COLOR_NAMES[k]) {
      return COLOR_VALUES[k] as i64;
    }
    at = at + 1 & 255;
  }
  -1
}

// The byte of the number `v`, which rounds to the nearest byte from 0 to
// 255.
@inline
function channel(v: f64): u8 {
  ((v.max(0.0).min(255.0) + 0.5) as i32) as u8
}

// The colour of the hexadecimal digits `text[from:to]`, or -1. A colour
// has 3, 4, 6 or 8 digits.
function hex_color(text: string, from: i32, to: i32): i64 {
  let n = to - from;
  if n != 3 && n != 4 && n != 6 && n != 8 {
    return -1;
  }
  let v = 0u32;
  let class = HEX;
  for k in from..to {
    let b = text[k] as i32;
    class &= CLASS[b] as i32;
    v = v << 4u32 | hex_value(b) as u32;
  }
  if class == 0 {
    return -1;
  }
  if n >= 6 {
    return (if n == 6 { v << 8u32 | 255u32 } else { v }) as i64;
  }
  let w = if n == 3 { v << 4u32 | 15u32 } else { v };
  let wide = (w & 0xF000u32) << 12u32 | (w & 0xF00u32) << 8u32 | (w & 0xF0u32) << 4u32 | w & 15u32;
  (wide * 17u32) as i64
}

// The arguments of a colour function: four numbers at the most. `n` is
// the count of the numbers, and a bit of `percent` tells that a number
// is a percentage. `commas` is the count of the commas, and `slash` is
// the count of the numbers before the `/`, or -1. `ok` is false when an
// argument is not a number.
struct Arguments { v0: f64, v1: f64, v2: f64, v3: f64, n: i32, percent: i32, commas: i32, slash: i32, ok: bool }

// `a` with one more number.
function (own a: Arguments) pushed(v: f64, percent: bool): Arguments {
  let bits = if percent { a.percent | 1 << a.n } else { a.percent };
  match a.n {
    0 => Arguments { ...a, v0: v, n: 1, percent: bits },
    1 => Arguments { ...a, v1: v, n: 2, percent: bits },
    2 => Arguments { ...a, v2: v, n: 3, percent: bits },
    3 => Arguments { ...a, v3: v, n: 4, percent: bits },
    _ => Arguments { ...a, ok: false },
  }
}

// The number `k` of the arguments.
@inline
function (a: Arguments) number(k: i32): f64 {
  match k {
    0 => a.v0,
    1 => a.v1,
    2 => a.v2,
    _ => a.v3,
  }
}

// `a` with the token of the kind `kind` at `at`, which is a number, a
// percentage or an angle in degrees.
function (own a: Arguments) with_number(text: string, at: i32, kind: i32, end: i32): Arguments {
  let angle = kind == T_DIMENSION && word_is(text, number_end(text, at), end, "deg");
  let Some(v) = number_at(text, at) else {
    return Arguments { ...a, ok: false };
  };
  if kind != T_NUMBER && kind != T_PERCENT && !angle {
    return Arguments { ...a, ok: false };
  }
  a.pushed(v, kind == T_PERCENT)
}

// `a` with the token of the kind `kind` at `at`.
function (own a: Arguments) with_token(text: string, at: i32, kind: i32, end: i32): Arguments {
  if kind == T_COMMA {
    return Arguments { ...a, commas: a.commas + 1 };
  }
  if kind == T_DELIM && byte(text, at) == 47 && a.slash < 0 {
    return Arguments { ...a, slash: a.n };
  }
  if kind == T_IDENT && word_is(text, at, end, "none") {
    return a.pushed(0.0, false);
  }
  a.with_number(text, at, kind, end)
}

// The arguments `text[from:to]` of a colour function, from their tokens.
function token_arguments(text: string, from: i32, to: i32): Arguments {
  let a = Arguments { v0: 0.0, v1: 0.0, v2: 0.0, v3: 0.0, n: 0, percent: 0, commas: 0, slash: -1, ok: true };
  let at = skip(text, from);
  while at < to && a.ok {
    let t = token(text, at);
    a = a.with_token(text, at, low(t), high(t));
    at = skip(text, past(text, t));
  }
  a
}

// Does the byte `i` of `s` end an argument: white space, `,` or `/`?
@inline
function ends_argument(s: string, i: i32): bool {
  (bits(s, i) & SPACE) != 0 || byte(s, i) == 44 || byte(s, i) == 47
}

// The argument at `at` of a colour function, which ends at `to`: a
// number, a percentage or an angle in degrees. `kind` is `Count` or
// `Percentage`, and `end` is the position after the argument. `kind` is
// `NoValue` for an argument that needs its tokens.
function plain_argument(text: string, at: i32, to: i32): Quantity {
  let q = plain_number(text, at);
  let b = byte(text, q.end);
  let angle = (b | 32) == 100 && to - q.end >= 3 && letters_are(text, q.end, "deg");
  let after = if b == 37 { q.end + 1 } else if angle { q.end + 3 } else { q.end };
  if q.kind == NoValue || after < to && !ends_argument(text, after) {
    return Quantity { ...q, kind: NoValue, end: to };
  }
  Quantity { ...q, kind: if b == 37 { Percentage } else { Count }, end: after }
}

// The white space at `at` with one `,` or one `/` in it: 1 for a comma, 2
// for a `/`, 3 for the start of a comment and 0 for white space only, and
// the position after them.
@inline
function separator(text: string, at: i32): u64 {
  let p = spaces(text, at);
  let b = byte(text, p);
  if b == 44 {
    return pair(1, spaces(text, p + 1));
  }
  if b == 47 {
    return pair(if byte(text, p + 1) == 42 { 3 } else { 2 }, spaces(text, p + 1));
  }
  pair(0, p)
}

// 1 when the separator `s` is a comma.
@inline
function comma(s: u64): i32 {
  if low(s) == 1 { 1 } else { 0 }
}

// The bit `k` when the argument `q` is a percentage.
@inline
function percent_bit(q: Quantity, k: i32): i32 {
  if q.kind == Percentage { 1 << k } else { 0 }
}

// Is each of the four arguments a number or a percentage?
@inline
function numbered(a: Quantity, b: Quantity, c: Quantity, d: Quantity): bool {
  a.kind != NoValue && b.kind != NoValue && c.kind != NoValue && d.kind != NoValue
}

// Are the three separators white space or a comma, with a `/` only
// before a fourth number? `more` tells that the fourth number is there.
@inline
function separated(s1: u64, s2: u64, s3: u64, more: bool): bool {
  low(s1) < 2 && low(s2) < 2 && low(s3) < 3 && (more || low(s3) == 0)
}

// The arguments `text[from:to]` of a colour function, from their bytes:
// three numbers, and a fourth one when more text is there. `ok` is false
// for arguments that need their tokens: a name, a comment, an escape, a
// function, or a `/` that is not before the fourth number.
function plain_arguments(text: string, from: i32, to: i32): Arguments {
  let a = plain_argument(text, spaces(text, from), to);
  let s1 = separator(text, a.end);
  let b = plain_argument(text, high(s1), to);
  let s2 = separator(text, b.end);
  let c = plain_argument(text, high(s2), to);
  let s3 = separator(text, c.end);
  let more = high(s3) < to;
  let d = if more { plain_argument(text, high(s3), to) } else { Quantity { kind: Count, v: 0.0, end: to } };
  Arguments {
    v0: a.v,
    v1: b.v,
    v2: c.v,
    v3: d.v,
    n: if more { 4 } else { 3 },
    percent: percent_bit(a, 0) | percent_bit(b, 1) | percent_bit(c, 2) | percent_bit(d, 3),
    commas: comma(s1) + comma(s2) + (if more { comma(s3) } else { 0 }),
    slash: if low(s3) == 2 { 3 } else { -1 },
    ok: spaces(text, d.end) == to && numbered(a, b, c, d) && separated(s1, s2, s3, more),
  }
}

// Are the arguments three or four numbers, with a comma between each two
// of them, or with no comma and a `/` before the fourth one?
@inline
function (a: Arguments) correct(): bool {
  if !a.ok || a.n != 3 && a.n != 4 {
    return false;
  }
  if a.commas > 0 {
    return a.commas == a.n - 1 && a.slash < 0;
  }
  if a.n == 4 { a.slash == 3 } else { a.slash < 0 }
}

// The alpha of the arguments, from 0 to 255.
@inline
function (a: Arguments) alpha(): u8 {
  if a.n < 4 {
    return 255u8;
  }
  channel(if (a.percent & 8) != 0 { a.v3 / 100.0 * 255.0 } else { a.v3 * 255.0 })
}

// `v` in the range from 0 to `period`, less a whole number of periods.
@inline
function wrapped(v: f64, period: f64): f64 {
  v - period * (v / period).floor()
}

// The part of red, of green or of blue of a colour with the hue `h` in
// degrees: `n` is 0, 8 or 4.
function hsl_part(h: f64, s: f64, l: f64, n: f64): f64 {
  let k = wrapped(n + h / 30.0, 12.0);
  let a = s * l.min(1.0 - l);
  l - a * (k - 3.0).min(9.0 - k).min(1.0).max(-1.0)
}

// The colour of the arguments of `hsl()`.
function (a: Arguments) from_hsl(): i64 {
  let h = wrapped(a.v0, 360.0);
  let s = (a.v1 / 100.0).max(0.0).min(1.0);
  let l = (a.v2 / 100.0).max(0.0).min(1.0);
  rgba(channel(hsl_part(h, s, l, 0.0) * 255.0), channel(hsl_part(h, s, l, 8.0) * 255.0), channel(hsl_part(h, s, l, 4.0) * 255.0), a.alpha())
}

// The byte of the argument `k` of `rgb()`.
@inline
function (a: Arguments) byte_of(k: i32): u8 {
  channel(if (a.percent >> k & 1) != 0 { a.number(k) / 100.0 * 255.0 } else { a.number(k) })
}

// The colour of the arguments of a function, or -1 when the arguments
// are not correct. `hsl` tells that the function is `hsl()`.
function (a: Arguments) colour(hsl: bool): i64 {
  if !a.correct() {
    return -1;
  }
  if hsl { a.from_hsl() } else { rgba(a.byte_of(0), a.byte_of(1), a.byte_of(2), a.alpha()) }
}

// The kind of the colour function with the name `s[from:to]`: 1 for
// `rgb` and `rgba`, 2 for `hsl` and `hsla`, and 0 for a different name.
function color_function(s: string, from: i32, to: i32): i32 {
  let n = to - from;
  if n != 3 && n != 4 || n == 4 && (s[to - 1] as i32 | 32) != 97 {
    return 0;
  }
  if letters_are(s, from, "rgb") { 1 } else if letters_are(s, from, "hsl") { 2 } else { 0 }
}

// The colour that all of `text` is, from its tokens, or -1.
function token_color(text: string): i64 {
  let at = skip(text, 0);
  let t = token(text, at);
  let end = past(text, t);
  if skip(text, end) < text.len() {
    return -1;
  }
  if low(t) == T_HASH {
    return hex_color(text, at + 1, end);
  }
  let name = lowered(text, at, high(t));
  if low(t) == T_IDENT {
    return named_color(name, 0, name.len(), low(letters(name, 0, name.len())) as u32);
  }
  let kind = if low(t) == T_FUNCTION && byte(text, end - 1) == 41 { color_function(name, 0, name.len() - 1) } else { 0 };
  if kind == 0 { -1 } else { token_arguments(text, high(t), end - 1).colour(kind == 2) }
}

// The colour of `text[from:to]`, which has no white space at its ends,
// from its bytes. -1 for a text that is not a colour, and -2 for a text
// that needs its tokens.
function plain_color(text: string, from: i32, to: i32): i64 {
  if byte(text, from) == 35 {
    let v = hex_color(text, from + 1, to);
    return if v < 0 { -2 } else { v };
  }
  let found = letters(text, from, to);
  let end = high(found);
  if end == to && end > from {
    return named_color(text, from, to, low(found) as u32);
  }
  let kind = if byte(text, end) == 40 && byte(text, to - 1) == 41 { color_function(text, from, end) } else { 0 };
  if kind == 0 {
    return -2;
  }
  let a = plain_arguments(text, end + 1, to - 1);
  if a.ok && a.correct() { a.colour(kind == 2) } else { -2 }
}

// The colour that all of `text` is: a name of CSS Color Level 4,
// `transparent`, `#` with 3, 4, 6 or 8 hexadecimal digits, `rgb()`,
// `rgba()`, `hsl()` or `hsla()`. `currentcolor` and a system colour are
// not colours here.
pub function color(text: string): Option[Color] {
  let from = spaces(text, 0);
  let plain = plain_color(text, from, back(text, from));
  let v = if plain == -2 { token_color(text) } else { plain };
  if v < 0 { None } else { Some(unpacked(v as u32)) }
}
```

An `@font-face` rule gives a font file to a family name. `font_face` reads the descriptors that a program needs to find the file: `font-family`, `font-weight`, `font-style`, `src` and `unicode-range`.

```fern
<<values>>=
// One source of an `@font-face` rule. `url` is the URL of a font file,
// and `format` is the hint of its format in lower case, or "". For a
// font of the system, `url` is "" and `local` is the name of the font.
pub struct FontSource { url: string, format: string, local: string }

// The descriptors of an `@font-face` rule: the family, the lightest and
// the heaviest weight, and the sources in the order of the rule.
// `italic` is true for the styles `italic` and `oblique`. `ranges` has
// the first and the last code point of each range of `unicode-range` in
// the order of the code points, with no overlap. With no such descriptor
// it is empty, and the font is for all characters.
pub struct FontFace { family: string, lightest: i32, heaviest: i32, italic: bool, sources: FontSource[], ranges: (i32, i32)[] }

// The family name that all of `value` is: the text of one string, or
// names with one space between two names. "" for a different value.
function family_name(value: string): string {
  let at = skip(value, 0);
  let first = token(value, at);
  if low(first) == T_STRING {
    let whole = skip(value, high(first)) >= value.len();
    return if whole { unescaped(value, at + 1, string_end(value, at), false) } else { "" };
  }
  let out = "";
  while at < value.len() {
    let t = token(value, at);
    if low(t) != T_IDENT {
      return "";
    }
    out = out + (if out == "" { "" } else { " " }) + unescaped(value, at, high(t), true);
    at = skip(value, high(t));
  }
  out
}

// The text of the string that all of `value` is, with no quotation marks
// and no escapes. None for a different value.
pub function quoted(value: string): Option[string] {
  let at = skip(value, 0);
  let t = token(value, at);
  if low(t) != T_STRING || skip(value, high(t)) < value.len() {
    return None;
  }
  Some(unescaped(value, at + 1, string_end(value, at), false))
}

// One weight of the `font-weight` descriptor: `normal`, `bold`, or a
// number from 1 to 1000. 0 for a different text.
function one_weight(part: string): i32 {
  let word = part.to_ascii_lower();
  if word == "normal" || word == "bold" {
    return if word == "bold" { 700 } else { 400 };
  }
  if low(token(part, 0)) != T_NUMBER || number_end(part, 0) != part.len() {
    return 0;
  }
  let v = number_at(part, 0).unwrap_or(0.0);
  if v >= 1.0 && v <= 1000.0 { v as i32 } else { 0 }
}

// The lightest and the heaviest weight of the `font-weight` descriptor
// `value`: one weight, or two weights for a range. (0, 0) for a
// different value.
function weights_of(value: string): (i32, i32) {
  let ps = parts(value);
  let a = if ps.len() >= 1 && ps.len() <= 2 { one_weight(ps[0]) } else { 0 };
  let b = if ps.len() == 2 { one_weight(ps[1]) } else { a };
  if a == 0 || b == 0 { (0, 0) } else { (a.min(b), a.max(b)) }
}

// The text of the first argument of the function at `at`, whose name
// ends before `open`: a string or a name. "" for a different argument.
function argument(value: string, open: i32): string {
  let at = skip(value, open);
  let t = token(value, at);
  if low(t) == T_STRING {
    return unescaped(value, at + 1, string_end(value, at), false);
  }
  if low(t) == T_IDENT { unescaped(value, at, high(t), true) } else { "" }
}

// The source in `value[from:to]`, which is one item of the `src`
// descriptor. None for an item that is not a source, and for a URL with
// no text.
function source_of(value: string, from: i32, to: i32): Option[FontSource] {
  let at = skip(value, from);
  let t = token(value, at);
  if low(t) == T_FUNCTION && word_is(value, at, high(t) - 1, "local") {
    let name = family_name(slice_unchecked(value, high(t), past(value, t) - 1).to_owned());
    return if name == "" { None } else { Some(FontSource { url: "", format: "", local: name }) };
  }
  let link = link_range(value, at);
  if low(link) < 0 || high(link) <= low(link) {
    return None;
  }
  let format = "";
  let next = skip(value, past(value, t));
  while next < to {
    let f = token(value, next);
    if low(f) == T_FUNCTION && word_is(value, next, high(f) - 1, "format") {
      format = argument(value, high(f)).to_ascii_lower();
    }
    next = skip(value, past(value, f));
  }
  Some(FontSource { url: unescaped(value, low(link), high(link), false), format: format, local: "" })
}

// The sources of the `src` descriptor `value`, in its order. An item
// that is not a source is not in the result.
function sources_of(value: string): FontSource[] {
  let out: FontSource[] = [];
  let from = 0;
  while from < value.len() {
    let to = stop_at(value, from, 1 << T_COMMA);
    if let Some(s) = source_of(value, from, to) {
      out = out.append(s);
    }
    from = to + 1;
  }
  out
}

const LAST_CODE_POINT: i32 = 0x10FFFF;

// The number of the one to six hexadecimal digits of `s`, with `digit`
// for each `?` at its end. -1 for a different text.
function code_point(s: string, digit: string): i32 {
  let all = s.replace("?", digit);
  if s.len() > 6 || s.trim_end_matches("?").contains("?") || !all.is_hex_string() {
    return -1;
  }
  all.parse_radix[i32](16).unwrap_or(-1)
}

// The first and the last code point of one range of `unicode-range`, such
// as U+26, U+0-7F and U+4??. None for a different text.
function code_range(item: string): Option[(i32, i32)] {
  let rest = item.trim().to_ascii_upper().strip_prefix("U+")?;
  let (a, b) = rest.split_once("-").unwrap_or((rest, rest));
  if a.len() != rest.len() && rest.contains("?") {
    return None;
  }
  let (from, to) = (code_point(a, "0"), code_point(b, "F"));
  if from < 0 || to < from || to > LAST_CODE_POINT { None } else { Some((from, to)) }
}

// The ranges of the `unicode-range` descriptor `value` in the order of
// the code points, with no overlap. Empty for a value that is not
// correct, as for no descriptor.
function code_ranges(value: string): (i32, i32)[] {
  let all: (i32, i32)[] = [];
  for item in value.split(",") {
    let Some(r) = code_range(item) else {
      return [];
    };
    all = all.append(r);
  }
  let out: (i32, i32)[] = [];
  for r in cmp.sort_by(all, (a: (i32, i32), b: (i32, i32)): i32 => a.0 - b.0) {
    let n = out.len();
    if n > 0 && r.0 <= out[n - 1].1 + 1 {
      out = out.with(n - 1, (out[n - 1].0, out[n - 1].1.max(r.1)));
    } else {
      out = out.append(r);
    }
  }
  out
}

// The descriptors of the `@font-face` rule `r`. None for a different
// rule, and for a rule with no family or with no source, which gives no
// font. A later descriptor replaces an earlier one with the same name. A
// rule with no weight has the weight 400.
pub function (s: Stylesheet) font_face(r: i32): Option[FontFace] {
  if s.kind(r) != FontFace {
    return None;
  }
  let face = FontFace { family: "", lightest: 400, heaviest: 400, italic: false, sources: [], ranges: [] };
  for d in s.declarations(r) {
    if d.name == "font-family" {
      face = FontFace { ...face, family: family_name(d.value) };
    } else if d.name == "font-weight" {
      let (a, b) = weights_of(d.value);
      face = if a == 0 { face } else { FontFace { ...face, lightest: a, heaviest: b } };
    } else if d.name == "font-style" {
      let word = parts(d.value).get(0).unwrap_or("").to_ascii_lower();
      face = FontFace { ...face, italic: word == "italic" || word == "oblique" };
    } else if d.name == "src" {
      face = FontFace { ...face, sources: sources_of(d.value) };
    } else if d.name == "unicode-range" {
      face = FontFace { ...face, ranges: code_ranges(d.value) };
    }
  }
  if face.family == "" || face.sources.len() == 0 { None } else { Some(face) }
}
```

A shorthand property sets some longhand properties. `expand` follows CSS 2.1 for the box, the border, the font, the list and the background, and CSS Text Decoration Level 3 for `text-emphasis`. A longhand that the value does not give gets its initial value.

```fern
<<shorthands>>=
// The shorthand properties that `expand` knows.
const SHORTHANDS: string[] = ["margin", "padding", "border-width", "border-style", "border-color", "border", "border-top", "border-right", "border-bottom", "border-left", "font", "list-style", "background", "text-emphasis", "-epub-text-emphasis", "-webkit-text-emphasis"];

const MARGIN_NAMES: string[] = ["margin-top", "margin-right", "margin-bottom", "margin-left"];

const PADDING_NAMES: string[] = ["padding-top", "padding-right", "padding-bottom", "padding-left"];

const WIDTH_NAMES: string[] = ["border-top-width", "border-right-width", "border-bottom-width", "border-left-width"];

const STYLE_NAMES: string[] = ["border-top-style", "border-right-style", "border-bottom-style", "border-left-style"];

const COLOR_PROPERTY_NAMES: string[] = ["border-top-color", "border-right-color", "border-bottom-color", "border-left-color"];

// The width, the style and the colour of each side of a border.
const BORDER_NAMES: string[] = [
  "border-top-width", "border-top-style", "border-top-color", "border-right-width", "border-right-style", "border-right-color",
  "border-bottom-width", "border-bottom-style", "border-bottom-color", "border-left-width", "border-left-style", "border-left-color",
];

const BORDER_INITIAL: string[] = ["medium", "none", "currentcolor"];

const LINE_STYLES: string[] = ["none", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset"];

const LINE_WIDTHS: string[] = ["thin", "medium", "thick"];

const FONT_NAMES: string[] = ["font-style", "font-variant", "font-weight", "font-stretch", "font-size", "line-height", "font-family"];

const FONT_WEIGHTS: string[] = ["bold", "bolder", "lighter"];

const FONT_STRETCHES: string[] = ["ultra-condensed", "extra-condensed", "condensed", "semi-condensed", "semi-expanded", "expanded", "extra-expanded", "ultra-expanded"];

const FONT_SIZES: string[] = ["xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large", "xxx-large", "larger", "smaller"];

const LIST_NAMES: string[] = ["list-style-type", "list-style-position", "list-style-image"];

const BACKGROUND_NAMES: string[] = ["background-color", "background-image", "background-repeat", "background-attachment", "background-position"];

const EMPHASIS_NAMES: string[] = ["text-emphasis-style", "text-emphasis-color"];

const EMPHASIS_SHAPES: string[] = ["dot", "circle", "double-circle", "triangle", "sesame"];

const REPEATS: string[] = ["repeat", "repeat-x", "repeat-y", "no-repeat", "space", "round"];

const ATTACHMENTS: string[] = ["scroll", "fixed", "local"];

const POSITIONS: string[] = ["left", "right", "top", "bottom", "center"];

const WIDE: string[] = ["inherit", "initial", "unset", "revert"];

const SYSTEM_FONTS: string[] = ["caption", "icon", "menu", "message-box", "small-caption", "status-bar"];

// Is `part` the word `word`, without the case of the ASCII letters?
// `word` is in lower case.
function same_word(part: string, word: string): bool {
  if part.len() != word.len() {
    return false;
  }
  for k in 0..word.len() {
    let b = part[k] as i32;
    if (if b >= 65 && b <= 90 { b + 32 } else { b }) != word[k] as i32 {
      return false;
    }
  }
  true
}

// Is `part` a word of `list`, without the case of the ASCII letters?
function has(list: string[], part: string): bool {
  for word in list {
    if same_word(part, word) {
      return true;
    }
  }
  false
}

// The lists of the longhand properties of the shorthands `k` of
// `SHORTHANDS`. The shorthands 5 to 9 have their names in `BORDER_NAMES`.
function longhands(k: i32): string[] {
  if k < 2 {
    return if k == 0 { MARGIN_NAMES } else { PADDING_NAMES };
  }
  if k < 5 {
    return if k == 2 { WIDTH_NAMES } else if k == 3 { STYLE_NAMES } else { COLOR_PROPERTY_NAMES };
  }
  if k < 10 {
    return BORDER_NAMES;
  }
  if k == 10 { FONT_NAMES } else if k == 11 { LIST_NAMES } else if k == 12 { BACKGROUND_NAMES } else { EMPHASIS_NAMES }
}

// A declaration for each longhand property of the shorthand `k` of
// `SHORTHANDS`, with the value of `values` at the same place. The
// border of one side has three names of `BORDER_NAMES`.
function declared_each(k: i32, values: string[], important: bool): Declaration[] {
  let names = longhands(k);
  let from = if k > 5 && k < 10 { (k - 6) * 3 } else { 0 };
  let count = if k > 5 && k < 10 { 3 } else { names.len() };
  let out: Declaration[] = [];
  for i in 0..count {
    out = out.append(Declaration { name: names[from + i], value: values[i % values.len()], important: important });
  }
  out
}

// Is the length `l` a length or a percentage that is not negative? A
// number with no unit is a length only when it is 0.
function (l: Length) sized(percent: bool): bool {
  if l.unit == Unitless {
    return l.number == 0.0;
  }
  l.number >= 0.0 && (percent || l.unit != Percent)
}

// Is `part` a width of a border?
function is_line_width(part: string): bool {
  let Some(l) = length(part) else {
    return has(LINE_WIDTHS, part);
  };
  l.sized(false)
}

// Is `part` a colour, or `currentcolor`?
function is_color(part: string): bool {
  same_word(part, "currentcolor") || color(part).is_some()
}

// Is `part` a value for one side of the shorthand `k` of `SHORTHANDS`,
// which is less than 5?
function fits_side(k: i32, part: string): bool {
  if k >= 2 {
    return if k == 2 { is_line_width(part) } else if k == 3 { has(LINE_STYLES, part) } else { is_color(part) };
  }
  let Some(l) = length(part) else {
    return k == 0 && same_word(part, "auto");
  };
  if k == 0 { l.unit != Unitless || l.number == 0.0 } else { l.sized(true) }
}

// The values of the four sides from one to four parts, or an empty list
// when a part is not a value of the shorthand `k`.
function four_sides(k: i32, given: string[]): string[] {
  let n = given.len();
  if n < 1 || n > 4 {
    return [];
  }
  for part in given {
    if !fits_side(k, part) {
      return [];
    }
  }
  let right = if n > 1 { given[1] } else { given[0] };
  [given[0], right, if n > 2 { given[2] } else { given[0] }, if n > 3 { given[3] } else { right }]
}

// The place of a part of a border value: 0 for a width, 1 for a style
// and 2 for a colour, or -1.
function border_part(part: string): i32 {
  if has(LINE_STYLES, part) {
    return 1;
  }
  if is_line_width(part) {
    return 0;
  }
  if is_color(part) { 2 } else { -1 }
}

// The width, the style and the colour of a border from one to three
// parts, or an empty list when the parts are not such a value.
function border_values(given: string[]): string[] {
  let out = BORDER_INITIAL;
  let seen = 0;
  for part in given {
    let k = border_part(part);
    if k < 0 || (seen >> k & 1) != 0 {
      return [];
    }
    seen |= 1 << k;
    out = out.with(k, part);
  }
  if given.len() == 0 { [] } else { out }
}

// Is `part` a weight of a font: a word, or a number from 1 to 1000?
function is_weight(part: string): bool {
  let Some(l) = length(part) else {
    return has(FONT_WEIGHTS, part);
  };
  l.unit == Unitless && l.number >= 1.0 && l.number <= 1000.0
}

// The place in `FONT_NAMES` of a part before the size of a `font` value,
// 7 for `normal`, or -1.
function font_part(part: string): i32 {
  if same_word(part, "normal") {
    return 7;
  }
  if same_word(part, "italic") || same_word(part, "oblique") {
    return 0;
  }
  if same_word(part, "small-caps") {
    return 1;
  }
  if is_weight(part) {
    return 2;
  }
  if has(FONT_STRETCHES, part) { 3 } else { -1 }
}

// Is `part` a size of a font?
function is_font_size(part: string): bool {
  let Some(l) = length(part) else {
    return has(FONT_SIZES, part);
  };
  l.sized(true)
}

// Is `part` a height of a line?
function is_line_height(part: string): bool {
  let Some(l) = length(part) else {
    return same_word(part, "normal");
  };
  l.number >= 0.0
}

// The values of `FONT_NAMES` from the value `value` of `font`, or an
// empty list when the value is not correct.
function font_values(value: string): string[] {
  let spans = part_spans(value);
  let out = ["normal", "normal", "normal", "normal", "", "normal", ""];
  let seen = 0;
  let i = 0;
  while i < spans.len() && i < 4 {
    let part = slice_unchecked(value, low(spans[i]), high(spans[i]));
    let k = font_part(part);
    if k < 0 {
      break;
    }
    if k < 7 && (seen >> k & 1) != 0 {
      return [];
    }
    seen |= 1 << k;
    out = if k < 7 { out.with(k, part.to_owned()) } else { out };
    i += 1;
  }
  font_tail(value, spans, i, out)
}

// `out` with the size, the height of a line and the family of a `font`
// value, whose size is the part `i`.
function font_tail(value: string, spans: u64[], i: i32, own out: string[]): string[] {
  if i >= spans.len() || !is_font_size(slice_unchecked(value, low(spans[i]), high(spans[i]))) {
    return [];
  }
  out = out.with(4, slice_unchecked(value, low(spans[i]), high(spans[i])).to_owned());
  let at = i + 1;
  if at + 1 < spans.len() && slice_unchecked(value, low(spans[at]), high(spans[at])) == "/" {
    let height = slice_unchecked(value, low(spans[at + 1]), high(spans[at + 1]));
    if !is_line_height(height) {
      return [];
    }
    out = out.with(5, height.to_owned());
    at += 2;
  }
  if at >= spans.len() {
    return [];
  }
  out.with(6, slice_unchecked(value, low(spans[at]), high(spans[spans.len() - 1])).to_owned())
}

// The place in `LIST_NAMES` of a part of a `list-style` value, or -1. A
// type is a name or a string, and an image is a function.
function list_part(part: string): i32 {
  if same_word(part, "inside") || same_word(part, "outside") {
    return 1;
  }
  if part.ends_with(")") {
    return 2;
  }
  let kind = low(token(part, 0));
  if kind == T_IDENT || kind == T_STRING { 0 } else { -1 }
}

// The type, the position and the image of a list from one to three
// parts, or an empty list when the parts are not such a value.
function list_values(given: string[]): string[] {
  let out = ["", "", ""];
  for part in given {
    let k = list_part(part);
    let at = if same_word(part, "none") && out[0] != "" { 2 } else { k };
    if k < 0 || out[at] != "" {
      return [];
    }
    out = out.with(at, part);
  }
  if given.len() == 0 {
    return [];
  }
  [if out[0] == "" { "disc" } else { out[0] }, if out[1] == "" { "outside" } else { out[1] }, if out[2] == "" { "none" } else { out[2] }]
}

// The place in `BACKGROUND_NAMES` of a part of a `background` value, or
// -1.
function background_part(part: string): i32 {
  if same_word(part, "none") || part.ends_with(")") && color(part).is_none() {
    return 1;
  }
  if is_color(part) {
    return 0;
  }
  if has(REPEATS, part) {
    return 2;
  }
  if has(ATTACHMENTS, part) {
    return 3;
  }
  if has(POSITIONS, part) || length(part).is_some() { 4 } else { -1 }
}

// Tells if the place `k` of `BACKGROUND_NAMES` takes a second part after
// a part of the place `last`. Only a repeat and a position have two parts,
// one after the other. `pair` tells that the place has two parts.
function second_part(k: i32, last: i32, pair: bool): bool {
  k == last && !pair && (k == 2 || k == 4)
}

// The values of `BACKGROUND_NAMES` from the parts of a `background`
// value with one layer, or an empty list when the parts are not such a
// value.
function background_values(given: string[]): string[] {
  let out = ["", "", "", "", ""];
  let last = -1;
  let pair = false;
  for part in given {
    let k = background_part(part);
    if k < 0 {
      return [];
    }
    if out[k] != "" && !second_part(k, last, pair) {
      return [];
    }
    pair = out[k] != "";
    out = out.with(k, if pair { out[k] + " " + part } else { part });
    last = k;
  }
  if given.len() == 0 {
    return [];
  }
  let initial = ["transparent", "none", "repeat", "scroll", "0% 0%"];
  for k in 0..5 {
    out = if out[k] == "" { out.with(k, initial[k]) } else { out };
  }
  out
}

// The place of a part of a `text-emphasis` value: 0 for `none` and for a
// string, 1 for a fill, 2 for a shape and 3 for a colour, or -1.
function emphasis_part(part: string): i32 {
  if same_word(part, "none") || low(token(part, 0)) == T_STRING {
    return 0;
  }
  if same_word(part, "filled") || same_word(part, "open") {
    return 1;
  }
  if has(EMPHASIS_SHAPES, part) { 2 } else if is_color(part) { 3 } else { -1 }
}

// The style of the marks from `none` or a string, a fill and a shape. ""
// for a value that has the first one and one of the others.
function emphasis_style(whole: string, fill: string, shape: string): string {
  let words = fill + (if fill == "" || shape == "" { "" } else { " " }) + shape;
  if whole != "" {
    return if words == "" { whole } else { "" };
  }
  if words == "" { "none" } else { words }
}

// The style and the colour of the marks from one to three parts, or an
// empty list when the parts are not such a value.
function emphasis_values(given: string[]): string[] {
  let out = ["", "", "", ""];
  for part in given {
    let k = emphasis_part(part);
    if k < 0 || out[k] != "" {
      return [];
    }
    out = out.with(k, part);
  }
  let style = emphasis_style(out[0], out[1], out[2]);
  if given.len() == 0 || style == "" {
    return [];
  }
  [style, if out[3] == "" { "currentcolor" } else { out[3] }]
}

// The values of the longhand properties of the shorthand `k` of
// `SHORTHANDS`, or an empty list when the value is not correct.
function expanded(k: i32, value: string, given: string[]): string[] {
  if given.len() == 1 && has(WIDE, given[0]) {
    return given;
  }
  if k < 5 {
    return four_sides(k, given);
  }
  if k < 10 {
    return if given.len() > 3 { [] } else { border_values(given) };
  }
  if k == 10 {
    return font_values(value);
  }
  if k == 11 { list_values(given) } else if k == 12 { background_values(given) } else { emphasis_values(given) }
}

// Does `value` have `var(`, without the case of the ASCII letters?
function has_var(value: string): bool {
  for i in 0..value.len() - 3 {
    if (value[i] as i32 | 32) == 118 && value[i + 3] as i32 == 40 && letters_are(value, i, "var") {
      return true;
    }
  }
  false
}

// Does the shorthand `k` of `SHORTHANDS` stay as it is for the value
// with the parts `given`?
function stays(k: i32, value: string, given: string[]): bool {
  if has_var(value) {
    return true;
  }
  if k == 10 {
    return given.len() == 1 && has(SYSTEM_FONTS, given[0]);
  }
  k == 12 && (has(given, ",") || has(given, "/"))
}

// The longhand declarations of the declaration `d`. For a property that
// is not a shorthand of `SHORTHANDS`, the list has `d`. For a shorthand
// whose value is not correct, the list is empty, because CSS ignores the
// declaration. Three values stay as they are: a value with `var()`, a
// system font, and a `background` value with a size or with more than one
// layer. The name of `d` is in lower case, as a parse gives it.
pub function expand(d: Declaration): Declaration[] {
  let Some(k) = SHORTHANDS.index_of(d.name) else {
    return [d];
  };
  let given = parts(d.value);
  if stays(k, d.value, given) {
    return [d];
  }
  let values = expanded(k, d.value, given);
  if values.len() == 0 { [] } else { declared_each(k, values, d.important) }
}
```

### Computed styles

`style` makes one pass through a document and gives the style of each element. The pass keeps the keys of the elements above the element in work, thus it does not read them again for each element.

A styler keeps the longhand declarations of each rule as numbers: the place of the name in a table of names, and the place of the value in a table of values. `longs` has them, `long_spans` has the range of each rule, and `long_splits` has the first declaration of each rule with `!important`. The pass thus compares no text.

For one element, the pass writes each declaration to a slate in the order of the cascade. The slate has three values for each name: one for each origin. A `revert` takes the value of the origin before it. The pass then writes an entry to the tape for each name of the slate that has a value.

An element has no copy of the values of its parent. It has a link to the nearest element above it with an entry for an inherited property, and `value` follows the links. Thus the memory of a style is in proportion to the count of the declarations, and an element with no declaration adds no entry. `initial` for an inherited property writes an entry with no value, which stops the search.

The pass also keeps the element children that are before each element of the path. A selector with `+` or `~`, and `:nth-child()`, read that list. They do not read the children of the parent from the first child again.

A selector such as `:last-child` or `:nth-of-type()` needs more: the count of the children, or the place of each child among the children of its name. When a style sheet has such a selector, the pass finds these numbers one time for each parent. `need` tells which numbers the pass finds.

```fern
<<computed styles>>=
// The properties that an element takes from its parent when it has no
// declaration for them. A custom property is also such a property.
const INHERITED: string[] = [
  "border-collapse", "border-spacing", "caption-side", "caret-color", "color",
  "color-scheme", "cursor", "direction", "empty-cells", "font-family",
  "font-feature-settings", "font-kerning", "font-size", "font-size-adjust", "font-stretch",
  "font-style", "font-variant", "font-variant-alternates", "font-variant-caps", "font-variant-east-asian",
  "font-variant-ligatures", "font-variant-numeric", "font-variant-position", "font-weight", "hanging-punctuation",
  "hyphens", "image-rendering", "letter-spacing", "line-break", "line-height",
  "list-style-image", "list-style-position", "list-style-type", "orphans", "overflow-wrap",
  "pointer-events", "quotes", "ruby-align", "ruby-position", "tab-size",
  "text-align", "text-align-last", "text-combine-upright", "text-emphasis-color", "text-emphasis-position",
  "text-emphasis-style", "text-indent", "text-justify", "text-orientation", "text-rendering",
  "text-shadow", "text-transform", "text-underline-position", "visibility", "white-space",
  "widows", "word-break", "word-spacing", "word-wrap", "writing-mode",
  "-epub-hyphens", "-epub-line-break", "-epub-ruby-position", "-epub-text-align-last", "-epub-text-combine",
  "-epub-text-emphasis-color", "-epub-text-emphasis-position", "-epub-text-emphasis-style", "-epub-text-orientation", "-epub-text-underline-position",
  "-epub-word-break", "-epub-writing-mode", "-webkit-hyphens", "-webkit-text-orientation", "-webkit-writing-mode",
];

// Does an element take the property `name` from its parent when it has no
// declaration for it? `name` is in lower case, as a parse gives it.
pub function inherits(name: string): bool {
  name.starts_with("--") || INHERITED.index_of(name).is_some()
}

// The kinds of a property name: an element takes it from its parent, and
// it is a custom property.
const K_INHERITED: u8 = 1u8;

const K_CUSTOM: u8 = 2u8;

// The marks of a value: it has a length in `em`, `rem`, `ex` or `ch`, and
// it has a percentage.
const M_FONT: u8 = 1u8;

const M_PERCENT: u8 = 2u8;

// A value that is not there, and the values that are the keywords
// `inherit`, `initial`, `unset` and `revert`. Each other value is a place
// in `Words.texts`.
const NONE: i32 = -1;

const V_INHERIT: i32 = -2;

const V_INITIAL: i32 = -3;

const V_UNSET: i32 = -4;

const V_REVERT: i32 = -5;

// The places of `font-size` and `line-height` in the names of each
// `Words`.
const FONT_SIZE: i32 = 0;

const LINE_HEIGHT: i32 = 1;

// The font size of the initial value `medium`, in CSS pixels.
const MEDIUM: f64 = 16.0;

// The names of the properties and the values of longhand declarations.
// `slots` is a hash table from a name to its place in `names`. A name has
// a kind, and a value has marks.
struct Words { names: string[], slots: i32[], kinds: u8[], texts: string[], marks: u8[] }

// The place of the name `name` in `w.names`, or -1.
function (w: Words) place(name: string): i32 {
  let size = w.slots.len();
  if size == 0 {
    return -1;
  }
  let at = slot_of(hashed(0, name), size);
  while w.slots[at] >= 0 {
    if w.names[w.slots[at]] == name {
      return w.slots[at];
    }
    at = slot_of(at + 1, size);
  }
  -1
}

// `slots` with the place `k` of the name `name`. `slots` has an empty
// slot.
function slotted(own slots: i32[], name: string, k: i32): i32[] {
  let at = slot_of(hashed(0, name), slots.len());
  while slots[at] >= 0 {
    at = slot_of(at + 1, slots.len());
  }
  slots.with(at, k)
}

// A table of slots for the names `names`, with no more than one half of
// its slots in use.
function slots_for(names: string[]): i32[] {
  let size = 64;
  while size < 4 * names.len() {
    size *= 2;
  }
  let slots: i32[] = [];
  for k in 0..size {
    slots = slots.append(-1);
  }
  for k in 0..names.len() {
    slots = slotted(slots, names[k], k);
  }
  slots
}

// The kind of the property `name`.
function kind_of(name: string): u8 {
  if name.starts_with("--") {
    return K_INHERITED | K_CUSTOM;
  }
  if INHERITED.index_of(name).is_some() { K_INHERITED } else { 0u8 }
}

// `w` with the name `name`, which `w` does not have.
function (own w: Words) named(name: string): Words {
  let names = w.names.append(name);
  let kinds = w.kinds.append(kind_of(name));
  let slots = if w.slots.len() < 2 * names.len() { slots_for(names) } else { slotted(w.slots, name, names.len() - 1) };
  Words { ...w, names: names, slots: slots, kinds: kinds }
}

// The words with the names `font-size` and `line-height`.
function words(): Words {
  Words { names: [], slots: [], kinds: [], texts: [], marks: [] }.named("font-size").named("line-height")
}

// The value that `value` is when it is `inherit`, `initial`, `unset`,
// `revert` or `revert-layer`, or `NONE`. A style sheet with no layer
// gives `revert-layer` the effect of `revert`.
function keyword(value: string): i32 {
  let lead = byte(value, 0) | 32;
  if value.len() < 5 || lead != 105 && lead != 117 && lead != 114 && lead != 47 {
    return NONE;
  }
  let spans = part_spans(value);
  if spans.len() != 1 {
    return NONE;
  }
  let word = slice_unchecked(value, low(spans[0]), high(spans[0])).to_owned();
  for k in 0..WIDE.len() {
    if same_word(word, WIDE[k]) {
      return V_INHERIT - k;
    }
  }
  if same_word(word, "revert-layer") { V_REVERT } else { NONE }
}

// The mark of the token `t` at `at` of `value`.
function token_mark(value: string, at: i32, t: u64): u8 {
  if low(t) == T_PERCENT {
    return M_PERCENT;
  }
  if low(t) != T_DIMENSION {
    return 0u8;
  }
  let k = unit_of(value, number_end(value, at), high(t));
  if k >= U_EM && k <= U_CH { M_FONT } else { 0u8 }
}

// The marks of the value `value`.
function marked(value: string): u8 {
  let out = 0u8;
  let at = 0;
  while at < value.len() {
    let t = token(value, at);
    out |= token_mark(value, at, t);
    at = high(t).max(at + 1);
  }
  out
}

// Words and a list of longhand declarations: for each one the place of
// its name and its value.
struct Longs { w: Words, longs: u64[] }

// `l` with the declaration of the value `value` for the property `name`.
// A `font-size` whose value is not a font size is not a declaration. The
// module does not read a function, thus a value with a function is one.
function (own l: Longs) with_long(name: string, value: string): Longs {
  let w = l.w;
  let n = w.place(name);
  if n < 0 {
    n = w.names.len();
    w = w.named(name);
  }
  let v = keyword(value);
  if n == FONT_SIZE && v == NONE && !value.contains("(") && !is_font_size(value) {
    return Longs { w: w, longs: l.longs };
  }
  if v == NONE {
    v = w.texts.len();
    w = Words { ...w, texts: w.texts.append(value), marks: w.marks.append(marked(value)) };
  }
  Longs { w: w, longs: l.longs.append(pair(n, v)) }
}

// `l` with the longhand declarations of the declarations `from` to `to`
// of `given`.
function (own l: Longs) with_range(given: Declaration[], from: i32, to: i32): Longs {
  for i in from..to {
    for long in expand(given[i]) {
      l = l.with_long(long.name, long.value);
    }
  }
  l
}

// The CSS pixels of the first 8 names of `FONT_SIZES`.
const SIZE_PIXELS: f64[] = [9.0, 10.0, 13.0, 16.0, 18.0, 24.0, 32.0, 48.0];

// The font size that the value `text` of `font-size` gives, in CSS
// pixels, or -1.0 for a value with a function. `parent` is the font size
// of the parent and `root` that of the root element.
function font_pixels(text: string, parent: f64, root: f64, m: Media): f64 {
  if let Some(l) = length(text) {
    return l.pixels(parent, root, parent, m);
  }
  for k in 0..FONT_SIZES.len() {
    if same_word(text, FONT_SIZES[k]) {
      return if k < 8 { SIZE_PIXELS[k] } else if k == 8 { parent * 1.2 } else { parent / 1.2 };
    }
  }
  -1.0
}

// The CSS pixels of the token `t` at `at` of `value` when it is a length
// in `em`, `rem`, `ex` or `ch`. With `percent`, a percentage is a part of
// `em`.
function token_pixels(value: string, at: i32, t: u64, em: f64, rem: f64, percent: bool): Option[f64] {
  let kind = low(t);
  if kind != T_DIMENSION && !(percent && kind == T_PERCENT) {
    return None;
  }
  let Some(v) = number_at(value, at) else {
    return None;
  };
  if kind == T_PERCENT {
    return Some(v * em / 100.0);
  }
  let k = unit_of(value, number_end(value, at), high(t));
  if k < U_EM || k > U_CH {
    return None;
  }
  Some(v * (if k == U_EM { em } else if k == U_REM { rem } else { em * 0.5 }))
}

// `value` with each length in `em`, `rem`, `ex` or `ch` in CSS pixels.
// `em` is the font size of the element and `rem` that of the root
// element. With `percent`, each percentage is also in CSS pixels.
function fixed(value: string, em: f64, rem: f64, percent: bool): string {
  let out = "";
  let from = 0;
  let at = 0;
  while at < value.len() {
    let t = token(value, at);
    let end = high(t).max(at + 1);
    if let Some(v) = token_pixels(value, at, t, em, rem, percent) {
      out += slice_unchecked(value, from, at).to_owned() + v.to_string() + "px";
      from = end;
    }
    at = end;
  }
  out + slice_unchecked(value, from, value.len()).to_owned()
}

// The values that win for one element. `stamp` has, for each name, the
// number of the last element with a declaration for it. `win` has three
// values for each name: the value that wins in the agent origin, in the
// agent and the user origins, and in all the origins. `touched` has the
// names of the element `epoch`.
struct Slate { stamp: i32[], win: i32[], touched: i32[], epoch: i32 }

// `s` with a slot for each of `names` names.
function (own s: Slate) grown(names: i32): Slate {
  let stamp = s.stamp;
  let win = s.win;
  while stamp.len() < names {
    stamp = stamp.append(0);
    win = win.append(NONE).append(NONE).append(NONE);
  }
  Slate { ...s, stamp: stamp, win: win }
}

// `s` for the next element, with a slot for each of `names` names.
function (own s: Slate) fresh(names: i32): Slate {
  let next = s.grown(names);
  Slate { ...next, touched: next.touched.truncate(0), epoch: next.epoch + 1 }
}

// `s` with the declaration of the value `value` for the name `name`, from
// the origin `origin`. The declaration wins over each declaration that
// `s` has. `revert` gives the value of the origins before `origin`.
@inline
function (own s: Slate) put(name: i32, value: i32, origin: i32): Slate {
  let win = s.win;
  let at = name * 3;
  let v = value;
  if s.stamp[name] != s.epoch {
    v = if v == V_REVERT { V_UNSET } else { v };
    win = win.with(at, if origin == 0 { v } else { NONE }).with(at + 1, if origin < 2 { v } else { NONE }).with(at + 2, v);
    return Slate { stamp: s.stamp.with(name, s.epoch), win: win, touched: s.touched.append(name), epoch: s.epoch };
  }
  if v == V_REVERT {
    v = if origin == 0 || win[at + origin - 1] == NONE { V_UNSET } else { win[at + origin - 1] };
  }
  win = win.with(at + 2, v);
  if origin < 2 {
    win = win.with(at + 1, v);
  }
  if origin == 0 {
    win = win.with(at, v);
  }
  Slate { ...s, win: win }
}

// `s` with the declarations `from` to `to` of `longs`, from the origin
// `origin`.
function (own s: Slate) taken(longs: u64[], from: i32, to: i32, origin: i32): Slate {
  for i in from..to {
    s = s.put(low(longs[i]), high(longs[i]), origin);
  }
  s
}

// `s` with the longhand declarations of the rules of `keys[from:to]` that
// have `!important`, or those that do not have it.
function (st: Styler) laid(own s: Slate, keys: u64[], from: i32, to: i32, important: bool): Slate {
  for k in from..to {
    let rule = high(st.what[entry_of(keys[k])]);
    let span = st.long_spans[rule];
    let split = st.long_splits[rule];
    s = s.taken(st.longs, if important { split } else { low(span) }, if important { high(span) } else { split }, origin_of(keys[k]));
  }
  s
}

// The style of each element of a document. `nodes` has the elements in
// the order of the document. `spans` has the part of `tape` for each
// element: an entry for each property that the element has a declaration
// for, with the place of the name and the place of the value. The
// inherited properties are first, and `mids` has their end. `links` has,
// for each element, the nearest element above it with an inherited
// property, or -1. An entry of an inherited property with no value hides
// the entries of the elements above. `sizes` has the font sizes.
pub struct Styles { media: Media, words: Words, nodes: i32[], spans: u64[], mids: i32[], links: i32[], sizes: f64[], tape: u64[], root: f64 }

// The state of a style pass. `path`, `locals`, `ids`, `classes`, `under`
// and `index` have one entry for each element from the root element down
// to the element in work: the node, the keys of a `Tree`, the bits of the
// keys of the element and of the elements above it, and the place of the
// element in `nodes`. `memo_em` and `memo_id` have, for a value of the
// styler, the last font size that it was computed for and the result.
// `got` is the result of the last `computed`. `at` has the place in the
// tape of each property of the parent that is not inherited: `at_stamp`
// tells which element a place is for, and `mapped_for` which element the
// places are complete for.
struct Pass {
  media: Media,
  path: i32[],
  locals: string[],
  ids: string[],
  classes: string[],
  under: u64[],
  index: i32[],
  olds: i32[],
  starts: i32[],
  ranks: i32[],
  rank_starts: i32[],
  need: i32,
  words: Words,
  scratch: u64[],
  slate: Slate,
  nodes: i32[],
  spans: u64[],
  mids: i32[],
  links: i32[],
  sizes: f64[],
  tape: u64[],
  memo_em: f64[],
  memo_id: i32[],
  at: i32[],
  at_stamp: i32[],
  mapped_for: i32,
  root: f64,
  got: i32,
}

// What the values of an element need from its parent: the part of the
// tape with the properties of the parent that are not inherited, and the
// font size of the parent. `own_size` is the font size of the element.
struct Parent { mid: i32, to: i32, size: f64, own_size: f64 }

// A pass with no element for the styler `st`.
function pass(st: Styler): Pass {
  let memo_em: f64[] = [];
  let memo_id: i32[] = [];
  for k in 0..st.words.texts.len() {
    memo_em = memo_em.append(0.0);
    memo_id = memo_id.append(NONE);
  }
  let need = NEED_NONE;
  for sheet in st.sheets {
    need = need.max(sheet.need());
  }
  Pass {
    media: st.media,
    path: [],
    locals: [],
    ids: [],
    classes: [],
    under: [],
    index: [],
    olds: [],
    starts: [],
    ranks: [],
    rank_starts: [],
    need: need,
    words: st.words,
    scratch: [],
    slate: Slate { stamp: [], win: [], touched: [], epoch: 0 },
    nodes: [],
    spans: [],
    mids: [],
    links: [],
    sizes: [],
    tape: [],
    memo_em: memo_em,
    memo_id: memo_id,
    at: [],
    at_stamp: [],
    mapped_for: 0,
    root: MEDIUM,
    got: NONE,
  }
}

// `p` with an empty list for the element children of `parent`.
function (own p: Pass) opened(d: xml.Document, parent: i32): Pass {
  let need = p.need;
  if need == NEED_NONE {
    return Pass { ...p, starts: p.starts.append(p.olds.len()) };
  }
  Pass {
    ...p,
    starts: p.starts.append(p.olds.len()),
    rank_starts: p.rank_starts.append(p.ranks.len()),
    ranks: ranked_level(p.ranks, d, parent, need),
  }
}

// `p` with the keys of the element `node`, which is below the last
// element of `p.path`.
function (own p: Pass) entered(d: xml.Document, node: i32): Pass {
  let local = d.local(node);
  let id = d.attribute(node, "id").unwrap_or("");
  let class = d.attribute(node, "class").unwrap_or("");
  let depth = p.path.len();
  let above = if depth == 0 { 0u64 } else { p.under[depth - 1] };
  let bits = above | bit_of(E_TYPE, local) | class_bits(class) | (if id == "" { 0u64 } else { bit_of(E_ID, id) });
  let parent = if depth == 0 { d.top() } else { p.path[depth - 1] };
  let q = if p.starts.len() == depth { p.opened(d, parent) } else { p };
  Pass {
    ...q,
    path: q.path.append(node),
    locals: q.locals.append(local),
    ids: q.ids.append(id),
    classes: q.classes.append(class),
    under: q.under.append(bits),
    olds: q.olds.append(node),
  }
}

// `p` without its last element.
function (own p: Pass) left(): Pass {
  let depth = p.path.len() - 1;
  let below = p.starts.len() > depth + 1;
  let ranked = p.rank_starts.len() > depth + 1;
  Pass {
    ...p,
    path: p.path.truncate(depth),
    locals: p.locals.truncate(depth),
    ids: p.ids.truncate(depth),
    classes: p.classes.truncate(depth),
    under: p.under.truncate(depth),
    index: p.index.truncate(depth),
    olds: if below { p.olds.truncate(p.starts[depth + 1]) } else { p.olds },
    starts: if below { p.starts.truncate(depth + 1) } else { p.starts },
    ranks: if ranked { p.ranks.truncate(p.rank_starts[depth + 1]) } else { p.ranks },
    rank_starts: if ranked { p.rank_starts.truncate(depth + 1) } else { p.rank_starts },
  }
}

// `p` with the values that win from the rules of `keys` and from the
// value `inline` of the `style` attribute. `s` has the values of the
// declarations with no `!important` of the rules.
function (own p: Pass) with_inline(st: Styler, own s: Slate, keys: u64[], inline: string): Pass {
  let none: Declaration[] = [];
  let own_rule = declarations(inline, start(0), 0, AT_SEMICOLON);
  let count = own_rule.decls.len() / DECLARATION;
  let decls = gathered(gathered(none, inline, own_rule.decls, 0, count, false), inline, own_rule.decls, 0, count, true);
  let mid = count - urgent_in(own_rule.decls, 0, count);
  let l = Longs { w: p.words, longs: p.scratch.truncate(0) }.with_range(decls, 0, mid);
  let split = l.longs.len();
  l = l.with_range(decls, mid, count);
  let user = first_of(keys, 1);
  let author = first_of(keys, 2);
  s = s.grown(l.w.names.len()).taken(l.longs, 0, split, 2);
  s = st.laid(s, keys, author, keys.len(), true).taken(l.longs, split, l.longs.len(), 2);
  s = st.laid(st.laid(s, keys, user, author, true), keys, 0, user, true);
  Pass { ...p, words: l.w, scratch: l.longs, slate: s }
}

// `p` with the values that win for the element `node`, which is the last
// element of `p.path`.
function (own p: Pass) cascaded(st: Styler, d: xml.Document, node: i32): Pass {
  let depth = p.path.len() - 1;
  let above = if depth == 0 { 0u64 } else { p.under[depth - 1] };
  let keys = st.ranked(st.hits(Tree { d: d, path: p.path, known: true, locals: p.locals, ids: p.ids, classes: p.classes, above: above, olds: p.olds, starts: p.starts, ranks: p.ranks, rank_starts: p.rank_starts }, 0));
  let s = st.laid(Slate { ...p.slate }.fresh(p.words.names.len()), keys, 0, keys.len(), false);
  let inline = d.attribute(node, "style").unwrap_or("");
  if inline != "" {
    return p.with_inline(st, s, keys, inline);
  }
  let user = first_of(keys, 1);
  let author = first_of(keys, 2);
  s = st.laid(s, keys, author, keys.len(), true);
  Pass { ...p, slate: st.laid(st.laid(s, keys, user, author, true), keys, 0, user, true) }
}

// The font size of the element in work. `parent` is the font size of its
// parent.
function (p: Pass) sized(parent: f64): f64 {
  if p.slate.stamp[FONT_SIZE] != p.slate.epoch {
    return parent;
  }
  let v = p.slate.win[FONT_SIZE * 3 + 2];
  if v < 0 {
    return if v == V_INITIAL { MEDIUM } else { parent };
  }
  let size = font_pixels(p.words.texts[v], parent, p.root, p.media);
  if size < 0.0 { parent } else { size }
}

// `p` with `p.got` as the place of a new value `text`.
function (own p: Pass) made(text: string): Pass {
  let w = p.words;
  let id = w.texts.len();
  Pass { ...p, words: Words { ...w, texts: w.texts.append(text), marks: w.marks.append(0u8) }, got: id }
}

// `p` with `p.got` as the computed value of the value `v` of the property
// `name`. `em` is the font size that the value is computed for: that of
// the parent for a font size. `size` is the font size of the element.
function (own p: Pass) computed(v: i32, name: i32, em: f64, size: f64): Pass {
  let known = v < p.memo_id.len() && p.index.len() > 0;
  if known && p.memo_id[v] >= 0 && p.memo_em[v] == em {
    return Pass { ...p, got: p.memo_id[v] };
  }
  let text = if name == FONT_SIZE { size.to_string() + "px" } else { fixed(p.words.texts[v], em, p.root, name == LINE_HEIGHT) };
  let next = p.made(text);
  if !known {
    return next;
  }
  Pass { ...next, memo_em: next.memo_em.with(v, em), memo_id: next.memo_id.with(v, next.got) }
}

// Is the computed value of a value with the marks `mark` different from
// the value, for the property `name` of the kind `kind`?
function changes(name: i32, kind: u8, mark: u8): bool {
  if name == FONT_SIZE {
    return true;
  }
  if (kind & K_CUSTOM) != 0u8 {
    return false;
  }
  (mark & M_FONT) != 0u8 || name == LINE_HEIGHT && (mark & M_PERCENT) != 0u8
}

// `p` with the place in the tape of each property of the parent that is
// not inherited, for the element in work.
function (own p: Pass) mapped(e: Parent): Pass {
  if p.mapped_for == p.slate.epoch {
    return p;
  }
  let at = p.at;
  let at_stamp = p.at_stamp;
  while at.len() < p.words.names.len() {
    at = at.append(0);
    at_stamp = at_stamp.append(0);
  }
  for i in e.mid..e.to {
    at = at.with(low(p.tape[i]), i);
    at_stamp = at_stamp.with(low(p.tape[i]), p.slate.epoch);
  }
  Pass { ...p, at: at, at_stamp: at_stamp, mapped_for: p.slate.epoch }
}

// `p` with the value of the parent for the property `name`, which is not
// inherited, when the parent has one. The value becomes a computed value
// first.
function (own p: Pass) handed(name: i32, e: Parent): Pass {
  let q = p.mapped(e);
  if q.at_stamp[name] != q.slate.epoch {
    return q;
  }
  let v = high(q.tape[q.at[name]]);
  if (q.words.marks[v] & M_FONT) == 0u8 {
    return Pass { ...q, tape: q.tape.append(pair(name, v)) };
  }
  let text = fixed(q.words.texts[v], e.size, q.root, false);
  let next = q.made(text);
  Pass { ...next, tape: next.tape.append(pair(name, next.got)) }
}

// `p` with the value of the inherited property `name` for the element in
// work. `initial` gives an entry with no value, which hides the value of
// the elements above. `inherit` and `unset` give no entry.
function (own p: Pass) settled_inherited(name: i32, e: Parent): Pass {
  let v = p.slate.win[name * 3 + 2];
  if v == V_INITIAL {
    return Pass { ...p, tape: p.tape.append(pair(name, NONE)) };
  }
  if v < 0 {
    return p;
  }
  if !changes(name, p.words.kinds[name], p.words.marks[v]) {
    return Pass { ...p, tape: p.tape.append(pair(name, v)) };
  }
  let next = p.computed(v, name, if name == FONT_SIZE { e.size } else { e.own_size }, e.own_size);
  Pass { ...next, tape: next.tape.append(pair(name, next.got)) }
}

// `p` with the value of the property `name` for the element in work,
// when the property is not inherited and has a value.
function (own p: Pass) settled(name: i32, e: Parent): Pass {
  let v = p.slate.win[name * 3 + 2];
  if v == V_INHERIT {
    return p.handed(name, e);
  }
  if v < 0 { p } else { Pass { ...p, tape: p.tape.append(pair(name, v)) } }
}

// `p` with the values of the element in work for the properties that
// are inherited, or for those that are not.
function (own p: Pass) settled_all(inherited: bool, e: Parent): Pass {
  for k in 0..p.slate.touched.len() {
    let name = p.slate.touched[k];
    if (p.words.kinds[name] & K_INHERITED) != 0u8 == inherited {
      p = if inherited { p.settled_inherited(name, e) } else { p.settled(name, e) };
    }
  }
  p
}

// `p` with the style of the element `node`, which is the last element of
// `p.path`. The link of the element is the nearest element above it with
// an inherited property.
function (own p: Pass) emitted(node: i32): Pass {
  let me = p.nodes.len();
  let up = if p.index.len() == 0 { -1 } else { p.index[p.index.len() - 1] };
  let span = if up < 0 { 0u64 } else { p.spans[up] };
  let mid = if up < 0 { 0 } else { p.mids[up] };
  let parent_size = if up < 0 { MEDIUM } else { p.sizes[up] };
  let link = if up < 0 || mid > low(span) { up } else { p.links[up] };
  let from = p.tape.len();
  if p.slate.touched.len() == 0 {
    return Pass { ...p, nodes: p.nodes.append(node), spans: p.spans.append(pair(from, from)), mids: p.mids.append(from), links: p.links.append(link), sizes: p.sizes.append(parent_size), index: p.index.append(me) };
  }
  let size = p.sized(parent_size);
  let e = Parent { mid: mid, to: high(span), size: parent_size, own_size: size };
  let next = Pass { ...p, root: if up < 0 { size } else { p.root } }.settled_all(true, e);
  let end = next.tape.len();
  next = next.settled_all(false, e);
  Pass {
    ...next,
    nodes: next.nodes.append(node),
    spans: next.spans.append(pair(from, next.tape.len())),
    mids: next.mids.append(end),
    links: next.links.append(link),
    sizes: next.sizes.append(size),
    index: next.index.append(me),
  }
}

// The first element of the children of `parent` at `at` or after it, or
// -1.
function element_at(d: xml.Document, parent: i32, at: Option[i32]): i32 {
  let here = at;
  while true {
    let Some(child) = here else {
      return -1;
    };
    if d.is_element(child) {
      return child;
    }
    here = d.next(parent, child);
  }
}

// The style of each element of the document `d`: the values of the
// cascade, with the values that an element takes from its parent. A
// shorthand property gives its longhand properties. The style has no
// pseudo-element.
pub function (st: Styler) style(d: xml.Document): Styles {
  let p = pass(st);
  let node = d.root();
  while node >= 0 {
    p = p.entered(d, node);
    p = p.cascaded(st, d, node);
    p = p.emitted(node);
    node = element_at(d, node, d.first(node));
    while node < 0 && p.path.len() > 0 {
      let child = p.path[p.path.len() - 1];
      p = p.left();
      if p.path.len() > 0 {
        let parent = p.path[p.path.len() - 1];
        node = element_at(d, parent, d.next(parent, child));
      }
    }
  }
  Styles { media: p.media, words: p.words, nodes: p.nodes, spans: p.spans, mids: p.mids, links: p.links, sizes: p.sizes, tape: p.tape, root: p.root }
}

// The place of the element `node` in `s.nodes`, or -1.
function (s: Styles) place(node: i32): i32 {
  let from = 0;
  let to = s.nodes.len();
  while from < to {
    let at = (from + to) / 2;
    if s.nodes[at] == node {
      return at;
    }
    if s.nodes[at] < node {
      from = at + 1;
    } else {
      to = at;
    }
  }
  -1
}

// The place in `s.tape[from:to]` of the entry of the name `n`, or -1.
function (s: Styles) entry(n: i32, from: i32, to: i32): i32 {
  for i in from..to {
    if low(s.tape[i]) == n {
      return i;
    }
  }
  -1
}

// The place in the tape of the entry that gives the element `k` its
// value for the name `n`, or -1: an entry of the element, or for an
// inherited property the entry of the nearest element above it.
function (s: Styles) source(k: i32, n: i32): i32 {
  let own = s.entry(n, low(s.spans[k]), high(s.spans[k]));
  if own >= 0 || (s.words.kinds[n] & K_INHERITED) == 0u8 {
    return own;
  }
  let up = s.links[k];
  while up >= 0 {
    let i = s.entry(n, low(s.spans[up]), s.mids[up]);
    if i >= 0 {
      return i;
    }
    up = s.links[up];
  }
  -1
}

// The value of the property `name` for the element `node`, or `None` for
// a property with no value: the element then has the initial value of
// the property. `name` is in lower case. A length in `em`, `rem`, `ex`
// or `ch` of an inherited property is in CSS pixels.
pub function (s: Styles) value(node: i32, name: string): Option[string] {
  let k = s.place(node);
  let n = s.words.place(name);
  if k < 0 || n < 0 {
    return None;
  }
  let i = s.source(k, n);
  if i < 0 || high(s.tape[i]) < 0 { None } else { Some(s.words.texts[high(s.tape[i])]) }
}

// The names of the properties of the style. An entry of an element has
// the place of its name in this list.
pub function (s: Styles) names(): string[] {
  s.words.names
}

// The values of the style. An entry of an element has the place of its
// value in this list.
pub function (s: Styles) texts(): string[] {
  s.words.texts
}

// The place of the element `node` among the elements of the style, or
// -1. The elements are in the order of the document. `before` is the
// place of an element before `node`, or -1: the search is short when
// `node` is the next element.
pub function (s: Styles) place_after(node: i32, before: i32): i32 {
  let next = before + 1;
  if next >= 0 && next < s.nodes.len() && s.nodes[next] == node {
    return next;
  }
  s.place(node)
}

// The first entry of the element at the place `k` and the place after
// its last entry. An element has one entry for each property that it
// has a declaration for.
pub function (s: Styles) entries(k: i32): (i32, i32) {
  if k < 0 || k >= s.spans.len() {
    return (0, 0);
  }
  (low(s.spans[k]), high(s.spans[k]))
}

// The place in `names` of the property of the entry `i`.
@inline
pub function (s: Styles) entry_name(i: i32): i32 {
  low(s.tape[i])
}

// The place in `texts` of the value of the entry `i`. It is negative
// for an entry that gives the property its initial value.
@inline
pub function (s: Styles) entry_text(i: i32): i32 {
  high(s.tape[i])
}

// The font size in CSS pixels of the element at the place `k`. A place
// that is not of an element has the size of `medium`.
pub function (s: Styles) size_at(k: i32): f64 {
  if k < 0 || k >= s.sizes.len() { MEDIUM } else { s.sizes[k] }
}

// The properties of an element, and for each name whether an entry for
// it was read.
struct Listing { out: Declaration[], seen: bool[] }

// `l` with the properties of `s.tape[from:to]` that have a value and
// whose name `l` did not read.
function (s: Styles) listed(own l: Listing, from: i32, to: i32): Listing {
  let out = l.out;
  let seen = l.seen;
  for i in from..to {
    let n = low(s.tape[i]);
    if !seen[n] && high(s.tape[i]) >= 0 {
      out = out.append(Declaration { name: s.words.names[n], value: s.words.texts[high(s.tape[i])], important: false });
    }
    seen = seen.with(n, true);
  }
  Listing { out: out, seen: seen }
}

// Each property of the element `node` that has a value, with the value:
// the properties that the element has a declaration for, and then the
// properties that it takes from the elements above it.
pub function (s: Styles) properties(node: i32): Declaration[] {
  let k = s.place(node);
  if k < 0 {
    return [];
  }
  let seen: bool[] = [];
  for n in 0..s.words.names.len() {
    seen = seen.append(false);
  }
  let l = s.listed(Listing { out: [], seen: seen }, low(s.spans[k]), high(s.spans[k]));
  let up = s.links[k];
  while up >= 0 {
    l = s.listed(l, low(s.spans[up]), s.mids[up]);
    up = s.links[up];
  }
  l.out
}

// The font size of the element `node` in CSS pixels. A node that is not
// an element of the document has the size of `medium`.
pub function (s: Styles) font_size(node: i32): f64 {
  let k = s.place(node);
  if k < 0 { MEDIUM } else { s.sizes[k] }
}

// The CSS pixels of the property `name` for the element `node`, when its
// value is a length, a percentage or a number. `whole` is the length that
// a percentage is a part of.
pub function (s: Styles) pixels(node: i32, name: string, whole: f64): Option[f64] {
  let Some(text) = s.value(node, name) else {
    return None;
  };
  let Some(l) = length(text) else {
    return None;
  };
  Some(l.pixels(s.font_size(node), s.root, whole, s.media))
}
```

### Encodings

`parse_bytes` finds the encoding as CSS Syntax tells: a byte order mark, and then an `@charset` rule in the first bytes. A different text is UTF-8.

```fern
<<encodings>>=
// Do the bytes of `b` start with the bytes `word`?
function leads(b: [u8], word: [u8]): bool {
  if word.len() > b.len() {
    return false;
  }
  for i in 0..word.len() {
    if b[i] != word[i] {
      return false;
    }
  }
  true
}

// The name of the encoding that an `@charset` rule at the start of `b`
// gives, as `encoding.label` gives it. "" for no rule and for a name that
// is not known.
function charset_of(b: [u8]): string {
  let head = utf8.from_bytes_lossy(b[0:b.len().min(1024)]);
  if !starts(head, 0, "@charset \"") {
    return "";
  }
  let end = __memchr(head, 34, 10);
  if end < 0 || byte(head, end + 1) != 59 {
    return "";
  }
  encoding.label(slice_unchecked(head, 10, end).to_owned())
}

// The style sheet of the bytes of a CSS file.
pub function parse_bytes(bytes: [u8]): Stylesheet {
  if leads(bytes, [0xFEu8, 0xFFu8]) {
    return parse(encoding.decoder("UTF-16BE").decode_view(bytes[2:bytes.len()]));
  }
  if leads(bytes, [0xFFu8, 0xFEu8]) {
    return parse(encoding.decoder("UTF-16LE").decode_view(bytes[2:bytes.len()]));
  }
  let name = if leads(bytes, [0xEFu8, 0xBBu8, 0xBFu8]) { "" } else { charset_of(bytes) };
  if name == "" || name == "UTF-8" || name == "UTF-16LE" || name == "UTF-16BE" {
    return parse(utf8.from_bytes_lossy(bytes));
  }
  parse(encoding.decoder(name).decode_view(bytes))
}
```
