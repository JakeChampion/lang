# Fern Map

Fern Map is a map of vector tiles for Android (#20871). It draws the map on
the GPU. All of its code is Fern: the archive of the tiles, the decoder, the
triangles, the letters and the gestures. The app uses no map library.

The app gets the tiles of the map from a server while the person moves the map,
and it keeps them on the phone. It finds the way by car, by public transport, on
foot and by bicycle, and it tells the person each turn.

The app also works with no network. It has a map of the whole world with few
details. A person can add a region, from a server or as a file. In such a region
the phone draws the streets and finds the ways on its own.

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
| `cloud.fern` | The tiles of the servers: the workers that get them, their files, and the sharp photos in the memory. |
| `relief.fern` | The light on the hills and the contour lines, from the heights of a tile. |
| `views.fern` | The sheet with the views of the map. |
| `archive.fern` | The map files, and the names of the makers of their data. |
| `build.fern` | The triangles and the names of a tile, from its bytes. |
| `style.fern` | The colours and the widths of the light and of the dark map. |
| `paint.fern` | The meshes of the tiles on the GPU, and the order of a frame. |
| `names.fern` | The names and the icons that have room on the window, and the places of the letters. |
| `icons.fern` | The icon of each kind of place: its colour and its shape. |
| `badges.fern` | The icons on the GPU. |
| `room.fern` | The boxes that the names take. |
| `marks.fern` | The blue dot, the arrow of a car, the pin and the stops. |
| `line.fern` | The line of a trip. |
| `stage.fern` | The tiles and the names from frame to frame, and the memory of the GPU. |
| `nearby.fern` | The places of a kind near the person, from the tiles of the map. |
| `places.fern` | The search in the places of the app. |
| `lookup.fern` | The search on the internet, and its answer. |
| `store.fern` | The directory with the map files of the app. |
| `area.fern` | The tiles of an area in a large archive, and the map file that they make. |
| `getting.fern` | The states of a download, and its work. |
| `server.fern` | The answers of a web server, and the parts of a file on it. |
| `download.fern` | The page of a download. |
| `modes.fern` | The ways to travel, with the roads and the speeds of each one. |
| `online.fern` | The question to Valhalla for a way, and its answer. |
| `transit.fern` | The question to Transitous for a connection, and its answer. |
| `roads.fern` | The roads of one tile, cut at the places where they meet. |
| `graph.fern` | The roads of all the tiles of a file as one graph. |
| `hierarchy.fern` | The order of the nodes of the graph, and the search for the fastest way. |
| `trip.fern` | The times of the roads, and a route from one place on a road to another. |
| `guide.fern` | The steps of a route: the turns, the exits and the roundabouts. It also joins the trips from stop to stop. |
| `order.fern` | The order of the stops with the shortest time. |
| `stops.fern` | The page of the stops. |
| `wishes.fern` | The options of a trip: what it must avoid, the vehicle and the bicycle. |
| `roadfile.fern` | The files with the graph of a map file. |
| `units.fern` | The distances and the speeds in the units of the country. |
| `track.fern` | The road that a person is on, from its last fixes. |
| `drive.fern` | The place of the person on the trip, and the words of the voice. |
| `journey.fern` | The states of a trip, and the work that finds it. |
| `panel.fern` | The rows of a trip on the screen. |
| `phone.fern` | The simulated phone of the tests. |
| `drawn.fern` | The layers of a vector tile for the tests. |
| `town.fern`, `town_file.fern` | The small town of the tests, as a tile and as a map file. |

These modules of the standard library do the work:

| Module | What it does |
|---|---|
| `std/pmtiles` | Finds a tile in an archive. |
| `std/mvt` | Decodes a vector tile. |
| `std/tessellate` | Makes triangles from the polygons and the lines. |
| `std/android/geocoder` | Finds an address with the service of the phone. |
| `std/android/mesh` | Draws the triangles on the GPU. |
| `std/android/letters` | Draws text with an outline at any size and turn. |

## The map

- One finger moves the map, and a fast finger gives it a fling.
- Two fingers zoom and turn the map. Two fingers that go up or down together
  lean it.
- A double tap zooms in, and a tap with two fingers zooms out.
- A place has an icon for its kind. A tap on the icon or on the name opens its card.
- A long press puts a pin on the map, and shows its latitude and longitude.
- The compass shows when the map has a turn or a lean. A tap on it puts north
  at the top.

`My place` starts the fixes of the phone. The app asks for the permission at
the first tap, and not before it. A blue dot shows the place. A pale disc
shows how far the fix can be from the true place. The map follows the phone
until a finger moves it. The fixes stop when the app is not on the screen.

The app keeps the place of the camera and the view of the map for its next start.

## The views of the map

The button `Map view` opens a sheet with three views: `Map`, `Terrain` and `Satellite`.
The app asks for the heights and for the photos only when you select their view.

### Buildings

Each building has its height when the map leans, from the zoom 15. Move two fingers up to
lean the map. The map leans during a drive too.

- The heights are in the map tiles. A building with no height in the tile gets 5 m.
- The light comes from the northwest, and the foot of a wall is darker than its top.
- The buildings are see-through when the map has a trip, so that they do not hide its line.

The app draws only the buildings near the window. In the City of London, the tiles of the
window have up to 235,000 triangles of buildings. A frame draws 18,000 to 34,000 of them.
One step of a tile takes less than 2 ms on a desktop computer. The time of a frame on a phone is not
measured.

### Terrain

The terrain view has light and shade on the hills, and contour lines with their heights:

- The light comes from the northwest. A flat area has no light and no shade.
- Two contour lines are 10 m apart from the zoom 14, and 20 m, 50 m and 100 m apart
  at the zooms 13, 12 and 11. Each fifth line is thick, and it has its height.
- The trails are red. A trail is a path, a bridleway, a track or a way with no hard
  surface. The other ways for a person on foot have the colour that they have on the
  plain map.

The heights come from [Mapterhorn](https://mapterhorn.com/), which needs no key. Its
[attribution](https://mapterhorn.com/attribution) page has the sources. A worker makes the light and the lines one time for
each tile, and the app keeps only these. Mapterhorn has more detail for some countries.
Where it has no tile of a zoom, the app uses the tile above it.

### Satellite

The satellite view has photos of the earth below thin roads, borders and names:

- The photos come from Mapterhorn too. For most of the earth they come from a satellite,
  and one pixel is about 10 m. A house is too small to see there.
- For some countries, such as Switzerland, they come from an aircraft and show single
  cars.
- The app uses the last photo of a place for the deeper zooms. The roads and the names
  stay sharp. When the photo has too little detail for the zoom, the app draws the
  houses on it.
- The photos are darker in the dark map.

#### Sharp photos

From the zoom 13, the app also gets photos from
[Esri World Imagery](https://www.arcgis.com/home/item.html?id=10df2279f9684e4a9f6a7f08febac2a9).
They have a detail of 1 m or better for most of the land. They are over the photos of Mapterhorn,
which stay where Esri has no photo and where the phone has no network.

Esri asks for a key. The key is not in the app: the app gets the address of the photos from
the Fern server in [`examples/showcase`](../showcase/maps.fern.md), which has the key. These
are the steps to get one:

1. Make an account at <https://location.arcgis.com>. The photos are free up to 2,000,000
   tiles each month. Keep `pay-as-you-go` off, so that Esri stops there.
2. Make an API key. Give it only the privilege for basemaps.
3. Put the key in the variable `FERN_MAP_PHOTO_KEY` of the server, and start the server
   again.

A key has an end date. Make a new one before that date, and do step 3 again.

One photo of the app has four tiles of Esri. The app keeps the last 64 photos in its
memory and no photo in a file, because the rules of Esri do not permit that. When the
server has no key, or Esri refuses it, the app shows the other photos and asks again after
an hour.

A worker changes each photo to the ETC2 format of `std/etc2`. The GPU reads this format
directly, so a photo needs 128 KB of its memory and not 1 MB.

## The tiles of the map

The zooms 0 to 5 come from the file of the world in the app. For the zooms 6 to
14, the app uses the map files of the person first. For the other places it asks
[OpenFreeMap](https://openfreemap.org/), which needs no key:

- The app asks only for the tiles that the window shows, the most important
  first. Four workers get them, each one with its own connection.
- Until a tile is there, the map shows the tile above it.
- Each tile is a file in the cache directory of the app. The app does not ask for
  it again. When the tiles need more than 512 MB, the oldest ones go away.
  Android can also remove them when the phone has not much room.
- After an error, the app waits for 10 seconds before it asks that server again.

`Use the internet` on the page `Map files` turns off these tiles, the hills, the photos, and the
search and the routes of the servers. It is on at the first start.

The tiles have the layers of
[OpenMapTiles](https://openmaptiles.org/schema/), and a map file has those of
Protomaps. `style.fern` has both forms.

## Search

The search on the phone knows 7584 places: the countries, and the large towns of each
country. It finds a place by its name in each of 25 languages. The accents and
the case of a letter make no difference. It also takes a latitude and a
longitude, such as `51.5, -0.12`.

When no name has the text, the search shows the names that are almost the same.
A text of 4 letters can have one error, and a text of 8 letters can have two.

The app can also search the internet for an address, a street, a shop, a stop or a
postcode of the United Kingdom. The app sends the text only after Enter or a tap on
`Search the internet`, and not for each letter. Each place shows its distance from the
phone. When the answer has one place, the map goes there.

A full postcode is the exception: the app searches for it at its last letter, and shows
the place in the list. A postcode can have no space. It is for a group of houses, so its
pin is in the middle of them. An address with its postcode, such as
`10 Downing Street SW1A 2AA`, gives the exact place.

The services do not have each house.
For such a house, the app makes an estimate of the place, and the card tells `About here`.
The estimate comes from the houses with the next numbers. With no such houses, it is the
middle of the postcode or of the street. A long press on the right house corrects the
pin.

`Save` on the card of a place keeps the place on the phone with a name. The search then
finds it without the internet. An empty search field shows all the saved places.
`Remove` deletes the place from the list.

The search shows only the places that have the most words of the text.

The names on the map are in the language of the phone. A place with no name in
that language shows its usual name.

### Places nearby

An empty search page has buttons for food, coffee, pubs, supermarkets, petrol, chargers,
parking, cash, pharmacies, toilets and hotels. The list has the nearest place first. `Map`
shows all of them as dots, and a tap on a dot opens its card. The buttons are also there
when you add a stop to a trip.

- No server gets the question. The places come from the map files and from the tiles of the
  map. The server of the tiles sees only which tiles the phone asks for.
- No place can pay for a better position in the list.
- The app starts with the tile of the person and goes to the outside until it has 20
  places. It looks in at most five rings of tiles, which is about 7 km in the United Kingdom.
- With no internet, the app uses the map files and the tiles that it has.
- The tiles do not have the opening hours. They also do not tell which car parks are
  private.

## Routes

`Route` is on the card of a place. The card then has a tab for each way to travel:
`Drive`, `Transit`, `Walk` and `Cycle`. Each tab shows up to three plans with their
time and their length. A tap on a plan shows its line on the map. A connection by
public transport shows its two times and its lines, in the time zone of the stops.

`Steps` shows all the turns, or the stops and the tracks. The trip starts at the place of the phone. `Change` is for a different start.

A line of dots shows each part of the way that is on no road: from the phone to the
start of the trip, and from the trip to each stop.

A person who is at the place gets `You are at this place`, with no way. The app looks for the
way when that person leaves.

A person can start in a house or on a parking place. The blue dot stays there, and the
app says `Go to` with the name of the road. The arrow starts when the person comes to
the road.

`Start` begins the trip by car, on foot or by bicycle:

- The map leans and turns with the person. It shows more of the road when the
  person goes fast.
- A voice says each turn two times: some time before it, and then just before
  it. It tells the lanes too. For a person on foot, it speaks nearer to the turn. The
  texts are in English.
- A notification shows the next turn. A foreground service keeps the fixes and
  the voice on while the window is away or the screen is off.
- When the person leaves the way, the app finds a new one.

The screen of a drive shows this:

- The box at the top shows the next turn with the arrows of its lanes. The lanes for the
  trip are bright. When a second turn comes soon, the box shows it too.
- An exit has its number, its road and the place on its sign.
- A sign shows the speed limit of the road, and the speed of the person is below it. The
  speed is red when it is too high. This is for a car, and for the places where
  OpenStreetMap has the limit.
- The bar at the bottom shows the time and the distance to the end, and the clock time of
  the end.

The distances are in miles and yards for a phone with the language `en-GB`, and in miles
and feet for the United States and Liberia. All other phones show kilometres.

### Options

`Options` on the card opens the page for the way to travel that you look at:

| Way to travel | Options |
|---|---|
| By car | Avoid tolls, motorways, ferries and roads with no hard surface. The vehicle is a car, a motorcycle, a van, a car with a caravan or a truck. |
| On foot | Avoid ferries and steps, and use streets with light. |
| By bicycle | Avoid ferries, and use quiet streets. The bicycle is for the city, for the road or for the mountains. |

A van, a caravan and a truck have a height, a width, a length and a weight. The buttons
`+` and `−` change them. The map does not have each low bridge, so the driver must obey
the signs.

The card tells how much longer the way is, for example `No motorways, 54 min longer`. The
app asks Valhalla one more time for this, with no options. When each way has a toll, a
motorway or a ferry that you want to avoid, the card says so. The app keeps the options
for its next start. The roads on the phone do not use the options, and the card says that
too.

### Stops

`Add a stop` on the card opens the page of the stops. A trip can have 25 of them, for
each way to travel. A new stop goes before the last one, which is the end of the trip. A
tap on a stop shows its buttons:

- `Earlier` and `Later` move it, and `Remove` takes it away.
- `−` and `+` set the time that the person stays there. The time at the end of the trip
  includes it.

`Best order` puts the stops in the order with the shortest time. The last stop stays the
last one. `order.fern` needs the time between each pair of places, from Valhalla or from
the roads on the phone. For public transport, it uses the straight lines.

It compares all the orders of up to 11 stops (Held and Karp, 1962). For more stops, it starts with an
order that always goes to the nearest stop. It then moves and turns parts of the order
while that makes the time shorter.

The bar of a drive shows the next stop, with its time. `Stops` opens the page, and a new
stop is then the next one. The voice says each stop. The drive goes on when the person
leaves a stop:

- A person who stands still near a stop for two minutes was there. A parking place at a
  different road is near enough, up to 150 metres.
- The way back from a stop can be the same road as the way to it. The app uses the
  direction of the person to know which one it is.
- When the person leaves the way, the new one goes only to the stops that are left.

A trip by public transport leaves each stop after the stay there. It uses the connection
that comes to the next stop first.

### The servers

| Way to travel | Server |
|---|---|
| By car, on foot, by bicycle | [Valhalla](https://valhalla.github.io/valhalla/) at `valhalla1.openstreetmap.de`, which FOSSGIS runs |
| By public transport | [Transitous](https://transitous.org/), which has the timetables of many countries |

The search gives the text to the address service of the phone first, which is that of
Google on most phones. It needs no key, and it knows house numbers that OpenStreetMap
does not have. The app uses its address when the house number and the postcode are those
of the text. For a text with no town, the app asks again for the area of the map, and
an address there is the first one. Android 12 and older phones, and phones without such a
service, do not have this step.

At the same time, the search uses Transitous, and [postcodes.io](https://postcodes.io/) for the
postcodes of the United Kingdom. It sends the text to Transitous with the middle of
the map, which has an error of about one kilometre. The data of the postcodes of
Northern Ireland has a licence of its own, so read it before you earn money with this
app.

The app sends the start and the end of the trip to one of them, and only for the
tab that the person looks at. It sends the stops too, and the direction of a person who
moves. At the start of a drive and after each stop, it sends the line to the next stop to
Valhalla to get the speed limits.

Volunteers run these servers for everyone. Obey their rules before you give this
app to other people:

- FOSSGIS permits one request each second, and no heavy use. One request can have 10 places,
  so the app needs some requests for a trip with many stops. `pace` in `SERVERS` is the
  time between them.
- Transitous is for open source apps that do not earn money. It wants a name, a
  version and a contact in the `User-Agent`. `AGENT` in `server.fern` has the name
  and the version. Add your contact there.

`TILES` and `SERVERS` in `app.fern` have the addresses, so a server of your own can
take their place.

### On the phone

When the server does not answer, and a map file has the start and the end, the
phone finds the way with the map file. This is for a car, a bicycle and a person
on foot. Each one has its own roads and speeds in `modes.fern`. A bicycle does not
use a motorway or steps. A person on foot can go against a street with one
direction.

The roads come from the vector
tiles of the region, because the app has no other data of them. A tile is made
for the eye. Two roads that meet can have no common point in it. A road that
goes into the next tile can have two places on the edge between the two.
`roads.fern` and `graph.fern` find these places and join the roads.

The graph is a contraction hierarchy (Geisberger and others, 2008). The first
route in a region makes the graph of the region. The first one for each way to
travel makes its order of the nodes. The app then keeps them in files next to the
map file, and the next routes only read them.

The fixes of a phone are often nearer to a different street than to the street
of the person. `track.fern` compares the last 12 fixes with the roads, and it takes
the most probable series of roads (a hidden Markov model, Newson and Krumm,
2009). `route_test.fern` simulates a drive with errors in the fixes. The app
found the right street for all 107 fixes, and the nearest street was right for
57 of them.

## Add a region

A region is a [PMTiles](https://github.com/protomaps/PMTiles) file, version 3,
with Mapbox vector tiles. The app knows the layers of the
[Protomaps basemap](https://docs.protomaps.com/basemaps/layers).

### Get it in the app

Show the area on the map. Select `Map files`, and then `Get the area on the
map`. Type the address of a large PMTiles file on a web server, and the app
tells the size of the area. `Get the map` starts the download.

The app reads only the parts of the large file that the area needs, with range
requests. It puts the tiles in a new map file, with all their zooms. Equal tiles
are in the file one time.

- The app gets the map of at most 600,000 tiles at a time.
- A download that stops keeps its bytes, and `Go on` continues from them. This
  is also true after a restart of the app. Android can stop the app when its
  window is away.
- The parts of two versions of a file do not fit together. When the file on the
  server changed, the app tells it, and the download must start again.

The app has no address of its own. Protomaps makes a
[build of the whole world](https://maps.protomaps.com/builds/) each day, and
keeps it for about a week. Protomaps asks people not to link to these files
from an app. Put a file on a server of your own for more than a test.

### Give it a file

The `pmtiles` tool takes a region out of such a build:

```sh
pmtiles extract https://build.protomaps.com/DATE.pmtiles london.pmtiles --bbox=-0.52,51.28,0.34,51.70
```

Put the file on the phone. Open it in the files app of the phone, and select
Fern Map. The app copies the file, and it reads only the tiles that the window
needs.

### Who made the map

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
| Make the light and the contour lines of a tile, in a worker | 25 ms |
| Read the places, at the first letter of a search | 3 to 5 ms |
| Search for `p`, `san` and `paris` | 0.7 ms, 0.9 ms and 3.4 ms |
| Search for `amsterdma`, which no name has | 12 ms |

The roads of a region come from its tiles of the zoom 14 or 15:

| Region | Map file | Tiles | Roads in the graph | Make the graph | Its file | Read the file |
|---|---|---|---|---|---|---|
| The middle of London | 8 MB | 56 | 76,191 | 0.3 s | 3.9 MB | 6 ms |
| Amsterdam, Utrecht, Den Haag and Rotterdam | 209 MB | 6992 | 1,227,394 | 9 to 11 s | 68 MB | 75 to 82 ms |
| From Des Moines to Minneapolis | 108 MB | 43,697 in all zooms | 1,125,701 | 9 to 10 s | 69 MB | 54 to 61 ms |

To make the larger graph needs 240 MB of memory. In this region, 970 searches
between random places took 0.1 ms on average, and 0.44 ms at most. The full trip
from Amsterdam to Den Haag, with its line and its steps, takes 3.2 ms. The trip
of 392 km from Des Moines to Minneapolis takes 4 to 6 ms.

A test program drew that trip on the computer with Mesa. The drive took 3 hours
and 45 minutes, with two pictures for each 3 seconds of it. The program had 224 MB
of memory at the start and 250 MB after 3 hours. The heap of Fern had 112 MB at
the start and 118 MB after 3 hours. The map tiles on the GPU had 21 MB at that
time. A phone did not run this yet.

A download from a daily build of Protomaps, on the network of the cloud server:

| Area | Tiles | Map file | Find the tiles | Get them |
|---|---|---|---|---|
| The middle of Utrecht | 98 | 8.0 MB | 2.9 s, 11 requests | 0.9 s, 3 requests |
| From Des Moines to Minneapolis | 43,697 | 108 MB | 4.3 s, 15 requests | 47 s, 164 requests |
| The Netherlands | 210,765 | 2.0 GB | 5.3 s, 19 requests | not measured |

All the tiles of the world have 929,477 triangles, and they need 22 MB on the GPU.
The app makes a large tile in steps, over more than one frame. `docs/WORKERS.md`
has the cost of a worker for a tile. The app frees the tiles that it did not use
when they need more than 128 MB, and when the phone has not much memory. It frees
all of them when its window does not show. The APK for arm64 and x86-64 has
15.3 MB.

The app runs on a phone, but no time in this section is from one. The app writes these lines to logcat. They give the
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
| `download_test.fern` | The map file of an area, a download that stops and goes on, the answers of a server, and a download in the app. |
| `hierarchy_test.fern` | The fastest ways, against a plain search on random graphs. |
| `route_test.fern` | The roads of a tile, the trips and their steps, the roads for each way to travel, the file of the roads, the road of a car, a drive with stops, and the best order of the stops. |
| `gpu_test.fern` | The pixels of the map and of the line of a trip, with the OpenGL ES of Mesa. |
| `online_test.fern` | The tiles and the routes of a server on the same computer, and each way to travel in the app. |

`emulator_check.py` drives the APK on an emulator. It turns the internet off in the
app, so that it needs no server. It moves the map and
searches for a town. It then sets the place of the phone with `adb emu geo fix`,
and gives the app a map file. At the end it drives in the town of the tests, and the
voice must read the next turn.

## What it does not have

- Forbidden turns and speed limits in a route of the phone. The tiles do not have
  them, so such a route can take a turn that a sign forbids. Obey the signs.
- The traffic on the roads.
- A voice for a trip by public transport, and a time for it that is not now.
- Instructions in a language that is not English.
- A search for a postcode of a country other than the United Kingdom.
- Places that change while the person types an address. The search starts after Enter.
- Icons for the points of interest. The map shows their names.
- A download that goes on while the window of the app is away for a long time.
