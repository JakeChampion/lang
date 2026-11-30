package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A caller reads a part of a result area only when it uses the part
// (docs/RESULT-AREA.md). `ends` uses parts 0 and 7 of 8, and it must release
// the string in part 5. On the register backends each read has the register of
// the area as its base.
func TestSelfHostResultAreaUnreadParts(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(resultAreaUnreadMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 10 {
				t.Errorf("exit %d, want 10\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
	for _, c := range []struct {
		target, label string
		read          *regexp.Regexp
	}{
		{"x86-64-linux", "__fn_ends.r:\n", regexp.MustCompile(`(?m)^    movq \d+\((%r[a-d]x|%r[sd]i|%r\d+)\), `)},
		{"arm64-linux", "__fn_ends.r:\n", regexp.MustCompile(`(?m)^    ldr x\d+, \[(x1?\d|x2[0-8]), #\d+\]`)},
		{"wasm32-wasi", "(func $ends ", regexp.MustCompile(`(?m)^    local\.get (\d+)\n    i64\.load offset=\d+$`)},
	} {
		t.Run(c.target+"/reads", func(t *testing.T) {
			text, err := os.ReadFile(cli.emit(t, src, c.target))
			if err != nil {
				t.Fatal(err)
			}
			_, body, found := strings.Cut(string(text), c.label)
			if !found {
				t.Fatalf("no %q in the output", c.label)
			}
			body, _, _ = strings.Cut(body, "\n  )\n")
			body, _, _ = strings.Cut(body, ".cfi_endproc")
			reads := c.read.FindAllStringSubmatch(body, -1)
			if len(reads) != 3 {
				t.Fatalf("%d reads of a part, want the 3 of parts 0, 5 and 7:\n%s", len(reads), body)
			}
			for _, r := range reads {
				if r[1] != reads[0][1] {
					t.Errorf("a read has the base %s and a different read has %s, want the one address of the area:\n%s", r[1], reads[0][1], body)
				}
			}
		})
	}
}

const resultAreaUnreadMain = `struct Mix { a: i32, b: boolean, c: u8, d: f64, e: i64, s: string, f: u16, g: i32 }

@noinline function mix(i: i32, s: string): Mix {
  return Mix { a: i, b: i > 2, c: 7 as u8, d: 1.5, e: 9i64, s: s + "!", f: 3 as u16, g: i + 4 };
}

@noinline function ends(i: i32): i32 {
  let r = mix(i, "ab");
  return r.a + r.g;
}

function main(): i32 {
  return ends(3);
}
`
