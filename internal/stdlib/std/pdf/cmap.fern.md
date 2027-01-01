# The character maps of PDF files

This module reads the character maps of the composite fonts of a PDF file. Such a map gives the lengths of the codes of a string, and it gives a *character identifier* to each code. `std/pdf/font` uses it.

## Model

A composite font finds a glyph in two steps. Its character map gives an identifier to a code. Its font program or its tables then give a glyph, a width and a place to the identifier. The identifier is a number in a *character collection*, such as Adobe-Japan1. A collection has the glyphs of one language, and each identifier has the same character in each font of the collection.

A file can name a map that each reader knows, or it can hold the map in a stream. `named(name)` gives one of the *predefined* maps, and `read_map` reads the bytes of a stream. `identity(vertical)` is the map of `Identity-H` and `Identity-V`, whose codes are identifiers.

`m.length_at(b, at)` gives the length of the code at one place of a string. `m.id(n, code)` gives the identifier of a code of `n` bytes. `m.code_for(id)` gives the bytes of a code with that identifier.

`texts(collection)` gives the characters of the identifiers of a collection. A reader finds the text of a font with these, when the file does not give the text.

The tables are in `std/pdf/cmap/tables`. They come from the files that Adobe makes for the readers of PDF files. Their licence is in that module and in `licenses/pdf-cmap`.

### The data of a predefined map

A map is a list of ranges, and the identifiers of a range follow each other. Many maps are almost the same as another map: a map for vertical text has different identifiers for some marks only. Such a map has a *parent*, and it holds only the ranges that differ. Thus a `CodeMap` has layers, and the first layer with a code gives its identifier.

Most characters of a collection are in its UTF-16 map. The tables have only the identifiers whose character that map does not give.

## Contracts

- A file from another program is not trusted. No map makes the module read outside an array, recurse without a limit, or loop without an end.
- `named` knows the predefined maps of ISO 32000-2, without the `Identity` maps. Each other name gives `None`.
- A code that a map does not have has the identifier 0, which is the glyph of a missing character. In a map with no ranges, each code has the identifier -1.
- A code has the length of the first code range that has each of its bytes. When no range has the code, the length is that of the range that has the most bytes from its start. When no range has its first byte, the length is the shortest one of the map.
- A code at the end of a string has no more bytes than the string has there.
- When two ranges of a stream have the same code, the one with the larger start gives the identifier.
- `texts` knows the collections `GB1`, `CNS1`, `Japan1` and `Korea1` of Adobe. An identifier with no character has the value `UNKNOWN`. A character with a variation selector has the value of the character alone.
- `m.cost()` is the work to make the map, for the budget of a caller.

## Executable example

```fern test name=std-pdf-cmap-example
import "std/pdf/cmap";
import "std/option";

function main(): i32 {
  let Some(m) = cmap.named("90ms-RKSJ-H") else {
    return 1;
  };
  let b = [0x82u8, 0xa0u8, 0x41u8];
  if m.length_at(b, 0) != 2 || m.length_at(b, 2) != 1 { return 2; }
  let id = m.id(2, 0x82a0i64);
  if id != 843 { return 3; }
  let Some(t) = cmap.texts(m.collection) else {
    return 4;
  };
  let (point, before) = t.value(id);
  if point != 0x3042 || before != "" { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module reads the character maps of the composite fonts of PDF files.
import "core/cmp";
import "std/base64";
import "std/deflate";
import "std/i32";
import "std/i64";
import "std/number_parse";
import "std/option";
import "std/pdf";
import "std/pdf/cmap/tables";
import "std/pdf/read";
import "std/result";
import "std/string";
import "std/utf8";

<<codes>>

<<maps>>

<<predefined maps>>

<<map streams>>

<<collections>>
```

### Codes

A code has 1 to 4 bytes, and two codes with the same value and different lengths are different codes. A *key* is one number for the two parts.

```fern
<<codes>>=
// The character U+FFFD, for a code with no known text.
pub const UNKNOWN: i32 = 0xfffd;

// The codes of `bytes` bytes from `low` to `high`. Each byte of a code is
// in the range of that byte of `low` and `high`.
pub struct Codes { bytes: i32, low: i64, high: i64 }

// The value of the bytes of `b`, the most significant byte first. A
// string of more than 4 bytes has the value of its last 4 bytes.
pub function code_of(b: [u8]): i64 {
  let value = 0i64;
  let from = (b.len() - 4).max(0);
  for k in from..b.len() {
    value = value * 256i64 + b[k] as i64;
  }
  value
}

// The `n` bytes of the code `code`.
pub function bytes_of(n: i32, code: i64): u8[] {
  let out: u8[] = [];
  for k in 0..n {
    out = out.append((code >> (8 * (n - 1 - k)) as i64 & 255i64) as u8);
  }
  out
}

// The key of the code `code` of `bytes` bytes.
pub function key_of(bytes: i32, code: i64): i64 {
  bytes as i64 * 4294967296i64 + code
}

// The bytes of the string `o`, or no bytes.
pub function string_of(o: pdf.Object): u8[] {
  if let pdf.Text(bytes) = o {
    return bytes;
  }
  []
}

// `spaces` and then the ranges of codes in `operands`.
pub function with_spaces(own spaces: Codes[], operands: [pdf.Object]): Codes[] {
  let k = 0;
  while k + 1 < operands.len() {
    let low = string_of(operands[k]);
    if low.len() >= 1 && low.len() <= 4 {
      spaces = spaces.append(Codes { bytes: low.len(), low: code_of(low), high: code_of(string_of(operands[k + 1])) });
    }
    k += 2;
  }
  spaces
}

// The count of the bytes from `at` in `b` that are in `c`, from the first
// byte of a code to the first byte that is not.
function (c: Codes) agreed(b: [u8], at: i32): i32 {
  let n = 0;
  while n < c.bytes && at + n < b.len() {
    let shift = (8 * (c.bytes - 1 - n)) as i64;
    let byte = b[at + n] as i64;
    if byte < (c.low >> shift & 255i64) || byte > (c.high >> shift & 255i64) {
      return n;
    }
    n += 1;
  }
  n
}
```

### Maps

```fern
<<maps>>=
// The ranges of one map, in the order of their keys. The key `lows[k] + i`
// has the identifier `ids[k] + i`.
struct Layer { lows: i64[], highs: i64[], ids: i32[] }

// A character map. `collection` is the name of its character collection,
// or "". `fixed` is the one length of its codes, or 0. In a map with
// `same`, a code is an identifier.
pub struct CodeMap { same: bool, vertical: bool, collection: string, spaces: Codes[], fixed: i32, layers: Layer[] }

// The one length of the codes of `spaces`, or 0 when the lengths differ.
function fixed_of(spaces: [Codes]): i32 {
  if spaces.len() == 0 {
    return 2;
  }
  for s in spaces {
    if s.bytes != spaces[0].bytes {
      return 0;
    }
  }
  spaces[0].bytes
}

// The map with the code ranges `spaces` and no identifiers. With no
// ranges, a code has two bytes.
pub function bare(spaces: Codes[], vertical: bool): CodeMap {
  CodeMap { same: false, vertical: vertical, collection: "", spaces: spaces, fixed: fixed_of(spaces), layers: [] }
}

// The map whose codes of two bytes are identifiers.
pub function identity(vertical: bool): CodeMap {
  let m = bare([], vertical);
  CodeMap { ...m, same: true }
}

// The identifier of the key `key` in `l`, or -1.
function (l: Layer) at(key: i64): i32 {
  let low = 0;
  let high = l.lows.len();
  while low < high {
    let mid = (low + high) / 2;
    if l.lows[mid] <= key {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low == 0 || l.highs[low - 1] < key {
    return -1;
  }
  l.ids[low - 1] + (key - l.lows[low - 1]) as i32
}

// The identifier of the code `code` of `n` bytes, or 0. A map with no
// ranges gives -1.
pub function (m: CodeMap) id(n: i32, code: i64): i32 {
  if m.same {
    return if code >= 0i64 && code < 65536i64 { code as i32 } else { 0 };
  }
  if m.layers.len() == 0 {
    return -1;
  }
  let key = key_of(n, code);
  for l in m.layers {
    let id = l.at(key);
    if id >= 0 {
      return id;
    }
  }
  0
}

// The bytes of a code whose identifier is `id`, or no bytes.
pub function (m: CodeMap) code_for(id: i32): u8[] {
  if m.same {
    return if id > 0 && id < 65536 { bytes_of(2, id as i64) } else { [] };
  }
  for l in m.layers {
    for k in 0..l.lows.len() {
      let key = l.lows[k] + (id - l.ids[k]) as i64;
      if id > 0 && id >= l.ids[k] && key <= l.highs[k] {
        let n = (key >> 32i64) as i32;
        let code = key & 4294967295i64;
        // A layer above this one can have another identifier for the code.
        if m.id(n, code) == id {
          return bytes_of(n, code);
        }
      }
    }
  }
  []
}

// The number of the bytes of the code at `at` in `b`, which has a byte
// there.
pub function (m: CodeMap) length_at(b: [u8], at: i32): i32 {
  let left = b.len() - at;
  if m.fixed > 0 {
    return m.fixed.min(left);
  }
  let best = 0;
  let length = 4;
  for s in m.spaces {
    let n = s.agreed(b, at);
    if n == s.bytes {
      return n;
    }
    if n > best || n == best && s.bytes < length {
      best = n;
      length = s.bytes;
    }
  }
  length.min(left)
}

// The work to make `m`: 1 for each of its ranges.
pub function (m: CodeMap) cost(): i64 {
  let total = 0i64;
  for l in m.layers {
    total += l.lows.len() as i64;
  }
  total
}
```

### The predefined maps

`tables.MAPS` has one row for each map. The data of a row is compressed. It has three lists of numbers in the format LEB128, one after the other: the length of each range less 1, its low code, and its identifier. A code and an identifier are the difference from the end of the range before it. The differences of an identifier have a sign, which is the lowest bit.

```fern
<<predefined maps>>=
// The most bytes of the data of a row after its expansion.
const EXPANDED: i32 = 1048576;

// The number at `at` in `b`, and the position after it.
function number_at(b: [u8], at: i32): (i64, i32) {
  let value = 0i64;
  let shift = 0i64;
  while at < b.len() && b[at] >= 128u8 && shift < 56i64 {
    value |= (b[at] & 127u8) as i64 << shift;
    shift += 7i64;
    at += 1;
  }
  if at >= b.len() {
    return (value, at);
  }
  (value | (b[at] & 127u8) as i64 << shift, at + 1)
}

// The bytes of the field `text` of a row.
function expanded(text: string): u8[] {
  let Ok(packed) = base64.decode(text) else {
    return [];
  };
  if let Ok(data) = deflate.inflate(packed, EXPANDED) {
    return data.out;
  }
  []
}

// The layer of the data `b`, with the counts `counts` of its ranges for
// each length of a code.
function layer_of(counts: string, b: [u8]): Layer {
  let sizes = counts.split(",").map((part: string): i32 => part.parse[i32]().unwrap_or(0));
  let spans: i64[] = [];
  let at = 0;
  for size in sizes {
    for _ in 0..size {
      let (span, next) = number_at(b, at);
      spans = spans.append(span);
      at = next;
    }
  }
  let lows: i64[] = [];
  let highs: i64[] = [];
  let ids: i32[] = [];
  for bytes in 0..sizes.len() {
    let key = key_of(bytes + 1, 0i64);
    for _ in 0..sizes[bytes] {
      let (gap, next) = number_at(b, at);
      let high = key + gap + spans[lows.len()];
      lows = lows.append(key + gap);
      highs = highs.append(high);
      key = high + 1i64;
      at = next;
    }
  }
  let id = 0i64;
  for k in 0..lows.len() {
    let (gap, next) = number_at(b, at);
    id += if (gap & 1i64) == 0i64 { gap >> 1i64 } else { -(gap >> 1i64) - 1i64 };
    ids = ids.append(id as i32);
    at = next;
    id += highs[k] - lows[k] + 1i64;
  }
  Layer { lows: lows, highs: highs, ids: ids }
}

// The code ranges in the field `text` of a row, as `00-80,8140-FEFE`.
function spaces_in(text: string): Codes[] {
  let out: Codes[] = [];
  for part in text.split(",") {
    if let Some((low, high)) = part.split_once("-") {
      out = out.append(Codes { bytes: low.len() / 2, low: low.parse_radix[i64](16).unwrap_or(0i64), high: high.parse_radix[i64](16).unwrap_or(0i64) });
    }
  }
  out
}

// The predefined map `name`.
pub function named(name: string): Option[CodeMap] {
  for row in tables.MAPS {
    if row.starts_with(name) && row.len() > name.len() && row[name.len()] == 32u8 {
      let f = row.split(" ");
      let layers = [layer_of(f[5], expanded(f[6]))];
      if let Some(parent) = named(f[1]) {
        layers = layers.concat(parent.layers);
      }
      let spaces = spaces_in(f[4]);
      return Some(CodeMap { same: false, vertical: f[2] == "1", collection: f[3], spaces: spaces, fixed: fixed_of(spaces), layers: layers });
    }
  }
  None
}
```

### The maps in the streams of a file

A map in a stream is a program in PostScript. Only the operators that end a list have a meaning for this module, and the operands of each one are the list. The program can start from another map, which `usecmap` names.

```fern
<<map streams>>=
// What a stream has: the ranges of its codes, its identifiers with their
// keys, the name of the map that it starts from or "", and its writing
// mode or -1.
struct Listed { spaces: Codes[], lows: i64[], highs: i64[], ids: i32[], parent: string, mode: i32 }

// `s` with the ranges in `operands`. A range has `size` operands: 3, or 2
// for one code.
function (own s: Listed) with_ids(operands: [pdf.Object], size: i32): Listed {
  let Listed { spaces, lows, highs, ids, parent, mode } = s;
  let k = 0;
  while k + size <= operands.len() {
    let first = string_of(operands[k]);
    let low = code_of(first);
    let high = code_of(string_of(operands[k + size - 2]));
    let id = read.int_of(operands[k + size - 1], -1);
    if first.len() >= 1 && first.len() <= 4 && high >= low && id >= 0 && id < 65536 {
      lows = lows.append(key_of(first.len(), low));
      highs = highs.append(key_of(first.len(), high.min(low + 65535i64)));
      ids = ids.append(id);
    }
    k += size;
  }
  Listed { spaces: spaces, lows: lows, highs: highs, ids: ids, parent: parent, mode: mode }
}

// What the bytes `stream` of a map have.
function listed(stream: [u8]): Listed {
  let s = Listed { spaces: [], lows: [], highs: [], ids: [], parent: "", mode: -1 };
  let at = 0;
  loop {
    let Some(op) = read.operation_at(stream, at) else {
      break;
    };
    at = op.next;
    s = s.after(op.operator, op.operands);
  }
  s
}

// `s` after the operator `name` of a map.
function (own s: Listed) after(name: string, operands: pdf.Object[]): Listed {
  let n = operands.len();
  match name {
    "endcodespacerange" => Listed { ...s, spaces: with_spaces(s.spaces, operands) },
    "endcidrange" => s.with_ids(operands, 3),
    "endcidchar" => s.with_ids(operands, 2),
    "usecmap" => if n > 0 { Listed { ...s, parent: read.name_of(operands[n - 1]) } } else { s },
    "def" => if n > 1 && read.name_of(operands[n - 2]) == "WMode" { Listed { ...s, mode: read.int_of(operands[n - 1], 0) } } else { s },
    _ => s,
  }
}

// The layer of the ranges of `s`, in the order of their keys.
function (s: Listed) layer(): Layer {
  let turns: i32[] = [];
  for k in 0..s.lows.len() {
    turns = turns.append(k);
  }
  let sorted = cmp.sort_by_in_place(turns, (a: i32, b: i32): i32 => {
    let by_key = s.lows[a].cmp(s.lows[b]);
    if by_key == 0 { a.cmp(b) } else { by_key }
  });
  Layer { lows: sorted.map((k: i32): i64 => s.lows[k]), highs: sorted.map((k: i32): i64 => s.highs[k]), ids: sorted.map((k: i32): i32 => s.ids[k]) }
}

// The map with the name `name`: a predefined map, an `Identity` map, or
// `None`.
pub function known(name: string): Option[CodeMap] {
  if name == "Identity-H" || name == "Identity-V" {
    return Some(identity(name == "Identity-V"));
  }
  named(name)
}

// The map in the bytes `stream`. `parent` is the map that its dictionary
// names. Without one, the stream can name its parent.
pub function read_map(stream: [u8], parent: Option[CodeMap]): CodeMap {
  let s = listed(stream);
  let below = if parent.is_some() { parent } else { known(s.parent) };
  let layers: Layer[] = if s.lows.len() > 0 { [s.layer()] } else { [] };
  let Some(p) = below else {
    let m = bare(s.spaces, s.mode == 1);
    return CodeMap { ...m, layers: layers };
  };
  let spaces = if s.spaces.len() > 0 { s.spaces } else { p.spaces };
  let vertical = if s.mode >= 0 { s.mode == 1 } else { p.vertical };
  let under: Layer[] = if p.same { [Layer { lows: [key_of(2, 0i64)], highs: [key_of(2, 65535i64)], ids: [0] }] } else { p.layers };
  CodeMap { same: p.same && layers.len() == 0, vertical: vertical, collection: p.collection, spaces: spaces, fixed: fixed_of(spaces), layers: layers.concat(under) }
}
```

### The characters of a collection

```fern
<<collections>>=
// The first number of a text of more than one character in the data of a
// collection.
const MANY: i32 = 1114112;

// The characters of the identifiers of a collection. `points[id]` is the
// character of `id`, or 0. From `MANY`, it is the index of a text in
// `many`.
pub struct Texts { points: i32[], many: string[] }

// The characters of no collection.
pub function no_texts(): Texts {
  Texts { points: [], many: [] }
}

// The last character of the identifier `id`, and the text before it.
pub function (t: Texts) value(id: i32): (i32, string) {
  let point = if id > 0 && id < t.points.len() { t.points[id] } else { 0 };
  if point == 0 {
    return (UNKNOWN, "");
  }
  if point < MANY || point - MANY >= t.many.len() {
    return (point, "");
  }
  let all = t.many[point - MANY].chars();
  let end = all.len() - 1;
  (all[end] as i32, utf8.encode_all(all.slice(0, end)))
}

// The character of the code `code` of `n` bytes of a UTF-16 map.
function point_of(n: i64, code: i64): i32 {
  if n == 2i64 {
    return code as i32;
  }
  65536 + ((code >> 16i64) as i32 - 0xd800 << 10) + ((code & 65535i64) as i32 - 0xdc00)
}

// `points` with the character of each identifier of the UTF-16 layer `l`
// that has none. The first code of an identifier gives its character.
function with_codes(own points: i32[], l: Layer): i32[] {
  for k in 0..l.lows.len() {
    let bytes = l.lows[k] >> 32i64;
    let code = l.lows[k] & 4294967295i64;
    for i in 0..(l.highs[k] - l.lows[k]) as i32 + 1 {
      let id = l.ids[k] + i;
      let point = point_of(bytes, code + i as i64);
      if id > 0 && id < points.len() && point > 0 && points[id] == 0 {
        points = points.with(id, point);
      }
    }
  }
  points
}

// `points` with the characters of the layer `l`, whose codes are
// identifiers.
function with_points(own points: i32[], l: Layer): i32[] {
  for k in 0..l.lows.len() {
    let first = (l.lows[k] & 4294967295i64) as i32;
    for i in 0..(l.highs[k] - l.lows[k]) as i32 + 1 {
      points = points.with(first + i, l.ids[k] + i);
    }
  }
  points
}

// The characters of the collection `name`, for example `Japan1`.
pub function texts(name: string): Option[Texts] {
  for row in tables.COLLECTIONS {
    let f = row.split(" ");
    if f[0] == name {
      let Some(unicode) = named(f[1]) else {
        return None;
      };
      let points = __alloc_i32(65536);
      for l in unicode.layers {
        points = with_codes(points, l);
      }
      points = with_points(points, layer_of(f[2], expanded(f[3])));
      let many = utf8.from_bytes_lossy(expanded(f[4])).split("\n");
      return Some(Texts { points: points, many: many });
    }
  }
  None
}
```
