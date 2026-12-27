# Opus audio packets

This module connects SILK and CELT to standard Opus packet framing.
It encodes 48 kHz PCM with one or two channels in packets of 2.5, 5, 10, 20, 40, or 60 ms.

The application selects how the encoder uses the layers of Opus:

- `Voice` is for speech. It prefers SILK, and removes the band below the voice.
- `Audio` is for music and mixed signals. It prefers CELT.
- `LowDelay` uses only CELT, and has the shortest delay.

The encoder selects the mode, the bandwidth and the number of coded channels from the bitrate.
It starts with a variable bitrate. The methods `with_bitrate`, `with_constant_size` and `with_loss` change the next packets.
With a loss above zero, a packet can have a copy of the previous speech, which `decode_fec` reads.

The decoder accepts SILK, hybrid, and CELT packets at all five Opus output sample rates.
It accepts every packet frame-count code, including multiple frames and padding.
It handles mode transitions, packet loss, and in-band error correction.

Input is borrowed. Frame sizes, frame count, and duration bound decoder storage.
Padding can exceed the coded frame data without increasing decoded output.
A transport or container must enforce its encoded input budget.

Samples are interleaved `f32` values. The encoder requires finite values between -1 and 1.
Decoder output can exceed that interval. Apply clipping at the device conversion boundary.

Ogg containers, pre-skip, output gain, and end trimming are outside this module.
A file decoder must apply those container rules.

`decode_lost` takes the lost duration as samples per channel at the output sample rate.
`decode_fec` takes the next packet and the lost duration.
After recovery, decode that same packet normally to obtain its current audio.
Both durations must be multiples of 2.5 ms, with a maximum of 120 ms.

The encoder has a delay of `lookahead` samples: 120 for `LowDelay`, and 312 for the other applications.
A container must account for that delay and final padding.
After a decode error, reset the decoder before the next packet.

```fern
<<*>>=
// Encode and decode Opus packets with interleaved samples.

import "std/audio/pcm";
import "std/opus/playback";
import "std/opus/packet_encoder";
import "std/f32";

pub struct Decoder { state: Option[playback.State], sample_rate: i32, channels: i32 }

pub use "std/opus/packet_encoder".{Application};

pub struct Encoder { state: packet_encoder.Encoder }

pub struct Encoded { encoder: Encoder, packet: u8[] }

pub function decoder(sample_rate: i32, channels: i32): Result[Decoder, pcm.AudioError] {
  return match (playback.decoder(sample_rate, channels)) {
    Ok(state) => Ok(Decoder { state: Some(state), sample_rate: sample_rate, channels: channels }),
    Err(error) => Err(error),
  };
}

pub function (own d: Decoder) reset(): Decoder {
  return match (decoder(d.sample_rate, d.channels)) {
    Ok(next) => next,
    Err(_) => Decoder { ...d, state: None },
  };
}

function decoded(result: Result[(playback.State, f32[]), pcm.AudioError], rate: i32, channels: i32): (Decoder, Result[f32[], pcm.AudioError]) {
  match (result) {
    Ok((next, samples)) => {
      return (Decoder { state: Some(next), sample_rate: rate, channels: channels }, Ok(samples));
    },
    Err(error) => {
      return (Decoder { state: None, sample_rate: rate, channels: channels }, Err(error));
    }
  }
}

pub function (own d: Decoder) decode(input: [u8]): (Decoder, Result[f32[], pcm.AudioError]) {
  let Decoder { state, sample_rate, channels } = d;
  let Some(current) = state else {
    return (Decoder { state: None, sample_rate: sample_rate, channels: channels }, Err(pcm.Header));
  };
  return decoded(playback.decode(current, input), sample_rate, channels);
}

pub function (own d: Decoder) decode_lost(frames: i32): (Decoder, Result[f32[], pcm.AudioError]) {
  let Decoder { state, sample_rate, channels } = d;
  let Some(current) = state else {
    return (Decoder { state: None, sample_rate: sample_rate, channels: channels }, Err(pcm.Header));
  };
  return decoded(playback.decode_lost(current, frames), sample_rate, channels);
}

pub function (own d: Decoder) decode_fec(input: [u8], frames: i32): (Decoder, Result[f32[], pcm.AudioError]) {
  let Decoder { state, sample_rate, channels } = d;
  let Some(current) = state else {
    return (Decoder { state: None, sample_rate: sample_rate, channels: channels }, Err(pcm.Header));
  };
  return decoded(playback.decode_fec(current, input, frames), sample_rate, channels);
}

pub function (d: Decoder) final_range(): u32 {
  return match (d.state) { Some(state) => state.control.final_range, None => 0u32 };
}

pub function encoder(channels: i32, bitrate: i32, application: packet_encoder.Application): Result[Encoder, pcm.AudioError] {
  let settings = packet_encoder.Settings { application: application, channels: channels, bitrate: bitrate, constant: false, loss_percent: 0, redundant: false };
  return Ok(Encoder { state: packet_encoder.encoder(settings)? });
}

pub function (own enc: Encoder) with_bitrate(bitrate: i32): Result[Encoder, pcm.AudioError] {
  let settings = packet_encoder.Settings { ...enc.state.settings, bitrate: bitrate };
  return Ok(Encoder { state: packet_encoder.configured(enc.state, settings)? });
}

// With `on`, each packet of the same duration has the same size.
pub function (own enc: Encoder) with_constant_size(on: boolean): Result[Encoder, pcm.AudioError] {
  let settings = packet_encoder.Settings { ...enc.state.settings, constant: on };
  return Ok(Encoder { state: packet_encoder.configured(enc.state, settings)? });
}

// Prepares the packets for the loss of `percent` of them.
pub function (own enc: Encoder) with_loss(percent: i32): Result[Encoder, pcm.AudioError] {
  let settings = packet_encoder.Settings { ...enc.state.settings, loss_percent: percent, redundant: percent > 0 };
  return Ok(Encoder { state: packet_encoder.configured(enc.state, settings)? });
}

// The samples per channel that a decoder gives before the first input.
pub function (enc: Encoder) lookahead(): i32 {
  return packet_encoder.lookahead(enc.state.settings.application);
}

// The entropy range after the last packet, which is equal to that of its
// decoder.
pub function (enc: Encoder) final_range(): u32 {
  return enc.state.final_range;
}

function valid_frame(size: i32): boolean {
  for valid in [120, 240, 480, 960, 1920, 2880] {
    if (size == valid) {
      return true;
    }
  }
  return false;
}

// Encodes `frame_size` samples per channel in one packet.
pub function (own enc: Encoder) encode(samples: [f32], frame_size: i32, max_bytes: i32): Result[Encoded, pcm.AudioError] {
  if (!valid_frame(frame_size) || samples.len() != frame_size * enc.state.settings.channels) {
    return Err(pcm.Header);
  }
  if (max_bytes < 3) {
    return Err(pcm.Limit);
  }
  for sample in samples {
    if (!sample.is_finite() || sample < -1.0f32 || sample > 1.0f32) {
      return Err(pcm.Sample);
    }
  }
  let done = packet_encoder.encode(enc.state, samples, frame_size, max_bytes)?;
  return Ok(Encoded { encoder: Encoder { state: done.encoder }, packet: done.packet });
}
```
