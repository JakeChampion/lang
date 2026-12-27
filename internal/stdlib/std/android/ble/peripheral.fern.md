# The Bluetooth LE peripheral role on Android

This module makes the phone a Bluetooth LE device that other devices find and use, for a NativeActivity app of `std/android`. `std/android/ble` has the central role.

## Model

`open` gives the `Server` of the phone: its GATT server. `add` gives the server a service with its characteristics. `advertise` tells the devices near the phone that the services are there. A device that connects is a central, and its address comes in a `Joined` event.

A central reads and writes the characteristics. Each read and each write comes as a request with an `id`. The app answers a request with `respond`. `notify` sends a new value of a characteristic to one central.

The server keeps no value. The app keeps the value of each characteristic, and it keeps which central wants the notifications of which characteristic. A central asks for notifications with a write to the descriptor `2902` of the characteristic. `add` gives that descriptor to each characteristic that notifies or indicates. That write comes as a `WriteRequest` with the UUID of the descriptor.

Android calls two @jni classes of this module on binder threads: `dev.fern.android.BleServer` extends `android.bluetooth.BluetoothGattServerCallback`, and `dev.fern.android.BleAdvert` extends `android.bluetooth.le.AdvertiseCallback`. Each callback reads what Android gives it and sends it to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event, and `event` decodes it. The callback thread waits until the loop takes the message, so the events of one central keep their order.

The module calls Java only through `std/android/ble/peripheral/bindings`, which `jnibind` writes from `bindings.spec`.

A UUID is text in the long form, such as `0000180d-0000-1000-8000-00805f9b34fb`. A `status` is the GATT status of Android, and 0 is success.

## Advertisements

An advertisement has 31 bytes. The flags take 3 bytes, and one long UUID takes 18 bytes. `advertise` puts the UUIDs of the services in the advertisement. It puts the name of the phone in the scan response, which a scanner asks for. When the data is too large, an `AdvertiseFailed` event with the code 1 follows.

## Permissions

From API level 31 an advertisement needs `BLUETOOTH_ADVERTISE`, and each other function needs `BLUETOOTH_CONNECT`. `permissions` gives the names for the API level of the device, and `android.request_permissions` asks the user for them. The `fern.toml` of the app declares them:

```toml
permissions = ["BLUETOOTH_ADVERTISE", "BLUETOOTH_CONNECT", "BLUETOOTH:maxSdkVersion=30", "BLUETOOTH_ADMIN:maxSdkVersion=30"]
```

## Contracts

The app gives each `Posted` event to `event`, which frees the memory of the message. Call each function on the loop thread, except the callbacks, which Android calls. Call `shut` before Destroy. After `shut`, Android sends no more events.

Android adds one service at a time. Do not call `add` again before the `Added` event of the last service comes. Android sends one notification at a time to a central. Do not call `notify` again for that central before its `Sent` event comes.

Answer each `ReadRequest`. Answer each `WriteRequest` that has `respond`. A central that gets no answer ends the connection after 30 seconds.

Two characteristics of one service can have the same UUID. This module then uses the first one.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<codec>>

<<server>>

<<services>>

<<advertiser>>

<<answers>>

<<callbacks>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module makes the phone a Bluetooth LE peripheral: a GATT server
// that advertises.
import "std/android";
import "std/android/ble/peripheral/bindings";
import "std/hex";
import "std/jni";
import "std/number_parse";
```

### `events`

```fern
<<events>>=
// A characteristic of a service of the phone: its UUID, its `PROPERTY_`
// bits and its `PERMISSION_` bits.
pub struct Part { uuid: string, properties: i32, permissions: i32 }

// A service of the phone: its UUID and its characteristics.
pub struct Service { uuid: string, parts: Part[] }

// What a central asks for: its address, the number of the request for
// `respond`, the offset into the value, and the characteristic. For a
// request on a descriptor, `descriptor` is the UUID of the descriptor. For
// a request on the characteristic, it is "".
pub struct Request { address: string, id: i32, offset: i32, service: string, characteristic: string, descriptor: string }

// `Advertising` tells that the advertisement started, and
// `AdvertiseFailed` has the error code of one that did not start. `Added`
// has the UUID of a service and the status of `add`. `Joined` and `Left`
// have the address of a central, and `Left` has the status.
//
// `ReadRequest` asks for a value. `WriteRequest` gives the bytes that a
// central writes. Its first boolean is true when the central waits for
// an answer. Its second boolean is true when the bytes are a part of a
// long write: keep them, and write them when `Execute` comes with true.
// `Execute` has the address, the number of the request and that boolean.
//
// `Sent` has the address of a central and the status of a notification.
// `Mtu` has the address and the new MTU.
pub enum Event {
  Advertising,
  AdvertiseFailed(i32),
  Added(string, i32),
  Joined(string),
  Left(string, i32),
  ReadRequest(Request),
  WriteRequest(Request, u8[], boolean, boolean),
  Execute(string, i32, boolean),
  Sent(string, i32),
  Mtu(string, i32),
}

// A central can read the characteristic.
pub const PROPERTY_READ: i32 = 2;

// A central can write the characteristic with no response.
pub const PROPERTY_WRITE_NO_RESPONSE: i32 = 4;

// A central can write the characteristic.
pub const PROPERTY_WRITE: i32 = 8;

// The characteristic sends notifications.
pub const PROPERTY_NOTIFY: i32 = 16;

// The characteristic sends indications.
pub const PROPERTY_INDICATE: i32 = 32;

// Android permits a read of the characteristic.
pub const PERMISSION_READ: i32 = 1;

// Android permits a write of the characteristic.
pub const PERMISSION_WRITE: i32 = 16;

// The status of an operation that succeeded.
pub const SUCCESS: i32 = 0;

// The status for a read that the characteristic does not permit.
pub const READ_NOT_PERMITTED: i32 = 2;

// The status for a write that the characteristic does not permit.
pub const WRITE_NOT_PERMITTED: i32 = 3;

// The status for a request that the app does not do.
pub const REQUEST_NOT_SUPPORTED: i32 = 6;

// The status for an offset that is larger than the value.
pub const INVALID_OFFSET: i32 = 7;

// The status for a value that is too long or too short.
pub const INVALID_LENGTH: i32 = 13;

// The UUID of the Client Characteristic Configuration descriptor. A
// central writes 01 00 to it for notifications, 02 00 for indications,
// and 00 00 for none.
pub const CCCD: string = "00002902-0000-1000-8000-00805f9b34fb";

const ADVERTISING: i32 = 88;

const ADVERTISE_FAILED: i32 = 89;

const ADDED: i32 = 90;

const JOINED: i32 = 91;

const LEFT: i32 = 92;

const READ_REQUEST: i32 = 93;

const WRITE_REQUEST: i32 = 94;

const EXECUTE: i32 = 95;

const SENT: i32 = 96;

const MTU: i32 = 97;

// The peripheral event in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  match (e) {
    android.Posted(kind, arg) => {
      if (kind < ADVERTISING || kind > MTU) {
        return None;
      }
      return decode(kind, android.taken_text(arg));
    },
    _ => {
      return None;
    }
  }
}
```

### `codec`

A callback thread sends an event to the loop as a kind and a text. A tab separates the fields of the text.

```fern
<<codec>>=
function request_text(r: Request): string {
  return r.address + "\t" + r.id.to_string() + "\t" + r.offset.to_string() + "\t" + r.service + "\t" + r.characteristic + "\t" + r.descriptor;
}

function flag(on: boolean): string {
  return if (on) { "1" } else { "0" };
}

// The kind and the text of the message that carries `ev` to the loop. It
// has one arm for each event.
// fern-lint: allow cyclomatic-complexity
pub function encode(ev: Event): (i32, string) {
  match (ev) {
    Advertising => {
      return (ADVERTISING, "");
    },
    AdvertiseFailed(code) => {
      return (ADVERTISE_FAILED, code.to_string());
    },
    Added(service, status) => {
      return (ADDED, service + "\t" + status.to_string());
    },
    Joined(address) => {
      return (JOINED, address);
    },
    Left(address, status) => {
      return (LEFT, address + "\t" + status.to_string());
    },
    ReadRequest(r) => {
      return (READ_REQUEST, request_text(r));
    },
    WriteRequest(r, value, respond, prepared) => {
      return (WRITE_REQUEST, request_text(r) + "\t" + hex.encode(value) + "\t" + flag(respond) + "\t" + flag(prepared));
    },
    Execute(address, id, commit) => {
      return (EXECUTE, address + "\t" + id.to_string() + "\t" + flag(commit));
    },
    Sent(address, status) => {
      return (SENT, address + "\t" + status.to_string());
    },
    Mtu(address, mtu) => {
      return (MTU, address + "\t" + mtu.to_string());
    }
  }
}

// The number in `s`, or None when `s` is not a number.
function number(s: string): Option[i32] {
  let Ok(n) = s.parse[i32]() else {
    return None;
  };
  return Some(n);
}

function bytes_of(s: string): Option[u8[]] {
  let Ok(b) = hex.decode(s) else {
    return None;
  };
  return Some(b);
}

function flag_of(s: string): Option[boolean] {
  if (s == "1") {
    return Some(true);
  }
  if (s == "0") {
    return Some(false);
  }
  return None;
}

function request_of(f: string[]): Option[Request] {
  return Some(Request { address: f[0], id: number(f[1])?, offset: number(f[2])?, service: f[3], characteristic: f[4], descriptor: f[5] });
}

// An event with the address of a central and one number.
function central_event(kind: i32, f: string[]): Option[Event] {
  let n = number(f[1])?;
  if (kind == LEFT) {
    return Some(Left(f[0], n));
  }
  if (kind == SENT) {
    return Some(Sent(f[0], n));
  }
  return Some(Mtu(f[0], n));
}

// An event of a request of a central.
function request_event(kind: i32, f: string[]): Option[Event] {
  if (kind == EXECUTE) {
    return Some(Execute(f[0], number(f[1])?, flag_of(f[2])?));
  }
  let r = request_of(f)?;
  if (kind == READ_REQUEST) {
    return Some(ReadRequest(r));
  }
  return Some(WriteRequest(r, bytes_of(f[6])?, flag_of(f[7])?, flag_of(f[8])?));
}

// The number of fields in the text of each kind, from ADVERTISING to MTU.
const FIELDS: i32[] = [1, 1, 2, 1, 2, 6, 9, 3, 2, 2];

// The event of the message with `kind` and `text`, or None when the text
// is not what `encode` writes for that kind.
pub function decode(kind: i32, text: string): Option[Event] {
  if (kind < ADVERTISING || kind > MTU) {
    return None;
  }
  let f: string[] = text.split("\t");
  if (f.len() != FIELDS[kind - ADVERTISING]) {
    return None;
  }
  if (kind == ADVERTISING) {
    return if (text.len() == 0) { Some(Advertising) } else { None };
  }
  if (kind == ADVERTISE_FAILED) {
    return Some(AdvertiseFailed(number(f[0])?));
  }
  if (kind == ADDED) {
    return Some(Added(f[0], number(f[1])?));
  }
  if (kind == JOINED) {
    return Some(Joined(f[0]));
  }
  if (kind >= READ_REQUEST && kind <= EXECUTE) {
    return request_event(kind, f);
  }
  return central_event(kind, f);
}

// Sends `ev` to the live loop. With no loop, the event is lost.
function send(e: jni.Env, ev: Event): void {
  let (kind, text) = encode(ev);
  let sent = android.tell_text(e, kind, text);
}
```

### `server`

```fern
<<server>>=
// The global references of the Bluetooth adapter, of the GATT server and
// of the two callback objects.
pub struct Server { adapter: jni.Global, gatt: jni.Global, on_gatt: jni.Global, on_advert: jni.Global }

// The runtime permissions that this module needs on a device of API level
// `sdk`.
pub function permissions(sdk: i32): string[] {
  if (sdk >= 31) {
    return ["android.permission.BLUETOOTH_ADVERTISE", "android.permission.BLUETOOTH_CONNECT"];
  }
  return [];
}

function adapter_of(s: Server): bindings.BluetoothAdapter {
  return bindings.BluetoothAdapter { ref: s.adapter.ref };
}

function gatt_of(s: Server): bindings.BluetoothGattServer {
  return bindings.BluetoothGattServer { ref: s.gatt.ref };
}

function advert_callback(s: Server): bindings.AdvertiseCallback {
  return bindings.AdvertiseCallback { ref: s.on_advert.ref };
}

// A new object of the class `name` of this module. The class has a public
// constructor with no arguments. Load it through the class loader of the
// app, because the loop runs on a native thread.
function new_object(e: jni.Env, c: bindings.Classes, activity: bindings.Context, name: string): Result[jni.Object, jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, name)?;
  return c.class.new_instance(e, class);
}

// A global reference to each of `refs`, or None with none of them kept
// when the VM refuses one.
function globals(e: jni.Env, refs: usize[]): Option[jni.Global[]] {
  let kept: jni.Global[] = [];
  for ref in refs {
    let g = jni.new_global_ref(e, ref);
    if (g.is_null()) {
      jni.exception_clear(e);
      for k in kept {
        jni.delete_global_ref(e, k);
      }
      return None;
    }
    kept = kept.append(g);
  }
  return Some(kept);
}

function opened(e: jni.Env, c: bindings.Classes, activity: bindings.Context): Result[Option[Server], jni.JavaError] {
  let service = c.context.get_system_service(e, activity, "bluetooth")?;
  if (service.is_null()) {
    return Ok(None);
  }
  let manager = bindings.BluetoothManager { ref: service.ref };
  let adapter = c.bluetooth_manager.get_adapter(e, manager)?;
  if (adapter.is_null()) {
    return Ok(None);
  }
  let on_gatt = new_object(e, c, activity, "dev.fern.android.BleServer")?;
  let on_advert = new_object(e, c, activity, "dev.fern.android.BleAdvert")?;
  let gatt = c.bluetooth_manager.open_gatt_server(e, manager, activity, bindings.BluetoothGattServerCallback { ref: on_gatt.ref })?;
  if (gatt.is_null()) {
    return Ok(None);
  }
  let Some(kept) = globals(e, [adapter.ref, gatt.ref, on_gatt.ref, on_advert.ref]) else {
    c.bluetooth_gatt_server.close(e, gatt)?;
    return Ok(None);
  };
  return Ok(Some(Server { adapter: kept[0], gatt: kept[1], on_gatt: kept[2], on_advert: kept[3] }));
}

// The GATT server of the phone. It is None when the phone has no
// Bluetooth, when Bluetooth is off, and without the permission. Call it
// on the loop thread.
pub function open(ctx: usize): Option[Server] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(s) = opened(e, c, bindings.Context { ref: android.activity_object(ctx) }) else {
    return None;
  };
  return s;
}

// Runs `run` with the classes of this module in a frame of local
// references. It is false when `run` fails.
function operation(ctx: usize, run: (jni.Env, bindings.Classes) => Result[boolean, jni.JavaError]): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = run(e, c) else {
    return false;
  };
  return accepted;
}

// Stops the advertisement, closes the server and lets it go. Each central
// loses its connection.
pub function shut(ctx: usize, s: Server): void {
  stop_advertising(ctx, s);
  let closed = operation(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => {
    c.bluetooth_gatt_server.close(e, gatt_of(s))?;
    return Ok(true);
  });
  let e = android.env(ctx);
  jni.delete_global_ref(e, s.on_advert);
  jni.delete_global_ref(e, s.on_gatt);
  jni.delete_global_ref(e, s.gatt);
  jni.delete_global_ref(e, s.adapter);
}
```

### `services`

```fern
<<services>>=
// The type of a service that is not a part of a different service.
const PRIMARY: i32 = 0;

// A new characteristic for `p`. One that notifies or indicates gets the
// descriptor that a central writes to ask for its values.
function made(e: jni.Env, c: bindings.Classes, p: Part): Result[bindings.BluetoothGattCharacteristic, jni.JavaError] {
  let ch = c.bluetooth_gatt_characteristic.new(e, c.uuid.from_string(e, p.uuid)?, p.properties, p.permissions)?;
  if ((p.properties & (PROPERTY_NOTIFY | PROPERTY_INDICATE)) != 0) {
    let descriptor = c.bluetooth_gatt_descriptor.new(e, c.uuid.from_string(e, CCCD)?, PERMISSION_READ | PERMISSION_WRITE)?;
    let added = c.bluetooth_gatt_characteristic.add_descriptor(e, ch, descriptor)?;
  }
  return Ok(ch);
}

// Gives the server the service `service`. An `Added` event follows. It is
// false when Android refuses the service, and when a UUID is not valid.
pub function add(ctx: usize, s: Server, service: Service): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 16 + 6 * service.parts.len())) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = added(e, c, s, service) else {
    return false;
  };
  return accepted;
}

function added(e: jni.Env, c: bindings.Classes, s: Server, service: Service): Result[boolean, jni.JavaError] {
  let made_service = c.bluetooth_gatt_service.new(e, c.uuid.from_string(e, service.uuid)?, PRIMARY)?;
  for p in service.parts {
    let done = c.bluetooth_gatt_service.add_characteristic(e, made_service, made(e, c, p)?)?;
  }
  return c.bluetooth_gatt_server.add_service(e, gatt_of(s), made_service);
}
```

### `advertiser`

```fern
<<advertiser>>=
// The advertisement uses the least power, and a scan finds the phone
// slowly.
pub const ADVERTISE_LOW_POWER: i32 = 0;

// The advertisement balances the power and the time to find the phone.
pub const ADVERTISE_BALANCED: i32 = 1;

// A scan finds the phone fast, and the advertisement uses the most power.
pub const ADVERTISE_LOW_LATENCY: i32 = 2;

// The four levels of the power of the radio, from the shortest range to
// the longest.
pub const POWER_ULTRA_LOW: i32 = 0;

pub const POWER_LOW: i32 = 1;

pub const POWER_MEDIUM: i32 = 2;

pub const POWER_HIGH: i32 = 3;

// An advertisement: the UUIDs of the services that it names, an
// `ADVERTISE_` mode and a `POWER_` level. With `name`, the scan response
// has the name of the phone. With `connectable`, a central can connect.
pub struct Advert { services: string[], mode: i32, power: i32, name: boolean, connectable: boolean }

function settings(e: jni.Env, c: bindings.Classes, a: Advert): Result[bindings.AdvertiseSettings, jni.JavaError] {
  let builder = c.advertise_settings_builder.new(e)?;
  let mode = c.advertise_settings_builder.set_advertise_mode(e, builder, a.mode)?;
  let power = c.advertise_settings_builder.set_tx_power_level(e, builder, a.power)?;
  let connectable = c.advertise_settings_builder.set_connectable(e, builder, a.connectable)?;
  // No time limit: the advertisement goes on until `stop_advertising`.
  let forever = c.advertise_settings_builder.set_timeout(e, builder, 0)?;
  return c.advertise_settings_builder.build(e, builder);
}

// The data of the advertisement: the UUID of each service.
function data(e: jni.Env, c: bindings.Classes, services: string[]): Result[bindings.AdvertiseData, jni.JavaError] {
  let builder = c.advertise_data_builder.new(e)?;
  let named = c.advertise_data_builder.set_include_device_name(e, builder, false)?;
  for uuid in services {
    let added = c.advertise_data_builder.add_service_uuid(e, builder, c.parcel_uuid.from_string(e, uuid)?)?;
  }
  return c.advertise_data_builder.build(e, builder);
}

// The scan response: the name of the phone when `name` is true.
function response(e: jni.Env, c: bindings.Classes, name: boolean): Result[bindings.AdvertiseData, jni.JavaError] {
  let builder = c.advertise_data_builder.new(e)?;
  let named = c.advertise_data_builder.set_include_device_name(e, builder, name)?;
  return c.advertise_data_builder.build(e, builder);
}

// Starts the advertisement `a`. An `Advertising` or an `AdvertiseFailed`
// event follows. It is false when Bluetooth is off, when the phone cannot
// advertise, without the permission, and when a UUID is not valid.
pub function advertise(ctx: usize, s: Server, a: Advert): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 24 + 2 * a.services.len())) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(started) = advertised(e, c, s, a) else {
    return false;
  };
  return started;
}

function advertised(e: jni.Env, c: bindings.Classes, s: Server, a: Advert): Result[boolean, jni.JavaError] {
  let advertiser = c.bluetooth_adapter.get_bluetooth_le_advertiser(e, adapter_of(s))?;
  if (advertiser.is_null()) {
    return Ok(false);
  }
  c.bluetooth_le_advertiser.start_advertising(e, advertiser, settings(e, c, a)?, data(e, c, a.services)?, response(e, c, a.name)?, advert_callback(s))?;
  return Ok(true);
}

// Stops the advertisement. It does nothing when the phone does not
// advertise. The centrals keep their connections.
pub function stop_advertising(ctx: usize, s: Server): void {
  let stopped = operation(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => {
    let advertiser = c.bluetooth_adapter.get_bluetooth_le_advertiser(e, adapter_of(s))?;
    if (advertiser.is_null()) {
      return Ok(false);
    }
    c.bluetooth_le_advertiser.stop_advertising(e, advertiser, advert_callback(s))?;
    return Ok(true);
  });
}
```

### `answers`

```fern
<<answers>>=
// A new Java byte[] with the bytes `value`.
function java_bytes(e: jni.Env, value: [u8]): Result[jni.Object, jni.JavaError] {
  let array = jni.new_byte_array(e, value.len());
  jni.check(e)?;
  jni.set_byte_array_region(e, array.ref, 0, value);
  jni.check(e)?;
  return Ok(jni.Object { ref: array.ref });
}

// Answers the request `id` of the central `address` with a status, and
// with the bytes `value` that start at `offset` of the value. For a read,
// `value` is what the central gets. For a write, give the offset and the
// bytes of the request. It is false when Android refuses the answer.
pub function respond(ctx: usize, s: Server, address: string, id: i32, status: i32, offset: i32, value: [u8]): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 16)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(sent) = responded(e, c, s, Request { address: address, id: id, offset: offset, service: "", characteristic: "", descriptor: "" }, status, value) else {
    return false;
  };
  return sent;
}

function responded(e: jni.Env, c: bindings.Classes, s: Server, r: Request, status: i32, value: [u8]): Result[boolean, jni.JavaError] {
  let device = c.bluetooth_adapter.get_remote_device(e, adapter_of(s), r.address)?;
  return c.bluetooth_gatt_server.send_response(e, gatt_of(s), device, r.id, status, r.offset, java_bytes(e, value)?);
}

// The characteristic `uuid` of the service `service` of the server, or an
// error when the server does not have it.
function characteristic(e: jni.Env, c: bindings.Classes, s: Server, service: string, uuid: string): Result[bindings.BluetoothGattCharacteristic, jni.JavaError] {
  let found = c.bluetooth_gatt_server.get_service(e, gatt_of(s), c.uuid.from_string(e, service)?)?;
  if (found.is_null()) {
    return Err(jni.absent("service " + service));
  }
  let ch = c.bluetooth_gatt_service.get_characteristic(e, found, c.uuid.from_string(e, uuid)?)?;
  if (ch.is_null()) {
    return Err(jni.absent("characteristic " + uuid));
  }
  return Ok(ch);
}

// Sends `value` to the central `address` as the new value of the
// characteristic `uuid` of the service `service`. With `confirm`, it is
// an indication, which the central confirms. A `Sent` event follows. It
// is false when Android refuses it, and when the server does not have the
// characteristic.
pub function notify(ctx: usize, s: Server, address: string, service: string, uuid: string, value: [u8], confirm: boolean): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 16)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(sent) = notified(e, c, s, Request { address: address, id: 0, offset: 0, service: service, characteristic: uuid, descriptor: "" }, value, confirm) else {
    return false;
  };
  return sent;
}

function notified(e: jni.Env, c: bindings.Classes, s: Server, r: Request, value: [u8], confirm: boolean): Result[boolean, jni.JavaError] {
  let ch = characteristic(e, c, s, r.service, r.characteristic)?;
  let device = c.bluetooth_adapter.get_remote_device(e, adapter_of(s), r.address)?;
  let set = c.bluetooth_gatt_characteristic.set_value(e, ch, java_bytes(e, value)?)?;
  return c.bluetooth_gatt_server.notify_characteristic_changed(e, gatt_of(s), device, ch, confirm);
}

// Ends the connection of the central `address`. A `Left` event follows.
pub function disconnect(ctx: usize, s: Server, address: string): void {
  let done = operation(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => {
    let device = c.bluetooth_adapter.get_remote_device(e, adapter_of(s), address)?;
    c.bluetooth_gatt_server.cancel_connection(e, gatt_of(s), device)?;
    return Ok(true);
  });
}
```

### `callbacks`

Android calls these methods on binder threads.

```fern
<<callbacks>>=
// The classes that a callback of the server reads.
struct Names { device: bindings.BluetoothDeviceClass, service: bindings.BluetoothGattServiceClass, characteristic: bindings.BluetoothGattCharacteristicClass, descriptor: bindings.BluetoothGattDescriptorClass, uuid: bindings.UUIDClass }

function names(e: jni.Env): Result[Names, jni.JavaError] {
  let device = bindings.bluetooth_device_class(e)?;
  let service = bindings.bluetooth_gatt_service_class(e)?;
  let characteristic = bindings.bluetooth_gatt_characteristic_class(e)?;
  let descriptor = bindings.bluetooth_gatt_descriptor_class(e)?;
  let uuid = bindings.uuid_class(e)?;
  return Ok(Names { device: device, service: service, characteristic: characteristic, descriptor: descriptor, uuid: uuid });
}

function (n: Names) release(e: jni.Env): void {
  n.uuid.release(e);
  n.descriptor.release(e);
  n.characteristic.release(e);
  n.service.release(e);
  n.device.release(e);
}

function address_of(e: jni.Env, n: Names, device: usize): Result[string, jni.JavaError] {
  return n.device.get_address(e, bindings.BluetoothDevice { ref: device });
}

// The request `id` of `device` on the characteristic `ch`, and on its
// descriptor when `descriptor` is not "".
function request(e: jni.Env, n: Names, device: usize, id: i32, offset: i32, ch: bindings.BluetoothGattCharacteristic, descriptor: string): Result[Request, jni.JavaError] {
  let address = address_of(e, n, device)?;
  let service = n.uuid.to_string(e, n.service.get_uuid(e, n.characteristic.get_service(e, ch)?)?)?;
  let own = n.uuid.to_string(e, n.characteristic.get_uuid(e, ch)?)?;
  return Ok(Request { address: address, id: id, offset: offset, service: service, characteristic: own, descriptor: descriptor });
}

// The request `id` of `device` on the descriptor `descriptor`.
function descriptor_request(e: jni.Env, n: Names, device: usize, id: i32, offset: i32, descriptor: usize): Result[Request, jni.JavaError] {
  let of = bindings.BluetoothGattDescriptor { ref: descriptor };
  let uuid = n.uuid.to_string(e, n.descriptor.get_uuid(e, of)?)?;
  return request(e, n, device, id, offset, n.descriptor.get_characteristic(e, of)?, uuid);
}

// The bytes of the Java byte[] `array`, or no bytes for null.
function bytes_from(e: jni.Env, array: usize): u8[] {
  if (array == 0 as usize) {
    return [];
  }
  return jni.byte_array_region(e, array, 0, jni.get_array_length(e, array));
}

// Runs `read` with the classes of a server callback in a frame of local
// references, and sends the event that it gives to the loop. An error of
// Java sends nothing.
function report(e: jni.Env, read: (Names) => Result[Event, jni.JavaError]): void {
  if (android.live_loop(e) == 0 as usize || !jni.push_local_frame(e, 32)) {
    return;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(n) = names(e) else {
    return;
  };
  defer n.release(e);
  if let Ok(ev) = read(n) {
    send(e, ev);
  }
}

// The state of `onConnectionStateChange` for a connected central.
const STATE_CONNECTED: i32 = 2;

@jni("dev.fern.android.BleServer extends android.bluetooth.BluetoothGattServerCallback", "void onConnectionStateChange(android.bluetooth.BluetoothDevice, int, int)")
pub function connection_changed(env: jni.Env, thiz: usize, device: usize, status: i32, state: i32): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let address = address_of(env, n, device)?;
    if (state == STATE_CONNECTED) {
      return Ok(Joined(address));
    }
    return Ok(Left(address, status));
  });
}

@jni("dev.fern.android.BleServer", "void onServiceAdded(int, android.bluetooth.BluetoothGattService)")
pub function service_added(env: jni.Env, thiz: usize, status: i32, service: usize): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Added(n.uuid.to_string(env, n.service.get_uuid(env, bindings.BluetoothGattService { ref: service })?)?, status)));
}

@jni("dev.fern.android.BleServer", "void onCharacteristicReadRequest(android.bluetooth.BluetoothDevice, int, int, android.bluetooth.BluetoothGattCharacteristic)")
pub function characteristic_read(env: jni.Env, thiz: usize, device: usize, id: i32, offset: i32, ch: usize): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(ReadRequest(request(env, n, device, id, offset, bindings.BluetoothGattCharacteristic { ref: ch }, "")?)));
}

@jni("dev.fern.android.BleServer", "void onCharacteristicWriteRequest(android.bluetooth.BluetoothDevice, int, android.bluetooth.BluetoothGattCharacteristic, boolean, boolean, int, byte[])")
pub function characteristic_write(env: jni.Env, thiz: usize, device: usize, id: i32, ch: usize, prepared: u8, respond: u8, offset: i32, value: usize): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let r = request(env, n, device, id, offset, bindings.BluetoothGattCharacteristic { ref: ch }, "")?;
    return Ok(WriteRequest(r, bytes_from(env, value), respond != 0u8, prepared != 0u8));
  });
}

@jni("dev.fern.android.BleServer", "void onDescriptorReadRequest(android.bluetooth.BluetoothDevice, int, int, android.bluetooth.BluetoothGattDescriptor)")
pub function descriptor_read(env: jni.Env, thiz: usize, device: usize, id: i32, offset: i32, descriptor: usize): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(ReadRequest(descriptor_request(env, n, device, id, offset, descriptor)?)));
}

@jni("dev.fern.android.BleServer", "void onDescriptorWriteRequest(android.bluetooth.BluetoothDevice, int, android.bluetooth.BluetoothGattDescriptor, boolean, boolean, int, byte[])")
pub function descriptor_write(env: jni.Env, thiz: usize, device: usize, id: i32, descriptor: usize, prepared: u8, respond: u8, offset: i32, value: usize): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let r = descriptor_request(env, n, device, id, offset, descriptor)?;
    return Ok(WriteRequest(r, bytes_from(env, value), respond != 0u8, prepared != 0u8));
  });
}

@jni("dev.fern.android.BleServer", "void onExecuteWrite(android.bluetooth.BluetoothDevice, int, boolean)")
pub function execute_write(env: jni.Env, thiz: usize, device: usize, id: i32, commit: u8): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Execute(address_of(env, n, device)?, id, commit != 0u8)));
}

@jni("dev.fern.android.BleServer", "void onNotificationSent(android.bluetooth.BluetoothDevice, int)")
pub function notification_sent(env: jni.Env, thiz: usize, device: usize, status: i32): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Sent(address_of(env, n, device)?, status)));
}

@jni("dev.fern.android.BleServer", "void onMtuChanged(android.bluetooth.BluetoothDevice, int)")
pub function mtu_changed(env: jni.Env, thiz: usize, device: usize, mtu: i32): void {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Mtu(address_of(env, n, device)?, mtu)));
}

@jni("dev.fern.android.BleAdvert extends android.bluetooth.le.AdvertiseCallback", "void onStartSuccess(android.bluetooth.le.AdvertiseSettings)")
pub function advertise_started(env: jni.Env, thiz: usize, settings: usize): void {
  send(env, Advertising);
}

@jni("dev.fern.android.BleAdvert", "void onStartFailure(int)")
pub function advertise_failed(env: jni.Env, thiz: usize, code: i32): void {
  send(env, AdvertiseFailed(code));
}
```
