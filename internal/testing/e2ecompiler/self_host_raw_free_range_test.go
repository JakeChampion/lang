package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A raw free of an address outside the heap arena linked that address into
// the free list, so a later allocation returned it. The free now checks the
// arena bounds and aborts with its cause. The control frees a live block,
// allocates again and reads the recycled block back.
const rawFreeSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_i64(p, 7i64);
    __free(p, 64);
    let q: usize = __alloc(64);
    print((q == p).to_string());
    __free(0 as usize, 64);
    print("null free is a no-op");
    __free(4096 as usize, 64);
    print("freed a non-heap address");
    return 0;
  }
}
`

// A second raw free of the block at the head of its list aborts. The control
// frees two blocks of one class in turn, which the check must allow. It
// compares the addresses with no memory tag, because the second owner of a
// block can have a different tag.
func rawDoubleFreeSrc(size string) string {
	return `function main(): i32 {
  unsafe {
    let a: usize = __alloc(` + size + `);
    let b: usize = __alloc(` + size + `);
    __free(a, ` + size + `);
    __free(b, ` + size + `);
    let c: usize = __alloc(` + size + `);
    let d: usize = __alloc(` + size + `);
    let ua: usize = a << 8 >> 8;
    let ub: usize = b << 8 >> 8;
    let uc: usize = c << 8 >> 8;
    let ud: usize = d << 8 >> 8;
    print(((uc == ua || uc == ub) && (ud == ua || ud == ub) && uc != ud).to_string());
    __free(c, ` + size + `);
    __free(d, ` + size + `);
    print("two frees of one class");
    __free(d, ` + size + `);
    print("freed a block twice");
    return 0;
  }
}
`
}

func runRawFreeProbe(t *testing.T, cli *selfHostCLI, qemu, target, source string, flags ...string) (stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "main")
	args := append(append([]string{"-target", target}, flags...), "-o", bin, src, cli.stdlib)
	cmd := runX86_64Bin(cli.runner, cli.bin, args...)
	cmd.Env = childEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
	}
	var c *exec.Cmd
	if target == "arm64-linux" {
		c = runArm64Bin(qemu, bin)
	} else {
		c = runX86_64Bin(cli.runner, bin)
	}
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	_ = c.Run()
	return out.String(), errb.String(), c.ProcessState.ExitCode()
}

func TestSelfHostRawFreeOutsideHeap(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stdout, stderr, code := runRawFreeProbe(t, cli, qemu, target, rawFreeSrc)
			want := "true\nnull free is a no-op\n"
			if code != 134 || stdout != want || !strings.HasPrefix(stderr, "fern: release of memory outside the heap\n") {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 134 after %q with the out-of-heap cause", code, stdout, stderr, want)
			}
		})
	}
}

// A worker child adopts its region as the heap and keeps the parent's arena
// as the image. A raw free of a block in the image does nothing, and a raw
// free outside both ranges still aborts the child, which the parent reports.
const rawFreeInChildSrc = `import "std/worker";
function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_i64(p, 7i64);
    let w = worker.spawn((): i32 => {
      unsafe {
        __free(p, 64);
        print("image free is a no-op");
        __free(4096 as usize, 64);
        print("freed a non-heap address");
        return 1;
      }
    });
    return w.join();
  }
}
`

func TestSelfHostRawFreeInWorkerChild(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stdout, stderr, code := runRawFreeProbe(t, cli, qemu, target, rawFreeInChildSrc)
			want := "image free is a no-op\n"
			if code != 134 || stdout != want || !strings.Contains(stderr, "fern: release of memory outside the heap\n") || !strings.Contains(stderr, "worker: the worker exited with status 134") {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 134 after %q with the out-of-heap cause and the worker report", code, stdout, stderr, want)
			}
		})
	}
}

// A raw free sets the bit of its block in the raw-free bitmap, and a raw
// allocation clears it. So a second free of a block aborts in every profile,
// with any number of frees of its class between the two.
func rawInterleavedFreeSrc(size string) string {
	return `function main(): i32 {
  unsafe {
    let a: usize = __alloc(` + size + `);
    let b: usize = __alloc(` + size + `);
    let c: usize = __alloc(` + size + `);
    __free(a, ` + size + `);
    __free(b, ` + size + `);
    __free(c, ` + size + `);
    print("three frees of one class");
    __free(a, ` + size + `);
    print("freed a block twice");
    return 0;
  }
}
`
}

// Two hundred frees of the class come between the two frees of the first
// block. The control frees and allocates each block again first.
const rawFarDoubleFreeSrc = `function main(): i32 {
  unsafe {
    let ps: usize[] = [];
    for i in 0..201 {
      ps = ps.append(__alloc(64));
    }
    for p in ps {
      __free(p, 64);
    }
    let qs: usize[] = [];
    for i in 0..201 {
      qs = qs.append(__alloc(64));
    }
    for q in qs {
      __free(q, 64);
    }
    print("each block freed once after its reuse");
    __free(qs[0], 64);
    print("freed a block twice");
    return 0;
  }
}
`

// The freed block can go to a typed value before the second free.
const rawTypedReuseDoubleFreeSrc = `function main(): i32 {
  unsafe {
    let a: usize = __alloc(40);
    __free(a, 40);
    let xs: i64[] = [1i64, 2i64, 3i64];
    print(xs.len().to_string());
    __free(a, 40);
    print("freed a block twice");
    return 0;
  }
}
`

// A live block whose first word holds the quarantine poison value, and a
// block with the bytes of a free list link. Their frees do not abort.
const rawPoisonValuedFreeSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_i32(p, 2129525454);
    __free(p, 64);
    let q: usize = __alloc(64);
    let r: usize = __alloc(64);
    __store_i64(r, q as i64);
    __free(q, 64);
    __free(r, 64);
    print("poison-valued block freed");
    return 0;
  }
}
`

func TestSelfHostRawDoubleFree(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, profile := range []string{"release", "-harden", "-sanitize"} {
			var flags []string
			if profile != "release" {
				flags = []string{profile}
			}
			abort := func(t *testing.T, source, want string) {
				t.Helper()
				stdout, stderr, code := runRawFreeProbe(t, cli, qemu, target, source, flags...)
				if code != 134 || stdout != want || !strings.Contains(stderr, "fern: release of memory that is already free\n") {
					t.Fatalf("exit %d, stdout %q, stderr %q; want 134 after %q with the double-free cause", code, stdout, stderr, want)
				}
			}
			// The quarantine of -sanitize keeps a freed block from its next
			// allocation.
			reused := strconv.FormatBool(profile != "-sanitize")
			for _, size := range []string{"64", "1048576"} {
				t.Run(target+"/"+profile+"/"+size+"/head", func(t *testing.T) {
					abort(t, rawDoubleFreeSrc(size), reused+"\ntwo frees of one class\n")
				})
				t.Run(target+"/"+profile+"/"+size+"/interleaved", func(t *testing.T) {
					abort(t, rawInterleavedFreeSrc(size), "three frees of one class\n")
				})
			}
			t.Run(target+"/"+profile+"/far", func(t *testing.T) {
				abort(t, rawFarDoubleFreeSrc, "each block freed once after its reuse\n")
			})
			t.Run(target+"/"+profile+"/typed-reuse", func(t *testing.T) {
				abort(t, rawTypedReuseDoubleFreeSrc, "3\n")
			})
			t.Run(target+"/"+profile+"/poison-valued", func(t *testing.T) {
				stdout, stderr, code := runRawFreeProbe(t, cli, qemu, target, rawPoisonValuedFreeSrc, flags...)
				if code != 0 || !strings.HasPrefix(stdout, "poison-valued block freed\n") {
					t.Fatalf("exit %d, stdout %q, stderr %q; want 0 after the frees", code, stdout, stderr)
				}
			})
		}
	}
}
