//go:build ignore

package main

import "fmt"

func main() {
	n := 400
	a, b, c := make([]float64, n*n), make([]float64, n*n), make([]float64, n*n)
	for i := 0; i < n*n; i++ {
		a[i] = float64(i % 7)
		b[i] = float64(i % 5)
	}
	for rep := 0; rep < 4; rep++ {
		for i := 0; i < n; i++ {
			for k := 0; k < n; k++ {
				x := a[i*n+k]
				for j := 0; j < n; j++ {
					c[i*n+j] += x * b[k*n+j]
				}
			}
		}
	}
	t := 0.0
	for i := 0; i < n*n; i++ {
		t += c[i]
	}
	fmt.Println(int64(t))
}
