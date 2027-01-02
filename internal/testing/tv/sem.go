package tv

import (
	"encoding/hex"
	"fmt"
	"slices"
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
var SemProvedPasses = []string{"cse", "lent-rereads", "prune", "sink", "sink-to-uses"}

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
			// A value that one graph gets from the translation has a number that is
			// free in both.
			free := max(c.Before.values(), c.After.values())
			for _, f := range []*SSAFunc{&c.Before, &c.After} {
				if *f, err = semantic(*f, writers, free); err != nil {
					return nil, fmt.Errorf("%s: %s: %w", c.Pass, f.Name, err)
				}
			}
			out = append(out, c)
		}
	}
	return out, nil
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
func semantic(f SSAFunc, w writers, free int) (SSAFunc, error) {
	t := &translation{writers: w, types: map[int]string{}, lends: map[int]int{}, next: free}
	for _, b := range f.Blocks {
		for _, d := range b.Insts {
			_, ty, err := semOperation(d)
			if err != nil {
				return f, err
			}
			t.types[d.Result] = ty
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
	// lends has the array of each value that lends a whole array.
	lends map[int]int
	next  int
	out   []SSAInst
}

func (t *translation) add(d SSAInst) {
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
	args := slices.Clone(d.Args)
	if lent && (d.Kind == "length" || d.Kind == "array_get") {
		args[0] = array
	}
	switch {
	case sharedKinds[d.Kind]:
		d.Op = ""
		t.out = append(t.out, d)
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
	first := add("pure", "binary + usize usize", 0, "", start, add("const_int", "", 8, ""))
	at := add("pure", "binary + usize usize", 0, "", first, add("pure", "cast none "+t.types[d.Args[1]]+" usize", 0, "", d.Args[1]))
	t.out = append(t.out, SSAInst{Kind: "read", Op: "load", Result: d.Result, Imm: wordBytes[d.Text], Args: []int{at}})
}

func semanticCheck(d *SSAInst) bool {
	return d.Kind == "still" && d.Result < 0 && strings.HasPrefix(d.Op, "check ")
}
