# Android GPU meshes

This module draws triangles from memory of the GPU on a canvas of `std/android/gl`. It draws the polygons, the lines and the blocks that `std/tessellate` makes, for example the tiles of a map.

## Model

A `Mesh` has vertices and triangles in the memory of the GPU. The app sends them one time, and each frame then draws them at a different place, with a different size or with a different turn. Thus a frame costs the CPU a few calls for each mesh.

A `Painter` has the five programs that draw: `fill` draws polygons, `line` draws lines, `shade` draws light and shade, `picture` draws a texture, and `block` draws blocks. `begin` starts the draws of a painter, and `finish` gives the canvas its own state again.

A matrix of 16 numbers puts the units of a mesh on the window. It is in the order of OpenGL: column after column. The result has the place -1 to 1 from the left to the right and from the bottom to the top. `flat` makes the matrix for a move, a size and a turn.

`line` gives a line its width in pixels, so the width does not change with the size of the mesh. Its edges are smooth over one pixel. The edges of a polygon are not smooth, so an app draws a thin line of the same colour around a polygon that needs it.

`shade` puts a texture with one number for each pixel over polygons, for example the light on the hills of a map. The number 128 of 255 changes nothing. A smaller number adds one colour, and a larger number adds another colour. `picture` puts a texture over polygons, for example the photo of a part of the earth.

`block` draws the walls and the roofs of blocks in a `Space` of `std/android/gl`, where a near block hides a far one. `enter` and `leave` go around these draws, before `begin`. `all_of` then puts the picture of the space on the whole window. A wall has more light when it faces the top left corner of the mesh. Its foot is a little darker than its top. A low roof is a little darker than a high one, so that two roofs are not one shape.

A `Bounds` is a rectangle in the units of the mesh. Nothing shows outside it. A tile of a map has shapes that go past its edge. With the bounds of the tile, each pixel belongs to one tile only.

## Contracts

Call each function on the loop thread, while the context of the canvas is current. Call no function of the canvas between `begin` and `finish`. Free each mesh and the painter before `close` of the canvas.

The points of a mesh are between -32,768 and 32,767. A colour is a pixel word of `std/android/draw`.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<shaders>>

<<meshes>>

<<drawing>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws triangles from the memory of the GPU on a canvas.
import "std/android/gl";
import "std/f64";
import "std/tessellate";
```

### `C functions`

```fern
<<C functions>>=
@import("libGLESv2.so", "glGenBuffers")
function gl_gen_buffers(n: i32, out: usize): ();

@import("libGLESv2.so", "glDeleteBuffers")
function gl_delete_buffers(n: i32, ids: usize): ();

@import("libGLESv2.so", "glBindBuffer")
function gl_bind_buffer(target: i32, id: i32): ();

@import("libGLESv2.so", "glBufferData")
function gl_buffer_data(target: i32, size: usize, data: usize, use_as: i32): ();

@import("libGLESv2.so", "glDrawElements")
function gl_draw_elements(mode: i32, count: i32, kind: i32, from: usize): ();

@import("libGLESv2.so", "glUseProgram")
function gl_use_program(program: i32): ();

@import("libGLESv2.so", "glDeleteProgram")
function gl_delete_program(program: i32): ();

@import("libGLESv2.so", "glUniformMatrix4fv")
function gl_uniform_matrix(location: i32, count: i32, transpose: i32, value: usize): ();

@import("libGLESv2.so", "glUniform2f")
function gl_uniform2f(location: i32, a: f32, b: f32): ();

@import("libGLESv2.so", "glUniform3f")
function gl_uniform3f(location: i32, a: f32, b: f32, c: f32): ();

@import("libGLESv2.so", "glUniform4f")
function gl_uniform4f(location: i32, a: f32, b: f32, c: f32, d: f32): ();

@import("libGLESv2.so", "glVertexAttribPointer")
function gl_attrib_pointer(index: i32, size: i32, kind: i32, normalized: i32, stride: i32, offset: usize): ();

@import("libGLESv2.so", "glEnableVertexAttribArray")
function gl_enable_attrib(index: i32): ();

@import("libGLESv2.so", "glDisableVertexAttribArray")
function gl_disable_attrib(index: i32): ();

@import("libGLESv2.so", "glUniform1f")
function gl_uniform1f(location: i32, a: f32): ();

@import("libGLESv2.so", "glBindTexture")
function gl_bind_texture(target: i32, id: i32): ();

@import("libGLESv2.so", "glScissor")
function gl_scissor(x: i32, y: i32, width: i32, height: i32): ();
```

### `shaders`

The fragment shaders multiply the colour by 0 outside the bounds. A shader that throws a pixel away is slow on the GPU of a phone. The GPU then cannot find the hidden pixels before it runs the shader.

The line program moves each vertex by the half width and half a pixel more. The number `v_px` is that distance in pixels, so the alpha goes from 1 to 0 over the last pixel. On a map that leans, a part that is far away has a larger `w`, and its line has fewer pixels.

```fern
<<shaders>>=
const FILL_VERTEX: string = "attribute vec2 a_pos;\nuniform mat4 u_matrix;\nvarying vec2 v_at;\nvoid main() {\n  v_at = a_pos;\n  gl_Position = u_matrix * vec4(a_pos, 0.0, 1.0);\n}\n";

const FILL_FRAGMENT: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform vec4 u_color;\nuniform vec4 u_bounds;\nvarying vec2 v_at;\nvoid main() {\n  vec2 on = step(u_bounds.xy, v_at) * (1.0 - step(u_bounds.zw, v_at));\n  gl_FragColor = u_color * (on.x * on.y);\n}\n";

const SHADE_FRAGMENT: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform vec4 u_dark;\nuniform vec4 u_bright;\nuniform vec4 u_bounds;\nuniform float u_scale;\nuniform sampler2D u_light;\nvarying vec2 v_at;\nvoid main() {\n  vec2 on = step(u_bounds.xy, v_at) * (1.0 - step(u_bounds.zw, v_at));\n  float light = texture2D(u_light, v_at * u_scale).r * 255.0 / 127.0 - 128.0 / 127.0;\n  gl_FragColor = (u_dark * max(-light, 0.0) + u_bright * max(light, 0.0)) * (on.x * on.y);\n}\n";

const PICTURE_FRAGMENT: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform float u_alpha;\nuniform vec4 u_bounds;\nuniform float u_scale;\nuniform sampler2D u_picture;\nvarying vec2 v_at;\nvoid main() {\n  vec2 on = step(u_bounds.xy, v_at) * (1.0 - step(u_bounds.zw, v_at));\n  gl_FragColor = texture2D(u_picture, v_at * u_scale) * (u_alpha * on.x * on.y);\n}\n";

const BLOCK_VERTEX: string = "attribute vec3 a_pos;\nattribute vec2 a_face;\nuniform mat4 u_matrix;\nuniform vec4 u_roof;\nuniform vec4 u_bright;\nuniform vec4 u_dim;\nvarying vec4 v_color;\nvoid main() {\n  gl_Position = u_matrix * vec4(a_pos, 1.0);\n  vec2 face = a_face / 127.0;\n  float light = 0.5 - 0.5 * dot(face, vec2(0.6, 0.8));\n  float foot = 0.88 + 0.12 * clamp(a_pos.z / 24.0, 0.0, 1.0);\n  vec4 wall = vec4(mix(u_dim, u_bright, light).rgb * foot, 1.0);\n  vec4 roof = vec4(u_roof.rgb * (0.94 + 0.06 * clamp(a_pos.z / 80.0, 0.0, 1.0)), 1.0);\n  v_color = dot(face, face) > 0.25 ? wall : roof;\n}\n";

const BLOCK_FRAGMENT: string = "precision mediump float;\nvarying vec4 v_color;\nvoid main() {\n  gl_FragColor = v_color;\n}\n";

const LINE_VERTEX: string = "attribute vec2 a_pos;\nattribute vec2 a_way;\nattribute float a_along;\nattribute vec2 a_side;\nuniform mat4 u_matrix;\nuniform vec3 u_width;\nvarying vec2 v_at;\nvarying vec3 v_tag;\nvarying float v_px;\nvoid main() {\n  v_at = a_pos + a_way * u_width.x;\n  v_tag = vec3(a_along, a_side / 127.0);\n  gl_Position = u_matrix * vec4(v_at, 0.0, 1.0);\n  v_px = u_width.y * u_width.z / gl_Position.w;\n}\n";

const LINE_FRAGMENT: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform vec4 u_color;\nuniform vec4 u_bounds;\nuniform vec3 u_dash;\nvarying vec2 v_at;\nvarying vec3 v_tag;\nvarying float v_px;\nvoid main() {\n  vec2 on = step(u_bounds.xy, v_at) * (1.0 - step(u_bounds.zw, v_at));\n  float a = clamp((1.0 - length(v_tag.yz)) * v_px, 0.0, 1.0);\n  if (u_dash.y > 0.0) {\n    float t = mod(v_tag.x, u_dash.y);\n    a *= clamp(min(t, u_dash.x - t) * u_dash.z + 0.5, 0.0, 1.0);\n  }\n  gl_FragColor = u_color * (a * on.x * on.y);\n}\n";
```

### `meshes`

```fern
<<meshes>>=
// The buffers of the vertices and of the triangles, the count of the indexes,
// and the bytes of a vertex. The ids are 0 for a mesh with no triangle.
pub struct Mesh { vertices: i32, triangles: i32, count: i32, stride: i32 }

const ARRAY: i32 = 34962;

const ELEMENTS: i32 = 34963;

// The buffer of the words `words`, which stays bound to no target.
function buffer(target: i32, words: [i32]): i32 {
  unsafe {
    let size = 4 * words.len();
    let data: usize = __alloc(size.max(8));
    gl_gen_buffers(1, data);
    let id = __load_i32(data);
    for i in 0..words.len() {
      __store_i32(data + (4 * i) as usize, words[i]);
    }
    gl_bind_buffer(target, id);
    // The data does not change after this, and frames draw it many times.
    gl_buffer_data(target, size as usize, data, 35044);
    gl_bind_buffer(target, 0);
    __free(data, size.max(8));
    id
  }
}

function mesh(words: [i32], indices: [i32], stride: i32): Mesh {
  if indices.len() == 0 {
    return Mesh { vertices: 0, triangles: 0, count: 0, stride: stride };
  }
  Mesh { vertices: buffer(ARRAY, words), triangles: buffer(ELEMENTS, indices), count: indices.len(), stride: stride }
}

// The mesh of polygons. `points` has the x and the y of each point, in turn,
// and `indices` the triangles of `tessellate.fill`.
pub function polygons(points: [i32], indices: [i32]): Mesh {
  let words: i32[] = [];
  for i in 0..points.len() / 2 {
    words = words.append(points[2 * i] & 65535 | points[2 * i + 1] << 16);
  }
  mesh(words, indices, 4)
}

// The mesh of the blocks of `tessellate.raise`.
pub function blocks(b: tessellate.Blocks): Mesh {
  mesh(b.vertices, b.indices, 8)
}

// The mesh of the lines of `tessellate.stroke`.
pub function lines(l: tessellate.Lines): Mesh {
  mesh(l.vertices, l.indices, 12)
}

// Frees the buffers of a mesh.
pub function free(m: Mesh): () {
  if m.count == 0 {
    return;
  }
  unsafe {
    let ids: usize = __alloc(8);
    __store_i32(ids, m.vertices);
    __store_i32(ids + 4 as usize, m.triangles);
    gl_delete_buffers(2, ids);
    __free(ids, 8);
  }
}
```

### `drawing`

```fern
<<drawing>>=
struct FillPlaces { program: i32, matrix: i32, color: i32, bounds: i32 }

struct ShadePlaces { program: i32, matrix: i32, dark: i32, bright: i32, bounds: i32, scale: i32 }

struct PicturePlaces { program: i32, matrix: i32, alpha: i32, bounds: i32, scale: i32 }

struct LinePlaces { program: i32, matrix: i32, color: i32, bounds: i32, width: i32, dash: i32 }

struct BlockPlaces { program: i32, matrix: i32, roof: i32, bright: i32, dim: i32 }

// The programs that draw meshes, and the square that `all_of` draws.
pub opaque struct Painter { fill: FillPlaces, line: LinePlaces, shade: ShadePlaces, picture: PicturePlaces, block: BlockPlaces, square: Mesh }

// The colours of blocks: the roofs, the walls with the most light, and those with the
// least. The colours have no alpha.
pub struct Tone { roof: i32, bright: i32, dim: i32 }

// A rectangle in the units of a mesh. A point at x1 or y1 is outside it.
pub struct Bounds { x0: f64, y0: f64, x1: f64, y1: f64 }

// The triangles of a mesh from the index `from`.
pub struct Part { from: i32, count: i32 }

// How a line looks. `width` is in pixels, and `unit` is the units of the mesh
// in one pixel at the middle of the window. A dash has `on` units with the
// colour and then `off` units with none. With `off` 0 there are no dashes.
pub struct Pen { width: f64, unit: f64, on: f64, off: f64 }

// The programs, or None when the GPU does not compile them. The triangles have
// indexes of 32 bits, which need OpenGL ES 3.
pub function painter(): Option[Painter] {
  if gl.version() < 3 {
    return None;
  }
  let f = gl.program(FILL_VERTEX, FILL_FRAGMENT, ["a_pos"]);
  let l = gl.program(LINE_VERTEX, LINE_FRAGMENT, ["a_pos", "a_way", "a_along", "a_side"]);
  let s = gl.program(FILL_VERTEX, SHADE_FRAGMENT, ["a_pos"]);
  let t = gl.program(FILL_VERTEX, PICTURE_FRAGMENT, ["a_pos"]);
  let b = gl.program(BLOCK_VERTEX, BLOCK_FRAGMENT, ["a_pos", "a_face"]);
  if f == 0 || l == 0 || s == 0 || t == 0 || b == 0 {
    // 0 is not a program, and its delete does nothing.
    gl_delete_program(f);
    gl_delete_program(l);
    gl_delete_program(s);
    gl_delete_program(t);
    gl_delete_program(b);
    return None;
  }
  let fill = FillPlaces { program: f, matrix: gl.uniform(f, "u_matrix"), color: gl.uniform(f, "u_color"), bounds: gl.uniform(f, "u_bounds") };
  let line = LinePlaces { program: l, matrix: gl.uniform(l, "u_matrix"), color: gl.uniform(l, "u_color"), bounds: gl.uniform(l, "u_bounds"), width: gl.uniform(l, "u_width"), dash: gl.uniform(l, "u_dash") };
  let shade = ShadePlaces { program: s, matrix: gl.uniform(s, "u_matrix"), dark: gl.uniform(s, "u_dark"), bright: gl.uniform(s, "u_bright"), bounds: gl.uniform(s, "u_bounds"), scale: gl.uniform(s, "u_scale") };
  let picture = PicturePlaces { program: t, matrix: gl.uniform(t, "u_matrix"), alpha: gl.uniform(t, "u_alpha"), bounds: gl.uniform(t, "u_bounds"), scale: gl.uniform(t, "u_scale") };
  let block = BlockPlaces { program: b, matrix: gl.uniform(b, "u_matrix"), roof: gl.uniform(b, "u_roof"), bright: gl.uniform(b, "u_bright"), dim: gl.uniform(b, "u_dim") };
  Some(Painter { fill: fill, line: line, shade: shade, picture: picture, block: block, square: polygons([0, 0, WHOLE, 0, WHOLE, WHOLE, 0, WHOLE], [0, 1, 2, 0, 2, 3]) })
}

// The side of the square of a painter.
const WHOLE: i32 = 4096;

// Frees the programs.
pub function (p: Painter) close(): () {
  gl_delete_program(p.fill.program);
  gl_delete_program(p.line.program);
  gl_delete_program(p.shade.program);
  gl_delete_program(p.picture.program);
  gl_delete_program(p.block.program);
  free(p.square);
}

// Starts draws on the whole canvas.
pub function (p: Painter) begin(c: gl.Canvas): () {
  gl_scissor(0, 0, c.width(), c.height());
  gl_enable_attrib(1);
}

// Empties the space, and starts draws of blocks in it.
pub function (p: Painter) enter(s: gl.Space): () {
  s.enter();
  gl_enable_attrib(1);
}

// Ends the draws in the space, and gives the canvas its state again.
pub function (p: Painter) leave(c: gl.Canvas, s: gl.Space): () {
  loose();
  c.leave(s);
}

// Gives the canvas its state again.
pub function (p: Painter) finish(c: gl.Canvas): () {
  loose();
  c.resume();
}

// Binds no buffer and no place of a vertex.
function loose(): () {
  gl_disable_attrib(1);
  gl_disable_attrib(2);
  gl_disable_attrib(3);
  gl_bind_buffer(ARRAY, 0);
  gl_bind_buffer(ELEMENTS, 0);
}

// All the triangles of a mesh.
pub function (m: Mesh) all(): Part {
  Part { from: 0, count: m.count }
}

const SHORT: i32 = 5122;

const BYTE: i32 = 5120;

const UNSIGNED_INT: i32 = 5125;

const TRIANGLES: i32 = 4;

const TEXTURE: i32 = 3553;

function set_matrix(place: i32, m: [f64]): () {
  unsafe {
    let data: usize = __alloc(64);
    for i in 0..16 {
      __store_i32(data + (4 * i) as usize, f32_bits(m[i] as f32));
    }
    gl_uniform_matrix(place, 1, 0, data);
    __free(data, 64);
  }
}

// The colour with each channel times its alpha and `alpha`.
function set_color(place: i32, color: i32, alpha: f64): () {
  let k = (color >> 24 & 255) as f64 / 255.0 * alpha;
  let part = (shift: i32): f32 => ((color >> shift & 255) as f64 / 255.0 * k) as f32;
  gl_uniform4f(place, part(0), part(8), part(16), k as f32);
}

function set_bounds(place: i32, b: Bounds): () {
  gl_uniform4f(place, b.x0 as f32, b.y0 as f32, b.x1 as f32, b.y1 as f32);
}

// Draws the part `at` of a mesh of polygons.
pub function (p: Painter) fill(m: Mesh, at: Part, matrix: [f64], b: Bounds, color: i32, alpha: f64): () {
  if at.count <= 0 || m.count == 0 {
    return;
  }
  gl_use_program(p.fill.program);
  set_matrix(p.fill.matrix, matrix);
  set_bounds(p.fill.bounds, b);
  set_color(p.fill.color, color, alpha);
  places_only(m);
  draw(m, at);
}

// The vertices of a mesh of polygons have a place and nothing else.
function places_only(m: Mesh): () {
  gl_disable_attrib(1);
  gl_disable_attrib(2);
  gl_disable_attrib(3);
  gl_bind_buffer(ARRAY, m.vertices);
  gl_attrib_pointer(0, 2, SHORT, 0, m.stride, 0 as usize);
}

// Draws the part `at` of a mesh of polygons with the light of `gl.numbers`. The
// texture covers the square from 0 to `side` units of the mesh. The number 0 gives
// the colour `dark`, 128 gives no colour, and 255 gives the colour `bright`.
pub function (p: Painter) shade(m: Mesh, at: Part, light: gl.Texture, side: f64, matrix: [f64], b: Bounds, dark: i32, bright: i32): () {
  if at.count <= 0 || m.count == 0 || light.id == 0 {
    return;
  }
  gl_use_program(p.shade.program);
  set_matrix(p.shade.matrix, matrix);
  set_bounds(p.shade.bounds, b);
  set_color(p.shade.dark, dark, 1.0);
  set_color(p.shade.bright, bright, 1.0);
  gl_uniform1f(p.shade.scale, (1.0 / side) as f32);
  gl_bind_texture(TEXTURE, light.id);
  places_only(m);
  draw(m, at);
}

// Draws the part `at` of a mesh of polygons with the texture `t`, which covers the
// square from 0 to `side` units of the mesh.
pub function (p: Painter) picture(m: Mesh, at: Part, t: gl.Texture, side: f64, matrix: [f64], b: Bounds, alpha: f64): () {
  if at.count <= 0 || m.count == 0 || t.id == 0 {
    return;
  }
  gl_use_program(p.picture.program);
  set_matrix(p.picture.matrix, matrix);
  set_bounds(p.picture.bounds, b);
  gl_uniform1f(p.picture.alpha, alpha as f32);
  gl_uniform1f(p.picture.scale, (1.0 / side) as f32);
  gl_bind_texture(TEXTURE, t.id);
  places_only(m);
  draw(m, at);
}

// Draws the picture of a space on the whole window.
pub function (p: Painter) all_of(s: gl.Space, alpha: f64): () {
  let side = WHOLE as f64;
  let k = 2.0 / side;
  p.picture(p.square, p.square.all(), s.picture(), side, [k, 0.0, 0.0, 0.0, 0.0, k, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, -1.0, -1.0, 0.0, 1.0], Bounds { x0: 0.0, y0: 0.0, x1: 2.0 * side, y1: 2.0 * side }, alpha);
}

// Draws the part `at` of a mesh of blocks in a space. The third column of the matrix is
// for the height.
pub function (p: Painter) block(m: Mesh, at: Part, matrix: [f64], t: Tone): () {
  if at.count <= 0 || m.count == 0 {
    return;
  }
  gl_use_program(p.block.program);
  set_matrix(p.block.matrix, matrix);
  set_color(p.block.roof, t.roof, 1.0);
  set_color(p.block.bright, t.bright, 1.0);
  set_color(p.block.dim, t.dim, 1.0);
  gl_bind_buffer(ARRAY, m.vertices);
  gl_attrib_pointer(0, 3, SHORT, 0, m.stride, 0 as usize);
  gl_attrib_pointer(1, 2, BYTE, 0, m.stride, 6 as usize);
  draw(m, at);
}

function draw(m: Mesh, at: Part): () {
  gl_bind_buffer(ELEMENTS, m.triangles);
  gl_draw_elements(TRIANGLES, at.count, UNSIGNED_INT, (4 * at.from) as usize);
}

// Draws the part `at` of a mesh of lines. A line that is thinner than one
// pixel has the width of one pixel and less colour.
pub function (p: Painter) line(m: Mesh, at: Part, matrix: [f64], b: Bounds, pen: Pen, color: i32, alpha: f64): () {
  if at.count <= 0 || m.count == 0 || pen.width <= 0.0 {
    return;
  }
  let half = pen.width.max(1.0) / 2.0 + 0.5;
  gl_use_program(p.line.program);
  set_matrix(p.line.matrix, matrix);
  set_bounds(p.line.bounds, b);
  set_color(p.line.color, color, alpha * pen.width.min(1.0));
  // The w of the middle of the window is 1.
  gl_uniform3f(p.line.width, (half * pen.unit / 4096.0) as f32, half as f32, 1.0 as f32);
  gl_uniform3f(p.line.dash, pen.on as f32, if pen.off > 0.0 { (pen.on + pen.off) as f32 } else { 0.0 as f32 }, (1.0 / pen.unit) as f32);
  gl_bind_buffer(ARRAY, m.vertices);
  gl_attrib_pointer(0, 2, SHORT, 0, m.stride, 0 as usize);
  gl_attrib_pointer(1, 2, SHORT, 0, m.stride, 4 as usize);
  gl_attrib_pointer(2, 1, SHORT, 0, m.stride, 8 as usize);
  gl_attrib_pointer(3, 2, BYTE, 0, m.stride, 10 as usize);
  gl_enable_attrib(1);
  gl_enable_attrib(2);
  gl_enable_attrib(3);
  draw(m, at);
}

// The matrix that puts the point `x`, `y` of a mesh at the middle of a window
// of `width` by `height`, with `size` pixels for each unit, turned by `turn`
// radians to the right.
pub function flat(x: f64, y: f64, size: f64, turn: f64, width: i32, height: i32): f64[] {
  let (c, s) = (turn.cos() * size, turn.sin() * size);
  let (w, h) = (2.0 / (width as f64), 2.0 / (height as f64));
  let (a, b) = (c * w, -s * h);
  let (d, e) = (-s * w, -c * h);
  [a, b, 0.0, 0.0, d, e, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, -(a * x + d * y), -(b * x + e * y), 0.0, 1.0]
}
```
