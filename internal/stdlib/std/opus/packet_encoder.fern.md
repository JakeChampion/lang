# The packet encoder

This module makes Opus packets from 48 kHz PCM.
It selects the layers, the bandwidth and the number of channels of each packet from the bitrate and the application.

SILK codes speech at low bitrates. CELT codes music, and all signals at high bitrates.
A hybrid packet has a SILK layer below 8 kHz and a CELT layer above it.
When the layers change, a short redundant CELT frame hides the change.

The decisions are those of libopus 1.5.2 at complexity 5, without its signal analysis.
At that complexity, libopus gives the same packets, with three exceptions:

- After a change from two coded channels to one, libopus can mix two signals of different rates. This encoder uses only the correct one.
- After a hybrid or CELT packet of 40 or 60 ms that ends a stereo signal, libopus uses one channel until its reset. This encoder can use two channels again.
- For a bitrate too low to code a packet of 40 or 60 ms, this encoder always sends an empty SILK packet.

The implementation derives from `opus_encoder.c` of libopus 1.5.2.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// Opus packet encoder: mode, bandwidth, transitions and framing.
// Copyright 2010-2011 Xiph.Org Foundation, Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/audio/pcm";
import "std/opus/celt";
import "std/opus/celt_encoder";
import "std/opus/modes";
import "std/opus/packet";
import "std/opus/range";
import "std/opus/silk/analysis";
import "std/opus/silk/math";
import "std/opus/silk_encoder";

<<state>>
<<rates>>
<<stereo width>>
<<bandwidth>>
<<decision>>
<<filters>>
<<fades>>
<<silk layer>>
<<celt layer>>
<<frame>>
<<packet>>
```

## State

```fern
<<state>>=
// `Voice` prefers SILK and removes the band below the voice. `Audio`
// prefers CELT. `LowDelay` uses only CELT, with 4 ms less delay.
pub enum Application { Voice, Audio, LowDelay }

// `constant` gives each packet the same size. A `loss_percent` above 0
// with `redundant` puts copies of the speech in the next packet.
pub struct Settings { application: Application, channels: i32, bitrate: i32, constant: boolean, loss_percent: i32, redundant: boolean }

const NONE: i32 = 0;

const SILK: i32 = 1;

const HYBRID: i32 = 2;

const CELT: i32 = 3;

const HISTORY: i32 = 480;

// The level of each channel, their product, and the width that follows.
struct Width { left: f32, both: f32, right: f32, smooth: f32, peak: f32 }

// `delay` has the last 10 ms of filtered input. The fields from `mode`
// describe the packet, and the `previous_` fields the last one.
pub struct Encoder {
  settings: Settings,
  silk: silk_encoder.Encoder,
  celt: celt_encoder.Encoder,
  report: silk_encoder.Report,
  delay: f32[],
  filter: f32[],
  high_pass_q15: i32,
  width: Width,
  width_q14: i32,
  high_gain: f32,
  mode: i32,
  bandwidth: i32,
  auto_bandwidth: i32,
  coded_channels: i32,
  to_mono: boolean,
  redundant: boolean,
  can_switch: boolean,
  switched: boolean,
  previous_mode: i32,
  previous_channels: i32,
  final_range: u32,
}

pub struct Encoded { encoder: Encoder, packet: u8[] }

function valid(s: Settings): boolean {
  return s.bitrate >= 6000 && s.bitrate <= 510000 && s.loss_percent >= 0 && s.loss_percent <= 100;
}

// The encoder with other settings from the next packet. The application
// and the number of channels stay.
pub function configured(own st: Encoder, settings: Settings): Result[Encoder, pcm.AudioError] {
  if (!valid(settings)) {
    return Err(pcm.Unsupported);
  }
  let next = Settings { ...settings, application: st.settings.application, channels: st.settings.channels };
  return Ok(Encoder { ...st, settings: next, celt: celt_encoder.Encoder { ...st.celt, loss_rate: settings.loss_percent } });
}

pub function encoder(settings: Settings): Result[Encoder, pcm.AudioError] {
  let channels = settings.channels;
  if (channels != 1 && channels != 2 || !valid(settings)) {
    return Err(pcm.Unsupported);
  }
  return Ok(Encoder {
    settings: settings, silk: silk_encoder.encoder()?,
    celt: celt_encoder.Encoder { ...celt_encoder.new_encoder(channels), loss_rate: settings.loss_percent },
    report: silk_encoder.Report { bytes: 0, rate: 0, switch_ready: false, allows_switch: false, full_band: false, stereo_width_q14: 0, voiced: false, offset_q10: 0 },
    delay: zeros(HISTORY * channels), filter: zeros(4), high_pass_q15: math.lin2log(60) << 8,
    width: Width { left: 0.0f32, both: 0.0f32, right: 0.0f32, smooth: 0.0f32, peak: 0.0f32 }, width_q14: 16384, high_gain: 1.0f32,
    mode: NONE, bandwidth: packet.FULLBAND, auto_bandwidth: 0, coded_channels: channels, to_mono: false, redundant: false, can_switch: false,
    switched: false, previous_mode: NONE, previous_channels: 0, final_range: 0u32,
  });
}

function zeros(count: i32): f32[] {
  return analysis.zeros(count);
}

function min(a: i32, b: i32): i32 {
  return if (a < b) { a } else { b };
}

function max(a: i32, b: i32): i32 {
  return if (a > b) { a } else { b };
}
```

## Rates

```fern
<<rates>>=
// The bitrate that gives the same quality at 20 ms, with VBR, no loss and
// complexity 10.
function equivalent_rate(s: Settings, bitrate: i32, channels: i32, frame_rate: i32, mode: i32): i32 {
  let rate = bitrate;
  if (frame_rate > 50) {
    rate -= (40 * channels + 20) * (frame_rate - 50);
  }
  if (s.constant) {
    rate -= rate / 12;
  }
  rate = rate * 95 / 100;
  if (mode == CELT) {
    return rate;
  }
  let loss = s.loss_percent;
  return rate - rate * loss / (if (mode == NONE) { 12 * loss + 20 } else { 6 * loss + 10 });
}

// The SILK bitrate for a total bitrate per channel. The columns are 10 ms,
// 20 ms, 10 ms with copies, and 20 ms with copies.
const HYBRID_RATES: i32[][] = [
  [0, 0, 0, 0, 0], [12000, 10000, 10000, 11000, 11000], [16000, 13500, 13500, 15000, 15000], [20000, 16000, 16000, 18000, 18000],
  [24000, 18000, 18000, 21000, 21000], [32000, 22000, 22000, 28000, 28000], [64000, 38000, 38000, 50000, 50000],
];

function hybrid_silk_rate(st: Encoder, total: i32, long: boolean): i32 {
  let channels = st.coded_channels;
  let rate = total / channels;
  let column = (if (long) { 2 } else { 1 }) + (if (st.redundant) { 2 } else { 0 });
  let row = 1;
  while (row < HYBRID_RATES.len() && HYBRID_RATES[row][0] <= rate) {
    row += 1;
  }
  let below = HYBRID_RATES[row - 1];
  let silk = 0;
  if (row == HYBRID_RATES.len()) {
    silk = below[column] + (rate - below[0]) / 2;
  } else {
    let above = HYBRID_RATES[row];
    silk = (below[column] * (above[0] - rate) + above[column] * (rate - below[0])) / (above[0] - below[0]);
  }
  if (st.settings.constant) {
    silk += 100;
  }
  if (st.bandwidth == packet.SUPERWIDEBAND) {
    silk += 300;
  }
  silk *= channels;
  return if (channels == 2 && rate >= 12000) { silk - 1000 } else { silk };
}

// The size of the redundant CELT frame, or 0 when it does not fit.
function transition_bytes(max_bytes: i32, bitrate: i32, frame_rate: i32, channels: i32): i32 {
  let base = 40 * channels + 20;
  let bytes = 3 * (bitrate + base * (200 - frame_rate)) / 2 / 1600;
  let free = max_bytes * 8 - 2 * base;
  bytes = min(bytes, (free * 240 / (240 + 48000 / frame_rate) + base) / 8);
  return if (bytes > 4 + 8 * channels) { min(257, bytes) } else { 0 };
}
```

## Stereo width

A signal with a narrow stereo image needs fewer bits.

```fern
<<stereo width>>=
const TINY: f32 = 1.0e-15f32;

function root(x: f32): f32 {
  return (x as f64).sqrt() as f32;
}

function larger(a: f32, b: f32): f32 {
  return if (a > b) { a } else { b };
}

// Follows the levels of `x`, and gives the width from 0 to 1.
function follow_width(w: Width, x: [f32], frame_rate: i32): (Width, f32) {
  let left = 0.0f32;
  let both = 0.0f32;
  let right = 0.0f32;
  let i = 0;
  while (i + 7 < x.len()) {
    left += x[i] * x[i] + x[i + 2] * x[i + 2] + x[i + 4] * x[i + 4] + x[i + 6] * x[i + 6];
    both += x[i] * x[i + 1] + x[i + 2] * x[i + 3] + x[i + 4] * x[i + 5] + x[i + 6] * x[i + 7];
    right += x[i + 1] * x[i + 1] + x[i + 3] * x[i + 3] + x[i + 5] * x[i + 5] + x[i + 7] * x[i + 7];
    i += 8;
  }
  let speed = 1.0f32 - 25.0f32 / (max(50, frame_rate) as f32);
  let next = Width {
    ...w, left: larger(0.0f32, w.left + speed * (left - w.left)), both: larger(0.0f32, w.both + speed * (both - w.both)),
    right: larger(0.0f32, w.right + speed * (right - w.right)),
  };
  if (larger(next.left, next.right) > 0.0008f32) {
    let a = root(next.left);
    let b = root(next.right);
    let qa = root(a);
    let qb = root(b);
    let product = if (next.both < a * b) { next.both } else { a * b };
    let correlation = product / (TINY + a * b);
    let difference = 1.0f32 * (if (qa > qb) { qa - qb } else { qb - qa }) / (TINY + qa + qb);
    let width = root(1.0f32 - correlation * correlation) * difference;
    let smooth = next.smooth + (width - next.smooth) / (frame_rate as f32);
    next = Width { ...next, both: product, smooth: smooth, peak: larger(next.peak - 0.02f32 / (frame_rate as f32), smooth) };
  }
  let result = 20.0f32 * next.peak;
  return (next, if (result < 1.0f32) { result } else { 1.0f32 });
}
```

## Bandwidth

```fern
<<bandwidth>>=
// The lowest rate and its hysteresis for medium band to fullband.
const VOICE_BANDWIDTHS: i32[] = [9000, 700, 9000, 700, 13500, 1000, 14000, 2000];

const MUSIC_BANDWIDTHS: i32[] = [9000, 700, 9000, 700, 11000, 1000, 12000, 2000];

function voice_estimate(s: Settings): i32 {
  return match (s.application) { Voice => 115, _ => 48 };
}

// A value between `music` and `voice`.
function between(s: Settings, music: i32, voice: i32): i32 {
  let estimate = voice_estimate(s);
  return music + (estimate * estimate * (voice - music) >> 14);
}

function widest_bandwidth(st: Encoder, rate: i32): i32 {
  let bandwidth = packet.FULLBAND;
  while (bandwidth > packet.NARROWBAND) {
    let at = 2 * (bandwidth - packet.MEDIUMBAND);
    let threshold = between(st.settings, MUSIC_BANDWIDTHS[at], VOICE_BANDWIDTHS[at]);
    let hysteresis = between(st.settings, MUSIC_BANDWIDTHS[at + 1], VOICE_BANDWIDTHS[at + 1]);
    if (st.previous_mode != NONE) {
      threshold += if (st.auto_bandwidth >= bandwidth) { -hysteresis } else { hysteresis };
    }
    if (rate >= threshold) {
      break;
    }
    bandwidth -= 1;
  }
  return if (bandwidth == packet.MEDIUMBAND) { packet.WIDEBAND } else { bandwidth };
}

// The lowest rate and its hysteresis for redundant copies.
const COPY_RATES: i32[] = [12000, 1000, 14000, 1000, 16000, 1000, 20000, 1000, 22000, 1000];

// Whether the packet has copies, and the bandwidth, which can be lower to
// make space for them.
function choose_redundancy(st: Encoder, rate: i32): (boolean, i32) {
  let loss = st.settings.loss_percent;
  if (!st.settings.redundant || loss == 0 || st.mode == CELT) {
    return (false, st.bandwidth);
  }
  let bandwidth = st.bandwidth;
  while (bandwidth >= packet.NARROWBAND) {
    let at = 2 * (bandwidth - packet.NARROWBAND);
    let threshold = COPY_RATES[at] + (if (st.redundant) { -COPY_RATES[at + 1] } else { COPY_RATES[at + 1] });
    if (rate > math.smulwb(threshold * (125 - min(loss, 25)), 655)) {
      return (true, bandwidth);
    }
    if (loss <= 5) {
      return (false, bandwidth);
    }
    bandwidth -= 1;
  }
  return (false, st.bandwidth);
}
```

## Decision

```fern
<<decision>>=
// How to encode a packet. `max_bytes` is the largest packet. With
// `redundancy`, the packet has a redundant CELT frame. That frame is at
// the start of the packet with `from_celt`, and else at its end. With
// `to_celt`, the next packet uses CELT.
struct Plan { bitrate: i32, max_bytes: i32, rate: i32, redundancy: boolean, from_celt: boolean, to_celt: boolean, prefill: boolean }

function choose_channels(st: Encoder, rate: i32): i32 {
  if (st.settings.channels == 1) {
    return 1;
  }
  let threshold = between(st.settings, 17000, 19000);
  return if (rate > threshold + (if (st.coded_channels == 2) { -1000 } else { 1000 })) { 2 } else { 1 };
}

// fern-lint: allow cyclomatic-complexity
function choose_mode(st: Encoder, rate: i32, width: f32, max_bytes: i32, frame_size: i32): i32 {
  if (frame_size < 480 || max_bytes < (if (frame_size < 960) { 9000 } else { 6000 }) * frame_size / 384000) {
    return CELT;
  }
  let voice = ((1.0f32 - width) * 64000.0f32 + width * 44000.0f32) as i32;
  let music = ((1.0f32 - width) * 10000.0f32 + width * 10000.0f32) as i32;
  let threshold = between(st.settings, music, voice);
  match (st.settings.application) {
    Voice => {
      threshold += 8000;
    },
    Audio => {},
    LowDelay => {
      return CELT;
    }
  }
  if (st.previous_mode == CELT) {
    threshold -= 4000;
  } else if (st.previous_mode != NONE) {
    threshold += 4000;
  }
  if (st.settings.redundant && st.settings.loss_percent > 128 - voice_estimate(st.settings) >> 4) {
    return SILK;
  }
  return if (rate >= threshold) { CELT } else { SILK };
}

function choose_bandwidth(st: Encoder, rate: i32, max_rate: i32): i32 {
  let bandwidth = st.bandwidth;
  if (st.mode == CELT || st.previous_mode == NONE || st.report.allows_switch) {
    bandwidth = st.auto_bandwidth;
    if (st.previous_mode != NONE && st.mode != CELT && !st.report.full_band) {
      bandwidth = min(bandwidth, packet.WIDEBAND);
    }
  }
  return if (st.mode != CELT && max_rate < 15000) { min(bandwidth, packet.WIDEBAND) } else { bandwidth };
}

// fern-lint: allow cyclomatic-complexity
function decide(st: Encoder, samples: [f32], frame_size: i32, bitrate: i32, max_bytes: i32): Result[(Encoder, Plan), pcm.AudioError] {
  let s = st.settings;
  let frame_rate = 48000 / frame_size;
  let (width, amount) = if (s.channels == 2) { follow_width(st.width, samples, frame_rate) } else { (st.width, 0.0f32) };
  let coded_channels = choose_channels(st, equivalent_rate(s, bitrate, s.channels, frame_rate, NONE));
  let next = Encoder { ...st, width: width, coded_channels: coded_channels };
  let mode = choose_mode(next, equivalent_rate(s, bitrate, coded_channels, frame_rate, NONE), amount, max_bytes, frame_size);
  let changes = st.previous_mode != NONE && mode == CELT != (st.previous_mode == CELT);
  let from_celt = changes && mode != CELT;
  let to_celt = changes && mode == CELT && frame_size >= 480;
  if (to_celt) {
    mode = st.previous_mode;
  }
  let to_mono = coded_channels == 1 && st.previous_channels == 2 && !st.to_mono && mode != CELT && st.previous_mode != CELT;
  next = Encoder { ...next, mode: mode, to_mono: to_mono, coded_channels: if (to_mono) { 2 } else { coded_channels } };
  let rate = equivalent_rate(s, bitrate, next.coded_channels, frame_rate, mode);
  if (from_celt) {
    next = Encoder { ...next, silk: silk_encoder.encoder()? };
  }
  if (mode == CELT || st.previous_mode == NONE || st.report.allows_switch) {
    next = Encoder { ...next, auto_bandwidth: widest_bandwidth(next, rate) };
  }
  next = Encoder { ...next, bandwidth: choose_bandwidth(next, rate, frame_rate * max_bytes * 8) };
  let (redundant, bandwidth) = choose_redundancy(next, rate);
  if (mode == CELT && bandwidth == packet.MEDIUMBAND) {
    bandwidth = packet.WIDEBAND;
  }
  if (mode != CELT) {
    mode = if (bandwidth > packet.WIDEBAND) { HYBRID } else { SILK };
  }
  let plan = Plan { bitrate: bitrate, max_bytes: max_bytes, rate: rate, redundancy: from_celt || to_celt, from_celt: from_celt, to_celt: to_celt, prefill: from_celt };
  return Ok((Encoder { ...next, mode: mode, redundant: redundant, bandwidth: bandwidth }, plan));
}
```

## Filters

```fern
<<filters>>=
// Removes the band below `cutoff` Hz with a second-order filter.
function remove_low_band(samples: [f32], own mem: f32[], channels: i32, cutoff: i32): (f32[], f32[]) {
  let frequency = math.smulbb(2471, cutoff) / 48;
  let radius = (1 << 28) - 471 * frequency;
  let short = radius >> 6;
  let scale = 1.0f32 / 268435456.0f32;
  let a0 = math.smulww(short, math.smulww(frequency, frequency) - (2 << 22)) as f32 * scale;
  let a1 = math.smulww(short, short) as f32 * scale;
  let b0 = radius as f32 * scale;
  let b1 = (-radius << 1) as f32 * scale;
  let out: f32[] = [];
  for i in 0..samples.len() {
    let c = 2 * (i % channels);
    let x = samples[i];
    let y = mem[c] + b0 * x;
    mem = mem.with(c, mem[c + 1] - y * a0 + b1 * x);
    mem = mem.with(c + 1, -y * a1 + b0 * x + 1.0e-30f32);
    out = out.append(y);
  }
  return (out, mem);
}

// Removes the band below 3 Hz.
function remove_dc(samples: [f32], own mem: f32[], channels: i32): (f32[], f32[]) {
  let speed = 6.3f32 * 3.0f32 / 48000.0f32;
  let keep = 1.0f32 - speed;
  let out: f32[] = [];
  for i in 0..samples.len() {
    let c = 2 * (i % channels);
    let x = samples[i];
    out = out.append(x - mem[c]);
    mem = mem.with(c, speed * x + 1.0e-30f32 + keep * mem[c]);
  }
  return (out, mem);
}

function filtered(st: Encoder, samples: [f32]): (Encoder, f32[]) {
  let target = if (st.mode == CELT) { math.lin2log(60) << 8 } else { st.silk.high_pass_q15 };
  let smooth = math.smlawb(st.high_pass_q15, target - st.high_pass_q15, 983);
  let channels = st.settings.channels;
  let (out, mem) = match (st.settings.application) {
    Voice => remove_low_band(samples, analysis.part(st.filter, 0, 4), channels, math.log2lin(smooth >> 8)),
    _ => remove_dc(samples, analysis.part(st.filter, 0, 4), channels),
  };
  return (Encoder { ...st, high_pass_q15: smooth, filter: mem }, out);
}
```

## Fades

The gain changes in the first 2.5 ms.

```fern
<<fades>>=
function fade_gain(i: i32, from: f32, to: f32): f32 {
  if (i >= modes.OVERLAP) {
    return to;
  }
  let w = modes.WINDOW[i] * modes.WINDOW[i];
  return w * to + (1.0f32 - w) * from;
}

// `count` samples per channel of `x` from sample `at` get the gain.
function fade(own x: f32[], at: i32, count: i32, channels: i32, from: f32, to: f32): f32[] {
  for i in 0..count {
    let gain = fade_gain(i, from, to);
    for c in 0..channels {
      let k = (at + i) * channels + c;
      x = x.with(k, gain * x[k]);
    }
  }
  return x;
}

// The stereo image gets the width `to`.
function narrow(own x: f32[], from: f32, to: f32): f32[] {
  for i in 0..x.len() / 2 {
    let difference = fade_gain(i, 1.0f32 - from, 1.0f32 - to) * (0.5f32 * (x[2 * i] - x[2 * i + 1]));
    x = x.with(2 * i, x[2 * i] - difference).with(2 * i + 1, x[2 * i + 1] + difference);
  }
  return x;
}

function stereo_width(st: Encoder, rate: i32): i32 {
  if (st.mode == HYBRID && st.coded_channels == 2) {
    return st.report.stereo_width_q14;
  }
  if (rate > 32000) {
    return 16384;
  }
  return if (rate < 16000) { 0 } else { 16384 - 2048 * (32000 - rate) / (rate - 14000) };
}

// The input of CELT: a lower gain when CELT has few bits, and a narrower
// stereo image at low rates.
function faded(st: Encoder, own x: f32[], high_gain: f32, rate: i32): (Encoder, f32[]) {
  let channels = st.settings.channels;
  if (st.high_gain < 1.0f32 || high_gain < 1.0f32) {
    let count = (x.len() - lead(st) * channels) / channels;
    x = fade(x, 0, count, channels, st.high_gain, high_gain);
  }
  let width = stereo_width(st, rate);
  let next = Encoder { ...st, high_gain: high_gain };
  if (channels == 2 && (st.width_q14 < 16384 || width < 16384)) {
    let scale = 1.0f32 / 16384.0f32;
    let head = narrow(analysis.part(x, 0, x.len() - lead(st) * channels), st.width_q14 as f32 * scale, width as f32 * scale);
    for i in 0..head.len() {
      x = x.with(i, head[i]);
    }
    next = Encoder { ...next, width_q14: width };
  }
  return (next, x);
}

// The delay of the CELT input, in samples, which aligns it with SILK.
function lead(st: Encoder): i32 {
  return lookahead(st.settings.application) - modes.OVERLAP;
}

pub function lookahead(application: Application): i32 {
  return match (application) { LowDelay => 120, _ => 312 };
}
```

## The SILK layer

```fern
<<silk layer>>=
function to_16_bits(x: [f32]): i32[] {
  let out: i32[] = [];
  for value in x {
    let scaled = value * 32768.0f32;
    out = out.append(if (scaled >= 32767.0f32) { 32767 } else if (scaled <= -32768.0f32) { -32768 } else { analysis.nearest(scaled) });
  }
  return out;
}

// The highest internal rate, in kHz, that a small packet permits.
function largest_rate(frame_rate: i32, max_bytes: i32): i32 {
  let bits = frame_rate * max_bytes * 8;
  if (frame_rate > 50) {
    bits = bits * 2 / 3;
  }
  return if (bits < 7000) { 8 } else if (bits < 8000) { 12 } else { 16 };
}

// The most bits for the SILK layer, whose bitrate is `bitrate`.
function silk_bits(st: Encoder, max_bytes: i32, frame_size: i32, transition: i32, bitrate: i32): i32 {
  let hybrid = st.mode == HYBRID;
  let bits = (max_bytes - 1) * 8;
  if (transition >= 2) {
    bits -= transition * 8 + 1 + (if (hybrid) { 20 } else { 0 });
  }
  if (!hybrid) {
    return bits;
  }
  if (st.settings.constant) {
    let other = math.s16(max(0, bits - bitrate * frame_size / 48000));
    return max(0, bits - other * 3 / 4);
  }
  return hybrid_silk_rate(st, bits * 48000 / frame_size, frame_size == 960) * frame_size / 48000;
}

function silk_control(st: Encoder, plan: Plan, frame_size: i32, transition: i32): (silk_encoder.Control, f32) {
  let frame_rate = 48000 / frame_size;
  let hybrid = st.mode == HYBRID;
  let long = frame_size == 960;
  let target = min(plan.max_bytes - transition, plan.bitrate * frame_size / 384000) - 1;
  let total = 8 * target * frame_rate;
  let bitrate = if (hybrid) { hybrid_silk_rate(st, total, long) } else { total };
  let gain = if (hybrid) { 1.0f32 - celt.exp2(-((total - bitrate) as f32) * 0.0009765625f32) } else { 1.0f32 };
  let top = if (hybrid) { 16 } else { largest_rate(frame_rate, plan.max_bytes) };
  let rate = if (st.bandwidth == packet.NARROWBAND) { 8 } else if (st.bandwidth == packet.MEDIUMBAND) { 12 } else { 16 };
  let max_bits = silk_bits(st, plan.max_bytes, frame_size, transition, bitrate);
  let control = silk_encoder.Control {
    channels: st.settings.channels, coded_channels: st.coded_channels, duration: frame_size / 48, bitrate: bitrate, rate: min(rate, top),
    min_rate: if (hybrid) { 16 } else { 8 }, max_rate: top, max_bits: max_bits, constant: st.settings.constant && !hybrid,
    loss_percent: st.settings.loss_percent, redundant: st.redundant, can_switch: st.can_switch, to_mono: st.to_mono,
  };
  return (control, gain);
}

// Gives the SILK encoder the last input before the packet.
function prefilled(st: Encoder, control: silk_encoder.Control, keeps_rate: boolean): Result[Encoder, pcm.AudioError] {
  let channels = st.settings.channels;
  let delay = fade(analysis.part(st.delay, 0, HISTORY * channels), 168, 120, channels, 0.0f32, 1.0f32);
  for i in 0..168 * channels {
    delay = delay.with(i, 0.0f32);
  }
  let silk = silk_encoder.prefill(st.silk, control, to_16_bits(delay), keeps_rate)?;
  return Ok(Encoder { ...st, silk: silk, delay: delay, can_switch: false });
}
```

## The CELT layer

```fern
<<celt layer>>=
function with_layout(st: Encoder, bandwidth: i32): celt_encoder.Encoder {
  let end = if (bandwidth == packet.NARROWBAND) { 13 } else if (bandwidth <= packet.WIDEBAND) { 17 } else if (bandwidth == packet.SUPERWIDEBAND) { 19 } else { 21 };
  let next = celt_encoder.Encoder { ...st.celt, end: end, stream_channels: st.coded_channels, bitrate: celt_encoder.BITRATE_MAX };
  return if (st.mode == SILK) { next } else { independent(next, false) };
}

// With `on`, the next frame does not use the frames before it.
function independent(own c: celt_encoder.Encoder, on: boolean): celt_encoder.Encoder {
  return celt_encoder.Encoder { ...c, force_intra: on, disable_pf: on };
}

// A CELT frame of its own with exactly `bytes` bytes, over all bands.
function short_frame(own c: celt_encoder.Encoder, x: [f32], bytes: i32): celt_encoder.Encoded {
  let count = x.len() / c.channels;
  return celt_encoder.encode(celt_encoder.Encoder { ...c, start: 0, vbr: false, bitrate: celt_encoder.BITRATE_MAX }, x, count, bytes);
}

// The settings of the CELT layer of the packet.
function main_settings(own c: celt_encoder.Encoder, st: Encoder, bitrate: i32, silk_rate: i32): celt_encoder.Encoder {
  let hybrid = st.mode == HYBRID;
  let next = celt_encoder.Encoder { ...c, start: if (hybrid) { 17 } else { 0 }, vbr: !st.settings.constant };
  if (st.settings.constant) {
    return next;
  }
  let rate = min(if (hybrid) { bitrate - silk_rate } else { bitrate }, 260000 * st.settings.channels);
  return celt_encoder.Encoder { ...next, bitrate: rate, constrained_vbr: !hybrid };
}

// The history before the first CELT frame after another mode.
function warmed(own c: celt_encoder.Encoder, history: [f32]): celt_encoder.Encoder {
  let done = celt_encoder.encode(celt_encoder.reset(c), history, 120, 2);
  return independent(done.st, true);
}
```

## Frame

```fern
<<frame>>=
// The data of one frame after its TOC byte.
struct Frame { encoder: Encoder, toc: u8, data: u8[] }

function toc_byte(mode: i32, frame_size: i32, bandwidth: i32, channels: i32): u8 {
  let period = 0;
  while (120 << period < frame_size) {
    period += 1;
  }
  let stereo = if (channels == 2) { 4 } else { 0 };
  if (mode == SILK) {
    let duration = if (frame_size == 2880) { 3 } else { period - 2 };
    return (bandwidth - packet.NARROWBAND << 5 | duration << 3 | stereo) as u8;
  }
  if (mode == CELT) {
    return (128 | max(0, bandwidth - packet.MEDIUMBAND) << 5 | period << 3 | stereo) as u8;
  }
  return (96 | bandwidth - packet.SUPERWIDEBAND << 4 | period - 2 << 3 | stereo) as u8;
}

function joined(own a: u8[], b: [u8]): u8[] {
  for value in b {
    a = a.append(value);
  }
  return a;
}

// The SILK data of a frame, and what it changes for the CELT layer:
// the bandwidth, the gain and the size of the redundant frame.
struct Speech { encoder: Encoder, range: range.Encoder, rate: i32, gain: f32, bandwidth: i32, transition: i32, from_celt: boolean }

function speech_bandwidth(rate: i32): i32 {
  return if (rate == 8) { packet.NARROWBAND } else if (rate == 12) { packet.MEDIUMBAND } else { packet.WIDEBAND };
}

// fern-lint: allow cyclomatic-complexity
function encode_silk(st: Encoder, plan: Plan, x: [f32], last: boolean): Result[Speech, pcm.AudioError] {
  let e = range.encoder(plan.max_bytes - 1);
  let current = Encoder { ...st, switched: false };
  if (st.mode == CELT) {
    return Ok(Speech { encoder: current, range: e, rate: 0, gain: 1.0f32, bandwidth: st.bandwidth, transition: 0, from_celt: false });
  }
  let frame_size = x.len() / st.settings.channels;
  let changes = plan.redundancy || st.switched;
  let bytes = transition_bytes(plan.max_bytes, plan.bitrate, 48000 / frame_size, st.coded_channels);
  let (control, gain) = silk_control(st, plan, frame_size, if (changes) { bytes } else { 0 });
  if (plan.prefill || st.switched) {
    current = prefilled(current, control, st.switched)?;
  }
  let done = silk_encoder.encode(current.silk, e, silk_encoder.Control { ...control, can_switch: current.can_switch }, to_16_bits(x))?;
  let can_switch = done.report.switch_ready && last;
  return Ok(Speech {
    encoder: Encoder { ...current, silk: done.encoder, report: done.report, can_switch: can_switch, switched: can_switch },
    range: done.range, rate: control.bitrate, gain: gain, bandwidth: if (st.mode == SILK) { speech_bandwidth(done.report.rate) } else { st.bandwidth },
    transition: if (changes || can_switch) { bytes } else { 0 }, from_celt: (plan.from_celt || st.switched) && !can_switch,
  });
}

// Writes the flags of the redundant CELT frame, and gives its size.
function encode_transition(st: Encoder, own e: range.Encoder, space: i32, bytes: i32, from_celt: boolean): (range.Encoder, i32) {
  let hybrid = st.mode == HYBRID;
  if (st.mode == CELT || e.tell() + 17 + (if (hybrid) { 20 } else { 0 }) > 8 * space) {
    return (e, 0);
  }
  if (hybrid) {
    e = e.bit_logp(bytes > 0, 12);
  }
  if (bytes == 0) {
    return (e, 0);
  }
  e = e.bit_logp(from_celt, 1);
  let free = space - (e.tell() + (if (hybrid) { 18 } else { 7 }) >> 3);
  let size = min(257, max(2, min(free, bytes)));
  if (hybrid) {
    e = e.uint((size - 2) as u32, 256u32);
  }
  return (e, size);
}

// The first or the last samples of the packet as a redundant CELT frame.
struct Transition { celt: celt_encoder.Encoder, data: u8[], range: u32 }

function first_transition(own c: celt_encoder.Encoder, x: [f32], bytes: i32): Transition {
  let count = 240 * c.channels;
  let done = short_frame(c, x[0:count], bytes);
  let final = done.st.rng;
  return Transition { celt: celt_encoder.reset(done.st), data: done.packet, range: final };
}

function last_transition(own c: celt_encoder.Encoder, x: [f32], bytes: i32): Transition {
  let channels = c.channels;
  let count = x.len();
  let warm = short_frame(independent(celt_encoder.reset(c), true), x[count - 360 * channels:count - 240 * channels], 2);
  let done = short_frame(warm.st, x[count - 240 * channels:count], bytes);
  let final = done.st.rng;
  return Transition { celt: done.st, data: done.packet, range: final };
}

// The data without the zeros at its end, which the decoder adds.
function trimmed(own data: u8[]): u8[] {
  let count = data.len();
  while (count > 2 && data[count - 1] == 0u8) {
    count -= 1;
  }
  return data.truncate(count);
}

// The data of the frame after the TOC byte, without the redundant frame.
struct Layer { celt: celt_encoder.Encoder, data: u8[], range: u32, error: boolean }

function encode_celt(st: Encoder, own c: celt_encoder.Encoder, own e: range.Encoder, x: [f32], history: [f32], bytes: i32): Layer {
  if (st.mode != st.previous_mode && st.previous_mode != NONE) {
    c = warmed(c, history);
  }
  if (e.tell() > 8 * bytes) {
    return Layer { celt: c, data: [], range: 0u32, error: true };
  }
  if (st.mode == HYBRID) {
    e = e.shrink(bytes);
  }
  let done = celt_encoder.encode_with(c, e, x, x.len() / st.settings.channels, bytes);
  let final = done.st.rng;
  return Layer { celt: done.st, data: done.packet, range: final, error: done.error != 0 };
}

function encode_layer(st: Encoder, own c: celt_encoder.Encoder, own e: range.Encoder, x: [f32], history: [f32], space: i32, size: i32, trims: boolean): Layer {
  if (st.mode != SILK) {
    return encode_celt(st, c, e, x, history, space - size);
  }
  let used = e.tell();
  let final = e.rng;
  if (used > 8 * space) {
    return Layer { celt: c, data: [], range: 0u32, error: true };
  }
  let data = e.shrink(used + 7 >> 3).done().bytes();
  return Layer { celt: c, data: if (trims) { trimmed(data) } else { data }, range: final, error: false };
}

// The data of the frame, with the redundant frame of `size` bytes.
function encode_layers(st: Encoder, own c: celt_encoder.Encoder, s: Speech, own e: range.Encoder, x: [f32], history: [f32], space: i32, size: i32, bitrate: i32): Layer {
  let extra: u8[] = [];
  let extra_range = 0u32;
  c = celt_encoder.Encoder { ...c, silk_voiced: st.report.voiced, silk_offset: st.report.offset_q10 };
  if (size > 0 && s.from_celt) {
    let Transition { celt, data, range: first } = first_transition(c, x, size);
    c = celt;
    extra = data;
    extra_range = first;
  }
  let main = encode_layer(st, main_settings(c, st, bitrate, s.rate), e, x, history, space, size, size == 0);
  if (main.error) {
    return Layer { ...main, data: [0u8] };
  }
  let Layer { celt: next, data: out, range: final, error: _ } = main;
  if (size > 0 && !s.from_celt) {
    let Transition { celt, data, range: end } = last_transition(next, x, size);
    next = celt;
    extra = data;
    extra_range = end;
  }
  return Layer { celt: next, data: joined(out, extra), range: final ^ extra_range, error: false };
}

// One frame. `last` is false for a frame that is not the last one of its
// packet.
function encode_frame(st: Encoder, plan: Plan, samples: [f32], last: boolean): Result[Frame, pcm.AudioError] {
  let channels = st.settings.channels;
  let (current, fresh) = filtered(st, samples);
  let early = analysis.part(st.delay, (HISTORY - lead(st)) * channels, lead(st) * channels);
  let speech = encode_silk(current, plan, fresh, last)?;
  current = speech.encoder;
  let history = analysis.part(current.delay, (HISTORY - lead(st) - 120) * channels, 120 * channels);
  let all = appended(analysis.part(current.delay, 0, HISTORY * channels), fresh);
  let delay = analysis.part(all, samples.len(), HISTORY * channels);
  let (level, input) = faded(current, appended(early, fresh), speech.gain, plan.rate);
  let space = plan.max_bytes - 1;
  let (e, size) = encode_transition(level, range.Encoder { ...speech.range }, space, speech.transition, speech.from_celt);
  let coded = encode_layers(level, with_layout(level, speech.bandwidth), speech, e, input[0:samples.len()], history, space, size, plan.bitrate);
  if (coded.error && st.mode == CELT) {
    return Err(pcm.Header);
  }
  let next = Encoder {
    ...level, celt: coded.celt, delay: delay, switched: level.switched && size > 0, previous_mode: if (plan.to_celt) {
      CELT
    } else { st.mode },
    previous_channels: st.coded_channels, final_range: coded.range,
  };
  return Ok(Frame { encoder: next, toc: toc_byte(st.mode, samples.len() / channels, speech.bandwidth, st.coded_channels), data: coded.data });
}

function appended(own a: f32[], b: [f32]): f32[] {
  for value in b {
    a = a.append(value);
  }
  return a;
}
```

## Packet

```fern
<<packet>>=
function framed(toc: u8, frames: [u8[]], max_bytes: i32, pad: boolean): Result[u8[], pcm.AudioError] {
  return match (packet.write(toc, frames, max_bytes, pad)) { Ok(bytes) => Ok(bytes), Err(_) => Err(pcm.Limit) };
}

// A packet without data, for a bitrate that is too low. The decoder hides
// it as a loss.
function empty_packet(st: Encoder, frame_size: i32, max_bytes: i32): Result[Encoded, pcm.AudioError] {
  let mode = if (frame_size < 480) { CELT } else if (st.mode == NONE || frame_size > 960) { SILK } else { st.mode };
  let bandwidth = if (mode == SILK) { min(st.bandwidth, packet.WIDEBAND) } else { st.bandwidth };
  let toc = toc_byte(mode, frame_size, bandwidth, st.coded_channels);
  let bytes = framed(toc, [[]], max_bytes, st.settings.constant)?;
  return Ok(Encoded { encoder: Encoder { ...st, final_range: 0u32 }, packet: bytes });
}

// CELT and hybrid frames have at most 20 ms, so a longer packet has more
// than one frame.
// fern-lint: allow cyclomatic-complexity
function encode_frames(st: Encoder, plan: Plan, samples: [f32], limit: i32): Result[Encoded, pcm.AudioError] {
  let step = 960 * st.settings.channels;
  let count = samples.len() / step;
  let total = count + limit - (if (count == 2) { 3 } else { 2 + (count - 1) * 2 });
  let current = Encoder { ...st, to_mono: false };
  let frames: u8[][] = [];
  let toc = 0u8;
  let used = 0;
  for i in 0..count {
    let last = i == count - 1;
    let to_celt = plan.to_celt && last;
    let largest = min(total - used, min(3 * plan.bitrate / 1200, total / count));
    let frame_plan = Plan { ...plan, max_bytes: largest, redundancy: plan.redundancy && (to_celt || !plan.to_celt && i == 0), to_celt: to_celt };
    let done = encode_frame(current, frame_plan, samples[i * step:(i + 1) * step], last)?;
    current = done.encoder;
    if (i == 0) {
      toc = done.toc;
    }
    used += if (st.settings.constant) { largest } else { done.data.len() + 1 };
    frames = frames.append(done.data);
  }
  let bytes = framed(toc, frames, limit, st.settings.constant)?;
  return Ok(Encoded { encoder: Encoder { ...current, to_mono: st.to_mono }, packet: bytes });
}

// Encodes 2.5, 5, 10, 20, 40, or 60 ms of interleaved `samples` from -1 to
// 1 in one packet of at most `max_bytes` bytes.
// fern-lint: allow cyclomatic-complexity
pub function encode(st: Encoder, samples: [f32], frame_size: i32, max_bytes: i32): Result[Encoded, pcm.AudioError] {
  let s = st.settings;
  let bitrate = min(s.bitrate, 300000 * s.channels);
  let limit = max_bytes;
  let frame_rate = 48000 / frame_size;
  if (s.constant) {
    let rate12 = 12 * 48000 / frame_size;
    limit = min((12 * bitrate / 8 + rate12 / 2) / rate12, min(1276, max_bytes));
    bitrate = limit * rate12 * 8 / 12;
  }
  let largest = min(1276, limit);
  if (largest < 3 || bitrate < 24 * frame_rate || frame_rate < 50 && (largest * frame_rate < 300 || bitrate < 2400)) {
    return empty_packet(st, frame_size, max(1, largest));
  }
  let (next, plan) = decide(st, samples, frame_size, bitrate, largest)?;
  if (frame_size > 960 && next.mode != SILK) {
    return encode_frames(next, plan, samples, limit);
  }
  let done = encode_frame(next, plan, samples, true)?;
  let bytes = framed(done.toc, [done.data], largest, s.constant)?;
  return Ok(Encoded { encoder: done.encoder, packet: bytes });
}
```
