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

// The target here feeds hostile bytes to the JPEG 2000 decoder of the
// standard library through tests/fuzz/stdparse.fern. A PDF file from a
// stranger can hold a JPEG 2000 image, and the sizes in its headers can ask
// for more work than the file has bytes. The first byte of an input is the
// count of the levels of the transform that the decoder does not keep.

const (
	jpeg2000Limit  = 1 << 20
	jpeg2000Budget = 256*jpeg2000Limit + 1<<20
)

// jpeg2000Vector is one case of tests/stdlib/jpeg2000_vectors.fern: the
// name, the data, the count of the levels that the decoder does not keep, and the size
// and the count of the planes of the image. A case with the 5/3 transform
// also has the CRC-32 of the samples.
type jpeg2000Vector struct {
	name   string
	data   []byte
	reduce byte
	want   string
}

func jpeg2000Vectors(tb testing.TB) []jpeg2000Vector {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "jpeg2000_vectors.fern"))
	if err != nil {
		tb.Fatal(err)
	}
	var out []jpeg2000Vector
	image := regexp.MustCompile(`^(\d+)x(\d+) (\d+)(?: (\d+))?$`)
	for _, m := range regexp.MustCompile(`name: "([^"]+)", data: "([A-Za-z0-9+/=]+)", reduce: (\d), bits: \d+, signed: \w+, want: "([^"]+)"`).FindAllSubmatch(src, -1) {
		data, err := base64.StdEncoding.DecodeString(string(m[2]))
		if err != nil {
			tb.Fatal(err)
		}
		v := jpeg2000Vector{name: string(m[1]), data: data, reduce: m[3][0] - '0'}
		// A case of a file has more fields, and the test of the module
		// checks them.
		if size := image.FindSubmatch(m[4]); size != nil {
			v.want = fmt.Sprintf("%s %s %s %s", size[1], size[2], size[3], size[4])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		tb.Fatal("jpeg2000_vectors.fern has no cases")
	}
	return out
}

// jpeg2000Input returns the input of the driver for an image and a count of
// levels.
func jpeg2000Input(reduce byte, data []byte) []byte {
	return append([]byte{reduce}, data...)
}

func jpeg2000Seeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, {0}, {3, 0xff, 0x4f}}
	vectors := jpeg2000Vectors(tb)
	for _, v := range vectors {
		if len(v.data) <= fuzzInputLimit/8 {
			seeds = append(seeds, jpeg2000Input(v.reduce, v.data))
		}
	}
	first := vectors[0]
	last := vectors[len(vectors)-1]
	seeds = append(seeds, jpeg2000Input(1, first.data), jpeg2000Input(7, last.data))
	seeds = append(seeds, damaged(jpeg2000Input(0, first.data))...)
	return append(seeds, damaged(jpeg2000Input(0, last.data))...)
}

// jpeg2000Holds checks the image of a summary. The image and its samples
// stay under the limit of the pixels, and the work stays in the budget of
// that limit. The pixels have the count of bytes that the size gives, and
// the opacity is empty or has one byte for each pixel.
func jpeg2000Holds(r readerRun) string {
	fields := strings.Fields(r.summary)
	if len(fields) != 12 || fields[1] != "ok" {
		return ""
	}
	n := make([]int, 10)
	for i := range n {
		n[i], _ = strconv.Atoi(fields[i+2])
	}
	width, height, planes, work, channels, pixels, alpha, samples := n[0], n[1], n[2], n[3], n[4], n[5], n[6], n[7]
	area := width * height
	fault := ""
	switch {
	case width < 1 || height < 1 || planes < 1 || area > jpeg2000Limit || samples > 2*jpeg2000Limit:
		fault = "the image is outside the limit"
	case work < 0 || work > jpeg2000Budget:
		fault = "the work is outside the budget"
	case pixels != area*channels || channels < 1 || channels > 4:
		fault = "the pixels do not have the bytes of the size"
	case alpha != 0 && alpha != area:
		fault = "the opacity does not have one byte for each pixel"
	}
	if fault == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s\ninput: %x", fault, r.summary, r.input)
}

// FuzzSelfHostStdJPEG2000 feeds hostile bytes to the JPEG 2000 decoder under
// a limit of 1048576 pixels.
func FuzzSelfHostStdJPEG2000(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdJPEG2000Seeds runs each seed in a plain test run. A seed
// must give a summary with exit 0, and each case of the vectors must give an
// image of its size. A case with the 5/3 transform must give its samples.
func TestSelfHostStdJPEG2000Seeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range jpeg2000Seeds(t) {
		summary := runStdReader(t, bin, "jpeg2000", in)
		if !strings.HasPrefix(summary, "jpeg2000 ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
		if fault := jpeg2000Holds(readerRun{reader: "jpeg2000", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for i, v := range jpeg2000Vectors(t) {
		if v.want == "" {
			continue
		}
		fields := strings.Fields(runStdReader(t, bin, "jpeg2000", jpeg2000Input(v.reduce, v.data)))
		if len(fields) != 12 || fields[1] != "ok" {
			t.Errorf("case %d: the summary is %q", i, strings.Join(fields, " "))
			continue
		}
		got := strings.Join(fields[2:5], " ") + " "
		if !strings.HasSuffix(v.want, " ") {
			got += fields[11]
		}
		if got != v.want {
			t.Errorf("case %d: the image is %q, want %q", i, got, v.want)
		}
	}
}
