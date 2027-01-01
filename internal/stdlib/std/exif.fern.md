# EXIF data

This module reads the orientation and the place of a photo from its EXIF data.

## Model

EXIF data is a small TIFF file with no image: a header, then directories. The first two bytes give the byte order, `II` for the order of Intel and `MM` for the order of Motorola. A directory has entries of 12 bytes. An entry has a tag, a type, a count, and a value of four bytes or the offset of a longer value.

The first directory has the orientation. It also has the offset of a second directory with the data of the satellite receiver. That directory has the latitude and the longitude, each as degrees, minutes and seconds with a letter for the half of the earth.

A JPEG file has EXIF data in a segment, and `std/jpeg` finds it. `exif` of that module gives the data without the name `Exif` in front of it.

A HEIC file and an AVIF file are HEIF files. A HEIF file is a list of boxes, and the box `meta` near its start describes its items. EXIF data is one item, and its bytes can be at any offset of the file.

## Contracts

`orientation` gives a number from 1 to 8, and 1 is an upright picture. Data that the function cannot read gives 1.

`place` gives `None` when the data has no latitude or no longitude. It also gives `None` when one of them is out of its range, and when both are 0. Many cameras write zeros when they do not know the place. Minutes or seconds with the divisor 0 are 0.

`upright` changes only bytes of the data, and not its length. The offsets in it stay correct.

`in_heif` reads the start of a HEIF file. It gives the part of the file that has the EXIF item, and `of_item` gives the EXIF data in the bytes of that part. The result is `None` when the start does not have the whole box `meta`, or when the item is in more than one part. A HEIF file has its turn in a different box, so a caller must not use the orientation of its EXIF data.

No function reads outside the data. An entry or an offset that points outside it is not there.

## Executable example

```fern test name=std-exif-example
import "std/exif";

function main(): i32 {
  // One entry: the orientation 6, in the byte order of Intel.
  let data = [73u8, 73u8, 42u8, 0u8, 8u8, 0u8, 0u8, 0u8, 1u8, 0u8, 18u8, 1u8, 3u8, 0u8, 1u8, 0u8, 0u8, 0u8, 6u8, 0u8, 0u8, 0u8];
  if (exif.orientation(data) != 6) { return 1; }
  if (exif.place(data).is_some()) { return 2; }
  if (exif.orientation(exif.upright(data)) != 1) { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<directories>>

<<orientation>>

<<place>>

<<HEIF files>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the orientation and the place of a photo from its EXIF
// data.
import "std/f64";
import "std/i32";
import "std/i64";
import "std/option";
```

### `directories`

A corrupt count can be larger than the data, so `directory` limits it to the entries that the data has.

```fern
<<directories>>=
function little(data: [u8]): bool {
  data[0] == 73u8
}

function word(data: [u8], at: i32): i32 {
  if little(data) { data[at] as i32 | data[at + 1] as i32 << 8 } else { data[at] as i32 << 8 | data[at + 1] as i32 }
}

function long(data: [u8], at: i32): i64 {
  let (low, high) = if little(data) { (at, at + 2) } else { (at + 2, at) };
  word(data, low) as i64 | word(data, high) as i64 << 16
}

// The first entry of the directory at the offset `offset`, and how many of
// its entries the data has.
function directory(data: [u8], offset: i64): (i32, i32) {
  if data.len() < 14 || offset < 8i64 || offset > data.len() as i64 - 2i64 {
    return (0, 0);
  }
  let first = offset as i32 + 2;
  (first, word(data, offset as i32).min((data.len() - first) / 12))
}

// The index of the entry with the tag `tag` in the directory at `offset`.
function entry(data: [u8], offset: i64, tag: i32): Option[i32] {
  let (first, count) = directory(data, offset);
  for k in 0..count {
    if word(data, first + 12 * k) == tag {
      return Some(first + 12 * k);
    }
  }
  None
}

// The offset of the first directory.
function start(data: [u8]): i64 {
  if data.len() < 14 { 0i64 } else { long(data, 4) }
}
```

### `orientation`

The four bytes after the first directory give the offset of the second directory, which has a small picture. An edit makes that picture wrong. `upright` writes zeros there, and the readers then find no second directory.

```fern
<<orientation>>=
const ORIENTATION: i32 = 0x0112;

// The orientation in the EXIF data `data`: a number from 1 to 8. Data that
// has none gives 1, which is an upright picture.
pub function orientation(data: [u8]): i32 {
  let Some(at) = entry(data, start(data), ORIENTATION) else {
    return 1;
  };
  let value = word(data, at + 8);
  if value >= 1 && value <= 8 { value } else { 1 }
}

// The EXIF data `data` for an upright picture that changed: with the
// orientation 1, and with no small picture.
pub function upright(own data: u8[]): u8[] {
  if let Some(at) = entry(data, start(data), ORIENTATION) {
    let first = if little(data) { 1u8 } else { 0u8 };
    data = data.with(at + 8, first).with(at + 9, 1u8 - first);
  }
  let (first, count) = directory(data, start(data));
  let next = first + count * 12;
  if count > 0 && next + 4 <= data.len() {
    for i in next..next + 4 {
      data = data.with(i, 0u8);
    }
  }
  data
}
```

### `place`

A value is three fractions of eight bytes: the degrees, the minutes and the seconds. A camera can put the minutes as a decimal fraction with 0 seconds.

```fern
<<place>>=
// A place on the earth in degrees. The south and the west are negative.
pub struct Place { latitude: f64, longitude: f64 }

const PLACES: i32 = 0x8825;

// The fraction at the index `at`, or `zero` for the divisor 0.
function fraction(data: [u8], at: i32, zero: Option[f64]): Option[f64] {
  let below = long(data, at + 4);
  if below == 0i64 { zero } else { Some(long(data, at) as f64 / (below as f64)) }
}

// The angle with the tag `tag` in the directory at `offset`. The entry
// before it has the letter of the half of the earth, and `minus` is the
// letter of a negative angle.
function angle(data: [u8], offset: i64, tag: i32, minus: u8, most: f64): Option[f64] {
  let half = entry(data, offset, tag - 1)?;
  let at = entry(data, offset, tag)?;
  let from = long(data, at + 8);
  if long(data, at + 4) != 3i64 || from > data.len() as i64 - 24i64 {
    return None;
  }
  let k = from as i32;
  let degrees = fraction(data, k, None)? + fraction(data, k + 8, Some(0.0))? / 60.0 + fraction(data, k + 16, Some(0.0))? / 3600.0;
  if degrees > most {
    return None;
  }
  Some(if data[half + 8] == minus { -degrees } else { degrees })
}

// The place in the EXIF data `data`.
pub function place(data: [u8]): Option[Place] {
  let at = entry(data, start(data), PLACES)?;
  let offset = long(data, at + 8);
  // The letters are S and W.
  let latitude = angle(data, offset, 2, 83u8, 90.0)?;
  let longitude = angle(data, offset, 4, 87u8, 180.0)?;
  if latitude == 0.0 && longitude == 0.0 { None } else { Some(Place { latitude: latitude, longitude: longitude }) }
}
```

### `HEIF files`

A box has its size in four bytes and its name in four bytes, and then its content. The size 1 tells that eight more bytes have the size. The box `iinf` has the number and the name of each item. The box `iloc` has the offset and the length of each item, and the box says how many bytes each number has.

```fern
<<HEIF files>>=
// A part of a file.
pub struct Part { offset: i64, len: i64 }

// The number of `size` bytes at `at`, the highest byte first. A byte that
// the data does not have is 0.
function number(data: [u8], at: i32, size: i32): i64 {
  let n = 0i64;
  for k in at..at + size {
    n = n << 8 | (if k < data.len() { data[k] as i64 } else { 0i64 });
  }
  n
}

function name(a: u8, b: u8, c: u8, d: u8): i64 {
  number([a, b, c, d], 0, 4)
}

// The content of the first box `kind` between `from` and `to`, as its two
// ends. A box that ends after `to` is not there.
function box(data: [u8], from: i32, to: i32, kind: i64): Option[(i32, i32)] {
  let at = from;
  while at + 8 <= to {
    let (size, head) = if number(data, at, 4) == 1i64 { (number(data, at + 8, 8), 16) } else { (number(data, at, 4), 8) };
    if size < head as i64 || size > (to - at) as i64 {
      return None;
    }
    if number(data, at + 4, 4) == kind {
      return Some((at + head, at + size as i32));
    }
    at += size as i32;
  }
  None
}

// The number of the item with the EXIF data. `from` and `to` are the ends of
// the box `iinf`. Each item is a box `infe`, and its version 3 has a longer
// number.
function exif_item(data: [u8], from: i32, to: i32): Option[i64] {
  let at = from + (if number(data, from, 1) == 0i64 { 6 } else { 8 });
  loop {
    let (start, end) = box(data, at, to, name(105u8, 110u8, 102u8, 101u8))?;
    let long = if number(data, start, 1) == 3i64 { 4 } else { 2 };
    if start + 4 + long + 6 <= end && number(data, start + 6 + long, 4) == name(69u8, 120u8, 105u8, 102u8) {
      return Some(number(data, start + 4, long));
    }
    at = end;
  }
}

// The place of the item `id`. `from` and `to` are the ends of the box
// `iloc`.
function located(data: [u8], from: i32, to: i32, id: i64): Option[Part] {
  let version = number(data, from, 1);
  let sizes = number(data, from + 4, 2) as i32;
  let (offset, length, base) = (sizes >> 12, sizes >> 8 & 15, sizes >> 4 & 15);
  let index = if version == 0i64 { 0 } else { sizes & 15 };
  let wide = if version == 2i64 { 4 } else { 2 };
  let method = if version == 0i64 { 0 } else { 2 };
  let at = from + 6 + wide;
  while at + wide + method + 4 + base <= to {
    let start = at + wide + method + 2 + base;
    let parts = number(data, start, 2) as i32;
    if number(data, at, wide) == id {
      let first = start + 2 + index;
      if parts != 1 || first + offset + length > to || number(data, at + wide, method) != 0i64 {
        return None;
      }
      return Some(Part { offset: number(data, start - base, base) + number(data, first, offset), len: number(data, first + offset, length) });
    }
    at = start + 2 + parts * (index + offset + length);
  }
  None
}

// The part of a HEIF file, such as HEIC or AVIF, that has its EXIF item.
// `head` is the start of the file.
pub function in_heif(head: [u8]): Option[Part] {
  let (meta, end) = box(head, 0, head.len(), name(109u8, 101u8, 116u8, 97u8))?;
  let (items, items_end) = box(head, meta + 4, end, name(105u8, 105u8, 110u8, 102u8))?;
  let (places, places_end) = box(head, meta + 4, end, name(105u8, 108u8, 111u8, 99u8))?;
  let part = located(head, places, places_end, exif_item(head, items, items_end)?)?;
  if part.offset < 0i64 || part.len < 4i64 { None } else { Some(part) }
}

// The EXIF data in the bytes of an EXIF item. The first four bytes tell how
// many bytes are before it.
pub function of_item(item: [u8]): [u8] {
  let at = (4i64 + number(item, 0, 4)).min(item.len() as i64) as i32;
  item[at:item.len()]
}
```
