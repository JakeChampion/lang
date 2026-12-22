# Bluetooth LE logger

This directory has the first part of a Bluetooth LE sensor logger for
Android (#20875): the part that needs no phone. It is pure Fern with no
Android call, and all its tests run on the host.

It is not an app yet. [What it does not have](#what-it-does-not-have) lists
the parts that come later.

## What it has

| File | Contents |
|---|---|
| `uuid.fern` | The UUIDs of GATT: the short forms, the text, the bytes, and the constants of the profiles. |
| `profile.fern` | The decoders and the encoders of the values of the profiles. |
| `queue.fern` | The queue of GATT operations of one device, as a state machine. |
| `link.fern` | The connection that the app keeps: a state machine on the queue that connects again and subscribes again. |
| `session.fern` | The log of a session, the columns of a chart, and the summary. |
| `csv_file.fern` | The log as a CSV file. |
| `fit.fern` | The log as a FIT activity file. |

## The UUIDs

A `uuid.Uuid` has the two 64-bit numbers that `java.util.UUID` takes.
`from16` and `from32` put a short form into the Bluetooth base UUID.
`parse` reads the long form of 36 characters and the short forms of 4 or 8
hexadecimal digits. `from_bytes` and `to_bytes` use the byte sequence of an
advertisement, which has the least significant byte first.

The module has a constant for each service, characteristic and descriptor
that the app uses.

## The values of the profiles

Each decoder reads the bytes as the GATT Specification Supplement defines
them. Each encoder is the inverse of its decoder, because the peripheral mode
of the app sends these values.

| Characteristic | Function | What it gives |
|---|---|---|
| Heart Rate Measurement, `2a37` | `heart_rate` | The rate of 8 or 16 bits, the sensor contact, the energy, and the RR intervals in units of 1/1024 second |
| Body Sensor Location, `2a38` | `body_sensor_location` | The place of the sensor |
| CSC Measurement, `2a5b` | `csc` | The revolutions of the wheel and of the crank, with the event times in units of 1/1024 second |
| CSC Feature, `2a5c` | `csc_feature` | What the sensor measures |
| RSC Measurement, `2a53` | `rsc` | The speed in units of 1/256 m/s, the cadence, the stride length, the distance, and a flag for a run |
| Temperature, `2a6e` | `temperature` | Units of 0.01 °C |
| Humidity, `2a6f` | `humidity` | Units of 0.01 % |
| Pressure, `2a6d` | `pressure` | Units of 0.1 Pa |
| Battery Level, `2a19` | `battery_level` | Percent |

A decoder gives a `profile.Error`, and it does not stop the program, for
these values:

- A value that ends before the end of a field.
- A value with bytes after its last field.
- A number that the specification prohibits, such as a battery level of 101.

A decoder ignores the flag bits that the specification reserves. A
temperature and a humidity are `None` when the sensor sends the number for
"not known".

A sensor of the Cycling Speed and Cadence profile sends counts, not a speed. `wheel_turn` and `crank_turn`
take two samples that follow each other and give the revolutions and the
time between them. `speed`, `distance` and `cadence` use that result.

- The wheel count wraps at 32 bits, and the crank count and the event times wrap at 16 bits.
- A wheel count that goes down gives a negative speed: the wheel went back.
- Two samples with the same event time give `None`, because the sensor saw no new revolution.
- The event time wraps after 64 seconds. The caller must not compare two samples that are further apart than `EVENT_TIME_PERIOD_MS`.

## The queue

Android permits one GATT operation at a time on a connection.
`queue.fern` holds the operations of one device and starts each operation
when the operation before it has its answer.

The queue does no input and no output, and it reads no clock:

```fern
let (next, commands, reports) = queue.step(q, now, event);
```

`now` is in milliseconds. The transport does each command, and it gives
each callback of Android as an event. The user gives the `Open`, `Shut` and
`Submit` events.

| `queue.Event` | Source |
|---|---|
| `Open { auto }`, `Shut`, `Submit { tag, op }` | The user |
| `Connected`, `Disconnected(status)` | `onConnectionStateChange` |
| `ServicesDiscovered(status)` | `onServicesDiscovered` |
| `CharacteristicRead { ch, status, value }` | `onCharacteristicRead` |
| `CharacteristicWritten { ch, status }` | `onCharacteristicWrite` |
| `DescriptorWritten { ch, descriptor, status }` | `onDescriptorWrite` |
| `CharacteristicChanged { ch, value }` | `onCharacteristicChanged` |
| `MtuChanged { mtu, status }` | `onMtuChanged` |
| `Tick` | A timer: `q.deadline()` gives the time of the next one |

| `queue.Command` | Call of Android |
|---|---|
| `Connect { auto }` | `BluetoothDevice.connectGatt` |
| `Disconnect` | `BluetoothGatt.disconnect` |
| `Close` | `BluetoothGatt.close` |
| `Start(Discover)` | `discoverServices` |
| `Start(Read(ch))` | `readCharacteristic` |
| `Start(Write { ch, value, response })` | `writeCharacteristic`, with the write type for `response` |
| `Start(Subscribe { ch, mode })` | `setCharacteristicNotification`, then `writeDescriptor` of the descriptor `2902` with `mode.encode()` |
| `Start(RequestMtu(n))` | `requestMtu` |

When a call of Android tells that the operation did not start, the transport
gives the answer event of the operation with the status `GATT_FAILURE`.

| `queue.Report` | Meaning |
|---|---|
| `Up` | The connection is there, and the operations run. |
| `Down(cause)` | There is no connection: `Requested`, `Refused(status)`, `Lost(status)` or `Stalled`. |
| `Done { tag, outcome }` | The operation with this tag ended: `Succeeded`, `Value(bytes)`, `Mtu(n)`, `Failed(status)`, `TimedOut` or `NotConnected`. |
| `Changed { ch, value }` | A notification or an indication. |

The rules of the queue:

- Each operation gets one `Done` report. The reports come in the sequence of the `Submit` events.
- An operation has a time limit, which is 10 seconds in `queue.DEFAULTS`. An operation with no answer ends the connection. Without that rule, a late answer looks like the answer of the next operation.
- The status 133 (`GATT_ERROR`) on an operation or on a connection try gives a new try. The first wait is 250 ms, and each later wait is two times the wait before it. After three new tries, the operation ends with `Failed(133)`, or the connection try ends with `Down(Refused(133))`.
- A connection try has a time limit of 35 seconds. A try with `auto` has none: Android makes the connection when it next sees the device.
- The queue sends `Close` after each connection and each try, so that Android releases the client.
- When the connection ends, each operation in the queue ends with `NotConnected`.

A `queue.Characteristic` is the UUID of the service and the UUID of the
characteristic. Two characteristics of one service with the same UUID are
one characteristic for the queue.

## The link

A sensor goes out of range and comes back. `link.fern` keeps the
connection that the user wants:

```fern
let (next, commands, notices) = link.step(l, now, input);
```

The inputs are `Start`, `Stop`, `Subscribe { ch, mode }`, `Run { tag, op }`,
`Gatt(event)` for an event of the transport, and `Tick`. The commands are the
commands of the queue. The notices are `Entered(state)`, `Value { ch, value }`,
`Done { tag, outcome }` and `Subscription { ch, outcome }`.

The states are `Stopped`, `Connecting`, `Discovering`, `Restoring`, `Ready`,
`Waiting { until }` and `Stopping`.

- On each new connection, the link asks for an MTU of 247 and discovers the services. Then it subscribes again to each characteristic that the user subscribed to.
- The link keeps a subscription until the user subscribes with the mode `Off`. It keeps a subscription that the device refused.
- When a connection ends or a connection try fails, the link waits and tries again. The waits are 1, 2, 5, 10 and 30 seconds, and the last wait is the wait of each later try.
- After three failures in sequence, each try is an automatic connection of Android. That try has no time limit: Android makes the connection when it sees the sensor again.
- The count of the failures starts again at the `Ready` state.
- A connection with no services is of no use. The link ends it and tries again.

## The session log

`session.Log` has one row for each sample: the time, the heart rate, the
cadence, the speed, the distance and the temperature. Each column is an
array of small numbers. A row is 14 bytes, so four hours with one row each
second are 201,600 bytes.

The largest number of a column tells that the row has no value there. A FIT
file uses the same numbers.

`chart` gives the columns of a chart for a range of time. Each column has
the least and the largest value of its part of the range, and the number of
values. A column with no value shows as a gap. `summary` gives the
duration, the distance, and the least value, the largest value and the mean
of each channel.

## The files

`csv_file.encode` gives a header and one record for each row. A cell with no
value is empty:

```
time,elapsed_s,heart_rate_bpm,cadence_rpm,speed_m_s,distance_m,temperature_c
2027-01-01T10:00:00Z,0.000,120,85,8.333,0.00,20.90
2027-01-01T10:00:01Z,1.000,122,,8.400,8.40,-3.50
```

`fit.encode` gives a FIT activity file:

- The header of 14 bytes with its CRC.
- A definition message and a data message for `file_id`.
- A definition message for `record`, and a data message for each row with `timestamp`, `heart_rate`, `cadence`, `distance`, `speed` and `temperature`.
- A definition message and a data message for `lap`, `session` and `activity`, with the totals of the summary.
- The CRC of the file.

A FIT time is in seconds from 1989-12-31T00:00:00Z. A field with no value
has the invalid number of its base type.

The tests read the file with a reader of the FIT protocol that is in the
test. Two real decoders also read the files, as a manual check on
2026-12-21: `fitdecode` 0.11.0 and `fitparse` 1.2.0, each with its CRC
check on. They decoded these three files with no fault:

- The file of three rows that has its exact bytes in `fit_test.fern`.
- A file of four hours with 14,400 records. A script compared each field of each record with the value of its row.
- A file of a log with no row.

The repository does not have these decoders.

## What it does not have

- `std/android/ble`: the bindings for the scanner, `BluetoothGatt`, its callback, the GATT server and the advertiser. That module is the transport of the queue.
- The permissions of Android 12, the permission flags in the manifest, and the foreground service.
- The app: the scan, the screens, the charts, the GATT explorer and the peripheral mode. There is no `app.fern` and no `fern.toml` yet.
- The association of a device through `CompanionDeviceManager`.
- The code that makes a row of the log each second from the values of the sensors.
- The checklist for two real phones, and the measurements that the issue names: the delay of the callbacks on the binder threads, the memory and the battery use of a long session.
- A read or a write of a descriptor that is not the descriptor `2902`.
- A difference between two characteristics of one service with the same UUID.
- Bonds, reliable writes, the PHY and the connection priority.
- `event` messages and more than one lap in the FIT file.

## Tests

`go test ./internal/testing/e2e/ -run TestAndroidBle` builds each suite for
the host and runs it. One suite also runs alone:

```sh
fern -o queue_test examples/android/ble/queue_test.fern
(cd examples/android/ble && ../../../queue_test)
```

Most tests of the queue and of the link give a list of events with their
times. They compare the commands and the reports of each step with text.

Four tests use random input with a fixed seed:

- `profile_test.fern` encodes 2,000 random values of each measurement and decodes them. It also gives 20,000 random byte sequences to each decoder.
- `queue_test.fern` gives the queue 80,000 random events with a model of Android. The model finds an operation that starts before the answer of the last one. At the end, each operation has one report, in sequence.
- `link_test.fern` moves a model of a sensor out of range and back at random times. After one minute in range, the link must be ready with its subscriptions, and the heart rate must come each second.
- `session_test.fern` compares the columns of a chart of 14,400 rows with a slow search of all the rows.
