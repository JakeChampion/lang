# Android GPU canvas

This module draws on the window of a NativeActivity app of `std/android` with the GPU, through EGL and OpenGL ES 2. The app draws each image once into a texture. Each frame then draws textures at their positions, which costs the CPU almost nothing.

## Model

`open_context` makes an OpenGL ES 2 context, with a surface of one pixel that keeps it current. `attach` then puts the canvas on a window, and `detach` takes it off again. The context, the program and the textures stay through `detach`, so an app keeps its images while its window is away.

One context can draw on more than one window. A live wallpaper has two windows when the home screen and the wallpaper picker show it together. `beside` gives a second canvas on the context of the first, and `attach` puts that canvas on the second window. Each canvas has its own surface and its own layer.

The textures and the OpenGL ES objects of the app are those of the context, so each canvas draws them. `make_current` tells OpenGL ES which canvas the draws that follow go to. `detach` takes one canvas off its window, and the other canvases stay.

A canvas draws an external texture only when it has the program that `external` compiles. The canvas that `external` gives has it, and so does each canvas that `beside` then makes from that canvas.

`next_frame` and `frame_times` tell what became of a frame after `present`: when the GPU completed it, when the system took it to show, and when the display showed it. An app that animates finds from these times how long its frames take, and how late a frame shows. They use the `EGL_ANDROID_get_frame_timestamps` extension, which each Android version from 8 has. On a system with no such extension, `next_frame` gives -1.

`open` makes a context and attaches it to a window in one call. `attach_offscreen` puts the canvas on an image in GPU memory, `open_offscreen` does both steps, and `read` copies the pixels of the canvas into a frame.

A `Texture` holds the pixels of an offscreen frame of `std/android/draw`. Those pixels are premultiplied: each channel holds its value times the alpha, as `draw` makes them on a frame that starts transparent. `update` puts the pixels of a frame of the same size in a texture that exists, so a picture that changes each frame keeps one texture. A texture has no filter: `draw_part` on a larger rectangle gives each pixel of the texture as a block.

`compressed` makes a texture of a picture from the blocks of `std/etc2`. It needs an eighth of the memory.

A frame of the app has these steps:

1. `clear` fills the window with one colour. The window holds premultiplied pixels with their alpha. So a colour with an alpha below 1 lets the thing behind the window show, on a window that `translucent` of `std/android` made translucent.
2. `draw` puts a texture at a position, and `draw_part` puts a part of it on a rectangle. Each one has an alpha and a clip to a band of rows. `draw_part` also has a `Fade`, a ramp of the alpha between two rows. A part on a larger rectangle repeats its nearest texels, so a texture of one pixel fills a rectangle with one colour.
3. `present` shows the frame. The display shows it at its next vsync. It gives `Lost` when the device lost the context, for example after a GPU reset. The textures are then gone: the app closes the canvas and opens a new one.

An app with more than one canvas on a context calls `make_current` before step 1. `make_current` gives `ContextLost` when the device lost the context. The app then detaches each canvas of the context, closes one of them, and opens a new one.

`external` makes a texture that a producer of frames fills, such as a `SurfaceTexture` of Android that a media player draws into. `draw_external` draws its current frame on a rectangle, through the transform matrix of the producer. `fit` gives the rectangle of a frame in a box with its shape kept. A video then shows with bars at its sides or above and below it. A GPU with no `GL_OES_EGL_image_external` gives a texture with the id 0, and `draw_external` then draws nothing.

`begin_layer` sends the draws that follow to a layer of the size of the window, and `end_layer` sends them to the window again. `begin_layer` gives the canvas with the layer, which the first call makes, so a canvas that draws no layer has none. `draw_layer` then draws the layer with one alpha. A group of images that overlap fades as one image in this way, with no image showing through the images over it.

A `Space` is a picture with a depth for each pixel, so a near shape hides a far one in any order of the draws. `enter` empties it and sends the draws that follow to it, and `leave` sends them to the window again. Its `picture` is a texture, which the app then draws with one alpha. The draws of the space come before the draws of the frame. A change of the target in a frame is slow on the GPU of a phone.

An app can draw with its own OpenGL ES calls on the context of the canvas, for example a simulation that runs in its own shaders. The context is OpenGL ES 3 where the device has it, and OpenGL ES 2 on other devices. The app makes its calls between two draws of the canvas, and then calls `resume`. `resume` gives the canvas the OpenGL ES state that its draws need. `examples/android/fluid` draws in this way.

`program` makes a program from two shaders, and `uniform` finds a uniform of it. `std/android/mesh` draws triangles with its own programs.

Positions are in pixels, from the top left corner of the window. Each texture pixel goes on one window pixel, so an image at a whole pixel position keeps its sharp edges.

## Contracts

Call each function on the loop thread, between `open_context` and `close`. After OpenGL ES calls of the app, call `resume` before the next draw of the canvas. The calls of the app must not delete the objects of the canvas, and must leave no buffer bound to `GL_ARRAY_BUFFER`. Detach the canvas from its window before the `WindowDestroyed` event of the window returns. Free each texture with `free` before `close`.

Call `close` on one canvas of a context only, after `detach` on each other canvas of that context. Between `make_current` on a canvas and `present` on it, draw on that canvas only. A texture comes from a frame of `draw.offscreen`, whose stride is its width.

## Module assembly

The root chunk keeps the order of the declarations.

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<shaders>>

<<canvas>>

<<drawing>>

<<glyphs>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws on the window of a NativeActivity app with the GPU,
// through EGL and OpenGL ES 2.
import "std/android/native_window";
import "std/android";
import "core/cmp";
import "std/android/draw";
import "std/etc2";
import "std/jni";
```

### `C functions`

The functions of `libEGL.so` and `libGLESv2.so` that the module calls. Each one is in every Android version that the toolchain builds for. `glTexImage2D` takes 9 integers, so its last 3 go on the stack.

```fern
<<C functions>>=
@import("libEGL.so", "eglGetDisplay")
function egl_display(native: usize): usize;

@import("libEGL.so", "eglInitialize")
function egl_initialize(display: usize, major: usize, minor: usize): i32;

@import("libEGL.so", "eglChooseConfig")
function egl_choose(display: usize, attributes: usize, configs: usize, size: i32, count: usize): i32;

@import("libEGL.so", "eglGetConfigAttrib")
function egl_config_attrib(display: usize, config: usize, attribute: i32, value: usize): i32;

@import("libEGL.so", "eglCreateContext")
function egl_create_context(display: usize, config: usize, share: usize, attributes: usize): usize;

@import("libEGL.so", "eglCreatePbufferSurface")
function egl_create_pbuffer(display: usize, config: usize, attributes: usize): usize;

@import("libEGL.so", "eglCreateWindowSurface")
function egl_create_surface(display: usize, config: usize, window: usize, attributes: usize): usize;

@import("libEGL.so", "eglMakeCurrent")
function egl_current(display: usize, draw: usize, read: usize, context: usize): i32;

@import("libEGL.so", "eglSwapInterval")
function egl_swap_interval(display: usize, interval: i32): i32;

@import("libEGL.so", "eglSwapBuffers")
function egl_swap(display: usize, surface: usize): i32;

@import("libEGL.so", "eglDestroySurface")
function egl_destroy_surface(display: usize, surface: usize): i32;

@import("libEGL.so", "eglDestroyContext")
function egl_destroy_context(display: usize, context: usize): i32;

@import("libEGL.so", "eglTerminate")
function egl_terminate(display: usize): i32;

@import("libEGL.so", "eglGetError")
function egl_error(): i32;

@import("libEGL.so", "eglSurfaceAttrib")
function egl_surface_attrib(display: usize, surface: usize, attribute: i32, value: i32): i32;

@import("libEGL.so", "eglGetProcAddress")
function egl_proc(name: usize): usize;

@import("libandroid.so", "ANativeWindow_setBuffersGeometry")
function c_window_set_geometry(window: usize, width: i32, height: i32, format: i32): i32;

@import("libGLESv2.so", "glCreateShader")
function gl_create_shader(kind: i32): i32;

@import("libGLESv2.so", "glShaderSource")
function gl_shader_source(shader: i32, count: i32, strings: usize, lengths: usize): ();

@import("libGLESv2.so", "glCompileShader")
function gl_compile_shader(shader: i32): ();

@import("libGLESv2.so", "glGetShaderiv")
function gl_shader_iv(shader: i32, name: i32, out: usize): ();

@import("libGLESv2.so", "glDeleteShader")
function gl_delete_shader(shader: i32): ();

@import("libGLESv2.so", "glCreateProgram")
function gl_create_program(): i32;

@import("libGLESv2.so", "glAttachShader")
function gl_attach_shader(program: i32, shader: i32): ();

@import("libGLESv2.so", "glBindAttribLocation")
function gl_bind_attrib(program: i32, index: i32, name: usize): ();

@import("libGLESv2.so", "glLinkProgram")
function gl_link_program(program: i32): ();

@import("libGLESv2.so", "glGetProgramiv")
function gl_program_iv(program: i32, name: i32, out: usize): ();

@import("libGLESv2.so", "glUseProgram")
function gl_use_program(program: i32): ();

@import("libGLESv2.so", "glGetUniformLocation")
function gl_uniform_location(program: i32, name: usize): i32;

@import("libGLESv2.so", "glUniform1i")
function gl_uniform1i(location: i32, v: i32): ();

@import("libGLESv2.so", "glUniform1f")
function gl_uniform1f(location: i32, v: f32): ();

@import("libGLESv2.so", "glUniform2f")
function gl_uniform2f(location: i32, a: f32, b: f32): ();

@import("libGLESv2.so", "glUniformMatrix4fv")
function gl_uniform_matrix4(location: i32, count: i32, transpose: i32, value: usize): ();

@import("libGLESv2.so", "glUniform4f")
function gl_uniform4f(location: i32, a: f32, b: f32, c: f32, d: f32): ();

@import("libGLESv2.so", "glVertexAttribPointer")
function gl_attrib_pointer(index: i32, size: i32, kind: i32, normalized: i32, stride: i32, data: usize): ();

@import("libGLESv2.so", "glEnableVertexAttribArray")
function gl_enable_attrib(index: i32): ();

@import("libGLESv2.so", "glGenTextures")
function gl_gen_textures(n: i32, out: usize): ();

@import("libGLESv2.so", "glDeleteTextures")
function gl_delete_textures(n: i32, ids: usize): ();

@import("libGLESv2.so", "glBindTexture")
function gl_bind_texture(target: i32, id: i32): ();

@import("libGLESv2.so", "glActiveTexture")
function gl_active_texture(unit: i32): ();

@import("libGLESv2.so", "glTexParameteri")
function gl_tex_parameter(target: i32, name: i32, value: i32): ();

@import("libGLESv2.so", "glGetError")
function gl_get_error(): i32;

@import("libGLESv2.so", "glGetIntegerv")
function gl_get_integer(name: i32, out: usize): ();

@import("libGLESv2.so", "glPixelStorei")
function gl_pixel_store(name: i32, value: i32): ();

@import("libGLESv2.so", "glTexImage2D")
function gl_tex_image(target: i32, level: i32, inner: i32, width: i32, height: i32, border: i32, format: i32, kind: i32, pixels: usize): ();

@import("libGLESv2.so", "glCompressedTexImage2D")
function gl_compressed_image(target: i32, level: i32, format: i32, width: i32, height: i32, border: i32, size: i32, data: usize): ();

@import("libGLESv2.so", "glTexSubImage2D")
function gl_tex_sub_image(target: i32, level: i32, x: i32, y: i32, width: i32, height: i32, format: i32, kind: i32, pixels: usize): ();

@import("libGLESv2.so", "glGenFramebuffers")
function gl_gen_framebuffers(n: i32, out: usize): ();

@import("libGLESv2.so", "glDeleteFramebuffers")
function gl_delete_framebuffers(n: i32, ids: usize): ();

@import("libGLESv2.so", "glBindFramebuffer")
function gl_bind_framebuffer(target: i32, id: i32): ();

@import("libGLESv2.so", "glFramebufferTexture2D")
function gl_framebuffer_texture(target: i32, attachment: i32, textarget: i32, texture: i32, level: i32): ();

@import("libGLESv2.so", "glCheckFramebufferStatus")
function gl_framebuffer_status(target: i32): i32;

@import("libGLESv2.so", "glViewport")
function gl_viewport(x: i32, y: i32, width: i32, height: i32): ();

@import("libGLESv2.so", "glScissor")
function gl_scissor(x: i32, y: i32, width: i32, height: i32): ();

@import("libGLESv2.so", "glGenRenderbuffers")
function gl_gen_renderbuffers(n: i32, out: usize): ();

@import("libGLESv2.so", "glDeleteRenderbuffers")
function gl_delete_renderbuffers(n: i32, ids: usize): ();

@import("libGLESv2.so", "glBindRenderbuffer")
function gl_bind_renderbuffer(target: i32, id: i32): ();

@import("libGLESv2.so", "glRenderbufferStorage")
function gl_renderbuffer_storage(target: i32, format: i32, width: i32, height: i32): ();

@import("libGLESv2.so", "glFramebufferRenderbuffer")
function gl_framebuffer_renderbuffer(target: i32, attachment: i32, kind: i32, id: i32): ();

@import("libGLESv2.so", "glInvalidateFramebuffer")
function gl_invalidate_framebuffer(target: i32, count: i32, attachments: usize): ();

@import("libGLESv2.so", "glEnable")
function gl_enable(cap: i32): ();

@import("libGLESv2.so", "glDisable")
function gl_disable(cap: i32): ();

@import("libGLESv2.so", "glBlendFunc")
function gl_blend_func(source: i32, dest: i32): ();

@import("libGLESv2.so", "glClearColor")
function gl_clear_color(r: f32, g: f32, b: f32, a: f32): ();

@import("libGLESv2.so", "glClear")
function gl_clear(mask: i32): ();

@import("libGLESv2.so", "glDrawArrays")
function gl_draw_arrays(mode: i32, first: i32, count: i32): ();

@import("libGLESv2.so", "glReadPixels")
function gl_read_pixels(x: i32, y: i32, width: i32, height: i32, format: i32, kind: i32, pixels: usize): ();

@import("libGLESv2.so", "glFinish")
function gl_finish(): ();
```

### `shaders`

One program draws each quad. A corner has a place `a_pos` in the rectangle `u_dst` of the window, and a place `a_uv` in the rectangle `u_src` of the texture. Both are the corners of the unit square for one quad. `draw_pieces` gives its own corners, with the unit square in both uniforms, so one draw call has many quads. The fragment shader multiplies the premultiplied texel by the alpha and by the ramp `u_fade`: the alpha goes from `u_fade.z` at row `u_fade.x` to `u_fade.w` at row `u_fade.y`. A row is the centre of a pixel less half a pixel, so the ramp starts on the first row. The texture coordinates need high precision, so the fragment shader asks for it where the GPU has it.

A third program draws an external texture. The vertex shader turns the rows over. The transform matrix of a producer takes texture coordinates from the bottom left corner of the frame. The module compiles this program at the first `external`.

A second program draws text. Each glyph is two triangles, with a position on the window and a position in the atlas at each corner. The fragment shader multiplies the premultiplied colour `u_color` by the coverage of the glyph in the atlas.

```fern
<<shaders>>=
const VERTEX_SHADER: string = "attribute vec2 a_pos;\nattribute vec2 a_uv;\nuniform vec2 u_screen;\nuniform vec4 u_dst;\nuniform vec4 u_src;\nvarying vec2 v_uv;\nvarying float v_y;\nvoid main() {\n  vec2 p = u_dst.xy + a_pos * u_dst.zw;\n  v_uv = mix(u_src.xy, u_src.zw, a_uv);\n  v_y = p.y;\n  gl_Position = vec4(p.x / u_screen.x * 2.0 - 1.0, 1.0 - p.y / u_screen.y * 2.0, 0.0, 1.0);\n}\n";

const FRAGMENT_SHADER: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform sampler2D u_tex;\nuniform float u_alpha;\nuniform vec4 u_fade;\nvarying vec2 v_uv;\nvarying float v_y;\nvoid main() {\n  float t = clamp((v_y - 0.5 - u_fade.x) / (u_fade.y - u_fade.x), 0.0, 1.0);\n  gl_FragColor = texture2D(u_tex, v_uv) * (u_alpha * mix(u_fade.z, u_fade.w, t));\n}\n";

const TEXT_VERTEX_SHADER: string = "attribute vec2 a_pos;\nattribute vec2 a_uv;\nuniform vec2 u_screen;\nvarying vec2 v_uv;\nvoid main() {\n  v_uv = a_uv;\n  gl_Position = vec4(a_pos.x / u_screen.x * 2.0 - 1.0, 1.0 - a_pos.y / u_screen.y * 2.0, 0.0, 1.0);\n}\n";

const TEXT_FRAGMENT_SHADER: string = "#ifdef GL_FRAGMENT_PRECISION_HIGH\nprecision highp float;\n#else\nprecision mediump float;\n#endif\nuniform sampler2D u_atlas;\nuniform vec4 u_color;\nvarying vec2 v_uv;\nvoid main() {\n  gl_FragColor = u_color * texture2D(u_atlas, v_uv).a;\n}\n";

const VIDEO_VERTEX_SHADER: string = "attribute vec2 a_pos;\nuniform vec2 u_screen;\nuniform vec4 u_dst;\nuniform mat4 u_matrix;\nvarying vec2 v_uv;\nvoid main() {\n  vec2 p = u_dst.xy + a_pos * u_dst.zw;\n  v_uv = (u_matrix * vec4(a_pos.x, 1.0 - a_pos.y, 0.0, 1.0)).xy;\n  gl_Position = vec4(p.x / u_screen.x * 2.0 - 1.0, 1.0 - p.y / u_screen.y * 2.0, 0.0, 1.0);\n}\n";

const VIDEO_FRAGMENT_SHADER: string = "#extension GL_OES_EGL_image_external : require\nprecision mediump float;\nuniform samplerExternalOES u_tex;\nvarying vec2 v_uv;\nvoid main() {\n  gl_FragColor = texture2D(u_tex, v_uv);\n}\n";

const GL_VERTEX_SHADER: i32 = 35633;

const GL_FRAGMENT_SHADER: i32 = 35632;

const GL_COMPILE_STATUS: i32 = 35713;

const GL_LINK_STATUS: i32 = 35714;

// The shader of `kind` from `source`, or 0 when it does not compile.
function shader(kind: i32, source: string): i32 {
  let id = gl_create_shader(kind);
  if id == 0 {
    return 0;
  }
  unsafe {
    let text = jni.cstr(source);
    let list: usize = __alloc(16);
    __store_ptr(list, text);
    gl_shader_source(id, 1, list, 0 as usize);
    gl_compile_shader(id);
    __store_i32(list + 8 as usize, 0);
    gl_shader_iv(id, GL_COMPILE_STATUS, list + 8 as usize);
    let ok = __load_i32(list + 8 as usize) != 0;
    __free(list, 16);
    jni.free_buffer(text);
    if !ok {
      gl_delete_shader(id);
      return 0;
    }
  }
  id
}

// The program of the shaders from `vertex` and `fragment`, with each
// attribute of `attributes` at its index, or 0 when it does not link.
pub function program(vertex: string, fragment: string, attributes: string[]): i32 {
  let vs = shader(GL_VERTEX_SHADER, vertex);
  let fs = shader(GL_FRAGMENT_SHADER, fragment);
  if vs == 0 || fs == 0 {
    return 0;
  }
  let id = gl_create_program();
  gl_attach_shader(id, vs);
  gl_attach_shader(id, fs);
  for i in 0..attributes.len() {
    let name = jni.cstr(attributes[i]);
    gl_bind_attrib(id, i, name);
    unsafe {
      jni.free_buffer(name);
    }
  }
  gl_link_program(id);
  gl_delete_shader(vs);
  gl_delete_shader(fs);
  unsafe {
    let out: usize = __alloc(8);
    __store_i32(out, 0);
    gl_program_iv(id, GL_LINK_STATUS, out);
    let ok = __load_i32(out) != 0;
    __free(out, 8);
    if !ok {
      return 0;
    }
  }
  id
}

// The location of the uniform `name` of a program.
pub function uniform(program: i32, name: string): i32 {
  let s = jni.cstr(name);
  let at = gl_uniform_location(program, s);
  unsafe {
    jni.free_buffer(s);
  }
  at
}
```

### `canvas`

`open_context` chooses an EGL configuration that can draw on a window and on a pbuffer with OpenGL ES 2. It asks for an OpenGL ES 3 context first, which runs each OpenGL ES 2 call and shader of this module, and for an OpenGL ES 2 context when the device has no OpenGL ES 3. It has 8 bits for each of red, green, blue and alpha. Where no configuration can draw on a window, as on Mesa with no display server, it takes one for pbuffers only, and `attach` then fails. `attach` gives the window the pixel format of the configuration first. The swap interval of 1 makes `present` keep to the vsync of the display.

`Places` holds the locations of the uniforms. `quad` is 8 floats in C memory, the corners of the unit square in the order of a triangle strip. The layer is a texture of the size of the window with a framebuffer that draws into it. Its id is 0 until `begin_layer` makes it.

The display, the configuration, the context, `pbuffer`, the programs and `quad` belong to the context. Each canvas of the context holds the same values of them. The surface, the window, the size and the layer belong to one canvas. A canvas with no surface has no layer, so an app can drop it with no call. The viewport and the `u_screen` uniforms are state of the context. `make_current` sets them to the size of its canvas.

```fern
<<canvas>>=
struct Places { screen: i32, dst: i32, src: i32, alpha: i32, fade: i32, tex: i32 }

// The text program and the locations of its uniforms.
struct TextPlaces { program: i32, screen: i32, color: i32, atlas: i32 }

// The program of external textures and the locations of its uniforms. The
// program is 0 until the first external texture.
struct VideoPlaces { program: i32, screen: i32, dst: i32, matrix: i32, tex: i32 }

// `pbuffer` is the surface of one pixel that keeps the context current.
// `surface` is the surface that the canvas draws on: a window, an image, or
// `pbuffer` when the canvas is detached. `window` is 0 off a window.
pub opaque struct Canvas { display: usize, config: usize, context: usize, pbuffer: usize, surface: usize, window: android.Window, program: i32, places: Places, text: TextPlaces, video: VideoPlaces, quad: usize, width: i32, height: i32, layer: Texture, framebuffer: i32, left: i32, right: i32, frame_id: usize, frame_times: usize }

// A copy of `c` that shows on another surface. The caller makes sure that
// `window` is a live ANativeWindow, that `surface` is an EGL surface of it,
// and that `frame_id` and `frame_times` are functions of the EGL library, or
// that each one is 0.
pub unsafe function (c: Canvas) with_surface(window: android.Window, surface: usize, frame_id: usize, frame_times: usize): Canvas {
  Canvas { ...c, window: window, surface: surface, frame_id: frame_id, frame_times: frame_times }
}

// The width of the surface, in pixels.
pub function (c: Canvas) width(): i32 {
  c.width
}

// The height of the surface, in pixels.
pub function (c: Canvas) height(): i32 {
  c.height
}

// The EGL surface that the canvas shows on, or 0.
pub function (c: Canvas) surface(): usize {
  c.surface
}

// The ANativeWindow pointer of the surface, or 0.
pub function (c: Canvas) window(): android.Window {
  c.window
}

// The texture that a layer draws into.
pub function (c: Canvas) layer(): Texture {
  c.layer
}

// What `present` did: it showed the frame, the canvas has no window, or the
// device lost the context.
@derive(cmp.Eq)
pub enum Shown { Showed, NoWindow, Lost }

// What `make_current` did: the draws go to the surface of the canvas, the
// canvas has no surface that takes them, or the device lost the context.
@derive(cmp.Eq)
pub enum Aimed { OnSurface, NoSurface, ContextLost }

// An image on the GPU. Its id is 0 when it holds no image.
pub struct Texture { id: i32, width: i32, height: i32 }

// The alpha goes from `a0` at the row `y0` to `a1` at the row `y1`, and
// stays at `a0` above `y0` and at `a1` below `y1`.
pub struct Fade { y0: i32, y1: i32, a0: f64, a1: f64 }

// No ramp: the alpha is the same on each row.
pub function no_fade(): Fade {
  Fade { y0: 0, y1: 1, a0: 1.0, a1: 1.0 }
}

const EGL_NONE: i32 = 12344;

const EGL_NATIVE_VISUAL_ID: i32 = 12334;

const EGL_CONTEXT_CLIENT_VERSION: i32 = 12440;

const GL_TEXTURE_2D: i32 = 3553;

const GL_TEXTURE0: i32 = 33984;

const GL_FLOAT: i32 = 5126;

const GL_BLEND: i32 = 3042;

const GL_DITHER: i32 = 3024;

const GL_SCISSOR_TEST: i32 = 3089;

const GL_ONE_MINUS_SRC_ALPHA: i32 = 771;

const GL_FRAMEBUFFER: i32 = 36160;

const GL_COLOR_BUFFER_BIT: i32 = 16384;

const EGL_WINDOW_BIT: i32 = 4;

const EGL_PBUFFER_BIT: i32 = 1;

// The attributes of the EGL configuration: red, green, blue and alpha of 8
// bits, the kind of surface `surface`, and OpenGL ES 2.
function config_attributes(surface: i32): i32[] {
  [12324, 8, 12323, 8, 12322, 8, 12321, 8, 12339, surface, 12352, 4, EGL_NONE]
}

const EGL_CONTEXT_LOST: i32 = 12302;

// A canvas with no window, or None when the device cannot make an OpenGL ES
// 2 context.
pub function open_context(): Option[Canvas] {
  let d = egl_display(0 as usize);
  if d == 0 as usize || egl_initialize(d, 0 as usize, 0 as usize) == 0 {
    return None;
  }
  let config = choose_config(d, EGL_WINDOW_BIT | EGL_PBUFFER_BIT);
  if config == 0 as usize {
    config = choose_config(d, EGL_PBUFFER_BIT);
  }
  let ctx = context(d, config);
  if ctx == 0 as usize {
    return fail(d, 0 as usize, 0 as usize);
  }
  let pbuffer = pbuffer_of(d, config, 1, 1);
  if pbuffer == 0 as usize || egl_current(d, pbuffer, pbuffer, ctx) == 0 {
    return fail(d, pbuffer, ctx);
  }
  start(d, config, pbuffer, ctx)
}

// A canvas on the window `w`, or None when the device cannot make one.
pub function open(w: android.Window): Option[Canvas] {
  let Some(c) = open_context() else {
    return None;
  };
  let on = c.attach(w);
  if !on.attached() {
    close(on);
    return None;
  }
  Some(on)
}

// A canvas on an image of `width` by `height` in GPU memory, or None when
// the device cannot make one. `present` does nothing on it.
pub function open_offscreen(width: i32, height: i32): Option[Canvas] {
  let Some(c) = open_context() else {
    return None;
  };
  let on = c.attach_offscreen(width, height);
  if !on.attached() {
    close(on);
    return None;
  }
  Some(on)
}

// The canvas on the window `w`, in place of the surface it drew on. When
// the window takes no surface, the canvas comes back detached.
pub function (c: Canvas) attach(w: android.Window): Canvas {
  let off = c.detach();
  let set = c_window_set_geometry(w.raw(), 0, 0, visual_format(off.display, off.config));
  let surface = egl_create_surface(off.display, off.config, w.raw(), 0 as usize);
  let on = off.bind(surface, w.width(), w.height());
  if on.attached() {
    let interval = egl_swap_interval(on.display, 1);
    if on.frame_times != 0 as usize {
      let timed = egl_surface_attrib(on.display, on.surface, EGL_TIMESTAMPS_ANDROID, 1);
    }
    return Canvas { ...on, window: w };
  }
  on
}

// The canvas on a new image of `width` by `height` in GPU memory, in place
// of the surface it drew on.
pub function (c: Canvas) attach_offscreen(width: i32, height: i32): Canvas {
  let off = c.detach();
  off.bind(pbuffer_of(off.display, off.config, width, height), width, height)
}

// The canvas off its surface, with its layer freed. Its textures stay, and
// so does each other canvas of its context.
pub function (c: Canvas) detach(): Canvas {
  if !c.attached() {
    return c;
  }
  let r = egl_current(c.display, c.pbuffer, c.pbuffer, c.context);
  free_layer(c);
  let s = egl_destroy_surface(c.display, c.surface);
  c.beside()
}

// A canvas with no surface on the context of `c`, to attach to one more
// window. `c` stays on its surface.
pub function (c: Canvas) beside(): Canvas {
  Canvas { ...c, surface: c.pbuffer, window: native_window.none(), width: 0, height: 0, layer: Texture { id: 0, width: 0, height: 0 }, framebuffer: 0 }
}

// Sends the draws that follow to the surface of the canvas.
pub function (c: Canvas) make_current(): Aimed {
  if egl_current(c.display, c.surface, c.surface, c.context) == 0 {
    if egl_error() == EGL_CONTEXT_LOST {
      return ContextLost;
    }
    return NoSurface;
  }
  if !c.attached() {
    return NoSurface;
  }
  c.aim();
  OnSurface
}

// The canvas is on a window or on an image.
pub function (c: Canvas) attached(): bool {
  c.surface != c.pbuffer
}

// The canvas drawing on `surface` of `width` by `height`. It stays on its
// pbuffer when `surface` is 0 or cannot be made current.
function (c: Canvas) bind(surface: usize, width: i32, height: i32): Canvas {
  if surface == 0 as usize {
    return c;
  }
  if egl_current(c.display, surface, surface, c.context) == 0 {
    let s = egl_destroy_surface(c.display, surface);
    let r = egl_current(c.display, c.pbuffer, c.pbuffer, c.context);
    return c;
  }
  Canvas { ...c, surface: surface }.sized(width, height)
}

// A pbuffer surface of `width` by `height`, or 0.
function pbuffer_of(d: usize, config: usize, width: i32, height: i32): usize {
  unsafe {
    let attrs: usize = __alloc(24);
    // EGL_WIDTH and EGL_HEIGHT.
    __store_i32(attrs, 12375);
    __store_i32(attrs + 4 as usize, width);
    __store_i32(attrs + 8 as usize, 12374);
    __store_i32(attrs + 12 as usize, height);
    __store_i32(attrs + 16 as usize, EGL_NONE);
    let surface = egl_create_pbuffer(d, config, attrs);
    __free(attrs, 24);
    return surface;
  }
}

// An OpenGL ES 3 context of the configuration, or an OpenGL ES 2 context on
// a device with no OpenGL ES 3, or 0.
function context(d: usize, config: usize): usize {
  if config == 0 as usize {
    return 0 as usize;
  }
  let ctx = context_of(d, config, 3);
  if ctx == 0 as usize {
    return context_of(d, config, 2);
  }
  ctx
}

// A context of the OpenGL ES version `version`, or 0.
function context_of(d: usize, config: usize, version: i32): usize {
  unsafe {
    let attrs: usize = __alloc(16);
    __store_i32(attrs, EGL_CONTEXT_CLIENT_VERSION);
    __store_i32(attrs + 4 as usize, version);
    __store_i32(attrs + 8 as usize, EGL_NONE);
    let ctx = egl_create_context(d, config, 0 as usize, attrs);
    __free(attrs, 16);
    return ctx;
  }
}

// The first configuration with the attributes for the kinds of surface in
// `surface`, or 0 when there is none.
function choose_config(d: usize, surface: i32): usize {
  unsafe {
    let attrs = config_attributes(surface);
    let buf: usize = __alloc(80);
    for i in 0..attrs.len() {
      __store_i32(buf + (4 * i) as usize, attrs[i]);
    }
    __store_ptr(buf + 64 as usize, 0 as usize);
    __store_i32(buf + 72 as usize, 0);
    let config = 0 as usize;
    if egl_choose(d, buf, buf + 64 as usize, 1, buf + 72 as usize) != 0 && __load_i32(buf + 72 as usize) == 1 {
      config = __load_ptr(buf + 64 as usize);
    }
    __free(buf, 80);
    return config;
  }
}

// The pixel format of the window that the configuration draws in.
function visual_format(d: usize, config: usize): i32 {
  unsafe {
    let out: usize = __alloc(8);
    __store_i32(out, 0);
    let got = egl_config_attrib(d, config, EGL_NATIVE_VISUAL_ID, out);
    let format = __load_i32(out);
    __free(out, 8);
    return format;
  }
}

function fail(d: usize, surface: usize, ctx: usize): Option[Canvas] {
  if surface != 0 as usize {
    let s = egl_destroy_surface(d, surface);
  }
  if ctx != 0 as usize {
    let c = egl_destroy_context(d, ctx);
  }
  let t = egl_terminate(d);
  None
}

// The canvas with its programs and its quad, once its context is current.
function start(d: usize, config: usize, pbuffer: usize, ctx: usize): Option[Canvas] {
  let p = program(VERTEX_SHADER, FRAGMENT_SHADER, ["a_pos", "a_uv"]);
  let tp = program(TEXT_VERTEX_SHADER, TEXT_FRAGMENT_SHADER, ["a_pos", "a_uv"]);
  if p == 0 || tp == 0 {
    return fail(d, pbuffer, ctx);
  }
  let text = TextPlaces { program: tp, screen: uniform(tp, "u_screen"), color: uniform(tp, "u_color"), atlas: uniform(tp, "u_atlas") };
  gl_use_program(tp);
  gl_uniform1i(text.atlas, 0);
  gl_use_program(p);
  let places = Places { screen: uniform(p, "u_screen"), dst: uniform(p, "u_dst"), src: uniform(p, "u_src"), alpha: uniform(p, "u_alpha"), fade: uniform(p, "u_fade"), tex: uniform(p, "u_tex") };
  gl_uniform1i(places.tex, 0);
  unsafe {
    let quad: usize = __alloc(32);
    let corners = [0.0, 0.0, 1.0, 0.0, 0.0, 1.0, 1.0, 1.0];
    for i in 0..8 {
      __store_i32(quad + (4 * i) as usize, f32_bits(corners[i] as f32));
    }
    corners_at(quad);
    gl_enable_attrib(0);
    gl_enable_attrib(1);
    gl_disable(GL_DITHER);
    gl_enable(GL_BLEND);
    gl_blend_func(1, GL_ONE_MINUS_SRC_ALPHA);
    gl_enable(GL_SCISSOR_TEST);
    return Some(Canvas { display: d, config: config, context: ctx, pbuffer: pbuffer, surface: pbuffer, window: native_window.none(), program: p, places: places, text: text, video: VideoPlaces { program: 0, screen: 0, dst: 0, matrix: 0, tex: 0 }, quad: quad, width: 0, height: 0, layer: Texture { id: 0, width: 0, height: 0 }, framebuffer: 0, left: 0, right: 1 << 30, frame_id: proc("eglGetNextFrameIdANDROID"), frame_times: proc("eglGetFrameTimestampsANDROID") });
  }
}

// The canvas for a window of `width` by `height`. It frees the layer of
// the size before.
pub function (c: Canvas) sized(width: i32, height: i32): Canvas {
  if width == c.width && height == c.height {
    return c;
  }
  free_layer(c);
  let on = Canvas { ...c, width: width, height: height, layer: Texture { id: 0, width: 0, height: 0 }, framebuffer: 0 };
  on.aim();
  on
}

// The canvas with a layer of its size, which it makes when it has none.
function (c: Canvas) with_layer(): Canvas {
  if c.layer.id != 0 {
    return c;
  }
  let tex = blank(c.width, c.height);
  let fb = one_id(gl_gen_framebuffers);
  aimed_at(fb, tex);
  if gl_framebuffer_status(GL_FRAMEBUFFER) != 36053 {
    free(tex);
    delete_framebuffer(fb);
    tex = Texture { id: 0, width: 0, height: 0 };
    fb = 0;
  }
  gl_bind_framebuffer(GL_FRAMEBUFFER, 0);
  Canvas { ...c, layer: tex, framebuffer: fb }
}

// The framebuffer `fb` with the texture `t`, as the target of the draws.
function aimed_at(fb: i32, t: Texture): () {
  gl_bind_framebuffer(GL_FRAMEBUFFER, fb);
  gl_framebuffer_texture(GL_FRAMEBUFFER, 36064, GL_TEXTURE_2D, t.id, 0);
}

// The id that `make` gives.
function one_id(make: (i32, usize) => ()): i32 {
  unsafe {
    let out: usize = __alloc(8);
    make(1, out);
    let id = __load_i32(out);
    __free(out, 8);
    id
  }
}

// A picture with a depth for each pixel.
pub opaque struct Space { picture: Texture, frame: i32, depth: i32 }

const GL_RENDERBUFFER: i32 = 36161;

const GL_DEPTH_ATTACHMENT: i32 = 36096;

const GL_DEPTH_TEST: i32 = 2929;

// An empty space, or None when the GPU cannot make it. It needs OpenGL ES 3.
pub function space(width: i32, height: i32): Option[Space] {
  if width <= 0 || height <= 0 || version() < 3 {
    return None;
  }
  let s = Space { picture: blank(width, height), frame: one_id(gl_gen_framebuffers), depth: one_id(gl_gen_renderbuffers) };
  gl_bind_renderbuffer(GL_RENDERBUFFER, s.depth);
  // 24 bits for each depth.
  gl_renderbuffer_storage(GL_RENDERBUFFER, 33190, width, height);
  aimed_at(s.frame, s.picture);
  gl_framebuffer_renderbuffer(GL_FRAMEBUFFER, GL_DEPTH_ATTACHMENT, GL_RENDERBUFFER, s.depth);
  let good = gl_framebuffer_status(GL_FRAMEBUFFER) == 36053;
  gl_bind_framebuffer(GL_FRAMEBUFFER, 0);
  if !good {
    free_space(s);
    return None;
  }
  Some(s)
}

pub function free_space(s: Space): () {
  delete_framebuffer(s.frame);
  unsafe {
    let ids: usize = __alloc(8);
    __store_i32(ids, s.depth);
    gl_delete_renderbuffers(1, ids);
    __free(ids, 8);
  }
  free(s.picture);
}

// The picture of the space. Its first row is the lowest one.
pub function (s: Space) picture(): Texture {
  s.picture
}

// Empties the space, and sends the draws that follow to it. The depth goes from -1 for
// the nearest to 1.
pub function (s: Space) enter(): () {
  gl_bind_framebuffer(GL_FRAMEBUFFER, s.frame);
  gl_viewport(0, 0, s.picture.width, s.picture.height);
  gl_disable(GL_SCISSOR_TEST);
  gl_disable(GL_BLEND);
  gl_enable(GL_DEPTH_TEST);
  gl_clear_color(0.0 as f32, 0.0 as f32, 0.0 as f32, 0.0 as f32);
  gl_clear(16384 | 256);
}

// Sends the draws that follow to the window again. The picture stays, and the depths do
// not, so the GPU does not write them to the memory.
pub function (c: Canvas) leave(s: Space): () {
  unsafe {
    let all: usize = __alloc(8);
    __store_i32(all, GL_DEPTH_ATTACHMENT);
    gl_invalidate_framebuffer(GL_FRAMEBUFFER, 1, all);
    __free(all, 8);
  }
  gl_disable(GL_DEPTH_TEST);
  c.resume();
}

// Gives the quad program the corners at `quad`, for the window and for the
// texture.
function corners_at(quad: usize): () {
  gl_attrib_pointer(0, 2, GL_FLOAT, 0, 0, quad);
  gl_attrib_pointer(1, 2, GL_FLOAT, 0, 0, quad);
}

// Gives the context the viewport and the `u_screen` uniforms of the size of
// the canvas.
function (c: Canvas) aim(): () {
  gl_viewport(0, 0, c.width, c.height);
  gl_use_program(c.text.program);
  gl_uniform2f(c.text.screen, c.width as f32, c.height as f32);
  gl_use_program(c.program);
  gl_uniform2f(c.places.screen, c.width as f32, c.height as f32);
}

function free_layer(c: Canvas): () {
  if c.framebuffer != 0 {
    delete_framebuffer(c.framebuffer);
  }
  free(c.layer);
}

function delete_framebuffer(fb: i32): () {
  unsafe {
    let ids: usize = __alloc(8);
    __store_i32(ids, fb);
    gl_delete_framebuffers(1, ids);
    __free(ids, 8);
  }
}

// Gives the canvas its OpenGL ES state again, after OpenGL ES calls of the
// app. The draws that follow go to the window.
pub function (c: Canvas) resume(): () {
  gl_bind_framebuffer(GL_FRAMEBUFFER, 0);
  gl_viewport(0, 0, c.width, c.height);
  gl_active_texture(GL_TEXTURE0);
  gl_use_program(c.program);
  corners_at(c.quad);
  gl_enable_attrib(0);
  gl_enable_attrib(1);
  gl_pixel_store(3317, 4);
  gl_enable(GL_BLEND);
  gl_blend_func(1, GL_ONE_MINUS_SRC_ALPHA);
  gl_enable(GL_SCISSOR_TEST);
}

// Shows the frame that the canvas drew on its window.
pub function (c: Canvas) present(): Shown {
  if c.window.is_none() {
    return NoWindow;
  }
  if egl_swap(c.display, c.surface) != 0 {
    return Showed;
  }
  if egl_error() == EGL_CONTEXT_LOST {
    return Lost;
  }
  NoWindow
}

// The address of the EGL function `name`, or 0 when the system has none.
function proc(name: string): usize {
  let s = jni.cstr(name);
  let at = egl_proc(s);
  unsafe {
    jni.free_buffer(s);
  }
  at
}

const EGL_TIMESTAMPS_ANDROID: i32 = 12336;

const EGL_RENDERING_COMPLETE_TIME_ANDROID: i32 = 12341;

const EGL_COMPOSITION_LATCH_TIME_ANDROID: i32 = 12342;

const EGL_DISPLAY_PRESENT_TIME_ANDROID: i32 = 12346;

// The number of the frame that the next `present` shows, for `frame_times`.
// It is -1 when the canvas is not on a window, or the system does not tell
// the times of frames.
pub function (c: Canvas) next_frame(): i64 {
  if c.window.is_none() || c.frame_id == 0 as usize {
    return -1i64;
  }
  unsafe {
    let out: usize = __alloc(8);
    __store_i64(out, -1i64);
    let ok = __c_call3(c.frame_id, c.display, c.surface, out);
    let id = __load_i64(out);
    __free(out, 8);
    if ok == 0 as usize {
      return -1i64;
    }
    return id;
  }
}

// What became of a frame, each as a time on the monotonic clock in
// nanoseconds: the GPU completed the frame at `done_ns`, the system took it
// to show at `taken_ns`, and the display showed it at `shown_ns`. A time is
// 0 while the system does not know it yet, and -1 when the system does not
// tell it.
pub struct FrameTimes { done_ns: i64, taken_ns: i64, shown_ns: i64 }

// A time that EGL gave. EGL_TIMESTAMP_PENDING_ANDROID is -2, and
// EGL_TIMESTAMP_INVALID_ANDROID is -1.
function told(ns: i64): i64 {
  if ns == -2i64 {
    return 0i64;
  }
  if ns < 0i64 {
    return -1i64;
  }
  ns
}

// The times of the frame with the number `frame` of `next_frame`. Android
// knows the times of a frame some frames after the frame, and keeps them
// for some more frames.
pub function (c: Canvas) frame_times(frame: i64): FrameTimes {
  if frame < 0i64 || c.window.is_none() || c.frame_times == 0 as usize {
    return FrameTimes { done_ns: -1i64, taken_ns: -1i64, shown_ns: -1i64 };
  }
  unsafe {
    let names: usize = __alloc(12);
    let out: usize = __alloc(24);
    __store_i32(names, EGL_RENDERING_COMPLETE_TIME_ANDROID);
    __store_i32(names + 4 as usize, EGL_COMPOSITION_LATCH_TIME_ANDROID);
    __store_i32(names + 8 as usize, EGL_DISPLAY_PRESENT_TIME_ANDROID);
    __store_i64(out, -1i64);
    __store_i64(out + 8 as usize, -1i64);
    __store_i64(out + 16 as usize, -1i64);
    let ok = __c_call6(c.frame_times, c.display, c.surface, frame as usize, 3 as usize, names, out);
    let times = FrameTimes { done_ns: told(__load_i64(out)), taken_ns: told(__load_i64(out + 8 as usize)), shown_ns: told(__load_i64(out + 16 as usize)) };
    __free(names, 12);
    __free(out, 24);
    if ok == 0 as usize {
      return FrameTimes { done_ns: -1i64, taken_ns: -1i64, shown_ns: -1i64 };
    }
    return times;
  }
}

// Frees the layer, the program memory, the surfaces and the context. Free
// the textures first.
pub function close(c: Canvas): () {
  let off = c.detach();
  unsafe {
    __free(off.quad, 32);
  }
  let r = egl_current(off.display, 0 as usize, 0 as usize, 0 as usize);
  let s = egl_destroy_surface(off.display, off.pbuffer);
  let x = egl_destroy_context(off.display, off.context);
  let t = egl_terminate(off.display);
}
```

### `drawing`

A texture keeps the nearest texel at each pixel, and its edges do not repeat. `smooth` gives a texture the LINEAR filter, for a picture that the app draws at a different size. `most_side` gives the most pixels of one side of a texture. `texture` copies the frame, so the app can release the frame after the call. The scissor test keeps each draw to its band of rows, and to the columns that `columns` set. The rows of OpenGL go from the bottom, so the band is turned over first.

```fern
<<drawing>>=
const GL_RGBA: i32 = 6408;

const GL_LUMINANCE: i32 = 6409;

const GL_UNSIGNED_BYTE: i32 = 5121;

// A texture of `width` by `height` with no pixels set yet.
function blank(width: i32, height: i32): Texture {
  upload(0 as usize, width, height)
}

// A texture of the premultiplied pixels of the offscreen frame `f`.
pub function texture(f: draw.Frame): Texture {
  if f.width() <= 0 || f.height() <= 0 || f.stride() != f.width() {
    return Texture { id: 0, width: 0, height: 0 };
  }
  upload(f.bits(), f.width(), f.height())
}

// A texture with one number for each pixel, from 0 for 0 to 1 for 255. A shader
// gets it as the red, the green and the blue. A draw at a different size mixes
// the pixels. The id is 0 when `pixels` has fewer than `width` times `height`.
pub function numbers(width: i32, height: i32, pixels: [u8]): Texture {
  if width <= 0 || height <= 0 || pixels.len() < width * height {
    return Texture { id: 0, width: 0, height: 0 };
  }
  unsafe {
    made(__bytes_data(pixels), width, height, GL_LUMINANCE).smooth()
  }
}

const GL_COMPRESSED_RGB8_ETC2: i32 = 37492;

// A texture of the blocks that `encode` of `std/etc2` gives for a picture. The GPU
// keeps the blocks, so the texture needs half a byte for each pixel. A draw at a
// different size mixes the pixels. The id is 0 when `blocks` does not have the length
// for the picture, and on OpenGL ES 2.
pub function compressed(width: i32, height: i32, blocks: [u8]): Texture {
  if width <= 0 || height <= 0 || blocks.len() != etc2.size(width, height) || version() < 3 {
    return Texture { id: 0, width: 0, height: 0 };
  }
  let t = bare(width, height);
  unsafe {
    gl_compressed_image(GL_TEXTURE_2D, 0, GL_COMPRESSED_RGB8_ETC2, width, height, 0, blocks.len(), __bytes_data(blocks));
  }
  t.smooth()
}

function upload(pixels: usize, width: i32, height: i32): Texture {
  made(pixels, width, height, GL_RGBA)
}

function made(pixels: usize, width: i32, height: i32, format: i32): Texture {
  let t = bare(width, height);
  // A row of a texture with four bytes for each pixel always starts at a multiple
  // of 4.
  gl_pixel_store(3317, if format == GL_RGBA { 4 } else { 1 });
  gl_tex_image(GL_TEXTURE_2D, 0, format, width, height, 0, format, GL_UNSIGNED_BYTE, pixels);
  gl_pixel_store(3317, 4);
  t
}

// A texture with no memory for its pixels.
function bare(width: i32, height: i32): Texture {
  let id = 0;
  unsafe {
    let out: usize = __alloc(8);
    gl_gen_textures(1, out);
    id = __load_i32(out);
    __free(out, 8);
  }
  gl_bind_texture(GL_TEXTURE_2D, id);
  // NEAREST for both filters, and CLAMP_TO_EDGE for both axes.
  gl_tex_parameter(GL_TEXTURE_2D, 10241, 9728);
  gl_tex_parameter(GL_TEXTURE_2D, 10240, 9728);
  gl_tex_parameter(GL_TEXTURE_2D, 10242, 33071);
  gl_tex_parameter(GL_TEXTURE_2D, 10243, 33071);
  Texture { id: id, width: width, height: height }
}

// `t` with the LINEAR filter. A draw at a different size then mixes the
// four pixels that are nearest to each place.
pub function (t: Texture) smooth(): Texture {
  if t.id == 0 {
    return t;
  }
  gl_bind_texture(GL_TEXTURE_2D, t.id);
  gl_tex_parameter(GL_TEXTURE_2D, 10241, 9729);
  gl_tex_parameter(GL_TEXTURE_2D, 10240, 9729);
  t
}

// The number with the name `name` in the state of the context. It is 0 for a
// name that the context does not know, and with no current context.
function integer(name: i32): i32 {
  let n = 0;
  unsafe {
    let out: usize = __alloc(8);
    __store_i32(out, 0);
    gl_get_integer(name, out);
    n = __load_i32(out);
    __free(out, 8);
  }
  n
}

// The most pixels of one side of a texture, or 0 with no current context.
pub function most_side(): i32 {
  integer(3379)
}

// The major version of OpenGL ES of the current context: 3, or 2 on a device
// that has no OpenGL ES 3.
pub function version(): i32 {
  let n = integer(33307);
  // OpenGL ES 2 does not know the name, and it keeps an error for that.
  if n == 0 {
    let _ = gl_get_error();
    return 2;
  }
  n
}

// Puts the pixels of the offscreen frame `f` in the texture `t`. The frame
// must have the size of the texture. False when the texture did not change.
pub function (t: Texture) update(f: draw.Frame): bool {
  if t.id == 0 || f.width() != t.width || f.height() != t.height || f.stride() != f.width() {
    return false;
  }
  gl_bind_texture(GL_TEXTURE_2D, t.id);
  gl_pixel_store(3317, 4);
  gl_tex_sub_image(GL_TEXTURE_2D, 0, 0, 0, t.width, t.height, GL_RGBA, GL_UNSIGNED_BYTE, f.bits());
  true
}

pub function free(t: Texture): () {
  if t.id == 0 {
    return;
  }
  unsafe {
    let ids: usize = __alloc(8);
    __store_i32(ids, t.id);
    gl_delete_textures(1, ids);
    __free(ids, 8);
  }
}

// The pixels that the canvas drew, in a frame from `draw.offscreen`, with the
// top row first. Release the frame with `draw.release`.
pub function (c: Canvas) read(): draw.Frame {
  let f = draw.offscreen(c.width, c.height);
  if f.width() == 0 {
    return f;
  }
  gl_finish();
  let up = draw.offscreen(c.width, c.height);
  gl_read_pixels(0, 0, c.width, c.height, GL_RGBA, GL_UNSIGNED_BYTE, up.bits());
  // OpenGL gives the bottom row first.
  for row in 0..c.height {
    f.blit(unsafe { draw.frame_from_raw(up.window(), up.buffer(), up.bits() + ((c.height - 1 - row) * c.width * 4) as usize, up.width(), 1, up.stride()) }, 0, row);
  }
  draw.release(up);
  f
}

// Fills the window, or the layer between `begin_layer` and `end_layer`,
// with `color`. The window keeps the alpha of `color`, so an alpha of 0
// leaves it transparent.
pub function (c: Canvas) clear(color: i32): () {
  gl_scissor(0, 0, c.width, c.height);
  let a = (color >> 24 & 255) as f32 / 255.0;
  let part = a / 255.0;
  gl_clear_color((color & 255) as f32 * part, (color >> 8 & 255) as f32 * part, (color >> 16 & 255) as f32 * part, a);
  gl_clear(GL_COLOR_BUFFER_BIT);
}

// Draws `t` with its top left corner at x and y, with the alpha `alpha`,
// on the rows from clip0 up to clip1.
pub function (c: Canvas) draw(t: Texture, x: i32, y: i32, alpha: f64, clip0: i32, clip1: i32): () {
  c.draw_part(t, Part { x: 0, y: 0, w: t.width, h: t.height }, Part { x: x, y: y, w: t.width, h: t.height }, alpha, no_fade(), clip0, clip1);
}

// A rectangle of pixels.
@derive(cmp.Eq)
pub struct Part { x: i32, y: i32, w: i32, h: i32 }

// Draws the part `from` of `t` on the rectangle `to` of the window, with the
// alpha `alpha` and the ramp `fade`, on the rows from clip0 up to clip1.
pub function (c: Canvas) draw_part(t: Texture, from: Part, to: Part, alpha: f64, fade: Fade, clip0: i32, clip1: i32): () {
  if t.id == 0 || from.w <= 0 || from.h <= 0 {
    return;
  }
  let tw = t.width as f32;
  let th = t.height as f32;
  c.quad_of(t.id, to, from.x as f32 / tw, from.y as f32 / th, (from.x + from.w) as f32 / tw, (from.y + from.h) as f32 / th, alpha, fade, clip0, clip1);
}

const GL_TEXTURE_EXTERNAL_OES: i32 = 36197;

// A new external texture, and the canvas with the program that draws it.
// The id of the texture is 0 when the GPU has no external textures.
pub function (c: Canvas) external(): (Canvas, Texture) {
  let on = c;
  if on.video.program == 0 {
    let p = program(VIDEO_VERTEX_SHADER, VIDEO_FRAGMENT_SHADER, ["a_pos"]);
    if p == 0 {
      return (c, Texture { id: 0, width: 0, height: 0 });
    }
    let places = VideoPlaces { program: p, screen: uniform(p, "u_screen"), dst: uniform(p, "u_dst"), matrix: uniform(p, "u_matrix"), tex: uniform(p, "u_tex") };
    gl_use_program(p);
    gl_uniform1i(places.tex, 0);
    gl_use_program(c.program);
    on = Canvas { ...c, video: places };
  }
  let id = 0;
  unsafe {
    let out: usize = __alloc(8);
    gl_gen_textures(1, out);
    id = __load_i32(out);
    __free(out, 8);
  }
  gl_bind_texture(GL_TEXTURE_EXTERNAL_OES, id);
  // LINEAR for both filters, and CLAMP_TO_EDGE for both axes.
  gl_tex_parameter(GL_TEXTURE_EXTERNAL_OES, 10241, 9729);
  gl_tex_parameter(GL_TEXTURE_EXTERNAL_OES, 10240, 9729);
  gl_tex_parameter(GL_TEXTURE_EXTERNAL_OES, 10242, 33071);
  gl_tex_parameter(GL_TEXTURE_EXTERNAL_OES, 10243, 33071);
  gl_bind_texture(GL_TEXTURE_EXTERNAL_OES, 0);
  (on, Texture { id: id, width: 0, height: 0 })
}

// Draws the current frame of the external texture `t` on the rectangle
// `to`. `matrix` is the 16 numbers of the transform of the producer, column
// by column.
pub function (c: Canvas) draw_external(t: Texture, matrix: f32[], to: Part): () {
  if t.id == 0 || c.video.program == 0 || matrix.len() != 16 || to.w <= 0 || to.h <= 0 {
    return;
  }
  gl_scissor(0, 0, c.width, c.height);
  gl_use_program(c.video.program);
  gl_uniform2f(c.video.screen, c.width as f32, c.height as f32);
  gl_uniform4f(c.video.dst, to.x as f32, to.y as f32, to.w as f32, to.h as f32);
  unsafe {
    let m: usize = __alloc(64);
    for i in 0..16 {
      __store_i32(m + (4 * i) as usize, f32_bits(matrix[i]));
    }
    gl_uniform_matrix4(c.video.matrix, 1, 0, m);
    __free(m, 64);
  }
  gl_bind_texture(GL_TEXTURE_EXTERNAL_OES, t.id);
  gl_draw_arrays(5, 0, 4);
  gl_bind_texture(GL_TEXTURE_EXTERNAL_OES, 0);
  gl_use_program(c.program);
}

// The largest rectangle with the shape of `width` by `height` in the middle
// of `box`. It is `box` when the shape has no size.
pub function fit(width: i32, height: i32, box: Part): Part {
  if width <= 0 || height <= 0 {
    return box;
  }
  let w = box.w;
  let h = (box.w as i64 * (height as i64) / (width as i64)) as i32;
  if h > box.h {
    h = box.h;
    w = (box.h as i64 * (width as i64) / (height as i64)) as i32;
  }
  Part { x: box.x + (box.w - w) / 2, y: box.y + (box.h - h) / 2, w: w, h: h }
}

// The canvas with its layer, which the first call makes. The draws that
// follow go into the layer until `end_layer`. The layer starts transparent.
pub function (c: Canvas) begin_layer(): Canvas {
  let on = c.with_layer();
  gl_bind_framebuffer(GL_FRAMEBUFFER, on.framebuffer);
  on.clear(0);
  on
}

pub function (c: Canvas) end_layer(): () {
  gl_bind_framebuffer(GL_FRAMEBUFFER, 0);
}

// Draws the layer with its top left corner at x and y, with the alpha
// `alpha`. The rows of the layer texture go from the bottom.
pub function (c: Canvas) draw_layer(x: i32, y: i32, alpha: f64): () {
  if c.layer.id == 0 {
    return;
  }
  c.quad_of(c.layer.id, Part { x: x, y: y, w: c.width, h: c.height }, 0.0 as f32, 1.0 as f32, 1.0 as f32, 0.0 as f32, alpha, no_fade(), 0, c.height);
}

// The canvas that draws only on the columns from x0 up to x1.
pub function (c: Canvas) columns(x0: i32, x1: i32): Canvas {
  Canvas { ...c, left: x0, right: x1 }
}

// The part `from` of a texture, and its place `to` on the canvas.
pub struct Piece { from: Part, to: Part }

// Draws the pieces of the texture `t` in one draw call, as `draw_part` draws
// each one in turn with no ramp.
pub function (c: Canvas) draw_pieces(t: Texture, pieces: Piece[], clip0: i32, clip1: i32): () {
  let n = pieces.len();
  if t.id == 0 || n == 0 || !c.limit(clip0, clip1) {
    return;
  }
  gl_bind_texture(GL_TEXTURE_2D, t.id);
  let zero = 0.0 as f32;
  let one = 1.0 as f32;
  gl_uniform4f(c.places.dst, zero, zero, one, one);
  gl_uniform4f(c.places.src, zero, zero, one, one);
  gl_uniform1f(c.places.alpha, one);
  gl_uniform4f(c.places.fade, zero, one, one, one);
  let tw = t.width as f32;
  let th = t.height as f32;
  unsafe {
    let buf: usize = __alloc(n * CORNERS);
    let at = buf;
    for p in pieces {
      let f = p.from;
      store_corners(at, p.to, f.x as f32 / tw, f.y as f32 / th, (f.x + f.w) as f32 / tw, (f.y + f.h) as f32 / th);
      at += CORNERS as usize;
    }
    draw_corners(buf, n);
    __free(buf, n * CORNERS);
  }
  corners_at(c.quad);
}

const GL_TRIANGLES: i32 = 4;

// The bytes of a quad of two triangles: six corners of four floats, x and y
// on the window, and u and v in the texture.
const CORNERS: i32 = 96;

// Writes a quad on the rectangle `to`, with the texture from u0, v0 to u1,
// v1. The caller makes sure that `at` has room for CORNERS bytes.
unsafe function store_corners(at: usize, to: Part, u0: f32, v0: f32, u1: f32, v1: f32): () {
  let x0 = to.x as f32;
  let y0 = to.y as f32;
  let x1 = (to.x + to.w) as f32;
  let y1 = (to.y + to.h) as f32;
  unsafe {
    store_corner(at, x0, y0, u0, v0);
    store_corner(at + 16 as usize, x1, y0, u1, v0);
    store_corner(at + 32 as usize, x0, y1, u0, v1);
    store_corner(at + 48 as usize, x1, y0, u1, v0);
    store_corner(at + 64 as usize, x1, y1, u1, v1);
    store_corner(at + 80 as usize, x0, y1, u0, v1);
  }
}

@inline
unsafe function store_corner(at: usize, x: f32, y: f32, u: f32, v: f32): () {
  unsafe {
    __store_i32(at, f32_bits(x));
    __store_i32(at + 4 as usize, f32_bits(y));
    __store_i32(at + 8 as usize, f32_bits(u));
    __store_i32(at + 12 as usize, f32_bits(v));
  }
}

// Draws the `n` quads at `buf`, which the caller wrote with `store_corners`.
unsafe function draw_corners(buf: usize, n: i32): () {
  gl_attrib_pointer(0, 2, GL_FLOAT, 0, 16, buf);
  gl_attrib_pointer(1, 2, GL_FLOAT, 0, 16, buf + 8 as usize);
  gl_draw_arrays(GL_TRIANGLES, 0, 6 * n);
}

// Limits the draws to the rows from clip0 up to clip1 and the columns of the
// canvas. False when that holds no pixel.
function (c: Canvas) limit(clip0: i32, clip1: i32): bool {
  let top = clip0.max(0);
  let bottom = clip1.min(c.height);
  let left = c.left.max(0);
  let right = c.right.min(c.width);
  if bottom <= top || right <= left {
    return false;
  }
  gl_scissor(left, c.height - bottom, right - left, bottom - top);
  true
}

function (c: Canvas) quad_of(id: i32, to: Part, u0: f32, v0: f32, u1: f32, v1: f32, alpha: f64, fade: Fade, clip0: i32, clip1: i32): () {
  if alpha <= 0.0 || !c.limit(clip0, clip1) {
    return;
  }
  gl_bind_texture(GL_TEXTURE_2D, id);
  gl_uniform4f(c.places.dst, to.x as f32, to.y as f32, to.w as f32, to.h as f32);
  gl_uniform4f(c.places.src, u0, v0, u1, v1);
  gl_uniform1f(c.places.alpha, alpha as f32);
  gl_uniform4f(c.places.fade, fade.y0 as f32, fade.y1 as f32, fade.a0 as f32, fade.a1 as f32);
  gl_draw_arrays(5, 0, 4);
}
```

### `glyphs`

An `Atlas` holds the coverage of glyphs in pages of `size` by `size` texels, one byte for each texel. `add` puts a glyph on the shelf of the last page: the glyphs of a shelf go left to right, and a new shelf starts under the tallest glyph of the shelf above. When a glyph does not fit on the last page, `add` starts a new page. Each glyph has a border of one empty texel, so a glyph never shows the edge of its neighbour.

`draw_glyphs` draws the glyphs of a text in one colour. It makes one draw call for each page that the glyphs are on, and then puts the quad program back.

```fern
<<glyphs>>=
const GL_ALPHA: i32 = 6406;

const GL_UNPACK_ALIGNMENT: i32 = 3317;

// Pages of glyph coverage. The cursor is at x and y on the last page, and
// `row` is the height of the shelf there.
pub struct Atlas { pages: i32[], size: i32, x: i32, y: i32, row: i32 }

// Where a glyph of w by h is: on page `page`, at x and y.
pub struct Slot { page: i32, x: i32, y: i32, w: i32, h: i32 }

// The glyph in `slot` with its top left corner at x and y on the window.
pub struct Glyph { slot: Slot, x: i32, y: i32 }

// An atlas with no pages, which `add` makes pages of `size` by `size` for.
pub function atlas(size: i32): Atlas {
  Atlas { pages: [], size: size, x: 0, y: 0, row: 0 }
}

// Frees each page of the atlas.
pub function free_atlas(a: Atlas): () {
  for id in a.pages {
    free(Texture { id: id, width: a.size, height: a.size });
  }
}

// The atlas with the coverage `cov` of w by h added, and its slot. A glyph
// larger than a page gets a slot of no size.
pub function (a: Atlas) add(w: i32, h: i32, cov: [u8]): (Atlas, Slot) {
  if w <= 0 || h <= 0 || w + 2 > a.size || h + 2 > a.size || cov.len() < w * h {
    return (a, Slot { page: 0, x: 0, y: 0, w: 0, h: 0 });
  }
  let at = a;
  if at.x + w + 2 > at.size {
    at = Atlas { ...at, x: 0, y: at.y + at.row, row: 0 };
  }
  if at.pages.len() == 0 || at.y + h + 2 > at.size {
    at = Atlas { ...at, pages: at.pages.append(page(at.size)), x: 0, y: 0, row: 0 };
  }
  upload_glyph(at.pages[at.pages.len() - 1], at.x, at.y, w, h, cov);
  let slot = Slot { page: at.pages.len() - 1, x: at.x + 1, y: at.y + 1, w: w, h: h };
  (Atlas { ...at, x: at.x + w + 2, row: at.row.max(h + 2) }, slot)
}

// A page of `size` by `size` texels.
function page(size: i32): i32 {
  let id = 0;
  unsafe {
    let out: usize = __alloc(8);
    gl_gen_textures(1, out);
    id = __load_i32(out);
    __free(out, 8);
  }
  gl_bind_texture(GL_TEXTURE_2D, id);
  gl_tex_parameter(GL_TEXTURE_2D, 10241, 9728);
  gl_tex_parameter(GL_TEXTURE_2D, 10240, 9728);
  gl_tex_parameter(GL_TEXTURE_2D, 10242, 33071);
  gl_tex_parameter(GL_TEXTURE_2D, 10243, 33071);
  gl_pixel_store(GL_UNPACK_ALIGNMENT, 1);
  gl_tex_image(GL_TEXTURE_2D, 0, GL_ALPHA, size, size, 0, GL_ALPHA, GL_UNSIGNED_BYTE, 0 as usize);
  gl_pixel_store(GL_UNPACK_ALIGNMENT, 4);
  id
}

// Writes `cov` of w by h into page `id` with its border, from x and y.
function upload_glyph(id: i32, x: i32, y: i32, w: i32, h: i32, cov: [u8]): () {
  let bw = w + 2;
  let bh = h + 2;
  unsafe {
    let buf: usize = __alloc(bw * bh);
    for i in 0..bw * bh {
      __store_u8(buf + i as usize, 0);
    }
    for row in 0..h {
      for col in 0..w {
        __store_u8(buf + ((row + 1) * bw + col + 1) as usize, cov[row * w + col] as i32);
      }
    }
    gl_bind_texture(GL_TEXTURE_2D, id);
    gl_pixel_store(GL_UNPACK_ALIGNMENT, 1);
    gl_tex_sub_image(GL_TEXTURE_2D, 0, x, y, bw, bh, GL_ALPHA, GL_UNSIGNED_BYTE, buf);
    gl_pixel_store(GL_UNPACK_ALIGNMENT, 4);
    __free(buf, bw * bh);
  }
}

// Draws the glyphs `gs` of the atlas `a` in `color`, with the alpha
// `alpha`, on the rows from clip0 up to clip1.
pub function (c: Canvas) draw_glyphs(a: Atlas, gs: Glyph[], color: i32, alpha: f64, clip0: i32, clip1: i32): () {
  if alpha <= 0.0 || gs.len() == 0 || !c.limit(clip0, clip1) {
    return;
  }
  gl_use_program(c.text.program);
  let k = (color >> 24 & 255) as f64 / 255.0 * alpha;
  gl_uniform4f(c.text.color, ((color & 255) as f64 / 255.0 * k) as f32, ((color >> 8 & 255) as f64 / 255.0 * k) as f32, ((color >> 16 & 255) as f64 / 255.0 * k) as f32, k as f32);
  for pg in 0..a.pages.len() {
    c.glyph_page(a, gs, pg);
  }
  gl_use_program(c.program);
  corners_at(c.quad);
}

// Draws the glyphs of `gs` on page `pg` in one draw call.
function (c: Canvas) glyph_page(a: Atlas, gs: Glyph[], pg: i32): () {
  let n = 0;
  for g in gs {
    if g.slot.page == pg && g.slot.w > 0 {
      n += 1;
    }
  }
  if n == 0 {
    return;
  }
  let size = a.size as f32;
  gl_bind_texture(GL_TEXTURE_2D, a.pages[pg]);
  unsafe {
    let buf: usize = __alloc(n * CORNERS);
    let at = buf;
    for g in gs {
      let t = g.slot;
      if t.page == pg && t.w > 0 {
        store_corners(at, Part { x: g.x, y: g.y, w: t.w, h: t.h }, t.x as f32 / size, t.y as f32 / size, (t.x + t.w) as f32 / size, (t.y + t.h) as f32 / size);
        at += CORNERS as usize;
      }
    }
    draw_corners(buf, n);
    __free(buf, n * CORNERS);
  }
}
```
