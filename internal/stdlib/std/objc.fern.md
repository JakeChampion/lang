# Objective-C runtime

This module sends Objective-C messages from Fern. It uses the C interface of the Objective-C runtime in `/usr/lib/libobjc.A.dylib`. A program needs no Objective-C source.

## Model

An object, a class and a selector are each an address, held as a `usize`. `class_named` and `selector` find a class and a selector by name. The runtime keeps one address for each name, so a program can keep the result.

A send calls `objc_msgSend`. On arm64 one entry serves each signature. Thus each `send` function is an import of the same symbol with a different signature. `send0` to `send4` pass integer and pointer arguments and return an integer or a pointer. `send0_f64` returns a `f64`.

`load` loads a framework at run time. A class is known to the runtime only after its framework is loaded.

`subclass` makes a new class at run time. `add_method` gives it a method whose code is a `@callback` entry. The entry takes the receiver and the selector first, and then the arguments of the message. `register` completes the class.

`block` makes a block, which is the form of a completion handler. Its code is a `@callback` entry that takes the block first, and then the arguments of the call. The block holds one context word, and `block_context` reads it in the entry.

An object from `alloc`, `new`, `copy`, `make` or `nsstring` belongs to the caller, who calls `release`. Each other object belongs to the autorelease pool. `pool_push` starts a pool and `pool_pop` releases its objects.

## Contracts

The module is for `arm64-darwin`. Each other target refuses a program that reaches one of its functions.

An address must be an object, a class or a selector of the kind that the function names. The module does not check it. A send with a signature that the method does not have is not defined.

The type text of `add_method` uses the type encoding of Objective-C. `"q@:qq"` is a method that returns a 64-bit integer and takes two.

C code must call a method of `add_method` on the thread of the program. The same is true for the code of a block, unless its target is a `@norc` function.

A block of `block` is a global block: a copy or a release by a framework does nothing. Call `free_block` only when no framework holds the block.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<runtime imports>>

<<names>>

<<sends>>

<<ownership>>

<<text>>

<<classes>>

<<blocks>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module sends Objective-C messages through the C interface of the
// Objective-C runtime.
import "std/utf8";
```

### `runtime imports`

```fern
<<runtime imports>>=
@import("/usr/lib/libSystem.B.dylib", "dlopen")
function c_dlopen(path: usize, mode: i32): usize;

@import("/usr/lib/libSystem.B.dylib", "dlsym")
function c_dlsym(handle: usize, name: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_getClass")
function c_get_class(name: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "sel_registerName")
function c_selector(name: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_getProtocol")
function c_get_protocol(name: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_allocateClassPair")
function c_allocate_class(parent: usize, name: usize, extra: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_registerClassPair")
function c_register_class(cls: usize): void;

@import("/usr/lib/libobjc.A.dylib", "class_addMethod")
function c_add_method(cls: usize, sel: usize, code: usize, types: usize): u8;

@import("/usr/lib/libobjc.A.dylib", "class_addProtocol")
function c_add_protocol(cls: usize, protocol: usize): u8;

@import("/usr/lib/libobjc.A.dylib", "objc_retain")
function c_retain(obj: usize): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_release")
function c_release(obj: usize): void;

@import("/usr/lib/libobjc.A.dylib", "objc_autoreleasePoolPush")
function c_pool_push(): usize;

@import("/usr/lib/libobjc.A.dylib", "objc_autoreleasePoolPop")
function c_pool_pop(pool: usize): void;
```

### `names`

```fern
<<names>>=
// A copy of `s` with a NUL at its end. Free it with free_cstr.
function cstr(s: string): usize {
  let bytes = s.as_bytes();
  unsafe {
    let data = __alloc(bytes.len() + 1);
    __memcpy(data, __bytes_data(bytes), bytes.len());
    __store_u8(data + bytes.len() as usize, 0);
    return data;
  }
}

function free_cstr(data: usize, s: string): void {
  unsafe {
    __free(data, s.len() + 1);
  }
}

// Loads the framework or the dylib at `path`. The result is false when the
// loader cannot find it.
pub function load(path: string): boolean {
  let p = cstr(path);
  let handle = c_dlopen(p, 2);
  free_cstr(p, path);
  return handle != 0 as usize;
}

// The class with the name `name`, or 0 when the runtime has no such class.
pub function class_named(name: string): usize {
  let p = cstr(name);
  let cls = c_get_class(p);
  free_cstr(p, name);
  return cls;
}

// The selector with the name `name`.
pub function selector(name: string): usize {
  let p = cstr(name);
  let sel = c_selector(p);
  free_cstr(p, name);
  return sel;
}
```

### `sends`

```fern
<<sends>>=
// Sends a message with 0 arguments.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send0(obj: usize, sel: usize): usize;

// Sends a message with 1 argument.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send1(obj: usize, sel: usize, a: usize): usize;

// Sends a message with 2 arguments.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send2(obj: usize, sel: usize, a: usize, b: usize): usize;

// Sends a message with 3 arguments.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send3(obj: usize, sel: usize, a: usize, b: usize, c: usize): usize;

// Sends a message with 4 arguments.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send4(obj: usize, sel: usize, a: usize, b: usize, c: usize, d: usize): usize;

// Sends a message that returns a `f64`.
@import("/usr/lib/libobjc.A.dylib", "objc_msgSend")
pub function send0_f64(obj: usize, sel: usize): f64;
```

### `ownership`

```fern
<<ownership>>=
// Adds one owner to `obj`.
pub function retain(obj: usize): usize {
  return c_retain(obj);
}

// Removes one owner from `obj`.
pub function release(obj: usize): void {
  c_release(obj);
}

// Starts an autorelease pool. Give the result to pool_pop.
pub function pool_push(): usize {
  return c_pool_push();
}

// Releases the objects of the pool `pool`.
pub function pool_pop(pool: usize): void {
  c_pool_pop(pool);
}

// A new object of the class `cls`, from `alloc` and `init`. The caller
// owns it.
pub function make(cls: usize): usize {
  return send0(send0(cls, selector("alloc")), selector("init"));
}
```

### `text`

```fern
<<text>>=
// The encoding number of UTF-8 in Foundation.
const UTF8: i32 = 4;

// A new `NSString` with the text of `s`. The caller owns it. Foundation
// must be loaded.
pub function nsstring(s: string): usize {
  let bytes = s.as_bytes();
  let raw = send0(class_named("NSString"), selector("alloc"));
  unsafe {
    return send3(raw, selector("initWithBytes:length:encoding:"), __bytes_data(bytes), bytes.len() as usize, UTF8 as usize);
  }
}

// The text of the `NSString` at `ns`, or "" when `ns` is 0.
pub function text(ns: usize): string {
  if (ns == 0 as usize) {
    return "";
  }
  let at = send0(ns, selector("UTF8String"));
  if (at == 0 as usize) {
    return "";
  }
  let out: u8[] = [];
  unsafe {
    let i = 0 as usize;
    while (__load_u8(at + i) != 0) {
      out = out.append(__load_u8(at + i) as u8);
      i += 1 as usize;
    }
  }
  return utf8.from_bytes_lossy(out);
}

// The description of the `NSError` at `err`, or "" when `err` is 0.
pub function error_text(err: usize): string {
  if (err == 0 as usize) {
    return "";
  }
  return text(send0(err, selector("localizedDescription")));
}
```

### `classes`

```fern
<<classes>>=
// A new class with the name `name` and the parent class `parent`, or 0
// when the runtime has a class with that name. Add its methods, and then
// call register.
pub function subclass(name: string, parent: usize): usize {
  let p = cstr(name);
  let cls = c_allocate_class(parent, p, 0 as usize);
  free_cstr(p, name);
  return cls;
}

// Gives the class `cls` a method for the selector `sel`. `code` is the
// address of a `@callback` entry. `types` is the type encoding of the
// method. The result is false when the class has the method.
pub function add_method(cls: usize, sel: usize, code: usize, types: string): boolean {
  let p = cstr(types);
  let added = c_add_method(cls, sel, code, p);
  free_cstr(p, types);
  return added as i32 != 0;
}

// States that the class `cls` conforms to the protocol `protocol`. The
// result is false when the runtime has no such protocol, or when the class
// conforms to it.
pub function add_protocol(cls: usize, protocol: string): boolean {
  let p = cstr(protocol);
  let found = c_get_protocol(p);
  free_cstr(p, protocol);
  if (found == 0 as usize) {
    return false;
  }
  return c_add_protocol(cls, found) as i32 != 0;
}

// Completes the class `cls`. A program can then make objects of it.
pub function register(cls: usize): void {
  c_register_class(cls);
}
```

### `blocks`

A block is a C structure: the class of the block, the flags, the address of the code and the address of a descriptor. The context word comes after them, where a compiler puts the captured variables. The descriptor holds the size of the structure.

```fern
<<blocks>>=
// The handle that makes dlsym search each loaded image.
const ALL_IMAGES: usize = 18446744073709551614;

// The flag of a block that no copy and no release changes.
const BLOCK_IS_GLOBAL: i32 = 268435456;

const BLOCK_BYTES: i32 = 40;

const DESCRIPTOR_BYTES: i32 = 16;

// A new block whose code is the `@callback` entry at `code`. The entry
// takes the block and then the arguments of the call. `context` is the word
// that block_context gives. The result is 0 when the runtime has no global
// block class.
pub function block(code: usize, context: usize): usize {
  let name = "_NSConcreteGlobalBlock";
  let p = cstr(name);
  let isa = c_dlsym(ALL_IMAGES, p);
  free_cstr(p, name);
  if (isa == 0 as usize) {
    return 0 as usize;
  }
  unsafe {
    let at = __alloc(BLOCK_BYTES + DESCRIPTOR_BYTES);
    let descriptor = at + BLOCK_BYTES as usize;
    __store_ptr(at, isa);
    __store_i32(at + 8 as usize, BLOCK_IS_GLOBAL);
    __store_i32(at + 12 as usize, 0);
    __store_ptr(at + 16 as usize, code);
    __store_ptr(at + 24 as usize, descriptor);
    __store_ptr(at + 32 as usize, context);
    __store_i64(descriptor, 0i64);
    __store_i64(descriptor + 8 as usize, BLOCK_BYTES as i64);
    return at;
  }
}

// The context word of the block at `at`.
@norc
pub function block_context(at: usize): usize {
  unsafe {
    return __load_ptr(at + 32 as usize);
  }
}

// Gives the memory of a block of `block` back.
pub function free_block(at: usize): void {
  unsafe {
    __free(at, BLOCK_BYTES + DESCRIPTOR_BYTES);
  }
}
```
