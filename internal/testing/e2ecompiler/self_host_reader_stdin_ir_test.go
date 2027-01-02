package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var readerStdinIRCases = []struct {
	name     string
	main     string
	stdin    string
	wantSyms []string
}{
	{"count-bytes", `function main(): i32 { let r: Reader = stdin(); let n: i32 = 0; while (true) { match (r.read_chunk(4096)) { Ok(c) => { if (c.len() == 0) { let _ = r.close(); return n; } n = n + c.len(); }, Err(e) => { let _ = r.close(); return n; } } } return n; }`, "hello", []string{"call __fn___fern_reader_read_chunk", "call __fn___fern_reader_close"}},
	{"empty", `function main(): i32 { let r: Reader = stdin(); let n: i32 = 0; while (true) { match (r.read_chunk(4096)) { Ok(c) => { if (c.len() == 0) { let _ = r.close(); return n; } n = n + c.len(); }, Err(e) => { let _ = r.close(); return n; } } } return n; }`, "", []string{"call __fn___fern_reader_read_chunk", "call __fn___fern_reader_close"}},
	{"longer", `function main(): i32 { let r: Reader = stdin(); let n: i32 = 0; while (true) { match (r.read_chunk(4096)) { Ok(c) => { if (c.len() == 0) { let _ = r.close(); return n; } n = n + c.len(); }, Err(e) => { let _ = r.close(); return n; } } } return n; }`, "hello world test", []string{"call __fn___fern_reader_read_chunk", "call __fn___fern_reader_close"}},
	{"single-chunk", `function main(): i32 { let r: Reader = stdin(); return match (r.read_chunk(4096)) { Ok(c) => c.len(), Err(e) => 0 }; }`, "abcd", []string{"call __fn___fern_reader_read_chunk"}},
	{"close-only", `function main(): i32 { let r: Reader = stdin(); let _ = r.close(); return 7; }`, "ignored", []string{"call __fn___fern_reader_close"}},
}

func runExitStdin(t *testing.T, bin, in string) int {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(in)
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode()
}

func interpExitStdin(t *testing.T, interpBin, src, in string) int {
	t.Helper()
	f := filepath.Join(t.TempDir(), "oracle.fern")
	if err := os.WriteFile(f, []byte(e2eharness.ImportStdlibCalls(src)), 0o644); err != nil {
		t.Fatalf("write oracle src: %v", err)
	}
	cmd := exec.Command(interpBin, "-interp", f)
	cmd.Stdin = strings.NewReader(in)
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode()
}

func TestSelfHostReaderStdinIRX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("stdin-reading driver test runs only natively")
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_run.fern", "drivers/asm_pathprobe_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")
	probeBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_pathprobe_run.fern", "pathprobe")

	for _, tc := range readerStdinIRCases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.main + "\n")
			want := interpExitStdin(t, interpBin, tc.main, tc.stdin)
			path := strings.TrimSpace(string(runCapture(t, gcc, runner, probeBin, src)))
			if path != "ir" {
				t.Fatalf("%s routed through %q path, want \"ir\"", tc.name, path)
			}
			asm := runCapture(t, gcc, runner, driverBin, src)
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			for _, sym := range tc.wantSyms {
				if !bytes.Contains(asm, []byte(sym)) {
					t.Fatalf("%s: emitted asm has no %q", tc.name, sym)
				}
			}
			progBin := buildBin(t, gcc, dir, tc.name, string(asm))
			if code := runExitStdin(t, progBin, tc.stdin); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", tc.name, code, want)
			}
		})
	}
}

func TestSelfHostReadAllStdinModloadIRX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading driver test runs only natively (argv paths)")
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_load_run.fern")
	mmc := buildSelfHostBin(t, gcc, dir, "drivers/asm_load_run.fern", "mmc")
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}

	const prog = "import \"std/io\";\nfunction main(): i32 { match (io.read_all_stdin()) { Ok(text) => { return text.len(); }, Err(_) => { return 253; } } }\n"
	for _, in := range []string{"hello", "", "hello world test"} {
		t.Run("len-"+itoaLen(in), func(t *testing.T) {
			proj := t.TempDir()
			mainPath := filepath.Join(proj, "main.fern")
			if err := os.WriteFile(mainPath, []byte(prog), 0o644); err != nil {
				t.Fatalf("write main.fern: %v", err)
			}
			probe, err := exec.Command(mmc, mainPath, stdlibRoot, "-ir-probe").Output()
			if err != nil {
				t.Fatalf("ir-probe: %v", err)
			}
			if !bytes.Contains(probe, []byte("module: IR")) {
				t.Fatalf("read_all_stdin program did not route IR:\n%s", probe)
			}
			asm, err := exec.Command(mmc, mainPath, stdlibRoot).Output()
			if err != nil || len(asm) == 0 {
				t.Fatalf("loader compile: %v", err)
			}
			progBin := buildBin(t, gcc, dir, "readall_"+itoaLen(in), string(asm))
			want := interpExitStdin(t, interpBin, prog, in)
			if code := runExitStdin(t, progBin, in); code != want {
				t.Errorf("read_all_stdin(%q) exited %d, want %d (interp oracle)", in, code, want)
			}
		})
	}
}

func itoaLen(s string) string {
	n := len(s)
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
