package e2ecompiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const freestandingLibSrc = `function add(a: i32, b: i32): i32 {
  return a + b;
}

function env(x: i32): i32 {
  return x + 1;
}

function total(n: i32): i32 {
  let xs: i32[] = [];
  let i = 0;
  while (i < n) {
    xs = xs.append(i);
    i += 1;
  }
  let t = 0;
  for x in xs {
    t += x;
  }
  return t;
}
`

var (
	freestandingSyscallRe = regexp.MustCompile(`(?m)^\s+(svc|syscall)\b`)
	freestandingStartRe   = regexp.MustCompile(`(?m)^(_start:|\s+\.globl _start$)`)
)

// The trap instruction each ISA's runtime stops at when it has no host.
var freestandingTrap = map[string]string{"x86-64-freestanding": "ud2", "arm64-freestanding": "brk #1"}

func emitFreestanding(t *testing.T, cli *selfHostCLI, target, src string, env ...string) (string, string, error) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "lib.fern")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lib.s")
	cmd := cli.compileCmd(target, out, in, "-export", "add,total,env", "-emit", "asm")
	cmd.Env = append(os.Environ(), env...)
	msg, err := cmd.CombinedOutput()
	if err != nil {
		return "", string(msg), err
	}
	asm, rerr := os.ReadFile(out)
	if rerr != nil {
		t.Fatal(rerr)
	}
	return string(asm), string(msg), nil
}

// A freestanding artifact has no process entry and makes no syscall. Its
// embedder seeds the heap and calls the exports, and every host-shaped stop
// is a trap.
func TestSelfHostFreestandingEmitsNoHost(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-freestanding", "arm64-freestanding"} {
		t.Run(target, func(t *testing.T) {
			asm, msg, err := emitFreestanding(t, cli, target, freestandingLibSrc)
			if err != nil {
				t.Fatalf("emit: %v\n%s", err, msg)
			}
			if m := freestandingSyscallRe.FindString(asm); m != "" {
				t.Errorf("the artifact makes a syscall (%q); a freestanding target has no kernel", strings.TrimSpace(m))
			}
			if freestandingStartRe.MatchString(asm) {
				t.Error("the artifact defines _start; nothing enters a freestanding artifact as a process")
			}
			if strings.Contains(asm, "__fern_busy") {
				t.Error("the export entries take the busy lock; only one context calls a freestanding artifact")
			}
			for _, want := range []string{".globl __fern_heap_init", ".globl add", "\nadd:\n", ".globl total", "\ntotal:\n", ".globl env", "\nenv:\n"} {
				if !strings.Contains(asm, want) {
					t.Errorf("the artifact has no %q", strings.TrimSpace(want))
				}
			}
			if !strings.Contains(asm, "__fern_report:\n__fern_halt:\n    "+freestandingTrap[target]+"\n") {
				t.Errorf("__fern_report is not a %s trap", freestandingTrap[target])
			}
			// A board that steps over a trap, to resume after a fault, must
			// reach a trap again and not the code after the stop.
			trap := "    " + freestandingTrap[target] + "\n"
			stop := trap + "    " + map[string]string{"x86-64-freestanding": "jmp", "arm64-freestanding": "b"}[target] + " __fern_halt\n"
			if traps, stops := strings.Count(asm, trap), strings.Count(asm, stop); traps != stops {
				t.Errorf("%d of %d traps are not followed by a branch to __fern_halt", traps-stops, traps)
			}
		})
	}
}

// A switch that writes a report needs a host, so the build stops and names
// the syscall instead of emitting it. No warning says that the build carries
// no checks, because there is no build.
func TestSelfHostFreestandingRefusesHostedRuntime(t *testing.T) {
	cli := buildSelfHostCLI(t)
	lib := filepath.Join(t.TempDir(), "lib.fern")
	if err := os.WriteFile(lib, []byte(freestandingLibSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	kernel := writeTickProgram(t, tickBoardSrc, tickMainSrc)
	switches := []struct {
		name  string
		env   []string
		flags []string
	}{
		{"FERN_LEAKCHECK", []string{"FERN_LEAKCHECK=1"}, nil},
		{"FERN_SANITIZE", []string{"FERN_SANITIZE=1"}, nil},
		{"flag", nil, []string{"-sanitize"}},
	}
	for _, target := range []string{"x86-64-freestanding", "arm64-freestanding", "arm64-kernel"} {
		for _, sw := range switches {
			if target == "arm64-kernel" && sw.name == "FERN_LEAKCHECK" {
				continue // the board's log provider prints the census
			}
			t.Run(target+"/"+sw.name, func(t *testing.T) {
				out := filepath.Join(t.TempDir(), "out")
				var cmd *exec.Cmd
				if target == "arm64-kernel" {
					cmd = cli.compileCmd(target, out, kernel, append([]string{"-ram", kernelRAM}, sw.flags...)...)
				} else {
					cmd = cli.compileCmd(target, out, lib, append([]string{"-export", "add,total,env", "-emit", "asm"}, sw.flags...)...)
				}
				cmd.Env = append(os.Environ(), sw.env...)
				msg, err := cmd.CombinedOutput()
				if err == nil {
					t.Fatal("the build succeeded; its report needs a host")
				}
				if !strings.Contains(string(msg), "has no host, but this build needs syscall") {
					t.Errorf("the refusal does not name the syscall:\n%s", msg)
				}
				if strings.Contains(string(msg), "warning") {
					t.Errorf("the refusal comes with a warning:\n%s", msg)
				}
				if strings.Contains(string(msg), "IR-eligible") {
					t.Errorf("the refusal is followed by an unrelated IR diagnostic:\n%s", msg)
				}
			})
		}
	}
}

// The embedder is a C program with no libc. Its _start seeds the heap, calls
// the exports, and exits with their result.
const freestandingEmbedder = `extern void __fern_heap_init(void *base, unsigned long len);
extern int add(int a, int b);
extern int total(int n);
extern int env(int x);
static _Alignas(16) unsigned char heap[1 << 20];
static void sys_exit(long code) {
  EXIT_SYSCALL
  for (;;) {}
}
void _start(void) {
  SEED
  sys_exit(RESULT);
}
`

var freestandingExit = map[string]string{
	"x86-64-freestanding": `register long rdi __asm__("rdi") = code;
  register long rax __asm__("rax") = 60;
  __asm__ volatile("syscall" : : "r"(rdi), "r"(rax));`,
	"arm64-freestanding": `register long x0 __asm__("x0") = code;
  register long x8 __asm__("x8") = 93;
  __asm__ volatile("svc #0" : : "r"(x0), "r"(x8));`,
}

var freestandingTrapSignal = map[string]syscall.Signal{"x86-64-freestanding": syscall.SIGILL, "arm64-freestanding": syscall.SIGTRAP}

func TestSelfHostFreestandingRunsInEmbedder(t *testing.T) {
	cli := buildSelfHostCLI(t)
	cases := []struct {
		name, seed, result string
		exit               int
		trap               bool
	}{
		{"exports", "__fern_heap_init(heap, sizeof heap);", "env(add(total(9), 5))", 42, false},
		{"alloc_before_heap_init_traps", "", "total(1000)", 0, true},
		{"heap_exhaustion_traps", "__fern_heap_init(heap, 64);", "total(1000)", 0, true},
	}
	for _, target := range []string{"x86-64-freestanding", "arm64-freestanding"} {
		t.Run(target, func(t *testing.T) {
			gcc, runner := freestandingTooling(t, cli, target)
			asm, msg, err := emitFreestanding(t, cli, target, freestandingLibSrc)
			if err != nil {
				t.Fatalf("emit: %v\n%s", err, msg)
			}
			dir := t.TempDir()
			lib := filepath.Join(dir, "lib.s")
			if err := os.WriteFile(lib, []byte(asm), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					src := strings.NewReplacer("EXIT_SYSCALL", freestandingExit[target], "SEED", c.seed, "RESULT", c.result).Replace(freestandingEmbedder)
					cfile := filepath.Join(dir, c.name+".c")
					if err := os.WriteFile(cfile, []byte(src), 0o644); err != nil {
						t.Fatal(err)
					}
					bin := filepath.Join(dir, c.name)
					if out, err := exec.Command(gcc, "-nostdlib", "-static", "-ffreestanding", "-O1", "-o", bin, cfile, lib).CombinedOutput(); err != nil {
						t.Fatalf("link the embedder: %v\n%s", err, out)
					}
					cmd := runner(bin)
					out, err := cmd.CombinedOutput()
					var exitErr *exec.ExitError
					if err != nil && !errors.As(err, &exitErr) {
						t.Fatalf("run: %v\n%s", err, out)
					}
					status := cmd.ProcessState.Sys().(syscall.WaitStatus)
					if c.trap {
						if !status.Signaled() || status.Signal() != freestandingTrapSignal[target] {
							t.Errorf("status %v, want death by %v from the runtime's trap\n%s", status, freestandingTrapSignal[target], out)
						}
						return
					}
					if status.Signaled() || status.ExitStatus() != c.exit {
						t.Errorf("status %v, want exit %d\n%s", status, c.exit, out)
					}
				})
			}
		})
	}
}

const freestandingMapSrc = `import "core/map";
function add(a: i32, b: i32): i32 { return a + b; }
function env(x: i32): i32 { return x; }
function total(n: i32): i32 {
  let m: Map[string, i32] = map_new(4);
  for i in 0..n { m = m.insert(f"key {i}", i); }
  let t = 0;
  for i in 0..n { t += m.get_or(f"key {i}", 1000); }
  return t;
}
`

// A map needs memory and no host. Its seed is the word of the embedder, or a
// fixed one.
func TestSelfHostFreestandingMapNeedsNoHost(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-freestanding", "arm64-freestanding"} {
		t.Run(target, func(t *testing.T) {
			gcc, runner := freestandingTooling(t, cli, target)
			asm, msg, err := emitFreestanding(t, cli, target, freestandingMapSrc)
			if err != nil {
				t.Fatalf("emit: %v\n%s", err, msg)
			}
			if m := freestandingSyscallRe.FindString(asm); m != "" {
				t.Errorf("the artifact makes a syscall (%q)", strings.TrimSpace(m))
			}
			dir := t.TempDir()
			lib := filepath.Join(dir, "lib.s")
			if err := os.WriteFile(lib, []byte(asm+"\n.globl __fern_map_hash_seed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			heap := "__fern_heap_init(heap, sizeof heap);"
			for _, c := range []struct{ name, seed, result string }{
				{"fixed_seed", heap, "total(40) == 780 && __fern_map_hash_seed() != 0 ? 42 : 1"},
				{"seed_of_the_embedder", heap + " __fern_map_seed = 77;", "total(40) == 780 && __fern_map_hash_seed() == 77 ? 42 : 1"},
			} {
				t.Run(c.name, func(t *testing.T) {
					src := "extern int __fern_map_seed;\nextern int __fern_map_hash_seed(void);\n" +
						strings.NewReplacer("EXIT_SYSCALL", freestandingExit[target], "SEED", c.seed, "RESULT", c.result).Replace(freestandingEmbedder)
					cfile, bin := filepath.Join(dir, c.name+".c"), filepath.Join(dir, c.name)
					if err := os.WriteFile(cfile, []byte(src), 0o644); err != nil {
						t.Fatal(err)
					}
					if out, err := exec.Command(gcc, "-nostdlib", "-static", "-ffreestanding", "-O1", "-o", bin, cfile, lib).CombinedOutput(); err != nil {
						t.Fatalf("link the embedder: %v\n%s", err, out)
					}
					cmd := runner(bin)
					if out, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != 42 {
						t.Errorf("exit %d, want 42\n%s", cmd.ProcessState.ExitCode(), out)
					}
				})
			}
		})
	}
}

const freestandingStructsSrc = `import "std/ffi";
@derive(ffi.CLayout)
struct Handle { raw: usize }
@derive(ffi.CLayout)
struct Pair { a: i32, b: i64 }
@derive(ffi.CLayout)
struct Wide { a: i64, b: i64, c: i64 }
function probe(a: usize, h: Handle): i32 { return (h.raw + a) as i32; }
function sum(p: Pair, w: Wide, x: f64): i64 { return p.a as i64 + p.b + w.a + w.b + w.c + x as i64; }
function make(a: i32, b: i64): Pair { return Pair { a: a + 1, b: b + 2 }; }
function wrap(v: usize): Handle { return Handle { raw: v * 2 }; }
function main(): i32 { return 0; }
`

// The x86-64 kernel starts a process with a stack that no call aligned, so
// _start aligns it before it calls an export.
const freestandingStructsEmbedder = `extern void __fern_heap_init(void *base, unsigned long len);
struct Handle { unsigned long raw; };
struct Pair { int a; long b; };
struct Wide { long a, b, c; };
extern int probe(unsigned long, struct Handle);
extern long sum(struct Pair, struct Wide, double);
extern struct Pair make(int, long);
extern struct Handle wrap(unsigned long);
static _Alignas(16) unsigned char heap[1 << 20];
static void sys_exit(long code) {
  EXIT_SYSCALL
  for (;;) {}
}
#ifdef __x86_64__
__attribute__((force_align_arg_pointer))
#endif
void _start(void) {
  __fern_heap_init(heap, sizeof heap);
  struct Handle hd = {41};
  struct Pair p = {1, 2};
  struct Wide w = {10, 20, 30};
  struct Pair m = make(5, 6);
  long ok = probe(1, hd) == 42 && sum(p, w, 100.5) == 163 && m.a == 6 && m.b == 8 && wrap(21).raw == 42;
  sys_exit(ok ? 42 : 1);
}
`

// An export of a freestanding artifact takes and gives a struct that derives
// ffi.CLayout as the C convention of the target passes it.
func TestSelfHostFreestandingExportTakesStructs(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-freestanding", "arm64-freestanding"} {
		t.Run(target, func(t *testing.T) {
			gcc, runner := freestandingTooling(t, cli, target)
			dir := t.TempDir()
			in := filepath.Join(dir, "lib.fern")
			if err := os.WriteFile(in, []byte(freestandingStructsSrc), 0o644); err != nil {
				t.Fatal(err)
			}
			lib := filepath.Join(dir, "lib.s")
			if msg, err := cli.compileCmd(target, lib, in, "-export", "probe,sum,make,wrap", "-emit", "asm").CombinedOutput(); err != nil {
				t.Fatalf("emit: %v\n%s", err, msg)
			}
			cfile := filepath.Join(dir, "embedder.c")
			if err := os.WriteFile(cfile, []byte(strings.Replace(freestandingStructsEmbedder, "EXIT_SYSCALL", freestandingExit[target], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "embedder")
			if out, err := exec.Command(gcc, "-nostdlib", "-static", "-ffreestanding", "-O1", "-o", bin, cfile, lib).CombinedOutput(); err != nil {
				t.Fatalf("link the embedder: %v\n%s", err, out)
			}
			cmd := runner(bin)
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != 42 {
				t.Errorf("exit %d, want 42\n%s", code, out)
			}
		})
	}
}

// The C compiler for the target's ISA, and the way to run its output here.
func freestandingTooling(t *testing.T, cli *selfHostCLI, target string) (string, func(string) *exec.Cmd) {
	t.Helper()
	if target == "arm64-freestanding" {
		gcc, qemu := e2eharness.Arm64Tooling(t)
		return gcc, func(bin string) *exec.Cmd { return e2eharness.RunArm64Bin(qemu, bin) }
	}
	return cli.gcc, func(bin string) *exec.Cmd { return runX86_64Bin(cli.runner, bin) }
}
