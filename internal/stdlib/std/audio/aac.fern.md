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
A raw data block can contain coupling-channel elements, as `std/audio/aac/couple` describes.
The decoder synthesizes the channels of a block after its end element, so a coupling-channel element can come before or after its targets.
HE-AAC is an explicit unsupported case.

Protected ADTS frames verify the header CRC and the CRC of each raw data block, and a mismatch returns `Checksum`.
The CRC covers the first 192 bits of each single-channel, coupling-channel and LFE element, and each complete data element.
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
import "std/audio/aac/couple";
import "std/audio/aac/dsp";
import "std/audio/aac/ics";
import "std/audio/aac/stereo";
import "std/audio/aac/tables";
import "std/audio/pcm" as audio;

struct Element { kind: i32, tag: i32, channel: i32 }

// A channel element of the current block that waits for synthesis after the end element.
struct Pending { pair: boolean, tag: i32, channel: i32, left: ics.Channel, right: Option[ics.Channel] }

// The overlap state of an independent coupling-channel element.
struct Overlap { tag: i32, delay: f32[], shape: i32 }

const ELEMENT_STARTS: i32[] = [0, 0, 1, 2, 4, 7, 10, 14, 19];

const ELEMENT_KINDS: i32[] = [0, 1, 0, 1, 0, 1, 0, 0, 1, 1, 0, 1, 1, 3, 0, 1, 1, 1, 3];

// The program configuration section of each element: front 0, side 1, back 2, LFE 3.
const ELEMENT_SECTIONS: i32[] = [0, 0, 0, 0, 0, 0, 2, 0, 0, 2, 0, 0, 2, 3, 0, 0, 0, 2, 3];

pub opaque struct Decoder { config: config.Config, order: i32[], delay: f32[], scratch: dsp.Scratch, shapes: i32[], seed: u32, elements: Element[], overlaps: Overlap[] }

pub struct Frame { sample_rate: i32, channels: i32, channel_config: i32, frames: i32, bytes_read: i32, samples: f32[] }

pub struct Decoded { sample_rate: i32, channels: i32, channel_config: i32, samples: f32[] }

struct Run { config: config.Config, order: i32[], reader: bits.Reader, work: dsp.Work, shapes: i32[], seed: u32, elements: Element[], overlaps: Overlap[], pending: Pending[], couplings: couple.Coupling[], seen: i32[], program: i32[], channels: i32, count: i32, first: boolean, out_at: i32, protected: boolean, crc: u32 }

pub function create(c: config.Config, limits: audio.Limits): Result[Decoder, audio.AudioError] {
  let canonical = config.canonical(c)?;
  if (c != canonical) {
    return Err(audio.Header);
  }
  let _ = audio.sample_count(c.frame_size, c.channels, limits)?;
  if (limits.max_input_bytes < 0) {
    return Err(audio.Limit);
  }
  return Ok(Decoder { config: canonical, order: order(canonical)?, delay: dsp.zeros(c.channels * 1024), scratch: dsp.create(), shapes: audio.zeros(c.channels), seed: 523124044u32, elements: [], overlaps: [] });
}

pub function (decoder: Decoder) configuration(): config.Config {
  return decoder.config;
}

pub function (own decoder: Decoder) reset(): Decoder {
  let Decoder { config, order, delay, scratch, shapes, seed, elements, overlaps } = decoder;
  for i in 0..delay.len() {
    delay = delay.with(i, 0.0f32);
  }
  for i in 0..shapes.len() {
    shapes = shapes.with(i, 0);
  }
  return Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: 523124044u32, elements: [], overlaps: [] };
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
  return Ok((Run { ...run, seen: run.seen.append(index), channels: run.channels + count }, channel));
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
  return Ok(Run { ...run, pending: run.pending.append(Pending { pair: false, tag: tag as i32, channel: channel, left: value, right: None }) });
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
    return Ok(Run { ...run, pending: run.pending.append(Pending { pair: true, tag: tag as i32, channel: channel, left: l, right: Some(r) }) });
  }
  return Ok(Run { ...run, pending: run.pending.append(Pending { pair: true, tag: tag as i32, channel: channel, left: left, right: Some(right) }) });
}

function coupling(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  let start = run.reader;
  let (end, value, seed) = couple.read(input, run.reader, config.grid(run.config), run.seed)?;
  for c in run.couplings {
    if (c.tag == value.tag) {
      return Err(audio.Header);
    }
  }
  run = checked(input, Run { ...run, reader: end, seed: seed }, start, 192)?;
  return Ok(Run { ...run, couplings: run.couplings.append(value) });
}

// Apply the dependent couplings around noise shaping. Side 0 is the first channel of the element.
function prepared(own channel: ics.Channel, couplings: [couple.Coupling], pair: boolean, tag: i32, side: i32, grid: tables.Grid): Result[ics.Channel, audio.AudioError] {
  if (couplings.len() == 0) {
    return ics.shape(channel, grid);
  }
  let ics.Channel { info, books, scales, coefficients, filters } = channel;
  let before = couple.dependent(coefficients, couplings, couple.BEFORE_TNS, pair, tag, side, grid);
  let shaped = ics.shape(ics.Channel { info: info, books: books, scales: scales, coefficients: before, filters: filters }, grid)?;
  let ics.Channel { info: i2, books: b2, scales: s2, coefficients: c2, filters: f2 } = shaped;
  let after = couple.dependent(c2, couplings, couple.AFTER_TNS, pair, tag, side, grid);
  return Ok(ics.Channel { info: i2, books: b2, scales: s2, coefficients: after, filters: f2 });
}

// Synthesize an independent coupling channel and add it to the output of each target channel.
function independent(own run: Run, c: couple.Coupling, targets: [Pending]): Result[Run, audio.AudioError] {
  let at = -1;
  for i in 0..run.overlaps.len() {
    if (run.overlaps[i].tag == c.tag) {
      at = i;
    }
  }
  if (at < 0) {
    at = run.overlaps.len();
    run = Run { ...run, overlaps: run.overlaps.append(Overlap { tag: c.tag, delay: dsp.zeros(1024), shape: 0 }) };
  }
  let frame = run.config.frame_size;
  let info = c.channel.info;
  let state = run.overlaps[at];
  let synthesized = dsp.synth(c.channel.coefficients, dsp.Work { delay: state.delay, scratch: run.work.scratch, pcm: dsp.zeros(frame) }, frame, 0, 1, 0, info.sequence, info.shape, state.shape)?;
  let dsp.Work { delay, scratch, pcm: signal } = synthesized;
  let channels = run.config.channels;
  let output = run.work.pcm;
  for p in targets {
    let sides = if (p.pair) { 2 } else { 1 };
    for side in 0..sides {
      let place = run.order[p.channel + side];
      for list in couple.lists(c, p.pair, p.tag, side) {
        let gain = c.gains[list * c.width];
        for i in 0..frame {
          let index = run.out_at + i * channels + place;
          output = output.with(index, output[index] + gain * signal[i]);
        }
      }
    }
  }
  let work = dsp.Work { delay: run.work.delay, scratch: scratch, pcm: output };
  return Ok(Run { ...run, work: work, overlaps: run.overlaps.with(at, Overlap { tag: c.tag, delay: delay, shape: info.shape }) });
}

// Synthesize each channel of the block, then add the independent couplings in tag order.
function render(own run: Run): Result[Run, audio.AudioError] {
  let pending = run.pending;
  let couplings = run.couplings;
  run = Run { ...run, pending: [], couplings: [] };
  let grid = config.grid(run.config);
  for p in pending {
    run = synthesize(run, prepared(p.left, couplings, p.pair, p.tag, 0, grid)?, p.channel)?;
    if let Some(right) = p.right {
      run = synthesize(run, prepared(right, couplings, p.pair, p.tag, 1, grid)?, p.channel + 1)?;
    }
  }
  for t in 0..16 {
    for c in couplings {
      if (c.tag == t && c.point == couple.AFTER_SYNTHESIS) {
        run = independent(run, c, pending)?;
      }
    }
  }
  return Ok(run);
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
      return Err(audio.Unsupported);
    }
  }
  return Ok(Run { ...run, reader: bits.skip(input, reader, count * 8)? });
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
    7u32 => {
      return Ok((run, true));
    },
    _ => {
      return Err(audio.Unsupported);
    }
  }
}

function block(input: [u8], own run: Run): Result[Run, audio.AudioError] {
  run = Run { ...run, first: run.elements.len() == 0, seen: [], program: [], channels: 0, count: 0 };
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
  let rendered = render(run)?;
  return Ok(Run { ...rendered, reader: bits.align(input, rendered.reader)? });
}

function begin(own decoder: Decoder, own output: f32[], at: i32, blocks: i32, limits: audio.Limits): Result[Run, audio.AudioError] {
  let count = audio.sample_count(decoder.config.frame_size * blocks, decoder.config.channels, limits)?;
  if (output.len() < count) {
    return Err(audio.Buffer);
  }
  let Decoder { config, order, delay, scratch, shapes, seed, elements, overlaps } = decoder;
  return Ok(Run { config: config, order: order, reader: bits.Reader { at: at, bit: 0 }, work: dsp.Work { delay: delay, scratch: scratch, pcm: output }, shapes: shapes, seed: seed, elements: elements, overlaps: overlaps, pending: [], couplings: [], seen: [], program: [], channels: 0, count: 0, first: false, out_at: 0, protected: false, crc: 65535u32 });
}

function finish(own run: Run, frames: i32, bytes: i32): (Decoder, Frame) {
  let Run { config, order, reader, work, shapes, seed, elements, overlaps, pending, couplings, seen, program, channels, count, first, out_at, protected, crc } = run;
  let dsp.Work { delay, scratch, pcm } = work;
  let decoder = Decoder { config: config, order: order, delay: delay, scratch: scratch, shapes: shapes, seed: seed, elements: elements, overlaps: overlaps };
  let frame = Frame { sample_rate: config.sample_rate, channels: config.channels, channel_config: config.channel_config, frames: frames, bytes_read: bytes, samples: pcm };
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
  let count = audio.sample_count(decoder.config.frame_size, decoder.config.channels, limits)?;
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
  return Ok(Run { ...run, out_at: (block_no + 1) * 1024 * header.config.channels });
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
  let count = audio.sample_count(1024 * header.blocks, format.channels, limits)?;
  return decoder.decode_adts_into(input, at, dsp.zeros(count), limits);
}

// Check cumulative PCM budgets and format consistency at each ADTS frame.
// fern-lint: allow cyclomatic-complexity
pub function decode(input: [u8], limits: audio.Limits): Result[Decoded, audio.AudioError] {
  audio.check_input(input, limits)?;
  let header = config.adts(input, 0, limits)?;
  let decoder = create(header.config, limits)?;
  let samples: f32[] = [];
  let at = 0;
  while (at < input.len()) {
    let current = config.adts(input, at, limits)?;
    if (config.follows(current.config, header.config) != header.config) {
      return Err(audio.Unsupported);
    }
    let count = audio.sample_count(current.blocks * 1024, header.config.channels, limits)?;
    if (count > limits.max_samples - samples.len()) {
      return Err(audio.Limit);
    }
    let (next, frame) = decoder.decode_adts(input, at, limits)?;
    decoder = next;
    for sample in frame.samples {
      samples = samples.append(sample);
    }
    at += frame.bytes_read;
  }
  return Ok(Decoded { sample_rate: header.config.sample_rate, channels: header.config.channels, channel_config: header.config.channel_config, samples: samples });
}
```
