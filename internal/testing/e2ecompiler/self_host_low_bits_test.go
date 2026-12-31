package e2ecompiler

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const lowBitsProgram = `import "std/u64";
@noinline function low(x: u64, n: i32): u64 { return x & (1u64 << n as u64) - 1u64; }
@noinline function low_left(x: u64, n: i32): u64 { return ((1u64 << n as u64) - 1u64) & x; }
@noinline function low_byte(x: u64, e: i32): u64 { return x & (1u64 << (e & 255) as u64) - 1u64; }
@noinline function low_nib(x: u64, e: i32): u64 { return x & (1u64 << (e >> 8 & 15) as u64) - 1u64; }
@noinline function low_i64(x: i64, n: i64): i64 { return x & (1i64 << n) - 1i64; }
@noinline function narrow(x: i32, n: i32): i32 { return x & (1 << n) - 1; }
@noinline function pressure(a: u64,b: u64,c: u64,d: u64,e: u64,f: u64,g: u64,h: u64,i: u64,j: u64,k: u64,l: u64,m: u64, n: i32): u64 {
 let r = a & (1u64 << n as u64) - 1u64; r = r + (c & (1u64 << (n + 1) as u64) - 1u64); r = r + (e & (1u64 << (n + 2) as u64) - 1u64); r = r + (g & (1u64 << (n + 3) as u64) - 1u64);
 return r + a+b+c+d+e+f+g+h+i+j+k+l+m;
}
function main(): i32 {
 let edges: u64[] = [0u64,1u64,0x7fffffffffffffffu64,0x8000000000000000u64,0xffffffffffffffffu64,0x123456789abcdef0u64,0xedcba98765432110u64];
 let counts: i32[] = [0,1,7,8,31,32,33,62,63,64,65,127,128,255,256,319,-1,-64,0x0f00,0x3f3f];
 let acc = 0u64;
 for x in edges { for n in counts {
   let r = low(x,n) + 3u64*low_left(x,n) + 5u64*low_byte(x,n) + 7u64*low_nib(x,n) + 11u64*(low_i64(x as i64, n as i64) as u64) + 13u64*(narrow(x as i32, n) as i64 as u64);
   r = r + pressure(x,x+1u64,x+2u64,x+3u64,x^0x55u64,x-9u64,x*3u64,x*5u64,x+9u64,x+7u64,x*11u64,x*13u64,x^0xffu64,n);
   acc = acc*1000003u64+r;
 } }
 print(acc.to_string()); return 0;
}
`

func lowBitsExpected() string {
	edges := []uint64{0, 1, 0x7fffffffffffffff, 0x8000000000000000, 0xffffffffffffffff, 0x123456789abcdef0, 0xedcba98765432110}
	counts := []int32{0, 1, 7, 8, 31, 32, 33, 62, 63, 64, 65, 127, 128, 255, 256, 319, -1, -64, 0x0f00, 0x3f3f}
	mask := func(n int32) uint64 { return uint64(1)<<(uint32(n)&63) - 1 }
	var acc uint64
	for _, x := range edges {
		for _, n := range counts {
			narrow := int32(x) & (int32(1)<<(uint32(n)&31) - 1)
			r := 15*(x&mask(n)) + 5*(x&mask(n&255)) + 7*(x&mask(n>>8&15)) + 13*uint64(int64(narrow))
			v := []uint64{x, x + 1, x + 2, x + 3, x ^ 0x55, x - 9, x * 3, x * 5, x + 9, x + 7, x * 11, x * 13, x ^ 0xff}
			r += v[0]&mask(n) + v[2]&mask(n+1) + v[4]&mask(n+2) + v[6]&mask(n+3)
			for _, s := range v {
				r += s
			}
			acc = acc*1000003 + r
		}
	}
	return strconv.FormatUint(acc, 10) + "\n"
}

func TestSelfHostLowBits(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lowBitsProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if target != "wasm32-wasi" {
				raw, err := os.ReadFile(cli.emit(t, src, target))
				if err != nil {
					t.Fatal(err)
				}
				op := regexp.MustCompile(`(?m)^\s+bzhiq\s`)
				if target == "arm64-linux" {
					op = regexp.MustCompile(`(?m)^\s+lsl x4, x4, \w+\n\s+bic\s`)
				}
				for _, fn := range []string{"low", "low_left", "low_byte", "low_nib", "low_i64", "pressure"} {
					body := tailCallBody(t, string(raw), fn)
					if !op.MatchString(body) {
						t.Errorf("%s has no fused low-bits mask:\n%s", fn, body)
					}
				}
				if op.MatchString(tailCallBody(t, string(raw), "narrow")) {
					t.Error("a 32-bit mask was fused as a 64-bit mask")
				}
				if target == "x86-64-linux" {
					if strings.Contains(tailCallBody(t, string(raw), "low_nib"), "$63") {
						t.Error("a count that is less than 64 got a mask")
					}
					if body := tailCallBody(t, string(raw), "low_byte"); strings.Contains(body, "$255") || strings.Contains(body, "movzb") {
						t.Errorf("the mask of the count did not replace the 8-bit mask:\n%s", body)
					}
				}
			}
			var cmd *exec.Cmd
			switch target {
			case "x86-64-linux":
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, src))
			case "arm64-linux":
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
			default:
				cmd = exec.Command("wasmtime", "run", cli.emit(t, src, target))
			}
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != lowBitsExpected() {
				t.Fatalf("%s: %v: %s, want %s", target, err, out, lowBitsExpected())
			}
		})
	}
}

// lowBitsSpillProgram has more live words than registers, and reads each word
// on the two sides of a mask.
func lowBitsSpillProgram() string {
	const words = 26
	var b strings.Builder
	b.WriteString("import \"std/u64\";\n@noinline function held(a: u64, n: i32): u64 {\n  let r = 0u64;\n")
	sum := "r"
	for i := range words {
		fmt.Fprintf(&b, "  let v%d = a * %du64 + %du64;\n", i, 2*i+3, i)
		sum += fmt.Sprintf(" + v%d", i)
	}
	for i := range words {
		fmt.Fprintf(&b, "  r = r * 31u64 + (v%d ^ r);\n  r = r & (1u64 << n as u64) - 1u64;\n  r = r + v%d * 5u64;\n", i, i)
	}
	b.WriteString("  " + sum + "\n}\nfunction main(): i32 {\n  for n in [0, 7, 31, 40, 63] { print(held(12345u64, n).to_string()); }\n  0\n}\n")
	return b.String()
}

func lowBitsSpillExpected() string {
	var out strings.Builder
	for _, n := range []int{0, 7, 31, 40, 63} {
		var r, sum uint64
		for i := range uint64(26) {
			v := 12345*(2*i+3) + i
			r = (r*31 + (v ^ r)) & (1<<n - 1)
			r += v * 5
			sum += v
		}
		fmt.Fprintf(&out, "%d\n", r+sum)
	}
	return out.String()
}

// The scratch register of a mask can hold a spilled word before the mask.
func TestSelfHostLowBitsBetweenReadsOfASpill(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lowBitsSpillProgram()), 0o644); err != nil {
		t.Fatal(err)
	}
	_, qemu := arm64Tooling(t)
	for target, cmd := range map[string]*exec.Cmd{
		"x86-64-linux": runX86_64Bin(cli.runner, cli.x86Binary(t, src)),
		"arm64-linux":  runArm64Bin(qemu, cli.arm64Binary(t, src)),
	} {
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != lowBitsSpillExpected() {
			t.Errorf("%s: %v: %s, want %s", target, err, out, lowBitsSpillExpected())
		}
	}
}

const lowBitsSpilledProgram = `// Each table has four sizes and then four next states.
@noinline function walk(a: i32[], b: i32[], c: i32[], bits: u64, steps: i32): i64 {
  let x = 0;
  let y = 0;
  let z = 0;
  let sum = 0i64;
  for k in 0..steps {
    let word = (bits >> (k & 15) as u64) as i64;
    let lx = word & (1i64 << a[x] as i64) - 1i64;
    x = a[4 + (x + lx as i32 & 3)];
    let ly = word & (1i64 << b[y] as i64) - 1i64;
    y = b[4 + (y + ly as i32 & 3)];
    let lz = word & (1i64 << c[z] as i64) - 1i64;
    z = c[4 + (z + lz as i32 & 3)];
    sum = sum * 7i64 + lx + ly * 3i64 + lz * 5i64 + (x + y + z) as i64;
  }
  return sum;
}
function main(): i32 {
  print(walk([1, 2, 3, 1, 2, 0, 3, 1], [2, 1, 1, 3, 1, 3, 0, 2], [3, 3, 2, 1, 3, 2, 1, 0], 0x123456789abcdefu64, 20).to_string());
  return 0;
}
`

// The mask changes a scratch register. With few registers the tables are in
// frame slots, and a read after the mask must load its table again.
func TestSelfHostLowBitsSpilledTables(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lowBitsSpilledProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = "608585385677478606\n"
	for target, all := range map[string]int{"x86-64-linux": 14, "arm64-linux": 23} {
		for _, free := range []int{0, 1, 4, 6, 8, 10, 12} {
			t.Run(fmt.Sprintf("%s/%d", target, free), func(t *testing.T) {
				deny := fmt.Sprintf("FERN_DEBUG_SSA_DENY=%d", 1<<all-1<<free)
				bin := filepath.Join(t.TempDir(), "main")
				build := runX86_64Bin(cli.runner, cli.bin, "-target", target, "-o", bin, src, cli.stdlib)
				build.Env = append(childEnv(), deny)
				if out, err := build.CombinedOutput(); err != nil {
					t.Fatalf("compile: %v\n%s", err, out)
				}
				cmd := runX86_64Bin(cli.runner, bin)
				if target == "arm64-linux" {
					_, qemu := arm64Tooling(t)
					cmd = runArm64Bin(qemu, bin)
				}
				if out, err := cmd.CombinedOutput(); err != nil || string(out) != want {
					t.Errorf("%v: %q, want %q", err, out, want)
				}
			})
		}
	}
}

const lowMaskMoveProgram = `@noinline function bytes(x: i64, y: i64): i64 {
 let b = x & 255;
 let w = x & 65535;
 return b * y + w * 3 + x;
}
function main(): i32 {
 let acc = 0i64;
 for x in [0i64, 255i64, 256i64, 65535i64, 65536i64, -1i64, 0x123456789abcdefi64, -0x123456789abcdefi64] {
  acc = acc * 31i64 + bytes(x, 7i64);
 }
 return (acc & 127i64) as i32;
}
`

func lowMaskMoveExpected() int {
	var acc int64
	for _, x := range []int64{0, 255, 256, 65535, 65536, -1, 0x123456789abcdef, -0x123456789abcdef} {
		acc = acc*31 + (x&255)*7 + (x&65535)*3 + x
	}
	return int(acc & 127)
}

// An AND with 255 or 65535 into another register is one zero-extending move.
func TestSelfHostX86LowMaskMove(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lowMaskMoveProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	body := tailCallBody(t, string(raw), "bytes")
	for _, want := range []string{"movzbl", "movzwl"} {
		if !strings.Contains(body, want) {
			t.Errorf("bytes has no %s:\n%s", want, body)
		}
	}
	err = runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if code != lowMaskMoveExpected() {
		t.Fatalf("exit %d, want %d", code, lowMaskMoveExpected())
	}
}

func TestSelfHostX86GasBzhi(t *testing.T) {
	gcc, _ := x86_64Tooling(t)
	var asm strings.Builder
	asm.WriteString(".text\n_start:\n")
	regs := []string{"%rax", "%rcx", "%rdx", "%rbx", "%rsp", "%rbp", "%rsi", "%rdi", "%r8", "%r9", "%r10", "%r11", "%r12", "%r13", "%r14", "%r15"}
	for d := 0; d < 16; d++ {
		for a := 0; a < 16; a++ {
			for b := 0; b < 16; b++ {
				fmt.Fprintf(&asm, " bzhiq %s, %s, %s\n", regs[a], regs[b], regs[d])
			}
		}
	}
	asm.WriteString(" bzhiq %r11, -80(%rbp), %r9\n bzhiq %r14, 8(%r12,%r13,4), %r15\n bzhiq %rdx, _start(%rip), %rcx\n bzhiq %r8, -264(%r8), %r8\n")
	dir := t.TempDir()
	src := filepath.Join(dir, "all.s")
	obj := filepath.Join(dir, "all.o")
	if err := os.WriteFile(src, []byte(asm.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(gcc, "-c", "-o", obj, src).CombinedOutput(); err != nil {
		t.Fatalf("GNU as: %v: %s", err, out)
	}
	object, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer object.Close()
	section := object.Section(".text")
	if section == nil {
		t.Fatal("GNU object has no text section")
	}
	expected, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	main := fmt.Sprintf(`function main(): i32 {
 for bad in ["bzhiq %%rax, %%ecx, %%rdx", "bzhiq (%%rax), %%rcx, %%rdx", "bzhiq %%rax, %%rdx", "bzhiq %%eax, %%rcx, %%rdx"] {
  if (x86_gas_assemble(".text\n_start:\n " + bad + "\n").unknown.len() == 0) { return 93; }
 }
 let a: X86Asm = x86_gas_assemble(%q);
 if (a.unknown.len() > 0) { return 90; }
 let exp: string = "%x";
 if (a.text.len()*2 != exp.len()) { return 91; }
 let digits: string = "0123456789abcdef";
 let i=0; while (i<a.text.len()) {
   let b: i32 = a.text[i] as i32;
   if (digits[b >> 4] != exp[i*2] || digits[b & 15] != exp[i*2+1]) { return 92; }
   i=i+1;
 }
 return 0;
}`, asm.String(), expected)
	runX86GasWasmSelfTest(t, "x86_gas_bzhi", main)
}
