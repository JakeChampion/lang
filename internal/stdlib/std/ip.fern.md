# IPv4 over a network device

A kernel that answers the host needs more than frames. This module is the first layers of the network stack of `docs/BARE-METAL-PLAN.md` (#14259) over `std/virtio_net`: Ethernet frames, ARP for the addresses on the link, and IPv4. `std/ip/packet` reads and writes the packets in the frames. `std/tcp/conn` is the TCP state machine, and `std/tcp` binds its connections to an interface.

An interface has one IPv4 address, a gateway and the MAC of its device. It keeps an ARP cache in a page of raw memory that the caller gives it. The interface value then copies freely, and nothing allocates on the receive path. The interface learns a MAC from every IPv4 frame it receives and from every ARP reply. It answers an ARP request for its own address.

`poll` takes one frame from the device, handles ARP and the echo requests of `ping` itself, and gives each other packet to the caller. A caller that waits for a datagram calls it in a loop, or after a wake on the IRQ line of the device.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<constants>>

<<pub struct Interface>>

<<the ARP cache>>

<<receiving>>

<<sending>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives a kernel Ethernet, ARP, IPv4 and UDP over a network device.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/array";
import "std/binary";
import "std/ip/packet";
import "std/option";
import "std/raw";
import "std/tcp/conn";
import "std/virtio_net";
```

### `constants`

The ARP cache has 32 entries of 16 bytes at the start of the state page: the IPv4 address, the MAC, and a byte that marks a live entry.

```fern
<<constants>>=
const ETHER_IPV4: i32 = 0x0800;

const ETHER_ARP: i32 = 0x0806;

const ARP_ENTRIES: i32 = 32;

const ARP_ENTRY_BYTES: usize = 16;

// The Ethernet broadcast address.
pub function broadcast(): u8[] {
  [255u8, 255u8, 255u8, 255u8, 255u8, 255u8]
}
```

### `pub struct Interface`

`open` takes the device, the address of the interface, its gateway and a page of raw memory for the ARP cache. It clears the cache.

```fern
<<pub struct Interface>>=
pub opaque struct Interface { net: virtio_net.Net, mac: u8[], address: u8[], gateway: u8[], state: usize }

// The address of the interface.
pub function (i: Interface) address(): u8[] {
  i.address
}

pub function open(net: virtio_net.Net, address: u8[], gateway: u8[], state: usize): Interface {
  let i = 0 as usize;
  while i < 4096 as usize {
    raw.store_u64(state + i, 0 as u64);
    i += 8 as usize;
  }
  Interface { net: net, mac: net.mac, address: address, gateway: gateway, state: state }
}
```

### `the ARP cache`

`learn` records the MAC of an address, in the entry of the address or in a free one. `resolve` gives the MAC of an address in the cache. `request` asks the link for the MAC of an address. The reply reaches the cache through `poll`.

```fern
<<the ARP cache>>=
function entry(i: Interface, n: i32): usize {
  i.state + n as usize * ARP_ENTRY_BYTES
}

function entry_address(i: Interface, n: i32): u8[] {
  let e = entry(i, n);
  [raw.load_u8(e), raw.load_u8(e + 1 as usize), raw.load_u8(e + 2 as usize), raw.load_u8(e + 3 as usize)]
}

function entry_mac(i: Interface, n: i32): u8[] {
  let out: u8[] = [];
  for k in 4..10 {
    out = out.append(raw.load_u8(entry(i, n) + k as usize));
  }
  out
}

function entry_live(i: Interface, n: i32): bool {
  raw.load_u8(entry(i, n) + 10 as usize) != 0 as u8
}

pub function (i: Interface) learn(address: u8[], mac: u8[]): () {
  if address.len() != 4 || mac.len() != 6 {
    return;
  }
  let slot = -1;
  for n in 0..ARP_ENTRIES {
    if entry_live(i, n) && entry_address(i, n) == address {
      slot = n;
      break;
    }
    if slot < 0 && !entry_live(i, n) {
      slot = n;
    }
  }
  if slot < 0 {
    slot = 0;
  }
  let e = entry(i, slot);
  for k in 0..4 {
    raw.store_u8(e + k as usize, address[k]);
  }
  for k in 0..6 {
    raw.store_u8(e + (4 + k) as usize, mac[k]);
  }
  raw.store_u8(e + 10 as usize, 1 as u8);
}

pub function (i: Interface) resolve(address: u8[]): Option[u8[]] {
  for n in 0..ARP_ENTRIES {
    if entry_live(i, n) && entry_address(i, n) == address {
      return Some(entry_mac(i, n));
    }
  }
  None
}

// The Ethernet header of a frame from the interface.
function ether(i: Interface, mac: u8[], kind: i32): u8[] {
  binary.append_u16_be(mac.concat(i.mac), kind as u16)
}

function arp_frame(i: Interface, op: i32, target_mac: u8[], target: u8[]): u8[] {
  let f = ether(i, if op == 1 { broadcast() } else { target_mac }, ETHER_ARP);
  f = binary.append_u16_be(f.concat([0u8, 1u8, 8u8, 0u8, 6u8, 4u8]), op as u16);
  f = f.concat(i.mac).concat(i.address);
  f.concat(if op == 1 { [0u8, 0u8, 0u8, 0u8, 0u8, 0u8] } else { target_mac }).concat(target)
}

pub function (i: Interface) request(address: u8[]): bool {
  i.net.send(arp_frame(i, 1, broadcast(), address))
}
```

### `receiving`

An ARP request for the interface's address gets a reply, and an ARP reply fills the cache. An IPv4 frame for the interface teaches the cache the sender's MAC. An echo request gets its answer. Each other packet with a good checksum goes to the caller. The interface drops every other frame.

```fern
<<receiving>>=
pub function (i: Interface) poll(): Option[packet.Packet] {
  let frame = i.net.receive()?;
  if frame.len() < 14 {
    return None;
  }
  match binary.u16_be_at(frame[0:frame.len()], 12) as i32 {
    ETHER_ARP => {
      i.take_arp(frame);
      None
    },
    ETHER_IPV4 => i.take_ipv4(frame),
    _ => None,
  }
}

function (i: Interface) take_arp(frame: u8[]): () {
  if frame.len() < 42 || frame.slice(14, 18) != [0u8, 1u8, 8u8, 0u8] {
    return;
  }
  let op = binary.u16_be_at(frame[0:frame.len()], 20) as i32;
  let sender_mac = frame.slice(22, 28);
  let sender = frame.slice(28, 32);
  if op == 2 {
    i.learn(sender, sender_mac);
  } else if op == 1 && frame.slice(38, 42) == i.address {
    i.learn(sender, sender_mac);
    let _ = i.net.send(arp_frame(i, 2, sender_mac, sender));
  }
}

function (i: Interface) take_ipv4(frame: u8[]): Option[packet.Packet] {
  if frame.len() < 34 || frame.slice(30, 34) != i.address {
    return None;
  }
  let p = packet.parse(frame, 14, frame.len(), true)?;
  i.learn(frame.slice(26, 30), frame.slice(6, 12));
  if let packet.Icmp(d) = p {
    if d.data[d.start] == 8u8 {
      let _ = i.send(d.ends.source, (own out: u8[]): u8[] => packet.append_icmp(out, d.ends.back(), d.payload().with(0, 0u8)[0:d.end - d.start]));
      return None;
    }
  }
  Some(p)
}
```

### `sending`

`send_udp` and `send_tcp` send a frame to the MAC of the destination, or to the MAC of the gateway for an address off the link. They are false when the cache does not have that MAC. `request` asks for it, and `poll` learns the answer. The source of the packet is the source in its `Ends`.

```fern
<<sending>>=
// Whether an address is on the link: the first three bytes match the
// interface's address.
function (i: Interface) on_link(address: u8[]): bool {
  address[0] == i.address[0] && address[1] == i.address[1] && address[2] == i.address[2]
}

// Sends the frame whose packet `write` puts after the Ethernet header.
function (i: Interface) send(destination: u8[], write: (own u8[]) => u8[]): bool {
  match i.resolve(if i.on_link(destination) { destination } else { i.gateway }) {
    Some(mac) => i.net.send(write(ether(i, mac, ETHER_IPV4))),
    None => false,
  }
}

pub function (i: Interface) send_udp(ends: packet.Ends, payload: u8[]): bool {
  i.send(ends.destination, (own out: u8[]): u8[] => packet.append_udp(out, ends, payload[0:payload.len()]))
}

pub function (i: Interface) send_tcp(ends: packet.Ends, s: conn.Segment): bool {
  i.send(ends.destination, (own out: u8[]): u8[] => packet.append_tcp(out, ends, s))
}
```
