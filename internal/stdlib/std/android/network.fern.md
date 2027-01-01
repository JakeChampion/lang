# Android network

This module tells an app of `std/android` which kind of network the phone uses, and which app has a connection. An app with a VPN needs both for a firewall.

## Model

The app declares a @jni class that extends `android.net.ConnectivityManager$NetworkCallback`. Its `onCapabilitiesChanged` calls `changed`, and its `onLost` calls `lost`. `start` makes one object of that class, and asks Android for the changes of the network that the app uses. The object sends each change to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event, and `event` decodes it.

The network is that of the app itself. An app that is outside its own VPN gets the network below the VPN.

`owner` gives the uid of the app that has a connection. Each app of a person has a uid of its own, but the apps of one maker can share one. `uid` gives the uid of a package.

## Contracts

- Call `start`, `stop`, `owner` and `uid` on the loop thread. Call `changed` and `lost` in their callbacks. Call `stop` before the loop ends.
- The app needs the permission `ACCESS_NETWORK_STATE`.
- Android tells the strength of the signal in the same way, so the same kind can come many times.
- Each network that is not mobile data is `Wifi`, such as a cable.
- Only the app that has the VPN of the phone can ask for an owner, and only from API level 29. The addresses are those in the packet: `local` is the side of the phone. `owner` is -1 when no app has the connection, when Android refuses, and for a protocol that is not TCP or UDP.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the kind>>

<<the callback>>

<<the owner>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module tells the kind of the network, and the app of a connection.
import "core/cmp";
import "std/android";
import "std/android/network/bindings";
import "std/jni";
import "std/log";
```

### `the kind`

The kinds 108 and 109 of a `Posted` event belong to this module.

```fern
<<the kind>>=
// The network of the phone. `Wifi` is each network but mobile data.
@derive(cmp.Eq)
pub enum Kind { Offline, Wifi, Mobile }

const KIND: i32 = 108;

const LOST: i32 = 109;

// The kind that the event `e` of the loop tells, or None for each other
// event.
pub function event(e: android.Event): Option[Kind] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == LOST {
    return Some(Offline);
  }
  if kind != KIND {
    return None;
  }
  if arg != 0 as usize { Some(Mobile) } else { Some(Wifi) }
}
```

### `the callback`

```fern
<<the callback>>=
// The global references of the connectivity manager and the callback.
pub struct Network { manager: jni.Global, callback: jni.Global }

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
      log.warn("network: " + why.message());
      return None;
    }
  }
}

// Starts the changes, with an object of `class`, the Java name of the @jni
// class of the app. The first one comes at once when the phone has a
// network.
pub function start(ctx: android.App, class: string): Option[Network] {
  let e = android.env(ctx);
  within(e, 16, (c: bindings.Classes): Result[Network, jni.JavaError] => {
    let context = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
    let manager = unsafe { bindings.connectivity_manager_from_raw(c.context.get_system_service(e, context, "connectivity")?.raw()) };
    // The loop runs on a native thread, which does not see the classes of
    // the app without its class loader.
    let loaded = c.class_loader.load_class(e, c.context.get_class_loader(e, context)?, class)?;
    let callback = unsafe { bindings.connectivity_manager_network_callback_from_raw(c.class.new_instance(e, loaded)?.raw()) };
    let n = Network { manager: jni.new_global_ref(e, manager.object()), callback: jni.new_global_ref(e, callback.object()) };
    match c.connectivity_manager.register_default_network_callback(e, manager, callback) {
      Ok(_) => {
        return Ok(n);
      },
      Err(why) => {
        jni.delete_global_ref(e, n.callback);
        jni.delete_global_ref(e, n.manager);
        return Err(why);
      }
    }
  })
}

// Ends the changes. Do not use `n` after this call.
pub function stop(ctx: android.App, n: Network): () {
  let e = android.env(ctx);
  let _ = within(e, 8, (c: bindings.Classes): Result[(), jni.JavaError] => {
    let manager = unsafe { bindings.connectivity_manager_from_raw(n.manager.raw()) };
    c.connectivity_manager.unregister_network_callback(e, manager, unsafe { bindings.connectivity_manager_network_callback_from_raw(n.callback.raw()) })
  });
  jni.delete_global_ref(e, n.callback);
  jni.delete_global_ref(e, n.manager);
}

// NetworkCapabilities.TRANSPORT_CELLULAR.
const CELLULAR: i32 = 0;

// The onCapabilitiesChanged of the callback. `capabilities` is its second
// argument.
pub function changed(e: jni.Env, capabilities: jni.Object): () {
  let mobile = within(e, 8, (c: bindings.Classes): Result[bool, jni.JavaError] => c.network_capabilities.has_transport(e, unsafe { bindings.network_capabilities_from_raw(capabilities.raw()) }, CELLULAR));
  if let Some(yes) = mobile {
    let _ = android.tell(e, KIND, if yes { 1 as usize } else { 0 as usize });
  }
}

// The onLost of the callback.
pub function lost(e: jni.Env): () {
  let _ = android.tell(e, LOST, 0 as usize);
}
```

### `the owner`

```fern
<<the owner>>=
// One side of a connection: an address of 4 or 16 bytes, and a port.
pub struct Side { address: u8[], port: i32 }

function side(e: jni.Env, c: bindings.Classes, s: Side): Result[bindings.InetSocketAddress, jni.JavaError] {
  let bytes = jni.new_byte_array(e, s.address.len());
  jni.set_byte_array_region(e, bytes.object(), 0, s.address);
  let address = c.inet_address.get_by_address(e, unsafe { jni.object_from_raw(bytes.raw()) })?;
  c.inet_socket_address.new(e, address, s.port)
}

// The uid of the app that has the connection of `protocol`, 6 for TCP and
// 17 for UDP, or -1.
pub function owner(ctx: android.App, n: Network, protocol: i32, local: Side, remote: Side): i32 {
  let e = android.env(ctx);
  within(e, 16, (c: bindings.Classes): Result[i32, jni.JavaError] => {
    if !c.connectivity_manager.has_get_connection_owner_uid() {
      return Ok(-1);
    }
    let manager = unsafe { bindings.connectivity_manager_from_raw(n.manager.raw()) };
    c.connectivity_manager.get_connection_owner_uid(e, manager, protocol, side(e, c, local)?, side(e, c, remote)?)
  }).unwrap_or(-1)
}

// The uid of the app `package`, or -1 when the phone does not have it.
pub function uid(ctx: android.App, package: string): i32 {
  let e = android.env(ctx);
  within(e, 8, (c: bindings.Classes): Result[i32, jni.JavaError] => {
    let context = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
    c.package_manager.get_package_uid(e, c.context.get_package_manager(e, context)?, package, 0)
  }).unwrap_or(-1)
}
```
