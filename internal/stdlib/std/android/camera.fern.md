# Camera

This module reads the frames of a camera of the phone, through the camera API of the NDK.

## Model

`start` opens the first camera that looks in the direction `facing`, and asks it for frames of `width` by `height` pixels. `sizes` gives the sizes that a camera can give.

The camera sends its frames to an image reader. For each new frame the reader writes a byte to a pipe on the looper of the loop thread. Then the loop gives the event `android.Ready(android.IDENT_CAMERA)`, and `event` gives the newest frame. `newest` gives that frame to an app that does not have the event. A frame that the app did not read before the next frame is lost, so a slow app sees fewer frames and not old ones.

A `Frame` has the luma `y` with one byte for each pixel, row by row. It has the chroma `u` and `v` with one byte for each block of 2 by 2 pixels. `ns` is the time of the frame on the monotonic clock in nanoseconds. `rgba` gives the frame as a `draw.Image`.

The sensor of a camera has its own top side. `orientation` gives the clockwise turn, in degrees, that shows a frame upright on a phone in its usual position. It is 0, 90, 180 or 270.

`lens` tells what the lens and the sensor of a camera can do, and an open camera has the same facts in its field `lens`. `torch` turns the light of the camera on and off. `zoom` makes each frame show a smaller part of what the sensor sees: the frames keep their size. `focus` makes a point of the frames sharp, and the lens then stays at that distance. `refocus` gives the focus back to the camera, which then keeps the picture sharp while the scene changes.

`stop` closes the camera. An open camera uses power, and other apps cannot use it. So stop the camera at each Pause, and start it again at the Resume.

The app needs the permission `CAMERA`. Declare it with `-apk-permission CAMERA` or in the `[android]` table. `allowed` tells whether the app has it, and `ask` shows its dialog.

## Contracts

Call each function on the loop thread, with the context that `launch.start` gave the loop. `start` gives None when the app does not have the permission, or when the phone has no camera that looks in the direction `facing`. A size that `sizes` does not give can give no frames. `torch`, `zoom`, `focus` and `refocus` need a camera that `start` gave, and each gives false when the camera cannot do it or refuses it.

The callbacks of the camera run on threads of the camera. While the loop thread runs Fern code, each callback waits for the lock of the library.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<frames>>

<<the camera>>

<<the controls>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the frames of a camera of the phone.
import "core/cmp";
import "std/android";
import "std/android/draw";
```

### `C functions`

```fern
<<C functions>>=
@import("libcamera2ndk.so", "ACameraManager_create")
function c_manager_create(): usize;

@import("libcamera2ndk.so", "ACameraManager_delete")
function c_manager_delete(manager: usize): ();

@import("libcamera2ndk.so", "ACameraManager_getCameraIdList")
function c_id_list(manager: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACameraManager_deleteCameraIdList")
function c_id_list_delete(list: usize): ();

@import("libcamera2ndk.so", "ACameraManager_getCameraCharacteristics")
function c_characteristics(manager: usize, id: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACameraMetadata_getConstEntry")
function c_entry(meta: usize, tag: u32, out: usize): i32;

@import("libcamera2ndk.so", "ACameraMetadata_free")
function c_metadata_free(meta: usize): ();

@import("libcamera2ndk.so", "ACameraManager_openCamera")
function c_open(manager: usize, id: usize, callbacks: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACameraDevice_close")
function c_device_close(device: usize): i32;

@import("libcamera2ndk.so", "ACameraDevice_createCaptureRequest")
function c_request_create(device: usize, template: i32, out: usize): i32;

@import("libcamera2ndk.so", "ACaptureRequest_free")
function c_request_free(request: usize): ();

@import("libcamera2ndk.so", "ACameraOutputTarget_create")
function c_target_create(window: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACameraOutputTarget_free")
function c_target_free(target: usize): ();

@import("libcamera2ndk.so", "ACaptureRequest_addTarget")
function c_request_add_target(request: usize, target: usize): i32;

@import("libcamera2ndk.so", "ACaptureSessionOutputContainer_create")
function c_container_create(out: usize): i32;

@import("libcamera2ndk.so", "ACaptureSessionOutputContainer_free")
function c_container_free(container: usize): ();

@import("libcamera2ndk.so", "ACaptureSessionOutput_create")
function c_output_create(window: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACaptureSessionOutput_free")
function c_output_free(output: usize): ();

@import("libcamera2ndk.so", "ACaptureSessionOutputContainer_add")
function c_container_add(container: usize, output: usize): i32;

@import("libcamera2ndk.so", "ACameraDevice_createCaptureSession")
function c_session_create(device: usize, container: usize, callbacks: usize, out: usize): i32;

@import("libcamera2ndk.so", "ACameraCaptureSession_setRepeatingRequest")
function c_repeat(session: usize, callbacks: usize, count: i32, requests: usize, sequence: usize): i32;

@import("libcamera2ndk.so", "ACameraCaptureSession_capture")
function c_capture(session: usize, callbacks: usize, count: i32, requests: usize, sequence: usize): i32;

@import("libcamera2ndk.so", "ACaptureRequest_setEntry_u8")
function c_set_u8(request: usize, tag: u32, count: u32, data: usize): i32;

@import("libcamera2ndk.so", "ACaptureRequest_setEntry_i32")
function c_set_i32(request: usize, tag: u32, count: u32, data: usize): i32;

@import("libcamera2ndk.so", "ACaptureRequest_getConstEntry")
function c_request_entry(request: usize, tag: u32, out: usize): i32;

@import("libcamera2ndk.so", "ACameraCaptureSession_stopRepeating")
function c_stop_repeating(session: usize): i32;

@import("libcamera2ndk.so", "ACameraCaptureSession_close")
function c_session_close(session: usize): ();

@import("libmediandk.so", "AImageReader_new")
function c_reader_new(width: i32, height: i32, format: i32, images: i32, out: usize): i32;

@import("libmediandk.so", "AImageReader_delete")
function c_reader_delete(reader: usize): ();

@import("libmediandk.so", "AImageReader_getWindow")
function c_reader_window(reader: usize, out: usize): i32;

@import("libmediandk.so", "AImageReader_setImageListener")
function c_reader_listen(reader: usize, listener: usize): i32;

@import("libmediandk.so", "AImageReader_acquireLatestImage")
function c_latest_image(reader: usize, out: usize): i32;

@import("libmediandk.so", "AImage_delete")
function c_image_delete(image: usize): ();

@import("libmediandk.so", "AImage_getTimestamp")
function c_image_time(image: usize, out: usize): i32;

@import("libmediandk.so", "AImage_getPlaneRowStride")
function c_row_stride(image: usize, plane: i32, out: usize): i32;

@import("libmediandk.so", "AImage_getPlanePixelStride")
function c_pixel_stride(image: usize, plane: i32, out: usize): i32;

@import("libmediandk.so", "AImage_getPlaneData")
function c_plane_data(image: usize, plane: i32, out: usize, length: usize): i32;

@import("libandroid.so", "ALooper_forThread")
function c_looper_for_thread(): usize;

@import("libandroid.so", "ALooper_addFd")
function c_looper_add_fd(looper: usize, fd: i32, ident: i32, events: i32, callback: usize, data: usize): i32;

@import("libandroid.so", "ALooper_removeFd")
function c_looper_remove_fd(looper: usize, fd: i32): i32;

@import("libc.so", "pipe2")
function c_pipe2(fds: usize, flags: i32): i32;

@import("libc.so", "read")
function c_read(fd: i32, buf: usize, n: usize): i64;

@import("libc.so", "close")
function c_close(fd: i32): i32;

@import("libc.so", "write")
function c_write(fd: i32, buf: usize, n: usize): i64;
```

### `frames`

The callbacks get the address of a block of 8 bytes: the write end of the pipe, then the byte to write.

```fern
<<frames>>=
// The direction that a camera looks in. `External` is a camera that is not
// a part of the phone.
@derive(cmp.Eq)
pub enum Facing { Front, Back, External }

// The ACAMERA_LENS_FACING_ value of `f`.
function facing_code(f: Facing): i32 {
  match f {
    Front => 0,
    Back => 1,
    External => 2,
  }
}

pub struct Frame { width: i32, height: i32, ns: i64, y: u8[], u: u8[], v: u8[] }

// What the lens and the sensor of a camera can do. `torch` tells whether
// the camera has a light. `focus` tells whether it can make a point sharp,
// and `steady` whether it can keep the picture sharp with no request.
// `zoom` is the largest zoom, and 1.0 is no zoom. `width` and `height` are
// the size of the sensor in pixels.
pub struct Lens { torch: bool, focus: bool, steady: bool, zoom: f64, width: i32, height: i32 }

pub opaque struct Camera { manager: usize, device: usize, reader: usize, container: usize, output: usize, target: usize, request: usize, session: usize, pipe: i32, block: usize, width: i32, height: i32, lens: Lens }

// A `Camera` from its parts. The caller makes sure that each address is an
// object of the camera library that is live, or 0, and that `block` is a
// block of this module, or 0.
pub unsafe function camera_from_raw(manager: usize, device: usize, reader: usize, container: usize, output: usize, target: usize, request: usize, session: usize, pipe: i32, block: usize, width: i32, height: i32, lens: Lens): Camera {
  Camera { manager: manager, device: device, reader: reader, container: container, output: output, target: target, request: request, session: session, pipe: pipe, block: block, width: width, height: height, lens: lens }
}

// What the lens of the camera can do.
pub function (c: Camera) lens(): Lens {
  c.lens
}

const PERMISSION: string = "android.permission.CAMERA";

const LENS_FACING: u32 = 524293u32;

const STREAM_CONFIGURATIONS: u32 = 851978u32;

const SENSOR_ORIENTATION: u32 = 917518u32;

const FLASH_AVAILABLE: u32 = 327680u32;

const MAX_DIGITAL_ZOOM: u32 = 851972u32;

const ACTIVE_ARRAY_SIZE: u32 = 983040u32;

const AF_AVAILABLE_MODES: u32 = 65559u32;

// The numbers of the regions that the camera takes for the exposure, for
// the white balance and for the focus.
const MAX_REGIONS: u32 = 65564u32;

const FLASH_MODE: u32 = 262146u32;

const CROP_REGION: u32 = 851968u32;

const AF_MODE: u32 = 65543u32;

const AF_REGIONS: u32 = 65544u32;

const AF_TRIGGER: u32 = 65545u32;

const FLASH_TORCH: u8 = 2u8;

const AF_AUTO: u8 = 1u8;

const AF_CONTINUOUS_PICTURE: u8 = 4u8;

const TRIGGER_IDLE: u8 = 0u8;

const TRIGGER_START: u8 = 1u8;

const TRIGGER_CANCEL: u8 = 2u8;

// The largest weight of a region.
const WEIGHT: i32 = 1000;

const YUV_420_888: i32 = 35;

const TEMPLATE_PREVIEW: i32 = 1;

// O_NONBLOCK | O_CLOEXEC
const PIPE_FLAGS: i32 = 526336;

const BLOCK: i32 = 8;

// The reader holds this many frames: one that the app reads, and one that
// the camera writes.
const IMAGES: i32 = 2;

@callback("frame_ready")
function frame_ready_entry(): usize;

@callback("camera_quiet")
function camera_quiet_entry(): usize;

@callback("camera_failed")
function camera_failed_entry(): usize;

// The onImageAvailable of the reader. It writes one byte to the pipe, so the
// loop wakes.
function frame_ready(block: usize, reader: usize): () {
  unsafe {
    let wrote: i64 = c_write(__load_i32(block), block + 4 as usize, 1 as usize);
  }
}

// onDisconnected of the device, and onClosed, onReady and onActive of the
// session.
function camera_quiet(block: usize, object: usize): () {}

// onError of the device. The camera then gives no more frames.
function camera_failed(block: usize, device: usize, error: i32): () {}

// The newest frame of `c`, when `e` is the Ready event of the camera.
pub function event(c: Camera, e: android.Event): Option[Frame] {
  if let android.Ready(ident) = e {
    if ident == android.IDENT_CAMERA {
      return newest(c);
    }
  }
  None
}

// The newest frame of `c`, or None when `c` has no frame that the app did
// not read.
pub function newest(c: Camera): Option[Frame] {
  drain(c.pipe);
  latest(c)
}

function drain(fd: i32): () {
  unsafe {
    let buf: usize = __alloc(64);
    while c_read(fd, buf, 64 as usize) > 0i64 {}
    __free(buf, 64);
  }
}

function latest(c: Camera): Option[Frame] {
  unsafe {
    let slot: usize = __alloc(8);
    __store_ptr(slot, 0 as usize);
    let got: i32 = c_latest_image(c.reader, slot);
    let image: usize = __load_ptr(slot);
    if got != 0 || image == 0 as usize {
      __free(slot, 8);
      return None;
    }
    let timed: i32 = c_image_time(image, slot);
    let ns: i64 = __load_i64(slot);
    __free(slot, 8);
    let f = Frame {
      width: c.width,
      height: c.height,
      ns: ns,
      y: plane(image, 0, c.width, c.height),
      u: plane(image, 1, c.width / 2, c.height / 2),
      v: plane(image, 2, c.width / 2, c.height / 2),
    };
    c_image_delete(image);
    return Some(f);
  }
}

// The bytes of plane `index` of `image`, `w` by `h` of them, with no gaps.
// It is empty when the plane does not have them all.
function plane(image: usize, index: i32, w: i32, h: i32): u8[] {
  unsafe {
    let slots: usize = __alloc(16);
    let rows: i32 = c_row_stride(image, index, slots);
    let row_stride: i32 = __load_i32(slots);
    let pixels: i32 = c_pixel_stride(image, index, slots);
    let pixel_stride: i32 = __load_i32(slots);
    let got: i32 = c_plane_data(image, index, slots, slots + 8 as usize);
    let data: usize = __load_ptr(slots);
    let length: i32 = __load_i32(slots + 8 as usize);
    __free(slots, 16);
    if rows != 0 || pixels != 0 || got != 0 || data == 0 as usize || w <= 0 || h <= 0 {
      return [];
    }
    if (h - 1) * row_stride + (w - 1) * pixel_stride >= length {
      return [];
    }
    let out = __alloc_u8(w * h);
    for row in 0..h {
      let from = data + (row * row_stride) as usize;
      if pixel_stride == 1 {
        __memcpy(__bytes_data(out[row * w:(row + 1) * w]), from, w);
      } else {
        for col in 0..w {
          out = out.with(row * w + col, __load_u8(from + (col * pixel_stride) as usize) as u8);
        }
      }
    }
    return out;
  }
}

function clamped(v: i32): u8 {
  v.max(0).min(255) as u8
}

// The frame as red, green, blue and alpha, with the colours of BT.601.
pub function (f: Frame) rgba(): draw.Image {
  let cw = f.width / 2;
  if f.y.len() < f.width * f.height || f.u.len() < cw * (f.height / 2) || f.v.len() < cw * (f.height / 2) {
    return draw.Image { width: 0, height: 0, pixels: [] };
  }
  let px: u8[] = [];
  for row in 0..f.height {
    for col in 0..f.width {
      let c = (f.y[row * f.width + col] as i32 - 16) * 298;
      let at = row / 2 * cw + col / 2;
      let d = f.u[at] as i32 - 128;
      let e = f.v[at] as i32 - 128;
      px = px.append(clamped(c + 409 * e + 128 >> 8));
      px = px.append(clamped(c - 100 * d - 208 * e + 128 >> 8));
      px = px.append(clamped(c + 516 * d + 128 >> 8));
      px = px.append(255u8);
    }
  }
  draw.Image { width: f.width, height: f.height, pixels: px }
}
```

### `the camera`

```fern
<<the camera>>=
pub function allowed(ctx: android.App): bool {
  android.has_permission(ctx, PERMISSION)
}

// Shows the dialog of the permission. The answer comes with the next Resume.
pub function ask(ctx: android.App): () {
  if !allowed(ctx) {
    android.request_permissions(ctx, [PERMISSION]);
  }
}

// An empty slot for a pointer that a C function writes.
function slot(): usize {
  unsafe {
    let s: usize = __alloc(8);
    __store_ptr(s, 0 as usize);
    return s;
  }
}

// The pointer in `s`, which it frees.
function taken(s: usize): usize {
  unsafe {
    let p: usize = __load_ptr(s);
    __free(s, 8);
    return p;
  }
}

// The facts of the camera `id`, or 0 when the camera gives none. Free them
// with `c_metadata_free`.
function facts(manager: usize, id: usize): usize {
  unsafe {
    let s = slot();
    let status: i32 = c_characteristics(manager, id, s);
    let meta = taken(s);
    return if status == 0 { meta } else { 0 as usize };
  }
}

// The number of the values of the entry `tag` of `meta`, and their address
// in `meta`. The number is 0 when `meta` does not have the entry.
function entry_of(meta: usize, tag: u32): (i32, usize) {
  unsafe {
    let entry: usize = __alloc(24);
    let found = (0, 0 as usize);
    if c_entry(meta, tag, entry) == 0 {
      found = (__load_i32(entry + 8 as usize), __load_ptr(entry + 16 as usize));
    }
    __free(entry, 24);
    return found;
  }
}

// The clockwise turn in degrees that shows a frame of the camera `id`
// upright, or 0.
function turn_of(manager: usize, id: usize): i32 {
  unsafe {
    let meta = facts(manager, id);
    if meta == 0 as usize {
      return 0;
    }
    let (n, at) = entry_of(meta, SENSOR_ORIENTATION);
    let turn = if n > 0 { __load_i32(at) } else { 0 };
    c_metadata_free(meta);
    return (turn % 360 + 360) % 360;
  }
}

// The ACAMERA_LENS_FACING_ value of the camera `id`, or -1.
function facing_of(manager: usize, id: usize): i32 {
  unsafe {
    let meta = facts(manager, id);
    if meta == 0 as usize {
      return -1;
    }
    let (n, at) = entry_of(meta, LENS_FACING);
    let facing = if n > 0 { __load_u8(at) as i32 } else { -1 };
    c_metadata_free(meta);
    return facing;
  }
}

// The sizes of the YUV frames of the camera `id`, as pairs of width and
// height.
function sizes_of(manager: usize, id: usize): i32[] {
  let out: i32[] = [];
  unsafe {
    let meta = facts(manager, id);
    if meta == 0 as usize {
      return out;
    }
    let (n, data) = entry_of(meta, STREAM_CONFIGURATIONS);
    let i = 0;
    while i + 3 < n {
      let at = data + (i * 4) as usize;
      if __load_i32(at) == YUV_420_888 && __load_i32(at + 12 as usize) == 0 {
        out = out.append(__load_i32(at + 4 as usize)).append(__load_i32(at + 8 as usize));
      }
      i += 4;
    }
    c_metadata_free(meta);
  }
  out
}

function no_lens(): Lens {
  Lens { torch: false, focus: false, steady: false, zoom: 1.0, width: 0, height: 0 }
}

// True when the entry `tag` of `meta` has the byte `want`.
function has_byte(meta: usize, tag: u32, want: u8): bool {
  unsafe {
    let (n, at) = entry_of(meta, tag);
    for i in 0..n {
      if __load_u8(at + i as usize) == want {
        return true;
      }
    }
  }
  false
}

// True when the camera of `meta` takes a region for the focus.
function takes_region(meta: usize): bool {
  unsafe {
    let (n, at) = entry_of(meta, MAX_REGIONS);
    return n > 2 && __load_i32(at + 8 as usize) > 0;
  }
}

// The largest zoom of the camera of `meta`, which is 1.0 or more.
function zoom_of(meta: usize): f64 {
  unsafe {
    let (n, at) = entry_of(meta, MAX_DIGITAL_ZOOM);
    return if n > 0 { (f32_from_bits(__load_i32(at)) as f64).max(1.0) } else { 1.0 };
  }
}

// What the lens and the sensor of the camera `id` can do. A camera that
// does not give the size of its sensor has no zoom and no focus on a point.
function lens_of(manager: usize, id: usize): Lens {
  unsafe {
    let meta = facts(manager, id);
    if meta == 0 as usize {
      return no_lens();
    }
    let torch = has_byte(meta, FLASH_AVAILABLE, 1u8);
    let (n, at) = entry_of(meta, ACTIVE_ARRAY_SIZE);
    let lens = Lens { ...no_lens(), torch: torch };
    if n > 3 {
      let pointed = has_byte(meta, AF_AVAILABLE_MODES, AF_AUTO) && takes_region(meta);
      lens = Lens { torch: torch, focus: pointed, steady: has_byte(meta, AF_AVAILABLE_MODES, AF_CONTINUOUS_PICTURE), zoom: zoom_of(meta), width: __load_i32(at + 8 as usize), height: __load_i32(at + 12 as usize) };
    }
    c_metadata_free(meta);
    return lens;
  }
}

// The ID of the first camera of `manager` that looks in the direction
// `facing`, in the list `list`, or 0.
function find(manager: usize, list: usize, facing: Facing): usize {
  unsafe {
    let n: i32 = __load_i32(list);
    let ids: usize = __load_ptr(list + 8 as usize);
    let wanted = facing_code(facing);
    for i in 0..n {
      let id: usize = __load_ptr(ids + (i * 8) as usize);
      if facing_of(manager, id) == wanted {
        return id;
      }
    }
  }
  0 as usize
}

// What `read` gives for the manager and the ID of the first camera that
// looks in the direction `facing`. It is `none` when the phone has no such
// camera.
function of_camera[T](facing: Facing, none: T, read: (usize, usize) => T): T {
  let out = none;
  unsafe {
    let manager: usize = c_manager_create();
    let s = slot();
    if c_id_list(manager, s) == 0 {
      let list = taken(s);
      let id = find(manager, list, facing);
      if id != 0 as usize {
        out = read(manager, id);
      }
      c_id_list_delete(list);
    } else {
      let none = taken(s);
    }
    c_manager_delete(manager);
  }
  out
}

// The sizes of the YUV frames of the first camera that looks in the
// direction `facing`, as pairs of width and height. It is empty when the
// phone has no such camera.
pub function sizes(facing: Facing): (i32, i32)[] {
  let none: i32[] = [];
  let flat = of_camera(facing, none, (manager: usize, id: usize): i32[] => sizes_of(manager, id));
  let out: (i32, i32)[] = [];
  let i = 0;
  while i + 1 < flat.len() {
    out = out.append((flat[i], flat[i + 1]));
    i += 2;
  }
  out
}

// The clockwise turn in degrees that shows a frame of the first camera that
// looks in the direction `facing` upright, on a phone in its usual
// position. It is 0 when the phone has no such camera.
pub function orientation(facing: Facing): i32 {
  of_camera(facing, 0, (manager: usize, id: usize): i32 => turn_of(manager, id))
}

// What the lens and the sensor of the first camera that looks in the
// direction `facing` can do. A phone with no such camera gives a lens with
// no torch, no focus and no zoom.
pub function lens(facing: Facing): Lens {
  of_camera(facing, no_lens(), (manager: usize, id: usize): Lens => lens_of(manager, id))
}

pub function has(facing: Facing): bool {
  sizes(facing).len() > 0
}

// The block for the callbacks, and the callback structs of the reader, the
// device and the session after it: 8 + 16 + 24 + 32 bytes.
const CALLBACKS: i32 = 80;

function callbacks(block: usize): () {
  unsafe {
    let reader = block + BLOCK as usize;
    __store_ptr(reader, block);
    __store_ptr(reader + 8 as usize, frame_ready_entry());
    let device = reader + 16 as usize;
    __store_ptr(device, block);
    __store_ptr(device + 8 as usize, camera_quiet_entry());
    __store_ptr(device + 16 as usize, camera_failed_entry());
    let session = device + 24 as usize;
    __store_ptr(session, block);
    __store_ptr(session + 8 as usize, camera_quiet_entry());
    __store_ptr(session + 16 as usize, camera_quiet_entry());
    __store_ptr(session + 24 as usize, camera_quiet_entry());
  }
}

pub function start(ctx: android.App, facing: Facing, width: i32, height: i32): Option[Camera] {
  if !allowed(ctx) {
    return None;
  }
  unsafe {
    let manager: usize = c_manager_create();
    let s = slot();
    if c_id_list(manager, s) != 0 {
      let none = taken(s);
      c_manager_delete(manager);
      return None;
    }
    let list = taken(s);
    let id = find(manager, list, facing);
    if id == 0 as usize {
      c_id_list_delete(list);
      c_manager_delete(manager);
      return None;
    }
    let lens = lens_of(manager, id);
    let block: usize = __alloc(CALLBACKS);
    let fds: usize = __alloc(8);
    if c_pipe2(fds, PIPE_FLAGS) != 0 {
      __free(fds, 8);
      __free(block, CALLBACKS);
      c_id_list_delete(list);
      c_manager_delete(manager);
      return None;
    }
    let pipe: i32 = __load_i32(fds);
    __store_i32(block, __load_i32(fds + 4 as usize));
    __store_u8(block + 4 as usize, 1);
    __free(fds, 8);
    callbacks(block);
    let device_slot = slot();
    let opened: i32 = c_open(manager, id, block + (BLOCK + 16) as usize, device_slot);
    c_id_list_delete(list);
    let device = taken(device_slot);
    let c = Camera { manager: manager, device: device, reader: 0 as usize, container: 0 as usize, output: 0 as usize, target: 0 as usize, request: 0 as usize, session: 0 as usize, pipe: pipe, block: block, width: width, height: height, lens: lens };
    if opened != 0 || device == 0 as usize {
      stop(c);
      return None;
    }
    return streamed(c);
  }
}

// Gives the request of `c` to its session: for each frame from now when
// `each` is true, and for one frame when it is false. A change of the
// request has an effect only after this.
function given(c: Camera, each: bool): bool {
  unsafe {
    let requests: usize = __alloc(8);
    __store_ptr(requests, c.request);
    let status: i32 = if each { c_repeat(c.session, 0 as usize, 1, requests, 0 as usize) } else { c_capture(c.session, 0 as usize, 1, requests, 0 as usize) };
    __free(requests, 8);
    return status == 0;
  }
}

// `c` with its reader, its session and its repeating request, or None when
// the camera refuses one of them.
function streamed(c: Camera): Option[Camera] {
  unsafe {
    let s = slot();
    let made: i32 = c_reader_new(c.width, c.height, YUV_420_888, IMAGES, s);
    let r = Camera { ...c, reader: taken(s) };
    if made != 0 || r.reader == 0 as usize {
      stop(r);
      return None;
    }
    let listened: i32 = c_reader_listen(r.reader, r.block + BLOCK as usize);
    let ws = slot();
    let windowed: i32 = c_reader_window(r.reader, ws);
    let window = taken(ws);
    let cs = slot();
    let contained: i32 = c_container_create(cs);
    let os = slot();
    let output_made: i32 = c_output_create(window, os);
    let ts = slot();
    let target_made: i32 = c_target_create(window, ts);
    let qs = slot();
    let request_made: i32 = c_request_create(r.device, TEMPLATE_PREVIEW, qs);
    let o = Camera { ...r, container: taken(cs), output: taken(os), target: taken(ts), request: taken(qs) };
    if listened != 0 || windowed != 0 || contained != 0 || output_made != 0 || target_made != 0 || request_made != 0 {
      stop(o);
      return None;
    }
    let added: i32 = c_container_add(o.container, o.output);
    let targeted: i32 = c_request_add_target(o.request, o.target);
    let ss = slot();
    let sessioned: i32 = c_session_create(o.device, o.container, o.block + (BLOCK + 40) as usize, ss);
    let out = Camera { ...o, session: taken(ss) };
    if added != 0 || targeted != 0 || sessioned != 0 {
      stop(out);
      return None;
    }
    let repeating = given(out, true);
    let added_fd: i32 = c_looper_add_fd(c_looper_for_thread(), out.pipe, android.IDENT_CAMERA, 1, 0 as usize, 0 as usize);
    if !repeating || added_fd != 1 {
      stop(out);
      return None;
    }
    return Some(out);
  }
}

// Closes the camera of `c` and frees each part of it.
pub function stop(c: Camera): () {
  unsafe {
    if c.session != 0 as usize {
      let stopped: i32 = c_stop_repeating(c.session);
      c_session_close(c.session);
    }
    if c.request != 0 as usize {
      c_request_free(c.request);
    }
    if c.target != 0 as usize {
      c_target_free(c.target);
    }
    if c.output != 0 as usize {
      c_output_free(c.output);
    }
    if c.container != 0 as usize {
      c_container_free(c.container);
    }
    if c.device != 0 as usize {
      let closed: i32 = c_device_close(c.device);
    }
    if c.reader != 0 as usize {
      c_reader_delete(c.reader);
    }
    c_manager_delete(c.manager);
    let removed: i32 = c_looper_remove_fd(c_looper_for_thread(), c.pipe);
    let a: i32 = c_close(c.pipe);
    let b: i32 = c_close(__load_i32(c.block));
    __free(c.block, CALLBACKS);
  }
}
```

### `the controls`

The request of a camera holds its settings. A control changes one setting of the request and gives the request to the session again.

The zoom is a crop of the sensor. The crop has the shape of the sensor and stays around its middle. A frame has its own shape, so it shows all the width or all the height of the crop.

The camera takes the place of the focus as a region of the sensor. `focus` puts a square around the point, with a side of 1/8 of the smaller side of the part that a frame shows. The trigger of the focus goes with one frame only: a trigger on each frame starts the lens again and again.

```fern
<<the controls>>=
// Sets the entry `tag` of the request of `c` to one byte.
function set_byte(c: Camera, tag: u32, value: u8): bool {
  unsafe {
    let at: usize = __alloc(8);
    __store_u8(at, value as i32);
    let status: i32 = c_set_u8(c.request, tag, 1u32, at);
    __free(at, 8);
    return status == 0;
  }
}

// Sets the entry `tag` of the request of `c` to `values`.
function set_numbers(c: Camera, tag: u32, values: [i32]): bool {
  unsafe {
    let n = values.len();
    let at: usize = __alloc(n * 4);
    for i in 0..n {
      __store_i32(at + (i * 4) as usize, values[i]);
    }
    let status: i32 = c_set_i32(c.request, tag, n as u32, at);
    __free(at, n * 4);
    return status == 0;
  }
}

// Turns the light of `c` on or off.
pub function torch(c: Camera, on: bool): bool {
  if !c.lens.torch {
    return false;
  }
  set_byte(c, FLASH_MODE, if on { FLASH_TORCH } else { 0u8 }) && given(c, true)
}

// The part of the sensor of `l` that the zoom `ratio` shows: its left
// side, its top, its width and its height.
function crop_of(l: Lens, ratio: f64): i32[] {
  let z = ratio.max(1.0).min(l.zoom);
  let w = (l.width as f64 / z) as i32;
  let h = (l.height as f64 / z) as i32;
  [(l.width - w) / 2, (l.height - h) / 2, w, h]
}

// Sets the zoom of `c`. With 1.0 a frame shows all that the camera sees.
// With 2.0 it shows half of the width and half of the height, around the
// middle. A ratio outside 1.0 to `c.lens.zoom` becomes the nearest of the
// two.
pub function zoom(c: Camera, ratio: f64): bool {
  if c.lens.zoom <= 1.0 {
    return false;
  }
  set_numbers(c, CROP_REGION, crop_of(c.lens, ratio)) && given(c, true)
}

// The crop of the sensor in the request of `c`. It is all the sensor when
// the request has no crop.
function crop_now(c: Camera): i32[] {
  let crop = [0, 0, c.lens.width, c.lens.height];
  unsafe {
    let entry: usize = __alloc(24);
    if c_request_entry(c.request, CROP_REGION, entry) == 0 && __load_i32(entry + 8 as usize) > 3 {
      let at: usize = __load_ptr(entry + 16 as usize);
      let set = [__load_i32(at), __load_i32(at + 4 as usize), __load_i32(at + 8 as usize), __load_i32(at + 12 as usize)];
      if set[2] > 0 && set[3] > 0 {
        crop = set;
      }
    }
    __free(entry, 24);
  }
  crop
}

// The region of the sensor around the point (x, y) of a frame of `fw` by
// `fh` pixels, when the crop of the sensor is `crop`: its left side, its
// top, its right side, its bottom and its weight.
function region_of(crop: [i32], fw: i32, fh: i32, x: f64, y: f64): i32[] {
  let scale = (crop[2] as f64 / (fw as f64)).min(crop[3] as f64 / (fh as f64));
  let w = fw as f64 * scale;
  let h = fh as f64 * scale;
  let left = crop[0] as f64 + (crop[2] as f64 - w) / 2.0;
  let top = crop[1] as f64 + (crop[3] as f64 - h) / 2.0;
  let cx = left + x.max(0.0).min(1.0) * w;
  let cy = top + y.max(0.0).min(1.0) * h;
  let half = w.min(h) / 16.0;
  [(cx - half).max(left) as i32, (cy - half).max(top) as i32, (cx + half).min(left + w) as i32, (cy + half).min(top + h) as i32, WEIGHT]
}

// Makes the point (x, y) of the frames of `c` sharp. (0.0, 0.0) is the
// first corner of a frame, and (1.0, 1.0) is the opposite corner. The lens
// then stays at that distance until the next `focus` or `refocus`.
pub function focus(c: Camera, x: f64, y: f64): bool {
  if !c.lens.focus {
    return false;
  }
  let region = region_of(crop_now(c), c.width, c.height, x, y);
  let ready = set_byte(c, AF_MODE, AF_AUTO) && set_numbers(c, AF_REGIONS, region) && set_byte(c, AF_TRIGGER, TRIGGER_IDLE) && given(c, true);
  let started = ready && set_byte(c, AF_TRIGGER, TRIGGER_START) && given(c, false);
  let idle = set_byte(c, AF_TRIGGER, TRIGGER_IDLE);
  started && idle
}

// Gives the focus back to the camera. A camera that is steady then keeps
// the picture sharp while the scene changes.
pub function refocus(c: Camera): bool {
  if !c.lens.focus {
    return false;
  }
  let cancelled = set_byte(c, AF_TRIGGER, TRIGGER_CANCEL) && given(c, false);
  let idle = set_byte(c, AF_TRIGGER, TRIGGER_IDLE);
  let mode = if c.lens.steady { AF_CONTINUOUS_PICTURE } else { AF_AUTO };
  cancelled && idle && set_byte(c, AF_MODE, mode) && set_numbers(c, AF_REGIONS, [0, 0, 0, 0, 0]) && given(c, true)
}
```
