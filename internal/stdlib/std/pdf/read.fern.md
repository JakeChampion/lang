# A reader of PDF files

This module reads the objects, the streams and the pages of a PDF file. It uses the `Object` type of `std/pdf`, which writes PDF files.

## Model

A PDF file is a list of *indirect objects*, each with a number. The *cross-reference data* at the end of the file gives the place of each object. `open(bytes)` reads that data and gives a `Document`. It does not parse the objects: `Document.object(number)` parses one object when the caller asks for it.

A place is an offset in the file, or an index in an *object stream*. An object stream is a stream that holds many small objects, and a filter compresses them together. `open` decodes each object stream one time.

A *stream* is a dictionary and bytes. `Document.object` gives the dictionary of a stream. `Document.stream(number)` gives its bytes after its filters, as a `Data`. An image filter stays: `Data.codec` then names it, and the bytes are those of the image format.

A value in an object can be a reference to an indirect object. `Document.resolved(o)` gives the object of a reference, and `Document.get(o, key)` gives a resolved value of a dictionary. `get(o, key)` reads a dictionary and resolves nothing.

The pages of a document are the leaves of a tree, and a node of the tree gives some values to the pages below it. `open` reads the nodes of the tree, and it does not read the pages. `Document.page_count()` is the number of the pages. `Document.page(index)` reads one page and gives a `Page`: its boxes, its rotation, its resources and the numbers of its content streams. `Document.contents(page)` gives the bytes of the content of a page.

The *content* of a page is a list of operations. An operation is its operands and then its operator. `Document.contents(page)` gives the bytes of the content, and `operation_at(content, at)` reads one operation. `std/pdf/text` reads the text of a page from its operations.

`text(bytes)` gives the text of a text string, for example a title. `Document.info()` gives the title, the author and the creator.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- `open` reads cross-reference tables, cross-reference streams and the files that have the two. It follows each older section of a file that was saved more than one time. The newest place of an object is its place.
- When the cross-reference data is bad or gives no catalog, `open` finds the objects by a search for `obj` through the file. It then also reads the object streams that it finds.
- `open` gives an error for an encrypted file.
- The generation number of a reference is not kept.
- `Document.object` gives `Null` for a number with no object, and for an object that does not parse. PDF gives a reference to such an object the value null.
- An object nests arrays and dictionaries 100 deep at most. `Document.resolved` follows 32 references at most.
- `Document.stream` decodes the filters `FlateDecode`, `LZWDecode`, `ASCII85Decode`, `ASCIIHexDecode` and `RunLengthDecode`, and their short names. It applies the PNG predictors and the TIFF predictor of 8 and of 16 bits.
- `Document.stream` stops at `DCTDecode`, `JPXDecode`, `CCITTFaxDecode` and `JBIG2Decode`. `Data.codec` has the long name of that filter. It is empty when all the filters are done.
- A `FlateDecode` stream with a bad checksum, with bytes after its end, or with no zlib header decodes. A stream with no bytes gives no bytes.
- A `FlateDecode` stream with damaged data gives the bytes before the damage, and `Data.damaged` is true. A stream that gives no byte before the damage is an error.
- The length of a stream comes from its `Length` key. When the keyword `endstream` is not at that length, the stream goes to the first `endstream`.
- `Document.stream` gives an error for output above `LIMIT` bytes, which is 256 MiB. `Document.stream_with_limit` takes a different limit. `open_with_limit` gives the document a limit that is not `LIMIT`.
- `open` has two budgets for the cross-reference data, and two for the object streams. The sections together use two times the length of the file at most, and their filters give `LIMIT` bytes at most. The same is true for the object streams. An object stream that a budget does not let `open` read gives no objects.
- The number of an object is below the length of the file in bytes, or below 65536 for a small file, and below 8388608. `open` does not keep an object with a number above that.
- The time of `open` is in proportion to the length of the file and to its limit. This is true also for a file that is made to be slow.
- A page with no `MediaBox` has a box of 612 by 792 points. The crop box of a page is in its media box. The rotation is 0, 90, 180 or 270.
- An object is one page at most. A tree with a loop does not repeat a page.
- A node whose `Count` is the number of its `Kids` has only pages below it, and `open` does not read those objects. `Document.page` reads the object of a page as a page, also when the object is not one.
- `operation_at` reads content that has errors. An operand with an error is not an operand of the operation, and the next operand or operator starts at the byte of the error. A string, an array or a dictionary with no end stops the content.
- An inline image is the operation `BI`. Its operands are the dictionary of the image and the bytes of the image. The bytes go to the first `EI` that has white space before it and after it.
- `text` reads UTF-16 with a byte order mark, UTF-8 with a byte order mark, and PDFDocEncoding.

## Executable example

```fern test name=std-pdf-read-example
import "std/option";
import "std/pdf";
import "std/pdf/read";
import "std/result";

function main(): i32 {
  // A grey image of 2 by 2 pixels, on a page of 1 inch by 1 inch.
  let Some(image) = pdf.gray_image(2, 2, [0u8, 85u8, 170u8, 255u8]) else { return 1; };
  let Ok(d) = read.open(pdf.document([pdf.page(image, 2.0)])) else { return 2; };
  let Some(page) = d.page(0) else { return 3; };
  if (d.page_count() != 1 || page.media.right != 72.0 || page.media.top != 72.0) {
    return 3;
  }
  let Ok(content) = d.contents(page) else { return 4; };
  if (content.len() == 0) {
    return 5;
  }
  if (read.open([1u8, 2u8, 3u8]).is_ok()) {
    return 6;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module reads PDF files.

<<errors>>

<<bytes>>

<<syntax>>

<<document>>

<<filters>>

<<streams>>

<<cross-reference data>>

<<object streams>>

<<repair>>

<<pages>>

<<content>>

<<open>>

<<text>>
```

### Errors

```fern
<<errors>>=
import "core/cmp";
import "core/error";
import "std/deflate";
import "std/option";
import "std/pdf";
import "std/result";
import "std/utf8";

// Why a file or a stream does not read, and the offset in the file where
// the reader stopped.
pub struct ReadError { offset: i32, reason: string }

impl error.Error for ReadError {}

impl cmp.Display for ReadError {}

pub function (e: ReadError) message(): string {
  return "pdf: " + e.reason + " at byte " + e.offset.to_string();
}

pub function (e: ReadError) to_string(): string {
  return e.message();
}

function bad(offset: i32, reason: string): ReadError {
  return ReadError { offset: offset, reason: reason };
}

// The largest number of bytes that `Document.stream` gives.
pub const LIMIT: i32 = 268435456;

// The largest number of an object of a file, plus 1.
const OBJECTS: i32 = 8388608;

// The limit of the numbers of the objects of a file of `length` bytes.
function most_objects(length: i32): i32 {
  return OBJECTS.min(length.max(65536));
}

// The deepest nest of arrays and dictionaries in one object.
const DEPTH: i32 = 100;
```

### Bytes

PDF has six white-space characters and ten delimiters. Each other byte is a *regular* character. A comment goes from `%` to the end of the line, and it is white space.

```fern
<<bytes>>=
function is_space(b: u8): boolean {
  return b == 32u8 || b == 10u8 || b == 13u8 || b == 9u8 || b == 12u8 || b == 0u8;
}

function is_delimiter(b: u8): boolean {
  return b == 40u8 || b == 41u8 || b == 60u8 || b == 62u8 || b == 91u8 || b == 93u8 || b == 123u8 || b == 125u8 || b == 47u8 || b == 37u8;
}

function is_regular(b: u8): boolean {
  return !is_space(b) && !is_delimiter(b);
}

function is_digit(b: u8): boolean {
  return b >= 48u8 && b <= 57u8;
}

// The position of the first byte at or after `at` that is not white
// space.
function spaces(b: [u8], at: i32): i32 {
  let i = at;
  while (i < b.len() && is_space(b[i])) {
    i += 1;
  }
  return i;
}

// The position of the first byte at or after `at` that is not white space
// and not in a comment.
function skip(b: [u8], at: i32): i32 {
  let i = at;
  while (i < b.len()) {
    if (is_space(b[i])) {
      i += 1;
    } else if (b[i] == 37u8) {
      while (i < b.len() && b[i] != 10u8 && b[i] != 13u8) {
        i += 1;
      }
    } else {
      break;
    }
  }
  return i;
}

// Whether the bytes of `word` are at `at`.
function at_word(b: [u8], at: i32, word: string): boolean {
  let w = word.as_bytes();
  if (at < 0 || at + w.len() > b.len()) {
    return false;
  }
  for k in 0..w.len() {
    if (b[at + k] != w[k]) {
      return false;
    }
  }
  return true;
}

// Whether the keyword `word` is at `at`: its bytes, and no regular
// character after them.
function keyword(b: [u8], at: i32, word: string): boolean {
  return at_word(b, at, word) && (at + word.len() >= b.len() || !is_regular(b[at + word.len()]));
}

// The position of the first `word` at or after `from`, or -1.
function find(b: [u8], from: i32, word: string): i32 {
  let first = word.as_bytes()[0];
  let last = b.len() - word.len();
  let i = if (from < 0) { 0 } else { from };
  while (i <= last) {
    if (b[i] == first && at_word(b, i, word)) {
      return i;
    }
    i += 1;
  }
  return -1;
}

// The position of the last `word` of the file, or -1.
function find_last(b: [u8], word: string): i32 {
  let first = word.as_bytes()[0];
  let i = b.len() - word.len();
  while (i >= 0) {
    if (b[i] == first && at_word(b, i, word)) {
      return i;
    }
    i -= 1;
  }
  return -1;
}

// The integer with no sign at `at`, and the position after it. `None`
// when no digit is there, and for a number of 10 digits or more that is
// above the largest offset.
function count_at(b: [u8], at: i32): Option[(i32, i32)] {
  let i = at;
  let n = 0i64;
  while (i < b.len() && is_digit(b[i])) {
    n = n * 10i64 + (b[i] - 48u8) as i64;
    if (n > 2147483647i64) {
      return None;
    }
    i += 1;
  }
  if (i == at) {
    return None;
  }
  return Some((n as i32, i));
}
```

### Syntax

A number is an integer or a real number with no exponent. A name starts with `/`, and `#` with two hexadecimal digits is one byte of it. A literal string is between `(` and `)`. It can hold pairs of parentheses, and `\` starts an escape. A hexadecimal string is between `<` and `>`.

Two integers and the keyword `R` are a reference. Thus the reader looks ahead after each integer.

```fern
<<syntax>>=
// The digits at `at` as an integer and as a real number, the position
// after them, and whether the integer is above the range of an `i64`.
function whole_at(b: [u8], at: i32): (i64, f64, i32, boolean) {
  let i = at;
  let whole = 0i64;
  let real = 0.0;
  let large = false;
  while (i < b.len() && is_digit(b[i])) {
    let d = (b[i] - 48u8) as i64;
    if (whole > 922337203685477579i64) {
      large = true;
    } else {
      whole = whole * 10i64 + d;
    }
    real = real * 10.0 + d as f64;
    i += 1;
  }
  return (whole, real, i, large);
}

// The value of the digits at `at` as the digits after a decimal point,
// and the position after them.
function fraction_at(b: [u8], at: i32): (f64, i32) {
  let i = at;
  let value = 0.0;
  let scale = 0.1;
  while (i < b.len() && is_digit(b[i])) {
    value += (b[i] - 48u8) as f64 * scale;
    scale /= 10.0;
    i += 1;
  }
  return (value, i);
}

// `at`, or the position after the sign at `at`.
function after_sign(b: [u8], at: i32): i32 {
  return if (at < b.len() && (b[at] == 43u8 || b[at] == 45u8)) { at + 1 } else { at };
}

// The number at `at` and the position after it, or `None`.
function number_at(b: [u8], at: i32): Option[(pdf.Object, i32)] {
  let start = after_sign(b, at);
  let negative = start > at && b[at] == 45u8;
  let (whole, real, i, large) = whole_at(b, start);
  let digits = i - start;
  let fraction = i < b.len() && b[i] == 46u8;
  if (fraction) {
    let (value, after) = fraction_at(b, i + 1);
    digits += after - i - 1;
    real += value;
    i = after;
  }
  if (digits == 0) {
    return None;
  }
  if (fraction || large) {
    return Some((pdf.Real(if (negative) { 0.0 - real } else { real }), i));
  }
  return Some((pdf.Int(if (negative) { 0i64 - whole } else { whole }), i));
}

// The value of a hexadecimal digit, or -1.
function hex_value(b: u8): i32 {
  if (is_digit(b)) {
    return (b - 48u8) as i32;
  }
  if (b >= 65u8 && b <= 70u8) {
    return (b - 55u8) as i32;
  }
  if (b >= 97u8 && b <= 102u8) {
    return (b - 87u8) as i32;
  }
  return -1;
}

// The text of the bytes of a name. Bytes that are not UTF-8 give one
// character for each byte.
function name_text(bytes: [u8]): string {
  if let Ok(text) = utf8.from_bytes(bytes) {
    return text;
  }
  let out: char[] = [];
  for b in bytes {
    if let Some(c) = utf8.char_from_i32(b as i32) {
      out = out.append(c);
    }
  }
  return utf8.encode_all(out);
}

// The name whose first byte after `/` is at `at`, and the position after
// it.
function name_at(b: [u8], at: i32): (string, i32) {
  let i = at;
  let out: u8[] = [];
  while (i < b.len() && is_regular(b[i])) {
    if (b[i] == 35u8 && i + 2 < b.len() && hex_value(b[i + 1]) >= 0 && hex_value(b[i + 2]) >= 0) {
      out = out.append((hex_value(b[i + 1]) * 16 + hex_value(b[i + 2])) as u8);
      i += 3;
    } else {
      out = out.append(b[i]);
      i += 1;
    }
  }
  return (name_text(out), i);
}

// The byte of an escape of one letter in a literal string, or -1.
function escaped(b: u8): i32 {
  if (b == 110u8) {
    return 10;
  }
  if (b == 114u8) {
    return 13;
  }
  if (b == 116u8) {
    return 9;
  }
  if (b == 98u8) {
    return 8;
  }
  if (b == 102u8) {
    return 12;
  }
  return -1;
}

// The value of the one to three octal digits at `at`, and the position
// after them.
function octal_at(b: [u8], at: i32): (i32, i32) {
  let value = 0;
  let i = at;
  while (i < at + 3 && i < b.len() && b[i] >= 48u8 && b[i] <= 55u8) {
    value = value * 8 + (b[i] - 48u8) as i32;
    i += 1;
  }
  return (value, i);
}

// `at`, or the position after the line feed at `at`.
function after_feed(b: [u8], at: i32): i32 {
  return if (at < b.len() && b[at] == 10u8) { at + 1 } else { at };
}

// `out` with the bytes of the escape whose first byte after `\` is at
// `at`, and the position after the escape.
function escape_at(own out: u8[], b: [u8], at: i32): (u8[], i32) {
  let e = b[at];
  if (e >= 48u8 && e <= 55u8) {
    let (value, next) = octal_at(b, at);
    return (out.append((value & 255) as u8), next);
  }
  if (e == 13u8) {
    // A `\` before the end of a line joins two lines.
    return (out, after_feed(b, at + 1));
  }
  if (e == 10u8) {
    return (out, at + 1);
  }
  return (out.append(if (escaped(e) >= 0) { escaped(e) as u8 } else { e }), at + 1);
}

// The bytes of the literal string whose first byte after `(` is at `at`,
// and the position after its `)`.
function literal_at(b: [u8], at: i32): Result[(u8[], i32), ReadError] {
  let out: u8[] = [];
  let depth = 1;
  let i = at;
  while (i < b.len()) {
    let c = b[i];
    i += 1;
    if (c == 92u8 && i < b.len()) {
      let (next, after) = escape_at(out, b, i);
      out = next;
      i = after;
    } else if (c == 41u8 && depth == 1) {
      return Ok((out, i));
    } else if (c == 13u8) {
      // Each end of a line is one line feed.
      out = out.append(10u8);
      i = after_feed(b, i);
    } else {
      depth += if (c == 40u8) { 1 } else if (c == 41u8) { -1 } else { 0 };
      out = out.append(c);
    }
  }
  return Err(bad(b.len(), "a string has no end"));
}

// The bytes of the hexadecimal string whose first byte after `<` is at
// `at`, and the position after its `>`. An odd last digit has the digit 0
// after it.
function hex_at(b: [u8], at: i32): Result[(u8[], i32), ReadError] {
  let out: u8[] = [];
  let high = -1;
  let i = at;
  while (i < b.len()) {
    let c = b[i];
    i += 1;
    if (c == 62u8) {
      if (high >= 0) {
        out = out.append((high * 16) as u8);
      }
      return Ok((out, i));
    }
    let v = hex_value(c);
    if (v >= 0) {
      if (high < 0) {
        high = v;
      } else {
        out = out.append((high * 16 + v) as u8);
        high = -1;
      }
    } else if (!is_space(c)) {
      return Err(bad(i - 1, "a hexadecimal string has a byte that is not a digit"));
    }
  }
  return Err(bad(b.len(), "a string has no end"));
}

// The number at `at`, or the reference that starts with it, and the
// position after it.
function number_or_ref(b: [u8], at: i32): Result[(pdf.Object, i32), ReadError] {
  let Some((first, next)) = number_at(b, at) else {
    return Err(bad(at, "a number has no digit"));
  };
  if let pdf.Int(n) = first {
    if (n >= 0i64 && n < OBJECTS as i64 && is_digit(b[at])) {
      if let Some((_, after)) = count_at(b, spaces(b, next)) {
        let mark = spaces(b, after);
        if (after > next && keyword(b, mark, "R")) {
          return Ok((pdf.Ref(n as i32), mark + 1));
        }
      }
    }
  }
  return Ok((first, next));
}

// The items of the array whose first byte after `[` is at `at`, and the
// position after its `]`.
function list_at(b: [u8], at: i32, depth: i32): Result[(pdf.Object, i32), ReadError] {
  let items: pdf.Object[] = [];
  let i = skip(b, at);
  while (i < b.len() && b[i] != 93u8) {
    let (item, next) = object_at(b, i, depth + 1)?;
    items = items.append(item);
    i = skip(b, next);
  }
  if (i >= b.len()) {
    return Err(bad(b.len(), "an array has no end"));
  }
  return Ok((pdf.List(items), i + 1));
}

// The entries of the dictionary whose first byte after `<<` is at `at`,
// and the position after its `>>`.
function dict_at(b: [u8], at: i32, depth: i32): Result[(pdf.Object, i32), ReadError] {
  let entries: pdf.Entry[] = [];
  let i = skip(b, at);
  while (i < b.len() && !at_word(b, i, ">>")) {
    if (b[i] != 47u8) {
      return Err(bad(i, "a key of a dictionary is not a name"));
    }
    let (key, after) = name_at(b, i + 1);
    let (value, next) = object_at(b, after, depth + 1)?;
    entries = entries.append(pdf.entry(key, value));
    i = skip(b, next);
  }
  if (i >= b.len()) {
    return Err(bad(b.len(), "a dictionary has no end"));
  }
  return Ok((pdf.Dict(entries), i + 2));
}

// The dictionary or the hexadecimal string whose `<` is at `i`, and the
// position after it.
function angle_at(b: [u8], i: i32, depth: i32): Result[(pdf.Object, i32), ReadError] {
  if (at_word(b, i, "<<")) {
    return dict_at(b, i + 2, depth);
  }
  let (bytes, next) = hex_at(b, i + 1)?;
  return Ok((pdf.Text(bytes), next));
}

// The object of the keyword at `i`, and the position after it.
function word_at(b: [u8], i: i32): Result[(pdf.Object, i32), ReadError] {
  if (keyword(b, i, "true")) {
    return Ok((pdf.Bool(true), i + 4));
  }
  if (keyword(b, i, "false")) {
    return Ok((pdf.Bool(false), i + 5));
  }
  if (keyword(b, i, "null")) {
    return Ok((pdf.Null, i + 4));
  }
  return Err(bad(i, "a byte starts no object"));
}

// Whether a number can start with the byte `c`.
function starts_number(c: u8): boolean {
  return is_digit(c) || c == 43u8 || c == 45u8 || c == 46u8;
}

// The object at or after `at`, and the position after it.
function object_at(b: [u8], at: i32, depth: i32): Result[(pdf.Object, i32), ReadError] {
  let i = skip(b, at);
  if (i >= b.len()) {
    return Err(bad(i, "the file ends before an object"));
  }
  if (depth > DEPTH) {
    return Err(bad(i, "an object nests too deep"));
  }
  let c = b[i];
  if (c == 47u8) {
    let (name, next) = name_at(b, i + 1);
    return Ok((pdf.Name(name), next));
  }
  if (c == 40u8) {
    let (bytes, next) = literal_at(b, i + 1)?;
    return Ok((pdf.Text(bytes), next));
  }
  if (c == 60u8) {
    return angle_at(b, i, depth);
  }
  if (c == 91u8) {
    return list_at(b, i + 1, depth);
  }
  if (starts_number(c)) {
    return number_or_ref(b, i);
  }
  return word_at(b, i);
}

// An indirect object: its number, its object, the position of the first
// byte of its stream, and the position after its object. `data` is -1 for
// an object that is not a stream.
struct Indirect { number: i32, object: pdf.Object, data: i32, next: i32 }

// The number of the indirect object whose header `N G obj` is at `at`,
// and the position after the header.
function header_at(b: [u8], at: i32): Option[(i32, i32)] {
  let (number, after) = count_at(b, at)?;
  let (_, end) = count_at(b, spaces(b, after))?;
  let word = spaces(b, end);
  if (after == spaces(b, after) || end == word || !keyword(b, word, "obj")) {
    return None;
  }
  return Some((number, word + 3));
}

// The indirect object at or after `at`.
function indirect_at(b: [u8], at: i32): Result[Indirect, ReadError] {
  let start = skip(b, at);
  let Some((number, body)) = header_at(b, start) else {
    return Err(bad(start, "an object has no header"));
  };
  let (object, next) = object_at(b, body, 0)?;
  let word = skip(b, next);
  if (!keyword(b, word, "stream")) {
    return Ok(Indirect { number: number, object: object, data: -1, next: next });
  }
  // The data starts after one end of a line.
  let data = word + 6;
  if (data < b.len() && b[data] == 13u8) {
    data += 1;
  }
  if (data < b.len() && b[data] == 10u8) {
    data += 1;
  }
  return Ok(Indirect { number: number, object: object, data: data, next: data });
}
```

### The document

```fern
<<document>>=
// Where the object of a number is: at an offset of the file, or at an
// index of an object stream. After `open`, the first number of `In` is an
// index of `Document.packs`. `Unset` is a number that no section of the
// cross-reference data gave.
enum Place {
  Unset,
  Free,
  At(i32),
  In(i32, i32),
}

// An object stream after its filters. `data` has the objects from the
// first one, `numbers` has the number of each object, and `offsets` has
// the position of each in `data`.
struct Pack { data: u8[], numbers: i32[], offsets: i32[] }

// A rectangle of a page, in points.
pub struct Box { left: f64, bottom: f64, right: f64, top: f64 }

// One page. `number` is the number of its object, or 0. `resources` is the
// dictionary of its resources, or `Null`. `contents` has the numbers of
// its content streams.
pub struct Page { number: i32, media: Box, crop: Box, rotate: i32, resources: pdf.Object, contents: i32[] }

// The values that a page takes from the nodes above it in the page tree.
struct Above { resources: pdf.Object, media: pdf.Object, crop: pdf.Object, rotate: pdf.Object }

// A PDF file that `open` read. `trailer` is the trailer dictionary of its
// newest section. `leaves` has the number of the object of each page.
// `groups` has, for each page, the index in `aboves` of the values of the
// node above it.
// `limit` is the limit of `open_with_limit`.
pub struct Document { bytes: u8[], places: Place[], packs: Pack[], trailer: pdf.Entry[], leaves: i32[], groups: i32[], aboves: Above[], limit: i32 }

// A document with the places `places` and no pages.
function document(bytes: u8[], places: Place[], trailer: pdf.Entry[], limit: i32): Document {
  return Document { bytes: bytes, places: places, packs: [], trailer: trailer, leaves: [], groups: [], aboves: [], limit: limit };
}

// The bytes of the file that `open` reads as cross-reference data and as
// object streams before it stops, for a file of `length` bytes.
function budget(length: i32): i64 {
  return 2i64 * (length as i64) + 65536i64;
}

// The value of the key `key` of the entries of a dictionary, or `Null`.
function value(entries: [pdf.Entry], key: string): pdf.Object {
  for e in entries {
    if (e.key == key) {
      return e.value;
    }
  }
  return pdf.Null;
}

// The value of the key `key` of the dictionary `o`. `Null` for no such
// key, and for an object that is not a dictionary.
pub function get(o: pdf.Object, key: string): pdf.Object {
  if let pdf.Dict(entries) = o {
    return value(entries, key);
  }
  return pdf.Null;
}

// The object `number`, which is at the index `index` of the object stream
// `pack` of `d.packs`.
function (d: Document) packed(pack: i32, index: i32, number: i32): Option[Indirect] {
  if (pack < 0 || pack >= d.packs.len()) {
    return None;
  }
  let p = d.packs[pack];
  if (index < 0 || index >= p.numbers.len() || p.numbers[index] != number) {
    return None;
  }
  if let Ok((object, _)) = object_at(p.data, p.offsets[index], 0) {
    return Some(Indirect { number: number, object: object, data: -1, next: -1 });
  }
  return None;
}

// The indirect object of a number, or `None`.
function (d: Document) indirect(number: i32): Option[Indirect] {
  if (number <= 0 || number >= d.places.len()) {
    return None;
  }
  match (d.places[number]) {
    At(offset) => {
      if let Ok(found) = indirect_at(d.bytes, offset) {
        if (found.number == number) {
          return Some(found);
        }
      }
      return None;
    },
    In(pack, index) => {
      return d.packed(pack, index, number);
    },
    _ => {
      return None;
    }
  }
}

// The largest number of an object of the file, plus 1.
pub function (d: Document) object_count(): i32 {
  return d.places.len();
}

// The object of a number. For a stream, this is its dictionary.
pub function (d: Document) object(number: i32): pdf.Object {
  if let Some(found) = d.indirect(number) {
    return found.object;
  }
  return pdf.Null;
}

// `o`, or the object that it refers to.
pub function (d: Document) resolved(o: pdf.Object): pdf.Object {
  let now = o;
  for hop in 0..32 {
    if let pdf.Ref(n) = now {
      now = d.object(n);
    } else {
      return now;
    }
  }
  return pdf.Null;
}

// The resolved value of the key `key` of the dictionary `o`, which can be
// a reference to a dictionary.
pub function (d: Document) get(o: pdf.Object, key: string): pdf.Object {
  return d.resolved(get(d.resolved(o), key));
}

// The catalog of the document.
pub function (d: Document) catalog(): pdf.Object {
  return d.resolved(value(d.trailer, "Root"));
}

// The integer `o`, or `otherwise`.
function int_of(o: pdf.Object, otherwise: i32): i32 {
  if let pdf.Int(n) = o {
    if (n >= -2147483648i64 && n <= 2147483647i64) {
      return n as i32;
    }
  }
  return otherwise;
}

// The number `o`, or `None`.
function real_of(o: pdf.Object): Option[f64] {
  match (o) {
    pdf.Int(n) => {
      return Some(n as f64);
    },
    pdf.Real(x) => {
      return Some(x);
    },
    _ => {
      return None;
    }
  }
}

// The name `o`, or the empty text.
function name_of(o: pdf.Object): string {
  if let pdf.Name(name) = o {
    return name;
  }
  return "";
}
```

### Filters

A filter of a stream is a compression or an encoding in ASCII. A stream can have a list of filters, and each has its own parameters.

`LZWDecode` reads codes from the most significant bit of each byte. A code has 9 bits at first. The code 256 clears the table, and 257 ends the data. With `EarlyChange`, which is the default, a code gets one more bit one code before the table needs it.

A *predictor* comes after `FlateDecode` or `LZWDecode`. Each byte of the data is then a difference from a byte before it. The PNG predictors put one byte before each row, which names the kind of the difference of that row.

```fern
<<filters>>=
// What the decoder of DEFLATE gives for `input` from `from`, part by
// part, up to an error. The second result is whether the stream came to
// its end.
function salvaged(input: [u8], from: i32, limit: i32): (u8[], boolean) {
  let st = deflate.inflate_stream();
  let out: u8[] = [];
  let at = from;
  while (out.len() <= limit) {
    let part = deflate.inflate_part(st, input, at, true);
    out = out.concat(part.out);
    if (part.done) {
      return (out, true);
    }
    if (part.error.is_some() || part.used == 0 && part.out.len() == 0) {
      return (out, false);
    }
    at += part.used;
    st = part.stream;
  }
  return (out, false);
}

// The bytes of the damaged DEFLATE stream `input` before the damage, and
// whether the stream is damaged. `first` is the error of the decoder.
function damaged_flate(input: [u8], header: boolean, limit: i32, at: i32, first: deflate.InflateError): Result[(u8[], boolean), ReadError] {
  let (out, ended) = salvaged(input, if (header) { 2 } else { 0 }, limit);
  if (header && !ended && out.len() == 0) {
    // The first two bytes can be data that looks like a header.
    let (again, complete) = salvaged(input, 0, limit);
    out = again;
    ended = complete;
  }
  if (out.len() > limit) {
    return Err(bad(at, "FlateDecode: the output is above the limit"));
  }
  if (!ended && out.len() == 0) {
    return Err(bad(at, "FlateDecode: " + first.message()));
  }
  return Ok((out, !ended));
}

// The bytes of a zlib stream, and whether the stream is damaged. A stream
// with a bad checksum, or with bytes after its end, is not damaged: the
// reader does not compute the checksum. A damaged stream gives the bytes
// before the damage.
function inflated(input: [u8], limit: i32, at: i32): Result[(u8[], boolean), ReadError] {
  if (input.len() == 0) {
    return Ok(([], false));
  }
  // Some writers give no zlib header.
  let header = input.len() >= 2 && (input[0] & 15u8) == 8u8 && (input[0] as i32 * 256 + input[1] as i32) % 31 == 0;
  match (deflate.inflate_from(input, if (header) { 2 } else { 0 }, limit)) {
    Ok(got) => {
      return Ok((got.out, false));
    },
    Err(first) => {
      if let deflate.OutputLimit = first {
        return Err(bad(at, "FlateDecode: the output is above the limit"));
      }
      return damaged_flate(input, header, limit, at, first);
    }
  }
}

// The entries of the LZW table: the entry before each one, its last
// byte, its first byte, and its length.
struct Codes { before: i32[], last: u8[], first: u8[], lengths: i32[] }

// `out` and then the bytes of the entry `code`.
function (t: Codes) written(own out: u8[], code: i32): u8[] {
  let length = t.lengths[code];
  let start = out.len();
  for k in 0..length {
    out = out.append(0u8);
  }
  let now = code;
  let at = start + length - 1;
  while (at >= start) {
    out = out.with(at, t.last[now]);
    now = t.before[now];
    at -= 1;
  }
  return out;
}

// The bytes of an LZW stream. With `early`, a code gets one more bit one
// code before the table makes that necessary.
// One loop holds the bits and the table.
// fern-lint: allow cyclomatic-complexity
function lzw(input: [u8], early: boolean, limit: i32, at: i32): Result[u8[], ReadError] {
  let before = __alloc_i32(4097);
  let last = __alloc_u8(4097);
  let first = __alloc_u8(4097);
  let lengths = __alloc_i32(4097);
  for k in 0..256 {
    last = last.with(k, k as u8);
    first = first.with(k, k as u8);
    lengths = lengths.with(k, 1);
  }
  let t = Codes { before: before, last: last, first: first, lengths: lengths };
  let out: u8[] = [];
  let next = 258;
  let width = 9;
  let previous = -1;
  let bits = 0;
  let held = 0;
  let i = 0;
  loop {
    while (held < width && i < input.len()) {
      bits = (bits << 8 | input[i] as i32) & 16777215;
      held += 8;
      i += 1;
    }
    if (held < width) {
      return Ok(out);
    }
    let code = bits >> held - width & (1 << width) - 1;
    held -= width;
    if (code == 257) {
      return Ok(out);
    }
    if (code == 256) {
      next = 258;
      width = 9;
      previous = -1;
    } else {
      if (code > next || code == next && previous < 0) {
        return Err(bad(at, "LZWDecode: a code is not in the table"));
      }
      if (out.len() > limit) {
        return Err(bad(at, "LZWDecode: the output is above the limit"));
      }
      if (previous >= 0 && next < 4096) {
        // The new entry is the entry before and one byte. For a code
        // that is the new entry, that byte is the first byte of the
        // entry before.
        let byte = t.first[if (code == next) { previous } else { code }];
        t = Codes { before: t.before.with(next, previous), last: t.last.with(next, byte), first: t.first.with(next, t.first[previous]), lengths: t.lengths.with(next, t.lengths[previous] + 1) };
        next += 1;
      }
      out = t.written(out, code);
      previous = code;
      let change = if (early) { next + 1 } else { next };
      if (change >= 1 << width && width < 12) {
        width += 1;
      }
    }
  }
}

// `out` with the bytes of a last group of `count` characters, which is
// short. Such a group has the largest digit in each empty place.
function last_group(own out: u8[], group: i64, count: i32): u8[] {
  let value = group;
  for k in count..5 {
    value = value * 85i64 + 84i64;
  }
  for k in 0..count - 1 {
    out = out.append((value >> (24 - 8 * k) as i64 & 255i64) as u8);
  }
  return out;
}

function ascii85(input: [u8], at: i32): Result[u8[], ReadError] {
  let out: u8[] = [];
  let group = 0i64;
  let count = 0;
  for c in input {
    if (c == 126u8) {
      break;
    }
    if (c == 122u8 && count == 0) {
      out = out.append(0u8).append(0u8).append(0u8).append(0u8);
    } else if (c >= 33u8 && c <= 117u8) {
      group = group * 85i64 + (c - 33u8) as i64;
      count += 1;
      if (count == 5) {
        out = out.append((group >> 24i64 & 255i64) as u8).append((group >> 16i64 & 255i64) as u8).append((group >> 8i64 & 255i64) as u8).append((group & 255i64) as u8);
        group = 0i64;
        count = 0;
      }
    } else if (!is_space(c)) {
      return Err(bad(at, "ASCII85Decode: a byte is not in the encoding"));
    }
  }
  if (count == 1) {
    return Err(bad(at, "ASCII85Decode: the last group has one character"));
  }
  return Ok(last_group(out, group, count));
}

function ascii_hex(input: [u8], at: i32): Result[u8[], ReadError] {
  let out: u8[] = [];
  let high = -1;
  for c in input {
    if (c == 62u8) {
      break;
    }
    let v = hex_value(c);
    if (v >= 0) {
      if (high < 0) {
        high = v;
      } else {
        out = out.append((high * 16 + v) as u8);
        high = -1;
      }
    } else if (!is_space(c)) {
      return Err(bad(at, "ASCIIHexDecode: a byte is not a digit"));
    }
  }
  if (high >= 0) {
    out = out.append((high * 16) as u8);
  }
  return Ok(out);
}

function run_length(input: [u8], limit: i32, at: i32): Result[u8[], ReadError] {
  let out: u8[] = [];
  let i = 0;
  while (i < input.len()) {
    let n = input[i] as i32;
    i += 1;
    if (n == 128) {
      break;
    }
    if (out.len() > limit) {
      return Err(bad(at, "RunLengthDecode: the output is above the limit"));
    }
    if (n < 128) {
      let end = if (i + n + 1 > input.len()) { input.len() } else { i + n + 1 };
      out = out.concat(input[i:end]);
      i = end;
    } else if (i < input.len()) {
      for k in 0..257 - n {
        out = out.append(input[i]);
      }
      i += 1;
    }
  }
  return Ok(out);
}

// The Paeth predictor of PNG: the one of `left`, `above` and `corner`
// that is nearest to `left + above - corner`.
function paeth(left: i32, above: i32, corner: i32): i32 {
  let p = left + above - corner;
  let pa = (p - left).abs();
  let pb = (p - above).abs();
  let pc = (p - corner).abs();
  if (pa <= pb && pa <= pc) {
    return left;
  }
  return if (pb <= pc) { above } else { corner };
}

// The data without the PNG predictors. A row has `row` bytes after the
// byte that names its predictor, and a pixel has `step` bytes.
function png_rows(data: [u8], row: i32, step: i32): u8[] {
  let rows = data.len() / (row + 1);
  let out = __alloc_u8(rows * row);
  for y in 0..rows {
    let kind = data[y * (row + 1)];
    let from = y * (row + 1) + 1;
    let to = y * row;
    if (kind == 2u8 && y > 0) {
      for x in 0..row {
        out = out.with(to + x, data[from + x] + out[to + x - row]);
      }
    } else if (kind == 0u8 || kind == 2u8) {
      out = __bytes_into(out, to, data, from, row);
    } else {
      out = png_row(out, data, kind, from, to, row, step);
    }
  }
  return out;
}

// `out` with the row of `row` bytes at `to`, from the bytes at `from` of
// `data` and the predictor `kind`: Sub, Average or Paeth.
function png_row(own out: u8[], data: [u8], kind: u8, from: i32, to: i32, row: i32, step: i32): u8[] {
  if (kind == 1u8) {
    out = __bytes_into(out, to, data, from, row.min(step));
    for x in step..row {
      out = out.with(to + x, data[from + x] + out[to + x - step]);
    }
    return out;
  }
  for x in 0..row {
    let left = if (x >= step) { out[to + x - step] as i32 } else { 0 };
    let above = if (to > 0) { out[to + x - row] as i32 } else { 0 };
    let corner = if (to > 0 && x >= step) { out[to + x - row - step] as i32 } else { 0 };
    let add = if (kind == 3u8) { (left + above) / 2 } else if (kind == 4u8) { paeth(left, above, corner) } else { 0 };
    out = out.with(to + x, (data[from + x] as i32 + add & 255) as u8);
  }
  return out;
}

// The data without the TIFF predictor: each sample is the sum of the
// samples before it in its row. A sample has `bytes` bytes, 1 or 2.
function tiff_rows(own data: u8[], row: i32, colors: i32, bytes: i32): u8[] {
  let step = colors * bytes;
  let rows = data.len() / row;
  for y in 0..rows {
    let x = y * row + step;
    while (x + bytes <= (y + 1) * row) {
      if (bytes == 1) {
        data = data.with(x, (data[x] as i32 + data[x - step] as i32 & 255) as u8);
      } else {
        let sum = (data[x] as i32 << 8 | data[x + 1] as i32) + (data[x - step] as i32 << 8 | data[x - step + 1] as i32);
        data = data.with(x, (sum >> 8 & 255) as u8).with(x + 1, (sum & 255) as u8);
      }
      x += bytes;
    }
  }
  return data;
}

// The number of bytes of a row of `columns` samples of `colors` colors
// and `bits` bits, or 0 for a size that is not valid.
function row_bytes(colors: i32, bits: i32, columns: i32): i32 {
  if (colors < 1 || colors > 64 || bits < 1 || bits > 16 || columns < 1) {
    return 0;
  }
  let row = (columns as i64 * ((colors * bits) as i64) + 7i64) / 8i64;
  return if (row > LIMIT as i64) { 0 } else { row as i32 };
}

// `data` without the predictor that the parameters `parms` of its filter
// name.
function unpredicted(own data: u8[], parms: pdf.Object, at: i32): Result[u8[], ReadError] {
  let predictor = int_of(get(parms, "Predictor"), 1);
  if (predictor <= 1) {
    return Ok(data);
  }
  let colors = int_of(get(parms, "Colors"), 1);
  let bits = int_of(get(parms, "BitsPerComponent"), 8);
  let row = row_bytes(colors, bits, int_of(get(parms, "Columns"), 1));
  if (row == 0) {
    return Err(bad(at, "a predictor has a size that is not valid"));
  }
  if (predictor >= 10) {
    return Ok(png_rows(data, row, (colors * bits + 7) / 8));
  }
  if (predictor != 2 || bits != 8 && bits != 16) {
    return Err(bad(at, "a predictor is not supported"));
  }
  return Ok(tiff_rows(data, row, colors, bits / 8));
}

// The long name of the filter `name`. Each long name has more than 3
// bytes.
function long_name(name: string): string {
  if (name.len() > 3) {
    return name;
  }
  match (name) {
    "Fl" => {
      return "FlateDecode";
    },
    "LZW" => {
      return "LZWDecode";
    },
    "A85" => {
      return "ASCII85Decode";
    },
    "AHx" => {
      return "ASCIIHexDecode";
    },
    "RL" => {
      return "RunLengthDecode";
    },
    "DCT" => {
      return "DCTDecode";
    },
    "CCF" => {
      return "CCITTFaxDecode";
    },
    _ => {
      return name;
    }
  }
}

// Whether the filter with the long name `name` is an image filter, which
// the module does not decode.
function is_codec(name: string): boolean {
  return name == "DCTDecode" || name == "JPXDecode" || name == "CCITTFaxDecode" || name == "JBIG2Decode";
}

// `input` after the filter with the long name `name`, which has no
// parameters.
function unpacked(name: string, input: [u8], limit: i32, at: i32): Result[u8[], ReadError] {
  if (name == "ASCII85Decode") {
    return ascii85(input, at);
  }
  if (name == "ASCIIHexDecode") {
    return ascii_hex(input, at);
  }
  if (name == "RunLengthDecode") {
    return run_length(input, limit, at);
  }
  return Err(bad(at, "the filter " + name + " is not supported"));
}

// `input` after the filter with the long name `name` and the parameters
// `parms`, and whether the data of the filter is damaged.
function filtered(name: string, input: [u8], parms: pdf.Object, limit: i32, at: i32): Result[(u8[], boolean), ReadError] {
  if (name == "FlateDecode") {
    let (out, damaged) = inflated(input, limit, at)?;
    return Ok((unpredicted(out, parms, at)?, damaged));
  }
  if (name == "LZWDecode") {
    return Ok((unpredicted(lzw(input, int_of(get(parms, "EarlyChange"), 1) != 0, limit, at)?, parms, at)?, false));
  }
  return Ok((unpacked(name, input, limit, at)?, false));
}
```

### Streams

```fern
<<streams>>=
// The bytes of a stream after its filters. `codec` is the name of the
// image filter that the bytes still have, or the empty text. `damaged` is
// true when a filter came to damaged data: `bytes` then has only the
// bytes before the damage.
pub struct Data { bytes: u8[], codec: string, damaged: boolean }

// The range of the bytes of the stream with the dictionary `dict`, whose
// first byte is at `from`.
function (d: Document) range(dict: [pdf.Entry], from: i32): Option[(i32, i32)] {
  let b = d.bytes;
  if (from > b.len()) {
    return None;
  }
  let length = int_of(d.resolved(value(dict, "Length")), -1);
  if (length >= 0 && length <= b.len() - from && keyword(b, spaces(b, from + length), "endstream")) {
    return Some((from, from + length));
  }
  let end = find(b, from, "endstream");
  if (end < 0) {
    return None;
  }
  // The end of the line before the keyword is not data.
  if (end > from && b[end - 1] == 10u8) {
    end -= 1;
  }
  if (end > from && b[end - 1] == 13u8) {
    end -= 1;
  }
  return Some((from, end));
}

// The long names of the filters of a stream, and the parameters of each.
function (d: Document) filters(dict: [pdf.Entry]): (string[], pdf.Object[]) {
  let names: string[] = [];
  let parms: pdf.Object[] = [];
  let filter = d.resolved(value(dict, "Filter"));
  let given = d.resolved(value(dict, "DecodeParms"));
  if let pdf.List(items) = filter {
    for k in 0..items.len() {
      names = names.append(long_name(name_of(d.resolved(items[k]))));
      if let pdf.List(each) = given {
        parms = parms.append(if (k < each.len()) { d.resolved(each[k]) } else { pdf.Null });
      } else {
        parms = parms.append(pdf.Null);
      }
    }
    return (names, parms);
  }
  if (name_of(filter) != "") {
    names = names.append(long_name(name_of(filter)));
    if let pdf.List(each) = given {
      parms = parms.append(if (each.len() > 0) { d.resolved(each[0]) } else { pdf.Null });
    } else {
      parms = parms.append(given);
    }
  }
  return (names, parms);
}

// The parameters `parms` with each value resolved.
function (d: Document) direct(parms: pdf.Object): pdf.Object {
  if let pdf.Dict(entries) = parms {
    let out: pdf.Entry[] = [];
    for e in entries {
      out = out.append(pdf.entry(e.key, d.resolved(e.value)));
    }
    return pdf.Dict(out);
  }
  return pdf.Null;
}

// The bytes `d.bytes[from:to]` of a stream with the dictionary `dict`
// after its filters, with `limit` bytes of output at most.
function (d: Document) decoded(dict: [pdf.Entry], from: i32, to: i32, limit: i32): Result[Data, ReadError] {
  let (names, parms) = d.filters(dict);
  if (names.len() == 0 || is_codec(names[0])) {
    if (to - from > limit) {
      return Err(bad(from, "the stream is above the limit"));
    }
    let raw: u8[] = [];
    return Ok(Data { bytes: raw.concat(d.bytes[from:to]), codec: if (names.len() == 0) { "" } else { names[0] }, damaged: false });
  }
  let (data, damaged) = filtered(names[0], d.bytes[from:to], d.direct(parms[0]), limit, from)?;
  for k in 1..names.len() {
    if (is_codec(names[k])) {
      return Ok(Data { bytes: data, codec: names[k], damaged: damaged });
    }
    let (out, bad_data) = filtered(names[k], data, d.direct(parms[k]), limit, from)?;
    data = out;
    damaged = damaged || bad_data;
  }
  return Ok(Data { bytes: data, codec: "", damaged: damaged });
}

// Whether the object `number` is a stream.
pub function (d: Document) is_stream(number: i32): boolean {
  if let Some(found) = d.indirect(number) {
    return found.data >= 0;
  }
  return false;
}

// The bytes of the stream of the object `number` after its filters, with
// `limit` bytes of output at most.
pub function (d: Document) stream_with_limit(number: i32, limit: i32): Result[Data, ReadError] {
  let Some(found) = d.indirect(number) else {
    return Err(bad(0, "the object is not in the file"));
  };
  let dict: pdf.Entry[] = [];
  if let pdf.Dict(entries) = found.object {
    dict = entries;
  }
  if (found.data < 0) {
    return Err(bad(0, "the object is not a stream"));
  }
  let Some((from, to)) = d.range(dict, found.data) else {
    return Err(bad(found.data, "a stream has no end"));
  };
  return d.decoded(dict, from, to, limit);
}

// The bytes of the stream of the object `number` after its filters.
pub function (d: Document) stream(number: i32): Result[Data, ReadError] {
  return d.stream_with_limit(number, d.limit);
}
```

### The cross-reference data

The keyword `startxref` near the end of the file gives the offset of the newest section. A section is a table or a stream. A table has the keyword `xref`, groups of entries, and a trailer dictionary. Each entry is an offset, a generation number, and `n` for an object or `f` for a free number.

A cross-reference stream is an indirect object. Its dictionary is the trailer. Each entry has three fields, whose widths in bytes are in `W`. The first field is the type: 0 for a free number, 1 for an offset, and 2 for an object in an object stream.

`Prev` of a trailer gives the offset of the section before. A file with a table can have `XRefStm`, which gives a stream with the entries of the objects in object streams.

```fern
<<cross-reference data>>=
// The places of the objects, and the trailer of the newest section. `most`
// is the limit of the numbers of the objects. `raw` is the number of bytes
// of the file that the sections can use, and `left` is the number of
// bytes that their filters can give.
struct Xref { places: Place[], trailer: pdf.Entry[], most: i32, raw: i64, left: i64 }

// `x` after a section that used `count` bytes of the file. An error when
// `raw` has less.
function (own x: Xref) used(count: i32, at: i32): Result[Xref, ReadError] {
  if (x.raw < count as i64) {
    return Err(bad(at, "the cross-reference data is too large"));
  }
  return Ok(Xref { ...x, raw: x.raw - count as i64 });
}

// `x` with the trailer `entries`, when it has none.
function (own x: Xref) with_trailer(entries: pdf.Entry[]): Xref {
  if (x.trailer.len() > 0) {
    return x;
  }
  return Xref { ...x, trailer: entries };
}

// `places` with `Unset` for each number below `count`.
function grown(own places: Place[], count: i32): Place[] {
  while (places.len() < count) {
    places = places.append(Unset);
  }
  return places;
}

// Whether the 20 bytes at `i` have the spaces of a table entry.
@inline
function entry_spaces(b: [u8], i: i32): boolean {
  return i + 20 <= b.len() && b[i + 10] == 32u8 && b[i + 16] == 32u8 && is_space(b[i + 18]) && is_space(b[i + 19]);
}

// The offset of the entry of 20 bytes at `i`, when the entry has the form
// that the format gives: 10 digits, a space, 5 digits, a space, `n` or
// `f`, and 2 bytes of white space. -1 for a different form, and 0 for a
// free entry.
@inline
function entry_offset(b: [u8], i: i32): i64 {
  if (!entry_spaces(b, i)) {
    return -1i64;
  }
  let n = 0i64;
  for k in 0..10 {
    let digit = b[i + k] - 48u8;
    if (digit > 9u8) {
      return -1i64;
    }
    n = n * 10i64 + digit as i64;
  }
  for k in 11..16 {
    if (b[i + k] - 48u8 > 9u8) {
      return -1i64;
    }
  }
  if (b[i + 17] == 110u8) {
    return n;
  }
  return if (b[i + 17] == 102u8) { 0i64 } else { -1i64 };
}

// The offset of the entry at `i`, which does not have the form of 20
// bytes, and the position after the entry. The offset is 0 for a free
// entry.
function loose_entry(b: [u8], i: i32): Result[(i64, i32), ReadError] {
  let Some((value, gen)) = count_at(b, i) else {
    return Err(bad(i, "a cross-reference table has an entry that is not valid"));
  };
  let Some((_, kind)) = count_at(b, spaces(b, gen)) else {
    return Err(bad(gen, "a cross-reference table has an entry that is not valid"));
  };
  let mark = spaces(b, kind);
  if (mark >= b.len()) {
    return Err(bad(mark, "a cross-reference table has no end"));
  }
  return Ok((if (b[mark] == 110u8) { value as i64 } else { 0i64 }, spaces(b, mark + 1)));
}

// `places` with the place of the offset `offset` for the object `n`. A
// number that has a place keeps it, because the newest section is read
// first. An object at the offset 0 is a free number.
@inline
function with_offset(own places: Place[], n: i32, offset: i64): Place[] {
  if (n >= places.len()) {
    return places;
  }
  if let Unset = places[n] {
    return places.with(n, if (offset > 0i64 && offset <= 2147483647i64) { At(offset as i32) } else { Free });
  }
  return places;
}

// `x` with the entries of the table whose first group is at `at`, and
// the position after the table.
function (own x: Xref) table(b: [u8], at: i32): Result[(Xref, i32), ReadError] {
  let Xref { places, trailer, most, raw, left } = x;
  let i = skip(b, at);
  while (!keyword(b, i, "trailer")) {
    let Some((first, after)) = count_at(b, i) else {
      return Err(bad(i, "a cross-reference table has no trailer"));
    };
    let Some((count, body)) = count_at(b, spaces(b, after)) else {
      return Err(bad(after, "a group of a cross-reference table has no count"));
    };
    i = spaces(b, body);
    // An entry has 18 bytes or more.
    let end = cmp.min(first as i64 + cmp.min(count as i64, ((b.len() - i) / 18) as i64), most as i64) as i32;
    places = grown(places, end);
    for k in 0..count {
      let offset = entry_offset(b, i);
      if (offset >= 0i64) {
        i += 20;
      } else {
        let (value, next) = loose_entry(b, i)?;
        offset = value;
        i = next;
      }
      places = with_offset(places, first + k, offset);
    }
    i = skip(b, i);
  }
  return Ok((Xref { places: places, trailer: trailer, most: most, raw: raw, left: left }, i + 7));
}

// The number of `width` bytes at `at`, the most significant byte first.
function field(data: [u8], at: i32, width: i32): i64 {
  let n = 0i64;
  for k in 0..width {
    n = n << 8i64 | data[at + k] as i64;
  }
  return n;
}

// The place that one entry of a cross-reference stream gives.
function place_of(kind: i64, second: i64, third: i64): Place {
  if (kind == 1i64 && second > 0i64 && second <= 2147483647i64) {
    return At(second as i32);
  }
  if (kind == 2i64 && second > 0i64 && second < OBJECTS as i64 && third >= 0i64 && third < OBJECTS as i64) {
    return In(second as i32, third as i32);
  }
  return Free;
}

// The integers of the array `o`, with -1 for an item that is not one.
function integers(o: pdf.Object): i32[] {
  let out: i32[] = [];
  if let pdf.List(items) = o {
    for item in items {
      out = out.append(int_of(item, -1));
    }
  }
  return out;
}

// `places` with the places of the objects `first` to `end`, from the
// entries at `at` of the data of a cross-reference stream. A number that
// has a place keeps it, because the newest section is read first.
function with_fields(own places: Place[], data: [u8], at: i32, first: i32, end: i32, widths: [i32]): Place[] {
  let (w0, w1, w2) = (widths[0], widths[1], widths[2]);
  let p = at;
  for n in first..end {
    if let Unset = places[n] {
      let kind = if (w0 == 0) { 1i64 } else { field(data, p, w0) };
      places = places.with(n, place_of(kind, field(data, p + w0, w1), field(data, p + w0 + w1, w2)));
    }
    p += w0 + w1 + w2;
  }
  return places;
}

// Whether a field of a cross-reference stream can have `width` bytes.
function is_width(width: i32): boolean {
  return width >= 0 && width <= 8;
}

// `x` with the entries of a cross-reference stream: its dictionary and
// its data after the filters.
function (own x: Xref) stream_entries(dict: [pdf.Entry], data: [u8], at: i32): Result[Xref, ReadError] {
  let widths = integers(value(dict, "W"));
  if (widths.len() != 3 || !is_width(widths[0]) || !is_width(widths[1]) || !is_width(widths[2])) {
    return Err(bad(at, "a cross-reference stream has widths that are not valid"));
  }
  let entry = widths[0] + widths[1] + widths[2];
  if (entry == 0) {
    return Err(bad(at, "a cross-reference stream has entries of no bytes"));
  }
  let groups = integers(value(dict, "Index"));
  if (groups.len() == 0) {
    groups = [0, int_of(value(dict, "Size"), 0)];
  }
  let Xref { places, trailer, most, raw, left } = x;
  let p = 0;
  let g = 0;
  while (g + 1 < groups.len()) {
    let first = groups[g];
    let count = groups[g + 1];
    if (first < 0 || count < 0) {
      return Err(bad(at, "a cross-reference stream has a group that is not valid"));
    }
    // The entries of the group that the data has.
    let present = cmp.min(count, (data.len() - p) / entry);
    let end = cmp.min(first as i64 + present as i64, most as i64) as i32;
    places = with_fields(grown(places, end), data, p, first, end, widths);
    p += present * entry;
    g += 2;
  }
  return Ok(Xref { places: places, trailer: trailer, most: most, raw: raw, left: left });
}

// The dictionary of the cross-reference stream at `at`, and `x` with
// its entries.
function (own x: Xref) stream_section(bytes: u8[], at: i32): Result[(Xref, pdf.Entry[]), ReadError] {
  let found = indirect_at(bytes, at)?;
  let dict: pdf.Entry[] = [];
  if let pdf.Dict(entries) = found.object {
    dict = entries;
  }
  if (found.data < 0 || name_of(value(dict, "Type")) != "XRef") {
    return Err(bad(at, "no cross-reference data is at the offset"));
  }
  // The keys of this stream are direct, so a document with no places reads
  // it.
  let alone = document(bytes, [], [], 0);
  let Some((from, to)) = alone.range(dict, found.data) else {
    return Err(bad(found.data, "a stream has no end"));
  };
  x = x.used(to - from, at)?;
  let (names, parms) = alone.filters(dict);
  let data: u8[] = [];
  data = data.concat(bytes[from:to]);
  for k in 0..names.len() {
    let (out, _) = filtered(names[k], data, parms[k], cmp.min(x.left, 2147483647i64) as i32, from)?;
    data = out;
    x = Xref { ...x, left: x.left - data.len() as i64 };
  }
  let next = x.stream_entries(dict, data, at)?;
  return Ok((next, dict));
}

// `x` with the entries of the section at `i`, which is a table or a
// stream, and the trailer of the section.
function (own x: Xref) section(bytes: u8[], i: i32): Result[(Xref, pdf.Entry[]), ReadError] {
  if (!keyword(bytes, i, "xref")) {
    return x.stream_section(bytes, i);
  }
  let (next, after) = x.table(bytes, i + 4)?;
  let (object, _) = object_at(bytes, after, 0)?;
  if let pdf.Dict(entries) = object {
    return Ok((next.used(after - i, i)?, entries));
  }
  return Ok((next.used(after - i, i)?, []));
}

// The places and the trailer that the sections of the file give, from the
// newest section at `start`.
function sections(bytes: u8[], start: i32, limit: i32): Result[Xref, ReadError] {
  let x = Xref { places: [], trailer: [], most: most_objects(bytes.len()), raw: budget(bytes.len()), left: limit as i64 };
  let todo: i32[] = [start];
  let done: i32[] = [];
  while (todo.len() > 0) {
    let at = todo[todo.len() - 1];
    todo = todo.take(todo.len() - 1);
    if (at < 0 || at >= bytes.len() || done.contains(at)) {
      continue;
    }
    if (done.len() >= 4096) {
      return Err(bad(at, "the file has too many sections of cross-reference data"));
    }
    done = done.append(at);
    let (next, trailer) = x.section(bytes, skip(bytes, at))?;
    x = next.with_trailer(trailer);
    // The stream of a file with a table and a stream comes before the
    // older section.
    let before = int_of(value(trailer, "Prev"), -1);
    if (before >= 0) {
      todo = todo.append(before);
    }
    let stream = int_of(value(trailer, "XRefStm"), -1);
    if (stream >= 0) {
      todo = todo.append(stream);
    }
  }
  return Ok(x);
}

// The places and the trailer of the file, from its keyword `startxref`.
function xref_of(bytes: u8[], limit: i32): Result[Xref, ReadError] {
  let word = find_last(bytes, "startxref");
  if (word < 0) {
    return Err(bad(bytes.len(), "the file has no startxref"));
  }
  let Some((start, _)) = count_at(bytes, spaces(bytes, word + 9)) else {
    return Err(bad(word, "startxref has no offset"));
  };
  return sections(bytes, start, limit);
}
```

### Object streams

The data of an object stream starts with a pair of integers for each of its `N` objects: the number of the object, and its offset from the byte at `First`. The objects have no `obj` and no `endobj`, and none of them is a stream.

```fern
<<object streams>>=
// The object stream with the data `data`, which names `count` objects
// before the byte `first`.
function pack_of(own data: u8[], count: i32, first: i32): Pack {
  let numbers: i32[] = [];
  let offsets: i32[] = [];
  let i = 0;
  for k in 0..count {
    let Some((n, after)) = count_at(data, spaces(data, i)) else {
      break;
    };
    let Some((offset, next)) = count_at(data, spaces(data, after)) else {
      break;
    };
    if (next > first || offset > data.len() - first) {
      break;
    }
    numbers = numbers.append(n);
    offsets = offsets.append(first + offset);
    i = next;
  }
  return Pack { data: data, numbers: numbers, offsets: offsets };
}

// What `open` can read of object streams: `raw` bytes of the file, and
// `left` bytes after the filters.
struct Budget { raw: i64, left: i64 }

// The head of the object stream `number`: its count of objects, the
// position of its first object, its dictionary, and the position of its
// data. `None` for an object that is not an object stream.
function (d: Document) pack_head(number: i32): Option[(i32, i32, pdf.Entry[], i32)] {
  let found = d.indirect(number)?;
  let count = int_of(get(found.object, "N"), -1);
  let first = int_of(get(found.object, "First"), -1);
  if (found.data < 0 || count < 0 || count >= OBJECTS || first < 0) {
    return None;
  }
  if let pdf.Dict(entries) = found.object {
    return Some((count, first, entries, found.data));
  }
  return None;
}

// The object stream of the object `number`, or `None`, and the budget
// after the read.
function (d: Document) pack(number: i32, own budget: Budget): (Option[Pack], Budget) {
  if (budget.raw <= 0i64 || budget.left <= 0i64) {
    return (None, budget);
  }
  let Some((count, first, dict, data)) = d.pack_head(number) else {
    return (None, budget);
  };
  let Some((from, to)) = d.range(dict, data) else {
    return (None, Budget { raw: budget.raw - (d.bytes.len() - data) as i64, left: budget.left });
  };
  let raw = budget.raw - (to - from) as i64;
  let Ok(got) = d.decoded(dict, from, to, cmp.min(budget.left, 2147483647i64) as i32) else {
    return (None, Budget { raw: raw, left: budget.left });
  };
  let after = Budget { raw: raw, left: budget.left - got.bytes.len() as i64 };
  if (got.codec != "" || first > got.bytes.len()) {
    return (None, after);
  }
  return (Some(pack_of(got.bytes, count, first)), after);
}

// The index of the object `number` in `p`: `index` when the object there
// has the number, or the result of a search of `steps` objects at most.
// -1 when the search does not find the number.
function (p: Pack) index_of(number: i32, index: i32, steps: i32): i32 {
  if (index >= 0 && index < p.numbers.len() && p.numbers[index] == number) {
    return index;
  }
  for k in 0..p.numbers.len().min(steps) {
    if (p.numbers[k] == number) {
      return k;
    }
  }
  return -1;
}

// `d` with each object stream that a place names. Each such place then
// has the index of its object stream in `d.packs`, and the index of its
// object there.
function (own d: Document) loaded(): Document {
  let places = d.places;
  let packs: Pack[] = [];
  // For each object: 0, or 1 plus the index of its object stream, or -1
  // for a stream that does not read.
  let known_of = __alloc_i32(places.len());
  let left = Budget { raw: budget(d.bytes.len()), left: d.limit as i64 };
  // The objects that the searches for a number can read.
  let steps = 4 * places.len() + 65536;
  for n in 0..places.len() {
    if let In(stream, k) = d.places[n] {
      let known = if (stream < places.len()) { known_of[stream] } else { -1 };
      if (known == 0) {
        known = -1;
        // An object stream is not in an object stream.
        if let At(_) = d.places[stream] {
          let (found, after) = d.pack(stream, left);
          left = after;
          if let Some(p) = found {
            packs = packs.append(p);
            known = packs.len();
          }
        }
        known_of = known_of.with(stream, known);
      }
      let at = -1;
      if (known > 0) {
        at = packs[known - 1].index_of(n, k, steps);
        if (at != k) {
          steps -= packs[known - 1].numbers.len().min(steps);
        }
      }
      places = places.with(n, if (at >= 0) { In(known - 1, at) } else { Free });
    }
  }
  return Document { ...d, places: places, packs: packs };
}
```

### Repair

Some files have cross-reference data with wrong offsets, and some have none. The objects are then found by a search. Each object starts with its number, its generation number and the keyword `obj`. A later object of one number is the newer one.

The search does not read the bytes of a stream as objects: it continues after `endstream`.

```fern
<<repair>>=
// What the search found: the places, a trailer, the number of a catalog,
// and the numbers of the object streams.
struct Found { places: Place[], trailer: pdf.Entry[], catalog: i32, streams: i32[] }

// `f` with the indirect object `got`, which is at `at`.
function (own f: Found) noted(got: Indirect, at: i32, most: i32): Found {
  if (got.number <= 0 || got.number >= most) {
    return f;
  }
  let places = f.places;
  while (places.len() <= got.number) {
    places = places.append(Unset);
  }
  let kind = name_of(get(got.object, "Type"));
  let trailer = f.trailer;
  if (kind == "XRef") {
    if let pdf.Dict(entries) = got.object {
      trailer = entries;
    }
  }
  let streams = f.streams;
  if (kind == "ObjStm" && got.data >= 0) {
    streams = streams.append(got.number);
  }
  return Found { places: places.with(got.number, At(at)), trailer: trailer, catalog: if (kind == "Catalog") { got.number } else { f.catalog }, streams: streams };
}

// The position where the search continues after the object `got`. The
// text of an object in a string or in a stream is not an object.
function after_object(b: [u8], got: Indirect): i32 {
  if (got.data < 0) {
    return got.next;
  }
  let end = find(b, got.data, "endstream");
  return if (end < 0) { b.len() } else { end + 9 };
}

// The trailer dictionary after the keyword `trailer` at `i`, when it has
// a `Root` that is a reference.
function trailer_at(b: [u8], i: i32): Option[pdf.Entry[]] {
  if let Ok((object, _)) = object_at(b, i + 7, 0) {
    if let pdf.Dict(entries) = object {
      if let pdf.Ref(_) = value(entries, "Root") {
        return Some(entries);
      }
    }
  }
  return None;
}

// The position of the first byte at or after `at` that is not a digit.
function after_digits(b: [u8], at: i32): i32 {
  let i = at;
  while (i < b.len() && is_digit(b[i])) {
    i += 1;
  }
  return i;
}

// Whether a number can start at `i`: a digit that has no regular byte
// before it.
function number_start(b: [u8], i: i32): boolean {
  return is_digit(b[i]) && (i == 0 || !is_regular(b[i - 1]));
}

// The objects that a search through the file finds.
function searched(b: [u8]): Found {
  let f = Found { places: [], trailer: [], catalog: 0, streams: [] };
  let most = most_objects(b.len());
  // The bytes that the search can read in objects that do not parse. With
  // no bytes left, the search continues after such an object.
  let waste = 8i64 * (b.len() as i64) + 65536i64;
  let i = 0;
  while (i < b.len()) {
    if (number_start(b, i)) {
      let next = i + 1;
      if let Some(_) = header_at(b, i) {
        match (indirect_at(b, i)) {
          Ok(got) => {
            next = after_object(b, got);
            f = f.noted(got, i, most);
          },
          Err(e) => {
            waste -= (e.offset - i) as i64;
            if (waste < 0i64) {
              next = next.max(e.offset);
            }
          }
        }
      }
      i = after_digits(b, next);
    } else if (keyword(b, i, "trailer")) {
      if let Some(entries) = trailer_at(b, i) {
        f = Found { ...f, trailer: entries };
      }
      i += 7;
    } else {
      i += 1;
    }
  }
  return f;
}

// What the object streams of a search give: the places, and the number of
// a catalog. With `wanted`, the search for a catalog reads the objects.
struct Claims { places: Place[], catalog: i32, wanted: boolean }

// `c` with the objects of the object stream `p`, which is the object
// `stream`. An object that the search found in the file keeps its place.
function (own c: Claims) with_pack(p: Pack, stream: i32, most: i32): Claims {
  let places = c.places;
  let catalog = c.catalog;
  for k in 0..p.numbers.len() {
    let n = p.numbers[k];
    if (n <= 0 || n >= most) {
      continue;
    }
    places = grown(places, n + 1);
    if let Unset = places[n] {
      places = places.with(n, In(stream, k));
      if (c.wanted && catalog == 0 && p.is_catalog(k)) {
        catalog = n;
      }
    }
  }
  return Claims { places: places, catalog: catalog, wanted: c.wanted };
}

// Whether the object at the index `k` of the object stream is a catalog.
function (p: Pack) is_catalog(k: i32): boolean {
  if let Ok((object, _)) = object_at(p.data, p.offsets[k], 0) {
    return name_of(get(object, "Type")) == "Catalog";
  }
  return false;
}

// The document that a search through the file gives.
function repaired(bytes: u8[], limit: i32): Result[Document, ReadError] {
  let f = searched(bytes);
  let d = document(bytes, f.places, f.trailer, limit);
  let most = most_objects(bytes.len());
  let left = Budget { raw: budget(bytes.len()), left: limit as i64 };
  let rooted = false;
  if let pdf.Ref(_) = value(f.trailer, "Root") {
    rooted = true;
  }
  let c = Claims { places: f.places, catalog: f.catalog, wanted: !rooted };
  for stream in f.streams {
    let (found, after) = d.pack(stream, left);
    left = after;
    if let Some(p) = found {
      c = c.with_pack(p, stream, most);
    }
  }
  if (rooted) {
    return Ok(Document { ...d, places: c.places });
  }
  if (c.catalog == 0) {
    return Err(bad(0, "the file has no catalog"));
  }
  return Ok(Document { ...d, places: c.places, trailer: [pdf.entry("Root", pdf.Ref(c.catalog))] });
}
```

### Pages

The catalog names the root of the page tree. A node has `Kids`, and a page does not. `Resources`, `MediaBox`, `CropBox` and `Rotate` of a node apply to each page below it that does not have the key.

A file of 20,000 pages can have them all below one node. `open` then reads that one node. It keeps the number of the object of each page, and the values of the node above each page. `page` reads the object of one page.

```fern
<<pages>>=
// The box of the array `o`, or `otherwise`.
function (d: Document) box_of(o: pdf.Object, otherwise: Box): Box {
  let sides: f64[] = [];
  if let pdf.List(items) = d.resolved(o) {
    for item in items {
      if let Some(x) = real_of(d.resolved(item)) {
        sides = sides.append(x);
      }
    }
  }
  if (sides.len() != 4) {
    return otherwise;
  }
  return Box { left: sides[0].min(sides[2]), bottom: sides[1].min(sides[3]), right: sides[0].max(sides[2]), top: sides[1].max(sides[3]) };
}

// The numbers of the content streams of a page.
function (d: Document) content_numbers(o: pdf.Object): i32[] {
  let out: i32[] = [];
  if let pdf.Ref(n) = o {
    if let pdf.List(items) = d.resolved(o) {
      return d.content_numbers(pdf.List(items));
    }
    return [n];
  }
  if let pdf.List(items) = o {
    for item in items {
      if let pdf.Ref(n) = item {
        out = out.append(n);
      }
    }
  }
  return out;
}

// `value` when it is not `Null`, and `otherwise` when it is.
function or_else(value: pdf.Object, otherwise: pdf.Object): pdf.Object {
  if let pdf.Null = value {
    return otherwise;
  }
  return value;
}

// The values of the node `node`, and those of `above` for each key that
// the node does not have.
function merged(node: pdf.Object, above: Above): Above {
  return Above {
    resources: or_else(get(node, "Resources"), above.resources),
    media: or_else(get(node, "MediaBox"), above.media),
    crop: or_else(get(node, "CropBox"), above.crop),
    rotate: or_else(get(node, "Rotate"), above.rotate),
  };
}

// The pages that the walk of the tree found. `seen` has 1 for each
// object that is in the tree.
struct Tree { leaves: i32[], groups: i32[], aboves: Above[], seen: u8[] }

// `t` with the page of the object `number` below the node of `group`.
function (own t: Tree) with_leaf(number: i32, group: i32): Tree {
  return Tree { leaves: t.leaves.append(number), groups: t.groups.append(group), aboves: t.aboves, seen: t.seen.with(number, 1u8) };
}

// Whether the walk can take the object of the reference `o`: its number,
// or 0 for an object that is not a reference, that is not in the file,
// or that is in the tree.
function (t: Tree) fresh(o: pdf.Object): i32 {
  if let pdf.Ref(n) = o {
    if (n > 0 && n < t.seen.len() && t.seen[n] == 0u8) {
      return n;
    }
  }
  return 0;
}

// `t` with the pages at and below the object `number`, which is below
// the node of `group`.
function (d: Document) below(own t: Tree, number: i32, group: i32, depth: i32): Tree {
  let node = d.object(number);
  let kids: pdf.Object[] = [];
  if let pdf.List(items) = d.get(node, "Kids") {
    kids = items;
  } else {
    if let pdf.Dict(_) = node {
      return t.with_leaf(number, group);
    }
    return Tree { ...t, seen: t.seen.with(number, 1u8) };
  }
  t = Tree { leaves: t.leaves, groups: t.groups, aboves: t.aboves.append(merged(node, t.aboves[group])), seen: t.seen.with(number, 1u8) };
  let here = t.aboves.len() - 1;
  // A node whose count is the number of its kids has only pages below
  // it, so the walk does not read them.
  let only_pages = int_of(d.get(node, "Count"), -1) == kids.len();
  for kid in kids {
    let n = t.fresh(kid);
    if (n > 0) {
      if (only_pages) {
        t = t.with_leaf(n, here);
      } else if (depth < DEPTH) {
        t = d.below(t, n, here, depth + 1);
      }
    }
  }
  return t;
}

// `d` with its pages.
function (own d: Document) paged(): Document {
  let none = Above { resources: pdf.Null, media: pdf.Null, crop: pdf.Null, rotate: pdf.Null };
  let t = Tree { leaves: [], groups: [], aboves: [none], seen: __alloc_u8(d.places.len()) };
  let root = t.fresh(get(d.catalog(), "Pages"));
  if (root > 0) {
    t = d.below(t, root, 0, 0);
  }
  return Document { ...d, leaves: t.leaves, groups: t.groups, aboves: t.aboves };
}

// The number of the pages of the document.
pub function (d: Document) page_count(): i32 {
  return d.leaves.len();
}

// The page at the index `index`, from 0. `None` for an index that is not
// of a page.
pub function (d: Document) page(index: i32): Option[Page] {
  if (index < 0 || index >= d.leaves.len()) {
    return None;
  }
  let number = d.leaves[index];
  let node = d.object(number);
  let values = merged(node, d.aboves[d.groups[index]]);
  let media = d.box_of(values.media, Box { left: 0.0, bottom: 0.0, right: 612.0, top: 792.0 });
  let crop = d.box_of(values.crop, media);
  let inside = Box { left: crop.left.max(media.left), bottom: crop.bottom.max(media.bottom), right: crop.right.min(media.right), top: crop.top.min(media.top) };
  if (inside.right <= inside.left || inside.top <= inside.bottom) {
    inside = media;
  }
  let turn = int_of(d.resolved(values.rotate), 0) % 360;
  if (turn < 0) {
    turn += 360;
  }
  return Some(Page {
    number: number,
    media: media,
    crop: inside,
    rotate: if (turn % 90 == 0) { turn } else { 0 },
    resources: d.resolved(values.resources),
    contents: d.content_numbers(get(node, "Contents")),
  });
}

// The bytes of the content of a page: its content streams after their
// filters, with a line feed between two streams.
pub function (d: Document) contents(p: Page): Result[u8[], ReadError] {
  let out: u8[] = [];
  for k in 0..p.contents.len() {
    let got = d.stream_with_limit(p.contents[k], d.limit - out.len())?;
    if (got.codec != "") {
      return Err(bad(0, "a content stream has the filter " + got.codec));
    }
    if (k > 0 && out.len() < d.limit) {
      out = out.append(10u8);
    }
    out = out.concat(got.bytes);
  }
  return Ok(out);
}
```

### Content

The operands of an operation come before its operator. The operator is a keyword, for example `Tj` or `re`. The keywords `true`, `false` and `null` are operands.

An inline image does not have that form. The operator `BI` starts the keys of the image, with no `<<`. The operator `ID` ends the keys, and the bytes of the image follow one white-space byte. The operator `EI` ends the bytes. `operation_at` gives the full image as one operation.

```fern
<<content>>=
// One operation of a content stream: its operator, its operands, and the
// position after it.
pub struct Operation { operator: string, operands: pdf.Object[], next: i32 }

// The position after the regular characters at `at`.
function word_end(b: [u8], at: i32): i32 {
  let i = at;
  while (i < b.len() && is_regular(b[i])) {
    i += 1;
  }
  return i;
}

// The keys of the inline image whose first key is at or after `at`, and
// the position after the `ID` that ends them. The keys stop at a byte
// that starts no key.
function image_keys(b: [u8], at: i32): (pdf.Entry[], i32) {
  let entries: pdf.Entry[] = [];
  let i = skip(b, at);
  while (i < b.len() && b[i] == 47u8) {
    let (key, after) = name_at(b, i + 1);
    let Ok((value, next)) = object_at(b, after, 0) else {
      return (entries, after);
    };
    entries = entries.append(pdf.entry(key, value));
    i = skip(b, next);
  }
  return (entries, if (keyword(b, i, "ID")) { i + 2 } else { i });
}

// The position of the `EI` that ends the image bytes at `from`, or the
// length of `b`.
function image_end(b: [u8], from: i32): i32 {
  let i = from;
  loop {
    i = find(b, i, "EI");
    if (i < 0) {
      return b.len();
    }
    if (i > 0 && is_space(b[i - 1]) && (i + 2 >= b.len() || is_space(b[i + 2]))) {
      return i;
    }
    i += 2;
  }
}

// The operation of the inline image whose `BI` ends at `at`.
function image_at(b: [u8], at: i32): Operation {
  let (entries, after) = image_keys(b, at);
  let from = if (after < b.len() && is_space(b[after])) { after + 1 } else { after };
  let end = image_end(b, from);
  let last = if (end > from && end < b.len()) { end - 1 } else { end };
  let data: u8[] = [];
  return Operation { operator: "BI", operands: [pdf.Dict(entries), pdf.Text(data.concat(b[from:last.max(from)]))], next: (end + 2).min(b.len()) };
}

// Whether an operand can start with the byte `c`.
function starts_operand(c: u8): boolean {
  return c == 47u8 || c == 40u8 || c == 60u8 || c == 91u8 || starts_number(c);
}

// The operand at `i` and the position after it. `None` for bytes that
// are not an operand: `next` is then the position to continue from.
function operand_at(b: [u8], i: i32): (Option[pdf.Object], i32) {
  match (object_at(b, i, 0)) {
    Ok((value, next)) => {
      return (Some(value), next);
    },
    Err(e) => {
      return (None, e.offset.max(i + 1));
    }
  }
}

// The operation at or after `at`, or `None` when no operator is there.
pub function operation_at(content: [u8], at: i32): Option[Operation] {
  let operands: pdf.Object[] = [];
  let i = skip(content, at.max(0));
  while (i < content.len()) {
    let end = word_end(content, i);
    if (starts_operand(content[i]) || keyword(content, i, "true") || keyword(content, i, "false") || keyword(content, i, "null")) {
      let (value, next) = operand_at(content, i);
      if let Some(operand) = value {
        operands = operands.append(operand);
      }
      i = skip(content, next);
    } else if (end == i) {
      i = skip(content, i + 1);
    } else if (end == i + 2 && at_word(content, i, "BI")) {
      return Some(image_at(content, end));
    } else {
      return Some(Operation { operator: name_text(content[i:end]), operands: operands, next: end });
    }
  }
  return None;
}
```

### `open`

```fern
<<open>>=
// Whether the catalog of `d` is a dictionary.
function (d: Document) has_catalog(): boolean {
  if let pdf.Dict(_) = d.catalog() {
    return true;
  }
  return false;
}

// The document of the cross-reference data of the file.
function listed(bytes: u8[], limit: i32): Result[Document, ReadError] {
  let x = xref_of(bytes, limit)?;
  return Ok(document(bytes, x.places, x.trailer, limit).loaded());
}

// The document of the bytes of a PDF file.
pub function open(bytes: u8[]): Result[Document, ReadError] {
  return open_with_limit(bytes, LIMIT);
}

// The document of the bytes of a PDF file, with the limit `limit` in the
// place of `LIMIT`.
pub function open_with_limit(bytes: u8[], limit: i32): Result[Document, ReadError] {
  let d = document(bytes, [], [], limit);
  let good = false;
  if let Ok(found) = listed(bytes, limit) {
    good = found.has_catalog();
    d = found;
  }
  if (!good) {
    let found = repaired(bytes, limit)?;
    d = found.loaded();
    if (!d.has_catalog()) {
      return Err(bad(0, "the file has no catalog"));
    }
  }
  if let pdf.Null = value(d.trailer, "Encrypt") {
    return Ok(d.paged());
  }
  return Err(bad(0, "the file is encrypted"));
}
```

### Text

A text string is in one of three encodings. The bytes 254 and 255 start UTF-16 with the most significant byte first. The bytes 239, 187 and 191 start UTF-8. Each other string is in PDFDocEncoding, which is Latin-1 with different characters at 24 to 31 and at 128 to 160.

```fern
<<text>>=
// The characters of PDFDocEncoding from 128 to 160.
const HIGH: i32[] = [0x2022, 0x2020, 0x2021, 0x2026, 0x2014, 0x2013, 0x0192, 0x2044, 0x2039, 0x203a, 0x2212, 0x2030, 0x201e, 0x201c, 0x201d, 0x2018, 0x2019, 0x201a, 0x2122, 0xfb01, 0xfb02, 0x0141, 0x0152, 0x0160, 0x0178, 0x017d, 0x0131, 0x0142, 0x0153, 0x0161, 0x017e, 0xfffd, 0x20ac];

// The characters of PDFDocEncoding from 24 to 31.
const LOW: i32[] = [0x02d8, 0x02c7, 0x02c6, 0x02d9, 0x02dd, 0x02db, 0x02da, 0x02dc];

// `out` and then the character with the code point `cp`. A code point
// that is not a character gives U+FFFD.
function with_char(own out: char[], cp: i32): char[] {
  if let Some(c) = utf8.char_from_i32(cp) {
    return out.append(c);
  }
  if let Some(c) = utf8.char_from_i32(0xfffd) {
    return out.append(c);
  }
  return out;
}

// The characters of UTF-16 bytes, the most significant byte first.
function utf16(bytes: [u8]): char[] {
  let out: char[] = [];
  let i = 0;
  while (i + 1 < bytes.len()) {
    let unit = bytes[i] as i32 << 8 | bytes[i + 1] as i32;
    i += 2;
    if (unit >= 0xd800 && unit < 0xdc00 && i + 1 < bytes.len()) {
      let low = bytes[i] as i32 << 8 | bytes[i + 1] as i32;
      if (low >= 0xdc00 && low < 0xe000) {
        unit = 0x10000 + (unit - 0xd800 << 10) + (low - 0xdc00);
        i += 2;
      }
    }
    out = with_char(out, unit);
  }
  return out;
}

// The code point of the byte `b` in PDFDocEncoding.
function doc_char(b: i32): i32 {
  if (b >= 24 && b < 32) {
    return LOW[b - 24];
  }
  if (b >= 128 && b <= 160) {
    return HIGH[b - 128];
  }
  return if (b == 173) { 0xfffd } else { b };
}

// The text of a text string of PDF.
pub function text(bytes: [u8]): string {
  if (bytes.len() >= 2 && bytes[0] == 254u8 && bytes[1] == 255u8) {
    return utf8.encode_all(utf16(bytes[2:bytes.len()]));
  }
  if (bytes.len() >= 3 && bytes[0] == 239u8 && bytes[1] == 187u8 && bytes[2] == 191u8) {
    return utf8.from_bytes_lossy(bytes[3:bytes.len()]);
  }
  let out: char[] = [];
  for b in bytes {
    out = with_char(out, doc_char(b as i32));
  }
  return utf8.encode_all(out);
}

// The text of the key `key` of the information dictionary.
function (d: Document) info_text(key: string): string {
  if let pdf.Text(bytes) = d.get(value(d.trailer, "Info"), key) {
    return text(bytes);
  }
  return "";
}

// The title, the author and the creator of the document. A key that the
// file does not have gives the empty text.
pub function (d: Document) info(): pdf.Info {
  return pdf.Info { title: d.info_text("Title"), author: d.info_text("Author"), creator: d.info_text("Creator") };
}
```
