# Spectral band replication

This module decodes the spectral band replication (SBR) data of HE-AAC. It applies the data to the output of the AAC-LC core.
It follows ISO/IEC 14496-3 subclause 4.6.18. The SBR rate is two times the core rate.
Thus each channel gives 2048 samples for a core frame of 1024 samples.

An `Element` holds the SBR state of one channel element of the core: one channel for a single channel or LFE element, two for a channel pair.
`read` takes the SBR extension payload of a fill element. `apply` runs the QMF analysis, the high-frequency generation and adjustment, and the QMF synthesis of one channel.
An element with no SBR data, such as an LFE element, goes through the QMF banks only.
Its output is the core output at the SBR rate.

Invalid SBR data does not stop the decoder. The element turns its SBR off and uses the QMF banks only.
SBR starts again at the next SBR header.
A parametric stereo extension returns `Unsupported`.

```fern
<<*>>=
// Spectral band replication of HE-AAC, ISO/IEC 14496-3 subclause 4.6.18.

import "std/audio/aac/bits";
import "std/audio/aac/sbr_tables" as tables;
import "std/audio/pcm" as audio;
import "std/f32";
import "std/f64";

// The largest-absolute-value offset of each codebook in `tables.HUFF_FAST` order.
const LAV: i32[] = [60, 60, 24, 24, 31, 31, 12, 12, 31, 12];

const T_ENV_1_5: i32 = 0;

const F_ENV_1_5: i32 = 1;

const T_ENV_BAL_1_5: i32 = 2;

const F_ENV_BAL_1_5: i32 = 3;

const T_ENV_3_0: i32 = 4;

const F_ENV_3_0: i32 = 5;

const T_ENV_BAL_3_0: i32 = 6;

const F_ENV_BAL_3_0: i32 = 7;

const T_NOISE_3_0: i32 = 8;

const T_NOISE_BAL_3_0: i32 = 9;

const FIXFIX: i32 = 0;

const VARFIX: i32 = 2;

const CEIL_LOG2: i32[] = [0, 1, 2, 2, 3, 3];

const LIMITER_WARP: f32[] = [1.32715174f32, 1.18509277f32, 1.11987160f32];

const LIMITER_GAIN: f32[] = [0.70795f32, 1.0f32, 1.41254f32, 10000000000.0f32];

const CHIRP: f32[] = [0.0f32, 0.75f32, 0.9f32, 0.98f32];

const SMOOTH: f32[] = [0.33333333333333f32, 0.30150283239582f32, 0.21816949906249f32, 0.11516383427084f32, 0.03183050093751f32];

// The largest table widths: 48 SBR bands, 5 envelopes, 5 noise bands.
const BANDS: i32 = 48;

const FLT_MIN: f32 = 0.0000000000000000000000000000000000000117549435f32;

const FLT_EPSILON: f32 = 0.00000011920929f32;

const SQRT2: f64 = 1.4142135623730951;

// The `start` to `noise_bands` fields select the frequency tables. A change of one of them resets the tables.
pub struct Header { amp_res: i32, start: i32, stop: i32, xover: i32, freq_scale: i32, alter_scale: i32, noise_bands: i32, limiter_bands: i32, limiter_gains: i32, interpol_freq: i32, smoothing: i32 }

// `high`, `low`, `noise` and `lim` are band borders in QMF subbands. Patch `j` copies `count[j]` subbands from subband `source[j]`.
pub struct Bands { k0: i32, k2: i32, master: i32[], high: i32[], low: i32[], noise: i32[], lim: i32[], count: i32[], source: i32[] }

// The bitstream state of one channel. Row 0 of `env_q`, `noise_q` and `sines` holds the last row of the previous frame.
pub struct Data { num_env: i32, num_noise: i32, frame_class: i32, amp_res: i32, freq_res: i32[], t_env: i32[], t_q: i32[], t_env_old: i32, ea0: i32, ea1: i32, df_env: i32[], df_noise: i32[], invf: i32[], invf_old: i32[], env_q: i32[], noise_q: i32[], env: f32[], noise: f32[], harmonic_flag: i32, harmonic: i32[], sines: i32[] }

// The signal state of one channel: the analysis input, two frames of analysis output, two frames of adjusted high band, and the synthesis input.
pub struct Bank { x: f32[], w: f32[], y: f32[], v: f32[], g_temp: f32[], q_temp: f32[], ypos: i32, bw: f32[], index_noise: i32, index_sine: i32 }

// Storage that each channel uses again in each frame.
pub struct Scratch { low: f32[], high: f32[], a0: f32[], a1: f32[], syn: f32[], u: f32[], curr: f32[], orig: f32[], qmap: f32[], smap: i32[], gain: f32[], qm: f32[], sm: f32[] }

pub struct Element { kind: i32, rate: i32, start: boolean, ready: boolean, reset: boolean, pushed: boolean, coupling: boolean, header: Header, bands: Bands, kx: i32, m: i32, kx_old: i32, m_old: i32, data: Data[], banks: Bank[], scratch: Scratch }

function zeros(count: i32): f32[] {
  let values: f32[] = [];
  for _ in 0..count {
    values = values.append(0.0f32);
  }
  return values;
}

function ints(count: i32, value: i32): i32[] {
  let values: i32[] = [];
  for _ in 0..count {
    values = values.append(value);
  }
  return values;
}

function data(): Data {
  return Data { num_env: 0, num_noise: 0, frame_class: 0, amp_res: 0, freq_res: ints(6, 0), t_env: ints(6, 0), t_q: ints(3, 0), t_env_old: 0, ea0: 0, ea1: -1, df_env: ints(5, 0), df_noise: ints(2, 0), invf: ints(5, 0), invf_old: ints(5, 0), env_q: ints(6 * BANDS, 0), noise_q: ints(15, 0), env: zeros(6 * BANDS), noise: zeros(15), harmonic_flag: 0, harmonic: ints(BANDS, 0), sines: ints(8 * BANDS, 0) };
}

function bank(): Bank {
  return Bank { x: zeros(1312), w: zeros(2 * 32 * 32 * 2), y: zeros(2 * 38 * 64 * 2), v: zeros(1280), g_temp: zeros(42 * BANDS), q_temp: zeros(42 * BANDS), ypos: 0, bw: zeros(5), index_noise: 0, index_sine: 0 };
}

function unset(): Header {
  return Header { amp_res: 0, start: -1, stop: -1, xover: -1, freq_scale: -1, alter_scale: -1, noise_bands: -1, limiter_bands: 0, limiter_gains: 0, interpol_freq: 0, smoothing: 0 };
}

// `kind` is the element identifier of the core: 0 single channel, 1 channel pair, 2 coupling channel, 3 LFE.
// `rate` is the SBR rate, two times the core rate.
pub function create(kind: i32, rate: i32): Element {
  let channels = if (kind == 1) { 2 } else { 1 };
  let all: Data[] = [];
  let banks: Bank[] = [];
  for _ in 0..channels {
    all = all.append(data());
    banks = banks.append(bank());
  }
  let scratch = Scratch { low: zeros(32 * 40 * 2), high: zeros(64 * 40 * 2), a0: zeros(64), a1: zeros(64), syn: zeros(32 * 64 * 2), u: zeros(64), curr: zeros(5 * BANDS), orig: zeros(5 * BANDS), qmap: zeros(5 * BANDS), smap: ints(5 * BANDS, 0), gain: zeros(5 * BANDS), qm: zeros(5 * BANDS), sm: zeros(5 * BANDS) };
  let bands = Bands { k0: 0, k2: 0, master: [], high: [], low: [], noise: [], lim: [], count: [], source: [] };
  return Element { kind: kind, rate: rate, start: false, ready: false, reset: false, pushed: false, coupling: false, header: unset(), bands: bands, kx: 32, m: 0, kx_old: 0, m_old: 0, data: all, banks: banks, scratch: scratch };
}

// A placeholder with no storage, for an element that is out of its array.
pub function idle(): Element {
  let bands = Bands { k0: 0, k2: 0, master: [], high: [], low: [], noise: [], lim: [], count: [], source: [] };
  let scratch = Scratch { low: [], high: [], a0: [], a1: [], syn: [], u: [], curr: [], orig: [], qmap: [], smap: [], gain: [], qm: [], sm: [] };
  return Element { kind: 0, rate: 0, start: false, ready: false, reset: false, pushed: false, coupling: false, header: unset(), bands: bands, kx: 32, m: 0, kx_old: 0, m_old: 0, data: [], banks: [], scratch: scratch };
}

// SBR off: the QMF banks only, until the next header gives new frequency tables.
function turnoff(own e: Element): Element {
  let all: Data[] = [];
  for d in e.data {
    all = all.append(Data { ...d, ea1: -1 });
  }
  return Element { ...e, start: false, ready: false, kx: 32, m: 0, data: all, header: Header { ...e.header, start: -1, stop: -1, xover: -1, freq_scale: -1, alter_scale: -1, noise_bands: -1 } };
}

function get(input: [u8], reader: bits.Reader, count: i32): Result[(bits.Reader, i32), audio.AudioError] {
  let (next, value) = bits.read(input, reader, count)?;
  return Ok((next, value as i32));
}

// Round half to even, as C `lrintf` does.
function nearest(x: f32): i32 {
  let floor = x.floor();
  let fraction = x - floor;
  let whole = floor as i32;
  if (fraction > 0.5f32 || fraction == 0.5f32 && (whole & 1) != 0) {
    return whole + 1;
  }
  return whole;
}

// 2 to the power of `e`, exactly, for the exponents of the envelope and noise scale factors.
function pow2(e: i32): f64 {
  return f64_from_bits((e + 1023) as i64 << 52i64);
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

// The widths of `count` bands from `start` to `stop` on a logarithmic scale.
function make_bands(start: i32, stop: i32, count: i32): i32[] {
  let base = (stop as f32 / (start as f32)).pow(1.0f32 / (count as f32));
  let product = start as f32;
  let previous = start;
  let out: i32[] = [];
  for _ in 0..count - 1 {
    product *= base;
    let present = nearest(product);
    out = out.append(present - previous);
    previous = present;
  }
  return out.append(stop - previous);
}

const OFFSET_RATES: i32[] = [16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000, 128000, 176400, 192000];

const OFFSET_ROWS: i32[] = [0, 1, 2, 3, 4, 4, 4, 5, 5, 5, 5, 5];

function offset_row(rate: i32): i32 {
  for i in 0..OFFSET_RATES.len() {
    if (OFFSET_RATES[i] == rate) {
      return OFFSET_ROWS[i];
    }
  }
  return -1;
}

function part(values: [i32], from: i32, to: i32): i32[] {
  let out: i32[] = [];
  for i in from..to {
    out = out.append(values[i]);
  }
  return out;
}

function cumulative(start: i32, widths: [i32]): Result[i32[], audio.AudioError] {
  let out: i32[] = [start];
  for width in widths {
    if (width <= 0) {
      return Err(audio.Header);
    }
    out = out.append(out[out.len() - 1] + width);
  }
  return Ok(out);
}

// The border of the highest SBR band.
function stop_band(h: Header, rate: i32, k0: i32, temp: i32): i32 {
  let stop_min = ((temp << 8) + (rate >> 1)) / rate;
  let k2 = if (h.stop == 14) { 2 * k0 } else if (h.stop == 15) { 3 * k0 } else { stop_min };
  if (h.stop < 14) {
    let widths = sorted(make_bands(stop_min, 64, 13));
    for k in 0..h.stop {
      k2 += widths[k];
    }
  }
  return if (k2 > 64) { 64 } else { k2 };
}

function linear_master(h: Header, k0: i32, k2: i32): Result[i32[], audio.AudioError] {
  let dk = h.alter_scale + 1;
  let n = k2 - k0 + (dk & 2) >> dk << 1;
  if (n <= 0) {
    return Err(audio.Header);
  }
  let widths = ints(n, dk);
  let rest = k2 - k0 - n * dk;
  if (rest < 0) {
    widths = widths.with(0, widths[0] - 1);
    if (rest < -1) {
      widths = widths.with(1, widths[1] - 1);
    }
  } else if (rest > 0) {
    widths = widths.with(n - 1, widths[n - 1] + 1);
  }
  let out: i32[] = [k0];
  for width in widths {
    out = out.append(out[out.len() - 1] + width);
  }
  return Ok(out);
}

function log_master(h: Header, k0: i32, k2: i32): Result[i32[], audio.AudioError] {
  let half = 7 - h.freq_scale;
  let two_regions = 49 * k2 > 110 * k0;
  let k1 = if (two_regions) { 2 * k0 } else { k2 };
  let num0 = nearest(half as f32 * (k1 as f32 / (k0 as f32)).log2()) * 2;
  if (num0 <= 0) {
    return Err(audio.Header);
  }
  let vk0 = sorted(make_bands(k0, k1, num0));
  let first = cumulative(k0, vk0)?;
  if (!two_regions) {
    return Ok(first);
  }
  let second = upper_region(h, half, k1, k2, vk0[num0 - 1])?;
  for i in 1..second.len() {
    first = first.append(second[i]);
  }
  return Ok(first);
}

// The bands above `k1` of a two-region table. No band there is narrower than the widest band below.
function upper_region(h: Header, half: i32, k1: i32, k2: i32, max0: i32): Result[i32[], audio.AudioError] {
  let warp = if (h.alter_scale != 0) { 0.76923076923076923077f32 } else { 1.0f32 };
  let num1 = nearest(half as f32 * warp * (k2 as f32 / (k1 as f32)).log2()) * 2;
  if (num1 <= 0) {
    return Err(audio.Header);
  }
  let vk1 = make_bands(k1, k2, num1);
  let min1 = vk1[0];
  for width in vk1 {
    min1 = if (width < min1) { width } else { min1 };
  }
  if (min1 < max0) {
    vk1 = sorted(vk1);
    let spread = vk1[num1 - 1] - vk1[0] >> 1;
    let change = if (max0 - vk1[0] < spread) { max0 - vk1[0] } else { spread };
    vk1 = vk1.with(0, vk1[0] + change);
    vk1 = vk1.with(num1 - 1, vk1[num1 - 1] - change);
  }
  return cumulative(k1, sorted(vk1));
}

// The master frequency band table, ISO/IEC 14496-3 4.6.18.3.2.1.
// fern-lint: allow cyclomatic-complexity
function master(h: Header, rate: i32): Result[Bands, audio.AudioError] {
  let row = offset_row(rate);
  if (row < 0 || h.start < 0) {
    return Err(audio.Header);
  }
  let temp = if (rate < 32000) { 3000 } else if (rate < 64000) { 4000 } else { 5000 };
  let start_min = ((temp << 7) + (rate >> 1)) / rate;
  let k0 = start_min + tables.OFFSETS[16 * row + h.start];
  let k2 = stop_band(h, rate, k0, temp);
  let limit = if (rate <= 32000) { 48 } else if (rate == 44100) { 35 } else { 32 };
  if (k2 - k0 > limit) {
    return Err(audio.Header);
  }
  let table = if (h.freq_scale == 0) { linear_master(h, k0, k2)? } else { log_master(h, k0, k2)? };
  if (h.xover >= table.len() - 1) {
    return Err(audio.Header);
  }
  return Ok(Bands { k0: k0, k2: k2, master: table, high: [], low: [], noise: [], lim: [], count: [], source: [] });
}

// Build the patches that copy low subbands into the high band, ISO/IEC 14496-3 4.6.18.6.3.
// fern-lint: allow cyclomatic-complexity
function patches(own b: Bands, rate: i32, kx: i32, m: i32): Result[Bands, audio.AudioError] {
  let n_master = b.master.len() - 1;
  let msb = b.k0;
  let usb = kx;
  let goal = ((1000 << 11) + (rate >> 1)) / rate;
  let k = n_master;
  if (goal < kx + m) {
    k = 0;
    while (b.master[k] < goal) {
      k += 1;
    }
  }
  let count: i32[] = [];
  let source: i32[] = [];
  let last_k = -1;
  let last_msb = -1;
  let sb = 0;
  while (true) {
    if (k == last_k && msb == last_msb) {
      return Err(audio.Header);
    }
    last_k = k;
    last_msb = msb;
    let odd = 0;
    let i = k;
    while (i == k || sb > b.k0 - 1 + msb - odd) {
      sb = b.master[i];
      odd = sb + b.k0 & 1;
      i -= 1;
    }
    if (count.len() > 5) {
      return Err(audio.Header);
    }
    let width = if (sb - usb > 0) { sb - usb } else { 0 };
    if (width > 0) {
      count = count.append(width);
      source = source.append(b.k0 - odd - width);
      usb = sb;
      msb = sb;
    } else {
      msb = kx;
    }
    if (b.master[k] - sb < 3) {
      k = n_master;
    }
    if (sb == kx + m) {
      break;
    }
  }
  if (count.len() > 1 && count[count.len() - 1] < 3) {
    count = part(count, 0, count.len() - 1);
    source = part(source, 0, source.len() - 1);
  }
  return Ok(Bands { ...b, count: count, source: source });
}

function contains(values: [i32], value: i32): boolean {
  for v in values {
    if (v == value) {
      return true;
    }
  }
  return false;
}

// The limiter band table, ISO/IEC 14496-3 4.6.18.3.2.3.
// fern-lint: allow cyclomatic-complexity
function limiter(own b: Bands, h: Header, kx: i32): Bands {
  let n_low = b.low.len() - 1;
  if (h.limiter_bands == 0) {
    return Bands { ...b, lim: [b.low[0], b.low[n_low]] };
  }
  let warp = LIMITER_WARP[h.limiter_bands - 1];
  let borders: i32[] = [kx];
  for c in b.count {
    borders = borders.append(borders[borders.len() - 1] + c);
  }
  let lim: i32[] = [];
  for v in b.low {
    lim = lim.append(v);
  }
  for k in 1..b.count.len() {
    lim = lim.append(borders[k]);
  }
  lim = sorted(lim);
  let n = n_low + b.count.len() - 1;
  let at = 1;
  let out = 0;
  while (out < n) {
    let next = lim[at];
    if (next as f32 >= lim[out] as f32 * warp) {
      out += 1;
      lim = lim.with(out, next);
      at += 1;
    } else if (next == lim[out] || !contains(borders, next)) {
      at += 1;
      n -= 1;
    } else if (!contains(borders, lim[out])) {
      lim = lim.with(out, next);
      at += 1;
      n -= 1;
    } else {
      out += 1;
      lim = lim.with(out, next);
      at += 1;
    }
  }
  return Bands { ...b, lim: part(lim, 0, n + 1) };
}

// The derived tables, ISO/IEC 14496-3 4.6.18.3.2.2. They give the new crossover `kx` and band count `m`.
// fern-lint: allow cyclomatic-complexity
function derived(own b: Bands, h: Header, rate: i32): Result[(Bands, i32, i32), audio.AudioError] {
  let n_high = b.master.len() - 1 - h.xover;
  let n_low = n_high + 1 >> 1;
  let high = part(b.master, h.xover, h.xover + n_high + 1);
  let m = high[n_high] - high[0];
  let kx = high[0];
  if (kx + m > 64 || kx > 32) {
    return Err(audio.Header);
  }
  let odd = n_high & 1;
  let low: i32[] = [high[0]];
  for k in 1..n_low + 1 {
    low = low.append(high[2 * k - odd]);
  }
  let n_q = nearest(h.noise_bands as f32 * (b.k2 as f32 / (kx as f32)).log2());
  if (n_q < 1) {
    n_q = 1;
  }
  if (n_q > 5) {
    return Err(audio.Header);
  }
  let noise: i32[] = [low[0]];
  let temp = 0;
  for k in 1..n_q + 1 {
    temp += (n_low - temp) / (n_q + 1 - k);
    noise = noise.append(low[temp]);
  }
  let built = patches(Bands { ...b, high: high, low: low, noise: noise }, rate, kx, m)?;
  return Ok((limiter(built, h, kx), kx, m));
}

function reset_tables(own e: Element): Element {
  let rate = e.rate;
  let h = e.header;
  let made = match (master(h, rate)) {
    Ok(b) => derived(b, h, rate),
    Err(error) => Err(error),
  };
  return match (made) {
    Ok(found) => {
      let (b, kx, m) = found;
      let banks: Bank[] = [];
      for k in e.banks {
        banks = banks.append(Bank { ...k, index_noise: 0 });
      }
      Element { ...e, bands: b, kx: kx, m: m, banks: banks }
    },
    Err(_) => turnoff(e),
  };
}

// ISO/IEC 14496-3 Table 4.62.
// fern-lint: allow cyclomatic-complexity
function header(input: [u8], reader: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let old = e.header;
  let (b1, amp_res) = get(input, reader, 1)?;
  let (b2, start) = get(input, b1, 4)?;
  let (b3, stop) = get(input, b2, 4)?;
  let (b4, xover) = get(input, b3, 3)?;
  let (b5, extra1) = get(input, bits.skip(input, b4, 2)?, 1)?;
  let (b6, extra2) = get(input, b5, 1)?;
  let r = b6;
  let h = Header { ...old, amp_res: amp_res, start: start, stop: stop, xover: xover, freq_scale: 2, alter_scale: 1, noise_bands: 2 };
  if (extra1 != 0) {
    let (c1, freq_scale) = get(input, r, 2)?;
    let (c2, alter_scale) = get(input, c1, 1)?;
    let (c3, noise_bands) = get(input, c2, 2)?;
    r = c3;
    h = Header { ...h, freq_scale: freq_scale, alter_scale: alter_scale, noise_bands: noise_bands };
  }
  let reset = h.start != old.start || h.stop != old.stop || h.xover != old.xover || h.freq_scale != old.freq_scale || h.alter_scale != old.alter_scale || h.noise_bands != old.noise_bands;
  h = Header { ...h, limiter_bands: 2, limiter_gains: 2, interpol_freq: 1, smoothing: 1 };
  if (extra2 != 0) {
    let (c1, limiter_bands) = get(input, r, 2)?;
    let (c2, limiter_gains) = get(input, c1, 2)?;
    let (c3, interpol_freq) = get(input, c2, 1)?;
    let (c4, smoothing) = get(input, c3, 1)?;
    r = c4;
    h = Header { ...h, limiter_bands: limiter_bands, limiter_gains: limiter_gains, interpol_freq: interpol_freq, smoothing: smoothing };
  }
  e = Element { ...e, start: true, ready: false, reset: e.reset || reset, header: h };
  if (h.limiter_bands != old.limiter_bands && !e.reset && e.bands.low.len() > 0) {
    e = Element { ...e, bands: limiter(e.bands, h, e.kx) };
  }
  return Ok((r, e));
}

// ISO/IEC 14496-3 Table 4.65, with the time borders of 4.6.18.3.3.
// fern-lint: allow cyclomatic-complexity
function grid(input: [u8], reader: bits.Reader, own d: Data, amp_res: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let old_env = d.num_env;
  let freq_res = d.freq_res.with(0, d.freq_res[old_env]);
  let t_env_old = d.t_env[old_env];
  let t_env = d.t_env;
  let (b1, frame_class) = get(input, reader, 2)?;
  let r = b1;
  let n = 0;
  let pointer = 0;
  let amp = amp_res;
  if (frame_class == FIXFIX) {
    let (c1, exponent) = get(input, r, 2)?;
    n = 1 << exponent;
    if (n > 4) {
      return Err(audio.Header);
    }
    if (n == 1) {
      amp = 0;
    }
    let step = (16 + (n >> 1)) / n;
    t_env = t_env.with(0, 0).with(n, 16);
    for i in 0..n - 1 {
      t_env = t_env.with(i + 1, t_env[i] + step);
    }
    let (c2, res) = get(input, c1, 1)?;
    r = c2;
    for i in 1..n + 1 {
      freq_res = freq_res.with(i, res);
    }
  } else if (frame_class == 1) {
    let (c1, trail) = get(input, r, 2)?;
    let (c2, rel) = get(input, c1, 2)?;
    r = c2;
    n = rel + 1;
    t_env = t_env.with(0, 0).with(n, 16 + trail);
    for i in 0..rel {
      let (c3, step) = get(input, r, 2)?;
      r = c3;
      t_env = t_env.with(n - 1 - i, t_env[n - i] - 2 * step - 2);
    }
    let (c4, p) = get(input, r, CEIL_LOG2[n])?;
    r = c4;
    pointer = p;
    for i in 0..n {
      let (c5, res) = get(input, r, 1)?;
      r = c5;
      freq_res = freq_res.with(n - i, res);
    }
  } else if (frame_class == VARFIX) {
    let (c1, lead_border) = get(input, r, 2)?;
    let (c2, rel) = get(input, c1, 2)?;
    r = c2;
    n = rel + 1;
    t_env = t_env.with(0, lead_border).with(n, 16);
    for i in 0..rel {
      let (c3, step) = get(input, r, 2)?;
      r = c3;
      t_env = t_env.with(i + 1, t_env[i] + 2 * step + 2);
    }
    let (c4, p) = get(input, r, CEIL_LOG2[n])?;
    r = c4;
    pointer = p;
    for i in 1..n + 1 {
      let (c5, res) = get(input, r, 1)?;
      r = c5;
      freq_res = freq_res.with(i, res);
    }
  } else {
    let (c1, lead_border) = get(input, r, 2)?;
    let (c2, trail) = get(input, c1, 2)?;
    let (c3, lead) = get(input, c2, 2)?;
    let (c4, rel) = get(input, c3, 2)?;
    r = c4;
    n = lead + rel + 1;
    if (n > 5) {
      return Err(audio.Header);
    }
    t_env = t_env.with(0, lead_border).with(n, 16 + trail);
    for i in 0..lead {
      let (c5, step) = get(input, r, 2)?;
      r = c5;
      t_env = t_env.with(i + 1, t_env[i] + 2 * step + 2);
    }
    for i in 0..rel {
      let (c6, step) = get(input, r, 2)?;
      r = c6;
      t_env = t_env.with(n - 1 - i, t_env[n - i] - 2 * step - 2);
    }
    let (c7, p) = get(input, r, CEIL_LOG2[n])?;
    r = c7;
    pointer = p;
    for i in 1..n + 1 {
      let (c8, res) = get(input, r, 1)?;
      r = c8;
      freq_res = freq_res.with(i, res);
    }
  }
  if (pointer > n + 1) {
    return Err(audio.Header);
  }
  for i in 1..n + 1 {
    if (t_env[i - 1] >= t_env[i]) {
      return Err(audio.Header);
    }
  }
  let num_noise = if (n > 1) { 2 } else { 1 };
  let t_q = d.t_q.with(0, t_env[0]).with(num_noise, t_env[n]);
  if (num_noise > 1) {
    let idx = if (frame_class == FIXFIX) { n >> 1 } else if ((frame_class & 1) != 0) { n - (if (pointer - 1 > 1) { pointer - 1 } else { 1 }) } else if (pointer == 0) { 1 } else if (pointer == 1) { n - 1 } else { pointer - 1 };
    t_q = t_q.with(1, t_env[idx]);
  }
  let ea0 = if (d.ea1 != old_env) { -1 } else { 0 };
  let ea1 = if ((frame_class & 1) != 0 && pointer != 0) { n + 1 - pointer } else if (frame_class == VARFIX && pointer > 1) { pointer - 1 } else { -1 };
  return Ok((r, Data { ...d, num_env: n, num_noise: num_noise, frame_class: frame_class, amp_res: amp, freq_res: freq_res, t_env: t_env, t_q: t_q, t_env_old: t_env_old, ea0: ea0, ea1: ea1 }));
}

// The second channel of a coupled pair takes the grid of the first.
function copy_grid(own to: Data, from: Data): Data {
  let freq_res = from.freq_res.with(0, to.freq_res[to.num_env]);
  let ea0 = if (to.ea1 != to.num_env) { -1 } else { 0 };
  return Data { ...to, freq_res: freq_res, t_env_old: to.t_env[to.num_env], ea0: ea0, t_env: from.t_env, t_q: from.t_q, num_env: from.num_env, amp_res: from.amp_res, num_noise: from.num_noise, frame_class: from.frame_class, ea1: from.ea1 };
}

function dtdf(input: [u8], reader: bits.Reader, own d: Data): Result[(bits.Reader, Data), audio.AudioError] {
  let r = reader;
  let df_env = d.df_env;
  for i in 0..d.num_env {
    let (next, bit) = get(input, r, 1)?;
    r = next;
    df_env = df_env.with(i, bit);
  }
  let df_noise = d.df_noise;
  for i in 0..d.num_noise {
    let (next, bit) = get(input, r, 1)?;
    r = next;
    df_noise = df_noise.with(i, bit);
  }
  return Ok((r, Data { ...d, df_env: df_env, df_noise: df_noise }));
}

function invf(input: [u8], reader: bits.Reader, own d: Data, n_q: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let r = reader;
  let modes = ints(5, 0);
  for i in 0..5 {
    modes = modes.with(i, d.invf[i]);
  }
  let old = d.invf;
  for i in 0..n_q {
    let (next, mode) = get(input, r, 2)?;
    r = next;
    modes = modes.with(i, mode);
  }
  return Ok((r, Data { ...d, invf_old: old, invf: modes }));
}

function delta(input: [u8], reader: bits.Reader, book: i32): Result[(bits.Reader, i32), audio.AudioError] {
  let (next, symbol) = bits.lookup(input, reader, book, tables.HUFF_FAST, tables.HUFF_CHILDREN)?;
  return Ok((next, symbol - LAV[book]));
}

// ISO/IEC 14496-3 Table 4.67 and the delta decoding of 4.6.18.3.5. `second` is the second channel of a coupled pair.
// fern-lint: allow cyclomatic-complexity
function envelope(input: [u8], reader: bits.Reader, own d: Data, b: Bands, second: boolean): Result[(bits.Reader, Data), audio.AudioError] {
  let scale = if (second) { 2 } else { 1 };
  let width = if (second) { if (d.amp_res != 0) { 5 } else { 6 } } else { if (d.amp_res != 0) { 6 } else { 7 } };
  let t_book = if (second) { if (d.amp_res != 0) { T_ENV_BAL_3_0 } else { T_ENV_BAL_1_5 } } else { if (d.amp_res != 0) { T_ENV_3_0 } else { T_ENV_1_5 } };
  let f_book = t_book + 1;
  let n_high = b.high.len() - 1;
  let odd = n_high & 1;
  let q = d.env_q;
  let r = reader;
  for e in 0..d.num_env {
    let res = d.freq_res[e + 1];
    let count = if (res != 0) { n_high } else { b.low.len() - 1 };
    if (d.df_env[e] != 0) {
      for j in 0..count {
        let k = if (res == d.freq_res[e]) { j } else if (res != 0) { j + odd >> 1 } else if (j == 0) { 0 } else { 2 * j - odd };
        let (next, value) = delta(input, r, t_book)?;
        r = next;
        let level = q[e * BANDS + k] + scale * value;
        if (level < 0 || level > 127) {
          return Err(audio.Header);
        }
        q = q.with((e + 1) * BANDS + j, level);
      }
    } else {
      let (next, value) = get(input, r, width)?;
      r = next;
      q = q.with((e + 1) * BANDS, scale * value);
      for j in 1..count {
        let (step_at, step) = delta(input, r, f_book)?;
        r = step_at;
        let level = q[(e + 1) * BANDS + j - 1] + scale * step;
        if (level < 0 || level > 127) {
          return Err(audio.Header);
        }
        q = q.with((e + 1) * BANDS + j, level);
      }
    }
  }
  for j in 0..BANDS {
    q = q.with(j, q[d.num_env * BANDS + j]);
  }
  return Ok((r, Data { ...d, env_q: q }));
}

// ISO/IEC 14496-3 Table 4.68.
// fern-lint: allow cyclomatic-complexity
function noise(input: [u8], reader: bits.Reader, own d: Data, n_q: i32, second: boolean): Result[(bits.Reader, Data), audio.AudioError] {
  let scale = if (second) { 2 } else { 1 };
  let t_book = if (second) { T_NOISE_BAL_3_0 } else { T_NOISE_3_0 };
  let f_book = if (second) { F_ENV_BAL_3_0 } else { F_ENV_3_0 };
  let q = d.noise_q;
  let r = reader;
  for i in 0..d.num_noise {
    if (d.df_noise[i] != 0) {
      for j in 0..n_q {
        let (next, value) = delta(input, r, t_book)?;
        r = next;
        let level = q[i * 5 + j] + scale * value;
        if (level < 0 || level > 30) {
          return Err(audio.Header);
        }
        q = q.with((i + 1) * 5 + j, level);
      }
    } else {
      let (next, value) = get(input, r, 5)?;
      r = next;
      q = q.with((i + 1) * 5, scale * value);
      for j in 1..n_q {
        let (step_at, step) = delta(input, r, f_book)?;
        r = step_at;
        let level = q[(i + 1) * 5 + j - 1] + scale * step;
        if (level < 0 || level > 30) {
          return Err(audio.Header);
        }
        q = q.with((i + 1) * 5 + j, level);
      }
    }
  }
  for j in 0..5 {
    q = q.with(j, q[d.num_noise * 5 + j]);
  }
  return Ok((r, Data { ...d, noise_q: q }));
}

function harmonics(input: [u8], reader: bits.Reader, own d: Data, n_high: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let (b1, flag) = get(input, reader, 1)?;
  let r = b1;
  let values = d.harmonic;
  if (flag != 0) {
    for i in 0..n_high {
      let (next, bit) = get(input, r, 1)?;
      r = next;
      values = values.with(i, bit);
    }
  }
  return Ok((r, Data { ...d, harmonic_flag: flag, harmonic: values }));
}

function channel(input: [u8], reader: bits.Reader, own d: Data, b: Bands, n_q: i32): Result[(bits.Reader, Data), audio.AudioError] {
  let (b1, d1) = dtdf(input, reader, d)?;
  let (b2, d2) = invf(input, b1, d1, n_q)?;
  let (b3, d3) = envelope(input, b2, d2, b, false)?;
  return noise(input, b3, d3, n_q, false);
}

// ISO/IEC 14496-3 Table 4.64 for a single channel element and Table 4.65 for a pair.
// fern-lint: allow cyclomatic-complexity
function payload(input: [u8], reader: bits.Reader, own e: Element): Result[(bits.Reader, Element), audio.AudioError] {
  let b = e.bands;
  let n_q = b.noise.len() - 1;
  let n_high = b.high.len() - 1;
  let amp_res = e.header.amp_res;
  let (b1, extra) = get(input, reader, 1)?;
  let r = if (extra != 0) { bits.skip(input, b1, if (e.kind == 1) { 8 } else { 4 })? } else { b1 };
  let all = e.data;
  let d0 = all[0];
  if (e.kind != 1) {
    let (c1, g0) = grid(input, r, d0, amp_res)?;
    let (c2, f0) = channel(input, c1, g0, b, n_q)?;
    let (c3, h0) = harmonics(input, c2, f0, n_high)?;
    return Ok((c3, Element { ...e, coupling: false, data: [h0] }));
  }
  let d1 = all[1];
  let (c1, coupling) = get(input, r, 1)?;
  r = c1;
  if (coupling != 0) {
    let (c2, g0) = grid(input, r, d0, amp_res)?;
    let g1 = copy_grid(d1, g0);
    let (c3, t0) = dtdf(input, c2, g0)?;
    let (c4, t1) = dtdf(input, c3, g1)?;
    let (c5, i0) = invf(input, c4, t0, n_q)?;
    let i1 = Data { ...t1, invf_old: t1.invf, invf: i0.invf };
    let (c6, v0) = envelope(input, c5, i0, b, false)?;
    let (c7, n0) = noise(input, c6, v0, n_q, false)?;
    let (c8, v1) = envelope(input, c7, i1, b, true)?;
    let (c9, n1) = noise(input, c8, v1, n_q, true)?;
    d0 = n0;
    d1 = n1;
    r = c9;
  } else {
    let (c2, g0) = grid(input, r, d0, amp_res)?;
    let (c3, g1) = grid(input, c2, d1, amp_res)?;
    let (c4, t0) = dtdf(input, c3, g0)?;
    let (c5, t1) = dtdf(input, c4, g1)?;
    let (c6, i0) = invf(input, c5, t0, n_q)?;
    let (c7, i1) = invf(input, c6, t1, n_q)?;
    let (c8, v0) = envelope(input, c7, i0, b, false)?;
    let (c9, v1) = envelope(input, c8, i1, b, false)?;
    let (c10, n0) = noise(input, c9, v0, n_q, false)?;
    let (c11, n1) = noise(input, c10, v1, n_q, false)?;
    d0 = n0;
    d1 = n1;
    r = c11;
  }
  let (h1, s0) = harmonics(input, r, d0, n_high)?;
  let (h2, s1) = harmonics(input, h1, d1, n_high)?;
  return Ok((h2, Element { ...e, coupling: coupling != 0, data: [s0, s1] }));
}

// The extended data after the channel data. Returns true for a parametric stereo extension.
function extended(input: [u8], reader: bits.Reader): Result[(bits.Reader, boolean), audio.AudioError] {
  let (b1, present) = get(input, reader, 1)?;
  if (present == 0) {
    return Ok((b1, false));
  }
  let (b2, size) = get(input, b1, 4)?;
  let r = b2;
  let count = size;
  if (size == 15) {
    let (b3, escape) = get(input, r, 8)?;
    r = b3;
    count += escape;
  }
  let left = count * 8;
  let ps = false;
  while (left > 7) {
    let (next, id) = get(input, r, 2)?;
    left -= 2;
    ps = ps || id == 2;
    r = bits.skip(input, next, left)?;
    left = 0;
  }
  return Ok((r, ps));
}

// Dequantise the envelope and noise scale factors, ISO/IEC 14496-3 4.6.18.3.5.
// fern-lint: allow cyclomatic-complexity
function dequant(own e: Element): Element {
  let n = [e.bands.low.len() - 1, e.bands.high.len() - 1];
  let n_q = e.bands.noise.len() - 1;
  if (e.kind == 1 && e.coupling) {
    let d0 = e.data[0];
    let d1 = e.data[1];
    let pan = if (d0.amp_res != 0) { 12 } else { 24 };
    let env0 = d0.env;
    let env1 = d1.env;
    for row in 1..d0.num_env + 1 {
      for k in 0..n[d0.freq_res[row]] {
        let q0 = d0.env_q[row * BANDS + k];
        let q1 = pan - d1.env_q[row * BANDS + k];
        let t1 = if (d0.amp_res != 0) { pow2(q0 + 7) as f32 } else { (pow2((q0 >> 1) + 7) * (if ((q0 & 1) != 0) { SQRT2 } else { 1.0 })) as f32 };
        let t2 = if (d0.amp_res != 0) { pow2(q1) as f32 } else { (pow2(q1 >> 1) * (if ((q1 & 1) != 0) { SQRT2 } else { 1.0 })) as f32 };
        if (t1 > 100000000000000000000.0f32) {
          t1 = 1.0f32;
        }
        let fac = t1 / (1.0f32 + t2);
        env0 = env0.with(row * BANDS + k, fac);
        env1 = env1.with(row * BANDS + k, fac * t2);
      }
    }
    let noise0 = d0.noise;
    let noise1 = d1.noise;
    for row in 1..d0.num_noise + 1 {
      for k in 0..n_q {
        let t1 = pow2(6 - d0.noise_q[row * 5 + k] + 1) as f32;
        let t2 = pow2(12 - d1.noise_q[row * 5 + k]) as f32;
        let fac = t1 / (1.0f32 + t2);
        noise0 = noise0.with(row * 5 + k, fac);
        noise1 = noise1.with(row * 5 + k, fac * t2);
      }
    }
    return Element { ...e, data: [Data { ...d0, env: env0, noise: noise0 }, Data { ...d1, env: env1, noise: noise1 }] };
  }
  let all: Data[] = [];
  for d in e.data {
    let env = d.env;
    for row in 1..d.num_env + 1 {
      for k in 0..n[d.freq_res[row]] {
        let q = d.env_q[row * BANDS + k];
        let value = if (d.amp_res != 0) { pow2(q + 6) as f32 } else { (pow2((q >> 1) + 6) * (if ((q & 1) != 0) { SQRT2 } else { 1.0 })) as f32 };
        env = env.with(row * BANDS + k, if (value > 100000000000000000000.0f32) { 1.0f32 } else { value });
      }
    }
    let levels = d.noise;
    for row in 1..d.num_noise + 1 {
      for k in 0..n_q {
        levels = levels.with(row * 5 + k, pow2(6 - d.noise_q[row * 5 + k]) as f32);
      }
    }
    all = all.append(Data { ...d, env: env, noise: levels });
  }
  return Element { ...e, data: all };
}

function parse(input: [u8], reader: bits.Reader, crc: boolean, start: Element): Result[(bits.Reader, Element, boolean), audio.AudioError] {
  let e = Element { ...start, reset: false };
  let r = if (crc) { bits.skip(input, reader, 10)? } else { reader };
  let (b1, has_header) = get(input, r, 1)?;
  r = b1;
  if (has_header != 0) {
    let (b2, next) = header(input, r, e)?;
    r = b2;
    e = next;
  }
  if (e.reset) {
    e = reset_tables(e);
  }
  return channel_data(input, r, e);
}

// The channel data after the header. An LFE element has no SBR.
function channel_data(input: [u8], reader: bits.Reader, own e: Element): Result[(bits.Reader, Element, boolean), audio.AudioError] {
  if (!e.start) {
    return Ok((reader, e, false));
  }
  if (e.kind == 3) {
    return Ok((reader, turnoff(e), false));
  }
  let (b1, read) = payload(input, reader, e)?;
  let (b2, ps) = extended(input, b1)?;
  return Ok((b2, dequant(Element { ...read, ready: true }), ps));
}

// Read an SBR extension payload of `count` bytes. `reader` is at its four-bit extension type.
// SBR data that is invalid, or that reads past the payload, turns SBR off.
pub function read(input: [u8], reader: bits.Reader, count: i32, crc: boolean, own e: Element): Result[Element, audio.AudioError] {
  e = Element { ...e, reset: false, kx_old: e.kx, m_old: e.m, pushed: true };
  return match (parse(input, bits.skip(input, reader, 4)?, crc, e)) {
    Ok(found) => {
      let (end, next, ps) = found;
      let used = (end.at - reader.at) * 8 + end.bit - reader.bit;
      if (ps) { Err(audio.Unsupported) } else if (used > count * 8) { Ok(turnoff(next)) } else { Ok(next) }
    },
    Err(_) => Ok(turnoff(e)),
  };
}

// The 32-subband analysis bank, ISO/IEC 14496-3 4.6.18.4.1. `x` keeps the last 288 samples, scaled to 16-bit levels.
// fern-lint: allow cyclomatic-complexity
function analysis(own x: f32[], own w: f32[], own u: f32[], input: [f32], at: i32, stride: i32, buffer: i32): (f32[], f32[], f32[]) {
  for i in 0..288 {
    x = x.with(i, x[1024 + i]);
  }
  for i in 0..1024 {
    x = x.with(288 + i, input[at + i * stride] * 32768.0f32);
  }
  for slot in 0..32 {
    let base = 32 * slot + 319;
    for n in 0..64 {
      let sum = 0.0f32;
      for j in 0..5 {
        let index = n + 64 * j;
        sum += x[base - index] * tables.QMF_WINDOW[2 * index];
      }
      u = u.with(n, sum * 2.0f32);
    }
    for k in 0..32 {
      let re = 0.0f32;
      let im = 0.0f32;
      for n in 0..64 {
        let root = ((2 * k + 1) * (4 * n - 1) % 512 + 512) % 512;
        re += u[n] * tables.ROOTS[2 * root];
        im += u[n] * tables.ROOTS[2 * root + 1];
      }
      let at_w = ((buffer * 32 + slot) * 32 + k) * 2;
      w = w.with(at_w, re).with(at_w + 1, im);
    }
  }
  return (x, w, u);
}

// The low band: 32 slots of this frame after 8 slots of the previous frame. Each slot is at index `slot * 2` of a 40-slot row.
function low_band(own low: f32[], w: [f32], ypos: i32, kx: i32, kx_old: i32): f32[] {
  for i in 0..low.len() {
    low = low.with(i, 0.0f32);
  }
  for k in 0..kx {
    for i in 8..40 {
      let from = ((ypos * 32 + i - 8) * 32 + k) * 2;
      low = low.with((k * 40 + i) * 2, w[from]).with((k * 40 + i) * 2 + 1, w[from + 1]);
    }
  }
  for k in 0..kx_old {
    for i in 0..8 {
      let from = (((1 - ypos) * 32 + i + 24) * 32 + k) * 2;
      low = low.with((k * 40 + i) * 2, w[from]).with((k * 40 + i) * 2 + 1, w[from + 1]);
    }
  }
  return low;
}

// The prediction coefficients of each low subband, ISO/IEC 14496-3 4.6.18.6.2.
// fern-lint: allow cyclomatic-complexity
function inverse(low: [f32], own a0: f32[], own a1: f32[], k0: i32): (f32[], f32[]) {
  for k in 0..k0 {
    let o = k * 80;
    let r2 = low[o] * low[o + 4] + low[o + 1] * low[o + 5];
    let i2 = low[o] * low[o + 5] - low[o + 1] * low[o + 4];
    let r1 = 0.0f32;
    let i1 = 0.0f32;
    let r0 = 0.0f32;
    for i in 1..38 {
      let p = o + 2 * i;
      r0 += low[p] * low[p] + low[p + 1] * low[p + 1];
      r1 += low[p] * low[p + 2] + low[p + 1] * low[p + 3];
      i1 += low[p] * low[p + 3] - low[p + 1] * low[p + 2];
      r2 += low[p] * low[p + 4] + low[p + 1] * low[p + 5];
      i2 += low[p] * low[p + 5] - low[p + 1] * low[p + 4];
    }
    let p38 = o + 76;
    let phi_0_1_re = r2;
    let phi_0_1_im = i2;
    let phi_2_1_re = r0 + low[o] * low[o] + low[o + 1] * low[o + 1];
    let phi_1_0_re = r0 + low[p38] * low[p38] + low[p38 + 1] * low[p38 + 1];
    let phi_1_1_re = r1 + low[o] * low[o + 2] + low[o + 1] * low[o + 3];
    let phi_1_1_im = i1 + low[o] * low[o + 3] - low[o + 1] * low[o + 2];
    let phi_0_0_re = r1 + low[p38] * low[p38 + 2] + low[p38 + 1] * low[p38 + 3];
    let phi_0_0_im = i1 + low[p38] * low[p38 + 3] - low[p38 + 1] * low[p38 + 2];
    let dk = phi_2_1_re * phi_1_0_re - (phi_1_1_re * phi_1_1_re + phi_1_1_im * phi_1_1_im) / 1.000001f32;
    let a1r = 0.0f32;
    let a1i = 0.0f32;
    if (dk != 0.0f32) {
      a1r = (phi_0_0_re * phi_1_1_re - phi_0_0_im * phi_1_1_im - phi_0_1_re * phi_1_0_re) / dk;
      a1i = (phi_0_0_re * phi_1_1_im + phi_0_0_im * phi_1_1_re - phi_0_1_im * phi_1_0_re) / dk;
    }
    let a0r = 0.0f32;
    let a0i = 0.0f32;
    if (phi_1_0_re != 0.0f32) {
      a0r = -(phi_0_0_re + a1r * phi_1_1_re + a1i * phi_1_1_im) / phi_1_0_re;
      a0i = -(phi_0_0_im + a1i * phi_1_1_re - a1r * phi_1_1_im) / phi_1_0_re;
    }
    if (a1r * a1r + a1i * a1i >= 16.0f32 || a0r * a0r + a0i * a0i >= 16.0f32) {
      a1r = 0.0f32;
      a1i = 0.0f32;
      a0r = 0.0f32;
      a0i = 0.0f32;
    }
    a0 = a0.with(2 * k, a0r).with(2 * k + 1, a0i);
    a1 = a1.with(2 * k, a1r).with(2 * k + 1, a1i);
  }
  return (a0, a1);
}

// The chirp factor of each noise band, ISO/IEC 14496-3 4.6.18.6.2.
function chirp(own bw: f32[], d: Data, n_q: i32): f32[] {
  for i in 0..n_q {
    let target = if (d.invf[i] + d.invf_old[i] == 1) { 0.6f32 } else { CHIRP[d.invf[i]] };
    let value = if (target < bw[i]) { 0.75f32 * target + 0.25f32 * bw[i] } else { 0.90625f32 * target + 0.09375f32 * bw[i] };
    bw = bw.with(i, if (value < 0.015625f32) { 0.0f32 } else { value });
  }
  return bw;
}

// The high band from the patches of the low band, ISO/IEC 14496-3 4.6.18.6.3.
// fern-lint: allow cyclomatic-complexity
function high_band(own high: f32[], low: [f32], a0: [f32], a1: [f32], bw: [f32], b: Bands, d: Data, kx: i32, m: i32): Result[f32[], audio.AudioError] {
  let k = kx;
  let g = 0;
  let n_q = b.noise.len() - 1;
  let start = 2 * d.t_env[0] + 2;
  let end = 2 * d.t_env[d.num_env] + 2;
  for j in 0..b.count.len() {
    for x in 0..b.count[j] {
      let p = b.source[j] + x;
      while (g <= n_q && k >= b.noise[g]) {
        g += 1;
      }
      g -= 1;
      if (g < 0) {
        return Err(audio.Header);
      }
      let f = bw[g];
      let c0 = a1[2 * p] * f * f;
      let c1 = a1[2 * p + 1] * f * f;
      let c2 = a0[2 * p] * f;
      let c3 = a0[2 * p + 1] * f;
      for i in start..end {
        let l2 = (p * 40 + i - 2) * 2;
        let l1 = l2 + 2;
        let l0 = l2 + 4;
        let re = low[l2] * c0 - low[l2 + 1] * c1 + low[l1] * c2 - low[l1 + 1] * c3 + low[l0];
        let im = low[l2 + 1] * c0 + low[l2] * c1 + low[l1 + 1] * c2 + low[l1] * c3 + low[l0 + 1];
        high = high.with((k * 40 + i) * 2, re).with((k * 40 + i) * 2 + 1, im);
      }
      k += 1;
    }
  }
  while (k < kx + m) {
    for i in 0..80 {
      high = high.with(k * 80 + i, 0.0f32);
    }
    k += 1;
  }
  return Ok(high);
}

// Map the envelope, noise and sinusoid data to the QMF subbands of the high band, ISO/IEC 14496-3 4.6.18.7.2.
// fern-lint: allow cyclomatic-complexity
function mapping(own d: Data, own orig: f32[], own qmap: f32[], own smap: i32[], b: Bands, kx: i32): (Data, f32[], f32[], i32[]) {
  let sines = d.sines;
  for i in BANDS..8 * BANDS {
    sines = sines.with(i, 0);
  }
  let n_high = b.high.len() - 1;
  for e in 0..d.num_env {
    let res = d.freq_res[e + 1];
    let table = if (res != 0) { b.high } else { b.low };
    for i in 0..table.len() - 1 {
      for at in table[i]..table[i + 1] {
        orig = orig.with(e * BANDS + at - kx, d.env[(e + 1) * BANDS + i]);
      }
    }
    let row = if (d.num_noise > 1 && d.t_env[e] >= d.t_q[1]) { 2 } else { 1 };
    for i in 0..b.noise.len() - 1 {
      for at in b.noise[i]..b.noise[i + 1] {
        qmap = qmap.with(e * BANDS + at - kx, d.noise[row * 5 + i]);
      }
    }
    if (d.harmonic_flag != 0) {
      for i in 0..n_high {
        let middle = b.high[i] + b.high[i + 1] >> 1;
        let kept = e >= d.ea1 || sines[middle - kx] == 1;
        sines = sines.with((e + 1) * BANDS + middle - kx, if (kept) { d.harmonic[i] } else { 0 });
      }
    }
    for i in 0..table.len() - 1 {
      let present = 0;
      for at in table[i]..table[i + 1] {
        if (sines[(e + 1) * BANDS + at - kx] != 0) {
          present = 1;
        }
      }
      for at in table[i]..table[i + 1] {
        smap = smap.with(e * BANDS + at - kx, present);
      }
    }
  }
  for i in 0..BANDS {
    sines = sines.with(i, sines[d.num_env * BANDS + i]);
  }
  return (Data { ...d, sines: sines }, orig, qmap, smap);
}

// The energy of the high band in each envelope, ISO/IEC 14496-3 4.6.18.7.3.
// fern-lint: allow cyclomatic-complexity
function estimate(own curr: f32[], high: [f32], d: Data, b: Bands, h: Header, kx: i32, m: i32): f32[] {
  for e in 0..d.num_env {
    let lower = 2 * d.t_env[e] + 2;
    let upper = 2 * d.t_env[e + 1] + 2;
    if (h.interpol_freq != 0) {
      let recip = 0.5f32 / ((d.t_env[e + 1] - d.t_env[e]) as f32);
      for at in 0..m {
        curr = curr.with(e * BANDS + at, square(high, at + kx, lower, upper) * recip);
      }
    } else {
      let table = if (d.freq_res[e + 1] != 0) { b.high } else { b.low };
      for p in 0..table.len() - 1 {
        let sum = 0.0f32;
        let den = 2 * (d.t_env[e + 1] - d.t_env[e]) * (table[p + 1] - table[p]);
        for k in table[p]..table[p + 1] {
          sum += square(high, k, lower, upper);
        }
        sum /= den as f32;
        for k in table[p]..table[p + 1] {
          curr = curr.with(e * BANDS + k - kx, sum);
        }
      }
    }
  }
  return curr;
}

// The sum of squares of a subband over slots `lower` to `upper`, in the order of the reference.
function square(high: [f32], k: i32, lower: i32, upper: i32): f32 {
  let re = 0.0f32;
  let im = 0.0f32;
  let i = lower;
  while (i < upper) {
    let p = (k * 40 + i) * 2;
    re += high[p] * high[p];
    im += high[p + 1] * high[p + 1];
    re += high[p + 2] * high[p + 2];
    im += high[p + 3] * high[p + 3];
    i += 2;
  }
  return re + im;
}

// The gains, noise levels and sinusoid levels with the limiter, ISO/IEC 14496-3 4.6.18.7.5.
// fern-lint: allow cyclomatic-complexity
function gains(own gain: f32[], own qm: f32[], own sm: f32[], orig: [f32], curr: [f32], qmap: [f32], smap: [i32], d: Data, b: Bands, h: Header, kx: i32): (f32[], f32[], f32[]) {
  for e in 0..d.num_env {
    let transient = e == d.ea1 || e == d.ea0;
    let delta = if (transient) { 0.0f32 } else { 1.0f32 };
    for k in 0..b.lim.len() - 1 {
      let lower = e * BANDS + b.lim[k] - kx;
      let upper = e * BANDS + b.lim[k + 1] - kx;
      for at in lower..upper {
        let temp = orig[at] / (1.0f32 + qmap[at]);
        qm = qm.with(at, (temp * qmap[at]).sqrt());
        sm = sm.with(at, (temp * (d.sines[(e + 1) * BANDS + at - e * BANDS] as f32)).sqrt());
        let value = if (smap[at] == 0) { (orig[at] / ((1.0f32 + curr[at]) * (1.0f32 + qmap[at] * delta))).sqrt() } else { (orig[at] * qmap[at] / ((1.0f32 + curr[at]) * (1.0f32 + qmap[at]))).sqrt() };
        gain = gain.with(at, value + FLT_MIN);
      }
      let sum0 = 0.0f32;
      let sum1 = 0.0f32;
      for at in lower..upper {
        sum0 += orig[at];
        sum1 += curr[at];
      }
      let most = LIMITER_GAIN[h.limiter_gains] * ((FLT_EPSILON + sum0) / (FLT_EPSILON + sum1)).sqrt();
      if (most > 100000.0f32) {
        most = 100000.0f32;
      }
      for at in lower..upper {
        let q_most = qm[at] * most / gain[at];
        if (q_most < qm[at]) {
          qm = qm.with(at, q_most);
        }
        if (most < gain[at]) {
          gain = gain.with(at, most);
        }
      }
      sum0 = 0.0f32;
      sum1 = 0.0f32;
      for at in lower..upper {
        sum0 += orig[at];
        let noisy = if (!transient && sm[at] == 0.0f32) { 1.0f32 } else { 0.0f32 };
        sum1 += curr[at] * gain[at] * gain[at] + sm[at] * sm[at] + noisy * qm[at] * qm[at];
      }
      let boost = ((FLT_EPSILON + sum0) / (FLT_EPSILON + sum1)).sqrt();
      if (boost > 1.584893192f32) {
        boost = 1.584893192f32;
      }
      for at in lower..upper {
        gain = gain.with(at, gain[at] * boost);
        qm = qm.with(at, qm[at] * boost);
        sm = sm.with(at, sm[at] * boost);
      }
    }
  }
  return (gain, qm, sm);
}

function copy_row(own to: f32[], to_at: i32, from: [f32], from_at: i32, count: i32): f32[] {
  for i in 0..count {
    to = to.with(to_at + i, from[from_at + i]);
  }
  return to;
}

function move_row(own values: f32[], to_at: i32, from_at: i32): f32[] {
  for i in 0..BANDS {
    values = values.with(to_at + i, values[from_at + i]);
  }
  return values;
}

// Apply the gains, the noise and the sinusoids to the high band, ISO/IEC 14496-3 4.6.18.7.6. The result goes to `y` at `buffer`.
// fern-lint: allow cyclomatic-complexity
function assemble(own k: Bank, high: [f32], gain: [f32], qm: [f32], sm: [f32], d: Data, h: Header, reset: boolean, kx: i32, m: i32): Bank {
  let Bank { x, w, y, v, g_temp, q_temp, ypos, bw, index_noise, index_sine } = k;
  let smooth = if (h.smoothing != 0) { 0 } else { 4 };
  if (reset) {
    for i in 0..smooth {
      g_temp = copy_row(g_temp, (i + 2 * d.t_env[0]) * BANDS, gain, 0, m);
      q_temp = copy_row(q_temp, (i + 2 * d.t_env[0]) * BANDS, qm, 0, m);
    }
  } else if (smooth != 0) {
    for i in 0..4 {
      g_temp = move_row(g_temp, (i + 2 * d.t_env[0]) * BANDS, (i + 2 * d.t_env_old) * BANDS);
      q_temp = move_row(q_temp, (i + 2 * d.t_env[0]) * BANDS, (i + 2 * d.t_env_old) * BANDS);
    }
  }
  for e in 0..d.num_env {
    for i in 2 * d.t_env[e]..2 * d.t_env[e + 1] {
      g_temp = copy_row(g_temp, (smooth + i) * BANDS, gain, e * BANDS, m);
      q_temp = copy_row(q_temp, (smooth + i) * BANDS, qm, e * BANDS, m);
    }
  }
  let g_filt = zeros(BANDS);
  let q_filt = zeros(BANDS);
  let base = ypos * 38;
  for e in 0..d.num_env {
    let transient = e == d.ea0 || e == d.ea1;
    for i in 2 * d.t_env[e]..2 * d.t_env[e + 1] {
      for at in 0..m {
        if (smooth != 0 && !transient) {
          let gs = 0.0f32;
          let qs = 0.0f32;
          for j in 0..smooth + 1 {
            gs += g_temp[(i + smooth - j) * BANDS + at] * SMOOTH[j];
            qs += q_temp[(i + smooth - j) * BANDS + at] * SMOOTH[j];
          }
          g_filt = g_filt.with(at, gs);
          q_filt = q_filt.with(at, qs);
        } else {
          g_filt = g_filt.with(at, g_temp[(i + smooth) * BANDS + at]);
          q_filt = q_filt.with(at, q_temp[i * BANDS + at]);
        }
      }
      for at in 0..m {
        let from = ((kx + at) * 40 + i + 2) * 2;
        let to = ((base + i) * 64 + kx + at) * 2;
        y = y.with(to, high[from] * g_filt[at]).with(to + 1, high[from + 1] * g_filt[at]);
      }
      if (!transient) {
        let phase = if ((kx & 1) != 0) { -1.0f32 } else { 1.0f32 };
        let s0 = if (index_sine == 0) { 1.0f32 } else if (index_sine == 2) { -1.0f32 } else { 0.0f32 };
        let s1 = if (index_sine == 1) { phase } else if (index_sine == 3) { -phase } else { 0.0f32 };
        let noise = index_noise;
        for at in 0..m {
          let to = ((base + i) * 64 + kx + at) * 2;
          noise = noise + 1 & 511;
          let level = sm[e * BANDS + at];
          if (level != 0.0f32) {
            y = y.with(to, y[to] + level * s0).with(to + 1, y[to + 1] + level * s1);
          } else {
            y = y.with(to, y[to] + q_filt[at] * tables.NOISE[2 * noise]).with(to + 1, y[to + 1] + q_filt[at] * tables.NOISE[2 * noise + 1]);
          }
          s1 = -s1;
        }
      } else {
        let part = index_sine & 1;
        let a = 1 - (index_sine + (kx & 1) & 2);
        let b = if (part != 0) { -a } else { a };
        for at in 0..m {
          let to = ((base + i) * 64 + kx + at) * 2 + part;
          let sign = if ((at & 1) == 0) { a } else { b };
          y = y.with(to, y[to] + sm[e * BANDS + at] * (sign as f32));
        }
      }
      index_noise = index_noise + m & 511;
      index_sine = index_sine + 1 & 3;
    }
  }
  return Bank { x: x, w: w, y: y, v: v, g_temp: g_temp, q_temp: q_temp, ypos: ypos, bw: bw, index_noise: index_noise, index_sine: index_sine };
}

// The synthesis input: the low band, and the adjusted high band of this frame and the end of the previous frame, ISO/IEC 14496-3 4.6.18.8.
// fern-lint: allow cyclomatic-complexity
function assemble_x(own syn: f32[], low: [f32], y: [f32], ypos: i32, kx: i32, m: i32, kx_old: i32, m_old: i32, t_env_old: i32): f32[] {
  for i in 0..syn.len() {
    syn = syn.with(i, 0.0f32);
  }
  let split = if (2 * t_env_old - 32 > 0) { 2 * t_env_old - 32 } else { 0 };
  let previous = (1 - ypos) * 38;
  let current = ypos * 38;
  for i in 0..32 {
    let old = i < split;
    let low_k = if (old) { kx_old } else { kx };
    for k in 0..low_k {
      let from = (k * 40 + i + 2) * 2;
      syn = syn.with((i * 64 + k) * 2, low[from]).with((i * 64 + k) * 2 + 1, low[from + 1]);
    }
    let top = if (old) { kx_old + m_old } else { kx + m };
    for k in low_k..top {
      let from = if (old) { ((previous + i + 32) * 64 + k) * 2 } else { ((current + i) * 64 + k) * 2 };
      syn = syn.with((i * 64 + k) * 2, y[from]).with((i * 64 + k) * 2 + 1, y[from + 1]);
    }
  }
  return syn;
}

// The 64-subband synthesis bank, ISO/IEC 14496-3 4.6.18.4.2. The output returns to the scale of the core.
// fern-lint: allow cyclomatic-complexity
function synthesis(own v: f32[], syn: [f32], bands: i32, own out: f32[], at: i32, stride: i32): Result[(f32[], f32[]), audio.AudioError] {
  let scale = 1.0f32 / 2097152.0f32;
  for slot in 0..32 {
    for i in 0..1152 {
      v = v.with(1279 - i, v[1151 - i]);
    }
    for n in 0..128 {
      let sum = 0.0f32;
      for k in 0..bands {
        let root = ((2 * k + 1) * (2 * n - 255) % 512 + 512) % 512;
        let p = (slot * 64 + k) * 2;
        sum += syn[p] * tables.ROOTS[2 * root] - syn[p + 1] * tables.ROOTS[2 * root + 1];
      }
      v = v.with(n, sum * scale);
    }
    for n in 0..64 {
      let sum = 0.0f32;
      for i in 0..5 {
        sum += v[256 * i + n] * tables.QMF_WINDOW[128 * i + n] + v[256 * i + 192 + n] * tables.QMF_WINDOW[128 * i + 64 + n];
      }
      if (!sum.is_finite()) {
        return Err(audio.Sample);
      }
      out = out.with(at + (slot * 64 + n) * stride, sum);
    }
  }
  return Ok((v, out));
}

// Apply the frame state once for each frame, before the first channel of the element.
function frame(own e: Element): Element {
  if (e.start && !e.ready) {
    e = turnoff(e);
  }
  if (!e.pushed) {
    e = Element { ...e, kx_old: e.kx, m_old: e.m };
  }
  return Element { ...e, pushed: false, ready: false };
}

// Replicate the high band of channel `side` and write its 2048 samples to `out` from `out_at`, one in each `stride`.
// `input` holds the 1024 core samples of the channel from `at`, one in each `stride`.
// fern-lint: allow cyclomatic-complexity
pub function apply(own e: Element, side: i32, input: [f32], at: i32, own out: f32[], out_at: i32, stride: i32): Result[(Element, f32[]), audio.AudioError] {
  if (side == 0) {
    e = frame(e);
  }
  let Element { kind, rate, start, ready, reset, pushed, coupling, header, bands, kx, m, kx_old, m_old, data, banks, scratch } = e;
  let d = data[side];
  let Bank { x, w, y, v, g_temp, q_temp, ypos, bw, index_noise, index_sine } = banks[side];
  let Scratch { low, high, a0, a1, syn, u, curr, orig, qmap, smap, gain, qm, sm } = scratch;
  let (x1, w1, u1) = analysis(x, w, u, input, at, stride, ypos);
  let low1 = low_band(low, w1, ypos, kx, kx_old);
  let next = Bank { x: x1, w: w1, y: y, v: v, g_temp: g_temp, q_temp: q_temp, ypos: 1 - ypos, bw: bw, index_noise: index_noise, index_sine: index_sine };
  if (start) {
    let (b0, b1) = inverse(low1, a0, a1, bands.k0);
    a0 = b0;
    a1 = b1;
    let bw1 = chirp(next.bw, d, bands.noise.len() - 1);
    high = high_band(high, low1, a0, a1, bw1, bands, d, kx, m)?;
    let (d1, orig1, qmap1, smap1) = mapping(d, orig, qmap, smap, bands, kx);
    d = d1;
    orig = orig1;
    qmap = qmap1;
    smap = smap1;
    curr = estimate(curr, high, d, bands, header, kx, m);
    let (g1, q1, s1) = gains(gain, qm, sm, orig, curr, qmap, smap, d, bands, header, kx);
    gain = g1;
    qm = q1;
    sm = s1;
    next = assemble(Bank { ...next, bw: bw1 }, high, gain, qm, sm, d, header, reset, kx, m);
  }
  let syn1 = assemble_x(syn, low1, next.y, next.ypos, kx, m, kx_old, m_old, d.t_env_old);
  let top = if (kx + m > kx_old + m_old) { kx + m } else { kx_old + m_old };
  let (v1, written) = synthesis(next.v, syn1, if (top > 32) { top } else { 32 }, out, out_at, stride)?;
  let banks1 = banks.with(side, Bank { ...next, v: v1 });
  let data1 = data.with(side, d);
  let scratch1 = Scratch { low: low1, high: high, a0: a0, a1: a1, syn: syn1, u: u1, curr: curr, orig: orig, qmap: qmap, smap: smap, gain: gain, qm: qm, sm: sm };
  return Ok((Element { kind: kind, rate: rate, start: start, ready: ready, reset: reset, pushed: pushed, coupling: coupling, header: header, bands: bands, kx: kx, m: m, kx_old: kx_old, m_old: m_old, data: data1, banks: banks1, scratch: scratch1 }, written));
}
```
