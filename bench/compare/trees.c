#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
typedef int32_t i32;
typedef int64_t i64;
typedef struct T {
  struct T *l, *r;
} T;
static T *make(i32 d) {
  if (!d)
    return 0;
  T *t = malloc(sizeof(T));
  t->l = make(d - 1);
  t->r = make(d - 1);
  return t;
}
static i32 check(T *t) {
  if (!t)
    return 1;
  i32 x = 1 + check(t->l) + check(t->r);
  free(t);
  return x;
}
int main() {
  i64 s = 0;
  for (int i = 0; i < 40; i++)
    s += check(make(18));
  printf("%ld\n", s);
}
