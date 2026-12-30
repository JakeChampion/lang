package e2ecompiler

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The target here feeds hostile bytes to the JBIG2 decoder of the standard
// library through tests/fuzz/stdparse.fern. A PDF file from a stranger can
// hold a JBIG2 image, and the sizes in its segments can ask for more work
// than the file has bytes. The first byte of an input is the count of the
// bytes of the shared segments, which come before the segments of the page.

// jbig2Vector is one case of tests/stdlib/jbig2_vectors.fern: the data, and
// the width, the height and the CRC-32 of the rows of its page.
type jbig2Vector struct {
	data []byte
	want string
}

func jbig2Vectors(tb testing.TB) []jbig2Vector {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "jbig2_vectors.fern"))
	if err != nil {
		tb.Fatal(err)
	}
	var out []jbig2Vector
	for _, m := range regexp.MustCompile(`data: "([A-Za-z0-9+/=]+)", want: "(\d+)x(\d+) (\d+)"`).FindAllSubmatch(src, -1) {
		data, err := base64.StdEncoding.DecodeString(string(m[1]))
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, jbig2Vector{data: data, want: fmt.Sprintf("%s %s crc %s", m[2], m[3], m[4])})
	}
	if len(out) == 0 {
		tb.Fatal("jbig2_vectors.fern has no cases")
	}
	return out
}

// jbig2Input returns the input of the driver for the segments of a page and
// the shared segments.
func jbig2Input(shared, page []byte) []byte {
	return append(append([]byte{byte(len(shared))}, shared...), page...)
}

func jbig2Seeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, {0}, {3, 1}}
	vectors := jbig2Vectors(tb)
	for _, v := range vectors {
		if len(v.data) <= fuzzInputLimit/8 {
			seeds = append(seeds, jbig2Input(nil, v.data))
		}
	}
	// The page information segment of the first case is 30 bytes.
	first := vectors[0].data
	seeds = append(seeds, jbig2Input(first[:30], first[30:]))
	seeds = append(seeds, damaged(jbig2Input(nil, first))...)
	// The first case with a symbol dictionary after its page information
	// gives a seed with the dictionary in the shared segments.
	for _, v := range vectors {
		d := v.data
		if len(d) < 41 || d[34] != 0 {
			continue
		}
		end := 41 + int(binary.BigEndian.Uint32(d[37:41]))
		if end >= len(d) || end-30 > 255 {
			continue
		}
		page := append(append([]byte{}, d[:30]...), d[end:]...)
		seeds = append(seeds, jbig2Input(d[30:end], page))
		return append(seeds, damaged(jbig2Input(nil, d))...)
	}
	tb.Fatal("jbig2_vectors.fern has no case with a symbol dictionary")
	return nil
}

// jbig2Holds checks the page of a summary: its rows have one bit for each
// pixel, in a whole count of bytes for each row.
func jbig2Holds(r readerRun) string {
	fields := strings.Fields(r.summary)
	if len(fields) != 7 || fields[1] != "ok" {
		return ""
	}
	width, _ := strconv.Atoi(fields[2])
	height, _ := strconv.Atoi(fields[3])
	if size, _ := strconv.Atoi(fields[4]); size != (width+7)/8*height {
		return fmt.Sprintf("the page of %d by %d pixels has %d bytes\ninput: %x", width, height, size, r.input)
	}
	return ""
}

// FuzzSelfHostStdJBIG2 feeds hostile bytes to the JBIG2 decoder under a
// limit of 1048576 pixels.
func FuzzSelfHostStdJBIG2(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdJBIG2Seeds runs each seed in a plain test run. A seed must
// give a summary with exit 0, and each case of the vectors must give its
// page.
func TestSelfHostStdJBIG2Seeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range jbig2Seeds(t) {
		summary := runStdReader(t, bin, "jbig2", in)
		if !strings.HasPrefix(summary, "jbig2 ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
		if fault := jbig2Holds(readerRun{reader: "jbig2", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for i, v := range jbig2Vectors(t) {
		got := runStdReader(t, bin, "jbig2", jbig2Input(nil, v.data))
		fields := strings.Fields(got)
		if len(fields) != 7 || fields[2]+" "+fields[3]+" crc "+fields[6] != v.want {
			t.Errorf("case %d: the summary is %q, want the page %q", i, got, v.want)
		}
	}
}
