# SILK frame encoder

This module encodes one frame of one SILK channel.
`detect` measures the speech activity of a frame, and `encode` then writes the frame.
The encoder looks 5 ms ahead, so a frame holds the signal from 5 ms before its input.

The settings are those of complexity 5 of libopus.

The implementation derives from `encode_frame_FLP.c`, `find_pitch_lags_FLP.c`, `find_pred_coefs_FLP.c`, `find_LPC_FLP.c`, `residual_energy_FLP.c`, `process_gains_FLP.c`, `LTP_scale_ctrl_FLP.c`, `wrappers_FLP.c` and `LP_variable_cutoff.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK encoder for one frame of one channel.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/f64";
import "std/opus/range";
import "std/opus/silk/activity";
import "std/opus/silk/analysis";
import "std/opus/silk/entropy";
import "std/opus/silk/lag";
import "std/opus/silk/ltp";
import "std/opus/silk/math";
import "std/opus/silk/predict";
import "std/opus/silk/quantize";
import "std/opus/silk/shape";
import "std/audio/pcm";

<<channel>>
<<detection>>
<<low pass>>
<<pitch>>
<<prediction>>
<<gains>>
<<attempt>>
<<rate loop>>
<<encode>>
```

## Channel

```fern
<<channel>>=
// `samples` holds the last 25 ms at the internal rate. `lag`, `voiced`,
// `correlation` and `lsf` are those of the last frame. `gain` is the last
// gain index. `coded` is the history of the entropy coder.
pub struct Channel {
  rate: i32,
  subframes: i32,
  samples: f32[],
  first: boolean,
  frames: i32,
  signal: i32,
  high_offset: boolean,
  measured: activity.Activity,
  low_pass: LowPass,
  shape: shape.State,
  quantizer: quantize.State,
  gain: i32,
  lag: i32,
  voiced: boolean,
  correlation: f32,
  lsf: i32[],
  log_gain_q7: i32,
  coded: entropy.History,
}

// A low-pass filter that fades the upper band out before a change of the
// internal rate, and in after it. `step` is the change of `position` for
// each frame, and 0 is no filter.
pub struct LowPass { step: i32, position: i32, s0: i32, s1: i32 }

function silence(count: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..count {
    out = out.append(0);
  }
  return out;
}

function lpc_order(rate: i32): i32 {
  return if (rate == 16) { 16 } else { 10 };
}

pub function channel(rate: i32, subframes: i32): Channel {
  return Channel {
    rate: rate, subframes: subframes, samples: analysis.zeros(25 * rate), first: true, frames: 0, signal: 1, high_offset: false,
    measured: activity.Activity { state: activity.state(), activity_q8: 0, tilt_q15: 0, quality_q15: [0, 0, 0, 0] },
    low_pass: LowPass { step: 0, position: 0, s0: 0, s1: 0 },
    shape: shape.State { harmonic: 0.0f32, tilt: 0.0f32 }, quantizer: quantize.state(rate), gain: 10, lag: 100, voiced: false,
    correlation: 0.0f32, lsf: silence(lpc_order(rate)), log_gain_q7: 0,
    coded: entropy.History { gain: 0, lag: 0, voiced: false, decoded: true, lsf: [] },
  };
}

// The channel without the history of its coder. `samples` holds the last
// 25 ms at `rate`, which can be a new internal rate.
pub function restart(st: Channel, rate: i32, own samples: f32[]): Channel {
  let fresh = channel(rate, st.subframes);
  return Channel {
    ...fresh, samples: samples, frames: st.frames, signal: st.signal, high_offset: st.high_offset, measured: st.measured,
    low_pass: LowPass { ...st.low_pass, s0: 0, s1: 0 }, correlation: st.correlation, log_gain_q7: st.log_gain_q7, coded: st.coded,
  };
}
```

## Detection

```fern
<<detection>>=
// The smallest activity in Q8 of a frame with speech.
pub const SPEECH_Q8: i32 = 13;

pub function detect(own st: Channel, input: [i32]): Channel {
  let measured = activity.measure(activity.State { ...st.measured.state }, input, st.rate);
  return Channel { ...st, measured: measured, signal: if (measured.activity_q8 < SPEECH_Q8) { 1 } else { 2 } };
}
```

## Low-pass filter

```fern
<<low pass>>=
pub const TRANSITION_FRAMES: i32 = 256;

const LOW_PASS_B_Q28: i32[] = [
  250767114, 501534038, 250767114, 209867381, 419732057, 209867381, 170987846, 341967853, 170987846,
  131531482, 263046905, 131531482, 89306658, 178584282, 89306658,
];

const LOW_PASS_A_Q28: i32[] = [506393414, 239854379, 411067935, 169683996, 306733530, 116694253, 185807084, 77959395, 35497197, 57401098];

// The value between row `at` and the next row of `table`.
function between(table: [i32], width: i32, at: i32, column: i32, fraction_q16: i32): i32 {
  let value = table[at * width + column];
  if (fraction_q16 == 0) {
    return value;
  }
  let next = table[(at + 1) * width + column];
  if (fraction_q16 < 32768) {
    return math.smlawb(value, next - value, fraction_q16);
  }
  return math.smlawb(next, next - value, fraction_q16 - 65536);
}

function filter_low_pass(st: LowPass, input: [i32]): (LowPass, i32[]) {
  let place = TRANSITION_FRAMES - st.position << 10;
  let at = place >> 16;
  let fraction = if (at < 4) { place & 65535 } else { 0 };
  let b0 = between(LOW_PASS_B_Q28, 3, at, 0, fraction);
  let b1 = between(LOW_PASS_B_Q28, 3, at, 1, fraction);
  let b2 = between(LOW_PASS_B_Q28, 3, at, 2, fraction);
  let a0 = -between(LOW_PASS_A_Q28, 2, at, 0, fraction);
  let a1 = -between(LOW_PASS_A_Q28, 2, at, 1, fraction);
  let s0 = st.s0;
  let s1 = st.s1;
  let out: i32[] = [];
  for x in input {
    let y = math.smlawb(s0, b0, x) << 2;
    s0 = s1 + math.rshift_round32(math.smulwb(y, a0 & 16383), 14);
    s0 = math.smlawb(math.smlawb(s0, y, a0 >> 14), b1, x);
    s1 = math.rshift_round32(math.smulwb(y, a1 & 16383), 14);
    s1 = math.smlawb(math.smlawb(s1, y, a1 >> 14), b2, x);
    out = out.append(math.sat16(y + 16383 >> 14));
  }
  return (LowPass { step: st.step, position: math.clamp(0, st.position + st.step, TRANSITION_FRAMES), s0: s0, s1: s1 }, out);
}

// Adds `input` to the samples of the channel. A very small signal keeps
// the analysis away from an energy of 0.
function add_input(own samples: f32[], input: [i32]): f32[] {
  let step = input.len() >> 3;
  for i in 0..input.len() {
    let value = input[i] as f32;
    if (i % step == 0) {
      value += (1 - (i / step & 2)) as f32 * 1.0e-6f32;
    }
    samples = samples.append(value);
  }
  return samples;
}
```

## Pitch

```fern
<<pitch>>=
const PITCH_ORDER: i32 = 10;

const COARSE_THRESHOLD: f32 = 48497.0f32 / 65536.0f32;

struct Pitch { residual: f32[], prediction_gain: f32, found: lag.Pitch }

function pitch_threshold(st: Channel): f32 {
  let threshold = 0.6f32 - 0.004f32 * (PITCH_ORDER as f32);
  threshold -= 0.1f32 * (st.measured.activity_q8 as f32) * (1.0f32 / 256.0f32);
  threshold -= 0.15f32 * (if (st.voiced) { 1.0f32 } else { 0.0f32 });
  return threshold - 0.1f32 * (st.measured.tilt_q15 as f32) * (1.0f32 / 32768.0f32);
}

// The prediction residual from 20 ms before the frame to 2 ms after it, and
// the pitch lags.
function find_pitch(st: Channel, x: [f32]): Pitch {
  let ahead = 2 * st.rate;
  let count = (22 + 5 * st.subframes) * st.rate;
  let length = (4 + 5 * st.subframes) * st.rate;
  let at = count - length;
  let window = analysis.sine_window([], x, at, ahead, false);
  for i in at + ahead..count - ahead {
    window = window.append(x[i]);
  }
  window = analysis.sine_window(window, x, count - ahead, ahead, true);
  let correlation = analysis.autocorrelation(window, length, PITCH_ORDER);
  correlation = correlation.with(0, correlation[0] + (correlation[0] * 1.0e-3f32 + 1.0f32));
  let (reflection, error) = analysis.schur(correlation, PITCH_ORDER);
  let gain = correlation[0] / (if (error > 1.0f32) { error } else { 1.0f32 });
  let filter = analysis.expand_bandwidth(analysis.to_filter(reflection), 0.99f32);
  let residual = analysis.residual(x, 0, filter, count);
  let found = if (st.signal == 1 || st.first) {
    lag.unvoiced(st.subframes)
  } else {
    lag.search(residual, st.lag, st.correlation, COARSE_THRESHOLD, pitch_threshold(st), st.rate, st.subframes)
  };
  return Pitch { residual: residual, prediction_gain: gain, found: found };
}
```

## Prediction

```fern
<<prediction>>=
const SURVIVORS: i32 = 6;

function to_lsf(filter: [f32]): Result[i32[], pcm.AudioError] {
  let fixed: i32[] = [];
  for value in filter {
    fixed = fixed.append(analysis.nearest(value * 65536.0f32));
  }
  return predict.to_nlsf(fixed, filter.len() == 16);
}

function to_floats(filter_q12: [i32]): f32[] {
  let out: f32[] = [];
  for value in filter_q12 {
    out = out.append(value as f32 * (1.0f32 / 4096.0f32));
  }
  return out;
}

function interpolated(previous: [i32], current: [i32], factor: i32): i32[] {
  let out: i32[] = [];
  for i in 0..current.len() {
    out = out.append(math.s16(previous[i] + (math.smulbb(current[i] - previous[i], factor) >> 2)));
  }
  return out;
}

// The energy of the residual in the first two subframes.
function half_energy(x: [f32], filter: [f32], length: i32): f32 {
  let order = filter.len();
  let residual = analysis.residual(x, 0, filter, 2 * length);
  return (analysis.energy(residual, order, length - order) + analysis.energy(residual, order + length, length - order)) as f32;
}

// The NLSFs of the frame, and the interpolation factor of its first half.
// `x` holds each subframe with its history.
// fern-lint: allow cyclomatic-complexity
function find_lsf(st: Channel, x: [f32], min_inverse_gain: f32): Result[(i32[], i32), pcm.AudioError] {
  let order = lpc_order(st.rate);
  let length = 5 * st.rate + order;
  let (whole, energy) = analysis.burg(x, 0, min_inverse_gain, length, st.subframes, order);
  if (st.first || st.subframes != 4) {
    return Ok((to_lsf(whole)?, 4));
  }
  let (half, last) = analysis.burg(x, 2 * length, min_inverse_gain, length, 2, order);
  let best = energy - last;
  let lsf = to_lsf(half)?;
  let factor = 4;
  let before = 3.4028234663852886e38f32;
  let k = 3;
  while (k >= 0) {
    let filter = to_floats(predict.to_lpc(interpolated(st.lsf, lsf, k), st.rate == 16)?);
    let value = half_energy(x, filter, length);
    if (value < best) {
      best = value;
      factor = k;
    } else if (value > before) {
      break;
    }
    before = value;
    k -= 1;
  }
  return Ok((if (factor == 4) { to_lsf(whole)? } else { lsf }, factor));
}

struct Prediction { taps: ltp.Taps, ltp_scale: i32, lsf: entropy.LsfFrame, interpolation: i32, energies: f32[] }

function residual_energies(x: [f32], first: [f32], second: [f32], gains: [f32], length: i32): f32[] {
  let order = first.len();
  let step = length + order;
  let out: f32[] = [];
  for half in 0..gains.len() / 2 {
    let residual = analysis.residual(x, half * 2 * step, if (half == 0) { first } else { second }, 2 * step);
    for i in 0..2 {
      let gain = gains[2 * half + i];
      out = out.append(((gain * gain) as f64 * analysis.energy(residual, order + i * step, length)) as f32);
    }
  }
  return out;
}

// The index of the LTP scale. A high risk of loss gives a small scale.
function scale_index(gain_db: f32, r: Request): i32 {
  if (r.coding != INDEPENDENT) {
    return 0;
  }
  let risk = r.loss_percent * r.packet_frames;
  if (r.has_redundancy) {
    risk = 2 + math.smulbb(risk, risk) / 100;
  }
  let level = math.smulbb(gain_db as i32, risk);
  let index = if (level > math.log2lin(2900 - r.snr_db_q7)) { 1 } else { 0 };
  return if (level > math.log2lin(3900 - r.snr_db_q7)) { index + 1 } else { index };
}

function find_prediction(st: Channel, r: Request, x: [f32], pitch: Pitch, shaped: shape.Shape): Result[Prediction, pcm.AudioError] {
  let length = 5 * st.rate;
  let at = 20 * st.rate;
  let order = lpc_order(st.rate);
  let voiced = pitch.found.voiced;
  let scales: f32[] = [];
  for gain in shaped.gains {
    scales = scales.append(1.0f32 / gain);
  }
  let taps = ltp.Taps { periodicity: 0, rows: [], taps_q14: silence(5 * st.subframes), log_gain_q7: 0, gain_db: 0.0f32 };
  if (voiced) {
    taps = ltp.quantize(ltp.correlate(pitch.residual, at, pitch.found.lags, length), st.log_gain_q7, length, st.subframes);
  }
  let input = if (voiced) { ltp.residual(x, at, taps.taps_q14, pitch.found.lags, scales, length, order) } else { ltp.scaled(x, at, scales, length, order) };
  let floor = 1.0f32 / 100.0f32;
  if (!st.first) {
    floor = 2.0.pow((taps.gain_db / 3.0f32) as f64) as f32 / 10000.0f32;
    floor /= 0.25f32 + 0.75f32 * shaped.coding_quality;
  }
  let (lsf, factor) = find_lsf(st, input, floor)?;
  let frame = entropy.process_lsf(lsf, st.lsf, factor, st.measured.activity_q8, st.subframes, SURVIVORS, voiced)?;
  let energies = residual_energies(input, to_floats(frame.first_lpc), to_floats(frame.lpc), shaped.gains, length);
  return Ok(Prediction { taps: taps, ltp_scale: if (voiced) { scale_index(taps.gain_db, r) } else { 0 }, lsf: frame, interpolation: factor, energies: energies });
}
```

## Gains

```fern
<<gains>>=
// The gains of the frame in Q16 before their quantization.
function find_gains(st: Channel, r: Request, shaped: shape.Shape, prediction: Prediction, voiced: boolean): i32[] {
  let scale = 1.0f32;
  if (voiced) {
    scale = 1.0f32 - 0.5f32 * shape.sigmoid(0.25f32 * (prediction.taps.gain_db - 12.0f32));
  }
  let exponent = 0.33f32 * (21.0f32 - r.snr_db_q7 as f32 * (1.0f32 / 128.0f32));
  let noise = (2.0.pow(exponent as f64) / ((5 * st.rate) as f64)) as f32;
  let out: i32[] = [];
  for k in 0..st.subframes {
    let gain = shaped.gains[k] * scale;
    gain = ((gain * gain + prediction.energies[k] * noise) as f64).sqrt() as f32;
    out = out.append(((if (gain < 32767.0f32) { gain } else { 32767.0f32 }) * 65536.0f32) as i32);
  }
  return out;
}

function high_offset(st: Channel, shaped: shape.Shape, prediction: Prediction, voiced: boolean): boolean {
  if (!voiced) {
    return shaped.high_offset;
  }
  return !(prediction.taps.gain_db + st.measured.tilt_q15 as f32 * (1.0f32 / 32768.0f32) > 1.0f32);
}

// The weight of the rate against the distortion.
function rate_weight(st: Channel, shaped: shape.Shape, voiced: boolean, high: boolean): f32 {
  let offset = (if (voiced) { if (high) { 100.0f32 } else { 32.0f32 } } else { if (high) { 240.0f32 } else { 100.0f32 } }) / 1024.0f32;
  return 1.2f32 + -0.05f32 * 2.0f32 + -0.2f32 * (st.measured.activity_q8 as f32) * (1.0f32 / 256.0f32) + -0.1f32 * shaped.input_quality + -0.2f32 * shaped.coding_quality + 0.8f32 * offset;
}
```

## Attempt

An attempt quantizes the frame and writes it with one set of gains.

```fern
<<attempt>>=
struct Attempt { encoder: range.Encoder, quantizer: quantize.State, gain: i32, bits: i32, seed: i32, pulses: i32[] }

function fixed(x: [f32], scale: f32): i32[] {
  let out: i32[] = [];
  for value in x {
    out = out.append(analysis.nearest(value * scale));
  }
  return out;
}

// The gains pass through 32-bit floats in libopus.
function float_gains(gains_q16: [i32]): i32[] {
  let out: i32[] = [];
  for gain in gains_q16 {
    out = out.append(analysis.nearest(gain as f32));
  }
  return out;
}

function quantizer_request(st: Channel, x: [f32], pitch: Pitch, shaped: shape.Shape, prediction: Prediction): quantize.Request {
  let at = 20 * st.rate;
  let low: i32[] = [];
  for k in 0..st.subframes {
    low = low.append(analysis.nearest(shaped.low_ar[k] * 16384.0f32) << 16 | analysis.nearest(shaped.low_ma[k] * 16384.0f32) & 65535);
  }
  return quantize.Request {
    candidates: 2, warping_q16: st.rate * shape.WARPING_Q16, shaping_order: shape.ORDER, signal: if (pitch.found.voiced) { 3 } else { st.signal },
    high_offset: false, seed: st.frames & 3, input: fixed(x[at:at + 5 * st.subframes * st.rate], 1.0f32),
    first_lpc: if (prediction.interpolation < 4) { prediction.lsf.first_lpc } else { [] }, lpc: prediction.lsf.lpc,
    ltp_q14: prediction.taps.taps_q14, ltp_scale_q14: if (pitch.found.voiced) { entropy.LTP_SCALES[prediction.ltp_scale] } else { 0 },
    shaping_q13: fixed(shaped.ar, 8192.0f32), harmonic_q14: fixed(shaped.harmonic, 16384.0f32), tilt_q14: fixed(shaped.tilt, 16384.0f32),
    low_q14: low, gains_q16: [], lags: pitch.found.lags, lambda_q10: 0,
  };
}

function frame_indices(st: Channel, pitch: Pitch, prediction: Prediction): entropy.Indices {
  let voiced = pitch.found.voiced;
  let choice = prediction.lsf.choice;
  return entropy.Indices {
    signal: if (voiced) { 3 } else { st.signal }, high_offset: false, gains: [], lsf_first: choice.first, lsf: choice.indices,
    interpolation: prediction.interpolation, lag: pitch.found.lag, contour: pitch.found.contour, periodicity: prediction.taps.periodicity,
    ltp: prediction.taps.rows, ltp_scale: prediction.ltp_scale, seed: 0, pulses: [],
  };
}

function write(own e: range.Encoder, st: Channel, coding: i32, x: entropy.Indices): Result[range.Encoder, pcm.AudioError] {
  return entropy.encode(e, x, st.coded, st.rate, 5 * st.subframes, coding != CONDITIONAL, coding == INDEPENDENT_UNSCALED);
}

// The pulses in whole blocks of 16.
function pulse_blocks(pulses: [i32]): i32[] {
  let out: i32[] = [];
  for i in 0..(pulses.len() + 15) / 16 * 16 {
    out = out.append(if (i < pulses.len()) { pulses[i] } else { 0 });
  }
  return out;
}
```

## Rate loop

The loop changes the gains until the frame fits in its bits.
A higher gain gives fewer bits.

```fern
<<rate loop>>=
struct Frame { request: quantize.Request, indices: entropy.Indices, gains_q16: i32[], gain: i32, lambda: f32 }

const ATTEMPTS: i32 = 6;

// `lower` is the multiplier of an attempt that fits, and `upper` that of an
// attempt that does not. An `id` of -1 means no such attempt.
struct Bounds { lower_id: i32, lower_bits: i32, lower_q8: i32, upper_id: i32, upper_bits: i32, upper_q8: i32, found_lower: boolean, found_upper: boolean }

function gains_id(gains: [i32]): i32 {
  let id = 0;
  for gain in gains {
    id = gain + (id << 8);
  }
  return id;
}

function try_gains(st: Channel, start: range.Encoder, coding: i32, frame: Frame, indices: entropy.Indices, gains_q16: [i32], gain: i32, lambda: f32): Result[Attempt, pcm.AudioError] {
  let request = quantize.Request { ...frame.request, high_offset: indices.high_offset, gains_q16: float_gains(gains_q16), lambda_q10: analysis.nearest(lambda * 1024.0f32) };
  let quantized = quantize.quantize(quantize.State { ...st.quantizer }, request)?;
  let encoder = write(range.Encoder { ...start }, st, coding, entropy.Indices { ...indices, seed: quantized.seed, pulses: pulse_blocks(quantized.pulses) })?;
  return Ok(Attempt { encoder: encoder, quantizer: quantized.state, gain: gain, bits: encoder.tell(), seed: quantized.seed, pulses: quantized.pulses });
}

// Writes the frame without pulses and with constant gains.
function empty_attempt(st: Channel, start: range.Encoder, coding: i32, frame: Frame, failed: Attempt): Result[Attempt, pcm.AudioError] {
  let gains: i32[] = [];
  for k in 0..st.subframes {
    gains = gains.append(if (k == 0 && coding != CONDITIONAL) { frame.gain } else { 4 });
  }
  let pulses = silence(failed.pulses.len());
  let encoder = write(range.Encoder { ...start }, st, coding, entropy.Indices { ...frame.indices, gains: gains, seed: failed.seed, pulses: pulse_blocks(pulses) })?;
  return Ok(Attempt { encoder: encoder, quantizer: failed.quantizer, gain: frame.gain, bits: encoder.tell(), seed: failed.seed, pulses: pulses });
}

function next_multiplier(b: Bounds, multiplier_q8: i32, over: boolean, max_bits: i32): i32 {
  if (!b.found_lower || !b.found_upper) {
    if (over) {
      let more = multiplier_q8 * 3 / 2;
      return if (more < 1024) { more } else { 1024 };
    }
    let less = multiplier_q8 * 4 / 5;
    return if (less > 64) { less } else { 64 };
  }
  let span = b.upper_q8 - b.lower_q8;
  let next = math.s16(b.lower_q8 + span * (max_bits - b.lower_bits) / (b.upper_bits - b.lower_bits));
  let first = b.lower_q8 + (span >> 2);
  let last = b.upper_q8 - (span >> 2);
  return if (next > first) { first } else if (next < last) { last } else { next };
}

// The multipliers of the subframes. A subframe keeps its multiplier when a
// higher one gives it more pulses.
struct Locks { locked: boolean[], best_sum: i32[], best_q8: i32[] }

function update_locks(own locks: Locks, pulses: [i32], length: i32, multiplier_q8: i32): Locks {
  let first = locks.best_sum.len() == 0;
  let Locks { locked, best_sum, best_q8 } = locks;
  for k in 0..pulses.len() / length {
    let sum = 0;
    for i in k * length..(k + 1) * length {
      sum += math.abs32(pulses[i]);
    }
    if (first) {
      locked = locked.append(false);
      best_sum = best_sum.append(sum);
      best_q8 = best_q8.append(multiplier_q8);
    } else if (sum < best_sum[k] && !locked[k]) {
      best_sum = best_sum.with(k, sum);
      best_q8 = best_q8.with(k, multiplier_q8);
    } else {
      locked = locked.with(k, true);
    }
  }
  return Locks { locked: locked, best_sum: best_sum, best_q8: best_q8 };
}

function scaled_gains(gains_q16: [i32], locks: Locks, multiplier_q8: i32): i32[] {
  let out: i32[] = [];
  for k in 0..gains_q16.len() {
    let locked = k < locks.locked.len() && locks.locked[k];
    out = out.append(math.lshift_sat32(math.smulwb(gains_q16[k], if (locked) { locks.best_q8[k] } else { multiplier_q8 }), 8));
  }
  return out;
}

struct Fitted { attempt: Attempt, high_offset: boolean }

// fern-lint: allow cyclomatic-complexity
function fit(st: Channel, start: range.Encoder, r: Request, frame: Frame): Result[Fitted, pcm.AudioError] {
  let margin = if (r.constant_rate) { 5 } else { r.max_bits / 4 };
  let absolute = r.coding != CONDITIONAL;
  let (gain, gain_indices, gains_q16) = entropy.quantize_gains(frame.gains_q16, absolute, frame.gain);
  let indices = entropy.Indices { ...frame.indices, gains: gain_indices };
  let lambda = frame.lambda;
  let b = Bounds { lower_id: -1, lower_bits: 0, lower_q8: 0, upper_id: -1, upper_bits: 0, upper_q8: 0, found_lower: false, found_upper: false };
  let locks = Locks { locked: [], best_sum: [], best_q8: [] };
  let multiplier = 256;
  let current = try_gains(st, start, r.coding, frame, indices, gains_q16, gain, lambda)?;
  if (!r.constant_rate && current.bits <= r.max_bits) {
    return Ok(Fitted { attempt: current, high_offset: indices.high_offset });
  }
  let fitting = current;
  for round in 0..ATTEMPTS + 1 {
    let id = gains_id(indices.gains);
    let bits = current.bits;
    if (id == b.lower_id) {
      bits = b.lower_bits;
    } else if (id == b.upper_id) {
      bits = b.upper_bits;
    } else if (round > 0) {
      current = try_gains(st, start, r.coding, frame, indices, gains_q16, gain, lambda)?;
      if (round == ATTEMPTS && !b.found_lower && current.bits > r.max_bits) {
        current = empty_attempt(st, start, r.coding, Frame { ...frame, indices: indices }, current)?;
      }
      bits = current.bits;
    }
    let over = bits > r.max_bits;
    if (round == ATTEMPTS) {
      if (b.found_lower && (id == b.lower_id || over)) {
        current = fitting;
      }
      break;
    }
    if (over && !b.found_lower && round >= 2) {
      lambda *= 1.5f32;
      lambda = if (lambda > 1.5f32) { lambda } else { 1.5f32 };
      indices = entropy.Indices { ...indices, high_offset: false };
      b = Bounds { ...b, found_upper: false, upper_id: -1 };
    } else if (over) {
      b = Bounds { ...b, found_upper: true, upper_bits: bits, upper_q8: multiplier, upper_id: id };
    } else if (bits < r.max_bits - margin) {
      if (id != b.lower_id) {
        fitting = current;
      }
      b = Bounds { ...b, found_lower: true, lower_bits: bits, lower_q8: multiplier, lower_id: id };
    } else {
      break;
    }
    if (over && !b.found_lower) {
      locks = update_locks(locks, current.pulses, 5 * st.rate, multiplier);
    }
    multiplier = next_multiplier(b, multiplier, over, r.max_bits);
    let (next, next_indices, next_q16) = entropy.quantize_gains(scaled_gains(frame.gains_q16, locks, multiplier), absolute, frame.gain);
    gain = next;
    gains_q16 = next_q16;
    indices = entropy.Indices { ...indices, gains: next_indices };
  }
  return Ok(Fitted { attempt: current, high_offset: indices.high_offset });
}
```

## Encode

```fern
<<encode>>=
// An independent frame does not use the previous frame of the packet. An
// unscaled one has no LTP scale.
pub const INDEPENDENT: i32 = 0;

pub const INDEPENDENT_UNSCALED: i32 = 1;

pub const CONDITIONAL: i32 = 2;

// `max_bits` limits the bits of the range encoder after the frame. With
// `constant_rate`, the frame uses as many of them as it can.
// `constant_packet` means that each packet has the same size. `redundant`
// asks for a second copy of the frame, and `gain_increase` makes that copy
// coarser when `redundancy_starts` is true. `redundancy_gain` is the last
// gain index of the copies. `has_redundancy` means that the packet holds
// copies of the frames of the previous packet.
pub struct Request {
  coding: i32,
  snr_db_q7: i32,
  max_bits: i32,
  constant_rate: boolean,
  constant_packet: boolean,
  loss_percent: i32,
  packet_frames: i32,
  has_redundancy: boolean,
  redundant: boolean,
  redundancy_starts: boolean,
  redundancy_gain: i32,
  gain_increase: i32,
}

// `copies` holds the redundant copy of the frame, or nothing.
pub struct Encoded { channel: Channel, encoder: range.Encoder, copies: entropy.Indices[], redundancy_gain: i32 }

// The smallest activity in Q8 of a frame that gets a redundant copy.
const REDUNDANT_Q8: i32 = 77;

// `gain` is the last gain index of the frame itself.
function redundant_copy(st: Channel, r: Request, frame: Frame, indices: entropy.Indices, gain: i32): Result[(entropy.Indices, i32), pcm.AudioError] {
  let previous = r.redundancy_gain;
  let gains = indices.gains;
  if (r.redundancy_starts) {
    previous = gain;
    let first = gains[0] + r.gain_increase;
    gains = gains.with(0, if (first < 63) { first } else { 63 });
  }
  let (last, gains_q16) = entropy.dequantize_gains(gains, r.coding != CONDITIONAL, true, previous);
  let request = quantize.Request { ...frame.request, high_offset: indices.high_offset, gains_q16: float_gains(gains_q16), lambda_q10: analysis.nearest(frame.lambda * 1024.0f32) };
  let quantized = quantize.quantize(quantize.State { ...st.quantizer }, request)?;
  return Ok((entropy.Indices { ...indices, gains: gains, seed: quantized.seed, pulses: pulse_blocks(quantized.pulses) }, last));
}

// Moves the channel forward by one frame.
function advance(st: Channel, x: [f32]): Channel {
  let length = 5 * st.subframes * st.rate;
  let kept: f32[] = [];
  for i in length..length + 25 * st.rate {
    kept = kept.append(x[i]);
  }
  return Channel { ...st, samples: kept, frames: st.frames + 1 };
}

function take_input(st: Channel, input: [i32]): (Channel, f32[]) {
  let samples = analysis.part(st.samples, 0, st.samples.len());
  if (st.low_pass.step == 0) {
    return (Channel { ...st }, add_input(samples, input));
  }
  let (low_pass, filtered) = filter_low_pass(st.low_pass, input);
  return (Channel { ...st, low_pass: low_pass }, add_input(samples, filtered));
}

// Gives the channel its history without an encoded frame.
pub function prefill(st: Channel, input: [i32]): Channel {
  let (next, x) = take_input(st, input);
  return advance(next, x);
}

pub function encode(before: Channel, start: range.Encoder, input: [i32], r: Request): Result[Encoded, pcm.AudioError] {
  let (st, x) = take_input(before, input);
  let pitch = find_pitch(st, x);
  let voiced = pitch.found.voiced;
  let shaping = shape.Request {
    rate: st.rate, subframes: st.subframes, voiced: voiced, snr_db_q7: r.snr_db_q7, activity_q8: st.measured.activity_q8,
    quality_q15: st.measured.quality_q15, constant_rate: r.constant_packet, correlation: pitch.found.correlation,
    prediction_gain: pitch.prediction_gain, lags: pitch.found.lags,
  };
  let shaped = shape.analyse(st.shape, shaping, x[15 * st.rate:x.len()], pitch.residual, 20 * st.rate);
  let prediction = find_prediction(st, r, x, pitch, shaped)?;
  let gains_q16 = find_gains(st, r, shaped, prediction, voiced);
  let high = high_offset(st, shaped, prediction, voiced);
  let frame = Frame {
    request: quantizer_request(st, x, pitch, shaped, prediction), indices: entropy.Indices { ...frame_indices(st, pitch, prediction), high_offset: high },
    gains_q16: gains_q16, gain: st.gain, lambda: rate_weight(st, shaped, voiced, high),
  };
  let copies: entropy.Indices[] = [];
  let redundancy_gain = r.redundancy_gain;
  if (r.redundant && st.measured.activity_q8 > REDUNDANT_Q8) {
    let (gain, indices, _) = entropy.quantize_gains(gains_q16, r.coding != CONDITIONAL, st.gain);
    let (copy, last) = redundant_copy(st, r, frame, entropy.Indices { ...frame.indices, gains: indices }, gain)?;
    copies = [copy];
    redundancy_gain = last;
  }
  let fitted = fit(st, start, r, frame)?;
  let done = advance(st, x);
  let coded = entropy.History { ...done.coded, lag: if (voiced) { pitch.found.lag } else { done.coded.lag }, voiced: voiced };
  let channel = Channel {
    ...done, first: false, signal: frame.indices.signal, high_offset: fitted.high_offset, shape: shaped.state,
    quantizer: fitted.attempt.quantizer, gain: fitted.attempt.gain, lag: pitch.found.lags[done.subframes - 1], voiced: voiced,
    correlation: pitch.found.correlation, lsf: prediction.lsf.choice.lsf, log_gain_q7: prediction.taps.log_gain_q7, coded: coded,
  };
  return Ok(Encoded { channel: channel, encoder: fitted.attempt.encoder, copies: copies, redundancy_gain: redundancy_gain });
}
```
