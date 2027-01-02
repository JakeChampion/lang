// Package atomics has the atomic intrinsics and the form of each: a string
// literal with the width of the word in bits and the memory order, as in
// "32.acquire". compiler/atomics.fern holds the same rules.
package atomics

import (
	"slices"
	"strconv"
	"strings"
)

// Fence is the intrinsic that accesses no word. Its form is the order alone.
const Fence = "__atomic_fence"

// orders is the permitted orders of each intrinsic. A load stores nothing, so
// it has no release order, and a store has no acquire order.
var orders = map[string][]string{
	"__atomic_load":  {"relaxed", "acquire", "seqcst"},
	"__atomic_store": {"relaxed", "release", "seqcst"},
	"__atomic_swap":  {"relaxed", "acquire", "release", "seqcst"},
	"__atomic_add":   {"relaxed", "acquire", "release", "seqcst"},
	"__atomic_and":   {"relaxed", "acquire", "release", "seqcst"},
	"__atomic_or":    {"relaxed", "acquire", "release", "seqcst"},
	"__atomic_cas":   {"relaxed", "acquire", "release", "seqcst"},
	Fence:            {"acquire", "release", "seqcst"},
}

// Intrinsic reports an atomic intrinsic.
func Intrinsic(name string) bool { return orders[name] != nil }

// Permitted gives the width in bits of the form text when the intrinsic name
// permits it. The width of a fence is 0.
func Permitted(name, text string) (int, bool) {
	width, order, dot := strings.Cut(text, ".")
	if name == Fence {
		return 0, !dot && slices.Contains(orders[name], text)
	}
	if !dot || !slices.Contains([]string{"8", "16", "32", "64"}, width) {
		return 0, false
	}
	bits, err := strconv.Atoi(width)
	return bits, err == nil && slices.Contains(orders[name], order)
}

// Wanted says what the form of the intrinsic name can be.
func Wanted(name string) string {
	o := orders[name]
	list := strings.Join(o[:len(o)-1], ", ") + " or " + o[len(o)-1]
	if name == Fence {
		return "the form is a string literal with the order " + list
	}
	return "the form is a string literal with the width 8, 16, 32 or 64, a dot, and the order " + list
}
