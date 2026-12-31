package tv

import (
	"strings"
	"testing"
)

// A loop that adds the elements of an array, with one claim in its body.
// LIMIT, TEST and STEP make the variants.
const boundsLoop = `fern-tv bounds indices
func sum 0
block 0 -
. param 0 ai32 none 0 - -
. param 1 i32 none 1 - -
. const_int 2 i32 none START - -
. const_int 3 i32 none STEP - -
. length 4 i32 none 0 0 -
term br -1 1 -1 -1 -1 -
block 1 0,2
. phi 5 i32 none 0 2,7 -
. binary 6 b TEST 0 5,LIMIT -
term brif 6 -1 2 3 -1 -
block 2 1
! array_get 8 i32 none 1 0,5 -
. binary 7 i32 + 0 5,3 -
term br -1 1 -1 -1 -1 -
block 3 1
term ret -1 -1 -1 -1 2 -
fern-tv end
`

func loopDump(start, step, test, limit string) string {
	return strings.NewReplacer("START", start, "STEP", step, "TEST", test, "LIMIT", limit).Replace(boundsLoop)
}

func oneFunc(t *testing.T, dump string) BoundsFunc {
	t.Helper()
	fs, err := ParseBounds(dump)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || len(fs[0].Claims()) != 1 {
		t.Fatalf("want one function with one claim, got %+v", fs)
	}
	return fs[0]
}

func TestProveClaim(t *testing.T) {
	z3 := Z3(t)
	below, atMost := "<", "<="
	length, param := "4", "1"
	guarded := loopDump("0", "1", below, length)
	for _, c := range []struct {
		name, dump string
		want       bool
	}{
		{"below_the_length", guarded, true},
		{"at_most_the_length", loopDump("0", "1", atMost, length), false},
		{"from_below_zero", loopDump("-1", "1", below, length), false},
		{"down_past_zero", loopDump("0", "-1", below, length), false},
		{"below_a_number_of_the_caller", loopDump("0", "1", below, param), false},
		{"with_the_fact_that_it_is_the_length", strings.Replace(loopDump("0", "1", below, param), "block 0 -", "fact count 0 1\nblock 0 -", 1), true},
		// The branch goes to the body when the test is false.
		{"with_the_branch_turned", strings.Replace(guarded, "term brif 6 -1 2 3", "term brif 6 -1 3 2", 1), false},
		// Each value of the other array says nothing of this one.
		{"below_the_length_of_another", strings.Replace(guarded, ". length 4 i32 none 0 0 -", ". param 9 ai32 none 2 - -\n. length 4 i32 none 0 9 -", 1), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := oneFunc(t, c.dump)
			got, err := ProveClaim(z3, f, f.Claims()[0], 10000)
			if err != nil {
				t.Fatal(err)
			}
			if c.want != (got == Proved) {
				t.Errorf("%s, want proved %v", got, c.want)
			}
		})
	}
}

// A switch on the parameter 1, and an access at that parameter in the block
// of its default.
const boundsSwitch = `fern-tv bounds indices
func pick 0
block 0 -
. param 0 ai32 none 0 - -
. param 1 i32 none 1 - -
term switch 1 0 -1 2 -1 1
block 1 0
term ret -1 -1 -1 -1 1 -
block 2 0
! array_get 2 i32 none 1 0,1 -
term ret -1 -1 -1 -1 2 -
fern-tv end
`

func TestProveClaimInTheDefaultOfASwitch(t *testing.T) {
	z3 := Z3(t)
	f := oneFunc(t, boundsSwitch)
	got, err := ProveClaim(z3, f, f.Claims()[0], 10000)
	if err != nil {
		t.Fatal(err)
	}
	if got == Proved {
		t.Error("proved an access whose index can be any number")
	}
}

func TestParseBoundsRefuses(t *testing.T) {
	whole := loopDump("0", "1", "<", "4")
	for name, dump := range map[string]string{
		"no_end":            strings.Replace(whole, "fern-tv end\n", "", 1),
		"one_in_another":    strings.Replace(whole, "block 1", "fern-tv bounds sign\nblock 1", 1),
		"unknown_line":      strings.Replace(whole, "term br", "jump br", 1),
		"short_instruction": strings.Replace(whole, ". const_int 2 i32 none 0 - -", ". const_int 2 i32 none", 1),
		"unknown_end":       strings.Replace(whole, "term ret", "term leave", 1),
		"not_a_number":      strings.Replace(whole, "0,5", "0,x", 1),
		"no_block":          strings.Replace(whole, "block 0 -\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if dump == whole {
				t.Fatal("the case changes nothing")
			}
			if fs, err := ParseBounds(dump); err == nil {
				t.Errorf("got %+v, want an error", fs)
			}
		})
	}
}
