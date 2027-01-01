// web/wasi-shim.js — a tiny WASI preview-1 host, just enough to run
// the core modules the Fern wasm backend emits for the wasi:cli/run
// world directly in a browser.
//
// The playground runs two kinds of module through it: the self-host
// compiler itself (web/playground.wasm, a command module that reads a
// program on stdin and writes its output to stdout), and the programs
// that compiler emits for the "Run (wasm)" button — raw preview-1 core
// command modules (an exported `_start` + `memory`, classic
// `wasi_snapshot_preview1` imports). Because we own the emitter we
// know the exact, small import surface the modules reach for — stdio,
// process exit, and the clock / random helpers — so a hand-written
// host is ~a screen of code with no jco, no Component Model
// transpile, no CDN, and no Node `fs` dependency (which is what broke
// the earlier in-browser jco attempt).
//
// This is a playground host, not a general WASI runtime: anything we
// haven't implemented traps with a clear "unsupported WASI call"
// message rather than silently misbehaving.

// ExitSignal unwinds the `_start` call when the guest invokes
// proc_exit. We can't return normally from inside a wasm call to
// abort it, so proc_exit throws this and runCoreWasm catches it.
class ExitSignal {
  constructor(code) {
    this.code = code;
  }
}

// The exit code of a program that a trap stops, as wasmtime gives it.
const TRAP_EXIT = 134;

// trapReport is the text for a trap: its cause, and the functions of the
// program that were open, with the innermost one first. A module has their
// names only after a build with -g. It is "" for an error that is not a trap.
// A browser reports a stack overflow as a RangeError or an InternalError.
export function trapReport(e) {
  if (!(e instanceof WebAssembly.RuntimeError) && !/call stack|recursion/.test(e.message)) return "";
  const calls = trapCalls(e.stack ?? "");
  return "trap: " + e.message + "\n" + (calls.length ? "backtrace:\n" + calls.map((name) => "  " + name + "\n").join("") : "");
}

// The frame of a named function in V8, Safari and Firefox, in that order.
const WASM_FRAMES = [/^\s*at (?:async )?(.+) \(wasm:/, /wasm-function\[(\D.*)\]@/, /^([^@]+)@.*:wasm-function\[/];

// The names of the functions of the Fern runtime start with "__fern_".
function trapCalls(stack) {
  return stack
    .split("\n")
    .map((line) => WASM_FRAMES.map((frame) => line.match(frame)).find((m) => m)?.[1])
    .filter((name) => name && !name.startsWith("__fern_") && !name.startsWith("wasm-function["));
}

// runCoreWasm instantiates a preview-1 core module and runs its
// `_start`, returning the captured stdout / stderr and the exit code.
//
// `module` is the module's bytes, or a compiled WebAssembly.Module for
// a module run many times (the compiler is compiled once at boot and
// instantiated afresh per run, so nothing one run leaves behind reaches
// the next). `opts.stdin` is the guest's standard input, read once and
// then at EOF; `opts.args` is its full argv, argv[0] included, the way
// a process receives one. Both default to empty. A guest that wants
// neither never calls fd_read or args_get, so passing nothing keeps
// the old behaviour exactly.
//
// stdout comes back twice: `stdout` decoded as text, and `stdoutBytes`
// as written, for a guest whose output is a binary — a compiler
// writing a wasm module. stderr is text.
//
// The exit code is the guest's own: the emitted `_start` ends in
// proc_exit(main()), so a program that returns 20 reports 20 without
// having to call exit() itself. A trap gives 134, and its report comes after
// the stderr of the guest.
//
// A guest can also stay up and wait for its input, where `canSuspend` is
// true. `opts.read` is then an async function that gives the next bytes of
// stdin, or null at the end. The guest waits in fd_read until the promise
// settles. `opts.onStdout` and `opts.onStderr` get each write when it
// occurs, as bytes, and the result then holds only the report of a trap.
export const canSuspend = typeof WebAssembly.Suspending === "function" && typeof WebAssembly.promising === "function";

export async function runCoreWasm(module, opts = {}) {
  const stdoutChunks = [];
  const stderrChunks = [];
  let exitCode = 0;
  let memory = null;

  const encoder = new TextEncoder();
  let stdin = encoder.encode(opts.stdin ?? "");
  let stdinPos = 0;
  const waits = typeof opts.read === "function";
  if (waits && !canSuspend) throw new Error("this browser cannot make a guest wait for its input");
  let stdinEnded = !waits;
  const argv = opts.args ?? [];

  const decoder = new TextDecoder();
  // memory.buffer detaches whenever the guest grows linear memory, so
  // build fresh views per call rather than caching them.
  const view = () => new DataView(memory.buffer);
  const bytesAt = (ptr, len) => new Uint8Array(memory.buffer, ptr, len);

  // fd_write: gather the iovec array (pairs of i32 ptr,len) and append
  // the bytes to stdout (fd 1) or stderr (fd 2). Copied out: the guest
  // may grow its memory later, which detaches the view the bytes were
  // read through. Writes the total byte count back to nwrittenPtr and
  // reports success.
  function fdWrite(fd, iovsPtr, iovsCount, nwrittenPtr) {
    const dv = view();
    const sink = fd === 2 ? stderrChunks : stdoutChunks;
    const live = fd === 2 ? opts.onStderr : opts.onStdout;
    let written = 0;
    for (let i = 0; i < iovsCount; i++) {
      const base = dv.getUint32(iovsPtr + i * 8, true);
      const len = dv.getUint32(iovsPtr + i * 8 + 4, true);
      if (len > 0 && live) live(bytesAt(base, len).slice());
      else if (len > 0) sink.push(bytesAt(base, len).slice());
      written += len;
    }
    dv.setUint32(nwrittenPtr, written, true);
    return 0;
  }

  // fd_read: fill the iovec array from the remaining stdin, write the
  // byte count to nreadPtr and report success. A short read is a
  // legitimate answer under preview-1, and 0 bytes is how EOF is
  // spelled — a reader loops until it sees one — so the guest gets the
  // whole buffer on the first call and 0 on every call after.
  //
  // Only fd 0 exists here. Anything else is EBADF (8) rather than an
  // empty read, which a guest would take for a valid empty file.
  function fdRead(fd, iovsPtr, iovsCount, nreadPtr) {
    if (fd !== 0) return 8;
    const dv = view();
    let read = 0;
    for (let i = 0; i < iovsCount; i++) {
      const base = dv.getUint32(iovsPtr + i * 8, true);
      const len = dv.getUint32(iovsPtr + i * 8 + 4, true);
      const n = Math.min(len, stdin.length - stdinPos);
      if (n <= 0) break;
      bytesAt(base, n).set(stdin.subarray(stdinPos, stdinPos + n));
      stdinPos += n;
      read += n;
    }
    dv.setUint32(nreadPtr, read, true);
    return 0;
  }

  // fd_read of a guest that waits: with no bytes left, it takes the next
  // bytes of opts.read first. It gives a promise only then, so a read of
  // bytes that are here does not suspend the guest.
  function fdReadWaiting(fd, iovsPtr, iovsCount, nreadPtr) {
    if (fd !== 0 || stdinEnded || stdinPos < stdin.length) return fdRead(fd, iovsPtr, iovsCount, nreadPtr);
    return opts.read().then((next) => {
      if (next === null) stdinEnded = true;
      else {
        stdin = next;
        stdinPos = 0;
      }
      return fdReadWaiting(fd, iovsPtr, iovsCount, nreadPtr);
    });
  }

  const preview1 = {
    fd_write: fdWrite,
    fd_read: waits ? new WebAssembly.Suspending(fdReadWaiting) : fdRead,
    proc_exit(code) {
      throw new ExitSignal(code >>> 0);
    },
    random_get(buf, len) {
      crypto.getRandomValues(bytesAt(buf, len));
      return 0;
    },
    clock_time_get(clockId, _precision, timePtr) {
      // clockId 0 = realtime (ns since epoch), 1 = monotonic.
      const ns =
        clockId === 0
          ? BigInt(Date.now()) * 1000000n
          : BigInt(Math.round(performance.now() * 1e6));
      view().setBigUint64(timePtr, ns, true);
      return 0;
    },
    // argv comes from the caller; the guest sees exactly what it passed,
    // argv[0] included. The two calls must agree: args_sizes_get is how
    // the guest sizes the buffers args_get then writes into, so both
    // count the same NUL terminators.
    args_sizes_get(argcPtr, argvBufSizePtr) {
      const dv = view();
      dv.setUint32(argcPtr, argv.length, true);
      let bufSize = 0;
      for (const a of argv) bufSize += encoder.encode(a).length + 1;
      dv.setUint32(argvBufSizePtr, bufSize, true);
      return 0;
    },
    args_get(argvPtr, argvBufPtr) {
      const dv = view();
      let at = argvBufPtr;
      for (let i = 0; i < argv.length; i++) {
        dv.setUint32(argvPtr + i * 4, at, true);
        const b = encoder.encode(argv[i]);
        bytesAt(at, b.length).set(b);
        at += b.length;
        dv.setUint8(at, 0);
        at += 1;
      }
      return 0;
    },
    environ_sizes_get(countPtr, bufSizePtr) {
      const dv = view();
      dv.setUint32(countPtr, 0, true);
      dv.setUint32(bufSizePtr, 0, true);
      return 0;
    },
    environ_get() {
      return 0;
    },
    fd_close() {
      return 0;
    },
    // There is no filesystem and so no preopened directory: every path is
    // relative to a directory fd that does not exist, which is EBADF (8). A
    // guest's read_file then fails as it would under a host given no --dir.
    path_open() {
      return 8;
    },
    path_filestat_get() {
      return 8;
    },
    sched_yield() {
      return 0;
    },
  };

  // Any preview-1 import the module declares that we haven't
  // implemented resolves to a function that traps with the missing
  // name, so the playground surfaces *which* syscall a program needs
  // instead of a cryptic LinkError at instantiate time.
  const wasiNamespace = new Proxy(preview1, {
    get(target, name) {
      if (name in target) return target[name];
      if (typeof name !== "string") return undefined;
      return () => {
        throw new Error("unsupported WASI call: wasi_snapshot_preview1." + name);
      };
    },
  });

  const imports = { wasi_snapshot_preview1: wasiNamespace };
  const instance =
    module instanceof WebAssembly.Module
      ? await WebAssembly.instantiate(module, imports)
      : (await WebAssembly.instantiate(module, imports)).instance;

  memory = instance.exports.memory;
  if (!memory) throw new Error("module has no exported `memory`");
  const start = instance.exports._start;
  if (typeof start !== "function") {
    throw new Error("module has no `_start` export");
  }

  try {
    if (waits) await WebAssembly.promising(start)();
    else start();
  } catch (e) {
    if (e instanceof ExitSignal) {
      exitCode = e.code & 0xff;
    } else {
      const report = trapReport(e);
      if (!report) throw e;
      exitCode = TRAP_EXIT;
      stderrChunks.push(encoder.encode(report));
    }
  }

  const stdoutBytes = concatChunks(stdoutChunks);
  return {
    stdout: decoder.decode(stdoutBytes),
    stdoutBytes,
    stderr: decoder.decode(concatChunks(stderrChunks)),
    exit: exitCode,
  };
}

function concatChunks(chunks) {
  let total = 0;
  for (const c of chunks) total += c.length;
  const out = new Uint8Array(total);
  let off = 0;
  for (const c of chunks) {
    out.set(c, off);
    off += c.length;
  }
  return out;
}
