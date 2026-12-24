# Two-phone acceptance checklist

The host tests and the emulator check of CI cannot test the radio. Two
emulators cannot connect by Bluetooth LE. Do these checks on two phones
before you close #20875. Phone 1 is the sensor, and phone 2 is the logger.
Record each run in the table at the end of this file.

Prepare the phones:

1. Install the same nightly `fern-sensors.apk` on both phones.
2. Connect each phone to a computer, and run `adb logcat -s fern` to read
   the log. The lines of the app start with `ble:`.
3. Turn Bluetooth on. Open the app on each phone, tap Allow, and allow the
   nearby devices. Before Android 12, allow the location.

## The sensor of phone 1

### Start the sensor

- [ ] **Start.** Tap Open the simulator, and turn the switch on. The page
  shows `The sensor is on.` The log shows `ble: server open true`. It then
  shows `ble: server add` with `true` for `180d`, `180f` and `180a`, and
  `ble: server advertise 180d true`.

### No Bluetooth

- [ ] **Bluetooth off.** Turn the switch off, and turn Bluetooth off. Turn
  the switch on. The page shows `Android gave no GATT server.`, and the
  switch is off.
- [ ] **Bluetooth on again.** Turn Bluetooth on, and turn the switch on.
  The page shows `The sensor is on.`

## Find and connect

### Scan

- [ ] **Scan.** On phone 2, tap Add a sensor. In 10 seconds, the list shows
  phone 1 with its name and a signal strength in dBm.
- [ ] **Signal strength.** Move phone 2 some metres away. The number of dBm
  goes down.

### Connect

- [ ] **Connect.** Tap Add on the row of phone 1, and go back. In 10
  seconds, the row of the sensor shows `Connected`.
- [ ] **Subscriptions.** The page of phone 1 shows one connection with
  `It asked for: heart rate, battery level.`

### Values

- [ ] **Heart rate.** The Heart rate tile of phone 2 shows 72 bpm. On
  phone 1, tap +5. In 2 seconds, phone 2 shows 77 bpm.
- [ ] **Battery level.** On phone 1, tap −10 below the battery level. The
  row of the sensor on phone 2 shows `battery 90%`.
- [ ] **One measurement each second.** In one minute, `Measurements sent`
  on phone 1 goes up by 58 to 62.

## The page of the sensor

On phone 2, tap Services on the row of the sensor.

- [ ] **Services.** The page shows Heart Rate, Battery and Device
  Information. Android adds Generic Access and Generic Attribute.
- [ ] **Read text.** Tap Read below Manufacturer Name String. The value
  shows `46 65 72 6E "Fern"`.
- [ ] **Read a number.** Tap Read below Body Sensor Location. The value
  shows `01`.
- [ ] **No write.** No characteristic of the sensor permits a write, so the
  page shows no Write button.

## A session

### Record

- [ ] **Record.** On phone 2, tap Start a session. A notification shows.
  After two minutes, tap End the session.
- [ ] **Summary.** The summary shows a time near 0:02:00. It shows the
  range of the heart rate, and the chart of the heart rate.

### In the background

- [ ] **Background.** Start a new session. Press HOME on phone 2, and turn
  its screen off for five minutes. Keep the app of phone 1 on its screen.
  End the session. The time of the summary is the full time.

### The sensor in the background

- [ ] **The sensor in the background.** Phone 1 shows a notification while
  its sensor is on. Start a new session on phone 2. Turn the screen of
  phone 1 off for two minutes. End the session. Each row of the CSV file
  has a heart rate.
- [ ] **Stop.** On phone 1, tap Stop in the notification. The notification
  goes away, and the switch of the simulator page is off.

### The files

- [ ] **CSV file.** Tap Save on the row of the CSV file. `Download/Sensors`
  has the file. It has one row for each second, and each row has a heart
  rate.
- [ ] **FIT file.** Tap Share on the row of the FIT file, and open it in an
  app that reads FIT files. That app shows the heart rate of the session.

## Lose and find the sensor

### Out of range

- [ ] **Out of range.** During a session, move phone 1 away until the row
  of the sensor on phone 2 shows `Not in range`.
- [ ] **In range again.** Bring phone 1 back. In one minute, the row shows
  `Connected` and the heart rate comes again, with no tap on phone 2.

### The sensor stops

- [ ] **Stop.** Turn the switch of phone 1 off. The log of phone 1 shows
  `ble: server shut true`. In 10 seconds, the row on phone 2 shows
  `Not in range`.
- [ ] **Start again.** Turn the switch on again. Android can give phone 1
  a new address for the new advertisement. Write in the record if phone 2
  connects again in one minute, or if you must add the sensor again.

### Remove the sensor

- [ ] **Remove.** Tap Remove on the row of the sensor. The row goes, and
  the page of phone 1 shows `No device has a connection to this phone.`

## A third phone

- [ ] **Two centrals.** With phone 2 connected, add phone 1 as a sensor on
  a third phone with the app. Phone 1 shows two connections. Each of the
  two phones shows the heart rate, and a tap on +1 changes it on the two.

## Measurements

The issue asks for three numbers. Write them in the record of the run.

- The memory of the app on phone 2 after a session of four hours, from
  `adb shell dumpsys meminfo dev.fern.ble`.
- The battery level of phone 2 before and after that session, with the
  screen off.
- The number of rows of that session. It must be the number of seconds of
  the session.

## Runs

| Date | Phones and Android versions | Commit of the APK | Result |
|---|---|---|---|
| | | | No run yet. |
