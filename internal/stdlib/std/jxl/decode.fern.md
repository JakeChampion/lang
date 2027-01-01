# The decoder of JPEG XL

This module decodes a JPEG XL file to pixels. `std/jxl` gives its functions to other programs.

## Model

A file is a stream of frames, alone or in a container of boxes. Most pictures have one frame. The frames before the last one of a picture are layers, or data that later frames use.

The result is one picture in sRGB with 8 bits for each channel. Of an animation, the decoder gives the first picture.

## Contracts

`decode` refuses a file with more than `max_pixels` pixels before it takes memory for them. The total size of all the frames has a limit too, so a small file cannot make the decoder work for a long time.

`decode_small` gives a picture with one pixel for each 8 by 8 pixels, when the file has these means as a separate part. It reads only that part. The size is the size of `size_of` divided by 8, and rounded up. A file with losses in one frame has this part. For a file with no such part, with alpha, with layers, with patches or with splines, it gives the same picture as `decode`. A mean does not have the grain that `decode` adds to the picture.

The decoder turns the picture as the file tells it to. `size_of` gives the size after the turn.

## Module assembly

```fern
<<*>>=
// The decoder of JPEG XL.
import "core/cmp";
import "core/error";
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

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}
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
// One box of a container, with the places where its data starts and ends. The
// next box starts at `ends`.
struct Box { kind: i64, from: i32, ends: i32 }

function box_at(file: [u8], at: i32): Option[Box] {
  if at + 8 > file.len() {
    return None;
  }
  let size = big(file, at, 4);
  let from = at + 8;
  if size == 1i64 {
    from = at + 16;
    if from > file.len() {
      return None;
    }
    size = big(file, at + 8, 8);
  }
  let to_end = size <= 0i64 || size > (file.len() - at) as i64;
  Some(Box { kind: big(file, at + 4, 4), from: from, ends: if to_end { file.len() } else { at + size as i32 } })
}

function unpacked(file: [u8]): u8[] {
  let out: u8[] = [];
  let at = 12;
  loop {
    let Some(b) = box_at(file, at) else {
      return out;
    };
    if b.kind == JXLC || b.kind == JXLP {
      for i in b.from + (if b.kind == JXLP { 4 } else { 0 })..b.ends {
        out = out.append(file[i]);
      }
    }
    if b.ends <= at || b.kind == JXLC {
      return out;
    }
    at = b.ends;
  }
}
```

### `integer pictures`

A lossless picture of one frame with 8 bits needs no floats.

```fern
<<integer pictures>>=
function is_plain(p: header.Picture, f: header.Frame): bool {
  let same = !p.xyb && !f.ycc && are_integers(p.samples) && !p.colors.profile && is_srgb(p.colors);
  same && is_alone(p, f) && is_simple(f) && plain_extras(p, f)
}

// True when nothing changes the samples of the frame.
function is_simple(f: header.Frame): bool {
  f.up == 1 && (f.flags & ~header.NO_SMOOTHING) == 0 && !f.filter.smooth && f.filter.edges == 0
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
  if most == 255 { c as u8 } else { ((c as i64 * 510i64 + most as i64) / (2i64 * (most as i64))) as u8 }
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

// The kind of a mix for each mode when no plane has an alpha.
const WITHOUT_ALPHA: i32[] = [0, 1, 0, 1, 4];

function fits(v: canvas.Canvas, p: header.Picture): bool {
  v.count == 0 || v.w == p.w && v.h == p.h
}

function blend_of(f: header.Frame, c: i32): header.Blend {
  if c < 3 { f.blend } else { f.extra_blends[c - 3] }
}

// The whole picture after the frame `v`. It is `None` when the frame below
// does not have the size of the picture. A blend of the colors also blends
// their alpha.
function mixed(v: canvas.Canvas, p: header.Picture, f: header.Frame, slots: [layer.Layer]): Option[canvas.Canvas] {
  let n = p.extras.len();
  let mixed_alpha = if n > 0 && f.blend.mode == 2 { 3 + f.blend.alpha } else { -1 };
  let out = canvas.canvas(p.w, p.h, header.over(p.w, 8), header.over(p.h, 8), 3 + n);
  for c in 0..3 + n {
    let plane = blend_of(f, c);
    let b = if c == mixed_alpha { f.blend } else { plane };
    let below = slots[plane.source];
    if below.raw || !fits(below.v, p) {
      return None;
    }
    let a = 3 + b.alpha;
    let has_alpha = b.alpha < n;
    let way = layer.Way { kind: if has_alpha { b.mode } else { WITHOUT_ALPHA[b.mode] }, clamp: b.clamp, alpha: a == c, premultiplied: has_alpha && p.extras[b.alpha].premultiplied };
    out = mixed_plane(with_plane(out, c, below.v), c, way, a, p, f, v, if has_alpha { slots[f.extra_blends[b.alpha].source].v } else { below.v });
  }
  Some(out)
}
```

### `turns`

The turn has the numbers of EXIF: 2 to 4 are mirrors and a half turn, and 5 to 8 exchange the width and the height.

```fern
<<turns>>=
// The turns that read the columns from the last one, and the rows from the
// last one. Bit `k` is for turn `k`.
const BACK: i32 = 396;

const UP: i32 = 216;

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
  // The place of the first pixel, and the steps to the next column and row.
  let back = BACK >> turn & 1;
  let up = UP >> turn & 1;
  let first = up * (h - 1) * w + back * (w - 1);
  let across = 1 - 2 * back;
  let down = w - 2 * up * w;
  let step = if swap { down } else { across };
  let next = if swap { across } else { down };
  for y in 0..out_h {
    for x in 0..out_w {
      let from = 4 * (first + y * next + x * step);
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
  let Some(data) = stream_of(file) else {
    return None;
  };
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
  decode_file(file, max_pixels, false)
}

pub function decode_small(file: [u8], max_pixels: i64): Result[Image, DecodeError] {
  decode_file(file, max_pixels, true)
}

function decode_file(file: [u8], max_pixels: i64, small: bool): Result[Image, DecodeError] {
  if is_stream(file, 0) {
    return decode_stream(file, max_pixels, small);
  }
  match stream_of(file) {
    Some(data) => decode_stream(data, max_pixels, small),
    None => Err(NotJxl),
  }
}

// The frames of the largest permitted picture that the decoder has work for.
const WORK: i64 = 16i64;

// The work of a frame without its pixels, as a number of pixels.
const FRAME_WORK: i64 = 65536i64;

function too_large(w: i32, h: i32, max_pixels: i64): bool {
  w < 1 || h < 1 || w as i64 * (h as i64) > max_pixels.min(500000000i64)
}

function decode_stream(data: [u8], max_pixels: i64, small: bool): Result[Image, DecodeError] {
  let (p, profile, s) = header.read_picture(entropy.open(2, data.len()), data);
  if entropy.failed(s) {
    return Err(BadHeader);
  }
  if too_large(p.w, p.h, max_pixels) {
    return Err(TooLarge);
  }
  let at = (entropy.place(s) >> 3i64) as i32;
  if p.preview_w > 0 {
    let Some((_, all)) = frame_at(data, at, header.Picture { ...p, w: p.preview_w, h: p.preview_h }) else {
      return Err(Damaged);
    };
    at = all.ends;
  }
  frames(data, at, p, profile, max_pixels, small)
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

// The size of a frame must be under the limit that is left. `None` is for a
// frame that is too large.
function rest(left: i64, f: header.Frame): Option[i64] {
  let area = f.w as i64 * (f.h as i64);
  let out = left - area - FRAME_WORK;
  if out < 0i64 || area > 500000000i64 { None } else { Some(out) }
}

// The changes of the colors before the mix of the layers, and after it.
struct Colors { first: color.Change[], next: color.Change[] }

function colors_of(p: header.Picture, f: header.Frame, profile: [u8]): Colors {
  let first = if p.xyb { [color.from_xyb(p)] } else if f.ycc { [color.from_ycc()] } else { [] };
  let other = !p.xyb && (p.colors.profile || !is_srgb(p.colors));
  Colors { first: first, next: if other { [color.from_space(p, profile)] } else { [] } }
}

// A frame that ends the work, or what the later frames need.
enum Step { Shown(Image), Kept(frame.Before) }

function frames(data: [u8], from: i32, p: header.Picture, profile: [u8], max_pixels: i64, small: bool): Result[Image, DecodeError] {
  let at = from;
  let none = canvas.no_canvas();
  let empty = layer.no_layer();
  let before = frame.Before { lows: [none, none, none, none], slots: [empty, empty, empty, empty], number: 0 };
  let left = WORK * (max_pixels.min(500000000i64) + FRAME_WORK);
  loop {
    let Some((f, all)) = frame_at(data, at, p) else {
      return Err(Damaged);
    };
    let Some(now) = rest(left, f) else {
      return Err(TooLarge);
    };
    left = now;
    at = all.ends;
    if small && has_means(p, f) {
      if let Some(i) = means(data, p, f, all, profile, before) {
        return Ok(turned(i, p.turn));
      }
    }
    match one_frame(data, p, f, all, profile, before) {
      Some(Shown(i)) => {
        return Ok(turned(i, p.turn));
      },
      Some(Kept(b)) => {
        before = b;
      },
      None => {
        return Err(Damaged);
      }
    }
  }
}

// True when the means of the blocks of a frame are a small picture.
function has_means(p: header.Picture, f: header.Frame): bool {
  !f.modular && f.up == 1 && p.extras.len() == 0 && (f.last || f.duration > 0) && replaces_all(p, f)
}

function means(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, profile: [u8], before: frame.Before): Option[Image] {
  let v = frame.decode_small(data, p, f, all, before)?;
  let colors = colors_of(p, f, profile);
  let w = v.w;
  let h = v.h;
  Some(Image { width: w, height: h, pixels: color.pixels(v, canvas.no_filters(), colors.first.concat(colors.next), p) })
}

function one_frame(data: [u8], p: header.Picture, f: header.Frame, all: header.Sections, profile: [u8], own before: frame.Before): Option[Step] {
  if is_plain(p, f) {
    return match frame.decode_plain(data, p, f, all) {
      Some(m) => Some(Shown(Image { width: p.w, height: p.h, pixels: plain_pixels(m, p) })),
      None => None,
    };
  }
  let shown = f.last || f.duration > 0;
  before = frame.Before { ...before, number: if shown { 65536 } else { before.number + 1 & 65535 } };
  let Some((v, todo)) = frame.decode(data, p, f, all, before) else {
    return None;
  };
  let colors = colors_of(p, f, profile);
  if shown && replaces_all(p, f) {
    return Some(Shown(Image { width: p.w, height: p.h, pixels: color.pixels(v, todo, colors.first.concat(colors.next), p) }));
  }
  on_frames(canvas.filtered(v, todo), p, f, colors, shown, before)
}

// Keeps a frame that later frames use, or puts it on the layers below it.
function on_frames(own whole: canvas.Canvas, p: header.Picture, f: header.Frame, colors: Colors, shown: bool, own before: frame.Before): Option[Step] {
  if f.kind == 1 {
    return Some(Kept(frame.Before { ...before, lows: before.lows.with(f.level - 1, whole) }));
  }
  if f.kept() && f.early {
    before = with_slot(before, f.slot, whole, true);
  }
  if f.kind == 2 && f.early { Some(Kept(before)) } else { on_layers(whole, p, f, colors, shown, before) }
}

// Puts a frame on the layers below it.
function on_layers(own v: canvas.Canvas, p: header.Picture, f: header.Frame, colors: Colors, shown: bool, own before: frame.Before): Option[Step] {
  let Some(whole) = layered(v, p, f, colors.first, before.slots) else {
    return None;
  };
  if shown {
    return Some(Shown(Image { width: p.w, height: p.h, pixels: color.pixels(whole, canvas.no_filters(), colors.next, p) }));
  }
  Some(Kept(if f.kept() && !f.early { with_slot(before, f.slot, whole, false) } else { before }))
}

function with_slot(own b: frame.Before, slot: i32, v: canvas.Canvas, raw: bool): frame.Before {
  frame.Before { ...b, slots: b.slots.with(slot, layer.Layer { v: v, raw: raw }) }
}

// Changes the colors of a frame, and mixes it with the frame below.
function layered(own v: canvas.Canvas, p: header.Picture, f: header.Frame, first: [color.Change], slots: [layer.Layer]): Option[canvas.Canvas] {
  for by in first {
    v = color.change(v, by);
  }
  if replaces_all(p, f) { Some(v) } else { mixed(v, p, f, slots) }
}
```
