package e2ecompiler

import (
	"regexp"
	"strings"
	"testing"
)

// update takes three fields of h, runs a loop, and then takes the four other
// fields where h dies. The death frees the four. The three fields that it
// does not free are dropped inline, because the drop helper would test all
// seven again. Where the first uniqueness read found h unique, the three
// slots are null, and the death does not read them. update_pair gets h
// shared at the first read and unique at the death, so the death drops the
// three fields that the first read retained.
const freedRestSrc = `struct Hash {
  head: i32[],
  prev: i32[],
  hashval: i32[],
  val: i32,
  head2: i32[],
  prev2: i32[],
  hashval2: i32[],
  val2: i32,
  same: i32[],
}

@noinline
function update(own h: Hash, data: u8[], pos: i32, end: i32): Hash {
  let hpos = pos & 63;
  let c = if (pos + 3 <= end) { data[pos + 2] as i32 } else { 0 };
  let val = (h.val << 2 ^ c) & 63;
  let head = h.head;
  let prev = h.prev;
  let hashval = h.hashval.with(hpos, val);
  let hv = head[val];
  prev = prev.with(hpos, if (hv != -1 && hashval[hv] == val) { hv } else { hpos });
  head = head.with(val, hpos);
  let same = h.same;
  let amount = 0;
  let before = same[pos - 1 & 63];
  if (before > 1) {
    amount = before - 1;
  }
  let first = data[pos];
  while (pos + amount + 1 < end && first == data[pos + amount + 1] && amount < 60) {
    amount += 1;
  }
  same = same.with(hpos, amount);
  let val2 = amount - 3 & 63 ^ val;
  let head2 = h.head2;
  let prev2 = h.prev2;
  let hashval2 = h.hashval2.with(hpos, val2);
  let hv2 = head2[val2];
  prev2 = prev2.with(hpos, if (hv2 != -1 && hashval2[hv2] == val2) { hv2 } else { hpos });
  head2 = head2.with(val2, hpos);
  return Hash { head: head, prev: prev, hashval: hashval, val: val, head2: head2, prev2: prev2, hashval2: hashval2, val2: val2, same: same };
}

@noinline
function update_pair(own h: Hash, own o: Hash, data: u8[], pos: i32, end: i32): Hash {
  let hpos = pos & 63;
  let c = if (pos + 3 <= end) { data[pos + 2] as i32 } else { 0 };
  let val = (h.val << 2 ^ c) & 63;
  let head = h.head;
  let prev = h.prev;
  let hashval = h.hashval.with(hpos, val);
  let hv = head[val];
  prev = prev.with(hpos, if (hv != -1 && hashval[hv] == val) { hv } else { hpos });
  head = head.with(val, hpos);
  let same = h.same;
  let amount = 0;
  let before = same[pos - 1 & 63];
  if (before > 1) {
    amount = before - 1;
  }
  let first = data[pos];
  while (pos + amount + 1 < end && first == data[pos + amount + 1] && amount < 60) {
    amount += 1;
  }
  let extra = o.val2;
  same = same.with(hpos, amount + extra * 0);
  let val2 = amount - 3 & 63 ^ val;
  let head2 = h.head2;
  let prev2 = h.prev2;
  let hashval2 = h.hashval2.with(hpos, val2);
  let hv2 = head2[val2];
  prev2 = prev2.with(hpos, if (hv2 != -1 && hashval2[hv2] == val2) { hv2 } else { hpos });
  head2 = head2.with(val2, hpos);
  return Hash { head: head, prev: prev, hashval: hashval, val: val, head2: head2, prev2: prev2, hashval2: hashval2, val2: val2, same: same };
}

function minus_one(n: i32): i32[] {
  let out = __alloc_i32(n);
  for i in 0..n {
    out = out.with(i, -1);
  }
  return out;
}

function fresh(): Hash {
  return Hash { head: minus_one(64), prev: __alloc_i32(64), hashval: minus_one(64), val: 0, head2: minus_one(64), prev2: __alloc_i32(64), hashval2: minus_one(64), val2: 0, same: __alloc_i32(64) };
}

function total(h: Hash): i32 {
  let s = h.val * 3 + h.val2;
  for i in 0..64 {
    s = s * 31 + h.head[i] + h.prev[i] * 2 + h.hashval[i] * 3 + h.head2[i] * 5 + h.prev2[i] * 7 + h.hashval2[i] * 11 + h.same[i] * 13 & 16777215;
  }
  return s;
}

function main(): i32 {
  let data = __alloc_u8(200);
  for i in 0..200 {
    data = data.with(i, if (i % 17 < 9) { 7 } else { i * 13 & 255 } as u8);
  }
  let h = fresh();
  for i in 1..190 {
    h = update(h, data, i, 200);
  }
  let kept = h;
  let next = update(h, data, 190, 200);
  let bad = 0;
  if (total(kept) != 9060545) {
    bad += 1;
  }
  if (total(next) != 10667416) {
    bad += 2;
  }
  let a = fresh();
  let b = a;
  let c = update_pair(a, b, data, 5, 200);
  if (total(c) != 13162500) {
    bad += 4;
  }
  return bad;
}`

const freedRestExit = "exit = %d, want 0 (bit 1: the updates of a unique record, 2: the update of a shared one, 4: a record shared at the first read and unique at the death)"

// verdict matches the test of the first read's local before the death's drop.
func freedRestShape(t *testing.T, body string, verdict *regexp.Regexp) {
	t.Helper()
	if strings.Contains(body, "__sem_drop_Hash") {
		t.Errorf("update: the death of h calls the drop helper, which tests the four freed fields again:\n%s", body)
	}
	if !verdict.MatchString(body) {
		t.Errorf("update: the death of h does not test the first uniqueness read, so it reads the three cleared slots again:\n%s", body)
	}
}

func TestSelfHostFreedRestX86_64(t *testing.T) {
	emit, run := x86ShapeHarness(t)
	asm := emit(t, freedRestSrc)
	freedRestShape(t, fnText(t, asm, "update"), regexp.MustCompile(`cmpq \$0, -\d+\(%rbp\)\n\s+jne `))
	if got := run(t, "freedrest", asm); got != 0 {
		t.Errorf(freedRestExit, got)
	}
	cli := newStrictCLI(t)
	bin := buildBin(t, cli.gcc, t.TempDir(), "census", cli.emit(t, "x86-64-linux", freedRestSrc, "FERN_LEAKCHECK=1"))
	stderr, exit := runWithStdin(t, cli.runner, bin, nil)
	if exit != 0 {
		t.Fatalf("census run: exit %d, want 0\n%s", exit, stderr)
	}
	assertBalancedCensus(t, stderr)
}

func TestSelfHostFreedRestArm64(t *testing.T) {
	emit, run := arm64ShapeHarness(t)
	asm := emit(t, freedRestSrc)
	freedRestShape(t, fnText(t, asm, "update"), regexp.MustCompile(`ldr (x\d+), \[sp, #\d+\]\n\s+cbnz \1,`))
	if got := run(t, "freedrest", asm); got != 0 {
		t.Errorf(freedRestExit, got)
	}
}

func TestSelfHostFreedRestWasm(t *testing.T) {
	cli := newStrictCLI(t)
	if code, out := runWasm(t, cli.emit(t, "wasm32-wasi", freedRestSrc)); code != 0 {
		t.Fatalf("wasm: exit %d, stdout %q; want 0", code, out)
	}
}
