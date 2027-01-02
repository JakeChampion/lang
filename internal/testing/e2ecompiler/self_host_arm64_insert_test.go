package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A field that goes in zero bits of a word is one insert, and a field that
// goes in unknown bits is not. Each result is the same as in Go.
func TestSelfHostArm64BitfieldInserts(t *testing.T) {
	type form struct {
		text    string
		inserts int
		eval    func(a, b uint64) uint64
	}
	var forms []form
	for _, width := range []uint{1, 5, 8, 31} {
		for _, to := range []uint{5, 8, 32} {
			mask := uint64(1)<<width - 1
			low := uint64(1)<<to - 1
			// The word has zeros from bit `to`, or below it, or only from bit `to + 1`.
			forms = append(forms,
				form{fmt.Sprintf("(a & %du64) | (b & %du64) << %du64", low, mask, to), 1,
					func(a, b uint64) uint64 { return a&low | (b&mask)<<to }},
				form{fmt.Sprintf("(a & %du64) ^ (b & %du64) << %du64", low, mask, to), 1,
					func(a, b uint64) uint64 { return a&low ^ (b&mask)<<to }},
				form{fmt.Sprintf("a << %du64 | (b >> 7u64 & %du64)", width, mask), 1,
					func(a, b uint64) uint64 { return a<<width | b>>7&mask }},
				form{fmt.Sprintf("(a & %du64) | (b & %du64) << %du64", low<<1|1, mask, to), 0,
					func(a, b uint64) uint64 { return a&(low<<1|1) | (b&mask)<<to }},
				form{fmt.Sprintf("(a & %du64) ^ (b & %du64) << %du64", low<<1|1, mask, to), 0,
					func(a, b uint64) uint64 { return a&(low<<1|1) ^ (b&mask)<<to }},
			)
		}
	}
	forms = append(forms,
		form{"(a & 31u64) | (b & 31u64) << 5u64 | (a >> 9u64 & 31u64) << 16u64 | 184549376u64", -1,
			func(a, b uint64) uint64 { return a&31 | (b&31)<<5 | (a>>9&31)<<16 | 184549376 }},
		form{"{ let w = b & 255u64; let f = (a & 15u64) << 8u64; (w | f) + w }", -1,
			func(a, b uint64) uint64 { w := b & 255; return (w | (a&15)<<8) + w }},
	)
	values := []uint64{0, 1, 31, 255, 256, 1<<32 - 1, 1 << 32, 0x123456789abcdef, 1 << 63, 1<<64 - 1}
	var src, calls strings.Builder
	for i, f := range forms {
		fmt.Fprintf(&src, "@noinline function i_%d(a: u64, b: u64): u64 { %s }\n", i, f.text)
		fmt.Fprintf(&calls, "      h = h * 31 + i_%d(a, b);\n", i)
	}
	want := uint64(0)
	for _, a := range values {
		for _, b := range values {
			for _, f := range forms {
				want = want*31 + f.eval(a, b)
			}
		}
	}
	list := strings.Trim(strings.ReplaceAll(fmt.Sprint(values), " ", ", "), "[]")
	fmt.Fprintf(&src, "function main(): i32 {\n  let h: u64 = 0;\n  let values: u64[] = [%s];\n  for a in values {\n    for b in values {\n%s    }\n  }\n  if h == %d { 0 } else { 1 }\n}\n", list, calls.String(), want)

	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, path, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	insert := regexp.MustCompile(`(?m)^\s+(bfi|bfxil) `)
	for i, f := range forms {
		body := tailCallBody(t, string(raw), fmt.Sprintf("i_%d", i))
		if got := len(insert.FindAllString(body, -1)); f.inserts >= 0 && got != f.inserts {
			t.Errorf("%s has %d inserts, want %d:\n%s", f.text, got, f.inserts, body)
		}
	}
	if stderr, code := cli.exitOfFile(t, path, "arm64-linux", nil); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
