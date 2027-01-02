package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// count passes an address read out of its parameter to byte_at. Spliced
// into main, it would let main release w, and run Blk's drop, before byte_at
// reads the byte. The drop writes 9 there, so the count would be 9.
const inlineReadWordProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk {
  function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } }
}
struct W { blk: Blk, tag: i32 }
function (w: W) count(): i32 { return byte_at(w.blk.h); }
@noinline function make(h: usize): W { return W { blk: Blk { h: h }, tag: 1 }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let w: W = make(h);
  let n: i32 = w.count();
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

// A tiny body that passes a word read out of memory to a call stays out of
// line, so its parameter lives until the call returns.
const inlineReadDirectWordProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk {
  function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } }
}
function count(b: Blk): i32 { return byte_at(b.h); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

const inlineOpaqueWordProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
@noinline function read_handle(b: Blk): usize { return b.h; }
function count(b: Blk): i32 { return byte_at(read_handle(b)); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

const inlineCastWordProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
function count(b: Blk): i32 { let wide: u64 = b.h as u64; return byte_at(wide as usize); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

const inlineU64GetterProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
@noinline function read_handle(b: Blk): u64 { return b.h as u64; }
function count(b: Blk): i32 { return byte_at(read_handle(b) as usize); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

const inlineU64FieldProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: u64 }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h as usize, 9); } } }
function count(b: Blk): i32 { let wide: u64 = b.h as u64; return byte_at(wide as usize); }
@noinline function make(h: usize): Blk { return Blk { h: h as u64 }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

// The drop of Blk changes the byte at its address. The load must come first.
const inlineRawLoadOwnerProgram = `import "core/mem";
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
function first(b: Blk): i32 { unsafe { return __load_u8(b.h) as i32; } }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  unsafe {
    let h: usize = __alloc(8);
    __store_u8(h, 1);
    let b: Blk = make(h);
    let n: i32 = first(b);
    if (n != 1) { return n; }
  }
  print("ok");
  return 0;
}
`

// The drop of Blk reads the byte at its address. The store must come first.
const inlineRawStoreOwnerProgram = `import "core/mem";
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h + 1 as usize, __load_u8(self.h) as i32); } } }
function put(b: Blk, v: i32): () { unsafe { __store_u8(b.h, v); } }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
@noinline function filled(h: usize): () { put(make(h), 7); }
function main(): i32 {
  unsafe {
    let h: usize = __alloc(8);
    __store_u8(h, 1);
    filled(h);
    let n: i32 = __load_u8(h + 1 as usize) as i32;
    if (n != 7) { return n; }
  }
  print("ok");
  return 0;
}
`

const inlineOpaqueConsumerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
@noinline function read_handle(b: Blk): u64 { return b.h as u64; }
@noinline function consume(h: u64): i32 { return byte_at(h as usize); }
function count(b: Blk): i32 { return consume(read_handle(b)); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

const inlineWrappedWordProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
enum BorrowedWord { Word(usize), Empty }
@noinline function read_handle(b: Blk): BorrowedWord { return Word(b.h); }
@noinline function consume(h: BorrowedWord): i32 { match (h) { Word(v) => { return byte_at(v); }, Empty => { return -1; } } }
function count(b: Blk): i32 { return consume(read_handle(b)); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) };
  unsafe { __store_u8(h, 1); }
  let b: Blk = make(h);
  let n: i32 = count(b);
  if (n != 1) { return n; }
  print("ok");
  return 0;
}
`

func TestSelfHostInlineKeepsReadWordOwner(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"nested-tiny", inlineReadWordProgram},
		{"parent-owner", inlineParentOwnerProgram},
		{"parent-wide-owner", inlineParentWideOwnerProgram},
		{"parent-closure-owner", inlineParentClosureOwnerProgram},
		{"unused-finalizer-argument", inlineUnusedFinalizerArgumentProgram},
		{"unused-record-owner", inlineUnusedRecordWordOwnerProgram},
		{"unused-tuple-owner", inlineUnusedTupleWordOwnerProgram},
		{"managed-last-read", inlineManagedLastReadProgram},
		{"direct-once", inlineReadDirectWordProgram},
		{"opaque-getter", inlineOpaqueWordProgram},
		{"cast-word", inlineCastWordProgram},
		{"opaque-consumer", inlineOpaqueConsumerProgram},
		{"wrapped-getter", inlineWrappedWordProgram},
		{"raw-load", inlineRawLoadOwnerProgram},
		{"raw-store", inlineRawStoreOwnerProgram},
		{"u64-field", inlineU64FieldProgram},
		{"u64-getter", inlineU64GetterProgram},
		{"nested-forced", strings.Replace(inlineReadWordProgram, "function (w: W) count()", "@inline function (w: W) count()", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {

			for _, target := range selfHostFusionTargets {
				for _, env := range [][]string{nil, {"FERN_SANITIZE=1"}} {
					name := target
					if env != nil {
						name += "/sanitize"
					}
					t.Run(name, func(t *testing.T) {
						bin := e2eharness.CompileSelfHostSource(t, target, tc.source, env)
						out, err := runScaleTarget(t, target, bin).CombinedOutput()
						if err != nil || !strings.HasPrefix(string(out), "ok") {
							t.Fatalf("%v:\n%s", err, out)
						}
					})
				}
			}

		})
	}
}

const inlineParentOwnerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
struct Owner { h: usize, keep: Blk }
function count(o: Owner): i32 { return byte_at(o.h); }
@noinline function make(h: usize): Owner { return Owner { h: h, keep: Blk { h: h } }; }
function main(): i32 {
 let h: usize = unsafe { __alloc(8) };
 unsafe { __store_u8(h, 1); }
 let o: Owner = make(h);
 let n: i32 = count(o);
 if (n != 1) { return n; }
 print("ok");
 return 0;
}
`

const inlineManagedLastReadProgram = `@noinline function make_bytes(): u8[] {
 let xs: u8[] = [];
 for i in 0..8 { xs = xs.append((i + 1) as u8); }
 return xs;
}
@inline function read_last(bs: [u8]): u32 {
 return bs[0] as u32 | bs[1] as u32 << 8 | bs[2] as u32 << 16 | bs[3] as u32 << 24;
}
@noinline function exercise(): u32 {
 let xs: u8[] = make_bytes();
 return read_last(xs[0:4]);
}
function main(): i32 {
 if (exercise() != 67305985u32) { return 86; }
 print("ok"); return 0;
}
`

const inlineParentWideOwnerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
struct Owner { h: u64, keep: Blk }
function count(o: Owner): i32 { return byte_at(o.h as usize); }
@noinline function make(h: usize): Owner { return Owner { h: h as u64, keep: Blk { h: h } }; }
function main(): i32 {
 let h: usize = unsafe { __alloc(8) };
 unsafe { __store_u8(h, 1); }
 let o: Owner = make(h);
 let n: i32 = count(o);
 if (n != 1) { return n; }
 print("ok");
 return 0;
}
`

const inlineOpaqueReturnProgram = `import "./passing"; import "./ast";
import "./drivers/liftedinst";
import "./ir";
import "./ssa";
import "./ssasem";
import "./sourcepos";
import "./remark";
import "./seminline";
import "./semrecords";
import "./typeinfo";
import "./ssabytes";
function int_type(): typeinfo.Type { return typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false }); }
function word_type(): typeinfo.Type { return typeinfo.TypeI32(typeinfo.TypeI32 { width: typeinfo.width_ptr(), unsigned: true, is_char: false, polymorphic: false }); }
function byte_type(): typeinfo.Type { return typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false }); }
function op(k: ssa.InstKind, r: i32, args: i32[], imm: i32, name: string): ssa.SInst { return liftedinst.inst(k, r, args, imm, name); }
function func(name: string, params: typeinfo.Type[], types: typeinfo.Type[], blocks: ssa.SBlock[], result: typeinfo.Type, calls: ssasem.Contract[]): ssasem.Func {
 return ssasem.Func { env_drops: ssasem.no_env_drops(), graph: ssa.SFunc { name: name, nparams: params.len(), nvals: types.len(), entry: 0, takes_env: false, blocks: blocks }, values: types, params: params, result: result, records: semrecords.no_records(), enums: semrecords.no_enums(), calls: ssasem.calls_of(calls), envs: [], anchors: [], dyns: [], shadows: [], finalizers: [], map_module: false, dbg_vals: [], dbg_names: [], dbg_pieces: [], source_positions: sourcepos.no_source(), shape_slot: false, schema_checked: false };
}
function block(ops: ssa.SInst[], r: i32): ssa.SBlock { return ssa.SBlock { id: 0, preds: [], insts: ops, term: ssa.STerm { kind_tag: ssa.RetTerm, value: r, cond: 0, target: 0, t: 0, f: 0, targets: [] } }; }
function main(): i32 {
 let arr: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte_type(), view: false });
 let contract: ssasem.Contract = ssasem.Contract { name: "external_word", params: [arr], modes: [passing.Borrow], result: word_type() };
 let consume: ssasem.Contract = ssasem.Contract { name: "use_word", params: [word_type()], modes: [passing.Value], result: int_type() };
 let wrap: ssasem.Contract = ssasem.Contract { name: "wrapper", params: [arr], modes: [passing.Borrow], result: int_type() };
 let row: i32 = 0;
 while (row < 2) {
  let external: ssasem.Func = func("external_word", [], [], [], word_type(), []);
  if (row == 1) { external = func("external_word", [arr], [arr, word_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ConstIntIns, 1, [], 7, "")], 1)], word_type(), []); }
  let wrapper = func("wrapper", [arr], [arr, word_type(), int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_word"), op(ssa.CallSem, 2, [1], 0, "use_word")], 2)], int_type(), [contract, consume]);
  let entry = func("entry", [arr], [arr, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "wrapper")], 1)], int_type(), [wrap]);
  let out = seminline.inline_leaves([external, wrapper, entry], ["external_word", "wrapper", "entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
  let calls: i32 = 0;
  for b in out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "wrapper") { calls = calls + 1; } } }
  if (row == 0 && calls != 1) { print("opaque wrapper inlined"); return 77; }
  if (row == 1 && calls != 0) { print("known independent result blocked"); return 78; }
  row = row + 1;
 }
 let words: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: typeinfo.TypeI32(typeinfo.TypeI32 { width: 64, unsigned: true, is_char: false, polymorphic: false }), view: false });
 let index: typeinfo.Type = int_type();
 let word: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 64, unsigned: true, is_char: false, polymorphic: false });
 let scan = ssasem.Contract { name: "__count_below_u64", params: [words, word], modes: [passing.Borrow, passing.Value], result: index };
 let use_index = ssasem.Contract { name: "use_index", params: [index], modes: [passing.Value], result: index };
 let wrapped = ssasem.Contract { name: "scan_wrapper", params: [words], modes: [passing.Borrow], result: index };
 let kernel = func("__count_below_u64", [], [], [], index, []);
 let wrapper = func("scan_wrapper", [words], [words, word, index, index], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ConstIntIns, 1, [], 7, ""), op(ssa.CallSem, 2, [0, 1], 0, "__count_below_u64"), op(ssa.CallSem, 3, [2], 0, "use_index")], 3)], index, [scan, use_index]);
 let entry = func("scan_entry", [words], [words, index], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "scan_wrapper")], 1)], index, [wrapped]);
 let out = seminline.inline_leaves([kernel, wrapper, entry], ["__count_below_u64", "scan_wrapper", "scan_entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
 for b in out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "scan_wrapper") { print("copied index blocked"); return 79; } } }
 let bytes: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte_type(), view: false });
 let get_bytes = ssasem.Contract { name: "external_bytes", params: [bytes], modes: [passing.Borrow], result: bytes };
 let use_bytes = ssasem.Contract { name: "use_bytes", params: [bytes], modes: [passing.Borrow], result: int_type() };
 let wrap_bytes = ssasem.Contract { name: "bytes_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
 let opaque_bytes = func("external_bytes", [], [], [], bytes, []);
 let bytes_wrapper = func("bytes_wrapper", [bytes], [bytes, bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_bytes"), op(ssa.CallSem, 2, [1], 0, "use_bytes")], 2)], int_type(), [get_bytes, use_bytes]);
 let bytes_entry = func("bytes_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "bytes_wrapper")], 1)], int_type(), [wrap_bytes]);
 let bytes_out = seminline.inline_leaves([opaque_bytes, bytes_wrapper, bytes_entry], ["external_bytes", "bytes_wrapper", "bytes_entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
 for b in bytes_out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "bytes_wrapper") { print("managed bytes blocked"); return 80; } } }
 let loaded: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: true, is_char: false, polymorphic: false });
 let load_name: string = ssabytes.word_name(4);
 let load = ssasem.Contract { name: load_name, params: [bytes, int_type()], modes: [passing.Borrow, passing.Value], result: loaded };
 let use_loaded = ssasem.Contract { name: "use_loaded", params: [loaded], modes: [passing.Value], result: int_type() };
 let wrap_loaded = ssasem.Contract { name: "word_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
 let word_load = func(load_name, [], [], [], loaded, []);
 let word_wrapper = func("word_wrapper", [bytes], [bytes, int_type(), loaded, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ConstIntIns, 1, [], 0, ""), op(ssa.CallSem, 2, [0, 1], 0, load_name), op(ssa.CallSem, 3, [2], 0, "use_loaded")], 3)], int_type(), [load, use_loaded]);
 let word_entry = func("word_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "word_wrapper")], 1)], int_type(), [wrap_loaded]);
 let word_out = seminline.inline_leaves([word_load, word_wrapper, word_entry], [load_name, "word_wrapper", "word_entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
 for b in word_out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "word_wrapper") { print("copied byte word blocked"); return 81; } } }
 let row_load: i32 = 0;
 while (row_load < 6) {
  let owner: typeinfo.Type = bytes;
  let raw_name: string = "__raw_arr_ptr";
  if (row_load == 2) { owner = typeinfo.TypeString(typeinfo.TypeString { tag: 0 }); raw_name = "__raw_data"; }
  if (row_load == 5) { owner = typeinfo.TypeArray(typeinfo.TypeArray { elem: word_type(), view: false }); }
  let mode: passing.Mode = passing.Borrow;
  let load_ops: ssa.SInst[] = [op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, raw_name), op(ssa.ConstIntIns, 2, [], 0, ""), ssa.semantic_binary(3, [1, 2], 0, ast.AddOp), op(ssa.CallSem, 4, [3], 0, "__load_i32")];
  let load_types: typeinfo.Type[] = [owner, word_type(), int_type(), word_type(), int_type()];
  let load_ret: i32 = 4;
  if (row_load == 1) {
   owner = word_type();
   mode = passing.Value;
   load_ops = [op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "__load_i32")];
   load_types = [word_type(), int_type()];
   load_ret = 1;
  }
  let raw = ssasem.Contract { name: raw_name, params: [owner], modes: [passing.Borrow], result: word_type() };
  let read = ssasem.Contract { name: "__load_i32", params: [word_type()], modes: [passing.Value], result: int_type() };
  let get = ssasem.Contract { name: "load_value", params: [owner], modes: [mode], result: int_type() };
  let consume_load = ssasem.Contract { name: "use_loaded", params: [int_type()], modes: [passing.Value], result: int_type() };
  let wrap = ssasem.Contract { name: "load_wrapper", params: [owner], modes: [mode], result: int_type() };
  let getter = func("load_value", [owner], load_types, [block(load_ops, load_ret)], int_type(), [raw, read]);
  if (row_load == 3) { getter = ssasem.Func { ...getter, shadows: ["__raw_arr_ptr"] }; }
  if (row_load == 4) { getter = ssasem.Func { ...getter, shadows: ["__load_i32"] }; }
  let wrapper = func("load_wrapper", [owner], [owner, int_type(), int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "load_value"), op(ssa.CallSem, 2, [1], 0, "use_loaded")], 2)], int_type(), [get, consume_load]);
  let entry = func("load_entry", [owner], [owner, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "load_wrapper")], 1)], int_type(), [wrap]);
  let out = seminline.inline_leaves([getter, wrapper, entry], ["load_value", "load_wrapper", "load_entry"], [[mode], [mode], [mode]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
  let calls: i32 = 0;
  for b in out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "load_wrapper") { calls = calls + 1; } } }
  if ((row_load == 0 || row_load == 2) && calls != 0) { print("managed numeric load blocked"); return 82; }
  if ((row_load == 1 || row_load == 3 || row_load == 4 || row_load == 5) && calls != 1) { print("unknown raw load escaped"); return 83; }
  row_load = row_load + 1;
 }
 let shadowed_scan_wrapper = ssasem.Func { ...wrapper, shadows: ["__count_below_u64"] };
 let shadowed_out = seminline.inline_leaves([kernel, shadowed_scan_wrapper, entry], ["__count_below_u64", "scan_wrapper", "scan_entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
 let shadowed_calls: i32 = 0;
 for b in shadowed_out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "scan_wrapper") { shadowed_calls = shadowed_calls + 1; } } }
 if (shadowed_calls != 1) { print("shadowed builtin escaped"); return 84; }
 let wide: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 64, unsigned: true, is_char: false, polymorphic: false });
 let wide_get = ssasem.Contract { name: "external_u64", params: [bytes], modes: [passing.Borrow], result: wide };
 let shadow_consume = ssasem.Contract { name: "__clz64", params: [wide], modes: [passing.Value], result: int_type() };
 let shadow_wrap = ssasem.Contract { name: "shadow_consumer_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
 let wide_getter = func("external_u64", [], [], [], wide, []);
 let consumer_wrapper = func("shadow_consumer_wrapper", [bytes], [bytes, wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_u64"), op(ssa.CallSem, 2, [1], 0, "__clz64")], 2)], int_type(), [wide_get, shadow_consume]);
 consumer_wrapper = ssasem.Func { ...consumer_wrapper, shadows: ["__clz64"] };
 let consumer_entry = func("shadow_consumer_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "shadow_consumer_wrapper")], 1)], int_type(), [shadow_wrap]);
 let consumer_out = seminline.inline_leaves([wide_getter, consumer_wrapper, consumer_entry], ["external_u64", "shadow_consumer_wrapper", "shadow_consumer_entry"], [[], [passing.Borrow], [passing.Borrow]], [false, true, false], [false, true, true], [false, true, false], [false, true, false], [false, false, false], false, false, seminline.own_roots(3), remark.log([]));
 let consumer_calls: i32 = 0;
 for b in consumer_out.funcs[2].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "shadow_consumer_wrapper") { consumer_calls = consumer_calls + 1; } } }
 if (consumer_calls != 1) { print("shadowed scalar consumer escaped"); return 85; }
 let consumer_case: i32 = 1;
 while (consumer_case < 2) {
  let data = func("copy_value", [wide], [wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CastSem, 1, [0], 0, "")], 1)], int_type(), []);
  if (consumer_case == 1) {
   let ints = typeinfo.TypeArray(typeinfo.TypeArray { elem: int_type(), view: false });
   data = func("copy_value", [wide], [wide, ints, int_type(), int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CastSem, 1, [0], 0, ""), op(ssa.ConstIntIns, 2, [], 0, ""), op(ssa.ArrayGetSem, 3, [1, 2], 0, "")], 3)], int_type(), []);
  }
  let data_contract = ssasem.Contract { name: "copy_value", params: [wide], modes: [passing.Value], result: int_type() };
  let wrap_contract = ssasem.Contract { name: "copy_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
  let wrapped = func("copy_wrapper", [bytes], [bytes, wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_u64"), op(ssa.CallSem, 2, [1], 0, "copy_value")], 2)], int_type(), [wide_get, data_contract]);
  let entry = func("copy_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "copy_wrapper")], 1)], int_type(), [wrap_contract]);
  let out = seminline.inline_leaves([wide_getter, data, wrapped, entry], ["external_u64", "copy_value", "copy_wrapper", "copy_entry"], [[], [passing.Value], [passing.Borrow], [passing.Borrow]], [false, false, true, false], [false, false, true, true], [false, false, true, false], [false, false, true, false], [false, false, false, false], false, false, seminline.own_roots(4), remark.log([]));
  let calls: i32 = 0;
  for b in out.funcs[3].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "copy_wrapper") { calls = calls + 1; } } }
  if (calls != consumer_case) { print("copied consumer admission"); return 86; }
  consumer_case = consumer_case + 1;
 }
 let indirect_case: i32 = 0;
 while (indirect_case < 3) {
  let environment = typeinfo.TypeArray(typeinfo.TypeArray { elem: int_type(), view: false });
  let callback_contract = ssasem.Contract { name: "callback_value", params: [environment, bytes], modes: [passing.Borrow, passing.Borrow], result: wide };
  let callback = func("callback_value", [environment, bytes], [environment, bytes, wide], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ParamIns, 1, [], 1, ""), op(ssa.ConstIntIns, 2, [], 7, "")], 2)], wide, []);
  if (indirect_case == 2) {
   callback = func("callback_value", [environment, bytes], [environment, bytes, wide], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ParamIns, 1, [], 1, ""), op(ssa.CallSem, 2, [1], 0, "external_u64")], 2)], wide, [wide_get]);
  }
  let fn_type = ssasem.closure_type(callback_contract);
  let captures: i32[] = if (indirect_case == 1) { [0] } else { [] };
  let use_contract = ssasem.Contract { name: "use_indirect_word", params: [wide], modes: [passing.Value], result: int_type() };
  let wrap_contract = ssasem.Contract { name: "indirect_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
  let wrapper = func("indirect_wrapper", [bytes], [bytes, fn_type, wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ClosureNewSem, 1, captures, 0, "callback_value"), op(ssa.CallValueSem, 2, [1, 0], 0, ""), op(ssa.CallSem, 3, [2], 0, "use_indirect_word")], 3)], int_type(), [callback_contract, use_contract]);
  let entry = func("indirect_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "indirect_wrapper")], 1)], int_type(), [wrap_contract]);
  let out = seminline.inline_leaves([wide_getter, callback, wrapper, entry], ["external_u64", "callback_value", "indirect_wrapper", "indirect_entry"], [[], [passing.Borrow, passing.Borrow], [passing.Borrow], [passing.Borrow]], [false, false, true, false], [false, false, true, true], [false, false, true, false], [false, false, true, false], [false, false, false, false], false, false, seminline.own_roots(4), remark.log([]));
  let calls: i32 = 0;
  for b in out.funcs[3].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "indirect_wrapper") { calls = calls + 1; } } }
  if (calls != if (indirect_case == 0) { 0 } else { 1 }) { print("known indirect return summary"); return 87; }
  indirect_case = indirect_case + 1;
 }
 let dependency_case: i32 = 1;
 while (dependency_case < 2) {
  let values = typeinfo.TypeArray(typeinfo.TypeArray { elem: wide, view: false });
  let get_contract = ssasem.Contract { name: "external_values", params: [bytes], modes: [passing.Borrow], result: values };
  let external = func("external_values", [], [], [], values, []);
  let select_contract = ssasem.Contract { name: "select_value", params: [values], modes: [passing.Borrow], result: wide };
  let selected = func("select_value", [values], [values, wide], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ConstIntIns, 1, [], 7, "")], 1)], wide, []);
  if (dependency_case == 1) {
   selected = func("select_value", [values], [values, int_type(), wide], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.ConstIntIns, 1, [], 0, ""), op(ssa.ArrayGetSem, 2, [0, 1], 0, "")], 2)], wide, []);
  }
  let use_contract = ssasem.Contract { name: "use_selected", params: [wide], modes: [passing.Value], result: int_type() };
  let wrap_contract = ssasem.Contract { name: "selected_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
  let wrapper = func("selected_wrapper", [bytes], [bytes, values, wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_values"), op(ssa.CallSem, 2, [1], 0, "select_value"), op(ssa.CallSem, 3, [2], 0, "use_selected")], 3)], int_type(), [get_contract, select_contract, use_contract]);
  let entry = func("selected_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "selected_wrapper")], 1)], int_type(), [wrap_contract]);
  let out = seminline.inline_leaves([external, selected, wrapper, entry], ["external_values", "select_value", "selected_wrapper", "selected_entry"], [[], [passing.Borrow], [passing.Borrow], [passing.Borrow]], [false, false, true, false], [false, false, true, true], [false, false, true, false], [false, false, true, false], [false, false, false, false], false, false, seminline.own_roots(4), remark.log([]));
  let calls: i32 = 0;
  for b in out.funcs[3].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "selected_wrapper") { calls = calls + 1; } } }
  if (calls != dependency_case) { print("return argument dependency"); return 88; }
  dependency_case = dependency_case + 1;
 }
 let actual_contract = ssasem.Contract { name: "clashing_consumer", params: [wide], modes: [passing.Value], result: int_type() };
 let actual = func("clashing_consumer", [], [], [], int_type(), []);
 let method = func("clashing_consumer", [wide], [wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CastSem, 1, [0], 0, "")], 1)], int_type(), []);
 let alias_contract = ssasem.Contract { name: "alias_wrapper", params: [bytes], modes: [passing.Borrow], result: int_type() };
 let alias_wrapper = func("alias_wrapper", [bytes], [bytes, wide, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "external_u64"), op(ssa.CallSem, 2, [1], 0, "clashing_consumer")], 2)], int_type(), [wide_get, actual_contract]);
 let alias_entry = func("alias_entry", [bytes], [bytes, int_type()], [block([op(ssa.ParamIns, 0, [], 0, ""), op(ssa.CallSem, 1, [0], 0, "alias_wrapper")], 1)], int_type(), [alias_contract]);
 let alias_out = seminline.inline_leaves([wide_getter, actual, method, alias_wrapper, alias_entry], ["external_u64", "clashing_consumer", "Other.clashing_consumer", "alias_wrapper", "alias_entry"], [[], [], [passing.Value], [passing.Borrow], [passing.Borrow]], [false, false, false, true, false], [false, false, false, true, true], [false, false, false, true, false], [false, false, false, true, false], [false, false, false, false, false], false, false, seminline.own_roots(5), remark.log([]));
 let alias_calls: i32 = 0;
 for b in alias_out.funcs[4].graph.blocks { for ins in b.insts { if (ins.kind_tag == ssa.CallSem && ins.str == "alias_wrapper") { alias_calls = alias_calls + 1; } } }
 if (alias_calls != 1) { print("qualified consumer alias"); return 89; }
 print("ok"); return 0;
}
`

// put becomes one store of a word through the address of its array.
const inlineWordStoreProgram = `
import "std/process";

@inline function put(own a: u8[], at: i32, v: i32): u8[] {
  let sum = (a[at] as i32 | a[at + 1] as i32 << 8 | a[at + 2] as i32 << 16 | a[at + 3] as i32 << 24) + v;
  return a.with(at, sum as u8).with(at + 1, (sum >> 8) as u8).with(at + 2, (sum >> 16) as u8).with(at + 3, (sum >> 24) as u8);
}
@noinline function sums(own a: u8[], n: i32): u8[] {
  for i in 0..n {
    a = put(a, 4 * (i & 7), i * 1000);
  }
  return a;
}
function main(): i32 {
  let a = sums(__alloc_u8(32), 24 + process.arguments().len());
  let sum = 0;
  for i in 0..8 {
    sum += a[4 * i] as i32 | a[4 * i + 1] as i32 << 8 | a[4 * i + 2] as i32 << 16;
  }
  if (sum != 300000) {
    return 1;
  }
  print("ok");
  return 0;
}
`

// A function that stores a word through the address of its array goes into its
// caller.
func TestSelfHostInlineWordStore(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(inlineWordStoreProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		if body := tailCallBody(t, string(asm), "sums"); strings.Contains(body, "__fn_put") {
			t.Errorf("%s: sums calls put:\n%s", target, body)
		}
	}
	for _, target := range selfHostFusionTargets {
		bin := e2eharness.CompileSelfHostSource(t, target, inlineWordStoreProgram, nil)
		if out, err := runScaleTarget(t, target, bin).CombinedOutput(); err != nil || !strings.HasPrefix(string(out), "ok") {
			t.Errorf("%s: %v:\n%s", target, err, out)
		}
	}
}

func TestSelfHostInlineOpaqueReturnSummary(t *testing.T) {
	dir := t.TempDir()
	e2eharness.CopySelfHostDriver(t, dir, "seminline.fern", "drivers/liftedinst.fern")
	module, err := os.OpenFile(filepath.Join(dir, "seminline.fern"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.WriteString(inlineWordFlowProbe); err != nil {
		module.Close()
		t.Fatal(err)
	}
	if err := module.Close(); err != nil {
		t.Fatal(err)
	}
	source := strings.Replace(inlineOpaqueReturnProgram, "function main(): i32 {", "function main(): i32 { let flow = seminline.test_word_flow_checks(); if (flow != 0) { return flow; }", 1)
	if source == inlineOpaqueReturnProgram {
		t.Fatal("word-flow probe entry point is missing")
	}
	if err := os.WriteFile(filepath.Join(dir, "opaque-return-summary.fern"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range selfHostFusionTargets {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CachedDriverBinFor(t, dir, "opaque-return-summary.fern", target)
			if out, err := runScaleTarget(t, target, bin).CombinedOutput(); err != nil || !strings.HasPrefix(string(out), "ok\n") {
				t.Fatalf("opaque return summary: %v\n%s", err, out)
			}
		})
	}
}

const inlineWordFlowProbe = `
function word_flow_probe_op(k: ssa.InstKind, r: i32, args: i32[], name: string): ssa.SInst {
  return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: k, result: r, args: args, imm: 0, str: name, counted: false };
}
function word_flow_probe_jump(to: i32): ssa.STerm {
  return ssa.STerm { kind_tag: ssa.BrTerm, cond: -1, target: to, t: -1, f: -1, value: -1, targets: [] };
}
function word_flow_probe_block(id: i32, preds: i32[], insts: ssa.SInst[], term: ssa.STerm): ssa.SBlock {
  return ssa.SBlock { id: id, preds: preds, insts: insts, term: term };
}
function word_flow_probe_changed(w: Words, i: i32, funcs: ssasem.Func[], fnames: util.NameIndex, owners: ResourceOwners): Words {
  return changed_words(Words { ...w }, i, call_scan(funcs[i], funcs, fnames, none_of(funcs.len()), owners));
}
function word_flow_probe_func(blocks: ssa.SBlock[]): ssasem.Func {
  let word: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: typeinfo.width_ptr(), unsigned: true, is_char: false, polymorphic: false });
  let byte: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false });
  let bytes: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte, view: false });
  return ssasem.Func { env_drops: ssasem.no_env_drops(), graph: ssa.SFunc { name: "word_flow", nparams: 1, nvals: 10, entry: 0, takes_env: false, blocks: blocks }, values: [bytes, word, word, word, word, word, word, word, word, word], params: [bytes], result: word, records: semrecords.no_records(), enums: semrecords.no_enums(), calls: ssasem.no_calls(), envs: [], anchors: [], dyns: [], shadows: [], finalizers: [], map_module: false, dbg_vals: [], dbg_names: [], dbg_pieces: [], source_positions: sourcepos.no_source(), shape_slot: false, schema_checked: false };
}
pub function test_word_flow_checks(): i32 {
  let param = word_flow_probe_op(ssa.ParamIns, 0, [], "");
  let seed = word_flow_probe_op(ssa.CallSem, 1, [0], "__raw_arr_ptr");
  let constant = word_flow_probe_op(ssa.ConstIntIns, 8, [], "");
  let entry = word_flow_probe_block(0, [], [param, seed, constant], word_flow_probe_jump(10));
  let dead = word_flow_probe_block(50, [50], [word_flow_probe_op(ssa.PhiIns, 5, [5], ""), word_flow_probe_op(ssa.CopyIns, 6, [5], ""), word_flow_probe_op(ssa.CopyIns, 7, [6], "")], word_flow_probe_jump(50));
  let ret = ssa.STerm { kind_tag: ssa.RetTerm, cond: -1, target: -1, t: -1, f: -1, value: 4, targets: [] };
  let tail = word_flow_probe_block(30, [20], [word_flow_probe_op(ssa.CopyIns, 4, [3], "")], ret);
  let middle = word_flow_probe_block(20, [10], [word_flow_probe_op(ssa.CopyIns, 3, [2], "")], word_flow_probe_jump(30));
  let first = word_flow_probe_block(10, [0], [word_flow_probe_op(ssa.CopyIns, 2, [1], "")], word_flow_probe_jump(20));
  let chain = word_flow_probe_func([entry, tail, middle, first, dead]);
  let cycle = word_flow_probe_func([entry, word_flow_probe_block(20, [10], [word_flow_probe_op(ssa.CopyIns, 3, [2], "")], word_flow_probe_jump(10)), word_flow_probe_block(10, [0, 20], [word_flow_probe_op(ssa.PhiIns, 2, [1, 3], ""), word_flow_probe_op(ssa.CopyIns, 4, [2], "")], word_flow_probe_jump(20)), dead]);
  let addresses = managed_addresses(chain, false);
  let cyclic = managed_addresses(cycle, false);
  for v in 0..addresses.len() {
    if ((addresses[v] != 0u8) != (v >= 1 && v <= 4)) { print("managed address chain"); return 101; }
    if ((cyclic[v] != 0u8) != (v == 1)) { print("managed address cycle"); return 102; }
  }
  let const_ret = ssa.STerm { ...ret, value: 8 };
  let const_tail = word_flow_probe_block(30, [20], [word_flow_probe_op(ssa.CopyIns, 4, [3], ""), word_flow_probe_op(ssa.CallSem, -1, [8], "consume_word")], const_ret);
  let mixed = word_flow_probe_func([entry, const_tail, middle, first, dead]);
  let read_tail = word_flow_probe_block(30, [20], [word_flow_probe_op(ssa.CopyIns, 4, [3], ""), word_flow_probe_op(ssa.CallSem, -1, [4], "consume_word")], const_ret);
  let consumed = word_flow_probe_func([entry, read_tail, middle, first, dead]);
  let owners = resource_owners([]);
  let names = util.name_index([]);
  for f in [chain, cycle, mixed, consumed] {
    let checked = ssadeps.check_graph(f.graph);
    if (checked.why != "") { print(checked.why); return 90; }
    let read = read_word_values(f, [], names, [], owners);
    if (read.len() != 10) { print("word flow length"); return 91; }
    for v in 0..read.len() {
      if (((read[v] & 2u8) != 0u8) != (v >= 1 && v <= 4)) { print("word flow closure"); return 92; }
    }
  }
  if (!returns_word(chain, [], names, [], owners) || returns_word(mixed, [], names, [], owners)) { print("word flow return"); return 94; }
  if (calls_with_read_word(mixed, [], names, [], owners) || !calls_with_read_word(consumed, [], names, [], owners)) { print("word flow consumer"); return 95; }
  let zero = word_flow_probe_block(0, [], [param, word_flow_probe_op(ssa.ConstIntIns, 1, [], ""), constant], word_flow_probe_jump(10));
  let unseeded = word_flow_probe_func([zero, tail, middle, first, dead]);
  if (read_word_values(unseeded, [], names, [], owners).len() != 0) { print("unseeded word flow"); return 93; }
  if (call_scan(unseeded, [], names, [], owners).seeded || !call_scan(chain, [], names, [], owners).seeded) { print("seeded word flow"); return 103; }
  let call_a = word_flow_probe_op(ssa.CallSem, 1, [0], "a");
  let caller = word_flow_probe_func([word_flow_probe_block(0, [], [param, call_a], ssa.STerm { ...ret, value: 1 })]);
  let fnames = util.name_index(["a", "b", "c"]);
  let before = [chain, caller, mixed];
  let after = [mixed, caller, chain];
  let found = returned_words(before, fnames, owners);
  if (!found.found[0] || !found.found[1] || found.found[2]) { print("word flow caller"); return 96; }
  let whole = returned_words(after, fnames, owners).found;
  let again = current_words(word_flow_probe_changed(word_flow_probe_changed(found, 0, after, fnames, owners), 2, after, fnames, owners), after, fnames, owners).found;
  if (whole[0] || whole[1] || !whole[2] || again[0] != whole[0] || again[1] != whole[1] || again[2] != whole[2]) { print("incremental word flow"); return 97; }
  let kept = returned_words_since(before, fnames, owners, found.found, [false, false, false], found.callers, found.sources, found.seeded);
  if (!kept[0] || !kept[1] || kept[2]) { print("unchanged word flow"); return 98; }
  let call_c = word_flow_probe_op(ssa.CallSem, 1, [0], "c");
  let caller_c = word_flow_probe_func([word_flow_probe_block(0, [], [param, call_c], ssa.STerm { ...ret, value: 1 })]);
  let s1 = returned_words([chain, caller, mixed], fnames, owners);
  let s2 = current_words(word_flow_probe_changed(s1, 1, [chain, caller_c, mixed], fnames, owners), [chain, caller_c, mixed], fnames, owners);
  let s3 = current_words(word_flow_probe_changed(s2, 2, [chain, caller_c, chain], fnames, owners), [chain, caller_c, chain], fnames, owners);
  if (!s1.found[1] || s2.found[1] || !s3.found[1] || !s3.found[2]) { print("relinked word flow"); return 99; }
  let call_b = word_flow_probe_op(ssa.CallSem, 1, [0], "b");
  let caller_b = word_flow_probe_func([word_flow_probe_block(0, [], [param, call_b], ssa.STerm { ...ret, value: 1 })]);
  let c1 = returned_words([caller_c, caller, chain], fnames, owners);
  let c2 = current_words(word_flow_probe_changed(c1, 0, [caller_b, caller, chain], fnames, owners), [caller_b, caller, chain], fnames, owners);
  if (!c1.found[0] || !c1.found[1] || c2.found[0] || c2.found[1] || !c2.found[2]) { print("cycle word flow"); return 100; }
  return 0;
}
`

const inlineParentClosureOwnerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
struct Owner { h: u64, keep: () => usize }
function count(o: Owner): i32 { return byte_at(o.h as usize); }
@noinline function make(h: usize): Owner { let keep: Blk = Blk { h: h }; return Owner { h: h as u64, keep: (): usize => { return keep.h; } }; }
function main(): i32 {
 let h: usize = unsafe { __alloc(8) };
 unsafe { __store_u8(h, 1); }
 let o: Owner = make(h);
 let n: i32 = count(o);
 if (n != 1) { return n; }
 print("ok");
 return 0;
}
`

const inlineUnusedFinalizerArgumentProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Source { h: usize }
impl mem.Drop for Source { function (self: Source) drop(): () { unsafe { __store_u8(self.h, 9); } } }
struct Borrowed { h: usize, out: usize }
impl mem.Drop for Borrowed { function (self: Borrowed) drop(): () { for i in 0..byte_at(self.h) { unsafe { __store_u8(self.out, 1); } } } }
@noinline function borrowed(s: Source, out: usize): Borrowed { return Borrowed { h: s.h, out: out }; }
@noinline function ignore(b: Borrowed): i32 { return 0; }
@noinline function make_source(h: usize): Source { return Source { h: h }; }
function wrap(s: Source, out: usize): i32 { return ignore(borrowed(s, out)); }
function main(): i32 {
 let h: usize = unsafe { __alloc(8) };
 let out: usize = unsafe { __alloc(8) };
 unsafe { __store_u8(out, 0); }
 unsafe { __store_u8(h, 1); }
 let s: Source = make_source(h);
 let n: i32 = wrap(s, out);
 let got: i32 = byte_at(out);
 if (n != 0 || got != 1) { return got; }
 print("ok");
 return 0;
}
`

const inlineUnusedRecordWordOwnerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
struct Holder { b: Blk }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
@noinline function read_handle(b: Blk): u64 { return b.h as u64; }
@noinline function consume(h: u64): i32 { return byte_at(h as usize); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function count(b: Blk): i32 { let h: u64 = read_handle(b); let unused: Holder = Holder { b: b }; return consume(h); }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) }; unsafe { __store_u8(h, 1); }
  let b: Blk = make(h); let n: i32 = count(b);  if (n != 1) { return n; } print("ok"); return 0;
}
`

const inlineUnusedTupleWordOwnerProgram = `import "core/mem";
@noinline function byte_at(h: usize): i32 { unsafe { return __load_u8(h) as i32; } }
struct Blk { h: usize }
struct Holder { b: Blk }
impl mem.Drop for Blk { function (self: Blk) drop(): () { unsafe { __store_u8(self.h, 9); } } }
@noinline function read_handle(b: Blk): u64 { return b.h as u64; }
@noinline function consume(h: u64): i32 { return byte_at(h as usize); }
@noinline function make(h: usize): Blk { return Blk { h: h }; }
function count(b: Blk): i32 { let h: u64 = read_handle(b); let unused: (Blk, i32) = (b, 0); return consume(h); }
function main(): i32 {
  let h: usize = unsafe { __alloc(8) }; unsafe { __store_u8(h, 1); }
  let b: Blk = make(h); let n: i32 = count(b);  if (n != 1) { return n; } print("ok"); return 0;
}
`
