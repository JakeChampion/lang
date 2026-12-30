# A language model on the phone

This app asks a language model that runs on the phone. A person types a
question and taps Ask. The page shows the thoughts of the model and then
the answer, while the model writes them. The Stop button ends an answer.
The next question continues the conversation: the model reads the earlier
turns again.

The model can call eleven functions, and the page shows a line for each
call:

- A search of the web, for news, prices, or a different recent fact.
- The weather of a city.
- A calculator.
- A conversion of units.
- The clock.
- The memory of a fact about the person.
- A timer and an alarm, with the clock app of the phone.
- A place on the map app.
- A telephone number in the phone app, and a text message in the
  messages app. The person starts the call or sends the message there.
- The events of the calendar, and a new event in the calendar app. The
  person saves the event there.

The model can also search the files of one folder that the person chose.

The model runs on the phone, so the conversation stays there. The app
reaches the network for five things only, and no other text goes to a
service:

- The download of the files of a model, when a person taps the button
  for it.
- A search of the model: the query goes to the search service.
- A link in a question: the app gets the page of the link.
- The weather: the name of the city goes to the weather service.
- The summary of the day, when a person starts it: the app gets the
  weather and a page of Wikipedia with the news of the day.

The microphone button uses a recognition service or a speech model that
does all its work on the phone. The audio does not go to a server.

A new conversation starts from three places outside the app:

- A long press on the icon shows the shortcuts "New question" and "Speak
  a question".
- The tile of the Quick Settings panel opens a new question.
- The widget of the home screen has a field and a microphone.

"New question", the tile and the field of the widget show the keyboard on
an empty field. "Speak a question" and the microphone of the widget start
to listen. An answer that the model writes ends, and the app keeps that
conversation.

The program has these files:

- `page.fern` is the program, with no Android code: the `Page`, the
  `Msg`, the `view`, the `update` and the `effects`.
- `app.fern` is the NativeActivity. `std/android/ui/app` runs the program
  on the phone.
- `library.fern` has the models of the app: the files of each model, its
  directory on the phone, and the model that the person selected.
- `talk.fern` has the conversation: the prompt of each question, and the
  step after each text of the model.

The conversation uses these modules:

- `tools.fern` has the functions that the model calls: the description of
  each one for the prompt, and the work of a call.
- `news.fern` has the news of the day, from Wikipedia.
- `websearch.fern` has the search: the request, and the text of the
  results.
- `weather.fern` has the weather: the two requests, and the text for the
  model.
- `calc.fern` is the calculator.
- `actions.fern` has the tasks that a different app of the phone does: a
  timer, an alarm, a map, a call, a message and a new event.
- `agenda.fern` has the calendar: the days that a word names, and the text
  of the events for the model.
- `document.fern` gives the start of the text of a shared file.
- `markdown.fern` reads the Markdown of an answer: its blocks, and the
  spans of each line.
- `store.fern` keeps the conversations as files.

`archive.fern` has the files of a folder: the index, the texts, and the
search for the model.

Two files run the program without a phone:

- `page_test.fern` runs the program on the host with `std/android/ui/sim`.
- `talk_tool.fern` runs the same conversation in a terminal, with the files
  of a model on the computer.

The model is in a worker process of `std/ai/session`. The worker reads
the files one time, and the process of the page does not hold the
weights. The page looks at the worker 30 times each second while it has
work.

Build and run it on a phone or an emulator:

```sh
fern -apk ask.apk -apk-run examples/android/ask/app.fern
```

## The model

The app has three models, each with the Apache-2.0 licence. The first two
have weights of 8 bits, and Qwen3-4B has weights of 4 bits. The page with no model shows them, and a tap selects one.

| Model | Download | Memory of the phone | Use |
| --- | --- | --- | --- |
| Qwen3-0.6B | 0.7 GB | Each phone | It writes fast. |
| Qwen3-1.7B | 1.8 GB | 8 GB or more | It knows more, and it writes at one third of the speed. |
| Qwen3-4B | 2.4 GB | 12 GB or more | It knows the most, and it writes at half the speed of Qwen3-1.7B. |

A phone with 12 GB of memory or more starts with Qwen3-1.7B selected. A
phone with less memory than a model needs does not show that model. The
file of Qwen3-4B comes from `unsloth/Qwen3-4B-GGUF`, because the
repository of Qwen has no file with weights of 4 bits of this type.

The repository and the APK do not have the files of a model. `library.fern`
has the size and the SHA-256 checksum of each file at the revisions that
`examples/ai/checkpoints/manifest.tsv` pins. The four files are
`config.json`, `generation_config.json`, `tokenizer.json` and `model.gguf`.

The phone can keep more than one model. The settings show each model with
its state and its buttons:

- "Use" loads a model that is on the phone. The app needs no download, and
  the conversation stays. The app loads the same model at its next start.
- "Download" gets a model that is not on the phone. The model in use can
  answer during the download and the copy. The app continues with the
  download after a new start of the app.
- "Delete" deletes the files of one model after a second tap. After the
  model in use goes, the app loads a different model of the phone. With no
  other model, the page shows the list of the models again.

Each model has its own directory. An earlier build kept one model in a
directory with no name of a model. The app moves that model to its own
directory with no copy and no download.

There are three ways to give the files to the app.

The first way is one of the two buttons on the page with no model. The
DownloadManager of Android downloads the four files from Hugging Face at
the pinned revision. It shows the progress in a notification, and it
continues after a lost connection.

Before a download, the app reads the free storage of the phone. The
phone holds the download and its copy at the same time, so the model
needs its size two times, and 0.2 GB more. A phone with less free storage
gets a note with the two figures, and no download starts.

- "Download on Wi-Fi" downloads only while the phone
  has Wi-Fi. Without Wi-Fi, the download waits.
- "Download on any network" also uses a mobile connection.
- "Stop the download" deletes the files that came. After that, the
  person can start a different download.

The page shows the part that came as a percentage. After the first
seconds, it also shows an estimate of the time that remains. When the
copy to the private directory is correct, the app deletes the downloads
from shared storage. It also deletes the downloads after a download that
failed.

The second way needs `adb`. `scripts/ai-checkpoints fetch DIR` downloads
the files on a computer.

Start the app one time, so that it makes its
directory on shared storage. Then put the files there and start the app
again:

```sh
adb push DIR/qwen3-q8/. /sdcard/Android/data/dev.fern.ask/files/
```

The directory `DIR/qwen3-1.7b-q8` has the files of Qwen3-1.7B.

The third way needs only the phone and a browser. Download the four files
with the browser. In the list of downloads or in a file manager, open each file
with Fern Ask, or share it with Fern Ask. 
The app knows each file by its checksum, so the name of the file is not important.

The app copies each file to its private directory only when the checksum
is correct. A file with a different checksum does not go there, and the
page tells the cause. After the copy, you can delete the files that you
put on shared storage. The app deletes only the files that it downloaded.

## The states of the page

The line below the title tells the state:

| Line | State |
| --- | --- |
| The app has no model. | The app has no files of a model. The page has the download button. |
| The system downloads the model: 8% of 1514 MB. About 12 minutes remain. | The system downloads the files. |
| The download failed, or The download did not start | The page has the download button again. |
| The app copies the model. | A worker copies the files and makes their checksums. |
| A cause, such as "model.gguf is not the file of the model" | A file was wrong, or the copy failed. |
| The app loads the model. | The worker of the model reads the files. |
| The model is ready. | The page takes a question. |
| The model thinks. | The thoughts grow. The button is Stop. |
| The model uses a function. | The model waits for the result of a function. The button is Stop. |
| The model reads: 40%. | The model reads the new part of its prompt. The button is Stop. |
| The model writes. | The answer grows. The button is Stop. |
| The answer is complete. | The page takes the next question. |
| You stopped the answer. | A tap on Stop ended the answer. |
| The answer has the largest length. | The answer has 1024 tokens. A question such as "continue" gets the remaining part. |
| The conversation is too long for the model. | The context of the model is full. |
| The system stopped the model. | The worker process ended. The button is Load, and it starts a new worker. |

Each line is a sentence in plain words, and a line about a fault tells
what to do next.

Before the first question of a conversation, the page shows four example
questions. A tap on one asks it. Three of them use a function of the
model, and one uses none.

The page has a light theme and a dark theme, and it follows the setting
of the system. The two themes come from one green color, with
`ui.seeded`. The launcher icon, `icon.png`, is a white frond on that
green.

After the load, the page shows the time of the load. After an answer, it
shows the time to the first token, the number of tokens, and the tokens
for each second. Each of the two lines has the most resident memory of
the worker, which the worker reads from the Linux kernel. The
settings have the build of the app. `app.fern` writes each new line of
the page to logcat with the tag `fern`.

The tokens for each second do not include the time of a search. One text
of the model has 1024 tokens at most: its thoughts, and then a call or an
answer.

## The reading before the question

The prompt starts with the functions of the model, which are about 1,200
tokens. The model needs more time to read them than to write a short
answer. Thus the model reads the start of the next prompt while the page
waits: after the load, after each answer, and when a different
conversation opens. A question then has only its own tokens to read.

A question can come during that reading. The page then stops the reading,
and the model keeps what it read. The line above the conversation shows
the part of the prompt that the model read.

A hot phone reads only the functions before the question, because each
question needs them. It does not read the conversation. After
the first reading, the line with the figures shows its tokens and its
time.

After the first reading or the first answer, the worker writes what the
model read to the file `start.cache` in the
directory of the model. The file has only the functions and when to call
them. The next start of the app loads it in less than one second and does
not read the functions again. The file has 0.3 to 0.4 GB.

The date, the name, the instructions and the facts of the person are in a
second message after the functions. Thus a new day or a new fact costs
the tokens of that message only. The model reads the functions again
when their list changes. This occurs with the first fact of the person,
because a model that knows a fact can also change and delete it.

## The conversation

The page shows the turns of the conversation in the sequence of time. The
field for a question is below them. The list stays at its end while an
answer grows, until a person scrolls away from the end.

An answer shows the forms of its Markdown: headings, lists, tables,
blocks of code, bold text, italic text, code in a line, and links. A link shows as
colored text, and a tap on it opens its address in the browser. The model
writes the address, so the page opens only an address that starts with
`https://` or `http://`. A different link shows as plain text.

A table shows as a grid with a header. Each column has the width of its
longest text, to a limit, and a longer text wraps. A grid that is wider
than the page scrolls across. A block of code shows its language and a
Copy button, which copies only the code.

For each question, the model reads the earlier turns and then the
question, in the chat template of Qwen3. The worker keeps its cache
between two turns, so the model reads only the new part of the
conversation.

A long conversation gets a summary:

1. After each answer, the worker tells the number of tokens of its
   context. For a conversation that the app opened from a file, the page
   uses an estimate of 3 bytes for each token.
2. Above 2500 tokens, the model writes a summary of the older half of the
   turns, before it gets the next question. The line of the page then
   reads "The model writes a summary of the earlier turns.".
3. The model then reads the summary and the more recent turns. The page
   continues to show each turn.

The limit is 2500 tokens because the worker keeps its cache only for
4096 tokens, and one text of the model can have 1024 tokens. The file of
a conversation does not keep the summary, so the model writes a new one
after the app opens the conversation again.

A conversation can still have more tokens than the context of the model,
for example with the small checkpoint of the tests. The model then does
not read the older half of the earlier turns, and the page asks again.

## Speech

On a phone with a recognition service that works on the device, the row
of the field has a "Speak" button. Android has such a service from
version 12, and not each phone has one.

1. A tap starts the microphone. The first time, Android asks for the
   permission to record, and the person taps "Speak" again after that.
2. The words go into the field while the person speaks, after the text
   that was there.
3. The microphone stops when the person stops, or at a tap on "Done".
4. The person can change the words, and then asks the question.

The app does not ask for the permission before the first tap on "Speak".

### The speech model of the app

The settings offer Parakeet of NVIDIA, a speech model for 25 languages.
With this model, "Speak" also works on a phone with no recognition service.
The model then does the work of the service on each phone. The download
has 0.7 GB, and it comes from Hugging Face at a pinned revision. The
licence is CC BY 4.0.

`ears.fern` has the microphone and the parts of the speech. The engine is
that of Fern Dictate, which is a dependency of this app in `fern.toml`. A
part ends at a pause, and its words go into the field. The model loads
while the person speaks. After the last words, the app stops the worker of
the model, and its memory goes back to the system. In a conversation by
voice, the worker stays until the conversation ends.

On the x86-64 machine of the tests, a sentence of 10.4 s from LibriSpeech
came back with the correct words. The text was complete 3.9 s after the
microphone closed. The worker of the model used 0.9 GB while it worked, and
the app had less than 8 MB after the worker stopped. No phone has a figure
for this model.

`parcel.fern` has the download of this model and of the models for photos.

## An answer read aloud

On a phone with a speech engine, each answer has a "Read aloud" button
below it. `std/android/voice` gives the words to the `TextToSpeech` of
Android.

- A tap reads the answer in the language of the phone. The voice does not
  read the marks of Markdown, a block of code, or the sources.
- While the voice reads, the button is "Stop reading".
- A new question stops the voice, and a different conversation does also.

The app needs no permission for the voice. The button comes when the
engine tells that it is ready, so a phone with no engine does not show
it.

## A conversation by voice

"Voice chat" starts a conversation that needs no tap for a turn. The
button shows when the phone can write speech and has a voice, and the
model is ready.

The app listens. When the person stops, the app asks the words that it
heard. The voice says each sentence of the answer when the sentence is
complete, and the app then listens again. The model writes no thoughts
in this conversation, so the answer starts sooner. The page shows no
next questions.

The microphone also listens while the voice speaks. Words of the person
stop the voice, and the app asks them as the next question. If the
model still writes, the app stops that answer first. The microphone
also hears the voice of the phone, so the app ignores words that are in
sequence in the text that the voice says.

With the speech model of the app, the microphone listens only after the
answer. That microphone does not remove the voice of the phone from the
sound. A tap on "Stop" stops an answer.

The conversation ends when the app leaves the screen, because Android
gives a hidden app no sound of the microphone.

A tap on "End" ends the conversation. The word "stop" or "goodbye" also
ends it. It also ends when the app waits for a question and hears no
words two times in sequence.

No phone ran this conversation. The beep of a recognizer at each start,
and how well a phone keeps its own voice out of the microphone, are not
known.

## An answer while the app is away

Android stops the work of an app whose window is away. The model then
stops in the middle of an answer. Thus the app starts a foreground service
when the model starts the work for an answer. It also holds a lock that
keeps the CPU awake. It stops the service and releases the lock when the
work ends. During the work, Android shows the notification "The model
writes an answer."

An answer can become complete while the window of the app is away. The
app then shows the notification "The answer is complete." A tap on it
opens the app. The notification goes away when the person comes back.

On Android 13 and later, the app asks for the permission to notify at the
first question. Without the permission, the answer continues, and the
person gets no notification.

A person who closes the app from the list of recent apps stops the
answer.

## The buttons of an answer

Four buttons are below the last answer:

- "Copy" gives the answer to the clipboard. A long press on an answer
  does the same.
- "Share" shows the sheet of Android, with which a person gives the
  answer to a different app.
- "Ask again" asks the last question again, and the model can then write
  a different answer.
- "Edit" puts the last question back in the field.
- "Ask again with" and the name of a model loads the strongest model on the
  phone, and asks it the last question. The button is there when a weaker
  model gave the answer. The stronger model then stays in use.

## The automatic choice of the model

A phone with two models or more can select one automatically. A person
starts this in the settings, and it is off at the start. The smallest model
answers a short question. The strongest model answers a question of two
sentences or more, or of 15 words or more. `docs/AI-RUNTIME.md` has the
measurement that gives this rule.

Only the first question of a conversation selects the model, because a new
model must read the full conversation again. The button "Ask again with"
gives the question to the strongest model, and the conversation then keeps
that model. A tap on "Use" for one model stops the automatic choice.

## Thoughts

The model thinks before each answer, and the page shows the thoughts while
it writes them. When the answer starts, the page folds the thoughts into
one line. A tap on the line shows them and hides them.

After the result of a search or of a page, the model thinks again. After
the result of each other function, such as the weather or a calculation,
it writes the answer immediately. Such a result is short and complete.

The line below the field turns the thoughts off for fast answers. The
model then writes the answer immediately. Without thoughts, the model
does not search for each question that needs a search. The line tells a
person that.

The figures line starts with the time from the question to the start of
the answer, when the model wrote thoughts first. It ends with the most
memory of the worker and the name of the model.

## The conversations that the app keeps

The app keeps a conversation after each answer, as one JSON file in its
private directory `talks`. The button "New" starts a new conversation.
The button "Chats" shows the list of the conversations, with the most
recent change first. The title of a conversation is the start of its
first question.

A tap on a title opens that conversation, and the next question continues
it. The back key closes the list.

The field above the list is a search. The list then shows the
conversations that have each word in the title, in a question or in an
answer. The case of a letter of ASCII does not matter.

"More" shows four buttons for a conversation:

- "Pin" puts the conversation before the others. "Unpin" takes the pin
  away.
- "Rename" gives the conversation a title of 80 characters at most. An
  empty title gives the title of the first question again.
- "Share" gives the conversation to a different app as Markdown. The
  text has the title, and each question with its answer and its sources.
  It has no thoughts.
- "Delete" deletes the file of the conversation.

The file of a conversation keeps its title and its pin.

When the system stops the process, the app opens the same conversation
and the same draft at its next start.

## Links, and text from other apps

When a question has a link, the app reads the page of the link before
the model gets the question. The model reads 600 words of the main text
of the page with the question. The main text is the article or the main
part of the page, without the scripts, the menus and the forms. Of a
page with more words, the model reads the parts that fit the question,
as for a file. The app reads 10,000 words of a page at most. The text
stays with the turn, so the next questions of the conversation can be
about the page.

A different app can share a link or a text with Fern Ask. A link starts
a new conversation that asks for a summary of the page. Other text goes
to the field, and the person adds a question.

The menu of a text that a person selects in a different app has "Ask
Fern". It starts a new conversation that shows the text and four buttons:
"Explain", "Rewrite", "Translate" and "Reply". Each button asks its
question about the text. The person can also write a question. The app
does not open a link in the text.

## Questions about a file

A different app can share a file with Fern Ask, or open a file with it.
The app takes plain text, Markdown, CSV, HTML and PDF files. It knows
them from the type that the other app gives, or from the end of the
name. A JSON file is a file of a model, so the app does not take it as
a document.

The file starts a new conversation that asks for a summary. The app
keeps the text of the file with the conversation: 50,000 words at most.
For an HTML file that is the main text, as for a page. For a PDF file
that is the text of the first 300 pages, from `std/pdf/text`. A PDF file
whose pages are pictures has no text, and the app tells the person.

The model cannot read a long file whole. The app divides the text into
parts of 120 words at most, and the model reads 600 words with each
question: the parts that fit the question best. BM25 gives the fit, from
the words that the question and a part share. It needs no second model
and no network.

Sometimes no part fits. The model then reads five parts at equal
distances from the start to the end of the file. A part that the model has from an earlier question is not
given again, so a short file is read one time.

The conversation shows the name of the file below the question, with
the parts that the model read, such as "manual.pdf, parts 3, 7 of 40".
The parts stay with the turn. While the model is not ready, the line
above the field shows the name and a "Remove" button.

The file of the conversation is a text file next to the conversation,
and a delete of the conversation deletes it.

The app reads a file of 16 MB at most. A larger file, and a file that
is not text, give a message and the conversation stays.

A question about the whole of a long file has a word such as "summary",
"overview" or "main points". For it, the model first reads the file in
sections of 600 words and writes notes of 60 words about each section.
The line above the field shows the section, and "Stop" ends the notes.
The model then answers from the notes, and the notes stay with the turn
for the next such question. The model reads 8 sections at most, at
equal distances, so a file of more than 4,800 words is not read whole.
The page shows how many sections the notes are about.

`document.fern` has the reader and `passages.fern` has the parts and
their fit. `document_test.fern` and `passages_test.fern` have the cases.

## Questions about a picture

"Ask about a photo" in an empty conversation opens the screen for
pictures. The person selects a photo with the picker of Android, or
shares one from a different app. The app needs no permission for it. The
app reads JPEG and PNG files.

A second model answers the questions. The app tells the size of its files
and downloads them only after a tap:

| Model | Download | Phone | What it does |
| --- | --- | --- | --- |
| Qwen3-VL-2B | 2.3 GB | 12 GB of memory or more | It knows many persons and places, and it reads text in a photo. |
| SmolVLM-256M | 0.5 GB | Each phone | It answers simple questions, and it is faster. |

The screen offers the strongest model that the phone can run. The settings
show each model below the language models. The phone can keep the two
models, and "Use" selects the one that reads the photos. A model that
arrives becomes the selected one. The download of one model does not stop
the work of the other one.

The pins of the files are the pins of `examples/ai/checkpoints/manifest.tsv`,
and the copy into the private directory examines each file. The picture
and the questions stay on the phone.

The model reads the picture one time. The next questions about it have
the earlier turns before them, and the app drops the oldest turns when the
context is full.

The line below the last answer has the time to the first token, the speed
and the memory of the worker. The first token includes the work on the
picture.

A new photo starts a new conversation. "Back" ends the
worker of the model, which gives its memory back, and forgets the
picture. The list of the conversations does not have this conversation.

SmolVLM-256M sees the full picture as a square of 512 pixels, so it does
not read small text. Qwen3-VL-2B keeps the shape of the picture. The two
models have no functions and no search.

`pictures.fern` has the screen, `viewers.fern` has the models,
`photo.fern` has the picker, and
`fetch.fern` has the downloads of the models.

## The settings

The list of the conversations has a Settings button. The page of the
settings takes a name and instructions, such as "answer in short
sentences". The app keeps them in a file, and the model reads them in
the second message of each prompt.

The same message has the local date with the day of the week,
the time zone, and the language of the phone. The page makes it again for
each question.

"Delete all conversations and settings" asks for a second tap. The second
tap deletes each file that the app keeps about the person. The files of
the model stay.

## The assistants

An assistant has a name and its own instructions for one job. A new
install has three as examples: a language tutor, a cook and a reviewer of
code. The settings change them, delete them, and make new ones. An
assistant can also turn the thoughts of the model on or off.

A new conversation has no assistant until the person taps one above the
example questions. In its conversation, the instructions of the assistant
are in the place of the usual instructions. The name of the person and
the facts stay in the prompt. The conversation keeps its assistant, and
the list of the conversations shows the name.

The model reads the instructions as they are at each question. When the
person deletes an assistant, its conversations stay, and the usual
instructions are in their next prompts. `assistants.fern` has the list.

## A copy of the conversations

"Save a copy" in the settings puts one file in the folder
`Download/Fern Ask` and shows the share sheet of Android. The person
selects the app that gets the file. The file has all the conversations
with their titles, their pins and their files. It also has the facts, the
assistants and the settings, but not the model. This needs Android 10 or
later.

To restore a copy, the person opens the file with this app, or shares it
with this app. The name of the file must start with `fern-ask-copy`. The
app tells what the copy has, and it asks before it adds the copy. The app
does not add a conversation that it already has.

A new install gets the name, the instructions and the settings of the
copy too. An app that already knows something about the person keeps it,
and gets only the facts and the assistants that it does not have. The app
keeps 24 facts at most.

The file is JSON with a version number, and it has no encryption. Each
app that gets the file can read it. A damaged copy, or a copy of a later
version, gives a message and changes nothing.

## The choice of each token

The model card of Qwen3 gives the options for a model that thinks: a
temperature of 0.6, the 20 best tokens, and a top-p of 0.95. It tells not
to take the best token each time, because the text can then repeat. The
app uses those options. Thus the same question can get a different
answer.

The seed comes from the clock at the load of the model. Each text of the
model has a different seed.

## The memory of facts about the person

The model keeps facts that the person tells it about themselves, such as
a diet or the name of a sister. It also keeps what the person asks it to
remember. For a fact, the model calls the function `save_fact`, and the
page shows a line such as `Remembered: The person is vegetarian`.

The app keeps the facts in the file of the settings. The start of each
prompt has them, so the model knows them in each later conversation. The
app keeps 24 facts of 200 bytes each at most. A new fact above that count
takes the place of the oldest one.

When the person tells that a fact is not true now, the model calls
`change_fact` with the old fact and the new one. When the person asks it
to forget a fact, it calls `delete_fact`. The model names a fact by its
text. When no fact has that text, or more than one has it, the app
changes nothing. The model then reads the list of facts. The prompt has
these two functions only while the app has a fact.

The page shows a line for each change, such as `Changed: The person lives
in York → The person lives in Leeds`. "Undo" on that line gives the facts
of before, also after a new fact.

The settings show each fact with a Delete button. "Stop the memory"
stops it: the model then reads no fact, and the prompt does not have the
function. "Delete all conversations and settings" deletes the facts
also.

## The next questions

After an answer, the page shows two questions that the person can ask
next. A tap asks one. The model writes them in a second pass with no
thoughts and 60 tokens at most. The prompt of that pass starts with the
conversation, so the model reads only the request again.

The pass does not delay a question. A new question, a different
conversation or a different answer stops it, and the page then shows no
next question. The pass does not start while the device is hot, from the
thermal status `MODERATE`. The settings have a switch for it.

`talk_tool --next` prints the next questions that the model writes on
this computer.

## The tasks of other apps

Six functions give a task to a different app of the phone
(`actions.fern`). Each one is an Android intent, which
`intents.start` of `std/android/intents` sends.

| Function | Intent | Its values |
| --- | --- | --- |
| `set_timer` | `SET_TIMER` | The length in seconds, from 1 second to 24 hours |
| `set_alarm` | `SET_ALARM` | The hour and the minute |
| `open_map` | `VIEW` of a `geo:` link | The place as the query |
| `dial_number` | `DIAL` of a `tel:` link | The number |
| `send_text` | `SENDTO` of an `smsto:` link | The number, and the message as `sms_body` |
| `add_event` | `INSERT` of an event | The title, the start, the end and the place |

The other app shows the task. This app never calls a number and never
sends a message: `DIAL` and `SENDTO` only fill the page of the other
app, and the person taps the button there. A call and a message take
only a telephone number, because the app does not read the contacts.

A new event has the length of one hour. Without a time, it has the length
of the whole day. The calendar app shows it, and the person saves it there.
Thus this app needs no permission to write in the calendar.

The model reads what the phone did. When the argument is not correct,
or when no app of the phone takes the intent, the model reads that and
tells the person.

## The calendar

`get_events` reads the calendar with `std/android/calendar`. The model gives
a day, and the app finds its date: `today`, `tomorrow`, a day of the week,
`this week`, `next week`, `weekend`, or a date. The model then reads the
events of those days: the date, the hours, the title and the place. It
reads 20 events at most.

The first use shows the dialog of the permission `READ_CALENDAR`, and the
model tells the person to ask again after that. The events stay on the
phone. But the model can put a word of an event into a search of the web,
when a question asks for the two things.

## The files of a folder

A person can choose one folder in the settings, and ask questions about its
files. `std/android/folder` shows the picker of the system and keeps the
right to read the folder after a restart of the phone.

The app searches the files itself for each question. When a part of a file
fits, the app gives it to the model with the question. The page then shows
the name of the file below the question. A part fits when it has two or
more words of the question, and at least half of them. These words must also
have half of the weight of the words that the files have. A rare word has
more weight.

The model can also call `search_files` to search for other words.

The first design gave the model only `search_files`. Qwen3-0.6B did not call
it for a question such as "What is the code of my boiler?", and told the
person that it had no access.

The app reads the text files and the PDF files of the folder and of the
folders in it: 300 files and 500,000 words at most. It keeps their texts
in its private directory, and a worker process reads one file at a time
while the model does nothing. The app looks at the folder after the
choice, at a start, and when the person comes back after more than
10 minutes. It reads a file again only when the name, the size or the time
of the last change is different.

A part has 120 words at most, and `search_files` gives the best parts of
600 words at most. The name of a file counts as words of each of its parts.
The search needs one of the words, with or without an `s` at the end. Thus
`heating` does not find `boiler`. A search of 490,000 words takes 0.1 s on a
computer.

No file goes to a service. But the model can put a word of a file into a
search of the web, when a question asks for the two things. The button
"Stop using the folder" deletes the texts and gives the right to read the
folder back. A saved copy of the conversations has no text of a file, but
an answer in it can have words of one.

## The summary of the day

A person can start a summary of the day in the settings, with a time and a
city. It is off at the start. At that time each day the model writes some
sentences about the weather, the events of the calendar and the news. A
notification shows them, and a tap on it opens the conversation, so that
the person can ask more.

`std/android/job` asks Android to start the work at the time of the next
summary, and each job asks for the one after it. The job waits for a
network, and it stays after a restart of the phone. Android can start it
later than the time, for example when the phone does not move for a long
time. When the app has no window, Android starts it without one.

The app reads the weather, the events and the news itself, and gives them
to the model as one text (`daily.fern`). The model then does not choose a
function. The text names only the parts that the app has: with a text
that named the weather and had none, Qwen3-0.6B invented rain.

A small model can leave out an event. In 4 summaries of a day with two
events, Qwen3-0.6B left out one event one time.

A summary waits while the person writes a question or while the model
answers. With no model on the phone there is no summary on that day. The
summary loads the model and uses the processors for some minutes, so it
uses the battery.

## The functions of the model

The first message of each prompt tells the model when to call each
function. It also has the description of the functions:

| Function | Parameter | Result |
| --- | --- | --- |
| `web_search` | `query` | The results of a search of the web. |
| `get_weather` | `city` | The weather now, and the forecast for three days. |
| `calculate` | `expression` | The value of the arithmetic. |
| `convert_units` | `amount`, `from`, `to` | The amount in the second unit. |
| `get_time` | none | The local time, the date and the time zone. |
| `save_fact` | `fact` | The app keeps the fact about the person. |
| `change_fact` | `old`, `new` | The app replaces the fact `old` with the fact `new`. |
| `delete_fact` | `fact` | The app deletes the fact. |
| `set_timer` | `minutes` | The clock app starts a timer. |
| `set_alarm` | `time` | The clock app sets an alarm. |
| `open_map` | `place` | The map app shows the place. |
| `dial_number` | `number` | The phone app shows the number. |
| `send_text` | `number`, `text` | The messages app shows the message. |
| `add_event` | `title`, `day`, `time`, `place` | The calendar app shows a new event. |
| `get_events` | `day` | The events of the days from the calendar. |

The model writes its thoughts first. Then it writes an answer, or a call
of a function. For a call, the page starts a worker that does the work,
and the model waits. The page then gives the result to the model, and the
model writes again. One question gets two calls at most.

The page never shows a call. It shows a line such as
`Calculated: 17 * 23`. After the last call of a question, the model reads
that it cannot call a function again.

The calculator reads numbers, `+ - * / ^`, parentheses, a percent sign,
`of`, and `sqrt`. `calc.fern` also does the conversions: lengths, masses,
volumes, speeds, times and temperatures. It does not convert money,
because a rate changes: the model must search for a rate.

The conversion is a function of its own, with the amount and the two
units as three arguments. With one `expression` argument, the model wrote
a formula for each conversion, and some formulas were wrong.

The weather comes from Open-Meteo, which needs no key and no account. One
request finds the city, and one request gets the weather there.

## The search of the web

The model can stop in its thoughts and write no answer. The page then
gives the model its text again with the thoughts closed, and the model
writes the answer.

The search asks DuckDuckGo for its page with no script, at
`lite.duckduckgo.com`. If that page gives no result, the search asks the
search of the English Wikipedia. The two need no key and no account.

The model reads 5 results at most: the title, the site, and 70 words of
the text of each one. For Wikipedia, the text is the start of the page.
For DuckDuckGo, it is the text of the result.

A search for the news with no subject, such as "today's news", reads the
page "Current events" of the English Wikipedia. Volunteers write that
page, and each event has its source. The model gets 5 events at most, and
the first event of each group comes first. With no event, the search asks
DuckDuckGo. A search such as "news about Lisbon" also asks DuckDuckGo.

The model does not read the page of a result. In a measurement, the
text of the first page did not make the answers better: one page was old,
and the model used it and not the results. `docs/AI-RUNTIME.md` has the
record.

An answer that used a search has a list of its sources below it: the
titles of the results that the model read, 4 at most. A tap on a source
opens its page in a browser. The app keeps the sources with the
conversation.

A Stop during a function ends the answer. The function ends later, and
the page does not use its result.

`talk_tool.fern` runs the same steps in a terminal:

```sh
scripts/ai-checkpoints fetch DIR
fern -o talk examples/android/ask/talk_tool.fern
./talk DIR/qwen3 "Who won the last world cup?"
```

It prints the thoughts, each call, each result, and the answer.

With `--use`, the tool runs one function with no model. It prints the
text that the model reads, and the sources:

```sh
./talk --use "web_search=fern news"
./talk --use "calculate=5 miles in km"
```

## The measurement of the model

`measure.fern` asks the model the questions of `measure/cases.tsv`, with
the steps of the app and no network. Each question has its correct
functions and the facts of its answer. A search and the weather give a
saved text from `measure/`, and the names in those texts are not real.

```sh
fern -o measure examples/android/ask/measure.fern
cd examples/android/ask && ../../../measure --seed 1 DIR/qwen3 measure/cases.tsv
```

`measure/files.tsv` has questions about the files of the person. The
option `--files measure/files` gives the model those files, and the search
reads them as the app does.

A question can have a fifth field with facts that the model knows about
the person. The model then has the functions that change and delete a
fact.

The program prints a line for each question, each answer that does not
have its facts, and two scores:

- `function`: the questions where the first call of the model is correct,
  or where the model correctly calls no function.
- `answer`: the answers that have each fact of their question.

Run it after a change of the prompt, of a function, or of the model.
`scripts/ai-checkpoints check` runs it each week, and
`docs/AI-RUNTIME.md` has the scores.

## Limits

- The screen for pictures ran on one phone, a OnePlus Open. SmolVLM-256M
  described a comic of eight panels as a comic of three panels, and Qwen3-VL-2B did not run on a phone yet.
- One phone ran an earlier build of this app, a OnePlus Open.
  `docs/AI-BENCHMARKS.md` has its figures.
- The model is small. It can give a wrong answer from correct results, and
  it can search when it does not need to.
- DuckDuckGo gives an empty page to some requests. The search then uses
  Wikipedia, which has less recent news.
- The weather service has a limit of requests for each day from one
  address. Above the limit, the model reads that the service did not
  answer.

## Tests

`internal/testing/e2e/android_ask_test.go` runs five checks.

`TestAndroidAskPage` runs `page_test.fern` with the checkpoint of
`examples/ai/testdata/tiny`, which has random weights. The page copies
the model, loads it and shows an answer. A stop ends an answer, and a
second question works after it. Weights with one changed bit give the
cause, and the download button gives the files to a system of the test.
A second question gives the model the first turn too, and a
conversation that is too long drops its earlier turns.

The same test has three cases with a scripted model of `std/ai/session`
and a search of the test. They are a search with an answer from its
results, a stop of a search, and a model that only searches.

Two more cases are for the view. One is a conversation with Markdown in
the sequence of time. With `ASK_UI_PNG`, it saves the picture of the page
in that directory. The other is the hint of a page with no conversation.
One case is for a tap on a link of an answer.

One case is for a table and a block of code. With `ASK_UI_PNG`, it
saves `table.png`.

One case is for a file from a different app: the summary, the name on
the page, a next question, a file that the app cannot read, and the
"Remove" button.

One case is for a conversation by voice: three turns with no tap, words
that stop the voice, words of the voice, and the three ends.

One case is for the list of the conversations: the search, a pin, a
title, the share, and a second start of the app.

One case is for the four buttons below an answer and the long press.
One case is for the folded thoughts and the fast mode. One case is for
the settings: the model reads the name and the instructions, and two taps
delete all.

One case is for the memory: the model keeps a fact, a new
conversation has it, the settings delete it, and a stopped memory keeps
none.

One more case is for a fact that changed: the model replaces it, a
different answer deletes it, and "Undo" gives it again.

One case is for the assistants. A conversation with a new one has its
instructions in each prompt, and the next conversation has the usual
ones. A deleted assistant leaves its conversation with the usual ones.

One case is for a timer: the system gets the intent, and a phone
with no app for it tells the model. One case is for the calendar: the
first look asks for the permission, and the second one gives the events of
the day to the model.

One case is for the summary of the day. It has the time in the settings,
the wait for a draft, the text of the notification and a tap on it. It
also has a phone with no model.

One case is for the next questions:
the page shows two, a tap asks one, a question stops the pass, and the
setting stops them. One case is for the sources of an answer, and one is for a link and a
text from a different app.

Two cases are for the entries of a new conversation: with no model, after an
answer, from the settings, during an answer, and on a phone with no
recognizer of speech.

Two cases are for the conversations that the app keeps. One keeps two
conversations, opens one from the list and deletes them. The other starts
the app again after the system stopped the process.

One case is for the speech model: the download, the words of a recording,
and "Delete".

The other three checks are these:

- `TestAndroidAskModules` runs the tests of the modules, with no model and
  no network. The table shows them.
- `TestAndroidAskTool` runs `talk_tool.fern` with the small checkpoint.
- `TestAndroidAskMeasure` runs `measure.fern` with the small checkpoint
  and two questions.
- `TestAndroidAskApk` builds the APK and checks its manifest: the ten
  permissions of `fern.toml` and no other one, the foreground service,
  the query for the recognition service, and no weights in the APK.

| Test | Cases |
| --- | --- |
| `calc_test.fern` | Arithmetic, conversions, and text that is not an expression. |
| `document_test.fern` | Which files are documents, the text of a file and its limit of words, a PDF file, and files that the app cannot read. |
| `passages_test.fern` | The parts of a text, the part that fits a question, a question that fits no part, parts that the model has, and the sections for a summary. |
| `markdown_test.fern` | The blocks of a text, the spans of a line, text that is not complete, tables, and the words for a voice. |
| `score_test.fern` | A line of a file of cases, the score of a function, and the score of an answer. |
| `actions_test.fern` | The arguments of a timer, an alarm, a map, a call, a message and a new event, the intent of each one, and the text that the model reads. |
| `agenda_test.fern` | The days that a word names, the range of a day, the text of the events, and an answer with no events. |
| `daily_test.fern` | The time of the summary of the day, the wait for the next one, and the text that the model reads. |
| `pictures_test.fern` | Two questions about a photo, a new photo, a file that is not a picture, "Back", the picker, the download of the model, a download that fails, two models on the phone, and the model that a phone gets first. |
| `store_test.fern` | A save, the list, a load, a delete, files that are not conversations, the titles, the settings, a title and a pin, the search, the Markdown of a conversation, and the file that a conversation is about. |
| `tools_test.fern` | The summary of the older turns, the next questions in a text of the model, the words of a conversation by voice, the use that a call asks for, the sources of a search, the link of a question, the date and the clock, the prompt, and the step after each text of the model. |
| `weather_test.fern` | The place and the weather of saved answers of the service. |
| `news_test.fern` | The questions about the news, and the events of a page of Wikipedia with their sources. |
| `websearch_test.fern` | The results of a page of DuckDuckGo and of an answer of Wikipedia with their links, the text for the model, and the main text of a page. |

The Android CI lane runs `emulator_check.py`. It gives the app the same
small checkpoint, types three questions, and requires the line of each
answer in logcat.
