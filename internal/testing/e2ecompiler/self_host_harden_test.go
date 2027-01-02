package e2ecompiler

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const selfHostHardenSrc = `import "std/builder";
import "std/i32";

trait Shape { function (self: Self) area(): i32; }
struct Sq { s: i32 }
struct Rect { w: i32, h: i32 }
impl Shape for Sq { function (self: Self) area(): i32 { return self.s * self.s; } }
impl Shape for Rect { function (self: Self) area(): i32 { return self.w * self.h; } }

@noinline
function apply(f: (i32) => i32, x: i32): i32 {
  return f(x);
}

@noinline
function twice(x: i32): i32 {
  return x * 2;
}

function check_base64_growth(): bool {
  let b = builder.new(1);
  let source: u8[] = [65u8, 65u8, 65u8];
  let alphabet: u8[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/".bytes();
  for i in 0..8 {
    b.push_base64(source, 0, source.len(), alphabet);
  }
  let encoded: string = b.take();
  return encoded == "QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFB";
}

function main(): i32 {
  let k: i32 = 5;
  let add: (i32) => i32 = (x: i32): i32 => x + k;
  let shapes: dyn Shape[] = [Sq { s: 3 }, Rect { w: 2, h: 4 }];
  let total: i32 = 0;
  for s in shapes {
    total = total + s.area();
  }
  let xs: i32[] = [1, 2, 3].map(twice);
  print(apply(add, 10).to_string() + " " + apply(twice, 7).to_string() + " " + total.to_string() + " " + xs[2].to_string());
  if (!check_base64_growth()) { return 1; }
  return 0;
}
`

const hardenWant = "15 14 17 6"

const hardenFramesSrc = `import "std/builder";
import "std/process";
import "std/string";
import "std/crypto";
import "std/hash/cksum";
import "std/hash/crc32";
import "std/crypto/aes_gcm";
import "std/crypto/chacha20poly1305";

// Byte 299 of the ChaCha20 key stream from block 1, which a short last group of blocks gives.
function stream_byte(): u64 {
  match (chacha20poly1305.key("0123456789abcdef0123456789abcdef".bytes())) {
    Ok(k) => {
      match (k.chacha20_xor("0123456789ab".bytes(), 1, __alloc_u8(300))) {
        Ok(s) => { return s[299] as u64; },
        Err(e) => { return 1000 as u64; }
      }
    },
    Err(e) => { return 1001 as u64; }
  }
  return 1002 as u64;
}

function chacha_sealed_len(): u64 {
  match (chacha20poly1305.key("0123456789abcdef0123456789abcdef".bytes())) {
    Ok(k) => {
      match (k.seal("0123456789ab".bytes(), "hardened frames".bytes(), "".bytes())) {
        Ok(sealed) => { return sealed.len() as u64; },
        Err(e) => { return 1000 as u64; }
      }
    },
    Err(e) => { return 1001 as u64; }
  }
  return 1002 as u64;
}

function sealed_len(): u64 {
  let plain: u8[] = "hardened frames".bytes();
  match (aes_gcm.key("0123456789abcdef".bytes())) {
    Ok(k) => {
      match (k.seal("0123456789ab".bytes(), plain, "".bytes())) {
        Ok(sealed) => {
          match (k.open("0123456789ab".bytes(), sealed, "".bytes())) {
            Ok(back) => {
              if (crc32.of(back) == crc32.of(plain)) { return sealed.len() as u64; }
              return 0 as u64;
            },
            Err(e) => { return 1 as u64; }
          }
        },
        Err(e) => { return 2 as u64; }
      }
    },
    Err(e) => { return 3 as u64; }
  }
  return 4 as u64;
}

function main(): i32 {
  let abc: u8[] = "abc".bytes();
  let b = builder.new(4);
  b.push_decimal(cksum.of(abc) as u64);
  b.push(" ");
  b.push_decimal(crc32.of(abc) as u64);
  b.push(" ");
  b.push_decimal(crypto.sha256(abc)[0] as u64);
  b.push(" ");
  b.push_decimal(crypto.sha1(abc)[0] as u64);
  b.push(" ");
  b.push_decimal((crypto.sha1_new().x8().blocks(__alloc_u8(512)).word(0, 7) & 255 as u32) as u64);
  b.push(" ");
  b.push_decimal(__sha256x8_hw_blocks(__alloc_u8(256), __alloc_u8(512))[0] as u64);
  b.push(" ");
  b.push_decimal(sealed_len());
  b.push(" ");
  b.push_decimal(stream_byte());
  b.push(" ");
  b.push_decimal(chacha_sealed_len());
  b.push(" ");
  b.push_bytes_range("framed bytes".bytes(), 0, 6);
  if (process.arguments().len() > 9) {
    let r: ProcessResult = process.run_text("/bin/true", [], "");
    b.push_decimal(r.exit_code as u64);
  }
  print(b.take());
  return 0;
}
`

const hardenFramesWant = "1219131554 891568578 186 169 229 20 31 98 31 framed"

// hardenFrameHelpers are the hand-written runtime helpers that hardenFramesSrc
// links. The ones it also runs have a PAC control each.
var hardenFrameHelpers = []struct {
	label string
	runs  bool
}{
	{"__fern_buf_push_decimal:", true},
	{"__fern_buf_push_bytes_range_u8:", true},
	{"__fern_crc32_cksum_data:", true},
	{"__fern_aes_expand_key:", true},
	{"__fern_aes_ctr32:", false},
	{"__fern_aes_dec_blocks:", false},
	{"__fern_ghash:", false},
	{"__fern_aes_gcm_seal_into:", true},
	{"__fern_aes_gcm_open_into:", true},
	{"__fern_sha256_hw_blocks:", true},
	{"__fern_sha1_hw_blocks:", true},
	{"__fern_sha1x8_hw_blocks:", true},
	{"__fern_sha256x8_hw_blocks:", true},
	{"__fern_chacha20_xor_into:", true},
	{"__fern_chacha20_poly1305_seal_into:", true},
	{"__fn___fern_subprocess:", false},
	{"__fern_oob_abort_leaf:", false},
}

const hardenTaskSrc = `import "std/async";
function main(): i32 {
    let f: async.Future[i32] = async.spawn((): i32 => 41 + 1);
    match (async.block_on(f)) {
        Some(v) => { print("task " + v.to_string() + "\n"); },
        None => { print("task failed\n"); },
    }
    return 0;
}
`

const hardenAbortSrc = `@noinline
function pick(xs: i32[], i: i32): i32 {
  return xs[i];
}

@noinline
function outer(xs: i32[], i: i32): i32 {
  return pick(xs, i) + 1;
}

function main(): i32 {
  return outer([1, 2, 3], 7);
}
`

func TestSelfHostHardenArm64(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux ELF hardening requires a Linux host")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	armgcc, qemu := arm64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(selfHostHardenSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	compile := func(out string, flags ...string) {
		t.Helper()
		args := append(append([]string{}, flags...), "-target", "arm64-linux", "-o", out, src, stdlib)
		if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile %v: %v\n%s", flags, err, msg)
		}
		if err := os.Chmod(out, 0o755); err != nil && !strings.HasSuffix(out, ".s") {
			t.Fatal(err)
		}
	}
	enforced := cpuEnforces(qemu, " bti")
	authenticated := cpuEnforces(qemu, " paca")
	mode := "native"
	if qemu != "" {
		mode = "QEMU"
	}
	kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		t.Fatalf("read the kernel version: %v", err)
	}
	t.Logf("compiler host=%s/%s; kernel=%s", runtime.GOOS, runtime.GOARCH, strings.TrimSpace(string(kernel)))
	t.Logf("execution=%s; BTI fault control requested=%t; PAC fault control requested=%t", mode, enforced, authenticated)

	t.Run("in-process", func(t *testing.T) {
		plain := filepath.Join(dir, "plain")
		hard := filepath.Join(dir, "hard")
		compile(plain)
		compile(hard, "-harden")
		if btiNote(t, plain) {
			t.Error("an image built without -harden asks for BTI")
		}
		if !btiNote(t, hard) {
			t.Fatal("the -harden image has no PT_GNU_PROPERTY asking for BTI")
		}
		if noteFeatures(t, hard)&2 == 0 {
			t.Error("the -harden image signs its return addresses, but its PT_GNU_PROPERTY has no PAC bit")
		}
		for _, bin := range []string{plain, hard} {
			if out := runHardened(t, qemu, bin); out != hardenWant {
				t.Errorf("%s printed %q, want %q", filepath.Base(bin), out, hardenWant)
			}
		}
		img, err := os.ReadFile(hard)
		if err != nil {
			t.Fatal(err)
		}
		pad := binary.LittleEndian.AppendUint32(nil, 0xd503245f)
		if bytes.Count(img, pad) != 2 {
			t.Fatalf("the -harden image has %d landing pads, want one per address-taken function (the closure and twice)", bytes.Count(img, pad))
		}
		sign := binary.LittleEndian.AppendUint32(nil, 0xd503233f)
		auth := binary.LittleEndian.AppendUint32(nil, 0xd50323bf)
		if bytes.Count(img, sign) == 0 || bytes.Count(img, auth) < bytes.Count(img, sign) {
			t.Fatalf("the -harden image has %d paciasp and %d autiasp, want every framed function to sign and each of its exits to authenticate", bytes.Count(img, sign), bytes.Count(img, auth))
		}
		if n, faults := signedStateRows(t, plain); n != 0 || len(faults) != 0 {
			t.Errorf("an image built without -harden has %d signed-state unwind rows: %v", n, faults)
		}
		n, faults := signedStateRows(t, hard)
		if n == 0 {
			t.Fatal("the -harden image has no signed-state unwind row, so an unwinder reads each signed return address as a plain one")
		}
		for _, fault := range faults {
			t.Error(fault)
		}
		// The control proves that the walk reports a row with no signature.
		unpaired := filepath.Join(dir, "unpaired-rows")
		if err := os.WriteFile(unpaired, bytes.ReplaceAll(img, auth, binary.LittleEndian.AppendUint32(nil, 0xd503201f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, faults := signedStateRows(t, unpaired); len(faults) == 0 {
			t.Fatal("the unwind row check accepts an image whose signed-state rows follow no autiasp")
		}
		if authenticated {
			// PACIASP is also a BTI target, so the control keeps a pad in its place.
			unsigned := bytes.ReplaceAll(img, sign, pad)
			unsignedBin := filepath.Join(dir, "direct-unsigned")
			if err := os.WriteFile(unsignedBin, unsigned, 0o755); err != nil {
				t.Fatal(err)
			}
			expectPACFault(t, qemu, unsignedBin)
			unauthenticated := filepath.Join(dir, "direct-unauthenticated")
			if err := os.WriteFile(unauthenticated, bytes.ReplaceAll(unsigned, auth, binary.LittleEndian.AppendUint32(nil, 0xd503201f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if out := runHardened(t, qemu, unauthenticated); out != hardenWant {
				t.Fatalf("the direct-image PAC control without authentication printed %q, want %q", out, hardenWant)
			}
			t.Logf("direct-image PAC fault control passed (%s)", mode)
		}
		if !enforced {
			t.Log("this host does not enforce BTI; the pads are not proved load-bearing here")
			return
		}
		// The indirect-call check refuses a padless stub before the branch,
		// so the BTI control also turns its compare into cmp w16, w16.
		nopad := filepath.Join(dir, "nopad")
		cmp := binary.LittleEndian.AppendUint32(nil, 0x6b11021f)
		cmpSame := binary.LittleEndian.AppendUint32(nil, 0x6b10021f)
		if bytes.Count(img, cmp) == 0 {
			t.Fatal("the -harden image has no indirect-call compare")
		}
		unchecked := bytes.ReplaceAll(bytes.ReplaceAll(img, pad, binary.LittleEndian.AppendUint32(nil, 0xd503201f)), cmp, cmpSame)
		if err := os.WriteFile(nopad, unchecked, 0o755); err != nil {
			t.Fatal(err)
		}
		expectSIGILL(t, qemu, nopad)
		t.Logf("BTI fault control passed (%s)", mode)
	})

	t.Run("emit-asm", func(t *testing.T) {
		asm := filepath.Join(dir, "hard.s")
		compile(asm, "-harden", "-emit", "asm")
		text, err := os.ReadFile(asm)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(text, []byte(".note.gnu.property")) {
			t.Fatal("the -harden text carries no .note.gnu.property")
		}
		link := func(name string, body []byte) string {
			t.Helper()
			s := filepath.Join(dir, name+".s")
			bin := filepath.Join(dir, name)
			if err := os.WriteFile(s, body, 0o644); err != nil {
				t.Fatal(err)
			}
			if msg, err := exec.Command(armgcc, "-nostdlib", "-static", "-o", bin, s).CombinedOutput(); err != nil {
				t.Fatalf("link %s: %v\n%s", name, err, msg)
			}
			return bin
		}
		linked := link("linked", text)
		if !btiNote(t, linked) {
			t.Fatal("the linked -harden image has no PT_GNU_PROPERTY asking for BTI")
		}
		if noteFeatures(t, linked)&2 == 0 {
			t.Error("the linked -harden image has no PAC bit in its PT_GNU_PROPERTY")
		}
		if out := runHardened(t, qemu, linked); out != hardenWant {
			t.Errorf("printed %q, want %q", out, hardenWant)
		}
		if !bytes.Contains(text, []byte("__fern_alloc:\n    paciasp\n    stp x29, x30, [sp, #-16]!\n")) {
			t.Fatal("the -harden text does not sign the return address of the hand-written __fern_alloc frame")
		}
		const growSignature = ".Lb64_grow:\n    paciasp\n"
		if !bytes.Contains(text, []byte(growSignature)) {
			t.Fatal("the -harden base64 grow frame does not sign its return address")
		}
		if enforced {
			var kept []string
			for _, line := range strings.Split(string(text), "\n") {
				if strings.TrimSpace(line) == "cmp w16, w17" {
					line = "    cmp w16, w16"
				}
				if strings.TrimSpace(line) != "bti c" {
					kept = append(kept, line)
				}
			}
			expectSIGILL(t, qemu, link("unpadded", []byte(strings.Join(kept, "\n"))))
			t.Logf("BTI fault control passed (%s)", mode)
		} else {
			t.Log("BTI enforcement remains unverified on this host")
		}
		if !authenticated {
			t.Log("PAC enforcement remains unverified on this host")
			return
		}
		var kept []string
		for _, line := range strings.Split(string(text), "\n") {
			if strings.TrimSpace(line) == "paciasp" {
				// PACIASP is also a BTI target. Preserve BTI in the PAC control.
				line = "    bti c"
			}
			kept = append(kept, line)
		}
		expectPACFault(t, qemu, link("unsigned", []byte(strings.Join(kept, "\n"))))
		for i, line := range kept {
			if strings.TrimSpace(line) == "autiasp" {
				kept[i] = "    nop"
			}
		}
		if out := runHardened(t, qemu, link("unauthenticated", []byte(strings.Join(kept, "\n")))); out != hardenWant {
			t.Fatalf("the PAC control without authentication printed %q, want %q", out, hardenWant)
		}
		t.Logf("PAC fault control passed (%s)", mode)
		// The runtime frame control removes one signature only, the one of
		// the hand-written __fern_alloc frame, and keeps its authentication.
		unsignedRuntime := strings.Replace(string(text), "__fern_alloc:\n    paciasp\n", "__fern_alloc:\n", 1)
		expectPACFault(t, qemu, link("unsigned-runtime", []byte(unsignedRuntime)))
		t.Logf("PAC runtime frame control passed (%s)", mode)
		unsignedGrowth := strings.Replace(string(text), growSignature, ".Lb64_grow:\n", 1)
		expectPACFault(t, qemu, link("unsigned-base64-growth", []byte(unsignedGrowth)))
		t.Logf("PAC base64 grow frame control passed (%s)", mode)
	})

	t.Run("mixed-link", func(t *testing.T) {
		// The linker keeps the BTI property only when every input carries it,
		// so a C object built without branch protection drops it silently.
		asm := filepath.Join(dir, "mixed.s")
		compile(asm, "-harden", "-emit", "asm")
		csrc := filepath.Join(dir, "helper.c")
		if err := os.WriteFile(csrc, []byte("int fern_c_helper(int x) { return x + 1; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, protection string
			note             bool
		}{{"protected", "standard", true}, {"unprotected", "none", false}} {
			obj := filepath.Join(dir, tc.name+".o")
			if msg, err := exec.Command(armgcc, "-c", "-O2", "-mbranch-protection="+tc.protection, "-o", obj, csrc).CombinedOutput(); err != nil {
				t.Fatalf("compile the %s helper: %v\n%s", tc.name, err, msg)
			}
			bin := filepath.Join(dir, "mixed-"+tc.name)
			if msg, err := exec.Command(armgcc, "-nostdlib", "-static", "-o", bin, asm, obj).CombinedOutput(); err != nil {
				t.Fatalf("link with the %s helper: %v\n%s", tc.name, err, msg)
			}
			if got := btiNote(t, bin); got != tc.note {
				t.Errorf("linked with the %s helper, the image asks for BTI: %t, want %t", tc.name, got, tc.note)
			}
			if out := runHardened(t, qemu, bin); out != hardenWant {
				t.Errorf("linked with the %s helper, printed %q, want %q", tc.name, out, hardenWant)
			}
		}
	})

	t.Run("backtrace", func(t *testing.T) {
		abort := filepath.Join(dir, "abort.fern")
		if err := os.WriteFile(abort, []byte(hardenAbortSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, "abort")
		args := []string{"-harden", "-backtrace", "-target", "arm64-linux", "-o", bin, abort, stdlib}
		if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, msg)
		}
		out, _ := runArm64Bin(qemu, bin).CombinedOutput()
		frames := 0
		for _, line := range strings.Split(string(out), "\n") {
			hex, ok := strings.CutPrefix(strings.TrimSpace(line), "0x")
			if !ok {
				continue
			}
			frames++
			hex, _, _ = strings.Cut(hex, " ")
			if v, err := strconv.ParseUint(hex, 16, 64); err != nil || v >= 1<<32 {
				t.Errorf("backtrace frame %q is not a plain code address", line)
			}
		}
		if frames < 2 {
			t.Fatalf("want a backtrace through pick and outer, got:\n%s", out)
		}
	})

	t.Run("runtime-frames", func(t *testing.T) {
		frames := filepath.Join(dir, "frames.fern")
		if err := os.WriteFile(frames, []byte(hardenFramesSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		build := func(out string, flags ...string) {
			t.Helper()
			args := append(append([]string{}, flags...), "-target", "arm64-linux", "-o", out, frames, stdlib)
			if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile %v: %v\n%s", flags, err, msg)
			}
		}
		asm := filepath.Join(dir, "frames.s")
		bin := filepath.Join(dir, "frames")
		build(asm, "-harden", "-emit", "asm")
		build(bin, "-harden")
		if out := runHardened(t, qemu, bin); out != hardenFramesWant {
			t.Fatalf("the -harden frames image printed %q, want %q", out, hardenFramesWant)
		}
		raw, err := os.ReadFile(asm)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, h := range hardenFrameHelpers {
			if !strings.Contains(text, "\n"+h.label+"\n") {
				t.Errorf("the frames program does not link %s", strings.TrimSuffix(h.label, ":"))
			}
		}
		for _, fault := range unsignedFrames(text) {
			t.Errorf("-harden frame without a signature: %s", fault)
		}
		if !authenticated {
			t.Log("PAC enforcement of the runtime frames remains unverified on this host")
			return
		}
		for _, h := range hardenFrameHelpers {
			if !h.runs {
				continue
			}
			at := strings.Index(text, "\n"+h.label+"\n")
			sig := strings.Index(text[at:], "    paciasp\n")
			if at < 0 || sig < 0 {
				t.Fatalf("%s has no paciasp", h.label)
			}
			name := strings.TrimSuffix(h.label, ":")
			unsigned := text[:at+sig] + text[at+sig+len("    paciasp\n"):]
			s := filepath.Join(dir, "unsigned"+name+".s")
			out := filepath.Join(dir, "unsigned"+name)
			if err := os.WriteFile(s, []byte(unsigned), 0o644); err != nil {
				t.Fatal(err)
			}
			if msg, err := exec.Command(armgcc, "-nostdlib", "-static", "-o", out, s).CombinedOutput(); err != nil {
				t.Fatalf("link %s: %v\n%s", name, err, msg)
			}
			expectPACFault(t, qemu, out)
		}
		compact := regexp.MustCompile(`(?m)^    paciasp\n(    (stp x[0-9]+, x30|str x30), \[sp, #-16\]!\n)`)
		if !compact.MatchString(text) {
			t.Fatal("the frames program has no signed compact save of x30")
		}
		s := filepath.Join(dir, "unsigned-compact.s")
		out := filepath.Join(dir, "unsigned-compact")
		if err := os.WriteFile(s, []byte(compact.ReplaceAllString(text, "$1")), 0o644); err != nil {
			t.Fatal(err)
		}
		if msg, err := exec.Command(armgcc, "-nostdlib", "-static", "-o", out, s).CombinedOutput(); err != nil {
			t.Fatalf("link unsigned-compact: %v\n%s", err, msg)
		}
		expectPACFault(t, qemu, out)
		t.Logf("PAC runtime frame controls passed (%s)", mode)
	})

	t.Run("profile-frames", func(t *testing.T) {
		// The task, leak-check and sanitizer helpers are hand-written frames too.
		task := filepath.Join(dir, "task.fern")
		if err := os.WriteFile(task, []byte(hardenTaskSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, src, helper, want string
			flags, env              []string
		}{
			{"task", task, "__fern_task_close_drop:", "task 42", nil, nil},
			{"leak-check", src, "__fern_lc_report:", hardenWant, nil, []string{"FERN_LEAKCHECK=1"}},
			{"sanitize", src, "__fern_san_class:", hardenWant, []string{"-sanitize"}, nil},
		} {
			build := func(out string, extra ...string) {
				t.Helper()
				args := append(append(append([]string{"-harden"}, tc.flags...), extra...), "-target", "arm64-linux", "-o", out, tc.src, stdlib)
				cmd := exec.Command(cli, args...)
				cmd.Env = append(os.Environ(), tc.env...)
				if msg, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: compile: %v\n%s", tc.name, err, msg)
				}
			}
			asm := filepath.Join(dir, tc.name+".s")
			bin := filepath.Join(dir, tc.name)
			build(asm, "-emit", "asm")
			build(bin)
			raw, err := os.ReadFile(asm)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), "\n"+tc.helper+"\n") {
				t.Fatalf("%s: the program does not link %s", tc.name, strings.TrimSuffix(tc.helper, ":"))
			}
			for _, fault := range unsignedFrames(string(raw)) {
				t.Errorf("%s: -harden frame without a signature: %s", tc.name, fault)
			}
			out, _ := runArm64Bin(qemu, bin).CombinedOutput()
			if got := strings.TrimSpace(string(out)); !strings.HasPrefix(got, tc.want) {
				t.Errorf("%s: printed %q, want it to start with %q", tc.name, got, tc.want)
			}
		}
	})

	t.Run("refusals", func(t *testing.T) {
		for _, args := range [][]string{
			{"-harden", "-target", "arm64-darwin", "-emit", "asm", "-o", filepath.Join(dir, "x.s"), src, stdlib},
			{"-harden", "-target", "arm64-freestanding", "-emit", "asm", "-o", filepath.Join(dir, "y.s"), src, stdlib},
		} {
			msg, err := exec.Command(cli, args...).CombinedOutput()
			if err == nil || !strings.Contains(string(msg), "-harden is only supported for -target arm64-linux, x86-64-linux, arm64-android, x86-64-android, wasm32-wasi and wasm32-wasi-http (got") {
				t.Errorf("%v: want the -harden refusal, got err=%v\n%s", args, err, msg)
			}
		}
	})
}

// unsignedFrames lists each stack save of x30 in arm64 -harden text with no
// paciasp before it, and each restore with no autiasp before the next exit.
// It also lists a paciasp that signs x30 again while it is still signed.
// The startup frame never returns, so it is exempt.
func unsignedFrames(text string) []string {
	lines := strings.Split(text, "\n")
	var faults []string
	fn := ""
	for i, line := range lines {
		op := strings.TrimSpace(line)
		if strings.HasSuffix(op, ":") && !strings.HasPrefix(op, ".L") {
			fn = strings.TrimSuffix(op, ":")
		}
		switch {
		case savesLR(op, "stp", "str"):
			if fn != "_start" && !signedBefore(lines, i) {
				faults = append(faults, fn+": "+op)
			}
		case savesLR(op, "ldp", "ldr"):
			if !authenticatedAfter(lines, i) {
				faults = append(faults, fn+": "+op)
			}
		case op == "paciasp":
			if signedBefore(lines, i) {
				faults = append(faults, fn+": paciasp of a signed x30")
			}
		}
	}
	return faults
}

// savesLR matches a frame record of x29 and x30, and a push or pop of x30
// alone or in a pair. A plain offset store of x30 is a spill of a value.
func savesLR(op, pair, single string) bool {
	if strings.HasPrefix(op, pair+" x29, x30,") {
		return true
	}
	if !strings.HasPrefix(op, pair+" ") && !strings.HasPrefix(op, single+" x30,") {
		return false
	}
	push := strings.Contains(op, "x30, [sp, #-") && strings.HasSuffix(op, "]!")
	return push || strings.Contains(op, "x30, [sp], #")
}

// signedBefore reports whether x30 still holds a signature from a paciasp
// earlier in the same block.
func signedBefore(lines []string, at int) bool {
	for j := at - 1; j >= 0; j-- {
		op := strings.TrimSpace(lines[j])
		if op == "paciasp" {
			return true
		}
		if op == "ret" || op == "autiasp" || op == "xpaclri" || strings.HasSuffix(op, ":") {
			return false
		}
		if strings.HasPrefix(op, "bl ") || strings.HasPrefix(op, "blr ") || strings.HasPrefix(op, "mov x30,") || savesLR(op, "ldp", "ldr") {
			return false
		}
	}
	return false
}

func authenticatedAfter(lines []string, at int) bool {
	for _, line := range lines[at+1:] {
		op := strings.TrimSpace(line)
		if op == "autiasp" {
			return true
		}
		if op == "ret" || strings.HasPrefix(op, "b ") || strings.HasPrefix(op, "br ") || strings.HasSuffix(op, ":") {
			return false
		}
	}
	return false
}

func TestHardenUnsignedFrames(t *testing.T) {
	cases := []struct {
		name, text string
		faults     int
	}{
		{"signed", "f:\n    paciasp\n    stp x29, x30, [sp, #-48]!\n    ldp x29, x30, [sp], #48\n    autiasp\n    ret\n", 0},
		{"signed-after-sub", "f:\n    paciasp\n    sub sp, sp, #224\n    stp x29, x30, [sp, #0]\n    ldp x29, x30, [sp, #0]\n    add sp, sp, #224\n    autiasp\n    ret\n", 0},
		{"local-entry", "f:\n    ret\n.Lgrow:\n    paciasp\n    stp x29, x30, [sp, #-64]!\n    ldp x29, x30, [sp], #64\n    autiasp\n    b .Lback\n", 0},
		{"startup", "_start:\n.Lkept:\n    stp x29, x30, [sp, #-16]!\n    bl __fn_main\n", 0},
		{"unsigned-save", "f:\n    stp x29, x30, [sp, #-48]!\n    ldp x29, x30, [sp], #48\n    autiasp\n    ret\n", 1},
		{"signature-of-another-function", "f:\n    paciasp\n    ret\ng:\n    stp x29, x30, [sp, #-16]!\n    ldp x29, x30, [sp], #16\n    autiasp\n    ret\n", 1},
		{"unauthenticated-ret", "f:\n    paciasp\n    stp x29, x30, [sp, #-48]!\n    ldp x29, x30, [sp], #48\n    ret\n", 1},
		{"unauthenticated-tail-call", "f:\n    paciasp\n    stp x29, x30, [sp, #-16]!\n    ldp x29, x30, [sp], #16\n    b g\n", 1},
		{"signed-pair", "f:\n    paciasp\n    stp x0, x30, [sp, #-16]!\n    bl g\n    ldp x0, x30, [sp], #16\n    autiasp\n    ret\n", 0},
		{"signed-single", "f:\n    paciasp\n    str x30, [sp, #-16]!\n    bl g\n    ldr x30, [sp], #16\n    autiasp\n    ret\n", 0},
		{"unsigned-pair", "f:\n    stp x19, x30, [sp, #-16]!\n    bl g\n    ldp x19, x30, [sp], #16\n    ret\n", 2},
		{"unsigned-single", "f:\n    str x30, [sp, #-16]!\n    bl g\n    ldr x30, [sp], #16\n    ret\n", 2},
		{"other-register-pair", "f:\n    stp x0, x1, [sp, #-16]!\n    ldp x0, x1, [sp], #16\n    ret\n", 0},
		{"signed-twice", "f:\n    paciasp\n    stp x29, x30, [sp, #-16]!\n    paciasp\n    stp x6, x30, [sp, #-16]!\n    bl g\n    ldp x6, x30, [sp], #16\n    autiasp\n    ldp x29, x30, [sp], #16\n    autiasp\n    ret\n", 1},
		{"stripped-then-signed", "f:\n    paciasp\n    stp x29, x30, [sp, #-16]!\n    xpaclri\n    paciasp\n    stp x6, x30, [sp, #-16]!\n    bl g\n    ldp x6, x30, [sp], #16\n    autiasp\n    ldp x29, x30, [sp], #16\n    autiasp\n    ret\n", 0},
		{"signed-after-call", "f:\n    paciasp\n    stp x29, x30, [sp, #-16]!\n    bl g\n    paciasp\n    str x30, [sp, #-16]!\n    bl h\n    ldr x30, [sp], #16\n    autiasp\n    ldp x29, x30, [sp], #16\n    autiasp\n    ret\n", 0},
		{"spilled-value", "f:\n    str x30, [sp, #112]\n    ldr x30, [sp, #112]\n    ret\n", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unsignedFrames(tc.text); len(got) != tc.faults {
				t.Errorf("unsignedFrames = %q, want %d faults", got, tc.faults)
			}
		})
	}
}

func cpuEnforces(qemu, flag string) bool {
	if qemu != "" {
		return true
	}
	info, err := os.ReadFile("/proc/cpuinfo")
	return err == nil && bytes.Contains(info, []byte(flag))
}

func btiNote(t *testing.T, path string) bool {
	t.Helper()
	return noteFeatures(t, path)&1 != 0
}

// noteFeatures is the GNU_PROPERTY_AARCH64_FEATURE_1_AND word of the image's
// PT_GNU_PROPERTY note: bit 0 is BTI and bit 1 is PAC. It is 0 with no note.
func noteFeatures(t *testing.T, path string) uint32 {
	t.Helper()
	return noteProperty(t, path, e2eharness.Arm64Feature1And)
}

// x86NoteFeatures is the GNU_PROPERTY_X86_FEATURE_1_AND word of the image's
// PT_GNU_PROPERTY note: bit 0 is IBT and bit 1 is SHSTK. It is 0 with no note.
func x86NoteFeatures(t *testing.T, path string) uint32 {
	t.Helper()
	return noteProperty(t, path, 0xc0000002)
}

func noteProperty(t *testing.T, path string, prType uint32) uint32 {
	t.Helper()
	word, err := e2eharness.GNUProperty(path, prType)
	if err != nil {
		t.Fatal(err)
	}
	return word
}

func runHardened(t *testing.T, qemu, bin string) string {
	t.Helper()
	out, err := runArm64Bin(qemu, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", filepath.Base(bin), err, out)
	}
	return strings.TrimSpace(string(out))
}

func expectSIGILL(t *testing.T, qemu, bin string) {
	t.Helper()
	out, err := withoutCoreDump(runArm64Bin(qemu, bin)).CombinedOutput()
	if signalOf(err) != syscall.SIGILL {
		t.Fatalf("%s: err=%v, want SIGILL\n%s", filepath.Base(bin), err, out)
	}
}

// pacFaultRuns bounds the runs of a PAC control. An unsigned address passes
// authentication when its computed code is zero, in a small share of runs.
const pacFaultRuns = 8

// expectPACFault requires a PAC fault from bin, which has a signature
// removed. A clean exit is the chance pass, so it runs bin again.
func expectPACFault(t *testing.T, qemu, bin string) {
	t.Helper()
	for range pacFaultRuns {
		out, err := withoutCoreDump(runArm64Bin(qemu, bin)).CombinedOutput()
		if err == nil {
			continue
		}
		if sig := signalOf(err); sig == syscall.SIGSEGV || sig == syscall.SIGILL {
			return
		}
		t.Fatalf("%s: %v, want a PAC fault\n%s", filepath.Base(bin), err, out)
	}
	t.Fatalf("%s: exited cleanly in %d runs, want a PAC fault", filepath.Base(bin), pacFaultRuns)
}

// signalOf is the signal that ended a run, or zero.
func signalOf(err error) syscall.Signal {
	ee, ok := err.(*exec.ExitError)
	if !ok {
		return 0
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() {
		return 0
	}
	return ws.Signal()
}

// signedStateRows walks the call frame instructions of the image's .eh_frame
// and counts the DW_CFA_AARCH64_negate_ra_state rows. A fault is a paciasp
// or an autiasp that an FDE covers with no such row directly after it, or a
// row at any other address.
func signedStateRows(t *testing.T, path string) (rows int, faults []string) {
	t.Helper()
	name := filepath.Base(path)
	fault := func(format string, args ...any) {
		faults = append(faults, name+": "+fmt.Sprintf(format, args...))
	}
	img, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(img))
	if err != nil {
		t.Fatal(err)
	}
	fileOff := func(vaddr uint64) uint64 {
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && vaddr >= p.Vaddr && vaddr < p.Vaddr+p.Filesz {
				return vaddr - p.Vaddr + p.Off
			}
		}
		t.Fatalf("%s: no PT_LOAD holds %#x", name, vaddr)
		return 0
	}
	var hdr *elf.Prog
	for _, p := range f.Progs {
		if p.Type == elf.PT_GNU_EH_FRAME {
			hdr = p
		}
	}
	if hdr == nil {
		t.Fatalf("%s has no PT_GNU_EH_FRAME", name)
	}
	// The second header field is the pc-relative address of .eh_frame.
	ehVAddr := uint64(int64(hdr.Vaddr+4) + int64(int32(binary.LittleEndian.Uint32(img[hdr.Off+4:]))))
	uleb := func(b []byte) (uint64, []byte) {
		var v uint64
		for shift := 0; ; shift += 7 {
			c := b[0]
			b = b[1:]
			v |= uint64(c&0x7f) << shift
			if c&0x80 == 0 {
				return v, b
			}
		}
	}
	codeAlign := map[uint64]uint64{}
	flips := map[uint64]bool{}
	for vaddr := ehVAddr; ; {
		off := fileOff(vaddr)
		ln := uint64(binary.LittleEndian.Uint32(img[off:]))
		if ln == 0 {
			break
		}
		body := img[off+4 : off+4+ln]
		cie := binary.LittleEndian.Uint32(body)
		if cie == 0 {
			aug, rest, ok := bytes.Cut(body[5:], []byte{0})
			if !ok || string(aug) != "zR" {
				t.Fatalf("%s: a CIE with the augmentation %q, want zR", name, aug)
			}
			codeAlign[vaddr], _ = uleb(rest)
			vaddr += 4 + ln
			continue
		}
		caf, ok := codeAlign[vaddr+4-uint64(cie)]
		if !ok {
			t.Fatalf("%s: the FDE at %#x names no CIE", name, vaddr)
		}
		start := uint64(int64(vaddr+8) + int64(int32(binary.LittleEndian.Uint32(body[4:]))))
		end := start + uint64(binary.LittleEndian.Uint32(body[8:]))
		augLen, ins := uleb(body[12:])
		ins = ins[augLen:]
		loc := start
		for len(ins) > 0 {
			op := ins[0]
			ins = ins[1:]
			operands := 0
			switch {
			case op>>6 == 1:
				loc += uint64(op&0x3f) * caf
			case op>>6 == 2:
				operands = 1
			case op>>6 == 3, op == 0x00, op == 0x0a, op == 0x0b:
			case op == 0x02:
				loc += uint64(ins[0]) * caf
				ins = ins[1:]
			case op == 0x03:
				loc += uint64(binary.LittleEndian.Uint16(ins)) * caf
				ins = ins[2:]
			case op == 0x04:
				loc += uint64(binary.LittleEndian.Uint32(ins)) * caf
				ins = ins[4:]
			case op == 0x0c:
				operands = 2
			case op == 0x0d, op == 0x0e:
				operands = 1
			case op == 0x2d:
				if flips[loc] {
					fault("two signed-state rows at %#x", loc)
				}
				flips[loc] = true
				rows++
			default:
				t.Fatalf("%s: the FDE of %#x has the call frame instruction %#x, which this walk does not read", name, start, op)
			}
			for ; operands > 0; operands-- {
				_, ins = uleb(ins)
			}
		}
		for pc := start; pc+4 <= end; pc += 4 {
			w := binary.LittleEndian.Uint32(img[fileOff(pc):])
			if w != 0xd503233f && w != 0xd50323bf {
				continue
			}
			if !flips[pc+4] {
				fault("no signed-state row follows the paciasp or autiasp at %#x", pc)
			}
			delete(flips, pc+4)
		}
		vaddr += 4 + ln
	}
	for pc := range flips {
		fault("a signed-state row at %#x follows no paciasp or autiasp", pc)
	}
	return rows, faults
}

// addressedRoutines gives the first instruction of each routine whose address
// the assembly text takes, by name. A label with data on its line is a variable.
// The backtrace measures offsets from .Lframe_first, and nothing calls it.
func addressedRoutines(text string) map[string]string {
	first := map[string]string{}
	var labels []string
	label := regexp.MustCompile(`^([\w.$]+):$`)
	for _, line := range strings.Split(text, "\n") {
		if m := label.FindStringSubmatch(line); m != nil {
			labels = append(labels, m[1])
			continue
		}
		op := strings.TrimSpace(line)
		if op == "" || strings.HasPrefix(op, "//") || strings.HasPrefix(op, ".size") || strings.HasPrefix(op, ".type") || strings.HasPrefix(op, ".cfi") {
			continue
		}
		if !strings.HasPrefix(op, ".") && !strings.Contains(op, ":") {
			for _, name := range labels {
				first[name] = op
			}
		}
		labels = labels[:0]
	}
	out := map[string]string{}
	for _, m := range regexp.MustCompile(`:lo12:([\w.$]+)|\.quad ([A-Za-z_.][\w.$]*)`).FindAllStringSubmatch(text, -1) {
		name := m[1] + m[2]
		if op, ok := first[name]; ok && name != ".Lframe_first" {
			out[name] = op
		}
	}
	return out
}

// A call through a pointer must find a landing pad: bti, or paciasp.
func TestSelfHostHardenArm64AddressedRoutinesHaveLandingPads(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ program, routine string }{
		{"ai_tensor_test", "__fern_nibble_range"},
		{"worker_test", ""},
		{"async_combinators_test", ""},
	} {
		t.Run(tc.program, func(t *testing.T) {
			src, err := filepath.Abs("../../../tests/stdlib/" + tc.program + ".fern")
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "out.s")
			if msg, err := cli.compileCmd("arm64-linux", out, src, "-emit", "asm", "-harden").CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			routines := addressedRoutines(string(raw))
			for name, op := range routines {
				if !strings.HasPrefix(op, "bti ") && op != "paciasp" {
					t.Errorf("%s starts with %q, not with a landing pad", name, op)
				}
			}
			if _, ok := routines[tc.routine]; len(routines) == 0 || tc.routine != "" && !ok {
				t.Errorf("the scan found %d routines, and it must find %s", len(routines), tc.routine)
			}
		})
	}
}
