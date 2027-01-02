package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var guardBoundsCases = []struct {
	name string
	src  string
}{
	{"guard_and", `function pick(xs: i32[], k: i32): i32 {
    if (k >= 0 && k < xs.len()) { return xs[k]; }
    return 10;
}
function main(): i32 { let xs: i32[] = [3, 5, 7]; return pick(xs, 2) + pick(xs, 0) + pick(xs, 5) + pick(xs, 0 - 1); }`},
	{"guard_or_early_return", `function pick(xs: i32[], k: i32): i32 {
    if (k < 0 || k >= xs.len()) { return 1; }
    return xs[k];
}
function main(): i32 { let xs: i32[] = [3, 5, 7]; return pick(xs, 1) + pick(xs, 3) + pick(xs, 0 - 4); }`},
	{"last_element", `function last(xs: i32[]): i32 {
    if (xs.len() < 1) { return 50; }
    return xs[xs.len() - 1];
}
function main(): i32 { let e: i32[] = []; return last([4, 9, 21]) + last(e); }`},
	{"string_byte", `function at(s: string, k: i32): i32 {
    if (k < 0 || k >= s.len()) { return 0; }
    return s[k] as i32;
}
function main(): i32 { return at("abc", 1) - at("abc", 9) - 90; }`},
	{"descending_scan", `function find(xs: i32[], n: i32): i32 {
    let i: i32 = xs.len() - 1;
    while (i >= 0) { if (xs[i] == n) { return i; } i = i - 1; }
    return 0 - 1;
}
function main(): i32 { let xs: i32[] = [4, 8, 4, 2]; return find(xs, 4) * 10 + find(xs, 2) + find(xs, 7) + 1; }`},
	{"field_descending_scan", `struct Scope { names: string[] }
function index_of(s: Scope, name: string): i32 {
    let i: i32 = s.names.len() - 1;
    while (i >= 0) { if (s.names[i] == name) { return i; } i = i - 1; }
    return 0 - 1;
}
function main(): i32 { let s: Scope = Scope { names: ["a", "b", "a"] }; return index_of(s, "a") * 10 + index_of(s, "b") + index_of(s, "z"); }`},
	{"field_guard", `struct Op { imm: i32 }
function slot(slots: i32[], op: Op): i32 {
    if (op.imm < 0 || op.imm >= slots.len()) { return 0; }
    return slots[op.imm];
}
function main(): i32 { let s: i32[] = [11, 22, 33]; return slot(s, Op { imm: 2 }) + slot(s, Op { imm: 3 }) + slot(s, Op { imm: 0 - 1 }); }`},
	{"stepped_loop", `function total(xs: i32[]): i32 {
    let t: i32 = 0;
    let i: i32 = 0;
    while (true) {
        if (i >= xs.len()) { break; }
        t = t + xs[i];
        i = i + 1;
    }
    return t;
}
function main(): i32 { return total([1, 2, 3, 4, 5]); }`},
	{"constant_into_literal", `@noinline function coef(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[0] + c[3] * k; }
function main(): i32 { return coef(2); }`},
	{"masked_into_literal", `@noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k & 3]; }
function main(): i32 { return look(6) + look(0 - 1) * 10; }`},
	{"scan_set_result", `@noinline function after(s: string, i: i32): i32 {
    let tabs: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8];
    let j: i32 = __scan_set(s, i, tabs);
    if (j < s.len()) { return s[j] as i32; }
    return 7;
}
function main(): i32 { return after("ab\tc", 0) + after("abc", 1) * 2 + after("x", 5) * 3 + after("\t", 0 - 4); }`},
	{"alloc_fill_and_sum", `function fill(n: i32): i32 {
    let xs: i32[] = __alloc_i32(n);
    let i: i32 = 0;
    while (i < n) { xs = xs.with(i, i * 2); i = i + 1; }
    let s: i32 = 0;
    i = 0;
    while (i < n) { s = s + xs[i]; i = i + 1; }
    return s;
}
function main(): i32 { return fill(5) + fill(0); }`},
	{"alloc_sized_by_field", `struct F { nvals: i32 }
function fill(f: F): i32 {
    let lo: i32[] = __alloc_i32(f.nvals);
    let i: i32 = 0;
    while (i < f.nvals) { lo = lo.with(i, 7); i = i + 1; }
    i = 0;
    let t: i32 = 0;
    while (i < f.nvals) { t = t + lo[i]; i = i + 1; }
    return t;
}
function main(): i32 { return fill(F { nvals: 4 }); }`},
	{"alloc_nested_row", `function rows(nb: i32, words: i32): i32 {
    let row: i64[] = __alloc_i64(words);
    let bi: i32 = 0;
    while (bi < nb) {
        let w: i32 = 0;
        while (w < words) { row = row.with(w, row[w] + 1i64); w = w + 1; }
        bi = bi + 1;
    }
    let acc: i64 = 0;
    let k: i32 = 0;
    while (k < words) { acc = acc + row[k]; k = k + 1; }
    return acc as i32;
}
function main(): i32 { return rows(2, 3) + rows(0, 2) + rows(3, 0); }`},
	{"alloc_bool_marks", `function count(xs: i32[]): i32 {
    let marks: bool[] = __alloc_bool(xs.len());
    let i: i32 = 0;
    while (i < xs.len()) { marks = marks.with(i, xs[i] > 0); i = i + 1; }
    let c: i32 = 0;
    i = 0;
    while (i < xs.len()) { if (marks[i]) { c = c + 1; } i = i + 1; }
    return c;
}
function main(): i32 { return count([1, 0 - 1, 2, 5]); }`},
	{"grouped_view_reads", `function word(bs: [u8], off: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 + bs[off + 2] as i32 + bs[off + 3] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 1) + word(xs, 0); }`},
	{"grouped_array_reads", `function sum3(xs: i32[], k: i32): i32 { return xs[k + 2] + xs[k] * 0 + xs[k + 1]; }
function main(): i32 { let xs: i32[] = [4, 5, 6, 7]; return sum3(xs, 0) + sum3(xs, 1); }`},
	{"grouped_constant_reads", `function head(xs: u8[]): i32 { return xs[3] as i32 + xs[1] as i32 * 2 + xs[2] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4]; return head(xs); }`},
	{"grouped_negative_offset_in_range", `function around(xs: i32[], k: i32): i32 { return xs[k + 1] + xs[k + 0 - 1] * 3 + xs[k]; }
function main(): i32 { return around([1, 2, 3], 1); }`},
	{"grouped_string_reads", `function word(s: string, off: i32): i32 { return s[off] as i32 + s[off + 1] as i32 * 3 + s[off + 2] as i32 + s[off + 3] as i32 * 5; }
function main(): i32 { return (word("abcde", 1) + word("abcde", 0)) % 101; }`},
	{"grouped_string_word", `function word(s: string, o: i32): u32 { return s[o + 2] as u32 << 16 | s[o] as u32 | s[o + 3] as u32 << 24 | s[o + 1] as u32 << 8; }
function wide(s: string, o: i32): u64 { return s[o] as u64 << 56 | s[o + 1] as u64 << 48 | s[o + 2] as u64 << 40 | s[o + 3] as u64 << 32 | s[o + 4] as u64 << 24 | s[o + 5] as u64 << 16 | s[o + 6] as u64 << 8 | s[o + 7] as u64; }
function main(): i32 { let s: string = "the quick brown fox"; return ((word(s, 3) ^ word(s, 15) ^ (wide(s, 9) >> 21u64) as u32 ^ wide(slice_unchecked(s, 2, 12), 1) as u32) & 63u32) as i32; }`},
	{"grouped_view_word", `function word(v: str, o: i32): u32 { return v[o] as u32 | v[o + 1] as u32 << 8 | v[o + 2] as u32 << 16 | v[o + 3] as u32 << 24; }
function main(): i32 { let s: string = "the quick brown fox"; let v: str = slice_unchecked(s, 4, 15); return ((word(v, 2) ^ word(slice_unchecked(s, 1, 9), 3)) & 63u32) as i32; }`},
	{"grouped_nested_offset", `@inline function le32(bs: [u8], at: i32): u32 { return bs[at] as u32 | bs[at + 1] as u32 << 8 | bs[at + 2] as u32 << 16 | bs[at + 3] as u32 << 24; }
function mix(bs: [u8]): u32 { let t: u32 = 0; let i: i32 = 0; let last: i32 = bs.len() - 8; while (i <= last) { t = t ^ le32(bs, i + 4); i = i + 3; } return t; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14]; return (mix(xs) & 63u32) as i32; }`},
	{"written_param_guard", `function put(own out: u8[], k: i32): u8[] { let n: i32 = 0; let room: i32 = out.len() - 4; while (n <= room && n < k) { out = out.with(n, 1u8); out = out.with(n + 3, 2u8); n = n + 1; } return out; }
function main(): i32 { let xs: u8[] = [0, 0, 0, 0, 0, 0, 0, 0]; let ys: u8[] = put(xs, 100); return ys[0] as i32 + ys[7] as i32 * 3 + ys.len(); }`},
	{"grouped_sum_in_range", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 3, 2) - 5 - 6 * 256; }`},
	{"bytes_far_apart", `@noinline function half(b: u8[], x: i32): u16 { return b[x + -2147483647] as u16 | b[x + 2147483647] as u16 << 8; }
@noinline function word(b: u8[], x: i32): u32 { return b[x + -2147483647] as u32 | b[x + 2147483647] as u32 << 8; }
@noinline function put(b: u8[], x: i32, v: u16): u8[] { return b.with(x + -2147483647, v as u8).with(x + 2147483647, (v >> 8) as u8); }
function main(): i32 { let b: u8[] = [1, 2, 3, 4, 5]; let c = put(b, -2147483647, 1027); return half(b, -2147483647) as i32 - 256 + word(b, -2147483647) as i32 - 256 + c[0] as i32 * 10 + c[2] as i32; }`},
	{"grouped_index_in_steps", `@noinline function steps(bs: [u8], at: i32): i32 { let a = at + 1; let c = a + 1; return bs[at] as i32 + bs[a] as i32 * 2 + bs[a + 1] as i32 * 3 + bs[c + 1] as i32 * 5; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return steps(xs, 0) + steps(xs, 1); }`},
	{"grouped_checks_of_inlined_reads", `@inline function next(b: [u8], at: i32): i32 { return b[at] as i32 + b[at + 2] as i32; } @inline function be(b: [u8], at: i32): i32 { return b[at] as i32 << 24 | b[at + 1] as i32 << 16 | b[at + 2] as i32 << 8 | b[at + 3] as i32; } @noinline function both(b: [u8], at: i32): i32 { return b[at] as i32 + next(b, at + 1) + be(b, at + 2) + next(b, at + 4); }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7, 8]; return (both(xs, 0) + both(xs, 1)) & 63; }`},
	{"grouped_constant_checks_of_inlined_reads", `@inline function head(b: [u8]): i32 { return b[0] as i32 + b[2] as i32; } @noinline function both(b: [u8]): i32 { return head(b) + head(b) * 2 + b[4] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return both(xs); }`},
	{"grouped_base_read_again", `@noinline function word(bs: u8[], at: i32): i32 { let v = bs[at] as i32 | (bs[at + 1] as i32) << 8; return v + at * 1000 + bs[at + 2] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return word(xs, 1) - 2 - 3 * 256 - 1000 - 4; }`},
	{"masked_by_length", `struct Ix { head: i32[] }
function chain(ix: Ix, h: i32): i32 {
    if (ix.head.len() == 0) { return 0 - 1; }
    return ix.head[h & (ix.head.len() - 1)];
}
function main(): i32 { let ix: Ix = Ix { head: [5, 6, 7, 8] }; return chain(ix, 6) + chain(ix, 0 - 3) * 2 + chain(Ix { head: [] }, 3) + chain(Ix { head: [4, 9, 2] }, 7) * 3; }`},
}

var guardBoundsTwins = []struct{ name, proven, unproven string }{
	{"guard_and",
		`@noinline function pick(xs: i32[], k: i32): i32 { if (k >= 0 && k < xs.len()) { return xs[k]; } return 9; } function main(): i32 { return pick([1, 2, 3], 1); }`,
		`@noinline function pick(xs: i32[], k: i32): i32 { if (k >= 0 && k < 3) { return xs[k]; } return 9; } function main(): i32 { return pick([1, 2, 3], 1) + pick([1, 2, 3], 5) * 0; }`},
	{"last_element",
		`function last(xs: i32[]): i32 { if (xs.len() < 1) { return 9; } return xs[xs.len() - 1]; } function main(): i32 { return last([1, 2, 3]); }`,
		`function last(xs: i32[]): i32 { if (xs.len() < 0) { return 9; } return xs[xs.len() - 1]; } function main(): i32 { return last([1, 2, 3]); }`},
	{"descending_scan",
		`@noinline function find(xs: i32[], n: i32): i32 { let i: i32 = xs.len() - 1; while (i >= 0) { if (xs[i] == n) { return i; } i = i - 1; } return 0; } function main(): i32 { return find([5, 6, 7], 6); }`,
		`@noinline function find(xs: i32[], n: i32): i32 { let i: i32 = 2; while (i >= 0) { if (xs[i] == n) { return i; } i = i - 1; } return 0; } function main(): i32 { let xs: i32[] = []; for v in [5, 6, 7] { xs = xs.append(v); } return find(xs, 6); }`},
	{"field_guard",
		`struct Op { imm: i32 } @noinline function slot(s: i32[], op: Op): i32 { if (op.imm < 0 || op.imm >= s.len()) { return 0; } return s[op.imm]; } function main(): i32 { return slot([4, 5], Op { imm: 1 }); }`,
		`struct Op { imm: i32 } @noinline function slot(s: i32[], op: Op): i32 { if (op.imm < 0 || op.imm >= 2) { return 0; } return s[op.imm]; } function main(): i32 { return slot([4, 5], Op { imm: 1 }) + slot([4, 5], Op { imm: 5 }) * 0; }`},
	{"masked_into_literal",
		`@noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k & 3]; } function main(): i32 { return look(5); }`,
		`@noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k % 4]; } function main(): i32 { return look(5); }`},
	{"masked_by_constant_expression",
		`const M: i32 = 4; @noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k & M - 1]; } function main(): i32 { return look(4); }`,
		`const M: i32 = 4; @noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k & M]; } function main(): i32 { return look(3) + look(8) * 0; }`},
	{"constant_into_literal",
		`@noinline function coef(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[3] * k; } function main(): i32 { return coef(2); }`,
		`@noinline function coef(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k + 1] * k; } function main(): i32 { return coef(2) + coef(0 - 1) * 0; }`},
	{"scan_set_result",
		`@noinline function after(s: string, i: i32): i32 { let tabs: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8]; let j: i32 = __scan_set(s, i, tabs); if (j < s.len()) { return s[j] as i32; } return 7; } function main(): i32 { return after("ab\tc", 0); }`,
		`@noinline function after(s: string, i: i32): i32 { let j: i32 = i + 2; if (j < s.len()) { return s[j] as i32; } return 7; } function main(): i32 { return after("ab\tc", 0) + after("ab\tc", 0 - 2) * 0; }`},
	{"alloc_fill_and_sum",
		`@noinline function fill(n: i32): i32 { let xs: i32[] = __alloc_i32(n); let i: i32 = 0; while (i < n) { xs = xs.with(i, i * 2); i = i + 1; } let s: i32 = 0; i = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; } function main(): i32 { return fill(5); }`,
		`@noinline function fill(n: i32): i32 { let xs: i32[] = __alloc_i32(n); let i: i32 = 0; while (i < 5) { xs = xs.with(i, i * 2); i = i + 1; } let s: i32 = 0; i = 0; while (i < 5) { s = s + xs[i]; i = i + 1; } return s; } function main(): i32 { return fill(5); }`},
	{"alloc_through_call",
		`@noinline function touch(own xs: i64[]): i64[] { return xs; } @noinline function rows(nb: i32, words: i32): i32 { let row: i64[] = __alloc_i64(words); let bi: i32 = 0; while (bi < nb) { let w: i32 = 0; while (w < words) { row = row.with(w, row[w] + 1i64); w = w + 1; } bi = bi + 1; } return row.len(); } function main(): i32 { return rows(2, 3); }`,
		`@noinline function touch(own xs: i64[]): i64[] { return xs; } @noinline function rows(nb: i32, words: i32): i32 { let row: i64[] = __alloc_i64(words); let bi: i32 = 0; while (bi < nb) { let w: i32 = 0; while (w < words) { row = row.with(w, row[w] + 1i64); w = w + 1; } row = touch(row); bi = bi + 1; } return row.len(); } function main(): i32 { return rows(2, 3); }`},
	{"grouped_scrambled_reads",
		`@noinline function word(bs: u8[], off: i32, d: i32): i32 { return bs[off + 3] as i32 + bs[off] as i32 + bs[off + 2] as i32 + bs[off + 1] as i32 + 10 / d; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4]; return word(xs, 0, 5); }`,
		`@noinline function word(bs: u8[], off: i32, d: i32): i32 { return bs[off + 3] as i32 + bs[off] as i32 / d + bs[off + 2] as i32 / d + bs[off + 1] as i32; } function main(): i32 { let xs: u8[] = []; for v in [1u8, 2u8, 3u8, 4u8] { xs = xs.append(v); } return word(xs, 0, 1) + 2; }`},
	{"grouped_constant_reads",
		`@noinline function head(xs: u8[], d: i32): i32 { return xs[3] as i32 + xs[1] as i32 + xs[2] as i32 + 10 / d; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4]; return head(xs, 5); }`,
		`@noinline function head(xs: u8[], d: i32): i32 { return xs[3] as i32 + xs[1] as i32 / d + xs[2] as i32; } function main(): i32 { let xs: u8[] = []; for v in [1u8, 2u8, 3u8, 4u8] { xs = xs.append(v); } return head(xs, 1) + 2; }`},
	{"grouped_string_reads",
		`function word(s: string, off: i32, d: i32): i32 { return s[off + 3] as i32 + s[off] as i32 + s[off + 2] as i32 + s[off + 1] as i32 + 10 / d; } function main(): i32 { return word("abcd", 0, 5); }`,
		`function word(s: string, off: i32, d: i32): i32 { return s[off + 3] as i32 + s[off] as i32 / d + s[off + 2] as i32 / d + s[off + 1] as i32; } function main(): i32 { return word("abcd", 0, 1) + 2; }`},
	{"grouped_reads",
		`function word(bs: [u8], off: i32, d: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 + bs[off + 2] as i32 + bs[off + 3] as i32 + 10 / d; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4]; return word(xs, 0, 5); }`,
		`function word(bs: [u8], off: i32, d: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 / d + bs[off + 2] as i32 / d + bs[off + 3] as i32; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4]; return word(xs, 0, 1) + 2; }`},
	{"grouped_nested_offset",
		`@inline function le32(bs: [u8], at: i32): u32 { return bs[at] as u32 | bs[at + 1] as u32 << 8 | bs[at + 2] as u32 << 16 | bs[at + 3] as u32 << 24; } @noinline function mix(bs: [u8]): u32 { let t: u32 = 0; let i: i32 = 0; let last: i32 = bs.len() - 8; while (i <= last) { t = t ^ le32(bs, i + 4); i = i + 3; } return t; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7, 8, 9]; return (mix(xs) & 63u32) as i32; }`,
		`@inline function le32(bs: [u8], at: i32): u32 { return bs[at] as u32 | bs[at + 1] as u32 << 8 | bs[at + 2] as u32 << 16 | bs[at + 3] as u32 << 24; } @noinline function mix(bs: [u8]): u32 { let t: u32 = 0; let i: i32 = 0; let last: i32 = bs.len() - 7; while (i <= last) { t = t ^ le32(bs, i + 4); i = i + 3; } return t; } function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7, 8, 9]; return (mix(xs) & 63u32) as i32; }`},
	{"guard_on_a_sum_and_a_sum_of_it",
		`function word(b: [u8], at: i32): i32 { return b[at] as i32 + b[at + 1] as i32 * 2 + b[at + 2] as i32 * 3 + b[at + 3] as i32 * 5; } function read(b: [u8], at: i32): i32 { if (at < 0 || b.len() < 4 || at > b.len() - 4) { return 0; } return word(b, at); } @noinline function next(b: [u8], at: i32): i32 { return read(b, at + 1); } function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return next(xs, 0); }`,
		`function word(b: [u8], at: i32): i32 { return b[at] as i32 + b[at + 1] as i32 * 2 + b[at + 2] as i32 * 3 + b[at + 3] as i32 * 5; } function read(b: [u8], at: i32): i32 { if (at < 0 || b.len() < 4 || at > b.len() - 3) { return 0; } return word(b, at); } @noinline function next(b: [u8], at: i32): i32 { return read(b, at + 1); } function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return next(xs, 0); }`},
	{"grouped_writes",
		`@noinline function put4(xs: i32[], at: i32, d: i32): i32[] { return xs.with(at, 1).with(at + 1, 2).with(at + 2, 3).with(at + 3, 4); } function main(): i32 { let xs: i32[] = __alloc_i32(8); let ys: i32[] = put4(xs, 4, 1); return ys[4] + ys[5] * 3 + ys[6] * 9 + ys[7] * 2 + xs[5]; }`,
		`@noinline function put4(xs: i32[], at: i32, d: i32): i32[] { return xs.with(at, 1 / d).with(at + 1, 2 / d).with(at + 2, 3 / d).with(at + 3, 4 / d); } function main(): i32 { let xs: i32[] = []; for v in 0..8 { xs = xs.append(v * 0); } let ys: i32[] = put4(xs, 4, 1); return ys[4] + ys[5] * 3 + ys[6] * 9 + ys[7] * 2 + xs[5]; }`},
	{"grouped_write_and_reads",
		`@noinline function bump(xs: i32[], at: i32, d: i32): i32 { let ys: i32[] = xs.with(at + 1, 7); return ys[at] + ys[at + 1] + ys[at + 2] + 10 / d; } function main(): i32 { return bump([1, 2, 3, 4], 1, 5); }`,
		`@noinline function bump(xs: i32[], at: i32, d: i32): i32 { let ys: i32[] = xs.with(at + 1, 7 / d); return ys[at] / d + ys[at + 1] / d + ys[at + 2] + 2; } function main(): i32 { let xs: i32[] = []; for v in [1, 2, 3, 4] { xs = xs.append(v); } return bump(xs, 1, 1); }`},
	{"written_param_guard",
		`@noinline function put(own out: u8[], k: i32): u8[] { let n: i32 = 0; let room: i32 = out.len() - 4; while (n <= room && n < k) { out = out.with(n, 1u8); out = out.with(n + 3, 2u8); n = n + 1; } return out; } function main(): i32 { let xs: u8[] = [0, 0, 0, 0, 0, 0, 0, 0]; return put(xs, 100)[7] as i32; }`,
		`@noinline function put(own out: u8[], k: i32): u8[] { let n: i32 = 0; let room: i32 = k - 4; while (n <= room && n < k) { out = out.with(n, 1u8); out = out.with(n + 3, 2u8); n = n + 1; } return out; } function main(): i32 { let xs: u8[] = [0, 0, 0, 0, 0, 0, 0, 0]; return put(xs, 8)[7] as i32; }`},
	{"lane_write_offset",
		`@noinline function put(own out: u8[]): u8[] { let v = __u8x16_splat(7u8); let n: i32 = 0; let room: i32 = out.len() - 32; while (n <= room) { out = __u8x16_with(out, n + 16, v); n = n + 4; } return out; } function main(): i32 { let xs: u8[] = __alloc_u8(40); return put(xs)[39] as i32; }`,
		`@noinline function put(own out: u8[]): u8[] { let v = __u8x16_splat(7u8); let n: i32 = 0; let room: i32 = out.len() - 31; while (n <= room) { out = __u8x16_with(out, n + 16, v); n = n + 4; } return out; } function main(): i32 { let xs: u8[] = __alloc_u8(40); return put(xs)[39] as i32; }`},
	{"lane_read_back",
		`@noinline function back(own out: u8[], d: i32): u8[] { let k: i32 = d & 15; let n: i32 = 16; let room: i32 = out.len() - 48; while (n <= room) { if (k > n) { return out; } let v = __u8x16_load(out, n - k + 16); out = __u8x16_with(out, n, v); n = n + 16; } return out; } function main(): i32 { let xs: u8[] = __alloc_u8(96); xs = xs.with(30, 9u8); return back(xs, 5)[73] as i32; }`,
		`@noinline function back(own out: u8[], d: i32): u8[] { let k: i32 = d & 15; let n: i32 = 16; let room: i32 = out.len() - 48; while (n <= room) { let v = __u8x16_load(out, n - k + 16); out = __u8x16_with(out, n, v); n = n + 16; } return out; } function main(): i32 { let xs: u8[] = __alloc_u8(96); xs = xs.with(30, 9u8); return back(xs, 5)[73] as i32; }`},
	{"masked_by_length",
		`@noinline function pick(xs: i32[], h: i32): i32 { if (xs.len() == 0) { return 9; } return xs[h & (xs.len() - 1)]; } function main(): i32 { return pick([3, 3, 3, 3, 3], 6); }`,
		`@noinline function pick(xs: i32[], h: i32): i32 { if (xs.len() == 0) { return 9; } return xs[h & xs.len()]; } function main(): i32 { return pick([3, 3, 3, 3, 3], 6); }`},
	{"nonzero_length",
		`@noinline function last(xs: i32[]): i32 { if (xs.len() != 0) { return xs[xs.len() - 1]; } return 9; } function main(): i32 { return last([1, 2, 3]); }`,
		`@noinline function last(xs: i32[]): i32 { if (xs.len() != 1) { return xs[xs.len() - 1]; } return 9; } function main(): i32 { return last([1, 2, 3]); }`},
}

var guardBoundsUnsafe = []struct{ name, src string }{
	{"inlined_reads_past_the_end", `@inline function next(b: [u8], at: i32): i32 { return b[at] as i32 + b[at + 2] as i32; } @inline function be(b: [u8], at: i32): i32 { return b[at] as i32 << 24 | b[at + 1] as i32 << 16 | b[at + 2] as i32 << 8 | b[at + 3] as i32; } @noinline function both(b: [u8], at: i32): i32 { return b[at] as i32 + next(b, at + 1) + be(b, at + 2) + next(b, at + 4); }
function main(): i32 { let xs: u8[] = []; for v in 0..6 { xs = xs.append(v as u8); } return both(xs, 0) & 63; }`},
	{"inlined_reads_before_the_start", `@inline function next(b: [u8], at: i32): i32 { return b[at] as i32 + b[at + 2] as i32; } @inline function be(b: [u8], at: i32): i32 { return b[at] as i32 << 24 | b[at + 1] as i32 << 16 | b[at + 2] as i32 << 8 | b[at + 3] as i32; } @noinline function both(b: [u8], at: i32): i32 { return b[at] as i32 + next(b, at + 1) + be(b, at + 2) + next(b, at + 4); }
function main(): i32 { let xs: u8[] = []; for v in 0..9 { xs = xs.append(v as u8); } return both(xs, 0 - 1) & 63; }`},
	{"inlined_constant_reads_past_the_end", `@inline function head(b: [u8]): i32 { return b[0] as i32 + b[2] as i32; } @noinline function both(b: [u8]): i32 { return head(b) + head(b) * 2 + b[4] as i32; }
function main(): i32 { let xs: u8[] = []; for v in 0..4 { xs = xs.append(v as u8); } return both(xs); }`},
	{"word_offsets_far_apart", `@noinline function word(b: u8[], x: i32): u32 { return b[x + -2147483640] as u32 | b[x + 2147483640] as u32 << 8 | b[x] as u32 << 16 | b[x + 1] as u32 << 24; }
function main(): i32 { let xs: u8[] = []; for v in 0..64 { xs = xs.append(v as u8); } return word(xs, 0 - 2147483636) as i32; }`},
	{"word_store_offsets_far_apart", `@noinline function put(own b: u8[], x: i32, v: u32): u8[] { return b.with(x + -2147483640, v as u8).with(x + 2147483640, (v >> 8) as u8).with(x, (v >> 16) as u8).with(x + 1, (v >> 24) as u8); }
function main(): i32 { let xs: u8[] = []; for v in 0..64 { xs = xs.append(v as u8); } return put(xs, 0 - 2147483636, 67305985u32).len(); }`},
	{"guard_on_a_sum_one_short", `@inline function two(xs: i32[], k: i32): i32 { return xs[k] + xs[k + 1]; } @noinline function at(xs: i32[], k: i32): i32 { if (k + 1 < 0 || k + 1 > xs.len() - 2) { return 9; } return two(xs, k + 2); } function main(): i32 { return at([1, 2, 3, 4], 1); }`},
	{"grouped_reads_far_apart", `@noinline function mid(b: u8[], x: i32): i32 { let p = b[x + -2147483647] as i32; let q = b[x] as i32; let r = b[x + 2147483647] as i32; return p + q * 256 + r * 65536; }
function main(): i32 { return mid([1, 2, 3, 4], -2147483647); }`},
	{"grouped_writes_far_apart", `@noinline function mid(b: u8[], x: i32): u8[] { return b.with(x + -2147483647, 1).with(x, 9).with(x + 2147483647, 3); }
function main(): i32 { return mid([1, 2, 3, 4], -2147483647)[0] as i32; }`},
	{"guard_on_another_array", `function pick(xs: i32[], ys: i32[], k: i32): i32 { if (k >= 0 && k < ys.len()) { return xs[k]; } return 0; }
function main(): i32 { return pick([1], [1, 2, 3], 2); }`},
	{"no_lower_bound", `function pick(xs: i32[], k: i32): i32 { if (k < xs.len()) { return xs[k]; } return 0; }
function main(): i32 { return pick([1, 2, 3], 0 - 1); }`},
	{"weak_upper_bound", `function pick(xs: i32[], k: i32): i32 { if (k >= 0 && k <= xs.len()) { return xs[k]; } return 0; }
function main(): i32 { return pick([1, 2, 3], 3); }`},
	{"index_moved_after_guard", `function pick(xs: i32[], k: i32): i32 { if (k >= 0 && k < xs.len()) { k = k + 1; return xs[k]; } return 0; }
function main(): i32 { return pick([1, 2, 3], 2); }`},
	{"last_of_empty", `function last(xs: i32[]): i32 { return xs[xs.len() - 1]; }
function main(): i32 { let e: i32[] = []; return last(e); }`},
	{"descending_without_lower_bound", `function walk(xs: i32[]): i32 { let t: i32 = 0; let i: i32 = xs.len() - 1; while (i > 0 - 3) { t = t + xs[i]; i = i - 1; } return t; }
function main(): i32 { return walk([1, 2, 3]); }`},
	{"step_of_two", `function total(xs: i32[]): i32 { let t: i32 = 0; let i: i32 = 0; while (true) { if (i > xs.len()) { break; } t = t + xs[i]; i = i + 2; } return t; }
function main(): i32 { return total([1, 2, 3, 4]); }`},
	{"read_after_loop", `function past(xs: i32[]): i32 { let i: i32 = 0; while (i < xs.len()) { i = i + 1; } return xs[i]; }
function main(): i32 { return past([1, 2, 3]); }`},
	{"mask_past_literal", `@noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[k & 7]; }
function main(): i32 { return look(6); }`},
	{"alloc_write_at_size", `function fill(n: i32): i32 { let xs: i32[] = __alloc_i32(n); let i: i32 = 0; while (i <= n) { xs = xs.with(i, 1); i = i + 1; } return xs[0]; }
function main(): i32 { return fill(3); }`},
	{"alloc_read_first_of_empty", `@noinline function first(n: i32): i32 { let xs: i32[] = __alloc_i32(n); return xs[0]; }
function main(): i32 { return first(0); }`},
	{"alloc_guard_on_another_size", `@noinline function pick(n: i32, m: i32, k: i32): i32 { let xs: i32[] = __alloc_i32(n); let ys: i32[] = __alloc_i32(m); if (k >= 0 && k < n) { return ys[k]; } return 0; }
function main(): i32 { return pick(4, 2, 3); }`},
	{"alloc_replaced_by_shorter", `@noinline function pick(n: i32, m: i32, c: bool): i32 { let xs: i32[] = __alloc_i32(n); if (c) { xs = __alloc_i32(m); } let i: i32 = 0; let t: i32 = 0; while (i < n) { t = t + xs[i]; i = i + 1; } return t; }
function main(): i32 { return pick(4, 2, true); }`},
	{"alloc_shrunk_by_call", `@noinline function shrink(own xs: i32[]): i32[] { return [1]; } @noinline function fill(n: i32): i32 { let xs: i32[] = __alloc_i32(n); let i: i32 = 0; while (i < n) { xs = shrink(xs); xs = xs.with(i, 1); i = i + 1; } return xs[0]; }
function main(): i32 { return fill(3); }`},
	{"alloc_appended_in_loop", `@noinline function fill(n: i32): i32 { let xs: i32[] = __alloc_i32(n); let i: i32 = 0; let t: i32 = 0; while (i < n) { t = t + xs[i + n]; xs = xs.append(1); i = i + 1; } return t; }
function main(): i32 { return fill(3); }`},
	{"constant_past_literal", `@noinline function look(k: i32): i32 { let c: i32[] = [2, 3, 5, 7]; return c[4] + k; }
function main(): i32 { return look(1); }`},
	{"grouped_far_end", `function word(bs: [u8], off: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 + bs[off + 2] as i32 + bs[off + 3] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 2); }`},
	{"grouped_negative_base", `function word(bs: [u8], off: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 + bs[off + 2] as i32 + bs[off + 3] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 0 - 1); }`},
	{"grouped_base_at_i32_max", `function word(bs: [u8], off: i32): i32 { return bs[off] as i32 + bs[off + 1] as i32 + bs[off + 2] as i32 + bs[off + 3] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 2147483647); }`},
	{"grouped_negative_offset", `function around(xs: i32[], k: i32): i32 { return xs[k + 0 - 1] + xs[k] + xs[k + 1]; }
function main(): i32 { return around([1, 2, 3], 0); }`},
	{"grouped_first_not_lowest", `function word(bs: [u8], off: i32): i32 { return bs[off + 2] as i32 + bs[off] as i32 + bs[off + 1] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3]; return word(xs, 0 - 1); }`},
	{"grouped_first_not_lowest_far_end", `function word(bs: u8[], off: i32): i32 { return bs[off + 2] as i32 + bs[off] as i32 + bs[off + 1] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3]; return word(xs, 1); }`},
	{"grouped_constants_far_end", `function head(xs: u8[]): i32 { return xs[3] as i32 + xs[1] as i32 + xs[2] as i32; }
function main(): i32 { let xs: u8[] = [1, 2, 3]; return head(xs); }`},
	{"grouped_constants_negative", `function head(xs: i32[]): i32 { return xs[1] + xs[0 - 1] + xs[0]; }
function main(): i32 { return head([1, 2, 3]); }`},
	{"grouped_word_far_end", `function word(bs: u8[], o: i32): u32 { return bs[o + 2] as u32 << 16 | bs[o] as u32 | bs[o + 3] as u32 << 24 | bs[o + 1] as u32 << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 2) as i32; }`},
	{"grouped_word_negative_base", `function word(bs: [u8], o: i32): u32 { return bs[o] as u32 << 24 | bs[o + 1] as u32 << 16 | bs[o + 2] as u32 << 8 | bs[o + 3] as u32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5]; return word(xs, 0 - 1) as i32; }`},
	{"grouped_word_constants_far_end", `function word(bs: u8[]): u32 { return bs[4] as u32 << 24 | bs[5] as u32 << 16 | bs[6] as u32 << 8 | bs[7] as u32; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7]; return word(xs) as i32; }`},
	{"grouped_string_far_end", `function word(s: string, off: i32): i32 { return s[off] as i32 + s[off + 1] as i32 + s[off + 2] as i32 + s[off + 3] as i32; }
function main(): i32 { return word("abcde", 2); }`},
	{"grouped_string_negative_base", `function word(s: string, off: i32): i32 { return s[off + 2] as i32 + s[off] as i32 + s[off + 1] as i32; }
function main(): i32 { return word("abcde", 0 - 1); }`},
	{"grouped_string_word_far_end", `function word(s: string, o: i32): u32 { return s[o] as u32 | s[o + 1] as u32 << 8 | s[o + 2] as u32 << 16 | s[o + 3] as u32 << 24; }
function main(): i32 { return word("abcdef", 3) as i32; }`},
	{"grouped_string_word_negative_base", `function word(s: string, o: i32): u64 { return s[o] as u64 << 56 | s[o + 1] as u64 << 48 | s[o + 2] as u64 << 40 | s[o + 3] as u64 << 32 | s[o + 4] as u64 << 24 | s[o + 5] as u64 << 16 | s[o + 6] as u64 << 8 | s[o + 7] as u64; }
function main(): i32 { return word("abcdefghij", 0 - 1) as i32; }`},
	{"grouped_string_word_constants_far_end", `function word(s: string): u32 { return s[4] as u32 << 24 | s[5] as u32 << 16 | s[6] as u32 << 8 | s[7] as u32; }
function main(): i32 { return word("abcdefg") as i32; }`},
	{"grouped_string_word_of_slice_far_end", `function word(s: string, o: i32): u32 { return s[o] as u32 | s[o + 1] as u32 << 8 | s[o + 2] as u32 << 16 | s[o + 3] as u32 << 24; }
function main(): i32 { let s: string = "abcdefghijkl"; return word(slice_unchecked(s, 2, 7), 2) as i32; }`},
	{"grouped_view_word_far_end", `function word(v: str, o: i32): u32 { return v[o] as u32 | v[o + 1] as u32 << 8 | v[o + 2] as u32 << 16 | v[o + 3] as u32 << 24; }
function main(): i32 { let s: string = "abcdefghijkl"; let v: str = slice_unchecked(s, 2, 7); return word(v, 2) as i32; }`},
	{"grouped_nested_offset_far_end", `@inline function le32(bs: [u8], at: i32): u32 { return bs[at] as u32 | bs[at + 1] as u32 << 8 | bs[at + 2] as u32 << 16 | bs[at + 3] as u32 << 24; }
function mix(bs: [u8]): u32 { let t: u32 = 0; let i: i32 = 0; let last: i32 = bs.len() - 7; while (i <= last) { t = t ^ le32(bs, i + 4); i = i + 1; } return t; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6, 7, 8]; return mix(xs) as i32; }`},
	{"grouped_sum_last_byte", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 3, 3); }`},
	{"grouped_sum_negative", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 0, 0); }`},
	{"grouped_sum_top_of_i32", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 2147483647, 1); }`},
	{"grouped_sum_bottom_of_i32", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 0 - 2147483647, 0); }`},
	{"grouped_sum_wraps_negative", `@noinline function le16(win: u8[], cur: i32, best: i32): i32 { let at = cur + best - 1; return win[at] as i32 | (win[at + 1] as i32) << 8; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return le16(xs, 2147483647, 2147483647); }`},
	{"grouped_base_read_again_negative", `@noinline function word(bs: u8[], at: i32): i32 { let v = bs[at] as i32 | (bs[at + 1] as i32) << 8; return v + at * 1000; }
function main(): i32 { let xs: u8[] = [1, 2, 3, 4, 5, 6]; return word(xs, 0 - 1); }`},
	{"grouped_string_sum_top_of_i32", `@noinline function word(s: string, cur: i32, best: i32): i32 { let at = cur + best; return s[at] as i32 | (s[at + 1] as i32) << 8; }
function main(): i32 { return word("abcdef", 2147483646, 1); }`},
	{"grouped_writes_far_end", `@noinline function put3(xs: i32[], at: i32): i32[] { return xs.with(at, 1).with(at + 1, 2).with(at + 2, 3); }
function main(): i32 { let xs: i32[] = __alloc_i32(4); return put3(xs, 2)[2]; }`},
	{"grouped_writes_negative_base", `@noinline function put3(xs: i32[], at: i32): i32[] { return xs.with(at, 1).with(at + 1, 2).with(at + 2, 3); }
function main(): i32 { let xs: i32[] = __alloc_i32(4); return put3(xs, 0 - 1)[1]; }`},
	{"grouped_writes_base_at_i32_max", `@noinline function put3(xs: i32[], at: i32): i32[] { return xs.with(at, 1).with(at + 1, 2).with(at + 2, 3); }
function main(): i32 { let xs: i32[] = __alloc_i32(4); return put3(xs, 2147483647)[1]; }`},
	{"grouped_writes_first_not_lowest", `@noinline function put2(xs: i32[], at: i32): i32[] { return xs.with(at + 2, 3).with(at, 1); }
function main(): i32 { let xs: i32[] = __alloc_i32(3); return put2(xs, 0 - 1)[1]; }`},
	{"grouped_writes_on_another_array", `@noinline function put2(xs: i32[], ys: i32[], at: i32): i32 { let a: i32[] = xs.with(at, 1); let b: i32[] = ys.with(at + 1, 2); return a[at] + b[at + 1]; }
function main(): i32 { let xs: i32[] = __alloc_i32(4); let ys: i32[] = __alloc_i32(2); return put2(xs, ys, 1); }`},
	{"grouped_write_then_read_far_end", `@noinline function bump(xs: i32[], at: i32): i32 { let ys: i32[] = xs.with(at, 7); return ys[at] + ys[at + 1]; }
function main(): i32 { return bump([1, 2, 3], 2); }`},
	{"grouped_writes_shared_owner_far_end", `@noinline function put3(own xs: i32[], at: i32): i32[] { xs = xs.with(at, 1); xs = xs.with(at + 1, 2); return xs.with(at + 2, 3); }
function main(): i32 { let xs: i32[] = __alloc_i32(4); let keep: i32[] = xs; return put3(xs, 3)[3] + keep[0]; }`},
	{"lane_write_past_guard", `function put(own out: u8[]): u8[] { let v = __u8x16_splat(7u8); let n: i32 = 0; let room: i32 = out.len() - 31; while (n <= room) { out = __u8x16_with(out, n + 16, v); n = n + 1; } return out; }
function main(): i32 { let xs: u8[] = __alloc_u8(40); return put(xs)[0] as i32; }`},
	{"lane_read_past_guard", `function scan(bs: u8[]): i32 { let t: i32 = 0; let i: i32 = 0; let last: i32 = bs.len() - 31; while (i <= last) { t = t + __u8x16_bitmask(__u8x16_load(bs, i + 16)); i = i + 1; } return t; }
function main(): i32 { let xs: u8[] = __alloc_u8(40); return scan(xs); }`},
	{"lane_read_back_past_guard", `function back(own out: u8[], d: i32): u8[] { let n: i32 = 16; let room: i32 = out.len() - 48; while (n <= room) { if (d > n + 20) { return out; } let v = __u8x16_load(out, n - d); out = __u8x16_with(out, n, v); n = n + 16; } return out; }
function main(): i32 { let xs: u8[] = __alloc_u8(96); return back(xs, 30)[0] as i32; }`},
	{"written_param_past_guard", `function put(own out: u8[]): u8[] { let n: i32 = 0; let room: i32 = out.len() - 2; while (n <= room) { out = out.with(n + 2, 2u8); n = n + 1; } return out; }
function main(): i32 { let xs: u8[] = [0, 0, 0, 0]; return put(xs)[0] as i32; }`},
	{"written_param_replaced", `function put(own out: u8[]): u8[] { let n: i32 = 0; let room: i32 = out.len() - 1; while (n <= room) { out = out.with(n, 2u8); if (n == 0) { out = [1u8]; } n = n + 1; } return out; }
function main(): i32 { let xs: u8[] = [0, 0, 0, 0]; return put(xs).len(); }`},
	{"mask_by_length_of_empty", `function pick(xs: i32[], h: i32): i32 { return xs[h & (xs.len() - 1)]; }
function main(): i32 { let e: i32[] = []; return pick(e, 3); }`},
	{"mask_by_another_length", `function pick(xs: i32[], ys: i32[], h: i32): i32 { if (ys.len() == 0) { return 0; } return xs[h & (ys.len() - 1)]; }
function main(): i32 { return pick([1], [1, 2, 3, 4], 3); }`},
	{"nonzero_other_length", `function last(xs: i32[], ys: i32[]): i32 { if (ys.len() != 0) { return xs[xs.len() - 1]; } return 0; }
function main(): i32 { let e: i32[] = []; return last(e, [1]); }`},
}

func TestSelfHostGuardBoundsX86_64(t *testing.T) {
	checksJumpToTraps(t)
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	emit := func(t *testing.T, src string) string {
		asm := string(runCapture(t, gcc, runner, driverBin, []byte(src+"\n")))
		if !strings.Contains(asm, ".Lssa_") {
			t.Fatalf("did not lower through the IR (no .Lssa_ labels)")
		}
		return asm
	}
	runExit := func(bin string) int {
		var run *exec.Cmd
		if len(runner) == 0 {
			run = exec.Command(bin)
		} else {
			run = exec.Command(runner[0], append(runner[1:], bin)...)
		}
		_ = run.Run()
		return run.ProcessState.ExitCode()
	}
	for _, tc := range guardBoundsCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src+"\n")
			if code := runExit(buildBin(t, gcc, dir, "gbounds_"+tc.name, emit(t, tc.src))); code != want {
				t.Errorf("exited %d, want %d (interp oracle)", code, want)
			}
		})
	}
	for _, tw := range guardBoundsTwins {
		t.Run("fewer_checks/"+tw.name, func(t *testing.T) {
			proven := emit(t, tw.proven)
			unproven := emit(t, tw.unproven)
			traps := func(asm string) int {
				return strings.Count(asm, "__fern_oob_abort") + strings.Count(asm, "__fern_str_oob_abort")
			}
			got, base := traps(proven), traps(unproven)
			if got >= base {
				t.Fatalf("the guard proved nothing: %d bounds traps against the unproven twin's %d", got, base)
			}
			want := interpExit(t, interpBin, tw.proven+"\n")
			for name, asm := range map[string]string{"proven": proven, "unproven": unproven} {
				if code := runExit(buildBin(t, gcc, dir, "gbtwin_"+tw.name+"_"+name, asm)); code != want {
					t.Errorf("%s exited %d, want %d", name, code, want)
				}
			}
		})
	}
	for _, c := range guardBoundsUnsafe {
		t.Run("stays_checked/"+c.name, func(t *testing.T) {
			if code := runExit(buildBin(t, gcc, dir, "gbunsafe_"+c.name, emit(t, c.src))); code != 134 {
				t.Errorf("exited %d, want 134 (the bounds check must remain)", code)
			}
		})
	}
}

func TestSelfHostGuardBoundsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	runExit := func(t *testing.T, name, src string) int {
		asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(src+"\n"), "-target", "arm64-linux")
		if len(asm) == 0 {
			t.Fatalf("the self-host arm64 compiler emitted nothing")
		}
		cmd := runArm64Bin(qemu, buildBin(t, arm64gcc, dir, name, string(asm)))
		_ = cmd.Run()
		return cmd.ProcessState.ExitCode()
	}
	for _, tc := range guardBoundsCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src+"\n")
			if code := runExit(t, "gbounds_"+tc.name, tc.src); code != want {
				t.Errorf("arm64 exited %d, want %d (interp oracle)", code, want)
			}
		})
	}
	for _, c := range guardBoundsUnsafe {
		t.Run("stays_checked/"+c.name, func(t *testing.T) {
			if code := runExit(t, "gbunsafe_"+c.name, c.src); code != 134 {
				t.Errorf("arm64 exited %d, want 134 (the bounds check must remain)", code)
			}
		})
	}
}

func TestSelfHostGuardBoundsWasm(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH")
	}
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_ir_run.fern", "driver")
	run := func(t *testing.T, name, src string) int {
		var cmd *exec.Cmd
		if len(runner) == 0 {
			cmd = exec.Command(driverBin)
		} else {
			cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
		}
		cmd.Stdin = bytes.NewReader([]byte(src + "\n"))
		wat, err := cmd.Output()
		if err != nil || len(wat) == 0 {
			t.Fatalf("driver failed: %v", err)
		}
		watFile := filepath.Join(dir, name+".wat")
		if err := os.WriteFile(watFile, wat, 0o644); err != nil {
			t.Fatal(err)
		}
		rcmd := exec.Command("wasmtime", "run", watFile)
		_ = rcmd.Run()
		if rcmd.ProcessState == nil || !rcmd.ProcessState.Exited() {
			t.Fatalf("wasmtime did not exit normally")
		}
		return rcmd.ProcessState.ExitCode()
	}
	for _, tc := range guardBoundsCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src+"\n")
			if code := run(t, "gbounds_"+tc.name, tc.src); code != want {
				t.Errorf("wasm exited %d, want %d (interp oracle)", code, want)
			}
		})
	}
	for _, c := range guardBoundsUnsafe {
		t.Run("stays_checked/"+c.name, func(t *testing.T) {
			if code := run(t, "gbunsafe_"+c.name, c.src); code != 134 {
				t.Errorf("wasm exited %d, want 134 (the bounds check must remain)", code)
			}
		})
	}
}
