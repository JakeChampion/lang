package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var memoLine = regexp.MustCompile(`FERN_RC_CERTIFY: memo hits=(\d+) misses=(\d+)`)

func compileCapturing(t *testing.T, cli *selfHostCLI, src string, env ...string) (string, int) {
	t.Helper()
	return compileCapturingWith(t, cli, cli.bin, src, env...)
}

func compileCapturingWith(t *testing.T, cli *selfHostCLI, bin, src string, env ...string) (string, int) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.s")
	cmd := runX86_64Bin(cli.runner, bin, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, cli.stdlib)
	cmd.Env = append(os.Environ(), env...)
	msg, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("self-host CLI: %v\n%s", err, msg)
		}
		code = ee.ExitCode()
	}
	return string(msg), code
}

func memoCounts(t *testing.T, out string) (int, int) {
	t.Helper()
	m := memoLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no memo line in the compiler's output:\n%s", out)
	}
	hits, _ := strconv.Atoi(m[1])
	misses, _ := strconv.Atoi(m[2])
	return hits, misses
}

func TestSelfHostRcCertifyMemo(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	memo := "FERN_RC_CERTIFY_MEMO=" + filepath.Join(dir, "memo")
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("first compile: exit %d\n%s", code, out)
	}
	hits, misses := memoCounts(t, out)
	if hits != 0 || misses == 0 {
		t.Fatalf("a fresh memo: hits=%d misses=%d, want no hits and some misses", hits, misses)
	}
	out, code = compileCapturing(t, cli, src, "FERN_RC_CERTIFY_MEMO=0", "FERN_DEBUG_RC_CERTIFY_MEMO="+filepath.Join(dir, "memo"), "FERN_IR_VERIFY=0", "FERN_DEBUG_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("second compile: exit %d\n%s", code, out)
	}
	hits2, misses2 := memoCounts(t, out)
	if misses2 != 0 || hits2 != misses {
		t.Fatalf("a warm memo: hits=%d misses=%d, want %d hits and no misses", hits2, misses2, misses)
	}

	broken := filepath.Join(dir, "broken.fern")
	if err := os.WriteFile(broken, []byte(uafSelfHostIncSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code = compileCapturing(t, cli, broken, memo, "FERN_IR_VERIFY=")
	if code != 5 || !strings.Contains(out, "FERN_RC_CERTIFY: main emits unbalanced reference counting") {
		t.Fatalf("planted imbalance: exit %d, want 5 naming main\n%s", code, out)
	}
	out, code = compileCapturing(t, cli, broken, memo, "FERN_IR_VERIFY=")
	if code != 5 {
		t.Fatalf("planted imbalance after a refusal: exit %d, want 5 again (a refused function is not memoised)\n%s", code, out)
	}

	out, code = compileCapturing(t, cli, src, "FERN_RC_CERTIFY_MEMO=0", "FERN_IR_VERIFY=1")
	if code != 0 || memoLine.MatchString(out) {
		t.Fatalf("memo off: exit %d, output %q, want a clean compile with no memo line", code, out)
	}
	out, code = compileCapturing(t, cli, broken, memo, "FERN_IR_VERIFY=", "FERN_RC_CERTIFY=0")
	if code != 0 {
		t.Fatalf("FERN_RC_CERTIFY=0: exit %d, want 0\n%s", code, out)
	}
}

// A memo one compiler build wrote gives another build no hits: the key names
// the bytes of the compiler that certified each function.
func TestSelfHostRcCertifyMemoKeysTheBuild(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	memo := "FERN_RC_CERTIFY_MEMO=" + filepath.Join(dir, "memo")
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1"); code != 0 {
		t.Fatalf("warming compile: exit %d\n%s", code, out)
	}
	raw, err := os.ReadFile(cli.bin)
	if err != nil {
		t.Fatal(err)
	}
	same := filepath.Join(dir, "same-fern")
	if err := os.WriteFile(same, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturingWith(t, cli, same, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("a copy of the build: exit %d\n%s", code, out)
	}
	if hits, misses := memoCounts(t, out); hits == 0 || misses != 0 {
		t.Fatalf("a copy of the build: hits=%d misses=%d, want hits and no misses", hits, misses)
	}
	// A byte past the end changes the build's digest and not what it runs.
	other := filepath.Join(dir, "other-fern")
	if err := os.WriteFile(other, append(raw, 0), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code = compileCapturingWith(t, cli, other, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("other build: exit %d\n%s", code, out)
	}
	if hits, misses := memoCounts(t, out); hits != 0 || misses == 0 {
		t.Fatalf("another build's memo: hits=%d misses=%d, want no hits", hits, misses)
	}
	out, code = compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("first build again: exit %d\n%s", code, out)
	}
	if hits, misses := memoCounts(t, out); hits == 0 || misses != 0 {
		t.Fatalf("its own memo: hits=%d misses=%d, want hits and no misses", hits, misses)
	}
}

// A function that resumes from a task frame is certified as its body before
// the frame, like any other function, so a warm compile misses nothing.
func TestSelfHostRcCertifyMemoKnowsTaskFrames(t *testing.T) {
	cli := buildSelfHostCLI(t)
	memo := "FERN_RC_CERTIFY_MEMO=" + filepath.Join(t.TempDir(), "memo")
	src := langSrcAbs(t, filepath.Join("conformance", "cases", "worker_runs_on_the_simulation", "main.fern"))
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("first compile: exit %d\n%s", code, out)
	}
	_, misses := memoCounts(t, out)
	out, code = compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("second compile: exit %d\n%s", code, out)
	}
	hits2, misses2 := memoCounts(t, out)
	if misses2 != 0 || hits2 != misses {
		t.Fatalf("a warm memo: hits=%d misses=%d of %d; want every function a hit", hits2, misses2, misses)
	}
}

// A compile appends its entries to the ones on disk, which another compile
// may have written.
func TestSelfHostRcCertifyMemoKeepsOtherEntries(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	memoDir := filepath.Join(dir, "memo")
	memo := "FERN_RC_CERTIFY_MEMO=" + memoDir
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1"); code != 0 {
		t.Fatalf("first compile: exit %d\n%s", code, out)
	}
	files, err := filepath.Glob(filepath.Join(memoDir, "certified", "*-x86-64.txt"))
	if err != nil || len(files) != 1 {
		t.Fatalf("memo files: %v %v", files, err)
	}
	const foreign = "1_2_3_4"
	if err := os.WriteFile(files[0], []byte(foreign+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("second compile: exit %d\n%s", code, out)
	}
	if hits, misses := memoCounts(t, out); hits != 0 || misses == 0 {
		t.Fatalf("a memo of one foreign entry: hits=%d misses=%d, want no hits", hits, misses)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if lines[0] != foreign || len(lines) < 2 {
		t.Fatalf("memo after the compile: want the foreign entry and the new ones, got %q", lines)
	}
	for _, l := range lines {
		if len(strings.Split(l, "_")) != 4 {
			t.Fatalf("memo entry %q: want two 64-bit digests, four words", l)
		}
	}
	left, _ := filepath.Glob(filepath.Join(memoDir, "certified", "*.tmp-*"))
	if len(left) != 0 {
		t.Fatalf("temporary memo files left behind: %v", left)
	}
}

// A memo that passed its limit is cut to the newest entries, through a file
// that is renamed over it.
func TestSelfHostRcCertifyMemoCutsAFullFile(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	memoDir := filepath.Join(dir, "memo")
	memo := "FERN_RC_CERTIFY_MEMO=" + memoDir
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1"); code != 0 {
		t.Fatalf("first compile: exit %d\n%s", code, out)
	}
	files, err := filepath.Glob(filepath.Join(memoDir, "certified", "*-x86-64.txt"))
	if err != nil || len(files) != 1 {
		t.Fatalf("memo files: %v %v", files, err)
	}
	const keep, slack = 200000, 25000
	var full strings.Builder
	for i := range keep + slack {
		fmt.Fprintf(&full, "%d_2_3_4\n", i)
	}
	if err := os.WriteFile(files[0], []byte(full.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("compile with a full memo: exit %d\n%s", code, out)
	}
	_, misses := memoCounts(t, out)
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != keep+misses {
		t.Fatalf("memo after the cut: %d lines, want the newest %d and the %d new ones", len(lines), keep, misses)
	}
	if want := fmt.Sprintf("%d_2_3_4", slack); lines[0] != want {
		t.Fatalf("memo after the cut starts at %q, want %q", lines[0], want)
	}
	left, _ := filepath.Glob(filepath.Join(memoDir, "certified", "*.tmp-*"))
	if len(left) != 0 {
		t.Fatalf("temporary memo files left behind: %v", left)
	}
	out, code = compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("compile after the cut: exit %d\n%s", code, out)
	}
	if hits, again := memoCounts(t, out); again != 0 || hits != misses {
		t.Fatalf("after the cut: hits=%d misses=%d, want %d hits", hits, again, misses)
	}
}

// A last line with no newline is a torn write. It is not an entry, and the
// next entry starts on a line of its own.
func TestSelfHostRcCertifyMemoIgnoresATornLine(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	memoDir := filepath.Join(dir, "memo")
	memo := "FERN_RC_CERTIFY_MEMO=" + memoDir
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1"); code != 0 {
		t.Fatalf("first compile: exit %d\n%s", code, out)
	}
	files, err := filepath.Glob(filepath.Join(memoDir, "certified", "*-x86-64.txt"))
	if err != nil || len(files) != 1 {
		t.Fatalf("memo files: %v %v", files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0], []byte(strings.TrimSuffix(string(raw), "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("compile with a torn line: exit %d\n%s", code, out)
	}
	if _, misses := memoCounts(t, out); misses != 1 {
		t.Fatalf("a memo with a torn last line: misses=%d, want 1", misses)
	}
	out, code = compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("compile after the torn line: exit %d\n%s", code, out)
	}
	if _, misses := memoCounts(t, out); misses != 0 {
		t.Fatalf("after the torn line: misses=%d, want 0", misses)
	}
}
