#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i64 best = 0, sum = 0;
  for (i64 i = 1; i < 1500000; i++) {
    i64 n = i, c = 0;
    while (n != 1) {
      if ((n & 1) == 0)
        n >>= 1;
      else
        n = n * 3 + 1;
      c++;
    }
    if (c > best)
      best = c;
    sum += c;
  }
  printf("%ld %ld\n", best, sum);
}
