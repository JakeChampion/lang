package e2ecompiler

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const bitfieldShapes = `@noinline function extract(x: i64): i64 { return x >> 5 & 1023; }
@noinline function extract_i32(x: i32): i32 { return x >> 5 & 1023; }
@noinline function extract_u64(x: u64): u64 { return x >> 40 & 4095; }
@noinline function extract_byte(x: u32): u8 { return (x >> 8) as u8; }
@noinline function extract_signed(x: i64): i64 { return x << 40 >> 50; }
@noinline function extract_word(x: i64): i32 { return (x >> 8) as i32; }
@noinline function insert(x: i64): i64 { return (x & 255) << 8; }
@noinline function insert_u32(x: u32): u32 { return (x & 255) << 8; }
@noinline function insert_wrapped(x: u32): u32 { return x << 7; }
@noinline function insert_signed(x: i32): i32 { return x << 7; }
@noinline function clear_low(x: i64): i64 { return x >> 3 << 3; }
@noinline function shared(x: i64): i64 { let y = x >> 5; return (y & 1023) * y; }
@noinline function moved(x: i64): i64 { return (x >> 5 & 1023) << 3; }
function main(): i32 {
  let n = args().len() * 99;
  let w = n as i64;
  let t = extract(w) + extract_i32(n) as i64 + extract_u64(n as u64) as i64 + extract_byte(n as u32) as i64 + extract_signed(w);
  t += extract_word(w) as i64 + insert(w) + insert_u32(n as u32) as i64 + insert_wrapped(n as u32) as i64 + insert_signed(n) as i64;
  t += clear_low(w) + shared(w) + moved(w);
  return if t > 0 { 0 } else { 1 };
}
`

// A chain of shifts, masks and casts of adjacent bits is one instruction.
func TestSelfHostArm64BitfieldShapes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(bitfieldShapes), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	work := regexp.MustCompile(`(?m)^\s+(ubfx|sbfx|ubfiz|sbfiz|and|lsl|lsr|asr|sxtw|uxth|sxth|mov)\s.*$`)
	for fn, want := range map[string][]string{
		"extract":        {"ubfx x0, x0, #5, #10"},
		"extract_i32":    {"ubfx x0, x0, #5, #10"},
		"extract_u64":    {"ubfx x0, x0, #40, #12"},
		"extract_byte":   {"ubfx x0, x0, #8, #8"},
		"extract_signed": {"sbfx x0, x0, #10, #14"},
		"extract_word":   {"sbfx x0, x0, #8, #32"},
		"insert":         {"ubfiz x0, x0, #8, #8"},
		"insert_u32":     {"ubfiz x0, x0, #8, #8"},
		"insert_wrapped": {"ubfiz x0, x0, #7, #25"},
		"insert_signed":  {"sbfiz x0, x0, #7, #25"},
		"clear_low":      {"and x0, x0, #-8"},
		// The shift has a second reader, so it stays.
		"shared": {"asr x0, x0, #5", "and x9, x0, #1023"},
		// No one instruction takes bits 5 to 14 to bit 3.
		"moved": {"asr x0, x0, #5", "ubfiz x0, x0, #3, #10"},
	} {
		body := tailCallBody(t, string(raw), fn)
		got := work.FindAllString(body, -1)
		for i := range got {
			got[i] = strings.TrimSpace(got[i])
		}
		if strings.Join(got, "; ") != strings.Join(want, "; ") {
			t.Errorf("%s: got %q, want %q", fn, got, want)
		}
	}
}

// bitfieldStep gives one operation in Fern and its result in Go. The value of
// each type is held in an int64, as a register holds it.
func bitfieldStep(r *rand.Rand, typ string) (string, string, func(int64) int64) {
	bits := int64(64)
	if typ == "i32" || typ == "u32" {
		bits = 32
	}
	fit := func(typ string, v int64) int64 {
		switch typ {
		case "i32":
			return int64(int32(v))
		case "u32":
			return int64(uint32(v))
		case "u16":
			return int64(uint16(v))
		case "u8":
			return int64(uint8(v))
		}
		return v
	}
	switch r.Intn(5) {
	case 0:
		k := r.Int63n(bits)
		return fmt.Sprintf("(%%s << %d)", k), typ, func(v int64) int64 { return fit(typ, v<<k) }
	case 1:
		k := r.Int63n(bits)
		return fmt.Sprintf("(%%s >> %d)", k), typ, func(v int64) int64 {
			if typ == "u64" {
				return int64(uint64(v) >> k)
			}
			return v >> k
		}
	case 2:
		width := 1 + r.Int63n(bits-1)
		m := int64(1)<<width - 1
		if typ == "i32" && width == 31 || typ == "i64" && width == 63 {
			m = 255
		}
		return fmt.Sprintf("(%%s & %d)", m), typ, func(v int64) int64 { return v & m }
	case 3:
		lo := r.Int63n(20)
		m := (int64(1)<<(1+r.Int63n(10)) - 1) << lo
		return fmt.Sprintf("(%%s & %d)", m), typ, func(v int64) int64 { return v & m }
	}
	to := []string{"i32", "u32", "u8", "u16", "i64", "u64"}[r.Intn(6)]
	if to == "u8" || to == "u16" {
		return fmt.Sprintf("((%%s as %s) as %s)", to, typ), typ, func(v int64) int64 { return fit(to, v) }
	}
	return fmt.Sprintf("(%%s as %s)", to), to, func(v int64) int64 { return fit(to, v) }
}

// Chains of two to five random steps give the same results as Go.
func TestSelfHostArm64BitfieldChains(t *testing.T) {
	r := rand.New(rand.NewSource(22593))
	inputs := []int64{0, 1, -1, 255, 0x7fffffff, -0x80000000, 0x123456789abcdef0, -0x123456789abcdef0, -0x8000000000000000, 0x5555555555555555}
	var fns, calls, want strings.Builder
	for n := 0; n < 400; n++ {
		first := []string{"i64", "u64", "i32", "u32"}[n%4]
		typ, expr := first, "x"
		var steps []func(int64) int64
		for k := 0; k < 2+r.Intn(4); k++ {
			text, next, f := bitfieldStep(r, typ)
			expr, typ = fmt.Sprintf(text, expr), next
			steps = append(steps, f)
		}
		fmt.Fprintf(&fns, "@noinline function chain%d(x: %s): %s { return %s; }\n", n, first, typ, expr)
		fmt.Fprintf(&calls, "  acc = 0;\n  for x in inputs { acc = acc * 1000003 + (chain%d(x as %s) as i64); }\n  print(acc.to_string());\n", n, first)
		var acc int64
		for _, v := range inputs {
			switch first {
			case "i32":
				v = int64(int32(v))
			case "u32":
				v = int64(uint32(v))
			}
			for _, f := range steps {
				v = f(v)
			}
			acc = acc*1000003 + v
		}
		fmt.Fprintf(&want, "%d\n", acc)
	}
	var list []string
	for _, v := range inputs {
		list = append(list, fmt.Sprintf("0x%xu64 as i64", uint64(v)))
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	program := "import \"std/i64\";\n" + fns.String() + "function main(): i32 {\n  let acc: i64 = 0;\n  let inputs: i64[] = [" + strings.Join(list, ", ") + "];\n" + calls.String() + "  return 0;\n}\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	out, err := runArm64Bin(qemu, cli.arm64Binary(t, src)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, exp, text := strings.Split(string(out), "\n"), strings.Split(want.String(), "\n"), strings.Split(fns.String(), "\n")
	if len(got) != len(exp) {
		t.Fatalf("%d lines, want %d", len(got), len(exp))
	}
	for i := range exp {
		if got[i] != exp[i] {
			t.Errorf("%s: got %s, want %s", text[i], got[i], exp[i])
		}
	}
}
