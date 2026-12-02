# AAC configuration and ADTS headers

This module reads MPEG-4 AudioSpecificConfig and ADTS frame boundaries.
It identifies AAC-LC with 1024 or 960 samples per raw data block and declared channel layouts.
The `frameLengthFlag` of an AudioSpecificConfig selects 960 samples. An ADTS frame always holds 1024 samples per block.
Unsupported profiles return an explicit error.

An AudioSpecificConfig can signal SBR with object type 5 or with a sync extension. The SBR rate must be two times the core rate.
The `sbr` field records the signal. An ADTS header does not signal SBR, so the decoder finds SBR in the first frame.
Parametric stereo, signalled by object type 29 or by a PS sync extension, is unsupported.

Channel configuration 0 takes its layout from a program configuration element.
The AudioSpecificConfig holds that element after its three flags.
An ADTS stream holds it as the first element of the first raw data block.
A later ADTS frame of configuration 0 has no layout of its own.
`follows` gives that frame the layout of the current configuration.

The front section can hold one single channel and two pairs, and the side section can hold one pair.
The first front pair is front left and right. The second is front left and right of centre, as in configuration 7.
The back section can hold one pair and one single channel, and the LFE section can hold one channel.
Each element then has one WAVE speaker position, and output is in WAVE speaker order.
Any other layout is unsupported.

ADTS headers expose protection and raw-data-block counts.
Header inspection does not verify a transport CRC or decode spectral data.
This module is available under MPL-2.0. See `licenses/aac/NOTICE.txt`.

```fern
<<*>>=
// Copyright (c) 2019-2023 The Project Symphonia Developers.
// This Source Code Form is subject to the Mozilla Public License, v. 2.0.
// See licenses/aac/MPL-2.0.txt or https://mozilla.org/MPL/2.0/.

import "std/audio/aac/bits";
import "std/audio/aac/tables";
import "std/audio/pcm";
import "core/cmp";

// `sample_rate` and `frame_size` are those of the AAC-LC core.
// `sbr` is 1 when the configuration signals SBR, 0 when it signals no SBR, and -1 when it does not tell.
@derive(cmp.Eq)
pub struct Config { object_type: i32, sample_rate: i32, rate_index: i32, channel_config: i32, channels: i32, frame_size: i32, layout: i32[], sbr: i32 }

pub struct Adts { config: Config, bytes: i32, header_bytes: i32, blocks: i32, protected: boolean, mpeg2: boolean }

pub const SAMPLE_RATES: i32[] = [96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350];

const CHANNELS: i32[] = [0, 1, 2, 3, 4, 5, 6, 8];

// The WAVE position of the first channel of each `section * 4 + kind`: FL 0, FC 2, LFE 3, BL 4, BC 8, SL 9.
// The sections are front 0, side 1, back 2, LFE 3. The kinds are single channel 0, pair 1, LFE 3.
const PLACES: i32[] = [2, 0, -1, -1, -1, 9, -1, -1, 8, 4, -1, -1, -1, -1, -1, 3];

const THRESHOLDS: i32[] = [92017, 75132, 55426, 46009, 37566, 27713, 23004, 18783, 13856, 11502, 9391, 7513, 0];

pub function rate_index(rate: i32): i32 {
  for i in 0..THRESHOLDS.len() {
    if (rate >= THRESHOLDS[i]) {
      return i;
    }
  }
  return 12;
}

function supported(object_type: i32, rate: i32): Result[void, pcm.AudioError] {
  if (object_type != 2 || rate < 7350 || rate > 96000) {
    return Err(pcm.Unsupported);
  }
  return Ok(());
}

pub function create(object_type: i32, rate: i32, channel_config: i32): Result[Config, pcm.AudioError] {
  supported(object_type, rate)?;
  if (channel_config < 0 || channel_config >= CHANNELS.len()) {
    return Err(pcm.Header);
  }
  if (channel_config == 0) {
    return Err(pcm.Unsupported);
  }
  return Ok(Config { object_type: object_type, sample_rate: rate, rate_index: rate_index(rate), channel_config: channel_config, channels: CHANNELS[channel_config], frame_size: 1024, layout: [], sbr: -1 });
}

// Give the output channel of each channel of a layout, in element order.
// fern-lint: allow cyclomatic-complexity
pub function speakers(layout: [i32]): Result[i32[], pcm.AudioError] {
  let used = 0;
  let places: i32[] = [];
  for i in 0..layout.len() {
    for j in 0..i {
      if ((layout[j] & 63) == (layout[i] & 63)) {
        return Err(pcm.Header);
      }
    }
    let place = PLACES[layout[i] >> 4];
    if (place == 0 && (used & 3) != 0) {
      place = 6;
    }
    if (place < 0) {
      return Err(pcm.Unsupported);
    }
    let width = if ((layout[i] >> 4 & 3) == 1) { 2 } else { 1 };
    let mask = (1 << width) - 1 << place;
    if ((used & mask) != 0) {
      return Err(pcm.Unsupported);
    }
    used |= mask;
    for k in 0..width {
      places = places.append(place + k);
    }
  }
  if (places.len() == 0) {
    return Err(pcm.Header);
  }
  if (places.len() > CHANNELS[CHANNELS.len() - 1]) {
    return Err(pcm.Unsupported);
  }
  let order: i32[] = [];
  for place in places {
    let rank = 0;
    for below in 0..place {
      rank += used >> below & 1;
    }
    order = order.append(rank);
  }
  return Ok(order);
}

pub function programmed(object_type: i32, rate: i32, layout: i32[]): Result[Config, pcm.AudioError] {
  supported(object_type, rate)?;
  let order = speakers(layout)?;
  return Ok(Config { object_type: object_type, sample_rate: rate, rate_index: rate_index(rate), channel_config: 0, channels: order.len(), frame_size: 1024, layout: layout, sbr: -1 });
}

// An ADTS header of configuration 0 gives no channels until a program configuration places them.
function unplaced(object_type: i32, rate: i32): Result[Config, pcm.AudioError] {
  supported(object_type, rate)?;
  return Ok(Config { object_type: object_type, sample_rate: rate, rate_index: rate_index(rate), channel_config: 0, channels: 0, frame_size: 1024, layout: [], sbr: -1 });
}

// Check that each field of a configuration agrees with its channel configuration or its layout.
// SBR with 960-sample frames is unsupported.
pub function canonical(c: Config): Result[Config, pcm.AudioError] {
  if (c.frame_size != 1024 && c.frame_size != 960 || c.sbr < -1 || c.sbr > 1) {
    return Err(pcm.Header);
  }
  if (c.sbr == 1 && c.frame_size == 960) {
    return Err(pcm.Unsupported);
  }
  if (c.channel_config == 0) {
    return Ok(Config { ...programmed(c.object_type, c.sample_rate, c.layout)?, frame_size: c.frame_size, sbr: c.sbr });
  }
  return Ok(Config { ...create(c.object_type, c.sample_rate, c.channel_config)?, frame_size: c.frame_size, sbr: c.sbr });
}

// The output rate: two times the core rate with SBR.
pub function output_rate(c: Config): i32 {
  return if (c.sbr == 1) { 2 * c.sample_rate } else { c.sample_rate };
}

// An ADTS frame of configuration 0 with no program configuration continues the current layout.
pub function follows(next: Config, current: Config): Config {
  if (next.channel_config == 0 && next.layout.len() == 0 && current.channel_config == 0 && next.object_type == current.object_type && next.sample_rate == current.sample_rate) {
    return current;
  }
  return next;
}

// Read the channel elements of one program configuration section as `(section * 4 + kind) * 16 + tag`.
function placements(input: [u8], reader: bits.Reader, count: i32, section: i32, own found: i32[]): Result[(bits.Reader, i32[]), pcm.AudioError] {
  for _ in 0..count {
    let kind = 3;
    if (section < 3) {
      let (next, cpe) = bits.read(input, reader, 1)?;
      reader = next;
      kind = cpe as i32;
    }
    let (next, tag) = bits.read(input, reader, 4)?;
    reader = next;
    found = found.append((section * 4 + kind) * 16 + tag as i32);
  }
  return Ok((reader, found));
}

// Skip the tag, object type and rate index, then read the section counts and the mixdown fields.
// The counts are front, side, back, LFE, associated data, and coupling.
function program_counts(input: [u8], at: bits.Reader): Result[(bits.Reader, i32[]), pcm.AudioError] {
  let (reader, _) = bits.read(input, at, 10)?;
  let counts: i32[] = [];
  for width in [4, 4, 4, 2, 3, 4] {
    let (next, value) = bits.read(input, reader, width)?;
    reader = next;
    counts = counts.append(value as i32);
  }
  for width in [4, 4, 3] {
    let (next, present) = bits.read(input, reader, 1)?;
    reader = if (present != 0u32) { bits.skip(input, next, width)? } else { next };
  }
  return Ok((reader, counts));
}

// Read a program configuration element from its tag to the end of its comment.
// The decoder does not check its object type and rate index, and it skips the mixdown fields and the comment.
pub function program(input: [u8], at: bits.Reader): Result[(bits.Reader, i32[]), pcm.AudioError] {
  let (reader, counts) = program_counts(input, at)?;
  let found: i32[] = [];
  for section in 0..4 {
    let (next, more) = placements(input, reader, counts[section], section, found)?;
    reader = next;
    found = more;
  }
  let aligned = bits.align(input, bits.skip(input, reader, 4 * counts[4] + 5 * counts[5])?)?;
  let (b1, comment) = bits.read(input, aligned, 8)?;
  return Ok((bits.skip(input, b1, 8 * (comment as i32))?, found));
}

pub function grid(c: Config): tables.Grid {
  return tables.Grid { rate: c.rate_index, frame: c.frame_size };
}

function frequency(input: [u8], reader: bits.Reader): Result[(bits.Reader, i32), pcm.AudioError] {
  let (next, index) = bits.read(input, reader, 4)?;
  if (index == 15u32) {
    let (end, rate) = bits.read(input, next, 24)?;
    return Ok((end, rate as i32));
  }
  if (index >= SAMPLE_RATES.len() as u32) {
    return Err(pcm.Header);
  }
  return Ok((next, SAMPLE_RATES[index as i32]));
}

function object_type(input: [u8], reader: bits.Reader): Result[(bits.Reader, i32), pcm.AudioError] {
  let (next, value) = bits.read(input, reader, 5)?;
  if (value != 31u32) {
    return Ok((next, value as i32));
  }
  let (end, extension) = bits.read(input, next, 6)?;
  return Ok((end, 32 + extension as i32));
}

function padding(input: [u8], reader: bits.Reader, config: Config): Result[Config, pcm.AudioError] {
  while (bits.left(input, reader) > 0i64) {
    let left = bits.left(input, reader);
    let (next, value) = bits.read(input, reader, if (left > 32i64) { 32 } else { left as i32 })?;
    reader = next;
    if (value != 0u32) {
      return Err(pcm.Unsupported);
    }
  }
  return Ok(config);
}

// The SBR rate must be two times the core rate.
function sbr_rate(input: [u8], reader: bits.Reader, rate: i32): Result[bits.Reader, pcm.AudioError] {
  let (next, extension) = frequency(input, reader)?;
  if (extension != 2 * rate) {
    return Err(pcm.Unsupported);
  }
  return Ok(next);
}

// Check the ordered SBR and PS extension fields. Parametric stereo is unsupported.
// fern-lint: allow cyclomatic-complexity
function sync_extension(input: [u8], reader: bits.Reader, config: Config): Result[Config, pcm.AudioError] {
  if (bits.left(input, reader) < 11i64) {
    return padding(input, reader, config);
  }
  let (b1, sync) = bits.read(input, reader, 11)?;
  if (sync == 0u32) {
    return padding(input, b1, config);
  }
  if (sync != 695u32) {
    return Err(pcm.Unsupported);
  }
  let (b2, profile) = object_type(input, b1)?;
  if (profile != 5) {
    return Err(pcm.Unsupported);
  }
  let (b3, sbr) = bits.read(input, b2, 1)?;
  if (sbr != 0u32) {
    let after = sbr_rate(input, b3, config.sample_rate)?;
    b3 = after;
  }
  config = Config { ...config, sbr: sbr as i32 };
  if (config.sbr == 1 && config.frame_size == 960) {
    return Err(pcm.Unsupported);
  }
  if (bits.left(input, b3) < 12i64) {
    return padding(input, b3, config);
  }
  let (b4, ps_sync) = bits.read(input, b3, 11)?;
  if (ps_sync == 0u32) {
    return padding(input, b4, config);
  }
  if (ps_sync != 1352u32) {
    return Err(pcm.Unsupported);
  }
  let (b5, ps) = bits.read(input, b4, 1)?;
  if (ps != 0u32) {
    return Err(pcm.Unsupported);
  }
  return padding(input, b5, config);
}

// Validate the complete AudioSpecificConfig before exposing its configuration.
// fern-lint: allow cyclomatic-complexity
pub function inspect(input: [u8], limits: pcm.Limits): Result[Config, pcm.AudioError] {
  pcm.check_input(input, limits)?;
  if (input.len() > 64) {
    return Err(pcm.Limit);
  }
  let (b1, outer) = object_type(input, bits.create())?;
  let (b2, rate) = frequency(input, b1)?;
  let (b3, channels) = bits.read(input, b2, 4)?;
  let profile = outer;
  let sbr = -1;
  if (outer == 29) {
    return Err(pcm.Unsupported);
  }
  if (outer == 5) {
    let (c1, core) = object_type(input, sbr_rate(input, b3, rate)?)?;
    b3 = c1;
    profile = core;
    sbr = 1;
  }
  supported(profile, rate)?;
  let config = if (channels == 0u32) { None } else { Some(create(profile, rate, channels as i32)?) };
  let (b4, short) = bits.read(input, b3, 1)?;
  let (b5, core) = bits.read(input, b4, 1)?;
  let (b6, extension) = bits.read(input, b5, 1)?;
  if (core != 0u32 || extension != 0u32) {
    return Err(pcm.Unsupported);
  }
  let frame = if (short != 0u32) { 960 } else { 1024 };
  if (sbr == 1 && frame == 960) {
    return Err(pcm.Unsupported);
  }
  let (b7, placed) = match (config) {
    Some(fixed) => (b6, fixed),
    None => {
      let (end, layout) = program(input, b6)?;
      (end, programmed(profile, rate, layout)?)
    },
  };
  let found = Config { ...placed, frame_size: frame };
  if (sbr == 1) {
    return padding(input, b7, Config { ...found, sbr: 1 });
  }
  return sync_extension(input, b7, found);
}

// Validate transport lengths and channel fields before returning the frame boundary.
// fern-lint: allow cyclomatic-complexity
pub function adts(input: [u8], at: i32, limits: pcm.Limits): Result[Adts, pcm.AudioError] {
  pcm.check_input(input, limits)?;
  if (at < 0 || at > input.len()) {
    return Err(pcm.Header);
  }
  if (input.len() - at < 7) {
    return Err(pcm.Truncated);
  }
  if (input[at] != 255u8 || (input[at + 1] & 246u8) != 240u8) {
    return Err(pcm.Header);
  }
  let protected = (input[at + 1] & 1u8) == 0u8;
  let rate = input[at + 2] as i32 >> 2 & 15;
  if (rate >= SAMPLE_RATES.len()) {
    return Err(pcm.Header);
  }
  let channels = (input[at + 2] as i32 & 1) << 2 | input[at + 3] as i32 >> 6;
  let profile = (input[at + 2] as i32 >> 6) + 1;
  let config = if (channels == 0) { unplaced(profile, SAMPLE_RATES[rate])? } else { create(profile, SAMPLE_RATES[rate], channels)? };
  let blocks = (input[at + 6] as i32 & 3) + 1;
  let header_bytes = 7 + (if (protected) { 2 * blocks } else { 0 });
  let bytes = (input[at + 3] as i32 & 3) << 11 | input[at + 4] as i32 << 3 | input[at + 5] as i32 >> 5;
  if (bytes < header_bytes) {
    return Err(pcm.Header);
  }
  if (channels == 0 && bytes > header_bytes && input.len() - at > header_bytes && input[at + header_bytes] >> 5 == 5u8) {
    let frame = input[at:at + (if (bytes < input.len() - at) { bytes } else { input.len() - at })];
    let (_, layout) = program(frame, bits.Reader { at: header_bytes, bit: 3 })?;
    config = programmed(profile, SAMPLE_RATES[rate], layout)?;
  }
  return Ok(Adts { config: config, bytes: bytes, header_bytes: header_bytes, blocks: blocks, protected: protected, mpeg2: (input[at + 1] & 8u8) != 0u8 });
}
```
