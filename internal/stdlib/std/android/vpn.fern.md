# Android VPN

This module gives an app of `std/android` the IP packets of the phone. It is a `VpnService` with no Java.

## Model

The person must allow the VPN one time. `prepare` shows the question of Android. The answer comes to `onActivityResult` of the activity. Give it to `answered`, and the loop then gets an `Answered` event.

The app declares a @jni class that extends `android.net.VpnService`, and `fern -apk` declares the service. Its callbacks call the functions of this module with the same names:

- `onStartCommand` calls `started`, and returns the number that `started` gives. The loop gets `Started` with the service.
- `onRevoke` calls `revoked`. The person chose a different VPN or stopped this one, and the loop gets `Revoked`.
- `onDestroy` calls `destroyed`. The loop gets `Ended`.

`start` starts the service. Android also starts it when the person made the VPN always on, and after Android stopped the process of the app. Thus the callback can be the first call into a new process. It starts a loop with no activity, and the service holds the loop until its `onDestroy`.

`establish` makes the network interface of a `Tunnel`, and gives a descriptor. `link` gives the packets of the descriptor. `take` gives one IP packet that an app of the phone sends, and `give` gives one IP packet to the phone.

`uptime_ms` is a clock for the protocol in the tunnel. It runs on while the phone sleeps, and the clock of `std/clock` does not. So a key that became too old during the sleep is not used after it.

## Contracts

- Call `prepare`, `start`, `establish`, `stop`, `release` and the questions on the loop thread. Call `started`, `revoked`, `destroyed` and `answered` in their callbacks.
- `link`, `take`, `give` and `uptime_ms` call no Java, so a worker process can use them. The packets then need no time of the loop that draws the window.
- The caller owns the descriptor of `establish`. The VPN ends when the descriptor closes. Close it after `Revoked` and after `Ended`, and call `stop` after `Revoked`.
- `establish` while the service already has an interface makes a new one, and the old descriptor then gives no more packets. No packet goes past the VPN in the change.
- A `Started` event can come more than one time. Each has its own reference to the service, which `release` deletes.
- The sockets of the app also go into its own VPN. Put the package of the app in `without` to prevent that, or call `protect` for each socket.
- Android refuses a tunnel with both `only` and `without`. An app that is not on the phone has no effect in them.
- An interface with no address of IPv4 blocks IPv4, and one with no address of IPv6 blocks IPv6.
- The service needs no permission and no foreground service.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the consent>>

<<the service>>

<<the tunnel>>

<<the packets>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives an app the IP packets of the phone.
import "std/android";
import "std/android/vpn/bindings";
import "std/binary";
import "std/errno";
import "std/jni";
import "std/log";
import "std/result";
```

### `events`

```fern
<<events>>=
const ANSWERED: i32 = 104;

const STARTED: i32 = 105;

const REVOKED: i32 = 106;

const ENDED: i32 = 107;

// The service of the app, with a global reference.
pub struct Service { held: jni.Global }

// The person allowed the VPN or refused it, Android started the service,
// the person took the VPN from the app, or the service ended.
pub enum Event {
  Answered(bool),
  Started(Service),
  Revoked,
  Ended,
}

// The event of this module in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == ANSWERED {
    return Some(Answered(arg != 0 as usize));
  }
  if kind == STARTED {
    return Some(Started(Service { held: unsafe { jni.global_from_raw(arg) } }));
  }
  if kind == REVOKED {
    return Some(Revoked);
  }
  if kind == ENDED { Some(Ended) } else { None }
}
```

### `the consent`

`VpnService.prepare` gives no intent when the app already has the consent of the person.

```fern
<<the consent>>=
// Runs `body` with the classes of this module, in a frame of `refs` local
// references. It gives None after an error of Java.
function within[T](e: jni.Env, refs: i32, body: (bindings.Classes) => Result[T, jni.JavaError]): Option[T] {
  if !jni.push_local_frame(e, refs) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  match body(c) {
    Ok(value) => {
      return Some(value);
    },
    Err(why) => {
      log.warn("vpn: " + why.message());
      return None;
    }
  }
}

// What `prepare` found: the app has the consent, Android asks the person,
// or Android cannot ask now.
pub enum Consent { Given, Asked, Missing }

// Asks the person to allow the VPN of the app, when they did not do it
// before. The answer comes to onActivityResult of the activity with the
// request code `request`. With no activity it asks nothing.
pub function prepare(ctx: android.App, request: i32): Consent {
  let e = android.env(ctx);
  let asks = !android.detached(ctx);
  within(e, 16, (c: bindings.Classes): Result[Consent, jni.JavaError] => {
    let activity = unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) };
    let intent = c.vpn_service.prepare(e, activity.as_context())?;
    if intent.is_null() {
      return Ok(Given);
    }
    if !asks {
      return Ok(Missing);
    }
    c.activity.start_activity_for_result(e, activity, intent, request)?;
    Ok(Asked)
  }).unwrap_or(Missing)
}

// Activity.RESULT_OK.
const DONE: i32 = -1;

// The result that onActivityResult got for the request of `prepare`.
pub function answered(e: jni.Env, result: i32): () {
  let sent = android.tell(e, ANSWERED, if result == DONE { 1 as usize } else { 0 as usize });
}
```

### `the service`

`onStartCommand` can come after the last activity went, or in a new process. So it holds the loop, or starts one. Android can call `onRevoke` on a thread of its own, and `tell` allows that.

```fern
<<the service>>=
// Service.START_STICKY: Android starts the service again after it stopped
// the process.
const STICKY: i32 = 1;

// The onStartCommand of the service. `thread_main` is the entry of the loop
// of the app, as `launch.start` takes it.
pub unsafe function started(e: jni.Env, service: jni.Object, thread_main: usize): i32 {
  android.start_alone(e, service, thread_main, android.HOLDER_VPN);
  let held = jni.new_global_ref(e, service);
  if !held.is_null() && !android.tell(e, STARTED, held.raw()) {
    jni.delete_global_ref(e, held);
  }
  STICKY
}

// The onRevoke of the service.
pub function revoked(e: jni.Env): () {
  let sent = android.tell(e, REVOKED, 0 as usize);
}

// The onDestroy of the service: it lets the loop go.
pub function destroyed(e: jni.Env): () {
  let sent = android.tell(e, ENDED, 0 as usize);
  android.hold_loop(e, android.HOLDER_VPN, false);
}

// Starts the service `class`, the Java name of the @jni class of the app.
// It is false when Android refuses, as it does for an app in the
// background.
pub function start(ctx: android.App, class: string): bool {
  let e = android.env(ctx);
  within(e, 16, (c: bindings.Classes): Result[bool, jni.JavaError] => {
    let context = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
    let loaded = c.class_loader.load_class(e, c.context.get_class_loader(e, context)?, class)?;
    let name = c.context.start_service(e, context, c.intent.new(e, context, loaded)?)?;
    Ok(!name.is_null())
  }).unwrap_or(false)
}

// Stops the service. Close the descriptor of `establish` first: Android
// keeps a service with an open interface.
pub function stop(ctx: android.App, s: Service): () {
  let e = android.env(ctx);
  let done = within(e, 8, (c: bindings.Classes): Result[(), jni.JavaError] => c.service.stop_self(e, unsafe { bindings.service_from_raw(s.held.raw()) }));
}

// Deletes the reference to the service. Do not use `s` after this call.
pub function release(ctx: android.App, s: Service): () {
  jni.delete_global_ref(android.env(ctx), s.held);
}

// Keeps the packets of the socket `fd` out of the VPN. It is false when
// Android refuses.
pub function protect(ctx: android.App, s: Service, fd: i32): bool {
  let e = android.env(ctx);
  within(e, 8, (c: bindings.Classes): Result[bool, jni.JavaError] => c.vpn_service.protect(e, unsafe { bindings.vpn_service_from_raw(s.held.raw()) }, fd)).unwrap_or(false)
}

// What the person chose in the settings of Android: the VPN is always on,
// and no packet can go past it. Both are false below API level 29, which
// does not tell it.
pub struct Setting { always: bool, lockdown: bool }

// The choice of the person for the service `s`.
pub function setting(ctx: android.App, s: Service): Setting {
  let e = android.env(ctx);
  let none = Setting { always: false, lockdown: false };
  within(e, 8, (c: bindings.Classes): Result[Setting, jni.JavaError] => {
    if !c.vpn_service.has_is_always_on() {
      return Ok(none);
    }
    let service = unsafe { bindings.vpn_service_from_raw(s.held.raw()) };
    Ok(Setting { always: c.vpn_service.is_always_on(e, service)?, lockdown: c.vpn_service.is_lockdown_enabled(e, service)? })
  }).unwrap_or(none)
}
```

### `the tunnel`

Each call of the builder gives a local reference to the builder again. `chained` deletes it, so that a long list of apps or of routes does not fill the frame.

The settings of Android have a button for the app that made the VPN. It opens the first activity of the app.

```fern
<<the tunnel>>=
// An address or a network: its text with no size, and its number of bits.
pub struct Network { address: string, bits: i32 }

// A network interface. `name` is the name of the VPN that Android shows.
// The packets for `routes` go into the interface, from each app of the
// phone. With `only`, they go into it from those packages only. With
// `without`, they go into it from each package but those. `dns` has the
// addresses of the name servers, and `search` the domains of short names.
// With `split`, each other packet takes its usual way. Without it, Android
// drops the packets of IPv4 or IPv6 when the interface has no address and
// no route of that family.
pub struct Tunnel { name: string, mtu: i32, addresses: Network[], routes: Network[], dns: string[], search: string[], only: string[], without: string[], split: bool }

// AF_INET and AF_INET6 of android.system.OsConstants.
const FAMILIES: i32[] = [2, 10];

// FLAG_IMMUTABLE and FLAG_UPDATE_CURRENT of PendingIntent.
const PENDING_FLAGS: i32 = 201326592;

// The number of the PendingIntent of the settings. std/android/tile uses
// the number below it.
const PENDING_SETTINGS: i32 = 257;

function chained(e: jni.Env, builder: Result[bindings.VpnService_Builder, jni.JavaError]): Result[(), jni.JavaError] {
  let gone = jni.delete_local_ref(e, builder?.local());
  Ok(())
}

// Adds the package `name` to the lists of the builder. An unknown package
// is an error of Java, which has no effect.
function listed(e: jni.Env, c: bindings.Classes, b: bindings.VpnService_Builder, name: string, only: bool): () {
  let to = c.vpn_service_builder;
  if let Err(_) = chained(e, if only { to.add_allowed_application(e, b, name) } else { to.add_disallowed_application(e, b, name) }) {
    log.info("vpn: no app with the package " + name);
  }
}

// The button of the settings opens the first activity of the app.
function with_settings(e: jni.Env, c: bindings.Classes, b: bindings.VpnService_Builder, context: bindings.Context): Result[(), jni.JavaError] {
  let launch = c.package_manager.get_launch_intent_for_package(e, c.context.get_package_manager(e, context)?, c.context.get_package_name(e, context)?)?;
  if launch.is_null() {
    return Ok(());
  }
  chained(e, c.vpn_service_builder.set_configure_intent(e, b, c.pending_intent.get_activity(e, context, PENDING_SETTINGS, launch, PENDING_FLAGS)?))
}

function built(e: jni.Env, c: bindings.Classes, s: Service, t: Tunnel): Result[Option[i32], jni.JavaError] {
  let service = unsafe { bindings.vpn_service_from_raw(s.held.raw()) };
  let to = c.vpn_service_builder;
  let b = to.new(e, service)?;
  chained(e, to.set_session(e, b, t.name))?;
  chained(e, to.set_mtu(e, b, t.mtu))?;
  for a in t.addresses {
    chained(e, to.add_address(e, b, a.address, a.bits))?;
  }
  for r in t.routes {
    chained(e, to.add_route(e, b, r.address, r.bits))?;
  }
  for server in t.dns {
    chained(e, to.add_dns_server(e, b, server))?;
  }
  for domain in t.search {
    chained(e, to.add_search_domain(e, b, domain))?;
  }
  if t.split {
    for family in FAMILIES {
      chained(e, to.allow_family(e, b, family))?;
    }
  }
  for name in t.only {
    listed(e, c, b, name, true);
  }
  for name in t.without {
    listed(e, c, b, name, false);
  }
  // From API level 29 a VPN is a metered network unless it says that it is
  // as the network below it.
  if to.has_set_metered() {
    chained(e, to.set_metered(e, b, false))?;
  }
  with_settings(e, c, b, service.as_context())?;
  let made = to.establish(e, b)?;
  if made.is_null() {
    return Ok(None);
  }
  Ok(Some(c.parcel_file_descriptor.detach_fd(e, made)?))
}

// Makes the interface of `t`, and gives its descriptor, which does not
// block. It is None when the app does not have the consent of the person,
// and when Android refuses a part of `t`.
pub function establish(ctx: android.App, s: Service, t: Tunnel): Option[i32] {
  let e = android.env(ctx);
  within(e, 48, (c: bindings.Classes): Result[Option[i32], jni.JavaError] => built(e, c, s, t)).unwrap_or(None)
}
```

### `the packets`

A read of the interface gives one packet with no copy. A write copies the packet to memory that C can read, eight bytes at a time.

```fern
<<the packets>>=
@import("libc.so", "write")
function c_write(fd: i32, buf: usize, n: usize): i64;

@import("libc.so", "clock_gettime")
function c_clock_gettime(clock: i32, time: usize): i32;

// CLOCK_BOOTTIME of Linux.
const BOOTTIME: i32 = 7;

// The milliseconds since the start of the phone, with the time in which it
// slept.
pub function uptime_ms(): i64 {
  unsafe {
    let at: usize = __alloc(16);
    let ms = if c_clock_gettime(BOOTTIME, at) == 0 { __load_i64(at) * 1000i64 + __load_i64(at + 8 as usize) / 1000000i64 } else { 0i64 };
    __free(at, 16);
    return ms;
  }
}

// The interface behind a descriptor of `establish`, and memory for one
// packet.
pub opaque struct Link { from: Reader, fd: i32, buf: usize, size: i32 }

// The packets of the descriptor `fd`, each of at most `mtu` bytes. None when
// `fd` is no open descriptor.
pub function link(fd: i32, mtu: i32): Option[Link] {
  let Ok(from) = reader_from_fd(fd) else {
    return None;
  };
  let size = (mtu + 7) / 8 * 8;
  Some(Link { from: from, fd: fd, buf: unsafe { __alloc(size) }, size: size })
}

// What a read of the interface gave. `Gone` tells that the interface ended.
pub enum Taken { Packet(u8[]), Nothing, Gone }

// The next packet of the phone. It does not wait.
pub function (l: Link) take(): Taken {
  match l.from.read_chunk_bytes(l.size) {
    Ok(p) => if p.len() == 0 { Gone } else { Packet(p) },
    Err(Interrupted()) => Nothing,
    Err(Other(_, _, number)) => if number == errno.EAGAIN { Nothing } else { Gone },
    Err(_) => Gone,
  }
}

// Gives the phone the IP packet `p`. It is false for a packet that is too
// long, and when the queue of the interface is full.
pub function (l: Link) give(p: [u8]): bool {
  let n = p.len();
  if n > l.size {
    return false;
  }
  unsafe {
    let words = n / 8;
    for k in 0..words {
      __store_i64(l.buf + (8 * k) as usize, binary.u64_le_at(p, 8 * k) as i64);
    }
    for k in 8 * words..n {
      __store_u8(l.buf + k as usize, p[k] as i32);
    }
    return c_write(l.fd, l.buf, n as usize) == n as i64;
  }
}

// Ends the interface, and frees the memory.
pub function (own l: Link) close(): () {
  let _ = l.from.close();
  unsafe {
    __free(l.buf, l.size);
  }
}
```
