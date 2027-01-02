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

// A released block goes to the -sanitize quarantine, and a write into it
// after the release is reported when the quarantine evicts it. The write is a
// vector store, which has no check at the store.
const quarantineWriteAfterFreeSrc = `function main(): i32 {
  let keep: usize = 0;
  let i: i32 = 0;
  unsafe {
    keep = __alloc(64);
    __free(keep, 64);
    __i64x2_store(keep, __i64x2_splat(7));
    while (i < 40000) {
      let p: usize = __alloc(64);
      __free(p, 64);
      i = i + 1;
    }
  }
  print("survived");
  return 0;
}
`

// The same as quarantineWriteAfterFreeSrc, but the write lands in the
// payload of the released block, past its count, size and link words.
const quarantinePayloadWriteSrc = `function main(): i32 {
  let keep: usize = 0;
  let i: i32 = 0;
  unsafe {
    keep = __alloc(64);
    __free(keep, 64);
    __i64x2_store(keep + 40, __i64x2_splat(7));
    while (i < 40000) {
      let p: usize = __alloc(64);
      __free(p, 64);
      i = i + 1;
    }
  }
  print("survived");
  return 0;
}
`

// A write after free with no release after it: the block is still in the
// quarantine when the program exits.
const quarantineExitWriteSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __free(p, 64);
    __i64x2_store(p + 40, __i64x2_splat(7));
  }
  print("survived");
  return 0;
}
`

// A raw store through a dangling pointer, spelled STORE. A report at the
// store comes before the print, and a report at exit comes after it.
const quarantineStoreAfterFreeSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(SIZE);
    __free(p, SIZE);
    STORE;
  }
  print("survived");
  return 0;
}
`

// The stores of quarantineStoreAfterFreeSrc: each width, the first word of
// the block, a byte at an index that is not a constant, and a word at a
// scaled index.
var quarantineStores = map[string]string{
	"u8":           "__store_u8(p + OFF, 7)",
	"i32":          "__store_i32(p + OFF, 7)",
	"i64":          "__store_i64(p + OFF, 7)",
	"ptr":          "__store_ptr(p + OFF, p)",
	"last-byte":    "__store_u8(p + 63, 7)",
	"word-0":       "__store_i64(p, 7)",
	"index":        "__store_u8(p + ((p & 1) + OFF), 7)",
	"scaled-index": "__store_i64(p + ((p & 1) * 8 + OFF), 7)",
}

// A bulk access through a dangling pointer, spelled BULK. q is a live block.
const quarantineBulkSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __free(p, 64);
    BULK;
    __free(q, 64);
  }
  print("survived");
  return 0;
}
`

// A raw read through a dangling pointer, spelled READ. A release build reads
// the stale byte 7 at offset 40, past the link that the free list writes.
const quarantineReadAfterFreeSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(SIZE);
    __store_u8(p + OFF, 7);
    __free(p, SIZE);
    print(READ.to_string());
  }
  return 0;
}
`

// The loads of quarantineReadAfterFreeSrc: each width, the first word of the
// block, and a byte at an index that is not a constant.
var quarantineReads = map[string]string{
	"u8":        "__load_u8(p + OFF)",
	"i32":       "__load_i32(p + OFF)",
	"i64":       "__load_i64(p + OFF)",
	"last-byte": "__load_u8(p + 63)",
	"word-0":    "(__load_i64(p) - __load_i64(p) + (__load_u8(p + OFF) as i64))",
	"index":     "__load_u8(p + ((p & 1) + OFF))",
}

// A loop whose compare reads a released word from memory, spelled COND. A
// release build reads the stale 7 and runs the loop two times.
const quarantineCompareReadSrc = `function main(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(64);
    __store_i64(p + 40, 7);
    __free(p, 64);
    let i: i64 = (p & 1) as i64;
    while (COND) {
      n = n + 1;
      i = i + 4;
    }
  }
  print(n.to_string());
  return 0;
}
`

// Blocks that are released, evicted and allocated again. Each read is of a
// block that the program owns.
const quarantineReuseReadSrc = `function main(): i32 {
  let total: i64 = 0;
  let i: i32 = 0;
  unsafe {
    while (i < 40000) {
      let q: usize = __alloc(64);
      __store_u8(q + 40, 7);
      __store_i64(q + 48, 7);
      total = total + (__load_u8(q + 40) as i64) + __load_i64(q + 48) - __load_i64(q + 48);
      __free(q, 64);
      i = i + 1;
    }
  }
  print(total.to_string());
  return 0;
}
`

// A raw block that the program reads at READ after the write WRITE. q is a
// block with each byte written.
const unwrittenReadSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __memset(q, 7, 64);
    WRITE;
    print((READ).to_string());
    __free(p, 64);
    __free(q, 64);
  }
  return 0;
}
`

type unwrittenCase struct{ name, write, read, want string }

// An empty want is a read that reports.
var unwrittenReads = []unwrittenCase{
	{"u8", "__store_u8(p, 7)", "__load_u8(p + 40)", ""},
	{"i32", "__store_i32(p + 32, 7)", "__load_i32(p + 40)", ""},
	{"i64", "__store_i64(p + 48, 7)", "__load_i64(p + 40)", ""},
	{"first-word", "__store_u8(p + 8, 7)", "__load_u8(p)", ""},
	{"last-byte", "__memset(p, 7, 56)", "__load_u8(p + 63)", ""},
	{"index", "__store_u8(p, 7)", "__load_u8(p + ((p & 1) + 40))", ""},
	{"vector", "__store_u8(p + 24, 7)", "__i64x2_lane(__i64x2_load_ptr(p + 16), 0)", ""},
	{"compare", "__store_u8(p, 7)", "if (__load_i64(p + 40) > ((p & 1) as i64)) { 1 } else { 0 }", ""},
	{"copy", "__memcpy(q, p, 64)", "__load_u8(q + 40)", ""},
	{"copy-of-a-copy", "let r: usize = __alloc(64); __memcpy(r, p, 64); __memcpy(q, r, 64); __free(r, 64)", "__load_u8(q + 63)", ""},
	{"copy-to-a-half-word", "__memcpy(q + 4, p, 40)", "__load_u8(q + 24)", ""},
	{"copy-of-a-part", "__memset(p, 1, 40); __memcpy(q, p, 64)", "__load_u8(q + 40)", ""},
	{"copied-around-the-written-part", "__memset(p, 1, 40); __memcpy(q, p, 64)", "__load_u8(q + 39)", "1"},
	{"copy-of-less-than-a-word", "__memcpy(q + 1, p, 6)", "__load_u8(q + 1)", "206"},
	{"array", "let a: u8[] = __alloc_u8_uninit(64)", "a[(p & 1) as i32 + 40]", ""},
	{"array-constant-index", "let a: u8[] = __alloc_u8_uninit(64)", "a[40]", ""},
	{"array-last-element", "let a: u8[] = __alloc_u8_uninit(61)", "a[60]", ""},
	{"array-raw-read", "let a: u8[] = __alloc_u8_uninit(64)", "__load_u8(a as usize + 48) + a.len()", ""},
	{"array-from-a-copy", "let a: i64[] = __alloc_i64(8); __memcpy(a as usize + 8, p, 64)", "a[(p & 1) as i32 + 5]", ""},
	{"written-array", "let a: u8[] = __alloc_u8_uninit(64); a = a.with((p & 1) as i32 + 40, 9u8)", "a[(p & 1) as i32 + 40]", "9"},
	{"written-array-with-the-pattern", "let a: i64[] = __alloc_i64(8); __memcpy(a as usize + 8, p, 64); a = a.with((p & 1) as i32 + 5, 9146242183059077838i64)", "a[(p & 1) as i32 + 5]", "9146242183059077838"},
	{"vector-element", "let a: u8[] = __alloc_u8_uninit(64)", "__u8x16_lane(__u8x16_load(a, 40), 0)", ""},
	{"element-written-by-vector", "let a: u8[] = __u8x16_with(__alloc_u8_uninit(64), 32, __u8x16_splat(9u8))", "a[40]", "9"},
	{"written-u8", "__store_u8(p + 40, 7)", "__load_u8(p + 40)", "7"},
	{"written-i64", "__store_i64(p + 40, 7)", "__load_i64(p + 40)", "7"},
	{"written-by-memset", "__memset(p, 0, 48)", "__load_i64(p + 40)", "0"},
	{"written-by-memcpy", "__memcpy(p, q, 64)", "__load_u8(p + 63)", "7"},
	{"written-by-vector", "__i64x2_store(p + 32, __i64x2_splat(3i64))", "__load_i64(p + 40)", "3"},
	{"vector-past-the-written-part", "__store_i64(p + 40, 5)", "__i64x2_lane(__i64x2_load_ptr(p + 40), 0)", "5"},
	{"written-with-the-pattern", "__store_i64(p + 40, 9146242183059077838i64)", "__load_i64(p + 40)", "9146242183059077838"},
}

// The atomics of the native targets.
var unwrittenAtomics = []unwrittenCase{
	{"atomic", "__store_u8(p, 7)", "__atomic_load(\"64.acquire\", p + 40)", ""},
	{"written-by-atomic", "__atomic_store(\"64.release\", p + 40, 5i64)", "__atomic_load(\"64.acquire\", p + 40)", "5"},
}

// A read of an element of an array after the release of the array.
const releasedElementSrc = `import "std/process";

@noinline
function release(at: usize): () {
  unsafe {
    __fern_rc_dec(at);
  }
}

function main(): i32 {
  let k = process.arguments().len();
  let a: ELEM[] = [];
  for i in 0..16 {
    a = a.append(i as ELEM);
  }
  unsafe {
    release(a as usize);
  }
  let n = a[INDEX] as i32;
  print(n.to_string());
  return 0;
}
`

// Each block is written and released, and the quarantine evicts it. The read
// after the loop is of a block that is used again and that nothing wrote.
const unwrittenReuseSrc = `function main(): i32 {
  let i: i32 = 0;
  unsafe {
    while (i < 40000) {
      let q: usize = __alloc(64);
      __memset(q, 7, 64);
      __free(q, 64);
      i = i + 1;
    }
    let p: usize = __alloc(64);
    print(__load_u8(p + 40).to_string());
    __free(p, 64);
  }
  return 0;
}
`

// A raw write one byte past a 64-byte block. The redzone after the block
// holds the poison pattern, and the free of the block checks it.
const redzoneWriteSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + 64, 7);
    __free(p, 64);
  }
  print("survived");
  return 0;
}
`

// The same write at the last byte of the redzone, 15 past the block.
const redzoneLastByteSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + 79, 7);
    __free(p, 64);
  }
  print("survived");
  return 0;
}
`

// A write to the last byte of a 64-byte block and of a 13-byte block. Neither
// reaches the redzone, and the census balances.
const redzoneInBoundsSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + 63, 7);
    __free(p, 64);
    let q: usize = __alloc(13);
    __store_u8(q + 12, 7);
    __free(q, 13);
  }
  print("survived");
  return 0;
}
`

// A 64-byte block that is never released, written at byte WRITE. The leak
// census at exit checks the redzone of each block that is still live.
const redzoneLeakedSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + WRITE, 7);
  }
  print("survived");
  return 0;
}
`

// A 3000-byte block takes a class of 384 words. A write at byte 3008 lands
// in the class past the request, and a write at byte 2999 is in bounds.
const redzoneSlackSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(3000);
    __store_u8(p + OFFSET, 7);
    __free(p, 3000);
  }
  print("survived");
  return 0;
}
`

// A 13-byte block written at byte 16, the first byte after its rounded size.
const redzoneRoundedSrc = `function main(): i32 {
  unsafe {
    let q: usize = __alloc(13);
    __store_u8(q + 16, 7);
    __free(q, 13);
  }
  print("survived");
  return 0;
}
`

// A 13-byte block written at byte OFFSET, inside the 8-byte rounding of its
// size. The raw free checks the bytes of the last word past the request.
const redzoneRoundingSrc = `function main(): i32 {
  unsafe {
    let q: usize = __alloc(13);
    __store_u8(q + OFFSET, 7);
    __free(q, 13);
  }
  print("survived");
  return 0;
}
`

// Sixteen blocks of one class are released and taken again 32 times. A
// free list that hands out its head gives the last released block first
// every time; the hardened list does so only by chance.
const quarantinePlacementSrc = `function main(): i32 {
  let ptrs: usize[] = [];
  let i: i32 = 0;
  unsafe {
    while (i < 16) {
      ptrs = ptrs.append(__alloc(64));
      i = i + 1;
    }
    let lifo: i32 = 0;
    let round: i32 = 0;
    while (round < 32) {
      i = 0;
      while (i < 16) {
        __free(ptrs[i], 64);
        i = i + 1;
      }
      let again: usize[] = [];
      i = 0;
      while (i < 16) {
        again = again.append(__alloc(64));
        i = i + 1;
      }
      if (again[0] == ptrs[15]) {
        lifo = lifo + 1;
      }
      ptrs = again;
      round = round + 1;
    }
    print(lifo.to_string());
  }
  return 0;
}
`

// Seventy large blocks come from the bump. The byte after the block named
// on the command line is read: under -harden the 64th block ends at a
// page the process cannot touch. Nothing else comes from the bump
// between two blocks, so the byte has the memory tag of the next block when
// the next block starts there, and no tag when it does not.
const quarantineGuardSrc = `import "std/number_parse";
import "std/process";
import "std/result";
function main(): i32 {
  let which: i32 = process.arguments()[1].parse_radix[i32](10).unwrap_or(0);
  let i: i32 = 0;
  unsafe {
    let table: usize = __alloc(560);
    while (i < 70) {
      __store_i64(table + (i as usize) * (8 as usize), __alloc(1048576) as i64);
      i = i + 1;
    }
    let block: usize = __load_i64(table + (which as usize) * (8 as usize)) as usize;
    let next: usize = __load_i64(table + ((which + 1) as usize) * (8 as usize)) as usize;
    let end: usize = (block << 8 >> 8) + 1048576;
    let v: i32 = __load_u8(if (next << 8 >> 8 == end) { next } else { end });
    print("read " + v.to_string());
  }
  return 0;
}
`

// Two hundred one-MiB strings are built and released. The release of a
// large block is accounted before the quarantine takes it, so the census
// balances, and the budget bounds the arena.
const quarantineLargeChurnSrc = `import "std/string";
function big(n: i32): i32 {
  let s: string = "x".repeat(n);
  return s.len();
}
function main(): i32 {
  let i: i32 = 0;
  let total: i64 = 0i64;
  while (i < 200) {
    total = total + big(1048576) as i64;
    i = i + 1;
  }
  print(total.to_string());
  print(__heap_bump_bytes().to_string());
  return 0;
}
`

// Every block shape the free paths release: string boxes with a data
// block, views, grown and fused strings, and the arrays that hold them.
const quarantineStringBlocksSrc = `import "std/string";
function main(): i32 {
  let total: i32 = 0;
  let round: i32 = 0;
  while (round < 64) {
    let line: string = "alpha,beta,gamma,delta,epsilon,zeta,eta,theta,iota,kappa,lambda,mu";
    let parts: string[] = line.split(",");
    let joined: string = parts.join("+") + round.to_string();
    let grown: string = "";
    let i: i32 = 0;
    while (i < parts.len()) {
      grown = grown + parts[i];
      i = i + 1;
    }
    total = total + parts.len() + joined.len() + grown.len();
    round = round + 1;
  }
  print(total.to_string());
  return 0;
}
`

// Owned arrays that grow past the large tier release their old block on
// the push path, and the push returns the grown array to its caller.
const quarantineLargeGrowthSrc = `function main(): i32 {
  let xs: i32[] = [];
  let i: i32 = 0;
  while (i < 300000) {
    xs = xs.append(i);
    i = i + 1;
  }
  let bs: u8[] = [];
  let j: i32 = 0;
  while (j < 700000) {
    bs = bs.append((j & 255) as u8);
    j = j + 1;
  }
  let sum: i64 = 0i64;
  let k: i32 = 0;
  while (k < xs.len()) {
    sum = sum + (xs[k] as i64);
    k = k + 1;
  }
  print(xs.len().to_string() + " " + bs.len().to_string() + " " + sum.to_string() + " " + (bs[699999] as i32).to_string());
  return 0;
}
`

// Two raw blocks of 64 bytes, and a write BACK bytes before the second. The
// five words before the second block are the link record of the first.
const redzoneBeforeSrc = `function main(): i32 {
  unsafe {
    let a: usize = __alloc(64);
    let b: usize = __alloc(64);
    __store_u8(b - BACK, 7);
    RELEASE
  }
  print("survived");
  return 0;
}
`

type quarantineRun struct {
	stdout, stderr string
	code           int
	signaled       bool
}

// quarantineBuild compiles src for target with flags and runs the image
// with args, through QEMU for arm64.
func quarantineBuild(t *testing.T, cli *selfHostCLI, qemu, target, src string, flags []string, args ...string) quarantineRun {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "main")
	cargs := append(append([]string{}, flags...), "-target", target, "-o", bin, path, cli.stdlib)
	cmd := runX86_64Bin(cli.runner, cli.bin, cargs...)
	cmd.Env = childEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI %v: %v\n%s", cargs, err, out)
	}
	var c *exec.Cmd
	if target == "arm64-linux" {
		c = runArm64Bin(qemu, bin, args...)
	} else {
		c = runX86_64Bin(cli.runner, bin, args...)
	}
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err := c.Run()
	r := quarantineRun{stdout: stdout.String(), stderr: stderr.String()}
	if c.ProcessState != nil {
		r.code = c.ProcessState.ExitCode()
		r.signaled = !c.ProcessState.Exited()
	} else if err != nil {
		t.Fatalf("run %v: %v", flags, err)
	}
	return r
}

func TestSelfHostQuarantinePolicy(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			t.Run("write-after-free", func(t *testing.T) {
				r := quarantineBuild(t, cli, qemu, target, quarantineWriteAfterFreeSrc, []string{"-sanitize", "-quarantine", "1M"})
				if r.code != 124 || !strings.Contains(r.stderr, "fern-sanitizer: write-after-free (a quarantined block was written)") {
					t.Fatalf("exit %d, want 124 with the write-after-free report\n%s%s", r.code, r.stdout, r.stderr)
				}
				plain := quarantineBuild(t, cli, qemu, target, quarantineWriteAfterFreeSrc, nil)
				if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
					t.Fatalf("release build: exit %d\n%s%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("payload-write-after-free", func(t *testing.T) {
				r := quarantineBuild(t, cli, qemu, target, quarantinePayloadWriteSrc, []string{"-sanitize", "-quarantine", "1M"})
				if r.code != 124 || !strings.Contains(r.stderr, "fern-sanitizer: write-after-free (a quarantined block was written)") {
					t.Fatalf("exit %d, want 124 with the write-after-free report\n%s%s", r.code, r.stdout, r.stderr)
				}
				plain := quarantineBuild(t, cli, qemu, target, quarantinePayloadWriteSrc, nil)
				if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
					t.Fatalf("release build: exit %d\n%s%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("write-after-free-at-exit", func(t *testing.T) {
				for _, flags := range [][]string{{"-sanitize"}, {"-sanitize", "-quarantine", "0"}} {
					r := quarantineBuild(t, cli, qemu, target, quarantineExitWriteSrc, flags)
					if r.code != 124 || !strings.Contains(r.stderr, "fern-sanitizer: write-after-free (a quarantined block was written)") {
						t.Fatalf("%v: exit %d, want 124 with the write-after-free report\n%s%s", flags, r.code, r.stdout, r.stderr)
					}
				}
				plain := quarantineBuild(t, cli, qemu, target, quarantineExitWriteSrc, nil)
				if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
					t.Fatalf("release build: exit %d\n%s%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("redzone", func(t *testing.T) {
				const report = "fern-sanitizer: heap-buffer-overflow (a block was written past its end)"
				past := strings.Replace(redzoneSlackSrc, "OFFSET", "3008", 1)
				srcs := map[string]string{"past-the-end": redzoneWriteSrc, "last-redzone-byte": redzoneLastByteSrc, "past-the-rounded-size": redzoneRoundedSrc, "past-the-request": past}
				srcs["first-rounding-byte"] = strings.Replace(redzoneRoundingSrc, "OFFSET", "13", 1)
				srcs["last-rounding-byte"] = strings.Replace(redzoneRoundingSrc, "OFFSET", "15", 1)
				for name, src := range srcs {
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || strings.Contains(r.stdout, "survived") {
						t.Fatalf("%s: exit %d, want 124 with the heap-buffer-overflow report\n%s%s", name, r.code, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
						t.Fatalf("%s release build: exit %d\n%s%s", name, plain.code, plain.stdout, plain.stderr)
					}
				}
				inside := quarantineBuild(t, cli, qemu, target, strings.Replace(redzoneSlackSrc, "OFFSET", "2999", 1), []string{"-sanitize"})
				if inside.code != 0 || !strings.Contains(inside.stdout, "survived") || strings.Contains(inside.stderr, "fern-sanitizer") {
					t.Fatalf("last byte of a large request: exit %d, want a clean run\n%s%s", inside.code, inside.stdout, inside.stderr)
				}
				r := quarantineBuild(t, cli, qemu, target, redzoneInBoundsSrc, []string{"-sanitize"})
				if r.code != 0 || !strings.Contains(r.stdout, "survived") || strings.Contains(r.stderr, "fern-sanitizer") || !strings.Contains(r.stdout+r.stderr, "allocs=2 frees=2 live_bytes=0") {
					t.Fatalf("in bounds: exit %d, want a clean run with a balanced census\n%s%s", r.code, r.stdout, r.stderr)
				}
			})
			t.Run("redzone-of-a-leaked-block", func(t *testing.T) {
				const report = "fern-sanitizer: heap-buffer-overflow (a block was written past its end)"
				for _, at := range []string{"64", "79"} {
					r := quarantineBuild(t, cli, qemu, target, strings.Replace(redzoneLeakedSrc, "WRITE", at, 1), []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || !strings.Contains(r.stdout+r.stderr, "fern-sanitizer: leak 64 bytes in 1 blocks") {
						t.Fatalf("write at %s: exit %d, want 124 with the leak verdict and the heap-buffer-overflow report\n%s%s", at, r.code, r.stdout, r.stderr)
					}
				}
				inside := quarantineBuild(t, cli, qemu, target, strings.Replace(redzoneLeakedSrc, "WRITE", "63", 1), []string{"-sanitize"})
				if inside.code != 0 || strings.Contains(inside.stderr, report) || !strings.Contains(inside.stdout+inside.stderr, "fern-sanitizer: leak 64 bytes in 1 blocks") {
					t.Fatalf("write at 63: exit %d, want the leak verdict and no overflow report\n%s%s", inside.code, inside.stdout, inside.stderr)
				}
				plain := quarantineBuild(t, cli, qemu, target, strings.Replace(redzoneLeakedSrc, "WRITE", "64", 1), nil)
				if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
					t.Fatalf("release build: exit %d\n%s%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("before-the-start", func(t *testing.T) {
				const report = "fern-sanitizer: heap-buffer-overflow (the words between two blocks were written)"
				released := strings.Replace(redzoneBeforeSrc, "RELEASE", "__free(b, 64);\n    __free(a, 64);", 1)
				leaked := strings.Replace(redzoneBeforeSrc, "RELEASE", "", 1)
				for _, back := range []string{"1", "40"} {
					src := strings.Replace(released, "BACK", back, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || strings.Contains(r.stdout, "survived") {
						t.Fatalf("write %s before: exit %d, want 124 with the report\n%s%s", back, r.code, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || !strings.Contains(plain.stdout, "survived") {
						t.Fatalf("write %s before, release build: exit %d\n%s%s", back, plain.code, plain.stdout, plain.stderr)
					}
					r = quarantineBuild(t, cli, qemu, target, strings.Replace(leaked, "BACK", back, 1), []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || !strings.Contains(r.stdout+r.stderr, "fern-sanitizer: leak 128 bytes in 2 blocks") {
						t.Fatalf("write %s before a leaked block: exit %d, want 124 with the leak verdict and the report\n%s%s", back, r.code, r.stdout, r.stderr)
					}
				}
				r := quarantineBuild(t, cli, qemu, target, strings.Replace(released, "BACK", "0", 1), []string{"-sanitize"})
				if r.code != 0 || !strings.Contains(r.stdout, "survived") || strings.Contains(r.stderr, "fern-sanitizer") || !strings.Contains(r.stdout+r.stderr, "allocs=2 frees=2 live_bytes=0") {
					t.Fatalf("first byte of the block: exit %d, want a clean run with a balanced census\n%s%s", r.code, r.stdout, r.stderr)
				}
			})
			t.Run("write-after-free-at-the-store", func(t *testing.T) {
				const report = "fern-sanitizer: write-after-free (a quarantined block was written)"
				for name, store := range quarantineStores {
					for _, size := range []string{"64", "8"} {
						if size == "8" && (name == "last-byte" || name == "i64" || name == "ptr" || name == "scaled-index") {
							continue
						}
						off := map[string]string{"64": "40", "8": "2"}[size]
						src := strings.ReplaceAll(strings.ReplaceAll(strings.Replace(quarantineStoreAfterFreeSrc, "STORE", store, 1), "SIZE", size), "OFF", off)
						r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
						if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
							t.Fatalf("%s of a %s-byte block: exit %d, want 124 with the report and no output\n%s%s", name, size, r.code, r.stdout, r.stderr)
						}
					}
				}
				src := strings.ReplaceAll(strings.ReplaceAll(strings.Replace(quarantineStoreAfterFreeSrc, "STORE", quarantineStores["u8"], 1), "SIZE", "64"), "OFF", "40")
				plain := quarantineBuild(t, cli, qemu, target, src, nil)
				if plain.code != 0 || strings.TrimSpace(plain.stdout) != "survived" {
					t.Fatalf("release build: exit %d, printed %q\n%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("bulk-after-free", func(t *testing.T) {
				const waf = "fern-sanitizer: write-after-free (a quarantined block was written)"
				const raf = "fern-sanitizer: use-after-free (a released block was read)"
				for _, tc := range []struct{ bulk, report string }{
					{"__memcpy(p + 40, q, 16)", waf},
					{"__memset(p + 40, 7, 16)", waf},
					{"__memset(p + 63, 7, 1)", waf},
					{"__memcpy(q, p + 40, 16)", raf},
				} {
					src := strings.Replace(quarantineBulkSrc, "BULK", tc.bulk, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, tc.report) || r.stdout != "" {
						t.Fatalf("%s: exit %d, want 124 with %q and no output\n%s%s", tc.bulk, r.code, tc.report, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || strings.TrimSpace(plain.stdout) != "survived" {
						t.Fatalf("%s, release build: exit %d, printed %q\n%s", tc.bulk, plain.code, plain.stdout, plain.stderr)
					}
				}
				for _, bulk := range []string{"__memcpy(q, q + 32, 16)", "__memset(q, 7, 64)", "__memset(q, 7, 0)"} {
					src := strings.Replace(quarantineBulkSrc, "BULK", bulk, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 0 || strings.TrimSpace(r.stdout) != "survived" || strings.Contains(r.stderr, "fern-sanitizer") {
						t.Fatalf("%s on a live block: exit %d, want a clean run\n%s%s", bulk, r.code, r.stdout, r.stderr)
					}
				}
			})
			t.Run("atomic-after-free", func(t *testing.T) {
				const waf = "fern-sanitizer: write-after-free (a quarantined block was written)"
				const raf = "fern-sanitizer: use-after-free (a released block was read)"
				for _, tc := range []struct{ op, report string }{
					{"__atomic_load(\"64.acquire\", p + 40)", raf},
					{"__atomic_store(\"64.release\", p + 40, 1i64)", waf},
					{"__atomic_add(\"64.seqcst\", p + 40, 1i64)", waf},
					{"__atomic_cas(\"64.seqcst\", p + 40, 0i64, 1i64)", waf},
				} {
					src := strings.Replace(quarantineBulkSrc, "BULK", tc.op, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, tc.report) || r.stdout != "" {
						t.Fatalf("%s: exit %d, want 124 with %q and no output\n%s%s", tc.op, r.code, tc.report, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || strings.TrimSpace(plain.stdout) != "survived" {
						t.Fatalf("%s, release build: exit %d, printed %q\n%s", tc.op, plain.code, plain.stdout, plain.stderr)
					}
				}
				live := strings.Replace(quarantineBulkSrc, "BULK", "__atomic_store(\"64.release\", q + 40, 5i64);\n    __atomic_add(\"64.seqcst\", q + 40, 1i64);\n    __atomic_cas(\"64.seqcst\", q + 40, 6i64, 7i64);\n    __atomic_load(\"64.acquire\", q + 40)", 1)
				r := quarantineBuild(t, cli, qemu, target, live, []string{"-sanitize"})
				if r.code != 0 || strings.TrimSpace(r.stdout) != "survived" || strings.Contains(r.stderr, "fern-sanitizer") {
					t.Fatalf("atomics on a live block: exit %d, want a clean run\n%s%s", r.code, r.stdout, r.stderr)
				}
			})
			t.Run("vector-after-free", func(t *testing.T) {
				const waf = "fern-sanitizer: write-after-free (a quarantined block was written)"
				const raf = "fern-sanitizer: use-after-free (a released block was read)"
				for _, tc := range []struct{ op, report string }{
					{"__i64x2_store(q, __i64x2_load_ptr(p + 40))", raf},
					{"__i64x2_store(q, __i64x2_load_ptr(p + 44))", raf},
					{"__i64x2_store(p + 40, __i64x2_splat(1i64))", waf},
					{"__i64x2_store(p + 44, __i64x2_splat(1i64))", waf},
				} {
					src := strings.Replace(quarantineBulkSrc, "BULK", tc.op, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, tc.report) || r.stdout != "" {
						t.Fatalf("%s: exit %d, want 124 with %q and no output\n%s%s", tc.op, r.code, tc.report, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || strings.TrimSpace(plain.stdout) != "survived" {
						t.Fatalf("%s, release build: exit %d, printed %q\n%s", tc.op, plain.code, plain.stdout, plain.stderr)
					}
				}
				live := strings.Replace(quarantineBulkSrc, "BULK", "__i64x2_store(q + 44, __i64x2_splat(3i64));\n    __i64x2_store(q + 8, __i64x2_load_ptr(q + 44))", 1)
				r := quarantineBuild(t, cli, qemu, target, live, []string{"-sanitize"})
				if r.code != 0 || strings.TrimSpace(r.stdout) != "survived" || strings.Contains(r.stderr, "fern-sanitizer") {
					t.Fatalf("vectors on a live block: exit %d, want a clean run\n%s%s", r.code, r.stdout, r.stderr)
				}
			})
			t.Run("read-after-free", func(t *testing.T) {
				const report = "fern-sanitizer: use-after-free (a released block was read)"
				for name, read := range quarantineReads {
					for _, size := range []string{"64", "8"} {
						if size == "8" && (name == "last-byte" || name == "i64") {
							continue
						}
						off := map[string]string{"64": "40", "8": "2"}[size]
						src := strings.ReplaceAll(strings.ReplaceAll(strings.Replace(quarantineReadAfterFreeSrc, "READ", read, 1), "SIZE", size), "OFF", off)
						r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
						if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
							t.Fatalf("%s of a %s-byte block: exit %d, want 124 with the report and no output\n%s%s", name, size, r.code, r.stdout, r.stderr)
						}
					}
				}
				for _, cond := range []string{"i < __load_i64(p + 40)", "__load_i64(p + 40) > i"} {
					src := strings.Replace(quarantineCompareReadSrc, "COND", cond, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
						t.Fatalf("compare %q: exit %d, want 124 with the report and no output\n%s%s", cond, r.code, r.stdout, r.stderr)
					}
					plain := quarantineBuild(t, cli, qemu, target, src, nil)
					if plain.code != 0 || strings.TrimSpace(plain.stdout) != "2" {
						t.Fatalf("compare %q, release build: exit %d, printed %q; want 2\n%s", cond, plain.code, plain.stdout, plain.stderr)
					}
				}
				src := strings.ReplaceAll(strings.ReplaceAll(strings.Replace(quarantineReadAfterFreeSrc, "READ", quarantineReads["u8"], 1), "SIZE", "64"), "OFF", "40")
				plain := quarantineBuild(t, cli, qemu, target, src, nil)
				if plain.code != 0 || strings.TrimSpace(plain.stdout) != "7" {
					t.Fatalf("release build: exit %d, printed %q; want the stale byte 7\n%s", plain.code, plain.stdout, plain.stderr)
				}
				for _, flags := range [][]string{{"-sanitize", "-quarantine", "1M"}, {"-sanitize"}} {
					r := quarantineBuild(t, cli, qemu, target, quarantineReuseReadSrc, flags)
					if r.code != 0 || strings.TrimSpace(r.stdout) != "280000" || strings.Contains(r.stderr, "fern-sanitizer") {
						t.Fatalf("%v, reads of blocks used again: exit %d, want a clean run that prints 280000\n%s%s", flags, r.code, r.stdout, r.stderr)
					}
				}
			})
			t.Run("element-after-free", func(t *testing.T) {
				const report = "fern-sanitizer: use-after-free (a released block was read)"
				for _, elem := range []string{"u8", "i16", "i32", "i64", "f64"} {
					for _, index := range []string{"9", "k + 9"} {
						src := strings.NewReplacer("ELEM", elem, "INDEX", index).Replace(releasedElementSrc)
						r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
						if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
							t.Errorf("%s[%s]: exit %d, want 124 with the report and no output\n%s%s", elem, index, r.code, r.stdout, r.stderr)
						}
					}
				}
			})
			t.Run("array-vector-after-free", func(t *testing.T) {
				const report = "fern-sanitizer: use-after-free (a released block was read)"
				for _, index := range []string{"0", "k - 1"} {
					src := strings.NewReplacer("ELEM", "u8", "a[INDEX]", "__u8x16_lane(__u8x16_load(a, "+index+"), 9)").Replace(releasedElementSrc)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
						t.Errorf("[%s]: exit %d, want 124 with the report and no output\n%s%s", index, r.code, r.stdout, r.stderr)
					}
				}
			})
			t.Run("live-array-out-of-range", func(t *testing.T) {
				live := strings.Replace(releasedElementSrc, "    release(a as usize);\n", "", 1)
				for _, read := range []string{"a[k + 15]", "a[k - 2]", "__u8x16_lane(__u8x16_load(a, k), 0)"} {
					src := strings.NewReplacer("ELEM", "u8", "a[INDEX]", read).Replace(live)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if r.code != 134 || !strings.Contains(r.stderr, "fern: array index out of range") || strings.Contains(r.stderr, "fern-sanitizer") {
						t.Errorf("%s: exit %d, want 134 with the bounds report\n%s%s", read, r.code, r.stdout, r.stderr)
					}
				}
			})
			t.Run("assembly-labels-are-unique", func(t *testing.T) {
				dir := t.TempDir()
				path, out := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.s")
				src := strings.NewReplacer("ELEM", "u8", "INDEX", "k + 9] + a[k + 8").Replace(releasedElementSrc)
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := runX86_64Bin(cli.runner, cli.bin, "-sanitize", "-emit", "asm", "-target", target, "-o", out, path, cli.stdlib)
				cmd.Env = childEnv()
				if msg, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("self-host CLI: %v\n%s", err, msg)
				}
				text, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				seen := map[string]bool{}
				for _, line := range strings.Split(string(text), "\n") {
					label, ok := strings.CutSuffix(line, ":")
					if !ok || label == "" || strings.ContainsAny(label, " \t\"") || label[0] >= '0' && label[0] <= '9' {
						continue
					}
					if seen[label] {
						t.Errorf("the label %s has more than one definition", label)
					}
					seen[label] = true
				}
				if len(seen) == 0 {
					t.Error("the output has no labels")
				}
			})
			t.Run("uninitialized-read", func(t *testing.T) {
				const report = "fern-sanitizer: uninitialized read (a raw block was read before it was written)"
				for _, tc := range append(append([]unwrittenCase{}, unwrittenReads...), unwrittenAtomics...) {
					src := strings.Replace(strings.Replace(unwrittenReadSrc, "WRITE", tc.write, 1), "READ", tc.read, 1)
					r := quarantineBuild(t, cli, qemu, target, src, []string{"-sanitize"})
					if tc.want == "" {
						if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
							t.Errorf("%s: exit %d, want 124 with the report and no output\n%s%s", tc.name, r.code, r.stdout, r.stderr)
						}
					} else if r.code != 0 || strings.TrimSpace(r.stdout) != tc.want || strings.Contains(r.stderr, "fern-sanitizer") {
						t.Errorf("%s: exit %d, want a clean run that prints %s\n%s%s", tc.name, r.code, tc.want, r.stdout, r.stderr)
					}
				}
				r := quarantineBuild(t, cli, qemu, target, unwrittenReuseSrc, []string{"-sanitize", "-quarantine", "1M"})
				if r.code != 124 || !strings.Contains(r.stderr, report) || r.stdout != "" {
					t.Errorf("a block used again: exit %d, want 124 with the report and no output\n%s%s", r.code, r.stdout, r.stderr)
				}
				plain := quarantineBuild(t, cli, qemu, target, unwrittenReuseSrc, nil)
				if plain.code != 0 || strings.TrimSpace(plain.stdout) != "7" {
					t.Errorf("release build: exit %d, printed %q; want the stale byte 7\n%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("placement", func(t *testing.T) {
				plain := quarantineBuild(t, cli, qemu, target, quarantinePlacementSrc, nil)
				if plain.code != 0 || strings.TrimSpace(plain.stdout) != "32" {
					t.Fatalf("release build: exit %d, printed %q; want the head every time\n%s", plain.code, plain.stdout, plain.stderr)
				}
				hard := quarantineBuild(t, cli, qemu, target, quarantinePlacementSrc, []string{"-harden"})
				n, err := strconv.Atoi(strings.TrimSpace(hard.stdout))
				if hard.code != 0 || err != nil {
					t.Fatalf("-harden: exit %d, printed %q\n%s", hard.code, hard.stdout, hard.stderr)
				}
				if n >= 32 {
					t.Fatalf("-harden handed out the head on all 32 rounds; a random pick among eight does so with probability 8^-32")
				}
			})
			t.Run("guard-page", func(t *testing.T) {
				faulted := quarantineBuild(t, cli, qemu, target, quarantineGuardSrc, []string{"-harden"}, "63")
				if faulted.code == 0 || strings.Contains(faulted.stdout, "read ") {
					t.Fatalf("-harden: the byte after the 64th large block was readable: exit %d\n%s%s", faulted.code, faulted.stdout, faulted.stderr)
				}
				for _, which := range []string{"62", "64"} {
					ok := quarantineBuild(t, cli, qemu, target, quarantineGuardSrc, []string{"-harden"}, which)
					if ok.code != 0 || !strings.Contains(ok.stdout, "read ") {
						t.Fatalf("-harden: block %s: exit %d\n%s%s", which, ok.code, ok.stdout, ok.stderr)
					}
				}
				plain := quarantineBuild(t, cli, qemu, target, quarantineGuardSrc, nil, "63")
				if plain.code != 0 || !strings.Contains(plain.stdout, "read ") {
					t.Fatalf("release build: exit %d\n%s%s", plain.code, plain.stdout, plain.stderr)
				}
			})
			t.Run("string-blocks", func(t *testing.T) {
				for _, flags := range [][]string{{"-sanitize"}, {"-sanitize", "-quarantine", "1M"}, {"-harden"}} {
					r := quarantineBuild(t, cli, qemu, target, quarantineStringBlocksSrc, flags)
					if r.code != 0 || strings.TrimSpace(r.stdout) != "8630" {
						t.Fatalf("%v: exit %d, printed %q\n%s", flags, r.code, r.stdout, r.stderr)
					}
					if flags[0] != "-sanitize" {
						continue
					}
					summary := leakSummaryLine(r.stderr)
					var allocs, frees, live int64
					if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
						t.Fatalf("%v: parse %q: %v", flags, summary, err)
					}
					if allocs == 0 || allocs != frees || live != 0 {
						t.Errorf("%v: unbalanced census: %s", flags, summary)
					}
				}
			})
			t.Run("large-growth", func(t *testing.T) {
				for _, flags := range [][]string{{"-sanitize"}, {"-harden"}, nil} {
					r := quarantineBuild(t, cli, qemu, target, quarantineLargeGrowthSrc, flags)
					if r.code != 0 || strings.TrimSpace(r.stdout) != "300000 700000 44999850000 95" {
						t.Fatalf("%v: exit %d, printed %q\n%s", flags, r.code, r.stdout, r.stderr)
					}
					if len(flags) == 0 || flags[0] != "-sanitize" {
						continue
					}
					summary := leakSummaryLine(r.stderr)
					var allocs, frees, live int64
					if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
						t.Fatalf("%v: parse %q: %v", flags, summary, err)
					}
					if allocs == 0 || allocs != frees || live != 0 {
						t.Errorf("%v: unbalanced census: %s", flags, summary)
					}
				}
			})
			t.Run("large-churn", func(t *testing.T) {
				r := quarantineBuild(t, cli, qemu, target, quarantineLargeChurnSrc, []string{"-sanitize", "-quarantine", "4M"})
				lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
				if r.code != 0 || len(lines) != 2 || lines[0] != "209715200" {
					t.Fatalf("exit %d, printed %q\n%s", r.code, r.stdout, r.stderr)
				}
				bump, err := strconv.ParseInt(lines[1], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				if bump > 8<<20 {
					t.Errorf("the arena grew by %d bytes under a 4M quarantine; want the budget plus one block", bump)
				}
				summary := leakSummaryLine(r.stderr)
				var allocs, frees, live int64
				if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
					t.Fatalf("parse %q: %v", summary, err)
				}
				if allocs == 0 || allocs != frees || live != 0 {
					t.Errorf("unbalanced census: %s", summary)
				}
			})
		})
	}
}

func TestSelfHostQuarantineFlag(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte("function main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{[]string{"-quarantine", "1M"}, "needs -sanitize"},
		{[]string{"-sanitize", "-quarantine", "512K"}, "0 for no bound, or a size from 1M to 16G"},
		{[]string{"-sanitize", "-quarantine", "32G"}, "0 for no bound, or a size from 1M to 16G"},
		{[]string{"-sanitize", "-quarantine", "17179869185G"}, "0 for no bound, or a size from 1M to 16G"},
		{[]string{"-sanitize", "-quarantine", "lots"}, "0 for no bound, or a size from 1M to 16G"},
	} {
		args := append(append([]string{}, tc.flags...), "-target", "x86-64-linux", "-o", filepath.Join(t.TempDir(), "main"), src, cli.stdlib)
		cmd := runX86_64Bin(cli.runner, cli.bin, args...)
		cmd.Env = childEnv()
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Errorf("%v: err %v, want a refusal naming %q\n%s", tc.flags, err, tc.want, out)
		}
	}
}
