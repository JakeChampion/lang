# SILK noise-shaping quantizer

This module quantizes the excitation of one internal SILK frame.
It keeps up to four candidate signals and decides each sample after a delay of at most 40 samples.
The noise-shaping filters move the quantization error below the signal spectrum.

`quantize` takes the filters, gains and lags that the frame analysis gives.
It gives the pulses and the seed of the frame, and the state for the next frame.
The arithmetic and the order of operations are those of libopus.

The implementation derives from `NSQ_del_dec.c` and `NSQ.h` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK noise-shaping quantizer with delayed decisions.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/audio/pcm";
import "std/opus/silk/core";
import "std/opus/silk/math";

// The longest decision delay in samples, and the size of each delay ring.
const DELAY: i32 = 40;

// The samples of short-term history that each candidate keeps.
const HISTORY: i32 = 16;

const LEVEL_ADJUST_Q10: i32 = 80;

// The cost that removes a candidate from the search.
const REJECT_Q10: i32 = 134217727;

<<state>>
<<request>>
<<candidates>>
<<scale>>
<<sample>>
<<subframe>>
<<frame>>
```

## State

```fern
<<state>>=
// `output` and `shape` hold 20 ms of history and then the current frame.
pub struct State { rate: i32, output: i32[], shape: i32[], lpc: i32[], ar: i32[], lf: i32, diff: i32, lag: i32, gain_q16: i32 }

pub function state(rate: i32): State {
  return State { rate: rate, output: pcm.zeros(40 * rate), shape: pcm.zeros(40 * rate), lpc: pcm.zeros(HISTORY), ar: pcm.zeros(24), lf: 0, diff: 0, lag: 100, gain_q16: 65536 };
}
```

## Request

`input` holds the samples of the frame. `lags`, `gains_q16`, `harmonic_q14`, `tilt_q14` and `low_q14` hold one value for each subframe.
`ltp_q14` holds five values and `shaping_q13` holds `shaping_order` values for each subframe.
`first_lpc` is empty when the first half of the frame does not interpolate its filter.

```fern
<<request>>=
pub struct Request {
  candidates: i32,
  warping_q16: i32,
  shaping_order: i32,
  signal: i32,
  high_offset: boolean,
  seed: i32,
  input: i32[],
  first_lpc: i32[],
  lpc: i32[],
  ltp_q14: i32[],
  ltp_scale_q14: i32,
  shaping_q13: i32[],
  harmonic_q14: i32[],
  tilt_q14: i32[],
  low_q14: i32[],
  gains_q16: i32[],
  lags: i32[],
  lambda_q10: i32,
}

pub struct Quantized { state: State, pulses: i32[], seed: i32 }

function offset_q10(signal: i32, high: boolean): i32 {
  if (signal == 3) {
    return if (high) { 100 } else { 32 };
  }
  return if (high) { 240 } else { 100 };
}
```

## Candidates

Each array holds the rows of all candidates one after the other.

```fern
<<candidates>>=
// The row length of `lpc`: the history and one subframe.
const LPC_ROW: i32 = 96;

// The row length of `ar`, which is the largest shaping order.
const AR_ROW: i32 = 24;

struct Candidates {
  lpc: i32[],
  random: i32[],
  q: i32[],
  xq: i32[],
  prediction: i32[],
  shape: i32[],
  ar: i32[],
  lf: i32[],
  diff: i32[],
  seed: i32[],
  first_seed: i32[],
  cost: i32[],
}

function rows(count: i32, size: i32, row: [i32]): i32[] {
  let out = pcm.zeros(count * size);
  for k in 0..count {
    for i in 0..row.len() {
      out = out.with(k * size + i, row[i]);
    }
  }
  return out;
}

function candidates(st: State, r: Request): Candidates {
  let n = r.candidates;
  let seeds: i32[] = [];
  for k in 0..n {
    seeds = seeds.append(k + r.seed & 3);
  }
  return Candidates {
    lpc: rows(n, LPC_ROW, st.lpc), random: pcm.zeros(n * DELAY), q: pcm.zeros(n * DELAY), xq: pcm.zeros(n * DELAY),
    prediction: pcm.zeros(n * DELAY), shape: rows(n, DELAY, [st.shape[20 * st.rate - 1]]), ar: rows(n, AR_ROW, st.ar),
    lf: rows(n, 1, [st.lf]), diff: rows(n, 1, [st.diff]), seed: seeds, first_seed: seeds, cost: pcm.zeros(n),
  };
}

function winner(cost: [i32]): i32 {
  let best = 0;
  for k in 1..cost.len() {
    if (cost[k] < cost[best]) {
      best = k;
    }
  }
  return best;
}

// The frame buffers. `excitation` and `whitened` hold 20 ms of history and
// then the frame. `at` is the write position in `shape`, `ltp_at` the one in
// `excitation`, and `ring` the newest entry of the delay rings.
struct Buffers {
  output: i32[],
  shape: i32[],
  excitation: i32[],
  whitened: i32[],
  pulses: i32[],
  delayed_gain: i32[],
  at: i32,
  ltp_at: i32,
  ring: i32,
}

// The samples still in the delay ring of candidate `k`, written before the
// frame position `end`.
function flush(own b: Buffers, c: Candidates, k: i32, end: i32, memory: i32, delay: i32, gain: i32, shift: i32): Buffers {
  let Buffers { output, shape, excitation, whitened, pulses, delayed_gain, at, ltp_at, ring } = b;
  let last = ring + delay;
  for i in 0..delay {
    last = (last + DELAY - 1) % DELAY;
    let entry = k * DELAY + last;
    let position = end - delay + i;
    pulses = pulses.with(position, math.rshift_round32(c.q[entry], 10));
    output = output.with(memory + position, math.sat16(math.rshift_round32(math.smulww(c.xq[entry], gain), shift)));
    shape = shape.with(at - delay + i, c.shape[entry]);
  }
  return Buffers { output: output, shape: shape, excitation: excitation, whitened: whitened, pulses: pulses, delayed_gain: delayed_gain, at: at, ltp_at: ltp_at, ring: ring };
}
```

## Scale

The quantizer works on signals divided by the gain of the subframe.
A new gain therefore scales the state.

```fern
<<scale>>=
function scaled(own values: i32[], from: i32, to: i32, factor_q16: i32): i32[] {
  for i in from..to {
    values = values.with(i, math.smulww(factor_q16, values[i]));
  }
  return values;
}

function scale_candidates(own c: Candidates, factor_q16: i32): Candidates {
  let Candidates { lpc, random, q, xq, prediction, shape, ar, lf, diff, seed, first_seed, cost } = c;
  let n = cost.len();
  for k in 0..n {
    lpc = scaled(lpc, k * LPC_ROW, k * LPC_ROW + HISTORY, factor_q16);
  }
  prediction = scaled(prediction, 0, n * DELAY, factor_q16);
  shape = scaled(shape, 0, n * DELAY, factor_q16);
  ar = scaled(ar, 0, n * AR_ROW, factor_q16);
  lf = scaled(lf, 0, n, factor_q16);
  diff = scaled(diff, 0, n, factor_q16);
  return Candidates { lpc: lpc, random: random, q: q, xq: xq, prediction: prediction, shape: shape, ar: ar, lf: lf, diff: diff, seed: seed, first_seed: first_seed, cost: cost };
}

// The LTP history in the scale of the subframe, after the filter changed.
function scale_whitened(own excitation: i32[], whitened: [i32], ltp_at: i32, lag: i32, inverse_q31: i32): i32[] {
  for i in ltp_at - lag - 2..ltp_at {
    excitation = excitation.with(i, math.smulwb(inverse_q31, whitened[i]));
  }
  return excitation;
}
```

## Sample

`levels` gives the two nearest quantization levels of a residual.
The first result is the lower level.

```fern
<<sample>>=
function levels(residual_q10: i32, offset: i32, lambda_q10: i32): (i32, i32) {
  let q = residual_q10 - offset;
  let index = q >> 10;
  if (lambda_q10 > 2048) {
    let bias = lambda_q10 / 2 - 512;
    index = if (q > bias) { q - bias >> 10 } else if (q < -bias) { q + bias >> 10 } else if (q < 0) { -1 } else { 0 };
  }
  if (index > 0) {
    let low = (index << 10) - LEVEL_ADJUST_Q10 + offset;
    return (low, low + 1024);
  }
  if (index == 0) {
    return (offset, offset + 1024 - LEVEL_ADJUST_Q10);
  }
  if (index == -1) {
    return (offset - (1024 - LEVEL_ADJUST_Q10), offset);
  }
  let low = (index << 10) + LEVEL_ADJUST_Q10 + offset;
  return (low, low + 1024);
}

function level_cost(residual_q10: i32, level: i32, lambda_q10: i32): i32 {
  let error = residual_q10 - level;
  return math.smlabb(math.smulbb(math.abs32(level), lambda_q10), error, error) >> 10;
}

function short_prediction(lpc: [i32], at: i32, coefficients: [i32]): i32 {
  let order = coefficients.len();
  let sum = order >> 1;
  for j in 0..order {
    sum = math.smlawb(sum, lpc[at - j], coefficients[j]);
  }
  return sum << 4;
}

// The warped noise-shaping filter of one candidate.
function shape_filter(own ar: i32[], row: i32, diff: i32, r: Request, shaping_at: i32): (i32[], i32) {
  let order = r.shaping_order;
  let warping = r.warping_q16;
  let coefficients = r.shaping_q13;
  let carry = diff;
  let sum = order >> 1;
  let before = ar[row];
  let value = math.smlawb(carry, before, warping);
  for j in 0..order - 1 {
    let next = ar[row + j + 1];
    ar = ar.with(row + j, value);
    sum = math.smlawb(sum, value, coefficients[shaping_at + j]);
    let following = math.smlawb(before, next - value, warping);
    before = next;
    value = following;
  }
  ar = ar.with(row + order - 1, value);
  sum = math.smlawb(sum, value, coefficients[shaping_at + order - 1]);
  return (ar, sum << 1);
}
```

## Subframe

Each candidate gives two choices for a sample.
The search drops the candidates that disagree with the best one on the oldest sample.
It then replaces the worst first choice with the best second choice, when that costs less.

```fern
<<subframe>>=
struct Subframe { index: i32, lag: i32, since_reset: i32, delay: i32, memory: i32, length: i32, offset_q10: i32 }

// The fields of a choice in `choices`: level, cost, output, low-frequency
// state, difference, shaped error, and excitation.
const CHOICE: i32 = 7;

function choice(own choices: i32[], at: i32, level: i32, cost: i32, negative: boolean, ltp: i32, lpc: i32, x_q10: i32, ar_q14: i32, low_q14: i32): i32[] {
  let excitation = (if (negative) { -(level << 4) } else { level << 4 }) + ltp;
  let xq = excitation + lpc;
  let diff = xq - (x_q10 << 4);
  let lf = diff - ar_q14;
  return choices.with(at, level).with(at + 1, cost).with(at + 2, xq).with(at + 3, lf).with(at + 4, diff).with(at + 5, math.sub_sat32(lf, low_q14)).with(at + 6, excitation);
}

// The oldest random state of each candidate must agree with the best one.
function reject(own choices: i32[], random: [i32], n: i32, last: i32): (i32[], i32) {
  let best = 0;
  for k in 1..n {
    if (choices[k * 2 * CHOICE + 1] < choices[best * 2 * CHOICE + 1]) {
      best = k;
    }
  }
  for k in 0..n {
    if (random[k * DELAY + last] != random[best * DELAY + last]) {
      let at = k * 2 * CHOICE;
      choices = choices.with(at + 1, choices[at + 1] + REJECT_Q10).with(at + CHOICE + 1, choices[at + CHOICE + 1] + REJECT_Q10);
    }
  }
  return (choices, best);
}

// The candidate with the worst first choice, the one with the best second
// choice, and if the second is better.
function exchange(choices: [i32], n: i32): (i32, i32, boolean) {
  let worst = 0;
  let best = 0;
  for k in 1..n {
    let at = k * 2 * CHOICE;
    if (choices[at + 1] > choices[worst * 2 * CHOICE + 1]) {
      worst = k;
    }
    if (choices[at + CHOICE + 1] < choices[best * 2 * CHOICE + CHOICE + 1]) {
      best = k;
    }
  }
  return (worst, best, choices[best * 2 * CHOICE + CHOICE + 1] < choices[worst * 2 * CHOICE + 1]);
}

function copy_row(own values: i32[], to: i32, from: i32, count: i32): i32[] {
  for i in 0..count {
    values = values.with(to + i, values[from + i]);
  }
  return values;
}

// fern-lint: allow cyclomatic-complexity
// One loop holds the arrays of all candidates, so that no call moves them.
function subframe(own c: Candidates, own b: Buffers, r: Request, s: Subframe, coefficients: [i32], x_q10: [i32]): (Candidates, Buffers) {
  let Candidates { lpc, random, q, xq, prediction, shape: errors, ar, lf, diff, seed, first_seed, cost } = c;
  let Buffers { output, shape, excitation, whitened, pulses, delayed_gain, at, ltp_at, ring } = b;
  let n = r.candidates;
  let voiced = r.signal == 3;
  let base = s.index * s.length;
  let shaping_at = s.index * r.shaping_order;
  let gain_q10 = r.gains_q16[s.index] >> 6;
  let harmonic = r.harmonic_q14[s.index] >> 2;
  let harmonic_center = r.harmonic_q14[s.index] >> 1;
  let tilt = r.tilt_q14[s.index];
  let low = r.low_q14[s.index];
  let choices = pcm.zeros(n * 2 * CHOICE);
  for i in 0..s.length {
    let ltp = 0;
    if (voiced) {
      ltp = 2;
      for j in 0..5 {
        ltp = math.smlawb(ltp, excitation[ltp_at - s.lag + 2 - j], r.ltp_q14[s.index * 5 + j]);
      }
      ltp <<= 1;
    }
    let long = 0;
    if (s.lag > 0) {
      let from = at - s.lag + 1;
      let sum = math.smulwb(math.add_sat32(shape[from], shape[from - 2]), harmonic);
      long = ltp - (math.smlawb(sum, shape[from - 1], harmonic_center) << 2);
    }
    let x = x_q10[i];
    for k in 0..n {
      let random_state = math.silk_rand(seed[k]);
      seed = seed.with(k, random_state);
      let short = short_prediction(lpc, k * LPC_ROW + HISTORY - 1 + i, coefficients);
      let (next_ar, filtered) = shape_filter(ar, k * AR_ROW, diff[k], r, shaping_at);
      ar = next_ar;
      let ar_q14 = math.smlawb(filtered, lf[k], tilt) << 2;
      let low_q14 = math.smlawt(math.smulwb(errors[k * DELAY + ring], low), lf[k], low) << 2;
      let shaped = math.sub_sat32(long + short, math.add_sat32(ar_q14, low_q14));
      let residual = x - math.rshift_round32(shaped, 4);
      let negative = random_state < 0;
      residual = math.clamp(-31744, if (negative) { -residual } else { residual }, 30720);
      let (q1, q2) = levels(residual, s.offset_q10, r.lambda_q10);
      let cost1 = level_cost(residual, q1, r.lambda_q10);
      let cost2 = level_cost(residual, q2, r.lambda_q10);
      let first = cost1 < cost2;
      let to = k * 2 * CHOICE;
      choices = choice(choices, to, if (first) { q1 } else { q2 }, cost[k] + (if (first) { cost1 } else { cost2 }), negative, ltp, short, x, ar_q14, low_q14);
      choices = choice(choices, to + CHOICE, if (first) { q2 } else { q1 }, cost[k] + (if (first) { cost2 } else { cost1 }), negative, ltp, short, x, ar_q14, low_q14);
    }
    ring = (ring + DELAY - 1) % DELAY;
    let last = (ring + s.delay) % DELAY;
    let (kept, best) = reject(choices, random, n, last);
    choices = kept;
    let (to, from, better) = exchange(choices, n);
    // The copy can change candidate `best`, and libopus reads it after that.
    if (better) {
      if (to != from) {
        lpc = copy_row(lpc, to * LPC_ROW + i, from * LPC_ROW + i, HISTORY);
        random = copy_row(random, to * DELAY, from * DELAY, DELAY);
        q = copy_row(q, to * DELAY, from * DELAY, DELAY);
        xq = copy_row(xq, to * DELAY, from * DELAY, DELAY);
        prediction = copy_row(prediction, to * DELAY, from * DELAY, DELAY);
        errors = copy_row(errors, to * DELAY, from * DELAY, DELAY);
        ar = copy_row(ar, to * AR_ROW, from * AR_ROW, AR_ROW);
        seed = seed.with(to, seed[from]);
        first_seed = first_seed.with(to, first_seed[from]);
      }
      choices = copy_row(choices, to * 2 * CHOICE, from * 2 * CHOICE + CHOICE, CHOICE);
    }
    if (s.since_reset > 0 || i >= s.delay) {
      let entry = best * DELAY + last;
      pulses = pulses.with(base + i - s.delay, math.rshift_round32(q[entry], 10));
      output = output.with(s.memory + base + i - s.delay, math.sat16(math.rshift_round32(math.smulww(xq[entry], delayed_gain[last]), 8)));
      shape = shape.with(at - s.delay, errors[entry]);
      excitation = excitation.with(ltp_at - s.delay, prediction[entry]);
    }
    at += 1;
    ltp_at += 1;
    for k in 0..n {
      let from = k * 2 * CHOICE;
      let entry = k * DELAY + ring;
      let level = choices[from];
      let value = choices[from + 2];
      cost = cost.with(k, choices[from + 1]);
      lf = lf.with(k, choices[from + 3]);
      diff = diff.with(k, choices[from + 4]);
      lpc = lpc.with(k * LPC_ROW + HISTORY + i, value);
      xq = xq.with(entry, value);
      q = q.with(entry, level);
      prediction = prediction.with(entry, choices[from + 6] << 1);
      errors = errors.with(entry, choices[from + 5]);
      let mixed = seed[k] + math.rshift_round32(level, 10);
      seed = seed.with(k, mixed);
      random = random.with(entry, mixed);
    }
    delayed_gain = delayed_gain.with(ring, gain_q10);
  }
  for k in 0..n {
    lpc = copy_row(lpc, k * LPC_ROW, k * LPC_ROW + s.length, HISTORY);
  }
  return (Candidates { lpc: lpc, random: random, q: q, xq: xq, prediction: prediction, shape: errors, ar: ar, lf: lf, diff: diff, seed: seed, first_seed: first_seed, cost: cost }, Buffers { output: output, shape: shape, excitation: excitation, whitened: whitened, pulses: pulses, delayed_gain: delayed_gain, at: at, ltp_at: ltp_at, ring: ring });
}
```

## Frame

A voiced frame that interpolates its filter starts a new LTP history at its middle.
The best candidate is then final, and the search starts again from it.

```fern
<<frame>>=
function decision_delay(r: Request, previous_lag: i32, length: i32): i32 {
  let delay = if (length < DELAY) { length } else { DELAY };
  if (r.signal == 3) {
    for lag in r.lags {
      delay = if (lag - 3 < delay) { lag - 3 } else { delay };
    }
  } else if (previous_lag > 0 && previous_lag - 3 < delay) {
    delay = previous_lag - 3;
  }
  return delay;
}

// The best candidate is final. The others leave the search.
function restart(own c: Candidates): Candidates {
  let best = winner(c.cost);
  let cost = c.cost;
  for k in 0..cost.len() {
    if (k != best) {
      cost = cost.with(k, cost[k] + REJECT_Q10);
    }
  }
  return Candidates { ...c, cost: cost };
}

function valid_rows(r: Request): boolean {
  let n = r.gains_q16.len();
  if (n != 2 && n != 4 || r.lags.len() != n || r.ltp_q14.len() != 5 * n || r.shaping_q13.len() != r.shaping_order * n) {
    return false;
  }
  return r.harmonic_q14.len() == n && r.tilt_q14.len() == n && r.low_q14.len() == n;
}

function valid_filters(st: State, r: Request): boolean {
  let order = if (st.rate == 16) { 16 } else { 10 };
  if (r.lpc.len() != order || r.first_lpc.len() != 0 && r.first_lpc.len() != order) {
    return false;
  }
  return r.shaping_order >= 2 && r.shaping_order <= 24;
}

function valid_values(st: State, r: Request): boolean {
  for gain in r.gains_q16 {
    if (gain <= 0) {
      return false;
    }
  }
  if (r.signal != 3) {
    return r.signal == 1 || r.signal == 2;
  }
  for lag in r.lags {
    if (lag < 2 * st.rate || lag > 18 * st.rate) {
      return false;
    }
  }
  return true;
}

function valid(st: State, r: Request): boolean {
  if (st.rate != 8 && st.rate != 12 && st.rate != 16 || st.output.len() != 40 * st.rate || r.candidates < 1 || r.candidates > 4) {
    return false;
  }
  return valid_rows(r) && valid_filters(st, r) && valid_values(st, r) && r.input.len() == 5 * st.rate * r.gains_q16.len();
}

function scaled_input(input: [i32], from: i32, length: i32, inverse_q26: i32): i32[] {
  let out: i32[] = [];
  for i in from..from + length {
    out = out.append(math.smulww(input[i], inverse_q26));
  }
  return out;
}

// fern-lint: allow cyclomatic-complexity
pub function quantize(own st: State, r: Request): Result[Quantized, pcm.AudioError] {
  if (!valid(st, r)) {
    return Err(pcm.Header);
  }
  let length = 5 * st.rate;
  let memory = 20 * st.rate;
  let subframes = r.gains_q16.len();
  let total = subframes * length;
  let delay = decision_delay(r, st.lag, length);
  let voiced = r.signal == 3;
  let interpolated = r.first_lpc.len() != 0;
  let c = candidates(st, r);
  let State { rate, output: output0, shape: shape0, lpc: _, ar: _, lf: _, diff: _, lag, gain_q16 } = st;
  let b = Buffers { output: output0, shape: shape0, excitation: pcm.zeros(memory + total), whitened: pcm.zeros(memory + total), pulses: pcm.zeros(total), delayed_gain: pcm.zeros(DELAY), at: memory, ltp_at: memory, ring: 0 };
  let since_reset = 0;
  for k in 0..subframes {
    let coefficients = if (interpolated && k < 2) { r.first_lpc } else { r.lpc };
    let whiten = voiced && (k == 0 || interpolated && k == 2);
    if (voiced) {
      lag = r.lags[k];
    }
    if (whiten) {
      if (k == 2) {
        b = flush(b, c, winner(c.cost), 2 * length, memory, delay, r.gains_q16[1], 14);
        c = restart(c);
        since_reset = 0;
      }
      let start = memory - lag - coefficients.len() - 2;
      b = Buffers { ...b, whitened: core.analysis_filter(b.whitened, b.output, coefficients, start, k * length, memory - start), ltp_at: memory };
    }
    let gain = r.gains_q16[k];
    let inverse_q31 = math.inverse32_varq(gain, 47);
    let x = scaled_input(r.input, k * length, length, math.rshift_round32(inverse_q31, 5));
    if (whiten) {
      let inverse = if (k == 0) { math.smulwb(inverse_q31, r.ltp_scale_q14) << 2 } else { inverse_q31 };
      b = Buffers { ...b, excitation: scale_whitened(b.excitation, b.whitened, b.ltp_at, lag, inverse) };
    }
    if (gain != gain_q16) {
      let factor = math.div32_varq(gain_q16, gain, 16);
      b = Buffers { ...b, shape: scaled(b.shape, b.at - memory, b.at, factor) };
      if (voiced && !whiten) {
        b = Buffers { ...b, excitation: scaled(b.excitation, b.ltp_at - lag - 2, b.ltp_at - delay, factor) };
      }
      c = scale_candidates(c, factor);
      gain_q16 = gain;
    }
    let s = Subframe { index: k, lag: lag, since_reset: since_reset, delay: delay, memory: memory, length: length, offset_q10: offset_q10(r.signal, r.high_offset) };
    let (next_c, next_b) = subframe(c, b, r, s, coefficients, x);
    c = next_c;
    b = next_b;
    since_reset += 1;
  }
  let best = winner(c.cost);
  b = flush(b, c, best, total, memory, delay, r.gains_q16[subframes - 1] >> 6, 8);
  let Buffers { output, shape, excitation: _, whitened: _, pulses, delayed_gain: _, at: _, ltp_at: _, ring: _ } = b;
  let next = State {
    rate: rate, output: copy_row(output, 0, total, memory), shape: copy_row(shape, 0, total, memory),
    lpc: row(c.lpc, best * LPC_ROW, HISTORY), ar: row(c.ar, best * AR_ROW, AR_ROW),
    lf: c.lf[best], diff: c.diff[best], lag: r.lags[subframes - 1], gain_q16: gain_q16,
  };
  return Ok(Quantized { state: next, pulses: pulses, seed: c.first_seed[best] });
}

function row(values: [i32], at: i32, count: i32): i32[] {
  let out: i32[] = [];
  for i in at..at + count {
    out = out.append(values[i]);
  }
  return out;
}
```
