# SILK long-term prediction analysis

This module finds the five LTP taps of each subframe of a voiced frame.
It takes the taps from one of three codebooks, and it weighs the bits of the taps against the energy of the residual.

The implementation derives from `find_LTP_FLP.c`, `corrMatrix_FLP.c`, `quant_LTP_gains.c`, `VQ_WMat_EC.c` and `LTP_analysis_filter_FLP.c` of libopus 1.5.2.
Copyright 2006–2011 Skype Limited.
The source uses the BSD-3-Clause license in `licenses/opus/`.

```fern
<<*>>=
// SILK long-term prediction analysis and quantization.
// Copyright 2006-2011 Skype Limited.
// SPDX-License-Identifier: BSD-3-Clause

import "std/opus/silk/analysis";
import "std/opus/silk/math";
import "std/opus/silk/tables";

<<correlation>>
<<codebooks>>
<<quantization>>
<<residual>>
```

## Correlation

```fern
<<correlation>>=
const TAPS: i32 = 5;

// The 5 by 5 correlation matrix of the lagged signal, and its correlation
// with the target, in Q17 for each subframe.
pub struct Correlation { matrix: i32[], vector: i32[] }

function q17(x: f32): i32 {
  return analysis.nearest(x * 131072.0f32);
}

// The matrix of the signal at `at` and at the four samples before it.
function matrix(x: [f32], at: i32, length: i32): f32[] {
  let out = analysis.zeros(TAPS * TAPS);
  for lag in 0..TAPS {
    let sum = analysis.inner_product(x, at, x, at - lag, length);
    for j in 0..TAPS - lag {
      if (j > 0) {
        let enters = x[at - j] * x[at - lag - j];
        let leaves = x[at + length - j] * x[at + length - lag - j];
        sum += (enters - leaves) as f64;
      }
      out = out.with((lag + j) * TAPS + j, sum as f32).with(j * TAPS + lag + j, sum as f32);
    }
  }
  return out;
}

// `residual` holds the prediction residual, and the frame starts at `at`.
pub function correlate(residual: [f32], at: i32, lags: [i32], length: i32): Correlation {
  let all: i32[] = [];
  let vector: i32[] = [];
  for k in 0..lags.len() {
    let target = at + k * length;
    let lagged = target - lags[k] + 2;
    let m = matrix(residual, lagged, length);
    let energy = analysis.energy(residual, target, length + TAPS) as f32;
    let floor = 0.03f32 * 0.5f32 * (m[0] + m[24]) + 1.0f32;
    let scale = 1.0f32 / (if (energy > floor) { energy } else { floor });
    for value in m {
      all = all.append(q17(value * scale));
    }
    for j in 0..TAPS {
      let cross = analysis.inner_product(residual, lagged - j, residual, target, length) as f32;
      vector = vector.append(q17(cross * scale));
    }
  }
  return Correlation { matrix: all, vector: vector };
}
```

## Codebooks

```fern
<<codebooks>>=
// The bits of each codebook row in Q5, and the largest gain of its taps in
// Q7.
const BITS_Q5: i32[] = [
  15, 131, 138, 138, 155, 155, 173, 173,
  69, 93, 115, 118, 131, 138, 141, 138, 150, 150, 155, 150, 155, 160, 166, 160,
  131, 128, 134, 141, 141, 141, 145, 145, 145, 150, 155, 155, 155, 155, 160, 160, 160, 160, 166, 166, 173, 173, 182, 192, 182, 192, 192, 192, 205, 192, 205, 224,
];

const GAINS_Q7: i32[] = [
  46, 2, 90, 87, 93, 91, 82, 98,
  109, 120, 118, 12, 113, 115, 117, 119, 99, 59, 87, 111, 63, 111, 112, 80,
  126, 124, 125, 124, 129, 121, 126, 23, 132, 127, 127, 127, 126, 127, 122, 133, 130, 134, 101, 118, 119, 145, 126, 86, 124, 120, 123, 119, 170, 173, 107, 109,
];

const FIRST_ROW: i32[] = [0, 8, 24, 56];

function taps_q7(codebook: i32): i32[] {
  return if (codebook == 0) { tables.CODEBOOK_LTP_FILTER_PERIODICITY_INDEX0 } else if (codebook == 1) { tables.CODEBOOK_LTP_FILTER_PERIODICITY_INDEX1 } else { tables.CODEBOOK_LTP_FILTER_PERIODICITY_INDEX2 };
}
```

## Quantization

`log_gain_q7` is the sum of the LTP gains so far.
A limit on this sum stops a transmission error from growing in the decoder.

```fern
<<quantization>>=
struct Row { index: i32, energy_q15: i32, cost_q8: i32, gain_q7: i32 }

// The energy of the residual for the taps at `row`, in Q15.
function row_energy(c: Correlation, k: i32, taps: [i32], row: i32): i32 {
  let m = k * TAPS * TAPS;
  let v = k * TAPS;
  let energy = 32801;
  for i in 0..TAPS {
    let sum = -(c.vector[v + i] << 7);
    for j in i + 1..TAPS {
      sum += c.matrix[m + i * TAPS + j] * taps[row + j];
    }
    sum = (sum << 1) + c.matrix[m + i * (TAPS + 1)] * taps[row + i];
    energy = math.smlawb(energy, sum, taps[row + i]);
  }
  return energy;
}

function best_row(c: Correlation, k: i32, codebook: i32, taps: [i32], length: i32, max_gain_q7: i32): Row {
  let best = Row { index: 0, energy_q15: math.MAX32, cost_q8: math.MAX32, gain_q7: 0 };
  let first = FIRST_ROW[codebook];
  for row in 0..FIRST_ROW[codebook + 1] - first {
    let energy = row_energy(c, k, taps, row * TAPS);
    if (energy < 0) {
      continue;
    }
    let gain = GAINS_Q7[first + row];
    let excess = gain - max_gain_q7;
    energy += (if (excess > 0) { excess } else { 0 }) << 11;
    let cost = math.smulbb(length, math.lin2log(energy) - 1920) + (BITS_Q5[first + row] << 2);
    if (cost <= best.cost_q8) {
      best = Row { index: row, energy_q15: energy, cost_q8: cost, gain_q7: gain };
    }
  }
  return best;
}

pub struct Taps { periodicity: i32, rows: i32[], taps_q14: i32[], log_gain_q7: i32, gain_db: f32 }

pub function quantize(c: Correlation, log_gain_q7: i32, length: i32, subframes: i32): Taps {
  let best = Taps { periodicity: 0, rows: [], taps_q14: [], log_gain_q7: 0, gain_db: 0.0f32 };
  let best_cost = math.MAX32;
  let energy = 0;
  for codebook in 0..3 {
    let taps = taps_q7(codebook);
    let sum = log_gain_q7;
    let cost = 0;
    let rows: i32[] = [];
    energy = 0;
    for k in 0..subframes {
      let max_gain = math.log2lin(5333 - sum + 896) - 51;
      let row = best_row(c, k, codebook, taps, length, max_gain);
      rows = rows.append(row.index);
      energy = math.add_pos_sat32(energy, row.energy_q15);
      cost = math.add_pos_sat32(cost, row.cost_q8);
      sum += math.lin2log(51 + row.gain_q7) - 896;
      if (sum < 0) {
        sum = 0;
      }
    }
    if (cost <= best_cost) {
      best_cost = cost;
      best = Taps { ...best, periodicity: codebook, rows: rows, log_gain_q7: sum };
    }
  }
  let taps = taps_q7(best.periodicity);
  let taps_q14: i32[] = [];
  for row in best.rows {
    for j in 0..TAPS {
      taps_q14 = taps_q14.append(taps[row * TAPS + j] << 7);
    }
  }
  // libopus uses the energy of the last codebook, not of the best one.
  energy >>= if (subframes == 2) { 1 } else { 2 };
  let gain_db = math.smulbb(-3, math.lin2log(energy) - 1920) as f32 * (1.0f32 / 128.0f32);
  return Taps { ...best, taps_q14: taps_q14, gain_db: gain_db };
}
```

## Residual

```fern
<<residual>>=
// The signal without its long-term prediction, times `scales`. Each
// subframe has `order` samples of history first.
pub function residual(x: [f32], at: i32, taps_q14: [i32], lags: [i32], scales: [f32], length: i32, order: i32): f32[] {
  let out: f32[] = [];
  for k in 0..lags.len() {
    let start = at + k * length - order;
    for i in start..start + order + length {
      let value = x[i];
      for j in 0..TAPS {
        value -= taps_q14[k * TAPS + j] as f32 * (1.0f32 / 16384.0f32) * x[i - lags[k] + 2 - j];
      }
      out = out.append(value * scales[k]);
    }
  }
  return out;
}

pub function scaled(x: [f32], at: i32, scales: [f32], length: i32, order: i32): f32[] {
  let out: f32[] = [];
  for k in 0..scales.len() {
    let start = at + k * length - order;
    for i in start..start + order + length {
      out = out.append(scales[k] * x[i]);
    }
  }
  return out;
}
```
