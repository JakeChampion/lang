package e2e

import "testing"

// std/android/ble calls Java only through its typed bindings. The central
// role keeps one global reference for the adapter, one for each callback
// object and one for each link, and lets each one go. Each event survives
// its text form. Each callback reads what Android gives it in one frame of
// local references.
func TestAndroidBleModule(t *testing.T) {
	const src = `import "std/android";
import "std/android/ble";

const HEART: string = "0000180d-0000-1000-8000-00805f9b34fb";
const BATTERY: string = "0000180f-0000-1000-8000-00805f9b34fb";
const MEASUREMENT: string = "00002a37-0000-1000-8000-00805f9b34fb";

// 1 when each step of the central role works, or the number of the step
// that fails.
pub function central(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(r) = ble.open(ctx) else { return 0; };
  let done = operations(ctx, r);
  ble.shut(ctx, r);
  return done;
}

pub function scan_with(raw: usize, k: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(r) = ble.open(ctx) else { return 0; };
  let modes: ble.ScanMode[] = [ble.LowPower, ble.Balanced, ble.LowLatency];
  let on = ble.scan(ctx, r, [HEART], modes[k]);
  ble.stop_scan(ctx, r);
  ble.shut(ctx, r);
  return if (on) { 1 } else { 0 };
}

function operations(ctx: android.App, r: ble.Radio): i32 {
  if (!ble.enabled(ctx, r)) { return 2; }
  if (!ble.scan(ctx, r, [HEART, BATTERY], ble.LowLatency)) { return 3; }
  ble.stop_scan(ctx, r);
  let Some(l) = ble.connect(ctx, r, "02:00:00:00:00:01", false) else { return 4; };
  let done = link(ctx, l);
  ble.disconnect(ctx, l);
  ble.close(ctx, l);
  return done;
}

function link(ctx: android.App, l: ble.Link): i32 {
  if (!ble.discover(ctx, l)) { return 5; }
  if (!ble.request_mtu(ctx, l, 247)) { return 6; }
  if (!ble.read(ctx, l, HEART, MEASUREMENT)) { return 7; }
  if (!ble.write(ctx, l, HEART, MEASUREMENT, [7u8, 8u8, 9u8], false)) { return 8; }
  if (!ble.subscribe(ctx, l, HEART, MEASUREMENT, true)) { return 9; }
  if (!ble.reconnect(ctx, l)) { return 10; }
  return 1;
}

function same(ev: ble.Event): bool {
  let (kind, text) = ble.encode(ev);
  let Some(back) = ble.decode(kind, text) else { return false; };
  let (kind2, text2) = ble.encode(back);
  return kind == kind2 && text == text2;
}

const CCCD: string = "00002902-0000-1000-8000-00805f9b34fb";

const USER_DESCRIPTION: string = "00002901-0000-1000-8000-00805f9b34fb";

// The discovery event keeps the descriptors of each characteristic, and a
// characteristic with no descriptor after one that has two.
function descriptors(found: ble.Characteristic[]): bool {
  let (kind, text) = ble.encode(ble.Discovered("02:00:00:00:00:01", 0, found));
  match (ble.decode(kind, text)) {
    Some(ble.Discovered(_, _, got)) => {
      return got.len() == 2 && got[0].descriptors.len() == 2 && got[0].descriptors[1] == USER_DESCRIPTION && got[0].properties == ble.PROPERTY_NOTIFY && got[1].descriptors.len() == 0 && got[1].properties == (ble.PROPERTY_READ | ble.PROPERTY_NOTIFY);
    },
    _ => { return false; }
  }
}

function fields(): bool {
  let t = ble.Target { address: "02:00:00:00:00:01", service: HEART, characteristic: MEASUREMENT };
  let (kind, text) = ble.encode(ble.Changed(t, [0u8, 72u8, 255u8]));
  match (ble.decode(kind, text)) {
    Some(ble.Changed(got, value)) => {
      if (got.address != t.address || got.service != HEART || got.characteristic != MEASUREMENT) { return false; }
      if (value.len() != 3 || value[0] != 0u8 || value[1] != 72u8 || value[2] != 255u8) { return false; }
    },
    _ => { return false; }
  }
  let d = ble.Device { address: "0A:0B:0C:0D:0E:0F", name: "a\tb\nc", rssi: -71, services: [HEART, BATTERY] };
  let (kind3, text3) = ble.encode(ble.Found(d));
  match (ble.decode(kind3, text3)) {
    Some(ble.Found(seen)) => {
      return seen.name == "a\tb\nc" && seen.rssi == -71 && seen.services.len() == 2 && seen.services[1] == BATTERY && seen.address == d.address;
    },
    _ => { return false; }
  }
}

// The number of the first check of the text form that fails, or 0.
pub function codec(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let t = ble.Target { address: "02:00:00:00:00:01", service: HEART, characteristic: MEASUREMENT };
  let found = [ble.Characteristic { service: HEART, uuid: MEASUREMENT, properties: ble.PROPERTY_NOTIFY, descriptors: [CCCD, USER_DESCRIPTION] }, ble.Characteristic { service: BATTERY, uuid: "00002a19-0000-1000-8000-00805f9b34fb", properties: ble.PROPERTY_READ | ble.PROPERTY_NOTIFY, descriptors: [] }];
  if (!descriptors(found)) { return 26; }
  let events = [
    ble.Found(ble.Device { address: "02:00:00:00:00:01", name: "", rssi: -40, services: [] }),
    ble.ScanFailed(2),
    ble.Connected("02:00:00:00:00:01"),
    ble.Disconnected("02:00:00:00:00:01", ble.GATT_ERROR),
    ble.Discovered("02:00:00:00:00:01", 0, found),
    ble.Discovered("02:00:00:00:00:01", 129, []),
    ble.Read(t, 0, [1u8, 2u8]),
    ble.Read(t, 2, []),
    ble.Written(t, 0),
    ble.Changed(t, []),
    ble.Subscribed(t, 0),
    ble.Mtu("02:00:00:00:00:01", 247, 0),
  ];
  for k in 0..events.len() {
    if (!same(events[k])) { return k + 1; }
  }
  if (!fields()) { return 20; }
  let (changed, text) = ble.encode(ble.Changed(t, [1u8]));
  if (ble.decode(changed, text + "\tmore").is_some()) { return 21; }
  if (ble.decode(changed, t.address + "\t" + HEART + "\t" + MEASUREMENT + "\tzz").is_some()) { return 22; }
  let (mtu, mtu_text) = ble.encode(ble.Mtu("a", 23, 0));
  if (ble.decode(mtu, "a\tb\t0").is_some() || ble.decode(mtu, "a").is_some()) { return 23; }
  if (ble.decode(1, mtu_text).is_some()) { return 24; }
  if (ble.permissions(31).len() != 2 || ble.permissions(30).len() != 1) { return 25; }
  return 0;
}`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum { ACTIVITY=100, MANAGER, ADAPTER, SCANNER, LOADER, SCAN_CLASS, GATT_CLASS, ON_SCAN, ON_GATT, LIST, FILTER_BUILDER,
  FILTER, SETTINGS_BUILDER, SETTINGS, PARCEL_UUID, DEVICE, GATT, SERVICE, CHARACTERISTIC, DESCRIPTOR, SERVICE_UUID,
  CHARACTERISTIC_UUID, DESCRIPTOR_UUID, MADE_UUID, SERVICES, CHARACTERISTICS, VALUE, NEW_BYTES, RESULT, RECORD, RECORD_UUIDS,
  EXCEPTION, DESCRIPTORS };
enum { LIST_CLASS=500, FILTER_BUILDER_CLASS, SETTINGS_BUILDER_CLASS, PARCEL_UUID_CLASS, STRINGS=1000 };

static int scan_mode = 2;
static char log_[16384];
static char *names[200];
static char *strings[200];
static int n_names, n_strings, frames, globals, pending;
static int no_service, bluetooth_off, bad_address, no_characteristic, no_descriptor, refuse_write, live, no_record;
static uint8_t written[8];
static int written_n;

static void require(int ok, const char *what) {
  if (!ok) { fprintf(stderr, "ble: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, log_); exit(1); }
}
static int has(const char *part) { return strstr(log_, part) != 0; }
static int count(const char *part) {
  int n = 0;
  for (const char *at = strstr(log_, part); at; at = strstr(at + 1, part)) n++;
  return n;
}
static uintptr_t text(const char *s) {
  for (int i = 0; i < n_strings; i++) if (!strcmp(strings[i], s)) return STRINGS + i;
  assert(n_strings < 200);
  strings[n_strings] = strdup(s);
  return STRINGS + n_strings++;
}
static const char *string_of(uintptr_t s) { assert(s >= STRINGS && s < STRINGS + (uintptr_t)n_strings); return strings[s - STRINGS]; }
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  char buf[128];
  assert(n < sizeof(buf));
  for (uintptr_t i = 0; i < n; i++) buf[i] = (char)units[i];
  buf[n] = 0;
  return text(buf);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(string_of(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return string_of(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}

static uintptr_t find(uintptr_t e, const char *name) {
  if (!strcmp(name, "java/util/ArrayList")) return LIST_CLASS;
  if (!strcmp(name, "android/bluetooth/le/ScanFilter$Builder")) return FILTER_BUILDER_CLASS;
  if (!strcmp(name, "android/bluetooth/le/ScanSettings$Builder")) return SETTINGS_BUILDER_CLASS;
  if (!strcmp(name, "android/os/ParcelUuid")) return PARCEL_UUID_CLASS;
  return 1;
}
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { assert(obj == EXCEPTION); return 1; }
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int i = 0; i < n_names; i++) if (!strcmp(names[i], name)) return i + 1;
  assert(n_names < 200);
  names[n_names] = strdup(name);
  return ++n_names;
}
static const char *called(uintptr_t id, uintptr_t obj) {
  assert(id >= 1 && id <= (uintptr_t)n_names);
  char line[96];
  snprintf(line, sizeof(line), "%s@%d;", names[id - 1], (int)obj);
  assert(strlen(log_) + strlen(line) < sizeof(log_));
  strcat(log_, line);
  return names[id - 1];
}
static int is(const char *name, const char *want) { return !strcmp(name, want); }

static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "getSystemService")) { assert(obj == ACTIVITY && !strcmp(string_of(args[0]), "bluetooth")); return no_service ? 0 : MANAGER; }
  if (is(name, "getAdapter")) { assert(obj == MANAGER); return ADAPTER; }
  if (is(name, "getClassLoader")) { assert(obj == ACTIVITY); return LOADER; }
  if (is(name, "loadClass")) { assert(obj == LOADER); return !strcmp(string_of(args[0]), "dev.fern.android.BleScan") ? SCAN_CLASS : GATT_CLASS; }
  if (is(name, "newInstance")) { assert(obj == SCAN_CLASS || obj == GATT_CLASS); return obj == SCAN_CLASS ? ON_SCAN : ON_GATT; }
  if (is(name, "getBluetoothLeScanner")) { assert(obj == ADAPTER); return bluetooth_off ? 0 : SCANNER; }
  if (is(name, "setServiceUuid")) { assert(obj == FILTER_BUILDER && args[0] == PARCEL_UUID); return obj; }
  if (is(name, "setScanMode")) { assert(obj == SETTINGS_BUILDER && args[0] == (uintptr_t)scan_mode); return obj; }
  if (is(name, "build")) return obj == FILTER_BUILDER ? FILTER : SETTINGS;
  if (is(name, "getRemoteDevice")) { assert(obj == ADAPTER); if (bad_address) { pending = 1; return 0; } return DEVICE; }
  if (is(name, "connectGatt")) { assert(obj == DEVICE && args[0] == ACTIVITY && args[1] == 0 && args[2] == ON_GATT && args[3] == 2); return GATT; }
  if (is(name, "getService")) {
    if (obj == CHARACTERISTIC) return SERVICE;
    assert(obj == GATT && args[0] == MADE_UUID); return SERVICE;
  }
  if (is(name, "getCharacteristic")) {
    if (obj == DESCRIPTOR) return CHARACTERISTIC;
    assert(obj == SERVICE && args[0] == MADE_UUID); return no_characteristic ? 0 : CHARACTERISTIC;
  }
  if (is(name, "getDescriptor")) { assert(obj == CHARACTERISTIC && args[0] == MADE_UUID); return no_descriptor ? 0 : DESCRIPTOR; }
  if (is(name, "getDevice")) { assert(obj == GATT || obj == RESULT); return DEVICE; }
  if (is(name, "getAddress")) { assert(obj == DEVICE); return text("02:00:00:00:00:01"); }
  if (is(name, "getUuid")) return obj == SERVICE ? SERVICE_UUID : obj == CHARACTERISTIC ? CHARACTERISTIC_UUID : DESCRIPTOR_UUID;
  if (is(name, "toString")) {
    if (obj == EXCEPTION) return 0;
    if (obj == SERVICE_UUID || obj == PARCEL_UUID) return text("0000180d-0000-1000-8000-00805f9b34fb");
    if (obj == CHARACTERISTIC_UUID) return text("00002a37-0000-1000-8000-00805f9b34fb");
    assert(obj == DESCRIPTOR_UUID); return text("00002902-0000-1000-8000-00805f9b34fb");
  }
  if (is(name, "getCause")) { assert(obj == EXCEPTION); return 0; }
  if (is(name, "getServices")) { assert(obj == GATT); return SERVICES; }
  if (is(name, "getCharacteristics")) { assert(obj == SERVICE); return CHARACTERISTICS; }
  if (is(name, "getDescriptors")) { assert(obj == CHARACTERISTIC); return DESCRIPTORS; }
  if (is(name, "get")) return obj == SERVICES ? SERVICE : obj == CHARACTERISTICS ? CHARACTERISTIC : obj == DESCRIPTORS ? DESCRIPTOR : PARCEL_UUID;
  if (is(name, "getValue")) { assert(obj == CHARACTERISTIC); return VALUE; }
  if (is(name, "getScanRecord")) { assert(obj == RESULT); return no_record ? 0 : RECORD; }
  if (is(name, "getDeviceName")) { assert(obj == RECORD); return text("Strap"); }
  if (is(name, "getServiceUuids")) { assert(obj == RECORD); return RECORD_UUIDS; }
  fprintf(stderr, "ble: no object method %s\n", name);
  abort();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, cls);
  if (is(name, "getProperty")) {
    if (!strcmp(string_of(args[0]), "dev.fern.android.loop")) return live ? text("4096") : 0;
    return 0;
  }
  assert(is(name, "fromString"));
  assert(strlen(string_of(args[0])) == 36);
  return cls == PARCEL_UUID_CLASS ? PARCEL_UUID : MADE_UUID;
}
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  if (cls == LIST_CLASS) return LIST;
  if (cls == FILTER_BUILDER_CLASS) return FILTER_BUILDER;
  assert(cls == SETTINGS_BUILDER_CLASS); return SETTINGS_BUILDER;
}
static uintptr_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "isEnabled")) return !bluetooth_off;
  if (is(name, "add")) { assert(obj == LIST && args[0] == FILTER); return 1; }
  if (is(name, "setValue")) { assert((obj == CHARACTERISTIC || obj == DESCRIPTOR) && args[0] == NEW_BYTES); return 1; }
  if (is(name, "setCharacteristicNotification")) { assert(obj == GATT && args[0] == CHARACTERISTIC && args[1] == 1); return 1; }
  if (is(name, "writeCharacteristic")) { assert(obj == GATT && args[0] == CHARACTERISTIC); return !refuse_write; }
  if (is(name, "readCharacteristic")) { assert(obj == GATT && args[0] == CHARACTERISTIC); return 1; }
  if (is(name, "writeDescriptor")) { assert(obj == GATT && args[0] == DESCRIPTOR); return 1; }
  if (is(name, "requestMtu")) { assert(obj == GATT && args[0] == 247); return 1; }
  assert(obj == GATT && (is(name, "discoverServices") || is(name, "connect")));
  return 1;
}
static uintptr_t integer(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "size")) return obj == RECORD_UUIDS ? 2 : 1;
  if (is(name, "getProperties")) { assert(obj == CHARACTERISTIC); return 16; }
  assert(is(name, "getRssi") && obj == RESULT);
  return (uintptr_t)(intptr_t)-60;
}
static uintptr_t void_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "startScan")) { assert(obj == SCANNER && args[0] == LIST && args[1] == SETTINGS && args[2] == ON_SCAN); return 0; }
  if (is(name, "stopScan")) { assert(obj == SCANNER && args[0] == ON_SCAN); return 0; }
  if (is(name, "setWriteType")) { assert(obj == CHARACTERISTIC && args[0] == 1); return 0; }
  assert(obj == GATT && (is(name, "disconnect") || is(name, "close")));
  return 0;
}
static int32_t length(uintptr_t e, uintptr_t array) { assert(array == VALUE); return 3; }
static uintptr_t new_bytes(uintptr_t e, int32_t n) { assert(n >= 0 && n <= 8); written_n = n; return NEW_BYTES; }
static void set_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, const uint8_t *from) {
  assert(array == NEW_BYTES && start == 0 && n == written_n);
  memcpy(written, from, n);
}
static void get_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, uint8_t *to) {
  assert(array == VALUE && start == 0 && n == 3);
  to[0] = 0; to[1] = 72; to[2] = 255;
  strcat(log_, "region;");
}
static int push(uintptr_t e, int n) { assert(!frames); frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames == 1 && keep == 0); frames--; return 0; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals > 0); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending ? EXCEPTION : 0; }
static void clear(uintptr_t e) { pending = 0; }
static void clean(const char *what) { require(!frames && !globals && !pending, what); }

static void *lib;
static void *symbol(const char *name) {
  void *f = dlsym(lib, name);
  if (!f) { fprintf(stderr, "ble: no symbol %s\n", name); exit(1); }
  return f;
}
#define GATT_CLASS_SYMBOL "Java_dev_fern_android_BleGatt_"
#define GATT_ARGS "Landroid_bluetooth_BluetoothGatt_2Landroid_bluetooth_BluetoothGattCharacteristic_2"

static void callbacks(uintptr_t env) {
  void (*state)(uintptr_t, uintptr_t, uintptr_t, int, int) = symbol(GATT_CLASS_SYMBOL "onConnectionStateChange");
  void (*services)(uintptr_t, uintptr_t, uintptr_t, int) = symbol(GATT_CLASS_SYMBOL "onServicesDiscovered");
  void (*read_old)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, int) = symbol(GATT_CLASS_SYMBOL "onCharacteristicRead__" GATT_ARGS "I");
  void (*read_new)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, int) = symbol(GATT_CLASS_SYMBOL "onCharacteristicRead__" GATT_ARGS "_3BI");
  void (*changed_old)(uintptr_t, uintptr_t, uintptr_t, uintptr_t) = symbol(GATT_CLASS_SYMBOL "onCharacteristicChanged__" GATT_ARGS);
  void (*changed_new)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t) = symbol(GATT_CLASS_SYMBOL "onCharacteristicChanged__" GATT_ARGS "_3B");
  void (*wrote)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, int) = symbol(GATT_CLASS_SYMBOL "onCharacteristicWrite");
  void (*descriptor)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, int) = symbol(GATT_CLASS_SYMBOL "onDescriptorWrite");
  void (*mtu)(uintptr_t, uintptr_t, uintptr_t, int, int) = symbol(GATT_CLASS_SYMBOL "onMtuChanged");
  void (*result)(uintptr_t, uintptr_t, int, uintptr_t) = symbol("Java_dev_fern_android_BleScan_onScanResult");
  void (*failed)(uintptr_t, uintptr_t, int) = symbol("Java_dev_fern_android_BleScan_onScanFailed");

  live = 0; log_[0] = 0;
  state(env, ON_GATT, GATT, 0, 2);
  changed_new(env, ON_GATT, GATT, CHARACTERISTIC, VALUE);
  result(env, ON_SCAN, 1, RESULT);
  require(!has("getDevice@") && !has("region;") && count("getProperty@") == 3, "a callback with no loop reads nothing");
  clean("a callback with no loop");

  live = 1; log_[0] = 0;
  state(env, ON_GATT, GATT, 0, 2);
  require(has("getDevice@116;getAddress@115;") && count("getProperty@") >= 2, "the state callback reads the address and tells the loop");
  clean("the state callback");

  log_[0] = 0;
  services(env, ON_GATT, GATT, 0);
  require(has("getServices@116;") && has("getCharacteristics@117;") && has("getProperties@118;") && has("getDescriptors@118;") && has("getUuid@119;") && count("size@") == 3, "the discovery callback lists each characteristic with its descriptors");
  log_[0] = 0;
  services(env, ON_GATT, GATT, 129);
  require(!has("getServices@") && has("getAddress@"), "a failed discovery lists nothing");
  clean("the discovery callback");

  log_[0] = 0;
  read_old(env, ON_GATT, GATT, CHARACTERISTIC, 0);
  require(has("getValue@118;") && has("region;") && has("getService@118;") && count("toString@") == 2, "the old read callback takes the value from the characteristic");
  log_[0] = 0;
  read_new(env, ON_GATT, GATT, CHARACTERISTIC, VALUE, 0);
  require(!has("getValue@") && has("region;") && count("toString@") == 2, "the new read callback takes the value from its argument");
  log_[0] = 0;
  read_new(env, ON_GATT, GATT, CHARACTERISTIC, 0, 5);
  require(!has("region;") && has("getAddress@"), "a read with no value reads no bytes");
  clean("the read callbacks");

  log_[0] = 0;
  changed_old(env, ON_GATT, GATT, CHARACTERISTIC);
  require(has("getValue@118;") && has("region;"), "the old change callback takes the value from the characteristic");
  log_[0] = 0;
  changed_new(env, ON_GATT, GATT, CHARACTERISTIC, VALUE);
  require(!has("getValue@") && has("region;") && has("getUuid@117;") && has("getUuid@118;"), "the new change callback takes the value from its argument");
  clean("the change callbacks");

  log_[0] = 0;
  wrote(env, ON_GATT, GATT, CHARACTERISTIC, 0);
  require(has("getAddress@") && count("toString@") == 2 && !has("region;"), "the write callback names the characteristic");
  log_[0] = 0;
  descriptor(env, ON_GATT, GATT, DESCRIPTOR, 0);
  require(has("getUuid@119;") && has("getCharacteristic@119;") && count("toString@") == 3, "the descriptor callback names the characteristic of the CCCD");
  log_[0] = 0;
  mtu(env, ON_GATT, GATT, 247, 0);
  require(has("getAddress@") && !has("toString@"), "the MTU callback reads the address");
  clean("the write, descriptor and MTU callbacks");

  log_[0] = 0;
  result(env, ON_SCAN, 1, RESULT);
  require(has("getRssi@128;") && has("getDeviceName@129;") && count("get@130;") == 2 && count("toString@114;") == 2, "the scan callback reads the device, the name and each service");
  no_record = 1; log_[0] = 0;
  result(env, ON_SCAN, 1, RESULT);
  require(has("getRssi@128;") && !has("getDeviceName@"), "a result with no record has no name");
  no_record = 0; log_[0] = 0;
  result(env, ON_SCAN, 1, 0);
  failed(env, ON_SCAN, 2);
  require(!has("getRssi@"), "a null result reads nothing");
  clean("the scan callbacks");
}

int main(int argc, char **argv) {
  lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*central)(uintptr_t) = symbol("central");
  int (*codec)(uintptr_t) = symbol("codec");
  static uintptr_t table[240];
  table[6] = (uintptr_t)find; table[15] = (uintptr_t)exception; table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push; table[20] = (uintptr_t)pop; table[21] = (uintptr_t)global; table[22] = (uintptr_t)release;
  table[23] = (uintptr_t)local; table[30] = (uintptr_t)construct; table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)method; table[36] = (uintptr_t)object; table[39] = (uintptr_t)boolean; table[51] = (uintptr_t)integer;
  table[63] = (uintptr_t)void_call; table[113] = (uintptr_t)method; table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string; table[168] = (uintptr_t)utf_length; table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release; table[171] = (uintptr_t)length; table[176] = (uintptr_t)new_bytes;
  table[200] = (uintptr_t)get_region; table[208] = (uintptr_t)set_region;
  uintptr_t activity[10] = {[3]=ACTIVITY}, env = (uintptr_t)table, ctx[40] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};

  int got = codec((uintptr_t)ctx);
  if (got) { fprintf(stderr, "ble: codec check %d fails\n", got); return 1; }

  no_service = 1;
  require(central((uintptr_t)ctx) == 0, "no Bluetooth service gives no radio");
  clean("no service");
  no_service = 0; bluetooth_off = 1; log_[0] = 0;
  require(central((uintptr_t)ctx) == 2 && !has("startScan@"), "Bluetooth off");
  clean("Bluetooth off");
  bluetooth_off = 0; bad_address = 1; log_[0] = 0;
  require(central((uintptr_t)ctx) == 4 && count("stopScan@") == 2 && !has("connectGatt@"), "an address that Android refuses gives no link");
  clean("a bad address");
  bad_address = 0; no_characteristic = 1; log_[0] = 0;
  require(central((uintptr_t)ctx) == 7 && !has("readCharacteristic@") && has("close@116;"), "a device with no such characteristic");
  clean("no characteristic");
  no_characteristic = 0; refuse_write = 1; log_[0] = 0;
  require(central((uintptr_t)ctx) == 8 && has("setWriteType@118;"), "a write that Android refuses");
  clean("a refused write");
  refuse_write = 0; no_descriptor = 1; log_[0] = 0;
  require(central((uintptr_t)ctx) == 9 && !has("setCharacteristicNotification@") && !has("writeDescriptor@"), "a characteristic with no CCCD");
  clean("no descriptor");

  no_descriptor = 0; log_[0] = 0;
  require(central((uintptr_t)ctx) == 1, "the central role");
  require(count("add@109;") == 2 && count("setServiceUuid@110;") == 2 && has("startScan@103;") && count("stopScan@103;") == 2, "the scan has one filter for each service, and shut stops it again");
  require(has("discoverServices@116;") && has("requestMtu@116;") && has("readCharacteristic@116;"), "discover, MTU and read");
  require(count("setWriteType@118;") == 1 && has("writeCharacteristic@116;") && has("writeDescriptor@116;") && has("setCharacteristicNotification@116;"), "write and subscribe");
  require(written_n == 2 && written[0] == 1 && written[1] == 0, "a characteristic that notifies gets the value 01 00 in its CCCD");
  require(has("connect@116;") && has("disconnect@116;") && has("close@116;"), "reconnect, disconnect and close");
  clean("the central role");
  int (*scan_with)(uintptr_t, int) = symbol("scan_with");
  for (scan_mode = 0; scan_mode < 3; scan_mode++) require(scan_with((uintptr_t)ctx, scan_mode) == 1, "the number of each scan mode");
  clean("the scan modes");

  callbacks((uintptr_t)&env);
  return 0;
}
`
	androidJNIMockCheck(t, src, "central,codec,scan_with", check)
}
