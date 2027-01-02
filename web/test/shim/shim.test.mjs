// Unit tests for web/wasi-shim.js, the browser's preview-1 host.
//
// The shim is the page's half of running a Fern program, and it was missing
// the two things a compiler driver needs: it implemented no `fd_read` and
// reported `argc = 0`, so a guest could receive neither its input nor its
// mode. `compiler/playground_run.fern` wants exactly those — source
// on stdin, `-check` / `-interp` in argv — so the self-hosted compiler could
// not be hosted in a page no matter how it was built.
//
// Every program here is compiled by the real `fern` with `-emit
// command-module` and run through the real shim, so the test pins the contract
// between the two rather than a restatement of either.

import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import assert from "node:assert/strict";
import { before, describe, it } from "node:test";

import { runCoreWasm, trapReport } from "../../wasi-shim.js";

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");
let fernBin;
let workDir;

before(() => {
  workDir = mkdtempSync(join(tmpdir(), "fern-shim-"));
  fernBin = join(workDir, "fern");
  execFileSync("go", ["build", "-o", fernBin, "./cmd/fern"], { cwd: repoRoot });
}, { timeout: 300000 });

// compile turns Fern source into the preview-1 command module the shim runs.
function compile(name, src, flags = []) {
  const srcPath = join(workDir, `${name}.fern`);
  const outPath = join(workDir, `${name}.wasm`);
  writeFileSync(srcPath, src);
  execFileSync(
    fernBin,
    ["-target", "wasm32-wasi", "-emit", "command-module", ...flags, "-o", outPath, srcPath, join(repoRoot, "internal/stdlib")],
    { cwd: repoRoot },
  );
  return readFileSync(outPath);
}

describe("stdin", () => {
  it("reaches the guest", async () => {
    const bin = compile("echo", `import "std/io";
function main(): i32 {
  match (io.read_all_stdin()) {
    Ok(text) => { print("got:" + text); },
    Err(_) => { return 1; },
  }
  return 0;
}`);
    const r = await runCoreWasm(bin, { stdin: "hello" });
    assert.equal(r.stdout, "got:hello\n");
    assert.equal(r.exit, 0);
  });

  // A reader loops until a zero-byte read, so the buffer must not be served
  // twice: a shim that restarted it would hang the guest forever.
  it("is consumed once, then reads empty", async () => {
    const bin = compile("twice", `import "std/io";
function main(): i32 {
  let reader: Reader = io.stdin();
  match (io.read_all_bytes(reader)) {
    Ok(bytes) => {
      if (bytes.len() != 4 || bytes[0] != 111 || bytes[1] != 110 || bytes[2] != 99 || bytes[3] != 101) { return 1; }
    },
    Err(_) => { return 2; },
  }
  match (io.read_all_bytes(reader)) {
    Ok(bytes) => { if (bytes.len() != 0) { return 3; } },
    Err(_) => { return 4; },
  }
  match (reader.close()) { Err(_) => { return 5; }, Ok(_) => {} }
  return 0;
}`);
    const r = await runCoreWasm(bin, { stdin: "once" });
    assert.equal(r.stdout, "");
    assert.equal(r.exit, 0);
  });

  // Nothing passed is an immediate EOF, not a missing import: the old shim
  // trapped with "unsupported WASI call: fd_read" instead.
  it("defaults to empty rather than trapping", async () => {
    const bin = compile("empty", `import "std/io";
function main(): i32 {
  match (io.read_all_stdin()) {
    Ok(text) => { print("[" + text + "]"); },
    Err(_) => { return 1; },
  }
  return 0;
}`);
    const r = await runCoreWasm(bin);
    assert.equal(r.stdout, "[]\n");
  });

  // Bytes, not characters: a shim splitting UTF-8 by code unit would corrupt
  // any non-ASCII source the page hands the compiler.
  it("carries non-ASCII bytes intact", async () => {
    const bin = compile("utf8", `import "std/io";
function main(): i32 {
  match (io.read_all_stdin()) {
    Ok(text) => { print(text); },
    Err(_) => { return 1; },
  }
  return 0;
}`);
    const r = await runCoreWasm(bin, { stdin: "héllo — ok" });
    assert.equal(r.stdout, "héllo — ok\n");
  });
});

describe("argv", () => {
  it("reaches the guest in order", async () => {
    const bin = compile("argv", `import "std/process";
function main(): i32 {
  let n: i32 = 0;
  for a in process.arguments() {
    print(a);
    n = n + 1;
  }
  return n;
}`);
    const r = await runCoreWasm(bin, { args: ["prog.wasm", "-check", "x"] });
    assert.equal(r.stdout, "prog.wasm\n-check\nx\n");
    // The count comes back as the exit code, so args_sizes_get and args_get
    // agreeing is what makes this pass.
    assert.equal(r.exit, 3);
  });

  it("defaults to none", async () => {
    const bin = compile("noargv", `import "std/process";
function main(): i32 {
  let n: i32 = 0;
  for a in process.arguments() { n = n + 1; }
  return n;
}`);
    const r = await runCoreWasm(bin);
    assert.equal(r.exit, 0);
  });
});

describe("the exit code", () => {
  // `_start` ends in proc_exit(main()), so a plain `return` is reported. It
  // used to be dropped, and the page showed 0 for every program that did not
  // call exit() itself.
  it("is main's own return", async () => {
    const bin = compile("ret", `function main(): i32 { return 20; }`);
    assert.equal((await runCoreWasm(bin)).exit, 20);
  });

  it("stays 0 for success", async () => {
    const bin = compile("ok", `function main(): i32 { return 0; }`);
    assert.equal((await runCoreWasm(bin)).exit, 0);
  });
});

describe("a trap", () => {
  const src = `import "std/io";
import "std/process";
function pick(xs: i32[], i: i32): i32 { return xs[i] + 1; }
function outer(n: i32): i32 { return pick([1, 2], n) + 1; }
function main(): i32 { print("before"); return outer(process.arguments().len() + 8) + 1; }`;

  it("keeps the output and names the functions of a -g build", async () => {
    const r = await runCoreWasm(compile("trap", src, ["-g"]));
    assert.equal(r.exit, 134);
    assert.equal(r.stdout, "before\n");
    assert.match(r.stderr, /trap: unreachable\nbacktrace:\n(  .*\n)*  main\n$/);
    assert.doesNotMatch(r.stderr, /__fern_/);
  });

  it("gives only its cause with no -g", async () => {
    const r = await runCoreWasm(compile("trapbare", src));
    assert.equal(r.exit, 134);
    assert.match(r.stderr, /trap: unreachable\n$/);
  });

  it("reads the frames of each browser", () => {
    const stacks = {
      v8: "RuntimeError: unreachable\n    at __fern_abort_arr (wasm://wasm/68:wasm-function[4]:0x267)\n    at pick (wasm://wasm/68:wasm-function[53]:0x12ef)\n    at wasm://wasm/68:wasm-function[54]:0x131a\n    at runCoreWasm (http://localhost/wasm/wasi-shim.js:3:24)",
      safari: "<?>.wasm-function[__fern_abort_arr]@[wasm code]\n<?>.wasm-function[pick]@[wasm code]\n<?>.wasm-function[54]@[wasm code]\nrunCoreWasm@http://localhost/wasi-shim.js:3:24",
      firefox: "__fern_abort_arr@http://localhost/wasi-shim.js line 9 > WebAssembly.instantiate:wasm-function[4]:0x267\npick@http://localhost/wasi-shim.js line 9 > WebAssembly.instantiate:wasm-function[53]:0x12ef\nrunCoreWasm@http://localhost/wasi-shim.js:3:24",
    };
    for (const [browser, stack] of Object.entries(stacks)) {
      const e = new WebAssembly.RuntimeError("unreachable");
      e.stack = stack;
      assert.equal(trapReport(e), "trap: unreachable\nbacktrace:\n  pick\n", browser);
    }
  });

  it("is not every error", () => {
    assert.equal(trapReport(new Error("unsupported WASI call")), "");
  });
});

// The page has no filesystem, so no preopened directory: a path resolves
// against a descriptor that does not exist, and filesystem.read fails as it does
// under a host given no --dir rather than trapping.
describe("a path", () => {
  it("opens to EBADF", async () => {
    const bin = compile("nofs", `import "std/filesystem";
function main(): i32 {
  match (filesystem.read("/etc/hostname")) {
    Ok(_) => { return 1; },
    Err(_) => { return 7; },
  }
  return 0;
}`);
    assert.equal((await runCoreWasm(bin)).exit, 7);
  });
});

describe("the streams", () => {
  it("stay separate", async () => {
    const bin = compile("streams", `function main(): i32 {
  print("out");
  eprint("err");
  return 0;
}`);
    const r = await runCoreWasm(bin);
    assert.equal(r.stdout, "out\n");
    assert.equal(r.stderr, "err\n");
  });
});

// The page's own compiler, built as web/build.sh builds it, run through the
// shim as the page runs it.
describe("the playground compiler", () => {
  let playground;
  before(() => {
    const outPath = join(workDir, "playground.wasm");
    execFileSync(
      fernBin,
      ["-target", "wasm32-wasi", "-emit", "core-module", "-embed", "internal/stdlib", "-o", outPath,
        join(repoRoot, "compiler/playground_run.fern"), join(repoRoot, "internal/stdlib")],
      { cwd: repoRoot },
    );
    playground = readFileSync(outPath);
  }, { timeout: 600000 });

  it("interprets a stdlib import", async () => {
    const r = await runCoreWasm(playground, {
      stdin: `import "std/i64";
function main(): i32 {
  print("hi");
  return 0;
}`,
      args: ["playground", "-interp"],
    });
    assert.equal(r.stderr, "");
    assert.equal(r.stdout, "hi\n");
    assert.equal(r.exit, 0);
  });

  // -source-bytes N takes the first N bytes of stdin as the source and leaves
  // the rest for the program, and the arguments after `--` follow the
  // program's name in its argv.
  const echoInput = `import "std/io";
import "std/process";
function main(): i32 {
  let argv: string[] = process.arguments();
  match (io.read_input("-")) {
    Ok(text) => {
      print(argv.len().to_string() + " " + argv[0] + " " + argv[1] + " [" + text + "]");
      return 0;
    },
    Err(_) => { return 2; }
  }
}`;

  it("gives the interpreted program its arguments and the rest of stdin", async () => {
    const n = Buffer.byteLength(echoInput);
    const r = await runCoreWasm(playground, {
      stdin: echoInput + "fern\nfrond\n",
      args: ["playground", "-interp", "-source-bytes", String(n), "--", "-x"],
    });
    assert.equal(r.stderr, "");
    assert.equal(r.stdout, "2 main -x [fern\nfrond\n]\n");
    assert.equal(r.exit, 0);
  });

  it("refuses a source shorter than -source-bytes", async () => {
    const n = Buffer.byteLength(echoInput) + 10;
    const r = await runCoreWasm(playground, {
      stdin: echoInput,
      args: ["playground", "-interp", "-source-bytes", String(n)],
    });
    assert.equal(r.stderr, `fern: stdin ended before -source-bytes ${n} bytes of source\n`);
    assert.equal(r.exit, 1);
  });

  it("refuses a -source-bytes value that is not a byte count", async () => {
    const r = await runCoreWasm(playground, {
      stdin: echoInput,
      args: ["playground", "-interp", "-source-bytes", "-3"],
    });
    assert.equal(r.stderr, "fern: -source-bytes needs a byte count of zero or more\n");
    assert.equal(r.exit, 1);
  });

  // The page's language server: one session per question, framed as an
  // editor frames it, answered from the embedded stdlib.
  it("answers a language-server session", async () => {
    const uri = "file:///playground.fern";
    const text = `import "std/i32";
function main(): i32 {
  let n: i32 = "s";
  return n.abs();
}`;
    const msgs = [
      { id: 1, method: "initialize", params: {} },
      { method: "textDocument/didOpen", params: { textDocument: { uri, languageId: "fern", version: 1, text } } },
      { id: 2, method: "textDocument/hover", params: { textDocument: { uri }, position: { line: 3, character: 12 } } },
      { id: 3, method: "shutdown" },
      { method: "exit" },
    ];
    const stdin = msgs.map((m) => {
      const body = JSON.stringify({ jsonrpc: "2.0", ...m });
      return `Content-Length: ${Buffer.byteLength(body)}\r\n\r\n${body}`;
    }).join("");
    const r = await runCoreWasm(playground, { stdin, args: ["playground", "-lsp"] });
    assert.equal(r.stderr, "");
    assert.equal(r.exit, 0);
    const bodies = r.stdout.split(/Content-Length: \d+\r\n\r\n/).filter(Boolean).map((b) => JSON.parse(b));
    const published = bodies.find((b) => b.method === "textDocument/publishDiagnostics");
    assert.deepEqual(published.params.diagnostics.map((d) => [d.code, d.range.start.line]), [["E003", 2]]);
    const hover = bodies.find((b) => b.id === 2);
    // The signature, then the declaration's doc comment.
    const value = hover.result.contents.value;
    assert.ok(value.startsWith("```fern\n(method on i32) function abs(): i32\n```\n\n"), value);
    assert.match(value, /absolute value/);
  });
});
