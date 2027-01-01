package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func usizeCase(t *testing.T, name string) (src, want string) {
	t.Helper()
	dir := filepath.Join(e2eharness.ConformanceCases(), name)
	src = filepath.Join(dir, "main.fern")
	b, err := os.ReadFile(filepath.Join(dir, "expected.stdout"))
	if err != nil {
		t.Fatal(err)
	}
	return src, string(b)
}

const interpUsizeProgram = `import "core/int";
import "std/u64";

function wide(a: i64): usize {
    return a as usize;
}

function main(): i32 {
    let z: usize = 0;
    let max: usize = 18446744073709551615;
    print((z - 1).to_string());
    print((wide(4294967295) + wide(1)).to_string());
    print((max + 1).to_string());
    print((max >> 1).to_string());
    print((max / 3).to_string());
    print((wide(1) << 64).to_string());
    print((-wide(1)).to_string());
    print((10000000000.0 as usize).to_string());
    if (z - 1 > z) {
        print("a borrow reads unsigned");
    }
    print(f"{max}");
    return 0;
}
`

func TestSelfHostInterpUsizeIsTheHostWidth(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpUsizeProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	want := "18446744073709551615\n4294967296\n0\n9223372036854775807\n6148914691236517205\n1\n" +
		"18446744073709551615\n10000000000\na borrow reads unsigned\n18446744073709551615\n"
	if string(out) != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestSelfHostWasmRefusesAUsizeLiteralPast32Bits(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `function main(): i32 {
  let x: usize = 4294967296;
  if (x > 0) {
    return 1;
  }
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	cli.emit(t, src, "x86-64-linux")
	out := filepath.Join(t.TempDir(), "out.wat")
	msg, err := runX86_64Bin(cli.runner, cli.bin, "-target", "wasm32-wasi", "-emit", "asm", "-o", out, src, cli.stdlib).CombinedOutput()
	if err == nil {
		t.Fatalf("wasm32 accepted a usize literal past u32::MAX:\n%s", msg)
	}
	if want := "main.fern:2:18: error[E047]: literal 4294967296 does not fit in usize on wasm32, where usize is 32 bits"; !strings.Contains(string(msg), want) {
		t.Fatalf("diagnostic %q does not say %q", msg, want)
	}
}

func TestSelfHostUsizeLiteralRangeOfTheTarget(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const defs = "struct Box { v: usize }\nfunction id(n: usize): usize { n }\n"
	for _, tc := range []struct{ name, top, body, literal string }{
		{"local", "", "let a: usize = 4294967296; print(a.to_string());", "4294967296"},
		{"suffix", "", "print((4_294_967_296usize).to_string());", "4_294_967_296"},
		{"argument", "", "print(id(0x1_0000_0000).to_string());", "0x1_0000_0000"},
		{"field", "", "print(Box { v: 0x1FFFFFFFF }.v.to_string());", "0x1FFFFFFFF"},
		{"element", "", "let a: usize[] = [1, 4294967296]; print(a[1].to_string());", "4294967296"},
		{"operand", "", "if id(1) == 4294967296 { print(\"x\"); }", "4294967296"},
		{"pattern", "", "match id(1) { 4294967296 => print(\"x\"), _ => print(\"y\") }", "4294967296"},
		{"lambda", "", "let g = (x: usize): usize => x + 4294967296; print(g(1).to_string());", "4294967296"},
		{"constant", "const W: usize = 4294967296;\n", "print(W.to_string());", "4294967296"},
		{"generic", "function g[T](x: T): usize { 4294967296 }\n", "print(g(true).to_string());", "4294967296"},
		{"largest", "", "print(id(4294967295).to_string()); print(id(0xFFFF_FFFF).to_string());", ""},
		{"unreached function", "function dead(): usize { 4294967296 }\n", "print(\"x\");", ""},
		{"branch of another target", "", "if target_arch() != \"wasm32\" { print(id(4294967296).to_string()); }", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			prog := defs + tc.top + "function main(): i32 {\n  " + tc.body + "\n  0\n}\n"
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := runX86_64Bin(cli.runner, cli.bin, "-check", "-target", "x86-64-linux", src, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("x86-64-linux: %v\n%s", err, out)
			}
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", "-target", "wasm32-wasi", src, cli.stdlib).CombinedOutput()
			if tc.literal == "" {
				if err != nil {
					t.Fatalf("wasm32-wasi: %v\n%s", err, out)
				}
				return
			}
			at := strings.Index(prog, tc.literal)
			line := strings.Count(prog[:at], "\n") + 1
			col := at - strings.LastIndex(prog[:at], "\n")
			want := fmt.Sprintf("main.fern:%d:%d: error[E047]: literal %s does not fit in usize on wasm32, where usize is 32 bits", line, col, tc.literal)
			if err == nil || !strings.Contains(string(out), want) {
				t.Fatalf("got %v\n%s\nwant %q", err, out, want)
			}
		})
	}
}
