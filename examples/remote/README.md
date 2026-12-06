# Remote desktop

The modules of the remote desktop application of #19780: a macOS host and an
Android client on a local network. `docs/REMOTE-DESKTOP-PLAN.md` has the
inventory, the design decisions and the order of the work.

The modules here do not depend on a platform. The host and the client do not
exist yet.

| Module | What it does |
| --- | --- |
| `protocol.fern` | The messages of protocol version 1 and their encoding. `decode` checks each length and each value. |
| `record.fern` | Fragments of a message for the secure channel, and records with a length on the TCP stream. |
| `queue.fern` | A bounded queue for values that must all arrive, and a slot that keeps only the newest value. |

## Wire format

All integers are in network byte order.

A record on the stream is a length of 2 bytes, then that number of bytes
(1 to 65535). After the handshake, each record is one sealed fragment.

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
```

`TestSelfHostExampleRemoteUnit` in `internal/testing/e2ecompiler` runs the
three on each target, with the sanitizer and the leak check.
