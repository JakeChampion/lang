# SILK pitch search

This module finds the pitch lags of the four or two subframes of a frame.
It searches the prediction residual at 4 kHz, then at 8 kHz, and then at the internal rate.
A lag contour gives the lag of each subframe from one common lag.

`search` takes 20 ms of history and then the frame. It uses the middle complexity of libopus.

The implementation derives from `pitch_analysis_core_FLP.c`, `resampler_down2.c`, `resampler_down2_3.c` and `sort_FLP.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK pitch lag search in three stages.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/f64";
import "std/opus/pitch";
import "std/opus/silk/analysis";
import "std/opus/silk/math";
import "std/opus/silk/tables";

<<decimation>>
<<coarse>>
<<middle>>
<<fine>>
<<search>>
```

## Decimation

```fern
<<decimation>>=
function samples(x: [f32], count: i32): i32[] {
  let out: i32[] = [];
  for i in 0..count {
    out = out.append(math.sat16(analysis.nearest(x[i])));
  }
  return out;
}

function halved(x: [i32]): i32[] {
  let s0 = 0;
  let s1 = 0;
  let out: i32[] = [];
  for k in 0..x.len() / 2 {
    let even = x[2 * k] << 10;
    let y = even - s0;
    let a = math.smlawb(y, y, -25727);
    let sum = s0 + a;
    s0 = even + a;
    let odd = x[2 * k + 1] << 10;
    let b = math.smulwb(odd - s1, 9872);
    sum += s1 + b;
    s1 = odd + b;
    out = out.append(math.sat16(math.rshift_round32(sum, 11)));
  }
  return out;
}

// Two output samples for each three input samples.
function two_thirds(x: [i32]): i32[] {
  let s0 = 0;
  let s1 = 0;
  let filtered = [0, 0, 0, 0];
  for value in x {
    let y = s0 + (value << 8);
    filtered = filtered.append(y);
    s0 = math.smlawb(s1, y << 2, -2797);
    s1 = math.smulwb(y << 2, -6507);
  }
  let out: i32[] = [];
  let left = x.len();
  let at = 0;
  while (left > 2) {
    let (a, b, c, d) = (filtered[at], filtered[at + 1], filtered[at + 2], filtered[at + 3]);
    let first = math.smlawb(math.smlawb(math.smlawb(math.smulwb(a, 4697), b, 10739), c, 8276), d, 1567);
    let second = math.smlawb(math.smlawb(math.smlawb(math.smulwb(b, 1567), c, 8276), d, 10739), filtered[at + 4], 4697);
    out = out.append(math.sat16(math.rshift_round32(first, 6))).append(math.sat16(math.rshift_round32(second, 6)));
    at += 3;
    left -= 3;
  }
  return out;
}

function floats(x: [i32]): f32[] {
  let out: f32[] = [];
  for value in x {
    out = out.append(value as f32);
  }
  return out;
}

// The residual at 8 kHz as integers.
function at_8khz(x: [f32], rate: i32, count: i32): i32[] {
  let input = samples(x, count);
  if (rate == 16) {
    return halved(input);
  }
  return if (rate == 12) { two_thirds(input) } else { input };
}

// The residual at 4 kHz, after a low-pass filter of two taps.
function at_4khz(x: [i32]): f32[] {
  let half = halved(x);
  let out: f32[] = [];
  for i in 0..half.len() {
    let before = if (i == 0) { 0 } else { half[i - 1] };
    out = out.append(math.sat16(half[i] + before) as f32);
  }
  return out;
}
```

## Coarse search

The coarse search gives the six lags at 4 kHz with the highest correlation.
A long lag gets a small penalty.

```fern
<<coarse>>=
const COARSE_MIN: i32 = 8;

const COARSE_MAX: i32 = 72;

const COARSE_LAGS: i32 = 6;

function coarse_correlation(x: [f32], subframes: i32): f32[] {
  let length = 40;
  let out = analysis.zeros(COARSE_MAX + 1);
  for k in 0..subframes >> 1 {
    let target = 80 + k * length;
    let cross = pitch.pitch_xcorr(x, target, x, target - COARSE_MAX, length, COARSE_MAX - COARSE_MIN + 1).xcorr;
    let normalizer = analysis.energy(x, target, length) + analysis.energy(x, target - COARSE_MIN, length) + (length as f32 * 4000.0f32) as f64;
    for lag in COARSE_MIN..COARSE_MAX + 1 {
      if (lag > COARSE_MIN) {
        let enters = x[target - lag] as f64;
        let leaves = x[target - lag + length] as f64;
        normalizer += enters * enters - leaves * leaves;
      }
      out = out.with(lag, out[lag] + (2.0 * (cross[COARSE_MAX - lag] as f64) / normalizer) as f32);
    }
  }
  for lag in COARSE_MIN..COARSE_MAX + 1 {
    out = out.with(lag, out[lag] - out[lag] * (lag as f32) / 4096.0f32);
  }
  return out;
}

// The lags with the largest values in decreasing order. The first of two
// equal values comes first.
function largest(values: [f32]): i32[] {
  let out: i32[] = [];
  for lag in COARSE_MIN..COARSE_MAX + 1 {
    if (out.len() < COARSE_LAGS) {
      out = out.append(lag);
    } else if (values[lag] > values[out[COARSE_LAGS - 1]]) {
      out = out.with(COARSE_LAGS - 1, lag);
    } else {
      continue;
    }
    let j = out.len() - 1;
    while (j > 0 && values[lag] > values[out[j - 1]]) {
      out = out.with(j, out[j - 1]).with(j - 1, lag);
      j -= 1;
    }
  }
  return out;
}
```

## Middle search

The middle search examines the lags at 8 kHz that are near a coarse lag.
A lag near the lag of the previous frame gets a preference.

```fern
<<middle>>=
const MIDDLE_MIN: i32 = 16;

const MIDDLE_MAX: i32 = 143;

const MIDDLE_ROW: i32 = 149;

// The marks spread by one lag to each side, and then by two or three.
function spread(own marks: i32[], reach: i32): i32[] {
  let lag = MIDDLE_MAX + 3;
  while (lag >= MIDDLE_MIN) {
    let sum = marks[lag];
    for j in 1..reach + 1 {
      sum += marks[lag - j];
    }
    marks = marks.with(lag, sum);
    lag -= 1;
  }
  return marks;
}

// The lags to search, and the lags whose correlation the contours need.
function middle_lags(coarse: [i32]): (i32[], i32[]) {
  let marks: i32[] = [];
  for _ in 0..MIDDLE_ROW {
    marks = marks.append(0);
  }
  for lag in coarse {
    marks = marks.with(2 * lag, 1);
  }
  marks = spread(marks, 2);
  let search: i32[] = [];
  for lag in MIDDLE_MIN..MIDDLE_MAX + 1 {
    if (marks[lag + 1] > 0) {
      search = search.append(lag);
    }
  }
  marks = spread(marks, 3);
  let compute: i32[] = [];
  for lag in MIDDLE_MIN..MIDDLE_MAX + 4 {
    if (marks[lag] > 0) {
      compute = compute.append(lag - 2);
    }
  }
  return (search, compute);
}

function middle_correlation(x: [f32], lags: [i32], subframes: i32): f32[] {
  let out = analysis.zeros(subframes * MIDDLE_ROW);
  for k in 0..subframes {
    let target = 160 + k * 40;
    let own_energy = analysis.energy(x, target, 40) + 1.0;
    for lag in lags {
      let cross = analysis.inner_product(x, target - lag, x, target, 40);
      if (cross > 0.0) {
        out = out.with(k * MIDDLE_ROW + lag, (2.0 * cross / (analysis.energy(x, target - lag, 40) + own_energy)) as f32);
      }
    }
  }
  return out;
}

function log2(x: f32): f32 {
  return (3.32192809488736 * (x as f64).log10()) as f32;
}

// The change of lag of a subframe. Only an 8 kHz frame of 20 ms has more
// than three contours at this stage.
function middle_contour(contour: i32, subframe: i32, subframes: i32): i32 {
  if (subframes == 2) {
    return if (contour == subframe + 1) { 1 } else { 0 };
  }
  return tables.CODEBOOK_SUBFRAME_PITCH_COUNTER_NARROWBAND20_MS[contour * 4 + subframe];
}

struct Middle { lag: i32, contour: i32, correlation: f32 }

// The lag of the previous frame at 8 kHz, or 0.
function previous_at_8khz(lag: i32, rate: i32): i32 {
  return if (rate == 12) { 2 * lag / 3 } else if (rate == 16) { lag >> 1 } else { lag };
}

// fern-lint: allow cyclomatic-complexity
function middle_search(c: [f32], lags: [i32], previous: i32, previous_correlation: f32, threshold: f32, rate: i32, subframes: i32): Middle {
  let count = subframes as f32;
  let contours = if (subframes == 4 && rate == 8) { 11 } else { 3 };
  let previous_log = if (previous > 0) { log2(previous as f32) } else { 0.0f32 };
  let best = Middle { lag: -1, contour: 0, correlation: 0.0f32 };
  let best_biased = -1000.0f32;
  for lag in lags {
    let value = -1000.0f32;
    let contour = 0;
    for j in 0..contours {
      let sum = 0.0f32;
      for i in 0..subframes {
        sum += c[i * MIDDLE_ROW + lag + middle_contour(j, i, subframes)];
      }
      if (sum > value) {
        value = sum;
        contour = j;
      }
    }
    let lag_log = log2(lag as f32);
    let biased = value - 0.2f32 * count * lag_log;
    if (previous > 0) {
      let change = lag_log - previous_log;
      change *= change;
      biased -= 0.2f32 * count * previous_correlation * change / (change + 0.5f32);
    }
    if (biased > best_biased && value > count * threshold) {
      best_biased = biased;
      best = Middle { lag: lag, contour: contour, correlation: value };
    }
  }
  return best;
}
```

## Fine search

The fine search examines five lags at 12 or 16 kHz with each contour.

```fern
<<fine>>=
const FINE_LOW: i32[] = [-6, -2, -1, -5];

const FINE_HIGH: i32[] = [10, 6, 6, 10];

const FINE_LOW_10_MS: i32[] = [-3, -2];

const FINE_HIGH_10_MS: i32[] = [7, 7];

function fine_contour(contour: i32, subframe: i32, subframes: i32): i32 {
  if (subframes == 2) {
    return tables.CODEBOOK_SUBFRAME_PITCH_COUNTER_MEDIUMBAND_OR_WIDEBAND10_MS[contour * 2 + subframe];
  }
  return tables.CODEBOOK_SUBFRAME_PITCH_COUNTER_MEDIUMBAND_OR_WIDEBAND20_MS[contour * 4 + subframe];
}

const FINE_ROW: i32 = 22;

struct Fine { cross: f32[], energy: f32[], low: i32[] }

// The correlation and the energy at each lag of each subframe. A row
// starts at the lag `start + low`.
function fine_rows(x: [f32], start: i32, length: i32, subframes: i32): Fine {
  let (low, high) = if (subframes == 2) { (FINE_LOW_10_MS, FINE_HIGH_10_MS) } else { (FINE_LOW, FINE_HIGH) };
  let cross = analysis.zeros(subframes * FINE_ROW);
  let energies = analysis.zeros(subframes * FINE_ROW);
  for k in 0..subframes {
    let target = (4 + k) * length;
    let count = high[k] - low[k] + 1;
    let values = pitch.pitch_xcorr(x, target, x, target - start - high[k], length, count).xcorr;
    let from = target - start - low[k];
    let sum = analysis.energy(x, from, length) + 0.001;
    for i in 0..count {
      if (i > 0) {
        let leaves = x[from + length - i] as f64;
        let enters = x[from - i] as f64;
        sum -= leaves * leaves;
        sum += enters * enters;
      }
      cross = cross.with(k * FINE_ROW + i, values[count - 1 - i]);
      energies = energies.with(k * FINE_ROW + i, sum as f32);
    }
  }
  return Fine { cross: cross, energy: energies, low: low };
}

function fine_search(x: [f32], lag: i32, rate: i32, subframes: i32): (i32, i32) {
  let length = 5 * rate;
  let min = 2 * rate;
  let max = 18 * rate - 1;
  let start = if (lag - 2 > min) { lag - 2 } else { min };
  let end = if (lag + 2 < max) { lag + 2 } else { max };
  let rows = fine_rows(x, start, length, subframes);
  let bias = 0.05f32 / (lag as f32);
  let own_energy = analysis.energy(x, 4 * length, subframes * length) + 1.0;
  let best = -1000.0f32;
  let best_lag = lag;
  let best_contour = 0;
  for d in start..end + 1 {
    for j in 0..if (subframes == 2) { 12 } else { 24 } {
      let cross = 0.0;
      let total = own_energy;
      for k in 0..subframes {
        let at = k * FINE_ROW + fine_contour(j, k, subframes) - rows.low[k] + d - start;
        cross += rows.cross[at] as f64;
        total += rows.energy[at] as f64;
      }
      let value = 0.0f32;
      if (cross > 0.0) {
        value = (2.0 * cross / total) as f32;
        value *= 1.0f32 - bias * (j as f32);
      }
      // libopus tests the range with the 20 ms contours for each frame size.
      if (value > best && d + fine_contour(j, 0, 4) <= max) {
        best = value;
        best_lag = d;
        best_contour = j;
      }
    }
  }
  return (best_lag, best_contour);
}
```

## Search

```fern
<<search>>=
// `lag` is the common lag, and `lags` holds the lag of each subframe. An
// unvoiced frame has 0 for each.
pub struct Pitch { voiced: boolean, lag: i32, contour: i32, lags: i32[], correlation: f32 }

pub function unvoiced(subframes: i32): Pitch {
  return Pitch { voiced: false, lag: 0, contour: 0, lags: if (subframes == 2) { [0, 0] } else { [0, 0, 0, 0] }, correlation: 0.0f32 };
}

// `previous_lag` and `previous_correlation` are those of the last frame.
// A lag stays in the coarse search when its correlation is above
// `coarse_threshold` times the best one. `threshold` is the smallest
// correlation of a voiced frame.
pub function search(x: [f32], previous_lag: i32, previous_correlation: f32, coarse_threshold: f32, threshold: f32, rate: i32, subframes: i32): Pitch {
  let integers = at_8khz(x, rate, (4 + subframes) * 5 * rate);
  let coarse = coarse_correlation(at_4khz(integers), subframes);
  let best = largest(coarse);
  let top = coarse[best[0]];
  if (top < 0.2f32) {
    return unvoiced(subframes);
  }
  let kept: i32[] = [];
  for lag in best {
    if (!(coarse[lag] > coarse_threshold * top)) {
      break;
    }
    kept = kept.append(lag);
  }
  let (lags, compute) = middle_lags(kept);
  let c = if (rate == 8) { middle_correlation(x, compute, subframes) } else { middle_correlation(floats(integers), compute, subframes) };
  let middle = middle_search(c, lags, previous_at_8khz(previous_lag, rate), previous_correlation, threshold, rate, subframes);
  if (middle.lag < 0) {
    return unvoiced(subframes);
  }
  let lag = middle.lag;
  let contour = middle.contour;
  if (rate > 8) {
    lag = if (rate == 12) { math.rshift_round32(3 * lag, 1) } else { 2 * lag };
    let (fine_lag, chosen) = fine_search(x, math.clamp(2 * rate, lag, 18 * rate - 1), rate, subframes);
    lag = fine_lag;
    contour = chosen;
  }
  let out: i32[] = [];
  for k in 0..subframes {
    let change = if (rate == 8) { middle_contour(contour, k, subframes) } else { fine_contour(contour, k, subframes) };
    out = out.append(math.clamp(2 * rate, lag + change, 18 * rate));
  }
  return Pitch { voiced: true, lag: lag, contour: contour, lags: out, correlation: middle.correlation / (subframes as f32) };
}
```
