# SILK stereo

This module decodes stereo prediction weights and reconstructs left and right PCM.
It retains two samples of history per coded channel and interpolates the prediction weights over eight milliseconds.
Mono output retains the reference one-sample delay.

For the encoder, it splits left and right PCM into a mid channel and a side channel. It keeps only the part of the side channel that the mid channel does not predict.
It also divides the bitrate between them.

The implementation derives from [Pion Opus](https://github.com/pion/opus/tree/e7b8aa55508cfd30a968dbc695d4272a8e04f2f2) and RFC 6716.
The encoder derives from `stereo_LR_to_MS.c`, `stereo_find_predictor.c`, `stereo_quant_pred.c` and `stereo_encode_pred.c` of libopus 1.5.2.
Copyright 2026 The Pion community. Copyright 2006–2011 Skype Limited.
The source uses the MIT and BSD-3-Clause licenses in `licenses/opus/`.

```fern
<<*>>=
// SILK stereo prediction weights, interpolation, and channel reconstruction.
// Copyright 2026 The Pion community. Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: MIT AND BSD-3-Clause

import "std/opus/range";
import "std/opus/silk/math";
import "std/opus/silk/tables";

<<splitting>>

pub struct State { mid0: i32, mid1: i32, side0: i32, side1: i32, prediction0: i32, prediction1: i32 }

const WEIGHTS: i32[] = [-13732, -10050, -8266, -7526, -6500, -5000, -2950, -820, 820, 2950, 5000, 6500, 7526, 8266, 10050, 13732];

pub function state(): State {
  return State { mid0: 0, mid1: 0, side0: 0, side1: 0, prediction0: 0, prediction1: 0 };
}

pub function weights(own decoder: range.Decoder): (range.Decoder, i32, i32) {
  let (a, n) = decoder.icdf(tables.ICDF_STEREO_WEIGHTS_STAGE_ONE, 8);
  let (b, i0) = a.icdf(tables.ICDF_STEREO_WEIGHTS_STAGE_TWO, 8);
  let (c, i1) = b.icdf(tables.ICDF_STEREO_WEIGHTS_STAGE_THREE, 8);
  let (d, i2) = c.icdf(tables.ICDF_STEREO_WEIGHTS_STAGE_TWO, 8);
  let (e, i3) = d.icdf(tables.ICDF_STEREO_WEIGHTS_STAGE_THREE, 8);
  let at0 = i0 + 3 * (n / 5);
  let at1 = i2 + 3 * (n % 5);
  let p1 = WEIGHTS[at1] + ((WEIGHTS[at1 + 1] - WEIGHTS[at1]) * 6554 >> 16) * (2 * i3 + 1);
  let p0 = WEIGHTS[at0] + ((WEIGHTS[at0 + 1] - WEIGHTS[at0]) * 6554 >> 16) * (2 * i1 + 1) - p1;
  return (e, p0, p1);
}

pub function mono(previous: State, input: [i32], count: i32, channels: i32): (State, i32[]) {
  let output: i32[] = [];
  let sample = previous.mid1;
  for i in 0..count {
    for _ in 0..channels {
      output = output.append(sample);
    }
    sample = input[i];
  }
  return (State { ...previous, mid0: input[count - 2], mid1: input[count - 1] }, output);
}

pub function unmix(previous: State, mid: [i32], side: [i32], count: i32, rate: i32, prediction0: i32, prediction1: i32): (State, i32[]) {
  let length = rate * 8;
  let denominator = 65536 / length;
  let delta0 = math.rshift_round32(math.smulbb(prediction0 - previous.prediction0, denominator), 16);
  let delta1 = math.rshift_round32(math.smulbb(prediction1 - previous.prediction1, denominator), 16);
  let p0 = previous.prediction0;
  let p1 = previous.prediction1;
  let output: i32[] = [];
  for i in 0..count {
    if (i < length) {
      p0 += delta0;
      p1 += delta1;
    } else {
      p0 = prediction0;
      p1 = prediction1;
    }
    let before = if (i == 0) { previous.mid0 } else if (i == 1) { previous.mid1 } else { mid[i - 2] };
    let center = if (i == 0) { previous.mid1 } else { mid[i - 1] };
    let coded_side = if (i == 0) { previous.side1 } else { side[i - 1] };
    let sum = before + mid[i] + (center << 1) << 9;
    let value = math.smlawb(math.smlawb(coded_side << 8, sum, p0), center << 11, p1);
    let decoded_side = math.sat16(math.rshift_round32(value, 8));
    output = output.append(math.sat16(center + decoded_side)).append(math.sat16(center - decoded_side));
  }
  return (State { mid0: mid[count - 2], mid1: mid[count - 1], side0: side[count - 2], side1: side[count - 1], prediction0: prediction0, prediction1: prediction1 }, output);
}
```

## Splitting

`Splitter` holds the encoder history. The amplitudes are those of the mid and the side residual, for the low band and then the high band.

```fern
<<splitting>>=
pub struct Splitter { mid: i32[], side: i32[], prediction0: i32, prediction1: i32, amplitudes: i32[], smooth_width_q14: i32, width_q14: i32, silent_side: i32 }

pub function splitter(): Splitter {
  return Splitter { mid: [0, 0], side: [0, 0], prediction0: 0, prediction1: 0, amplitudes: [0, 1, 0, 1], smooth_width_q14: 16384, width_q14: 0, silent_side: 0 };
}

// The coded form of the two prediction weights.
pub struct Weights { joint: i32, step0: i32, level0: i32, step1: i32, level1: i32 }

// `mid` and `side` start one sample before the frame. `side_rate` is 0
// when the packet has no side channel.
pub struct Split { splitter: Splitter, mid: i32[], side: i32[], weights: Weights, only_mid: boolean, mid_rate: i32, side_rate: i32 }

pub function encode_weights(own e: range.Encoder, w: Weights): range.Encoder {
  return e.icdf(w.joint, tables.ICDF_STEREO_WEIGHTS_STAGE_ONE, 8).icdf(w.step0, tables.ICDF_STEREO_WEIGHTS_STAGE_TWO, 8).icdf(w.level0, tables.ICDF_STEREO_WEIGHTS_STAGE_THREE, 8).icdf(w.step1, tables.ICDF_STEREO_WEIGHTS_STAGE_TWO, 8).icdf(w.level1, tables.ICDF_STEREO_WEIGHTS_STAGE_THREE, 8);
}

pub function encode_only_mid(own e: range.Encoder, only_mid: boolean): range.Encoder {
  return e.icdf(if (only_mid) { 1 } else { 0 }, tables.ICDF_STEREO_MID_ONLY, 8);
}

// The nearest weight, its row and its level.
function nearest_weight(value: i32): (i32, i32, i32) {
  let error = math.MAX32;
  let (weight, row, level) = (0, 0, 0);
  for i in 0..WEIGHTS.len() - 1 {
    let step = math.smulwb(WEIGHTS[i + 1] - WEIGHTS[i], 6554);
    for j in 0..5 {
      let candidate = WEIGHTS[i] + step * (2 * j + 1);
      let distance = math.abs32(value - candidate);
      if (distance >= error) {
        return (weight, row, level);
      }
      error = distance;
      weight = candidate;
      row = i;
      level = j;
    }
  }
  return (weight, row, level);
}

function quantize_weights(value0: i32, value1: i32): (Weights, i32, i32) {
  let (weight0, row0, level0) = nearest_weight(value0);
  let (weight1, row1, level1) = nearest_weight(value1);
  let weights = Weights { joint: 5 * (row0 / 3) + row1 / 3, step0: row0 % 3, level0: level0, step1: row1 % 3, level1: level1 };
  return (weights, weight0 - weight1, weight1);
}

// The low band and the high band of `x` without its first and last samples.
function bands(x: [i32]): (i32[], i32[]) {
  let low: i32[] = [];
  let high: i32[] = [];
  for i in 0..x.len() - 2 {
    let sum = math.rshift_round32(x[i] + x[i + 2] + (x[i + 1] << 1), 2);
    low = low.append(sum);
    high = high.append(math.s16(x[i + 1] - sum));
  }
  return (low, high);
}

struct Predictor { weight_q13: i32, ratio_q14: i32, mid: i32, residual: i32 }

function find_predictor(x: [i32], y: [i32], mid: i32, residual: i32, smooth_q16: i32): Predictor {
  let (x_energy, x_scale) = math.sum_squares(x);
  let (y_energy, y_scale) = math.sum_squares(y);
  let scale = if (x_scale > y_scale) { x_scale } else { y_scale };
  scale += scale & 1;
  y_energy >>= scale - y_scale;
  x_energy >>= scale - x_scale;
  if (x_energy < 1) {
    x_energy = 1;
  }
  let cross = 0;
  for i in 0..x.len() {
    cross += math.smulbb(x[i], y[i]) >> scale;
  }
  let weight = math.clamp(-16384, math.div32_varq(cross, x_energy, 13), 16384);
  let square = math.smulwb(weight, weight);
  let speed = if (smooth_q16 > square) { smooth_q16 } else { square };
  scale >>= 1;
  let next_mid = math.smlawb(mid, (math.sqrt_approx(x_energy) << scale) - mid, speed);
  y_energy -= math.smulwb(cross, weight) << 4;
  y_energy += math.smulwb(x_energy, square) << 6;
  let next_residual = math.smlawb(residual, (math.sqrt_approx(y_energy) << scale) - residual, speed);
  let ratio = math.div32_varq(next_residual, if (next_mid > 1) { next_mid } else { 1 }, 14);
  return Predictor { weight_q13: weight, ratio_q14: math.clamp(0, ratio, 32767), mid: next_mid, residual: next_residual };
}

struct Rates { mid: i32, side: i32, width_q14: i32 }

function divide_rate(total: i32, minimum: i32, fraction_q16: i32): Rates {
  let mid = math.div32_varq(total, 851968 + 3 * fraction_q16, 19);
  if (mid >= minimum) {
    return Rates { mid: mid, side: total - mid, width_q14: 16384 };
  }
  let side = total - minimum;
  let width = math.div32_varq((side << 1) - minimum, math.smulwb(65536 + 3 * fraction_q16, minimum), 16);
  return Rates { mid: minimum, side: side, width_q14: math.clamp(0, width, 16384) };
}

// How the frame codes its side channel.
struct Choice { weights: Weights, prediction0: i32, prediction1: i32, width_q14: i32, only_mid: boolean }

function choose(st: Splitter, low: Predictor, high: Predictor, fraction_q16: i32, total: i32, minimum: i32, to_mono: boolean): Choice {
  let smooth = st.smooth_width_q14;
  if (to_mono) {
    let (weights, _, _) = quantize_weights(0, 0);
    return Choice { weights: weights, prediction0: 0, prediction1: 0, width_q14: 0, only_mid: false };
  }
  let narrow0 = math.smulbb(smooth, low.weight_q13) >> 14;
  let narrow1 = math.smulbb(smooth, high.weight_q13) >> 14;
  let level = math.smulwb(fraction_q16, smooth);
  let was_mono = st.width_q14 == 0;
  if (8 * total < (if (was_mono) { 13 } else { 11 }) * minimum || level < (if (was_mono) { 819 } else { 328 })) {
    let (weights, _, _) = quantize_weights(narrow0, narrow1);
    return Choice { weights: weights, prediction0: 0, prediction1: 0, width_q14: 0, only_mid: was_mono };
  }
  if (smooth > 15565) {
    let (weights, prediction0, prediction1) = quantize_weights(low.weight_q13, high.weight_q13);
    return Choice { weights: weights, prediction0: prediction0, prediction1: prediction1, width_q14: 16384, only_mid: false };
  }
  let (weights, prediction0, prediction1) = quantize_weights(narrow0, narrow1);
  return Choice { weights: weights, prediction0: prediction0, prediction1: prediction1, width_q14: smooth, only_mid: false };
}

// The side channel without its prediction. The weights move from those of
// the previous frame in the first 8 ms.
function predicted_side(st: Splitter, c: Choice, mid: [i32], side: [i32], rate: i32): i32[] {
  let length = 8 * rate;
  let denominator = 65536 / length;
  let delta0 = -math.rshift_round32(math.smulbb(c.prediction0 - st.prediction0, denominator), 16);
  let delta1 = -math.rshift_round32(math.smulbb(c.prediction1 - st.prediction1, denominator), 16);
  let delta_width = math.smulwb(c.width_q14 - st.width_q14, denominator) << 10;
  let p0 = -st.prediction0;
  let p1 = -st.prediction1;
  let width = st.width_q14 << 10;
  let out = [side[0]];
  for i in 0..mid.len() - 2 {
    if (i < length) {
      p0 += delta0;
      p1 += delta1;
      width += delta_width;
    } else {
      p0 = -c.prediction0;
      p1 = -c.prediction1;
      width = c.width_q14 << 10;
    }
    let sum = mid[i] + mid[i + 2] + (mid[i + 1] << 1) << 9;
    let value = math.smlawb(math.smlawb(math.smulwb(width, side[i + 1]), sum, p0), mid[i + 1] << 11, p1);
    out = out.append(math.sat16(math.rshift_round32(value, 8)));
  }
  return out;
}

// Splits a frame of `left` and `right` at `rate` kHz. `activity_q8` is the
// speech activity of the previous frame.
// fern-lint: allow cyclomatic-complexity
pub function split(st: Splitter, left: [i32], right: [i32], total_rate: i32, activity_q8: i32, to_mono: boolean, rate: i32): Split {
  let count = left.len();
  let mid = [st.mid[0], st.mid[1]];
  let side = [st.side[0], st.side[1]];
  for i in 0..count {
    mid = mid.append(math.rshift_round32(left[i] + right[i], 1));
    side = side.append(math.sat16(math.rshift_round32(left[i] - right[i], 1)));
  }
  let (low_mid, high_mid) = bands(mid);
  let (low_side, high_side) = bands(side);
  let short = count == 10 * rate;
  let smooth = math.smulwb(math.smulbb(activity_q8, activity_q8), if (short) { 328 } else { 655 });
  let low = find_predictor(low_mid, low_side, st.amplitudes[0], st.amplitudes[1], smooth);
  let high = find_predictor(high_mid, high_side, st.amplitudes[2], st.amplitudes[3], smooth);
  let fraction = high.ratio_q14 + 3 * low.ratio_q14;
  if (fraction > 65536) {
    fraction = 65536;
  }
  let total = total_rate - (if (short) { 1200 } else { 600 });
  if (total < 1) {
    total = 1;
  }
  let minimum = 2000 + rate * 600;
  let rates = divide_rate(total, minimum, fraction);
  let smooth_width = math.s16(math.smlawb(st.smooth_width_q14, rates.width_q14 - st.smooth_width_q14, smooth));
  let choice = choose(Splitter { ...st, smooth_width_q14: smooth_width }, low, high, fraction, total, minimum, to_mono);
  if (choice.only_mid) {
    rates = Rates { ...rates, mid: total, side: 0 };
  }
  let silent = 0;
  let only_mid = choice.only_mid;
  if (only_mid) {
    silent = st.silent_side + count - 8 * rate;
    only_mid = silent >= 5 * rate;
    if (only_mid) {
      silent = 10000;
    }
  }
  if (!only_mid && rates.side < 1) {
    rates = Rates { ...rates, side: 1, mid: if (total > 2) { total - 1 } else { 1 } };
  }
  let coded_side = predicted_side(st, choice, mid, side, rate);
  let next = Splitter {
    mid: [mid[count], mid[count + 1]], side: [side[count], side[count + 1]], prediction0: choice.prediction0, prediction1: choice.prediction1,
    amplitudes: [low.mid, low.residual, high.mid, high.residual], smooth_width_q14: smooth_width, width_q14: choice.width_q14, silent_side: silent,
  };
  return Split { splitter: next, mid: mid, side: coded_side, weights: choice.weights, only_mid: only_mid, mid_rate: rates.mid, side_rate: rates.side };
}
```
