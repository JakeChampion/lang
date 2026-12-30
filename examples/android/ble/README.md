# Bluetooth LE logger

This directory has a Bluetooth LE sensor logger for Android (#20875). The
app finds heart rate, cycling, running and temperature sensors, and
connects to them. It shows their values, and it records a session with one
row for each second.

Most of the app is pure Fern with no Android call, and its tests run on the
host. [What it does not have](#what-it-does-not-have) lists the parts that
come later.

```sh
fern -apk fern-sensors.apk examples/android/ble/app.fern
```

## What it has

| File | Contents |
|---|---|
| `uuid.fern` | The UUIDs of GATT: the short forms, the text, the bytes, and the constants of the profiles. |
| `profile.fern` | The decoders and the encoders of the values of the profiles. |
| `queue.fern` | The queue of GATT operations of one device, as a state machine. |
| `link.fern` | The connection that the app keeps: a state machine on the queue that connects again and subscribes again. |
| `session.fern` | The log of a session, the columns of a chart, and the summary. |
| `chart.fern` | The chart of one channel of a session: its scale, its bars, and the pixels. |
| `recorder.fern` | The rows of a session from the values of the sensors. |
| `hub.fern` | The sensors of the app: the list of the scan, a link to each sensor, and the recorder. |
| `logger.fern` | The screens of the app, their messages, and what the app asks of the phone. |
| `radio.fern` | The radio of the app on `std/android/ble`: its events as inputs of the hub, the scan and the commands. |
| `simulator.fern` | The phone as a heart rate sensor: a state machine for the GATT server of the phone. |
| `simulator_screen.fern` | The page of the simulator, its messages, and the commands that it gives to the GATT server. |
| `server.fern` | The GATT server of the app on `std/android/ble/peripheral`: its events as events of the simulator, and the commands. |
| `app.fern` | The entry of the app for `NativeActivity`. |
| `csv_file.fern` | The log as a CSV file. |
| `fit.fern` | The log as a FIT activity file. |

## The UUIDs

A `uuid.Uuid` has the two 64-bit numbers that `java.util.UUID` takes.
`from16` and `from32` put a short form into the Bluetooth base UUID.
`parse` reads the long form of 36 characters and the short forms of 4 or 8
hexadecimal digits. `from_bytes` and `to_bytes` use the byte sequence of an
advertisement, which has the least significant byte first.

The module has a constant for each service, characteristic and descriptor
that the app uses. `name` gives the name that Bluetooth gives to a UUID, for
those UUIDs and for the common services and characteristics of a device.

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

## The charts

`chart.plot` gives the chart of one channel for all the time of a log, as
60 columns. Each column has a bar from its least value to its largest
value. A bar also goes to the bar before it, so the bars make one line. A
column with no value has no bar, and the line has a gap there.

The scale of a chart goes from the least value of the channel to its
largest value. When all the values are the same, the line is in the middle
of the chart.

The card of a session shows a chart for the heart rate, the cadence and the
speed. A channel that no sensor gave a value for has no chart. The chart
grows while the session runs. An accessibility service reads the name of a
chart with its least and its largest value.

## The recorder

`recorder.value` takes each new value of a characteristic with the time
that it came. `recorder.tick` adds one row to the log for each second that
passed. A row has the value that each sensor sent last:

- A row has a value until 4 seconds after the sensor sent it. After that, the row has no value there.
- A temperature changes slowly, and the hub reads it each minute. A row has a temperature until 150 seconds after the sensor sent it.
- A cycling sensor sends counts. Two counts give a speed, a cadence and a distance, for the circumference of the wheel. That is 2105 mm until the person gives a different number.
- A sensor that sends the same count again saw no new revolution. After 4 seconds of that, the speed or the cadence is 0, which is not the same as no value.
- A running sensor sends its speed and its cadence. The distance is the total distance of the sensor when it sends one. If not, the distance is the speed for the time between two measurements.
- A value that its decoder refuses adds one to `faults` and changes no value.

`restart` starts a new session: the log, the time and the distance start
again, and the values of the sensors stay. `latest` gives the values for
the screen, with or without a session.

## The hub

`hub.fern` holds the state of the app that is not the screen. As the queue
and the link, it does no input and no output:

```fern
let (next, effects, notices) = hub.step(h, now, input);
```

| `hub.Input` | Source |
|---|---|
| `Scan(on)`, `Add { address, name }`, `Remove(address)`, `Record { start }`, `Finish`, `Wheel(mm)` | The user |
| `Read { address, part }`, `Write { address, part, value }`, `Watch { address, part, on }` | The user, on the page of a sensor |
| `Found(advert)`, `ScanFailed(code)` | `ScanCallback` |
| `Services { address, status, parts }` | `onServicesDiscovered`, with each characteristic and its property bits |
| `Gatt { address, event }` | Each other callback of `BluetoothGattCallback`, as a `queue.Event` |
| `Tick` | A timer: `h.deadline()` gives the time of the next one |

An effect is `StartScan`, `StopScan`, or a `queue.Command` for the device
with an address.

The hub keeps one entry in the list of the scan for each device, for 30
seconds after its last advertisement. Each sensor that the user adds has a
link. When the characteristics of a sensor come, the hub subscribes to each
characteristic that it uses and that the sensor notifies or indicates: the
measurements of the three profiles, the temperature and the battery level.
On each new connection it reads the battery level and the temperature,
because a sensor sends them only when they change. It reads them again each
minute while the connection is there, because some sensors do not send
them.

One recorder gets the values of all the sensors. The battery level of a
sensor is not in the log, so the hub keeps it with the sensor. A sensor
that the user removes stays in the list until its connection ends.

The hub also keeps the last value of each characteristic of a sensor, with
its time, for the page of the sensor. `part` in an input of that page is
the index of a characteristic in the list of the sensor. A read, a write
and a subscription of the user go through the queue of the sensor, as the
operations of the hub do. When one ends, the hub gives the notice
`Ran { address, part, outcome }`. A write has a response when the
characteristic permits one. The hub refuses a change by the user to a
subscription that it uses.

## The radio

`radio.input` gives the input of the hub for an event of `std/android/ble`.
`radio.scan` starts a scan for the services of the four profiles, and
`radio.command` does a command of the queue for the link of a device.
`std/android/ble` has JNI methods, so a program for the host cannot import
it. `radio_check.fern` checks the events of `radio.fern` in a shared
library. The emulator check of the app does the scan.

A function of `std/android/ble` gives false when Android refuses a call,
and then no callback comes. `command.refused()` gives the event for that
command with the status `GATT_FAILURE`, so that the queue does not wait for
the time limit.

## The phone as a sensor

`simulator.fern` makes the phone a heart rate sensor, so that a second
phone with this app has a sensor to log. It is a state machine for the
peripheral role, with no input and no output, as the queue and the hub.
`simulator.step` takes an input with its time. It gives the commands for
the GATT server of the phone.

The phone has three services:

| Service | Characteristic | A central can |
|---|---|---|
| Heart Rate (`180D`) | Heart Rate Measurement (`2A37`) | get notifications |
| Heart Rate (`180D`) | Body Sensor Location (`2A38`) | read it |
| Battery (`180F`) | Battery Level (`2A19`) | read it, and get notifications |
| Device Information (`180A`) | Manufacturer Name String (`2A29`) | read it |

The server of Android takes one service at a time. Thus `Start` gives the
first service, and each next service follows the event of the one before
it. The advertisement starts after the last service. It has the UUID of
the Heart Rate service, and the scan response has the name of the phone.
A scan response has 31 bytes, and a long name does not fit. Android then
refuses the advertisement with the code 1, and the simulator starts it
again with no name.

A central asks for notifications with a write of `01 00` to the descriptor
`2902` of a characteristic. The simulator keeps that for each central
alone. It then sends one measurement each second to each central that
asked for the heart rate. A central that asks for the battery level gets
the level of that moment, and each new level after it. The server of
Android sends one notification at a time to a central. Thus a central that
did not confirm the last one gets no measurement in that second.

A write from a central with no connection event adds that central, so each
write gets its answer.

The simulator answers each read from the offset of the request. It refuses
a write that is not such a subscription, an indication, and a long write,
each with its status of the Attribute Protocol.

`server.fern` connects the simulator to `std/android/ble/peripheral`. That
module has JNI methods, so `server_check.fern` checks the adapter in a
shared library. When Android refuses a command, `command.refused()` gives
the event of the refusal. A phone with Bluetooth off thus shows the cause,
and the switch of the page stays off.

`simulator_screen.fern` has the page. A switch turns the sensor on, and
the state of the sensor shows below it. Buttons change the heart rate and
the battery level. A list has the centrals with the values that each one
asked for. The page is generic in the message of the app, so the logger
shows it with one message of its own.

## The screens

`logger.fern` is a program of `std/android/ui`. It has four screens:

- The home screen shows the values that the sensors sent last, the session, and the sensors with their state and their battery level.
- The scan screen shows the devices that the scan found. A tap on one adds it as a sensor, and the hub connects to it. When the app leaves the screen, the scan screen closes and the scan stops.
- The page of a sensor shows each service of the sensor with its characteristics. Services on the row of a sensor opens it.
- The page of the simulator makes the phone a heart rate sensor. The last card of the home screen opens it, and shows the state of the sensor.

`update` gives each message to the hub, and keeps the effects of the hub in
the model. `effects` does them through a `Device`: the clock, the
permissions, the scan and the commands. When Android refuses an effect,
`effects` gives the hub the event of the refusal.

A foreground service runs while a session records and while the phone is a
sensor, with a lock that keeps the CPU awake. The two thus go on when the
app is not on the screen, and the back key then moves the app behind the
other apps. The notification of the service has an action that ends the
session and turns the sensor off. When Android does not start the service,
the two go on while the app is on the screen, and the app tells the person.

The Tick message of the app also goes to the simulator, so the sensor
sends its measurements while a different screen shows.

The app asks for the Bluetooth permissions when the person taps Allow. It
keeps the address and the name of each sensor in the state file of the app.
At the next start, it connects to them again.

The home screen has a field for the circumference of the wheel in
millimetres, from 500 to 3000. The recorder uses a new number at once: the
distance of the session stays, and the next revolutions use the new number.
A text that is not such a number changes nothing, and the screen shows the
limits. The state file of the app keeps the number.

The page of a sensor is a GATT explorer. Each characteristic has its name
or its UUID, the operations that it permits, the names of its descriptors,
and its last value with its age. The value shows as pairs of hexadecimal digits, and also as text when
each byte is a letter, a digit or a sign of ASCII.

- Read shows for a characteristic that permits a read.
- A switch for the new values shows for a characteristic that notifies or indicates. The characteristics that the app uses have no switch, because the app keeps their subscriptions.
- A field and Write show for a characteristic that permits a write. The person types the bytes as pairs of hexadecimal digits, with spaces or colons between them if they want.

When the sensor refuses an operation or gives no answer, the page tells the
person. The page works for each device with GATT, not only for the sensors
of the four profiles.

The card of the last session has a row for the CSV file and a row for the
FIT file. Save puts the file in `Download/Sensors` of the phone, through
`save` of `std/android/media`, so the app needs no permission. Share saves
the file and then opens the share sheet of Android. The name of a file has
the local date and time of the start of the session, as in
`sensors-2027-01-01-103000.fit`.

The sport of the FIT file is the kind of the sensors that gave a value to a
row of the session: cycling, or running. It is generic when the session had
the two kinds, or had none of them.

`emulator_check.py` drives the APK on an emulator. It opens the scan
screen, and records a session of some seconds with its foreground service.
It saves the CSV file of the session, and reads the file from the downloads
of the emulator. It turns the sensor of the simulator page on, and requires
the call that opens the GATT server. It reads the rows of the session when
the back key closes the app. The Android workflow runs it.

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

## The check on two phones

Two emulators cannot connect by Bluetooth LE. `CHECKLIST.md` lists the
checks to do on two phones: one phone is the sensor of the simulator page,
and the other phone logs it. The file has the record of each run.

## What it does not have

- A simulator of the cycling, running and environment profiles, and indications.
- A chart of a part of a session, and a chart that the person moves with a finger.
- The association of a device through `CompanionDeviceManager`.
- A run of `CHECKLIST.md` on two real phones. The emulator check opens the GATT server, and no test has a central that connects to it.
- The measurements that the issue names: the delay of the callbacks on the binder threads, the memory and the battery use of a long session.
- A read or a write of a descriptor that is not the descriptor `2902`.
- A difference between two characteristics of one service with the same UUID.
- Bonds, reliable writes, the PHY and the connection priority.
- A difference between a central and a sensor that the phone connected to. Android can give the two to the GATT server as connections, so the list of the page can show a sensor of the logger.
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

Six tests use random input with a fixed seed:

- `profile_test.fern` encodes 2,000 random values of each measurement and decodes them. It also gives 20,000 random byte sequences to each decoder.
- `queue_test.fern` gives the queue 80,000 random events with a model of Android. The model finds an operation that starts before the answer of the last one. At the end, each operation has one report, in sequence.
- `link_test.fern` moves a model of a sensor out of range and back at random times. After one minute in range, the link must be ready with its subscriptions, and the heart rate must come each second.
- `session_test.fern` compares the columns of a chart of 14,400 rows with a slow search of all the rows.
- `chart_test.fern` checks the place of each bar, and the pixels that a chart draws into a frame.
- `recorder_test.fern` gives the recorder 20,000 random values and ticks. The log must have one row for each second, and its distance must not go down.
- `simulator_test.fern` gives the simulator 20,000 random events of two centrals. Each request must get one answer, and no central must get a second notification before it confirms the first.

`logger_test.fern` runs the screens on the simulator of `std/android/ui`
with a clock that the test moves and a radio that is not real. With
`BLE_UI_PNG` set to a directory, it writes the screens there as PNG files.
`simulator_screen_test.fern` runs the page of the simulator in the same way,
with a GATT server that is not real.
