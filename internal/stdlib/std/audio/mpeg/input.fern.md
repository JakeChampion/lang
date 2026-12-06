# Sequential MPEG Layer I and II playback

Create a Layer I or Layer II input and call `next` with a borrowed Reader or `next_with` with a bounded byte-source callback. Each successful read returns one frame of interleaved PCM in the caller's buffer. Pass that buffer back on the next call. The sample rate and channel count stay fixed throughout the raw stream. A partial final frame is an error. An empty stream or a complete final frame followed by EOF ends playback. The caller owns and closes the source.

Before the first audio frame, the reader skips consecutive ID3v2 tags. Headers and optional v2.4 footers need ten bytes of window space. Payloads may exceed the window. The combined tag size, including headers and footers, is bounded by `limits.max_input_bytes`. A stream containing only complete leading tags ends at EOF. After audio, the reader validates trailing APE and ID3v1 tags with the remaining metadata budget, retaining at most 192 tag bytes outside the source window.

The encoded window is bounded by the source limits. Initial free-format discovery requires room for two frames and a following header. Source errors and codec errors retain their distinct types.

```fern
<<*>>=
// This module reads raw MPEG Layer I and Layer II streams one frame at a time.
import "std/audio/mp1";
import "std/audio/mp2";
import "std/audio/mp2/header";
import "std/audio/mp3/framing";
import "std/audio/mp3/metadata";
import "std/audio/wire";
import "std/audio/pcm";
import "std/audio/source";
import "std/i32";
import "std/result";

enum Codec { One(mp1.Decoder), Two(mp2.Decoder, mp2.Workspace) }

pub opaque struct Input { buffer: source.Buffer, codec: Codec, limits: pcm.Limits, metadata_left: i32, free: i32, rate: i32, channels: i32 }

pub struct Frame { rate: i32, channels: i32, frames: i32, samples: f32[] }

pub function layer1(limits: pcm.Limits, window: source.Limits): Result[Input, source.ReadError] {
  return Ok(Input { buffer: source.create(window)?, codec: One(mp1.decoder()), limits: limits, metadata_left: limits.max_input_bytes, free: 0, rate: 0, channels: 0 });
}

pub function layer2(limits: pcm.Limits, window: source.Limits): Result[Input, source.ReadError] {
  return Ok(Input { buffer: source.create(window)?, codec: Two(mp2.decoder(), mp2.workspace()), limits: limits, metadata_left: limits.max_input_bytes, free: 0, rate: 0, channels: 0 });
}

function fill(own b: source.Buffer, needed: i32, read: (i32) => Result[u8[], IoError]): Result[source.Buffer, source.ReadError] {
  while (b.available() < needed && !b.eof) {
    let (next, _) = b.ensure(needed, read)?;
    b = next;
  }
  return Ok(b);
}

function skip_payload(own buffer: source.Buffer, remaining: i32, read: (i32) => Result[u8[], IoError]): Result[source.Buffer, source.ReadError] {
  while (remaining > 0) {
    buffer = fill(buffer, 1, read)?;
    if (buffer.available() == 0) {
      return Err(source.ReadAudio(pcm.Truncated));
    }
    let count = if (remaining < buffer.available()) { remaining } else { buffer.available() };
    buffer = buffer.advance(count)?;
    remaining -= count;
  }
  return Ok(buffer);
}

function skip_id3(own buffer: source.Buffer, tag: metadata.Id3, read: (i32) => Result[u8[], IoError]): Result[source.Buffer, source.ReadError] {
  if (!tag.footer) {
    return skip_payload(buffer.advance(10)?, tag.payload_bytes, read);
  }
  let header: u8[] = [];
  for byte in buffer.view()[:10] {
    header = header.append(byte);
  }
  buffer = skip_payload(buffer.advance(10)?, tag.payload_bytes, read)?;
  buffer = fill(buffer, 10, read)?;
  if let Err(e) = metadata.check_footer(buffer.view(), header) {
    return Err(source.ReadAudio(e));
  }
  return buffer.advance(10);
}

function leading_tags(own buffer: source.Buffer, budget: i32, read: (i32) => Result[u8[], IoError]): Result[(source.Buffer, i32), source.ReadError] {
  while (wire.tag(buffer.view(), 0, "ID3")) {
    buffer = fill(buffer, 10, read)?;
    let tag = match (metadata.inspect_id3(buffer.view())) { Ok(v) => v, Err(e) => { return Err(source.ReadAudio(e)); } };
    let total = 10 + tag.payload_bytes + (if (tag.footer) { 10 } else { 0 });
    if (total > budget) {
      return Err(source.ReadAudio(pcm.Limit));
    }
    budget -= total;
    buffer = skip_id3(buffer, tag, read)?;
    buffer = fill(buffer, 4, read)?;
  }
  return Ok((buffer, budget));
}

function extent(input: [u8], one: boolean, free: i32, maximum: i32): Result[i32, pcm.AudioError] {
  if (one) {
    return mp1.frame_bytes(input, free, maximum);
  }
  let h = header.parse(input, 0)?;
  if (free == 0) {
    return Ok(h.bytes);
  }
  let sized = header.resolve(input, 0, h, free, maximum)?;
  return Ok(sized.bytes);
}

function discover_probe(b: source.Buffer, search: framing.Search, maximum: i32): Result[framing.Probe, source.ReadError] {
  let end = if (b.eof) { metadata.audio_end(b.view()).unwrap_or(b.available()) } else { b.available() };
  return match (framing.probe(b.view()[:end], search, maximum, b.eof)) {
    Ok(p) => Ok(p),
    Err(e) => {
      if (end < b.available()) {
        // A tag signature can occur in the last frame's payload.
        let fresh = framing.Search { ...search, next: search.first, eof: false };
        if let Ok(base) = framing.discover(b.view(), fresh, maximum) {
          return Ok(framing.Found(base));
        }
      }
      return Err(source.ReadAudio(e));
    },
  };
}

function discover(own b: source.Buffer, maximum: i32, read: (i32) => Result[u8[], IoError]): Result[(source.Buffer, i32), source.ReadError] {
  let h = b.view();
  let search = framing.layered(h[1] as i32 >> 1 & 3, h[1] as i32 >> 3 & 3, h[2] as i32 >> 2 & 3, h[3] >> 6u8 == 3u8, h[2] as i32 >> 1 & 1, (h[1] & 1u8) == 0u8, 0);
  while (true) {
    let probe = discover_probe(b, search, maximum)?;
    match (probe) {
      framing.Found(n) => {
        return Ok((b, n));
      },
      framing.Pending(next) => {
        search = next;
      },
      framing.Need(next, count) => {
        search = next;
        b = fill(b, count, read)?;
      }
    }
  }
}

function decode(own codec: Codec, packet: [u8], own output: f32[], limits: pcm.Limits): Result[(Codec, Frame), source.ReadError] {
  match (codec) {
    One(d) => {
      let (next, result) = d.decode_packet_into(packet, output, limits);
      let f = match (result) { Ok(v) => v, Err(e) => { return Err(source.ReadAudio(e)); } };
      return Ok((One(next), Frame { rate: f.sample_rate, channels: f.channels, frames: 384, samples: f.samples }));
    },
    Two(d, w) => {
      let (next, work, result) = d.decode_packet_with(packet, output, w, limits);
      let f = match (result) { Ok(v) => v, Err(e) => { return Err(source.ReadAudio(e)); } };
      return Ok((Two(next, work), Frame { rate: f.sample_rate, channels: f.channels, frames: f.frames, samples: f.samples }));
    }
  }
}

function packet(own buffer: source.Buffer, one: boolean, size: i32, free: i32, limits: pcm.Limits, read: (i32) => Result[u8[], IoError]): Result[(source.Buffer, i32, i32), source.ReadError] {
  if (size == 0) {
    let (next, base) = discover(buffer, limits.max_input_bytes, read)?;
    buffer = next;
    free = base;
    size = base + (buffer.view()[2] as i32 >> 1 & 1) * (if (one) { 4 } else { 1 });
  }
  if (size > limits.max_input_bytes) {
    return Err(source.ReadAudio(pcm.Limit));
  }
  buffer = fill(buffer, size, read)?;
  if (buffer.available() < size) {
    return Err(source.ReadAudio(pcm.Truncated));
  }
  return Ok((buffer, free, size));
}

function trailing_tags(own buffer: source.Buffer, budget: i32, read: (i32) => Result[u8[], IoError], failure: pcm.AudioError): Result[source.Buffer, source.ReadError] {
  let trailer = match (metadata.trailer(budget as i64)) { Ok(v) => v, Err(e) => { return Err(source.ReadAudio(e)); } };
  while (buffer.available() > 0) {
    trailer = match (trailer.feed(buffer.view())) { Ok(v) => v, Err(e) => { return Err(source.ReadAudio(e)); } };
    let count = buffer.available();
    buffer = fill(buffer.advance(count)?, 1, read)?;
  }
  if let Err(e) = trailer.finish() {
    return Err(source.ReadAudio(if (e == pcm.Header) { failure } else { e }));
  }
  return Ok(buffer);
}

function packet_or_end(own buffer: source.Buffer, codec: Codec, free: i32, limits: pcm.Limits, rate: i32, metadata_left: i32, read: (i32) => Result[u8[], IoError]): Result[(source.Buffer, i32, i32), source.ReadError] {
  if (buffer.available() == 0) {
    return Ok((buffer, free, 0));
  }
  let one = match (codec) { One(_) => true, Two(_, _) => false };
  match (extent(buffer.view(), one, free, limits.max_input_bytes)) {
    Ok(size) => {
      return packet(buffer, one, size, free, limits, read);
    },
    Err(e) => {
      if (rate == 0) {
        return Err(source.ReadAudio(e));
      }
      let end = trailing_tags(buffer, metadata_left, read, e)?;
      return Ok((end, free, 0));
    }
  }
}

function consistent(rate: i32, channels: i32, frame: Frame): boolean {
  return rate == 0 || frame.rate == rate && frame.channels == channels;
}

pub function (own state: Input) next_with(read: (i32) => Result[u8[], IoError], own output: f32[]): Result[(Input, Option[Frame]), source.ReadError] {
  let Input { buffer, codec, limits, metadata_left, free, rate, channels } = state;
  buffer = fill(buffer, 4, read)?;
  if (rate == 0) {
    let (after, left) = leading_tags(buffer, metadata_left, read)?;
    buffer = after;
    metadata_left = left;
  }
  let (ready, base, frame_bytes) = packet_or_end(buffer, codec, free, limits, rate, metadata_left, read)?;
  if (frame_bytes == 0) {
    return Ok((Input { buffer: ready, codec: codec, limits: limits, metadata_left: metadata_left, free: free, rate: rate, channels: channels }, None));
  }
  let (next, frame) = decode(codec, ready.view()[:frame_bytes], output, limits)?;
  if (!consistent(rate, channels, frame)) {
    return Err(source.ReadAudio(pcm.Header));
  }
  return Ok((Input { buffer: ready.advance(frame_bytes)?, codec: next, limits: limits, metadata_left: metadata_left, free: base, rate: frame.rate, channels: frame.channels }, Some(frame)));
}

pub function (own state: Input) next(reader: Reader, own output: f32[]): Result[(Input, Option[Frame]), source.ReadError] {
  return state.next_with((n: i32): Result[u8[], IoError] => reader.read_chunk_bytes(n), output);
}
```
