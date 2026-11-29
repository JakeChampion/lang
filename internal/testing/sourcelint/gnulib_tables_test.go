package sourcelint

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestGnulibTablesHoldTheirRanges reads coreutils/lib/gnulib_tables.fern,
// which scripts/gen-gnulib-tables.c writes from a gnulib tree. No lane has
// that tree, so the test checks the form that the lookup of
// coreutils/lib/locale.fern needs, and some code points whose width and
// class GNU coreutils shows on Darwin.
func TestGnulibTablesHoldTheirRanges(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(mustRepoRoot(t), "coreutils", "lib", "gnulib_tables.fern"))
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)pub function (\w+)\(\): i32\[\] \{\s*return \[(.*?)\];`)
	ranges := map[string][]int{}
	for _, m := range list.FindAllStringSubmatch(string(src), -1) {
		for _, f := range strings.FieldsFunc(m[2], func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
			n, err := strconv.Atoi(f)
			if err != nil {
				t.Fatalf("%s: %q is not a code point", m[1], f)
			}
			ranges[m[1]] = append(ranges[m[1]], n)
		}
	}
	for _, name := range []string{"control_ranges", "zero_ranges", "wide_ranges", "blank_ranges"} {
		r := ranges[name]
		if len(r) == 0 || len(r)%2 != 0 {
			t.Fatalf("%s has %d values, want pairs", name, len(r))
		}
		for i := 0; i < len(r); i += 2 {
			if r[i] > r[i+1] || (i > 0 && r[i] <= r[i-1]+1) {
				t.Errorf("%s: the range %d..%d is not after the range before it, with a gap", name, r[i], r[i+1])
			}
		}
	}
	in := func(name string, cp int) bool {
		r := ranges[name]
		for i := 0; i < len(r); i += 2 {
			if cp >= r[i] && cp <= r[i+1] {
				return true
			}
		}
		return false
	}
	for _, tc := range []struct {
		cp   int
		list string
	}{
		{0x0000, "zero_ranges"},
		{0x0001, "control_ranges"},
		{0x007f, "control_ranges"},
		{0x0041, ""},
		{0x00e9, ""},
		{0x0301, "zero_ranges"},
		{0x200b, "zero_ranges"},
		{0x732b, "wide_ranges"},
		{0x3000, "wide_ranges"},
		{0x1680, ""},
	} {
		for _, name := range []string{"control_ranges", "zero_ranges", "wide_ranges"} {
			if in(name, tc.cp) != (name == tc.list) {
				t.Errorf("U+%04X: in %s is %v, and its list is %q", tc.cp, name, in(name, tc.cp), tc.list)
			}
		}
	}
	for cp, want := range map[int]bool{0x09: true, 0x20: true, 0x1680: true, 0x3000: true, 0x0a: false, 0xa0: false, 0x41: false} {
		if in("blank_ranges", cp) != want {
			t.Errorf("U+%04X: blank is %v, want %v", cp, !want, want)
		}
	}
}
