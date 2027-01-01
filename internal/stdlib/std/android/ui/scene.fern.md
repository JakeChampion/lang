# A scene of nodes

This module holds what an Android app shows as a list of nodes. It finds the node under a touch, gives the items that an accessibility service reads, and draws the nodes on a frame.

## Model

A `Node` is a rectangle of the window in pixels, with a `Paint` that tells what it shows. The nodes of a screen draw in their order, so a later node is over an earlier one. `std/android/ui` makes the nodes of a screen from a tree of elements. An app can also make its nodes itself.

A node can have an action for a tap and an action for a long press. An `Action` is a name and a number. `hit` gives the topmost node with an action under a point. A node that is a barrier stops the search, so a dialog keeps the touches off the screen behind it.

A node can be part of a group: a list that scrolls. The node draws only in the rows from `clip0` to `clip1` and in the columns from `left` to `right`, which are the edges of its list. `group_at` gives the group under a point.

`access_items` gives one item for each node with an action, and one for each text in no such node. The text of an item is the description of the node, or the texts that the node holds. A node with a description and no action counts as a text. A service reaches a node where a touch reaches it: a later barrier over the middle of the node hides it. On a screen with a barrier, a later node that acts hides each node that it covers. A dialog with a shade thus hides the screen behind it.

`render` draws the nodes on a frame on the CPU. `raster` draws one node alone on a transparent frame. `std/android/ui/painter` keeps that image on the GPU under the `paint_key` of the node, and draws it again in each frame.

## Contracts

A color is a pixel word of `std/android/draw`. A `Label` has its text, its size in pixels to the em, its face in the `text.Fonts`, its letter spacing and its color. A `Picture` and a `Custom` paint have a key that names what they show: change the key when the pixels change. The function of a `Custom` paint draws in the box that it gets, as x, y, width and height, on a frame that can be larger than the box. It can draw past the box by the margin of the paint, in pixels.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<nodes>>

<<touches>>

<<accessibility>>

<<keys>>

<<drawing>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module holds what an Android app shows as a list of nodes.
import "std/android";
import "std/android/draw";
import "std/android/text";
import "std/array";
import "std/f64";
import "std/hash";
import "std/option";
```

### `nodes`

```fern
<<nodes>>=
// What a node shows. A Fill has a color and a corner radius. An Outline has
// a color, a corner radius and a line width. A Picture has a key, an image
// and a corner radius. A Part has a key, an image, and the left, the top,
// the width and the height of the pixels of the image that fill the node.
// A Custom has a key, a margin and a function that draws it.
pub enum Paint {
  Blank,
  Fill(i32, i32),
  Outline(i32, i32, i32),
  Label(string, i32, i32, i32, i32),
  Picture(string, draw.Image, i32),
  Part(string, draw.Image, i32, i32, i32, i32),
  Custom(string, i32, (draw.Frame, i32, i32, i32, i32) => ()),
}

// What a tap or a long press does: a name, and a number that tells one
// such action from another. The name "" is no action.
pub struct Action { name: string, arg: i32 }

pub function no_action(): Action {
  Action { name: "", arg: 0 }
}

pub const NO_CLIP: i32 = 1 << 30;

pub struct Node {
  x: i32,
  y: i32,
  w: i32,
  h: i32,
  paint: Paint,
  tap: Action,
  long: Action,
  // The list that the node scrolls with, or "".
  group: string,
  clip0: i32,
  clip1: i32,
  // The columns that the node draws on, for a list that scrolls across.
  left: i32,
  right: i32,
  // Touches do not go to the nodes below a barrier.
  barrier: bool,
  // What an accessibility service reads for the node, or "".
  say: string,
}

pub function node(x: i32, y: i32, w: i32, h: i32, paint: Paint): Node {
  Node { x: x, y: y, w: w, h: h, paint: paint, tap: no_action(), long: no_action(), group: "", clip0: 0, clip1: NO_CLIP, left: 0, right: NO_CLIP, barrier: false, say: "" }
}

// A node acts when it has an action for a tap or for a long press.
pub function (n: Node) acts(): bool {
  n.tap.name.len() > 0 || n.long.name.len() > 0
}

// The part of the node that shows holds the point x and y.
pub function (n: Node) holds(x: i32, y: i32): bool {
  x >= n.x && x < n.x + n.w && y >= n.y && y < n.y + n.h && y >= n.clip0 && y < n.clip1 && x >= n.left && x < n.right
}

// The nodes of one screen, moved down `dy` rows, with one alpha for all of
// them: a screen that fades draws as one image.
pub struct Pass { nodes: Node[], dy: i32, alpha: f64 }
```

### `touches`

```fern
<<touches>>=
// The index of the topmost node under x and y that acts, or -1. A barrier
// under the point hides the nodes below it.
pub function hit_index(ns: Node[], x: i32, y: i32): i32 {
  let k = ns.len() - 1;
  while k >= 0 {
    let n = ns[k];
    if n.holds(x, y) {
      if n.acts() {
        return k;
      }
      if n.barrier {
        return -1;
      }
    }
    k -= 1;
  }
  -1
}

// The topmost node under x and y that acts.
pub function hit(ns: Node[], x: i32, y: i32): Option[Node] {
  let k = hit_index(ns, x, y);
  if k < 0 {
    return None;
  }
  Some(ns[k])
}

// The list that scrolls under x and y, or "".
pub function group_at(ns: Node[], x: i32, y: i32): string {
  let k = ns.len() - 1;
  while k >= 0 {
    let n = ns[k];
    if n.holds(x, y) {
      if n.group.len() > 0 {
        return n.group;
      }
      if n.barrier {
        return "";
      }
    }
    k -= 1;
  }
  ""
}
```

### `accessibility`

An item gets an id from the hash of its actions or of its text, so the id of a button stays the same from frame to frame. A service keeps its focus on an item by its id.

```fern
<<accessibility>>=
// The text that a node shows, or "": the text of a label, or the
// description of a node that does not act.
function shown_text(n: Node): string {
  match n.paint {
    Label(s, _, _, _, _) => {
      return s;
    },
    _ => {
      if n.acts() {
        return "";
      }
      return n.say;
    }
  }
}

// The part of node `n` that shows, between its clip rows and columns, as
// x, y, w, h.
function visible(n: Node): (i32, i32, i32, i32) {
  let y0 = n.y.max(n.clip0);
  let y1 = (n.y + n.h).min(n.clip1);
  let x0 = n.x.max(n.left);
  let x1 = (n.x + n.w).min(n.right);
  (x0, y0, (x1 - x0).max(0), (y1 - y0).max(0))
}

// The middle of node `n` is in the box `r`.
function within(r: (i32, i32, i32, i32), n: Node): bool {
  let (x, y, w, h) = r;
  let cx = n.x + n.w / 2;
  let cy = n.y + n.h / 2;
  cx >= x && cx < x + w && cy >= y && cy < y + h
}

// The box `r` is in the box of node `n`.
function covers(n: Node, r: (i32, i32, i32, i32)): bool {
  let (x, y, w, h) = r;
  x >= n.x && y >= n.y && x + w <= n.x + n.w && y + h <= n.y + n.h
}

// The nodes that a service can reach. A barrier hides itself and the nodes
// before it that have their middle in its box. On a screen with a barrier,
// a node that acts hides the nodes before it that are in its box.
function reachable(ns: Node[]): Node[] {
  if !ns.any((n: Node): bool => n.barrier) {
    return ns;
  }
  let over: Node[] = [];
  let out: Node[] = [];
  for k in 0..ns.len() {
    let n = ns[ns.len() - 1 - k];
    if !n.barrier && !over.any((o: Node): bool => if o.barrier { within(visible(o), n) } else { covers(o, visible(n)) }) {
      out = out.append(n);
    }
    if n.barrier || n.acts() {
      over = over.append(n);
    }
  }
  out.reverse()
}

// An id for the key `key`, which no id in `used` has.
function access_id(key: string, used: i32[]): i32 {
  let id = (key.hash_fnv32() & 1073741823u32) as i32;
  while used.contains(id) {
    id = id + 1 & 1073741823;
  }
  id
}

// What a service reads for the node `n` that acts, with the box `r`: its
// description, or the texts in the box, or the name of its action. `named`
// tells which nodes of `reach` are in an item already.
function said(reach: Node[], n: Node, r: (i32, i32, i32, i32), own named: bool[]): (string, bool[]) {
  let parts: string[] = [];
  let marks = named;
  for k in 0..reach.len() {
    let t = shown_text(reach[k]);
    if t.len() > 0 && within(r, reach[k]) {
      parts = parts.append(t);
      marks = marks.with(k, true);
    }
  }
  if n.say.len() > 0 {
    return (n.say, marks);
  }
  if parts.len() > 0 {
    return (parts.join(", "), marks);
  }
  if n.tap.name.len() > 0 {
    return (n.tap.name, marks);
  }
  (n.long.name, marks)
}

// The actions of the node `n`, as the bits of android.ACCESS_CLICK and
// android.ACCESS_LONG_CLICK.
function actions_of(n: Node): i32 {
  let actions = 0;
  if n.tap.name.len() > 0 {
    actions |= android.ACCESS_CLICK;
  }
  if n.long.name.len() > 0 {
    actions |= android.ACCESS_LONG_CLICK;
  }
  actions
}

function access_pairs(ns: Node[]): (android.AccessItem, Node)[] {
  let reach = reachable(ns);
  let out: (android.AccessItem, Node)[] = [];
  let used: i32[] = [];
  let named: bool[] = [];
  for n in reach {
    named = named.append(false);
  }
  for n in reach {
    let r = visible(n);
    let (x, y, w, h) = r;
    if !n.acts() || w * h == 0 {
      continue;
    }
    let (text, marks) = said(reach, n, r, named);
    named = marks;
    let id = access_id(n.tap.name + "|" + n.tap.arg.to_string() + "|" + n.long.name + "|" + n.long.arg.to_string(), used);
    used = used.append(id);
    out = out.append((android.AccessItem { id: id, x: x, y: y, w: w, h: h, text: text, actions: actions_of(n) }, n));
  }
  for k in 0..reach.len() {
    let n = reach[k];
    let t = shown_text(n);
    let (x, y, w, h) = visible(n);
    if t.len() == 0 || named[k] || n.acts() || w * h == 0 {
      continue;
    }
    let id = access_id("text|" + t, used);
    used = used.append(id);
    out = out.append((android.AccessItem { id: id, x: x, y: y, w: w, h: h, text: t, actions: 0 }, n));
  }
  out
}

// The items of the nodes `ns` for an accessibility service.
pub function access_items(ns: Node[]): android.AccessItem[] {
  let out: android.AccessItem[] = [];
  for (item, _) in access_pairs(ns) {
    out = out.append(item);
  }
  out
}

// The node of the item `id` of the nodes `ns`.
pub function access_node(ns: Node[], id: i32): Option[Node] {
  for (item, n) in access_pairs(ns) {
    if item.id == id {
      return Some(n);
    }
  }
  None
}
```

### `keys`

```fern
<<keys>>=
// The key of what node `n` shows at its size, which names its image on the
// GPU, or "" for a node with no image: a blank node.
pub function paint_key(n: Node): string {
  let size = "|" + n.w.to_string() + "x" + n.h.to_string();
  match n.paint {
    Blank => {
      return "";
    },
    Fill(color, r) => {
      return "fill|" + color.to_string() + "|" + r.to_string() + size;
    },
    Outline(color, r, width) => {
      return "outline|" + color.to_string() + "|" + r.to_string() + "|" + width.to_string() + size;
    },
    Label(s, px, face, track, color) => {
      return "label|" + px.to_string() + "|" + face.to_string() + "|" + track.to_string() + "|" + color.to_string() + "|" + s + size;
    },
    Picture(key, _, r) => {
      return "picture|" + key + "|" + r.to_string() + size;
    },
    Part(key, _, x, y, w, h) => {
      return "part|" + key + "|" + x.to_string() + "|" + y.to_string() + "|" + w.to_string() + "|" + h.to_string() + size;
    },
    Custom(key, _, _) => {
      return "custom|" + key + size;
    }
  }
}

// The start of a `frame_key`.
pub const KEY_START: u64 = 0xCBF29CE484222325;

function key_with(h: u64, v: i32): u64 {
  (h ^ (v as u32) as u64) * 0x100000001B3
}

function key_with_text(h: u64, s: string): u64 {
  let out = key_with(h, s.len());
  let n = s.len();
  let i = 0;
  while i < n {
    out = (out ^ s[i] as u64) * 0x100000001B3;
    i += 1;
  }
  out
}

function key_with_paint(h: u64, p: Paint): u64 {
  match p {
    Blank => {
      return key_with(h, 0);
    },
    Fill(color, r) => {
      return key_with(key_with(key_with(h, 1), color), r);
    },
    Outline(color, r, width) => {
      return key_with(key_with(key_with(key_with(h, 2), color), r), width);
    },
    Label(s, px, face, track, color) => {
      return key_with_text(key_with(key_with(key_with(key_with(key_with(h, 3), px), face), track), color), s);
    },
    Picture(key, _, r) => {
      return key_with_text(key_with(key_with(h, 4), r), key);
    },
    Part(key, _, x, y, w, h0) => {
      return key_with_text(key_with(key_with(key_with(key_with(key_with(h, 6), x), y), w), h0), key);
    },
    Custom(key, m, _) => {
      return key_with_text(key_with(key_with(h, 5), m), key);
    }
  }
}

// A number for the nodes `ns` after the number `h`: where each node is,
// what it shows, what it says and what it does. A Picture and a Custom
// count by their keys. Two lists with one number are the same frame.
pub function frame_key(h: u64, ns: Node[]): u64 {
  let out = key_with(h, ns.len());
  for n in ns {
    out = key_with(key_with(key_with(key_with(out, n.x), n.y), n.w), n.h);
    out = key_with(key_with(key_with(key_with(out, n.clip0), n.clip1), n.left), n.right);
    out = key_with_paint(out, n.paint);
    out = key_with(key_with_text(key_with(key_with_text(out, n.tap.name), n.tap.arg), n.long.name), n.long.arg);
    out = key_with_text(key_with_text(out, n.group), n.say);
    if n.barrier {
      out = key_with(out, 1);
    }
  }
  out
}

// The pixels around node `n` that its image keeps, for the parts of glyphs
// and of custom shapes that go past the box of the node.
pub function margin(n: Node): i32 {
  match n.paint {
    Label(_, _, _, _, _) => {
      return 4;
    },
    Custom(_, m, _) => {
      return m;
    },
    _ => {
      return 0;
    }
  }
}
```

### `drawing`

The edge of a rounded shape covers a part of each pixel that it crosses. `inside` gives that part for a rounded rectangle, from the distance of the middle of the pixel to the edge.

```fern
<<drawing>>=
// How much of the pixel at px and py is inside the rounded rectangle of
// w by h with its corner at 0 and 0, from 0 for none to 255 for all of it.
function inside(px: i32, py: i32, w: i32, h: i32, r: i32): i32 {
  if w <= 0 || h <= 0 {
    return 0;
  }
  let rad = r as f64;
  let qx = (px as f64 + 0.5 - w as f64 / 2.0).abs() - (w as f64 / 2.0 - rad);
  let qy = (py as f64 + 0.5 - h as f64 / 2.0).abs() - (h as f64 / 2.0 - rad);
  let far = qx.max(qy).min(0.0);
  let ox = qx.max(0.0);
  let oy = qy.max(0.0);
  let part = 0.5 - ((ox * ox + oy * oy).sqrt() + far - rad);
  (part.max(0.0).min(1.0) * 255.0) as i32
}

// The count of pixels from each side of node `n` that hold its round
// corners and its line. The pixels between them are the same along each
// side, and the same in the middle. It is 0 for a node with no round fill
// and no outline.
pub function edge(n: Node): i32 {
  match n.paint {
    Fill(_, r) => {
      return radius_in(r, n.w, n.h);
    },
    Outline(_, r, width) => {
      return width.max(radius_in(r, n.w, n.h));
    },
    _ => {
      return 0;
    }
  }
}

// The key of the corners and the sides of node `n`, which is the same for
// each size of the node, or "" for a node with no `edge`.
pub function edge_key(n: Node): string {
  match n.paint {
    Fill(color, r) => {
      let round = radius_in(r, n.w, n.h);
      if round > 0 {
        return "edge|fill|" + color.to_string() + "|" + round.to_string();
      }
      return "";
    },
    Outline(color, r, width) => {
      return "edge|outline|" + color.to_string() + "|" + radius_in(r, n.w, n.h).to_string() + "|" + width.to_string();
    },
    _ => {
      return "";
    }
  }
}

// The corner radius `r`, at most half of the shorter side of w by h.
function radius_in(r: i32, w: i32, h: i32): i32 {
  r.min(w / 2).min(h / 2).max(0)
}

// A rounded line of `width` pixels along the edge of the box of `n`.
function outline(fr: draw.Frame, n: Node, color: i32, r0: i32, width: i32): () {
  let r = radius_in(r0, n.w, n.h);
  let band = width.max(r);
  for py in 0..n.h {
    let edge_row = py < band || py >= n.h - band;
    let px = 0;
    while px < n.w {
      if !edge_row && px == width && n.w - width > width {
        px = n.w - width;
      }
      let a = inside(px, py, n.w, n.h, r) - inside(px - width, py - width, n.w - 2 * width, n.h - 2 * width, (r - width).max(0));
      fr.cover(n.x + px, n.y + py, color, a);
      px += 1;
    }
  }
}

// The pixel at px and py of the box of `n` is in one of its four corner
// squares of side `r`.
function in_corner(n: Node, r: i32, px: i32, py: i32): bool {
  (py < r || py >= n.h - r) && (px < r || px >= n.w - r)
}

// The pixels of the corner squares of side `r` of the box of `n`, row by
// row.
function corner_pixels(fr: draw.Frame, n: Node, r: i32): i32[] {
  let out: i32[] = [];
  for py in 0..n.h {
    for px in 0..n.w {
      if in_corner(n, r, px, py) {
        out = out.append(fr.pixel(n.x + px, n.y + py));
      }
    }
  }
  out
}

// One channel of a pixel that the shape covers by `a` of 255, over the
// channel `under`.
function mixed(over: i32, under: i32, a: i32): i32 {
  (over * a + under * (255 - a)) / 255
}

// Puts the pixels `under` back outside the rounded corners of the box of
// `n`, with a smooth edge. `under` has the corner squares as they were
// before the picture.
function round_over(fr: draw.Frame, n: Node, r: i32, under: i32[]): () {
  let k = 0;
  for py in 0..n.h {
    for px in 0..n.w {
      if !in_corner(n, r, px, py) {
        continue;
      }
      let a = inside(px, py, n.w, n.h, r);
      if a < 255 {
        let p = fr.pixel(n.x + px, n.y + py);
        let u = under[k];
        fr.store(n.x + px, n.y + py, 1, 1, draw.rgba(mixed(p & 255, u & 255, a), mixed(p >> 8 & 255, u >> 8 & 255, a), mixed(p >> 16 & 255, u >> 16 & 255, a), mixed(p >> 24 & 255, u >> 24 & 255, a)));
      }
      k += 1;
    }
  }
}

// The image scaled to cover the box of `n`, with the middle of it in the
// box and round corners of `r0`. The pixels that were outside the corners
// stay.
function picture(fr: draw.Frame, n: Node, img: draw.Image, r0: i32): () {
  if img.width <= 0 || img.height <= 0 || n.w <= 0 || n.h <= 0 {
    return;
  }
  let r = radius_in(r0, n.w, n.h);
  let under = corner_pixels(fr, n, r);
  let (w, h) = draw.cover_size(img.width, img.height, n.w, n.h);
  if w == img.width && h == img.height {
    fr.image(n.x, n.y, n.w, n.h, img);
  } else {
    fr.image(n.x, n.y, n.w, n.h, img.scaled(w, h));
  }
  round_over(fr, n, r, under);
}

function paint(fr: draw.Frame, f: text.Fonts, own c: text.Cache, n: Node): text.Cache {
  match n.paint {
    Blank => {
      return c;
    },
    Fill(color, r) => {
      if r > 0 {
        fr.round_rect(n.x, n.y, n.w, n.h, radius_in(r, n.w, n.h), color);
      } else {
        fr.fill(n.x, n.y, n.w, n.h, color);
      }
      return c;
    },
    Outline(color, r, width) => {
      outline(fr, n, color, r, width);
      return c;
    },
    Label(s, px, face, track, color) => {
      return text.text(c, fr, f, face, px, track, n.x, n.y + text.ascent(f, face, px), s, color);
    },
    Picture(_, img, r) => {
      picture(fr, n, img, r);
      return c;
    },
    Part(_, img, x, y, w, h) => {
      if n.w > 0 && n.h > 0 {
        fr.image(n.x, n.y, n.w, n.h, img.part(x, y, w, h).scaled(n.w, n.h));
      }
      return c;
    },
    Custom(_, _, f) => {
      f(fr, n.x, n.y, n.w, n.h);
      return c;
    }
  }
}

// Draws node `n` alone on the transparent frame `fr`, with its top left
// corner `m` pixels in from the corner of the frame. The pixels of the
// frame are then premultiplied.
pub function raster(fr: draw.Frame, f: text.Fonts, own c: text.Cache, n: Node, m: i32): text.Cache {
  fr.store(0, 0, fr.width(), fr.height(), 0);
  paint(fr, f, c, Node { ...n, x: m, y: m, clip0: 0, clip1: NO_CLIP, left: 0, right: NO_CLIP })
}

// The rows of `fr` from y0 to y1 and its columns from x0 to x1, as a frame
// of its own.
function part(fr: draw.Frame, x0: i32, x1: i32, y0: i32, y1: i32): draw.Frame {
  let a = y0.max(0);
  let b = y1.min(fr.height());
  let l = x0.max(0);
  let r = x1.min(fr.width());
  if b <= a || r <= l {
    return unsafe { draw.frame_from_raw(fr.window(), fr.buffer(), fr.bits(), 0, 0, fr.stride()) };
  }
  unsafe { draw.frame_from_raw(fr.window(), fr.buffer(), fr.bits() + ((a * fr.stride() + l) * 4) as usize, r - l, b - a, fr.stride()) }
}

// Draws the nodes on the frame, each one between its clip rows and
// columns. It gives the cache with the sprites that it made.
pub function render(fr: draw.Frame, f: text.Fonts, own c: text.Cache, ns: Node[]): text.Cache {
  let cache = c;
  for n in ns {
    if n.clip0 > 0 || n.clip1 < fr.height() || n.left > 0 || n.right < fr.width() {
      let top = n.clip0.max(0);
      let left = n.left.max(0);
      let b = part(fr, left, n.right, top, n.clip1);
      if b.height() > 0 {
        cache = paint(b, f, cache, Node { ...n, x: n.x - left, y: n.y - top });
      }
    } else {
      cache = paint(fr, f, cache, n);
    }
  }
  cache
}
```
