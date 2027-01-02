package e2ecompiler

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The atomics of #14258: an acquire load, a release store, and a sequentially
// consistent fetch-and-add and compare-and-swap of the 64-bit word at an
// address.
const atomicsSrc = `function main(): i32 {
  unsafe {
    let p = __alloc(16) as usize;
    __atomic_store("64.release", p, 5i64);
    let old = __atomic_add("64.seqcst", p, 2i64);
    let seen = __atomic_cas("64.seqcst", p, 7i64, 9i64);
    return (__atomic_load("64.acquire", p) + old + seen) as i32;
  }
}
`

func TestSelfHostAtomicsEmit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	wantInOrder(t, "arm64-kernel", emitKernelAsm(t, cli, "arm64-kernel", kernelRAM, atomicsSrc), []string{
		"    stlr x10, [x9]\n",
		"    ldaddal x10, x0, [x9]\n",
		"    casal x0, x10, [x9]\n",
		"    ldar x0, [x9]\n",
	})
	wantInOrder(t, "x86-64-kernel", emitKernelAsm(t, cli, "x86-64-kernel", kernelX86RAM, atomicsSrc), []string{
		"    movq %rdx, (%rcx)\n",
		"    lock xaddq %rax, (%rcx)\n",
		"    lock cmpxchgq %rdx, (%rcx)\n",
		"    movq (%rcx), %rax\n",
	})
}

// A message handoff: the data store comes before the release store of the
// flag, and the data load after the acquire load that sees the flag. No pass
// may move a plain access across an atomic one, or the receiver can read the
// data before the sender wrote it.
const atomicsOrderSrc = `@noinline
function send(data: usize, flag: usize): () {
  unsafe {
    __store_i64(data, 42i64);
    __atomic_store("64.release", flag, 1i64);
  }
}

@noinline
function receive(data: usize, flag: usize): i64 {
  unsafe {
    while (__atomic_load("64.acquire", flag) == 0i64) {}
    return __load_i64(data);
  }
}

function main(): i32 {
  unsafe {
    let p = __alloc(16) as usize;
    send(p, p + 8 as usize);
    return receive(p, p + 8 as usize) as i32;
  }
}
`

// The body of the function at label in the assembly text.
func asmBody(t *testing.T, text, label string) string {
	t.Helper()
	i := strings.Index(text, label+":\n")
	if i < 0 {
		t.Fatalf("no %s in the assembly", label)
	}
	body := text[i+len(label)+2:]
	if j := strings.Index(body, ".cfi_endproc"); j >= 0 {
		body = body[:j]
	}
	return body
}

func TestSelfHostAtomicsKeepOrder(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, c := range []struct {
		target, ram, release, acquire string
		store, load                   *regexp.Regexp
	}{
		{"arm64-kernel", kernelRAM, "    stlr ", "    ldar ", regexp.MustCompile(`\n    str x\d+, \[x\d+`), regexp.MustCompile(`\n    ldr x\d+, \[x\d+`)},
		{"x86-64-kernel", kernelX86RAM, "    movq %rdx, (%rcx)\n", "    movq (%rcx), %rax\n", regexp.MustCompile(`\n    movq %\w+, \d*\(%\w+\)\n`), regexp.MustCompile(`\n    movq \d*\(%\w+\), %\w+\n`)},
	} {
		text := emitKernelAsm(t, cli, c.target, c.ram, atomicsOrderSrc)
		send := asmBody(t, text, "__fn_send")
		r := strings.Index(send, c.release)
		if s := c.store.FindStringIndex(send); r < 0 || s == nil || s[0] > r {
			t.Errorf("%s: send has no data store before the release:\n%s", c.target, send)
		}
		receive := asmBody(t, text, "__fn_receive")
		a := strings.Index(receive, c.acquire)
		if a < 0 || !c.load.MatchString(receive[a+len(c.acquire):]) {
			t.Errorf("%s: receive has no data load after the acquire:\n%s", c.target, receive)
		}
	}
}

// The atomics need an unsafe block, as the other raw accesses do, and a form
// that the intrinsic permits. A fence accesses no memory, so it needs no block.
func TestSelfHostAtomicsRefusals(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	const outside = "function main(): i32 {\n  return __atomic_load(\"64.acquire\", 0x1000 as usize) as i32;\n}\n"
	bare := filepath.Join(dir, "outside.fern")
	if err := os.WriteFile(bare, []byte(outside), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := cli.compileCmd("arm64-kernel", filepath.Join(dir, "outside.elf"), bare, "-ram", kernelRAM).CombinedOutput()
	if err == nil || !strings.Contains(string(msg), "E095") {
		t.Errorf("outside unsafe: err %v; want E095 in:\n%s", err, msg)
	}
	if got := goCheckerCodes(t, t.TempDir(), outside); !slices.Contains(got, "E095") {
		t.Errorf("outside unsafe: Go checker codes = %v, want E095", got)
	}
	for call, want := range map[string]string{
		`__atomic_load("64.release", p)`:          "relaxed, acquire or seqcst",
		`__atomic_store("32.acquire", p, 1i64)`:   "relaxed, release or seqcst",
		`__atomic_add("24.seqcst", p, 1i64)`:      "the width 8, 16, 32 or 64",
		`__atomic_or("64", p, 1i64)`:              "the width 8, 16, 32 or 64",
		`__atomic_cas("seqcst", p, 1i64, 2i64)`:   "the width 8, 16, 32 or 64",
		`__atomic_swap("8.seq" + "cst", p, 1i64)`: "a string literal",
		`__atomic_fence("relaxed")`:               "acquire, release or seqcst",
		`__atomic_fence("64.seqcst")`:             "acquire, release or seqcst",
	} {
		prog := "function main(): i32 {\n  unsafe {\n    let p = __alloc(8);\n    " + call + ";\n  }\n  0\n}\n"
		src := filepath.Join(dir, "form.fern")
		if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
			t.Fatal(err)
		}
		msg, err := cli.compileCmd("x86-64-linux", filepath.Join(dir, "form"), src).CombinedOutput()
		if err == nil || !strings.Contains(string(msg), "E038") || !strings.Contains(string(msg), want) {
			t.Errorf("%s: err %v; want E038 with %q in:\n%s", call, err, want, msg)
		}
		if got := goCheckerCodes(t, t.TempDir(), prog); !slices.Contains(got, "E038") {
			t.Errorf("%s: Go checker codes = %v, want E038", call, got)
		}
	}
	const fence = "function main(): i32 {\n  __atomic_fence(\"seqcst\");\n  0\n}\n"
	if got := goCheckerCodes(t, t.TempDir(), fence); len(got) != 0 {
		t.Errorf("a fence outside unsafe: Go checker codes = %v, want none", got)
	}
	if out, code := cli.exitOf(t, fence, "x86-64-linux"); code != 0 {
		t.Errorf("a fence outside unsafe: exit %d, want 0\n%s", code, out)
	}
}

// A hosted program shares a word with a thread of its host, such as the audio
// thread of Android, through the atomics. The store gives 5, fetch_add gives
// the old 5 and leaves 7, and cas gives the old 7 and leaves 9: 9 + 5 + 7.
func TestSelfHostAtomicsHosted(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		if stderr, code := cli.exitOf(t, atomicsSrc, target); code != 21 {
			t.Errorf("%s: exit %d, want 21\n%s", target, code, stderr)
		}
	}
	// The compiler also assembles and links the arm64 binary itself.
	_, qemu := arm64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(atomicsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "prog")
	if msg, err := cli.compileCmd("arm64-linux", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("arm64-linux: %v\n%s", err, msg)
	}
	cmd := runArm64Bin(qemu, bin)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 21 {
		t.Errorf("arm64-linux: exit %d, want 21\n%s", code, out)
	}
}

// Under -sanitize each atomic checks that its address is a multiple of its size. An
// aligned program stays silent, and each atomic at an address 4 bytes past a
// word reports and exits with 124, on both hosted targets.
func TestSelfHostSanitizeMisalignedAtomic(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const report = "fern-sanitizer: misaligned atomic (an atomic access of an address that is not a multiple of its size)\n"
	aligned := strings.Replace(atomicsSrc, "return (", "let r = (", 1)
	aligned = strings.Replace(aligned, ") as i32;\n", ") as i32;\n    __free(p, 16);\n    return r;\n", 1)
	ops := map[string]string{
		"load":      "__atomic_load(\"64.acquire\", q)",
		"store":     "__atomic_store(\"64.release\", q, 1i64)",
		"fetch_add": "__atomic_add(\"64.seqcst\", q, 1i64)",
		"cas":       "__atomic_cas(\"64.seqcst\", q, 0i64, 1i64)",
		"swap 32":   "__atomic_swap(\"32.relaxed\", p + 2, 1i64)",
		"and 16":    "__atomic_and(\"16.acquire\", p + 1, 1i64)",
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		if stderr, code := cli.exitOf(t, aligned, target, "FERN_SANITIZE=1"); code != 21 || strings.Contains(stderr, "fern-sanitizer:") {
			t.Errorf("%s aligned: exit %d, want 21 and no report\n%s", target, code, stderr)
		}
		for name, call := range ops {
			src := "function main(): i32 {\n  unsafe {\n    let p = __alloc(16) as usize;\n    let q = p + 4 as usize;\n    " + call + ";\n  }\n  return 0;\n}\n"
			stderr, code := cli.exitOf(t, src, target, "FERN_SANITIZE=1")
			if code != 124 || !strings.HasPrefix(stderr, report) {
				t.Errorf("%s %s: exit %d, want 124 with the misaligned-atomic report\n%s", target, name, code, stderr)
			}
		}
	}
}

// An ordinary raw load or store accepts any address, so -sanitize checks only
// the atomics. Each access here crosses a word at an odd offset.
const misalignedRawSrc = `function main(): i32 {
  unsafe {
    let p = __alloc(32) as usize;
    __store_i64(p + 3 as usize, 1234567890123i64);
    __store_i32(p + 13 as usize, 77);
    let a = __load_i64(p + 3 as usize);
    let b = __load_i32(p + 13 as usize);
    __free(p, 32);
    if (a == 1234567890123i64 && b == 77) {
      return 21;
    }
    return 1;
  }
}
`

func TestSelfHostSanitizeAcceptsMisalignedRawAccess(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		for _, env := range [][]string{{"FERN_SANITIZE=1"}, nil} {
			if stderr, code := cli.exitOf(t, misalignedRawSrc, target, env...); code != 21 || strings.Contains(stderr, "fern-sanitizer:") {
				t.Errorf("%s %v: exit %d, want 21 and no report\n%s", target, env, code, stderr)
			}
		}
	}
}

// The values on one core: fetch_add and cas give the old word, a cas with a
// stale expected word changes nothing, and the acquire load sees the last
// write.
const atomicsBootSrc = `import "./board";

function show(): () {
  unsafe {
    let p = __alloc(16) as usize;
    __atomic_store("64.release", p, 5i64);
    let a = __atomic_add("64.seqcst", p, 2i64);
    let b = __atomic_cas("64.seqcst", p, 7i64, 9i64);
    let c = __atomic_cas("64.seqcst", p, 7i64, 11i64);
    let d = __atomic_load("64.acquire", p);
    print("atomics " + a.to_string() + " " + b.to_string() + " " + c.to_string() + " " + d.to_string());
  }
}
`

func TestSelfHostKernelAtomicsOnQemu(t *testing.T) {
	qemu := e2eharness.QemuSystem(t, "qemu-system-aarch64")
	cli := buildSelfHostCLI(t)
	src := writeTickProgram(t, kernelBoardSrc, atomicsBootSrc+"\nfunction main(): i32 {\n  show();\n  board.power_off_hvc();\n  return 0;\n}\n")
	out := filepath.Join(t.TempDir(), "kernel.elf")
	if msg, err := cli.compileCmd("arm64-kernel", out, src, "-ram", kernelRAM).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, msg)
	}
	console, err := bootQemu(t, qemu, "-M", "virt", "-cpu", e2eharness.Arm64BaselineCPU, "-m", "128M",
		"-nographic", "-monitor", "none", "-nic", "none", "-kernel", out)
	if err != nil {
		t.Fatalf("qemu: %v; console:\n%s", err, console)
	}
	if !strings.Contains(string(console), "atomics 5 7 9 9\n") {
		t.Errorf("console:\n%s\nwant \"atomics 5 7 9 9\"", console)
	}
}

// main exits through isa-debug-exit with 16, so qemu exits with 33.
func TestSelfHostKernelX86AtomicsOnQemu(t *testing.T) {
	qemu := e2eharness.QemuSystem(t, "qemu-system-x86_64")
	cli := buildSelfHostCLI(t)
	src := writeTickProgram(t, kernelX86BoardSrc, atomicsBootSrc+"\nfunction main(): i32 {\n  show();\n  board.exit_qemu(16);\n  return 0;\n}\n")
	out := filepath.Join(t.TempDir(), "kernel.elf")
	if msg, err := cli.compileCmd("x86-64-kernel", out, src, "-ram", kernelX86RAM).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, msg)
	}
	console, err := bootQemu(t, qemu, "-M", "microvm", "-cpu", e2eharness.X86_64BaselineCPU, "-m", "128M",
		"-nodefaults", "-no-user-config", "-nographic", "-serial", "stdio",
		"-device", "isa-debug-exit,iobase=0xf4,iosize=4", "-kernel", out, "-append", "fern=pvh")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 33 {
		t.Fatalf("qemu: %v, want exit status 33 from isa-debug-exit; console:\n%s", err, console)
	}
	if !strings.Contains(string(console), "atomics 5 7 9 9\n") {
		t.Errorf("console:\n%s\nwant \"atomics 5 7 9 9\"", console)
	}
}

// everyAtomic is a program that runs each operation at each width with each
// order, and the lines that it must print: the value that the operation gave,
// and the 64-bit word after it. The bytes above the width keep their values.
func everyAtomic() (string, string) {
	const word, operand, next = uint64(0x0182838485868788), uint64(0x0f0f0f0f0f0f0ff1), uint64(0x1122334455667788)
	var src, want strings.Builder
	src.WriteString("function main(): i32 {\n  unsafe {\n    let p = __alloc(8);\n")
	for _, bits := range []uint{8, 16, 32, 64} {
		mask := ^uint64(0) >> (64 - bits)
		for _, op := range []string{"load", "store", "swap", "add", "and", "or", "cas", "failed cas"} {
			for _, order := range []string{"relaxed", "acquire", "release", "seqcst"} {
				if op == "load" && order == "release" || op == "store" && order == "acquire" {
					continue
				}
				old := word & mask
				result, after := old, old
				args := fmt.Sprintf(", %di64", operand)
				switch op {
				case "load":
					args = ""
				case "store":
					result, after = 0, operand
				case "swap":
					after = operand
				case "add":
					after = old + operand
				case "and":
					after = old & operand
				case "or":
					after = old | operand
				case "cas":
					args, after = fmt.Sprintf(", %di64, %di64", word, next), next
				case "failed cas":
					args = fmt.Sprintf(", %di64, %di64", word+1, next)
				}
				call := fmt.Sprintf("__atomic_%s(\"%d.%s\", p%s)", strings.TrimPrefix(op, "failed "), bits, order, args)
				fmt.Fprintf(&src, "    __store_i64(p, %di64);\n", word)
				if op == "store" {
					fmt.Fprintf(&src, "    %s;\n    print(\"%s %d %s 0 \" + __load_i64(p).to_string());\n", call, op, bits, order)
				} else {
					fmt.Fprintf(&src, "    print(\"%s %d %s \" + (%s).to_string() + \" \" + __load_i64(p).to_string());\n", op, bits, order, call)
				}
				fmt.Fprintf(&want, "%s %d %s %d %d\n", op, bits, order, int64(result), int64(word&^mask|after&mask))
			}
		}
	}
	src.WriteString("    __free(p, 8);\n  }\n  __atomic_fence(\"acquire\");\n  __atomic_fence(\"release\");\n  __atomic_fence(\"seqcst\");\n  0\n}\n")
	return src.String(), want.String()
}

func TestSelfHostAtomicsEveryForm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	prog, want := everyAtomic()
	src := filepath.Join(t.TempDir(), "every.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(t.TempDir(), "shared.wasm")
	if msg, err := cli.compileCmd("wasm32-wasi", shared, src, "-emit", "command-module", "-shared-memory", "-heap-limit", "64M").CombinedOutput(); err != nil {
		t.Fatalf("-shared-memory: %v\n%s", err, msg)
	}
	_, qemu := arm64Tooling(t)
	for name, cmd := range map[string]*exec.Cmd{
		"interp":               exec.Command(e2eharness.BuildLangBinForInterp(t), "-run", src),
		"self-host interp":     runX86_64Bin(cli.runner, cli.bin, "-run", src, cli.stdlib),
		"x86-64-linux":         runX86_64Bin(cli.runner, cli.x86Binary(t, src)),
		"arm64-linux":          runArm64Bin(qemu, cli.arm64Binary(t, src)),
		"wasm32-wasi":          exec.Command(wasmtime, "run", cli.wasmComponent(t, src)),
		"wasm32-wasi sanitize": exec.Command(wasmtime, "run", cli.wasmComponentWith(t, src, []string{"-sanitize"})),
		"wasm shared memory":   exec.Command(wasmtime, "run", "-W", "threads=y,shared-memory=y", shared),
	} {
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, stderr.String())
			continue
		}
		if string(out) != want {
			got, lines := strings.Split(string(out), "\n"), strings.Split(want, "\n")
			for i, line := range lines {
				if i >= len(got) || got[i] != line {
					t.Errorf("%s: line %d of %d is %q, want %q", name, i+1, len(got), got[min(i, len(got)-1)], line)
					break
				}
			}
		}
	}
}

// -shared-memory makes the memory of a core module shared. A shared memory has
// a maximum, which is the heap limit, or 4 GiB.
func TestSelfHostSharedMemoryFlag(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte("function main(): i32 { 0 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args    []string
		limits  byte
		maximum uint64
	}{
		{[]string{"-emit", "core-module"}, 0, 0},
		{[]string{"-emit", "core-module", "-shared-memory"}, 3, 65536},
		{[]string{"-emit", "command-module", "-shared-memory", "-heap-limit", "64M"}, 3, 1024},
	} {
		out := filepath.Join(dir, "main.wasm")
		if msg, err := cli.compileCmd("wasm32-wasi", out, src, c.args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c.args, err, msg)
		}
		wasm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		limits, maximum := wasmMemoryLimits(t, wasm)
		if limits != c.limits || maximum != c.maximum {
			t.Errorf("%v: limits flag %d and maximum %d, want %d and %d", c.args, limits, maximum, c.limits, c.maximum)
		}
	}
	for _, args := range [][]string{{"wasm32-wasi"}, {"x86-64-linux"}} {
		msg, err := cli.compileCmd(args[0], filepath.Join(dir, "refused"), src, "-shared-memory").CombinedOutput()
		if err == nil || !strings.Contains(string(msg), "-shared-memory needs -emit core-module or -emit command-module") {
			t.Errorf("%v: err %v; want the refusal of -shared-memory in:\n%s", args, err, msg)
		}
	}
}

// wasmMemoryLimits gives the flag and the maximum of the memory of a core
// module. The maximum is 0 when the memory has none.
func wasmMemoryLimits(t *testing.T, wasm []byte) (byte, uint64) {
	t.Helper()
	at := 8
	leb := func() uint64 {
		v, n := binary.Uvarint(wasm[at:])
		at += n
		return v
	}
	for at < len(wasm) {
		id := wasm[at]
		at++
		size := int(leb())
		if id != 5 {
			at += size
			continue
		}
		leb()
		flag := wasm[at]
		at++
		leb()
		if flag&1 == 0 {
			return flag, 0
		}
		return flag, leb()
	}
	t.Fatal("the module has no memory section")
	return 0, 0
}
