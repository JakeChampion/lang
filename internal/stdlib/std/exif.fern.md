# EXIF data

This module reads the orientation and the place of a photo from its EXIF data.

## Model

EXIF data is a small TIFF file with no image: a header, then directories. The first two bytes give the byte order, `II` for the order of Intel and `MM` for the order of Motorola. A directory has entries of 12 bytes. An entry has a tag, a type, a count, and a value of four bytes or the offset of a longer value.

The first directory has the orientation. It also has the offset of a second directory with the data of the satellite receiver. That directory has the latitude and the longitude, each as degrees, minutes and seconds with a letter for the half of the earth.

A JPEG file has EXIF data in a segment, and `std/jpeg` finds it. `exif` of that module gives the data without the name `Exif` in front of it.

## Contracts

`orientation` gives a number from 1 to 8, and 1 is an upright picture. Data that the function cannot read gives 1.

`place` gives `None` when the data has no latitude or no longitude. It also gives `None` when one of them is out of its range, and when both are 0. Many cameras write zeros when they do not know the place. Minutes or seconds with the divisor 0 are 0.

`upright` changes only bytes of the data, and not its length. The offsets in it stay correct.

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
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the orientation and the place of a photo from its EXIF
// data.
import "std/f64";
import "std/i32";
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
