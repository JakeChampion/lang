# Geocoder

This module finds the place of an address, through the geocoder of the phone.

## Model

Android gives the question to a service of the phone. On most phones, this is a service of Google. It needs no key and no account, but it needs the internet. It knows the house numbers of many countries.

`find` sends a text to the service, and returns the number of the question at once. The answer comes later as a `Posted` event, and `event` decodes it. An answer has the number of its question, so an app can drop the answer to an old one.

An `Address` has the parts that the service knows. A part that it does not know is "". `house` is the house number, and `name` can be the name of a building. Some countries, such as the United Kingdom, have a town for the post that Android gives only in the full line of the address. `town` then comes from that line.

## Contracts

- Call `find` on the loop thread. It is None below API level 33, and on a phone with no such service.
- The app needs no permission for `find`.
- Android calls the listener on a thread of its own.
- An error and an answer with no address are the same: `addresses` is empty.
- With `near`, each address is in that part of the world.
- The text goes to the service of the phone. Tell this to the person who uses the app.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the answer>>

<<the question>>

<<the listener>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module finds the place of an address with the service of the phone.
import "core/cmp";
import "std/android";
import "std/android/geocoder/bindings";
import "std/array";
import "std/f64";
import "std/i32";
import "std/jni";
import "std/option";
import "std/result";
import "std/string";
```

### `the answer`

The kind 111 of a `Posted` event belongs to this module. Its text has the number of the question in the first line. Each next line is an address, with a tab between its parts.

```fern
<<the answer>>=
@derive(cmp.Eq)
pub struct Address { latitude: f64, longitude: f64, house: string, street: string, name: string, town: string, postcode: string, country: string }

// The addresses for the question with the number `id`, the best one first.
pub struct Answer { id: i32, addresses: Address[] }

const ANSWERED: i32 = 111;

// The answer that the event `e` of the loop brings, or None for each other event.
pub function event(e: android.Event): Option[Answer] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind != ANSWERED {
    return None;
  }
  let lines = android.taken_text(arg).split("\n");
  let out: Address[] = [];
  for line in lines.drop(1) {
    if let Some(a) = address_of(line.split("\t")) {
      out = out.append(a);
    }
  }
  Some(Answer { id: lines[0].parse[i32]().unwrap_or(0), addresses: out })
}

function address_of(f: string[]): Option[Address] {
  if f.len() != 8 {
    return None;
  }
  Some(Address { latitude: f[0].parse[f64]().ok()?, longitude: f[1].parse[f64]().ok()?, house: f[2], street: f[3], name: f[4], town: f[5], postcode: f[6], country: f[7] })
}
```

### `the question`

`around` gives the part of the world near a place. Use it for an address with no town.
Each question has a listener object of its own. The hash code of that object is the number of the question.

```fern
<<the question>>=
// The first API level that gives an answer to a listener.
const LEAST: i32 = 33;

// A part of the world, in degrees.
pub struct Box { south: f64, west: f64, north: f64, east: f64 }

// The box that goes `degrees` to each side of a place.
pub function around(latitude: f64, longitude: f64, degrees: f64): Box {
  Box { south: (latitude - degrees).max(-90.0), west: (longitude - degrees).max(-180.0), north: (latitude + degrees).min(90.0), east: (longitude + degrees).min(180.0) }
}

const CLASS: string = "dev.fern.android.Geocoder";

// Asks for at most `most` addresses for `text`. The result is the number of the
// question, or None when the phone cannot answer.
pub function find(ctx: android.App, text: string, most: i32, near: Option[Box]): Option[i32] {
  if android.sdk_version(ctx) < LEAST {
    return None;
  }
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let c = bindings.classes(e).ok()?;
  defer c.release(e);
  asked(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }, text, most, near).unwrap_or(None)
}

function asked(e: jni.Env, c: bindings.Classes, activity: bindings.Context, text: string, most: i32, near: Option[Box]): Result[Option[i32], jni.JavaError] {
  if !c.geocoder.is_present(e)? {
    return Ok(None);
  }
  let loader = c.context.get_class_loader(e, activity)?;
  let listener = c.class.new_instance(e, c.class_loader.load_class(e, loader, CLASS)?)?;
  let id = c.object.hash_code(e, listener)?;
  let g = c.geocoder.new(e, activity)?;
  let to = unsafe { bindings.geocoder_geocode_listener_from_raw(listener.raw()) };
  match near {
    Some(b) => {
      c.geocoder.get_from_location_name_string_int_double_double_double_double_geocoder_geocode_listener(e, g, text, most, b.south, b.west, b.north, b.east, to)?;
    },
    None => {
      c.geocoder.get_from_location_name_string_int_geocoder_geocode_listener(e, g, text, most, to)?;
    }
  }
  Ok(Some(id))
}
```

### `the listener`

```fern
<<the listener>>=
function part(text: string): string {
  text.replace("\t", " ").replace("\n", " ")
}

// The town next to the postcode in the full line of an address, or "".
function town_in(line: string, postcode: string): string {
  if postcode != "" {
    for s in line.split(",") {
      if s.contains(postcode) {
        return s.replace(postcode, "").trim().to_owned();
      }
    }
  }
  ""
}

function town_of(e: jni.Env, c: bindings.AddressClass, a: bindings.Address): Result[string, jni.JavaError] {
  let town = c.get_locality(e, a)?;
  if town != "" {
    return Ok(town);
  }
  let near = town_in(c.get_address_line(e, a, 0)?, c.get_postal_code(e, a)?);
  if near != "" { Ok(near) } else { c.get_sub_admin_area(e, a) }
}

// The line of an address, or "" for one with no place.
function line_of(e: jni.Env, c: bindings.AddressClass, a: bindings.Address): Result[string, jni.JavaError] {
  if !c.has_latitude(e, a)? || !c.has_longitude(e, a)? {
    return Ok("");
  }
  let place = c.get_latitude(e, a)?.to_string_prec(7) + "\t" + c.get_longitude(e, a)?.to_string_prec(7);
  let words = [c.get_sub_thoroughfare(e, a)?, c.get_thoroughfare(e, a)?, c.get_feature_name(e, a)?, town_of(e, c, a)?, c.get_postal_code(e, a)?, c.get_country_name(e, a)?];
  Ok(place + "\t" + words.map(part).join("\t"))
}

function lines_of(e: jni.Env, all: jni.Object): Result[string, jni.JavaError] {
  let lists = bindings.list_class(e)?;
  defer lists.release(e);
  let addresses = bindings.address_class(e)?;
  defer addresses.release(e);
  let list = unsafe { bindings.list_from_raw(all.raw()) };
  let out = "";
  for i in 0..lists.size(e, list)? {
    if !jni.push_local_frame(e, 16) {
      break;
    }
    defer jni.pop_local_frame(e, jni.null());
    let one = lists.get(e, list, i)?;
    out = out + "\n" + line_of(e, addresses, unsafe { bindings.address_from_raw(one.raw()) })?;
  }
  Ok(out)
}

// Sends the answer of the listener `thiz` to the loop. `all` is null for an error.
function answered(e: jni.Env, thiz: jni.Object, all: jni.Object): () {
  if !jni.push_local_frame(e, 16) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(objects) = bindings.object_class(e) else {
    return;
  };
  defer objects.release(e);
  let Ok(id) = objects.hash_code(e, unsafe { bindings.object_from_raw(thiz.raw()) }) else {
    return;
  };
  let lines = if all.is_null() { "" } else { lines_of(e, all).unwrap_or("") };
  let sent = android.tell_text(e, ANSWERED, f"{id}" + lines);
}

@jni("dev.fern.android.Geocoder implements android.location.Geocoder$GeocodeListener", "void onGeocode(java.util.List)")
pub function on_geocode(env: jni.Env, thiz: jni.Object, all: jni.Object): () {
  answered(env, thiz, all);
}

@jni("dev.fern.android.Geocoder", "void onError(java.lang.String)")
pub function on_error(env: jni.Env, thiz: jni.Object, why: jni.Object): () {
  answered(env, thiz, jni.null());
}
```
