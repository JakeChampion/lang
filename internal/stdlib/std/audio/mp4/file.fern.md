# Bounded AAC and ALAC MP4 file indexing

This module indexes self-contained AAC tracks from a borrowed seekable MP4 source.
`inspect_alac_with` indexes ALAC tracks from the same source in the same way.
It shares the bounded movie scanner with the native video file index.
The scanner reads top-level headers and one movie box. It skips encoded media payloads.
Track configuration, packet tables, clocks, edits, and byte ranges reuse the complete-view audio readers.

The caller owns the immutable source and closes it after use.
Short reads are permitted. Each seek and read counts against the operation budget.
I/O failures remain distinct from codec errors. File offsets and length use signed 64-bit counts.

The nested encoded-input limit applies to the movie metadata and to each packet.
The returned index retains configurations, their AudioSpecificConfig bytes, and packet metadata, without encoded media or PCM.
Use `inspect_alac` and `read_alac_packet_into` to read ALAC packets into reusable integer PCM storage from that same Reader.
For edited presentation time, build an index with `alac_seek_index`, then call `read_alac_range_into` with a frame position, frame count and caller-owned buffer. Index construction reads up to seven bytes from ordinary ALAC packets. Packets starting with a fill or data element use the full bounded window so the decoder can locate the first audio header. Packet byte limits still apply to the declared packet size. Each range read shares its operation budget across all selected packets.
Skipped physical payload bytes still require validation during packet reads.

The index does not decode audio or apply presentation edits.
The caller must retain AAC decoder state and apply the existing presentation plan for priming and padding.
Fragmented files are indexed as in the complete view. The scanner retains each `moof` box within the metadata budget.
Encryption, external data references, and unsupported AAC configurations retain the complete-view restrictions.
The calls are synchronous and belong outside a latency-sensitive Android callback.

```fern
<<*>>=
// Index bounded AAC movie metadata without a complete encoded-file copy.
import "std/audio/alac" as codec;
import "std/audio/file" as packet_file;
import "std/audio/mp4";
import "std/audio/mp4/alac";
import "std/audio/mp4/index" as container;
import "std/audio/mp4/source" as metadata;
import "std/audio/source";
import "std/audio/pcm";

pub struct Limits { index: mp4.Limits, input: source.Limits, max_file_bytes: i64, max_metadata_bytes: i32, max_operations: i32 }

pub function default_limits(): Limits {
  return Limits { index: mp4.default_limits(), input: source.Limits { chunk_size: 16384, max_buffer_bytes: 16777216 }, max_file_bytes: 68719476736i64, max_metadata_bytes: 16777216, max_operations: 131072 };
}

function source_limits(limits: Limits): metadata.Limits {
  return metadata.Limits { input: limits.input, max_file_bytes: limits.max_file_bytes, max_metadata_bytes: limits.max_metadata_bytes, max_input_bytes: limits.index.audio.max_input_bytes, max_boxes: limits.index.max_boxes, max_operations: limits.max_operations };
}

function movie_with(bytes: i64, seek: (i64) => Result[i64, IoError], read: (i32) => Result[u8[], IoError], limits: Limits): Result[metadata.Metadata, source.ReadError] {
  let configured = source_limits(limits);
  metadata.validate(bytes, configured)?;
  if let Err(error) = container.validate_limits([], limits.index) {
    return Err(source.ReadAudio(error));
  }
  let movie = metadata.inspect_with(bytes, seek, read, configured)?;
  if (!movie.file_type) {
    return Err(source.ReadAudio(pcm.Header));
  }
  return Ok(movie);
}

pub function inspect_with(bytes: i64, seek: (i64) => Result[i64, IoError], read: (i32) => Result[u8[], IoError], limits: Limits): Result[mp4.Index, source.ReadError] {
  let movie = movie_with(bytes, seek, read, limits)?;
  return match (mp4.inspect_movie(movie.bytes, movie.fragments, movie.fragment_starts, movie.media, movie.file_bytes, movie.top_boxes, limits.index)) { Ok(value) => Ok(value), Err(error) => Err(source.ReadAudio(error)) };
}

// The index of the ALAC tracks of a file of `bytes` bytes that `seek` and
// `read` give.
pub function inspect_alac_with(bytes: i64, seek: (i64) => Result[i64, IoError], read: (i32) => Result[u8[], IoError], limits: Limits): Result[alac.Index, source.ReadError] {
  let movie = movie_with(bytes, seek, read, limits)?;
  return match (alac.inspect_movie(movie.bytes, movie.fragments, movie.fragment_starts, movie.media, movie.file_bytes, movie.top_boxes, limits.index)) { Ok(value) => Ok(value), Err(error) => Err(source.ReadAudio(error)) };
}

function reader_size(reader: Reader, limits: Limits): Result[i64, source.ReadError] {
  if (limits.max_operations < 1) {
    return Err(source.ReadAudio(pcm.Limit));
  }
  return match (reader.seek(0i64, 2)) { Ok(value) => Ok(value), Err(error) => Err(source.ReadIo(error)) };
}

pub function inspect(reader: Reader, limits: Limits): Result[mp4.Index, source.ReadError] {
  let bytes = reader_size(reader, limits)?;
  return inspect_with(bytes, (offset: i64): Result[i64, IoError] => reader.seek(offset, 0), (count: i32): Result[u8[], IoError] => reader.read_chunk_bytes(count), Limits { ...limits, max_operations: limits.max_operations - 1 });
}

pub function inspect_alac(reader: Reader, limits: Limits): Result[alac.Index, source.ReadError] {
  let bytes = reader_size(reader, limits)?;
  return inspect_alac_with(bytes, (offset: i64): Result[i64, IoError] => reader.seek(offset, 0), (count: i32): Result[u8[], IoError] => reader.read_chunk_bytes(count), Limits { ...limits, max_operations: limits.max_operations - 1 });
}

function checked_window(offset: i64, bytes: i32, limits: Limits): Result[packet_file.Window, source.ReadError] {
  if (bytes > limits.index.audio.max_input_bytes || limits.index.audio.max_samples < 0 || limits.max_file_bytes < bytes as i64 || offset > limits.max_file_bytes - bytes as i64) {
    return Err(source.ReadAudio(pcm.Limit));
  }
  return packet_file.create(offset, bytes, limits.input);
}

function packet_window(reader: Reader, offset: i64, bytes: i32, remaining: i32, limits: Limits, header_only: boolean): Result[(packet_file.Window, i32), source.ReadError] {
  let window = checked_window(offset, bytes, limits)?;
  if (header_only && bytes > 7) {
    // Three tag bits and the longest audio header fit in seven bytes.
    let prefix = packet_file.create(offset, 7, limits.input)?;
    let (header, left) = read_window(reader, prefix, remaining)?;
    let tag = header.view()[0] >> 5u8;
    if (tag != 4u8 && tag != 6u8) {
      return Ok((header, left));
    }
    // Fill and data elements precede the audio header. Continue at byte seven.
    window = continue_window(window, header);
    remaining = left;
  }
  return read_window(reader, window, remaining);
}

// The window continues after the bytes that prefix read. It keeps its own
// buffer limits.
function continue_window(own window: packet_file.Window, own prefix: packet_file.Window): packet_file.Window {
  return packet_file.Window { ...window, positioned: true, buffer: source.Buffer { ...prefix.buffer, limits: window.buffer.limits } };
}

function read_window(reader: Reader, own window: packet_file.Window, remaining: i32): Result[(packet_file.Window, i32), source.ReadError] {
  while (!window.ready) {
    if (remaining <= 0) {
      return Err(source.ReadAudio(pcm.Limit));
    }
    remaining -= 1;
    window = window.step(reader)?;
  }
  return Ok((window, remaining));
}

// Read a single ALAC packet by its indexed ordinal. The source remains
// borrowed and presentation edits do not change the packet numbering.
pub function read_alac_packet_into(reader: Reader, own stream: alac.Stream, number: i32, own output: i32[], limits: Limits): Result[(alac.Stream, codec.Frame), source.ReadError] {
  let packet = match (stream.packet(number)) { Ok(p) => p, Err(e) => { return Err(source.ReadAudio(e)); } };
  let (window, _) = packet_window(reader, packet.offset, packet.bytes, limits.max_operations, limits, false)?;
  return match (stream.decode_bytes_into(window.view(), output, limits.index.audio)) { Ok(decoded) => Ok(decoded), Err(e) => Err(source.ReadAudio(e)) };
}

function fetch(reader: Reader, limits: Limits, header_only: boolean): alac.Fetch {
  return alac.Fetch { load: (offset: i64, bytes: i32, remaining: i32): Result[(packet_file.Window, i32), source.ReadError] => packet_window(reader, offset, bytes, remaining, limits, header_only) };
}

pub function alac_seek_index(reader: Reader, index: alac.Index, track: i32, limits: Limits): Result[alac.SeekIndex, source.ReadError] {
  let bytes = reader_size(reader, limits)?;
  if (bytes > limits.max_file_bytes) {
    return Err(source.ReadAudio(pcm.Limit));
  }
  return alac.build_seek([], Some(fetch(reader, limits, true)), limits.max_operations - 1, bytes, index, track, limits.index);
}

pub function read_alac_range_into(reader: Reader, own index: alac.SeekIndex, position: i32, frames: i32, own output: i32[], limits: Limits): Result[(alac.SeekIndex, i32[]), source.ReadError] {
  return index.read_range([], Some(fetch(reader, limits, false)), limits.max_operations, position, frames, output, limits.index.audio);
}
```
