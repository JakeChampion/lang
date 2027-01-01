# The configuration files of WireGuard

This module reads the files that a WireGuard server gives to a person, as `wg` and `wg-quick` read them. Such a file can also come from a QR code.

## Model

`parse` takes the text of a file and gives a `Config`. A file has one `[Interface]` section for this device and a `[Peer]` section for each peer. The names of the sections and the values can have large or small letters. A `#` starts a comment.

`Config.peers` gives the peers for `wireguard.device`. It asks the caller for the address of a host name, because the module reads no network.

## Contracts

- A name that the format does not have gives `UnknownName`, so an error of a person does not stay hidden.
- The commands of `wg-quick`, such as `PostUp`, go into `ignored`. This module never runs them.
- A network can have bits after its size. They become zero, as `wg` does it.
- An entry of `DNS` that is no address is a domain to search.
- A `ConfigError` has the number of the line. It never contains a key.

## Executable example

```fern test name=std-wireguard-config-example
import "std/wireguard/config";

function main(): i32 {
  let text = "[Interface]\nPrivateKey = AQYLEBUaHyQpLjM4PUJHTFFWW2Blam90eX6DiI2Sl5w=\nAddress = 10.0.0.2/32\n";
  let Ok(c) = config.parse(text) else {
    return 1;
  };
  if c.addresses[0].bits != 32 {
    return 2;
  }
  0
}
```

## Module assembly

```fern
<<*>>=
// The configuration files of WireGuard, as wg and wg-quick read them.

<<dependencies>>

<<errors>>

<<a file>>

<<sections and lines>>

<<values>>

<<the peers of a device>>
```

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/array";
import "std/base64";
import "std/i32";
import "std/i64";
import "std/net";
import "std/option";
import "std/result";
import "std/string";
import "std/wireguard";
```

### `errors`

```fern
<<errors>>=
// What is wrong, and the line that has it. Line 0 is the whole file.
@derive(cmp.Eq)
pub struct ConfigError { line: i32, problem: Problem }

@derive(cmp.Eq)
pub enum Problem { NoValue, OutOfSection, UnknownSection(string), UnknownName(string), BadKey(string), BadValue(string, string), NoKey(string), NoInterface }

impl error.Error for ConfigError {}

impl cmp.Display for ConfigError {}

pub function (e: ConfigError) message(): string {
  let what = match e.problem {
    NoValue => "the line has no `=`",
    OutOfSection => "the line is before the first section",
    UnknownSection(s) => f"[{s}] is not [Interface] or [Peer]",
    UnknownName(name) => f"{name} is not a name that this section has",
    BadKey(name) => f"{name} is not a key: 32 bytes as base64",
    BadValue(name, value) => f"{name} cannot be {value}",
    NoKey(name) => f"a section has no {name}",
    NoInterface => "the file has no [Interface] section",
  };
  if e.line == 0 { what } else { f"line {e.line}: {what}" }
}

pub function (e: ConfigError) to_string(): string {
  e.message()
}
```

### `a file`

```fern
<<a file>>=
// An address of the interface, with the size of its network.
pub struct Address { ip: net.IpAddr, bits: i32 }

pub function (a: Address) to_string(): string {
  f"{a.ip}/{a.bits}"
}

// A peer. `host` can be a name, and it is empty for a peer that connects to
// this device. An IPv6 address in it has no brackets. `keepalive` is in seconds.
@secret
pub struct Peer { key: u8[], shared: u8[], allowed: wireguard.Network[], host: string, port: i32, keepalive: i32 }

// A whole file. `mtu` and `port` are 0 when the file does not give them, and
// `ignored` has the names of wg-quick that this module does not use.
@secret
pub struct Config { key: u8[], addresses: Address[], dns: net.IpAddr[], search: string[], mtu: i32, port: i32, peers: Peer[], ignored: string[] }
```

### `sections and lines`

```fern
<<sections and lines>>=
enum Section { Outside, Interface, Other }

// The commands and the routes of wg-quick. They change the computer, and a
// program that reads a file does not run them.
const QUICK: string[] = ["table", "preup", "postup", "predown", "postdown", "saveconfig", "fwmark"];

// Reads a file.
pub function parse(text: string): Result[Config, ConfigError] {
  let c = Config { key: [], addresses: [], dns: [], search: [], mtu: 0, port: 0, peers: [], ignored: [] };
  let section = Outside;
  let found = false;
  let number = 0;
  for raw in text.split("\n") {
    number += 1;
    let line = match raw.index_of("#") {
      Some(at) => raw.take(at).trim(),
      None => raw.trim(),
    };
    if line.len() == 0 {
      continue;
    }
    if line.starts_with("[") {
      section = opened(line).map_err((p: Problem): ConfigError => ConfigError { line: number, problem: p })?;
      if let Interface = section {
        found = true;
      }
      if let Other = section {
        c = Config { ...c, peers: c.peers.append(Peer { key: [], shared: [], allowed: [], host: "", port: 0, keepalive: 0 }) };
      }
      continue;
    }
    c = c.with_line(section, line).map_err((p: Problem): ConfigError => ConfigError { line: number, problem: p })?;
  }
  finished(c, found)
}

function opened(line: string): Result[Section, Problem] {
  match line.to_ascii_lower() {
    "[interface]" => Ok(Interface),
    "[peer]" => Ok(Other),
    _ => Err(UnknownSection(line.drop(1).split("]")[0])),
  }
}

function finished(c: Config, found: bool): Result[Config, ConfigError] {
  if !found {
    return Err(ConfigError { line: 0, problem: NoInterface });
  }
  if c.key.len() == 0 {
    return Err(ConfigError { line: 0, problem: NoKey("PrivateKey") });
  }
  if c.peers.any((p: Peer): bool => p.key.len() == 0) {
    return Err(ConfigError { line: 0, problem: NoKey("PublicKey") });
  }
  Ok(c)
}

function (c: Config) with_line(section: Section, line: string): Result[Config, Problem] {
  let Some(at) = line.index_of("=") else {
    return Err(NoValue);
  };
  let (name, value) = (line.take(at).trim(), line.drop(at + 1).trim());
  match section {
    Outside => Err(OutOfSection),
    Interface => c.with_interface(name, value),
    Other => {
      let last = c.peers.len() - 1;
      let p = c.peers[last].with_value(name, value)?;
      Ok(Config { ...c, peers: c.peers.with(last, p) })
    },
  }
}

function (c: Config) with_interface(name: string, value: string): Result[Config, Problem] {
  match name.to_ascii_lower() {
    "privatekey" => Ok(Config { ...c, key: key(name, value)? }),
    "address" => Ok(Config { ...c, addresses: c.addresses.concat(each(name, value, address)?) }),
    "dns" => c.with_dns(value),
    "mtu" => Ok(Config { ...c, mtu: number(name, value, 576, 65440)? }),
    "listenport" => Ok(Config { ...c, port: number(name, value, 0, 65535)? }),
    _ => c.with_quick(name),
  }
}

function (c: Config) with_quick(name: string): Result[Config, Problem] {
  if QUICK.contains(name.to_ascii_lower()) {
    return Ok(Config { ...c, ignored: c.ignored.append(name) });
  }
  Err(UnknownName(name))
}

// An entry of DNS that is no address is a domain to search.
function (c: Config) with_dns(value: string): Result[Config, Problem] {
  let (dns, search) = (c.dns, c.search);
  for part in parts(value) {
    match net.ip_parse(part) {
      Ok(ip) => {
        dns = dns.append(ip);
      },
      Err(_) => {
        search = search.append(part);
      }
    }
  }
  Ok(Config { ...c, dns: dns, search: search })
}

function (p: Peer) with_endpoint(name: string, value: string): Result[Peer, Problem] {
  let (host, port) = endpoint(value).ok_or(BadValue(name, value))?;
  Ok(Peer { ...p, host: host, port: port })
}

function (p: Peer) with_value(name: string, value: string): Result[Peer, Problem] {
  match name.to_ascii_lower() {
    "publickey" => Ok(Peer { ...p, key: key(name, value)? }),
    "presharedkey" => Ok(Peer { ...p, shared: key(name, value)? }),
    "allowedips" => Ok(Peer { ...p, allowed: p.allowed.concat(each(name, value, network)?) }),
    "endpoint" => p.with_endpoint(name, value),
    "persistentkeepalive" => Ok(Peer { ...p, keepalive: seconds(name, value)? }),
    _ => Err(UnknownName(name)),
  }
}
```

### `values`

```fern
<<values>>=
function parts(value: string): string[] {
  value.split(",").map((s: string): string => s.trim()).filter((s: string): bool => s.len() > 0)
}

function each[T](name: string, value: string, read: (string) => Option[T]): Result[T[], Problem] {
  let out: T[] = [];
  for part in parts(value) {
    out = out.append(read(part).ok_or(BadValue(name, part))?);
  }
  Ok(out)
}

// A problem of a key does not have the key, because a program can log it.
function key(name: string, value: string): Result[u8[], Problem] {
  let Ok(bytes) = base64.decode(value) else {
    return Err(BadKey(name));
  };
  if bytes.len() == 32 { Ok(bytes) } else { Err(BadKey(name)) }
}

function number(name: string, value: string, least: i32, most: i32): Result[i32, Problem] {
  match value.parse[i32]() {
    Ok(n) => if n >= least && n <= most { Ok(n) } else { Err(BadValue(name, value)) },
    Err(_) => Err(BadValue(name, value)),
  }
}

// A time in seconds, or `off`.
function seconds(name: string, value: string): Result[i32, Problem] {
  if value.eq_ignore_ascii_case("off") { Ok(0) } else { number(name, value, 0, 65535) }
}

// An address with the size of its network. With no size it is one address.
function address(text: string): Option[Address] {
  let halves = text.split("/");
  let ip = net.ip_parse(halves[0]).ok()?;
  let most = 8 * ip.bytes().len();
  if halves.len() == 1 {
    return Some(Address { ip: ip, bits: most });
  }
  let bits = halves[1].parse[i32]().ok()?;
  if halves.len() > 2 || bits < 0 || bits > most { None } else { Some(Address { ip: ip, bits: bits }) }
}

// The network of an address. WireGuard takes `10.0.0.7/24` as `10.0.0.0/24`.
function network(text: string): Option[wireguard.Network] {
  let a = address(text)?;
  let bytes = a.ip.bytes();
  for i in 0..bytes.len() {
    let keep = (a.bits - 8 * i).max(0).min(8);
    bytes = bytes.with(i, bytes[i] & (0xff00 >> keep & 255) as u8);
  }
  Some(wireguard.Network { address: bytes, bits: a.bits })
}

// A host and a port: `name:port`, `192.0.2.1:port` or `[2001:db8::1]:port`.
function endpoint(text: string): Option[(string, i32)] {
  let at = text.last_index_of(":")?;
  let port = text.drop(at + 1).parse[i32]().ok()?;
  let host = text.take(at);
  let bare = if host.starts_with("[") && host.ends_with("]") { host.drop(1).take(host.len() - 2) } else { host };
  let split = bare.contains(":") != host.starts_with("[");
  if port < 1 || port > 65535 || bare.len() == 0 || split { None } else { Some((bare, port)) }
}
```

### `the peers of a device`

```fern
<<the peers of a device>>=
// The peers for `wireguard.device`, whose addresses have the form that the
// batches of `std/net` use. `found` gives the address of a host name.
pub function (c: Config) peers(found: (string) => Option[net.IpAddr]): wireguard.Peer[] {
  c.peers.map((p: Peer): wireguard.Peer => {
    let ip = if p.host.len() == 0 { None } else { net.ip_parse(p.host).ok().or_else((): Option[net.IpAddr] => found(p.host)) };
    let at = match ip {
      Some(ip) => net.socket_addr(ip, p.port).packed(),
      None => [],
    };
    wireguard.Peer { key: p.key, shared: p.shared, allowed: p.allowed, endpoint: at, keepalive: 1000 * (p.keepalive as i64) }
  })
}
```
