# TCP over an interface

A kernel that answers an HTTP request needs TCP. This module binds the connections of `std/tcp/conn` to a `std/ip` interface: it is the third slice of the network stack of `docs/BARE-METAL-PLAN.md` (#14259). A `Listener` owns one port and up to `CONNECTIONS` connections. It takes the TCP segments the interface receives. It accepts a SYN into a free slot, resets a segment that reaches no connection, and sends what every connection has to send.

`poll` takes the frames the interface has and gives the events of the connections: a handshake completed, bytes received, the peer finished, a connection closed. The caller answers with `write` and `close`, and the next `poll` sends. A connection is a small number, the index of its slot, from `Accepted` until `Closed`.

The clock is the caller's. Every call takes the time in milliseconds, which the timers of the connections use. `due` is the time at which `poll` has work with no new frame.

A program that serves UDP and TCP on one interface routes the packets itself: it takes them from the interface with `poll` of `std/ip` and gives the TCP segments to `deliver`. `flush` then sends what the connections have to send.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<pub struct Listener>>

<<pub enum Event>>

<<receiving>>

<<sending>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module binds TCP connections to a std/ip interface.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/array";
import "std/i32";
import "std/i64";
import "std/ip";
import "std/ip/packet";
import "std/option";
import "std/tcp/conn";
```

### `pub struct Listener`

`listen` takes the interface, the port and a seed for the initial sequence numbers. Every connection the listener accepts takes the next number from the seed.

```fern
<<pub struct Listener>>=
pub const CONNECTIONS: i32 = 8;

// The name of one connection of a listener: its slot, below CONNECTIONS. A
// slot has a new connection after the connection in it closes.
pub struct ConnectionId { slot: i32 }

// A slot for one connection. `ends` are those of the packets that it sends.
@value
struct Slot { ends: packet.Ends, c: conn.Connection }

@value
pub struct Listener { iface: ip.Interface, port: i32, slots: Slot[], iss: u32 }

// A connection closes soon after its end, because a listener has few slots.
function options(): conn.Options {
  conn.Options { ...conn.options(), linger: 1000 }
}

function free(): Slot {
  Slot { ends: packet.Ends { source: [], source_port: 0, destination: [], port: 0 }, c: conn.none() }
}

pub function listen(iface: ip.Interface, port: i32, iss: u32): Listener {
  let slots: Slot[] = [];
  for _ in 0..CONNECTIONS {
    slots = slots.append(free());
  }
  Listener { iface: iface, port: port, slots: slots, iss: iss }
}

// The connections that are open, in any state but Closed.
pub function (l: Listener) active(): i32 {
  let n = 0;
  for s in l.slots {
    if !s.c.is_closed() {
      n += 1;
    }
  }
  n
}

// The state of connection `id`.
pub function (l: Listener) state(id: ConnectionId): conn.State {
  l.slots[id.slot].c.state
}

// The address and the port of the peer of connection `id`.
pub function (l: Listener) peer(id: ConnectionId): (u8[], i32) {
  let e = l.slots[id.slot].ends;
  (e.destination, e.port)
}

// The time at which a connection has work with no new frame.
pub function (l: Listener) due(): i64 {
  l.slots.fold(conn.NEVER, (at: i64, s: Slot): i64 => at.min(s.c.due()))
}
```

### `pub enum Event`

`Accepted` is a completed handshake. `Data` is bytes the peer sent, in order. `Finished` says the peer closed its side, so no more data comes. `Closed` says the connection is gone and its number is free. A connection that never completed its handshake gets no event.

```fern
<<pub enum Event>>=
pub enum Event { Accepted(ConnectionId), Data(ConnectionId, u8[]), Finished(ConnectionId), Closed(ConnectionId) }
```

### `receiving`

`poll` takes every frame the interface has and gives the TCP segments for the port to `deliver`. It then sends what the connections have to send, and gives the events. A program that polls calls it in a loop. A program that waits on the IRQ line of the device calls it once for each wake, after it acknowledges the device. `deliver` takes one segment: to its connection, to a free slot when it is a SYN, or a reset when neither.

```fern
<<receiving>>=
pub function (own l: Listener) poll(now: i64): (Listener, Event[]) {
  let out = l;
  let events: Event[] = [];
  while true {
    let Some(p) = out.iface.poll() else {
      break;
    };
    let packet.Tcp(ends, s) = p else {
      continue;
    };
    if ends.port == out.port {
      let (next, found) = out.deliver(ends, s, now);
      out = next;
      events = events.concat(found);
    }
  }
  let (flushed, more) = out.flush(now);
  (flushed, events.concat(more))
}

// Takes the segment `s` of a packet with the ends `ends`.
pub function (own l: Listener) deliver(ends: packet.Ends, s: conn.Segment, now: i64): (Listener, Event[]) {
  let back = ends.back();
  let at = l.slots.position((x: Slot): bool => !x.c.is_closed() && x.ends.same(back)).unwrap_or(-1);
  if at >= 0 {
    return l.moved(ConnectionId { slot: at }, (own c: conn.Connection): own conn.Connection => c.receive(s, now));
  }
  let free = l.slots.position((x: Slot): bool => x.c.is_closed()).unwrap_or(-1);
  if free >= 0 {
    if let Some(c) = conn.accept(s, l.iss, options()) {
      return (Listener { ...l, slots: l.slots.with(free, Slot { ends: back, c: c }), iss: l.iss + 64000 }, []);
    }
  }
  if let Some(r) = conn.reset(s) {
    let _ = l.iface.send_tcp(back, r);
  }
  (l, [])
}

// Gives connection `id` to `step`, and names what changed.
function (own l: Listener) moved(id: ConnectionId, step: (own conn.Connection) => own conn.Connection): (Listener, Event[]) {
  let Listener { iface, port, slots, iss } = l;
  let (slot, rest) = slots.swap_at(id.slot, free());
  let Slot { ends, c } = slot;
  let before = Seen { state: c.state, ended: c.finished() };
  let (after, events) = named(before, step(c), id);
  (Listener { iface: iface, port: port, slots: rest.with(id.slot, Slot { ends: ends, c: after }), iss: iss }, events)
}

// What the caller knows of a connection before a step.
struct Seen { state: conn.State, ended: bool }

// The events of a step, and the connection after the caller took its bytes.
function named(before: Seen, own c: conn.Connection, id: ConnectionId): (conn.Connection, Event[]) {
  let opening = before.state == conn.SynReceived;
  let up = !(c.state == conn.SynReceived) && !(opening && c.is_closed());
  let events: Event[] = if opening && up { [Accepted(id)] } else { [] };
  let (ended, closed) = (up && !before.ended && c.finished(), up && c.is_closed());
  let after = c;
  if after.waiting() > 0 {
    let (next, data) = after.read();
    after = next;
    events = events.append(Data(id, data));
  }
  if ended {
    events = events.append(Finished(id));
  }
  (after, if closed { events.append(Closed(id)) } else { events })
}
```

### `sending`

`write` queues bytes for a connection and `close` queues the end of the stream. `flush` sends what every connection has to send, and the retransmissions that are due.

```fern
<<sending>>=
// Changes connection `id` with no event.
function (own l: Listener) changed(id: ConnectionId, step: (own conn.Connection) => own conn.Connection): Listener {
  let Listener { iface, port, slots, iss } = l;
  let (slot, rest) = slots.swap_at(id.slot, free());
  let Slot { ends, c } = slot;
  Listener { iface: iface, port: port, slots: rest.with(id.slot, Slot { ends: ends, c: step(c) }), iss: iss }
}

pub function (own l: Listener) write(id: ConnectionId, data: u8[]): Listener {
  l.changed(id, (own c: conn.Connection): own conn.Connection => c.write(data[0:data.len()]))
}

pub function (own l: Listener) close(id: ConnectionId): Listener {
  l.changed(id, (own c: conn.Connection): own conn.Connection => c.close())
}

pub function (own l: Listener) flush(now: i64): (Listener, Event[]) {
  let out = l;
  let events: Event[] = [];
  for slot in 0..CONNECTIONS {
    if out.slots[slot].c.is_closed() {
      continue;
    }
    let iface = out.iface;
    let ends = out.slots[slot].ends;
    let (next, more) = out.moved(ConnectionId { slot: slot }, (own c: conn.Connection): own conn.Connection => sent(iface, ends, c, now));
    out = next;
    events = events.concat(more);
  }
  (out, events)
}

// Sends what a connection has to send.
function sent(iface: ip.Interface, ends: packet.Ends, own c: conn.Connection, now: i64): own conn.Connection {
  let (after, out) = c.transmit(now);
  for s in out {
    let _ = iface.send_tcp(ends, s);
  }
  after
}
```
