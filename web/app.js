// Shows an app of std/android/ui on a canvas.
//
// apps/NAME.wasm is the app as a WASI command (std/android/ui/web): it
// replays the events of stdin and writes the last frame to stdout. The
// command keeps no state, so this page keeps the list of the events and
// runs the command again with the full list after each new event.
import { runCoreWasm } from "./wasi-shim.js";

// The size of the window in dp.
const DP_W = 360;
const DP_H = 640;
// The longest time between two events that the app sees. A longer wait
// costs a frame for each tick of the app.
const MAX_WAIT_MS = 5000;
// When to draw again after an event, so that an animation comes to its end.
const SETTLE_MS = [80, 200, 400, 700];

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

const density = Math.min(3, Math.max(1, Math.round(window.devicePixelRatio || 1)));
const width = DP_W * density;
const height = DP_H * density;
canvas.width = width;
canvas.height = height;

let app = null;
// The lines of stdin that give the app its fonts.
let fontLines = [];
let events = [];
let lastEventAt = 0;
let dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
let running = false;
let again = false;
let settleTimers = [];
// The number of the keyboard notes of the last run.
let keyboardsShown = 0;

function wait(now) {
  return Math.min(MAX_WAIT_MS, Math.max(0, Math.round(now - lastEventAt)));
}

// Adds an event at the time now, and draws.
function add(line) {
  const now = performance.now();
  if (events.length > 0) events.push("after " + wait(now));
  events.push(line);
  lastEventAt = now;
  draw();
  for (const t of settleTimers) clearTimeout(t);
  settleTimers = SETTLE_MS.map((ms) => setTimeout(draw, ms));
}

function restart() {
  events = [];
  keyboardsShown = 0;
  closed.hidden = true;
  if (dark) add("dark 1");
  else draw();
}

async function draw() {
  if (!app) return;
  if (running) {
    again = true;
    return;
  }
  running = true;
  try {
    do {
      again = false;
      const lines = ["window " + width + " " + height + " " + density, ...fontLines, ...events];
      if (events.length > 0) lines.push("after " + wait(performance.now()));
      const run = await runCoreWasm(app, { stdin: lines.join("\n") });
      if (run.exit !== 0 || run.stdoutBytes.length !== width * height * 4) {
        status.textContent = "the app failed: " + (run.stderr.trim().split("\n").pop() || "exit " + run.exit);
        return;
      }
      const b = run.stdoutBytes;
      ctx.putImageData(new ImageData(new Uint8ClampedArray(b.buffer, b.byteOffset, b.length), width, height), 0, 0);
      told(run.stderr);
    } while (again);
  } finally {
    running = false;
  }
}

// Does what the app asked of the device: the keyboard, the end of the app,
// and the text for an accessibility service.
function told(stderr) {
  let keyboard = null;
  let shown = 0;
  let finished = false;
  let said = "";
  for (const line of stderr.split("\n")) {
    if (line === "calls finish") finished = true;
    else if (line === "calls no keyboard") keyboard = null;
    else if (line.startsWith("calls keyboard ")) {
      keyboard = line.slice(15).replaceAll("↵", " ");
      shown += 1;
    }
    else if (line.startsWith("spoken ")) said = line.slice(7);
  }
  closed.hidden = !finished;
  if (keyboard === null) {
    if (document.activeElement === keys) keys.blur();
  } else {
    // The app gives the text of the field when it shows the keyboard, not
    // after each key. So the text of a note is for the input only when the
    // note is new.
    if (shown !== keyboardsShown) keys.value = keyboard;
    if (document.activeElement !== keys) keys.focus({ preventScroll: true });
  }
  keyboardsShown = shown;
  const text = said.split("\t").join(". ");
  if (spoken.textContent !== text) spoken.textContent = text;
}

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
