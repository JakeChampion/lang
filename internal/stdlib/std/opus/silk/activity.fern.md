# SILK voice activity

This module finds the speech activity of a frame.
It splits the signal into four bands and follows the noise level of each band.
The activity, the tilt and the quality of the bands come from the ratio of signal to noise.

The implementation derives from `VAD.c` and `ana_filt_bank_1.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK voice activity detection in four bands.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/opus/silk/math";

<<state>>
<<bands>>
<<noise>>
<<measure>>
```

## State

```fern
<<state>>=
const BANDS: i32 = 4;

// `split` holds the two values of each of the three band splits.
pub struct State { split: i32[], high_pass: i32, energy: i32[], ratio_q8: i32[], noise: i32[], inverse_noise: i32[], frames: i32 }

pub function state(): State {
  let noise: i32[] = [];
  let inverse: i32[] = [];
  for bias in NOISE_BIAS {
    noise = noise.append(100 * bias);
    inverse = inverse.append(math.MAX32 / (100 * bias));
  }
  return State { split: [0, 0, 0, 0, 0, 0], high_pass: 0, energy: [0, 0, 0, 0], ratio_q8: [25600, 25600, 25600, 25600], noise: noise, inverse_noise: inverse, frames: 15 };
}

// The activity is from 0 to 255. `quality_q15` holds one value for each
// band.
pub struct Activity { state: State, activity_q8: i32, tilt_q15: i32, quality_q15: i32[] }
```

## Bands

```fern
<<bands>>=
// Splits a signal into its low and high halves at half the rate.
function split(own state: i32[], at: i32, x: [i32]): (i32[], i32[], i32[]) {
  let s0 = state[at];
  let s1 = state[at + 1];
  let low: i32[] = [];
  let high: i32[] = [];
  for k in 0..x.len() / 2 {
    let even = x[2 * k] << 10;
    let y = even - s0;
    let a = math.smlawb(y, y, -24290);
    let first = s0 + a;
    s0 = even + a;
    let odd = x[2 * k + 1] << 10;
    let b = math.smulwb(odd - s1, 10788);
    let second = s1 + b;
    s1 = odd + b;
    low = low.append(math.sat16(math.rshift_round32(second + first, 11)));
    high = high.append(math.sat16(math.rshift_round32(second - first, 11)));
  }
  return (state.with(at, s0).with(at + 1, s1), low, high);
}

// The difference of the lowest band, and the last sample of the band.
function difference(x: [i32], own previous: i32): (i32[], i32) {
  let out: i32[] = [];
  for sample in x {
    let value = sample >> 1;
    out = out.append(math.s16(value - previous));
    previous = value;
  }
  return (out, previous);
}

// The energy of a band with the last quarter of the previous frame, and
// the energy of the last quarter of this frame.
function band_energy(x: [i32], previous: i32): (i32, i32) {
  let length = x.len() >> 2;
  let energy = previous;
  let last = 0;
  for s in 0..4 {
    last = 0;
    for i in 0..length {
      let value = x[s * length + i] >> 3;
      last = math.smlabb(last, value, value);
    }
    energy = math.add_pos_sat32(energy, if (s < 3) { last } else { last >> 1 });
  }
  return (energy, last);
}
```

## Noise

```fern
<<noise>>=
const NOISE_BIAS: i32[] = [50, 25, 16, 12];

function max(a: i32, b: i32): i32 {
  return if (a > b) { a } else { b };
}

// Moves the noise levels towards the energies. The first frames move them
// faster.
function follow_noise(own st: State, energies: [i32]): State {
  let State { split: splits, high_pass, energy, ratio_q8, noise, inverse_noise, frames } = st;
  let least = 0;
  if (frames < 1000) {
    least = 32767 / ((frames >> 4) + 1);
    frames += 1;
  }
  for k in 0..BANDS {
    let level = noise[k];
    let total = math.add_pos_sat32(energies[k], NOISE_BIAS[k]);
    let inverse = math.MAX32 / total;
    let speed = if (total > level << 3) { 128 } else if (total < level) { 1024 } else { math.smulwb(math.smulww(inverse, level), 2048) };
    let next = math.smlawb(inverse_noise[k], inverse - inverse_noise[k], max(speed, least));
    inverse_noise = inverse_noise.with(k, next);
    let value = math.MAX32 / next;
    noise = noise.with(k, if (value < 16777215) { value } else { 16777215 });
  }
  return State { split: splits, high_pass: high_pass, energy: energy, ratio_q8: ratio_q8, noise: noise, inverse_noise: inverse_noise, frames: frames };
}
```

## Measure

```fern
<<measure>>=
const TILT_WEIGHTS: i32[] = [30000, 6000, -12000, -12000];

struct Ratios { ratio_q8: i32[], squares: i32, tilt: i32 }

function ratios(st: State, energies: [i32]): Ratios {
  let out: i32[] = [];
  let squares = 0;
  let tilt = 0;
  for b in 0..BANDS {
    let speech = energies[b] - st.noise[b];
    if (speech <= 0) {
      out = out.append(256);
      continue;
    }
    let ratio = if (energies[b] < 8388608) { (energies[b] << 8) / (st.noise[b] + 1) } else { energies[b] / ((st.noise[b] >> 8) + 1) };
    out = out.append(ratio);
    let snr = math.lin2log(ratio) - 1024;
    squares = math.smlabb(squares, snr, snr);
    if (speech < 1048576) {
      snr = math.smulwb(math.sqrt_approx(speech) << 6, snr);
    }
    tilt = math.smlawb(tilt, TILT_WEIGHTS[b], snr);
  }
  return Ratios { ratio_q8: out, squares: squares, tilt: tilt };
}

// Lowers the activity of a quiet frame.
function scaled_activity(own activity: i32, st: State, energies: [i32], long: boolean): i32 {
  let speech = 0;
  for b in 0..BANDS {
    speech += (b + 1) * (energies[b] - st.noise[b] >> 4);
  }
  if (long) {
    speech >>= 1;
  }
  if (speech <= 0) {
    return activity >> 1;
  }
  if (speech < 16384) {
    return math.smulwb(32768 + math.sqrt_approx(speech << 16), activity);
  }
  return activity;
}

// Measures the frame `x` at `rate` kHz. A frame has 10 or 20 ms.
pub function measure(own st: State, x: [i32], rate: i32): Activity {
  let State { split: s0, high_pass, energy, ratio_q8, noise, inverse_noise, frames } = st;
  let (s1, low1, band3) = split(s0, 0, x);
  let (s2, low2, band2) = split(s1, 2, low1);
  let (s3, low3, band1) = split(s2, 4, low2);
  let (band0, last) = difference(low3, high_pass);
  let (e0, q0) = band_energy(band0, energy[0]);
  let (e1, q1) = band_energy(band1, energy[1]);
  let (e2, q2) = band_energy(band2, energy[2]);
  let (e3, q3) = band_energy(band3, energy[3]);
  let energies = [e0, e1, e2, e3];
  let next = follow_noise(State { split: s3, high_pass: last, energy: [q0, q1, q2, q3], ratio_q8: ratio_q8, noise: noise, inverse_noise: inverse_noise, frames: frames }, energies);
  let r = ratios(next, energies);
  let snr = math.s16(3 * math.sqrt_approx(r.squares / BANDS));
  let long = x.len() == 20 * rate;
  let activity = scaled_activity(math.sigm_q15(math.smulwb(45000, snr) - 128), next, energies, long);
  let smooth = math.smulwb(4096, math.smulwb(activity, activity));
  if (!long) {
    smooth >>= 1;
  }
  let ratio = next.ratio_q8;
  let quality: i32[] = [];
  for b in 0..BANDS {
    ratio = ratio.with(b, math.smlawb(ratio[b], r.ratio_q8[b] - ratio[b], smooth));
    let level = 3 * (math.lin2log(ratio[b]) - 1024);
    quality = quality.append(math.sigm_q15(level - 2048 >> 4));
  }
  let top = activity >> 7;
  return Activity { state: State { ...next, ratio_q8: ratio }, activity_q8: if (top > 255) { 255 } else { top }, tilt_q15: math.sigm_q15(r.tilt) - 16384 << 1, quality_q15: quality };
}
```
