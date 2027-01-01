# Fern Dim

This app makes the screen of a phone darker than its lowest brightness. It can also give the screen a warm colour. The idea and the list of features follow [Darker](https://play.google.com/store/apps/details?id=com.mlhg.screenfilter). The code, the name and the icon are new.

## What it does

- A switch turns the darker screen on or off. The slider goes from 0% to 90%.
- A colour goes over the screen: amber, candle, red, green or blue, with its own strength.
- A Quick Settings tile turns the darker screen on or off from any app.
- The shortcut button of Android, for the service of the app, turns the darker screen on or off also.
- A notification shows the setting. It has the buttons Darker, Lighter and Turn off. It can be quiet or hidden, and it can have no buttons.
- The schedule turns the darker screen on and off at two times of the day.
- "Start at boot" keeps the darker screen on after the phone restarts.
- "Pause in bright places" shows the full light while the light sensor is above a limit. "Ignore short changes" puts a filter on the sensor.

Darker has an option for phones with root. This app has no such option.

## The accessibility service

An overlay window of an ordinary app blocks touches from Android 12 when it is more than 80% opaque. The window of an accessibility service does not. Thus the app draws its colour with `std/android/overlay` from an accessibility service, and the person turns that service on one time.

The service asks for no event and it cannot read the windows, because `fern.toml` has no `window_content`. The app has no permission to use the network. Its one permission is for the notification.

Android 13 and later block this service for an app that came from a file. To allow it, open App info, tap the three dots, and tap "Allow restricted settings". The first page of the app tells this also.

## Limits

- The shortcut button of Android turns the whole service off and on. While the service is off, the tile, the notification and the schedule do not work. When the darker screen is off and the service is on, the first tap on the button shows no change.
- A screenshot has the darker colours in it.
- The schedule looks at the clock each 30 seconds. While the phone sleeps it does not look, and it looks again within 30 seconds after the phone wakes.

## The files

| File | What it has |
|---|---|
| `dim.fern` | The rules: the settings, the colour of the overlay, the schedule and the light filter. |
| `page.fern` | The program of `std/android/ui`: its state, its pages, and what it asks of the phone. |
| `app.fern` | The phone: the Java classes of the app, the overlay, the tile, the notification and the sensor. |

## Tests

`internal/testing/e2e/android_dim_test.go` runs `dim_test.fern` and `page_test.fern` on the host, and it checks the APK. With `DIM_UI_PNG` set to a directory, `page_test.fern` writes each page there as a PNG file.

The Android CI lane runs `emulator_check.py`. It turns the service on, clicks the tile, and measures the light of the screen. It also checks the buttons of the notification, the schedule, the light sensor and the start at boot.
