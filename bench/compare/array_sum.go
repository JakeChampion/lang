//go:build ignore

package main

import "fmt"

func main() {
	var xs []int32
	for n := int32(0); n < 20000; n++ {
		xs = append(xs, n)
	}
	var t int64
	for r := int32(0); r < 20000; r++ {
		for i := 0; i < len(xs); i++ {
			t += int64(xs[i] ^ r)
		}
	}
	fmt.Println(t)
}
