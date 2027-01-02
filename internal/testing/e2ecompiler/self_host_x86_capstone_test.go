package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSelfHostX86Capstone(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("native x86-64 run requires an amd64 host")
	}
	gcc, runner := x86_64Tooling(t)

	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_run.fern")
	asmRun := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "asm_run")
	imager := buildX86ImageDriver(t, gcc)

	cases := []struct {
		name    string
		prog    string
		want    int
		wantOut string
	}{
		{"arith", "function main(): i32 { let x: i32 = 40; let y: i32 = 2; return x + y; }\n", 42, ""},
		{"while", "function main(): i32 { let s: i32 = 0; let i: i32 = 0; while (i < 7) { s = s + 6; i = i + 1; } return s; }\n", 42, ""},
		{"ifelse", "function main(): i32 { let x: i32 = 10; if (x > 5) { return 42; } return 0; }\n", 42, ""},
		{"call", "function add(a: i32, b: i32): i32 { return a + b; }\nfunction main(): i32 { return add(40, 2); }\n", 42, ""},
		{"recur", "function fib(n: i32): i32 { if (n < 2) { return n; } return fib(n - 1) + fib(n - 2); }\nfunction main(): i32 { return fib(9) + 8; }\n", 42, ""},
		{"float", "function main(): i32 { let x: f64 = 84.0; let y: f64 = 2.0; let z: f64 = x / y; return z as i32; }\n", 42, ""},
		{"string", "function main(): i32 { write(\"hi!\"); return 0; }\n", 0, "hi!"},
		{"struct", "struct P { x: i32, y: i32 }\nfunction main(): i32 { let p = P { x: 40, y: 2 }; return p.x + p.y; }\n", 42, ""},
		{"array", "function main(): i32 { let a = [10, 20, 12]; let s = 0; let i = 0; while (i < 3) { s = s + a[i]; i = i + 1; } return s; }\n", 42, ""},
		{"strlen", "function main(): i32 { let s = \"hello world\"; return s.len() as i32 + 31; }\n", 42, ""},
		{"strchar", "function main(): i32 { let s = \"*abc\"; return s[0] as i32; }\n", 42, ""},
		{"memchr", "function main(): i32 { let s = \"aaaaaaaaaaaaaaaaaaaa*aaa\"; return __memchr(s, 42, 0) + 22; }\n", 42, ""},
		{"asciirun", "function main(): i32 { let s = \"aaaaaaaaaaaaaaaaaaaaaaaa\"; return __ascii_run(s, 0) + 18; }\n", 42, ""},
		{"rmemchr", "function main(): i32 { let s = \"aa*aaaaaaaaaaaaaaaaaaaaa\"; return __rmemchr(s, 42, 23) + 40; }\n", 42, ""},
		{"mismatch", "function main(): i32 { let a = \"aaaaaaaaaaaaaaaaaaaabaaa\"; let b = \"aaaaaaaaaaaaaaaaaaaacaaa\"; return __mismatch(a, 0, b, 0, 24) + 22; }\n", 42, ""},
		{"mismatchwindow", "function main(): i32 { let a = \"abcdefghijklm\"; let b = \"abcdefghijXlm\"; return __mismatch(a, 0, b, 0, 13) + 32; }\n", 42, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asmText := runCapture(t, gcc, runner, asmRun, []byte(tc.prog))
			if len(asmText) == 0 {
				t.Fatal("asm.fern produced no assembly")
			}
			bin := x86Image(t, imager, runner, string(asmText))
			binPath := filepath.Join(dir, tc.name+".bin")
			if err := os.WriteFile(binPath, bin, 0o755); err != nil {
				t.Fatalf("write binary: %v", err)
			}
			stdout, runErr := exec.Command(binPath).Output()
			got := 0
			if runErr != nil {
				ee, ok := runErr.(*exec.ExitError)
				if !ok {
					t.Fatalf("run failed (not an exit code): %v\n--- asm ---\n%s", runErr, asmText)
				}
				got = ee.ExitCode()
			}
			if got != tc.want {
				t.Fatalf("exit code = %d, want %d\n--- asm ---\n%s", got, tc.want, asmText)
			}
			if tc.wantOut != "" && string(stdout) != tc.wantOut {
				t.Fatalf("stdout = %q, want %q\n--- asm ---\n%s", string(stdout), tc.wantOut, asmText)
			}
		})
	}
}

// x86ImageDriver reads the assembly text of a program and writes the image
// that the compiler makes from it.
const x86ImageDriver = `import "std/io";
import "./elfimage";
function main(): i32 {
  let Ok(text) = io.read_all_stdin() else {
    return 1;
  };
  let image = elfimage.x86_elf_binary(text, [], false, false, "", "", false, false);
  if image.bytes.len() == 0 {
    return 2;
  }
  match io.stdout().write_bytes(image.bytes[:]) {
    Ok(_) => 0,
    Err(_) => 3,
  }
}
`

func buildX86ImageDriver(t *testing.T, gcc string) string {
	t.Helper()
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "x86_image.fern"), []byte(x86ImageDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	return buildSelfHostBin(t, gcc, dir, "x86_image.fern", "x86_image")
}

func x86Image(t *testing.T, driver string, runner []string, asm string) []byte {
	t.Helper()
	cmd := runX86_64Bin(runner, driver)
	cmd.Stdin = strings.NewReader(asm)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	bin, err := cmd.Output()
	if err != nil {
		t.Fatalf("image driver: %v\n%s\n--- asm ---\n%s", err, stderr.String(), asm)
	}
	if !bytes.HasPrefix(bin, []byte("\x7fELF")) {
		t.Fatalf("output is not an ELF (bad magic): % x", bin[:min(4, len(bin))])
	}
	return bin
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}
