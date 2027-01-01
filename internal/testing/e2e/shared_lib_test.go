package e2e

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestCLISharedX86Dlopen(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(src, []byte("function answer(): i32 { return 42; }\nfunction main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	soPath := filepath.Join(dir, "libfern.so")
	if o, err := exec.Command(bin, "-target", "x86-64-linux", "-shared", "-export", "answer", "-o", soPath, src).CombinedOutput(); err != nil {
		t.Fatalf("-shared build failed: %v\n%s", err, o)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char**v){void*h=dlopen(v[1],RTLD_NOW);if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}int(*f)(void)=(int(*)(void))dlsym(h,"answer");if(!f)return 101;return f();}`
	cPath := filepath.Join(dir, "ld.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "ld")
	if o, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, o)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("dlopen+call = %d, want 42 (out=%q)", code, out)
	}
}

func TestCLISharedReservedNameExport(t *testing.T) {
	const src = `function mod(x: i32): i32 { return x + 1; }
function near(x: i32): i32 { return x + 2; }
function r16(x: i32): i32 { return x + 3; }
function main(): i32 { return 0; }
`
	exports := []string{"r16", "mod", "near"}
	bin := buildFernCLI(t)

	t.Run("x86_64_dlopen", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		if runtime.GOARCH != "amd64" {
			t.Skip("host is not amd64")
		}
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "prog.fern")
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		soPath := filepath.Join(dir, "libfern.so")
		if o, err := exec.Command(bin, "-target", "x86-64-linux", "-shared",
			"-export", strings.Join(exports, ","), "-o", soPath, srcPath).CombinedOutput(); err != nil {
			t.Fatalf("-shared build failed: %v\n%s", err, o)
		}
		loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char**v){
  void*h=dlopen(v[1],RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  const char *names[]={"mod","near","r16"};
  for(int i=0;i<3;i++){
    int(*f)(int)=(int(*)(int))dlsym(h,names[i]);
    if(!f){fprintf(stderr,"dlsym %s: %s\n",names[i],dlerror());return 101;}
    int got=f(10), want=11+i;
    if(got!=want){fprintf(stderr,"%s(10) = %d, want %d\n",names[i],got,want);return 102;}
  }
  return 0;
}`
		cPath := filepath.Join(dir, "ld.c")
		if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
			t.Fatal(err)
		}
		ld := filepath.Join(dir, "ld")
		if o, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
			t.Fatalf("gcc loader: %v\n%s", err, o)
		}
		if out, err := exec.Command(ld, soPath).CombinedOutput(); err != nil {
			t.Fatalf("calling reserved-name exports: %v\n%s", err, out)
		}
	})

	t.Run("arm64_dynsym", func(t *testing.T) {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "prog.fern")
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		soPath := filepath.Join(dir, "libfern.so")
		if o, err := exec.Command(bin, "-target", "arm64-linux", "-shared",
			"-export", strings.Join(exports, ","), "-o", soPath, srcPath).CombinedOutput(); err != nil {
			t.Fatalf("-shared build failed: %v\n%s", err, o)
		}
		got := dynsymExports(t, soPath)
		for _, want := range exports {
			if v, ok := got[want]; !ok {
				t.Errorf("export %q missing from .dynsym (got %v)", want, got)
			} else if v == 0 {
				t.Errorf("export %q resolved to vaddr 0", want)
			}
		}
	})
}

func dynsymExports(t *testing.T, soPath string) map[string]uint64 {
	t.Helper()
	raw, err := os.ReadFile(soPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("not a parseable ELF: %v", err)
	}
	off := func(vaddr uint64) uint64 {
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && vaddr >= p.Vaddr && vaddr < p.Vaddr+p.Filesz {
				return p.Off + (vaddr - p.Vaddr)
			}
		}
		t.Fatalf("vaddr %#x is in no PT_LOAD segment", vaddr)
		return 0
	}
	var symtab, strtab, hash uint64
	for _, p := range f.Progs {
		if p.Type != elf.PT_DYNAMIC {
			continue
		}
		d := raw[p.Off : p.Off+p.Filesz]
		for i := 0; i+16 <= len(d); i += 16 {
			tag := elf.DynTag(f.ByteOrder.Uint64(d[i:]))
			val := f.ByteOrder.Uint64(d[i+8:])
			switch tag {
			case elf.DT_SYMTAB:
				symtab = val
			case elf.DT_STRTAB:
				strtab = val
			case elf.DT_HASH:
				hash = val
			}
		}
	}
	if symtab == 0 || strtab == 0 || hash == 0 {
		t.Fatalf("PT_DYNAMIC missing DT_SYMTAB/DT_STRTAB/DT_HASH (%#x/%#x/%#x)", symtab, strtab, hash)
	}
	nsym := f.ByteOrder.Uint32(raw[off(hash)+4:])
	out := map[string]uint64{}
	for i := uint64(1); i < uint64(nsym); i++ {
		e := off(symtab) + i*24
		nameOff := uint64(f.ByteOrder.Uint32(raw[e:]))
		value := f.ByteOrder.Uint64(raw[e+8:])
		s := raw[off(strtab)+nameOff:]
		out[string(s[:bytes.IndexByte(s, 0)])] = value
	}
	return out
}

func TestCLISharedArm64Structure(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(src, []byte("function answer(): i32 { return 42; }\nfunction main(): i32 { return answer(); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	soPath := filepath.Join(dir, "libfern.so")
	if o, err := exec.Command(bin, "-target", "arm64-android", "-shared", "-export", "answer", "-o", soPath, src).CombinedOutput(); err != nil {
		t.Fatalf("-shared build failed: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(soPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("not a parseable ELF: %v", err)
	}
	if f.Type != elf.ET_DYN || f.Machine != elf.EM_AARCH64 {
		t.Errorf("type/machine = %v/%v, want ET_DYN/AArch64", f.Type, f.Machine)
	}
	dyn := false
	for _, p := range f.Progs {
		if p.Type == elf.PT_DYNAMIC {
			dyn = true
		}
	}
	if !dyn {
		t.Errorf("no PT_DYNAMIC segment")
	}
	if !bytes.Contains(raw, []byte("answer\x00")) {
		t.Errorf(".dynstr does not contain the export name")
	}
}

func TestSharedLibX86ExportDlopen(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH; skipping .so dlopen test")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64; the x86-64 .so can't be dlopen'd natively")
	}
	cases := []struct {
		name string
		src  string
		want int
	}{
		{"const", `function answer(): i32 { return 42; }
function main(): i32 { return answer(); }`, 42},
		{"arith", `function compute(): i32 { let x = 6; let y = 7; return x * y; }
function main(): i32 { return compute(); }`, 42},
		{"recursion", `function fib(n: i32): i32 { if (n < 2) { return n; } return fib(n-1)+fib(n-2); }
function fib10(): i32 { return fib(10); }
function main(): i32 { return fib10(); }`, 55},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			export := c.name
			switch c.name {
			case "const":
				export = "answer"
			case "arith":
				export = "compute"
			case "recursion":
				export = "fib10"
			}
			so := selfHostSharedX86(t, c.src, export)

			dir := t.TempDir()
			soPath := filepath.Join(dir, "libfern.so")
			if err := os.WriteFile(soPath, so, 0o755); err != nil {
				t.Fatal(err)
			}
			loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int argc, char** argv) {
    void* h = dlopen(argv[1], RTLD_NOW);
    if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 100; }
    int (*f)(void) = (int(*)(void)) dlsym(h, argv[2]);
    if (!f) { fprintf(stderr, "dlsym: %s\n", dlerror()); return 101; }
    return f();
}`
			cPath := filepath.Join(dir, "loader.c")
			if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
				t.Fatal(err)
			}
			binPath := filepath.Join(dir, "loader")
			if out, err := exec.Command(gcc, cPath, "-ldl", "-o", binPath).CombinedOutput(); err != nil {
				t.Fatalf("gcc loader: %v\n%s", err, out)
			}
			cmd := exec.Command(binPath, soPath, export)
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != c.want {
				t.Fatalf("dlopen+call %s = %d, want %d (out=%q)", export, code, c.want, out)
			}
		})
	}
}

func TestSharedLibX86ExportArgsJNI(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	cases := []struct {
		name, fn, src string
		a, b, c, want int
	}{
		{"one_arg", "triple", `function triple(x: i32): i32 { return x * 3; }
function main(): i32 { return triple(14); }`, 14, 0, 0, 42},
		{"jni_shape", "jni_answer", `function jni_answer(env: i64, cls: i64, n: i32): i32 { return n + 1; }
function main(): i32 { return 0; }`, 0, 0, 41, 42},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			so := selfHostSharedX86(t, c.src, c.fn)
			dir := t.TempDir()
			soPath := filepath.Join(dir, "libfern.so")
			if err := os.WriteFile(soPath, so, 0o755); err != nil {
				t.Fatal(err)
			}
			loader := `#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
int main(int argc, char** argv) {
    void* h = dlopen(argv[1], RTLD_NOW);
    if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 100; }
    long (*f)(long,long,long) = (long(*)(long,long,long)) dlsym(h, argv[2]);
    if (!f) { fprintf(stderr, "dlsym: %s\n", dlerror()); return 101; }
    return (int) f(atol(argv[3]), atol(argv[4]), atol(argv[5]));
}`
			cPath := filepath.Join(dir, "loader.c")
			if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
				t.Fatal(err)
			}
			ld := filepath.Join(dir, "loader")
			if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
				t.Fatalf("gcc loader: %v\n%s", err, out)
			}
			cmd := exec.Command(ld, soPath, c.fn, decstr(c.a), decstr(c.b), decstr(c.c))
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != c.want {
				t.Fatalf("call %s(%d,%d,%d) = %d, want %d (out=%q)", c.fn, c.a, c.b, c.c, code, c.want, out)
			}
		})
	}
}

func decstr(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func TestSharedLibX86CCallFFI(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	sharedCCallFFICheck(t, "x86-64-linux", gcc, "", nil, ccallFFIX86Callees)
}

func TestArm64SharedLibCCallFFI(t *testing.T) {
	gcc, qemu := e2eharness.Arm64Tooling(t)
	var env []string
	if qemu != "" {
		env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	sharedCCallFFICheck(t, "arm64-linux", gcc, qemu, env, ccallFFIArm64Callees)
}

// The two callees the platform decides: one reports whether the shim entered
// it with the platform's stack alignment, and one clobbers every register the
// platform lets a callee clobber.
const ccallFFIX86Callees = `/* The frame address is the entry stack pointer less the return address
   and the saved frame pointer, so it is 16-byte aligned exactly when the
   caller entered with the System V alignment. */
static long aligned(void){ return (((uintptr_t)__builtin_frame_address(0)) & 15) == 0; }
/* Every caller-saved register the ABI lets a callee clobber. */
static long clobber(void){
  __asm__ volatile("" ::: "rax","rcx","rdx","rsi","rdi","r8","r9","r10","r11",
    "xmm0","xmm1","xmm2","xmm3","xmm4","xmm5","xmm6","xmm7","xmm8","xmm9","xmm10","xmm11","xmm12","xmm13","xmm14","xmm15","memory");
  return 7;
}
`

const ccallFFIArm64Callees = `/* AAPCS64 keeps sp 16-byte aligned at every public interface, and the frame
   record the callee builds sits at that sp. */
static long aligned(void){ return (((uintptr_t)__builtin_frame_address(0)) & 15) == 0; }
/* Every caller-saved register the ABI lets a callee clobber: the argument and
   scratch registers, the intra-procedure-call registers, and the vector
   registers outside the callee-saved v8 to v15. */
static long clobber(void){
  __asm__ volatile("" ::: "x0","x1","x2","x3","x4","x5","x6","x7","x8","x9","x10","x11","x12","x13","x14","x15","x16","x17",
    "v0","v1","v2","v3","v4","v5","v6","v7","v16","v17","v18","v19","v20","v21","v22","v23","v24","v25","v26","v27","v28","v29","v30","v31","memory");
  return 7;
}
`

func sharedCCallFFICheck(t *testing.T, target, cc, runner string, env []string, callees string) {
	t.Helper()
	src := `function run0(env: usize, cls: usize, cb: usize): i32 { unsafe { return __c_call0(cb) as i32; } }
function run1(env: usize, cls: usize, cb: usize, x: usize): i32 { unsafe { return __c_call1(cb, x) as i32; } }
function run4(env: usize, cls: usize, cb: usize, a: usize, b: usize, c: usize, d: usize): i32 { unsafe { return __c_call4(cb, a, b, c, d) as i32; } }
function run6(env: usize, cls: usize, cb: usize, a: usize, b: usize, c: usize, d: usize, e: usize, f: usize): i32 { unsafe { return __c_call6(cb, a, b, c, d, e, f) as i32; } }
function run_live(env: usize, cls: usize, cb: usize): i32 { unsafe { let a: i32 = 35; let b: i32 = __c_call0(cb) as i32; return a + b; } }
function main(): i32 { return 0; }`
	exps := []string{"run0", "run1", "run4", "run6", "run_live"}
	so := selfHostShared(t, target, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
static long forty_two(void){ return 42; }
static long dbl(long x){ return x*2; }
static long sum4(long a, long b, long c, long d){ return a+b+c+d; }
/* Each argument has its own weight, so a lost or swapped argument changes the sum. */
static long weigh6(long a, long b, long c, long d, long e, long f){ return a+2*b+3*c+4*d+5*e+6*f; }
` + callees + `int main(int c, char**v){
  void*h=dlopen(v[1],RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int(*r0)(long,long,long)=(int(*)(long,long,long))dlsym(h,"run0"); if(!r0)return 101;
  int(*r1)(long,long,long,long)=(int(*)(long,long,long,long))dlsym(h,"run1"); if(!r1)return 102;
  int(*r4)(long,long,long,long,long,long,long)=(int(*)(long,long,long,long,long,long,long))dlsym(h,"run4"); if(!r4)return 103;
  int(*rl)(long,long,long)=(int(*)(long,long,long))dlsym(h,"run_live"); if(!rl)return 104;
  int(*r6)(long,long,long,long,long,long,long,long,long)=(int(*)(long,long,long,long,long,long,long,long,long))dlsym(h,"run6"); if(!r6)return 105;
  int a=r0(0,0,(long)&forty_two);
  int b=r1(0,0,(long)&dbl,21);
  int d=r4(0,0,(long)&sum4,10,11,9,12);
  int e=r0(0,0,(long)&aligned);
  int f=rl(0,0,(long)&clobber);
  int g=r6(0,0,(long)&weigh6,1,2,3,4,5,6);
  if(a!=42){fprintf(stderr,"run0=%d\n",a);return 1;}
  if(b!=42){fprintf(stderr,"run1=%d\n",b);return 2;}
  if(d!=42){fprintf(stderr,"run4=%d\n",d);return 3;}
  if(e!=1){fprintf(stderr,"stack misaligned at the C callee\n");return 4;}
  if(f!=42){fprintf(stderr,"run_live=%d after a clobbering callee\n",f);return 5;}
  if(g!=91){fprintf(stderr,"run6=%d, want 91\n",g);return 6;}
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("%s loader: %v\n%s", cc, err, out)
	}
	cmd := exec.Command(ld, soPath)
	if runner != "" {
		cmd = exec.Command(runner, ld, soPath)
	}
	cmd.Env = append(os.Environ(), env...)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("FFI callbacks via __c_call on %s = exit %d, want 42 (out=%q)", target, code, out)
	}
}

func TestSharedLibX86ExportStructs(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	sharedExportStructsCheck(t, "x86-64-linux", gcc, "", nil)
}

func TestArm64SharedLibExportStructs(t *testing.T) {
	gcc, qemu := e2eharness.Arm64Tooling(t)
	var env []string
	if qemu != "" {
		env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	sharedExportStructsCheck(t, "arm64-linux", gcc, qemu, env)
}

// An exported function takes and gives a struct that derives ffi.CLayout as
// the C convention of the target passes it.
func sharedExportStructsCheck(t *testing.T, target, cc, runner string, env []string) {
	t.Helper()
	src := `import "std/ffi";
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
function main(): i32 { return 0; }`
	so := selfHostShared(t, target, src, "probe", "sum", "make", "wrap")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
struct Handle { unsigned long raw; };
struct Pair { int a; long b; };
struct Wide { long a, b, c; };
int main(int c, char**v){
  void*h=dlopen(v[1],RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int(*probe)(unsigned long,struct Handle)=dlsym(h,"probe"); if(!probe)return 101;
  long(*sum)(struct Pair,struct Wide,double)=dlsym(h,"sum"); if(!sum)return 102;
  struct Pair(*make)(int,long)=dlsym(h,"make"); if(!make)return 103;
  struct Handle(*wrap)(unsigned long)=dlsym(h,"wrap"); if(!wrap)return 104;
  struct Handle hd={41}; struct Pair p={1,2}; struct Wide w={10,20,30};
  struct Pair m=make(5,6);
  printf("%d %ld %d %ld %lu\n",probe(1,hd),sum(p,w,100.5),m.a,m.b,wrap(21).raw);
  return 0;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("%s loader: %v\n%s", cc, err, out)
	}
	cmd := exec.Command(ld, soPath)
	if runner != "" {
		cmd = exec.Command(runner, ld, soPath)
	}
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if got, want := string(out), "42 163 6 8 42\n"; err != nil || got != want {
		t.Fatalf("exports with structs on %s gave %q (%v), want %q", target, got, err, want)
	}
}

func TestSharedLibX86ExportScalars(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	sharedExportScalarsCheck(t, "x86-64-linux", gcc, "", nil)
}

func TestArm64SharedLibExportScalars(t *testing.T) {
	gcc, qemu := e2eharness.Arm64Tooling(t)
	var env []string
	if qemu != "" {
		env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	sharedExportScalarsCheck(t, "arm64-linux", gcc, qemu, env)
}

// An exported function gets each scalar of C with its full value: a narrow
// integer with its sign, a bool, and the parameters that C puts on the stack.
// A callback target gets a bool also.
func sharedExportScalarsCheck(t *testing.T, target, cc, runner string, env []string) {
	t.Helper()
	src := `import "std/ffi";
@derive(ffi.CLayout)
struct Pair { a: i32, b: i64 }
function ints(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64, g: i64, h: i64, i: i64, j: i64): i64 { return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j; }
function floats(a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64, h: f64, i: f64, j: f64): f64 { return a + 2.0 * b + 3.0 * c + 4.0 * d + 5.0 * e + 6.0 * f + 7.0 * g + 8.0 * h + 9.0 * i + 10.0 * j; }
function mixed(a: i32, x: f64, b: i64, y: f32, c: u8, z: f64, d: i16): f64 { return a as f64 + x + b as f64 + y as f64 + c as f64 + z + d as f64; }
function narrow(a: i16, b: i16, c: u8, d: u16, e: i32, f: u32): i64 { return a as i64 + b as i64 + c as i64 + d as i64 + e as i64 + f as i64; }
function low(): i16 { return -5; }
function big(): u64 { return 18446744073709551615; }
function half(x: f32): f32 { return x / 2.0; }
function flip(b: bool): bool { return !b; }
function pick(b: bool, p: Pair, c: bool): bool { return if b { p.a > 0 } else { c }; }
function wide(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64, g: i64, h: i64, s: i16, t: u16, u: bool): i64 { return s as i64 + t as i64 + (if u { 1000000 } else { 0 }); }
@callback("flip")
function flip_entry(): usize;
function flipper(): usize { return flip_entry(); }
function main(): i32 { return 0; }`
	so := selfHostShared(t, target, src, "ints", "floats", "mixed", "narrow", "low", "big", "half", "flip", "pick", "wide", "flipper")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <stdint.h>
struct Pair { int a; long b; };
int main(int c, char**v){
  void*h=dlopen(v[1],RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  long(*ints)(long,long,long,long,long,long,long,long,long,long)=dlsym(h,"ints");
  double(*floats)(double,double,double,double,double,double,double,double,double,double)=dlsym(h,"floats");
  double(*mixed)(int,double,long,float,unsigned char,double,short)=dlsym(h,"mixed");
  long(*narrow)(short,short,unsigned char,unsigned short,int,unsigned)=dlsym(h,"narrow");
  short(*low)(void)=dlsym(h,"low");
  uint64_t(*big)(void)=dlsym(h,"big");
  float(*half)(float)=dlsym(h,"half");
  _Bool(*flip)(_Bool)=dlsym(h,"flip");
  _Bool(*pick)(_Bool,struct Pair,_Bool)=dlsym(h,"pick");
  long(*wide)(long,long,long,long,long,long,long,long,short,unsigned short,_Bool)=dlsym(h,"wide");
  void*(*flipper)(void)=dlsym(h,"flipper");
  if(!ints||!floats||!mixed||!narrow||!low||!big||!half||!flip||!pick||!wide||!flipper)return 101;
  _Bool(*called)(_Bool)=(_Bool(*)(_Bool))flipper();
  struct Pair p={-1,2};
  printf("%ld %g %g %ld\n", ints(1,2,3,4,5,6,7,8,9,10), floats(1,2,3,4,5,6,7,8,9,10), mixed(1,2.5,3,4.5f,5,6.5,-7), narrow(-1,-2,255,65535,-3,4294967295u));
  printf("%d %lu %g\n", (int)low(), (unsigned long)big(), (double)half(5.0f));
  printf("%d %d %d %d %d %d %d\n", flip(1), flip(0), pick(1,p,1), pick(0,p,1), pick(0,p,0), called(1), called(0));
  printf("%ld\n", wide(0,0,0,0,0,0,0,0,-7,65535,1));
  return 0;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("%s loader: %v\n%s", cc, err, out)
	}
	cmd := exec.Command(ld, soPath)
	if runner != "" {
		cmd = exec.Command(runner, ld, soPath)
	}
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	const want = "385 385 15.5 4295033079\n-5 18446744073709551615 2.5\n0 1 0 1 0 0 1\n1065528\n"
	if got := string(out); err != nil || got != want {
		t.Fatalf("exports with scalars on %s gave %q (%v), want %q", target, got, err, want)
	}
}

func TestStdJNIDispatch(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function probe1(env: usize, cls: usize, jenv: usize, a0: usize): i32 {
    return jni.throw(unsafe { jni.env_from_raw(jenv) }, unsafe { jni.object_from_raw(a0) });
}
function main(): i32 { return 0; }`
	so := selfHostSharedX86(t, src, "probe1")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long inc(void* env, long x){ (void)env; return x + 1; }
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[16] = {0};
  table[13] = (void*)inc;
  void* tptr = table;        /* pointer to table[0]            */
  void* env  = &tptr;        /* JNIEnv* = &(table pointer)     */
  int (*probe)(long,long,long,long) =
      (int(*)(long,long,long,long)) dlsym(h, "probe1");
  if(!probe) return 101;
  return probe(0, 0, (long)env, 41);
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("jni.throw dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNITypedWrappers(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function probe_find(env: usize, cls: usize, jenv: usize): i32 {
    return jni.find_class(unsafe { jni.env_from_raw(jenv) }, "java/lang/String").raw() as i32;
}
function probe_newstr(env: usize, cls: usize, jenv: usize, a0: usize): i32 {
    return unsafe { jni.new_string_utf(unsafe { jni.env_from_raw(jenv) }, a0).raw() as i32 };
}
function main(): i32 { return 0; }`
	exps := []string{"probe_find", "probe_newstr"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
static long inc(void* env, long x){ (void)env; return x + 1; }
static long findclass(void* env, const char* name){ (void)env; return strcmp(name, "java/lang/String") == 0 ? 42 : 1; }
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[256] = {0};
  table[6]   = (void*)findclass;  /* FindClass */
  table[167] = (void*)inc;  /* NewStringUTF  */
  void* tptr = table; void* env = &tptr;
  int (*pf)(long,long,long) = (int(*)(long,long,long)) dlsym(h, "probe_find");
  int (*pn)(long,long,long,long) = (int(*)(long,long,long,long)) dlsym(h, "probe_newstr");
  if(!pf||!pn) return 101;
  if(pf(0,0,(long)env) != 42) return 1;
  if(pn(0,0,(long)env,41) != 42) return 2;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("typed wrappers dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNIGetMethodId(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function probe_gmid(env: usize, cls: usize, jenv: usize, clazz: usize): i32 {
    return jni.get_method_id(unsafe { jni.env_from_raw(jenv) }, unsafe { jni.class_from_raw(clazz) }, "charAt", "(I)C").raw() as i32;
}
function main(): i32 { return 0; }`
	exps := []string{"probe_gmid"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
static long gmid(void* env, long clazz, const char* name, const char* sig){
  (void)env;
  return clazz == 10 && strcmp(name, "charAt") == 0 && strcmp(sig, "(I)C") == 0 ? 42 : 1;
}
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[256] = {0};
  table[33] = (void*)gmid;  /* GetMethodID */
  void* tptr = table; void* env = &tptr;
  int (*pg)(long,long,long,long) = (int(*)(long,long,long,long)) dlsym(h, "probe_gmid");
  if(!pg) return 101;
  if(pg(0,0,(long)env,10) != 42) return 1;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("get_method_id dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNIStaticIds(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function probe_field(env: usize, cls: usize, jenv: usize): i32 {
    return jni.get_field_id(unsafe { jni.env_from_raw(jenv) }, unsafe { jni.class_from_raw(0 as usize) }, "count", "I").raw() as i32;
}
function probe_smethod(env: usize, cls: usize, jenv: usize): i32 {
    return jni.get_static_method_id(unsafe { jni.env_from_raw(jenv) }, unsafe { jni.class_from_raw(0 as usize) }, "valueOf", "(I)Ljava/lang/String;").raw() as i32;
}
function probe_sfield(env: usize, cls: usize, jenv: usize): i32 {
    return jni.get_static_field_id(unsafe { jni.env_from_raw(jenv) }, unsafe { jni.class_from_raw(0 as usize) }, "MAX_VALUE", "I").raw() as i32;
}
function main(): i32 { return 0; }`
	exps := []string{"probe_field", "probe_smethod", "probe_sfield"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long m1(void* e, long a, long b, long c){ (void)e;(void)a;(void)b;(void)c; return 1; }
static long m2(void* e, long a, long b, long c){ (void)e;(void)a;(void)b;(void)c; return 2; }
static long m3(void* e, long a, long b, long c){ (void)e;(void)a;(void)b;(void)c; return 3; }
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[256] = {0};
  table[94]  = (void*)m1;  /* GetFieldID       */
  table[113] = (void*)m2;  /* GetStaticMethodID */
  table[144] = (void*)m3;  /* GetStaticFieldID  */
  void* tptr = table; void* env = &tptr;
  int (*pf)(long,long,long) = (int(*)(long,long,long)) dlsym(h, "probe_field");
  int (*ps)(long,long,long) = (int(*)(long,long,long)) dlsym(h, "probe_smethod");
  int (*pg)(long,long,long) = (int(*)(long,long,long)) dlsym(h, "probe_sfield");
  if(!pf||!ps||!pg) return 101;
  if(pf(0,0,(long)env) != 1) return 1;
  if(ps(0,0,(long)env) != 2) return 2;
  if(pg(0,0,(long)env) != 3) return 3;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("static-id wrappers dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNICstr(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function probe_cstr(env: usize, cls: usize): usize { return jni.cstr("hello"); }
function main(): i32 { return 0; }`
	exps := []string{"probe_cstr"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  char* (*p)(long,long) = (char*(*)(long,long)) dlsym(h, "probe_cstr");
  if(!p) return 101;
  char* s = p(0,0);
  if(!s) return 102;
  if(strcmp(s, "hello") != 0){ fprintf(stderr, "got %s\n", s); return 1; }
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("cstr round-trip = %d, want 42 (out=%q)", code, out)
	}
}

// jni.new_string hands NewString the UTF-16 units of a Fern string and frees
// its copy, and free_buffer frees a cstr, jvalues or jvalue_alloc buffer. A
// native method that makes them on every call does not grow the heap.
func TestStdJNIBuffersFree(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function churn(env: usize, n: i32): usize {
  let last: usize = 0;
  let i: i32 = 0;
  while (i < n) {
    last = jni.new_string(unsafe { jni.env_from_raw(env) }, "hello, " + i.to_string()).raw();
    let name: usize = jni.cstr("java/lang/String" + i.to_string());
    let args = jni.jvalues([name, i as usize]);
    let zeros = jni.jvalue_alloc(3);
    unsafe {
      if (__load_i64(args.raw() + 8) != i as i64 || __load_i64(zeros.raw() + 16) != 0) {
        return 0;
      }
    }
    jni.free_args(zeros);
    jni.free_args(args);
    unsafe { jni.free_buffer(name); }
    i = i + 1;
  }
  return last;
}
function probe_new_string(env: usize, cls: usize): i64 {
  let first: usize = churn(env, 1000);
  let b1: i64 = __heap_bump_bytes();
  let second: usize = churn(env, 1000);
  let b2: i64 = __heap_bump_bytes();
  if (first != 1000 || second != 1000) {
    return -1;
  }
  return (b2 - b1) / 1000;
}
function main(): i32 { return 0; }`
	so := selfHostSharedX86(t, src, "probe_new_string")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
static long calls = 0;
static long newstr(void* env, const unsigned short* units, long n) {
  char want[32], got[32];
  snprintf(want, sizeof want, "hello, %ld", calls % 1000);
  if (n < 0 || n >= (long)sizeof got) { fprintf(stderr, "length %ld\n", n); return -1; }
  for (long k = 0; k < n; k++) got[k] = (char)units[k];
  got[n] = 0;
  if (strcmp(got, want) != 0) { fprintf(stderr, "got %s, want %s\n", got, want); return -1; }
  calls++;
  return calls % 1000 == 0 ? 1000 : calls % 1000;
}
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[256] = {0};
  table[163] = (void*)newstr;
  void* tptr = table; void* env = &tptr;
  long (*p)(void*, long) = (long(*)(void*, long)) dlsym(h, "probe_new_string");
  if(!p) return 101;
  long per_call = p(env, 0);
  printf("%ld\n", per_call);
  return per_call == 0 ? 42 : 1;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("std/jni buffers: exit %d, want 42; bump bytes per call (want 0): %s", code, out)
	}
}

func TestStdJNIExceptionAndRefWrappers(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function p_checked(env: usize, cls: usize, j: usize): i32 {
    match (jni.check(unsafe { jni.env_from_raw(j) })) { Err(_) => { return 1; }, Ok(_) => { return 0; } }
}
function p_void_failed(env: usize, cls: usize, j: usize): i32 {
    if (jni.call_void(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(44 as usize) }, "run", "()V", [])) { return 0; }
    return 1;
}
function p_optional(env: usize, cls: usize, j: usize): usize {
    return match (jni.optional_method_id(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }, "m", "()V")) { Some(m) => m.raw(), None => 0 as usize };
}
function p_throw(env: usize, cls: usize, j: usize): i32 { return jni.throw(unsafe { jni.env_from_raw(j) }, jni.null()); }
function p_thrownew(env: usize, cls: usize, j: usize): i32 { return jni.throw_new(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }, "boom"); }
function p_excocc(env: usize, cls: usize, j: usize): i32 { return jni.exception_occurred(unsafe { jni.env_from_raw(j) }).raw() as i32; }
function p_excdesc(env: usize, cls: usize, j: usize): i32 { return jni.exception_describe(unsafe { jni.env_from_raw(j) }) as i32; }
function p_excclr(env: usize, cls: usize, j: usize): i32 { return jni.exception_clear(unsafe { jni.env_from_raw(j) }) as i32; }
function p_newglobal(env: usize, cls: usize, j: usize): i32 { return jni.new_global_ref(unsafe { jni.env_from_raw(j) }, jni.null()).raw() as i32; }
function p_delglobal(env: usize, cls: usize, j: usize): i32 { return jni.delete_global_ref(unsafe { jni.env_from_raw(j) }, unsafe { jni.global_from_raw(0 as usize) }) as i32; }
function p_dellocal(env: usize, cls: usize, j: usize): i32 { return jni.delete_local_ref(unsafe { jni.env_from_raw(j) }, unsafe { jni.local_from_raw(0 as usize) }) as i32; }
function p_newlocal(env: usize, cls: usize, j: usize): i32 { return jni.new_local_ref(unsafe { jni.env_from_raw(j) }, jni.null()).raw() as i32; }
function p_super(env: usize, cls: usize, j: usize): i32 { return jni.get_superclass(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }).raw() as i32; }
function p_assign(env: usize, cls: usize, j: usize): i32 { return jni.is_assignable_from(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }, unsafe { jni.class_from_raw(0 as usize) }); }
function p_same(env: usize, cls: usize, j: usize): i32 { return jni.is_same_object(unsafe { jni.env_from_raw(j) }, jni.null(), jni.null()); }
function p_alloc(env: usize, cls: usize, j: usize): i32 { return jni.alloc_object(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }).raw() as i32; }
function p_instof(env: usize, cls: usize, j: usize): i32 { return jni.is_instance_of(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.class_from_raw(0 as usize) }); }
function main(): i32 { return 0; }`
	probes := []struct {
		fn   string
		slot int
	}{
		{"p_throw", 13}, {"p_thrownew", 14}, {"p_excocc", 15}, {"p_excdesc", 16},
		{"p_excclr", 17}, {"p_newglobal", 21}, {"p_delglobal", 22}, {"p_dellocal", 23},
		{"p_newlocal", 25}, {"p_super", 10}, {"p_assign", 11}, {"p_same", 24},
		{"p_alloc", 27}, {"p_instof", 32},
	}
	exps := make([]string, len(probes))
	for i, p := range probes {
		exps[i] = p.fn
	}
	so := selfHostSharedX86(t, src, append(exps, "p_optional", "p_checked", "p_void_failed")...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	var fns, slotInit, checks string
	for _, p := range probes {
		idx := decstr(p.slot)
		fns += "static long f" + idx + "(void){ return " + idx + "; }\n"
		slotInit += "  table[" + idx + "] = (void*)f" + idx + ";\n"
		checks += "  if(((long(*)(long,long,long))dlsym(h,\"" + p.fn + "\"))(0,0,(long)env) != " + idx + ") return " + idx + ";\n"
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long pending, released, secondary_released;
static long object_class(void* env, long obj) { return 66; }
static long method(void* env, long cls, const char* name, const char* sig) { return 55; }
static long throws(void* env, long obj, long method, void* args) { pending = 88; return 0; }
static long occurred(void* env) { return pending; }
static long clear(void* env) { pending = 0; return 0; }
static long drop(void* env, long ref) {
  if (ref == 77 && !pending) released++;
  if (ref == 88 && !pending) secondary_released++;
  return 0;
}
` + fns + `static long found = 99;
static long lookup(void*e,long k,char*n,char*s){(void)e;(void)k;(void)n;(void)s; return found; }
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* table[256] = {0};
` + slotInit + `  void* tptr = table; void* env = &tptr;
` + checks + `  table[15] = (void*)occurred;
  table[17] = (void*)clear;
  table[23] = (void*)drop;
  long (*optional)(long,long,long) = dlsym(h,"p_optional");
  table[33] = (void*)lookup;
  pending = 77;
  if (optional(0,0,(long)env) != 0 || pending || released != 1) return 50;
  if (optional(0,0,(long)env) != 99 || released != 1) return 51;
  found = 0;
  if (optional(0,0,(long)env) != 0) return 58;
  table[31] = (void*)object_class;
  table[33] = (void*)method;
  table[36] = table[63] = (void*)throws;
  int (*checked)(long,long,long) = dlsym(h,"p_checked");
  int (*void_failed)(long,long,long) = dlsym(h,"p_void_failed");
  pending = 77;
  if (!checked(0,0,(long)env) || pending || released != 2 || secondary_released != 2) return 52;
  if (!void_failed(0,0,(long)env) || pending || secondary_released != 3) return 53;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("exception/ref wrapper dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNIFieldAccessors(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function g_int(env: usize, cls: usize, j: usize): i32 { return jni.get_int_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }); }
function g_long(env: usize, cls: usize, j: usize): usize { return jni.get_long_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }); }
function g_obj(env: usize, cls: usize, j: usize): usize { return jni.get_object_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }).raw(); }
function s_int(env: usize, cls: usize, j: usize, v: usize): usize { return jni.set_int_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }, v); }
function g_sint(env: usize, cls: usize, j: usize): i32 { return jni.get_static_int_field(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }, unsafe { jni.static_field_id_from_raw(0 as usize) }); }
function arrlen(env: usize, cls: usize, j: usize, a: usize): i32 { return jni.get_array_length(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(a) }); }
function main(): i32 { return 0; }`
	exps := []string{"g_int", "g_long", "g_obj", "s_int", "g_sint", "arrlen"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long fld;
static long g100(void*e,long o,long f){(void)e;(void)o;(void)f;return fld;}
static long g101(void*e,long o,long f){(void)e;(void)o;(void)f;return 0x1ffffffffL;}
static long g95(void*e,long o,long f){(void)e;(void)o;(void)f;return 0xABC;}
static long s109(void*e,long o,long f,long v){(void)e;(void)o;(void)f;fld=v;return 0;}
static long g150(void*e,long c,long f){(void)e;(void)c;(void)f;return 555;}
static long g171(void*e,long a){(void)e;(void)a;return 7;}
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* t[256]={0};
  t[100]=(void*)g100; t[101]=(void*)g101; t[95]=(void*)g95;
  t[109]=(void*)s109; t[150]=(void*)g150; t[171]=(void*)g171;
  void* tp=t; void* env=&tp; long L=(long)env;
  fld=42;
  if(((int(*)(long,long,long))dlsym(h,"g_int"))(0,0,L)!=42) return 1;
  if(((unsigned long(*)(long,long,long))dlsym(h,"g_long"))(0,0,L)!=0x1ffffffffUL) return 2;
  if(((unsigned long(*)(long,long,long))dlsym(h,"g_obj"))(0,0,L)!=0xABC) return 3;
  ((unsigned long(*)(long,long,long,long))dlsym(h,"s_int"))(0,0,L,99);
  if(fld!=99) return 4;
  if(((int(*)(long,long,long))dlsym(h,"g_sint"))(0,0,L)!=555) return 5;
  if(((int(*)(long,long,long,long))dlsym(h,"arrlen"))(0,0,L,0)!=7) return 6;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("field accessor dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestAsBytesInSharedLib(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `function ab_idx(env: usize, cls: usize, i: usize): i32 {
    let s: string = "the quick brown fox";
    let b: [u8] = s.as_bytes();
    return (b[i as i32] as i32);
}
function main(): i32 { return 0; }`
	so := selfHostSharedX86(t, src, "ab_idx")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int (*pi)(long,long,long) = (int(*)(long,long,long)) dlsym(h, "ab_idx");
  if(!pi) return 101;
  /* "the quick brown fox"[16] == 'f' (index past the 32-bit truncation) */
  if(pi(0,0,16) != 'f'){ fprintf(stderr, "idx16 = %d\n", pi(0,0,16)); return 2; }
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("as_bytes in .so = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNIFloatFieldAccessors(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function p_float(env: usize, cls: usize, j: usize): i32 { return (jni.get_float_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }) * (4.0 as f32)) as i32; }
function p_double(env: usize, cls: usize, j: usize): i32 { return (jni.get_double_field(unsafe { jni.env_from_raw(j) }, jni.null(), unsafe { jni.field_id_from_raw(0 as usize) }) * 4.0) as i32; }
function p_sdouble(env: usize, cls: usize, j: usize): i32 { return (jni.get_static_double_field(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(0 as usize) }, unsafe { jni.static_field_id_from_raw(0 as usize) }) * 4.0) as i32; }
function main(): i32 { return 0; }`
	exps := []string{"p_float", "p_double", "p_sdouble"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static float  f102(void*e,long o,long f){(void)e;(void)o;(void)f;return 2.5f;}
static double d103(void*e,long o,long f){(void)e;(void)o;(void)f;return 6.25;}
static double d153(void*e,long c,long f){(void)e;(void)c;(void)f;return 9.75;}
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void* t[256]={0}; t[102]=(void*)f102; t[103]=(void*)d103; t[153]=(void*)d153;
  void* tp=t; void* env=&tp; long L=(long)env;
  if(((int(*)(long,long,long))dlsym(h,"p_float"))(0,0,L)   != 10) return 1;
  if(((int(*)(long,long,long))dlsym(h,"p_double"))(0,0,L)  != 25) return 2;
  if(((int(*)(long,long,long))dlsym(h,"p_sdouble"))(0,0,L) != 39) return 3;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("FP field accessor dispatch = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdlibInSharedLib(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/unicode";
import "std/string";
import "std/base64";
import "std/codec";
import "std/hex";
function check(env: usize, cls: usize): i32 {
    let ok: i32 = 0;
    if (("HELLO").to_lower() == "hello") { ok = ok + 1; }
    if (("hello").to_upper() == "HELLO") { ok = ok + 2; }
    if (base64.encode("Man".bytes()) == "TWFu") { ok = ok + 4; }
    if (unsafe { string_from_bytes_unchecked(__codec_bytes(base64.decode("TWFu"))) } == "Man") { ok = ok + 8; }
    if (hex.encode("AB".bytes()) == "4142") { ok = ok + 16; }
    if (unsafe { string_from_bytes_unchecked(__codec_bytes(hex.decode("4142"))) } == "AB") { ok = ok + 32; }
    return ok;
}
function main(): i32 { return 0; }
// Decode a valid fixture. Report a malformed fixture before ending the test.
function __codec_bytes(value: Result[u8[], codec.DecodeError]): u8[] {
  match (value) {
    Ok(bytes) => { return bytes; },
    Err(problem) => { eprint(problem.message()); exit(98); return []; }
  }
}
`
	exps := []string{"check"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int (*check)(long,long) = (int(*)(long,long)) dlsym(h, "check");
  if(!check) return 101;
  int r = check(0,0);
  if(r != 63){ fprintf(stderr, "stdlib bitmask = %d, want 63\n", r); return 1; }
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("stdlib in .so = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNICallMethodA(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function p_int(env: usize, cls: usize, j: usize, obj: usize, m: usize): i32 {
    return jni.call_int_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(obj) }, unsafe { jni.method_id_from_raw(m) }, jni.jvalues([10 as usize, 20 as usize, 12 as usize]));
}
function p_dbl(env: usize, cls: usize, j: usize, obj: usize, m: usize): i32 {
    return (jni.call_double_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(obj) }, unsafe { jni.method_id_from_raw(m) }, jni.jvalues([3 as usize, 4 as usize])) * 4.0) as i32;
}
function p_void(env: usize, cls: usize, j: usize, obj: usize, m: usize): i32 {
    jni.call_void_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(obj) }, unsafe { jni.method_id_from_raw(m) }, jni.jvalues([7 as usize]));
    return 0;
}
function main(): i32 { return 0; }`
	exps := []string{"p_int", "p_dbl", "p_void"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long cim(void*e,long o,long m,long long* a){(void)e;(void)o;(void)m; return (long)(a[0]+a[1]+a[2]); }
static double cdm(void*e,long o,long m,long long* a){(void)e;(void)o;(void)m; return (double)(a[0]+a[1]) + 0.25; }
static long g_void;
static long cvm(void*e,long o,long m,long long* a){(void)e;(void)o;(void)m; g_void=(long)a[0]; return 0; }
int main(int c,char**v){
  void*h=dlopen(v[1],RTLD_NOW);if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void*t[256]={0}; t[51]=(void*)cim; t[60]=(void*)cdm; t[63]=(void*)cvm;
  void*tp=t; void*env=&tp; long L=(long)env;
  if(((int(*)(long,long,long,long,long))dlsym(h,"p_int"))(0,0,L,0,0) != 42) return 1;
  if(((int(*)(long,long,long,long,long))dlsym(h,"p_dbl"))(0,0,L,0,0) != 29) return 2;
  ((int(*)(long,long,long,long,long))dlsym(h,"p_void"))(0,0,L,0,0);
  if(g_void != 7) return 3;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("Call*MethodA dispatch = %d, want 42 (out=%q)", code, out)
	}
}

// The static calls take the class, the method and the jvalues at entries
// 116, 119, 131, 134, 137, 140 and 143. jni.string_of reads the modified UTF-8 of a string, keeps
// NUL and supplementary scalars, replaces unpaired surrogates, and releases the chars.
func TestStdJNIStaticCallsAndStringOf(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function p_obj(env: usize, cls: usize, j: usize, k: usize, m: usize): i32 {
    return jni.call_static_object_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(k) }, unsafe { jni.static_method_id_from_raw(m) }, jni.jvalues([5 as usize, 6 as usize])).raw() as i32;
}
function p_int(env: usize, cls: usize, j: usize, k: usize, m: usize): i32 {
    return jni.call_static_int_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(k) }, unsafe { jni.static_method_id_from_raw(m) }, jni.jvalues([30 as usize, 12 as usize]));
}
function p_void(env: usize, cls: usize, j: usize, k: usize, m: usize): i32 {
    jni.call_static_void_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.class_from_raw(k) }, unsafe { jni.static_method_id_from_raw(m) }, jni.jvalues([9 as usize]));
    return 0;
}
function p_more(env: usize, cls: usize, j: usize): i32 {
    let k = unsafe { jni.class_from_raw(0 as usize) };
    let m = unsafe { jni.static_method_id_from_raw(0 as usize) };
    let a = jni.no_args();
    if (jni.call_static_boolean_method_a(unsafe { jni.env_from_raw(j) }, k, m, a) != 1) { return 1; }
    if (jni.call_static_long_method_a(unsafe { jni.env_from_raw(j) }, k, m, a) != 5000000000 as usize) { return 2; }
    if (jni.call_static_float_method_a(unsafe { jni.env_from_raw(j) }, k, m, a) != 1.5f32) { return 3; }
    if (jni.call_static_double_method_a(unsafe { jni.env_from_raw(j) }, k, m, a) != 2.25) { return 4; }
    return 42;
}
function p_str(env: usize, cls: usize, j: usize, s: usize, m: usize): i32 {
    let text: string = jni.string_of(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(s) });
    if (text != "h\u{e9}llo\x00🌿�X�" || jni.string_of(unsafe { jni.env_from_raw(j) }, jni.null()) != "") {
        return 0 - text.len();
    }
    return text.len();
}
function main(): i32 { return 0; }`
	so := selfHostSharedX86(t, src, "p_obj", "p_int", "p_void", "p_more", "p_str")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
static long g_class, g_method, g_void, g_released;
static long cso(void*e,long k,long m,long long* a){(void)e; g_class=k; g_method=m; return (long)(a[0]*a[1]); }
static long csi(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m; return (long)(a[0]+a[1]); }
static long csv(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m; g_void=(long)a[0]; return 0; }
static long csz(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m;(void)a; return 0x701; } /* only the low byte is the boolean */
static long csj(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m;(void)a; return 5000000000L; }
static float csf(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m;(void)a; return 1.5f; }
static double csd(void*e,long k,long m,long long* a){(void)e;(void)k;(void)m;(void)a; return 2.25; }
static const char text[] = "h\xc3\xa9llo" "\xc0\x80"    /* NUL */
                           "\xed\xa0\xbc\xed\xbc\xbf"       /* U+1F33F */
                           "\xed\xa0\x80" "X" "\xed\xb0\x80"; /* unpaired surrogates */
static long sul(void*e,long s){(void)e;(void)s; return sizeof(text)-1; }
static long suc(void*e,long s,long c){(void)e;(void)s;(void)c; return (long)text; }
static long rsu(void*e,long s,long c){(void)e;(void)s; if(c==(long)text) g_released++; return 0; }
int main(int c,char**v){
  void*h=dlopen(v[1],RTLD_NOW);if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void*t[256]={0}; t[116]=(void*)cso; t[131]=(void*)csi; t[143]=(void*)csv; t[119]=(void*)csz; t[134]=(void*)csj; t[137]=(void*)csf; t[140]=(void*)csd; t[168]=(void*)sul; t[169]=(void*)suc; t[170]=(void*)rsu;
  void*tp=t; void*env=&tp; long L=(long)env;
  if(((int(*)(long,long,long,long,long))dlsym(h,"p_obj"))(0,0,L,77,88) != 30 || g_class != 77 || g_method != 88) return 1;
  if(((int(*)(long,long,long,long,long))dlsym(h,"p_int"))(0,0,L,1,2) != 42) return 2;
  ((int(*)(long,long,long,long,long))dlsym(h,"p_void"))(0,0,L,1,2);
  if(g_void != 9) return 3;
  int n=((int(*)(long,long,long,long,long))dlsym(h,"p_str"))(0,0,L,1234,0);
  if(n != 18) { fprintf(stderr,"string_of: %d\n",n); return 4; }
  if(g_released != 1) return 5;
  int q=((int(*)(long,long,long))dlsym(h,"p_more"))(0,0,L);
  if(q != 42) { fprintf(stderr,"p_more: %d\n",q); return 6; }
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("static calls and string_of = %d, want 42 (out=%q)", code, out)
	}
}

func TestStdJNIJvalueFloatArgs(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";
function p(env: usize, cls: usize, j: usize, obj: usize, m: usize): i32 {
    let a = jni.jvalue_alloc(3);
    a = jni.jvalue_set_f64(a, 0, 2.5);
    a = jni.jvalue_set_int(a, 1, 4 as usize);
    a = jni.jvalue_set_f32(a, 2, 1.5 as f32);
    return (jni.call_double_method_a(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(obj) }, unsafe { jni.method_id_from_raw(m) }, a) * 4.0) as i32;
}
function main(): i32 { return 0; }`
	exps := []string{"p"}
	so := selfHostSharedX86(t, src, exps...)
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
static double cdm(void*e,long o,long m,unsigned char* a){
  (void)e;(void)o;(void)m;
  double d; memcpy(&d, a+0, 8);
  int i;    memcpy(&i, a+8, 4);
  float f;  memcpy(&f, a+16, 4);
  return d + (double)i + (double)f;
}
int main(int c,char**v){
  void*h=dlopen(v[1],RTLD_NOW);if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  void*t[256]={0}; t[60]=(void*)cdm; void*tp=t; void*env=&tp; long L=(long)env;
  if(((int(*)(long,long,long,long,long))dlsym(h,"p"))(0,0,L,0,0) != 32) return 1;
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("jvalue float-arg packing = %d, want 42 (out=%q)", code, out)
	}
}

func selfHostSharedX86(t *testing.T, src string, exports ...string) []byte {
	t.Helper()
	return selfHostShared(t, "x86-64-linux", src, exports...)
}

func selfHostShared(t *testing.T, target, src string, exports ...string) []byte {
	t.Helper()
	return selfHostSharedEnv(t, target, src, nil, exports...)
}

func selfHostSharedEnv(t *testing.T, target, src string, env []string, exports ...string) []byte {
	t.Helper()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	soPath := filepath.Join(dir, "libfern.so")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", target, "-shared", "-export", strings.Join(exports, ","),
		"-o", soPath, srcPath, e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv(env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host -shared: %v\n%s", err, out)
	}
	so, err := os.ReadFile(soPath)
	if err != nil {
		t.Fatal(err)
	}
	return so
}

const sharedCEntrySrc = `function greet(n: i32): i32 { let s: string = "hello" + "!"; return s.len() + n; }
function neg(x: i32): i32 { return 0 - x; }
function low(b: u8, w: u32): i64 { return (b as i64) * 100000 + (w as i64); }
function scale(x: f64, n: i32): f64 { return x * (n as f64); }
function halve(x: f32): f32 { return x * (0.5 as f32); }
function sum10(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64, g: i64, h: i64, i: i64, j: i64): i64 { return a + b + c + d + e + f + g * 10 + h * 100 + i * 1000 + j * 10000; }
function fsum9(a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64, h: f64, i: f64): f64 { return a + b + c + d + e + f + g + h * 10.0 + i * 100.0; }
function main(): i32 { return 0; }`

const sharedCEntryLoader = `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char** v){
  void* h = dlopen(v[1], RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int (*greet)(int) = dlsym(h, "greet");
  int (*neg)(int) = dlsym(h, "neg");
  long (*low)(long, long) = dlsym(h, "low");
  double (*scale)(double, int) = dlsym(h, "scale");
  float (*halve)(float) = dlsym(h, "halve");
  long (*sum10)(long,long,long,long,long,long,long,long,long,long) = dlsym(h, "sum10");
  double (*fsum9)(double,double,double,double,double,double,double,double,double) = dlsym(h, "fsum9");
  if(!greet||!neg||!low||!scale||!halve||!sum10||!fsum9) return 101;
  printf("%d %d %d %ld %g %g %ld %g\n", greet(4), greet(-10), neg(-7), low(0x1ff05, 0x100000002), scale(1.5, 4), halve(3.0f),
    sum10(1,2,3,4,5,6,7,8,9,1), fsum9(1,2,3,4,5,6,7,8,9));
  return 0;
}`

const sharedCEntryWant = "10 -4 7 500002 6 1.5 19891 1008\n"

func sharedCEntryCheck(t *testing.T, target, cc, runner string, env []string, machine elf.Machine) {
	t.Helper()
	so := selfHostShared(t, target, sharedCEntrySrc, "greet", "neg", "low", "scale", "halve", "sum10", "fsum9")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(sharedCEntryLoader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("%s loader: %v\n%s", cc, err, out)
	}
	cmd := exec.Command(ld, soPath)
	if runner != "" {
		cmd = exec.Command(runner, ld, soPath)
	}
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("loader: %v\n%s", err, out)
	}
	if got := string(out); got != sharedCEntryWant {
		t.Errorf("exports answered %q, want %q", got, sharedCEntryWant)
	}
	sharedImageCheck(t, so, machine)
}

func sharedImageCheck(t *testing.T, so []byte, machine elf.Machine) {
	t.Helper()
	f, err := elf.NewFile(bytes.NewReader(so))
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != elf.ET_DYN || f.Machine != machine {
		t.Errorf("type/machine = %v/%v, want ET_DYN/%v", f.Type, f.Machine, machine)
	}
	var dynamic, stack bool
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_DYNAMIC:
			dynamic = true
		case elf.PT_GNU_STACK:
			stack = p.Flags&elf.PF_X == 0
		case elf.PT_LOAD:
			if machine == elf.EM_AARCH64 && p.Flags&elf.PF_W != 0 && p.Flags&elf.PF_X != 0 {
				t.Errorf("a PT_LOAD at %#x is writable and executable", p.Vaddr)
			}
		}
	}
	if !dynamic || !stack {
		t.Errorf("PT_DYNAMIC present = %v, non-executable PT_GNU_STACK = %v; a loader needs both", dynamic, stack)
	}
	sharedSectionCheck(t, f, so)
	sharedBssCheck(t, f)
	if bytes.Contains(so, []byte("fern: stack overflow")) {
		t.Errorf("the shared object carries the stack-overflow handler, which would take its host's SIGSEGV")
	}
}

// The .bss of a shared object takes memory and no bytes of the file: the
// PT_LOAD that maps it ends its file bytes at or before the .bss.
func sharedBssCheck(t *testing.T, f *elf.File) {
	t.Helper()
	bss := f.Section(".bss")
	if bss == nil {
		t.Fatal("the shared object has no .bss")
	}
	if bss.Type != elf.SHT_NOBITS {
		t.Errorf(".bss is %v, want SHT_NOBITS", bss.Type)
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && bss.Addr >= p.Vaddr && bss.Addr < p.Vaddr+p.Memsz && p.Vaddr+p.Filesz > bss.Addr {
			t.Errorf("the PT_LOAD at %#x has %#x bytes in the file, so it writes the .bss at %#x into the file", p.Vaddr, p.Filesz, bss.Addr)
		}
	}
}

// The section headers that Android's loader (bionic ElfReader) requires of
// an app that targets API 26 or later: e_shentsize is 64, e_shstrndx is set,
// and a SHT_DYNAMIC section covers PT_DYNAMIC and links to a SHT_STRTAB.
func sharedSectionCheck(t *testing.T, f *elf.File, so []byte) {
	t.Helper()
	if shentsize := binary.LittleEndian.Uint16(so[58:]); shentsize != 64 {
		t.Errorf("e_shentsize = %d, want 64", shentsize)
	}
	if binary.LittleEndian.Uint16(so[62:]) == 0 {
		t.Errorf("e_shstrndx is 0")
	}
	dyn := f.SectionByType(elf.SHT_DYNAMIC)
	if dyn == nil {
		t.Fatalf("no SHT_DYNAMIC section among %d sections", len(f.Sections))
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_DYNAMIC && (p.Off != dyn.Offset || p.Filesz != dyn.Size) {
			t.Errorf(".dynamic is at %#x+%#x, PT_DYNAMIC at %#x+%#x", dyn.Offset, dyn.Size, p.Off, p.Filesz)
		}
	}
	if int(dyn.Link) >= len(f.Sections) || f.Sections[dyn.Link].Type != elf.SHT_STRTAB {
		t.Errorf(".dynamic sh_link %d is not a SHT_STRTAB", dyn.Link)
	}
	syms, err := f.DynamicSymbols()
	if err != nil {
		t.Fatalf("dynamic symbols: %v", err)
	}
	for _, s := range syms {
		if s.Section == elf.SHN_UNDEF {
			continue
		}
		if int(s.Section) >= len(f.Sections) || f.Sections[s.Section].Name != ".text" {
			t.Errorf("export %s is in section %d, not .text", s.Name, s.Section)
		}
	}
}

func TestSelfHostSharedCEntry(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	sharedCEntryCheck(t, "x86-64-linux", gcc, "", nil, elf.EM_X86_64)
}

func TestArm64SelfHostSharedCEntry(t *testing.T) {
	gcc, qemu := e2eharness.Arm64Tooling(t)
	var env []string
	if qemu != "" {
		env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	sharedCEntryCheck(t, "arm64-linux", gcc, qemu, env, elf.EM_AARCH64)
}

func TestArm64SelfHostSharedAndroid(t *testing.T) {
	so := selfHostShared(t, "arm64-android", "function answer(): i32 { return 42; }\nfunction main(): i32 { return answer(); }\n", "answer")
	sharedImageCheck(t, so, elf.EM_AARCH64)
	if !bytes.Contains(so, []byte("answer\x00")) {
		t.Errorf(".dynstr does not contain the export name")
	}
}

// An abort inside a shared object walks the Fern frames and stops at the
// export wrapper, whose frame is the stack top the wrapper records on entry.
// The loader prints the address of its main, and no frame may fall inside it.
const sharedAbortDepth = 3

func sharedAbortBacktraceCheck(t *testing.T, target, cc, runner string, env []string) {
	t.Helper()
	src := `function boom(n: i32): i32 { if (n == 0) { let xs: i32[] = [1]; return xs[n + 5]; } return boom(n - 1) + 1; }
function main(): i32 { return 0; }`
	so := selfHostShared(t, target, src, "boom")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char**v){
  printf("%lx\n",(unsigned long)(void*)&main); fflush(stdout);
  void*h=dlopen(v[1],RTLD_NOW); if(!h){fprintf(stderr,"%s\n",dlerror());return 100;}
  int(*boom)(int)=(int(*)(int))dlsym(h,"boom"); if(!boom)return 101;
  return boom(` + strconv.Itoa(sharedAbortDepth) + `);
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, "-O0", cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("%s loader: %v\n%s", cc, err, out)
	}
	cmd := exec.Command(ld, soPath)
	if runner != "" {
		cmd = exec.Command(runner, ld, soPath)
	}
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 134 {
		t.Fatalf("exit %d, want 134 from the report path\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	hostMain, err := strconv.ParseUint(strings.TrimSpace(stdout.String()), 16, 64)
	if err != nil {
		t.Fatalf("the loader did not print the address of its main: %q", stdout.String())
	}
	const head = "fern: array index out of range\nbacktrace:\n"
	if !strings.HasPrefix(stderr.String(), head) {
		t.Fatalf("stderr does not open with the cause line and the backtrace header:\n%s", stderr.String())
	}
	frames := abortFrameRe.FindAllStringSubmatch(stderr.String(), -1)
	if len(frames) == 0 {
		t.Fatalf("no frame under the backtrace header:\n%s", stderr.String())
	}
	for _, m := range frames {
		addr, err := strconv.ParseUint(m[1], 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		if addr >= hostMain && addr < hostMain+4096 {
			t.Errorf("frame %#x is inside the host's main at %#x: the walk did not stop at the export wrapper\n%s", addr, hostMain, stderr.String())
		}
	}
	// arm64 keeps a frame record in every function, so every boom activation
	// up to the one the wrapper called is a frame. x86-64 omits the frame
	// pointer where it needs none, so the count there is a lower bound.
	if target == "arm64-linux" && len(frames) != sharedAbortDepth+1 {
		t.Errorf("%d frames, want %d: one per boom activation, and none past the export wrapper\n%s", len(frames), sharedAbortDepth+1, stderr.String())
	}
}

var abortFrameRe = regexp.MustCompile(`(?m)^  0x([0-9a-f]{16})$`)

func TestSharedLibX86AbortBacktrace(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	sharedAbortBacktraceCheck(t, "x86-64-linux", gcc, "", nil)
}

func TestArm64SharedLibAbortBacktrace(t *testing.T) {
	gcc, qemu := e2eharness.Arm64Tooling(t)
	var env []string
	if qemu != "" {
		env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	sharedAbortBacktraceCheck(t, "arm64-linux", gcc, qemu, env)
}

func TestSelfHostSharedRefusals(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte("import \"std/jni\";\nstruct Bare { raw: usize }\nfunction id[T](x: T): T { return x; }\nfunction answer(): i32 { return 42; }\nfunction named(s: string): i32 { return s.len(); }\nfunction bare(b: Bare): usize { return b.raw; }\nfunction object(o: jni.Object): usize { return o.raw(); }\nfunction made(): Bare { return Bare { raw: 1 }; }\nfunction main(): i32 { return id(answer()); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	so := filepath.Join(dir, "lib.so")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no_output", []string{"-shared"}, "fern: -shared requires -o OUTPUT.so"},
		{"wasm", []string{"-shared", "-target", "wasm32-wasi", "-o", so}, `fern: -shared is only supported with -target x86-64-linux, arm64-linux, x86-64-android or arm64-android (got "wasm32-wasi")`},
		{"missing", []string{"-shared", "-export", "answer,nope", "-o", so}, "fern: -export nope: the program has no top-level function nope"},
		{"generic", []string{"-shared", "-export=id", "-o", so}, "fern: -export id: a generic function has no single body to export"},
		{"string", []string{"-shared", "-export", "named", "-o", so}, "fern: -export named: parameter s is string; C code calls a function with bool, integer, usize, f32 and f64 parameters, and structs that derive ffi.CLayout"},
		{"struct", []string{"-shared", "-export", "bare", "-o", so}, "fern: -export bare: parameter b is Bare; C code calls a function with bool, integer, usize, f32 and f64 parameters, and structs that derive ffi.CLayout"},
		{"handle", []string{"-shared", "-export", "object", "-o", so}, "fern: -export object: parameter o is jni.Object; C code calls a function with bool, integer, usize, f32 and f64 parameters, and structs that derive ffi.CLayout"},
		{"result", []string{"-shared", "-export", "made", "-o", so}, "fern: -export made: the result is Bare; C code takes a bool, an integer, a usize, an f32, an f64, a struct that derives ffi.CLayout, or nothing from a function"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(e2eharness.SelfHostCLI(t), append(c.args, src, e2eharness.SelfHostStdlibRoot(t))...)
			cmd.Env = e2eharness.ChildEnv()
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("fern %s succeeded; want the refusal %q", strings.Join(c.args, " "), c.want)
			}
			if got := strings.TrimSpace(string(out)); got != c.want {
				t.Errorf("stderr = %q, want %q", got, c.want)
			}
		})
	}
}

// A shared object has no _start. The loader calls its .init_array entry with
// argc, argv and envp, so env, environ and args work in a library: before,
// env read through a null pointer.
const sharedEnvSrc = `import "std/process";
function probe(): i32 {
  let r: i32 = 0;
  if let Some(v) = env("FERN_SHARED_PROBE") {
    if (v == "yes") {
      r = r + 1;
    }
  }
  for e in process.environment() {
    if (e == "FERN_SHARED_PROBE=yes") {
      r = r + 2;
    }
  }
  if (args().len() == 3) {
    r = r + 4;
  }
  return r;
}
function main(): i32 { return 0; }
`

const sharedProbeLoader = `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char **v) {
  void *h = dlopen(v[1], RTLD_NOW);
  if (!h) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  int (*f)(void) = (int (*)(void))dlsym(h, v[2]);
  if (!f) return 101;
  return f();
}`

func TestCLISharedEnvAndArgs(t *testing.T) {
	bin := buildFernCLI(t)
	build := func(t *testing.T, target, gcc string) (so, ld string) {
		dir := t.TempDir()
		src := filepath.Join(dir, "prog.fern")
		if err := os.WriteFile(src, []byte(sharedEnvSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		so = filepath.Join(dir, "libprobe.so")
		if o, err := exec.Command(bin, "-target", target, "-shared", "-export", "probe", "-o", so, src).CombinedOutput(); err != nil {
			t.Fatalf("-shared build failed: %v\n%s", err, o)
		}
		cPath := filepath.Join(dir, "ld.c")
		if err := os.WriteFile(cPath, []byte(sharedProbeLoader), 0o644); err != nil {
			t.Fatal(err)
		}
		ld = filepath.Join(dir, "ld")
		if o, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
			t.Fatalf("gcc loader: %v\n%s", err, o)
		}
		return so, ld
	}
	check := func(t *testing.T, cmd *exec.Cmd) {
		cmd.Env = append(append(os.Environ(), cmd.Env...), "FERN_SHARED_PROBE=yes")
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 7 {
			t.Fatalf("probe = %d, want 7: 1 for env, 2 for environ, 4 for args (out=%q)", code, out)
		}
	}

	t.Run("x86_64", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		if runtime.GOARCH != "amd64" {
			t.Skip("host is not amd64")
		}
		so, ld := build(t, "x86-64-linux", gcc)
		check(t, exec.Command(ld, so, "probe"))
	})

	t.Run("arm64", func(t *testing.T) {
		gcc, qemu := e2eharness.Arm64Tooling(t)
		e2eharness.Arm64CLibc(t, gcc)
		so, ld := build(t, "arm64-linux", gcc)
		cmd := e2eharness.RunArm64Bin(qemu, ld, so, "probe")
		if qemu != "" {
			cmd.Env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
		}
		check(t, cmd)
	})
}

// Each kind of ID has its own type, so a call with the wrong kind is an
// error of the checker.
func TestStdJNIWrongKindIsRefused(t *testing.T) {
	bin := buildFernCLI(t)
	const class = "jni.find_class(e, \"java/lang/String\")"
	for _, tc := range []struct{ name, expr, want string }{
		{"a static method on an object", "jni.call_object_method_a(e, o, jni.get_static_method_id(e, c, \"m\", \"()V\"), 0 as usize)", "expected jni.MethodId, got jni.StaticMethodId"},
		{"a method on a class", "jni.call_static_object_method_a(e, c, jni.get_method_id(e, c, \"m\", \"()V\"), 0 as usize)", "expected jni.StaticMethodId, got jni.MethodId"},
		{"a method as a field", "jni.get_object_field(e, o, jni.get_method_id(e, c, \"m\", \"()V\"))", "expected jni.FieldId, got jni.MethodId"},
		{"a static field on an object", "jni.get_object_field(e, o, jni.get_static_field_id(e, c, \"m\", \"I\"))", "expected jni.FieldId, got jni.StaticFieldId"},
		{"an object as a class", "jni.alloc_object(e, o)", "expected jni.Class, got usize"},
		{"a member that a device can lack", "jni.call_object_method_a(e, o, jni.optional_method_id(e, c, \"m\", \"()V\"), 0 as usize)", "expected jni.MethodId, got Option[jni.MethodId]"},
		{"an object as the environment", "jni.alloc_object(o, c)", "expected jni.Env, got usize"},
		{"the virtual machine as the environment", "jni.alloc_object(jni.java_vm(e), c)", "expected jni.Env, got jni.JavaVm"},
		{"a thread that can have no environment", "jni.alloc_object(jni.thread_env(jni.java_vm(e)), c)", "expected jni.Env, got Option[jni.Env]"},
		{"a local reference deleted as a global one", "jni.delete_global_ref(e, jni.new_string(e, \"a\"))", "expected jni.Global, got jni.Local"},
		{"a global reference deleted as a local one", "jni.delete_local_ref(e, jni.new_global_ref(e, o))", "expected jni.Local, got jni.Global"},
		{"a weak reference deleted as a global one", "jni.delete_global_ref(e, jni.new_weak_global_ref(e, o))", "expected jni.Global, got jni.WeakGlobal"},
		{"a global reference deleted as a weak one", "jni.delete_weak_global_ref(e, jni.new_global_ref(e, o))", "expected jni.WeakGlobal, got jni.Global"},
		{"a local class deleted as a global one", "jni.delete_global_class(e, c)", "expected jni.GlobalClass, got jni.Class"},
		{"an argument deleted as a local reference", "jni.delete_local_ref(e, o)", "expected jni.Local, got usize"},
		{"an object deleted as a local one", "jni.delete_local_ref(e, unsafe { jni.object_from_raw(o) })", "expected jni.Local, got jni.Object"},
		{"a global class deleted as a local one", "jni.delete_local_class(e, jni.new_global_class(e, c))", "expected jni.LocalClass, got jni.GlobalClass"},
		{"a borrowed class deleted", "jni.delete_local_class(e, c)", "expected jni.LocalClass, got jni.Class"},
		{"a local class deleted as an object", "jni.delete_local_ref(e, l)", "expected jni.Local, got jni.LocalClass"},
	} {
		src := filepath.Join(t.TempDir(), "a.fern")
		body := "import \"std/jni\";\nfunction f(e: jni.Env, o: usize): usize {\n  let l = " + class + ";\n  let c = l.borrow();\n  return " + tc.expr + ";\n}\nfunction main(): i32 { return f(unsafe { jni.env_from_raw(0 as usize) }, 0 as usize) as i32; }\n"
		if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "-check", src).CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Errorf("%s: got %v, want %q\n%s", tc.name, err, tc.want, out)
		}
	}
}
