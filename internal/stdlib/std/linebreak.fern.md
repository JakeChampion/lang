# Line breaks

This module finds the places where a line of text can break. It uses the Unicode Line Breaking Algorithm, which is Unicode Standard Annex #14, with the data of Unicode 18.0.0.

## Model

A program that puts text in lines must know where a line can end. In English, a line can end after a space or after a hyphen. A line cannot end between a word and the comma after it, or between an opening bracket and the word after it. Chinese and Japanese text has no spaces, and a line can end between most characters. Each script has such rules.

The standard gives each character a class, and it gives an ordered list of rules. A rule tells what the classes on the two sides of a position do: they permit a break, they forbid it, or they force it. A space, a letter, a digit, an opening bracket and a line feed are examples of classes.

`breaks(text)` gives the places where a line can end, in order. A place is a byte offset in the text, and the next line starts there. The spaces before a place are at the end of the line that ends there. A program usually does not show them.

A break is one of two types. At a mandatory break the line must end: the text has a line feed or another character that ends a line. The end of the text is a mandatory break also. At each other break the line can end. `offset(found)` gives the byte offset of a value of `breaks`, and `mandatory(found)` tells its type.

The module does not measure text, and it does not choose the breaks of a paragraph. A program measures the text between the breaks, and it gives the widths to `std/paragraph` or to a simpler procedure. `std/hyphen` gives the breaks in a word, which this module does not find.

The module reads the text one time. It keeps one small state, and the state holds all that a later rule can read from the text before a position. A table gives the next state and the result of the rules for each state and each class. `scripts/gen-linebreak-table.py` makes the table from the rules, and it tells how.

## Contracts

- The breaks are those of the default rules of the standard for Unicode 18.0.0. The tests run each case of `LineBreakTest.txt` of that version.
- The rules are not different for different languages. The standard permits a language to change them, for example for the hyphens of Finnish or the small kana of Japanese. The module has no such change.
- Thai, Lao, Khmer and Burmese text has no spaces between words, and a program needs a dictionary to find its words. The module has no dictionary. As the standard tells, it handles the letters of these scripts as other letters, so it gives no break in a line of such letters.
- A character with no class in the standard has the class of a letter. An ambiguous character has the class of a letter also, not the class of an ideograph.
- A break is never in a character of UTF-8, and it is never between a base character and its combining marks.
- The text does not have to be UTF-8. A byte that does not start a character of UTF-8 is one character, U+FFFD, which has the class of a letter.
- A text with a byte has a mandatory break at its end, and that is its last break. An empty text has no break. The offsets increase.
- The time and the memory increase in proportion to the length of the text. No text makes the module read a part of it more than a small fixed count of times.

## Executable example

```fern test name=std-linebreak-example
import "std/linebreak";

function main(): i32 {
  // A line can end after each space and after the hyphen. The line feed
  // forces a break, and the end of the text does that also.
  let found = linebreak.breaks("A well-known text.\nEnd");
  let places = "";
  for f in found {
    places = places + " " + linebreak.offset(f).to_string() + (if (linebreak.mandatory(f)) { "!" } else { "" });
  }
  if (places != " 2 7 13 19! 22!") {
    return 1;
  }
  // A line can end between Chinese characters, but not before the full
  // stop. Each character has 3 bytes.
  let chinese = linebreak.breaks("\u{4E2D}\u{6587}\u{3002}");
  return if (chinese.len() == 2 && linebreak.offset(chinese[0]) == 3) { 0 } else { 2 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the symbol of a character>>

<<the units after a position>>

<<pub function breaks>>
```

### Module introduction

```fern
<<module introduction>>=
// This module finds the places where a line of text can break, with the
// Unicode Line Breaking Algorithm.
import "std/linebreak/table";

// U+FFFD in one byte, as `decoded` gives it.
const BAD: i32 = 0xfffd << 3 | 1;
```

### The symbol of a character

The rules read the class of a character and two more properties: an East Asian width, and a reserved code point that is a picture. A symbol is one number for the three. The table has 61 symbols.

`BYTES` gives the symbol of an ASCII character. For each other character, `decoded` gives the code point, and a table of two levels gives the symbol: `PAGES` gives a block for each 256 code points, and `BLOCKS` gives the symbol in the block.

```fern
<<the symbol of a character>>=
// `true` when the byte `c` is not the first byte of a character.
@inline
function is_tail(c: i32): boolean {
  return (c & 0xc0) == 0x80;
}

// The code point of the 3 bytes at `i`, as `decoded` gives it.
function decoded3(b: [u8], i: i32): i32 {
  let c1 = b[i + 1] as i32;
  let c2 = b[i + 2] as i32;
  let cp = (b[i] as i32 & 15) << 12 | (c1 & 0x3f) << 6 | c2 & 0x3f;
  if (!is_tail(c1) || !is_tail(c2) || cp < 0x800 || cp >= 0xd800 && cp <= 0xdfff) {
    return BAD;
  }
  return cp << 3 | 3;
}

// The code point of the 4 bytes at `i`, as `decoded` gives it.
function decoded4(b: [u8], i: i32): i32 {
  let c1 = b[i + 1] as i32;
  let c2 = b[i + 2] as i32;
  let c3 = b[i + 3] as i32;
  let cp = (b[i] as i32 & 7) << 18 | (c1 & 0x3f) << 12 | (c2 & 0x3f) << 6 | c3 & 0x3f;
  if (!is_tail(c1) || !is_tail(c2) || !is_tail(c3) || cp < 0x10000 || cp > 0x10ffff) {
    return BAD;
  }
  return cp << 3 | 4;
}

// The code point at `i` of `b` times 8, plus the count of its bytes. The
// byte at `i` is not ASCII. A byte that does not start a character of
// UTF-8 gives U+FFFD and a count of 1.
function decoded(b: [u8], i: i32): i32 {
  let c = b[i] as i32;
  let room = b.len() - i;
  if (c < 0xc2 || c > 0xf4) {
    return BAD;
  }
  if (c < 0xe0) {
    if (room < 2 || !is_tail(b[i + 1] as i32)) {
      return BAD;
    }
    return ((c & 0x1f) << 6 | b[i + 1] as i32 & 0x3f) << 3 | 2;
  }
  if (c < 0xf0) {
    return if (room < 3) { BAD } else { decoded3(b, i) };
  }
  return if (room < 4) { BAD } else { decoded4(b, i) };
}

// The symbol of the code point `cp`.
@inline
function symbol_of(cp: i32): i32 {
  return table.BLOCKS[table.PAGES[cp >> 8] as i32 << 8 | cp & 255] as i32;
}

// The symbol of the character at `i` of `b` times 8, plus the count of its
// bytes.
@inline
function symbol_at(b: [u8], i: i32): i32 {
  let c = b[i] as i32;
  if (c < 128) {
    return table.BLOCKS[c] as i32 << 3 | 1;
  }
  let d = decoded(b, i);
  return symbol_of(d >> 3) << 3 | d & 7;
}
```

### The units after a position

A unit is a character with the combining marks and the joiners after it. Most rules read only the units before a position, and the state has all that they read. Some rules read the unit after the character that follows the position also. One rule for numbers reads two units. Examples are a closing quotation mark before a space, and a symbol for a currency before an opening bracket and a number.

For such a position the table gives a row and not a result. `looked` reads the next unit, and the row gives the result for its symbol.

```fern
<<the units after a position>>=
// The action of the row `row` of `LOOK`. `from` is the offset after the
// first character of the unit before the possible break, and `state` is
// the state after that character.
//
// The function reads the next unit, and for some rows the unit after it.
// The marks of a unit are not units.
function looked(b: [u8], from: i32, state: i32, row: i32): i32 {
  let n = b.len();
  let i = from;
  let s = state;
  let r = row;
  while (true) {
    let base = if (s >= table.STATES) { s - table.STATES } else { s };
    let takes_marks = table.NEXT[base * table.SYMBOLS + table.MARK] as i32 == base;
    let sym = table.SYMBOLS;
    let size = 0;
    while (i < n) {
      let found = symbol_at(b, i);
      sym = found >> 3;
      size = found & 7;
      if (!takes_marks || sym != table.MARK && sym != table.JOINER) {
        break;
      }
      i += size;
    }
    if (i >= n) {
      return table.LOOK[r * (table.SYMBOLS + 1) + table.SYMBOLS] as i32;
    }
    let action = table.LOOK[r * (table.SYMBOLS + 1) + sym] as i32;
    if (action < 3) {
      return action;
    }
    r = action - 3;
    s = table.NEXT[base * table.SYMBOLS + sym] as i32;
    i += size;
  }
}
```

### The breaks of a text

In most text, an ASCII character follows an ASCII character and no line can end between them. `quiet` handles a run of such characters with one read of a table for each character. Some characters do not change the state. The characters after such a character that have its symbol do not change the state also. `quiet` does not read the table for them.

```fern
<<pub function breaks>>=
// The offset of the first character from `from` that is not ASCII or that
// has an action, times 256, plus the state before that character. `state`
// is the state at `from`.
function quiet(b: [u8], from: i32, state: i32): i64 {
  let n = b.len();
  let i = from;
  let s = state;
  while (i < n) {
    let c = b[i] as i32;
    if (c >= 128) {
      break;
    }
    let next = table.ASCII[s << 7 | c] as i32;
    if (next >= 128) {
      break;
    }
    i += 1;
    if (next == s) {
      // The state has no effect on the characters that have the symbol of
      // this character.
      let sym = table.BYTES[c];
      while (i < n && table.BYTES[b[i] as i32] == sym) {
        i += 1;
      }
    }
    s = next;
  }
  return i as i64 << 8 | s as i64;
}

// The places where a line of `text` can break, in order. A value is the
// byte offset of a break times 2, plus 1 for a mandatory break: a break
// that a line feed or another character of the text forces. `offset` and
// `mandatory` read a value.
//
// A text with a character has a mandatory break at its end. An empty text
// has no break.
pub function breaks(text: string): i32[] {
  let b = text.as_bytes();
  let n = b.len();
  let out: i32[] = [];
  let state = 0;
  let i = 0;
  while (i < n) {
    let sym = table.BYTES[b[i] as i32] as i32;
    let size = 1;
    if (sym == table.SYMBOLS) {
      let d = decoded(b, i);
      sym = symbol_of(d >> 3);
      size = d & 7;
    } else {
      let run = quiet(b, i, state);
      i = (run >> 8) as i32;
      state = (run & 255i64) as i32;
      if (i >= n) {
        break;
      }
      sym = table.BYTES[b[i] as i32] as i32;
      if (sym == table.SYMBOLS) {
        continue;
      }
    }
    let at = state * table.SYMBOLS + sym;
    let action = table.ACTION[at] as i32;
    state = table.NEXT[at] as i32;
    if (action >= 3) {
      action = looked(b, i + size, state, action - 3);
    }
    if (action != 0) {
      out = out.append(i << 1 | action - 1);
    }
    i += size;
  }
  return if (n > 0) { out.append(n << 1 | 1) } else { out };
}

// The byte offset of a value of `breaks`.
@inline
pub function offset(found: i32): i32 {
  return found >> 1;
}

// `true` when a value of `breaks` is a mandatory break.
@inline
pub function mandatory(found: i32): boolean {
  return (found & 1) != 0;
}
```
