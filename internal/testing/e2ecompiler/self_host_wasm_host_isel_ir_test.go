package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const wasmWriteSomeSrc = `import "std/i64";
import "std/io";

function main(): i32 {
    match (io.stderr().write_some("ok\n")) {
        Err(_) => { return 1; },
        Ok(n) => { if (n != 3 as i64) { return 2; } }
    }
    match (io.stderr().write_some("")) {
        Err(_) => { return 3; },
        Ok(n) => { if (n != 0 as i64) { return 4; } }
    }
    return 0;
}
`

const wasmHandleFlagsSrc = `import "std/io";

function main(): i32 {
    match (io.stdout().flags()) {
        Err(_) => { return 1; },
        Ok(f) => {
            if ((f & 2 as i64) == 0 as i64) { return 2; }
            if ((f & 4 as i64) != 0 as i64) { return 3; }
        }
    }
    match (io.stdin().flags()) {
        Err(_) => { return 4; },
        Ok(f) => { if ((f & 1 as i64) == 0 as i64) { return 5; } }
    }
    return 0;
}
`

const wasmStoreU8Src = `function main(): i32 {
  unsafe {
      let p: usize = __alloc(8);
      __store_u8(p, 104);
      __store_u8(p + 1, 361);
      __raw_store8(p, 2, 106);
      if (__load_u8(p) != 104 || __load_u8(p + 1) != 105 || __raw_load8(p, 2) != 106) { return 1; }
      __free(p, 8);
      return 0;
  }
}
`

func emitCoreModule(t *testing.T, c *strictCLI, src string) string {
	t.Helper()
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(mainPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "main.wasm")
	cmd := runX86_64Bin(c.runner, c.bin, "-target", "wasm32-wasi", "-emit", "core-module", "-o", out, mainPath, c.stdlib)
	cmd.Env = childEnv()
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, b)
	}
	return out
}

func TestSelfHostWasmHostIselIR(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH")
	}
	cli := newStrictRuntimeCLI(t)
	for _, c := range []struct{ name, src, stderr string }{
		{"write-some", wasmWriteSomeSrc, "ok\n"},
		{"handle-flags", wasmHandleFlagsSrc, ""},
		{"store-u8", wasmStoreU8Src, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			stderr, exit := runWasmCensus(t, emitCoreModule(t, cli, c.src))
			if exit != 0 || stderr != c.stderr {
				t.Fatalf("core module: exit %d, stderr %q; want 0, %q", exit, stderr, c.stderr)
			}
			if code, _ := runWasm(t, cli.emit(t, "wasm32-wasi", c.src)); code != 0 {
				t.Fatalf("WAT: exit %d, want 0", code)
			}
		})
	}
}

func TestSelfHostWatbinUndefinedReference(t *testing.T) {
	runWatbinRejections(t, []watbinRejection{
		{"defined", `(module (func $g) (func $f (call $g)))`, ""},
		{"undefined-call", `(module (func $f (call $g)))`, "watbin: reference to undefined $g\n"},
		{"undefined-global", `(module (func $f (result i32) (global.get $base)))`, "watbin: reference to undefined $base\n"},
	})
}

// A number or a hex escape that is not well formed stops the build, so a bad
// immediate cannot encode as a different value.
func TestSelfHostWatbinBadNumbers(t *testing.T) {
	runWatbinRejections(t, []watbinRejection{
		{"i32-unsigned-range", `(module (func $f (result i32) (i32.const 0xFFFF_FFFF)))`, ""},
		{"i32-negative", `(module (func $f (result i32) (i32.const -2147483648)))`, ""},
		{"i64-extremes", `(module (func $f (result i64) (i64.const -9223372036854775808)) (func $g (result i64) (i64.const 0xFFFFFFFFFFFFFFFF)))`, ""},
		{"data-escape", `(module (memory 1) (data (i32.const 0) \"\\0a\\ff\"))`, ""},
		{"letter-in-decimal", `(module (func $f (result i32) (i32.const 1a)))`, "watbin: bad integer \"1a\"\n"},
		{"trailing-junk", `(module (func $f (result i32) (i32.const 12z)))`, "watbin: bad integer \"12z\"\n"},
		{"no-digits", `(module (func $f (result i32) (i32.const 0x)))`, "watbin: bad integer \"0x\"\n"},
		{"i32-overflow", `(module (func $f (result i32) (i32.const 4294967296)))`, "watbin: bad integer \"4294967296\"\n"},
		{"i64-overflow", `(module (func $f (result i64) (i64.const 18446744073709551616)))`, "watbin: bad integer \"18446744073709551616\"\n"},
		{"bad-data-escape", `(module (memory 1) (data (i32.const 0) \"\\zz\"))`, "watbin: bad hex escape in "},
	})
}

type watbinRejection struct{ name, wat, stderr string }

func runWatbinRejections(t *testing.T, cases []watbinRejection) {
	t.Helper()
	cli := newStrictCLI(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			proj := t.TempDir()
			copySelfHostDriver(t, proj, "watbin.fern")
			src := "import \"./watbin\";\nfunction main(): i32 {\n    let b: i32[] = watbin.wat_to_binary(\"" + c.wat + "\");\n    return 0;\n}\n"
			asm, diags, err := cli.tryEmitIn(t, proj, "x86-64-linux", src)
			if err != nil {
				t.Fatalf("compile: %v\n%s", err, diags)
			}
			bin := buildBin(t, cli.gcc, t.TempDir(), "watbin", asm)
			stderr, exit := runWithStdin(t, cli.runner, bin, nil)
			want := 0
			if c.stderr != "" {
				want = 1
			}
			if exit != want || !strings.Contains(stderr, c.stderr) || (c.stderr == "" && stderr != "") {
				t.Fatalf("exit %d, stderr %q; want %d, %q", exit, stderr, want, c.stderr)
			}
		})
	}
}
