# A TCP connection

This module is the state machine of one TCP connection (RFC 9293), with no device and no clock of its own. It works on `Segment` values and on a time in milliseconds that the caller supplies. `std/ip/packet` changes segments to IP packets and back, and `std/tcp` binds connections to an interface. The split keeps this module in the core partition, so a hosted test drives it with synthetic segments.

A connection opens with `accept`, for a SYN that arrived, or with `connect`. Each operation takes the connection and gives the new one. `receive` takes a segment from the peer, `write` takes bytes to send, and `read` gives the bytes that arrived. Only `transmit` gives segments to send, so the caller can take many segments and then send one acknowledgement for all of them. `due` is the time at which `transmit` has work with no new segment.

A connection does not know its addresses and ports. The caller keeps them, and it finds the connection of a segment.

- The window grows to the size of the buffer that the caller gives, with the window scale option (RFC 7323).
- Data that arrives out of order waits for the missing bytes.
- The retransmission timer follows the measured round-trip time (RFC 6298).
- A selective acknowledgement (RFC 2018) tells the peer which data came after a loss, and the sender sends only the missing parts again (RFC 6675). A part that is lost two times also goes again with no wait for the timer. When the last segments are lost, a probe finds it (RFC 8985).
- For a peer without that option, three duplicate acknowledgements send the missing segment again (RFC 6582). The congestion window follows RFC 5681.
- A reset counts only when its sequence number is the next one (RFC 5961).

The module has no timestamps.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<pub struct Segment>>

<<the sequence space>>

<<pub enum State>>

<<the bytes that wait>>

<<the receiving side>>

<<the sending side>>

<<the holes>>

<<pub struct Connection>>

<<opening>>

<<pub function (c: Connection) receive>>

<<pub function (c: Connection) transmit>>

<<the application side>>

<<pub function reset>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module is the state machine of one TCP connection, over segments and a
// clock that the caller supplies.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "std/array";
import "std/binary";
import "std/i32";
import "std/i64";
import "std/option";
```

### `pub struct Segment`

A segment is the TCP header without its ports, and the payload. `window` is the field of the header, before the window scale. `mss` is the maximum segment size option of a SYN, or 0 when the segment carries none. `scale` is the window scale option of a SYN, or -1.

`sacks` is the option of a SYN that permits selective acknowledgements. `sack` has the blocks of such an acknowledgement: the first sequence number of a block and the one after it, in turns.

The payload is the part of `data` from `start` to `end`. A segment that arrives names a part of its packet, and a segment to send names a part of the send queue. Thus the module makes no copy for a segment. The caller drops the segments of `transmit` before the next `write`. If it keeps them, `write` copies the queue.

```fern
<<pub struct Segment>>=
pub struct Segment { seq: u32, ack: u32, flags: i32, window: i32, mss: i32, scale: i32, sacks: bool, sack: u32[], data: u8[], start: i32, end: i32 }

pub const FIN: i32 = 1;

pub const SYN: i32 = 2;

pub const RST: i32 = 4;

pub const PSH: i32 = 8;

pub const ACK: i32 = 16;

// A segment with no option and no payload.
pub function bare(flags: i32, seq: u32, ack: u32, window: i32): Segment {
  Segment { seq: seq, ack: ack, flags: flags, window: window, mss: 0, scale: -1, sacks: false, sack: [], data: [], start: 0, end: 0 }
}

pub function (s: Segment) has(flag: i32): bool {
  (s.flags & flag) != 0
}

// The sequence numbers the segment takes: its payload, plus one for a SYN and
// one for a FIN.
pub function (s: Segment) length(): i32 {
  s.end - s.start + (if s.has(SYN) { 1 } else { 0 }) + (if s.has(FIN) { 1 } else { 0 })
}

// The payload, as its own array.
pub function (s: Segment) payload(): u8[] {
  binary.append_bytes([], s.data[s.start:s.end])
}
```

### `the sequence space`

Sequence numbers wrap, so the comparisons work on the difference as a signed number.

```fern
<<the sequence space>>=
// The bytes from b to a in the sequence space, below 0 when a is before b.
function gap(a: u32, b: u32): i32 {
  (a - b) as i32
}
```

### `pub enum State`

The states of RFC 9293. There is no `Listen`: the caller holds the port that listens, and the connection exists from the SYN on. `End` tells why a connection is `Closed`. `Refused` is a reset as the answer to `connect`, and `TimedOut` is a peer that does not answer.

```fern
<<pub enum State>>=
@derive(cmp.Eq)
pub enum State { SynSent, SynReceived, Established, FinWait1, FinWait2, Closing, TimeWait, CloseWait, LastAck, Closed }

@derive(cmp.Eq)
pub enum End { Open, Finished, Reset, Refused, TimedOut, Aborted }

pub function (s: State) to_string(): string {
  match s {
    SynSent => "syn-sent",
    SynReceived => "syn-received",
    Established => "established",
    FinWait1 => "fin-wait-1",
    FinWait2 => "fin-wait-2",
    Closing => "closing",
    TimeWait => "time-wait",
    CloseWait => "close-wait",
    LastAck => "last-ack",
    Closed => "closed",
  }
}

impl cmp.Display for State {}

// Whether the handshake is complete.
function (s: State) synchronized(): bool {
  !(s == SynSent || s == SynReceived)
}

// Whether the peer can still send data.
function (s: State) takes_data(): bool {
  s == Established || s == FinWait1 || s == FinWait2
}
```

### `the bytes that wait`

A `Queue` takes bytes at its end and gives them at its start. It moves its bytes only when the free part at the start is half of the array, so each byte moves one time on average.

```fern
<<the bytes that wait>>=
@value
struct Queue { bytes: u8[], head: i32 }

function queue(): Queue {
  Queue { bytes: [], head: 0 }
}

function (q: Queue) len(): i32 {
  q.bytes.len() - q.head
}

function (own q: Queue) add(data: [u8]): Queue {
  let Queue { bytes, head } = q;
  Queue { bytes: binary.append_bytes(bytes, data), head: head }
}

// The queue without its first `n` bytes.
function (own q: Queue) drop(n: i32): Queue {
  let Queue { bytes, head } = q;
  let at = head + n;
  if at == bytes.len() {
    return queue();
  }
  if at < 65536 || 2 * at < bytes.len() {
    return Queue { bytes: bytes, head: at };
  }
  Queue { bytes: binary.append_bytes([], bytes[at:bytes.len()]), head: 0 }
}
```

### `the receiving side`

`nxt` is the next sequence number that the connection waits for. `edge` is the end of the window that the peer knows. The window never goes back, and it does not grow in small steps, because each step costs a small segment of the peer.

`ahead` holds the data that arrived before its turn: runs of bytes with a hole between each two, in the order of the sequence numbers. `acks` is the number of acknowledgements to send now. Each segment out of order adds one, because a peer without selective acknowledgements counts them. One segment in order waits for the next one or for `ACK_MS`, so most acknowledgements are for two segments.

```fern
<<the receiving side>>=
// The time that an acknowledgement waits for a second segment.
pub const ACK_MS: i64 = 40;

// The time of a timer that does not run.
pub const NEVER: i64 = 9223372036854775807;

// The most runs of bytes that wait for the bytes before them.
const RUNS: i32 = 256;

// The most blocks that the options of one segment hold.
const BLOCKS: i32 = 4;

@value
struct Run { seq: u32, bytes: u8[], fin: bool }

@value
struct Receiver { nxt: u32, edge: u32, scale: i32, mss: i32, buffer: i32, got: Queue, ahead: Run[], sack: bool, latest: u32, acks: i32, ack_at: i64 }

// The smallest window scale that lets the field of 16 bits tell `buffer`.
function scale_of(buffer: i32): i32 {
  let n = 0;
  while n < 14 && buffer >> n > 65535 {
    n += 1;
  }
  n
}

function receiver(o: Options): Receiver {
  Receiver { nxt: 0, edge: 0, scale: scale_of(o.buffer), mss: o.mss, buffer: o.buffer, got: queue(), ahead: [], sack: false, latest: 0, acks: 0, ack_at: NEVER }
}

// Takes the options and the first sequence number of the SYN of the peer.
function (own r: Receiver) opened(s: Segment): Receiver {
  let scaled = s.scale >= 0;
  let scale = if scaled { r.scale } else { 0 };
  let buffer = if scaled { r.buffer } else { r.buffer.min(65535) };
  Receiver { ...r, nxt: s.seq + 1, edge: s.seq + 1, scale: scale, buffer: buffer, sack: s.sacks }
}

// The end of the window for the room that the buffer has now.
function (r: Receiver) room_edge(): u32 {
  r.nxt + (r.buffer - r.got.len()).max(0) as u32
}

// Whether the peer must hear of a larger window.
function (r: Receiver) opens(): bool {
  gap(r.room_edge(), r.edge) >= (2 * r.mss).min(r.buffer / 2).max(1)
}

// The receiver that tells its whole window, when the step is large enough.
function (own r: Receiver) told(): Receiver {
  let edge = if r.opens() || gap(r.edge, r.nxt) <= 0 { r.room_edge() } else { r.edge };
  Receiver { ...r, edge: edge, acks: 0, ack_at: NEVER }
}

// The window field of a segment. It rounds up, so the window does not go
// back by a part of a unit.
function (r: Receiver) field(): i32 {
  let n = gap(r.edge, r.nxt).max(0);
  (n + (1 << r.scale) - 1 >> r.scale).min(65535)
}

function (own r: Receiver) ack_now(): Receiver {
  Receiver { ...r, acks: r.acks + 1 }
}

// An acknowledgement for data in order: the second one goes at once.
function (own r: Receiver) ack_soon(now: i64): Receiver {
  if r.ack_at != NEVER {
    return Receiver { ...r, acks: r.acks.max(1) };
  }
  Receiver { ...r, ack_at: now + ACK_MS }
}

// Whether a segment touches the window (RFC 9293, section 3.10.7.4).
function (r: Receiver) accepts(s: Segment): bool {
  let n = s.length();
  let from = gap(s.seq, r.nxt);
  let size = gap(r.edge, r.nxt).max(0);
  if n == 0 {
    return from == 0 || from > 0 && from < size;
  }
  size > 0 && from < size && from + n > 0
}

// Takes the payload and the FIN of a segment that the window accepts. True
// says that the FIN of the peer came, with each byte before it.
function (own r: Receiver) take(s: Segment, now: i64): (Receiver, bool) {
  let skip = gap(r.nxt, s.seq).max(0);
  let end = s.end.min(s.start + gap(r.edge, s.seq));
  let fin = s.has(FIN) && end == s.end;
  let from = (s.start + skip).min(end);
  if gap(s.seq, r.nxt) > 0 {
    return (r.keep(s.seq, s.data[from:end], fin).ack_now(), false);
  }
  let n = end - from;
  let next = Receiver { ...r, got: r.got.add(s.data[from:end]), nxt: r.nxt + n as u32 };
  if fin {
    return (Receiver { ...next, nxt: next.nxt + 1, ahead: [] }.ack_now(), true);
  }
  if next.ahead.len() > 0 {
    return next.joined();
  }
  (if n > 0 { next.ack_soon(now) } else { next.ack_now() }, false)
}

function (r: Run) end(): u32 {
  r.seq + r.bytes.len() as u32
}

// The run with the bytes `data` at `seq`, which touches it or is in it.
function (own r: Run) with_bytes(seq: u32, data: [u8], fin: bool): Run {
  let Run { seq: first, bytes, fin: last } = r;
  let skip = gap(first + bytes.len() as u32, seq);
  let more = if skip < data.len() { binary.append_bytes(bytes, data[skip:data.len()]) } else { bytes };
  Run { seq: first, bytes: more, fin: last || fin }
}

// Puts data that came before its turn in `ahead`. Data that would make one
// more run than the limit is lost.
function (own r: Receiver) keep(seq: u32, data: [u8], fin: bool): Receiver {
  let Receiver { nxt, edge, scale, mss, buffer, got, ahead, sack, latest, acks, ack_at } = r;
  let at = ahead.len();
  while at > 0 && gap(ahead[at - 1].seq, seq) > 0 {
    at -= 1;
  }
  let full = ahead.len() == RUNS;
  let runs = if at > 0 && gap(seq, ahead[at - 1].end()) <= 0 {
    closed_up(extended(ahead, at - 1, seq, data, fin), at - 1)
  } else if full {
    ahead
  } else {
    closed_up(placed(ahead, Run { seq: seq, bytes: binary.append_bytes([], data), fin: fin }, at), at)
  };
  Receiver { nxt: nxt, edge: edge, scale: scale, mss: mss, buffer: buffer, got: got, ahead: runs, sack: sack, latest: seq, acks: acks, ack_at: ack_at }
}

function extended(own list: Run[], at: i32, seq: u32, data: [u8], fin: bool): Run[] {
  let (run, rest) = list.swap_at(at, Run { seq: 0, bytes: [], fin: false });
  rest.with(at, run.with_bytes(seq, data, fin))
}

// Joins the run at `at` with the runs after it that it touches now.
function closed_up(own list: Run[], at: i32): Run[] {
  let out = list;
  let n = 0;
  while at + 1 + n < out.len() && gap(out[at].end(), out[at + 1 + n].seq) >= 0 {
    let next = out[at + 1 + n];
    out = extended(out, at, next.seq, next.bytes, next.fin);
    n += 1;
  }
  if n == 0 {
    return out;
  }
  out.slice(0, at + 1).concat(out.slice(at + 1 + n, out.len()))
}

function placed(own list: Run[], own p: Run, at: i32): Run[] {
  let out = list.append(p);
  let i = out.len() - 1;
  while i > at {
    let (a, b) = (out[i - 1], out[i]);
    out = out.with(i - 1, b).with(i, a);
    i -= 1;
  }
  out
}

// Takes the runs that are in order now, and acknowledges them at once.
function (own r: Receiver) joined(): (Receiver, bool) {
  let Receiver { nxt, edge, scale, mss, buffer, got, ahead, sack, latest, acks, ack_at } = r;
  let n = 0;
  let fin = false;
  while !fin && n < ahead.len() && gap(ahead[n].seq, nxt) <= 0 {
    let p = ahead[n];
    let skip = gap(nxt, p.seq);
    if skip <= p.bytes.len() {
      got = got.add(p.bytes[skip:p.bytes.len()]);
      nxt += (p.bytes.len() - skip) as u32;
      fin = p.fin;
    }
    n += 1;
  }
  let left = if fin { [] } else if n == 0 { ahead } else { ahead.slice(n, ahead.len()) };
  (Receiver { nxt: if fin { nxt + 1 } else { nxt }, edge: edge, scale: scale, mss: mss, buffer: buffer, got: got, ahead: left, sack: sack, latest: latest, acks: acks + 1, ack_at: ack_at }, fin)
}

// The acknowledgements to send now: at most `acks`, and with blocks no more
// than the blocks need.
function (r: Receiver) ack_count(now: i64): i32 {
  let least = if r.ack_at <= now || r.opens() { 1 } else { 0 };
  let most = if r.sack && r.ahead.len() > 0 { (r.ahead.len() + BLOCKS - 1) / BLOCKS } else { r.acks };
  r.acks.min(most).max(least)
}

// The blocks of acknowledgement `k`. The run of the latest segment is the
// first one (RFC 2018). The runs before it follow, and then the last runs.
function (r: Receiver) blocks(k: i32): u32[] {
  let count = r.ahead.len();
  let out: u32[] = [];
  if !r.sack || count == 0 {
    return out;
  }
  let first = count - 1;
  while first > 0 && gap(r.ahead[first].seq, r.latest) > 0 {
    first -= 1;
  }
  for i in k * BLOCKS..(k * BLOCKS + BLOCKS).min(count) {
    let run = r.ahead[(first - i + count) % count];
    out = out.append(run.seq).append(run.end() + (if run.fin { 1 } else { 0 }));
  }
  out
}
```

### `the sending side`

`una` is the oldest sequence number that the peer did not acknowledge. `nxt` is the next one to send. `queue` holds the bytes from the sequence number `base` on.

`holes` has the parts between `una` and `top` that the peer does not have, as far as this end knows. `top` is the end of the last part that the peer told of, or `una`.

`cwnd` is the congestion window. It limits `pipe`, the bytes that are in the network. `recovering` is true from the first sign of a loss until the peer has all that went out before it, up to `recover`. `again` asks for one segment of a hole with no regard to `cwnd`. `dups` counts the duplicate acknowledgements of a peer without selective ones.

The round-trip time comes from one segment at a time. `timed` is its end, and `timed_at` is the time at which it went, or -1. A segment that went two times gives no measure.

```fern
<<the sending side>>=
// The first retransmission timeout, its limits, and the retransmissions
// after which the connection gives up.
pub const RTO_MS: i64 = 1000;

const RTO_MIN_MS: i64 = 200;

const RTO_MAX_MS: i64 = 60000;

pub const RETRIES: i32 = 10;

// The segment size for a peer that gives none (RFC 9293).
const DEFAULT_MSS: i32 = 536;

const MAX_CWND: i32 = 1073741824;

@value
struct Sender {
  una: u32,
  nxt: u32,
  base: u32,
  queue: Queue,
  fin: bool,
  window: i32,
  scale: i32,
  seen: u32,
  mss: i32,
  cwnd: i32,
  ssthresh: i32,
  dups: i32,
  recovering: bool,
  recover: u32,
  again: bool,
  sack: bool,
  holes: Hole[],
  top: u32,
  resent: i32,
  landed: i32,
  srtt: i64,
  rttvar: i64,
  rto: i64,
  timed: u32,
  timed_at: i64,
  timer: i64,
  probe_at: i64,
  heard: bool,
  retries: i32,
}

function sender(iss: u32): Sender {
  Sender {
    una: iss,
    nxt: iss,
    base: iss + 1,
    queue: queue(),
    fin: false,
    window: 0,
    scale: 0,
    seen: 0,
    mss: DEFAULT_MSS,
    cwnd: 0,
    ssthresh: MAX_CWND,
    dups: 0,
    recovering: false,
    recover: iss,
    again: false,
    sack: false,
    holes: [],
    top: iss,
    resent: LATE,
    landed: 0,
    srtt: -1,
    rttvar: 0,
    rto: RTO_MS,
    timed: iss,
    timed_at: -1,
    timer: NEVER,
    probe_at: NEVER,
    heard: false,
    retries: 0,
  }
}

// The options of the SYN of the peer. The first window is that of RFC 6928.
function (own t: Sender) opened(s: Segment, limit: i32): Sender {
  let mss = (if s.mss > 0 { s.mss } else { DEFAULT_MSS }).min(limit).max(64);
  Sender { ...t, mss: mss, scale: s.scale.clamp(0, 14), window: s.window, seen: s.seq, sack: s.sacks, cwnd: (10 * mss).min((2 * mss).max(14600)) }
}

// The sequence number after all data and the FIN.
function (t: Sender) end(): u32 {
  t.base + t.queue.len() as u32 + (if t.fin { 1 } else { 0 })
}

function (t: Sender) in_flight(): i32 {
  gap(t.nxt, t.una)
}

function (own t: Sender) armed(now: i64): Sender {
  if t.timer != NEVER {
    return t;
  }
  Sender { ...t, timer: now + t.rto }
}

// Takes the acknowledgement and the window of a segment.
function (own t: Sender) take_ack(s: Segment, now: i64): Sender {
  let moved = gap(s.ack, t.una);
  let same = s.window << t.scale == t.window;
  let heard = Sender { ...t.take_window(s, moved), heard: true, probe_at: NEVER };
  let next = if moved > 0 { heard.advanced(s.ack, moved, now) } else { heard };
  if next.sack {
    return if s.sack.len() > 0 && moved >= 0 { next.told_of(s.sack, now) } else { next.answered(moved) };
  }
  if moved == 0 && same && s.length() == 0 && next.in_flight() > 0 {
    return next.duplicate();
  }
  next.answered(moved)
}

// Takes the window of a segment that is not older than the last one.
function (own t: Sender) take_window(s: Segment, moved: i32): Sender {
  if moved <= 0 && gap(s.seq, t.seen) < 0 {
    return t;
  }
  Sender { ...t, window: s.window << t.scale, seen: s.seq }
}

// An answer to a probe of a closed window ends the count of the probes.
function (own t: Sender) answered(moved: i32): Sender {
  if moved > 0 || t.in_flight() > 0 {
    return t;
  }
  Sender { ...t, retries: 0 }
}

// The peer acknowledged `n` more sequence numbers, up to `ack`.
function (own t: Sender) advanced(ack: u32, n: i32, now: i64): Sender {
  let una = t.una;
  let timed = t.measured(ack, now).filled(una, ack);
  let bytes = gap(ack, timed.base).max(0).min(timed.queue.len());
  let base = timed.base + bytes as u32;
  let top = if gap(ack, timed.top) > 0 { ack } else { timed.top };
  let next = Sender { ...timed, una: ack, top: top, base: base, queue: timed.queue.drop(bytes), retries: 0, timer: NEVER };
  let wide = next.widened(n);
  if wide.in_flight() > 0 { wide.armed(now) } else { wide }
}

// The congestion window after an acknowledgement of `n` new bytes.
function (own t: Sender) widened(n: i32): Sender {
  if t.recovering && gap(t.una, t.recover) < 0 {
    return if t.sack { t } else { t.partly(n) };
  }
  if t.recovering {
    return Sender { ...t, recovering: false, again: false, dups: 0, cwnd: t.ssthresh };
  }
  let more = if t.cwnd < t.ssthresh { n.min(2 * t.mss) } else { (t.mss as i64 * (t.mss as i64) / (t.cwnd.max(1) as i64)).max(1) as i32 };
  Sender { ...t, dups: 0, cwnd: (t.cwnd + more).min(MAX_CWND) }
}

// Without selective acknowledgements, an acknowledgement below `recover`
// shows that the next segment is lost too. The duplicates told of the
// segments that it covers, less the one that filled the hole.
function (own t: Sender) partly(n: i32): Sender {
  let dups = (t.dups - n / t.mss + 1).max(0);
  let next = Sender { ...t, dups: dups, again: true };
  next.lost_at_una()
}

function (own t: Sender) lost_at_una(): Sender {
  let end = if t.in_flight() > t.mss { t.una + t.mss as u32 } else { t.nxt };
  Sender { ...t, holes: [hole(t.una, end, true)], top: end }
}

function (own t: Sender) duplicate(): Sender {
  let next = Sender { ...t, dups: t.dups + 1 };
  if next.dups < 3 || next.recovering || !next.new_event() {
    return next;
  }
  next.lost_at_una().recovered()
}

// One loss event makes the window smaller one time (RFC 6582).
function (t: Sender) new_event(): bool {
  gap(t.una, t.recover) >= 0
}

// Starts the recovery from a loss.
function (own t: Sender) recovered(): Sender {
  let half = (t.in_flight() / 2).max(2 * t.mss);
  Sender { ...t, recovering: true, recover: t.nxt, again: true, ssthresh: half, cwnd: half }
}

// The timeout that follows the round-trip time (RFC 6298).
function (own t: Sender) measured(ack: u32, now: i64): Sender {
  if t.timed_at < 0 || gap(ack, t.timed) < 0 {
    // A new acknowledgement ends the back-off.
    return if t.retries > 0 && t.srtt >= 0 { Sender { ...t, rto: timeout(t.srtt, t.rttvar) } } else { t };
  }
  t.timed_to(now)
}

function (own t: Sender) timed_to(now: i64): Sender {
  let took = now - t.timed_at;
  let (srtt, rttvar) = if t.srtt < 0 { (8 * took, 2 * took) } else { (t.srtt + took - t.srtt / 8, t.rttvar + (took - t.srtt / 8).abs() - t.rttvar / 4) };
  Sender { ...t, srtt: srtt, rttvar: rttvar, rto: timeout(srtt, rttvar), timed_at: -1 }
}

// `srtt` has eight times the mean, and `rttvar` has four times the
// deviation.
function timeout(srtt: i64, rttvar: i64): i64 {
  (srtt / 8 + rttvar.max(1)).clamp(RTO_MIN_MS, RTO_MAX_MS)
}

// After a timeout, all that went out is one hole, because the peer can lose
// data of a selective acknowledgement (RFC 2018). The window is one segment.
function (own t: Sender) expired(now: i64): Sender {
  let rto = (2 * t.rto).min(RTO_MAX_MS);
  let half = (t.in_flight() / 2).max(2 * t.mss);
  Sender { ...t, holes: [hole(t.una, t.nxt, true)], top: t.nxt, rto: rto, timer: now + rto, retries: t.retries + 1, ssthresh: if t.retries == 0 { half } else { t.ssthresh }, cwnd: t.mss, dups: 0, recovering: false, recover: t.nxt, again: false, timed_at: -1, heard: false, probe_at: NEVER }
}

// The bytes of the next segment of new data, with `pipe` bytes in the
// network. It is 0 when the windows have no room for a segment that is
// worth it.
function (t: Sender) next_size(pipe: i32): i32 {
  let waits = t.queue.len() - gap(t.nxt, t.base);
  let room = (t.window - t.in_flight()).min(t.cwnd - pipe);
  let n = waits.min(t.mss).min(room);
  if n <= 0 || n < waits && n < t.mss && t.in_flight() > 0 { 0 } else { n }
}

// Whether the FIN is the next thing to send.
function (t: Sender) fin_next(): bool {
  t.fin && gap(t.nxt, t.base) == t.queue.len()
}

// The sender after `n` sequence numbers went out at `nxt`.
function (own t: Sender) sent(n: i32, now: i64): Sender {
  let nxt = t.nxt + n as u32;
  let next = Sender { ...t, nxt: nxt }.armed(now);
  if next.timed_at < 0 { Sender { ...next, timed: nxt, timed_at: now } } else { next }
}
```

### `the holes`

A hole is a part of the sequence space from `from` to `to` that the peer does not have. A hole is `lost` when the peer has data of three segments after it. Only a lost hole goes again. Its bytes before `next` went again, and its bytes from `next` on did not.

A part that goes again can be lost one more time. Two signs show it, and both use the order in which the segments went out. `mark` is the value of `nxt` when the hole went again, so data above it went later. `turn` is the number of the last segment that went again for the hole, and `landed` is the highest number that arrived. When the peer has something that went later, the whole hole goes again. Thus a lost repair costs one round trip, and not a timeout.

Nothing comes after the last segments, so nothing shows that they are lost. When no acknowledgement comes for two round trips, one segment goes again as a probe. It is the first one of the holes. With no hole, it is the last segment. All before it is one hole then, and the `turn` of that hole makes it lost when the probe arrives. A hole that did not go again has the `turn` 0.

After a timeout, all that went out is one hole. For a peer without selective acknowledgements, the only hole is the first segment that it did not acknowledge.

```fern
<<the holes>>=
// The most holes. A peer that tells of more gets a timeout for the others.
const HOLES: i32 = 1024;

// The segments that can arrive out of order without the sign of a loss.
const LATE: i32 = 3;

@value
struct Hole { from: u32, to: u32, next: u32, lost: bool, mark: u32, turn: i32 }

function hole(from: u32, to: u32, lost: bool): Hole {
  Hole { from: from, to: to, next: from, lost: lost, mark: from, turn: 0 }
}

// The least time before a probe, and the time that a peer can wait before it
// acknowledges one segment.
const PROBE_MS: i64 = 10;

const DELAY_MS: i64 = 40;

// Sets the time of the probe. Each acknowledgement permits one.
function (own t: Sender) watched(now: i64): Sender {
  if !t.sack || !t.heard || t.srtt < 0 || t.in_flight() == 0 {
    return Sender { ...t, probe_at: NEVER };
  }
  let wait = (t.srtt / 4).max(PROBE_MS) + (if t.in_flight() <= t.mss { DELAY_MS } else { 0 });
  Sender { ...t, probe_at: now + wait }
}

function (own t: Sender) probing(now: i64): Sender {
  let next = Sender { ...t, again: true, heard: false, probe_at: NEVER, timer: now + t.rto };
  if next.holes.len() > 0 { next.first_again() } else { next.last_again() }
}

function (own t: Sender) first_again(): Sender {
  let h = t.holes[0];
  Sender { ...t, holes: t.holes.with(0, Hole { ...h, lost: true, next: h.from }) }
}

function (own t: Sender) last_again(): Sender {
  let from = t.nxt - t.in_flight().min(t.mss) as u32;
  let before: Hole[] = [];
  if gap(from, t.una) > 0 {
    before = before.append(Hole { ...hole(t.una, from, false), turn: t.resent + 1 - LATE });
  }
  let end = t.nxt;
  Sender { ...t, holes: before.append(hole(from, end, true)), top: end }
}

// The bytes of a hole that are in the network.
function (h: Hole) flies(): i32 {
  gap(if h.lost { h.next } else { h.to }, h.from)
}

// The bytes in the network. Each duplicate acknowledgement shows that one
// segment left it.
function (t: Sender) pipe(): i32 {
  let n = gap(t.nxt, t.top);
  for h in t.holes {
    n += h.flies();
  }
  (n - t.dups * t.mss).max(0)
}

// Takes the blocks of a selective acknowledgement.
function (own t: Sender) told_of(blocks: u32[], now: i64): Sender {
  let next = t;
  let i = 0;
  while i + 1 < blocks.len() {
    let (from, to) = (blocks[i], blocks[i + 1]);
    if gap(from, next.una) >= 0 && gap(to, from) > 0 && gap(to, next.nxt) <= 0 {
      next = next.has_part(from, to, now);
    }
    i += 2;
  }
  let judged = next.judged();
  if !judged.recovering && judged.new_event() && judged.next_hole(0) >= 0 { judged.recovered() } else { judged }
}

// The peer has the bytes from `from` to `to`.
function (own t: Sender) has_part(from: u32, to: u32, now: i64): Sender {
  let fresh = t.timed_at >= 0 && gap(t.timed, from) > 0 && gap(to, t.timed) >= 0;
  let next = if fresh { t.timed_to(now) } else { t };
  if gap(to, next.top) <= 0 {
    return next.filled(from, to);
  }
  if gap(from, next.top) <= 0 {
    let top = next.top;
    return Sender { ...next.filled(from, top), top: to };
  }
  if next.holes.len() == HOLES {
    return next;
  }
  Sender { ...next, holes: next.holes.append(hole(next.top, from, false)), top: to }
}

// Takes the part from `from` to `to` out of the holes.
function (own t: Sender) filled(from: u32, to: u32): Sender {
  let last = t.holes.len();
  while last > 0 && gap(t.holes[last - 1].from, to) >= 0 {
    last -= 1;
  }
  let first = last;
  while first > 0 && gap(t.holes[first - 1].to, from) > 0 {
    first -= 1;
  }
  if first == last {
    return t;
  }
  let landed = t.landed;
  let parts: Hole[] = [];
  for h in t.holes[first:last] {
    if gap(h.next, h.from) > 0 && gap(h.next, from) > 0 {
      landed = landed.max(h.turn);
    }
    parts = parts.append_part(h, h.from, from).append_part(h, to, h.to);
  }
  let holes = t.holes.slice(0, first).concat(parts).concat(t.holes.slice(last, t.holes.len()));
  Sender { ...t, holes: holes, landed: landed }
}

// Adds the part of the hole `h` from `from` to `to`, when it has a byte.
function (own list: Hole[]) append_part(h: Hole, from: u32, to: u32): Hole[] {
  if gap(to, from) <= 0 {
    return list;
  }
  let next = if gap(h.next, from) < 0 { from } else if gap(h.next, to) > 0 { to } else { h.next };
  list.append(Hole { ...h, from: from, to: to, next: next })
}

// Finds the holes that are lost, and those that are lost one more time.
function (own t: Sender) judged(): Sender {
  let late = LATE * t.mss;
  let after = 0;
  let edge = t.top;
  let holes = t.holes;
  let i = holes.len() - 1;
  while i >= 0 {
    let h = holes[i];
    after += gap(edge, h.to);
    edge = h.from;
    if !h.lost && after > late - t.mss {
      holes = holes.with(i, Hole { ...h, lost: true });
    } else if h.turn > 0 && t.landed - h.turn >= LATE || gap(h.next, h.from) > 0 && gap(t.top, h.mark) > late {
      holes = holes.with(i, Hole { ...h, lost: true, next: h.from, turn: 0 });
    }
    i -= 1;
  }
  Sender { ...t, holes: holes }
}

// The first lost hole from `i` on with bytes that did not go again, or -1.
function (t: Sender) next_hole(i: i32): i32 {
  for k in i..t.holes.len() {
    if t.holes[k].lost && t.holes[k].next != t.holes[k].to {
      return k;
    }
  }
  -1
}

// The sender after `n` sequence numbers of the hole `i` went again.
function (own t: Sender) resent_part(i: i32, n: i32, now: i64): Sender {
  let h = t.holes[i];
  let turn = t.resent + 1;
  let next = h.next + n as u32;
  // A segment that went two times gives no time (Karn).
  let timed_at = if gap(t.timed, h.next) > 0 && gap(next, t.timed) >= 0 { -1 } else { t.timed_at };
  let holes = t.holes.with(i, Hole { ...h, next: next, mark: t.nxt, turn: turn });
  Sender { ...t, holes: holes, resent: turn, again: false, timed_at: timed_at }.armed(now)
}
```

### `pub struct Connection`

`Options` has the largest segment that this end takes and the size of its receive buffer. `linger` is the time in `TimeWait`, in which the connection still answers a FIN that came two times.

```fern
<<pub struct Connection>>=
pub struct Options { mss: i32, buffer: i32, linger: i64 }

// The options for an Ethernet link.
pub function options(): Options {
  Options { mss: 1460, buffer: 262144, linger: 60000 }
}

@value
pub struct Connection { state: State, end: End, options: Options, rx: Receiver, tx: Sender, close_at: i64, replies: Segment[] }

pub function (c: Connection) is_closed(): bool {
  c.state == Closed
}

// A closed connection: the value of a free slot.
pub function none(): Connection {
  let o = options();
  Connection { state: Closed, end: Finished, options: o, rx: receiver(o), tx: sender(0), close_at: NEVER, replies: [] }
}

function (own c: Connection) closed(why: End): Connection {
  Connection { ...c, state: Closed, end: why, tx: sender(c.tx.nxt), close_at: NEVER }
}

function (own c: Connection) ack_now(): Connection {
  Connection { ...c, rx: c.rx.ack_now() }
}
```

### `opening`

`accept` takes a SYN for a port that listens, and the first sequence number of this end. It is `None` for a segment that is not a plain SYN. `connect` opens a connection to a peer that listens. In both cases, the next `transmit` gives the first segment. A caller that must not answer yet keeps the SYN and calls `accept` later.

The sequence number must be a number that a stranger cannot guess (RFC 6528).

```fern
<<opening>>=
pub function accept(s: Segment, iss: u32, o: Options): Option[Connection] {
  if (s.flags & (SYN | ACK | RST | FIN)) != SYN {
    return None;
  }
  let rx = receiver(o).opened(s);
  Some(Connection { state: SynReceived, end: Open, options: o, rx: rx, tx: sender(iss).opened(s, o.mss), close_at: NEVER, replies: [] })
}

pub function connect(iss: u32, o: Options): Connection {
  Connection { state: SynSent, end: Open, options: o, rx: receiver(o), tx: sender(iss), close_at: NEVER, replies: [] }
}
```

### `pub function (c: Connection) receive`

`receive` takes a segment of the connection. The checks have the order of RFC 9293: the sequence number, the reset, the SYN, the acknowledgement, the data and the FIN. A segment outside the window gets an acknowledgement and nothing more.

```fern
<<pub function (c: Connection) receive>>=
pub function (own c: Connection) receive(s: Segment, now: i64): Connection {
  match c.state {
    Closed => c,
    SynSent => c.answered(s, now),
    _ => c.arrived(s, now),
  }
}

// The answer to the SYN of `connect`.
function (own c: Connection) answered(s: Segment, now: i64): Connection {
  let good = s.has(ACK) && s.ack == c.tx.una + 1 && c.tx.nxt != c.tx.una;
  if s.has(ACK) && !good {
    return c.refused(s);
  }
  if s.has(RST) {
    return if good { c.closed(Refused) } else { c };
  }
  if !s.has(SYN) {
    return c;
  }
  let Connection { options, rx, tx, replies, .. } = c;
  let heard = rx.opened(s);
  let ready = tx.opened(s, options.mss);
  if good {
    return Connection { state: Established, end: Open, options: options, rx: heard.ack_now(), tx: ready.advanced(s.ack, 1, now), close_at: NEVER, replies: replies };
  }
  // Both ends opened at the same time. The SYN goes again, with an
  // acknowledgement.
  Connection { state: SynReceived, end: Open, options: options, rx: heard, tx: ready.syn_lost(), close_at: NEVER, replies: replies }
}

// Answers a segment of another connection with a reset.
function (own c: Connection) refused(s: Segment): Connection {
  match reset(s) {
    Some(r) => Connection { ...c, replies: c.replies.append(r) },
    None => c,
  }
}

function (own c: Connection) arrived(s: Segment, now: i64): Connection {
  if !c.rx.accepts(s) {
    return c.outside(s, now);
  }
  if s.has(RST) {
    return if s.seq == c.rx.nxt { c.closed(Reset) } else { c.ack_now() };
  }
  if s.has(SYN) {
    return c.ack_now();
  }
  if !s.has(ACK) {
    return c;
  }
  if gap(s.ack, c.tx.nxt) > 0 {
    return if c.state == SynReceived { c.refused(s) } else { c.ack_now() };
  }
  let acked = c.acknowledged(s, now);
  if s.length() == 0 || !acked.state.takes_data() { acked } else { acked.filled(s, now) }
}

// A segment outside the window. A SYN that comes again gets the SYN-ACK
// again. Each other segment gets an acknowledgement, which also answers a
// probe of a closed window. Its own acknowledgement counts when it is good.
function (own c: Connection) outside(s: Segment, now: i64): Connection {
  if s.has(RST) {
    return c;
  }
  let opening = c.state == SynReceived;
  if opening && s.has(SYN) && !s.has(ACK) {
    return Connection { ...c, tx: c.tx.syn_lost() };
  }
  // The SYN-ACK of a peer that opened at the same time counts too.
  let acked = if s.has(ACK) && (opening || !s.has(SYN)) && gap(s.ack, c.tx.nxt) <= 0 && gap(s.ack, c.tx.una) > 0 { c.acknowledged(s, now) } else { c };
  acked.ack_now()
}

// Applies an acknowledgement: the handshake completes, and a FIN that the
// peer has moves the state.
function (own c: Connection) acknowledged(s: Segment, now: i64): Connection {
  if c.state == SynReceived && gap(s.ack, c.tx.una) <= 0 {
    return c;
  }
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  // The window of a SYN has no scale.
  let t = tx.take_ack(s, now);
  let fin = t.fin && t.una == t.end();
  let next = Connection { state: if state == SynReceived { Established } else { state }, end: end, options: options, rx: rx, tx: t, close_at: close_at, replies: replies };
  if fin { next.fin_acked(now) } else { next }
}

function (own c: Connection) fin_acked(now: i64): Connection {
  match c.state {
    FinWait1 => Connection { ...c, state: FinWait2 },
    Closing => c.lingering(now),
    LastAck => c.closed(Finished),
    _ => c,
  }
}

function (own c: Connection) lingering(now: i64): Connection {
  Connection { ...c, state: TimeWait, close_at: now + c.options.linger }
}

// Takes the data and the FIN of a segment.
function (own c: Connection) filled(s: Segment, now: i64): Connection {
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  let (r, fin) = rx.take(s, now);
  let next = Connection { state: state, end: end, options: options, rx: r, tx: tx, close_at: close_at, replies: replies };
  if !fin {
    return next;
  }
  match next.state {
    Established => Connection { ...next, state: CloseWait },
    FinWait1 => Connection { ...next, state: Closing },
    _ => next.lingering(now),
  }
}
```

### `pub function (c: Connection) transmit`

`transmit` gives the segments to send at the time `now`. It runs the timers, and then it sends what the two windows allow. A segment with data carries the acknowledgement too.

When the peer closed its window, the timer sends a probe: an old sequence number, which the peer must answer with its window. The connection ends after `RETRIES` timeouts in a row with no answer.

```fern
<<pub function (c: Connection) transmit>>=
pub function (own c: Connection) transmit(now: i64): (Connection, Segment[]) {
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  let next = Connection { state: state, end: end, options: options, rx: rx, tx: tx, close_at: close_at, replies: [] };
  if next.state == Closed {
    return (next, replies);
  }
  if next.close_at <= now {
    return (next.closed(Finished), replies);
  }
  if next.tx.probe_at <= now && next.tx.timer > now {
    return Connection { ...next, tx: next.tx.probing(now) }.sending(replies, now);
  }
  if next.tx.timer > now {
    return next.sending(replies, now);
  }
  if next.tx.retries >= RETRIES {
    return (next.closed(TimedOut), replies);
  }
  if next.tx.in_flight() > 0 {
    return Connection { ...next, tx: next.tx.expired(now) }.sending(replies, now);
  }
  let t = next.tx;
  let rto = (2 * t.rto).min(RTO_MAX_MS);
  let probe = bare(ACK, t.una - 1, next.rx.nxt, next.rx.field());
  (Connection { ...next, tx: Sender { ...t, rto: rto, timer: now + rto, retries: t.retries + 1 } }, replies.append(probe))
}

function (own c: Connection) sending(own out: Segment[], now: i64): (Connection, Segment[]) {
  if !c.state.synchronized() {
    return c.send_syn(out, now);
  }
  let acks = c.rx.ack_count(now);
  let before = out.len();
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  // A segment that goes out tells the whole window.
  let told = if acks > 0 || tx.has_work() { rx.told() } else { rx };
  let (t, sent) = tx.send_data(out, told.nxt, told.field(), now);
  let closing = t.fin && t.nxt == t.end();
  // Data carries one acknowledgement, but no blocks.
  let carried = acks == 1 && sent.len() > before && told.blocks(0).len() == 0;
  for k in 0..if carried { 0 } else { acks } {
    sent = sent.append(Segment { ...bare(ACK, t.nxt, told.nxt, told.field()), sack: told.blocks(k) });
  }
  (Connection { state: if closing { fin_state(state) } else { state }, end: end, options: options, rx: told, tx: t, close_at: close_at, replies: replies }, sent)
}

// The state after the FIN went out.
function fin_state(s: State): State {
  match s {
    Established => FinWait1,
    CloseWait => LastAck,
    _ => s,
  }
}

// Sends the SYN of `connect` or the SYN-ACK of `accept`.
function (own c: Connection) send_syn(own out: Segment[], now: i64): (Connection, Segment[]) {
  let first = c.tx.in_flight() == 0;
  if !first && c.tx.holes.len() == 0 {
    return (c, out);
  }
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  let (r, syn) = if state == SynReceived { rx.syn_ack(tx.una, options) } else { (rx, syn_of(SYN, tx.una, rx, options)) };
  (Connection { state: state, end: end, options: options, rx: r, tx: if first { tx.sent(1, now) } else { tx.syn_sent(now) }, close_at: close_at, replies: replies }, out.append(syn))
}

// The window of a SYN has no scale.
function syn_of(flags: i32, seq: u32, r: Receiver, o: Options): Segment {
  Segment { ...bare(flags, seq, r.nxt, o.buffer.min(65535)), mss: o.mss, scale: r.scale, sacks: true }
}

// The SYN-ACK has the options that the peer has too. Its window is the one
// that the peer knows then.
function (own r: Receiver) syn_ack(seq: u32, o: Options): (Receiver, Segment) {
  let told = r.told();
  let syn = syn_of(SYN | ACK, seq, told, o);
  let scale = if told.scale == 0 && o.buffer > 65535 { -1 } else { told.scale };
  let answer = Segment { ...syn, scale: scale, sacks: told.sack };
  (Receiver { ...told, edge: told.nxt + told.buffer.min(65535) as u32 }, answer)
}

// The SYN must go again.
function (own t: Sender) syn_lost(): Sender {
  let end = t.nxt;
  Sender { ...t, holes: [hole(t.una, end, true)], top: end }
}

function (own t: Sender) syn_sent(now: i64): Sender {
  Sender { ...t, holes: [], top: t.una, timed_at: -1 }.armed(now)
}

// Whether a segment with data or a FIN can go.
function (t: Sender) has_work(): bool {
  t.again || t.fin_next() || t.next_hole(0) >= 0 || t.next_size(t.pipe()) > 0
}

// Sends the lost parts, then the new data and the FIN.
function (own t: Sender) send_data(own out: Segment[], ack: u32, window: i32, now: i64): (Sender, Segment[]) {
  let (s, list, pipe) = t.send_holes(out, ack, window, now);
  let n = s.next_size(pipe);
  let fresh = n > 0;
  while n > 0 {
    let at = gap(s.nxt, s.base);
    s = s.sent(n, now);
    pipe += n;
    let more = s.next_size(pipe);
    list = list.append(s.piece(at, n, ack, window, more == 0));
    n = more;
  }
  if fresh || s.probe_at == NEVER {
    s = s.watched(now);
  }
  if s.fin_next() {
    let fin = bare(FIN | ACK, s.nxt, ack, window);
    return (s.sent(1, now), list.append(fin));
  }
  // The window is closed, and nothing in flight opens it again.
  let blocked = s.queue.len() > gap(s.nxt, s.base) && s.in_flight() == 0;
  (if blocked { s.armed(now) } else { s }, list)
}

// Sends the lost parts for which the congestion window has room. The result
// has the bytes that are in the network then.
function (own t: Sender) send_holes(own out: Segment[], ack: u32, window: i32, now: i64): (Sender, Segment[], i32) {
  let pipe = t.pipe();
  let s = t;
  let i = s.next_hole(0);
  while i >= 0 && (s.again || pipe + s.mss <= s.cwnd) {
    let h = s.holes[i];
    let at = gap(h.next, s.base);
    let n = gap(h.to, h.next).min(s.mss).min(s.queue.len() - at);
    out = out.append(if n > 0 { s.piece(at, n, ack, window, true) } else { bare(FIN | ACK, h.next, ack, window) });
    s = s.resent_part(i, n.max(1), now);
    pipe += n.max(1);
    i = s.next_hole(i);
  }
  (s, out, pipe)
}

// The segment with the `n` bytes at `at` of the queue. The last segment of a
// burst has PSH, because a peer acknowledges such a segment with no delay.
function (t: Sender) piece(at: i32, n: i32, ack: u32, window: i32, last: bool): Segment {
  let start = t.queue.head + at;
  let flags = if last { ACK | PSH } else { ACK };
  Segment { seq: t.base + at as u32, ack: ack, flags: flags, window: window, mss: 0, scale: -1, sacks: false, sack: [], data: t.queue.bytes, start: start, end: start + n }
}
```

### `the application side`

`read` gives each byte that arrived. `waiting` is the number of these bytes. A caller that does not read holds the peer back, because the window closes.

`write` queues bytes, and `queued` is the number of bytes that the peer did not acknowledge yet. The queue has no limit of its own. `close` queues a FIN behind the data. `abort` ends the connection at once, and it gives the reset for the peer.

`due` is the time at which `transmit` has work. It is the time of `NEVER` when only a segment or the application can give work.

`finished` is true after the peer closed its side, so no more data comes.

```fern
<<the application side>>=
pub function (own c: Connection) read(): (Connection, u8[]) {
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  let Receiver { nxt, edge, scale, mss, buffer, got, ahead, sack, latest, acks, ack_at } = rx;
  let Queue { bytes, head } = got;
  let r = Receiver { nxt: nxt, edge: edge, scale: scale, mss: mss, buffer: buffer, got: queue(), ahead: ahead, sack: sack, latest: latest, acks: acks, ack_at: ack_at };
  (Connection { state: state, end: end, options: options, rx: r, tx: tx, close_at: close_at, replies: replies }, if head == 0 { bytes } else { bytes.slice(head, bytes.len()) })
}

pub function (c: Connection) waiting(): i32 {
  c.rx.got.len()
}

pub function (own c: Connection) write(data: [u8]): Connection {
  if c.state == Closed || c.tx.fin {
    return c;
  }
  let Connection { state, end, options, rx, tx, close_at, replies } = c;
  Connection { state: state, end: end, options: options, rx: rx, tx: Sender { ...tx, queue: tx.queue.add(data) }, close_at: close_at, replies: replies }
}

pub function (c: Connection) queued(): i32 {
  c.tx.queue.len()
}

pub function (own c: Connection) close(): Connection {
  Connection { ...c, tx: Sender { ...c.tx, fin: true } }
}

pub function (own c: Connection) abort(): (Connection, Option[Segment]) {
  let silent = c.state == Closed || c.state == SynSent || c.state == TimeWait;
  let r = bare(RST | ACK, c.tx.nxt, c.rx.nxt, 0);
  (if c.state == Closed { c } else { c.closed(Aborted) }, if silent { None } else { Some(r) })
}

pub function (c: Connection) due(): i64 {
  if c.replies.len() > 0 {
    return 0;
  }
  c.close_at.min(c.tx.timer).min(c.tx.probe_at).min(if c.rx.acks > 0 { 0 } else { c.rx.ack_at })
}

pub function (c: Connection) finished(): bool {
  match c.state {
    CloseWait | LastAck | Closing | TimeWait | Closed => true,
    _ => false,
  }
}
```

### `pub function reset`

The reset for a segment that reaches no connection: it takes the acknowledgement number of a segment that has one, and acknowledges the segment otherwise. A reset itself gets no reply.

```fern
<<pub function reset>>=
pub function reset(s: Segment): Option[Segment] {
  if s.has(RST) {
    return None;
  }
  Some(if s.has(ACK) { bare(RST, s.ack, 0, 0) } else { bare(RST | ACK, 0, s.seq + s.length() as u32, 0) })
}
```
