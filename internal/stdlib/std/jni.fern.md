# Java Native Interface calls

This module calls JNI methods from Fern.

## Model

The JNI environment supplies a table of function pointers. Typed helpers select table entries and marshal arguments into JNI call forms.

A setter of a float or a double field passes its value in a vector register, which the integer call shims cannot fill. These setters call the table entry through `__c_callv`, the C call with float arguments, which loads both kinds of argument registers.

## Contracts

Environments, object references, method identifiers, and field identifiers must belong to the active JNI context. The types do not validate that context.

A class is a `Class`. The ID of a member is a `MethodId`, a `StaticMethodId`, a `FieldId` or a `StaticFieldId`, and each call takes only the ID of its kind. The environment of a thread is an `Env`, and the virtual machine is a `JavaVm`. A reference that a call only reads is a pointer-sized integer.

A local reference to an object is a `Local`, and one to a class is a `LocalClass`. Each function that makes a local reference gives one of these types. `delete_local_ref` and `delete_local_class` take no other reference. Thus a program cannot delete a reference that it did not make, such as an argument of a native method, by mistake. A call takes the `ref` of a local reference, or the `borrow` of a local class.

A global reference to an object is a `Global`, one to a class is a `GlobalClass`, and a weak one is a `WeakGlobal`. Each one has its own function that deletes it, and that function takes no other reference. Delete each global reference one time. A call takes the `ref` of a global reference, or the `borrow` of a global class.

An argument of a Java method is a `Value`: a reference, a boolean, an int and so on. `call_object` and its family find a method by its name and its signature. Each one compares the kinds of the arguments, and the kind of the result, with the signature. A call that does not fit throws an `IllegalArgumentException` in place of the call. The comparison does not know the class of a reference, so the program makes sure of that class.

A field has a name and a type too. `int_field`, `object_field` and their family read a field, and `set_field` writes a `Value` to one. Each one finds the field by its name, and compares its type with the kind of the value. A function that takes a field ID cannot compare them, so it is `unsafe`.

The functions that take the ID of a method, such as `call_int_method_a`, are `unsafe`, because an ID does not have the signature. Use them only where the cost of the lookup matters, and in the code that `std/jni/bind` writes.

Each type that holds a pointer, a reference or an ID of the JVM is opaque. A function of this module that calls the JVM gives one. A program that has a raw value from the JVM builds one with the `unsafe` function of the type, such as `local_from_raw`. That program is then responsible for the value. `raw` reads the value.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 function method_ptr(env: Env, index: i32): usize>>

<<3 pub function get_string_utf_length(env: Env, jstr: Object): i32>>

<<4 pub function get_static_int_field(env: Env, clazz: Class, field: StaticFieldId): i32>>

<<typed calls>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module calls JNI methods from Fern.
import "core/cmp";
import "core/error";
import "std/ffi";
import "std/result";
import "std/utf8";

// The JNIEnv* of a thread. It is valid on that thread only. A C import can
// take one.
@derive(ffi.CLayout)
pub opaque struct Env { ptr: usize }

// An `Env` from the JNIEnv pointer `ptr`. The caller makes sure
// that `ptr` is the JNIEnv pointer of the current thread, or 0.
pub unsafe function env_from_raw(ptr: usize): Env {
  Env { ptr: ptr }
}

// The raw value, for a call of the JVM.
pub function (e: Env) raw(): usize {
  e.ptr
}

pub function (e: Env) is_null(): bool {
  e.ptr == 0 as usize
}

// The JavaVM of the process. Each thread can use it.
pub opaque struct JavaVm { ptr: usize }

// A `JavaVm` from the JavaVM pointer `ptr`. The caller makes sure
// that `ptr` is the JavaVM pointer of the process, or 0.
pub unsafe function java_vm_from_raw(ptr: usize): JavaVm {
  JavaVm { ptr: ptr }
}

// The raw value, for a call of the JVM.
pub function (j: JavaVm) raw(): usize {
  j.ptr
}

pub function (vm: JavaVm) is_null(): bool {
  vm.ptr == 0 as usize
}

// A reference to a Java class.
pub opaque struct Class { ref: usize }

// A `Class` from the class reference `ref`. The caller makes sure
// that `ref` is a live reference to a class, or 0.
pub unsafe function class_from_raw(ref: usize): Class {
  Class { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (c: Class) raw(): usize {
  c.ref
}

// True when no class was found.
pub function (c: Class) is_null(): bool {
  c.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (c: Class) object(): Object {
  Object { ref: c.ref }
}

// A local reference to an object, which the caller owns. It is valid on its
// thread until `delete_local_ref`, or until its frame ends.
pub opaque struct Local { ref: usize }

// A `Local` from the local reference `ref`. The caller makes sure
// that `ref` is a live local reference of the current thread, or 0.
pub unsafe function local_from_raw(ref: usize): Local {
  Local { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (l: Local) raw(): usize {
  l.ref
}

pub function (l: Local) is_null(): bool {
  l.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (l: Local) object(): Object {
  Object { ref: l.ref }
}

// A local reference to a class, which the caller owns. It is valid on its
// thread until `delete_local_class`, or until its frame ends.
pub opaque struct LocalClass { ref: usize }

// A `LocalClass` from the local class reference `ref`. The caller makes sure
// that `ref` is a live local reference to a class, or 0.
pub unsafe function local_class_from_raw(ref: usize): LocalClass {
  LocalClass { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (l: LocalClass) raw(): usize {
  l.ref
}

// True when no class was found.
pub function (l: LocalClass) is_null(): bool {
  l.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (l: LocalClass) object(): Object {
  Object { ref: l.ref }
}

// The class for a call. Do not use it after the deletion of `l`.
pub function (l: LocalClass) borrow(): Class {
  Class { ref: l.ref }
}

// A global reference to an object. It is valid on each thread until
// `delete_global_ref`.
pub opaque struct Global { ref: usize }

// A `Global` from the global reference `ref`. The caller makes sure
// that `ref` is a live global reference, or 0.
pub unsafe function global_from_raw(ref: usize): Global {
  Global { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (g: Global) raw(): usize {
  g.ref
}

pub function (g: Global) is_null(): bool {
  g.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (g: Global) object(): Object {
  Object { ref: g.ref }
}

// A weak global reference. The collector can take its object at any time.
pub opaque struct WeakGlobal { ref: usize }

// A `WeakGlobal` from the weak global reference `ref`. The caller makes sure
// that `ref` is a live weak global reference, or 0.
pub unsafe function weak_global_from_raw(ref: usize): WeakGlobal {
  WeakGlobal { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (w: WeakGlobal) raw(): usize {
  w.ref
}

pub function (w: WeakGlobal) is_null(): bool {
  w.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (w: WeakGlobal) object(): Object {
  Object { ref: w.ref }
}

// A global reference to a class. It is valid on each thread until
// `delete_global_class`.
pub opaque struct GlobalClass { ref: usize }

// A `GlobalClass` from the global class reference `ref`. The caller makes sure
// that `ref` is a live global reference to a class, or 0.
pub unsafe function global_class_from_raw(ref: usize): GlobalClass {
  GlobalClass { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (g: GlobalClass) raw(): usize {
  g.ref
}

pub function (g: GlobalClass) is_null(): bool {
  g.ref == 0 as usize
}

// The same reference, as the argument of a JNI function that takes an object.
pub function (g: GlobalClass) object(): Object {
  Object { ref: g.ref }
}

// The class for a call. Do not use it after the deletion of `g`.
pub function (g: GlobalClass) borrow(): Class {
  Class { ref: g.ref }
}

// The ID of a method of an object, or of a constructor.
pub opaque struct MethodId { id: usize }

// A `MethodId` from the method ID `id`. The caller makes sure
// that `id` is a method ID that the JVM gave, or 0.
pub unsafe function method_id_from_raw(id: usize): MethodId {
  MethodId { id: id }
}

// The raw value, for a call of the JVM.
pub function (m: MethodId) raw(): usize {
  m.id
}

pub opaque struct StaticMethodId { id: usize }

// A `StaticMethodId` from the static method ID `id`. The caller makes sure
// that `id` is a static method ID that the JVM gave, or 0.
pub unsafe function static_method_id_from_raw(id: usize): StaticMethodId {
  StaticMethodId { id: id }
}

// The raw value, for a call of the JVM.
pub function (s: StaticMethodId) raw(): usize {
  s.id
}

// The ID of a field of an object.
pub opaque struct FieldId { id: usize }

// A `FieldId` from the field ID `id`. The caller makes sure
// that `id` is a field ID that the JVM gave, or 0.
pub unsafe function field_id_from_raw(id: usize): FieldId {
  FieldId { id: id }
}

// The raw value, for a call of the JVM.
pub function (f: FieldId) raw(): usize {
  f.id
}

pub opaque struct StaticFieldId { id: usize }

// A `StaticFieldId` from the static field ID `id`. The caller makes sure
// that `id` is a static field ID that the JVM gave, or 0.
pub unsafe function static_field_id_from_raw(id: usize): StaticFieldId {
  StaticFieldId { id: id }
}

// The raw value, for a call of the JVM.
pub function (s: StaticFieldId) raw(): usize {
  s.id
}
```

### `2 function method_ptr(env: Env, index: i32): usize`

```fern
<<2 function method_ptr(env: Env, index: i32): usize>>=
function method_ptr(env: Env, index: i32): usize {
  unsafe {
    let table: usize = __load_ptr(env.ptr);
    return __load_ptr(table + (index * 8) as usize);
  }
}

function call0(env: Env, index: i32): usize {
  unsafe {
    return __c_call1(method_ptr(env, index), env.ptr);
  }
}

function call1(env: Env, index: i32, a0: usize): usize {
  unsafe {
    return __c_call2(method_ptr(env, index), env.ptr, a0);
  }
}

function call2(env: Env, index: i32, a0: usize, a1: usize): usize {
  unsafe {
    return __c_call3(method_ptr(env, index), env.ptr, a0, a1);
  }
}

function call3(env: Env, index: i32, a0: usize, a1: usize, a2: usize): usize {
  unsafe {
    return __c_call4(method_ptr(env, index), env.ptr, a0, a1, a2);
  }
}

function call4(env: Env, index: i32, a0: usize, a1: usize, a2: usize, a3: usize): usize {
  unsafe {
    return __c_call5(method_ptr(env, index), env.ptr, a0, a1, a2, a3);
  }
}

function call1_f32(env: Env, index: i32, a0: usize): f32 {
  unsafe {
    return __c_call2_f32(method_ptr(env, index), env.ptr, a0);
  }
}

function call1_f64(env: Env, index: i32, a0: usize): f64 {
  unsafe {
    return __c_call2_f64(method_ptr(env, index), env.ptr, a0);
  }
}

function call2_f32(env: Env, index: i32, a0: usize, a1: usize): f32 {
  unsafe {
    return __c_call3_f32(method_ptr(env, index), env.ptr, a0, a1);
  }
}

function call2_f64(env: Env, index: i32, a0: usize, a1: usize): f64 {
  unsafe {
    return __c_call3_f64(method_ptr(env, index), env.ptr, a0, a1);
  }
}

function call3_f32(env: Env, index: i32, a0: usize, a1: usize, a2: usize): f32 {
  unsafe {
    return __c_call4_f32(method_ptr(env, index), env.ptr, a0, a1, a2);
  }
}

function call3_f64(env: Env, index: i32, a0: usize, a1: usize, a2: usize): f64 {
  unsafe {
    return __c_call4_f64(method_ptr(env, index), env.ptr, a0, a1, a2);
  }
}

pub const FIND_CLASS: i32 = 6;

pub const GET_METHOD_ID: i32 = 33;

pub const GET_FIELD_ID: i32 = 94;

pub const GET_STATIC_METHOD_ID: i32 = 113;

pub const GET_STATIC_FIELD_ID: i32 = 144;

pub const NEW_STRING: i32 = 163;

pub const NEW_STRING_UTF: i32 = 167;

pub const GET_STRING_UTF_LENGTH: i32 = 168;

pub const GET_STRING_UTF_CHARS: i32 = 169;

pub const RELEASE_STRING_UTF_CHARS: i32 = 170;

// A buffer of `n` bytes for a call of C. Free it with free_buffer. Its
// allocation size is in the 8 bytes before the pointer.
pub function alloc_buffer(n: i32): usize {
  unsafe {
    let base: usize = __alloc(n + 8);
    __store_i64(base, (n + 8) as i64);
    return base + 8;
  }
}

function release_buffer(buf: usize): () {
  unsafe {
    let base: usize = buf - 8;
    __free(base, __load_i64(base) as i32);
  }
}

// Frees a buffer from cstr. The caller makes sure that `buf` is such a
// buffer and that no later code reads it.
pub unsafe function free_buffer(buf: usize): () {
  release_buffer(buf);
}

// Frees a jvalue array from jvalues or jvalue_alloc. Do not use `args`
// after this call.
pub function free_args(args: Args): () {
  release_buffer(args.ptr);
}

// A NUL-terminated copy of `s`. Free it with free_buffer.
pub function cstr(s: string): usize {
  unsafe {
    let n: i32 = s.len();
    let buf: usize = alloc_buffer(n + 4);
    let i = 0;
    while i + 4 <= n {
      let w: i32 = s[i] as i32 | s[i + 1] as i32 << 8 | s[i + 2] as i32 << 16 | s[i + 3] as i32 << 24;
      __store_i32(buf + i as usize, w);
      i += 4;
    }
    let base: i32 = i;
    let t = 0;
    let sh = 0;
    while i < n {
      t |= s[i] as i32 << sh;
      sh += 8;
      i += 1;
    }
    __store_i32(buf + base as usize, t);
    return buf;
  }
}

pub function get_version(env: Env): i32 {
  call0(env, 4) as i32
}

// The class with the JNI name `name`, such as "java/lang/String".
pub function find_class(env: Env, name: string): LocalClass {
  let n: usize = cstr(name);
  let clazz: usize = call1(env, FIND_CLASS, n);
  release_buffer(n);
  LocalClass { ref: clazz }
}

pub function get_object_class(env: Env, obj: Object): LocalClass {
  LocalClass { ref: call1(env, 31, obj.ref) }
}

// A method or field ID: the table entry `index` called with C copies of
// `name` and `sig`, which it frees after the call.
function member_id(env: Env, index: i32, clazz: usize, name: string, sig: string): usize {
  let n: usize = cstr(name);
  let g: usize = cstr(sig);
  let id: usize = call3(env, index, clazz, n, g);
  release_buffer(g);
  release_buffer(n);
  id
}

pub function get_method_id(env: Env, clazz: Class, name: string, sig: string): MethodId {
  MethodId { id: member_id(env, GET_METHOD_ID, clazz.ref, name, sig) }
}

pub function get_field_id(env: Env, clazz: Class, name: string, sig: string): FieldId {
  FieldId { id: member_id(env, GET_FIELD_ID, clazz.ref, name, sig) }
}

pub function get_static_method_id(env: Env, clazz: Class, name: string, sig: string): StaticMethodId {
  StaticMethodId { id: member_id(env, GET_STATIC_METHOD_ID, clazz.ref, name, sig) }
}

pub function get_static_field_id(env: Env, clazz: Class, name: string, sig: string): StaticFieldId {
  StaticFieldId { id: member_id(env, GET_STATIC_FIELD_ID, clazz.ref, name, sig) }
}

// A Java string from the modified UTF-8 text at the address `bytes`. The
// caller makes sure that `bytes` is the address of such a text with a NUL
// at its end.
pub unsafe function new_string_utf(env: Env, bytes: usize): Local {
  Local { ref: call1(env, NEW_STRING_UTF, bytes) }
}

// The code point at byte `i` of `s`, and the number of bytes it takes. A
// byte that does not start a whole character is U+FFFD, and takes one byte.
function next_char(s: string, i: i32): (i32, i32) {
  let b = s[i] as i32;
  if b < 128 {
    return (b, 1);
  }
  let k = 1;
  let c = 0;
  if b >= 240 && b < 248 {
    k = 4;
    c = b & 7;
  } else if b >= 224 && b < 240 {
    k = 3;
    c = b & 15;
  } else if b >= 192 && b < 224 {
    k = 2;
    c = b & 31;
  }
  if k == 1 || i + k > s.len() {
    return (65533, 1);
  }
  for j in 1..k {
    let t = s[i + j] as i32;
    if t < 128 || t >= 192 {
      return (65533, 1);
    }
    c = c << 6 | t & 63;
  }
  (c, k)
}

// Writes UTF-16 unit `u` at index `n` of the buffer `units`, in native byte
// order, which is little-endian on every Android ABI.
function put_unit(units: usize, n: i32, u: i32): () {
  unsafe {
    __store_u8(units + (2 * n) as usize, u & 255);
    __store_u8(units + (2 * n + 1) as usize, u >> 8 & 255);
  }
}

// A Java string with the contents of `s`. It goes to NewString as UTF-16, so
// a NUL and a character above U+FFFF keep their meaning: NewStringUTF takes
// modified UTF-8, which spells both differently from Fern. The temporary
// buffer is freed.
pub function new_string(env: Env, s: string): Local {
  unsafe {
    let units: usize = alloc_buffer(2 * s.len() + 2);
    let n = 0;
    let i = 0;
    while i < s.len() {
      let (c, used) = next_char(s, i);
      i += used;
      if c >= 65536 {
        put_unit(units, n, 55296 + (c - 65536 >> 10));
        put_unit(units, n + 1, 56320 + (c - 65536 & 1023));
        n += 2;
      } else {
        put_unit(units, n, c);
        n += 1;
      }
    }
    let jstr: usize = call2(env, NEW_STRING, units, n as usize);
    release_buffer(units);
    return Local { ref: jstr };
  }
}
```

### `3 pub function get_string_utf_length(env: Env, jstr: Object): i32`

```fern
<<3 pub function get_string_utf_length(env: Env, jstr: Object): i32>>=
pub function get_string_utf_length(env: Env, jstr: Object): i32 {
  call1(env, GET_STRING_UTF_LENGTH, jstr.ref) as i32
}

// The caller makes sure that `is_copy` is 0 or the address of one byte.
pub unsafe function get_string_utf_chars(env: Env, jstr: Object, is_copy: usize): usize {
  call2(env, GET_STRING_UTF_CHARS, jstr.ref, is_copy)
}

// The caller makes sure that `chars` is a result of get_string_utf_chars
// for `jstr`, and that no later code reads it.
pub unsafe function release_string_utf_chars(env: Env, jstr: Object, chars: usize): usize {
  call2(env, RELEASE_STRING_UTF_CHARS, jstr.ref, chars)
}

pub function throw(env: Env, throwable: Object): i32 {
  call1(env, 13, throwable.ref) as i32
}

pub function throw_new(env: Env, clazz: Class, message: string): i32 {
  let m: usize = cstr(message);
  let r = call2(env, 14, clazz.ref, m) as i32;
  release_buffer(m);
  r
}

pub function exception_occurred(env: Env): Local {
  Local { ref: call0(env, 15) }
}

pub function exception_describe(env: Env): usize {
  call0(env, 16)
}

pub function exception_clear(env: Env): usize {
  call0(env, 17)
}

// Clears a pending exception and releases the local throwable reference
// returned by ExceptionOccurred.
function clear_if_thrown(env: Env): bool {
  let thrown = exception_occurred(env);
  if thrown.is_null() {
    return false;
  }
  exception_clear(env);
  delete_local_ref(env, thrown);
  true
}

pub function new_global_ref(env: Env, obj: Object): Global {
  Global { ref: call1(env, 21, obj.ref) }
}

pub function delete_global_ref(env: Env, g: Global): usize {
  call1(env, 22, g.ref)
}

pub function new_global_class(env: Env, clazz: Class): GlobalClass {
  GlobalClass { ref: call1(env, 21, clazz.ref) }
}

pub function delete_global_class(env: Env, g: GlobalClass): usize {
  call1(env, 22, g.ref)
}

pub function delete_local_ref(env: Env, l: Local): usize {
  call1(env, 23, l.ref)
}

pub function delete_local_class(env: Env, l: LocalClass): usize {
  call1(env, 23, l.ref)
}

pub function new_local_ref(env: Env, obj: Object): Local {
  Local { ref: call1(env, 25, obj.ref) }
}

// A weak global reference does not keep its object. IsSameObject with the
// Java null is true for one after the collector took the object.
pub function new_weak_global_ref(env: Env, obj: Object): WeakGlobal {
  WeakGlobal { ref: call1(env, 226, obj.ref) }
}

pub function delete_weak_global_ref(env: Env, w: WeakGlobal): usize {
  call1(env, 227, w.ref)
}

// Starts a frame with room for `capacity` local references. It is false,
// with the exception cleared, when the VM has no memory for the frame.
pub function push_local_frame(env: Env, capacity: i32): bool {
  if call1(env, 19, capacity as usize) as i32 != 0 {
    exception_clear(env);
    return false;
  }
  true
}

// Ends the frame of `push_local_frame` and deletes each of its local
// references. The result is a local reference to `keep` in the frame
// below, or null when `keep` is null.
pub function pop_local_frame(env: Env, keep: Object): Local {
  Local { ref: call1(env, 20, keep.ref) }
}

pub function get_superclass(env: Env, clazz: Class): LocalClass {
  LocalClass { ref: call1(env, 10, clazz.ref) }
}

pub function is_assignable_from(env: Env, sub: Class, sup: Class): i32 {
  (call2(env, 11, sub.ref, sup.ref) & 255 as usize) as i32
}

pub function is_same_object(env: Env, a: Object, b: Object): i32 {
  (call2(env, 24, a.ref, b.ref) & 255 as usize) as i32
}

pub function alloc_object(env: Env, clazz: Class): Local {
  Local { ref: call1(env, 27, clazz.ref) }
}

pub function is_instance_of(env: Env, obj: Object, clazz: Class): i32 {
  (call2(env, 32, obj.ref, clazz.ref) & 255 as usize) as i32
}

pub unsafe function get_float_field(env: Env, obj: Object, field: FieldId): f32 {
  call2_f32(env, 102, obj.ref, field.id)
}

pub unsafe function get_double_field(env: Env, obj: Object, field: FieldId): f64 {
  call2_f64(env, 103, obj.ref, field.id)
}

pub unsafe function set_float_field(env: Env, obj: Object, field: FieldId, value: f32): () {
  call_with_float(env, 111, obj.ref, field.id, f32_bits(value) as i64);
}

pub unsafe function set_double_field(env: Env, obj: Object, field: FieldId, value: f64): () {
  call_with_float(env, 112, obj.ref, field.id, f64_bits(value));
}

pub unsafe function set_static_float_field(env: Env, clazz: Class, field: StaticFieldId, value: f32): () {
  call_with_float(env, 161, clazz.ref, field.id, f32_bits(value) as i64);
}

pub unsafe function set_static_double_field(env: Env, clazz: Class, field: StaticFieldId, value: f64): () {
  call_with_float(env, 162, clazz.ref, field.id, f64_bits(value));
}

// Calls the table entry `index` with env, a0 and a1 in the first integer
// registers and the float `bits` in the first vector register.
function call_with_float(env: Env, index: i32, a0: usize, a1: usize, bits: i64): () {
  unsafe {
    let ints: usize = __alloc(128);
    let floats: usize = __alloc(80);
    __store_i64(ints, env.ptr as i64);
    __store_i64(ints + 8 as usize, a0 as i64);
    __store_i64(ints + 16 as usize, a1 as i64);
    __store_i64(floats, bits);
    let ignored: usize = __c_callv(method_ptr(env, index), ints, floats, 0);
    __free(ints, 128);
    __free(floats, 80);
  }
}
```

### `4 pub function get_static_int_field(env: Env, clazz: Class, field: StaticFieldId): i32`

```fern
<<4 pub function get_static_int_field(env: Env, clazz: Class, field: StaticFieldId): i32>>=
pub unsafe function get_static_float_field(env: Env, clazz: Class, field: StaticFieldId): f32 {
  call2_f32(env, 152, clazz.ref, field.id)
}

pub unsafe function get_static_double_field(env: Env, clazz: Class, field: StaticFieldId): f64 {
  call2_f64(env, 153, clazz.ref, field.id)
}

// A new array of `n` references of class `clazz`, each set to `init`.
pub function new_object_array(env: Env, n: i32, clazz: Class, init: Object): Local {
  Local { ref: call3(env, 172, n as usize, clazz.ref, init.ref) }
}

pub function set_object_array_element(env: Env, array: Object, index: i32, value: Object): usize {
  call3(env, 174, array.ref, index as usize, value.ref)
}

// A String[] of `items`. The local references of the strings are deleted.
pub function string_array(env: Env, items: string[]): Local {
  let class = find_class(env, "java/lang/String");
  let array = new_object_array(env, items.len(), class.borrow(), null());
  delete_local_class(env, class);
  for k in 0..items.len() {
    let s = new_string(env, items[k]);
    set_object_array_element(env, array.object(), k, s.object());
    delete_local_ref(env, s);
  }
  array
}

pub function get_array_length(env: Env, array: Object): i32 {
  call1(env, 171, array.ref) as i32
}

pub function get_object_array_element(env: Env, array: Object, index: i32): Local {
  Local { ref: call2(env, 173, array.ref, index as usize) }
}

// A new byte[] of `n` zeros.
pub function new_byte_array(env: Env, n: i32): Local {
  Local { ref: call1(env, 176, n as usize) }
}

// Puts the bytes `values` in `array` from the index `start`.
pub function set_byte_array_region(env: Env, array: Object, start: i32, values: [u8]): () {
  // SetByteArrayRegion copies from the bytes during the call.
  unsafe {
    let done: usize = call4(env, 208, array.ref, start as usize, values.len() as usize, __bytes_data(values));
  }
}

// The `n` bytes of `array` from the index `start`.
pub function byte_array_region(env: Env, array: Object, start: i32, n: i32): u8[] {
  let out = __alloc_u8(n);
  unsafe {
    let done: usize = call4(env, 200, array.ref, start as usize, n as usize, __bytes_data(out));
  }
  out
}

// A new int[] of `n` zeros.
pub function new_int_array(env: Env, n: i32): Local {
  Local { ref: call1(env, 179, n as usize) }
}

// The `n` ints of `array` from the index `start`.
pub function int_array_region(env: Env, array: Object, start: i32, n: i32): i32[] {
  unsafe {
    let buf: usize = alloc_buffer(4 * n + 4);
    let done: usize = call4(env, 203, array.ref, start as usize, n as usize, buf);
    let out: i32[] = [];
    for k in 0..n {
      out = out.append(__load_i32(buf + (4 * k) as usize));
    }
    release_buffer(buf);
    return out;
  }
}

// A new long[] of `n` zeros.
pub function new_long_array(env: Env, n: i32): Local {
  Local { ref: call1(env, 180, n as usize) }
}

// Puts the longs `values` in `array` from the index `start`.
pub function set_long_array_region(env: Env, array: Object, start: i32, values: [i64]): () {
  unsafe {
    let buf: usize = alloc_buffer(8 * values.len() + 8);
    for k in 0..values.len() {
      __store_i64(buf + (8 * k) as usize, values[k]);
    }
    let done: usize = call4(env, 212, array.ref, start as usize, values.len() as usize, buf);
    release_buffer(buf);
  }
}

// A new float[] of `n` zeros.
pub function new_float_array(env: Env, n: i32): Local {
  Local { ref: call1(env, 181, n as usize) }
}

// The `n` floats of `array` from the index `start`.
pub function float_array_region(env: Env, array: Object, start: i32, n: i32): f32[] {
  unsafe {
    let buf: usize = alloc_buffer(4 * n + 4);
    let done: usize = call4(env, 205, array.ref, start as usize, n as usize, buf);
    let out: f32[] = [];
    for k in 0..n {
      out = out.append(f32_from_bits(__load_i32(buf + (4 * k) as usize)));
    }
    release_buffer(buf);
    return out;
  }
}

// Puts the ints `values` in `array` from the index `start`.
pub function set_int_array_region(env: Env, array: Object, start: i32, values: [i32]): () {
  unsafe {
    let buf: usize = alloc_buffer(4 * values.len() + 4);
    for k in 0..values.len() {
      __store_i32(buf + (4 * k) as usize, values[k]);
    }
    let done: usize = call4(env, 211, array.ref, start as usize, values.len() as usize, buf);
    release_buffer(buf);
  }
}

// One argument of a Java method. `Int` is also the argument of a byte, a
// short or a char parameter.
pub enum Value {
  Ref(Object),
  Bool(bool),
  Int(i32),
  Long(i64),
  Float(f32),
  Double(f64),
}

// A jvalue array of `values`. Free it with free_args.
pub function jvalues(values: Value[]): Args {
  let args = jvalue_alloc(values.len());
  for i in 0..values.len() {
    match values[i] {
      Ref(o) => {
        jvalue_set_object(args, i, o);
      },
      Bool(b) => {
        jvalue_set_int(args, i, jbool(b));
      },
      Int(n) => {
        jvalue_set_int(args, i, n as usize);
      },
      Long(n) => {
        jvalue_set_long(args, i, n);
      },
      Float(x) => {
        jvalue_set_f32(args, i, x);
      },
      Double(x) => {
        jvalue_set_f64(args, i, x);
      }
    }
  }
  args
}

// The address of the jvalue array.
pub function (a: Args) raw(): usize {
  a.ptr
}

// The jvalue array of a call with no argument. It needs no free_args.
pub function no_args(): Args {
  Args { ptr: 0 as usize }
}

// A jvalue array of `n` zeros. Free it with free_args.
pub function jvalue_alloc(n: i32): Args {
  unsafe {
    let buf: usize = alloc_buffer(n * 8);
    let i = 0;
    while i < n {
      __store_i64(buf + (i * 8) as usize, 0 as i64);
      i += 1;
    }
    return Args { ptr: buf };
  }
}

pub function jvalue_set_int(args: Args, idx: i32, v: usize): Args {
  unsafe {
    __store_i64(args.ptr + (idx * 8) as usize, v as i64);
    return args;
  }
}

// Puts the object `o` in the place `idx` of `args`.
pub function jvalue_set_object(args: Args, idx: i32, o: Object): Args {
  unsafe {
    __store_i64(args.ptr + (idx * 8) as usize, o.ref as i64);
    return args;
  }
}

pub function jvalue_set_long(args: Args, idx: i32, v: i64): Args {
  unsafe {
    __store_i64(args.ptr + (idx * 8) as usize, v);
    return args;
  }
}

pub function jvalue_set_f32(args: Args, idx: i32, x: f32): Args {
  unsafe {
    __store_i32(args.ptr + (idx * 8) as usize, f32_bits(x));
    return args;
  }
}

pub function jvalue_set_f64(args: Args, idx: i32, d: f64): Args {
  unsafe {
    __store_i64(args.ptr + (idx * 8) as usize, f64_bits(d));
    return args;
  }
}

// The functions from here that take the ID of a method compare nothing with
// its signature. The caller makes sure that the method belongs to the class
// of the object, that `args` has the values that it takes, and that the
// function is the one for its result. `call_object` and its family compare
// all of this.

// A new object of `clazz`, made by the constructor `ctor` with the jvalue
// array `args`.
pub unsafe function new_object_a(env: Env, clazz: Class, ctor: MethodId, args: Args): Local {
  Local { ref: call3(env, 30, clazz.ref, ctor.id, args.ptr) }
}

pub unsafe function call_object_method_a(env: Env, obj: Object, method: MethodId, args: Args): Local {
  Local { ref: call3(env, 36, obj.ref, method.id, args.ptr) }
}

pub unsafe function call_boolean_method_a(env: Env, obj: Object, method: MethodId, args: Args): i32 {
  (call3(env, 39, obj.ref, method.id, args.ptr) & 255 as usize) as i32
}

pub unsafe function call_int_method_a(env: Env, obj: Object, method: MethodId, args: Args): i32 {
  call3(env, 51, obj.ref, method.id, args.ptr) as i32
}

pub unsafe function call_long_method_a(env: Env, obj: Object, method: MethodId, args: Args): usize {
  call3(env, 54, obj.ref, method.id, args.ptr)
}

pub unsafe function call_float_method_a(env: Env, obj: Object, method: MethodId, args: Args): f32 {
  call3_f32(env, 57, obj.ref, method.id, args.ptr)
}

pub unsafe function call_double_method_a(env: Env, obj: Object, method: MethodId, args: Args): f64 {
  call3_f64(env, 60, obj.ref, method.id, args.ptr)
}

pub unsafe function call_void_method_a(env: Env, obj: Object, method: MethodId, args: Args): usize {
  call3(env, 63, obj.ref, method.id, args.ptr)
}

pub unsafe function call_static_object_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): Local {
  Local { ref: call3(env, 116, clazz.ref, method.id, args.ptr) }
}

// Calls the void method `method` of the class `clazz` on `obj`, with no
// virtual dispatch: an override in a subclass calls the method that it
// replaces, as `super` does in Java.
pub unsafe function call_nonvirtual_void_method_a(env: Env, obj: Object, clazz: Class, method: MethodId, args: Args): usize {
  call4(env, 93, obj.ref, clazz.ref, method.id, args.ptr)
}

// Enters the monitor of `obj`. The result is 0 when the thread has it.
pub function monitor_enter(env: Env, obj: Object): i32 {
  call1(env, 217, obj.ref) as i32
}

// Leaves the monitor of `obj`. The result is 0 when the thread had it.
pub function monitor_exit(env: Env, obj: Object): i32 {
  call1(env, 218, obj.ref) as i32
}

// The JavaVM of the JNIEnv `env`, or a null one.
pub function java_vm(env: Env): JavaVm {
  unsafe {
    let buf: usize = alloc_buffer(8);
    __store_i64(buf, 0i64);
    let failed: usize = call1(env, 219, buf);
    let vm: usize = __load_ptr(buf);
    release_buffer(buf);
    return JavaVm { ptr: vm };
  }
}

// The JNIEnv of this thread in the JavaVM `vm`, or None when the thread is
// not attached to it.
pub function thread_env(vm: JavaVm): Option[Env] {
  unsafe {
    let buf: usize = alloc_buffer(8);
    __store_i64(buf, 0i64);
    // GetEnv of JNIInvokeInterface, with JNI_VERSION_1_6.
    let get_env: usize = __load_ptr(__load_ptr(vm.ptr) as usize + 48 as usize);
    let status: usize = __c_call3(get_env, vm.ptr, buf, 65542 as usize);
    let env: usize = __load_ptr(buf);
    release_buffer(buf);
    if env == 0 as usize {
      return None;
    }
    return Some(Env { ptr: env });
  }
}

pub unsafe function call_static_int_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): i32 {
  call3(env, 131, clazz.ref, method.id, args.ptr) as i32
}

pub unsafe function call_static_boolean_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): i32 {
  (call3(env, 119, clazz.ref, method.id, args.ptr) & 255 as usize) as i32
}

pub unsafe function call_static_long_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): usize {
  call3(env, 134, clazz.ref, method.id, args.ptr)
}

pub unsafe function call_static_float_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): f32 {
  call3_f32(env, 137, clazz.ref, method.id, args.ptr)
}

pub unsafe function call_static_double_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): f64 {
  call3_f64(env, 140, clazz.ref, method.id, args.ptr)
}

pub unsafe function call_static_void_method_a(env: Env, clazz: Class, method: StaticMethodId, args: Args): usize {
  call3(env, 143, clazz.ref, method.id, args.ptr)
}

// True when a parameter whose type starts with the letter `c` takes `v`.
function takes(c: u8, v: Value): bool {
  match v {
    Ref(_) => c == b'L' || c == b'[',
    Bool(_) => c == b'Z',
    Int(_) => c == b'I' || c == b'B' || c == b'S' || c == b'C',
    Long(_) => c == b'J',
    Float(_) => c == b'F',
    Double(_) => c == b'D',
  }
}

// The place after the type that starts at `at` in the signature `sig`.
function after_type(sig: string, at: i32): i32 {
  let i = at;
  while i < sig.len() && sig[i] == b'[' {
    i += 1;
  }
  if i < sig.len() && sig[i] == b'L' {
    while i < sig.len() && sig[i] != b';' {
      i += 1;
    }
  }
  i + 1
}

// True when a method with the signature `sig` takes `values`, and the type
// of its result starts with a letter of `results`.
function fits(sig: string, values: Value[], results: string): bool {
  if !sig.starts_with("(") {
    return false;
  }
  let at = 1;
  for v in values {
    if at >= sig.len() || !takes(sig[at], v) {
      return false;
    }
    at = after_type(sig, at);
  }
  if at + 1 >= sig.len() || sig[at] != b')' {
    return false;
  }
  for r in results.bytes() {
    if r == sig[at + 1] {
      return true;
    }
  }
  false
}

// The kinds of `values`, for a message.
function kinds(values: Value[]): string {
  let out: string[] = [];
  for v in values {
    out = out.append(match v {
      Ref(_) => "object",
      Bool(_) => "boolean",
      Int(_) => "int",
      Long(_) => "long",
      Float(_) => "float",
      Double(_) => "double",
    });
  }
  "(" + out.join(", ") + ")"
}

// Throws an IllegalArgumentException with the message `text`.
function refuse(env: Env, text: string): () {
  let class = find_class(env, "java/lang/IllegalArgumentException");
  throw_new(env, class.borrow(), text);
  delete_local_class(env, class);
}

// A method that takes the arguments in `args`.
struct Ready { method: usize, args: Args }

// Finds the method `name` of `clazz` for a call with `values`. `lookup` is
// the entry of the table that finds it. None leaves an exception pending:
// that of the lookup, or an IllegalArgumentException when `sig` does not fit
// `values` and `results`.
function ready(env: Env, lookup: i32, clazz: Class, name: string, sig: string, results: string, values: Value[]): Option[Ready] {
  if !fits(sig, values, results) {
    refuse(env, name + sig + " does not fit the call: the arguments are " + kinds(values) + ", and the result type must start with one of " + results);
    return None;
  }
  let method = member_id(env, lookup, clazz.ref, name, sig);
  if method == 0 as usize {
    return None;
  }
  Some(Ready { method: method, args: jvalues(values) })
}

// Calls the method `name` of `obj` through the entry `index` of the table.
function call_entry(env: Env, index: i32, results: string, obj: Object, name: string, sig: string, values: Value[]): usize {
  let class = get_object_class(env, obj);
  let got = 0 as usize;
  if let Some(r) = ready(env, GET_METHOD_ID, class.borrow(), name, sig, results, values) {
    got = call3(env, index, obj.ref, r.method, r.args.ptr);
    free_args(r.args);
  }
  delete_local_class(env, class);
  got
}

// Calls the static method `name` of `clazz` through the entry `index`.
function call_static_entry(env: Env, index: i32, results: string, clazz: Class, name: string, sig: string, values: Value[]): usize {
  let Some(r) = ready(env, GET_STATIC_METHOD_ID, clazz, name, sig, results, values) else {
    return 0 as usize;
  };
  let got = call3(env, index, clazz.ref, r.method, r.args.ptr);
  free_args(r.args);
  got
}

// The functions from here find a method by its name and its signature `sig`.
// They compare the kinds of `values` and the kind of the result with `sig`.
// A call that does not fit throws an IllegalArgumentException in place of
// the call. After an exception, the result is null, false or 0. The
// exception stays pending, but `call_void` and `call_super` clear it.

// Calls the object method `name` of `obj` and gives its result.
pub function call_object(env: Env, obj: Object, name: string, sig: string, values: Value[]): Local {
  Local { ref: call_entry(env, 36, "L[", obj, name, sig, values) }
}

pub function call_boolean(env: Env, obj: Object, name: string, sig: string, values: Value[]): bool {
  (call_entry(env, 39, "Z", obj, name, sig, values) & 255 as usize) != 0 as usize
}

pub function call_char(env: Env, obj: Object, name: string, sig: string, values: Value[]): i32 {
  (call_entry(env, 45, "C", obj, name, sig, values) & 65535 as usize) as i32
}

pub function call_int(env: Env, obj: Object, name: string, sig: string, values: Value[]): i32 {
  call_entry(env, 51, "I", obj, name, sig, values) as i32
}

pub function call_long(env: Env, obj: Object, name: string, sig: string, values: Value[]): i64 {
  call_entry(env, 54, "J", obj, name, sig, values) as i64
}

pub function call_float(env: Env, obj: Object, name: string, sig: string, values: Value[]): f32 {
  let class = get_object_class(env, obj);
  let got = 0.0f32;
  if let Some(r) = ready(env, GET_METHOD_ID, class.borrow(), name, sig, "F", values) {
    got = call3_f32(env, 57, obj.ref, r.method, r.args.ptr);
    free_args(r.args);
  }
  delete_local_class(env, class);
  got
}

pub function call_double(env: Env, obj: Object, name: string, sig: string, values: Value[]): f64 {
  let class = get_object_class(env, obj);
  let got = 0.0;
  if let Some(r) = ready(env, GET_METHOD_ID, class.borrow(), name, sig, "D", values) {
    got = call3_f64(env, 60, obj.ref, r.method, r.args.ptr);
    free_args(r.args);
  }
  delete_local_class(env, class);
  got
}

// Calls the void method `name` of `obj`. It is false, and it clears the
// exception, when the method throws. The log has the exception of a call
// that does not fit, and that of a method that `obj` does not have.
pub function call_void(env: Env, obj: Object, name: string, sig: string, values: Value[]): bool {
  let class = get_object_class(env, obj);
  let done = call_void_of(env, obj, class.borrow(), true, name, sig, values);
  delete_local_class(env, class);
  done
}

// Calls the void method `name` of the class `clazz` on `obj`, as `super`
// does in Java. The result is that of `call_void`.
pub function call_super(env: Env, obj: Object, clazz: Class, name: string, sig: string, values: Value[]): bool {
  call_void_of(env, obj, clazz, false, name, sig, values)
}

function call_void_of(env: Env, obj: Object, clazz: Class, is_virtual: bool, name: string, sig: string, values: Value[]): bool {
  let Some(r) = ready(env, GET_METHOD_ID, clazz, name, sig, "V", values) else {
    exception_describe(env);
    clear_if_thrown(env);
    return false;
  };
  if is_virtual {
    call3(env, 63, obj.ref, r.method, r.args.ptr);
  } else {
    call4(env, 93, obj.ref, clazz.ref, r.method, r.args.ptr);
  }
  free_args(r.args);
  !clear_if_thrown(env)
}

// A new object of `clazz`, made by the constructor with the signature `sig`.
pub function new_object(env: Env, clazz: Class, sig: string, values: Value[]): Local {
  let Some(r) = ready(env, GET_METHOD_ID, clazz, "<init>", sig, "V", values) else {
    return Local { ref: 0 as usize };
  };
  let made = call3(env, 30, clazz.ref, r.method, r.args.ptr);
  free_args(r.args);
  Local { ref: made }
}

// Calls the static object method `name` of `clazz` and gives its result.
pub function call_static_object(env: Env, clazz: Class, name: string, sig: string, values: Value[]): Local {
  Local { ref: call_static_entry(env, 116, "L[", clazz, name, sig, values) }
}

pub function call_static_boolean(env: Env, clazz: Class, name: string, sig: string, values: Value[]): bool {
  (call_static_entry(env, 119, "Z", clazz, name, sig, values) & 255 as usize) != 0 as usize
}

pub function call_static_int(env: Env, clazz: Class, name: string, sig: string, values: Value[]): i32 {
  call_static_entry(env, 131, "I", clazz, name, sig, values) as i32
}

pub function call_static_long(env: Env, clazz: Class, name: string, sig: string, values: Value[]): i64 {
  call_static_entry(env, 134, "J", clazz, name, sig, values) as i64
}

// The functions from here find a field by its name and its type. After an
// exception, such as that of a field that the class does not have, the
// result is null, false or 0, and the exception stays pending. But
// `set_field` and `set_static_field` clear it.

// Reads the field `name` of `target` through the entry `index`. `clazz` is
// the class that has the field, and `lookup` the entry that finds it.
function read_named(env: Env, index: i32, target: usize, lookup: i32, clazz: Class, name: string, sig: string): usize {
  let id = member_id(env, lookup, clazz.ref, name, sig);
  if id == 0 as usize {
    return 0 as usize;
  }
  call2(env, index, target, id)
}

// Reads the field `name` of `obj`. `place` is the place of its kind in
// `RESULTS`.
function read_of_object(env: Env, place: i32, obj: Object, name: string, sig: string): usize {
  let class = get_object_class(env, obj);
  let got = read_named(env, GET_FIELD + place, obj.ref, GET_FIELD_ID, class.borrow(), name, sig);
  delete_local_class(env, class);
  got
}

function read_of_class(env: Env, place: i32, clazz: Class, name: string, sig: string): usize {
  read_named(env, GET_STATIC_FIELD + place, clazz.ref, GET_STATIC_FIELD_ID, clazz, name, sig)
}

// True when `sig` is the type of an object or an array. If not, it throws.
function is_object_type(env: Env, name: string, sig: string): bool {
  if sig.starts_with("L") || sig.starts_with("[") {
    return true;
  }
  refuse(env, "the type " + sig + " of the field " + name + " is not that of an object");
  false
}

// The object in the field `name` of `obj`. `sig` is the type of the field.
pub function object_field(env: Env, obj: Object, name: string, sig: string): Local {
  if !is_object_type(env, name, sig) {
    return Local { ref: 0 as usize };
  }
  Local { ref: read_of_object(env, 0, obj, name, sig) }
}

pub function boolean_field(env: Env, obj: Object, name: string): bool {
  (read_of_object(env, 1, obj, name, "Z") & 255 as usize) != 0 as usize
}

pub function int_field(env: Env, obj: Object, name: string): i32 {
  read_of_object(env, 5, obj, name, "I") as i32
}

pub function long_field(env: Env, obj: Object, name: string): i64 {
  read_of_object(env, 6, obj, name, "J") as i64
}

pub function float_field(env: Env, obj: Object, name: string): f32 {
  let class = get_object_class(env, obj);
  let id = member_id(env, GET_FIELD_ID, class.ref, name, "F");
  delete_local_class(env, class);
  if id == 0 as usize { 0.0f32 } else { call2_f32(env, GET_FIELD + 7, obj.ref, id) }
}

pub function double_field(env: Env, obj: Object, name: string): f64 {
  let class = get_object_class(env, obj);
  let id = member_id(env, GET_FIELD_ID, class.ref, name, "D");
  delete_local_class(env, class);
  if id == 0 as usize { 0.0 } else { call2_f64(env, GET_FIELD + 8, obj.ref, id) }
}

// The object in the static field `name` of `clazz`, of the type `sig`.
pub function static_object_field(env: Env, clazz: Class, name: string, sig: string): Local {
  if !is_object_type(env, name, sig) {
    return Local { ref: 0 as usize };
  }
  Local { ref: read_of_class(env, 0, clazz, name, sig) }
}

pub function static_int_field(env: Env, clazz: Class, name: string): i32 {
  read_of_class(env, 5, clazz, name, "I") as i32
}

pub function static_long_field(env: Env, clazz: Class, name: string): i64 {
  read_of_class(env, 6, clazz, name, "J") as i64
}

// The place in `RESULTS` of the type that starts with the letter `c`. An
// array is an object.
function place_of(c: u8): i32 {
  for i in 0..RESULTS.len() {
    if RESULTS[i] == c {
      return i;
    }
  }
  0
}

// Writes `value` to the field `name` of `target`, of the type `sig`, as
// `set_field` tells. `first` is the entry of the setter for an object.
function write_named(env: Env, first: i32, target: usize, lookup: i32, clazz: Class, name: string, sig: string, value: Value): bool {
  let id = 0 as usize;
  if sig.len() > 0 && takes(sig[0], value) {
    id = member_id(env, lookup, clazz.ref, name, sig);
  } else {
    refuse(env, "the field " + name + " of the type " + sig + " does not take the value " + kinds([value]));
  }
  if id == 0 as usize {
    exception_describe(env);
    clear_if_thrown(env);
    return false;
  }
  let index = first + place_of(sig[0]);
  match value {
    Ref(o) => {
      call3(env, index, target, id, o.ref);
    },
    Bool(b) => {
      call3(env, index, target, id, jbool(b));
    },
    Int(n) => {
      call3(env, index, target, id, n as usize);
    },
    Long(n) => {
      call3(env, index, target, id, n as usize);
    },
    Float(x) => {
      call_with_float(env, index, target, id, f32_bits(x) as i64);
    },
    Double(x) => {
      call_with_float(env, index, target, id, f64_bits(x));
    }
  }
  true
}

// Writes `value` to the field `name` of `obj`. `sig` is the type of the
// field. It is false, and it clears the exception, when the value does not
// fit that type or `obj` has no such field. The log then has the exception.
pub function set_field(env: Env, obj: Object, name: string, sig: string, value: Value): bool {
  let class = get_object_class(env, obj);
  let done = write_named(env, SET_FIELD, obj.ref, GET_FIELD_ID, class.borrow(), name, sig, value);
  delete_local_class(env, class);
  done
}

// Writes `value` to the static field `name` of `clazz`, as `set_field` does.
pub function set_static_field(env: Env, clazz: Class, name: string, sig: string, value: Value): bool {
  write_named(env, SET_STATIC_FIELD, clazz.ref, GET_STATIC_FIELD_ID, clazz, name, sig, value)
}

// The class `name`, in the Java form "a.b.C", loaded through the class
// loader of `obj`. On Android, the classes of an app load only this way
// from a thread that native code started.
pub function load_class(env: Env, obj: Object, name: string): LocalClass {
  let loader = call_object(env, obj, "getClassLoader", "()Ljava/lang/ClassLoader;", []);
  let jname = new_string(env, name);
  let class = call_object(env, loader.object(), "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;", [Ref(jname.object())]);
  delete_local_ref(env, jname);
  delete_local_ref(env, loader);
  LocalClass { ref: class.ref }
}

// The text of the Java string `jstr`, or "" for null. An unpaired
// UTF-16 surrogate becomes U+FFFD.
pub function string_of(env: Env, jstr: Object): string {
  if jstr.ref == 0 as usize {
    return "";
  }
  let n: i32 = get_string_utf_length(env, jstr);
  let chars: usize = unsafe { get_string_utf_chars(env, jstr, 0 as usize) };
  if chars == 0 as usize {
    return "";
  }
  // Only C0 (NUL) and ED (a possible surrogate) need a second pass.
  let modified = false;
  let bytes: u8[] = [];
  unsafe {
    for i in 0..n {
      let byte = __load_u8(chars + i as usize) as u8;
      bytes = bytes.append(byte);
      modified = modified || byte == 0xc0 as u8 || byte == 0xed as u8;
    }
  }
  let released: usize = unsafe { release_string_utf_chars(env, jstr, chars) };
  if modified {
    bytes = utf8.normalize_modified(bytes, true);
  }
  utf8.from_bytes_lossy(bytes)
}
```

### `typed calls`

The bindings that `std/jni/bind` writes use these functions. A JNI function that calls a method has one entry in the table for each kind of result. The entries of one group are 3 apart, in the order of `RESULTS`. `CALL_METHOD` is the first entry for a method of an object. `CALL_STATIC` is the first entry for a static method. The entries that read a field are 1 apart, in the same order with no `V`.

```fern
<<typed calls>>=
// A Java object of a class that has no Fern type of its own.
pub opaque struct Object { ref: usize }

// An `Object` from the object reference `ref`. The caller makes sure
// that `ref` is a live reference to an object, or 0.
pub unsafe function object_from_raw(ref: usize): Object {
  Object { ref: ref }
}

// The raw value, for a call of the JVM.
pub function (o: Object) raw(): usize {
  o.ref
}

// The Java value null.
pub function null(): Object {
  Object { ref: 0 as usize }
}

// A jvalue array: the arguments of one call of a Java method.
pub opaque struct Args { ptr: usize }

// The local reference for `delete_local_ref`. Use it only for an object
// that a call gave to this program, not for an argument of a native method.
pub function (x: Object) local(): Local {
  Local { ref: x.ref }
}

// True for the Java value null.
pub function (x: Object) is_null(): bool {
  x.ref == 0 as usize
}

// The exception that a Java method threw. `text` is the result of its
// toString method. Then, for each cause of the exception, it has
// ": caused by " and the result of the toString method of the cause. It
// has no cause that the text before it contains, and at most 4 causes.
pub struct JavaError { text: string }

const MAX_CAUSES: i32 = 4;

impl error.Error for JavaError {}

impl cmp.Display for JavaError {}

pub function (e: JavaError) message(): string {
  "java: " + e.text
}

pub function (e: JavaError) to_string(): string {
  e.message()
}

// The letters of the kinds of result, in the order of the JNI table: an
// object, then the primitive types, then void.
pub const RESULTS: string = "LZBCSIJFDV";

// The entry of CallObjectMethodA.
const CALL_METHOD: i32 = 36;

// The entry of CallStaticObjectMethodA.
const CALL_STATIC: i32 = 116;

// The entry of GetObjectField.
const GET_FIELD: i32 = 95;

// The entry of SetObjectField.
const SET_FIELD: i32 = 104;

// The entry of SetStaticObjectField.
const SET_STATIC_FIELD: i32 = 154;

// The entry of GetStaticObjectField.
const GET_STATIC_FIELD: i32 = 145;

// Gives an error when a Java exception is pending, and clears the
// exception.
pub function check(env: Env): Result[(), JavaError] {
  let thrown = exception_occurred(env);
  if thrown.is_null() {
    return Ok(());
  }
  exception_clear(env);
  let out = described(env, thrown.object());
  let cause = call_object(env, thrown.object(), "getCause", "()Ljava/lang/Throwable;", []);
  let failed = clear_if_thrown(env);
  delete_local_ref(env, thrown);
  for depth in 0..MAX_CAUSES {
    if failed || cause.is_null() {
      break;
    }
    let text = described(env, cause.object());
    if text != "" && !out.contains(text) {
      out += ": caused by " + text;
    }
    let next = call_object(env, cause.object(), "getCause", "()Ljava/lang/Throwable;", []);
    failed = clear_if_thrown(env);
    delete_local_ref(env, cause);
    cause = next;
  }
  if !cause.is_null() {
    delete_local_ref(env, cause);
  }
  Err(JavaError { text: out })
}

// The result of the toString method of `thrown`, or "" when it throws.
function described(env: Env, thrown: Object): string {
  let text = call_object(env, thrown, "toString", "()Ljava/lang/String;", []);
  if clear_if_thrown(env) {
    return "";
  }
  let out = string_of(env, text.object());
  delete_local_ref(env, text);
  out
}

// Makes a Java string for a method argument. The caller owns the local reference.
pub function checked_string(env: Env, value: string): Result[Local, JavaError] {
  let ref = new_string(env, value);
  if ref.is_null() {
    check(env)?;
    return Err(JavaError { text: "cannot allocate Java string" });
  }
  Ok(ref)
}

// Find a class and promote its local reference for use in generated bindings.
pub function global_class(env: Env, name: string): Result[GlobalClass, JavaError] {
  let local = find_class(env, name);
  check(env)?;
  if local.is_null() {
    return Err(JavaError { text: "cannot find Java class " + name });
  }
  let class = new_global_class(env, local.borrow());
  delete_local_class(env, local);
  if class.is_null() {
    check(env)?;
    return Err(JavaError { text: "cannot retain Java class " + name });
  }
  Ok(class)
}

// The number of a member that a device can lack, or None. A lookup that
// fails throws, and this clears the exception.
function optional_member(env: Env, id: usize): Option[usize] {
  if clear_if_thrown(env) || id == 0 as usize {
    return None;
  }
  Some(id)
}

// The lookups of a member that a device can lack, such as a member that an
// older version of Android does not have. They leave no exception.
pub function optional_method_id(env: Env, clazz: Class, name: string, sig: string): Option[MethodId] {
  let Some(id) = optional_member(env, member_id(env, GET_METHOD_ID, clazz.ref, name, sig)) else {
    return None;
  };
  Some(MethodId { id: id })
}

pub function optional_static_method_id(env: Env, clazz: Class, name: string, sig: string): Option[StaticMethodId] {
  let Some(id) = optional_member(env, member_id(env, GET_STATIC_METHOD_ID, clazz.ref, name, sig)) else {
    return None;
  };
  Some(StaticMethodId { id: id })
}

pub function optional_field_id(env: Env, clazz: Class, name: string, sig: string): Option[FieldId] {
  let Some(id) = optional_member(env, member_id(env, GET_FIELD_ID, clazz.ref, name, sig)) else {
    return None;
  };
  Some(FieldId { id: id })
}

pub function optional_static_field_id(env: Env, clazz: Class, name: string, sig: string): Option[StaticFieldId] {
  let Some(id) = optional_member(env, member_id(env, GET_STATIC_FIELD_ID, clazz.ref, name, sig)) else {
    return None;
  };
  Some(StaticFieldId { id: id })
}

// The error for a call of `member`, which the device does not have.
pub function absent(member: string): JavaError {
  JavaError { text: "the device does not have " + member }
}

// The error of a lookup in the class `class` that threw. Then the global
// reference `class` is deleted, because the struct that would hold it does
// not exist.
pub function check_lookup(env: Env, class: GlobalClass): Result[(), JavaError] {
  let looked = check(env);
  if looked.is_err() {
    delete_global_class(env, class);
  }
  looked
}

// Calls the method `method` of `obj`. `result` is the place of the kind of
// its result in `RESULTS`, and `args` is a jvalue array.
pub unsafe function invoke(env: Env, result: i32, obj: Object, method: MethodId, args: Args): usize {
  call3(env, CALL_METHOD + 3 * result, obj.ref, method.id, args.ptr)
}

// Calls the static method `method` of the class `clazz`.
pub unsafe function invoke_static(env: Env, result: i32, clazz: Class, method: StaticMethodId, args: Args): usize {
  call3(env, CALL_STATIC + 3 * result, clazz.ref, method.id, args.ptr)
}

// Reads the field `field` of `obj`, which is not a float or a double.
pub unsafe function read_field(env: Env, result: i32, obj: Object, field: FieldId): usize {
  call2(env, GET_FIELD + result, obj.ref, field.id)
}

pub unsafe function read_static_field(env: Env, result: i32, clazz: Class, field: StaticFieldId): usize {
  call2(env, GET_STATIC_FIELD + result, clazz.ref, field.id)
}

// Writes the field `field` of `obj`, which is not a float or a double.
pub unsafe function write_field(env: Env, result: i32, obj: Object, field: FieldId, value: usize): () {
  call3(env, SET_FIELD + result, obj.ref, field.id, value);
}

pub unsafe function write_static_field(env: Env, result: i32, clazz: Class, field: StaticFieldId, value: usize): () {
  call3(env, SET_STATIC_FIELD + result, clazz.ref, field.id, value);
}

// The value 1 for true and 0 for false, as a jvalue holds a boolean.
pub function jbool(b: bool): usize {
  if b {
    return 1 as usize;
  }
  0 as usize
}
```
