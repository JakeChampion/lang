package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const u16SumProgram = `@noinline function small(e: i32): i32 { return (e >> 16 & 511) + (e & 31); }
@noinline function edge(e: i32): i32 { return (e & 65535) + (e >> 8 & 65535); }
@noinline function big(e: i32): i32 { return (e & 0x7fffffff) + (e & 0x7fffffff); }
@noinline function three(e: i32): i32 { return (e & 65535) + (e >> 8 & 65535) + (e >> 16 & 65535); }
function main(): i32 {
 let acc = 0i64;
 for e in [0, 1, 31, 65535, 65536, 0x7fffffff, -1, -2147483648, 0x12345678, -0x12345678, 0x40000000, 0x7fff0000] {
  acc = acc * 1000003i64 + small(e) as i64 + 3i64 * (edge(e) as i64) + 5i64 * (big(e) as i64) + 7i64 * (three(e) as i64);
 }
 print(acc.to_string());
 return 0;
}
`

func u16SumExpected() string {
	var acc int64
	for _, e := range []int32{0, 1, 31, 65535, 65536, 0x7fffffff, -1, -2147483648, 0x12345678, -0x12345678, 0x40000000, 0x7fff0000} {
		small := (e >> 16 & 511) + (e & 31)
		edge := (e & 65535) + (e >> 8 & 65535)
		big := (e & 0x7fffffff) + (e & 0x7fffffff)
		three := (e & 65535) + (e >> 8 & 65535) + (e >> 16 & 65535)
		acc = acc*1000003 + int64(small) + 3*int64(edge) + 5*int64(big) + 7*int64(three)
	}
	return strconv.FormatInt(acc, 10) + "\n"
}

// The sum of two values below 65536 cannot leave the range of an i32, so it
// needs no sign extension. A sum that can leave the range keeps it.
func TestSelfHostU16SumNeedsNoExtension(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(u16SumProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if target != "wasm32-wasi" {
				raw, err := os.ReadFile(cli.emit(t, src, target))
				if err != nil {
					t.Fatal(err)
				}
				ext := "movslq"
				if target == "arm64-linux" {
					ext = "sxtw"
				}
				for _, fn := range []string{"small", "edge"} {
					if body := tailCallBody(t, string(raw), fn); strings.Contains(body, ext) {
						t.Errorf("%s extends a sum that is in the range of an i32:\n%s", fn, body)
					}
				}
				if body := tailCallBody(t, string(raw), "big"); !strings.Contains(body, ext) {
					t.Errorf("big does not extend a sum that can leave the range of an i32:\n%s", body)
				}
			}
			var cmd *exec.Cmd
			switch target {
			case "x86-64-linux":
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, src))
			case "arm64-linux":
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
			default:
				cmd = exec.Command("wasmtime", "run", cli.emit(t, src, target))
			}
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != u16SumExpected() {
				t.Fatalf("%s: %v: %s, want %s", target, err, out, u16SumExpected())
			}
		})
	}
}
