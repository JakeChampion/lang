//go:build ignore

package main

import "fmt"

type T struct{ l, r *T }

func mk(d int32) *T {
	if d == 0 {
		return nil
	}
	return &T{mk(d - 1), mk(d - 1)}
}
func check(t *T) int32 {
	if t == nil {
		return 1
	}
	return 1 + check(t.l) + check(t.r)
}
func main() {
	var s int64
	for i := 0; i < 40; i++ {
		s += int64(check(mk(18)))
	}
	fmt.Println(s)
}
