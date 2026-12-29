package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const mteRequestSrc = `import "std/system";
import "std/mitigations";

function main(): i32 {
  for row in mitigations.manifest() {
    if (row.name == "mte") {
      print(row.line());
    }
  }
  print("ctl " + system.process_control(56).to_string());
  return 0;
}
`

// A hardened arm64-linux program asks the kernel for the tagged address ABI
// and synchronous tag-check faults at startup. Where the kernel refuses, the
// program runs as before. A plain build does not ask.
func TestSelfHostMteRequest(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the MTE request needs a Linux host")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	_, qemu := arm64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(mteRequestSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	// movz x1, #0xfff3 and movk x1, #0x7, lsl #16: the tagged address ABI,
	// the synchronous check mode and the tag mask 0xfffe.
	request := []byte{0x61, 0xfe, 0x9f, 0xd2, 0xe1, 0x00, 0xa0, 0xf2}
	for _, tc := range []struct {
		name, flag, harden string
	}{
		{"plain", "", "no"},
		{"hard", "-harden", "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(dir, tc.name)
			args := []string{"-target", "arm64-linux", "-o", bin, src, stdlib}
			if tc.flag != "" {
				args = append([]string{tc.flag}, args...)
			}
			if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			img, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Contains(img, request); got != (tc.harden == "yes") {
				t.Fatalf("the image asks for MTE: %t, want %t", got, tc.harden == "yes")
			}
			out, err := runArm64Bin(qemu, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) != 2 {
				t.Fatalf("output %q, want the mte row and the control word", out)
			}
			row, ctl := lines[0], lines[1]
			t.Logf("%s; %s", row, ctl)
			for _, cell := range []string{"compiled=" + tc.harden, "requested=" + tc.harden} {
				if !strings.Contains(row, " "+cell+" ") {
					t.Errorf("row %q lacks %s", row, cell)
				}
			}
			if !strings.Contains(row, " supported=yes ") {
				// The kernel refuses the request and the program runs as before.
				if strings.Contains(row, " enabled=yes ") {
					t.Errorf("row %q: MTE is enabled where it is not supported", row)
				}
				return
			}
			wantCtl, wantEnabled := "ctl 0", "enabled=no"
			if tc.harden == "yes" {
				wantCtl, wantEnabled = "ctl 524275", "enabled=yes"
			}
			if ctl != wantCtl || !strings.Contains(row, " "+wantEnabled+" ") {
				t.Errorf("got %q and %q, want %s and %s", row, ctl, wantEnabled, wantCtl)
			}
		})
	}
}

const mteArenaSrc = `import "std/mitigations";

function main(): i32 {
  for row in mitigations.manifest() {
    if (row.name == "mte") {
      print(row.line());
    }
  }
  unsafe {
    let p: usize = __alloc(64);
    __store_i64(p, 41i64);
    print("plain " + __load_i64(p).to_string());
    let q: usize = p ^ (1usize << 56);
    print("tagged " + __load_i64(q).to_string());
  }
  return 0;
}
`

// Where the process has a tag check mode, the arena of a hardened
// arm64-linux program is a tagged mapping. A load through a pointer whose
// tag differs from the tag of the memory then faults: the program writes
// "fern: memory tag mismatch" and a backtrace, and ends by SIGSEGV. The load
// through the pointer that the allocator returned is the control. A plain build, and a
// process without the mode, ignore the top byte of the pointer.
func TestSelfHostMteArena(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the tagged arena needs a Linux host")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	_, qemu := arm64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(mteArenaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, flag string }{
		{"plain", ""},
		{"hard", "-harden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(dir, tc.name)
			args := []string{"-target", "arm64-linux", "-o", bin, src, stdlib}
			if tc.flag != "" {
				args = append([]string{tc.flag}, args...)
			}
			if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			out, err := runArm64Bin(qemu, bin).CombinedOutput()
			text := string(out)
			lines := strings.Split(text, "\n")
			if len(lines) < 2 || !strings.HasPrefix(lines[0], "mte ") || lines[1] != "plain 41" {
				t.Fatalf("output %q (%v), want the mte row and the control load", text, err)
			}
			t.Logf("%s", lines[0])
			if strings.Contains(lines[0], " enabled=yes ") {
				if err == nil || strings.Contains(text, "tagged 41") {
					t.Fatalf("the load through the wrong tag did not fault: %v\n%s", err, text)
				}
				if got := signalOf(err); got != syscall.SIGSEGV || !strings.Contains(text, "\nfern: memory tag mismatch\nbacktrace:\n  0x") {
					t.Fatalf("ended by %v (%v), want SIGSEGV after the tag report\n%s", got, err, text)
				}
				return
			}
			if err != nil || lines[2] != "tagged 41" {
				t.Fatalf("no tag check mode, and the tagged load failed: %v\n%s", err, text)
			}
		})
	}
}

// The seccomp filter kills a PR_SET_TAGGED_ADDR_CTRL, so the startup of a
// hardened program in the sandbox makes the request before it installs the
// filter. The query that the arena makes later passes the filter.
func TestSelfHostMteRequestBeforeSandbox(t *testing.T) {
	asmPath := filepath.Join(t.TempDir(), "out.s")
	if out, ok := sandboxCompile(t, "arm64-linux", sandboxRuleProg, true, "-harden", "-emit", "asm", "-o", asmPath); !ok {
		t.Fatalf("compile:\n%s", out)
	}
	b, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatal(err)
	}
	asm := string(b)
	if first, _, _ := strings.Cut(asm, "\n"); strings.TrimSpace(first) != arm64Arch+"+memtag" {
		t.Errorf("the first line is %q, want the baseline with +memtag", first)
	}
	start := strings.Index(asm, "\n_start:\n")
	if start < 0 {
		t.Fatal("the asm has no _start")
	}
	request := strings.Index(asm[start:], "    movk x1, #0x7, lsl #16\n")
	install := strings.Index(asm[start:], "    bl __fern_seccomp_install\n")
	if request < 0 || install < 0 || request > install {
		t.Fatalf("the MTE request is at %d and the filter install at %d, want the request first", request, install)
	}
	const arch, prctl, kill, allow = 0xC00000B7, 167, 0x80000000, 0x7FFF0000
	f := parseSandboxFilter(t, asm)
	if got := runSandboxFilter(t, f, arch, prctl, [6]uint64{55, 0x7fff3}); got != kill {
		t.Errorf("the filter answers %#x to PR_SET_TAGGED_ADDR_CTRL, want the kill", got)
	}
	if got := runSandboxFilter(t, f, arch, prctl, [6]uint64{56}); got != allow {
		t.Errorf("the filter answers %#x to PR_GET_TAGGED_ADDR_CTRL, want the allow", got)
	}
}

const mteTaggedFreeSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __free(p | (5usize << 56), 64);
    print("tagged free");
    __free(p, 64);
    print("freed a block twice");
    return 0;
  }
}
`

// A raw free strips the tag from the top byte before it compares the
// address with the arena. The free of a pointer with a wrong tag thus frees
// the block of the untagged address, and a second free of that address aborts
// as a double free. Without the strip the first free aborts as outside the heap.
func TestSelfHostMteTaggedFree(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, profile := range []string{"release", "-harden", "-sanitize"} {
		t.Run(profile, func(t *testing.T) {
			var flags []string
			if profile != "release" {
				flags = []string{profile}
			}
			stdout, stderr, code := runRawFreeProbe(t, cli, qemu, "arm64-linux", mteTaggedFreeSrc, flags...)
			if code != 134 || stdout != "tagged free\n" || !strings.Contains(stderr, "fern: release of memory that is already free\n") {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 134 after the tagged free with the double-free cause", code, stdout, stderr)
			}
		})
	}
}

const mteGranuleSrc = `function main(): i32 {
  unsafe {
    let a: usize = __alloc(8);
    let b: usize = __alloc(24);
    let c: usize = __alloc(40);
    __free(b, 24);
    let d: usize = __alloc(32);
    print("low bits " + ((a | b | c) & 15usize).to_string());
    print(if (d << 8 == b << 8) { "reused" } else { "fresh" });
    return 0;
  }
}
`

// Under -harden on arm64-linux each block is a whole number of 16-byte
// granules, the unit of a memory tag. Blocks of 8, 24 and 40 bytes from the
// bump then start on a granule. A freed block of 24 bytes is a block of 32,
// so the next allocation of 32 bytes takes it. The release build, with
// blocks of whole words, is the control.
func TestSelfHostMteGranuleBlocks(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, tc := range []struct{ profile, want string }{
		{"release", "low bits 8\nfresh\n"},
		{"-harden", "low bits 0\nreused\n"},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			var flags []string
			if tc.profile != "release" {
				flags = []string{tc.profile}
			}
			stdout, stderr, code := runRawFreeProbe(t, cli, qemu, "arm64-linux", mteGranuleSrc, flags...)
			if code != 0 || stdout != tc.want {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and %q", code, stdout, stderr, tc.want)
			}
		})
	}
}

const mteTaggedShadowSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __store_u8(p + 40usize, 7);
    __store_u8(q + 40usize, 9);
    __free(p, 64);
    print(__load_u8((q | (5usize << 56)) + 40usize).to_string());
    print(__load_u8((p | (5usize << 56)) + 40usize).to_string());
    __free(q, 64);
  }
  return 0;
}
`

// The -sanitize shadow check strips the tag from the top byte before it
// compares the address with the arena. A read of a released block through a
// tagged pointer thus reports, and a read of a live block through a tagged
// pointer does not. Without the strip the tagged address is above the arena,
// and the read of the released block passes. The release build is the control.
func TestSelfHostMteTaggedSanitizerRead(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	const report = "fern-sanitizer: use-after-free (a released block was read)"
	stdout, stderr, code := runRawFreeProbe(t, cli, qemu, "arm64-linux", mteTaggedShadowSrc, "-sanitize")
	if code != 124 || stdout != "9\n" || !strings.Contains(stderr, report) {
		t.Fatalf("-sanitize: exit %d, stdout %q, stderr %q; want 124 after the live read, with the use-after-free report", code, stdout, stderr)
	}
	stdout, stderr, code = runRawFreeProbe(t, cli, qemu, "arm64-linux", mteTaggedShadowSrc)
	if code != 0 || !strings.HasPrefix(stdout, "9\n") || strings.Contains(stderr, "fern-sanitizer") {
		t.Fatalf("release: exit %d, stdout %q, stderr %q; want exit 0 with no report", code, stdout, stderr)
	}
}

const mteBoxSrc = `import "std/mitigations";

struct Node {
  value: i64,
  rest: i64[],
}

function build(n: i64): Node[] {
  let out: Node[] = [];
  for i in 0i64..n {
    out = out.append(Node { value: i, rest: [i, i + 1i64, i + 2i64] });
  }
  return out;
}

function main(): i32 {
  for row in mitigations.manifest() {
    if (row.name == "mte") {
      print(row.line());
    }
  }
  let total = 0i64;
  let text = "";
  for round in 0i64..40i64 {
    let nodes = build(100i64 + round);
    for n in nodes {
      total += n.value + n.rest[2];
    }
    text = text + round.to_string();
  }
  print("total " + total.to_string() + " " + text.len().to_string());
  unsafe {
    let seen = 0usize;
    for i in 0..64 {
      let p: usize = __alloc(48);
      seen = seen | (1usize << (p >> 56));
      __free(p, 48);
    }
    print(if (seen == 1usize) { "untagged" } else if (seen & 1usize == 0usize) { "tagged" } else { "mixed" });
  }
  return 0;
}
`

// Where the process has a tag check mode, each block of a hardened
// arm64-linux program has a tag from 1 to 15 in the top byte of its address.
// The boxes, arrays and strings of the program then work through tagged
// addresses, and each block that the program releases gets tag 0 again before
// its next owner. A plain build, and a process without the mode, have no tag.
// A build with -sanitize has no tag either: its quarantine reads and links
// the released blocks.
func TestSelfHostMteBlockTags(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, profile := range []string{"release", "-harden", "-harden -sanitize"} {
		t.Run(profile, func(t *testing.T) {
			var flags []string
			if profile != "release" {
				flags = strings.Fields(profile)
			}
			stdout, stderr, code := runRawFreeProbe(t, cli, qemu, "arm64-linux", mteBoxSrc, flags...)
			lines := strings.Split(stdout, "\n")
			if code != 0 || len(lines) != 4 || lines[1] != "total 581320 70" {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and the total", code, stdout, stderr)
			}
			want := "untagged"
			if profile == "-harden" && strings.Contains(lines[0], " enabled=yes ") {
				want = "tagged"
			}
			if lines[2] != want {
				t.Fatalf("the blocks are %s, want %s on %q", lines[2], want, lines[0])
			}
		})
	}
}

const mteFaultHead = `import "std/mitigations";

function main(): i32 {
  for row in mitigations.manifest() {
    if (row.name == "mte") {
      print(row.line());
    }
  }
  unsafe {
`

// Each case prints "control" and a value from a load that the tags allow,
// then makes the load that the tags must refuse.
var mteFaultCases = []struct{ name, body, control string }{
	// A pointer keeps the tag of its block after the release, and the
	// released block has tag 0.
	{"use_after_free", `    let p: usize = __alloc(64);
    __store_i64(p, 41i64);
    print("control " + __load_i64(p).to_string());
    __free(p, 64);
    print("stale " + __load_i64(p).to_string());
`, "control 41"},
	// A block of 24 bytes takes two granules. The last word of the second
	// granule has the tag of the block. The granule after the block is not
	// allocated and has tag 0.
	{"read_past_block", `    let p: usize = __alloc(24);
    __store_i64(p + 24usize, 7i64);
    print("control " + __load_i64(p + 24usize).to_string());
    print("stale " + __load_i64(p + 32usize).to_string());
`, "control 7"},
	// The next owner of a released block gets a new tag. The pointer of the
	// first owner faults unless the two tags are equal, which is 1 case in 15.
	// The block is the only one on the free list of its size.
	{"retag_after_free", `    let p: usize = __alloc(1200);
    __free(p, 1200);
    let q: usize = __alloc(1200);
    __store_i64(q, 9i64);
    print("control " + __load_i64(q).to_string() + " " + (if (p << 8 == q << 8) { "reused" } else { "fresh" }) + " " + (if (p == q) { "collision" } else { "distinct" }));
    print("stale " + __load_i64(p).to_string());
`, "control 9 reused "},
}

// Under -harden on arm64-linux, where the process has a tag check mode, a
// load through a pointer of a released block, a load past the last granule of
// a block, and a load through the pointer of an earlier owner each fault:
// the program writes "fern: memory tag mismatch" and ends by SIGSEGV. The
// control load of each case passes. When the new owner draws the tag of the
// earlier owner, the two pointers are equal and the load passes: the tag
// collision that 4 bits allow. A process without the mode runs each load.
func TestSelfHostMteFaults(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the tag check needs a Linux host")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	_, qemu := arm64Tooling(t)
	for _, tc := range mteFaultCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(src, []byte(mteFaultHead+tc.body+"  }\n  return 0;\n}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "main")
			if msg, err := exec.Command(cli, "-harden", "-target", "arm64-linux", "-o", bin, src, stdlib).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			out, err := runArm64Bin(qemu, bin).CombinedOutput()
			text := string(out)
			lines := strings.Split(text, "\n")
			if len(lines) < 3 || !strings.HasPrefix(lines[0], "mte ") || !strings.HasPrefix(lines[1], tc.control) {
				t.Fatalf("output %q (%v), want the mte row and %q", text, err, tc.control)
			}
			t.Logf("%s; %s", lines[0], lines[1])
			if !strings.Contains(lines[0], " enabled=yes ") || strings.HasSuffix(lines[1], " collision") {
				if err != nil || !strings.HasPrefix(lines[2], "stale ") {
					t.Fatalf("no tag refuses the load, and it failed: %v\n%s", err, text)
				}
				return
			}
			if err == nil || strings.Contains(text, "\nstale ") {
				t.Fatalf("the load did not fault: %v\n%s", err, text)
			}
			if got := signalOf(err); got != syscall.SIGSEGV || !strings.Contains(text, "\nfern: memory tag mismatch\nbacktrace:\n  0x") {
				t.Fatalf("ended by %v (%v), want SIGSEGV after the tag report\n%s", got, err, text)
			}
		})
	}
}
