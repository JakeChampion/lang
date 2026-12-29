# Fern Music for Plex

A music player for the music libraries of a Plex Media Server. It has no
Java code and no codec of the system. It is a second app beside the Plex
client of [`../plex`](../plex/README.md), which plays films and shows.
This app plays music only.

A worker gets the file of a track as it is on the server. The decoders of
[`../tune`](../tune/README.md) read the file, and AAudio plays the
samples. So a FLAC file plays with each bit that it has on the server. For
a format that the decoders do not read, such as WMA, the server makes an
MP3 file.

## What the player does

- **Sign-in.** The app shows a code. The person types the code at
  `plex.tv/link`. The app then finds the servers of the account, and asks
  each address of a server at the same time. It keeps the first address
  that answers, in the order local, remote, relay.
- **Library.** The Home tab shows the rows that the server makes, such as
  "Recently Added". The other tabs show the artists, the albums as a grid
  with four orders, the playlists, and a search.
- **Playback.** A tap on a track makes the list that shows the queue. The
  player gets the file of the track and the file of the next one. A FLAC,
  an MP3 or a WAV track starts when the phone has its first bytes. An M4A,
  an Ogg Vorbis or an Opus track starts when the phone has the file.
- **Gapless.** A track that ends goes on to the next one in the same
  stream of sound, when the two have the same rate.
- **Crossfade.** The end of a track fades into the next one over 3, 6 or
  10 seconds.
- **Loudness.** The server measures the loudness of each track and of each
  album. The player plays a track at the gain of the track or of its album.
- **Radio.** "Library Radio" plays tracks of the library in a random
  order. The page of an artist starts a radio of that artist. The menu of
  a track starts a radio of tracks that sound like it. A radio gets more
  tracks near its end, so it does not stop.
- **Downloads.** An album, a playlist or a track has a Download button.
  The phone keeps the files of the downloads. The Downloads button shows
  them, and they play when the server does not answer.
- **Playlists.** The menu of a track puts it in a playlist or in a new
  one. In a playlist, the menu moves the track or takes it out.
- **Queue.** The menu of a track shows "Play next" and "Add to queue". On the
  screen of the queue, a long press moves a track and a swipe takes it out.
- **Lyrics.** A track shows the lyrics that the server has for it. For
  lines with times, the screen shows the line that the track is at.
- **Ratings.** The screen of the track has 5 stars. A tap on a star gives
  the track that rating on the server.
- **Reports.** The server gets the state of the player each 10 seconds of
  sound, and marks a track as played near its end.
- **Sound.** The settings have an equalizer of five bands with presets,
  and a sleep timer stops the player after 15, 30 or 60 minutes of sound.
- **Android.** The media session shows the track with its picture on the
  lock screen and with the media controls. A foreground service keeps the
  sound while the app is away. A call stops the sound, and so do
  headphones that come out. A widget of the home screen shows the track
  with three buttons. Android Auto shows the playlists, the albums, the
  artists, the library radio and the downloads.

The colors of the screens come from the picture of the track that plays.
The settings can turn that off.

## The files

- `music.fern` builds the requests of the music API and reads the replies.
  It uses the requests of `../plex/plex.fern` for the sign-in and the
  servers.
- `jukebox.fern` is the program: the state, the messages, `update` and
  `view`. It has no Android code and sends no request. The `wants` of the
  state tell the device what to do. Its `jobs` are the work of the
  workers.
- `player.fern` does the two on a device. It has the work of a worker: a
  request, the pictures of a list, or the file of a track. It also has the
  pump that gives the samples of a file to the stream of sound.
- `app.fern` gives the device of the phone.

## The files of the tracks

A worker gets a file a part at a time with the `Range` header. It puts
each part at the end of a `.part` file. The first part is 512 KiB, so the
track starts soon. The player reads the `.part` file while it grows. It
gives the stream samples only while the phone has the next window of the
deck. A complete file gets the name of the track.

When the connection stops, the worker tries the part again two times, and
a request for the library one time. Then
the player asks the account for the addresses of the server again, and it
tries the address that failed last. The queue and the place in the track
stay. This helps when the phone moves to a different network or starts a
VPN. The player shows the error when no address gives the file.

The phone keeps the files, so a track that played before plays again with
no network. When the files have more than 2 GiB, the oldest files go. The
files of the downloads stay.

A seek in a track whose file a worker gets goes to the new place when the
phone has that part of the file. The player writes the byte that it reads
in `jump.txt`. When the byte is more than 512 KiB after the bytes of the
phone, the worker starts there. They go to a second
file, whose name ends with the number of its first byte. The worker then
gets the bytes between, and makes one file of the two.

A file that the server makes has no size before its end, and the server
gives no part of it. A worker reads its reply a piece at a time with
`fetch.open` and puts each piece in the `.part` file. The track starts
when the phone has the first bytes. A seek in this track waits for the end
of the file.

## Build and run

```sh
fern -apk plexmusic.apk examples/android/plexmusic/app.fern
adb install plexmusic.apk
```

To use a server with no account, give the address and a token of the
server to the activity:

```sh
adb shell am start -n dev.fern.plexmusic/android.app.NativeActivity \
  --es server http://192.168.1.20:32400 --es token TOKEN
```

## Tests

```sh
fern -run examples/android/plexmusic/music_test.fern
fern -run examples/android/plexmusic/jukebox_test.fern
```

`jukebox_test.fern` runs the player on the simulator of
`std/android/ui/sim`. A function of the test answers the requests as a
server does. The workers write the files of the tracks to a directory of
the host. With `PLEXMUSIC_UI_PNG` set to a directory, the test writes the
screens there as PNG files.

## Limits

- The tests use replies in the shape that a Plex Media Server sends. No
  test runs against a real server.
- The radio of an artist uses the station of the server and a play queue.
  When the server gives no station, the radio plays random tracks of the
  artist. The radio of a track uses the sonic analysis of the server. When
  the server has none, the radio plays random tracks of the artist of the
  track.
- A seek in a file that the server makes waits for the end of the file.
- No test ran a seek past the bytes of the phone, or a file that the
  server makes, against a real server.
- No test ran the widget or Android Auto on a device.
