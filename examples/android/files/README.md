# Fern Files

A file explorer for Android with no Java code. It shows the storage of the
phone and the shares of SMB servers, such as a NAS or a Windows computer.
It also shows the folders of WebDAV, SFTP and FTP servers, and the
buckets of services that speak the S3 protocol.

The background is black, or a light grey in the light theme. The text is
white and grey. Red marks what is live: a filled button, a selected item, and a
saved server. The headings are words of round dots.

## What it does

- The home screen shows each storage with its free room, the usual folders
  of the phone, and the saved servers.
- A folder shows each directory before the files. The person can sort by
  name, by size or by date, show the hidden files, and filter by a part of
  a name.

- The person can pin a folder to the home screen. The home screen also
  shows the last 8 files that the person opened.
- A search looks in each folder below the folder that shows.

- **Search** on the home page finds a file or a folder of the phone by a
  part of its name (`index.fern`). A job writes the list of the storage to
  a file of the cache at the start and after each change that the app
  makes. The search reads that file, so it opens no folder.

- **Search inside the files** finds the files below the folder that hold
  a text (`seek.fern`). It reads plain text, and the documents that the
  app shows as text. It reads the first 256 KiB of a file, and 400 files
  at most. It does not read a PDF file.

- **Sizes** measures each folder of the folder that shows, and sorts by
  size, so the person finds what fills the storage.
- **Use** reads each folder below the folder that shows (`usage.fern`). Its
  page shows the room that pictures, video, music, documents, archives and
  apps take, and the 12 largest files. A tap on a file goes to its folder.

- The same page shows the files that have the same size and the same
  SHA-256 sum. A tap on one of the files chooses the file that stays.
  One button deletes the other copies, on a second tap.
- The same page lists the 12 largest files that did not change for a
  year.
- The app keeps the sort order, the hidden files setting, the pins and the
  recent files from one start to the next (`prefs.fern`).

- A folder shows as a list or as a grid of tiles. An image file of the
  phone shows a small picture of itself. Each small picture of a server
  is a whole download, so a server folder gets them only in the grid. It
  gets at most 24, from files of 4 MiB or less.

**Tab** opens the folder in a second tab, and the app holds at most 6
tabs. Each tab has its own folder, on the phone or on a server. A copy
in one tab pastes in a different tab. **Close** closes the tab that
shows.

A long press starts a selection:

- One button selects each item of the folder.
- The person can copy, move or delete the selection. Delete needs a second
  tap.
- The app pastes into the folder that shows, also from the phone to a
  server and back.
- **Zip** makes an archive of the selection in the folder that shows,
  and **Lock** makes that archive with a password.

- **Rename** gives each item of a selection of two or more a new name
  from one pattern. `{name}` is the old name and `{n}` is a number, so
  `Trip {n}` gives `Trip 1.jpg`, `Trip 2.jpg`. The end of each name
  stays. The card shows the new name of the first item.

A delete on the phone moves the items to the trash, a folder at the top
of the storage. The trash restores an item to its folder, or deletes it
for good. A delete on a server removes the item at once.

The trash keeps an item for 30 days. The app removes an older item when
it makes the index of the storage.

**Undo** shows next to the note of a delete to the trash, a rename, and
a move in one storage. It puts the items back, or gives them their old
names. A move that gave an item a new name has no **Undo**.

**Compare** shows in the bar of a copied folder (`compare.fern`). It
compares that folder with the folder that shows, on the phone or on a
server. Its page lists the files that are not the same and the files that
only one folder has. Two files of one size are the same when their
SHA-256 sums are the same, so the page also checks a copy.

A copy runs in steps of 8 MiB:

- The screen shows its progress, and a button stops it.
- A foreground service keeps the app at work while the window of the app
  is away, and its notification says what the copy does.
- A step that fails starts again from its byte, 3 times at most, after
  waits of 1.5 s, 3 s and 4.5 s. So a connection that drops for a moment
  does not end the copy.

**Compare each copied file with its source** is a setting of the home
screen. With it, the app makes the SHA-256 sum of each copied file and of
its source after the last step of the file. A copy with a different sum
stops, and the app names the file. The check reads each file again, so a
copy from a server takes more time.

The app keeps a record of a copy until the copy ends. A copy that fails,
or a copy that runs when Android stops the app, leaves its record. The
app then shows **A copy did not end** with **Continue** and **Discard**.

**Continue** reads the target first. A folder that is there, and a file
that is there with all its bytes, need no step. The file that the copy
was at starts again after the last full step that the target has. A
WebDAV server and an S3 service take a file whole, so that file starts
from its first byte.

**Sync** shows in the bar of a copied folder (`sync.fern`). It keeps the
folder that shows in step with the copied folder, and the home screen
keeps the pair under **In step**. A sync copies each file that the other
folder does not have, and it removes no file. The two folders can be on
the phone, on a server, or one on each.

- **Sync now** runs the pair again. Files go from the first folder to the
  second folder. The first file replaces a second file that has a
  different size or an earlier time.
- **Both ways** sends files to the two folders. A file of a different
  size goes from the folder that has the later file.
- **At start** runs the pair each time the app starts. The camera folder
  with a folder of a server makes a backup of the pictures.

A pair with **At start** also runs when the app comes back to the screen
after an hour or more.

Android does not run a sync while the app is closed.

The app does more for one file:

- A file has a screen with its size and its date. The app shows a JPEG,
  PNG, GIF, WebP or BMP file as a picture, and the first 64 KiB of each
  other file as text.

- Two fingers on a picture make it larger, to 8 times, and one finger
  then moves it (`../zoom.fern`). The GPU scales the part that shows, from
  one texture of the picture. One finger across a picture at its usual
  size goes to the next picture of the folder or to the one before.
  **Previous** and **Next** do the same.
- **Edit** on the text of a file opens an editor, and **Save** writes the
  file. The app offers it for a file of at most 64 KiB that is UTF-8.
  **Find** in the editor counts a text, and **Replace all** puts a
  different text in each of its places.

- **Bytes** on the text page shows the first 1024 bytes of the file as
  hexadecimal numbers and as ASCII (`peek.fern`).
- A Markdown file shows as a document: titles, paragraphs, lists, quotes
  and code. **Text** shows its source.

- **Open** shows the file in another app of the phone. A film or sound
  of a server plays as a stream, and each other file of a server goes to
  the cache of the app first.
- **Open with** shows the list of the apps that open the file, also when
  the phone has a usual app for its type.

The screen of a split APK bundle (`.apks`, `.xapk`, `.apkm`) shows what
it installs on this phone. **Install** installs its APKs as one app.

The screen of a file has more:

- The screen of an APK shows its package, its version, the Android that
  it needs and the permissions that it asks for (`apkinfo.fern`).
  **Install** gives the APK to the installer of Android.
  The screen also tells when the phone has the app: the same version,
  an earlier version, or a later version. The button is **Update** for
  an earlier version. Android does not install an earlier version over
  a later one.

- **SHA-256 sum** makes the sum of the file. The person can type or
  paste the sum that the file must have, and the screen says if the two
  sums are the same.
- **Look inside** shows the folders and the files of an archive. A tap
  on a file copies that one file to the phone and opens it.
- **Extract here** puts the files of an archive in a new folder beside
  it. "Archives" tells which archives the app reads.

- **Play here** plays a film or sound in the app (`video.fern`). The
  video shows between the bar and the controls. The controls start and
  stop it, go 10 seconds back or forward, and move to a position. A film
  of a server plays from a port of this phone, with no download first.

- A tap on the video gives it the whole screen, with no bars and no
  controls. The controls also hide after 3 seconds of play. A tap or the
  back key shows them again. The screen stays on while a video plays.
  The app keeps the place in each of the last 20 videos, and a video
  starts from that place the next time. **Previous** and **Next** go to
  the other videos of the folder.

- A video shows the subtitles of a SubRip file or a WebVTT file that is
  next to it and has its name, such as `film.srt` or `film.en.srt`
  (`subs.fern`). The **Subtitles** button turns them off.

- **View PDF** shows a PDF file one page at a time, with a button for
  the page before and a button for the page after (`pdf.fern`). Android
  draws each page. A file of a server goes to the cache of the app first.

- Two fingers make a page of a PDF larger, and one finger across the page
  turns it. A file with more than 3 pages has a field that goes to a page.

- A PDF file with a password asks for it. Android 15 and later open such
  a file. An older Android does not, and the app says so.

- **Share** gives the file to an app that the person picks, such as a
  mail app.
- A file shows a picture of dots for what it holds: an image, sound, a
  film, an app, an archive or other data.

Android must give the app access to all files. The home screen has a
button that opens that setting.

## SMB

`smb.fern` is an SMB client over TCP for the dialects from 2.0.2 to 3.1.1.
It signs in with NTLMv2 (`ntlm.fern`, `md4.fern`). `smb3.fern` has the
parts of SMB 3.

- With 3.1.1 the client encrypts each message with AES-128-GCM when the
  server has that cipher. It signs with AES-GMAC or AES-CMAC otherwise.
- With 3.0 and 3.0.2 it signs each message with AES-CMAC.
- With 2.0.2 and 2.1 it signs each message with HMAC-SHA256.
- It verifies the signature or the tag of each reply.

A server from 2.1 takes up to 4 MiB in one read or one write. The client
pays one credit for each 64 KiB. Through a link with a round trip of 4 ms,
a file of 200 MiB moves at about 80 MiB/s.

Each operation makes its own connection, because a worker is a process of
its own and cannot share a socket.

The person gives the address of the server, or picks it from a scan of
the network of the phone (`scan.fern`). An address such as
`nas.local:4450` gives a port other than 445. The app asks the server for its
disk shares (the call NetrShareEnum on the `srvsvc` pipe), and the person
picks one or types its name. With no share, or with `/`, the top of the
server shows each share as a folder. The app does not make, rename or delete
a share. A move from one share to another is a copy and then a delete. The
share can also have a folder after its name, as in `media/Films`. The password field shows dots. The app keeps
the servers in a file that a key of the Android Keystore seals
(`vault.fern`).

## WebDAV

`dav.fern` is a WebDAV client, for Nextcloud and for the WebDAV service of
a NAS. A PROPFIND lists a folder, and a GET with a range reads a part of a
file. A PUT writes a file whole, from memory or from a file of the phone.
MKCOL makes a folder, DELETE deletes an item, and MOVE renames one. A
rename does not replace an item that has the new name.

The form of a server has a choice between SMB, WebDAV, SFTP, FTP and S3. A
WebDAV server has an address with `https://` or `http://`, a user and a
password. `store.Link` holds each kind, so each screen and each copy work
with all of them. A copy to a
WebDAV server sends each file whole in one step, from a file of the phone.
The client holds the whole file in memory for that step, because
`std/fetch` sends a body from memory only.

A NAS often has a certificate of its own, which the phone does not trust.
The folder then shows the SHA-256 fingerprint of that certificate, and a
button that trusts it. The saved server keeps the fingerprint as its pin,
and the client then trusts only a certificate with that fingerprint
(`verify.pinned` and `fetch.send_trusting`).

The client reads the XML of a list with a small reader of its own. The
reader keeps the local name of each tag, so each prefix of a namespace
works. `dav_test.fern` checks it with the replies of RFC 4918, Nextcloud
and Apache. `scripts/files-dav-check` runs `dav_live.fern` against the
WebDAV server wsgidav, and the Android lane of CI runs that script.

## SFTP

`ssh.fern` is an SSH client, and `sftp.fern` is the file service of SSH on
it, at version 3. The key exchange is curve25519-sha256. The host key is
Ed25519, ECDSA with P-256 or P-384, or RSA with SHA-256 or SHA-512. The
cipher is AES-GCM with a key of 256 or 128 bits. The user signs in with a
password, as the method `password` or as the answer to each question of
`keyboard-interactive`.

The user can also sign in with a key. The form of the server makes an
Ed25519 key and shows its public line. The person puts that line in the
file `.ssh/authorized_keys` of the user on the server. A button gives the
line to another app. The app tries the key first, and then the password
when the server does not take the key.

The vault keeps the key with the saved server. The client reads no key
files.

A server has an address, a user, a password and a folder. An address can
have a port, as in `nas.local:2222`. An empty folder is the home folder of
the user.

The app does not know the key of a server that it sees for the first
time. The folder then shows the SHA-256 fingerprint of the key in the form
that OpenSSH shows, and a button that trusts it. The saved server keeps
the fingerprint as its pin. When the key of the server changes, the folder
shows the new fingerprint and does not sign in: the password does not go
to a server with a key that the person did not accept.

A read asks for 32 parts of a file before it reads the first answer. A
write sends 32 parts before it reads the first status. A list shows a
link as the file or the folder that it goes to.

`scripts/files-sftp-check` runs `sftp_live.fern` against OpenSSH with each
kind of host key, and the Android lane of CI runs that script. The
emulator check of that lane also adds the SSH server in the app. It
accepts the key after the app shows the fingerprint of the server, and
it copies a file each way.

## FTP

`ftp.fern` is an FTP client with passive mode. It asks for the list of RFC
3659 (MLSD), which gives exact sizes and times. A server without that
list gives the list of Unix, and the client reads that one. A data
connection goes to the address of the server, not to the address that the
server names. A server behind a router names an address that the phone
cannot reach.

A new FTP server in the form has TLS on (RFC 4217). The client sends
`AUTH TLS` and then signs in, so the password goes encrypted. Each data
connection has TLS too, and it offers the session of the control
connection, because some servers accept no other session. A server with a
certificate of its own shows its SHA-256 fingerprint the first time, as a
WebDAV server does. The saved server keeps the fingerprint as its pin.

A switch in the form turns TLS off for a server that has none. FTP with
no TLS has no encryption, and the form says so.

`scripts/files-ftp-check` runs `ftp_live.fern` against pyftpdlib with each
kind of list and with TLS on each connection. The Android lane of CI runs
that script. The emulator check of that lane also adds an FTP server with
TLS in the app, accepts its certificate, and copies a file each way.

## S3

`s3.fern` is a client for object storage that speaks the S3 protocol:
Amazon S3, Cloudflare R2, Backblaze B2, Wasabi and MinIO. The form takes
the address of the service, the region, the bucket, the access key and
the secret key. The address of the bucket is its name as the first part
of the path.

Each request has a Signature Version 4. The signature proves the secret
key, and the secret key does not go to the service. A wrong time on the
phone makes the service refuse the signature.

A bucket has no folders. The app shows each key up to a slash as a
folder, and **New** makes an empty key that ends with a slash. The
service has no rename, so a rename copies each key and deletes the old
one. A rename or a delete of a folder moves at most 10000 keys.

The service takes a file whole. A file of the phone goes in one request
of at most 5 GiB, and the signature does not cover its bytes. Thus use
an address with `https://`.

`scripts/files-s3-check` runs `s3_live.fern` against
`scripts/files-s3-server.py`. That store computes the signature of each
request itself and refuses a request with a different one. It gives two
keys in each page of a list. The Android lane of CI runs that script.

The app does not speak to Google Drive, Dropbox or OneDrive. Each of
those services needs an app that its owner registered with the service.

## Other apps

Android lets another app read a file only through a content provider.
`open.fern` has one: `dev.fern.files.Shared`, a @jni class that extends
`ContentProvider`. `fern -apk` puts each such class in the manifest as a
provider that is not exported, with the name of the class as its authority.
The app gives access to one URI with each intent, for reading only.

## Files from other apps

Another app gives a file to the app with "open with" or with "share".
`fern.toml` has the intent filters: a VIEW filter for an APK and for the
types that a bundle can have, and a SEND filter for each type.

`dev.fern.files.Main` is a @jni class that extends `NativeActivity`. Its
`onNewIntent` gives an intent to an app that runs. The app takes the
intent one time, and a job copies the file to the cache of the app. Then
the screen of that file shows. Thus an APK from a browser has **Install**
after one tap.

The other app must give access to its file with the intent. When the app
cannot read the file, it tells the person and starts no copy.

## The installation of an APK

**Install** sends the APK to the installer of Android with the action
`INSTALL_PACKAGE` and the type of an app package. The installer asks the
person before it installs. The action `VIEW` is not correct here: this app
also takes an APK with `VIEW`, so Android shows a list of apps for it.

- The installer ignores an APK from an app that does not hold
  `REQUEST_INSTALL_PACKAGES`, so the app holds that permission.
- The first time, the installer sends the person to the setting of
  Android that lets this app install apps.
- An APK of a server goes to the cache of the app first.

The app reads the package and the version from the binary manifest of
the APK. It reads only the directory of the archive and the manifest.
Thus a large APK of a server does not come to the phone for that.

## The installation of a bundle

A bundle is one app as a base APK and split APKs in a zip archive. Its
name ends with `.apks`, `.xapk` or `.apkm`. The screen of a bundle shows
the package and the version of its base APK, and what **Install** does.

- The app installs each APK that is for all phones.
- An APK for a processor kind has that kind in its name. The app installs
  the APKs of the best kind that this phone has, and no other kind.
- A set of `bundletool` has a `splits` folder. The app installs from
  that folder only.
- A set of `bundletool` for an old phone has only a `standalones`
  folder. Each APK in it is the full app. The app installs one of them,
  of the best kind that this phone has.
- The data files of the bundle, below `Android/obb`, go to the storage.

`bundle.fern` has these rules. A job writes one APK or one data file to
the phone, and then the next job starts. The button shows the step, such
as "Unpacking 2 of 4…". A bundle of a server does not come to the phone
two times, because `archive.fern` reads the zip archive in ranges.

The APKs go to the cache of the app and then to the installer. The app
does not start when the storage has less free space than two times the
size of the files.

The installer of Android takes more than one APK only through a
`PackageInstaller` session. `installer.fern` makes the session.
`dev.fern.files.Installer` is a @jni class that extends
`BroadcastReceiver`. The app registers it on a thread of its own, not
exported.

The receiver copies each APK to the session and commits it.
Android then sends the result to the same receiver. For a result that
needs the person, the receiver starts the screen of Android that asks.
The app shows each other result on the screen of the bundle.

## Apps

**Apps** on the first page lists the apps of the phone (`apps.fern`):
the name, the version, the size of the APK files and the package of each
one. A field searches the list, and a switch adds the apps of the phone
itself. Android shows this app the apps that have a main activity.

The page of an app opens the app, shows its page in the settings of
Android, and asks Android to remove it. **Save the APK** copies the APK
file to Download. An app with split APKs becomes a bundle, which
**Install** takes.

## Archives

`archive.fern` reads a zip archive from the phone or from a server. It
reads the directory at the end of the file and then only the ranges that
it needs. It reads the zip64 records, so an archive or a file in it can
be larger than 4 GiB. It writes a file in steps and checks the CRC-32 of
each file. The APK screen, the bundle screen and the two archive buttons
all use this one reader.

`unpack.fern` knows which names are archives.

- Zip: `.zip`, `.jar`, `.apk`, the bundle names, `.aar`, `.war`,
  `.epub`, `.cbz` and the office documents.
- Tar: `.tar`, and `.tar.gz` or `.tgz`. The app reads these in steps, at
  each size.
- Tar with bzip2, xz or zstd, at most 256 MiB.
- 7z: `.7z`, with each group of its files at most 256 MiB.
- One packed file: `.gz` at each size, and `.bz2`, `.xz` or `.zst` at
  most 256 MiB. **Extract here** writes the file without that ending.

`lock.fern` is the encryption of zip archives. The app reads an archive
that has the old encryption of PKZIP, or AES with a key of 128, 192 or
256 bits. It asks for the password when it extracts the archive or opens
a file of it. A wrong password makes no folder. **Lock** writes AES with
a key of 256 bits, in the AE-2 format of WinZip. The names of the files
are not encrypted, because the zip format does not encrypt its directory.

`seven.fern` reads a 7z archive. It knows the methods Copy, LZMA, LZMA2,
Deflate, BZip2 and Delta. It also reads an archive that has AES with a
password, and an archive that hides its names behind the password. It
does not know the BCJ filters or PPMd, and it tells the name of a method
that it does not know. The app makes no 7z archive.

A tar archive has no directory. Thus **Look inside** reads the full
archive one time to list it. The reader knows the long names of GNU tar
and of pax. A name that goes out of the new folder is an error.

## Streams

A player reads a film a part at a time, and moves in it. `stream.fern`
is an HTTP server on a port of the phone that answers range requests, and
reads each part of 4 MiB from the share. The app gives the player the
address of the file on that server. The address has a token that is new
for each file, so no other program finds the file. The server listens
on 127.0.0.1 only, so no other machine of the network reaches it. A new stream ends the
server of the stream before it.

A stop request ends that server as a signal does, so its worker gives a
result to the app.

## Documents, books and comics

**Read** on the screen of a Word, PowerPoint, Excel or OpenDocument text
file shows the text of the file (`doc.fern`). Each of these files is a
ZIP archive of XML files, so the app reads them with its own archive
reader. A title and a list keep their form. Pictures, tables and the
styles of the text do not show. The app does not change a document.

An EPUB book shows a chapter at a time, and a workbook shows a sheet at
a time. **Previous** and **Next** go from one part to the other.

A comic book in a `.cbz` file shows a page at a time (`comic.fern`). The
pages come in the order of the numbers in their names, so `page2` comes
before `page10`. A finger across the page turns it.

## Changes to a picture

The picture page turns a JPEG or PNG picture to the left or to the
right, and mirrors it (`retouch.fern`). When the picture is larger than
the view, **Crop** keeps the part that the view shows. **Save a copy**
writes the result as a new file, `photo edited.jpg` for `photo.jpg`. The
first file stays as it is.

The decoders and the encoders are those of the Fern standard library, so
a job does the work and the screen stays free. The copy of a JPEG file
is upright: the app applies the EXIF orientation and then drops it. The
copy has no other EXIF data.

## The map of a folder

**Use** in a folder shows what the folder holds. The end of that page
has a map: a box for each folder and file at the top of the folder, with
an area in proportion to its bytes. A row below the map names each box.
A tap on the row of a folder goes to that folder.

## Tags

The screen of a file has a row of five colours. A tap gives the file the
tag of that colour, and a second tap removes it. The list of a folder
shows the tag as a dot. The home screen has a row for each tag in use,
and a tap on the row lists its items. The app keeps a tag by the path of
its item, so an item that moves loses its tag.

## The password of the app, and the vault

**Set** in the LOCK section of the home screen gives the app a password
(`guard.fern`). The app then shows only a lock screen when it starts.
The app keeps a salt and a PBKDF2 key of the password, not the password.
The password hides the app. It does not encrypt the files of the phone,
and a different app with access to the storage still reads them.

The app locks again when it comes back after a minute or more away from
the screen. A copy that runs keeps the app open. **Lock now** does not
lock during a copy, and it tells that.

**Vault** is in a selection and on the screen of a file (`safe.fern`).
It moves the items into an archive with a password, in the hidden
folder `.FernVault`. The archive has AES encryption. The app removes an item
from its folder only after the archive lists each of its files. A new
vault asks for its password two times. The app keeps a key of that
password, so each archive of the vault has the same one.

**Take out** on the screen of an archive of the vault extracts it into
the Downloads folder and removes the archive. The vault hides what the
files hold. It does not hide their names: a ZIP archive keeps its list
of names in the clear. The app cannot give back a lost password.

## The search for servers

**Find servers** on the form of a server looks at each address of the
network of the phone (`scan.fern`). It finds the addresses that listen
on the port of the kind of the server: 445 for SMB, 22 for SSH, 21 for
FTP and 111 for NFS. A WebDAV server and an S3 service have an address
of the web, so their forms have no such button.

## A backup of the settings

**Save** in the BACKUP part of the home screen writes
`Fern Files settings.fernbackup` to Downloads (`backup.fern`). The file
holds the saved servers with their passwords, the pins, the tags, the
pairs of folders and the other settings. The person gives a password of
8 characters or more. PBKDF2 makes a key from it, and
ChaCha20-Poly1305 seals the file with that key.

The screen of such a file has a field for the password and **Restore**.
The settings of the file replace the settings of the app. The password
of the app and a copy that did not end are not in the file.

## The signer of an APK

The screen of an APK shows the SHA-256 sum of the certificate that
signed the file. The app reads it from the signing block of the file,
schemes v2 and v3 (`apkinfo.fern`). When the phone has the app, the
screen compares the two certificates. Android does not install an update
from a different signer, so the screen tells that before the install.

## NFS servers

**Add a server** has the kind NFS (`nfs.fern`). The form takes the
address of the server, the folder that the server exports, and a user
number. The app speaks NFS version 3 over TCP. It asks the port mapper
of the server for the ports, and then it mounts the folder. It reads and
writes files as it does on each other server.

NFS with these credentials has no password and no encryption. The server
trusts the address of the phone and the user number. So use it only on a
network that you trust. `scripts/files-nfs-check` runs the client
against NFS-Ganesha, a real server.

## Cards and USB drives

The home screen has a row for each storage below `/storage`: the storage
of the phone, an SD card, and a USB drive that Android mounted. Each row
shows the free room of that storage. The app reads and writes a card or
a drive as it does the storage of the phone.

## Shortcuts of the launcher

A long press on the icon of the app shows four shortcuts: Downloads,
Search, Vault and Trash. The app gives them to the launcher when it
starts (`std/android/shortcuts`). A tap on one starts the app at that
place. A locked app drops the shortcut and shows the lock screen.

## Links, a folder for a browser, and downloads

**Link** on the screen of a file serves that file to the network of the
phone. The screen shows the address as text and as a QR code
(`qr.fern`), so a second device opens the file with its camera. The
address has a token that is new each time. **Stop** ends the server.

**Serve** in a folder does the same for the folder. A browser on the
network gets a page for each folder and the bytes of each file. A path
that goes above the folder has no answer.

At first the browser only reads. **Take files** on the card of the link
lets the browser add files, and gives the link a new address. The page
then has a field for files and the button **Send to the phone**. The
browser sends a file in pieces of 4 MB. The server does not write on an
item that the folder has, and it takes no name that starts with a dot.

The address is also a WebDAV folder. A file manager of a computer reads
it as a network folder. With **Take files**, that client adds files and
folders. No request removes, moves or replaces an item of the phone.

**Read only** takes that permission back, also with a new address. The
server of the old address ends when its open connections are idle, which
took 2 seconds in the test.

The network sees a link while it is open. The traffic has no encryption,
so use a link only on a network that you trust.

**Download** at the end of the home screen takes an HTTP address
(`web.fern`). The file goes to the Downloads folder in the steps of a
copy. So it has the progress bar, the retries and the notification of a
copy. A name that the folder has gets a number.

## The file picker of the system

`docs.fern` is a documents provider: the file picker of Android shows
each saved server, so each app of the phone can open a file of a server.
Another app can also save a new file to a server, change a file, and
delete a file or a folder. `fern -apk` puts a @jni class that extends
`DocumentsProvider` in the manifest as a provider that only the picker
can ask.

A file goes to the cache of the app in full before the other app reads
it. A file that the other app writes goes to the cache first. When the
other app closes it, a thread sends it to the server under a hidden
name. A rename that replaces the old file ends the upload, so a lost
connection does not leave a part of a file. The listener of
that close is a @jni class that extends `java.util.Properties`, which
keeps the server and the path of the file.

## Tests

`protocol_test.fern` checks MD4 and NTLMv2 against their specifications,
reads a directory listing and a list of shares, and verifies a signature.
It also copies a directory in steps and reads the manifest of an APK.
It chooses and writes the parts of a bundle, and makes the SHA-256 sum
of a file. It lists and extracts a tar archive, with and without gzip.
`files_test.fern` runs the app on the simulator of `std/android/ui`, with a
temporary directory as the storage of the phone.

`smb_live.fern` checks the SMB client against a real server, and
`stream_live.fern` serves a file of a share for a check of the stream.
`scripts/files-samba-check` runs it against Samba with each set of
dialects and signature rules, and the Android lane of CI runs that script.
`sftp_live.fern` and `ftp_live.fern` do the same for the SFTP client and
the FTP client.

`emulator_check.py` operates the APK on an Android emulator through the
accessibility tree. It reads a text file and shows the two pages of a
PDF file. It gives the password of a second PDF file, and it requires
that a picture with an Exif orientation shows turned. It finds this app on the Apps page and copies its APK. With a video file as its last argument, it plays the video in
the app and requires the picture on the screen. It copies a picture, deletes and restores a file, reads the
two content providers, and opens a file.

It also installs an APK: it taps Install in the app, allows the
installation in the installer of Android, and requires the package on
the device. Then it does the same with a bundle that holds that APK, and
requires the data file of the bundle in the storage. The screen of the
bundle must tell that the phone has this version.

It also gives the APK to the app with a VIEW intent, and requires the
screen of that APK. The Android lane of CI runs it.

The lane also starts Samba with `scripts/files-samba-serve`. The check
then adds that server in the app, reads a file of the share, and copies a
file in each direction. Last, it reads the server through the provider of
documents, as the file picker of the system does.
It then starts wsgidav with `scripts/files-dav-serve`, adds that WebDAV
server in the app, and does the same read and copies with it.

```sh
fern -apk files.apk examples/android/files/app.fern
```

The [nightly release](https://github.com/JakeChampion/lang/releases/tag/nightly) has a signed `fern-files.apk` from `main`. Each nightly uses the same key, so it installs over the one before it.
