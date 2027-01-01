# Network address values

This module provides IP addresses, socket addresses, and network error types.

## Model

IP address values distinguish IPv4 from IPv6. A socket address combines an IP address and a port. Prefix values describe address blocks.

## Contracts

Text parsers return optional or error results for invalid addresses. Network failures retain a concrete error kind instead of only an operating-system message.

A program opens a Unix-domain or VSOCK socket only through `listen_unix`, `connect_unix` and `connect_vsock`. The `unix_listen`, `unix_connect` and `vsock_connect` builtins are reserved for the standard library (E097).

`is_global_ipv4` accepts a strict IPv4 literal only when its address is global. It returns false for invalid text and IPv6, and checks the text without constructing an address value.

## Executable example

```fern test name=std-net-example
import "std/net";

function main(): i32 {
  if (net.ipv4(127, 0, 0, 1).to_string() != "127.0.0.1") { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum IpAddr>>

<<4 function __zero_bytes(n: i32): u8[]>>

<<5 pub function ipv4(a: i32, b: i32, c: i32, d: i32): IpAddr>>

<<6 function __all_zero(b: u8[], from: i32, to: i32): bool>>

<<7 pub function (a: IpAddr) is_unspecified(): bool>>

<<8 function __nat64_bits(bits: i32): bool>>

<<9 pub function (a: IpAddr) packed_v4(): Option[i32]>>

<<10 impl cmp.Eq for IpAddr>>

<<11 function __v4_text(b: u8[]): string>>

<<12 pub function (a: IpAddr) to_string(): string>>

<<13 impl cmp.Eq for SocketAddr>>

<<14 pub function prefix_parse(s: string): Result[Prefix, AddrParseError]>>

<<15 function __prefix_bits(s: string, width: i32): i32>>

<<16 pub function (p: Prefix) contains(ip: IpAddr): bool>>

<<17 function __in_family(ip: IpAddr, v4: bool): u8[]>>

<<18 pub function (p: Prefix) to_string(): string>>

<<19 function __pieces(s: string, sep: i32): string[]>>

<<20 pub function ipv4_parse(s: string): Result[IpAddr, AddrParseError]>>

<<21 function __hex_digit(c: i32): i32>>

<<22 pub function ipv6_parse(s: string): Result[IpAddr, AddrParseError]>>

<<23 function __port(s: string): i32>>

<<24 pub function socket_addr_parse(s: string): Result[SocketAddr, AddrParseError]>>

<<25 function __net_errnos(): i32[]>>

<<26 pub function error_from_host(n: i32): NetError>>

<<27 function __net_error_index(e: NetError): i32>>

<<28 pub function (e: NetError) errno(): i32>>

<<29 function __net_error_message_high(e: NetError): string>>

<<30 pub function (e: NetError) to_string(): string>>

<<31 pub struct ListenOptions>>

<<32 pub function listen_options(): ListenOptions>>

<<33 pub enum Recv>>

<<34 pub function read_deadline(sock: Socket, max: i32, deadline: time.Duration): Result[Recv, NetError]>>

<<35 pub enum Shutdown>>

<<36 pub function set_nodelay(sock: Socket, on: bool): Result[(), NetError]>>

<<37 function __socket_ctl(sock: Socket, op: i32, on: bool): Result[(), NetError]>>

<<38 pub function udp_socket(addr: SocketAddr): Result[Socket, NetError]>>

<<39 pub function sender(from: [u8]): SocketAddr>>

<<40 pub function recv_from(sock: Socket, buf: u8[]): Result[(i32, SocketAddr), NetError]>>

<<41 function __tcp_socket(own s: Socket): Result[Socket, NetError]>>

<<42 pub function listen_unix(path: string, backlog: i32): Result[Socket, NetError]>>

<<43 function __name_of(sock: Socket, peer: bool): Result[SocketAddr, NetError]>>

<<44 pub function local_port(sock: Socket): Result[i32, NetError]>>

<<45 impl cmp.Eq for NetError>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides IP addresses, socket addresses, and network error types.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/builder";
import "std/i32";
import "std/errno";
import "core/error";
import "std/time";
import "std/async";
import "std/option";
import "core/cmp";
```

### `3 pub enum IpAddr`

```fern
<<3 pub enum IpAddr>>=
pub enum IpAddr {
  V4(u8[]),
  V6(u8[]),
}

pub struct SocketAddr {
  ip: IpAddr,
  port: i32,
}

pub enum NetError {
  AddrInUse,
  AddrNotAvailable,
  ConnectionRefused,
  ConnectionReset,
  ConnectionAborted,
  TimedOut,
  WouldBlock,
  InProgress,
  NetworkUnreachable,
  HostUnreachable,
  Interrupted,
  Other(i32),
}
```

### `4 function __zero_bytes(n: i32): u8[]`

```fern
<<4 function __zero_bytes(n: i32): u8[]>>=
function __zero_bytes(n: i32): u8[] {
  let out: u8[] = [];
  let i = 0;
  while i < n {
    out = out.append(0 as u8);
    i += 1;
  }
  out
}
```

### `5 pub function ipv4(a: i32, b: i32, c: i32, d: i32): IpAddr`

```fern
<<5 pub function ipv4(a: i32, b: i32, c: i32, d: i32): IpAddr>>=
pub function ipv4(a: i32, b: i32, c: i32, d: i32): IpAddr {
  let out: u8[] = [];
  out = out.append((a & 255) as u8);
  out = out.append((b & 255) as u8);
  out = out.append((c & 255) as u8);
  out = out.append((d & 255) as u8);
  V4(out)
}

pub function ipv6(bytes: u8[]): Option[IpAddr] {
  if bytes.len() != 16 {
    return None;
  }
  Some(V6(bytes))
}

pub function ipv4_unspecified(): IpAddr {
  ipv4(0, 0, 0, 0)
}

pub function ipv6_unspecified(): IpAddr {
  V6(__zero_bytes(16))
}

pub function ipv4_loopback(): IpAddr {
  ipv4(127, 0, 0, 1)
}

pub function ipv6_loopback(): IpAddr {
  let b = __zero_bytes(15);
  V6(b.append(1 as u8))
}

pub function socket_addr(ip: IpAddr, port: i32): SocketAddr {
  SocketAddr { ip: ip, port: port }
}

pub function (a: IpAddr) bytes(): u8[] {
  match a {
    V4(b) => {
      return b;
    },
    V6(b) => {
      return b;
    }
  }
}

pub function (a: IpAddr) is_v4(): bool {
  match a {
    V4(b) => {
      return true;
    },
    V6(b) => {
      return false;
    }
  }
}

pub function (a: IpAddr) is_v6(): bool {
  !a.is_v4()
}
```

### `6 function __all_zero(b: u8[], from: i32, to: i32): bool`

```fern
<<6 function __all_zero(b: u8[], from: i32, to: i32): bool>>=
function __all_zero(b: u8[], from: i32, to: i32): bool {
  let i = from;
  while i < to {
    if b[i] != 0 {
      return false;
    }
    i += 1;
  }
  true
}
```

### `7 pub function (a: IpAddr) is_unspecified(): bool`

```fern
<<7 pub function (a: IpAddr) is_unspecified(): bool>>=
pub function (a: IpAddr) is_unspecified(): bool {
  let b = a.bytes();
  __all_zero(b, 0, b.len())
}

pub function (a: IpAddr) is_loopback(): bool {
  match a {
    V4(b) => {
      return b[0] == 127;
    },
    V6(b) => {
      return __all_zero(b, 0, 15) && b[15] == 1;
    }
  }
}

pub function (a: IpAddr) is_private(): bool {
  match a {
    V4(b) => {
      if b[0] == 10 {
        return true;
      }
      if b[0] == 172 && (b[1] & 240) == 16 {
        return true;
      }
      return b[0] == 192 && b[1] == 168;
    },
    V6(b) => {
      return (b[0] & 254) == 252;
    }
  }
}

pub function (a: IpAddr) is_link_local(): bool {
  match a {
    V4(b) => {
      return b[0] == 169 && b[1] == 254;
    },
    V6(b) => {
      return b[0] == 254 && (b[1] & 192) == 128;
    }
  }
}

pub function (a: IpAddr) is_multicast(): bool {
  match a {
    V4(b) => {
      return (b[0] & 240) == 224;
    },
    V6(b) => {
      return b[0] == 255;
    }
  }
}

pub function (a: IpAddr) is_v4_mapped(): bool {
  match a {
    V4(b) => {
      return false;
    },
    V6(b) => {
      return __all_zero(b, 0, 10) && b[10] == 255 && b[11] == 255;
    }
  }
}

pub function (a: IpAddr) to_canonical(): IpAddr {
  if !a.is_v4_mapped() {
    return a;
  }
  let b = a.bytes();
  ipv4(b[12] as i32, b[13] as i32, b[14] as i32, b[15] as i32)
}

pub function (a: IpAddr) is_global(): bool {
  match a {
    V4(b) => {
      return !__v4_special(b);
    },
    V6(b) => {
      match __carried_v4(b) {
        Some(inner) => {
          return !__v4_special(inner);
        },
        None => {
          if __local_nat64(b) {
            return __local_nat64_global(b);
          }
          return !__v6_special(b);
        }
      }
    }
  }
}

pub function (a: IpAddr) embedded_v4(bits: i32): Option[IpAddr] {
  match a {
    V4(b) => {
      return None;
    },
    V6(b) => {
      if !__nat64_bits(bits) {
        return None;
      }
      return Some(V4(__nat64_bytes(b, bits)));
    }
  }
}
```

### `8 function __nat64_bits(bits: i32): bool`

```fern
<<8 function __nat64_bits(bits: i32): bool>>=
function __nat64_bits(bits: i32): bool {
  bits == 96 || bits == 64 || bits == 56 || bits == 48 || bits == 40 || bits == 32
}

function __nat64_bytes(b: u8[], bits: i32): u8[] {
  let out: u8[] = [];
  let at = bits / 8;
  while out.len() < 4 {
    if at != 8 {
      out = out.append(b[at]);
    }
    at += 1;
  }
  out
}

function __local_nat64(b: u8[]): bool {
  b[0] == 0 && b[1] == 100 && b[2] == 255 && b[3] == 155 && b[4] == 0 && b[5] == 1
}

function __local_nat64_global(b: u8[]): bool {
  let lengths: i32[] = [48, 56, 64, 96];
  let i = 0;
  while i < lengths.len() {
    if __nat64_laid_out(b, lengths[i]) && __v4_special(__nat64_bytes(b, lengths[i])) {
      return false;
    }
    i += 1;
  }
  true
}

function __nat64_laid_out(b: u8[], bits: i32): bool {
  let start = bits / 8;
  let end = start + 4;
  if start <= 8 {
    end += 1;
    if b[8] != 0 {
      return false;
    }
  }
  __all_zero(b, end, 16) && !__all_zero(__nat64_bytes(b, bits), 0, 4)
}

function __v4_special(b: u8[]): bool {
  __v4_special_octets(b[0] as i32, b[1] as i32, b[2] as i32)
}

function __v4_special_octets(a: i32, b: i32, c: i32): bool {
  __v4_low_blocks(a, b) || __v4_doc_blocks(a, b, c) || (a & 240) >= 224
}

function __v4_low_blocks(a: i32, b: i32): bool {
  if a == 0 || a == 10 || a == 127 {
    return true;
  }
  if a == 100 && (b & 192) == 64 {
    return true;
  }
  if a == 169 && b == 254 {
    return true;
  }
  a == 172 && (b & 240) == 16
}

function __v4_doc_blocks(a: i32, b: i32, c: i32): bool {
  if a == 192 {
    return b == 168 || b == 0 && (c == 0 || c == 2);
  }
  if a == 198 {
    return (b & 254) == 18 || b == 51 && c == 100;
  }
  a == 203 && b == 0 && c == 113
}

function __v6_special(b: u8[]): bool {
  if __all_zero(b, 0, 15) {
    return b[15] == 0 || b[15] == 1;
  }
  if (b[0] & 254) == 252 || b[0] == 255 {
    return true;
  }
  if b[0] == 254 && (b[1] & 192) == 128 {
    return true;
  }
  b[0] == 32 && b[1] == 1 && b[2] == 13 && b[3] == 184
}

function __carried_v4(b: u8[]): Option[u8[]] {
  if __all_zero(b, 0, 10) && b[10] == 255 && b[11] == 255 {
    return Some([b[12], b[13], b[14], b[15]]);
  }
  let head = b[0] as i32 << 24 | b[1] as i32 << 16 | b[2] as i32 << 8 | b[3] as i32;
  if head == 6619035 && __all_zero(b, 4, 12) {
    return Some([b[12], b[13], b[14], b[15]]);
  }
  if head >> 16 == 8194 {
    return Some([b[2], b[3], b[4], b[5]]);
  }
  None
}
```

### `9 pub function (a: IpAddr) packed_v4(): Option[i32]`

```fern
<<9 pub function (a: IpAddr) packed_v4(): Option[i32]>>=
pub function (a: IpAddr) packed_v4(): Option[i32] {
  match a {
    V4(b) => {
      let p = b[0] as i32 | b[1] as i32 << 8 | b[2] as i32 << 16 | b[3] as i32 << 24;
      return Some(p);
    },
    V6(b) => {
      return None;
    }
  }
}

pub function (a: IpAddr) eq(other: IpAddr): bool {
  if a.is_v4() != other.is_v4() {
    return false;
  }
  let x = a.bytes();
  let y = other.bytes();
  let i = 0;
  while i < x.len() {
    if x[i] != y[i] {
      return false;
    }
    i += 1;
  }
  true
}
```

### `10 impl cmp.Eq for IpAddr`

```fern
<<10 impl cmp.Eq for IpAddr>>=
impl cmp.Eq for IpAddr {}

impl cmp.Display for IpAddr {}
```

### `11 function __v4_text(b: u8[]): string`

```fern
<<11 function __v4_text(b: u8[]): string>>=
function __v4_text(b: u8[]): string {
  (b[0] as i32).to_string() + "." + (b[1] as i32).to_string() + "." + (b[2] as i32).to_string() + "." + (b[3] as i32).to_string()
}

function __v6_groups(b: u8[]): i32[] {
  let g: i32[] = [];
  let i = 0;
  while i < 8 {
    g = g.append(b[2 * i] as i32 << 8 | b[2 * i + 1] as i32);
    i += 1;
  }
  g
}

function __v6_zero_run(g: i32[]): (i32, i32) {
  let best_start = -1;
  let best_len = 0;
  let i = 0;
  while i < g.len() {
    let j = i;
    while j < g.len() && g[j] == 0 {
      j += 1;
    }
    if j - i > best_len {
      best_start = i;
      best_len = j - i;
    }
    if j == i {
      i += 1;
    } else {
      i = j;
    }
  }
  if best_len < 2 {
    return (-1, 0);
  }
  (best_start, best_len)
}

function __v6_join(g: i32[], from: i32, to: i32): string {
  let out = "";
  let i = from;
  while i < to {
    if i > from {
      out += ":";
    }
    out += g[i].to_string_radix(16);
    i += 1;
  }
  out
}

function __v6_text(b: u8[]): string {
  let g = __v6_groups(b);
  if __all_zero(b, 0, 10) && b[10] == 255 && b[11] == 255 {
    let tail: u8[] = [];
    tail = tail.append(b[12]);
    tail = tail.append(b[13]);
    tail = tail.append(b[14]);
    tail = tail.append(b[15]);
    return "::ffff:" + __v4_text(tail);
  }
  let run: (i32, i32) = __v6_zero_run(g);
  if run.0 < 0 {
    return __v6_join(g, 0, 8);
  }
  __v6_join(g, 0, run.0) + "::" + __v6_join(g, run.0 + run.1, 8)
}
```

### `12 pub function (a: IpAddr) to_string(): string`

```fern
<<12 pub function (a: IpAddr) to_string(): string>>=
pub function (a: IpAddr) to_string(): string {
  match a {
    V4(b) => {
      return __v4_text(b);
    },
    V6(b) => {
      return __v6_text(b);
    }
  }
}

pub function (s: SocketAddr) to_string(): string {
  if s.ip.is_v4() {
    return s.ip.to_string() + ":" + s.port.to_string();
  }
  "[" + s.ip.to_string() + "]:" + s.port.to_string()
}

pub function (s: SocketAddr) eq(other: SocketAddr): bool {
  s.port == other.port && s.ip.eq(other.ip)
}
```

### `13 impl cmp.Eq for SocketAddr`

```fern
<<13 impl cmp.Eq for SocketAddr>>=
impl cmp.Eq for SocketAddr {}

impl cmp.Display for SocketAddr {}

pub struct Prefix {
  ip: IpAddr,
  bits: i32,
}
```

### `14 pub function prefix_parse(s: string): Result[Prefix, AddrParseError]`

```fern
<<14 pub function prefix_parse(s: string): Result[Prefix, AddrParseError]>>=
pub function prefix_parse(s: string): Result[Prefix, AddrParseError] {
  match __prefix(s) {
    Some(a) => {
      return Ok(a);
    },
    None => {
      return Err(AddrParseError { text: s, kind: NetworkPrefix });
    }
  }
}

function __prefix(s: string): Option[Prefix] {
  let slash = s.index_of("/");
  let text = s;
  if let Some(at) = slash {
    text = s.slice_snap(0, at);
  }
  match __ip(text) {
    Some(ip) => {
      let width = ip.bytes().len() * 8;
      let bits = width;
      if let Some(at) = slash {
        bits = __prefix_bits(s.slice_snap(at + 1, s.len()), width);
      }
      if bits < 0 || !__host_bits_clear(ip.bytes(), bits) {
        return None;
      }
      if ip.is_v4_mapped() && bits >= 96 {
        return Some(Prefix { ip: ip.to_canonical(), bits: bits - 96 });
      }
      return Some(Prefix { ip: ip, bits: bits });
    },
    None => {
      return None;
    }
  }
}
```

### `15 function __prefix_bits(s: string, width: i32): i32`

```fern
<<15 function __prefix_bits(s: string, width: i32): i32>>=
function __prefix_bits(s: string, width: i32): i32 {
  if s.len() == 0 || s.len() > 3 {
    return 0 - 1;
  }
  let n = 0;
  for b in s.bytes() {
    if b < 48 as u8 || b > 57 as u8 {
      return 0 - 1;
    }
    n = n * 10 + (b - 48 as u8) as i32;
  }
  if n > width {
    return 0 - 1;
  }
  n
}

function __host_bits_clear(b: u8[], bits: i32): bool {
  let i = 0;
  while i < b.len() {
    let keep = bits - i * 8;
    if keep < 8 && (b[i] as i32 & __low_mask(keep)) != 0 {
      return false;
    }
    i += 1;
  }
  true
}

function __low_mask(keep: i32): i32 {
  if keep <= 0 {
    return 255;
  }
  255 >> keep
}
```

### `16 pub function (p: Prefix) contains(ip: IpAddr): bool`

```fern
<<16 pub function (p: Prefix) contains(ip: IpAddr): bool>>=
pub function (p: Prefix) contains(ip: IpAddr): bool {
  let a = p.ip.bytes();
  let b = __in_family(ip, a.len() == 4);
  if a.len() != b.len() {
    return false;
  }
  let i = 0;
  while i * 8 < p.bits && i < a.len() {
    let keep = p.bits - i * 8;
    let mask = 255 ^ __low_mask(keep);
    if (a[i] as i32 & mask) != (b[i] as i32 & mask) {
      return false;
    }
    i += 1;
  }
  true
}
```

### `17 function __in_family(ip: IpAddr, v4: bool): u8[]`

```fern
<<17 function __in_family(ip: IpAddr, v4: bool): u8[]>>=
function __in_family(ip: IpAddr, v4: bool): u8[] {
  if v4 {
    return ip.to_canonical().bytes();
  }
  match ip {
    V4(b) => {
      return [0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 0 as u8, 255 as u8, 255 as u8, b[0], b[1], b[2], b[3]];
    },
    V6(b) => {
      return b;
    }
  }
}
```

### `18 pub function (p: Prefix) to_string(): string`

```fern
<<18 pub function (p: Prefix) to_string(): string>>=
pub function (p: Prefix) to_string(): string {
  p.ip.to_string() + "/" + p.bits.to_string()
}

impl cmp.Display for Prefix {}
```

### `19 function __pieces(s: string, sep: i32): string[]`

```fern
<<19 function __pieces(s: string, sep: i32): string[]>>=
function __pieces(s: string, sep: i32): string[] {
  let out: string[] = [];
  let start = 0;
  let i = 0;
  while i < s.len() {
    if s[i] as i32 == sep {
      out = out.append(slice_unchecked(s, start, i) + "");
      start = i + 1;
    }
    i += 1;
  }
  out.append(slice_unchecked(s, start, s.len()) + "")
}

function __has_byte(s: string, b: i32): bool {
  let i = 0;
  while i < s.len() {
    if s[i] as i32 == b {
      return true;
    }
    i += 1;
  }
  false
}

function __octet(s: string, from: i32, sep: i32): i32 {
  let i = from;
  let v = 0;
  while i < s.len() && s[i] as i32 != sep {
    let c = s[i] as i32;
    if c < 48 || c > 57 || i - from == 3 || i > from && s[from] == 48 {
      return -1;
    }
    v = v * 10 + (c - 48);
    i += 1;
  }
  if i == from || v > 255 {
    return -1;
  }
  v | i << 8
}
```

### `20 pub function ipv4_parse(s: string): Result[IpAddr, AddrParseError]`

```fern
<<20 pub function ipv4_parse(s: string): Result[IpAddr, AddrParseError]>>=
pub function ipv4_parse(s: string): Result[IpAddr, AddrParseError] {
  match __ipv4(s) {
    Some(a) => {
      return Ok(a);
    },
    None => {
      return Err(AddrParseError { text: s, kind: Ipv4Addr });
    }
  }
}

function __ipv4_bits(s: string): i64 {
  let a = __octet(s, 0, 46);
  if a < 0 || a >> 8 >= s.len() {
    return -1i64;
  }
  let b = __octet(s, (a >> 8) + 1, 46);
  if b < 0 || b >> 8 >= s.len() {
    return -1i64;
  }
  let c = __octet(s, (b >> 8) + 1, 46);
  if c < 0 || c >> 8 >= s.len() {
    return -1i64;
  }
  let d = __octet(s, (c >> 8) + 1, 46);
  if d < 0 || d >> 8 != s.len() {
    return -1i64;
  }
  (a & 255) as i64 << 24 | (b & 255) as i64 << 16 | (c & 255) as i64 << 8 | (d & 255) as i64
}

function __ipv4(s: string): Option[IpAddr] {
  let bits = __ipv4_bits(s);
  if bits < 0i64 {
    return None;
  }
  Some(V4([(bits >> 24 & 255i64) as u8, (bits >> 16 & 255i64) as u8, (bits >> 8 & 255i64) as u8, (bits & 255i64) as u8]))
}

// Test a literal without constructing an IpAddr and its byte array.
pub function is_global_ipv4(s: string): bool {
  let bits = __ipv4_bits(s);
  bits >= 0i64 && !__v4_special_octets((bits >> 24) as i32, (bits >> 16 & 255i64) as i32, (bits >> 8 & 255i64) as i32)
}

pub function is_ipv4(s: string): bool {
  let at = 0;
  let n = 0;
  while n < 4 {
    let o = __octet(s, at, 46);
    if o < 0 {
      return false;
    }
    at = (o >> 8) + 1;
    n += 1;
  }
  at == s.len() + 1
}
```

### `21 function __hex_digit(c: i32): i32`

```fern
<<21 function __hex_digit(c: i32): i32>>=
function __hex_digit(c: i32): i32 {
  if c >= 48 && c <= 57 {
    return c - 48;
  }
  if c >= 97 && c <= 102 {
    return c - 87;
  }
  if c >= 65 && c <= 70 {
    return c - 55;
  }
  -1
}

function __v6_group(s: string): i32 {
  let n = s.len();
  if n == 0 || n > 4 {
    return -1;
  }
  let v = 0;
  let i = 0;
  while i < n {
    let d = __hex_digit(s[i] as i32);
    if d < 0 {
      return -1;
    }
    v = v << 4 | d;
    i += 1;
  }
  v
}

function __v6_side(s: string, v4_tail: bool): Option[i32[]] {
  let groups: i32[] = [];
  if s.len() == 0 {
    return Some(groups);
  }
  let parts = __pieces(s, 58);
  let i = 0;
  while i < parts.len() {
    let last = i == parts.len() - 1;
    if last && v4_tail && __has_byte(parts[i], 46) {
      match __ipv4(parts[i]) {
        Some(v4) => {
          let b = v4.bytes();
          groups = groups.append(b[0] as i32 << 8 | b[1] as i32);
          groups = groups.append(b[2] as i32 << 8 | b[3] as i32);
        },
        None => {
          return None;
        }
      }
    } else {
      let g = __v6_group(parts[i]);
      if g < 0 {
        return None;
      }
      groups = groups.append(g);
    }
    i += 1;
  }
  Some(groups)
}

function __find_double_colon(s: string): i32 {
  let i = 0;
  while i + 1 < s.len() {
    if s[i] == 58 && s[i + 1] == 58 {
      return i;
    }
    i += 1;
  }
  -1
}

function __v6_from_groups(left: i32[], right: i32[]): IpAddr {
  let out: u8[] = [];
  let i = 0;
  while i < left.len() {
    out = out.append((left[i] >> 8) as u8);
    out = out.append((left[i] & 255) as u8);
    i += 1;
  }
  let zeros = 8 - left.len() - right.len();
  let z = 0;
  while z < zeros {
    out = out.append(0 as u8);
    out = out.append(0 as u8);
    z += 1;
  }
  let j = 0;
  while j < right.len() {
    out = out.append((right[j] >> 8) as u8);
    out = out.append((right[j] & 255) as u8);
    j += 1;
  }
  V6(out)
}

function __v6_compressed(s: string, at: i32): Option[IpAddr] {
  let left_text = slice_unchecked(s, 0, at) + "";
  let right_text = slice_unchecked(s, at + 2, s.len()) + "";
  if __find_double_colon(right_text) >= 0 {
    return None;
  }
  let left: i32[] = [];
  match __v6_side(left_text, false) {
    Some(g) => {
      left = g;
    },
    None => {
      return None;
    }
  }
  let right: i32[] = [];
  match __v6_side(right_text, true) {
    Some(g) => {
      right = g;
    },
    None => {
      return None;
    }
  }
  if left.len() + right.len() > 7 {
    return None;
  }
  Some(__v6_from_groups(left, right))
}
```

### `22 pub function ipv6_parse(s: string): Result[IpAddr, AddrParseError]`

```fern
<<22 pub function ipv6_parse(s: string): Result[IpAddr, AddrParseError]>>=
pub function ipv6_parse(s: string): Result[IpAddr, AddrParseError] {
  match __ipv6(s) {
    Some(a) => {
      return Ok(a);
    },
    None => {
      return Err(AddrParseError { text: s, kind: Ipv6Addr });
    }
  }
}

function __ipv6(s: string): Option[IpAddr] {
  if s.len() == 0 {
    return None;
  }
  let at = __find_double_colon(s);
  if at >= 0 {
    return __v6_compressed(s, at);
  }
  match __v6_side(s, true) {
    Some(g) => {
      if g.len() != 8 {
        return None;
      }
      return Some(__v6_from_groups(g, []));
    },
    None => {
      return None;
    }
  }
}

pub function ip_parse(s: string): Result[IpAddr, AddrParseError] {
  match __ip(s) {
    Some(a) => {
      return Ok(a);
    },
    None => {
      return Err(AddrParseError { text: s, kind: IpAddress });
    }
  }
}

function __ip(s: string): Option[IpAddr] {
  if __has_byte(s, 58) {
    return __ipv6(s);
  }
  __ipv4(s)
}

// AddrParseError is text a parser refused, and what it was asked to read.
pub struct AddrParseError { text: string, kind: AddrKind }

pub enum AddrKind {
  Ipv4Addr,
  Ipv6Addr,
  IpAddress,
  SocketAddress,
  NetworkPrefix,
}

pub function (e: AddrParseError) message(): string {
  let what = "an IP address";
  match e.kind {
    Ipv4Addr => {
      what = "an IPv4 address";
    },
    Ipv6Addr => {
      what = "an IPv6 address";
    },
    SocketAddress => {
      what = "a socket address";
    },
    NetworkPrefix => {
      what = "a network prefix with its host bits clear";
    },
    IpAddress => {}
  }
  "\"" + e.text + "\" is not " + what
}

pub function (e: AddrParseError) to_string(): string {
  e.message()
}

impl error.Error for AddrParseError {}

impl cmp.Display for AddrParseError {}
```

### `23 function __port(s: string): i32`

```fern
<<23 function __port(s: string): i32>>=
function __port(s: string): i32 {
  let n = s.len();
  if n == 0 || n > 5 {
    return -1;
  }
  let v = 0;
  let i = 0;
  while i < n {
    let c = s[i] as i32;
    if c < 48 || c > 57 {
      return -1;
    }
    v = v * 10 + (c - 48);
    i += 1;
  }
  if v > 65535 {
    return -1;
  }
  v
}

function __socket_addr_bracketed(s: string): Option[SocketAddr] {
  let close = -1;
  let i = 1;
  while i < s.len() {
    if s[i] == 93 {
      close = i;
      i = s.len();
    }
    i += 1;
  }
  if close < 0 || close + 1 >= s.len() || s[close + 1] != 58 {
    return None;
  }
  let port = __port(slice_unchecked(s, close + 2, s.len()) + "");
  if port < 0 {
    return None;
  }
  match __ipv6(slice_unchecked(s, 1, close) + "") {
    Some(ip) => {
      return Some(SocketAddr { ip: ip, port: port });
    },
    None => {
      return None;
    }
  }
}
```

### `24 pub function socket_addr_parse(s: string): Result[SocketAddr, AddrParseError]`

```fern
<<24 pub function socket_addr_parse(s: string): Result[SocketAddr, AddrParseError]>>=
pub function socket_addr_parse(s: string): Result[SocketAddr, AddrParseError] {
  match __socket_addr(s) {
    Some(a) => {
      return Ok(a);
    },
    None => {
      return Err(AddrParseError { text: s, kind: SocketAddress });
    }
  }
}

function __socket_addr(s: string): Option[SocketAddr] {
  if s.len() > 0 && s[0] == 91 {
    return __socket_addr_bracketed(s);
  }
  let colon = -1;
  let i = 0;
  while i < s.len() {
    if s[i] == 58 {
      colon = i;
    }
    i += 1;
  }
  if colon < 0 {
    return None;
  }
  let port = __port(slice_unchecked(s, colon + 1, s.len()) + "");
  if port < 0 {
    return None;
  }
  match __ipv4(slice_unchecked(s, 0, colon) + "") {
    Some(ip) => {
      return Some(SocketAddr { ip: ip, port: port });
    },
    None => {
      return None;
    }
  }
}
```

### `25 function __net_errnos(): i32[]`

```fern
<<25 function __net_errnos(): i32[]>>=
function __net_errnos(): i32[] {
  [errno.EADDRINUSE, errno.EADDRNOTAVAIL, errno.ECONNREFUSED, errno.ECONNRESET, errno.ECONNABORTED, errno.ETIMEDOUT, errno.EAGAIN, errno.EINPROGRESS, errno.ENETUNREACH, errno.EHOSTUNREACH, errno.EINTR]
}

function __net_error_at(i: i32, n: i32): NetError {
  if i == 0 {
    return AddrInUse;
  }
  if i == 1 {
    return AddrNotAvailable;
  }
  if i == 2 {
    return ConnectionRefused;
  }
  if i == 3 {
    return ConnectionReset;
  }
  if i == 4 {
    return ConnectionAborted;
  }
  if i == 5 {
    return TimedOut;
  }
  __net_error_at_high(i, n)
}

function __net_error_at_high(i: i32, n: i32): NetError {
  if i == 6 {
    return WouldBlock;
  }
  if i == 7 {
    return InProgress;
  }
  if i == 8 {
    return NetworkUnreachable;
  }
  if i == 9 {
    return HostUnreachable;
  }
  if i == 10 {
    return Interrupted;
  }
  Other(n)
}
```

### `26 pub function error_from_host(n: i32): NetError`

```fern
<<26 pub function error_from_host(n: i32): NetError>>=
pub function error_from_host(n: i32): NetError {
  let e = errno.from_host(n);
  let table = __net_errnos();
  let i = 0;
  while i < table.len() {
    if table[i] == e {
      return __net_error_at(i, e);
    }
    i += 1;
  }
  Other(e)
}
```

### `27 function __net_error_index(e: NetError): i32`

```fern
<<27 function __net_error_index(e: NetError): i32>>=
function __net_error_index(e: NetError): i32 {
  match e {
    AddrInUse => {
      return 0;
    },
    AddrNotAvailable => {
      return 1;
    },
    ConnectionRefused => {
      return 2;
    },
    ConnectionReset => {
      return 3;
    },
    ConnectionAborted => {
      return 4;
    },
    TimedOut => {
      return 5;
    },
    WouldBlock => {
      return 6;
    },
    InProgress => {
      return 7;
    },
    NetworkUnreachable => {
      return 8;
    },
    HostUnreachable => {
      return 9;
    },
    Interrupted => {
      return 10;
    },
    Other(n) => {
      return -1;
    }
  }
}
```

### `28 pub function (e: NetError) errno(): i32`

```fern
<<28 pub function (e: NetError) errno(): i32>>=
pub function (e: NetError) errno(): i32 {
  match e {
    Other(n) => {
      return n;
    },
    _ => {
      return __net_errnos()[__net_error_index(e)];
    }
  }
}

pub function (e: NetError) message(): string {
  match e {
    AddrInUse => {
      return "Address already in use";
    },
    AddrNotAvailable => {
      return "Cannot assign requested address";
    },
    ConnectionRefused => {
      return "Connection refused";
    },
    ConnectionReset => {
      return "Connection reset by peer";
    },
    ConnectionAborted => {
      return "Software caused connection abort";
    },
    TimedOut => {
      return "Connection timed out";
    },
    _ => {
      return __net_error_message_high(e);
    }
  }
}
```

### `29 function __net_error_message_high(e: NetError): string`

```fern
<<29 function __net_error_message_high(e: NetError): string>>=
function __net_error_message_high(e: NetError): string {
  match e {
    WouldBlock => {
      return "Resource temporarily unavailable";
    },
    InProgress => {
      return "Operation now in progress";
    },
    NetworkUnreachable => {
      return "Network is unreachable";
    },
    HostUnreachable => {
      return "No route to host";
    },
    Interrupted => {
      return "Interrupted system call";
    },
    Other(n) => {
      return "Network error (errno " + n.to_string() + ")";
    },
    _ => {
      return "";
    }
  }
}
```

### `30 pub function (e: NetError) to_string(): string`

```fern
<<30 pub function (e: NetError) to_string(): string>>=
pub function (e: NetError) to_string(): string {
  e.message()
}

pub function (e: NetError) eq(other: NetError): bool {
  let i = __net_error_index(e);
  if i != __net_error_index(other) {
    return false;
  }
  i >= 0 || e.errno() == other.errno()
}

pub function (e: NetError) ipv6_unavailable(): bool {
  e.eq(AddrNotAvailable) || e.errno() == errno.EAFNOSUPPORT
}
```

### `31 pub struct ListenOptions`

```fern
<<31 pub struct ListenOptions>>=
pub struct ListenOptions {
  backlog: i32,
  reuse_port: bool,
}
```

### `32 pub function listen_options(): ListenOptions`

```fern
<<32 pub function listen_options(): ListenOptions>>=
pub function listen_options(): ListenOptions {
  ListenOptions { backlog: 128, reuse_port: false }
}

pub function listen_with(port: i32, opts: ListenOptions): Result[Socket, NetError] {
  listen_at(socket_addr(ipv4_unspecified(), port), opts)
}

pub function listen_at(addr: SocketAddr, opts: ListenOptions): Result[Socket, NetError] {
  __socket_open(tcp_listen_with(addr.ip.bytes(), addr.port, opts.backlog, opts.reuse_port))
}

// listen_any listens on every local address: one dual-stack socket where the host has IPv6, IPv4 alone elsewhere and on wasi.
pub function listen_any(port: i32, opts: ListenOptions): Result[Socket, NetError] {
  if target_os() != "wasi" {
    match listen_at(socket_addr(ipv6_unspecified(), port), opts) {
      Ok(fd) => {
        return Ok(fd);
      },
      Err(e) => {
        if !e.ipv6_unavailable() {
          return Err(e);
        }
      }
    }
  }
  listen_at(socket_addr(ipv4_unspecified(), port), opts)
}

pub function read(sock: Socket, buf: u8[]): Result[i32, NetError] {
  __socket_count(tcp_recv_into(sock, buf))
}

pub function read_up_to(sock: Socket, max: i32): Result[u8[], NetError] {
  unsafe {
    let buf = __alloc_u8(max);
    let n = read(sock, buf)?;
    __arr_set_len(buf, n);
    return Ok(buf);
  }
}

pub function write(sock: Socket, data: u8[]): Result[i32, NetError] {
  __socket_count(tcp_send_bytes(sock, data))
}

// Sends the bytes of the builder `b` from `from` on, and gives
// the number of bytes that the socket took. The builder keeps its bytes.
pub function write_builder(sock: Socket, b: builder.Builder, from: i32): Result[i32, NetError] {
  __socket_count(tcp_send_buf(sock, b.raw(), from))
}

// write_buf is write_builder for the handle of `buf_new`.
pub function write_buf(sock: Socket, b: usize, from: i32): Result[i32, NetError] {
  __socket_count(tcp_send_buf(sock, b, from))
}

// Sends at most `max` bytes of the open file `fd` from its current position,
// and gives the number of bytes sent. 0 is the end of the file.
pub function send_file(sock: Socket, fd: i32, max: i32): Result[i32, NetError] {
  __socket_count(tcp_sendfile(sock, fd, max))
}

// write_rest sends what a non-blocking socket takes now and returns the bytes it did not take, empty once all are sent.
pub function write_rest(sock: Socket, data: u8[]): Result[u8[], NetError] {
  let n = tcp_send_bytes(sock, data);
  if n >= data.len() {
    let none: u8[] = [];
    return Ok(none);
  }
  if n < 0 {
    let e = error_from_host(n);
    if !e.eq(WouldBlock) {
      return Err(e);
    }
    return Ok(data);
  }
  if n == 0 {
    return Ok(data);
  }
  let b = builder.new(data.len() - n);
  b.push_bytes_range(data, n, data.len());
  let rest = b.take_bytes();
  Ok(rest)
}
```

### `33 pub enum Recv`

```fern
<<33 pub enum Recv>>=
pub enum Recv { Chunk(u8[]), Elapsed, Abandoned }
```

### `34 pub function read_deadline(sock: Socket, max: i32, deadline: time.Duration): Result[Recv, NetError]`

```fern
<<34 pub function read_deadline(sock: Socket, max: i32, deadline: time.Duration): Result[Recv, NetError]>>=
pub function read_deadline(sock: Socket, max: i32, deadline: time.Duration): Result[Recv, NetError] {
  read_watched(sock, max, deadline, 1)
}

pub function read_watched(sock: Socket, max: i32, wait: time.Duration, interest: i32): Result[Recv, NetError] {
  read_watched_until(sock, max, wait, interest, -1)
}

// A readable cancellation descriptor ends the wait.
pub function read_watched_until(sock: Socket, max: i32, wait: time.Duration, interest: i32, cancel: i32): Result[Recv, NetError] {
  let until = monotonic_ns() + wait.as_nanos();
  let read = [sock.fd, async.counted(sock.fd, interest)];
  let set = if cancel >= 0 { [cancel, 1].concat(read) } else { read };
  while true {
    let at = until;
    if at - monotonic_ns() < 1000000i64 {
      at = monotonic_ns() + 1000000i64;
    }
    let woke = async.wait_any(set, Some(time.instant_from_nanos(at)));
    // The number of the descriptor can name a different connection now.
    if sock.fd < 0 {
      return Err(Other(errno.EBADF));
    }
    match woke {
      Woke(i) => {
        if cancel >= 0 && i == 0 {
          return Ok(Abandoned);
        }
      },
      TimedOut => {
        return Ok(Elapsed);
      },
      Cancelled => {
        return Ok(Abandoned);
      }
    }
    match read_up_to(sock, max) {
      Ok(got) => {
        return Ok(Chunk(got));
      },
      Err(e) => {
        if !e.eq(WouldBlock) {
          return Err(e);
        }
      }
    }
  }
}
```

### `35 pub enum Shutdown`

```fern
<<35 pub enum Shutdown>>=
pub enum Shutdown {
  Read,
  Write,
  Both,
}
```

### `36 pub function set_nodelay(sock: Socket, on: bool): Result[(), NetError]`

```fern
<<36 pub function set_nodelay(sock: Socket, on: bool): Result[(), NetError]>>=
pub function set_nodelay(sock: Socket, on: bool): Result[(), NetError] {
  __socket_ctl(sock, 1, on)
}

pub function set_keepalive(sock: Socket, on: bool): Result[(), NetError] {
  __socket_ctl(sock, 2, on)
}

pub function set_nonblocking(sock: Socket, on: bool): Result[(), NetError] {
  __socket_ctl(sock, 3, on)
}

// Lets a UDP socket send to a broadcast address, such as 255.255.255.255.
pub function set_broadcast(sock: Socket, on: bool): Result[(), NetError] {
  __socket_ctl(sock, 9, on)
}

// Lets the kernel hand a run of datagrams of one size from one peer to an
// Inbox as one message that reports the size of its segments (Linux's
// UDP_GRO). Other hosts refuse it, and an Inbox then brings each datagram
// on its own.
pub function set_udp_gro(sock: Socket, on: bool): Result[(), NetError] {
  __socket_ctl(sock, 10, on)
}

// Asks for the TOS byte of each datagram an Inbox receives, whose low two
// bits are the ECN mark (Linux's IP_RECVTOS and IPV6_RECVTCLASS).
pub function set_recv_tos(sock: Socket, on: bool): Result[(), NetError] {
  __either_family(sock, 11, 12, __flag(on))
}

// Makes the UDP socket a member of the multicast group `group`, IPv4 or IPv6,
// on the interface with the index `iface`. When `iface` is 0, the kernel
// selects the interface. Datagrams sent to the group then reach the socket.
// On Android, Wi-Fi drops them unless the app holds the lock of
// `receive_multicast` of `std/android/service`.
pub function join_group(sock: Socket, group: IpAddr, iface: i32): Result[(), NetError] {
  __socket_result(udp_multicast(sock, 1, iface, group.bytes()))
}

// Removes the membership that join_group made with the same arguments.
pub function leave_group(sock: Socket, group: IpAddr, iface: i32): Result[(), NetError] {
  __socket_result(udp_multicast(sock, 2, iface, group.bytes()))
}

// Sets the number of hops a multicast datagram the socket sends can make:
// the IPv4 TTL or the IPv6 hop limit. The default is 1, the local link.
pub function set_multicast_ttl(sock: Socket, hops: i32): Result[(), NetError] {
  __either_family(sock, 13, 14, hops)
}

// Controls whether the multicast datagrams the socket sends also reach the
// members of the group on this host. The default is on.
pub function set_multicast_loop(sock: Socket, on: bool): Result[(), NetError] {
  __either_family(sock, 15, 16, __flag(on))
}

// Sends the multicast datagrams of the socket on the interface with the index
// `iface`. When `iface` is 0, the kernel selects the interface again.
pub function set_multicast_interface(sock: Socket, iface: i32): Result[(), NetError] {
  __either_family(sock, 17, 18, iface)
}

// Sets the IPv4 option `v4` and the IPv6 option `v6`. The socket's own family
// decides which of the two takes, so one success is enough.
function __either_family(sock: Socket, v4: i32, v6: i32, arg: i32): Result[(), NetError] {
  let a = tcp_socket_ctl(sock, v4, arg);
  let b = tcp_socket_ctl(sock, v6, arg);
  if a < 0 && b < 0 {
    return Err(error_from_host(a));
  }
  Ok(())
}

function __flag(on: bool): i32 {
  if on {
    return 1;
  }
  0
}

// Gives each connection of the `reuse_port` group of `sock` to the listener
// of the CPU that received it. Only Linux and Android can do this.
pub function steer_by_cpu(sock: Socket): Result[(), NetError] {
  __socket_result(tcp_socket_ctl(sock, 8, 0))
}

pub function send_queue(sock: Socket): Result[i32, NetError] {
  __socket_count(tcp_socket_ctl(sock, 6, 0))
}

pub function peer_key(sock: Socket): Option[i32] {
  let k = tcp_socket_ctl(sock, 7, 0);
  if k == 0 {
    return None;
  }
  Some(k)
}

pub function shutdown(sock: Socket, how: Shutdown): Result[(), NetError] {
  let arg = 2;
  match how {
    Read => {
      arg = 0;
    },
    Write => {
      arg = 1;
    },
    Both => {
      arg = 2;
    }
  }
  __socket_result(tcp_socket_ctl(sock, 4, arg))
}
```

### `37 function __socket_ctl(sock: Socket, op: i32, on: bool): Result[(), NetError]`

```fern
<<37 function __socket_ctl(sock: Socket, op: i32, on: bool): Result[(), NetError]>>=
function __socket_ctl(sock: Socket, op: i32, on: bool): Result[(), NetError] {
  __socket_result(tcp_socket_ctl(sock, op, __flag(on)))
}

function __socket_result(r: i32): Result[(), NetError] {
  if r < 0 {
    return Err(error_from_host(r));
  }
  Ok(())
}

function __socket_count(r: i32): Result[i32, NetError] {
  if r < 0 {
    return Err(error_from_host(r));
  }
  Ok(r)
}
```

### `38 pub function udp_socket(addr: SocketAddr): Result[Socket, NetError]`

```fern
<<38 pub function udp_socket(addr: SocketAddr): Result[Socket, NetError]>>=
pub function udp_socket(addr: SocketAddr): Result[Socket, NetError] {
  __socket_open(udp_bind(addr.ip.bytes(), addr.port))
}

// Opens a UDP socket like udp_socket, but with SO_REUSEPORT when `reuse_port`
// is true, so other sockets with the option can bind the same port. A
// multicast datagram reaches each of them. The IPv6 wildcard address also
// takes IPv4 datagrams.
pub function udp_socket_with(addr: SocketAddr, reuse_port: bool): Result[Socket, NetError] {
  __socket_open(udp_bind_with(addr.ip.bytes(), addr.port, reuse_port))
}

// Opens a UDP socket like udp_socket_with with `reuse_port`, and also sets
// SO_REUSEADDR. Then a socket of another user, or one with only SO_REUSEADDR,
// can also bind the port. Use it for a multicast group that other programs
// also receive, such as mDNS on port 5353. Each socket on the port gets each
// multicast datagram. Do not use it for a server port: on Linux a process of
// any user can then bind the port and receive a part of its unicast datagrams.
pub function udp_socket_shared(addr: SocketAddr): Result[Socket, NetError] {
  __socket_open(udp_bind_shared(addr.ip.bytes(), addr.port))
}

pub function set_peer(sock: Socket, peer: SocketAddr): Result[(), NetError] {
  __socket_result(udp_connect(sock, peer.ip.bytes(), peer.port))
}

pub function send_to(sock: Socket, data: u8[], to: SocketAddr): Result[i32, NetError] {
  __socket_count(udp_sendto_bytes(sock, to.ip.bytes(), to.port, data))
}

pub function send(sock: Socket, data: u8[]): Result[i32, NetError] {
  let peer: u8[] = [];
  __socket_count(udp_sendto_bytes(sock, peer, 0, data))
}

// send_many sends every datagram to the peer whose address `to` holds, in
// the SENDER_BYTES form recv_into wrote, in as few system calls as the host
// offers: a Batch of one flight. Ok carries the messages the host took.
pub function send_many(sock: Socket, to: [u8], datagrams: u8[][]): Result[i32, NetError] {
  batch().add(to, datagrams, 0).send(sock).1
}

// A Batch gathers datagrams for several peers so that one call sends them
// all: one 19-byte address per message, each message's byte count, segment
// size (0 for a single datagram) and TOS byte, and every message's bytes in
// order. On Linux and Android the call is one `sendmmsg`: a message whose
// segment size is set is one `UDP_SEGMENT` message the kernel splits, and a
// message whose TOS byte is set carries it in its IP header. Elsewhere the
// TOS byte is dropped. A sent batch keeps the room of its arrays, so a batch
// that is sent once per wake allocates nothing once it has reached its size.
pub struct Batch { addrs: u8[], lens: i32[], bytes: u8[], messages: i32 }

pub function batch(): Batch {
  Batch { addrs: [], lens: [], bytes: [], messages: 0 }
}

// len is the messages the batch holds.
pub function (b: Batch) len(): i32 {
  b.messages
}

// GSO_SEGMENTS and GSO_BYTES are the most one UDP_SEGMENT message may
// carry (UDP_MAX_SEGMENTS, and the 16-bit UDP length).
const GSO_SEGMENTS: i32 = 64;

const GSO_BYTES: i32 = 65535;

// add puts a flight to the peer at `to` into the batch, every datagram
// with the TOS byte `tos`, whose low two bits are the ECN mark. A run of
// datagrams of one size rides one message with that segment size, a
// shorter datagram closes the run as its last segment, and a lone datagram
// is a message of its own.
pub function (b: Batch) add(to: [u8], datagrams: u8[][], tos: i32): Batch {
  let out = b;
  let i = 0;
  while i < datagrams.len() {
    let size = datagrams[i].len();
    let j = i + 1;
    let total = size;
    while j < datagrams.len() && j - i < GSO_SEGMENTS && datagrams[j].len() <= size && total + datagrams[j].len() <= GSO_BYTES {
      total += datagrams[j].len();
      j += 1;
      if datagrams[j - 1].len() < size {
        break;
      }
    }
    let bytes = out.bytes;
    let k = i;
    while k < j {
      bytes = bytes.concat(datagrams[k]);
      k += 1;
    }
    let segment = 0;
    if j - i > 1 {
      segment = size;
    }
    out = Batch { addrs: out.addrs.concat(to), lens: out.lens.append(total).append(segment).append(tos), bytes: bytes, messages: out.messages + 1 };
    i = j;
  }
  out
}

// send hands the batch to the host and returns it empty, with the messages
// the host took, which may be fewer than the batch held when the socket's
// buffer is full. Where the host has no `sendmmsg`, each message goes as
// its datagrams, one send_to each.
pub function (b: Batch) send(sock: Socket): (Batch, Result[i32, NetError]) {
  if b.messages == 0 {
    return (b, Ok(0));
  }
  let r = __batch_sent(sock, b.addrs, b.bytes, b.lens);
  (Batch { addrs: b.addrs.truncate(0), lens: b.lens.truncate(0), bytes: b.bytes.truncate(0), messages: 0 }, r)
}

function __batch_sent(sock: Socket, addrs: u8[], data: u8[], lens: i32[]): Result[i32, NetError] {
  if target_os() == "linux" || target_os() == "android" {
    return __socket_count(udp_sendmmsg(sock, addrs, data, lens));
  }
  __sent_one_by_one(sock, addrs, data, lens)
}

function __sent_one_by_one(sock: Socket, addrs: u8[], data: u8[], lens: i32[]): Result[i32, NetError] {
  let n = lens.len() / 3;
  let off = 0;
  let m = 0;
  while m < n {
    let size = lens[3 * m];
    let seg = lens[3 * m + 1];
    let to = sender(addrs[19 * m:19 * m + 19]);
    let step = size;
    if seg > 0 && seg < size {
      step = seg;
    }
    let at = 0;
    let first = true;
    while first || at < size {
      first = false;
      let end = at + step;
      if end > size {
        end = size;
      }
      let r = send_to(sock, __bytes_owned(data[off + at:off + end]), to)?;
      at = end;
    }
    off += size;
    m += 1;
  }
  Ok(n)
}

// An Inbox receives several datagrams in one call: up to `slots` messages,
// each in its own `bytes` of the buffer. On Linux and Android the call is
// one `recvmmsg`, and a run of datagrams of one size from one peer that the
// kernel coalesced under UDP_GRO (set_udp_gro) arrives as one message that
// reports the size of its segments. Elsewhere a call brings one message.
pub struct Inbox { buf: u8[], froms: u8[], lens: i32[], slots: i32, bytes: i32, messages: i32 }

pub function inbox(slots: i32, bytes: i32): Inbox {
  Inbox { buf: __alloc_u8(slots * bytes), froms: __alloc_u8(slots * SENDER_BYTES), lens: __alloc_i32(3 * slots), slots: slots, bytes: bytes, messages: 0 }
}

// receive fills the inbox from sock and returns it with the messages it
// holds, at least one. Err carries the host's error, would-block included
// when a nonblocking socket has nothing.
pub function (b: Inbox) receive(sock: Socket): (Inbox, Result[i32, NetError]) {
  if target_os() == "linux" || target_os() == "android" {
    let n = udp_recvmmsg(sock, b.buf, b.froms, b.lens);
    if n < 0 {
      return (Inbox { ...b, messages: 0 }, Err(error_from_host(n)));
    }
    return (Inbox { ...b, messages: n }, Ok(n));
  }
  __received_one(b, sock)
}

function __received_one(b: Inbox, sock: Socket): (Inbox, Result[i32, NetError]) {
  if b.slots == 0 || b.bytes == 0 {
    return (b, Err(error_from_host(-22)));
  }
  let n = udp_recvfrom(sock, b.buf, b.froms);
  if n < 0 {
    return (Inbox { ...b, messages: 0 }, Err(error_from_host(n)));
  }
  if n > b.bytes {
    n = b.bytes;
  }
  (Inbox { ...b, lens: b.lens.with(0, n).with(1, 0).with(2, 0), messages: 1 }, Ok(1))
}

// len is the messages the last receive brought.
pub function (b: Inbox) len(): i32 {
  b.messages
}

// bytes_of is the byte count of message i.
pub function (b: Inbox) bytes_of(i: i32): i32 {
  b.lens[3 * i]
}

// segment_of is the size of the segments of message i, 0 for one datagram.
pub function (b: Inbox) segment_of(i: i32): i32 {
  b.lens[3 * i + 1]
}

// tos_of is the TOS byte of message i, 0 unless set_recv_tos asked for it.
pub function (b: Inbox) tos_of(i: i32): i32 {
  b.lens[3 * i + 2]
}

// segments is the datagrams message i holds: one, or the count its segment
// size splits it into, the last one shorter.
pub function (b: Inbox) segments(i: i32): i32 {
  let total = b.lens[3 * i];
  let seg = b.lens[3 * i + 1];
  if seg <= 0 || total <= seg {
    return 1;
  }
  (total + seg - 1) / seg
}

// segment is the offset into buf and the length of datagram k of message i.
pub function (b: Inbox) segment(i: i32, k: i32): (i32, i32) {
  let total = b.lens[3 * i];
  let seg = b.lens[3 * i + 1];
  if seg <= 0 || total <= seg {
    return (i * b.bytes, total);
  }
  let at = k * seg;
  let len = seg;
  if at + len > total {
    len = total - at;
  }
  (i * b.bytes + at, len)
}

// sender_at is the offset into froms of the SENDER_BYTES address of message
// i, for sender to read.
pub function (b: Inbox) sender_at(i: i32): i32 {
  i * SENDER_BYTES
}
```

### `39 pub function sender(from: [u8]): SocketAddr`

```fern
<<39 pub function sender(from: [u8]): SocketAddr>>=
// The address in the SENDER_BYTES form of recv_into, for a Batch. The bytes
// after an IPv4 address are zero.
pub function (s: SocketAddr) packed(): u8[] {
  let bytes = s.ip.bytes();
  let out = [if bytes.len() == 4 { 4u8 } else { 6u8 }].concat(bytes);
  while out.len() < 17 {
    out = out.append(0u8);
  }
  out.append((s.port >> 8 & 255) as u8).append((s.port & 255) as u8)
}

// sender reads the 19-byte address that recv_into or tcp_addr_into wrote.
pub function sender(from: [u8]): SocketAddr {
  let n = 4;
  if from[0] == 6u8 {
    n = 16;
  }
  let b: u8[] = [];
  let i = 0;
  while i < n {
    b = b.append(from[1 + i]);
    i += 1;
  }
  let ip = V4(b);
  if n == 16 {
    ip = V6(b);
  }
  socket_addr(ip, from[17] as i32 << 8 | from[18] as i32)
}
```

### `40 pub function recv_from(sock: Socket, buf: u8[]): Result[(i32, SocketAddr), NetError]`

```fern
<<40 pub function recv_from(sock: Socket, buf: u8[]): Result[(i32, SocketAddr), NetError]>>=
pub function recv_from(sock: Socket, buf: u8[]): Result[(i32, SocketAddr), NetError] {
  let from = __alloc_u8(SENDER_BYTES);
  let n = udp_recvfrom(sock, buf, from);
  if n < 0 {
    return Err(error_from_host(n));
  }
  Ok((n, sender(from)))
}

// recv_into reads one datagram into buf and its sender into from, SENDER_BYTES
// long, for sender to read only when the address is needed.
pub function recv_into(sock: Socket, buf: u8[], from: u8[]): Result[i32, NetError] {
  __socket_count(udp_recvfrom(sock, buf, from))
}

pub const SENDER_BYTES: i32 = 19;

pub function recv(sock: Socket, buf: u8[]): Result[i32, NetError] {
  let none: u8[] = [];
  __socket_count(udp_recvfrom(sock, buf, none))
}

pub function connect(addr: SocketAddr): Result[Socket, NetError] {
  __tcp_socket(tcp_connect_with(addr.ip.bytes(), addr.port, false))
}

pub function connect_start(addr: SocketAddr): Result[Socket, NetError] {
  __tcp_socket(tcp_connect_with(addr.ip.bytes(), addr.port, true))
}

pub function connect_result(sock: Socket): Result[(), NetError] {
  __socket_result(tcp_socket_ctl(sock, 5, 0))
}

pub function accept(sock: Socket): Result[Socket, NetError] {
  __tcp_socket(tcp_accept(sock))
}

// accept, with the new connection non-blocking when `nonblocking` is true.
pub function accept_with(sock: Socket, nonblocking: bool): Result[Socket, NetError] {
  __tcp_socket(tcp_accept_with(sock, nonblocking))
}
```

### `41 function __tcp_socket(own s: Socket): Result[Socket, NetError]`

```fern
<<41 function __tcp_socket(own s: Socket): Result[Socket, NetError]>>=
function __tcp_socket(own s: Socket): Result[Socket, NetError] {
  if s.fd < 0 {
    return Err(error_from_host(s.fd));
  }
  tcp_socket_ctl(s, 1, 1);
  Ok(s)
}

function __socket_open(own s: Socket): Result[Socket, NetError] {
  if s.fd < 0 {
    return Err(error_from_host(s.fd));
  }
  Ok(s)
}
```

### `42 pub function listen_unix(path: string, backlog: i32): Result[Socket, NetError]`

```fern
<<42 pub function listen_unix(path: string, backlog: i32): Result[Socket, NetError]>>=
pub function listen_unix(path: string, backlog: i32): Result[Socket, NetError] {
  __socket_open(unix_listen(path, backlog))
}

pub function connect_unix(path: string): Result[Socket, NetError] {
  __socket_open(unix_connect(path))
}

// A stream connection to `port` of the VSOCK context `cid`: 2 is the host of a virtual machine. Only Linux and
// Android have VSOCK, so other targets give EAFNOSUPPORT.
pub function connect_vsock(cid: i32, port: i32): Result[Socket, NetError] {
  if target_os() == "linux" || target_os() == "android" {
    return __socket_open(vsock_connect(cid, port));
  }
  Err(Other(errno.EAFNOSUPPORT))
}

pub function local_addr(sock: Socket): Result[SocketAddr, NetError] {
  __name_of(sock, false)
}

pub function peer_addr(sock: Socket): Result[SocketAddr, NetError] {
  match __name_of(sock, true) {
    Ok(a) => {
      return Ok(socket_addr(a.ip.to_canonical(), a.port));
    },
    Err(e) => {
      return Err(e);
    }
  }
}
```

### `43 function __name_of(sock: Socket, peer: bool): Result[SocketAddr, NetError]`

```fern
<<43 function __name_of(sock: Socket, peer: bool): Result[SocketAddr, NetError]>>=
// Writes the address of the socket, or of its peer when `peer` is true, into
// `out` as the record that `sender` reads. `out` has SENDER_BYTES bytes or more.
pub function addr_into(sock: Socket, peer: bool, out: u8[]): Result[i32, NetError] {
  __socket_count(tcp_addr_into(sock, peer, out))
}

function __name_of(sock: Socket, peer: bool): Result[SocketAddr, NetError] {
  let rec = __alloc_u8(SENDER_BYTES);
  let r = tcp_addr_into(sock, peer, rec);
  if r < 0 {
    return Err(error_from_host(r));
  }
  Ok(sender(rec))
}
```

### `44 pub function local_port(sock: Socket): Result[i32, NetError]`

```fern
<<44 pub function local_port(sock: Socket): Result[i32, NetError]>>=
pub function local_port(sock: Socket): Result[i32, NetError] {
  __socket_count(tcp_local_port(sock))
}

pub function close(own sock: Socket): Result[(), NetError] {
  __socket_result(tcp_close(sock))
}
```

### `45 impl cmp.Eq for NetError`

```fern
<<45 impl cmp.Eq for NetError>>=
impl cmp.Eq for NetError {}

impl cmp.Display for NetError {}

impl error.Error for NetError {}
```
