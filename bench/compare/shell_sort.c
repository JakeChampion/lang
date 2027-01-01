#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i32 n = 1000000;
  i32 *a = malloc(n * 4);
  i64 s = 12345;
  for (i32 i = 0; i < n; i++) {
    s = (s * 1103515245 + 12345) & 2147483647;
    a[i] = (i32)s;
  }
  for (i32 gap = n / 2; gap > 0; gap /= 2)
    for (i32 i = gap; i < n; i++) {
      i32 v = a[i], j = i;
      while (j >= gap && a[j - gap] > v) {
        a[j] = a[j - gap];
        j -= gap;
      }
      a[j] = v;
    }
  printf("%d %d %d\n", a[0], a[n / 2], a[n - 1]);
}
