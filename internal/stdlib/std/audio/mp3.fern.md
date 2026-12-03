# MPEG Layer III audio

This module decodes indexed-bitrate and free-format MPEG-1, MPEG-2, and MPEG-2.5 Layer III audio.
It supports mono, stereo, joint stereo, short blocks, mixed blocks, and the bit reservoir.
It verifies a supplied frame CRC. It does not support Layer I or Layer II.

Free-format discovery needs repeated compatible headers or two complete frames at physical EOF.
The decoder retains the unpadded frame extent after discovery.
A retained extent permits isolated-frame decode and the final frame of a stream.
Protected LAME Info frames can place their tag two bytes before the normal side-info end.
The decoder verifies their CRC over the original bytes and requires a silent side-info prefix.

Output samples are interleaved, normalized `f32` values. Peaks can exceed -1 or 1.
Use `pcm.quantize` for integer PCM conversion at a device or file boundary.

`decoder` creates bounded state. `decode_frame_into` consumes that state and a reusable output buffer.
The buffer needs at most 2304 entries. Only the first `frames * channels` entries contain output.
A result with `needs_history` consumes input and retains reservoir data but supplies zero valid frames.

This permits decoder warmup after a seek. A decode error resets decoder state.

Each frame reports its sample rate, channel count, and consumed byte count.
A sample-rate or MPEG-version change resets the transform state. Channel-mode changes retain state.
The frame API requires a complete frame at a known byte offset. It does not scan damaged input for synchronization.

`decode_raw` retains all coded samples and codec delay. `decode` skips a Xing or Info frame and applies recognized LAME delay and padding.
`inspect_track` exposes those boundaries. Both whole-file calls require a constant output format.
`inspect_first_frame` reads identification metadata from one complete initial frame at a known offset.
It does not interpret bytes inside that frame as trailing tags.
The decoder skips ID3v2.2 through ID3v2.4, ID3v1, and bounded trailing APE tags.
It does not expose tag contents or build a seek index.

`inspect_track` reports padding after decoder-delay adjustment, with a minimum of zero.

`decode` validates the frame chain and raw sample budget before output allocation.
`decode_raw` checks cumulative limits as it decodes each frame.
The raw budget includes codec delay and padding. This bounds work even when metadata declares a short result.

The frame APIs retain at most 511 reservoir bytes, 576 overlap values, and 960 synthesis values.
They also keep the buffer of main data of the last frame and 80 scalefactor positions, so the next frame can use their capacity again.
After the first frame they also keep 3,264 synthesis lines, 1,152 spectral values and 128 transform values, so the next frame does not allocate them again.
They still allocate bounded scratch arrays. They do not promise zero allocations.

The implementation derives from the scalar [minimp3 reference](https://github.com/lieff/minimp3/tree/ea99364f61c14656440e8d77e9c233ccf3124633).
The minimp3 authors dedicated that source to the public domain under [CC0](https://creativecommons.org/publicdomain/zero/1.0/).
The module executes Fern code and needs no external codec library.

```fern
<<*>>=
// Native MPEG Layer III decode, derived from minimp3.
// https://github.com/lieff/minimp3/tree/ea99364f61c14656440e8d77e9c233ccf3124633
// CC0: https://creativecommons.org/publicdomain/zero/1.0/
import "std/audio/pcm";
import "std/i32";
import "std/audio/wire";
import "std/audio/mpeg/crc";
import "std/audio/mp3/header";
import "std/audio/mp3/framing";
import "std/audio/mp3/metadata";
import "std/audio/mp3/bits";
import "std/audio/mp3/spectral";
import "std/audio/mp3/synthesis";
import "std/f32";
import "std/f64";

pub const DECODER_DELAY: i32 = 529;

pub struct Decoder { reservoir: u8[], main: u8[], pos0: i32[], pos1: i32[], overlap: f32[], qmf: f32[], lines: f32[], spectrum: f32[], transform: f32[], sample_rate: i32, channels: i32, version: i32, free_bytes: i32 }

pub struct Frame { sample_rate: i32, channels: i32, frames: i32, bytes_read: i32, needs_history: boolean, samples: f32[] }

pub struct Decoded { sample_rate: i32, channels: i32, samples: f32[] }

pub function decoder(): Decoder {
  return Decoder { reservoir: [], main: [], pos0: [], pos1: [], overlap: spectral.zeros(576), qmf: spectral.zeros(960), lines: [], spectrum: [], transform: [], sample_rate: 0, channels: 0, version: 0, free_bytes: 0 };
}

pub function (own d: Decoder) reset(): Decoder {
  return decoder();
}

pub function inspect(input: [u8], at: i32, limits: pcm.Limits): Result[header.Header, pcm.AudioError] {
  return inspect_cached(input, at, 0, limits);
}

pub function inspect_cached(input: [u8], at: i32, free_bytes: i32, limits: pcm.Limits): Result[header.Header, pcm.AudioError] {
  pcm.check_input(input, limits)?;
  let h = header.parse(input, at)?;
  return framing.resolve(input, at, h, free_bytes, limits.max_input_bytes);
}

function current_header(d: Decoder, input: [u8], at: i32, limits: pcm.Limits): Result[header.Header, pcm.AudioError] {
  pcm.check_input(input, limits)?;
  let h = header.parse(input, at)?;
  let base = if (d.sample_rate == 0 || d.sample_rate == h.sample_rate && d.version == h.version) { d.free_bytes } else { 0 };
  return framing.resolve(input, at, h, base, limits.max_input_bytes);
}

// Writes the unread bytes of `data`, at most 511, into the capacity of `reservoir`.
function keep_reservoir(own reservoir: u8[], data: [u8], pos: i32): u8[] {
  let start = (pos + 7) / 8;
  if (data.len() - start > 511) {
    start = data.len() - 511;
  }
  reservoir = reservoir.truncate(0);
  for i in start..data.len() {
    reservoir = reservoir.append(data[i]);
  }
  return reservoir;
}

// 40 zero scalefactor positions in the capacity of `positions`.
function cleared_positions(own positions: i32[]): i32[] {
  if (positions.len() != 40) {
    return pcm.zeros(40);
  }
  for i in 0..40 {
    positions = positions.with(i, 0);
  }
  return positions;
}

// Writes the last `begin` reservoir bytes and the main data of the frame into the capacity of `main`.
function main_data(own main: u8[], reservoir: [u8], begin: i32, input: [u8], from: i32, to: i32): u8[] {
  main = main.truncate(0);
  let start = if (reservoir.len() > begin) { reservoir.len() - begin } else { 0 };
  for i in start..reservoir.len() {
    main = main.append(reservoir[i]);
  }
  for i in from..to {
    main = main.append(input[i]);
  }
  return main;
}

function xing_position(input: [u8], at: i32, h: header.Header): i32 {
  let end = at + 4 + (if (h.crc) { 2 } else { 0 }) + header.side_bytes(h);
  let tag = end - 2;
  if (h.crc && at + h.bytes - tag >= 8 && (wire.tag(input, tag, "Xing") || wire.tag(input, tag, "Info"))) {
    return tag;
  }
  return end;
}

// Protected LAME metadata can overlap the final two side-info bytes.
// The caller verifies the CRC over the original complete side-info region.
function frame_side(input: [u8], at: i32, h: header.Header, start: i32, end: i32): Result[spectral.Side, pcm.AudioError] {
  let tag = xing_position(input, at, h);
  if (tag != end) {
    for byte in input[start:tag] {
      if (byte != 0) {
        return Err(pcm.Header);
      }
    }
    let (cursor, _) = xing_fields(input, tag + 8, at + h.bytes, wire.be(input, tag + 4, 4) as u32)?;
    gapless_fields(input, cursor, at + h.bytes)?;
    let zeros: u8[] = [];
    for _ in 0..header.side_bytes(h) {
      zeros = zeros.append(0u8);
    }
    return spectral.side_info(zeros, h);
  }
  return spectral.side_info(input[start:end], h);
}

// Frame decode keeps reservoir, granule, and synthesis state in stream order.
// fern-lint: allow cyclomatic-complexity
function decode_resolved(own d: Decoder, input: [u8], at: i32, h: header.Header, count: i32, own output: f32[]): Result[(Decoder, Frame), pcm.AudioError] {
  if (input.len() - at < h.bytes) {
    return Err(pcm.Truncated);
  }
  if (output.len() < count) {
    return Err(pcm.Buffer);
  }
  if (d.overlap.len() != 576 || d.qmf.len() != 960 || d.reservoir.len() > 511 || d.free_bytes < 0) {
    return Err(pcm.Header);
  }
  if (d.sample_rate != 0 && (d.sample_rate != h.sample_rate || d.version != h.version)) {
    d = decoder();
  }
  let side_start = at + 4 + (if (h.crc) { 2 } else { 0 });
  let main_start = side_start + header.side_bytes(h);
  if (main_start > at + h.bytes) {
    return Err(pcm.Header);
  }
  if (h.crc) {
    let sum = crc.checksum(input[at + 2:at + 4], input[side_start:main_start], (main_start - side_start) * 8);
    if (sum != wire.be(input, at + 4, 2) as i32) {
      return Err(pcm.Checksum);
    }
  }
  let side = frame_side(input, at, h, side_start, main_start)?;
  let free_bytes = framing.extent(h, d.free_bytes);
  let Decoder { reservoir, main, pos0, pos1, overlap, qmf, lines, spectrum, transform, sample_rate: _, channels: _, version: _, free_bytes: _ } = d;
  main = main_data(main, reservoir, side.begin, input, main_start, at + h.bytes);
  if (reservoir.len() < side.begin) {
    let state = Decoder { reservoir: keep_reservoir(reservoir, main, 0), main: main, pos0: pos0, pos1: pos1, overlap: overlap, qmf: qmf, lines: lines, spectrum: spectrum, transform: transform, sample_rate: h.sample_rate, channels: h.channels, version: h.version, free_bytes: free_bytes };
    return Ok((state, Frame { sample_rate: h.sample_rate, channels: h.channels, frames: 0, bytes_read: h.bytes, needs_history: true, samples: output }));
  }
  let part_sum = 0;
  for g in side.granules {
    part_sum += g.part;
  }
  if (part_sum > main.len() * 8) {
    return Err(pcm.Header);
  }
  let b = bits.new(main.len() * 8);
  pos0 = cleared_positions(pos0);
  pos1 = cleared_positions(pos1);
  let granules = if (h.version == 1) { 2 } else { 1 };
  lines = synthesis.frame_lines_into(lines, qmf);
  if (transform.len() != 128) {
    transform = spectral.zeros(128);
  }
  for granule in 0..granules {
    let samples = spectral.cleared(spectrum, 1152);
    spectrum = [];
    for ch in 0..h.channels {
      let g = side.granules[granule * h.channels + ch];
      let end = b.pos + g.part;
      let scale_bits = b;
      let scale: f32[] = [];
      if (ch == 0) {
        let spectral.Scales { bits: read, scale: values, positions } = spectral.scales(main, b, g, h, pos0, ch)?;
        scale_bits = read;
        scale = values;
        pos0 = positions;
      } else {
        let spectral.Scales { bits: read, scale: values, positions } = spectral.scales(main, b, g, h, pos1, ch)?;
        scale_bits = read;
        scale = values;
        pos1 = positions;
      }
      if (scale_bits.pos > end) {
        return Err(pcm.Header);
      }
      let (next, values) = spectral.huffman(main, scale_bits, g, scale, end, samples, ch * 576)?;
      b = next;
      samples = values;
    }
    if (h.channels == 2) {
      let (values, positions) = spectral.stereo(samples, pos1, side.granules[granule * 2], side.granules[granule * 2 + 1], h);
      samples = values;
      pos1 = positions;
    }
    for ch in 0..h.channels {
      let g = side.granules[granule * h.channels + ch];
      let longs = (if (g.mixed) { 2 } else { 0 }) << (if (h.rate_index == 2) { 1 } else { 0 });
      let aa = if (g.short_bands != 0) { longs - 1 } else { 31 };
      if (g.short_bands != 0) {
        samples = spectral.reorder(samples, ch * 576 + longs * 18, g, g.long_bands);
      }
      let (values, ov) = synthesis.hybrid(samples, overlap, ch * 576, ch * 288, g.block, longs, aa);
      samples = values;
      overlap = ov;
    }
    let (next, values, scratch, spent) = synthesis.granule_at(lines, granule * 18 * 64, samples, h.channels, output, granule * 576 * h.channels, transform);
    transform = scratch;
    spectrum = spent;
    lines = next;
    output = values;
  }
  qmf = synthesis.frame_history(qmf, lines, h.channels, granules);
  for i in 0..count {
    if (!output[i].is_finite()) {
      return Err(pcm.Sample);
    }
  }
  let state = Decoder { reservoir: keep_reservoir(reservoir, main, b.pos), main: main, pos0: pos0, pos1: pos1, overlap: overlap, qmf: qmf, lines: lines, spectrum: spectrum, transform: transform, sample_rate: h.sample_rate, channels: h.channels, version: h.version, free_bytes: free_bytes };
  return Ok((state, Frame { sample_rate: h.sample_rate, channels: h.channels, frames: h.frames, bytes_read: h.bytes, needs_history: false, samples: output }));
}

function checked_frame(own d: Decoder, input: [u8], at: i32, own output: f32[], limits: pcm.Limits, allocate: boolean): (Decoder, Result[Frame, pcm.AudioError]) {
  let h = match (current_header(d, input, at, limits)) { Ok(v) => v, Err(e) => { return (decoder(), Err(e)); } };
  let count = match (pcm.sample_count(h.frames, h.channels, limits)) { Ok(v) => v, Err(e) => { return (decoder(), Err(e)); } };
  if (allocate) {
    output = spectral.zeros(count);
  }
  return match (decode_resolved(d, input, at, h, count, output)) {
    Ok((next, frame)) => (next, Ok(frame)),
    Err(e) => (decoder(), Err(e)),
  };
}

pub function (own d: Decoder) decode_frame_into(input: [u8], at: i32, own output: f32[], limits: pcm.Limits): (Decoder, Result[Frame, pcm.AudioError]) {
  return checked_frame(d, input, at, output, limits, false);
}

pub function (own d: Decoder) decode_frame(input: [u8], at: i32, limits: pcm.Limits): (Decoder, Result[Frame, pcm.AudioError]) {
  return checked_frame(d, input, at, [], limits, true);
}

pub function audio_start(input: [u8], limits: pcm.Limits): Result[i32, pcm.AudioError] {
  return metadata.audio_start(input, limits);
}

// Raw stream decode checks format and cumulative limits at each frame boundary.
// fern-lint: allow cyclomatic-complexity
pub function decode_raw(input: [u8], limits: pcm.Limits): Result[Decoded, pcm.AudioError] {
  let at = audio_start(input, limits)?;
  let end = audio_end(input)?;
  if (at > end) {
    return Err(pcm.Header);
  }
  let coded = input[:end];
  let d = decoder();
  let samples: f32[] = [];
  let scratch: f32[] = [];
  let rate = 0;
  let cc = 0;
  while (at < end) {
    let h = current_header(d, coded, at, limits)?;
    if (h.bytes > end - at) {
      return Err(pcm.Truncated);
    }
    if (rate != 0 && (rate != h.sample_rate || cc != h.channels)) {
      return Err(pcm.Unsupported);
    }
    let count = pcm.sample_count(h.frames, h.channels, limits)?;
    if (samples.len() > limits.max_samples - count) {
      return Err(pcm.Limit);
    }
    if (scratch.len() == 0) {
      scratch = spectral.zeros(count);
    }
    let (next, frame) = decode_resolved(d, coded, at, h, count, scratch)?;
    d = next;
    if (frame.needs_history) {
      return Err(pcm.Header);
    }
    rate = frame.sample_rate;
    cc = frame.channels;
    scratch = frame.samples;
    if (samples.len() == 0 && frame.bytes_read == end - at) {
      return Ok(Decoded { sample_rate: rate, channels: cc, samples: scratch });
    }
    for sample in scratch {
      samples = samples.append(sample);
    }
    at += frame.bytes_read;
  }
  if (rate == 0) {
    return Err(pcm.Truncated);
  }
  return Ok(Decoded { sample_rate: rate, channels: cc, samples: samples });
}

pub struct Track { sample_rate: i32, channels: i32, data_offset: i32, data_end: i32, declared_frames: u32, skip_frames: i32, padding_frames: i32, free_bytes: i32 }

function audio_end(input: [u8]): Result[i32, pcm.AudioError] {
  let end = input.len();
  if (end >= 128 && wire.tag(input, end - 128, "TAG")) {
    end -= 128;
  }
  return ape_start(input, end);
}

function ape_start(input: [u8], own end: i32): Result[i32, pcm.AudioError] {
  if (end >= 32 && wire.tag(input, end - 32, "APETAGEX")) {
    let at = end - 32;
    let version = wire.le(input, at + 8, 4);
    let size = wire.le(input, at + 12, 4);
    let flags = wire.le(input, at + 20, 4);
    if (version != 1000u64 && version != 2000u64 || size < 32u64 || size > end as u64) {
      return Err(pcm.Header);
    }
    end -= size as i32;
    if ((flags & 2147483648u64) != 0u64) {
      if (end < 32 || !wire.tag(input, end - 32, "APETAGEX")) {
        return Err(pcm.Header);
      }
      end -= 32;
    }
  }
  return Ok(end);
}

function xing_fields(input: [u8], start: i32, end: i32, flags: u32): Result[(i32, u32), pcm.AudioError] {
  if ((flags & 4294967280u32) != 0u32) {
    return Err(pcm.Header);
  }
  let cursor = start;
  let declared = 0u32;
  for flag in [1, 2, 4, 8] {
    if ((flags & flag as u32) != 0u32) {
      let size = if (flag == 4) { 100 } else { 4 };
      if (size > end - cursor) {
        return Err(pcm.Header);
      }
      if (flag == 1) {
        declared = wire.be(input, cursor, 4) as u32;
        if (declared == 0u32) {
          return Err(pcm.Header);
        }
      }
      cursor += size;
    }
  }
  return Ok((cursor, declared));
}

function gapless_fields(input: [u8], cursor: i32, end: i32): Result[(i32, i32), pcm.AudioError] {
  if (wire.tag(input, cursor, "LAME") || wire.tag(input, cursor, "Lavc") || wire.tag(input, cursor, "Lavf")) {
    if (end - cursor < 36) {
      return Err(pcm.Header);
    }
    let delay = input[cursor + 21] as i32 << 4 | input[cursor + 22] as i32 >> 4;
    let pad = (input[cursor + 22] as i32 & 15) << 8 | input[cursor + 23] as i32;
    let padding = if (pad > DECODER_DELAY) { pad - DECODER_DELAY } else { 0 };
    return Ok((delay + DECODER_DELAY, padding));
  }
  return Ok((0, 0));
}

function xing_side(input: [u8], at: i32, h: header.Header): Result[void, pcm.AudioError] {
  let side_start = at + 4 + (if (h.crc) { 2 } else { 0 });
  let end = side_start + header.side_bytes(h);
  if (h.crc && crc.checksum(input[at + 2:at + 4], input[side_start:end], (end - side_start) * 8) != wire.be(input, at + 4, 2) as i32) {
    return Err(pcm.Checksum);
  }
  let side = frame_side(input, at, h, side_start, end)?;
  if (side.begin != 0) {
    return Err(pcm.Header);
  }
  for g in side.granules {
    if (g.part != 0 || g.big != 0) {
      return Err(pcm.Header);
    }
  }
  return Ok(());
}

function track_header(input: [u8], at: i32, end: i32, free_bytes: i32, limits: pcm.Limits): Result[(header.Header, i32), pcm.AudioError] {
  if (at > end) {
    return Err(pcm.Header);
  }
  let h = inspect_cached(input[:end], at, free_bytes, limits)?;
  if (h.bytes > end - at) {
    return Err(pcm.Truncated);
  }
  let side_start = at + 4 + (if (h.crc) { 2 } else { 0 });
  let end = side_start + header.side_bytes(h);
  if (end > at + h.bytes) {
    return Err(pcm.Header);
  }
  return Ok((h, xing_position(input, at, h)));
}

pub function inspect_track(input: [u8], limits: pcm.Limits): Result[Track, pcm.AudioError] {
  let at = audio_start(input, limits)?;
  let end = audio_end(input)?;
  return track_at(input, at, end, 0, limits);
}

pub function inspect_first_frame(input: [u8], at: i32, limits: pcm.Limits): Result[Track, pcm.AudioError] {
  return inspect_first_frame_cached(input, at, 0, limits);
}

pub function inspect_first_frame_cached(input: [u8], at: i32, free_bytes: i32, limits: pcm.Limits): Result[Track, pcm.AudioError] {
  let h = inspect_cached(input, at, free_bytes, limits)?;
  if (h.bytes > input.len() - at) {
    return Err(pcm.Truncated);
  }
  return track_at(input, at, at + h.bytes, framing.extent(h, free_bytes), limits);
}

function track_at(input: [u8], at: i32, end: i32, free_bytes: i32, limits: pcm.Limits): Result[Track, pcm.AudioError] {
  let (h, tag) = track_header(input, at, end, free_bytes, limits)?;
  let declared = 0u32;
  let skip = 0;
  let padding = 0;
  let data_at = at;
  if (at + h.bytes - tag >= 8 && (wire.tag(input, tag, "Xing") || wire.tag(input, tag, "Info"))) {
    xing_side(input, at, h)?;
    let (cursor, count) = xing_fields(input, tag + 8, at + h.bytes, wire.be(input, tag + 4, 4) as u32)?;
    declared = count;
    let (encoder_skip, encoder_padding) = gapless_fields(input, cursor, at + h.bytes)?;
    skip = encoder_skip;
    padding = encoder_padding;
    data_at += h.bytes;
  }
  return Ok(Track { sample_rate: h.sample_rate, channels: h.channels, data_offset: data_at, data_end: end, declared_frames: declared, skip_frames: skip, padding_frames: padding, free_bytes: framing.extent(h, free_bytes) });
}

// Gapless decode checks frame totals before copying the trimmed sample interval.
// fern-lint: allow cyclomatic-complexity
pub function decode(input: [u8], limits: pcm.Limits): Result[Decoded, pcm.AudioError] {
  let track = inspect_track(input, limits)?;
  let coded = input[:track.data_end];
  let at = track.data_offset;
  let frames = 0u64;
  let samples = 0i64;
  let frame_samples = 0;
  let free_bytes = track.free_bytes;
  while (at < track.data_end) {
    let h = inspect_cached(coded, at, free_bytes, limits)?;
    if (h.sample_rate != track.sample_rate || h.channels != track.channels) {
      return Err(pcm.Unsupported);
    }
    if (h.bytes > track.data_end - at) {
      return Err(pcm.Truncated);
    }
    frame_samples = h.frames * h.channels;
    samples += frame_samples as i64;
    if (samples > limits.max_samples as i64) {
      return Err(pcm.Limit);
    }
    frames += 1u64;
    free_bytes = framing.extent(h, free_bytes);
    at += h.bytes;
  }
  if (frames == 0u64) {
    return Err(pcm.Truncated);
  }
  if (track.declared_frames != 0u32 && frames != track.declared_frames as u64) {
    return Err(pcm.Header);
  }
  let skip = track.skip_frames * track.channels;
  let padding = track.padding_frames * track.channels;
  if ((skip + padding) as i64 > samples) {
    return Err(pcm.Header);
  }
  let end = samples as i32 - padding;
  let output = spectral.zeros(end - skip);
  let d = decoder();
  if (free_bytes > 0) {
    d = Decoder { ...d, free_bytes: free_bytes };
  }
  let scratch = spectral.zeros(frame_samples);
  let absolute = 0;
  at = track.data_offset;
  while (at < track.data_end) {
    let (next, result) = d.decode_frame_into(coded, at, scratch, limits);
    d = next;
    let frame = result?;
    if (frame.needs_history) {
      return Err(pcm.Header);
    }
    let Frame { samples: buffer, frames: frame_count, channels, bytes_read, sample_rate: _, needs_history: _ } = frame;
    let count = frame_count * channels;
    let first = (skip - absolute).max(0);
    let last = (end - absolute).min(count);
    let offset = absolute - skip;
    for i in first..last {
      output = output.with(offset + i, buffer[i]);
    }
    absolute += count;
    scratch = buffer;
    at += bytes_read;
  }
  return Ok(Decoded { sample_rate: track.sample_rate, channels: track.channels, samples: output });
}
```
