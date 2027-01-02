# Android audio streams

This module captures and plays 16-bit audio through AAudio: speech and sounds in mono, and music in mono or stereo.

## Model

A `Stream` is one AAudio stream: a capture stream from the microphone, or a playback stream to the loudspeaker.

A capture stream uses the voice-communication input preset. This preset turns on the noise suppressor and the gain control of the device. A playback stream from `playback` carries speech with the media usage, so it plays on the loudspeaker at the media volume.

`playback_for` gives a stream with another usage: `Alarm` plays at the alarm volume, also when the phone is silent, and `Notification` at the notification volume. These two streams carry sounds, not speech. The voice-communication usage plays on the earpiece. The earpiece is too quiet when the phone is not at the ear.

Each stream uses the full capacity of its buffer and not the low-latency mode. In the low-latency mode, a buffer can hold less than 10 ms. Then one frame of speech does not fit in it.

`read` and `write` block for at most their timeout. A sample is an `i32` from -32768 to 32767. `write` gives the number of samples that it wrote. When the buffer is full before the timeout, that number is less than the length, and the caller must write the other samples later.

The module needs API level 28, for the usage, the content type and the input preset. A capture stream needs the RECORD_AUDIO permission.

`music` gives a `Music` stream: a playback stream with the music content type and one or two channels. The samples of a stereo frame are one after the other, left then right. `pause` stops the sound and keeps the samples that the stream holds. `flush` drops them, so a player that moves to another time in a track does not play the old samples.

`buffered` gives a `Buffered` stream: a music stream that does not take its samples from the thread of the app. It has a ring of one second of sound in memory. `write` puts samples in the ring and does not wait. The audio thread of the device takes them from the ring through the data callback of AAudio, `music_data`. So a frame of the app that takes half a second does not stop the sound.

The device keeps only a twentieth of a second of the sound in its own buffer. So the sound stops at once on `pause`, and `queued` is near the frames of the ring.

A `Music` stream suits a player that keeps its sound in time with a picture, because its buffer is short. A `Buffered` stream suits a music player.

`driven` gives a `Driven` stream: a playback stream that takes its samples from a function of the app. The audio thread of the device calls the function for each part of its buffer, which is some milliseconds of sound. The stream asks the device for its low-latency mode and for `f32` samples, and it keeps a buffer of two bursts. A synthesizer uses it: a note sounds some milliseconds after the key goes down.

The function of the app is `@norc`, and the app gets the address of its C entry from `@callback`:

```fern
@callback("render")
function render_entry(): usize;

@norc
function render(stream: usize, user: usize, data: usize, frames: i32): i32 {
  // Write frames * channels samples of type f32 at `data`.
  return audio.CONTINUE;
}
```

`user` is the word that the app gave to `driven`, for the address of the state of the app in raw memory. The function gives `CONTINUE`, or `STOP` when the device must call it no more. The device calls it on its audio thread while the thread of the app runs, so the two share only raw memory, through the atomics.

The callback is a `@norc` function: it touches no heap and takes no lock, so it runs while the thread of the app runs Fern code. It shares the ring with that thread through the atomics. Only the app moves the write position, and only the callback moves the read position. `flush` sets a mark that the callback moves the read position to, so the callback skips the samples that the ring holds.

The ring keeps the last samples that the device played: `recent` gives them, for a picture of the sound that plays now. After a flush, `recent` gives only the samples that the device played after it. `queued` gives the frames that the device did not play yet. Thus a player can show the time of the sound that plays now.

The callback also counts its calls and keeps the largest number of frames that one call asked for. At each call it reads `CLOCK_MONOTONIC` and keeps the largest time between two calls. `callbacks` gives the three values. Before the second call, the largest time is -1.

## Contracts

`Buffered.write_f32` converts normalized float PCM directly into the playback ring.
It clips to signed 16-bit PCM and rounds ties away from zero, as `std/audio/pcm.quantize` does.
It returns the number of accepted samples and accepts only complete channel frames.
Only the accepted prefix needs finite samples. A non-finite sample in this prefix returns `Sample` without publication.
The method creates no intermediate PCM array. Effects and resampling remain with the caller.

A stream whose `raw` is 0 did not open. Close each other stream once.

The device of a stream changes when the person connects or removes a
headset, or a Bluetooth device. Android then does one of two things. It
moves the stream to the new device: the stream plays on, `device_id` gives
the new device, and the app does nothing. Or it disconnects the stream: a
disconnected stream plays and captures no more. `disconnected` of `Stream`,
`Music` and `Buffered` reads that state. It does not block, and a loop can
call it at each step.

On a OnePlus Open with Android API 37, Android moved a `Buffered` stream to
Bluetooth earphones and back with no disconnect (2026-12-16). No run on a
phone that disconnects a stream is on record.

For a `Stream` or a `Music` stream, close it and open a new stream. The new
stream uses the device that Android routes the sound to now.
`Buffered.reopen` does the two steps and keeps the ring. The frame positions
of `timestamp` and the count of `xrun_count` start again at zero. If the
new device gives another `rate`, the samples in the ring are at the old
rate: flush them, and write samples at the new rate.

`timestamp` returns a frame position and its `CLOCK_MONOTONIC` time in nanoseconds.
Frame zero is the first frame played or captured by the stream.
The stream's actual sample rate supplies the units for later frame-to-media-time conversion.
`Stream`, `Music` and `Buffered` supply `timestamp`. Its position counts frames, without a multiplier for the channel count.
The query does not start, stop, read, or write the stream.

The platform supplies timestamps only while the stream is started, after an initial delay.
An unavailable timestamp or invalid platform result returns `None`.
Retry after an asynchronous start. Keep the stream open throughout the call.
This query allocates memory. Call it outside a real-time audio callback.

The video controller can use this anchor through `std/android/video/player.synchronize_audio`.
The app supplies the matching media and frame origin and controls both streams.
The timestamp query does not assign media timestamps or measure acoustic lip-sync error.

On a live stream, `xrun_count` reads AAudio's cumulative count of output
underruns or input overruns. Zero is a valid reading. A missing stream or a
platform error returns `None`. Read successive counts on the same open stream
to measure the change during playback.

`stream_format` reads the channel count and the AAudio sample format that the
platform gave to an open stream. `Stream`, `Music` and `Buffered` supply it.
A missing stream or an invalid platform result returns `None`.

On a started stream, `device_id` reads the routed Android audio device ID.
`Stream`, `Music` and `Buffered` return `None` if the stream is missing or
AAudio reports no device ID.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<streams>>

<<buffered>>

<<driven>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module captures and plays 16-bit audio through AAudio.
import "core/cmp";
import "std/ffi";
import "std/i32";
import "std/i64";
import "std/audio/pcm";
import "std/f32";
```

### `C functions`

```fern
<<C functions>>=
@import("libaaudio.so", "AAudio_createStreamBuilder")
function c_create_builder(out_builder: usize): i32;

@import("libaaudio.so", "AAudioStreamBuilder_setDirection")
function c_set_direction(builder: usize, direction: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setSampleRate")
function c_set_sample_rate(builder: usize, rate: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setChannelCount")
function c_set_channel_count(builder: usize, count: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setFormat")
function c_set_format(builder: usize, format: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setPerformanceMode")
function c_set_performance_mode(builder: usize, mode: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setBufferCapacityInFrames")
function c_set_buffer_capacity(builder: usize, frames: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setUsage")
function c_set_usage(builder: usize, usage: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setContentType")
function c_set_content_type(builder: usize, content: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_setInputPreset")
function c_set_input_preset(builder: usize, preset: i32): ();

@import("libaaudio.so", "AAudioStreamBuilder_openStream")
function c_open_stream(builder: usize, out_stream: usize): i32;

@import("libaaudio.so", "AAudioStreamBuilder_delete")
function c_delete_builder(builder: usize): i32;

@import("libaaudio.so", "AAudioStream_requestStart")
function c_request_start(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_requestPause")
function c_request_pause(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_requestFlush")
function c_request_flush(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_waitForStateChange")
function c_wait_for_state_change(stream: usize, state: i32, out_next: usize, timeout_ns: i64): i32;

@import("libaaudio.so", "AAudioStream_requestStop")
function c_request_stop(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_close")
function c_close(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getState")
function c_state(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_read")
function c_read(stream: usize, buffer: usize, frames: i32, timeout_ns: i64): i32;

@import("libaaudio.so", "AAudioStream_write")
pub(package) function c_write(stream: usize, buffer: usize, frames: i32, timeout_ns: i64): i32;

@import("libaaudio.so", "AAudioStream_getSampleRate")
function c_sample_rate(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getDeviceId")
function c_device_id(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getChannelCount")
function c_channel_count(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getFormat")
function c_format(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getBufferCapacityInFrames")
function c_buffer_capacity(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_setBufferSizeInFrames")
function c_set_buffer_size(stream: usize, frames: i32): i32;

@import("libaaudio.so", "AAudioStream_getFramesWritten")
function c_frames_written(stream: usize): i64;

@import("libaaudio.so", "AAudioStream_getFramesRead")
function c_frames_read(stream: usize): i64;

@import("libaaudio.so", "AAudioStream_getXRunCount")
function c_xrun_count(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getTimestamp")
function c_timestamp(stream: usize, clock: i32, position: usize, time_ns: usize): i32;

@import("libaaudio.so", "AAudioStreamBuilder_setDataCallback")
function c_set_data_callback(builder: usize, callback: usize, user: usize): ();

@import("libaaudio.so", "AAudioStream_getBufferSizeInFrames")
function c_buffer_size(stream: usize): i32;

@import("libaaudio.so", "AAudioStream_getFramesPerBurst")
function c_frames_per_burst(stream: usize): i32;

@import("libc.so", "clock_gettime")
function c_clock_gettime(clock: i32, time: usize): i32;
```

### `streams`

The AAudio constants: the direction is 0 for output and 1 for input, and the format 1 is 16-bit PCM. The performance mode 10 is none. The input preset 7 is voice communication.

```fern
<<streams>>=
pub opaque struct Stream { ptr: usize, rate: i32 }

// A `Stream` from its parts. The caller makes sure that `ptr` is a live
// AAudioStream, or 0.
pub unsafe function stream_from_raw(ptr: usize, rate: i32): Stream {
  Stream { ptr: ptr, rate: rate }
}

// A stream that did not open. Each method of it does nothing.
pub function no_stream(): Stream {
  Stream { ptr: 0 as usize, rate: 0 }
}

// The AAudioStream pointer, or 0 for a stream that did not open.
pub function (s: Stream) raw(): usize {
  s.ptr
}

// The frames in one second.
pub function (s: Stream) rate(): i32 {
  s.rate
}

@derive(ffi.CLayout)
pub struct Timestamp { frame_position: i64, monotonic_ns: i64 }

// What a playback stream carries. The person sets the volume of each.
@derive(cmp.Eq)
pub enum Usage { Media, Alarm, Notification }

// The AAUDIO_USAGE_ value of `u`.
function usage_code(u: Usage): i32 {
  match u {
    Media => 1,
    Alarm => 4,
    Notification => 5,
  }
}

// AAUDIO_CONTENT_TYPE_SPEECH for media, or AAUDIO_CONTENT_TYPE_SONIFICATION.
function content_of(u: Usage): i32 {
  match u {
    Media => 1,
    Alarm | Notification => 4,
  }
}

function open(input: bool, rate: i32, usage: Usage): Stream {
  let ptr = filled(open_stream(plain(input, rate, usage, 1, content_of(usage), 0)));
  if ptr == 0 as usize {
    return Stream { ptr: ptr, rate: 0 };
  }
  Stream { ptr: ptr, rate: c_sample_rate(ptr) }
}

// AAUDIO_FORMAT_PCM_I16 and AAUDIO_FORMAT_PCM_FLOAT.
const FORMAT_I16: i32 = 1;

const FORMAT_FLOAT: i32 = 2;

// AAUDIO_PERFORMANCE_MODE_NONE and AAUDIO_PERFORMANCE_MODE_LOW_LATENCY.
const MODE_NONE: i32 = 10;

const MODE_LOW_LATENCY: i32 = 12;

// What a stream asks of the device. Its buffer holds `capacity` frames or
// more, or the frames that the device chooses for 0. `callback` is the C
// entry of the data callback, or 0 for a stream that the app reads or
// writes. The callback gets the word `user`.
struct Plan { input: bool, rate: i32, usage: Usage, channels: i32, content: i32, capacity: i32, format: i32, mode: i32, callback: usize, user: usize }

// The plan of a stream of 16-bit samples that the app reads or writes.
function plain(input: bool, rate: i32, usage: Usage, channels: i32, content: i32, capacity: i32): Plan {
  Plan { input: input, rate: rate, usage: usage, channels: channels, content: content, capacity: capacity, format: FORMAT_I16, mode: MODE_NONE, callback: 0 as usize, user: 0 as usize }
}

// The stream of the plan, or 0 when the device opens none.
function open_stream(p: Plan): usize {
  unsafe {
    let slot: usize = __alloc(8);
    __store_ptr(slot, 0 as usize);
    if c_create_builder(slot) != 0 {
      __free(slot, 8);
      return 0 as usize;
    }
    let builder: usize = __load_ptr(slot);
    c_set_direction(builder, if p.input { 1 } else { 0 });
    c_set_sample_rate(builder, p.rate);
    c_set_channel_count(builder, p.channels);
    c_set_format(builder, p.format);
    c_set_performance_mode(builder, p.mode);
    if p.capacity > 0 {
      c_set_buffer_capacity(builder, p.capacity);
    }
    c_set_content_type(builder, p.content);
    if p.callback != 0 as usize {
      c_set_data_callback(builder, p.callback, p.user);
    }
    if p.input {
      c_set_input_preset(builder, 7);
    } else {
      c_set_usage(builder, usage_code(p.usage));
    }
    __store_ptr(slot, 0 as usize);
    let opened: i32 = c_open_stream(builder, slot);
    let stream: usize = __load_ptr(slot);
    let deleted: i32 = c_delete_builder(builder);
    __free(slot, 8);
    return if opened == 0 { stream } else { 0 as usize };
  }
}

// The stream with a buffer of `frames` frames, or of the frames nearest to
// that number that the device permits.
function sized(stream: usize, frames: i32): usize {
  if stream != 0 as usize {
    let size: i32 = c_set_buffer_size(stream, frames);
  }
  stream
}

// The stream with the full capacity of its buffer in use.
function filled(stream: usize): usize {
  if stream == 0 as usize {
    return stream;
  }
  sized(stream, c_buffer_capacity(stream))
}

// The stream of a ring. It keeps a short buffer: the ring holds the sound.
function ring_stream(rate: i32, channels: i32, ring: usize): usize {
  let stream = open_stream(Plan { ...plain(false, rate, Media, channels, 2, 0), callback: music_data_entry(), user: ring });
  if stream == 0 as usize {
    return stream;
  }
  sized(stream, c_sample_rate(stream) / RING_LATENCY)
}

// A capture stream from the microphone at `rate` samples a second. The
// device can choose another rate, which `rate` of the stream gives.
pub function capture(rate: i32): Stream {
  open(true, rate, Media)
}

// A playback stream of speech at `rate` samples a second.
pub function playback(rate: i32): Stream {
  open(false, rate, Media)
}

// A playback stream of sounds at `rate` samples a second, with `usage`:
// Alarm or Notification.
pub function playback_for(rate: i32, usage: Usage): Stream {
  open(false, rate, usage)
}

pub function (s: Stream) start(): bool {
  s.ptr != 0 as usize && c_request_start(s.ptr) == 0
}

pub function (s: Stream) stop(): () {
  if s.ptr != 0 as usize {
    let stopped: i32 = c_request_stop(s.ptr);
  }
}

pub function (s: Stream) close(): () {
  if s.ptr != 0 as usize {
    let closed: i32 = c_close(s.ptr);
  }
}

// AAUDIO_STREAM_STATE_DISCONNECTED.
const DISCONNECTED: i32 = 13;

function read_disconnected(ptr: usize): bool {
  ptr != 0 as usize && c_state(ptr) == DISCONNECTED
}

// True when the device of the stream went away. Close the stream then.
pub function (s: Stream) disconnected(): bool {
  read_disconnected(s.ptr)
}

// Sample AAudio's cumulative frame counters. A reader can advance between
// the two calls. Once it has caught up, the pending count is zero.
function read_pending_frames(ptr: usize): Option[i64] {
  if ptr == 0 as usize {
    return None;
  }
  let written = c_frames_written(ptr);
  let read = c_frames_read(ptr);
  if written < 0i64 || read < 0i64 {
    return None;
  }
  Some(if written > read { written - read } else { 0i64 })
}

// The application-facing channel count and AAudio sample format of an open
// stream. Android may convert between this format and the hardware format.
pub struct StreamFormat { channels: i32, sample_format: i32 }

function read_device_id(ptr: usize): Option[i32] {
  if ptr == 0 as usize {
    return None;
  }
  let id = c_device_id(ptr);
  if id > 0 { Some(id) } else { None }
}

function read_format(ptr: usize): Option[StreamFormat] {
  if ptr == 0 as usize {
    return None;
  }
  let channels = c_channel_count(ptr);
  let format = c_format(ptr);
  if channels <= 0 || format <= 0 {
    return None;
  }
  Some(StreamFormat { channels: channels, sample_format: format })
}

pub function (s: Stream) device_id(): Option[i32] {
  read_device_id(s.ptr)
}

pub function (s: Stream) stream_format(): Option[StreamFormat] {
  read_format(s.ptr)
}

pub function (s: Stream) pending_frames(): Option[i64] {
  read_pending_frames(s.ptr)
}

// AAudio counts underruns on output and overruns on input.
pub function (s: Stream) xrun_count(): Option[i32] {
  read_xrun_count(s.ptr)
}

function read_xrun_count(ptr: usize): Option[i32] {
  if ptr == 0 as usize {
    return None;
  }
  let n = c_xrun_count(ptr);
  if n >= 0 { Some(n) } else { None }
}

// Query the platform audio anchor in CLOCK_MONOTONIC units.
pub function (s: Stream) timestamp(): Option[Timestamp] {
  read_timestamp(s.ptr)
}

function read_timestamp(ptr: usize): Option[Timestamp] {
  if ptr == 0 as usize {
    return None;
  }
  unsafe {
    let bytes = Timestamp.c_size() as i32;
    let slot = __alloc(bytes);
    let value = read_timestamp_into(ptr, slot);
    __free(slot, bytes);
    return value;
  }
}

// The caller supplies aligned, writable Timestamp storage through the call.
pub(package) function read_timestamp_into(ptr: usize, slot: usize): Option[Timestamp] {
  if ptr == 0 as usize || slot == 0 as usize {
    return None;
  }
  unsafe {
    Timestamp { frame_position: -1i64, monotonic_ns: -1i64 }.c_store(slot);
    let status = c_timestamp(ptr, 1, slot + Timestamp.c_offset_frame_position(), slot + Timestamp.c_offset_monotonic_ns());
    let value = Timestamp.c_load(slot);
    if status != 0 || value.frame_position < 0i64 || value.monotonic_ns < 0i64 {
      return None;
    }
    return Some(value);
  }
}

// Up to `n` samples from a capture stream, waiting at most `timeout_ms`.
pub function (s: Stream) read(n: i32, timeout_ms: i32): i32[] {
  let out: i32[] = [];
  if s.ptr == 0 as usize || n <= 0 {
    return out;
  }
  unsafe {
    let buf: usize = __alloc(2 * n);
    let got: i32 = c_read(s.ptr, buf, n, timeout_ms as i64 * 1000000i64);
    for k in 0..got {
      let lo = __load_u8(buf + (2 * k) as usize) as i32;
      let hi = __load_u8(buf + (2 * k + 1) as usize) as i32;
      let v: i32 = hi << 8 | lo;
      if v >= 32768 {
        v -= 65536;
      }
      out = out.append(v);
    }
    __free(buf, 2 * n);
  }
  out
}

// Writes `samples` to a playback stream, waiting at most `timeout_ms`, and
// gives the number of samples written. A sample out of range is clipped.
pub function (s: Stream) write(samples: [i32], timeout_ms: i32): i32 {
  write_frames(s.ptr, samples, samples.len(), timeout_ms)
}

// Writes the first `frames` frames of `samples` to the stream `ptr`, and
// gives the number of frames written.
function write_frames(ptr: usize, samples: [i32], frames: i32, timeout_ms: i32): i32 {
  let n: i32 = samples.len();
  if ptr == 0 as usize || n == 0 || frames <= 0 {
    return 0;
  }
  unsafe {
    let buf: usize = __alloc(2 * n);
    for k in 0..n {
      let v: i32 = samples[k];
      if v > 32767 {
        v = 32767;
      } else if v < -32768 {
        v = -32768;
      }
      __store_u8(buf + (2 * k) as usize, v & 255);
      __store_u8(buf + (2 * k + 1) as usize, v >> 8 & 255);
    }
    let wrote: i32 = c_write(ptr, buf, frames, timeout_ms as i64 * 1000000i64);
    __free(buf, 2 * n);
    return wrote.max(0);
  }
}

// A playback stream of music. `channels` is 1 or 2, and the samples of a
// frame are one after the other.
pub opaque struct Music { ptr: usize, rate: i32, channels: i32 }

// A `Music` from its parts. The caller makes sure that `ptr` is a live
// AAudioStream, or 0.
pub unsafe function music_from_raw(ptr: usize, rate: i32, channels: i32): Music {
  Music { ptr: ptr, rate: rate, channels: channels }
}

// The AAudioStream pointer, or 0 for a stream that did not open.
pub function (m: Music) raw(): usize {
  m.ptr
}

// The frames in one second.
pub function (m: Music) rate(): i32 {
  m.rate
}

// The samples in one frame.
pub function (m: Music) channels(): i32 {
  m.channels
}

pub function (m: Music) disconnected(): bool {
  read_disconnected(m.ptr)
}

pub function (m: Music) device_id(): Option[i32] {
  read_device_id(m.ptr)
}

pub function (m: Music) stream_format(): Option[StreamFormat] {
  read_format(m.ptr)
}

pub function (m: Music) pending_frames(): Option[i64] {
  read_pending_frames(m.ptr)
}

pub function (m: Music) xrun_count(): Option[i32] {
  read_xrun_count(m.ptr)
}

// The position counts frames, each of which contains all channel samples.
pub function (m: Music) timestamp(): Option[Timestamp] {
  read_timestamp(m.ptr)
}

// A playback stream of music at `rate` frames a second with `channels`
// channels: 1 or 2. The device can choose another rate, which `rate` of the
// stream gives. A stream whose `raw` is 0 did not open. Its buffer holds a
// quarter of a second, so the sound goes on while the app is late.
pub function music(rate: i32, channels: i32): Music {
  let count = channels.max(1).min(2);
  let ptr = filled(open_stream(plain(false, rate, Media, count, 2, rate / 4)));
  if ptr == 0 as usize {
    return Music { ptr: ptr, rate: 0, channels: count };
  }
  Music { ptr: ptr, rate: c_sample_rate(ptr), channels: count }
}

pub function (m: Music) start(): bool {
  m.ptr != 0 as usize && c_request_start(m.ptr) == 0
}

// Stops the sound. The stream keeps the samples that it holds, and `start`
// plays them.
pub function (m: Music) pause(): () {
  if m.ptr != 0 as usize {
    let paused: i32 = c_request_pause(m.ptr);
  }
}

// AAUDIO_STREAM_STATE_PAUSING and AAUDIO_STREAM_STATE_FLUSHING.
const PAUSING: i32 = 5;

const FLUSHING: i32 = 7;

// Waits at most 200 ms while the stream `ptr` is in `state`.
function settled(ptr: usize, state: i32): () {
  unsafe {
    let slot: usize = __alloc(4);
    let waited: i32 = c_wait_for_state_change(ptr, state, slot, 200000000i64);
    __free(slot, 4);
  }
}

// Drops the samples that the stream holds. Call it after `pause`. A stream
// drops its samples only after it stopped, so `flush` waits for that, and
// then for the samples to go.
pub function (m: Music) flush(): () {
  if m.ptr != 0 as usize {
    settled(m.ptr, PAUSING);
    let flushed: i32 = c_request_flush(m.ptr);
    settled(m.ptr, FLUSHING);
  }
}

pub function (m: Music) close(): () {
  if m.ptr != 0 as usize {
    let closed: i32 = c_close(m.ptr);
  }
}

// Writes `samples` to the stream, waiting at most `timeout_ms`, and gives
// the number of samples written: a whole number of frames. A sample out of
// range is clipped.
pub function (m: Music) write(samples: [i32], timeout_ms: i32): i32 {
  write_frames(m.ptr, samples, samples.len() / m.channels, timeout_ms) * m.channels
}
```

### `buffered`

A `Buffered` stream has the fields of a `Music` stream and the address of its ring. The ring has twelve words, then the samples. The two positions count samples from the start of the stream, so they only grow. The place of a sample in the ring is its position modulo the capacity.

```fern
<<buffered>>=
// A music stream that the audio thread of the device takes its samples for
// from `ring`. `channels` is 1 or 2, and the samples of a frame are one
// after the other.
pub opaque struct Buffered { ptr: usize, rate: i32, channels: i32, ring: usize }

// A `Buffered` from its parts. The caller makes sure that `ptr` is a live
// AAudioStream, or 0, and that `ring` is the ring of that stream, or 0.
pub unsafe function buffered_from_raw(ptr: usize, rate: i32, channels: i32, ring: usize): Buffered {
  Buffered { ptr: ptr, rate: rate, channels: channels, ring: ring }
}

// A stream that did not open. Each method of it does nothing.
pub function no_buffered(): Buffered {
  Buffered { ptr: 0 as usize, rate: 0, channels: 0, ring: 0 as usize }
}

// The AAudioStream pointer, or 0 for a stream that did not open.
pub function (m: Buffered) raw(): usize {
  m.ptr
}

// The frames in one second.
pub function (m: Buffered) rate(): i32 {
  m.rate
}

// The samples in one frame.
pub function (m: Buffered) channels(): i32 {
  m.channels
}

// The address of the ring of samples, or 0.
pub function (m: Buffered) ring(): usize {
  m.ring
}

pub function (m: Buffered) disconnected(): bool {
  read_disconnected(m.ptr)
}

pub function (m: Buffered) device_id(): Option[i32] {
  read_device_id(m.ptr)
}

pub function (m: Buffered) stream_format(): Option[StreamFormat] {
  read_format(m.ptr)
}

pub function (m: Buffered) xrun_count(): Option[i32] {
  read_xrun_count(m.ptr)
}

// The position counts frames, each of which contains all channel samples.
pub function (m: Buffered) timestamp(): Option[Timestamp] {
  read_timestamp(m.ptr)
}

// The ring: twelve words, then the samples as 16-bit values. WRITE_AT and
// READ_AT count samples from the start of the stream. Only the app writes
// WRITE_AT and FLUSH_AT, and only the callback writes READ_AT and
// HEARD_FROM_AT: the position of the first sample after the last flush.
const WRITE_AT: i32 = 0;

const READ_AT: i32 = 8;

const FLUSH_AT: i32 = 16;

const CAPACITY_AT: i32 = 24;

const CHANNELS_AT: i32 = 32;

const HEARD_FROM_AT: i32 = 40;

// Only the callback writes these words: its calls, the largest `frames` of
// one call, the monotonic time of the last call, the largest time between
// two calls, and the timespec that clock_gettime fills.
const CALLS_AT: i32 = 48;

const LARGEST_AT: i32 = 56;

const LAST_NS_AT: i32 = 64;

const GAP_NS_AT: i32 = 72;

const TIMESPEC_AT: i32 = 80;

const DATA_AT: i32 = 96;

// `largest_gap_ns` is -1 before the second call.
pub struct Callbacks { calls: i64, largest_frames: i32, largest_gap_ns: i64 }

// The frames of the samples that the device played, which the ring keeps
// for `recent`.
pub const HISTORY: i32 = 2048;

// A stream with a ring keeps a buffer of a part of a second in the device:
// a twentieth.
const RING_LATENCY: i32 = 20;

@callback("music_data")
function music_data_entry(): usize;

// The AAudio data callback of a music stream. It runs on the audio thread
// of the device, so it touches no heap and takes no lock. It gives the
// device `frames` frames at `data` from the ring, and silence for the
// frames that the ring does not hold.
@norc
function music_data(stream: usize, ring: usize, data: usize, frames: i32): i32 {
  unsafe {
    let channels: i64 = __load_i64(ring + CHANNELS_AT as usize);
    let capacity: i64 = __load_i64(ring + CAPACITY_AT as usize);
    let read: i64 = __load_i64(ring + READ_AT as usize);
    let mark: i64 = __atomic_load("64.acquire", ring + FLUSH_AT as usize);
    if mark > read {
      read = mark;
      __atomic_store("64.release", ring + HEARD_FROM_AT as usize, mark);
    }
    let want: i64 = frames as i64 * channels;
    let n: i64 = __atomic_load("64.acquire", ring + WRITE_AT as usize) - read;
    if n > want {
      n = want;
    }
    if n < 0i64 {
      n = 0i64;
    }
    let k: i64 = 0i64;
    while k < n {
      let from: usize = ring + DATA_AT as usize + ((read + k) % capacity * 2i64) as usize;
      let to: usize = data + (k * 2i64) as usize;
      __store_u8(to, __load_u8(from));
      __store_u8(to + 1 as usize, __load_u8(from + 1 as usize));
      k += 1i64;
    }
    while k < want {
      __store_u8(data + (k * 2i64) as usize, 0);
      __store_u8(data + (k * 2i64 + 1i64) as usize, 0);
      k += 1i64;
    }
    __atomic_store("64.release", ring + READ_AT as usize, read + n);
    if frames as i64 > __load_i64(ring + LARGEST_AT as usize) {
      __atomic_store("64.release", ring + LARGEST_AT as usize, frames as i64);
    }
    let time: usize = ring + TIMESPEC_AT as usize;
    if c_clock_gettime(1, time) == 0 {
      let now: i64 = __load_i64(time) * 1000000000i64 + __load_i64(time + 8 as usize);
      let last: i64 = __load_i64(ring + LAST_NS_AT as usize);
      if __load_i64(ring + CALLS_AT as usize) > 0i64 && now - last > __load_i64(ring + GAP_NS_AT as usize) {
        __atomic_store("64.release", ring + GAP_NS_AT as usize, now - last);
      }
      __store_i64(ring + LAST_NS_AT as usize, now);
    }
    __atomic_store("64.release", ring + CALLS_AT as usize, __load_i64(ring + CALLS_AT as usize) + 1i64);
    return 0;
  }
}

// A ring of `samples` samples for `channels` channels, with each position
// at 0.
function new_ring(samples: i32, channels: i32): usize {
  unsafe {
    let ring: usize = __alloc(DATA_AT + 2 * samples);
    for at in [WRITE_AT, READ_AT, FLUSH_AT, HEARD_FROM_AT, CALLS_AT, LARGEST_AT, LAST_NS_AT] {
      __store_i64(ring + at as usize, 0i64);
    }
    __store_i64(ring + GAP_NS_AT as usize, -1i64);
    __store_i64(ring + CAPACITY_AT as usize, samples as i64);
    __store_i64(ring + CHANNELS_AT as usize, channels as i64);
    return ring;
  }
}

function free_ring(ring: usize): () {
  unsafe {
    __free(ring, DATA_AT + 2 * (__load_i64(ring + CAPACITY_AT as usize) as i32));
  }
}

// The read position, after the flush mark: the next sample that the device
// plays.
function ring_next(ring: usize): i64 {
  unsafe {
    return __atomic_load("64.acquire", ring + READ_AT as usize).max(__load_i64(ring + FLUSH_AT as usize));
  }
}

// A playback stream of music at `rate` frames a second with `channels`
// channels: 1 or 2. The device can choose another rate, which `rate` of the
// stream gives. A stream whose `raw` is 0 did not open.
pub function buffered(rate: i32, channels: i32): Buffered {
  let count = channels.max(1).min(2);
  let ring = new_ring((rate.max(8000) + HISTORY) * count, count);
  let ptr = ring_stream(rate, count, ring);
  if ptr == 0 as usize {
    free_ring(ring);
    return Buffered { ptr: ptr, rate: 0, channels: count, ring: 0 as usize };
  }
  Buffered { ptr: ptr, rate: c_sample_rate(ptr), channels: count, ring: ring }
}

// Closes the stream of the device and opens a stream on the device that
// Android routes the sound to now. The ring stays, so the new stream plays
// the samples that the old one did not. The new stream is not started. When
// the device opens none, `raw` is 0 and a later `reopen` can open one.
pub function (m: Buffered) reopen(): Buffered {
  if m.ring == 0 as usize {
    return m;
  }
  if m.ptr != 0 as usize {
    let closed: i32 = c_close(m.ptr);
  }
  let ptr = ring_stream(m.rate, m.channels, m.ring);
  if ptr == 0 as usize {
    return Buffered { ...m, ptr: ptr };
  }
  Buffered { ...m, ptr: ptr, rate: c_sample_rate(ptr) }
}

pub function (m: Buffered) start(): bool {
  m.ptr != 0 as usize && c_request_start(m.ptr) == 0
}

// Stops the sound. The stream keeps the samples that it holds, and `start`
// plays them.
pub function (m: Buffered) pause(): () {
  if m.ptr != 0 as usize {
    let paused: i32 = c_request_pause(m.ptr);
  }
}

// Drops the samples that the stream holds. Call it after `pause`. A stream
// drops its samples only after it stopped, so `flush` waits for that, and
// then for the samples to go.
pub function (m: Buffered) flush(): () {
  if m.ptr == 0 as usize {
    return;
  }
  if m.ring != 0 as usize {
    unsafe {
      __atomic_store("64.release", m.ring + FLUSH_AT as usize, __load_i64(m.ring + WRITE_AT as usize));
    }
  }
  settled(m.ptr, PAUSING);
  let flushed: i32 = c_request_flush(m.ptr);
  settled(m.ptr, FLUSHING);
}

// Closes the stream. The device calls the callback no more after that, so
// the ring goes too.
pub function (m: Buffered) close(): () {
  if m.ptr != 0 as usize {
    let closed: i32 = c_close(m.ptr);
  }
  if m.ring != 0 as usize {
    free_ring(m.ring);
  }
}

// Puts the first samples of `samples` in the ring, as many as it takes now,
// and gives that number: a whole number of frames. It does not wait. A
// sample out of range is clipped.
pub function (m: Buffered) write(samples: [i32]): i32 {
  if m.ring == 0 as usize {
    return 0;
  }
  unsafe {
    let capacity = __load_i64(m.ring + CAPACITY_AT as usize);
    let at = __load_i64(m.ring + WRITE_AT as usize);
    let room = capacity - (HISTORY * m.channels) as i64 - (at - ring_next(m.ring));
    let n = (samples.len() as i64).min(room).max(0i64) as i32 / m.channels * m.channels;
    for k in 0..n {
      let v = samples[k].max(-32768).min(32767);
      let to = m.ring + DATA_AT as usize + ((at + k as i64) % capacity * 2i64) as usize;
      __store_u8(to, v & 255);
      __store_u8(to + 1 as usize, v >> 8 & 255);
    }
    __atomic_store("64.release", m.ring + WRITE_AT as usize, at + n as i64);
    return n;
  }
}

// Convert the exact binary32 significand. The caller rejects non-finite values.
function pcm16(sample: f32): i32 {
  let word = f32_bits(sample);
  let magnitude = word & 2147483647;
  if magnitude >= 1065353216 {
    return if word < 0 { -32768 } else { 32767 };
  }
  if magnitude < 931135488 {
    return 0;
  }
  let shift = 135 - (magnitude >> 23);
  let rounded = (magnitude & 8388607 | 8388608) + (1 << shift - 1) >> shift;
  if word < 0 { -rounded } else { rounded.min(32767) }
}

// Convert and publish one prefix. Unpublished bytes remain in the free part of the ring.
pub function (m: Buffered) write_f32(samples: [f32]): Result[i32, pcm.AudioError] {
  if m.ring == 0 as usize {
    return Ok(0);
  }
  unsafe {
    let capacity = __load_i64(m.ring + CAPACITY_AT as usize);
    let at = __load_i64(m.ring + WRITE_AT as usize);
    let room = capacity - (HISTORY * m.channels) as i64 - (at - ring_next(m.ring));
    let n = (samples.len() as i64).min(room).max(0i64) as i32 / m.channels * m.channels;
    let position = at % capacity;
    for k in 0..n {
      let sample = samples[k];
      if !sample.is_finite() {
        return Err(pcm.Sample);
      }
      let v = pcm16(sample);
      let to = m.ring + DATA_AT as usize + (position * 2i64) as usize;
      __store_u8(to, v & 255);
      __store_u8(to + 1 as usize, v >> 8 & 255);
      position += 1i64;
      if position == capacity {
        position = 0i64;
      }
    }
    __atomic_store("64.release", m.ring + WRITE_AT as usize, at + n as i64);
    return Ok(n);
  }
}

// The frames that the stream holds and the device did not play yet: those
// of the ring and those of the buffer of the device.
pub function (m: Buffered) queued(): i32 {
  if m.ring == 0 as usize {
    return 0;
  }
  unsafe {
    let held = (__load_i64(m.ring + WRITE_AT as usize) - ring_next(m.ring)).max(0i64) as i32 / m.channels;
    return held + c_buffer_size(m.ptr).max(0);
  }
}

// The calls of the data callback since the stream opened, the largest
// number of frames that one call asked for, and the largest time between two
// calls.
pub function (m: Buffered) callbacks(): Callbacks {
  if m.ring == 0 as usize {
    return Callbacks { calls: 0i64, largest_frames: 0, largest_gap_ns: -1i64 };
  }
  unsafe {
    return Callbacks { calls: __atomic_load("64.acquire", m.ring + CALLS_AT as usize), largest_frames: __atomic_load("64.acquire", m.ring + LARGEST_AT as usize) as i32, largest_gap_ns: __atomic_load("64.acquire", m.ring + GAP_NS_AT as usize) };
  }
}

// The last `n` samples that the device took from the ring, oldest first: at
// most HISTORY frames, and fewer at the start of the stream or after a
// flush. The samples that a flush dropped are not in them.
pub function (m: Buffered) recent(n: i32): i32[] {
  let out: i32[] = [];
  if m.ring == 0 as usize {
    return out;
  }
  unsafe {
    let capacity = __load_i64(m.ring + CAPACITY_AT as usize);
    let read = __atomic_load("64.acquire", m.ring + READ_AT as usize);
    let heard = read - __atomic_load("64.acquire", m.ring + HEARD_FROM_AT as usize);
    let count = (n as i64).min((HISTORY * m.channels) as i64).min(heard).max(0i64);
    let k = read - count;
    while k < read {
      let from = m.ring + DATA_AT as usize + (k % capacity * 2i64) as usize;
      let v = __load_u8(from) as i32 | __load_u8(from + 1 as usize) as i32 << 8;
      out = out.append(if v >= 32768 { v - 65536 } else { v });
      k += 1i64;
    }
  }
  out
}
```

### `driven`

A `Driven` stream has no ring: the function of the app writes each sample at the address that the device gives it.

```fern
<<driven>>=
// The results of the function of a driven stream: the device calls the
// function again, or it calls the function no more.
pub const CONTINUE: i32 = 0;

pub const STOP: i32 = 1;

// A playback stream that takes its samples from a function of the app.
// `channels` is 1 or 2, and the samples of a frame are one after the other.
// `burst` is the frames that the device takes in one step, and it is the
// most frames of one call of the function on most devices.
pub opaque struct Driven { ptr: usize, rate: i32, channels: i32, burst: i32 }

// A `Driven` from its parts. The caller makes sure that `ptr` is a live
// AAudioStream, or 0.
pub unsafe function driven_from_raw(ptr: usize, rate: i32, channels: i32, burst: i32): Driven {
  Driven { ptr: ptr, rate: rate, channels: channels, burst: burst }
}

// The AAudioStream pointer, or 0 for a stream that did not open.
pub function (d: Driven) raw(): usize {
  d.ptr
}

// The frames in one second.
pub function (d: Driven) rate(): i32 {
  d.rate
}

// The samples in one frame.
pub function (d: Driven) channels(): i32 {
  d.channels
}

// The frames that the device takes in one step.
pub function (d: Driven) burst(): i32 {
  d.burst
}

// The bursts that the buffer of a driven stream holds. Two is the least
// that plays with no gap when one call is late.
const DRIVEN_BURSTS: i32 = 2;

// A playback stream of `f32` samples at `rate` frames a second with
// `channels` channels: 1 or 2. A `rate` of 0 takes the rate of the device,
// so the device does not convert the sound. The device can choose another
// rate, which `rate` of the stream gives. `entry` is the C entry of the
// function of the app, from `@callback`, and the function gets `user`. A
// stream whose `raw` is 0 did not open.
pub unsafe function driven(rate: i32, channels: i32, entry: usize, user: usize): Driven {
  let count = channels.max(1).min(2);
  let none = Driven { ptr: 0 as usize, rate: 0, channels: count, burst: 0 };
  if entry == 0 as usize {
    return none;
  }
  let ptr = open_stream(Plan { ...plain(false, rate, Media, count, 2, 0), format: FORMAT_FLOAT, mode: MODE_LOW_LATENCY, callback: entry, user: user });
  if ptr == 0 as usize {
    return none;
  }
  let burst = c_frames_per_burst(ptr).max(1);
  Driven { ptr: sized(ptr, burst * DRIVEN_BURSTS), rate: c_sample_rate(ptr), channels: count, burst: burst }
}

pub function (d: Driven) start(): bool {
  d.ptr != 0 as usize && c_request_start(d.ptr) == 0
}

pub function (d: Driven) stop(): () {
  if d.ptr != 0 as usize {
    let stopped: i32 = c_request_stop(d.ptr);
  }
}

// Closes the stream. The device calls the function no more after that.
pub function (d: Driven) close(): () {
  if d.ptr != 0 as usize {
    let closed: i32 = c_close(d.ptr);
  }
}

pub function (d: Driven) disconnected(): bool {
  read_disconnected(d.ptr)
}

pub function (d: Driven) device_id(): Option[i32] {
  read_device_id(d.ptr)
}

pub function (d: Driven) stream_format(): Option[StreamFormat] {
  read_format(d.ptr)
}

// The count of the times that the device had no sample to play.
pub function (d: Driven) xrun_count(): Option[i32] {
  read_xrun_count(d.ptr)
}

// The frames that the buffer of the stream holds now.
pub function (d: Driven) buffer_frames(): i32 {
  if d.ptr == 0 as usize {
    return 0;
  }
  c_buffer_size(d.ptr).max(0)
}

// Makes the buffer one burst longer, and gives its frames. Call it after
// `xrun_count` grows: a longer buffer has fewer gaps and more delay.
pub function (d: Driven) grow(): i32 {
  if d.ptr == 0 as usize {
    return 0;
  }
  c_set_buffer_size(d.ptr, c_buffer_size(d.ptr).max(0) + d.burst).max(0)
}
```
