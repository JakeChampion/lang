package e2ecompiler

import (
	"bytes"
	"encoding/binary"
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
	if code != 70 || !strings.Contains(out, "FERN_RC_CERTIFY: main emits unbalanced reference counting") {
		t.Fatalf("planted imbalance: exit %d, want 70 naming main\n%s", code, out)
	}
	out, code = compileCapturing(t, cli, broken, memo, "FERN_IR_VERIFY=")
	if code != 70 {
		t.Fatalf("planted imbalance after a refusal: exit %d, want 70 again (a refused function is not memoised)\n%s", code, out)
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

const (
	memoBuckets = 65536
	memoBucket  = 64
	memoEntry   = 16
)

// warmMemo compiles a program with a fresh memo and gives the path of the
// table, the arguments of the next compile and the count of the entries.
func warmMemo(t *testing.T, cli *selfHostCLI) (table, src, memo string, entries int) {
	t.Helper()
	dir := t.TempDir()
	memoDir := filepath.Join(dir, "memo")
	memo = "FERN_RC_CERTIFY_MEMO=" + memoDir
	src = filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, entries = compileMemo(t, cli, src, memo)
	files, err := filepath.Glob(filepath.Join(memoDir, "certified", "*-x86-64.table"))
	if err != nil || len(files) != 1 {
		t.Fatalf("memo files: %v %v", files, err)
	}
	return files[0], src, memo, entries
}

func compileMemo(t *testing.T, cli *selfHostCLI, src, memo string) (hits, misses int) {
	t.Helper()
	out, code := compileCapturing(t, cli, src, memo, "FERN_IR_VERIFY=1")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	return memoCounts(t, out)
}

// foreignTable has n entries in each bucket that no function has as its key.
func foreignTable(n int) []byte {
	raw := make([]byte, memoBuckets*memoBucket)
	for b := range memoBuckets {
		for e := range n {
			at := b*memoBucket + e*memoEntry
			binary.LittleEndian.PutUint32(raw[at:], uint32(b))
			binary.LittleEndian.PutUint32(raw[at+8:], uint32(e+1))
		}
	}
	return raw
}

// A compile puts its entries first in their buckets. A bucket keeps its other
// entries while it has room, and a full bucket drops its oldest.
func TestSelfHostRcCertifyMemoKeepsTheNewestOfABucket(t *testing.T) {
	cli := buildSelfHostCLI(t)
	table, src, memo, entries := warmMemo(t, cli)
	for _, held := range []int{1, memoBucket / memoEntry} {
		before := foreignTable(held)
		if err := os.WriteFile(table, before, 0o644); err != nil {
			t.Fatal(err)
		}
		if hits, misses := compileMemo(t, cli, src, memo); hits != 0 || misses != entries {
			t.Fatalf("%d foreign entries in each bucket: hits=%d misses=%d, want 0 and %d", held, hits, misses, entries)
		}
		after, err := os.ReadFile(table)
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Fatalf("the table has %d bytes, want %d", len(after), len(before))
		}
		added := 0
		for at := 0; at < len(before); at += memoBucket {
			was, is := before[at:at+memoBucket], after[at:at+memoBucket]
			n := 0
			for n < memoBucket && !bytes.HasPrefix(is[n:], was[:memoEntry]) {
				n += memoEntry
			}
			if !bytes.Equal(is[n:], was[:memoBucket-n]) {
				t.Fatalf("bucket %d: % x, want new entries and then % x", at/memoBucket, is, was)
			}
			added += n / memoEntry
		}
		if added != entries {
			t.Fatalf("%d foreign entries in each bucket: %d entries added, want %d", held, added, entries)
		}
		if hits, misses := compileMemo(t, cli, src, memo); hits != entries || misses != 0 {
			t.Fatalf("the next compile: hits=%d misses=%d, want %d and 0", hits, misses, entries)
		}
	}
}

// A table that ends inside an entry gives no entry there, and a compile
// writes the entry again.
func TestSelfHostRcCertifyMemoReadsAShortTable(t *testing.T) {
	cli := buildSelfHostCLI(t)
	table, src, memo, entries := warmMemo(t, cli)
	raw, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}
	last := (len(raw) - 1) / memoBucket * memoBucket
	if err := os.WriteFile(table, raw[:last+memoEntry/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if hits, misses := compileMemo(t, cli, src, memo); misses == 0 || hits+misses != entries {
		t.Fatalf("a short table: hits=%d misses=%d of %d, want a miss", hits, misses, entries)
	}
	if hits, misses := compileMemo(t, cli, src, memo); hits != entries || misses != 0 {
		t.Fatalf("the next compile: hits=%d misses=%d, want %d and 0", hits, misses, entries)
	}
}
