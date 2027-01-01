# Android text at any size and turn

This module draws text on a canvas of `std/android/gl` with an outline, at any size and at any turn. It is for text over a picture, for example the names on a map.

## Model

A `Letters` has the fonts, and one picture of each glyph that the app used. The picture does not hold the coverage of the glyph. It holds the distance from each texel to the edge of the glyph. Thus one picture is sharp at each size and turn, and the same picture gives the outline.

`word` gives the glyphs of a text as a `Word`. It makes the picture of a glyph the first time. A character that the fonts do not have comes from a file of `find`, which is `system_fallbacks` of `std/android/text` in an app. The text is in the order that a person reads it, and `std/bidi` gives the order on the window. The numbers of a word are at the size `BASE`: multiply them by `size / BASE` for a text of `size` pixels.

A `Batch` collects the glyphs of a frame. `straight` adds a word on a straight line, and `letter` adds one glyph at its own place and turn, for a text along a road. `draw` shows the batch: first each outline and then each glyph, so an outline does not cover the letter before it.

## Contracts

Call each function on the loop thread, while the context of the canvas is current. Free the letters with `close` before `close` of the canvas.

A batch is for the letters that made its words. A word with a colour glyph, for example an emoji, has no glyph for it and keeps its room.

An outline of the width 0 draws nothing. An outline is at most `SPREAD` pixels wide for a text of the size `BASE`.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<shaders>>

<<distances>>

<<letters>>

<<batches>>

<<drawing>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws text with an outline at any size and turn.
import "core/map";
import "std/android/fonts";
import "std/android/gl";
import "std/android/text";
import "std/array";
import "std/bidi";
import "std/f64";
import "std/i32";
```

### `C functions`

```fern
<<C functions>>=
@import("libGLESv2.so", "glUseProgram")
function gl_use_program(program: i32): ();

@import("libGLESv2.so", "glDeleteProgram")
function gl_delete_program(program: i32): ();

@import("libGLESv2.so", "glBindTexture")
function gl_bind_texture(target: i32, id: i32): ();

@import("libGLESv2.so", "glUniform1f")
function gl_uniform1f(location: i32, a: f32): ();

@import("libGLESv2.so", "glUniform2f")
function gl_uniform2f(location: i32, a: f32, b: f32): ();

@import("libGLESv2.so", "glVertexAttribPointer")
function gl_attrib_pointer(index: i32, size: i32, kind: i32, normalized: i32, stride: i32, offset: usize): ();

@import("libGLESv2.so", "glEnableVertexAttribArray")
function gl_enable_attrib(index: i32): ();

@import("libGLESv2.so", "glDisableVertexAttribArray")
function gl_disable_attrib(index: i32): ();

@import("libGLESv2.so", "glScissor")
function gl_scissor(x: i32, y: i32, width: i32, height: i32): ();

@import("libGLESv2.so", "glDrawArrays")
function gl_draw_arrays(mode: i32, from: i32, count: i32): ();
```

### `shaders`

`a_soft` has the pixels of the window for one texel, and the width of the outline in pixels. The texture has 0.5 at the edge of a glyph, and it changes by 1 over two times `SPREAD` texels.

```fern
<<shaders>>=
const VERTEX: string = "attribute vec2 a_pos;\nattribute vec2 a_uv;\nattribute vec4 a_color;\nattribute vec4 a_line;\nattribute vec2 a_soft;\nuniform vec2 u_size;\nuniform float u_line;\nvarying vec2 v_uv;\nvarying vec4 v_color;\nvarying vec2 v_soft;\nvoid main() {\n  v_uv = a_uv;\n  v_color = mix(a_color, a_line, u_line);\n  v_soft = vec2(a_soft.x * 16.0, a_soft.y * u_line + 0.5);\n  gl_Position = vec4(a_pos.x * u_size.x - 1.0, 1.0 - a_pos.y * u_size.y, 0.0, 1.0);\n}\n";

const FRAGMENT: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform sampler2D u_tex;\nvarying vec2 v_uv;\nvarying vec4 v_color;\nvarying vec2 v_soft;\nvoid main() {\n  float d = (texture2D(u_tex, v_uv).a - 0.5) * v_soft.x + v_soft.y;\n  gl_FragColor = v_color * clamp(d, 0.0, 1.0);\n}\n";
```

### `distances`

`distances` makes the distance picture of a glyph from its coverage. It uses the exact distance transform of Felzenszwalb and Huttenlocher: the lowest of a row of parabolas, first for each column and then for each row. A texel that the glyph covers in part starts with the distance that its coverage gives.

```fern
<<distances>>=
// The size in pixels that the letters have in their pictures.
pub const BASE: i32 = 48;

// The distance in texels that a picture keeps on each side of an edge.
pub const SPREAD: i32 = 8;

const FAR: f64 = 1.0e20;

// The place where the parabola of `q` goes below the parabola of `r`.
function crossing(f: [f64], q: i32, r: i32): f64 {
  (f[q] - f[r] + (q * q - r * r) as f64) / ((2 * (q - r)) as f64)
}

// For each place of `f`, the least sum of the square of the distance to a
// place and the value there.
function nearest(f: [f64]): f64[] {
  let low = [0];
  let from = [-FAR];
  for q in 1..f.len() {
    let n = low.len();
    let s = crossing(f, q, low[n - 1]);
    while s <= from[n - 1] && n > 1 {
      n -= 1;
      s = crossing(f, q, low[n - 1]);
    }
    low = low.take(n).append(q);
    from = from.take(n).append(s);
  }
  let out: f64[] = [];
  let k = 0;
  for q in 0..f.len() {
    while k + 1 < low.len() && from[k + 1] < q as f64 {
      k += 1;
    }
    let d = (q - low[k]) as f64;
    out = out.append(d * d + f[low[k]]);
  }
  out
}

// The rows of a grid of `w` by `h` as its columns.
function turned(g: [f64], w: i32, h: i32): f64[] {
  let out: f64[] = [];
  for x in 0..w {
    for y in 0..h {
      out = out.append(g[y * w + x]);
    }
  }
  out
}

function each_row(g: [f64], w: i32, h: i32): f64[] {
  let out: f64[] = [];
  for y in 0..h {
    out = out.concat(nearest(g[y * w:(y + 1) * w]));
  }
  out
}

// The square of the distance of each texel to the nearest texel with 0.
function squares(g: [f64], w: i32, h: i32): f64[] {
  turned(each_row(turned(each_row(g, w, h), w, h), h, w), h, w)
}

// The picture of the distances of a glyph, with `SPREAD` texels more on each
// side.
function distances(cov: [u8], w: i32, h: i32): u8[] {
  let (wide, high) = (w + 2 * SPREAD, h + 2 * SPREAD);
  let outer: f64[] = [];
  let inner: f64[] = [];
  for y in 0..high {
    for x in 0..wide {
      let (i, j) = (x - SPREAD, y - SPREAD);
      let a = if i < 0 || j < 0 || i >= w || j >= h { 0.0 } else { cov[j * w + i] as f64 / 255.0 };
      let d = 0.5 - a;
      outer = outer.append(if a <= 0.0 { FAR } else { d.max(0.0) * d.max(0.0) });
      inner = inner.append(if a >= 1.0 { FAR } else { d.min(0.0) * d.min(0.0) });
    }
  }
  let (out, in_) = (squares(outer, wide, high), squares(inner, wide, high));
  let bytes: u8[] = [];
  for k in 0..wide * high {
    let d = out[k].sqrt() - in_[k].sqrt();
    bytes = bytes.append((127.5 - d * 255.0 / ((2 * SPREAD) as f64) + 0.5).max(0.0).min(255.0) as u8);
  }
  bytes
}
```

### `letters`

```fern
<<letters>>=
struct Places { program: i32, size: i32, line: i32 }

// The fonts, and the pictures of the glyphs that the app used.
pub opaque struct Letters { fonts: text.Fonts, cache: text.Cache, atlas: gl.Atlas, slots: Map[i64, gl.Slot], places: Places }

// A glyph of a word: its picture, and the left and the top of that picture
// from the start of the baseline of the word.
pub struct Shape { slot: gl.Slot, left: f64, top: f64 }

// The glyphs of a text from the left to the right, and the width of the text.
pub struct Word { shapes: Shape[], width: f64 }

const PAGE: i32 = 1024;

// Letters of the fonts `fonts`, or None when the GPU does not compile the
// program.
pub function letters(fonts: text.Fonts): Option[Letters] {
  let id = gl.program(VERTEX, FRAGMENT, ["a_pos", "a_uv", "a_color", "a_line", "a_soft"]);
  if id == 0 {
    return None;
  }
  let places = Places { program: id, size: gl.uniform(id, "u_size"), line: gl.uniform(id, "u_line") };
  Some(Letters { fonts: fonts, cache: text.new_cache(), atlas: gl.atlas(PAGE), slots: map_new(256), places: places })
}

pub function (l: Letters) close(): () {
  gl.free_atlas(l.atlas);
  gl_delete_program(l.places.program);
}

// The atlas with the picture of a glyph. The pages of an atlas keep the
// nearest texel, and the distances between two texels must be smooth.
function added(a: gl.Atlas, pl: text.Placed): (gl.Atlas, gl.Slot) {
  let (w, h) = (pl.bm.width, pl.bm.height);
  let (next, slot) = a.add(w + 2 * SPREAD, h + 2 * SPREAD, distances(pl.bm.coverage, w, h));
  if next.pages.len() > a.pages.len() {
    let _ = gl.Texture { id: next.pages[next.pages.len() - 1], width: PAGE, height: PAGE }.smooth();
  }
  (next, slot)
}

// The glyphs of `s` in the face nearest to `weight`. `find` gives the font files
// for a character that the face does not have, as for `covering` of
// std/android/text.
pub function (own l: Letters) word(weight: i32, s: string, find: (i32, i32) => fonts.Found[]): (Letters, Word) {
  let face = text.face_for(l.fonts, weight);
  let Letters { fonts, cache, atlas, slots, places } = l;
  // The glyphs go from the left to the right, also those of Arabic and Hebrew.
  let line = bidi.display(s, bidi.Auto);
  fonts = fonts.covering(face, line, find);
  let (next, placed) = text.layout(cache, fonts, face, BASE, 0, line);
  let shapes: Shape[] = [];
  for pl in placed {
    if pl.rgba.len() == 0 && pl.bm.width > 0 {
      if slots.get(pl.key).is_none() {
        let (a, slot) = added(atlas, pl);
        atlas = a;
        slots = slots.insert(pl.key, slot);
      }
      if let Some(slot) = slots.get(pl.key) {
        shapes = shapes.append(Shape { slot: slot, left: (pl.x - SPREAD) as f64, top: (pl.y - SPREAD) as f64 });
      }
    }
  }
  let width = text.width(fonts, face, BASE, line) as f64;
  (Letters { fonts: fonts, cache: next, atlas: atlas, slots: slots, places: places }, Word { shapes: shapes, width: width })
}

// The middle of a glyph, from the start of its word.
pub function (s: Shape) middle(): f64 {
  s.left + s.slot.w as f64 / 2.0
}
```

### `batches`

A glyph has four corners, and a corner has seven words. Two floats have its place, and one word has its place in the atlas. Two words have the colours, and two floats are for the edge. `draw` makes two triangles from the four corners.

```fern
<<batches>>=
// How a text looks: pixel words of std/android/draw, and the width of the
// outline in pixels.
pub struct Ink { color: i32, line: i32, width: f64 }

// The glyphs of a frame. `pages` has the page of each glyph, and `words` the
// corners.
pub opaque struct Batch { pages: i32[], words: i32[] }

pub function batch(): Batch {
  Batch { pages: [], words: [] }
}

// The colour with its channels times its alpha and `alpha`.
function faded(color: i32, alpha: f64): i32 {
  let k = (color >> 24 & 255) as f64 * alpha / 255.0;
  let part = (shift: i32): i32 => ((color >> shift & 255) as f64 * k + 0.5) as i32;
  part(0) | part(8) << 8 | part(16) << 16 | (k * 255.0 + 0.5) as i32 << 24
}

// Adds the glyph `s` of a text of `size` pixels. The point (x, y) of the
// window gets the point of the baseline that is `from` from the start of the
// word, and the text turns by the angle with the cosine `cos` and the sine
// `sin`.
pub function (own b: Batch) letter(s: Shape, from: f64, x: f64, y: f64, size: f64, cos: f64, sin: f64, ink: Ink, alpha: f64): Batch {
  let k = size / (BASE as f64);
  let Batch { pages, words } = b;
  let (color, line) = (faded(ink.color, alpha), if ink.width > 0.0 { faded(ink.line, alpha) } else { 0 });
  let (soft, width) = (f32_bits(k as f32), f32_bits(ink.width.min(k * (SPREAD as f64) - 0.5) as f32));
  for i in 0..4 {
    let (right, down) = ((i & 1) * s.slot.w, (i >> 1) * s.slot.h);
    let (a, d) = ((s.left - from + right as f64) * k, (s.top + down as f64) * k);
    words = words.append(f32_bits((x + a * cos - d * sin) as f32)).append(f32_bits((y + a * sin + d * cos) as f32));
    words = words.append(s.slot.x + right | s.slot.y + down << 16).append(color).append(line).append(soft).append(width);
  }
  Batch { pages: pages.append(s.slot.page), words: words }
}

// Adds a word with the start of its baseline at (x, y).
pub function (own b: Batch) straight(w: Word, x: f64, y: f64, size: f64, ink: Ink, alpha: f64): Batch {
  let out = b;
  for s in w.shapes {
    out = out.letter(s, 0.0, x, y, size, 1.0, 0.0, ink, alpha);
  }
  out
}
```

### `drawing`

```fern
<<drawing>>=
const FLOAT: i32 = 5126;

const UNSIGNED_BYTE: i32 = 5121;

const UNSIGNED_SHORT: i32 = 5123;

const TRIANGLES: i32 = 4;

const CORNER: i32 = 7;

// Draws the batch on the whole canvas.
pub function (l: Letters) draw(c: gl.Canvas, b: Batch): () {
  if b.pages.len() == 0 {
    return;
  }
  gl_scissor(0, 0, c.width(), c.height());
  gl_use_program(l.places.program);
  gl_uniform2f(l.places.size, (2.0 / (c.width() as f64)) as f32, (2.0 / (c.height() as f64)) as f32);
  for i in 1..5 {
    gl_enable_attrib(i);
  }
  for page in 0..l.atlas.pages.len() {
    l.page(b, page);
  }
  for i in 1..5 {
    gl_disable_attrib(i);
  }
  c.resume();
}

// Draws the glyphs of one page: the outlines and then the letters.
function (l: Letters) page(b: Batch, page: i32): () {
  let n = b.pages.filter((p: i32): bool => p == page).len();
  if n == 0 {
    return;
  }
  unsafe {
    let stride = 4 * CORNER;
    let data: usize = __alloc(6 * n * stride);
    let to = data;
    for g in 0..b.pages.len() {
      if b.pages[g] == page {
        for corner in [0, 1, 2, 1, 3, 2] {
          for i in 0..CORNER {
            __store_i32(to + (4 * i) as usize, b.words[(4 * g + corner) * CORNER + i]);
          }
          // The texture coordinates are parts of 65,536.
          let uv = b.words[(4 * g + corner) * CORNER + 2];
          __store_i32(to + 8 as usize, (uv & 65535) * (65536 / PAGE) | (uv >> 16) * (65536 / PAGE) << 16);
          to += stride as usize;
        }
      }
    }
    gl_bind_texture(3553, l.atlas.pages[page]);
    gl_attrib_pointer(0, 2, FLOAT, 0, stride, data);
    gl_attrib_pointer(1, 2, UNSIGNED_SHORT, 1, stride, data + 8 as usize);
    gl_attrib_pointer(2, 4, UNSIGNED_BYTE, 1, stride, data + 12 as usize);
    gl_attrib_pointer(3, 4, UNSIGNED_BYTE, 1, stride, data + 16 as usize);
    gl_attrib_pointer(4, 2, FLOAT, 0, stride, data + 20 as usize);
    for line in [1.0, 0.0] {
      gl_uniform1f(l.places.line, line as f32);
      gl_draw_arrays(TRIANGLES, 0, 6 * n);
    }
    __free(data, 6 * n * stride);
  }
}
```
