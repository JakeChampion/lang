# A reader of PDF files

This module reads the objects, the streams and the pages of a PDF file. It uses the `Object` type of `std/pdf`, which writes PDF files.

## Model

A PDF file is a list of *indirect objects*, each with a number. The *cross-reference data* at the end of the file gives the place of each object. `open(bytes)` reads that data and gives a `Document`. It does not parse the objects: `Document.object(number)` parses one object when the caller asks for it.

A place is an offset in the file, or an index in an *object stream*. An object stream is a stream that holds many small objects, and a filter compresses them together. `open` decodes each object stream one time.

A *stream* is a dictionary and bytes. `Document.object` gives the dictionary of a stream. `Document.stream(number)` gives its bytes after its filters, as a `Data`. An image filter stays: `Data.codec` then names it, and the bytes are those of the image format.

A value in an object can be a reference to an indirect object. `Document.resolved(o)` gives the object of a reference, and `Document.get(o, key)` gives a resolved value of a dictionary. `get(o, key)` reads a dictionary and resolves nothing.

The pages of a document are the leaves of a tree, and a node of the tree gives some values to the pages below it. `open` reads the nodes of the tree, and it does not read the pages. `Document.page_count()` is the number of the pages. `Document.page(index)` reads one page and gives a `Page`: its boxes, its rotation, its resources and the numbers of its content streams. `Document.contents(page)` gives the bytes of the content of a page.

The *content* of a page is a list of operations. An operation is its operands and then its operator. `Document.contents(page)` gives the bytes of the content, and `operation_at(content, at)` reads one operation. `std/pdf/text` reads the text of a page from its operations.

`text(bytes)` gives the text of a text string, for example a title. `Document.info()` gives the title, the author and the creator. `Document.language()` gives the language of the text of the document, which is the `Lang` of the catalog.

The *outline* of a document is the list of its parts, which a reader shows as bookmarks. `Document.outline()` gives its items as a list of `Heading`: the title of each, its depth, and the index of its page.

An *annotation* is a mark on a page that is not a part of its content: a link, a note, or a field of a form. `Document.annotations(page)` gives the annotations of a page as a list of `Annotation`. Each has its kind, its rectangle, its flags, and the number of the stream of its appearance.

A *link* is an annotation that goes to a place when a person selects it. `Document.links(page)` gives the links of a page as a list of `Link`. Each has its rectangle and its `Target`: the index of a page of the document, or an address.

*Optional content* is content that a reader can show or hide: a layer of a drawing, or the text of one language. A *group* is one such part. `Document.layers()` gives the state of each group as a reader starts with it. `Document.shows(layers, value)` tells whether content with that `OC` value shows.

An *encrypted* file has strings and streams that a cipher changed, and the key of the cipher comes from a password. Many encrypted files have the empty password: `open` reads them. `open_with(bytes, options)` takes a password in its `Options`. `Document.object` then gives strings that are decrypted, and `Document.stream` decrypts a stream before its filters.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- `open` reads cross-reference tables, cross-reference streams and the files that have the two. It follows each older section of a file that was saved more than one time. The newest place of an object is its place.
- When the cross-reference data is bad or gives no catalog, `open` finds the objects by a search for `obj` through the file. It then also reads the object streams that it finds.
- `open` reads a file that the standard security handler encrypts with the revisions 2 to 6: RC4 with a key of 40 to 128 bits, AES with a key of 128 bits, and AES with a key of 256 bits. A file with a different security handler gives an error.
- The password of `Options` is the user password or the owner password. When it does not open the file, the `password` field of the `ReadError` is true. A caller can then ask for a password and call `open_with` again.
- A password of the revisions 2 to 4 is tried as UTF-8 bytes and as Latin-1 bytes. A password of the revisions 5 and 6 is the UTF-8 bytes of the text. The module does not apply the SASLprep profile to it.
- `Document.permissions()` gives the permission flags of an encrypted file. The module does not apply them: the caller decides what the flags stop.
- The module does not check the `Perms` entry of the revisions 5 and 6.
- AES data has no check of its integrity. Data with no whole block gives no bytes, and padding that is not correct stays in the data.
- The generation number of a reference is not kept.
- `Document.object` gives `Null` for a number with no object, and for an object that does not parse. PDF gives a reference to such an object the value null.
- An object nests arrays and dictionaries 100 deep at most. `Document.resolved` follows 32 references at most.
- `Document.stream` decodes the filters `FlateDecode`, `LZWDecode`, `ASCII85Decode`, `ASCIIHexDecode`, `RunLengthDecode`, `CCITTFaxDecode` and `JBIG2Decode`, and their short names. It applies the PNG predictors and the TIFF predictor of 8 and of 16 bits.
- `Document.stream` stops at `DCTDecode` and `JPXDecode`. `Data.codec` has the long name of that filter. It is empty when all the filters are done. `Document.codec_with_cost(dict)` gives that name from the dictionary of a stream, before a read of its bytes.
- A `JBIG2Decode` stream gives the rows of an image of `Width` by `Height` pixels, from the page that `std/jbig2` reads. A 0 bit is a black pixel. The `JBIG2Globals` parameter names the stream of the shared segments. A pixel that the page does not have is white, and a page with more pixels than the image is an error.
- The module does not read the `JBIG2Decode` filter of an object stream, of an inline image, or of the shared segments of a different stream.
- A `CCITTFaxDecode` stream gives the rows that `std/fax` reads, with the `K`, `Columns`, `Rows`, `EncodedByteAlign` and `BlackIs1` parameters. Damaged data gives the rows before the damage, and `Data.damaged` is true. The module does not read the `EndOfLine`, `EndOfBlock` and `DamagedRowsBeforeError` parameters: `std/fax` reads data with and without the codes that those parameters tell of.
- A `FlateDecode` stream with a bad checksum, with bytes after its end, or with no zlib header decodes. A stream with no bytes gives no bytes.
- A `FlateDecode` stream with damaged data gives the bytes before the damage, and `Data.damaged` is true. A stream that gives no byte before the damage is an error.
- The length of a stream comes from its `Length` key. When the keyword `endstream` is not at that length, the stream goes to the first `endstream`.
- `Document.stream` gives an error for output above `LIMIT` bytes, which is 256 MiB. `Document.stream_with_limit` takes a different limit. The `limit` of the `Options` of `open_with` gives the document a limit that is not `LIMIT`.
- `Document.object_with_cost`, `resolved_with_cost`, `get_with_cost` and `stream_with_cost` also give the cost of the read. The cost is the count of the bytes of each indirect object that the read parsed, and 1 for each of those objects. `get_with_cost` adds the count of the entries of the dictionary. `stream_with_cost` adds the bytes of the stream before its filters, and the bytes that each filter made. A filter that gives an error also made bytes. The `JBIG2Decode` filter also adds the work that `std/jbig2` gives for it, which is four times the pixels of the image for data with an error. A caller with a budget of work for one page takes that cost from its budget.
- The cost of an object includes the bytes after it that the reader looked at: white space, comments, and two numbers that can be a reference.
- A caller that resolves the items of an array uses `resolved_within(item, spent)`. It gives `Null` for a reference when the reads before it cost more than the limit of the document. Thus one array cannot make the module read the file again without an end.
- `Document.contents` gives an error when its reads cost more than two times the limit of the document and 65536 more. `stream_with_cost` stops at the same cost, before the next filter.
- `open` has two budgets for the cross-reference data, and two for the object streams. The sections together use two times the length of the file at most, and their filters give `LIMIT` bytes at most. The same is true for the object streams. An object stream that a budget does not let `open` read gives no objects.
- The number of an object is below the length of the file in bytes, or below 65536 for a small file, and below 8388608. `open` does not keep an object with a number above that.
- The time of `open` is in proportion to the length of the file and to its limit. This is true also for a file that is made to be slow.
- A page with no `MediaBox` has a box of 612 by 792 points. The crop box of a page is in its media box. The rotation is 0, 90, 180 or 270.
- The `unit` of a page is its `UserUnit`: the count of points in one unit of its boxes and of its content. A point is 1/72 of an inch. A page does not get the number from a node above it. A page with no such number above 0 has the unit 1.
- An object is one page at most. A tree with a loop does not repeat a page.
- A node whose `Count` is the number of its `Kids` has only pages below it, and `open` does not read those objects. `Document.page` reads the object of a page as a page, also when the object is not one.
- `operation_at` reads content that has errors. An operand with an error is not an operand of the operation, and the next operand or operator starts at the byte of the error. A string, an array or a dictionary with no end stops the content.
- An inline image is the operation `BI`. Its operands are the dictionary of the image and the bytes of the image. The bytes go to the first `EI` that has white space before it and after it.
- `image_dict(keys)` gives the dictionary of an inline image with the long name of each short key, for example `Width` for `W`. `Document.image_data(dict, bytes, limit)` gives the bytes of the image after the filters of that dictionary, and the cost of the work.
- `text` reads UTF-16 with a byte order mark, UTF-8 with a byte order mark, and PDFDocEncoding.
- `Document.outline` gives the items in the order of a reader: an item, then the items below it, then the item after it. The depth of an item at the top is 0.
- The page of an item comes from its `Dest`, or from the `D` of its action when the action has the type `GoTo`. The first value of a destination is a reference to a page, or the index of a page.
- A destination can be a name or a string. The module finds it in the `Dests` name tree of the catalog, and then in the `Dests` dictionary of the catalog. The value there is the destination, or a dictionary with the destination as its `D`.
- An item with a different action, with no destination, or with a destination that is not a page of the document has the page -1.
- The keys of a node of a name tree are in order, and the module finds a key by halves. A key that is not in order can be a key that the module does not find. A key is 32 nodes below the root at most.
- An object is one item of the outline at most, so an outline with a loop ends. `Document.outline` gives 65536 items at most, and it does not read the items below the depth of 63.
- `Document.outline` stops when its reads cost more than two times the limit of the document and 65536 more. It then gives the items before that.
- `Document.annotations` gives the annotations in the order of the `Annots` array of the page, 65536 at most. A value of the array that is not a dictionary gives no annotation.
- The appearance of an annotation is the `N` stream of its `AP` dictionary. When `N` is a dictionary of states, the appearance is the stream of the state that `AS` names. An annotation with no such stream has the appearance 0.
- The rectangle of an annotation is its `Rect`. An annotation whose `Rect` is not four numbers has a rectangle with no area.
- The module applies no flag. `HIDDEN` and `NO_VIEW` are the bits of the flags for an annotation that a reader does not show on a screen.
- `Document.annotations` stops when its reads cost more than two times the limit of the document and 65536 more. It then gives the annotations before that. `Document.annotations_with_cost` also gives the cost of the reads.
- `Document.links` gives the annotations of the kind `Link` that go to a place, in the order of the `Annots` array. The place of a link is its `Dest`, or the `D` of its action of the type `GoTo`. An action of the type `URI` gives an address.
- A link to a page that is not in the document, and a link with a different action, are not in the result. The module does not read the `Base` of the addresses of a document. It also does not read the part of a page that a destination names.
- `Document.links` stops at the same cost as `Document.annotations`. `Document.links_with_cost` also gives the cost of the reads.
- `Document.layers` reads the configuration `D` of `OCProperties`: the `BaseState`, then the `ON` array, then the `OFF` array. It then applies each usage dictionary of the `AS` array that has the event `View` and the category `View`. The module reads no other configuration, and it has no function that changes the state of a group.
- `Document.shows` is true for a document with no optional content, and for a value that is not a group or a membership dictionary. A group that is off hides its content only when its `Intent` has `View` or `All`.
- A membership dictionary uses its `VE` expression when it has one. If not, it uses its `OCGs` and its policy `P`. A membership dictionary with no group shows its content.
- The content of an expression shows when the module cannot read the expression to its end. Such an expression has an operator that is not `And`, `Or` or `Not`. It can also have more than 32 arrays one in the other, or more than 1024 operands.
- `Document.shows_with_cost` also gives the cost of the reads.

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

<<encryption>>

<<cross-reference data>>

<<object streams>>

<<repair>>

<<pages>>

<<content>>

<<open>>

<<text>>

<<outline>>

<<annotations>>

<<links>>

<<optional content>>
```

### Errors

```fern
<<errors>>=
import "core/cmp";
import "core/error";
import "std/crypto";
import "std/crypto/aes";
import "std/crypto/legacy/rc4";
import "std/deflate";
import "std/fax";
import "std/i32";
import "std/jbig2";
import "std/option";
import "std/pdf";
import "std/result";
import "std/utf8";

// Why a file or a stream does not read, and the offset in the file where
// the reader stopped. `password` is true when the file is encrypted and
// the password of the caller does not open it.
pub struct ReadError { offset: i32, reason: string, password: bool }

impl error.Error for ReadError {}

impl cmp.Display for ReadError {}

pub function (e: ReadError) message(): string {
  return "pdf: " + e.reason + " at byte " + e.offset.to_string();
}

pub function (e: ReadError) to_string(): string {
  return e.message();
}

function bad(offset: i32, reason: string): ReadError {
  return ReadError { offset: offset, reason: reason, password: false };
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
function is_space(b: u8): bool {
  return b == 32u8 || b == 10u8 || b == 13u8 || b == 9u8 || b == 12u8 || b == 0u8;
}

function is_delimiter(b: u8): bool {
  return b == 40u8 || b == 41u8 || b == 60u8 || b == 62u8 || b == 91u8 || b == 93u8 || b == 123u8 || b == 125u8 || b == 47u8 || b == 37u8;
}

function is_regular(b: u8): bool {
  return !is_space(b) && !is_delimiter(b);
}

function is_digit(b: u8): bool {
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
function at_word(b: [u8], at: i32, word: string): bool {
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
function keyword(b: [u8], at: i32, word: string): bool {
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
function whole_at(b: [u8], at: i32): (i64, f64, i32, bool) {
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
function starts_number(c: u8): bool {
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
// an object that is not a stream. `reached` is the position after the last
// byte that the reader looked at.
struct Indirect { number: i32, generation: i32, object: pdf.Object, data: i32, next: i32, reached: i32 }

// The number and the generation number of the indirect object whose
// header `N G obj` is at `at`, and the position after the header.
function header_at(b: [u8], at: i32): Option[(i32, i32, i32)] {
  let (number, after) = count_at(b, at)?;
  let (generation, end) = count_at(b, spaces(b, after))?;
  let word = spaces(b, end);
  if (after == spaces(b, after) || end == word || !keyword(b, word, "obj")) {
    return None;
  }
  return Some((number, generation, word + 3));
}

// The position after the white space, the digits and the white space at
// `at`. An object that is a number looks that far for the rest of a
// reference.
function past_number(b: [u8], at: i32): i32 {
  let end = spaces(b, at);
  while (end < b.len() && is_digit(b[end])) {
    end += 1;
  }
  return spaces(b, end);
}

// The indirect object at or after `at`.
function indirect_at(b: [u8], at: i32): Result[Indirect, ReadError] {
  let start = skip(b, at);
  let Some((number, generation, body)) = header_at(b, start) else {
    return Err(bad(start, "an object has no header"));
  };
  let (object, next) = object_at(b, body, 0)?;
  let word = skip(b, next);
  if (!keyword(b, word, "stream")) {
    return Ok(Indirect { number: number, generation: generation, object: object, data: -1, next: next, reached: word.max(past_number(b, next)) });
  }
  // The data starts after one end of a line.
  let data = word + 6;
  if (data < b.len() && b[data] == 13u8) {
    data += 1;
  }
  if (data < b.len() && b[data] == 10u8) {
    data += 1;
  }
  return Ok(Indirect { number: number, generation: generation, object: object, data: data, next: data, reached: data });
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
// its content streams. `unit` is the count of points in one unit of the
// boxes and of the content.
pub struct Page { number: i32, media: Box, crop: Box, rotate: i32, unit: f64, resources: pdf.Object, contents: i32[] }

// The values that a page takes from the nodes above it in the page tree.
struct Above { resources: pdf.Object, media: pdf.Object, crop: pdf.Object, rotate: pdf.Object }

// A PDF file that `open` read. `trailer` is the trailer dictionary of its
// newest section. `leaves` has the number of the object of each page.
// `groups` has, for each page, the index in `aboves` of the values of the
// node above it.
// `limit` is the limit of the options of `open_with`. `crypt` is the
// encryption of the file.
pub struct Document { bytes: u8[], places: Place[], packs: Pack[], trailer: pdf.Entry[], leaves: i32[], groups: i32[], aboves: Above[], limit: i32, crypt: Crypt }

// A document with the places `places` and no pages.
function document(bytes: u8[], places: Place[], trailer: pdf.Entry[], limit: i32): Document {
  return Document { bytes: bytes, places: places, packs: [], trailer: trailer, leaves: [], groups: [], aboves: [], limit: limit, crypt: clear() };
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

// The number of the entries of the dictionary `o`, which is the work of
// one `get`. 0 for an object that is not a dictionary.
pub function entry_count(o: pdf.Object): i64 {
  if let pdf.Dict(all) = o {
    return all.len() as i64;
  }
  return 0i64;
}

// The object `number`, which is at the index `index` of the object stream
// `pack` of `d.packs`.
function (d: Document) packed(pack: i32, index: i32, number: i32): (Option[Indirect], i64) {
  if (pack < 0 || pack >= d.packs.len()) {
    return (None, 1i64);
  }
  let p = d.packs[pack];
  if (index < 0 || index >= p.numbers.len() || p.numbers[index] != number) {
    return (None, 1i64);
  }
  let at = p.offsets[index];
  match (object_at(p.data, at, 0)) {
    Ok((object, next)) => {
      let reached = past_number(p.data, next);
      return (Some(Indirect { number: number, generation: 0, object: object, data: -1, next: -1, reached: reached }), span(at, reached));
    },
    Err(e) => {
      return (None, span(at, past_number(p.data, e.offset)));
    }
  }
}

// The count of the bytes from `from` to `to`, and 1 more. It is the cost
// of a read that started at `from` and stopped at `to`.
@inline
function span(from: i32, to: i32): i64 {
  return if (to > from) { (to - from) as i64 + 1i64 } else { 1i64 };
}

// The indirect object at the offset `offset` that has the number `number`,
// or `None`, and the cost of the read.
function (d: Document) indirect_in_file(offset: i32, number: i32): (Option[Indirect], i64) {
  match (indirect_at(d.bytes, offset)) {
    Ok(found) => {
      if (found.number != number) {
        return (None, span(offset, found.reached));
      }
      return (Some(if (d.crypt.strings == CLEAR) { found } else { d.crypt.cleared(found) }), span(offset, found.reached));
    },
    Err(e) => {
      // A header that is not correct can have two numbers.
      return (None, span(offset, past_number(d.bytes, past_number(d.bytes, e.offset))));
    }
  }
}

// The indirect object of a number, or `None`, and the cost of the read.
// The cost is the count of the bytes that the reader read, and 1 more.
function (d: Document) indirect_with_cost(number: i32): (Option[Indirect], i64) {
  if (number <= 0 || number >= d.places.len()) {
    return (None, 1i64);
  }
  match (d.places[number]) {
    At(offset) => {
      return d.indirect_in_file(offset, number);
    },
    In(pack, index) => {
      return d.packed(pack, index, number);
    },
    _ => {
      return (None, 1i64);
    }
  }
}

// The indirect object of a number, or `None`.
function (d: Document) indirect(number: i32): Option[Indirect] {
  let (found, _) = d.indirect_with_cost(number);
  return found;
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

// The object of a number, and the cost of the read. The cost is the count
// of the bytes that the reader read, and 1 more. A caller with a budget of
// work takes the cost from its budget.
pub function (d: Document) object_with_cost(number: i32): (pdf.Object, i64) {
  let (found, cost) = d.indirect_with_cost(number);
  if let Some(indirect) = found {
    return (indirect.object, cost);
  }
  return (pdf.Null, cost);
}

// `o`, or the object that it refers to, and the cost of the reads. An
// object that is not a reference has the cost 0.
pub function (d: Document) resolved_with_cost(o: pdf.Object): (pdf.Object, i64) {
  let now = o;
  let cost = 0i64;
  for hop in 0..32 {
    if let pdf.Ref(n) = now {
      let (next, more) = d.object_with_cost(n);
      now = next;
      cost += more;
    } else {
      return (now, cost);
    }
  }
  return (pdf.Null, cost);
}

// `resolved_with_cost(o)` for a caller whose reads before this one cost
// `spent`. When that is above the limit of the document, a reference gives
// `Null` and is not read.
pub function (d: Document) resolved_within(o: pdf.Object, spent: i64): (pdf.Object, i64) {
  if let pdf.Ref(_) = o {
    if (spent > d.limit as i64) {
      return (pdf.Null, 0i64);
    }
  }
  return d.resolved_with_cost(o);
}

// `o`, or the object that it refers to.
pub function (d: Document) resolved(o: pdf.Object): pdf.Object {
  let (value, _) = d.resolved_with_cost(o);
  return value;
}

// The resolved value of the key `key` of the dictionary `o`, which can be
// a reference to a dictionary, and the cost of the reads. The search in
// the dictionary costs 1 for each entry.
pub function (d: Document) get_with_cost(o: pdf.Object, key: string): (pdf.Object, i64) {
  let (dict, first) = d.resolved_with_cost(o);
  let (value, second) = d.resolved_with_cost(get(dict, key));
  return (value, first + second + entry_count(dict));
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

// The integer `o`, or `otherwise`. An integer outside the range of an
// `i32` is `otherwise`.
pub function int_of(o: pdf.Object, otherwise: i32): i32 {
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

// The number `o` as a real number, or 0.
pub function real(o: pdf.Object): f64 {
  if let pdf.Int(n) = o {
    return n as f64;
  }
  if let pdf.Real(x) = o {
    return x;
  }
  return 0.0;
}

// The name `o`, or the empty text.
pub function name_of(o: pdf.Object): string {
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
function salvaged(input: [u8], from: i32, limit: i32): (u8[], bool) {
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
// whether the stream is damaged. Also the count of the bytes that the
// search made. `first` is the error of the decoder.
function damaged_flate(input: [u8], header: bool, limit: i32, at: i32, first: deflate.InflateError): (Result[(u8[], bool), ReadError], i64) {
  let (out, ended) = salvaged(input, if (header) { 2 } else { 0 }, limit);
  if (header && !ended && out.len() == 0) {
    // The first two bytes can be data that looks like a header.
    let (again, complete) = salvaged(input, 0, limit);
    out = again;
    ended = complete;
  }
  let made = out.len() as i64;
  if (out.len() > limit) {
    return (Err(bad(at, "FlateDecode: the output is above the limit")), made);
  }
  if (!ended && out.len() == 0) {
    return (Err(bad(at, "FlateDecode: " + first.message())), made);
  }
  return (Ok((out, !ended)), made);
}

// The bytes of a zlib stream, whether the stream is damaged, and the
// count of the bytes that the filter made. A stream with a bad checksum,
// or with bytes after its end, is not damaged: the reader does not
// compute the checksum. A damaged stream gives the bytes before the
// damage.
function inflated(input: [u8], limit: i32, at: i32): (Result[(u8[], bool), ReadError], i64) {
  if (input.len() == 0) {
    return (Ok(([], false)), 0i64);
  }
  // Some writers give no zlib header.
  let header = input.len() >= 2 && (input[0] & 15u8) == 8u8 && (input[0] as i32 * 256 + input[1] as i32) % 31 == 0;
  match (deflate.inflate_from(input, if (header) { 2 } else { 0 }, limit)) {
    Ok(got) => {
      let made = got.out.len() as i64;
      return (Ok((got.out, false)), made);
    },
    Err(first) => {
      if let deflate.OutputLimit = first {
        return (Err(bad(at, "FlateDecode: the output is above the limit")), limit as i64);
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

// The bytes `out` as the result of a filter, and their count.
function made(own out: u8[]): (Result[u8[], ReadError], i64) {
  let count = out.len() as i64;
  return (Ok(out), count);
}

// The bytes of an LZW stream, and the count of the bytes that the filter
// made. With `early`, a code gets one more bit one code before the table
// makes that necessary.
// One loop holds the bits and the table.
// fern-lint: allow cyclomatic-complexity
function lzw(input: [u8], early: bool, limit: i32, at: i32): (Result[u8[], ReadError], i64) {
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
      return made(out);
    }
    let code = bits >> held - width & (1 << width) - 1;
    held -= width;
    if (code == 257) {
      return made(out);
    }
    if (code == 256) {
      next = 258;
      width = 9;
      previous = -1;
    } else {
      if (code > next || code == next && previous < 0) {
        return (Err(bad(at, "LZWDecode: a code is not in the table")), out.len() as i64);
      }
      if (out.len() > limit) {
        return (Err(bad(at, "LZWDecode: the output is above the limit")), out.len() as i64);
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

// The bytes of a run-length stream, and the count of the bytes that the
// filter made.
function run_length(input: [u8], limit: i32, at: i32): (Result[u8[], ReadError], i64) {
  let out: u8[] = [];
  let i = 0;
  while (i < input.len()) {
    let n = input[i] as i32;
    i += 1;
    if (n == 128) {
      break;
    }
    if (out.len() > limit) {
      return (Err(bad(at, "RunLengthDecode: the output is above the limit")), out.len() as i64);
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
  return made(out);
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
function is_codec(name: string): bool {
  return name == "DCTDecode" || name == "JPXDecode";
}

// Whether `o` is the boolean value true.
function is_true(o: pdf.Object): bool {
  if let pdf.Bool(b) = o {
    return b;
  }
  return false;
}

// The rows of the fax data `input` with the parameters `parms`, whether
// the data is damaged, and the count of the bytes that the filter made.
// Damaged data gives the rows before the damage.
function faxed(input: [u8], parms: pdf.Object, limit: i32, at: i32): (Result[(u8[], bool), ReadError], i64) {
  let k = int_of(get(parms, "K"), 0);
  let scheme = if (k < 0) { fax.TwoD } else if (k == 0) { fax.OneD } else { fax.Mixed };
  let rows = int_of(get(parms, "Rows"), 0).max(0);
  let o = fax.Options { scheme: scheme, columns: int_of(get(parms, "Columns"), 1728), rows: rows, aligned: is_true(get(parms, "EncodedByteAlign")), black_one: is_true(get(parms, "BlackIs1")) };
  let d = fax.decode_with_limit(input, o, limit);
  let made = d.out.len() as i64;
  match (d.error) {
    Some(fax.OutputLimit) => {
      return (Err(bad(at, "CCITTFaxDecode: the output is above the limit")), limit as i64);
    },
    Some(fax.BadSize) => {
      return (Err(bad(at, "CCITTFaxDecode: " + fax.BadSize.message())), made);
    },
    Some(_) => {
      return (Ok((d.out, true)), made);
    },
    None => {
      return (Ok((d.out, false)), made);
    }
  }
}

// `input` after the filter with the long name `name`, which has no
// parameters, and the count of the bytes that the filter made.
function unpacked(name: string, input: [u8], limit: i32, at: i32): (Result[u8[], ReadError], i64) {
  if (name == "ASCII85Decode") {
    return (ascii85(input, at), input.len() as i64);
  }
  if (name == "ASCIIHexDecode") {
    return (ascii_hex(input, at), input.len() as i64);
  }
  if (name == "RunLengthDecode") {
    return run_length(input, limit, at);
  }
  return (Err(bad(at, "the filter " + name + " is not supported")), 0i64);
}

// The result `step` of a filter with no flag for damaged data.
function plain_step(step: Result[u8[], ReadError]): Result[(u8[], bool), ReadError] {
  return Ok((step?, false));
}

// The result `step` of a filter after the predictor of `parms`.
function predicted(step: Result[(u8[], bool), ReadError], parms: pdf.Object, at: i32): Result[(u8[], bool), ReadError] {
  let (out, damaged) = step?;
  return Ok((unpredicted(out, parms, at)?, damaged));
}

// `input` after the filter with the long name `name` and the parameters
// `parms`, and whether the data of the filter is damaged. Also the count
// of the bytes that the filter made. A filter that gives an error also
// made bytes.
function filtered(name: string, input: [u8], parms: pdf.Object, limit: i32, at: i32): (Result[(u8[], bool), ReadError], i64) {
  if (name == "FlateDecode") {
    let (step, made) = inflated(input, limit, at);
    return (predicted(step, parms, at), made);
  }
  if (name == "LZWDecode") {
    let (step, made) = lzw(input, int_of(get(parms, "EarlyChange"), 1) != 0, limit, at);
    return (predicted(plain_step(step), parms, at), made);
  }
  if (name == "CCITTFaxDecode") {
    return faxed(input, parms, limit, at);
  }
  // The bytes of a stream are decrypted before its filters.
  if (name == "Crypt") {
    return (Ok((copied(input), false)), input.len() as i64);
  }
  let (step, made) = unpacked(name, input, limit, at);
  return (plain_step(step), made);
}
```

### Streams

```fern
<<streams>>=
// The bytes of a stream after its filters. `codec` is the name of the
// image filter that the bytes still have, or the empty text. `damaged` is
// true when a filter came to damaged data: `bytes` then has only the
// bytes before the damage.
pub struct Data { bytes: u8[], codec: string, damaged: bool }

// The first byte and the end of the data of a stream, and the cost of the
// search. The stream has the dictionary `dict` and starts at `from`.
// `None` is a stream with no end.
function (d: Document) range(dict: [pdf.Entry], from: i32): (Option[(i32, i32)], i64) {
  let b = d.bytes;
  if (from > b.len()) {
    return (None, 0i64);
  }
  let (given, cost) = d.resolved_with_cost(value(dict, "Length"));
  let length = int_of(given, -1);
  if (length >= 0 && length <= b.len() - from && keyword(b, spaces(b, from + length), "endstream")) {
    return (Some((from, from + length)), cost);
  }
  let end = find(b, from, "endstream");
  if (end < 0) {
    return (None, cost + (b.len() - from) as i64);
  }
  let searched = cost + (end - from) as i64;
  // The end of the line before the keyword is not data.
  if (end > from && b[end - 1] == 10u8) {
    end -= 1;
  }
  if (end > from && b[end - 1] == 13u8) {
    end -= 1;
  }
  return (Some((from, end)), searched);
}

// `o` with each reference in it resolved, to `depth` levels of arrays and
// dictionaries, and `spent` with the cost of the reads.
function (d: Document) settled(o: pdf.Object, depth: i32, spent: i64): (pdf.Object, i64) {
  let (found, more) = d.resolved_within(o, spent);
  let cost = spent + more;
  if (depth == 0) {
    return (found, cost);
  }
  if let pdf.List(items) = found {
    let out: pdf.Object[] = [];
    for item in items {
      let (inside, after) = d.settled(item, depth - 1, cost + 1i64);
      out = out.append(inside);
      cost = after;
    }
    return (pdf.List(out), cost);
  }
  if let pdf.Dict(entries) = found {
    let out: pdf.Entry[] = [];
    for e in entries {
      let (inside, after) = d.settled(e.value, depth - 1, cost + 1i64);
      out = out.append(pdf.entry(e.key, inside));
      cost = after;
    }
    return (pdf.Dict(out), cost);
  }
  return (found, cost);
}

// The parameters of the filter `k` from the `DecodeParms` value `given`:
// a dictionary, or null. A value that is not an array is the parameters
// of a filter that is `single`: the `Filter` value is a name.
function parms_at(given: pdf.Object, k: i32, single: bool): pdf.Object {
  let one = if (single) { given } else { pdf.Null };
  if let pdf.List(each) = given {
    one = if (k < each.len()) { each[k] } else { pdf.Null };
  }
  if let pdf.Dict(_) = one {
    return one;
  }
  return pdf.Null;
}

// The long names of the filters of a stream, the parameters of each, and
// the cost of the reads.
function (d: Document) filters(dict: [pdf.Entry]): (string[], pdf.Object[], i64) {
  let names: string[] = [];
  let parms: pdf.Object[] = [];
  let (filter, first) = d.settled(value(dict, "Filter"), 1, 0i64);
  let (given, cost) = d.settled(value(dict, "DecodeParms"), 2, first);
  if let pdf.List(items) = filter {
    for k in 0..items.len() {
      names = names.append(long_name(name_of(items[k])));
      parms = parms.append(parms_at(given, k, false));
    }
  } else if (name_of(filter) != "") {
    names = names.append(long_name(name_of(filter)));
    parms = parms.append(parms_at(given, 0, true));
  }
  return (names, parms, cost);
}

// The bytes `input` of a stream at `from` that has no filter, or whose
// first filter is the codec `codec`.
function unfiltered(input: [u8], codec: string, from: i32, limit: i32): Result[Data, ReadError] {
  if (input.len() > limit) {
    return Err(bad(from, "the stream is above the limit"));
  }
  return Ok(Data { bytes: copied(input), codec: codec, damaged: false });
}

// The rows of an image of `width` by `height` pixels from the page
// `page` of a JBIG2 image. A 0 bit is a black pixel in the rows, and a
// pixel that the page does not have is white.
function image_rows(page: jbig2.Bitmap, width: i32, height: i32): u8[] {
  let stride = (width + 7) / 8;
  let out = __alloc_u8(stride * height);
  let last = 0xff00 >> width - 8 * (stride - 1) & 0xff;
  for y in 0..height {
    for k in 0..stride {
      let black = if (y < page.height && k < page.stride) { page.bits[y * page.stride + k] as i32 } else { 0 };
      let mask = if (k == stride - 1) { last } else { 0xff };
      out = out.with(y * stride + k, ((0xff ^ black) & mask) as u8);
    }
  }
  return out;
}

// The number of the stream of the shared segments of the `JBIG2Decode`
// filter `k`, and the cost of the reads. The stream of the filter has
// the dictionary `dict` and `count` filters. -1 is no such stream.
function (d: Document) shared_number(dict: [pdf.Entry], k: i32, count: i32): (i32, i64) {
  let (given, cost) = d.resolved_with_cost(value(dict, "DecodeParms"));
  let one = if (count == 1) { given } else { pdf.Null };
  if let pdf.List(each) = given {
    if (k >= each.len()) {
      return (-1, cost);
    }
    let (item, more) = d.resolved_with_cost(each[k]);
    one = item;
    cost += more;
  }
  if let pdf.Ref(n) = get(one, "JBIG2Globals") {
    return (n, cost);
  }
  return (-1, cost);
}

// The shared segments of the `JBIG2Decode` filter `k`, and the cost of
// the reads. The stream of the filter has the dictionary `dict` and
// `count` filters. A stream with no such segments gives no bytes.
function (d: Document) shared_segments(dict: [pdf.Entry], k: i32, count: i32, limit: i32, at: i32): (Result[u8[], ReadError], i64) {
  let (number, cost) = d.shared_number(dict, k, count);
  if (number < 0) {
    return (Ok([]), cost);
  }
  let (stream, more) = d.stream_at(number, limit, false);
  match (stream) {
    Ok(data) => {
      if (data.codec != "") {
        return (Err(bad(at, "JBIG2Decode: the shared segments have the filter " + data.codec)), cost + more);
      }
      return (Ok(data.bytes), cost + more);
    },
    Err(e) => {
      return (Err(e), cost + more);
    }
  }
}

// The rows of the JBIG2 data `input` with the shared segments `shared`,
// for the image with the dictionary `dict`, and the cost of the work.
// The cost is the work that `std/jbig2` gives, and the bytes of the rows.
function (d: Document) unsymboled(dict: [pdf.Entry], input: [u8], shared: [u8], limit: i32, at: i32): (Result[(u8[], bool), ReadError], i64) {
  let (w, first) = d.resolved_with_cost(value(dict, "Width"));
  let (h, second) = d.resolved_with_cost(value(dict, "Height"));
  let width = int_of(w, 0);
  let height = int_of(h, 0);
  if (width <= 0 || height <= 0) {
    return (Err(bad(at, "JBIG2Decode: the stream has no size")), first + second);
  }
  let size = (width as i64 + 7i64) / 8i64 * (height as i64);
  if (size > limit as i64) {
    return (Err(bad(at, "JBIG2Decode: the output is above the limit")), first + second + limit as i64);
  }
  let (page, work) = jbig2.decode_with_work(input, shared, width as i64 * (height as i64));
  match (page) {
    Ok(p) => {
      return (Ok((image_rows(p, width, height), false)), first + second + work + size);
    },
    Err(e) => {
      return (Err(bad(at, "JBIG2Decode: " + e.message())), first + second + work);
    }
  }
}

// The filters of a stream: the long name and the parameters of each
// filter, and the place of the stream. `images` is true for a stream
// that can have the `JBIG2Decode` filter.
struct Chain { names: string[], parms: pdf.Object[], from: i32, images: bool }

// `input` after the filter `k` of `c`, and the cost of the work. The
// stream has the dictionary `dict`.
function (d: Document) stepped(dict: [pdf.Entry], c: Chain, k: i32, input: [u8], limit: i32): (Result[(u8[], bool), ReadError], i64) {
  if (c.names[k] != "JBIG2Decode" || !c.images) {
    return filtered(c.names[k], input, c.parms[k], limit, c.from);
  }
  let (shared, cost) = d.shared_segments(dict, k, c.names.len(), limit, c.from);
  match (shared) {
    Ok(bytes) => {
      let (step, made) = d.unsymboled(dict, input, bytes, limit, c.from);
      return (step, cost + made);
    },
    Err(e) => {
      return (Err(e), cost);
    }
  }
}

// The bytes `input` of a stream after its filters, with `limit` bytes of
// output at most, and the cost of the work. The stream has the dictionary
// `dict` and is at `from`. The cost is the count of the bytes of the
// input and of the bytes that each filter made. `images` is true for a
// stream that can have the `JBIG2Decode` filter.
function (d: Document) decoded(dict: [pdf.Entry], input: [u8], from: i32, limit: i32, images: bool): (Result[Data, ReadError], i64) {
  let (names, parms, cost) = d.filters(dict);
  let work = cost + input.len() as i64;
  if (names.len() == 0 || is_codec(names[0])) {
    return (unfiltered(input, if (names.len() == 0) { "" } else { names[0] }, from, limit), work);
  }
  let c = Chain { names: names, parms: parms, from: from, images: images };
  let data: u8[] = [];
  let damaged = false;
  for k in 0..c.names.len() {
    if (is_codec(c.names[k])) {
      return (Ok(Data { bytes: data, codec: c.names[k], damaged: damaged }), work);
    }
    if (work > budget(d.limit)) {
      return (Err(bad(from, "the filters of the stream make too much work")), work);
    }
    let (step, made) = if (k == 0) { d.stepped(dict, c, k, input, limit) } else { d.stepped(dict, c, k, data, limit) };
    work += made;
    match (step) {
      Ok((out, bad_data)) => {
        data = out;
        damaged = damaged || bad_data;
      },
      Err(e) => {
        return (Err(e), work);
      }
    }
  }
  return (Ok(Data { bytes: data, codec: "", damaged: damaged }), work);
}

// The bytes `d.bytes[from:to]` of a stream after its cipher and its
// filters, and the cost of the work. The stream is in the object `number`
// with the generation `generation`, and has the dictionary `dict`. The
// file is encrypted.
function (d: Document) deciphered_stream(number: i32, generation: i32, dict: [pdf.Entry], from: i32, to: i32, limit: i32, images: bool): (Result[Data, ReadError], i64) {
  let cipher = d.stream_cipher(dict);
  if (cipher == CLEAR) {
    return d.decoded(dict, d.bytes[from:to], from, limit, images);
  }
  if (cipher == UNKNOWN) {
    return (Err(bad(from, "the stream has an encryption that the module does not read")), 0i64);
  }
  let key = d.crypt.object_key(cipher, number, generation);
  return d.decoded(dict, deciphered(cipher, key, d.bytes[from:to]), from, limit, images);
}

// The long name of the image filter where `stream` stops for a stream
// with the dictionary `dict`, and the cost of the read. The name is
// empty when `stream` does all the filters.
pub function (d: Document) codec_with_cost(dict: pdf.Object): (string, i64) {
  let pdf.Dict(entries) = dict else {
    return ("", 0i64);
  };
  let (names, _, cost) = d.filters(entries);
  for name in names {
    if (is_codec(name)) {
      return (name, cost);
    }
  }
  return ("", cost);
}

// Whether the object `number` is a stream.
pub function (d: Document) is_stream(number: i32): bool {
  if let Some(found) = d.indirect(number) {
    return found.data >= 0;
  }
  return false;
}

// The stream of the object `number` as `stream_with_cost` gives it.
// `images` is true for a stream that can have the `JBIG2Decode` filter.
function (d: Document) stream_at(number: i32, limit: i32, images: bool): (Result[Data, ReadError], i64) {
  let (indirect, cost) = d.indirect_with_cost(number);
  let Some(found) = indirect else {
    return (Err(bad(0, "the object is not in the file")), cost);
  };
  let dict: pdf.Entry[] = [];
  if let pdf.Dict(entries) = found.object {
    dict = entries;
  }
  if (found.data < 0) {
    return (Err(bad(0, "the object is not a stream")), cost);
  }
  let (place, search) = d.range(dict, found.data);
  let Some((from, to)) = place else {
    return (Err(bad(found.data, "a stream has no end")), cost + search);
  };
  let (data, work) = if (d.crypt.key.len() == 0) { d.decoded(dict, d.bytes[from:to], from, limit, images) } else { d.deciphered_stream(found.number, found.generation, dict, from, to, limit, images) };
  return (data, cost + search + work);
}

// The bytes of the stream of the object `number` after its filters, with
// `limit` bytes of output at most, and the cost of the read. The cost is
// the count of the bytes of the object, of the stream, and of the output
// of each filter.
pub function (d: Document) stream_with_cost(number: i32, limit: i32): (Result[Data, ReadError], i64) {
  return d.stream_at(number, limit, true);
}

// The bytes of the stream of the object `number` after its filters, with
// `limit` bytes of output at most.
pub function (d: Document) stream_with_limit(number: i32, limit: i32): Result[Data, ReadError] {
  let (data, _) = d.stream_with_cost(number, limit);
  return data;
}

// The bytes of the stream of the object `number` after its filters.
pub function (d: Document) stream(number: i32): Result[Data, ReadError] {
  return d.stream_with_limit(number, d.limit);
}
```

### Encryption

An encrypted file has an *encryption dictionary*, which the trailer names. The *standard security handler* of that dictionary makes the key of the file from a password, and it has two passwords. The *user password* opens the file with the permissions of the dictionary. The *owner password* opens the file with each permission.

The revisions 2, 3 and 4 make the key with MD5 and RC4. The key of each object is the MD5 of the key of the file, the number of the object and its generation number. The revisions 5 and 6 make the key with SHA-2 and AES, and each object has the key of the file.

The cipher of the strings and the cipher of the streams are RC4, or AES in the CBC mode. With AES, the first 16 bytes of the data are the initialization vector, and the last block has the padding of PKCS #7.

```fern
<<encryption>>=
// The ciphers of the strings and of the streams of a file. `AES` has a key
// for each object, and `AES_FILE` has the key of the file for each object.
const CLEAR: i32 = 0;

const RC4: i32 = 1;

const AES: i32 = 2;

const AES_FILE: i32 = 3;

// A crypt filter that the module does not read.
const UNKNOWN: i32 = -1;

// How a file is encrypted. `key` is the key of the file, and it is empty
// for a file with no encryption. `strings` and `streams` are the ciphers.
// `names` has the names of the crypt filters, and `ciphers` has the cipher
// of each: a file has them from the algorithm 4. `metadata` is false when
// the metadata streams are not encrypted. `dictionary` is the number of
// the object of the encryption dictionary, or 0.
struct Crypt { key: u8[], strings: i32, streams: i32, filters: bool, names: string[], ciphers: i32[], metadata: bool, dictionary: i32, permissions: i32 }

// The values of a file with no encryption.
function clear(): Crypt {
  return Crypt { key: [], strings: CLEAR, streams: CLEAR, filters: false, names: [], ciphers: [], metadata: true, dictionary: 0, permissions: -1 };
}

// The values of the encryption dictionary that the key comes from.
// `length` is the length of the key in bytes. `id` is the first
// identifier of the file.
struct Lock { revision: i32, length: i32, owner: u8[], user: u8[], owner_key: u8[], user_key: u8[], permissions: i32, id: u8[], metadata: bool }

// The bytes that fill a password of the revisions 2 to 4 to 32 bytes.
const FILL: u8[] = [0x28, 0xbf, 0x4e, 0x5e, 0x4e, 0x75, 0x8a, 0x41, 0x64, 0x00, 0x4e, 0x56, 0xff, 0xfa, 0x01, 0x08, 0x2e, 0x2e, 0x00, 0xb6, 0xd0, 0x68, 0x3e, 0x80, 0x2f, 0x0c, 0xa9, 0xfe, 0x64, 0x53, 0x69, 0x7a];

// A copy of `bytes`.
function copied(bytes: [u8]): u8[] {
  let out: u8[] = [];
  return out.concat(bytes);
}

// The first 32 bytes of `password` and then of `FILL`.
function filled(password: [u8]): u8[] {
  return copied(password[0:password.len().min(32)]).concat(FILL[0:32 - password.len().min(32)]);
}

// `data` after RC4 with the key `key`, which has 1 to 256 bytes.
function arcfour(key: [u8], data: [u8]): u8[] {
  if let Ok(out) = rc4.apply(key, data) {
    return out;
  }
  return [];
}

// `key` with the XOR of each byte and `with`.
function xored(key: [u8], with: i32): u8[] {
  let out = copied(key);
  for i in 0..out.len() {
    out = out.with(i, out[i] ^ with as u8);
  }
  return out;
}

// Whether the first `count` bytes of `a` and of `b` are equal.
function same(a: [u8], b: [u8], count: i32): bool {
  if (a.len() < count || b.len() < count) {
    return false;
  }
  for i in 0..count {
    if (a[i] != b[i]) {
      return false;
    }
  }
  return true;
}

// The key of the file for the filled password `password`, for the
// revisions 2 to 4: Algorithm 2 of ISO 32000-1.
function (l: Lock) old_key(password: [u8]): u8[] {
  let input = copied(password).concat(l.owner[0:32]);
  for k in 0..4 {
    input = input.append((l.permissions >> 8 * k & 255) as u8);
  }
  input = input.concat(l.id);
  if (l.revision >= 4 && !l.metadata) {
    input = input.concat([255u8, 255u8, 255u8, 255u8]);
  }
  let hash = crypto.md5(input);
  if (l.revision >= 3) {
    for round in 0..50 {
      hash = crypto.md5(hash[0:l.length]);
    }
  }
  return copied(hash[0:l.length]);
}

// Whether `key` is the key of the file, from the entry `U`: Algorithms 4
// and 5.
function (l: Lock) old_matches(key: [u8]): bool {
  if (l.revision == 2) {
    return same(arcfour(key, FILL), l.user, 32);
  }
  let out = arcfour(key, crypto.md5(copied(FILL).concat(l.id)));
  for step in 1..20 {
    out = arcfour(xored(key, step), out);
  }
  return same(out, l.user, 16);
}

// The filled user password that the filled owner password `password`
// gives, from the entry `O`: Algorithm 7.
function (l: Lock) user_of_owner(password: [u8]): u8[] {
  let hash = crypto.md5(password);
  if (l.revision >= 3) {
    for round in 0..50 {
      hash = crypto.md5(hash);
    }
  }
  let key = hash[0:l.length];
  if (l.revision == 2) {
    return arcfour(key, l.owner[0:32]);
  }
  let out = copied(l.owner[0:32]);
  for step in 0..20 {
    out = arcfour(xored(key, 19 - step), out);
  }
  return out;
}

// The key of the file for the password `password`, which is the user
// password or the owner password, and whether it is the owner password.
// For the revisions 2 to 4.
function (l: Lock) old_opened(password: [u8]): Option[(u8[], bool)] {
  let key = l.old_key(filled(password));
  if (l.old_matches(key)) {
    return Some((key, false));
  }
  let other = l.old_key(l.user_of_owner(filled(password)));
  if (l.old_matches(other)) {
    return Some((other, true));
  }
  return None;
}

// `bytes` 64 times.
function repeated(bytes: [u8]): u8[] {
  let out = copied(bytes);
  for double in 0..6 {
    out = out.concat(out);
  }
  return out;
}

// The hash of the revision 6 for `password`, the salt `salt` and the
// bytes `extra`: Algorithm 2.B of ISO 32000-2. It has 287 rounds at most,
// because the last byte of a round is 255 at most.
function hardened(password: [u8], salt: [u8], extra: [u8]): u8[] {
  let hash = crypto.sha256(copied(password).concat(salt).concat(extra));
  for round in 1..288 {
    let Ok(sealed) = aes.cbc_encrypt(hash[0:16], hash[16:32], repeated(copied(password).concat(hash).concat(extra))) else {
      return [];
    };
    // The first 16 bytes are a number, and 256 is 1 modulo 3.
    let sum = 0;
    for i in 0..16 {
      sum += sealed[i] as i32;
    }
    if (sum % 3 == 0) {
      hash = crypto.sha256(sealed);
    } else if (sum % 3 == 1) {
      hash = crypto.sha384(sealed);
    } else {
      hash = crypto.sha512(sealed);
    }
    if (round >= 64 && sealed[sealed.len() - 1] as i32 <= round - 32) {
      return copied(hash[0:32]);
    }
  }
  return copied(hash[0:32]);
}

// The hash of the revisions 5 and 6 for `password`, the salt `salt` and
// the bytes `extra`. It has 32 bytes.
function (l: Lock) hashed(password: [u8], salt: [u8], extra: [u8]): u8[] {
  if (l.revision == 5) {
    return crypto.sha256(copied(password).concat(salt).concat(extra));
  }
  return hardened(password, salt, extra);
}

const NO_VECTOR: u8[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0];

// The key of the file from `sealed`, which is the entry `UE` or `OE`,
// when `password` and the salts of `check` give the hash at the start of
// `check`. `check` is the entry `U` or `O`.
function (l: Lock) unsealed(password: [u8], check: [u8], extra: [u8], sealed: [u8]): Option[u8[]] {
  if (!same(l.hashed(password, check[32:40], extra), check, 32)) {
    return None;
  }
  if let Ok(key) = aes.cbc_decrypt(l.hashed(password, check[40:48], extra), NO_VECTOR, sealed[0:32]) {
    return Some(key);
  }
  return None;
}

// As `old_opened`, for the revisions 5 and 6: Algorithm 2.A.
function (l: Lock) new_opened(password: [u8]): Option[(u8[], bool)] {
  let short = password[0:password.len().min(127)];
  if let Some(key) = l.unsealed(short, l.user, [], l.user_key) {
    return Some((key, false));
  }
  if let Some(key) = l.unsealed(short, l.owner, l.user[0:48], l.owner_key) {
    return Some((key, true));
  }
  return None;
}

// The bytes of `password` in Latin-1, or no bytes when it has a character
// that Latin-1 does not have.
function latin(password: string): u8[] {
  let out: u8[] = [];
  for c in password.chars() {
    if (c as i32 > 255) {
      return [];
    }
    out = out.append((c as i32) as u8);
  }
  return out;
}

// The key of the file for the password `password`, and whether it is the
// owner password. A password of the revisions 2 to 4 is in UTF-8 or in
// Latin-1.
function (l: Lock) opened(password: string): Option[(u8[], bool)] {
  if (l.revision >= 5) {
    return l.new_opened(password.as_bytes());
  }
  if let Some(found) = l.old_opened(password.as_bytes()) {
    return Some(found);
  }
  let other = latin(password);
  if (other.len() == 0 || other.len() == password.len()) {
    return None;
  }
  return l.old_opened(other);
}

// The integer `o` as 32 bits with a sign. Some programs write the
// permissions with no sign.
function low_bits(o: pdf.Object): i32 {
  if let pdf.Int(n) = o {
    let low = n & 4294967295i64;
    return (if (low >= 2147483648i64) { low - 4294967296i64 } else { low }) as i32;
  }
  return 0;
}

// The string `o`, or no bytes.
function bytes_of(o: pdf.Object): u8[] {
  if let pdf.Text(bytes) = o {
    return bytes;
  }
  return [];
}

// The first identifier of the file, or no bytes.
function (d: Document) first_id(): u8[] {
  if let pdf.List(items) = d.resolved(value(d.trailer, "ID")) {
    if (items.len() > 0) {
      return bytes_of(d.resolved(items[0]));
    }
  }
  return [];
}

// The cipher of the crypt filter method `method`.
function cipher_of(method: string): i32 {
  if (method == "V2") {
    return RC4;
  }
  if (method == "AESV2") {
    return AES;
  }
  if (method == "AESV3") {
    return AES_FILE;
  }
  return if (method == "None" || method == "") { CLEAR } else { UNKNOWN };
}

// The names of the crypt filters of the encryption dictionary `e`, and
// the cipher of each.
function (d: Document) crypt_filters(e: pdf.Object): (string[], i32[]) {
  let names: string[] = [];
  let ciphers: i32[] = [];
  if let pdf.Dict(entries) = d.get(e, "CF") {
    for f in entries[0:entries.len().min(NAMED_FILTERS)] {
      names = names.append(f.key);
      ciphers = ciphers.append(cipher_of(name_of(d.get(f.value, "CFM"))));
    }
  }
  return (names, ciphers);
}

// The crypt filters of one encryption dictionary that the module keeps.
const NAMED_FILTERS: i32 = 16;

// The cipher of the crypt filter with the name `name`. The name
// `Identity` and a name with no filter give `CLEAR`.
function (c: Crypt) named(name: string): i32 {
  for k in 0..c.names.len() {
    if (c.names[k] == name && name != "Identity") {
      return c.ciphers[k];
    }
  }
  return CLEAR;
}

// The length in bytes of the key of the encryption dictionary `e` with
// the algorithm `v`, or 0 for a length that PDF does not permit.
function (d: Document) key_length(e: pdf.Object, v: i32): i32 {
  if (v == 1) {
    return 5;
  }
  if (v == 5) {
    return 32;
  }
  let bits = int_of(d.get(e, "Length"), if (v == 4) { 0 } else { 40 });
  if (bits == 0) {
    // Some programs give the length only in the crypt filter, in bits or
    // in bytes.
    bits = int_of(d.get(d.get(d.get(e, "CF"), name_of(d.get(e, "StmF"))), "Length"), 128);
    bits = if (bits < 40) { bits * 8 } else { bits };
  }
  return if (bits < 40 || bits > 128 || bits % 8 != 0) { 0 } else { bits / 8 };
}

// The values of the encryption dictionary `e` with the algorithm `v`, or
// `None` for values that PDF does not permit.
function (d: Document) lock(e: pdf.Object, v: i32): Option[Lock] {
  let l = Lock {
    revision: int_of(d.get(e, "R"), 0),
    length: d.key_length(e, v),
    owner: bytes_of(d.get(e, "O")),
    user: bytes_of(d.get(e, "U")),
    owner_key: bytes_of(d.get(e, "OE")),
    user_key: bytes_of(d.get(e, "UE")),
    permissions: low_bits(d.get(e, "P")),
    id: d.first_id(),
    metadata: true,
  };
  if let pdf.Bool(encrypted) = d.get(e, "EncryptMetadata") {
    l = Lock { ...l, metadata: encrypted };
  }
  if (v == 5) {
    let whole = l.owner.len() >= 48 && l.user.len() >= 48 && l.owner_key.len() >= 32 && l.user_key.len() >= 32;
    return if (whole && (l.revision == 5 || l.revision == 6)) { Some(l) } else { None };
  }
  let whole = l.owner.len() >= 32 && l.user.len() >= 32 && l.length > 0;
  return if (whole && l.revision >= 2 && l.revision <= 4) { Some(l) } else { None };
}

// The error for a file that the password `password` does not open.
function locked(password: string): ReadError {
  let reason = if (password == "") { "the file needs a password" } else { "the password is not correct" };
  return ReadError { offset: 0, reason: reason, password: true };
}

// The ciphers of the strings and of the streams of the encryption
// dictionary `e` with the algorithm `v`.
function (d: Document) ciphers(e: pdf.Object, v: i32, own c: Crypt): Crypt {
  if (v < 4) {
    return Crypt { ...c, strings: RC4, streams: RC4 };
  }
  let (names, ciphers) = d.crypt_filters(e);
  let all = Crypt { ...c, filters: true, names: names, ciphers: ciphers };
  let strings = all.named(name_of(d.get(e, "StrF")));
  let streams = all.named(name_of(d.get(e, "StmF")));
  return Crypt { ...all, strings: strings, streams: streams };
}

// `d` with the key of its encryption, which the password `password`
// opens. `d` itself for a file with no encryption.
function (own d: Document) unlocked(password: string): Result[Document, ReadError] {
  let entry = value(d.trailer, "Encrypt");
  if let pdf.Null = entry {
    return Ok(d);
  }
  let e = d.resolved(entry);
  let v = int_of(d.get(e, "V"), 0);
  let name = name_of(d.get(e, "Filter"));
  if (name != "Standard" || v != 1 && v != 2 && v != 4 && v != 5) {
    return Err(bad(0, "the file has an encryption that the module does not read"));
  }
  let Some(l) = d.lock(e, v) else {
    return Err(bad(0, "the encryption dictionary is damaged"));
  };
  let Some((key, owner)) = l.opened(password) else {
    return Err(locked(password));
  };
  let number = 0;
  if let pdf.Ref(n) = entry {
    number = n;
  }
  let c = d.ciphers(e, v, Crypt { ...clear(), key: key, metadata: l.metadata, dictionary: number, permissions: if (owner) { -1 } else { l.permissions } });
  if (c.strings == UNKNOWN || c.streams == UNKNOWN) {
    return Err(bad(0, "the file has an encryption that the module does not read"));
  }
  return Ok(Document { ...d, crypt: c });
}

// The key of the object `number` with the generation `generation`, for
// the cipher `cipher`: Algorithm 1.
function (c: Crypt) object_key(cipher: i32, number: i32, generation: i32): u8[] {
  if (cipher == AES_FILE) {
    return c.key;
  }
  let input = copied(c.key).append((number & 255) as u8).append((number >> 8 & 255) as u8).append((number >> 16 & 255) as u8);
  input = input.append((generation & 255) as u8).append((generation >> 8 & 255) as u8);
  if (cipher == AES) {
    input = input.concat("sAlT".as_bytes());
  }
  return copied(crypto.md5(input)[0:(c.key.len() + 5).min(16)]);
}

// `data` after the cipher `cipher` with the key `key`. AES data with no
// whole block gives no bytes, and bytes after the last whole block are
// not read. Padding that is not correct stays.
function deciphered(cipher: i32, key: [u8], data: [u8]): u8[] {
  if (cipher == RC4) {
    return arcfour(key, data);
  }
  let blocks = data.len() / 16 - 1;
  if (blocks < 1) {
    return [];
  }
  let Ok(out) = aes.cbc_decrypt(key, data[0:16], data[16:16 + 16 * blocks]) else {
    return [];
  };
  let padding = out[out.len() - 1] as i32;
  return if (padding < 1 || padding > 16) { out } else { out.truncate(out.len() - padding) };
}

// Whether `o` has a string.
function has_string(o: pdf.Object): bool {
  match (o) {
    pdf.Text(_) => {
      return true;
    },
    pdf.List(items) => {
      for item in items {
        if (has_string(item)) {
          return true;
        }
      }
      return false;
    },
    pdf.Dict(entries) => {
      for e in entries {
        if (has_string(e.value)) {
          return true;
        }
      }
      return false;
    },
    _ => {
      return false;
    }
  }
}

// `o` with each string after the cipher `cipher` with the key `key`.
function plain(o: pdf.Object, cipher: i32, key: [u8]): pdf.Object {
  match (o) {
    pdf.Text(bytes) => {
      return pdf.Text(deciphered(cipher, key, bytes));
    },
    pdf.List(items) => {
      let out: pdf.Object[] = [];
      for item in items {
        out = out.append(plain(item, cipher, key));
      }
      return pdf.List(out);
    },
    pdf.Dict(entries) => {
      let out: pdf.Entry[] = [];
      for e in entries {
        out = out.append(pdf.entry(e.key, plain(e.value, cipher, key)));
      }
      return pdf.Dict(out);
    },
    _ => {
      return o;
    }
  }
}

// `found` with its strings decrypted. The strings of the encryption
// dictionary and of a cross-reference stream are not encrypted.
function (c: Crypt) cleared(found: Indirect): Indirect {
  if (c.strings == CLEAR || found.number == c.dictionary || !has_string(found.object)) {
    return found;
  }
  if (found.data >= 0 && name_of(get(found.object, "Type")) == "XRef") {
    return found;
  }
  let key = c.object_key(c.strings, found.number, found.generation);
  return Indirect { ...found, object: plain(found.object, c.strings, key) };
}

// The cipher of a stream of an encrypted file, with the dictionary
// `dict`. A cross-reference stream is not encrypted. In a file with crypt
// filters, a stream whose first filter is `Crypt` has the cipher of the
// crypt filter that its parameters name.
function (d: Document) stream_cipher(dict: [pdf.Entry]): i32 {
  let kind = name_of(value(dict, "Type"));
  if (kind == "XRef" || kind == "Metadata" && !d.crypt.metadata) {
    return CLEAR;
  }
  let (names, parms, _) = d.filters(dict);
  if (d.crypt.filters && names.len() > 0 && names[0] == "Crypt") {
    return d.crypt.named(name_of(d.get(parms[0], "Name")));
  }
  return d.crypt.streams;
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
function entry_spaces(b: [u8], i: i32): bool {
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
function is_width(width: i32): bool {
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
  let (place, _) = alone.range(dict, found.data);
  let Some((from, to)) = place else {
    return Err(bad(found.data, "a stream has no end"));
  };
  x = x.used(to - from, at)?;
  let (names, parms, _) = alone.filters(dict);
  let data: u8[] = [];
  data = data.concat(bytes[from:to]);
  for k in 0..names.len() {
    let (step, _) = filtered(names[k], data, parms[k], cmp.min(x.left, 2147483647i64) as i32, from);
    let (out, _) = step?;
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
// position of its first object, its dictionary, and the object. `None`
// for an object that is not an object stream.
function (d: Document) pack_head(number: i32): Option[(i32, i32, pdf.Entry[], Indirect)] {
  let found = d.indirect(number)?;
  let count = int_of(get(found.object, "N"), -1);
  let first = int_of(get(found.object, "First"), -1);
  if (found.data < 0 || count < 0 || count >= OBJECTS || first < 0) {
    return None;
  }
  if let pdf.Dict(entries) = found.object {
    return Some((count, first, entries, found));
  }
  return None;
}

// The object stream of the object `number`, or `None`, and the budget
// after the read.
function (d: Document) pack(number: i32, own budget: Budget): (Option[Pack], Budget) {
  if (budget.raw <= 0i64 || budget.left <= 0i64) {
    return (None, budget);
  }
  let Some((count, first, dict, found)) = d.pack_head(number) else {
    return (None, budget);
  };
  let (place, _) = d.range(dict, found.data);
  let Some((from, to)) = place else {
    return (None, Budget { raw: budget.raw - (d.bytes.len() - found.data) as i64, left: budget.left });
  };
  let raw = budget.raw - (to - from) as i64;
  let (stream, _) = d.deciphered_stream(found.number, found.generation, dict, from, to, cmp.min(budget.left, 2147483647i64) as i32, false);
  let Ok(got) = stream else {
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
function number_start(b: [u8], i: i32): bool {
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
struct Claims { places: Place[], catalog: i32, wanted: bool }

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
function (p: Pack) is_catalog(k: i32): bool {
  if let Ok((object, _)) = object_at(p.data, p.offsets[k], 0) {
    return name_of(get(object, "Type")) == "Catalog";
  }
  return false;
}

// The document that a search through the file gives.
function repaired(bytes: u8[], o: Options): Result[Document, ReadError] {
  let f = searched(bytes);
  let d = document(bytes, f.places, f.trailer, o.limit).unlocked(o.password)?;
  let most = most_objects(bytes.len());
  let left = Budget { raw: budget(bytes.len()), left: o.limit as i64 };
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

// Whether a walk can take the object of the reference `o`: its number,
// or 0 for an object that is not a reference, that is not in the file,
// or that has 1 in `seen`.
function fresh(seen: [u8], o: pdf.Object): i32 {
  if let pdf.Ref(n) = o {
    if (n > 0 && n < seen.len() && seen[n] == 0u8) {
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
    let n = fresh(t.seen, kid);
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
  let root = fresh(t.seen, get(d.catalog(), "Pages"));
  if (root > 0) {
    t = d.below(t, root, 0, 0);
  }
  return Document { ...d, leaves: t.leaves, groups: t.groups, aboves: t.aboves };
}

// The number of the pages of the document.
pub function (d: Document) page_count(): i32 {
  return d.leaves.len();
}

// The `UserUnit` of a page from its value `o`: a number above 0, or 1.
function unit_of(o: pdf.Object): f64 {
  let Some(u) = real_of(o) else {
    return 1.0;
  };
  return if (u > 0.0 && u.is_finite()) { u } else { 1.0 };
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
    unit: unit_of(d.resolved(get(node, "UserUnit"))),
    resources: d.resolved(values.resources),
    contents: d.content_numbers(get(node, "Contents")),
  });
}

// The bytes of the content of a page: its content streams after their
// filters, with a line feed between two streams.
pub function (d: Document) contents(p: Page): Result[u8[], ReadError] {
  let out: u8[] = [];
  let spent = 0i64;
  for k in 0..p.contents.len() {
    if (spent > budget(d.limit)) {
      return Err(bad(0, "the content streams of the page make too much work"));
    }
    let (stream, cost) = d.stream_with_cost(p.contents[k], d.limit - out.len());
    let got = stream?;
    spent += cost;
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
function starts_operand(c: u8): bool {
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

// The short keys of an inline image, each before its long key.
const IMAGE_KEYS: string[] = ["BPC", "BitsPerComponent", "CS", "ColorSpace", "D", "Decode", "DP", "DecodeParms", "F", "Filter", "H", "Height", "IM", "ImageMask", "I", "Interpolate", "W", "Width"];

// The long key of the key `key` of an inline image.
function long_key(key: string): string {
  let k = 0;
  while (k < IMAGE_KEYS.len()) {
    if (IMAGE_KEYS[k] == key) {
      return IMAGE_KEYS[k + 1];
    }
    k += 2;
  }
  return key;
}

// The dictionary of an inline image with the long name of each key.
// `keys` is the first operand of the operation `BI`.
pub function image_dict(keys: pdf.Object): pdf.Object {
  let out: pdf.Entry[] = [];
  if let pdf.Dict(entries) = keys {
    for e in entries {
      out = out.append(pdf.entry(long_key(e.key), e.value));
    }
  }
  return pdf.Dict(out);
}

// The bytes `bytes` of an inline image after the filters of `dict`, with
// `limit` bytes of output at most, and the cost of the work. `dict` is a
// result of `image_dict`.
pub function (d: Document) image_data(dict: pdf.Object, bytes: [u8], limit: i32): (Result[Data, ReadError], i64) {
  let entries: pdf.Entry[] = [];
  if let pdf.Dict(given) = dict {
    entries = given;
  }
  return d.decoded(entries, bytes, 0, limit, false);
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
function (d: Document) has_catalog(): bool {
  if let pdf.Dict(_) = d.catalog() {
    return true;
  }
  return false;
}

// The document of the cross-reference data of the file.
function listed(bytes: u8[], o: Options): Result[Document, ReadError] {
  let x = xref_of(bytes, o.limit)?;
  let d = document(bytes, x.places, x.trailer, o.limit).unlocked(o.password)?;
  return Ok(d.loaded());
}

// What `open_with` reads a file with. `limit` is the limit of the bytes
// that a stream can give. `password` is the user password or the owner
// password of an encrypted file.
pub struct Options { limit: i32, password: string }

// The options of `open`: the limit `LIMIT` and the empty password.
pub function options(): Options {
  return Options { limit: LIMIT, password: "" };
}

// The document of the bytes of a PDF file.
pub function open(bytes: u8[]): Result[Document, ReadError] {
  return open_with(bytes, options());
}

// The document of the bytes of a PDF file, with the options `o`.
pub function open_with(bytes: u8[], o: Options): Result[Document, ReadError] {
  let d = document(bytes, [], [], o.limit);
  let good = false;
  match (listed(bytes, o)) {
    Ok(found) => {
      good = found.has_catalog();
      d = found;
    },
    Err(e) => {
      if (e.password) {
        return Err(e);
      }
    }
  }
  if (!good) {
    let found = repaired(bytes, o)?;
    d = found.loaded();
    if (!d.has_catalog()) {
      return Err(bad(0, "the file has no catalog"));
    }
  }
  return Ok(d.paged());
}

// Whether the file is encrypted.
pub function (d: Document) is_encrypted(): bool {
  return d.crypt.key.len() > 0;
}

// The permission flags of the file: the entry `P` of its encryption
// dictionary. -1, which has each flag, for a file with no encryption and
// for a file that the owner password opened.
pub function (d: Document) permissions(): i32 {
  return d.crypt.permissions;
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

// The language of the text of the document: the `Lang` of the catalog,
// which is a BCP 47 tag such as "en-GB". A catalog with no `Lang` gives
// the empty text.
pub function (d: Document) language(): string {
  if let pdf.Text(bytes) = d.get(d.catalog(), "Lang") {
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

### The outline

The catalog names the outline with `Outlines`. An item of the outline has a `Title`. `First` names the first item below it, and `Next` names the item after it.

An item names its place with a *destination*: an array whose first value is a page. A destination can also be a name or a string, which is a key. The catalog has a `Dests` dictionary for such keys. Its `Names` dictionary has a `Dests` *name tree*.

A node of a name tree has `Kids`, each with the `Limits` of its keys, or it has `Names`. `Names` has a key and then its value, for each key in order.

```fern
<<outline>>=
// One item of the outline: its title, its depth from 0, and the index of
// its page. The page is -1 for an item with no page of the document.
pub struct Heading { title: string, depth: i32, page: i32 }

// The most items that `outline` gives.
const HEADINGS: i32 = 65536;

// The depth of the outline at which the walk reads no item.
const LEVELS: i32 = 64;

// The most nodes between the root of a name tree and a key.
const BRANCHES: i32 = 32;

// Where the destinations of a document are. `pages` has the index of each
// page and 1 more, at the number of the object of the page. `tree` is
// the root of the name tree, and `dict` is the dictionary of the catalog.
struct Places { pages: i32[], count: i32, tree: pdf.Object, dict: pdf.Object }

// The walk of the outline. `seen` has 1 for each object that is an item.
// `spent` is the cost of the reads.
struct Walk { out: Heading[], seen: u8[], spent: i64 }

// -1, 0 or 1 for bytes `a` that are before, equal to or after `b`.
function ordered(a: [u8], b: [u8]): i32 {
  for k in 0..a.len().min(b.len()) {
    if (a[k] != b[k]) {
      return if (a[k] < b[k]) { -1 } else { 1 };
    }
  }
  return (a.len() - b.len()).signum();
}

// The bytes of a key: those of a string, or those of a name.
function key_of(o: pdf.Object): Option[u8[]] {
  if let pdf.Text(bytes) = o {
    return Some(bytes);
  }
  if let pdf.Name(name) = o {
    return Some(name.bytes());
  }
  return None;
}

// `ordered` of the key `key` and the key that `o` is or refers to, and
// the cost of the read. An `o` that is no key is before each key.
function (d: Document) key_order(key: [u8], o: pdf.Object, spent: i64): (i32, i64) {
  let (found, cost) = d.resolved_within(o, spent);
  if let Some(bytes) = key_of(found) {
    return (ordered(key, bytes), cost + 1i64);
  }
  return (1, cost + 1i64);
}

// The value of the key `key` in `names`, and the cost of the search.
// `names` has the keys and the values of a node of a name tree.
function (d: Document) leaf_value(names: pdf.Object[], key: [u8], spent: i64): (pdf.Object, i64) {
  let low = 0;
  let high = names.len() / 2;
  let cost = 0i64;
  while (low < high) {
    let mid = (low + high) / 2;
    let (order, more) = d.key_order(key, names[2 * mid], spent + cost);
    cost += more;
    if (order == 0) {
      return (names[2 * mid + 1], cost);
    }
    if (order < 0) {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  return (pdf.Null, cost);
}

// Where the key `key` is for the `Limits` of the node `kid`: -1 before
// them, 0 in them and 1 after them. The cost of the reads is with it. A
// node with no limits has each key.
function (d: Document) limits_order(key: [u8], kid: pdf.Object, spent: i64): (i32, i64) {
  let (node, cost) = d.resolved_within(kid, spent);
  let (limits, more) = d.resolved_within(get(node, "Limits"), spent + cost);
  cost += more + entry_count(node);
  let pdf.List(ends) = limits else {
    return (0, cost);
  };
  if (ends.len() != 2) {
    return (0, cost);
  }
  let (least, first) = d.key_order(key, ends[0], spent + cost);
  let (most, second) = d.key_order(key, ends[1], spent + cost + first);
  return (if (least < 0) { -1 } else if (most > 0) { 1 } else { 0 }, cost + first + second);
}

// The node of `kids` whose limits have the key `key`, or `Null`, and the
// cost of the search.
function (d: Document) kid_with(kids: pdf.Object[], key: [u8], spent: i64): (pdf.Object, i64) {
  let low = 0;
  let high = kids.len();
  let cost = 0i64;
  while (low < high) {
    let mid = (low + high) / 2;
    let (order, more) = d.limits_order(key, kids[mid], spent + cost);
    cost += more;
    if (order == 0) {
      return (kids[mid], cost);
    }
    if (order < 0) {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  return (pdf.Null, cost);
}

// The value of the key `key` in the name tree with the root `root`, or
// `Null`, and the cost of the search.
function (d: Document) tree_value(root: pdf.Object, key: [u8], spent: i64): (pdf.Object, i64) {
  let node = root;
  let cost = 0i64;
  for _ in 0..BRANCHES {
    let (dict, first) = d.resolved_within(node, spent + cost);
    let (names, second) = d.resolved_within(get(dict, "Names"), spent + cost + first);
    cost += first + second + entry_count(dict);
    if let pdf.List(pairs) = names {
      let (found, more) = d.leaf_value(pairs, key, spent + cost);
      return (found, cost + more);
    }
    let (kids, third) = d.resolved_within(get(dict, "Kids"), spent + cost);
    let pdf.List(items) = kids else {
      return (pdf.Null, cost + third);
    };
    let (kid, more) = d.kid_with(items, key, spent + cost + third);
    cost += third + more;
    node = kid;
  }
  return (pdf.Null, cost);
}

// The destination with the key `key`: from the name tree, and then from
// the dictionary of the catalog. The cost of the search is with it.
function (d: Document) named(p: Places, key: [u8], spent: i64): (pdf.Object, i64) {
  let (found, cost) = d.tree_value(p.tree, key, spent);
  let (value, more) = d.resolved_within(found, spent + cost);
  cost += more;
  if let pdf.Null = value {
    let (old, last) = d.resolved_within(get(p.dict, utf8.from_bytes_lossy(key)), spent + cost);
    return (old, cost + last + entry_count(p.dict));
  }
  return (value, cost);
}

// Where the destinations of the document are.
function (d: Document) destinations(): Places {
  let catalog = d.catalog();
  let pages = __alloc_i32(d.places.len());
  for k in 0..d.leaves.len() {
    pages = pages.with(d.leaves[k], k + 1);
  }
  return Places { pages: pages, count: d.leaves.len(), tree: d.get(d.get(catalog, "Names"), "Dests"), dict: d.get(catalog, "Dests") };
}

// The index of the page that the first value `o` of a destination names,
// or -1.
function (p: Places) index_of(o: pdf.Object): i32 {
  if let pdf.Ref(n) = o {
    return if (n > 0 && n < p.pages.len()) { p.pages[n] - 1 } else { -1 };
  }
  if let pdf.Int(k) = o {
    return if (k >= 0i64 && k < p.count as i64) { k as i32 } else { -1 };
  }
  return -1;
}

// The index of the page of the destination `dest`, or -1, and the cost
// of the reads. `dest` is an array, a key, or a dictionary with its `D`.
function (d: Document) page_at(p: Places, dest: pdf.Object, spent: i64): (i32, i64) {
  let (value, cost) = d.resolved_within(dest, spent);
  if let Some(key) = key_of(value) {
    let (found, more) = d.named(p, key, spent + cost);
    value = found;
    cost += more;
  }
  if let pdf.Dict(_) = value {
    let (inner, more) = d.resolved_within(get(value, "D"), spent + cost);
    value = inner;
    cost += more;
  }
  if let pdf.List(items) = value {
    return (if (items.len() > 0) { p.index_of(items[0]) } else { -1 }, cost);
  }
  return (-1, cost);
}

// The destination of the item `item`: its `Dest`, or the `D` of its
// action of the type `GoTo`. The cost of the reads is with it.
function (d: Document) dest_of(item: pdf.Object, spent: i64): (pdf.Object, i64) {
  let dest = get(item, "Dest");
  if let pdf.Null = dest {
    let (action, cost) = d.resolved_within(get(item, "A"), spent);
    let (kind, more) = d.resolved_within(get(action, "S"), spent + cost);
    return (if (name_of(kind) == "GoTo") { get(action, "D") } else { pdf.Null }, cost + more + entry_count(action));
  }
  return (dest, 0i64);
}

// The heading of the item `item` at the depth `depth`, and the cost of
// the reads.
function (d: Document) heading_of(p: Places, item: pdf.Object, depth: i32, spent: i64): (Heading, i64) {
  let (name, first) = d.resolved_within(get(item, "Title"), spent);
  let (dest, second) = d.dest_of(item, spent + first);
  let (page, third) = d.page_at(p, dest, spent + first + second);
  let title = if let pdf.Text(bytes) = name { text(bytes) } else { "" };
  return (Heading { title: title, depth: depth, page: page }, first + second + third + entry_count(item));
}

// `w` with the item that `first` refers to, the items below it and the
// items after it. `depth` is the depth of these items.
function (d: Document) headings(own w: Walk, p: Places, first: pdf.Object, depth: i32): Walk {
  let at = first;
  for _ in 0..HEADINGS {
    let n = fresh(w.seen, at);
    if (n == 0 || w.out.len() >= HEADINGS || w.spent > budget(d.limit)) {
      return w;
    }
    let (item, cost) = d.object_with_cost(n);
    let (heading, more) = d.heading_of(p, item, depth, w.spent + cost);
    w = Walk { out: w.out.append(heading), seen: w.seen.with(n, 1u8), spent: w.spent + cost + more };
    if (depth + 1 < LEVELS) {
      w = d.headings(w, p, get(item, "First"), depth + 1);
    }
    at = get(item, "Next");
  }
  return w;
}

// The items of the outline of the document, or an empty list for a
// document with no outline.
pub function (d: Document) outline(): Heading[] {
  let root = d.get(d.catalog(), "Outlines");
  return d.headings(Walk { out: [], seen: __alloc_u8(d.places.len()), spent: 0i64 }, d.destinations(), get(root, "First"), 0).out;
}
```

### The annotations

A page names its annotations with `Annots`. An annotation has a `Subtype` and a `Rect`. Its `AP` dictionary has its *appearances*: each is a form that a reader paints in the rectangle. `N` is the normal appearance.

`N` can also be a dictionary with one appearance for each state of the annotation, for example `On` and `Off` of a check box. `AS` then names the state that shows.

```fern
<<annotations>>=
// An annotation of a page. `kind` is its subtype, such as `Link`. `box`
// is its rectangle on the page. `flags` has the bits of its `F` value.
// `appearance` is the number of the object of its normal appearance, or
// 0 for an annotation with no such stream. `layer` is its `OC` value,
// which names its optional content, or `Null`.
pub struct Annotation { kind: string, box: Box, flags: i32, appearance: i32, layer: pdf.Object }

// The bit of `Annotation.flags` for an annotation that does not show.
pub const HIDDEN: i32 = 2;

// The bit of `Annotation.flags` for an annotation that shows only on
// paper.
pub const NO_VIEW: i32 = 32;

// The most annotations of a page that `annotations` gives.
const ANNOTATIONS: i32 = 65536;

// The number of the object that `o` refers to when that object is a
// stream, or 0, and the cost of the read. `spent` is the cost of the
// reads before this one.
function (d: Document) stream_number(o: pdf.Object, spent: i64): (i32, i64) {
  let pdf.Ref(n) = o else {
    return (0, 0i64);
  };
  if (spent > d.limit as i64) {
    return (0, 0i64);
  }
  let (found, cost) = d.indirect_with_cost(n);
  if let Some(indirect) = found {
    return (if (indirect.data >= 0) { n } else { 0 }, cost);
  }
  return (0, cost);
}

// The number of the object of the normal appearance of the annotation
// `item`, or 0, and the cost of the reads.
function (d: Document) appearance_of(item: pdf.Object, spent: i64): (i32, i64) {
  let (all, first) = d.resolved_within(get(item, "AP"), spent);
  let normal = get(all, "N");
  let cost = first + entry_count(all);
  let (direct, second) = d.stream_number(normal, spent + cost);
  if (direct > 0) {
    return (direct, cost + second);
  }
  let (states, third) = d.resolved_within(normal, spent + cost + second);
  let (state, fourth) = d.resolved_within(get(item, "AS"), spent + cost + second + third);
  let (chosen, fifth) = d.stream_number(get(states, name_of(state)), spent + cost + second + third + fourth);
  return (chosen, cost + second + third + fourth + fifth + entry_count(states));
}

// The rectangle of the array `o` of four numbers, or a rectangle with no
// area.
function (d: Document) rect_of(o: pdf.Object): Box {
  let none = Box { left: 0.0, bottom: 0.0, right: 0.0, top: 0.0 };
  if let pdf.List(items) = o {
    if (items.len() == 4) {
      return d.box_of(o, none);
    }
  }
  return none;
}

// The annotation of the dictionary `item`, and the cost of the reads.
function (d: Document) annotation_of(item: pdf.Object, spent: i64): (Annotation, i64) {
  let (kind, first) = d.resolved_within(get(item, "Subtype"), spent);
  let (rect, second) = d.resolved_within(get(item, "Rect"), spent + first);
  let (flags, third) = d.resolved_within(get(item, "F"), spent + first + second);
  let (appearance, fourth) = d.appearance_of(item, spent + first + second + third);
  let found = Annotation { kind: name_of(kind), box: d.rect_of(rect), flags: int_of(flags, 0), appearance: appearance, layer: get(item, "OC") };
  return (found, first + second + third + fourth + entry_count(item));
}

// The values of the `Annots` array of the page `p`, and the cost of the
// reads.
function (d: Document) annots(p: Page): (pdf.Object[], i64) {
  if (p.number <= 0) {
    return ([], 0i64);
  }
  let (node, first) = d.object_with_cost(p.number);
  let (list, second) = d.resolved_with_cost(get(node, "Annots"));
  let spent = first + second + entry_count(node);
  if let pdf.List(items) = list {
    return (items, spent);
  }
  return ([], spent);
}

// The annotations of the page `p`, and the cost of the reads.
pub function (d: Document) annotations_with_cost(p: Page): (Annotation[], i64) {
  let out: Annotation[] = [];
  let (items, spent) = d.annots(p);
  for item in items {
    if (out.len() >= ANNOTATIONS || spent > budget(d.limit)) {
      break;
    }
    let (dict, cost) = d.resolved_within(item, spent);
    spent += cost + 1i64;
    if let pdf.Dict(_) = dict {
      let (found, more) = d.annotation_of(dict, spent);
      out = out.append(found);
      spent += more;
    }
  }
  return (out, spent);
}

// The annotations of the page `p`, in the order of the page.
pub function (d: Document) annotations(p: Page): Annotation[] {
  let (out, _) = d.annotations_with_cost(p);
  return out;
}
```

### The links

An annotation with the `Subtype` `Link` goes to a place. Its `Dest` is a destination, as that of an item of the outline. If it has no `Dest`, its `A` is an *action*. An action of the type `GoTo` has a destination as its `D`, and an action of the type `URI` has an address as its `URI`.

```fern
<<links>>=
// Where a link goes: the index of a page of the document, or an
// address, which is a URI.
pub enum Target { ToPage(i32), ToAddress(string) }

// A link of a page: its rectangle on the page, and where it goes.
pub struct Link { box: Box, target: Target }

// The address of the action of the item `item`, or "" for an item with
// no action of the type `URI`. The cost of the reads is with it.
function (d: Document) address_of(item: pdf.Object, spent: i64): (string, i64) {
  let (action, first) = d.resolved_within(get(item, "A"), spent);
  let (kind, second) = d.resolved_within(get(action, "S"), spent + first);
  let (address, third) = d.resolved_within(get(action, "URI"), spent + first + second);
  let cost = first + second + third + entry_count(action);
  if let pdf.Text(bytes) = address {
    return (if (name_of(kind) == "URI") { text(bytes) } else { "" }, cost);
  }
  return ("", cost);
}

// Where the link `item` goes, or None, and the cost of the reads.
function (d: Document) target_of(p: Places, item: pdf.Object, spent: i64): (Option[Target], i64) {
  let (dest, first) = d.dest_of(item, spent);
  if let pdf.Null = dest {
    let (address, second) = d.address_of(item, spent + first);
    return (if (address == "") { None } else { Some(ToAddress(address)) }, first + second);
  }
  let (page, second) = d.page_at(p, dest, spent + first);
  return (if (page < 0) { None } else { Some(ToPage(page)) }, first + second);
}

// The link of the annotation `item`, or None for an annotation that is
// not a link to a place. The cost of the reads is with it.
function (d: Document) link_of(p: Places, item: pdf.Object, spent: i64): (Option[Link], i64) {
  let (kind, first) = d.resolved_within(get(item, "Subtype"), spent);
  if (name_of(kind) != "Link") {
    return (None, first + entry_count(item));
  }
  let (rect, second) = d.resolved_within(get(item, "Rect"), spent + first);
  let (target, third) = d.target_of(p, item, spent + first + second);
  let cost = first + second + third + entry_count(item);
  if let Some(found) = target {
    return (Some(Link { box: d.rect_of(rect), target: found }), cost);
  }
  return (None, cost);
}

// The links of the page `p`, and the cost of the reads.
pub function (d: Document) links_with_cost(p: Page): (Link[], i64) {
  let out: Link[] = [];
  let (items, spent) = d.annots(p);
  if (items.len() == 0) {
    return (out, spent);
  }
  let places = d.destinations();
  for item in items {
    if (out.len() >= ANNOTATIONS || spent > budget(d.limit)) {
      break;
    }
    let (dict, cost) = d.resolved_within(item, spent);
    let (found, more) = d.link_of(places, dict, spent + cost + 1i64);
    spent += cost + more + 1i64;
    if let Some(link) = found {
      out = out.append(link);
    }
  }
  return (out, spent);
}

// The links of the page `p`, in the order of the page.
pub function (d: Document) links(p: Page): Link[] {
  let (out, _) = d.links_with_cost(p);
  return out;
}
```

### Optional content

`OCProperties` of the catalog has the optional content of a document. Its `OCGs` array has each group. Its `D` is the configuration that a reader starts with. `BaseState` of `D` is the state of each group: `ON` or `OFF`. The groups of the `ON` array of `D` are then on, and the groups of its `OFF` array are then off.

The `AS` array of `D` has usage dictionaries. A usage dictionary with the `Event` `View` and the `Category` `View` applies when a reader shows a page on a screen. Each group of its `OCGs` then has the state that the `ViewState` of the group gives. That value is in the `View` dictionary of the `Usage` of the group.

Content names a group with an `OC` value. The value can also be a *membership dictionary*, which has the `Type` `OCMD`. Its `OCGs` is a group or an array of groups, and its `P` is a policy: `AllOn`, `AnyOn`, `AnyOff` or `AllOff`.

The `VE` of a membership dictionary is a *visibility expression*: an array of an operator and its operands. The operator is `And`, `Or` or `Not`. An operand is a group or an expression.

```fern
<<optional content>>=
// The state of the optional content of a document. `hidden` has 1 at the
// number of the object of each group that is off. It is empty for a
// document with no optional content.
pub struct Layers { hidden: u8[] }

// The most arrays that a visibility expression has, one in the other,
// and the most operands that the module reads for one expression.
const EXPRESSION: i32 = 32;

const OPERANDS: i32 = 1024;

const OPERATORS: string[] = ["And", "Or", "Not"];

// The result of a visibility expression: whether it is true, the cost of
// the reads, and the count of the operands that the module read.
struct Verdict { shows: bool, cost: i64, count: i32 }

// `hidden` with `value` at the number of each reference of the array `o`.
function with_groups(own hidden: u8[], o: pdf.Object, value: u8): u8[] {
  let pdf.List(items) = o else {
    return hidden;
  };
  for item in items {
    if let pdf.Ref(n) = item {
      if (n > 0 && n < hidden.len()) {
        hidden = hidden.with(n, value);
      }
    }
  }
  return hidden;
}

// Whether `o` is the name `name` or an array with that name.
function names(o: pdf.Object, name: string): bool {
  if let pdf.List(items) = o {
    for item in items {
      if (name_of(item) == name) {
        return true;
      }
    }
    return false;
  }
  return name_of(o) == name;
}

// `hidden` after the usage dictionary `usage` of a configuration, for a
// reader that shows a page on a screen. `spent` is the cost of the reads
// before these, and the cost of these reads is with the result.
function (d: Document) with_usage(own hidden: u8[], usage: pdf.Object, spent: i64): (u8[], i64) {
  let cost = entry_count(usage);
  if (name_of(get(usage, "Event")) != "View" || !names(d.resolved(get(usage, "Category")), "View")) {
    return (hidden, cost);
  }
  let pdf.List(groups) = d.resolved(get(usage, "OCGs")) else {
    return (hidden, cost);
  };
  for item in groups {
    let pdf.Ref(n) = item else {
      continue;
    };
    if (n <= 0 || n >= hidden.len() || spent + cost > d.limit as i64) {
      continue;
    }
    let (group, more) = d.object_with_cost(n);
    let state = name_of(d.get(d.get(d.get(group, "Usage"), "View"), "ViewState"));
    cost += more + 1i64;
    if (state == "ON" || state == "OFF") {
      hidden = hidden.with(n, if (state == "OFF") { 1u8 } else { 0u8 });
    }
  }
  return (hidden, cost);
}

// The state of the optional content of the document in the configuration
// that a reader starts with, for a reader that shows a page on a screen.
pub function (d: Document) layers(): Layers {
  let properties = d.get(d.catalog(), "OCProperties");
  let pdf.Dict(_) = properties else {
    return Layers { hidden: [] };
  };
  let config = d.resolved(get(properties, "D"));
  let hidden = __alloc_u8(d.places.len());
  if (name_of(d.resolved(get(config, "BaseState"))) == "OFF") {
    hidden = with_groups(hidden, d.resolved(get(properties, "OCGs")), 1u8);
  }
  hidden = with_groups(hidden, d.resolved(get(config, "ON")), 0u8);
  hidden = with_groups(hidden, d.resolved(get(config, "OFF")), 1u8);
  let spent = 0i64;
  if let pdf.List(usages) = d.resolved(get(config, "AS")) {
    for usage in usages {
      let (next, cost) = d.with_usage(hidden, d.resolved(usage), spent);
      hidden = next;
      spent += cost;
    }
  }
  return Layers { hidden: hidden };
}

// Whether the content of the group that `o` refers to shows, and the
// cost of the reads. A group that is off hides its content only when
// its `Intent` has `View` or `All`. A group with no `Intent` has `View`.
function (d: Document) group_shows(l: Layers, o: pdf.Object, spent: i64): (bool, i64) {
  let pdf.Ref(n) = o else {
    return (true, 0i64);
  };
  if (n <= 0 || n >= l.hidden.len() || l.hidden[n] == 0u8) {
    return (true, 0i64);
  }
  let (group, first) = d.resolved_within(o, spent);
  let (intent, second) = d.resolved_within(get(group, "Intent"), spent + first);
  let cost = first + second + entry_count(group);
  if let pdf.Null = intent {
    return (false, cost);
  }
  return (!(names(intent, "View") || names(intent, "All")), cost);
}

// The visibility expression `o`. `o` is a group, or an array of an
// operator and its operands. `depth` is the count of the arrays that `o`
// is in. `seen` is the count of the operands that the module read before
// this one. An array that the module cannot read is true.
function (d: Document) expressed(l: Layers, o: pdf.Object, depth: i32, spent: i64, seen: i32): Verdict {
  let (value, cost) = d.resolved_within(o, spent);
  let pdf.List(items) = value else {
    let (shows, more) = d.group_shows(l, o, spent + cost);
    return Verdict { shows: shows, cost: cost + more, count: seen + 1 };
  };
  let operator = if (items.len() > 1) { name_of(items[0]) } else { "" };
  if (depth >= EXPRESSION || !OPERATORS.contains(operator)) {
    return Verdict { shows: true, cost: cost, count: seen + 1 };
  }
  let all = operator != "Or";
  let count = seen + 1;
  for k in 1..items.len() {
    if (count > OPERANDS) {
      break;
    }
    let inner = d.expressed(l, items[k], depth + 1, spent + cost, count);
    cost += inner.cost;
    count = inner.count;
    if (operator == "Not" || inner.shows != all) {
      return Verdict { shows: inner.shows != (operator == "Not"), cost: cost, count: count };
    }
  }
  return Verdict { shows: all, cost: cost, count: count };
}

// Whether the counts `on` and `off` of the groups of a membership
// dictionary show its content with the policy `policy`.
function agreed(policy: string, on: i32, off: i32): bool {
  if (on + off == 0) {
    return true;
  }
  if (policy == "AllOn") {
    return off == 0;
  }
  if (policy == "AnyOff") {
    return off > 0;
  }
  return if (policy == "AllOff") { on == 0 } else { on > 0 };
}

// Whether the content of the membership dictionary `dict` shows, and the
// cost of the reads. The content of an expression with too many operands
// shows.
function (d: Document) member_shows(l: Layers, dict: pdf.Object, spent: i64): (bool, i64) {
  let (expression, first) = d.resolved_within(get(dict, "VE"), spent);
  if let pdf.List(_) = expression {
    let found = d.expressed(l, expression, 0, spent + first, 0);
    return (found.shows || found.count > OPERANDS, first + found.cost + found.count as i64);
  }
  let (groups, second) = d.resolved_within(get(dict, "OCGs"), spent + first);
  let (policy, third) = d.resolved_within(get(dict, "P"), spent + first + second);
  let cost = first + second + third;
  let items = if let pdf.List(many) = groups { many } else { [get(dict, "OCGs")] };
  let (on, off) = (0, 0);
  for item in items {
    let pdf.Ref(_) = item else {
      continue;
    };
    if (spent + cost > d.limit as i64) {
      break;
    }
    let (shows, more) = d.group_shows(l, item, spent + cost);
    cost += more + 1i64;
    if (shows) {
      on += 1;
    } else {
      off += 1;
    }
  }
  return (agreed(name_of(policy), on, off), cost);
}

// Whether content with the `OC` value `o` shows, and the cost of the
// reads. `o` refers to a group or to a membership dictionary. `spent` is
// the cost of the reads before these.
pub function (d: Document) shows_with_cost(l: Layers, o: pdf.Object, spent: i64): (bool, i64) {
  if (l.hidden.len() == 0) {
    return (true, 0i64);
  }
  let (dict, cost) = d.resolved_within(o, spent);
  if (name_of(get(dict, "Type")) == "OCMD") {
    let (shows, more) = d.member_shows(l, dict, spent + cost);
    return (shows, cost + more + entry_count(dict));
  }
  let (shows, more) = d.group_shows(l, o, spent + cost);
  return (shows, cost + more);
}

// Whether content with the `OC` value `o` shows.
pub function (d: Document) shows(l: Layers, o: pdf.Object): bool {
  let (shows, _) = d.shows_with_cost(l, o, 0i64);
  return shows;
}
```
