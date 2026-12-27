# Style sheets

This module reads a CSS style sheet. It gives the rules of the style sheet, their declarations and their selectors, and it tells if a selector matches an element of an `xml.Document`.

## Model

`parse(text)` reads the text of a style sheet and gives a `Stylesheet`. `parse_bytes(bytes)` reads the bytes of a file: it finds the encoding of the bytes and it decodes them. `parse_declarations(text)` reads the value of a `style` attribute.

A rule of a style sheet is a number, and so is a selector. The methods of the style sheet read a rule or a selector. `rules()` gives the rules at the top of the style sheet. `rules_in(r)` gives the rules in the block of a `@media` rule or of a `@supports` rule.

A style rule has a list of selectors and a list of declarations. `selectors(r)` gives the selectors, and `declarations(r)` gives the declarations in the order of the style sheet. A `Declaration` has the name of a property in lower case, the text of the value, and `important`. The module does not read the value. A value is the text between the colon and the end of the declaration. It has no white space and no comment at its two ends, and it does not have `!important`.

`matches(sel, d, path)` tells if the selector `sel` matches an element of the XML document `d`. `path` has the elements from the element of the document down to the element: the document has no pointer from an element to its parent. `specificity(sel)` gives the specificity of a selector as one number, thus a program can sort the declarations that match an element. `pseudo_element(sel)` gives the pseudo-element of a selector, for example `before`.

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
- The module reads the blocks of `@media` and `@supports` rules, and it does not decide if their conditions are true. The declarations of `@font-face` and `@page` rules are declarations as those of a style rule. The block of a different at-rule is not read.
- In the argument of `:nth-child()` and the three pseudo-classes like it, a comment is white space.
- `parse_bytes` reads UTF-8, UTF-16 with a byte order mark, and each encoding of `std/encoding` that an `@charset` rule at the start of the bytes names. Bytes that are not correct in the encoding become U+FFFD.
- The time of `parse` is in proportion to the size of the text. The time of `matches` is in proportion to the size of the selector times the size of the path. The size of the path is the depth of the element plus the count of the children of each element of the path.

## Speed

The table has megabytes each second on one x86-64 host on 2026-12-27: the least time of 12 runs of a parse of a style sheet in memory, with `-O`. Each style sheet has 5 to 11 megabytes. `scripts/bench-css` makes the four style sheets and gives the three rows.

| Parser | Components | Selectors | Media rules | Minified |
| --- | --- | --- | --- | --- |
| `std/css`: rules, declarations, selectors | 186 | 115 | 172 | 178 |
| cssparser 0.33: tokens | 143 | 119 | 136 | 148 |
| lightningcss 1.0.0-alpha.72: rules, selectors, values | 29 | 42 | 27 | 26 |

cssparser is the tokenizer of Servo. Its row is a pass through the tokens, and it makes no rule. lightningcss also reads the value of each declaration, which `std/css` does not.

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

## Module assembly

```fern
<<*>>=
// This module reads CSS style sheets.
import "core/cmp";
import "std/encoding";
import "std/i32";
import "std/i64";
import "std/option";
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
function pair(low: i32, high: i32): u64 {
  return (low as u32) as u64 | (high as u32) as u64 << 32 as u64;
}

function low(w: u64): i32 {
  return (w & 0xFFFFFFFFu64) as i32;
}

function high(w: u64): i32 {
  return (w >> 32 as u64) as i32;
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
  if (i >= s.len()) {
    return -1;
  }
  return s[i] as i32;
}

// The classes of the byte `i` of `s`, or 0 after its end.
@inline
function bits(s: string, i: i32): i32 {
  if (i >= s.len()) {
    return 0;
  }
  return CLASS[s[i] as i32] as i32;
}

// Are the bytes of `s` at `i` the bytes of `word`?
function starts(s: string, i: i32, word: string): boolean {
  let end = i + word.len();
  return end <= s.len() && slice_unchecked(s, i, end) == word;
}

// The end of the white space at `i`.
function spaces(s: string, i: i32): i32 {
  let at = i;
  while ((bits(s, at) & SPACE) != 0) {
    at += 1;
  }
  return at;
}

// The end of the digits at `i`.
function digits(s: string, i: i32): i32 {
  let at = i;
  while ((bits(s, at) & DIGIT) != 0) {
    at += 1;
  }
  return at;
}

// Is the name `s[from:to]` the word `word`, without the case of the ASCII
// letters? `word` is in lower case.
function word_is(s: string, from: i32, to: i32, word: string): boolean {
  if (to - from != word.len()) {
    let escaped = to - from > word.len() && slash_at(s, from, to) < to;
    return escaped && unescaped(s, from, to, true).to_ascii_lower() == word;
  }
  for k in 0..word.len() {
    if ((s[from + k] as i32 | 32) != word[k] as i32) {
      return false;
    }
  }
  return true;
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
  if ((bits(s, i) & HEX) == 0) {
    return if (i < s.len()) { i + 1 } else { i };
  }
  let at = i + 1;
  while (at < i + 6 && (bits(s, at) & HEX) != 0) {
    at += 1;
  }
  if (byte(s, at) == 13 && byte(s, at + 1) == 10) {
    return at + 2;
  }
  return if ((bits(s, at) & SPACE) != 0) { at + 1 } else { at };
}

// Is the byte at `i` a backslash that starts an escape?
@inline
function escapes(s: string, i: i32): boolean {
  return byte(s, i) == 92 && (bits(s, i + 1) & LINE) == 0;
}

// The end of the name at `i`.
function name_end(s: string, i: i32): i32 {
  let at = i;
  while (at < s.len()) {
    at = __scan_set(s, at, NAME_STOP);
    if (!escapes(s, at)) {
      return at;
    }
    at = escape_end(s, at + 1);
  }
  return at;
}

// Do the bytes at `i` start an identifier?
function starts_ident(s: string, i: i32): boolean {
  if ((bits(s, i) & START) != 0) {
    return true;
  }
  if (byte(s, i) != 45) {
    return escapes(s, i);
  }
  return (bits(s, i + 1) & START) != 0 || byte(s, i + 1) == 45 || escapes(s, i + 1);
}

// Do the bytes at `i` start a number?
function starts_number(s: string, i: i32): boolean {
  let b = byte(s, i);
  let at = if (b == 43 || b == 45) { i + 1 } else { i };
  if ((bits(s, at) & DIGIT) != 0) {
    return true;
  }
  return byte(s, at) == 46 && (bits(s, at + 1) & DIGIT) != 0;
}

// The end of the number at `i`.
function number_end(s: string, i: i32): i32 {
  let b = byte(s, i);
  let at = digits(s, if (b == 43 || b == 45) { i + 1 } else { i });
  if (byte(s, at) == 46 && (bits(s, at + 1) & DIGIT) != 0) {
    at = digits(s, at + 2);
  }
  if ((byte(s, at) | 32) != 101) {
    return at;
  }
  let sign = byte(s, at + 1);
  let power = if (sign == 43 || sign == 45) { at + 2 } else { at + 1 };
  return if ((bits(s, power) & DIGIT) != 0) { digits(s, power + 1) } else { at };
}

// The token of the number at `i`.
function numeric(s: string, i: i32): u64 {
  let end = number_end(s, i);
  if (starts_ident(s, end)) {
    return pair(T_DIMENSION, name_end(s, end));
  }
  return if (byte(s, end) == 37) { pair(T_PERCENT, end + 1) } else { pair(T_NUMBER, end) };
}

// The end of the escape in a string whose backslash is before `i`. A
// backslash before a line end continues the string on the next line.
function string_escape(s: string, i: i32): i32 {
  if (byte(s, i) == 13 && byte(s, i + 1) == 10) {
    return i + 2;
  }
  return if ((bits(s, i) & LINE) != 0) { i + 1 } else { escape_end(s, i) };
}

// The end of the text of the string whose quote is at `i`: the position
// of the quote that ends the string, of a line end, or of the end of `s`.
function string_end(s: string, i: i32): i32 {
  let quote = s[i] as i32;
  let at = i + 1;
  while (true) {
    at = __scan_set(s, at, STRING_STOP);
    let b = byte(s, at);
    if (b == quote || b != 92 && b != 34 && b != 39) {
      return at;
    }
    at = if (b == 92) { string_escape(s, at + 1) } else { at + 1 };
  }
}

// The token of the string whose quote is at `i`.
function string_token(s: string, i: i32): u64 {
  let end = string_end(s, i);
  let b = byte(s, end);
  if (b < 0) {
    return pair(T_STRING, end);
  }
  return if (b == s[i] as i32) { pair(T_STRING, end + 1) } else { pair(T_BAD_STRING, end) };
}

// The end of a URL that is not correct, from `i`.
function bad_url_end(s: string, i: i32): i32 {
  let at = i;
  while (true) {
    at = __scan_set(s, at, URL_END);
    let b = byte(s, at);
    if (b < 0 || b == 41) {
      return if (b < 0) { at } else { at + 1 };
    }
    at = if (escapes(s, at)) { escape_end(s, at + 1) } else { at + 1 };
  }
}

// The token of a URL whose text ends at `at`: `)` or the end of `s` ends
// the token there.
function url_close(s: string, at: i32): u64 {
  let b = byte(s, at);
  if (b < 0 || b == 41) {
    return pair(T_URL, if (b < 0) { at } else { at + 1 });
  }
  return pair(T_BAD_URL, bad_url_end(s, at));
}

// The token of the URL without quotes whose text starts at `i`.
function url_token(s: string, i: i32): u64 {
  let at = i;
  while (true) {
    at = __scan_set(s, at, URL_STOP);
    if (!escapes(s, at)) {
      return url_close(s, spaces(s, at));
    }
    at = escape_end(s, at + 1);
  }
}

// Is the name `s[i:end]` the name `url`?
function is_url(s: string, i: i32, end: i32): boolean {
  return end - i == 3 && (s[i] as i32 | 32) == 117 && (s[i + 1] as i32 | 32) == 114 && (s[i + 2] as i32 | 32) == 108;
}

// The token that starts with the name at `i`: an identifier, a function,
// or a URL.
function ident_like(s: string, i: i32): u64 {
  let end = name_end(s, i);
  if (byte(s, end) != 40) {
    return pair(T_IDENT, end);
  }
  if (!is_url(s, i, end)) {
    return pair(T_FUNCTION, end + 1);
  }
  let at = spaces(s, end + 1);
  let b = byte(s, at);
  return if (b == 34 || b == 39) { pair(T_FUNCTION, end + 1) } else { url_token(s, at) };
}

// The end of the comment whose text starts at `i`.
function comment_end(s: string, i: i32): i32 {
  let at = i;
  while (true) {
    let star = __memchr(s, 42, at);
    if (star < 0) {
      return s.len();
    }
    if (byte(s, star + 1) == 47) {
      return star + 2;
    }
    at = star + 1;
  }
}

// The token at `i` that starts with a sign, a dot or a backslash.
function signed_token(s: string, i: i32, lead: i32): u64 {
  if (lead != L_ESCAPE && starts_number(s, i)) {
    return numeric(s, i);
  }
  if (lead == L_MINUS && byte(s, i + 1) == 45 && byte(s, i + 2) == 62) {
    return pair(T_CDC, i + 3);
  }
  if (lead == L_MINUS && starts_ident(s, i) || lead == L_ESCAPE && escapes(s, i)) {
    return ident_like(s, i);
  }
  return pair(T_DELIM, i + 1);
}

// The token at `i` that starts with `#`, `@`, `<` or `/`.
function marked_token(s: string, i: i32, lead: i32): u64 {
  let end = i + 1;
  if (lead == L_SLASH && byte(s, end) == 42) {
    return pair(T_COMMENT, comment_end(s, i + 2));
  }
  if (lead == L_HASH && ((bits(s, end) & NAME) != 0 || escapes(s, end))) {
    return pair(T_HASH, name_end(s, end));
  }
  if (lead == L_AT && starts_ident(s, end)) {
    return pair(T_AT, name_end(s, end));
  }
  return if (lead == L_LESS && starts(s, i, "<!--")) { pair(T_CDO, i + 4) } else { pair(T_DELIM, end) };
}

// The token at `i` whose first byte has the less frequent start `lead`.
function rare_token(s: string, i: i32, lead: i32): u64 {
  if (lead == L_QUOTE) {
    return string_token(s, i);
  }
  if (lead == L_HASH || lead == L_AT || lead == L_LESS || lead == L_SLASH) {
    return marked_token(s, i, lead);
  }
  return signed_token(s, i, lead);
}

// The token at `i`: its kind, and the position after it.
function token(s: string, i: i32): u64 {
  if (i >= s.len()) {
    return pair(T_EOF, s.len());
  }
  let lead = LEAD[s[i] as i32] as i32;
  if (lead == L_NAME) {
    return ident_like(s, i);
  }
  if (lead == L_SPACE) {
    return pair(T_SPACE, spaces(s, i + 1));
  }
  if (lead < L_SPACE) {
    return pair(if (lead == 0) { T_DELIM } else { lead }, i + 1);
  }
  return if (lead == L_DIGIT) { numeric(s, i) } else { rare_token(s, i, lead) };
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
  if (k == T_OPEN_CURLY) {
    return T_CLOSE_CURLY;
  }
  if (k == T_OPEN_SQUARE) {
    return T_CLOSE_SQUARE;
  }
  return if (k == T_OPEN_PAREN || k == T_FUNCTION) { T_CLOSE_PAREN } else { 0 };
}

// The position after the block that a token of the kind `close` ends.
// `i` is the position after the token that opens the block.
function block_end(s: string, i: i32, close: i32): i32 {
  let outer: i32[] = [];
  let want = close;
  let at = i;
  while (true) {
    let t = token(s, at);
    let k = low(t);
    at = high(t);
    if (k == T_EOF || k == want && outer.len() == 0) {
      return at;
    }
    if (k == want) {
      want = outer[outer.len() - 1];
      outer = outer.truncate(outer.len() - 1);
    } else if (closer(k) != 0) {
      outer = outer.append(want);
      want = closer(k);
    }
  }
}

// The position after the token `t` at `at`, and after its block when the
// token opens a block.
function past(s: string, t: u64): i32 {
  let close = closer(low(t));
  return if (close != 0) { block_end(s, high(t), close) } else { high(t) };
}

// The position of the first token at or after `i`, outside each block,
// whose kind is in the set `stops`. The end of `s` when no such token is
// there.
function stop_at(s: string, i: i32, stops: i32): i32 {
  let at = i;
  while (true) {
    let t = token(s, at);
    let k = low(t);
    if (k == T_EOF || (stops >> k & 1) != 0) {
      return at;
    }
    at = past(s, t);
  }
}

// The position of the first token at or after `i` that is not white space
// and not a comment.
function skip(s: string, i: i32): i32 {
  let at = i;
  while (true) {
    let b = byte(s, at);
    if (b != 47 && (bits(s, at) & SPACE) == 0 || b == 47 && byte(s, at + 1) != 42) {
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
  while (true) {
    if ((bits(s, at) & SPACE) != 0) {
      spaced = 1;
      at = spaces(s, at + 1);
    } else if (byte(s, at) == 47 && byte(s, at + 1) == 42) {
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
  while (at < to) {
    let t = token(s, at);
    if (low(t) != T_SPACE && low(t) != T_COMMENT) {
      last = high(t);
    }
    at = high(t);
  }
  return last.min(to);
}
```

### Text

A name or a string can have escapes. `unescaped` gives the text that the escapes are for.

```fern
<<text>>=
// Add the UTF-8 bytes of the character `c` to `h`.
function push_character(h: usize, c: i32): void {
  if (c < 0x80) {
    buf_push_byte(h, c);
  } else if (c < 0x800) {
    buf_push_byte(h, 0xC0 | c >> 6);
    buf_push_byte(h, 0x80 | c & 63);
  } else if (c < 0x10000) {
    buf_push_byte(h, 0xE0 | c >> 12);
    buf_push_byte(h, 0x80 | c >> 6 & 63);
    buf_push_byte(h, 0x80 | c & 63);
  } else {
    buf_push_byte(h, 0xF0 | c >> 18);
    buf_push_byte(h, 0x80 | c >> 12 & 63);
    buf_push_byte(h, 0x80 | c >> 6 & 63);
    buf_push_byte(h, 0x80 | c & 63);
  }
}

// The number of the hexadecimal digit `b`.
function hex_value(b: i32): i32 {
  if (b <= 57) {
    return b - 48;
  }
  return (b | 32) - 87;
}

// The character of the hexadecimal digits at `i`. U+FFFD for 0, for a
// surrogate and for a number above U+10FFFF.
function hex_character(s: string, i: i32): i32 {
  let c = 0;
  let at = i;
  while (at < i + 6 && (bits(s, at) & HEX) != 0) {
    c = c * 16 + hex_value(s[at] as i32);
    at += 1;
  }
  if (c == 0 || c > 0x10FFFF || c >= 0xD800 && c <= 0xDFFF) {
    return 0xFFFD;
  }
  return c;
}

// Add to `h` the character of the escape whose backslash is before `i`,
// and give the position after the escape. `to` is the end of the text. In
// a name, an escape at the end of the text is U+FFFD. In a string, it is
// nothing, and so is an escape of a line end.
function push_escape(s: string, i: i32, to: i32, h: usize, name: boolean): i32 {
  if (i >= to) {
    if (name) {
      push_character(h, 0xFFFD);
    }
    return to;
  }
  if ((bits(s, i) & LINE) != 0) {
    return string_escape(s, i);
  }
  if ((bits(s, i) & HEX) != 0) {
    push_character(h, hex_character(s, i));
    return escape_end(s, i).min(to);
  }
  buf_push_byte(h, s[i] as i32);
  return i + 1;
}

// The position of the first backslash of `s[from:to]`, or `to`.
function slash_at(s: string, from: i32, to: i32): i32 {
  let at = from;
  while (at < to && s[at] != 92u8) {
    at += 1;
  }
  return at;
}

// The text of `s[from:to]` without its escapes. `name` is true for a
// name and false for the text of a string.
function unescaped(s: string, from: i32, to: i32, name: boolean): string {
  if (slash_at(s, from, to) == to) {
    return slice_unchecked(s, from, to).to_owned();
  }
  let h = buf_new(to - from);
  let at = from;
  while (at < to) {
    let end = slash_at(s, at, to);
    buf_push_range(h, s, at, end);
    at = if (end < to) { push_escape(s, end + 1, to, h, name) } else { to };
  }
  let out = buf_take(h);
  buf_free(h);
  return out;
}

// The range of the URL of the token at `i`, as the start in the low
// number and the end in the high number: the text of a string, or the
// text in `url()`. The start is -1 when the token is not a URL.
function link_range(s: string, i: i32): u64 {
  let t = token(s, i);
  if (low(t) == T_STRING) {
    return pair(i + 1, string_end(s, i));
  }
  if (low(t) == T_URL) {
    let from = spaces(s, i + 4);
    return pair(from, url_text_end(s, from, high(t)));
  }
  let quote = spaces(s, high(t));
  if (low(t) != T_FUNCTION || !is_url(s, i, high(t) - 1) || low(token(s, quote)) != T_STRING) {
    return pair(-1, -1);
  }
  return pair(quote + 1, string_end(s, quote));
}

// The end of the text of a URL without quotes in `s[from:to]`: the white
// space before `)` is not text of the URL.
function url_text_end(s: string, from: i32, to: i32): i32 {
  let at = from;
  while (true) {
    at = __scan_set(s, at, URL_STOP);
    if (at >= to || !escapes(s, at)) {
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
  bad: boolean,
  inner: boolean,
}

// The state of a parse that starts at `at`.
function start(at: i32): P {
  return P {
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
  };
}

// The selector is not correct.
function failed(own p: P): P {
  return P { ...p, bad: true };
}

// Add a part to the selector.
function part(own p: P, kind: i32, flags: i32, a: i32, b: i32, c: i32): P {
  return P { ...p, parts: p.parts.append(pair(kind | flags << 8, a)).append(pair(b, c)) };
}

// Add a part whose name is `s[from:to]`. `name` is false for the text
// of a string. The part has the range of a name with no escape.
function named_part(s: string, own p: P, kind: i32, flags: i32, from: i32, to: i32, c: i32, name: boolean): P {
  if (__scan_set(s, from, NAME_STOP) >= to || slash_at(s, from, to) == to) {
    return part(p, kind, flags, from, to, c);
  }
  let index = p.names.len();
  let text = unescaped(s, from, to, name);
  p = P { ...p, names: p.names.append(text) };
  return part(p, kind, flags | NAMED, index, 0, c);
}

// The specificity of a selector with these counts, as one number.
function packed(ids: i32, classes: i32, types: i32): i32 {
  return ids.min(1023) << 20 | classes.min(1023) << 10 | types.min(1023);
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
  if (!starts_ident(s, i)) {
    return if (byte(s, i) == 42) { pair(2, i + 1) } else { pair(0, i) };
  }
  let t = token(s, i);
  return if (low(t) == T_IDENT) { pair(1, high(t)) } else { pair(0, i) };
}

// The namespace of the prefix `s[from:to]`. The last declaration of a
// prefix is the declaration that counts.
function prefix_space(s: string, prefixes: string[], from: i32, to: i32): i32 {
  let name = unescaped(s, from, to, true);
  let k = prefixes.len() - 1;
  while (k >= 0) {
    if (prefixes[k] == name) {
      return k;
    }
    k -= 1;
  }
  return NS_BAD;
}

// The name at `i`.
function qname(s: string, prefixes: string[], i: i32): QName {
  let first = name_piece(s, i);
  let bar = high(first);
  if (byte(s, bar) != 124 || byte(s, bar + 1) == 61) {
    let from = if (low(first) == 2) { -1 } else { i };
    return QName { space: NS_DEFAULT, from: from, to: bar, end: if (low(first) == 0) { -1 } else { bar } };
  }
  let second = name_piece(s, bar + 1);
  if (low(second) == 0) {
    return QName { space: NS_BAD, from: -1, to: -1, end: bar + 1 };
  }
  let space = if (low(first) == 0) { NS_NONE } else if (low(first) == 2) { NS_ANY } else { prefix_space(s, prefixes, i, bar) };
  return QName { space: space, from: if (low(second) == 2) { -1 } else { bar + 1 }, to: high(second), end: high(second) };
}

// Read the type selector or `*` at `i`. A compound selector without them
// is for the default namespace, but not in `:not()`.
function type_part(s: string, own p: P, i: i32): P {
  let q = qname(s, p.prefixes, i);
  let fallback = p.fallback;
  if (q.end < 0) {
    if (fallback >= 0 && !p.inner) {
      p = part(p, E_SPACE, 0, 0, 0, fallback);
    }
    return P { ...p, at: i };
  }
  if (q.space == NS_BAD) {
    return failed(p);
  }
  let space = if (q.space != NS_DEFAULT) { q.space } else if (fallback >= 0) { fallback } else { NS_ANY };
  if (q.from >= 0) {
    return named_part(s, P { ...p, at: q.end, types: p.types + 1, pieces: 1 }, E_TYPE, 0, q.from, q.to, space, true);
  }
  if (space != NS_ANY) {
    p = part(p, E_SPACE, 0, 0, 0, space);
  }
  return P { ...p, at: q.end, pieces: 1 };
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
  if (b == 61) {
    return pair(A_EQUAL, i + 1);
  }
  if (b < 0 || byte(s, i + 1) != 61) {
    return pair(A_EXISTS, i);
  }
  let op = OPERATORS[b] as i32;
  return pair(op, if (op == A_EXISTS) { i } else { i + 2 });
}

// The flag `i` or `s` of an attribute selector at `at`: `pair(flags, end)`.
// `end` is `at` when no flag is there.
function attribute_flag(s: string, at: i32): u64 {
  let t = token(s, at);
  if (low(t) != T_IDENT) {
    return pair(0, at);
  }
  if (word_is(s, at, high(t), "i")) {
    return pair(CASELESS, skip(s, high(t)));
  }
  return pair(0, if (word_is(s, at, high(t), "s")) { skip(s, high(t)) } else { at });
}

// Read the value of an attribute selector at `i`, its flag, and `]`.
function attribute_value(s: string, own p: P, i: i32): P {
  let t = token(s, i);
  if (low(t) != T_IDENT && low(t) != T_STRING) {
    return failed(p);
  }
  let quoted = low(t) == T_STRING;
  let from = if (quoted) { i + 1 } else { i };
  let to = if (quoted) { string_end(s, i) } else { high(t) };
  let flag = attribute_flag(s, skip(s, high(t)));
  if (byte(s, high(flag)) != 93) {
    return failed(p);
  }
  return named_part(s, P { ...p, at: high(flag) + 1 }, E_VALUE, low(flag), from, to, 0, !quoted);
}

// Read the attribute selector whose `[` is before `i`.
function attribute(s: string, own p: P, i: i32): P {
  let q = qname(s, p.prefixes, skip(s, i));
  if (q.end < 0 || q.space == NS_BAD || q.from < 0) {
    return failed(p);
  }
  let space = if (q.space == NS_DEFAULT) { NS_NONE } else { q.space };
  let at = skip(s, q.end);
  let op = operator_at(s, at);
  p = P { ...p, classes: p.classes + 1 };
  if (low(op) != A_EXISTS) {
    return attribute_value(s, named_part(s, p, E_ATTRIBUTE, low(op), q.from, q.to, space, true), skip(s, high(op)));
  }
  if (byte(s, at) != 93) {
    return failed(p);
  }
  return named_part(s, P { ...p, at: at + 1 }, E_ATTRIBUTE, A_EXISTS, q.from, q.to, space, true);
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
  if (slash_at(s, from, to) < to) {
    let Some(k) = words.index_of(unescaped(s, from, to, true).to_ascii_lower()) else {
      return 0;
    };
    return k + 1;
  }
  for k in 0..words.len() {
    if (to - from == words[k].len() && word_is(s, from, to, words[k])) {
      return k + 1;
    }
  }
  return 0;
}

// The numbers of `an+b`.
struct Nth { ok: boolean, a: i32, b: i32 }

// The number of the digits `s[from:to]`: 1 for no digits, and 2 to the
// power 30 at the most.
function count_of(s: string, from: i32, to: i32): i32 {
  if (to == from) {
    return 1;
  }
  let n = 0i64;
  for k in from..to {
    n = (n * 10i64 + (s[k] as i64 - 48i64)).min(1073741824i64);
  }
  return n as i32;
}

// The `+b` of `an+b` at `i`, for the number `a`. `to` is the end of the
// argument.
function nth_step(s: string, a: i32, i: i32, to: i32): Nth {
  let at = high(gap(s, i));
  if (at == to) {
    return Nth { ok: true, a: a, b: 0 };
  }
  let sign = byte(s, at);
  let start = high(gap(s, at + 1));
  let end = digits(s, start);
  let ok = (sign == 43 || sign == 45) && end > start && high(gap(s, end)) == to;
  let b = count_of(s, start, end);
  return Nth { ok: ok, a: a, b: if (sign == 45) { -b } else { b } };
}

// The numbers of the argument `s[from:to]` of `:nth-child()`.
function nth(s: string, from: i32, to: i32): Nth {
  let i = high(gap(s, from));
  let t = token(s, i);
  let odd = low(t) == T_IDENT && word_is(s, i, high(t), "odd");
  if (odd || low(t) == T_IDENT && word_is(s, i, high(t), "even")) {
    return Nth { ok: high(gap(s, high(t))) == to, a: 2, b: if (odd) { 1 } else { 0 } };
  }
  return nth_numbers(s, i, to);
}

// The numbers of `an+b` or `b` at `s[i:to]`.
function nth_numbers(s: string, i: i32, to: i32): Nth {
  let first = byte(s, i);
  let sign = if (first == 45) { -1 } else { 1 };
  let start = if (first == 43 || first == 45) { i + 1 } else { i };
  let end = digits(s, start);
  if ((byte(s, end) | 32) == 110) {
    return nth_step(s, sign * count_of(s, start, end), end + 1, to);
  }
  return Nth { ok: end > start && high(gap(s, end)) == to, a: 0, b: sign * count_of(s, start, end) };
}

// Read the argument `s[open:close]` of `:lang()`.
function lang(s: string, own p: P, open: i32, close: i32): P {
  let at = skip(s, open);
  let t = token(s, at);
  if (low(t) != T_IDENT || skip(s, high(t)) != close) {
    return failed(p);
  }
  return named_part(s, P { ...p, classes: p.classes + 1, at: close + 1 }, E_LANG, 0, at, high(t), 0, true);
}

// End the argument of `:not()` whose part is at `head`. `best` is the
// specificity of the most specific compound selector of the argument.
function negated(own p: P, head: i32, best: i32, close: i32): P {
  let size = p.parts.len() - head - PART;
  return P {
    ...p,
    parts: p.parts.with(head, pair(E_NOT, size)),
    ids: p.ids + (best >> 20),
    classes: p.classes + (best >> 10 & 1023),
    types: p.types + (best & 1023),
    inner: false,
    at: close + 1,
  };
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
  while (true) {
    p = compound(s, P { ...p, ids: 0, classes: 0, types: 0 }, skip(s, at));
    let next = skip(s, p.at);
    if (p.bad || next != close && byte(s, next) != 44) {
      return failed(p);
    }
    best = best.max(packed(p.ids, p.classes, p.types));
    if (next == close) {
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
  if (word_is(s, from, open - 1, "not")) {
    return if (p.inner) { failed(p) } else { negation(s, p, open, close) };
  }
  if (word_is(s, from, open - 1, "lang")) {
    return lang(s, p, open, close);
  }
  let which = word_index(s, from, open - 1, NTH_CLASSES);
  let n = nth(s, open, close);
  if (which == 0 || !n.ok) {
    return failed(p);
  }
  return part(P { ...p, classes: p.classes + 1, at: close + 1 }, E_NTH, which - 1, n.a, n.b, 0);
}

// Read the pseudo-class or the pseudo-element whose first colon is
// before `i`.
function pseudo(s: string, own p: P, i: i32): P {
  let two = byte(s, i) == 58;
  let at = if (two) { i + 1 } else { i };
  let t = token(s, at);
  if (low(t) == T_FUNCTION && !two) {
    return functional(s, p, at, high(t));
  }
  if (low(t) != T_IDENT) {
    return failed(p);
  }
  let element = word_index(s, at, high(t), PSEUDO_ELEMENTS);
  if (element != 0) {
    return if (p.inner) { failed(p) } else { P { ...p, pseudo: element, types: p.types + 1, at: high(t) } };
  }
  let which = word_index(s, at, high(t), PSEUDO_CLASSES);
  if (two || which == 0) {
    return failed(p);
  }
  return part(P { ...p, classes: p.classes + 1, at: high(t) }, E_PSEUDO, PSEUDO_CODES[which - 1], 0, 0, 0);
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
  if (k == T_DELIM) {
    let name = if (s[at] == 46u8) { token(s, at + 1) } else { t };
    if (low(name) != T_IDENT) {
      return p;
    }
    t = name;
  } else if (k != T_HASH && k != T_OPEN_SQUARE && k != T_COLON) {
    return p;
  }
  if (p.pseudo != 0 || k == T_HASH && !starts_ident(s, at + 1)) {
    return failed(p);
  }
  return known_piece(s, P { ...p, pieces: p.pieces + 1 }, at, k, high(t));
}

// Read the piece at `at`. Its first token has the kind `k`. `end` is the
// end of that token, or the end of the name of a class.
function known_piece(s: string, own p: P, at: i32, k: i32, end: i32): P {
  if (k == T_HASH) {
    return named_part(s, P { ...p, ids: p.ids + 1, at: end }, E_ID, 0, at + 1, end, 0, true);
  }
  if (k == T_DELIM) {
    return named_part(s, P { ...p, classes: p.classes + 1, at: end }, E_CLASS, 0, at + 1, end, 0, true);
  }
  return if (k == T_COLON) { pseudo(s, p, at + 1) } else { attribute(s, p, at + 1) };
}

// Read the compound selector at `i`.
function compound(s: string, own p: P, i: i32): P {
  p = type_part(s, P { ...p, pieces: 0 }, i);
  while (!p.bad) {
    let before = p.pieces;
    let at = p.at;
    p = piece(s, p, at);
    if (p.pieces == before) {
      return if (before == 0) { failed(p) } else { p };
    }
  }
  return p;
}

// The combinator that starts with the byte `b`. `spaced` is 1 when white
// space is before the byte. 0 for no combinator.
function combinator(b: i32, spaced: i32): i32 {
  if (b == 62) {
    return C_CHILD;
  }
  if (b == 43) {
    return C_NEXT;
  }
  return if (b == 126) { C_LATER } else if (spaced != 0) { C_DESCENDANT } else { 0 };
}

// Add a word to the tape of the selectors.
function put(own p: P, w: u64): P {
  return P { ...p, sels: p.sels.append(w) };
}

// Write the selector of `parts` to the tape. `s[from:end]` is its text.
function emit(own p: P, from: i32, end: i32): P {
  let head = p.sels.len();
  let tail = pair(p.pseudo, p.cuts.len() / 2);
  p = put(put(put(p, 0u64), pair(from, end)), tail);
  let k = p.cuts.len() - 2;
  while (k >= 0) {
    let last = if (k + 2 < p.cuts.len()) { p.cuts[k + 2] } else { p.parts.len() };
    let i = p.cuts[k];
    while (i < last) {
      let w = p.parts[i];
      p = put(p, w);
      i += 1;
    }
    if (k > 0) {
      let how = pair(E_COMBINATOR | p.cuts[k + 1] << 8, 0);
      p = put(put(p, how), 0u64);
    }
    k -= 2;
  }
  let first = pair(packed(p.ids, p.classes, p.types), p.sels.len());
  return P { ...p, sels: p.sels.with(head, first), heads: p.heads.append(head) };
}

// Read the selector at `i`, and add it to the tape. `p.at` is then the
// position of the token after the selector.
function complex(s: string, own p: P, i: i32): P {
  let from = skip(s, i);
  let at = from;
  let how = 0;
  p = P { ...p, parts: p.parts.truncate(0), cuts: p.cuts.truncate(0), ids: 0, classes: 0, types: 0, pseudo: 0, inner: false };
  while (true) {
    if (p.pseudo != 0 || p.cuts.len() >= 2 * COMPOUNDS) {
      return failed(p);
    }
    p = compound(s, P { ...p, cuts: p.cuts.append(p.parts.len()).append(how) }, at);
    let end = p.at;
    let g = gap(s, end);
    let b = byte(s, high(g));
    if (p.bad) {
      return p;
    }
    if (b == 44 || b == 123 || b < 0) {
      return emit(P { ...p, at: high(g) }, from, end);
    }
    how = combinator(b, low(g));
    if (how == 0) {
      return failed(p);
    }
    at = if (how == C_DESCENDANT) { high(g) } else { skip(s, high(g) + 1) };
  }
}

// Read the list of selectors at `from`.
function selectors(s: string, own p: P, from: i32): P {
  let at = from;
  while (true) {
    p = complex(s, p, at);
    if (p.bad || byte(s, p.at) != 44) {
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
struct V { at: i32, last: i32, bang: i32, before: i32, since: i32, bad: boolean }

// The state after the token `t` at `v.at`.
function value_token(s: string, v: V, t: u64): V {
  let k = low(t);
  let end = past(s, t);
  if (k == T_SPACE || k == T_COMMENT) {
    return V { ...v, at: end };
  }
  let bad = v.bad || k == T_BAD_STRING || k == T_BAD_URL;
  if (k == T_DELIM && s[v.at] == 33u8) {
    return V { at: end, last: end, bang: v.at, before: v.last, since: 0, bad: bad };
  }
  return V { ...v, at: end, last: end, since: v.since + 1, bad: bad };
}

// Scan the value at `i` to the token that ends the declaration. `stops`
// is the set of the kinds of such tokens.
function value_scan(s: string, i: i32, stops: i32): V {
  let v = V { at: i, last: i, bang: -1, before: i, since: 0, bad: false };
  while (true) {
    let t = token(s, v.at);
    if (low(t) == T_EOF || (stops >> low(t) & 1) != 0) {
      return v;
    }
    v = value_token(s, v, t);
  }
}

// Does the value end with `!important`?
function is_important(s: string, v: V): boolean {
  if (v.bang < 0 || v.since != 1) {
    return false;
  }
  let at = skip(s, v.bang + 1);
  let t = token(s, at);
  return low(t) == T_IDENT && word_is(s, at, high(t), "important");
}

// Read the declaration whose name is `s[from:to]`. `p.at` is then the
// position of the token that ends the declaration.
function declaration(s: string, own p: P, from: i32, to: i32, stops: i32): P {
  let colon = skip(s, to);
  if (byte(s, colon) != 58) {
    return P { ...p, at: stop_at(s, colon, stops) };
  }
  let start = skip(s, colon + 1);
  let v = value_scan(s, start, stops);
  if (v.bad) {
    return P { ...p, at: v.at };
  }
  let important = is_important(s, v);
  let end = if (important) { v.before } else { v.last };
  let flags = if (important) { IMPORTANT } else { 0 };
  return P { ...p, at: v.at, decls: p.decls.append(pair(from, to)).append(pair(start, end)).append(pair(flags, 0)) };
}

// The position after the tokens at `at` that are not a declaration. `t`
// is the first of them.
function junk_end(s: string, at: i32, t: u64, stops: i32): i32 {
  if (low(t) == T_SEMICOLON) {
    return high(t);
  }
  if (low(t) != T_AT) {
    return stop_at(s, at, stops);
  }
  let stop = stop_at(s, high(t), stops | AT_CURLY);
  return if (byte(s, stop) == 123) { block_end(s, stop + 1, T_CLOSE_CURLY) } else { stop };
}

// Read the declarations from `i`. With `AT_CLOSE` in `stops`, they end
// at the `}` of their block, and `p.at` is then the position after it.
function declarations(s: string, own p: P, i: i32, stops: i32): P {
  let at = i;
  while (true) {
    at = skip(s, at);
    let t = token(s, at);
    let k = low(t);
    if (k == T_EOF || k == T_CLOSE_CURLY && (stops & AT_CLOSE) != 0) {
      return P { ...p, at: high(t) };
    }
    if (k == T_IDENT) {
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
  return P { ...p, rules: p.rules.append(pair(kind, after)).append(prelude).append(body).append(tail) };
}

// The position after the qualified rule at `from` that is not correct:
// the end of its block, or the `}` that ends the group that the rule is
// in when `nested` is true.
function rule_end(s: string, from: i32, nested: boolean): i32 {
  let brace = stop_at(s, from, if (nested) { AT_CURLY | AT_CLOSE } else { AT_CURLY });
  return if (byte(s, brace) == 123) { block_end(s, brace + 1, T_CLOSE_CURLY) } else { brace };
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
  if (p.bad || byte(s, brace) != 123) {
    p = P { ...p, bad: false, heads: p.heads.truncate(first), sels: p.sels.truncate(words), names: p.names.truncate(names) };
    return P { ...p, at: rule_end(s, from, p.open.len() > 0) };
  }
  let d0 = p.decls.len() / DECLARATION;
  p = declarations(s, p, brace + 1, AT_SEMICOLON | AT_CLOSE);
  let d1 = p.decls.len() / DECLARATION;
  let last = p.heads.len();
  return rule(P { ...p, phase: 2 }, R_STYLE, pair(from, brace), pair(d0, d1), pair(first, last));
}

// Read the at-rule with a block. `prelude` is the range of its prelude,
// and the `{` is at the end of the range.
function block_rule(s: string, own p: P, kind: i32, prelude: u64, name: u64): P {
  let open = high(prelude) + 1;
  if (kind == R_MEDIA || kind == R_SUPPORTS) {
    let index = p.rules.len() / RULE;
    p = rule(P { ...p, phase: 2, at: open }, kind, prelude, 0u64, name);
    return P { ...p, open: p.open.append(index) };
  }
  if (kind != R_FONT_FACE && kind != R_PAGE) {
    return rule(P { ...p, at: block_end(s, open, T_CLOSE_CURLY) }, R_OTHER, prelude, 0u64, name);
  }
  let d0 = p.decls.len() / DECLARATION;
  p = declarations(s, p, open, AT_SEMICOLON | AT_CLOSE);
  let d1 = p.decls.len() / DECLARATION;
  return rule(P { ...p, phase: 2 }, kind, prelude, pair(d0, d1), name);
}

// Read the prelude of an `@namespace` rule: a prefix or nothing, and
// then the name of the namespace.
function space_rule(s: string, own p: P, prelude: u64, name: u64): P {
  let from = low(prelude);
  let t = token(s, from);
  let named = low(t) == T_IDENT;
  let at = if (named) { skip(s, high(t)) } else { from };
  let link = link_range(s, at);
  if (low(link) < 0 || skip(s, past(s, token(s, at))) != high(prelude)) {
    return p;
  }
  let prefix = if (named) { unescaped(s, from, high(t), true) } else { "" };
  let fallback = if (named) { p.fallback } else { p.uris.len() };
  let uri = unescaped(s, low(link), high(link), false);
  return rule(P { ...p, phase: 1, fallback: fallback, prefixes: p.prefixes.append(prefix), uris: p.uris.append(uri) }, R_NAMESPACE, prelude, 0u64, name);
}

// Read the at-rule without a block, whose prelude is `prelude`.
function statement(s: string, own p: P, kind: i32, prelude: u64, name: u64): P {
  let top = p.open.len() == 0;
  if (kind == R_IMPORT && top && p.phase == 0 && low(link_range(s, low(prelude))) >= 0) {
    return rule(p, R_IMPORT, prelude, 0u64, name);
  }
  if (kind == R_NAMESPACE && top && p.phase <= 1) {
    return space_rule(s, p, prelude, name);
  }
  return p;
}

// Read the at-rule at `p.at`. `name_to` is the end of its name.
function at_rule(s: string, own p: P, name_to: i32): P {
  let name = pair(p.at + 1, name_to);
  let from = skip(s, name_to);
  let stops = if (p.open.len() > 0) { AT_SEMICOLON | AT_CURLY | AT_CLOSE } else { AT_SEMICOLON | AT_CURLY };
  let stop = stop_at(s, from, stops);
  let index = word_index(s, p.at + 1, name_to, AT_RULES);
  let kind = if (index == 0) { R_OTHER } else { index };
  if (byte(s, stop) == 123) {
    return block_rule(s, p, kind, pair(from, stop), name);
  }
  let end = if (byte(s, stop) == 59) { stop + 1 } else { stop };
  return statement(s, P { ...p, at: end }, kind, pair(from, stop), name);
}

// End the block of the last open rule at the position `at`.
function close_group(own p: P, at: i32): P {
  let last = p.open.len() - 1;
  let word = p.open[last] * RULE;
  let after = p.rules.len() / RULE;
  return P { ...p, at: at, open: p.open.truncate(last), rules: p.rules.with(word, pair(low(p.rules[word]), after)) };
}

// Read the rule that starts with the token `t` at `p.at`.
function rule_at(s: string, own p: P, t: u64): P {
  let k = low(t);
  let nested = p.open.len() > 0;
  if (k == T_CLOSE_CURLY && nested) {
    return close_group(p, high(t));
  }
  if ((k == T_CDO || k == T_CDC) && !nested) {
    return P { ...p, at: high(t) };
  }
  return if (k == T_AT) { at_rule(s, p, high(t)) } else { style_rule(s, p) };
}

// Read the rules of `s` from `p.at`.
function read(s: string, own p: P): P {
  while (true) {
    let at = skip(s, p.at);
    let t = token(s, at);
    if (low(t) == T_EOF) {
      while (p.open.len() > 0) {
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
pub struct Declaration { name: string, value: string, important: boolean }

// The style sheet of the text `text`.
pub function parse(text: string): Stylesheet {
  let mark = byte(text, 0) == 0xEF && byte(text, 1) == 0xBB && byte(text, 2) == 0xBF;
  let p = read(text, start(if (mark) { 3 } else { 0 }));
  return Stylesheet { text: text, rules: p.rules, decls: p.decls, sels: p.sels, heads: p.heads, names: p.names, uris: p.uris };
}

// The name of a property: `s[from:to]` in lower case, or as it is for a
// custom property.
function property(s: string, from: i32, to: i32): string {
  let name = unescaped(s, from, to, true);
  return if (starts(name, 0, "--")) { name } else { name.to_ascii_lower() };
}

// The declarations `from` to `to` of the tape `decls`.
function listed(s: string, decls: u64[], from: i32, to: i32): Declaration[] {
  let out: Declaration[] = [];
  for k in from..to {
    let w = k * DECLARATION;
    let value = slice_unchecked(s, low(decls[w + 1]), high(decls[w + 1])).to_owned();
    out = out.append(Declaration { name: property(s, low(decls[w]), high(decls[w])), value: value, important: (low(decls[w + 2]) & IMPORTANT) != 0 });
  }
  return out;
}

// The declarations of the text `text`, which is the value of a `style`
// attribute.
pub function parse_declarations(text: string): Declaration[] {
  let p = declarations(text, start(0), 0, AT_SEMICOLON);
  return listed(text, p.decls, 0, p.decls.len() / DECLARATION);
}

// The word `k` of the rule `r`, or 0 for a number that is not a rule.
function (s: Stylesheet) rule_word(r: i32, k: i32): u64 {
  if (r < 0 || r >= s.rules.len() / RULE) {
    return 0u64;
  }
  return s.rules[r * RULE + k];
}

// The rule after the rule `r` and the rules in its block.
function (s: Stylesheet) after(r: i32): i32 {
  return high(s.rule_word(r, 0)).max(r + 1);
}

// The rules from `from` to `end` that are not in the block of one of
// them.
function (s: Stylesheet) level(from: i32, end: i32): i32[] {
  let out: i32[] = [];
  let r = from;
  while (r < end) {
    out = out.append(r);
    r = s.after(r);
  }
  return out;
}

// The rules at the top of the style sheet, in its order.
pub function (s: Stylesheet) rules(): i32[] {
  return s.level(0, s.rules.len() / RULE);
}

// The rules in the block of the `@media` or `@supports` rule `r`.
pub function (s: Stylesheet) rules_in(r: i32): i32[] {
  return s.level(r + 1, high(s.rule_word(r, 0)));
}

// The kind of the rule `r`.
pub function (s: Stylesheet) kind(r: i32): RuleKind {
  let k = if (r < 0 || r >= s.rules.len() / RULE) { R_OTHER } else { low(s.rules[r * RULE]) };
  if (k == R_STYLE) {
    return Style;
  }
  if (k == R_MEDIA) {
    return Media;
  }
  if (k == R_SUPPORTS) {
    return Supports;
  }
  if (k == R_FONT_FACE) {
    return FontFace;
  }
  if (k == R_PAGE) {
    return Page;
  }
  if (k == R_IMPORT) {
    return Import;
  }
  return if (k == R_NAMESPACE) { Namespace } else { Other };
}

// Is the rule `r` an at-rule?
function (s: Stylesheet) is_at(r: i32): boolean {
  return low(s.rule_word(r, 0)) != R_STYLE;
}

// The name of the at-rule `r` in lower case, without the `@`. "" for a
// style rule.
pub function (s: Stylesheet) name(r: i32): string {
  if (!s.is_at(r)) {
    return "";
  }
  let w = s.rule_word(r, 3);
  return unescaped(s.text, low(w), high(w), true).to_ascii_lower();
}

// The text before the block of the rule `r`: the selectors of a style
// rule, or the text after the name of an at-rule.
pub function (s: Stylesheet) prelude(r: i32): string {
  let w = s.rule_word(r, 1);
  return slice_unchecked(s.text, low(w), last_end(s.text, low(w), high(w))).to_owned();
}

// The URL of the `@import` rule `r`, or the name of the namespace of the
// `@namespace` rule `r`. "" for a different rule.
pub function (s: Stylesheet) url(r: i32): string {
  let k = low(s.rule_word(r, 0));
  if (k != R_IMPORT && k != R_NAMESPACE) {
    return "";
  }
  let from = low(s.rule_word(r, 1));
  let t = token(s.text, from);
  let link = link_range(s.text, if (low(t) == T_IDENT) { skip(s.text, high(t)) } else { from });
  return unescaped(s.text, low(link), high(link), false);
}

// The declarations of the rule `r`, in the order of the style sheet.
pub function (s: Stylesheet) declarations(r: i32): Declaration[] {
  let w = s.rule_word(r, 2);
  return listed(s.text, s.decls, low(w), high(w));
}

// The selectors of the style rule `r`.
pub function (s: Stylesheet) selectors(r: i32): i32[] {
  let out: i32[] = [];
  if (s.is_at(r)) {
    return out;
  }
  let w = s.rule_word(r, 3);
  for sel in low(w)..high(w) {
    out = out.append(sel);
  }
  return out;
}

// The word `k` of the head of the selector `sel`, or 0 for a number that
// is not a selector.
function (s: Stylesheet) head_word(sel: i32, k: i32): u64 {
  if (sel < 0 || sel >= s.heads.len()) {
    return 0u64;
  }
  return s.sels[s.heads[sel] + k];
}

// The text of the selector `sel`.
pub function (s: Stylesheet) selector_text(sel: i32): string {
  let w = s.head_word(sel, 1);
  return slice_unchecked(s.text, low(w), high(w)).to_owned();
}

// The specificity of the selector `sel` as one number: the count of the
// ID selectors times 1048576, plus the count of the class selectors, the
// attribute selectors and the pseudo-classes times 1024, plus the count
// of the type selectors and the pseudo-elements. Each count is 1023 at
// the most.
pub function (s: Stylesheet) specificity(sel: i32): i32 {
  return low(s.head_word(sel, 0));
}

// The pseudo-element of the selector `sel`, for example `before`. "" for
// a selector without one.
pub function (s: Stylesheet) pseudo_element(sel: i32): string {
  let which = low(s.head_word(sel, 2));
  return if (which <= 0 || which > PSEUDO_ELEMENTS.len()) { "" } else { PSEUDO_ELEMENTS[which - 1] };
}
```

### The tree of an element

A match looks at the element, at its attributes, at the elements before it, and at the elements above it.

```fern
<<the tree of an element>>=
// A document and the path to an element: the elements from the element
// of the document down to the element.
struct Tree { d: xml.Document, path: i32[] }

// The parent of the element at the depth `depth` of the path.
function parent_of(t: Tree, depth: i32): i32 {
  return if (depth <= 0) { t.d.top() } else { t.path[depth - 1] };
}

// The end of the word of `value` at `i`.
function word_end(value: string, i: i32): i32 {
  let at = i;
  while (at < value.len() && (bits(value, at) & SPACE) == 0) {
    at += 1;
  }
  return at;
}

// Is `word` one of the words of `value`, which white space separates?
function has_word(value: string, word: string): boolean {
  let at = 0;
  while (at < value.len()) {
    let from = spaces(value, at);
    at = word_end(value, from);
    if (at > from && at - from == word.len() && slice_unchecked(value, from, at) == word) {
      return true;
    }
  }
  return false;
}

// Does `v` start with `w` and then `-`, or is it `w`?
function dashed(v: string, w: string): boolean {
  return v == w || v.len() > w.len() && starts(v, 0, w) && v[w.len()] == 45u8;
}

// Does the value `v` of an attribute have the text `w` in the way of the
// operator `op`?
function compares(op: i32, v: string, w: string): boolean {
  if (op == A_EQUAL) {
    return v == w;
  }
  if (op == A_WORD || op == A_DASH) {
    return if (op == A_WORD) { has_word(v, w) } else { dashed(v, w) };
  }
  if (w == "" || v.len() < w.len()) {
    return false;
  }
  if (op == A_PREFIX) {
    return starts(v, 0, w);
  }
  return if (op == A_SUFFIX) { starts(v, v.len() - w.len(), w) } else { v.contains(w) };
}

// Do the elements `a` and `b` have the same name?
function same_name(d: xml.Document, a: i32, b: i32): boolean {
  return d.local(a) == d.local(b) && d.namespace(a) == d.namespace(b);
}

// Does the child `child` count for the place of `node`?
function counts(d: xml.Document, child: i32, node: i32, typed: boolean): boolean {
  if (child == node || !d.is_element(child)) {
    return child == node;
  }
  return !typed || same_name(d, child, node);
}

// The place of the element `node` in the element children of `parent`,
// from 1. With `typed`, only the children with the name of `node` count.
// With `last`, the count starts at the last child. 0 when `node` is not a
// child of `parent`.
function ordinal(d: xml.Document, parent: i32, node: i32, typed: boolean, last: boolean): i32 {
  let count = 0;
  let place = 0;
  let at = d.first(parent);
  while (true) {
    let Some(child) = at else {
      return if (place == 0) { 0 } else if (last) { count - place + 1 } else { place };
    };
    if (counts(d, child, node, typed)) {
      count += 1;
      place = if (child == node) { count } else { place };
    }
    if (child == node && !last) {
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
  while (true) {
    let Some(child) = at else {
      return out;
    };
    if (child == node) {
      return out;
    }
    if (d.is_element(child)) {
      out = out.append(child);
    }
    at = d.next(parent, child);
  }
}

// Does the element `node` have no element and no text in it?
function is_empty(d: xml.Document, node: i32): boolean {
  let at = d.first(node);
  while (true) {
    let Some(child) = at else {
      return true;
    };
    if (d.is_element(child) || d.value(child) != "" && !is_remark(d, child)) {
      return false;
    }
    at = d.next(node, child);
  }
}

// Is the node `n` a comment or a processing instruction?
function is_remark(d: xml.Document, n: i32): boolean {
  match (d.kind(n)) {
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
function is_link(d: xml.Document, node: i32): boolean {
  if (!d.has_local(node, "a") && !d.has_local(node, "area") && !d.has_local(node, "link")) {
    return false;
  }
  if let Some(_) = d.attribute(node, "href") {
    return true;
  }
  return false;
}

// The language that the element `node` gives, in lower case.
function lang_of(d: xml.Document, node: i32): Option[string] {
  if let Some(v) = d.attribute(node, "xml:lang") {
    return Some(v.to_ascii_lower());
  }
  if let Some(v) = d.attribute(node, "lang") {
    return Some(v.to_ascii_lower());
  }
  return None;
}

// Is `an+b` the number `place` for an `n` that is not negative?
function nth_holds(a: i32, b: i32, place: i32): boolean {
  let rest = place as i64 - b as i64;
  if (a == 0 || place == 0) {
    return place != 0 && rest == 0i64;
  }
  return rest % (a as i64) == 0i64 && rest / (a as i64) >= 0i64;
}
```

### Matching

`chain` reads the parts of a selector from the element. It gives one of four results, as the selector matchers of the browsers do. `FAILS` tells that a different element can match the same parts. `FAILS_SIBLINGS` tells that no sibling can match them, and `FAILS_ALL` tells that no element can. Thus a selector with many combinators does not make the match try each set of elements.

```fern
<<matching>>=
const MATCHES: i32 = 0;

const FAILS: i32 = 1;

const FAILS_SIBLINGS: i32 = 2;

const FAILS_ALL: i32 = 3;

// The name of the part at `i`.
function (s: Stylesheet) word(i: i32): str {
  let w = s.sels[i];
  if ((low(w) >> 8 & NAMED) != 0) {
    return s.names[high(w)];
  }
  return slice_unchecked(s.text, high(w), low(s.sels[i + 1]));
}

// Does the element `node` have the name and the namespace of the type
// part at `i`?
function (s: Stylesheet) typed(i: i32, d: xml.Document, node: i32): boolean {
  let space = high(s.sels[i + 1]);
  let any = (low(s.sels[i]) & 255) == E_SPACE;
  if (space == NS_ANY) {
    return any || d.has_local(node, s.word(i));
  }
  let uri = if (space >= 0) { s.uris[space] } else { "" };
  return if (any) { d.namespace(node) == uri } else { d.named_in(node, uri, s.word(i)) };
}

// The value of the attribute of the element `node` that the part at `i`
// names.
function (s: Stylesheet) attribute_of(i: i32, d: xml.Document, node: i32): Option[string] {
  let space = high(s.sels[i + 1]);
  if (space == NS_NONE) {
    return d.attribute(node, s.word(i));
  }
  if (space >= 0) {
    return d.attribute_in(node, s.uris[space], s.word(i));
  }
  for a in d.attributes(node) {
    if (a.local == s.word(i)) {
      return Some(a.value);
    }
  }
  return None;
}

// The count of the words of the attribute selector at `i` when the
// element `node` has the attribute, or 0.
function (s: Stylesheet) attributed(i: i32, d: xml.Document, node: i32): i32 {
  let op = low(s.sels[i]) >> 8 & 15;
  let Some(v) = s.attribute_of(i, d, node) else {
    return 0;
  };
  if (op == A_EXISTS) {
    return PART;
  }
  let want = s.word(i + PART);
  let caseless = (low(s.sels[i + PART]) >> 8 & CASELESS) != 0;
  let ok = if (caseless) { compares(op, v.to_ascii_lower(), want.to_ascii_lower()) } else { compares(op, v, want) };
  return if (ok) { 2 * PART } else { 0 };
}

// Does the element `node` have the ID or the class of the part at `i`?
function (s: Stylesheet) marked(i: i32, d: xml.Document, node: i32): boolean {
  let by_class = (low(s.sels[i]) & 255) == E_CLASS;
  let Some(v) = d.attribute(node, if (by_class) { "class" } else { "id" }) else {
    return false;
  };
  return if (by_class) { has_word(v, s.word(i)) } else { v == s.word(i) };
}

// Is the element `node` at the depth `depth` in the state of the
// pseudo-class `which`?
function structural(which: i32, t: Tree, depth: i32, node: i32): boolean {
  if (which >= P_EMPTY) {
    if (which == P_ROOT) {
      return depth == 0;
    }
    return if (which == P_EMPTY) { is_empty(t.d, node) } else { which == P_LINK && is_link(t.d, node) };
  }
  let typed = which >= P_FIRST_OF_TYPE;
  let side = if (typed) { which - 3 } else { which };
  let parent = parent_of(t, depth);
  let first = side == P_LAST_CHILD || ordinal(t.d, parent, node, typed, false) == 1;
  return first && (side == P_FIRST_CHILD || ordinal(t.d, parent, node, typed, true) == 1);
}

// Does the element `node`, or the nearest element above it with a
// language, have the language of the part at `i`?
function (s: Stylesheet) speaks(i: i32, t: Tree, depth: i32, node: i32): boolean {
  let want = s.word(i).to_ascii_lower();
  let at = node;
  let k = depth;
  while (true) {
    if let Some(v) = lang_of(t.d, at) {
      return dashed(v, want);
    }
    if (k <= 0) {
      return false;
    }
    k -= 1;
    at = t.path[k];
  }
}

// The count of the words of the part at `i`.
function (s: Stylesheet) part_size(i: i32): i32 {
  let w = low(s.sels[i]);
  return if ((w & 255) == E_ATTRIBUTE && (w >> 8 & 15) != A_EXISTS) { 2 * PART } else { PART };
}

// The count of the words of the `:not()` at `i` when the element `node`
// matches no compound selector of its argument, or 0.
function (s: Stylesheet) refuses(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let end = i + PART + high(s.sels[i]);
  let at = i + PART;
  let every = true;
  while (at < end) {
    let bar = (low(s.sels[at]) & 255) == E_OR;
    if (bar && every) {
      return 0;
    }
    let size = if (bar || !every) { 0 } else { s.holds(at, t, depth, node) };
    every = bar || every && size != 0;
    at += if (size != 0) { size } else { s.part_size(at) };
  }
  return if (every) { 0 } else { end - i };
}

// The count of the words of the pseudo-class at `i` when the element
// `node` is in its state, or 0.
function (s: Stylesheet) stated(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let w = s.sels[i];
  let kind = low(w) & 255;
  let flags = low(w) >> 8;
  if (kind == E_NOT) {
    return s.refuses(i, t, depth, node);
  }
  let ok = if (kind == E_PSEUDO) {
    structural(flags, t, depth, node)
  } else if (kind == E_LANG) {
    s.speaks(i, t, depth, node)
  } else {
    kind == E_NTH && nth_holds(high(w), low(s.sels[i + 1]), ordinal(t.d, parent_of(t, depth), node, (flags & N_TYPED) != 0, (flags & N_LAST) != 0))
  };
  return if (ok) { PART } else { 0 };
}

// The count of the words of the part at `i` when the element `node` at
// the depth `depth` has what the part tells, or 0.
function (s: Stylesheet) holds(i: i32, t: Tree, depth: i32, node: i32): i32 {
  let kind = low(s.sels[i]) & 255;
  if (kind == E_TYPE || kind == E_SPACE) {
    return if (s.typed(i, t.d, node)) { PART } else { 0 };
  }
  if (kind == E_ID || kind == E_CLASS) {
    return if (s.marked(i, t.d, node)) { PART } else { 0 };
  }
  return if (kind == E_ATTRIBUTE) { s.attributed(i, t.d, node) } else { s.stated(i, t, depth, node) };
}

// Match the parts from `rest` with an element above the element at the
// depth `depth`: with its parent for `child`, or with each element above
// it.
function (s: Stylesheet) above(rest: i32, end: i32, t: Tree, depth: i32, child: boolean): i32 {
  let k = depth - 1;
  while (k >= 0) {
    let r = s.chain(rest, end, t, k, t.path[k]);
    if (r == MATCHES || r == FAILS_ALL) {
      return r;
    }
    if (child) {
      return FAILS_SIBLINGS;
    }
    k -= 1;
  }
  return FAILS_ALL;
}

// Match the parts after the combinator at `i` with the elements that the
// combinator gives for the element `node`.
function (s: Stylesheet) related(i: i32, end: i32, t: Tree, depth: i32, node: i32): i32 {
  let how = low(s.sels[i]) >> 8;
  let rest = i + PART;
  if (how == C_CHILD || how == C_DESCENDANT) {
    return s.above(rest, end, t, depth, how == C_CHILD);
  }
  let before = elements_before(t.d, parent_of(t, depth), node);
  let k = before.len() - 1;
  if (how == C_NEXT && k >= 0) {
    return s.chain(rest, end, t, depth, before[k]);
  }
  while (how == C_LATER && k >= 0) {
    let r = s.chain(rest, end, t, depth, before[k]);
    if (r != FAILS) {
      return r;
    }
    k -= 1;
  }
  return FAILS_SIBLINGS;
}

// Match the parts from `at` to `end` with the element `node` at the
// depth `depth` of the path.
function (s: Stylesheet) chain(at: i32, end: i32, t: Tree, depth: i32, node: i32): i32 {
  let i = at;
  while (i < end && (low(s.sels[i]) & 255) != E_COMBINATOR) {
    let size = s.holds(i, t, depth, node);
    if (size == 0) {
      return FAILS;
    }
    i += size;
  }
  return if (i >= end) { MATCHES } else { s.related(i, end, t, depth, node) };
}

// Does the selector `sel` match the last element of `path`? `path` has
// the elements of the document `d` from its element down to the element.
pub function (s: Stylesheet) matches(sel: i32, d: xml.Document, path: i32[]): boolean {
  if (sel < 0 || sel >= s.heads.len() || path.len() == 0) {
    return false;
  }
  let head = s.heads[sel];
  let depth = path.len() - 1;
  return s.chain(head + HEAD, high(s.sels[head]), Tree { d: d, path: path }, depth, path[depth]) == MATCHES;
}
```

### Encodings

`parse_bytes` finds the encoding as CSS Syntax tells: a byte order mark, and then an `@charset` rule in the first bytes. A different text is UTF-8.

```fern
<<encodings>>=
// Do the bytes of `b` start with the bytes `word`?
function leads(b: [u8], word: [u8]): boolean {
  if (word.len() > b.len()) {
    return false;
  }
  for i in 0..word.len() {
    if (b[i] != word[i]) {
      return false;
    }
  }
  return true;
}

// The name of the encoding that an `@charset` rule at the start of `b`
// gives, as `encoding.label` gives it. "" for no rule and for a name that
// is not known.
function charset_of(b: [u8]): string {
  let head = utf8.from_bytes_lossy(b[0:b.len().min(1024)]);
  if (!starts(head, 0, "@charset \"")) {
    return "";
  }
  let end = __memchr(head, 34, 10);
  if (end < 0 || byte(head, end + 1) != 59) {
    return "";
  }
  return encoding.label(slice_unchecked(head, 10, end).to_owned());
}

// The style sheet of the bytes of a CSS file.
pub function parse_bytes(bytes: [u8]): Stylesheet {
  if (leads(bytes, [0xFEu8, 0xFFu8])) {
    return parse(encoding.decoder("UTF-16BE").decode_view(bytes[2:bytes.len()]));
  }
  if (leads(bytes, [0xFFu8, 0xFEu8])) {
    return parse(encoding.decoder("UTF-16LE").decode_view(bytes[2:bytes.len()]));
  }
  let name = if (leads(bytes, [0xEFu8, 0xBBu8, 0xBFu8])) { "" } else { charset_of(bytes) };
  if (name == "" || name == "UTF-8" || name == "UTF-16LE" || name == "UTF-16BE") {
    return parse(utf8.from_bytes_lossy(bytes));
  }
  return parse(encoding.decoder(name).decode_view(bytes));
}
```
