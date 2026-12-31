package e2ecompiler

import (
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The target here feeds hostile bytes to the JPEG XL decoder of the standard
// library through tests/fuzz/stdparse.fern. The driver sets a limit of 262144
// pixels.
const jxlLimit = 1 << 18

// jxlVector is one case of tests/stdlib/jxl_vectors.fern.
type jxlVector struct {
	name, size string
	data       []byte
}

func jxlVectors(tb testing.TB) []jxlVector {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "jxl_vectors.fern"))
	if err != nil {
		tb.Fatal(err)
	}
	var out []jxlVector
	for _, m := range regexp.MustCompile(`name: "([^"]+)", data: "([A-Za-z0-9+/=]+)", width: (\d+), height: (\d+)`).FindAllSubmatch(src, -1) {
		data, err := base64.StdEncoding.DecodeString(string(m[2]))
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, jxlVector{name: string(m[1]), data: data, size: fmt.Sprintf("%s %s", m[3], m[4])})
	}
	if len(out) == 0 {
		tb.Fatal("jxl_vectors.fern has no cases")
	}
	return out
}

func jxlSeeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, {0xff}, {0xff, 0x0a}}
	for i, v := range jxlVectors(tb) {
		if len(v.data) > fuzzInputLimit/8 {
			continue
		}
		seeds = append(seeds, v.data)
		if i%12 == 0 {
			seeds = append(seeds, damaged(v.data)...)
		}
	}
	return seeds
}

// jxlHolds checks the picture of a summary. It has the size that the start of
// the file gives, it is under the limit, and it has 4 bytes for each pixel.
func jxlHolds(r readerRun) string {
	fields := strings.Fields(r.summary)
	if len(fields) != 8 || fields[1] != "ok" {
		return ""
	}
	n := make([]int, 5)
	for i := range n {
		n[i], _ = strconv.Atoi(fields[i+2])
	}
	area := n[2] * n[3]
	if n[0] == n[2] && n[1] == n[3] && area > 0 && area <= jxlLimit && n[4] == 4*area {
		return ""
	}
	return fmt.Sprintf("the size of the picture is wrong: %s\ninput: %x", r.summary, r.input)
}

// FuzzSelfHostStdJXL feeds hostile bytes to the JPEG XL decoder.
func FuzzSelfHostStdJXL(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdJXLSeeds runs each seed in a plain test run. A seed must give
// a summary with exit 0, and each case of the vectors must give a picture of
// its size.
func TestSelfHostStdJXLSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range jxlSeeds(t) {
		summary := runStdReader(t, bin, "jxl", in)
		if !strings.HasPrefix(summary, "jxl ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
		if fault := jxlHolds(readerRun{reader: "jxl", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for _, v := range jxlVectors(t) {
		if summary := runStdReader(t, bin, "jxl", v.data); !strings.HasPrefix(summary, "jxl ok "+v.size+" ") {
			t.Errorf("%s: the summary is %q, want the size %s", v.name, summary, v.size)
		}
	}
}
