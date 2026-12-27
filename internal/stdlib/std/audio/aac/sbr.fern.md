# AAC spectral band replication

This module decodes the spectral band replication (SBR) tool of HE-AAC, as ISO/IEC 14496-3, 4.6.18 gives it.
SBR rebuilds the high band of a channel from its low band.
The output has twice the sample rate of the AAC-LC core, and 2048 samples for each 1024-sample core frame.

An `Element` holds the SBR state of one single channel element, channel pair or LFE element.
`read` decodes the SBR payload of a fill element into the state of the element before it.
`load` gives the state the core output of one channel.
`apply` then writes the upsampled output of each channel of the element.
An element with no SBR payload, such as an LFE element, gets only the analysis and synthesis filter banks.

The QMF banks are the complex sums of the standard, with coefficients that `kernel` makes once for each decoder.
Before analysis, each core sample is scaled to the 16-bit range that the SBR envelope scale assumes. After synthesis, the scale is removed.

A payload with an invalid header, grid, envelope, noise floor or frequency table returns `Header`.
A payload whose CRC does not match returns `Checksum`.
A frame with SBR data before the first header gets only the filter banks.

The extended data of a single channel element can hold parametric stereo (HE-AAC v2), which `ps` decodes.
`is_stereo` then gives true, and `apply` writes two output channels for the element.
Until the first parametric stereo data, the element keeps no state for the second output.
A frame with no SBR data after a header turns SBR off until the next header.

```fern
<<*>>=
// Spectral band replication for HE-AAC, as ISO/IEC 14496-3, 4.6.18 gives it.

import "std/audio/aac/bits";
import "std/audio/aac/ps";
import "std/audio/aac/sbr_codes" as codes;
import "std/audio/aac/sbr_tables" as tab;
import "std/audio/pcm" as audio;
import "std/f32";
import "std/f64";

// The Huffman tables, in the order of `sbr_tables`. Each time-direction table comes before its frequency-direction table.
const T_ENV_15: i32 = 0;

const T_BAL_15: i32 = 2;

const T_ENV_30: i32 = 4;

const F_ENV_30: i32 = 5;

const T_BAL_30: i32 = 6;

const F_BAL_30: i32 = 7;

const T_NOISE_30: i32 = 8;

const T_NOISE_BAL_30: i32 = 9;

const PS_EXTENSION: i32 = 2;

// The bands of one envelope row. The frequency tables hold at most 48 bands.
const ROW: i32 = 48;

const NOISE_ROW: i32 = 5;

// The 2304-sample synthesis history holds 1152 kept samples and room for nine more slots.
const SYNTH: i32 = 2304;

const KEPT: i32 = 1152;

const SCALE: f32 = 32768.0f32;

const LIMITER_GAINS: f32[] = [0.70795f32, 1.0f32, 1.41254f32, 10000000000.0f32];

const SMOOTH: f32[] = [0.33333333333333f32, 0.30150283239582f32, 0.21816949906249f32, 0.11516383427084f32, 0.03183050093751f32];

const CHIRP: f32[] = [0.0f32, 0.75f32, 0.9f32, 0.98f32];

const WARP: f32[] = [1.32715174233856803909f32, 1.18509277094158210129f32, 1.11987160404675912501f32];

const CEIL_LOG2: i32[] = [0, 1, 2, 2, 3, 3];

const SQRT2: f64 = 1.4142135623730951;

// A start frequency below zero means that no header has arrived since the element was created or turned off.
struct Header { amp_res: i32, start: i32, stop: i32, xover: i32, scale: i32, alter: i32, noise_bands: i32, limiter_bands: i32, limiter_gains: i32, interpolate: i32, smoothing: i32 }

// Each table holds its band borders, so it has one more entry than it has bands.
struct Bands { k0: i32, master: i32[], low: i32[], high: i32[], noise: i32[], limiter: i32[], patch_size: i32[], patch_start: i32[] }

// `freq_res` and `t_env` start with the last value of the previous frame where the grid needs it.
struct Grid { class: i32, envelopes: i32, noises: i32, amp_res: i32, freq_res: i32[], t_env: i32[], t_q: i32[], t_env_old: i32, e_a0: i32, e_a1: i32 }

// Row 0 of `env_q`, `noise_q` and `s_index` holds the last row of the previous frame.
struct Data { grid: Grid, df_env: i32[], df_noise: i32[], invf: i32[], invf_prev: i32[], harmonic: boolean, harmonics: i32[], env_q: i32[], noise_q: i32[], env: f32[], noise: f32[], bw: f32[], s_index: i32[], index_noise: i32, index_sine: i32 }

// `w` and `y` each hold two frames of QMF values, and `ypos` selects the current one.
struct Signal { analysis: f32[], w: f32[], y: f32[], synth: f32[], synth_at: i32, ypos: i32, g_temp: f32[], q_temp: f32[] }

// `stereo` stays empty until an element holds parametric stereo.
pub opaque struct Kernel { analysis_re: f32[], analysis_im: f32[], synthesis_re: f32[], synthesis_im: f32[], stereo: ps.Kernel }

// `wide` is true from the first parametric stereo data. `right` is then the synthesis history of the right channel.
pub opaque struct Element { kind: i32, rate: i32, start: boolean, ready: boolean, reset: boolean, coupling: boolean, header: Header, bands: Bands, kx: i32, m: i32, kx_prev: i32, m_prev: i32, pushed: boolean, data: Data[], signals: Signal[], wide: boolean, stereo: ps.Stereo, right: f32[], right_at: i32 }

// The adjustment values of one channel and frame: a row of 48 for each envelope.
struct Adjust { e_orig: f32[], q_mapped: f32[], s_mapped: i32[], e_curr: f32[], gain: f32[], q_m: f32[], s_m: f32[] }

function floats(count: i32): f32[] {
  let values: f32[] = [];
  for _ in 0..count {
    values = values.append(0.0f32);
  }
  return values;
}

function ints(count: i32): i32[] {
  let values: i32[] = [];
  for _ in 0..count {
    values = values.append(0);
  }
  return values;
}

function sorted(own values: i32[]): i32[] {
  for i in 1..values.len() {
    let value = values[i];
    let j = i;
    while (j > 0 && values[j - 1] > value) {
      values = values.with(j, values[j - 1]);
      j -= 1;
    }
    values = values.with(j, value);
  }
  return values;
}

function contains(values: [i32], value: i32): boolean {
  for v in values {
    if (v == value) {
      return true;
    }
  }
  return false;
}

function no_header(): Header {
  return Header { amp_res: 0, start: -1, stop: -1, xover: -1, scale: -1, alter: -1, noise_bands: -1, limiter_bands: 0, limiter_gains: 0, interpolate: 0, smoothing: 0 };
}

function first_grid(): Grid {
  return Grid { class: 0, envelopes: 0, noises: 0, amp_res: 0, freq_res: [0], t_env: [0], t_q: [0], t_env_old: 0, e_a0: -1, e_a1: -1 };
}

function new_data(): Data {
  return Data { grid: first_grid(), df_env: [], df_noise: [], invf: ints(5), invf_prev: ints(5), harmonic: false, harmonics: [], env_q: ints(6 * ROW), noise_q: ints(3 * NOISE_ROW), env: floats(6 * ROW), noise: floats(3 * NOISE_ROW), bw: floats(5), s_index: ints(6 * ROW), index_noise: 0, index_sine: 0 };
}

function new_signal(): Signal {
  return Signal { analysis: floats(1312), w: floats(4096), y: floats(9728), synth: floats(SYNTH), synth_at: SYNTH - KEPT, ypos: 0, g_temp: floats(42 * ROW), q_temp: floats(42 * ROW) };
}

// `kind` is 0 for a single channel element, 1 for a channel pair and 3 for an LFE element. `rate` is the output rate.
// The state of each channel is made when the element first needs it.
pub function create(kind: i32, rate: i32): Element {
  return Element { kind: kind, rate: rate, start: false, ready: false, reset: false, coupling: false, header: no_header(), bands: Bands { k0: 0, master: [], low: [0], high: [0], noise: [0], limiter: [0, 0], patch_size: [], patch_start: [] }, kx: 32, m: 0, kx_prev: 0, m_prev: 0, pushed: false, data: [], signals: [], wide: false, stereo: ps.idle(), right: [], right_at: 0 };
}

function ready_channels(own e: Element): Element {
  if (e.data.len() > 0) {
    return e;
  }
  let count = if (e.kind == 1) { 2 } else { 1 };
  let data: Data[] = [];
  let signals: Signal[] = [];
  for _ in 0..count {
    data = data.append(new_data());
    signals = signals.append(new_signal());
  }
  return Element { ...e, data: data, signals: signals };
}

pub function empty_kernel(): Kernel {
  return Kernel { analysis_re: [], analysis_im: [], synthesis_re: [], synthesis_im: [], stereo: ps.empty_kernel() };
}

pub function (k: Kernel) is_empty(): boolean {
  return k.analysis_re.len() == 0;
}

// The analysis coefficients are 2 exp(i pi (k + 0.5) (2n - 0.5) / 64), as `[k][n]`.
// The synthesis coefficients are exp(i pi (k + 0.5) (2n - 255) / 128) / 64, as `[n][k]`.
pub function kernel(): Kernel {
  let pi = 3.141592653589793;
  let are: f32[] = [];
  let aim: f32[] = [];
  for k in 0..32 {
    for n in 0..64 {
      let angle = pi * (k as f64 + 0.5) * (2.0 * (n as f64) - 0.5) / 64.0;
      are = are.append((2.0 * angle.cos()) as f32);
      aim = aim.append((2.0 * angle.sin()) as f32);
    }
  }
  let sre: f32[] = [];
  let sim: f32[] = [];
  for n in 0..128 {
    for k in 0..64 {
      let angle = pi * (k as f64 + 0.5) * (2.0 * (n as f64) - 255.0) / 128.0;
      sre = sre.append((angle.cos() / 64.0) as f32);
      sim = sim.append((angle.sin() / 64.0) as f32);
    }
  }
  return Kernel { analysis_re: are, analysis_im: aim, synthesis_re: sre, synthesis_im: sim, stereo: ps.empty_kernel() };
}

// Add the constants of parametric stereo.
pub function with_stereo_kernel(own k: Kernel): Kernel {
  return if (k.stereo.is_empty()) { Kernel { ...k, stereo: ps.kernel() } } else { k };
}

pub function (e: Element) is_stereo(): boolean {
  return e.wide;
}

// Give a single channel element a right output, which continues from the output that it has.
pub function with_stereo(own e: Element): Element {
  if (e.wide) {
    return e;
  }
  e = ready_channels(e);
  let right: f32[] = [];
  for value in e.signals[0].synth {
    right = right.append(value);
  }
  return Element { ...e, wide: true, stereo: ps.create(), right: right, right_at: e.signals[0].synth_at };
}

// Place the element in pure upsampling mode until the next header.
function turn_off(own e: Element): Element {
  let data: Data[] = [];
  for d in e.data {
    data = data.append(Data { ...d, grid: Grid { ...d.grid, e_a1: -1 } });
  }
  return Element { ...e, start: false, ready: false, kx: 32, m: 0, header: Header { ...e.header, start: -1, stop: -1, xover: -1, scale: -1, alter: -1, noise_bands: -1 }, data: data };
}
```

## Frequency band tables

The master table divides the SBR range from `k0` to `k2` into bands.
The high-resolution table is the master table from the crossover band.
The low-resolution table takes each second border of it.
The noise floor table, the patches and the limiter table follow from those, as 4.6.18.3 gives them.
Float operations use binary32, as the band widths of the standard are rounded from binary32 products.

```fern
<<*>>=
// Round to the nearest integer, and to the even one at a tie, as the default rounding mode does.
function nearest(x: f32): i32 {
  let r = x.round();
  if ((r - x).abs() == 0.5f32 && (r as i32 & 1) != 0) {
    return r as i32 - (if (r > x) { 1 } else { -1 });
  }
  return r as i32;
}

function make_bands(start: i32, stop: i32, count: i32): i32[] {
  let base = (stop as f32 / (start as f32)).pow(1.0f32 / (count as f32));
  let product = start as f32;
  let previous = start;
  let bands: i32[] = [];
  for _ in 0..count - 1 {
    product *= base;
    let present = nearest(product);
    bands = bands.append(present - previous);
    previous = present;
  }
  return bands.append(stop - previous);
}

const SBR_RATES: i32[] = [16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000];

const SBR_ROWS: i32[] = [0, 1, 2, 3, 4, 4, 4, 5, 5];

function offset_row(rate: i32): Result[i32, audio.AudioError] {
  for i in 0..SBR_RATES.len() {
    if (SBR_RATES[i] == rate) {
      return Ok(SBR_ROWS[i]);
    }
  }
  return Err(audio.Unsupported);
}

function part(values: [i32], from: i32, to: i32): i32[] {
  let out: i32[] = [];
  for i in from..to {
    out = out.append(values[i]);
  }
  return out;
}

function accumulate(first: i32, steps: [i32]): Result[i32[], audio.AudioError] {
  let out: i32[] = [first];
  for step in steps {
    if (step <= 0) {
      return Err(audio.Header);
    }
    out = out.append(out[out.len() - 1] + step);
  }
  return Ok(out);
}

function band_count(ratio: f32, half: i32, warp: f32): i32 {
  return nearest(half as f32 * warp * ratio.log2()) * 2;
}

function stop_band(rate: i32, h: Header, k0: i32): i32 {
  let temp = if (rate < 32000) { 3000 } else if (rate < 64000) { 4000 } else { 5000 };
  let stop_min = ((temp << 8) + (rate >> 1)) / rate;
  if (h.stop == 14) {
    return 2 * k0;
  }
  if (h.stop == 15) {
    return 3 * k0;
  }
  let steps = sorted(make_bands(stop_min, 64, 13));
  let k2 = stop_min;
  for k in 0..h.stop {
    k2 += steps[k];
  }
  return k2;
}

function max_subbands(rate: i32): Result[i32, audio.AudioError] {
  if (rate <= 32000) {
    return Ok(48);
  }
  if (rate == 44100) {
    return Ok(35);
  }
  if (rate >= 48000) {
    return Ok(32);
  }
  return Err(audio.Unsupported);
}

// A linear master table: bands of one or two QMF subbands.
function linear_master(h: Header, k0: i32, k2: i32): Result[i32[], audio.AudioError] {
  let dk = h.alter + 1;
  let count = k2 - k0 + (dk & 2) >> dk << 1;
  if (count <= 0) {
    return Err(audio.Header);
  }
  let steps: i32[] = [];
  for _ in 0..count {
    steps = steps.append(dk);
  }
  let diff = k2 - k0 - count * dk;
  if (diff < 0) {
    steps = steps.with(0, steps[0] - 1);
    if (diff < -1 && count > 1) {
      steps = steps.with(1, steps[1] - 1);
    }
  } else if (diff > 0) {
    steps = steps.with(count - 1, steps[count - 1] + 1);
  }
  let out: i32[] = [k0];
  for step in steps {
    out = out.append(out[out.len() - 1] + step);
  }
  return Ok(out);
}

// Widen the narrowest band of the upper region when a band of the lower region is wider.
function upper_steps(own steps: i32[], widest: i32): i32[] {
  let narrowest = steps[0];
  for step in steps {
    if (step < narrowest) {
      narrowest = step;
    }
  }
  if (narrowest < widest) {
    steps = sorted(steps);
    let last = steps.len() - 1;
    let half = steps[last] - steps[0] >> 1;
    let change = if (widest - steps[0] < half) { widest - steps[0] } else { half };
    steps = steps.with(0, steps[0] + change);
    steps = steps.with(last, steps[last] - change);
  }
  return sorted(steps);
}

// A logarithmic master table, in one region or in two regions split at 2 k0.
function warped_master(h: Header, k0: i32, k2: i32): Result[i32[], audio.AudioError] {
  let half = 7 - h.scale;
  let two = 49 * k2 > 110 * k0;
  let k1 = if (two) { 2 * k0 } else { k2 };
  let count0 = band_count(k1 as f32 / (k0 as f32), half, 1.0f32);
  if (count0 <= 0) {
    return Err(audio.Header);
  }
  let steps0 = sorted(make_bands(k0, k1, count0));
  let master = accumulate(k0, steps0)?;
  if (!two) {
    return Ok(master);
  }
  let warp = if (h.alter == 1) { 0.76923076923076923077f32 } else { 1.0f32 };
  let count1 = band_count(k2 as f32 / (k1 as f32), half, warp);
  if (count1 <= 0) {
    return Err(audio.Header);
  }
  let upper = accumulate(k1, upper_steps(make_bands(k1, k2, count1), steps0[count0 - 1]))?;
  for i in 1..upper.len() {
    master = master.append(upper[i]);
  }
  return Ok(master);
}

// The loop follows the patch construction of ISO/IEC 14496-3, 4.6.18.6.3, step by step.
// fern-lint: allow cyclomatic-complexity
function patches(own b: Bands, rate: i32, kx: i32, m: i32): Result[Bands, audio.AudioError] {
  let master = b.master;
  let count = master.len() - 1;
  let k0 = b.k0;
  let msb = k0;
  let usb = kx;
  let goal = ((1000 << 11) + (rate >> 1)) / rate;
  let k = count;
  if (goal < kx + m) {
    k = 0;
    while (k < count && master[k] < goal) {
      k += 1;
    }
  }
  let sizes: i32[] = [];
  let starts: i32[] = [];
  let last_k = -1;
  let last_msb = -1;
  let sb = 0;
  while (true) {
    if (k == last_k && msb == last_msb) {
      return Err(audio.Header);
    }
    last_k = k;
    last_msb = msb;
    let i = k;
    let odd = 0;
    while (true) {
      if (i < 0) {
        return Err(audio.Header);
      }
      sb = master[i];
      odd = sb + k0 & 1;
      i -= 1;
      if (sb <= k0 - 1 + msb - odd) {
        break;
      }
    }
    if (sizes.len() > 5) {
      return Err(audio.Header);
    }
    let size = if (sb - usb > 0) { sb - usb } else { 0 };
    if (size > 0) {
      sizes = sizes.append(size);
      starts = starts.append(k0 - odd - size);
      usb = sb;
      msb = sb;
    } else {
      msb = kx;
    }
    if (master[k] - sb < 3) {
      k = count;
    }
    if (sb == kx + m) {
      break;
    }
  }
  if (sizes.len() > 1 && sizes[sizes.len() - 1] < 3) {
    sizes = part(sizes, 0, sizes.len() - 1);
    starts = part(starts, 0, starts.len() - 1);
  }
  for i in 0..sizes.len() {
    if (starts[i] < 0 || starts[i] + sizes[i] > 32) {
      return Err(audio.Header);
    }
  }
  return Ok(Bands { ...b, master: master, patch_size: sizes, patch_start: starts });
}

// The limiter bands merge the low-resolution borders and the patch borders, then drop borders that are too close.
// fern-lint: allow cyclomatic-complexity
function limiter(b: Bands, kx: i32, limiter_bands: i32): i32[] {
  let low = b.low;
  let n_low = low.len() - 1;
  if (limiter_bands == 0) {
    return [low[0], low[n_low]];
  }
  let warp = WARP[limiter_bands - 1];
  let patch_count = b.patch_size.len();
  let borders: i32[] = [kx];
  for k in 0..patch_count {
    borders = borders.append(borders[k] + b.patch_size[k]);
  }
  let table: i32[] = [];
  for v in low {
    table = table.append(v);
  }
  for k in 1..patch_count {
    table = table.append(borders[k]);
  }
  table = sorted(table);
  let count = n_low + patch_count - 1;
  let out = 0;
  let next = 1;
  while (out < count && next < table.len()) {
    if (table[next] as f32 >= table[out] as f32 * warp) {
      out += 1;
      table = table.with(out, table[next]);
      next += 1;
    } else if (table[next] == table[out] || !contains(borders, table[next])) {
      next += 1;
      count -= 1;
    } else if (!contains(borders, table[out])) {
      table = table.with(out, table[next]);
      next += 1;
      count -= 1;
    } else {
      out += 1;
      table = table.with(out, table[next]);
      next += 1;
    }
  }
  return part(table, 0, count + 1);
}

// The first and the last QMF subband of the master table.
function band_limits(rate: i32, h: Header): Result[(i32, i32), audio.AudioError] {
  let row = offset_row(rate)?;
  let temp = if (rate < 32000) { 3000 } else if (rate < 64000) { 4000 } else { 5000 };
  let k0 = ((temp << 7) + (rate >> 1)) / rate + tab.OFFSETS[16 * row + h.start];
  let k2 = stop_band(rate, h, k0);
  if (k2 > 64) {
    k2 = 64;
  }
  if (k2 - k0 > max_subbands(rate)? || k0 <= 0) {
    return Err(audio.Header);
  }
  return Ok((k0, k2));
}

// The high-resolution table from the crossover band, and the low-resolution table of each second border.
function resolution_tables(master: [i32], xover: i32): Result[(i32[], i32[]), audio.AudioError] {
  let n_master = master.len() - 1;
  if (n_master <= 0 || xover >= n_master) {
    return Err(audio.Header);
  }
  let high = part(master, xover, master.len());
  let n_high = high.len() - 1;
  if (high[n_high] > 64 || high[0] > 32 || n_high > ROW) {
    return Err(audio.Header);
  }
  let low: i32[] = [high[0]];
  for k in 1..(n_high + 1 >> 1) + 1 {
    low = low.append(high[2 * k - (n_high & 1)]);
  }
  return Ok((low, high));
}

function noise_table(low: [i32], k2: i32, noise_bands: i32): Result[i32[], audio.AudioError] {
  let n_low = low.len() - 1;
  let n_q = nearest(noise_bands as f32 * (k2 as f32 / (low[0] as f32)).log2());
  if (n_q < 1) {
    n_q = 1;
  }
  if (n_q > 5) {
    return Err(audio.Header);
  }
  let noise: i32[] = [low[0]];
  let at = 0;
  for k in 1..n_q + 1 {
    at += (n_low - at) / (n_q + 1 - k);
    noise = noise.append(low[at]);
  }
  return Ok(noise);
}

// Derive every frequency table from a new header. Return the bands, kx and M.
function make_tables(rate: i32, h: Header): Result[(Bands, i32, i32), audio.AudioError] {
  let (k0, k2) = band_limits(rate, h)?;
  let master = if (h.scale == 0) { linear_master(h, k0, k2)? } else { warped_master(h, k0, k2)? };
  let (low, high) = resolution_tables(master, h.xover)?;
  let kx = high[0];
  let m = high[high.len() - 1] - kx;
  let noise = noise_table(low, k2, h.noise_bands)?;
  let b = patches(Bands { k0: k0, master: master, low: low, high: high, noise: noise, limiter: [], patch_size: [], patch_start: [] }, rate, kx, m)?;
  let lim = limiter(b, kx, h.limiter_bands);
  return Ok((Bands { ...b, limiter: lim }, kx, m));
}
```

## Bitstream

`read` decodes one SBR payload: an optional header, then the data of one or two channels.
The decoder reads each payload in the order of 4.4.2.8: the time grid, the delta directions, the inverse filter modes, the envelopes, the noise floors and the added sinusoids.
In a coupled channel pair, the second channel uses the time grid and the inverse filter modes of the first.
Its envelopes and noise floors are balance values.

```fern
<<*>>=
// fern-lint: allow cyclomatic-complexity
function read_header(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let (b1, amp) = codes.read(input, at, 1)?;
  let (b2, start) = codes.read(input, b1, 4)?;
  let (b3, stop) = codes.read(input, b2, 4)?;
  let (b4, xover) = codes.read(input, b3, 3)?;
  let (b5, extra1) = codes.read(input, bits.skip(input, b4, 2)?, 1)?;
  let (b6, extra2) = codes.read(input, b5, 1)?;
  let reader = b6;
  let h = Header { ...e.header, amp_res: amp, start: start, stop: stop, xover: xover, scale: 2, alter: 1, noise_bands: 2, limiter_bands: 2, limiter_gains: 2, interpolate: 1, smoothing: 1 };
  if (extra1 == 1) {
    let (c1, scale) = codes.read(input, reader, 2)?;
    let (c2, alter) = codes.read(input, c1, 1)?;
    let (c3, noise) = codes.read(input, c2, 2)?;
    reader = c3;
    h = Header { ...h, scale: scale, alter: alter, noise_bands: noise };
  }
  if (extra2 == 1) {
    let (c1, bands) = codes.read(input, reader, 2)?;
    let (c2, gains) = codes.read(input, c1, 2)?;
    let (c3, interpolate) = codes.read(input, c2, 1)?;
    let (c4, smoothing) = codes.read(input, c3, 1)?;
    reader = c4;
    h = Header { ...h, limiter_bands: bands, limiter_gains: gains, interpolate: interpolate, smoothing: smoothing };
  }
  let old = e.header;
  let changed = old.start != h.start || old.stop != h.stop || old.xover != h.xover || old.scale != h.scale || old.alter != h.alter || old.noise_bands != h.noise_bands;
  let limiter_changed = old.limiter_bands != h.limiter_bands;
  e = Element { ...e, header: h, start: true, ready: false, reset: e.reset || changed };
  if (limiter_changed && !e.reset && e.bands.master.len() > 0) {
    e = Element { ...e, bands: Bands { ...e.bands, limiter: limiter(e.bands, e.kx, h.limiter_bands) } };
  }
  return Ok((reader, e));
}

function borders(input: [u8], reader: bits.Reader, own t: i32[], from: i32, count: i32, step: i32): Result[(bits.Reader, i32[]), audio.AudioError] {
  for i in 0..count {
    let (next, v) = codes.read(input, reader, 2)?;
    reader = next;
    let at = from + step * i;
    t = t.with(at + step, t[at] + step * (2 * v + 2));
  }
  return Ok((reader, t));
}

function resolutions(input: [u8], reader: bits.Reader, own res: i32[], count: i32, backward: boolean): Result[(bits.Reader, i32[]), audio.AudioError] {
  let values = ints(count);
  for i in 0..count {
    let (next, v) = codes.read(input, reader, 1)?;
    reader = next;
    values = values.with(if (backward) { count - 1 - i } else { i }, v);
  }
  for v in values {
    res = res.append(v);
  }
  return Ok((reader, res));
}

// Read the time borders of the envelopes and the noise floors.
// fern-lint: allow cyclomatic-complexity
function read_grid(input: [u8], at: bits.Reader, prev: Grid, amp_header: i32): Result[(bits.Reader, Grid), audio.AudioError] {
  let (b1, class) = codes.read(input, at, 2)?;
  let reader = b1;
  let trail = 16;
  let count = 0;
  let pointer = 0;
  let amp = amp_header;
  let t: i32[] = [];
  let res: i32[] = [prev.freq_res[prev.envelopes]];
  if (class == 0) {
    let (b2, exponent) = codes.read(input, reader, 2)?;
    let (b3, r) = codes.read(input, b2, 1)?;
    reader = b3;
    count = 1 << exponent;
    if (count > 5) {
      return Err(audio.Header);
    }
    if (count == 1) {
      amp = 0;
    }
    let step = (trail + (count >> 1)) / count;
    t = ints(count + 1).with(count, trail);
    for i in 0..count - 1 {
      t = t.with(i + 1, t[i] + step);
    }
    for _ in 0..count {
      res = res.append(r);
    }
  } else {
    let lead_border = 0;
    let lead = 0;
    let rel = 0;
    if (class != 1) {
      let (b2, value) = codes.read(input, reader, 2)?;
      reader = b2;
      lead_border = value;
    }
    if (class != 2) {
      let (b2, value) = codes.read(input, reader, 2)?;
      reader = b2;
      trail += value;
    }
    if (class != 1) {
      let (b2, value) = codes.read(input, reader, 2)?;
      reader = b2;
      lead = value;
    }
    if (class != 2) {
      let (b2, value) = codes.read(input, reader, 2)?;
      reader = b2;
      rel = value;
    }
    count = lead + rel + 1;
    if (count > 5) {
      return Err(audio.Header);
    }
    t = ints(count + 1).with(0, lead_border).with(count, trail);
    let (b3, forward) = borders(input, reader, t, 0, lead, 1)?;
    let (b4, both) = borders(input, b3, forward, count, rel, -1)?;
    let (b5, p) = codes.read(input, b4, CEIL_LOG2[count])?;
    let (b6, all) = resolutions(input, b5, res, count, class == 1)?;
    reader = b6;
    t = both;
    pointer = p;
    res = all;
  }
  if (pointer > count + 1) {
    return Err(audio.Header);
  }
  for i in 1..count + 1 {
    if (t[i - 1] >= t[i]) {
      return Err(audio.Header);
    }
  }
  let noises = if (count > 1) { 2 } else { 1 };
  let t_q: i32[] = [t[0]];
  if (noises > 1) {
    let middle = if (class == 0) { count >> 1 } else if ((class & 1) == 1) { count - (if (pointer - 1 > 1) { pointer - 1 } else { 1 }) } else if (pointer == 0) { 1 } else if (pointer == 1) { count - 1 } else { pointer - 1 };
    t_q = t_q.append(t[middle]);
  }
  t_q = t_q.append(t[count]);
  let e_a1 = -1;
  if ((class & 1) == 1 && pointer != 0) {
    e_a1 = count + 1 - pointer;
  } else if (class == 2 && pointer > 1) {
    e_a1 = pointer - 1;
  }
  let e_a0 = if (prev.e_a1 != prev.envelopes) { -1 } else { 0 };
  return Ok((reader, Grid { class: class, envelopes: count, noises: noises, amp_res: amp, freq_res: res, t_env: t, t_q: t_q, t_env_old: prev.t_env[prev.envelopes], e_a0: e_a0, e_a1: e_a1 }));
}

// The second channel of a coupled pair takes the grid of the first, and keeps its own values from the previous frame.
function shared_grid(prev: Grid, source: Grid): Grid {
  let res: i32[] = [prev.freq_res[prev.envelopes]];
  for i in 1..source.freq_res.len() {
    res = res.append(source.freq_res[i]);
  }
  let e_a0 = if (prev.e_a1 != prev.envelopes) { -1 } else { 0 };
  return Grid { ...source, freq_res: res, t_env_old: prev.t_env[prev.envelopes], e_a0: e_a0 };
}

function flags(input: [u8], reader: bits.Reader, count: i32): Result[(bits.Reader, i32[]), audio.AudioError] {
  let values: i32[] = [];
  for _ in 0..count {
    let (next, v) = codes.read(input, reader, 1)?;
    reader = next;
    values = values.append(v);
  }
  return Ok((reader, values));
}

function read_dtdf(input: [u8], reader: bits.Reader, own d: Data): Result[(bits.Reader, Data), audio.AudioError] {
  let (b1, env) = flags(input, reader, d.grid.envelopes)?;
  let (b2, noise) = flags(input, b1, d.grid.noises)?;
  return Ok((b2, Data { ...d, df_env: env, df_noise: noise }));
}

function read_invf(input: [u8], reader: bits.Reader, own d: Data, n_q: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let previous = d.invf;
  let modes = d.invf;
  for i in 0..n_q {
    let (next, v) = codes.read(input, reader, 2)?;
    reader = next;
    modes = modes.with(i, v);
  }
  return Ok((reader, Data { ...d, invf: modes, invf_prev: previous }));
}

// The previous-row band that a delta in time refers to, when the two rows have different resolutions.
function earlier_band(j: i32, now: i32, before: i32, odd: i32): i32 {
  if (now == before) {
    return j;
  }
  if (now == 1) {
    return j + odd >> 1;
  }
  return if (j == 0) { 0 } else { 2 * j - odd };
}

// The coding of one table of scale factors: the step of each value, the width of a first value, two Huffman tables and the largest value.
struct Coding { delta: i32, width: i32, t_book: i32, f_book: i32, top: i32 }

// Read one value: a delta in time from `q[earlier]`, a delta in frequency from `q[before]`, or, when both are -1, a first value.
function coded_value(input: [u8], reader: bits.Reader, c: Coding, q: [i32], earlier: i32, before: i32): Result[(bits.Reader, i32), audio.AudioError] {
  let base = 0;
  let next = reader;
  let v = 0;
  if (earlier >= 0) {
    let (b1, value) = codes.huffman(input, reader, c.t_book)?;
    next = b1;
    v = value;
    base = q[earlier];
  } else if (before >= 0) {
    let (b1, value) = codes.huffman(input, reader, c.f_book)?;
    next = b1;
    v = value;
    base = q[before];
  } else {
    let (b1, value) = codes.read(input, reader, c.width)?;
    next = b1;
    v = value;
  }
  let value = base + c.delta * v;
  if (value < 0 || value > c.top) {
    return Err(audio.Header);
  }
  return Ok((next, value));
}

function envelope_coding(balance: boolean, amp: boolean): Coding {
  let t_book = (if (balance) { T_BAL_15 } else { T_ENV_15 }) + (if (amp) { 4 } else { 0 });
  let width = (if (balance) { 5 } else { 6 }) + (if (amp) { 0 } else { 1 });
  return Coding { delta: if (balance) { 2 } else { 1 }, width: width, t_book: t_book, f_book: t_book + 1, top: 127 };
}

function read_envelope(input: [u8], reader: bits.Reader, own d: Data, b: Bands, balance: boolean): Result[(bits.Reader, Data), audio.AudioError] {
  let c = envelope_coding(balance, d.grid.amp_res == 1);
  let n_high = b.high.len() - 1;
  let q = d.env_q;
  let grid = d.grid;
  for i in 0..grid.envelopes {
    let now = grid.freq_res[i + 1];
    let in_time = d.df_env[i] == 1;
    for j in 0..envelope_count(b, now) {
      let earlier = if (in_time) { ROW * i + earlier_band(j, now, grid.freq_res[i], n_high & 1) } else { -1 };
      let before = if (in_time || j == 0) { -1 } else { ROW * (i + 1) + j - 1 };
      let (next, value) = coded_value(input, reader, c, q, earlier, before)?;
      reader = next;
      q = q.with(ROW * (i + 1) + j, value);
    }
  }
  for j in 0..ROW {
    q = q.with(j, q[ROW * grid.envelopes + j]);
  }
  return Ok((reader, Data { ...d, env_q: q }));
}

function read_noise(input: [u8], reader: bits.Reader, own d: Data, n_q: i32, balance: boolean): Result[(bits.Reader, Data), audio.AudioError] {
  let c = if (balance) { Coding { delta: 2, width: 5, t_book: T_NOISE_BAL_30, f_book: F_BAL_30, top: 30 } } else { Coding { delta: 1, width: 5, t_book: T_NOISE_30, f_book: F_ENV_30, top: 30 } };
  let q = d.noise_q;
  for i in 0..d.grid.noises {
    let in_time = d.df_noise[i] == 1;
    for j in 0..n_q {
      let earlier = if (in_time) { NOISE_ROW * i + j } else { -1 };
      let before = if (in_time || j == 0) { -1 } else { NOISE_ROW * (i + 1) + j - 1 };
      let (next, value) = coded_value(input, reader, c, q, earlier, before)?;
      reader = next;
      q = q.with(NOISE_ROW * (i + 1) + j, value);
    }
  }
  for j in 0..NOISE_ROW {
    q = q.with(j, q[NOISE_ROW * d.grid.noises + j]);
  }
  return Ok((reader, Data { ...d, noise_q: q }));
}

function read_harmonics(input: [u8], reader: bits.Reader, own d: Data, n_high: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let (b1, flag) = codes.read(input, reader, 1)?;
  if (flag == 0) {
    return Ok((b1, Data { ...d, harmonic: false }));
  }
  let (b2, values) = flags(input, b1, n_high)?;
  return Ok((b2, Data { ...d, harmonic: true, harmonics: values }));
}

function read_single(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let (b1, extra) = codes.read(input, at, 1)?;
  let reader = if (extra == 1) { bits.skip(input, b1, 4)? } else { b1 };
  let b = e.bands;
  let n_q = b.noise.len() - 1;
  let d = e.data[0];
  let (b2, grid) = read_grid(input, reader, d.grid, e.header.amp_res)?;
  let (b3, d1) = read_dtdf(input, b2, Data { ...d, grid: grid })?;
  let (b4, d2) = read_invf(input, b3, d1, n_q)?;
  let (b5, d3) = read_envelope(input, b4, d2, b, false)?;
  let (b6, d4) = read_noise(input, b5, d3, n_q, false)?;
  let (b7, d5) = read_harmonics(input, b6, d4, b.high.len() - 1)?;
  return Ok((b7, Element { ...e, data: [d5] }));
}

// fern-lint: allow cyclomatic-complexity
function read_pair(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let (b1, extra) = codes.read(input, at, 1)?;
  let (b2, coupling) = codes.read(input, if (extra == 1) { bits.skip(input, b1, 8)? } else { b1 }, 1)?;
  let reader = b2;
  let b = e.bands;
  let n_q = b.noise.len() - 1;
  let n_high = b.high.len() - 1;
  let left = e.data[0];
  let right = e.data[1];
  let (c1, g0) = read_grid(input, reader, left.grid, e.header.amp_res)?;
  reader = c1;
  left = Data { ...left, grid: g0 };
  if (coupling == 1) {
    right = Data { ...right, grid: shared_grid(right.grid, g0) };
  } else {
    let (c2, g1) = read_grid(input, reader, right.grid, e.header.amp_res)?;
    reader = c2;
    right = Data { ...right, grid: g1 };
  }
  let (c3, l1) = read_dtdf(input, reader, left)?;
  let (c4, r1) = read_dtdf(input, c3, right)?;
  let (c5, l2) = read_invf(input, c4, l1, n_q)?;
  reader = c5;
  let r2 = Data { ...r1, invf_prev: r1.invf, invf: l2.invf };
  if (coupling == 0) {
    let (c6, value) = read_invf(input, reader, r1, n_q)?;
    reader = c6;
    r2 = value;
  }
  let l4 = l2;
  let r4 = r2;
  if (coupling == 1) {
    let (d1, l3) = read_envelope(input, reader, l2, b, false)?;
    let (d2, l) = read_noise(input, d1, l3, n_q, false)?;
    let (d3, r3) = read_envelope(input, d2, r2, b, true)?;
    let (d4, r) = read_noise(input, d3, r3, n_q, true)?;
    reader = d4;
    l4 = l;
    r4 = r;
  } else {
    let (d1, l3) = read_envelope(input, reader, l2, b, false)?;
    let (d2, r3) = read_envelope(input, d1, r2, b, false)?;
    let (d3, l) = read_noise(input, d2, l3, n_q, false)?;
    let (d4, r) = read_noise(input, d3, r3, n_q, false)?;
    reader = d4;
    l4 = l;
    r4 = r;
  }
  let (d5, l5) = read_harmonics(input, reader, l4, n_high)?;
  let (d6, r5) = read_harmonics(input, d5, r4, n_high)?;
  return Ok((d6, Element { ...e, coupling: coupling == 1, data: [l5, r5] }));
}

// Read parametric stereo from the extended data, and skip each other extension.
function extensions(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let (b1, present) = codes.read(input, at, 1)?;
  if (present == 0) {
    return Ok((b1, e));
  }
  let (reader, size) = codes.size(input, b1)?;
  let end = bits.skip(input, reader, size * 8)?;
  while (bits.left(input, reader) - bits.left(input, end) > 7i64) {
    let (b4, id) = codes.read(input, reader, 2)?;
    if (id != PS_EXTENSION) {
      break;
    }
    let (b5, next) = parametric(input, b4, e)?;
    reader = b5;
    e = next;
  }
  if (bits.left(input, reader) < bits.left(input, end)) {
    return Err(audio.Header);
  }
  return Ok((end, e));
}

// A payload holds parametric stereo once at most, and only for a single channel element.
function parametric(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  if (e.kind != 0) {
    return Err(audio.Header);
  }
  e = with_stereo(e);
  if (e.stereo.is_fresh()) {
    return Err(audio.Header);
  }
  let stereo = e.stereo;
  e = Element { ...e, stereo: ps.idle() };
  let (reader, next) = ps.read(input, at, stereo)?;
  return Ok((reader, Element { ...e, stereo: next }));
}

function used(from: bits.Reader, to: bits.Reader): i32 {
  return (to.at - from.at) * 8 + to.bit - from.bit;
}

// Read the optional header, and derive the frequency tables again when it changes them.
function read_tables(input: [u8], at: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let (reader, header) = codes.read(input, at, 1)?;
  if (header == 1) {
    let (b1, next) = read_header(input, reader, e)?;
    reader = b1;
    e = next;
  }
  if (!e.reset) {
    return Ok((reader, e));
  }
  let (bands, kx, m) = make_tables(e.rate, e.header)?;
  let data: Data[] = [];
  for d in e.data {
    data = data.append(Data { ...d, index_noise: 0 });
  }
  return Ok((reader, Element { ...e, bands: bands, kx: kx, m: m, data: data }));
}

// Check the CRC of the `count` bits after it, which include the alignment bits.
function verified(input: [u8], at: bits.Reader, count: i32): Result[bits.Reader, audio.AudioError] {
  let (reader, expected) = codes.read(input, at, 10)?;
  if (codes.checksum(input, reader, count)? != expected) {
    return Err(audio.Checksum);
  }
  return Ok(reader);
}

// Read one SBR payload. `at` is just after the extension type, and `bytes` is the length of the fill payload.
// `kind` is the element that the payload follows: 0 for a single channel element and 1 for a channel pair.
pub function read_payload(input: [u8], at: bits.Reader, bytes: i32, crc: boolean, own e: Element): Result[Element, audio.AudioError] {
  e = ready_channels(Element { ...e, reset: false });
  let reader = if (crc) { verified(input, at, bytes * 8 - 14)? } else { at };
  let (b1, next) = read_tables(input, reader, Element { ...e, kx_prev: e.kx, m_prev: e.m, pushed: true })?;
  reader = b1;
  e = next;
  if (e.start) {
    let (b3, next) = if (e.kind == 1) { read_pair(input, reader, e)? } else { read_single(input, reader, e)? };
    let (b4, extended) = extensions(input, b3, next)?;
    reader = b4;
    e = Element { ...extended, ready: true };
  }
  if (used(at, reader) > bytes * 8 - 4) {
    return Err(audio.Header);
  }
  return Ok(e);
}
```

## Dequantization

Envelope values are energies of `2^(q / 2 + 6)`, or `2^(q + 6)` with 3 dB steps.
Noise floor values are `2^(6 - q)`.
In a coupled pair, the first channel holds the level and the second channel holds the balance (4.6.18.3.5).

```fern
<<*>>=
function exp2i(x: i32): f32 {
  if (x >= -126 && x <= 128) {
    return f32_from_bits(x + 127 << 23);
  }
  if (x > 128) {
    return f32_from_bits(255 << 23);
  }
  if (x > -150) {
    return f32_from_bits(1 << x + 149);
  }
  return 0.0f32;
}

function half_step(x: i32): f32 {
  let factor = if ((x & 1) == 1) { SQRT2 } else { 1.0 };
  return (exp2i(x >> 1) as f64 * factor) as f32;
}

function envelope_count(b: Bands, res: i32): i32 {
  return if (res == 1) { b.high.len() - 1 } else { b.low.len() - 1 };
}

function dequant_single(own d: Data, b: Bands): Data {
  let env = d.env;
  let noise = d.noise;
  for e in 1..d.grid.envelopes + 1 {
    for k in 0..envelope_count(b, d.grid.freq_res[e]) {
      let q = d.env_q[ROW * e + k];
      let value = if (d.grid.amp_res == 1) { exp2i(q + 6) } else { half_step(q + 12) };
      env = env.with(ROW * e + k, if (value > 100000000000000000000.0f32) { 1.0f32 } else { value });
    }
  }
  for e in 1..d.grid.noises + 1 {
    for k in 0..b.noise.len() - 1 {
      noise = noise.with(NOISE_ROW * e + k, exp2i(6 - d.noise_q[NOISE_ROW * e + k]));
    }
  }
  return Data { ...d, env: env, noise: noise };
}

function dequant_coupled(left: Data, right: Data, b: Bands): (Data, Data) {
  let amp = left.grid.amp_res == 1;
  let pan = if (amp) { 12 } else { 24 };
  let le = left.env;
  let re = right.env;
  for e in 1..left.grid.envelopes + 1 {
    for k in 0..envelope_count(b, left.grid.freq_res[e]) {
      let q0 = left.env_q[ROW * e + k];
      let q1 = pan - right.env_q[ROW * e + k];
      let t1 = if (amp) { exp2i(q0 + 7) } else { half_step(q0 + 14) };
      let t2 = if (amp) { exp2i(q1) } else { half_step(q1) };
      if (t1 > 100000000000000000000.0f32) {
        t1 = 1.0f32;
      }
      let fac = t1 / (1.0f32 + t2);
      le = le.with(ROW * e + k, fac);
      re = re.with(ROW * e + k, fac * t2);
    }
  }
  let ln = left.noise;
  let rn = right.noise;
  for e in 1..left.grid.noises + 1 {
    for k in 0..b.noise.len() - 1 {
      let t1 = exp2i(7 - left.noise_q[NOISE_ROW * e + k]);
      let t2 = exp2i(12 - right.noise_q[NOISE_ROW * e + k]);
      let fac = t1 / (1.0f32 + t2);
      ln = ln.with(NOISE_ROW * e + k, fac);
      rn = rn.with(NOISE_ROW * e + k, fac * t2);
    }
  }
  return (Data { ...left, env: le, noise: ln }, Data { ...right, env: re, noise: rn });
}
```

## Filter banks

The analysis bank splits 32 new core samples into 32 complex subbands for each of 32 time slots.
The synthesis bank joins 64 complex subbands into 64 output samples for each slot.
`W` keeps the subbands of the last two frames, because the high band of one frame starts eight slots into the previous frame.

```fern
<<*>>=
// Copy the core output of one channel after the 288 samples kept from the previous frame.
pub function load(own e: Element, side: i32, pcm: [f32], at: i32, stride: i32): Result[Element, audio.AudioError] {
  e = ready_channels(e);
  if (side < 0 || side >= e.signals.len() || at < 0 || stride < 1 || at + 1023 * stride >= pcm.len()) {
    return Err(audio.Buffer);
  }
  let signals = e.signals;
  e = Element { ...e, signals: [] };
  let s = signals[side];
  signals = signals.with(side, new_signal_placeholder());
  let Signal { analysis: x, w, y, synth, synth_at, ypos, g_temp, q_temp } = s;
  for i in 0..288 {
    x = x.with(i, x[i + 1024]);
  }
  for i in 0..1024 {
    x = x.with(288 + i, pcm[at + i * stride] * SCALE);
  }
  signals = signals.with(side, Signal { analysis: x, w: w, y: y, synth: synth, synth_at: synth_at, ypos: ypos, g_temp: g_temp, q_temp: q_temp });
  return Ok(Element { ...e, signals: signals });
}

function new_signal_placeholder(): Signal {
  return Signal { analysis: [], w: [], y: [], synth: [], synth_at: 0, ypos: 0, g_temp: [], q_temp: [] };
}

function analysis(x: [f32], own w: f32[], ypos: i32, k: Kernel): f32[] {
  let u = floats(64);
  for l in 0..32 {
    let newest = 32 * l + 319;
    for n in 0..64 {
      let sum = 0.0f32;
      for j in 0..5 {
        let at = n + 64 * j;
        sum += tab.QMF_WINDOW[2 * at] * x[newest - at];
      }
      u = u.with(n, sum);
    }
    for band in 0..32 {
      let re = 0.0f32;
      let im = 0.0f32;
      for n in 0..64 {
        re += u[n] * k.analysis_re[64 * band + n];
        im += u[n] * k.analysis_im[64 * band + n];
      }
      let at = ((ypos * 32 + l) * 32 + band) * 2;
      w = w.with(at, re).with(at + 1, im);
    }
  }
  return w;
}

// The low band `X_low`: 32 subbands of 40 slots, eight from the previous frame and 32 from this one.
function low_band(w: [f32], ypos: i32, kx: i32, kx_prev: i32): f32[] {
  let x = floats(2560);
  for k in 0..kx {
    for i in 8..40 {
      let from = ((ypos * 32 + i - 8) * 32 + k) * 2;
      x = x.with((k * 40 + i) * 2, w[from]).with((k * 40 + i) * 2 + 1, w[from + 1]);
    }
  }
  let other = 1 - ypos;
  for k in 0..kx_prev {
    for i in 0..8 {
      let from = ((other * 32 + i + 24) * 32 + k) * 2;
      x = x.with((k * 40 + i) * 2, w[from]).with((k * 40 + i) * 2 + 1, w[from + 1]);
    }
  }
  return x;
}

function synthesis(own buffer: f32[], at: i32, xre: [f32], xim: [f32], k: Kernel, own pcm: f32[], base: i32, stride: i32, channel: i32): Result[(f32[], i32, f32[]), audio.AudioError] {
  for l in 0..32 {
    if (at < 128) {
      for i in 0..KEPT {
        buffer = buffer.with(SYNTH - KEPT + i, buffer[i]);
      }
      at = SYNTH - KEPT - 128;
    } else {
      at -= 128;
    }
    for n in 0..128 {
      let sum = 0.0f32;
      for band in 0..64 {
        sum += xre[64 * l + band] * k.synthesis_re[64 * n + band] - xim[64 * l + band] * k.synthesis_im[64 * n + band];
      }
      buffer = buffer.with(at + n, sum);
    }
    for n in 0..64 {
      let out = 0.0f32;
      for i in 0..5 {
        out += buffer[at + 256 * i + n] * tab.QMF_WINDOW[128 * i + n];
        out += buffer[at + 256 * i + 192 + n] * tab.QMF_WINDOW[128 * i + 64 + n];
      }
      let value = out / SCALE;
      if (!value.is_finite()) {
        return Err(audio.Sample);
      }
      pcm = pcm.with(base + (64 * l + n) * stride + channel, value);
    }
  }
  return Ok((buffer, at, pcm));
}
```

## High frequency generation

The generator predicts each low subband with a second-order complex filter.
The patches copy the result into the high band.
The chirp factors of the noise floor bands set how much of the prediction each patch keeps.

```fern
<<*>>=
// Return alpha0 and alpha1 of each subband below k0, four values per subband.
// fern-lint: allow cyclomatic-complexity
function inverse_filter(x: [f32], k0: i32): f32[] {
  let alpha = floats(128);
  for k in 0..k0 {
    let o = 80 * k;
    let r2 = x[o] * x[o + 4] + x[o + 1] * x[o + 5];
    let i2 = x[o] * x[o + 5] - x[o + 1] * x[o + 4];
    let r1 = 0.0f32;
    let i1 = 0.0f32;
    let r0 = 0.0f32;
    for i in 1..38 {
      let a = o + 2 * i;
      r0 += x[a] * x[a] + x[a + 1] * x[a + 1];
      r1 += x[a] * x[a + 2] + x[a + 1] * x[a + 3];
      i1 += x[a] * x[a + 3] - x[a + 1] * x[a + 2];
      r2 += x[a] * x[a + 4] + x[a + 1] * x[a + 5];
      i2 += x[a] * x[a + 5] - x[a + 1] * x[a + 4];
    }
    let p010 = r2;
    let p011 = i2;
    let p210 = r0 + x[o] * x[o] + x[o + 1] * x[o + 1];
    let p100 = r0 + x[o + 76] * x[o + 76] + x[o + 77] * x[o + 77];
    let p110 = r1 + x[o] * x[o + 2] + x[o + 1] * x[o + 3];
    let p111 = i1 + x[o] * x[o + 3] - x[o + 1] * x[o + 2];
    let p000 = r1 + x[o + 76] * x[o + 78] + x[o + 77] * x[o + 79];
    let p001 = i1 + x[o + 76] * x[o + 79] - x[o + 77] * x[o + 78];
    let dk = p210 * p100 - (p110 * p110 + p111 * p111) / 1.000001f32;
    let a1r = 0.0f32;
    let a1i = 0.0f32;
    if (dk != 0.0f32) {
      a1r = (p000 * p110 - p001 * p111 - p010 * p100) / dk;
      a1i = (p000 * p111 + p001 * p110 - p011 * p100) / dk;
    }
    let a0r = 0.0f32;
    let a0i = 0.0f32;
    if (p100 != 0.0f32) {
      a0r = -(p000 + a1r * p110 + a1i * p111) / p100;
      a0i = -(p001 + a1i * p110 - a1r * p111) / p100;
    }
    if (a1r * a1r + a1i * a1i >= 16.0f32 || a0r * a0r + a0i * a0i >= 16.0f32) {
      a0r = 0.0f32;
      a0i = 0.0f32;
      a1r = 0.0f32;
      a1i = 0.0f32;
    }
    alpha = alpha.with(4 * k, a0r).with(4 * k + 1, a0i).with(4 * k + 2, a1r).with(4 * k + 3, a1i);
  }
  return alpha;
}

function chirp(own d: Data, n_q: i32): Data {
  let bw = d.bw;
  for i in 0..n_q {
    let target = if (d.invf[i] + d.invf_prev[i] == 1) { 0.6f32 } else { CHIRP[d.invf[i]] };
    let value = if (target < bw[i]) { 0.75f32 * target + 0.25f32 * bw[i] } else { 0.90625f32 * target + 0.09375f32 * bw[i] };
    bw = bw.with(i, if (value < 0.015625f32) { 0.0f32 } else { value });
  }
  return Data { ...d, bw: bw };
}

// `X_high`: 64 subbands of 40 slots. Only the subbands from kx to kx + M and the slots of this frame are set.
function high_band(x: [f32], alpha: [f32], bw: [f32], b: Bands, kx: i32, start: i32, end: i32): Result[f32[], audio.AudioError] {
  let out = floats(5120);
  let g = 0;
  let k = kx;
  let n_q = b.noise.len() - 1;
  for j in 0..b.patch_size.len() {
    for step in 0..b.patch_size[j] {
      let p = b.patch_start[j] + step;
      while (g <= n_q && k >= b.noise[g]) {
        g += 1;
      }
      g -= 1;
      if (g < 0 || g >= 5 || k >= 64) {
        return Err(audio.Header);
      }
      let a0 = alpha[4 * p + 2] * bw[g] * bw[g];
      let a1 = alpha[4 * p + 3] * bw[g] * bw[g];
      let a2 = alpha[4 * p] * bw[g];
      let a3 = alpha[4 * p + 1] * bw[g];
      for i in start..end {
        let s = (p * 40 + i) * 2;
        let re = x[s] * a0 - x[s + 1] * a1 + x[s + 2] * a2 - x[s + 3] * a3 + x[s + 4];
        let im = x[s + 1] * a0 + x[s] * a1 + x[s + 3] * a2 + x[s + 2] * a3 + x[s + 5];
        out = out.with((k * 40 + i + 2) * 2, re).with((k * 40 + i + 2) * 2 + 1, im);
      }
      k += 1;
    }
  }
  return Ok(out);
}
```

## Envelope adjustment

The adjuster maps the envelope, noise floor and sinusoid values to QMF subbands.
It measures the energy of the generated high band, and it calculates a gain for each subband and envelope.
The limiter sets a maximum for each gain, then the gains are smoothed in time.
The noise table and the four sinusoid phases continue from one slot to the next, and from one frame to the next.

```fern
<<*>>=
function table_for(b: Bands, res: i32): i32[] {
  return if (res == 1) { b.high } else { b.low };
}

// fern-lint: allow cyclomatic-complexity
function mapping(own d: Data, b: Bands, kx: i32): Result[(Data, Adjust), audio.AudioError] {
  let grid = d.grid;
  let count = 5 * ROW;
  let e_orig = floats(count);
  let q_mapped = floats(count);
  let s_mapped = ints(count);
  let s_index = d.s_index;
  for i in ROW..s_index.len() {
    s_index = s_index.with(i, 0);
  }
  let n_q = b.noise.len() - 1;
  let n_high = b.high.len() - 1;
  for e in 0..grid.envelopes {
    let table = table_for(b, grid.freq_res[e + 1]);
    if (table[0] != kx) {
      return Err(audio.Header);
    }
    for i in 0..table.len() - 1 {
      for m in table[i]..table[i + 1] {
        e_orig = e_orig.with(ROW * e + m - kx, d.env[ROW * (e + 1) + i]);
      }
    }
    let floor = if (grid.noises > 1 && grid.t_env[e] >= grid.t_q[1]) { 2 } else { 1 };
    for i in 0..n_q {
      for m in b.noise[i]..b.noise[i + 1] {
        q_mapped = q_mapped.with(ROW * e + m - kx, d.noise[NOISE_ROW * floor + i]);
      }
    }
    if (d.harmonic) {
      for i in 0..n_high {
        let middle = b.high[i] + b.high[i + 1] >> 1;
        let keep = e >= grid.e_a1 || s_index[middle - kx] == 1;
        s_index = s_index.with(ROW * (e + 1) + middle - kx, if (keep) { d.harmonics[i] } else { 0 });
      }
    }
    for i in 0..table.len() - 1 {
      let present = 0;
      for m in table[i]..table[i + 1] {
        if (s_index[ROW * (e + 1) + m - kx] != 0) {
          present = 1;
        }
      }
      for m in table[i]..table[i + 1] {
        s_mapped = s_mapped.with(ROW * e + m - kx, present);
      }
    }
  }
  for j in 0..ROW {
    s_index = s_index.with(j, s_index[ROW * grid.envelopes + j]);
  }
  let adjust = Adjust { e_orig: e_orig, q_mapped: q_mapped, s_mapped: s_mapped, e_curr: [], gain: [], q_m: [], s_m: [] };
  return Ok((Data { ...d, s_index: s_index }, adjust));
}

function energy(x: [f32], k: i32, from: i32, to: i32): f32 {
  let sum0 = 0.0f32;
  let sum1 = 0.0f32;
  for i in from..to {
    let a = (k * 40 + i) * 2;
    sum0 += x[a] * x[a];
    sum1 += x[a + 1] * x[a + 1];
  }
  return sum0 + sum1;
}

function estimate(x: [f32], grid: Grid, b: Bands, kx: i32, m: i32, interpolate: boolean): f32[] {
  let e_curr = floats(5 * ROW);
  for e in 0..grid.envelopes {
    let from = 2 * grid.t_env[e] + 2;
    let to = 2 * grid.t_env[e + 1] + 2;
    if (interpolate) {
      let recip = 0.5f32 / ((grid.t_env[e + 1] - grid.t_env[e]) as f32);
      for band in 0..m {
        e_curr = e_curr.with(ROW * e + band, energy(x, band + kx, from, to) * recip);
      }
    } else {
      let table = table_for(b, grid.freq_res[e + 1]);
      for p in 0..table.len() - 1 {
        let sum = 0.0f32;
        for k in table[p]..table[p + 1] {
          sum += energy(x, k, from, to);
        }
        sum /= ((to - from) * (table[p + 1] - table[p])) as f32;
        for k in table[p]..table[p + 1] {
          e_curr = e_curr.with(ROW * e + k - kx, sum);
        }
      }
    }
  }
  return e_curr;
}

// fern-lint: allow cyclomatic-complexity
function gains(own a: Adjust, d: Data, b: Bands, kx: i32, limiter_gains: i32): Adjust {
  let grid = d.grid;
  let gain = floats(5 * ROW);
  let q_m = floats(5 * ROW);
  let s_m = floats(5 * ROW);
  let epsilon = 1.1920929e-07f32;
  let smallest = 1.17549435e-38f32;
  for e in 0..grid.envelopes {
    let delta = if (e == grid.e_a1 || e == grid.e_a0) { 0.0f32 } else { 1.0f32 };
    for k in 0..b.limiter.len() - 1 {
      let low = ROW * e + b.limiter[k] - kx;
      let high = ROW * e + b.limiter[k + 1] - kx;
      for m in low..high {
        let temp = a.e_orig[m] / (1.0f32 + a.q_mapped[m]);
        q_m = q_m.with(m, (temp * a.q_mapped[m]).sqrt());
        s_m = s_m.with(m, (temp * (d.s_index[ROW * (e + 1) + m - ROW * e] as f32)).sqrt());
        let value = if (a.s_mapped[m] == 0) { (a.e_orig[m] / ((1.0f32 + a.e_curr[m]) * (1.0f32 + a.q_mapped[m] * delta))).sqrt() } else { (a.e_orig[m] * a.q_mapped[m] / ((1.0f32 + a.e_curr[m]) * (1.0f32 + a.q_mapped[m]))).sqrt() };
        gain = gain.with(m, value + smallest);
      }
      let sum0 = 0.0f32;
      let sum1 = 0.0f32;
      for m in low..high {
        sum0 += a.e_orig[m];
        sum1 += a.e_curr[m];
      }
      let gain_max = LIMITER_GAINS[limiter_gains] * ((epsilon + sum0) / (epsilon + sum1)).sqrt();
      if (gain_max > 100000.0f32) {
        gain_max = 100000.0f32;
      }
      for m in low..high {
        let q_max = q_m[m] * gain_max / gain[m];
        if (q_max < q_m[m]) {
          q_m = q_m.with(m, q_max);
        }
        if (gain_max < gain[m]) {
          gain = gain.with(m, gain_max);
        }
      }
      sum0 = 0.0f32;
      sum1 = 0.0f32;
      for m in low..high {
        sum0 += a.e_orig[m];
        let noise = if (delta != 0.0f32 && s_m[m] == 0.0f32) { q_m[m] * q_m[m] } else { 0.0f32 };
        sum1 += a.e_curr[m] * gain[m] * gain[m] + s_m[m] * s_m[m] + noise;
      }
      let boost = ((epsilon + sum0) / (epsilon + sum1)).sqrt();
      if (boost > 1.584893192f32) {
        boost = 1.584893192f32;
      }
      for m in low..high {
        gain = gain.with(m, gain[m] * boost);
        q_m = q_m.with(m, q_m[m] * boost);
        s_m = s_m.with(m, s_m[m] * boost);
      }
    }
  }
  return Adjust { ...a, gain: gain, q_m: q_m, s_m: s_m };
}

function copy_row(own to: f32[], to_row: i32, from: [f32], from_row: i32, count: i32): f32[] {
  for m in 0..count {
    to = to.with(ROW * to_row + m, from[ROW * from_row + m]);
  }
  return to;
}

function shift_rows(own values: f32[], to_row: i32, from_row: i32): f32[] {
  for m in 0..ROW {
    values = values.with(ROW * to_row + m, values[ROW * from_row + m]);
  }
  return values;
}

// Smooth the gains in time, then write the adjusted high band and the noise or sinusoids to `Y`.
// fern-lint: allow cyclomatic-complexity
function assemble(own s: Signal, own d: Data, x: [f32], a: Adjust, kx: i32, m: i32, h: Header, reset: boolean): (Signal, Data) {
  let Signal { analysis: x_kept, w, y, synth, synth_at, ypos, g_temp, q_temp } = s;
  let grid = d.grid;
  let h_sl = if (h.smoothing == 1) { 0 } else { 4 };
  let t0 = 2 * grid.t_env[0];
  if (reset) {
    for i in 0..h_sl {
      g_temp = copy_row(g_temp, i + t0, a.gain, 0, m);
      q_temp = copy_row(q_temp, i + t0, a.q_m, 0, m);
    }
  } else if (h_sl > 0) {
    for i in 0..4 {
      g_temp = shift_rows(g_temp, i + t0, i + 2 * grid.t_env_old);
      q_temp = shift_rows(q_temp, i + t0, i + 2 * grid.t_env_old);
    }
  }
  for e in 0..grid.envelopes {
    for i in 2 * grid.t_env[e]..2 * grid.t_env[e + 1] {
      g_temp = copy_row(g_temp, h_sl + i, a.gain, e, m);
      q_temp = copy_row(q_temp, h_sl + i, a.q_m, e, m);
    }
  }
  let index_noise = d.index_noise;
  let index_sine = d.index_sine;
  let flip = 1 - 2 * (kx & 1);
  for e in 0..grid.envelopes {
    let transient = e == grid.e_a0 || e == grid.e_a1;
    for i in 2 * grid.t_env[e]..2 * grid.t_env[e + 1] {
      let row = ((ypos * 38 + i) * 64 + kx) * 2;
      let phi0 = if (index_sine == 0) { 1.0f32 } else if (index_sine == 2) { -1.0f32 } else { 0.0f32 };
      let phi1 = if (index_sine == 1) { flip as f32 } else if (index_sine == 3) { (-flip) as f32 } else { 0.0f32 };
      let noise = index_noise;
      for band in 0..m {
        let g_filt = 0.0f32;
        let q_filt = 0.0f32;
        if (h_sl > 0 && !transient) {
          for j in 0..h_sl + 1 {
            g_filt += g_temp[ROW * (i + h_sl - j) + band] * SMOOTH[j];
            q_filt += q_temp[ROW * (i + h_sl - j) + band] * SMOOTH[j];
          }
        } else {
          g_filt = g_temp[ROW * (i + h_sl) + band];
          q_filt = q_temp[ROW * i + band];
        }
        let from = ((kx + band) * 40 + i + 2) * 2;
        let re = x[from] * g_filt;
        let im = x[from + 1] * g_filt;
        let sine = a.s_m[ROW * e + band];
        if (!transient) {
          noise = noise + 1 & 511;
          if (sine != 0.0f32) {
            re += sine * phi0;
            im += sine * phi1;
          } else {
            re += q_filt * tab.NOISE[2 * noise];
            im += q_filt * tab.NOISE[2 * noise + 1];
          }
          phi1 = -phi1;
        } else {
          let sign = if ((index_sine + (kx & 1) & 2) == 0) { 1.0f32 } else { -1.0f32 };
          let odd_band = (band & 1) == 1;
          let factor = if (odd_band && (index_sine & 1) == 1) { -sign } else { sign };
          if ((index_sine & 1) == 0) {
            re += sine * factor;
          } else {
            im += sine * factor;
          }
        }
        y = y.with(row + 2 * band, re).with(row + 2 * band + 1, im);
      }
      index_noise = index_noise + m & 511;
      index_sine = index_sine + 1 & 3;
    }
  }
  let signal = Signal { analysis: x_kept, w: w, y: y, synth: synth, synth_at: synth_at, ypos: ypos, g_temp: g_temp, q_temp: q_temp };
  return (signal, Data { ...d, index_noise: index_noise, index_sine: index_sine });
}

// The subbands of the 32 output slots, split into real and imaginary parts.
// The first slots of a frame take the high band of the previous frame, up to its last time border.
function subbands(y: [f32], ypos: i32, x: [f32], d: Data, kx_prev: i32, m_prev: i32, kx: i32, m: i32): (f32[], f32[]) {
  let xre = floats(2432);
  let xim = floats(2432);
  let lead = 2 * d.grid.t_env_old - 32;
  if (lead < 0) {
    lead = 0;
  }
  let previous = 1 - ypos;
  for i in 0..lead {
    for k in 0..kx_prev {
      xre = xre.with(64 * i + k, x[(k * 40 + i + 2) * 2]);
      xim = xim.with(64 * i + k, x[(k * 40 + i + 2) * 2 + 1]);
    }
    for k in kx_prev..kx_prev + m_prev {
      let at = ((previous * 38 + i + 32) * 64 + k) * 2;
      xre = xre.with(64 * i + k, y[at]);
      xim = xim.with(64 * i + k, y[at + 1]);
    }
  }
  for i in lead..38 {
    for k in 0..kx {
      xre = xre.with(64 * i + k, x[(k * 40 + i + 2) * 2]);
      xim = xim.with(64 * i + k, x[(k * 40 + i + 2) * 2 + 1]);
    }
    if (i < 32) {
      for k in kx..kx + m {
        let at = ((ypos * 38 + i) * 64 + k) * 2;
        xre = xre.with(64 * i + k, y[at]);
        xim = xim.with(64 * i + k, y[at + 1]);
      }
    }
  }
  return (xre, xim);
}
```

## Applying SBR

`apply` turns the element off when a frame after a header has no SBR data.
It then dequantizes the values of the frame and processes each channel in turn: analysis, the low band, high frequency generation, envelope adjustment, parametric stereo and synthesis.
`outputs` gives the interleaved output channel of each channel of the element, or of the left and the right channel of parametric stereo.

```fern
<<*>>=
// fern-lint: allow cyclomatic-complexity
function channel(own e: Element, side: i32, k: Kernel, own pcm: f32[], base: i32, stride: i32, outputs: [i32]): Result[(Element, f32[]), audio.AudioError] {
  let signals = e.signals;
  let data = e.data;
  e = Element { ...e, signals: [], data: [] };
  let s = signals[side];
  signals = signals.with(side, new_signal_placeholder());
  let d = data[side];
  let Signal { analysis: x, w, y, synth, synth_at, ypos, g_temp, q_temp } = s;
  w = analysis(x, w, ypos, k);
  let low = low_band(w, ypos, e.kx, e.kx_prev);
  ypos = 1 - ypos;
  s = Signal { analysis: x, w: w, y: y, synth: synth, synth_at: synth_at, ypos: ypos, g_temp: g_temp, q_temp: q_temp };
  if (e.start) {
    let b = e.bands;
    let alpha = inverse_filter(low, b.k0);
    d = chirp(d, b.noise.len() - 1);
    let grid = d.grid;
    let high = high_band(low, alpha, d.bw, b, e.kx, 2 * grid.t_env[0], 2 * grid.t_env[grid.envelopes])?;
    let (mapped, adjust) = mapping(d, b, e.kx)?;
    let measured = Adjust { ...adjust, e_curr: estimate(high, grid, b, e.kx, e.m, e.header.interpolate == 1) };
    let gained = gains(measured, mapped, b, e.kx, e.header.limiter_gains);
    let (next_signal, next_data) = assemble(s, mapped, high, gained, e.kx, e.m, e.header, e.reset);
    s = next_signal;
    d = next_data;
  }
  let Signal { analysis: x2, w: w2, y: y2, synth: buffer, synth_at: at, ypos: ypos2, g_temp: g2, q_temp: q2 } = s;
  let (xre, xim) = subbands(y2, ypos2, low, d, e.kx_prev, e.m_prev, e.kx, e.m);
  if (e.wide) {
    let stereo = e.stereo;
    let right_synth = e.right;
    e = Element { ...e, stereo: ps.idle(), right: [] };
    let (next_stereo, left, right) = ps.apply(stereo, k.stereo, ps.Signal { re: xre, im: xim }, e.kx + e.m);
    xre = left.re;
    xim = left.im;
    let (right_buffer, end, right_pcm) = synthesis(right_synth, e.right_at, right.re, right.im, k, pcm, base, stride, outputs[1])?;
    pcm = right_pcm;
    e = Element { ...e, stereo: next_stereo, right: right_buffer, right_at: end };
  }
  let (next_buffer, next_at, next_pcm) = synthesis(buffer, at, xre, xim, k, pcm, base, stride, outputs[side])?;
  signals = signals.with(side, Signal { analysis: x2, w: w2, y: y2, synth: next_buffer, synth_at: next_at, ypos: ypos2, g_temp: g2, q_temp: q2 });
  return Ok((Element { ...e, signals: signals, data: data.with(side, d) }, next_pcm));
}

function fits(outputs: i32, channels: i32, length: i32, base: i32, stride: i32): boolean {
  return outputs == channels && base >= 0 && stride >= 1 && base + 2048 * stride <= length;
}

function dequantize(own e: Element): Element {
  let data = e.data;
  e = Element { ...e, data: [] };
  if (e.kind == 1 && e.coupling) {
    let (left, right) = dequant_coupled(data[0], data[1], e.bands);
    return Element { ...e, data: [left, right], ready: false };
  }
  let out: Data[] = [];
  for d in data {
    out = out.append(dequant_single(d, e.bands));
  }
  return Element { ...e, data: out, ready: false };
}

// Write 2048 samples of each channel of the element, at `base + n * stride + outputs[side]`.
pub function apply(own e: Element, k: Kernel, own pcm: f32[], base: i32, stride: i32, outputs: [i32]): Result[(Element, f32[]), audio.AudioError] {
  e = ready_channels(e);
  if (!fits(outputs.len(), e.signals.len() + (if (e.wide) { 1 } else { 0 }), pcm.len(), base, stride)) {
    return Err(audio.Buffer);
  }
  if (e.start && !e.ready) {
    e = turn_off(e);
  }
  if (!e.pushed) {
    e = Element { ...e, kx_prev: e.kx, m_prev: e.m };
  }
  e = Element { ...e, pushed: false };
  if (e.start) {
    e = dequantize(e);
  }
  for side in 0..e.signals.len() {
    let (next, out) = channel(e, side, k, pcm, base, stride, outputs)?;
    e = next;
    pcm = out;
  }
  return Ok((e, pcm));
}
```
