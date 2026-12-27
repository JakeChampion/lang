# Native AAC-LC packet decoder

This module decodes AAC-LC raw access units and ADTS frames to interleaved float PCM.
A raw access unit holds 1024 or 960 samples per channel, as its configuration gives. An ADTS frame holds 1024 samples per raw data block.
It supports long and grouped short windows, spectral codebooks, escape values, pulse data, stereo tools, noise substitution, and temporal noise shaping.

The declared channel configuration bounds decoder state and scratch storage.
Interleaved output uses WAVE speaker order for the declared AAC channel configuration.
Configuration 7 places its extra front pair after the back pair.

Packet methods consume the decoder on error. The caller can create a new decoder from its retained configuration.
The reusable-buffer methods retain storage beyond the valid output prefix.
ADTS configuration changes reset overlap state before the new format is decoded.

Channel configuration 0 takes its layout from a program configuration element, as `std/audio/aac/config` describes.
Each element of a raw data block must then match an element of that layout by kind and tag. The elements can come in any order.

A raw data block can contain a program configuration element.
For configuration 0, it must give the layout of the configuration.
For another configuration, it must describe the declared layout in the section order of that layout.
Its element tags must match the tags of the elements in the stream.

A fill element with an SBR payload makes the stream HE-AAC, and `std/audio/aac/sbr` decodes the payload.
From the first SBR payload, each raw data block gives 2048 samples per channel at twice the core rate.
That payload must come in the first raw data block of its frame.
An AudioSpecificConfig with explicit SBR signalling upsamples from the first frame.

A channel element with no SBR payload in a block, such as an LFE element, is upsampled with no high band.
The SBR payload of a one-channel stream can hold parametric stereo, which makes the stream HE-AAC v2.
From the first such payload, each frame has two channels, left and right. The channel configuration of the frame stays 1.
That payload must also come in the first raw data block of its frame.
An AudioSpecificConfig with explicit parametric stereo signalling gives two channels from the first frame.
When SBR or parametric stereo makes a frame larger, the `_into` methods extend an output array that is too short.
`decode` returns `Unsupported` when the sample rate or the channel count changes in the stream.

A coupling channel element adds its channel to the channels of single channel elements and channel pairs.
A dependent coupling channel adds its spectrum before or after temporal noise shaping, with a gain for each band.
An independent coupling channel adds its output after the transform, with one gain.

The decoder applies coupling at the end of each raw data block, in the order of the coupling channel tags.
A coupled element that the block does not contain is ignored, and an LFE element is never coupled.
Two coupling channel elements with one tag in one block are a `Header` error.
The CRC of a protected ADTS frame covers the first 192 bits of each coupling channel element.

Protected ADTS frames verify the header CRC and the CRC of each raw data block, and a mismatch returns `Checksum`.
The CRC covers the first 192 bits of each single-channel and LFE element, and each complete data element.
For a channel pair, it covers the first 192 bits and the first 128 bits of the second channel.
Fill elements are outside the CRC.
This module is available under MPL-2.0. See `licenses/aac/NOTICE.txt`.

```fern
<<*>>=
// Derived from Project Symphonia's AAC decoder.
// Copyright (c) 2019-2023 The Project Symphonia Developers.
// Previous author: Kostya Shishkov <kostya.shiskov@gmail.com>.
// This Source Code Form is subject to the Mozilla Public License, v. 2.0.
// See licenses/aac/MPL-2.0.txt or https://mozilla.org/MPL/2.0/.

import "std/audio/aac/bits";
import "std/audio/aac/config";
import "std/audio/aac/dsp";
import "std/audio/aac/ics";
import "std/audio/aac/sbr";
import "std/audio/aac/stereo";
import "std/audio/aac/tables";
import "std/audio/pcm" as audio;

struct Element { kind: i32, tag: i32, channel: i32, sbr: sbr.Element }

const ELEMENT_STARTS: i32[] = [0, 0, 1, 2, 4, 7, 10, 14, 19];

const ELEMENT_KINDS: i32[] = [0, 1, 0, 1, 0, 1, 0, 0, 1, 1, 0, 1, 1, 3, 0, 1, 1, 1, 3];

// The program configuration section of each element: front 0, side 1, back 2, LFE 3.
const ELEMENT_SECTIONS: i32[] = [0, 0, 0, 0, 0, 0, 2, 0, 0, 2, 0, 0, 2, 3, 0, 0, 0, 2, 3];

// A decoded channel waits in `Pending` until the end of its raw data block, where coupling applies.
struct Pending { kind: i32, tag: i32, side: i32, at: i32, channel: ics.Channel }

// `select` holds the bits cc_l and cc_r of a channel pair, and 2 for a single channel element.
struct Target { kind: i32, tag: i32, select: i32 }

// `point` is BEFORE_TNS, AFTER_TNS or AFTER_IMDCT. `gains` holds `stride` values for each gain element list.
struct Coupling { tag: i32, point: i32, targets: Target[], channel: ics.Channel, gains: f32[], stride: i32 }

// The window shape and the overlap of a coupling channel, kept from one block to the next.
struct Held { tag: i32, shape: i32, work: dsp.Work }

const BEFORE_TNS: i32 = 0;

const AFTER_TNS: i32 = 1;

const AFTER_IMDCT: i32 = 2;

const GAIN_SCALES: f32[] = [1.0905077326652577f32, 1.189207115002721f32, 1.4142135623730951f32, 2.0f32];

// `upsampled` is set from the first SBR payload of the stream, or from an explicit SBR configuration.
// `stereo` is set from the first parametric stereo data, or from an explicit configuration of it.
pub opaque struct Decoder { config: config.Config, order: i32[], delay: f32[], scratch: dsp.Scratch, shapes: i32[], seed: u32, elements: Element[], held: Held[], upsampled: boolean, stereo: boolean, kernel: sbr.Kernel }

pub struct Frame { sample_rate: i32, channels: i32, channel_config: i32, frames: i32, bytes_read: i32, samples: f32[] }

pub struct Decoded { sample_rate: i32, channels: i32, channel_config: i32, samples: f32[] }

// `last` is the element index of the last channel element of the block: -1 before the first, and -2 after a coupling channel element.
struct Run { config: config.Config, order: i32[], reader: bits.Reader, work: dsp.Work, shapes: i32[], seed: u32, elements: Element[], seen: i32[], program: i32[], channels: i32, count: i32, first: boolean, out_at: i32, protected: boolean, crc: u32, pending: Pending[], couplings: Coupling[], held: Held[], upsampled: boolean, stereo: boolean, kernel: sbr.Kernel, last: i32, limits: audio.Limits }

pub function create(c: config.Config, limits: audio.Limits): Result[Decoder, audio.AudioError] {
  let canonical = config.canonical(c)?;
  if (c != canonical) {
    return Err(audio.Header);
  }
  let _ = audio.sample_count(c.frame_size, c.output_channels(), limits)?;
  if (limits.max_input_bytes < 0) {
    return Err(audio.Limit);
  }
  let kernel = if (canonical.stereo) { sbr.with_stereo_kernel(sbr.kernel()) } else if (canonical.sbr) { sbr.kernel() } else { sbr.empty_kernel() };
  return Ok(Decoder { config: canonical, order: order(canonical)?, delay: dsp.zeros(c.channels * 1024), scratch: dsp.create(), shapes: audio.zeros(c.channels), seed: 523124044u32, elements: [], held: [], upsampled: canonical.sbr, stereo: canonical.stereo, kernel: kernel });
}

pub function (decoder: Decoder) configuration(): config.Config {
  return decoder.config;
}

pub function (own decoder: Decoder) reset(): Decoder {
  let Decoder { config, order, delay, scratch, shapes, seed, elements, held, upsampled, stereo, kernel } = decoder;
  for i in 0..delay.len() {
    delay = delay.with(i, 0.0f32);
  }
  for i in 0..shapes.len() {
    shapes = shapes.with(i, 0);
  }
  return Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: 523124044u32, elements: [], held: [], upsampled: config.sbr, stereo: config.stereo, kernel: kernel };
}

// The first channel of the layout element with this kind and tag, in layout order.
function layout_channel(layout: i32[], kind: i32, tag: i32): Result[i32, audio.AudioError] {
  let channel = 0;
  for e in layout {
    if ((e >> 4 & 3) == kind && (e & 15) == tag) {
      return Ok(channel);
    }
    channel += if ((e >> 4 & 3) == 1) { 2 } else { 1 };
  }
  return Err(audio.Header);
}

function expected_element(config: i32, index: i32): i32 {
  if (config < 1 || config > 7 || index < 0) {
    return -1;
  }
  if (index >= ELEMENT_STARTS[config + 1] - ELEMENT_STARTS[config]) {
    return -1;
  }
  return ELEMENT_KINDS[ELEMENT_STARTS[config] + index];
}

function output_channel(config: i32, channel: i32): i32 {
  if (config <= 2) {
    return channel;
  }
  if (channel < 3) {
    return if (channel == 0) { 2 } else { channel - 1 };
  }
  if (config <= 5) {
    return channel;
  }
  if (config == 6) {
    return if (channel == 5) { 3 } else { channel + 1 };
  }
  if (channel == 7) {
    return 3;
  }
  return if (channel < 5) { channel + 3 } else { channel - 1 };
}

// Give the output channel of each decoded channel.
function order(c: config.Config): Result[i32[], audio.AudioError] {
  if (c.channel_config == 0) {
    return config.speakers(c.layout);
  }
  let out: i32[] = [];
  for channel in 0..c.channels {
    out = out.append(output_channel(c.channel_config, channel));
  }
  return Ok(out);
}

// Check implicit channel placement and element identity together.
// fern-lint: allow cyclomatic-complexity
function element(own run: Run, kind: i32, tag: i32): Result[(Run, i32), audio.AudioError] {
  let index = -1;
  for i in 0..run.elements.len() {
    if (run.elements[i].kind == kind && run.elements[i].tag == tag) {
      index = i;
    }
  }
  if (index < 0) {
    if (!run.first) {
      return Err(audio.Header);
    }
    index = run.elements.len();
    let first_channel = run.channels;
    if (run.config.channel_config == 0) {
      first_channel = layout_channel(run.config.layout, kind, tag)?;
    } else if (kind != expected_element(run.config.channel_config, index)) {
      return Err(audio.Header);
    } else if (index < run.program.len() && (run.program[index] & 15) != tag) {
      return Err(audio.Unsupported);
    }
    run = Run { ...run, elements: run.elements.append(Element { kind: kind, tag: tag, channel: first_channel, sbr: sbr.create(kind, 2 * run.config.sample_rate) }) };
  }
  for used in run.seen {
    if (used == index) {
      return Err(audio.Header);
    }
  }
  let channel = run.elements[index].channel;
  let count = if (kind == 1) { 2 } else { 1 };
  if (channel + count > run.config.channels || run.channels + count > run.config.channels) {
    return Err(audio.Header);
  }
  return Ok((Run { ...run, seen: run.seen.append(index), channels: run.channels + count, last: index }, channel));
}

function synthesize(own run: Run, own shaped: ics.Channel, at: i32): Result[Run, audio.AudioError] {
  let previous = run.shapes[at];
  let work = dsp.synth(shaped.coefficients, run.work, run.config.frame_size, run.order[at], run.config.channels, run.out_at, shaped.info.sequence, shaped.info.shape, previous)?;
  return Ok(Run { ...run, work: work, shapes: run.shapes.with(at, shaped.info.shape) });
}

function checked(input: [u8], own run: Run, from: bits.Reader, max: i32): Result[Run, audio.AudioError] {
  if (!run.protected) {
    return Ok(run);
  }
  return Ok(Run { ...run, crc: bits.crc(input, from, run.reader, max, run.crc)? });
}

function single(input: [u8], own run: Run, kind: i32): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (b1, tag) = bits.read(input, run.reader, 4)?;
  let (next, channel) = element(Run { ...run, reader: b1 }, kind, tag as i32)?;
  let (end, value, seed) = ics.decode(input, next.reader, None, config.grid(next.config), next.seed, None, [])?;
  run = checked(input, Run { ...next, reader: end, seed: seed }, start, 192)?;
  return Ok(Run { ...run, pending: run.pending.append(Pending { kind: kind, tag: tag as i32, side: 0, at: channel, channel: value }) });
}

// Keep common-window stereo flags beside channel-pair decode.
// fern-lint: allow cyclomatic-complexity
function pair(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (b1, tag) = bits.read(input, run.reader, 4)?;
  let (b2, common_window) = bits.read(input, b1, 1)?;
  let (next, channel) = element(Run { ...run, reader: b2 }, 1, tag as i32)?;
  run = next;
  let common: Option[ics.Info] = None;
  let mask = stereo.Mask { kind: 0, bands: [] };
  if (common_window != 0u32) {
    let (b3, info) = ics.info(input, run.reader, config.grid(run.config))?;
    let (b4, value) = stereo.read(input, b3, info, config.grid(run.config))?;
    run = Run { ...run, reader: b4 };
    common = Some(info);
    mask = value;
  }
  let (b5, left, seed1) = ics.decode(input, run.reader, common, config.grid(run.config), run.seed, None, [])?;
  let other = if (common_window != 0u32) { Some(left) } else { None };
  let (b6, right, seed2) = ics.decode(input, b5, common, config.grid(run.config), seed1, other, mask.bands)?;
  run = checked(input, checked(input, Run { ...run, reader: b6, seed: seed2 }, start, 192)?, b5, 128)?;
  if (common_window != 0u32) {
    let (l, r) = stereo.apply(left, right, mask, config.grid(run.config))?;
    return Ok(Run { ...run, pending: run.pending.append(Pending { kind: 1, tag: tag as i32, side: 0, at: channel, channel: l }).append(Pending { kind: 1, tag: tag as i32, side: 1, at: channel + 1, channel: r }) });
  }
  return Ok(Run { ...run, pending: run.pending.append(Pending { kind: 1, tag: tag as i32, side: 0, at: channel, channel: left }).append(Pending { kind: 1, tag: tag as i32, side: 1, at: channel + 1, channel: right }) });
}

function data_element(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (b1, _) = bits.read(input, run.reader, 4)?;
  let (b2, aligned) = bits.read(input, b1, 1)?;
  let (b3, size) = bits.read(input, b2, 8)?;
  let reader = b3;
  let count = size as i32;
  if (size == 255u32) {
    let (next, extra) = bits.read(input, reader, 8)?;
    reader = next;
    count += extra as i32;
  }
  if (aligned != 0u32) {
    reader = bits.align(input, reader)?;
  }
  return checked(input, Run { ...run, reader: bits.skip(input, reader, count * 8)? }, start, 0);
}

function same_layout(c: config.Config, elements: Element[], found: i32[]): boolean {
  if (c.channel_config == 0) {
    return found == c.layout;
  }
  let config = c.channel_config;
  if (config < 1 || config > 7 || found.len() != ELEMENT_STARTS[config + 1] - ELEMENT_STARTS[config]) {
    return false;
  }
  for i in 0..found.len() {
    let at = ELEMENT_STARTS[config] + i;
    if (found[i] >> 4 != ELEMENT_SECTIONS[at] * 4 + ELEMENT_KINDS[at]) {
      return false;
    }
    if (i < elements.len() && elements[i].tag != (found[i] & 15)) {
      return false;
    }
  }
  return true;
}

function program(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (end, found) = config.program(input, run.reader)?;
  if (!same_layout(run.config, run.elements, found)) {
    return Err(audio.Unsupported);
  }
  return checked(input, Run { ...run, reader: end, program: found }, start, 0);
}

// Read the coupled elements and count the gain element lists that they need.
function targets(input: [u8], reader: bits.Reader): Result[(bits.Reader, Target[], i32), audio.AudioError] {
  let (b1, more) = bits.read(input, reader, 3)?;
  reader = b1;
  let out: Target[] = [];
  let lists = 0;
  for _ in 0..more as i32 + 1 {
    let (b2, cpe) = bits.read(input, reader, 1)?;
    let (b3, tag) = bits.read(input, b2, 4)?;
    reader = b3;
    let select = 2;
    if (cpe != 0u32) {
      let (b4, value) = bits.read(input, b3, 2)?;
      reader = b4;
      select = value as i32;
    }
    out = out.append(Target { kind: cpe as i32, tag: tag as i32, select: select });
    lists += if (select == 3) { 2 } else { 1 };
  }
  return Ok((reader, out, lists));
}

function gain_value(scale: f32, t: i32): f32 {
  return (scale as f64).pow(-(t as f64)) as f32;
}

// Read one gain for each band that is not zero, as deltas from the previous gain.
// With `sign`, the low bit of a gain is its sign. A zero delta keeps the previous gain and its sign.
function band_gains(input: [u8], reader: bits.Reader, sign: boolean, scale: f32, books: [i32], own out: f32[]): Result[(bits.Reader, f32[]), audio.AudioError] {
  let gain = 0;
  let cache = 1.0f32;
  for book in books {
    if (book != 0) {
      let (next, value) = bits.huffman(input, reader, 0)?;
      reader = next;
      if (value != 60) {
        gain += value - 60;
        let t = gain;
        let s = 1.0f32;
        if (sign) {
          s = if ((t & 1) != 0) { -1.0f32 } else { 1.0f32 };
          t >>= 1;
        }
        cache = gain_value(scale, t) * s;
      }
    }
    out = out.append(if (book != 0) { cache } else { 0.0f32 });
  }
  return Ok((reader, out));
}

// Read the gain element lists. The first list is a gain of 1.
// A later list gives one common gain, or a gain for each band when the coupling is before the transform.
function gains(input: [u8], reader: bits.Reader, point: i32, sign: boolean, scale: f32, books: [i32], lists: i32): Result[(bits.Reader, f32[]), audio.AudioError] {
  let out: f32[] = [];
  for list in 0..lists {
    let common = true;
    let cache = 1.0f32;
    if (list > 0 && point != AFTER_IMDCT) {
      let (next, flag) = bits.read(input, reader, 1)?;
      reader = next;
      common = flag != 0u32;
    }
    if (list > 0 && common) {
      let (next, value) = bits.huffman(input, reader, 0)?;
      reader = next;
      cache = gain_value(scale, value - 60);
    }
    if (point == AFTER_IMDCT) {
      out = out.append(cache);
    } else if (common) {
      for book in books {
        out = out.append(if (book != 0) { cache } else { 0.0f32 });
      }
    } else {
      let (next, values) = band_gains(input, reader, sign, scale, books, out)?;
      reader = next;
      out = values;
    }
  }
  return Ok((reader, out));
}

// A coupling channel element adds its spectrum or its output to the channels of other elements.
// The decoder applies it at the end of the raw data block.
function coupling(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (b1, tag) = bits.read(input, run.reader, 4)?;
  let (b2, independent) = bits.read(input, b1, 1)?;
  let (b3, list, lists) = targets(input, b2)?;
  let (b4, domain) = bits.read(input, b3, 1)?;
  let (b5, sign) = bits.read(input, b4, 1)?;
  let (b6, scale) = bits.read(input, b5, 2)?;
  let point = if (independent != 0u32) { AFTER_IMDCT } else { domain as i32 };
  for c in run.couplings {
    if (c.tag == tag as i32) {
      return Err(audio.Header);
    }
  }
  let (b7, channel, seed) = ics.decode(input, b6, None, config.grid(run.config), run.seed, None, [])?;
  let stride = if (point == AFTER_IMDCT) { 1 } else { channel.books.len() };
  let (end, values) = gains(input, b7, point, sign != 0u32, GAIN_SCALES[scale as i32], channel.books, lists)?;
  run = checked(input, Run { ...run, reader: end, seed: seed }, start, 192)?;
  return Ok(Run { ...run, last: -2, couplings: run.couplings.append(Coupling { tag: tag as i32, point: point, targets: list, channel: channel, gains: values, stride: stride }) });
}

// Give the gain element list of each coupling of this channel, in the order of the coupled elements.
// A channel pair with neither cc_l nor cc_r set uses one list for both channels.
function lists(c: Coupling, p: Pending): i32[] {
  let out: i32[] = [];
  let index = 0;
  for t in c.targets {
    if (t.kind == p.kind && t.tag == p.tag) {
      if (t.select != 1) {
        if (p.side == 0) {
          out = out.append(index);
        }
        if (t.select != 0) {
          index += 1;
        }
      }
      if (t.select != 2) {
        if (p.side == 1) {
          out = out.append(index);
        }
        index += 1;
      }
    } else {
      index += if (t.select == 3) { 2 } else { 1 };
    }
  }
  return out;
}

// Add the gained spectrum of a coupling channel, band by band, with its own window grouping.
function dependent(own values: f32[], c: Coupling, list: i32, grid: tables.Grid): f32[] {
  let i = c.channel.info;
  let bands = tables.bands(grid, i.sequence == 2);
  let width = tables.window(grid, true);
  for group in 0..i.groups.len() - 1 {
    for sfb in 0..i.max_sfb {
      let band = group * i.max_sfb + sfb;
      if (c.channel.books[band] != 0) {
        let gain = c.gains[list * c.stride + band];
        for window in i.groups[group]..i.groups[group + 1] {
          for at in window * width + tables.BANDS[bands.start + sfb]..window * width + tables.BANDS[bands.start + sfb + 1] {
            values = values.with(at, values[at] + gain * c.channel.coefficients[at]);
          }
        }
      }
    }
  }
  return values;
}

// Apply the couplings at one point to a channel, in the order of the coupling channel tags.
function couple(own channel: ics.Channel, couplings: [Coupling], p: Pending, point: i32, grid: tables.Grid): ics.Channel {
  let ics.Channel { info, books, scales, coefficients, filters } = channel;
  for tag in 0..16 {
    for c in couplings {
      if (c.tag == tag && c.point == point) {
        for list in lists(c, p) {
          coefficients = dependent(coefficients, c, list, grid);
        }
      }
    }
  }
  return ics.Channel { info: info, books: books, scales: scales, coefficients: coefficients, filters: filters };
}

// Add the gained output of each coupling after the transform to the output channel.
function independent(own run: Run, outputs: [f32[]], p: Pending): Result[Run, audio.AudioError] {
  let channels = run.config.channels;
  let out = run.order[p.at];
  for tag in 0..16 {
    for k in 0..run.couplings.len() {
      let c = run.couplings[k];
      if (c.tag == tag && c.point == AFTER_IMDCT) {
        for list in lists(c, p) {
          let gain = c.gains[list];
          let pcm = run.work.pcm;
          run = Run { ...run, work: dsp.Work { ...run.work, pcm: [] } };
          for i in 0..run.config.frame_size {
            let at = run.out_at + i * channels + out;
            let value = pcm[at] + gain * outputs[k][i];
            if (!value.is_finite()) {
              return Err(audio.Sample);
            }
            pcm = pcm.with(at, value);
          }
          run = Run { ...run, work: dsp.Work { ...run.work, pcm: pcm } };
        }
      }
    }
  }
  return Ok(run);
}

// Keep the window shape of each coupling channel, and transform a coupling channel that couples after the transform.
function hold(own held: Held[], c: Coupling, frame: i32): Result[(Held[], f32[]), audio.AudioError] {
  let index = held.len();
  for k in 0..held.len() {
    if (held[k].tag == c.tag) {
      index = k;
    }
  }
  if (index == held.len()) {
    held = held.append(Held { tag: c.tag, shape: 0, work: dsp.Work { delay: dsp.zeros(1024), scratch: dsp.create(), pcm: dsp.zeros(frame) } });
  }
  let Held { tag, shape, work } = held[index];
  let info = c.channel.info;
  if (c.point == AFTER_IMDCT) {
    work = dsp.synth(c.channel.coefficients, work, frame, 0, 1, 0, info.sequence, info.shape, shape)?;
  }
  let output = if (c.point == AFTER_IMDCT) { work.pcm } else { [] };
  return Ok((held.with(index, Held { tag: tag, shape: info.shape, work: work }), output));
}

function owned(c: ics.Channel): ics.Channel {
  return ics.Channel { info: c.info, books: c.books, scales: c.scales, coefficients: c.coefficients, filters: c.filters };
}

// Shape each coupling channel first, then couple, shape and transform each channel in turn.
function flush(own run: Run): Result[Run, audio.AudioError] {
  let grid = config.grid(run.config);
  let couplings: Coupling[] = [];
  let outputs: f32[][] = [];
  let held = run.held;
  for c in run.couplings {
    let shaped = Coupling { ...c, channel: ics.shape(owned(c.channel), grid)? };
    let (next, output) = hold(held, shaped, run.config.frame_size)?;
    held = next;
    outputs = outputs.append(output);
    couplings = couplings.append(shaped);
  }
  let pending = run.pending;
  run = Run { ...run, couplings: couplings, held: held, pending: [] };
  for p in pending {
    let before = couple(owned(p.channel), run.couplings, p, BEFORE_TNS, grid);
    let after = couple(ics.shape(before, grid)?, run.couplings, p, AFTER_TNS, grid);
    run = independent(synthesize(run, after, p.at)?, outputs, p)?;
  }
  return Ok(run);
}

function fill(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let (b1, size) = bits.read(input, run.reader, 4)?;
  let reader = b1;
  let count = size as i32;
  if (size == 15u32) {
    let (next, extra) = bits.read(input, reader, 8)?;
    reader = next;
    count += extra as i32 - 1;
  }
  if (count > 0) {
    run = extension_payload(input, run, reader, count)?;
  }
  return Ok(Run { ...run, reader: bits.skip(input, reader, count * 8)? });
}

// Extension type 13 is an SBR payload, and 14 is an SBR payload with a CRC. The decoder skips the other types.
function extension_payload(input: [u8], own run: Run, at: bits.Reader, count: i32): Result[Run, audio.AudioError] {
  let (payload, extension) = bits.read(input, at, 4)?;
  if (extension != 13u32 && extension != 14u32) {
    return Ok(run);
  }
  return replicate(input, upsample_from(run)?, payload, count, extension == 14u32);
}

// The first SBR payload of a stream doubles the output frame. It must come in the first raw data block of a frame.
function upsample_from(own run: Run): Result[Run, audio.AudioError] {
  if (run.upsampled) {
    return Ok(run);
  }
  if (run.config.frame_size != 1024) {
    return Err(audio.Unsupported);
  }
  if (run.out_at != 0) {
    return Err(audio.Unsupported);
  }
  return Ok(Run { ...run, upsampled: true, kernel: sbr.kernel() });
}

// Decode an SBR payload into the state of the channel element before it.
function replicate(input: [u8], own run: Run, payload: bits.Reader, count: i32, crc: boolean): Result[Run, audio.AudioError] {
  if (run.last == -2) {
    return Err(audio.Unsupported);
  }
  if (run.last < 0 || run.elements[run.last].kind == 3) {
    return Err(audio.Header);
  }
  let elements = run.elements;
  run = Run { ...run, elements: [] };
  let e = elements[run.last];
  elements = elements.with(run.last, Element { ...e, sbr: sbr.create(e.kind, 0) });
  let held_state = e.sbr;
  let state = sbr.read_payload(input, payload, count, crc, held_state)?;
  let wide = state.is_stereo();
  run = Run { ...run, elements: elements.with(run.last, Element { ...e, sbr: state }) };
  return if (wide) { widen_from(run) } else { Ok(run) };
}

// The first parametric stereo data of a stream gives the output a second channel.
// The core must have one channel, and the data must come in the first raw data block of a frame.
function widen_from(own run: Run): Result[Run, audio.AudioError] {
  if (run.stereo) {
    return Ok(run);
  }
  if (run.config.channels != 1) {
    return Err(audio.Header);
  }
  if (run.out_at != 0) {
    return Err(audio.Unsupported);
  }
  return Ok(Run { ...run, stereo: true, kernel: sbr.with_stereo_kernel(run.kernel) });
}

function output_channels(run: Run): i32 {
  return if (run.stereo) { 2 } else { run.config.channels };
}

// Extend the output array to `frames` samples of each channel, within the limits.
function extended(own pcm: f32[], frames: i32, channels: i32, limits: audio.Limits): Result[f32[], audio.AudioError] {
  let count = audio.sample_count(frames, channels, limits)?;
  for _ in pcm.len()..count {
    pcm = pcm.append(0.0f32);
  }
  return Ok(pcm);
}

function places(order: [i32], channel: i32, kind: i32): i32[] {
  return if (kind == 1) { [order[channel], order[channel + 1]] } else { [order[channel]] };
}

// Read the core output of every channel, then write the upsampled output over it.
function upsample(own run: Run): Result[Run, audio.AudioError] {
  let channels = run.config.channels;
  let outputs_each = output_channels(run);
  let wide = run.stereo;
  let base = run.out_at;
  let elements = run.elements;
  let pcm = run.work.pcm;
  run = Run { ...run, elements: [], work: dsp.Work { ...run.work, pcm: [] } };
  pcm = extended(pcm, base / outputs_each + 2048, outputs_each, run.limits)?;
  for i in 0..elements.len() {
    let e = elements[i];
    elements = elements.with(i, Element { ...e, sbr: sbr.create(e.kind, 0) });
    let state = e.sbr;
    let count = if (e.kind == 1) { 2 } else { 1 };
    for side in 0..count {
      state = sbr.load(state, side, pcm, base + run.order[e.channel + side], channels)?;
    }
    elements = elements.with(i, Element { ...e, sbr: state });
  }
  for i in 0..elements.len() {
    let e = elements[i];
    elements = elements.with(i, Element { ...e, sbr: sbr.create(e.kind, 0) });
    let outputs = if (wide) { [0, 1] } else { places(run.order, e.channel, e.kind) };
    let held_state = e.sbr;
    if (wide) {
      held_state = sbr.with_stereo(held_state);
    }
    let (state, out) = sbr.apply(held_state, run.kernel, pcm, base, outputs_each, outputs)?;
    pcm = out;
    elements = elements.with(i, Element { ...e, sbr: state });
  }
  return Ok(Run { ...run, elements: elements, work: dsp.Work { ...run.work, pcm: pcm } });
}

// Dispatch the fixed three-bit raw-data-block element identifiers.
// fern-lint: allow cyclomatic-complexity
function step(input: [u8], own run: Run): Result[(Run, boolean), audio.AudioError] {
  if (run.count >= 64) {
    return Err(audio.Limit);
  }
  let (reader, kind) = bits.read(input, run.reader, 3)?;
  run = Run { ...run, reader: reader, count: run.count + 1 };
  match (kind) {
    0u32 => {
      return Ok((single(input, run, 0)?, false));
    },
    1u32 => {
      return Ok((pair(input, run)?, false));
    },
    2u32 => {
      return Ok((coupling(input, run)?, false));
    },
    3u32 => {
      return Ok((single(input, run, 3)?, false));
    },
    4u32 => {
      return Ok((data_element(input, run)?, false));
    },
    5u32 => {
      return Ok((program(input, run)?, false));
    },
    6u32 => {
      return Ok((fill(input, run)?, false));
    },
    _ => {
      return Ok((run, true));
    }
  }
}

function block(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  run = Run { ...run, first: run.elements.len() == 0, seen: [], program: [], channels: 0, count: 0, pending: [], couplings: [], last: -1 };
  while (true) {
    let (next, end) = step(input, run)?;
    run = next;
    if (end) {
      break;
    }
  }
  if (run.channels != run.config.channels || run.seen.len() != run.elements.len()) {
    return Err(audio.Header);
  }
  run = flush(run)?;
  if (run.upsampled) {
    run = upsample(run)?;
  }
  return Ok(Run { ...run, reader: bits.align(input, run.reader)? });
}

// The samples of one channel for one raw data block: 2048 once SBR upsamples the stream.
function block_frames(decoder: Decoder): i32 {
  return if (decoder.upsampled) { 2 * decoder.config.frame_size } else { decoder.config.frame_size };
}

function begin(own decoder: Decoder, own output: f32[], at: i32, blocks: i32, limits: audio.Limits): Result[Run, audio.AudioError] {
  let count = audio.sample_count(decoder.config.frame_size * blocks, decoder.config.channels, limits)?;
  if (output.len() < count) {
    return Err(audio.Buffer);
  }
  let Decoder { config, order, delay, scratch, shapes, seed, elements, held, upsampled, stereo, kernel } = decoder;
  return Ok(Run { config: config, order: order, reader: bits.Reader { at: at, bit: 0 }, work: dsp.Work { delay: delay, scratch: scratch, pcm: output }, shapes: shapes, seed: seed, elements: elements, seen: [], program: [], channels: 0, count: 0, first: false, out_at: 0, protected: false, crc: 65535u32, pending: [], couplings: [], held: held, upsampled: upsampled, stereo: stereo, kernel: kernel, last: -1, limits: limits });
}

// `frames` counts core samples. An upsampled stream gives twice as many at twice the rate.
function finish(own run: Run, frames: i32, bytes: i32): (Decoder, Frame) {
  let channels_out = output_channels(run);
  let Run { config, order, reader, work, shapes, seed, elements, seen, program, channels, count, first, out_at, protected, crc, pending, couplings, held, upsampled, stereo, kernel, last, limits } = run;
  let dsp.Work { delay, scratch, pcm } = work;
  let decoder = Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: seed, elements: elements, held: held, upsampled: upsampled, stereo: stereo, kernel: kernel };
  let factor = if (upsampled) { 2 } else { 1 };
  let frame = Frame { sample_rate: factor * config.sample_rate, channels: channels_out, channel_config: config.channel_config, frames: factor * frames, bytes_read: bytes, samples: pcm };
  return (decoder, frame);
}

pub function (own decoder: Decoder) decode_packet_into(input: [u8], own output: f32[], limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  audio.check_input(input, limits)?;
  let run = block(input, begin(decoder, output, 0, 1, limits)?)?;
  if (bits.left(input, run.reader) != 0i64) {
    return Err(audio.Header);
  }
  let frames = run.config.frame_size;
  return Ok(finish(run, frames, input.len()));
}

pub function (own decoder: Decoder) decode_packet(input: [u8], limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  let count = audio.sample_count(block_frames(decoder), if (decoder.stereo) { 2 } else { decoder.config.channels }, limits)?;
  return decoder.decode_packet_into(input, dsp.zeros(count), limits);
}

function word(bytes: [u8], at: i32): i32 {
  return bytes[at] as i32 << 8 | bytes[at + 1] as i32;
}

// A single-block frame carries one CRC over the header and the block.
// A multi-block frame checks the header CRC here and carries a CRC after each block.
function protect(bytes: [u8], header: config.Adts, own run: Run): Result[Run, audio.AudioError] {
  if (!header.protected) {
    return Ok(run);
  }
  let span = header.header_bytes - 2;
  let value = bits.crc(bytes, bits.create(), bits.Reader { at: span, bit: 0 }, 0, 65535u32)?;
  if (header.blocks == 1) {
    return Ok(Run { ...run, protected: true, crc: value });
  }
  if (value != word(bytes, span) as u32) {
    return Err(audio.Checksum);
  }
  return Ok(Run { ...run, protected: true });
}

// A protected multi-block header gives the offset of each block after the first.
function placed(bytes: [u8], header: config.Adts, own run: Run, block_no: i32): Result[Run, audio.AudioError] {
  if (header.protected && block_no > 0 && run.reader.at != header.header_bytes + word(bytes, 5 + 2 * block_no)) {
    return Err(audio.Header);
  }
  return Ok(run);
}

function verify(bytes: [u8], header: config.Adts, own run: Run): Result[Run, audio.AudioError] {
  if (!header.protected) {
    return Ok(run);
  }
  if (header.blocks == 1) {
    if (run.crc != word(bytes, 7) as u32) {
      return Err(audio.Checksum);
    }
    return Ok(run);
  }
  let (reader, stored) = bits.read(bytes, run.reader, 16)?;
  if (run.crc != stored) {
    return Err(audio.Checksum);
  }
  return Ok(Run { ...run, reader: reader, crc: 65535u32 });
}

function adts_block(bytes: [u8], header: config.Adts, own run: Run, block_no: i32): Result[Run, audio.AudioError] {
  run = verify(bytes, header, block(bytes, placed(bytes, header, run, block_no)?)?)?;
  let frames = if (run.upsampled) { 2048 } else { 1024 };
  return Ok(Run { ...run, out_at: (block_no + 1) * frames * output_channels(run) });
}

pub function (own decoder: Decoder) decode_adts_into(input: [u8], at: i32, own output: f32[], limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  let header = config.adts(input, at, limits)?;
  let format = config.follows(header.config, decoder.config);
  return decode_frame_into(decoder, input, at, header, format, output, limits);
}

function decode_frame_into(own decoder: Decoder, input: [u8], at: i32, header: config.Adts, format: config.Config, own output: f32[], limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  if (header.bytes > input.len() - at) {
    return Err(audio.Truncated);
  }
  if (format != decoder.config) {
    decoder = create(format, limits)?;
  }
  let bytes = input[at:at + header.bytes];
  let run = protect(bytes, header, begin(decoder, output, header.header_bytes, header.blocks, limits)?)?;
  for block_no in 0..header.blocks {
    run = adts_block(bytes, header, run, block_no)?;
  }
  if (bits.left(bytes, run.reader) != 0i64) {
    return Err(audio.Header);
  }
  return Ok(finish(run, 1024 * header.blocks, header.bytes));
}

pub function (own decoder: Decoder) decode_adts(input: [u8], at: i32, limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  let header = config.adts(input, at, limits)?;
  let format = config.follows(header.config, decoder.config);
  return decode_frame(decoder, input, at, header, format, limits);
}

function decode_frame(own decoder: Decoder, input: [u8], at: i32, header: config.Adts, format: config.Config, limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  let frames = if (format == decoder.config && decoder.upsampled) { 2048 } else { 1024 };
  let count = audio.sample_count(frames * header.blocks, format.channels, limits)?;
  return decode_frame_into(decoder, input, at, header, format, dsp.zeros(count), limits);
}

// Check cumulative PCM budgets and format consistency at each ADTS frame.
// fern-lint: allow cyclomatic-complexity
pub function decode(input: [u8], limits: audio.Limits): Result[Decoded, audio.AudioError] {
  audio.check_input(input, limits)?;
  let header = config.adts(input, 0, limits)?;
  let decoder = create(header.config, limits)?;
  let samples: f32[] = [];
  let rate = 0;
  let channels = 0;
  let at = 0;
  while (at < input.len()) {
    let current = if (at == 0) { header } else { config.adts(input, at, limits)? };
    if (config.follows(current.config, header.config) != header.config) {
      return Err(audio.Unsupported);
    }
    let count = audio.sample_count(current.blocks * 1024, header.config.channels, limits)?;
    if (count > limits.max_samples - samples.len()) {
      return Err(audio.Limit);
    }
    let (next, frame) = decode_frame(decoder, input, at, current, header.config, limits)?;
    decoder = next;
    if (rate != 0 && (frame.sample_rate != rate || frame.channels != channels)) {
      return Err(audio.Unsupported);
    }
    rate = frame.sample_rate;
    channels = frame.channels;
    let produced = frame.frames * frame.channels;
    if (produced > limits.max_samples - samples.len()) {
      return Err(audio.Limit);
    }
    for i in 0..produced {
      samples = samples.append(frame.samples[i]);
    }
    at += frame.bytes_read;
  }
  return Ok(Decoded { sample_rate: rate, channels: channels, channel_config: header.config.channel_config, samples: samples });
}
```
