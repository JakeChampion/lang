# Fern Map

Fern Map is a map of vector tiles for Android (#20871). It draws the map on
the GPU, and it needs no network. All of its code is Fern: the archive of the
tiles, the decoder, the triangles, the letters and the gestures. The app uses
no map library.

The app has a map of the whole world with few details. A person adds a region
with streets as a file.

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## Build it

```sh
fern -apk fern-map.apk examples/android/map/app.fern
adb install -r fern-map.apk
```

The app needs Android 8 or later.

## What it has

| File | Contents |
|---|---|
| `app.fern` | The Android entry: the clock, the fixes of the phone, the files of other apps, the assets and the log. |
| `map.fern` | The app: its state, its messages and its screen. It has no Android call. |
| `hand.fern` | The gestures: how the fingers move, turn and lean the map. |
| `flight.fern` | The path of the camera from one place to another. |
| `camera.fern` | The place, the zoom, the turn and the lean, the tiles that the window shows, and the matrix of each tile. |
| `archive.fern` | The map files, and the names of the makers of their data. |
| `build.fern` | The triangles and the names of a tile, from its bytes. |
| `style.fern` | The colours and the widths of the light and of the dark map. |
| `paint.fern` | The meshes of the tiles on the GPU, and the order of a frame. |
| `names.fern` | The names that have room on the window, and the places of their letters. |
| `room.fern` | The boxes that the names take. |
| `marks.fern` | The blue dot and the pin. |
| `stage.fern` | The tiles and the names from frame to frame, and the memory of the GPU. |
| `places.fern` | The search. |
| `store.fern` | The directory with the map files of the app. |

These modules of the standard library do the work:

| Module | What it does |
|---|---|
| `std/pmtiles` | Finds a tile in an archive. |
| `std/mvt` | Decodes a vector tile. |
| `std/tessellate` | Makes triangles from the polygons and the lines. |
| `std/android/mesh` | Draws the triangles on the GPU. |
| `std/android/letters` | Draws text with an outline at any size and turn. |

## The map

- One finger moves the map, and a fast finger gives it a fling.
- Two fingers zoom and turn the map. Two fingers that go up or down together
  lean it.
- A double tap zooms in, and a tap with two fingers zooms out.
- A long press puts a pin on the map, and shows its latitude and longitude.
- The compass shows when the map has a turn or a lean. A tap on it puts north
  at the top.

`My place` starts the fixes of the phone. The app asks for the permission at
the first tap, and not before it. A blue dot shows the place. A pale disc
shows how far the fix can be from the true place. The map follows the phone
until a finger moves it. The fixes stop when the app is not on the screen.

The app keeps the place of the camera for its next start.

## Search

The search knows 7584 places: the countries, and the large towns of each
country. It finds a place by its name in each of 25 languages. The accents and
the case of a letter make no difference. It also takes a latitude and a
longitude, such as `51.5, -0.12`.

The names on the map are in the language of the phone. A place with no name in
that language shows its usual name.

## Add a region

A region is a [PMTiles](https://github.com/protomaps/PMTiles) file, version 3,
with Mapbox vector tiles. The app knows the layers of the
[Protomaps basemap](https://docs.protomaps.com/basemaps/layers). The `pmtiles`
tool takes a region out of a daily build of that map:

```sh
pmtiles extract https://build.protomaps.com/DATE.pmtiles london.pmtiles --bbox=-0.52,51.28,0.34,51.70
```

Put the file on the phone. Open it in the files app of the phone, and select
Fern Map. The app copies the file, and it reads only the tiles that the window
needs.

The bar at the bottom of the map names the makers of the data. The app reads
this text from `attribution` in the file, thus a file with OpenStreetMap data
shows `© OpenStreetMap`.

## The data of the app

`scripts/gen-map-world.py` makes the two files of `assets` from
[Natural Earth](https://www.naturalearthdata.com/), which is in the public
domain.

| File | Contents | Bytes |
|---|---|---|
| `world.pmtiles` | 958 tiles for the zooms 0 to 5 | 1,421,647 |
| `places.txt` | 7584 places with their names in each language | 1,998,589 |

## Measurements

These are times of one thread of a cloud server with an x86-64 processor. They
are not times of a phone.

| Part | Time |
|---|---|
| Decode a tile of the world, and make its triangles and its names | 0.10 ms, and 3 to 5 ms for the slowest tile |
| The same for a tile of the middle of London, Tokyo or Cairo, at the zooms 12 to 15 | 2 to 9 ms |
| Give the names their places, with up to 140 names and 5000 to choose from | 0.1 to 2 ms a frame |
| Read the places, at the first letter of a search | 3 to 5 ms |
| Search for `p`, `san` and `paris` | 0.7 ms, 0.9 ms and 3.4 ms |

All the tiles of the world have 929,477 triangles, and they need 22 MB on the GPU.
The app makes a large tile in steps, over more than one frame. It frees the
tiles that it did not use when they need more than 128 MB. The APK for arm64
and x86-64 has 8.6 MB.

No phone ran the app yet. The app writes these lines to logcat. They give the
times of a cold start and of a frame:

```text
map: first picture after N ms, N tiles, N names
map: N frames, N ms each, N ms at most, N tiles, N names
```

The second line comes at the start of the next movement.

## Test it

`internal/testing/e2e/android_map_test.go` runs the tests on the host:

| Test | What it checks |
|---|---|
| `camera_test.fern` | The camera, the tiles of a window, the gestures and the flight. |
| `build_test.fern` | The land and the sea at their places, the languages of the names, damaged tiles, and the room of the names. |
| `places_test.fern` | The search. |
| `map_test.fern` | The app on a simulated phone. |
| `gpu_test.fern` | The pixels of the map, with the OpenGL ES of Mesa. |

`emulator_check.py` drives the APK on an emulator. It moves the map and
searches for a town. It then sets the place of the phone with `adb emu geo fix`,
and gives the app a map file.

## What it does not have

- A route from one place to another, and the instructions for it.
- A search in the names of a region, such as its streets.
- Icons for the points of interest. The map shows their names.
- Terrain, satellite pictures and 3D buildings.
- A download of a region in the app.
