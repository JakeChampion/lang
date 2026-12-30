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

// The target here feeds hostile bytes to the ICC profile reader of the
// standard library through tests/fuzz/stdparse.fern. A PDF file or a
// picture from a stranger can hold a profile, and the numbers of its
// matrix and of its curves go into the colour of each pixel.

// iccVector is one profile of tests/stdlib/icc_vectors.fern. A profile
// that the module reads has its count of channels, and a profile that the
// module does not read has 0.
type iccVector struct {
	name     string
	data     []byte
	channels int
}

func iccVectors(tb testing.TB) []iccVector {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "icc_vectors.fern"))
	if err != nil {
		tb.Fatal(err)
	}
	read, refused, found := strings.Cut(string(src), "pub function refused()")
	if !found {
		tb.Fatal("icc_vectors.fern has no refused profiles")
	}
	var out []iccVector
	row := regexp.MustCompile(`Case \{ name: "([^"]+)", profile: "([A-Za-z0-9+/=]+)", channels: (\d)`)
	for at, part := range []string{read, refused} {
		for _, m := range row.FindAllStringSubmatch(part, -1) {
			data, err := base64.StdEncoding.DecodeString(m[2])
			if err != nil {
				tb.Fatal(err)
			}
			v := iccVector{name: m[1], data: data}
			if at == 0 {
				v.channels, _ = strconv.Atoi(m[3])
			}
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		tb.Fatal("icc_vectors.fern has no cases")
	}
	return out
}

func iccSeeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, []byte("acsp"), make([]byte, 132)}
	vectors := iccVectors(tb)
	for _, v := range vectors {
		seeds = append(seeds, v.data)
	}
	seeds = append(seeds, damaged(vectors[0].data)...)
	return append(seeds, damaged(vectors[len(vectors)-1].data)...)
}

// iccHolds checks the profile of a summary. The profile has one channel
// or three, which is the count of its header. Each level of its table is
// within 1 of the level of the same colour without the table, and the
// table has three levels for each of the 96 colours.
func iccHolds(r readerRun) string {
	fields := strings.Fields(r.summary)
	if len(fields) != 9 || fields[1] != "ok" {
		return ""
	}
	n := make([]int, 5)
	for i := range n {
		n[i], _ = strconv.Atoi(fields[i+2])
	}
	channels, header, same, largest, levels := n[0], n[1], n[2], n[3], n[4]
	fault := ""
	switch {
	case channels != 1 && channels != 3:
		fault = "the profile does not have one channel or three"
	case header != channels:
		fault = "the header has a different count of channels"
	case same == 1 && channels != 3:
		fault = "a profile with one channel has the colours of sRGB"
	case largest > 1:
		fault = "a level of the table is not within 1 of the level of the colour"
	case levels != 3*96:
		fault = "the table does not give three levels for each colour"
	}
	if fault == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s\ninput: %x", fault, r.summary, r.input)
}

// FuzzSelfHostStdICC feeds hostile bytes to the profile reader of std/icc.
func FuzzSelfHostStdICC(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdICCSeeds runs each seed in a plain test run. A seed must
// give a summary with exit 0. Each profile of the vectors that the module
// reads must give its count of channels, and each other profile must give
// a refusal.
func TestSelfHostStdICCSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range iccSeeds(t) {
		summary := runStdReader(t, bin, "icc", in)
		if !strings.HasPrefix(summary, "icc ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
		if fault := iccHolds(readerRun{reader: "icc", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for _, v := range iccVectors(t) {
		summary := runStdReader(t, bin, "icc", v.data)
		want := fmt.Sprintf("icc ok %d %d ", v.channels, v.channels)
		if v.channels == 0 {
			want = "icc refused icc: the module does not read a profile of this type"
		}
		if !strings.HasPrefix(summary, want) {
			t.Errorf("%s: the summary is %q, want %q first", v.name, summary, want)
		}
	}
}
