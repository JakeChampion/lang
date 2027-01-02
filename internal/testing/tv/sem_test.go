package tv

import (
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

// semChange is a dump of one change of a function with an array, an index and a
// record as its parameters. An operation has its type in `<>`.
func semChange(calls, before, after string) string {
	side := func(s string) string {
		head := "func f 0\nblock 0 -\nparam none<i32[]> 0 0 0 - x\nparam none<i32> 1 1 0 - x\nparam none<P> 2 2 0 - x\n"
		return head + strings.ReplaceAll(s, "; ", "\n") + "\n"
	}
	text := "fern-tv calls f\nfern-tv end\n" + calls + "fern-tv sem p\nbefore\n" + side(before) + "after\n" + side(after) + "fern-tv end\n"
	return regexp.MustCompile(`<[^>]*>`).ReplaceAllStringFunc(text, func(ty string) string {
		return ":" + hex.EncodeToString([]byte(ty[1:len(ty)-1]))
	})
}

func TestProveSem(t *testing.T) {
	z, err := StartSolver(Z3(t), SSALimitMs)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Stop()
	const (
		first  = "array_get none<i32> 3 0 0 0,1 x; "
		second = "array_get none<i32> 5 1 0 0,1 x; "
		both   = "binary +<i32> 6 0 0 3,5 x; term ret 0 0 0 0 6 -"
		one    = "binary +<i32> 6 0 0 3,3 x; term ret 0 0 0 0 6 -"
		ret3   = "term ret 0 0 0 0 3 -"
	)
	call := func(name string) string { return "call none<()> 4 0 0 1 x" + hex.EncodeToString([]byte(name)) + "; " }
	lend := "array_lend none<[i32]> 3 0 0 0 x; "
	for _, c := range []struct {
		name, calls, before, after string
		proved                     bool
	}{
		{"one_read_for_two", "", first + second + both, first + one, true},
		{"a_builtin_that_writes_no_number", "", first + call("eprint") + second + both, first + call("eprint") + one, true},
		{"a_builtin_that_the_model_does_not_know", "", first + call("__new_builtin") + second + both, first + call("__new_builtin") + one, false},
		{"an_atomic", "", first + call("__atomic_cas") + second + both, first + call("__atomic_cas") + one, false},
		{"a_task_switch", "", first + call("__task_park") + second + both, first + call("__task_park") + one, false},
		{"a_function_that_writes", "fern-tv calls g\ncalls h\nfern-tv end\nfern-tv calls h\ncalls __store_i32\nfern-tv end\n",
			first + call("g") + second + both, first + call("g") + one, false},
		{"a_function_that_does_not_write", "fern-tv calls g\ncalls h\nfern-tv end\nfern-tv calls h\ncalls eprint\nfern-tv end\n",
			first + call("g") + second + both, first + call("g") + one, true},
		{"a_function_with_no_body", "fern-tv calls g\ncalls ?\nfern-tv end\n",
			first + call("g") + second + both, first + call("g") + one, false},
		{"a_record_across_a_writer", "",
			"record_get none<i32> 3 0 0 2 x61; " + call("__store_i32") + "record_get none<i32> 5 0 0 2 x61; " + both,
			"record_get none<i32> 3 0 0 2 x61; " + call("__store_i32") + one, true},
		{"a_different_field", "", "record_get none<i32> 3 0 0 2 x61; " + ret3, "record_get none<i32> 3 1 0 2 x61; " + ret3, false},
		{"a_length_across_a_writer", "",
			"length none<i32> 3 0 0 0 x; " + call("__store_i32") + "length none<i32> 5 0 0 0 x; " + both,
			"length none<i32> 3 0 0 0 x; " + call("__store_i32") + one, true},
		{"the_length_of_a_lend", "", lend + "length none<i32> 5 0 0 3 x; term ret 0 0 0 0 5 -", "length none<i32> 5 0 0 0 x; term ret 0 0 0 0 5 -", true},
		{"a_lost_check", "", first + "const_int none<i32> 5 0 0 - x; term ret 0 0 0 0 5 -", "const_int none<i32> 5 0 0 - x; term ret 0 0 0 0 5 -", false},
		{"a_sum_that_wraps", "",
			"const_int none<i32> 4 2147483647 0 - x; const_int none<i32> 5 1 0 - x; binary +<i32> 3 0 0 4,5 x; " + ret3,
			"const_int none<i32> 3 -2147483648 0 - x; " + ret3, true},
		{"a_sum_that_does_not_wrap", "",
			"const_int none<i32> 4 2147483647 0 - x; const_int none<i32> 5 1 0 - x; binary +<i32> 3 0 0 4,5 x; " + ret3,
			"const_i64 none<i64> 3 0 0 - x32313437343833363438; " + ret3, false},
		{"an_unsigned_order", "",
			"const_int none<u32> 4 1 0 - x; const_int none<u32> 5 4294967295 0 - x; binary ><bool> 3 0 0 5,4 x; " + ret3,
			"const_bool none<bool> 3 1 0 - x; " + ret3, true},
		{"a_product_with_one", "", "const_int none<i32> 4 1 0 - x; binary *<i32> 3 0 0 1,4 x; " + ret3, "copy none<i32> 3 0 0 1 x; " + ret3, true},
		{"a_division_by_one", "", "const_int none<i32> 4 1 0 - x; binary /<i32> 3 0 0 1,4 x; " + ret3, "const_int none<i32> 3 1 0 - x; " + ret3, false},
		{"a_check_before_a_write_to_a_new_array", "",
			"with none<i32[]> 4 0 0 0,1,1 x; array_get none<i32> 3 0 0 0,1 x; call none<()> 6 0 0 4 x657072696e74; " + ret3,
			"array_get none<i32> 3 0 0 0,1 x; with none<i32[]> 4 0 0 0,1,1 x; call none<()> 6 0 0 4 x657072696e74; " + ret3, true},
		{"a_check_before_an_effect", "", call("eprint") + first + ret3, first + call("eprint") + ret3, false},
		{"an_unread_record", "", "record_new none<P> 3 0 0 1 x; term ret 0 0 0 0 1 -", "term ret 0 0 0 0 1 -", true},
		{"a_different_base", "",
			"record_new none<P> 4 0 0 1 x; record_new none<P> 3 3 0 1 x; " + ret3,
			"record_new none<P> 4 0 0 1 x; record_new none<P> 3 5 0 1 x; " + ret3, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			changes, err := ParseSem(semChange(c.calls, c.before, c.after))
			if err != nil {
				t.Fatal(err)
			}
			o, err := ProveSSA(z, changes[0])
			if err != nil {
				t.Fatal(err)
			}
			if o.Proved != c.proved {
				t.Errorf("proved %v, want %v: %s %s", o.Proved, c.proved, o.Outside, o.Detail)
			}
		})
	}
}

// What a function calls is a fact of its own module.
func TestSemModules(t *testing.T) {
	const read, call = "array_get none<i32> 3 0 0 0,1 x; ", "call none<()> 4 0 0 1 x67; "
	before := read + call + "array_get none<i32> 5 1 0 0,1 x; binary +<i32> 6 0 0 3,5 x; term ret 0 0 0 0 6 -"
	after := read + call + "binary +<i32> 6 0 0 3,3 x; term ret 0 0 0 0 6 -"
	writes := semChange("fern-tv calls g\ncalls __store_i32\nfern-tv end\n", before, after)
	quiet := semChange("fern-tv calls g\nfern-tv end\n", before, after)
	changes, err := ParseSem(writes + quiet)
	if err != nil || len(changes) != 2 {
		t.Fatalf("%d changes, %v", len(changes), err)
	}
	for i, want := range []string{"call", "still"} {
		for _, d := range changes[i].Before.Blocks[0].Insts {
			if d.Text == "g" && d.Kind != want {
				t.Errorf("module %d: the call is a %s, want %s", i, d.Kind, want)
			}
		}
	}
}
