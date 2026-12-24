# NFC tool

This directory has the first parts of an NFC tool for Android (#20876).

The app has four tabs. On the card tab, the phone is a loyalty card, and
it answers an NFC reader as a card. On the reader tab, the phone reads a
tag, and it reads the loyalty card of a second phone. On the write tab, the
phone writes a text or a link to a tag. On the passport tab, the phone
reads the chip of a passport.

The other files are libraries for the parts that come later. They are pure
Fern with no Android call. All the tests run on the host.

[What it does not have](#what-it-does-not-have) lists the parts that come
later.

## The app

```sh
fern -apk fern-loyalty.apk examples/android/nfc/app.fern
```

`fern.toml` has the settings of the APK: the permission `NFC`, the feature
`android.hardware.nfc.hce`, and the application identifier `F04645524E01`.
`fern -apk` declares the service of the card from them.

The screen shows the card: its label, its points and its number. The first
start makes the number at random. The phone keeps the number and the points
in the data directory of the app.

A reader selects the application of the card and sends its commands.
Android binds the service of the card for that. No activity of the app has
to run. The card answers while the screen is on, also on a locked phone.
`std/android/hce` gives each command to the loop of the app, and the
loop gives the response of [the card](#the-card-and-its-reader). When a
reader adds points, the phone keeps the new count at once.

The reader tab starts the reader mode of `std/android/nfc`. A tag that
comes near shows its identifier, its technologies, the data of each
technology, and the records of its NDEF message.

A tag with ISO-DEP can be the card of a second phone. The reader of
[the card](#the-card-and-its-reader) selects the application, and the screen
shows the label, the points and the number of that card. With the switch
on, the reader also adds 10 points. A thread of `std/android/nfc` does each
exchange, so the screen stays free.

On the write tab, the person types a text or a link. A link with no scheme
gets `https://`. After a tap on the button, the phone writes the message to
the next tag. A tag with no NDEF format gets the format. With the switch
on, the phone also makes the tag read-only, and no phone can change that
tag again.

The app refuses a tag before it writes: a tag that is read-only, a tag
that is too small, and a tag that cannot become read-only when the person
asked for that.

On the passport tab, the person types three fields of the machine
readable zone: the document number, the date of birth and the date of
expiry. The zone is the two lines of letters at the bottom of the photo
page. After a tap on the button, the phone reads the chip of the next
document with [Basic Access Control](#basic-access-control). The screen
shows the name, the document number, the issuer, the nationality, the two
dates, the sex, and the data groups that the chip has.

The app keeps no data of a document. The three fields and the data stay in
the memory of the app only. The data goes from the screen when the person
selects a different tab. The app does not examine the signature of the
data, so it cannot tell a real document from a copy.

Android does not emulate a card while the reader mode is on. Thus the
reader mode is on only while the reader tab, the write tab or the passport
tab shows.

Two phones with the app test each other: one shows the card tab, and the
other shows the reader tab.

## What it has

| File | Contents |
|---|---|
| `ndef.fern` | NDEF messages: the records of a tag, and the content of the known record types. |
| `tlv.fern` | BER-TLV data objects, which a card uses for its data. |
| `apdu.fern` | The commands and the answers that a reader and a card exchange. |
| `app.fern`, `fern.toml` | The app: the service of the card, and the loop. |
| `wallet.fern` | The program of the app: the four tabs, the card, and the messages. |
| `reader.fern` | The reader tab: its state, its screen and its messages. |
| `writer.fern` | The write tab: its state, its screen and its messages. |
| `document.fern` | The passport tab: its state, its screen and its messages. |
| `tag.fern` | A tag, a link and a signal of a tag, and what the app asks of the phone. |
| `tags.fern` | `tag.fern` on `std/android/nfc`: a tag and an event of that module for the app. |
| `card.fern` | The loyalty card that the phone is for a reader, and the reader of that card. |
| `bac.fern` | Basic Access Control of an e-passport chip: the keys, the two proofs, and the protected messages. |
| `passport.fern` | The reader of an e-passport chip: the machine readable zone, the list of the data groups, and the sequence of the commands. |
| `chip.fern` | An e-passport chip for the tests. It is not a part of the app. |

## NDEF messages

`ndef.parse` gives the records of a message, and `ndef.encode` gives the
bytes of a message. A `Record` has a type name format, a type, an ID and a
payload.

A tag can divide a record into chunks. `parse` joins the chunks, so a record
has its full payload. `encode` writes each record as one chunk. It uses the
short form of a record when the payload has fewer than 256 bytes.

`parse` gives an error for a message that breaks a rule of the format:

| Error | Rule |
|---|---|
| `Truncated` | The message ends in a record. |
| `NoBegin`, `Begin` | Only the first record starts a message. |
| `NoEnd` | The last record ends the message. |
| `Excess` | No bytes come after the last record. |
| `Chunk` | Each chunk after the first has the format number 6, no type and no ID. |
| `Field` | An empty record has no field. A record of an unknown type has no type. |

`record.content()` gives what a record holds:

| Content | Record |
|---|---|
| `Text` | A text record (`T`), in UTF-8 or UTF-16, with its language code. |
| `Uri` | A URI record (`U`) with one of the 36 prefix codes, or a record of an absolute URI. |
| `Media` | A record with the data of a media type. |
| `App` | An Android application record: the package of the app that opens the tag. |
| `External` | A record of an external type. |
| `Nothing` | An empty record. |
| `Opaque` | A record of a type that the module does not read. |

A record of a known type with a payload that is not correct gives a `Fault`.

`ndef.text`, `ndef.uri`, `ndef.media`, `ndef.external`, `ndef.app` and
`ndef.empty` make a record. `ndef.uri` uses the code of the longest prefix
that the URI starts with.

## BER-TLV data objects

A data object has a tag, a size and a value. The value of a constructed
object is data objects. `tlv.parse` gives the objects as a tree of `Node`,
and `tlv.encode` gives their bytes with each size in its shortest form.

- A tag has four bytes at most. `Node.tag` is the number that the bytes of
  the tag make: `0x9f26` for the bytes `9F 26`.
- A size has a fixed number of bytes. The form with no fixed size is an
  error.
- A zero byte between two objects has no meaning, as EMV permits.
- The tree has 16 levels at most.

`tlv.find` looks in one level. `tlv.find_deep` looks in all levels.
`tlv.at_path` follows one tag for each level.

## Commands and answers

`apdu.parse` reads a command of ISO/IEC 7816-4 in the short form or the
extended form, and `command.encode()` writes it. A `Command` has the four
bytes of the header, the data, and the number of bytes that the reader
expects. The writer uses the short form when the command fits in it.

An answer is data and a status of two bytes. `apdu.status_text` gives the
meaning of a status for a person.

## The card and its reader

With Host Card Emulation, the phone answers a reader as a card. The card of
the app is a loyalty card with a number and a count of points. Its
application has the name `F0 46 45 52 4E 01`.

| Command | Bytes | Answer |
|---|---|---|
| Select the application | `00 A4 04 00`, the name | The name and the label `Fern Loyalty`, as data objects |
| Get the number | `80 CA 00 C1` | The number of the card |
| Get the points | `80 CA 00 C2` | The points, as four bytes |
| Add points | `80 D0 00 00`, two bytes | The new points, as four bytes |

`card.step` takes the bytes of one command and gives the card and the bytes
of its answer. The card answers only after a selection. It holds 999,999
points at most. It keeps its points when it gives a status of an error.

`card.reader` is the other side. It selects the application, reads the
number and the points, and can add points. `reader.step` takes the bytes of
one answer and gives the next command. The reader stops at an answer that
is not an answer of the application.

The card has no secret, and each reader can add points. It is a
demonstration of the exchange and not a design for a real card.

## Basic Access Control

An e-passport chip gives its data only to a reader that knows three fields
of the machine readable zone: the document number, the date of birth and the
date of expiry. ICAO Doc 9303 Part 11 defines the exchange.

1. `bac.mrz_information` makes the text of the keys from the three fields
   and their check digits. `bac.document_keys` gives the two keys.
2. The reader sends `bac.get_challenge()`, and the chip gives a random
   number.
3. `bac.authenticate` gives the command with the proof of the reader. It
   takes the random numbers of the reader from its caller.
4. `attempt.session` examines the proof of the chip and gives the `Session`.
5. `session.protect` encrypts the data of a command and adds a checksum.
   `session.unprotect` examines the checksum of an answer and decrypts its
   data. Each of the two adds one to the counter of the session.

A protected command has the short form. An answer with a checksum that is
not correct is an error, and the session keeps its counter.

The module uses `std/crypto` for SHA-1 and `std/crypto/legacy/des` for
triple DES and for the checksum.

The module also has the chip side: `bac.chip_proof`, `session.command` and
`session.answer`. The chip of `chip.fern` uses it.

## The reader of an e-passport chip

`passport.reader` takes the keys of a document and gives a
`PassportReader` with its first command. `step` takes each answer of the
chip and gives the next command. The reader does these steps:

1. It selects the e-passport application.
2. It does Basic Access Control.
3. It gets the file EF.COM, which lists the data groups of the chip.
4. It gets data group 1, which has the machine readable zone.

The reader gets the first four bytes of a file to learn its size. Then it
gets the other bytes, 224 bytes at most in one read. When the reader is
done, `found` has a `Passport`: the `Com` of EF.COM and the `Mrz` of data
group 1. `Mrz.checked` tells whether each check digit of the zone is
correct.

`passport.parse_mrz` reads a zone of each of the three sizes: three lines
of 30 characters, two lines of 36, and two lines of 44.

The reader stops at the first failure, and `stage` has the cause. It keeps
no data of a document. At its end it has no session and no bytes of a file.

## What it does not have

- The intent filter with a `data` element that opens the app for a tag, and the intent of `onNewIntent`.
- A write that formats a tag and makes it read-only in one step.
- A message with more than one record, and a record of a type other than a text and a link.
- The raw commands of a tag that is not a card, such as the pages of a MIFARE Ultralight tag.
- An exchange with a card or a tag in a check on an emulator. An emulator has no tag and no reader. `emulator_check.py` checks the four tabs only.
- The hand-over records for Wi-Fi and Bluetooth, and the smart poster record.
- The public data of an EMV card.
- The data groups of an e-passport chip other than data group 1, such as the picture of the face.
- The check of the signature of an e-passport chip, which proves that its data is not changed.
- A document number of more than nine characters in a machine readable zone of three lines.
- PACE, which newer passports use in place of Basic Access Control. The app does not read a document that has PACE only.
- A read of the machine readable zone with the camera.
- A key on the card, so that only a known reader can add points.
- The checklist for real phones and real tags.

## Tests

`go test ./internal/testing/e2e/ -run TestAndroidNfc` builds each suite for
the host and runs it. One suite also runs alone:

```sh
fern -o ndef_test examples/android/nfc/ndef_test.fern
(cd examples/android/nfc && ../../../ndef_test)
```

Each suite has a test with random input and a fixed seed:

- `ndef_test.fern` writes 3,000 random messages and reads them. It also changes one byte of 20,000 messages, or cuts their end. The records that the reader accepts must come back from their bytes.
- `tlv_test.fern` does the same with 12,000 random trees of data objects.
- `apdu_test.fern` does the same with 20,000 random commands and 20,000 random byte sequences.
- `card_test.fern` gives the card 40,000 commands, of which one in four has a changed byte. Only an answer of no error after a selection changes the points.

`wallet_test.fern` runs the app on the simulator of `std/android/ui/sim`.
The reader of `card.fern` is the reader of the card tests. Its commands go
to the app as messages, and the responses of the app go back to it. The last
tests have two phones: the reader tab of one phone reads the card of the
other phone, and adds points to it. The tests of the write tab type a
text, and give the app the signals of a tag.

`reader_test.fern` checks the reader with a phone that is not real: the
reader mode, a tag and its message, a card, and each failure. The card of
`card.fern` answers the commands of the reader.

`writer_test.fern` checks the writer in the same way. It has the message
of a text and of a link, and each tag that the writer refuses. It has a
write, a write that formats a tag, a write that makes the tag read-only,
and each failure.

`std/android/nfc` has JNI methods, so a program for the host cannot import
it. `tag.fern` has the types of the app for that reason, and `tags.fern`
makes them from the values of the module. `tags_check.fern` checks
`tags.fern` in a shared library.

`document_test.fern` checks the passport tab in the same way. The chip of
`chip.fern` answers the commands of the phone. The test has the keys of
the three fields, a full read, and the fields of a different document. It
also has a chip that is not a passport, and each failure. `wallet_test.fern` does a full
read on the screen. With `NFC_UI_PNG` set to a directory, it writes the
screens of the passport tab there as PNG files.

`bac_test.fern` uses the worked example of ICAO Doc 9303 Part 11,
Appendix D. It compares the keys, the two proofs, and three protected
commands and answers with the bytes of the example. It does this for the
reader side and for the chip side. It also changes each bit of a protected
answer, and no changed answer gives data.

`passport_test.fern` reads the specimen zones of ICAO Doc 9303 in each of
the three sizes. The chip of `chip.fern` answers its commands. With
the numbers of the worked example, the commands of the reader are the bytes
of that example. The test also gives the reader each failure: a different
document, a chip with no application or no file, and a file that is not
correct. A chip that changes one bit of one protected answer gets no data
from the reader.
