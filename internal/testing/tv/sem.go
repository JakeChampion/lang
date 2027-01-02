package tv

import (
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The semantic graph has whole values: an array, a record or a string is one
// value, and no instruction changes the value of an operand. The one exception
// is a number in an array, which some builtins write in place. ParseSem gives
// each semantic change as a change of the machine SSA, so that ProveSSA can
// prove it. In that form an instruction is one of these:
//
//   - `pure`: the result comes from the operands only.
//   - `read`: the result also comes from the numbers in the arrays.
//   - `call`: an effect that can write a number into an array.
//   - `still`: each other effect.

// SemProvedPasses are the semantic passes that the prover validates.
var SemProvedPasses = []string{"cse", "fold-constants", "hoist", "hoist-merged", "lent-rereads", "prune", "sink", "sink-to-uses"}

// ParseSem reads each semantic change that the compiler wrote to `stderr`. The
// compiler can build more than one module, such as the program and the runtime.
// It writes what the functions of a module call before the changes of the module.
func ParseSem(stderr string) ([]SSAChange, error) {
	var out []SSAChange
	for _, module := range modules(stderr) {
		changes, err := parseChanges(module, "sem")
		if err != nil {
			return nil, err
		}
		writers, err := parseWriters(module)
		if err != nil {
			return nil, err
		}
		for _, c := range changes {
			free := max(c.Before.values(), c.After.values())
			types := map[int]string{}
			for _, f := range []*SSAFunc{&c.Before, &c.After} {
				t := &translation{writers: writers, types: types, lends: map[int]int{}, def: map[int]SSAInst{}, free: free}
				if *f, err = t.semantic(*f); err != nil {
					return nil, fmt.Errorf("%s: %s: %w", c.Pass, f.Name, err)
				}
			}
			c.Typed = typeSpans(types)
			out = append(out, c)
		}
	}
	return out, nil
}

// integer has the bits and the sign of an integer type. The register holds a
// number as 64 bits, and a smaller number as a number of its type.
type integer struct {
	bits   int
	signed bool
}

var integerTypes = map[string]integer{
	"i8": {8, true}, "i16": {16, true}, "i32": {32, true}, "i64": {64, true}, "isize": {64, true},
	"u8": {8, false}, "u16": {16, false}, "u32": {32, false}, "u64": {64, false}, "usize": {64, false},
}

func (n integer) span() interval {
	if n.bits == 64 {
		return whole
	}
	if n.signed {
		return interval{-1 << (n.bits - 1), 1<<(n.bits-1) - 1}
	}
	return interval{0, 1<<n.bits - 1}
}

// typeSpans has the numbers that the type of each value permits.
func typeSpans(types map[int]string) map[int]interval {
	out := map[int]interval{}
	for v, ty := range types {
		if ty == "bool" {
			out[v] = interval{0, 1}
		} else if n, ok := integerTypes[ty]; ok {
			out[v] = n.span()
		}
	}
	return out
}

// integerOperators have the operation of the machine SSA. A division, a shift
// and an order also have a sign.
var integerOperators = map[string]string{
	"+": "add", "-": "sub", "*": "mul", "&": "and", "|": "or", "^": "xor", "<<": "shl", ">>": "shr", "/": "div", "%": "rem",
	"==": "eq", "!=": "ne", "<": "lt", "<=": "le", ">": "gt", ">=": "ge",
}

// arithmetic gives an operation on integers as one of the machine SSA. It is
// false for each other operation.
func (t *translation) arithmetic(d SSAInst, operator, from, ty string) bool {
	n, known := integerTypes[from]
	if d.Imm != 0 || !known && from != "bool" {
		return false
	}
	to, wrap := integerTypes[ty]
	emit := func(kind, op, text string, wrap bool, args ...int) {
		v := d.Result
		if wrap {
			v = t.next
			t.next++
		}
		imm := int64(0)
		if kind == "binary" && n.bits == 64 {
			imm = 64
		}
		t.out = append(t.out, SSAInst{Kind: kind, Op: op, Result: v, Imm: imm, Text: text, Args: args})
		if wrap {
			t.out = append(t.out, SSAInst{Kind: "unary", Op: "int_cast", Result: d.Result, Text: "int_cast:" + ty, Args: []int{v}})
		}
	}
	switch op := integerOperators[operator]; {
	case d.Kind == "cast" && wrap && to.bits < 64:
		emit("unary", "int_cast", "int_cast:"+ty, false, d.Args...)
	case d.Kind == "cast" && wrap:
		emit("copy", "", "", false, d.Args...)
	case d.Kind == "unary" && d.Text == "!":
		emit("unary", "not", "", false, d.Args...)
	case d.Kind == "unary" && d.Text == "-" && known:
		zero := t.next
		t.next++
		t.out = append(t.out, SSAInst{Kind: "const_int", Result: zero})
		emit("binary", "sub", "", n.bits < 64, zero, d.Args[0])
	case d.Kind != "binary" || op == "" || len(d.Args) != 2:
		return false
	default:
		switch op {
		case "shr", "div", "rem", "lt", "le", "gt", "ge":
			if n.signed {
				op += "_s"
			} else {
				op += "_u"
			}
		}
		emit("binary", op, "", wrap && n.bits < 64, d.Args...)
	}
	return true
}

// modules cuts the dump before the first calls of each module.
func modules(stderr string) []string {
	var out []string
	start, at, changed := 0, 0, false
	for line := range strings.Lines(stderr) {
		switch {
		case strings.HasPrefix(line, "fern-tv sem "):
			changed = true
		case changed && strings.HasPrefix(line, "fern-tv calls "):
			out = append(out, stderr[start:at])
			start, changed = at, false
		}
		at += len(line)
	}
	return append(out, stderr[start:])
}

// quiet has the builtins that write no number into an array of the program. A
// builtin that is not here counts as a writer.
var quiet = words(`Reader.close Reader.drop_cache Reader.dup_onto Reader.fdatasync Reader.flags Reader.fsync Reader.isatty
	Reader.read_chunk Reader.read_chunk_bytes Reader.seek Reader.stat Reader.syncfs __aes_ctr32 __aes_expand_key
	__aes_gcm_open_into __aes_gcm_seal_into __alloc __alloc_bool __alloc_f64 __alloc_i16 __alloc_i32
	__alloc_i32_uninit __alloc_i64 __alloc_len __alloc_u16 __alloc_u8 __arr_push_shared_bytes
	__arr_push_shared_count __ascii_run __bsd_sum __bsd_sum_bytes __bytes_data __bytes_into __bytes_owned
	__bytes_range __chacha20_poly1305_open_into __chacha20_poly1305_seal_into __chacha20_xor_into
	__count_below_u64 __count_byte __crc32_cksum __crc32_cksum_array __crc32_ieee_array __ct_public __fd_close
	__fern_arr_dec __fern_box_free __fern_drop_arr_ptr __fern_oob_abort __fern_rc_dec __fern_rc_inc
	__fern_rc_is_unique __fern_slice_abort __fern_str_dec __fern_str_free __free __heap_adopt __heap_alloc_count
	__heap_bump_bytes __inner_mul_add_f64 __load_i32 __load_i64 __load_ptr __load_u16 __load_u8 __map_hash_seed
	__memchr __memchr_bytes __mismatch __mismatch_bytes __mismatch_bytes_str __mont_mul __raw_alloc
	__raw_arr_box __raw_array __raw_bytes __raw_environ __raw_load8 __raw_load_ptr __raw_scratch __raw_string
	__raw_task_state __raw_utf8_blocks __raw_vdso __raw_vg_request __rc_underflow_count __rmemchr __scan_masks
	__scan_set __scan_set_bytes __sha1_hw __sha1_hw_blocks __sha256_hw __sha256_hw_blocks
	__sha256_hw_digest_block __stack_left __str_bytes __str_hash __sum_bytes __sum_bytes_array __task_cur
	__task_fd_gen __task_free __task_inline __task_new __task_set_cancelled __task_set_ready __task_timeout
	__task_until __task_wait __tcp_close_unchecked __worker_exit __worker_reap __worker_region __worker_unmap
	access args chdir chmod chmod_at chown_at clock_resolution clock_set clone_file config_get cpu_count
	create_dir create_dir_all create_link create_symlink disable_core_dumps env environ eprint exit getcwd
	getegid geteuid getgid getgroups getuid getxattr getxattr_bytes hostname isatty lgetxattr lgetxattr_bytes
	lsetxattr lsetxattr_bytes lstat mknod monotonic_ns mounts now_ns now_unix_ms open_appender open_dir
	open_exclusive open_reader open_reader_with open_writer open_writer_with pipe poll prctl_query print
	priority proc_exec_as proc_fork proc_waitpid_status process_alive putchar random_bytes random_i32
	reactor_ctl reactor_new read_dir read_dir_all read_dir_bytes read_dir_ino read_dir_ino_all
	read_dir_ino_all_bytes read_dir_ino_bytes read_file read_file_bytes read_link read_link_bytes remove_dir
	remove_dir_all remove_file rename rename_exchange rename_noreplace ring_ctl rlimit_nofile secret_lock
	secret_map secret_unmap set_args set_extproc set_file_times set_priority set_process_group set_window_size
	setxattr setxattr_bytes signal_catch signal_catch_interrupting signal_default signal_disposition
	signal_ignore signal_mask signal_raise signal_send signal_taken sleep_ms sleep_ns stat statfs stderr stdin
	stdout string_from_bytes_range_unchecked string_from_bytes_unchecked subprocess sync tcp_accept
	tcp_accept_with tcp_close tcp_connect_with tcp_ktls tcp_listen_with tcp_local_port tcp_pollable tcp_send_buf
	tcp_send_bytes tcp_sendfile tcp_socket_ctl temp_dir termios_get termios_set timer_fd truncate udp_bind
	udp_bind_shared udp_bind_with udp_connect udp_multicast udp_sendto_bytes umask uname_field unix_connect
	unix_listen window_size write write_file write_file_bytes write_file_exec`)

// quietFamilies are the starts of the names of such builtins. An area, a pair
// and a scalar are words that no array holds.
var quietFamilies = []string{
	"Dir.", "Writer.", "buf_", "__area_", "__pair_", "__scalar_", "__word_as:", "__sem_unique$", "__sem_env_take$", "__sem_bswap", "__sem_byte_view_",
	"__sem_adopt_", "__sem_root_", "__sem_send_", "__fern_arr_fill",
}

func isQuiet(name string) bool {
	if lanes, op, ok := strings.Cut(strings.TrimPrefix(name, "__"), "_"); ok && isLanes(lanes) {
		return !strings.HasPrefix(op, "store")
	}
	return quiet[name] || pureCalls[name] || slices.ContainsFunc(quietFamilies, func(s string) bool { return strings.HasPrefix(name, s) })
}

// pureLanes is whether the builtin gives lanes or a lane from its operands only.
func pureLanes(name string) bool {
	lanes, op, ok := strings.Cut(strings.TrimPrefix(name, "__"), "_")
	return ok && isLanes(lanes) && !strings.HasPrefix(op, "store") && !strings.HasPrefix(op, "load") && !strings.HasPrefix(op, "at")
}

// pureCalls give a result that comes from the operands only.
var pureCalls = words(`__raw_arr_ptr __raw_data __mulhi_u64 __clz32 __ctz32 __popcount32 __clz64 __ctz64 __popcount64
	__sqrt_f64 __floor_f64 __ceil_f64 __round_f64 __trunc_f64 __abs_f64 __fma_f64 __fma_f32
	f32_bits f32_from_bits f64_bits f64_from_bits`)

// writers has each function of the module, and whether it can write a number
// into an array.
type writers map[string]bool

func (w writers) writes(callee string) bool {
	if writes, ok := w[callee]; ok {
		return writes
	}
	return !isQuiet(callee)
}

// parseWriters finds the writers from what each function calls.
func parseWriters(stderr string) (writers, error) {
	out, calls := writers{}, map[string][]string{}
	name, open := "", false
	for line := range strings.Lines(stderr) {
		line = strings.TrimSuffix(line, "\n")
		if of, ok := strings.CutPrefix(line, "fern-tv calls "); ok {
			name, open = of, true
			out[name] = false
		} else if line == "fern-tv end" {
			open = false
		} else if callee, ok := strings.CutPrefix(line, "calls "); ok && open {
			calls[name] = append(calls[name], callee)
		} else if open {
			return nil, fmt.Errorf("calls of %s: %q", name, line)
		}
	}
	for changed := true; changed; {
		changed = false
		for name, callees := range calls {
			if !out[name] && slices.ContainsFunc(callees, out.writes) {
				out[name], changed = true, true
			}
		}
	}
	return out, nil
}

// semOperator and semType are the two parts of the operation in the dump.
func semOperation(d SSAInst) (operator, ty string, err error) {
	operator, code, ok := strings.Cut(d.Op, ":")
	if !ok {
		return "", "", fmt.Errorf("an operation with no type: %q", d.Op)
	}
	text, err := hex.DecodeString(code)
	return operator, string(text), err
}

// pureKinds are the instructions whose result comes from the operands only.
var pureKinds = words(`record_get tuple_get variant_get variant_is variant_up variant_as length str_index
	binary unary cast const_str const_float zero str_bytes str_byte_view array_lend
	record_new tuple_new variant_new closure_new`)

// sharedKinds have the meaning that they have in the machine SSA.
var sharedKinds = words(`const_int const_bool const_i64 param copy phi line`)

// values is the first number that is above each value.
func (f SSAFunc) values() int {
	n := 0
	for _, b := range f.Blocks {
		for _, d := range b.Insts {
			n = max(n, d.Result+1)
		}
	}
	return n
}

// semantic gives the graph in the form that ProveSSA reads. Its new values have
// the numbers from `free`.
func (t *translation) semantic(f SSAFunc) (SSAFunc, error) {
	for _, b := range f.Blocks {
		for _, d := range b.Insts {
			_, ty, err := semOperation(d)
			if err != nil {
				return f, err
			}
			t.types[d.Result] = ty
			t.def[d.Result] = d
			if d.Kind == "array_lend" {
				t.lends[d.Result] = d.Args[0]
			}
		}
	}
	f = f.clone()
	for i := range f.Blocks {
		insts := f.Blocks[i].Insts
		t.out = make([]SSAInst, 0, len(insts))
		for _, d := range insts {
			t.add(d)
		}
		f.Blocks[i].Insts = t.out
	}
	return f, nil
}

type translation struct {
	writers writers
	types   map[int]string
	def     map[int]SSAInst
	// lends has the array of each value that lends a whole array.
	lends map[int]int
	// free is above each value of the two graphs, and next is the next new value.
	free, next int
	out        []SSAInst
}

// newValues is above the count of the new values for one instruction.
const newValues = 8

func (t *translation) add(d SSAInst) {
	// The new values for a result have the same numbers in the two graphs.
	t.next = t.free + newValues*d.Result
	operator, ty, _ := semOperation(d)
	from := ""
	if len(d.Args) > 0 {
		from = t.types[d.Args[0]]
	}
	array, lent := 0, false
	if len(d.Args) > 0 {
		array, lent = t.lends[d.Args[0]]
	}
	emit := func(kind, op string, result int, args ...int) {
		t.out = append(t.out, SSAInst{Kind: kind, Op: op, Result: result, Args: args, Imm: d.Imm, Text: d.Text, Counted: d.Counted})
	}
	lane, isLane := t.laneOf(d)
	args := slices.Clone(d.Args)
	if lent && (d.Kind == "length" || d.Kind == "array_get") {
		args[0] = array
	}
	switch {
	case sharedKinds[d.Kind]:
		d.Op = ""
		if n, ok := wideNumber(d, ty); ok {
			d.Imm, d.Text = n, ""
		} else if x, ok := floatNumber(d, ty); ok {
			d.Kind, d.Imm, d.Text = "const_float", 0, strconv.FormatInt(int64(math.Float64bits(x)), 10)
		}
		t.out = append(t.out, d)
	case t.arithmetic(d, operator, from, ty) || t.floats(d, operator, from, ty):
	case d.Kind == "length":
		emit("pure", "length", d.Result, args...)
	case d.Kind == "array_get" || d.Kind == "str_index":
		t.access(d, ty, args)
	case d.Kind == "record_new" && d.Imm > 0:
		// The immediate is the value that the new record comes from.
		args = append(args, int(d.Imm)-1)
		d.Imm = 0
		emit("pure", d.Kind+" "+ty, d.Result, args...)
	case pureKinds[d.Kind]:
		emit("pure", strings.Join([]string{d.Kind, operator, from, ty}, " "), d.Result, d.Args...)
	case isLane:
		t.out = append(t.out, SSAInst{Kind: "copy", Result: d.Result, Args: []int{lane}})
	case d.Kind == "call" && (pureCalls[d.Text] || pureLanes(d.Text)):
		emit("pure", "call", d.Result, d.Args...)
	case d.Kind == "map_slot_get":
		emit("read", d.Kind+" "+ty, d.Result, d.Args...)
	case d.Kind == "call" && loadBytes[d.Text] > 0:
		d.Text, d.Imm = "", loadBytes[d.Text]
		emit("read", "load", d.Result, d.Args...)
	case d.Kind == "call" && wordBytes[d.Text] > 0 && lent:
		t.word(d)
	case d.Kind == "call_value" || d.Kind == "call" && (t.writers.writes(d.Text) || t.callsBack(d)):
		emit("call", d.Kind+" "+ty, d.Result, d.Args...)
	default:
		emit("still", d.Kind+" "+ty, d.Result, d.Args...)
	}
}

// wideNumber is the number of a literal that has its digits as text.
func wideNumber(d SSAInst, ty string) (int64, bool) {
	if _, ok := integerTypes[ty]; !ok || d.Kind != "const_int" || d.Text == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(d.Text, 0, 64); err == nil {
		return n, true
	}
	n, err := strconv.ParseUint(d.Text, 0, 64)
	return int64(n), err == nil
}

// floatNumber is the number of a float literal. An f32 has the nearest number
// that an f32 holds.
func floatNumber(d SSAInst, ty string) (float64, bool) {
	if ty != "f32" && ty != "f64" || d.Kind != "const_int" {
		return 0, false
	}
	if d.Text == "" {
		return float64(d.Imm), true
	}
	x, err := strconv.ParseFloat(d.Text, 64)
	if ty == "f32" {
		x = float64(float32(x))
	}
	return x, err == nil
}

// floatOperators have the operation of the machine SSA on two f64. The one on
// two f32 has a different start.
var floatOperators = map[string]string{
	"+": "add", "-": "sub", "*": "mul", "/": "div", "==": "eq", "!=": "ne", "<": "lt", "<=": "le", ">": "gt", ">=": "ge",
}

// floats gives an operation on floats as one of the machine SSA. It is false
// for each other operation.
func (t *translation) floats(d SSAInst, operator, from, ty string) bool {
	if d.Imm != 0 || from != "f32" && from != "f64" {
		return false
	}
	start := "f"
	if from == "f32" {
		start = "fs_"
	}
	out := SSAInst{Kind: d.Kind, Result: d.Result, Args: d.Args}
	switch op := floatOperators[operator]; {
	case d.Kind == "binary" && op != "" && len(d.Args) == 2:
		out.Op = start + op
	case d.Kind == "unary" && d.Text == "-":
		out.Op = start + "neg"
	case d.Kind == "cast" && from == "f64" && ty == "f32":
		out.Kind, out.Op = "unary", "fs_narrow"
	case d.Kind == "cast" && (ty == "f64" || ty == "f32"):
		out.Kind = "copy"
	default:
		return false
	}
	t.out = append(t.out, out)
	return true
}

// laneOf gives the operand that a read of one lane gives, when the lanes come
// from a builtin that puts each operand in one lane.
func (t *translation) laneOf(d SSAInst) (int, bool) {
	lanes, ok := strings.CutSuffix(d.Text, "_lane")
	if !ok || d.Kind != "call" || len(d.Args) != 2 {
		return 0, false
	}
	built, k := t.source(d.Args[0]), t.source(d.Args[1])
	if built.Kind != "call" || built.Text != lanes+"_of" || k.Kind != "const_int" || k.Text != "" || k.Imm < 0 || int(k.Imm) >= len(built.Args) {
		return 0, false
	}
	return built.Args[k.Imm], true
}

// source is the instruction that gives `v`, before its copies.
func (t *translation) source(v int) SSAInst {
	for range len(t.def) {
		d := t.def[v]
		if d.Kind != "copy" && d.Kind != "phi" || len(d.Args) != 1 {
			return d
		}
		v = d.Args[0]
	}
	return SSAInst{}
}

// callsBack is whether the call gets a function, which a builtin can call.
func (t *translation) callsBack(d SSAInst) bool {
	_, ours := t.writers[d.Text]
	return !ours && slices.ContainsFunc(d.Args, func(a int) bool { return strings.Contains(t.types[a], "=>") })
}

// access makes an access a check of its index and a read. An immediate that is
// not 0 says which part of the check is not there.
func (t *translation) access(d SSAInst, ty string, args []int) {
	const unchecked, checkOnly = 1, 2
	kind := "pure"
	if d.Kind == "array_get" && numeric(ty) && d.Imm != checkOnly {
		kind = "read"
	}
	if d.Imm == checkOnly {
		// No instruction reads the result.
		d.Imm = 0
	}
	if d.Imm != unchecked {
		t.out = append(t.out, SSAInst{Kind: "still", Op: "check " + d.Kind, Result: -1, Imm: d.Imm, Args: args})
	}
	t.out = append(t.out, SSAInst{Kind: kind, Op: d.Kind + " " + ty, Result: d.Result, Args: args, Text: d.Text})
}

// numeric is whether the builtins that write into an array can write an element
// of this type.
func numeric(ty string) bool {
	switch ty {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "usize", "isize", "f16", "bf16", "f32", "f64", "bool", "char":
		return true
	}
	return isLanes(ty)
}

// isLanes is whether the name is that of a lane type, such as `f32x4`.
func isLanes(name string) bool {
	elem, count, ok := strings.Cut(name, "x")
	return ok && elem != "" && count != "" && strings.Trim(elem, "abcdefghijklmnopqrstuvwxyz0123456789") == "" && strings.Trim(count, "0123456789") == ""
}

var loadBytes = map[string]int64{"__load_u16": 2, "__load_i32": 4, "__load_i64": 8}

var wordBytes = map[string]int64{"__sem_byte_view_word2": 2, "__sem_byte_view_word4": 4, "__sem_byte_view_word8": 8}

// word is a read of a word of bytes from a lend of an array: a load at the
// index from the first element.
func (t *translation) word(d SSAInst) {
	add := func(kind, op string, imm int64, text string, args ...int) int {
		t.out = append(t.out, SSAInst{Kind: kind, Op: op, Result: t.next, Imm: imm, Text: text, Args: args})
		t.next++
		return t.next - 1
	}
	start := add("pure", "call", 0, "__raw_arr_ptr", t.lends[d.Args[0]])
	first := add("binary", "add", 64, "", start, add("const_int", "", 8, ""))
	at := add("binary", "add", 64, "", first, d.Args[1])
	t.out = append(t.out, SSAInst{Kind: "read", Op: "load", Result: d.Result, Imm: wordBytes[d.Text], Args: []int{at}})
}

func semanticCheck(d *SSAInst) bool {
	return d.Kind == "still" && d.Result < 0 && strings.HasPrefix(d.Op, "check ")
}

// canOnlyFail is whether the effect gives a new value or stops the program, and
// does nothing else. Two such effects can change places.
func canOnlyFail(d *SSAInst) bool {
	kind, _, _ := strings.Cut(d.Op, " ")
	switch kind {
	case "check", "with", "append", "truncate", "array_new":
		return d.Kind == "still"
	}
	return false
}

// checksInOrder gives the graph `a` the order of `b` for the effects that can
// change places.
func checksInOrder(b, a SSAFunc) SSAFunc {
	a = a.clone()
	for i := range a.Blocks {
		want, have := effectRuns(b.Blocks[i]), effectRuns(a.Blocks[i])
		if len(want) != len(have) {
			continue
		}
		for k := range have {
			order := texts(want[k])
			if slices.Equal(order, texts(have[k])) || !slices.Equal(slices.Sorted(slices.Values(order)), slices.Sorted(slices.Values(texts(have[k])))) {
				continue
			}
			sorted := make([]SSAInst, len(order))
			for n, d := range want[k] {
				sorted[n] = *d
			}
			for n, d := range have[k] {
				*d = sorted[n]
			}
		}
	}
	return a
}

func texts(insts []*SSAInst) []string {
	out := make([]string, len(insts))
	for i, d := range insts {
		out[i] = d.String()
	}
	return out
}

// effectRuns has the effects between each two that cannot change places.
func effectRuns(b SSABlock) [][]*SSAInst {
	runs := [][]*SSAInst{nil}
	for k := range b.Insts {
		if d := &b.Insts[k]; canOnlyFail(d) {
			runs[len(runs)-1] = append(runs[len(runs)-1], d)
		} else if classOf(*d) == effect && d.Kind != "line" {
			runs = append(runs, nil)
		}
	}
	return runs
}
