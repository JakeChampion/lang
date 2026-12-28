# The network of a user process

A user process of a kernel opens sockets with the Linux calls, and `std/user_process` answers them. This module holds the state behind those sockets: the interface, one `std/tcp` listener, the connections that the process did not accept yet, and the bytes that each connection received. It is the socket half of #15096, part of `docs/BARE-METAL-PLAN.md`.

The listener owns one port and accepts each SYN into a free slot of `tcp.CONNECTIONS`. `pump` takes the frames of the interface, sends what the connections have to send, and records the events. A completed handshake goes to the queue that `accept` takes from. The bytes of a connection wait in its slot until `read` takes them, so a connection can receive before the process accepts it.

A slot is used again after its connection closes. Thus each accept of a slot gives it a new generation, and the process names a connection by its slot and its generation. A call with an old generation finds a connection that is gone.

## Contracts

`listen` gives None when the process already listens: one listener reads every TCP segment of the interface. `read` gives None when the connection has no bytes and has not ended, so the caller waits or gives `EAGAIN`. It gives an empty array at the end of the stream, and for a connection that is gone. `write` gives false for a connection that is gone. The clock is in milliseconds, as for `std/tcp`.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<pub struct Net>>

<<pub function (n: Net) pump>>

<<the connections>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module holds the sockets of a user process over std/tcp.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/array";
import "std/ip";
import "std/option";
import "std/tcp";
```

### `pub struct Net`

```fern
<<pub struct Net>>=
// A connection that a process accepted. generation is the number of times
// that the slot of the connection had a connection, so the name of a
// connection that closed does not reach the next one in its slot.
pub struct Socket { id: tcp.ConnectionId, generation: i32 }

pub struct Net { iface: ip.Interface, iss: u32, listener: Option[tcp.Listener], queue: tcp.ConnectionId[], rx: u8[][], ended: boolean[], gone: boolean[], gen: i32[], closed: i32 }

// The network of a process on the interface. iss is the seed of the initial
// sequence numbers.
pub function new(iface: ip.Interface, iss: u32): Net {
  let rx: u8[][] = [];
  let flags: boolean[] = [];
  let gen: i32[] = [];
  for i in 0..tcp.CONNECTIONS {
    rx = rx.append([]);
    flags = flags.append(true);
    gen = gen.append(0);
  }
  return Net { iface: iface, iss: iss, listener: None, queue: [], rx: rx, ended: flags, gone: flags, gen: gen, closed: 0 };
}

// Listens on port, or None when the process already listens.
pub function (n: Net) listen(port: i32): Option[Net] {
  if (n.listener.is_some()) {
    return None;
  }
  return Some(Net { ...n, listener: Some(tcp.listen(n.iface, port, n.iss)) });
}

// Stops the listener. Each connection is then gone.
pub function (n: Net) unlisten(): Net {
  let gone = n.gone;
  for i in 0..gone.len() {
    gone = gone.with(i, true);
  }
  return Net { ...n, listener: None, queue: [], gone: gone };
}

// The connections that closed since the process started to listen.
pub function (n: Net) closed_count(): i32 {
  return n.closed;
}
```

### `pub function (n: Net) pump`

```fern
<<pub function (n: Net) pump>>=
pub function (n: Net) pump(now: i64): Net {
  let Some(l) = n.listener else {
    return n;
  };
  let (polled, events) = l.poll(now);
  let next = Net { ...n, listener: Some(polled) };
  for e in events {
    next = next.record(e);
  }
  return next;
}

function (n: Net) record(e: tcp.Event): Net {
  match (e) {
    Accepted(id) => {
      return Net { ...n, queue: n.queue.append(id), rx: n.rx.with(id.slot, []), ended: n.ended.with(id.slot, false), gone: n.gone.with(id.slot, false), gen: n.gen.with(id.slot, n.gen[id.slot] + 1) };
    },
    Data(id, bytes) => {
      return Net { ...n, rx: n.rx.with(id.slot, n.rx[id.slot].concat(bytes)) };
    },
    Finished(id) => {
      return Net { ...n, ended: n.ended.with(id.slot, true) };
    },
    Closed(id) => {
      return Net { ...n, ended: n.ended.with(id.slot, true), gone: n.gone.with(id.slot, true), queue: without(n.queue, id), closed: n.closed + 1 };
    }
  }
}

function without(ids: tcp.ConnectionId[], id: tcp.ConnectionId): tcp.ConnectionId[] {
  let out: tcp.ConnectionId[] = [];
  for i in ids {
    if (i.slot != id.slot) {
      out = out.append(i);
    }
  }
  return out;
}
```

### `the connections`

```fern
<<the connections>>=
// True when a connection waits for accept.
pub function (n: Net) pending(): boolean {
  return n.queue.len() > 0;
}

// The oldest connection that waits.
pub function (n: Net) accept(): (Net, Option[Socket]) {
  if (n.queue.len() == 0) {
    return (n, None);
  }
  let id = n.queue[0];
  let rest: tcp.ConnectionId[] = [];
  for i in 1..n.queue.len() {
    rest = rest.append(n.queue[i]);
  }
  return (Net { ...n, queue: rest }, Some(Socket { id: id, generation: n.gen[id.slot] }));
}

pub function (n: Net) live(s: Socket): boolean {
  return n.gen[s.id.slot] == s.generation && !n.gone[s.id.slot];
}

// True when read gives bytes or the end without a wait.
pub function (n: Net) readable(s: Socket): boolean {
  return !n.live(s) || n.rx[s.id.slot].len() > 0 || n.ended[s.id.slot];
}

// At most max of the bytes that the connection received.
pub function (n: Net) read(s: Socket, max: i32): (Net, Option[u8[]]) {
  if (!n.live(s)) {
    return (n, Some([]));
  }
  let slot = s.id.slot;
  let have = n.rx[slot];
  if (have.len() == 0) {
    if (n.ended[slot]) {
      return (n, Some([]));
    }
    return (n, None);
  }
  if (have.len() <= max) {
    return (Net { ...n, rx: n.rx.with(slot, []) }, Some(have));
  }
  return (Net { ...n, rx: n.rx.with(slot, have.slice(max, have.len())) }, Some(have.slice(0, max)));
}

pub function (n: Net) write(s: Socket, data: u8[]): (Net, boolean) {
  let Some(l) = n.listener else {
    return (n, false);
  };
  if (!n.live(s)) {
    return (n, false);
  }
  return (Net { ...n, listener: Some(l.write(s.id, data)) }, true);
}

// Ends the stream of the process. The connection closes when the peer ends too.
pub function (n: Net) close(s: Socket): Net {
  let Some(l) = n.listener else {
    return n;
  };
  if (!n.live(s)) {
    return n;
  }
  return Net { ...n, listener: Some(l.close(s.id)) };
}

// The address and the port of the peer of a connection.
pub function (n: Net) peer(s: Socket): (u8[], i32) {
  let Some(l) = n.listener else {
    return ([0u8, 0u8, 0u8, 0u8], 0);
  };
  let c = l.connections[s.id.slot];
  return (c.remote, c.remote_port);
}

// The port that the process listens on, or 0.
pub function (n: Net) port(): i32 {
  let Some(l) = n.listener else {
    return 0;
  };
  return l.port;
}
```
