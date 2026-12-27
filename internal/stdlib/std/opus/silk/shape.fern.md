# SILK noise shaping analysis

This module finds the noise-shaping filters and the first gains of a frame.
The filters let more quantization noise through where the signal is strong, because the signal then hides the noise.

The implementation derives from `noise_shape_analysis_FLP.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK noise shaping analysis.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/f64";
import "std/opus/silk/analysis";

<<types>>
<<warping>>
<<levels>>
<<analysis>>
```

## Types

```fern
<<types>>=
// The smoothed values that a frame passes to the next one.
pub struct State { harmonic: f32, tilt: f32 }

// `quality_q15` holds the input quality of the two lowest bands.
// `correlation` is the pitch correlation of a voiced frame.
pub struct Request {
  rate: i32,
  subframes: i32,
  voiced: boolean,
  snr_db_q7: i32,
  activity_q8: i32,
  quality_q15: i32[],
  constant_rate: boolean,
  correlation: f32,
  prediction_gain: f32,
  lags: i32[],
}

// `ar`, `gains`, `low_ma`, `low_ar`, `harmonic` and `tilt` hold values for
// each subframe.
pub struct Shape {
  state: State,
  high_offset: boolean,
  input_quality: f32,
  coding_quality: f32,
  gains: f32[],
  ar: f32[],
  low_ma: f32[],
  low_ar: f32[],
  harmonic: f32[],
  tilt: f32[],
}

pub const ORDER: i32 = 16;

pub const WARPING_Q16: i32 = 983;

const COEFFICIENT_LIMIT: f32 = 3.999f32;
```

## Warped filters

```fern
<<warping>>=
function warped_gain(coefficients: [f32], warping: f32): f32 {
  let lambda = -warping;
  let gain = coefficients[ORDER - 1];
  let i = ORDER - 2;
  while (i >= 0) {
    gain = lambda * gain + coefficients[i];
    i -= 1;
  }
  return 1.0f32 / (1.0f32 - lambda * gain);
}

function scaled(own coefficients: f32[], gain: f32): f32[] {
  for i in 0..coefficients.len() {
    coefficients = coefficients.with(i, coefficients[i] * gain);
  }
  return coefficients;
}

// The filter with a first tap of 1, and the gain that this needs.
function to_monic(own coefficients: f32[], lambda: f32): (f32[], f32) {
  let i = ORDER - 1;
  while (i > 0) {
    coefficients = coefficients.with(i - 1, coefficients[i - 1] - lambda * coefficients[i]);
    i -= 1;
  }
  let gain = (1.0f32 - lambda * lambda) / (1.0f32 + lambda * coefficients[0]);
  return (scaled(coefficients, gain), gain);
}

function largest(coefficients: [f32]): (f32, i32) {
  let top = -1.0f32;
  let at = 0;
  for i in 0..coefficients.len() {
    let size = if (coefficients[i] < 0.0f32) { -coefficients[i] } else { coefficients[i] };
    if (size > top) {
      top = size;
      at = i;
    }
  }
  return (top, at);
}

// The monic filter with each coefficient in the range of the quantizer.
function limited_monic(own coefficients: f32[], lambda: f32): f32[] {
  let (filter, gain) = to_monic(coefficients, lambda);
  for iteration in 0..10 {
    let (top, at) = largest(filter);
    if (top <= COEFFICIENT_LIMIT) {
      break;
    }
    for i in 1..ORDER {
      filter = filter.with(i - 1, filter[i - 1] + lambda * filter[i]);
    }
    filter = scaled(filter, 1.0f32 / gain);
    let chirp = 0.99f32 - (0.8f32 + 0.1f32 * (iteration as f32)) * (top - COEFFICIENT_LIMIT) / (top * ((at + 1) as f32));
    let (next, next_gain) = to_monic(analysis.expand_bandwidth(filter, chirp), lambda);
    filter = next;
    gain = next_gain;
  }
  return filter;
}
```

## Levels

```fern
<<levels>>=
pub function sigmoid(x: f32): f32 {
  return (1.0 / (1.0 + (-(x as f64)).exp())) as f32;
}

function log2(x: f64): f32 {
  return (3.32192809488736 * x.log10()) as f32;
}

// If the energy of the residual changes little in the frame. Such a frame
// uses the high quantization offset.
function steady(residual: [f32], at: i32, rate: i32, subframes: i32): boolean {
  let count = 2 * rate;
  let segments = 5 * subframes / 2;
  let variation = 0.0f32;
  let previous = 0.0f32;
  for k in 0..segments {
    let level = log2((count as f32 + analysis.energy(residual, at + k * count, count) as f32) as f64);
    if (k > 0) {
      let change = level - previous;
      variation += if (change < 0.0f32) { -change } else { change };
    }
    previous = level;
  }
  return !(variation > 0.6f32 * ((segments - 1) as f32));
}

const Q15: f32 = 1.0f32 / 32768.0f32;

const Q8: f32 = 1.0f32 / 256.0f32;

function snr_db(r: Request, input_quality: f32, coding_quality: f32): f32 {
  let level = r.snr_db_q7 as f32 * (1.0f32 / 128.0f32);
  let snr = level;
  if (!r.constant_rate) {
    let b = 1.0f32 - r.activity_q8 as f32 * Q8;
    snr -= 2.0f32 * coding_quality * (0.5f32 + 0.5f32 * input_quality) * b * b;
  }
  if (r.voiced) {
    return snr + 2.0f32 * r.correlation;
  }
  return snr + (-0.4f32 * (r.snr_db_q7 as f32) * (1.0f32 / 128.0f32) + 6.0f32) * (1.0f32 - input_quality);
}
```

## Analysis

`x` starts 5 ms before the frame and ends 5 ms after it.
`residual` holds the prediction residual, and the frame starts at `residual_at`.

```fern
<<analysis>>=
struct Low { ma: f32[], ar: f32[], tilt: f32 }

function low_frequencies(r: Request): Low {
  let strength = 4.0f32 * (1.0f32 + 0.5f32 * (r.quality_q15[0] as f32 * Q15 - 1.0f32));
  strength *= r.activity_q8 as f32 * Q8;
  let ma: f32[] = [];
  let ar: f32[] = [];
  for lag in r.lags {
    let b = if (r.voiced) { 0.2f32 / (r.rate as f32) + 3.0f32 / (lag as f32) } else { 1.3f32 / (r.rate as f32) };
    ma = ma.append(-1.0f32 + b);
    ar = ar.append(if (r.voiced) { 1.0f32 - b - b * strength } else { 1.0f32 - b - b * strength * 0.6f32 });
  }
  let tilt = if (r.voiced) { -0.25f32 - (1.0f32 - 0.25f32) * 0.35f32 * (r.activity_q8 as f32) * Q8 } else { -0.25f32 };
  return Low { ma: ma, ar: ar, tilt: tilt };
}

function window(x: [f32], at: i32, rate: i32): f32[] {
  let flat = 3 * rate;
  let slope = 6 * rate;
  let out = analysis.sine_window([], x, at, slope, false);
  for i in at + slope..at + slope + flat {
    out = out.append(x[i]);
  }
  return analysis.sine_window(out, x, at + slope + flat, slope, true);
}

pub function analyse(state: State, r: Request, x: [f32], residual: [f32], residual_at: i32): Shape {
  let input_quality = 0.5f32 * ((r.quality_q15[0] + r.quality_q15[1]) as f32) * Q15;
  let coding_quality = sigmoid(0.25f32 * (r.snr_db_q7 as f32 * (1.0f32 / 128.0f32) - 20.0f32));
  let snr = snr_db(r, input_quality, coding_quality);
  let high_offset = !r.voiced && steady(residual, residual_at, r.rate, r.subframes);
  let strength = 0.001f32 * r.prediction_gain;
  let expansion = 0.94f32 / (1.0f32 + strength * strength);
  let warping = (r.rate * WARPING_Q16) as f32 / 65536.0f32 + 0.01f32 * coding_quality;
  let gain_scale = 2.0.pow((-0.16f32 * snr) as f64) as f32;
  let gain_floor = 2.0.pow((0.16f32 * 2.0f32) as f64) as f32;
  let ar: f32[] = [];
  let gains: f32[] = [];
  for k in 0..r.subframes {
    let correlation = analysis.warped_autocorrelation(window(x, k * 5 * r.rate, r.rate), warping, ORDER);
    correlation = correlation.with(0, correlation[0] + (correlation[0] * 3.0e-5f32 + 1.0f32));
    let (reflection, error) = analysis.schur(correlation, ORDER);
    let filter = analysis.to_filter(reflection);
    let gain = (error as f64).sqrt() as f32 * warped_gain(filter, warping);
    gains = gains.append(gain * gain_scale + gain_floor);
    for value in limited_monic(analysis.expand_bandwidth(filter, expansion), warping) {
      ar = ar.append(value);
    }
  }
  let low = low_frequencies(r);
  let harmonic = 0.0f32;
  if (r.voiced) {
    harmonic = 0.3f32 + 0.2f32 * (1.0f32 - (1.0f32 - coding_quality) * input_quality);
    harmonic *= (r.correlation as f64).sqrt() as f32;
  }
  let smooth = state;
  let harmonics: f32[] = [];
  let tilts: f32[] = [];
  for _ in 0..r.subframes {
    smooth = State { harmonic: smooth.harmonic + 0.4f32 * (harmonic - smooth.harmonic), tilt: smooth.tilt + 0.4f32 * (low.tilt - smooth.tilt) };
    harmonics = harmonics.append(smooth.harmonic);
    tilts = tilts.append(smooth.tilt);
  }
  return Shape {
    state: smooth, high_offset: high_offset, input_quality: input_quality, coding_quality: coding_quality,
    gains: gains, ar: ar, low_ma: low.ma, low_ar: low.ar, harmonic: harmonics, tilt: tilts,
  };
}
```
