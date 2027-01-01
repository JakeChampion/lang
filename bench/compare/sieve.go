//go:build ignore

package main

import "fmt"

func main() {
	n := int32(5000000)
	count := 0
	for r := int32(0); r < 8; r++ {
		var a []uint8
		for i := int32(0); i <= n; i++ {
			a = append(a, 1)
		}
		for i := int32(2); i*i <= n; i++ {
			if a[i] == 1 {
				for j := i * i; j <= n; j += i {
					a[j] = 0
				}
			}
		}
		for k := 2 + r; k <= n; k++ {
			if a[k] == 1 {
				count++
			}
		}
	}
	fmt.Println(count)
}
