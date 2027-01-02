# Targets and backends

Status: [reference] the targets, CPU baselines, syscall floor and per-backend
support as they stand today.

The Go oracle generates no code. Step 5 of the retirement removed its
stack-machine and register emitters. The history is in
`docs/NATIVE-RETIREMENT.md`. Every `-target` compile runs the self-host
compiler: its register path (`-backend ssa`, `docs/SELFHOST-SSA-BACKEND.md`)
on the native ISAs, its stack machine (`-backend flat`) on wasm. Background:
`docs/SSA-DECISION.md`, #4112, #8822.

`internal/testing/e2e/arm64_default_string_reclaim_test.go` holds the default arm64
build to retention that does not grow with the input: a string passed to a
user function is reclaimed.

Targets are `<isa>-<environment>` (#6529): the ISA half picks the backend, the
environment half says what the host provides. Neither is implied — there is no
bare `arm64` meaning arm64-Linux. There is no x86-64 Darwin target.

| target | ISA | environment | object format | ABI | status |
| ------ | --- | ----------- | ------------- | --- | ------ |
| arm64-linux | arm64 | linux | ELF | AAPCS64 | primary target |
| arm64-darwin | arm64 | darwin | Mach-O | AAPCS64 + Apple's syscall vector | the arm64-linux emitter, its text rewritten for XNU (`darwinize` in `asm_arm64_ir.fern`) |
| arm64-android | arm64 | android | ELF (ET_DYN, PIE) | AAPCS64 | same syscalls as arm64-linux; stderr and aborts also go to logcat |
| x86-64-linux | x86-64 | linux | ELF | System V AMD64 | supported |
| x86-64-android | x86-64 | android | ELF (ET_DYN, PIE) | System V AMD64 | same syscalls as x86-64-linux; stderr and aborts also go to logcat |
| wasm32-wasi | wasm32 | wasi | wasm32 module | wasm CC + WASI | a wasi:cli/run component by default |
| wasm32-wasi-http | wasm32 | wasi-http | component | wasi:http/incoming-handler | proxy world; std/fetch sends through wasi:http/outgoing-handler (docs/WASI-PREVIEW2.md) |
| arm64-freestanding, x86-64-freestanding | | freestanding | assembly (`-emit asm`) | AAPCS64 / System V AMD64 | no host; the embedder calls `__fern_heap_init` and the `-export` functions (docs/FREESTANDING-CORE.md) |
| arm64-kernel | arm64 | kernel | ELF (ET_EXEC at `-ram BASE`), or an arm64 Linux Image with `-emit image` | AAPCS64 | no host; the reset `_start` sets the stack, clears .bss, seeds the heap and calls `main` (docs/BARE-METAL-PLAN.md, section 4) |
| x86-64-kernel | x86-64 | kernel | ELF (ET_EXEC at `-ram BASE`, PVH note) | System V AMD64 | no host; the 32-bit PVH `_start` enables long mode, then sets the stack, clears .bss, seeds the heap and calls `main` (docs/BARE-METAL-PLAN.md, section 4) |

Two axes are deliberately NOT in the name: `-backend` names the target's
emitter, and `-emit` an alternate output form (#6536). Each target has one
emitter, and `-backend` may only name it: `ssa`, the register path, on both
native ISAs; `flat`, the stack machine, on wasm, which has no register path
and is not getting one — wasm is a stack machine with locals, so the register
path's wins do not exist there (`docs/SELFHOST-SSA-BACKEND.md`, "The other
backends").

`wasm32-wasi` has two output forms: the default composes a wasi:cli/run
component, and `-emit core-module` and `-emit command-module` both write the
core module, a WASI preview-1 command with a `_start` that runs main and exits
with its value, which also exports `main` (#10768, #11408). The exit code is
what separates them: a `wasi:cli/run` component reports ok or err and nothing
wider, so `return 42` reaches the host as 1. A `main` that returns nothing
exits 0 (#9233, `internal/testing/e2e/void_main_exit_test.go`).

`-shared-memory` makes the memory of a core module shared, so that the host can
give it to more threads. It needs `-emit core-module` or `-emit command-module`,
because a component has no shared memory. A shared memory has a maximum, which
is the `-heap-limit`, or 4 GiB. The atomics of `std/atomic` are atomic
instructions of wasm in each module. The heap and the reference counts of the
module are for one thread.

The core module's value is still bounded: WASI's `proc_exit` takes a status in
0..125, and wasmtime turns 126 or more into its own error and exit 1. So a
core module exits with main's value only when that value is below 126. A trap,
an abort included, is wasmtime's 134 either way.

`fern` is the self-host driver (`compiler/fern_main.fern`), and the Go
oracle `cmd/fern` passes `-target`, `-emit` and `-backend` through to it
unchanged (`cmd/fern/selfhost.go`). `fern -targets` lists the
targets. `-emit asm` stops at the emitter's text (GAS on the natives, WAT on
wasm); it is what a native compile with neither `-o` nor `-emit` prints, and
how the emitters are observed in isolation
(docs/TOOLCHAIN-SELF-HOSTING.md). For `wasm32-wasi-http` the
self-host appends `std/wasi_http`, the entry written in Fern over `@import`
externs, and composes the core against the embedded proxy world
(`compiler/wit_compose.fern`).

## The interpreters

`fern -interp` runs the self-host interpreter (`compiler/interp.fern`)
inside `fern`. It answers a host builtin by calling the same builtin in its
own build, so a program sees what a build for the host `fern` runs on would:
the "Linux natives" or "arm64-darwin" column in the tables below. Where the
Go interpreter keeps a contract of its own, this one keeps it too: no fork or
exec (`proc_fork` and `proc_exec_as` answer -ENOSYS and the
waits -ECHILD), no chroot or change of ids (-ENOSYS), no io_uring or kTLS
(`ring_*` and `tcp_ktls` -ENOSYS), no splice (Unsupported), no arena rewind
(`__heap_mark` answers 0), and no address space to hand the raw floor
(`__syscall*`, `__c_call*` and the gated `__raw_*` are refused at run time).
`reader_from_fd` and `pty_open` give the `IoError` of ENOSYS in this
interpreter only: the stage0 pin that builds `fern` does not know the two
builtins yet. `proc_new_session` answers -ENOSYS in both interpreters, as
the fork that goes before it does. Both interpreters
stop an index or slice out of range with the same message and exit status 134
(docs/ARRAY-BOUNDS.md). `fern-oracle -interp` is the Go interpreter
(`internal/oracle/interp`), the differential oracle; the `fern-oracle -interp`
column below is its. `internal/testing/e2ecompiler/self_host_interp_hosted_builtins_test.go`
holds the two to the same output, and
`internal/pkg/platforms/selfhost_interp_test.go` fails when a builtin a hosted
target provides has no self-host interpreter answer.

## Internal networking syscall floor

`__syscall3` through `__syscall6` (#9853, #4451) pass a syscall number and
three to six machine-word operands and return the kernel's word, negative
errno on failure on every target. `__store_u8(addr, v)` writes the low byte
of `v`. Every native target lowers the same names, so a socket primitive is
one Fern body rather than assembly per target. They are runtime
intrinsics with a `__` prefix, not public builtins: `internal/pkg/platforms`
gates them under the `syscall` capability only the hosted profiles
grant, they carry no package capability, and networking APIs built on them
still need their own classifications.

| Target | lowering |
| --- | --- |
| x86-64-linux | `syscall`, number in `rax`, sixth argument in `r9` |
| arm64-linux | `svc #0`, number in `x8`, sixth argument in `x5` |
| arm64-darwin | `svc #0x80`, number in `x16`, carry-flagged errno negated |
| wasm32-wasi | E066: the target has no `syscall` capability |
| `fern -interp`, `fern-oracle -interp` | refused at run time: the interpreters have no address space |

`FERN_SANDBOX=1` on x86-64 and arm64 Linux records a floor call whose number is a literal
like any other syscall, and refuses a program whose number is a run-time
operand, which the seccomp allowlist cannot cover.

The syscall-floor probe (`internal/testing/e2e/native_syscall_floor_test.go`) maps a
file at a nonzero offset, reads distinct bytes back, unmaps and closes, pins
the errno of a bad descriptor, and round-trips bytes through the byte store.
The Darwin legs run in the Apple Silicon lane.

`tcp_listen_with`, `tcp_connect_with`, `tcp_accept`, `tcp_accept_with`,
`tcp_local_port`, `tcp_close`, `tcp_socket_ctl`, `tcp_addr_into`, `tcp_recv_into`,
`tcp_send_bytes`, `udp_bind`, `udp_bind_with`, `udp_connect`, `udp_sendto`
and `udp_recvfrom` are one Fern body each in `asmcore.fern` over this floor, on x86-64-linux,
arm64-linux and arm64-darwin (the sockaddr's leading `sin_len` byte, the
option numbers and `MSG_NOSIGNAL` are the Darwin differences); wasm has
wasi:sockets bodies in `wasm_ir.fern`, and the Go interpreter has Go ones.

Every socket primitive that takes an address takes it as a `u8[]` of its
network-order bytes, four for IPv4 and sixteen for IPv6, and opens the
socket for the family the length names; any other length answers
`-EAFNOSUPPORT` before a socket exists (97 on Linux, 47 on Darwin, 5 in
the WASI numbering). The unspecified address of either family takes
every interface, and `::` both families: `IPV6_V6ONLY` is cleared on an
IPv6 listener whatever the host's default, except on wasi:sockets 0.2,
which keeps an IPv6 socket IPv6-only. A host without IPv6 refuses the family:
`-EAFNOSUPPORT` from `socket(2)` natively and in both interpreters, and on
wasm the `-ENOTSUP` wasmtime answers for create-socket.
The IPv6 leg (`TestSocketV6*` and the self-host twin) runs where Go can
listen on `::1` and skips, with the probe's own "nov6" answer required,
where it cannot.

`tcp_addr_into(fd, peer, out)` reads the socket's own address, or the
address of its peer when `peer` is true, with one getsockname(2) or
getpeername(2). It writes the address into `out` as the 19-byte sender
record that `udp_recvfrom` fills: the family as 4 or 6, sixteen address
bytes in network order with an IPv4 address in the first four, then the
port. It answers 19, -EINVAL when `out` is shorter than 19 bytes, or
-errno. std/net reads the record with `net.sender` for `local_addr` and
`peer_addr`.

`tcp_listen_with(addr, port, backlog, reuse_port)` and `tcp_socket_ctl(fd,
op, arg)` (op 1 `TCP_NODELAY`, 2 `SO_KEEPALIVE`, 3 `O_NONBLOCK`, 4
`shutdown(2)` with `arg` its how, 5 the result of a connect under way, 6
the bytes queued to send that the peer has not acknowledged, `SIOCOUTQ`
on Linux and `SO_NWRITE` on Darwin, 7 the peer's address as one 32-bit
key: an IPv4 address packed as `net.packed_v4` packs it, a v4-mapped IPv6
address its IPv4 one, any other IPv6 address the two words of its first
eight bytes XORed and never 0, and 0 for a socket with no peer, so a key
is never mistaken for an error, -EINVAL past that) are the socket
controls of #9853;
std/net wraps them. On wasm, ops 1 and 6 answer `-ENOTSUP` (58 in the
WASI numbering) because wasi:sockets 0.2 has neither a Nagle switch nor a
reading of the send queue (op 7 reads
`remote-address`, whose 16-bit IPv6 groups the u16 lowering byte-swaps
into the same words). wasi:sockets has no blocking mode either, so op 3 is
a flag in the socket's record: a receive on a blocking socket waits on its
input stream and reads again, and an accept on a blocking listener waits on
the listener before it accepts, while a non-blocking socket answers -EAGAIN
at once. A send on a blocking socket writes and flushes all its bytes before
it returns; on a non-blocking one it writes what the output stream's
`check-write` permits now and starts a flush, answering that count, or
-EAGAIN when the stream permits nothing, as a native send answers what the
kernel took. `tcp_close` waits for that flush before it drops the stream,
since wasmtime cancels a write still in flight when its stream is dropped,
so closing a connection whose peer has stopped reading blocks on wasm where
a native close returns and the kernel keeps sending; a program that reads
its own connection drains it before it closes the sender. A send's stream
error is -EIO and a closed stream -EPIPE; and
`reuse_port` is ignored: a port is one socket's there. Every other op and the backlog behave the same on every
target. A wasi:sockets `result<_, error-code>` puts the error-code at byte
1 (a handle, tuple or address payload puts it at 4, a u64 count at 8);
the wasm socket bodies read the byte the result's shape names,
so a refused bind or dial reports its errno rather than whatever the area
held.

The datagram sockets (#9853) are `udp_bind(addr, port)` (a socket bound
to addr:port, the unspecified address for every interface and port 0 for
one the host picks, or -errno), `udp_connect(fd, addr, port)` (fix the
peer: 0 or -errno), `udp_sendto(fd, addr, port, data)` (one datagram to
addr:port, or to the peer when `addr` is empty: the bytes accepted, or
-errno) and `udp_recvfrom(fd, buf, from)` (one datagram into the `u8[]`
`buf`, up to its length, and the sender into a `from` of nineteen bytes
or more: the family at 0, 4 or 6, the address's network-order bytes from
1, four or sixteen with the rest zero, and the port at 17, high byte
first: the byte count, or -errno). `tcp_close` and `tcp_local_port` take
a datagram socket too, and
std/net wraps the four as `udp_socket`, `set_peer`, `send_to`, `send`,
`recv_from`, `recv`, `local_port` and `close`. The same on every target,
with these divergences: on wasm a datagram "fd" is the tcp record with a
kind word of 2 or 3 at offset 12, `tcp_socket_ctl` on one answers
`-ENOTSUP` for every op (wasi:sockets 0.2 has no keep-alive, shutdown or
blocking mode on a udp socket), a `udp_connect` that the host refuses
leaves the socket without streams until the next one succeeds, and
`udp_recvfrom` blocks on the incoming stream's pollable where the natives
block in recvfrom(2), so `set_nonblocking` has no udp arm there; on Darwin
a `udp_sendto` naming an address on a connected socket is refused with
`EISCONN` where Linux sends it, so a connected socket sends with an empty
address on every target; and the Go interpreter keeps a raw descriptor per
datagram socket, so its errnos are the host's like the natives'.

`udp_bind_with(addr, port, reuse_port)` is `udp_bind` with `IPV6_V6ONLY`
cleared on an IPv6 socket, so `::` takes both families, and `SO_REUSEPORT`
set before the bind when `reuse_port`, so each worker process can bind its
own socket on one port; Linux then hashes each sender's address and port
to one of them. It sets no `SO_REUSEADDR`, which on a Linux datagram socket
lets two sockets share a port with no balancing, so with `reuse_port` false
a held port is refused as `udp_bind` refuses it. On wasm `reuse_port` is
not read, as for `tcp_listen_with`: wasi:sockets has neither control, and
a port is one socket's.

`udp_bind_shared(addr, port)` is `udp_bind_with(addr, port, true)` with
`SO_REUSEADDR` also set before the bind. On Linux, a socket with only
`SO_REUSEPORT` cannot bind a port that a socket with only `SO_REUSEADDR`
holds. Android and Avahi hold the mDNS port 5353 in that way, so
`mdns.open` uses this bind. A server port must not use it: any user can
then bind the same port.

`tcp_connect_with(addr, port, nonblocking)` is a connect to addr:port, or
with `nonblocking` a non-blocking socket whose connect is only started: the
descriptor comes back while the connect is under way (-errno only when it
could not start), and control op 5 says how it ended: 0 once a peer is
attached, `-EINPROGRESS` while none is and no error is pending, else the
`-errno` it failed with, read once through `SO_ERROR`. On wasm the started
connect is the record with kind 4 at offset 12 (start-connect done,
finish-connect not yet), op 5 runs finish-connect (a `would-block` is
`-EINPROGRESS`, 26 in the WASI numbering) and on success gives the record
its streams; `tcp_close` on such a record drops the socket alone. The Go
interpreter dials through the net package before answering, so its op 5
is 0 at once and a refused dial is reported by `tcp_connect_with` itself.
Waiting for a started connect is a loop over op 5 today: the readiness
builtins watch readability only; the reactor floor below watches writability too.
std/net wraps the three as `connect`, `connect_start` and `connect_result`.

`unix_listen(path, backlog)` and `unix_connect(path)` are the Unix-domain
sockets: a stream listener at a filesystem path and a connection to one,
each a descriptor or -errno (-ENAMETOOLONG for a path longer than the
address holds, 107 bytes on Linux and 103 on Darwin, before any socket
exists; a held path is -EADDRINUSE, and the socket file is not unlinked
first), which `tcp_accept`, `tcp_recv_into`, `tcp_send_bytes` and `tcp_close` take.
Fern bodies in `asmcore.fern` (Darwin leads the address with sun_len) and
the net package in the Go interpreter. Native only: the `unix` capability is
in no wasi profile, so E066 refuses them on both wasm worlds at check time,
and std/net's `listen_unix`, `connect_unix` and `accept` wrap them.

The **reactor floor** is a readiness set that outlives one wait:
`reactor_new()` (epoll on Linux, kqueue on Darwin, a table of wasi:io
pollables on wasm, an epoll or kqueue set over the handles' descriptors in
the Go interpreter), `reactor_ctl(r, op, fd, arg)` (op 1 watches `fd` for the
interest in `arg`, 1 readable and 2 writable, op 2 stops watching it, op 3
closes the set) and `reactor_wait(r, events, timeout_ms)`, which fills
`events` with (fd, readiness) pairs, readiness 1 readable, 2 writable and 4
an error or hang-up, and answers the pair count, 0 on the timeout (-1 waits
without one), or -errno. Fern bodies natively; on wasm a
watch subscribes the pollables a record's kind names (a listener or a
connect under way through tcp-socket.subscribe, a connection through its
input and output streams, a datagram socket through its datagram streams)
and a wait polls them with a timer for a finite timeout. Two rules hold on
every target. First, a host can report readiness spuriously, so a reader reads
until -EAGAIN. wasmtime does this after a read that did not drain the socket.
wasmtime 51 also does it for a new connection before its first read. Second,
when a program closes a socket, each set that watches it stops, as close(2)
does for epoll and kqueue: on wasm, where the pollables a watch holds are children of the
socket's streams, `tcp_close` unwatches it from each live set first. Behind
it, `tcp_recv_into(fd, buf)` is
the owned-buffer read: the bytes read into the caller's `u8[]`, 0 at EOF,
-EAGAIN (wasi's 6) when nothing is queued and the socket is non-blocking,
else -errno; a blocking socket waits for bytes or the end of the stream on
every target. A signal is a readiness event
too: `reactor_ctl` op 4 watches signal `fd` and answers a descriptor op 5
wants back, and the set reports a delivery as the pair (-signal, 1). On
Linux the signal is blocked and read through a signalfd the set holds
beside -signal in its event's data word; on Darwin it is ignored, so its
default action cannot end the process, and kqueue's EVFILT_SIGNAL records
each delivery; the Go interpreter turns os/signal deliveries into bytes on a
pipe the set watches; wasm, which has no signals, answers -ENOTSUP. Op 6
reports the parent's exit as that SIGTERM pair: PR_SET_PDEATHSIG on
Linux, EVFILT_PROC's NOTE_EXIT on Darwin (the Go interpreter waits on it in
a kqueue of its own and raises SIGTERM), -ENOTSUP on wasm. The
Driver seam wraps the floor as `watch`, `unwatch`, `wait`, `watch_signal`,
`unwatch_signal`, `watch_parent` and `close` (std/async), std/sim scripts readiness for
its leg with `ready_at`, and the serve loops run on it.
A program that has its own loop uses `std/reactor`.

`ring_new(entries)`, `ring_ctl(ring, op, fd, arg)` and `ring_wait(ring,
events, timeout_ms)` are the same floor over an io_uring
(docs/NET-P7-IO-URING-PLAN.md): the ops, readiness bits and pairs are the
reactor's, plus op 7, the ring's own descriptor, and the handle is an `i64`,
the address of the state the Linux body maps. A watch is a single-shot
`POLL_ADD` re-armed as its completion is read, so readiness is
level-triggered as epoll's is. `ring_recv(ring, fd, buf)` is the read for a
descriptor watched with interest 8: a multishot `RECV` from a ring of
provided buffers fills a queue on the descriptor, the wait reports it
readable while the queue holds bytes, and the read takes them before the
socket's. `ring_send_zc(ring, fd, data, from)` writes `data[from:]` by
`IORING_OP_SEND_ZC` and answers the slot whose result, notification and
release `ring_ctl` ops 8 to 10 read; the caller keeps `data` until the
notification. They are the `uring` capability, which only the Linux
and Android profile grants, so E066 refuses them on Darwin and wasm. Both
interpreters answer ENOSYS, as a kernel without io_uring or under a seccomp
profile refusing it does. std/async reaches them under a `target_os()`
branch, so `async.real_driver_io_uring()` builds everywhere and keeps the
reactor where there is no ring. qemu-user implements no io_uring, so an
arm64 binary under qemu takes the reactor too.

Per target, every socket primitive is provided as follows. "Fern body" is
the one body in `asmcore.fern` over the syscall floor, the same on
x86-64-linux and arm64-linux and on arm64-darwin with its sockaddr length
byte, option numbers and `MSG_NOSIGNAL` value. wasi-http is the proxy world,
whose profile grants none of `tcp`, `unix` or `reactor`, so E066 refuses each
of these at check time there.

| Primitive | Linux natives | arm64-darwin | wasm32-wasi | wasi-http | `fern-oracle -interp` |
| --- | --- | --- | --- | --- | --- |
| `tcp_accept`, `tcp_local_port`, `tcp_close`, `tcp_pollable`, `tcp_send_bytes` | Fern body; `tcp_pollable` answers the descriptor itself | Fern body; `tcp_pollable` answers the descriptor itself | wasi:sockets/tcp bodies (`wasm_ir.fern`); a "fd" is the 20-byte record (a datagram socket's is 16 bytes) | E066 | net package |
| `tcp_accept_with(sock, nonblocking)` | Fern body: one `accept4(2)` with `SOCK_CLOEXEC`, and `SOCK_NONBLOCK` when asked | Fern body: `accept(2)`, then `fcntl(2)` for `FD_CLOEXEC` and, when asked, `O_NONBLOCK` | the `tcp_accept` body with the record's blocking flag set from the argument | E066 | net package; the connection is marked non-blocking when asked |
| `tcp_listen_with`, `tcp_connect_with` (byte address) | Fern body | Fern body | `__fern_ip_flat` then start-bind or start-connect; a started connect is kind 4 | E066 | net package, `JoinHostPort`; a started connect is finished before answering |
| `tcp_socket_ctl` | Fern body; op 7 answers 0 on a datagram socket; ops 10, 11 and 12 set `UDP_GRO`, `IP_RECVTOS` and `IPV6_RECVTCLASS`; ops 13 to 18 set the IPv4 and IPv6 multicast TTL, loopback and sending interface, the IPv4 interface as an `ip_mreqn` | Fern body; op 7 answers 0 on a datagram socket; ops 10 to 12 `-EINVAL`; ops 13 to 18 set the multicast options, the IPv4 interface through `IP_MULTICAST_IFINDEX` | ops 2, 4, 5 and 7 through wasi:sockets, op 3 a flag in the record; 1, 6 and 13 to 18 `-ENOTSUP`; every op `-ENOTSUP` on a datagram record, op 7 0 | E066 | net package controls; op 3 makes `tcp_recv_into` and `tcp_send_bytes` one read(2) or write(2) on the descriptor, so a send answers what the kernel took or -EAGAIN; op 5 answers 0 at once; op 6 reads the host's send queue; op 7 keys `RemoteAddr`, 0 on a datagram socket; ops 10 to 12 set the options, op 10 `-ENOPROTOOPT` off Linux |
| `tcp_addr_into` | Fern body: one `getsockname(2)` or `getpeername(2)` | Fern body | `local-address` or `remote-address` of the tcp or udp socket, -EINVAL as 28 | E066 | `getsockname` or `getpeername` on the descriptor |
| `tcp_recv_into` | Fern body, `read(2)`, -errno on failure | Fern body | non-blocking read on the input stream; while it is empty, a wait on the stream and another read, or `-EAGAIN` on a non-blocking socket; `-EIO` on a stream error | E066 | a read through the descriptor |
| `udp_multicast(sock, op, iface, group)` | Fern body: op 1 joins and op 2 leaves the 4-byte or 16-byte group on the interface with index `iface`, through `IP_ADD_MEMBERSHIP` with an `ip_mreqn` or `IPV6_ADD_MEMBERSHIP` and their drop options | Fern body: `MCAST_JOIN_GROUP` and `MCAST_LEAVE_GROUP` with a `group_req` packed to 4 bytes | E066: no `multicast` | E066 | the same options as the native body of the host |
| `tcp_ktls` | Fern body: `setsockopt` for the `tls` upper-layer protocol and each direction's keys, `sendmsg` and `recvmsg` with the record type as a control message | E066: no `ktls` | E066: no `ktls` | E066 | `-ENOSYS` |
| `tcp_sendfile` | Fern body, `sendfile(2)`, the file advanced by what the socket took | Fern body, the position read and moved around Darwin's offset-and-length form | `-ENOTSUP`: the serve loop reads the file and sends the piece | E066 | a read of the open file then one socket write, the file moved back over what the socket did not take |
| `tcp_send_buf` | Fern body, one `sendto(2)` of the builder's bytes from `from` | Fern body | the builder's bytes written to the output stream in place, as `tcp_send_bytes` writes an array: all of them on a blocking socket, what `check-write` permits on a non-blocking one | E066 | one socket write of the builder's bytes |
| `udp_bind`, `udp_connect`, `udp_sendto`, `udp_recvfrom` (byte address) | Fern body | Fern body; `EISCONN` for a named address on a connected socket | wasi:sockets/udp bodies (`wasm_ir.fern`); `recvfrom` blocks on the incoming pollable | E066 | raw descriptors, the kernel's errnos |
| `udp_bind_with` | Fern body | Fern body, Darwin's option numbers | `udp_bind`; `reuse_port` not read | E066 | raw descriptor, the options set before the bind |
| `udp_bind_shared` | Fern body | Fern body, Darwin's option numbers | E066: no `multicast` | E066 | raw descriptor, both options set before the bind |
| `udp_sendmmsg(sock, addrs, data, lens)` | Fern body: one `sendmmsg(2)` over every message, `lens` holding three words per message; a message whose segment size is set carries a `UDP_SEGMENT` control message, so the kernel splits it into datagrams, and one whose TOS byte is set carries `IP_TOS` for an IPv4 or v4-mapped peer and `IPV6_TCLASS` otherwise | E066: no `mmsg` | E066: no `mmsg` | E066 | one `Sendto` per message, or per segment of a message whose segment size is set, a TOS byte through `Sendmsg` |
| `udp_recvmmsg(sock, buf, froms, lens)` | Fern body: one `recvmmsg(2)` with `MSG_WAITFORONE` over as many message slots as `lens` has records of three words, each slot an even share of `buf`; a message the kernel coalesced under `UDP_GRO` reports its segment size, and the TOS byte arrives when socket op 11 or 12 asked for it | E066: no `mmsg` | E066: no `mmsg` | E066 | one `Recvmsg` per slot, the first in the socket's own mode and the rest without waiting |
| `unix_listen`, `unix_connect` | Fern body | Fern body, `sun_len` head | E066: no `unix` | E066 | net package |
| `vsock_connect(cid, port)` | Fern body, `AF_VSOCK` | E066: no `vsock` | E066: no `vsock` | E066 | `-ENOSYS` |
| `reactor_new`, `reactor_ctl`, `reactor_wait` | Fern body, epoll | Fern body, kqueue | a table of wasi:io pollables; signals `-ENOTSUP` | E066: no `reactor` | an epoll or kqueue set over the handles; signals through a pipe |
| `ring_new`, `ring_ctl`, `ring_wait`, `ring_recv`, `ring_send_zc` | Fern body, io_uring (kernel 6.1 setup flags), `-ENOSYS` or `-EPERM` where the kernel refuses it | E066: no `uring` | E066: no `uring` | E066: no `uring` | `-ENOSYS` |

On arm64-darwin `poll(fds, timeout_ms)` reaches `kqueue`/`kevent`
(`asmcore.fern`'s `rt_src_poll_kqueue`). It ignores negative fds and failed
registrations, returns the lowest ready caller index (including duplicate
fds), and supports zero, positive and negative timeouts. The temporary kqueue
and event storage are released on each call. Linux uses `poll` on x86-64 and
`ppoll` on arm64; wasm polls WASI pollables. The persistent reactor is the
`reactor_*` floor above; `poll` remains the one-shot wait the async
combinators use.

On wasm `poll` implements its timeout by adding an owned monotonic-clock
timer to the borrowed pollable list. A timer-only
result returns `-1`; a negative timeout creates no timer. Milliseconds are
widened before conversion to nanoseconds, and each call releases the temporary
list, returned indices, return area and timer. Direct `wasm_poll` remains an
indefinite wait.

`poll` is the `now` capability: its timeout is a wakeup driven by a clock,
and the tokens it waits on carry their own capability (`tcp_pollable` is
`tcp`). `wasm_timer_pollable`, `wasm_pollable_drop`, `wasm_block` and
`wasm_poll` are the `pollable` capability, the wasi:io pollable a wait blocks
on, which only the two wasi profiles grant, so E066 refuses them on the
natives and the freestanding targets. A native readiness token is the
descriptor itself, a native deadline is the wait's timeout, and `timer_fd`
is the native timer. A program reaches all of these through `std/poll`.
`std/async` reaches the timer and the drop under a
`target_os()` branch. Both interpreters answer them as a host without
pollables would: -1 for a timer and a `wasm_poll`, 0 for a block and a drop.

## CPU baseline

Fern emits **static binaries with no runtime CPU dispatch**, so every
instruction a backend selects is a hard requirement of the produced binary —
an unavailable one is a SIGILL at first execution, not a slow path. The
baselines are therefore a project-level decision, recorded here rather than
inside a codegen switch:

| backend | baseline | what it buys |
| ------- | -------- | ------------ |
| arm64 / arm64-darwin | ARMv8.2-A with the cryptographic extensions, half-precision floating point (FEAT_FP16) and the dot product of bytes (FEAT_DotProd) | `clz`, `rbit`, the SIMD-side popcount (`cnt` + `addv`), `crc32`, LSE atomics, the carry-less multiply `pmull` / `pmull2` in its `.1q` form, the AES rounds `aese` / `aesmc`, and the SHA-256 instructions `sha256h` / `sha256h2` / `sha256su0` / `sha256su1` (the SHA-512 ones, FEAT_SHA512, are not in the baseline). This one IS a raise: FEAT_AES (which carries FEAT_PMULL) stays optional in every ARMv8-A and ARMv9-A profile, and taking it is what drops the Raspberry Pi. |
| x86-64 | **x86-64-v3 plus AES-NI and the SHA extensions** — Intel Ice Lake 2019 (servers: Ice Lake-SP 2021), AMD Zen 2017 | `popcnt` (SSE4.2), `lzcnt` / `tzcnt` (BMI1), `rorx` (BMI2), `pshufb` (SSSE3), the SSE4.1 `roundsd` and `pblendw`, SSE2 floating point, `pclmulqdq`, `aesenc` / `aesenclast` / `aeskeygenassist`, `sha256rnds2` / `sha256msg1` / `sha256msg2` / `sha1rnds4` / `sha1nexte` / `sha1msg1` / `sha1msg2`, and the **AVX2** 32-byte loops the byte kernels already emit. |
| wasm | core wasm 2.0, fixed-width SIMD included, plus the tail calls of wasm 3.0 | the `v128` family — `v128.load`, `i8x16.splat`, `i8x16.eq`, `i8x16.bitmask` and siblings. SIMD is part of the 2.0 standard rather than an option, and every engine Fern targets (wasmtime, and browsers since 2021) enables it unconditionally, so this is the same kind of floor as arm64's Advanced SIMD. `return_call` and `return_call_indirect` let a call in tail position end its frame. wasmtime enables tail calls by default, as do Chrome 112, Firefox 121 and Safari 18.2. |

The wasm baseline leaves out the other post-MVP core proposals. Each one waits for a consumer or is rejected:

| proposal | state |
| -------- | ----- |
| memory64 | Not emitted. A program that needs more than 4 GiB is its consumer (#16319). |
| exception handling | Not emitted. Fern has no exceptions, and an abort does not unwind. |
| stringref | Not emitted. A Fern string is a reference-counted box in linear memory, and stringref adds a second representation for a JavaScript host. |
| wasm-GC | Rejected. Fern manages memory with reference counts (`docs/RC-DESIGN.md`), not a host collector. |
| relaxed SIMD | Rejected. Its results can change from one host to a different host, and each backend must give the same result. |

### The census of emitted instructions

Each row of the assembler tables in `internal/tables/x86tbl` and
`internal/tables/arm64tbl` gives the CPU feature that its instruction needs.
`Baseline` in each package is the set of features in the table above.
`internal/testing/cpubaseline` reads each instruction of an image with GNU
objdump and finds its row. It refuses an instruction whose feature is not in
`Baseline`, and an instruction that has no row.
The census runs on each case of the conformance corpus and on the build of the
compiler (`docs/TEST-GATES.md`). It covers x86-64 and arm64, for Linux, Android
and Darwin.

The census permits two groups of instructions above the baseline:

- An instruction in the hint space, which an older CPU runs as a NOP:
  `paciasp`, `autiasp`, `xpaclri`, `bti` and `endbr64`. Its row has `Hint`.
- The memory tag instructions of an arm64 `-harden` image. The corpus leg for
  that build names `FEAT_MTE2`. No other leg permits it.

The code of an image holds two groups of words that are not instructions.
The census finds them and does not read them:

- A constant in an arm64 literal pool. A PC-relative load is the only reader
  of a pool word, so the target of each such load is a constant.
- The signature word ahead of each indirect-call stub of a `-harden` image
  (`docs/security/CFI.md`). The census finds a stub by its landing pad and
  the jump after it.

A change to the layout of a stub changes `x86Signatures` and
`arm64Signatures` in `internal/testing/cpubaseline` in the same pull request.

A change to a baseline changes `Baseline` and the table above in the same
pull request. It also changes the CPU model of the emulator.

### The CPU model of the emulator

Each test that runs a program on an emulated CPU uses the model nearest to
the baseline, not `max`. The names are `Arm64BaselineCPU` and
`X86_64BaselineCPU` in `internal/testing/e2eharness`. The package sets
`QEMU_CPU` for the user-mode emulators, and each `qemu-system` command line
gives the model with `-cpu`. A program that needs an instruction above the
model stops with SIGILL.

| ISA | model | features above the baseline that the model has | baseline features that the model does not have |
| --- | ----- | ---------------------------------------------- | ---------------------------------------------- |
| arm64 | `cortex-a76` | FEAT_LRCPC | none |
| x86-64 | `EPYC-v1` | SSE4a, ADX, RDRAND, RDSEED, CLFLUSHOPT, FSGSBASE | none |

No qemu model is the baseline exactly. The emulator does not stop an
instruction from the third column. The census does, because it refuses each
feature that is not in `Baseline`.
The x86-64 name has three switches, `misalignsse=off`, `topoext=off` and
`xsavec=off`. The emulator does not have these three features of the model.
It writes a message to stderr for each one that stays on.

An arm64 `-harden` image is the exception. It uses PAC, BTI and MTE, which
are above the baseline. A CPU without them runs the image with those
protections off, and a test of a protection must have the fault. Thus the
harness runs an image on the `max` model when its GNU property note asks for
BTI or PAC. The census is the gate for the other instructions of such an
image.

The first line of each arm64 assembly file is `.arch armv8.2-a+crypto+fp16+dotprod`.
Thus GNU as and the LLVM assembler accept the output of `-emit asm` with no
`-march` flag.
A `-harden` file for Linux or Android adds `+memtag` to that line, for the memory tag instructions.
Those instructions run only where the process has a tag check mode (`docs/security/MTE-DESIGN.md`).
The internal assembler accepts those two lines and refuses each other `.arch` line.

**LZCNT / TZCNT have a failure mode POPCNT does not, and it is the reason to
state the baseline rather than assume it.** Below the baseline, POPCNT is an
invalid opcode and faults. LZCNT / TZCNT are the *same opcodes* as the 386-era
BSR / BSF distinguished only by a mandatory `F3` prefix — an older CPU ignores
the prefix and executes BSR / BSF, which answer a different question and are
undefined at a zero input. So a sub-baseline CPU miscomputes **silently** there
instead of crashing.

**The x86-64 level is what the backend already emits, not a raise.** The
self-host's byte kernels (`__fern_count_byte`, `__fern_memchr`,
`__fern_rmemchr`, `__fern_ascii_run`) run 32-byte AVX2 main loops —
`vmovdqu` / `vpcmpeqb` / `vpbroadcastb` / `vpmovmskb` on `ymm`, with no cpuid
check anywhere — ahead of their 16-byte SSE2 ones, through the five VEX forms
its in-process assembler encodes (`x86_native.fern`), and the `clz` / `ctz` /
`popcount` ops lower to `lzcnt` / `tzcnt` / `popcnt` and a rotate by a constant
whose operand stays live to BMI2's `rorx`, so its output sits at v3.

x86-64-v3 is the standard name for the class that has it, and no real
part carries AVX2 without v3's other bits. The AMD floor moves with it: Jaguar
and Piledriver are AVX1 parts and never ran this output.

**AES-NI is a raise, and it drops no hardware.** The psABI levels leave AES-NI
out of every one of them, v4 included, so std/crypto/aes_gcm's kernels
(`__aes_expand_key`, `__aes_ctr32`, `__aes_dec_blocks`) take it as a separate bit (#9858). Every
AVX2 part from Intel and AMD has it — the Pentium and Celeron lines that
shipped without AES-NI also shipped without AVX — so the parts the v3 floor
admits are the parts this one admits. The reason not to do without it is
constant time: a table-driven software AES leaks its key through the cache,
and the constant-time software wasm runs instead seals about 25 MB/s under
wasmtime where the instructions seal about 1.1 GB/s (x86-64, 64 KiB messages,
2026-10-07).

wasm has no AES or carry-less multiply instruction, so its AES-GCM kernels are
software that never branches on or indexes by a secret: a bitsliced AES over
`i64`, four blocks a pass, and a GHASH that multiplies a bit at a time under
masks (`compiler/wasm_aes.fern`).

**The SHA extensions are a raise, and they drop hardware.** Intel client
parts have them from Ice Lake (2019). Intel server parts have them from Ice
Lake-SP (2021), and AMD parts from Zen (2017). Thus Haswell to Comet Lake client
parts and Skylake-SP to Cascade Lake server parts cannot run the x86-64
output. The owner took this raise for #17029. On the same machine,
PBKDF2-SHA256 with 200 000 iterations takes 21 ms on the SHA extensions and
29 ms in OpenSSL 3.0. The SSSE3 kernel that they replace took 73 ms.

SHA-256 runs `sha256rnds2`, `sha256msg1` and `sha256msg2` on x86-64
(`__fern_sha256_hw_blocks`) and the SHA-256 instructions on arm64
(`__sha256_hw`, #10615). SHA-1 runs `sha1rnds4`, `sha1nexte`, `sha1msg1` and
`sha1msg2` on x86-64 (`__fern_sha1_hw_blocks`) and the SHA-1 instructions on
arm64. Wasm runs the generated rounds of std/crypto for both.

`std/crypto`'s `Sha1x8` hashes eight
messages at once (`__sha1x8_hw_blocks`). On x86-64 its kernel runs the eight
lanes in the 32-bit lanes of the AVX2 registers. On arm64 it runs the lanes
one after another on the SHA-1 instructions. On wasm the lanes run through
the generated rounds.

`std/crypto`'s `Sha256x8` does the same for SHA-256
(`__sha256x8_hw_blocks`), on a state of eight words for each lane. On x86-64
and arm64 its kernel runs the lanes one after another on the SHA-256
instructions. That is faster than eight lanes in the AVX2 registers: on
x86-64 one lane hashes 1 MiB in 593 us, and eight AVX2 lanes took 672 us for
the same bytes. SHA-1 keeps the AVX2 kernel, which takes 297 us for 1 MiB
against 542 us for one lane on `sha1rnds4`. On wasm
`__sha256x8_hw` is false, and `Sha256x8` runs each lane through the generated
rounds.

ChaCha20 runs in one kernel on each backend (`__chacha20_xor_into`). It XORs
the key stream over a range of a byte array in place. On x86-64 the kernel
does eight blocks at a time in the 32-bit lanes of the AVX2 registers. On
arm64 it does four blocks at a time in the NEON registers. On wasm it does
one block at a time in `i32` locals (`compiler/wasm_chacha.fern`).

The ChaCha20 kernels have no table and no branch on the key or the text.
Thus they do not leak through the cache or the branch predictor.

Poly1305 runs in one kernel on each backend (`__poly1305_blocks`). It absorbs
a range of a byte array into a 40-byte state. From 256 bytes, the x86-64
kernel does four blocks at a time in the 64-bit lanes of the AVX2 registers.
These lanes hold limbs of 26 bits. Below that, and for the blocks after the groups of four,
it does one block at a time on `mulx` (BMI2) in 64-bit limbs. On arm64 it does
one block at a time on `mul` and `umulh` in 64-bit limbs. On wasm it does one
block at a time in `i64` locals, in limbs of 26 bits
(`compiler/wasm_poly.fern`).

The Poly1305 kernels have no table and no branch on the key or the message.
The length of the message alone selects the path.

The AEAD of RFC 8439 runs in two kernels on each backend
(`__chacha20_poly1305_seal_into` and `__chacha20_poly1305_open_into`). Each
kernel seals or opens a range of a byte array in place in one pass.

On x86-64 the kernel computes Poly1305 on `mulx` in the general registers,
among the AVX2 rounds of ChaCha20. A group of eight blocks gives 512 bytes of
key stream. Poly1305 takes 512 bytes of ciphertext in the same group. On arm64 the kernel
computes Poly1305 on `mul` and `umulh` among the NEON rounds, with groups of
256 bytes. Thus the vector units and the multipliers work at the same time. On
wasm the kernel calls the ChaCha20 and Poly1305 code above in turn
(`compiler/wasm_poly.fern`).

On one core of the dev container (Xeon, AVX-512 present but not used), the
x86-64 kernel seals 2.9 GB/s over 64 KiB. The two kernels in turn do
2.3 GB/s.

One Montgomery product runs in one kernel on each backend (`__mont_mul`). It
takes two values and a modulus as arrays of 64-bit limbs, and gives a new
array. The x86-64 kernel uses `mulx` (BMI2) and `adc`. The arm64 kernel uses
`mul`, `umulh`, `adds` and `adc`. The wasm kernel takes each high half from
four products of 32-bit halves (`compiler/wasm_mont.fern`).

Only the limb count steers a branch in the Montgomery kernels, so they do not
leak a limb. `std/crypto/montgomery` uses the kernel for RSA, ECDSA and the
TLS key share.

The scrypt BlockMix runs in one kernel on each backend
(`__scrypt_block_mix`). The kernel keeps the 16 words of each 64-byte block
in diagonal order, so each 16-byte row is a diagonal of the Salsa20 matrix.
The x86-64 kernel keeps the four rows in `xmm0` to `xmm3` and rotates with
`vpslld` and `vpsrld`. The arm64 kernel uses `shl` and `sri`, and `ext`
turns the rows between the column and the row rounds. The wasm kernel holds
the 16 words in locals. Only the block size r steers a branch.

Products of matrices of blocks run in one kernel on each backend
(`__block_rows`). A block has 34 bytes: a scale in half precision and 32
signed bytes, which is the type Q8_0 of a GGUF file. The sum of the 32
products of a block is a whole number with no error.

Each number of the result has 4 sums, and block `b` adds to sum `b % 4`: its
whole sum times the product of its two scales, in one rounding. All backends
and both interpreters give the same bits, except for a scale that is not a
number.

The arm64 kernel makes the sum of a block with two `sdot` instructions
(FEAT_DotProd) and adds 4 blocks with one `fmla`. The x86-64 kernel widens
the bytes with `vpmovsxbw` and multiplies with `vpmaddwd` (AVX2), and adds 4
blocks with one `vfmadd231ps`. The wasm kernel uses `i32x4.dot_i16x8_s`, and
it rounds an `f64` sum to odd before the rounding to `f32`
(`compiler/wasm_half.fern`).

`__nibble_rows` is the same product for a matrix `w` of blocks of 18 bytes,
which is the type Q4_0 of a GGUF file: a scale in half precision and 16
bytes for 32 values of 4 bits. The low half of byte `k` is value `k`, and
the high half is value `16 + k`. A value is its 4 bits less 8. The input
`x` has the blocks of 34 bytes. The result has the bits of `__block_rows`
for the blocks with the same values and scales.

The arm64 kernel gets the two halves with `ushr` and `and`, and subtracts
8 before the two `sdot` instructions. The x86-64 kernel keeps the 4 bits
as they are: `vpmaddubsw` gives the sums of pairs of products, and a
second `vpmaddubsw` subtracts 8 times the sums of the bytes of `x`. No sum
of a pair is larger than an `i16`. The wasm kernel widens a block to 32
bytes and then uses the loop of `__block_rows`.

For 3 rows of `x` or more, the two native kernels change each row of `w`
to 32 bytes for each block one time (`__fern_nibble_many`). All the rows
of `x` then read those bytes. They are on the stack of the thread, and a
row of more than 960 blocks does not go there. The wasm kernel widens a
block for each row of `x`. There, software rounds each sum, and that is
almost all of the cost of a block.

The two x86-64 kernels collect the scales of 4 blocks with `vpinsrw`, and
not in memory. A load of 8 bytes from 4 stores of 2 bytes waits until the
stores are in the cache.

### The kernels of the attention

`__attend_dots` and `__attend_sums` are the two loops of an attention row
over a cache of keys and values. Each takes two views of `f32`, the count
of query heads, the places of one head of the cache, and one more count.
The cache keeps the keys of one head together, and the query head `h`
reads the head `h / (heads / kv_heads)` of the cache.

`__attend_dots` gives, for each query head, the sum of the products with
each of the first keys of its head. A sum has 16 parts, one for each place
in a run of 16 numbers. The parts 0, 4, 8 and 12 make one sum, and so do
the three groups after them. The kernel adds the 4 sums in pairs, and
then the numbers after the last full run in sequence.

`__attend_sums` gives, for each head, the sum of its values, each times
its weight. Each number of the result starts at 0 and gets its products in
the sequence of the values. In the two kernels each product and each sum
rounds one time, so no backend uses a fused instruction here. Each target
and both interpreters give the same bits (`internal/oracle/interp/attend.go`
is the model).

### Threads of the matrix kernel

On `x86-64-linux`, `arm64-linux` and the two Android targets,
`__block_rows`, `__nibble_rows`, `__half_rows`, `__bf16_rows`,
`__attend_dots` and `__attend_sums` give large work to helper threads. A product is large when it has 64 outputs or
more, and its rows times the bytes of its matrix `w` are 262,144 or more.
An output of `__attend_dots` is one key of one head, and an output of
`__attend_sums` is one number of one head. The other targets and the
interpreters use one thread.

The first large product of a process starts the helpers: one for each
processor that the process can use after the first, to a total of 4
threads. A process with one processor starts no helper. The runtime makes
each helper with `clone`, with a stack of 64 KiB from `mmap` and with all
signals blocked.

A helper runs only the loop of the kernel. It runs no Fern code, it
allocates nothing and it changes no reference count. Each thread takes
parts until none is left. A part of a matrix product is 16 outputs, and a
part of an attention kernel is one head. Each number of the result comes
from one thread with the same arithmetic, so the bits do not change with
the count of threads.

Between two products, a helper looks at the number of the job 2,000 times
and then sleeps on a futex. The thread of the program does a share of the
work, and it returns only when no helper is at work. A process that a fork
made has no helpers, and it starts its own at its first large product.

Products of half-precision matrices run in one kernel on each backend
(`__half_rows`), and `__half_of` rounds single precision to half precision.
Each number of the result has 16 sums in half precision, and each step
rounds once. All backends and both interpreters give the same bits, except
the sign and the high bits of a value that is not a number.

The arm64 kernel
uses `fmla` on `.8h` lanes (FEAT_FP16). It makes 4 rows and 2 outputs at a
time, or one row and 8 outputs. The x86-64 baseline has no arithmetic on
halves. That kernel converts with `vcvtph2ps` and `vcvtps2ph` (F16C), and
makes each sum rounded down and rounded up to find the correct half. The wasm
kernel rounds an `f64x2` sum (`compiler/wasm_half.fern`). The kernels on
x86-64 and wasm give correct bits, but they are not a fast path there. Use
single precision on those targets when speed matters.

`__bf16_rows` is the product for a matrix of BF16 numbers, with rows of
f32 numbers. A BF16 number is the high 16 bits of an f32 number, so the
kernel computes in single precision. Each number of the result has 8 sums,
one for each place in a run of 8 numbers. Each step is a fused product and
sum, which rounds once. Sums 4 apart are added first, then the pairs.

The numbers after the last full run are added in their sequence, each with
a fused step. All backends and both interpreters give the same bits, with
the same exception.

The arm64 kernel uses `fmla` on `.4s` lanes, and `zip1` and `zip2` with
zeros move a BF16 number to the high half of a lane. It makes 4 rows and 2
outputs at a time, or one row and 8 outputs. The x86-64 kernel uses
`vfmadd231ps` on 8 lanes for 8 outputs at a time, with `vpmovzxwd` and a
shift for the numbers of the matrix. The wasm kernel has no fused
instruction in its baseline. It makes each step in f64 and rounds the sum
to odd before it rounds to f32, so it is not a fast path.

Anything above this level (AVX-512, …) needs runtime dispatch first, and none
of it is used. AVX-512 is deliberately not taken: Intel removed it from
consumer parts at Alder Lake, so a v4 baseline would drop hardware a v3 one
keeps.

**The assemblers encode more than the baselines cover, on purpose.** An
assembler that cannot spell an instruction cannot be told to gate it, so
`x86_native.fern` and `arm64_native.fern` accept every mnemonic in the tables
`cmd/x86tblgen` / `cmd/arm64tblgen` generate from `internal/tables/x86tbl` /
`internal/tables/arm64tbl`, unconditionally; what a *code generator* may reach for is
the baseline's question, not theirs.

**What the arm64 raise cost, and what it did not buy.** The crypto extensions
are what `pmull.1q` needs (#9128), and the only declared hardware without them
was the Raspberry Pi — Broadcom omits them on the Pi 4 (BCM2711) and Pi 5
(BCM2712), which is a licensee choice rather than a core limitation, since
ARM's own A72 and A76 have them. Graviton 2 and later, Apple Silicon, and
mainstream Android SoCs all carry them. x86-64 paid nothing at all for the
matching `pclmulqdq`: it is Westmere-and-later, older than the Haswell line,
and the cut-down Haswell Pentium/Celeron parts that lack it also lack BMI1, so
the existing baseline already excluded them.

**FEAT_DotProd joined the arm64 baseline for the kernel over blocks of
bytes** (issue 21222). The owner of the project made the decision on
2026-12-26. Each arm64 part among the targets has it: Graviton 2 and later,
Apple Silicon, and the Android cores from Cortex-A55 and Cortex-A75. The
feature is optional in ARMv8.2-A, and ARMv8.4-A makes it mandatory.

**FEAT_FP16 joined the arm64 baseline for arithmetic on half-precision
lanes** (issue 21139). Each arm64 part among the targets has it: Graviton 2
and later, Apple Silicon, and the Android cores from Cortex-A55 and
Cortex-A75. The conversions `fcvtl` and `fcvtn` between half and single
precision are Advanced SIMD, so they did not need the raise.

**SVE is NOT in the arm64 baseline and cannot be, whatever else is raised.**
Apple Silicon has no SVE through M4, so the common denominator across Graviton,
Apple and Android tops out below it. "Modern" on this architecture means
ARMv8.2-A plus the optional feature bits every one of those parts implements —
it does not mean the newest instruction set ARM has published.

**qemu-aarch64 cannot remove the cryptographic extensions.** Each core model
that it offers executes `pmull v0.1q`. That is true of `cortex-a72` also, the
core of the Pi 4. The crypto bits are not a property that a command line can
set. So the emulator cannot show what a CPU below the baseline does with
an image. It does stop an instruction above the model ("The CPU model of the
emulator" above).

---

## Supported OS / runtime versions

We support only the **latest** version of each target's host OS or
runtime. The CI runner labels reflect that policy:

- Linux: pinned to `ubuntu-24.04` (x86_64) and `ubuntu-24.04-arm`
  (aarch64) rather than the floating `ubuntu-latest`, for the
  reason macOS is pinned. The pin is bumped in a dedicated PR.
- macOS: pinned to a specific recent label (currently
  `macos-15` = Sequoia, on Apple Silicon arm64). We deliberately
  do NOT use `macos-latest` because that floating label has
  shipped beta / regressed images in the past. The pin gets
  bumped in a dedicated PR after verifying the new version
  works (build + test + examples). Pinning to anything OLDER
  than what's currently in `.github/workflows/macos.yml` is
  explicitly not supported.
- wasm: `wasmtime` pinned to a specific version in `mise.toml`. Bumps
  land as part of the dep refresh cycle.

If a future macOS release breaks something:
1. **Preferred**: fix the codegen for the new version.
2. **Acceptable for short-lived breakages**: document the regression
   in this file's "Known limitations" section with a tracking PR
   reference.
3. **Not supported**: pinning CI to an older `macos-N` label to dodge
   the breakage.

---

## Known limitations

Items that are known-broken in some configuration but considered too
costly (or too speculative) to fix right now. Each entry should have a
concrete fix plan and a rough scope estimate.

### Line coverage (`-cover`) is x86-64-linux and arm64-linux only

`-cover` (#5548, `docs/COVERAGE.md`) instruments every executable source line
and every source-level conditional with counters and dumps the table at exit.
The self-host instruments the source (`cover.fern`), and the counter table
and its report are written on the raw-memory floor (`__raw_cover`,
`__raw_alloc`, `__raw_load_ptr`, …), which the wasm emitter does not lower.

The driver refuses `-cover` for every target but x86-64-linux and
arm64-linux, with exit 2, rather than producing an uninstrumented binary. A coverage run
that silently measures zero is the failure mode that refusal exists to
prevent.

Fix plan for wasm: the counter table and report as hand-written WAT helpers,
the way wasm serves the other raw-floor runtime helpers (`wasm_ir.fern`).
Scope: the report loop is the work — the counter bump itself is `i64.load` /
`add` / `store`.

### Shared objects (`-shared`) are Linux and Android only

`-shared` builds an ELF shared object for x86-64-linux, arm64-linux and
arm64-android, and every other target refuses it with exit 2. The object has
section headers, because Android's loader refuses a library without them.
Darwin has no writer for a Mach-O dylib, and wasm has no shared-object form;
a wasm library is a component's exports.

Fix plan for Darwin: an `MH_DYLIB` image from the Mach-O writer, with the
`-export` functions in its export trie.

### Profiling (`FERN_PROFILE`) is native executables on Linux and arm64-darwin only

The sampler installs a signal handler and an interval timer, and writes its
report through raw syscalls at exit, so it needs a native executable with a
host. Android, wasm and `-shared` builds refuse it with exit 2.

### Binary hardening (`-harden`) is the Linux and Android executables and shared objects, and wasm

On arm64-linux and arm64-android `-harden` adds BTI landing pads, the GNU
property note that enforces them, and return-address signing. On all four
targets it adds a stack canary in every framed function and a check on every
indirect call (`docs/security/CFI.md`). On x86-64 it also asks the kernel
for the shadow stack and continues without one where the kernel refuses
(`docs/security/SHADOW-STACK.md`). On wasm32-wasi and wasm32-wasi-http it
writes zero to each released block. Every other target refuses the flag
with exit 2. What is left (x86-64 CET, the runtime's hand-written frames) is
listed in `docs/HARDENING.md`.

### Build profiles (`-profile`) follow their flags

`-profile hardened` is `-harden -pie`, so the Linux and Android native
targets accept it and every other target refuses it with exit 2. `safe`, `diagnostic` and
`minimal` build wherever their flags build. The support table and the
measured cost of each profile per target are in
`docs/security/PROFILE-COSTS.md`.

### Position-independent executables (`-pie`) are x86-64-linux and arm64-linux

`-pie` writes an `ET_DYN` image at base 0 with no interpreter, which the
kernel loads at a random base, and a startup loop relocates the absolute
data words (`docs/security/PIE.md`). Android is position-independent
without the flag. Darwin, wasm and `-shared` refuse it with exit 2.

### A function on arm64 holds 128 MiB of code at most

A conditional branch on arm64 reaches 1 MiB, and a test-bit branch reaches
32 KiB. For a target that is farther, the assembler writes the inverted branch
over an unconditional branch (`arm64_asm_far_branch` in `arm64_native.fern`).
An unconditional branch reaches 128 MiB. A target that is farther than that is
a refusal that names the branch and the distance.

### Load segments align to the largest page of the target

An arm64 ELF image and each `-shared` object align their load segments to
64 KiB. An x86-64-linux executable uses 4 KiB. An x86-64-android executable
uses 16 KiB, because an Android kernel can use 16 KiB pages
(`elf_x86_android_page_align` in `elf.fern`).

### A signal number is the number of the host

`RealDriver.watch_signal` and the helpers of `std/signal` take a
`signal.Signal`, which holds the signal number of the host. `signal.of` gives
the signal of a number with no conversion. For a number that differs between
Linux and Darwin there is a function, for example `signal.sigchld()`. On
arm64-darwin the reactor ignores a watched signal, but it leaves the
child-exit signal at its default action, because Darwin reaps each child
itself when that signal is ignored.

### Heap exhaustion exits 125 on the natives, traps on wasm

The native targets exit 125 when the arena runs out (`.Lalloc_oom` in
`asm_ir.fern` and `asm_arm64_ir.fern`), and 123 with `fern: could not map the
heap arena (errno N)` when its first mmap fails (`.Lalloc_map_fail`).
`-heap-limit SIZE` sets the reservation of a native executable, from `1M` to
`16G`, and the same exit 125 reports the smaller arena when it is full
(`docs/security/ERASURE-AND-QUOTAS.md`). On wasm the flag sets the maximum of
the linear memory, from `1M` to `4G`. On wasm the equivalent event is
`memory.grow` returning -1, and `$__fern_alloc` raises `unreachable` there —
so the failure is attributable to the allocator, with its caller chain, but
the process dies as a trap rather than carrying a status
(`compiler/wasm_ir.fern`'s `$__fern_alloc`).

Fix plan: call `$__fern_proc_exit` with 125 instead of trapping. The cost is the
reason it has not been done — the import-free component core (mode 1 of
`wasm_ir.fern`'s module emitter) has no `$__fern_proc_exit`, so wiring the allocator
to it puts a WASI import into every allocating module. Scope: small in the
emitter, wide in what it perturbs.

### Stack: 1 GiB on the natives, and an overflow is reported

A native executable runs main on a stack of its own: 1 GiB of address space
mapped without reserve, so a page costs memory only once a call reaches it,
with a 1 MiB guard at its foot (`emit_stack_switch` in `asm_ir.fern` and
`asm_arm64_ir.fern`; the sizes are `asmcore.stack_size` and
`stack_guard`). A recursion a million calls deep runs. Where the system
refuses the mapping, startup stops the program with `fern: could not map
the stack` and exit 134, as it does for the arena
(`docs/security/STACK-GUARD.md`).

Running into the guard is reported rather than dying of a bare SIGSEGV:
`fern: stack overflow` and the backtrace, from the faulting instruction,
then exit 134 like the other fatal aborts. A handler on an alternate stack
tells the two apart by the fault address: one inside the guard is the stack
running out, and any other fault is left to kill the process as it did. On
wasm the engine owns the stack, and wasmtime reports its exhaustion as a
trap.

`fern -interp` gets the same stack, being a native program itself, once the
`fern` running it was built by a compiler with this runtime.

`__stack_left()` gives the bytes between the stack pointer and the guard, as
an `i64`. It gives -1 where the program does not own its stack: on wasm, in a
shared object, on a stack that the start code did not map, and in the
interpreters. The value is different on each target and for each build, so a
test must not compare it with a fixed number.

The interpreter stops a recursion with `fern: recursion limit` at 500,000
active calls (`MAX_CALL_DEPTH` in `compiler/interp.fern`). It also stops a
recursion when `__stack_left()` gives less than 8 MiB (`MIN_STACK_LEFT`). On
x86-64, one interpreted call of the smallest shape takes about 1.4 KB of the
stack, so such a recursion stops at the limit on calls. A call in a deeper
expression takes more stack, so such a recursion stops on the stack first, at
a number of calls that is different for each build (#18075). On wasm,
`__stack_left()` gives -1, and only the limit on calls applies.
`make distcheck` runs a recursion at the limit in the self-built compiler.

### Tail-call optimisation — every target

The typed lowering turns a self-recursive call in tail position, and a tail
call modulo cons, into a loop before any emitter sees the body
(`ssasem.tail_recursion`, #9692, #10462), so self-tail recursion runs in
constant stack depth on x86-64, arm64 and wasm
(`internal/testing/e2ecompiler/self_host_sem_tail_recursion_test.go`).
The constructions of one function can put the recursive result in different
payloads, as a tree insert does for its left and its right child. The loop
then carries the payload index of the open hole
(`internal/testing/e2ecompiler/self_host_sem_trmc_test.go`, `put`).
The construction that holds the recursive result can be a payload of the
returned construction, at any depth, when each construction between them has
the result type (`stutter` in the same test).

On wasm, a call whose result the function returns with no change is a
`return_call` or a `return_call_indirect` of the tail-call proposal. The
result can go to the return through a local and the ends of blocks. A
function with a shadow frame makes no tail call, because its callee can get
a window of that frame
(`internal/testing/e2ecompiler/self_host_wasm_tail_call_test.go`).

### Pointer-width handling on arm64-darwin's high heap — how it works

**The regime is testable without a Mac.** Linux honours the arena's mmap
address hint, so `__fern_alloc` puts the heap at 0x1000_0000 (256 MiB) and
every Linux lane runs with heap pointers that fit in 32 bits; macOS ignores
the hint and relocates the mapping above 4 GiB. A pointer handled 32 bits
wide is therefore correct on every cheap lane and wrong only on Apple
hardware. `FERN_HIGH_HEAP=1` in the compiler's environment raises the hint to
0x2_0000_0000 (8 GiB) at emit time (`asm_arm64_ir.fern`), and qemu-aarch64
honours the raised hint. The gates are `internal/testing/e2e/arm64_high_heap_test.go`
(`TestArm64HighHeap*`, picked up by the ordinary `-run TestArm64` selection)
and `internal/testing/e2ecompiler/self_host_arm64_high_heap_test.go`
(`TestSelfHostArm64HighHeap*`). What neither reproduces: only the arena moves,
so a truncation of a `.rodata`, image or stack address still needs the
`macos-15` lane, where the `map_heap_string_values` case in
`internal/testing/e2e/arm64_darwin_native_test.go` round-trips concat-built keys and
values through a `Map[string, string]`.

---

## Performance / memory wins

Tracked here because the language targets lightweight CLI tools
and edge-handler-style HTTP servers — every byte allocated per
request and every cycle on the hot path matters. Each entry has
a rough impact estimate (mem / speed) and a sketch of the
design. Mostly **breaking** changes — sequence
them with care.

### 1. Inline small strings (SSO)

**Impact:** zero-alloc for strings ≤ N bytes; significant for
short keys, status codes, header names. Every runtime-built
string is a heap allocation today: a string is a two-word box,
`[data, len]`, on the natives and one `[len][bytes]` block on
wasm, with no inline form on any target.

### 2. Per-instantiation Map entry sizing

**Impact:** `Map[i32, i32]` entries drop from 16 B → 8 B on the
natives (50% memory). `Map[i32, u8]` would drop further (4 B +
1 B = 8 B with alignment).

Every `core/map` entry is `2 * __ptr_width()` bytes whatever K
and V are (`internal/stdlib/core/map.fern.md`). Sizing it per
instantiation is the per-(K, V) monomorphisation in
`docs/MAP-SPECIALIZATION.md`.

### 3. Reduce the 4-byte length prefix to varint for short strings

**Impact:** small (saves 0–3 bytes per string), but cumulative
on JSON / HTTP payloads with many short field names. Probably
not worth the complexity. The 4-byte prefix is wasm's string
block; a native string box holds its length in a full word.

**Status:** mentioned for completeness; would interact with SSO
(Item 1 in this list).
