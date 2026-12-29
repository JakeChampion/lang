# PDF files

This module writes PDF files. It has the objects of a PDF file, a file of indirect objects, and pages that each show one image.

## Model

A PDF file is a list of *indirect objects*, each with a number from 1. An object is a null, a truth value, a number, a name, a string, an array, a dictionary or a reference to an indirect object. A *stream* is a dictionary and bytes. After the objects, the *cross-reference table* gives the offset of each object in the file, and the *trailer* names the first object to read.

`Object` is one object, and `Entry` is one key of a dictionary with its value. A `File` holds the indirect objects. `File.with_object` and `File.with_stream` add an object, and `File.count` is the number of the last one. `File.bytes(root, info)` gives the bytes of the file.

An `Image` holds the samples of a picture. `gray_image` takes one byte for each pixel, and `rgb_image` takes three. `mono_image` keeps one bit for each pixel. `jpeg_image` takes a JPEG file and keeps it as it is.

A `Page` is a size in points and the rectangle of its image. A point is 1/72 of an inch. `page(image, dpi)` makes a page of the size of the image at a number of pixels for each inch. `page_fit` puts the image in the centre of a page of a given size. `document(pages)` gives the bytes of a file with those pages, and `document_with` adds the title, the author and the creator.

## Contracts

- `document` writes PDF 1.4 with a cross-reference table. A file has no date and no identifier, so the same pages give the same bytes.
- `document` with no pages gives a file with an empty page tree. Some programs refuse to open such a file.
- The samples of a grey and an RGB image are compressed with `std/deflate`, with no predictor. A JPEG file is not decoded and not compressed again.
- A black-and-white image has the fax data of Group 4 from `std/fax` when they are smaller than its data from `std/deflate`.
- `gray_image`, `rgb_image` and `mono_image` give `None` for a width or a height below 1. They also give `None` for a number of bytes that is not that of the size.
- `jpeg_image` reads the size from the frame header. It gives `None` for bytes that are not a baseline, extended or progressive JPEG file of 8 bits with 1 or 3 components.
- A name can hold each byte but 0. A string that has a byte outside printable ASCII is written in hexadecimal.
- A title, an author or a creator outside ASCII is written as UTF-16 with a byte order mark.
- A number that is not finite is written as 0. A real number keeps 4 decimal places.
- The module does not read a PDF file: `std/pdf/read` does, and `std/pdf/text` reads the text of its pages. It does not write text, fonts, encryption or object streams.

## Executable example

```fern test name=std-pdf-example
import "std/option";
import "std/pdf";

function main(): i32 {
  // A grey image of 2 by 2 pixels, on a page of 1 inch by 1 inch.
  let Some(image) = pdf.gray_image(2, 2, [0u8, 85u8, 170u8, 255u8]) else { return 3; };
  let bytes = pdf.document([pdf.page(image, 2.0)]);
  if (bytes.len() < 8 || bytes[0] != 37u8 || bytes[1] != 80u8 || bytes[2] != 68u8 || bytes[3] != 70u8) {
    return 1;
  }
  if (pdf.gray_image(2, 2, [0u8]).is_some()) {
    return 2;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module writes PDF files.

<<objects>>

<<syntax>>

<<file>>

<<images>>

<<pages>>
```

### Objects

```fern
<<objects>>=
import "core/cmp";
import "std/binary";
import "std/deflate";
import "std/f64";
import "std/fax";
import "std/result";
import "std/string";
import "std/utf8";

// An object of a PDF file. `Text` is a string, and `Ref` is a reference to
// the indirect object of that number.
pub enum Object {
  Null,
  Bool(boolean),
  Int(i64),
  Real(f64),
  Name(string),
  Text(u8[]),
  List(Object[]),
  Dict(Entry[]),
  Ref(i32),
}

// One key of a dictionary, and its value.
pub struct Entry { key: string, value: Object }

pub function entry(key: string, value: Object): Entry {
  return Entry { key: key, value: value };
}

// The string object of a text of a person, for example a title. A text
// outside ASCII is UTF-16 with a byte order mark.
pub function text_string(text: string): Object {
  let ascii = true;
  for b in text.as_bytes() {
    if (b > 126u8) {
      ascii = false;
    }
  }
  if (ascii) {
    return Text(text.bytes());
  }
  let out: u8[] = [254u8, 255u8];
  for c in text.chars() {
    let cp = c as i32;
    if (cp >= 65536) {
      let v = cp - 65536;
      out = binary.append_u16_be(out, (55296 + (v >> 10)) as u16);
      out = binary.append_u16_be(out, (56320 + (v & 1023)) as u16);
    } else {
      out = binary.append_u16_be(out, cp as u16);
    }
  }
  return Text(out);
}
```

### Syntax

A name starts with `/`. A byte of a name that is not a regular character is `#` and two hexadecimal digits. A literal string is between `(` and `)`, with `\` before each `\`, `(` and `)`. A hexadecimal string is between `<` and `>`.

```fern
<<syntax>>=
function __pdf_text(own out: u8[], text: string): u8[] {
  return binary.append_bytes(out, text.as_bytes());
}

function __pdf_hex_digit(n: i32): u8 {
  return if (n < 10) { (48 + n) as u8 } else { (55 + n) as u8 };
}

function __pdf_hex(own out: u8[], b: u8): u8[] {
  return out.append(__pdf_hex_digit(b as i32 >> 4)).append(__pdf_hex_digit(b as i32 & 15));
}

// Whether a name holds the byte as it is: a printable character that is not
// a delimiter and not `#`.
function __pdf_regular(b: u8): boolean {
  if (b < 33u8 || b > 126u8) {
    return false;
  }
  for d in "#%()/<>[]{}".as_bytes() {
    if (b == d) {
      return false;
    }
  }
  return true;
}

function __pdf_name(own out: u8[], name: string): u8[] {
  out = out.append(47u8);
  for b in name.as_bytes() {
    if (__pdf_regular(b)) {
      out = out.append(b);
    } else {
      out = __pdf_hex(out.append(35u8), b);
    }
  }
  return out;
}

function __pdf_string(own out: u8[], bytes: [u8]): u8[] {
  let printable = true;
  for b in bytes {
    if (b < 32u8 || b > 126u8) {
      printable = false;
    }
  }
  if (!printable) {
    out = out.append(60u8);
    for b in bytes {
      out = __pdf_hex(out, b);
    }
    return out.append(62u8);
  }
  out = out.append(40u8);
  for b in bytes {
    if (b == 40u8 || b == 41u8 || b == 92u8) {
      out = out.append(92u8);
    }
    out = out.append(b);
  }
  return out.append(41u8);
}

// The text of a real number: 4 decimal places at most, and no exponent.
function __pdf_real(x: f64): string {
  if (x != x || x - x != 0.0) {
    return "0";
  }
  let text = x.to_string_prec(4);
  let end = text.len();
  let bytes = text.as_bytes();
  while (end > 0 && bytes[end - 1] == 48u8) {
    end -= 1;
  }
  if (end > 0 && bytes[end - 1] == 46u8) {
    end -= 1;
  }
  let short = text.take(end);
  return if (short == "-0" || short == "") { "0" } else { short };
}

// `out` and then the text of `o` in the syntax of PDF.
pub function append_object(own out: u8[], o: Object): u8[] {
  match (o) {
    Null => {
      return __pdf_text(out, "null");
    },
    Bool(b) => {
      return __pdf_text(out, b.to_string());
    },
    Int(n) => {
      return __pdf_text(out, n.to_string());
    },
    Real(x) => {
      return __pdf_text(out, __pdf_real(x));
    },
    Name(name) => {
      return __pdf_name(out, name);
    },
    Text(bytes) => {
      return __pdf_string(out, bytes);
    },
    List(items) => {
      return __pdf_list(out, items);
    },
    Dict(entries) => {
      return __pdf_dict(out, entries);
    },
    Ref(n) => {
      return __pdf_text(out, n.to_string() + " 0 R");
    }
  }
}

function __pdf_list(own out: u8[], items: [Object]): u8[] {
  out = out.append(91u8);
  for k in 0..items.len() {
    if (k > 0) {
      out = out.append(32u8);
    }
    out = append_object(out, items[k]);
  }
  return out.append(93u8);
}

function __pdf_dict(own out: u8[], entries: [Entry]): u8[] {
  out = __pdf_text(out, "<<");
  for e in entries {
    out = __pdf_name(out.append(32u8), e.key);
    out = append_object(out.append(32u8), e.value);
  }
  return __pdf_text(out, " >>");
}
```

### File

The file starts with the version and a comment of four bytes above 127, which tells a program that the file is not text. Each entry of the cross-reference table is 20 bytes: the offset in 10 digits, the generation in 5 digits, and `n` for an object in use. The entry of object 0 starts the list of the free objects.

```fern
<<file>>=
// One indirect object: an object, or a stream with its dictionary and its
// bytes.
pub enum Body {
  Plain(Object),
  Stream(Entry[], u8[]),
}

// The indirect objects of a file. The object at the index `k` has the
// number `k + 1`.
pub struct File { bodies: Body[] }

pub function file(): File {
  return File { bodies: [] };
}

// The number of the last object, which is the number of the objects.
pub function (f: File) count(): i32 {
  return f.bodies.len();
}

// `f` with one more object. Its number is `count()` of the result.
pub function (own f: File) with_object(o: Object): File {
  return File { bodies: f.bodies.append(Plain(o)) };
}

// `f` with one more stream. The file writes the key `Length`, so `entries`
// does not have it.
pub function (own f: File) with_stream(entries: Entry[], data: u8[]): File {
  return File { bodies: f.bodies.append(Stream(entries, data)) };
}

// The bytes of the file. `root` is the number of the catalog. `info` is the
// number of the information dictionary, or 0 for none.
pub function (f: File) bytes(root: i32, info: i32): u8[] {
  let out: u8[] = __pdf_text([], "%PDF-1.4\n%");
  out = __pdf_text(out.append(226u8).append(227u8).append(207u8).append(211u8), "\n");
  let offsets: i32[] = [];
  for k in 0..f.bodies.len() {
    offsets = offsets.append(out.len());
    out = __pdf_text(out, (k + 1).to_string() + " 0 obj\n");
    match (f.bodies[k]) {
      Plain(o) => {
        out = append_object(out, o);
      },
      Stream(entries, data) => {
        out = __pdf_dict(out, entries.append(entry("Length", Int(data.len() as i64))));
        out = __pdf_text(out, "\nstream\n");
        out = binary.append_bytes(out, data);
        out = __pdf_text(out, "\nendstream");
      }
    }
    out = __pdf_text(out, "\nendobj\n");
  }
  let table = out.len();
  out = __pdf_text(out, "xref\n0 " + (f.bodies.len() + 1).to_string() + "\n0000000000 65535 f \n");
  for at in offsets {
    out = __pdf_text(out, at.to_string_padded(10) + " 00000 n \n");
  }
  let trailer = [entry("Size", Int((f.bodies.len() + 1) as i64)), entry("Root", Ref(root))];
  if (info > 0) {
    trailer = trailer.append(entry("Info", Ref(info)));
  }
  out = __pdf_dict(__pdf_text(out, "trailer\n"), trailer);
  return __pdf_text(out, "\nstartxref\n" + table.to_string() + "\n%%EOF\n");
}
```

### Images

The samples of an image go row by row from the top, and each row goes from the left. A black-and-white image has one bit for each pixel. A row starts at a byte, and the first pixel is the high bit. A bit of 1 is white.

A JPEG file is a list of segments. Each segment starts with the byte 255 and a marker. The frame header has the marker 192, 193 or 194 for the three kinds of JPEG that a PDF file can hold. It gives the bits of a sample, the height, the width and the number of the components.

```fern
<<images>>=
// How an image keeps its samples: one byte for each pixel, three bytes for
// each pixel, one bit for each pixel, or a JPEG file of grey or of RGB.
@derive(cmp.Eq)
pub enum Samples { Gray, Rgb, Mono, JpegGray, JpegRgb }

// An image of `width` by `height` pixels, and its samples.
pub struct Image { width: i32, height: i32, samples: Samples, data: u8[] }

// Whether `count` bytes are `each` bytes for each pixel of the size.
function __pdf_sized(width: i32, height: i32, each: i64, count: i32): boolean {
  return width > 0 && height > 0 && width as i64 * (height as i64) * each == count as i64;
}

// A grey image. `pixels` has one byte for each pixel, with 0 for black.
pub function gray_image(width: i32, height: i32, pixels: [u8]): Option[Image] {
  if (!__pdf_sized(width, height, 1i64, pixels.len())) {
    return None;
  }
  return Some(Image { width: width, height: height, samples: Gray, data: binary.append_bytes([], pixels) });
}

// An RGB image. `pixels` has the red, the green and the blue byte of each
// pixel.
pub function rgb_image(width: i32, height: i32, pixels: [u8]): Option[Image] {
  if (!__pdf_sized(width, height, 3i64, pixels.len())) {
    return None;
  }
  return Some(Image { width: width, height: height, samples: Rgb, data: binary.append_bytes([], pixels) });
}

// A black-and-white image from one grey byte for each pixel. A pixel below
// `level` is black.
pub function mono_image(width: i32, height: i32, pixels: [u8], level: i32): Option[Image] {
  if (!__pdf_sized(width, height, 1i64, pixels.len())) {
    return None;
  }
  let across = (width + 7) / 8;
  let rows: u8[] = __alloc_u8(across * height);
  for y in 0..height {
    for x in 0..width {
      if (pixels[y * width + x] as i32 >= level) {
        let at = y * across + x / 8;
        rows = rows.with(at, rows[at] | (128 >> (x & 7)) as u8);
      }
    }
  }
  return Some(Image { width: width, height: height, samples: Mono, data: rows });
}

// The image of the frame header at `at`, or `None` for a frame that a PDF
// file does not hold.
function __pdf_jpeg_frame(data: [u8], at: i32): Option[Image] {
  if (at + 10 > data.len() || data[at + 4] != 8u8) {
    return None;
  }
  let height = data[at + 5] as i32 << 8 | data[at + 6] as i32;
  let width = data[at + 7] as i32 << 8 | data[at + 8] as i32;
  let parts = data[at + 9] as i32;
  if (width == 0 || height == 0 || parts != 1 && parts != 3) {
    return None;
  }
  return Some(Image { width: width, height: height, samples: if (parts == 1) { JpegGray } else { JpegRgb }, data: binary.append_bytes([], data) });
}

// Whether no frame header of the three kinds comes after the marker: the
// scan, the end of the file, or a frame header of a different kind.
function __pdf_jpeg_refused(marker: i32): boolean {
  return marker == 218 || marker == 217 || marker >= 195 && marker <= 207 && marker != 196 && marker != 204;
}

// The offset of the segment after the segment at `at`, or -1 when the search
// for the frame header stops there.
function __pdf_jpeg_next(data: [u8], at: i32): i32 {
  let marker = data[at + 1] as i32;
  if (marker == 255) {
    return at + 1;
  }
  if (marker == 1 || marker >= 208 && marker <= 216) {
    return at + 2;
  }
  let size = data[at + 2] as i32 << 8 | data[at + 3] as i32;
  if (__pdf_jpeg_refused(marker) || size < 2) {
    return -1;
  }
  return at + 2 + size;
}

// The image of a JPEG file, which stays as it is.
pub function jpeg_image(data: [u8]): Option[Image] {
  if (data.len() < 4 || data[0] != 255u8 || data[1] != 216u8) {
    return None;
  }
  let at = 2;
  while (at >= 2 && at + 4 <= data.len() && data[at] == 255u8) {
    let marker = data[at + 1] as i32;
    if (marker >= 192 && marker <= 194) {
      return __pdf_jpeg_frame(data, at);
    }
    at = __pdf_jpeg_next(data, at);
  }
  return None;
}

// The entries of the stream of the image, and its bytes.
function __pdf_image_stream(image: Image): (Entry[], u8[]) {
  let rgb = image.samples == Rgb || image.samples == JpegRgb;
  let jpeg = image.samples == JpegGray || image.samples == JpegRgb;
  let entries = [
    entry("Type", Name("XObject")),
    entry("Subtype", Name("Image")),
    entry("Width", Int(image.width as i64)),
    entry("Height", Int(image.height as i64)),
    entry("ColorSpace", Name(if (rgb) { "DeviceRGB" } else { "DeviceGray" })),
    entry("BitsPerComponent", Int(if (image.samples == Mono) { 1i64 } else { 8i64 })),
  ];
  if (jpeg) {
    return (entries.append(entry("Filter", Name("DCTDecode"))), image.data);
  }
  let packed = deflate.zlib_compress(image.data, 6);
  if (image.samples != Mono) {
    return (entries.append(entry("Filter", Name("FlateDecode"))), packed);
  }
  let faxed = fax.encode_group4(image.data, image.width).unwrap_or(packed);
  if (faxed.len() >= packed.len()) {
    return (entries.append(entry("Filter", Name("FlateDecode"))), packed);
  }
  let parms = Dict([entry("K", Int(-1i64)), entry("Columns", Int(image.width as i64)), entry("Rows", Int(image.height as i64))]);
  return (entries.append(entry("Filter", Name("CCITTFaxDecode"))).append(entry("DecodeParms", parms)), faxed);
}
```

### Pages

The catalog is object 1 and the page tree is object 2. Each page then has three objects: the page, its contents and its image. The contents put the image in its rectangle: the matrix of `cm` maps the unit square to the rectangle, and `Do` draws the image in the unit square.

```fern
<<pages>>=
// A page of `width` by `height` points. Its image has its lower left corner
// at `x`, `y` and is `across` by `up` points.
pub struct Page { width: f64, height: f64, image: Image, x: f64, y: f64, across: f64, up: f64 }

// The width and the height of a sheet of A4 in points.
pub const A4_WIDTH: f64 = 595.276;

pub const A4_HEIGHT: f64 = 841.89;

// The width and the height of a sheet of US Letter in points.
pub const LETTER_WIDTH: f64 = 612.0;

pub const LETTER_HEIGHT: f64 = 792.0;

// A page that the image fills, for an image of `dpi` pixels for each inch.
// A `dpi` that is not above 0 is 72.
pub function page(image: Image, dpi: f64): Page {
  let scale = if (dpi > 0.0) { 72.0 / dpi } else { 1.0 };
  let width = image.width as f64 * scale;
  let height = image.height as f64 * scale;
  return Page { width: width, height: height, image: image, x: 0.0, y: 0.0, across: width, up: height };
}

// A page of `width` by `height` points with the image in its centre. The
// image keeps its proportions, and it is as large as the page permits with
// `margin` points on each side.
pub function page_fit(image: Image, width: f64, height: f64, margin: f64): Page {
  let room_across = (width - 2.0 * margin).max(1.0);
  let room_up = (height - 2.0 * margin).max(1.0);
  let scale = (room_across / (image.width as f64)).min(room_up / (image.height as f64));
  let across = image.width as f64 * scale;
  let up = image.height as f64 * scale;
  return Page { width: width, height: height, image: image, x: (width - across) / 2.0, y: (height - up) / 2.0, across: across, up: up };
}

// What a file tells about itself. An empty text is not written.
pub struct Info { title: string, author: string, creator: string }

pub function no_info(): Info {
  return Info { title: "", author: "", creator: "" };
}

// The bytes of a PDF file with the pages.
pub function document(pages: [Page]): u8[] {
  return document_with(pages, no_info());
}

// The bytes of a PDF file with the pages and the information.
pub function document_with(pages: [Page], info: Info): u8[] {
  let kids: Object[] = [];
  for k in 0..pages.len() {
    kids = kids.append(Ref(3 + 3 * k));
  }
  let f = file().with_object(Dict([entry("Type", Name("Catalog")), entry("Pages", Ref(2))]));
  f = f.with_object(Dict([entry("Type", Name("Pages")), entry("Kids", List(kids)), entry("Count", Int(pages.len() as i64))]));
  for k in 0..pages.len() {
    let p = pages[k];
    let first = 3 + 3 * k;
    f = f.with_object(Dict([
      entry("Type", Name("Page")),
      entry("Parent", Ref(2)),
      entry("MediaBox", List([Int(0i64), Int(0i64), Real(p.width), Real(p.height)])),
      entry("Resources", Dict([entry("XObject", Dict([entry("Im0", Ref(first + 2))]))])),
      entry("Contents", Ref(first + 1)),
    ]));
    let place = "q " + __pdf_real(p.across) + " 0 0 " + __pdf_real(p.up) + " " + __pdf_real(p.x) + " " + __pdf_real(p.y) + " cm /Im0 Do Q\n";
    f = f.with_stream([], place.bytes());
    let (entries, data) = __pdf_image_stream(p.image);
    f = f.with_stream(entries, data);
  }
  let told: Entry[] = [];
  if (info.title != "") {
    told = told.append(entry("Title", text_string(info.title)));
  }
  if (info.author != "") {
    told = told.append(entry("Author", text_string(info.author)));
  }
  if (info.creator != "") {
    told = told.append(entry("Creator", text_string(info.creator)));
  }
  if (told.len() == 0) {
    return f.bytes(1, 0);
  }
  f = f.with_object(Dict(told));
  return f.bytes(1, f.count());
}
```
