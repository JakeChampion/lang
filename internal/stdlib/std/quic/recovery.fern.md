# QUIC loss and congestion state

This module detects packet loss and controls congestion under RFC 9002.

## Model

Recovery tracks sent packets, acknowledgments, round-trip time, and congestion state. Separate packet-number spaces retain their own protocol progress.

## Contracts

The caller supplies consistent time values. Loss deadlines and probe timeouts affect retransmission decisions. Acknowledged data and lost packets require different state updates.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum PacketSpace>>

<<4 pub function new(max_datagram: i32, server: bool): Recovery>>

<<6 pub function (r: Recovery) on_ack(space: PacketSpace, ack: frames.Ack, ack_delay: time.Duration, now: time.Instant, largest_sent:...>>

<<7 function __acked_of(sent: Sent[], ack: frames.Ack): Sent[]>>

<<8 function (r: Recovery) __on_lost(lost: Sent[], now: i64): Recovery>>

<<9 pub function (r: Recovery) pto(space: PacketSpace): time.Duration>>

<<10 struct Due>>

<<11 pub function (r: Recovery) on_timeout(now: time.Instant): Recovery>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module detects packet loss and controls congestion under RFC 9002.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
import "std/quic/frames";
import "std/array";
import "std/i64";
import "std/time";
```

### `3 pub enum PacketSpace`

```fern
<<3 pub enum PacketSpace>>=
// A packet number space (RFC 9000 section 12.3). The packets of 0-RTT and of
// 1-RTT data count in one space.
@derive(cmp.Eq)
pub enum PacketSpace { InitialSpace, HandshakeSpace, ApplicationSpace }

// The spaces in the order of the handshake, which is the order of index().
pub const PACKET_SPACES: PacketSpace[] = [InitialSpace, HandshakeSpace, ApplicationSpace];

// The place of the state of the space in an array of one entry for each space.
pub function (s: PacketSpace) index(): i32 {
  match s {
    InitialSpace => 0,
    HandshakeSpace => 1,
    ApplicationSpace => 2,
  }
}

pub function (s: PacketSpace) name(): string {
  match s {
    InitialSpace => "initial",
    HandshakeSpace => "handshake",
    ApplicationSpace => "application",
  }
}

pub const PACKET_THRESHOLD: i64 = 3;

pub const GRANULARITY: time.Duration = time.Duration { sec: 0, nsec: 1000000 };

pub const INITIAL_RTT: time.Duration = time.Duration { sec: 0, nsec: 333000000 };

pub const PERSISTENT_CONGESTION_THRESHOLD: i64 = 3;

pub enum Resend {
  CryptoRange(i64, i32),
  StreamRange(frames.StreamId, i64, i32, bool),
  Again(frames.Frame),
}

// ect is whether the packet left marked ECT(0).
pub struct Sent { pn: i64, at: time.Instant, size: i32, ack_eliciting: bool, in_flight: bool, ect: bool, resend: Resend[] }

// ce is the largest ECN-CE count the peer has reported for the space.
struct Space { sent: Sent[], largest_acked: Option[i64], loss_time: i64, last_ack_eliciting: i64, ce: i64 }

pub struct Recovery {
  spaces: Space[],
  latest_rtt: i64,
  smoothed_rtt: i64,
  rttvar: i64,
  min_rtt: i64,
  first_rtt_sample: Option[i64],
  pto_count: i32,
  max_ack_delay: i64,
  max_datagram: i64,
  bytes_in_flight: i64,
  cwnd: i64,
  ssthresh: i64,
  recovery_start: Option[i64],
  handshake_confirmed: bool,
  peer_validated: bool,
  // What the last on_ack or on_timeout found, until outcome_taken: the
  // packets newly acknowledged and those declared lost, the space to probe,
  // and whether the ACK was of a packet never sent.
  acked: Sent[],
  lost: Sent[],
  probe: Option[PacketSpace],
  refused: bool,
}
```

### `4 pub function new(max_datagram: i32, server: bool): Recovery`

```fern
<<4 pub function new(max_datagram: i32, server: bool): Recovery>>=
pub function new(max_datagram: i32, server: bool): Recovery {
  let empty = Space { sent: [], largest_acked: None, loss_time: 0 as i64, last_ack_eliciting: 0 as i64, ce: 0 as i64 };
  let md = max_datagram as i64;
  let window = 14720;
  if window < 2 * md {
    window = 2 * md;
  }
  if window > 10 * md {
    window = 10 * md;
  }
  Recovery { spaces: [empty, empty, empty], latest_rtt: 0 as i64, smoothed_rtt: INITIAL_RTT.as_nanos(), rttvar: INITIAL_RTT.as_nanos() / 2, min_rtt: 0 as i64, first_rtt_sample: None, pto_count: 0, max_ack_delay: 0 as i64, max_datagram: md, bytes_in_flight: 0 as i64, cwnd: window, ssthresh: frames.MAX_VARINT, recovery_start: None, handshake_confirmed: false, peer_validated: server, acked: [], lost: [], probe: None, refused: false }
}

pub function (r: Recovery) with_max_ack_delay(d: time.Duration): Recovery {
  Recovery { ...r, max_ack_delay: d.as_nanos() }
}

pub function (r: Recovery) confirmed(): Recovery {
  Recovery { ...r, handshake_confirmed: true, peer_validated: true }
}

pub function (r: Recovery) validated(): Recovery {
  Recovery { ...r, peer_validated: true }
}

pub function (r: Recovery) window(): i64 {
  let room = r.cwnd - r.bytes_in_flight;
  if room < 0 {
    return 0 as i64;
  }
  room
}

pub function (r: Recovery) in_flight(): bool {
  for s in r.spaces {
    for p in s.sent {
      if p.ack_eliciting {
        return true;
      }
    }
  }
  false
}

pub function (r: Recovery) on_sent(space: PacketSpace, p: Sent): Recovery {
  let s = r.spaces[space.index()];
  s = Space { ...s, sent: s.sent.append(p) };
  if p.ack_eliciting {
    s = Space { ...s, last_ack_eliciting: time.instant_nanos(p.at) };
  }
  let flight = r.bytes_in_flight;
  if p.in_flight {
    flight += p.size as i64;
  }
  Recovery { ...r, spaces: r.spaces.with(space.index(), s), bytes_in_flight: flight }
}
```

### `6 pub function (r: Recovery) on_ack(space: PacketSpace, ack: frames.Ack, ack_delay: time.Duration, now: time.Instant, largest_sent:...`

```fern
<<6 pub function (r: Recovery) on_ack(space: PacketSpace, ack: frames.Ack, ack_delay: time.Duration, now: time.Instant, largest_sent:...>>=
pub function (r: Recovery) on_ack(space: PacketSpace, ack: frames.Ack, ack_delay: time.Duration, now: time.Instant, largest_sent: i64): Recovery {
  r.__on_ack(space, ack, ack_delay.as_nanos(), time.instant_nanos(now), largest_sent)
}

function (r: Recovery) __on_ack(space: PacketSpace, ack: frames.Ack, ack_delay: i64, now: i64, largest_sent: i64): Recovery {
  let largest = ack.ranges[0].high;
  if largest > largest_sent {
    return Recovery { ...r, acked: [], lost: [], probe: None, refused: true };
  }
  let acked = __acked_of(r.spaces[space.index()].sent, ack);
  let cur = Recovery { ...r, spaces: r.spaces.with(space.index(), r.spaces[space.index()].__after_ack(ack, largest, acked.len() > 0)), acked: acked, lost: [], probe: None, refused: false };
  if acked.len() == 0 {
    return cur;
  }
  let newest = acked[acked.len() - 1];
  if newest.pn == largest && __any_eliciting(acked) {
    cur = cur.__rtt_sample(now, now - time.instant_nanos(newest.at), ack_delay, space);
  }
  cur = cur.__ecn_marks(space, ack, time.instant_nanos(newest.at), now);
  cur = cur.__on_acked(acked).__detect_lost(space, now);
  cur = cur.__on_lost(cur.lost, now);
  if !(space == InitialSpace && !cur.peer_validated) {
    cur = Recovery { ...cur, pto_count: 0 };
  }
  cur
}

// __ecn_marks reacts to a rise in the peer's ECN-CE count as to a loss of
// the newest packet the ACK acknowledges (RFC 9002 section B.7).
function (r: Recovery) __ecn_marks(space: PacketSpace, ack: frames.Ack, sent: i64, now: i64): Recovery {
  let Some(e) = ack.ecn else {
    return r;
  };
  let s = r.spaces[space.index()];
  if e.ce <= s.ce {
    return r;
  }
  Recovery { ...r, spaces: r.spaces.with(space.index(), Space { ...s, ce: e.ce }) }.__congestion_event(sent, now)
}

// __past says whether `pn` is above the largest acknowledged packet number.
function __past(pn: i64, largest_acked: Option[i64]): bool {
  let Some(largest) = largest_acked else {
    return true;
  };
  pn > largest
}

// largest_acked is the largest packet number the peer has acknowledged in
// the space.
pub function (r: Recovery) largest_acked(space: PacketSpace): Option[i64] {
  r.spaces[space.index()].largest_acked
}

pub function (r: Recovery) outcome_taken(): Recovery {
  Recovery { ...r, acked: [], lost: [], probe: None, refused: false }
}

function (s: Space) __after_ack(ack: frames.Ack, largest: i64, any: bool): Space {
  let top = s.largest_acked;
  if __past(largest, top) {
    top = Some(largest);
  }
  if !any {
    return Space { ...s, largest_acked: top };
  }
  Space { ...s, largest_acked: top, sent: __unacked(s.sent, ack) }
}
```

### `7 function __acked_of(sent: Sent[], ack: frames.Ack): Sent[]`

```fern
<<7 function __acked_of(sent: Sent[], ack: frames.Ack): Sent[]>>=
function __acked_of(sent: Sent[], ack: frames.Ack): Sent[] {
  if __covers_all(sent, ack) {
    return sent;
  }
  let acked: Sent[] = [];
  for p in sent {
    if __covers(ack, p.pn) {
      acked = acked.append(p);
    }
  }
  acked
}

function __unacked(sent: Sent[], ack: frames.Ack): Sent[] {
  if __covers_all(sent, ack) {
    return [];
  }
  let kept: Sent[] = [];
  for p in sent {
    if !__covers(ack, p.pn) {
      kept = kept.append(p);
    }
  }
  kept
}

function __covers_all(sent: Sent[], ack: frames.Ack): bool {
  for p in sent {
    if !__covers(ack, p.pn) {
      return false;
    }
  }
  true
}

function __covers(ack: frames.Ack, pn: i64): bool {
  for range in ack.ranges {
    if pn >= range.low && pn <= range.high {
      return true;
    }
  }
  false
}

function __any_eliciting(ps: Sent[]): bool {
  for p in ps {
    if p.ack_eliciting {
      return true;
    }
  }
  false
}

function (r: Recovery) __rtt_sample(now: i64, latest: i64, ack_delay: i64, space: PacketSpace): Recovery {
  if r.first_rtt_sample.is_none() {
    return Recovery { ...r, latest_rtt: latest, min_rtt: latest, smoothed_rtt: latest, rttvar: latest / 2, first_rtt_sample: Some(now) };
  }
  let min = r.min_rtt;
  if latest < min {
    min = latest;
  }
  let delay = 0;
  if space == ApplicationSpace && r.handshake_confirmed {
    delay = ack_delay;
    if delay > r.max_ack_delay {
      delay = r.max_ack_delay;
    }
  }
  let adjusted = latest;
  if latest >= min + delay {
    adjusted = latest - delay;
  }
  let diff = r.smoothed_rtt - adjusted;
  if diff < 0 {
    diff = -diff;
  }
  Recovery { ...r, latest_rtt: latest, min_rtt: min, rttvar: (3 * r.rttvar + diff) / 4, smoothed_rtt: (7 * r.smoothed_rtt + adjusted) / 8 }
}

function (r: Recovery) __on_acked(acked: Sent[]): Recovery {
  let flight = r.bytes_in_flight;
  let cwnd = r.cwnd;
  for p in acked {
    if !p.in_flight {
      continue;
    }
    flight -= p.size as i64;
    if r.__in_recovery(time.instant_nanos(p.at)) {
      continue;
    }
    if cwnd < r.ssthresh {
      cwnd += p.size as i64;
    } else {
      cwnd += r.max_datagram * (p.size as i64) / cwnd;
    }
  }
  Recovery { ...r, bytes_in_flight: flight, cwnd: cwnd }
}

function (r: Recovery) __loss_delay(): i64 {
  let rtt = r.latest_rtt;
  if r.smoothed_rtt > rtt {
    rtt = r.smoothed_rtt;
  }
  let d = rtt * 9 / 8;
  if d < GRANULARITY.as_nanos() {
    return GRANULARITY.as_nanos();
  }
  d
}

function (r: Recovery) __detect_lost(space: PacketSpace, now: i64): Recovery {
  let delay = r.__loss_delay();
  let lost = __lost_of(r.spaces[space.index()], now - delay);
  Recovery { ...r, spaces: r.spaces.with(space.index(), r.spaces[space.index()].__past_loss(now - delay, delay)), lost: lost }
}

function __lost_of(s: Space, lost_before: i64): Sent[] {
  let lost: Sent[] = [];
  for p in s.sent {
    if __is_lost(s, p, lost_before) {
      lost = lost.append(p);
    }
  }
  lost
}

function __is_lost(s: Space, p: Sent, lost_before: i64): bool {
  let Some(largest) = s.largest_acked else {
    return false;
  };
  p.pn <= largest && (time.instant_nanos(p.at) <= lost_before || largest >= p.pn + PACKET_THRESHOLD)
}

function (s: Space) __past_loss(lost_before: i64, delay: i64): Space {
  let kept: Sent[] = [];
  let loss_time = 0;
  for p in s.sent {
    if !__is_lost(s, p, lost_before) {
      kept = kept.append(p);
      let due = time.instant_nanos(p.at) + delay;
      if !__past(p.pn, s.largest_acked) && (loss_time == 0 || due < loss_time) {
        loss_time = due;
      }
    }
  }
  Space { ...s, sent: kept, loss_time: loss_time }
}
```

### `8 function (r: Recovery) __on_lost(lost: Sent[], now: i64): Recovery`

```fern
<<8 function (r: Recovery) __on_lost(lost: Sent[], now: i64): Recovery>>=
function (r: Recovery) __on_lost(lost: Sent[], now: i64): Recovery {
  if lost.len() == 0 {
    return r;
  }
  let flight = r.bytes_in_flight;
  let newest = 0;
  for p in lost {
    if p.in_flight {
      flight -= p.size as i64;
    }
    if time.instant_nanos(p.at) > newest {
      newest = time.instant_nanos(p.at);
    }
  }
  let cur = Recovery { ...r, bytes_in_flight: flight }.__congestion_event(newest, now);
  if cur.__persistent(lost) {
    cur = Recovery { ...cur, cwnd: 2 * cur.max_datagram, recovery_start: None };
  }
  cur
}

// __congestion_event halves the window, once per round trip: a packet sent
// before the current recovery period began starts no new one.
function (r: Recovery) __congestion_event(sent: i64, now: i64): Recovery {
  if r.__in_recovery(sent) {
    return r;
  }
  let half = r.cwnd / 2;
  if half < 2 * r.max_datagram {
    half = 2 * r.max_datagram;
  }
  Recovery { ...r, recovery_start: Some(now), ssthresh: half, cwnd: half }
}

// A packet sent at `at` is not after the start of the recovery period.
function (r: Recovery) __in_recovery(at: i64): bool {
  match r.recovery_start {
    Some(start) => at <= start,
    None => false,
  }
}

// Persistent congestion (RFC 9002 section 7.6): two lost packets are far
// apart in time, the two came after the first RTT sample, and each packet
// between them is lost too. `lost` is in the order of the packet numbers.
function (r: Recovery) __persistent(lost: Sent[]): bool {
  let Some(sampled) = r.first_rtt_sample else {
    return false;
  };
  let duration = (r.smoothed_rtt + __max(4 * r.rttvar, GRANULARITY.as_nanos()) + r.max_ack_delay) * PERSISTENT_CONGESTION_THRESHOLD;
  let first: Option[i64] = None;
  for i in 0..lost.len() {
    if i > 0 && lost[i].pn != lost[i - 1].pn + 1 {
      first = None;
    }
    let at = time.instant_nanos(lost[i].at);
    if !lost[i].ack_eliciting || at < sampled {
      continue;
    }
    let Some(start) = first else {
      first = Some(at);
      continue;
    };
    if at - start > duration {
      return true;
    }
  }
  false
}

function __max(a: i64, b: i64): i64 {
  if a > b {
    return a;
  }
  b
}
```

### `9 pub function (r: Recovery) pto(space: PacketSpace): time.Duration`

```fern
<<9 pub function (r: Recovery) pto(space: PacketSpace): time.Duration>>=
pub function (r: Recovery) pto(space: PacketSpace): time.Duration {
  time.duration_nanos(r.pto_ns(space))
}

// The connection's own nanosecond bookkeeping reads these two.
pub(package) function (r: Recovery) pto_ns(space: PacketSpace): i64 {
  let d = r.smoothed_rtt + __max(4 * r.rttvar, GRANULARITY.as_nanos());
  if space == ApplicationSpace {
    d += r.max_ack_delay;
  }
  d
}

pub(package) function (r: Recovery) timer_ns(): i64 {
  if let Some(loss) = r.__earliest_loss() {
    return loss.at;
  }
  if let Some(pto) = r.__pto_time() {
    return pto.at;
  }
  0
}

// When the loss or probe timer fires next, if one is armed.
pub function (r: Recovery) timer(): Option[time.Instant] {
  let at = r.timer_ns();
  if at == 0 {
    return None;
  }
  Some(time.instant_from_nanos(at))
}
```

### `10 struct Due`

```fern
<<10 struct Due>>=
// When a timer fires, and the space it is for.
struct Due { at: i64, space: PacketSpace }

function (r: Recovery) __earliest_loss(): Option[Due] {
  let due: Option[Due] = None;
  for space in PACKET_SPACES {
    let t = r.spaces[space.index()].loss_time;
    if t > 0 {
      due = __sooner(due, t, space);
    }
  }
  due
}

function (r: Recovery) __pto_time(): Option[Due] {
  let backoff = 1 as i64 << r.pto_count as i64;
  let due: Option[Due] = None;
  for space in PACKET_SPACES {
    let s = r.spaces[space.index()];
    if __eliciting_in(s) && !(space == ApplicationSpace && !r.handshake_confirmed) {
      due = __sooner(due, s.last_ack_eliciting + r.pto_ns(space) * backoff, space);
    }
  }
  due
}

function __sooner(due: Option[Due], at: i64, space: PacketSpace): Option[Due] {
  if let Some(d) = due {
    if d.at <= at {
      return due;
    }
  }
  Some(Due { at: at, space: space })
}

function __eliciting_in(s: Space): bool {
  for p in s.sent {
    if p.ack_eliciting {
      return true;
    }
  }
  false
}
```

### `11 pub function (r: Recovery) on_timeout(now: time.Instant): Recovery`

```fern
<<11 pub function (r: Recovery) on_timeout(now: time.Instant): Recovery>>=
pub function (r: Recovery) on_timeout(at: time.Instant): Recovery {
  let now = time.instant_nanos(at);
  let cur = r.outcome_taken();
  if let Some(loss) = r.__earliest_loss() {
    if loss.at <= now {
      cur = cur.__detect_lost(loss.space, now);
      return cur.__on_lost(cur.lost, now);
    }
  }
  if let Some(pto) = r.__pto_time() {
    if pto.at <= now {
      return Recovery { ...cur, pto_count: cur.pto_count + 1, probe: Some(pto.space) };
    }
  }
  cur
}

pub function (r: Recovery) unacked(space: PacketSpace): Sent[] {
  r.spaces[space.index()].sent
}

pub function (r: Recovery) discard(space: PacketSpace): Recovery {
  let s = r.spaces[space.index()];
  let flight = r.bytes_in_flight;
  for p in s.sent {
    if p.in_flight {
      flight -= p.size as i64;
    }
  }
  Recovery { ...r, spaces: r.spaces.with(space.index(), Space { ...s, sent: [], loss_time: 0 as i64, last_ack_eliciting: 0 as i64 }), bytes_in_flight: flight, pto_count: 0 }
}

pub function (r: Recovery) smoothed(): time.Duration {
  time.duration_nanos(r.smoothed_rtt)
}
```
