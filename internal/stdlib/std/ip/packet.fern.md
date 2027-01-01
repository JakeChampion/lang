# IP packets

This module reads and writes IP packets in memory: IPv4 (RFC 791) and IPv6 (RFC 8200) with TCP, UDP and ICMP in them. It has no device. `std/ip` uses it for the frames of a kernel, and a program with a TUN device uses it for the packets of the other programs.

`parse` gives what a packet carries. It makes no copy of the payload: a `Segment` and a `Datagram` name a part of the packet. The `append_` functions write a whole packet at the end of an array. A caller can thus put its own header before the packet.

An address is an array of 4 bytes for IPv4, or of 16 bytes for IPv6.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<checksums>>

<<pub struct Ends>>

<<the IP header>>

<<pub function parse>>

<<writing>>

<<refusals>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes IP packets with TCP, UDP and ICMP.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/array";
import "std/binary";
import "std/i32";
import "std/option";
import "std/tcp/conn";
```

### `checksums`

The checksum of the internet (RFC 1071) is the ones' complement of a ones' complement sum of 16-bit words. The sum has the same value in each byte order, but for a swap of its two bytes. So `sum` adds words of 32 bits in little-endian order, and `folded` swaps the bytes at the end.

```fern
<<checksums>>=
pub const ICMP: i32 = 1;

pub const TCP: i32 = 6;

pub const UDP: i32 = 17;

pub const ICMPV6: i32 = 58;

// The sum of `p`, added to `start`. Each part but the last has an even
// length.
function sum(p: [u8], start: u64): u64 {
  let total = start;
  let n = p.len();
  let i = 0;
  while i + 32 <= n {
    let a = binary.u64_le_at(p, i);
    let b = binary.u64_le_at(p, i + 8);
    let c = binary.u64_le_at(p, i + 16);
    let d = binary.u64_le_at(p, i + 24);
    total += (a & 4294967295) + (a >> 32) + (b & 4294967295) + (b >> 32) + (c & 4294967295) + (c >> 32) + (d & 4294967295) + (d >> 32);
    i += 32;
  }
  while i + 2 <= n {
    total += binary.u16_le_at(p, i) as u64;
    i += 2;
  }
  if i < n { total + p[i] as u64 } else { total }
}

function folded(total: u64): i32 {
  let s = total;
  while s >> 16 != 0 {
    s = (s & 65535) + (s >> 16);
  }
  let v = s as i32 ^ 65535;
  (v & 255) << 8 | v >> 8
}

// The checksum of `p`. It is 0 for data that has its own checksum in it.
pub function checksum(p: [u8]): i32 {
  folded(sum(p, 0))
}

// The checksum of a TCP or UDP segment, or of an ICMPv6 message. It covers
// the two addresses, the protocol and the length too.
pub function transport_checksum(source: [u8], destination: [u8], proto: i32, segment: [u8]): i32 {
  let n = segment.len();
  let head = ((proto & 255) << 8) as u64 + ((n & 255) << 8 | n >> 8 & 255) as u64 + ((n >> 16 & 255) << 8 | n >> 24) as u64;
  folded(sum(segment, sum(destination, sum(source, head))))
}
```

### `pub struct Ends`

`Ends` has the two ends of a flow, as a packet names them. `back` gives the ends of an answer.

```fern
<<pub struct Ends>>=
pub struct Ends { source: u8[], source_port: i32, destination: u8[], port: i32 }

pub function (e: Ends) back(): Ends {
  Ends { source: e.destination, source_port: e.port, destination: e.source, port: e.source_port }
}

pub function (e: Ends) same(o: Ends): bool {
  e.port == o.port && e.source_port == o.source_port && e.source == o.source && e.destination == o.destination
}

// A UDP datagram, or an ICMP message with its ports 0. The payload is the
// part of `data` from `start` to `end`. The payload of an ICMP message has
// its header too.
pub struct Datagram { ends: Ends, data: u8[], start: i32, end: i32 }

pub function (d: Datagram) payload(): u8[] {
  binary.append_bytes([], d.data[d.start:d.end])
}

// What a packet carries. `Other` is a part of a larger packet, or a protocol
// that this module does not read.
pub enum Packet { Tcp(Ends, conn.Segment), Udp(Datagram), Icmp(Datagram), Other(Header) }
```

### `the IP header`

An IPv6 packet can have extension headers before its payload. `header` goes over the ones that a host can skip. A fragment gives a header with `part` true.

```fern
<<the IP header>>=
// The IP header of a packet: the protocol of its payload, and the place of
// the payload.
pub struct Header { version: i32, proto: i32, source: u8[], destination: u8[], start: i32, end: i32, part: bool }

// The header of the packet from `start` to `end` of `data`, or None for
// bytes that are not a packet. Bytes after the packet are not in it.
pub function header(data: [u8], start: i32, end: i32): Option[Header] {
  if start < 0 || end > data.len() || end - start < 20 {
    return None;
  }
  match data[start] as i32 >> 4 {
    4 => header4(data, start, end),
    6 => header6(data, start, end),
    _ => None,
  }
}

function header4(data: [u8], start: i32, end: i32): Option[Header] {
  let size = (data[start] as i32 & 15) * 4;
  let total = binary.u16_be_at(data, start + 2) as i32;
  if size < 20 || total < size || start + total > end || checksum(data[start:start + size]) != 0 {
    return None;
  }
  // The flag for more parts, and the offset of this part.
  let part = (binary.u16_be_at(data, start + 6) as i32 & 16383) != 0;
  Some(Header { version: 4, proto: data[start + 9] as i32, source: binary.append_bytes([], data[start + 12:start + 16]), destination: binary.append_bytes([], data[start + 16:start + 20]), start: start + size, end: start + total, part: part })
}

function header6(data: [u8], start: i32, end: i32): Option[Header] {
  if end - start < 40 {
    return None;
  }
  let last = start + 40 + binary.u16_be_at(data, start + 4) as i32;
  if last > end {
    return None;
  }
  let (proto, at, part) = after_options(data, data[start + 6] as i32, start + 40, last)?;
  Some(Header { version: 6, proto: proto, source: binary.append_bytes([], data[start + 8:start + 24]), destination: binary.append_bytes([], data[start + 24:start + 40]), start: at, end: last, part: part })
}

// The protocol after the extension headers, and the place of its data. The
// headers are the options for each hop (0), a route (43), a fragment (44)
// and the options for the destination (60).
function after_options(data: [u8], first: i32, from: i32, end: i32): Option[(i32, i32, bool)] {
  let proto = first;
  let at = from;
  let part = false;
  while !part && (proto == 0 || proto == 43 || proto == 44 || proto == 60) {
    if at + 8 > end {
      return None;
    }
    let size = if proto == 44 { 8 } else { 8 * (data[at + 1] as i32 + 1) };
    // A fragment with no other parts is a whole packet.
    part = proto == 44 && (binary.u16_be_at(data, at + 2) as i32 & 65529) != 0;
    proto = data[at] as i32;
    at += size;
  }
  if at > end { None } else { Some((proto, at, part)) }
}
```

### `pub function parse`

`parse` reads the packet from `start` to `end` of `data`. `checked` tells that the transport checksum must be right. A kernel gives its own packets to a TUN device, so a program that reads them can leave the check out. None is a packet that is not whole or whose checksum is wrong.

```fern
<<pub function parse>>=
pub function parse(data: u8[], start: i32, end: i32, checked: bool): Option[Packet] {
  let h = header(data, start, end)?;
  let known = h.proto == TCP || h.proto == UDP || h.proto == (if h.version == 4 { ICMP } else { ICMPV6 });
  if h.part || !known {
    return Some(Other(h));
  }
  if checked && !h.holds(data[h.start:h.end]) {
    return None;
  }
  match h.proto {
    TCP => tcp_of(data, h),
    UDP => udp_of(data, h),
    _ => if h.end - h.start < 8 { None } else { Some(Icmp(Datagram { ends: h.ends(0, 0), data: data, start: h.start, end: h.end })) },
  }
}

function (h: Header) ends(source: i32, port: i32): Ends {
  Ends { source: h.source, source_port: source, destination: h.destination, port: port }
}

// Whether the checksum of the payload is right. A UDP datagram of IPv4 can
// have none.
function (h: Header) holds(segment: [u8]): bool {
  if h.proto == ICMP {
    return checksum(segment) == 0;
  }
  if h.proto == UDP && h.version == 4 && segment.len() >= 8 && binary.u16_be_at(segment, 6) == 0 {
    return true;
  }
  transport_checksum(h.source, h.destination, h.proto, segment) == 0
}

function udp_of(data: u8[], h: Header): Option[Packet] {
  let at = h.start;
  if h.end - at < 8 {
    return None;
  }
  let size = binary.u16_be_at(data, at + 4) as i32;
  if size < 8 || at + size > h.end {
    return None;
  }
  let ends = h.ends(binary.u16_be_at(data, at) as i32, binary.u16_be_at(data, at + 2) as i32);
  Some(Udp(Datagram { ends: ends, data: data, start: at + 8, end: at + size }))
}

function tcp_of(data: u8[], h: Header): Option[Packet] {
  let at = h.start;
  if h.end - at < 20 {
    return None;
  }
  let p = data;
  let first = at + (p[at + 12] as i32 >> 4) * 4;
  if first < at + 20 || first > h.end {
    return None;
  }
  let flags = p[at + 13] as i32 & 63;
  let o = options(p[at + 20:first], (flags & conn.SYN) != 0);
  let segment = conn.Segment { seq: binary.u32_be_at(p, at + 4), ack: binary.u32_be_at(p, at + 8), flags: flags, window: binary.u16_be_at(p, at + 14) as i32, mss: o.mss, scale: o.scale, sacks: o.sacks, sack: o.sack, data: data, start: first, end: h.end };
  Some(Tcp(h.ends(binary.u16_be_at(p, at) as i32, binary.u16_be_at(p, at + 2) as i32), segment))
}

struct Options { mss: i32, scale: i32, sacks: bool, sack: u32[] }

// The options of a TCP header. Only a SYN has the first three.
function options(p: [u8], syn: bool): Options {
  let o = Options { mss: 0, scale: -1, sacks: false, sack: [] };
  let at = 0;
  while at < p.len() && p[at] != 0u8 {
    let kind = p[at] as i32;
    let size = if kind == 1 { 1 } else if at + 1 < p.len() { p[at + 1] as i32 } else { 0 };
    if size < 1 || size == 1 && kind != 1 || at + size > p.len() {
      return o;
    }
    o = o.with_option(p[at:at + size], kind, syn);
    at += size;
  }
  o
}

// The options with the option `p`, whose size matches its first byte.
function (own o: Options) with_option(p: [u8], kind: i32, syn: bool): Options {
  if kind == 5 && p.len() % 8 == 2 {
    let blocks: u32[] = [];
    for i in 0..(p.len() - 2) / 4 {
      blocks = blocks.append(binary.u32_be_at(p, 2 + 4 * i));
    }
    return Options { ...o, sack: blocks };
  }
  if !syn {
    return o;
  }
  match (kind, p.len()) {
    (2, 4) => Options { ...o, mss: binary.u16_be_at(p, 2) as i32 },
    (3, 3) => Options { ...o, scale: p[2] as i32 },
    (4, 2) => Options { ...o, sacks: true },
    _ => o,
  }
}
```

### `writing`

An IPv4 packet has the flag that no router can divide it, so its identification is 0 (RFC 6864). A checksum of UDP that is 0 goes as 65535, because 0 tells that the datagram has none.

```fern
<<writing>>=
// The hop limit of a packet that this module writes.
const HOPS: u8 = 64;

function append_header(own out: u8[], e: Ends, proto: i32, size: i32): u8[] {
  if e.source.len() == 16 {
    let head = binary.append_u16_be(binary.append_u32_be(out, 1610612736), size as u16).append(proto as u8).append(HOPS);
    return binary.append_bytes(binary.append_bytes(head, e.source[0:16]), e.destination[0:16]);
  }
  let at = out.len();
  let head = binary.append_u32_be(out, (1157627904 + 20 + size) as u32);
  head = binary.append_u32_be(head, 16384).append(HOPS).append(proto as u8).append(0u8).append(0u8);
  head = binary.append_bytes(binary.append_bytes(head, e.source[0:4]), e.destination[0:4]);
  let c = checksum(head[at:at + 20]);
  put(head, at + 10, c)
}

function put(own out: u8[], at: i32, v: i32): u8[] {
  out.with(at, (v >> 8) as u8).with(at + 1, (v & 255) as u8)
}

// Puts the checksum of the payload, which starts at `from`, at `at`.
function sealed(own out: u8[], e: Ends, proto: i32, from: i32, at: i32): u8[] {
  let c = transport_checksum(e.source, e.destination, proto, out[from:out.len()]);
  put(out, at, if c == 0 && proto == UDP { 65535 } else { c })
}

// Writes the packet of a TCP segment, from `e.source` to `e.destination`.
pub function append_tcp(own out: u8[], e: Ends, s: conn.Segment): u8[] {
  let extra = (if s.mss > 0 { 4 } else { 0 }) + (if s.scale >= 0 { 4 } else { 0 }) + (if s.sacks { 4 } else { 0 }) + (if s.sack.len() > 0 { 4 + 4 * s.sack.len() } else { 0 });
  let p = append_header(out, e, TCP, 20 + extra + s.end - s.start);
  let from = p.len();
  p = binary.append_u32_be(p, e.source_port as u32 << 16 | e.port as u32);
  p = binary.append_u32_be(binary.append_u32_be(p, s.seq), s.ack);
  p = binary.append_u32_be(p, ((20 + extra) / 4) as u32 << 28 | s.flags as u32 << 16 | s.window as u32);
  p = binary.append_u32_be(p, 0);
  if s.mss > 0 {
    p = binary.append_u32_be(p, 33816576 + s.mss as u32);
  }
  if s.scale >= 0 {
    // An option with no effect keeps the header at a multiple of 4 bytes.
    p = binary.append_u32_be(p, 16974592 + s.scale as u32);
  }
  if s.sacks {
    p = binary.append_u32_be(p, 16843778);
  }
  if s.sack.len() > 0 {
    p = binary.append_u32_be(p, 16844034 + 4 * (s.sack.len() as u32));
    for v in s.sack {
      p = binary.append_u32_be(p, v);
    }
  }
  sealed(binary.append_bytes(p, s.data[s.start:s.end]), e, TCP, from, from + 16)
}

// Writes the packet of a UDP datagram.
pub function append_udp(own out: u8[], e: Ends, payload: [u8]): u8[] {
  let p = append_header(out, e, UDP, 8 + payload.len());
  let from = p.len();
  p = binary.append_u32_be(p, e.source_port as u32 << 16 | e.port as u32);
  p = binary.append_u32_be(p, (8 + payload.len()) as u32 << 16);
  sealed(binary.append_bytes(p, payload), e, UDP, from, from + 6)
}

// Writes the packet of an ICMP message, which has its header. The checksum
// of the message does not count, because this function makes it.
pub function append_icmp(own out: u8[], e: Ends, message: [u8]): u8[] {
  let v6 = e.source.len() == 16;
  let p = append_header(out, e, if v6 { ICMPV6 } else { ICMP }, message.len());
  let from = p.len();
  p = put(binary.append_bytes(p, message), from + 2, 0);
  if v6 {
    return sealed(p, e, ICMPV6, from, from + 2);
  }
  let c = checksum(p[from:p.len()]);
  put(p, from + 2, c)
}
```

### `refusals`

A host that refuses a packet tells the sender, so the sender does not wait. `refusal` gives the packet with the answer: a reset for a TCP segment, and the ICMP message "prohibited" for each other packet. It is None for a packet that gets no answer, such as a reset, an ICMP error or a packet for a group of hosts.

```fern
<<refusals>>=
// The most bytes of a refused packet that the answer has. An answer of IPv4
// has 576 bytes at most, and one of IPv6 has 1280.
const QUOTED4: i32 = 548;

const QUOTED6: i32 = 1232;

pub function refusal(data: u8[], start: i32, end: i32): Option[u8[]] {
  match parse(data, start, end, false)? {
    Tcp(e, s) => Some(append_tcp([], e.back(), conn.reset(s)?)),
    Udp(d) => if d.ends.group() { None } else { Some(prohibited(data, d.ends, start, d.end)) },
    Icmp(d) => if d.ends.group() || !asks(d) { None } else { Some(prohibited(data, d.ends, start, d.end)) },
    Other(_) => None,
  }
}

// Whether the destination is a group of hosts. A packet for a group gets no
// answer from one of them (RFC 1122).
function (e: Ends) group(): bool {
  e.destination[0] >= (if e.destination.len() == 16 { 255u8 } else { 224u8 })
}

// Whether an ICMP message is a question. An error gets no error.
function asks(d: Datagram): bool {
  d.data[d.start] as i32 == (if d.ends.source.len() == 16 { 128 } else { 8 })
}

function prohibited(data: u8[], e: Ends, start: i32, end: i32): u8[] {
  let v6 = e.source.len() == 16;
  // Type 1 with code 1 for IPv6, and type 3 with code 13 for IPv4.
  let message = [if v6 { 1u8 } else { 3u8 }, if v6 { 1u8 } else { 13u8 }, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
  let last = end.min(start + (if v6 { QUOTED6 } else { QUOTED4 }));
  let whole = binary.append_bytes(message, data[start:last]);
  append_icmp([], e.back(), whole)
}
```
