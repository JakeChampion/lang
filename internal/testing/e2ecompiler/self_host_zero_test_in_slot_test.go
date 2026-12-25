package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// `flag` has more live values beside it than the machine has registers, so
// it is in a frame slot at each test. `pick` tests it for a conditional
// move, and `jump` tests it for a branch.
const zeroTestInSlotProgram = `@noinline function bump(a: i64): i64 {
 return a * 3i64 + 1000i64;
}
@noinline function pick(n: i64, flag: boolean): i64 {
 let a = 1i64; let b = 2i64; let c = 3i64; let d = 4i64; let e = 5i64; let f = 6i64;
 let g = 7i64; let h = 8i64; let i = 9i64; let j = 10i64; let k = 11i64; let l = 12i64;
 let x = 0i64;
 while (x < n) {
  a = a + b; b = b ^ c; c = c + d; d = d ^ e; e = e + f; f = f ^ g;
  g = g + h; h = h ^ i; i = i + j; j = j ^ k; k = k + l; l = l ^ a;
  x = x + 1i64;
 }
 if (flag) {
  a = a + 1000i64;
 }
 return a + b + c + d + e + f + g + h + i + j + k + l;
}
@noinline function jump(n: i64, flag: boolean): i64 {
 let a = 1i64; let b = 2i64; let c = 3i64; let d = 4i64; let e = 5i64; let f = 6i64;
 let g = 7i64; let h = 8i64; let i = 9i64; let j = 10i64; let k = 11i64; let l = 12i64; let m = 13i64; let o = 14i64;
 let x = 0i64;
 while (x < n) {
  a = a + b; b = b ^ c; c = c + d; d = d ^ e; e = e + f; f = f ^ g;
  g = g + h; h = h ^ i; i = i + j; j = j ^ k; k = k + l; l = l ^ m; m = m + o; o = o ^ a;
  x = x + 1i64;
 }
 if (flag) {
  a = bump(a);
 }
 if (flag) {
  b = bump(b);
 }
 return a + b + c + d + e + f + g + h + i + j + k + l + m + o;
}
function main(): i32 {
 let acc = 0i64;
 for n in [0i64, 1i64, 7i64, 50i64] {
  acc = acc * 31i64 + pick(n, true) - pick(n, false) + jump(n, true) * 3i64 + jump(n, false);
 }
 return (acc & 127i64) as i32;
}
`

func zeroTestInSlotExpected() int {
	bump := func(a int64) int64 { return a*3 + 1000 }
	pick := func(n int64, flag bool) int64 {
		v := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
		for x := int64(0); x < n; x++ {
			for i := range v {
				next := v[(i+1)%len(v)]
				if i%2 == 0 {
					v[i] += next
				} else {
					v[i] ^= next
				}
			}
		}
		if flag {
			v[0] += 1000
		}
		var sum int64
		for _, x := range v {
			sum += x
		}
		return sum
	}
	jump := func(n int64, flag bool) int64 {
		v := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}
		for x := int64(0); x < n; x++ {
			for i := range v {
				next := v[(i+1)%len(v)]
				if i%2 == 0 {
					v[i] += next
				} else {
					v[i] ^= next
				}
			}
		}
		if flag {
			v[0] = bump(v[0])
			v[1] = bump(v[1])
		}
		var sum int64
		for _, x := range v {
			sum += x
		}
		return sum
	}
	var acc int64
	for _, n := range []int64{0, 1, 7, 50} {
		acc = acc*31 + pick(n, true) - pick(n, false) + jump(n, true)*3 + jump(n, false)
	}
	return int(acc & 127)
}

// A test of a value that is only in its frame slot compares the slot with
// zero. It does not load the value first.
func TestSelfHostX86ZeroTestInSlot(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(zeroTestInSlotProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	shapes := map[string]*regexp.Regexp{
		"pick": regexp.MustCompile(`cmpq \$0, -\d+\(%rbp\)\n\s+cmov`),
		"jump": regexp.MustCompile(`cmpq \$0, -\d+\(%rbp\)\n\s+j(z|nz|e|ne) `),
	}
	loaded := regexp.MustCompile(`movq -\d+\(%rbp\), %r11\n\s+testq %r11, %r11`)
	for name, shape := range shapes {
		body := tailCallBody(t, string(raw), name)
		if !shape.MatchString(body) {
			t.Errorf("%s does not compare the slot with zero:\n%s", name, body)
		}
		if loaded.MatchString(body) {
			t.Errorf("%s loads the value before the test:\n%s", name, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			var cmd *exec.Cmd
			if target == "x86-64-linux" {
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, src))
			} else {
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
			}
			err := cmd.Run()
			code := 0
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != zeroTestInSlotExpected() {
				t.Fatalf("exit %d, want %d", code, zeroTestInSlotExpected())
			}
		})
	}
}
