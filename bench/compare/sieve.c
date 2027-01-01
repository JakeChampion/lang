#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i32 n = 5000000, count = 0;
  for (i32 r = 0; r < 8; r++) {
    uint8_t *a = malloc(n + 1);
    for (i32 i = 0; i <= n; i++)
      a[i] = 1;
    for (i32 i = 2; i * i <= n; i++)
      if (a[i] == 1)
        for (i32 j = i * i; j <= n; j += i)
          a[j] = 0;
    for (i32 k = 2 + r; k <= n; k++)
      if (a[k] == 1)
        count++;
    free(a);
  }
  printf("%d\n", count);
}
