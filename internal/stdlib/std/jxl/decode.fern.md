# The decoder of JPEG XL

This module decodes a JPEG XL file to pixels. `std/jxl` gives its functions to other programs.

## Model

A file is a stream of frames, alone or in a container of boxes. Most pictures have one frame. The frames before the last one of a picture are layers, or data that later frames use.

The result is one picture in sRGB with 8 bits for each channel. Of an animation, the decoder gives the first picture.

## Contracts

`decode` refuses a file with more than `max_pixels` pixels before it takes memory for them. The total size of all the frames has a limit too, so a small file cannot make the decoder work for a long time.

The decoder turns the picture as the file tells it to. `size_of` gives the size after the turn.

## Module assembly

```fern
<<*>>=
// The decoder of JPEG XL.
import "core/cmp";
import "std/array";
import "std/f32";
import "std/i32";
import "std/i64";
import "std/jxl/canvas";
import "std/jxl/color";
import "std/jxl/entropy";
import "std/jxl/frame";
import "std/jxl/header";
import "std/jxl/layer";
import "std/jxl/modular";

<<results>>

<<the container>>

<<integer pictures>>

<<layers>>

<<turns>>

<<decoding>>
```

### `results`

```fern
<<results>>=
// The pixels are red, green, blue and alpha, with one byte for each.
pub struct Image { width: i32, height: i32, pixels: u8[] }

pub enum DecodeError { NotJxl, BadHeader, TooLarge, Damaged }

pub function (e: DecodeError) message(): string {
  match e {
    NotJxl => "the data is not a JPEG XL file",
    BadHeader => "the JPEG XL header is damaged or not supported",
    TooLarge => "the JPEG XL picture has too many pixels",
    Damaged => "the JPEG XL data is damaged",
  }
}

pub function (e: DecodeError) to_string(): string {
  e.message()
}
```

### `the container`

A container starts with a box of 12 bytes. The stream of frames is in one `jxlc` box, or in several `jxlp` boxes that each start with a number of 4 bytes.

```fern
<<the container>>=
const JXLC: i64 = 1786276963i64;

const JXLP: i64 = 1786276976i64;

function big(file: [u8], at: i32, n: i32): i64 {
  let v = 0i64;
  for i in 0..n {
    v = v << 8i64 | file[at + i] as i64;
  }
  v
}

function is_stream(file: [u8], at: i32): bool {
  at + 2 <= file.len() && file[at] == 255u8 && file[at + 1] == 10u8
}

function is_container(file: [u8]): bool {
  file.len() >= 12 && big(file, 0, 4) == 12i64 && big(file, 4, 8) == 5357115457298663178i64
}

// The frames of a container, without the boxes.
function unpacked(file: [u8]): u8[] {
  let out: u8[] = [];
  let at = 12;
  while at + 8 <= file.len() {
    let size = big(file, at, 4);
    let kind = big(file, at + 4, 4);
    let from = at + 8;
    if size == 1i64 {
      if at + 16 > file.len() {
        break;
      }
      size = big(file, at + 8, 8);
      from = at + 16;
    }
    let ends = if size == 0i64 || size > (file.len() - at) as i64 || size < 0i64 { file.len() } else { at + size as i32 };
    if kind == JXLC || kind == JXLP {
      for i in from + (if kind == JXLP { 4 } else { 0 })..ends {
        out = out.append(file[i]);
      }
    }
    if ends <= at || kind == JXLC {
      break;
    }
    at = ends;
  }
  out
}
```

### `integer pictures`

A lossless picture of one frame with 8 bits needs no floats.

```fern
<<integer pictures>>=
function is_plain(p: header.Picture, f: header.Frame): bool {
  let simple = !p.xyb && !f.ycc && f.up == 1 && f.flags & ~header.NO_SMOOTHING == 0 && !f.filter.smooth && f.filter.edges == 0;
  simple && is_alone(p, f) && are_integers(p.samples) && !p.colors.profile && is_srgb(p.colors) && plain_extras(p, f)
}

// True when the frame is all of the picture.
function is_alone(p: header.Picture, f: header.Frame): bool {
  f.modular && f.last && f.kind == 0 && !f.partial && f.x == 0 && f.y == 0 && f.w == p.w && f.h == p.h && f.blend.mode == 0
}

function are_integers(s: header.Samples): bool {
  s.exponent == 0 && s.bits <= 16
}

// True when no spot color prints on the picture, and the alpha has integers
// and all its samples.
function plain_extras(p: header.Picture, f: header.Frame): bool {
  for e in p.extras {
    if e.kind == 2 {
      return false;
    }
  }
  let a = p.alpha();
  a < 0 || f.extra_up[a] == 1 && are_integers(p.extras[a].samples)
}

function is_srgb(c: header.Colors): bool {
  let s = header.srgb();
  if c.space > 1 || c.transfer != s.transfer {
    return false;
  }
  let n = if c.space == 1 { 2 } else { 8 };
  for i in 0..n {
    if (c.points[i] - s.points[i]).abs() > 0.001 {
      return false;
    }
  }
  true
}

function byte_of(v: i32, most: i32): u8 {
  let c = v.max(0).min(most);
  if most == 255 { c as u8 } else { ((c as i64 * 510i64 + most as i64) / (2i64 * most as i64)) as u8 }
}

// `n` white pixels without transparency.
function opaque(n: i32): u8[] {
  let out = __alloc_u8(4 * n);
  for i in 0..4 * n {
    out = out.with(i, 255u8);
  }
  out
}

// Writes a channel to byte `c` of each pixel.
function laid(own out: u8[], px: [i32], c: i32, bits: i32): u8[] {
  let most = (1 << bits) - 1;
  for i in 0..px.len() {
    out = out.with(4 * i + c, byte_of(px[i], most));
  }
  out
}

function plain_pixels(m: modular.Image, p: header.Picture): u8[] {
  let n = p.w * p.h;
  let colors = m.list.len() - p.extras.len();
  let out = opaque(n);
  for c in 0..3 {
    out = laid(out, m.list[c.min(colors - 1)].px, c, p.samples.bits);
  }
  let a = p.alpha();
  if a >= 0 {
    out = laid(out, m.list[colors + a].px, 3, p.extras[a].samples.bits);
  }
  out
}
```

### `layers`

A frame can cover a part of the picture, and can mix with an earlier frame. `mixed` gives the whole picture.

```fern
<<layers>>=
// The overlap of a frame and the picture.
struct Overlap { x: i32, y: i32, w: i32, h: i32, from_x: i32, from_y: i32 }

function overlap(p: header.Picture, f: header.Frame): Overlap {
  let x = f.x.max(0);
  let y = f.y.max(0);
  let w = (f.x as i64 + f.w as i64).min(p.w as i64) - x as i64;
  let h = (f.y as i64 + f.h as i64).min(p.h as i64) - y as i64;
  Overlap { x: x, y: y, w: w.max(0i64) as i32, h: h.max(0i64) as i32, from_x: x - f.x, from_y: y - f.y }
}

// Mixes plane `c` of a frame with the canvas `out`, which has the frame below.
function mixed_plane(own out: canvas.Canvas, c: i32, way: layer.Way, alpha: i32, p: header.Picture, f: header.Frame, over: canvas.Canvas, below: canvas.Canvas): canvas.Canvas {
  let o = overlap(p, f);
  let px = out.px;
  out = canvas.Canvas { ...out, px: [] };
  for y in 0..o.h {
    let i = canvas.at(out, c, o.y + y) + o.x;
    let j = canvas.at(over, c, o.from_y + y) + o.from_x;
    let k = canvas.at(over, alpha.min(over.count - 1), o.from_y + y) + o.from_x;
    let m = canvas.at(below, alpha, o.y + y) + o.x;
    for x in 0..o.w {
      let a = if alpha < over.count { over.px[k + x] } else { 1.0f32 };
      let under_a = if alpha < below.count { below.px[m + x] } else { 0.0f32 };
      px = px.with(i + x, layer.mix(way, px[i + x], over.px[j + x], a, under_a));
    }
  }
  canvas.Canvas { ...out, px: px }
}

// Copies plane `c` of the frame below.
function with_plane(own out: canvas.Canvas, c: i32, below: canvas.Canvas): canvas.Canvas {
  if c >= below.count {
    return out;
  }
  let px = out.px;
  out = canvas.Canvas { ...out, px: [] };
  for y in 0..out.h {
    let to = canvas.at(out, c, y);
    let from = canvas.at(below, c, y);
    for x in 0..out.w {
      px = px.with(to + x, below.px[from + x]);
    }
  }
  canvas.Canvas { ...out, px: px }
}

function replaces_all(p: header.Picture, f: header.Frame): bool {
  if f.partial || f.x != 0 || f.y != 0 || f.w != p.w || f.h != p.h || f.blend.mode != 0 {
    return false;
  }
  for b in f.extra_blends {
    if b.mode != 0 {
      return false;
    }
  }
  true
}

// The whole picture after the frame `v`. It is `None` when the frame below
// does not have the size of the picture. A blend of the colors also blends
// their alpha.
function mixed(v: canvas.Canvas, p: header.Picture, f: header.Frame, slots: [layer.Layer]): Option[canvas.Canvas] {
  let n = p.extras.len();
  let out = canvas.canvas(p.w, p.h, header.over(p.w, 8), header.over(p.h, 8), 3 + n);
  for c in 0..3 + n {
    let plane = if c < 3 { f.blend } else { f.extra_blends[c - 3] };
    let b = if n > 0 && f.blend.mode == 2 && c == 3 + f.blend.alpha { f.blend } else { plane };
    let below = slots[plane.source];
    if below.v.count > 0 && (below.raw || below.v.w != p.w || below.v.h != p.h) {
      return None;
    }
    let a = 3 + b.alpha;
    let kind = if n == 0 && b.mode == 2 { 0 } else if n == 0 && b.mode == 3 { 1 } else { b.mode };
    let way = layer.Way { kind: kind, clamp: b.clamp, alpha: a == c, premultiplied: b.alpha < n && p.extras[b.alpha].premultiplied };
    out = mixed_plane(with_plane(out, c, below.v), c, way, a, p, f, v, if b.alpha < n { slots[f.extra_blends[b.alpha].source].v } else { below.v });
  }
  Some(out)
}
```

### `turns`

The turn has the numbers of EXIF: 2 to 4 are mirrors and a half turn, and 5 to 8 exchange the width and the height.

```fern
<<turns>>=
function turned(own i: Image, turn: i32): Image {
  if turn == 1 {
    return i;
  }
  let w = i.width;
  let h = i.height;
  let swap = turn > 4;
  let out_w = if swap { h } else { w };
  let out_h = if swap { w } else { h };
  let out = __alloc_u8(4 * w * h);
  let back = turn == 2 || turn == 3 || turn == 7 || turn == 8;
  let up = turn == 3 || turn == 4 || turn == 6 || turn == 7;
  for y in 0..out_h {
    for x in 0..out_w {
      let a = if swap { y } else { x };
      let b = if swap { x } else { y };
      let from = 4 * ((if up { h - 1 - b } else { b }) * w + if back { w - 1 - a } else { a });
      let to = 4 * (y * out_w + x);
      for c in 0..4 {
        out = out.with(to + c, i.pixels[from + c]);
      }
    }
  }
  Image { width: out_w, height: out_h, pixels: out }
}
```

### `decoding`

```fern
<<decoding>>=
pub function is_jxl(file: [u8]): bool {
  is_stream(file, 0) || is_container(file)
}

// The bytes of the frames.
function stream_of(file: [u8]): Option[u8[]] {
  if is_container(file) {
    let out = unpacked(file);
    return if is_stream(out, 0) { Some(out) } else { None };
  }
  None
}

// The size of the picture after the turn.
pub function size_of(file: [u8]): Option[(i32, i32)] {
  if is_stream(file, 0) {
    return size_in(file);
  }
  let Some(data) = stream_of(file) else { return None; };
  size_in(data)
}

function size_in(data: [u8]): Option[(i32, i32)] {
  let (p, _, s) = header.read_picture(entropy.open(2, data.len()), data);
  if s.bad || p.w < 1 || p.h < 1 {
    return None;
  }
  Some(if p.turn > 4 { (p.h, p.w) } else { (p.w, p.h) })
}

pub function decode(file: [u8], max_pixels: i64): Result[Image, DecodeError] {
  if is_stream(file, 0) {
    return decode_stream(file, max_pixels);
  }
  match stream_of(file) {
    Some(data) => decode_stream(data, max_pixels),
    None => Err(NotJxl),
  }
}

// The most pixels in all the frames, as a multiple of the limit for the
// picture.
const WORK: i64 = 16i64;

function too_large(w: i32, h: i32, max_pixels: i64): bool {
  w < 1 || h < 1 || w as i64 * h as i64 > max_pixels.min(500000000i64)
}

function decode_stream(data: [u8], max_pixels: i64): Result[Image, DecodeError] {
  let (p, profile, s) = header.read_picture(entropy.open(2, data.len()), data);
  if entropy.failed(s) {
    return Err(BadHeader);
  }
  if too_large(p.w, p.h, max_pixels) {
    return Err(TooLarge);
  }
  let at = (entropy.place(s) >> 3i64) as i32;
  if p.preview_w > 0 {
    let Some((_, all)) = frame_at(data, at, header.Picture { ...p, w: p.preview_w, h: p.preview_h }) else { return Err(Damaged); };
    at = all.ends;
  }
  frames(data, at, p, profile, max_pixels)
}

function frame_at(data: [u8], at: i32, p: header.Picture): Option[(header.Frame, header.Sections)] {
  let (f, s) = header.read_frame(entropy.open(at, data.len()), data, p);
  if entropy.failed(s) {
    return None;
  }
  let count = frame.count_of(f, f.sizes());
  if count > 65536i64 {
    return None;
  }
  let (all, e) = header.read_sections(s, data, count as i32);
  if e.bad { None } else { Some((f, all)) }
}

function frames(data: [u8], from: i32, p: header.Picture, profile: [u8], max_pixels: i64): Result[Image, DecodeError] {
  let at = from;
  let none = canvas.no_canvas();
  let empty = layer.no_layer();
  let before = frame.Before { lows: [none, none, none, none], slots: [empty, empty, empty, empty], number: 0 };
  let left = WORK * max_pixels.min(500000000i64);
  loop {
    let Some((f, all)) = frame_at(data, at, p) else { return Err(Damaged); };
    left -= f.w as i64 * f.h as i64 + 65536i64;
    if left < 0i64 || f.w as i64 * f.h as i64 > 500000000i64 {
      return Err(TooLarge);
    }
    at = all.ends;
    if is_plain(p, f) {
      let Some(m) = frame.decode_plain(data, p, f, all) else { return Err(Damaged); };
      return Ok(turned(Image { width: p.w, height: p.h, pixels: plain_pixels(m, p) }, p.turn));
    }
    let shown = f.last || f.duration > 0;
    before = frame.Before { ...before, number: if shown { 65536 } else { before.number + 1 & 65535 } };
    let Some((v, todo)) = frame.decode(data, p, f, all, before) else { return Err(Damaged); };
    let first = if p.xyb { [color.from_xyb(p)] } else if f.ycc { [color.from_ycc()] } else { [] };
    let other = !p.xyb && (p.colors.profile || !is_srgb(p.colors));
    let next = if other { [color.from_space(p, profile)] } else { [] };
    if shown && replaces_all(p, f) {
      return Ok(turned(Image { width: p.w, height: p.h, pixels: color.pixels(v, todo, first.concat(next), p) }, p.turn));
    }
    v = canvas.filtered(v, todo);
    if f.kind == 1 {
      before = frame.Before { ...before, lows: before.lows.with(f.level - 1, v) };
      continue;
    }
    if f.kept() && f.early {
      before = frame.Before { ...before, slots: before.slots.with(f.slot, layer.Layer { v: v, raw: true }) };
    }
    if f.kind == 2 && f.early {
      continue;
    }
    for by in first {
      v = color.change(v, by);
    }
    if !replaces_all(p, f) {
      let Some(whole) = mixed(v, p, f, before.slots) else { return Err(Damaged); };
      v = whole;
    }
    if shown {
      return Ok(turned(Image { width: p.w, height: p.h, pixels: color.pixels(v, canvas.no_filters(), next, p) }, p.turn));
    }
    if f.kept() && !f.early {
      before = frame.Before { ...before, slots: before.slots.with(f.slot, layer.Layer { v: v, raw: false }) };
    }
  }
}
```
