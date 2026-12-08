package e2ecompiler

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// intToF32Values gives integers at an f32 midpoint, one below it and one above
// it, for each exponent that an f32 cannot hold exactly, and random values.
func intToF32Values() []uint64 {
	values := []uint64{0, 1, 16777215, 16777216, 16777217, 16777219, math.MaxInt32, math.MaxUint32, math.MaxInt64, 1 << 63, math.MaxUint64,
		1<<60 + 1<<36 + 1, 1<<60 + 1<<36, 1<<60 + 1<<36 - 1, 1<<60 + 3<<36, 1<<60 + 3<<36 + 1, 1<<60 + 3<<36 - 1}
	rng := rand.New(rand.NewSource(597))
	for exp := 24; exp < 64; exp++ {
		half := uint64(1) << (exp - 24)
		for range 4 {
			mid := uint64(1)<<exp | uint64(rng.Intn(1<<23))<<(exp-23) | half
			values = append(values, mid, mid-1, mid+1, mid+half)
		}
	}
	for range 200 {
		values = append(values, rng.Uint64(), rng.Uint64()>>uint(rng.Intn(64)))
	}
	return values
}

// intToF32Program returns 0 when each conversion gives the bits of the Go
// conversion, which rounds one time. A different result prints its index.
func intToF32Program() string {
	values := intToF32Values()
	var src strings.Builder
	src.WriteString(`@noinline function from_i64(x: i64): f32 { return x as f32; }
@noinline function from_u64(x: u64): f32 { return x as f32; }
@noinline function from_i32(x: i32): f32 { return x as f32; }
@noinline function from_u32(x: u32): f32 { return x as f32; }
function main(): i32 {
`)
	list := func(name, ty string, item func(v uint64) string) {
		fmt.Fprintf(&src, "let %s: %s[] = [", name, ty)
		for i, v := range values {
			if i != 0 {
				src.WriteString(",")
			}
			src.WriteString(item(v))
		}
		src.WriteString("];\n")
	}
	bits := func(f float32) string { return fmt.Sprint(int32(math.Float32bits(f))) }
	list("a", "i64", func(v uint64) string { return fmt.Sprintf("0i64 + %di64", int64(v)) })
	list("b", "u64", func(v uint64) string { return fmt.Sprintf("%du64", v) })
	list("c", "i32", func(v uint64) string { return fmt.Sprintf("0 + %d", int32(v)) })
	list("d", "u32", func(v uint64) string { return fmt.Sprintf("%du32", uint32(v)) })
	list("wa", "i32", func(v uint64) string { return bits(float32(int64(v))) })
	list("wb", "i32", func(v uint64) string { return bits(float32(v)) })
	list("wc", "i32", func(v uint64) string { return bits(float32(int32(v))) })
	list("wd", "i32", func(v uint64) string { return bits(float32(uint32(v))) })
	src.WriteString(`for i in 0..a.len() {
  if (f32_bits(from_i64(a[i])) != wa[i]) { print("i64 " + i.to_string()); return 1; }
  if (f32_bits(from_u64(b[i])) != wb[i]) { print("u64 " + i.to_string()); return 2; }
  if (f32_bits(from_i32(c[i])) != wc[i]) { print("i32 " + i.to_string()); return 3; }
  if (f32_bits(from_u32(d[i])) != wd[i]) { print("u32 " + i.to_string()); return 4; }
}
if (f32_bits(1152921573326323713i64 as f32) != 1568669697) { return 5; }
return 0;
}
`)
	return src.String()
}

// An integer to f32 conversion rounds one time. A conversion through f64
// rounds an integer above an f32 midpoint down to the midpoint first, and the
// second rounding then goes to even.
func TestSelfHostIntToF32RoundsOnce(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(intToF32Program()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOfFile(t, src, target, nil); code != 0 {
				t.Fatalf("conversion kind %d differs from the Go reference\n%s", code, stderr)
			}
		})
	}
	// The arm64 binary that the compiler assembles itself.
	t.Run("arm64-linux-native", func(t *testing.T) {
		_, qemu := arm64Tooling(t)
		if out, err := runArm64Bin(qemu, cli.arm64Binary(t, src)).CombinedOutput(); err != nil {
			t.Fatalf("conversion differs from the Go reference: %v\n%s", err, out)
		}
	})
	t.Run("x86-64-linux-native", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		if err := os.Chmod(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := runX86_64Bin(cli.runner, bin).CombinedOutput(); err != nil {
			t.Fatalf("conversion differs from the Go reference: %v\n%s", err, out)
		}
	})
	t.Run("interp", func(t *testing.T) {
		if out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("conversion differs from the Go reference: %v\n%s", err, out)
		}
	})
	t.Run("oracle", func(t *testing.T) {
		if out, err := exec.Command(e2eharness.BuildLangBinForInterp(t), "-interp", src).CombinedOutput(); err != nil {
			t.Fatalf("conversion differs from the Go reference: %v\n%s", err, out)
		}
	})
}

// Each backend converts with one instruction that gives an f32.
func TestSelfHostIntToF32Shape(t *testing.T) {
	cli := newStrictCLI(t)
	src := "@noinline function widen(x: i64): f32 { return x as f32; }\nfunction main(): i32 { return widen(3i64) as i32; }\n"
	for target, want := range map[string]string{"x86-64-linux": "cvtsi2ss", "arm64-linux": "scvtf s0, ", "wasm32-wasi": "f32.convert_i64_s"} {
		t.Run(target, func(t *testing.T) {
			text := cli.emit(t, target, src)
			for _, double := range []string{"cvtsi2sd", "scvtf d", "f64.convert_i64_s"} {
				if strings.Contains(text, double) {
					t.Errorf("%s converts through f64 with %s", target, double)
				}
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s has no %s", target, want)
			}
		})
	}
}
