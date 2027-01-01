# WireGuard

This module implements the WireGuard protocol: the handshake `Noise_IKpsk2_25519_ChaChaPoly_BLAKE2s`, the transport messages, the timers, and the cookies for a device under load. It works as the side that connects and as the side that waits.

## Model

The module does no input and no output. The caller owns a UDP socket and a network device, such as a TUN device, and moves bytes between them and a `Device`:

- `send` takes an IP packet from the network device.
- `receive` takes a message from the socket.
- `tick` does the work of the timers, and `due` gives the time of the next work.

Each of them gives the next `Device` and an `Output`. An output has messages for the socket, and at most one IP packet for the network device. It also has an `Event`, which says what happened. A program can write the event in a log.

The address of a peer is bytes in a form that the caller chooses, and the module only compares them. The 19-byte form of `net.recv_into` and `net.Batch` needs no conversion.

`now` is a time in milliseconds that only goes up. Use a clock that also runs while the machine sleeps, or a session can live too long. `wall` is the time of day, which goes into a handshake. A peer refuses a handshake whose time is not after the last one.

The first packet for a peer starts the handshake, and it waits until the handshake ends. `connect` starts a handshake before there is a packet.

## Contracts

- Each key has 32 bytes. Two peers cannot have one key, and a peer cannot have the key of the device.
- The network of a peer says which packets go to it, and also which packets can come from it. A packet with another source address gives `WrongSource`.
- A packet that is longer than the MTU gives `TooLong`. The device does not cut packets.
- A message that does not authenticate changes nothing. Each message has one effect at most.
- A peer that moves to a new address keeps its session. The device sends to the address of the last message that authenticates.
- At most 256 packets wait for a handshake. The oldest one goes first.
- The keys of a session that ends become zeros.

The expected messages in the tests come from a separate implementation in Python, in both roles.

## Executable example

```fern test name=std-wireguard-example
import "std/crypto/x25519";
import "std/rand";
import "std/wireguard";

function main(): i32 {
  let (key, other) = (rand.bytes(32), rand.bytes(32));
  let (Ok(public), Ok(their_public)) = (x25519.public_key(key), x25519.public_key(other)) else {
    return 1;
  };
  let (here, there) = ([1u8], [2u8]);
  let wall = 1700000000000;
  let Ok(a) = wireguard.device(key, [wireguard.peer(their_public, there)], 1420, 0, wall) else {
    return 2;
  };
  let Ok(b) = wireguard.device(other, [wireguard.peer(public, here)], 1420, 0, wall) else {
    return 3;
  };
  let (a, first) = a.connect(0, 0);
  let (_, answer) = b.receive(here, first.datagrams[0].bytes.clone(), 0);
  let (_, last) = a.receive(there, answer.datagrams[0].bytes.clone(), 0);
  if last.event != wireguard.Connected(0) {
    return 4;
  }
  0
}
```

## Module assembly

```fern
<<*>>=
// WireGuard with no input and no output of its own.
<<dependencies>>

<<errors>>

<<numbers>>

<<peers>>

<<routes>>

<<the counters of a session>>

<<sessions>>

<<the state of a peer>>

<<results>>

<<the device>>

<<sending>>

<<the timers of a peer>>

<<the first message>>

<<receiving>>

<<cookies>>

<<the answer>>

<<the end of a handshake>>

<<transport messages>>

<<ticks>>

<<the status>>
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/array";
import "std/binary";
import "std/crypto";
import "std/crypto/blake2s";
import "std/crypto/chacha20poly1305" as chacha;
import "std/crypto/x25519";
import "std/i32";
import "std/i64";
import "std/noise";
import "std/option";
import "std/rand";
import "std/result";
import "std/u32";
import "std/u64";
```

### `errors`

```fern
<<errors>>=
@derive(cmp.Eq)
pub enum WireGuardError { KeyLength(string, i32), OwnKey(i32), SameKey(i32, i32), Size(i32), TooManyPeers(i32), Mtu(i32) }

impl error.Error for WireGuardError {}

impl cmp.Display for WireGuardError {}

pub function (e: WireGuardError) message(): string {
  match e {
    KeyLength(what, n) => f"wireguard: the {what} has {n} bytes in place of 32",
    OwnKey(i) => f"wireguard: peer {i} has the key of this device",
    SameKey(i, j) => f"wireguard: peers {i} and {j} have one key",
    Size(i) => f"wireguard: peer {i} has a network with a size that no address has",
    TooManyPeers(n) => f"wireguard: {n} peers are more than {MOST_PEERS}",
    Mtu(n) => f"wireguard: an MTU of {n} bytes is not between 576 and 65440",
  }
}

pub function (e: WireGuardError) to_string(): string {
  e.message()
}
```

### `numbers`

The times and the counts are those of section 6.1 of the WireGuard paper. `MOST_WAITING` is a choice of this module.

```fern
<<numbers>>=
// The sizes of the messages, and the types in their first byte.
const INITIATION: i32 = 148;

const RESPONSE: i32 = 92;

const COOKIE: i32 = 64;

const HEAD: i32 = 16;

const TAG: i32 = 16;

const NAME: string = "Noise_IKpsk2_25519_ChaChaPoly_BLAKE2s";

const PROLOGUE: string = "WireGuard v1 zx2c4 Jason@zx2c4.com";

// The times of the protocol, in milliseconds, and its counts of messages.
const REKEY_AFTER_TIME: i64 = 120000;

const REJECT_AFTER_TIME: i64 = 180000;

const REKEY_ATTEMPT_TIME: i64 = 90000;

const REKEY_TIMEOUT: i64 = 5000;

const KEEPALIVE_TIMEOUT: i64 = 10000;

const COOKIE_TIME: i64 = 120000;

const ACCEPT_TIME: i64 = 20;

const REKEY_AFTER_MESSAGES: u64 = 1152921504606846976u64;

const REJECT_AFTER_MESSAGES: u64 = 18446744073709543423u64;

// A time before each other time.
const LONG_AGO: i64 = -4611686018427387904;

// The time of a timer that is off.
pub const NEVER: i64 = 9223372036854775807;

const MOST_PEERS: i32 = 1048576;

// The most packets that wait for a handshake.
const MOST_WAITING: i32 = 256;
```

### `peers`

```fern
<<peers>>=
// A network: the 4 or 16 bytes of its address, and how many bits are the same
// in each address of it.
pub struct Network { address: u8[], bits: i32 }

// A peer of the device. `allowed` has the networks behind it. An empty
// `shared` is a peer with no preshared key. `endpoint` is the address of the
// peer in the form of the caller, or empty for a peer whose address is not
// known. `keepalive` is in milliseconds, and zero is no persistent keepalive.
@secret
pub struct Peer { key: u8[], shared: u8[], allowed: Network[], endpoint: u8[], keepalive: i64 }

// A peer that has all networks behind it.
pub function peer(key: u8[], endpoint: u8[]): Peer {
  let all = [Network { address: [0u8, 0u8, 0u8, 0u8], bits: 0 }, Network { address: zeros(16), bits: 0 }];
  Peer { key: key, shared: [], allowed: all, endpoint: endpoint, keepalive: 0 }
}
```

### `routes`

A tree with one bit of the address at each step finds the longest network. Thus the time to find a peer does not grow with the count of peers. A peer with the network `0.0.0.0/0` is in the root.

```fern
<<routes>>=
// The networks of all peers: a tree with one bit of an address at each step.
// `next` has two nodes for each node, and `owner` has the peer, or -1.
struct Routes { next: i32[], owner: i32[] }

const V4_ROOT: i32 = 0;

const V6_ROOT: i32 = 1;

function routes(peers: Peer[]): Routes {
  let all = Routes { next: [-1, -1, -1, -1], owner: [-1, -1] };
  for i in 0..peers.len() {
    for p in peers[i].allowed {
      all = all.added(p, i);
    }
  }
  all
}

function (own r: Routes) added(p: Network, owner: i32): Routes {
  let bytes = p.address;
  let node = if bytes.len() == 4 { V4_ROOT } else { V6_ROOT };
  let Routes { next, owner: owners } = r;
  for i in 0..p.bits {
    let slot = 2 * node + bit(bytes, 0, i);
    if next[slot] < 0 {
      next = next.with(slot, owners.len()).append(-1).append(-1);
      owners = owners.append(-1);
    }
    node = next[slot];
  }
  Routes { next: next, owner: owners.with(node, owner) }
}

@inline
function bit(bytes: [u8], at: i32, i: i32): i32 {
  (bytes[at + i / 8] >> (7 - i % 8) as u8 & 1u8) as i32
}

// The peer with the longest network that holds the address at `at`, or -1.
function (r: Routes) find(bytes: [u8], at: i32, size: i32): i32 {
  let node = if size == 4 { V4_ROOT } else { V6_ROOT };
  let best = -1;
  let i = 0;
  while node >= 0 {
    if r.owner[node] >= 0 {
      best = r.owner[node];
    }
    if i == 8 * size {
      return best;
    }
    node = r.next[2 * node + bit(bytes, at, i)];
    i += 1;
  }
  best
}
```

### `the counters of a session`

UDP does not keep the order of messages, so a session takes each counter one time in a window of 8128 counters. This is the ring of RFC 6479: a new word is cleared when the highest counter goes into it, and no bits move.

```fern
<<the counters of a session>>=
// The counters that a session has seen: a ring of 128 words, and the highest.
struct Window { last: u64, any: bool, words: u64[] }

const WINDOW_WORDS: i32 = 128;

const WINDOW: u64 = 8128u64;

function window(): Window {
  let words: u64[] = [];
  for _ in 0..WINDOW_WORDS {
    words = words.append(0u64);
  }
  Window { last: 0u64, any: false, words: words }
}

// Whether a message with counter `n` is a new one.
function (w: Window) is_new(n: u64): bool {
  if !w.any || n > w.last {
    return true;
  }
  if w.last - n >= WINDOW {
    return false;
  }
  (w.words[(n >> 6 & 127u64) as i32] >> (n & 63u64) & 1u64) == 0u64
}

function (own w: Window) marked(n: u64): Window {
  let Window { last, any, words } = w;
  if n > last {
    let steps = ((n >> 6) - (last >> 6)).min(WINDOW_WORDS as u64);
    let word = last >> 6;
    let k = 0u64;
    while k < steps {
      word += 1u64;
      words = words.with((word & 127u64) as i32, 0u64);
      k += 1u64;
    }
    last = n;
  }
  let at = (n >> 6 & 127u64) as i32;
  let set = words[at] | 1u64 << (n & 63u64);
  Window { last: last, any: true, words: words.with(at, set) }
}
```

### `sessions`

A message goes into its datagram one time, and the cipher works in place there.

```fern
<<sessions>>=
// The keys of a finished handshake. `mine` is the index that the peer puts in
// its messages, and `theirs` is the index for the peer.
@secret
struct Session { mine: u32, theirs: u32, send: chacha.Key, receive: chacha.Key, born: i64, initiator: bool, sent: u64, seen: Window }

function (s: Session) holds(now: i64): bool {
  now - s.born < REJECT_AFTER_TIME && s.sent < REJECT_AFTER_MESSAGES
}

// The nonce is 4 zero bytes and then the counter in little-endian order. The
// AEAD puts its sequence in big-endian order.
@inline
function nonce(counter: u64): u64 {
  counter.byte_swap()
}

const ZERO_IV: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];

// A transport message with `packet`, which gets zeros up to a multiple of 16.
function (own s: Session) sealed(packet: [u8], mtu: i32): (Session, u8[]) {
  let n = packet.len();
  let size = n.max((n + 15 & -16).min(mtu));
  let out = __bytes_into(__alloc_u8(HEAD + size + TAG), HEAD, packet, 0, n);
  let i = HEAD + n;
  while i < HEAD + size {
    out = out.with(i, 0u8);
    i += 1;
  }
  out = put64(put32(put32(out, 0, 4u32), 4, s.theirs), 8, s.sent);
  match s.send.seal_in_place(ZERO_IV, nonce(s.sent), out, 0, 0, HEAD, size) {
    Ok(done) => (Session { ...s, sent: s.sent + 1u64 }, done),
    Err(_) => (s, []),
  }
}

@inline
function put32(own out: u8[], at: i32, v: u32): u8[] {
  out.with(at, (v & 255u32) as u8).with(at + 1, (v >> 8 & 255u32) as u8).with(at + 2, (v >> 16 & 255u32) as u8).with(at + 3, (v >> 24 & 255u32) as u8)
}

@inline
function put64(own out: u8[], at: i32, v: u64): u8[] {
  put32(put32(out, at, (v & 0xffffffff as u64) as u32), at + 4, (v >> 32) as u32)
}
```

### `the state of a peer`

A peer has up to three sessions. `current` is the one to send with. `previous` takes the messages that were on their way during a handshake. `next` has the keys of an answer of this device. The device does not send with them until the peer shows that it has them too.

```fern
<<the state of a peer>>=
// What all peers of a device have in common.
@secret
struct Me { key: u8[], public: u8[], mac_key: u8[], cookie_key: u8[], mtu: i32, wall: i64 }

// A handshake that waits for the answer of the peer.
@secret
struct Attempt { mine: u32, state: noise.Handshake }

// A peer and its state. A time is NEVER when its timer is off.
@secret
struct Link {
  key: u8[],
  shared: u8[],
  mac_key: u8[],
  cookie_key: u8[],
  endpoint: u8[],
  keepalive: i64,
  serial: u32,
  attempt: Option[Attempt],
  previous: Option[Session],
  current: Option[Session],
  next: Option[Session],
  waiting: u8[][],
  // The time in the last handshake that the peer started, and when it came.
  stamp: u8[],
  accepted: i64,
  // The last time that this device put in a handshake.
  told: i64,
  cookie: u8[],
  cookie_at: i64,
  last_mac: u8[],
  // The time of the last handshake message, the next try, the end of the tries,
  // and the last data that needed a handshake.
  tried: i64,
  retry_at: i64,
  give_up_at: i64,
  asked: i64,
  // An empty message in answer to data, the end of the wait for an answer, and
  // the persistent keepalive.
  answer_at: i64,
  silence_at: i64,
  keep_at: i64,
  wipe_at: i64,
  connected: i64,
  sent: i64,
  received: i64,
}
```

### `results`

```fern
<<results>>=
// A message for the socket, and the address of the peer.
pub struct Datagram { to: u8[], bytes: u8[] }

// An IP packet from a peer: the bytes of `data` from `start` to `end`.
pub struct Packet { peer: i32, data: u8[], start: i32, end: i32 }

pub function (p: Packet) bytes(): [u8] {
  p.data[p.start:p.end]
}

@derive(cmp.Eq)
pub enum Reason { Malformed, NoRoute, NoEndpoint, TooLong, BadCode, UnknownPeer, UnknownIndex, Old, Replayed, Forged, WrongSource, Loaded }

// fern-lint: allow cyclomatic-complexity
pub function (r: Reason) to_string(): string {
  match r {
    Malformed => "the message is malformed",
    NoRoute => "no peer has the address",
    NoEndpoint => "the address of the peer is not known",
    TooLong => "the packet is longer than the MTU",
    BadCode => "the code of the message is wrong",
    UnknownPeer => "no peer has the key",
    UnknownIndex => "no session has the index",
    Old => "the session is too old",
    Replayed => "the message came before",
    Forged => "the message does not authenticate",
    WrongSource => "the address of the packet does not belong to the peer",
    Loaded => "the device is under load",
  }
}

impl cmp.Display for Reason {}

@derive(cmp.Eq)
pub enum Event { Quiet, Waiting(i32), Connected(i32), Alive(i32), Lost(i32), Dropped(Reason) }

pub function (e: Event) to_string(): string {
  match e {
    Quiet => "nothing",
    Waiting(i) => f"peer {i}: a packet waits for the handshake",
    Connected(i) => f"peer {i}: connected",
    Alive(i) => f"peer {i}: alive",
    Lost(i) => f"peer {i}: no answer",
    Dropped(why) => f"dropped: {why}",
  }
}

impl cmp.Display for Event {}

// What a call gives: a packet for the network device, messages for the
// socket, and what happened.
pub struct Output { packet: Option[Packet], datagrams: Datagram[], event: Event }

function output(datagrams: Datagram[], event: Event): Output {
  Output { packet: None, datagrams: datagrams, event: event }
}

function dropped(r: Reason): Output {
  output([], Dropped(r))
}
```

### `the device`

The index of a session has the number of its peer and a serial number, behind a random mask. Thus the device finds the peer of a message with no table.

```fern
<<the device>>=
@secret
pub opaque struct Device { me: Me, links: Option[Link][], routes: Routes, mask: u32, loaded: bool, secret: u8[], secret_at: i64, fixed: u8[] }

// A device with its private key, its peers, and the largest IP packet. `now`
// is a time in milliseconds that only goes up, and `wall` is the time of day
// in milliseconds from 1970.
pub function device(key: [u8], peers: Peer[], mtu: i32, now: i64, wall: i64): Result[Device, WireGuardError] {
  if mtu < 576 || mtu > 65440 {
    return Err(Mtu(mtu));
  }
  if peers.len() > MOST_PEERS {
    return Err(TooManyPeers(peers.len()));
  }
  let Ok(public) = x25519.public_key(key) else {
    return Err(KeyLength("private key", key.len()));
  };
  checked(public, peers)?;
  let links: Option[Link][] = [];
  for p in peers {
    links = links.append(Some(link(p, now)));
  }
  let me = Me { key: copied(key), public: public, mac_key: labelled("mac1----", public), cookie_key: labelled("cookie--", public), mtu: mtu, wall: wall - now };
  Ok(Device { me: me, links: links, routes: routes(peers), mask: binary.u32_le_at(rand.bytes(4), 0), loaded: false, secret: [], secret_at: 0, fixed: [] })
}

function checked(public: [u8], peers: Peer[]): Result[(), WireGuardError] {
  for i in 0..peers.len() {
    let p = peers[i];
    sized(p, i)?;
    if crypto.consteq(p.key, public) {
      return Err(OwnKey(i));
    }
    for j in 0..i {
      if crypto.consteq(peers[j].key, p.key) {
        return Err(SameKey(j, i));
      }
    }
  }
  Ok(())
}

// The lengths of the keys of a peer, and the sizes of its networks.
function sized(p: Peer, i: i32): Result[(), WireGuardError] {
  if p.key.len() != 32 {
    return Err(KeyLength(f"public key of peer {i}", p.key.len()));
  }
  if p.shared.len() != 0 && p.shared.len() != 32 {
    return Err(KeyLength(f"preshared key of peer {i}", p.shared.len()));
  }
  if p.allowed.all(is_sized) { Ok(()) } else { Err(Size(i)) }
}

function is_sized(n: Network): bool {
  let size = n.address.len();
  (size == 4 || size == 16) && n.bits >= 0 && n.bits <= 8 * size
}

function labelled(label: string, key: [u8]): u8[] {
  blake2s.digest(copied(label.as_bytes()).concat(key))
}

function copied(bytes: [u8]): u8[] {
  binary.append_bytes([], bytes)
}

function zeros(n: i32): u8[] {
  let out: u8[] = [];
  for _ in 0..n {
    out = out.append(0u8);
  }
  out
}

function link(p: Peer, now: i64): Link {
  Link {
    key: p.key, shared: if p.shared.len() == 0 { zeros(32) } else { p.shared }, mac_key: labelled("mac1----", p.key), cookie_key: labelled("cookie--", p.key),
    endpoint: p.endpoint, keepalive: p.keepalive, serial: 0u32, attempt: None, previous: None, current: None, next: None, waiting: [],
    stamp: zeros(12), accepted: LONG_AGO, told: 0, cookie: [], cookie_at: 0, last_mac: [], tried: LONG_AGO, retry_at: NEVER, give_up_at: NEVER, asked: LONG_AGO,
    answer_at: NEVER, silence_at: NEVER, keep_at: if p.keepalive > 0 { now } else { NEVER }, wipe_at: NEVER, connected: LONG_AGO, sent: 0, received: 0,
  }
}

// Gives the bytes that the device takes in place of random ones. Only a test
// does this.
pub function (own d: Device) with_random(bytes: [u8]): Device {
  let mask = binary.u32_le_at(bytes, 0);
  Device { ...d, mask: mask, fixed: copied(bytes[4:bytes.len()]) }
}

// Sets the time of day, for a clock that a person or a network changed.
pub function (own d: Device) with_wall(now: i64, wall: i64): Device {
  Device { ...d, me: Me { ...d.me, wall: wall - now } }
}

// Sets the address of peer `i`, for a server whose name has a new address.
pub function (own d: Device) with_endpoint(i: i32, to: u8[]): Device {
  let (rest, taken) = d.take(i);
  match taken {
    Some(l) => rest.put(i, Link { ...l, endpoint: to }),
    None => rest,
  }
}

// Whether a handshake costs too much at present. Then a peer gets a cookie,
// and the device takes a handshake only with that cookie.
pub function (own d: Device) with_load(loaded: bool): Device {
  Device { ...d, loaded: loaded }
}

function (own d: Device) drawn(n: i32): (Device, u8[]) {
  if d.fixed.len() < n {
    return (d, rand.bytes(n));
  }
  let (bytes, rest) = (d.fixed.slice(0, n), d.fixed.drop(n));
  (Device { ...d, fixed: rest }, bytes)
}

// The index of a session of peer `i`: the number of the peer in 20 bits, and a
// serial number, both behind the mask of the device.
function (d: Device) index(i: i32, serial: u32): u32 {
  (i as u32 | (serial & 4095u32) << 20) ^ d.mask
}

// The peer of an index, or -1.
function (d: Device) owner(mine: u32): i32 {
  let i = ((mine ^ d.mask) & 1048575u32) as i32;
  if i < d.links.len() { i } else { -1 }
}

// Takes the link of peer `i` out of the device, and `put` puts it back.
function (own d: Device) take(i: i32): (Device, Option[Link]) {
  let (taken, rest) = d.links.swap_at(i, None);
  (Device { ...d, links: rest }, taken)
}

function (own d: Device) put(i: i32, own l: Link): Device {
  Device { ...d, links: d.links.with(i, Some(l)) }
}
```

### `sending`

```fern
<<sending>>=
// An IP packet from the network device, for the peer that has its address.
pub function (own d: Device) send(packet: [u8], now: i64): (Device, Output) {
  let (at, size) = address(packet, true);
  if at < 0 {
    return (d, dropped(Malformed));
  }
  let i = d.routes.find(packet, at, size);
  if i < 0 {
    return (d, dropped(NoRoute));
  }
  if packet.len() > d.me.mtu {
    return (d, dropped(TooLong));
  }
  let me = d.me;
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(NoRoute));
  };
  let to = l.endpoint;
  if to.len() == 0 {
    return (rest.put(i, l), dropped(NoEndpoint));
  }
  let (l2, sealed) = l.sealed(packet, me.mtu, now);
  if sealed.len() == 0 {
    let (d2, first) = rest.start(i, l2.queued(packet, now), now);
    return (d2, output(first, Waiting(i)));
  }
  let out = [Datagram { to: to, bytes: sealed }];
  if l2.is_worn(now) {
    let (d2, first) = rest.start(i, Link { ...l2, asked: now }, now);
    return (d2, output(out.concat(first), Quiet));
  }
  (rest.put(i, l2), output(out, Quiet))
}

// Where the destination or the source of an IP packet is, and its size. The
// place is -1 for bytes that are no IP packet.
function address(packet: [u8], destination: bool): (i32, i32) {
  if packet.len() >= 20 && packet[0] >> 4 == 4u8 {
    return (if destination { 16 } else { 12 }, 4);
  }
  if packet.len() >= 40 && packet[0] >> 4 == 6u8 {
    return (if destination { 24 } else { 8 }, 16);
  }
  (-1, 0)
}

// The length of an IP packet from its header, or -1 when the header is wrong.
function length(packet: [u8]): i32 {
  let (at, size) = address(packet, true);
  if at < 0 {
    return -1;
  }
  let n = packet[if size == 4 { 2 } else { 4 }] as i32 << 8 | packet[if size == 4 { 3 } else { 5 }] as i32;
  let all = if size == 4 { n } else { n + 40 };
  if all > packet.len() || all < (if size == 4 { 20 } else { 40 }) { -1 } else { all }
}

// Keeps a packet until a handshake ends. The oldest one goes when there are too many.
function (own l: Link) queued(packet: [u8], now: i64): Link {
  let waiting = if l.waiting.len() == MOST_WAITING { l.waiting.drop(1) } else { l.waiting };
  Link { ...l, waiting: waiting.append(copied(packet)), asked: now }
}

// Seals a packet with the current session, or gives no bytes when it has none.
function (own l: Link) sealed(packet: [u8], mtu: i32, now: i64): (Link, u8[]) {
  let (l2, taken) = l.without(CURRENT);
  let Some(s) = taken else {
    return (l2, []);
  };
  if !s.holds(now) {
    return (l2.with_session(CURRENT, s), []);
  }
  let (s2, bytes) = s.sealed(packet, mtu);
  let silence = if packet.len() > 0 && l2.silence_at == NEVER { now + KEEPALIVE_TIMEOUT + REKEY_TIMEOUT } else { l2.silence_at };
  (Link { ...l2, current: Some(s2), silence_at: silence, sent: l2.sent + bytes.len() as i64 }.spoke(now), bytes)
}
```

### `the timers of a peer`

```fern
<<the timers of a peer>>=
// The timers after this device sent a message that authenticates.
function (own l: Link) spoke(now: i64): Link {
  Link { ...l, answer_at: NEVER, keep_at: l.next_keep(now) }
}

function (l: Link) next_keep(now: i64): i64 {
  if l.keepalive > 0 { now + l.keepalive } else { NEVER }
}

// The timers after the peer sent a message that authenticates.
function (own l: Link) heard(data: bool, now: i64): Link {
  let answer = if data && l.answer_at == NEVER { now + KEEPALIVE_TIMEOUT } else { l.answer_at };
  Link { ...l, silence_at: NEVER, answer_at: answer, keep_at: l.next_keep(now) }
}

// Whether the session needs a new handshake soon. Only the side that started a
// session starts the next one because of its time.
function (l: Link) is_worn(now: i64): bool {
  let Some(s) = l.current else {
    return false;
  };
  s.sent > REKEY_AFTER_MESSAGES || s.initiator && now - s.born >= REKEY_AFTER_TIME
}
```

### `the first message`

```fern
<<the first message>>=
// Starts a handshake with peer `i`, and puts the link back. It gives no
// message when a handshake goes on or the last one was a moment ago.
function (own d: Device) start(i: i32, own l: Link, now: i64): (Device, Datagram[]) {
  if l.attempt.is_some() || now - l.tried < REKEY_TIMEOUT {
    let l2 = if l.attempt.is_some() { l } else { Link { ...l, retry_at: l.retry_at.min(l.tried + REKEY_TIMEOUT), give_up_at: l.give_up_at.min(now + REKEY_ATTEMPT_TIME) } };
    return (d.put(i, l2), []);
  }
  d.initiated(i, l, now)
}

// The first message of a handshake. The next try is 5 seconds later and a
// small random time, so two peers do not go on in step.
function (own d: Device) initiated(i: i32, own l: Link, now: i64): (Device, Datagram[]) {
  let to = l.endpoint;
  if to.len() == 0 {
    return (d.put(i, l), []);
  }
  let (d2, e) = d.drawn(32);
  let (d3, more) = d2.drawn(2);
  let serial = l.serial + 1u32;
  let mine = d3.index(i, serial);
  let told = (d3.me.wall + now).max(l.told + 1);
  let late = now + REKEY_TIMEOUT + (binary.u16_le_at(more, 0) % 334u16) as i64;
  let l2 = Link { ...l, serial: serial, told: told, tried: now, retry_at: late, give_up_at: l.give_up_at.min(now + REKEY_ATTEMPT_TIME) };
  let Ok((message, state)) = first_message(d3.me, l2, e, stamp(told)) else {
    return (d3.put(i, l2), []);
  };
  let bytes = binary.append_u32_le(binary.append_u32_le([], 1u32), mine).concat(message);
  let (l3, done) = Link { ...l2, attempt: Some(Attempt { mine: mine, state: state }) }.coded(bytes, now);
  (d3.put(i, l3.spoke(now)), [Datagram { to: to, bytes: done }])
}

function first_message(me: Me, l: Link, e: [u8], time: [u8]): Result[(u8[], noise.Handshake), noise.NoiseError] {
  let s = noise.setup(NAME, true)?.with_prologue(PROLOGUE.as_bytes()).with_static_key(me.key)?.with_remote_static(l.key)?;
  s.with_psk(l.shared)?.with_ephemeral(e)?.start()?.write_message(time)
}

// A time in milliseconds from 1970 as TAI64N.
function stamp(wall: i64): u8[] {
  let seconds = 4611686018427387914u64 + (wall / 1000) as u64;
  binary.append_u32_be(binary.append_u64_be([], seconds), (wall % 1000 * 1000000) as u32)
}

// Adds the two codes of a handshake message. The second one is zeros when the
// peer gave no cookie a short time ago.
function (own l: Link) coded(own bytes: u8[], now: i64): (Link, u8[]) {
  let first = code(l.mac_key, bytes);
  let all = bytes.concat(first);
  let second = if l.cookie.len() > 0 && now - l.cookie_at < COOKIE_TIME { code(l.cookie, all) } else { zeros(TAG) };
  (Link { ...l, last_mac: first }, all.concat(second))
}

function code(key: [u8], bytes: [u8]): u8[] {
  match blake2s.mac(TAG, key, bytes) {
    Ok(c) => c,
    Err(_) => [],
  }
}
```

### `receiving`

```fern
<<receiving>>=
// A message from the socket, and the address that it came from.
pub function (own d: Device) receive(from: u8[], own data: u8[], now: i64): (Device, Output) {
  let n = data.len();
  if n < HEAD + TAG {
    return (d, dropped(Malformed));
  }
  let kind = binary.u32_le_at(data, 0);
  if kind == 4u32 {
    return d.transport(from, data, now);
  }
  if kind == 1u32 && n == INITIATION {
    return d.guarded(from, data, now);
  }
  if kind == 2u32 && n == RESPONSE {
    return d.guarded(from, data, now);
  }
  if kind == 3u32 && n == COOKIE {
    return d.given_cookie(data, now);
  }
  (d, dropped(Malformed))
}

// The first code shows that the sender knows the key of this device. Under
// load, the second code shows that the sender has the address that it gives.
function (own d: Device) guarded(from: u8[], data: u8[], now: i64): (Device, Output) {
  let n = data.len();
  if !crypto.consteq(code(d.me.mac_key, data[0:n - 32]), data[n - 32:n - 16]) {
    return (d, dropped(BadCode));
  }
  let d2 = d;
  if d2.loaded {
    d2 = d2.with_secret(now);
    let cookie = code(d2.secret, from);
    if !crypto.consteq(code(cookie, data[0:n - 16]), data[n - 16:n]) {
      return d2.cookie_reply(from, data, cookie);
    }
  }
  if n == INITIATION { d2.answered(from, data, now) } else { d2.completed(from, data, now) }
}
```

### `cookies`

A device under load answers a handshake message with a cookie. The cookie is a code of the address of the peer. The peer puts a code with the cookie in its next message, and that shows that the address is its own.

```fern
<<cookies>>=
// The secret of the cookies, which is new after each two minutes.
function (own d: Device) with_secret(now: i64): Device {
  if d.secret.len() > 0 && now - d.secret_at < COOKIE_TIME {
    return d;
  }
  let (d2, secret) = d.drawn(32);
  Device { ...d2, secret: secret, secret_at: now }
}

function (own d: Device) cookie_reply(from: u8[], data: [u8], cookie: [u8]): (Device, Output) {
  let n = data.len();
  let (d2, salt) = d.drawn(24);
  let Ok(key) = chacha.key(d2.me.cookie_key) else {
    return (d2, dropped(Loaded));
  };
  let Ok(sealed) = key.seal_xchacha(salt, cookie, data[n - 32:n - 16]) else {
    return (d2, dropped(Loaded));
  };
  let bytes = binary.append_u32_le([], 3u32).concat(data[4:8]).concat(salt).concat(sealed);
  (d2, output([Datagram { to: from, bytes: bytes }], Dropped(Loaded)))
}

// A cookie for the handshake message that this device sent last to a peer.
function (own d: Device) given_cookie(data: [u8], now: i64): (Device, Output) {
  let i = d.owner(binary.u32_le_at(data, 4));
  if i < 0 {
    return (d, dropped(UnknownIndex));
  }
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(UnknownIndex));
  };
  match opened_cookie(l, data) {
    Some(cookie) => (rest.put(i, Link { ...l, cookie: cookie, cookie_at: now }), output([], Quiet)),
    None => (rest.put(i, l), dropped(Forged)),
  }
}

function opened_cookie(l: Link, data: [u8]): Option[u8[]] {
  if l.last_mac.len() == 0 {
    return None;
  }
  let key = chacha.key(l.cookie_key).ok()?;
  key.open_xchacha(data[8:32], data[32:64], l.last_mac).ok()
}
```

### `the answer`

```fern
<<the answer>>=
// The first message of a peer: this device answers it, and keeps the keys for
// the first data of the peer.
function (own d: Device) answered(from: u8[], data: [u8], now: i64): (Device, Output) {
  let Ok((time, state)) = opened_first(d.me, data[8:116]) else {
    return (d, dropped(Forged));
  };
  let i = d.peer_of(state.remote_static());
  if i < 0 || time.len() != 12 {
    return (d, dropped(UnknownPeer));
  }
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(UnknownPeer));
  };
  if time.cmp(l.stamp) <= 0 || now < l.accepted + ACCEPT_TIME {
    return (rest.put(i, l), dropped(Replayed));
  }
  let (d2, e) = rest.drawn(32);
  let serial = l.serial + 1u32;
  let mine = d2.index(i, serial);
  let Ok((message, keys)) = second_message(state, l.shared, e) else {
    return (d2.put(i, l), dropped(Forged));
  };
  let theirs = binary.u32_le_at(data, 4);
  let bytes = binary.append_u32_le(binary.append_u32_le(binary.append_u32_le([], 2u32), mine), theirs).concat(message);
  let next = session(mine, theirs, keys, false, now);
  let (kept, replaced) = l.without(NEXT);
  forget(replaced);
  let (l2, done) = Link { ...kept, serial: serial, stamp: time, accepted: now, endpoint: from, next: next }.coded(bytes, now);
  let l3 = Link { ...l2, wipe_at: now + 3 * REJECT_AFTER_TIME }.heard(false, now).spoke(now);
  (d2.put(i, l3), output([Datagram { to: from, bytes: done }], Quiet))
}

function opened_first(me: Me, message: [u8]): Result[(u8[], noise.Handshake), noise.NoiseError] {
  let s = noise.setup(NAME, false)?.with_prologue(PROLOGUE.as_bytes()).with_static_key(me.key)?;
  s.with_psk(zeros(32))?.start()?.read_message(message)
}

function second_message(own state: noise.Handshake, shared: [u8], e: [u8]): Result[(u8[], (u8[], u8[])), noise.NoiseError] {
  let (message, done) = state.with_psk(0, shared)?.with_ephemeral(e)?.write_message([])?;
  Ok((message, done.keys()?))
}

function session(mine: u32, theirs: u32, keys: (u8[], u8[]), initiator: bool, now: i64): Option[Session] {
  let send = chacha.key(keys.0).ok()?;
  let receive = chacha.key(keys.1).ok()?;
  Some(Session { mine: mine, theirs: theirs, send: send, receive: receive, born: now, initiator: initiator, sent: 0u64, seen: window() })
}

function (d: Device) peer_of(key: [u8]): i32 {
  for i in 0..d.links.len() {
    if let Some(l) = d.links[i] {
      if crypto.consteq(l.key, key) {
        return i;
      }
    }
  }
  -1
}
```

### `the end of a handshake`

```fern
<<the end of a handshake>>=
// The answer to the handshake that this device started.
function (own d: Device) completed(from: u8[], data: [u8], now: i64): (Device, Output) {
  let mine = binary.u32_le_at(data, 8);
  let i = d.owner(mine);
  if i < 0 {
    return (d, dropped(UnknownIndex));
  }
  let mtu = d.me.mtu;
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(UnknownIndex));
  };
  let (l2, tried) = l.without_attempt();
  let Some(a) = tried else {
    return (rest.put(i, l2), dropped(UnknownIndex));
  };
  if a.mine != mine {
    return (rest.put(i, Link { ...l2, attempt: Some(a) }), dropped(UnknownIndex));
  }
  let Ok(keys) = opened_second(a.state, data[12:60]) else {
    return (rest.put(i, Link { ...l2, attempt: Some(a) }), dropped(Forged));
  };
  let l3 = l2.promoted(session(mine, binary.u32_le_at(data, 4), keys, true, now), now).moved(from);
  let (l4, out) = l3.heard(false, now).flushed(mtu, true, now);
  (rest.put(i, l4), output(out, Connected(i)))
}

function (own l: Link) without_attempt(): (Link, Option[Attempt]) {
  let a = l.attempt;
  (Link { ...l, attempt: None }, a)
}

// Makes `s` the current session, and ends the tries for a handshake.
function (own l: Link) promoted(own s: Option[Session], now: i64): Link {
  let (l2, next) = l.without(NEXT);
  let (l3, current) = l2.without(CURRENT);
  let (l4, previous) = l3.without(PREVIOUS);
  forget(previous);
  Link { ...l4, previous: newer(next, current), current: s, attempt: None, retry_at: NEVER, give_up_at: NEVER, connected: now, wipe_at: now + 3 * REJECT_AFTER_TIME }
}

// The first of two sessions that is there. The other one ends.
function newer(own first: Option[Session], own second: Option[Session]): Option[Session] {
  if first.is_some() {
    forget(second);
    return first;
  }
  second
}

// Zeroes the keys of a session that ends.
function forget(own s: Option[Session]): () {
  if let Some(Session { send, receive, .. }) = s {
    send.erase();
    receive.erase();
  }
}

function opened_second(state: noise.Handshake, message: [u8]): Result[(u8[], u8[]), noise.NoiseError] {
  let (_, done) = state.peek_message(message)?;
  done.keys()
}

// Sends the packets that wait. With none, `empty` sends an empty message,
// which tells the peer that the keys are right.
function (own l: Link) flushed(mtu: i32, empty: bool, now: i64): (Link, Datagram[]) {
  let to = l.endpoint;
  if to.len() == 0 {
    return (l, []);
  }
  let waiting = l.waiting;
  if waiting.len() == 0 && empty {
    waiting = [[]];
  }
  let l2 = Link { ...l, waiting: [] };
  let out: Datagram[] = [];
  for packet in waiting {
    let (l3, bytes) = l2.sealed(packet, mtu, now);
    l2 = l3;
    if bytes.len() > 0 {
      out = out.append(Datagram { to: to, bytes: bytes });
    }
  }
  (l2, out)
}
```

### `transport messages`

```fern
<<transport messages>>=
// A transport message. The first one with the keys of an answer makes them
// the current keys.
function (own d: Device) transport(from: u8[], own data: u8[], now: i64): (Device, Output) {
  let mine = binary.u32_le_at(data, 4);
  let i = d.owner(mine);
  if i < 0 {
    return (d, dropped(UnknownIndex));
  }
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(UnknownIndex));
  };
  let which = l.slot(mine);
  let (l2, kept) = l.without(which);
  let Some(s) = kept else {
    return (rest.put(i, l2), dropped(UnknownIndex));
  };
  let (s2, opened) = s.opened(data, now);
  match opened {
    Err(why) => (rest.put(i, l2.with_session(which, s2)), dropped(why)),
    Ok(plain) => {
      let l3 = l2.with_session(which, s2).moved(from);
      rest.delivered(i, l3, which == NEXT, plain, now)
    },
  }
}

// The places of a session in a link.
const NONE: i32 = 0;

const CURRENT: i32 = 1;

const PREVIOUS: i32 = 2;

const NEXT: i32 = 3;

function (l: Link) slot(mine: u32): i32 {
  if has(l.current, mine) { CURRENT } else if has(l.previous, mine) { PREVIOUS } else if has(l.next, mine) { NEXT } else { NONE }
}

function has(s: Option[Session], mine: u32): bool {
  match s {
    Some(s) => s.mine == mine,
    None => false,
  }
}

// Takes a session out of the link.
function (own l: Link) without(which: i32): (Link, Option[Session]) {
  if which == CURRENT {
    let s = l.current;
    return (Link { ...l, current: None }, s);
  }
  if which == PREVIOUS {
    let s = l.previous;
    return (Link { ...l, previous: None }, s);
  }
  if which == NEXT {
    let s = l.next;
    return (Link { ...l, next: None }, s);
  }
  (l, None)
}

function (own l: Link) with_session(which: i32, own s: Session): Link {
  if which == PREVIOUS {
    return Link { ...l, previous: Some(s) };
  }
  if which == NEXT {
    return Link { ...l, next: Some(s) };
  }
  Link { ...l, current: Some(s) }
}

// The peer moved when a message that authenticates comes from a new address.
function (own l: Link) moved(from: u8[]): Link {
  if l.endpoint == from { l } else { Link { ...l, endpoint: from } }
}

// Opens a transport message in place. The plain bytes start at HEAD.
function (own s: Session) opened(own data: u8[], now: i64): (Session, Result[u8[], Reason]) {
  let counter = binary.u64_le_at(data, 8);
  if now - s.born >= REJECT_AFTER_TIME || counter >= REJECT_AFTER_MESSAGES {
    return (s, Err(Old));
  }
  if !s.seen.is_new(counter) {
    return (s, Err(Replayed));
  }
  let size = data.len() - HEAD - TAG;
  match s.receive.open_in_place(ZERO_IV, nonce(counter), data, 0, 0, HEAD, size) {
    Ok(plain) => {
      let seen = s.seen;
      let s2 = Session { ...s, seen: window_off() };
      (Session { ...s2, seen: seen.marked(counter) }, Ok(plain))
    },
    Err(_) => (s, Err(Forged)),
  }
}

function window_off(): Window {
  Window { last: 0u64, any: false, words: [] }
}

// A message of peer `i` that authenticates: the timers, the packets that
// wait, and the packet of the message.
function (own d: Device) delivered(i: i32, own l: Link, first: bool, own plain: u8[], now: i64): (Device, Output) {
  let mtu = d.me.mtu;
  let size = plain.len() - HEAD - TAG;
  let l2 = Link { ...l, received: l.received + plain.len() as i64 }.heard(size > 0, now);
  let out: Datagram[] = [];
  if first {
    let (rest, next) = l2.without(NEXT);
    let (l3, sent) = rest.promoted(next, now).flushed(mtu, false, now);
    l2 = l3;
    out = sent;
  }
  let d2 = d;
  if l2.fades(now) {
    let (d3, more) = d2.start(i, l2, now);
    d2 = d3;
    out = out.concat(more);
  } else {
    d2 = d2.put(i, l2);
  }
  if size == 0 {
    return (d2, output(out, if first { Connected(i) } else { Alive(i) }));
  }
  let n = length(plain[HEAD:HEAD + size]);
  if n < 0 {
    return (d2, output(out, Dropped(Malformed)));
  }
  let (at, width) = address(plain[HEAD:HEAD + size], false);
  if d2.routes.find(plain, HEAD + at, width) != i {
    return (d2, output(out, Dropped(WrongSource)));
  }
  let packet = Some(Packet { peer: i, data: plain, start: HEAD, end: HEAD + n });
  (d2, Output { packet: packet, datagrams: out, event: if first { Connected(i) } else { Quiet } })
}

// Whether the session is so old that the answers of this device could come too
// late. Then the side that started it starts the next one.
function (l: Link) fades(now: i64): bool {
  let Some(s) = l.current else {
    return false;
  };
  s.initiator && now - s.born >= REJECT_AFTER_TIME - KEEPALIVE_TIMEOUT - REKEY_TIMEOUT
}
```

### `ticks`

```fern
<<ticks>>=
// The time of the next work of `tick`, or NEVER.
pub function (d: Device) due(): i64 {
  let at = NEVER;
  for taken in d.links {
    if let Some(l) = taken {
      at = at.min(l.due());
    }
  }
  at
}

function (l: Link) due(): i64 {
  l.retry_at.min(l.answer_at).min(l.silence_at).min(l.keep_at).min(l.wipe_at)
}

// Does the work of the timers.
pub function (own d: Device) tick(now: i64): (Device, Output) {
  let out = output([], Quiet);
  let d2 = d;
  for i in 0..d2.links.len() {
    let (rest, taken) = d2.take(i);
    let Some(l) = taken else {
      d2 = rest;
      continue;
    };
    if l.due() > now {
      d2 = rest.put(i, l);
      continue;
    }
    let (d3, more) = rest.ticked(i, l, now);
    d2 = d3;
    out = Output { ...out, datagrams: out.datagrams.concat(more.datagrams), event: if more.event == Quiet { out.event } else { more.event } };
  }
  (d2, out)
}

function (own d: Device) ticked(i: i32, own l: Link, now: i64): (Device, Output) {
  let mtu = d.me.mtu;
  let l2 = l;
  if l2.wipe_at <= now {
    l2 = l2.wiped();
  }
  let empty = l2.answer_at <= now || l2.keep_at <= now;
  let out: Datagram[] = [];
  let again = l2.silence_at <= now;
  if empty {
    l2 = Link { ...l2, answer_at: NEVER, keep_at: l2.next_keep(now) };
    let to = l2.endpoint;
    if to.len() > 0 {
      let (l3, bytes) = l2.sealed([], mtu, now);
      l2 = l3;
      if bytes.len() > 0 {
        out = out.append(Datagram { to: to, bytes: bytes });
      } else {
        again = l2.keepalive > 0;
      }
    }
  }
  if l2.retry_at <= now {
    if l2.give_up_at <= now {
      // Data that came after the first try has its own 90 seconds.
      let until = l2.asked + REKEY_ATTEMPT_TIME;
      if until > now {
        let (d2, more) = d.initiated(i, Link { ...l2, give_up_at: until }, now);
        return (d2, output(out.concat(more), Lost(i)));
      }
      let lost = Link { ...l2, attempt: None, waiting: [], retry_at: NEVER, give_up_at: NEVER, silence_at: NEVER };
      return (d.put(i, lost), output(out, Lost(i)));
    }
    let (d2, more) = d.initiated(i, l2, now);
    return (d2, output(out.concat(more), Quiet));
  }
  if again {
    let (d2, more) = d.start(i, Link { ...l2, silence_at: NEVER }, now);
    return (d2, output(out.concat(more), Quiet));
  }
  (d.put(i, l2), output(out, Quiet))
}

// Ends all sessions of a peer that was silent for a long time.
function (own l: Link) wiped(): Link {
  let (l2, next) = l.without(NEXT);
  let (l3, current) = l2.without(CURRENT);
  let (l4, previous) = l3.without(PREVIOUS);
  forget(next);
  forget(current);
  forget(previous);
  Link { ...l4, wipe_at: NEVER }
}
```

### `the status`

```fern
<<the status>>=
// What a person sees of a peer. `connected` is the time of the last
// handshake, and is negative before the first one.
pub struct Status { endpoint: u8[], connected: i64, sent: i64, received: i64 }

pub function (d: Device) status(i: i32): Option[Status] {
  let l = d.links[i]?;
  Some(Status { endpoint: l.endpoint, connected: l.connected, sent: l.sent, received: l.received })
}

// Starts a handshake with peer `i` before there is a packet for it.
pub function (own d: Device) connect(i: i32, now: i64): (Device, Output) {
  let (rest, taken) = d.take(i);
  let Some(l) = taken else {
    return (rest, dropped(UnknownPeer));
  };
  let (d2, out) = rest.start(i, l, now);
  (d2, output(out, Quiet))
}
```
