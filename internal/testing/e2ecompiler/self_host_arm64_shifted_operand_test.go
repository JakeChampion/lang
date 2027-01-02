package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type shiftedInt interface {
	int32 | uint32 | int64 | uint64
}

// shiftedForms are the operations that can shift an operand. The last two have
// the shift on the left, and `a * 5` is between the shift and its reader.
var shiftedForms = []string{
	"a + (b %s)", "a - (b %s)", "a & (b %s)", "a | (b %s)", "a ^ (b %s)", "(b %s) - a",
	"{ let s = b %s; let t = a * 5%s; s + t }", "{ let s = b %s; let t = a * 5%s; t ^ s }",
}

func shiftedValue[T shiftedInt](form int, a, s T) T {
	switch form {
	case 0:
		return a + s
	case 1:
		return a - s
	case 2:
		return a & s
	case 3:
		return a | s
	case 4:
		return a ^ s
	case 5:
		return s - a
	case 6:
		return s + a*5
	}
	return a*5 ^ s
}

// shiftedProgram adds a function for each form, direction and count of a type,
// with the calls of them, and gives the hash of their results in Go.
func shiftedProgram[T shiftedInt](name string, counts []uint, values []int64, src *strings.Builder) uint64 {
	suffix := name
	if name == "i32" {
		suffix = ""
	}
	var calls strings.Builder
	type fn struct {
		form  int
		left  bool
		count uint
	}
	var fns []fn
	for form, text := range shiftedForms {
		for _, left := range []bool{true, false} {
			for _, k := range counts {
				shift := fmt.Sprintf("%s %d%s", map[bool]string{true: "<<", false: ">>"}[left], k, suffix)
				body := fmt.Sprintf(text, shift)
				if form > 5 {
					body = fmt.Sprintf(text, shift, suffix)
				}
				fmt.Fprintf(src, "@noinline function %s_%d(a: %s, b: %s): %s { %s }\n", name, len(fns), name, name, name, body)
				fmt.Fprintf(&calls, "      h = h * 31 + %s_%d(a as %s, b as %s) as i64 as u64;\n", name, len(fns), name, name)
				fns = append(fns, fn{form, left, k})
			}
		}
	}
	h := uint64(0)
	for _, a := range values {
		for _, b := range values {
			for _, f := range fns {
				s := T(b) >> f.count
				if f.left {
					s = T(b) << f.count
				}
				h = h*31 + uint64(int64(shiftedValue(f.form, T(a), s)))
			}
		}
	}
	fmt.Fprintf(src, "function all_%s(values: i64[]): u64 {\n  let h: u64 = 0;\n  for a in values {\n    for b in values {\n%s    }\n  }\n  h\n}\n", name, calls.String())
	return h
}

// Each operation on a shifted operand gives the same result as Go.
func TestSelfHostArm64ShiftedOperands(t *testing.T) {
	values := []int64{0, 1, 5, 255, 1 << 31, 1<<31 - 1, -1, -5, 0x123456789abcdef, -1 << 63}
	var src strings.Builder
	sums := map[string]uint64{
		"i32": shiftedProgram[int32]("i32", []uint{1, 7, 31}, values, &src),
		"u32": shiftedProgram[uint32]("u32", []uint{1, 7, 31}, values, &src),
		"i64": shiftedProgram[int64]("i64", []uint{1, 33, 63}, values, &src),
		"u64": shiftedProgram[uint64]("u64", []uint{1, 33, 63}, values, &src),
	}
	list := strings.Trim(strings.ReplaceAll(fmt.Sprint(values), " ", ", "), "[]")
	fmt.Fprintf(&src, "function main(): i32 {\n  let values: i64[] = [%s];\n", list)
	for i, name := range []string{"i32", "u32", "i64", "u64"} {
		fmt.Fprintf(&src, "  if all_%s(values) != %d { return %d; }\n", name, sums[name], i+1)
	}
	src.WriteString("  0\n}\n")

	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, path, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	shifted := regexp.MustCompile(`(?m)^\s+(add|sub|and|orr|eor) .*, (lsl|lsr|asr) #\d+$`)
	shift := regexp.MustCompile(`(?m)^\s+(lsl|lsr|asr) [xw]\d+, [xw]\d+, #\d+$`)
	// Only `a * 5` has a second shifted operand, and only `(b << k) - a` keeps its shift.
	for _, name := range []string{"u32", "i64", "u64"} {
		for n := range 48 {
			body := tailCallBody(t, string(raw), fmt.Sprintf("%s_%d", name, n))
			want, left := 1, 0
			if n/6 == 5 {
				want, left = 0, 1
			} else if n/6 > 5 {
				want = 2
			}
			// A left shift of a u32 is one ubfiz, which also clears the high half.
			if form := n / 6; name == "u32" && n%6 < 3 && (form >= 2 && form <= 4 || form == 7) {
				want--
			}
			if got, kept := len(shifted.FindAllString(body, -1)), len(shift.FindAllString(body, -1)); got != want || kept != left {
				t.Errorf("%s_%d has %d shifted operands and %d shifts, want %d and %d:\n%s", name, n, got, kept, want, left, body)
			}
		}
	}
	if stderr, code := cli.exitOfFile(t, path, "arm64-linux", nil); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
