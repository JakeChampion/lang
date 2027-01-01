#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
static __attribute__((noinline)) i32 fib(i32 n) {
  if (n < 2)
    return n;
  return fib(n - 1) + fib(n - 2);
}
int main() { printf("%d\n", fib(39)); }
