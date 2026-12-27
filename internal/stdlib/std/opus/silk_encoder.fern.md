# The SILK encoder

This module encodes one packet of the SILK layer from 48 kHz PCM.
It converts the input to the internal rate, splits stereo input into a mid and a side channel, and gives each frame its bits.
It also writes the redundant copies that let a decoder recover a lost packet.

The input has 16-bit samples in `i32` values, with interleaved channels.
A packet has 10, 20, 40, or 60 ms. The internal rate is 8, 12, or 16 kHz.
The settings are those of complexity 5 of libopus.

`Control` has the requests of the Opus layer for one packet. `Report` has the results that this layer needs.

The implementation derives from `enc_API.c`, `control_codec.c`, `control_audio_bandwidth.c`, `control_SNR.c` and `HP_variable_cutoff.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK packet encoder with stereo, rate control and redundancy.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/audio/pcm";
import "std/opus/range";
import "std/opus/silk/analysis";
import "std/opus/silk/entropy";
import "std/opus/silk/frame";
import "std/opus/silk/math";
import "std/opus/silk/resample";
import "std/opus/silk/stereo";
import "std/opus/silk/tables";

<<state>>
<<rate table>>
<<bandwidth>>
<<setup>>
<<input>>
<<redundancy>>
<<high pass>>
<<target>>
<<frames>>
<<encode>>
```

## State

```fern
<<state>>=
// One coded channel. A `rate` of 0 means that the channel has no internal
// rate yet, and `saved_rate` is then the rate before the reset, or 0.
// `copies` holds the redundant copy of each frame, or nothing.
// `had_copies` means that the packet holds copies of the previous one.
struct Side {
  rate: i32,
  saved_rate: i32,
  coder: frame.Channel,
  resampler: resample.State,
  speech: boolean[],
  copies: entropy.Indices[][],
  had_copies: boolean,
  redundant: boolean,
  gain_increase: i32,
  redundancy_gain: i32,
}

// The history of the encoder. `high_pass_q15` is the smoothed logarithm of
// the pitch frequency.
pub struct Encoder {
  sides: Side[],
  coded_channels: i32,
  previous_channels: i32,
  duration: i32,
  splitter: stereo.Splitter,
  weights: stereo.Weights[],
  only_mid: boolean[],
  previous_only_mid: boolean,
  redundancy_bits: i32,
  excess_bits: i32,
  since_switch: i32,
  allows_switch: boolean,
  high_pass_q15: i32,
}

// `rate` is the internal rate in kHz that the packet asks for. The bitrate
// is for all channels. With `can_switch`, the Opus layer can hide a change
// of the internal rate.
pub struct Control {
  channels: i32,
  coded_channels: i32,
  duration: i32,
  bitrate: i32,
  rate: i32,
  min_rate: i32,
  max_rate: i32,
  max_bits: i32,
  constant: boolean,
  loss_percent: i32,
  redundant: boolean,
  can_switch: boolean,
  to_mono: boolean,
}

// `bytes` is the size of the SILK data. With `switch_ready`, the encoder
// waits for `can_switch` before it changes the internal rate.
// `offset_q10` is the quantization offset of the last frame.
pub struct Report { bytes: i32, rate: i32, switch_ready: boolean, allows_switch: boolean, full_band: boolean, stereo_width_q14: i32, voiced: boolean, offset_q10: i32 }

pub struct Encoded { encoder: Encoder, range: range.Encoder, report: Report }

function side(): Result[Side, pcm.AudioError] {
  return Ok(Side {
    rate: 0, saved_rate: 0, coder: frame.channel(16, 4), resampler: resample.input_resampler(16)?, speech: [],
    copies: [], had_copies: false, redundant: false, gain_increase: 0, redundancy_gain: 0,
  });
}

// The logarithm in Q7 of 60 Hz.
function lowest_frequency(): i32 {
  return math.lin2log(3932160) - 2048;
}

pub function encoder(): Result[Encoder, pcm.AudioError] {
  let weights = stereo.Weights { joint: 0, step0: 0, level0: 0, step1: 0, level1: 0 };
  return Ok(Encoder {
    sides: [side()?, side()?], coded_channels: 1, previous_channels: 0, duration: 0,
    splitter: stereo.Splitter { ...stereo.splitter(), amplitudes: [0, 0, 0, 0], smooth_width_q14: 0 },
    weights: [weights, weights, weights], only_mid: [false, false, false], previous_only_mid: false, redundancy_bits: 0, excess_bits: 0,
    since_switch: 0, allows_switch: false, high_pass_q15: lowest_frequency() << 8,
  });
}
```

## Target ratio

Each table gives the target ratio of signal to noise, in units of 21/128 dB, for each step of 400 bit/s.

```fern
<<rate table>>=
const NARROW_SNR: u8[] = [
  0, 15, 39, 52, 61, 68, 74, 79, 84, 88, 92, 95, 99, 102, 105, 108, 111, 114, 117, 119,
  122, 124, 126, 129, 131, 133, 135, 137, 139, 142, 143, 145, 147, 149, 151, 153, 155, 157, 158, 160,
  162, 163, 165, 167, 168, 170, 171, 173, 174, 176, 177, 179, 180, 182, 183, 185, 186, 187, 189, 190,
  192, 193, 194, 196, 197, 199, 200, 201, 203, 204, 205, 207, 208, 209, 211, 212, 213, 215, 216, 217,
  219, 220, 221, 223, 224, 225, 227, 228, 230, 231, 232, 234, 235, 236, 238, 239, 241, 242, 243, 245,
  246, 248, 249, 250, 252, 253, 255,
];

const MEDIUM_SNR: u8[] = [
  0, 0, 28, 43, 52, 59, 65, 70, 74, 78, 81, 85, 87, 90, 93, 95, 98, 100, 102, 105,
  107, 109, 111, 113, 115, 116, 118, 120, 122, 123, 125, 127, 128, 130, 131, 133, 134, 136, 137, 138,
  140, 141, 143, 144, 145, 147, 148, 149, 151, 152, 153, 154, 156, 157, 158, 159, 160, 162, 163, 164,
  165, 166, 167, 168, 169, 171, 172, 173, 174, 175, 176, 177, 178, 179, 180, 181, 182, 183, 184, 185,
  186, 187, 188, 188, 189, 190, 191, 192, 193, 194, 195, 196, 197, 198, 199, 200, 201, 202, 203, 203,
  204, 205, 206, 207, 208, 209, 210, 211, 212, 213, 214, 214, 215, 216, 217, 218, 219, 220, 221, 222,
  223, 224, 224, 225, 226, 227, 228, 229, 230, 231, 232, 233, 234, 235, 236, 236, 237, 238, 239, 240,
  241, 242, 243, 244, 245, 246, 247, 248, 249, 250, 251, 252, 253, 254, 255,
];

const WIDE_SNR: u8[] = [
  0, 0, 0, 8, 29, 41, 49, 56, 62, 66, 70, 74, 77, 80, 83, 86, 88, 91, 93, 95,
  97, 99, 101, 103, 105, 107, 108, 110, 112, 113, 115, 116, 118, 119, 121, 122, 123, 125, 126, 127,
  129, 130, 131, 132, 134, 135, 136, 137, 138, 140, 141, 142, 143, 144, 145, 146, 147, 148, 149, 150,
  151, 152, 153, 154, 156, 157, 158, 159, 159, 160, 161, 162, 163, 164, 165, 166, 167, 168, 169, 170,
  171, 171, 172, 173, 174, 175, 176, 177, 177, 178, 179, 180, 181, 181, 182, 183, 184, 185, 185, 186,
  187, 188, 189, 189, 190, 191, 192, 192, 193, 194, 195, 195, 196, 197, 198, 198, 199, 200, 200, 201,
  202, 203, 203, 204, 205, 206, 206, 207, 208, 209, 209, 210, 211, 211, 212, 213, 214, 214, 215, 216,
  216, 217, 218, 219, 219, 220, 221, 221, 222, 223, 224, 224, 225, 226, 226, 227, 228, 229, 229, 230,
  231, 232, 232, 233, 234, 234, 235, 236, 237, 237, 238, 239, 240, 240, 241, 242, 243, 243, 244, 245,
  246, 246, 247, 248, 249, 249, 250, 251, 252, 253, 255,
];

// The target ratio of signal to noise in Q7 dB for `bitrate`.
function target_snr(bitrate: i32, rate: i32, subframes: i32): i32 {
  let table = if (rate == 8) { NARROW_SNR } else if (rate == 12) { MEDIUM_SNR } else { WIDE_SNR };
  let value = if (subframes == 2) { bitrate - 2000 - rate / 16 } else { bitrate };
  let at = (value + 200) / 400 - 10;
  if (at <= 0) {
    return 0;
  }
  return table[if (at < table.len()) { at } else { table.len() - 1 }] as i32 * 21;
}
```

## Bandwidth

A change of the internal rate happens in a quiet part of the signal.
The low-pass filter of the frame encoder first removes the upper band.

```fern
<<bandwidth>>=
struct Bandwidth { rate: i32, low_pass: frame.LowPass, switch_ready: boolean, max_bits: i32 }

function reduced_bits(b: Bandwidth, duration: i32): i32 {
  return b.max_bits - b.max_bits * 5 / (duration + 5);
}

// The next lower rate.
function lower(b: Bandwidth, c: Control): Bandwidth {
  let filter = b.low_pass;
  if (filter.step == 0) {
    filter = frame.LowPass { step: 0, position: frame.TRANSITION_FRAMES, s0: 0, s1: 0 };
  }
  if (c.can_switch) {
    return Bandwidth { ...b, rate: if (b.rate == 16) { 12 } else { 8 }, low_pass: frame.LowPass { ...filter, step: 0 } };
  }
  if (filter.position <= 0) {
    return Bandwidth { ...b, low_pass: filter, switch_ready: true, max_bits: reduced_bits(b, c.duration) };
  }
  return Bandwidth { ...b, low_pass: frame.LowPass { ...filter, step: -2 } };
}

// The next higher rate.
function higher(b: Bandwidth, c: Control): Bandwidth {
  if (c.can_switch) {
    return Bandwidth { ...b, rate: if (b.rate == 8) { 12 } else { 16 }, low_pass: frame.LowPass { step: 1, position: 0, s0: 0, s1: 0 } };
  }
  if (b.low_pass.step == 0) {
    return Bandwidth { ...b, switch_ready: true, max_bits: reduced_bits(b, c.duration) };
  }
  return Bandwidth { ...b, low_pass: frame.LowPass { ...b.low_pass, step: 1 } };
}

// fern-lint: allow cyclomatic-complexity
function choose_bandwidth(st: Side, c: Control, allows_switch: boolean, switch_ready: boolean, max_bits: i32): Bandwidth {
  let rate = if (st.rate == 0) { st.saved_rate } else { st.rate };
  let b = Bandwidth { rate: rate, low_pass: st.coder.low_pass, switch_ready: switch_ready, max_bits: max_bits };
  if (rate == 0) {
    return Bandwidth { ...b, rate: c.rate };
  }
  if (rate > c.max_rate || rate < c.min_rate) {
    return Bandwidth { ...b, rate: if (c.max_rate > c.min_rate) { c.max_rate } else { c.min_rate } };
  }
  if (b.low_pass.position >= frame.TRANSITION_FRAMES) {
    b = Bandwidth { ...b, low_pass: frame.LowPass { ...b.low_pass, step: 0 } };
  }
  if (!allows_switch && !c.can_switch) {
    return b;
  }
  if (rate > c.rate) {
    return lower(b, c);
  }
  if (rate < c.rate) {
    return higher(b, c);
  }
  if (b.low_pass.step < 0) {
    return Bandwidth { ...b, low_pass: frame.LowPass { ...b.low_pass, step: 1 } };
  }
  return b;
}
```

## Setup

```fern
<<setup>>=
function subframes(duration: i32): i32 {
  return if (duration == 10) { 2 } else { 4 };
}

function frame_count(duration: i32): i32 {
  return if (duration == 10) { 1 } else { duration / 20 };
}

function resampled(state: resample.State, input: [i32]): Result[(resample.State, i32[]), pcm.AudioError] {
  let count = input.len() / state.input_rate * state.output_rate;
  return resample.process_into(resample.State { ...state }, input, pcm.zeros(count));
}

// The channel at a new internal rate, with its last samples at that rate.
// fern-lint: allow cyclomatic-complexity
function change_rate(st: Side, rate: i32): Result[Side, pcm.AudioError] {
  if (st.rate == 0) {
    let fresh = frame.restart(st.coder, rate, analysis.zeros(25 * rate));
    return Ok(Side { ...st, rate: rate, coder: fresh, resampler: resample.input_resampler(rate)? });
  }
  let old: i32[] = [];
  for value in st.coder.samples {
    old = old.append(math.sat16(analysis.nearest(value)));
  }
  // libopus also filters the last frame again when a frame has 20 ms.
  if (st.coder.subframes == 4) {
    for i in 5 * st.rate..25 * st.rate {
      old = old.append(old[i]);
    }
  }
  let (_, wide) = resampled(resample.resampler(st.rate, 48)?, old)?;
  let (resampler, narrow) = resampled(resample.input_resampler(rate)?, wide)?;
  let samples: f32[] = [];
  for i in 0..25 * rate {
    samples = samples.append(narrow[i] as f32);
  }
  return Ok(Side { ...st, rate: rate, coder: frame.restart(st.coder, rate, samples), resampler: resampler });
}

// The settings of a channel for one packet. `forced_rate` is the internal
// rate of the mid channel, or 0.
function set_up(st: Side, c: Control, b: Bandwidth, forced_rate: i32): Result[Side, pcm.AudioError] {
  let rate = if (forced_rate == 0) { b.rate } else { forced_rate };
  let next = Side { ...st, coder: frame.Channel { ...st.coder, low_pass: b.low_pass } };
  if (rate != st.rate) {
    next = change_rate(next, rate)?;
  }
  let increase = 7;
  if (st.redundant) {
    increase = 7 - math.smulwb(c.loss_percent, 13107);
    if (increase < 3) {
      increase = 3;
    }
  }
  return Ok(Side {
    ...next, coder: frame.Channel { ...next.coder, subframes: subframes(c.duration) }, speech: [],
    redundant: c.redundant, gain_increase: if (c.redundant) { increase } else { st.gain_increase },
  });
}
```

## Input

```fern
<<input>>=
// The channel `at` of interleaved `input`, or the mean of two channels
// when `at` is -1.
function channel_input(input: [i32], channels: i32, at: i32): i32[] {
  let out: i32[] = [];
  for i in 0..input.len() / channels {
    out = out.append(if (at < 0) { math.rshift_round32(input[2 * i] + input[2 * i + 1], 1) } else { input[i * channels + at] });
  }
  return out;
}

function resample_side(own sides: Side[], at: i32, input: [i32]): Result[(Side[], i32[]), pcm.AudioError] {
  let (state, samples) = resampled(sides[at].resampler, input)?;
  return Ok((sides.with(at, Side { ...sides[at], resampler: state }), samples));
}

// The two input channels, or one channel twice, at the internal rate.
// After a change to one coded channel, the first frame mixes both filters.
// libopus mixes them also at two different rates, which gives noise.
// fern-lint: allow cyclomatic-complexity
function take_input(st: Encoder, c: Control, input: [i32], first: boolean): Result[(Side[], i32[], i32[]), pcm.AudioError] {
  let sides = st.sides;
  if (c.coded_channels == 2) {
    if (first && st.previous_channels == 1) {
      sides = sides.with(1, Side { ...sides[1], resampler: sides[0].resampler });
    }
    let (a, left) = resample_side(sides, 0, channel_input(input, 2, 0))?;
    let (b, right) = resample_side(a, 1, channel_input(input, 2, 1))?;
    return Ok((b, left, right));
  }
  let mixed = channel_input(input, c.channels, if (c.channels == 2) { -1 } else { 0 });
  let mixes = c.channels == 2 && first && st.previous_channels == 2 && sides[1].rate == sides[0].rate;
  let (next, samples) = resample_side(sides, 0, mixed)?;
  if (!mixes) {
    return Ok((next, samples, []));
  }
  let (last, other) = resample_side(next, 1, mixed)?;
  let mean: i32[] = [];
  for i in 0..samples.len() {
    mean = mean.append(samples[i] + other[i] >> 1);
  }
  return Ok((last, mean, []));
}
```

## Redundancy

A packet starts with the copies of the frames of the previous packet.

```fern
<<redundancy>>=
function has_copy(st: Side, at: i32): boolean {
  return at >= 0 && at < st.copies.len() && st.copies[at].len() == 1;
}

function copy_flags(st: Side): i32 {
  let flags = 0;
  for i in 0..st.copies.len() {
    if (has_copy(st, i)) {
      flags |= 1 << i;
    }
  }
  return flags;
}

function encode_copy_flags(own e: range.Encoder, flags: i32, frames: i32): range.Encoder {
  if (flags == 0 || frames == 1) {
    return e;
  }
  return e.icdf(flags - 1, if (frames == 2) { COPY_FLAGS_40_MS } else { COPY_FLAGS_60_MS }, 8);
}

const COPY_FLAGS_40_MS: u8[] = [203, 150, 0];

const COPY_FLAGS_60_MS: u8[] = [215, 195, 166, 125, 110, 82, 0];

function encode_copy(own e: range.Encoder, st: Side, at: i32): Result[(range.Encoder, Side), pcm.AudioError] {
  let x = st.copies[at][0];
  let coder = st.coder;
  let next = entropy.encode(e, x, coder.coded, coder.rate, 5 * coder.subframes, !has_copy(st, at - 1), false)?;
  let coded = entropy.History { ...coder.coded, lag: if (x.signal == 3) { x.lag } else { coder.coded.lag }, voiced: x.signal == 3 };
  return Ok((next, Side { ...st, coder: frame.Channel { ...coder, coded: coded } }));
}

// Writes the space of the header flags and the copies of each channel.
// fern-lint: allow cyclomatic-complexity
function encode_copies(st: Encoder, own e: range.Encoder, frames: i32): Result[(Encoder, range.Encoder), pcm.AudioError] {
  let channels = st.coded_channels;
  e = e.icdf(0, [(256 - (256 >> (frames + 1) * channels)) as u8, 0u8], 8);
  let start = e.tell();
  let sides = st.sides;
  for n in 0..channels {
    e = encode_copy_flags(e, copy_flags(sides[n]), frames);
  }
  for i in 0..frames {
    for n in 0..channels {
      if (!has_copy(sides[n], i)) {
        continue;
      }
      if (channels == 2 && n == 0) {
        e = stereo.encode_weights(e, st.weights[i]);
        if (!has_copy(sides[1], i)) {
          e = stereo.encode_only_mid(e, st.only_mid[i]);
        }
      }
      let (next, coded) = encode_copy(e, sides[n], i)?;
      e = next;
      sides = sides.with(n, coded);
    }
  }
  for n in 0..channels {
    sides = sides.with(n, Side { ...sides[n], had_copies: copy_flags(sides[n]) != 0, copies: [] });
  }
  let bits = e.tell() - start;
  let smooth = if (bits < 10) { 0 } else if (st.redundancy_bits < 10) { bits } else { (st.redundancy_bits + bits) / 2 };
  return Ok((Encoder { ...st, sides: sides, redundancy_bits: smooth }, e));
}
```

## High-pass filter

The Opus layer removes the band below the pitch frequency of the voice.

```fern
<<high pass>>=
function follow_pitch(st: Encoder): i32 {
  let coder = st.sides[0].coder;
  if (!coder.voiced) {
    return st.high_pass_q15;
  }
  let frequency = math.lin2log((coder.rate * 1000 << 16) / coder.lag) - 2048;
  let quality = coder.measured.quality_q15[0];
  frequency = math.smlawb(frequency, math.smulwb(-quality << 2, quality), frequency - lowest_frequency());
  let change = frequency - (st.high_pass_q15 >> 8);
  if (change < 0) {
    change *= 3;
  }
  change = math.clamp(-51, change, 51);
  let next = math.smlawb(st.high_pass_q15, math.smulbb(coder.measured.activity_q8, change), 6554);
  return math.clamp(math.lin2log(60) << 8, next, math.lin2log(100) << 8);
}
```

## Target rate

```fern
<<target>>=
// The bitrate of frame `at` of the packet. `tell` is the number of bits so
// far, and a prefill packet has none.
function target_rate(st: Encoder, c: Control, at: i32, tell: i32, prefill: boolean): i32 {
  let bits = c.bitrate * c.duration / 1000;
  if (!prefill) {
    bits -= st.redundancy_bits;
  }
  bits /= frame_count(c.duration);
  let rate = math.smulbb(bits, if (c.duration == 10) { 100 } else { 50 }) - st.excess_bits * 1000 / 500;
  if (!prefill && at > 0) {
    rate -= (tell - st.redundancy_bits - bits * at) * 1000 / 500;
  }
  return if (c.bitrate > 5000) { math.clamp(5000, rate, c.bitrate) } else { math.clamp(c.bitrate, rate, 5000) };
}

// The largest number of bits after frame `at` of `frames`.
function bit_limit(max_bits: i32, at: i32, frames: i32): i32 {
  if (frames == 2 && at == 0) {
    return max_bits * 3 / 5;
  }
  if (frames == 3 && at < 2) {
    return if (at == 0) { max_bits * 2 / 5 } else { max_bits * 3 / 4 };
  }
  return max_bits;
}
```

## Frames

```fern
<<frames>>=
// The bits, the mode and the position of the frame that a channel encodes.
struct Slot { at: i32, frames: i32, coding: i32, bitrate: i32, max_bits: i32, constant: boolean }

function encode_channel(st: Side, own e: range.Encoder, c: Control, slot: Slot, input: [i32]): Result[(Side, range.Encoder), pcm.AudioError] {
  let coder = st.coder;
  let request = frame.Request {
    coding: slot.coding, snr_db_q7: target_snr(slot.bitrate, coder.rate, coder.subframes), max_bits: slot.max_bits,
    constant_rate: slot.constant, constant_packet: c.constant, loss_percent: c.loss_percent, packet_frames: slot.frames,
    has_redundancy: st.had_copies, redundant: st.redundant, redundancy_starts: !has_copy(st, slot.at - 1),
    redundancy_gain: st.redundancy_gain, gain_increase: st.gain_increase,
  };
  let done = frame.encode(coder, e, input, request)?;
  let copies = st.copies;
  while (copies.len() < slot.at) {
    copies = copies.append([]);
  }
  return Ok((Side { ...st, coder: done.channel, copies: copies.append(done.copies), redundancy_gain: done.redundancy_gain }, done.encoder));
}

function detect(st: Side, input: [i32]): Side {
  let coder = frame.detect(frame.Channel { ...st.coder }, input);
  return Side { ...st, coder: coder, speech: st.speech.append(coder.signal != 1) };
}

// The input of each channel, and its bitrate.
struct Mixed { encoder: Encoder, range: range.Encoder, mid: i32[], side: i32[], mid_rate: i32, side_rate: i32 }

function mix_mono(st: Encoder, own e: range.Encoder, samples: [i32], bitrate: i32): Mixed {
  let count = samples.len();
  let mid = [st.splitter.mid[1]];
  for i in 0..count - 1 {
    mid = mid.append(samples[i]);
  }
  let splitter = stereo.Splitter { ...st.splitter, mid: [samples[count - 2], samples[count - 1]] };
  return Mixed { encoder: Encoder { ...st, splitter: splitter }, range: e, mid: mid, side: [], mid_rate: bitrate, side_rate: 0 };
}

// The side channel starts again after a frame without it.
function restart_side(st: Side): Side {
  let samples = analysis.part(st.coder.samples, 0, st.coder.samples.len());
  return Side { ...st, coder: frame.restart(st.coder, st.rate, samples) };
}

function mix_stereo(st: Encoder, own e: range.Encoder, c: Control, at: i32, left: [i32], right: [i32], bitrate: i32, prefill: boolean): Mixed {
  let count = left.len();
  let mid_coder = st.sides[0].coder;
  let split = stereo.split(st.splitter, left, right, bitrate, mid_coder.measured.activity_q8, c.to_mono, mid_coder.rate);
  let input = split.side[1:count + 1];
  let other = st.sides[1];
  if (split.only_mid) {
    other = Side { ...other, speech: other.speech.append(false) };
  } else {
    other = detect(if (st.previous_only_mid) { restart_side(other) } else { other }, input);
  }
  if (!prefill) {
    e = stereo.encode_weights(e, split.weights);
    if (!other.speech[at]) {
      e = stereo.encode_only_mid(e, split.only_mid);
    }
  }
  let next = Encoder { ...st, splitter: split.splitter, sides: st.sides.with(1, other), weights: st.weights.with(at, split.weights), only_mid: st.only_mid.with(at, split.only_mid) };
  let mid = copied(split.mid[1:count + 1]);
  return Mixed { encoder: next, range: e, mid: mid, side: copied(input), mid_rate: split.mid_rate, side_rate: split.side_rate };
}

function copied(x: [i32]): i32[] {
  let out: i32[] = [];
  for value in x {
    out = out.append(value);
  }
  return out;
}

// Encodes frame `at` of the packet from its 48 kHz input. A prefill frame
// only gives the encoder its history.
// fern-lint: allow cyclomatic-complexity
function encode_frame(st: Encoder, own e: range.Encoder, c: Control, at: i32, input: [i32], prefill: boolean): Result[(Encoder, range.Encoder), pcm.AudioError] {
  let frames = frame_count(c.duration);
  let (sides, left, right) = take_input(st, c, input, at == 0)?;
  let current = Encoder { ...st, sides: sides };
  if (at == 0 && !prefill) {
    let (next, coded) = encode_copies(current, e, frames)?;
    current = next;
    e = coded;
  } else if (!prefill) {
    // libopus forgets the bits of the copies after the first frame.
    current = Encoder { ...current, redundancy_bits: 0 };
  }
  current = Encoder { ...current, high_pass_q15: follow_pitch(current) };
  let bitrate = target_rate(current, c, at, e.tell(), prefill);
  let mixed = if (c.coded_channels == 2) { mix_stereo(current, e, c, at, left, right, bitrate, prefill) } else { mix_mono(current, e, left, bitrate) };
  current = mixed.encoder;
  e = mixed.range;
  current = Encoder { ...current, sides: current.sides.with(0, detect(current.sides[0], mixed.mid)) };
  let limit = bit_limit(c.max_bits, at, frames);
  let constant = c.constant && at == frames - 1;
  for n in 0..c.coded_channels {
    let shares = n == 0 && mixed.side_rate > 0;
    let slot = Slot {
      at: at, frames: frames, coding: if (at == 0) {
        frame.INDEPENDENT
      } else if (n > 0 && current.previous_only_mid) { frame.INDEPENDENT_UNSCALED } else { frame.CONDITIONAL },
      bitrate: if (n == 0) { mixed.mid_rate } else { mixed.side_rate }, max_bits: if (shares) { limit - c.max_bits / (2 * frames) } else { limit }, constant: constant && !shares,
    };
    if (slot.bitrate <= 0) {
      continue;
    }
    let samples = if (n == 0) { mixed.mid } else { mixed.side };
    let channel = current.sides[n];
    if (prefill) {
      channel = Side { ...channel, coder: frame.prefill(channel.coder, samples) };
    } else {
      let (next, coded) = encode_channel(channel, e, c, slot, samples)?;
      channel = next;
      e = coded;
    }
    current = Encoder { ...current, sides: current.sides.with(n, channel) };
  }
  return Ok((Encoder { ...current, previous_only_mid: current.only_mid[at] }, e));
}
```

## Encode

```fern
<<encode>>=
// fern-lint: allow cyclomatic-complexity
function valid(c: Control, input: [i32]): boolean {
  if (c.channels < 1 || c.channels > 2 || c.coded_channels < 1 || c.coded_channels > c.channels) {
    return false;
  }
  if (c.duration != 10 && c.duration != 20 && c.duration != 40 && c.duration != 60) {
    return false;
  }
  if (c.rate != 8 && c.rate != 12 && c.rate != 16 || c.max_bits < 0 || c.bitrate < 1) {
    return false;
  }
  return c.loss_percent >= 0 && c.loss_percent <= 100 && input.len() == 48 * c.duration * c.channels;
}

// The encoder with the settings of the packet, and the limit of its bits.
struct Ready { encoder: Encoder, max_bits: i32, switch_ready: boolean }

function start(st: Encoder, c: Control): Result[Ready, pcm.AudioError] {
  let sides = st.sides;
  let splitter = st.splitter;
  if (c.coded_channels > st.coded_channels) {
    sides = sides.with(1, side()?);
    splitter = stereo.Splitter { ...stereo.splitter(), mid: splitter.mid, silent_side: splitter.silent_side };
  }
  let changes = c.duration != st.duration || c.coded_channels != st.coded_channels;
  let max_bits = c.max_bits;
  let switch_ready = false;
  for n in 0..c.coded_channels {
    let bandwidth = choose_bandwidth(sides[n], c, st.allows_switch, switch_ready, max_bits);
    max_bits = bandwidth.max_bits;
    switch_ready = bandwidth.switch_ready;
    let next = set_up(sides[n], c, bandwidth, if (n == 0) { 0 } else { sides[0].rate })?;
    if (changes || next.coder.first) {
      next = Side { ...next, copies: [] };
    }
    sides = sides.with(n, next);
  }
  let encoder = Encoder { ...st, sides: sides, splitter: splitter, coded_channels: c.coded_channels, duration: c.duration, allows_switch: false };
  return Ok(Ready { encoder: encoder, max_bits: max_bits, switch_ready: switch_ready });
}

// The voice activity flags and the redundancy flag of each channel.
function header_flags(st: Encoder): i32 {
  let flags = 0;
  for n in 0..st.coded_channels {
    for speech in st.sides[n].speech {
      flags = flags << 1 | (if (speech) { 1 } else { 0 });
    }
    flags = flags << 1 | (if (st.sides[n].had_copies) { 1 } else { 0 });
  }
  return flags;
}

function finish(st: Encoder, c: Control, bytes: i32): Encoder {
  let excess = math.clamp(0, st.excess_bits + bytes * 8 - c.bitrate * c.duration / 1000, 10000);
  let quiet = st.sides[0].coder.measured.activity_q8 < math.smlawb(frame.SPEECH_Q8, 3188, st.since_switch);
  return Encoder { ...st, previous_channels: c.coded_channels, excess_bits: excess, allows_switch: quiet, since_switch: if (quiet) { 0 } else { st.since_switch + c.duration } };
}

function report(st: Encoder, c: Control, bytes: i32, switch_ready: boolean): Report {
  let coder = st.sides[0].coder;
  let voiced = coder.signal == 3;
  return Report {
    bytes: bytes, rate: coder.rate, switch_ready: switch_ready, allows_switch: st.allows_switch, full_band: coder.rate == 16 && coder.low_pass.step == 0,
    stereo_width_q14: if (c.to_mono) { 0 } else { st.splitter.smooth_width_q14 }, voiced: voiced,
    offset_q10: if (voiced) { if (coder.high_offset) { 100 } else { 32 } } else { if (coder.high_offset) { 240 } else { 100 } },
  };
}

// Writes one packet of `input` to the start of `e`.
pub function encode(st: Encoder, own e: range.Encoder, c: Control, input: [i32]): Result[Encoded, pcm.AudioError] {
  if (!valid(c, input)) {
    return Err(pcm.Header);
  }
  let ready = start(st, c)?;
  let current = ready.encoder;
  let control = Control { ...c, max_bits: ready.max_bits };
  let frames = frame_count(c.duration);
  let step = input.len() / frames;
  for at in 0..frames {
    let (next, coded) = encode_frame(current, e, control, at, input[at * step:(at + 1) * step], false)?;
    current = next;
    e = coded;
  }
  e = e.patch_initial_bits(header_flags(current) as u32, (frames + 1) * c.coded_channels);
  let bytes = e.tell() + 7 >> 3;
  let done = finish(current, c, bytes);
  return Ok(Encoded { encoder: done, range: e, report: report(done, c, bytes, ready.switch_ready) });
}

// Starts the encoder again and gives it the history in the 10 ms of
// `input`. With `keeps_rate`, the internal rate and its low-pass filter
// continue.
pub function prefill(st: Encoder, c: Control, input: [i32], keeps_rate: boolean): Result[Encoder, pcm.AudioError] {
  let control = Control { ...c, duration: 10 };
  if (!valid(control, input)) {
    return Err(pcm.Header);
  }
  let mid = st.sides[0];
  let sides = st.sides;
  for n in 0..c.coded_channels {
    let fresh = side()?;
    if (keeps_rate) {
      fresh = Side { ...fresh, saved_rate: mid.rate, coder: frame.Channel { ...fresh.coder, low_pass: mid.coder.low_pass } };
    }
    sides = sides.with(n, fresh);
  }
  let ready = start(Encoder { ...st, sides: sides, high_pass_q15: lowest_frequency() << 8, duration: 0 }, control)?;
  let (next, _) = encode_frame(ready.encoder, range.encoder(1), control, 0, input, true)?;
  return Ok(Encoder { ...next, previous_channels: c.coded_channels });
}
```
