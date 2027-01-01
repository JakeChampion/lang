#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i32 n = 400;
  double *a = malloc(n * n * 8), *b = malloc(n * n * 8), *c = malloc(n * n * 8);
  for (i32 i = 0; i < n * n; i++) {
    a[i] = i % 7;
    b[i] = i % 5;
    c[i] = 0;
  }
  for (int rep = 0; rep < 4; rep++)
    for (i32 i = 0; i < n; i++)
      for (i32 k = 0; k < n; k++) {
        double x = a[i * n + k];
        for (i32 j = 0; j < n; j++)
          c[i * n + j] += x * b[k * n + j];
      }
  double t = 0;
  for (i32 i = 0; i < n * n; i++)
    t += c[i];
  printf("%ld\n", (i64)t);
}
