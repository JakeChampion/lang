# ALAC adaptive Rice residuals

This module decodes bounded Rice residuals and zero runs.
Every zero run must fit the current frame.
The predictor uses the valid output prefix and retains scratch capacity.
Coefficients go into a tap buffer that the caller keeps, so a packet makes no allocation for them.
This module is available under MPL-2.0. See `licenses/alac/NOTICE.txt`.

```fern
<<*>>=
// Derived from Project Symphonia's ALAC decoder.
// Copyright (c) 2019-2022 The Project Symphonia Developers.
// This Source Code Form is subject to the Mozilla Public License, v. 2.0.
// See licenses/alac/MPL-2.0.txt or https://mozilla.org/MPL/2.0/.

import "std/audio/alac/bits";
import "std/audio/alac/config";
import "std/audio/pcm";
import "std/u32";
import "std/u64";

pub struct Parameters { depth: i32, mode: i32, shift: i32, factor: u32, order: i32 }

// Keep predictor fields and the coefficient count within one packet extent.
// fern-lint: allow cyclomatic-complexity
pub function parameters(input: [u8], at: i64, info: config.Info, depth: i32): Result[(i64, Parameters), pcm.AudioError] {
  if (depth < 1 || depth > 32) {
    return Err(pcm.Unsupported);
  }
  if (info.pb < 0 || info.pb > 255) {
    return Err(pcm.Header);
  }
  let (end, header) = bits.read(input, at, 16)?;
  let mode = header >> 12u32;
  let shift = header >> 8u32 & 15u32;
  let factor = header >> 5u32 & 7u32;
  let order = header & 31u32;
  if (mode != 0u32 && mode != 15u32) {
    return Err(pcm.Header);
  }
  return Ok((end, Parameters { depth: depth, mode: mode as i32, shift: shift as i32, factor: factor * (info.pb as u32) >> 2u32, order: order as i32 }));
}

// Read the predictor coefficients of `parameters` into the prefix of `taps`.
pub function coefficients(input: [u8], at: i64, parameters: Parameters, own taps: i32[]): Result[(i64, i32[]), pcm.AudioError] {
  if (parameters.order < 0 || parameters.order > taps.len()) {
    return Err(pcm.Header);
  }
  let i = 0;
  while (parameters.order - i >= 2) {
    let (next, pair) = bits.read(input, at, 32)?;
    taps = taps.with(i, pair as i32 >> 16).with(i + 1, pair as i32 << 16 >> 16);
    at = next;
    i += 2;
  }
  if (i < parameters.order) {
    let (next, value) = bits.signed(input, at, 16)?;
    taps = taps.with(i, value);
    at = next;
  }
  return Ok((at, taps));
}

// Capped unary, escape, and shortened suffix rules form one bounded Rice code.
// fern-lint: allow cyclomatic-complexity
pub function rice(input: [u8], at: i64, k: i32, escape: i32): Result[(i64, u32), pcm.AudioError] {
  if (k < 0 || k > 31 || escape < 1 || escape > 32) {
    return Err(pcm.Header);
  }
  let size = input.len() as i64 * 8i64;
  if (at < 0i64 || at > size) {
    return Err(pcm.Header);
  }
  if (at == size) {
    return Err(pcm.Truncated);
  }
  // One window holds the nine-bit prefix with the escape or the suffix and its extra bit.
  let window = bits.window_prefix(input, at);
  let ones = (~window).leading_zeros();
  let prefix = if (ones < 9) { ones as u32 } else { 9u32 };
  let used = if (prefix == 9u32) { 9 } else { prefix as i32 + 1 };
  at += used as i64;
  if (at > size) {
    return Err(pcm.Truncated);
  }
  if (prefix == 9u32) {
    if (at + escape as i64 > size) {
      return Err(pcm.Truncated);
    }
    return Ok((at + escape as i64, (window << 9u64 >> (64 - escape) as u64) as u32));
  }
  if (k < 2) {
    return Ok((at, if (k == 1) { prefix } else { 0u32 }));
  }
  let base = (prefix as u64 << k as u64) - prefix as u64;
  at += (k - 1) as i64;
  if (at > size) {
    return Err(pcm.Truncated);
  }
  let suffix = window << used as u64 >> (65 - k) as u64;
  let value = base;
  if (suffix != 0u64) {
    at += 1i64;
    if (at > size) {
      return Err(pcm.Truncated);
    }
    value += (suffix << 1u64) + (window << (used + k - 1) as u64 >> 63u64) - 1u64;
  }
  if (value > 4294967295u64) {
    return Err(pcm.Header);
  }
  return Ok((at, value as u32));
}

// Adaptive history and zero-run syntax share one bounded frame walk.
// fern-lint: allow cyclomatic-complexity
pub function residuals(input: [u8], at: i64, info: config.Info, parameters: Parameters, own output: i32[], count: i32): Result[(i64, i32[]), pcm.AudioError] {
  if (count < 1 || count > output.len() || parameters.depth < 1 || parameters.depth > 32 || parameters.factor > 446u32 || info.kb < 0 || info.kb > 31 || info.mb < 0 || info.mb > 255) {
    return Err(pcm.Header);
  }
  let history = info.mb as u32;
  let toggle = 0u32;
  let i = 0;
  while (i < count) {
    let k = 31 - ((history >> 9u32) + 3u32).leading_zeros();
    let (next, raw) = rice(input, at, if (k < info.kb) { k } else { info.kb }, parameters.depth)?;
    at = next;
    let Some(value) = raw +? toggle else {
      return Err(pcm.Header);
    };
    output = output.with(i, (value >> 1u32) as i32 ^ -((value & 1u32) as i32));
    history = if (value > 65535u32) { 65535u32 } else { history - (parameters.factor * history >> 9u32) + parameters.factor * value };
    i += 1;
    toggle = 0u32;
    if (history < 128u32 && i < count) {
      let run_k = (if (history == 0u32) { 8 } else { history.leading_zeros() - 24 }) + (history + 16u32 >> 6u32) as i32;
      let (next_run, zeros) = rice(input, at, if (run_k < info.kb) { run_k } else { info.kb }, 16)?;
      at = next_run;
      if (zeros > (count - i) as u32) {
        return Err(pcm.Header);
      }
      for _ in 0..zeros as i32 {
        output = output.with(i, 0);
        i += 1;
      }
      toggle = if (zeros < 65535u32) { 1u32 } else { 0u32 };
      history = 0u32;
    }
  }
  return Ok((at, output));
}
```
