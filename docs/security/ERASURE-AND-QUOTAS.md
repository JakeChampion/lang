# Initialization, erasure, and heap quotas

Status: partial implementation for [SEC-025](https://github.com/JakeChampion/lang/issues/13527).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
The allocator itself is recorded in [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md).

## Initialization

A program can observe these rules about fresh memory on both native targets.

| Memory | Rule | Evidence |
|---|---|---|
| A typed array box from `__alloc_u8`, `__alloc_i64`, a literal, or a push | Every payload word is zero at allocation, so a fresh array never carries a previous owner's bytes | `rep stosq` in `__fern_alloc_u8` and `__fern_alloc_bytes`, and the arm64 store loop; a push copies its source |
| A struct | Every field is written by the literal that builds it, because the checker refuses a missing field | `E005` |
| An unsafe byte array from `__alloc_u8_uninit` | Initial payload contents are unspecified. The caller must initialize every byte before any read or observation | The ordinary array size guards and ownership apply; the allocation skips the payload clear |
| A raw block from `__alloc` | Not filled in the release build. It can carry the bytes of a released block of the same size class. Under `-harden` it holds zeros | The control of `TestSelfHostEraseZeroesStorage` reads 48 secret bytes back through `__alloc(72)`. `TestSelfHostHardenScrubsReleasedBlocks` reads none under `-harden` |
| A released block | Not zeroed in the release build. Only its first word changes, to the free list link, and `__fern_alloc` clears that word when it hands out the block. Under `-harden` every other word is zero before the block goes on its free list, and the take clears the link word | `TestSelfHostHardenScrubsReleasedBlocks` |
| A range that `__heap_release_to` rewinds | Not zeroed in the release build. Under `-harden` the range is zero before the bump hands it out again | `TestSelfHostHardenScrubsReleasedBlocks` |
| A stack frame | Spill slots are not zeroed when a frame is released, and the next frame overwrites them as it uses them | the prologue stores no fill |

In the release build a secret therefore stays in the arena from the release of its array until the allocator hands the block out again.
Safe code cannot read it, because a fresh typed box is zero-filled before the program sees it.
The raw floor can, and so can a core dump, a debugger, or a memory disclosure bug.

## Zeroing on release under `-harden`

Under `-harden` each release zeroes the block before it goes on a free list.
The scrub starts at the second word and ends at the block size that the release gives the list.
It covers small blocks and large blocks.

The first word becomes the encoded free list link, and the take that hands the block out again writes zero over it.
Before this change, a raw allocation read the encoded link, which is the next address XOR the key of the block.
The last block of a list held the key itself.
`__heap_release_to` also zeroes the range it rewinds.

A secret that the program releases therefore leaves the arena at its release, and `crypto.erase` is not necessary for that.
The cost is one store per word of each released block, and a large block costs as many stores as its size.
On x86-64 the push calls `__fern_scrub`, which uses `rep stosq`. On arm64 the push writes the zeros in a loop at each release site.
The release build does not change.

A `scripts/profile-costs` run measures the cost of the hardened profile.
The affected hardened images grow by 128 to 288 bytes, and by 43 to 73 emitted lines.
The other hardened images and the diagnostic images do not change on the same inputs.
On x86-64 the instructions that Valgrind counts grow by these amounts. Valgrind counts each word of `rep stosq` as one instruction.

| Program | Instructions |
|---|---:|
| `array_append` | +24.5% |
| `http_hello` | +7.5% |
| `deflate_decode` | +2.7% |
| `map_string` | +0.9% |
| `closure_call` | +0.3% |
| `call_overhead`, `enum_match`, `int_loop`, `startup` | 0 |

`array_append` builds an array of 20000 elements 40 times. Each growth releases the previous storage, and the scrub zeroes it, so its cost is the largest.

## Erasure

`std/crypto` gains `erase[T: ops.Zero](own xs: T[]): void`.
It takes an owned array of any element type that has a zero, such as `u8[]`, `u32[]`, `i64[]` or `f64[]`.
It writes `T.zero()` into every element with `with`, which stores in place when no other reference shares the array.
Uniquely held storage contains zeroes at release.
Shared storage uses copy-on-write, so other holders retain their bytes.
The call consumes one holder.

A struct with the attribute `@secret` erases without a call. When the last reference to such a record goes away, its drop runs in each build.
The drop zeroes each scalar field of the record, and each numeric array and each string that the record holds alone.
It does the same inside a nested record, a tuple, an enum value and a `type A | B` union value that the record holds alone.
It also does the same for each element of an array of boxes that the record holds alone.
A value with a `core/mem.Drop` finalizer, at each depth, is wiped after its finalizer runs.
The drop also wipes each level of a recursive type, such as each node of a list or of a tree.

An array or a string that another value still holds keeps its elements. The rules and the limits are in [SECRET-TYPES.md](../SECRET-TYPES.md).

`TestSelfHostSecretRecordWipesItsArrays`, `TestSelfHostSecretRecordWipesItsScalars`, `TestSelfHostSecretRecordWipesItsNestedBoxes`, `TestSelfHostSecretRecordWipesItsEnums`, `TestSelfHostSecretRecordWipesItsStrings`, `TestSelfHostSecretRecordWipesItsBuiltStrings`, `TestSelfHostSecretRecordWipesItsArraysOfBoxes`, `TestSelfHostSecretRecordWipesItsStructVariants`, `TestSelfHostSecretRecordWipesItsFinalizedFields`, `TestSelfHostSecretRecordWipesItsDeepFinalizedValues` and `TestSelfHostSecretRecordWipesItsRecursiveValues` pin them on x86-64, on arm64 under QEMU and on wasm32-wasi under wasmtime. `TestSelfHostSecretRecordWipesItsBuiltStrings` runs on the native targets only, because it maps a file.
The key records of `aes`, `aes_gcm`, `legacy/des`, `chacha20poly1305`, `hpke`, `mlkem768` and `rsa` have the attribute. [SECRET-TYPES.md](../SECRET-TYPES.md) lists them.

The stores cannot be elided, because no pass of the compiler removes a store to an array.
`TestSelfHostEraseZeroesStorage` pins that on both targets.
Its control releases a 48-byte secret without erasure and reads at least 48 secret bytes back through eight raw allocations of the released class.
Its erase path must read none.

`erase` covers one array.
It does not erase a copy that the program made before the call.
It does not erase a register or a spill slot that held a word of the secret, or a kernel buffer that carried it.
A process that must not leave a secret in a core dump calls `disable_core_dumps`, or `secret.disable_dumps` from `std/crypto/secret`.

### Secret pages

`std/crypto/secret` keeps secret bytes in pages of their own, outside the heap.
`secret.new(n)` maps from 1 to 1048576 bytes.
On Linux and Android the kernel marks the pages `MADV_DONTDUMP`, so a core dump leaves them out.
Then `new` locks the pages with `mlock`, so the kernel does not write them to swap or zram.

When the kernel refuses the lock, the pages stay usable, `locked()` is `false`, and `lock_errno()` gives the errno.
A process past its `RLIMIT_MEMLOCK` without `CAP_IPC_LOCK` gets this result.
On macOS the pages are locked but have no dump mark, so a process calls `secret.disable_dumps` as well.

The drop of the last holder writes zeroes over the bytes and unmaps the pages.
`read` copies bytes into the heap, and the caller must erase that copy.
The two interpreters serve the pages from their own heap and answer the lock with `ENOSYS`.
A wasm target gets `Unsupported`.

### Private keys

`ecdsa.PrivateKey` and `ed25519.PrivateKey` are `@secret`, so the drop of the last holder zeroes their arrays.
Their `erase` methods consume one private-key holder.
They erase the secret arrays that this holder owns.
Other holders retain their arrays through copy-on-write and can still sign.
The caller must erase the last holder to clear the last shared secret storage.
The caller must also erase separate input arrays and secret copies.

The ECDSA and Ed25519 library suites check the shared-holder case.
They erase an explicit shared holder, then sign and verify with the other holder.
`TestSelfHostPrimitivesEraseKeyMaterial` checks released secret storage for both private-key types on x86-64 and ARM64 under QEMU.
Each erase run must leave none.

The same test drops a `chacha20poly1305.Key`, an `aes.Cipher`, an `aes_gcm.Key`, a `des.Cipher`, an `ecdsa.PrivateKey`, an `ed25519.PrivateKey`, an `hpke.P256Key` and an `mlkem768.KeyPair` without an erase call.
Each of these `@secret` records must leave no secret in the scan.

## Heap quotas

`-heap-limit SIZE` sets the arena reservation of a native executable.
The size is digits with an optional `K`, `M` or `G` suffix, from `1M` to `16G`, and the default stays `16G`.
The reservation is the quota: when the bump pointer reaches its end, the runtime prints `fern: out of memory (heap arena exhausted)` and exits 125, as it does at the default size.
The flag changes only the reservation, so the size classes, the free lists, and the box ceiling are unchanged.

On `wasm32-wasi` and `wasm32-wasi-http` the flag sets the maximum of the linear memory, from `1M` to `4G`.
The maximum is the size in whole 64 KiB pages. When `memory.grow` fails at the maximum, the allocator prints the same cause and traps.
The compiler refuses a size below the memory that the module starts with, which holds its static data.

The build manifest has the value as `heap_limit`, and 0 means a memory without a maximum.

The flag is refused for a target without the native arena or a linear memory, such as a freestanding target or a kernel image.
A size outside the range or with other text is refused.
Each refusal prints its reason and exits 2.

The quota bounds the arena alone.
The 1 GiB stack reservation, the signal stack, the kernel's own buffers, and memory that a foreign library maps are outside it.

## Processor time quota

`-cpu-limit SECONDS` sets the processor time of a Linux or Android executable, from 1 second to 31536000 seconds.
The startup code calls `prlimit64` for `RLIMIT_CPU` before `main` runs, with the same value for the soft and the hard limit.
The kernel kills a process that passes the limit, so the status is that of `SIGKILL`.
A program cannot raise a hard limit that it does not own, so code that runs later in the process cannot remove the quota.

The quota counts the processor time of the process, not the time of day. A process that waits does not use it.
A worker process is a child, and a child gets the limit of its parent and its own count.

The flag is refused for `arm64-darwin`, for the wasm targets and for a kernel image. A value outside the range or with other text is refused. Each refusal prints its reason and exits 2.
The build manifest has the value as `cpu_limit`, and 0 means no limit.

## Verification

- `TestSelfHostHardenScrubsReleasedBlocks` compiles one program for x86-64-linux, arm64-linux and wasm32-wasi, in the release build and under `-harden`. wasm32-wasi has no `__heap_release_to`, so its program has no rewind case. It releases a 48-byte secret and a 600000-byte secret and reads each one back through raw allocations of its size. It reads the first word of a block that it frees and takes back.
It reads a block that the bump hands out again after `__heap_release_to`. The release build must read each secret, the link and the rewound bytes back, and the hardened build must read zero in each case. On the compiler before the change, every hardened case read the bytes back.
- `TestSelfHostEraseZeroesStorage` compiles one program for x86-64-linux and arm64-linux. It releases a 48-byte `u8[]` secret and a six-word `u64[]` secret. Each control run must read at least 48 secret bytes back, and each erase run must read 0. Both targets pass, the arm64 one under QEMU.
- `TestSelfHostHeapLimit` keeps 256 one-megabyte arrays live. Under `-heap-limit 64M` the program must stop with the cause after its 32nd array and before its 64th, on x86-64, on arm64 and on wasm32-wasi. A native program must exit 125, and a wasm program must trap. Without the flag every array fits.
- `TestSelfHostHeapLimit` also checks the refusals. They cover `0`, `512K`, `32G`, a 20-digit size, `64MB`, a bare `M`, `8G` and `512K` on wasm32-wasi, and a freestanding target. A wasm module with 1.2 MB of static data must refuse `-heap-limit 1M`. Accepted sizes cover both ends of each range in bytes and with suffixes, and `fern -manifest` must print the wasm value.
- `TestSelfHostCPULimit` compiles a program that prints one line and then spins, for x86-64-linux and arm64-linux, with `-cpu-limit 1`. The kernel must kill it with `SIGKILL` after the line. A control program with the same flag must end with its own status 7, and `fern -manifest` must print `cpu_limit: 1`. Six refusals cover `0`, `2s`, a value above the range, a 20-digit value, `wasm32-wasi` and `arm64-darwin`.
- `TestSelfHostSecretPages` compiles one program for x86-64-linux and arm64-linux. It maps 8192 secret bytes, writes and reads them, and must see the pages locked. On the native host it must see one more mapping with the `dd` flag of `/proc/self/smaps` and 8 kB more `VmLck`.
After the drop, `VmLck` must fall by 8 kB. After `secret.disable_dumps`, `PR_GET_DUMPABLE` must answer 0. 
- Under `prlimit --memlock=0:0` without `CAP_IPC_LOCK`, the same program must keep the pages usable and report `EPERM` or `ENOMEM`. `TestInterpSecretPages` and `TestSelfHostInterpSecretPages` run the module under the Go oracle and the self-host interpreter.
`TestSecretPagesRefusedOffNativeHosts` checks the E066 refusal on the wasm and freestanding targets.
- The `std/crypto` suite calls `erase` on a digest, on an empty array, on a literal, and on `u32[]`, `i64[]`, `u64[]` and `f64[]` arrays. It passes natively on x86-64, on arm64 under QEMU, on wasm32-wasi, under the self-host interpreter, and under the Go oracle.

```sh
go test ./internal/testing/e2ecompiler -run 'TestSelfHostEraseZeroesStorage|TestSelfHostHardenScrubsReleasedBlocks|TestSelfHostHeapLimit' -count=1 -timeout 0
```

## Remaining limits

- `erase` takes an array of an element type with a zero. A secret held in a string or in an array of records has no erasure call. A struct without `@secret` that holds a secret array offers one only where its module wrote it.
- A quota per allocation site, per package, or per request is not defined. The arena quota and the processor time quota are one number each per executable.
- There is no quota for child processes. `RLIMIT_NPROC` counts the processes of a user, not of a program, and the kernel does not apply it to root.
- The sanitizer's quarantine keeps a released block until its byte budget evicts it, so under `-sanitize` an erased block stays mapped for a time. That is SEC-024 ([QUARANTINE.md](QUARANTINE.md)).
- The secret pages cover only the bytes that a program keeps in them. A cipher of `std/crypto` takes its key as a `u8[]`.
That key lives in the heap while the cipher holds it, and the heap can go to swap.
- The Go oracle and the self-host interpreter run `erase` on their own heaps. They ignore `-heap-limit`, which is a compile flag of the native and wasm backends.
- On wasm the quota bounds the linear memory of the guest. Memory that the host runtime uses for its own state is outside it.
