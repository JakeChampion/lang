package tv

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ssaFunc is a dump of one change of a function with two parameters. Each side
// is the lines of its blocks.
func ssaFunc(before, after string) string {
	side := func(s string) string {
		head := "func f 0\nblock 0 -\nparam invalid 0 0 0 - x\nparam invalid 1 1 0 - x\n"
		return head + strings.ReplaceAll(strings.TrimSpace(s), "; ", "\n") + "\n"
	}
	return "fern-tv ssa p\nbefore\n" + side(before) + "after\n" + side(after) + "fern-tv end\n"
}

const (
	castI32 = "x696e745f636173743a693332"
	castU32 = "x696e745f636173743a753332"
	ret3    = "; term ret 0 0 0 0 3 -"
	ret0    = "; term ret 0 0 0 0 0 -"
	two     = "x34363131363836303138343237333837393034"
	four    = "x34363136313839363138303534373538343030"
	half    = "x34363032363738383139313732363436393132"
	nan     = "x39323231313230323337303431303930353630"
	// minusZero is the bits of -0.0 as a signed number.
	minusZero = "x2d39323233333732303336383534373735383038"
	markU16   = "x753136"
	markU8    = "x7538"
)

func TestProveSSA(t *testing.T) {
	z, err := StartSolver(Z3(t), SSALimitMs)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Stop()
	loop := func(step, latch string) string {
		return "term br 0 1 0 0 0 -; block 1 0,2; phi invalid 2 0 0 0," + latch + " x; const_int invalid 3 0 0 - x; binary " + step + " 4 0 0 2,3 x; term brif 4 0 2 3 0 -; " +
			"block 2 1; const_int invalid 5 1 0 - x; binary sub 6 0 0 2,5 x; unary int_cast 7 0 0 6 " + castI32 + "; term br 0 1 0 0 0 -; block 3 1; term ret 0 0 0 0 2 -"
	}
	const field, call = "ld_at struct_get 3 8 0 0 x; ", "call invalid 4 0 0 3 x67; "
	fieldLoop := func(ahead, in, effect string) string {
		return ahead + "term br 0 1 0 0 0 -; block 1 0,1; " + in + effect + "term brif 1 0 1 2 0 -; block 2 1" + ret3
	}
	for _, c := range []struct {
		name, before, after string
		proved              bool
		outside             string
	}{
		{"add_is_commutative", "binary add 3 0 0 0,1 x" + ret3, "binary add 3 0 0 1,0 x" + ret3, true, ""},
		{"sub_is_not", "binary sub 3 0 0 0,1 x" + ret3, "binary sub 3 0 0 1,0 x" + ret3, false, ""},
		{"a_wrap_that_a_later_wrap_hides",
			"unary int_cast 2 0 0 0 " + castI32 + "; binary add 4 0 0 2,1 x; unary int_cast 3 0 0 4 " + castI32 + ret3,
			"binary add 4 0 0 0,1 x; unary int_cast 3 0 0 4 " + castI32 + ret3, true, ""},
		{"a_wrap_that_the_result_shows",
			"unary int_cast 2 0 0 0 " + castI32 + "; binary add 3 0 0 2,1 x" + ret3,
			"binary add 3 0 0 0,1 x" + ret3, false, ""},
		{"a_shift_by_the_width_masks_its_count",
			"const_int invalid 2 32 0 - x; binary shl 3 0 0 0,2 x" + ret3, "const_int invalid 2 0 0 - x; binary shl 3 0 0 0,2 x" + ret3, true, ""},
		{"a_counter_down_to_zero", loop("gt_s", "7"), strings.Replace(loop("gt_s", "6"), "unary int_cast 7 0 0 6 "+castI32+"; ", "", 1), true, ""},
		{"a_counter_past_zero", loop("lt_s", "7"), strings.Replace(loop("lt_s", "6"), "unary int_cast 7 0 0 6 "+castI32+"; ", "", 1), false, ""},
		{"a_narrow_store_hides_a_wrap",
			"unary int_cast 2 0 0 0 " + castI32 + "; st_at invalid 3 0 0 1,2 " + markU16 + "; term ret 0 0 0 0 1 -",
			"st_at invalid 3 0 0 1,0 " + markU16 + "; term ret 0 0 0 0 1 -", true, ""},
		{"a_wide_store_does_not",
			"unary int_cast 2 0 0 0 " + castI32 + "; st_at invalid 3 0 0 1,2 x; term ret 0 0 0 0 1 -",
			"st_at invalid 3 0 0 1,0 x; term ret 0 0 0 0 1 -", false, ""},
		{"a_store_to_another_address",
			"st_at invalid 3 0 0 1,0 x; term ret 0 0 0 0 1 -", "st_at invalid 3 8 0 1,0 x; term ret 0 0 0 0 1 -", false, ""},
		{"a_load_at_a_sum",
			"const_int invalid 2 8 0 - x; binary add 4 64 0 0,2 x; ld_sum invalid 3 0 0 4,1 " + markU8 + ret3,
			"ld_sum invalid 3 8 0 0,1 " + markU8 + ret3, true, ""},
		{"a_load_moved_over_a_store",
			"ld_at invalid 3 0 0 0 x; st_at invalid 4 0 0 1,1 x" + ret3, "st_at invalid 4 0 0 1,1 x; ld_at invalid 3 0 0 0 x" + ret3, false, ""},
		{"the_sign_of_a_checked_index",
			"unary int_cast 2 0 0 1 " + castI32 + "; arr_at invalid 3 0 0 0,2 x" + ret3,
			"unary int_cast 2 0 0 1 " + castU32 + "; arr_at invalid 3 0 0 0,2 x" + ret3, true, ""},
		{"a_checked_index_without_its_wrap",
			"unary int_cast 2 0 0 1 " + castI32 + "; arr_at invalid 3 0 0 0,2 x" + ret3, "arr_at invalid 3 0 0 0,1 x" + ret3, false, ""},
		{"the_sign_of_the_index_of_unchecked_lanes",
			"unary int_cast 2 0 0 1 " + castI32 + "; binary vget 3 32 0 0,2 x3a756e636865636b6564; term ret 0 0 0 0 1 -",
			"unary int_cast 2 0 0 1 " + castU32 + "; binary vget 3 32 0 0,2 x3a756e636865636b6564; term ret 0 0 0 0 1 -", true, ""},
		{"the_sign_of_the_index_of_checked_lanes",
			"unary int_cast 2 0 0 1 " + castI32 + "; binary vget 3 32 0 0,2 x; term ret 0 0 0 0 1 -",
			"unary int_cast 2 0 0 1 " + castU32 + "; binary vget 3 32 0 0,2 x; term ret 0 0 0 0 1 -", true, ""},
		{"the_sign_of_the_index_of_a_store_of_lanes",
			"unary int_cast 2 0 0 1 " + castI32 + "; lane_store vset -1 32 0 0,2,1 x3a756e636865636b6564; term ret 0 0 0 0 1 -",
			"unary int_cast 2 0 0 1 " + castU32 + "; lane_store vset -1 32 0 0,2,1 x3a756e636865636b6564; term ret 0 0 0 0 1 -", true, ""},
		{"the_index_of_lanes_without_its_wrap",
			"unary int_cast 2 0 0 1 " + castI32 + "; binary vget 3 32 0 0,2 x3a756e636865636b6564; term ret 0 0 0 0 1 -",
			"binary vget 3 32 0 0,1 x3a756e636865636b6564; term ret 0 0 0 0 1 -", false, ""},
		{"a_store_of_lanes_at_a_different_index",
			"unary int_cast 2 0 0 1 " + castI32 + "; lane_store vset -1 32 0 0,2,1 x3a756e636865636b6564; term ret 0 0 0 0 1 -",
			"lane_store vset -1 32 0 0,0,1 x3a756e636865636b6564; term ret 0 0 0 0 1 -", false, ""},
		{"a_group_of_phis_that_copy_one_value",
			"term br 0 1 0 0 0 -; block 1 0,1; phi invalid 2 0 0 0,4 x; phi invalid 4 0 0 0,2 x; term brif 1 0 1 2 0 -; block 2 1; term ret 0 0 0 0 4 -",
			"term br 0 1 0 0 0 -; block 1 0,1; term brif 1 0 1 2 0 -; block 2 1; term ret 0 0 0 0 0 -", true, ""},
		{"a_value_from_a_block_that_no_path_reaches",
			"term br 0 2 0 0 0 -; block 1 -; const_int invalid 4 7 0 - x; term br 0 2 0 0 0 -; block 2 0,1; phi invalid 3 0 0 0,4 x" + ret3,
			"term br 0 2 0 0 0 -; block 1 -; const_int invalid 4 8 0 - x; term br 0 2 0 0 0 -; block 2 0,1; phi invalid 3 0 0 0,4 x" + ret3, true, ""},
		{"a_division_of_known_numbers",
			"const_int invalid 2 18 0 - x; const_int invalid 4 249 0 - x; binary rem_s 5 0 0 2,4 x; binary rem_s 3 0 0 2,5 x" + ret3,
			"const_int invalid 3 0 0 - x" + ret3, true, ""},
		{"an_empty_block_goes_away",
			"term brif 0 0 1 2 0 -; block 1 0; term br 0 3 0 0 0 -; block 2 0; const_int invalid 4 7 0 - x; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 3 0 0 1,4 x" + ret3,
			"term brif 0 0 3 2 0 -; block 2 0; const_int invalid 4 7 0 - x; term br 0 3 0 0 0 -; block 3 2,0; phi invalid 3 0 0 4,1 x" + ret3, true, ""},
		{"an_empty_block_goes_away_and_the_phi_keeps_its_order",
			"term brif 0 0 1 2 0 -; block 1 0; term br 0 3 0 0 0 -; block 2 0; const_int invalid 4 7 0 - x; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 3 0 0 1,4 x" + ret3,
			"term brif 0 0 3 2 0 -; block 2 0; const_int invalid 4 7 0 - x; term br 0 3 0 0 0 -; block 3 2,0; phi invalid 3 0 0 1,4 x" + ret3, false, ""},
		{"a_branch_becomes_a_select",
			"term brif 0 0 1 2 0 -; block 1 0; binary add 4 64 0 1,1 x; term br 0 3 0 0 0 -; block 2 0; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 5 0 0 4,1 x; call invalid 3 0 0 5 x67" + ret3,
			"binary add 4 64 0 1,1 x; select invalid 5 0 0 0,4,1 x; call invalid 3 0 0 5 x67" + ret3, true, ""},
		{"a_branch_becomes_the_wrong_select",
			"term brif 0 0 1 2 0 -; block 1 0; binary add 4 64 0 1,1 x; term br 0 3 0 0 0 -; block 2 0; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 5 0 0 4,1 x; call invalid 3 0 0 5 x67" + ret3,
			"binary add 4 64 0 1,1 x; select invalid 5 0 0 0,1,4 x; call invalid 3 0 0 5 x67" + ret3, false, ""},
		{"a_second_test_of_one_value",
			"term brif 0 0 1 2 0 -; block 1 0; call invalid 4 0 0 1 x67; term brif 0 0 3 2 0 -; block 2 0,1; term ret 0 0 0 0 1 -; block 3 1; term ret 0 0 0 0 0 -",
			"term brif 0 0 1 2 0 -; block 1 0; call invalid 4 0 0 1 x67; term br 0 3 0 0 0 -; block 2 0; term ret 0 0 0 0 1 -; block 3 1; term ret 0 0 0 0 0 -", true, ""},
		{"a_second_test_of_one_value_goes_the_wrong_way",
			"term brif 0 0 1 2 0 -; block 1 0; call invalid 4 0 0 1 x67; term brif 0 0 3 2 0 -; block 2 0,1; term ret 0 0 0 0 1 -; block 3 1; term ret 0 0 0 0 0 -",
			"term brif 0 0 1 2 0 -; block 1 0; call invalid 4 0 0 1 x67; term br 0 2 0 0 0 -; block 2 0,1; term ret 0 0 0 0 1 -", false, ""},
		{"a_call_on_one_path_only",
			"term brif 0 0 1 2 0 -; block 1 0; call invalid 4 0 0 1 x67; term br 0 2 0 0 0 -; block 2 0,1; term ret 0 0 0 0 1 -",
			"term ret 0 0 0 0 1 -", false, ""},
		{"a_loop_loses_an_empty_block",
			"const_int invalid 4 0 0 - x; const_int invalid 6 1 0 - x; term br 0 1 0 0 0 -; block 1 0,2; phi invalid 5 0 0 4,7 x; binary add 7 64 0 5,6 x; call invalid 8 0 0 5 x67; term brif 8 0 2 3 0 -; block 2 1; term br 0 1 0 0 0 -; block 3 1; term ret 0 0 0 0 7 -",
			"const_int invalid 4 0 0 - x; const_int invalid 6 1 0 - x; term br 0 1 0 0 0 -; block 1 0,1; phi invalid 5 0 0 4,7 x; binary add 7 64 0 5,6 x; call invalid 8 0 0 5 x67; term brif 8 0 1 3 0 -; block 3 1; term ret 0 0 0 0 7 -", true, ""},
		{"a_loop_takes_the_value_of_the_turn_before",
			"const_int invalid 4 0 0 - x; const_int invalid 6 1 0 - x; term br 0 1 0 0 0 -; block 1 0,2; phi invalid 5 0 0 4,7 x; binary add 7 64 0 5,6 x; call invalid 8 0 0 5 x67; term brif 8 0 2 3 0 -; block 2 1; term br 0 1 0 0 0 -; block 3 1; term ret 0 0 0 0 7 -",
			"const_int invalid 4 0 0 - x; const_int invalid 6 1 0 - x; term br 0 1 0 0 0 -; block 1 0,1; phi invalid 5 0 0 4,5 x; binary add 7 64 0 5,6 x; call invalid 8 0 0 5 x67; term brif 8 0 1 3 0 -; block 3 1; term ret 0 0 0 0 7 -", false, ""},
		{"the_larger_of_two_floats",
			"binary flt 2 64 0 0,1 x; term brif 2 0 1 2 0 -; block 1 0; term br 0 3 0 0 0 -; block 2 0; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 3 0 0 1,0 x" + ret3,
			"binary fgt_pick 3 0 0 1,0 x" + ret3, true, ""},
		{"a_different_float_for_equal_operands",
			"binary flt 2 64 0 0,1 x; term brif 2 0 1 2 0 -; block 1 0; term br 0 3 0 0 0 -; block 2 0; term br 0 3 0 0 0 -; block 3 1,2; phi invalid 3 0 0 1,0 x" + ret3,
			"binary flt_pick 3 0 0 1,0 x" + ret3, false, ""},
		{"a_field_moved_over_a_call",
			"ld_at struct_get 3 8 0 0 x; call invalid 4 0 0 1 x67" + ret3, "call invalid 4 0 0 1 x67; ld_at struct_get 3 8 0 0 x" + ret3, true, ""},
		{"a_word_moved_over_a_call",
			"ld_at invalid 3 8 0 0 x; call invalid 4 0 0 1 x67" + ret3, "call invalid 4 0 0 1 x67; ld_at invalid 3 8 0 0 x" + ret3, false, ""},
		{"a_field_moved_over_a_store_to_another_field",
			"ld_at struct_get 3 8 0 0 x; st_at invalid 4 16 0 1,1 x" + ret3, "st_at invalid 4 16 0 1,1 x; ld_at struct_get 3 8 0 0 x" + ret3, true, ""},
		{"a_field_moved_over_a_store_to_that_field",
			"ld_at struct_get 3 8 0 0 x; st_at invalid 4 8 0 1,1 x" + ret3, "st_at invalid 4 8 0 1,1 x; ld_at struct_get 3 8 0 0 x" + ret3, false, ""},
		{"a_field_moved_over_a_store_that_ends_in_it",
			"ld_at struct_get 3 8 0 0 x; st_at invalid 4 4 0 1,1 x" + ret3, "st_at invalid 4 4 0 1,1 x; ld_at struct_get 3 8 0 0 x" + ret3, false, ""},
		{"a_field_moved_over_a_store_to_a_sum",
			"binary add 5 64 0 0,1 x; ld_at struct_get 3 8 0 0 x; st_at invalid 4 0 0 5,1 x" + ret3,
			"binary add 5 64 0 0,1 x; st_at invalid 4 0 0 5,1 x; ld_at struct_get 3 8 0 0 x" + ret3, false, ""},
		{"a_length_moved_over_a_store_of_an_element",
			"ld_at arr_len 3 0 0 0 x; arr_st invalid 4 1 0 0,1,1 x" + ret3, "arr_st invalid 4 1 0 0,1,1 x; ld_at arr_len 3 0 0 0 x" + ret3, true, ""},
		{"an_element_moved_over_a_store_of_an_element",
			"arr_at invalid 3 1 0 0,1 x; arr_st invalid 4 1 0 0,1,1 x" + ret3, "arr_st invalid 4 1 0 0,1,1 x; arr_at invalid 3 1 0 0,1 x" + ret3, false, ""},
		{"a_field_leaves_a_loop_with_a_call", fieldLoop("", field, call), fieldLoop(field, "", call), true, ""},
		{"a_field_leaves_a_loop_that_stores_to_it", fieldLoop("", field, "st_at invalid 4 8 0 1,1 x; "), fieldLoop(field, "", "st_at invalid 4 8 0 1,1 x; "), false, ""},
		{"a_field_of_a_box_from_the_loop",
			"term br 0 1 0 0 0 -; block 1 0,1; phi invalid 5 0 0 0,4 x; ld_at struct_get 3 8 0 5 x; call invalid 4 0 0 1 x67; term brif 4 0 1 2 0 -; block 2 1" + ret3,
			"ld_at struct_get 6 8 0 0 x; term br 0 1 0 0 0 -; block 1 0,1; phi invalid 5 0 0 0,4 x; copy invalid 3 0 0 6 x; call invalid 4 0 0 1 x67; term brif 4 0 1 2 0 -; block 2 1" + ret3, false, ""},
		{"a_load_moves_to_the_side_that_reads_it",
			"ld_at invalid 4 8 0 0 x; term brif 1 0 1 2 0 -; block 1 0; copy invalid 3 0 0 4 x" + ret3 + "; block 2 0; term ret 0 0 0 0 1 -",
			"term brif 1 0 1 2 0 -; block 1 0; ld_at invalid 4 8 0 0 x; copy invalid 3 0 0 4 x" + ret3 + "; block 2 0; term ret 0 0 0 0 1 -", true, ""},
		{"a_check_reads_a_shared_length",
			"arr_at invalid 3 0 0 0,1 x" + ret3, "ld_at invalid 4 0 0 0 x; bound invalid -1 0 0 1,4 x; arr_at invalid 3 1 0 0,1 x" + ret3, true, ""},
		{"a_check_reads_a_different_word",
			"arr_at invalid 3 0 0 0,1 x" + ret3, "ld_at invalid 4 8 0 0 x; bound invalid -1 0 0 1,4 x; arr_at invalid 3 1 0 0,1 x" + ret3, false, ""},
		{"a_check_goes_away", "arr_at invalid 3 0 0 0,1 x" + ret3, "arr_at invalid 3 1 0 0,1 x" + ret3, false, "effects"},
		{"an_index_after_its_check",
			"unary int_cast 2 0 0 1 " + castI32 + "; arr_at invalid 4 2 0 0,2 x; ld_sum invalid 3 8 0 0,2 " + markU8 + ret3,
			"unary int_cast 2 0 0 1 " + castI32 + "; arr_at invalid 4 2 0 0,2 x; unary int_cast 5 0 0 1 " + castU32 + "; ld_sum invalid 3 8 0 0,5 " + markU8 + ret3, true, ""},
		{"an_index_before_its_check",
			"unary int_cast 2 0 0 1 " + castI32 + "; ld_sum invalid 3 8 0 0,2 " + markU8 + "; call invalid 7 0 0 3 x67; arr_at invalid 4 2 0 0,2 x" + ret3,
			"unary int_cast 2 0 0 1 " + castI32 + "; unary int_cast 5 0 0 1 " + castU32 + "; ld_sum invalid 3 8 0 0,5 " + markU8 + "; call invalid 7 0 0 3 x67; arr_at invalid 4 2 0 0,2 x" + ret3, false, ""},
		{"a_store_at_the_address_of_the_elements",
			"arr_st invalid 4 1 0 0,1,1 x" + ret0, "const_int invalid 5 8 0 - x; binary add 6 64 0 0,5 x; st_idx invalid 4 0 0 6,1,1 x" + ret0, true, ""},
		{"a_store_at_the_second_element",
			"arr_st invalid 4 1 0 0,1,1 x" + ret0, "const_int invalid 5 16 0 - x; binary add 6 64 0 0,5 x; st_idx invalid 4 0 0 6,1,1 x" + ret0, false, ""},
		{"a_product_with_two",
			"const_float invalid 2 0 0 - " + two + "; binary fmul 3 64 0 0,2 x" + ret3, "binary fadd 3 64 0 0,0 x" + ret3, true, ""},
		{"a_product_with_four",
			"const_float invalid 2 0 0 - " + four + "; binary fmul 3 64 0 0,2 x" + ret3, "binary fadd 3 64 0 0,0 x" + ret3, false, ""},
		{"a_constant_is_equal_to_itself",
			"const_float invalid 2 0 0 - " + half + "; binary fne 3 64 0 2,2 x" + ret3, "const_int invalid 3 0 0 - x" + ret3, true, ""},
		{"a_nan_is_not_equal_to_itself",
			"const_float invalid 2 0 0 - " + nan + "; binary fne 3 64 0 2,2 x" + ret3, "const_int invalid 3 0 0 - x" + ret3, false, ""},
		{"a_float_from_an_integer_is_not_below_itself",
			"unary i32_to_f64 2 0 0 0 x6933325f746f5f6636343a3634; binary flt 3 64 0 2,2 x" + ret3, "const_int invalid 3 0 0 - x" + ret3, true, ""},
		{"a_float_from_a_small_integer_is_equal_to_itself",
			"unary i32_to_f64 2 0 0 0 x6933325f746f5f6636343a3332; binary feq 3 64 0 2,2 x" + ret3, "const_int invalid 3 1 0 - x" + ret3, true, ""},
		{"a_float_can_be_a_nan",
			"binary feq 3 64 0 0,0 x" + ret3, "const_int invalid 3 1 0 - x" + ret3, false, ""},
		{"a_single_sum",
			"unary f32_round 2 0 0 0 x; unary f32_round 4 0 0 1 x; binary fadd 5 64 0 2,4 x; unary f32_round 3 0 0 5 x" + ret3,
			"unary fs_narrow 2 0 0 0 x; unary fs_narrow 4 0 0 1 x; binary fs_add 6 64 0 2,4 x; unary fs_widen 3 0 0 6 x" + ret3, true, ""},
		{"a_single_sum_of_wide_numbers",
			"binary fadd 5 64 0 0,1 x; unary f32_round 3 0 0 5 x" + ret3,
			"unary fs_narrow 2 0 0 0 x; unary fs_narrow 4 0 0 1 x; binary fs_add 6 64 0 2,4 x; unary fs_widen 3 0 0 6 x" + ret3, false, ""},
		{"a_sum_without_its_round",
			"unary f32_round 2 0 0 0 x; unary f32_round 4 0 0 1 x; binary fadd 5 64 0 2,4 x; unary f32_round 3 0 0 5 x" + ret3,
			"unary f32_round 2 0 0 0 x; unary f32_round 4 0 0 1 x; binary fadd 3 64 0 2,4 x" + ret3, false, ""},
		{"a_single_constant",
			"const_float invalid 3 0 0 - " + half + ret3, "const_int invalid 2 1056964608 0 - x; unary fs_from_bits 4 0 0 2 x; unary fs_widen 3 0 0 4 x" + ret3, true, ""},
		{"a_wrong_single_constant",
			"const_float invalid 3 0 0 - " + half + ret3, "const_int invalid 2 1056964609 0 - x; unary fs_from_bits 4 0 0 2 x; unary fs_widen 3 0 0 4 x" + ret3, false, ""},
		{"a_splat_of_zero",
			"const_float invalid 2 0 0 - x30; unary vsplat 3 64 0 2 x" + ret3, "const_int invalid 2 0 0 - x; unary visplat 3 32 0 2 x" + ret3, true, ""},
		{"a_splat_of_minus_zero",
			"const_float invalid 2 0 0 - " + minusZero + "; unary vsplat 3 64 0 2 x" + ret3, "const_int invalid 2 0 0 - x; unary visplat 3 32 0 2 x" + ret3, false, ""},
		{"a_lane_over_a_splat",
			"unary vsplat 2 64 0 0 x; binary vreplace 3 64 0 2,1 x3a31" + ret3, "binary vreplace 3 64 0 0,1 x3a31" + ret3, true, ""},
		{"the_low_lane_over_a_splat",
			"unary vsplat 2 64 0 0 x; binary vreplace 3 64 0 2,1 x3a30" + ret3, "binary vreplace 3 64 0 0,1 x3a30" + ret3, false, ""},
		{"two_permutes_give_one_lane",
			"binary vpermute 2 32 0 0,0 x3a31; binary vpermute 3 32 0 2,2 x3a31" + ret3, "binary vpermute 3 32 0 0,0 x3a38" + ret3, true, ""},
		{"two_permutes_give_a_different_lane",
			"binary vpermute 2 32 0 0,0 x3a31; binary vpermute 3 32 0 2,2 x3a31" + ret3, "binary vpermute 3 32 0 0,0 x3a39" + ret3, false, ""},
		{"another_branch", "term brif 0 0 1 2 0 -; block 1 0; term ret 0 0 0 0 0 -; block 2 0; term ret 0 0 0 0 1 -",
			"term br 0 1 0 0 0 -; block 1 0; term ret 0 0 0 0 0 -; block 2 -; term ret 0 0 0 0 1 -", false, ""},
		{"a_lost_call", "call invalid 3 0 0 0 x67" + ret3, "copy invalid 3 0 0 0 x" + ret3, false, "effects"},
		{"a_float", "binary fadd 3 64 0 0,1 x" + ret3, "binary fadd 3 64 0 1,0 x" + ret3, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			changes, err := ParseSSA("a line of another tool\n" + ssaFunc(c.before, c.after))
			if err != nil {
				t.Fatal(err)
			}
			o, err := ProveSSA(z, changes[0])
			if err != nil {
				t.Fatal(err)
			}
			if o.Proved != c.proved || o.Outside != c.outside {
				t.Errorf("proved %v, outside %q, want %v, %q: %s", o.Proved, o.Outside, c.proved, c.outside, o.Detail)
			}
		})
	}
}

// Each interval holds the results of each pair of numbers from its operands.
func TestSSASpans(t *testing.T) {
	points := []int64{-1 << 63, -1 << 40, -1 << 31, -129, -2, -1, 0, 1, 7, 255, 1<<31 - 1, 1 << 33, 1<<63 - 1}
	apply := map[string]func(x, y int64) int64{
		"add": func(x, y int64) int64 { return x + y }, "sub": func(x, y int64) int64 { return x - y },
		"mul": func(x, y int64) int64 { return x * y }, "and": func(x, y int64) int64 { return x & y },
		"or": func(x, y int64) int64 { return x | y }, "xor": func(x, y int64) int64 { return x ^ y },
		"shr_s": func(x, y int64) int64 { return x >> (y & 63) }, "shr_u": func(x, y int64) int64 { return int64(uint64(x) >> (y & 63)) },
	}
	var spans []interval
	for i, lo := range points {
		for _, hi := range points[i:] {
			spans = append(spans, interval{lo, hi})
		}
	}
	for op, f := range apply {
		d := &SSAInst{Kind: "binary", Op: op, Imm: 64}
		for _, x := range spans {
			for _, y := range spans {
				s := binarySpan(d, x, y)
				for _, a := range []int64{x.lo, x.hi} {
					for _, b := range []int64{y.lo, y.hi} {
						if r := f(a, b); r < s.lo || r > s.hi {
							t.Fatalf("%s of %v and %v is %v, but %d and %d give %d", op, x, y, s, a, b, r)
						}
					}
				}
			}
		}
	}
}

// The table of docs/TRANSLATION-VALIDATION.md has each pass of the machine SSA,
// with the state that the prover gives it.
func TestSSAPassTable(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/TRANSLATION-VALIDATION.md")
	if err != nil {
		t.Fatal(err)
	}
	state := map[string]string{}
	for _, m := range regexp.MustCompile("(?m)^\\| `([a-z0-9-]+)` \\| (validated|not validated) \\|").FindAllStringSubmatch(string(doc), -1) {
		state[m[1]] = m[2]
	}
	named := regexp.MustCompile(`\bck\.(?:after|formed)\("([a-z0-9-]+)"`)
	found := 0
	proved := slices.Concat(SSAProvedPasses, SemProvedPasses)
	semantic := regexp.MustCompile(`\brewritten\(ck, "([a-z0-9-]+)"`)
	for file, named := range map[string]*regexp.Regexp{"ssaform": named, "ssaprepare": named, "asm_ir": named, "asm_arm64_ir": named, "semsource": semantic} {
		src, err := os.ReadFile("../../../compiler/" + file + ".fern")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range named.FindAllStringSubmatch(string(src), -1) {
			found++
			want := "not validated"
			if slices.Contains(proved, m[1]) {
				want = "validated"
			}
			if got := state[m[1]]; got != want {
				t.Errorf("%s: the state of %s is %q, want %q", file, m[1], got, want)
			}
		}
	}
	if found < 60 {
		t.Errorf("found %d passes: the search does not match the sources", found)
	}
	for _, p := range proved {
		if state[p] == "" {
			t.Error(fmt.Errorf("no row for %s", p))
		}
	}
}
