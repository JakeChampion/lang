//go:build ignore

package main

import "fmt"

func main() {
	var best, sum int64
	for i := int64(1); i < 1500000; i++ {
		n := i
		c := int64(0)
		for n != 1 {
			if n&1 == 0 {
				n >>= 1
			} else {
				n = n*3 + 1
			}
			c++
		}
		if c > best {
			best = c
		}
		sum += c
	}
	fmt.Println(best, sum)
}
