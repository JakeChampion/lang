# Native MP3 encoding

This module encodes normalized `f32` PCM as MPEG Layer III frames at a constant bitrate, with one or two channels.
At 32000, 44100 and 48000 Hz it writes MPEG-1 frames of 1152 samples, at the 14 MPEG-1 bitrates from 32 to 320 kbit/s.
At 16000, 22050 and 24000 Hz it writes MPEG-2 frames of 576 samples, at the 14 MPEG-2 bitrates from 8 to 160 kbit/s.
At 8000, 11025 and 12000 Hz it writes MPEG-2.5 frames, with the frame layout and the bitrates of MPEG-2.
Each stereo frame uses mid-side stereo when it halves the product of the channel energies, and left and right otherwise.
The encoder does not use intensity stereo.

The analysis filterbank uses the ISO 11172-3 window, and each granule uses the long-block MDCT.
The encoder does not use short blocks, scalefactors, or a psychoacoustic model.
Thus the quantization noise has the same shape as the spectrum, and a transient can spread before its attack.
The encoder uses the bit reservoir. The main data of a frame starts in the bytes that earlier frames did not use.
A frame can use its own bytes and up to 511 bytes before them, or 255 bytes in MPEG-2 and MPEG-2.5. The granules of one frame share these bits.
In each granule, the channel with less energy is coded first, and the other channel gets the bits that it does not use.

Quantization selects the smallest global gain whose Huffman code fits the bits of its granule.
`std/audio/mp3/codes` selects the Huffman tables and the region split for each granule.

`encode` writes an Info frame before the audio frames. Its LAME tag gives the encoder delay and the final padding.
Thus `std/audio/mp3.decode` and FFmpeg give each input sample and no other sample.
The tag also holds the frame count, the byte count, and the CRC-16 of the audio frames.
`std/audio/mp3.decode_raw` decodes the Info frame as silence. The input then starts after `DELAY` samples and the samples of one frame.
The encoder does not write an ID3 tag.

`encoder` creates bounded state. `push` appends each complete frame to the caller's output buffer.
It keeps less than one frame of PCM. It keeps a coded frame until the main data of the next frames fills its bytes.
Thus it keeps less than one frame of main data, and the headers of the frames whose bytes are not full. `finish` codes the remaining PCM and enough silence to flush the delay.
After `finish`, `tag` gives the Info frame. The caller writes it before the first frame that `push` gave.
`encode` codes a complete input through the same state.

Each sample must be finite and between -1 and 1. Interleaved input must hold whole frames.
The total encoded size uses `pcm.Limits.max_input_bytes`.

The encoder does not claim competitive quality or speed.

```fern
<<*>>=
// Encode MPEG-1, MPEG-2 and MPEG-2.5 Layer III frames from normalized PCM.

import "std/audio/pcm";
import "std/audio/mp3/codes";
import "std/audio/mp3/tables";
import "std/audio/mp3/window";
import "std/f32";
import "std/f64";
import "std/string";

// The first input sample is sample DELAY of the raw decoded output.
pub const DELAY: i32 = 1057;

const BITRATES: i32[] = [0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320];

// The bitrates of MPEG-2 and MPEG-2.5 Layer III, at the rates below 32000 Hz.
const LSF_BITRATES: i32[] = [0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160];

const ALIAS: f64[] = [-0.6, -0.535, -0.33, -0.185, -0.095, -0.041, -0.0142, -0.0037];

pub struct Options { bitrate: i32 }

struct Transform { analysis: f32[], matrix: f32[], mdct: f32[], cs: f32[], ca: f32[], codes: codes.Codes, bounds: i32[] }

// `heads` holds the header and the side information of each coded frame that is not written, and `slots` the size of its main data bytes.
// `main` holds the main data from the first byte of the first of these frames.
// `lsf` is true for an MPEG-2 or MPEG-2.5 stream. Its frames hold one granule of each channel.
pub opaque struct Encoder { sample_rate: i32, channels: i32, lsf: boolean, bitrate_index: i32, rate_index: i32, transform: Transform, history: f32[], offset: i32, previous: f32[], pending: f32[], remainder: i32, consumed: i64, coded: i64, audio_bytes: i64, crc: i32, heads: u8[][], slots: i32[], main: u8[] }

pub function default_options(): Options {
  return Options { bitrate: 128 };
}

function bitrate_index(table: [i32], bitrate: i32): i32 {
  for i in 1..15 {
    if (table[i] == bitrate) {
      return i;
    }
  }
  return 0;
}

function kbps(lsf: boolean, index: i32): i32 {
  return if (lsf) { LSF_BITRATES[index] } else { BITRATES[index] };
}

// The bytes of a frame are `unit * kbps / sample_rate`, plus the padding byte.
function unit(lsf: boolean): i32 {
  return if (lsf) { 72000 } else { 144000 };
}

function side_size(lsf: boolean, channels: i32): i32 {
  return if (lsf) { if (channels == 1) { 9 } else { 17 } } else { if (channels == 1) { 17 } else { 32 } };
}

// The first two header bytes: the sync word, the version, Layer III and no CRC.
function sync(sample_rate: i32): i32 {
  return if (sample_rate >= 32000) { 65531 } else if (sample_rate >= 16000) { 65523 } else { 65507 };
}

function frame_samples(e: Encoder): i32 {
  return if (e.lsf) { 576 } else { 1152 };
}

function f32_zeros(n: i32): f32[] {
  let output: f32[] = [];
  for _ in 0..n {
    output = output.append(0.0f32);
  }
  return output;
}

function transform(sample_rate: i32): Transform {
  let pi = 3.141592653589793;
  let analysis: f32[] = [];
  for d in window.SYNTHESIS_WINDOW {
    analysis = analysis.append((d as f64 / 2097152.0) as f32);
  }
  let matrix: f32[] = [];
  for i in 0..32 {
    for m in 0..32 {
      matrix = matrix.append(((2 * i + 1) as f64 * (m as f64) * pi / 64.0).cos() as f32);
    }
  }
  let mdct: f32[] = [];
  for k in 0..18 {
    for n in 0..36 {
      let w = (pi / 36.0 * (n as f64 + 0.5)).sin();
      mdct = mdct.append((w * (pi / 72.0 * ((2 * n + 19) as f64) * ((2 * k + 1) as f64)).cos() / 9.0) as f32);
    }
  }
  let cs: f32[] = [];
  let ca: f32[] = [];
  for c in ALIAS {
    let r = (1.0 + c * c).sqrt();
    cs = cs.append((1.0 / r) as f32);
    ca = ca.append((c / r) as f32);
  }
  let row = if (sample_rate == 11025 || sample_rate == 12000) { 0 } else if (sample_rate == 8000) { 1 } else if (sample_rate == 22050) { 2 } else if (sample_rate == 24000) { 3 } else if (sample_rate == 16000) { 4 } else if (sample_rate == 44100) { 5 } else if (sample_rate == 48000) { 6 } else { 7 };
  let bounds: i32[] = [0];
  for i in 0..22 {
    bounds = bounds.append(bounds[i] + tables.G_SCF_LONG[row * 23 + i]);
  }
  return Transform { analysis: analysis, matrix: matrix, mdct: mdct, cs: cs, ca: ca, codes: codes.codes(), bounds: bounds };
}

pub function encoder(sample_rate: i32, channels: i32, options: Options): Result[Encoder, pcm.AudioError] {
  let lsf = sample_rate == 8000 || sample_rate == 11025 || sample_rate == 12000 || sample_rate == 16000 || sample_rate == 22050 || sample_rate == 24000;
  let index = bitrate_index(if (lsf) { LSF_BITRATES } else { BITRATES }, options.bitrate);
  if (index == 0 || channels < 1 || channels > 2) {
    return Err(pcm.Unsupported);
  }
  let rate_index = if (sample_rate == 44100 || sample_rate == 22050 || sample_rate == 11025) { 0 } else if (sample_rate == 48000 || sample_rate == 24000 || sample_rate == 12000) { 1 } else if (sample_rate == 32000 || sample_rate == 16000 || sample_rate == 8000) { 2 } else { 3 };
  if (rate_index == 3) {
    return Err(pcm.Unsupported);
  }
  return Ok(Encoder { sample_rate: sample_rate, channels: channels, lsf: lsf, bitrate_index: index, rate_index: rate_index, transform: transform(sample_rate), history: f32_zeros(512 * channels), offset: 0, previous: f32_zeros(576 * channels), pending: [], remainder: 0, consumed: 0i64, coded: 0i64, audio_bytes: 0i64, crc: 0, heads: [], slots: [], main: [] });
}

// Window the ring of one channel, and fold the 64 sums into the 32 inputs of the cosine matrix.
function fold(t: Transform, history: [f32], base: i32, at: i32, own y: f32[], own folded: f32[]): (f32[], f32[]) {
  for k in 0..64 {
    let sum = 0.0f32;
    for j in 0..8 {
      sum += t.analysis[k + 64 * j] * history[base + (at + k + 64 * j & 511)];
    }
    y = y.with(k, sum);
  }
  // The coefficient of y[k] is cos((2i + 1)(k - 16)pi/64). It is even about k = 16 and odd about k = 48.
  folded = folded.with(0, y[16]);
  for m in 1..17 {
    folded = folded.with(m, y[16 + m] + y[16 - m]);
  }
  for m in 17..32 {
    folded = folded.with(m, y[16 + m] - y[80 - m]);
  }
  return (y, folded);
}

// The 18 subband samples of each of the 32 subbands for one granule, in subband order.
// `history` holds the last 512 samples of each channel as a ring. Sample i before the newest is at `(offset + i) & 511`.
function analyse(t: Transform, own history: f32[], offset: i32, input: [f32], start: i32, channels: i32, channel: i32): (f32[], f32[]) {
  let base = 512 * channel;
  let output = f32_zeros(576);
  let y = f32_zeros(64);
  let folded = f32_zeros(32);
  let at = offset;
  for slot in 0..18 {
    at = at - 32 & 511;
    for k in 0..32 {
      history = history.with(base + (at + 31 - k & 511), input[(start + slot * 32 + k) * channels + channel]);
    }
    let (y1, f1) = fold(t, history, base, at, y, folded);
    y = y1;
    folded = f1;
    for band in 0..32 {
      let sum = 0.0f32;
      for m in 0..32 {
        sum += t.matrix[band * 32 + m] * folded[m];
      }
      // The decoder inverts each odd sample of each odd subband after its inverse MDCT.
      if ((band & 1) == 1 && (slot & 1) == 1) {
        sum = -sum;
      }
      output = output.with(band * 18 + slot, sum);
    }
  }
  return (history, output);
}

// The long-block MDCT of the previous and the current subband samples, then the alias butterflies.
function spectrum(t: Transform, previous: [f32], base: i32, current: [f32]): f32[] {
  let xr = f32_zeros(576);
  for band in 0..32 {
    for k in 0..18 {
      let sum = 0.0f32;
      for n in 0..18 {
        sum += t.mdct[k * 36 + n] * previous[base + band * 18 + n];
        sum += t.mdct[k * 36 + 18 + n] * current[band * 18 + n];
      }
      xr = xr.with(band * 18 + k, sum);
    }
  }
  for band in 1..32 {
    for i in 0..8 {
      let a = xr[18 * band - 1 - i];
      let b = xr[18 * band + i];
      xr = xr.with(18 * band - 1 - i, a * t.cs[i] + b * t.ca[i]);
      xr = xr.with(18 * band + i, b * t.cs[i] - a * t.ca[i]);
    }
  }
  return xr;
}

struct Granule { gain: i32, plan: codes.Plan, ix: i32[], negative: boolean[] }

function quantize(magnitude: [f32], gain: i32, own ix: i32[]): (i32[], boolean) {
  let step = (-0.1875f32 * ((gain - 210) as f32)).exp2();
  let fits = true;
  for i in 0..576 {
    let q = magnitude[i] * step + 0.4054f32;
    if (q > codes.MAX_VALUE as f32) {
      fits = false;
      ix = ix.with(i, codes.MAX_VALUE);
    } else {
      ix = ix.with(i, q as i32);
    }
  }
  return (ix, fits);
}

// Binary search for the smallest global gain whose code fits `budget` bits.
function granule(t: Transform, xr: [f32], budget: i32): Granule {
  let magnitude = f32_zeros(576);
  let negative: boolean[] = [];
  for i in 0..576 {
    magnitude = magnitude.with(i, xr[i].abs().pow(0.75f32));
    negative = negative.append(xr[i] < 0.0f32);
  }
  let low = 0;
  let high = 255;
  let ix = __alloc_i32(576);
  while (low < high) {
    let middle = (low + high) / 2;
    let (next, fits) = quantize(magnitude, middle, ix);
    ix = next;
    if (fits && codes.plan(t.codes, ix, t.bounds).bits <= budget) {
      high = middle;
    } else {
      low = middle + 1;
    }
  }
  let (result, _) = quantize(magnitude, low, ix);
  return Granule { gain: low, plan: codes.plan(t.codes, result, t.bounds), ix: result, negative: negative };
}

// A scalefac_compress of zero codes no scalefactor bits. MPEG-2 has no preflag bit.
function side(own b: codes.Bits, g: Granule, lsf: boolean): codes.Bits {
  let p = g.plan;
  b = b.put(p.bits, 12).put(p.big, 9).put(g.gain, 8).put(0, if (lsf) { 9 } else { 4 }).put(0, 1);
  b = b.put(p.table0, 5).put(p.table1, 5).put(p.table2, 5).put(p.region0, 4).put(p.region1, 3);
  return b.put(0, if (lsf) { 0 } else { 1 }).put(0, 1).put(p.count1_table, 1);
}

function cap(budget: i32): i32 {
  return if (budget > 4095) { 4095 } else { budget };
}

function energy(xr: [f32]): f64 {
  let sum = 0.0;
  for v in xr {
    sum += v as f64 * (v as f64);
  }
  return sum;
}

// Mid-side coding gains when the product of the mid and side energies is less than that of left and right.
// The encoder requires half the product, so that two uncorrelated channels of equal energy stay left and right.
function use_midside(spectra: [f32[]]): boolean {
  let l = 0.0;
  let r = 0.0;
  let m = 0.0;
  let s = 0.0;
  for gr in 0..spectra.len() / 2 {
    let left = spectra[2 * gr];
    let right = spectra[2 * gr + 1];
    for i in 0..576 {
      let a = left[i] as f64;
      let b = right[i] as f64;
      l += a * a;
      r += b * b;
      m += (a + b) * (a + b);
      s += (a - b) * (a - b);
    }
  }
  return m * s / 4.0 < 0.5 * l * r;
}

// M = (L + R) / sqrt(2) and S = (L - R) / sqrt(2). The decoder takes the factor from the global gain.
function to_midside(spectra: [f32[]]): f32[][] {
  let output: f32[][] = [];
  for gr in 0..spectra.len() / 2 {
    let left = spectra[2 * gr];
    let right = spectra[2 * gr + 1];
    let mid = f32_zeros(576);
    let side = f32_zeros(576);
    for i in 0..576 {
      mid = mid.with(i, (left[i] + right[i]) * 0.70710678f32);
      side = side.with(i, (left[i] - right[i]) * 0.70710678f32);
    }
    output = output.append(mid).append(side);
  }
  return output;
}

// Code the PCM frames of one MPEG frame that start at frame `start` of `input`. `emit` writes the frame.
// fern-lint: allow cyclomatic-complexity
function frame(own e: Encoder, input: [f32], start: i32): Encoder {
  let numerator = unit(e.lsf) * kbps(e.lsf, e.bitrate_index);
  let granules = frame_samples(e) / 576;
  let padding = 0;
  let remainder = e.remainder + numerator % e.sample_rate;
  if (remainder >= e.sample_rate) {
    remainder -= e.sample_rate;
    padding = 1;
  }
  let bytes = numerator / e.sample_rate + padding;
  let side_bytes = side_size(e.lsf, e.channels);
  let slot = bytes - 4 - side_bytes;
  let main = e.main;
  let begin = -main.len();
  for s in e.slots {
    begin += s;
  }
  // main_data_begin has 9 bits in MPEG-1 and 8 bits in MPEG-2. Earlier bytes hold no main data.
  let reservoir = if (e.lsf) { 255 } else { 511 };
  while (begin > reservoir) {
    main = main.append(0u8);
    begin -= 1;
  }
  let available = (begin + slot) * 8;
  let history = e.history;
  let offset = e.offset;
  let previous = e.previous;
  let spectra: f32[][] = [];
  for gr in 0..granules {
    for ch in 0..e.channels {
      let (h, current) = analyse(e.transform, history, offset, input, start + gr * 576, e.channels, ch);
      history = h;
      spectra = spectra.append(spectrum(e.transform, previous, 576 * ch, current));
      for i in 0..576 {
        previous = previous.with(576 * ch + i, current[i]);
      }
    }
    offset = offset - 576 & 511;
  }
  let midside = e.channels == 2 && use_midside(spectra);
  if (midside) {
    spectra = to_midside(spectra);
  }
  let coded: Granule[] = [];
  let used = 0;
  for gr in 0..granules {
    let budget = (available - used) / (granules - gr);
    if (e.channels == 1) {
      let g = granule(e.transform, spectra[gr], cap(budget));
      used += g.plan.bits;
      coded = coded.append(g);
    } else {
      // The channel with less energy goes first. The other channel gets the bits that it does not use.
      let first = if (energy(spectra[2 * gr + 1]) < energy(spectra[2 * gr])) { 1 } else { 0 };
      let a = granule(e.transform, spectra[2 * gr + first], cap(budget / 2));
      let b = granule(e.transform, spectra[2 * gr + 1 - first], cap(budget - a.plan.bits));
      used += a.plan.bits + b.plan.bits;
      coded = if (first == 0) { coded.append(a).append(b) } else { coded.append(b).append(a) };
    }
  }
  let b = codes.Bits { data: __alloc_u8(4 + side_bytes), pos: 0 };
  b = b.put(sync(e.sample_rate), 16).put(e.bitrate_index, 4).put(e.rate_index, 2).put(padding, 1).put(0, 1);
  // Mode 1 is joint stereo. Mode extension 2 sets mid-side stereo, with no intensity stereo.
  let mode = if (e.channels == 1) { 3 } else if (midside) { 1 } else { 0 };
  b = b.put(mode, 2).put(if (midside) { 2 } else { 0 }, 2).put(0, 1).put(1, 1).put(0, 2);
  // MPEG-1 has private bits and the scfsi bits of each channel. MPEG-2 has only private bits.
  let spare = if (e.lsf) { e.channels } else if (e.channels == 1) { 5 } else { 3 };
  b = b.put(begin, if (e.lsf) { 8 } else { 9 }).put(0, spare).put(0, if (e.lsf) { 0 } else { 4 * e.channels });
  for g in coded {
    b = side(b, g, e.lsf);
  }
  let m = codes.Bits { data: __alloc_u8(begin + slot), pos: 0 };
  for g in coded {
    m = codes.write(e.transform.codes, m, g.ix, g.negative, g.plan, e.transform.bounds);
  }
  for i in 0..(m.pos + 7) / 8 {
    main = main.append(m.data[i]);
  }
  return Encoder { ...e, history: history, offset: offset, previous: previous, remainder: remainder, coded: e.coded + frame_samples(e) as i64, heads: e.heads.append(b.data), slots: e.slots.append(slot), main: main };
}

// Write each coded frame whose main data bytes are full. `flush` fills the bytes of the other frames with zeros and writes them.
function emit(own e: Encoder, own output: u8[], limits: pcm.Limits, flush: boolean): Result[(Encoder, u8[]), pcm.AudioError] {
  let at = 0;
  let main = e.main;
  let crc = e.crc;
  let audio_bytes = e.audio_bytes;
  while (at < e.heads.len() && (flush || main.len() >= e.slots[at])) {
    let slot = e.slots[at];
    while (main.len() < slot) {
      main = main.append(0u8);
    }
    let head = e.heads[at];
    if (output.len() as i64 + (head.len() + slot) as i64 > limits.max_input_bytes as i64) {
      return Err(pcm.Limit);
    }
    for byte in head {
      output = output.append(byte);
    }
    for i in 0..slot {
      output = output.append(main[i]);
    }
    crc = crc16(main[:slot], crc16(head, crc));
    audio_bytes += (head.len() + slot) as i64;
    let rest: u8[] = [];
    for i in slot..main.len() {
      rest = rest.append(main[i]);
    }
    main = rest;
    at += 1;
  }
  let heads: u8[][] = [];
  let slots: i32[] = [];
  for i in at..e.heads.len() {
    heads = heads.append(e.heads[i]);
    slots = slots.append(e.slots[i]);
  }
  return Ok((Encoder { ...e, heads: heads, slots: slots, main: main, crc: crc, audio_bytes: audio_bytes }, output));
}

function valid(samples: [f32], channels: i32): boolean {
  if (samples.len() % channels != 0) {
    return false;
  }
  for s in samples {
    if (!s.is_finite() || s < -1.0f32 || s > 1.0f32) {
      return false;
    }
  }
  return true;
}

// Append each complete frame of `samples` to `output`.
pub function (own e: Encoder) push(samples: [f32], own output: u8[], limits: pcm.Limits): Result[(Encoder, u8[]), pcm.AudioError] {
  if (!valid(samples, e.channels)) {
    return Err(pcm.Sample);
  }
  let pending = e.pending;
  for s in samples {
    pending = pending.append(s);
  }
  let span = frame_samples(e) * e.channels;
  let at = 0;
  while (pending.len() - at >= span) {
    let first = at / e.channels;
    let (next, out) = emit(frame(e, pending, first), output, limits, false)?;
    e = next;
    output = out;
    at += span;
  }
  let rest: f32[] = [];
  for i in at..pending.len() {
    rest = rest.append(pending[i]);
  }
  return Ok((Encoder { ...e, pending: rest, consumed: e.consumed + (samples.len() / e.channels) as i64 }, output));
}

// Code the remaining PCM, then silence until the decoder has output each input sample. Then write each coded frame.
pub function (own e: Encoder) finish(own output: u8[], limits: pcm.Limits): Result[(Encoder, u8[]), pcm.AudioError] {
  let pending = e.pending;
  let span = frame_samples(e) * e.channels;
  let at = 0;
  while (e.coded < e.consumed + DELAY as i64) {
    while (pending.len() - at < span) {
      pending = pending.append(0.0f32);
    }
    let first = at / e.channels;
    let (next, out) = emit(frame(e, pending, first), output, limits, false)?;
    e = next;
    output = out;
    at += span;
  }
  return emit(Encoder { ...e, pending: [] }, output, limits, true);
}

// CRC-16/ARC, the checksum of the LAME tag and of the audio frames that it describes.
function crc16(bytes: [u8], own crc: i32): i32 {
  for byte in bytes {
    crc ^= byte as i32;
    for _ in 0..8 {
      crc = if ((crc & 1) == 1) { crc >> 1 ^ 40961 } else { crc >> 1 };
    }
  }
  return crc;
}

function put_be(own data: u8[], at: i32, value: i64, count: i32): u8[] {
  for i in 0..count {
    data = data.with(at + i, (value >> (8 * (count - 1 - i)) as i64 & 255i64) as u8);
  }
  return data;
}

// The Info frame of a finished stream. It goes before the first audio frame.
// fern-lint: allow cyclomatic-complexity
pub function (e: Encoder) tag(): Result[u8[], pcm.AudioError] {
  let trailing = e.coded - e.consumed - DELAY as i64;
  if (e.pending.len() != 0 || e.heads.len() != 0 || trailing < 0i64) {
    return Err(pcm.Truncated);
  }
  let side_bytes = side_size(e.lsf, e.channels);
  // The LAME tag ends 52 bytes after the side information. A low bitrate takes a larger Info frame.
  let index = e.bitrate_index;
  while (unit(e.lsf) * kbps(e.lsf, index) / e.sample_rate < 4 + side_bytes + 52) {
    index += 1;
  }
  let bytes = unit(e.lsf) * kbps(e.lsf, index) / e.sample_rate;
  let b = codes.Bits { data: __alloc_u8(bytes), pos: 0 };
  b = b.put(sync(e.sample_rate), 16).put(index, 4).put(e.rate_index, 2).put(0, 1).put(0, 1);
  b = b.put(if (e.channels == 1) { 3 } else { 0 }, 2).put(0, 2).put(0, 1).put(1, 1).put(0, 2);
  let data = b.data;
  let at = 4 + side_bytes;
  let total = e.audio_bytes + bytes as i64;
  for c in "Info".bytes() {
    data = data.with(at, c);
    at += 1;
  }
  // The frame count and the byte count are present.
  data = put_be(data, at, 3i64, 4);
  data = put_be(data, at + 4, e.coded / (frame_samples(e) as i64), 4);
  data = put_be(data, at + 8, total, 4);
  at += 12;
  // Decoders read the gapless fields only from a tag whose name starts with "LAME".
  for c in "LAMEFern".bytes() {
    data = data.with(at, c);
    at += 1;
  }
  let lame = at - 8;
  // Tag revision 0, constant bitrate.
  data = data.with(lame + 9, 1u8);
  let bitrate = kbps(e.lsf, e.bitrate_index);
  data = data.with(lame + 20, (if (bitrate > 255) { 255 } else { bitrate }) as u8);
  // The decoder adds DECODER_DELAY (529) samples to the delay and to the padding of the tag.
  data = put_be(data, lame + 21, (DELAY - 529) as i64 << 12i64 | trailing + 529i64, 3);
  let source = if (e.sample_rate <= 32000) { 0 } else if (e.sample_rate == 44100) { 1 } else { 2 };
  data = data.with(lame + 24, (source << 6 | (if (e.channels == 2) { 1 } else { 0 }) << 2) as u8);
  data = put_be(data, lame + 28, total, 4);
  data = put_be(data, lame + 32, e.crc as i64, 2);
  let check = crc16(data[:lame + 34], 0);
  data = put_be(data, lame + 34, check as i64, 2);
  return Ok(data);
}

pub function encode(samples: [f32], sample_rate: i32, channels: i32, options: Options, limits: pcm.Limits): Result[u8[], pcm.AudioError] {
  let e = encoder(sample_rate, channels, options)?;
  let (next, output) = e.push(samples, [], limits)?;
  let (done, frames) = next.finish(output, limits)?;
  let stream = done.tag()?;
  if (stream.len() as i64 + frames.len() as i64 > limits.max_input_bytes as i64) {
    return Err(pcm.Limit);
  }
  for byte in frames {
    stream = stream.append(byte);
  }
  return Ok(stream);
}
```
