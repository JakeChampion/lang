package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The arguments are the length of the array, the index, and r or w.
const laneLoadBoundsProg = `import "std/simd";

@noinline function read(bytes: u8[], at: i32): i32 {
  return __u8x16_lane(simd.load_u8x16(bytes, at), 0) as i32;
}

@noinline function stamp(own bytes: u8[], at: i32): u8[] {
  return simd.with_u8x16(bytes, at, simd.splat_u8x16(9 as u8));
}

function number(text: string): i32 {
  let n = 0i64;
  let from = if (text.len() > 0 && text[0] == b'-') { 1 } else { 0 };
  for k in from..text.len() {
    n = n * 10i64 + (text[k] - b'0') as i64;
  }
  return (if (from == 1) { 0i64 - n } else { n }) as i32;
}

function main(): i32 {
  let argv = args();
  let n = number(argv[1]);
  let at = number(argv[2]);
  let bytes = __alloc_u8(n);
  for k in 0..n {
    bytes = bytes.with(k, (k + 1) as u8);
  }
  if (argv[3] == "w") {
    bytes = stamp(bytes, at);
    return bytes[at] as i32 + bytes[at + 15] as i32;
  }
  return read(bytes, at);
}
`

// The check of a lane load and of a lane store reads the length one time.
// One subtract finds an index above the length, a negative index included,
// and one compare finds an index with less than 16 bytes after it.
func TestSelfHostByteLaneBoundsCheck(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneLoadBoundsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	shapes := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`movq \(%\w+\), %rdx\n\s+subq %\w+, %rdx\n\s+jb \S+\n\s+cmpq \$16, %rdx\n\s+jb \S+\n\s+movupd`),
		"arm64-linux":  regexp.MustCompile(`ldr x6, \[x\d+\]\n\s+subs x16, x6, x\d+\n\s+b\.hs 1f\n\s+b \S+\n1:\n\s+cmp x16, #16\n\s+b\.hs 1f\n`),
	}
	for target, shape := range shapes {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"read", "stamp"} {
			if body := tailCallBody(t, string(asm), name); len(shape.FindAllString(body, -1)) != 1 {
				t.Errorf("%s: %s does not have the one check:\n%s", target, name, body)
			}
		}
		for _, tc := range []struct {
			length, index int
			mode          string
			want          int
		}{
			{32, 0, "r", 1}, {32, 16, "r", 17}, {16, 0, "r", 1}, {32, 16, "w", 18}, {16, 0, "w", 18},
			{32, 17, "r", 134}, {32, 32, "r", 134}, {32, -1, "r", 134}, {32, -16, "r", 134}, {32, -2147483648, "r", 134},
			{15, 0, "r", 134}, {0, 0, "r", 134}, {32, 17, "w", 134}, {32, -1, "w", 134}, {8, 0, "w", 134},
		} {
			args := []string{fmt.Sprint(tc.length), fmt.Sprint(tc.index), tc.mode}
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, args); code != tc.want {
				t.Errorf("%s: %v: exit %d, want %d\n%s", target, args, code, tc.want, stderr)
			}
		}
	}
}
