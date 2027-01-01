#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
int main() {
  i64 total = 0;
  for (i32 py = 0; py < 600; py++)
    for (i32 px = 0; px < 600; px++) {
      double cr = px / 300.0 - 1.5, ci = py / 300.0 - 1.0, zr = 0, zi = 0;
      i32 it = 0;
      while (it < 500 && zr * zr + zi * zi <= 4.0) {
        double t = zr * zr - zi * zi + cr;
        zi = 2.0 * zr * zi + ci;
        zr = t;
        it++;
      }
      total += it;
    }
  printf("%ld\n", total);
}
