package interp

import (
	"errors"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

const rawMemSrc = `
struct Pair { a: i32, b: i32 }

function same_place(x: Pair, y: Pair): i32 {
  unsafe {
    if x as usize == y as usize { return 1; }
  }
  return 0;
}

function struct_has_one_address(): i32 {
  let p = Pair { a: 1, b: 2 };
  let q = p;
  return same_place(p, q) + same_place(q, p);
}

function structs_have_two_addresses(): i32 {
  return same_place(Pair { a: 1, b: 2 }, Pair { a: 1, b: 2 });
}

function read_struct_address(): i32 {
  let p = Pair { a: 1, b: 2 };
  let n: i32 = 0;
  unsafe {
    n = __load_i32(p as usize);
  }
  return n;
}

function byte_zero_extends(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(1);
    __store_u8(p, 0 - 1);
    n = __load_u8(p);
    __free(p, 1);
  }
  return n;
}

function word_sign_extends(): i64 {
  let n: i64 = 0;
  unsafe {
    let p: usize = __alloc(8);
    __store_i64(p, 0 - 1);
    n = __load_i32(p) as i64;
    __free(p, 8);
  }
  return n;
}

function pointer_round_trips(): usize {
  let q: usize = 0;
  unsafe {
    let p: usize = __alloc(__ptr_width());
    __store_ptr(p, p);
    q = __load_ptr(p) - p;
    __free(p, __ptr_width());
  }
  return q;
}

function reuse_is_zeroed(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(24);
    __memset(p, 255, 24);
    __free(p, 24);
    let q: usize = __alloc(20);
    n = __load_i32(q + 16 as usize);
    __free(q, 20);
  }
  return n;
}

function copy_moves_bytes(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(8);
    let q: usize = __alloc(8);
    __store_i32(p + 4 as usize, 70000);
    __memcpy(q, p, 8);
    n = __load_i32(q + 4 as usize);
    __free(q, 8);
    __free(p, 8);
  }
  return n;
}

function copy_view(n: i32): i32 {
  let bytes: u8[] = [3u8, 7u8, 12u8];
  unsafe {
    let p = __alloc(4);
    __memcpy(p + 1 as usize, __bytes_data(bytes[1:]), n);
    let value = __load_i32(p);
    __free(p, 4);
    return value;
  }
}

function copy_view_prefix(): i32 { return copy_view(1); }
function copy_empty(): i32 { return copy_view(0); }
function copy_past_view(): i32 { return copy_view(3); }

function copy_to(dst: [u8], n: i32): i32 {
  unsafe {
    let p = __alloc(4);
    __memcpy(__bytes_data(dst), p, n);
    __free(p, 4);
  }
  return 0;
}

function copy_past_destination(): i32 {
  let bytes: u8[] = [3u8, 7u8, 12u8];
  return copy_to(bytes[1:], 3);
}

function copy_to_string(): i32 { return copy_to("abcd".as_bytes()[1:], 2); }

function null_free(): i32 {
  unsafe {
    __free(0 as usize, 8);
  }
  return 0;
}

function double_free(): i32 {
  unsafe {
    let p: usize = __alloc(4);
    __free(p, 4);
    __free(p, 4);
  }
  return 0;
}

function wrong_size_free(): i32 {
  unsafe {
    let p: usize = __alloc(4);
    __free(p, 8);
  }
  return 0;
}

function interior_free(): i32 {
  unsafe {
    let p: usize = __alloc(8);
    __free(p + 4 as usize, 4);
  }
  return 0;
}

function read_past_end(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(6);
    n = __load_i32(p + 4 as usize);
  }
  return n;
}

function read_after_free(): i32 {
  let n: i32 = 0;
  unsafe {
    let p: usize = __alloc(4);
    __free(p, 4);
    n = __load_i32(p);
  }
  return n;
}

function read_null(): i32 {
  let n: i32 = 0;
  unsafe {
    n = __load_i32(0 as usize);
  }
  return n;
}

function overlapping_copy(): i32 {
  unsafe {
    let p: usize = __alloc(8);
    __memcpy(p + 2 as usize, p, 4);
  }
  return 0;
}

function wait_for_interrupt(): i32 {
  __wfi();
  return 0;
}

function call_firmware(): i64 {
  unsafe {
    return __smc(0x84000000i64, 0i64, 0i64, 0i64);
  }
}

function read_port(): i32 {
  unsafe {
    return __port_in8(0x3fd);
  }
}

function main(): i32 {
  return 0;
}
`

func rawMemInterp(t *testing.T) *Interp {
	t.Helper()
	prog, err := parser.Parse(rawMemSrc)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Fatalf("check: %v", err)
	}
	i := New()
	for _, fn := range prog.Funcs {
		i.Register(fn)
	}
	return i
}

func TestRawMemoryReadsBackWhatItStores(t *testing.T) {
	saved := hostPtrBits
	defer func() { hostPtrBits = saved }()
	for _, bits := range []int{64, 32} {
		hostPtrBits = bits
		i := rawMemInterp(t)
		for _, c := range []struct {
			fn   string
			want int64
		}{
			{"byte_zero_extends", 255},
			{"word_sign_extends", -1},
			{"pointer_round_trips", 0},
			{"reuse_is_zeroed", 0},
			{"copy_moves_bytes", 70000},
			{"copy_view_prefix", 7 << 8},
			{"copy_empty", 0},
			{"struct_has_one_address", 2},
			{"structs_have_two_addresses", 0},
		} {
			v, err := i.CallByName(c.fn, nil)
			if err != nil {
				t.Fatalf("%d-bit %s: %v", bits, c.fn, err)
			}
			if n, ok := v.(Number); !ok || int64(n) != c.want {
				t.Errorf("%d-bit %s() = %v, want %d", bits, c.fn, v, c.want)
			}
		}
	}
}

func TestRawMemoryAbortsOnABadRelease(t *testing.T) {
	i := rawMemInterp(t)
	for _, c := range []struct{ fn, cause string }{
		{"double_free", CauseDoubleFree},
		{"interior_free", CauseFreeRange},
	} {
		_, err := i.CallByName(c.fn, nil)
		var abort *Abort
		if !errors.As(err, &abort) || abort.Cause != c.cause {
			t.Errorf("%s: err = %v, want an abort with the cause %q", c.fn, err, c.cause)
		}
	}
	if _, err := i.CallByName("null_free", nil); err != nil {
		t.Errorf("null_free: %v, want a no-op", err)
	}
}

func TestRawMemoryRefusesABrokenObligation(t *testing.T) {
	i := rawMemInterp(t)
	for _, c := range []struct{ fn, want string }{
		{"double_free", "already free"},
		{"wrong_size_free", "has 4 bytes, not 8"},
		{"interior_free", "not the start of a block"},
		{"read_past_end", "run past the end of the 6-byte block"},
		{"read_after_free", "in a freed block"},
		{"read_null", "not in a block from __alloc"},
		{"read_struct_address", "not in a block from __alloc"},
		{"overlapping_copy", "overlap"},
		{"copy_past_view", "source view bounds"},
		{"copy_past_destination", "destination view bounds"},
		{"copy_to_string", "has the bytes of a string"},
		{"wait_for_interrupt", "__wfi: needs a kernel target"},
		{"call_firmware", "__smc: needs a kernel target"},
		{"read_port", "__port_in8: needs a kernel target"},
	} {
		_, err := i.CallByName(c.fn, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.fn, err, c.want)
		}
	}
}
