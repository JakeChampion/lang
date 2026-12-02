# AAC inverse transforms and overlap

This module performs the inverse transforms used by AAC-LC: 1024 and 128 points for a frame of 1024 samples, and 960 and 120 points for a frame of 960 samples.
It uses an in-place complex FFT and generated binary32 coefficients.
A transform of 480 or 60 complex points does 15 radix-2 transforms and then one 15-point sum for each output.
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

pub struct Scratch { fft: f32[], spare: f32[], time: f32[], short: f32[] }

pub struct Work { delay: f32[], scratch: Scratch, pcm: f32[] }

pub function zeros(count: i32): f32[] {
  let values: f32[] = [];
  for _ in 0..count {
    values = values.append(0.0f32);
  }
  return values;
}

pub function create(): Scratch {
  return Scratch { fft: zeros(1024), spare: zeros(960), time: zeros(2048), short: zeros(1152) };
}

// Indices count complex values from `base`.
function reorder(own values: f32[], base: i32, n: i32): f32[] {
  let reverse = 0;
  for i in 1..n {
    let bit = n >> 1;
    while ((reverse & bit) != 0) {
      reverse ^= bit;
      bit >>= 1;
    }
    reverse ^= bit;
    if (i < reverse) {
      let a = 2 * (base + i);
      let b = 2 * (base + reverse);
      let re = values[a];
      let im = values[a + 1];
      values = values.with(a, values[b]);
      values = values.with(a + 1, values[b + 1]);
      values = values.with(b, re);
      values = values.with(b + 1, im);
    }
  }
  return values;
}

function butterfly(own values: f32[], left: i32, right: i32, twiddle: i32): f32[] {
  let wr = tables.FFT[2 * twiddle];
  let wi = tables.FFT[2 * twiddle + 1];
  let re = values[right] * wr - values[right + 1] * wi;
  let im = values[right] * wi + values[right + 1] * wr;
  let ar = values[left];
  let ai = values[left + 1];
  values = values.with(left, ar + re);
  values = values.with(left + 1, ai + im);
  values = values.with(right, ar - re);
  return values.with(right + 1, ai - im);
}

// A radix-2 transform of the `n` complex values from `base`, for a power of two `n` up to 512.
function radix2(own values: f32[], base: i32, n: i32): f32[] {
  values = reorder(values, base, n);
  let width = 2;
  while (width <= n) {
    let half = width / 2;
    let stride = 512 / width;
    let at = base;
    while (at < base + n) {
      for i in 0..half {
        values = butterfly(values, 2 * (at + i), 2 * (at + i + half), i * stride);
      }
      at += width;
    }
    width *= 2;
  }
  return values;
}

// A transform of n = 15 * m complex values, with m a power of two.
// Subsequence j holds the values at 15 * i + j, and output k sums its entries k % m.
function mixed(own values: f32[], own spare: f32[], n: i32): (f32[], f32[]) {
  let m = n / 15;
  let step = 480 / n;
  for j in 0..15 {
    for i in 0..m {
      spare = spare.with(2 * (j * m + i), values[2 * (15 * i + j)]);
      spare = spare.with(2 * (j * m + i) + 1, values[2 * (15 * i + j) + 1]);
    }
    spare = radix2(spare, j * m, m);
  }
  for k in 0..n {
    let re = 0.0f32;
    let im = 0.0f32;
    for j in 0..15 {
      let at = 2 * (j * m + k % m);
      let twiddle = 2 * (j * k % n * step);
      let wr = tables.FFT_480[twiddle];
      let wi = tables.FFT_480[twiddle + 1];
      re += spare[at] * wr - spare[at + 1] * wi;
      im += spare[at] * wi + spare[at + 1] * wr;
    }
    values = values.with(2 * k, re);
    values = values.with(2 * k + 1, im);
  }
  return (values, spare);
}

function mdct_twiddle(n: i32): f32[] {
  return if (n == 1024) { tables.MDCT_LONG } else if (n == 128) { tables.MDCT_SHORT } else if (n == 960) { tables.MDCT_960 } else { tables.MDCT_120 };
}

function prepare(input: [f32], at: i32, n: i32, own values: f32[]): f32[] {
  let twiddle = mdct_twiddle(n);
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
  let twiddle = mdct_twiddle(n);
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
  if (scratch.fft.len() < n || (n == 120 || n == 960) && scratch.spare.len() < n || out_at < 0 || out_at > scratch.time.len() || 2 * n > scratch.time.len() - out_at) {
    return Err(audio.Buffer);
  }
  let Scratch { fft: values, spare, time, short } = scratch;
  let prepared = prepare(input, at, n, values);
  if (n == 128 || n == 1024) {
    let transformed = radix2(prepared, 0, n / 2);
    return Ok(Scratch { fft: transformed, spare: spare, time: expand(transformed, n, time, out_at), short: short });
  }
  let (transformed, used) = mixed(prepared, spare, n / 2);
  return Ok(Scratch { fft: transformed, spare: used, time: expand(transformed, n, time, out_at), short: short });
}

function long_window(n: i32, shape: i32): f32[] {
  if (n == 960) {
    return if (shape == 0) { tables.SINE_960 } else { tables.KBD_960 };
  }
  return if (shape == 0) { tables.SINE_LONG } else { tables.KBD_LONG };
}

function short_window(n: i32, shape: i32): f32[] {
  if (n == 960) {
    return if (shape == 0) { tables.SINE_120 } else { tables.KBD_120 };
  }
  return if (shape == 0) { tables.SINE_SHORT } else { tables.KBD_SHORT };
}

// A frame of n samples has eight short windows of s = n / 8 samples.
function short_overlap(own scratch: Scratch, n: i32, shape: i32, previous: i32): Scratch {
  let s = n / 8;
  let window = short_window(n, shape);
  let first = short_window(n, previous);
  let output = scratch.short;
  for i in 0..output.len() {
    output = output.with(i, 0.0f32);
  }
  for w in 0..8 {
    for i in 0..s {
      let coefficient = if (w == 0) { first[i] } else { window[i] };
      output = output.with(w * s + i, output[w * s + i] + scratch.time[w * 2 * s + i] * coefficient);
      output = output.with(w * s + i + s, scratch.time[w * 2 * s + i + s] * window[s - 1 - i]);
    }
  }
  return Scratch { ...scratch, short: output };
}

// The short windows of a frame of n samples start at (n - n / 8) / 2 and end at (n + n / 8) / 2.
function new_sample(scratch: Scratch, n: i32, at: i32, sequence: i32, previous: i32): f32 {
  let low = (n - n / 8) / 2;
  let high = (n + n / 8) / 2;
  if (sequence == 2) {
    return if (at < low) { 0.0f32 } else { scratch.short[at - low] };
  }
  if (sequence == 3) {
    if (at < low) {
      return 0.0f32;
    }
    if (at >= high) {
      return scratch.time[at];
    }
    return scratch.time[at] * short_window(n, previous)[at - low];
  }
  return scratch.time[at] * long_window(n, previous)[at];
}

function delayed_sample(scratch: Scratch, n: i32, at: i32, sequence: i32, shape: i32): f32 {
  let low = (n - n / 8) / 2;
  let high = (n + n / 8) / 2;
  if (sequence == 2) {
    return if (at < high) { scratch.short[at + high] } else { 0.0f32 };
  }
  if (sequence == 1) {
    if (at < low) {
      return scratch.time[at + n];
    }
    if (at >= high) {
      return 0.0f32;
    }
    return scratch.time[at + n] * short_window(n, shape)[high - 1 - at];
  }
  return scratch.time[at + n] * long_window(n, shape)[n - 1 - at];
}

function overlap(own work: Work, n: i32, channel: i32, channels: i32, out_at: i32, sequence: i32, shape: i32, previous: i32): Result[Work, audio.AudioError] {
  let Work { delay, scratch, pcm } = work;
  for i in 0..n {
    let value = delay[channel * n + i] + new_sample(scratch, n, i, sequence, previous);
    if (!value.is_finite()) {
      return Err(audio.Sample);
    }
    pcm = pcm.with(out_at + i * channels + channel, value);
    delay = delay.with(channel * n + i, delayed_sample(scratch, n, i, sequence, shape));
  }
  return Ok(Work { delay: delay, scratch: scratch, pcm: pcm });
}

// Validate caller storage before the long or eight-short transform path.
// The frame `n` is 1024 or 960 samples.
// fern-lint: allow cyclomatic-complexity
pub function synth(input: [f32], own work: Work, n: i32, channel: i32, channels: i32, out_at: i32, sequence: i32, shape: i32, previous: i32): Result[Work, audio.AudioError] {
  if (n != 1024 && n != 960 || channel < 0 || channel >= channels || channels < 1 || channels > 8 || sequence < 0 || sequence > 3 || shape < 0 || shape > 1 || previous < 0 || previous > 1) {
    return Err(audio.Header);
  }
  if (input.len() < 1024 || work.delay.len() < channels * n || out_at < 0 || out_at > work.pcm.len() || channels * n > work.pcm.len() - out_at) {
    return Err(audio.Buffer);
  }
  let Work { delay, scratch, pcm } = work;
  if (sequence == 2) {
    for w in 0..8 {
      scratch = imdct(input, w * 128, n / 8, scratch, w * n / 4)?;
    }
    scratch = short_overlap(scratch, n, shape, previous);
  } else {
    scratch = imdct(input, 0, n, scratch, 0)?;
  }
  return overlap(Work { delay: delay, scratch: scratch, pcm: pcm }, n, channel, channels, out_at, sequence, shape, previous);
}
```
