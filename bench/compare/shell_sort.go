//go:build ignore

package main

import "fmt"

func main() {
	n := int32(1000000)
	var a []int32
	s := int64(12345)
	for i := int32(0); i < n; i++ {
		s = (s*1103515245 + 12345) & 2147483647
		a = append(a, int32(s))
	}
	for gap := n / 2; gap > 0; gap /= 2 {
		for i := gap; i < n; i++ {
			v := a[i]
			j := i
			for j >= gap && a[j-gap] > v {
				a[j] = a[j-gap]
				j -= gap
			}
			a[j] = v
		}
	}
	fmt.Println(a[0], a[n/2], a[n-1])
}
