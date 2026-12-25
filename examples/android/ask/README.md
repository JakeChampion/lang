# A language model on the phone

This app asks a language model that runs on the phone. A person types a
question and taps Ask, and the page shows the answer while the model
writes it. The Stop button ends an answer. The next question continues
the conversation: the model reads the earlier turns again.

The model runs on the phone, so the question and the answer stay there.
The app reaches the network for one thing only: the download of the files
of the model, when a person taps the button for it.

- `page.fern` is the program, with no Android code: the `Page`, the
  `Msg`, the `view`, the `update` and the `effects`.
- `app.fern` is the NativeActivity. `std/android/ui/app` runs the program
  on the phone.
- `page_test.fern` runs the program on the host with `std/android/ui/sim`.

The model is in a worker process of `std/ai/session`. The worker reads
the files one time, and the process of the page does not hold the
weights. The page looks at the worker 30 times each second while it has
work.

Build and run it on a phone or an emulator:

```sh
fern -apk ask.apk -apk-run examples/android/ask/app.fern
```

## The model

The model is SmolLM2-360M-Instruct, with the Apache-2.0 licence. The
repository and the APK do not have its files. `page.fern` has the size and
the SHA-256 checksum of each file at the revision that
`examples/ai/checkpoints/manifest.tsv` pins. The four files are
`config.json`, `generation_config.json`, `tokenizer.json` and
`model.safetensors`. The weights are 724 MB.

There are three ways to give the files to the app.

The first way is the button "Download the model (726 MB)" on the page with
no model. The DownloadManager of Android downloads the four files from
Hugging Face at the pinned revision. It shows the progress in a
notification, and it continues after a lost connection.

The page shows the megabytes that came.

The second way needs `adb`. `scripts/ai-checkpoints fetch DIR` downloads
the files on a computer.

Start the app one time, so that it makes its
directory on shared storage. Then put the files there and start the app
again:

```sh
adb push DIR/smollm2/. /sdcard/Android/data/dev.fern.ask/files/
```

The third way needs only the phone and a browser. Download the four files
with the browser. In the list of downloads or in a file manager, open each file
with Fern Ask, or share it with Fern Ask. 
The app knows each file by its checksum, so the name of the file is not important.

The app copies each file to its private directory only when the checksum
is correct. A file with a different checksum does not go there, and the
page tells the cause. After the copy, you can delete the files from
shared storage.

## The states of the page

The line below the title tells the state:

| Line | State |
| --- | --- |
| NO MODEL | The app has no files of a model. The page has the download button. |
| DOWNLOADING THE MODEL: 120 MB | The system downloads the files. |
| THE DOWNLOAD FAILED, or THE DOWNLOAD DID NOT START | The page has the download button again. |
| COPYING THE MODEL | A worker copies the files and makes their checksums. |
| A cause, such as MODEL.SAFETENSORS IS NOT THE FILE OF THE MODEL | A file was wrong, or the copy failed. |
| LOADING THE MODEL | The worker of the model reads the files. |
| THE MODEL IS READY | The page takes a question. |
| THE MODEL WRITES | The answer grows. The button is Stop. |
| THE ANSWER ENDED AT THE STOP TOKEN 2, or at a different cause | The page takes the next question. |
| THE SYSTEM STOPPED THE MODEL | The worker process ended. The button is Load, and it starts a new worker. |

After the load, the page shows the time of the load. After an answer, it
shows the time to the first token, the number of tokens, and the tokens
for each second. Each of the two lines ends with the most resident memory
of the worker, which the worker reads from the Linux kernel. The line
below the title has the build of the app. `app.fern` writes each new line of the page to logcat
with the tag `fern`.

An answer has 256 tokens at most.

## The conversation

The page keeps the turns of the conversation, with the newest one at the
top. For each question, the model reads the earlier turns and then the
question, in the chat template of SmolLM2. It reads the most recent turns
that have 6000 characters at most together, so an old turn drops out of a
long conversation. The worker keeps its cache between two turns, so the
model reads only the new part of the conversation.

A conversation can have more tokens than the context of the model. The
page then drops the older half of the earlier turns and asks again. The button "New conversation" takes the turns away.

The conversation is in memory only. The app does not keep it when it
closes.

## Limits

- One phone ran this app, a OnePlus Open. `docs/AI-BENCHMARKS.md` has its
  figures, and the record is not complete.
- There is one model, and the app has no settings.
- The model has no tools. It cannot search the web.

## Tests

`internal/testing/e2e/android_ask_test.go` runs two checks:

- `TestAndroidAskPage` runs `page_test.fern` with the checkpoint of
  `examples/ai/testdata/tiny`, which has random weights. The page copies
  the model, loads it and shows an answer. A stop ends an answer, and a
  second question works after it. Weights with one changed bit give the
  cause, and the download button gives the files to a system of the test.
  A second question gives the model the first turn too, and a
  conversation that is too long drops its earlier turns.
- `TestAndroidAskApk` builds the APK and checks its manifest: the
  `INTERNET` permission, no other one, and no weights in the APK.

The Android CI lane runs `emulator_check.py`. It gives the app the same
small checkpoint, types three questions, and requires the line of each
answer in logcat.
