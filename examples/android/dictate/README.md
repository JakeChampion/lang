# A keyboard with voice-to-text on the phone

This is the keyboard of issue #20956: an input method that writes what a
person says into the text field that has the focus. The recognition runs
on the phone, and no audio and no text leaves it.

The app is not complete. It has the keys, the microphone and the flow of
a dictation. Three recognizers can give the words. The speech model in
Fern does it when the phone has its files. If not, the speech
recognizer of the phone does it, when the phone has one that does all
its work on the phone (Android 12 and later). On each other phone a stub
takes its place.

The stub does not read the audio: it gives the words "this is the stub
recognizer", one at a time. The app has a permission for the microphone and
one for the contacts. It has no permission for the network, so it cannot
reach the network.

- `app.fern` has the two Java classes of `std/android/ime`: the service
  `Keys` that Android binds as the input method, and the view `Board` that
  shows the keys. Its activity shows how to turn the keyboard on.
- `keys.fern` has the place of each key. `board.fern` has the states of the
  keyboard: a key gives text, and the microphone key starts a dictation
  with two keys, CANCEL and STOP. `screen.fern` draws the keys, and
  `icons.fern` draws the icons. `theme.fern` has the colors.

The keys have four sets: small letters, capital letters for one letter
after the shift key, digits and marks, and more marks. The key "=\<" of
the digits shows the 26 other marks, and the key "123" shows the digits
again.

The strip above the keys has three buttons. The four squares at the left
show the menu, and a cross then closes it. The clipboard shows the texts
that the person copied. The microphone at the right starts a dictation.
The suggestions are between the buttons.

The keys Shift, Delete, Enter, "?123" and "abc" are lighter than the keys
for text. The arrow of the Shift key is filled when the next letter is a
capital.

The labels use the sans-serif
font of the phone, and a key shows the letter in the case that it types.
The Delete key types again while a finger stays on it. The Enter key
does the action of the editor, such as a search or a send. It makes a
new line when the editor has no action.

A dictation has three modules:

- `endpoint.fern` finds the end of the speech in the samples of the
  microphone.
- `recognizer.fern` has the results that a recognizer gives, and the stub.
- `transcript.fern` keeps the text of one dictation, and gives the edits
  for the editor. A partial result replaces the provisional text, a final
  result commits one time, and a cancel discards the provisional text.
  The text before the cursor decides the space and the capital letter of
  the first word.

A second recognizer can check each final result (`Checked` of
`board.fern`). The setting "Parakeet corrects the dictation" turns this
on. It is off at first. It needs Parakeet on the phone and a different
speech model in use:

1. The model in use types the words live.
2. At each pause and at the end, the app gives the sound of the final text
   to Parakeet. Its worker has a low priority, so the live text goes first.
3. The keyboard reads the text before the cursor. When that text still has
   the words of the dictation, the text of Parakeet takes their place.

A text of Parakeet with more than half of its words different changes
nothing. A correction also does not come when the person typed after the
words, moved the cursor or went to a different editor. The commands of a
dictation come from the model in use only. The two models are in memory at
the same time. For the 73 recordings of the benchmarks, the rule keeps all
the corrections: 44 wrong words, and 56 with Moonshine medium only.

After each change of the editor, the keyboard reads the text before the
cursor. When the text of the dictation is not there, the dictation ends
and writes no more words. An app does this when it sends the message and
makes the editor empty. A person does it with a touch at a different
place.

A dictation ends after 1.8 seconds of quiet that follow speech, so a pause
between two phrases is not the end. It ends with the line NO SPEECH after
8 seconds with no speech. A click and steady noise are not speech.

The recognizer of the phone opens the microphone itself, and it finds
the end of each phrase. After each phrase the app starts it again, until
the STOP key or until it hears no more speech. The detector of
`endpoint.fern` is for the stub, and for the recognizer in Fern.

The microphone is open only while the strip shows LISTENING, with a red
dot and a meter of the loudness. The samples go to the detector and then
leave memory. The page of the activity asks for the permission after a
tap, and not before.

These parts are not there yet:

- With the model in Fern, the decoder writes each text of a part from
  its first token. Only the encoder keeps its work between two texts.
- A part can end in the middle of a sentence. The model then gives the
  text of each part as a sentence of its own.
- No test runs the recognizer of the phone: the emulator has none.

The suggestions have these limits:

- After each key and each move of the cursor, the keyboard reads the 64
  characters before the cursor to find the word and the word before it. It
  does not read an editor for a password. An editor that does not tell its
  selection to Android gives the word after the next key.

Build the app and install it:

```sh
fern -apk dictate.apk examples/android/dictate/app.fern
adb install dictate.apk
adb shell ime enable dev.fern.dictate/.Keys
adb shell ime set dev.fern.dictate/.Keys
```

Run the tests on the computer:

```sh
for t in transcript board keys reader screen endpoint; do
  fern -o "$t" "examples/android/dictate/${t}_test.fern" && "./$t"
done
```

`emulator_check.py` drives the keyboard on an emulator, in the text field
of `examples/android/todo`. It then uses each function that changes a text
or moves the cursor in the text field of Android that
`tests/android/editor` shows. The Android workflow runs it.

## The speech model in Fern

`moonshine/` has the Moonshine streaming speech model in Fern. The
keyboard uses it when the phone has the files of the model.

- `std/ai/files` loads the tensors of the model. It reads the file one part at a time.
- `model.fern` has the encoder and the decoder. The encoder reads audio
  at 16000 samples for each second. The decoder gives one token at a
  time.
- `std/ai/tensor` has the kernels that the layers are made of.
- `vocabulary.fern` gives the text of the tokens.
- `listener.fern` keeps the model in a worker for one dictation. The
  worker reads the files one time and makes each text. It keeps the rows
  of the encoder for the current part.
- `engine.fern` copies the files of the model with a check of their
  checksums, and gives the text of a recording.

The model is `UsefulSensors/moonshine-streaming-tiny` on Hugging Face,
at the commit `f8e9dfd8c562c257c151a907b7b7f2fe8ff8511a`. Its licence
is MIT. The repository does not have the weights: the file is 176 MB.

| File | SHA-256 |
| --- | --- |
| `model.safetensors` | `0ab3443dabd95a4afb35f0a26155428c03b7c3c450fa6923ffdac4510ba3d040` |
| `tokenizer.json` | `28bbc54a47dfa33673affa26010f23ac452685b18c76e81451d9b3ea25a54d54` |

The reference is the implementation in the `transformers` library
(`models/moonshine_streaming`, Apache-2.0). `moonshine_test.fern`
compares the Fern model with it. `moonshine/testdata/make.py` made the
two files of that test with the reference: a small model with random
weights, and the values that the reference gives for it.

`moonshine_tool.fern` runs the model on a file of audio with one channel
and 16000 samples for each second. A file whose name ends with `.flac` is
FLAC with 16 bits for each sample. Each other file has 32-bit floats in
little-endian order. With `--tokens`, the tool also prints the token
numbers.

```
fern -o moonshine_tool moonshine_tool.fern
./moonshine_tool model.safetensors tokenizer.json speech.f32
```

The tool prints the text, then one line of measurements that starts with
`stats: `. `docs/AI-BENCHMARKS.md` has the meaning of each key and the
baseline.

### The model on the phone

The app has no permission for the network, so it cannot get the files
of the model. Put the two files in the directory of the app on shared
storage, and then open the app:

```
adb push model.safetensors /sdcard/Android/data/dev.fern.dictate/files/
adb push tokenizer.json /sdcard/Android/data/dev.fern.dictate/files/
```

A second way needs only the phone. When a file of the model is absent,
the line of the page about the model tells its size. A tap on that line
opens the browser at the file on Hugging Face, and the browser gets the
file. The app does not get it, because the app has no permission for the
network.

In the list of downloads or in a file manager, open the file
with Fern Dictate, or share it to Fern Dictate. The app reads the file,
and keeps it only when its checksum is the checksum of a file of the
model. Then the line gives the other file.

A third way puts the model in the APK. Build the APK with the two files as
assets, and the app writes them to its private directory when its page
opens:

```
fern -apk dictate.apk -apk-asset model.safetensors,tokenizer.json examples/android/dictate/app.fern
```

That APK is 176 MB larger.

## The suggestions

The strip above the keys shows at most three words. While the person
types a word, they are the most probable words that start with its
letters. The two words before the cursor help: after "happy", the letter
"b" gives "birthday" first.

The letters can also have one error, which the section "Correction of a
word" tells. Such a word must be much more probable than the others.

After a space, they are the words that often follow the last two words. A touch on a word puts it in the editor with a space
after it. A comma or a full stop then takes the place of that space.

The keyboard learns the words that the person types. A space, a mark,
the Enter key or a touch on a suggestion ends a word. A word that the
person typed becomes more probable, and more so after the word that came
before it. A word that is not in the list comes on the strip after the
person typed it two times.

When the person takes an other word of a swipe,
or takes a correction back, the keyboard counts the wrong word one time
less.

`predict/learned.fern` keeps a count for each word and for each two
words in a row, and no other text. It keeps at most 4,000 words and
12,000 pairs.

The counts are in the file `learned.txt` in the directory of the app
that Android does not back up. Other apps cannot read it. An editor for
a password teaches no word. A dictation teaches no word.

The button "Learned words" of the page of the settings shows the words
that the strip can suggest, ten at a time. `words.fern` has the places on
that page. "Remove" removes one word and its pairs. "Add a word" shows the
keyboard of the phone. The Done key of that keyboard puts the word in the
list with the capitals that the person typed.

The setting "Names of contacts in the suggestions" is off at first, and
the app then reads no contact. The first tap on the setting asks for the
permission to read the contacts. If the person does not give the
permission, the setting goes off again. The menu of the keyboard cannot
ask, so it shows `ALLOW THE CONTACTS IN THE APP`.

With the setting on, the strip suggests each word of a name after its
first letter. A name keeps its accents: "zo" gives "Zoë". A name of a
contact is also a word for swipe typing, and the keyboard does not correct
it. The keyboard reads the names at most one time an hour and keeps them
in memory only. It reads no phone number and no other part of a contact.

The page of the app has a button with the number of learned words. A tap
on that button opens a dialog with the question and two buttons. The FORGET button
removes the file. The CANCEL button, the Back key and a tap at an other
place close the dialog and leave the words.

The page of the app also lists what the keyboard can do, one line for
each function, below the steps that turn the keyboard on. The page draws
each line with the font of the system, in the color of the text.

A finger that stays 700 ms on a suggestion removes that learned word
and its pairs. The strip then shows `FORGOT` and the word until the next
key. A word of the lexicon stays. A suggestion is typed when the finger
goes up before that time.

## The words for marks

In a dictation, a word for a mark gives the mark. `spoken.fern` has the
words: comma, full stop, question mark, exclamation mark, colon,
semicolon, new line and new paragraph. The mark goes after the word
before it with no space. The word after the end of a sentence or after a
new line starts with a capital. The setting "Marks and commands in a
dictation" turns the words off, for a person who dictates them as text.

The recognizer can end a result between the two words for a mark. The
mark then takes the place of the first word, which is in the editor.
The recognizer also puts a mark at the end of each result. A mark at the
start of the next result takes its place.

## The commands in a dictation

A result of the recognizer that is a command changes the text, and the
words of the command do not stay. "Delete that" and "scratch that" remove
the result before the command. "Delete the last word" and "delete the
last sentence" remove a word or a sentence. "Stop listening" and "stop
dictation" stop the dictation. The same words in a longer result are
text. The setting for the marks turns the commands off also.

## The settings

The button Settings on the page of the app shows the settings. A tap on a
line changes its setting, and the button Back or the Back key closes the
page. `settings.fern` has the settings, and the file `settings.txt` in
the directory of the app that is not in a backup keeps them. The
keyboard reads the file each time its keys show.

The menu of the keyboard has a key for each setting, with its value. A
touch on it changes the setting at once.

- Vibration of a key: on or off.
- Correction of a word at a space: on or off.
- Capital at the start of a sentence: on or off.
- Full stop at two spaces: on or off.
- Swipe typing: on or off.
- Marks and commands in a dictation: on or off.
- Row of digits: on or off. With the row, the view of the keys has the
  height of one more row.
- Height of the keys: 224 dp, 260 dp or 300 dp. `ime.resize` gives the
  view its new height. On a screen on its side, the keys take at most 45%
  of the height of the screen. The editor keeps the larger part.
- Two halves on a wide screen: on or off.
- Sound of a key: on or off. It is off at first, and a dictation plays no
  sound, so that the microphone does not hear it.
- Names of contacts in the suggestions: on or off. It is off at first.
- Parakeet corrects the dictation: on or off. It is off at first.
- Time of a long touch: 250 ms, 350 ms or 500 ms.
- Keys for one hand: off, right or left.
- Theme of the keyboard: dark, light, or the theme of the phone. The pages
  of the app stay dark, because Android draws white icons on them.
- Second language: none or German.

The button "Speech models" of the page shows the page of the speech
models.

## The second language

With a second language in the settings, a key with a globe is next to the
Space key. It changes the language of the keys, and the Space key shows the
name of that language. The keyboard starts with the last language that it
had.

`language.fern` has what the keyboard knows of each language: the letters of
each row, the vowels, the letters that a person can type without their accent,
and the names of its files. The keys, the suggestions, the corrections and the
swipes read it. Each language has its own list of words, and its own file of
learned words. The button of the app page forgets the learned words of each
language.

German has the keys ä, ö and ü. A correction puts an accent back, so "fur"
becomes "für" and "gross" becomes "groß". A word that is only a noun gets its
capital, so "haus" becomes "Haus". The list tells which words are nouns:
at least 90% of the uses of the word in the sentences have a capital.

The network for swipes knows the keys of an English keyboard. The app moves
the path to the same places on those keys. A path can go to the key of a
letter with an accent, or to the plain letter.

One of each 50 sentences of Tatoeba was not in the list for this measurement,
which has 5,593 words of those sentences:

| Measurement of the German list | Result |
| --- | --- |
| The word is in the list | 97.8% |
| A correct word that the keyboard changes | 6 words |
| A noun with a small letter gets its capital | 81% |
| A word without its accents gets them back | 56% |

The last number is low because a word such as "schon" is also a word.

The languages have these limits:

- The speech model knows English only. The microphone types English with each
  language of the keys.
- No swipe of a real finger on the keys of German was in a test. The tests
  make the paths.
- The search for an emoji knows English names only.

## Two halves, and one hand

`keys.shape` tells where the keys are in the view. A view of 600 dp or
more is wide, such as the inner screen of a phone that folds. On a wide
view, the keys for text are in two halves at the two sides. Each half has
a Space key. The keys for emoji, the clipboard and the menu keep the full
width.

The keys for one hand take 82% of the view, and 400 dp at most. The empty
side has two buttons: the arrows give the full width again, and the arrow
head moves the keys to the other side.

A swipe can cross the space between the halves. `flat` gives each point of
the path its place on keys of the full width, so the network reads the
same path for each shape.

## The speech models

The keyboard can use one of three Moonshine streaming models, or Parakeet.
A larger Moonshine model makes fewer errors and needs more time for each
text.

| Model | Repository on Hugging Face | Commit | Weights | SHA-256 of the weights |
| --- | --- | --- | --- | --- |
| Tiny | `UsefulSensors/moonshine-streaming-tiny` | `f8e9dfd8c562c257c151a907b7b7f2fe8ff8511a` | 176 MB | `0ab3443dabd95a4afb35f0a26155428c03b7c3c450fa6923ffdac4510ba3d040` |
| Small | `moonshine-ai/moonshine-streaming-small` | `2c036506f23a09c18df5a50057599ba6d9280999` | 561 MB | `003635df57b9a47771fd94a6290ab517d7487d0026c165ca9f2ac90411802646` |
| Medium | `moonshine-ai/moonshine-streaming-medium` | `57b843633a8c183cadf6699ffa761377a933a866` | 1064 MB | `1b431906c919f373c671ffe8516a0125a4e3ffca4a69255c7fd05782abf6a103` |

The licence of each Moonshine model is MIT. The three models have the same
`tokenizer.json`. `engine.offers` has the models, and `model.fern` has a
configuration for each one. In the small and the medium models, the
encoder is not the size of the decoder. A tensor of the model changes
the rows of the encoder to the size of the decoder.

### Parakeet

`parakeet/` has Parakeet TDT 0.6B v3 of NVIDIA in Fern. NVIDIA gives the
model with the licence CC BY 4.0, so a person who gives it to others must
name NVIDIA. The card of the model names it. The keyboard uses these files
of `nvidia/parakeet-tdt-0.6b-v3` at the commit
`541d1f99c6b0c3cd0b11a95167540bb8edefd82b`:

| File | Size | SHA-256 |
| --- | --- | --- |
| `parakeet-tdt-0.6b-v3.q8_0.gguf` | 714 MB | `e3880d0aaaaf2c308ea2c35016b2b895c423eb3fda924c1b463d1c19b7f4d32e` |
| `tokenizer.json` | 1.2 MB | `bd321b096832a3f270bd3b2a88823957920f1a5c5ada71114a26ea729d0cbe91` |

Its matrices have 8 bits for each value. The model reads 25 languages of
Europe, and it has no setting for the language.

`parakeet/sound.fern` makes one row of 128 bands for each hundredth of a
second. `parakeet/model.fern` has the encoder of 24 layers and the decoder.
For each row, the decoder gives a token and the number of rows to go on.

Each row of the encoder depends on all the sound, before it and after it.
Thus the model reads all the sound of the part again for each text while a
person speaks. A Moonshine model reads only the new sound. The kernels of
the matrix products divide the work between the cores.

`parakeet_test.fern` compares the Fern model with the reference
implementation of `transformers`. `parakeet/testdata/make.py` made its
small model with random weights.

The page of the speech models has a card for each model. `models.fern`
has the taps and the lines of the page. A card shows the size, the licence,
the language and the version of the model. The version is the start of the
commit.

`docs/AI-BENCHMARKS.md` has the errors of each model and the times on the
phone.

- "Get" opens the browser at the file of the model that is absent. The
  next file that the app gets is a file of that model.
- "Remove" removes the files of the model, after a dialog.
- A tap on the card of a model that is on the phone makes the keyboard
  use it. The file of the settings keeps the choice.
- "Test" gives the model a recording of 11 seconds of speech two times.
  The card then shows the time of the load and the time of the second
  text.

Hugging Face gives `tokenizer.json` as a page of text, so a browser shows
it and does not download it. The assets `moonshine-words.json` and
`parakeet-words.json` of the APK are the two tokenizers. A tap on "Get"
puts the tokenizer of the model in its directory, and the browser gets the
weights only. Add the two files to the files of `-apk-asset`.

When the weights of a model are there, the app copies the tokenizer from
a model that has it. An APK that has the tiny model as assets writes its
files again when the page opens.

On a processor with 16-bit floats, the app makes a copy of the weights with matrices of 16-bit floats, `model.half.safetensors`. It makes the copy when it gets the weights, or at the first use of the model. The copy uses about half the space of the weights, and "Remove" also removes it. The kernel for 16-bit floats makes 3 times the products in the same time. With the copy, each of the three models gives the tokens of its weights for the recording of the test. When the phone has no space for the copy, the app uses the weights.

The listener maps the file of the weights, so it reads a matrix only when the model uses it. A test first reads the file.

The line of a test gives the time of the load and the times of the parts of a text.
The encoder has two times: its embedder and its layers.
The decoder has two times: its set-up and its tokens.
The last time is the full time of the text.

A test then plays the same speech to the model at the speed of speech, as a dictation does, so this part needs 11 seconds. The other two lines of a test are about this part.

- `Longest wait` is the longest wait from a sound of the speech to a text that has it. The quiet time before the speech does not count. After it come the place in the speech, the four parts of that text and its full time.
- `End` is the wait from the end of the speech to the last text. The four parts of the last text are after it.

The line below the models then gives the speeds of the phone. The first is the time to start one worker. The second is the speed of `linear` on one core for a matrix in memory. The third is the speed for a matrix in a file on one core. The last three are the speeds of 4, 6 and 8 workers that take pieces of work as the workers of the encoder do.

The first text of a test has the load of the model. The second text is of the same speech less its first sample, so the listener does all the work again. The listener of a
dictation stays for the next dictation, with its model in memory. It ends
when the keyboard hides.

The asset
`speech.pcm` of the APK is the recording: 16-bit samples at 16000 samples
for each second, low byte first. Add it to the files of `-apk-asset`. An
APK that does not have it cannot do the test.

`moonshine_tool` read the same 11 seconds on an x86-64 server with 4
cores. The tiny model needed 0.7 seconds, the small model 2.3 seconds and
the medium model 4.3 seconds. The tokens of the small and the medium
models are the tokens of the reference.

The encoder divides the rows of each layer into pieces of 32 rows for 6
workers at most. New audio of a dictation has few rows, so its pieces
have 8 rows or more and each worker gets one. A worker gets its next
piece when it ends one, so a fast core makes more pieces.

The listener keeps the workers from the
load of the model to its stop, because a phone needs 35 milliseconds to
start one worker. A row
reads 15 rows before it and 3 rows after it at most, so a piece has
those rows only. The rows do not change with the number of workers.
The same workers make the steps of the convolutions of the embedder.

The same workers make the rows that the decoder reads of the encoder. For each token it reads each of its weights one time, so the
speed of the memory limits it. It uses one core for each token. The
tokens do not change with the number of workers.

While the person speaks, `engine.live` tells when a new text is due. The
new sound must be a quarter longer than the time of the last text, from
0.3 seconds to one second. Thus a fast phone shows each word sooner, and
its processor gets some rest. At a pause, the last words are due at
once, and then no text comes until the person speaks again.

The first text waits for 0.6 seconds of speech, or for a pause, because the
model guesses words for less. The quiet time before the speech does not
count. In 41 recordings, the medium model read only the start of the speech.
The table has the words that the text of 3 seconds does not have:

| Speech | Wrong words for each text | Texts with a correct first word |
| --- | --- | --- |
| 0.5 s | 1.1 | 34 |
| 0.6 s | 0.9 | 35 |
| 0.7 s | 0.9 | 38 |
| 1.0 s | 0.8 | 39 |

A simulation read 35 phrases with the tiny model and 8 with the medium
model. Its phone needed 0.45 seconds for each text. With a new text
each second, the mean wait of a sound was 0.97 seconds. It is 0.78 seconds
now. The final texts are the same.

Each text has more audio
than the text before it. Two parts of the decoder use that. The encoder
keeps what the decoder reads of the rows that do not change, so the
set-up reads only the new rows.

The tokens of the text before are a
guess for the new text. The decoder reads the guess in one pass, in
which each weight goes through the memory one time for all the tokens.
It keeps the tokens to the first one that is different, and it makes
the tokens after that one at a time. The text is the same as the text
with no guess.

For some sounds, the model writes the same words again and again. The test
has 11 seconds of speech. The medium model gave 16 tokens for its first 8.2
seconds, and 82 tokens for its first 8.3 seconds. Such a text is slow, and
the guess for the next text is then long. So the decoder stops when two
things are true:

- The last 8 tokens are also earlier in the text.
- The text has more new tokens than a person can say in the new sound.

The text then ends before the repeated words.

An attention reads each key one time for the scores of all its heads.
The decoder keeps the values of the encoder with the keys of each column
one after the other. Each value of its attention to the encoder is then
one sum of products through the keys.

## The keys that change the text

The menu has three keys for the text: undo, redo and select all. The
page of the clipboard has six keys below its texts: all, copy, cut,
paste, undo and redo. Each key gives the editor one command of its menu
with `ime.edit`. Some editors do not have undo and redo, and they ignore
those keys.

A finger that moves to the left from the Delete key removes one word for
each width of a key. The keyboard removes the word with the marks and
the spaces after it.

## The result of an expression

When the text before the cursor ends with an expression and "=", the
strip shows the result. A touch on the result types it after the "=".
`maths.fern` reads the numbers, the parentheses and the operations "+",
"-", "*", "×", "/" and "÷", with the usual order. The result has 6
digits after the point at most. A division by zero gives no result.

## Emoji

The key with a face shows the keys for emoji: three rows of 8 emoji. The row
below them has the key for letters, 9 tabs and the Delete key. The first
tab has the emoji that the person used, the last one first. Each other
tab has a group of Unicode, on pages of 24 emoji. The groups are faces,
people, animals and nature, food, travel, activities and things, symbols,
and flags. A line below the tab tells which page of the group shows.

A finger that moves to the left or to the right on the emoji turns the
page. A touch on the tab of the group that shows gives its next page.

A long touch of a hand or of a person shows the emoji and its five skin
tones. The finger moves to one of them, and the keyboard types it when
the finger goes up. The tab for the emoji that the person used keeps the
skin tone.
Two people have no skin tones here, because the font of an older phone
does not have them.

With the keys for emoji, the strip shows the line "search emoji". A
touch on that line shows the keys for letters. The letters then go to the
words of the search, and no text goes to the editor. The strip shows the
words, and then 6 emoji at most whose names have each word.

A word can be the start of a word of a name: "thu u" finds the thumbs
up. A touch on an
emoji of the strip types it. The Enter key and the key with a face show the keys
for emoji again.

`emoji_list.fern` has the 1923 emoji of Unicode 18 with their names and
other words for a search, in English. The script `make_emoji.py` writes
it from the data of the package `emojibase-data`, which is under the MIT
license. An older phone does not have the newest emoji. The keyboard
looks for one emoji of each version of Unicode in the font of the system,
and it shows only the versions that the font has.

The file `emoji.txt` in the directory of the app that is not
in a backup keeps the emoji that the person used.

The keyboard draws an emoji with the font of the system for emoji. It
reads that font, which is large, when the keys for emoji show for the
first time. An emoji can be a sequence of characters, such as a flag, a
skin tone or a family. The table `GSUB` of the font joins the characters
of a sequence to one glyph. `std/truetype` draws the glyphs of the `COLR` table, and the
PNG bitmaps of the `CBDT` table and of the `sbix` table. A font that has
its emoji in some other form does not draw, and each key then shows an
empty box.

The top of the page of the app tells the name of the file of
the font, and how it holds its emoji: "COLR", "CBDT" or "SBIX". Then it
tells whether one emoji draws.

The Delete key sends the editor the key event of a Delete key, with
`ime.key`. The editor then removes a whole emoji. `ime.delete` counts
UTF-16 code units, and it can cut an emoji in two.

## Texts of the clipboard

The keyboard keeps the last 6 texts that the clipboard held. When the
keys show for an editor, the keyboard looks at the description of the
clip. If the clip is new, the keyboard reads its text one time, and the
strip offers that text until the next key. A touch on it puts the text
in the editor.

The clipboard on the strip shows the texts,
each one on a key with the start of the text. A touch on a key puts the
text in the editor. The key "clear" removes each text that the person does
not keep.

A long touch on a text keeps it, and the text then has a pin. A second
long touch releases it. The kept texts are the first ones, and 4 texts at
most can stay. `pins.fern` reads and writes their file, `kept.txt`, in the
directory of the app that is not in a backup.

The keyboard is careful with these texts:

- It does not read a clip that has the mark of a secret, as a password
  manager gives it.
- It writes only the texts that the person keeps to a file. The other
  texts are in memory only.
- It forgets each of the other texts one hour after the last new clip.
- It does not keep a text of more than 4000 bytes.

Android can show a message when the keyboard reads a clip that came
from a different app. The keyboard sees only a clip that is on the
clipboard when the keys show for an editor.

## A long touch, the locked capitals and the cursor

A finger on a letter or a mark shows it in a cell above the key. An
editor for a password shows no such cell. Each key gives the short
vibration of a key when a finger goes down on it. The phone gives none
when the person has the vibration of touches off.

After 350 ms on a letter, the key offers its alternates in a row of
cells. A key of the first row offers its digit first, and the key shows
that digit in its corner. The letters a, c, e, i, n, o, s, u and y offer
their forms with an accent. The finger moves to a cell to select it, and
the cell is typed when the finger goes up. A swipe that starts before
that time offers no alternates.

A mark offers other marks in the same way, and shows the first one in
its corner. The full stop offers the marks of a sentence. The marks
`- + / ( ) * $ " ' ? !` and the digit 5 offer marks that have no key,
such as `_ = % [ ] { } < > \ |` and the signs of currencies.

A letter with an accent is one character of the word. The Delete key
removes it whole. The correction does not change a word with an accent that
the language does not have.

The first Shift key is for one letter. A second Shift key locks the
capitals, and the Shift key then has a red line. A third one releases
them.

A finger that moves along the Space key moves the cursor. Each 0.6 of
the width of a key moves it one character. A finger that goes up or down
from the Space key moves the cursor one line for each width of a key. The
first step selects the direction for that touch. The keyboard then reads
the word at the new place. A touch of the Space key with no such move types
a space when the finger goes up.

These keys have limits:

- The row of alternates has letters of West European languages only.
- The cursor moves with the key events for the four directions. An
  editor that ignores those events does not move its cursor.
- No test runs a long touch or a move of a real finger. The tests give
  the functions of `keys.fern` and `board.fern` the places and the keys.

## A screen reader

A screen reader, such as TalkBack, finds each key, each suggestion and each
cell of a long touch, with its name and its place. It says the key under the
finger. The settings of TalkBack tell when the key types: when the finger
goes up, or at a double tap. On Android 9, each key needs a double tap.

- A long click of the screen reader on a letter opens the cells of a long
  touch, and the next click types one of them.
- A long click on a learned word forgets it. A long click on a text of the
  clipboard keeps it, or releases it.
- While a dictation runs, the line of its state is an item too.
- A second click on the tab of a group of emoji shows the next page of the
  group.

`reader.fern` gives the names and the actions, and `std/android/ime/access`
gives them to Android. `reader_test.fern` checks them, and it checks the
contrast of the colors of the two themes: 4.5 for a text and 3 for a mark,
as WCAG 2.2 asks.

## Capitals and the full stop

Some editors tell the keyboard that they want a capital at the start of
each sentence. In such an editor, the keys show capitals at the start of
the text and on a new line. They also show capitals after a full stop,
a "!" or a "?". The
Shift key there makes the next letter small. Other editors, such as one
for an address of a website, get small letters.

A second space directly after a word puts a full stop in the place of
the first space. A third space is a space. An editor for a password
gets none of this.

The person can move the cursor from the space after one word to the space
after a different word. The next space can then become a full stop.

## Correction of a word

When the keyboard is sure that a word has an error, the strip shows the
correction first, with a red line under it. A space, or a mark that ends
the word, then puts the correction in the place of the word. The Delete
key directly after that puts the word of the person back. The keyboard
does not correct that word again while the person types it.

The keyboard corrects a word only when all of these are true:

- The word is not in the list and not in the name of a contact, and the
  person did not type it before.
- The word has no capital letter after its first letter.
- A word of the list is one error away, and it is probable after the two
  words before it.
- No other word one error away is almost as probable.

One error is one of these:

- An apostrophe that is not there.
- Two letters in the other order.
- A letter two times, or a letter too many.
- A letter that is not there.
- A letter without its accent.
- The letter of a key next to the correct key, or an other vowel.

The first letter can only be the letter of a key next to the correct one,
or change places with the second letter. A lone "i" becomes "I". An editor
for a password gets no correction.

The measurement uses sentences that people typed on their phones: the
Enron Mobile Email Dataset and the SMS Spam Collection, without the spam.
Half of each was only for the last measurement, which the table shows. A
program made the errors: each touch has a normal spread of 0.27 key widths
around the middle of its key. The columns with "before" are from the
commit `345a75f2`.

| Measurement | Emails before | Emails now | SMS before | SMS now |
| --- | --- | --- | --- | --- |
| Touches that the strip saves | 41.1% | 49.1% | 35.9% | 42.2% |
| The next word is on the strip | 20.8% | 26.9% | 15.0% | 19.4% |
| The word is there after one letter | 40.9% | 57.3% | 35.4% | 49.0% |
| Words with errors that become correct | 34.6% | 53.0% | 33.1% | 48.3% |
| Words with errors that become an other word | 3.5% | 0.9% | 5.2% | 2.7% |
| Correct words that change | 0.15% | 0.09% | 2.3% | 2.3% |

## Swipe typing

A finger that goes down on a letter key and moves across the keys types
a word. The finger goes from the first letter of the word across each
letter to the last one, and then it lifts. A red trail shows the path.
The keyboard types the best word with a space after it. The strip shows
the other words that the path can mean. A touch on one of them puts it
in the place of the word.

A small neural network reads the path of the finger. It learned how
fingers move from one million swipes that volunteers made
in 12,307 sessions.
`predict/finger.fern` divides the path into 32 parts, and the network gives
how probable each letter is for each part. Thus a finger that cuts a
corner, or that goes past a key, still gives its letter.

`predict/swipe.fern` finds the words. It takes the words of the list and
each word that the person typed, also a word that the person typed one
time. It keeps each word whose first and last letters are at most two key
widths from the ends of the path. The cost of a word has two parts. The first is how well its letters fit
the parts of the path. The second is how probable the word is after the
two words before it.

The network is the file `predict/swipe.safetensors`. `predict/train.py`
makes it from the swipes of swipe.futo.org, which FUTO collected and gives
with the MIT licence (Copyright (c) 2025 FUTO).

A letter key types its letter when the finger lifts, not when it goes
down. The keyboard does not know before then that the touch is not a
swipe. A second finger that goes down ends the touch of the
first one, so two thumbs can type fast.

The measurement uses swipes of `dev.jsonl` and `test.jsonl`, whose sessions
are not in the training: at most 25 of each session. The files do not tell
if one person made two sessions. The words are in the
list that the app had before. The commit `345a75f2` compared the path with
the middle of the keys.

| Measurement | Commit `345a75f2` | Now |
| --- | --- | --- |
| `test.jsonl`, 4,520 swipes: the first word is right | 85.5% | 93.8% |
| `test.jsonl`: one of the first four words is right | 94.2% | 97.7% |
| `dev.jsonl`, 4,235 swipes: the first word is right | 86.7% | 94.1% |
| `dev.jsonl`: one of the first four words is right | 93.8% | 98.2% |

Swipe typing has these limits:

- It knows only the words of the list and the words that the person
  typed.
- Two words with the same path, such as "to" and "too", give the word
  that is more probable after the two words before the cursor.

## The list of words

`predict/lexicon.fern` reads the list and how probable each word is after
one word and after two words. The app has no access to the network. The
list is the file `lexicon.bin`, which is not in the repository.
`predict/make.py` makes it from three sources:

- The English sentences of Tatoeba, with the licence CC BY 2.0 FR.
- The posts of Webis-TLDR-17, which people wrote to each other, with the
  licence CC BY 4.0 (M. Völske, M. Potthast, S. Syed and B. Stein). The
  script reads the first 700 MB of the file.
- The counts of words in the subtitles of films, from FrequencyWords of
  Hermit Dave, with the licence CC BY-SA 4.0. They only help to find which
  words of the posts are words.

```
curl -LO https://downloads.tatoeba.org/exports/per_language/eng/eng_sentences.tsv.bz2
curl -L -r 0-700000000 -o posts.zip https://huggingface.co/datasets/webis/tldr-17/resolve/main/data/corpus-webis-tldr-17.zip
curl -LO https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/en/en_full.txt
python3 examples/android/dictate/predict/make.py lexicon.bin eng_sentences.tsv.bz2 posts.zip en_full.txt
```

The file then has the licence CC BY-SA 4.0. A person who gives the APK
to others must name the three sources and keep that licence for the file.

The file has 44,582 words, 864,033 pairs and 1,187,742 triples, in 8.9 MB.
It has only counts of words, and no sentence. The keyboard knows vulgar
words but does not offer them after a word.

The list of German is the file `lexicon-de.bin`. It has 60,000 words, 485,708
pairs and 726,371 triples, in 7.2 MB. Its sources are the German sentences of
Tatoeba and the German counts of FrequencyWords, with the same licences:

```
curl -LO https://downloads.tatoeba.org/exports/per_language/deu/deu_sentences.tsv.bz2
curl -LO https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/de/de_full.txt
python3 examples/android/dictate/predict/make.py lexicon-de.bin --language de deu_sentences.tsv.bz2 de_full.txt
```

Put `lexicon.bin`, `lexicon-de.bin` and `predict/swipe.safetensors` in the files of
`-apk-asset`. The keyboard reads them from the APK when it starts, with or
without the page of the app. With no `swipe.safetensors`, a swipe types no
word.
With no such file, the strip shows no words.

The page of the app shows COPYING THE SPEECH MODEL. The app copies each
file to its private directory only when the checksum of the file is
correct. Then the page shows THE SPEECH MODEL IS READY, and you can
delete the two files from shared storage.

With the model, the keyboard records the speech in memory. A second
process starts with the dictation and reads the files of the model one
time. While the person speaks, that process makes the text of the current
part of the speech, and the keyboard shows it. The next text starts when
the process has no text at work and there is one more second of speech.

A part ends at a pause of 0.7 seconds, when the part is at least 4
seconds long, and always at 25 seconds. The keyboard commits the text of
a part, and that text does not change after that. Thus the time for a
text does not grow with the speech, and the speech has no limit of
length. Quiet time at the end of a part does not go to the model. A part with
less than 0.3 seconds of speech gets no text.

The dictation ends at the STOP key or at a pause of 1.8 seconds. The
process makes the text of the last part, and the keyboard commits it.
Then the process ends, and the memory of the model goes back to the
system. A cancel ends the process at once. The recording does not go to
a file.

The keyboard starts no dictation in an editor for a password. A
dictation ends when the keys show for a different editor.

No test runs this path on a phone or on the emulator.

On one x86-64 computer, 10.4 seconds of speech took 1.3 seconds in the
encoder and 0.6 seconds in the decoder (`docs/AI-BENCHMARKS.md`).

Before the commit `ebdc93cb`, each text started a process that read the
files of the model. The same computer is a virtual machine with 4 cores
of an Intel Xeon at 2.30 GHz. Five runs at that commit gave these times:

| Step | Time |
| --- | --- |
| The read of the weights and the tokenizer, files in the page cache | 91 to 94 ms |
| The same read, files not in the page cache | 4.8 s |
| The text of 4 seconds of sound | 423 to 496 ms |

The read was 18% of the time of a text of 4 seconds when the files were
in the cache. A dictation now pays it one time. No phone made this
measurement.

The encoder keeps its rows between the texts of one part. Its layers read
12 rows after a row at most, so the older rows do not change when more
sound arrives. A new text makes only the rows of the new sound and the
last 12 rows before it. The rows are exactly the rows of an encoder that
reads the full sound one time.

The measurement is on the same computer, with the real model. A part of
20 seconds grows by one second for each text. Three runs gave these
encoder times:

| The last text of the part | Encoder time |
| --- | --- |
| The encoder reads the 20 seconds again | 2.28 to 2.39 s |
| The encoder keeps its rows | 134 to 175 ms |
`scripts/ai-checkpoints check` compares the tokens of a recording with the
tokens of the reference, with the real weights (`docs/AI-RUNTIME.md`). The model reads the full audio at one time. It
does not give text while the person speaks.
