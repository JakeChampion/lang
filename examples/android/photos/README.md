# Photos: a photo gallery

Photos shows the photos and the videos of the phone. It has no internet
permission, so they stay on the phone.

## What it does

- The photos stand in a grid below the name of their day, with the newest
  first. The Albums tab has a picture and a count for each folder.
- A tap shows one photo. Two fingers make it larger, and one finger moves a
  large photo. One finger across a photo at its usual size shows the next
  photo or the one before.
- A video has its length on its picture. Play starts it in the video player
  of the phone.
- A long press selects a photo, and then a tap adds or removes one. A tap on
  the name of a day adds or removes all the photos of the day.
- Share gives the photos to a different app.
- Delete moves the photos to the trash of Android. Android asks the person
  first, so the app needs no permission to write. Android deletes the files
  after 30 days.
- Edit turns a photo, cuts it with a frame, and changes its light, its
  contrast and its colour. Save puts a copy in `Pictures/Fern Photos`, and
  the photo stays as it is.
- The Map tab shows where the photos are from. A list below the map has the
  cities of the part that shows, with the photos of each one.
- The Search tab finds photos by words, such as "a red house".
- From Android 14, the person can give the app only some photos. The app
  then says so and shows a button that changes them.

## Formats

The decoders of JPEG, JPEG XL, PNG, WebP and GIF are in the standard library, in
Fern. A worker of `std/worker` reads a file and makes its small picture, so
the grid moves while the pictures arrive. A JPEG decodes at one half, one
quarter or one eighth of its size, and the app turns it to its EXIF
orientation.

A JPEG XL file with losses has the means of its blocks of 8 by 8
pixels, and most small pictures come from these. A JPEG XL file with more
than 20 million pixels shows only its means on the whole screen. The list
of the app comes from the MediaStore of the phone. So a JPEG XL file shows only
if the MediaStore knows the type `image/jxl`.

A worker cannot call Android. Thus the program asks Android for the pictures
of the other formats on the loop thread, one for each turn of the loop. HEIC
and AVIF use the decoder of Android (`std/android/image`). A video, and a
file that no decoder reads, use the small picture that Android keeps
(`photos.thumbnail` of `std/android/photos`).

An animated GIF or WebP shows its first picture. The large picture has at
most 8 million pixels.

## Search

A CLIP model gives a row of 512 numbers for each photo and for the words
(`std/ai/clip`). The photos whose rows agree best with the words show, with
the best photo first. The model is TinyCLIP-ViT-8M-16-Text-3M-YFCC15M, with
the MIT licence. It knows English words.

The app has no internet permission, so it cannot get the model. The Search
tab has a button for each of the two files, 96 MB together, and the button
opens the file in the browser. The person then chooses each file in the
picker of Android. The app copies it to its private directory when its
SHA-256 is that of the model.

A worker then makes the rows of 16 photos at a time, from their small
pictures. It has a low priority, and it stops while the app is not on the
screen. A search during that time finds the photos that are ready.

These are the times on one x86-64 container, on 2026-12-31. A row needed
about 70 ms. A search of 10,000 photos needed 154 ms, with the load of the
model. A phone has different times.

A row is 512 bytes in a file (`rows` in the directory of the model). So the
next start of the app makes only the rows of new photos and of photos that
changed. A video gets a row from the small picture that Android keeps.

A search always gives the 60 best photos, also when no photo shows what the
words say.

## Map

A JPEG photo of a phone can have its place in its EXIF data (`std/exif`).
Android gives that place to an app only with the permission
`ACCESS_MEDIA_LOCATION`, and the Map tab asks for it. The places stay on the
phone.

A worker reads the first 64 KB of 400 files at a time. It keeps the place of
each photo in a file (`rows.fern`), so the next start reads only new photos.
Then it puts each photo in the group of its nearest city. A photo with more
than 1.5 degrees to each city is in the group "Far from a city".

The app does not read the place of a HEIC, WebP, PNG or JPEG XL photo, nor
of a video.

The app has the map in it, because it has no internet permission. The file
`assets/world.bin` has 244 KB: the land, the lakes, the borders and 7,342
cities of [Natural Earth](https://www.naturalearthdata.com), which is in the
public domain. `scripts/gen-photos-world.py` writes the file.

A worker draws the part that shows, with `std/vector`. The map has the
Mercator projection, and two fingers make it up to 60 times larger. At that
size, the coasts have straight parts, and the map has no roads.

## Edits

An edit is seven numbers and a count of turns, so a change of the mind loses
nothing. The page shows it on a picture of at most 1.5 million pixels. The
light of the scene doubles for each 50 steps of the Light slider.

For the copy, a worker decodes the file again, with up to 50 million pixels.
It makes the edit and writes a JPEG file with quality 92. The copy of a JPEG
file keeps its EXIF data and its colour profile (`with_details` of
`std/jpeg`). So the copy stands beside the photo in the grid, on the same
day. Android decodes a HEIC or AVIF file for its copy, and that copy has no
EXIF data.

## Memory

The directory for the cache of the app keeps the small pictures as JPEG files
(`store.fern`). So the next start of the app does not decode the photos again.
The name of a file has the number, the size and the date of the photo. A photo
that changed gets a new picture. When the files have more than 256 MB, a worker
removes the oldest ones.

The program keeps at most 96 MB of small pictures. The oldest ones go first,
but not those that show. A row of the grid has only two numbers, and the list
builds only the rows that show.

## Files

- `gallery.fern` is the program, with no Android code: the `Model`, the
  `Msg`, the `view`, the `update`, the jobs of the workers, and `effects`.
  A `Device` gives the functions that need the phone.
- `days.fern` divides the photos into days and rows.
- `picture.fern` decodes a file, with its top up.
- `search.fern` has the files of the model, the rows, and the work of the
  search.
- `rows.fern` keeps a short row of bytes for each photo, for the search and
  for the map.
- `places.fern` has the place of each photo, the groups, and the work of the
  map.
- `world.fern` reads the file of the map, draws a part of it, and finds the
  nearest city.
- `store.fern` keeps the small pictures as files.
- `edit.fern` has the edit, its pixels, and the frame of the cut.
- `../zoom.fern` has the view that two fingers change. The Files app uses it
  too.
- `app.fern` gives the program its device.
- `icon.fern` draws `icon.png`.

## Tests

`internal/testing/e2e/android_gallery_test.go` runs two checks:

- `TestAndroidGalleryProgram` runs `gallery_test.fern`: the program on the
  simulator of `std/android/ui`, with real JPEG and PNG files. The search
  has the small model with random weights of `examples/ai/testdata`. With
  `PHOTOS_UI_PNG` set to a directory, the tests write the screens there.
  With `PHOTOS_ICON` set to a path, they write the icon there.
- `TestAndroidGalleryApk` builds the APK and checks its entries and its
  permissions.

`emulator_check.py` drives the APK on an emulator in CI. It puts two photos
and a video on the device and requires them in the grid. It saves a turned
copy of one photo, and it moves that photo to the trash.
