// Shows an app of std/android/ui on a canvas.
//
// apps/NAME.wasm is the app as a WASI command (std/android/ui/web): it
// reads the events of stdin and writes a frame to stdout for each `frame`
// line. Where the browser can make the command wait for stdin, this page
// starts the command one time and writes each event when it occurs.
// In other browsers the page keeps the list of the events, and runs the
// command again with the full list after each new event.
import { canSuspend, runCoreWasm } from "./wasi-shim.js";

// The size of the window in dp.
const DP_W = 360;
const DP_H = 640;
// The longest time between two events that the app sees. A longer wait
// costs a frame for each tick of the app.
const MAX_WAIT_MS = 5000;
// When to draw again after an event, so that an animation comes to its end.
const SETTLE_MS = [80, 200, 400, 700];
// The shortest time before the frame of a tick that the app waits for.
const TICK_MS = 16;
// The longest side of an image that the page gives the app, in pixels.
const MOST_SIDE = 1280;

// The font file for each weight that std/android/ui draws.
const FONTS = { 400: "Roboto-Regular.ttf", 500: "Roboto-Medium.ttf", 700: "Roboto-Bold.ttf" };

function base64(bytes) {
  let s = "";
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(s);
}

const name = new URLSearchParams(location.search).get("app") ?? "counter";
const canvas = document.getElementById("screen");
const ctx = canvas.getContext("2d");
const keys = document.getElementById("keys");
const closed = document.getElementById("closed");
const status = document.getElementById("status");
const spoken = document.getElementById("spoken");
const pick = document.getElementById("pick");

const density = Math.min(3, Math.max(1, Math.round(window.devicePixelRatio || 1)));
const width = DP_W * density;
const height = DP_H * density;
canvas.width = width;
canvas.height = height;

let app = null;
// The lines of stdin that give the app its fonts.
let fontLines = [];
// The events, for a command that the page runs again for each frame.
let events = [];
let lastEventAt = 0;
let dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
let running = false;
let again = false;
let settleTimers = [];
let tickTimer = 0;
// The command that waits for stdin, or null when the page runs the command
// again for each frame.
let session = null;
// What the app asked of the device.
let asked = noAsks();

// `shown`, `picks` and `files` count the notes for the keyboard, for the
// chooser of files and for the files to save.
function noAsks() {
  return { keyboard: null, shown: 0, picks: 0, files: 0, finished: false, said: "" };
}

function wait(now) {
  return Math.min(MAX_WAIT_MS, Math.max(0, Math.round(now - lastEventAt)));
}

// Adds an event at the time now, and draws.
function add(line) {
  const now = performance.now();
  const lines = ["after " + wait(now), line];
  lastEventAt = now;
  if (session) session.write(lines);
  else events.push(...lines);
  draw();
  for (const t of settleTimers) clearTimeout(t);
  settleTimers = SETTLE_MS.map((ms) => setTimeout(draw, ms));
}

function header() {
  return ["window " + width + " " + height + " " + density, ...fontLines];
}

function restart() {
  events = [];
  lastEventAt = performance.now();
  clearTimeout(tickTimer);
  asked = noAsks();
  closed.hidden = true;
  if (session) session.end();
  if (audio.ctx) sound("close");
  session = canSuspend ? started() : null;
  if (dark) add("dark 1");
  else draw();
}

function failed(run) {
  status.textContent = "the app failed: " + (run.stderr.match(/^trap: .*$/m)?.[0] || run.stderr.trim().split("\n").pop() || "exit " + run.exit);
}

function show(pixels) {
  ctx.putImageData(new ImageData(new Uint8ClampedArray(pixels.buffer, pixels.byteOffset, pixels.length), width, height), 0, 0);
}

// Starts the command, which then waits for the lines of `write`.
function started() {
  const encoder = new TextEncoder();
  const decoder = new TextDecoder();
  const frame = new Uint8Array(width * height * 4);
  let filled = 0;
  let notes = "";
  // The lines that the command did not read, and the read that waits.
  let queue = [];
  let wake = null;
  const me = {
    // A frame line is in the queue or in the command.
    drawing: false,
    again: false,
    ended: false,
    write(lines) {
      queue.push(encoder.encode(lines.join("\n") + "\n"));
      if (wake) wake();
    },
    end() {
      me.ended = true;
      if (wake) wake();
    },
  };
  const read = async () => {
    while (queue.length === 0 && !me.ended) await new Promise((r) => (wake = r));
    wake = null;
    return me.ended ? null : queue.shift();
  };
  const onStdout = (bytes) => {
    for (let at = 0; at < bytes.length; ) {
      const n = Math.min(bytes.length - at, frame.length - filled);
      frame.set(bytes.subarray(at, at + n), filled);
      filled += n;
      at += n;
      if (filled === frame.length) {
        filled = 0;
        if (session === me) show(frame);
        me.drawing = false;
        if (me.again) draw();
      }
    }
  };
  const onStderr = (bytes) => {
    notes += decoder.decode(bytes, { stream: true });
    const end = notes.lastIndexOf("\n");
    if (end < 0 || session !== me) return;
    told(notes.slice(0, end));
    notes = notes.slice(end + 1);
  };
  me.write(header());
  runCoreWasm(app, { read, onStdout, onStderr }).then(
    (run) => {
      if (session === me && run.exit !== 0) failed({ ...run, stderr: run.stderr || notes });
    },
    (e) => {
      if (session === me) status.textContent = "the app failed: " + e.message;
    },
  );
  return me;
}

async function draw() {
  if (!app) return;
  if (session) {
    if (session.drawing) {
      session.again = true;
      return;
    }
    session.drawing = true;
    session.again = false;
    const now = performance.now();
    session.write(["after " + wait(now), "frame"]);
    lastEventAt = now;
    return;
  }
  if (running) {
    again = true;
    return;
  }
  running = true;
  try {
    do {
      again = false;
      const lines = [...header(), ...events];
      lines.push("after " + wait(performance.now()));
      lines.push("frame");
      const run = await runCoreWasm(app, { stdin: lines.join("\n") });
      if (run.exit !== 0 || run.stdoutBytes.length !== width * height * 4) {
        failed(run);
        return;
      }
      show(run.stdoutBytes);
      const before = asked;
      asked = noAsks();
      told(run.stderr, before);
    } while (again);
  } finally {
    running = false;
  }
}

// Does what the lines of stderr say that the app asked of the device: the
// keyboard, the end of the app, the text for an accessibility service, a
// file to choose, a file to save, and a frame for the next tick. The app
// asked for the notes that `before` counts already.
function told(stderr, before = { ...asked }) {
  let waits = -1;
  for (const line of stderr.split("\n")) {
    if (line === "calls finish") asked.finished = true;
    else if (line === "calls no keyboard") asked.keyboard = null;
    else if (line.startsWith("calls keyboard ")) {
      asked.keyboard = line.slice(15).replaceAll("↵", " ");
      asked.shown += 1;
    } else if (line.startsWith("spoken ")) asked.said = line.slice(7);
    else if (line.startsWith("waits ")) waits = Number(line.slice(6));
    else if (line.startsWith("sound ")) sound(line.slice(6));
    else if (line === "calls pick image") {
      asked.picks += 1;
      if (asked.picks > before.picks) pick.click();
    } else if (line.startsWith("calls file ")) {
      asked.files += 1;
      if (asked.files > before.files) save(line.slice(11));
    }
  }
  closed.hidden = !asked.finished;
  if (asked.keyboard === null) {
    if (document.activeElement === keys) keys.blur();
  } else {
    // The app gives the text of the field when it shows the keyboard, not
    // after each key. So the text of a note is for the input only when the
    // note is new.
    if (asked.shown !== before.shown) keys.value = asked.keyboard;
    if (document.activeElement !== keys) keys.focus({ preventScroll: true });
  }
  const text = asked.said.split("\t").join(". ");
  if (spoken.textContent !== text) spoken.textContent = text;
  clearTimeout(tickTimer);
  if (waits >= 0) tickTimer = setTimeout(draw, Math.max(TICK_MS, waits));
}

// The sound of the app: the context of Web Audio, the rate and the
// channels of the stream, the time of the end of the last samples, and
// the sources that did not end.
const audio = { ctx: null, rate: 44100, channels: 2, end: 0, sources: new Set() };

// Does the note of the stream of the app: `open RATE CHANNELS`, `start`,
// `pause`, `flush`, `close`, or `write BYTES`. BYTES is the base64 of the
// samples, 16 bits each, low byte first. The page plays the sound only for
// the command that waits: a command that runs again writes the same
// samples again.
function sound(note) {
  const [what, ...args] = note.split(" ");
  if (!session) {
    if (what === "open") status.textContent = "This browser cannot play the sound of the app.";
    return;
  }
  if (what === "open") {
    audio.rate = Number(args[0]);
    audio.channels = Number(args[1]);
    audio.ctx ??= new AudioContext();
    audio.ctx.suspend();
  }
  if (!audio.ctx) return;
  if (what === "open" || what === "flush" || what === "close") {
    for (const source of audio.sources) source.stop();
    audio.sources.clear();
    audio.end = 0;
  } else if (what === "start") audio.ctx.resume();
  else if (what === "pause") audio.ctx.suspend();
  else if (what === "write") {
    const bytes = Uint8Array.from(atob(args[0]), (c) => c.charCodeAt(0));
    const samples = new Int16Array(bytes.buffer, 0, bytes.length >> 1);
    const frames = Math.floor(samples.length / audio.channels);
    if (frames === 0) return;
    const buffer = audio.ctx.createBuffer(audio.channels, frames, audio.rate);
    for (let c = 0; c < audio.channels; c++) {
      const out = buffer.getChannelData(c);
      for (let i = 0; i < frames; i++) out[i] = samples[i * audio.channels + c] / 32768;
    }
    const source = audio.ctx.createBufferSource();
    source.buffer = buffer;
    source.connect(audio.ctx.destination);
    audio.end = Math.max(audio.end, audio.ctx.currentTime);
    source.start(audio.end);
    audio.end += frames / audio.rate;
    audio.sources.add(source);
    source.onended = () => audio.sources.delete(source);
  }
}

// Saves the file of the note `MIME BYTES NAME`, with BYTES in base64.
function save(note) {
  const [mime, bytes, ...name] = note.split(" ");
  const a = document.createElement("a");
  a.href = "data:" + mime + ";base64," + bytes;
  a.download = name.join(" ");
  a.click();
}

// Gives the app the image that the person chose, as the line
// `picked BYTES W H PIXELS NAME`. PIXELS is the base64 of the premultiplied
// RGBA pixels, at no more than MOST_SIDE on each side.
pick.addEventListener("change", async () => {
  const file = pick.files[0];
  pick.value = "";
  if (!file) return;
  const name = file.name.replaceAll("\n", " ");
  let image;
  try {
    image = await createImageBitmap(file);
  } catch {
    add("picked " + file.size + " 0 0 - " + name);
    return;
  }
  const scale = Math.min(1, MOST_SIDE / Math.max(image.width, image.height));
  const w = Math.max(1, Math.round(image.width * scale));
  const h = Math.max(1, Math.round(image.height * scale));
  const paper = new OffscreenCanvas(w, h).getContext("2d");
  paper.drawImage(image, 0, 0, w, h);
  const px = paper.getImageData(0, 0, w, h).data;
  for (let i = 0; i < px.length; i += 4) {
    const alpha = px[i + 3];
    if (alpha === 255) continue;
    px[i] = Math.round((px[i] * alpha) / 255);
    px[i + 1] = Math.round((px[i + 1] * alpha) / 255);
    px[i + 2] = Math.round((px[i + 2] * alpha) / 255);
  }
  add("picked " + file.size + " " + w + " " + h + " " + base64(px) + " " + name);
});

function touch(action, e) {
  const r = canvas.getBoundingClientRect();
  const x = Math.round(((e.clientX - r.left) * width) / r.width);
  const y = Math.round(((e.clientY - r.top) * height) / r.height);
  add("touch " + action + " " + x + " " + y);
}

let down = false;
canvas.addEventListener("pointerdown", (e) => {
  e.preventDefault();
  canvas.setPointerCapture(e.pointerId);
  down = true;
  touch(0, e);
});
canvas.addEventListener("pointermove", (e) => {
  if (down) touch(2, e);
});
for (const type of ["pointerup", "pointercancel"]) {
  canvas.addEventListener(type, (e) => {
    if (!down) return;
    down = false;
    touch(1, e);
  });
}
keys.addEventListener("input", () => add("text " + keys.value.replaceAll("\n", " ")));
keys.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    add("enter");
  }
});
document.getElementById("back").addEventListener("click", () => add("key 4"));
document.getElementById("theme").addEventListener("click", () => {
  dark = !dark;
  add("dark " + (dark ? 1 : 0));
});
document.getElementById("restart").addEventListener("click", restart);

if (!/^[a-z0-9-]+$/.test(name)) {
  status.textContent = "no such app";
} else {
  try {
    const [wasm, ...fonts] = await Promise.all(
      ["./apps/" + name + ".wasm", ...Object.values(FONTS).map((f) => "./apps/fonts/" + f)].map(async (url) => {
        const res = await fetch(url);
        if (!res.ok) throw new Error(url + ": HTTP " + res.status);
        return new Uint8Array(await res.arrayBuffer());
      }),
    );
    fontLines = Object.keys(FONTS).map((weight, i) => "font " + weight + " " + base64(fonts[i]));
    app = await WebAssembly.compile(wasm);
    document.title = "Fern app: " + name;
    status.textContent = "";
    restart();
  } catch (e) {
    status.textContent = "the app did not load: " + e.message;
  }
}
