package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const uniqueLoopProgram = `import "std/process";
@noinline function grow(own out: u8[], n: i32): u8[] {
  let i: i32 = 0;
  while (i < n) {
    out = out.append((i * 3) as u8);
    if (i % 5 == 0) { out = out.append(255u8); }
    i = i + 1;
  }
  return out;
}
@noinline function lent(out: u8[], n: i32): u8[] {
  let o: u8[] = out;
  let i: i32 = 0;
  while (i < n) { o = o.append(i as u8); i = i + 1; }
  return o;
}
@noinline function put_head(out: u8[], value: i64): u8[] {
  let o: u8[] = out.append(128u8);
  let rest: i64 = value;
  while (rest >= 128i64) { o = o.append((rest & 127i64 | 128i64) as u8); rest = rest >> 7i64; }
  return o.append(rest as u8);
}
@noinline function grow_and_keep(out: u8[], n: i32): i32 {
  let first: u8[] = out;
  let i: i32 = 0;
  while (i < n) { out = out.append(i as u8); i = i + 1; }
  return out.len() + first.len();
}
@noinline function scale(own xs: i64[], n: i32): i64[] {
  let i: i32 = 0;
  while (i < n) {
    xs = xs.with(i, xs[i] * 3i64);
    if (i % 4 == 0) { xs = xs.with(0, xs[0] + 1i64); }
    i = i + 1;
  }
  return xs;
}
@noinline function shout(own names: string[], n: i32): string[] {
  let i: i32 = 0;
  while (i < n) { names = names.with(i, names[i] + "!"); i = i + 1; }
  return names;
}
struct Tally { xs: i64[], n: i32 }
@inline function bump(own t: Tally): Tally {
  let xs: i64[] = t.xs;
  let i: i32 = 0;
  while (i < t.n) { xs = xs.with(i, xs[i] + 1i64); i = i + 1; }
  return Tally { ...t, xs: xs };
}
@noinline function rounds(own t: Tally, k: i32): Tally {
  let r: i32 = 0;
  while (r < k) { t = bump(t); r = r + 1; }
  return t;
}
@noinline function peek(xs: i64[], i: i32): i64 { return xs[i]; }
@noinline function lend_loop(own xs: i64[], n: i32): i64[] {
  let i: i32 = 0;
  while (i < n) { xs = xs.with(i, peek(xs, i) * 2i64); i = i + 1; }
  return xs;
}
@noinline function inner(xs: i64[], i: i32): i64 { return xs[i]; }
@noinline function outer(xs: i64[], i: i32): i64 { return inner(xs, i) + 1i64; }
@noinline function lend_deep(own xs: i64[], n: i32): i64[] {
  let i: i32 = 0;
  while (i < n) { xs = xs.with(i, outer(xs, i) * 2i64); i = i + 1; }
  return xs;
}
@noinline function rescale(own xs: i64[], k: i32, n: i32): i64[] {
  let r: i32 = 0;
  while (r < k) {
    if (n > 0) {
      let i: i32 = 0;
      while (i < n) { xs = xs.with(i, xs[i] * 3i64); i = i + 1; }
    }
    r = r + 1;
  }
  return xs;
}
@noinline function stash(a: string[]): () { process.set_arguments(a); }
@noinline function pass(a: string[]): () { stash(a); }
@noinline function stash_loop(own names: string[], n: i32): string[] {
  let i: i32 = 0;
  while (i < n) { pass(names); names = names.with(i, names[i] + "?"); i = i + 1; }
  return names;
}
@noinline function hold(xs: i64[]): i64[] { return xs; }
@noinline function keep_loop(own xs: i64[], n: i32): i64 {
  let i: i32 = 0;
  let held: i64 = 0i64;
  while (i < n) { let h: i64[] = hold(xs); xs = xs.with(i, 7i64); held = held + h[i]; i = i + 1; }
  return held + xs[0];
}
@noinline function pair(own xs: i64[], a: i64, b: i64): i64[] { return xs.append(a).append(b); }
@noinline function exercise(): i32 {
  let base: u8[] = [1u8, 2u8, 3u8];
  let kept: u8[] = base;
  let grown: u8[] = grow(base, 10);
  if (kept.len() != 3 || kept[2] != 3u8) { return 1; }
  if (grown.len() != 15 || grown[3] != 0u8 || grown[4] != 255u8 || grown[14] != 27u8) { return 2; }
  let fresh: u8[] = grow([], 7);
  if (fresh.len() != 9 || fresh[8] != 18u8) { return 3; }
  let again: u8[] = grow(fresh, 0);
  if (again.len() != 9 || again[0] != 0u8) { return 4; }
  let shared: u8[] = lent(kept, 2);
  if (shared.len() != 5 || kept.len() != 3 || kept[0] != 1u8 || shared[4] != 1u8) { return 5; }
  if (grow_and_keep([9u8], 4) != 6) { return 6; }
  let heads: u8[] = [];
  let c0: i64 = __heap_alloc_count();
  for k in 0..1000 { heads = put_head(heads, (k * 50) as i64); }
  if (__heap_alloc_count() - c0 >= 50i64) { return 7; }
  if (heads.len() != 3669 || heads[0] != 128u8 || heads[3668] != 3u8) { return 8; }
  let nums: i64[] = [1i64, 2i64, 3i64, 4i64, 5i64];
  let kept_nums: i64[] = nums;
  let scaled: i64[] = scale(nums, 5);
  if (kept_nums[0] != 1i64 || kept_nums[4] != 5i64) { return 9; }
  if (scaled[0] != 5i64 || scaled[1] != 6i64 || scaled[4] != 15i64) { return 10; }
  let solo: i64[] = scale([1i64, 1i64], 2);
  if (solo[0] != 4i64 || solo[1] != 3i64) { return 11; }
  let names: string[] = ["a", "b"];
  let kept_names: string[] = names;
  let loud: string[] = shout(names, 2);
  if (kept_names[0] != "a" || kept_names[1] != "b" || loud[0] != "a!" || loud[1] != "b!") { return 12; }
  let alone: string[] = shout(["c"], 1);
  if (alone[0] != "c!") { return 13; }
  let counts: i64[] = [1i64, 2i64, 3i64];
  let kept_counts: i64[] = counts;
  let bumped: Tally = rounds(Tally { xs: counts, n: 3 }, 4);
  if (kept_counts[0] != 1i64 || kept_counts[2] != 3i64) { return 14; }
  if (bumped.xs[0] != 5i64 || bumped.xs[2] != 7i64) { return 15; }
  let ds: i64[] = [1i64, 2i64, 3i64];
  let kept_ds: i64[] = ds;
  let doubled: i64[] = lend_loop(ds, 3);
  if (kept_ds[1] != 2i64 || doubled[0] != 2i64 || doubled[2] != 6i64) { return 16; }
  if (lend_loop([5i64], 1)[0] != 10i64) { return 17; }
  if (keep_loop([1i64, 2i64, 3i64], 3) != 13i64) { return 18; }
  let es: i64[] = [1i64, 2i64, 3i64];
  let kept_es: i64[] = es;
  let deep: i64[] = lend_deep(es, 3);
  if (kept_es[1] != 2i64 || deep[0] != 4i64 || deep[2] != 8i64) { return 19; }
  let stashed: string[] = stash_loop(["a", "b"], 2);
  if (stashed[0] != "a?" || stashed[1] != "b?") { return 20; }
  if (process.arguments().len() != 2 || process.arguments()[0] != "a?" || process.arguments()[1] != "b") { return 21; }
  let rs: i64[] = [1i64, 2i64];
  let kept_rs: i64[] = rs;
  let tripled: i64[] = rescale(rs, 2, 2);
  if (kept_rs[0] != 1i64 || kept_rs[1] != 2i64 || tripled[0] != 9i64 || tripled[1] != 18i64) { return 22; }
  if (rescale([4i64], 3, 0)[0] != 4i64) { return 23; }
  let ps: i64[] = [1i64];
  let kept_ps: i64[] = ps;
  let paired: i64[] = pair(ps, 2i64, 3i64);
  if (kept_ps.len() != 1 || paired.len() != 3 || paired[1] != 2i64 || paired[2] != 3i64) { return 24; }
  if (pair([], 4i64, 5i64)[1] != 5i64) { return 25; }
  return 0;
}
function main(): i32 {
  let result = exercise();
  if (result != 0) { return result; }
  print("ok"); return 0;
}
`

// uniqueLoopLoad is the element load of the inner loop of rounds.
var uniqueLoopLoad = regexp.MustCompile(`movq 8\(%r\w+,%r\w+,8\), %r\w+`)

// A loop that writes an array it owns checks the count once before the loop,
// not at each push or with, and a shared array is copied, not written. That
// includes an array that an outer loop carries, as in rounds, where the
// inlined bump reads it from the loop's struct, and an array that the loop
// lends to a call that keeps no reference, as in lend_loop and lend_deep
// (#15929). A callee that gives the array to set_args, as pass does through
// stash, keeps a reference, so stash_loop tests the count after the call. A loop
// over a borrowed array, or over a push onto one, keeps the push's own check,
// which writes a sole borrowed array in place. A callee that can return the
// array, as hold can, leaves the check after the call. A push onto the result
// of a push that took its receiver needs no check, as in pair.
func TestSelfHostUniqueLoop(t *testing.T) {
	runSemanticProgram(t, "unique-loop", uniqueLoopProgram,
		[]string{"grow", "lent", "put_head", "grow_and_keep", "scale", "shout", "rounds", "lend_loop", "lend_deep", "rescale", "stash_loop", "keep_loop", "pair", "exercise"}, semInlineWants("ok\n"))

	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "unique_loop.fern")
	if err := os.WriteFile(src, []byte(uniqueLoopProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "x86.s")
	if out, err := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", path, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, out)
	}
	asm, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	grow := condBranchBody(t, string(asm), "grow")
	if n := strings.Count(grow, "_uq"); n != 3 {
		t.Errorf("grow has %d count-test labels, want the 3 of the one check before its loop:\n%s", n, grow)
	}
	if !strings.Contains(grow, "call __fn___fern_bytes_owned") {
		t.Errorf("grow does not copy a shared array before its loop:\n%s", grow)
	}
	for _, fn := range []string{"scale", "shout", "lend_loop", "lend_deep", "rescale"} {
		body := condBranchBody(t, string(asm), fn)
		if n := strings.Count(body, "_uq"); n != 3 {
			t.Errorf("%s has %d count-test labels, want the 3 of the one check before its loop:\n%s", fn, n, body)
		}
		if !strings.Contains(body, "call __fn___fern_arr_slice") {
			t.Errorf("%s does not copy a shared array before its loop:\n%s", fn, body)
		}
	}
	// rounds also tests its struct when it takes the array out and puts it
	// back, so its count is not 3. Its inner loop must test nothing.
	rounds := condBranchBody(t, string(asm), "rounds")
	if !strings.Contains(rounds, "call __fn___fern_arr_slice") {
		t.Errorf("rounds does not copy a shared array before its loop:\n%s", rounds)
	}
	for _, block := range strings.Split(rounds, ":\n") {
		if uniqueLoopLoad.MatchString(block) && strings.Contains(block, "cmpl $1, -8(") {
			t.Errorf("the inner loop of rounds tests the count of its array:\n%s", block)
		}
	}
	if lend := condBranchBody(t, string(asm), "lend_loop"); !strings.Contains(lend, "call __fn_peek") {
		t.Errorf("lend_loop does not lend its array to peek:\n%s", lend)
	}
	if deep := condBranchBody(t, string(asm), "lend_deep"); !strings.Contains(deep, "call __fn_outer") {
		t.Errorf("lend_deep does not lend its array to outer:\n%s", deep)
	}
	stash := condBranchBody(t, string(asm), "stash_loop")
	if at := strings.Index(stash, "call __fn_pass"); at < 0 || !strings.Contains(stash[at:], "_uq") {
		t.Errorf("stash_loop does not test the count of its array after pass, which keeps it through set_args:\n%s", stash)
	}
	keep := condBranchBody(t, string(asm), "keep_loop")
	if at := strings.Index(keep, "call __fn_hold"); at < 0 || !strings.Contains(keep[at:], "_uq") {
		t.Errorf("keep_loop does not test the count of its array after hold, which can return it:\n%s", keep)
	}
	if lent := condBranchBody(t, string(asm), "lent"); strings.Contains(lent, "__fern_bytes_owned") {
		t.Errorf("lent copies the array it borrows before its loop:\n%s", lent)
	}
	if head := condBranchBody(t, string(asm), "put_head"); strings.Contains(head, "__fern_bytes_owned") {
		t.Errorf("put_head copies the array its first push wrote in place before its loop:\n%s", head)
	}
	if pair := condBranchBody(t, string(asm), "pair"); strings.Count(pair, "_uq") != 3 {
		t.Errorf("pair has %d count-test labels, want the 3 of the first push: the second push takes the sole result of the first:\n%s", strings.Count(pair, "_uq"), pair)
	}
	kept := condBranchBody(t, string(asm), "grow_and_keep")
	if strings.Contains(kept, "__fern_bytes_owned") {
		t.Errorf("grow_and_keep reads its array after the loop, so it must not take a copy first:\n%s", kept)
	}
}
