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

HE-AAC v1 decodes with spectral band replication (SBR), as `std/audio/aac/sbr` describes.
The output rate is then two times the core rate. Each raw data block gives 2048 samples for each channel.

A configuration that signals SBR uses it from the first frame.
An ADTS stream, and a configuration that does not tell, use SBR when the first frame contains SBR data.
The decoder ignores SBR data that starts in a later frame. It also ignores SBR data when the configuration signals no SBR.
Parametric stereo, SBR with 960-sample frames, and coupling channel elements in an SBR stream are unsupported.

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

struct Element { kind: i32, tag: i32, channel: i32 }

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

// `sbr_mode` is 1 when the decoder applies SBR, 0 when it does not, and -1 until the first frame tells.
// `replicas` holds the SBR state of each element, and `core` holds the core output of a block when SBR is on.
pub opaque struct Decoder { config: config.Config, order: i32[], delay: f32[], scratch: dsp.Scratch, shapes: i32[], seed: u32, elements: Element[], held: Held[], sbr_mode: i32, locked: boolean, replicas: sbr.Element[], core: f32[] }

pub struct Frame { sample_rate: i32, channels: i32, channel_config: i32, frames: i32, bytes_read: i32, samples: f32[] }

pub struct Decoded { sample_rate: i32, channels: i32, channel_config: i32, samples: f32[] }

// `last` is the index of the last channel element of the block, -2 for a coupling channel element, and -1 before the first.
struct Run { config: config.Config, order: i32[], reader: bits.Reader, work: dsp.Work, shapes: i32[], seed: u32, elements: Element[], seen: i32[], program: i32[], channels: i32, count: i32, first: boolean, out_at: i32, protected: boolean, crc: u32, pending: Pending[], couplings: Coupling[], held: Held[], sbr_mode: i32, locked: boolean, replicas: sbr.Element[], core: f32[], last: i32 }

pub function create(c: config.Config, limits: audio.Limits): Result[Decoder, audio.AudioError] {
  let canonical = config.canonical(c)?;
  if (c != canonical) {
    return Err(audio.Header);
  }
  let _ = audio.sample_count(c.frame_size, c.channels, limits)?;
  if (limits.max_input_bytes < 0) {
    return Err(audio.Limit);
  }
  return Ok(Decoder { config: canonical, order: order(canonical)?, delay: dsp.zeros(c.channels * 1024), scratch: dsp.create(), shapes: audio.zeros(c.channels), seed: 523124044u32, elements: [], held: [], sbr_mode: canonical.sbr, locked: false, replicas: [], core: dsp.zeros(c.channels * 1024) });
}

pub function (decoder: Decoder) configuration(): config.Config {
  return decoder.config;
}

pub function (own decoder: Decoder) reset(): Decoder {
  let Decoder { config, order, delay, scratch, shapes, seed, elements, held, sbr_mode, locked, replicas, core } = decoder;
  for i in 0..delay.len() {
    delay = delay.with(i, 0.0f32);
  }
  for i in 0..shapes.len() {
    shapes = shapes.with(i, 0);
  }
  return Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: 523124044u32, elements: [], held: [], sbr_mode: config.sbr, locked: false, replicas: [], core: core };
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
    run = Run { ...run, elements: run.elements.append(Element { kind: kind, tag: tag, channel: first_channel }) };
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

function synthesize(own run: Run, own shaped: ics.Channel, p: Pending): Result[Run, audio.AudioError] {
  let at = p.at;
  let previous = run.shapes[at];
  if (run.sbr_mode != 1) {
    let work = dsp.synth(shaped.coefficients, run.work, run.config.frame_size, run.order[at], run.config.channels, run.out_at, shaped.info.sequence, shaped.info.shape, previous)?;
    return Ok(Run { ...run, work: work, shapes: run.shapes.with(at, shaped.info.shape) });
  }
  let output = run.work.pcm;
  let core = run.core;
  run = Run { ...run, core: [], work: dsp.Work { ...run.work, pcm: core } };
  let work = dsp.synth(shaped.coefficients, run.work, run.config.frame_size, run.order[at], run.config.channels, 0, shaped.info.sequence, shaped.info.shape, previous)?;
  let dsp.Work { delay, scratch, pcm } = work;
  return replicate(Run { ...run, core: pcm, work: dsp.Work { delay: delay, scratch: scratch, pcm: output }, shapes: run.shapes.with(at, shaped.info.shape) }, p);
}

// Make the SBR state of each element up to `index`.
function replicas_to(own replicas: sbr.Element[], elements: [Element], index: i32, rate: i32): sbr.Element[] {
  while (replicas.len() <= index) {
    replicas = replicas.append(sbr.create(elements[replicas.len()].kind, rate));
  }
  return replicas;
}

function element_index(elements: [Element], kind: i32, tag: i32): i32 {
  for i in 0..elements.len() {
    if (elements[i].kind == kind && elements[i].tag == tag) {
      return i;
    }
  }
  return -1;
}

// Apply SBR to the core output of one channel and write its 2048 samples to the interleaved output.
function replicate(own run: Run, p: Pending): Result[Run, audio.AudioError] {
  let index = element_index(run.elements, p.kind, p.tag);
  let channels = run.config.channels;
  let replicas = replicas_to(run.replicas, run.elements, index, 2 * run.config.sample_rate);
  let pcm = run.work.pcm;
  run = Run { ...run, replicas: [], work: dsp.Work { ...run.work, pcm: [] } };
  while (pcm.len() < run.out_at + 2048 * channels) {
    pcm = pcm.append(0.0f32);
  }
  let e = replicas[index];
  replicas = replicas.with(index, sbr.idle());
  let out = run.order[p.at];
  let (next, written) = sbr.apply(e, p.side, run.core, out, pcm, run.out_at + out, channels)?;
  return Ok(Run { ...run, replicas: replicas.with(index, next), work: dsp.Work { ...run.work, pcm: written } });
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
  run = checked(input, Run { ...run, reader: end, seed: seed, last: -2 }, start, 192)?;
  return Ok(Run { ...run, couplings: run.couplings.append(Coupling { tag: tag as i32, point: point, targets: list, channel: channel, gains: values, stride: stride }) });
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
  if (run.sbr_mode == 1 && couplings.len() > 0) {
    return Err(audio.Unsupported);
  }
  let pending = run.pending;
  run = Run { ...run, couplings: couplings, held: held, pending: [] };
  for p in pending {
    let before = couple(owned(p.channel), run.couplings, p, BEFORE_TNS, grid);
    let after = couple(ics.shape(before, grid)?, run.couplings, p, AFTER_TNS, grid);
    run = independent(synthesize(run, after, p)?, outputs, p)?;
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
    let (_, extension) = bits.read(input, reader, 4)?;
    if (extension == 13u32 || extension == 14u32) {
      run = replication(input, reader, count, extension == 14u32, run)?;
    }
  }
  return Ok(Run { ...run, reader: bits.skip(input, reader, count * 8)? });
}

// Read an SBR extension of `count` bytes for the last channel element, as FFmpeg does.
// SBR found after the first frame of a stream that did not signal it is ignored.
function replication(input: [u8], reader: bits.Reader, count: i32, crc: boolean, own run: Run): Result[Run, audio.AudioError] {
  if (run.last == -2 || run.config.frame_size == 960 && run.sbr_mode != 0) {
    return Err(audio.Unsupported);
  }
  if (run.last < 0 || run.sbr_mode == 0 || run.sbr_mode == -1 && run.locked) {
    return Ok(run);
  }
  let index = run.last;
  let replicas = replicas_to(run.replicas, run.elements, index, 2 * run.config.sample_rate);
  run = Run { ...run, replicas: [] };
  let e = replicas[index];
  replicas = replicas.with(index, sbr.idle());
  let next = sbr.read(input, reader, count, crc, e)?;
  return Ok(Run { ...run, sbr_mode: 1, replicas: replicas.with(index, next) });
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
  return Ok(Run { ...run, reader: bits.align(input, run.reader)? });
}

function begin(own decoder: Decoder, own output: f32[], at: i32, blocks: i32, limits: audio.Limits): Result[Run, audio.AudioError] {
  let count = audio.sample_count(decoder.config.frame_size * blocks, decoder.config.channels, limits)?;
  if (output.len() < count) {
    return Err(audio.Buffer);
  }
  let Decoder { config, order, delay, scratch, shapes, seed, elements, held, sbr_mode, locked, replicas, core } = decoder;
  return Ok(Run { config: config, order: order, reader: bits.Reader { at: at, bit: 0 }, work: dsp.Work { delay: delay, scratch: scratch, pcm: output }, shapes: shapes, seed: seed, elements: elements, seen: [], program: [], channels: 0, count: 0, first: false, out_at: 0, protected: false, crc: 65535u32, pending: [], couplings: [], held: held, sbr_mode: sbr_mode, locked: locked, replicas: replicas, core: core, last: -1 });
}

// `frames` counts core samples. With SBR, the frame has two times as many at two times the rate.
function finish(own run: Run, frames: i32, bytes: i32): (Decoder, Frame) {
  let Run { config, order, reader, work, shapes, seed, elements, seen, program, channels, count, first, out_at, protected, crc, pending, couplings, held, sbr_mode, locked, replicas, core, last } = run;
  let dsp.Work { delay, scratch, pcm } = work;
  let factor = if (sbr_mode == 1) { 2 } else { 1 };
  let decoder = Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: seed, elements: elements, held: held, sbr_mode: sbr_mode, locked: true, replicas: replicas, core: core };
  let frame = Frame { sample_rate: factor * config.sample_rate, channels: config.channels, channel_config: config.channel_config, frames: factor * frames, bytes_read: bytes, samples: pcm };
  return (decoder, frame);
}

// The output samples of a core frame of `frames` samples, as far as the decoder knows before it decodes.
function output_count(decoder: Decoder, frames: i32, limits: audio.Limits): Result[i32, audio.AudioError] {
  return audio.sample_count(if (decoder.sbr_mode == 1) { 2 * frames } else { frames }, decoder.config.channels, limits);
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
  let count = output_count(decoder, decoder.config.frame_size, limits)?;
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
  let factor = if (run.sbr_mode == 1) { 2 } else { 1 };
  return Ok(Run { ...run, out_at: (block_no + 1) * factor * 1024 * header.config.channels });
}

pub function (own decoder: Decoder) decode_adts_into(input: [u8], at: i32, own output: f32[], limits: audio.Limits): Result[(Decoder, Frame), audio.AudioError] {
  let header = config.adts(input, at, limits)?;
  if (header.bytes > input.len() - at) {
    return Err(audio.Truncated);
  }
  let format = config.follows(header.config, decoder.config);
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
  let frames = if (format == decoder.config && decoder.sbr_mode == 1) { 2048 } else { 1024 };
  let count = audio.sample_count(frames * header.blocks, format.channels, limits)?;
  return decoder.decode_adts_into(input, at, dsp.zeros(count), limits);
}

// Check cumulative PCM budgets and format consistency at each ADTS frame.
// fern-lint: allow cyclomatic-complexity
pub function decode(input: [u8], limits: audio.Limits): Result[Decoded, audio.AudioError] {
  audio.check_input(input, limits)?;
  let header = config.adts(input, 0, limits)?;
  let decoder = create(header.config, limits)?;
  let samples: f32[] = [];
  let rate = 0;
  let at = 0;
  while (at < input.len()) {
    let current = config.adts(input, at, limits)?;
    if (config.follows(current.config, header.config) != header.config) {
      return Err(audio.Unsupported);
    }
    let count = output_count(decoder, current.blocks * 1024, limits)?;
    if (count > limits.max_samples - samples.len()) {
      return Err(audio.Limit);
    }
    let (next, frame) = decoder.decode_adts(input, at, limits)?;
    decoder = next;
    if (frame.samples.len() > limits.max_samples - samples.len()) {
      return Err(audio.Limit);
    }
    rate = frame.sample_rate;
    for sample in frame.samples {
      samples = samples.append(sample);
    }
    at += frame.bytes_read;
  }
  return Ok(Decoded { sample_rate: rate, channels: header.config.channels, channel_config: header.config.channel_config, samples: samples });
}
```
