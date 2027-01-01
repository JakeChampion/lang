#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i32 len = 20000;
  i32 *xs = malloc(len * 4);
  for (i32 n = 0; n < len; n++)
    xs[n] = n;
  i64 t = 0;
  for (i32 r = 0; r < 20000; r++)
    for (i32 i = 0; i < len; i++)
      t += (i64)(xs[i] ^ r);
  printf("%ld\n", t);
}
