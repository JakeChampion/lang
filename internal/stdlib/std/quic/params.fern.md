# QUIC transport parameters

This module reads and writes QUIC transport parameters.

## Model

Transport parameters advertise connection limits and endpoint-specific values. Their wire representation uses parameter identifiers and byte payloads.

## Contracts

Client and server parameters have different validity rules. Duplicate, malformed, or out-of-range values must pass validation before connection use.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Param>>

<<4 pub function defaults(): Params>>

<<5 function __bad(reason: string): frames.FrameError>>

<<6 pub function decode(bytes: [u8], from_server: bool): Result[Params, frames.FrameError]>>

<<7 function __varint(bytes: [u8], at: i32, what: string): Result[(i64, i32), frames.FrameError]>>

<<8 pub function (id: Param) server_only(): bool>>

<<9 function __one(p: Params, id: Param, v: [u8]): Result[Params, frames.FrameError]>>

<<10 pub function encode(p: Params, server: bool): u8[]>>

<<11 function __put_int(own out: u8[], id: Param, v: i64, unset: i64): u8[]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes QUIC transport parameters.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
import "std/quic/frames";
import "std/array";
import "std/option";
import "std/i64";
```

### `3 pub enum Param`

```fern
<<3 pub enum Param>>=
// The parameters of RFC 9000 section 18.2.
@derive(cmp.Eq)
pub enum Param {
  OriginalDestinationConnectionId,
  MaxIdleTimeout,
  StatelessResetToken,
  MaxUdpPayloadSize,
  InitialMaxData,
  InitialMaxStreamDataBidiLocal,
  InitialMaxStreamDataBidiRemote,
  InitialMaxStreamDataUni,
  InitialMaxStreamsBidi,
  InitialMaxStreamsUni,
  AckDelayExponent,
  MaxAckDelay,
  DisableActiveMigration,
  PreferredAddress,
  ActiveConnectionIdLimit,
  InitialSourceConnectionId,
  RetrySourceConnectionId,
}

/// The parameter with the identifier n, or None for one that has no name here.
/// An endpoint ignores such a parameter.
// A table with one row for each parameter.
// fern-lint: allow cyclomatic-complexity
pub function param(n: i64): Option[Param] {
  match n {
    0 => Some(OriginalDestinationConnectionId),
    1 => Some(MaxIdleTimeout),
    2 => Some(StatelessResetToken),
    3 => Some(MaxUdpPayloadSize),
    4 => Some(InitialMaxData),
    5 => Some(InitialMaxStreamDataBidiLocal),
    6 => Some(InitialMaxStreamDataBidiRemote),
    7 => Some(InitialMaxStreamDataUni),
    8 => Some(InitialMaxStreamsBidi),
    9 => Some(InitialMaxStreamsUni),
    10 => Some(AckDelayExponent),
    11 => Some(MaxAckDelay),
    12 => Some(DisableActiveMigration),
    13 => Some(PreferredAddress),
    14 => Some(ActiveConnectionIdLimit),
    15 => Some(InitialSourceConnectionId),
    16 => Some(RetrySourceConnectionId),
    _ => None,
  }
}

/// The identifier of a parameter on the wire.
// A table with one row for each parameter.
// fern-lint: allow cyclomatic-complexity
pub function (id: Param) code(): i64 {
  match id {
    OriginalDestinationConnectionId => 0,
    MaxIdleTimeout => 1,
    StatelessResetToken => 2,
    MaxUdpPayloadSize => 3,
    InitialMaxData => 4,
    InitialMaxStreamDataBidiLocal => 5,
    InitialMaxStreamDataBidiRemote => 6,
    InitialMaxStreamDataUni => 7,
    InitialMaxStreamsBidi => 8,
    InitialMaxStreamsUni => 9,
    AckDelayExponent => 10,
    MaxAckDelay => 11,
    DisableActiveMigration => 12,
    PreferredAddress => 13,
    ActiveConnectionIdLimit => 14,
    InitialSourceConnectionId => 15,
    RetrySourceConnectionId => 16,
  }
}

pub struct Params {
  original_destination_connection_id: Option[u8[]],
  max_idle_timeout: i64,
  stateless_reset_token: Option[u8[]],
  max_udp_payload_size: i64,
  initial_max_data: i64,
  initial_max_stream_data_bidi_local: i64,
  initial_max_stream_data_bidi_remote: i64,
  initial_max_stream_data_uni: i64,
  initial_max_streams_bidi: i64,
  initial_max_streams_uni: i64,
  ack_delay_exponent: i64,
  max_ack_delay: i64,
  disable_active_migration: bool,
  preferred_address: Option[u8[]],
  active_connection_id_limit: i64,
  initial_source_connection_id: Option[u8[]],
  retry_source_connection_id: Option[u8[]],
}
```

### `4 pub function defaults(): Params`

```fern
<<4 pub function defaults(): Params>>=
pub function defaults(): Params {
  Params {
    original_destination_connection_id: None,
    max_idle_timeout: 0 as i64,
    stateless_reset_token: None,
    max_udp_payload_size: 65527 as i64,
    initial_max_data: 0 as i64,
    initial_max_stream_data_bidi_local: 0 as i64,
    initial_max_stream_data_bidi_remote: 0 as i64,
    initial_max_stream_data_uni: 0 as i64,
    initial_max_streams_bidi: 0 as i64,
    initial_max_streams_uni: 0 as i64,
    ack_delay_exponent: 3 as i64,
    max_ack_delay: 25 as i64,
    disable_active_migration: false,
    preferred_address: None,
    active_connection_id_limit: 2 as i64,
    initial_source_connection_id: None,
    retry_source_connection_id: None,
  }
}
```

### `5 function __bad(reason: string): frames.FrameError`

```fern
<<5 function __bad(reason: string): frames.FrameError>>=
function __bad(reason: string): frames.FrameError {
  frames.FrameError { code: frames.TransportParameterError, frame_type: 0 as i64, reason: reason }
}
```

### `6 pub function decode(bytes: [u8], from_server: bool): Result[Params, frames.FrameError]`

```fern
<<6 pub function decode(bytes: [u8], from_server: bool): Result[Params, frames.FrameError]>>=
pub function decode(bytes: [u8], from_server: bool): Result[Params, frames.FrameError] {
  let p = defaults();
  let seen: Param[] = [];
  let at = 0;
  while at < bytes.len() {
    let (n, a) = __varint(bytes, at, "parameter id")?;
    let (len, b) = __varint(bytes, a, "parameter length")?;
    if len > (bytes.len() - b) as i64 {
      return Err(__bad("parameter " + n.to_string() + " of " + len.to_string() + " bytes past the end"));
    }
    at = b + len as i32;
    if let Some(id) = param(n) {
      if seen.contains(id) {
        return Err(__bad("parameter " + n.to_string() + " sent twice"));
      }
      if id.server_only() && !from_server {
        return Err(__bad("a client sent parameter " + n.to_string() + ", which only a server may"));
      }
      seen = seen.append(id);
      p = __one(p, id, bytes[b:at])?;
    }
  }
  Ok(p)
}
```

### `7 function __varint(bytes: [u8], at: i32, what: string): Result[(i64, i32), frames.FrameError]`

```fern
<<7 function __varint(bytes: [u8], at: i32, what: string): Result[(i64, i32), frames.FrameError]>>=
function __varint(bytes: [u8], at: i32, what: string): Result[(i64, i32), frames.FrameError] {
  let v = frames.varint_at(bytes, at);
  if v < 0 {
    return Err(__bad(what + " cut short"));
  }
  Ok((v, frames.varint_end(bytes, at)))
}

function __int(v: [u8], id: Param): Result[i64, frames.FrameError] {
  let n = frames.varint_at(v, 0);
  if n >= 0 && frames.varint_end(v, 0) == v.len() {
    return Ok(n);
  }
  Err(__bad("parameter " + id.code().to_string() + " is not one integer"))
}

function __cid(v: [u8], id: Param): Result[u8[], frames.FrameError] {
  if v.len() > 20 {
    return Err(__bad("parameter " + id.code().to_string() + " is a connection id of " + v.len().to_string() + " bytes"));
  }
  Ok(__copy(v))
}
```

### `8 pub function (id: Param) server_only(): bool`

```fern
<<8 pub function (id: Param) server_only(): bool>>=
pub function (id: Param) server_only(): bool {
  id == OriginalDestinationConnectionId || id == StatelessResetToken || id == PreferredAddress || id == RetrySourceConnectionId
}
```

### `9 function __one(p: Params, id: Param, v: [u8]): Result[Params, frames.FrameError]`

```fern
<<9 function __one(p: Params, id: Param, v: [u8]): Result[Params, frames.FrameError]>>=
// A table with one row for each parameter.
// fern-lint: allow cyclomatic-complexity
function __one(p: Params, id: Param, v: [u8]): Result[Params, frames.FrameError] {
  match id {
    OriginalDestinationConnectionId => Ok(Params { ...p, original_destination_connection_id: Some(__cid(v, id)?) }),
    MaxIdleTimeout => Ok(Params { ...p, max_idle_timeout: __int(v, id)? }),
    StatelessResetToken => Ok(Params { ...p, stateless_reset_token: Some(__sized(v, v.len() == 16, "stateless reset token")?) }),
    MaxUdpPayloadSize => {
      let n = __int(v, id)?;
      __ranged(Params { ...p, max_udp_payload_size: n }, n >= 1200, "max_udp_payload_size", n)
    },
    InitialMaxData => Ok(Params { ...p, initial_max_data: __int(v, id)? }),
    InitialMaxStreamDataBidiLocal => Ok(Params { ...p, initial_max_stream_data_bidi_local: __int(v, id)? }),
    InitialMaxStreamDataBidiRemote => Ok(Params { ...p, initial_max_stream_data_bidi_remote: __int(v, id)? }),
    InitialMaxStreamDataUni => Ok(Params { ...p, initial_max_stream_data_uni: __int(v, id)? }),
    InitialMaxStreamsBidi => Ok(Params { ...p, initial_max_streams_bidi: __streams(v, id)? }),
    InitialMaxStreamsUni => Ok(Params { ...p, initial_max_streams_uni: __streams(v, id)? }),
    AckDelayExponent => {
      let n = __int(v, id)?;
      __ranged(Params { ...p, ack_delay_exponent: n }, n <= 20, "ack_delay_exponent", n)
    },
    MaxAckDelay => {
      let n = __int(v, id)?;
      __ranged(Params { ...p, max_ack_delay: n }, n < 16384, "max_ack_delay", n)
    },
    DisableActiveMigration => if v.len() == 0 { Ok(Params { ...p, disable_active_migration: true }) } else { Err(__bad("disable_active_migration with a value")) },
    PreferredAddress => Ok(Params { ...p, preferred_address: Some(__sized(v, v.len() >= 41, "preferred address")?) }),
    ActiveConnectionIdLimit => {
      let n = __int(v, id)?;
      __ranged(Params { ...p, active_connection_id_limit: n }, n >= 2, "active_connection_id_limit", n)
    },
    InitialSourceConnectionId => Ok(Params { ...p, initial_source_connection_id: Some(__cid(v, id)?) }),
    RetrySourceConnectionId => Ok(Params { ...p, retry_source_connection_id: Some(__cid(v, id)?) }),
  }
}

function __sized(v: [u8], ok: bool, name: string): Result[u8[], frames.FrameError] {
  if !ok {
    return Err(__bad("a " + name + " of " + v.len().to_string() + " bytes"));
  }
  Ok(__copy(v))
}

function __streams(v: [u8], id: Param): Result[i64, frames.FrameError] {
  let n = __int(v, id)?;
  if n > 1152921504606846976 {
    return Err(__bad("a stream limit over 2^60"));
  }
  Ok(n)
}

function __ranged(p: Params, ok: bool, name: string, n: i64): Result[Params, frames.FrameError] {
  if !ok {
    return Err(__bad(name + " of " + n.to_string()));
  }
  Ok(p)
}
```

### `10 pub function encode(p: Params, server: bool): u8[]`

```fern
<<10 pub function encode(p: Params, server: bool): u8[]>>=
pub function encode(p: Params, server: bool): u8[] {
  let d = defaults();
  let out: u8[] = [];
  if server {
    out = __put_bytes(out, OriginalDestinationConnectionId, p.original_destination_connection_id);
  }
  out = __put_int(out, MaxIdleTimeout, p.max_idle_timeout, d.max_idle_timeout);
  if server {
    out = __put_bytes(out, StatelessResetToken, p.stateless_reset_token);
  }
  out = __put_int(out, MaxUdpPayloadSize, p.max_udp_payload_size, d.max_udp_payload_size);
  out = __put_int(out, InitialMaxData, p.initial_max_data, d.initial_max_data);
  out = __put_int(out, InitialMaxStreamDataBidiLocal, p.initial_max_stream_data_bidi_local, d.initial_max_stream_data_bidi_local);
  out = __put_int(out, InitialMaxStreamDataBidiRemote, p.initial_max_stream_data_bidi_remote, d.initial_max_stream_data_bidi_remote);
  out = __put_int(out, InitialMaxStreamDataUni, p.initial_max_stream_data_uni, d.initial_max_stream_data_uni);
  out = __put_int(out, InitialMaxStreamsBidi, p.initial_max_streams_bidi, d.initial_max_streams_bidi);
  out = __put_int(out, InitialMaxStreamsUni, p.initial_max_streams_uni, d.initial_max_streams_uni);
  out = __put_int(out, AckDelayExponent, p.ack_delay_exponent, d.ack_delay_exponent);
  out = __put_int(out, MaxAckDelay, p.max_ack_delay, d.max_ack_delay);
  if p.disable_active_migration {
    out = frames.put_varint(frames.put_varint(out, DisableActiveMigration.code()), 0 as i64);
  }
  if server {
    out = __put_bytes(out, PreferredAddress, p.preferred_address);
  }
  out = __put_int(out, ActiveConnectionIdLimit, p.active_connection_id_limit, d.active_connection_id_limit);
  out = __put_bytes(out, InitialSourceConnectionId, p.initial_source_connection_id);
  if server {
    out = __put_bytes(out, RetrySourceConnectionId, p.retry_source_connection_id);
  }
  out
}
```

### `11 function __put_int(own out: u8[], id: Param, v: i64, unset: i64): u8[]`

```fern
<<11 function __put_int(own out: u8[], id: Param, v: i64, unset: i64): u8[]>>=
function __put_int(own out: u8[], id: Param, v: i64, unset: i64): u8[] {
  if v == unset {
    return out;
  }
  frames.put_varint(frames.put_varint(frames.put_varint(out, id.code()), frames.varint_len(v) as i64), v)
}

function __put_bytes(own out: u8[], id: Param, v: Option[u8[]]): u8[] {
  match v {
    Some(b) => {
      return frames.put_varint(frames.put_varint(out, id.code()), b.len() as i64).concat(b);
    },
    None => {
      return out;
    }
  }
}

function __copy(b: [u8]): u8[] {
  __bytes_owned(b)
}
```
