package e2ecompiler

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	groupedPrograms  = 6
	groupedFunctions = 24
)

var (
	groupedNear   = []int32{0, 1, 2, 3, 4, 7, -1, -2, -3, -4}
	groupedFar    = []int32{2147483647, -2147483647, -2147483648, 2147483640, -2147483640, 1073741824, -1073741824, 65536, 65537, -65536}
	groupedInputs = []int32{0, 1, 2, 4, 8, -1, -2, -4, 2147483647, 2147483646, -2147483648, -2147483647, -2147483646, 1073741824, -1073741824, 65536, -65536}
)

type groupedAccess struct {
	index int32
	write bool
	value int32
}

// groupedFunction reads and writes elements of `b` at `x` plus constants.
type groupedFunction struct {
	guarded     bool
	guard, room int32
	accesses    []groupedAccess
}

func groupedConstant(r *rand.Rand) int32 {
	if r.Intn(2) == 0 {
		return groupedNear[r.Intn(len(groupedNear))]
	}
	return groupedFar[r.Intn(len(groupedFar))]
}

func newGroupedFunction(r *rand.Rand) groupedFunction {
	f := groupedFunction{guarded: r.Intn(3) == 0, guard: groupedConstant(r), room: int32(r.Intn(5))}
	for n := 2 + r.Intn(4); n > 0; n-- {
		f.accesses = append(f.accesses, groupedAccess{index: groupedConstant(r), write: r.Intn(4) == 0, value: int32(1 + r.Intn(200))})
	}
	return f
}

func (f groupedFunction) source(name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "@noinline function %s(a: u8[], x: i32): i32 {\n  let b = a;\n  let t = 0;\n", name)
	if f.guarded {
		fmt.Fprintf(&b, "  if x + (%d) < 0 || x + (%d) > b.len() - %d { return 7; }\n", f.guard, f.guard, f.room)
	}
	for _, a := range f.accesses {
		if a.write {
			fmt.Fprintf(&b, "  b = b.with(x + (%d), %d);\n", a.index, a.value)
		} else {
			fmt.Fprintf(&b, "  t = t * 3 + b[x + (%d)] as i32;\n", a.index)
		}
	}
	b.WriteString("  t + b.len()\n}\n")
	return b.String()
}

// run is what the function gives, or false when an access is out of range.
func (f groupedFunction) run(b []int32, x int32) (int32, bool) {
	b = append([]int32{}, b...)
	n := int32(len(b))
	if f.guarded && (x+f.guard < 0 || x+f.guard > n-f.room) {
		return 7, true
	}
	t := int32(0)
	for _, a := range f.accesses {
		i := x + a.index
		if i < 0 || i >= n {
			return 0, false
		}
		if a.write {
			b[i] = a.value
		} else {
			t = t*3 + b[i]
		}
	}
	return t + n, true
}

func groupedElements(k int) []int32 {
	b := []int32{}
	for i := 0; i < k*5%13; i++ {
		b = append(b, int32((i*11+3)&255))
	}
	return b
}

// The number of arguments selects the function and its input, so an abort
// ends one case and not the program.
func groupedProgram(fs []groupedFunction) string {
	var b strings.Builder
	for k, f := range fs {
		b.WriteString(f.source(fmt.Sprintf("f%d", k)))
	}
	b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let n = process.arguments().len() - 1;\n  let xs: i32[] = [")
	for _, x := range groupedInputs {
		fmt.Fprintf(&b, "%d, ", x)
	}
	fmt.Fprintf(&b, "];\n  let f = n %% %d;\n  let x = xs[n / %d];\n  let b: u8[] = [];\n", len(fs), len(fs))
	b.WriteString("  for i in 0..n * 5 % 13 { b = b.append((i * 11 + 3) as u8); }\n")
	for k := range fs {
		fmt.Fprintf(&b, "  if f == %d { print(f\"{f%d(b, x)}\"); }\n", k, k)
	}
	b.WriteString("  0\n}\n")
	return b.String()
}

// The compiler puts one check before a group of accesses to one index plus
// constants. Each access still aborts when it is out of range, also when the
// constants are so far apart that their distance wraps (#22313).
func TestSelfHostGroupedAccessSweep(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for seed := range groupedPrograms {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(int64(seed)))
			var fs []groupedFunction
			for range groupedFunctions {
				fs = append(fs, newGroupedFunction(r))
			}
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(groupedProgram(fs)), 0o644); err != nil {
				t.Fatal(err)
			}
			x86, arm64 := cli.x86Binary(t, src), cli.arm64Binary(t, src)
			for n := range len(fs) * len(groupedInputs) {
				f, x := fs[n%len(fs)], groupedInputs[n/len(fs)]
				value, inRange := f.run(groupedElements(n), x)
				want, wantCode := "", 134
				if inRange {
					want, wantCode = strconv.Itoa(int(value)), 0
				}
				args := make([]string, n)
				for i := range args {
					args[i] = "a"
				}
				for target, cmd := range map[string]*exec.Cmd{
					"x86-64-linux": runX86_64Bin(cli.runner, x86, args...),
					"arm64-linux":  runArm64Bin(qemu, arm64, args...),
				} {
					out, err := cmd.Output()
					code := 0
					var exit *exec.ExitError
					if errors.As(err, &exit) {
						code = exit.ExitCode()
					} else if err != nil {
						t.Fatal(err)
					}
					if got := strings.TrimSpace(string(out)); got != want || code != wantCode {
						t.Errorf("%s: x = %d with %d elements: got %q and exit %d, want %q and exit %d\n%s", target, x, n*5%13, got, code, want, wantCode, f.source("f"))
					}
				}
			}
		})
	}
}
