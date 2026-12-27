# macOS Keychain

This module keeps a secret in the macOS Keychain as a generic password item. It calls `SecItemAdd`, `SecItemCopyMatching`, `SecItemUpdate` and `SecItemDelete` of Security.framework.

## Model

An item has a service name and an account name. The two names together identify one item. The value of the item is the secret.

`store` writes a secret. When the item exists, `store` replaces its value. `load` reads the secret into new pages of `std/crypto/secret`. `remove` deletes the item.

Each function tries the data protection keychain first. That keychain needs an application with a keychain entitlement. When that keychain does not serve the call, the function uses the file-based keychain of the user. A program with no entitlement gets an error from a write and finds no item on a read. Thus each failure goes to the file-based keychain.

`store` reads the bytes from the locked pages, and `load` copies the result into locked pages. Thus the heap of the program holds no copy. CoreFoundation holds a copy of the secret for each call, and that copy is not locked.

## Contracts

The module is for `arm64-darwin`. Each other target refuses a program that reaches one of its functions.

`load` and `remove` return `NotFound` when no item has the two names.

`Status` holds an `OSStatus` of Security.framework that the module does not name. -25308 means that the keychain is locked and the process cannot show a dialog.

A secret has from 1 to `secret.MAX_BYTES` bytes.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<system imports>>

<<errors>>

<<queries>>

<<operations>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module keeps a secret in the macOS Keychain as a generic password
// item.
import "core/cmp";
import "core/error";
import "std/crypto/secret";
```

### `system imports`

A constant of a framework, such as `kSecClass`, is a data symbol. Its declaration gives the address of the variable that holds the object.

```fern
<<system imports>>=
@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFDictionaryCreateMutable")
function cf_dictionary(alloc: usize, capacity: i64, key_calls: usize, value_calls: usize): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFDictionarySetValue")
function cf_set(dict: usize, key: usize, value: usize): void;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFStringCreateWithBytes")
function cf_string(alloc: usize, data: usize, len: i64, encoding: u32, external: u8): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFDataCreate")
function cf_data(alloc: usize, data: usize, len: i64): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFDataGetLength")
function cf_data_len(data: usize): i64;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFDataGetBytePtr")
function cf_data_bytes(data: usize): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "CFRelease")
function cf_release(obj: usize): void;

@import("/System/Library/Frameworks/Security.framework/Security", "SecItemAdd")
function sec_add(attributes: usize, result: usize): i32;

@import("/System/Library/Frameworks/Security.framework/Security", "SecItemCopyMatching")
function sec_copy(query: usize, result: usize): i32;

@import("/System/Library/Frameworks/Security.framework/Security", "SecItemUpdate")
function sec_update(query: usize, attributes: usize): i32;

@import("/System/Library/Frameworks/Security.framework/Security", "SecItemDelete")
function sec_delete(query: usize): i32;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "kCFTypeDictionaryKeyCallBacks", data)
function key_callbacks(): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "kCFTypeDictionaryValueCallBacks", data)
function value_callbacks(): usize;

@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "kCFBooleanTrue", data)
function cf_true(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecClass", data)
function sec_class(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecClassGenericPassword", data)
function sec_generic_password(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecAttrService", data)
function sec_service(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecAttrAccount", data)
function sec_account(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecUseDataProtectionKeychain", data)
function sec_protected(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecValueData", data)
function sec_value(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecReturnData", data)
function sec_return_data(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecMatchLimit", data)
function sec_limit(): usize;

@import("/System/Library/Frameworks/Security.framework/Security", "kSecMatchLimitOne", data)
function sec_limit_one(): usize;
```

### `errors`

```fern
<<errors>>=
pub enum KeychainError {
  // No item has the service name and the account name.
  NotFound,
  // The secret has no bytes, or the item holds more than `secret.MAX_BYTES`.
  Size,
  // The secret pages refused the value.
  Pages(secret.SecretError),
  // Security.framework returned this `OSStatus`.
  Status(i32),
}

pub function (e: KeychainError) to_string(): string {
  return e.message();
}

pub function (e: KeychainError) message(): string {
  match (e) {
    NotFound => {
      return "keychain: no such item";
    },
    Size => {
      return "keychain: the secret has a size that the module does not accept";
    },
    Pages(inner) => {
      return "keychain: " + inner.message();
    },
    Status(code) => {
      return "keychain: OSStatus " + code.to_string();
    }
  }
}

impl error.Error for KeychainError {}

impl cmp.Display for KeychainError {}

const ITEM_NOT_FOUND: i32 = -25300;

const DUPLICATE_ITEM: i32 = -25299;

function failure(status: i32): KeychainError {
  if (status == ITEM_NOT_FOUND) {
    return NotFound;
  }
  return Status(status);
}
```

### `queries`

```fern
<<queries>>=
// The encoding number of UTF-8 in CoreFoundation.
const UTF8: u32 = 134217984u32;

// The object that the constant at `address` holds.
function constant(address: usize): usize {
  unsafe {
    return __load_ptr(address);
  }
}

// Sets the key at `key` of `dict` to a new string with the text of `s`.
function set_text(dict: usize, key: usize, s: string): void {
  let bytes = s.as_bytes();
  unsafe {
    let value = cf_string(0 as usize, __bytes_data(bytes), bytes.len() as i64, UTF8, 0u8);
    cf_set(dict, constant(key), value);
    cf_release(value);
  }
}

function dictionary(): usize {
  return cf_dictionary(0 as usize, 0i64, key_callbacks(), value_callbacks());
}

// A new dictionary that identifies the item. The caller releases it.
function query(service: string, account: string, protected: boolean): usize {
  let dict = dictionary();
  cf_set(dict, constant(sec_class()), constant(sec_generic_password()));
  set_text(dict, sec_service(), service);
  set_text(dict, sec_account(), account);
  if (protected) {
    cf_set(dict, constant(sec_protected()), constant(cf_true()));
  }
  return dict;
}

// Sets the value of `dict` to a copy of the bytes of `value`. The system
// can keep the copy after the pages of `value` are gone.
function set_value(dict: usize, value: secret.Pages): void {
  let data = cf_data(0 as usize, value.address(), value.len() as i64);
  cf_set(dict, constant(sec_value()), data);
  cf_release(data);
}
```

### `operations`

```fern
<<operations>>=
function store_in(service: string, account: string, value: secret.Pages, protected: boolean): i32 {
  let item = query(service, account, protected);
  set_value(item, value);
  let status = sec_add(item, 0 as usize);
  cf_release(item);
  if (status != DUPLICATE_ITEM) {
    return status;
  }
  let found = query(service, account, protected);
  let change = dictionary();
  set_value(change, value);
  let updated = sec_update(found, change);
  cf_release(change);
  cf_release(found);
  return updated;
}

// Writes `value` as the secret of the item. An item that exists gets the
// new value.
pub function store(service: string, account: string, value: secret.Pages): Result[void, KeychainError] {
  let status = store_in(service, account, value, true);
  if (status != 0) {
    status = store_in(service, account, value, false);
  }
  if (status != 0) {
    return Err(failure(status));
  }
  return Ok(());
}

struct Found { status: i32, data: usize }

function load_from(service: string, account: string, protected: boolean): Found {
  let item = query(service, account, protected);
  cf_set(item, constant(sec_return_data()), constant(cf_true()));
  cf_set(item, constant(sec_limit()), constant(sec_limit_one()));
  unsafe {
    let out = __alloc(8);
    __store_i64(out, 0i64);
    let status = sec_copy(item, out);
    let data = __load_ptr(out);
    __free(out, 8);
    cf_release(item);
    return Found { status: status, data: data };
  }
}

function pages_of(data: usize): Result[secret.Pages, KeychainError] {
  let len = cf_data_len(data);
  if (len < 1i64 || len > secret.MAX_BYTES as i64) {
    return Err(Size);
  }
  match (secret.new(len as i32)) {
    Ok(pages) => {
      unsafe {
        __memcpy(pages.address(), cf_data_bytes(data), len as i32);
      }
      return Ok(pages);
    },
    Err(e) => {
      return Err(Pages(e));
    }
  }
}

// The secret of the item, in new secret pages.
pub function load(service: string, account: string): Result[secret.Pages, KeychainError] {
  let found = load_from(service, account, true);
  if (found.status != 0) {
    found = load_from(service, account, false);
  }
  if (found.status != 0) {
    return Err(failure(found.status));
  }
  let out = pages_of(found.data);
  cf_release(found.data);
  return out;
}

function remove_from(service: string, account: string, protected: boolean): i32 {
  let item = query(service, account, protected);
  let status = sec_delete(item);
  cf_release(item);
  return status;
}

// Deletes the item.
pub function remove(service: string, account: string): Result[void, KeychainError] {
  let status = remove_from(service, account, true);
  if (status != 0) {
    status = remove_from(service, account, false);
  }
  if (status != 0) {
    return Err(failure(status));
  }
  return Ok(());
}
```
