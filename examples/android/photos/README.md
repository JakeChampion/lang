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
- From Android 14, the person can give the app only some photos. The app
  then says so and shows a button that changes them.

## Formats

The decoders of JPEG, PNG, WebP and GIF are in the standard library, in
Fern. A worker of `std/worker` reads a file and makes its small picture, so
the grid moves while the pictures arrive. A JPEG decodes at one half, one
quarter or one eighth of its size, and the app turns it to its EXIF
orientation.

A worker cannot call Android. Thus the program asks Android for the pictures
of the other formats on the loop thread, one for each turn of the loop. HEIC
and AVIF use the decoder of Android (`std/android/image`). A video, and a
file that no decoder reads, use the small picture that Android keeps
(`photos.thumbnail` of `std/android/photos`).

An animated GIF or WebP shows its first picture. The large picture has at
most 8 million pixels.

## Memory

The program keeps at most 96 MB of small pictures. The oldest ones go first,
but not those that show. A row of the grid has only two numbers, and the list
builds only the rows that show.

## Files

- `gallery.fern` is the program, with no Android code: the `Model`, the
  `Msg`, the `view`, the `update`, the jobs of the workers, and `effects`.
  A `Device` gives the functions that need the phone.
- `days.fern` divides the photos into days and rows.
- `picture.fern` decodes a file, with its top up.
- `../zoom.fern` has the view that two fingers change. The Files app uses it
  too.
- `app.fern` gives the program its device.
- `icon.fern` draws `icon.png`.

## Tests

`internal/testing/e2e/android_gallery_test.go` runs two checks:

- `TestAndroidGalleryProgram` runs `gallery_test.fern`: the program on the
  simulator of `std/android/ui`, with real JPEG and PNG files. With
  `PHOTOS_UI_PNG` set to a directory, the tests write the screens there.
  With `PHOTOS_ICON` set to a path, they write the icon there.
- `TestAndroidGalleryApk` builds the APK and checks its entries and its
  permissions.

`emulator_check.py` drives the APK on an emulator in CI. It puts two photos
and a video on the device, requires them in the grid, and moves one photo to
the trash.
