# Remote desktop

The modules of the remote desktop application of #19780: a macOS host and an
Android client on a local network. `docs/REMOTE-DESKTOP-PLAN.md` has the
inventory, the design decisions and the order of the work.

The modules here do not depend on a platform. [`mac/`](mac/) is the host
for macOS:

- `capture.fern` is a stream of pictures from ScreenCaptureKit, and
  `one_frame.fern` prints one picture.
- `keys.fern` and `input.fern` give the input events of a client to the
  system as CoreGraphics events, and `move_pointer.fern` checks them.
- `store.fern` keeps the private key of the host and the public keys of
  its clients in the Keychain.
- `remote_host.fern` sends the pictures of the display to a client and
  gives the input events of the client to the system. It prints an invite
  for a pairing as text and as a QR code.

[`android/`](android/README.md) is the client application for Android.
Two programs for Linux use the modules
from end to end.

| Module | What it does |
| --- | --- |
| `protocol.fern` | The messages of protocol version 1 and their encoding. `decode` checks each length and each value. |
| `record.fern` | Fragments of a message for the secure channel, and records with a length on the TCP stream. |
| `queue.fern` | A bounded queue for values that must all arrive, and a slot that keeps only the newest value. |
| `session.fern` | The secure channel: a pairing with a one-time secret (Noise XXpsk3), a later connection with kept keys (Noise IK), and sealed messages. |
| `link.fern` | One TCP connection with no wait in any call, and a limit on the bytes that wait for the socket. |
| `peer.fern` | One end of a session on a link: the handshake, then sealed messages in the two directions. The host end refuses a client that it does not keep, and a pairing when it shows no secret. |
| `endpoint.fern` | The host end and the client end: a peer with the host logic or the viewer logic, as one value that its owner steps in a loop. The host end sends no picture while the socket is busy. |
| `host.fern` | The host side of a session: the greeting, frames with a key frame on request, input events for the system, and a release for each key and button that is down when the session ends. |
| `viewer.fern` | The client side of a session: the picture on the screen, and a key frame request when a frame is lost. |
| `invite.fern` | The text that a host shows for a pairing: its address, its port, its public key and the pairing secret. |
| `source.fern` | A capture source with no display behind it. |
| `discovery.fern` | The announcement of a host with multicast DNS, and the query of a client for the hosts of the local link. |
| `serve.fern` | The host program: the arguments, one client at a time, and the pictures of a capture source that its caller gives. Its caller gets the input events. |

## Programs

`remote_host.fern` is a host with the capture source that has no display.
`remote_view.fern` is a client with no screen. It checks each picture
against the capture source and holds one key down. With a last argument
`screen`, it does not check the pictures: use it with the host for macOS.

```sh
bin/fern -o /tmp/remote_host examples/remote/remote_host.fern
bin/fern -o /tmp/remote_view examples/remote/remote_view.fern
KEY=$(printf '02%.0s' $(seq 32))
CLIENT=$(printf '01%.0s' $(seq 32))
SECRET=$(printf 'ab%.0s' $(seq 32))
/tmp/remote_host 127.0.0.1 47611 $KEY $SECRET &
/tmp/remote_view 127.0.0.1 47611 $CLIENT pair $SECRET 30
```

The host prints its port and its public key. The host accepts one pairing
with the secret. After the pairing, the client connects with `known` and
the public key of the host in place of `pair` and the secret. These keys
are examples: a key or a secret must come from a random source.

The host keeps the public keys of its clients in memory. With a file as
its eighth argument, it keeps them in that file (`clients.fern`), and a
client connects with `known` after the host starts again:

```sh
/tmp/remote_host 127.0.0.1 47611 $KEY $SECRET 0 "" 0 /tmp/remote_clients &
```

## Discovery

A host with a name announces the service `_fern-remote._tcp` with multicast
DNS (`std/mdns`) while it waits for a client. The host for macOS uses the
name of the computer. `remote_host.fern` takes the name as its sixth
argument. `remote_find.fern` asks the local link one time and prints one
line for each host that answers:

```sh
/tmp/remote_host 0.0.0.0 47611 $KEY $SECRET 0 "Desk" &
bin/fern -o /tmp/remote_find examples/remote/remote_find.fern
/tmp/remote_find
# found Desk 192.168.1.20 47611 HEX
```

Each of the three programs takes the index of a network interface as its
last argument. Give it on a computer with more than one network, or when
the system cannot select the interface for the group.

The last word is the public key that the host claims. Discovery is not
authentication: a client connects to the address, and the handshake checks
the key against the invite or against the key that the client kept.

A host that cannot open the multicast socket says so and accepts the clients that
know its address. The host does not answer queries during a session. The
client for Android asks for hosts when it starts with no invite and no
address. It connects to the newest kept host that answers, at the address
that the host announces. It cannot pair with a host that it finds, because
only an invite has the secret.

## Invite

A host shows an invite for a pairing as one line of text, and as a QR code
of that text:

```
fern-remote:1?host=192.168.1.20&port=47611&key=HEX&secret=HEX
```

The number after the colon is the protocol version. `key` is the public key
of the host and `secret` is the pairing secret, each as 64 hexadecimal
digits. The client for Android takes the text in the `invite` extra of its
Intent. It does not read the QR code.

## Wire format

All integers are in network byte order.

A record on the stream is a length of 2 bytes, then that number of bytes
(1 to 65535).

The client sends the first record. It has one byte: 1 for a pairing, 2 for a
connection with kept keys. The records after it are the messages of the
Noise handshake: three for a pairing, two for a connection with kept keys.
The prologue of the handshake is the text `fern-remote`, the protocol version
in 2 bytes, and the byte of the first record. After the handshake, each
record is one sealed fragment.

A fragment is one byte of flag, then at most 65518 bytes of a message. Flag 1
tells that more fragments of the same message follow. Flag 0 ends the
message.

A message is one byte of type, then its fields:

| Type | Message | Fields |
| --- | --- | --- |
| 1 | Hello | version (2), role (1), capabilities (4) |
| 2 | Stream | session (8), codec (1), width (2), height (2), depth (1) |
| 3 | Frame | sequence (4), timestamp in microseconds (8), flags (1), data |
| 4 | KeyframeRequest | none |
| 5 | Pointer | kind (1), button (1), x (2), y (2), dx (2), dy (2) |
| 6 | Key | state (1), HID usage (4), modifiers (1) |
| 7 | Text | 1 to 256 Unicode scalar values (4 each) |
| 8 | Ping | nonce (8) |
| 9 | Pong | nonce (8) |
| 10 | Error | code (2) |
| 11 | Bye | none |

## Tests

```sh
bin/fern -o /tmp/protocol_test examples/remote/protocol_test.fern && /tmp/protocol_test
bin/fern -o /tmp/record_test examples/remote/record_test.fern && /tmp/record_test
bin/fern -o /tmp/queue_test examples/remote/queue_test.fern && /tmp/queue_test
bin/fern -o /tmp/session_test examples/remote/session_test.fern && /tmp/session_test
bin/fern -o /tmp/link_test examples/remote/link_test.fern && /tmp/link_test
bin/fern -o /tmp/pipeline_test examples/remote/pipeline_test.fern && /tmp/pipeline_test
bin/fern -o /tmp/peer_test examples/remote/peer_test.fern && /tmp/peer_test
bin/fern -o /tmp/endpoint_test examples/remote/endpoint_test.fern && /tmp/endpoint_test
```

`TestSelfHostExampleRemoteUnit` and `TestSelfHostExampleRemoteLink` in
`internal/testing/e2ecompiler` run them on each target, with the sanitizer
and the leak check. The link, peer and endpoint tests use real TCP sockets
on the loopback address. `TestSelfHostExampleRemoteProcesses` runs the two
programs as two processes.
