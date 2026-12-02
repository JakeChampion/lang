# AAC inverse transforms and overlap

This module performs the inverse transforms used by AAC-LC: 1024 and 128 points for a 1024-sample frame, 960 and 120 points for a 960-sample frame.
It uses a complex FFT and generated binary32 coefficients.
The FFT of a 960-sample frame is a 15-point DFT for each block, then radix-2 stages.
Sine and Kaiser-Bessel windows support all four AAC window sequences.

The caller supplies spectral input, channel delay storage, and reusable scratch and PCM arrays.
No transform plan is built during frame decode.
This module is available under MPL-2.0. See `licenses/aac/NOTICE.txt`.

```fern
<<*>>=
// Derived from Project Symphonia's AAC and IMDCT modules.
// Copyright (c) 2019-2023 The Project Symphonia Developers.
// Previous author: Kostya Shishkov <kostya.shiskov@gmail.com>.
// This Source Code Form is subject to the Mozilla Public License, v. 2.0.
// See licenses/aac/MPL-2.0.txt or https://mozilla.org/MPL/2.0/.

import "std/audio/aac/tables";
import "std/audio/pcm" as audio;
import "std/f32";
import "std/f64";

pub struct Scratch { fft: f32[], time: f32[], short: f32[], gather: f32[] }

pub struct Work { delay: f32[], scratch: Scratch, pcm: f32[] }

pub function zeros(count: i32): f32[] {
  let values: f32[] = [];
  for _ in 0..count {
    values = values.append(0.0f32);
  }
  return values;
}

pub function create(): Scratch {
  return Scratch { fft: zeros(1024), time: zeros(2048), short: zeros(1152), gather: zeros(960) };
}

function reorder(own values: f32[], n: i32): f32[] {
  let reverse = 0;
  for i in 1..n {
    let bit = n >> 1;
    while ((reverse & bit) != 0) {
      reverse ^= bit;
      bit >>= 1;
    }
    reverse ^= bit;
    if (i < reverse) {
      let re = values[2 * i];
      let im = values[2 * i + 1];
      values = values.with(2 * i, values[2 * reverse]);
      values = values.with(2 * i + 1, values[2 * reverse + 1]);
      values = values.with(2 * reverse, re);
      values = values.with(2 * reverse + 1, im);
    }
  }
  return values;
}

function butterfly(own values: f32[], left: i32, right: i32, roots: [f32], twiddle: i32): f32[] {
  let wr = roots[2 * twiddle];
  let wi = roots[2 * twiddle + 1];
  let re = values[right] * wr - values[right + 1] * wi;
  let im = values[right] * wi + values[right + 1] * wr;
  let ar = values[left];
  let ai = values[left + 1];
  values = values.with(left, ar + re);
  values = values.with(left + 1, ai + im);
  values = values.with(right, ar - re);
  return values.with(right + 1, ai - im);
}

function stages(own values: f32[], n: i32, first: i32, roots: [f32], period: i32): f32[] {
  let width = 2 * first;
  while (width <= n) {
    let half = width / 2;
    let stride = period / width;
    let base = 0;
    while (base < n) {
      for i in 0..half {
        values = butterfly(values, 2 * (base + i), 2 * (base + i + half), roots, i * stride);
      }
      base += width;
    }
    width *= 2;
  }
  return values;
}

function reversed(value: i32, count: i32): i32 {
  let result = 0;
  let bit = 1;
  while (bit < count) {
    result = result << 1 | (if ((value & bit) != 0) { 1 } else { 0 });
    bit <<= 1;
  }
  return result;
}

// Block b holds the 15-point DFT of the inputs b' + blocks * j, with b' the bit reverse of b.
function dft15(input: [f32], n: i32, own values: f32[]): f32[] {
  let blocks = n / 15;
  for b in 0..blocks {
    let from = reversed(b, blocks);
    for k in 0..15 {
      let re = 0.0f32;
      let im = 0.0f32;
      for j in 0..15 {
        let root = 32 * (j * k % 15);
        let xr = input[2 * (from + blocks * j)];
        let xi = input[2 * (from + blocks * j) + 1];
        re += xr * tables.FFT_480[2 * root] - xi * tables.FFT_480[2 * root + 1];
        im += xr * tables.FFT_480[2 * root + 1] + xi * tables.FFT_480[2 * root];
      }
      values = values.with(2 * (15 * b + k), re).with(2 * (15 * b + k) + 1, im);
    }
  }
  return values;
}

function fft(own values: f32[], n: i32): f32[] {
  return stages(reorder(values, n), n, 1, tables.FFT, 512);
}

function fft15(input: [f32], own values: f32[], n: i32): f32[] {
  return stages(dft15(input, n, values), n, 15, tables.FFT_480, 480);
}

function mdct_twiddles(n: i32): f32[] {
  return if (n == 1024) { tables.MDCT_LONG } else if (n == 128) { tables.MDCT_SHORT } else if (n == 960) { tables.MDCT_960 } else { tables.MDCT_120 };
}

function prepare(input: [f32], at: i32, n: i32, own values: f32[]): f32[] {
  let twiddle = mdct_twiddles(n);
  for i in 0..n / 2 {
    let even = input[at + 2 * i];
    let odd = -input[at + n - 1 - 2 * i];
    let wr = twiddle[2 * i];
    let wi = twiddle[2 * i + 1];
    values = values.with(2 * i, odd * wi - even * wr);
    values = values.with(2 * i + 1, odd * wr + even * wi);
  }
  return values;
}

function expand(values: [f32], n: i32, own output: f32[], at: i32): f32[] {
  let twiddle = mdct_twiddles(n);
  let half = n / 2;
  let quarter = n / 4;
  for k in 0..half {
    let wr = twiddle[2 * k];
    let wi = twiddle[2 * k + 1];
    let re = wr * values[2 * k] + wi * values[2 * k + 1];
    let im = wi * values[2 * k] - wr * values[2 * k + 1];
    let i = k % quarter;
    let forward = 2 * i;
    let reverse = half - 1 - 2 * i;
    if (k < quarter) {
      output = output.with(at + reverse, -im);
      output = output.with(at + half + forward, im);
      output = output.with(at + n + reverse, re);
      output = output.with(at + n + half + forward, re);
    } else {
      output = output.with(at + forward, -re);
      output = output.with(at + half + reverse, re);
      output = output.with(at + n + forward, im);
      output = output.with(at + n + half + reverse, im);
    }
  }
  return output;
}

pub function imdct(input: [f32], at: i32, n: i32, own scratch: Scratch, out_at: i32): Result[Scratch, audio.AudioError] {
  if (n != 128 && n != 1024 && n != 120 && n != 960 || at < 0 || at > input.len() || n > input.len() - at) {
    return Err(audio.Header);
  }
  let mixed = n == 120 || n == 960;
  if (scratch.fft.len() < n || mixed && scratch.gather.len() < n || out_at < 0 || out_at > scratch.time.len() || 2 * n > scratch.time.len() - out_at) {
    return Err(audio.Buffer);
  }
  let Scratch { fft: values, time, short, gather } = scratch;
  if (mixed) {
    let prepared = prepare(input, at, n, gather);
    let transformed = fft15(prepared, values, n / 2);
    let output = expand(transformed, n, time, out_at);
    return Ok(Scratch { fft: transformed, time: output, short: short, gather: prepared });
  }
  let transformed = fft(prepare(input, at, n, values), n / 2);
  let output = expand(transformed, n, time, out_at);
  return Ok(Scratch { fft: transformed, time: output, short: short, gather: gather });
}

function long_window(frame: i32, shape: i32): f32[] {
  if (frame == 960) {
    return if (shape == 0) { tables.SINE_960 } else { tables.KBD_960 };
  }
  return if (shape == 0) { tables.SINE_LONG } else { tables.KBD_LONG };
}

function short_window(frame: i32, shape: i32): f32[] {
  if (frame == 960) {
    return if (shape == 0) { tables.SINE_120 } else { tables.KBD_120 };
  }
  return if (shape == 0) { tables.SINE_SHORT } else { tables.KBD_SHORT };
}

function short_overlap(own scratch: Scratch, frame: i32, shape: i32, previous: i32): Scratch {
  let size = frame / 8;
  let window = short_window(frame, shape);
  let first = short_window(frame, previous);
  let output = scratch.short;
  for i in 0..output.len() {
    output = output.with(i, 0.0f32);
  }
  for w in 0..8 {
    for i in 0..size {
      let coefficient = if (w == 0) { first[i] } else { window[i] };
      output = output.with(w * size + i, output[w * size + i] + scratch.time[2 * w * size + i] * coefficient);
      output = output.with(w * size + i + size, scratch.time[2 * w * size + i + size] * window[size - 1 - i]);
    }
  }
  return Scratch { ...scratch, short: output };
}

// The short windows of a frame of n samples start at (n - n / 8) / 2: 448 for 1024 and 420 for 960.
function new_sample(scratch: Scratch, at: i32, frame: i32, sequence: i32, previous: i32): f32 {
  let start = (frame - frame / 8) / 2;
  if (sequence == 2) {
    return if (at < start) { 0.0f32 } else { scratch.short[at - start] };
  }
  if (sequence == 3) {
    if (at < start) {
      return 0.0f32;
    }
    if (at >= start + frame / 8) {
      return scratch.time[at];
    }
    return scratch.time[at] * short_window(frame, previous)[at - start];
  }
  return scratch.time[at] * long_window(frame, previous)[at];
}

function delayed_sample(scratch: Scratch, at: i32, frame: i32, sequence: i32, shape: i32): f32 {
  let start = (frame - frame / 8) / 2;
  let end = start + frame / 8;
  if (sequence == 2) {
    return if (at < end) { scratch.short[at + end] } else { 0.0f32 };
  }
  if (sequence == 1) {
    if (at < start) {
      return scratch.time[at + frame];
    }
    if (at >= end) {
      return 0.0f32;
    }
    return scratch.time[at + frame] * short_window(frame, shape)[end - 1 - at];
  }
  return scratch.time[at + frame] * long_window(frame, shape)[frame - 1 - at];
}

function overlap(own work: Work, frame: i32, channel: i32, channels: i32, out_at: i32, sequence: i32, shape: i32, previous: i32): Result[Work, audio.AudioError] {
  let Work { delay, scratch, pcm } = work;
  for i in 0..frame {
    let value = delay[channel * 1024 + i] + new_sample(scratch, i, frame, sequence, previous);
    if (!value.is_finite()) {
      return Err(audio.Sample);
    }
    pcm = pcm.with(out_at + i * channels + channel, value);
    delay = delay.with(channel * 1024 + i, delayed_sample(scratch, i, frame, sequence, shape));
  }
  return Ok(Work { delay: delay, scratch: scratch, pcm: pcm });
}

// Validate caller storage before the long or eight-short transform path.
// A channel keeps 1024 delay samples for either frame length.
// fern-lint: allow cyclomatic-complexity
pub function synth(input: [f32], own work: Work, frame: i32, channel: i32, channels: i32, out_at: i32, sequence: i32, shape: i32, previous: i32): Result[Work, audio.AudioError] {
  if (frame != 1024 && frame != 960 || channel < 0 || channel >= channels || channels < 1 || channels > 8 || sequence < 0 || sequence > 3 || shape < 0 || shape > 1 || previous < 0 || previous > 1) {
    return Err(audio.Header);
  }
  if (input.len() < frame || work.delay.len() < channels * 1024 || out_at < 0 || out_at > work.pcm.len() || channels * frame > work.pcm.len() - out_at) {
    return Err(audio.Buffer);
  }
  let Work { delay, scratch, pcm } = work;
  if (sequence == 2) {
    let size = frame / 8;
    for w in 0..8 {
      scratch = imdct(input, w * size, size, scratch, 2 * w * size)?;
    }
    scratch = short_overlap(scratch, frame, shape, previous);
  } else {
    scratch = imdct(input, 0, frame, scratch, 0)?;
  }
  return overlap(Work { delay: delay, scratch: scratch, pcm: pcm }, frame, channel, channels, out_at, sequence, shape, previous);
}
```
