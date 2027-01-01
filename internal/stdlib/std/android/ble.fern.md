# Bluetooth LE on Android

This module scans for Bluetooth LE devices and uses their GATT services, for a NativeActivity app of `std/android`.

## Model

The phone has the central role. `std/android/ble/peripheral` has the peripheral role. `open` gives the `Radio` of the phone. `scan` looks for devices that advertise, and each one comes as a `Found` event. `connect` gives a `Link` to one device. The operations of a link are `discover`, `read`, `write`, `subscribe` and `request_mtu`.

Android reports the result of each operation later, through a callback. This module has two @jni classes for the callbacks: `dev.fern.android.BleScan` extends `android.bluetooth.le.ScanCallback`, and `dev.fern.android.BleGatt` extends `android.bluetooth.BluetoothGattCallback`. Android calls them on binder threads.

Each callback reads what Android gives it and sends it to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event, and `event` decodes it. The callback thread waits until the loop takes the message, so the events of one device keep their order.

The module calls Java only through `std/android/ble/bindings`, which `jnibind` writes from `bindings.spec`.

Android does one GATT operation at a time on a link. An operation function gives true when Android accepts the operation. Do not start the next operation of a link before the event of the last one comes. A queue for each device is the task of the app.

A UUID is text in the long form, such as `0000180d-0000-1000-8000-00805f9b34fb`. A `status` is the GATT status of Android: 0 is success, and 133 is the common error that needs a new attempt.

## Permissions

From API level 31 a scan needs `BLUETOOTH_SCAN`, and each other function needs `BLUETOOTH_CONNECT`. Before that, a scan needs `ACCESS_FINE_LOCATION`. `permissions` gives the names for the API level of the device, and `android.request_permissions` asks the user for them. The `fern.toml` of the app declares them:

```toml
permissions = ["BLUETOOTH_SCAN:neverForLocation", "BLUETOOTH_CONNECT", "BLUETOOTH:maxSdkVersion=30", "BLUETOOTH_ADMIN:maxSdkVersion=30", "ACCESS_FINE_LOCATION:maxSdkVersion=30"]
```

## Contracts

The app gives each `Posted` event to `event`, which frees the memory of the message. Call each function on the loop thread, except the callbacks, which Android calls. Call `close` for each link and then `shut` before Destroy. After `close`, Android sends no more events for that link.

Two characteristics of one service can have the same UUID. This module then uses the first one.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<codec>>

<<radio>>

<<scan>>

<<link>>

<<operations>>

<<callbacks>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module scans for Bluetooth LE devices and uses their GATT services.
import "core/cmp";
import "std/android";
import "std/android/ble/bindings";
import "std/hex";
import "std/jni";
import "std/number_parse";
import "std/url";
```

### `events`

```fern
<<events>>=
// A device that a scan found: its MAC address, the name that it
// advertises, the signal strength in dBm, and the UUIDs of the services
// that it advertises.
pub struct Device { address: string, name: string, rssi: i32, services: string[] }

// A characteristic of a connected device: the address of the device, the
// UUID of the service and the UUID of the characteristic.
pub struct Target { address: string, service: string, characteristic: string }

// A characteristic of a service, with its `PROPERTY_` bits and the UUID
// of each of its descriptors.
pub struct Characteristic { service: string, uuid: string, properties: i32, descriptors: string[] }

// `Found` is one result of a scan, and `ScanFailed` has the error code of
// a scan that did not start. `Connected` and `Disconnected` have the
// address of the device, and `Disconnected` has the status. `Discovered`
// has the address, the status and each characteristic of the device.
// `Read`, `Written` and `Subscribed` have the status of the operation.
// `Changed` is a notification or an indication. `Mtu` has the address, the
// new MTU and the status.
pub enum Event {
  Found(Device),
  ScanFailed(i32),
  Connected(string),
  Disconnected(string, i32),
  Discovered(string, i32, Characteristic[]),
  Read(Target, i32, u8[]),
  Written(Target, i32),
  Changed(Target, u8[]),
  Subscribed(Target, i32),
  Mtu(string, i32, i32),
}

// The characteristic can be read.
pub const PROPERTY_READ: i32 = 2;

// The characteristic can be written with no response.
pub const PROPERTY_WRITE_NO_RESPONSE: i32 = 4;

// The characteristic can be written.
pub const PROPERTY_WRITE: i32 = 8;

// The characteristic sends notifications.
pub const PROPERTY_NOTIFY: i32 = 16;

// The characteristic sends indications.
pub const PROPERTY_INDICATE: i32 = 32;

// The status of an operation that succeeded.
pub const SUCCESS: i32 = 0;

// The status that Android gives for most failures of a link. A new attempt
// often succeeds.
pub const GATT_ERROR: i32 = 133;

const FOUND: i32 = 63;

const SCAN_FAILED: i32 = 64;

const CONNECTED: i32 = 65;

const DISCONNECTED: i32 = 66;

const DISCOVERED: i32 = 67;

const READ: i32 = 68;

const WRITTEN: i32 = 69;

const CHANGED: i32 = 70;

const SUBSCRIBED: i32 = 71;

const MTU: i32 = 72;

// The Bluetooth LE event in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  match e {
    android.Posted(kind, arg) => {
      if kind < FOUND || kind > MTU {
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

A callback thread sends an event to the loop as a kind and a text. A tab separates the fields of the text. The module encodes the name of a device, so its tabs and newlines survive.

```fern
<<codec>>=
function target_text(t: Target): string {
  t.address + "\t" + t.service + "\t" + t.characteristic
}

function discovered_text(address: string, status: i32, found: Characteristic[]): string {
  let out = address + "\t" + status.to_string();
  for c in found {
    out += "\n" + c.service + "\t" + c.uuid + "\t" + c.descriptors.join(",") + "\t" + c.properties.to_string();
  }
  out
}

// The kind and the text of the message that carries `ev` to the loop. It
// has one arm for each event.
// fern-lint: allow cyclomatic-complexity
pub function encode(ev: Event): (i32, string) {
  match ev {
    Found(d) => {
      return (FOUND, d.address + "\t" + d.rssi.to_string() + "\t" + url.encode(d.name) + "\t" + d.services.join(","));
    },
    ScanFailed(code) => {
      return (SCAN_FAILED, code.to_string());
    },
    Connected(address) => {
      return (CONNECTED, address);
    },
    Disconnected(address, status) => {
      return (DISCONNECTED, address + "\t" + status.to_string());
    },
    Discovered(address, status, found) => {
      return (DISCOVERED, discovered_text(address, status, found));
    },
    Read(t, status, value) => {
      return (READ, target_text(t) + "\t" + status.to_string() + "\t" + hex.encode(value));
    },
    Written(t, status) => {
      return (WRITTEN, target_text(t) + "\t" + status.to_string());
    },
    Changed(t, value) => {
      return (CHANGED, target_text(t) + "\t" + hex.encode(value));
    },
    Subscribed(t, status) => {
      return (SUBSCRIBED, target_text(t) + "\t" + status.to_string());
    },
    Mtu(address, mtu, status) => {
      return (MTU, address + "\t" + mtu.to_string() + "\t" + status.to_string());
    }
  }
}

// The number in `s`, or None when `s` is not a number.
function number(s: string): Option[i32] {
  let Ok(n) = s.parse[i32]() else {
    return None;
  };
  Some(n)
}

function bytes_of(s: string): Option[u8[]] {
  let Ok(b) = hex.decode(s) else {
    return None;
  };
  Some(b)
}

function target_of(f: string[]): Target {
  Target { address: f[0], service: f[1], characteristic: f[2] }
}

function uuids_of(s: string): string[] {
  if s.len() == 0 {
    return [];
  }
  s.split(",")
}

function found_of(f: string[]): Option[Event] {
  let rssi = number(f[1])?;
  Some(Found(Device { address: f[0], name: url.decode(f[2]), rssi: rssi, services: uuids_of(f[3]) }))
}

function discovered_of(text: string): Option[Event] {
  let lines: string[] = text.split("\n");
  let head: string[] = lines[0].split("\t");
  if head.len() != 2 {
    return None;
  }
  let status = number(head[1])?;
  let found: Characteristic[] = [];
  for k in 1..lines.len() {
    let f: string[] = lines[k].split("\t");
    if f.len() != 4 {
      return None;
    }
    found = found.append(Characteristic { service: f[0], uuid: f[1], properties: number(f[3])?, descriptors: uuids_of(f[2]) });
  }
  Some(Discovered(head[0], status, found))
}

// An event of a characteristic: the three fields of the target, then the
// status, the value, or both.
function target_event(kind: i32, f: string[]): Option[Event] {
  if kind == READ {
    return Some(Read(target_of(f), number(f[3])?, bytes_of(f[4])?));
  }
  if kind == CHANGED {
    return Some(Changed(target_of(f), bytes_of(f[3])?));
  }
  if kind == WRITTEN {
    return Some(Written(target_of(f), number(f[3])?));
  }
  Some(Subscribed(target_of(f), number(f[3])?))
}

// An event of a link: the address, then the numbers of the event.
function link_event(kind: i32, f: string[]): Option[Event] {
  if kind == CONNECTED {
    return Some(Connected(f[0]));
  }
  if kind == DISCONNECTED {
    return Some(Disconnected(f[0], number(f[1])?));
  }
  Some(Mtu(f[0], number(f[1])?, number(f[2])?))
}

// The number of fields in the text of each kind, from FOUND to MTU. The
// text of DISCOVERED has lines, and `discovered_of` counts their fields.
const FIELDS: i32[] = [4, 1, 1, 2, 0, 5, 4, 4, 4, 3];

// The event of the message with `kind` and `text`, or None when the text
// is not what `encode` writes for that kind.
pub function decode(kind: i32, text: string): Option[Event] {
  if kind < FOUND || kind > MTU {
    return None;
  }
  if kind == DISCOVERED {
    return discovered_of(text);
  }
  let f: string[] = text.split("\t");
  if f.len() != FIELDS[kind - FOUND] {
    return None;
  }
  if kind == FOUND {
    return found_of(f);
  }
  if kind == SCAN_FAILED {
    return Some(ScanFailed(number(f[0])?));
  }
  if kind >= READ && kind <= SUBSCRIBED {
    return target_event(kind, f);
  }
  link_event(kind, f)
}

// Sends `ev` to the live loop. With no loop, the event is lost.
function send(e: jni.Env, ev: Event): () {
  let (kind, text) = encode(ev);
  let sent = android.tell_text(e, kind, text);
}
```

### `radio`

```fern
<<radio>>=
// The global references of the Bluetooth adapter and of the two callback
// objects.
pub struct Radio { adapter: jni.Global, on_scan: jni.Global, on_gatt: jni.Global }

// The runtime permissions that this module needs on a device of API level
// `sdk`.
pub function permissions(sdk: i32): string[] {
  if sdk >= 31 {
    return ["android.permission.BLUETOOTH_SCAN", "android.permission.BLUETOOTH_CONNECT"];
  }
  ["android.permission.ACCESS_FINE_LOCATION"]
}

function adapter_of(r: Radio): bindings.BluetoothAdapter {
  unsafe { bindings.bluetooth_adapter_from_raw(r.adapter.raw()) }
}

function scan_callback(r: Radio): bindings.ScanCallback {
  unsafe { bindings.scan_callback_from_raw(r.on_scan.raw()) }
}

// A new object of the class `name` of this module. The class has a public
// constructor with no arguments. Load it through the class loader of the
// app, because the loop runs on a native thread.
function new_object(e: jni.Env, c: bindings.Classes, activity: bindings.Context, name: string): Result[jni.Object, jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, name)?;
  c.class.new_instance(e, class)
}

// A global reference to `ref`, or None when the VM refuses it.
function global(e: jni.Env, ref: jni.Object): Option[jni.Global] {
  let kept = jni.new_global_ref(e, ref);
  if kept.is_null() {
    jni.exception_clear(e);
    return None;
  }
  Some(kept)
}

// Global references to the three objects, or None with none of them kept.
function kept(e: jni.Env, adapter: jni.Object, on_scan: jni.Object, on_gatt: jni.Object): Option[Radio] {
  let Some(a) = global(e, adapter) else {
    return None;
  };
  let Some(s) = global(e, on_scan) else {
    jni.delete_global_ref(e, a);
    return None;
  };
  let Some(g) = global(e, on_gatt) else {
    jni.delete_global_ref(e, s);
    jni.delete_global_ref(e, a);
    return None;
  };
  Some(Radio { adapter: a, on_scan: s, on_gatt: g })
}

function opened(e: jni.Env, c: bindings.Classes, activity: bindings.Context): Result[Option[Radio], jni.JavaError] {
  let service = c.context.get_system_service(e, activity, "bluetooth")?;
  if service.is_null() {
    return Ok(None);
  }
  let adapter = c.bluetooth_manager.get_adapter(e, unsafe { bindings.bluetooth_manager_from_raw(service.raw()) })?;
  if adapter.is_null() {
    return Ok(None);
  }
  let on_scan = new_object(e, c, activity, "dev.fern.android.BleScan")?;
  let on_gatt = new_object(e, c, activity, "dev.fern.android.BleGatt")?;
  Ok(kept(e, adapter.object(), on_scan, on_gatt))
}

// The Bluetooth radio of the device, or None when the device has none.
// Call it on the loop thread.
pub function open(ctx: android.App): Option[Radio] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(r) = opened(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }) else {
    return None;
  };
  r
}

// True when Bluetooth is on. It is false without the permission.
pub function enabled(ctx: android.App, r: Radio): bool {
  let e = android.env(ctx);
  let Ok(c) = bindings.bluetooth_adapter_class(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(on) = c.is_enabled(e, adapter_of(r)) else {
    return false;
  };
  on
}

// Stops the scan and lets the radio go. Call `close` for each link first.
pub function shut(ctx: android.App, r: Radio): () {
  stop_scan(ctx, r);
  let e = android.env(ctx);
  jni.delete_global_ref(e, r.on_gatt);
  jni.delete_global_ref(e, r.on_scan);
  jni.delete_global_ref(e, r.adapter);
}
```

### `scan`

```fern
<<scan>>=
// How a scan works. `LowPower` uses the least power and finds a device
// slowly. `LowLatency` finds a device fast and uses the most power.
// `Balanced` is between the two.
@derive(cmp.Eq)
pub enum ScanMode { LowPower, Balanced, LowLatency }

// The SCAN_MODE_ value of `ScanSettings` for `m`.
function scan_code(m: ScanMode): i32 {
  match m {
    LowPower => 0,
    Balanced => 1,
    LowLatency => 2,
  }
}

// One filter for each UUID of `services`. A device passes when it
// advertises one of them.
function filters(e: jni.Env, c: bindings.Classes, services: string[]): Result[bindings.ArrayList, jni.JavaError] {
  let list = c.array_list.new(e)?;
  for uuid in services {
    let builder = c.scan_filter_builder.new(e)?;
    let id = c.parcel_uuid.from_string(e, uuid)?;
    let set = c.scan_filter_builder.set_service_uuid(e, builder, id)?;
    let filter = c.scan_filter_builder.build(e, builder)?;
    let added = c.array_list.add(e, list, filter.object())?;
  }
  Ok(list)
}

function started(e: jni.Env, c: bindings.Classes, r: Radio, services: string[], mode: ScanMode): Result[bool, jni.JavaError] {
  let scanner = c.bluetooth_adapter.get_bluetooth_le_scanner(e, adapter_of(r))?;
  if scanner.is_null() {
    return Ok(false);
  }
  let list = filters(e, c, services)?;
  let builder = c.scan_settings_builder.new(e)?;
  let set = c.scan_settings_builder.set_scan_mode(e, builder, scan_code(mode))?;
  let settings = c.scan_settings_builder.build(e, builder)?;
  c.bluetooth_le_scanner.start_scan(e, scanner, unsafe { bindings.list_from_raw(list.raw()) }, settings, scan_callback(r))?;
  Ok(true)
}

// Starts a scan for the devices that advertise one of the service UUIDs
// `services`, with the mode `mode`. An empty list finds each device, but
// Android stops such a scan when the screen goes off. `Found` events
// follow. It is false when Bluetooth is off, without the permission, or
// when a UUID is not valid.
pub function scan(ctx: android.App, r: Radio, services: string[], mode: ScanMode): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16 + 4 * services.len()) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(on) = started(e, c, r, services, mode) else {
    return false;
  };
  on
}

function stopped(e: jni.Env, c: bindings.Classes, r: Radio): Result[(), jni.JavaError] {
  let scanner = c.bluetooth_adapter.get_bluetooth_le_scanner(e, adapter_of(r))?;
  if scanner.is_null() {
    return Ok(());
  }
  c.bluetooth_le_scanner.stop_scan(e, scanner, scan_callback(r))
}

// Stops the scan. It does nothing when no scan runs.
pub function stop_scan(ctx: android.App, r: Radio): () {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 8) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return;
  };
  defer c.release(e);
  let done = stopped(e, c, r);
}
```

### `link`

```fern
<<link>>=
// A connection to one device: its address and the global reference of its
// BluetoothGatt.
pub struct Link { address: string, gatt: jni.Global }

// The transport of `connectGatt` for a Bluetooth LE device.
const TRANSPORT_LE: i32 = 2;

function gatt_of(l: Link): bindings.BluetoothGatt {
  unsafe { bindings.bluetooth_gatt_from_raw(l.gatt.raw()) }
}

function connected(e: jni.Env, c: bindings.Classes, activity: bindings.Context, r: Radio, address: string, auto: bool): Result[Option[Link], jni.JavaError] {
  let device = c.bluetooth_adapter.get_remote_device(e, adapter_of(r), address)?;
  let gatt = c.bluetooth_device.connect_gatt(e, device, activity, auto, unsafe { bindings.bluetooth_gatt_callback_from_raw(r.on_gatt.raw()) }, TRANSPORT_LE)?;
  if gatt.is_null() {
    return Ok(None);
  }
  let Some(ref) = global(e, gatt.object()) else {
    let closed = c.bluetooth_gatt.close(e, gatt);
    return Ok(None);
  };
  Ok(Some(Link { address: address, gatt: ref }))
}

// Starts a connection to the device with the MAC address `address`. A
// `Connected` or a `Disconnected` event follows. With `auto`, Android
// connects when the device comes in range, with no time limit. It is None
// when the address is not valid or without the permission.
pub function connect(ctx: android.App, r: Radio, address: string, auto: bool): Option[Link] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(l) = connected(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }, r, address, auto) else {
    return None;
  };
  l
}

// Ends the connection. A `Disconnected` event follows, and the link stays
// open for a new `reconnect`.
pub function disconnect(ctx: android.App, l: Link): () {
  let e = android.env(ctx);
  let Ok(c) = bindings.bluetooth_gatt_class(e) else {
    return;
  };
  defer c.release(e);
  let done = c.disconnect(e, gatt_of(l));
}

// Closes the link and lets its BluetoothGatt go. No event follows.
pub function close(ctx: android.App, l: Link): () {
  let e = android.env(ctx);
  defer jni.delete_global_ref(e, l.gatt);
  let Ok(c) = bindings.bluetooth_gatt_class(e) else {
    return;
  };
  defer c.release(e);
  let done = c.close(e, gatt_of(l));
}
```

### `operations`

```fern
<<operations>>=
// The UUID of the Client Characteristic Configuration descriptor.
const CCCD: string = "00002902-0000-1000-8000-00805f9b34fb";

// The write type of a write with no response, and of a write with one.
const WRITE_NO_RESPONSE: i32 = 1;

const WRITE_DEFAULT: i32 = 2;

// The characteristic `uuid` of the service `service` of the device, or an
// error when the device does not have it. The services are known after
// `Discovered`.
function characteristic(e: jni.Env, c: bindings.Classes, l: Link, service: string, uuid: string): Result[bindings.BluetoothGattCharacteristic, jni.JavaError] {
  let found = c.bluetooth_gatt.get_service(e, gatt_of(l), c.uuid.from_string(e, service)?)?;
  if found.is_null() {
    return Err(jni.absent("service " + service));
  }
  let ch = c.bluetooth_gatt_service.get_characteristic(e, found, c.uuid.from_string(e, uuid)?)?;
  if ch.is_null() {
    return Err(jni.absent("characteristic " + uuid));
  }
  Ok(ch)
}

// A new Java byte[] with the bytes `value`.
function java_bytes(e: jni.Env, value: [u8]): Result[jni.Object, jni.JavaError] {
  let array = jni.new_byte_array(e, value.len());
  jni.check(e)?;
  jni.set_byte_array_region(e, array.object(), 0, value);
  jni.check(e)?;
  Ok(array.object())
}

// Runs one operation of the link `l` with the classes of this module in a
// frame of local references. It is false when the operation fails.
function operation(ctx: android.App, run: (jni.Env, bindings.Classes) => Result[bool, jni.JavaError]): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = run(e, c) else {
    return false;
  };
  accepted
}

// Starts the discovery of the services of the device. A `Discovered` event
// follows.
pub function discover(ctx: android.App, l: Link): bool {
  let e = android.env(ctx);
  let Ok(c) = bindings.bluetooth_gatt_class(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = c.discover_services(e, gatt_of(l)) else {
    return false;
  };
  accepted
}

// Connects again a link that got a `Disconnected` event. A `Connected` or
// a `Disconnected` event follows.
pub function reconnect(ctx: android.App, l: Link): bool {
  let e = android.env(ctx);
  let Ok(c) = bindings.bluetooth_gatt_class(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = c.connect(e, gatt_of(l)) else {
    return false;
  };
  accepted
}

// Asks for an MTU of `mtu` bytes. An `Mtu` event follows.
pub function request_mtu(ctx: android.App, l: Link, mtu: i32): bool {
  let e = android.env(ctx);
  let Ok(c) = bindings.bluetooth_gatt_class(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = c.request_mtu(e, gatt_of(l), mtu) else {
    return false;
  };
  accepted
}

// Reads the characteristic `uuid` of the service `service`. A `Read` event
// follows.
pub function read(ctx: android.App, l: Link, service: string, uuid: string): bool {
  operation(ctx, (e: jni.Env, c: bindings.Classes): Result[bool, jni.JavaError] => {
    let ch = characteristic(e, c, l, service, uuid)?;
    c.bluetooth_gatt.read_characteristic(e, gatt_of(l), ch)
  })
}

function written(e: jni.Env, c: bindings.Classes, l: Link, t: Target, value: [u8], response: bool): Result[bool, jni.JavaError] {
  let ch = characteristic(e, c, l, t.service, t.characteristic)?;
  let set = c.bluetooth_gatt_characteristic.set_value(e, ch, java_bytes(e, value)?)?;
  c.bluetooth_gatt_characteristic.set_write_type(e, ch, if response { WRITE_DEFAULT } else { WRITE_NO_RESPONSE })?;
  c.bluetooth_gatt.write_characteristic(e, gatt_of(l), ch)
}

// Writes `value` to the characteristic `uuid` of the service `service`.
// With `response`, the device confirms the write. A `Written` event
// follows.
pub function write(ctx: android.App, l: Link, service: string, uuid: string, value: [u8], response: bool): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(accepted) = written(e, c, l, Target { address: l.address, service: service, characteristic: uuid }, value, response) else {
    return false;
  };
  accepted
}

// The value of the descriptor that turns the notifications or the
// indications of a characteristic with `properties` on or off.
function subscription(properties: i32, on: bool): u8[] {
  if !on {
    return [0u8, 0u8];
  }
  if (properties & PROPERTY_NOTIFY) != 0 {
    return [1u8, 0u8];
  }
  [2u8, 0u8]
}

// Turns the notifications of the characteristic `uuid` of the service
// `service` on or off. A characteristic that only indicates gets
// indications. A `Subscribed` event follows, and then a `Changed` event
// for each value that the device sends.
pub function subscribe(ctx: android.App, l: Link, service: string, uuid: string, on: bool): bool {
  operation(ctx, (e: jni.Env, c: bindings.Classes): Result[bool, jni.JavaError] => {
    let ch = characteristic(e, c, l, service, uuid)?;
    let descriptor = c.bluetooth_gatt_characteristic.get_descriptor(e, ch, c.uuid.from_string(e, CCCD)?)?;
    if descriptor.is_null() || !c.bluetooth_gatt.set_characteristic_notification(e, gatt_of(l), ch, on)? {
      return Ok(false);
    }
    let value = subscription(c.bluetooth_gatt_characteristic.get_properties(e, ch)?, on);
    let set = c.bluetooth_gatt_descriptor.set_value(e, descriptor, java_bytes(e, value)?)?;
    c.bluetooth_gatt.write_descriptor(e, gatt_of(l), descriptor)
  })
}
```

### `callbacks`

Android calls these methods on binder threads. From API level 33, Android gives the value of a characteristic as an argument, and the class binds those overloads too. On an older device, the value comes from the characteristic.

```fern
<<callbacks>>=
// The classes that a callback of a link reads.
struct Names { gatt: bindings.BluetoothGattClass, device: bindings.BluetoothDeviceClass, service: bindings.BluetoothGattServiceClass, characteristic: bindings.BluetoothGattCharacteristicClass, descriptor: bindings.BluetoothGattDescriptorClass, uuid: bindings.UUIDClass, list: bindings.ListClass }

function names(e: jni.Env): Result[Names, jni.JavaError] {
  let gatt = bindings.bluetooth_gatt_class(e)?;
  let device = bindings.bluetooth_device_class(e)?;
  let service = bindings.bluetooth_gatt_service_class(e)?;
  let characteristic = bindings.bluetooth_gatt_characteristic_class(e)?;
  let descriptor = bindings.bluetooth_gatt_descriptor_class(e)?;
  let uuid = bindings.uuid_class(e)?;
  let list = bindings.list_class(e)?;
  Ok(Names { gatt: gatt, device: device, service: service, characteristic: characteristic, descriptor: descriptor, uuid: uuid, list: list })
}

function (n: Names) release(e: jni.Env): () {
  n.list.release(e);
  n.uuid.release(e);
  n.descriptor.release(e);
  n.characteristic.release(e);
  n.service.release(e);
  n.device.release(e);
  n.gatt.release(e);
}

function address_of(e: jni.Env, n: Names, gatt: jni.Object): Result[string, jni.JavaError] {
  let device = n.gatt.get_device(e, unsafe { bindings.bluetooth_gatt_from_raw(gatt.raw()) })?;
  n.device.get_address(e, device)
}

function target(e: jni.Env, n: Names, gatt: jni.Object, ch: bindings.BluetoothGattCharacteristic): Result[Target, jni.JavaError] {
  let address = address_of(e, n, gatt)?;
  let service = n.uuid.to_string(e, n.service.get_uuid(e, n.characteristic.get_service(e, ch)?)?)?;
  let own = n.uuid.to_string(e, n.characteristic.get_uuid(e, ch)?)?;
  Ok(Target { address: address, service: service, characteristic: own })
}

// The bytes of the Java byte[] `array`, or no bytes for null.
function bytes_from(e: jni.Env, array: jni.Object): u8[] {
  if array.is_null() {
    return [];
  }
  jni.byte_array_region(e, array, 0, jni.get_array_length(e, array))
}

// The UUID of each descriptor of `ch`.
function descriptors_of(e: jni.Env, n: Names, ch: bindings.BluetoothGattCharacteristic): Result[string[], jni.JavaError] {
  let out: string[] = [];
  let found = n.characteristic.get_descriptors(e, ch)?;
  for k in 0..n.list.size(e, found)? {
    let d = unsafe { bindings.bluetooth_gatt_descriptor_from_raw(n.list.get(e, found, k)?.raw()) };
    let id = n.descriptor.get_uuid(e, d)?;
    out = out.append(n.uuid.to_string(e, id)?);
    jni.delete_local_ref(e, id.local());
    jni.delete_local_ref(e, d.local());
  }
  jni.delete_local_ref(e, found.local());
  Ok(out)
}

// Each characteristic of `service`, which has the UUID `id`.
function characteristics_of(e: jni.Env, n: Names, service: bindings.BluetoothGattService, id: string): Result[Characteristic[], jni.JavaError] {
  let out: Characteristic[] = [];
  let found = n.service.get_characteristics(e, service)?;
  for k in 0..n.list.size(e, found)? {
    let ch = unsafe { bindings.bluetooth_gatt_characteristic_from_raw(n.list.get(e, found, k)?.raw()) };
    let own = n.uuid.to_string(e, n.characteristic.get_uuid(e, ch)?)?;
    out = out.append(Characteristic { service: id, uuid: own, properties: n.characteristic.get_properties(e, ch)?, descriptors: descriptors_of(e, n, ch)? });
    jni.delete_local_ref(e, ch.local());
  }
  jni.delete_local_ref(e, found.local());
  Ok(out)
}

// Each characteristic of each service of the device of `gatt`.
function listed(e: jni.Env, n: Names, gatt: jni.Object): Result[Characteristic[], jni.JavaError] {
  let out: Characteristic[] = [];
  let services = n.gatt.get_services(e, unsafe { bindings.bluetooth_gatt_from_raw(gatt.raw()) })?;
  for i in 0..n.list.size(e, services)? {
    let service = unsafe { bindings.bluetooth_gatt_service_from_raw(n.list.get(e, services, i)?.raw()) };
    let id = n.uuid.to_string(e, n.service.get_uuid(e, service)?)?;
    out = out.concat(characteristics_of(e, n, service, id)?);
    jni.delete_local_ref(e, service.local());
  }
  Ok(out)
}

// Runs `read` with the classes of a link callback in a frame of local
// references, and sends the event that it gives to the loop. An error of
// Java sends nothing.
function report(e: jni.Env, read: (Names) => Result[Event, jni.JavaError]): () {
  if android.live_loop(e) == 0 as usize || !jni.push_local_frame(e, 32) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(n) = names(e) else {
    return;
  };
  defer n.release(e);
  if let Ok(ev) = read(n) {
    send(e, ev);
  }
}

// The state of `onConnectionStateChange` for a connected device.
const STATE_CONNECTED: i32 = 2;

@jni("dev.fern.android.BleGatt extends android.bluetooth.BluetoothGattCallback", "void onConnectionStateChange(android.bluetooth.BluetoothGatt, int, int)")
pub function connection_changed(env: jni.Env, thiz: jni.Object, gatt: jni.Object, status: i32, state: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let address = address_of(env, n, gatt)?;
    if state == STATE_CONNECTED {
      return Ok(Connected(address));
    }
    Ok(Disconnected(address, status))
  });
}

@jni("dev.fern.android.BleGatt", "void onServicesDiscovered(android.bluetooth.BluetoothGatt, int)")
pub function services_discovered(env: jni.Env, thiz: jni.Object, gatt: jni.Object, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let address = address_of(env, n, gatt)?;
    if status != SUCCESS {
      return Ok(Discovered(address, status, []));
    }
    Ok(Discovered(address, status, listed(env, n, gatt)?))
  });
}

@jni("dev.fern.android.BleGatt", "void onCharacteristicRead(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattCharacteristic, int)")
pub function characteristic_read(env: jni.Env, thiz: jni.Object, gatt: jni.Object, ch: jni.Object, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let of = unsafe { bindings.bluetooth_gatt_characteristic_from_raw(ch.raw()) };
    let value = n.characteristic.get_value(env, of)?;
    Ok(Read(target(env, n, gatt, of)?, status, bytes_from(env, value)))
  });
}

@jni("dev.fern.android.BleGatt", "void onCharacteristicRead(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattCharacteristic, byte[], int)")
pub function characteristic_read_value(env: jni.Env, thiz: jni.Object, gatt: jni.Object, ch: jni.Object, value: jni.Object, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Read(target(env, n, gatt, unsafe { bindings.bluetooth_gatt_characteristic_from_raw(ch.raw()) })?, status, bytes_from(env, value))));
}

@jni("dev.fern.android.BleGatt", "void onCharacteristicChanged(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattCharacteristic)")
pub function characteristic_changed(env: jni.Env, thiz: jni.Object, gatt: jni.Object, ch: jni.Object): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let of = unsafe { bindings.bluetooth_gatt_characteristic_from_raw(ch.raw()) };
    let value = n.characteristic.get_value(env, of)?;
    Ok(Changed(target(env, n, gatt, of)?, bytes_from(env, value)))
  });
}

@jni("dev.fern.android.BleGatt", "void onCharacteristicChanged(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattCharacteristic, byte[])")
pub function characteristic_changed_value(env: jni.Env, thiz: jni.Object, gatt: jni.Object, ch: jni.Object, value: jni.Object): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Changed(target(env, n, gatt, unsafe { bindings.bluetooth_gatt_characteristic_from_raw(ch.raw()) })?, bytes_from(env, value))));
}

@jni("dev.fern.android.BleGatt", "void onCharacteristicWrite(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattCharacteristic, int)")
pub function characteristic_written(env: jni.Env, thiz: jni.Object, gatt: jni.Object, ch: jni.Object, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Written(target(env, n, gatt, unsafe { bindings.bluetooth_gatt_characteristic_from_raw(ch.raw()) })?, status)));
}

// The write of a descriptor other than the CCCD is not an operation of
// this module, so it gives no event.
@jni("dev.fern.android.BleGatt", "void onDescriptorWrite(android.bluetooth.BluetoothGatt, android.bluetooth.BluetoothGattDescriptor, int)")
pub function descriptor_written(env: jni.Env, thiz: jni.Object, gatt: jni.Object, descriptor: jni.Object, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => {
    let of = unsafe { bindings.bluetooth_gatt_descriptor_from_raw(descriptor.raw()) };
    if n.uuid.to_string(env, n.descriptor.get_uuid(env, of)?)? != CCCD {
      return Err(jni.absent("descriptor"));
    }
    Ok(Subscribed(target(env, n, gatt, n.descriptor.get_characteristic(env, of)?)?, status))
  });
}

@jni("dev.fern.android.BleGatt", "void onMtuChanged(android.bluetooth.BluetoothGatt, int, int)")
pub function mtu_changed(env: jni.Env, thiz: jni.Object, gatt: jni.Object, mtu: i32, status: i32): () {
  report(env, (n: Names): Result[Event, jni.JavaError] => Ok(Mtu(address_of(env, n, gatt)?, mtu, status)));
}

// The service UUIDs in the advertisement `record`.
function advertised(e: jni.Env, c: bindings.Classes, record: bindings.ScanRecord): Result[string[], jni.JavaError] {
  let services: string[] = [];
  let uuids = c.scan_record.get_service_uuids(e, record)?;
  if uuids.is_null() {
    return Ok(services);
  }
  for k in 0..c.list.size(e, uuids)? {
    let id = c.list.get(e, uuids, k)?;
    services = services.append(c.parcel_uuid.to_string(e, unsafe { bindings.parcel_uuid_from_raw(id.raw()) })?);
    jni.delete_local_ref(e, id.local());
  }
  Ok(services)
}

// The device of the ScanResult `result`, with the name and the services
// of its advertisement.
function device(e: jni.Env, c: bindings.Classes, result: bindings.ScanResult): Result[Device, jni.JavaError] {
  let address = c.bluetooth_device.get_address(e, c.scan_result.get_device(e, result)?)?;
  let rssi = c.scan_result.get_rssi(e, result)?;
  let record = c.scan_result.get_scan_record(e, result)?;
  if record.is_null() {
    return Ok(Device { address: address, name: "", rssi: rssi, services: [] });
  }
  let name = c.scan_record.get_device_name(e, record)?;
  Ok(Device { address: address, name: name, rssi: rssi, services: advertised(e, c, record)? })
}

@jni("dev.fern.android.BleScan extends android.bluetooth.le.ScanCallback", "void onScanResult(int, android.bluetooth.le.ScanResult)")
pub function scan_result(env: jni.Env, thiz: jni.Object, kind: i32, result: jni.Object): () {
  if android.live_loop(env) == 0 as usize || result.is_null() || !jni.push_local_frame(env, 32) {
    return;
  }
  defer jni.pop_local_frame(env, jni.null());
  let Ok(c) = bindings.classes(env) else {
    return;
  };
  defer c.release(env);
  if let Ok(d) = device(env, c, unsafe { bindings.scan_result_from_raw(result.raw()) }) {
    send(env, Found(d));
  }
}

@jni("dev.fern.android.BleScan", "void onScanFailed(int)")
pub function scan_failed(env: jni.Env, thiz: jni.Object, code: i32): () {
  send(env, ScanFailed(code));
}
```
