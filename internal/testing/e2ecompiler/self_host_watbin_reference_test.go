package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func wasmToolsParse(t *testing.T, wasmtools, watPath, out string) ([]byte, string) {
	t.Helper()
	msg, err := exec.Command(wasmtools, "parse", watPath, "-o", out).CombinedOutput()
	if err != nil {
		return nil, string(msg)
	}
	return stripCustom(t, wasmtools, out), ""
}

// stripCustom removes the custom sections: the text has names, and the
// compiler adds a section of its own.
func stripCustom(t *testing.T, wasmtools, path string) []byte {
	t.Helper()
	out, err := exec.Command(wasmtools, "strip", "-a", path).Output()
	if err != nil {
		t.Fatalf("strip %s: %v", path, err)
	}
	return out
}

// watbinNames gives each name that an instruction of watbin.fern can have:
// each full name in the source, and each verb there with each type.
func watbinNames(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("compiler/watbin.fern"))
	if err != nil {
		t.Fatal(err)
	}
	types := strings.Fields("i32 i64 f32 f64 v128 i8x16 i16x8 i32x4 i64x2 f32x4 f64x2")
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([a-z][a-z0-9_.]*)"`).FindAllSubmatch(src, -1) {
		name := string(m[1])
		if strings.Contains(name, ".") {
			seen[name] = true
			continue
		}
		for _, ty := range types {
			seen[ty+"."+name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// watbinOperands gives the immediates of the instruction `name`.
func watbinOperands(name string) []string {
	switch {
	case strings.HasSuffix(name, ".const"):
		return []string{" 0", " 1", " -1", " 63", " 64", " -64", " -65", " 2147483647", " -2147483648"}
	case strings.HasPrefix(name, "local."):
		return []string{" 0", " 129"}
	case strings.HasPrefix(name, "global."):
		return []string{" $g", " $k"}
	case name == "i8x16.shuffle":
		return []string{" 0 1 2 3 4 5 6 7 8 9 10 11 12 13 14 31"}
	case strings.Contains(name, "_lane"):
		return []string{" 0", " 1"}
	case strings.Contains(name, ".load"), strings.Contains(name, ".store"), strings.Contains(name, ".rmw"):
		return []string{"", " offset=8", " offset=70000"}
	}
	return []string{""}
}

const watbinRawDriver = `
import "std/io";
import "./watbin";
function main(): i32 {
  let bytes: u8[] = [];
  match (io.read_all_stdin()) {
    Ok(text) => { for b in watbin.wat_to_binary(text) { bytes = bytes.append(b as u8); } },
    Err(_) => { return 253; },
  }
  match (io.stdout().write_bytes(bytes[:])) { Ok(_) => { return 0; }, Err(_) => { return 252; } }
}
`

// A mistake in an opcode can give a module that is valid and does another
// operation, so each instruction has a comparison with the reference encoder.
func TestSelfHostWatbinInstructionsMatchWasmTools(t *testing.T) {
	wasmtools, err := exec.LookPath("wasm-tools")
	if err != nil {
		t.Skip("wasm-tools not on PATH; skipping the comparison of watbin")
	}
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "watbin.fern")
	if err := os.WriteFile(filepath.Join(dir, "watbin_raw.fern"), []byte(watbinRawDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "watbin_raw.fern", "watbin_raw")
	watPath, wasmPath := filepath.Join(dir, "m.wat"), filepath.Join(dir, "m.wasm")

	module := func(instr string) string {
		return fmt.Sprintf("(module\n  (type $s (func (param i32) (result i32)))\n  (import \"m\" \"f\" (func $f (param i32) (result i32)))\n  (memory 1 9)\n  (global $g (mut i64) (i64.const 7))\n  (global $k i32 (i32.const 9))\n  (func $main (param i32) (result i32)\n    (local i32 i64 i64)\n    %s\n  )\n  (func $twin (param i64)\n  )\n  (export \"main\" (func $main)))\n", instr)
	}
	compare := func(instr string) bool {
		t.Helper()
		wat := module(instr)
		cmd := runX86_64Bin(runner, bin)
		cmd.Stdin = strings.NewReader(wat)
		got, err := cmd.Output()
		if err != nil {
			if _, refused := err.(*exec.ExitError); !refused {
				t.Fatalf("%s: %v", instr, err)
			}
			return false
		}
		if err := os.WriteFile(watPath, []byte(wat), 0o644); err != nil {
			t.Fatal(err)
		}
		want, why := wasmToolsParse(t, wasmtools, watPath, wasmPath)
		if want == nil {
			t.Errorf("%s: watbin encodes it, and wasm-tools refuses it: %s", instr, why)
		} else if !bytes.Equal(got, want) {
			t.Errorf("%s: watbin gives\n% x\nand wasm-tools gives\n% x", instr, got, want)
		}
		return true
	}

	encoded := 0
	for _, name := range watbinNames(t) {
		for _, operands := range watbinOperands(name) {
			if compare(name + operands) {
				encoded++
			}
		}
	}
	t.Logf("%d instructions compared", encoded)
	if encoded < 400 {
		t.Errorf("only %d instructions were compared", encoded)
	}
	for _, instr := range []string{
		"unreachable", "return", "drop", "(drop (select (i32.const 1) (i32.const 2) (local.get 0)))", "call $f", "return_call $f",
		"call_indirect (type $s)", "return_call_indirect (type $s)",
		"block\n br 0\n end", "loop (result i32)\n br_if 1\n end", "if (result i64)\n br_table 0 1 0\n else\n end",
		"(block $a (loop $b (br_if $a (i32.eqz (local.get 0))) (br $b)))",
		"(if (result i32) (local.get 0) (then (i32.const 1)) (else (call $f (local.get 0))))",
		"(memory.copy (local.get 0) (i32.const 8) (i32.const 300))", "(drop (memory.grow (memory.size)))",
		"(i64.store offset=8 (local.get 0) (global.get $g))", "(v128.store offset=16 (local.get 0) (v128.load (local.get 0)))",
	} {
		if !compare(instr) {
			t.Errorf("watbin refuses %q", instr)
		}
	}
}

func TestSelfHostWasmModulesMatchWasmTools(t *testing.T) {
	wasmtools, err := exec.LookPath("wasm-tools")
	if err != nil {
		t.Skip("wasm-tools not on PATH; skipping the comparison of modules")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	for _, name := range []string{
		"aes_test", "aac_kernel_test", "array_hof_test", "array_vector_test", "digest_sha224_test", "float_exp2_exp10_test",
		"http_body_test", "i64_test", "json_value_ownership_test", "map_verbs_test", "regex_syntax_test", "string_trim_test",
		"time_instant_test", "u64_roots_test",
	} {
		t.Run(name, func(t *testing.T) {
			src := e2eharness.RepoPath("tests/stdlib/" + name + ".fern")
			emit := func(form string) string {
				out := filepath.Join(dir, name+"."+form)
				if msg, err := exec.Command(cli, "-target", "wasm32-wasi", "-emit", form, "-o", out, src, stdlib).CombinedOutput(); err != nil {
					t.Fatalf("-emit %s: %v\n%s", form, err, msg)
				}
				return out
			}
			want, why := wasmToolsParse(t, wasmtools, emit("asm"), filepath.Join(dir, name+".ref"))
			if want == nil {
				t.Fatalf("wasm-tools refuses the text: %s", why)
			}
			if got := stripCustom(t, wasmtools, emit("core-module")); !bytes.Equal(got, want) {
				t.Errorf("the module has %d bytes, and wasm-tools gives %d other bytes for its text", len(got), len(want))
			}
		})
	}
}
