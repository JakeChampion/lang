package e2e

import "testing"

// std/android/ble/peripheral calls Java only through its typed bindings.
// The server keeps one global reference for the adapter, one for the GATT
// server and one for each callback object, and shut lets each one go. add
// makes the service, each characteristic and the descriptor 2902 of a
// characteristic that notifies. advertise puts the services in the
// advertisement and the name in the scan response. Each event survives its
// text form. Each callback reads what Android gives it in one frame of
// local references.
func TestAndroidBlePeripheralModule(t *testing.T) {
	const src = `import "std/android";
import "std/android/ble/peripheral";

const HEART: string = "0000180d-0000-1000-8000-00805f9b34fb";
const MEASUREMENT: string = "00002a37-0000-1000-8000-00805f9b34fb";
const LOCATION: string = "00002a38-0000-1000-8000-00805f9b34fb";
const CENTRAL: string = "02:00:00:00:00:01";

// 1 when each step of the peripheral role works, or the number of the
// step that fails.
pub function role(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(s) = peripheral.open(ctx) else { return 0; };
  let done = steps(ctx, s);
  peripheral.shut(ctx, s);
  return done;
}

function steps(ctx: android.App, s: peripheral.Server): i32 {
  let parts = [
    peripheral.Part { uuid: MEASUREMENT, properties: peripheral.PROPERTY_NOTIFY, permissions: 0 },
    peripheral.Part { uuid: LOCATION, properties: peripheral.PROPERTY_READ, permissions: peripheral.PERMISSION_READ },
  ];
  if (!peripheral.add(ctx, s, peripheral.Service { uuid: HEART, parts: parts })) { return 2; }
  let advert = peripheral.Advert { services: [HEART], mode: peripheral.ADVERTISE_LOW_LATENCY, power: peripheral.POWER_HIGH, name: true, connectable: true };
  if (!peripheral.advertise(ctx, s, advert)) { return 3; }
  if (!peripheral.respond(ctx, s, CENTRAL, 7, peripheral.SUCCESS, 2, [1u8, 2u8, 3u8])) { return 4; }
  if (!peripheral.notify(ctx, s, CENTRAL, HEART, MEASUREMENT, [0u8, 72u8], false)) { return 5; }
  peripheral.disconnect(ctx, s, CENTRAL);
  peripheral.stop_advertising(ctx, s);
  return 1;
}

function same(ev: peripheral.Event): bool {
  let (kind, text) = peripheral.encode(ev);
  let Some(back) = peripheral.decode(kind, text) else { return false; };
  let (kind2, text2) = peripheral.encode(back);
  return kind == kind2 && text == text2;
}

function fields(): bool {
  let r = peripheral.Request { address: CENTRAL, id: 41, offset: 3, service: HEART, characteristic: MEASUREMENT, descriptor: peripheral.CCCD };
  let (kind, text) = peripheral.encode(peripheral.WriteRequest(r, [1u8, 0u8], true, false));
  match (peripheral.decode(kind, text)) {
    Some(peripheral.WriteRequest(got, value, respond, prepared)) => {
      if (got.address != CENTRAL || got.id != 41 || got.offset != 3 || got.service != HEART) { return false; }
      if (got.characteristic != MEASUREMENT || got.descriptor != peripheral.CCCD) { return false; }
      return value.len() == 2 && value[0] == 1u8 && value[1] == 0u8 && respond && !prepared;
    },
    _ => { return false; }
  }
}

// The number of the first check of the text form that fails, or 0.
pub function codec(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let r = peripheral.Request { address: CENTRAL, id: 7, offset: 0, service: HEART, characteristic: LOCATION, descriptor: "" };
  let events = [
    peripheral.Advertising,
    peripheral.AdvertiseFailed(1),
    peripheral.Added(HEART, 0),
    peripheral.Joined(CENTRAL),
    peripheral.Left(CENTRAL, 19),
    peripheral.ReadRequest(r),
    peripheral.WriteRequest(r, [], false, true),
    peripheral.WriteRequest(r, [9u8, 8u8], true, false),
    peripheral.Execute(CENTRAL, 8, true),
    peripheral.Execute(CENTRAL, 9, false),
    peripheral.Sent(CENTRAL, 0),
    peripheral.Mtu(CENTRAL, 247),
  ];
  for k in 0..events.len() {
    if (!same(events[k])) { return k + 1; }
  }
  if (!fields()) { return 20; }
  let (write, text) = peripheral.encode(peripheral.WriteRequest(r, [1u8], true, false));
  if (peripheral.decode(write, text + "\tmore").is_some()) { return 21; }
  if (peripheral.decode(write, CENTRAL + "\t7\t0\t" + HEART + "\t" + LOCATION + "\t\tzz\t1\t0").is_some()) { return 22; }
  if (peripheral.decode(write, CENTRAL + "\t7\t0\t" + HEART + "\t" + LOCATION + "\t\t01\t2\t0").is_some()) { return 23; }
  let (mtu, mtu_text) = peripheral.encode(peripheral.Mtu("a", 23));
  if (peripheral.decode(mtu, "a\tb").is_some() || peripheral.decode(mtu, "a").is_some()) { return 24; }
  if (peripheral.decode(1, mtu_text).is_some()) { return 25; }
  let (started, none) = peripheral.encode(peripheral.Advertising);
  if (peripheral.decode(started, "x").is_some()) { return 26; }
  if (peripheral.permissions(31).len() != 2 || peripheral.permissions(30).len() != 0) { return 27; }
  return 0;
}`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum { ACTIVITY=100, MANAGER, ADAPTER, ADVERTISER, LOADER, SERVER_CLASS, ADVERT_CLASS, ON_SERVER, ON_ADVERT, SERVER,
  SETTINGS_BUILDER, SETTINGS, DATA_BUILDER, DATA, PARCEL_UUID, DEVICE, NEW_SERVICE, NEW_CHARACTERISTIC, NEW_DESCRIPTOR,
  SERVICE, CHARACTERISTIC, DESCRIPTOR, SERVICE_UUID, CHARACTERISTIC_UUID, DESCRIPTOR_UUID, MADE_UUID, VALUE, NEW_BYTES,
  EXCEPTION };
enum { SETTINGS_BUILDER_CLASS=500, DATA_BUILDER_CLASS, PARCEL_UUID_CLASS, SERVICE_CLASS, CHARACTERISTIC_CLASS,
  DESCRIPTOR_CLASS, STRINGS=1000 };

static char log_[16384];
static char *names[200];
static char *strings[200];
static int n_names, n_strings, frames, globals, pending;
static int no_service, no_server, bluetooth_off, bad_address, no_characteristic, refuse_service, live;
static uint8_t written[8];
static int written_n;

static void require(int ok, const char *what) {
  if (!ok) { fprintf(stderr, "peripheral: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, log_); exit(1); }
}
static int has(const char *part) { return strstr(log_, part) != 0; }
static int count(const char *part) {
  int n = 0;
  for (const char *at = strstr(log_, part); at; at = strstr(at + 1, part)) n++;
  return n;
}
// How many times the log has a call of the method name on the object obj.
static int calls(const char *name, int obj) {
  char line[96];
  snprintf(line, sizeof(line), "%s@%d;", name, obj);
  return count(line);
}
static void note(const char *line) {
  assert(strlen(log_) + strlen(line) < sizeof(log_));
  strcat(log_, line);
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
  if (!strcmp(name, "android/bluetooth/le/AdvertiseSettings$Builder")) return SETTINGS_BUILDER_CLASS;
  if (!strcmp(name, "android/bluetooth/le/AdvertiseData$Builder")) return DATA_BUILDER_CLASS;
  if (!strcmp(name, "android/os/ParcelUuid")) return PARCEL_UUID_CLASS;
  if (!strcmp(name, "android/bluetooth/BluetoothGattService")) return SERVICE_CLASS;
  if (!strcmp(name, "android/bluetooth/BluetoothGattCharacteristic")) return CHARACTERISTIC_CLASS;
  if (!strcmp(name, "android/bluetooth/BluetoothGattDescriptor")) return DESCRIPTOR_CLASS;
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
  note(line);
  return names[id - 1];
}
static int is(const char *name, const char *want) { return !strcmp(name, want); }

static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "getSystemService")) { assert(obj == ACTIVITY && !strcmp(string_of(args[0]), "bluetooth")); return no_service ? 0 : MANAGER; }
  if (is(name, "getAdapter")) { assert(obj == MANAGER); return ADAPTER; }
  if (is(name, "getClassLoader")) { assert(obj == ACTIVITY); return LOADER; }
  if (is(name, "loadClass")) { assert(obj == LOADER); return !strcmp(string_of(args[0]), "dev.fern.android.BleServer") ? SERVER_CLASS : ADVERT_CLASS; }
  if (is(name, "newInstance")) { assert(obj == SERVER_CLASS || obj == ADVERT_CLASS); return obj == SERVER_CLASS ? ON_SERVER : ON_ADVERT; }
  if (is(name, "openGattServer")) { assert(obj == MANAGER && args[0] == ACTIVITY && args[1] == ON_SERVER); return no_server ? 0 : SERVER; }
  if (is(name, "getBluetoothLeAdvertiser")) { assert(obj == ADAPTER); return bluetooth_off ? 0 : ADVERTISER; }
  if (is(name, "setAdvertiseMode")) { assert(obj == SETTINGS_BUILDER && args[0] == 2); return obj; }
  if (is(name, "setTxPowerLevel")) { assert(obj == SETTINGS_BUILDER && args[0] == 3); return obj; }
  if (is(name, "setConnectable")) { assert(obj == SETTINGS_BUILDER && args[0] == 1); return obj; }
  if (is(name, "setTimeout")) { assert(obj == SETTINGS_BUILDER && args[0] == 0); return obj; }
  if (is(name, "setIncludeDeviceName")) { assert(obj == DATA_BUILDER); note(args[0] ? "named;" : "unnamed;"); return obj; }
  if (is(name, "addServiceUuid")) { assert(obj == DATA_BUILDER && args[0] == PARCEL_UUID); return obj; }
  if (is(name, "build")) return obj == SETTINGS_BUILDER ? SETTINGS : DATA;
  if (is(name, "getRemoteDevice")) {
    assert(obj == ADAPTER && !strcmp(string_of(args[0]), "02:00:00:00:00:01"));
    if (bad_address) { pending = 1; return 0; }
    return DEVICE;
  }
  if (is(name, "getService")) {
    if (obj == CHARACTERISTIC) return SERVICE;
    assert(obj == SERVER && args[0] == MADE_UUID); return SERVICE;
  }
  if (is(name, "getCharacteristic")) {
    if (obj == DESCRIPTOR) return CHARACTERISTIC;
    assert(obj == SERVICE && args[0] == MADE_UUID); return no_characteristic ? 0 : CHARACTERISTIC;
  }
  if (is(name, "getAddress")) { assert(obj == DEVICE); return text("02:00:00:00:00:01"); }
  if (is(name, "getUuid")) return obj == SERVICE ? SERVICE_UUID : obj == CHARACTERISTIC ? CHARACTERISTIC_UUID : DESCRIPTOR_UUID;
  if (is(name, "toString")) {
    if (obj == EXCEPTION) return 0;
    if (obj == SERVICE_UUID) return text("0000180d-0000-1000-8000-00805f9b34fb");
    if (obj == CHARACTERISTIC_UUID) return text("00002a37-0000-1000-8000-00805f9b34fb");
    assert(obj == DESCRIPTOR_UUID); return text("00002902-0000-1000-8000-00805f9b34fb");
  }
  if (is(name, "getCause")) { assert(obj == EXCEPTION); return 0; }
  fprintf(stderr, "peripheral: no object method %s\n", name);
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
// A constructor writes its numbers to the log: the type of a service, the
// properties and the permissions of a characteristic, and the permissions
// of a descriptor.
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  char line[96];
  if (cls == SETTINGS_BUILDER_CLASS) return SETTINGS_BUILDER;
  if (cls == DATA_BUILDER_CLASS) return DATA_BUILDER;
  if (cls == SERVICE_CLASS) { assert(args[0] == MADE_UUID); snprintf(line, sizeof(line), "service(%d);", (int)args[1]); note(line); return NEW_SERVICE; }
  if (cls == CHARACTERISTIC_CLASS) {
    assert(args[0] == MADE_UUID);
    snprintf(line, sizeof(line), "characteristic(%d,%d);", (int)args[1], (int)args[2]); note(line);
    return NEW_CHARACTERISTIC;
  }
  assert(cls == DESCRIPTOR_CLASS && args[0] == MADE_UUID);
  snprintf(line, sizeof(line), "descriptor(%d);", (int)args[1]); note(line);
  return NEW_DESCRIPTOR;
}
static uintptr_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "addDescriptor")) { assert(obj == NEW_CHARACTERISTIC && args[0] == NEW_DESCRIPTOR); return 1; }
  if (is(name, "addCharacteristic")) { assert(obj == NEW_SERVICE && args[0] == NEW_CHARACTERISTIC); return 1; }
  if (is(name, "addService")) { assert(obj == SERVER && args[0] == NEW_SERVICE); return !refuse_service; }
  if (is(name, "sendResponse")) {
    assert(obj == SERVER && args[0] == DEVICE && args[1] == 7 && args[2] == 0 && args[3] == 2 && args[4] == NEW_BYTES);
    return 1;
  }
  if (is(name, "setValue")) { assert(obj == CHARACTERISTIC && args[0] == NEW_BYTES); return 1; }
  assert(is(name, "notifyCharacteristicChanged") && obj == SERVER && args[0] == DEVICE && args[1] == CHARACTERISTIC && args[2] == 0);
  return 1;
}
static uintptr_t void_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "startAdvertising")) {
    assert(obj == ADVERTISER && args[0] == SETTINGS && args[1] == DATA && args[2] == DATA && args[3] == ON_ADVERT);
    return 0;
  }
  if (is(name, "stopAdvertising")) { assert(obj == ADVERTISER && args[0] == ON_ADVERT); return 0; }
  if (is(name, "cancelConnection")) { assert(obj == SERVER && args[0] == DEVICE); return 0; }
  assert(obj == SERVER && is(name, "close"));
  return 0;
}
static int32_t length(uintptr_t e, uintptr_t array) { assert(array == VALUE); return 2; }
static uintptr_t new_bytes(uintptr_t e, int32_t n) { assert(n >= 0 && n <= 8); written_n = n; return NEW_BYTES; }
static void set_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, const uint8_t *from) {
  assert(array == NEW_BYTES && start == 0 && n == written_n);
  memcpy(written, from, n);
}
static void get_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, uint8_t *to) {
  assert(array == VALUE && start == 0 && n == 2);
  to[0] = 1; to[1] = 0;
  note("region;");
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
  if (!f) { fprintf(stderr, "peripheral: no symbol %s\n", name); exit(1); }
  return f;
}
#define SERVER_SYMBOL "Java_dev_fern_android_BleServer_"

static void callbacks(uintptr_t env) {
  void (*state)(uintptr_t, uintptr_t, uintptr_t, int, int) = symbol(SERVER_SYMBOL "onConnectionStateChange");
  void (*added)(uintptr_t, uintptr_t, int, uintptr_t) = symbol(SERVER_SYMBOL "onServiceAdded");
  void (*read)(uintptr_t, uintptr_t, uintptr_t, int, int, uintptr_t) = symbol(SERVER_SYMBOL "onCharacteristicReadRequest");
  void (*write)(uintptr_t, uintptr_t, uintptr_t, int, uintptr_t, uint8_t, uint8_t, int, uintptr_t) = symbol(SERVER_SYMBOL "onCharacteristicWriteRequest");
  void (*descriptor_read)(uintptr_t, uintptr_t, uintptr_t, int, int, uintptr_t) = symbol(SERVER_SYMBOL "onDescriptorReadRequest");
  void (*descriptor_write)(uintptr_t, uintptr_t, uintptr_t, int, uintptr_t, uint8_t, uint8_t, int, uintptr_t) = symbol(SERVER_SYMBOL "onDescriptorWriteRequest");
  void (*execute)(uintptr_t, uintptr_t, uintptr_t, int, uint8_t) = symbol(SERVER_SYMBOL "onExecuteWrite");
  void (*sent)(uintptr_t, uintptr_t, uintptr_t, int) = symbol(SERVER_SYMBOL "onNotificationSent");
  void (*mtu)(uintptr_t, uintptr_t, uintptr_t, int) = symbol(SERVER_SYMBOL "onMtuChanged");
  void (*started)(uintptr_t, uintptr_t, uintptr_t) = symbol("Java_dev_fern_android_BleAdvert_onStartSuccess");
  void (*failed)(uintptr_t, uintptr_t, int) = symbol("Java_dev_fern_android_BleAdvert_onStartFailure");

  live = 0; log_[0] = 0;
  state(env, ON_SERVER, DEVICE, 0, 2);
  write(env, ON_SERVER, DEVICE, 8, CHARACTERISTIC, 0, 1, 0, VALUE);
  started(env, ON_ADVERT, SETTINGS);
  require(!has("getAddress@") && !has("region;") && count("getProperty@") == 3, "a callback with no loop reads nothing");
  clean("a callback with no loop");

  live = 1; log_[0] = 0;
  state(env, ON_SERVER, DEVICE, 0, 2);
  require(calls("getAddress", DEVICE) == 1 && !has("toString@") && count("getProperty@") >= 2, "the state callback reads the address and tells the loop");
  log_[0] = 0;
  state(env, ON_SERVER, DEVICE, 19, 0);
  require(calls("getAddress", DEVICE) == 1, "the state callback of a central that left reads the address");
  clean("the state callback");

  log_[0] = 0;
  added(env, ON_SERVER, 0, SERVICE);
  require(calls("getUuid", SERVICE) == 1 && calls("toString", SERVICE_UUID) == 1 && !has("getAddress@"), "the callback of a new service reads its UUID");
  clean("the service callback");

  log_[0] = 0;
  read(env, ON_SERVER, DEVICE, 7, 0, CHARACTERISTIC);
  require(calls("getAddress", DEVICE) == 1 && calls("getService", CHARACTERISTIC) == 1 && count("toString@") == 2 && !has("region;"), "the read callback names the central and the characteristic");
  log_[0] = 0;
  write(env, ON_SERVER, DEVICE, 8, CHARACTERISTIC, 0, 1, 0, VALUE);
  require(calls("getAddress", DEVICE) == 1 && count("toString@") == 2 && count("region;") == 1, "the write callback reads the bytes of its argument");
  log_[0] = 0;
  write(env, ON_SERVER, DEVICE, 8, CHARACTERISTIC, 1, 0, 2, 0);
  require(calls("getAddress", DEVICE) == 1 && !has("region;"), "a write with no value reads no bytes");
  clean("the characteristic callbacks");

  log_[0] = 0;
  descriptor_read(env, ON_SERVER, DEVICE, 9, 0, DESCRIPTOR);
  require(calls("getUuid", DESCRIPTOR) == 1 && calls("getCharacteristic", DESCRIPTOR) == 1 && count("toString@") == 3 && !has("region;"), "the descriptor read callback names the descriptor and its characteristic");
  log_[0] = 0;
  descriptor_write(env, ON_SERVER, DEVICE, 10, DESCRIPTOR, 0, 1, 0, VALUE);
  require(calls("getUuid", DESCRIPTOR) == 1 && calls("getCharacteristic", DESCRIPTOR) == 1 && count("toString@") == 3 && count("region;") == 1, "the descriptor write callback reads the bytes of its argument");
  clean("the descriptor callbacks");

  log_[0] = 0;
  execute(env, ON_SERVER, DEVICE, 11, 1);
  sent(env, ON_SERVER, DEVICE, 0);
  mtu(env, ON_SERVER, DEVICE, 247);
  require(calls("getAddress", DEVICE) == 3 && !has("toString@"), "the execute, sent and MTU callbacks read the address");
  clean("the execute, sent and MTU callbacks");

  log_[0] = 0;
  started(env, ON_ADVERT, SETTINGS);
  failed(env, ON_ADVERT, 1);
  require(!has("getAddress@") && !has("toString@") && count("getProperty@") >= 2, "the callbacks of the advertisement read nothing of Java");
  clean("the advertisement callbacks");
}

int main(int argc, char **argv) {
  lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*role)(uintptr_t) = symbol("role");
  int (*codec)(uintptr_t) = symbol("codec");
  static uintptr_t table[240];
  table[6] = (uintptr_t)find; table[15] = (uintptr_t)exception; table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push; table[20] = (uintptr_t)pop; table[21] = (uintptr_t)global; table[22] = (uintptr_t)release;
  table[23] = (uintptr_t)local; table[30] = (uintptr_t)construct; table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)method; table[36] = (uintptr_t)object; table[39] = (uintptr_t)boolean;
  table[63] = (uintptr_t)void_call; table[113] = (uintptr_t)method; table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string; table[168] = (uintptr_t)utf_length; table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release; table[171] = (uintptr_t)length; table[176] = (uintptr_t)new_bytes;
  table[200] = (uintptr_t)get_region; table[208] = (uintptr_t)set_region;
  uintptr_t activity[10] = {[3]=ACTIVITY}, env = (uintptr_t)table, ctx[40] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};

  int got = codec((uintptr_t)ctx);
  if (got) { fprintf(stderr, "peripheral: codec check %d fails\n", got); return 1; }

  no_service = 1;
  require(role((uintptr_t)ctx) == 0, "no Bluetooth service gives no server");
  clean("no service");
  no_service = 0; no_server = 1; log_[0] = 0;
  require(role((uintptr_t)ctx) == 0 && !has("addService@"), "Android gives no GATT server");
  clean("no GATT server");
  no_server = 0; refuse_service = 1; log_[0] = 0;
  require(role((uintptr_t)ctx) == 2 && !has("startAdvertising@") && calls("close", SERVER) == 1, "a service that Android refuses");
  clean("a refused service");
  refuse_service = 0; bluetooth_off = 1; log_[0] = 0;
  require(role((uintptr_t)ctx) == 3 && !has("startAdvertising@") && !has("stopAdvertising@") && calls("close", SERVER) == 1, "Bluetooth off gives no advertisement");
  clean("Bluetooth off");
  bluetooth_off = 0; bad_address = 1; log_[0] = 0;
  require(role((uintptr_t)ctx) == 4 && !has("sendResponse@") && calls("stopAdvertising", ADVERTISER) == 1, "an address that Android refuses gets no answer");
  clean("a bad address");
  bad_address = 0; no_characteristic = 1; log_[0] = 0;
  require(role((uintptr_t)ctx) == 5 && has("sendResponse@") && !has("notifyCharacteristicChanged@") && !has("setValue@"), "a server with no such characteristic sends nothing");
  clean("no characteristic");

  no_characteristic = 0; log_[0] = 0;
  require(role((uintptr_t)ctx) == 1, "the peripheral role");
  require(has("service(0);") && has("characteristic(16,0);") && has("characteristic(2,1);") && count("descriptor(17);") == 1, "add makes a primary service, its two characteristics, and one descriptor 2902 that a central can read and write");
  require(calls("addDescriptor", NEW_CHARACTERISTIC) == 1 && calls("addCharacteristic", NEW_SERVICE) == 2 && calls("addService", SERVER) == 1, "add gives the descriptor, the characteristics and the service");
  require(calls("setAdvertiseMode", SETTINGS_BUILDER) == 1 && calls("setTxPowerLevel", SETTINGS_BUILDER) == 1 && calls("setConnectable", SETTINGS_BUILDER) == 1 && calls("setTimeout", SETTINGS_BUILDER) == 1, "the settings of the advertisement");
  require(calls("addServiceUuid", DATA_BUILDER) == 1 && has("unnamed;") && has("named;") && strstr(log_, "unnamed;") < strstr(log_, ";named;"), "the service is in the advertisement, and the name is in the scan response");
  require(calls("startAdvertising", ADVERTISER) == 1 && calls("stopAdvertising", ADVERTISER) == 2, "advertise starts, and stop_advertising and shut each stop");
  require(calls("sendResponse", SERVER) == 1 && calls("getRemoteDevice", ADAPTER) == 3, "respond, notify and disconnect each find the central by its address");
  require(calls("setValue", CHARACTERISTIC) == 1 && calls("notifyCharacteristicChanged", SERVER) == 1 && written_n == 2 && written[0] == 0 && written[1] == 72, "notify sets the value and sends it");
  require(calls("cancelConnection", SERVER) == 1 && calls("close", SERVER) == 1, "disconnect, and shut closes the server");
  clean("the peripheral role");

  callbacks((uintptr_t)&env);
  return 0;
}
`
	androidJNIMockCheck(t, src, "role,codec", check)
}
