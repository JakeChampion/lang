# A painter of nodes

This module draws the nodes of `std/android/ui/scene` on the window of a NativeActivity app, with the GPU through `std/android/gl`.

## Model

A `Painter` makes an image of each node one time, and keeps it on the GPU under the `paint_key` of the node. A round fill and an outline are an exception: one small image has the corners and one pixel of each side and of the middle, and the painter stretches it to each size of the node. Each frame then draws the images at the positions of their nodes. So a scroll, a fling or a slide costs the CPU almost nothing.

A label draws from a glyph atlas. A new label costs only the glyphs that the atlas does not hold. A fill with square corners draws as one pixel that the GPU stretches.

`present_over` draws a picture of the app on the canvas first, such as the frame of a video, and the passes over it. `external` makes the texture that a video player draws into.

`attach` puts the painter on a window, and `detach` takes it off. The context, the images and the glyphs stay through `detach`, so an app keeps them while its window is away. `present` draws a list of passes and shows the frame. A pass with an alpha below 1 draws as one image, so a screen fades as a whole.

`present_new` draws nothing while the window shows the same frame, so an app can ask for a frame when it does not know that something changed. `with_size`, `attach` and each other way to draw make the next frame new.

When the images hold more than 96 MB, `present` frees each image of a node that the frame did not show. `trim` frees each image and each glyph, for an app that the system asks for memory.

On a device that gives no OpenGL ES 2 context, `attached` stays false. `present_cpu` then draws the nodes on the pixels of the window with the CPU.

## Contracts

Call each function on the loop thread of the app. Use a window with either `present` or `present_cpu`: a window has one producer of pixels at a time. Call `close` before the app ends. When the device takes the context away, `present` makes a new one on the same window, and the next frame makes the images again.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<painter>>

<<frames>>

<<nodes>>

<<images>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws the nodes of std/android/ui/scene on a window with the
// GPU.
import "core/map";
import "std/android";
import "std/android/draw";
import "std/android/gl";
import "std/android/text";
import "std/android/ui/scene";
import "std/option";
```

### `painter`

```fern
<<painter>>=
// An image on the GPU, with the margin of pixels around its node.
struct Image { t: gl.Texture, m: i32 }

// `images` holds the image of each node by its key, and `bytes` their
// size. `atlas` holds the glyphs, and `slots` the slot of each glyph by its
// key. `w` and `h` are the size of the window. `frames` counts the frames
// that the painter showed with its context, and `shown` is the key of the frame that the
// window shows, or 0 when the painter does not know it.
pub struct Painter { canvas: Option[gl.Canvas], images: Map[string, Image], bytes: i64, atlas: gl.Atlas, slots: Map[i64, gl.Slot], cache: text.Cache, fonts: text.Fonts, w: i32, h: i32, frames: i64, shown: u64 }

// The size of the images, in bytes, above which a frame frees the images
// that it did not draw.
const BUDGET: i64 = 100663296i64;

// The side of a page of the glyph atlas, in texels.
const ATLAS_SIZE: i32 = 1024;

// A painter with no window, which draws text with `fonts`.
pub function new(fonts: text.Fonts): Painter {
  Painter { canvas: None, images: map_new(256), bytes: 0i64, atlas: gl.atlas(ATLAS_SIZE), slots: map_new(512), cache: text.new_cache(), fonts: fonts, w: 0, h: 0, frames: 0i64, shown: 0 as u64 }
}

// The painter draws on a window or on an image.
pub function attached(p: Painter): bool {
  if let Some(c) = p.canvas {
    return c.attached();
  }
  false
}

// The painter on the window `window`, which it draws on from now on. It
// keeps the context and the images of the window before.
pub function attach(p: Painter, window: android.Window): Painter {
  let w = unsafe { android.window_from_raw(window.raw()) };
  if let Some(c) = p.canvas {
    return Painter { ...p, canvas: Some(c.attach(w)), shown: 0 as u64 };
  }
  if let Some(c) = gl.open_context() {
    return Painter { ...p, canvas: Some(c.attach(w)), shown: 0 as u64 };
  }
  Painter { ...p, shown: 0 as u64 }
}

// The painter on the canvas `c`, which it draws on from now on.
pub function on_canvas(p: Painter, c: Option[gl.Canvas]): Painter {
  let q = close(p);
  Painter { ...q, canvas: c, shown: 0 as u64 }
}

// The painter with a new external texture on its canvas, for a producer
// of frames such as a video player. The id of the texture is 0 when the
// painter has no canvas or the GPU has no external textures.
pub function external(p: Painter): (Painter, gl.Texture) {
  let Some(c) = p.canvas else {
    return (p, gl.Texture { id: 0, width: 0, height: 0 });
  };
  let (on, t) = c.external();
  (Painter { ...p, canvas: Some(on) }, t)
}

// The painter off its window. Its context and its images stay.
pub function detach(p: Painter): Painter {
  if let Some(c) = p.canvas {
    return Painter { ...p, canvas: Some(c.detach()), shown: 0 as u64 };
  }
  Painter { ...p, shown: 0 as u64 }
}

// The painter with no canvas: it frees each image and closes the canvas.
pub function close(p: Painter): Painter {
  let Some(c) = p.canvas else {
    return p;
  };
  for e in p.images.entries() {
    let (_, img) = e;
    gl.free(img.t);
  }
  gl.free_atlas(p.atlas);
  gl.close(c);
  forget(p)
}

// The painter with no image and no glyph, on the GPU or in its cache. The
// next frame makes the ones that it draws. An app whose screen does not
// show gives the memory back in this way.
pub function trim(p: Painter): Painter {
  if p.canvas.is_none() {
    return Painter { ...p, cache: text.new_cache() };
  }
  for e in p.images.entries() {
    let (_, img) = e;
    gl.free(img.t);
  }
  gl.free_atlas(p.atlas);
  Painter { ...p, images: map_new(256), bytes: 0i64, atlas: gl.atlas(ATLAS_SIZE), slots: map_new(512), cache: text.new_cache(), shown: 0 as u64 }
}

// The painter with no canvas and no images, which it does not free: the
// device lost them with the context.
function forget(p: Painter): Painter {
  Painter { ...p, canvas: None, images: map_new(256), bytes: 0i64, atlas: gl.atlas(ATLAS_SIZE), slots: map_new(512), frames: 0i64, shown: 0 as u64 }
}

// The painter `p` with the fonts `fonts`, which have more fallback fonts.
pub function with_fonts(p: Painter, fonts: text.Fonts): Painter {
  Painter { ...p, fonts: fonts, shown: 0 as u64 }
}

// The painter for a window of `w` by `h` pixels, which shows no frame of
// the painter yet.
pub function with_size(p: Painter, w: i32, h: i32): Painter {
  Painter { ...p, w: w, h: h, shown: 0 as u64 }
}

// The number of frames that the painter showed with the context that it
// has. It starts again from 0 when the device takes the context away.
pub function frames(p: Painter): i64 {
  p.frames
}
```

### `frames`

```fern
<<frames>>=
// Clears the window to `background`, draws the passes in their order, and
// shows the frame. A `background` with an alpha below 255 lets the thing
// behind a translucent window show where no node covers it.
pub function present(own p: Painter, passes: scene.Pass[], background: i32): Painter {
  present_over(p, passes, background, (c: gl.Canvas): () => {})
}

// As `present`, but it draws nothing while the window shows the same
// passes on the same background from this function. A Picture and a Custom
// are the same when their keys are the same.
pub function present_new(own p: Painter, passes: scene.Pass[], background: i32): Painter {
  let key = passes_key(passes, background);
  if key != 0 as u64 && p.shown == key {
    return p;
  }
  let before = p.frames;
  let q = present(p, passes, background);
  if q.frames != before + 1i64 {
    return q;
  }
  Painter { ...q, shown: key }
}

function passes_key(passes: scene.Pass[], background: i32): u64 {
  let key = scene.frame_key(scene.KEY_START, [scene.node(0, 0, 0, 0, scene.Fill(background, 0))]);
  for pass in passes {
    key = scene.frame_key(key, [scene.node(0, pass.dy, 0, 0, scene.Fill((pass.alpha * 65536.0) as i32, 0))]);
    key = scene.frame_key(key, pass.nodes);
  }
  key
}

// As `present`, with `under` drawing on the canvas before the passes, for
// example the frame of a video under its controls.
pub function present_over(own p: Painter, passes: scene.Pass[], background: i32, under: (gl.Canvas) => ()): Painter {
  let Some(c0) = p.canvas else {
    return p;
  };
  if !c0.attached() {
    return p;
  }
  let c = c0.sized(p.w, p.h);
  let q = Painter { ...p, canvas: Some(c), shown: 0 as u64 };
  c.clear(background);
  under(c);
  for pass in passes {
    if pass.alpha < 1.0 {
      c = c.begin_layer();
      q = Painter { ...q, canvas: Some(c) };
      q = draw_nodes(q, c, pass.nodes, 0);
      c.end_layer();
      c.draw_layer(0, pass.dy, pass.alpha);
    } else {
      q = draw_nodes(q, c, pass.nodes, pass.dy);
    }
  }
  match c.present() {
    gl.Lost => {
      gl.close(c);
      return attach(forget(q), c.window());
    },
    _ => {
      return evict(Painter { ...q, frames: q.frames + 1i64 }, passes);
    }
  }
}

// Draws the nodes on the pixels of the window `window` with the CPU, over
// `background`, and shows the frame.
pub function present_cpu(own p: Painter, window: android.Window, nodes: scene.Node[], background: i32): Painter {
  let f = unsafe { android.window_from_raw(window.raw()) }.lock();
  if f.width() == 0 {
    return p;
  }
  f.fill(0, 0, f.width(), f.height(), background);
  let cache = scene.render(f, p.fonts, p.cache, nodes);
  android.post(f);
  Painter { ...p, cache: cache, frames: p.frames + 1i64, shown: 0 as u64 }
}

// As `present_cpu`, but it draws nothing while the window shows the same
// nodes on the same background from this function.
pub function present_cpu_new(own p: Painter, window: android.Window, nodes: scene.Node[], background: i32): Painter {
  let key = passes_key([scene.Pass { nodes: nodes, dy: 0, alpha: 1.0 }], background);
  if key != 0 as u64 && p.shown == key {
    return p;
  }
  let before = p.frames;
  let q = present_cpu(p, window, nodes, background);
  if q.frames != before + 1i64 {
    return q;
  }
  Painter { ...q, shown: key }
}
```

### `nodes`

A node that is wholly outside its clip rows, its clip columns or the window draws nothing.

```fern
<<nodes>>=
function draw_nodes(own p: Painter, c: gl.Canvas, ns: scene.Node[], dy: i32): Painter {
  let q = p;
  for n in ns {
    q = draw_node(q, c, n, dy);
  }
  q
}

// A part of node `n`, moved down `dy` rows, is inside its clip rows, its
// clip columns and the window.
function shows(p: Painter, n: scene.Node, dy: i32): bool {
  let clip0 = n.clip0 + dy;
  let clip1 = n.clip1 + dy;
  let pad = scene.margin(n);
  if n.y + dy + n.h + pad <= clip0.max(0) || n.y + dy - pad >= clip1.min(p.h) {
    return false;
  }
  n.x + n.w + pad > n.left.max(0) && n.x - pad < n.right.min(p.w)
}

function draw_node(own p: Painter, c0: gl.Canvas, n: scene.Node, dy: i32): Painter {
  if !shows(p, n, dy) {
    return p;
  }
  let c = c0.columns(n.left, n.right);
  match n.paint {
    scene.Blank => {
      return p;
    },
    scene.Fill(color, r) => {
      if r == 0 {
        return solid(p, c, n, color, dy);
      }
      return draw_round(p, c, n, dy);
    },
    scene.Outline(_, _, _) => {
      return draw_round(p, c, n, dy);
    },
    scene.Label(s, px, face, track, color) => {
      return draw_text(p, c, n, Text { s: s, px: px, face: face, track: track, color: color }, dy);
    },
    scene.Part(key, img, x, y, w, h) => {
      return draw_cut(p, c, n, Whole { key: "whole|" + key, image: img }, gl.Part { x: x, y: y, w: w, h: h }, dy);
    },
    _ => {
      return draw_image(p, c, n, dy);
    }
  }
}

// A label: its text, size, face, letter spacing and color.
struct Text { s: string, px: i32, face: i32, track: i32, color: i32 }

// Draws the label `t` of node `n` from the glyph atlas, with its first pen
// at the left of the node and its baseline at the ascent below the top.
function draw_text(own p: Painter, c: gl.Canvas, n: scene.Node, t: Text, dy: i32): Painter {
  let (cache, placed) = text.layout(p.cache, p.fonts, t.face, t.px, t.track, t.s);
  let q = Painter { ...p, cache: cache };
  let base = n.y + dy + text.ascent(p.fonts, t.face, t.px);
  let glyphs: gl.Glyph[] = [];
  for pl in placed {
    if pl.rgba.len() > 0 {
      q = draw_color_glyph(q, c, pl, n.x + pl.x, base + pl.y, n.clip0 + dy, n.clip1 + dy);
    } else if pl.bm.width > 0 {
      if q.slots.get(pl.key).is_none() {
        let (a, slot) = q.atlas.add(pl.bm.width, pl.bm.height, pl.bm.coverage);
        q = Painter { ...q, atlas: a, slots: q.slots.insert(pl.key, slot) };
      }
      if let Some(slot) = q.slots.get(pl.key) {
        glyphs = glyphs.append(gl.Glyph { slot: slot, x: n.x + pl.x, y: base + pl.y });
      }
    }
  }
  c.draw_glyphs(q.atlas, glyphs, t.color, 1.0, n.clip0 + dy, n.clip1 + dy);
  q
}

// Draws the color glyph `pl` at (x, y) from its texture, which it makes the
// first time.
function draw_color_glyph(own p: Painter, c: gl.Canvas, pl: text.Placed, x: i32, y: i32, clip0: i32, clip1: i32): Painter {
  let key = "glyph|" + pl.key.to_string();
  let q = p;
  if q.images.get(key).is_none() {
    let fr = draw.offscreen(pl.bm.width, pl.bm.height);
    fr.store(0, 0, pl.bm.width, pl.bm.height, 0);
    fr.blend(0, 0, pl.bm.width, pl.bm.height, pl.rgba);
    q = keep(q, key, Image { t: gl.texture(fr), m: 0 });
    draw.release(fr);
  }
  if let Some(img) = q.images.get(key) {
    c.draw(img.t, x, y, 1.0, clip0, clip1);
  }
  q
}

// A rectangle of one color: an image of one pixel, on the whole node.
function solid(own p: Painter, c: gl.Canvas, n: scene.Node, color: i32, dy: i32): Painter {
  let key = "solid|" + color.to_string();
  let q = p;
  if q.images.get(key).is_none() {
    let fr = draw.offscreen(1, 1);
    fr.store(0, 0, 1, 1, 0);
    fr.fill(0, 0, 1, 1, color);
    q = keep(q, key, Image { t: gl.texture(fr), m: 0 });
    draw.release(fr);
  }
  if let Some(img) = q.images.get(key) {
    c.draw_part(img.t, gl.Part { x: 0, y: 0, w: 1, h: 1 }, gl.Part { x: n.x, y: n.y + dy, w: n.w, h: n.h }, 1.0, gl.no_fade(), n.clip0 + dy, n.clip1 + dy);
  }
  q
}
```

### `images`

```fern
<<images>>=
// Draws the image of node `n`, which it makes the first time.
function draw_image(own p: Painter, c: gl.Canvas, n: scene.Node, dy: i32): Painter {
  let key = scene.paint_key(n);
  if key.len() == 0 || n.w <= 0 || n.h <= 0 {
    return p;
  }
  let q = p;
  if q.images.get(key).is_none() {
    q = make_image(q, n, key);
  }
  if let Some(img) = q.images.get(key) {
    c.draw(img.t, n.x - img.m, n.y - img.m + dy, 1.0, n.clip0 + dy, n.clip1 + dy);
  }
  q
}

// A run of `size` pixels of an image from `at`, which fills `length` pixels
// of a node from `to`.
struct Cut { at: i32, size: i32, to: i32, length: i32 }

// The cuts of an image of `2 * edge + 1` pixels that fill `length` pixels:
// the first edge, the middle pixel across the room between the edges, and
// the last edge.
function cuts(edge: i32, length: i32): Cut[] {
  if length == 2 * edge + 1 {
    return [Cut { at: 0, size: length, to: 0, length: length }];
  }
  let first = Cut { at: 0, size: edge, to: 0, length: edge };
  let last = Cut { at: edge + 1, size: edge, to: length - edge, length: edge };
  if length == 2 * edge {
    return [first, last];
  }
  [first, Cut { at: edge, size: 1, to: edge, length: length - 2 * edge }, last]
}

// Draws the round fill or the outline of node `n` from one small image of
// its corners and its sides, which it makes the first time. Each size of
// the node draws from the same image. A node that is too small for its
// edges draws as the image of any other node.
function draw_round(own p: Painter, c: gl.Canvas, n: scene.Node, dy: i32): Painter {
  let edge = scene.edge(n);
  let side = 2 * edge + 1;
  let key = scene.edge_key(n);
  if key.len() == 0 || n.w < 2 * edge || n.h < 2 * edge {
    return draw_image(p, c, n, dy);
  }
  let q = p;
  if q.images.get(key).is_none() {
    q = make_image(q, scene.node(0, 0, side, side, n.paint), key);
  }
  if let Some(img) = q.images.get(key) {
    let cols = cuts(edge, n.w);
    let pieces: gl.Piece[] = [];
    for row in cuts(edge, n.h) {
      for col in cols {
        pieces = pieces.append(gl.Piece { from: gl.Part { x: col.at, y: row.at, w: col.size, h: row.size }, to: gl.Part { x: n.x + col.to, y: n.y + dy + row.to, w: col.length, h: row.length } });
      }
    }
    c.draw_pieces(img.t, pieces, n.clip0 + dy, n.clip1 + dy);
  }
  q
}

// The image of a Part, and the key of the texture of all of its pixels.
struct Whole { key: string, image: draw.Image }

// Draws the part `from` of the image `whole` on node `n`, from a texture of
// all of the image, which it makes the first time. An image with a side
// that a texture cannot have draws as the image of any other node.
function draw_cut(own p: Painter, c: gl.Canvas, n: scene.Node, whole: Whole, from: gl.Part, dy: i32): Painter {
  let img = whole.image;
  let q = p;
  if q.images.get(whole.key).is_none() {
    let most = gl.most_side();
    if img.width <= 0 || img.height <= 0 || img.width > most || img.height > most {
      return draw_image(q, c, n, dy);
    }
    let fr = draw.offscreen(img.width, img.height);
    fr.image(0, 0, img.width, img.height, img);
    q = keep(q, whole.key, Image { t: gl.texture(fr).smooth(), m: 0 });
    draw.release(fr);
  }
  if let Some(made) = q.images.get(whole.key) {
    c.draw_part(made.t, from, gl.Part { x: n.x, y: n.y + dy, w: n.w, h: n.h }, 1.0, gl.no_fade(), n.clip0 + dy, n.clip1 + dy);
  }
  q
}

function make_image(own p: Painter, n: scene.Node, key: string): Painter {
  let m = scene.margin(n);
  let fr = draw.offscreen(n.w + 2 * m, n.h + 2 * m);
  let cache = scene.raster(fr, p.fonts, p.cache, n, m);
  let t = gl.texture(fr);
  draw.release(fr);
  keep(Painter { ...p, cache: cache }, key, Image { t: t, m: m })
}

function keep(own p: Painter, key: string, img: Image): Painter {
  let size = img.t.width as i64 * (img.t.height as i64) * 4i64;
  Painter { ...p, images: p.images.insert(key, img), bytes: p.bytes + size }
}

// When the images pass the budget, frees each one of a node that the
// passes do not show. The images of one pixel and of the color glyphs stay:
// they are small, and no node has their keys.
function evict(own p: Painter, passes: scene.Pass[]): Painter {
  if p.bytes <= BUDGET {
    return p;
  }
  let used: Map[string, bool] = map_new(256);
  for pass in passes {
    // A pass with an alpha draws in a layer, and then moves down.
    let dy = if pass.alpha < 1.0 { 0 } else { pass.dy };
    for n in pass.nodes {
      if shows(p, n, dy) {
        used = used.insert(scene.paint_key(n), true);
        used = used.insert(scene.edge_key(n), true);
        if let scene.Part(key, _, _, _, _, _) = n.paint {
          used = used.insert("whole|" + key, true);
        }
      }
    }
  }
  let kept: Map[string, Image] = map_new(256);
  let bytes = 0i64;
  for e in p.images.entries() {
    let (key, img) = e;
    if used.get(key).is_some() || key.starts_with("solid|") || key.starts_with("glyph|") {
      kept = kept.insert(key, img);
      bytes += img.t.width as i64 * (img.t.height as i64) * 4i64;
    } else {
      gl.free(img.t);
    }
  }
  Painter { ...p, images: kept, bytes: bytes }
}
```
