# AAC parametric stereo

This module decodes the parametric stereo tool of HE-AAC v2, as ISO/IEC 14496-3, 8.6.4 gives it.
The core of such a stream has one channel.
Parametric stereo makes a left and a right channel from the QMF subbands of that channel.

`read` decodes the parameters of one frame from the SBR extension data.
`apply` changes the 32 QMF slots of a frame into two channels, in five steps:

1. The hybrid filter bank splits the lowest QMF subbands. The result has 71 subbands for 10 or 20 parameter bands, and 91 for 34.
2. A chain of three all-pass filters, or a delay for the higher subbands, makes a decorrelated signal.
3. A transient detector decreases the decorrelated signal after a peak.
4. A 2 by 2 matrix for each parameter band mixes the signal and the decorrelated signal. The matrix comes from the intensity, coherence and phase parameters. It changes in equal steps between the envelope borders.
5. The hybrid synthesis adds the subbands together again.

The filter for a slot needs six slots after it, so the input holds 38 slots.

A frame with no parameters keeps the matrices of the last envelope.
Before the first parameter header, the right channel is equal to the left channel.
An invalid parameter, mode or envelope border returns `Header`.

The phase parameters (IPD and OPD) apply when the extension holds them.
A subband with a negative centre frequency takes the conjugate matrix at both ends of an envelope.

```fern
<<*>>=
// Parametric stereo for HE-AAC v2, as ISO/IEC 14496-3, 8.6.4 gives it.

import "std/audio/aac/bits";
import "std/audio/aac/sbr_codes" as codes;
import "std/audio/aac/sbr_tables" as tab;
import "std/audio/pcm" as audio;
import "std/f32";
import "std/f64";

// The frequency-direction books. The time-direction book of each comes after it.
const INTENSITY_FINE: i32 = 10;

const INTENSITY: i32 = 12;

const COHERENCE: i32 = 14;

const IPD: i32 = 16;

const OPD: i32 = 18;

const SLOTS: i32 = 32;

// One row of parameters holds up to 34 bands. Row 0 is the last envelope of the previous frame, and up to five rows follow.
const ROW: i32 = 34;

const ROWS: i32 = 6;

// The phase parameters apply below band 11 of 20, or below band 17 of 34.
const PHASE_ROW: i32 = 17;

// The input of one split QMF subband: six slots from the previous frame and 38 new slots.
const SPLIT: i32 = 44;

const SUBBANDS: i32 = 91;

// The delay line of a subband keeps 14 slots, and each all-pass link keeps five.
const DELAY: i32 = 46;

const LINK: i32 = 37;

const MODES: i32[] = [10, 20, 34];

const PHASE_MODES: i32[] = [5, 11, 17];

// The envelope counts of a frame with equal envelopes, then of a frame with coded borders.
const ENVELOPES: i32[] = [0, 1, 2, 4, 1, 2, 3, 4];

// The prototype filters are symmetric, so each holds seven of its 13 taps.
const PROTOTYPE_8: f64[] = [0.00746082949812, 0.02270420949825, 0.04546865930473, 0.07266113929591, 0.09885108575264, 0.11793710567217, 0.125];

const PROTOTYPE_12_WIDE: f64[] = [0.04081179924692, 0.03812810994926, 0.05144908135699, 0.06399831151592, 0.07428313801106, 0.08100347892914, 0.08333333333333];

const PROTOTYPE_8_WIDE: f64[] = [0.01565675600122, 0.03752716391991, 0.05417891378782, 0.08417044116767, 0.10307344158036, 0.12222452249753, 0.125];

const PROTOTYPE_4_WIDE: f64[] = [-0.05908211155639, -0.04871498374946, 0.0, 0.07778723915851, 0.16486303567403, 0.23279856662996, 0.25];

// The odd taps of the real filter that splits a subband in two. Its middle tap is 0.5 and its other even taps are 0.
const HALF: f32[] = [0.01899487526049f32, -0.07293139167538f32, 0.30596630545168f32];

// The first filter of each bank in `Kernel.filter_re`: 8 for 20 bands, then 12, 8 and 4 for 34 bands.
const BANK_8: i32 = 0;

const BANK_12_WIDE: i32 = 8;

const BANK_8_WIDE: i32 = 20;

const BANK_4_WIDE: i32 = 28;

// The hybrid subband that receives each of the eight filter outputs of QMF subband 0.
const FOLDED: i32[] = [2, 3, 4, 5, 5, 4, 0, 1];

const IDENTITY: i32[] = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11];

// The first hybrid subband of each split QMF subband, and the end of the last.
const STARTS_20: i32[] = [0, 6, 8, 10];

const STARTS_34: i32[] = [0, 12, 20, 24, 28, 32];

// Centre frequencies of the split subbands, in units of 1/8 and 1/24 of a QMF subband.
const CENTRES_20: i32[] = [-3, -1, 1, 3, 5, 7, 10, 14, 18, 22];

const CENTRES_34: i32[] = [2, 6, 10, 14, 18, 22, 26, 30, 34, -10, -6, -2, 51, 57, 15, 21, 27, 33, 39, 45, 54, 66, 78, 42, 102, 66, 78, 90, 102, 114, 126, 90];

const LINK_DELAYS: f64[] = [0.43, 0.75, 0.347];

const LINK_GAINS: f32[] = [0.65143905753106f32, 0.56471812200776f32, 0.48954165955695f32];

// Intensity steps in decibels, for the default and the fine quantizer.
const STEPS: f64[] = [0.0, 2.0, 4.0, 7.0, 10.0, 14.0, 18.0, 25.0];

const FINE_STEPS: f64[] = [0.0, 2.0, 4.0, 6.0, 8.0, 10.0, 13.0, 16.0, 19.0, 22.0, 25.0, 30.0, 35.0, 40.0, 45.0, 50.0];

const COHERENCES: f64[] = [1.0, 0.937, 0.84118, 0.60092, 0.36764, 0.0, -0.589, -1.0];

// Each row maps the bands of one resolution to a band of the other: a count, then the bands whose mean it takes.
const TO_20_FROM_34: i32[] = [
  3, 0, 0, 1, 0, 3, 1, 2, 2, 0, 3, 3, 3, 4, 0, 3, 4, 5, 5, 0, 2, 6, 7, 0, 0, 2, 8, 9, 0, 0, 1, 10, 0, 0, 0, 1, 11, 0, 0, 0, 2, 12, 13, 0, 0, 2, 14, 15, 0, 0,
  1, 16, 0, 0, 0, 1, 17, 0, 0, 0, 1, 18, 0, 0, 0, 1, 19, 0, 0, 0, 2, 20, 21, 0, 0, 2, 22, 23, 0, 0, 2, 24, 25, 0, 0, 2, 26, 27, 0, 0, 4, 28, 29, 30, 31, 2, 32, 33, 0, 0,
];

// The two bands of a 20-band row whose mean gives each of the 34 bands.
const TO_34_FROM_20: i32[] = [
  0, 0, 0, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 7, 7, 8, 8, 8, 8, 9, 9, 9, 9, 10, 10,
  11, 11, 12, 12, 13, 13, 14, 14, 14, 14, 15, 15, 15, 15, 16, 16, 16, 16, 17, 17, 17, 17, 18, 18, 18, 18, 18, 18, 18, 18, 19, 19, 19, 19,
];

const TO_34_FROM_10: i32[] = [0, 0, 0, 1, 1, 1, 2, 2, 2, 2, 3, 3, 4, 4, 4, 4, 5, 5, 6, 6, 7, 7, 7, 7, 8, 8, 8, 8, 9, 9, 9, 9, 9, 9];

const PI: f64 = 3.141592653589793;

struct Header { intensity: boolean, intensity_bands: i32, fine: boolean, phase_bands: i32, coherence: boolean, coherence_bands: i32, coherence_mode: i32, extension: boolean }

// `borders[e]` is the first slot of envelope `e`, and the last border is 32.
struct Params { envelopes: i32, borders: i32[], iid: i32[], icc: i32[], ipd: i32[], opd: i32[], phases: boolean }

// `mix` holds the four real matrix elements of the last envelope, then the four imaginary elements, in rows of 34.
// `phase` holds the last two IPD values of 17 bands, then the last two OPD values.
struct Memory { split_re: f32[], split_im: f32[], delay_re: f32[], delay_im: f32[], links_re: f32[], links_im: f32[], peak: f32[], power: f32[], fall: f32[], mix: f32[], phase: i32[] }

pub opaque struct Kernel { filter_re: f32[], filter_im: f32[], links_re: f32[], links_im: f32[], turn_re: f32[], turn_im: f32[], mix: f32[] }

pub opaque struct Stereo { started: boolean, fresh: boolean, wide: boolean, wide_before: boolean, header: Header, params: Params, memory: Memory }

// A complex signal as separate real and imaginary parts.
pub struct Signal { re: f32[], im: f32[] }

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

function new_memory(own split_re: f32[], own split_im: f32[], own mix: f32[]): Memory {
  return Memory { split_re: split_re, split_im: split_im, delay_re: floats(SUBBANDS * DELAY), delay_im: floats(SUBBANDS * DELAY), links_re: floats(50 * 3 * LINK), links_im: floats(50 * 3 * LINK), peak: floats(ROW), power: floats(ROW), fall: floats(ROW), mix: mix, phase: ints(4 * PHASE_ROW) };
}

// A state with no storage, for an element with no parametric stereo.
pub function idle(): Stereo {
  let memory = Memory { split_re: [], split_im: [], delay_re: [], delay_im: [], links_re: [], links_im: [], peak: [], power: [], fall: [], mix: [], phase: [] };
  return Stereo { started: false, fresh: false, wide: false, wide_before: false, header: first_header(), params: Params { envelopes: 0, borders: [], iid: [], icc: [], ipd: [], opd: [], phases: false }, memory: memory };
}

function first_header(): Header {
  return Header { intensity: false, intensity_bands: 10, fine: false, phase_bands: 5, coherence: false, coherence_bands: 10, coherence_mode: 0, extension: false };
}

pub function create(): Stereo {
  let params = Params { envelopes: 0, borders: [0], iid: ints(ROWS * ROW), icc: ints(ROWS * ROW), ipd: ints(ROWS * ROW), opd: ints(ROWS * ROW), phases: false };
  let memory = new_memory(floats(5 * SPLIT), floats(5 * SPLIT), floats(8 * ROW));
  return Stereo { started: false, fresh: false, wide: false, wide_before: false, header: first_header(), params: params, memory: memory };
}

pub function (s: Stereo) is_fresh(): boolean {
  return s.fresh;
}
```

## Parameters

The header gives the resolution of each parameter and stays in effect until the next header.
A value is coded as a difference from the band below it, or from the same band of the envelope before it.

```fern
<<*>>=
function read_header(input: [u8], at: bits.Reader, own h: Header): Result[(bits.Reader, Header), audio.AudioError] {
  let (reader, intensity) = codes.read(input, at, 1)?;
  h = Header { ...h, intensity: intensity == 1 };
  if (intensity == 1) {
    let (next, mode) = codes.read(input, reader, 3)?;
    if (mode > 5) {
      return Err(audio.Header);
    }
    reader = next;
    h = Header { ...h, intensity_bands: MODES[mode % 3], fine: mode > 2, phase_bands: PHASE_MODES[mode % 3] };
  }
  let (b1, coherence) = codes.read(input, reader, 1)?;
  reader = b1;
  h = Header { ...h, coherence: coherence == 1 };
  if (coherence == 1) {
    let (next, mode) = codes.read(input, reader, 3)?;
    if (mode > 5) {
      return Err(audio.Header);
    }
    reader = next;
    h = Header { ...h, coherence_bands: MODES[mode % 3], coherence_mode: mode };
  }
  let (b2, extension) = codes.read(input, reader, 1)?;
  return Ok((b2, Header { ...h, extension: extension == 1 }));
}

function read_borders(input: [u8], at: bits.Reader): Result[(bits.Reader, i32[]), audio.AudioError] {
  let (b1, coded) = codes.read(input, at, 1)?;
  let (reader, index) = codes.read(input, b1, 2)?;
  let count = ENVELOPES[4 * coded + index];
  let borders: i32[] = [0];
  for e in 1..count + 1 {
    if (coded == 0) {
      borders = borders.append(e * SLOTS / count);
    } else {
      let (next, border) = codes.read(input, reader, 5)?;
      reader = next;
      if (border + 1 < borders[e - 1]) {
        return Err(audio.Header);
      }
      borders = borders.append(border + 1);
    }
  }
  return Ok((reader, borders));
}

// Copy the last envelope of the previous frame to row 0.
function carried(own rows: i32[], last: i32): i32[] {
  for b in 0..ROW {
    rows = rows.with(b, rows[last * ROW + b]);
  }
  return rows;
}

function repeated(own rows: i32[], row: i32): i32[] {
  for b in 0..ROW {
    rows = rows.with(row * ROW + b, rows[(row - 1) * ROW + b]);
  }
  return rows;
}

// Read one row of values. A `mask` of 7 wraps a phase value. Other values must be from `low` to `high`.
function read_row(input: [u8], at: bits.Reader, own rows: i32[], row: i32, bands: i32, book: i32, mask: i32, low: i32, high: i32): Result[(bits.Reader, i32[]), audio.AudioError] {
  let (reader, time) = codes.read(input, at, 1)?;
  let below = 0;
  for b in 0..ROW {
    let value = 0;
    if (b < bands) {
      let (next, delta) = codes.huffman(input, reader, book + time)?;
      reader = next;
      let base = if (time == 1) { rows[(row - 1) * ROW + b] } else { below };
      value = base + delta & mask;
      if (value < low || value > high) {
        return Err(audio.Header);
      }
      below = value;
    }
    rows = rows.with(row * ROW + b, value);
  }
  return Ok((reader, rows));
}

// Read the rows of each envelope. Values that the header does not enable are zero.
function read_rows(input: [u8], at: bits.Reader, own rows: i32[], envelopes: i32, enabled: boolean, bands: i32, book: i32, low: i32, high: i32): Result[(bits.Reader, i32[]), audio.AudioError] {
  if (!enabled) {
    return Ok((at, ints(ROWS * ROW)));
  }
  let reader = at;
  for e in 1..envelopes + 1 {
    let (next, filled) = read_row(input, reader, rows, e, bands, book, -1, low, high)?;
    reader = next;
    rows = filled;
  }
  return Ok((reader, rows));
}

function read_phases(input: [u8], at: bits.Reader, own p: Params, bands: i32): Result[(bits.Reader, Params), audio.AudioError] {
  let (reader, enabled) = codes.read(input, at, 1)?;
  if (enabled == 1) {
    let Params { envelopes, borders, iid, icc, ipd, opd, phases: _ } = p;
    for e in 1..envelopes + 1 {
      let (b1, next_ipd) = read_row(input, reader, ipd, e, bands, IPD, 7, 0, 7)?;
      let (b2, next_opd) = read_row(input, b1, opd, e, bands, OPD, 7, 0, 7)?;
      reader = b2;
      ipd = next_ipd;
      opd = next_opd;
    }
    p = Params { envelopes: envelopes, borders: borders, iid: iid, icc: icc, ipd: ipd, opd: opd, phases: true };
  }
  let (end, _) = codes.read(input, reader, 1)?;
  return Ok((end, p));
}

// Extension 0 holds the phase parameters. The decoder skips the data from another extension to the end.
function read_extension(input: [u8], at: bits.Reader, own p: Params, bands: i32): Result[(bits.Reader, Params), audio.AudioError] {
  let (reader, size) = codes.size(input, at)?;
  let end = bits.skip(input, reader, 8 * size)?;
  if (size > 0) {
    let (next, id) = codes.read(input, reader, 2)?;
    if (id == 0) {
      let (after, phased) = read_phases(input, next, p, bands)?;
      if (bits.left(input, after) < bits.left(input, end)) {
        return Err(audio.Header);
      }
      p = phased;
    }
  }
  return Ok((end, p));
}

// One parameter with 34 bands selects 34 bands for the frame. A header that enables no parameter keeps the last value.
function (h: Header) is_wide(before: boolean): boolean {
  if (!h.intensity && !h.coherence) {
    return before;
  }
  return h.intensity && h.intensity_bands == 34 || h.coherence && h.coherence_bands == 34;
}

// Start a frame: the last envelope of the previous frame becomes row 0.
function next_params(own p: Params, own borders: i32[]): Params {
  let Params { envelopes: last, borders: _, iid, icc, ipd, opd, phases: _ } = p;
  let count = borders.len() - 1;
  return Params { envelopes: count, borders: borders, iid: carried(iid, last), icc: carried(icc, last), ipd: carried(ipd, last), opd: carried(opd, last), phases: false };
}

// Repeat the last envelope up to slot 32 when the coded envelopes end before it.
function completed(own p: Params): Params {
  let Params { envelopes, borders, iid, icc, ipd, opd, phases } = p;
  if (borders[envelopes] < SLOTS) {
    envelopes += 1;
    borders = borders.append(SLOTS);
    iid = repeated(iid, envelopes);
    icc = repeated(icc, envelopes);
    ipd = repeated(ipd, envelopes);
    opd = repeated(opd, envelopes);
  }
  if (!phases) {
    ipd = ints(ROWS * ROW);
    opd = ints(ROWS * ROW);
  }
  return Params { envelopes: envelopes, borders: borders, iid: iid, icc: icc, ipd: ipd, opd: opd, phases: phases };
}

// Read the parameters of one frame. `at` is just after the extension identifier.
pub function read(input: [u8], at: bits.Reader, own s: Stereo): Result[(bits.Reader, Stereo), audio.AudioError] {
  let Stereo { started, fresh: _, wide, wide_before: _, header, params, memory } = s;
  let (reader, present) = codes.read(input, at, 1)?;
  if (present == 1) {
    let (next, h) = read_header(input, reader, header)?;
    reader = next;
    header = h;
    started = true;
  }
  let (b1, borders) = read_borders(input, reader)?;
  reader = b1;
  let p = next_params(params, borders);
  let Params { envelopes, borders: b, iid, icc, ipd, opd, phases } = p;
  let most = if (header.fine) { 15 } else { 7 };
  let (b2, levels) = read_rows(input, reader, iid, envelopes, header.intensity, header.intensity_bands, if (header.fine) { INTENSITY_FINE } else { INTENSITY }, -most, most)?;
  let (b3, coherences) = read_rows(input, b2, icc, envelopes, header.coherence, header.coherence_bands, COHERENCE, 0, 7)?;
  reader = b3;
  p = Params { envelopes: envelopes, borders: b, iid: levels, icc: coherences, ipd: ipd, opd: opd, phases: phases };
  if (header.extension) {
    let (next, extended) = read_extension(input, reader, p, header.phase_bands)?;
    reader = next;
    p = extended;
  }
  return Ok((reader, Stereo { started: started, fresh: true, wide: header.is_wide(wide), wide_before: wide, header: header, params: completed(p), memory: memory }));
}

// A frame with no parameters continues the last envelope.
function held(own s: Stereo): Stereo {
  let phases = s.params.phases;
  let p = next_params(s.params, [0]);
  return Stereo { ...s, wide_before: s.wide, params: completed(Params { ...p, phases: phases }) };
}
```

## Constants

The kernel holds the filters of the hybrid bank, the phase factors of the all-pass chain, and the mixing matrices.
There are 46 intensity values: 15 for the default quantizer and 31 for the fine quantizer.
Each has eight coherence values and four matrix elements.
Coherence modes 0 to 2 use mixing procedure Ra, and modes 3 to 5 use procedure Rb.

```fern
<<*>>=
function modulated(prototype: [f64], bands: i32, own re: f32[], own im: f32[]): (f32[], f32[]) {
  for q in 0..bands {
    for n in 0..7 {
      let angle = 2.0 * PI * (q as f64 + 0.5) * (n as f64 - 6.0) / (bands as f64);
      re = re.append((prototype[n] * angle.cos()) as f32);
      im = im.append((-prototype[n] * angle.sin()) as f32);
    }
  }
  return (re, im);
}

function centre(wide: boolean, k: i32): f64 {
  if (wide) {
    return if (k < 32) { CENTRES_34[k] as f64 / 24.0 } else { k as f64 - 26.5 };
  }
  return if (k < 10) { CENTRES_20[k] as f64 / 8.0 } else { k as f64 - 6.5 };
}

// The linear intensity difference of entry 0 to 45.
function intensity(entry: i32): f64 {
  let step = if (entry < 15) { entry - 7 } else { entry - 30 };
  let size = if (step < 0) { -step } else { step };
  let level = if (entry < 15) { STEPS[size] } else { FINE_STEPS[size] };
  return 10.0.pow((if (step < 0) { -level } else { level }) / 20.0);
}

function rotation_a(c: f64, rho: f64): f64[] {
  let c1 = 2.0.sqrt() / (1.0 + c * c).sqrt();
  let c2 = c * c1;
  let alpha = 0.5 * rho.acos();
  let beta = alpha * (c1 - c2) / 2.0.sqrt();
  return [c2 * (beta + alpha).cos(), c1 * (beta - alpha).cos(), c2 * (beta + alpha).sin(), c1 * (beta - alpha).sin()];
}

function rotation_b(c: f64, coherence: f64): f64[] {
  let rho = if (coherence < 0.05) { 0.05 } else { coherence };
  let alpha = 0.5 * (2.0 * c * rho).atan2(c * c - 1.0);
  if (alpha < 0.0) {
    alpha += PI / 2.0;
  }
  let sum = c + 1.0 / c;
  let mu = (1.0 + (4.0 * rho * rho - 4.0) / (sum * sum)).sqrt();
  let gamma = ((1.0 - mu) / (1.0 + mu)).sqrt().atan();
  let root = 2.0.sqrt();
  return [root * alpha.cos() * gamma.cos(), root * alpha.sin() * gamma.cos(), -root * alpha.sin() * gamma.sin(), root * alpha.cos() * gamma.sin()];
}

function matrices(own mix: f32[], procedure_b: boolean): f32[] {
  for entry in 0..46 {
    let c = intensity(entry);
    for i in 0..8 {
      for value in if (procedure_b) { rotation_b(c, COHERENCES[i]) } else { rotation_a(c, COHERENCES[i]) } {
        mix = mix.append(value as f32);
      }
    }
  }
  return mix;
}

pub function empty_kernel(): Kernel {
  return Kernel { filter_re: [], filter_im: [], links_re: [], links_im: [], turn_re: [], turn_im: [], mix: [] };
}

pub function (k: Kernel) is_empty(): boolean {
  return k.mix.len() == 0;
}

pub function kernel(): Kernel {
  let (r1, i1) = modulated(PROTOTYPE_8, 8, [], []);
  let (r2, i2) = modulated(PROTOTYPE_12_WIDE, 12, r1, i1);
  let (r3, i3) = modulated(PROTOTYPE_8_WIDE, 8, r2, i2);
  let (filter_re, filter_im) = modulated(PROTOTYPE_4_WIDE, 4, r3, i3);
  let links_re: f32[] = [];
  let links_im: f32[] = [];
  let turn_re: f32[] = [];
  let turn_im: f32[] = [];
  for resolution in 0..2 {
    for k in 0..50 {
      let place = centre(resolution == 1, k);
      for delay in LINK_DELAYS {
        links_re = links_re.append((PI * delay * place).cos() as f32);
        links_im = links_im.append((-PI * delay * place).sin() as f32);
      }
      turn_re = turn_re.append((PI * 0.39 * place).cos() as f32);
      turn_im = turn_im.append((-PI * 0.39 * place).sin() as f32);
    }
  }
  return Kernel { filter_re: filter_re, filter_im: filter_im, links_re: links_re, links_im: links_im, turn_re: turn_re, turn_im: turn_im, mix: matrices(matrices([], false), true) };
}
```

## Hybrid filter bank

A signal of hybrid subbands holds 32 slots for each subband.
The input and the output hold 64 QMF subbands for each slot.

```fern
<<*>>=
// Filter the split subband at `from` with filter `f`, and add the result to hybrid subband `to`.
function filtered(split_re: [f32], split_im: [f32], from: i32, k: Kernel, f: i32, own out: Signal, to: i32): Signal {
  let Signal { re, im } = out;
  for n in 0..SLOTS {
    let at = from + n;
    let sum_re = k.filter_re[7 * f + 6] * split_re[at + 6];
    let sum_im = k.filter_re[7 * f + 6] * split_im[at + 6];
    for j in 0..6 {
      let c = k.filter_re[7 * f + j];
      let s = k.filter_im[7 * f + j];
      sum_re += c * (split_re[at + j] + split_re[at + 12 - j]) - s * (split_im[at + j] - split_im[at + 12 - j]);
      sum_im += c * (split_im[at + j] + split_im[at + 12 - j]) + s * (split_re[at + j] - split_re[at + 12 - j]);
    }
    re = re.with(to * SLOTS + n, re[to * SLOTS + n] + sum_re);
    im = im.with(to * SLOTS + n, im[to * SLOTS + n] + sum_im);
  }
  return Signal { re: re, im: im };
}

// Split one part of a signal in two: the sum of the two filter halves goes to `sum_to`, and the difference to `difference_to`.
function halved(split: [f32], from: i32, own out: f32[], sum_to: i32, difference_to: i32): f32[] {
  for n in 0..SLOTS {
    let at = from + n;
    let middle = 0.5f32 * split[at + 6];
    let side = 0.0f32;
    for j in 0..3 {
      side += HALF[j] * (split[at + 2 * j + 1] + split[at + 11 - 2 * j]);
    }
    out = out.with(sum_to * SLOTS + n, middle + side).with(difference_to * SLOTS + n, middle - side);
  }
  return out;
}

function bank(m: Memory, k: Kernel, band: i32, first: i32, map: [i32], count: i32, to: i32, own out: Signal): Signal {
  for q in 0..count {
    out = filtered(m.split_re, m.split_im, band * SPLIT, k, first + q, out, to + map[q]);
  }
  return out;
}

function analysis(x: Signal, m: Memory, k: Kernel, wide: boolean): Signal {
  let out = Signal { re: floats(SUBBANDS * SLOTS), im: floats(SUBBANDS * SLOTS) };
  if (wide) {
    out = bank(m, k, 0, BANK_12_WIDE, IDENTITY, 12, 0, out);
    out = bank(m, k, 1, BANK_8_WIDE, IDENTITY, 8, 12, out);
    for band in 2..5 {
      out = bank(m, k, band, BANK_4_WIDE, IDENTITY, 4, 12 + 4 * band, out);
    }
  } else {
    let Signal { re, im } = bank(m, k, 0, BANK_8, FOLDED, 8, 0, out);
    re = halved(m.split_re, SPLIT, re, 7, 6);
    im = halved(m.split_im, SPLIT, im, 7, 6);
    re = halved(m.split_re, 2 * SPLIT, re, 8, 9);
    im = halved(m.split_im, 2 * SPLIT, im, 8, 9);
    out = Signal { re: re, im: im };
  }
  let first = if (wide) { 5 } else { 3 };
  let shift = if (wide) { 27 } else { 7 };
  let Signal { re, im } = out;
  for band in first..64 {
    for n in 0..SLOTS {
      re = re.with((band + shift) * SLOTS + n, x.re[64 * n + band]);
      im = im.with((band + shift) * SLOTS + n, x.im[64 * n + band]);
    }
  }
  return Signal { re: re, im: im };
}

function joined(x: [f32], wide: boolean, own out: f32[]): f32[] {
  let first = if (wide) { 5 } else { 3 };
  let shift = if (wide) { 27 } else { 7 };
  for band in 0..first {
    let from = if (wide) { STARTS_34[band] } else { STARTS_20[band] };
    let to = if (wide) { STARTS_34[band + 1] } else { STARTS_20[band + 1] };
    for n in 0..SLOTS {
      let sum = 0.0f32;
      for i in from..to {
        sum += x[i * SLOTS + n];
      }
      out = out.with(64 * n + band, sum);
    }
  }
  for band in first..64 {
    for n in 0..SLOTS {
      out = out.with(64 * n + band, x[(band + shift) * SLOTS + n]);
    }
  }
  return out;
}

// Keep the last six slots of the split subbands and append the 38 slots of this frame.
function split_input(own split: f32[], x: [f32]): f32[] {
  for band in 0..5 {
    for j in 0..6 {
      split = split.with(band * SPLIT + j, split[band * SPLIT + SLOTS + j]);
    }
    for j in 0..38 {
      split = split.with(band * SPLIT + 6 + j, x[64 * j + band]);
    }
  }
  return split;
}
```

## Decorrelation

The power of each parameter band drives the transient detector.
The peak value falls by a constant factor for each slot.
The gain decreases when the smoothed distance from the peak is large in relation to the smoothed power.

```fern
<<*>>=
function band_map(wide: boolean): i32[] {
  return if (wide) { tab.PS_BANDS_34 } else { tab.PS_BANDS_20 };
}

function count_of(wide: boolean, narrow_count: i32, wide_count: i32): i32 {
  return if (wide) { wide_count } else { narrow_count };
}

// Give the gain of each parameter band and slot.
function transients(s: Signal, own m: Memory, wide: boolean): (Memory, f32[]) {
  let map = band_map(wide);
  let gain = floats(ROW * SLOTS);
  for k in 0..map.len() {
    let row = map[k] * SLOTS;
    for n in 0..SLOTS {
      let re = s.re[k * SLOTS + n];
      let im = s.im[k * SLOTS + n];
      gain = gain.with(row + n, gain[row + n] + (re * re + im * im));
    }
  }
  let Memory { split_re, split_im, delay_re, delay_im, links_re, links_im, peak, power, fall, mix, phase } = m;
  for b in 0..count_of(wide, 20, 34) {
    let top = peak[b];
    let smooth = power[b];
    let distance = fall[b];
    for n in 0..SLOTS {
      let now = gain[b * SLOTS + n];
      top *= 0.76592833836465f32;
      if (now > top) {
        top = now;
      }
      smooth += 0.25f32 * (now - smooth);
      distance += 0.25f32 * (top - now - distance);
      let scaled = 1.5f32 * distance;
      gain = gain.with(b * SLOTS + n, if (scaled > smooth) { smooth / scaled } else { 1.0f32 });
    }
    peak = peak.with(b, top);
    power = power.with(b, smooth);
    fall = fall.with(b, distance);
  }
  return (Memory { split_re: split_re, split_im: split_im, delay_re: delay_re, delay_im: delay_im, links_re: links_re, links_im: links_im, peak: peak, power: power, fall: fall, mix: mix, phase: phase }, gain);
}

// Move the last slots of each line of `width` slots to its start.
function shifted(own line: f32[], count: i32, width: i32): f32[] {
  let keep = width - SLOTS;
  for k in 0..count {
    for j in 0..keep {
      line = line.with(k * width + j, line[k * width + SLOTS + j]);
    }
  }
  return line;
}

function appended(own line: f32[], x: [f32]): f32[] {
  for k in 0..SUBBANDS {
    for n in 0..SLOTS {
      line = line.with(k * DELAY + 14 + n, x[k * SLOTS + n]);
    }
  }
  return line;
}

function cleared(own line: f32[], from: i32): f32[] {
  for i in from..line.len() {
    line = line.with(i, 0.0f32);
  }
  return line;
}

struct Chain { out: Signal, links_re: f32[], links_im: f32[] }

// One subband of the all-pass chain. `slope` decreases the gain of the links at higher frequencies.
function chained(own c: Chain, delay_re: [f32], delay_im: [f32], k: i32, constant: i32, kernel: Kernel, slope: f32, gain: [f32], band: i32): Chain {
  let Chain { out, links_re, links_im } = c;
  let Signal { re, im } = out;
  let turn_re = kernel.turn_re[constant];
  let turn_im = kernel.turn_im[constant];
  for n in 0..SLOTS {
    let dre = delay_re[k * DELAY + 12 + n];
    let dim = delay_im[k * DELAY + 12 + n];
    let x = dre * turn_re - dim * turn_im;
    let y = dre * turn_im + dim * turn_re;
    for link in 0..3 {
      let g = LINK_GAINS[link] * slope;
      let line = (3 * k + link) * LINK;
      let lre = links_re[line + n + 2 - link];
      let lim = links_im[line + n + 2 - link];
      let qre = kernel.links_re[3 * constant + link];
      let qim = kernel.links_im[3 * constant + link];
      let next_x = lre * qre - lim * qim - g * x;
      let next_y = lre * qim + lim * qre - g * y;
      links_re = links_re.with(line + n + 5, x + g * next_x);
      links_im = links_im.with(line + n + 5, y + g * next_y);
      x = next_x;
      y = next_y;
    }
    let scale = gain[band * SLOTS + n];
    re = re.with(k * SLOTS + n, scale * x);
    im = im.with(k * SLOTS + n, scale * y);
  }
  return Chain { out: Signal { re: re, im: im }, links_re: links_re, links_im: links_im };
}

function delayed(own out: f32[], line: [f32], k: i32, slots: i32, gain: [f32], band: i32): f32[] {
  for n in 0..SLOTS {
    out = out.with(k * SLOTS + n, line[k * DELAY + 14 - slots + n] * gain[band * SLOTS + n]);
  }
  return out;
}

// `top` is the first subband above the SBR range. The filters above it hold no signal.
function decorrelated(s: Signal, own m: Memory, k: Kernel, wide: boolean, top: i32): (Memory, Signal) {
  let (ducked, gain) = transients(s, m, wide);
  let Memory { split_re, split_im, delay_re, delay_im, links_re, links_im, peak, power, fall, mix, phase } = ducked;
  delay_re = appended(shifted(cleared(delay_re, top * DELAY), SUBBANDS, DELAY), s.re);
  delay_im = appended(shifted(cleared(delay_im, top * DELAY), SUBBANDS, DELAY), s.im);
  links_re = shifted(cleared(links_re, 3 * top * LINK), 150, LINK);
  links_im = shifted(cleared(links_im, 3 * top * LINK), 150, LINK);
  let map = band_map(wide);
  let filtered_count = count_of(wide, 30, 50);
  let cutoff = count_of(wide, 10, 32);
  let c = Chain { out: Signal { re: floats(SUBBANDS * SLOTS), im: floats(SUBBANDS * SLOTS) }, links_re: links_re, links_im: links_im };
  for band in 0..filtered_count {
    let slope = 1.0f32 - 0.05f32 * ((band - cutoff) as f32);
    slope = if (slope > 1.0f32) { 1.0f32 } else if (slope < 0.0f32) { 0.0f32 } else { slope };
    c = chained(c, delay_re, delay_im, band, count_of(wide, 0, 50) + band, k, slope, gain, map[band]);
  }
  let Chain { out, links_re: next_re, links_im: next_im } = c;
  let Signal { re, im } = out;
  for band in filtered_count..map.len() {
    let slots = if (band < count_of(wide, 42, 62)) { 14 } else { 1 };
    re = delayed(re, delay_re, band, slots, gain, map[band]);
    im = delayed(im, delay_im, band, slots, gain, map[band]);
  }
  let next = Memory { split_re: split_re, split_im: split_im, delay_re: delay_re, delay_im: delay_im, links_re: next_re, links_im: next_im, peak: peak, power: power, fall: fall, mix: mix, phase: phase };
  return (next, Signal { re: re, im: im });
}
```

## Mixing

The parameters of a frame can have another resolution than its hybrid subbands.
`remapped` changes a row of parameters to the resolution of the subbands.
A change of that resolution also maps the matrices of the last envelope, and it clears the filters.

```fern
<<*>>=
// 17 phase bands have the borders of 34 bands, and 5 have the borders of 10.
function remapped(rows: [i32], row: i32, bands: i32, wide: boolean, b: i32): i32 {
  let at = row * ROW;
  let coded_wide = bands == 34 || bands == 17;
  if (bands == 10 || bands == 5) {
    return rows[at + (if (wide) { TO_34_FROM_10[b] } else { b / 2 })];
  }
  if (coded_wide == wide) {
    return rows[at + b];
  }
  if (wide) {
    return (rows[at + TO_34_FROM_20[2 * b]] + rows[at + TO_34_FROM_20[2 * b + 1]]) / 2;
  }
  let sum = 0;
  for i in 1..TO_20_FROM_34[5 * b] + 1 {
    sum += rows[at + TO_20_FROM_34[5 * b + i]];
  }
  return sum / TO_20_FROM_34[5 * b];
}

function converted(mix: [f32], wide: boolean): f32[] {
  let out = floats(8 * ROW);
  for element in 0..8 {
    let at = element * ROW;
    for b in 0..count_of(wide, 20, 34) {
      if (wide) {
        out = out.with(at + b, 0.5f32 * (mix[at + TO_34_FROM_20[2 * b]] + mix[at + TO_34_FROM_20[2 * b + 1]]));
      } else {
        let sum = 0.0f32;
        for i in 1..TO_20_FROM_34[5 * b] + 1 {
          sum += mix[at + TO_20_FROM_34[5 * b + i]];
        }
        out = out.with(at + b, sum / (TO_20_FROM_34[5 * b] as f32));
      }
    }
  }
  return out;
}

// Smooth a phase value over three envelopes, and give its cosine and sine.
function smoothed(older: i32, old: i32, now: i32): (f32, f32) {
  let step = PI / 4.0;
  let re = 0.25 * (older as f64 * step).cos() + 0.5 * (old as f64 * step).cos() + (now as f64 * step).cos();
  let im = 0.25 * (older as f64 * step).sin() + 0.5 * (old as f64 * step).sin() + (now as f64 * step).sin();
  let size = (re * re + im * im).sqrt();
  return ((re / size) as f32, (im / size) as f32);
}

// The matrix of one envelope for each parameter band.
function target(header: Header, p: Params, e: i32, k: Kernel, wide: boolean, own phase: i32[]): (i32[], f32[]) {
  let mix = floats(8 * ROW);
  let first = if (header.coherence_mode < 3) { 0 } else { 46 };
  let quantizer = if (header.fine) { 30 } else { 7 };
  for b in 0..count_of(wide, 20, 34) {
    let iid = remapped(p.iid, e, header.intensity_bands, wide, b);
    let icc = remapped(p.icc, e, header.coherence_bands, wide, b);
    let at = ((first + quantizer + iid) * 8 + icc) * 4;
    for element in 0..4 {
      mix = mix.with(element * ROW + b, k.mix[at + element]);
    }
    if (p.phases && b < count_of(wide, 11, 17)) {
      let ipd = remapped(p.ipd, e, header.phase_bands, wide, b);
      let opd = remapped(p.opd, e, header.phase_bands, wide, b);
      let (ire, iim) = smoothed(phase[b], phase[PHASE_ROW + b], ipd);
      let (ore, oim) = smoothed(phase[2 * PHASE_ROW + b], phase[3 * PHASE_ROW + b], opd);
      phase = phase.with(b, phase[PHASE_ROW + b]).with(PHASE_ROW + b, ipd);
      phase = phase.with(2 * PHASE_ROW + b, phase[3 * PHASE_ROW + b]).with(3 * PHASE_ROW + b, opd);
      let dre = ore * ire + oim * iim;
      let dim = oim * ire - ore * iim;
      for element in 0..4 {
        let value = mix[element * ROW + b];
        let right = (element & 1) == 1;
        mix = mix.with(element * ROW + b, value * (if (right) { dre } else { ore }));
        mix = mix.with((element + 4) * ROW + b, value * (if (right) { dim } else { oim }));
      }
    }
  }
  return (phase, mix);
}

// True for a subband with a negative centre frequency.
function mirrored(wide: boolean, k: i32): boolean {
  return if (wide) { k >= 9 && k <= 11 } else { k <= 1 };
}

struct Pair { left: Signal, right: Signal }

// Mix the slots `from` to `to` of subband `k`. The matrix moves from `old` to `new` in equal steps.
function mixed(own pair: Pair, k: i32, b: i32, old: [f32], new: [f32], from: i32, to: i32, phases: boolean, sign: f32): Pair {
  let Pair { left, right } = pair;
  let Signal { re: lre, im: lim } = left;
  let Signal { re: rre, im: rim } = right;
  let step = 1.0f32 / ((to - from) as f32);
  let h0 = old[b];
  let h1 = old[ROW + b];
  let h2 = old[2 * ROW + b];
  let h3 = old[3 * ROW + b];
  let d0 = (new[b] - h0) * step;
  let d1 = (new[ROW + b] - h1) * step;
  let d2 = (new[2 * ROW + b] - h2) * step;
  let d3 = (new[3 * ROW + b] - h3) * step;
  for n in k * SLOTS + from..k * SLOTS + to {
    h0 += d0;
    h1 += d1;
    h2 += d2;
    h3 += d3;
    let sre = lre[n];
    let sim = lim[n];
    let dre = rre[n];
    let dim = rim[n];
    lre = lre.with(n, h0 * sre + h2 * dre);
    lim = lim.with(n, h0 * sim + h2 * dim);
    rre = rre.with(n, h1 * sre + h3 * dre);
    rim = rim.with(n, h1 * sim + h3 * dim);
    if (phases) {
      let part = sign * ((n - k * SLOTS - from + 1) as f32) * step;
      let g0 = sign * old[4 * ROW + b] + (new[4 * ROW + b] - old[4 * ROW + b]) * part;
      let g1 = sign * old[5 * ROW + b] + (new[5 * ROW + b] - old[5 * ROW + b]) * part;
      let g2 = sign * old[6 * ROW + b] + (new[6 * ROW + b] - old[6 * ROW + b]) * part;
      let g3 = sign * old[7 * ROW + b] + (new[7 * ROW + b] - old[7 * ROW + b]) * part;
      lre = lre.with(n, lre[n] - (g0 * sim + g2 * dim));
      lim = lim.with(n, lim[n] + (g0 * sre + g2 * dre));
      rre = rre.with(n, rre[n] - (g1 * sim + g3 * dim));
      rim = rim.with(n, rim[n] + (g1 * sre + g3 * dre));
    }
  }
  return Pair { left: Signal { re: lre, im: lim }, right: Signal { re: rre, im: rim } };
}

function changed(own m: Memory, wide: boolean): Memory {
  let Memory { split_re, split_im, delay_re: _, delay_im: _, links_re: _, links_im: _, peak: _, power: _, fall: _, mix, phase: _ } = m;
  return new_memory(split_re, split_im, converted(mix, wide));
}

function with_input(own m: Memory, x: Signal): Memory {
  let Memory { split_re, split_im, delay_re, delay_im, links_re, links_im, peak, power, fall, mix, phase } = m;
  return Memory { split_re: split_input(split_re, x.re), split_im: split_input(split_im, x.im), delay_re: delay_re, delay_im: delay_im, links_re: links_re, links_im: links_im, peak: peak, power: power, fall: fall, mix: mix, phase: phase };
}

// Make the two channels of a frame. `x` holds 64 QMF subbands for each of 38 slots, and `top` is the first empty subband.
pub function apply(own s: Stereo, k: Kernel, x: Signal, top: i32): (Stereo, Signal, Signal) {
  if (!s.started) {
    return (Stereo { ...s, fresh: false }, x, x);
  }
  if (!s.fresh) {
    s = held(s);
  }
  let Stereo { started, fresh: _, wide, wide_before, header, params: p, memory } = s;
  if (wide != wide_before) {
    memory = changed(memory, wide);
  }
  let m = with_input(memory, x);
  let signal = analysis(x, m, k, wide);
  let map = band_map(wide);
  let (next, other) = decorrelated(signal, m, k, wide, top + map.len() - 64);
  let pair = Pair { left: signal, right: other };
  let Memory { split_re, split_im, delay_re, delay_im, links_re, links_im, peak, power, fall, mix, phase } = next;
  for e in 0..p.envelopes {
    let (history, goal) = target(header, p, e + 1, k, wide, phase);
    phase = history;
    let from = p.borders[e];
    let to = p.borders[e + 1];
    if (to > from) {
      for band in 0..map.len() {
        pair = mixed(pair, band, map[band], mix, goal, from, to, p.phases, if (mirrored(wide, band)) { -1.0f32 } else { 1.0f32 });
      }
    }
    mix = goal;
  }
  let Pair { left, right } = pair;
  let count = x.re.len();
  let l = Signal { re: joined(left.re, wide, floats(count)), im: joined(left.im, wide, floats(count)) };
  let r = Signal { re: joined(right.re, wide, floats(count)), im: joined(right.im, wide, floats(count)) };
  let kept = Memory { split_re: split_re, split_im: split_im, delay_re: delay_re, delay_im: delay_im, links_re: links_re, links_im: links_im, peak: peak, power: power, fall: fall, mix: mix, phase: phase };
  return (Stereo { started: started, fresh: false, wide: wide, wide_before: wide, header: header, params: p, memory: kept }, l, r);
}
```
