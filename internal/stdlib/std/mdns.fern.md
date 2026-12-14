# Multicast DNS service discovery

This module finds and announces services on the local link with multicast DNS (RFC 6762) and DNS-based service discovery (RFC 6763).

## Model

A `Service` is one instance of a service type, such as the instance `Office` of the type `_remote._tcp`. It holds the host name, the port, the TXT strings and the addresses of the instance.

The module has two layers. The message layer builds and reads `dns.Message` values and opens no socket: `browse_query`, `announcement`, `goodbye`, `response_to`, `legacy_response` and `sightings`. The socket layer moves those messages through a UDP socket: `open`, `send`, `receive`, `announce`, `withdraw`, `answer_next`, `serve`, `collect` and `browse`.

A responder opens a socket with `open`, sends `announce`, and then calls `serve` or `answer_next`. Before it stops, it sends `withdraw`. A browser calls `browse`. A browser that stays on the link opens a socket with `open`, sends `browse_query`, and calls `collect`.

## Contracts

- A service type is written without the domain: `_remote._tcp`. The domain is always `local`.
- An instance name is one label of UTF-8 text. It can hold spaces and dots.
- The responder does not probe for a name that is in use (RFC 6762, section 8.1). The caller selects an instance name and a host name that are unique on the link.
- A query from the port of the group gets a response to the group.
- A query from a different port gets a unicast response to its sender (RFC 6762, section 6.7). In that response, no TTL is more than 10 seconds and no record has the cache-flush bit.
- The responder does not send a PTR record that the query holds with half of its TTL or more (RFC 6762, section 7.1).
- A `Sighting` with a `ttl` of 0 says that the instance stopped. A sighting whose message has no SRV record has an empty `host` and the port 0.
- `open` with an interface index that is not 0 joins the group on that interface and sends on that interface. A host that cannot select the interface for its datagrams refuses the socket.
- On Android, Wi-Fi drops multicast datagrams unless the app holds the lock of `receive_multicast` of `std/android/service`.
- WASI has no multicast group. The message layer works there, and the socket layer does not compile (E066).

## Executable example

```fern test name=std-mdns-example
import "std/dns";
import "std/mdns";
import "std/net";

function main(): i32 {
  let office = mdns.Service {
    instance: "Office", kind: "_remote._tcp", host: "office.local", port: 7000,
    txt: [], addrs: [net.ipv4(192, 168, 1, 20)],
  };
  let Some(reply) = mdns.response_to(office, mdns.browse_query("_remote._tcp")) else { return 1; };
  let Ok(wire) = dns.encode(reply) else { return 2; };
  let Ok(heard) = dns.decode_mdns(wire) else { return 3; };
  let seen = mdns.sightings(heard, "_remote._tcp");
  if (seen.len() != 1 || seen[0].service.instance != "Office" || seen[0].service.port != 7000) { return 4; }
  if (seen[0].service.addrs.len() != 1 || seen[0].ttl != mdns.TTL_OTHER) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<dependencies>>

<<errors>>

<<services and names>>

<<records>>

<<messages>>

<<responses>>

<<sightings>>

<<sockets>>

<<responder>>

<<browser>>
```

```fern
<<introduction>>=
// Multicast DNS and DNS-based service discovery (RFC 6762, RFC 6763).
```

```fern
<<dependencies>>=
import "std/dns";
import "std/net";
import "std/time";
import "std/async";
import "std/utf8";
import "core/error";
import "core/cmp";
```

## Errors

```fern
<<errors>>=
pub enum MdnsError {
  NetFailed(net.NetError),
  DnsFailed(dns.DnsError),
}

impl cmp.Display for MdnsError {}

impl error.Error for MdnsError {}

pub function (e: MdnsError) message(): string {
  match (e) {
    NetFailed(ne) => {
      return ne.message();
    },
    DnsFailed(de) => {
      return de.message();
    }
  }
}

pub function (e: MdnsError) to_string(): string {
  return e.message();
}
```

## Services and names

The TTL values are the values that RFC 6762, section 10, recommends: 120 seconds for a record that holds a host name, and 75 minutes for the other records.

```fern
<<services and names>>=
pub const PORT: i32 = 5353;

// The TTL of the SRV and address records, in seconds.
pub const TTL_HOST: i32 = 120;

// The TTL of the PTR and TXT records, in seconds.
pub const TTL_OTHER: i32 = 4500;

const LEGACY_TTL: i32 = 10;

const CLASS_ANY: i32 = 255;

// The name that lists the service types of the link (RFC 6763, section 9).
const TYPES_NAME: string = "_services._dns-sd._udp.local";

pub function group_v4(): net.SocketAddr {
  return net.socket_addr(net.ipv4(224, 0, 0, 251), PORT);
}

pub function group_v6(): net.SocketAddr {
  let b: u8[] = [255u8, 2u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 251u8];
  return net.socket_addr(net.ipv6(b).unwrap_or(net.ipv6_unspecified()), PORT);
}

pub struct Service {
  instance: string,
  kind: string,
  host: string,
  port: i32,
  txt: u8[][],
  addrs: net.IpAddr[],
}

// The name of a service type in the domain `local`: `_remote._tcp.local`.
pub function type_name(kind: string): string {
  return kind + ".local";
}

// The name of the instance. The instance is one label, so its dots and its
// spaces are escapes in the name.
pub function (s: Service) name(): string {
  let label: u8[] = [];
  return dns.name_from_labels([label.concat(s.instance.as_bytes())]) + "." + type_name(s.kind);
}

// The value of the TXT string `key=value`. The comparison of the key ignores
// ASCII case (RFC 6763, section 6.4). A string with no `=` has an empty value.
pub function txt_value(txt: u8[][], key: string): Option[u8[]] {
  for entry in txt {
    if (has_key(entry, key)) {
      return Some(entry.drop(min_len(entry.len(), key.len() + 1)));
    }
  }
  return None;
}

function min_len(a: i32, b: i32): i32 {
  if (a < b) {
    return a;
  }
  return b;
}

function has_key(entry: u8[], key: string): boolean {
  if (key.len() == 0 || entry.len() < key.len()) {
    return false;
  }
  if (entry.len() > key.len() && entry[key.len()] != 61u8) {
    return false;
  }
  let i = 0;
  while (i < key.len()) {
    if (lower(entry[i]) != lower(key[i])) {
      return false;
    }
    i += 1;
  }
  return true;
}

function lower(b: u8): u8 {
  if (b >= 65u8 && b <= 90u8) {
    return b + 32u8;
  }
  return b;
}
```

## Records

A record that only one host can hold has the cache-flush bit: SRV, TXT and the address records. The PTR records are shared, because each instance of a type has one.

```fern
<<records>>=
function unique_class(): i32 {
  return dns.CLASS_IN | dns.MDNS_CLASS_BIT;
}

function ptr_record(s: Service, ttl: i32): dns.Record {
  return dns.Record { name: type_name(s.kind), rtype: dns.TYPE_PTR, rclass: dns.CLASS_IN, ttl: ttl, data: PTR(s.name()) };
}

function type_record(s: Service, ttl: i32): dns.Record {
  return dns.Record { name: TYPES_NAME, rtype: dns.TYPE_PTR, rclass: dns.CLASS_IN, ttl: ttl, data: PTR(type_name(s.kind)) };
}

function srv_record(s: Service, ttl: i32): dns.Record {
  let srv = dns.Srv { priority: 0, weight: 0, port: s.port, target: s.host };
  return dns.Record { name: s.name(), rtype: dns.TYPE_SRV, rclass: unique_class(), ttl: ttl, data: SRV(srv) };
}

// A service with no TXT string has one empty string (RFC 6763, section 6.1).
function txt_record(s: Service, ttl: i32): dns.Record {
  let strings = s.txt;
  if (strings.len() == 0) {
    let empty: u8[] = [];
    strings = [empty];
  }
  return dns.Record { name: s.name(), rtype: dns.TYPE_TXT, rclass: unique_class(), ttl: ttl, data: TXT(strings) };
}

// The address records of the host with the type `rtype`, after `out`.
function address_records(out: dns.Record[], s: Service, rtype: i32, ttl: i32): dns.Record[] {
  let rs = out;
  for ip in s.addrs {
    if (rtype == dns.TYPE_A && ip.is_v4()) {
      rs = rs.append(dns.Record { name: s.host, rtype: rtype, rclass: unique_class(), ttl: ttl, data: A(ip) });
    } else if (rtype == dns.TYPE_AAAA && ip.is_v6()) {
      rs = rs.append(dns.Record { name: s.host, rtype: rtype, rclass: unique_class(), ttl: ttl, data: AAAA(ip) });
    }
  }
  return rs;
}

function is_in(rclass: i32): boolean {
  return dns.mdns_class(rclass) == dns.CLASS_IN;
}
```

## Messages

A multicast DNS message has the identifier 0. A query does not ask for recursion, and a response is authoritative.

```fern
<<messages>>=
function response(answers: dns.Record[], additional: dns.Record[]): dns.Message {
  return dns.Message {
    id: 0, response: true, opcode: 0, authoritative: true, truncated: false,
    recursion_desired: false, recursion_available: false, rcode: 0,
    questions: [], answers: answers, authority: [], additional: additional,
  };
}

// The query for each instance of the service type `kind`.
pub function browse_query(kind: string): dns.Message {
  let q = dns.Question { name: type_name(kind), qtype: dns.TYPE_PTR, qclass: dns.CLASS_IN };
  return dns.Message {
    id: 0, response: false, opcode: 0, authoritative: false, truncated: false,
    recursion_desired: false, recursion_available: false, rcode: 0,
    questions: [q], answers: [], authority: [], additional: [],
  };
}

function all_records(s: Service, host_ttl: i32, other_ttl: i32): dns.Message {
  let answers = [ptr_record(s, other_ttl), srv_record(s, host_ttl), txt_record(s, other_ttl)];
  answers = address_records(answers, s, dns.TYPE_A, host_ttl);
  return response(address_records(answers, s, dns.TYPE_AAAA, host_ttl), []);
}

// The response that tells the link about the service. It is not an answer to
// a query.
pub function announcement(s: Service): dns.Message {
  return all_records(s, TTL_HOST, TTL_OTHER);
}

// The response that tells the link that the service stopped: each record of
// the announcement, with the TTL 0.
pub function goodbye(s: Service): dns.Message {
  return all_records(s, 0, 0);
}
```

## Responses

`response_to` reads each question of a query and collects the record sets that the service has for it. A response to a PTR question also holds the SRV, TXT and address records as additional records (RFC 6763, section 12). A browser then does not have to ask again.

```fern
<<responses>>=
struct Wanted { ptr: boolean, types: boolean, srv: boolean, txt: boolean, a: boolean, aaaa: boolean }

function asks(q: dns.Question, name: string, rtype: i32): boolean {
  let class = dns.mdns_class(q.qclass);
  if (class != dns.CLASS_IN && class != CLASS_ANY) {
    return false;
  }
  return (q.qtype == rtype || q.qtype == dns.TYPE_ANY) && dns.names_equal(q.name, name);
}

function wanted_by(s: Service, q: dns.Message): Wanted {
  let w = Wanted { ptr: false, types: false, srv: false, txt: false, a: false, aaaa: false };
  let instance = s.name();
  for question in q.questions {
    w = Wanted {
      ptr: w.ptr || asks(question, type_name(s.kind), dns.TYPE_PTR),
      types: w.types || asks(question, TYPES_NAME, dns.TYPE_PTR),
      srv: w.srv || asks(question, instance, dns.TYPE_SRV),
      txt: w.txt || asks(question, instance, dns.TYPE_TXT),
      a: w.a || asks(question, s.host, dns.TYPE_A),
      aaaa: w.aaaa || asks(question, s.host, dns.TYPE_AAAA),
    };
  }
  return w;
}

// The query already holds the PTR record of the service, with half of its
// TTL or more.
function knows_ptr(s: Service, q: dns.Message): boolean {
  let instance = s.name();
  for r in q.answers {
    if (r.rtype != dns.TYPE_PTR || !is_in(r.rclass) || r.ttl < TTL_OTHER / 2 || !dns.names_equal(r.name, type_name(s.kind))) {
      continue;
    }
    match (r.data) {
      PTR(target) => {
        if (dns.names_equal(target, instance)) {
          return true;
        }
      },
      _ => {}
    }
  }
  return false;
}

// The response of the service to the query `q`, for the group. None when the
// message is not a query or the service has no record for its questions.
pub function response_to(s: Service, q: dns.Message): Option[dns.Message] {
  if (q.response || q.opcode != 0) {
    return None;
  }
  let w = wanted_by(s, q);
  let ptr = w.ptr && !knows_ptr(s, q);
  let answers: dns.Record[] = [];
  let additional: dns.Record[] = [];
  if (ptr) {
    answers = answers.append(ptr_record(s, TTL_OTHER));
  }
  if (w.types) {
    answers = answers.append(type_record(s, TTL_OTHER));
  }
  if (w.srv) {
    answers = answers.append(srv_record(s, TTL_HOST));
  } else if (ptr) {
    additional = additional.append(srv_record(s, TTL_HOST));
  }
  if (w.txt) {
    answers = answers.append(txt_record(s, TTL_OTHER));
  } else if (ptr) {
    additional = additional.append(txt_record(s, TTL_OTHER));
  }
  if (w.a) {
    answers = address_records(answers, s, dns.TYPE_A, TTL_HOST);
  } else if (ptr || w.srv) {
    additional = address_records(additional, s, dns.TYPE_A, TTL_HOST);
  }
  if (w.aaaa) {
    answers = address_records(answers, s, dns.TYPE_AAAA, TTL_HOST);
  } else if (ptr || w.srv) {
    additional = address_records(additional, s, dns.TYPE_AAAA, TTL_HOST);
  }
  if (answers.len() == 0) {
    return None;
  }
  return Some(response(answers, additional));
}

function legacy_records(rs: dns.Record[]): dns.Record[] {
  let out: dns.Record[] = [];
  for r in rs {
    let ttl = r.ttl;
    if (ttl > LEGACY_TTL) {
      ttl = LEGACY_TTL;
    }
    out = out.append(dns.Record { ...r, rclass: dns.mdns_class(r.rclass), ttl: ttl });
  }
  return out;
}

// The form of the response `r` for a querier that is not on the port of the
// group. Such a querier is a plain DNS resolver: the response repeats the
// identifier and the questions of the query `q`, no TTL is more than 10
// seconds, and no record has the cache-flush bit.
pub function legacy_response(q: dns.Message, r: dns.Message): dns.Message {
  let questions: dns.Question[] = [];
  for question in q.questions {
    questions = questions.append(dns.Question { ...question, qclass: dns.mdns_class(question.qclass) });
  }
  return dns.Message {
    ...r, id: q.id, questions: questions,
    answers: legacy_records(r.answers), additional: legacy_records(r.additional),
  };
}
```

## Sightings

A browser reads the PTR records of a response. For each PTR record, it collects the SRV and TXT records of the instance from the same message. It also collects the address records of the host.

```fern
<<sightings>>=
pub struct Sighting { service: Service, ttl: i32 }

// Each instance of the service type `kind` that the response `m` names.
pub function sightings(m: dns.Message, kind: string): Sighting[] {
  let out: Sighting[] = [];
  if (!m.response) {
    return out;
  }
  let records = m.answers.concat(m.additional);
  for r in records {
    if (r.rtype != dns.TYPE_PTR || !is_in(r.rclass) || !dns.names_equal(r.name, type_name(kind))) {
      continue;
    }
    match (r.data) {
      PTR(target) => {
        out = out.append(Sighting { service: described(records, kind, target), ttl: r.ttl });
      },
      _ => {}
    }
  }
  return out;
}

function instance_of(target: string): string {
  match (dns.name_labels(target)) {
    Ok(labels) => {
      if (labels.len() > 0) {
        return utf8.from_bytes_lossy(labels[0]);
      }
    },
    Err(_) => {}
  }
  return target;
}

function described(records: dns.Record[], kind: string, target: string): Service {
  let host = "";
  let port = 0;
  let txt: u8[][] = [];
  for r in records {
    if (!is_in(r.rclass) || !dns.names_equal(r.name, target)) {
      continue;
    }
    match (r.data) {
      SRV(srv) => {
        host = srv.target;
        port = srv.port;
      },
      TXT(strings) => {
        txt = strings;
      },
      _ => {}
    }
  }
  let addrs: net.IpAddr[] = [];
  for r in records {
    if (host.len() == 0 || !is_in(r.rclass) || !dns.names_equal(r.name, host)) {
      continue;
    }
    match (r.data) {
      A(ip) => {
        addrs = addrs.append(ip);
      },
      AAAA(ip) => {
        addrs = addrs.append(ip);
      },
      _ => {}
    }
  }
  return Service { instance: instance_of(target), kind: kind, host: host, port: port, txt: txt, addrs: addrs };
}
```

## Sockets

`open` binds the wildcard address at the port of the group, with `SO_REUSEPORT`. The responder of the system can hold the same port. The datagrams leave with the TTL 255 (RFC 6762, section 11).

A multicast DNS message is 9000 bytes or less with its IP and UDP headers (RFC 6762, section 17).

```fern
<<sockets>>=
const MAX_MESSAGE: i32 = 9000;

// Opens a socket that is a member of the group `group`, on the interface
// with the index `iface`. When `iface` is 0, the kernel selects the
// interface. The socket shares its port with the other responders of the
// computer (`net.udp_socket_shared`).
pub function open(group: net.SocketAddr, iface: i32): Result[Socket, net.NetError] {
  let any = net.ipv4_unspecified();
  if (group.ip.is_v6()) {
    any = net.ipv6_unspecified();
  }
  let sock = net.udp_socket_shared(net.socket_addr(any, group.port))?;
  match (configure(sock, group.ip, iface)) {
    Ok(_) => {
      return Ok(sock);
    },
    Err(e) => {
      let closed = net.close(sock);
      return Err(e);
    }
  }
}

function configure(sock: Socket, group: net.IpAddr, iface: i32): Result[void, net.NetError] {
  net.set_nonblocking(sock, true)?;
  net.join_group(sock, group, iface)?;
  net.set_multicast_ttl(sock, 255)?;
  net.set_multicast_loop(sock, true)?;
  if (iface != 0) {
    net.set_multicast_interface(sock, iface)?;
  }
  return Ok(());
}

pub function send(sock: Socket, m: dns.Message, to: net.SocketAddr): Result[void, MdnsError] {
  match (dns.encode(m)) {
    Ok(wire) => {
      match (net.send_to(sock, wire, to)) {
        Ok(_) => {
          return Ok(());
        },
        Err(e) => {
          return Err(NetFailed(e));
        }
      }
    },
    Err(e) => {
      return Err(DnsFailed(e));
    }
  }
}

pub struct Received { message: dns.Message, from: net.SocketAddr }

function now_ms(): i64 {
  return monotonic_ns() / 1000000i64;
}

function readable_before(sock: Socket, deadline_ms: i64): boolean {
  let set: i32[] = [sock.fd, 1];
  if let Woke(i) = async.wait_any(set, Some(time.instant_from_nanos(deadline_ms * 1000000i64))) {
    return true;
  }
  return false;
}

// Waits until `deadline_ms` on the monotonic clock for one message. A
// datagram that is not a DNS message is ignored.
function receive_before(sock: Socket, deadline_ms: i64): Result[Option[Received], MdnsError] {
  let buf: u8[] = __alloc_u8(MAX_MESSAGE);
  while (true) {
    match (net.recv_from(sock, buf)) {
      Ok(got) => {
        match (dns.decode_mdns(buf.take(got.0))) {
          Ok(m) => {
            return Ok(Some(Received { message: m, from: got.1 }));
          },
          Err(_) => {}
        }
      },
      Err(e) => {
        if (!e.eq(net.WouldBlock)) {
          return Err(NetFailed(e));
        }
        if (now_ms() >= deadline_ms || !readable_before(sock, deadline_ms)) {
          return Ok(None);
        }
      }
    }
  }
}

// Waits for one message, for `timeout` at most. None when no message came.
// The socket must not block: `open` gives such a socket.
pub function receive(sock: Socket, timeout: time.Duration): Result[Option[Received], MdnsError] {
  return receive_before(sock, now_ms() + timeout.as_millis());
}
```

## Responder

```fern
<<responder>>=
// Tells the group about the service. RFC 6762, section 8.3, asks for two
// announcements, one second apart.
pub function announce(sock: Socket, s: Service, group: net.SocketAddr): Result[void, MdnsError] {
  return send(sock, announcement(s), group);
}

// Tells the group that the service stopped.
pub function withdraw(sock: Socket, s: Service, group: net.SocketAddr): Result[void, MdnsError] {
  return send(sock, goodbye(s), group);
}

function answer_before(sock: Socket, s: Service, group: net.SocketAddr, deadline_ms: i64): Result[boolean, MdnsError] {
  while (true) {
    let Some(got) = receive_before(sock, deadline_ms)? else {
      return Ok(false);
    };
    match (response_to(s, got.message)) {
      Some(r) => {
        if (got.from.port != group.port) {
          send(sock, legacy_response(got.message, r), got.from)?;
        } else {
          send(sock, r, group)?;
        }
        return Ok(true);
      },
      None => {}
    }
  }
}

// Waits for the next query that the service answers, for `timeout` at most,
// and sends the response. False when no such query came.
pub function answer_next(sock: Socket, s: Service, group: net.SocketAddr, timeout: time.Duration): Result[boolean, MdnsError] {
  return answer_before(sock, s, group, now_ms() + timeout.as_millis());
}

// Answers the queries for the service until `timeout` ends. Gives the number
// of responses.
pub function serve(sock: Socket, s: Service, group: net.SocketAddr, timeout: time.Duration): Result[i32, MdnsError] {
  let deadline = now_ms() + timeout.as_millis();
  let sent = 0;
  while (answer_before(sock, s, group, deadline)?) {
    sent += 1;
  }
  return Ok(sent);
}
```

## Browser

`collect` keeps one sighting for each instance name: the last one that it received.

```fern
<<browser>>=
function noted(seen: Sighting[], next: Sighting): Sighting[] {
  let i = 0;
  while (i < seen.len()) {
    if (seen[i].service.instance == next.service.instance) {
      return seen.with(i, next);
    }
    i += 1;
  }
  return seen.append(next);
}

// Reads the responses that come before `timeout` ends, and gives each
// instance of the service type `kind` that they name.
pub function collect(sock: Socket, kind: string, timeout: time.Duration): Result[Sighting[], MdnsError] {
  let deadline = now_ms() + timeout.as_millis();
  let seen: Sighting[] = [];
  while (true) {
    let Some(got) = receive_before(sock, deadline)? else {
      return Ok(seen);
    };
    for s in sightings(got.message, kind) {
      seen = noted(seen, s);
    }
  }
}

// Asks the IPv4 group one time for the instances of the service type `kind`,
// and gives the instances that answer before `timeout` ends. The query leaves
// from a port of its own, so each responder answers this socket only.
pub function browse(kind: string, timeout: time.Duration): Result[Sighting[], MdnsError] {
  match (net.udp_socket(net.socket_addr(net.ipv4_unspecified(), 0))) {
    Ok(sock) => {
      let found = asked(sock, kind, timeout);
      let closed = net.close(sock);
      return found;
    },
    Err(e) => {
      return Err(NetFailed(e));
    }
  }
}

function asked(sock: Socket, kind: string, timeout: time.Duration): Result[Sighting[], MdnsError] {
  if let Err(e) = net.set_nonblocking(sock, true) {
    return Err(NetFailed(e));
  }
  send(sock, browse_query(kind), group_v4())?;
  return collect(sock, kind, timeout);
}
```
