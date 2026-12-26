# Barcodes

This module encodes and decodes the symbologies that have bars in one dimension: EAN-13, EAN-8, UPC-A, UPC-E, Code 128 and Code 39.

## Model

A symbol is a row of dark bars and light spaces. `encode(kind, text)` gives the widths of the bars and the spaces of a symbol, in modules. The first width is the width of the first bar, and the widths alternate between a bar and a space. `modules(widths)` gives one boolean for each module, for a caller that draws the symbol.

A reader of a picture gives one line across the picture as *runs*. A run is the width, in pixels, of adjacent pixels of one colour. The runs alternate between light and dark, and the first run is light. A width can have a fraction. `line(runs)` gives each symbol of the line as a `Span`. `read(runs, at)` reads the symbol whose first bar is the run `at`.

`std/barcode/scan` makes the runs from a picture.

The symbologies have these texts.

- **EAN-13** has 13 digits. The last digit is a check digit. `encode` takes 12 digits and calculates the check digit, or takes 13 digits and examines the check digit.
- **EAN-8** has 8 digits, of which the last is the check digit. `encode` takes 7 or 8 digits.
- **UPC-A** has 12 digits, of which the last is the check digit. `encode` takes 11 or 12 digits. A UPC-A symbol is an EAN-13 symbol whose first digit is 0. A reader gives the kind `UpcA` and 12 digits for such a symbol.
- **UPC-E** has 8 digits: the number system, which is 0 or 1, six digits and the check digit. It is a short symbol for a UPC-A number that has four or five zeros in sequence. `encode` takes 7 or 8 digits. `upc_e_to_upc_a(text)` gives the 12 digits of the UPC-A number.
- **Code 128** has the characters U+0000 to U+007F. `encode` selects the code sets A, B and C, and the symbol has a check character that is not in the text.
- **Code 39** has the digits, the capital letters A to Z, the space, and the characters `-`, `.`, `$`, `/`, `+` and `%`.

The *full ASCII form* of Code 39 writes each character U+0000 to U+007F with the same symbol. A character that Code 39 does not have is a pair: one of the shift characters `$`, `%`, `/` and `+`, and a letter. For example, `+A` is `a` and `/A` is `!`.

`code39_from_ascii(text)` gives the Code 39 text for an ASCII text, and `code39_to_ascii(text)` gives the ASCII text back. A symbol does not tell which form it has. `Reading.full_ascii()` gives the ASCII text of a Code 39 reading that has a shift character, when each of its pairs is valid.

## Contracts

- `encode` gives no quiet zone. The caller keeps 10 modules of light space before and after the symbol.
- A decoder compares the sum of each two adjacent runs with the pattern. Ink and a threshold usually make each bar wider and each space narrower by the same quantity. That sum does not change then.
- A reader accepts a symbol only with a quiet zone on each side. The zone is 6 modules before an EAN symbol and 3 modules after it. It is 6 modules for UPC-E and 5 modules for Code 128, and one third of a character for Code 39.
- A quiet zone that the line cuts needs one module only. The first run and the last run of a line are such zones, because the line does not show the rest of them.
- A symbol reads in the two directions of a line. `Span.reversed` tells the direction.
- A reader gives a symbol only when its check digit or its check character is correct. Code 39 has no check character, and one check digit does not find each error of an EAN symbol. Thus one line is weak evidence of a symbol, and `std/barcode/scan` requires two lines.
- In a Code 128 symbol, the reader gives the byte 0x1D for an FNC1 character that is not the first character. It gives nothing for an FNC1 in the first position, and for FNC2 and FNC3. FNC4 gives the characters U+0080 to U+00FF.
- The reader gives the characters of a Code 39 symbol as they are. A caller uses `Reading.full_ascii()` for the full ASCII form. The reader reads no check character of Code 39 as such.
- In the full ASCII form, a shift character is always the start of a pair. Thus `code39_from_ascii` writes `$`, `%`, `/` and `+` as the pairs `/D`, `/E`, `/O` and `/K`.
- The first half of an EAN-13 symbol can have the bars of a UPC-E symbol. Thus the quiet zone after a UPC-E symbol must be complete, also at an end of the line.
- The reader does not read the add-on symbols of 2 and 5 digits.

## Executable example

```fern test name=std-barcode-example
import "std/barcode";

function main(): i32 {
  let Ok(widths) = barcode.encode(barcode.Kind.Ean13, "590123412345") else { return 1; };
  // A line of a picture: 3 pixels for each module, with a quiet zone.
  let runs: f64[] = [40.0];
  for w in widths {
    runs = runs.append(w as f64 * 3.0);
  }
  let found = barcode.line(runs.append(40.0));
  if (found.len() != 1) { return 2; }
  if (found[0].reading.text != "5901234123457") { return 3; }
  if (found[0].first != 1 || found[0].count != widths.len()) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<tables>>

<<patterns>>

<<digits>>

<<ean encode>>

<<upc-e>>

<<code 128 encode>>

<<code 39 encode>>

<<code 39 full ascii>>

<<encode>>

<<match>>

<<ean decode>>

<<upc-e decode>>

<<code 128 text>>

<<code 128 decode>>

<<code 39 decode>>

<<lines>>
```

### Introduction

```fern
<<introduction>>=
// Encode and decode the barcodes with bars in one dimension: EAN-13,
// EAN-8, UPC-A, UPC-E, Code 128 and Code 39.

import "core/cmp";
import "core/error";
import "std/f64";
import "std/option";
import "std/result";
import "std/utf8";
```

### Types

```fern
<<types>>=
pub enum Kind { Ean13, Ean8, UpcA, UpcE, Code128, Code39 }

pub enum BarcodeError {
  // The text does not have a permitted length for the symbology. The
  // payload is the length of the text in bytes.
  Length(i32),
  // The byte at this index of the text is not permitted in the symbology.
  Character(i32),
  // The last digit of the text is not the check digit of the other digits.
  Check,
}

// What a decoder reads from a symbol.
pub struct Reading { kind: Kind, text: string }

// A symbol in a line of runs. The symbol has the `count` runs from the run
// `first`. `reversed` is true when the symbol reads from the end of the
// line to its start.
pub struct Span { reading: Reading, first: i32, count: i32, reversed: boolean }

impl error.Error for BarcodeError {}

impl cmp.Display for BarcodeError {}

pub function (e: BarcodeError) message(): string {
  return match (e) {
    Length(n) => "barcode: the symbology does not permit a text of " + n.to_string() + " bytes",
    Character(i) => "barcode: the symbology does not permit the byte at index " + i.to_string(),
    Check => "barcode: the last digit is not the check digit",
  };
}

pub function (e: BarcodeError) to_string(): string {
  return e.message();
}

// The usual name of the symbology, such as "EAN-13".
pub function (k: Kind) name(): string {
  return match (k) {
    Ean13 => "EAN-13",
    Ean8 => "EAN-8",
    UpcA => "UPC-A",
    UpcE => "UPC-E",
    Code128 => "Code 128",
    Code39 => "Code 39",
  };
}
```

### Tables

Each pattern is a hexadecimal number with one digit for each width, and the first width is the first digit.

A digit of an EAN symbol has two bars and two spaces in 7 modules. The left half of a symbol uses set A or set B for each digit, and the right half uses set C. Set A and set C have the same widths, and set B has the widths of set A in the opposite sequence. The sets that the six left digits of an EAN-13 symbol now give its first digit.

A character of Code 128 has three bars and three spaces in 11 modules. The stop character has one more bar of 2 modules. The table has its first six widths at index 106.

A character of Code 39 has five bars and four spaces, of which three are wide. Each pattern is a binary number: the bit 8 is the first bar, and a set bit is a wide element.

```fern
<<tables>>=
const EAN_DIGITS: i32[] = [0x3211, 0x2221, 0x2122, 0x1411, 0x1132, 0x1231, 0x1114, 0x1312, 0x1213, 0x3112];

// For each first digit: the bit 5 - i is set when digit i of the left half
// uses set B.
const EAN_FIRST: i32[] = [0, 11, 13, 14, 19, 25, 28, 21, 22, 26];

// For each check digit of a UPC-E symbol of the number system 0: the bit
// 5 - i is set when digit i uses set B. A symbol of the number system 1
// uses the other set for each digit.
const UPC_E_SETS: i32[] = [56, 52, 50, 49, 44, 38, 35, 42, 41, 37];

const CODE128: i32[] = [
  0x212222, 0x222122, 0x222221, 0x121223, 0x121322, 0x131222, 0x122213, 0x122312, 0x132212, 0x221213,
  0x221312, 0x231212, 0x112232, 0x122132, 0x122231, 0x113222, 0x123122, 0x123221, 0x223211, 0x221132,
  0x221231, 0x213212, 0x223112, 0x312131, 0x311222, 0x321122, 0x321221, 0x312212, 0x322112, 0x322211,
  0x212123, 0x212321, 0x232121, 0x111323, 0x131123, 0x131321, 0x112313, 0x132113, 0x132311, 0x211313,
  0x231113, 0x231311, 0x112133, 0x112331, 0x132131, 0x113123, 0x113321, 0x133121, 0x313121, 0x211331,
  0x231131, 0x213113, 0x213311, 0x213131, 0x311123, 0x311321, 0x331121, 0x312113, 0x312311, 0x332111,
  0x314111, 0x221411, 0x431111, 0x111224, 0x111422, 0x121124, 0x121421, 0x141122, 0x141221, 0x112214,
  0x112412, 0x122114, 0x122411, 0x142112, 0x142211, 0x241211, 0x221114, 0x413111, 0x241112, 0x134111,
  0x111242, 0x121142, 0x121241, 0x114212, 0x124112, 0x124211, 0x411212, 0x421112, 0x421211, 0x212141,
  0x214121, 0x412121, 0x111143, 0x111341, 0x131141, 0x114113, 0x114311, 0x411113, 0x411311, 0x113141,
  0x114131, 0x311141, 0x411131, 0x211412, 0x211214, 0x211232, 0x233111,
];

const START_A: i32 = 103;

const START_C: i32 = 105;

const STOP: i32 = 106;

const CODE39_TEXT: string = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%";

// The pattern of each character of CODE39_TEXT, and then the pattern of the
// start and stop character.
const CODE39: i32[] = [
  52, 289, 97, 352, 49, 304, 112, 37, 292, 100, 265, 73, 328, 25, 280, 88,
  13, 268, 76, 28, 259, 67, 322, 19, 274, 82, 7, 262, 70, 22, 385, 193,
  448, 145, 400, 208, 133, 388, 196, 168, 162, 138, 42, 148,
];

const CODE39_STAR: i32 = 43;
```

### Patterns

```fern
<<patterns>>=
// Width `i` of the pattern `p` of `n` widths. With `flipped`, the pattern
// has its widths in the opposite sequence.
function width_at(p: i32, n: i32, i: i32, flipped: boolean): i32 {
  let from_end = if (flipped) { i } else { n - 1 - i };
  return p >> 4 * from_end & 15;
}

function with_pattern(own out: u8[], p: i32, n: i32, flipped: boolean): u8[] {
  for i in 0..n {
    out = out.append(width_at(p, n, i, flipped) as u8);
  }
  return out;
}

// One boolean for each module of a symbol with these widths. A module of a
// bar is true.
pub function modules(widths: [u8]): boolean[] {
  let out: boolean[] = [];
  for i in 0..widths.len() {
    let w = widths[i] as i32;
    for k in 0..w {
      out = out.append(i % 2 == 0);
    }
  }
  return out;
}
```

### Digits

The check digit of a GTIN makes the sum of the weighted digits a multiple of 10. The weights are 3 and 1 in alternation, and the digit before the check digit has the weight 3.

```fern
<<digits>>=
// The check digit of the first `n` bytes of `b`, which are digits.
function gtin_check(b: [u8], n: i32): i32 {
  let sum = 0;
  for i in 0..n {
    sum += (b[i] as i32 - 48) * (if ((n - i) % 2 == 1) { 3 } else { 1 });
  }
  return (10 - sum % 10) % 10;
}

// The index of the first byte of `b` that is not a digit, or -1.
function not_digit(b: [u8]): i32 {
  for i in 0..b.len() {
    if (b[i] < 48u8 || b[i] > 57u8) {
      return i;
    }
  }
  return -1;
}

// The check digit of a GTIN that does not have one. It is None when
// `digits` is empty or has a byte that is not a digit.
pub function check_digit(digits: string): Option[i32] {
  let b = digits.as_bytes();
  return if (b.len() == 0 || not_digit(b) >= 0) { None } else { Some(gtin_check(b, b.len())) };
}

// The values of the `full` digits of a symbol. `text` has them all, or all
// but the check digit.
function with_check(text: string, full: i32): Result[u8[], BarcodeError] {
  let b = text.as_bytes();
  if (b.len() != full && b.len() != full - 1) {
    return Err(Length(b.len()));
  }
  let bad = not_digit(b);
  if (bad >= 0) {
    return Err(Character(bad));
  }
  let check = gtin_check(b, full - 1);
  if (b.len() == full && b[full - 1] as i32 - 48 != check) {
    return Err(Check);
  }
  let out: u8[] = [];
  for i in 0..full - 1 {
    out = out.append(b[i] - 48u8);
  }
  return Ok(out.append(check as u8));
}
```

### EAN encode

An EAN symbol has a guard of three modules, the left half and a guard of five modules. Then it has the right half and a guard of three modules.

```fern
<<ean encode>>=
// The widths of an EAN symbol with the digits `d`, of which `half` are in
// each half. `sets` has the bit `half - 1 - i` set when digit `i` of the
// left half uses set B.
function ean_widths(d: [u8], half: i32, sets: i32): u8[] {
  let out: u8[] = [1u8, 1u8, 1u8];
  for i in 0..half {
    out = with_pattern(out, EAN_DIGITS[d[i] as i32], 4, (sets >> half - 1 - i & 1) == 1);
  }
  out = with_pattern(out, 0x11111, 5, false);
  for i in half..2 * half {
    out = with_pattern(out, EAN_DIGITS[d[i] as i32], 4, false);
  }
  return with_pattern(out, 0x111, 3, false);
}

function ean13_widths(text: string): Result[u8[], BarcodeError] {
  let d = with_check(text, 13)?;
  return Ok(ean_widths(d[1:13], 6, EAN_FIRST[d[0] as i32]));
}

function ean8_widths(text: string): Result[u8[], BarcodeError] {
  let d = with_check(text, 8)?;
  return Ok(ean_widths(d, 4, 0));
}

function upc_a_widths(text: string): Result[u8[], BarcodeError] {
  let d = with_check(text, 12)?;
  return Ok(ean_widths(d, 6, 0));
}
```

### UPC-E

A UPC-E symbol has a guard of three modules, six digits and a guard of six modules. The sets of the six digits give the number system and the check digit. The last of the six digits tells where the UPC-A number has its zeros.

| Last digit | UPC-A number without its check digit |
|---|---|
| 0, 1 or 2 | the number system, digits 1 and 2, the last digit, 0000, digits 3 to 5 |
| 3 | the number system, digits 1 to 3, 00000, digits 4 and 5 |
| 4 | the number system, digits 1 to 4, 00000, digit 5 |
| 5 to 9 | the number system, digits 1 to 5, 0000, the last digit |

```fern
<<upc-e>>=
// The 11 digits of the UPC-A number of a UPC-E symbol, without the check
// digit. `d` has the number system and the six digits of the symbol. The
// digits are ASCII bytes.
function upc_e_wide(d: [u8]): u8[] {
  let last = d[6] as i32 - 48;
  let z = 48u8;
  if (last < 3) {
    return [d[0], d[1], d[2], d[6], z, z, z, z, d[3], d[4], d[5]];
  }
  if (last == 3) {
    return [d[0], d[1], d[2], d[3], z, z, z, z, z, d[4], d[5]];
  }
  if (last == 4) {
    return [d[0], d[1], d[2], d[3], d[4], z, z, z, z, z, d[5]];
  }
  return [d[0], d[1], d[2], d[3], d[4], d[5], z, z, z, z, d[6]];
}

// The 8 digits of a UPC-E symbol, as ASCII bytes. `text` has them all, or
// all but the check digit.
function upc_e_digits(text: string): Result[u8[], BarcodeError] {
  let b = text.as_bytes();
  if (b.len() != 7 && b.len() != 8) {
    return Err(Length(b.len()));
  }
  let bad = not_digit(b);
  if (bad >= 0) {
    return Err(Character(bad));
  }
  if (b[0] > 49u8) {
    return Err(Character(0));
  }
  let check = gtin_check(upc_e_wide(b), 11);
  if (b.len() == 8 && b[7] as i32 - 48 != check) {
    return Err(Check);
  }
  let out: u8[] = [];
  for i in 0..7 {
    out = out.append(b[i]);
  }
  return Ok(out.append((48 + check) as u8));
}

// The sets of the six digits of a UPC-E symbol with these 8 digits, as
// UPC_E_SETS has them.
function upc_e_sets(d: [u8]): i32 {
  let sets = UPC_E_SETS[d[7] as i32 - 48];
  return if (d[0] == 49u8) { sets ^ 63 } else { sets };
}

function upc_e_widths(text: string): Result[u8[], BarcodeError] {
  let d = upc_e_digits(text)?;
  let sets = upc_e_sets(d);
  let out: u8[] = [1u8, 1u8, 1u8];
  for i in 0..6 {
    out = with_pattern(out, EAN_DIGITS[d[i + 1] as i32 - 48], 4, (sets >> 5 - i & 1) == 1);
  }
  return Ok(with_pattern(out, 0x111111, 6, false));
}

// The 12 digits of the UPC-A number of the UPC-E text `text`. `text` has
// 8 digits, or 7 digits with no check digit. None when `text` is not the
// text of a UPC-E symbol.
pub function upc_e_to_upc_a(text: string): Option[string] {
  let d = upc_e_digits(text).ok()?;
  return Some(utf8.from_bytes_lossy(upc_e_wide(d).append(d[7])));
}
```

### Code 128 encode

Code set A has the characters U+0000 to U+005F, and code set B has the characters U+0020 to U+007F. Code set C has one character for each two digits. The encoder uses set C for four or more digits. An odd count of digits in the middle of the text gives its first digit to the set before. A shift character changes between set A and set B for one character. The encoder uses it when the character after that one needs the old set again.

```fern
<<code 128 encode>>=
const SET_A: i32 = 0;

const SET_B: i32 = 1;

const SET_C: i32 = 2;

const SHIFT: i32 = 98;

const TO_C: i32 = 99;

// The count of the digits of `b` from index `i`.
function digits_from(b: [u8], i: i32): i32 {
  let n = 0;
  while (i + n < b.len() && b[i + n] >= 48u8 && b[i + n] <= 57u8) {
    n += 1;
  }
  return n;
}

// The set of the first byte from index `i` that only one of set A and set
// B has, or `otherwise` with no such byte.
function only_set(b: [u8], i: i32, otherwise: i32): i32 {
  for k in i..b.len() {
    if (b[k] < 32u8) {
      return SET_A;
    }
    if (b[k] >= 96u8) {
      return SET_B;
    }
  }
  return otherwise;
}

// The value of the byte `c` in a set that has it.
function value_in(c: i32): i32 {
  return if (c < 32) { c + 64 } else { c - 32 };
}

// The character that changes from the set `from` to the set `to`.
function to_set(from: i32, to: i32): i32 {
  if (to == SET_C) {
    return TO_C;
  }
  return if (to == SET_A) { 101 } else { 100 };
}

struct Coder { codes: i32[], set: i32, at: i32 }

// One step of the encoder in set C.
function step_c(own s: Coder, b: [u8]): Coder {
  if (digits_from(b, s.at) >= 2) {
    let pair = (b[s.at] as i32 - 48) * 10 + b[s.at + 1] as i32 - 48;
    return Coder { codes: s.codes.append(pair), set: SET_C, at: s.at + 2 };
  }
  let next = only_set(b, s.at, SET_B);
  return Coder { codes: s.codes.append(to_set(SET_C, next)), set: next, at: s.at };
}

// One step of the encoder in set A or set B.
function step_ab(own s: Coder, b: [u8]): Coder {
  let n = digits_from(b, s.at);
  if (n >= 4 && n % 2 == 0) {
    return Coder { codes: s.codes.append(TO_C), set: SET_C, at: s.at };
  }
  let c = b[s.at] as i32;
  let here = if (c < 32) { SET_A } else if (c >= 96) { SET_B } else { s.set };
  if (here == s.set) {
    return Coder { codes: s.codes.append(value_in(c)), set: s.set, at: s.at + 1 };
  }
  if (only_set(b, s.at + 1, here) == s.set) {
    return Coder { codes: s.codes.append(SHIFT).append(value_in(c)), set: s.set, at: s.at + 1 };
  }
  return Coder { codes: s.codes.append(to_set(s.set, here)), set: here, at: s.at };
}

// The characters of a symbol for the bytes `b`: the start character, the
// data and the check character.
function code128_codes(b: [u8]): i32[] {
  let n = digits_from(b, 0);
  let first = if (n >= 4 || n == 2 && b.len() == 2) { SET_C } else { only_set(b, 0, SET_B) };
  let s = Coder { codes: [START_A + first], set: first, at: 0 };
  while (s.at < b.len()) {
    s = if (s.set == SET_C) { step_c(s, b) } else { step_ab(s, b) };
  }
  return s.codes.append(code128_check(s.codes));
}

// The check character of the start character and the data in `codes`.
function code128_check(codes: [i32]): i32 {
  let sum = codes[0];
  for i in 1..codes.len() {
    sum += i * codes[i];
  }
  return sum % 103;
}

function code128_widths(text: string): Result[u8[], BarcodeError] {
  let b = text.as_bytes();
  if (b.len() == 0) {
    return Err(Length(0));
  }
  for i in 0..b.len() {
    if (b[i] >= 128u8) {
      return Err(Character(i));
    }
  }
  let out: u8[] = [];
  for c in code128_codes(b) {
    out = with_pattern(out, CODE128[c], 6, false);
  }
  return Ok(with_pattern(out, CODE128[STOP], 6, false).append(2u8));
}
```

### Code 39 encode

A wide element has 3 modules. One narrow space is between two characters.

```fern
<<code 39 encode>>=
function with_code39(own out: u8[], pattern: i32): u8[] {
  for i in 0..9 {
    out = out.append(if ((pattern >> 8 - i & 1) == 1) { 3u8 } else { 1u8 });
  }
  return out;
}

// The index of the byte `c` in CODE39_TEXT, or -1.
function code39_index(c: u8): i32 {
  let all = CODE39_TEXT.as_bytes();
  for i in 0..all.len() {
    if (all[i] == c) {
      return i;
    }
  }
  return -1;
}

function code39_widths(text: string): Result[u8[], BarcodeError] {
  let b = text.as_bytes();
  if (b.len() == 0) {
    return Err(Length(0));
  }
  let out = with_code39([], CODE39[CODE39_STAR]);
  for i in 0..b.len() {
    let k = code39_index(b[i]);
    if (k < 0) {
      return Err(Character(i));
    }
    out = with_code39(out.append(1u8), CODE39[k]);
  }
  return Ok(with_code39(out.append(1u8), CODE39[CODE39_STAR]));
}
```

### Code 39 full ASCII

The four shift characters give these characters with a letter.

| Pair | Character |
|---|---|
| `$A` to `$Z` | U+0001 to U+001A |
| `%A` to `%E` | U+001B to U+001F |
| `%F` to `%J` | `;` to `?` |
| `%K` to `%O` | `[` to `_` |
| `%P` to `%T` | `{` to U+007F |
| `%U`, `%V`, `%W` | U+0000, `@` and the grave accent |
| `%X`, `%Y`, `%Z` | U+007F |
| `/A` to `/O` | `!` to `/` |
| `/Z` | `:` |
| `+A` to `+Z` | `a` to `z` |

```fern
<<code 39 full ascii>>=
// The shift characters `$`, `%`, `+` and `/`, and the character `*` of the
// start and the stop.
const DOLLAR: i32 = 36;

const PERCENT: i32 = 37;

const STAR: i32 = 42;

const PLUS: i32 = 43;

const SLASH: i32 = 47;

function code39_shift(c: i32): boolean {
  return c == DOLLAR || c == PERCENT || c == PLUS || c == SLASH;
}

// Whether the full ASCII form writes the character `c` as itself.
function code39_plain(c: i32): boolean {
  return c != STAR && !code39_shift(c) && code39_index(c as u8) >= 0;
}

// The character of the pair of `%` and the letter with the index `k`.
function code39_percent(k: i32): i32 {
  if (k < 5) {
    return k + 27;
  }
  if (k < 10) {
    return k + 54;
  }
  if (k < 15) {
    return k + 81;
  }
  if (k < 20) {
    return k + 108;
  }
  return if (k == 20) { 0 } else if (k == 21) { 64 } else if (k == 22) { 96 } else { 127 };
}

// The character of the pair of the shift character `shift` and the letter
// with the index `k`, where A is 0. -1 when the form has no such pair.
function code39_pair(shift: i32, k: i32): i32 {
  if (k < 0 || k > 25) {
    return -1;
  }
  if (shift == DOLLAR) {
    return k + 1;
  }
  if (shift == PLUS) {
    return k + 97;
  }
  if (shift == SLASH) {
    return if (k < 15) { k + 33 } else if (k == 25) { 58 } else { -1 };
  }
  return code39_percent(k);
}

// The ASCII text that the Code 39 text `text` has in the full ASCII form.
// None when a shift character does not start a pair of the form, or when
// `text` has a character that Code 39 does not have.
pub function code39_to_ascii(text: string): Option[string] {
  let b = text.as_bytes();
  let out: u8[] = [];
  let i = 0;
  while (i < b.len()) {
    let c = b[i] as i32;
    let ch = c;
    if (code39_shift(c)) {
      i += 1;
      ch = if (i < b.len()) { code39_pair(c, b[i] as i32 - 65) } else { -1 };
    } else if (!code39_plain(c)) {
      ch = -1;
    }
    if (ch < 0) {
      return None;
    }
    out = out.append(ch as u8);
    i += 1;
  }
  return Some(utf8.from_bytes_lossy(out));
}

// The pair that the full ASCII form has for the character `c`: 256 times
// the shift character, plus the letter. `c` is a character U+0000 to
// U+007F that the form does not write as itself.
function code39_pair_of(c: i32): i32 {
  if (c >= 97 && c <= 122) {
    return PLUS * 256 + c - 32;
  }
  if (c >= 1 && c <= 26) {
    return DOLLAR * 256 + c + 64;
  }
  if (c >= 33 && c <= 47) {
    return SLASH * 256 + c + 32;
  }
  if (c == 58) {
    return SLASH * 256 + 90;
  }
  for k in 0..23 {
    if (code39_percent(k) == c) {
      return PERCENT * 256 + k + 65;
    }
  }
  return PERCENT * 256 + 88;
}

// The Code 39 text that has the ASCII text `text` in the full ASCII form.
// None when `text` has a character above U+007F.
pub function code39_from_ascii(text: string): Option[string] {
  let out: u8[] = [];
  for byte in text.as_bytes() {
    let c = byte as i32;
    if (c > 127) {
      return None;
    }
    if (code39_plain(c)) {
      out = out.append(byte);
      continue;
    }
    let pair = code39_pair_of(c);
    out = out.append((pair / 256) as u8).append((pair % 256) as u8);
  }
  return Some(utf8.from_bytes_lossy(out));
}

// The ASCII text of a Code 39 reading in the full ASCII form. None for a
// reading of another kind, for a text with no shift character, and for a
// text that is not in that form.
pub function (r: Reading) full_ascii(): Option[string] {
  match (r.kind) {
    Code39 => {},
    _ => {
      return None;
    }
  }
  for c in r.text.as_bytes() {
    if (code39_shift(c as i32)) {
      return code39_to_ascii(r.text);
    }
  }
  return None;
}
```

### Encode

```fern
<<encode>>=
// The widths, in modules, of the bars and the spaces of the symbol of
// `text`. The first width is a bar, and the widths alternate.
pub function encode(kind: Kind, text: string): Result[u8[], BarcodeError] {
  return match (kind) {
    Ean13 => ean13_widths(text),
    Ean8 => ean8_widths(text),
    UpcA => upc_a_widths(text),
    UpcE => upc_e_widths(text),
    Code128 => code128_widths(text),
    Code39 => code39_widths(text),
  };
}
```

### Match

A decoder knows the count of the runs and of the modules of a character. It divides the width of the character into modules. Then it rounds each sum of two adjacent runs to modules, and it compares those sums with the sums of the pattern.

The sums of a pattern are the digits of `p + (p >> 4)`: each digit of that number is the sum of two adjacent digits of `p`. Thus the sums of the runs make one number, the key, and one comparison of two integers tells if a pattern has those sums.

Two patterns of an EAN digit can have equal sums. The sum of the bars is different for those patterns, by 2 modules.

Ink and a threshold change the sum of the bars. Thus a reader first finds how much wider each bar is than its modules. An EAN reader finds it from the guards, where each bar and each space is one module. A Code 128 reader finds it from the start character, which its sums identify. The reader removes that width from the bars before it compares them.

```fern
<<match>>=
function sum(runs: [f64], at: i32, n: i32): f64 {
  let total = 0.0;
  for i in at..at + n {
    total += runs[i];
  }
  return total;
}

// The modules of the bars of the pattern `p` of `n` widths, whose first
// width is a bar when `bar_first`.
function bars_of(p: i32, n: i32, flipped: boolean, bar_first: boolean): i32 {
  let bars = 0;
  for i in 0..n {
    if (i % 2 == 0 == bar_first) {
      bars += width_at(p, n, i, flipped);
    }
  }
  return bars;
}

// The key of the `n` runs from `at`: one hexadecimal digit for each sum of
// two adjacent runs, in modules of the width `unit`. With `flipped`, the
// key is the key of the runs in the opposite sequence. It is -1 when a
// sum is more than 15 modules.
function key_of(runs: [f64], at: i32, n: i32, unit: f64, flipped: boolean): i32 {
  let key = 0;
  let per = 1.0 / unit;
  for i in 0..n - 1 {
    let pair = ((runs[at + i] + runs[at + i + 1]) * per + 0.5) as i32;
    if (pair > 15) {
      return -1;
    }
    key += pair << 4 * (if (flipped) { i } else { n - 2 - i });
  }
  return key;
}

// The distance from `bars`, which is the modules of the bars of some
// runs, to the modules of the bars of the pattern `p`.
function bars_off(bars: f64, p: i32, n: i32, flipped: boolean, bar_first: boolean): f64 {
  let d = bars - bars_of(p, n, flipped, bar_first) as f64;
  return if (d < 0.0) { -d } else { d };
}

// The index in `patterns` of the pattern that the `n` runs from `at` have,
// or -1. Each pattern has `m` modules, and `n` is even. Each bar of the runs
// is `grow` pixels wider than its modules.
function nearest(runs: [f64], at: i32, n: i32, m: i32, patterns: [i32], flipped: boolean, grow: f64): i32 {
  let unit = sum(runs, at, n) / (m as f64);
  let key = if (unit <= 0.0) { -1 } else { key_of(runs, at, n, unit, flipped) };
  let mask = (1 << 4 * (n - 1)) - 1;
  let best = -1;
  let off = 1.5;
  let bars = bars_at(runs, at, n) - grow * ((n / 2) as f64);
  for k in 0..patterns.len() {
    let p = patterns[k];
    if ((p + (p >> 4) & mask) == key) {
      let d = bars_off(bars / unit, p, n, flipped, at % 2 == 1);
      if (d < off) {
        best = k;
        off = d;
      }
    }
  }
  return best;
}

// The pixels that each bar of the `n` runs from `at` is wider than its
// modules, when the runs have the first pattern of `patterns` with their
// sums. It is 0.0 when no pattern has their sums.
function grow_of(runs: [f64], at: i32, n: i32, m: i32, patterns: [i32]): f64 {
  let unit = sum(runs, at, n) / (m as f64);
  let key = if (unit <= 0.0) { -1 } else { key_of(runs, at, n, unit, false) };
  let mask = (1 << 4 * (n - 1)) - 1;
  for p in patterns {
    if ((p + (p >> 4) & mask) == key) {
      return (bars_at(runs, at, n) - bars_of(p, n, false, at % 2 == 1) as f64 * unit) / ((n / 2) as f64);
    }
  }
  return 0.0;
}

// The sum of the dark runs among the `n` runs from `at`. A run with an odd
// index is dark.
function bars_at(runs: [f64], at: i32, n: i32): f64 {
  let total = 0.0;
  let i = at + 1 - at % 2;
  while (i < at + n) {
    total += runs[i];
    i += 2;
  }
  return total;
}

// True when each sum of two adjacent runs of the `n` runs from `at` is 2
// modules, as in a guard of an EAN symbol.
function guard(runs: [f64], at: i32, n: i32, unit: f64): boolean {
  for i in 0..n - 1 {
    let pair = (runs[at + i] + runs[at + i + 1]) / unit;
    if (pair <= 1.25 || pair >= 2.75) {
      return false;
    }
  }
  return true;
}
```

### EAN decode

```fern
<<ean decode>>=
// The digit of the four runs from `at`, plus 10 for a digit of set B, or
// -1. `sets` is 2 when set B is permitted. Each bar is `grow` pixels wider
// than its modules.
function ean_digit(runs: [f64], at: i32, sets: i32, grow: f64): i32 {
  let a = nearest(runs, at, 4, 7, EAN_DIGITS, false, grow);
  if (a >= 0 || sets < 2) {
    return a;
  }
  let b = nearest(runs, at, 4, 7, EAN_DIGITS, true, grow);
  return if (b < 0) { -1 } else { b + 10 };
}

// The first digit of an EAN-13 symbol whose left half uses the sets of
// `sets`, or -1.
function ean_first(sets: i32): i32 {
  for d in 0..10 {
    if (EAN_FIRST[d] == sets) {
      return d;
    }
  }
  return -1;
}

// The digits of the `half` digits from the run `at`, as bytes, and the
// sets of the digits as bits. None when a digit does not read.
function ean_half(runs: [f64], at: i32, half: i32, sets: i32, grow: f64): Option[(u8[], i32)] {
  let digits: u8[] = [];
  let used = 0;
  for i in 0..half {
    let d = ean_digit(runs, at + 4 * i, sets, grow);
    if (d < 0) {
      return None;
    }
    used = used * 2 + d / 10;
    digits = digits.append((48 + d % 10) as u8);
  }
  return Some((digits, used));
}

// True when the light run `i` is a quiet zone of `zone` pixels. A run at an
// end of the line needs the width `unit` of one module only: the line does
// not show the rest of the zone.
function quiet(runs: [f64], i: i32, zone: f64, unit: f64): boolean {
  if (i == 0 || i == runs.len() - 1) {
    return runs[i] >= unit;
  }
  return runs[i] >= zone;
}

// True when the runs from `at` have the guards and the quiet zones of an
// EAN symbol with `half` digits in each half.
function ean_frame(runs: [f64], at: i32, half: i32): boolean {
  let count = 11 + 8 * half;
  if (at + count >= runs.len()) {
    return false;
  }
  let unit = (runs[at + 3] + runs[at + 4] + runs[at + 5] + runs[at + 6]) / 7.0;
  if (unit <= 0.0 || !quiet(runs, at - 1, 6.0 * unit, unit) || !guard(runs, at, 3, unit)) {
    return false;
  }
  let end = at + count - 3;
  let last = sum(runs, end - 4, 4) / 7.0;
  return last > 0.0 && quiet(runs, at + count, 3.0 * last, last) && guard(runs, at + 3 + 4 * half, 5, unit) && guard(runs, end, 3, last);
}

// The pixels that each bar of an EAN symbol is wider than its modules. The
// symbol has `half` digits in each half and its first bar is the run `at`.
// Each bar and each space of the three guards is one module, so half of the
// difference between a bar and a space of the guards is that width.
function ean_grow(runs: [f64], at: i32, half: i32): f64 {
  let mid = at + 3 + 4 * half;
  let end = at + 8 + 8 * half;
  let bars = runs[at] + runs[at + 2] + runs[mid + 1] + runs[mid + 3] + runs[end] + runs[end + 2];
  let spaces = runs[at + 1] + runs[mid] + runs[mid + 2] + runs[mid + 4] + runs[end + 1];
  return (bars / 6.0 - spaces / 5.0) / 2.0;
}

// The EAN symbol with `half` digits in each half whose first bar is the
// run `at`.
function ean(runs: [f64], at: i32, half: i32): Option[Span] {
  if (!ean_frame(runs, at, half)) {
    return None;
  }
  let grow = ean_grow(runs, at, half);
  let (left, sets) = ean_half(runs, at + 3, half, if (half == 6) { 2 } else { 1 }, grow)?;
  let (right, _) = ean_half(runs, at + 8 + 4 * half, half, 1, grow)?;
  let digits = left.concat(right);
  let kind = Ean8;
  if (half == 6) {
    let first = ean_first(sets);
    if (first < 0) {
      return None;
    }
    kind = if (first == 0) { UpcA } else { Ean13 };
    digits = if (first == 0) { digits } else { [(48 + first) as u8].concat(digits) };
  }
  let n = digits.len();
  if (gtin_check(digits, n - 1) != digits[n - 1] as i32 - 48) {
    return None;
  }
  return Some(Span { reading: Reading { kind: kind, text: utf8.from_bytes_lossy(digits) }, first: at, count: 11 + 8 * half, reversed: false });
}
```

### UPC-E decode

The reader finds the width that each bar gains from the two guards, as the EAN reader does.

```fern
<<upc-e decode>>=
// True when the runs from `at` have the guards and the quiet zones of a
// UPC-E symbol.
function upc_e_frame(runs: [f64], at: i32): boolean {
  if (at + 33 >= runs.len()) {
    return false;
  }
  let unit = sum(runs, at + 3, 4) / 7.0;
  if (unit <= 0.0 || !quiet(runs, at - 1, 6.0 * unit, unit) || !guard(runs, at, 3, unit)) {
    return false;
  }
  let last = sum(runs, at + 23, 4) / 7.0;
  // An EAN-13 symbol that the line cuts after its middle guard has these
  // runs too. Thus an end of the line is not sufficient here.
  return last > 0.0 && runs[at + 33] >= 6.0 * last && guard(runs, at + 27, 6, last);
}

// The pixels that each bar of a UPC-E symbol is wider than its modules.
// The first bar of the symbol is the run `at`.
function upc_e_grow(runs: [f64], at: i32): f64 {
  let end = at + 27;
  let bars = runs[at] + runs[at + 2] + runs[end + 1] + runs[end + 3] + runs[end + 5];
  let spaces = runs[at + 1] + runs[end] + runs[end + 2] + runs[end + 4];
  return (bars / 5.0 - spaces / 4.0) / 2.0;
}

// 10 times the number system plus the check digit of a UPC-E symbol whose
// six digits use the sets of `sets`, or -1.
function upc_e_first(sets: i32): i32 {
  for c in 0..10 {
    if (UPC_E_SETS[c] == sets) {
      return c;
    }
    if (UPC_E_SETS[c] == (sets ^ 63)) {
      return 10 + c;
    }
  }
  return -1;
}

// The UPC-E symbol whose first bar is the run `at`.
function upc_e(runs: [f64], at: i32): Option[Span] {
  if (!upc_e_frame(runs, at)) {
    return None;
  }
  let (six, sets) = ean_half(runs, at + 3, 6, 2, upc_e_grow(runs, at))?;
  let first = upc_e_first(sets);
  if (first < 0) {
    return None;
  }
  let digits = [(48 + first / 10) as u8].concat(six).append((48 + first % 10) as u8);
  if (gtin_check(upc_e_wide(digits), 11) != first % 10) {
    return None;
  }
  return Some(Span { reading: Reading { kind: UpcE, text: utf8.from_bytes_lossy(digits) }, first: at, count: 33, reversed: false });
}
```

### Code 128 text

```fern
<<code 128 text>>=
// The state of the reader of the characters of a Code 128 symbol. `once`
// is true after one FNC4, and `latch` is true between two pairs of FNC4.
struct Text128 { out: u8[], set: i32, shift: boolean, once: boolean, latch: boolean }

// `out` with the character U+0000 to U+00FF `c` in UTF-8.
function with_latin(own out: u8[], c: i32): u8[] {
  if (c < 128) {
    return out.append(c as u8);
  }
  return out.append((192 + c / 64) as u8).append((128 + c % 64) as u8);
}

function fnc4(own t: Text128): Text128 {
  if (t.once) {
    return Text128 { ...t, once: false, latch: !t.latch };
  }
  return Text128 { ...t, once: true };
}

// The state after the function character `c` of set A or set B. `now` is
// the set of this character.
function control_ab(own t: Text128, c: i32, now: i32, first: boolean): Text128 {
  if (c == SHIFT) {
    return Text128 { ...t, shift: true };
  }
  if (c == TO_C) {
    return Text128 { ...t, set: SET_C };
  }
  if (c == 102) {
    return if (first) { t } else { Text128 { ...t, out: t.out.append(29u8) } };
  }
  if (c == 100 || c == 101) {
    let to = if (c == 101) { SET_A } else { SET_B };
    return if (to == now) { fnc4(t) } else { Text128 { ...t, set: to } };
  }
  return t;
}

// The state after the character `c` of set A or set B.
function text_ab(own t: Text128, c: i32, now: i32, first: boolean): Text128 {
  if (c >= 96) {
    return control_ab(t, c, now, first);
  }
  let ch = if (now == SET_B || c < 64) { c + 32 } else { c - 64 };
  let high = if (t.once != t.latch) { 128 } else { 0 };
  return Text128 { ...t, out: with_latin(t.out, ch + high), once: false };
}

// The state after the character `c` of set C.
function text_c(own t: Text128, c: i32, first: boolean): Text128 {
  if (c < 100) {
    return Text128 { ...t, out: t.out.append((48 + c / 10) as u8).append((48 + c % 10) as u8) };
  }
  if (c == 102) {
    return if (first) { t } else { Text128 { ...t, out: t.out.append(29u8) } };
  }
  return Text128 { ...t, set: if (c == 101) { SET_A } else { SET_B } };
}

// The text of the characters `codes`: the start character and the data.
function code128_text(codes: [i32]): string {
  let t = Text128 { out: [], set: codes[0] - START_A, shift: false, once: false, latch: false };
  for i in 1..codes.len() {
    let now = if (t.shift && t.set != SET_C) { 1 - t.set } else { t.set };
    t = Text128 { ...t, shift: false };
    t = if (now == SET_C) { text_c(t, codes[i], i == 1) } else { text_ab(t, codes[i], now, i == 1) };
  }
  return utf8.from_bytes_lossy(t.out);
}
```

### Code 128 decode

```fern
<<code 128 decode>>=
// The longest symbol that the reader accepts, in characters.
const CODE128_LIMIT: i32 = 100;

// The characters of the symbol whose first bar is the run `at`, with no
// stop character, or an empty array. Each bar is `grow` pixels wider than
// its modules.
function code128_read(runs: [f64], at: i32, grow: f64): i32[] {
  let codes: i32[] = [];
  let pos = at;
  while (pos + 7 < runs.len() && codes.len() < CODE128_LIMIT) {
    let c = nearest(runs, pos, 6, 11, CODE128, false, grow);
    let starts = c >= START_A && c < STOP;
    if (c < 0 || starts != (codes.len() == 0)) {
      return [];
    }
    if (c == STOP) {
      return codes;
    }
    codes = codes.append(c);
    pos += 6;
  }
  return [];
}

// The Code 128 symbol whose first bar is the run `at`.
function code128(runs: [f64], at: i32): Option[Span] {
  if (at + 19 >= runs.len()) {
    return None;
  }
  let unit = (runs[at] + runs[at + 1] + runs[at + 2] + runs[at + 3] + runs[at + 4] + runs[at + 5]) / 11.0;
  // The sums of the start character identify it, and its bars then give
  // the width that each bar of the symbol gains.
  let grow = grow_of(runs, at, 6, 11, CODE128[START_A:STOP]);
  if (!quiet(runs, at - 1, 5.0 * unit, unit) || grow.abs() >= unit || nearest(runs, at, 6, 11, CODE128[START_A:STOP], false, grow) < 0) {
    return None;
  }
  let codes = code128_read(runs, at, grow);
  let n = codes.len();
  if (n < 3) {
    return None;
  }
  let stop = at + 6 * n;
  let last = sum(runs, stop, 6) / 11.0;
  if (((runs[stop + 5] + runs[stop + 6]) / last - 3.0).abs() >= 0.75 || !quiet(runs, stop + 7, 5.0 * last, last)) {
    return None;
  }
  if (code128_check(codes[0:n - 1]) != codes[n - 1]) {
    return None;
  }
  return Some(Span { reading: Reading { kind: Code128, text: code128_text(codes[0:n - 1]) }, first: at, count: 6 * n + 7, reversed: false });
}
```

### Code 39 decode

A wide element is 2 to 3 times as wide as a narrow element. The reader finds the wide bars among the five bars, and the wide spaces among the four spaces. Thus a quantity that makes each bar wider does not change the result.

```fern
<<code 39 decode>>=
// The width above which one of the `n` runs `at`, `at + 2` and so on is
// wide. An element is wide when it is nearer to the widest of them than to
// the narrowest. No element is wide when the widest is less than 1.5
// times the narrowest.
function wide_from(runs: [f64], at: i32, n: i32): f64 {
  let low = runs[at];
  let high = runs[at];
  for i in 1..n {
    let r = runs[at + 2 * i];
    low = if (r < low) { r } else { low };
    high = if (r > high) { r } else { high };
  }
  return if (high < 1.5 * low) { high } else { (low + high) / 2.0 };
}

// The pattern of the nine runs from `at`, as CODE39 has them.
function code39_pattern(runs: [f64], at: i32): i32 {
  let bar = wide_from(runs, at, 5);
  let space = wide_from(runs, at + 1, 4);
  let pattern = 0;
  for i in 0..9 {
    let wide = runs[at + i] > (if ((i & 1) == 0) { bar } else { space });
    pattern = pattern * 2 + (if (wide) { 1 } else { 0 });
  }
  return pattern;
}

// The index in CODE39 of the character of the nine runs from `at`, or -1.
function code39_char(runs: [f64], at: i32): i32 {
  let pattern = code39_pattern(runs, at);
  for k in 0..CODE39.len() {
    if (CODE39[k] == pattern) {
      return k;
    }
  }
  return -1;
}

// The Code 39 symbol whose first bar is the run `at`.
function code39(runs: [f64], at: i32): Option[Span] {
  if (at + 29 >= runs.len()) {
    return None;
  }
  let width = sum(runs, at, 9);
  if (!quiet(runs, at - 1, width / 3.0, width / 15.0) || code39_pattern(runs, at) != CODE39[CODE39_STAR]) {
    return None;
  }
  let text: u8[] = [];
  let all = CODE39_TEXT.as_bytes();
  let pos = at + 10;
  while (pos + 9 < runs.len() && runs[pos - 1] * 2.0 < width) {
    let k = code39_char(runs, pos);
    if (k < 0) {
      return None;
    }
    if (k == CODE39_STAR) {
      if (text.len() == 0 || !quiet(runs, pos + 9, width / 3.0, width / 15.0)) {
        return None;
      }
      return Some(Span { reading: Reading { kind: Code39, text: utf8.from_bytes_lossy(text) }, first: at, count: pos + 9 - at, reversed: false });
    }
    text = text.append(all[k]);
    pos += 10;
  }
  return None;
}
```

### Lines

```fern
<<lines>>=
// The EAN symbol, the UPC-E symbol or the Code 39 symbol whose first bar
// is the run `at`.
function ean_upc_e_or_code39(runs: [f64], at: i32): Option[Span] {
  if let Some(s) = ean(runs, at, 6) {
    return Some(s);
  }
  if let Some(s) = ean(runs, at, 4) {
    return Some(s);
  }
  if let Some(s) = upc_e(runs, at) {
    return Some(s);
  }
  return code39(runs, at);
}

// The symbol whose first bar is the run `at`, in the direction of the
// runs. `runs[0]` is a light run, so `at` is an odd number.
pub function read(runs: [f64], at: i32): Option[Span] {
  if (at < 1 || at % 2 == 0 || at + SHORTEST >= runs.len()) {
    return None;
  }
  // The first bar of an EAN symbol or of a UPC-E symbol is one module, and
  // that of a Code 39 symbol is narrow. Their quiet zones are more than 2.5 times that bar.
  // The first bar of a Code 128 symbol is 2 modules.
  let bar = runs[at];
  if (quiet(runs, at - 1, 2.5 * bar, bar)) {
    if let Some(s) = ean_upc_e_or_code39(runs, at) {
      return Some(s);
    }
  }
  return if (quiet(runs, at - 1, 1.5 * bar, 0.5 * bar)) { code128(runs, at) } else { None };
}

// The count of the runs of the shortest symbol, which is a Code 128
// symbol with one character of data.
const SHORTEST: i32 = 25;

// Each symbol of the line that reads in the direction of the runs.
function forwards(runs: [f64]): Span[] {
  let out: Span[] = [];
  let at = 1;
  while (at < runs.len()) {
    if let Some(s) = read(runs, at) {
      out = out.append(s);
      at += s.count + 1;
    } else {
      at += 2;
    }
  }
  return out;
}

// Each symbol of a line across a picture. `runs` has the widths of the
// light and dark runs of the line in alternation, and `runs[0]` is light.
pub function line(runs: [f64]): Span[] {
  let n = runs.len();
  if (n <= SHORTEST + 1) {
    return [];
  }
  let out = forwards(runs);
  // A line that ends with a dark run gets an empty light run before it.
  let pad = if (n % 2 == 0) { 1 } else { 0 };
  let back = __alloc_f64(n + pad);
  for i in 0..n {
    back = back.with(pad + i, runs[n - 1 - i]);
  }
  for s in forwards(back) {
    out = out.append(Span { ...s, first: n - s.first - s.count + pad, reversed: true });
  }
  return out;
}
```
