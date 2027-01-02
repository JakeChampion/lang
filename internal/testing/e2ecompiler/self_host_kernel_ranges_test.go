package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// kernelRanges has calls of the bounded intrinsics with a range or a size that
// is not in their arrays. A call stops with the message abort. Where abort is
// empty, the kernel keeps to what its arrays hold and the call gives want.
var kernelRanges = []struct {
	call, abort string
	want        int
}{
	{"__aes_expand_key(u)[0] as i32", "slice range out of bounds", 0},
	{"__aes_ctr32(u, u, big)[0] as i32", "slice range out of bounds", 0},
	{"__aes_dec_blocks(u, big)[0] as i32", "slice range out of bounds", 0},
	{"__ghash(u, u, big)[0] as i32", "slice range out of bounds", 0},
	{"__sha1_hw_blocks(u, big)[0] as i32", "array index out of range", 0},
	{"__sha1x8_hw_blocks(u, big)[0] as i32", "array index out of range", 0},
	{"__sha256_hw_blocks(u, big)[0] as i32", "array index out of range", 0},
	{"__sha256x8_hw_blocks(u, big)[0] as i32", "array index out of range", 0},
	{"__sha256_hw_digest_block(__alloc_u8(4), u)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_xor_into(u, big, __alloc_u8(4), 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_xor_into(big, big, __alloc_u8(4), 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_xor_into(big, u, __alloc_u8(400000), 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_xor_into(big, big, __alloc_u8(400000), -400000, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__poly1305_blocks(__alloc_u8(4), big, 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__poly1305_blocks(__alloc_u8(400), u, 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__poly1305_blocks(__alloc_u8(400), big, -400000, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__mont_mul(L1, L1, L9)[0] as i32", "slice range out of bounds", 0},
	{"__mont_mul(L9, L1, L9)[0] as i32", "slice range out of bounds", 0},
	{"__mont_mul(L1, L9, L9)[0] as i32", "slice range out of bounds", 0},
	{"__mont_mul(L9, L9, L1)[0] as i32", "slice range out of bounds", 0},
	{"__mont_mul(L0, L0, L0).len()", "slice range out of bounds", 0},
	{"__scrypt_block_mix(__alloc_i64(4), 0, 0, 100000, 8)[0] as i32", "slice range out of bounds", 0},
	{"__scrypt_block_mix(__alloc_i64(4), 0, 100000, 0, 8)[0] as i32", "slice range out of bounds", 0},
	{"__scrypt_block_mix(__alloc_i64(4), -100000, 0, 0, 8)[0] as i32", "slice range out of bounds", 0},
	{"__scrypt_block_mix(__alloc_i64(4), 0, 0, 0, 100000)[0] as i32", "slice range out of bounds", 0},
	{"__half_rows(u, u, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__half_rows(big, u, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__half_rows(u, u, -1, 1000).len()", "slice range out of bounds", 0},
	{"__half_rows(big, big, 65536, 65536).len()", "slice range out of bounds", 0},
	{"__block_rows(u, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__block_rows(big, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__block_rows(big, big, 65536, 65536).len()", "slice range out of bounds", 0},
	{"__nibble_rows(u, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__nibble_rows(big, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__nibble_rows(big, big, 65536, 65536).len()", "slice range out of bounds", 0},
	{"__bf16_rows(f, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__bf16_rows(bigf, u, 1000, 1024)[0] as i32", "slice range out of bounds", 0},
	{"__bf16_rows(bigf, big, 65536, 65536).len()", "slice range out of bounds", 0},
	{"__attend_dots(f, f, 4, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__attend_dots(bigf, f, 4, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__attend_dots(bigf, bigf, 65536, 65536, 4).len()", "slice range out of bounds", 0},
	{"__attend_dots(bigf, bigf, 4, 65536, 65536).len()", "slice range out of bounds", 0},
	{"__attend_sums(f, f, 4, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__attend_sums(bigf, f, 4, 1000, 1000)[0] as i32", "slice range out of bounds", 0},
	{"__attend_sums(bigf, bigf, 65536, 65536, 4).len()", "slice range out of bounds", 0},
	{"__bytes_into(__alloc_u8(4), 0, big, 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__bytes_into(__alloc_u8(4), 2147483647, big, 0, 10)[0] as i32", "slice range out of bounds", 0},
	{"__bytes_into(__alloc_u8(4), -8, big, 0, 4)[0] as i32", "slice range out of bounds", 0},
	{"__bytes_into(__alloc_u8(400000), 0, u, 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__bytes_into(__alloc_u8(4), 0, big, 8, 4).len()", "", 4},
	{"__bytes_range(u, 0, 400000)[0] as i32", "slice range out of bounds", 0},
	{"__bytes_range(u, -400000, 0).len()", "slice range out of bounds", 0},
	{"__bytes_range(u, 400000, 4).len()", "slice range out of bounds", 0},
	{"__count_runs_bytes(big, 400000, __alloc_u8(1))", "", 0},
	{"__memchr_bytes(u, 1, -400000)", "", -1},
	{"__memchr_bytes(u, 1, 400000)", "", -1},
	{"__rmemchr_bytes(u, 1, 400000)", "", -1},
	{"__rmemchr_bytes(u, 1, -400000)", "", -1},
	{"__mismatch_bytes(u, 0, u, 0, 400000)", "", 4},
	{"__mismatch_bytes(big, 0, u, 0, 400000)", "", 4},
	{"__mismatch_bytes(big, -400000, big, 0, 400000)", "", 400000},
	{"__mismatch_bytes_str(big, 0, \"abc\", 0, 400000)", "", 0},
	{"__mismatch_bytes_str(__alloc_u8(4), 0, sbig, 0, 400000)", "", 0},
	{"__scan_set_bytes(big, 0, __alloc_u8(1))", "", 400000},
	{"__scan_set_bytes(big, -400000, __alloc_u8(256))", "", 400000},
	{"__scan_set_bytes(big, 800000, __alloc_u8(256))", "", 400000},
	{"__scan_set(\"abc\", 0, __alloc_u8(1))", "", 3},
	{"__scan_set(\"abc\", -400000, __alloc_u8(256))", "", 3},
	{"__scan_set(\"abc\", 400000, __alloc_u8(256))", "", 3},
	{"__ascii_run(\"abc\", -400000)", "", 3},
	{"__ascii_run(\"abc\", 400000)", "", 3},
	{"__memchr(\"abc\", 1, -400000)", "", -1},
	{"__memchr(\"abc\", 1, 400000)", "", -1},
	{"__rmemchr(\"abc\", 1, 400000)", "", -1},
	{"__mismatch(\"abc\", 0, \"abc\", 0, 400000)", "", 3},
	{"__mismatch(\"abc\", -400000, \"abc\", 0, 400000)", "", 3},
	{"__outer_mul_f64(D1, D0).len()", "", 0},
	{"__inner_mul_add_f64(D9, D1, 300, 300, 300, 0.0)[0] as i32", "array index out of range", 0},
	{"__inner_mul_add_f64(D1, D9, 300, 300, 300, 0.0)[0] as i32", "array index out of range", 0},
	{"__alloc_u8(-1).len()", "allocation size out of range", 0},
	{"__alloc_i32(-1).len()", "allocation size out of range", 0},
	{"__alloc_i32(1073741825).len()", "allocation size out of range", 0},
	{"__alloc_i64(536870913).len()", "allocation size out of range", 0},
	{"__alloc_i64(-5).len()", "allocation size out of range", 0},
	{"__alloc_bool(-5).len()", "allocation size out of range", 0},
	{"__alloc_f32(-5).len()", "allocation size out of range", 0},
	{"__half_of(f).len()", "", 2},
	{"__aes_gcm_seal_into(u, u, u, 0u64, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
	{"__aes_gcm_seal_into(big, big, big, 0u64, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
	{"__aes_gcm_open_into(big, big, big, 0u64, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_poly1305_seal_into(u, u, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_poly1305_seal_into(big, big, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
	{"__chacha20_poly1305_open_into(big, big, __alloc_u8(4), 0, 0, 400000, 0)[0] as i32", "slice range out of bounds", 0},
}

// Safe code can call these intrinsics, so each one must check its own ranges.
func TestSelfHostKernelsCheckTheirRanges(t *testing.T) {
	var b strings.Builder
	b.WriteString(`import "std/process";
import "std/string";
function probe(k: i32): i32 {
  let u = __alloc_u8(4);
  let big = __alloc_u8(400000);
  let f = __alloc_f32(1);
  let bigf = __alloc_f32(100000);
  let L0: i64[] = [];
  let L1: i64[] = [1];
  let L9 = __alloc_i64(900).with(0, 1);
  let D0: f64[] = [];
  let D1 = [1.0];
  let D9 = __alloc_f64(90000);
  let sbig = "abcdefgh".repeat(60000);
`)
	for i, r := range kernelRanges {
		fmt.Fprintf(&b, "  if k == %d { return if %s == %d { 0 } else { 1 }; }\n", i, r.call, r.want)
	}
	b.WriteString(`  2
}
function main(): i32 { probe(process.arguments().len() - 1) }
`)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		var command func(args ...string) *exec.Cmd
		switch target {
		case "x86-64-linux":
			bin := cli.x86Binary(t, src)
			command = func(args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) }
		case "arm64-linux":
			_, qemu := arm64Tooling(t)
			bin := cli.arm64Binary(t, src)
			command = func(args ...string) *exec.Cmd { return runArm64Bin(qemu, bin, args...) }
		case "wasm32-wasi":
			wasm := cli.emit(t, src, target)
			command = func(args ...string) *exec.Cmd {
				return exec.Command(e2eharness.Wasmtime(t), append([]string{"run", wasm}, args...)...)
			}
		}
		for i, r := range kernelRanges {
			if target == "wasm32-wasi" && strings.HasPrefix(r.call, "__sha256_hw_digest_block(") {
				// This target has no SHA instructions: the kernel gives its operand.
				continue
			}
			cmd := command(slices.Repeat([]string{"x"}, i)...)
			var errs bytes.Buffer
			cmd.Stderr = &errs
			_ = cmd.Run()
			code, stderr := cmd.ProcessState.ExitCode(), errs.String()
			if r.abort == "" && code != 0 {
				t.Errorf("%s: %s: exit %d, want the value %d\n%s", target, r.call, code, r.want, stderr)
			}
			if r.abort != "" && (code == 0 || !strings.Contains(stderr, r.abort)) {
				t.Errorf("%s: %s: exit %d, want an abort with %q\n%s", target, r.call, code, r.abort, stderr)
			}
		}
	}
}
