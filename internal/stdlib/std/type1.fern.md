# Type 1 font programs

This module reads a Type 1 font program. Such a program gives the outline of each glyph, the name of each glyph, and an encoding. A PDF file holds a Type 1 font program in a `FontFile` stream.

## Model

A Type 1 font program has two parts. The first part is text in the PostScript language. It has the font matrix and the encoding. The second part has the *eexec* encryption. It has the subroutines and one *charstring* for each glyph. A charstring is a small program that draws the outline of a glyph, and it has an encryption of its own.

`parse(data)` reads a program. A glyph is an index from 0 up to `glyphs`, and `names` has the name of each glyph. Glyph 0 always has the name `.notdef`. `glyph(name)` gives the glyph with a name. `encoding` has the glyph of each of the 256 codes in the encoding of the program.

`path(g)` gives the outline of a glyph as a path of `std/vector`, in the units of the font with y up. `advance(g)` gives the width of the glyph. `units_per_em` is the count of those units in one em.

## Contracts

- A program from another source is not trusted. No program makes the module read outside an array, recurse without a limit, or loop without an end.
- `parse` reads a program in the PFA format and in the PFB format. The encrypted part can be bytes or hexadecimal digits. `parse` gives `None` for bytes with no encrypted part, and for a program with no charstring.
- The module does not run the PostScript language. It finds the font matrix, the encoding, the subroutines and the charstrings by the words that each usual program has.
- An encoding is the Standard encoding of Adobe, or a list of entries that give a name to a code. A code with no glyph has glyph 0.
- The font matrix gives the units to the em. A program with no font matrix has 1000 units to the em.
- The outline has lines and cubic curves. A flex is two curves. The hints of a charstring do not change the outline.
- A glyph of two parts (`seac`) has the outline of its base glyph and the outline of its accent. The charstring gives the place of the accent. Each part is the glyph of a code in the Standard encoding. A part cannot have parts of its own.
- The module does not blend the designs of a multiple master font. An other subroutine that the module does not know gives its numbers back.
- A charstring stops after 65536 operators, and a subroutine cannot call subroutines more than 10 levels deep. The outline that the charstring made before the stop stays.
- A glyph that the program does not have gives an empty path and the width 0.

## Executable example

```fern test name=std-type1-example
import "std/option";
import "std/type1";

function main(): i32 {
  // A program must have an encrypted part.
  if (type1.parse("%!PS-AdobeFont-1.0: None 001.000\n".bytes()).is_some()) {
    return 1;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module reads Type 1 font programs.
import "core/map";
import "std/f64";
import "std/i32";
import "std/number_parse";
import "std/option";
import "std/result";
import "std/utf8";
import "std/vector";

<<standard encoding>>

<<tokens>>

<<programs>>

<<charstrings>>
```

### Standard encoding

The Standard encoding of Adobe gives a glyph name to a code. A program can use it as its encoding. The two parts of a glyph of two parts are codes of this encoding.

```fern
<<standard encoding>>=
// The name of the glyph of each code in the Standard encoding, or "".
const STANDARD: string[] = ["", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "space", "exclam", "quotedbl", "numbersign", "dollar", "percent", "ampersand", "quoteright", "parenleft", "parenright", "asterisk", "plus", "comma", "hyphen", "period", "slash", "zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "colon", "semicolon", "less", "equal", "greater", "question", "at", "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "bracketleft", "backslash", "bracketright", "asciicircum", "underscore", "quoteleft", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z", "braceleft", "bar", "braceright", "asciitilde", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "exclamdown", "cent", "sterling", "fraction", "yen", "florin", "section", "currency", "quotesingle", "quotedblleft", "guillemotleft", "guilsinglleft", "guilsinglright", "fi", "fl", "", "endash", "dagger", "daggerdbl", "periodcentered", "", "paragraph", "bullet", "quotesinglbase", "quotedblbase", "quotedblright", "guillemotright", "ellipsis", "perthousand", "", "questiondown", "", "grave", "acute", "circumflex", "tilde", "macron", "breve", "dotaccent", "dieresis", "", "ring", "cedilla", "", "hungarumlaut", "ogonek", "caron", "emdash", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "AE", "", "ordfeminine", "", "", "", "", "Lslash", "Oslash", "OE", "ordmasculine", "", "", "", "", "", "ae", "", "", "", "dotlessi", "", "", "lslash", "oslash", "oe", "germandbls", "", "", "", ""];
```

### Tokens

The text of a program is a list of tokens with white space between them. A comment starts with `%` and stops at the end of its line. A string in parentheses is one token. A name starts with `/`.

```fern
<<tokens>>=
function u8_at(b: [u8], at: i32): i32 {
  if (at < 0 || at >= b.len()) {
    return 0;
  }
  return b[at] as i32;
}

// Whether the byte `c` is a blank, a tab or the end of a line.
function is_break(c: i32): boolean {
  return c == 32 || c == 9 || c == 10 || c == 13;
}

// Whether the byte `c` is white space between tokens.
function is_space(c: i32): boolean {
  return is_break(c) || c == 12 || c == 0;
}

// The bytes that stop a token and start a new one.
const MARKS: string = "()<>[]{}/%";

function is_mark(c: i32): boolean {
  for m in MARKS.as_bytes() {
    if (m as i32 == c) {
      return true;
    }
  }
  return false;
}

// The offset of the first byte of `b` from `at` that is not white space
// and is not in a comment. The offset is `end` for no such byte.
function after_space(b: [u8], at: i32, end: i32): i32 {
  let i = at;
  while (i < end) {
    let c = b[i] as i32;
    if (c == 0x25) {
      while (i < end && b[i] != 10u8 && b[i] != 13u8) {
        i += 1;
      }
    } else if (is_space(c)) {
      i += 1;
    } else {
      return i;
    }
  }
  return end;
}

// The offset after the string that starts at `at` with a parenthesis.
function string_end(b: [u8], at: i32, end: i32): i32 {
  let depth = 0;
  let i = at;
  while (i < end) {
    let c = b[i] as i32;
    if (c == 0x5c) {
      i += 1;
    } else if (c == 0x28) {
      depth += 1;
    } else if (c == 0x29) {
      depth -= 1;
    }
    i += 1;
    if (depth == 0) {
      return i.min(end);
    }
  }
  return end;
}

// The start and the end of the first token of `b` from `at` up to `end`.
// The start is `end` when there is no token.
function token(b: [u8], at: i32, end: i32): (i32, i32) {
  let s = after_space(b, at, end);
  if (s >= end) {
    return (end, end);
  }
  let c = b[s] as i32;
  if (c == 0x28) {
    return (s, string_end(b, s, end));
  }
  let i = s + 1;
  if (c != 0x2f && is_mark(c)) {
    return (s, i);
  }
  while (i < end && !is_space(b[i] as i32) && !is_mark(b[i] as i32)) {
    i += 1;
  }
  return (s, i);
}

// Whether the bytes of `b` from `s` up to `e` are the text `word`.
function is_word(b: [u8], s: i32, e: i32, word: string): boolean {
  let w = word.as_bytes();
  if (e - s != w.len() || e > b.len()) {
    return false;
  }
  for k in 0..w.len() {
    if (b[s + k] != w[k]) {
      return false;
    }
  }
  return true;
}

// The whole number of the bytes of `b` from `s` up to `e`.
function whole(b: [u8], s: i32, e: i32): Option[i32] {
  let i = s;
  if (i < e && b[i] == 0x2du8) {
    i += 1;
  }
  if (i >= e || e - i > 9) {
    return None;
  }
  let v = 0;
  for k in i..e {
    let c = b[k] as i32;
    if (c < 48 || c > 57) {
      return None;
    }
    v = v * 10 + c - 48;
  }
  return Some(if (i > s) { -v } else { v });
}

// The offset after the first token of `b` before `end` that is the text
// `key`, or -1.
function key_end(b: [u8], end: i32, key: string): i32 {
  let at = 0;
  while (at < end) {
    let (s, e) = token(b, at, end);
    if (is_word(b, s, e, key)) {
      return e;
    }
    at = e;
  }
  return -1;
}
```

### Programs

The eexec encryption and the encryption of a charstring use the same cipher with different keys. Each starts with bytes that are not data: 4 bytes for eexec, and `lenIV` bytes for a charstring. A program in the PFB format has a header of 6 bytes before each of its segments. The module removes those headers first.

The encrypted part starts after the word `eexec`. It is hexadecimal digits when its first 4 bytes are such digits, and bytes if not.

The private dictionary has the `Subrs` array and the `CharStrings` dictionary. An entry of the array is the word `dup`, an index, a length, a word, one byte, and the bytes of the subroutine. An entry of the dictionary is a name, a length, a word, one byte, and the bytes of the charstring.

```fern
<<programs>>=
// A Type 1 font program.
pub struct Font {
  // The count of the glyphs. Glyph 0 has the name `.notdef`.
  glyphs: i32,
  // The units to the em.
  units_per_em: i32,
  // The name of each glyph.
  names: string[],
  // The glyph of each of the 256 codes in the encoding of the program.
  encoding: i32[],
  // The charstrings and the subroutines, with no encryption.
  code: u8[],
  // The start and the end in `code` of the charstring of each glyph.
  chars: i32[],
  // The start and the end in `code` of each subroutine.
  subrs: i32[],
}

// The most glyphs and the most subroutines of a program, and the most
// bytes of the name of a glyph.
const MAX_GLYPHS: i32 = 65535;

const MAX_SUBRS: i32 = 65536;

const MAX_NAME: i32 = 127;

// The keys of the eexec encryption and of the encryption of a charstring.
const EEXEC: i32 = 55665;

const CHARSTRING: i32 = 4330;

// The bytes of a program with no segment headers. A segment of text has
// the kind 1, and a segment of bytes has the kind 2.
function joined(data: u8[]): u8[] {
  if (u8_at(data, 0) != 128) {
    return data;
  }
  let out: u8[] = [];
  let at = 0;
  while (at + 6 <= data.len() && data[at] == 128u8 && (data[at + 1] == 1u8 || data[at + 1] == 2u8)) {
    let n = u8_at(data, at + 2) | u8_at(data, at + 3) << 8 | u8_at(data, at + 4) << 16 | u8_at(data, at + 5) << 24;
    let most = data.len() - at - 6;
    let end = at + 6 + (if (n < 0 || n > most) { most } else { n });
    out = out.concat(data[at + 6:end]);
    at = end;
  }
  return out;
}

// The offset of the encrypted part of `b`: after the word `eexec` and the
// white space that follows it. -1 for bytes with no such word.
function cipher_start(b: [u8]): i32 {
  for at in 0..b.len() - 5 {
    if (b[at] == 0x65u8 && is_word(b, at, at + 5, "eexec") && is_break(b[at + 5] as i32)) {
      let i = at + 5;
      while (i < b.len() && is_break(b[i] as i32)) {
        i += 1;
      }
      return i;
    }
  }
  return -1;
}

// The value of the hexadecimal digit `c`, or -1.
function digit(c: i32): i32 {
  if (c >= 48 && c <= 57) {
    return c - 48;
  }
  let lower = c | 32;
  return if (lower >= 97 && lower <= 102) { lower - 87 } else { -1 };
}

// Whether the 4 bytes of `b` from `at` are hexadecimal digits.
function is_hex(b: [u8], at: i32): boolean {
  for k in 0..4 {
    if (digit(u8_at(b, at + k)) < 0 || at + k >= b.len()) {
      return false;
    }
  }
  return true;
}

// The bytes of the hexadecimal digits of `b` from `at`. The digits can
// have white space between them, and each other byte stops them.
function from_hex(b: [u8], at: i32): u8[] {
  let out: u8[] = [];
  let high = -1;
  for k in at..b.len() {
    let d = digit(b[k] as i32);
    if (d < 0 && !is_space(b[k] as i32)) {
      return out;
    }
    if (d >= 0 && high >= 0) {
      out = out.append((high * 16 + d) as u8);
      high = -1;
    } else if (d >= 0) {
      high = d;
    }
  }
  return out;
}

// `out` with the bytes of `b` from `s` up to `e` after the decryption with
// the key `key`, less their first `skip` bytes. A skip below 0 is for
// bytes with no encryption.
function with_plain(own out: u8[], b: [u8], s: i32, e: i32, key: i32, skip: i32): u8[] {
  let r = key as i64;
  for k in s..e {
    let c = b[k] as i64;
    if (skip < 0) {
      out = out.append(b[k]);
    } else if (k - s >= skip) {
      out = out.append((c ^ r >> 8i64) as u8);
    }
    r = (c + r) * 52845i64 + 22719i64 & 65535i64;
  }
  return out;
}

// The start and the end of the bytes of a subroutine or of a charstring.
// The length of the bytes is the token of `p` at or after `at`. A word
// and one byte are between the length and the bytes. The start is -1 for
// a token that is not a length, and the end is then `at`. The start is
// also -1 for a length that the bytes of `p` do not have.
function span_after(p: [u8], at: i32, end: i32): (i32, i32) {
  let (s, e) = token(p, at, end);
  let Some(n) = whole(p, s, e) else {
    return (-1, at);
  };
  let (_, word) = token(p, e, end);
  if (n < 0 || word >= end || n > end - word - 1) {
    return (-1, word);
  }
  return (word + 1, word + 1 + n);
}

// The start and the end of each subroutine of the `Subrs` array after
// `at`, and the offset of the first name after the array. An entry is
// the word `dup`, an index, and the bytes that `span_after` finds.
function subrs_at(p: [u8], at: i32, end: i32): (i32[], i32) {
  let (s, e) = token(p, at, end);
  let count = whole(p, s, e).unwrap_or(0).max(0).min(MAX_SUBRS);
  let out = __alloc_i32(2 * count);
  let i = e;
  while (i < end) {
    let (ts, te) = token(p, i, end);
    if (ts >= end || p[ts] == 0x2fu8) {
      return (out, ts);
    }
    i = te;
    let (ns, ne) = token(p, te, end);
    let index = whole(p, ns, ne).unwrap_or(-1);
    // The word `dup` with no index after it is not an entry.
    if (index >= 0 && is_word(p, ts, te, "dup")) {
      let (from, to) = span_after(p, ne, end);
      if (from >= 0 && index < count) {
        out = out.with(2 * index, from).with(2 * index + 1, to);
      }
      i = to;
    }
  }
  return (out, end);
}

// The name of a glyph from the bytes of `p` from `s` up to `e`.
function name_of(p: [u8], s: i32, e: i32): string {
  if (e <= s || e - s > MAX_NAME) {
    return "";
  }
  return utf8.from_bytes_lossy(p[s:e]);
}

// The name of each glyph of the `CharStrings` dictionary after `at`, and
// the start and the end of the charstring of each. Glyph 0 is `.notdef`.
// A program with no such glyph has an empty charstring for it.
function chars_at(p: [u8], at: i32, end: i32): (string[], i32[]) {
  let names = [".notdef"];
  let chars = [0, 0];
  let i = at;
  while (i < end && names.len() <= MAX_GLYPHS) {
    let (s, e) = token(p, i, end);
    i = e;
    if (is_word(p, s, e, "end")) {
      return (names, chars);
    }
    if (s < end && p[s] == 0x2fu8) {
      let (from, to) = span_after(p, e, end);
      i = to;
      let name = name_of(p, s + 1, e);
      if (from >= 0 && name == ".notdef") {
        chars = chars.with(0, from).with(1, to);
      } else if (from >= 0) {
        names = names.append(name);
        chars = chars.append(from).append(to);
      }
    }
  }
  return (names, chars);
}

// The parts of the private dictionary of a program in the bytes with no
// eexec encryption: the count of the first bytes of a charstring that are
// not data, the subroutines, the names of the glyphs, and the charstrings.
struct Parts { skip: i32, subrs: i32[], names: string[], chars: i32[] }

function parts_of(p: [u8]): Parts {
  let skip = 4;
  let subrs: i32[] = [];
  let end = p.len();
  let at = 0;
  while (at < end) {
    let (s, e) = token(p, at, end);
    at = e;
    if (is_word(p, s, e, "/lenIV")) {
      let (ns, ne) = token(p, e, end);
      skip = whole(p, ns, ne).unwrap_or(4);
    } else if (is_word(p, s, e, "/Subrs")) {
      let (found, next) = subrs_at(p, e, end);
      subrs = found;
      at = next;
    } else if (is_word(p, s, e, "/CharStrings")) {
      let (names, chars) = chars_at(p, e, end);
      return Parts { skip: skip, subrs: subrs, names: names, chars: chars };
    }
  }
  return Parts { skip: skip, subrs: subrs, names: [], chars: [] };
}

// `code` with the bytes of each span of `spans` in `p`, with no
// encryption. Also the start and the end of each in `code`.
function with_spans(own code: u8[], p: [u8], spans: [i32], skip: i32): (u8[], i32[]) {
  let places: i32[] = [];
  for k in 0..spans.len() / 2 {
    let start = code.len();
    code = with_plain(code, p, spans[2 * k], spans[2 * k + 1], CHARSTRING, skip);
    places = places.append(start).append(code.len());
  }
  return (code, places);
}

// The units to the em that the font matrix of the text `b` gives.
function units_of(b: [u8], end: i32): i32 {
  let at = key_end(b, end, "/FontMatrix");
  if (at < 0) {
    return 1000;
  }
  let (_, open) = token(b, at, end);
  let (s, e) = token(b, open, end);
  let scale = utf8.from_bytes_lossy(b[s:e]).parse[f64]().ok().unwrap_or(0.0);
  if (scale > 0.0 && scale <= 1.0) {
    let units = (1.0 / scale).round();
    if (units <= 65535.0) {
      return units as i32;
    }
  }
  return 1000;
}

// The first glyph with each name of `names`.
function by_name(names: [string]): Map[string, i32] {
  let out: Map[string, i32] = Map { };
  for g in 0..names.len() {
    if (!out.contains(names[g])) {
      out = out.insert(names[g], g);
    }
  }
  return out;
}

// The glyph of each code in an encoding of entries. An entry is the word
// `dup`, a code, a name and the word `put`. The word `def` stops the
// entries.
function listed(b: [u8], at: i32, end: i32, by: Map[string, i32]): i32[] {
  let out = __alloc_i32(256);
  let i = at;
  while (i < end) {
    let (s, e) = token(b, i, end);
    i = e;
    if (is_word(b, s, e, "def")) {
      return out;
    }
    if (is_word(b, s, e, "dup")) {
      let (cs, ce) = token(b, e, end);
      let (ns, ne) = token(b, ce, end);
      let code = whole(b, cs, ce).unwrap_or(-1);
      if (code >= 0 && code < 256 && u8_at(b, ns) == 0x2f) {
        out = out.with(code, by.get(name_of(b, ns + 1, ne)).unwrap_or(0));
      }
    }
  }
  return out;
}

// The glyph of each code in the encoding of the text `b`.
function encoding_of(b: [u8], end: i32, by: Map[string, i32]): i32[] {
  let at = key_end(b, end, "/Encoding");
  if (at < 0) {
    return __alloc_i32(256);
  }
  let (s, e) = token(b, at, end);
  if (!is_word(b, s, e, "StandardEncoding")) {
    return listed(b, e, end, by);
  }
  let out: i32[] = [];
  for code in 0..256 {
    out = out.append(by.get(STANDARD[code]).unwrap_or(0));
  }
  return out;
}

// A font from the bytes of a Type 1 font program.
pub function parse(data: u8[]): Option[Font] {
  let b = joined(data);
  let at = cipher_start(b);
  if (at < 0) {
    return None;
  }
  let plain: u8[] = [];
  if (is_hex(b, at)) {
    let bytes = from_hex(b, at);
    plain = with_plain(plain, bytes, 0, bytes.len(), EEXEC, 4);
  } else {
    plain = with_plain(plain, b, at, b.len(), EEXEC, 4);
  }
  let parts = parts_of(plain);
  if (parts.names.len() < 2) {
    return None;
  }
  let (first, chars) = with_spans([], plain, parts.chars, parts.skip);
  let (code, subrs) = with_spans(first, plain, parts.subrs, parts.skip);
  let encoding = encoding_of(b, at, by_name(parts.names));
  return Some(Font { glyphs: parts.names.len(), units_per_em: units_of(b, at), names: parts.names, encoding: encoding, code: code, chars: chars, subrs: subrs });
}

// The glyph with the name `name`, or 0.
pub function (f: Font) glyph(name: string): i32 {
  for g in 1..f.names.len() {
    if (f.names[g] == name) {
      return g;
    }
  }
  return 0;
}
```

### Charstrings

A charstring has numbers and operators. A number goes on a stack, and an operator uses the numbers of the stack. The first operator gives the left side bearing and the width of the glyph (`hsbw` or `sbw`). The outline starts at the left side bearing. Each move, line and curve is relative to the current point.

A *flex* is a curve that a hinting program can make a straight line. The charstring gives it as 7 moves between two calls of the other subroutines 1 and 0. The first move goes to a reference point, and the next 6 moves go to the points of two curves. The other subroutine 3 changes the hints. It gives back the number of a subroutine, and the charstring then calls that subroutine.

```fern
<<charstrings>>=
// The most operators of one glyph, and the depth of the calls of
// subroutines. A hostile program can call the same subroutine many times.
const MAX_OPS: i32 = 65536;

const MAX_DEPTH: i32 = 10;

// The most numbers of the stack.
const ROOM: i32 = 48;

// The state of a charstring. (x, y) is the current point, and (ox, oy) is
// the origin of the glyph. `flex` has the points of a flex in progress.
// `results` has the numbers that an other subroutine gives back. `part`
// tells that the glyph is a part of an other glyph. `open` tells that
// the outline has a part that is not closed.
struct Draw {
  path: vector.Path,
  open: boolean,
  stack: f64[],
  x: f64,
  y: f64,
  ox: f64,
  oy: f64,
  left: f64,
  width: f64,
  flexing: boolean,
  flex: f64[],
  results: f64[],
  part: boolean,
  ops: i32,
  done: boolean,
}

function draw(): Draw {
  return Draw { path: vector.path(), open: false, stack: [], x: 0.0, y: 0.0, ox: 0.0, oy: 0.0, left: 0.0, width: 0.0, flexing: false, flex: [], results: [], part: false, ops: 0, done: false };
}

// The number of `s` at the index `k`, or 0.
function num(s: [f64], k: i32): f64 {
  return if (k >= 0 && k < s.len()) { s[k] } else { 0.0 };
}

// The number at `i` of the charstring `b`, and the offset after it.
function number(b: [u8], i: i32): (f64, i32) {
  let b0 = u8_at(b, i);
  if (b0 <= 246) {
    return ((b0 - 139) as f64, i + 1);
  }
  if (b0 <= 250) {
    return (((b0 - 247) * 256 + u8_at(b, i + 1) + 108) as f64, i + 2);
  }
  if (b0 <= 254) {
    return ((-(b0 - 251) * 256 - u8_at(b, i + 1) - 108) as f64, i + 2);
  }
  return ((u8_at(b, i + 1) << 24 | u8_at(b, i + 2) << 16 | u8_at(b, i + 3) << 8 | u8_at(b, i + 4)) as f64, i + 5);
}

// A move by (dx, dy). In a flex, the new point is a point of the flex.
function moved(own d: Draw, dx: f64, dy: f64): Draw {
  let x = d.x + dx;
  let y = d.y + dy;
  if (d.flexing) {
    return Draw { ...d, x: x, y: y, flex: d.flex.append(x).append(y) };
  }
  return Draw { ...d, x: x, y: y, open: true, path: d.path.move_to(x, y) };
}

// The state with an open part of the outline. A line or a curve with no
// move before it starts a part at the current point.
function begun(own d: Draw): Draw {
  if (d.open) {
    return d;
  }
  return Draw { ...d, open: true, path: d.path.move_to(d.x, d.y) };
}

function lined(own d: Draw, dx: f64, dy: f64): Draw {
  let x = d.x + dx;
  let y = d.y + dy;
  let b = begun(d);
  return Draw { ...b, x: x, y: y, path: b.path.line_to(x, y) };
}

// A curve whose points are each relative to the point before.
function curved(own d: Draw, dx1: f64, dy1: f64, dx2: f64, dy2: f64, dx3: f64, dy3: f64): Draw {
  let (x1, y1) = (d.x + dx1, d.y + dy1);
  let (x2, y2) = (x1 + dx2, y1 + dy2);
  let (x3, y3) = (x2 + dx3, y2 + dy3);
  let b = begun(d);
  return Draw { ...b, x: x3, y: y3, path: b.path.cubic_to(x1, y1, x2, y2, x3, y3) };
}

// The left side bearing (sx, sy) and the width `w` of the glyph. A part
// of an other glyph does not change the width of that glyph.
function started(own d: Draw, sx: f64, sy: f64, w: f64): Draw {
  let placed = Draw { ...d, x: d.ox + sx, y: d.oy + sy };
  if (placed.part) {
    return placed;
  }
  return Draw { ...placed, left: sx, width: w };
}

// The end of a flex: two curves through the 6 points after the reference
// point. The other subroutine gives back the end point.
function flexed(own d: Draw, x: f64, y: f64): Draw {
  let p = d.flex;
  let b = Draw { ...d, flexing: false, flex: [], results: [y, x] };
  if (p.len() != 14) {
    return b;
  }
  let c = begun(b);
  return Draw { ...c, path: c.path.cubic_to(p[2], p[3], p[4], p[5], p[6], p[7]).cubic_to(p[8], p[9], p[10], p[11], p[12], p[13]) };
}

// The other subroutine `which` with the last `n` numbers of the stack.
// Each other subroutine but 0, 1 and 2 gives its numbers back.
function other(own d: Draw, which: i32, n: i32): Draw {
  let s = d.stack;
  let from = (s.len() - n).max(0);
  let rest = Draw { ...d, stack: s.take(from) };
  if (which == 0) {
    return flexed(rest, num(s, from + 1), num(s, from + 2));
  }
  if (which == 1) {
    return Draw { ...rest, flexing: true, flex: [] };
  }
  if (which == 2) {
    return rest;
  }
  let back: f64[] = [];
  for k in from..s.len() {
    back = back.append(s[s.len() - 1 - k + from]);
  }
  return Draw { ...rest, results: back };
}

// The operators that use the stack and keep a part of it: a division, a
// call of an other subroutine, and a number that an other subroutine
// gives back.
function counted(own d: Draw, op: i32): Draw {
  let s = d.stack;
  let n = s.len();
  if (op == 44 && n >= 2) {
    let by = s[n - 1];
    return Draw { ...d, stack: s.take(n - 2).append(if (by == 0.0) { 0.0 } else { s[n - 2] / by }) };
  }
  if (op == 48 && n >= 2) {
    return other(Draw { ...d, stack: s.take(n - 2) }, s[n - 1] as i32, (s[n - 2] as i32).max(0));
  }
  if (op == 49) {
    let r = d.results;
    let v = num(r, r.len() - 1);
    return Draw { ...d, stack: s.append(v), results: r.take((r.len() - 1).max(0)) };
  }
  return d;
}

// The operators that move the current point and start a new part of the
// outline.
function moves(own d: Draw, op: i32): Draw {
  let s = d.stack;
  if (op == 21) {
    return moved(d, num(s, 0), num(s, 1));
  }
  if (op == 22) {
    return moved(d, num(s, 0), 0.0);
  }
  if (op == 4) {
    return moved(d, 0.0, num(s, 0));
  }
  if (op == 13) {
    return started(d, num(s, 0), 0.0, num(s, 1));
  }
  if (op == 39) {
    return started(d, num(s, 0), num(s, 1), num(s, 2));
  }
  if (op == 65) {
    return Draw { ...d, x: d.ox + num(s, 0), y: d.oy + num(s, 1) };
  }
  return d;
}

// The operators that add to the outline.
function draws(own d: Draw, op: i32): Draw {
  let s = d.stack;
  if (op == 5) {
    return lined(d, num(s, 0), num(s, 1));
  }
  if (op == 6) {
    return lined(d, num(s, 0), 0.0);
  }
  if (op == 7) {
    return lined(d, 0.0, num(s, 0));
  }
  if (op == 8) {
    return curved(d, num(s, 0), num(s, 1), num(s, 2), num(s, 3), num(s, 4), num(s, 5));
  }
  if (op == 30) {
    return curved(d, 0.0, num(s, 0), num(s, 1), num(s, 2), num(s, 3), 0.0);
  }
  if (op == 31) {
    return curved(d, num(s, 0), 0.0, num(s, 1), num(s, 2), 0.0, num(s, 3));
  }
  if (op == 9 && d.open) {
    return Draw { ...d, open: false, path: d.path.close() };
  }
  return d;
}

// The state after the operator `op`. An operator of two bytes has 32 more
// than its second byte. Each operator but a counted one clears the stack.
// The hint operators only clear it.
function operated(f: Font, own d: Draw, op: i32, depth: i32): Draw {
  if (op == 44 || op == 48 || op == 49) {
    return counted(d, op);
  }
  let after = d;
  if (op == 14) {
    after = Draw { ...after, done: true };
  } else if (op == 38) {
    after = accented(f, after, depth);
  } else if (op >= 5 && op <= 9 || op == 30 || op == 31) {
    after = draws(after, op);
  } else {
    after = moves(after, op);
  }
  return Draw { ...after, stack: [] };
}

// The call of the subroutine whose number is the last number of the stack.
function called(f: Font, own d: Draw, depth: i32): Draw {
  let n = d.stack.len();
  if (n == 0) {
    return d;
  }
  let k = d.stack[n - 1] as i32;
  let rest = Draw { ...d, stack: d.stack.take(n - 1) };
  if (k < 0 || 2 * k + 1 >= f.subrs.len() || depth >= MAX_DEPTH) {
    return rest;
  }
  return run(f, rest, f.subrs[2 * k], f.subrs[2 * k + 1], depth + 1);
}

// The state after the bytes of `f.code` from `start` up to `end`.
function run(f: Font, own d: Draw, start: i32, end: i32, depth: i32): Draw {
  let b = f.code;
  let i = start;
  while (i < end && !d.done && d.ops < MAX_OPS) {
    let b0 = b[i] as i32;
    if (b0 >= 32) {
      let (v, next) = number(b, i);
      d = Draw { ...d, stack: d.stack.append(v), done: d.stack.len() >= ROOM };
      i = next;
      continue;
    }
    d = Draw { ...d, ops: d.ops + 1 };
    i += if (b0 == 12) { 2 } else { 1 };
    if (b0 == 11) {
      return d;
    }
    d = if (b0 == 10) { called(f, d, depth) } else { operated(f, d, if (b0 == 12) { 32 + u8_at(b, i - 1) } else { b0 }, depth) };
  }
  return d;
}

// The state after the charstring of the glyph `g`, with the origin of the
// glyph at (ox, oy).
function part(f: Font, own d: Draw, g: i32, ox: f64, oy: f64, depth: i32): Draw {
  let placed = Draw { ...d, open: false, stack: [], ox: ox, oy: oy, part: true, done: false };
  let after = run(f, placed, f.chars[2 * g], f.chars[2 * g + 1], depth + 1);
  return Draw { ...after, flexing: false, done: false };
}

// A glyph of two parts: a base glyph and an accent. The stack has the
// left side bearing of the accent and the place of the accent. It then
// has the codes of the two parts in the Standard encoding.
function accented(f: Font, own d: Draw, depth: i32): Draw {
  let s = d.stack;
  if (d.part || s.len() < 5) {
    return Draw { ...d, done: true };
  }
  let ax = d.left + s[1] - s[0];
  let ay = s[2];
  let base = f.glyph(STANDARD[s[3] as i32 & 255]);
  let accent = f.glyph(STANDARD[s[4] as i32 & 255]);
  let after = d;
  if (base > 0) {
    after = part(f, after, base, 0.0, 0.0, depth);
  }
  if (accent > 0) {
    after = part(f, after, accent, ax, ay, depth);
  }
  return Draw { ...after, part: false, done: true };
}

// The state after the charstring of the glyph `g`.
function drawn(f: Font, g: i32): Draw {
  if (g < 0 || g >= f.glyphs) {
    return draw();
  }
  return run(f, draw(), f.chars[2 * g], f.chars[2 * g + 1], 0);
}

// The outline of the glyph `g` as a path, in the units of the font with y
// up. A glyph with no outline gives an empty path.
pub function (f: Font) path(g: i32): vector.Path {
  return drawn(f, g).path;
}

// The width of the glyph `g` in the units of the font.
pub function (f: Font) advance(g: i32): f64 {
  return drawn(f, g).width;
}
```
