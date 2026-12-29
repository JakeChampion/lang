package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A rebuild of a matched value tests once that the value is unique. Each
// side of that test has its own code, so the reuse token is not tested again
// (ssa.split_tokens). bump of ssaBoxedCountProg is such a rebuild.
func TestSelfHostSSATokenSplit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(ssaBoxedCountProg), 0o644); err != nil {
		t.Fatal(err)
	}
	nullTest := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(cmpq \$0, %r|testq %r)`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+(cmp x[0-9]+, #0$|cbz x|cbnz x)`),
	}
	// A release ladder also compares the count with 1, but it branches when
	// the count is greater.
	unique := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+cmpl \$1, -8\(.*\n(?:\S+:\n)*\s+jne `),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+cmp w5, #1\n(?:\S+:\n)*\s+b\.ne `),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			bump := tailCallBody(t, string(asm), "bump")
			if got := len(unique[target].FindAllString(bump, -1)); got != 1 {
				t.Fatalf("bump has %d uniqueness tests, want 1:\n%s", got, bump)
			}
			if at := nullTest[target].FindString(bump); at != "" {
				t.Fatalf("bump tests a value against null (%q), so the reuse token is tested again:\n%s", at, bump)
			}
			if stderr, code := cli.exitOf(t, ssaBoxedCountProg, target); code != 55 {
				t.Fatalf("exit %d, want 55\n%s", code, stderr)
			}
		})
	}
}

// The split reuses a field load that holds above the uniqueness test, and
// moves a store that writes a field of the unique box back to itself to the
// shared side. ins of the red-black tree workload has both shapes. Before
// these two steps its register form held 22 loads of the color field and 13
// blocks that store the value field with no allocation. A block where a
// token meets the box of its allocation (ssatokenkeep) is not such a block:
// its allocation is on one side only.
func TestSelfHostSSATokenSplitReusesLoads(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src, err := filepath.Abs("../../../bench/perceus/fern/run_rbtree.fern")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "rbtree")
	cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-o", out, src, cli.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=rbtree__ins")
	msg, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	form := string(msg)
	if end := strings.Index(form, "\n}\n"); end >= 0 {
		form = form[:end]
	}
	colorLoads := len(regexp.MustCompile(`(?m) = ld_at v[0-9]+$`).FindAllString(form, -1))
	if strings.Contains(form, " = ld_at rc ") {
		t.Error("ins counts the payload-free Color field")
	}
	made := map[string]bool{}
	for _, m := range regexp.MustCompile(`(v\d+) = call __fern_alloc_reuse`).FindAllStringSubmatch(form, -1) {
		made[m[1]] = true
	}
	joined := regexp.MustCompile(`= phi v\d+ (v\d+)\n`)
	writeBacks := 0
	for _, block := range regexp.MustCompile(`\n  b\d+:\n`).Split(form, -1) {
		if !strings.Contains(block, "st_at 16 ") || strings.Contains(block, "__fern_alloc_reuse") || strings.Contains(block, "arr_box") {
			continue
		}
		join := false
		for _, m := range joined.FindAllStringSubmatch(block, -1) {
			join = join || made[m[1]]
		}
		if !join {
			writeBacks++
		}
	}
	if colorLoads == 0 || colorLoads > 17 {
		t.Errorf("ins loads the color field %d times, want 1 to 17", colorLoads)
	}
	if writeBacks > 8 {
		t.Errorf("%d blocks of ins store the value field with no allocation, want at most 8", writeBacks)
	}
}

// The memcpy of bump is between the uniqueness test and the first test of the
// reuse token.
const ssaTokenSplitMemcpyProg = `enum Tree { Node(Tree, i32, u8[], Tree), Leaf }

@noinline function bump(t: Tree, src: u8[], dst: u8[]): Tree {
  match (t) {
    Node(l, k, b, r) => {
      unsafe { __memcpy(dst as usize + 8 as usize, src as usize + 8 as usize, src.len()); }
      return Node(l, k + 1, b, r);
    },
    Leaf => { return Leaf; },
  }
}

@noinline function key(t: Tree): i32 {
  return match (t) { Node(_, k, _, _) => k, Leaf => 0 };
}

function main(): i32 {
  let src: u8[] = [1u8, 2u8, 3u8, 4u8];
  let dst = __alloc_u8(4);
  let t = Node(Leaf, 4, src, Leaf);
  let u = bump(bump(t, src, dst), src, dst);
  return key(t) * 10 + key(u) + dst[3] as i32;
}
`

// The split gives each side of the uniqueness test its own copy of the
// memcpy, and each copy has its own labels.
func TestSelfHostSSATokenSplitCopiesLabelledOps(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(ssaTokenSplitMemcpyProg), 0o644); err != nil {
		t.Fatal(err)
	}
	memcpy := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+call __fern_memcpy$`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\S+mcd:$`),
	}
	label := regexp.MustCompile(`(?m)^([.A-Za-z_][^ \n]*):$`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			bump := tailCallBody(t, string(asm), "bump")
			if got := len(memcpy[target].FindAllString(bump, -1)); got != 2 {
				t.Fatalf("bump has %d copies of the memcpy, want 2:\n%s", got, bump)
			}
			seen := map[string]bool{}
			for _, m := range label.FindAllStringSubmatch(string(asm), -1) {
				if seen[m[1]] {
					t.Fatalf("the label %s is defined twice", m[1])
				}
				seen[m[1]] = true
			}
			if stderr, code := cli.exitOf(t, ssaTokenSplitMemcpyProg, target); code != 50 {
				t.Fatalf("exit %d, want 50\n%s", code, stderr)
			}
		})
	}
}
